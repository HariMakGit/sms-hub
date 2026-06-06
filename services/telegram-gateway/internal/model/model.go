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

// TelegramUpdate is a Telegram Bot API Update object (subset of fields).
type TelegramUpdate struct {
	UpdateID int64 `json:"update_id"`
	Message  *struct {
		MessageID int64 `json:"message_id"`
		From      *struct {
			ID        int64  `json:"id"`
			Username  string `json:"username"`
			FirstName string `json:"first_name"`
		} `json:"from"`
		Chat struct {
			ID int64 `json:"id"`
		} `json:"chat"`
		Date int64  `json:"date"`
		Text string `json:"text"`
	} `json:"message"`
}
