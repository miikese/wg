package realtime_test

import (
	"context"
	"encoding/json"
	"fmt"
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
	"github.com/project-mission/project-mission/server/internal/missions"
	"github.com/project-mission/project-mission/server/internal/realtime"
	"github.com/project-mission/project-mission/server/internal/skills"
	"github.com/project-mission/project-mission/server/internal/testutil"
	"github.com/project-mission/project-mission/server/internal/wardrobe"
	"github.com/project-mission/project-mission/server/internal/world"
	"github.com/project-mission/project-mission/server/migrations"
)

func TestPartnerGatewayInvitationAndAuthority(t *testing.T) {
	deps := testutil.StartDependencies(t)
	if err := migrations.Apply(deps.DatabaseURL, false); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, deps.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := wardrobe.SeedItems(ctx, db, "../../../content/items.json"); err != nil {
		t.Fatal(err)
	}
	tokens, err := auth.NewTokens(strings.Repeat("r", 32), time.Minute, 2*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := skills.LoadTree("../../../content/skills.json")
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := auth.NewService(ctx, db, auth.NewPasswords(1), tokens, tree)
	if err != nil {
		t.Fatal(err)
	}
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
	ds, err := missions.Load("../../../content/missions")
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	manager, err := missions.NewManager(ctx, missions.NewService(db), clock, logger, ds, 8)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	h := realtime.NewMissionHandler(ctx, w, tokens, accounts, logger, wardrobe.NewService(db), nil, manager)
	defer func() {
		if err := h.Shutdown(context.WithoutCancel(ctx)); err != nil {
			t.Error(err)
		}
	}()
	server := httptest.NewServer(httpapi.NewRouter(logger, health.NewHandler(nil, time.Second), http.NotFoundHandler(), h))
	defer server.Close()

	characters := make([]auth.Character, 3)
	connections := make([]*websocket.Conn, 3)
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/v1/ws"
	for n := range connections {
		p, err := accounts.Register(ctx, fmt.Sprintf("partner%d@example.com", n), "mission test password")
		if err != nil {
			t.Fatal(err)
		}
		pair, err := accounts.Login(ctx, p.Email, "mission test password")
		if err != nil {
			t.Fatal(err)
		}
		characters[n], err = accounts.CreateCharacter(ctx, p.ID, fmt.Sprintf("Partner%d", n))
		if err != nil {
			t.Fatal(err)
		}
		connections[n] = dial(ctx, t, url, pair.AccessToken)
	}
	a, b, outsider := connections[0], connections[1], connections[2]
	send(ctx, t, a, `{"version":1,"type":"mission_queue","mission_id":"night_delivery"}`)
	if m := readType(ctx, t, a, "error"); m.Error.Code != "not_joined" {
		t.Fatal(m)
	}
	for _, c := range connections {
		send(ctx, t, c, `{"version":1,"type":"join_zone","zone_id":"hub"}`)
		readType(ctx, t, c, "snapshot")
		readType(ctx, t, c, "world_time")
	}
	send(ctx, t, a, `{"version":1,"type":"mission_start","mission_id":"night_delivery"}`)
	if m := readType(ctx, t, a, "error"); m.Error.Code != "mission_unavailable" {
		t.Fatal("solo entry bypass", m)
	}
	send(ctx, t, a, fmt.Sprintf(`{"version":1,"type":"mission_invite","mission_id":"night_delivery","target_id":%q}`, characters[1].ID))
	first := readType(ctx, t, a, "mission")
	send(ctx, t, outsider, fmt.Sprintf(`{"version":1,"type":"mission_accept","target_id":%q}`, characters[0].ID))
	if m := readType(ctx, t, outsider, "error"); m.Error.Code != "mission_not_found" {
		t.Fatal("foreign invitation consumed", m)
	}
	send(ctx, t, b, fmt.Sprintf(`{"version":1,"type":"mission_accept","target_id":%q}`, characters[0].ID))
	second := readType(ctx, t, b, "mission")
	var firstState, secondState missions.State
	if err := json.Unmarshal(first.Mission, &firstState); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(second.Mission, &secondState); err != nil {
		t.Fatal(err)
	}
	if firstState.RunID != secondState.RunID || len(secondState.Participants) != 2 {
		t.Fatal("pairing identity", firstState, secondState)
	}
	send(ctx, t, a, `{"version":1,"type":"join_zone","zone_id":"hub"}`)
	if m := readType(ctx, t, a, "error"); m.Error.Code != "mission_active" {
		t.Fatal("private isolation", m)
	}
	send(ctx, t, a, `{"version":1,"type":"mission_ready"}`)
	send(ctx, t, b, `{"version":1,"type":"mission_ready"}`)
	for _, c := range []*websocket.Conn{a, b} {
		for {
			m := readType(ctx, t, c, "mission")
			var state missions.State
			if err := json.Unmarshal(m.Mission, &state); err != nil {
				t.Fatal(err)
			}
			if state.Lifecycle == "running" {
				break
			}
		}
	}
	send(ctx, t, b, `{"version":1,"type":"mission_interact","step_id":"distract"}`)
	if m := readType(ctx, t, b, "error"); m.Error.Code != "objective_unavailable" {
		t.Fatal("role bypass", m)
	}
	send(ctx, t, a, `{"version":1,"type":"mission_revive"}`)
	if m := readType(ctx, t, a, "error"); m.Error.Code != "objective_unavailable" {
		t.Fatal("false revive", m)
	}
	send(ctx, t, a, `{"version":1,"type":"mission_ping"}`)
	for {
		m := readType(ctx, t, b, "mission")
		var state missions.State
		if err := json.Unmarshal(m.Mission, &state); err != nil {
			t.Fatal(err)
		}
		if len(state.Pings) == 1 {
			if state.Pings[0].CharacterID != characters[0].ID || state.Pings[0].Position != state.Participants[0].Position {
				t.Fatal("ping authority", state)
			}
			break
		}
	}
	send(ctx, t, a, `{"version":1,"type":"mission_ping","position":{"x":999,"z":999}}`)
	if m := readType(ctx, t, a, "error"); m.Error.Code != "invalid_input" {
		t.Fatal("forged ping", m)
	}
	if _, _, err := a.Read(ctx); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatal("forged ping socket", err)
	}
	view, err := w.Inspect(ctx)
	if err != nil || view.PlayerCount != 1 {
		t.Fatal("private world memberships", view, err)
	}
	send(ctx, t, b, `{"version":1,"type":"mission_leave"}`)
}
