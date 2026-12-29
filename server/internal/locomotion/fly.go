package locomotion

import (
	"fmt"
	"math"
)

// FlyConfig is authored content for the flying archetype: a bounded ceiling,
// a vertical rate, and an energy meter that drains while flying and recovers
// while grounded. Zero values disable flight entirely (legacy movement).
type FlyConfig struct {
	MaxHeight float64 `json:"max_height"`
	Rate      float64 `json:"rate"`
	MaxEnergy float64 `json:"max_energy"`
	Drain     float64 `json:"drain"`
	Recover   float64 `json:"recover"`
}

// Validate bounds flight to safe, deterministic values; the zero value keeps
// legacy content playable (no flight).
func (c FlyConfig) Validate() error {
	if c == (FlyConfig{}) && c.MaxEnergy == 0 {
		return nil
	}
	if math.IsNaN(c.MaxHeight) || math.IsInf(c.MaxHeight, 0) || c.MaxHeight < 2 || c.MaxHeight > 40 {
		return fmt.Errorf("invalid flight max height")
	}
	for _, v := range []float64{c.Rate, c.MaxEnergy, c.Drain, c.Recover} {
		if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > 200 {
			return fmt.Errorf("invalid flight value")
		}
	}
	if c.Drain > c.MaxEnergy*2 || c.Recover > c.MaxEnergy {
		return fmt.Errorf("unsafe flight energy")
	}
	return nil
}

// FlyEnergy is the server-owned flight meter attached to a moving entity. The
// zero value is grounded and out of energy; callers seed it with the config.
type FlyState struct {
	Flying bool    `json:"flying,omitempty"`
	Energy float64 `json:"energy,omitempty"`
}

// NewFlyState starts a controller with a full energy meter.
func NewFlyState(c FlyConfig) FlyState {
	return FlyState{Energy: c.MaxEnergy}
}

// AdvanceFlying integrates one fixed vertical step while the controller holds
// flight intent. It returns the new height (rounded to the ground at zero
// energy or at the ceiling) plus the drained energy state. All values are
// server-owned; clients only report intent.
func (c FlyConfig) AdvanceFlying(f Flight, state FlyState, targetHeight float64, dt float64) (Flight, FlyState) {
	if c.MaxEnergy == 0 || c.MaxHeight == 0 {
		return f, state
	}
	if state.Flying && state.Energy > 0 {
		state.Energy -= c.Drain * dt
		if state.Energy <= 0 {
			state.Energy = 0
			state.Flying = false
		}
	} else {
		// Glide back toward the ground when flight is no longer held.
		f.Height = math.Max(f.Ground, f.Height-c.Rate*dt)
		state.Energy = math.Min(c.MaxEnergy, state.Energy+c.Recover*dt)
		return f, state
	}
	if targetHeight > f.Height {
		f.Height = math.Min(c.MaxHeight, f.Height+c.Rate*dt)
	} else if targetHeight < f.Height {
		f.Height = math.Max(0, f.Height-c.Rate*dt)
	}
	if targetHeight >= c.MaxHeight {
		f.Height = c.MaxHeight
	}
	if f.Height <= f.Ground {
		f.Height = f.Ground
		state.Flying = false
	}
	return f, state
}
