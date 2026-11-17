// Package health implements Kubernetes- and Docker-compatible health endpoints.
package health

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"time"
)

// Check is one dependency considered by readiness.
type Check struct {
	Name string
	Ping func(context.Context) error
}

// Handler owns liveness and readiness HTTP handlers.
type Handler struct {
	checks  []Check
	timeout time.Duration
}

// NewHandler creates a health handler from immutable dependency checks.
func NewHandler(checks []Check, timeout time.Duration) *Handler {
	copyOfChecks := append([]Check(nil), checks...)
	sort.Slice(copyOfChecks, func(i, j int) bool { return copyOfChecks[i].Name < copyOfChecks[j].Name })
	return &Handler{checks: copyOfChecks, timeout: timeout}
}

// Live reports whether the process can serve requests.
func (h *Handler) Live(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, response{Status: "ok"})
}

// Ready reports whether every required external dependency is reachable.
func (h *Handler) Ready(w http.ResponseWriter, request *http.Request) {
	checks := h.Dependencies(request.Context())
	status := http.StatusOK
	for _, state := range checks {
		if state != "ok" {
			status = http.StatusServiceUnavailable
			break
		}
	}

	state := "ready"
	if status != http.StatusOK {
		state = "not_ready"
	}
	writeJSON(w, status, response{Status: state, Checks: checks})
}

// Dependencies returns the current state of every required dependency.
func (h *Handler) Dependencies(parent context.Context) map[string]string {
	ctx, cancel := context.WithTimeout(parent, h.timeout)
	defer cancel()

	checks := make(map[string]string, len(h.checks))
	for _, check := range h.checks {
		if err := check.Ping(ctx); err != nil {
			checks[check.Name] = "unavailable"
			continue
		}
		checks[check.Name] = "ok"
	}
	return checks
}

type response struct {
	Status string            `json:"status"`
	Checks map[string]string `json:"checks,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, payload response) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
