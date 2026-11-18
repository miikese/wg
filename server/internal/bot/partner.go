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

// PartnerReport records a public-API two-human or NPC delivery acceptance run.
type PartnerReport struct {
	Mode            string               `json:"mode"`
	TeamID          string               `json:"team_id"`
	DurationSeconds float64              `json:"duration_seconds"`
	Humans          []PartnerHumanReport `json:"humans"`
}

// PartnerHumanReport includes committed rewards and observed teamwork mechanics.
type PartnerHumanReport struct {
	CharacterID   string           `json:"character_id"`
	Reconnected   bool             `json:"reconnected"`
	SawDowned     bool             `json:"saw_downed"`
	Revives       int              `json:"revives"`
	SawPing       bool             `json:"saw_ping"`
	SawNPC        bool             `json:"saw_npc"`
	TeamworkBonus bool             `json:"teamwork_bonus"`
	Rewards       missions.Rewards `json:"rewards"`
}

// RunPartner completes a partner graph in queue, invite, or thirty-second NPC mode.
func RunPartner(ctx context.Context, cfg Config, missionID, mode string, logger *slog.Logger) (PartnerReport, error) {
	report := PartnerReport{Mode: mode}
	if mode != "queue" && mode != "invite" && mode != "npc" {
		return report, fmt.Errorf("BOT_PARTNER must be queue, invite, or npc")
	}
	cfg.Count = 2
	if mode == "npc" {
		cfg.Count = 1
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
		if board.Missions[n].ID == missionID && board.Missions[n].Partner != nil {
			definition = &board.Missions[n]
		}
	}
	if definition == nil {
		return report, fmt.Errorf("partner mission absent from board")
	}
	start := protocol.ClientMessage{Version: protocol.Version, Type: "mission_queue", MissionID: missionID}
	if mode == "invite" {
		start.Type = "mission_invite"
		start.TargetID = clients[1].self
	}
	if err = write(runCtx, clients[0].conn, start); err != nil {
		return report, err
	}
	initial, err := readPartnerState(runCtx, clients[0])
	if err != nil {
		return report, err
	}
	report.TeamID = initial.RunID
	if len(clients) == 2 {
		start = protocol.ClientMessage{Version: protocol.Version, Type: "mission_queue", MissionID: missionID}
		if mode == "invite" {
			var invited struct {
				Invitations []missions.Invitation `json:"invitations"`
			}
			if err = request(runCtx, httpClient, http.MethodGet, strings.TrimRight(cfg.URL, "/")+"/api/v1/missions", clients[1].token, nil, &invited); err != nil {
				return report, err
			}
			if len(invited.Invitations) != 1 || invited.Invitations[0].InviterID != clients[0].self || invited.Invitations[0].MissionID != missionID {
				return report, fmt.Errorf("missing addressed invitation")
			}
			start = protocol.ClientMessage{Version: protocol.Version, Type: "mission_accept", TargetID: clients[0].self}
		}
		if err = write(runCtx, clients[1].conn, start); err != nil {
			return report, err
		}
	}
	report.Humans = make([]PartnerHumanReport, len(clients))
	group, groupCtx := errgroup.WithContext(runCtx)
	for n, c := range clients {
		n, c := n, c
		group.Go(func() error {
			r, e := drivePartner(groupCtx, cfg, c, report.TeamID, *definition)
			report.Humans[n] = r
			return e
		})
	}
	if err = group.Wait(); err != nil {
		return report, err
	}
	// All clients have observed committed success before releasing the shared team.
	if err = write(runCtx, clients[0].conn, protocol.ClientMessage{Version: protocol.Version, Type: "mission_leave"}); err != nil {
		return report, err
	}
	for _, c := range clients {
		for {
			state, e := readPartnerState(runCtx, c)
			if e != nil {
				return report, e
			}
			if state.Lifecycle == "cleanup" {
				break
			}
		}
	}
	report.DurationSeconds = time.Since(started).Seconds()
	logger.InfoContext(runCtx, "partner mission passed", "team_id", report.TeamID, "mode", mode, "humans", len(clients))
	return report, nil
}
func readPartnerState(ctx context.Context, c *client) (missions.State, error) {
	for {
		m, err := read(ctx, c.conn)
		if err != nil {
			return missions.State{}, err
		}
		if m.Type == "error" {
			if m.Error != nil && (m.Error.Code == "objective_unavailable" || m.Error.Code == "mission_state") {
				continue
			}
			return missions.State{}, fmt.Errorf("partner message rejected: %+v", m.Error)
		}
		if m.Type == "mission" {
			var s missions.State
			err = json.Unmarshal(m.Mission, &s)
			return s, err
		}
	}
}
func drivePartner(ctx context.Context, cfg Config, c *client, team string, d missions.Definition) (PartnerHumanReport, error) {
	report := PartnerHumanReport{CharacterID: c.self}
	ready, pinged := false, false
	var seq uint64
	var lastReviveTick uint64
	for {
		s, err := readPartnerState(ctx, c)
		if err != nil {
			return report, err
		}
		if s.RunID != team {
			return report, fmt.Errorf("partner team identity changed")
		}
		for _, p := range s.Participants {
			report.SawNPC = report.SawNPC || p.NPC
			report.SawDowned = report.SawDowned || p.Downed
		}
		report.SawPing = report.SawPing || len(s.Pings) > 0
		switch s.Lifecycle {
		case "lobby":
			if !ready {
				if err := write(ctx, c.conn, protocol.ClientMessage{Version: protocol.Version, Type: "mission_ready"}); err != nil {
					return report, err
				}
				ready = true
			}
		case "briefing":
		case "running":
			completed := 0
			for _, step := range s.Objectives {
				if step.State == "complete" {
					completed++
				}
			}
			if completed == len(s.Objectives) {
				continue
			}
			if completed > 0 && !report.Reconnected {
				_ = c.conn.CloseNow()
				conn, resumed, err := reconnectSolo(ctx, cfg, c.token, team)
				if err != nil {
					return report, err
				}
				c.conn = conn
				report.Reconnected = true
				seq = resumed.LastSeq
				s = resumed
			}
			var me, other missions.Participant
			for _, p := range s.Participants {
				if p.CharacterID == c.self {
					me = p
				} else {
					other = p
				}
			}
			if me.CharacterID == "" {
				return report, fmt.Errorf("missing owned participant")
			}
			if !pinged {
				if err := write(ctx, c.conn, protocol.ClientMessage{Version: protocol.Version, Type: "mission_ping"}); err != nil {
					return report, err
				}
				pinged = true
			}
			if me.Downed {
				continue
			}
			target := me.Position
			radius := .5
			var step *missions.ObjectiveState
			if other.Downed && other.Connected {
				target = other.Position
				radius = d.Partner.ReviveRadius * .8
			} else {
				for n := range s.Objectives {
					if s.Objectives[n].State == "available" {
						step = &s.Objectives[n]
						target = step.Position
						radius = step.Radius * .7
						break
					}
				}
				if step == nil && completed >= 3 && other.Connected {
					target = other.Position
					radius = 1
				}
			}
			dx, dz := target.X-me.Position.X, target.Z-me.Position.Z
			distance := math.Hypot(dx, dz)
			move := protocol.Vector{}
			if distance > radius {
				move = protocol.Vector{X: dx / distance, Z: dz / distance}
			}
			seq = max(seq, s.LastSeq) + 1
			if err := write(ctx, c.conn, protocol.ClientMessage{Version: protocol.Version, Type: "input", Move: &move, Seq: &seq}); err != nil {
				return report, err
			}
			if other.Downed && other.Connected && distance <= radius && s.Tick > lastReviveTick {
				if err := write(ctx, c.conn, protocol.ClientMessage{Version: protocol.Version, Type: "mission_revive"}); err != nil {
					return report, err
				}
				report.Revives++
				lastReviveTick = s.Tick
			} else if step != nil && distance <= radius && step.Kind == "interact" {
				if err := write(ctx, c.conn, protocol.ClientMessage{Version: protocol.Version, Type: "mission_interact", StepID: step.ID}); err != nil {
					return report, err
				}
			}
		case "success":
			if s.Rewards == nil {
				return report, fmt.Errorf("partner success missing receipt")
			}
			report.Rewards = *s.Rewards
			report.TeamworkBonus = s.TeamworkBonus
			return report, nil
		case "fail", "cleanup":
			return report, fmt.Errorf("partner failed: %s", s.Failure)
		default:
			return report, fmt.Errorf("unknown partner lifecycle")
		}
	}
}
