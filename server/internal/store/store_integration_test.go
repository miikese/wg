package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/project-mission/project-mission/server/internal/config"
	"github.com/project-mission/project-mission/server/internal/store"
	"github.com/project-mission/project-mission/server/internal/testutil"
)

func TestOpenWithEmbeddedDependencies(t *testing.T) {
	dependencies := testutil.StartDependencies(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	resources, err := store.Open(ctx, config.Config{
		DatabaseURL: dependencies.DatabaseURL,
		RedisAddr:   dependencies.RedisAddr,
	})
	if err != nil {
		t.Fatalf("open resources: %v", err)
	}
	t.Cleanup(func() {
		if err := resources.Close(); err != nil {
			t.Errorf("close resources: %v", err)
		}
	})

	for _, check := range resources.HealthChecks() {
		if err := check.Ping(ctx); err != nil {
			t.Errorf("%s health check: %v", check.Name, err)
		}
	}
}
