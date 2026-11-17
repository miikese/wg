// Package store owns connections to PostgreSQL and Redis.
package store

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/project-mission/project-mission/server/internal/config"
	"github.com/project-mission/project-mission/server/internal/health"
	"github.com/redis/go-redis/v9"
)

// Resources contains the shared external service clients used by the gateway.
type Resources struct {
	Postgres *pgxpool.Pool
	Redis    *redis.Client
}

// Open validates connection settings and constructs lazy connection pools.
func Open(ctx context.Context, cfg config.Config) (*Resources, error) {
	postgres, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}

	redisClient := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})

	return &Resources{Postgres: postgres, Redis: redisClient}, nil
}

// Close releases all external service resources.
func (r *Resources) Close() error {
	r.Postgres.Close()
	return r.Redis.Close()
}

// HealthChecks returns dependency probes for the readiness endpoint.
func (r *Resources) HealthChecks() []health.Check {
	return []health.Check{
		{Name: "postgres", Ping: func(ctx context.Context) error { return r.Postgres.Ping(ctx) }},
		{Name: "redis", Ping: func(ctx context.Context) error { return r.Redis.Ping(ctx).Err() }},
	}
}
