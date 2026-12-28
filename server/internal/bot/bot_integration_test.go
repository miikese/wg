package bot_test

import (
	"context"
	"errors"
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
	"github.com/project-mission/project-mission/server/internal/realtime"
	"github.com/project-mission/project-mission/server/internal/skills"
	"github.com/project-mission/project-mission/server/internal/testutil"
	"github.com/project-mission/project-mission/server/internal/wardrobe"
	"github.com/project-mission/project-mission/server/internal/world"
	"github.com/project-mission/project-mission/server/migrations"
	"github.com/redis/go-redis/v9"
)

func TestHundredBotsStableAndConsistentClock(t *testing.T) {
	deps := testutil.StartDependencies(t)
	if err := migrations.Apply(deps.DatabaseURL, false); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	db, err := pgxpool.New(ctx, deps.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	redisClient := redis.NewClient(&redis.Options{Addr: deps.RedisAddr})
	defer func() { _ = redisClient.Close() }()
	tokens, err := auth.NewTokens(strings.Repeat("b", 32), 5*time.Minute, 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := skills.LoadTree("../../../content/skills.json")
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := auth.NewService(ctx, db, auth.NewPasswords(2), tokens, tree)
	if err != nil {
		t.Fatal(err)
	}
	content, err := world.LoadContent("../../../content/world.json")
	if err != nil {
		t.Fatal(err)
	}
	clock, err := world.NewClock(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), 24*time.Minute, content.Clock)
	if err != nil {
		t.Fatal(err)
	}
	layouts, err := houses.Load("../../../content/houses")
	if err != nil {
		t.Fatal(err)
	}
	if err := wardrobe.SeedItems(ctx, db, "../../../content/items.json"); err != nil {
		t.Fatal(err)
	}
	w, err := world.Start(ctx, content, clock, layouts)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	rt := realtime.NewHouseHandler(ctx, w, tokens, accounts, logger, wardrobe.NewService(db), houses.NewService(db, layouts))
	defer func() {
		if err := rt.Shutdown(context.WithoutCancel(ctx)); err != nil {
			t.Error(err)
		}
	}()
	ah := auth.NewHandler(accounts, auth.NewLimiter(redisClient, 10000, time.Minute), logger)
	server := httptest.NewServer(httpapi.NewRouter(logger, health.NewHandler(nil, time.Second), http.NotFoundHandler(), ah, rt))
	defer server.Close()
	report, err := bot.Run(ctx, bot.Config{URL: server.URL, Zone: "hub", Count: 100, Duration: 12 * time.Second, Prefix: "loadtest", Password: "load test password"}, logger)
	if err != nil {
		t.Fatalf("load: %v; report: %+v", err, report)
	}
	if report.Bots != 100 || report.DisconnectedBots != 0 || report.AcknowledgedBots != 100 || report.MaxClockSkewMS > 2 || report.ClockSamples < 200 {
		t.Fatalf("unstable load: %+v", report)
	}
	var homeCount int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM houses").Scan(&homeCount); err != nil || homeCount != 100 {
		t.Fatalf("persistent bot homes: %d %v", homeCount, err)
	}
	t.Logf("100-bot load with persistent homes: %+v", report)
	// Run closes every socket. The owned character can rejoin after disconnect cleanup.
	pair, err := accounts.Login(ctx, "loadtest_000@bots.example.com", "load test password")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := tokens.Parse(pair.AccessToken, "access")
	if err != nil {
		t.Fatal(err)
	}
	characters, err := accounts.Characters(ctx, claims.Subject)
	if err != nil || len(characters) != 1 {
		t.Fatalf("characters: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		sub, joinErr := w.Join(ctx, world.Character{ID: characters[0].ID, Name: characters[0].Name, HomeID: claims.Subject, HomeLayout: layouts.Starter}, "hub")
		if joinErr == nil {
			if err := w.Leave(ctx, sub); err != nil {
				t.Fatal(err)
			}
			break
		}
		if !errors.Is(joinErr, world.ErrJoined) || time.Now().After(deadline) {
			t.Fatalf("disconnect cleanup: %v", joinErr)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
