package model

// MessageEnvelope is received from the ingest.smpp.raw Pulsar topic.
// Mirrors smpp-gateway's publisher.MessageEnvelope.
type MessageEnvelope struct {
	MessageUUID      string            `json:"message_uuid"`
	TenantID         string            `json:"tenant_id"`
	SourceAddr       string            `json:"source_addr"`
	DestinationAddr  string            `json:"destination_addr"`
	ShortMessage     string            `json:"short_message"`
	UserData         []byte            `json:"user_data,omitempty"`
	Encoding         string            `json:"encoding"`
	Protocol         string            `json:"protocol"`
	ReceivedAtMs     int64             `json:"received_at_ms"`
	CarrierSessionID string            `json:"carrier_session_id"`
	Metadata         map[string]string `json:"metadata"`
}

// Route is a carrier route entry loaded from config.
type Route struct {
	ID                string  `json:"id"`
	CarrierID         string  `json:"carrier_id"`
	CarrierSMPPHost   string  `json:"carrier_smpp_host"`
	CarrierSMPPPort   int32   `json:"carrier_smpp_port"`
	DestinationPrefix string  `json:"destination_prefix"` // E.164 digits without '+'; "" = wildcard
	TenantID          string  `json:"tenant_id"`          // "" = all tenants
	CostPerMessage    float64 `json:"cost_per_message"`
	Currency          string  `json:"currency"`
	Priority          int     `json:"priority"`    // lower number = higher priority
	TPSLimit          int     `json:"tps_limit"`   // 0 = unlimited
	DailyLimit        int64   `json:"daily_limit"` // 0 = unlimited
	Active            bool    `json:"active"`
}

// RoutingDecision is published to the routing.decisions Pulsar topic.
// Mirrors proto/routing.proto RoutingDecision, plus forwarded message fields so
// downstream consumers (delivery-manager, cdr-generator) need no second lookup.
type RoutingDecision struct {
	MessageUUID     string  `json:"message_uuid"`
	TenantID        string  `json:"tenant_id"`
	CarrierID       string  `json:"carrier_id"`
	RouteID         string  `json:"route_id"`
	CarrierSMPPHost string  `json:"carrier_smpp_host"`
	CarrierSMPPPort int32   `json:"carrier_smpp_port"`
	CostPerMessage  float64 `json:"cost_per_message"`
	CarrierCurrency string  `json:"carrier_currency"`
	Strategy        string  `json:"strategy"` // LCR, WATERFALL, FIXED
	DecidedAtMs     int64   `json:"decided_at_ms"`
	// Forwarded from MessageEnvelope so downstream services are self-contained.
	SourceAddr       string `json:"source_addr"`
	DestinationAddr  string `json:"destination_addr"`
	ShortMessage     string `json:"short_message"`
	Encoding         string `json:"encoding"`          // GSM7, UCS2, ASCII, BINARY, ...
	CarrierSessionID string `json:"carrier_session_id"` // smpp-gateway session that submitted this message
}
