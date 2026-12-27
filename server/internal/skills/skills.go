// Package skills owns the player progression and skill tree
// (docs/skills-design.md). It is server-authoritative and content-driven: XP
// is only granted by server-validated actions, levels are derived from XP,
// and unlocked ranks apply bounded, additive effects to combat and movement
// stats. Clients never assert XP, levels, or skill ownership.
package skills

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
)

// Category is a top-level skill tree branch.
type Category string

// Category constants match content/skills.json.
const (
	CategoryCombat   Category = "combat"
	CategoryMobility Category = "mobility"
	CategoryUtility  Category = "utility"
)

// ValidCategory reports whether c is a known skill branch.
func ValidCategory(c Category) bool {
	switch c {
	case CategoryCombat, CategoryMobility, CategoryUtility:
		return true
	}
	return false
}

// Skill is a content-defined, repeatable upgrade with a bounded rank.
type Skill struct {
	ID          string   `json:"id"`
	Category    Category `json:"category"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	MaxLevel    int      `json:"max_level"`
	UnlockLevel int      `json:"unlock_level"`
	Effect      string   `json:"effect"`
	PerLevel    float64  `json:"per_level"`
}

// Effect identifies which gameplay stat a skill rank modifies. The set is
// closed so content can never invent stats the sim does not understand.
type Effect string

// Effect const values name the closed set of skill effects.
const (
	EffectAimSpread    Effect = "aim_spread_multiplier"
	EffectSwitchReload Effect = "switch_reload_multiplier"
	EffectMaxHealth    Effect = "max_health_add"
	EffectSpeed        Effect = "speed_multiplier"
	EffectStaminaMax   Effect = "stamina_max_add"
	EffectNoise        Effect = "noise_multiplier"
	EffectCoinMult     Effect = "coin_multiplier"
	EffectRegen        Effect = "regen_multiplier"
	EffectHeatDecay    Effect = "heat_decay_multiplier"
)

// ValidEffect reports whether e is a known effect name.
func ValidEffect(e Effect) bool {
	switch e {
	case EffectAimSpread, EffectSwitchReload, EffectMaxHealth, EffectSpeed,
		EffectStaminaMax, EffectNoise, EffectCoinMult, EffectRegen, EffectHeatDecay:
		return true
	}
	return false
}

// Tree is the immutable, validated skill catalog loaded once per process.
type Tree struct {
	Categories []Category
	Skills     []Skill
	byID       map[string]*Skill
}

// Skill returns the catalog entry for id, or nil.
func (t *Tree) Skill(id string) *Skill { return t.byID[id] }

// MaxLevel returns the rank cap for a skill, or 0 if unknown.
func (t *Tree) MaxLevel(id string) int {
	if s := t.byID[id]; s != nil {
		return s.MaxLevel
	}
	return 0
}

// LoadTree strictly validates content/skills.json and returns an immutable catalog.
func LoadTree(path string) (*Tree, error) {
	data, err := os.ReadFile(path) //nolint:gosec // Trusted operator configuration, never client input.
	if err != nil {
		return nil, err
	}
	var raw struct {
		Categories []string `json:"categories"`
		Skills     []Skill  `json:"skills"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&raw); err != nil {
		return nil, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("trailing skills JSON")
	}
	if len(raw.Categories) == 0 || len(raw.Skills) == 0 {
		return nil, fmt.Errorf("skills catalog must define categories and skills")
	}
	key := regexp.MustCompile(`^[a-z0-9][a-z0-9_]{0,63}$`)
	cats := map[Category]bool{}
	for _, c := range raw.Categories {
		cat := Category(c)
		if !ValidCategory(cat) {
			return nil, fmt.Errorf("unknown skill category %q", c)
		}
		cats[cat] = true
	}
	ids := map[string]bool{}
	for i := range raw.Skills {
		s := &raw.Skills[i]
		if !key.MatchString(s.ID) || ids[s.ID] || s.Name == "" || len(s.Name) > 64 {
			return nil, fmt.Errorf("invalid or duplicate skill %q", s.ID)
		}
		if !cats[s.Category] {
			return nil, fmt.Errorf("skill %q references unknown category %q", s.ID, s.Category)
		}
		if s.MaxLevel < 1 || s.MaxLevel > 20 || s.UnlockLevel < 1 || s.UnlockLevel > 20 {
			return nil, fmt.Errorf("skill %q has invalid level bounds", s.ID)
		}
		if !ValidEffect(Effect(s.Effect)) {
			return nil, fmt.Errorf("skill %q has unknown effect %q", s.ID, s.Effect)
		}
		switch Effect(s.Effect) {
		case EffectMaxHealth, EffectStaminaMax:
			// Additive stats: per level is a flat point value.
			if s.PerLevel <= 0 || s.PerLevel > 200 {
				return nil, fmt.Errorf("skill %q has invalid per-level value %v", s.ID, s.PerLevel)
			}
		case EffectAimSpread, EffectSwitchReload, EffectSpeed, EffectNoise,
			EffectCoinMult, EffectRegen, EffectHeatDecay:
			// Multiplier effects: per level is a fractional change, bounded.
			if s.PerLevel <= 0 || s.PerLevel > 0.5 {
				return nil, fmt.Errorf("skill %q has invalid per-level value %v", s.ID, s.PerLevel)
			}
		}
		ids[s.ID] = true
	}
	t := &Tree{Categories: make([]Category, 0, len(raw.Categories)), Skills: raw.Skills, byID: map[string]*Skill{}}
	for _, c := range raw.Categories {
		t.Categories = append(t.Categories, Category(c))
	}
	for i := range t.Skills {
		t.byID[t.Skills[i].ID] = &t.Skills[i]
	}
	return t, nil
}

// Progression is one account's unlocked skill tree. Zero-value is "new player".
type Progression struct {
	AccountID string
	XP        int64
	Level     int
	Ranks     map[string]int // skill id -> purchased rank
	Spent     map[string]int // player level -> cumulative points spent at that level
}

// xpForLevels defines the XP curve: cumulative XP needed to reach a level.
// Level 1 requires 0 XP; each further level needs 120 more than the last.
func xpNeeded(level int) int64 {
	if level <= 1 {
		return 0
	}
	return int64(120) * int64(level-1) * int64(level) / 2
}

// LevelFromXP derives the player level from cumulative XP.
func LevelFromXP(xp int64) int {
	level := 1
	for xpNeeded(level+1) <= xp && level < 100 {
		level++
	}
	return level
}

// PointsAvailable returns skill points not yet spent: one per level.
func (p *Progression) PointsAvailable() int {
	spent := 0
	for _, v := range p.Spent {
		spent += v
	}
	return p.Level - spent
}

// ApplyXP adds validated XP, recomputes level, and returns the new level.
func (p *Progression) ApplyXP(amount int64) int {
	if amount < 0 {
		return p.Level
	}
	p.XP += amount
	p.Level = LevelFromXP(p.XP)
	return p.Level
}

// CanRank reports whether the account can purchase rank r+1 of skill id.
func (p *Progression) CanRank(id string, t *Tree) (bool, error) {
	s := t.Skill(id)
	if s == nil {
		return false, fmt.Errorf("unknown skill %q", id)
	}
	next := p.Ranks[id] + 1
	if next > s.MaxLevel {
		return false, fmt.Errorf("%s is max rank", id)
	}
	if p.Level < s.UnlockLevel {
		return false, fmt.Errorf("%s unlocks at level %d", id, s.UnlockLevel)
	}
	if p.PointsAvailable() < 1 {
		return false, fmt.Errorf("no skill points available")
	}
	return true, nil
}

// RankUp purchases one rank of skill id, consuming a skill point.
func (p *Progression) RankUp(id string, t *Tree) error {
	ok, err := p.CanRank(id, t)
	if err != nil || !ok {
		return err
	}
	if p.Ranks == nil {
		p.Ranks = map[string]int{}
	}
	if p.Spent == nil {
		p.Spent = map[string]int{}
	}
	p.Ranks[id]++
	p.Spent["total"]++
	return nil
}

// EffectValue returns the total multiplier/added value a rank applies to an
// effect, or 0 when the skill's effect does not match e. Multipliers are
// 1 + per_level*rank; additive stats (health/stamina) are per_level*rank.
func (t *Tree) EffectValue(e Effect, p *Progression) float64 {
	var total float64
	for id, rank := range p.Ranks {
		s := t.byID[id]
		if s == nil || Effect(s.Effect) != e || rank <= 0 {
			continue
		}
		if e == EffectMaxHealth || e == EffectStaminaMax {
			total += s.PerLevel * float64(rank)
			continue
		}
		total += s.PerLevel * float64(rank)
	}
	switch e {
	case EffectAimSpread, EffectSwitchReload, EffectNoise, EffectHeatDecay:
		// These are penalties; clamp so a rank can never go to 0.
		if v := 1 - total; v < 0.35 {
			return 0.35
		}
		return 1 - total
	case EffectSpeed, EffectCoinMult, EffectRegen:
		return 1 + total
	case EffectMaxHealth, EffectStaminaMax:
		return total
	}
	return 0
}

// Note: persistence (PostgreSQL) is owned by the caller/account layer, which
// maps Progression to rows. skills stays free of database imports so it is
// unit-testable in isolation and has no side effects beyond validated math.
