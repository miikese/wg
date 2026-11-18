package houses

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/project-mission/project-mission/server/internal/testutil"
	"github.com/project-mission/project-mission/server/migrations"
)

func TestHomePersistenceIntegration(t *testing.T) {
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
	content, err := Load("../../../content/houses")
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, content)
	var player, other string
	for i, id := range []*string{&player, &other} {
		if err := db.QueryRow(ctx, `INSERT INTO players(email,password_hash) VALUES ($1,'hash') RETURNING id::text`, []string{"home@example.com", "other@example.com"}[i]).Scan(id); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h, err := s.Ensure(ctx, player)
			if err != nil || h.ID != player || h.LayoutID != content.Starter {
				t.Errorf("home: %+v %v", h, err)
			}
		}()
	}
	wg.Wait()
	h, err := NewService(db, content).Ensure(ctx, other)
	if err != nil || h.ID == player {
		t.Fatalf("foreign home: %+v %v", h, err)
	}
	var n int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM houses WHERE player_id=$1`, player).Scan(&n); err != nil || n != 1 {
		t.Fatal("duplicate homes", n, err)
	}
	if _, err := s.Ensure(ctx, "00000000-0000-0000-0000-000000000000"); err == nil {
		t.Fatal("nonexistent owner accepted")
	}
	if _, err := db.Exec(ctx, `DELETE FROM players WHERE id=$1`, player); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `SELECT count(*) FROM houses WHERE player_id=$1`, player).Scan(&n); err != nil || n != 0 {
		t.Fatal("orphaned home", n, err)
	}
}
