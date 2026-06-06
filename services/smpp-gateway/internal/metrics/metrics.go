package metrics

import "github.com/prometheus/client_golang/prometheus"

var (
	ActiveSessions = prometheus.NewGauge(prometheus.GaugeOpts{
		Namespace: "smpp_gateway",
		Name:      "active_sessions",
		Help:      "Number of currently active SMPP sessions.",
	})

	SubmittedTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "smpp_gateway",
		Name:      "messages_submitted_total",
		Help:      "Total SUBMIT_SM messages published to Pulsar.",
	}, []string{"tenant_id"})

	ThrottledTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "smpp_gateway",
		Name:      "messages_throttled_total",
		Help:      "Total SUBMIT_SM messages rejected by the TPS limiter.",
	}, []string{"tenant_id"})

	PublishErrorsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "smpp_gateway",
		Name:      "publish_errors_total",
		Help:      "Total Pulsar publish failures.",
	}, []string{"tenant_id"})

	DlrDispatchedTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "smpp_gateway",
		Name:      "dlr_dispatched_total",
		Help:      "Total DELIVER_SM DLR PDUs sent back to ESME sessions.",
	}, []string{"tenant_id", "status"})

	DlrDroppedTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: "smpp_gateway",
		Name:      "dlr_dropped_total",
		Help:      "Total DLR events dropped because the originating session is no longer connected.",
	})

	BindsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "smpp_gateway",
		Name:      "binds_total",
		Help:      "Total bind attempts.",
	}, []string{"result"}) // result: ok | rejected
)

func init() {
	prometheus.MustRegister(
		ActiveSessions,
		SubmittedTotal,
		ThrottledTotal,
		PublishErrorsTotal,
		DlrDispatchedTotal,
		DlrDroppedTotal,
		BindsTotal,
	)
}
