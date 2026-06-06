package metrics

import "github.com/prometheus/client_golang/prometheus"

var (
	InboundTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "smshub_whatsapp_inbound_total",
		Help: "Total inbound WhatsApp messages received.",
	}, []string{"tenant_id", "type"})

	OutboundTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "smshub_whatsapp_outbound_total",
		Help: "Total outbound WhatsApp messages sent.",
	}, []string{"result"})

	PublishErrorsTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "smshub_whatsapp_publish_errors_total",
		Help: "Total Pulsar publish errors.",
	})

	RequestDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "smshub_whatsapp_request_duration_seconds",
		Help:    "HTTP request duration.",
		Buckets: prometheus.DefBuckets,
	}, []string{"endpoint"})
)

func init() {
	prometheus.MustRegister(InboundTotal, OutboundTotal, PublishErrorsTotal, RequestDuration)
}
