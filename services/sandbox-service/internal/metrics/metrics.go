package metrics

import "github.com/prometheus/client_golang/prometheus"

var (
	// SubmittedTotal counts SUBMIT_SM PDUs received per session.
	SubmittedTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "sandbox",
		Name:      "messages_submitted_total",
		Help:      "Total SUBMIT_SM messages received, labelled by session.",
	}, []string{"session_id"})

	// DeliveredTotal counts successful DLR receipts sent per session.
	DeliveredTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "sandbox",
		Name:      "messages_delivered_total",
		Help:      "Total DELIVRD DLR receipts sent, labelled by session.",
	}, []string{"session_id"})

	// FailedTotal counts failed DLR receipts sent per session.
	FailedTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "sandbox",
		Name:      "messages_failed_total",
		Help:      "Total UNDELIV DLR receipts sent, labelled by session.",
	}, []string{"session_id"})

	// ActiveSessions tracks the current number of bound SMPP sessions.
	ActiveSessions = prometheus.NewGauge(prometheus.GaugeOpts{
		Namespace: "sandbox",
		Name:      "active_sessions",
		Help:      "Number of currently active SMPP sessions.",
	})
)

func init() {
	prometheus.MustRegister(
		SubmittedTotal,
		DeliveredTotal,
		FailedTotal,
		ActiveSessions,
	)
}
