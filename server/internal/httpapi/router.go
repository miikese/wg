// Package httpapi wires the public HTTP transport.
package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/project-mission/project-mission/server/internal/health"
	"github.com/project-mission/project-mission/server/internal/launcher"
)

// NewRouter creates the gateway HTTP handler.
func NewRouter(logger *slog.Logger, healthHandler *health.Handler, statusHandler http.Handler, accounts ...interface{ Routes(*http.ServeMux) }) http.Handler {
	mux := NewMux(healthHandler, statusHandler, accounts...)
	return Middleware(logger, mux, mux)
}

// NewMux registers routes for callers that compose admission and telemetry wrappers.
func NewMux(healthHandler *health.Handler, statusHandler http.Handler, accounts ...interface{ Routes(*http.ServeMux) }) *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", launcher.Index())
	mux.Handle("GET /assets/", launcher.Assets())
	mux.Handle("GET /play", launcher.Play())
	mux.Handle("GET /play/assets/", launcher.PlayAssets())
	mux.Handle("GET /api/status", statusHandler)
	mux.HandleFunc("GET /healthz", healthHandler.Live)
	mux.HandleFunc("GET /readyz", healthHandler.Ready)
	for _, account := range accounts {
		account.Routes(mux)
	}

	return mux
}
