package missions

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/project-mission/project-mission/server/internal/testutil"
	"github.com/project-mission/project-mission/server/internal/wardrobe"
	"github.com/project-mission/project-mission/server/migrations"
)

func missionDB(t *testing.T) (context.Context, *Service, string, string) {
	t.Helper()
	deps := testutil.StartDependencies(t)
	if err := migrations.Apply(deps.DatabaseURL, false); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := pgxpool.New(ctx, deps.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := wardrobe.SeedItems(ctx, db, "../../../content/items.json"); err != nil {
		t.Fatal(err)
	}
	var player, character string
	if err := db.QueryRow(ctx, "INSERT INTO players(email,password_hash) VALUES ('runner@example.com','hash') RETURNING id::text").Scan(&player); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, "INSERT INTO characters(player_id,name) VALUES ($1,'Runner') RETURNING id::text", player).Scan(&character); err != nil {
		t.Fatal(err)
	}
	return ctx, NewService(db), player, character
}

func TestRewardsExactlyOnceAndRollback(t *testing.T) {
	ctx, s, p, c := missionDB(t)
	d := delivery(t)
	if err := s.ValidateDrops(ctx, []Definition{d}); err != nil {
		t.Fatal(err)
	}
	id, err := s.create(ctx, p, c, d)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.create(ctx, p, c, d); !errors.Is(err, ErrActive) {
		t.Fatal("duplicate active", err)
	}
	if _, err := s.settle(ctx, id); !errors.Is(err, ErrState) {
		t.Fatal("lobby rewarded", err)
	}
	for _, tr := range [][2]string{{"lobby", "briefing"}, {"briefing", "running"}} {
		if err := s.transition(ctx, id, tr[0], tr[1]); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := s.settle(ctx, id)
			if err == nil && r.XP != d.Rewards.XP {
				err = errors.New("wrong receipt")
			}
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	assertRewards(ctx, t, s, p, c, 100, 25, 1)
	// A later item fails validation after the first insert: the whole reward transaction rolls back.
	d.Rewards.ItemDrops = []string{"knit_beanie", "canvas_cap"}
	if err := s.ValidateDrops(ctx, []Definition{d}); err == nil {
		t.Fatal("shop drop accepted")
	}
	bad, err := s.create(ctx, p, c, d)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.transition(ctx, bad, "lobby", "running"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.settle(ctx, bad); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	assertRewards(ctx, t, s, p, c, 100, 25, 1)
	var count int
	if err := s.db.QueryRow(ctx, "SELECT count(*) FROM inventory WHERE player_id=$1 AND item_id='knit_beanie'", p).Scan(&count); err != nil || count != 0 {
		t.Fatal("partial inventory grant", count, err)
	}
	if err := s.recover(ctx); err != nil {
		t.Fatal(err)
	}
	var state, reason string
	if err := s.db.QueryRow(ctx, "SELECT state,failure FROM mission_runs WHERE id=$1", bad).Scan(&state, &reason); err != nil || state != "fail" || reason != "server_restart" {
		t.Fatal(state, reason, err)
	}
	if _, err := s.settle(ctx, id); err != nil {
		t.Fatal("durable success retry", err)
	}
	if _, err := s.settle(ctx, bad); !errors.Is(err, ErrState) {
		t.Fatal("failed mission rewarded", err)
	}
	assertRewards(ctx, t, s, p, c, 100, 25, 1)
	if _, err := s.create(ctx, c, c, delivery(t)); !errors.Is(err, ErrUnavailable) {
		t.Fatal("foreign owner", err)
	}
}

func assertRewards(ctx context.Context, t *testing.T, s *Service, p, c string, xp, coins int64, receipts int) {
	t.Helper()
	var actualXP, actualCoins int64
	var count int
	if err := s.db.QueryRow(ctx, "SELECT xp,coins FROM characters WHERE id=$1", c).Scan(&actualXP, &actualCoins); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow(ctx, "SELECT count(*) FROM mission_reward_receipts WHERE player_id=$1", p).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if actualXP != xp || actualCoins != coins || count != receipts {
		t.Fatalf("rewards %d/%d receipts %d", actualXP, actualCoins, count)
	}
}
