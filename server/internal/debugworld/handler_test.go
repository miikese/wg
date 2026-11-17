package debugworld

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/project-mission/project-mission/server/internal/world"
)

func TestViewerRoutesAreDevelopmentOnly(t *testing.T) {
	for _, environment := range []string{"production", "staging", "", "Development"} {
		mux := http.NewServeMux()
		NewHandler(environment, nil).Routes(mux)
		for _, path := range []string{"/debug/world", "/debug/world/state"} {
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
			if response.Code != http.StatusNotFound {
				t.Fatalf("%s exposed %s", environment, path)
			}
		}
	}
}

func TestViewerAndState(t *testing.T) {
	content, err := world.LoadContent("../../../content/world.json")
	if err != nil {
		t.Fatal(err)
	}
	clock, err := world.NewClock(time.Now(), 20*time.Second, content.Clock)
	if err != nil {
		t.Fatal(err)
	}
	w, err := world.Start(context.Background(), content, clock)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if _, err := w.Join(context.Background(), world.Character{ID: "bot-id", Name: "Bot_001"}, "hub"); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	NewHandler("development", w).Routes(mux)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/debug/world", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "<canvas") || strings.Contains(response.Body.String(), "https://") || strings.Contains(response.Body.String(), "http://") || response.Header().Get("Content-Security-Policy") == "" {
		t.Fatalf("viewer: %d %s", response.Code, response.Body.String())
	}
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/debug/world/state", nil))
	var view world.View
	if err := json.Unmarshal(response.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || view.PlayerCount != 1 || len(view.Zones) != 1 || view.Zones[0].Entities[0].Name != "Bot_001" || view.Time.DayLengthMS != 20000 || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("state: %d %+v", response.Code, view)
	}
	for _, path := range []string{"/debug/world", "/debug/world/state"} {
		response = httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(http.MethodPost, path, nil))
		if response.Code != http.StatusMethodNotAllowed {
			t.Fatalf("write endpoint exposed at %s", path)
		}
	}
	w.Close()
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/debug/world/state", nil))
	if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), "world_unavailable") {
		t.Fatalf("closed world: %d %s", response.Code, response.Body.String())
	}
}
