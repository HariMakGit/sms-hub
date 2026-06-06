package metrics

import "github.com/prometheus/client_golang/prometheus"

var (
	MessagesEvaluatedTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "smshub_carrier_firewall_messages_total",
		Help: "Total carrier messages evaluated.",
	}, []string{"tenant_id", "action"})

	ProcessingSeconds = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "smshub_carrier_firewall_processing_seconds",
		Help:    "Processing duration per message.",
		Buckets: prometheus.DefBuckets,
	}, []string{"action"})

	RuleMatchTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "smshub_carrier_firewall_rule_match_total",
		Help: "Total rule matches by type.",
	}, []string{"rule_type"})
)

func init() {
	prometheus.MustRegister(MessagesEvaluatedTotal, ProcessingSeconds, RuleMatchTotal)
}
