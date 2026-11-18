package httpapi

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestLogRedactionStatusAndRecovery(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /panic", func(http.ResponseWriter, *http.Request) { panic("test failure") })
	mux.HandleFunc("GET /ok", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
		w.WriteHeader(503)
	})
	for _, path := range []string{"/ok?access_token=private-query", "/panic", "/private-path"} {
		w := httptest.NewRecorder()
		Middleware(logger, mux, mux).ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if path == "/panic" && w.Code != 500 {
			t.Fatal("panic recovery status", w.Code)
		}
	}
	raw := output.String()
	if strings.Contains(raw, "private-query") || strings.Contains(raw, "private-path") || strings.Contains(raw, `"status":503`) {
		t.Fatal("request log leaked arbitrary path/query or wrong status", raw)
	}
	if !strings.Contains(raw, `"route":"GET /panic","status":500`) || !strings.Contains(raw, `"route":"GET /ok","status":200`) {
		t.Fatal("missing accurate request status logs", raw)
	}
}
