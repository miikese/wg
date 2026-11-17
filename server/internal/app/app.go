// Package app composes and runs the Project Mission gateway.
package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"time"

	"github.com/project-mission/project-mission/server/internal/auth"
	"github.com/project-mission/project-mission/server/internal/buildinfo"
	"github.com/project-mission/project-mission/server/internal/config"
	"github.com/project-mission/project-mission/server/internal/debugworld"
	"github.com/project-mission/project-mission/server/internal/embeddeddeps"
	"github.com/project-mission/project-mission/server/internal/health"
	"github.com/project-mission/project-mission/server/internal/httpapi"
	"github.com/project-mission/project-mission/server/internal/realtime"
	statusapi "github.com/project-mission/project-mission/server/internal/status"
	"github.com/project-mission/project-mission/server/internal/store"
	"github.com/project-mission/project-mission/server/internal/world"
	"github.com/project-mission/project-mission/server/migrations"
)

// Run starts the gateway and blocks until the context is cancelled or serving fails.
func Run(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	if cfg.DevEmbeddedDeps {
		dependencies, startErr := embeddeddeps.Start(embeddeddeps.Options{
			BaseDir:      filepath.Clean(".devdata"),
			PostgresPort: 5432,
			RedisAddr:    "127.0.0.1:6379",
		})
		if startErr != nil {
			return startErr
		}
		defer func() {
			if closeErr := dependencies.Close(); closeErr != nil {
				logger.Warn("embedded dependency shutdown failed", "error", closeErr)
			}
		}()
		logger.Info("embedded development dependencies started", "data_directory", ".devdata")
		if migrateErr := migrations.Apply(cfg.DatabaseURL, false); migrateErr != nil {
			return migrateErr
		}
	}

	resources, err := store.Open(ctx, cfg)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := resources.Close(); closeErr != nil {
			logger.Warn("resource shutdown failed", "error", closeErr)
		}
	}()

	if cfg.EphemeralJWTSecret {
		logger.Warn("using ephemeral development JWT key; restart invalidates tokens")
	}
	tokens, err := auth.NewTokens(cfg.JWTSecret, cfg.AccessTokenTTL, cfg.RefreshTokenTTL)
	if err != nil {
		return err
	}
	accounts, err := auth.NewService(ctx, resources.Postgres, auth.NewPasswords(cfg.AuthPasswordWorkers), tokens)
	if err != nil {
		return err
	}
	content, err := world.LoadContent(cfg.WorldContentPath)
	if err != nil {
		return err
	}
	clock, err := world.NewClock(cfg.WorldEpoch, cfg.WorldDayLength, content.Clock)
	if err != nil {
		return err
	}
	realtimeWorld, err := world.Start(ctx, content, clock)
	if err != nil {
		return err
	}
	defer realtimeWorld.Close()
	realtimeHandler := realtime.NewHandler(ctx, realtimeWorld, tokens, accounts, logger)
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.ShutdownTimeout)
		defer cancel()
		if closeErr := realtimeHandler.Shutdown(shutdownCtx); closeErr != nil {
			logger.Warn("realtime shutdown failed", "error", closeErr)
		}
	}()
	accountHandler := auth.NewHandler(accounts, auth.NewLimiter(resources.Redis, cfg.AuthRateLimit, cfg.AuthRateWindow), logger)
	healthHandler := health.NewHandler(resources.HealthChecks(), cfg.ReadinessTimeout)
	statusHandler := statusapi.NewHandler(healthHandler, buildinfo.Version, cfg.Environment, time.Now())
	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           httpapi.NewRouter(logger, healthHandler, statusHandler, accountHandler, realtimeHandler, debugworld.NewHandler(cfg.Environment, realtimeWorld)),
		ReadHeaderTimeout: 5 * cfg.ReadinessTimeout,
		IdleTimeout:       60 * cfg.ReadinessTimeout,
	}

	serveErrors := make(chan error, 1)
	go func() {
		logger.Info("gateway listening", "address", cfg.HTTPAddr)
		serveErrors <- server.ListenAndServe()
	}()

	select {
	case err = <-serveErrors:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.ShutdownTimeout)
		defer cancel()
		logger.Info("gateway shutting down")
		if err := server.Shutdown(shutdownCtx); err != nil {
			return err
		}
		return nil
	}
}
