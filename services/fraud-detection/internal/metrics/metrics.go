package metrics

import "github.com/prometheus/client_golang/prometheus"

var (
	// MessagesEvaluated counts every message evaluated, labelled by tenant and outcome.
	MessagesEvaluated = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "fraud_detection",
		Name:      "messages_evaluated_total",
		Help:      "Total messages evaluated by the fraud engine.",
	}, []string{"tenant_id", "action"})

	// RuleTriggered counts how many times each rule fired a BLOCK.
	RuleTriggered = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "fraud_detection",
		Name:      "rule_triggered_total",
		Help:      "Total BLOCK decisions per rule.",
	}, []string{"rule"})

	// EvaluationSeconds measures the latency of a full fraud evaluation.
	EvaluationSeconds = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "fraud_detection",
		Name:      "evaluation_seconds",
		Help:      "Fraud evaluation latency in seconds.",
		Buckets:   []float64{.0005, .001, .005, .01, .025, .05, .1, .25},
	}, []string{"action"})
)

func init() {
	prometheus.MustRegister(
		MessagesEvaluated,
		RuleTriggered,
		EvaluationSeconds,
	)
}
