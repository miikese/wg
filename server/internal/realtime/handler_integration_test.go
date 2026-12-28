package realtime_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/project-mission/project-mission/server/internal/auth"
	"github.com/project-mission/project-mission/server/internal/health"
	"github.com/project-mission/project-mission/server/internal/httpapi"
	"github.com/project-mission/project-mission/server/internal/protocol"
	"github.com/project-mission/project-mission/server/internal/realtime"
	"github.com/project-mission/project-mission/server/internal/skills"
	"github.com/project-mission/project-mission/server/internal/testutil"
	"github.com/project-mission/project-mission/server/internal/world"
	"github.com/project-mission/project-mission/server/migrations"
)

func send(ctx context.Context, t *testing.T, c *websocket.Conn, raw string) {
	t.Helper()
	if err := c.Write(ctx, websocket.MessageText, []byte(raw)); err != nil {
		t.Fatal(err)
	}
}
func readType(ctx context.Context, t *testing.T, c *websocket.Conn, kind string) protocol.ServerMessage {
	t.Helper()
	for {
		_, raw, err := c.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var m protocol.ServerMessage
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		if m.Type == kind {
			return m
		}
	}
}
func dial(ctx context.Context, t *testing.T, url, token string) *websocket.Conn {
	t.Helper()
	c, response, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": []string{"Bearer " + token}}})
	if response != nil && response.Body != nil {
		_ = response.Body.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.CloseNow() })
	return c
}

func TestAuthenticatedGatewayIntegration(t *testing.T) {
	deps := testutil.StartDependencies(t)
	if err := migrations.Apply(deps.DatabaseURL, false); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, deps.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tokens, err := auth.NewTokens(strings.Repeat("s", 32), time.Minute, 2*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := skills.LoadTree("../../../content/skills.json")
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := auth.NewService(ctx, db, auth.NewPasswords(2), tokens, tree)
	if err != nil {
		t.Fatal(err)
	}
	content, err := world.LoadContent("../../../content/world.json")
	if err != nil {
		t.Fatal(err)
	}
	clock, err := world.NewClock(time.Now(), 20*time.Second, content.Clock)
	if err != nil {
		t.Fatal(err)
	}
	w, err := world.Start(ctx, content, clock)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := realtime.NewHandler(ctx, w, tokens, accounts, logger)
	defer func() {
		if err := h.Shutdown(context.WithoutCancel(ctx)); err != nil {
			t.Error(err)
		}
	}()
	healthHandler := health.NewHandler(nil, time.Second)
	// Use the real HTTP wrappers to verify WebSocket hijacking survives request logging.
	server := httptest.NewServer(httpapi.NewRouter(logger, healthHandler, http.NotFoundHandler(), h))
	defer server.Close()
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/v1/ws"
	player, err := accounts.Register(ctx, "realtime@example.com", "realtime password")
	if err != nil {
		t.Fatal(err)
	}
	pair, err := accounts.Login(ctx, player.Email, "realtime password")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		token  string
		status int
	}{{"", 401}, {"garbage", 401}, {pair.RefreshToken, 401}, {pair.AccessToken, 409}} {
		c, res, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": []string{"Bearer " + tc.token}}})
		if c != nil {
			_ = c.CloseNow()
		}
		if res != nil && res.Body != nil {
			_ = res.Body.Close()
		}
		if err == nil || res == nil || res.StatusCode != tc.status {
			t.Fatalf("preupgrade %d: %v %+v", tc.status, err, res)
		}
	}
	character, err := accounts.CreateCharacter(ctx, player.ID, "WorldRunner")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		suffix, origin string
		status         int
	}{{"?access_token=hidden", "", 401}, {"", "https://foreign.example.com", 403}} {
		conn, res, dialErr := websocket.Dial(ctx, url+tc.suffix, &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": []string{"Bearer " + pair.AccessToken}, "Origin": []string{tc.origin}}})
		if conn != nil {
			_ = conn.CloseNow()
		}
		if res != nil && res.Body != nil {
			_ = res.Body.Close()
		}
		if dialErr == nil || res == nil || res.StatusCode != tc.status {
			t.Fatalf("query/origin policy: %v", dialErr)
		}
	}
	c := dial(ctx, t, url, pair.AccessToken)
	send(ctx, t, c, `{"version":1,"type":"input","move":{"x":1,"z":0},"seq":1}`)
	if m := readType(ctx, t, c, "error"); m.Error.Code != "not_joined" {
		t.Fatalf("prejoin: %+v", m)
	}
	send(ctx, t, c, `{"version":1,"type":"join_zone","zone_id":"unknown"}`)
	if m := readType(ctx, t, c, "error"); m.Error.Code != "unknown_zone" {
		t.Fatal(m)
	}
	send(ctx, t, c, `{"version":1,"type":"join_zone","zone_id":"hub"}`)
	snapshot := readType(ctx, t, c, "snapshot")
	if snapshot.SelfID != character.ID || len(snapshot.Entities) != 1 || snapshot.Entities[0].Name != character.Name {
		t.Fatalf("owned snapshot: %+v", snapshot)
	}
	firstTime := readType(ctx, t, c, "world_time")
	send(ctx, t, c, `{"version":1,"type":"input","move":{"x":1,"z":1},"seq":1}`)
	for {
		m := readType(ctx, t, c, "delta")
		if m.LastSeq == 1 {
			if len(m.Updated) != 1 || m.Updated[0].Position.X <= 0 {
				t.Fatalf("movement: %+v", m)
			}
			break
		}
	}
	send(ctx, t, c, `{"version":1,"type":"input","move":{"x":0,"z":0},"seq":1}`)
	if m := readType(ctx, t, c, "error"); m.Error.Code != "invalid_sequence" {
		t.Fatal(m)
	}
	duplicate := dial(ctx, t, url, pair.AccessToken)
	send(ctx, t, duplicate, `{"version":1,"type":"join_zone","zone_id":"hub"}`)
	if m := readType(ctx, t, duplicate, "error"); m.Error.Code != "already_joined" {
		t.Fatal(m)
	}
	_ = duplicate.CloseNow()
	secondTime := readType(ctx, t, c, "world_time")
	if secondTime.Time.ServerUnixMS <= firstTime.Time.ServerUnixMS || secondTime.Time.ServerUnixMS-firstTime.Time.ServerUnixMS > 6000 || secondTime.Time.DayLengthMS != 20000 {
		t.Fatalf("five-second clock: %+v %+v", firstTime, secondTime)
	}
	thirdTime := readType(ctx, t, c, "world_time")
	interval := thirdTime.Time.ServerUnixMS - secondTime.Time.ServerUnixMS
	if interval < 4900 || interval > 6000 {
		t.Fatalf("periodic clock interval: %d ms", interval)
	}
	// All four events arrive during one accelerated day, with strictly increasing ticks.
	events := make(map[string]bool)
	eventCtx, eventCancel := context.WithTimeout(ctx, 22*time.Second)
	for len(events) < 4 {
		m := readType(eventCtx, t, c, "time_event")
		events[m.Event] = true
	}
	eventCancel()
	for _, name := range []string{"dawn", "day", "dusk", "night"} {
		if !events[name] {
			t.Fatalf("missing event %s", name)
		}
	}
	send(ctx, t, c, `{"version":1,"type":"leave"}`)
	readType(ctx, t, c, "left")
	send(ctx, t, c, `{"version":1,"type":"join_zone","zone_id":"hub"}`)
	snapshot = readType(ctx, t, c, "snapshot")
	if snapshot.Entities[0].Position != (protocol.Vector{}) {
		t.Fatal("rejoin did not reset spawn")
	}
	// Strict protocol validation prevents a client-provided position/identity.
	send(ctx, t, c, `{"version":1,"type":"input","move":{"x":1,"z":0},"seq":2,"position":{"x":500,"z":500}}`)
	if m := readType(ctx, t, c, "error"); m.Error.Code != "invalid_input" {
		t.Fatal(m)
	}
	_, _, err = c.Read(ctx)
	if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatalf("invalid frame close: %v", err)
	}
	// A short-lived signed access token closes an established connection at expiry.
	shortTokens, err := auth.NewTokens(strings.Repeat("s", 32), 2*time.Second, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	shortAccounts, err := auth.NewService(ctx, db, auth.NewPasswords(1), shortTokens, tree)
	if err != nil {
		t.Fatal(err)
	}
	shortPair, err := shortAccounts.Login(ctx, player.Email, "realtime password")
	if err != nil {
		t.Fatal(err)
	}
	expiring := dial(ctx, t, url, shortPair.AccessToken)
	for {
		_, _, err = expiring.Read(ctx)
		if err != nil {
			break
		}
	}
	if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatalf("expiry close: %v", err)
	}
	live := dial(ctx, t, url, pair.AccessToken)
	send(ctx, t, live, `{"version":1,"type":"join_zone","zone_id":"hub"}`)
	readType(ctx, t, live, "snapshot")
	readType(ctx, t, live, "world_time")
	shutdownCtx, shutdownCancel := context.WithTimeout(ctx, 3*time.Second)
	defer shutdownCancel()
	// Read concurrently so the close handshake can complete during shutdown.
	closed := make(chan error, 1)
	go func() {
		for {
			_, _, readErr := live.Read(ctx)
			if readErr != nil {
				closed <- readErr
				return
			}
		}
	}()
	if err := h.Shutdown(shutdownCtx); err != nil {
		t.Fatal(err)
	}
	if err := <-closed; websocket.CloseStatus(err) != websocket.StatusGoingAway && !errors.Is(err, context.Canceled) {
		t.Fatalf("shutdown close: %v", err)
	}
}
