package realtime_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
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

func TestMissionGatewayAuthorityAndBoard(t *testing.T) {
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
	// Pin the clock to midday ("day" phase) so the board is deterministic
	// regardless of wall clock: half the day length before now, and the 24 min
	// day makes the current fraction 0.5, inside [day, dusk).
	clock, err := world.NewClock(time.Now().Add(-12*time.Minute), 24*time.Minute, content.Clock)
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
	player, err := accounts.Register(ctx, "mission@example.com", "mission test password")
	if err != nil {
		t.Fatal(err)
	}
	pair, err := accounts.Login(ctx, player.Email, "mission test password")
	if err != nil {
		t.Fatal(err)
	}
	boardStatus := func(token, query string, want int) {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/v1/missions"+query, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		if res.StatusCode != want {
			t.Fatal("board status", res.StatusCode, want)
		}
		if want == 200 {
			var board struct {
				Missions []missions.Definition `json:"missions"`
			}
			// The board is filtered by character level and the current world
			// phase; expect exactly the runnable definitions for the pinned day phase.
			day := 0
			for _, d := range ds {
				if d.Type == "solo" || d.Partner != nil || d.Group != nil {
					if slices.Contains(d.TimeOfDay, "day") {
						day++
					}
				}
			}
			if err := json.NewDecoder(res.Body).Decode(&board); err != nil || len(board.Missions) != day {
				t.Fatal(board, err)
			}
		}
	}
	boardStatus("", "", 401)
	boardStatus(pair.RefreshToken, "", 401)
	boardStatus(pair.AccessToken, "", 409)
	character, err := accounts.CreateCharacter(ctx, player.ID, "MissionRunner")
	if err != nil {
		t.Fatal(err)
	}
	boardStatus(pair.AccessToken, "", 200)
	boardStatus(pair.AccessToken, "?level=999", 401)
	if _, err := db.Exec(ctx, "UPDATE characters SET level=2 WHERE id=$1", character.ID); err != nil {
		t.Fatal(err)
	}
	ds[0].MinLevel = 2 // The installed manager retains its frozen level-one definition.
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/v1/ws"
	c := dial(ctx, t, url, pair.AccessToken)
	send(ctx, t, c, `{"version":1,"type":"mission_start","mission_id":"first_delivery"}`)
	if m := readType(ctx, t, c, "error"); m.Error.Code != "not_joined" {
		t.Fatal(m)
	}
	send(ctx, t, c, `{"version":1,"type":"join_zone","zone_id":"hub"}`)
	readType(ctx, t, c, "snapshot")
	readType(ctx, t, c, "world_time")
	send(ctx, t, c, `{"version":1,"type":"mission_start","mission_id":"unknown"}`)
	if m := readType(ctx, t, c, "error"); m.Error.Code != "mission_unavailable" {
		t.Fatal(m)
	}
	send(ctx, t, c, `{"version":1,"type":"mission_start","mission_id":"first_delivery"}`)
	readType(ctx, t, c, "mission")
	view, err := w.Inspect(ctx)
	if err != nil || view.PlayerCount != 0 {
		t.Fatal("mission still in public world", view, err)
	}
	send(ctx, t, c, `{"version":1,"type":"join_zone","zone_id":"hub"}`)
	if m := readType(ctx, t, c, "error"); m.Error.Code != "mission_active" {
		t.Fatal(m)
	}
	send(ctx, t, c, `{"version":1,"type":"equip","item_id":"canvas_cap"}`)
	if m := readType(ctx, t, c, "error"); m.Error.Code != "not_joined" {
		t.Fatal("mission wardrobe bypass", m)
	}
	duplicate := dial(ctx, t, url, pair.AccessToken)
	if m := readType(ctx, t, duplicate, "error"); m.Error.Code != "mission_active" {
		t.Fatal("duplicate socket", m)
	}
	_ = duplicate.CloseNow()
	send(ctx, t, c, `{"version":1,"type":"mission_ready"}`)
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
	send(ctx, t, c, `{"version":1,"type":"mission_interact","step_id":"deliver"}`)
	if m := readType(ctx, t, c, "error"); m.Error.Code != "objective_unavailable" {
		t.Fatal("dependency bypass", m)
	}
	send(ctx, t, c, `{"version":1,"type":"mission_interact","step_id":"collect","complete":true}`)
	if m := readType(ctx, t, c, "error"); m.Error.Code != "invalid_input" {
		t.Fatal("completion forgery", m)
	}
	if _, _, err := c.Read(ctx); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatal("invalid mission frame did not close", err)
	}
}
