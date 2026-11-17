// Package testutil provides shared integration-test infrastructure.
package testutil

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/project-mission/project-mission/server/internal/embeddeddeps"
)

// Dependencies contains connection details for isolated PostgreSQL and Redis instances.
type Dependencies struct {
	DatabaseURL string
	RedisAddr   string
}

// StartDependencies starts Docker-free PostgreSQL and Redis instances for a test.
func StartDependencies(t testing.TB) Dependencies {
	t.Helper()

	postgresPort := freePort(t)
	redisPort := freePort(t)
	services, err := embeddeddeps.Start(embeddeddeps.Options{
		BaseDir:      filepath.Join(t.TempDir(), "dependencies"),
		CacheDir:     postgresCacheDir(t),
		PostgresPort: postgresPort,
		RedisAddr:    fmt.Sprintf("127.0.0.1:%d", redisPort),
	})
	if err != nil {
		t.Fatalf("start test dependencies: %v", err)
	}
	t.Cleanup(func() {
		if err := services.Close(); err != nil {
			t.Errorf("stop test dependencies: %v", err)
		}
	})

	return Dependencies{
		DatabaseURL: fmt.Sprintf("postgres://mission:mission@127.0.0.1:%d/mission?sslmode=disable", postgresPort),
		RedisAddr:   fmt.Sprintf("127.0.0.1:%d", redisPort),
	}
}

func postgresCacheDir(t testing.TB) string {
	t.Helper()
	if cacheDir := os.Getenv("EMBEDDED_POSTGRES_CACHE_DIR"); cacheDir != "" {
		return cacheDir
	}

	directory, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working directory: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(directory, "go.mod")); err == nil {
			return filepath.Join(directory, ".devdata", "postgres", "cache")
		} else if !os.IsNotExist(err) {
			t.Fatalf("inspect module root: %v", err)
		}

		parent := filepath.Dir(directory)
		if parent == directory {
			t.Fatal("find module root: go.mod not found")
		}
		directory = parent
	}
}

func freePort(t testing.TB) uint32 {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve test port: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatalf("release test port: %v", err)
	}
	if port < 1 || port > 65535 {
		t.Fatalf("reserved invalid TCP port: %d", port)
	}
	return uint32(port)
}
