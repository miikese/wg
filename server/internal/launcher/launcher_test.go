package launcher

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIndex(t *testing.T) {
	recorder := httptest.NewRecorder()
	Index().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	body := recorder.Body.String()
	if recorder.Code != http.StatusOK || !strings.Contains(body, "Project Mission") {
		t.Fatalf("unexpected launcher response: %d %s", recorder.Code, body)
	}
	if strings.Contains(body, "https://") || strings.Contains(body, "http://") {
		t.Fatal("launcher must not use external assets")
	}
}

func TestAssets(t *testing.T) {
	for _, path := range []string{"/assets/styles.css", "/assets/app.js"} {
		recorder := httptest.NewRecorder()
		Assets().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d", path, recorder.Code)
		}
	}
}
