package httpapi

import (
	"bufio"
	"context"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"time"
)

// Middleware recovers panics and logs all completed requests with bounded route names.
func Middleware(logger *slog.Logger, next http.Handler, muxes ...*http.ServeMux) http.Handler {
	return requestLogger(logger, recoverer(logger, next), muxes...)
}

func requestLogger(logger *slog.Logger, next http.Handler, muxes ...*http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		wrapped := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(wrapped, r)
		route := "unmatched"
		if len(muxes) > 0 {
			if _, pattern := muxes[0].Handler(r); pattern != "" {
				route = pattern
			}
		}
		logger.InfoContext(r.Context(), "http request",
			"method", r.Method,
			"route", route,
			"status", wrapped.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

func recoverer(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func(ctx context.Context) {
			if recovered := recover(); recovered != nil {
				logger.ErrorContext(ctx, "panic recovered", "panic", recovered, "stack", string(debug.Stack()))
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			}
		}(r.Context())
		next.ServeHTTP(w, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (w *statusWriter) WriteHeader(status int) {
	if w.wrote {
		return
	}
	w.ResponseWriter.WriteHeader(status)
	if status >= 200 || status == 101 {
		w.status, w.wrote = status, true
	}
}

func (w *statusWriter) Write(data []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(data)
}

func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, buffer, err := http.NewResponseController(w.ResponseWriter).Hijack() //nolint:bodyclose // Hijack transfers a connection; there is no HTTP response body to close.
	if err == nil {
		w.status, w.wrote = http.StatusSwitchingProtocols, true
	}
	return conn, buffer, err
}

// Unwrap preserves optional HTTP capabilities, including WebSocket hijacking.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
