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
	Pickups        []Pickup             `json:"pickups,omitempty"`
	Dialogue       []DialogueLine       `json:"dialogue,omitempty"`
	Bonuses        *BonusRules          `json:"bonuses,omitempty"`
	Group          *GroupRules          `json:"group,omitempty"`
	Partner        *PartnerRules        `json:"partner,omitempty"`
	Alarm          *Alarm               `json:"alarm,omitempty"`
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

// Alarm declares the police-response rules for a heist or hostile mission.
// It is entirely content-driven: when a guard raises the alarm (a guard is
// defeated while the alarm is armed, or a named step completes), police units
// spawn at the entry points after the response delay and converge on the
// player's last known position. Clients never influence any of these values.
type Alarm struct {
	// Trigger arms the alarm. "step" arms it when the named step completes and
	// keeps it armed for the rest of the run; "guard_defeated" is armed by the
	// first guard loss and stays armed. Empty means the alarm never auto-arms
	// (callers may still arm it programmatically).
	Trigger    string               `json:"trigger,omitempty"`
	StepID     string               `json:"step_id,omitempty"`
	ResponseMS int                  `json:"response_ms,omitempty"` // delay before the first unit
	MaxUnits   int                  `json:"max_units,omitempty"`   // cap on total spawned police
	IntervalMS int                  `json:"interval_ms,omitempty"` // between reinforcements
	Profile    string               `json:"profile,omitempty"`     // ai difficulty id; "police" when empty
	Weapon     string               `json:"weapon,omitempty"`      // weapon id from zone.training.weapons
	Health     int                  `json:"health,omitempty"`      // per-unit health; zone default when 0
	Damage     int                  `json:"damage,omitempty"`      // per-unit damage
	Range      int                  `json:"range,omitempty"`       // per-unit range; 0 keeps zone guard default
	Speed      int                  `json:"speed,omitempty"`       // per-unit speed; 0 keeps zone guard default
	Engage     int                  `json:"engage,omitempty"`      // per-unit engage distance; 0 keeps zone default
	Entries    []protocol.Vector    `json:"entries"`               // spawn points, usually on the zone edge
	Appearance *protocol.Appearance `json:"appearance,omitempty"`
}

// CivilianDefinition is a live, server-owned non-combat NPC: it patrols its
// route and flees when gunfire or a hostile is perceived, but never fires.
type CivilianDefinition struct {
	ID         string               `json:"id"`
	Name       string               `json:"name"`
	Position   protocol.Vector      `json:"position"`
	Speed      float64              `json:"speed"`
	Profile    string               `json:"profile,omitempty"`    // ai difficulty id; "normal" when empty
	Route      []protocol.Vector    `json:"route,omitempty"`      // optional patrol waypoints
	Appearance *protocol.Appearance `json:"appearance,omitempty"` // server-authored NPC skin
}

// Pickup is a server-owned, in-world object the player can grab with the
// interact intent while standing within its radius. It is granted only on a
// server-authoritative interact admission, exactly like a mission step, and
// is never claimed from a client. After collection it is removed from the
// published population so it cannot be taken twice.
type Pickup struct {
	ID         string          `json:"id"`
	Title      string          `json:"title,omitempty"`
	Position   protocol.Vector `json:"position"`
	Radius     float64         `json:"radius"`
	Weapon     string          `json:"weapon,omitempty"`     // zone.training weapon id granted into the loadout
	ItemID     string          `json:"item_id,omitempty"`    // wardrobe/cosmetic item id granted as a reward
	Consumable bool            `json:"consumable,omitempty"` // future throwable/consumable flag
}

// DialogueLine is a step-triggered chatter line shown in the mission HUD text
// feed. The server owns the timing (which step, and only once); clients only
// render the text. It carries no gameplay state.
type DialogueLine struct {
	StepID  string `json:"step_id"`
	Speaker string `json:"speaker,omitempty"` // display name; empty = narrator
	Text    string `json:"text"`
}

// BonusRules declares optional clean-run bonuses for a solo mission. Each is
// an additive XP/coin grant applied at settlement only when its condition held
// for the whole run. No client ever claims these.
type BonusRules struct {
	NoAlarm  BonusGrant `json:"no_alarm,omitempty"`  // earned only when the alarm never armed
	NoDamage BonusGrant `json:"no_damage,omitempty"` // player never lost health below max
	NoKill   BonusGrant `json:"no_kill,omitempty"`   // no guard was defeated (pure stealth)
}

// BonusGrant is one additive grant for a satisfied bonus condition.
type BonusGrant struct {
	XP    int64 `json:"xp"`
	Coins int64 `json:"coins"`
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
	if err := validatePickups(d); err != nil {
		return err
	}
	if err := validateDialogue(d); err != nil {
		return err
	}
	if err := validateBonuses(d); err != nil {
		return err
	}
	if err := validateAlarm(d); err != nil {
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

// validatePickups rejects unsafe in-world objects. A pickup weapon must exist
// in the zone training block; pickup ids must be unique and short and their
// circles bounded by the zone. Item grants mirror the reward catalog key rules.
func validatePickups(d Definition) error {
	if len(d.Pickups) > 24 {
		return errors.New("too many mission pickups")
	}
	key := regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	seen := map[string]bool{}
	for _, p := range d.Pickups {
		if !key.MatchString(p.ID) || seen[p.ID] || p.Title == "" || len(p.Title) > 128 || !contains(d.Zone.Bounds, p.Position) || !finiteRange(p.Radius, .1, 8) {
			return errors.New("invalid mission pickup")
		}
		if p.Weapon != "" && d.Zone.Training != nil {
			if _, _, err := d.Zone.Training.Resolve(combat.Loadout{Weapon: p.Weapon}); err != nil {
				return err
			}
		}
		if p.ItemID != "" && !key.MatchString(p.ItemID) {
			return errors.New("invalid pickup item grant")
		}
		seen[p.ID] = true
	}
	return nil
}

// validateDialogue rejects chatter lines that reference unknown steps, so a
// typo cannot produce dialogue that is never shown (or shown at the wrong time).
func validateDialogue(d Definition) error {
	if len(d.Dialogue) > 64 {
		return errors.New("too many mission dialogue lines")
	}
	steps := map[string]bool{}
	for _, s := range d.Steps {
		steps[s.ID] = true
	}
	seen := map[string]bool{}
	for _, line := range d.Dialogue {
		key := line.StepID + "\x00" + line.Speaker + "\x00" + line.Text
		if !steps[line.StepID] || line.Text == "" || len(line.Text) > 256 || len(line.Speaker) > 64 || seen[key] {
			return errors.New("invalid mission dialogue line")
		}
		seen[key] = true
	}
	return nil
}

// validateBonuses rejects unsafe clean-run reward grants: XP/coins are bounded
// like all other rewards and a "no alarm" bonus is only meaningful when the
// mission can actually alarm (a heist-style escalation exists or a guard can
// be defeated).
func validateBonuses(d Definition) error {
	if d.Bonuses == nil {
		return nil
	}
	for name, g := range map[string]BonusGrant{"no_alarm": d.Bonuses.NoAlarm, "no_damage": d.Bonuses.NoDamage, "no_kill": d.Bonuses.NoKill} {
		if g.XP < 0 || g.XP > 1000000000 || g.Coins < 0 || g.Coins > 1000000000 {
			return fmt.Errorf("invalid %s bonus grant", name)
		}
	}
	if (d.Bonuses.NoAlarm.XP > 0 || d.Bonuses.NoAlarm.Coins > 0) && d.Alarm == nil && len(d.Guards) == 0 {
		return errors.New("no_alarm bonus without any alarm source")
	}
	return nil
}

// validateAlarm rejects unsafe or ambiguous police-response rules. An alarm
// only makes sense on a mission with combat content (guards or a training
// block the police can fight through), and every bound is validated so a typo
// fails startup instead of producing a flood of overpowered units.
func validateAlarm(d Definition) error {
	a := d.Alarm
	if a == nil {
		return nil
	}
	if d.Zone.Training == nil || d.Zone.Training.Rules == nil {
		return errors.New("alarm requires mission combat content")
	}
	if a.MaxUnits < 1 || a.MaxUnits > 12 {
		return errors.New("alarm max_units must be 1-12")
	}
	if a.ResponseMS < 0 || a.ResponseMS > 60000 || a.IntervalMS < 100 || a.IntervalMS > 30000 {
		return errors.New("alarm response/interval out of range")
	}
	switch a.Trigger {
	case "", "guard_defeated", "step":
	default:
		return errors.New("alarm trigger must be guard_defeated or step")
	}
	if a.Trigger == "step" {
		found := false
		for _, s := range d.Steps {
			if s.ID == a.StepID {
				found = true
				break
			}
		}
		if !found {
			return errors.New("alarm step_id does not exist")
		}
	}
	if len(a.Entries) < 1 || len(a.Entries) > 16 {
		return errors.New("alarm needs 1-16 spawn entries")
	}
	for _, e := range a.Entries {
		if !contains(d.Zone.Bounds, e) {
			return errors.New("alarm entry outside zone bounds")
		}
	}
	if a.Weapon != "" {
		if _, _, err := d.Zone.Training.Resolve(combat.Loadout{Weapon: a.Weapon}); err != nil {
			return err
		}
	}
	if a.Profile != "" && len(a.Profile) > 32 {
		return errors.New("invalid alarm profile")
	}
	for _, v := range []int{a.Health, a.Damage} {
		if v < 0 || v > 1000 {
			return errors.New("invalid alarm unit stats")
		}
	}
	if err := validateGuardAppearance(a.Appearance); err != nil {
		return fmt.Errorf("alarm appearance: %w", err)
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
