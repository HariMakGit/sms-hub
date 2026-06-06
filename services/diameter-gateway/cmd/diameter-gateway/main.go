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

	"github.com/smshub/diameter-gateway/internal/config"
	"github.com/smshub/diameter-gateway/internal/diameter"
	"github.com/smshub/diameter-gateway/internal/publisher"

	_ "github.com/smshub/diameter-gateway/internal/metrics"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	cfg := config.Load()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Connect to Pulsar with retry.
	var pulsarClient pulsar.Client
	for i := 1; i <= 30; i++ {
		var err error
		pulsarClient, err = pulsar.NewClient(pulsar.ClientOptions{
			URL:               cfg.PulsarURL,
			OperationTimeout:  10 * time.Second,
			ConnectionTimeout: 10 * time.Second,
		})
		if err == nil {
			slog.Info("Pulsar connected")
			break
		}
		slog.Warn("Pulsar not ready", "attempt", i, "err", err)
		select {
		case <-ctx.Done():
			os.Exit(1)
		case <-time.After(5 * time.Second):
		}
	}
	if pulsarClient == nil {
		slog.Error("could not connect to Pulsar")
		os.Exit(1)
	}
	defer pulsarClient.Close()

	pub, err := publisher.New(pulsarClient, cfg.IngressTopic)
	if err != nil {
		slog.Error("diameter: publisher init failed", "err", err)
		os.Exit(1)
	}
	defer pub.Close()

	originHost := cfg.OriginHost
	if originHost == "" {
		slog.Warn("diameter: DIAMETER_ORIGIN_HOST not set, running in mock mode (no TCP listener)")
	}

	srv := diameter.NewServer(pub, originHost, cfg.OriginRealm, cfg.DefaultTenantID)

	// Start Diameter TCP server unless running in mock mode.
	if originHost != "" {
		go func() {
			if err := srv.Serve(ctx, cfg.DiameterAddr); err != nil {
				slog.Error("diameter: server exited", "err", err)
			}
		}()
		slog.Info("diameter-gateway: Diameter TCP ready", "addr", cfg.DiameterAddr)
	}

	// HTTP management.
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.Handle("GET /metrics", promhttp.Handler())
	mux.HandleFunc("GET /api/diameter/status", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"origin_host":  cfg.OriginHost,
			"origin_realm": cfg.OriginRealm,
			"mock_mode":    originHost == "",
		})
	})

	httpSrv := &http.Server{Addr: cfg.HTTPAddr, Handler: mux}
	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutCtx)
	}()

	slog.Info("diameter-gateway listening", "http", cfg.HTTPAddr, "diameter", cfg.DiameterAddr)
	if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("diameter: HTTP server error", "err", err)
		os.Exit(1)
	}
}
