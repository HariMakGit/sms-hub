package config

import (
	"os"
	"strconv"
)

// Config holds all runtime-configurable parameters for the sandbox service.
type Config struct {
	SMPPAddr       string  // SMPP_ADDR default :2776
	HTTPAddr       string  // HTTP_ADDR default :8080
	SystemID       string  // SMPP_SYSTEM_ID default "sandbox"
	Password       string  // SMPP_PASSWORD default "password"
	DLRDelayMs     int64   // DLR_DELAY_MS default 500
	DLRSuccessRate float64 // DLR_SUCCESS_RATE default 1.0
	MaxMessages    int     // MAX_MESSAGES_PER_SESSION default 1000
}

// Load reads configuration from environment variables with sensible defaults.
func Load() *Config {
	dlrDelay, _ := strconv.ParseInt(envOr("DLR_DELAY_MS", "500"), 10, 64)
	dlrRate, _ := strconv.ParseFloat(envOr("DLR_SUCCESS_RATE", "1.0"), 64)
	maxMsgs, _ := strconv.Atoi(envOr("MAX_MESSAGES_PER_SESSION", "1000"))
	if maxMsgs <= 0 {
		maxMsgs = 1000
	}

	return &Config{
		SMPPAddr:       envOr("SMPP_ADDR", ":2776"),
		HTTPAddr:       envOr("HTTP_ADDR", ":8080"),
		SystemID:       envOr("SMPP_SYSTEM_ID", "sandbox"),
		Password:       envOr("SMPP_PASSWORD", "password"),
		DLRDelayMs:     dlrDelay,
		DLRSuccessRate: dlrRate,
		MaxMessages:    maxMsgs,
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
