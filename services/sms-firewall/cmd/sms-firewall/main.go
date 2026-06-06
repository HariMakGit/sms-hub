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

	"github.com/smshub/sms-firewall/internal/config"
	"github.com/smshub/sms-firewall/internal/consumer"
	"github.com/smshub/sms-firewall/internal/publisher"
	"github.com/smshub/sms-firewall/internal/rules"

	_ "github.com/smshub/sms-firewall/internal/metrics"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	cfg := config.Load()
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()

	pulsarClient := connectPulsar(ctx, cfg.PulsarURL)
	defer pulsarClient.Close()

	pub, err := publisher.New(pulsarClient, cfg.FilteredTopic)
	if err != nil {
		slog.Error("publisher init failed", "err", err)
		os.Exit(1)
	}
	defer pub.Close()

	engine := rules.NewEngine()

	cons, err := consumer.New(pulsarClient, cfg.IngestTopic, cfg.IngestSub, cfg.MaxConcurrency, engine, pub)
	if err != nil {
		slog.Error("consumer init failed", "err", err)
		os.Exit(1)
	}

	go serveHTTP(cfg.HTTPAddr, engine)

	slog.Info("sms-firewall ready", "ingest", cfg.IngestTopic, "filtered", cfg.FilteredTopic)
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

	type addrBody struct{ Addr string `json:"addr"` }
	type patternBody struct{ Pattern string `json:"pattern"` }

	mux.HandleFunc("POST /api/firewall/source-blocks", func(w http.ResponseWriter, r *http.Request) {
		var b addrBody
		if json.NewDecoder(r.Body).Decode(&b) != nil || b.Addr == "" {
			http.Error(w, "addr required", http.StatusBadRequest)
			return
		}
		engine.AddSourceBlock(b.Addr)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("DELETE /api/firewall/source-blocks/{addr}", func(w http.ResponseWriter, r *http.Request) {
		engine.RemoveSourceBlock(r.PathValue("addr"))
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /api/firewall/source-blocks", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"addrs": engine.ListSourceBlocks()})
	})

	mux.HandleFunc("POST /api/firewall/dest-blocks", func(w http.ResponseWriter, r *http.Request) {
		var b addrBody
		if json.NewDecoder(r.Body).Decode(&b) != nil || b.Addr == "" {
			http.Error(w, "addr required", http.StatusBadRequest)
			return
		}
		engine.AddDestBlock(b.Addr)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("DELETE /api/firewall/dest-blocks/{addr}", func(w http.ResponseWriter, r *http.Request) {
		engine.RemoveDestBlock(r.PathValue("addr"))
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /api/firewall/dest-blocks", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"addrs": engine.ListDestBlocks()})
	})

	mux.HandleFunc("POST /api/firewall/content-patterns", func(w http.ResponseWriter, r *http.Request) {
		var b patternBody
		if json.NewDecoder(r.Body).Decode(&b) != nil || b.Pattern == "" {
			http.Error(w, "pattern required", http.StatusBadRequest)
			return
		}
		engine.AddContentPattern(b.Pattern)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("DELETE /api/firewall/content-patterns/{pattern}", func(w http.ResponseWriter, r *http.Request) {
		engine.RemoveContentPattern(r.PathValue("pattern"))
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /api/firewall/content-patterns", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"patterns": engine.ListContentPatterns()})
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
