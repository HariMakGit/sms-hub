package model

// MessageEnvelope is the event published by smpp-gateway to ingest.smpp.raw.
type MessageEnvelope struct {
	MessageUUID      string            `json:"message_uuid"`
	TenantID         string            `json:"tenant_id"`
	SourceAddr       string            `json:"source_addr"`
	DestinationAddr  string            `json:"destination_addr"`
	ShortMessage     string            `json:"short_message"`
	Encoding         string            `json:"encoding"`
	Protocol         string            `json:"protocol"`
	ReceivedAtMs     int64             `json:"received_at_ms"`
	CarrierSessionID string            `json:"carrier_session_id"`
	Metadata         map[string]string `json:"metadata,omitempty"`
}

// FraudDecision is the event published to fraud.decisions.
type FraudDecision struct {
	MessageUUID string `json:"message_uuid"`
	TenantID    string `json:"tenant_id"`
	SourceAddr  string `json:"source_addr"`
	DestAddr    string `json:"destination_addr"`
	Action      string `json:"action"`       // "ALLOW" or "BLOCK"
	Reason      string `json:"reason"`       // "" / "VELOCITY" / "GREY_ROUTE" / "PUMPING"
	Score       int    `json:"score"`        // 0-100
	DecidedAtMs int64  `json:"decided_at_ms"`
}
