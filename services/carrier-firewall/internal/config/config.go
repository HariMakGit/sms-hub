package config

import (
	"os"
	"strconv"
)

type Config struct {
	PulsarURL       string
	IngressTopic    string
	IngressSub      string
	IngestTopic     string
	MaxConcurrency  int
	HTTPAddr        string
}

func Load() *Config {
	return &Config{
		PulsarURL:      envOr("PULSAR_URL", "pulsar://localhost:6650"),
		IngressTopic:   envOr("INGRESS_TOPIC", "persistent://public/default/carrier.ingress.raw"),
		IngressSub:     envOr("INGRESS_SUBSCRIPTION", "carrier-firewall"),
		IngestTopic:    envOr("INGEST_TOPIC", "persistent://public/default/ingest.smpp.raw"),
		MaxConcurrency: envInt("MAX_CONCURRENCY", 20),
		HTTPAddr:       envOr("HTTP_ADDR", ":8080"),
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}
