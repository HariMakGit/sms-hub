package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/apache/pulsar-client-go/pulsar"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/smshub/http-gateway/internal/auth"
	"github.com/smshub/http-gateway/internal/config"
	"github.com/smshub/http-gateway/internal/handler"
	"github.com/smshub/http-gateway/internal/limiter"
	"github.com/smshub/http-gateway/internal/publisher"

	_ "github.com/smshub/http-gateway/internal/metrics" // registers Prometheus collectors via init()
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})))

	cfg := config.Load()

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()

	pulsarClient := connectPulsarClient(ctx, cfg.PulsarURL)
	defer pulsarClient.Close()

	pub, err := publisher.New(pulsarClient, cfg.IngestTopic)
	if err != nil {
		slog.Error("failed to create publisher", "err", err)
		os.Exit(1)
	}
	defer pub.Close()

	var authClient *auth.Client
	if cfg.AuthServiceURL != "" {
		authClient = auth.NewClient(cfg.AuthServiceURL,
			time.Duration(cfg.AuthCacheTTLSec)*time.Second)
		slog.Info("auth enabled", "url", cfg.AuthServiceURL)
	} else {
		slog.Warn("AUTH_SERVICE_URL not set — using dev bypass", "default_tenant", cfg.DefaultTenantID)
	}

	lim := limiter.NewMap(cfg.DefaultTPS)

	h := handler.New(pub, authClient, lim, cfg)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/messages", h.Send)
	mux.HandleFunc("POST /v2/messages/batch", h.SendBatch)
	mux.HandleFunc("GET /v2/messages/{uuid}", h.GetMessage)
	mux.HandleFunc("POST /v2/inbound", h.InboundWebhook)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.Handle("GET /metrics", promhttp.Handler())

	go serveHTTP(cfg.HTTPAddr, mux)

	<-ctx.Done()
	slog.Info("shutdown complete")
}

// connectPulsarClient creates a Pulsar client, retrying up to 30 times with 5 s delay.
func connectPulsarClient(ctx context.Context, url string) pulsar.Client {
	slog.Info("connecting to Pulsar", "url", url)
	const retryDelay = 5 * time.Second

	for attempt := 1; attempt <= 30; attempt++ {
		client, err := pulsar.NewClient(pulsar.ClientOptions{
			URL:               url,
			OperationTimeout:  10 * time.Second,
			ConnectionTimeout: 10 * time.Second,
		})
		if err == nil {
			slog.Info("Pulsar client ready")
			return client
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
	slog.Error("could not connect to Pulsar after 30 attempts")
	os.Exit(1)
	return nil
}

func serveHTTP(addr string, mux *http.ServeMux) {
	slog.Info("HTTP listening", "addr", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		slog.Error("HTTP server error", "err", err)
	}
}
