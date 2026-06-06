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

	"github.com/smshub/delivery-manager/internal/carrier"
	"github.com/smshub/delivery-manager/internal/config"
	"github.com/smshub/delivery-manager/internal/consumer"
	"github.com/smshub/delivery-manager/internal/metrics"
	"github.com/smshub/delivery-manager/internal/model"
	"github.com/smshub/delivery-manager/internal/publisher"
	"github.com/smshub/delivery-manager/internal/store"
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
	slog.Info("config loaded", "carriers", len(cfg.Carriers), "concurrency", cfg.MaxConcurrency)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()

	st := connectDB(ctx, cfg)
	defer st.Close()

	pulsarClient := connectPulsar(ctx, cfg.PulsarURL)
	defer pulsarClient.Close()

	pub, err := publisher.New(pulsarClient, cfg.OutboundTopic)
	if err != nil {
		slog.Error("publisher init failed", "err", err)
		os.Exit(1)
	}
	defer pub.Close()

	credMap := make(map[string]carrier.Credentials, len(cfg.Carriers))
	for _, c := range cfg.Carriers {
		credMap[c.CarrierID] = carrier.Credentials{
			SystemID: c.SystemID,
			Password: c.Password,
		}
	}

	dlrFn := makeDLRHandler(st, pub)
	pool := carrier.NewPool(credMap, dlrFn)
	defer pool.CloseAll()

	cons, err := consumer.New(pulsarClient, cfg, pool, st, pub)
	if err != nil {
		slog.Error("consumer init failed", "err", err)
		os.Exit(1)
	}

	go serveHTTP(cfg.HTTPAddr)
	go runExpiredDLRCleanup(ctx, st)

	slog.Info("delivery-manager ready",
		"inbound", cfg.InboundTopic,
		"outbound", cfg.OutboundTopic,
	)
	cons.Run(ctx) // blocks; drains in-flight workers before returning
	slog.Info("shutdown complete")
}

// makeDLRHandler returns a DLRHandler that looks up the original message in PostgreSQL,
// publishes a DLREvent to delivery.dlr, and removes the pending record.
func makeDLRHandler(st *store.Store, pub *publisher.Publisher) carrier.DLRHandler {
	return func(carrierMsgID, status, errorCode string) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		pending, found, err := st.Lookup(ctx, carrierMsgID)
		if err != nil {
			slog.Warn("DLR lookup error", "carrier_msg_id", carrierMsgID, "err", err)
			return
		}
		if !found {
			slog.Debug("DLR for unknown carrier_msg_id, ignoring", "carrier_msg_id", carrierMsgID)
			metrics.DLRUnknownTotal.Inc()
			return
		}

		metrics.DLRReceivedTotal.WithLabelValues(pending.CarrierID, status).Inc()

		event := model.DLREvent{
			MessageUUID:      pending.MessageUUID,
			TenantID:         pending.TenantID,
			CarrierID:        pending.CarrierID,
			CarrierMsgID:     carrierMsgID,
			CarrierSessionID: pending.CarrierSessionID,
			SourceAddr:       pending.SourceAddr,
			DestinationAddr:  pending.DestinationAddr,
			Status:           status,
			ErrorCode:        errorCode,
			DoneAtMs:         time.Now().UnixMilli(),
		}

		if err := pub.Publish(ctx, event); err != nil {
			slog.Warn("DLR publish failed", "msg_uuid", pending.MessageUUID, "err", err)
			metrics.DLRPublishErrorsTotal.WithLabelValues(pending.CarrierID).Inc()
			return
		}

		if err := st.Delete(ctx, carrierMsgID); err != nil {
			slog.Warn("pending_dlr delete failed", "carrier_msg_id", carrierMsgID, "err", err)
		}

		slog.Info("DLR processed",
			"msg_uuid", pending.MessageUUID,
			"status", status,
			"carrier", pending.CarrierID,
		)
	}
}

// runExpiredDLRCleanup periodically deletes pending_dlr rows whose TTL has elapsed.
func runExpiredDLRCleanup(ctx context.Context, st *store.Store) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			n, err := st.DeleteExpired(ctx)
			if err != nil {
				slog.Warn("expired DLR cleanup failed", "err", err)
				continue
			}
			if n > 0 {
				slog.Info("cleaned up expired pending DLRs", "count", n)
				metrics.ExpiredDLRCleaned.Add(float64(n))
			}
		}
	}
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
