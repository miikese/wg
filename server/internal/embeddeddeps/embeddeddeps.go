// Package embeddeddeps runs local PostgreSQL and Redis processes for development and tests.
package embeddeddeps

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/alicebob/miniredis/v2"
	embeddedpostgres "github.com/fergusstrange/embedded-postgres"
)

// Options controls the local dependency processes.
type Options struct {
	BaseDir      string
	CacheDir     string
	PostgresPort uint32
	RedisAddr    string
	LogOutput    io.Writer
}

// Services owns the embedded dependency processes.
type Services struct {
	postgres *embeddedpostgres.EmbeddedPostgres
	redis    *miniredis.Miniredis
}

// Start launches PostgreSQL and Redis using files beneath BaseDir.
func Start(options Options) (*Services, error) {
	if options.BaseDir == "" {
		return nil, errors.New("embedded dependency base directory must not be empty")
	}
	if options.PostgresPort == 0 {
		return nil, errors.New("embedded PostgreSQL port must not be zero")
	}
	if options.RedisAddr == "" {
		return nil, errors.New("embedded Redis address must not be empty")
	}
	if options.LogOutput == nil {
		options.LogOutput = io.Discard
	}

	postgresDir := filepath.Join(options.BaseDir, "postgres")
	if err := os.MkdirAll(postgresDir, 0o750); err != nil {
		return nil, fmt.Errorf("create embedded dependency directory: %w", err)
	}
	cacheDir := options.CacheDir
	if cacheDir == "" {
		cacheDir = filepath.Join(postgresDir, "cache")
	}

	postgresConfig := embeddedpostgres.DefaultConfig().
		Version(embeddedpostgres.V16).
		Port(options.PostgresPort).
		Database("mission").
		Username("mission").
		Password("mission").
		CachePath(cacheDir).
		RuntimePath(filepath.Join(postgresDir, "runtime")).
		BinariesPath(filepath.Join(postgresDir, "binaries")).
		DataPath(filepath.Join(postgresDir, "data")).
		Logger(options.LogOutput)

	postgres := embeddedpostgres.NewDatabase(postgresConfig)
	if err := postgres.Start(); err != nil {
		return nil, fmt.Errorf("start embedded PostgreSQL: %w", err)
	}

	redisServer := miniredis.NewMiniRedis()
	if err := redisServer.StartAddr(options.RedisAddr); err != nil {
		return nil, errors.Join(fmt.Errorf("start embedded Redis: %w", err), postgres.Stop())
	}

	return &Services{postgres: postgres, redis: redisServer}, nil
}

// Close stops Redis and PostgreSQL.
func (s *Services) Close() error {
	s.redis.Close()
	return s.postgres.Stop()
}
