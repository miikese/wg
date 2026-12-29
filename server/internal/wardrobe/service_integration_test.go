package wardrobe

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/project-mission/project-mission/server/internal/testutil"
	"github.com/project-mission/project-mission/server/migrations"
)

func TestWardrobeIntegration(t *testing.T) {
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
	for i := 0; i < 2; i++ {
		if err := SeedItems(ctx, db, "../../../content/items.json"); err != nil {
			t.Fatal(err)
		}
	}
	players := make([]string, 2)
	for i := range players {
		if err := db.QueryRow(ctx, "INSERT INTO players(email,password_hash) VALUES ($1,'hash') RETURNING id::text", fmt.Sprintf("wardrobe%d@example.com", i)).Scan(&players[i]); err != nil {
			t.Fatal(err)
		}
	}
	s := NewService(db)
	player, foreign := players[0], players[1]
	state, err := s.ListInventory(ctx, player)
	if err != nil || len(state.Items) != 9 || len(state.Equipped) != 0 || state.AppearanceVersion != 1 {
		t.Fatalf("initial: %+v %v", state, err)
	}
	for _, item := range []string{"missing", "solar_halo"} {
		if _, err := s.Equip(ctx, player, item); !errors.Is(err, ErrNotOwned) {
			t.Fatalf("unowned %s: %v", item, err)
		}
	}
	if err := s.Grant(ctx, foreign, "solar_halo", "mission"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Equip(ctx, player, "solar_halo"); !errors.Is(err, ErrNotOwned) {
		t.Fatal("foreign inventory accepted", err)
	}
	if err := s.Grant(ctx, player, "solar_halo", "shop"); !errors.Is(err, ErrInvalid) {
		t.Fatal("incorrect grant source accepted")
	}
	for i := 0; i < 2; i++ {
		if err := s.Grant(ctx, player, "pilot_goggles", "event"); err != nil {
			t.Fatal(err)
		}
	}
	granted, err := s.ListInventory(ctx, player)
	// Nine starters (six slot items plus the three full-skin outfit types) plus
	// this one event grant.
	if err != nil || len(granted.Items) != 10 {
		t.Fatal("event unlock was not idempotent", granted, err)
	}
	state, err = s.Equip(ctx, player, "canvas_cap")
	if err != nil || state.Equipped["head"] != "canvas_cap" || state.AppearanceVersion != 2 {
		t.Fatalf("equip: %+v %v", state, err)
	}
	state, err = s.Equip(ctx, player, "canvas_cap")
	if err != nil || state.AppearanceVersion != 2 {
		t.Fatal("idempotent equip bumped version")
	}
	for i := 1; i <= 5; i++ {
		if _, err := s.SavePreset(ctx, player, i, fmt.Sprintf("Look %d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.SavePreset(ctx, player, 6, "Sixth"); !errors.Is(err, ErrInvalid) {
		t.Fatal("sixth preset allowed")
	}
	if _, err := s.SavePreset(ctx, player, 1, " "); !errors.Is(err, ErrInvalid) {
		t.Fatal("empty name allowed")
	}
	if _, err := s.LoadPreset(ctx, foreign, 1); !errors.Is(err, ErrPreset) {
		t.Fatal("foreign preset accepted")
	}
	state, err = s.Unequip(ctx, player, "head")
	if err != nil || len(state.Equipped) != 0 || state.AppearanceVersion != 3 {
		t.Fatalf("unequip: %+v %v", state, err)
	}
	state, err = s.Unequip(ctx, player, "head")
	if err != nil || state.AppearanceVersion != 3 {
		t.Fatal("empty unequip bumped version")
	}
	if _, err := s.Unequip(ctx, player, "weapon"); !errors.Is(err, ErrInvalid) {
		t.Fatal("invalid slot allowed")
	}
	state, err = s.LoadPreset(ctx, player, 1)
	if err != nil || state.Equipped["head"] != "canvas_cap" || state.AppearanceVersion != 4 {
		t.Fatalf("load: %+v %v", state, err)
	}
	state, err = s.LoadPreset(ctx, player, 1)
	if err != nil || state.AppearanceVersion != 4 {
		t.Fatal("same preset bumped version")
	}
	if err := s.Grant(ctx, player, "town_resident", "shop"); err != nil {
		t.Fatal(err)
	}
	state, err = s.Equip(ctx, player, "town_resident")
	if err != nil || len(state.Equipped) != 1 || state.Equipped["full_skin"] != "town_resident" {
		t.Fatal("full skin conflict", state, err)
	}
	state, err = s.Equip(ctx, player, "street_tee")
	if err != nil || len(state.Equipped) != 1 || state.Equipped["top"] != "street_tee" {
		t.Fatal("clothes conflict", state, err)
	}
	// A stale preset cannot restore an item removed by a trusted inventory operation.
	if _, err := db.Exec(ctx, "DELETE FROM inventory WHERE player_id=$1 AND item_id='canvas_cap'", player); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "UPDATE items SET starter=false WHERE id='canvas_cap'"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LoadPreset(ctx, player, 1); !errors.Is(err, ErrNotOwned) {
		t.Fatal("stale preset accepted", err)
	}
	state, err = s.ListInventory(ctx, player)
	if err != nil || state.Equipped["top"] != "street_tee" {
		t.Fatal("failed load changed outfit")
	}
	// Concurrent writes must preserve separate slots and the five-preset bound.
	var wg sync.WaitGroup
	failures := make(chan error, 12)
	for _, item := range []string{"cargo_trousers", "canvas_sneakers", "simple_wristband"} {
		wg.Add(1)
		go func(item string) { defer wg.Done(); _, err := s.Equip(ctx, player, item); failures <- err }(item)
	}
	for i := 1; i <= 5; i++ {
		wg.Add(1)
		go func(id int) { defer wg.Done(); _, err := s.SavePreset(ctx, player, id, "Concurrent"); failures <- err }(i)
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		if err != nil {
			t.Fatal(err)
		}
	}
	state, err = s.ListInventory(ctx, player)
	if err != nil || len(state.Equipped) != 4 || len(state.Presets) != 5 {
		t.Fatalf("concurrent: %+v %v", state, err)
	}
	restarted := NewService(db)
	restored, err := restarted.ListInventory(ctx, player)
	if err != nil || restored.AppearanceVersion != state.AppearanceVersion || len(restored.Equipped) != 4 {
		t.Fatal("persistence lost")
	}
	// Relational constraints prevent mismatched slots and foreign ownership even below the service.
	if err := s.WithState(ctx, player, func(locked State) error {
		if locked.AppearanceVersion != state.AppearanceVersion {
			t.Fatal("consumer saw stale state")
		}
		// NOWAIT deterministically proves joins consume appearance under the same wardrobe lock.
		var id string
		if err := db.QueryRow(ctx, "SELECT id::text FROM players WHERE id=$1 FOR UPDATE NOWAIT", player).Scan(&id); err == nil {
			t.Fatal("appearance consumer did not hold player lock")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "INSERT INTO equipped_outfit(player_id,slot,item_id) VALUES ($1,'head','solar_halo')", player); err == nil {
		t.Fatal("foreign item constraint missing")
	}
	if _, err := db.Exec(ctx, "INSERT INTO equipped_outfit(player_id,slot,item_id) VALUES ($1,'head','street_tee')", player); err == nil {
		t.Fatal("slot constraint missing")
	}
}
