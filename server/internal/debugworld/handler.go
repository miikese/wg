// Package debugworld serves a development-only, read-only world viewer.
package debugworld

import (
	"context"
	_ "embed"
	"encoding/json"
	"net/http"
	"time"

	"github.com/project-mission/project-mission/server/internal/world"
)

//go:embed web/index.html
var page string

// Handler exposes inspection only when the environment is explicitly development.
type Handler struct {
	environment string
	world       *world.World
}

// NewHandler creates a viewer without starting a subscription or background work.
func NewHandler(environment string, w *world.World) *Handler {
	return &Handler{environment: environment, world: w}
}

// Routes leaves both debug endpoints absent in production and all other environments.
func (h *Handler) Routes(mux *http.ServeMux) {
	if h.environment != "development" {
		return
	}
	mux.HandleFunc("GET /debug/world", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'")
		_, _ = w.Write([]byte(page))
	})
	mux.HandleFunc("GET /debug/world/state", h.state)
}

func (h *Handler) state(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	view, err := h.world.Inspect(ctx)
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": "world_unavailable", "message": "World inspection temporarily unavailable."}})
		return
	}
	_ = json.NewEncoder(w).Encode(view)
}
