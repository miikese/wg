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
	"github.com/project-mission/project-mission/server/internal/combat"
	"github.com/project-mission/project-mission/server/internal/config"
	"github.com/project-mission/project-mission/server/internal/debugworld"
	"github.com/project-mission/project-mission/server/internal/embeddeddeps"
	"github.com/project-mission/project-mission/server/internal/health"
	"github.com/project-mission/project-mission/server/internal/houses"
	"github.com/project-mission/project-mission/server/internal/httpapi"
	"github.com/project-mission/project-mission/server/internal/launcher"
	"github.com/project-mission/project-mission/server/internal/missions"
	"github.com/project-mission/project-mission/server/internal/observability"
	"github.com/project-mission/project-mission/server/internal/realtime"
	"github.com/project-mission/project-mission/server/internal/skills"
	"github.com/project-mission/project-mission/server/internal/social"
	statusapi "github.com/project-mission/project-mission/server/internal/status"
	"github.com/project-mission/project-mission/server/internal/store"
	"github.com/project-mission/project-mission/server/internal/wardrobe"
	"github.com/project-mission/project-mission/server/internal/world"
	"github.com/project-mission/project-mission/server/migrations"
)

// Run starts the gateway and blocks until the context is cancelled or serving fails.
func Run(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	if cfg.DevEmbeddedDeps {
		dependencies, startErr := embeddeddeps.Start(embeddeddeps.Options{
			BaseDir:      filepath.Clean(".devdata"),
			PostgresPort: cfg.EmbeddedPGPort,
			RedisAddr:    cfg.EmbeddedRedisAddr,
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
	skillTree, err := skills.LoadTree(cfg.SkillsContentPath)
	if err != nil {
		return err
	}
	accounts, err := auth.NewService(ctx, resources.Postgres, auth.NewPasswords(cfg.AuthPasswordWorkers), tokens, skillTree)
	if err != nil {
		return err
	}
	seedCtx, seedCancel := context.WithTimeout(ctx, 10*time.Second)
	err = wardrobe.SeedItems(seedCtx, resources.Postgres, cfg.ItemsContentPath)
	seedCancel()
	if err != nil {
		return err
	}
	wardrobes := wardrobe.NewService(resources.Postgres)
	recommendedOutfits, outfitErr := wardrobe.LoadOutfits(cfg.OutfitsContentPath, cfg.ItemsContentPath)
	if outfitErr != nil {
		return outfitErr
	}
	wardrobes.SetOutfitCatalog(recommendedOutfits)
	content, err := world.LoadContent(cfg.WorldContentPath)
	if err != nil {
		return err
	}
	clock, err := world.NewClock(cfg.WorldEpoch, cfg.WorldDayLength, content.Clock)
	if err != nil {
		return err
	}
	houseContent, err := houses.Load(cfg.HousesContentDir)
	if err != nil {
		return err
	}
	homes := houses.NewService(resources.Postgres, houseContent)
	metrics := observability.NewMetrics()
	metrics.RegisterPool(resources.Postgres)
	realtimeWorld, err := world.StartObservedWithSkills(ctx, content, clock, metrics.WorldTick, skillTree, houseContent)
	if err != nil {
		return err
	}
	defer realtimeWorld.Close()
	missionContent, err := missions.Load(cfg.MissionsContentDir)
	if err != nil {
		return err
	}
	missionManager, err := missions.NewManager(ctx, missions.NewService(resources.Postgres), clock, logger, missionContent, cfg.MissionMaxInstances)
	if err != nil {
		return err
	}
	defer missionManager.Close()
	socialPolicy, err := social.LoadPolicy(cfg.SocialContentPath)
	if err != nil {
		return err
	}
	playContent, err := launcher.NewContentHandler(cfg.BrowserHubContentPath, content, missionContent, recommendedOutfits, tokens)
	if err != nil {
		return err
	}
	realtimeHandler := realtime.NewMissionHandler(ctx, realtimeWorld, tokens, accounts, logger, wardrobes, homes, missionManager)
	realtimeHandler.WithLimits(cfg.WSMaxConnections, cfg.WSMaxPerPlayer)
	realtimeHandler.WithMetrics(metrics)
	if content.Zones[0].Training != nil {
		realtimeHandler.WithGunsmith(combat.NewService(resources.Postgres, content.Zones[0].Training), content.Zones[0].Training)
	}
	realtimeHandler.WithSocial(social.NewService(resources.Postgres, resources.Redis, socialPolicy, nil))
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
	metrics.WithDependencies(healthHandler.Dependencies)
	mux := httpapi.NewMux(healthHandler, statusHandler, accountHandler, realtimeHandler, playContent, debugworld.NewHandler(cfg.Environment, realtimeWorld), metrics)
	secured := httpapi.Security(mux, cfg.TrustedProxyCIDRs, auth.NewLimiter(resources.Redis, cfg.APIRateLimit, cfg.APIRateWindow))
	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           metrics.HTTP(httpapi.Middleware(logger, secured, mux), mux),
		ReadHeaderTimeout: 5 * cfg.ReadinessTimeout,
		ReadTimeout:       15 * time.Second,
		MaxHeaderBytes:    16 << 10,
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
