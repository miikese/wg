package locomotion

import (
	"math"
	"testing"
)

func TestFiringLowersSprintWithoutStoppingLocomotion(t *testing.T) {
	c := TacticalConfig{Run: .8, Walk: .4, Sprint: 1.2, Tactical: 1.45, Crouch: .32, Aim: .4, Acceleration: 24, Braking: 30, Stamina: 100, Recovery: 12, SprintDrain: 10, TacticalDrain: 18, SprintToFire: .2}
	s := NewState(&c)
	move := Vector{Z: -1}
	for i := 0; i < 20; i++ {
		s = c.Advance(s, move, &Intent{Stance: "sprint"}, 6, .05, true, true)
	}
	if math.Abs(math.Hypot(s.Velocity.X, s.Velocity.Z)-7.2) > 1e-8 {
		t.Fatal("sprint did not increase speed", s)
	}
	for i := 0; i < 8; i++ {
		s = c.Advance(s, move, &Intent{Stance: "sprint", Fire: true}, 6, .05, true, true)
		if s.Velocity.Z >= 0 || s.Mode == "sprint" {
			t.Fatal("firing froze/restarted sprint", s)
		}
	}
	if math.Abs(math.Hypot(s.Velocity.X, s.Velocity.Z)-4.8) > 1e-8 || s.FireRecovery != 0 {
		t.Fatal("firing run did not settle", s)
	}
}
