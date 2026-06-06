package metrics

import "github.com/prometheus/client_golang/prometheus"

var (
	NormaliseTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "smshub_numint_normalise_total",
		Help: "Total normalisation requests.",
	}, []string{"result"})

	NetworkLookupTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "smshub_numint_network_lookup_total",
		Help: "Total network lookup requests.",
	}, []string{"result"})

	RequestDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "smshub_numint_request_duration_seconds",
		Help:    "HTTP request duration.",
		Buckets: prometheus.DefBuckets,
	}, []string{"endpoint"})
)

func init() {
	prometheus.MustRegister(NormaliseTotal, NetworkLookupTotal, RequestDuration)
}
