// Package locomotion provides deterministic, content-driven vertical movement.
package locomotion

import (
	"fmt"
	"math"
)

// JumpConfig sets takeoff speed (m/s) and gravity (m/s²). Zero disables jumping.
type JumpConfig struct {
	Speed   float64 `json:"speed"`
	Gravity float64 `json:"gravity"`
}

// Flight is a server-owned height and vertical velocity above the ground anchor.
// The zero value is grounded, including after a transfer or respawn.
type Flight struct {
	Ground   float64 `json:"ground,omitempty"`
	Height   float64 `json:"height"`
	Velocity float64 `json:"velocity"`
}

// Validate bounds jump height and duration while allowing omitted legacy content.
func (c JumpConfig) Validate() error {
	if c == (JumpConfig{}) {
		return nil
	}
	if math.IsNaN(c.Speed) || math.IsInf(c.Speed, 0) || math.IsNaN(c.Gravity) || math.IsInf(c.Gravity, 0) || c.Speed <= 0 || c.Speed > 20 || c.Gravity < 1 || c.Gravity > 100 || c.Speed*c.Speed/(2*c.Gravity) > 2 || 2*c.Speed/c.Gravity > 2 {
		return fmt.Errorf("invalid jump speed/gravity (maximum height and duration: 2 m, 2 s)")
	}
	return nil
}

// Launch consumes a jump press only while grounded. Repeated airborne presses
// cannot add momentum; callers also edge-trigger held intent.
func (c JumpConfig) Launch(f Flight) Flight {
	if c.Speed > 0 && f.Height == f.Ground && f.Velocity == 0 {
		f.Velocity = c.Speed
	}
	return f
}

// Advance integrates one fixed simulation step and clamps landing to the floor.
func (c JumpConfig) Advance(f Flight, seconds float64) Flight {
	if f.Height == f.Ground && f.Velocity == 0 || c.Speed == 0 {
		return Flight{Ground: f.Ground, Height: f.Ground}
	}
	f.Height += f.Velocity*seconds - 0.5*c.Gravity*seconds*seconds
	f.Velocity -= c.Gravity * seconds
	if f.Height <= f.Ground {
		return Flight{Ground: f.Ground, Height: f.Ground}
	}
	return f
}
