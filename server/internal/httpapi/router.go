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
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", launcher.Index())
	mux.Handle("GET /assets/", launcher.Assets())
	mux.Handle("GET /api/status", statusHandler)
	mux.HandleFunc("GET /healthz", healthHandler.Live)
	mux.HandleFunc("GET /readyz", healthHandler.Ready)
	for _, account := range accounts {
		account.Routes(mux)
	}

	return recoverer(logger, requestLogger(logger, mux))
}
