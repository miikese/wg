// Package world owns authoritative zones, movement, interest, and the shared clock.
package world

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/project-mission/project-mission/server/internal/combat"
	"github.com/project-mission/project-mission/server/internal/houses"
	"github.com/project-mission/project-mission/server/internal/locomotion"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

// Bounds constrain every server-owned entity position.
type Bounds struct {
	Min protocol.Vector `json:"min"`
	Max protocol.Vector `json:"max"`
}

// ZoneConfig defines a zone entirely through content.
type ZoneConfig struct {
	Climbing          *ClimbingConfig            `json:"climbing,omitempty"`
	Movement          *locomotion.TacticalConfig `json:"movement,omitempty"`
	Training          *combat.Config             `json:"training,omitempty"`
	Match             *MatchConfig               `json:"match,omitempty"`
	Jump              locomotion.JumpConfig      `json:"jump,omitempty"`
	BuildingIDs       []string                   `json:"building_ids,omitempty"`
	Buildings         []Building                 `json:"buildings,omitempty"`
	Colliders         []Collider                 `json:"colliders,omitempty"`
	Roads             []Road                     `json:"roads,omitempty"`
	InteractionPoints []houses.Point             `json:"interaction_points,omitempty"`
	PlayerRadius      float64                    `json:"player_radius,omitempty"`
	CollisionCellSize float64                    `json:"collision_cell_size,omitempty"`
	ClothingStores    []houses.Point             `json:"clothing_stores,omitempty"`
	ID                string                     `json:"id"`
	Bounds            Bounds                     `json:"bounds"`
	Spawn             protocol.Vector            `json:"spawn"`
	Speed             float64                    `json:"speed"`
	CellSize          float64                    `json:"cell_size"`
	InterestRadius    float64                    `json:"interest_radius"`
	SnapshotHz        int                        `json:"snapshot_hz"`
	MaxPlayers        int                        `json:"max_players"`
}

// ClockConfig gives ordered fractions for time-of-day transitions.
type ClockConfig struct {
	Dawn  float64 `json:"dawn"`
	Day   float64 `json:"day"`
	Dusk  float64 `json:"dusk"`
	Night float64 `json:"night"`
}

// Content is the validated realtime world definition.
type Content struct {
	Zones []ZoneConfig `json:"zones"`
	Clock ClockConfig  `json:"clock"`
}

// LoadContent reads a strict world content file.
func LoadContent(path string) (Content, error) {
	f, err := os.Open(path) // #nosec G304 -- Path is operator configuration, never client input.
	if err != nil {
		return Content{}, fmt.Errorf("open world content: %w", err)
	}
	defer func() { _ = f.Close() }()
	var c Content
	d := json.NewDecoder(io.LimitReader(f, 1<<20))
	d.DisallowUnknownFields()
	if err := d.Decode(&c); err != nil {
		return c, fmt.Errorf("decode world content: %w", err)
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return c, fmt.Errorf("world content has trailing data")
	}
	if err := c.loadBuildings(filepath.Dir(path)); err != nil {
		return c, err
	}
	return c, c.Validate()
}

// Validate rejects unsafe or ambiguous world definitions.
func (c Content) Validate() error {
	if len(c.Zones) == 0 || len(c.Zones) > 64 {
		return fmt.Errorf("world requires 1–64 zones")
	}
	seen := make(map[string]bool)
	for _, z := range c.Zones {
		if err := z.Climbing.validate(); err != nil {
			return err
		}
		if err := z.Training.Validate(); err != nil {
			return fmt.Errorf("zone %q: %w", z.ID, err)
		}
		if err := z.Match.validate(z); err != nil {
			return fmt.Errorf("zone %q: %w", z.ID, err)
		}
		if err := z.Movement.Validate(); err != nil {
			return fmt.Errorf("zone %q: %w", z.ID, err)
		}
		if err := z.Jump.Validate(); err != nil {
			return fmt.Errorf("zone %q: %w", z.ID, err)
		}
		if err := z.validateBuildings(); err != nil {
			return err
		}
		for _, v := range []float64{z.Bounds.Min.X, z.Bounds.Min.Z, z.Bounds.Max.X, z.Bounds.Max.Z, z.Spawn.X, z.Spawn.Z, z.Speed, z.CellSize, z.InterestRadius} {
			if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 1e6 {
				return fmt.Errorf("zone %q has invalid numeric content", z.ID)
			}
		}
		if strings.HasPrefix(z.ID, "house:") || z.ID == "" || len(z.ID) > 64 || seen[z.ID] || z.Bounds.Min.X >= z.Bounds.Max.X || z.Bounds.Min.Z >= z.Bounds.Max.Z || z.Speed <= 0 || z.CellSize <= 0 || z.InterestRadius <= 0 || z.InterestRadius/z.CellSize > 16 || z.MaxPlayers < 1 || z.MaxPlayers > 10000 || !z.contains(z.Spawn) {
			return fmt.Errorf("invalid zone %q", z.ID)
		}
		if z.SnapshotHz < 1 || z.SnapshotHz > 20 || 20%z.SnapshotHz != 0 {
			return fmt.Errorf("zone %q snapshot_hz must divide 20", z.ID)
		}
		for _, store := range z.ClothingStores {
			if math.IsNaN(store.Radius) || math.IsInf(store.Radius, 0) || store.Radius <= 0 || store.Radius > 100 || !z.contains(store.Position) {
				return fmt.Errorf("invalid clothing store in %q", z.ID)
			}
		}
		seen[z.ID] = true
		if err := z.validateClimbable(); err != nil {
			return err
		}
		if err := z.validateCollision(); err != nil {
			return err
		}
		if err := z.validateInteriors(); err != nil {
			return err
		}
		if err := z.validateTraversal(); err != nil {
			return err
		}
	}
	cc := c.Clock
	if !(0 < cc.Dawn && cc.Dawn < cc.Day && cc.Day < cc.Dusk && cc.Dusk < cc.Night && cc.Night < 1) {
		return fmt.Errorf("clock transitions must be ordered within (0,1)")
	}
	return nil
}

func (z ZoneConfig) contains(v protocol.Vector) bool {
	return v.X >= z.Bounds.Min.X && v.X <= z.Bounds.Max.X && v.Z >= z.Bounds.Min.Z && v.Z <= z.Bounds.Max.Z
}
