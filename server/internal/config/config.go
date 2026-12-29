// Package config loads and validates runtime configuration from environment variables.
package config

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net/netip"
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
	TrustedProxyCIDRs     []netip.Prefix
	APIRateLimit          int
	APIRateWindow         time.Duration
	WSMaxConnections      int
	WSMaxPerPlayer        int
	SocialContentPath     string
	MissionsContentDir    string
	MissionMaxInstances   int
	HousesContentDir      string
	ItemsContentPath      string
	OutfitsContentPath    string
	SkillsContentPath     string
	WorldContentPath      string
	BrowserHubContentPath string
	WorldDayLength        time.Duration
	WorldEpoch            time.Time
	EphemeralJWTSecret    bool
	JWTSecret             string
	AccessTokenTTL        time.Duration
	RefreshTokenTTL       time.Duration
	AuthRateLimit         int
	AuthRateWindow        time.Duration
	AuthPasswordWorkers   int
	Environment           string
	DevEmbeddedDeps       bool
	EmbeddedPGPort        uint32
	EmbeddedRedisAddr     string
	HTTPAddr              string
	DatabaseURL           string
	RedisAddr             string
	RedisPassword         string
	RedisDB               int
	LogLevel              slog.Level
	ShutdownTimeout       time.Duration
	ReadinessTimeout      time.Duration
}

// Load reads configuration from the environment and returns a validated value.
func Load() (Config, error) {
	cfg := Config{
		SocialContentPath:     envOrDefault("SOCIAL_CONTENT_PATH", "content/social.json"),
		MissionsContentDir:    envOrDefault("MISSIONS_CONTENT_DIR", "content/missions"),
		HousesContentDir:      envOrDefault("HOUSES_CONTENT_DIR", "content/houses"),
		ItemsContentPath:      envOrDefault("ITEMS_CONTENT_PATH", "content/items.json"),
		OutfitsContentPath:    envOrDefault("OUTFITS_CONTENT_PATH", "content/outfits.json"),
		SkillsContentPath:     envOrDefault("SKILLS_CONTENT_PATH", "content/skills.json"),
		JWTSecret:             os.Getenv("JWT_SECRET"),
		WorldContentPath:      envOrDefault("WORLD_CONTENT_PATH", "content/world.json"),
		BrowserHubContentPath: envOrDefault("BROWSER_HUB_CONTENT_PATH", "content/client_hub.json"),
		Environment:           envOrDefault("APP_ENV", "development"),
		HTTPAddr:              envOrDefault("HTTP_ADDR", defaultHTTPAddr),
		DatabaseURL:           envOrDefault("DATABASE_URL", defaultDatabaseURL),
		RedisAddr:             envOrDefault("REDIS_ADDR", defaultRedisAddr),
		RedisPassword:         os.Getenv("REDIS_PASSWORD"),
		LogLevel:              slog.LevelInfo,
		ShutdownTimeout:       defaultShutdownTimeout,
		ReadinessTimeout:      defaultReadinessTimeout,
	}

	var err error
	if cfg.APIRateLimit, err = intEnv("API_RATE_LIMIT", 300); err != nil {
		return Config{}, err
	}
	if cfg.APIRateWindow, err = durationEnv("API_RATE_WINDOW", time.Minute); err != nil {
		return Config{}, err
	}
	if cfg.WSMaxConnections, err = intEnv("WS_MAX_CONNECTIONS", 1024); err != nil {
		return Config{}, err
	}
	if cfg.WSMaxPerPlayer, err = intEnv("WS_MAX_PER_PLAYER", 2); err != nil {
		return Config{}, err
	}
	if cfg.APIRateLimit < 1 || cfg.APIRateLimit > 1000000 || cfg.APIRateWindow < time.Millisecond || cfg.APIRateWindow > 24*time.Hour || cfg.WSMaxConnections < 1 || cfg.WSMaxConnections > 100000 || cfg.WSMaxPerPlayer < 1 || cfg.WSMaxPerPlayer > cfg.WSMaxConnections {
		return Config{}, fmt.Errorf("invalid API rate or WebSocket connection limits")
	}
	if raw := strings.TrimSpace(os.Getenv("TRUSTED_PROXY_CIDRS")); raw != "" {
		for _, value := range strings.Split(raw, ",") {
			prefix, err := netip.ParsePrefix(strings.TrimSpace(value))
			if err != nil || prefix.Bits() == 0 || prefix.Addr().Is4In6() {
				return Config{}, fmt.Errorf("TRUSTED_PROXY_CIDRS requires explicit IPv4/IPv6 CIDRs, excluding /0")
			}
			cfg.TrustedProxyCIDRs = append(cfg.TrustedProxyCIDRs, prefix.Masked())
		}
	}
	if strings.TrimSpace(cfg.SocialContentPath) == "" {
		return Config{}, fmt.Errorf("SOCIAL_CONTENT_PATH must not be empty")
	}
	if cfg.MissionMaxInstances, err = intEnv("MISSION_MAX_INSTANCES", 256); err != nil {
		return Config{}, err
	}
	if cfg.MissionMaxInstances < 1 || cfg.MissionMaxInstances > 10000 || strings.TrimSpace(cfg.MissionsContentDir) == "" {
		return Config{}, fmt.Errorf("MISSIONS_CONTENT_DIR must be nonempty and MISSION_MAX_INSTANCES must be 1–10000")
	}
	if cfg.DevEmbeddedDeps, err = boolEnv("DEV_EMBEDDED_DEPS", false); err != nil {
		return Config{}, err
	}
	// Embedded development dependencies default to the standard local ports;
	// both are overridable so a system Postgres/Redis on the default port
	// cannot block a local run.
	if cfg.EmbeddedPGPort, err = uint32Env("DEV_EMBEDDED_PG_PORT", 5432); err != nil {
		return Config{}, err
	}
	cfg.EmbeddedRedisAddr = envOrDefault("DEV_EMBEDDED_REDIS_ADDR", "127.0.0.1:6379")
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
	if strings.TrimSpace(cfg.HousesContentDir) == "" {
		return Config{}, fmt.Errorf("HOUSES_CONTENT_DIR must not be empty")
	}
	if strings.TrimSpace(cfg.ItemsContentPath) == "" {
		return Config{}, fmt.Errorf("ITEMS_CONTENT_PATH must not be empty")
	}
	if strings.TrimSpace(cfg.OutfitsContentPath) == "" {
		return Config{}, fmt.Errorf("OUTFITS_CONTENT_PATH must not be empty")
	}
	if strings.TrimSpace(cfg.SkillsContentPath) == "" {
		return Config{}, fmt.Errorf("SKILLS_CONTENT_PATH must not be empty")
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

	if cfg.AccessTokenTTL, err = durationEnv("ACCESS_TOKEN_TTL", 15*time.Minute); err != nil {
		return Config{}, err
	}
	if cfg.RefreshTokenTTL, err = durationEnv("REFRESH_TOKEN_TTL", 30*24*time.Hour); err != nil {
		return Config{}, err
	}
	if cfg.AuthRateWindow, err = durationEnv("AUTH_RATE_WINDOW", time.Minute); err != nil {
		return Config{}, err
	}
	if cfg.AuthRateLimit, err = intEnv("AUTH_RATE_LIMIT", 10); err != nil {
		return Config{}, err
	}
	if cfg.AuthPasswordWorkers, err = intEnv("AUTH_PASSWORD_WORKERS", 2); err != nil {
		return Config{}, err
	}
	if cfg.AccessTokenTTL < time.Second || cfg.RefreshTokenTTL <= cfg.AccessTokenTTL {
		return Config{}, fmt.Errorf("token TTLs must be at least one second and refresh TTL must exceed access TTL")
	}
	if cfg.AuthRateWindow < time.Millisecond || cfg.AuthRateLimit < 1 || cfg.AuthPasswordWorkers < 1 || cfg.AuthPasswordWorkers > 16 {
		return Config{}, fmt.Errorf("auth limits must be positive; password workers must be 1–16")
	}
	if cfg.JWTSecret == "" && cfg.Environment == "development" {
		key := make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return Config{}, fmt.Errorf("generate development signing key: %w", err)
		}
		cfg.JWTSecret = base64.RawStdEncoding.EncodeToString(key)
		cfg.EphemeralJWTSecret = true
	}
	if len(cfg.JWTSecret) < 32 {
		return Config{}, fmt.Errorf("JWT_SECRET must contain at least 32 bytes")
	}
	if cfg.WorldDayLength, err = durationEnv("WORLD_DAY_LENGTH", 24*time.Minute); err != nil {
		return Config{}, err
	}
	if cfg.WorldDayLength < 20*time.Second || cfg.WorldDayLength > 365*24*time.Hour || cfg.WorldDayLength%time.Millisecond != 0 {
		return Config{}, fmt.Errorf("WORLD_DAY_LENGTH must be whole milliseconds between 20s and 8760h")
	}
	if cfg.WorldEpoch, err = time.Parse(time.RFC3339, envOrDefault("WORLD_EPOCH", "2026-01-01T00:00:00Z")); err != nil {
		return Config{}, fmt.Errorf("WORLD_EPOCH must be RFC3339: %w", err)
	}
	if strings.TrimSpace(cfg.WorldContentPath) == "" {
		return Config{}, fmt.Errorf("WORLD_CONTENT_PATH must not be empty")
	}
	if strings.TrimSpace(cfg.BrowserHubContentPath) == "" {
		return Config{}, fmt.Errorf("BROWSER_HUB_CONTENT_PATH must not be empty")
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

func uint32Env(key string, fallback uint32) (uint32, error) {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback, nil
	}
	parsed, err := strconv.ParseUint(value, 10, 32)
	if err != nil || parsed < 1 || parsed > 65535 {
		return 0, fmt.Errorf("%s must be a port (1–65535): %w", key, err)
	}
	return uint32(parsed), nil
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
