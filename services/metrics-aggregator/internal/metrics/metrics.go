package metrics

import "github.com/prometheus/client_golang/prometheus"

var (
	ScrapeTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "smshub_aggregator_scrape_total",
		Help: "Total Prometheus scrape attempts.",
	}, []string{"result"})

	RowsWrittenTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "smshub_aggregator_rows_written_total",
		Help: "Total metric rows written to ClickHouse.",
	})

	CollectDurationSeconds = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "smshub_aggregator_collect_duration_seconds",
		Help:    "Duration of each collect cycle.",
		Buckets: prometheus.DefBuckets,
	})
)

func init() {
	prometheus.MustRegister(ScrapeTotal, RowsWrittenTotal, CollectDurationSeconds)
}
