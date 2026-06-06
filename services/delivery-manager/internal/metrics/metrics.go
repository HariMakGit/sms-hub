package metrics

import "github.com/prometheus/client_golang/prometheus"

var (
	DispatchedTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "delivery_manager",
		Name:      "messages_dispatched_total",
		Help:      "Total messages successfully submitted to a carrier.",
	}, []string{"carrier_id"})

	SubmitErrorsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "delivery_manager",
		Name:      "submit_errors_total",
		Help:      "Total SUBMIT_SM failures by reason.",
	}, []string{"carrier_id", "reason"}) // reason: throttled | error | unavailable

	DLRReceivedTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "delivery_manager",
		Name:      "dlr_received_total",
		Help:      "Total DLR receipts received from carriers.",
	}, []string{"carrier_id", "status"})

	DLRPublishErrorsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "delivery_manager",
		Name:      "dlr_publish_errors_total",
		Help:      "Total DLR events that could not be published to Pulsar.",
	}, []string{"carrier_id"})

	DLRUnknownTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: "delivery_manager",
		Name:      "dlr_unknown_total",
		Help:      "Total DLR receipts with no matching pending_dlr record.",
	})

	DispatchLatency = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "delivery_manager",
		Name:      "dispatch_latency_seconds",
		Help:      "Time from consuming a routing decision to getting a carrier submit_sm_resp.",
		Buckets:   []float64{.05, .1, .25, .5, 1, 2.5, 5, 10},
	}, []string{"carrier_id"})

	CarrierReconnectsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "delivery_manager",
		Name:      "carrier_reconnects_total",
		Help:      "Total SMPP reconnect attempts per carrier.",
	}, []string{"carrier_id"})

	ExpiredDLRCleaned = prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: "delivery_manager",
		Name:      "expired_dlr_cleaned_total",
		Help:      "Total expired pending_dlr rows deleted by the cleanup goroutine.",
	})
)

func init() {
	prometheus.MustRegister(
		DispatchedTotal,
		SubmitErrorsTotal,
		DLRReceivedTotal,
		DLRPublishErrorsTotal,
		DLRUnknownTotal,
		DispatchLatency,
		CarrierReconnectsTotal,
		ExpiredDLRCleaned,
	)
}
