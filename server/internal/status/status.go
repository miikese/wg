// Package status implements the public runtime status endpoint.
package status

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/project-mission/project-mission/server/internal/health"
)

// Handler reports gateway metadata and dependency health.
type Handler struct {
	health      *health.Handler
	version     string
	environment string
	startedAt   time.Time
	now         func() time.Time
}

// NewHandler creates a runtime status handler.
func NewHandler(healthHandler *health.Handler, version, environment string, startedAt time.Time) *Handler {
	return &Handler{
		health:      healthHandler,
		version:     version,
		environment: environment,
		startedAt:   startedAt,
		now:         time.Now,
	}
}

// ServeHTTP writes the current runtime status as JSON.
func (h *Handler) ServeHTTP(w http.ResponseWriter, request *http.Request) {
	dependencies := h.health.Dependencies(request.Context())
	state := "ready"
	for _, dependency := range dependencies {
		if dependency != "ok" {
			state = "degraded"
			break
		}
	}

	uptime := h.now().Sub(h.startedAt)
	if uptime < 0 {
		uptime = 0
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response{
		Status:        state,
		Version:       h.version,
		UptimeSeconds: int64(uptime / time.Second),
		Environment:   h.environment,
		Dependencies:  dependencies,
	})
}

type response struct {
	Status        string            `json:"status"`
	Version       string            `json:"version"`
	UptimeSeconds int64             `json:"uptime_seconds"`
	Environment   string            `json:"env"`
	Dependencies  map[string]string `json:"dependencies"`
}
