package launcher

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/project-mission/project-mission/server/internal/auth"
	"github.com/project-mission/project-mission/server/internal/missions"
	"github.com/project-mission/project-mission/server/internal/world"
)

func TestPlayAssets(t *testing.T) {
	page := httptest.NewRecorder()
	Play().ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/play", nil))
	if page.Code != http.StatusOK || page.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(page.Code, page.Header())
	}
	for _, fragment := range []string{"id=\"world\"", "id=\"minimap\"", "id=\"account-form\"", "id=\"mission-hud\"", "id=\"chat-form\"", "/play/assets/app.js", "/play/assets/play.css"} {
		if !strings.Contains(page.Body.String(), fragment) {
			t.Fatalf("missing client control/asset %s", fragment)
		}
	}
	for _, asset := range []string{"app.js", "model.js", "render.js", "input-cadence.js", "collision.js", "city.js", "press-action.js", "quality-budget.js", "shooter.js", "combat-feedback.js", "surface.js", "weapon-view.js", "play.css"} {
		res := httptest.NewRecorder()
		PlayAssets().ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/play/assets/"+asset, nil))
		if res.Code != http.StatusOK || res.Body.Len() == 0 {
			t.Fatalf("asset %s: %d", asset, res.Code)
		}
		if res.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("asset %s does not revalidate after updates", asset)
		}
		if strings.Contains(res.Body.String(), "https://") || strings.Contains(res.Body.String(), "http://") {
			t.Fatalf("asset %s references external resources", asset)
		}
		if strings.HasSuffix(asset, ".js") && !strings.Contains(res.Header().Get("Content-Type"), "javascript") {
			t.Fatalf("module %s has incompatible MIME type %s", asset, res.Header().Get("Content-Type"))
		}
	}
	for _, name := range []string{"outrider", "warden"} {
		operator := httptest.NewRecorder()
		PlayAssets().ServeHTTP(operator, httptest.NewRequest(http.MethodGet, "/play/assets/assets/characters/operators/"+name+".glb", nil))
		if operator.Code != http.StatusOK || operator.Body.Len() < 12 || string(operator.Body.Bytes()[:4]) != "glTF" {
			t.Fatalf("operator %s GLB is not embedded", name)
		}
	}
	missing := httptest.NewRecorder()
	for _, asset := range []string{"vendor/three.module.js", "vendor/LICENSE-three.txt"} {
		res := httptest.NewRecorder()
		PlayAssets().ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/play/assets/"+asset, nil))
		if res.Code != http.StatusOK || res.Body.Len() == 0 {
			t.Fatalf("vendored asset %s: %d", asset, res.Code)
		}
		if strings.HasSuffix(asset, ".js") && !strings.Contains(res.Header().Get("Content-Type"), "javascript") {
			t.Fatalf("vendored module has incompatible MIME type %s", res.Header().Get("Content-Type"))
		}
	}
	PlayAssets().ServeHTTP(missing, httptest.NewRequest(http.MethodGet, "/play/assets/missing.js", nil))
	if missing.Code != http.StatusNotFound {
		t.Fatal("missing assets must return 404")
	}
	index := httptest.NewRecorder()
	Index().ServeHTTP(index, httptest.NewRequest(http.MethodGet, "/", nil))
	if !strings.Contains(index.Body.String(), "href=\"/play\"") {
		t.Fatal("launcher does not link the client")
	}
}

func TestPlayContentAuthenticationAndConfiguredMetadata(t *testing.T) {
	tokens, err := auth.NewTokens(strings.Repeat("p", 32), time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	sign := func(use string) string {
		t.Helper()
		now := time.Now()
		claims := auth.Claims{Use: use, Family: "00000000-0000-0000-0000-000000000002", RegisteredClaims: jwt.RegisteredClaims{
			Issuer: "project-mission", Subject: "00000000-0000-0000-0000-000000000001", Audience: jwt.ClaimStrings{"project-mission-client"},
			ID: "00000000-0000-0000-0000-000000000003", IssuedAt: jwt.NewNumericDate(now), NotBefore: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
		}}
		raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(strings.Repeat("p", 32)))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	pair := auth.TokenPair{AccessToken: sign("access"), RefreshToken: sign("refresh")}
	zones, err := world.LoadContent("../../../content/world.json")
	if err != nil {
		t.Fatal(err)
	}
	zones.Zones[0].Speed = 9 // Browser must receive configuration, not a hardcoded speed.
	definitions, err := missions.Load("../../../content/missions")
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewContentHandler("../../../content/client_hub.json", zones, definitions, nil, tokens)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, token, path string
		status            int
	}{{"missing", "", "/api/v1/play/content", 401}, {"refresh", pair.RefreshToken, "/api/v1/play/content", 401}, {"query", pair.AccessToken, "/api/v1/play/content?token=x", 401}, {"access", pair.AccessToken, "/api/v1/play/content", 200}} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			res := httptest.NewRecorder()
			h.serve(res, req)
			if res.Code != tc.status || res.Header().Get("Cache-Control") != "no-store" {
				t.Fatal(res.Code, res.Body.String())
			}
			if tc.status == 200 {
				var data struct {
					World    world.Content         `json:"world"`
					Missions []missions.Definition `json:"missions"`
				}
				if err := json.Unmarshal(res.Body.Bytes(), &data); err != nil || data.World.Zones[0].Speed != 9 || len(data.Missions) != len(definitions) {
					t.Fatal(data, err)
				}
			}
		})
	}
}
