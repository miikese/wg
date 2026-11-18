package bot

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/project-mission/project-mission/server/internal/missions"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

// MissionReport records a public-API solo completion, reconnection, and terminal retries.
type MissionReport struct {
	CharacterID     string           `json:"character_id"`
	RunID           string           `json:"run_id"`
	MissionID       string           `json:"mission_id"`
	Reconnected     bool             `json:"reconnected"`
	TerminalRetries int              `json:"terminal_retries"`
	Rewards         missions.Rewards `json:"rewards"`
	DurationSeconds float64          `json:"duration_seconds"`
}

// RunSolo provisions a real client and completes the server-supplied objective graph using inputs.
func RunSolo(ctx context.Context, cfg Config, missionID string, logger *slog.Logger) (MissionReport, error) {
	cfg.Count = 1
	cfg, err := prepareConfig(cfg)
	if err != nil {
		return MissionReport{}, err
	}
	if missionID == "" || len(missionID) > 64 {
		return MissionReport{}, fmt.Errorf("invalid BOT_MISSION")
	}
	runCtx, cancel := context.WithTimeout(ctx, cfg.Duration)
	defer cancel()
	started := time.Now()
	httpClient := &http.Client{Timeout: 30 * time.Second}
	c, err := provision(runCtx, cfg, httpClient, 0, &observations{report: Report{Events: map[string]int{}}})
	if err != nil {
		return MissionReport{}, err
	}
	defer func() { _ = c.conn.CloseNow() }()
	report := MissionReport{CharacterID: c.self, MissionID: missionID}
	var board struct {
		Missions []missions.Definition `json:"missions"`
	}
	if err := request(runCtx, httpClient, http.MethodGet, strings.TrimRight(cfg.URL, "/")+"/api/v1/missions", c.token, nil, &board); err != nil {
		return report, err
	}
	found := false
	for _, d := range board.Missions {
		if d.ID == missionID {
			found = true
		}
	}
	if !found {
		return report, fmt.Errorf("mission absent from board")
	}
	if err := write(runCtx, c.conn, protocol.ClientMessage{Version: protocol.Version, Type: "mission_start", MissionID: missionID}); err != nil {
		return report, err
	}
	var seq uint64
	ready := false
	for {
		message, err := read(runCtx, c.conn)
		if err != nil {
			return report, err
		}
		if message.Type == "error" {
			return report, fmt.Errorf("mission rejected: %+v", message.Error)
		}
		if message.Type != "mission" {
			continue
		}
		var state missions.State
		if err := json.Unmarshal(message.Mission, &state); err != nil {
			return report, err
		}
		if report.RunID == "" {
			report.RunID = state.RunID
		} else if report.RunID != state.RunID {
			return report, fmt.Errorf("mission identity changed")
		}
		switch state.Lifecycle {
		case "lobby":
			if !ready {
				if err := write(runCtx, c.conn, protocol.ClientMessage{Version: protocol.Version, Type: "mission_ready"}); err != nil {
					return report, err
				}
				ready = true
			}
		case "briefing":
		case "running":
			completed := 0
			for _, s := range state.Objectives {
				if s.State == "complete" {
					completed++
				}
			}
			if completed > 0 && !report.Reconnected {
				_ = c.conn.CloseNow()
				conn, snapshot, err := reconnectSolo(runCtx, cfg, c.token, report.RunID)
				if err != nil {
					return report, err
				}
				c.conn = conn
				seq = snapshot.LastSeq
				report.Reconnected = true
				// Verify reconnect retains the completed graph and server sequence.
				count := 0
				for _, s := range snapshot.Objectives {
					if s.State == "complete" {
						count++
					}
				}
				if count < completed {
					return report, fmt.Errorf("reconnect lost objective progress")
				}
				state = snapshot
			}
			if completed == len(state.Objectives) {
				continue
			}
			var target *missions.ObjectiveState
			for index := range state.Objectives {
				if state.Objectives[index].State == "available" {
					target = &state.Objectives[index]
					break
				}
			}
			if target == nil {
				return report, fmt.Errorf("objective graph stalled")
			}
			dx, dz := target.Position.X-state.Position.X, target.Position.Z-state.Position.Z
			distance := math.Hypot(dx, dz)
			move := protocol.Vector{}
			if distance > target.Radius {
				move = protocol.Vector{X: dx / distance, Z: dz / distance}
			}
			seq++
			if err := write(runCtx, c.conn, protocol.ClientMessage{Version: protocol.Version, Type: "input", Move: &move, Seq: &seq}); err != nil {
				return report, err
			}
			if distance <= target.Radius && target.Kind == "interact" {
				if err := write(runCtx, c.conn, protocol.ClientMessage{Version: protocol.Version, Type: "mission_interact", StepID: target.ID}); err != nil {
					return report, err
				}
			}
		case "success":
			if state.Rewards == nil {
				return report, fmt.Errorf("success missing committed rewards")
			}
			report.Rewards = *state.Rewards
			for retry := 0; retry < 3; retry++ {
				if err := write(runCtx, c.conn, protocol.ClientMessage{Version: protocol.Version, Type: "mission_ready"}); err != nil {
					return report, err
				}
				for {
					m, err := read(runCtx, c.conn)
					if err != nil {
						return report, err
					}
					if m.Type == "error" {
						if m.Error == nil || m.Error.Code != "mission_state" {
							return report, fmt.Errorf("unexpected terminal retry: %+v", m.Error)
						}
						break
					}
				}
				report.TerminalRetries++
			}
			if err := write(runCtx, c.conn, protocol.ClientMessage{Version: protocol.Version, Type: "mission_leave"}); err != nil {
				return report, err
			}
			for {
				m, err := read(runCtx, c.conn)
				if err != nil {
					return report, err
				}
				if m.Type == "error" {
					return report, fmt.Errorf("mission cleanup: %+v", m.Error)
				}
				if m.Type == "mission" {
					var terminal missions.State
					if err := json.Unmarshal(m.Mission, &terminal); err != nil {
						return report, err
					}
					if terminal.Lifecycle == "cleanup" {
						break
					}
				}
			}
			report.DurationSeconds = time.Since(started).Seconds()
			logger.InfoContext(runCtx, "solo mission passed", "run_id", report.RunID, "mission_id", missionID, "reconnected", report.Reconnected)
			return report, nil
		case "fail", "cleanup":
			return report, fmt.Errorf("mission ended: %s", state.Failure)
		default:
			return report, fmt.Errorf("unknown mission lifecycle")
		}
	}
}

func reconnectSolo(ctx context.Context, cfg Config, token, runID string) (*websocket.Conn, missions.State, error) {
	endpoint, err := url.Parse(strings.TrimRight(cfg.URL, "/") + "/api/v1/ws")
	if err != nil {
		return nil, missions.State{}, err
	}
	if endpoint.Scheme == "https" {
		endpoint.Scheme = "wss"
	} else {
		endpoint.Scheme = "ws"
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		compressionMode := websocket.CompressionDisabled
		if cfg.Compression {
			compressionMode = websocket.CompressionContextTakeover
		}
		conn, res, err := websocket.Dial(ctx, endpoint.String(), &websocket.DialOptions{CompressionMode: compressionMode, HTTPHeader: http.Header{"Authorization": []string{"Bearer " + token}}})
		if res != nil && res.Body != nil {
			_ = res.Body.Close()
		}
		if err != nil {
			return nil, missions.State{}, err
		}
		conn.SetReadLimit(1 << 20)
		message, err := read(ctx, conn)
		if err == nil && message.Type == "mission" {
			var state missions.State
			if err := json.Unmarshal(message.Mission, &state); err != nil {
				_ = conn.CloseNow()
				return nil, state, err
			}
			if state.RunID != runID {
				_ = conn.CloseNow()
				return nil, state, fmt.Errorf("reconnect changed mission")
			}
			return conn, state, nil
		}
		_ = conn.CloseNow()
		if err != nil {
			return nil, missions.State{}, fmt.Errorf("mission reconnect failed: %w", err)
		}
		if message.Error == nil || message.Error.Code != "mission_active" || time.Now().After(deadline) {
			return nil, missions.State{}, fmt.Errorf("mission reconnect failed: %+v", message.Error)
		}
		timer := time.NewTimer(25 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, missions.State{}, ctx.Err()
		case <-timer.C:
		}
	}
}
