package metrics

import "github.com/prometheus/client_golang/prometheus"

var (
	RoutedTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "routing_engine",
		Name:      "messages_routed_total",
		Help:      "Total messages successfully routed and published.",
	}, []string{"tenant_id", "strategy", "carrier_id"})

	NoRouteTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "routing_engine",
		Name:      "no_route_total",
		Help:      "Total messages dropped because no matching route was found.",
	}, []string{"tenant_id"})

	ThrottledTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "routing_engine",
		Name:      "throttled_total",
		Help:      "Total messages dropped because all matching carriers were over quota.",
	}, []string{"tenant_id"})

	PublishErrorsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "routing_engine",
		Name:      "publish_errors_total",
		Help:      "Total Pulsar publish failures.",
	}, []string{"tenant_id"})

	ProcessingSeconds = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "routing_engine",
		Name:      "processing_seconds",
		Help:      "Routing decision latency in seconds.",
		Buckets:   []float64{.001, .005, .01, .025, .05, .1, .25, .5},
	}, []string{"tenant_id"})

	ActiveRoutes = prometheus.NewGauge(prometheus.GaugeOpts{
		Namespace: "routing_engine",
		Name:      "active_routes",
		Help:      "Number of active routes currently loaded.",
	})

	RouteSyncsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "routing_engine",
		Name:      "route_syncs_total",
		Help:      "Total route sync attempts from config-service.",
	}, []string{"result"}) // result: ok | error
)

func init() {
	prometheus.MustRegister(
		RoutedTotal,
		NoRouteTotal,
		ThrottledTotal,
		PublishErrorsTotal,
		ProcessingSeconds,
		ActiveRoutes,
		RouteSyncsTotal,
	)
}
