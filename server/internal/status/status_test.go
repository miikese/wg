package status

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/project-mission/project-mission/server/internal/health"
)

func TestHandler(t *testing.T) {
	tests := []struct {
		name       string
		redisPing  func(context.Context) error
		wantStatus string
		wantRedis  string
	}{
		{name: "ready", redisPing: func(context.Context) error { return nil }, wantStatus: "ready", wantRedis: "ok"},
		{name: "degraded", redisPing: func(context.Context) error { return errors.New("down") }, wantStatus: "degraded", wantRedis: "unavailable"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			startedAt := time.Date(2026, time.November, 17, 10, 0, 0, 0, time.UTC)
			healthHandler := health.NewHandler([]health.Check{
				{Name: "postgres", Ping: func(context.Context) error { return nil }},
				{Name: "redis", Ping: test.redisPing},
			}, time.Second)
			handler := NewHandler(healthHandler, "v0.1.0", "test", startedAt)
			handler.now = func() time.Time { return startedAt.Add(12 * time.Second) }

			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/status", nil))

			var body response
			if err := json.NewDecoder(recorder.Body).Decode(&body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if recorder.Code != http.StatusOK || body.Status != test.wantStatus || body.Version != "v0.1.0" || body.UptimeSeconds != 12 {
				t.Fatalf("unexpected response: status=%d body=%+v", recorder.Code, body)
			}
			if body.Dependencies["postgres"] != "ok" || body.Dependencies["redis"] != test.wantRedis {
				t.Fatalf("unexpected dependency states: %+v", body.Dependencies)
			}
		})
	}
}
