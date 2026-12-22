// Package config loads AI tunables and difficulty profiles from content.
//
// Per docs/ai-design.md §9 every profile is range-validated at load and lives
// in content JSON, never in code. No profile can grant wall-hacks or perfect
// aim: vision is bounded, accuracy is capped below one and reaction is never
// zero.
package config

import (
	"fmt"
	"time"
)

// Profile tunes one agent archetype. All values are authoritative server
// content; clients never read or influence these numbers.
type Profile struct {
	ID          string        `json:"id"`
	Reaction    time.Duration `json:"reaction_ms"`
	Accuracy    float64       `json:"accuracy"`      // 0..1 effective hit scale
	DamageMult  float64       `json:"damage_mult"`   // applied to weapon damage
	Health      int           `json:"health"`
	VisionRange float64       `json:"vision_range_m"`
	VisionCone  float64       `json:"vision_cone_deg"` // full cone width, degrees
	Hearing     float64       `json:"hearing_range_m"`
	Memory      time.Duration `json:"memory_ms"` // how long a target is remembered
	Speed       float64       `json:"speed"`     // walk/patrol speed in m/s
}

// Defaults is the balanced difficulty set from the AI design doc §9 table.
// A content file may override these; they are the fallback when no profile
// list is shipped with a population.
var Defaults = []Profile{
	{ID: "easy", Reaction: 500 * time.Millisecond, Accuracy: .30, DamageMult: .7, Health: 80, VisionRange: 18, VisionCone: 100, Hearing: 20, Memory: 10 * time.Second, Speed: 3.0},
	{ID: "normal", Reaction: 350 * time.Millisecond, Accuracy: .45, DamageMult: 1.0, Health: 100, VisionRange: 25, VisionCone: 110, Hearing: 28, Memory: 10 * time.Second, Speed: 3.4},
	{ID: "hard", Reaction: 250 * time.Millisecond, Accuracy: .62, DamageMult: 1.1, Health: 120, VisionRange: 32, VisionCone: 120, Hearing: 35, Memory: 12 * time.Second, Speed: 3.8},
	{ID: "veteran", Reaction: 150 * time.Millisecond, Accuracy: .80, DamageMult: 1.25, Health: 150, VisionRange: 40, VisionCone: 130, Hearing: 42, Memory: 12 * time.Second, Speed: 4.2},
}

// Validate rejects out-of-range or duplicated profile values so a typo in
// content fails startup instead of producing an over- or under-powered agent.
func Validate(profiles []Profile) error {
	if len(profiles) == 0 || len(profiles) > 64 {
		return fmt.Errorf("ai needs 1-64 difficulty profiles")
	}
	seen := make(map[string]bool, len(profiles))
	for _, p := range profiles {
		if p.ID == "" || len(p.ID) > 32 || seen[p.ID] {
			return fmt.Errorf("ai profile id must be unique and short")
		}
		if p.Reaction < 50*time.Millisecond || p.Reaction > 2*time.Second {
			return fmt.Errorf("ai profile %q reaction must be 50-2000ms", p.ID)
		}
		if p.Accuracy <= 0 || p.Accuracy >= 1 {
			return fmt.Errorf("ai profile %q accuracy must be in (0,1)", p.ID)
		}
		if p.DamageMult <= 0 || p.DamageMult > 2 {
			return fmt.Errorf("ai profile %q damage_mult must be (0,2]", p.ID)
		}
		if p.Health < 1 || p.Health > 2000 {
			return fmt.Errorf("ai profile %q health must be 1-2000", p.ID)
		}
		if p.VisionRange <= 0 || p.VisionRange > 300 {
			return fmt.Errorf("ai profile %q vision_range must be (0,300]", p.ID)
		}
		if p.VisionCone <= 0 || p.VisionCone >= 360 {
			return fmt.Errorf("ai profile %q vision_cone must be (0,360)", p.ID)
		}
		if p.Hearing <= 0 || p.Hearing > 600 {
			return fmt.Errorf("ai profile %q hearing_range must be (0,600]", p.ID)
		}
		if p.Memory < time.Second || p.Memory > time.Minute {
			return fmt.Errorf("ai profile %q memory must be 1-60s", p.ID)
		}
		if p.Speed <= 0 || p.Speed > 12 {
			return fmt.Errorf("ai profile %q speed must be (0,12] m/s", p.ID)
		}
		seen[p.ID] = true
	}
	return nil
}
