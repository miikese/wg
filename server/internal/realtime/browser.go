package realtime

import (
	"net/http"
	"net/url"
	"strings"
)

// socketCredential keeps native bearer headers and browser subprotocol credentials
// separate. Only the public mission.v1 protocol is ever echoed in the response.
func socketCredential(r *http.Request) (token string, browser, valid bool) {
	if r.URL.RawQuery != "" {
		return "", false, false
	}
	var protocols []string
	for _, value := range r.Header.Values("Sec-WebSocket-Protocol") {
		for _, offered := range strings.Split(value, ",") {
			protocol := strings.TrimSpace(offered)
			if protocol == "" {
				return "", false, false
			}
			protocols = append(protocols, protocol)
		}
	}
	if header := r.Header.Get("Authorization"); header != "" {
		fields := strings.Fields(header)
		if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") || len(protocols) != 0 {
			return "", false, false
		}
		return fields[1], false, true
	}
	if len(protocols) != 2 || protocols[0] != "mission.v1" || !strings.HasPrefix(protocols[1], "bearer.") {
		return "", false, false
	}
	origin, err := url.Parse(r.Header.Get("Origin"))
	if err != nil || (origin.Scheme != "http" && origin.Scheme != "https") || !strings.EqualFold(origin.Host, r.Host) || origin.User != nil || origin.Path != "" || origin.RawQuery != "" || origin.Fragment != "" {
		return "", false, false
	}
	token = strings.TrimPrefix(protocols[1], "bearer.")
	return token, true, token != ""
}
