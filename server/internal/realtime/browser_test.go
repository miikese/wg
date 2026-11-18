package realtime

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSocketCredentialBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, header, protocols, origin, path string
		valid, browser                        bool
	}{
		{"native", "Bearer jwt", "", "", "/api/v1/ws", true, false},
		{"browser", "", "mission.v1, bearer.jwt", "http://game.test", "/api/v1/ws", true, true},
		{"tls proxy", "", "mission.v1, bearer.jwt", "https://game.test", "/api/v1/ws", true, true},
		{"missing", "", "", "", "/api/v1/ws", false, false},
		{"query", "Bearer jwt", "", "", "/api/v1/ws?access_token=jwt", false, false},
		{"ambiguous", "Bearer jwt", "mission.v1, bearer.jwt", "http://game.test", "/api/v1/ws", false, false},
		{"no origin", "", "mission.v1, bearer.jwt", "", "/api/v1/ws", false, false},
		{"foreign origin", "", "mission.v1, bearer.jwt", "http://other.test", "/api/v1/ws", false, false},
		{"null origin", "", "mission.v1, bearer.jwt", "null", "/api/v1/ws", false, false},
		{"origin path", "", "mission.v1, bearer.jwt", "http://game.test/play", "/api/v1/ws", false, false},
		{"origin credentials", "", "mission.v1, bearer.jwt", "http://user@game.test", "/api/v1/ws", false, false},
		{"wrong order", "", "bearer.jwt, mission.v1", "http://game.test", "/api/v1/ws", false, false},
		{"extra protocol", "", "mission.v1, bearer.jwt, extra", "http://game.test", "/api/v1/ws", false, false},
		{"missing token", "", "mission.v1, bearer.", "http://game.test", "/api/v1/ws", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "http://game.test"+tc.path, nil)
			r.Header.Set("Authorization", tc.header)
			if tc.protocols != "" {
				r.Header.Set("Sec-WebSocket-Protocol", tc.protocols)
			}
			r.Header.Set("Origin", tc.origin)
			token, browser, valid := socketCredential(r)
			if valid != tc.valid || browser != tc.browser || valid && token != "jwt" {
				t.Fatalf("credential valid=%v browser=%v", valid, browser)
			}
		})
	}
}
