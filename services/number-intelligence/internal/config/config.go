package config

import "os"

type Config struct {
	DBConnStr     string
	HTTPAddr      string
	MNPServiceURL string
}

func Load() *Config {
	return &Config{
		DBConnStr:     envOr("DB_DSN", "postgres://postgres:dev_password@localhost:5432/smshub_dev"),
		HTTPAddr:      envOr("HTTP_ADDR", ":8080"),
		MNPServiceURL: envOr("MNP_SERVICE_URL", "http://mnp-service:8080"),
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
