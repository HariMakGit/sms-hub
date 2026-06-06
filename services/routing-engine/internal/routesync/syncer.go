// Package routesync periodically fetches the active route table from config-service
// and hot-reloads the router so route changes take effect without a restart.
package routesync

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/smshub/routing-engine/internal/metrics"
	"github.com/smshub/routing-engine/internal/model"
	"github.com/smshub/routing-engine/internal/router"
)

// Syncer polls the config-service export endpoint and reloads routes on change.
type Syncer struct {
	url      string // e.g. http://config-service:8080/api/routes/export
	interval time.Duration
	router   *router.Router
	client   *http.Client
}

func New(configServiceURL string, interval time.Duration, r *router.Router) *Syncer {
	return &Syncer{
		url:      configServiceURL + "/api/routes/export",
		interval: interval,
		router:   r,
		client:   &http.Client{Timeout: 10 * time.Second},
	}
}

// RunOnce performs a single fetch-and-reload. Returns an error if the fetch fails.
// Call this at startup before the main sync loop.
func (s *Syncer) RunOnce(ctx context.Context) error {
	routes, err := s.fetch(ctx)
	if err != nil {
		return err
	}
	s.router.Update(routes)
	return nil
}

// Run runs the sync loop until ctx is cancelled.
func (s *Syncer) Run(ctx context.Context) {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.RunOnce(ctx); err != nil {
				slog.Warn("route sync failed", "err", err)
				metrics.RouteSyncsTotal.WithLabelValues("error").Inc()
			}
		}
	}
}

func (s *Syncer) fetch(ctx context.Context) ([]model.Route, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", s.url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("config-service returned %d: %s", resp.StatusCode, body)
	}

	var routes []model.Route
	if err := json.NewDecoder(resp.Body).Decode(&routes); err != nil {
		return nil, fmt.Errorf("decode routes: %w", err)
	}

	active := 0
	for _, r := range routes {
		if r.Active {
			active++
		}
	}
	slog.Info("route sync ok", "total", len(routes), "active", active)
	metrics.RouteSyncsTotal.WithLabelValues("ok").Inc()
	return routes, nil
}
