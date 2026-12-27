// Package brain is the agent finite state machine (docs/ai-design.md §4).
//
// Step is a pure function over a distilled Input, so every transition is unit
// testable and a behaviour tree could replace the table later without
// touching perception, combat or navigation. All timing state lives on the
// Brain value the host advances on the simulation goroutine.
package brain

import "time"

// State enumerates the FSM states.
type State uint8

// FSM states: Idle is the resting state; the rest are the actions an agent
// takes as it reacts to perception and orders.
const (
	Idle State = iota
	Patrol
	Investigate
	Flee
	Chase
	Attack
	TakeCover
	Dead
)

var stateNames = [...]string{"idle", "patrol", "investigate", "flee", "chase", "attack", "take_cover", "dead"}

func (s State) String() string {
	if int(s) < len(stateNames) {
		return stateNames[s]
	}
	return "unknown"
}

// Input is the distilled perception the FSM decides on; hosts build it from
// the perception and combat packages.
type Input struct {
	HostileRange float64 // 0 = none, else metres to nearest visible hostile
	LastKnown    bool    // a hostile is remembered but not currently visible
	Gunfire      bool    // audible hostile gunfire nearby
	HasRoute     bool    // a patrol route is assigned
	Aggressive   bool    // guard: engages hostiles; civilian: flees them
	HealthFrac   float64 // 0..1 fraction of max health remaining
	UnderFire    bool    // a hostile shot recently passed through this agent
	Alarm        bool    // a squadmate raised an alarm; reinforcements converge
}

// Brain holds the current state plus the time each state was entered, so
// transitions honour a minimum dwell (grace) period and never oscillate.
type Brain struct {
	state     State
	enteredAt time.Time
}

// New returns a Brain starting in Idle.
func New() *Brain { return &Brain{state: Idle} }

// State reports the current state.
func (b *Brain) State() State { return b.state }

// SetDead forces the terminal state; the host calls it when an agent runs out
// of health. Dead never leaves.
func (b *Brain) SetDead(now time.Time) { b.enter(now, Dead) }

func (b *Brain) enter(now time.Time, s State) {
	b.state = s
	b.enteredAt = now
}

// dwell is the minimum time a state must be held before the FSM may leave it.
func dwell(s State) time.Duration {
	switch s {
	case Idle:
		return time.Second
	case Patrol:
		return 1200 * time.Millisecond
	case Investigate:
		return 500 * time.Millisecond
	case Flee:
		return 1500 * time.Millisecond
	case Chase:
		return 400 * time.Millisecond
	case Attack:
		return 400 * time.Millisecond
	case TakeCover:
		return 600 * time.Millisecond
	case Dead:
		return 0
	default:
		return 0
	}
}

// reactToHostile selects the armed fight-or-flight response to a hostile that
// is currently visible. An armed guard that is actively being shot at and hurt
// seeks cover instead of standing in the open; a healthy guard presses the
// attack within range or closes the distance; a civilian flees.
func (b *Brain) reactToHostile(now time.Time, in Input) {
	if !in.Aggressive {
		b.enter(now, Flee)
		return
	}
	if in.UnderFire && in.HealthFrac <= .6 {
		b.enter(now, TakeCover)
		return
	}
	if in.HostileRange <= 35 {
		b.enter(now, Attack)
		return
	}
	b.enter(now, Chase)
}

// Step evaluates the transition table and returns the (possibly new) state.
// Priority order: dead stays dead, panic (gunfire) overrides, then the armed
// fight-or-flight reaction to a visible hostile, then suppression under fire,
// then memory, then duty, then rest. Every transition outside the grace window
// is suppressed to prevent flicker.
func (b *Brain) Step(now time.Time, in Input) State {
	if b.state == Dead {
		return Dead
	}
	if now.Sub(b.enteredAt) < dwell(b.state) {
		return b.state
	}
	switch {
	case in.Gunfire && in.HealthFrac > 0 && !in.Aggressive:
		// Civilian and gunfire: run. Guards hold their ground instead.
		b.enter(now, Flee)
	case in.HostileRange > 0:
		b.reactToHostile(now, in)
	case in.UnderFire && in.Aggressive && in.HealthFrac <= .6:
		// A wounded guard under fire with no current sightline still breaks to
		// cover rather than exposing itself to the next burst.
		b.enter(now, TakeCover)
	case in.Alarm:
		// A call-to-arms: the guard abandons routine and moves to investigate,
		// regardless of whether the source is currently visible.
		if b.state != Chase {
			b.enter(now, Investigate)
		}
	case in.LastKnown:
		if b.state != Chase {
			b.enter(now, Investigate)
		}
	case in.HasRoute:
		if b.state != Patrol {
			b.enter(now, Patrol)
		}
	default:
		if b.state != Idle {
			b.enter(now, Idle)
		}
	}
	return b.state
}
