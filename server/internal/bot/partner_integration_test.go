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

func TestNightDeliveryBotsAndNPCFallback(t *testing.T) {
	deps := testutil.StartDependencies(t)
	if err := migrations.Apply(deps.DatabaseURL, false); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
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
	tokens, err := auth.NewTokens(strings.Repeat("m", 32), 3*time.Minute, 4*time.Minute)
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

	for _, mode := range []string{"queue", "invite", "npc"} {
		t.Run(mode, func(t *testing.T) {
			report, err := bot.RunPartner(ctx, bot.Config{URL: server.URL, Zone: "hub", Duration: 60 * time.Second, Prefix: "night_" + mode, Password: "mission bot password", Compression: true}, "night_delivery", mode, logger)
			if err != nil {
				t.Fatalf("partner bot: %v; report: %+v", err, report)
			}
			if mode == "npc" && report.DurationSeconds < 30 {
				t.Fatal("fallback skipped wait", report)
			}
			wantHumans := 2
			if mode == "npc" {
				wantHumans = 1
			}
			if len(report.Humans) != wantHumans {
				t.Fatal("human count", report)
			}
			for _, human := range report.Humans {
				if !human.Reconnected || !human.SawDowned || !human.SawPing || !human.TeamworkBonus || human.Rewards.XP != 250 || human.Rewards.Coins != 70 || len(human.Rewards.ItemDrops) != 1 {
					t.Fatal("mechanic acceptance", report)
				}
				if human.SawNPC != (mode == "npc") {
					t.Fatal("NPC identity", human)
				}
				var p, run, state string
				var xp, coins int64
				var receipts, drops int
				if err := db.QueryRow(ctx, "SELECT player_id::text,xp,coins FROM characters WHERE id=$1", human.CharacterID).Scan(&p, &xp, &coins); err != nil {
					t.Fatal(err)
				}
				if err := db.QueryRow(ctx, "SELECT id::text,state FROM mission_runs WHERE team_id=$1 AND player_id=$2", report.TeamID, p).Scan(&run, &state); err != nil {
					t.Fatal(err)
				}
				if err := db.QueryRow(ctx, "SELECT count(*) FROM mission_reward_receipts WHERE run_id=$1 AND player_id=$2", run, p).Scan(&receipts); err != nil {
					t.Fatal(err)
				}
				if err := db.QueryRow(ctx, "SELECT count(*) FROM inventory WHERE player_id=$1 AND item_id='solar_halo'", p).Scan(&drops); err != nil {
					t.Fatal(err)
				}
				if xp != 250 || coins != 70 || receipts != 1 || drops != 1 || state != "success" {
					t.Fatalf("durable rewards %d/%d receipts %d drops %d state %s", xp, coins, receipts, drops, state)
				}
				if manager.Has(p) {
					t.Fatal("team membership leaked")
				}
			}
			var count int
			if err := db.QueryRow(ctx, "SELECT count(*) FROM mission_runs WHERE team_id=$1", report.TeamID).Scan(&count); err != nil || count != wantHumans {
				t.Fatal("NPC has durable run", count, err)
			}
			view, err := w.Inspect(ctx)
			if err != nil || view.PlayerCount != 0 {
				t.Fatal("public membership leaked", view, err)
			}
			t.Logf("partner acceptance: %+v", report)
		})
	}
}
