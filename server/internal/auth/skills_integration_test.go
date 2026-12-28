package auth_test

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

	"github.com/project-mission/project-mission/server/internal/auth"
	"github.com/project-mission/project-mission/server/internal/config"
	"github.com/project-mission/project-mission/server/internal/health"
	"github.com/project-mission/project-mission/server/internal/httpapi"
	"github.com/project-mission/project-mission/server/internal/skills"
	"github.com/project-mission/project-mission/server/internal/store"
	"github.com/project-mission/project-mission/server/internal/testutil"
	"github.com/project-mission/project-mission/server/migrations"
)

func TestSkillsIntegration(t *testing.T) {
	deps := testutil.StartDependencies(t)
	if err := migrations.Apply(deps.DatabaseURL, false); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	resources, err := store.Open(ctx, config.Config{DatabaseURL: deps.DatabaseURL, RedisAddr: deps.RedisAddr})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := resources.Close(); err != nil {
			t.Error(err)
		}
	}()
	tokens, err := auth.NewTokens(strings.Repeat("k", 32), time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := skills.LoadTree("../../../content/skills.json")
	if err != nil {
		t.Fatal(err)
	}
	service, err := auth.NewService(ctx, resources.Postgres, auth.NewPasswords(2), tokens, tree)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := auth.NewHandler(service, auth.NewLimiter(resources.Redis, 1000, time.Minute), logger)
	router := httpapi.NewRouter(logger, health.NewHandler(resources.HealthChecks(), time.Second), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) }), handler)

	request := func(method, path string, body any, access string, want int) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, strings.NewReader(string(raw)))
		req.Header.Set("Content-Type", "application/json")
		if access != "" {
			req.Header.Set("Authorization", "Bearer "+access)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s status=%d want=%d body=%s", method, path, rec.Code, want, rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("account response may be cached")
		}
		return rec
	}
	login := func(email string) auth.TokenPair {
		t.Helper()
		rec := request("POST", "/api/v1/auth/login", map[string]string{"email": email, "password": "correct horse battery"}, "", 200)
		var pair auth.TokenPair
		if err := json.Unmarshal(rec.Body.Bytes(), &pair); err != nil {
			t.Fatal(err)
		}
		return pair
	}

	registered := request("POST", "/api/v1/auth/register", map[string]string{"email": "hero@example.com", "password": "correct horse battery"}, "", 201)
	var player auth.Player
	if err := json.Unmarshal(registered.Body.Bytes(), &player); err != nil {
		t.Fatal(err)
	}
	hero := login("hero@example.com")
	created := request("POST", "/api/v1/characters", map[string]string{"name": "Hero"}, hero.AccessToken, 201)
	var character auth.Character
	if err := json.Unmarshal(created.Body.Bytes(), &character); err != nil {
		t.Fatal(err)
	}

	// The full content catalog is served to any client.
	catalog := request("GET", "/api/v1/skills", nil, "", 200)
	var catalogTree skills.Tree
	if err := json.Unmarshal(catalog.Body.Bytes(), &catalogTree); err != nil || len(catalogTree.Skills) != 9 {
		t.Fatalf("skills catalog must expose 9 skills, err=%v", err)
	}

	// A fresh character has one unspent skill point and no ranks.
	initial := request("GET", "/api/v1/characters/"+character.ID+"/skills", nil, hero.AccessToken, 200)
	var view auth.SkillView
	if err := json.Unmarshal(initial.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if view.Level != 1 || view.XP != 0 || view.Points != 1 || view.Spent != 0 || len(view.Ranks) != 0 {
		t.Fatalf("fresh skill view wrong: %+v", view)
	}

	// Rank up Steady Hands (unlock level 1), spending the single point.
	ranked := request("POST", "/api/v1/characters/"+character.ID+"/skills/rankup", map[string]string{"skill": "steady_hands"}, hero.AccessToken, 200)
	if err := json.Unmarshal(ranked.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if view.Ranks["steady_hands"] != 1 || view.Points != 0 || view.Spent != 1 {
		t.Fatalf("post rank-up view wrong: %+v", view)
	}

	// No points left: the next rank-up must be rejected as invalid input.
	request("POST", "/api/v1/characters/"+character.ID+"/skills/rankup", map[string]string{"skill": "steady_hands"}, hero.AccessToken, 400)

	// Unknown skills are rejected server-side, never echoed back.
	request("POST", "/api/v1/characters/"+character.ID+"/skills/rankup", map[string]string{"skill": "does_not_exist"}, hero.AccessToken, 400)

	// A different player cannot spend the hero's points (404, no leak).
	request("POST", "/api/v1/auth/register", map[string]string{"email": "other@example.com", "password": "correct horse battery"}, "", 201)
	other := login("other@example.com")
	request("POST", "/api/v1/characters", map[string]string{"name": "Other"}, other.AccessToken, 201)
	request("POST", "/api/v1/characters/"+character.ID+"/skills/rankup", map[string]string{"skill": "steady_hands"}, other.AccessToken, 404)

	// The rank survived the round trip: reading through the service sees it.
	persisted, err := service.CharacterSkills(ctx, player.ID, character.ID)
	if err != nil {
		t.Fatal(err)
	}
	if persisted.Ranks["steady_hands"] != 1 || persisted.Spent != 1 {
		t.Fatalf("rank not persisted: %+v", persisted)
	}
}
