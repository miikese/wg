package realtime_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/golang-jwt/jwt/v5"
	"github.com/project-mission/project-mission/server/internal/auth"
	"github.com/project-mission/project-mission/server/internal/health"
	"github.com/project-mission/project-mission/server/internal/httpapi"
	"github.com/project-mission/project-mission/server/internal/observability"
	"github.com/project-mission/project-mission/server/internal/realtime"
	"github.com/project-mission/project-mission/server/internal/world"
)

type securityAccounts struct{}

func (securityAccounts) Characters(_ context.Context, player string) ([]auth.Character, error) {
	return []auth.Character{{ID: player, Name: "SecurityTest"}}, nil
}

func TestSocketAdmissionAndStrictFrames(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	content, err := world.LoadContent("../../../content/world.json")
	if err != nil {
		t.Fatal(err)
	}
	clock, err := world.NewClock(time.Now(), 24*time.Minute, content.Clock)
	if err != nil {
		t.Fatal(err)
	}
	metrics := observability.NewMetrics()
	w, err := world.StartObserved(ctx, content, clock, metrics.WorldTick)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	key := strings.Repeat("h", 32)
	tokens, err := auth.NewTokens(key, time.Minute, 2*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := realtime.NewHandler(ctx, w, tokens, securityAccounts{}, logger).WithLimits(2, 1).WithMetrics(metrics)
	defer func() { _ = h.Shutdown(context.WithoutCancel(ctx)) }()
	mux := httpapi.NewMux(health.NewHandler(nil, time.Second), http.NotFoundHandler(), h, metrics)
	server := httptest.NewServer(metrics.HTTP(httpapi.Middleware(logger, httpapi.Security(mux, nil, nil), mux), mux))
	defer server.Close()
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/v1/ws"
	access := func(player string) string {
		t.Helper()
		now := time.Now()
		claims := auth.Claims{Use: "access", RegisteredClaims: jwt.RegisteredClaims{
			Issuer: "project-mission", Subject: player, Audience: jwt.ClaimStrings{"project-mission-client"},
			ID: "10000000-0000-4000-8000-000000000001", IssuedAt: jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
		}}
		raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(key))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	a := access("20000000-0000-4000-8000-000000000001")
	b := access("20000000-0000-4000-8000-000000000002")
	c := access("20000000-0000-4000-8000-000000000003")
	first := dial(ctx, t, url, a)
	second := dial(ctx, t, url, b)
	scrape := func() string {
		t.Helper()
		response, err := server.Client().Get(server.URL + "/metrics")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()
		raw, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != 200 {
			t.Fatal("scrape failed", err)
		}
		return string(raw)
	}
	if !strings.Contains(scrape(), "mission_websocket_connections 2") {
		t.Fatal("accepted upgrades not reflected in telemetry")
	}
	for _, token := range []string{a, c} {
		conn, response, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer " + token}}})
		if conn != nil {
			_ = conn.CloseNow()
		}
		if response != nil && response.Body != nil {
			_ = response.Body.Close()
		}
		if err == nil || response == nil || response.StatusCode != 429 {
			t.Fatal("connection cap not enforced before upgrade", err)
		}
	}
	send(ctx, t, first, `{"version":1,"type":"join_zone","zone_id":"hub"}`)
	readType(ctx, t, first, "snapshot")
	send(ctx, t, first, `{"version":1,"type":"input","seq":1,"move":{"x":0,"x":1,"z":0}}`)
	if m := readType(ctx, t, first, "error"); m.Error.Code != "invalid_input" {
		t.Fatal("duplicate movement field accepted")
	}
	_, _, err = first.Read(ctx)
	if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatal("ambiguous intent did not close with 1008", err)
	}
	_ = second.CloseNow()
	// Reservation release happens asynchronously after the server sees closure.
	deadline := time.Now().Add(time.Second)
	for {
		conn, response, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer " + c}}})
		if response != nil && response.Body != nil {
			_ = response.Body.Close()
		}
		if err == nil {
			_ = conn.CloseNow()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("socket reservation leaked", err)
		}
		time.Sleep(time.Millisecond)
	}
	for !strings.Contains(scrape(), "mission_websocket_connections 0") {
		if time.Now().After(deadline) {
			t.Fatal("connection gauge leaked")
		}
		time.Sleep(time.Millisecond)
	}
	raw := scrape()
	if !strings.Contains(raw, `mission_websocket_rejections_total{reason="invalid_input"} 1`) || !strings.Contains(raw, `mission_http_requests_total{route="GET /api/v1/ws",status="101"}`) {
		t.Fatal("missing rejection or upgrade metrics")
	}
}
