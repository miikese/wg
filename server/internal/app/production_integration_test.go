package app

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/project-mission/project-mission/server/internal/config"
	"github.com/project-mission/project-mission/server/internal/testutil"
	"github.com/project-mission/project-mission/server/migrations"
)

func TestProductionGatewayPrivateProbesAndProxyQuotas(t *testing.T) {
	deps := testutil.StartDependencies(t)
	if err := migrations.Apply(deps.DatabaseURL, false); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	for key, value := range map[string]string{
		"APP_ENV": "production", "DEV_EMBEDDED_DEPS": "false", "HTTP_ADDR": address,
		"DATABASE_URL": deps.DatabaseURL, "REDIS_ADDR": deps.RedisAddr, "REDIS_PASSWORD": "",
		"JWT_SECRET": strings.Repeat("p", 32), "TRUSTED_PROXY_CIDRS": "127.0.0.1/32",
		"API_RATE_LIMIT": "2", "API_RATE_WINDOW": "1m", "AUTH_RATE_LIMIT": "10",
		"WORLD_CONTENT_PATH": "../../../content/world.json", "ITEMS_CONTENT_PATH": "../../../content/items.json",
		"OUTFITS_CONTENT_PATH": "../../../content/outfits.json",
		"HOUSES_CONTENT_DIR":   "../../../content/houses", "MISSIONS_CONTENT_DIR": "../../../content/missions",
		"SOCIAL_CONTENT_PATH":      "../../../content/social.json",
		"SKILLS_CONTENT_PATH":      "../../../content/skills.json",
		"BROWSER_HUB_CONTENT_PATH": "../../../content/client_hub.json",
	} {
		t.Setenv(key, value)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	completed := make(chan error, 1)
	go func() { completed <- Run(ctx, cfg, slog.New(slog.NewJSONHandler(io.Discard, nil))) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-completed:
			if err != nil {
				t.Error("gateway exit", err)
			}
		case <-time.After(15 * time.Second):
			t.Error("gateway failed to drain")
		}
	})
	client := &http.Client{Timeout: 5 * time.Second}
	url := "http://" + address
	deadline := time.Now().Add(30 * time.Second)
	for {
		response, err := client.Get(url + "/readyz")
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode == 200 {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("production gateway readiness timed out", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	request := func(path, forwarded string, status int) string {
		t.Helper()
		r, err := http.NewRequestWithContext(ctx, http.MethodGet, url+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if forwarded != "" {
			r.Header.Set("X-Forwarded-For", forwarded)
		}
		response, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()
		raw, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != status {
			t.Fatalf("%s status=%d want=%d err=%v", path, response.StatusCode, status, err)
		}
		return string(raw)
	}
	request("/metrics", "", 200)
	if !strings.Contains(request("/play", "", 200), "id=\"world\"") {
		t.Fatal("production gateway does not serve the browser client")
	}
	request("/debug/world", "", 404)
	request("/api/v1/characters", "", 400)
	request("/api/v1/characters", "203.0.113.1", 401)
	request("/api/v1/characters", "203.0.113.1", 401)
	request("/api/v1/characters", "203.0.113.1", 429)
	request("/api/v1/characters", "203.0.113.2", 401)
	request("/readyz", "", 200)
	raw := request("/metrics", "", 200)
	for _, metric := range []string{
		`mission_dependency_up{dependency="postgres"} 1`,
		`mission_dependency_up{dependency="redis"} 1`,
		`mission_http_requests_total{route="GET /api/v1/characters",status="429"} 1`,
	} {
		if !strings.Contains(raw, metric) {
			t.Fatal("production telemetry missing", metric)
		}
	}
}
