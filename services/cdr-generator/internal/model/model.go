package model

// MessageEnvelope mirrors the smpp-gateway publisher payload.
type MessageEnvelope struct {
	MessageUUID     string `json:"message_uuid"`
	TenantID        string `json:"tenant_id"`
	SourceAddr      string `json:"source_addr"`
	DestinationAddr string `json:"destination_addr"`
	Encoding        string `json:"encoding"`
	ReceivedAtMs    int64  `json:"received_at_ms"`
}

// DLREvent mirrors the delivery-manager publisher payload.
type DLREvent struct {
	MessageUUID      string `json:"message_uuid"`
	TenantID         string `json:"tenant_id"`
	CarrierID        string `json:"carrier_id"`
	CarrierMsgID     string `json:"carrier_msg_id"`
	CarrierSessionID string `json:"carrier_session_id"`
	SourceAddr       string `json:"source_addr"`
	DestinationAddr  string `json:"destination_addr"`
	Status           string `json:"status"`
	ErrorCode        string `json:"error_code"`
	DoneAtMs         int64  `json:"done_at_ms"`
}
