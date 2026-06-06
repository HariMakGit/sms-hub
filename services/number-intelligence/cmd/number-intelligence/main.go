package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/smshub/number-intelligence/internal/config"
	"github.com/smshub/number-intelligence/internal/handler"

	_ "github.com/smshub/number-intelligence/internal/metrics"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	cfg := config.Load()
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()

	pool := connectDB(ctx, cfg.DBConnStr)
	defer pool.Close()

	h := handler.New(pool)

	mux := http.NewServeMux()
	h.Register(mux)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.Handle("GET /metrics", promhttp.Handler())

	go func() {
		slog.Info("HTTP listening", "addr", cfg.HTTPAddr)
		if err := http.ListenAndServe(cfg.HTTPAddr, mux); err != nil {
			slog.Error("HTTP server error", "err", err)
		}
	}()

	<-ctx.Done()
	slog.Info("shutdown complete")
}

func connectDB(ctx context.Context, dsn string) *pgxpool.Pool {
	for i := 1; i <= 30; i++ {
		pool, err := pgxpool.New(ctx, dsn)
		if err == nil {
			if err = pool.Ping(ctx); err == nil {
				slog.Info("PostgreSQL connected")
				return pool
			}
			pool.Close()
		}
		slog.Warn("PostgreSQL not ready, retrying", "attempt", i)
		select {
		case <-ctx.Done():
			os.Exit(1)
		case <-time.After(3 * time.Second):
		}
	}
	slog.Error("could not connect to PostgreSQL")
	os.Exit(1)
	return nil
}
