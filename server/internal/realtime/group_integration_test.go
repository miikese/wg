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

func TestGroupGatewayAdmissionAndAuthority(t *testing.T) {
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
	clock, err := world.NewClock(time.Now().Add(-21*time.Minute), 24*time.Minute, content.Clock)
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
	send(ctx, t, a, `{"version":1,"type":"mission_group_create","mission_id":"operation_blackout","player_count":8}`)
	if m := readType(ctx, t, a, "error"); m.Error.Code != "not_joined" {
		t.Fatal(m)
	}
	for _, c := range connections {
		send(ctx, t, c, `{"version":1,"type":"join_zone","zone_id":"hub"}`)
		readType(ctx, t, c, "snapshot")
		readType(ctx, t, c, "world_time")
	}
	send(ctx, t, a, `{"version":1,"type":"mission_start","mission_id":"operation_blackout"}`)
	if m := readType(ctx, t, a, "error"); m.Error.Code != "mission_unavailable" {
		t.Fatal("solo bypass", m)
	}
	send(ctx, t, a, `{"version":1,"type":"mission_group_create","mission_id":"operation_blackout","player_count":8}`)
	var first missions.State
	if err := json.Unmarshal(readType(ctx, t, a, "mission").Mission, &first); err != nil {
		t.Fatal(err)
	}
	send(ctx, t, b, `{"version":1,"type":"mission_group_join","run_id":"unknown"}`)
	if m := readType(ctx, t, b, "error"); m.Error.Code != "mission_not_found" {
		t.Fatal("unknown lobby", m)
	}
	send(ctx, t, b, fmt.Sprintf(`{"version":1,"type":"mission_group_join","run_id":%q}`, first.RunID))
	var second missions.State
	if err := json.Unmarshal(readType(ctx, t, b, "mission").Mission, &second); err != nil {
		t.Fatal(err)
	}
	if second.RunID != first.RunID || second.Role != "medic" || len(second.Participants) != 2 || second.Participants[1].Squad != 1 {
		t.Fatal("server roster", second)
	}
	send(ctx, t, a, `{"version":1,"type":"join_zone","zone_id":"hub"}`)
	if m := readType(ctx, t, a, "error"); m.Error.Code != "mission_active" {
		t.Fatal("private isolation", m)
	}
	send(ctx, t, b, `{"version":1,"type":"mission_interact","step_id":"disable_security"}`)
	if m := readType(ctx, t, b, "error"); m.Error.Code != "mission_state" {
		t.Fatal("unready interaction", m)
	}
	view, err := w.Inspect(ctx)
	if err != nil || view.PlayerCount != 1 {
		t.Fatal("private world membership", view, err)
	}
	send(ctx, t, outsider, `{"version":1,"type":"mission_interact","step_id":"escape"}`)
	if m := readType(ctx, t, outsider, "error"); m.Error.Code != "mission_not_found" {
		t.Fatal("foreign command", m)
	}
	send(ctx, t, a, `{"version":1,"type":"input","seq":1,"move":{"x":0,"z":0},"position":{"x":999,"z":999}}`)
	if m := readType(ctx, t, a, "error"); m.Error.Code != "invalid_input" {
		t.Fatal("forged position", m)
	}
	if _, _, err := a.Read(ctx); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatal("forged position socket", err)
	}
	send(ctx, t, b, `{"version":1,"type":"mission_leave"}`)
}
