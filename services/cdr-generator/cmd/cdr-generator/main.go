package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/apache/pulsar-client-go/pulsar"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/smshub/cdr-generator/internal/config"
	"github.com/smshub/cdr-generator/internal/consumer"
	_ "github.com/smshub/cdr-generator/internal/metrics"
	"github.com/smshub/cdr-generator/internal/store"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})))

	cfg, err := config.Load()
	if err != nil {
		slog.Error("config error", "err", err)
		os.Exit(1)
	}
	slog.Info("config loaded", "concurrency", cfg.MaxConcurrency)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()

	st := connectDB(ctx, cfg)
	defer st.Close()

	pulsarClient := connectPulsar(ctx, cfg.PulsarURL)
	defer pulsarClient.Close()

	ingestCons, err := consumer.NewIngest(pulsarClient, cfg, st)
	if err != nil {
		slog.Error("ingest consumer init failed", "err", err)
		os.Exit(1)
	}
	defer ingestCons.Close()

	dlrCons, err := consumer.NewDLR(pulsarClient, cfg, st)
	if err != nil {
		slog.Error("dlr consumer init failed", "err", err)
		os.Exit(1)
	}
	defer dlrCons.Close()

	go serveHTTP(cfg.HTTPAddr, st)

	slog.Info("cdr-generator ready",
		"ingest_topic", cfg.IngestTopic,
		"dlr_topic", cfg.DLRTopic,
	)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); ingestCons.Run(ctx) }()
	go func() { defer wg.Done(); dlrCons.Run(ctx) }()
	wg.Wait()

	slog.Info("shutdown complete")
}

func connectDB(ctx context.Context, cfg *config.Config) *store.Store {
	for i := 1; i <= 30; i++ {
		tctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		st, err := store.New(tctx, cfg.DatabaseDSN)
		cancel()
		if err == nil {
			slog.Info("PostgreSQL connected")
			return st
		}
		slog.Warn("PostgreSQL not ready, retrying", "attempt", i, "err", err)
		select {
		case <-ctx.Done():
			os.Exit(1)
		case <-time.After(3 * time.Second):
		}
	}
	slog.Error("could not connect to PostgreSQL after retries")
	os.Exit(1)
	return nil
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

func serveHTTP(addr string, st *store.Store) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.Handle("GET /metrics", promhttp.Handler())
	mux.HandleFunc("GET /cdrs/{uuid}", func(w http.ResponseWriter, r *http.Request) {
		uuid := r.PathValue("uuid")
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		cdr, found, err := st.Lookup(ctx, uuid)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if !found {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(cdr)
	})

	slog.Info("HTTP listening", "addr", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		slog.Error("HTTP server error", "err", err)
	}
}
