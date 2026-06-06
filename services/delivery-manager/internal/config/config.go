package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
)

// CarrierCredential holds the SMPP bind credentials for one downstream carrier.
type CarrierCredential struct {
	CarrierID string `json:"carrier_id"`
	SystemID  string `json:"system_id"`
	Password  string `json:"password"`
}

type Config struct {
	PulsarURL        string
	InboundTopic     string
	OutboundTopic    string
	SubscriptionName string
	DatabaseDSN      string
	HTTPAddr         string
	MaxConcurrency   int
	DLRTTLHours      int // how long to retain pending_dlr records before expiry
	Carriers         []CarrierCredential
}

// defaultCarriers points to the carrier-simulator used in local dev.
var defaultCarriers = []CarrierCredential{{
	CarrierID: "carrier-simulator",
	SystemID:  "smsgw",
	Password:  "password",
}}

func Load() (*Config, error) {
	cfg := &Config{
		PulsarURL:        envOr("PULSAR_URL", "pulsar://localhost:6650"),
		InboundTopic:     envOr("INBOUND_TOPIC", "persistent://public/default/routing.decisions"),
		OutboundTopic:    envOr("OUTBOUND_TOPIC", "persistent://public/default/delivery.dlr"),
		SubscriptionName: envOr("SUBSCRIPTION_NAME", "delivery-manager"),
		DatabaseDSN:      envOr("DB_DSN", "postgres://postgres:dev_password@localhost:5432/smshub_dev"),
		HTTPAddr:         envOr("HTTP_ADDR", ":8080"),
		MaxConcurrency:   envInt("MAX_CONCURRENCY", 20),
		DLRTTLHours:      envInt("DLR_TTL_HOURS", 48),
	}

	carriersJSON := os.Getenv("CARRIER_CREDENTIALS")
	if carriersJSON != "" {
		if err := json.Unmarshal([]byte(carriersJSON), &cfg.Carriers); err != nil {
			return nil, fmt.Errorf("parsing CARRIER_CREDENTIALS: %w", err)
		}
	} else {
		cfg.Carriers = defaultCarriers
	}

	if len(cfg.Carriers) == 0 {
		return nil, fmt.Errorf("no carrier credentials configured")
	}
	return cfg, nil
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}
