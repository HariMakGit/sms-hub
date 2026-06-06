package model

// MessageEnvelope is the canonical ingest event published to Pulsar.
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

// ViberCallback is the inbound webhook payload from Viber.
type ViberCallback struct {
	Event     string `json:"event"`
	Timestamp int64  `json:"timestamp"`
	MessageToken int64 `json:"message_token"`
	Sender    struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"sender"`
	Message struct {
		Type string `json:"type"`
		Text string `json:"text"`
		ID   string `json:"media,omitempty"`
	} `json:"message"`
}
