package metrics

import "github.com/prometheus/client_golang/prometheus"

var (
	InboundTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "smshub_viber_inbound_total",
		Help: "Total inbound Viber messages received.",
	}, []string{"tenant_id", "event"})

	OutboundTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "smshub_viber_outbound_total",
		Help: "Total outbound Viber messages sent.",
	}, []string{"result"})

	PublishErrorsTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "smshub_viber_publish_errors_total",
		Help: "Total Pulsar publish errors.",
	})
)

func init() {
	prometheus.MustRegister(InboundTotal, OutboundTotal, PublishErrorsTotal)
}
