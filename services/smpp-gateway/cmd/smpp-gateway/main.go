package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/smshub/smpp-gateway/internal/config"
	"github.com/smshub/smpp-gateway/internal/dlr"
	"github.com/smshub/smpp-gateway/internal/gateway"
	"github.com/smshub/smpp-gateway/internal/publisher"
	"github.com/smshub/smpp-gateway/internal/registry"

	_ "github.com/smshub/smpp-gateway/internal/metrics" // registers Prometheus collectors via init()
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

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()

	reg := registry.New()

	pub := connectPulsar(ctx, cfg)
	defer pub.Close()

	disp := connectDLRDispatcher(ctx, cfg, reg)
	if disp != nil {
		defer disp.Close()
		go disp.Run(ctx)
	}

	go serveHTTP(cfg.HTTPAddr)

	srv := gateway.NewServer(cfg, pub, reg)
	if err := srv.Listen(ctx); err != nil {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}

	slog.Info("shutdown complete")
}

func connectPulsar(ctx context.Context, cfg *config.Config) *publisher.Publisher {
	slog.Info("connecting to Pulsar", "url", cfg.PulsarURL, "topic", cfg.PulsarTopic)
	const retryDelay = 5 * time.Second

	for attempt := 1; attempt <= 30; attempt++ {
		pub, err := publisher.New(cfg.PulsarURL, cfg.PulsarTopic)
		if err == nil {
			slog.Info("Pulsar publisher ready")
			return pub
		}
		slog.Warn("Pulsar not ready, retrying",
			"attempt", attempt, "retry_in", retryDelay, "err", err)
		select {
		case <-ctx.Done():
			slog.Error("context cancelled while connecting to Pulsar")
			os.Exit(1)
		case <-time.After(retryDelay):
		}
	}
	slog.Error("could not connect to Pulsar after retries")
	os.Exit(1)
	return nil
}

// connectDLRDispatcher connects to delivery.dlr with retry. Returns nil if DLR_TOPIC is empty.
func connectDLRDispatcher(ctx context.Context, cfg *config.Config, reg *registry.Registry) *dlr.Dispatcher {
	if cfg.DLRTopic == "" {
		return nil
	}

	slog.Info("connecting DLR dispatcher", "topic", cfg.DLRTopic, "subscription", cfg.DLRSubscription)
	const retryDelay = 5 * time.Second

	for attempt := 1; attempt <= 30; attempt++ {
		d, err := dlr.New(cfg.PulsarURL, cfg.DLRTopic, cfg.DLRSubscription, reg)
		if err == nil {
			slog.Info("DLR dispatcher ready")
			return d
		}
		slog.Warn("DLR dispatcher not ready, retrying",
			"attempt", attempt, "retry_in", retryDelay, "err", err)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(retryDelay):
		}
	}
	slog.Error("could not create DLR dispatcher after retries — DLRs will not be pushed to ESMEs")
	return nil
}

func serveHTTP(addr string) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.Handle("GET /metrics", promhttp.Handler())
	slog.Info("HTTP listening", "addr", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		slog.Error("HTTP server error", "err", err)
	}
}
