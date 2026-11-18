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
	"github.com/project-mission/project-mission/server/internal/testutil"
	"github.com/project-mission/project-mission/server/internal/wardrobe"
	"github.com/project-mission/project-mission/server/internal/world"
	"github.com/project-mission/project-mission/server/migrations"
)

func houseResponse(ctx context.Context, t *testing.T, c *websocket.Conn, action string) protocol.ServerMessage {
	t.Helper()
	for {
		m := readType(ctx, t, c, "house")
		if m.Action == action {
			if m.House == nil || m.House.HomeID == "" || m.House.OwnerID == "" {
				t.Fatal("missing home identity", m)
			}
			return m
		}
	}
}
func houseSend(ctx context.Context, t *testing.T, c *websocket.Conn, kind, home, target string) {
	t.Helper()
	m := protocol.ClientMessage{Version: 1, Type: kind, HomeID: home, TargetID: target}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	send(ctx, t, c, string(raw))
}
func expectHouseError(ctx context.Context, t *testing.T, c *websocket.Conn, code string) {
	t.Helper()
	if m := readType(ctx, t, c, "error"); m.Error == nil || m.Error.Code != code {
		t.Fatal("wrong interaction error", m)
	}
}
func houseSnapshot(ctx context.Context, t *testing.T, c *websocket.Conn, zone string) protocol.ServerMessage {
	t.Helper()
	m := readType(ctx, t, c, "snapshot")
	if m.ZoneID != zone {
		t.Fatal("wrong transfer zone", m)
	}
	readType(ctx, t, c, "world_time")
	return m
}
func TestHouseGatewayIntegration(t *testing.T) {
	deps := testutil.StartDependencies(t)
	if err := migrations.Apply(deps.DatabaseURL, false); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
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
	layouts, err := houses.Load("../../../content/houses")
	if err != nil {
		t.Fatal(err)
	}
	homes := houses.NewService(db, layouts)
	tokens, err := auth.NewTokens(strings.Repeat("h", 32), 2*time.Minute, 3*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := auth.NewService(ctx, db, auth.NewPasswords(1), tokens)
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
	w, err := world.Start(ctx, content, clock, layouts)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := realtime.NewHouseHandler(ctx, w, tokens, accounts, logger, wardrobes, homes)
	defer func() {
		if err := h.Shutdown(context.WithoutCancel(ctx)); err != nil {
			t.Error(err)
		}
	}()
	server := httptest.NewServer(httpapi.NewRouter(logger, health.NewHandler(nil, time.Second), http.NotFoundHandler(), h))
	defer server.Close()
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/v1/ws"
	clients := make([]*websocket.Conn, 3)
	access := make([]string, 3)
	ids := make([]string, 3)
	homeIDs := make([]string, 3)
	for i, name := range []string{"HomeOwner", "HomeGuest", "PublicObserver"} {
		player, err := accounts.Register(ctx, strings.ToLower(name)+"@example.com", "house integration password")
		if err != nil {
			t.Fatal(err)
		}
		pair, err := accounts.Login(ctx, player.Email, "house integration password")
		if err != nil {
			t.Fatal(err)
		}
		access[i] = pair.AccessToken
		ch, err := accounts.CreateCharacter(ctx, player.ID, name)
		if err != nil {
			t.Fatal(err)
		}
		ids[i] = ch.ID
		clients[i] = dial(ctx, t, url, access[i])
		send(ctx, t, clients[i], `{"version":1,"type":"join_zone","zone_id":"hub"}`)
		houseSnapshot(ctx, t, clients[i], "hub")
		m := houseResponse(ctx, t, clients[i], "home")
		homeIDs[i] = m.House.HomeID
		if homeIDs[i] != player.ID || m.House.OwnerID != ch.ID || len(m.House.Layout) == 0 {
			t.Fatal("home ownership", m)
		}
	}
	owner, guest, observer := clients[0], clients[1], clients[2]
	// Every appearance-changing operation fails outside authorized content circles.
	for _, raw := range []string{
		`{"version":1,"type":"equip","item_id":"canvas_cap"}`,
		`{"version":1,"type":"unequip","slot":"head"}`,
		`{"version":1,"type":"load_preset","preset_id":1}`,
	} {
		send(ctx, t, owner, raw)
		expectHouseError(ctx, t, owner, "wardrobe_location_required")
	}
	send(ctx, t, owner, `{"version":1,"type":"list_inventory"}`)
	if state := wardrobeState(ctx, t, owner, "list_inventory"); state.AppearanceVersion != 1 || len(state.Equipped) != 0 {
		t.Fatal("denied mutation changed wardrobe", state)
	}
	houseSend(ctx, t, guest, "enter_house", homeIDs[0], "")
	expectHouseError(ctx, t, guest, "invitation_required")
	houseSend(ctx, t, owner, "enter_house", homeIDs[0], "")
	houseResponse(ctx, t, owner, "entered")
	snap := houseSnapshot(ctx, t, owner, "house:"+homeIDs[0])
	if len(snap.Entities) != 1 || snap.Entities[0].ID != ids[0] {
		t.Fatal("private instance leak", snap)
	}
	// The open-world observer sees removal, never the interior's outfit updates.
	for {
		m := readType(ctx, t, observer, "delta")
		found := false
		for _, id := range m.Removed {
			if id == ids[0] {
				found = true
			}
		}
		if found {
			break
		}
	}
	houseSend(ctx, t, owner, "invite_house", "", ids[1])
	houseResponse(ctx, t, owner, "invite_sent")
	if m := houseResponse(ctx, t, guest, "invited"); m.House.HomeID != homeIDs[0] {
		t.Fatal("wrong invitation", m)
	}
	houseSend(ctx, t, guest, "enter_house", homeIDs[0], "")
	houseResponse(ctx, t, guest, "entered")
	snap = houseSnapshot(ctx, t, guest, "house:"+homeIDs[0])
	if len(snap.Entities) != 2 {
		t.Fatal("guest not isolated with owner", snap)
	}
	houseSend(ctx, t, guest, "kick_house", "", ids[0])
	expectHouseError(ctx, t, guest, "not_house_owner")
	send(ctx, t, owner, `{"version":1,"type":"equip","item_id":"solar_halo"}`)
	expectHouseError(ctx, t, owner, "item_not_owned")
	send(ctx, t, owner, `{"version":1,"type":"equip","item_id":"canvas_cap"}`)
	state := wardrobeState(ctx, t, owner, "equip")
	if state.AppearanceVersion != 2 {
		t.Fatal("outfit version", state)
	}
	if e := observeAppearance(ctx, t, guest, ids[0], state.AppearanceVersion); e.Appearance.Head != "wardrobe/head/canvas_cap" {
		t.Fatal("guest did not see outfit", e)
	}
	send(ctx, t, owner, `{"version":1,"type":"save_preset","preset_id":1,"name":"Home outfit"}`)
	wardrobeState(ctx, t, owner, "save_preset")
	send(ctx, t, owner, `{"version":1,"type":"unequip","slot":"head"}`)
	wardrobeState(ctx, t, owner, "unequip")
	send(ctx, t, owner, `{"version":1,"type":"load_preset","preset_id":1}`)
	state = wardrobeState(ctx, t, owner, "load_preset")
	houseSend(ctx, t, owner, "exit_house", "", "")
	houseResponse(ctx, t, owner, "exited")
	snap = houseSnapshot(ctx, t, owner, "hub")
	var wearer protocol.Entity
	for _, e := range snap.Entities {
		if e.ID == ids[0] {
			wearer = e
		}
	}
	if wearer.Appearance == nil || wearer.Appearance.Head != "wardrobe/head/canvas_cap" || wearer.Position != (protocol.Vector{}) || wearer.AppearanceVersion != state.AppearanceVersion {
		t.Fatal("outfit lost on exit", wearer)
	}
	observeAppearance(ctx, t, observer, ids[0], state.AppearanceVersion)
	// Owner outside can still kick a visitor; the return immediately removes wardrobe access.
	houseSend(ctx, t, owner, "kick_house", "", ids[1])
	houseResponse(ctx, t, owner, "kick_sent")
	houseResponse(ctx, t, guest, "kicked")
	houseSnapshot(ctx, t, guest, "hub")
	send(ctx, t, guest, `{"version":1,"type":"equip","item_id":"canvas_cap"}`)
	expectHouseError(ctx, t, guest, "wardrobe_location_required")
	houseSend(ctx, t, guest, "enter_house", homeIDs[0], "")
	expectHouseError(ctx, t, guest, "invitation_required")
	// Guest's own home is distinct, and it cannot load the owner's preset even inside a mirror.
	houseSend(ctx, t, guest, "enter_house", homeIDs[1], "")
	houseResponse(ctx, t, guest, "entered")
	houseSnapshot(ctx, t, guest, "house:"+homeIDs[1])
	send(ctx, t, guest, `{"version":1,"type":"load_preset","preset_id":1}`)
	expectHouseError(ctx, t, guest, "preset_not_found")
	houseSend(ctx, t, guest, "exit_house", "", "")
	houseResponse(ctx, t, guest, "exited")
	houseSnapshot(ctx, t, guest, "hub")
	houseSend(ctx, t, owner, "invite_house", "", ids[1])
	houseResponse(ctx, t, owner, "invite_sent")
	houseResponse(ctx, t, guest, "invited")
	houseSend(ctx, t, guest, "enter_house", homeIDs[0], "")
	houseResponse(ctx, t, guest, "entered")
	houseSnapshot(ctx, t, guest, "house:"+homeIDs[0])
	// Leaving owner membership cleans guests and invitations while preserving database ownership.
	send(ctx, t, owner, `{"version":1,"type":"leave"}`)
	readType(ctx, t, owner, "left")
	houseResponse(ctx, t, guest, "owner_left")
	houseSnapshot(ctx, t, guest, "hub")
	_ = owner.CloseNow()
	owner = dial(ctx, t, url, access[0])
	clients[0] = owner
	send(ctx, t, owner, `{"version":1,"type":"join_zone","zone_id":"hub"}`)
	snap = houseSnapshot(ctx, t, owner, "hub")
	if m := houseResponse(ctx, t, owner, "home"); m.House.HomeID != homeIDs[0] {
		t.Fatal("reconnect changed home", m)
	}
	send(ctx, t, owner, `{"version":1,"type":"list_inventory"}`)
	persisted := wardrobeState(ctx, t, owner, "list_inventory")
	if persisted.AppearanceVersion != state.AppearanceVersion || persisted.Equipped["head"] != "canvas_cap" {
		t.Fatal("reconnect lost outfit", persisted)
	}
	// Reach the store through authoritative inputs, then change clothes there.
	var seq uint64
	for {
		seq++
		raw, err := json.Marshal(protocol.ClientMessage{Version: 1, Type: "input", Move: &protocol.Vector{X: 1}, Seq: &seq})
		if err != nil {
			t.Fatal(err)
		}
		send(ctx, t, owner, string(raw))
		m := readType(ctx, t, owner, "delta")
		reached := false
		for _, e := range m.Updated {
			if e.ID == ids[0] && e.Position.X >= 10 {
				reached = true
			}
		}
		if reached {
			break
		}
	}
	seq++
	raw, err := json.Marshal(protocol.ClientMessage{Version: 1, Type: "input", Move: &protocol.Vector{}, Seq: &seq})
	if err != nil {
		t.Fatal(err)
	}
	send(ctx, t, owner, string(raw))
	send(ctx, t, owner, `{"version":1,"type":"unequip","slot":"head"}`)
	if changed := wardrobeState(ctx, t, owner, "unequip"); changed.AppearanceVersion != state.AppearanceVersion+1 || len(changed.Equipped) != 0 {
		t.Fatal("store mutation", changed)
	}
	for _, c := range clients {
		_ = c.CloseNow()
	}
}
