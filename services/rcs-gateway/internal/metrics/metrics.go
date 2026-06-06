package metrics

import "github.com/prometheus/client_golang/prometheus"

var (
	InboundTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "smshub_rcs_inbound_total",
		Help: "Total inbound RCS messages received.",
	}, []string{"tenant_id"})

	OutboundTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "smshub_rcs_outbound_total",
		Help: "Total outbound RCS messages attempted.",
	}, []string{"result", "fallback"})

	PublishErrorsTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "smshub_rcs_publish_errors_total",
		Help: "Total Pulsar publish errors.",
	})
)

func init() {
	prometheus.MustRegister(InboundTotal, OutboundTotal, PublishErrorsTotal)
}
