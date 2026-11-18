package httpapi

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

// RequestLimiter is a shared, fail-closed HTTP allowance store.
type RequestLimiter interface {
	Allow(context.Context, string) (bool, time.Duration, error)
}

// Security trusts forwarding only from configured direct peers. Caddy must
// overwrite X-Forwarded-For with one client IP, never append a supplied chain.
func Security(next http.Handler, trusted []netip.Prefix, limiter RequestLimiter) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if !strings.HasPrefix(r.URL.Path, "/debug/") {
			w.Header().Set("Content-Security-Policy", "default-src 'self'; connect-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
		}
		ip, port, err := net.SplitHostPort(r.RemoteAddr)
		peer, parseErr := netip.ParseAddr(ip)
		if err != nil || parseErr != nil {
			securityError(w, 400, "invalid_input", "Invalid connection address.")
			return
		}
		peer = peer.Unmap()
		isAPI := strings.HasPrefix(r.URL.Path, "/api/v1/")
		for _, prefix := range trusted {
			if isAPI && prefix.Contains(peer) {
				values := r.Header.Values("X-Forwarded-For")
				if len(values) != 1 {
					securityError(w, 400, "invalid_input", "Expected one proxy client address.")
					return
				}
				client, err := netip.ParseAddr(strings.TrimSpace(values[0]))
				if err != nil || client.Zone() != "" {
					securityError(w, 400, "invalid_input", "Invalid proxy client address.")
					return
				}
				peer = client.Unmap()
				r.RemoteAddr = net.JoinHostPort(peer.String(), port)
				break
			}
		}
		if limiter != nil && isAPI {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			allowed, ttl, err := limiter.Allow(ctx, "api:"+peer.String())
			cancel()
			if err != nil {
				securityError(w, 503, "service_unavailable", "Request limiter unavailable.")
				return
			}
			if !allowed {
				seconds := max(1, int64((ttl+time.Second-1)/time.Second))
				w.Header().Set("Retry-After", strconv.FormatInt(seconds, 10))
				securityError(w, 429, "rate_limited", "Too many API requests.")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func securityError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": code, "message": message}})
}
