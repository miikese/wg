package observability

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMetricsIsolationLabelsAndScrape(t *testing.T) {
	m, independent := NewMetrics(), NewMetrics()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /test", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204); w.WriteHeader(503) })
	m.WithDependencies(func(context.Context) map[string]string {
		return map[string]string{"postgres": "ok", "redis": "unavailable"}
	})
	m.Routes(mux)
	m.WorldTick(10*time.Millisecond, 3)
	m.SocketOpened()
	m.SocketOpened()
	m.SocketClosed()
	m.Message("input")
	m.Message("attacker-secret")
	m.Reject("invalid_sequence")
	m.Reject("attacker-secret")
	for _, path := range []string{"/test?access_token=secret", "/attacker-secret", "/attacker-secret-2"} {
		m.HTTP(mux, mux).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", path, nil))
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Type"), "text/plain") {
		t.Fatal("invalid Prometheus response", w.Code, w.Header())
	}
	raw := w.Body.String()
	for _, expected := range []string{
		`mission_http_requests_total{route="GET /test",status="204"} 1`,
		`mission_http_requests_total{route="unmatched",status="404"} 2`,
		`mission_dependency_up{dependency="postgres"} 1`, `mission_dependency_up{dependency="redis"} 0`,
		`mission_websocket_connections 1`, `mission_world_ticks_total 1`, `mission_world_players 3`,
		`mission_world_tick_work_seconds_count 1`, `go_goroutines`,
	} {
		if !strings.Contains(raw, expected) {
			t.Fatal("missing metric", expected)
		}
	}
	if strings.Contains(raw, "attacker-secret") || strings.Contains(raw, "access_token") {
		t.Fatal("unbounded/private metric labels")
	}
	other := http.NewServeMux()
	independent.Routes(other)
	w = httptest.NewRecorder()
	other.ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	if strings.Contains(w.Body.String(), "mission_world_ticks_total 1") {
		t.Fatal("registries share mutable state")
	}
}
