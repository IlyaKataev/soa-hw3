package config

import (
	"fmt"
	"os"
	"time"
)

type Config struct {
	DatabaseURL        string
	HTTPPort           string
	FlightServiceAddr  string
	FlightAPIKey       string
	CBFailureThreshold int
	CBOpenTimeout      time.Duration
}

func Load() Config {
	return Config{
		DatabaseURL:        mustEnv("DATABASE_URL"),
		HTTPPort:           getEnv("HTTP_PORT", "8080"),
		FlightServiceAddr:  mustEnv("FLIGHT_SERVICE_ADDR"),
		FlightAPIKey:       mustEnv("FLIGHT_API_KEY"),
		CBFailureThreshold: getInt("CB_FAILURE_THRESHOLD", 5),
		CBOpenTimeout:      parseDuration("CB_OPEN_TIMEOUT", 15*time.Second),
	}
}

func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		panic("missing required env var: " + key)
	}
	return v
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	var n int
	if _, err := fmt.Sscan(v, &n); err != nil {
		return def
	}
	return n
}

func parseDuration(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}
