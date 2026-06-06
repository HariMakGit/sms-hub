package config

import (
	"os"
	"strconv"
)

type Config struct {
	PrometheusURL      string
	ClickHouseAddr     string
	ClickHouseDB       string
	ClickHouseUser     string
	ClickHousePassword string
	ScrapeIntervalSec  int
	HTTPAddr           string
}

func Load() *Config {
	return &Config{
		PrometheusURL:      envOr("PROMETHEUS_URL", "http://prometheus:9090"),
		ClickHouseAddr:     envOr("CLICKHOUSE_ADDR", "clickhouse:9000"),
		ClickHouseDB:       envOr("CLICKHOUSE_DB", "smshub_metrics"),
		ClickHouseUser:     envOr("CLICKHOUSE_USER", "default"),
		ClickHousePassword: envOr("CLICKHOUSE_PASSWORD", ""),
		ScrapeIntervalSec:  envInt("SCRAPE_INTERVAL_SEC", 60),
		HTTPAddr:           envOr("HTTP_ADDR", ":8080"),
	}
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
