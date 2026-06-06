package collector

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/smshub/metrics-aggregator/internal/scraper"
	"github.com/smshub/metrics-aggregator/internal/store"
)

// queries maps PromQL queries to MetricName labels.
var queries = []struct {
	promQL     string
	metricName string
	tenantLabel string
	serviceLabel string
}{
	{"smshub_ingest_total", "messages_ingested", "tenant_id", ""},
	{"smshub_dlr_total", "dlr_events", "tenant_id", ""},
	{"smshub_fraud_decisions_total", "fraud_decisions", "tenant_id", ""},
	{"smshub_firewall_messages_total", "firewall_decisions", "tenant_id", ""},
	{"smshub_request_duration_seconds_count", "http_requests", "", ""},
}

// Collector scrapes Prometheus and writes business metrics to ClickHouse.
type Collector struct {
	scraper *scraper.Scraper
	store   *store.Store
}

func New(s *scraper.Scraper, st *store.Store) *Collector {
	return &Collector{scraper: s, store: st}
}

// Collect runs one scrape+write cycle.
func (c *Collector) Collect(ctx context.Context) (int, error) {
	now := time.Now()
	var rows []store.MetricRow

	for _, q := range queries {
		samples, err := c.scraper.QueryInstant(ctx, q.promQL)
		if err != nil {
			slog.Warn("scrape query failed", "query", q.promQL, "err", err)
			continue
		}
		for _, s := range samples {
			tenantID := s.Labels[q.tenantLabel]
			if tenantID == "" {
				tenantID = "unknown"
			}
			serviceName := s.Labels["job"]
			if serviceName == "" {
				serviceName = "unknown"
			}

			// Copy remaining labels
			extra := make(map[string]string, len(s.Labels))
			for k, v := range s.Labels {
				if k != "__name__" && k != q.tenantLabel && k != "job" {
					extra[k] = v
				}
			}
			_, _ = json.Marshal(extra) // validate serialisable

			rows = append(rows, store.MetricRow{
				Timestamp:   now,
				ServiceName: serviceName,
				TenantID:    tenantID,
				MetricName:  q.metricName,
				Labels:      extra,
				Value:       s.Value,
			})
		}
	}

	if err := c.store.WriteBatch(ctx, rows); err != nil {
		return 0, err
	}
	return len(rows), nil
}
