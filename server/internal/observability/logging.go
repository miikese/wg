// Package observability configures process-wide telemetry components.
package observability

import (
	"io"
	"log/slog"
)

// NewLogger builds a JSON logger suitable for both containers and local development.
func NewLogger(output io.Writer, level slog.Level, environment string) *slog.Logger {
	handler := slog.NewJSONHandler(output, &slog.HandlerOptions{Level: level})
	return slog.New(handler).With("service", "gateway", "environment", environment)
}
