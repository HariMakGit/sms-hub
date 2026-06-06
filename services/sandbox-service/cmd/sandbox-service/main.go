package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/smshub/sandbox-service/internal/config"
	"github.com/smshub/sandbox-service/internal/handler"
	"github.com/smshub/sandbox-service/internal/session"
	"github.com/smshub/sandbox-service/internal/smpp"

	_ "github.com/smshub/sandbox-service/internal/metrics" // registers Prometheus collectors via init()
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})))

	cfg := config.Load()

	slog.Info("sandbox-service starting",
		"smpp_addr", cfg.SMPPAddr,
		"http_addr", cfg.HTTPAddr,
		"system_id", cfg.SystemID,
		"dlr_delay_ms", cfg.DLRDelayMs,
		"dlr_success_rate", cfg.DLRSuccessRate,
		"max_messages", cfg.MaxMessages,
	)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()

	defaultCfg := session.SessionConfig{
		DLRDelayMs:     cfg.DLRDelayMs,
		DLRSuccessRate: cfg.DLRSuccessRate,
	}
	mgr := session.NewManager(defaultCfg, cfg.MaxMessages)

	// Start HTTP management server.
	go serveHTTP(cfg.HTTPAddr, mgr)

	// Start SMPP server (blocks until ctx is cancelled).
	srv := smpp.NewServer(cfg, mgr)
	if err := srv.Listen(ctx); err != nil {
		slog.Error("SMPP server error", "err", err)
		os.Exit(1)
	}

	slog.Info("shutdown complete")
}

func serveHTTP(addr string, mgr *session.Manager) {
	mux := http.NewServeMux()

	h := handler.New(mgr)
	h.Register(mux)

	// Prometheus metrics endpoint.
	mux.Handle("GET /metrics", promhttp.Handler())

	slog.Info("HTTP management API listening", "addr", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		slog.Error("HTTP server error", "err", err)
		os.Exit(1)
	}
}
