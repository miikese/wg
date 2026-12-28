package bot_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/project-mission/project-mission/server/internal/auth"
	"github.com/project-mission/project-mission/server/internal/bot"
	"github.com/project-mission/project-mission/server/internal/health"
	"github.com/project-mission/project-mission/server/internal/houses"
	"github.com/project-mission/project-mission/server/internal/httpapi"
	"github.com/project-mission/project-mission/server/internal/missions"
	"github.com/project-mission/project-mission/server/internal/realtime"
	"github.com/project-mission/project-mission/server/internal/skills"
	"github.com/project-mission/project-mission/server/internal/testutil"
	"github.com/project-mission/project-mission/server/internal/wardrobe"
	"github.com/project-mission/project-mission/server/internal/world"
	"github.com/project-mission/project-mission/server/migrations"
	"github.com/redis/go-redis/v9"
)

func TestSoloMissionBotRewardsExactlyOnce(t *testing.T) {
	deps := testutil.StartDependencies(t)
	if err := migrations.Apply(deps.DatabaseURL, false); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, deps.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	redisClient := redis.NewClient(&redis.Options{Addr: deps.RedisAddr})
	defer func() { _ = redisClient.Close() }()
	if err := wardrobe.SeedItems(ctx, db, "../../../content/items.json"); err != nil {
		t.Fatal(err)
	}
	tokens, err := auth.NewTokens(strings.Repeat("m", 32), time.Minute, 2*time.Minute)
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
	layouts, err := houses.Load("../../../content/houses")
	if err != nil {
		t.Fatal(err)
	}
	w, err := world.Start(ctx, content, clock, layouts)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	definitions, err := missions.Load("../../../content/missions")
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	manager, err := missions.NewManager(ctx, missions.NewService(db), clock, logger, definitions, 8)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	rt := realtime.NewMissionHandler(ctx, w, tokens, accounts, logger, wardrobe.NewService(db), houses.NewService(db, layouts), manager)
	defer func() {
		if err := rt.Shutdown(context.WithoutCancel(ctx)); err != nil {
			t.Error(err)
		}
	}()
	ah := auth.NewHandler(accounts, auth.NewLimiter(redisClient, 100, time.Minute), logger)
	server := httptest.NewServer(httpapi.NewRouter(logger, health.NewHandler(nil, time.Second), http.NotFoundHandler(), ah, rt))
	defer server.Close()
	report, err := bot.RunSolo(ctx, bot.Config{URL: server.URL, Zone: "hub", Duration: 30 * time.Second, Prefix: "delivery", Password: "mission bot password", Compression: true}, "first_delivery", logger)
	if err != nil {
		t.Fatalf("solo bot: %v; report: %+v", err, report)
	}
	if !report.Reconnected || report.TerminalRetries != 3 || report.Rewards.XP != 100 || report.Rewards.Coins != 25 || len(report.Rewards.ItemDrops) != 1 || report.Rewards.ItemDrops[0] != "solar_halo" {
		t.Fatal("acceptance report", report)
	}
	var xp, coins int64
	var player string
	if err := db.QueryRow(ctx, "SELECT player_id::text,xp,coins FROM characters WHERE id=$1", report.CharacterID).Scan(&player, &xp, &coins); err != nil {
		t.Fatal(err)
	}
	var receipts, drops int
	var state string
	if err := db.QueryRow(ctx, "SELECT count(*) FROM mission_reward_receipts WHERE run_id=$1 AND player_id=$2", report.RunID, player).Scan(&receipts); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, "SELECT count(*) FROM inventory WHERE player_id=$1 AND item_id='solar_halo'", player).Scan(&drops); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, "SELECT state FROM mission_runs WHERE id=$1", report.RunID).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if xp != 100 || coins != 25 || receipts != 1 || drops != 1 || state != "success" {
		t.Fatalf("durable rewards %d/%d receipts %d drops %d state %s", xp, coins, receipts, drops, state)
	}
	deadline := time.Now().Add(time.Second)
	for manager.Has(player) {
		if time.Now().After(deadline) {
			t.Fatal("mission instance did not clean up")
		}
		time.Sleep(10 * time.Millisecond)
	}
	view, err := w.Inspect(ctx)
	if err != nil || view.PlayerCount != 0 {
		t.Fatal("world membership leaked", view, err)
	}
	t.Logf("solo bot with reconnect and three terminal retries: %+v", report)
}
