package metrics

import "github.com/prometheus/client_golang/prometheus"

var (
	InboundTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "smshub_diameter_inbound_total",
		Help: "Total inbound Diameter SMS messages received.",
	}, []string{"tenant_id", "command"})

	OutboundTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "smshub_diameter_outbound_total",
		Help: "Total outbound Diameter SMS messages sent.",
	}, []string{"result"})

	PublishErrorsTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "smshub_diameter_publish_errors_total",
		Help: "Total Pulsar publish errors.",
	})

	PeerConnectionsTotal = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "smshub_diameter_peer_connections",
		Help: "Current active Diameter peer connections.",
	})
)

func init() {
	prometheus.MustRegister(InboundTotal, OutboundTotal, PublishErrorsTotal, PeerConnectionsTotal)
}
