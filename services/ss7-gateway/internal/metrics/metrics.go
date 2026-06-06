package metrics

import "github.com/prometheus/client_golang/prometheus"

var (
	InboundTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "smshub_ss7_inbound_total",
		Help: "Total inbound SS7 SMS messages received.",
	}, []string{"tenant_id", "operation"})

	OutboundTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "smshub_ss7_outbound_total",
		Help: "Total outbound SS7 SMS messages sent.",
	}, []string{"result"})

	PublishErrorsTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "smshub_ss7_publish_errors_total",
		Help: "Total Pulsar publish errors.",
	})

	PeerConnectionsTotal = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "smshub_ss7_peer_connections",
		Help: "Current active M3UA peer connections.",
	})
)

func init() {
	prometheus.MustRegister(InboundTotal, OutboundTotal, PublishErrorsTotal, PeerConnectionsTotal)
}
