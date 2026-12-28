package auth_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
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

func TestAccountsIntegration(t *testing.T) {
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
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		if recorder.Code != want {
			t.Fatalf("%s %s status=%d want=%d body=%s", method, path, recorder.Code, want, recorder.Body.String())
		}
		if want != 204 && !strings.Contains(recorder.Header().Get("Content-Type"), "application/json") {
			t.Fatal("missing JSON content type")
		}
		if recorder.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("account response may be cached")
		}
		return recorder
	}
	credentials := func(email, password string) map[string]string {
		return map[string]string{"email": email, "password": password}
	}
	refreshBody := func(raw string) map[string]string { return map[string]string{"refresh_token": raw} }
	login := func(email string) auth.TokenPair {
		t.Helper()
		recorder := request("POST", "/api/v1/auth/login", credentials(email, "correct horse battery"), "", 200)
		var pair auth.TokenPair
		if err := json.Unmarshal(recorder.Body.Bytes(), &pair); err != nil {
			t.Fatal(err)
		}
		return pair
	}

	request("POST", "/api/v1/auth/register", credentials("bad", "correct horse battery"), "", 400)
	request("POST", "/api/v1/auth/register", credentials("hero@example.com", "short"), "", 400)
	registered := request("POST", "/api/v1/auth/register", credentials("  Hero@EXAMPLE.COM  ", "correct horse battery"), "", 201)
	var player auth.Player
	if err := json.Unmarshal(registered.Body.Bytes(), &player); err != nil {
		t.Fatal(err)
	}
	if player.Email != "hero@example.com" || player.ID == "" || strings.Contains(registered.Body.String(), "password") {
		t.Fatal("invalid public player")
	}
	request("POST", "/api/v1/auth/register", credentials("HERO@example.com", "correct horse battery"), "", 409)
	request("POST", "/api/v1/auth/login", credentials("hero@example.com", "incorrect password"), "", 401)
	request("POST", "/api/v1/auth/login", credentials("missing@example.com", "correct horse battery"), "", 401)
	first := login("HERO@example.com")
	independent := login("hero@example.com")
	if first.AccessToken == "" || first.RefreshToken == "" || first.TokenType != "Bearer" {
		t.Fatal("invalid token pair")
	}

	request("GET", "/api/v1/characters", nil, "", 401)
	request("GET", "/api/v1/characters", nil, first.RefreshToken, 401)
	empty := request("GET", "/api/v1/characters", nil, first.AccessToken, 200)
	if strings.TrimSpace(empty.Body.String()) != `{"characters":[]}` {
		t.Fatal("empty list must be JSON array")
	}
	request("POST", "/api/v1/characters", map[string]any{"name": "Hero", "coins": 9999}, first.AccessToken, 400)
	request("POST", "/api/v1/characters", map[string]any{"name": "Hero", "player_id": player.ID}, first.AccessToken, 400)
	request("POST", "/api/v1/characters", map[string]string{"name": "ab"}, first.AccessToken, 400)
	created := request("POST", "/api/v1/characters", map[string]string{"name": "Hero"}, first.AccessToken, 201)
	var character auth.Character
	if err := json.Unmarshal(created.Body.Bytes(), &character); err != nil {
		t.Fatal(err)
	}
	if character.ID == "" || character.Name != "Hero" || character.Level != 1 || character.XP != 0 || character.Coins != 0 {
		t.Fatal("server-owned character defaults incorrect")
	}
	request("POST", "/api/v1/characters", map[string]string{"name": "Second"}, first.AccessToken, 409)
	request("POST", "/api/v1/auth/register", credentials("other@example.com", "correct horse battery"), "", 201)
	other := login("other@example.com")
	request("POST", "/api/v1/characters", map[string]string{"name": "hErO"}, other.AccessToken, 409)
	otherList := request("GET", "/api/v1/characters", nil, other.AccessToken, 200)
	if strings.Contains(otherList.Body.String(), character.ID) {
		t.Fatal("foreign character leaked")
	}
	request("POST", "/api/v1/characters", map[string]string{"name": "Other"}, other.AccessToken, 201)
	ownList := request("GET", "/api/v1/characters", nil, first.AccessToken, 200)
	if !strings.Contains(ownList.Body.String(), character.ID) || strings.Contains(ownList.Body.String(), "Other") {
		t.Fatal("character ownership incorrect")
	}

	var stored []byte
	digest := sha256.Sum256([]byte(first.RefreshToken))
	if err := resources.Postgres.QueryRow(ctx, "SELECT token_hash FROM refresh_tokens WHERE token_hash=$1", digest[:]).Scan(&stored); err != nil || string(stored) != string(digest[:]) {
		t.Fatalf("refresh digest: %v", err)
	}
	request("POST", "/api/v1/auth/refresh", refreshBody(first.AccessToken), "", 401)
	request("POST", "/api/v1/auth/refresh", refreshBody("garbage"), "", 401)
	rotatedResponse := request("POST", "/api/v1/auth/refresh", refreshBody(first.RefreshToken), "", 200)
	var rotated auth.TokenPair
	if err := json.Unmarshal(rotatedResponse.Body.Bytes(), &rotated); err != nil {
		t.Fatal(err)
	}
	if rotated.RefreshToken == first.RefreshToken {
		t.Fatal("refresh token did not rotate")
	}
	request("POST", "/api/v1/auth/refresh", refreshBody(first.RefreshToken), "", 401)
	request("POST", "/api/v1/auth/refresh", refreshBody(rotated.RefreshToken), "", 401)
	request("POST", "/api/v1/auth/refresh", refreshBody(independent.RefreshToken), "", 200)
	logoutSession := login("hero@example.com")
	request("POST", "/api/v1/auth/logout", refreshBody(logoutSession.RefreshToken), "", 204)
	request("POST", "/api/v1/auth/logout", refreshBody(logoutSession.RefreshToken), "", 204)
	request("POST", "/api/v1/auth/refresh", refreshBody(logoutSession.RefreshToken), "", 401)
	// Access tokens remain valid until expiry after a logout, as documented.
	request("GET", "/api/v1/characters", nil, logoutSession.AccessToken, 200)

	t.Run("concurrent refresh replay revokes winner", func(t *testing.T) {
		session, err := service.Login(ctx, "hero@example.com", "correct horse battery")
		if err != nil {
			t.Fatal(err)
		}
		type result struct {
			pair auth.TokenPair
			err  error
		}
		results := make(chan result, 2)
		start := make(chan struct{})
		var workers sync.WaitGroup
		for i := 0; i < 2; i++ {
			workers.Add(1)
			go func() {
				defer workers.Done()
				<-start
				pair, err := service.Refresh(ctx, session.RefreshToken)
				results <- result{pair, err}
			}()
		}
		close(start)
		workers.Wait()
		close(results)
		successes, failures := 0, 0
		var winner auth.TokenPair
		for result := range results {
			switch {
			case result.err == nil:
				successes++
				winner = result.pair
			case errors.Is(result.err, auth.ErrUnauthorized):
				failures++
			default:
				t.Fatal(result.err)
			}
		}
		if successes != 1 || failures != 1 {
			t.Fatalf("refresh successes=%d failures=%d", successes, failures)
		}
		if _, err := service.Refresh(ctx, winner.RefreshToken); !errors.Is(err, auth.ErrUnauthorized) {
			t.Fatalf("winner not revoked: %v", err)
		}
	})

	t.Run("logout using previous generation", func(t *testing.T) {
		session, err := service.Login(ctx, "hero@example.com", "correct horse battery")
		if err != nil {
			t.Fatal(err)
		}
		next, err := service.Refresh(ctx, session.RefreshToken)
		if err != nil {
			t.Fatal(err)
		}
		if err := service.Logout(ctx, session.RefreshToken); err != nil {
			t.Fatal(err)
		}
		if _, err := service.Refresh(ctx, next.RefreshToken); !errors.Is(err, auth.ErrUnauthorized) {
			t.Fatalf("child survived logout: %v", err)
		}
	})

	t.Run("concurrent refresh and logout", func(t *testing.T) {
		session, err := service.Login(ctx, "hero@example.com", "correct horse battery")
		if err != nil {
			t.Fatal(err)
		}
		type result struct {
			pair auth.TokenPair
			err  error
		}
		refreshed := make(chan result, 1)
		loggedOut := make(chan error, 1)
		start := make(chan struct{})
		go func() {
			<-start
			pair, err := service.Refresh(ctx, session.RefreshToken)
			refreshed <- result{pair, err}
		}()
		go func() { <-start; loggedOut <- service.Logout(ctx, session.RefreshToken) }()
		close(start)
		resultValue := <-refreshed
		if err := <-loggedOut; err != nil {
			t.Fatal(err)
		}
		if resultValue.err != nil && !errors.Is(resultValue.err, auth.ErrUnauthorized) {
			t.Fatal(resultValue.err)
		}
		if resultValue.err == nil {
			if _, err := service.Refresh(ctx, resultValue.pair.RefreshToken); !errors.Is(err, auth.ErrUnauthorized) {
				t.Fatalf("concurrent child survived logout: %v", err)
			}
		}
	})

	t.Run("database expiry", func(t *testing.T) {
		session, err := service.Login(ctx, "hero@example.com", "correct horse battery")
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256([]byte(session.RefreshToken))
		if _, err := resources.Postgres.Exec(ctx, "UPDATE refresh_tokens SET expires_at=now()-interval '1 second' WHERE token_hash=$1", digest[:]); err != nil {
			t.Fatal(err)
		}
		if _, err := service.Refresh(ctx, session.RefreshToken); !errors.Is(err, auth.ErrUnauthorized) {
			t.Fatalf("expired token accepted: %v", err)
		}
	})

	t.Run("shared rate limit and forwarding spoof", func(t *testing.T) {
		limited := http.NewServeMux()
		auth.NewHandler(service, auth.NewLimiter(resources.Redis, 2, time.Minute), logger).Routes(limited)
		secondGateway := http.NewServeMux()
		auth.NewHandler(service, auth.NewLimiter(resources.Redis, 2, time.Minute), logger).Routes(secondGateway)
		for i := 0; i < 3; i++ {
			req := httptest.NewRequest("POST", []string{"/api/v1/auth/register", "/api/v1/auth/login", "/api/v1/auth/refresh"}[i], strings.NewReader(`{}`))
			req.RemoteAddr = "192.0.2.42:12345"
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Forwarded-For", fmt.Sprintf("198.51.100.%d", i))
			recorder := httptest.NewRecorder()
			if i == 1 {
				secondGateway.ServeHTTP(recorder, req)
			} else {
				limited.ServeHTTP(recorder, req)
			}
			if i < 2 && recorder.Code == 429 {
				t.Fatal("rate limit applied too early")
			}
			if i == 2 && (recorder.Code != 429 || recorder.Header().Get("Retry-After") == "") {
				t.Fatalf("shared limit: %d", recorder.Code)
			}
		}
		ttl, err := resources.Redis.PTTL(ctx, "mission:auth:rate:192.0.2.42").Result()
		if err != nil || ttl <= 0 || ttl > time.Minute {
			t.Fatalf("limiter expiry: %v %v", ttl, err)
		}
		if err := resources.Redis.Expire(ctx, "mission:auth:rate:192.0.2.42", -time.Second).Err(); err != nil {
			t.Fatal(err)
		}
		allowed, _, err := auth.NewLimiter(resources.Redis, 2, time.Minute).Allow(ctx, "192.0.2.42")
		if err != nil || !allowed {
			t.Fatalf("allowance not restored: %v", err)
		}
	})

	t.Run("limiter fails closed", func(t *testing.T) {
		broken, err := store.Open(ctx, config.Config{DatabaseURL: deps.DatabaseURL, RedisAddr: "127.0.0.1:1"})
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := broken.Close(); err != nil {
				t.Error(err)
			}
		}()
		mux := http.NewServeMux()
		auth.NewHandler(service, auth.NewLimiter(broken.Redis, 2, time.Minute), logger).Routes(mux)
		req := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, req)
		if recorder.Code != 503 {
			t.Fatalf("failed limiter bypassed: %d", recorder.Code)
		}
	})
}
