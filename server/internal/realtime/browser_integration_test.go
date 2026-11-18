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
	"github.com/project-mission/project-mission/server/internal/realtime"
	"github.com/project-mission/project-mission/server/internal/world"
)

func TestBrowserSocketAuthentication(t *testing.T) {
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
	w, err := world.Start(ctx, content, clock)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	key := strings.Repeat("b", 32)
	tokens, err := auth.NewTokens(key, time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	h := realtime.NewHandler(ctx, w, tokens, securityAccounts{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer func() { _ = h.Shutdown(context.WithoutCancel(ctx)) }()
	mux := http.NewServeMux()
	h.Routes(mux)
	server := httptest.NewServer(mux)
	defer server.Close()
	sign := func(use, player string) string {
		t.Helper()
		now := time.Now()
		claims := auth.Claims{Use: use, Family: "10000000-0000-4000-8000-000000000001", RegisteredClaims: jwt.RegisteredClaims{
			Issuer: "project-mission", Subject: player, Audience: jwt.ClaimStrings{"project-mission-client"}, ID: "10000000-0000-4000-8000-000000000002",
			IssuedAt: jwt.NewNumericDate(now), NotBefore: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
		}}
		raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(key))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	player := "20000000-0000-4000-8000-000000000001"
	access := sign("access", player)
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/v1/ws"
	for _, tc := range []struct{ name, token, origin, suffix string }{
		{"refresh token", sign("refresh", player), server.URL, ""},
		{"invalid signature", access + "bad", server.URL, ""},
		{"foreign origin", access, "http://other.test", ""},
		{"missing origin", access, "", ""},
		{"query token", access, server.URL, "?token=bad"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn, response, err := websocket.Dial(ctx, url+tc.suffix, &websocket.DialOptions{Subprotocols: []string{"mission.v1", "bearer." + tc.token}, HTTPHeader: http.Header{"Origin": {tc.origin}}})
			if conn != nil {
				_ = conn.CloseNow()
			}
			if response != nil && response.Body != nil {
				_ = response.Body.Close()
			}
			if err == nil || response == nil || response.StatusCode != http.StatusUnauthorized {
				t.Fatal("browser credential not rejected", err)
			}
		})
	}
	conn, response, err := websocket.Dial(ctx, url, &websocket.DialOptions{Subprotocols: []string{"mission.v1", "bearer." + access}, HTTPHeader: http.Header{"Origin": {server.URL}}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.CloseNow() }()
	if conn.Subprotocol() != "mission.v1" || strings.Contains(response.Header.Get("Sec-WebSocket-Protocol"), access) {
		t.Fatal("upgrade echoed a private credential")
	}
	if response.Body != nil {
		_ = response.Body.Close()
	}
	send(ctx, t, conn, `{"version":1,"type":"join_zone","zone_id":"hub"}`)
	snapshot := readType(ctx, t, conn, "snapshot")
	if snapshot.SelfID != player || len(snapshot.Entities) != 1 {
		t.Fatal("browser did not join its owned character")
	}
	send(ctx, t, conn, `{"version":1,"type":"input","seq":1,"move":{"x":1,"z":0}}`)
	for {
		delta := readType(ctx, t, conn, "delta")
		if delta.LastSeq == 1 {
			if len(delta.Updated) != 1 || delta.Updated[0].Position.X <= 0 {
				t.Fatal("browser input did not drive authoritative movement")
			}
			break
		}
	}
}
