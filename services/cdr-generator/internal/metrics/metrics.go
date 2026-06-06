package metrics

import "github.com/prometheus/client_golang/prometheus"

var (
	IngestTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "cdr_generator",
		Name:      "ingest_records_total",
		Help:      "Total CDR submit records written.",
	}, []string{"tenant_id"})

	DLRTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "cdr_generator",
		Name:      "dlr_records_total",
		Help:      "Total CDR DLR updates written.",
	}, []string{"tenant_id", "status"})

	StoreErrorsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "cdr_generator",
		Name:      "store_errors_total",
		Help:      "Total PostgreSQL write failures.",
	}, []string{"operation"}) // operation: submit | dlr

	ProcessingSeconds = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "cdr_generator",
		Name:      "processing_seconds",
		Help:      "Time to process and persist each message.",
		Buckets:   []float64{.001, .005, .01, .025, .05, .1, .25},
	}, []string{"operation"})
)

func init() {
	prometheus.MustRegister(
		IngestTotal,
		DLRTotal,
		StoreErrorsTotal,
		ProcessingSeconds,
	)
}
