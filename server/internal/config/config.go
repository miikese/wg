// Package config loads and validates runtime configuration from environment variables.
package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultHTTPAddr         = ":8080"
	defaultDatabaseURL      = "postgres://mission:mission@localhost:5432/mission?sslmode=disable"
	defaultRedisAddr        = "localhost:6379"
	defaultShutdownTimeout  = 10 * time.Second
	defaultReadinessTimeout = 2 * time.Second
)

// Config contains all process configuration. Values are immutable after startup.
type Config struct {
	Environment      string
	DevEmbeddedDeps  bool
	HTTPAddr         string
	DatabaseURL      string
	RedisAddr        string
	RedisPassword    string
	RedisDB          int
	LogLevel         slog.Level
	ShutdownTimeout  time.Duration
	ReadinessTimeout time.Duration
}

// Load reads configuration from the environment and returns a validated value.
func Load() (Config, error) {
	cfg := Config{
		Environment:      envOrDefault("APP_ENV", "development"),
		HTTPAddr:         envOrDefault("HTTP_ADDR", defaultHTTPAddr),
		DatabaseURL:      envOrDefault("DATABASE_URL", defaultDatabaseURL),
		RedisAddr:        envOrDefault("REDIS_ADDR", defaultRedisAddr),
		RedisPassword:    os.Getenv("REDIS_PASSWORD"),
		LogLevel:         slog.LevelInfo,
		ShutdownTimeout:  defaultShutdownTimeout,
		ReadinessTimeout: defaultReadinessTimeout,
	}

	var err error
	if cfg.DevEmbeddedDeps, err = boolEnv("DEV_EMBEDDED_DEPS", false); err != nil {
		return Config{}, err
	}
	if cfg.RedisDB, err = intEnv("REDIS_DB", 0); err != nil {
		return Config{}, err
	}
	if cfg.LogLevel, err = parseLogLevel(envOrDefault("LOG_LEVEL", "info")); err != nil {
		return Config{}, err
	}
	if cfg.ShutdownTimeout, err = durationEnv("SHUTDOWN_TIMEOUT", defaultShutdownTimeout); err != nil {
		return Config{}, err
	}
	if cfg.ReadinessTimeout, err = durationEnv("READINESS_TIMEOUT", defaultReadinessTimeout); err != nil {
		return Config{}, err
	}

	if strings.TrimSpace(cfg.Environment) == "" {
		return Config{}, fmt.Errorf("APP_ENV must not be empty")
	}
	if cfg.DevEmbeddedDeps && cfg.Environment != "development" {
		return Config{}, fmt.Errorf("DEV_EMBEDDED_DEPS requires APP_ENV=development")
	}
	if strings.TrimSpace(cfg.HTTPAddr) == "" {
		return Config{}, fmt.Errorf("HTTP_ADDR must not be empty")
	}
	if strings.TrimSpace(cfg.DatabaseURL) == "" {
		return Config{}, fmt.Errorf("DATABASE_URL must not be empty")
	}
	if strings.TrimSpace(cfg.RedisAddr) == "" {
		return Config{}, fmt.Errorf("REDIS_ADDR must not be empty")
	}
	if cfg.ShutdownTimeout <= 0 {
		return Config{}, fmt.Errorf("SHUTDOWN_TIMEOUT must be positive")
	}
	if cfg.ReadinessTimeout <= 0 {
		return Config{}, fmt.Errorf("READINESS_TIMEOUT must be positive")
	}

	return cfg, nil
}

func boolEnv(key string, fallback bool) (bool, error) {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback, nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("%s must be a boolean: %w", key, err)
	}
	return parsed, nil
}

func envOrDefault(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}

func intEnv(key string, fallback int) (int, error) {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", key, err)
	}
	return parsed, nil
}

func durationEnv(key string, fallback time.Duration) (time.Duration, error) {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be a duration: %w", key, err)
	}
	return parsed, nil
}

func parseLogLevel(value string) (slog.Level, error) {
	var level slog.Level
	if err := level.UnmarshalText([]byte(strings.ToLower(value))); err != nil {
		return 0, fmt.Errorf("LOG_LEVEL is invalid: %w", err)
	}
	return level, nil
}
