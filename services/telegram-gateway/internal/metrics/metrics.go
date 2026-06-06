package metrics

import "github.com/prometheus/client_golang/prometheus"

var (
	InboundTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "smshub_telegram_inbound_total",
		Help: "Total inbound Telegram messages received.",
	}, []string{"tenant_id"})

	OutboundTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "smshub_telegram_outbound_total",
		Help: "Total outbound Telegram messages sent.",
	}, []string{"result"})

	PublishErrorsTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "smshub_telegram_publish_errors_total",
		Help: "Total Pulsar publish errors.",
	})
)

func init() {
	prometheus.MustRegister(InboundTotal, OutboundTotal, PublishErrorsTotal)
}
