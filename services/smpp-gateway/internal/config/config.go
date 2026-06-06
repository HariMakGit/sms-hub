package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"time"
)

type Credential struct {
	SystemID string `json:"system_id"`
	Password string `json:"password"`
	TenantID string `json:"tenant_id"`
	TPSLimit int    `json:"tps_limit"`
}

type Config struct {
	SMPPAddr        string
	HTTPAddr        string
	PulsarURL       string
	PulsarTopic     string
	DLRTopic        string
	DLRSubscription string
	MaxSessions     int
	IdleTimeout     time.Duration
	Credentials     []Credential
}

func Load() (*Config, error) {
	cfg := &Config{
		SMPPAddr:        envOr("SMPP_ADDR", ":2775"),
		HTTPAddr:        envOr("HTTP_ADDR", ":8080"),
		PulsarURL:       envOr("PULSAR_URL", "pulsar://localhost:6650"),
		PulsarTopic:     envOr("PULSAR_TOPIC", "persistent://public/default/ingest.smpp.raw"),
		DLRTopic:        envOr("DLR_TOPIC", "persistent://public/default/delivery.dlr"),
		DLRSubscription: envOr("DLR_SUBSCRIPTION", "smpp-gateway-dlr"),
		MaxSessions:     envInt("MAX_SESSIONS", 1000),
		IdleTimeout:     time.Duration(envInt("IDLE_TIMEOUT_SEC", 60)) * time.Second,
	}

	credsFile := os.Getenv("SMPP_CREDENTIALS_FILE")
	credsJSON := os.Getenv("SMPP_CREDENTIALS")

	switch {
	case credsFile != "":
		data, err := os.ReadFile(credsFile)
		if err != nil {
			return nil, fmt.Errorf("reading credentials file: %w", err)
		}
		if err := json.Unmarshal(data, &cfg.Credentials); err != nil {
			return nil, fmt.Errorf("parsing credentials file: %w", err)
		}
	case credsJSON != "":
		if err := json.Unmarshal([]byte(credsJSON), &cfg.Credentials); err != nil {
			return nil, fmt.Errorf("parsing SMPP_CREDENTIALS: %w", err)
		}
	default:
		systemID := envOr("SMPP_SYSTEM_ID", "")
		password := envOr("SMPP_PASSWORD", "")
		if systemID == "" || password == "" {
			return nil, fmt.Errorf("no credentials configured: set SMPP_CREDENTIALS, SMPP_CREDENTIALS_FILE, or SMPP_SYSTEM_ID+SMPP_PASSWORD")
		}
		cfg.Credentials = []Credential{{
			SystemID: systemID,
			Password: password,
			TenantID: envOr("SMPP_TENANT_ID", "default"),
			TPSLimit: envInt("SMPP_TPS_LIMIT", 100),
		}}
	}

	if len(cfg.Credentials) == 0 {
		return nil, fmt.Errorf("no SMPP credentials configured")
	}

	for i := range cfg.Credentials {
		if cfg.Credentials[i].TPSLimit <= 0 {
			cfg.Credentials[i].TPSLimit = 100
		}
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
