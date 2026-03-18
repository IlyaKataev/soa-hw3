package config

import (
	"os"
	"time"
)

type Config struct {
	DatabaseURL         string
	GRPCPort            string
	APIKey              string
	RedisMode           string // "standalone" | "sentinel"
	RedisAddr           string
	RedisSentinelAddrs  string // comma-separated
	RedisSentinelMaster string
	FlightCacheTTL      time.Duration
	SearchCacheTTL      time.Duration
}

func Load() Config {
	return Config{
		DatabaseURL:         mustEnv("DATABASE_URL"),
		GRPCPort:            getEnv("GRPC_PORT", "50051"),
		APIKey:              mustEnv("API_KEY"),
		RedisMode:           getEnv("REDIS_MODE", "standalone"),
		RedisAddr:           mustEnv("REDIS_ADDR"),
		RedisSentinelAddrs:  os.Getenv("REDIS_SENTINEL_ADDRS"),
		RedisSentinelMaster: getEnv("REDIS_SENTINEL_MASTER", "mymaster"),
		FlightCacheTTL:      parseDuration("FLIGHT_TTL", 5*time.Minute),
		SearchCacheTTL:      parseDuration("SEARCH_TTL", 5*time.Minute),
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

func parseDuration(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}
