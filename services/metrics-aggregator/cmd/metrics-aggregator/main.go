package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/smshub/metrics-aggregator/internal/collector"
	"github.com/smshub/metrics-aggregator/internal/config"
	"github.com/smshub/metrics-aggregator/internal/metrics"
	"github.com/smshub/metrics-aggregator/internal/scraper"
	"github.com/smshub/metrics-aggregator/internal/store"

	_ "github.com/smshub/metrics-aggregator/internal/metrics"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	cfg := config.Load()
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()

	st := connectClickHouse(ctx, cfg)
	defer st.Close()

	if err := st.EnsureSchema(ctx); err != nil {
		slog.Error("ClickHouse schema init failed", "err", err)
		os.Exit(1)
	}

	sc := scraper.New(cfg.PrometheusURL)
	coll := collector.New(sc, st)

	var lastScrape atomic.Value
	var totalRows atomic.Int64
	lastScrape.Store(time.Time{})

	go serveHTTP(cfg.HTTPAddr, &lastScrape, &totalRows)

	ticker := time.NewTicker(time.Duration(cfg.ScrapeIntervalSec) * time.Second)
	defer ticker.Stop()

	slog.Info("metrics-aggregator ready", "interval_sec", cfg.ScrapeIntervalSec)
	for {
		select {
		case <-ctx.Done():
			slog.Info("shutdown complete")
			return
		case <-ticker.C:
			start := time.Now()
			n, err := coll.Collect(ctx)
			elapsed := time.Since(start).Seconds()
			metrics.CollectDurationSeconds.Observe(elapsed)
			if err != nil {
				metrics.ScrapeTotal.WithLabelValues("error").Inc()
				slog.Error("collect failed", "err", err)
				continue
			}
			metrics.ScrapeTotal.WithLabelValues("success").Inc()
			metrics.RowsWrittenTotal.Add(float64(n))
			totalRows.Add(int64(n))
			lastScrape.Store(time.Now())
			slog.Info("collect done", "rows", n, "elapsed_ms", int(elapsed*1000))
		}
	}
}

func connectClickHouse(ctx context.Context, cfg *config.Config) *store.Store {
	for i := 1; i <= 30; i++ {
		st, err := store.New(ctx, cfg.ClickHouseAddr, cfg.ClickHouseDB, cfg.ClickHouseUser, cfg.ClickHousePassword)
		if err == nil {
			slog.Info("ClickHouse connected")
			return st
		}
		slog.Warn("ClickHouse not ready, retrying", "attempt", i, "err", err)
		select {
		case <-ctx.Done():
			os.Exit(1)
		case <-time.After(5 * time.Second):
		}
	}
	slog.Error("could not connect to ClickHouse")
	os.Exit(1)
	return nil
}

func serveHTTP(addr string, lastScrape *atomic.Value, totalRows *atomic.Int64) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.Handle("GET /metrics", promhttp.Handler())
	mux.HandleFunc("GET /api/metrics/status", func(w http.ResponseWriter, r *http.Request) {
		t, _ := lastScrape.Load().(time.Time)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"last_scrape_at": t,
			"total_rows":     totalRows.Load(),
		})
	})
	slog.Info("HTTP listening", "addr", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		slog.Error("HTTP server error", "err", err)
	}
}
