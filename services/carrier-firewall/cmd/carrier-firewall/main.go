package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/apache/pulsar-client-go/pulsar"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/smshub/carrier-firewall/internal/config"
	"github.com/smshub/carrier-firewall/internal/consumer"
	"github.com/smshub/carrier-firewall/internal/publisher"
	"github.com/smshub/carrier-firewall/internal/rules"

	_ "github.com/smshub/carrier-firewall/internal/metrics"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	cfg := config.Load()
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()

	pulsarClient := connectPulsar(ctx, cfg.PulsarURL)
	defer pulsarClient.Close()

	pub, err := publisher.New(pulsarClient, cfg.IngestTopic)
	if err != nil {
		slog.Error("carrier-firewall: publisher init failed", "err", err)
		os.Exit(1)
	}
	defer pub.Close()

	engine := rules.NewEngine()

	cons, err := consumer.New(pulsarClient, cfg.IngressTopic, cfg.IngressSub, cfg.MaxConcurrency, engine, pub)
	if err != nil {
		slog.Error("carrier-firewall: consumer init failed", "err", err)
		os.Exit(1)
	}

	go serveHTTP(cfg.HTTPAddr, engine)

	slog.Info("carrier-firewall ready", "ingress", cfg.IngressTopic, "ingest", cfg.IngestTopic)
	cons.Run(ctx)
	slog.Info("shutdown complete")
}

func connectPulsar(ctx context.Context, url string) pulsar.Client {
	for i := 1; i <= 30; i++ {
		client, err := pulsar.NewClient(pulsar.ClientOptions{
			URL:               url,
			OperationTimeout:  10 * time.Second,
			ConnectionTimeout: 10 * time.Second,
		})
		if err == nil {
			slog.Info("Pulsar connected")
			return client
		}
		slog.Warn("Pulsar not ready, retrying", "attempt", i, "err", err)
		select {
		case <-ctx.Done():
			os.Exit(1)
		case <-time.After(5 * time.Second):
		}
	}
	slog.Error("could not connect to Pulsar after 30 attempts")
	os.Exit(1)
	return nil
}

func serveHTTP(addr string, engine *rules.Engine) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.Handle("GET /metrics", promhttp.Handler())

	type gtBody struct{ GT string `json:"gt"` }
	type imsiBody struct{ IMSI string `json:"imsi"` }
	type prefixBody struct{ Prefix string `json:"prefix"` }

	mux.HandleFunc("POST /api/carrier-firewall/blocked-gts", func(w http.ResponseWriter, r *http.Request) {
		var b gtBody
		if json.NewDecoder(r.Body).Decode(&b) != nil || b.GT == "" {
			http.Error(w, "gt required", http.StatusBadRequest)
			return
		}
		engine.AddBlockedGT(b.GT)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("DELETE /api/carrier-firewall/blocked-gts/{gt}", func(w http.ResponseWriter, r *http.Request) {
		engine.RemoveBlockedGT(r.PathValue("gt"))
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /api/carrier-firewall/blocked-gts", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"gts": engine.ListBlockedGTs()})
	})

	mux.HandleFunc("POST /api/carrier-firewall/blocked-imsis", func(w http.ResponseWriter, r *http.Request) {
		var b imsiBody
		if json.NewDecoder(r.Body).Decode(&b) != nil || b.IMSI == "" {
			http.Error(w, "imsi required", http.StatusBadRequest)
			return
		}
		engine.AddBlockedIMSI(b.IMSI)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("DELETE /api/carrier-firewall/blocked-imsis/{imsi}", func(w http.ResponseWriter, r *http.Request) {
		engine.RemoveBlockedIMSI(r.PathValue("imsi"))
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /api/carrier-firewall/blocked-imsis", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"imsis": engine.ListBlockedIMSIs()})
	})

	mux.HandleFunc("POST /api/carrier-firewall/gt-prefixes", func(w http.ResponseWriter, r *http.Request) {
		var b prefixBody
		if json.NewDecoder(r.Body).Decode(&b) != nil || b.Prefix == "" {
			http.Error(w, "prefix required", http.StatusBadRequest)
			return
		}
		engine.AddGTPrefix(b.Prefix)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("DELETE /api/carrier-firewall/gt-prefixes/{prefix}", func(w http.ResponseWriter, r *http.Request) {
		engine.RemoveGTPrefix(r.PathValue("prefix"))
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /api/carrier-firewall/gt-prefixes", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"prefixes": engine.ListGTPrefixes()})
	})

	slog.Info("HTTP listening", "addr", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		slog.Error("HTTP server error", "err", err)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
