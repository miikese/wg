package world

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/project-mission/project-mission/server/internal/combat"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

// MatchConfig authors one zone's team-match rules; clients never submit scores.
type MatchConfig struct {
	Mode             string                    `json:"mode"`
	TeamSpawns       map[string][]combat.Point `json:"team_spawns,omitempty"`
	ScoreLimit       int                       `json:"score_limit"`
	CountdownSeconds float64                   `json:"countdown_seconds"`
	TimeLimitSeconds float64                   `json:"time_limit_seconds"`
	MinPlayers       int                       `json:"min_players"`
	MaxPlayers       int                       `json:"max_players"`
}

const (
	matchWaiting   = "waiting"
	matchCountdown = "countdown"
	matchLive      = "live"
	matchComplete  = "complete"
	matchAlpha     = "alpha"
	matchBravo     = "bravo"
)

// validate rejects unsafe or ambiguous match content for the zone.
func (m *MatchConfig) validate(z ZoneConfig) error {
	if m == nil {
		return nil
	}
	if m.Mode != "tdm" {
		return fmt.Errorf("unsupported match mode %q", m.Mode)
	}
	if m.ScoreLimit < 1 || m.ScoreLimit > 1000 {
		return fmt.Errorf("match score_limit must be 1–1000")
	}
	if !(m.CountdownSeconds >= 0 && m.CountdownSeconds <= 120) || math.IsNaN(m.CountdownSeconds) {
		return fmt.Errorf("match countdown_seconds must be 0–120")
	}
	if !(m.TimeLimitSeconds >= 10 && m.TimeLimitSeconds <= 7200) || math.IsNaN(m.TimeLimitSeconds) {
		return fmt.Errorf("match time_limit_seconds must be 10–7200")
	}
	if m.MinPlayers < 1 || m.MinPlayers > 64 {
		return fmt.Errorf("match min_players must be 1–64")
	}
	if m.MaxPlayers != 0 && (m.MaxPlayers < m.MinPlayers || m.MaxPlayers > 64) {
		return fmt.Errorf("match max_players must be 0 or ≥ min_players and ≤ 64")
	}
	for _, team := range []string{matchAlpha, matchBravo} {
		spawns := m.TeamSpawns[team]
		if len(spawns) > 16 {
			return fmt.Errorf("match team %q needs at most 16 spawns", team)
		}
		for _, s := range spawns {
			if math.IsNaN(s.X) || math.IsNaN(s.Z) || math.Abs(s.X) > 1e6 || math.Abs(s.Z) > 1e6 {
				return fmt.Errorf("match team %q has invalid spawn", team)
			}
			if z.Training != nil && z.Training.Rules != nil {
				if !z.Training.Rules.Contains(combat.Point{X: s.X, Z: s.Z}) {
					return fmt.Errorf("match team %q spawn outside arena", team)
				}
			} else if s.X < z.Bounds.Min.X || s.X > z.Bounds.Max.X || s.Z < z.Bounds.Min.Z || s.Z > z.Bounds.Max.Z {
				return fmt.Errorf("match team %q spawn outside zone", team)
			}
		}
	}
	return nil
}

type matchPlayer struct {
	team     string
	kills    int
	deaths   int
	deployed bool
}

// matchState is the zone-owned match lifecycle; all fields advance on the world goroutine.
type matchState struct {
	players  map[string]*matchPlayer
	scores   map[string]int
	phaseAt  time.Time
	endsAt   time.Time
	lastBeat time.Time
	winner   string
	feedSeq  uint64
	phase    string
}

func newMatchState() *matchState {
	return &matchState{
		players: map[string]*matchPlayer{},
		scores:  map[string]int{matchAlpha: 0, matchBravo: 0},
		phase:   matchWaiting,
	}
}

func (z *zone) matchEnabled() bool { return z.cfg.Match != nil && z.match != nil }

// ensureMatch lazily creates state so tests and content reloads stay additive.
func (z *zone) ensureMatch() *matchState {
	if z.cfg.Match == nil {
		return nil
	}
	if z.match == nil {
		z.match = newMatchState()
	}
	return z.match
}

// teamOf returns the assigned team, or "" before the first deploy.
func (z *zone) teamOf(id string) string {
	if z.match == nil {
		return ""
	}
	if p := z.match.players[id]; p != nil {
		return p.team
	}
	return ""
}

// blocksFriendlyFire suppresses damage between assigned teammates.
func (z *zone) blocksFriendlyFire(shooter, victim string) bool {
	if z.match == nil {
		return false
	}
	a, b := z.teamOf(shooter), z.teamOf(victim)
	return a != "" && a == b
}

func (m *matchState) participant(id string) *matchPlayer {
	p := m.players[id]
	if p == nil {
		p = &matchPlayer{}
		m.players[id] = p
	}
	return p
}

func (m *matchState) deployedCount() int {
	count := 0
	for _, p := range m.players {
		if p.deployed {
			count++
		}
	}
	return count
}

func (m *matchState) teamSize(team string) int {
	count := 0
	for _, p := range m.players {
		if p.team == team {
			count++
		}
	}
	return count
}

// assignTeam balances by assigned headcount and never reassigns.
func (m *matchState) assignTeam(id string) string {
	p := m.participant(id)
	if p.team == "" {
		if m.teamSize(matchAlpha) <= m.teamSize(matchBravo) {
			p.team = matchAlpha
		} else {
			p.team = matchBravo
		}
	}
	return p.team
}

func (m *matchState) resetScores() {
	m.scores[matchAlpha], m.scores[matchBravo] = 0, 0
	m.winner = ""
	for _, p := range m.players {
		p.kills, p.deaths = 0, 0
	}
}

// snapshot builds the wire scoreboard; players sort by kills then ID for stable frames.
func (z *zone) matchSnapshot(now time.Time) *protocol.MatchState {
	m := z.ensureMatch()
	if m == nil {
		return nil
	}
	state := &protocol.MatchState{
		Mode:       z.cfg.Match.Mode,
		Phase:      m.phase,
		ScoreLimit: z.cfg.Match.ScoreLimit,
		Scores:     map[string]int{matchAlpha: m.scores[matchAlpha], matchBravo: m.scores[matchBravo]},
		Winner:     m.winner,
	}
	switch m.phase {
	case matchCountdown:
		state.CountdownMS = max(0, m.phaseAt.Add(time.Duration(z.cfg.Match.CountdownSeconds*float64(time.Second))).Sub(now).Milliseconds())
	case matchLive:
		state.TimeRemainingMS = max(0, m.endsAt.Sub(now).Milliseconds())
	}
	for id, p := range m.players {
		state.Players = append(state.Players, protocol.MatchPlayer{ID: id, Team: p.team, Kills: p.kills, Deaths: p.deaths, Deployed: p.deployed})
	}
	sort.Slice(state.Players, func(i, j int) bool {
		if state.Players[i].Kills != state.Players[j].Kills {
			return state.Players[i].Kills > state.Players[j].Kills
		}
		return state.Players[i].ID < state.Players[j].ID
	})
	return state
}

func (w *World) broadcastMatch(z *zone, now time.Time) {
	state := z.matchSnapshot(now)
	if state == nil {
		return
	}
	for _, p := range z.players {
		w.send(p.sub, protocol.ServerMessage{Version: protocol.Version, Type: "match", Match: state, Tick: w.tick})
	}
}

// joinMatch registers a deploy, balances teams and starts the countdown.
func (w *World) joinMatch(z *zone, id string, now time.Time) {
	m := z.ensureMatch()
	if m == nil {
		return
	}
	team := m.assignTeam(id)
	m.participant(id).deployed = true
	cfg := z.cfg.Match
	if m.phase == matchWaiting && m.deployedCount() >= cfg.MinPlayers && m.deployedCount() <= matchCapacity(cfg) {
		m.resetScores()
		m.phase = matchCountdown
		m.phaseAt = now
	}
	_ = team
	w.broadcastMatch(z, now)
}

// matchDepart marks a leaving participant undeployed but keeps scoreboard rows.
func (w *World) matchDepart(z *zone, id string, now time.Time) {
	if z == nil || z.match == nil {
		return
	}
	if p := z.match.players[id]; p != nil && p.deployed {
		p.deployed = false
		w.broadcastMatch(z, now)
	}
}

func matchCapacity(cfg *MatchConfig) int {
	if cfg.MaxPlayers == 0 {
		return math.MaxInt
	}
	return cfg.MaxPlayers
}

// recordKill counts one elimination while the match is live and may end the round.
func (w *World) recordKill(z *zone, killer, victim *player, weapon, hitZone string, now time.Time) {
	m := z.match
	if m == nil || m.phase != matchLive || victim == nil {
		return
	}
	victimRow := m.participant(victim.entity.ID)
	victimRow.deaths++
	kill := protocol.MatchKill{Victim: victim.entity.ID, VictimName: victim.entity.Name}
	if killer != nil && killer != victim {
		if killerTeam, victimTeam := z.teamOf(killer.entity.ID), z.teamOf(victim.entity.ID); killerTeam != "" && killerTeam != victimTeam {
			killerRow := m.participant(killer.entity.ID)
			killerRow.kills++
			m.scores[killerTeam]++
			kill.Killer, kill.KillerName, kill.Team = killer.entity.ID, killer.entity.Name, killerTeam
			kill.Weapon, kill.Headshot = weapon, hitZone == "head"
		}
	}
	m.feedSeq++
	kill.Seq = m.feedSeq
	scores := map[string]int{matchAlpha: m.scores[matchAlpha], matchBravo: m.scores[matchBravo]}
	kill.Scores = scores
	for _, p := range z.players {
		w.send(p.sub, protocol.ServerMessage{Version: protocol.Version, Type: "killfeed", Killfeed: &kill, Tick: w.tick})
	}
	if kill.Killer != "" && m.scores[kill.Team] >= z.cfg.Match.ScoreLimit {
		w.completeMatch(z, now)
		return
	}
	w.broadcastMatch(z, now)
}

func (w *World) completeMatch(z *zone, now time.Time) {
	m := z.match
	m.phase = matchComplete
	m.phaseAt = now
	switch {
	case m.scores[matchAlpha] > m.scores[matchBravo]:
		m.winner = matchAlpha
	case m.scores[matchBravo] > m.scores[matchAlpha]:
		m.winner = matchBravo
	default:
		m.winner = "draw"
	}
	w.broadcastMatch(z, now)
}

// advanceMatch drives countdown, live timer, completion and restart on the world tick.
func (w *World) advanceMatch(z *zone, now time.Time) {
	m := z.match
	if m == nil || z.cfg.Match == nil {
		return
	}
	cfg := z.cfg.Match
	switch m.phase {
	case matchWaiting:
		if m.deployedCount() >= cfg.MinPlayers {
			m.resetScores()
			m.phase = matchCountdown
			m.phaseAt = now
			w.broadcastMatch(z, now)
		}
	case matchCountdown:
		if !now.Before(m.phaseAt.Add(time.Duration(cfg.CountdownSeconds * float64(time.Second)))) {
			m.phase = matchLive
			m.endsAt = now.Add(time.Duration(cfg.TimeLimitSeconds * float64(time.Second)))
			w.broadcastMatch(z, now)
			return
		}
		w.matchBeat(z, now)
	case matchLive:
		if !now.Before(m.endsAt) {
			w.completeMatch(z, now)
			return
		}
		w.matchBeat(z, now)
	case matchComplete:
		if !now.Before(m.phaseAt.Add(time.Duration(cfg.CountdownSeconds * float64(time.Second)))) {
			m.resetScores()
			m.phase = matchWaiting
			w.broadcastMatch(z, now)
		}
	}
}

func (w *World) matchBeat(z *zone, now time.Time) {
	m := z.match
	if now.Sub(m.lastBeat) < time.Second {
		return
	}
	m.lastBeat = now
	w.broadcastMatch(z, now)
}

// teamSpawns resolves the authored spawn candidates for a team with arena fallback.
func (z *zone) teamSpawns(team string) []combat.Point {
	if spawns := z.cfg.Match.TeamSpawns[team]; len(spawns) > 0 {
		return spawns
	}
	if z.cfg.Training != nil && z.cfg.Training.Rules != nil {
		return z.cfg.Training.Rules.Arena.Spawns
	}
	return nil
}
