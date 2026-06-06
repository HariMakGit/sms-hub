package router

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/smshub/routing-engine/internal/metrics"
	"github.com/smshub/routing-engine/internal/model"
	"github.com/smshub/routing-engine/internal/quota"
)

var (
	ErrNoRoute      = errors.New("no route found for destination")
	ErrAllThrottled = errors.New("all matching carriers are throttled or over daily limit")
)

// Router selects a carrier route for an inbound message envelope.
// Routes can be hot-reloaded via Update() without restarting.
type Router struct {
	mu     sync.RWMutex
	routes []model.Route // sorted: longer prefix first, then lower priority number first
	quota  *quota.Enforcer
}

func New(routes []model.Route, q *quota.Enforcer) *Router {
	r := &Router{quota: q}
	r.Update(routes)
	return r
}

// Update replaces the active route table atomically.
// Safe to call from any goroutine while Select is running concurrently.
func (r *Router) Update(routes []model.Route) {
	sorted := sortActive(routes)
	r.mu.Lock()
	r.routes = sorted
	r.mu.Unlock()
	metrics.ActiveRoutes.Set(float64(len(sorted)))
	slog.Info("routes loaded", "active_routes", len(sorted))
}

// ActiveCount returns the number of currently loaded active routes.
func (r *Router) ActiveCount() int {
	r.mu.RLock()
	n := len(r.routes)
	r.mu.RUnlock()
	return n
}

// Snapshot returns a copy of the current route list (for admin endpoints).
func (r *Router) Snapshot() []model.Route {
	r.mu.RLock()
	out := make([]model.Route, len(r.routes))
	copy(out, r.routes)
	r.mu.RUnlock()
	return out
}

// Select picks the best carrier for env using the given strategy ("LCR", "WATERFALL", or "FIXED").
func (r *Router) Select(ctx context.Context, env model.MessageEnvelope, strategy string) (model.RoutingDecision, error) {
	r.mu.RLock()
	routes := r.routes
	r.mu.RUnlock()

	dest := normalizeE164(env.DestinationAddr)
	candidates := matchRoutes(routes, dest, env.TenantID)

	if len(candidates) == 0 {
		slog.Warn("no route", "dest", env.DestinationAddr, "tenant", env.TenantID)
		return model.RoutingDecision{}, ErrNoRoute
	}

	var chosen *model.Route
	var err error

	switch strategy {
	case "WATERFALL":
		chosen, err = r.selectWaterfall(ctx, candidates)
	case "FIXED":
		chosen, err = r.selectFixed(ctx, candidates)
	default: // LCR
		chosen, err = r.selectLCR(ctx, candidates)
	}
	if err != nil {
		return model.RoutingDecision{}, err
	}

	return model.RoutingDecision{
		MessageUUID:     env.MessageUUID,
		TenantID:        env.TenantID,
		CarrierID:       chosen.CarrierID,
		RouteID:         chosen.ID,
		CarrierSMPPHost: chosen.CarrierSMPPHost,
		CarrierSMPPPort: chosen.CarrierSMPPPort,
		CostPerMessage:  chosen.CostPerMessage,
		CarrierCurrency: chosen.Currency,
		Strategy:        strategy,
		DecidedAtMs:     time.Now().UnixMilli(),
		SourceAddr:      env.SourceAddr,
		DestinationAddr: env.DestinationAddr,
		ShortMessage:    env.ShortMessage,
		Encoding:        env.Encoding,
	}, nil
}

// matchRoutes returns all active routes at the longest matching prefix depth,
// filtered to routes whose tenant matches msgTenant.
func matchRoutes(routes []model.Route, dest, tenantID string) []model.Route {
	bestLen := -1
	for _, route := range routes {
		if !matchesTenant(route.TenantID, tenantID) {
			continue
		}
		if matchesPrefix(dest, route.DestinationPrefix) {
			if l := len(route.DestinationPrefix); l > bestLen {
				bestLen = l
			}
		}
	}
	if bestLen < 0 {
		return nil
	}

	var out []model.Route
	for _, route := range routes {
		if !matchesTenant(route.TenantID, tenantID) {
			continue
		}
		if len(route.DestinationPrefix) == bestLen && matchesPrefix(dest, route.DestinationPrefix) {
			out = append(out, route)
		}
	}
	return out
}

// selectLCR picks the cheapest route that is under quota.
func (r *Router) selectLCR(ctx context.Context, candidates []model.Route) (*model.Route, error) {
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].CostPerMessage < candidates[j].CostPerMessage
	})
	for i := range candidates {
		ok, err := r.checkQuota(ctx, &candidates[i])
		if err != nil {
			slog.Warn("quota check error", "carrier", candidates[i].CarrierID, "err", err)
			continue
		}
		if ok {
			return &candidates[i], nil
		}
		slog.Info("carrier throttled (LCR skip)", "carrier", candidates[i].CarrierID)
	}
	return nil, ErrAllThrottled
}

// selectWaterfall tries carriers in ascending priority order, falling back on throttle.
func (r *Router) selectWaterfall(ctx context.Context, candidates []model.Route) (*model.Route, error) {
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].Priority < candidates[j].Priority
	})
	for i := range candidates {
		ok, err := r.checkQuota(ctx, &candidates[i])
		if err != nil {
			slog.Warn("quota check error", "carrier", candidates[i].CarrierID, "err", err)
			continue
		}
		if ok {
			return &candidates[i], nil
		}
		slog.Info("carrier throttled (waterfall), trying next", "carrier", candidates[i].CarrierID)
	}
	return nil, ErrAllThrottled
}

// selectFixed uses the single highest-priority carrier with no fallback.
// If that carrier is throttled the message is rejected rather than rerouted.
func (r *Router) selectFixed(ctx context.Context, candidates []model.Route) (*model.Route, error) {
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].Priority < candidates[j].Priority
	})
	ok, err := r.checkQuota(ctx, &candidates[0])
	if err != nil {
		return nil, fmt.Errorf("quota check: %w", err)
	}
	if !ok {
		return nil, ErrAllThrottled
	}
	return &candidates[0], nil
}

func (r *Router) checkQuota(ctx context.Context, route *model.Route) (bool, error) {
	if ok, err := r.quota.AllowTPS(ctx, route.CarrierID, route.TPSLimit); err != nil || !ok {
		return false, err
	}
	if ok, err := r.quota.AllowDaily(ctx, route.CarrierID, route.DailyLimit); err != nil || !ok {
		return false, err
	}
	return true, nil
}

func sortActive(routes []model.Route) []model.Route {
	active := make([]model.Route, 0, len(routes))
	for _, r := range routes {
		if r.Active {
			active = append(active, r)
		}
	}
	sort.Slice(active, func(i, j int) bool {
		li, lj := len(active[i].DestinationPrefix), len(active[j].DestinationPrefix)
		if li != lj {
			return li > lj // longer prefix has higher priority
		}
		return active[i].Priority < active[j].Priority
	})
	return active
}

func normalizeE164(addr string) string {
	return strings.TrimPrefix(addr, "+")
}

func matchesPrefix(dest, prefix string) bool {
	if prefix == "" {
		return true
	}
	return strings.HasPrefix(dest, prefix)
}

func matchesTenant(routeTenant, msgTenant string) bool {
	return routeTenant == "" || routeTenant == msgTenant
}
