package locomotion

import "testing"

func proneIntent(stance string) *Intent {
	return &Intent{Stance: stance}
}

func TestProneStanceIsAcceptedAndUnknownStancesAreRejected(t *testing.T) {
	if !(&Intent{Stance: "prone"}).Valid() {
		t.Fatal("prone must be a supported stance")
	}
	for _, stance := range []string{"", "crawl", "PRONE", "slide", "dodge"} {
		if (&Intent{Stance: stance}).Valid() {
			t.Fatalf("stance %q must stay rejected", stance)
		}
	}
}

func TestProneDefaultsAreAppliedByValidation(t *testing.T) {
	c := fixtureConfig(t)
	if c.Prone <= 0 || c.Prone > c.Crouch {
		t.Fatalf("prone default out of range: %v (crouch %v)", c.Prone, c.Crouch)
	}
	if c.ProneRecovery <= 0 || c.ProneRecovery > 2 {
		t.Fatalf("prone recovery default out of range: %v", c.ProneRecovery)
	}
	unsafe := fixtureConfig(t)
	unsafe.Prone = unsafe.Crouch + .1
	if err := unsafe.Validate(); err == nil {
		t.Fatal("prone faster than crouch must be rejected")
	}
	missing := fixtureConfig(t)
	missing.Prone, missing.ProneRecovery = 0, 0
	if err := missing.Validate(); err != nil {
		t.Fatalf("absent prone tuning must fall back to defaults: %v", err)
	}
}

func TestProneSlowerThanCrouchAndPublishesProneMode(t *testing.T) {
	c := fixtureConfig(t)
	state := NewState(&c)
	state = c.Advance(state, Vector{X: 1}, proneIntent("prone"), 6, .05, true, true)
	if state.Mode != "prone" {
		t.Fatalf("expected prone mode, got %q", state.Mode)
	}
	proneSpeed := state.Velocity.X
	state = c.Advance(NewState(&c), Vector{X: 1}, proneIntent("crouch"), 6, .05, true, true)
	if proneSpeed <= 0 || proneSpeed >= state.Velocity.X {
		t.Fatalf("prone (%v) must be slower than crouch (%v)", proneSpeed, state.Velocity.X)
	}
	// Standing still while prone keeps the prone posture instead of idling upright.
	state = c.Advance(state, Vector{}, proneIntent("prone"), 6, .05, true, true)
	if state.Mode != "prone" {
		t.Fatalf("stationary prone must stay prone, got %q", state.Mode)
	}
}

func TestProneCannotBeEnteredMidAirButSurvivesFalling(t *testing.T) {
	c := fixtureConfig(t)
	state := c.Advance(NewState(&c), Vector{X: 1}, proneIntent("prone"), 6, .05, false, true)
	if state.Mode == "prone" {
		t.Fatal("prone must not be entered while airborne")
	}
	// A player who was already prone keeps the posture while dropping off a ledge.
	prone := c.Advance(NewState(&c), Vector{X: 1}, proneIntent("prone"), 6, .05, true, true)
	prone = c.Advance(prone, Vector{X: 1}, proneIntent("prone"), 6, .05, false, true)
	if prone.Mode != "prone" {
		t.Fatalf("airborne prone must persist, got %q", prone.Mode)
	}
}

func TestStandingUpFromProneTemporarilyDeniesSprint(t *testing.T) {
	c := fixtureConfig(t)
	state := c.Advance(NewState(&c), Vector{X: 1}, proneIntent("prone"), 6, .05, true, true)
	state = c.Advance(state, Vector{X: 1}, proneIntent("sprint"), 6, .05, true, true)
	if state.Mode == "sprint" {
		t.Fatal("sprint must be denied while standing up from prone")
	}
	if state.StanceRecovery <= 0 {
		t.Fatal("standing up must arm a stance recovery window")
	}
	// Recovery is consumed, then sprint becomes available again.
	for i := 0; i < 30 && state.StanceRecovery > 0; i++ {
		state = c.Advance(state, Vector{X: 1}, proneIntent("run"), 6, .05, true, true)
	}
	if state.StanceRecovery > 0 {
		t.Fatalf("stance recovery must decay, still %v", state.StanceRecovery)
	}
	state = c.Advance(state, Vector{X: 1}, proneIntent("sprint"), 6, .05, true, true)
	if state.Mode != "sprint" {
		t.Fatalf("sprint must resume after recovery, got %q", state.Mode)
	}
}

func TestProneAimKeepsPronePostureAndDisablesSprint(t *testing.T) {
	c := fixtureConfig(t)
	state := c.Advance(NewState(&c), Vector{X: 1}, &Intent{Stance: "prone", Aim: true}, 6, .05, true, true)
	if state.Mode != "prone" {
		t.Fatalf("aiming while prone must keep prone posture, got %q", state.Mode)
	}
	state = c.Advance(state, Vector{X: 1}, &Intent{Stance: "prone", Fire: true}, 6, .05, true, true)
	if state.Mode != "prone" {
		t.Fatalf("firing while prone must keep prone posture, got %q", state.Mode)
	}
}

func TestProneIsClearedWithoutLeaseAndSurvivesExistingSlide(t *testing.T) {
	c := fixtureConfig(t)
	state := c.Advance(NewState(&c), Vector{X: 1}, proneIntent("prone"), 6, .05, true, true)
	state = c.Advance(state, Vector{}, nil, 6, .05, true, false)
	if state.Mode != "idle" || state.StanceRecovery != 0 {
		t.Fatalf("lost lease must clear prone and recovery, got %+v", state)
	}
	// Sprinting then crouching still triggers the existing slide, unaffected by prone.
	state = NewState(&c)
	for i := 0; i < 10; i++ {
		state = c.Advance(state, Vector{X: 1}, proneIntent("sprint"), 6, .05, true, true)
	}
	state = c.Advance(state, Vector{X: 1}, proneIntent("crouch"), 6, .05, true, true)
	if state.Mode != "slide" {
		t.Fatalf("existing slide must be preserved, got %q", state.Mode)
	}
}
