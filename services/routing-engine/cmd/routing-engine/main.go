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

	"github.com/smshub/routing-engine/internal/config"
	"github.com/smshub/routing-engine/internal/consumer"
	"github.com/smshub/routing-engine/internal/publisher"
	"github.com/smshub/routing-engine/internal/quota"
	"github.com/smshub/routing-engine/internal/router"
	"github.com/smshub/routing-engine/internal/routesync"

	_ "github.com/smshub/routing-engine/internal/metrics" // registers Prometheus collectors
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
	slog.Info("config loaded", "strategy", cfg.Strategy, "concurrency", cfg.MaxConcurrency)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()

	quotaEnforcer := quota.New(cfg.ValkeyAddr)
	waitValkey(ctx, quotaEnforcer)
	defer quotaEnforcer.Close()

	pulsarClient := connectPulsar(ctx, cfg.PulsarURL)
	defer pulsarClient.Close()

	pub, err := publisher.New(pulsarClient, cfg.OutboundTopic)
	if err != nil {
		slog.Error("publisher init failed", "err", err)
		os.Exit(1)
	}
	defer pub.Close()

	// Build the router with static routes; routesync will update it if configured.
	r := router.New(cfg.Routes, quotaEnforcer)

	// If CONFIG_SERVICE_URL is set, fetch routes from config-service at startup
	// and start a background sync loop.
	if cfg.ConfigServiceURL != "" {
		syncer := routesync.New(cfg.ConfigServiceURL, cfg.RouteSyncInterval, r)
		slog.Info("syncing routes from config-service", "url", cfg.ConfigServiceURL)
		if err := syncer.RunOnce(ctx); err != nil {
			slog.Error("initial route sync failed", "err", err)
			os.Exit(1)
		}
		go syncer.Run(ctx)
	}

	cons, err := consumer.New(pulsarClient, cfg, r, pub)
	if err != nil {
		slog.Error("consumer init failed", "err", err)
		os.Exit(1)
	}

	go serveHTTP(cfg.HTTPAddr, r)

	slog.Info("routing engine ready",
		"inbound", cfg.InboundTopic,
		"outbound", cfg.OutboundTopic,
		"active_routes", r.ActiveCount(),
	)
	cons.Run(ctx) // blocks until ctx cancelled; drains in-flight messages before returning
	slog.Info("shutdown complete")
}

func waitValkey(ctx context.Context, q *quota.Enforcer) {
	for i := 1; i <= 30; i++ {
		if err := q.Ping(ctx); err == nil {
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

func serveHTTP(addr string, r *router.Router) {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	mux.Handle("GET /metrics", promhttp.Handler())

	mux.HandleFunc("GET /routes", func(w http.ResponseWriter, req *http.Request) {
		routes := r.Snapshot()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(routes)
	})

	mux.HandleFunc("GET /status", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"active_routes": r.ActiveCount(),
		})
	})

	slog.Info("HTTP listening", "addr", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		slog.Error("HTTP server error", "err", err)
	}
}
