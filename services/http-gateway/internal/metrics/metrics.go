package metrics

import "github.com/prometheus/client_golang/prometheus"

var (
	// RequestsTotal counts all HTTP requests by endpoint and response status class.
	RequestsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "http_gateway",
		Name:      "requests_total",
		Help:      "Total number of HTTP requests handled, by endpoint and status.",
	}, []string{"endpoint", "status"})

	// RequestDuration observes HTTP request latency by endpoint.
	RequestDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "http_gateway",
		Name:      "request_duration_seconds",
		Help:      "HTTP request latency in seconds, by endpoint.",
		Buckets:   prometheus.DefBuckets,
	}, []string{"endpoint"})

	// RateLimitedTotal counts requests rejected by the rate limiter, by tenant.
	RateLimitedTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "http_gateway",
		Name:      "rate_limited_total",
		Help:      "Total requests rejected by the per-key rate limiter.",
	}, []string{"tenant_id"})

	// AuthFailuresTotal counts authentication failures.
	AuthFailuresTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: "http_gateway",
		Name:      "auth_failures_total",
		Help:      "Total authentication failures (invalid or missing API key).",
	})

	// PublishErrorsTotal counts Pulsar publish failures by endpoint.
	PublishErrorsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "http_gateway",
		Name:      "publish_errors_total",
		Help:      "Total Pulsar publish failures, by endpoint.",
	}, []string{"endpoint"})
)

func init() {
	prometheus.MustRegister(
		RequestsTotal,
		RequestDuration,
		RateLimitedTotal,
		AuthFailuresTotal,
		PublishErrorsTotal,
	)
}
