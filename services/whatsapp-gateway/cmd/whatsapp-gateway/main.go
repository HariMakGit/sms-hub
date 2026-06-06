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
	"github.com/smshub/whatsapp-gateway/internal/config"
	"github.com/smshub/whatsapp-gateway/internal/handler"
	"github.com/smshub/whatsapp-gateway/internal/publisher"

	_ "github.com/smshub/whatsapp-gateway/internal/metrics"
)

func main() {
	cfg := config.Load()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var pub *publisher.Publisher
	for i := range 30 {
		var err error
		pub, err = publisher.New(cfg.PulsarURL, cfg.IngestTopic)
		if err == nil {
			break
		}
		slog.Warn("whatsapp: pulsar not ready", "attempt", i+1, "err", err)
		select {
		case <-ctx.Done():
			os.Exit(1)
		case <-time.After(5 * time.Second):
		}
	}
	if pub == nil {
		slog.Error("whatsapp: could not connect to pulsar")
		os.Exit(1)
	}
	defer pub.Close()

	h := handler.New(pub, cfg)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /webhook", h.VerifyWebhook)
	mux.HandleFunc("POST /webhook", h.ReceiveWebhook)
	mux.HandleFunc("POST /api/whatsapp/send", h.SendMessage)
	mux.HandleFunc("POST /api/whatsapp/send-template", h.SendTemplate)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.Handle("GET /metrics", promhttp.Handler())

	srv := &http.Server{Addr: cfg.HTTPAddr, Handler: mux}
	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	slog.Info("whatsapp-gateway listening", "addr", cfg.HTTPAddr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("whatsapp: server error", "err", err)
		os.Exit(1)
	}
}
