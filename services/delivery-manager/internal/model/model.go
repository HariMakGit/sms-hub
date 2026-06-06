package model

// RoutingDecision is received from the routing.decisions Pulsar topic.
// Mirrors routing-engine's model.RoutingDecision (including forwarded message fields).
type RoutingDecision struct {
	MessageUUID      string  `json:"message_uuid"`
	TenantID         string  `json:"tenant_id"`
	CarrierID        string  `json:"carrier_id"`
	RouteID          string  `json:"route_id"`
	CarrierSMPPHost  string  `json:"carrier_smpp_host"`
	CarrierSMPPPort  int32   `json:"carrier_smpp_port"`
	CostPerMessage   float64 `json:"cost_per_message"`
	CarrierCurrency  string  `json:"carrier_currency"`
	Strategy         string  `json:"strategy"`
	DecidedAtMs      int64   `json:"decided_at_ms"`
	SourceAddr       string  `json:"source_addr"`
	DestinationAddr  string  `json:"destination_addr"`
	ShortMessage     string  `json:"short_message"`
	Encoding         string  `json:"encoding"`
	CarrierSessionID string  `json:"carrier_session_id"` // smpp-gateway session; propagated for DLR dispatch
}

// DLREvent is published to the delivery.dlr Pulsar topic.
// Consumed by cdr-generator (CDR creation), billing-api (charge), and smpp-gateway (DLR push to ESME).
type DLREvent struct {
	MessageUUID      string `json:"message_uuid"`
	TenantID         string `json:"tenant_id"`
	CarrierID        string `json:"carrier_id"`
	CarrierMsgID     string `json:"carrier_msg_id"`
	CarrierSessionID string `json:"carrier_session_id"` // propagated from RoutingDecision
	SourceAddr       string `json:"source_addr"`
	DestinationAddr  string `json:"destination_addr"`
	Status           string `json:"status"`     // DELIVRD, UNDELIV, EXPIRED, REJECTD, ...
	ErrorCode        string `json:"error_code"` // 3-digit code from carrier receipt
	DoneAtMs         int64  `json:"done_at_ms"`
}
