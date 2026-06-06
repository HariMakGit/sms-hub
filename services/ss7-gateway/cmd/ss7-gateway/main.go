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

	"github.com/smshub/ss7-gateway/internal/config"
	"github.com/smshub/ss7-gateway/internal/m3ua"
	"github.com/smshub/ss7-gateway/internal/publisher"

	_ "github.com/smshub/ss7-gateway/internal/metrics"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	cfg := config.Load()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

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
		slog.Error("ss7: publisher init failed", "err", err)
		os.Exit(1)
	}
	defer pub.Close()

	if cfg.PointCode == "" {
		slog.Warn("ss7: SS7_POINT_CODE not set, running in mock mode (no M3UA TCP listener)")
	}

	srv := m3ua.NewServer(pub, cfg.PointCode, cfg.DefaultTenantID)

	if cfg.PointCode != "" {
		go func() {
			if err := srv.Serve(ctx, cfg.M3UAAddr); err != nil {
				slog.Error("ss7: M3UA server exited", "err", err)
			}
		}()
		slog.Info("ss7-gateway: M3UA TCP ready", "addr", cfg.M3UAAddr,
			"note", "production requires SCTP; TCP used for local dev")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.Handle("GET /metrics", promhttp.Handler())
	mux.HandleFunc("GET /api/ss7/status", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"point_code":        cfg.PointCode,
			"network_indicator": cfg.NetworkIndicator,
			"mock_mode":         cfg.PointCode == "",
			"transport":         "TCP (SCTP required for production)",
		})
	})

	httpSrv := &http.Server{Addr: cfg.HTTPAddr, Handler: mux}
	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutCtx)
	}()

	slog.Info("ss7-gateway listening", "http", cfg.HTTPAddr, "m3ua", cfg.M3UAAddr)
	if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("ss7: HTTP server error", "err", err)
		os.Exit(1)
	}
}
