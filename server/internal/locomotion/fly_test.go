package locomotion

import (
	"math"
	"testing"
)

func TestFlyConfigValidate(t *testing.T) {
	if err := (FlyConfig{}).Validate(); err != nil {
		t.Fatalf("zero config should disable flight: %v", err)
	}
	ok := FlyConfig{MaxHeight: 12, Rate: 4, MaxEnergy: 100, Drain: 8, Recover: 20}
	if err := ok.Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	for _, bad := range []FlyConfig{
		{MaxHeight: 1, Rate: 4, MaxEnergy: 100, Drain: 8, Recover: 20},  // too low ceiling
		{MaxHeight: 41, Rate: 4, MaxEnergy: 100, Drain: 8, Recover: 20}, // too high ceiling
		{MaxHeight: 12, Rate: 0, MaxEnergy: 100, Drain: 8, Recover: 20}, // zero rate
		{MaxHeight: 12, Rate: 4, MaxEnergy: 100, Drain: 201, Recover: 20}, // excessive drain
		{MaxHeight: 12, Rate: 4, MaxEnergy: 100, Drain: 8, Recover: 101},  // excessive recovery
	} {
		if err := bad.Validate(); err == nil {
			t.Fatalf("invalid config accepted: %+v", bad)
		}
	}
}

func TestFlyHeldRisesAndLands(t *testing.T) {
	c := FlyConfig{MaxHeight: 10, Rate: 5, MaxEnergy: 100, Drain: 10, Recover: 0}
	f := Flight{Ground: 0, Height: 0}
	s := NewFlyState(c)
	s.Flying = true
	// Two ticks of held flight at 1s each.
	f, s = c.AdvanceFlying(f, s, c.MaxHeight, 1)
	if s.Flying != true || f.Height != 5 {
		t.Fatalf("first tick: %+v %+v", f, s)
	}
	f, s = c.AdvanceFlying(f, s, c.MaxHeight, 1)
	if f.Height != 10 || s.Energy != 80 {
		t.Fatalf("second tick: %+v %+v", f, s)
	}
	// Releasing flight glides back to ground.
	s.Flying = false
	f, s = c.AdvanceFlying(f, s, 0, 3)
	if f.Height != f.Ground {
		t.Fatalf("should land: %+v", f)
	}
}

func TestFlyEnergyExhaustionLands(t *testing.T) {
	c := FlyConfig{MaxHeight: 30, Rate: 10, MaxEnergy: 10, Drain: 10, Recover: 0}
	f := Flight{Ground: 0, Height: 0}
	s := NewFlyState(c)
	s.Flying = true
	f, s = c.AdvanceFlying(f, s, 30, 0.5)
	if f.Height != 5 || s.Energy != 5 {
		t.Fatalf("mid flight: %+v %+v", f, s)
	}
	f, s = c.AdvanceFlying(f, s, 30, 0.5)
	if s.Flying || f.Height != f.Ground {
		t.Fatalf("energy exhaustion should land: %+v %+v", f, s)
	}
}

func TestFlyCeilingClamp(t *testing.T) {
	c := FlyConfig{MaxHeight: 4, Rate: 20, MaxEnergy: 100, Drain: 0, Recover: 0}
	f := Flight{Ground: 0, Height: 0}
	s := NewFlyState(c)
	s.Flying = true
	f, s = c.AdvanceFlying(f, s, 4, 1)
	if f.Height != 4 {
		t.Fatalf("ceiling clamp: %+v", f)
	}
}

func TestFlyRecoversWhileGrounded(t *testing.T) {
	c := FlyConfig{MaxHeight: 4, Rate: 10, MaxEnergy: 40, Drain: 20, Recover: 10}
	f := Flight{Ground: 0, Height: 0}
	s := NewFlyState(c)
	_ = f
	s.Energy = 0
	s.Flying = false
	f, s = c.AdvanceFlying(f, s, f.Ground, 2)
	if math.Abs(s.Energy-20) > 1e-9 {
		t.Fatalf("energy not recovered: %+v", s)
	}
}

func TestFlyDisabledNoop(t *testing.T) {
	c := FlyConfig{}
	f := Flight{Ground: 0, Height: 2, Velocity: 1}
	s := NewFlyState(c)
	s.Flying = true
	out, _ := c.AdvanceFlying(f, s, 9, 1)
	if out != f {
		t.Fatalf("disabled flight changed state: %+v", out)
	}
}
