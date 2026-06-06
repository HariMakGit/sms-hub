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

	"github.com/smshub/fraud-detection/internal/config"
	"github.com/smshub/fraud-detection/internal/consumer"
	"github.com/smshub/fraud-detection/internal/model"
	"github.com/smshub/fraud-detection/internal/publisher"
	"github.com/smshub/fraud-detection/internal/rules"
	"github.com/smshub/fraud-detection/internal/store"

	_ "github.com/smshub/fraud-detection/internal/metrics" // registers Prometheus collectors
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})))

	cfg := config.Load()
	slog.Info("config loaded",
		"ingest_topic", cfg.IngestTopic,
		"velocity_limit", cfg.VelocityLimit,
		"pumping_limit", cfg.PumpingLimit,
	)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()

	valkeyStore := store.NewValkeyStore(cfg.ValkeyAddr)
	waitValkey(ctx, valkeyStore)
	defer valkeyStore.Close()

	pulsarClient := connectPulsar(ctx, cfg.PulsarURL)
	defer pulsarClient.Close()

	pub, err := publisher.New(pulsarClient, cfg.DecisionsTopic)
	if err != nil {
		slog.Error("publisher init failed", "err", err)
		os.Exit(1)
	}
	defer pub.Close()

	engine := rules.NewEngine(valkeyStore, cfg.VelocityLimit, cfg.PumpingLimit)

	cons, err := consumer.New(
		pulsarClient,
		cfg.IngestTopic,
		cfg.IngestSub,
		cfg.MaxConcurrency,
		engine,
		pub,
	)
	if err != nil {
		slog.Error("consumer init failed", "err", err)
		os.Exit(1)
	}

	go serveHTTP(cfg.HTTPAddr, engine, valkeyStore)

	slog.Info("fraud-detection ready",
		"ingest", cfg.IngestTopic,
		"decisions", cfg.DecisionsTopic,
	)
	cons.Run(ctx) // blocks until ctx cancelled; drains in-flight messages before returning
	slog.Info("shutdown complete")
}

func waitValkey(ctx context.Context, s *store.ValkeyStore) {
	for i := 1; i <= 30; i++ {
		if err := s.Ping(ctx); err == nil {
			slog.Info("Valkey connected")
			return
		}
		slog.Warn("Valkey not ready, retrying", "attempt", i)
		select {
		case <-ctx.Done():
			os.Exit(1)
		case <-time.After(3 * time.Second):
		}
	}
	slog.Error("could not connect to Valkey after retries")
	os.Exit(1)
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
	slog.Error("could not connect to Pulsar after retries")
	os.Exit(1)
	return nil
}

func serveHTTP(addr string, engine *rules.Engine, s *store.ValkeyStore) {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	mux.Handle("GET /metrics", promhttp.Handler())

	// POST /api/fraud/check — synchronous evaluation without publishing
	mux.HandleFunc("POST /api/fraud/check", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			SourceAddr      string `json:"source_addr"`
			DestinationAddr string `json:"destination_addr"`
			TenantID        string `json:"tenant_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		if req.TenantID == "" {
			http.Error(w, "tenant_id required", http.StatusBadRequest)
			return
		}
		env := model.MessageEnvelope{
			TenantID:        req.TenantID,
			SourceAddr:      req.SourceAddr,
			DestinationAddr: req.DestinationAddr,
		}
		decision := engine.Evaluate(r.Context(), env)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(decision)
	})

	// POST /api/fraud/grey-routes — add a prefix to the grey-route set
	mux.HandleFunc("POST /api/fraud/grey-routes", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Prefix string `json:"prefix"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Prefix == "" {
			http.Error(w, "invalid JSON or missing prefix", http.StatusBadRequest)
			return
		}
		if err := s.AddMember(r.Context(), "fraud:grey_routes", req.Prefix); err != nil {
			http.Error(w, "store error", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	// DELETE /api/fraud/grey-routes/{prefix} — remove a prefix
	mux.HandleFunc("DELETE /api/fraud/grey-routes/{prefix}", func(w http.ResponseWriter, r *http.Request) {
		prefix := r.PathValue("prefix")
		if prefix == "" {
			http.Error(w, "prefix required", http.StatusBadRequest)
			return
		}
		if err := s.RemMember(r.Context(), "fraud:grey_routes", prefix); err != nil {
			http.Error(w, "store error", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	// GET /api/fraud/grey-routes — list all prefixes
	mux.HandleFunc("GET /api/fraud/grey-routes", func(w http.ResponseWriter, r *http.Request) {
		members, err := s.Members(r.Context(), "fraud:grey_routes")
		if err != nil {
			http.Error(w, "store error", http.StatusInternalServerError)
			return
		}
		if members == nil {
			members = []string{}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"prefixes": members})
	})

	slog.Info("HTTP listening", "addr", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		slog.Error("HTTP server error", "err", err)
	}
}
