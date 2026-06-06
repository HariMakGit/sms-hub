package model

// SendRequest is the body for POST /v2/messages.
type SendRequest struct {
	To       string            `json:"to"`
	From     string            `json:"from"`
	Text     string            `json:"text"`
	Encoding string            `json:"encoding,omitempty"`
	Metadata map[string]string `json:"metadata,omitempty"`
}

// SendResponse is returned for each successfully queued message.
type SendResponse struct {
	MessageUUID string `json:"message_uuid"`
	Status      string `json:"status"` // "queued"
}

// BatchSendRequest is the body for POST /v2/messages/batch.
type BatchSendRequest struct {
	Messages []SendRequest `json:"messages"`
}

// BatchSendResponse is returned for POST /v2/messages/batch.
type BatchSendResponse struct {
	Results []SendResponse `json:"results"`
}

// InboundRequest is the body for POST /v2/inbound (MO/DLR from carrier).
type InboundRequest struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Text  string `json:"text"`
	MsgID string `json:"msg_id,omitempty"`
}
