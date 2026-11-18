package httpapi

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/project-mission/project-mission/server/internal/auth"
	"github.com/redis/go-redis/v9"
)

func TestTrustedProxyAndSharedLimits(t *testing.T) {
	mini := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mini.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = client.Close() })
	limiter := auth.NewLimiter(client, 2, time.Minute)
	peer := ""
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { peer = r.RemoteAddr; w.WriteHeader(204) })
	trusted := []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}
	first, second := Security(next, trusted, limiter), Security(next, trusted, limiter)
	request := func(handler http.Handler, remote, forwarded string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest("GET", "/api/v1/characters", nil)
		r.RemoteAddr = remote
		if forwarded != "" {
			r.Header.Set("X-Forwarded-For", forwarded)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	for _, handler := range []http.Handler{first, second} {
		if w := request(handler, "127.0.0.1:1234", "203.0.113.1"); w.Code != 204 || peer != "203.0.113.1:1234" {
			t.Fatalf("trusted proxy identity: %d %s", w.Code, peer)
		}
	}
	if w := request(first, "127.0.0.1:1234", "203.0.113.1"); w.Code != 429 || w.Header().Get("Retry-After") != "60" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing shared rate limit or headers", w)
	}
	if w := request(second, "127.0.0.1:1234", "203.0.113.2"); w.Code != 204 {
		t.Fatal("different proxy clients shared a quota")
	}
	for _, forwarded := range []string{"", "203.0.113.1, 203.0.113.2", "bad", "[::1]", "fe80::1%lo"} {
		if w := request(first, "127.0.0.1:1234", forwarded); w.Code != 400 {
			t.Fatal("ambiguous trusted forwarding accepted", forwarded)
		}
	}
	if w := request(first, "192.0.2.1:1234", "203.0.113.1"); w.Code != 204 || peer != "192.0.2.1:1234" {
		t.Fatal("untrusted forwarding changed identity")
	}
	if w := request(first, "invalid", ""); w.Code != 400 {
		t.Fatal("invalid direct address accepted")
	}
	mini.Close()
	if w := request(first, "192.0.2.2:1234", ""); w.Code != 503 {
		t.Fatal("limiter failure did not fail closed")
	}
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/readyz", nil)
	r.RemoteAddr = "127.0.0.1:1234"
	first.ServeHTTP(w, r)
	if w.Code != 204 {
		t.Fatal("local readiness unexpectedly needs Redis or a proxy header")
	}
}
