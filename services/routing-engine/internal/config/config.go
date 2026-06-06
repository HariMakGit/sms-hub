package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/smshub/routing-engine/internal/model"
)

// defaultRoutes is used when no route config is provided — points straight
// at the carrier-simulator so the local stack works out of the box.
var defaultRoutes = []model.Route{{
	ID:                "default-route",
	CarrierID:         "carrier-simulator",
	CarrierSMPPHost:   "carrier-simulator",
	CarrierSMPPPort:   2775,
	DestinationPrefix: "",
	TenantID:          "",
	CostPerMessage:    0.001,
	Currency:          "USD",
	Priority:          1,
	TPSLimit:          100,
	DailyLimit:        0,
	Active:            true,
}}

type Config struct {
	PulsarURL         string
	InboundTopic      string
	OutboundTopic     string
	SubscriptionName  string
	ValkeyAddr        string
	HTTPAddr          string
	Strategy          string // LCR | WATERFALL | FIXED
	MaxConcurrency    int
	ConfigServiceURL  string        // if set, routes are fetched from config-service instead of static config
	RouteSyncInterval time.Duration // how often to re-fetch routes from config-service
	Routes            []model.Route // used only when ConfigServiceURL is empty
}

func Load() (*Config, error) {
	cfg := &Config{
		PulsarURL:         envOr("PULSAR_URL", "pulsar://localhost:6650"),
		InboundTopic:      envOr("INBOUND_TOPIC", "persistent://public/default/ingest.smpp.raw"),
		OutboundTopic:     envOr("OUTBOUND_TOPIC", "persistent://public/default/routing.decisions"),
		SubscriptionName:  envOr("SUBSCRIPTION_NAME", "routing-engine"),
		ValkeyAddr:        envOr("VALKEY_ADDR", "localhost:6379"),
		HTTPAddr:          envOr("HTTP_ADDR", ":8080"),
		Strategy:          envOr("ROUTING_STRATEGY", "LCR"),
		MaxConcurrency:    envInt("MAX_CONCURRENCY", 20),
		ConfigServiceURL:  os.Getenv("CONFIG_SERVICE_URL"),
		RouteSyncInterval: time.Duration(envInt("ROUTE_SYNC_INTERVAL_SEC", 30)) * time.Second,
	}

	// Static routes are only parsed when config-service sync is not configured.
	if cfg.ConfigServiceURL == "" {
		routesFile := os.Getenv("ROUTES_FILE")
		routesJSON := os.Getenv("ROUTES_JSON")

		switch {
		case routesFile != "":
			data, err := os.ReadFile(routesFile)
			if err != nil {
				return nil, fmt.Errorf("reading routes file: %w", err)
			}
			if err := json.Unmarshal(data, &cfg.Routes); err != nil {
				return nil, fmt.Errorf("parsing routes file: %w", err)
			}
		case routesJSON != "":
			if err := json.Unmarshal([]byte(routesJSON), &cfg.Routes); err != nil {
				return nil, fmt.Errorf("parsing ROUTES_JSON: %w", err)
			}
		default:
			cfg.Routes = defaultRoutes
		}

		active := 0
		for _, r := range cfg.Routes {
			if r.Active {
				active++
			}
		}
		if active == 0 {
			return nil, fmt.Errorf("no active routes configured")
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
