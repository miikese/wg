// Package testutil provides shared integration-test infrastructure.
package testutil

import (
	"fmt"
	"net"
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
		PostgresPort: uint32(postgresPort),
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

func freePort(t testing.TB) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve test port: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatalf("release test port: %v", err)
	}
	return port
}
