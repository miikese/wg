package realtime_test

import (
	"context"
	"encoding/json"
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
	"github.com/project-mission/project-mission/server/internal/houses"
	"github.com/project-mission/project-mission/server/internal/httpapi"
	"github.com/project-mission/project-mission/server/internal/protocol"
	"github.com/project-mission/project-mission/server/internal/realtime"
	"github.com/project-mission/project-mission/server/internal/skills"
	"github.com/project-mission/project-mission/server/internal/testutil"
	"github.com/project-mission/project-mission/server/internal/wardrobe"
	"github.com/project-mission/project-mission/server/internal/world"
	"github.com/project-mission/project-mission/server/migrations"
)

func wardrobeState(ctx context.Context, t *testing.T, c *websocket.Conn, action string) wardrobe.State {
	t.Helper()
	m := readType(ctx, t, c, "wardrobe")
	if m.Action != action {
		t.Fatalf("action: %+v", m)
	}
	var state wardrobe.State
	if err := json.Unmarshal(m.Wardrobe, &state); err != nil {
		t.Fatal(err)
	}
	return state
}

func observeAppearance(ctx context.Context, t *testing.T, c *websocket.Conn, id string, version uint64) protocol.Entity {
	t.Helper()
	for {
		m := readType(ctx, t, c, "delta")
		if len(m.Wardrobe) > 0 {
			t.Fatal("private wardrobe leaked to observer")
		}
		for _, entities := range [][]protocol.Entity{m.Added, m.Updated} {
			for _, entity := range entities {
				if entity.ID == id && entity.AppearanceVersion == version && entity.Appearance != nil {
					return entity
				}
			}
		}
	}
}

func TestWardrobeGatewayIntegration(t *testing.T) {
	deps := testutil.StartDependencies(t)
	if err := migrations.Apply(deps.DatabaseURL, false); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, deps.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := wardrobe.SeedItems(ctx, db, "../../../content/items.json"); err != nil {
		t.Fatal(err)
	}
	wardrobes := wardrobe.NewService(db)
	tokens, err := auth.NewTokens(strings.Repeat("w", 32), time.Minute, 2*time.Minute)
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
	content.Zones[0].ClothingStores = []houses.Point{{Position: content.Zones[0].Spawn, Radius: 2}}
	clock, err := world.NewClock(time.Now(), 24*time.Minute, content.Clock)
	if err != nil {
		t.Fatal(err)
	}
	w, err := world.Start(ctx, content, clock)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := realtime.NewHandler(ctx, w, tokens, accounts, logger, wardrobes)
	defer func() {
		if err := h.Shutdown(context.WithoutCancel(ctx)); err != nil {
			t.Error(err)
		}
	}()
	server := httptest.NewServer(httpapi.NewRouter(logger, health.NewHandler(nil, time.Second), http.NotFoundHandler(), h))
	defer server.Close()
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/v1/ws"
	access := make([]string, 2)
	characters := make([]auth.Character, 2)
	players := make([]string, 2)
	for i, name := range []string{"Wearer", "Observer"} {
		player, err := accounts.Register(ctx, strings.ToLower(name)+"@example.com", "wardrobe password")
		if err != nil {
			t.Fatal(err)
		}
		pair, err := accounts.Login(ctx, player.Email, "wardrobe password")
		if err != nil {
			t.Fatal(err)
		}
		access[i] = pair.AccessToken
		players[i] = player.ID
		characters[i], err = accounts.CreateCharacter(ctx, player.ID, name)
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := wardrobes.Grant(ctx, players[1], "solar_halo", "mission"); err != nil {
		t.Fatal(err)
	}
	c := dial(ctx, t, url, access[0])
	send(ctx, t, c, `{"version":1,"type":"list_inventory"}`)
	state := wardrobeState(ctx, t, c, "list_inventory")
	// New players start with every starter item: one per slot across the
	// catalog (head, top, bottom, shoes, accessory, vest) plus the three
	// full-skin outfit types (Town Resident, Courier, Infiltrator).
	if len(state.Items) != 9 || len(state.Equipped) != 0 {
		t.Fatal("initial inventory", state)
	}
	send(ctx, t, c, `{"version":1,"type":"equip","item_id":"canvas_cap"}`)
	if m := readType(ctx, t, c, "error"); m.Error.Code != "not_joined" {
		t.Fatal(m)
	}
	send(ctx, t, c, `{"version":1,"type":"join_zone","zone_id":"hub"}`)
	snapshot := readType(ctx, t, c, "snapshot")
	if snapshot.Entities[0].Appearance == nil || snapshot.Entities[0].AppearanceVersion != 1 {
		t.Fatal("join wardrobe missing")
	}
	readType(ctx, t, c, "world_time")
	send(ctx, t, c, `{"version":1,"type":"equip","item_id":"canvas_cap"}`)
	state = wardrobeState(ctx, t, c, "equip")
	if state.Equipped["head"] != "canvas_cap" || state.AppearanceVersion != 2 {
		t.Fatal("equip", state)
	}
	observer := dial(ctx, t, url, access[1])
	send(ctx, t, observer, `{"version":1,"type":"join_zone","zone_id":"hub"}`)
	snapshot = readType(ctx, t, observer, "snapshot")
	found := false
	for _, entity := range snapshot.Entities {
		if entity.ID == characters[0].ID {
			found = true
			if entity.Appearance == nil || entity.Appearance.Head != "wardrobe/head/canvas_cap" || entity.AppearanceVersion != 2 {
				t.Fatal("spawn appearance", entity)
			}
		}
	}
	if !found {
		t.Fatal("wearer absent from observer snapshot")
	}
	readType(ctx, t, observer, "world_time")
	for _, item := range []string{"missing", "solar_halo"} {
		send(ctx, t, c, `{"version":1,"type":"equip","item_id":"`+item+`"}`)
		if m := readType(ctx, t, c, "error"); m.Error.Code != "item_not_owned" {
			t.Fatal("foreign/invalid item", m)
		}
	}
	send(ctx, t, c, `{"version":1,"type":"save_preset","preset_id":1,"name":"My cap"}`)
	state = wardrobeState(ctx, t, c, "save_preset")
	if len(state.Presets) != 1 || state.Presets[0].Outfit["head"] != "canvas_cap" || state.AppearanceVersion != 2 {
		t.Fatal("preset", state)
	}
	send(ctx, t, observer, `{"version":1,"type":"load_preset","preset_id":1}`)
	if m := readType(ctx, t, observer, "error"); m.Error.Code != "preset_not_found" {
		t.Fatal("foreign preset", m)
	}
	send(ctx, t, c, `{"version":1,"type":"unequip","slot":"head"}`)
	state = wardrobeState(ctx, t, c, "unequip")
	entity := observeAppearance(ctx, t, observer, characters[0].ID, state.AppearanceVersion)
	if *entity.Appearance != (protocol.Appearance{}) {
		t.Fatal("stationary outfit clear missing", entity)
	}
	send(ctx, t, c, `{"version":1,"type":"load_preset","preset_id":1}`)
	state = wardrobeState(ctx, t, c, "load_preset")
	entity = observeAppearance(ctx, t, observer, characters[0].ID, state.AppearanceVersion)
	if entity.Appearance.Head != "wardrobe/head/canvas_cap" {
		t.Fatal("loaded outfit not visible")
	}
	send(ctx, t, c, `{"version":1,"type":"input","move":{"x":1,"z":0},"seq":1}`)
	for {
		m := readType(ctx, t, observer, "delta")
		found = false
		for _, entity := range m.Updated {
			if entity.ID == characters[0].ID && entity.Position.X > 0 {
				found = true
				if entity.Appearance != nil || entity.AppearanceVersion != state.AppearanceVersion {
					t.Fatal("movement resent appearance", entity)
				}
			}
		}
		if found {
			break
		}
	}
	send(ctx, t, c, `{"version":1,"type":"list_inventory"}`)
	listed := wardrobeState(ctx, t, c, "list_inventory")
	if listed.AppearanceVersion != state.AppearanceVersion || listed.Equipped["head"] != "canvas_cap" {
		t.Fatal("list mutated outfit")
	}
	send(ctx, t, c, `{"version":1,"type":"leave"}`)
	readType(ctx, t, c, "left")
	_ = c.CloseNow()
	c = dial(ctx, t, url, access[0])
	send(ctx, t, c, `{"version":1,"type":"join_zone","zone_id":"hub"}`)
	snapshot = readType(ctx, t, c, "snapshot")
	found = false
	for _, entity := range snapshot.Entities {
		if entity.ID == characters[0].ID {
			found = true
			if entity.Appearance == nil || entity.Appearance.Head != "wardrobe/head/canvas_cap" || entity.AppearanceVersion != state.AppearanceVersion {
				t.Fatal("reconnect lost outfit", entity)
			}
		}
	}
	if !found {
		t.Fatal("self missing")
	}
	readType(ctx, t, c, "world_time")
	send(ctx, t, c, `{"version":1,"type":"equip","item_id":"canvas_cap","player_id":"foreign"}`)
	if m := readType(ctx, t, c, "error"); m.Error.Code != "invalid_input" {
		t.Fatal("forged identity accepted")
	}
	if _, _, err := c.Read(ctx); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatal("invalid identity frame did not close", err)
	}
	// Dependency failures fail closed without mutating public appearance.
	db.Close()
	send(ctx, t, observer, `{"version":1,"type":"equip","item_id":"canvas_cap"}`)
	if m := readType(ctx, t, observer, "error"); m.Error.Code != "service_unavailable" {
		t.Fatal("database failure", m)
	}
	_ = observer.CloseNow()
}
