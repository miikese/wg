package migrations_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/project-mission/project-mission/server/internal/testutil"
	"github.com/project-mission/project-mission/server/migrations"
)

func TestMigrationRoundTrip(t *testing.T) {
	deps := testutil.StartDependencies(t)
	for i := 0; i < 2; i++ {
		if err := migrations.Apply(deps.DatabaseURL, false); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, deps.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := conn.Close(ctx); err != nil {
			t.Error(err)
		}
	}()
	var player string
	if err := conn.QueryRow(ctx, "INSERT INTO players(email,password_hash) VALUES ('player@example.com','hash') RETURNING id::text").Scan(&player); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, "INSERT INTO players(email,password_hash) VALUES ('player@example.com','hash')"); err == nil {
		t.Fatal("duplicate account allowed")
	}
	if _, err := conn.Exec(ctx, "INSERT INTO characters(player_id,name) VALUES ($1,'Hero')", player); err != nil {
		t.Fatal(err)
	}
	var level, xp, coins int
	if err := conn.QueryRow(ctx, "SELECT level,xp,coins FROM characters WHERE player_id=$1", player).Scan(&level, &xp, &coins); err != nil {
		t.Fatal(err)
	}
	if level != 1 || xp != 0 || coins != 0 {
		t.Fatal("incorrect server defaults")
	}
	if err := migrations.Apply(deps.DatabaseURL, true); err != nil {
		t.Fatal(err)
	}
	// Rolling back the latest migration (000011 character skills) drops the
	// ranks table while weapon_loadouts from 000009 is still present.
	var ranks *string
	if err := conn.QueryRow(ctx, "SELECT to_regclass('character_skills')::text").Scan(&ranks); err != nil || ranks != nil {
		t.Fatalf("character_skills rollback: %v %v", ranks, err)
	}
	var loadoutsAfterRanks *string
	if err := conn.QueryRow(ctx, "SELECT to_regclass('weapon_loadouts')::text").Scan(&loadoutsAfterRanks); err != nil || loadoutsAfterRanks == nil {
		t.Fatalf("weapon_loadouts rolled back too early: %v %v", loadoutsAfterRanks, err)
	}
	if err := migrations.Apply(deps.DatabaseURL, true); err != nil {
		t.Fatal(err)
	}
	// Rolling back the vest-slot migration (000010) restores the original
	// six-slot items CHECK; weapon_loadouts from 000009 is still present.
	var allowsVest bool
	if err := conn.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_constraint WHERE conname='items_slot_check' AND pg_get_constraintdef(oid) LIKE '%vest%')`).Scan(&allowsVest); err != nil || allowsVest {
		t.Fatalf("vest slot still allowed after rollback: %v %v", allowsVest, err)
	}
	var loadoutsAfterVest *string
	if err := conn.QueryRow(ctx, "SELECT to_regclass('weapon_loadouts')::text").Scan(&loadoutsAfterVest); err != nil || loadoutsAfterVest == nil {
		t.Fatalf("weapon_loadouts rolled back too early: %v %v", loadoutsAfterVest, err)
	}
	if err := migrations.Apply(deps.DatabaseURL, true); err != nil {
		t.Fatal(err)
	}
	var builds *string
	if err := conn.QueryRow(ctx, "SELECT to_regclass('weapon_loadouts')::text").Scan(&builds); err != nil || builds != nil {
		t.Fatalf("weapon loadout rollback: %v %v", builds, err)
	}
	if err := migrations.Apply(deps.DatabaseURL, true); err != nil {
		t.Fatal(err)
	}
	var social *string
	if err := conn.QueryRow(ctx, "SELECT to_regclass('families')::text").Scan(&social); err != nil || social != nil {
		t.Fatalf("social rollback: %v %v", social, err)
	}
	if err := migrations.Apply(deps.DatabaseURL, true); err != nil {
		t.Fatal(err)
	}
	var groupColumns int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM information_schema.columns WHERE table_name='mission_teams' AND column_name IN ('player_count','contributions')").Scan(&groupColumns); err != nil || groupColumns != 0 {
		t.Fatalf("group rollback: %d %v", groupColumns, err)
	}
	if err := migrations.Apply(deps.DatabaseURL, true); err != nil {
		t.Fatal(err)
	}
	var team *string
	if err := conn.QueryRow(ctx, "SELECT to_regclass('mission_teams')::text").Scan(&team); err != nil || team != nil {
		t.Fatalf("partner rollback: %v %v", team, err)
	}
	if err := migrations.Apply(deps.DatabaseURL, true); err != nil {
		t.Fatal(err)
	}
	var mission *string
	if err := conn.QueryRow(ctx, "SELECT to_regclass('mission_runs')::text").Scan(&mission); err != nil || mission != nil {
		t.Fatalf("mission rollback: %v %v", mission, err)
	}
	if err := migrations.Apply(deps.DatabaseURL, true); err != nil {
		t.Fatal(err)
	}
	var home *string
	if err := conn.QueryRow(ctx, "SELECT to_regclass('houses')::text").Scan(&home); err != nil || home != nil {
		t.Fatalf("house rollback: %v %v", home, err)
	}
	if err := migrations.Apply(deps.DatabaseURL, true); err != nil {
		t.Fatal(err)
	}
	var table *string
	if err := conn.QueryRow(ctx, "SELECT to_regclass('inventory')::text").Scan(&table); err != nil || table != nil {
		t.Fatalf("wardrobe rollback: %v %v", table, err)
	}
	if err := conn.QueryRow(ctx, "SELECT to_regclass('players')::text").Scan(&table); err != nil || table == nil {
		t.Fatalf("wardrobe rollback removed accounts: %v %v", table, err)
	}
	if err := migrations.Apply(deps.DatabaseURL, true); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(ctx, "SELECT to_regclass('players')::text").Scan(&table); err != nil || table != nil {
		t.Fatalf("rollback: %v %v", table, err)
	}
	if err := migrations.Apply(deps.DatabaseURL, false); err != nil {
		t.Fatal(err)
	}
}
