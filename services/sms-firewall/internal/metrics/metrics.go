package metrics

import "github.com/prometheus/client_golang/prometheus"

var (
	MessagesEvaluatedTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "smshub_firewall_messages_total",
		Help: "Total messages evaluated by the firewall.",
	}, []string{"tenant_id", "action"})

	ProcessingSeconds = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "smshub_firewall_processing_seconds",
		Help:    "Time spent evaluating each message.",
		Buckets: prometheus.DefBuckets,
	}, []string{"action"})

	RuleMatchTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "smshub_firewall_rule_match_total",
		Help: "Total messages blocked by rule type.",
	}, []string{"rule_type"})
)

func init() {
	prometheus.MustRegister(MessagesEvaluatedTotal, ProcessingSeconds, RuleMatchTotal)
}
