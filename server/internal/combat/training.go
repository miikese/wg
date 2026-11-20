// Package combat implements a server-owned practice range without changing mission rewards.
package combat

import (
	"errors"
	"fmt"
	"math"
	"time"
)

// Weapon defines distinct handling characteristics in world content.
type Weapon struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Class      string  `json:"class"`
	Magazine   int     `json:"magazine"`
	IntervalMS int     `json:"interval_ms"`
	ReloadMS   int     `json:"reload_ms"`
	Damage     int     `json:"damage"`
	Range      float64 `json:"range"`
	Recoil     float64 `json:"recoil"`
}

// Target is an authored practice silhouette; clients never supply hits.
type Target struct {
	ID     string  `json:"id"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Z      float64 `json:"z"`
	Radius float64 `json:"radius"`
}

// Config is an immutable, validated practice-range definition.
type Config struct {
	Weapons []Weapon `json:"weapons"`
	Targets []Target `json:"targets"`
}

// Validate bounds content cost and rejects unsafe handling or target values.
func (c *Config) Validate() error {
	if c == nil {
		return nil
	}
	if len(c.Weapons) < 1 || len(c.Weapons) > 8 || len(c.Targets) < 1 || len(c.Targets) > 32 {
		return errors.New("invalid practice range size")
	}
	seen := map[string]bool{}
	for _, w := range c.Weapons {
		if w.ID == "" || seen[w.ID] || w.Magazine < 1 || w.Magazine > 100 || w.IntervalMS < 80 || w.IntervalMS > 3000 || w.ReloadMS < 300 || w.ReloadMS > 10000 || w.Damage < 1 || w.Damage > 100 || !finite(w.Range, w.Recoil) || w.Range <= 0 || w.Range > 200 || w.Recoil < 0 || w.Recoil > 10 {
			return fmt.Errorf("invalid weapon %q", w.ID)
		}
		seen[w.ID] = true
	}
	seen = map[string]bool{}
	for _, t := range c.Targets {
		if t.ID == "" || seen[t.ID] || !finite(t.X, t.Y, t.Z, t.Radius) || t.Y < 0 || t.Y > 4 || t.Radius <= 0 || t.Radius > 2 {
			return fmt.Errorf("invalid target %q", t.ID)
		}
		seen[t.ID] = true
	}
	return nil
}

func finite(values ...float64) bool {
	for _, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

// Intent contains actions and view angles, never damage, ammunition or position.
type Intent struct {
	Action string  `json:"action"`
	Weapon string  `json:"weapon,omitempty"`
	Yaw    float64 `json:"yaw,omitempty"`
	Pitch  float64 `json:"pitch,omitempty"`
}

// Valid accepts only finite view angles and supported action fields.
func (i Intent) Valid() bool {
	return finite(i.Yaw, i.Pitch) && math.Abs(i.Yaw) <= math.Pi*2 && math.Abs(i.Pitch) <= math.Pi/2 && ((i.Action == "fire" && i.Weapon == "") || (i.Action == "reload" && i.Weapon == "" && i.Yaw == 0 && i.Pitch == 0) || (i.Action == "switch" && i.Weapon != "" && i.Yaw == 0 && i.Pitch == 0))
}

// State is private, ephemeral range state. Shots and score are server-assigned.
type State struct {
	Weapon   string `json:"weapon"`
	Ammo     int    `json:"ammo"`
	Shots    uint64 `json:"shots"`
	Score    int    `json:"score"`
	Hit      string `json:"hit,omitempty"`
	ReloadMS int64  `json:"reload_ms"`
}

// Session owns ammunition, score and cooldowns for one connected operator.
type Session struct {
	state       State
	ammo        map[string]int
	lastShot    time.Time
	reloadUntil time.Time
	switchUntil time.Time
}

// New starts a practice session from previously validated content.
func New(c *Config) *Session {
	s := &Session{ammo: map[string]int{}}
	for _, w := range c.Weapons {
		s.ammo[w.ID] = w.Magazine
	}
	s.state.Weapon = c.Weapons[0].ID
	s.state.Ammo = c.Weapons[0].Magazine
	return s
}

// Apply uses a trusted muzzle origin and an obstruction callback owned by world collision.
func (s *Session) Apply(c *Config, i Intent, x, y, z float64, now time.Time, clear func(float64, float64, float64, float64) bool) (State, error) {
	if !i.Valid() {
		return State{}, errors.New("invalid combat intent")
	}
	var weapon Weapon
	for _, w := range c.Weapons {
		if w.ID == s.state.Weapon {
			weapon = w
		}
	}
	if !s.reloadUntil.IsZero() && !now.Before(s.reloadUntil) {
		s.ammo[weapon.ID] = weapon.Magazine
		s.reloadUntil = time.Time{}
	}
	s.state.Hit = ""
	s.state.ReloadMS = max(0, s.reloadUntil.Sub(now).Milliseconds())
	s.state.Ammo = s.ammo[weapon.ID]
	if i.Action == "switch" {
		if now.Before(s.switchUntil) || now.Before(s.reloadUntil) {
			return s.state, nil
		}
		for _, w := range c.Weapons {
			if w.ID == i.Weapon {
				s.state.Weapon = w.ID
				s.state.Ammo = s.ammo[w.ID]
				s.switchUntil = now.Add(300 * time.Millisecond)
				return s.state, nil
			}
		}
		return State{}, errors.New("unknown weapon")
	}
	if i.Action == "reload" {
		if s.state.Ammo < weapon.Magazine && s.reloadUntil.IsZero() {
			s.reloadUntil = now.Add(time.Duration(weapon.ReloadMS) * time.Millisecond)
			s.state.ReloadMS = int64(weapon.ReloadMS)
		}
		return s.state, nil
	}
	if now.Before(s.reloadUntil) || now.Before(s.switchUntil) || now.Sub(s.lastShot) < time.Duration(weapon.IntervalMS)*time.Millisecond || s.state.Ammo == 0 {
		return s.state, nil
	}
	s.lastShot = now
	s.ammo[weapon.ID]--
	s.state.Ammo--
	s.state.Shots++
	dx, dy, dz := -math.Sin(i.Yaw)*math.Cos(i.Pitch), math.Sin(i.Pitch), -math.Cos(i.Yaw)*math.Cos(i.Pitch)
	nearest := weapon.Range
	for _, t := range c.Targets {
		ox, oy, oz := t.X-x, t.Y-y, t.Z-z
		distance := ox*dx + oy*dy + oz*dz
		perp := ox*ox + oy*oy + oz*oz - distance*distance
		if distance <= 0 || perp > t.Radius*t.Radius {
			continue
		}
		entry := distance - math.Sqrt(max(0, t.Radius*t.Radius-perp))
		if entry < nearest && clear(x, z, t.X, t.Z) {
			nearest = entry
			s.state.Hit = t.ID
		}
	}
	if s.state.Hit != "" {
		s.state.Score += weapon.Damage
	}
	return s.state, nil
}
