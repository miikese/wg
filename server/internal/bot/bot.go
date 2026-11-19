// Package bot provisions real accounts and exercises the public realtime gateway.
package bot

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	mathrand "math/rand"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/project-mission/project-mission/server/internal/auth"
	"github.com/project-mission/project-mission/server/internal/protocol"
	"github.com/project-mission/project-mission/server/internal/world"
	"golang.org/x/sync/errgroup"
)

// Config controls the bot workload. Duration begins after every bot has joined.
type Config struct {
	// SkipGroupPerformanceCheck is for instrumented correctness runs; CLI load
	// tests always enforce the production cadence and tick-work targets.
	SkipGroupPerformanceCheck bool
	Compression               bool
	URL                       string
	Zone                      string
	Count                     int
	Duration                  time.Duration
	Prefix                    string
	Password                  string
}

// Report records cadence, acknowledgments, and cross-client clock consistency.
type Report struct {
	Compression       bool           `json:"compression"`
	DisconnectedBots  int            `json:"disconnected_bots"`
	MinCadencePercent float64        `json:"min_cadence_percent"`
	Warnings          []string       `json:"warnings,omitempty"`
	SnapshotHz        int            `json:"snapshot_hz"`
	Bots              int            `json:"bots"`
	DurationSeconds   float64        `json:"duration_seconds"`
	Deltas            int64          `json:"deltas"`
	MinDeltasPerBot   int            `json:"min_deltas_per_bot"`
	MaxDeltasPerBot   int            `json:"max_deltas_per_bot"`
	ClockSamples      int            `json:"clock_samples"`
	MaxClockSkewMS    float64        `json:"max_clock_skew_ms"`
	Events            map[string]int `json:"events"`
	AcknowledgedBots  int            `json:"acknowledged_bots"`
}

type client struct {
	motion       motionFeedback
	token        string
	conn         *websocket.Conn
	self         string
	tick         uint64
	deltas       int
	acknowledged bool
	snapshotHz   int
	disconnected bool
}
type observations struct {
	mu        sync.Mutex
	report    Report
	anchor    float64
	hasAnchor bool
}

func (o *observations) clock(m protocol.ServerMessage) error {
	if m.Time == nil {
		return fmt.Errorf("missing world time")
	}
	t := m.Time
	if t.DayLengthMS < 20000 || t.Fraction < 0 || t.Fraction >= 1 || math.Abs(t.Hour-t.Fraction*24) > 1e-6 || !(t.Phase == "dawn" || t.Phase == "day" || t.Phase == "dusk" || t.Phase == "night") {
		return fmt.Errorf("invalid world time")
	}
	anchor := (float64(t.Day)+t.Fraction)*float64(t.DayLengthMS) - float64(t.ServerUnixMS)
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.hasAnchor {
		o.anchor = anchor
		o.hasAnchor = true
	}
	skew := math.Abs(anchor - o.anchor)
	o.report.MaxClockSkewMS = max(o.report.MaxClockSkewMS, skew)
	if skew > 2 {
		return fmt.Errorf("world clock disagreement: %.3f ms", skew)
	}
	o.report.ClockSamples++
	if m.Type == "time_event" {
		o.report.Events[m.Event]++
	}
	return nil
}

func request(ctx context.Context, httpClient *http.Client, method, endpoint, token string, body, response any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("%s returned HTTP %d (raise AUTH_RATE_LIMIT for local bot loads)", req.URL.Path, res.StatusCode)
	}
	if response == nil {
		_, err = io.Copy(io.Discard, res.Body)
		return err
	}
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(response)
}

func provision(ctx context.Context, cfg Config, httpClient *http.Client, index int, o *observations) (*client, error) {
	name := fmt.Sprintf("%s_%03d", cfg.Prefix, index)
	credentials := map[string]string{"email": name + "@bots.example.com", "password": cfg.Password}
	endpoint := strings.TrimRight(cfg.URL, "/") + "/api/v1"
	if err := request(ctx, httpClient, http.MethodPost, endpoint+"/auth/register", "", credentials, nil); err != nil {
		return nil, err
	}
	var pair auth.TokenPair
	if err := request(ctx, httpClient, http.MethodPost, endpoint+"/auth/login", "", credentials, &pair); err != nil {
		return nil, err
	}
	var character auth.Character
	if err := request(ctx, httpClient, http.MethodPost, endpoint+"/characters", pair.AccessToken, map[string]string{"name": name}, &character); err != nil {
		return nil, err
	}
	wsURL, err := url.Parse(endpoint + "/ws")
	if err != nil {
		return nil, err
	}
	if wsURL.Scheme == "https" {
		wsURL.Scheme = "wss"
	} else {
		wsURL.Scheme = "ws"
	}
	compressionMode := websocket.CompressionDisabled
	if cfg.Compression {
		compressionMode = websocket.CompressionContextTakeover
	}
	conn, res, err := websocket.Dial(ctx, wsURL.String(), &websocket.DialOptions{CompressionMode: compressionMode, HTTPHeader: http.Header{"Authorization": []string{"Bearer " + pair.AccessToken}}})
	if res != nil && res.Body != nil {
		_ = res.Body.Close()
	}
	if err != nil {
		return nil, err
	}
	conn.SetReadLimit(1 << 20)
	c := &client{conn: conn, self: character.ID, token: pair.AccessToken}
	successful := false
	defer func() {
		if !successful {
			_ = conn.CloseNow()
		}
	}()
	if err := write(ctx, conn, protocol.ClientMessage{Version: protocol.Version, Type: "join_zone", ZoneID: cfg.Zone}); err != nil {
		return nil, err
	}
	// Provisioning can take time; drain each early connection immediately so its queue stays healthy.
	m, err := read(ctx, conn)
	if err != nil {
		return nil, err
	}
	if m.Type != "snapshot" || m.SelfID != character.ID {
		return nil, fmt.Errorf("join rejected: %+v", m)
	}
	c.tick = m.Tick
	c.motion.sample(m.SelfPosition)
	c.snapshotHz = m.SnapshotHz
	if c.snapshotHz < 1 || c.snapshotHz > 20 {
		return nil, fmt.Errorf("invalid snapshot cadence")
	}
	m, err = read(ctx, conn)
	if err != nil {
		return nil, err
	}
	if m.Type != "world_time" {
		return nil, fmt.Errorf("missing join clock")
	}
	if err := o.clock(m); err != nil {
		return nil, err
	}
	successful = true
	return c, nil
}

func read(ctx context.Context, conn *websocket.Conn) (protocol.ServerMessage, error) {
	readCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	kind, raw, err := conn.Read(readCtx)
	if err != nil {
		return protocol.ServerMessage{}, err
	}
	var metadata struct {
		Mission      json.RawMessage     `json:"mission"`
		Version      int                 `json:"version"`
		Type         string              `json:"type"`
		SnapshotHz   int                 `json:"snapshot_hz"`
		SelfID       string              `json:"self_id"`
		SelfPosition *protocol.Vector    `json:"self_position"`
		Tick         uint64              `json:"tick"`
		LastSeq      uint64              `json:"last_seq"`
		Time         *protocol.WorldTime `json:"time"`
		Event        string              `json:"event"`
		Error        *protocol.Error     `json:"error"`
	}
	if kind != websocket.MessageText {
		return protocol.ServerMessage{}, fmt.Errorf("non-text response")
	}
	if err := json.Unmarshal(raw, &metadata); err != nil {
		return protocol.ServerMessage{}, err
	}
	m := protocol.ServerMessage{Mission: metadata.Mission, Version: metadata.Version, Type: metadata.Type, SelfID: metadata.SelfID, SelfPosition: metadata.SelfPosition, SnapshotHz: metadata.SnapshotHz, Tick: metadata.Tick, LastSeq: metadata.LastSeq, Time: metadata.Time, Event: metadata.Event, Error: metadata.Error}
	if m.Version != protocol.Version {
		return m, fmt.Errorf("unsupported server version")
	}

	return m, nil
}
func write(ctx context.Context, conn *websocket.Conn, m protocol.ClientMessage) error {
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	// A loaded gateway can delay the reader's WebSocket control-frame write lock.
	writeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return conn.Write(writeCtx, websocket.MessageText, raw)
}

func loadError(ctx context.Context, err error) error {
	switch ctx.Err() {
	case nil:
		return err
	default:
		return nil
	}
}

func consume(ctx context.Context, c *client, o *observations, count *atomic.Bool) error {
	for {
		m, err := read(ctx, c.conn)
		if err != nil {
			c.disconnected = ctx.Err() == nil
			return loadError(ctx, fmt.Errorf("reader %s at tick %d: %w", c.self, c.tick, err))
		}
		switch m.Type {
		case "delta":
			c.motion.sample(m.SelfPosition)
			if m.Tick <= c.tick {
				return fmt.Errorf("non-increasing tick")
			}
			c.tick = m.Tick
			if count.Load() {
				c.deltas++
				if m.LastSeq > 0 {
					c.acknowledged = true
				}
			}
		case "house":
			// Home metadata and invitations do not change a roaming bot’s zone or clock.
		case "world_time", "time_event":
			if err := o.clock(m); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unexpected server message %q: %+v", m.Type, m.Error)
		}
	}
}

func wander(ctx context.Context, c *client, index int) error {
	rng := mathrand.New(mathrand.NewSource(int64(index + 1))) // #nosec G404 -- Reproducible bot motion; credentials use crypto/rand.
	ticker := time.NewTicker(world.TickInterval)
	defer ticker.Stop()
	seq := uint64(0)
	direction := protocol.Vector{}
	for {
		select {
		case <-ctx.Done():
			return nil
		case now := <-ticker.C:
			if c.motion.blocked(now, direction) || seq%100 == 0 {
				angle := rng.Float64() * 2 * math.Pi
				direction = protocol.Vector{X: math.Cos(angle), Z: math.Sin(angle)}
			}
			seq++
			if err := write(ctx, c.conn, protocol.ClientMessage{Version: protocol.Version, Type: "input", Move: &direction, Seq: &seq}); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				return err
			}
		}
	}
}

// Run creates N accounts/characters and verifies a simultaneous wandering workload.
func Run(ctx context.Context, cfg Config, logger *slog.Logger) (Report, error) {
	var err error
	cfg, err = prepareConfig(cfg)
	if err != nil {
		return Report{}, err
	}
	clients := make([]*client, cfg.Count)
	defer func() {
		for _, c := range clients {
			if c != nil {
				_ = c.conn.CloseNow()
			}
		}
	}()
	o := &observations{report: Report{Bots: cfg.Count, Compression: cfg.Compression, Events: make(map[string]int)}}
	counting := &atomic.Bool{}
	httpClient := &http.Client{Timeout: 30 * time.Second}
	// Existing clients keep receiving during provisioning; two workers bound auth memory use.
	prepareCtx, prepareCancel := context.WithCancel(ctx)
	defer prepareCancel()
	preparation := &errgroup.Group{}
	preparationCtx := prepareCtx
	readers := &errgroup.Group{}
	jobs := make(chan int, cfg.Count)
	for i := 0; i < cfg.Count; i++ {
		jobs <- i
	}
	close(jobs)
	for worker := 0; worker < 2; worker++ {
		preparation.Go(func() error {
			for index := range jobs {
				c, err := provision(preparationCtx, cfg, httpClient, index, o)
				if err != nil {
					prepareCancel()
					return fmt.Errorf("bot %d: %w", index, err)
				}
				clients[index] = c
				readers.Go(func() error {
					err := consume(prepareCtx, c, o, counting)
					if err != nil {
						prepareCancel()
					}
					return err
				})
			}
			return nil
		})
	}
	if err := preparation.Wait(); err != nil {
		prepareCancel()
		if readErr := readers.Wait(); readErr != nil {
			return o.report, readErr
		}
		return o.report, err
	}
	logger.InfoContext(ctx, "bot load joined", "bots", cfg.Count, "duration", cfg.Duration)
	started := time.Now()
	counting.Store(true)
	loadTimer := time.AfterFunc(cfg.Duration, prepareCancel)
	defer loadTimer.Stop()
	writers := &errgroup.Group{}
	for index, c := range clients {
		index, c := index, c
		writers.Go(func() error {
			err := wander(prepareCtx, c, index)
			if err != nil {
				prepareCancel()
			}
			return err
		})
	}
	writeErr := writers.Wait()
	prepareCancel()
	readErr := readers.Wait()
	o.report.SnapshotHz = clients[0].snapshotHz
	o.report.DurationSeconds = time.Since(started).Seconds()
	o.report.MinDeltasPerBot = int(^uint(0) >> 1)
	for _, c := range clients {
		o.report.Deltas += int64(c.deltas)
		o.report.MinDeltasPerBot = min(o.report.MinDeltasPerBot, c.deltas)
		o.report.MaxDeltasPerBot = max(o.report.MaxDeltasPerBot, c.deltas)
		if c.acknowledged {
			o.report.AcknowledgedBots++
		}
		if c.disconnected {
			o.report.DisconnectedBots++
		}
	}
	if writeErr != nil {
		return o.report, fmt.Errorf("bot I/O: %w", errors.Join(writeErr, readErr))
	}
	if readErr != nil {
		return o.report, readErr
	}
	if ctx.Err() != nil {
		return o.report, ctx.Err()
	}
	if err := o.report.assess(cfg.Duration); err != nil {
		return o.report, err
	}
	for _, warning := range o.report.Warnings {
		logger.WarnContext(ctx, warning, "snapshot_hz", o.report.SnapshotHz, "min_deltas_per_bot", o.report.MinDeltasPerBot, "min_cadence_percent", o.report.MinCadencePercent)
	}
	logger.InfoContext(ctx, "bot load passed", "bots", cfg.Count, "deltas", o.report.Deltas, "max_clock_skew_ms", o.report.MaxClockSkewMS)
	return o.report, nil
}

func (r *Report) assess(duration time.Duration) error {
	expected := duration.Seconds() * float64(r.SnapshotHz)
	if expected > 0 {
		r.MinCadencePercent = float64(r.MinDeltasPerBot) / expected * 100
		if r.MinCadencePercent < 75 {
			r.Warnings = append(r.Warnings, "WARNING: snapshot cadence below 75% of declared rate")
		}
	}
	if r.DisconnectedBots != 0 || r.AcknowledgedBots != r.Bots || r.MaxClockSkewMS > 2 || r.ClockSamples < 2*r.Bots {
		return fmt.Errorf("load failed connection stability, input acknowledgments, or world time consistency")
	}
	return nil
}

func prepareConfig(cfg Config) (Config, error) {
	parsed, err := url.Parse(cfg.URL)
	if err != nil || parsed.Host == "" || !(parsed.Scheme == "http" || parsed.Scheme == "https") || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.User != nil {
		return Config{}, fmt.Errorf("BOT_URL must be an HTTP(S) gateway URL")
	}
	if cfg.Count < 1 || cfg.Count > 10000 || cfg.Duration < 6*time.Second || cfg.Zone == "" {
		return Config{}, fmt.Errorf("bot count must be 1–10000, duration >=6s, and zone nonempty")
	}
	if cfg.Prefix == "" {
		cfg.Prefix = fmt.Sprintf("bot%x", time.Now().UnixMilli())
	}
	if len(cfg.Prefix) > 16 {
		return Config{}, fmt.Errorf("BOT_PREFIX must be at most 16 ASCII letters/digits/underscores")
	}
	for _, r := range cfg.Prefix {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_') {
			return Config{}, fmt.Errorf("invalid BOT_PREFIX")
		}
	}
	if cfg.Password == "" {
		secret := make([]byte, 24)
		if _, err := rand.Read(secret); err != nil {
			return Config{}, err
		}
		cfg.Password = base64.RawURLEncoding.EncodeToString(secret)
	}
	return cfg, nil
}
