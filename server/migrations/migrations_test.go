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
	var table *string
	if err := conn.QueryRow(ctx, "SELECT to_regclass('players')::text").Scan(&table); err != nil || table != nil {
		t.Fatalf("rollback: %v %v", table, err)
	}
	if err := migrations.Apply(deps.DatabaseURL, false); err != nil {
		t.Fatal(err)
	}
}
