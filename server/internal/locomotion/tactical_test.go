package locomotion

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

func fixtureConfig(t *testing.T) TacticalConfig {
	t.Helper()
	data, err := os.ReadFile("../../../client/tests/fixtures/tactical.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct{ Config TacticalConfig }
	if err = json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if err = fixture.Config.Validate(); err != nil {
		t.Fatal(err)
	}
	return fixture.Config
}
func TestTacticalCrossClientTrajectories(t *testing.T) {
	data, err := os.ReadFile("../../../client/tests/fixtures/tactical.json")
	if err != nil {
		t.Fatal(err)
	}
	type input struct {
		Move            Vector
		Request         Intent
		Grounded, Lease bool
	}
	var fixture struct {
		Config TacticalConfig
		Cases  []struct {
			Name    string
			Ticks   int
			Changes map[int]json.RawMessage
			Samples []struct {
				Tick     int
				State    State
				Position Vector
			}
		}
	}
	if err = json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	for _, c := range fixture.Cases {
		t.Run(c.Name, func(t *testing.T) {
			state := NewState(&fixture.Config)
			in := input{Request: Intent{Stance: "run"}, Grounded: true, Lease: true}
			position := Vector{}
			sample := 0
			for tick := 0; tick < c.Ticks; tick++ {
				if raw := c.Changes[tick]; raw != nil {
					var keys map[string]json.RawMessage
					if err := json.Unmarshal(raw, &keys); err != nil {
						t.Fatal(err)
					}
					if keys["request"] != nil {
						in.Request = Intent{}
					}
					if err := json.Unmarshal(raw, &in); err != nil {
						t.Fatal(err)
					}
				}
				state = fixture.Config.Advance(state, in.Move, &in.Request, 6, .05, in.Grounded, in.Lease)
				position.X += state.Velocity.X * .05
				position.Z += state.Velocity.Z * .05
				if sample < len(c.Samples) && c.Samples[sample].Tick == tick {
					want := c.Samples[sample]
					sample++
					if state.Mode != want.State.Mode || state.Exhausted != want.State.Exhausted || state.CrouchHeld != want.State.CrouchHeld {
						t.Fatalf("tick %d state mismatch: %+v vs %+v", tick, state, want.State)
					}
					for _, pair := range [][2]float64{{position.X, want.Position.X}, {position.Z, want.Position.Z}, {state.Velocity.X, want.State.Velocity.X}, {state.Velocity.Z, want.State.Velocity.Z}, {state.Stamina, want.State.Stamina}, {state.Remaining, want.State.Remaining}, {state.DodgeCooldown, want.State.DodgeCooldown}, {state.SlideCooldown, want.State.SlideCooldown}} {
						if math.Abs(pair[0]-pair[1]) > 1e-7 {
							t.Fatalf("tick %d mismatch %v", tick, pair)
						}
					}
				}
			}
		})
	}
}
func TestDodgeDistanceCooldownAndJumpRejection(t *testing.T) {
	c := fixtureConfig(t)
	state := NewState(&c)
	d := Vector{X: 1}
	request := &Intent{Stance: "run", Dodge: &d}
	distance := 0.0
	for n := 0; n < 7; n++ {
		state = c.Advance(state, Vector{}, request, 6, .05, true, true)
		distance += state.Velocity.X * .05
	}
	if math.Abs(distance-3.57) > 1e-9 || state.Stamina < 0 || state.Remaining > 1e-9 {
		t.Fatal("unbounded evasive motion", distance, state)
	}
	for n := 0; n < 10; n++ {
		state = c.Advance(state, Vector{}, request, 6, .05, true, true)
		if state.Mode == "dodge" {
			t.Fatal("cooldown bypass")
		}
	}
	airborne := c.Advance(NewState(&c), Vector{}, request, 6, .05, false, true)
	if airborne.Mode == "dodge" {
		t.Fatal("air dodge accepted")
	}
	expired := c.Advance(state, Vector{}, request, 6, .05, true, false)
	if expired.Velocity != (Vector{}) || expired.Remaining != 0 {
		t.Fatal("lease did not cancel movement")
	}
}
func TestSlideNeedsSprintAndNewCrouchPress(t *testing.T) {
	c := fixtureConfig(t)
	s := NewState(&c)
	move := Vector{Z: -1}
	sprint := &Intent{Stance: "sprint"}
	crouch := &Intent{Stance: "crouch"}
	for n := 0; n < 20; n++ {
		s = c.Advance(s, move, sprint, 6, .05, true, true)
	}
	distance := 0.0
	for n := 0; n < 15; n++ {
		s = c.Advance(s, move, crouch, 6, .05, true, true)
		if s.Mode != "slide" {
			t.Fatal("missing slide", s)
		}
		distance -= s.Velocity.Z * .05
	}
	if math.Abs(distance-3.975) > 1e-9 {
		t.Fatal("incorrect slide friction/distance", distance)
	}
	for n := 0; n < 50; n++ {
		s = c.Advance(s, move, crouch, 6, .05, true, true)
		if s.Mode != "crouch" {
			t.Fatal("held crouch retriggered slide", s)
		}
	}
	s = c.Advance(NewState(&c), move, crouch, 6, .05, true, true)
	if s.Mode == "slide" {
		t.Fatal("standing slide accepted")
	}
}
func TestTacticalConfigRejectsUnsafeValues(t *testing.T) {
	valid := fixtureConfig(t)
	for _, mutate := range []func(*TacticalConfig){func(c *TacticalConfig) { c.DodgeDuration = 20 }, func(c *TacticalConfig) { c.Tactical = 10 }, func(c *TacticalConfig) { c.Braking = math.NaN() }, func(c *TacticalConfig) { c.SlideCooldown = .1 }, func(c *TacticalConfig) { c.DodgeCost = 101 }} {
		c := valid
		mutate(&c)
		if c.Validate() == nil {
			t.Fatal("unsafe content accepted")
		}
	}
}

func TestLegacyInputsCannotBypassSprintStamina(t *testing.T) {
	c := fixtureConfig(t)
	s := NewState(&c)
	limited := false
	for n := 0; n < 300; n++ {
		s = c.Advance(s, Vector{X: 1}, nil, 6, .05, true, true)
		if s.Exhausted && s.Velocity.X <= 4.8+1e-9 {
			limited = true
		}
	}
	if !limited {
		t.Fatal("omitting movement bypassed stamina", s)
	}
}
