// Package spawner defines content-driven AI populations and validates them at
// load (docs/ai-design.md §10). A population is a list of spawn definitions;
// the host (a world zone) turns each into a live agent and owns its lifecycle.
// The package never touches protocol or combat internals, so it stays clean to
// author content against and to unit test.
package spawner

import (
	"fmt"

	"github.com/project-mission/project-mission/server/internal/ai/config"
)

// Point is a horizontal position for content authoring.
type Point struct {
	X, Z float64
}

// Spawn is one agent definition inside a zone population.
type Spawn struct {
	ID       string  `json:"id"`
	Kind     string  `json:"kind"`             // "civilian" | "guard"
	Profile  string  `json:"profile"`          // key into the profile set
	Weapon   string  `json:"weapon,omitempty"` // guard weapon id (host resolves stats)
	Position Point   `json:"position"`
	Route    []Point `json:"route,omitempty"` // optional patrol waypoints
	Speed    float64 `json:"speed,omitempty"` // optional profile speed override
}

// Population is a zone's AI content. Profiles may ship inline or fall back to
// the validated defaults in config.Defaults.
type Population struct {
	Profiles []config.Profile `json:"profiles,omitempty"`
	Spawns   []Spawn          `json:"spawns"`
}

// Resolve merges the inline profiles over the built-in defaults and returns a
// profile map keyed by id, or an error when any inline profile is invalid.
func (p Population) Resolve() (map[string]config.Profile, error) {
	profiles := make(map[string]config.Profile, len(config.Defaults)+len(p.Profiles))
	for _, d := range config.Defaults {
		profiles[d.ID] = d
	}
	if err := config.Validate(p.Profiles); err != nil {
		return nil, err
	}
	for _, pr := range p.Profiles {
		profiles[pr.ID] = pr
	}
	return profiles, nil
}

// Validate checks ids, kinds, bounds containment and ranges inside the zone.
// contains receives world-space coordinates, so the same check used for other
// world content applies to AI spawns and patrol routes.
func (p Population) Validate(contains func(x, z float64) bool) error {
	if len(p.Spawns) == 0 || len(p.Spawns) > 256 {
		return fmt.Errorf("ai population needs 1-256 spawns")
	}
	seen := map[string]bool{}
	for _, s := range p.Spawns {
		if s.ID == "" || len(s.ID) > 64 || seen[s.ID] {
			return fmt.Errorf("ai spawn id must be unique and short")
		}
		seen[s.ID] = true
		if s.Kind != "civilian" && s.Kind != "guard" {
			return fmt.Errorf("ai spawn %q has invalid kind %q", s.ID, s.Kind)
		}
		if !contains(s.Position.X, s.Position.Z) {
			return fmt.Errorf("ai spawn %q outside zone bounds", s.ID)
		}
		for i, wp := range s.Route {
			if !contains(wp.X, wp.Z) {
				return fmt.Errorf("ai spawn %q route waypoint %d outside zone bounds", s.ID, i)
			}
		}
		if s.Kind == "guard" && s.Weapon == "" {
			return fmt.Errorf("ai guard %q needs a weapon", s.ID)
		}
		if s.Profile == "" || len(s.Profile) > 32 {
			return fmt.Errorf("ai spawn %q needs a profile id", s.ID)
		}
		if s.Speed < 0 || s.Speed > 12 {
			return fmt.Errorf("ai spawn %q speed out of range (0..12)", s.ID)
		}
	}
	return nil
}
