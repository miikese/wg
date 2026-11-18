package bot

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/project-mission/project-mission/server/internal/missions"
	"github.com/project-mission/project-mission/server/internal/protocol"
	"golang.org/x/sync/errgroup"
)

// GroupReport records a complete public-API operation and measured server simulation cadence.
type GroupReport struct {
	TeamID            string             `json:"team_id"`
	MissionID         string             `json:"mission_id"`
	DurationSeconds   float64            `json:"duration_seconds"`
	SimulationHz      float64            `json:"simulation_hz"`
	MaxTickGapMS      float64            `json:"max_tick_gap_ms"`
	MaxWorkMS         float64            `json:"max_work_ms"`
	RunningTicks      uint64             `json:"running_ticks"`
	SimulationSeconds float64            `json:"simulation_seconds"`
	DisconnectedBots  int                `json:"disconnected_bots"`
	Humans            []GroupHumanReport `json:"humans"`
}

// GroupHumanReport records identity, role, contribution, and the committed receipt seen by one bot.
type GroupHumanReport struct {
	CharacterID  string           `json:"character_id"`
	Squad        int              `json:"squad"`
	Role         string           `json:"role"`
	Contribution int64            `json:"contribution"`
	Inputs       uint64           `json:"inputs"`
	LastSeq      uint64           `json:"last_seq"`
	Snapshots    int              `json:"snapshots"`
	SawPower     bool             `json:"saw_power"`
	SawBreach    bool             `json:"saw_breach"`
	SawEscape    bool             `json:"saw_escape"`
	Rewards      missions.Rewards `json:"rewards"`
}

// RunGroup provisions 8–20 real players, coordinates districts, and extracts the full roster.
func RunGroup(ctx context.Context, cfg Config, missionID string, logger *slog.Logger) (GroupReport, error) {
	report := GroupReport{MissionID: missionID}
	if cfg.Count < 8 || cfg.Count > 20 {
		return report, fmt.Errorf("BOT_COUNT for group missions must be 8–20")
	}
	var err error
	cfg, err = prepareConfig(cfg)
	if err != nil {
		return report, err
	}
	runCtx, cancel := context.WithTimeout(ctx, cfg.Duration)
	defer cancel()
	started := time.Now()
	clients := make([]*client, cfg.Count)
	defer func() {
		for _, c := range clients {
			if c != nil {
				_ = c.conn.CloseNow()
			}
		}
	}()
	httpClient := &http.Client{Timeout: 30 * time.Second}
	for n := range clients {
		clients[n], err = provision(runCtx, cfg, httpClient, n, &observations{report: Report{Events: map[string]int{}}})
		if err != nil {
			return report, err
		}
	}
	var board struct {
		Missions []missions.Definition `json:"missions"`
	}
	if err = request(runCtx, httpClient, http.MethodGet, strings.TrimRight(cfg.URL, "/")+"/api/v1/missions", clients[0].token, nil, &board); err != nil {
		return report, err
	}
	var definition *missions.Definition
	for n := range board.Missions {
		if board.Missions[n].ID == missionID && board.Missions[n].Group != nil {
			definition = &board.Missions[n]
		}
	}
	if definition == nil {
		return report, fmt.Errorf("group mission absent from board")
	}
	if err = write(runCtx, clients[0].conn, protocol.ClientMessage{Version: protocol.Version, Type: "mission_group_create", MissionID: missionID, PlayerCount: &cfg.Count}); err != nil {
		return report, err
	}
	initial, err := readGroupState(runCtx, clients[0], *definition)
	if err != nil {
		return report, err
	}
	report.TeamID = initial.RunID
	for _, c := range clients[1:] {
		if err = write(runCtx, c.conn, protocol.ClientMessage{Version: protocol.Version, Type: "mission_group_join", RunID: report.TeamID}); err != nil {
			return report, err
		}
		joined, err := readGroupState(runCtx, c, *definition)
		if err != nil {
			return report, err
		}
		if joined.RunID != report.TeamID {
			return report, fmt.Errorf("joined a different group")
		}
	}
	report.Humans = make([]GroupHumanReport, len(clients))
	stats := make([]missions.GroupProgress, len(clients))
	group, groupCtx := errgroup.WithContext(runCtx)
	for n, c := range clients {
		n, c := n, c
		group.Go(func() error {
			human, progress, e := driveGroup(groupCtx, c, report.TeamID, *definition, n)
			report.Humans[n] = human
			stats[n] = progress
			return e
		})
	}
	if err = group.Wait(); err != nil {
		report.DisconnectedBots++
		return report, err
	}
	// Every player sees committed success before any player releases the shared operation.
	if err = write(runCtx, clients[0].conn, protocol.ClientMessage{Version: protocol.Version, Type: "mission_leave"}); err != nil {
		return report, err
	}
	for _, c := range clients {
		if err = waitGroupCleanup(runCtx, c, report.TeamID); err != nil {
			return report, err
		}
	}
	report.DurationSeconds = time.Since(started).Seconds()
	progress := stats[0]
	report.RunningTicks = progress.RunningTicks
	report.SimulationSeconds = progress.SimulationSeconds
	if progress.SimulationSeconds <= 0 {
		return report, fmt.Errorf("missing measured group cadence")
	}
	report.SimulationHz = float64(progress.RunningTicks) / progress.SimulationSeconds
	report.MaxTickGapMS = progress.MaxTickGapMS
	report.MaxWorkMS = progress.MaxWorkMS
	for _, human := range report.Humans {
		if human.LastSeq == 0 || !human.SawPower || !human.SawBreach || !human.SawEscape {
			return report, fmt.Errorf("group bot missed acknowledgment or stage")
		}
	}
	if !cfg.SkipGroupPerformanceCheck && (report.SimulationHz < 19 || report.MaxWorkMS >= 50) {
		return report, fmt.Errorf("group performance target failed: %.2f Hz, %.2f ms maximum simulation work", report.SimulationHz, report.MaxWorkMS)
	}
	logger.InfoContext(runCtx, "group operation passed", "team_id", report.TeamID, "players", cfg.Count, "simulation_hz", report.SimulationHz, "max_work_ms", report.MaxWorkMS)
	return report, nil
}

// Call only after every participant has observed committed success. Commands
// sent before success can be rejected after another participant releases the
// group, ahead of this socket's cleanup frame.
func waitGroupCleanup(ctx context.Context, c *client, team string) error {
	for {
		m, err := read(ctx, c.conn)
		if err != nil {
			return err
		}
		if m.Type == "error" {
			if m.Error != nil {
				switch m.Error.Code {
				case "mission_state", "objective_unavailable", "mission_not_found", "not_joined":
					continue
				}
			}
			return fmt.Errorf("group cleanup rejected: %+v", m.Error)
		}
		if m.Type != "mission" {
			continue
		}
		var state struct {
			RunID     string `json:"run_id"`
			Lifecycle string `json:"lifecycle"`
		}
		if err := json.Unmarshal(m.Mission, &state); err != nil {
			return err
		}
		if state.RunID != team {
			return fmt.Errorf("group cleanup identity changed")
		}
		switch state.Lifecycle {
		case "cleanup":
			return nil
		case "success":
		default:
			return fmt.Errorf("unexpected group lifecycle during cleanup: %s", state.Lifecycle)
		}
	}
}

// Read only changing gameplay fields; the board already supplied the immutable graph.
func readGroupState(ctx context.Context, c *client, d missions.Definition) (missions.State, error) {
	for {
		m, err := read(ctx, c.conn)
		if err != nil {
			return missions.State{}, err
		}
		if m.Type == "error" {
			if m.Error != nil && (m.Error.Code == "objective_unavailable" || m.Error.Code == "mission_state") {
				continue
			}
			return missions.State{}, fmt.Errorf("group message rejected: %+v", m.Error)
		}
		if m.Type != "mission" {
			continue
		}
		var wire struct {
			RunID        string                  `json:"run_id"`
			Lifecycle    string                  `json:"lifecycle"`
			LastSeq      uint64                  `json:"last_seq"`
			Position     protocol.Vector         `json:"position"`
			Failure      string                  `json:"failure"`
			Rewards      *missions.Rewards       `json:"rewards"`
			Group        *missions.GroupProgress `json:"group"`
			Participants []struct {
				CharacterID  string `json:"character_id"`
				Role         string `json:"role"`
				Squad        int    `json:"squad"`
				Contribution int64  `json:"contribution"`
			} `json:"participants"`
			Objectives []struct {
				ID    string `json:"id"`
				State string `json:"state"`
			} `json:"objectives"`
		}
		if err := json.Unmarshal(m.Mission, &wire); err != nil {
			return missions.State{}, err
		}
		state := missions.State{RunID: wire.RunID, Lifecycle: wire.Lifecycle, LastSeq: wire.LastSeq, Position: wire.Position, Failure: wire.Failure, Rewards: wire.Rewards, Group: wire.Group}
		for _, p := range wire.Participants {
			state.Participants = append(state.Participants, missions.Participant{CharacterID: p.CharacterID, Role: p.Role, Squad: p.Squad, Contribution: p.Contribution})
		}
		for _, objective := range wire.Objectives {
			found := false
			for _, step := range d.Steps {
				if step.ID == objective.ID {
					state.Objectives = append(state.Objectives, missions.ObjectiveState{Step: step, State: objective.State})
					found = true
					break
				}
			}
			if !found {
				return missions.State{}, fmt.Errorf("unknown group objective %q", objective.ID)
			}
		}
		return state, nil
	}
}

func driveGroup(ctx context.Context, c *client, team string, d missions.Definition, index int) (GroupHumanReport, missions.GroupProgress, error) {
	report := GroupHumanReport{CharacterID: c.self}
	var progress missions.GroupProgress
	readCtx, cancel := context.WithCancel(ctx)
	states := make(chan missions.State, 8)
	errors := make(chan error, 1)
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		for {
			s, err := readGroupState(readCtx, c, d)
			if err != nil {
				errors <- err
				return
			}
			select {
			case states <- s:
				if s.Lifecycle == "success" {
					return
				}
			case <-readCtx.Done():
				return
			}
		}
	}()
	defer func() { cancel(); <-readerDone }()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	var latest missions.State
	var seq uint64
	ready := false
	for {
		select {
		case <-ctx.Done():
			return report, progress, ctx.Err()
		case err := <-errors:
			return report, progress, err
		case s := <-states:
			if s.RunID != team || s.Group == nil {
				return report, progress, fmt.Errorf("group identity changed")
			}
			latest = s
			progress = *s.Group
			report.Snapshots++
			report.LastSeq = s.LastSeq
			for _, p := range s.Participants {
				if p.CharacterID == c.self {
					report.Role = p.Role
					report.Squad = p.Squad
					report.Contribution = p.Contribution
				}
			}
			switch s.Lifecycle {
			case "lobby":
				if !ready {
					if err := write(ctx, c.conn, protocol.ClientMessage{Version: protocol.Version, Type: "mission_ready"}); err != nil {
						return report, progress, err
					}
					ready = true
				}
			case "briefing":
			case "running":
				report.SawPower = report.SawPower || s.Group.Stage == "power"
				report.SawBreach = report.SawBreach || s.Group.Stage == "breach"
				report.SawEscape = report.SawEscape || s.Group.Stage == "escape"
				for _, step := range s.Objectives {
					if step.State == "available" && step.Kind == "interact" && math.Hypot(s.Position.X-step.Position.X, s.Position.Z-step.Position.Z) <= step.Radius*.7 {
						if err := write(ctx, c.conn, protocol.ClientMessage{Version: protocol.Version, Type: "mission_interact", StepID: step.ID}); err != nil {
							return report, progress, err
						}
						break
					}
				}
			case "success":
				if s.Rewards == nil {
					return report, progress, fmt.Errorf("group success missing receipt")
				}
				report.Rewards = *s.Rewards
				return report, progress, nil
			case "fail", "cleanup":
				return report, progress, fmt.Errorf("group failed: %s", s.Failure)
			default:
				return report, progress, fmt.Errorf("unknown group lifecycle")
			}
		case <-ticker.C:
			if latest.Lifecycle != "running" {
				continue
			}
			// Bound outstanding inputs so delayed snapshots cannot queue seconds of
			// obsolete directions or burst through the gateway's frame allowance.
			if seq > latest.LastSeq && seq-latest.LastSeq >= 4 {
				continue
			}
			target := latest.Position
			radius := 1.0
			if latest.Group.Stage == "power" {
				id := d.Group.PowerSteps[index%4]
				for _, s := range latest.Objectives {
					if s.ID == id {
						target = s.Position
						radius = s.Radius * .6
					}
				}
			} else {
				for _, s := range latest.Objectives {
					if s.Stage == latest.Group.Stage && s.State == "available" {
						target = s.Position
						radius = s.Radius * .6
						break
					}
				}
			}
			dx, dz := target.X-latest.Position.X, target.Z-latest.Position.Z
			dist := math.Hypot(dx, dz)
			move := protocol.Vector{}
			if dist > radius {
				move = protocol.Vector{X: dx / dist, Z: dz / dist}
			}
			seq = max(seq, latest.LastSeq) + 1
			if err := write(ctx, c.conn, protocol.ClientMessage{Version: protocol.Version, Type: "input", Move: &move, Seq: &seq}); err != nil {
				return report, progress, err
			}
			report.Inputs++
		}
	}
}
