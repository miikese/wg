// Package missions runs authoritative, data-driven mission instances.
package missions

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/project-mission/project-mission/server/internal/combat"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/project-mission/project-mission/server/internal/locomotion"
	"github.com/project-mission/project-mission/server/internal/protocol"
	"github.com/project-mission/project-mission/server/internal/world"
)

// Definition is the immutable mission graph and simulation configuration.
type Definition struct {
	Guards         []GuardDefinition    `json:"guards,omitempty"`
	Civilians      []CivilianDefinition `json:"civilians,omitempty"`
	Group          *GroupRules          `json:"group,omitempty"`
	Partner        *PartnerRules        `json:"partner,omitempty"`
	ID             string               `json:"id"`
	Title          string               `json:"title"`
	Type           string               `json:"type"`
	MinPlayers     int                  `json:"min_players"`
	MaxPlayers     int                  `json:"max_players"`
	MinLevel       int                  `json:"min_level"`
	TimeOfDay      []string             `json:"time_of_day"`
	Roles          []string             `json:"roles"`
	BriefingMS     int                  `json:"briefing_ms"`
	CleanupMS      int                  `json:"cleanup_ms"`
	Zone           Zone                 `json:"zone"`
	Steps          []Step               `json:"steps"`
	Rewards        Rewards              `json:"rewards"`
	FailConditions FailConditions       `json:"fail_conditions"`
}

// CivilianDefinition is a live, server-owned non-combat NPC: it patrols its
// route and flees when gunfire or a hostile is perceived, but never fires.
type CivilianDefinition struct {
	ID         string             `json:"id"`
	Name       string             `json:"name"`
	Position   protocol.Vector    `json:"position"`
	Speed      float64            `json:"speed"`
	Profile    string             `json:"profile,omitempty"`    // ai difficulty id; "normal" when empty
	Route      []protocol.Vector  `json:"route,omitempty"`      // optional patrol waypoints
	Appearance *protocol.Appearance `json:"appearance,omitempty"` // server-authored NPC skin
}

// Zone declares private instance geometry and movement speed.
type Zone struct {
	Training  *combat.Config             `json:"training,omitempty"`
	Colliders []world.Collider           `json:"colliders,omitempty"`
	Movement  *locomotion.TacticalConfig `json:"movement,omitempty"`
	Jump      locomotion.JumpConfig      `json:"jump,omitempty"`
	Bounds    world.Bounds               `json:"bounds"`
	Spawn     protocol.Vector            `json:"spawn"`
	Speed     float64                    `json:"speed"`
}

// Step is a dependency-gated reach or proximity-validated interaction.
type Step struct {
	Targets        []string        `json:"targets,omitempty"`
	Stage          string          `json:"stage,omitempty"`
	SupportStep    string          `json:"support_step,omitempty"`
	Both           bool            `json:"both,omitempty"`
	DownOnComplete bool            `json:"down_on_complete,omitempty"`
	ID             string          `json:"id"`
	Title          string          `json:"title"`
	Kind           string          `json:"kind"`
	Dependencies   []string        `json:"dependencies"`
	Roles          []string        `json:"roles"`
	Position       protocol.Vector `json:"position"`
	Radius         float64         `json:"radius"`
}

// PartnerRules declares pairing, revive, and teamwork mechanics for two roles.
type PartnerRules struct {
	MatchWaitMS      int     `json:"match_wait_ms"`
	ReviveRadius     float64 `json:"revive_radius"`
	DownedTimeoutMS  int     `json:"downed_timeout_ms"`
	TeamworkRadius   float64 `json:"teamwork_radius"`
	TeamworkFraction float64 `json:"teamwork_fraction"`
	BonusXP          int64   `json:"bonus_xp"`
	BonusCoins       int64   `json:"bonus_coins"`
}

// Rewards declares guaranteed, server-only rewards for this run.
type Rewards struct {
	XP        int64    `json:"xp"`
	Coins     int64    `json:"coins"`
	ItemDrops []string `json:"item_drops"`
}

// FailConditions bounds lobby, gameplay, and disconnection lifetimes.
type FailConditions struct {
	TimeLimitMS       int `json:"time_limit_ms"`
	LobbyTimeoutMS    int `json:"lobby_timeout_ms"`
	DisconnectGraceMS int `json:"disconnect_grace_ms"`
}

func contains(b world.Bounds, p protocol.Vector) bool {
	return !math.IsNaN(p.X) && !math.IsNaN(p.Z) && p.X >= b.Min.X && p.X <= b.Max.X && p.Z >= b.Min.Z && p.Z <= b.Max.Z
}

// Validate rejects unsupported mechanics, unsafe numbers, and cyclic graphs.
func (d Definition) Validate() error {
	if err := validateGuards(d); err != nil {
		return err
	}
	if err := validateCivilians(d); err != nil {
		return err
	}
	if err := d.Zone.Movement.Validate(); err != nil {
		return err
	}
	if err := d.Zone.Jump.Validate(); err != nil {
		return err
	}
	key := regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	if !key.MatchString(d.ID) || d.Title == "" || len(d.Title) > 128 || d.MinLevel < 1 || d.MinLevel > 10000 {
		return errors.New("invalid mission identity or level")
	}
	switch d.Type {
	case "solo":
		if d.MinPlayers != 1 || d.MaxPlayers != 1 {
			return errors.New("solo requires one player")
		}
	case "partner":
		if d.MinPlayers != 2 || d.MaxPlayers != 2 {
			return errors.New("partner requires two players")
		}
	case "group":
		if d.MinPlayers < 8 || d.MaxPlayers > 20 || d.MinPlayers > d.MaxPlayers {
			return errors.New("invalid group size")
		}
	default:
		return errors.New("invalid mission type")
	}
	if len(d.TimeOfDay) == 0 || len(d.TimeOfDay) > 4 || len(d.Roles) == 0 || len(d.Roles) > 20 || d.Type == "solo" && len(d.Roles) != 1 {
		return errors.New("invalid phases or roles")
	}
	seen := map[string]bool{}
	for _, phase := range d.TimeOfDay {
		if !slices.Contains([]string{"dawn", "day", "dusk", "night"}, phase) || seen[phase] {
			return errors.New("invalid phase")
		}
		seen[phase] = true
	}
	seen = map[string]bool{}
	for _, role := range d.Roles {
		if !key.MatchString(role) || seen[role] {
			return errors.New("invalid role")
		}
		seen[role] = true
	}
	b := d.Zone.Bounds
	for _, v := range []float64{b.Min.X, b.Max.X, b.Min.Z, b.Max.Z, d.Zone.Speed} {
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 10000 {
			return errors.New("invalid geometry")
		}
	}
	if b.Min.X >= b.Max.X || b.Min.Z >= b.Max.Z || !contains(b, d.Zone.Spawn) || d.Zone.Speed <= 0 || d.Zone.Speed > 20 {
		return errors.New("invalid zone")
	}
	f := d.FailConditions
	if d.BriefingMS < 50 || d.BriefingMS > 60000 || d.CleanupMS < 100 || d.CleanupMS > 300000 || f.TimeLimitMS < 100 || f.TimeLimitMS > 3600000 || f.LobbyTimeoutMS < 100 || f.LobbyTimeoutMS > 300000 || f.DisconnectGraceMS < 100 || f.DisconnectGraceMS > 300000 {
		return errors.New("invalid timers")
	}
	if d.Rewards.XP < 0 || d.Rewards.XP > 1000000000 || d.Rewards.Coins < 0 || d.Rewards.Coins > 1000000000 || len(d.Rewards.ItemDrops) > 30 {
		return errors.New("invalid rewards")
	}
	seen = map[string]bool{}
	for _, item := range d.Rewards.ItemDrops {
		if !key.MatchString(item) || seen[item] {
			return errors.New("invalid drop")
		}
		seen[item] = true
	}
	if len(d.Steps) == 0 || len(d.Steps) > 64 {
		return errors.New("invalid step count")
	}
	steps := map[string]Step{}
	for _, s := range d.Steps {
		if !key.MatchString(s.ID) || s.Title == "" || len(s.Title) > 128 || steps[s.ID].ID != "" || !slices.Contains([]string{"reach", "interact", "hold", "eliminate"}, s.Kind) || s.Kind == "eliminate" && d.Zone.Training == nil || !contains(b, s.Position) || math.IsNaN(s.Radius) || s.Radius <= 0 || s.Radius > 20 || len(s.Roles) == 0 || len(s.Dependencies) > 64 {
			return errors.New("invalid step")
		}
		unique := map[string]bool{}
		for _, role := range s.Roles {
			if !slices.Contains(d.Roles, role) || unique[role] {
				return errors.New("unknown or duplicate role")
			}
			unique[role] = true
		}
		steps[s.ID] = s
	}
	colors := map[string]int{}
	var visit func(string) bool
	visit = func(id string) bool {
		if colors[id] == 1 {
			return false
		}
		if colors[id] == 2 {
			return true
		}
		s, ok := steps[id]
		if !ok {
			return false
		}
		colors[id] = 1
		unique := map[string]bool{}
		for _, dep := range s.Dependencies {
			if unique[dep] || !visit(dep) {
				return false
			}
			unique[dep] = true
		}
		colors[id] = 2
		return true
	}
	for id := range steps {
		if !visit(id) {
			return errors.New("cyclic, missing, or duplicate dependencies")
		}
	}
	if d.Partner != nil {
		p := d.Partner
		if d.Type != "partner" || len(d.Roles) != 2 || p.MatchWaitMS != 30000 || p.DownedTimeoutMS < 100 || p.DownedTimeoutMS > 300000 || !finiteRange(p.ReviveRadius, .1, 20) || !finiteRange(p.TeamworkRadius, .1, 100) || !finiteRange(p.TeamworkFraction, .01, 1) || p.BonusXP < 0 || p.BonusXP > 1000000000 || p.BonusCoins < 0 || p.BonusCoins > 1000000000 {
			return errors.New("invalid partner rules")
		}
	}
	for _, step := range d.Steps {
		if step.SupportStep != "" || step.Both || step.DownOnComplete {
			if d.Partner == nil {
				return errors.New("partner mechanic without rules")
			}
			if step.SupportStep != "" {
				support, ok := steps[step.SupportStep]
				if !ok || !slices.Contains(step.Dependencies, support.ID) || len(support.Roles) != 1 || len(step.Roles) != 1 || support.Roles[0] == step.Roles[0] {
					return errors.New("invalid support objective")
				}
			}
			if step.Both && len(step.Roles) != 2 {
				return errors.New("joint objective requires both roles")
			}
		}
	}
	return d.validateGroup()
}
func finiteRange(v, low, high float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= low && v <= high
}

// validateCivilians rejects unsafe or contradictory population content. Figure
// NPCs are additive: a mission may ship civilians with or without a combat
// training block (a stealth/delivery zone can be strictly civilian).
func validateCivilians(d Definition) error {
	if d.Type != "solo" {
		return nil // civilians are authored for solo missions only today
	}
	if len(d.Civilians) > 40 {
		return errors.New("too many mission civilians")
	}
	ids := map[string]bool{}
	for _, c := range d.Civilians {
		if c.ID == "" || len(c.ID) > 64 || ids[c.ID] || c.Name == "" || len(c.Name) > 80 || !contains(d.Zone.Bounds, c.Position) || !finiteRange(c.Speed, .1, 5) || (c.Profile != "" && len(c.Profile) > 32) {
			return errors.New("invalid mission civilian")
		}
		if err := validateGuardAppearance(c.Appearance); err != nil {
			return fmt.Errorf("civilian %s: %w", c.ID, err)
		}
		seenRoute := map[string]bool{}
		for n, wp := range c.Route {
			key := fmt.Sprintf("%.3f,%.3f", wp.X, wp.Z)
			if len(c.Route) > 32 || !contains(d.Zone.Bounds, wp) || seenRoute[key] {
				return fmt.Errorf("invalid mission civilian patrol waypoint %d", n)
			}
			seenRoute[key] = true
		}
		ids[c.ID] = true
	}
	// Non-combat NPCs must never be elimination targets: killing civilians is
	// not a mission objective and would conflict with the server's complete().
	for _, s := range d.Steps {
		if s.Kind != "eliminate" {
			continue
		}
		for _, id := range s.Targets {
			if ids[id] {
				return errors.New("elimination target is a civilian")
			}
		}
	}
	return nil
}

// Load strictly reads every JSON definition in an operator-selected directory.
func Load(dir string) ([]Definition, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, errors.New("empty mission catalog")
	}
	definitions := make([]Definition, 0, len(paths))
	ids := map[string]bool{}
	for _, path := range paths {
		data, err := os.ReadFile(path) //nolint:gosec // Enumerated beneath the trusted operator-configured content directory.
		if err != nil {
			return nil, err
		}
		var d Definition
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&d); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
			return nil, errors.New("trailing mission JSON")
		}
		if err := d.Validate(); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if ids[d.ID] {
			return nil, errors.New("duplicate mission ID")
		}
		ids[d.ID] = true
		definitions = append(definitions, d)
	}
	return definitions, nil
}
