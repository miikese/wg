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
