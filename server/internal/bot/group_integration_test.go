package bot_test

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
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

func TestOperationBlackoutBots(t *testing.T) {
	deps := testutil.StartDependencies(t)
	if err := migrations.Apply(deps.DatabaseURL, false); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 240*time.Second)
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
	tokens, err := auth.NewTokens(strings.Repeat("m", 32), 5*time.Minute, 6*time.Minute)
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
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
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

	for _, count := range []int{20, 8, 9} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			report, err := bot.RunGroup(ctx, bot.Config{URL: server.URL, Zone: "hub", Count: count, Duration: 120 * time.Second, Prefix: fmt.Sprintf("blackout_%d", count), Password: "mission bot password", Compression: true, SkipGroupPerformanceCheck: raceInstrumentation}, "operation_blackout", logger)
			if err != nil {
				t.Fatalf("operation bot: %v; report: %+v", err, report)
			}
			if len(report.Humans) != count || report.DisconnectedBots != 0 {
				t.Fatal("roster/connection acceptance", report)
			}
			if !raceInstrumentation && (report.SimulationHz < 19 || report.MaxWorkMS >= 50) {
				t.Fatal("performance acceptance", report)
			}
			for n, human := range report.Humans {
				if human.Squad != n/4+1 || human.Role != []string{"hacker", "medic", "scout", "breacher"}[n%4] || human.Contribution <= 0 || human.LastSeq == 0 || human.Inputs == 0 {
					t.Fatal("role/contribution authority", human)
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
				points := min(human.Contribution, int64(200))
				if xp != 500+points || coins != 150+points || receipts != 1 || drops != 1 || state != "success" || human.Rewards.XP != xp || human.Rewards.Coins != coins {
					t.Fatalf("durable rewards %d/%d receipts %d drops %d state %s", xp, coins, receipts, drops, state)
				}
				if manager.Has(p) {
					t.Fatal("group membership leaked")
				}
			}
			var frozen map[string]int64
			if err := db.QueryRow(ctx, "SELECT contributions FROM mission_teams WHERE id=$1", report.TeamID).Scan(&frozen); err != nil || len(frozen) != count {
				t.Fatal("missing frozen scores", frozen, err)
			}
			view, err := w.Inspect(ctx)
			if err != nil || view.PlayerCount != 0 {
				t.Fatal("public membership leaked", view, err)
			}
			t.Logf("blackout acceptance: %+v", report)
		})
	}
}
