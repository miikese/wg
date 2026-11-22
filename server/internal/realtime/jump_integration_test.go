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
	"github.com/project-mission/project-mission/server/internal/protocol"
	"github.com/project-mission/project-mission/server/internal/realtime"
	"github.com/project-mission/project-mission/server/internal/world"
)

func TestSharedJumpGateway(t *testing.T) {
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
	key := strings.Repeat("f", 32)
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
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/v1/ws"
	connect := func(id string) *websocket.Conn {
		t.Helper()
		now := time.Now()
		claims := auth.Claims{Use: "access", RegisteredClaims: jwt.RegisteredClaims{
			Issuer: "project-mission", Subject: id, Audience: jwt.ClaimStrings{"project-mission-client"},
			ID: "10000000-0000-4000-8000-000000000001", IssuedAt: jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
		}}
		raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(key))
		if err != nil {
			t.Fatal(err)
		}
		return dial(ctx, t, url, raw)
	}
	const aID, bID = "20000000-0000-4000-8000-000000000001", "20000000-0000-4000-8000-000000000002"
	a, b := connect(aID), connect(bID)

	join := func(c *websocket.Conn) {
		t.Helper()
		send(ctx, t, c, `{"version":1,"type":"join_zone","zone_id":"hub"}`)
		readType(ctx, t, c, "snapshot")
	}
	join(a)
	join(b)
	send(ctx, t, a, `{"version":1,"type":"input","seq":1,"move":{"x":0,"z":0},"jump":true}`)
	waitFlight := func(c *websocket.Conn, airborne bool) protocol.Entity {
		t.Helper()
		for {
			m := readType(ctx, t, c, "delta")
			for _, e := range append(m.Added, m.Updated...) {
				if e.ID == aID && (e.Flight.Height > 0) == airborne {
					return e
				}
			}
		}
	}
	if e := waitFlight(a, true); e.Position != (protocol.Vector{}) {
		t.Fatal("stationary jump moved anchor", e)
	}
	if e := waitFlight(b, true); e.Flight.Height > 1.8+1e-9 {
		t.Fatal("shared height exceeded limit", e)
	}
	if e := waitFlight(b, false); e.Flight.Velocity != 0 {
		t.Fatal("landing retained velocity", e)
	}
	// Release/press on the same socket permits another complete authoritative arc.
	send(ctx, t, a, `{"version":1,"type":"input","seq":2,"move":{"x":0,"z":0}}`)
	send(ctx, t, a, `{"version":1,"type":"input","seq":3,"move":{"x":0,"z":0},"jump":true}`)
	waitFlight(b, true)
	waitFlight(b, false)
}
