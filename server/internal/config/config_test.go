package config

import (
	"log/slog"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	for _, key := range []string{
		"APP_ENV", "DEV_EMBEDDED_DEPS", "HTTP_ADDR", "DATABASE_URL", "REDIS_ADDR", "REDIS_PASSWORD",
		"REDIS_DB", "LOG_LEVEL", "SHUTDOWN_TIMEOUT", "READINESS_TIMEOUT",
	} {
		t.Setenv(key, "")
	}

	// Empty values are deliberately invalid for required string settings, so restore
	// the behavior of an unset environment for this defaults test through explicit defaults.
	t.Setenv("APP_ENV", "development")
	t.Setenv("DEV_EMBEDDED_DEPS", "false")
	t.Setenv("HTTP_ADDR", defaultHTTPAddr)
	t.Setenv("DATABASE_URL", defaultDatabaseURL)
	t.Setenv("REDIS_ADDR", defaultRedisAddr)
	t.Setenv("REDIS_DB", "0")
	t.Setenv("LOG_LEVEL", "info")
	t.Setenv("SHUTDOWN_TIMEOUT", defaultShutdownTimeout.String())
	t.Setenv("READINESS_TIMEOUT", defaultReadinessTimeout.String())

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.HTTPAddr != ":8080" || cfg.LogLevel != slog.LevelInfo {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestLoadOverrides(t *testing.T) {
	t.Setenv("HTTP_ADDR", ":9090")
	t.Setenv("DEV_EMBEDDED_DEPS", "true")
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("REDIS_ADDR", "redis:6379")
	t.Setenv("REDIS_DB", "2")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("SHUTDOWN_TIMEOUT", "4s")
	t.Setenv("READINESS_TIMEOUT", "500ms")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !cfg.DevEmbeddedDeps || cfg.RedisDB != 2 || cfg.LogLevel != slog.LevelDebug || cfg.ShutdownTimeout != 4*time.Second {
		t.Fatalf("unexpected overrides: %+v", cfg)
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	t.Setenv("REDIS_DB", "not-a-number")
	if _, err := Load(); err == nil {
		t.Fatal("Load() expected an error")
	}
}

func TestLoadRejectsEmbeddedDependenciesOutsideDevelopment(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("DEV_EMBEDDED_DEPS", "true")
	if _, err := Load(); err == nil {
		t.Fatal("Load() expected an error")
	}
}

func TestAuthConfiguration(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("JWT_SECRET", "")
	cfg, err := Load()
	if err != nil || len(cfg.JWTSecret) < 32 || cfg.AccessTokenTTL != 15*time.Minute || cfg.AuthPasswordWorkers != 2 {
		t.Fatalf("auth defaults: %v", err)
	}
	t.Setenv("APP_ENV", "production")
	if _, err := Load(); err == nil {
		t.Fatal("production accepted missing JWT secret")
	}
	t.Setenv("JWT_SECRET", "0123456789abcdef0123456789abcdef")
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ key, value string }{
		{"JWT_SECRET", "short"}, {"ACCESS_TOKEN_TTL", "0s"}, {"ACCESS_TOKEN_TTL", "invalid"},
		{"REFRESH_TOKEN_TTL", "1s"}, {"AUTH_RATE_LIMIT", "0"}, {"AUTH_RATE_WINDOW", "0s"},
		{"AUTH_PASSWORD_WORKERS", "17"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			t.Setenv(tc.key, tc.value)
			if _, err := Load(); err == nil {
				t.Fatal("invalid config accepted")
			}
		})
	}
}

func TestWorldConfiguration(t *testing.T) {
	t.Setenv("ITEMS_CONTENT_PATH", "content/items.json")
	t.Setenv("WORLD_DAY_LENGTH", "24m")
	t.Setenv("WORLD_EPOCH", "2026-01-01T00:00:00Z")
	t.Setenv("WORLD_CONTENT_PATH", "content/world.json")
	cfg, err := Load()
	if err != nil || cfg.WorldDayLength != 24*time.Minute || cfg.WorldEpoch.Hour() != 0 || cfg.WorldContentPath != "content/world.json" || cfg.ItemsContentPath != "content/items.json" {
		t.Fatalf("world config: %v", err)
	}
	for _, tc := range []struct{ key, value string }{
		{"WORLD_DAY_LENGTH", "19s"}, {"WORLD_DAY_LENGTH", "20.0000001s"}, {"WORLD_DAY_LENGTH", "invalid"}, {"WORLD_DAY_LENGTH", "8761h"},
		{"WORLD_EPOCH", "yesterday"}, {"WORLD_CONTENT_PATH", ""},
		{"ITEMS_CONTENT_PATH", ""}, {"HOUSES_CONTENT_DIR", ""},
	} {
		t.Run(tc.key+tc.value, func(t *testing.T) {
			t.Setenv(tc.key, tc.value)
			if _, err := Load(); err == nil {
				t.Fatal("invalid world config accepted")
			}
		})
	}
}

func TestMissionConfiguration(t *testing.T) {
	t.Setenv("MISSIONS_CONTENT_DIR", "content/missions")
	t.Setenv("MISSION_MAX_INSTANCES", "256")
	cfg, err := Load()
	if err != nil || cfg.MissionsContentDir != "content/missions" || cfg.MissionMaxInstances != 256 {
		t.Fatal("mission config", err)
	}
	for _, tc := range []struct{ key, value string }{{"MISSIONS_CONTENT_DIR", " "}, {"MISSION_MAX_INSTANCES", "0"}, {"MISSION_MAX_INSTANCES", "10001"}, {"MISSION_MAX_INSTANCES", "invalid"}} {
		t.Run(tc.key+tc.value, func(t *testing.T) {
			t.Setenv(tc.key, tc.value)
			if _, err := Load(); err == nil {
				t.Fatal("invalid mission config accepted")
			}
		})
	}
}
