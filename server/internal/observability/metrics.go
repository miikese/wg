package observability

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics owns one gateway's registry. Labels contain no client identities or paths.
type Metrics struct {
	registry     *prometheus.Registry
	httpRequests *prometheus.CounterVec
	httpDuration *prometheus.HistogramVec
	sessions     prometheus.Histogram
	sockets      prometheus.Gauge
	opened       prometheus.Counter
	messages     *prometheus.CounterVec
	rejections   *prometheus.CounterVec
	worldTicks   prometheus.Counter
	worldWork    prometheus.Histogram
	worldPlayers prometheus.Gauge
	dependencies *prometheus.GaugeVec
	probe        func(context.Context) map[string]string
}

// NewMetrics creates an isolated registry, including Go runtime/process collectors.
func NewMetrics() *Metrics {
	m := &Metrics{
		registry:     prometheus.NewRegistry(),
		httpRequests: prometheus.NewCounterVec(prometheus.CounterOpts{Name: "mission_http_requests_total", Help: "Completed HTTP requests by registered route and status."}, []string{"route", "status"}),
		httpDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "mission_http_request_duration_seconds", Help: "HTTP duration excluding upgraded sessions.", Buckets: prometheus.DefBuckets}, []string{"route"}),
		sessions:     prometheus.NewHistogram(prometheus.HistogramOpts{Name: "mission_websocket_session_duration_seconds", Help: "Duration of completed upgraded sessions.", Buckets: []float64{1, 5, 30, 60, 300, 900, 3600}}),
		sockets:      prometheus.NewGauge(prometheus.GaugeOpts{Name: "mission_websocket_connections", Help: "Currently upgraded sockets."}),
		opened:       prometheus.NewCounter(prometheus.CounterOpts{Name: "mission_websocket_connections_total", Help: "Accepted upgraded sockets."}),
		messages:     prometheus.NewCounterVec(prometheus.CounterOpts{Name: "mission_websocket_messages_total", Help: "Validated incoming intent by bounded category."}, []string{"category"}),
		rejections:   prometheus.NewCounterVec(prometheus.CounterOpts{Name: "mission_websocket_rejections_total", Help: "Rejected realtime intent/admission by bounded reason."}, []string{"reason"}),
		worldTicks:   prometheus.NewCounter(prometheus.CounterOpts{Name: "mission_world_ticks_total", Help: "Completed authoritative world ticks."}),
		worldWork:    prometheus.NewHistogram(prometheus.HistogramOpts{Name: "mission_world_tick_work_seconds", Help: "World tick work excluding scheduler wait.", Buckets: []float64{.001, .005, .01, .025, .05, .1, .25}}),
		worldPlayers: prometheus.NewGauge(prometheus.GaugeOpts{Name: "mission_world_players", Help: "World and home memberships at the last tick, excluding private missions."}),
		dependencies: prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: "mission_dependency_up", Help: "Dependency reachable at the latest scrape (1 or 0)."}, []string{"dependency"}),
	}
	m.registry.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}), m.httpRequests, m.httpDuration, m.sessions, m.sockets, m.opened, m.messages, m.rejections, m.worldTicks, m.worldWork, m.worldPlayers, m.dependencies)
	return m
}

// WithDependencies binds bounded readiness probes before HTTP serving starts.
func (m *Metrics) WithDependencies(probe func(context.Context) map[string]string) {
	m.probe = probe
}

// RegisterPool exposes local pool statistics without querying PostgreSQL.
func (m *Metrics) RegisterPool(pool *pgxpool.Pool) {
	m.registry.MustRegister(
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: "mission_postgres_connections", Help: "Open pool connections."}, func() float64 { return float64(pool.Stat().TotalConns()) }),
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: "mission_postgres_connections_acquired", Help: "Acquired pool connections."}, func() float64 { return float64(pool.Stat().AcquiredConns()) }),
	)
}

// Routes registers the operational endpoint. The public reverse proxy must deny it.
func (m *Metrics) Routes(mux *http.ServeMux) {
	handler := promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{MaxRequestsInFlight: 2, Timeout: 3 * time.Second})
	mux.Handle("GET /metrics", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if m.probe != nil {
			states := m.probe(r.Context())
			for _, dependency := range []string{"postgres", "redis"} {
				up := 0.0
				if states[dependency] == "ok" {
					up = 1
				}
				m.dependencies.WithLabelValues(dependency).Set(up)
			}
		}
		handler.ServeHTTP(w, r)
	}))
}

// WorldTick observes fixed-step work on the simulation owner goroutine.
func (m *Metrics) WorldTick(work time.Duration, players int) {
	m.worldTicks.Inc()
	m.worldWork.Observe(work.Seconds())
	m.worldPlayers.Set(float64(players))
}

// SocketOpened records an accepted upgrade.
func (m *Metrics) SocketOpened() { m.sockets.Inc(); m.opened.Inc() }

// SocketClosed releases only that upgrade's gauge.
func (m *Metrics) SocketClosed() { m.sockets.Dec() }

// Message observes a validated input with a bounded label set.
func (m *Metrics) Message(kind string) {
	category := "action"
	if kind == "input" || kind == "social" {
		category = kind
	}
	m.messages.WithLabelValues(category).Inc()
}

// Reject uses fixed reason classes, never arbitrary error text or player input.
func (m *Metrics) Reject(reason string) {
	switch reason {
	case "invalid_input", "invalid_sequence", "rate_limited", "connection_limit":
	default:
		reason = "action"
	}
	m.rejections.WithLabelValues(reason).Inc()
}

// HTTP measures every request, including rejection/recovery, preserving hijacking.
func (m *Metrics) HTTP(next http.Handler, mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		writer := &metricWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(writer, r)
		_, route := mux.Handler(r)
		if route == "" {
			route = "unmatched"
		}
		m.httpRequests.WithLabelValues(route, strconv.Itoa(writer.status)).Inc()
		if writer.status == http.StatusSwitchingProtocols {
			m.sessions.Observe(time.Since(start).Seconds())
		} else {
			m.httpDuration.WithLabelValues(route).Observe(time.Since(start).Seconds())
		}
	})
}

type metricWriter struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (w *metricWriter) WriteHeader(status int) {
	if w.wrote {
		return
	}
	w.ResponseWriter.WriteHeader(status)
	if status >= 200 || status == 101 {
		w.status, w.wrote = status, true
	}
}

func (w *metricWriter) Write(data []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(data)
}

func (w *metricWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, buffer, err := http.NewResponseController(w.ResponseWriter).Hijack() //nolint:bodyclose // Hijack transfers a connection; there is no HTTP response body to close.
	if err == nil {
		w.status, w.wrote = http.StatusSwitchingProtocols, true
	}
	return conn, buffer, err
}

func (w *metricWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
