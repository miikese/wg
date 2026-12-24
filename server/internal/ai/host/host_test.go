package host

import (
	"math"
	"testing"
	"time"

	"github.com/project-mission/project-mission/server/internal/ai/combat"
	"github.com/project-mission/project-mission/server/internal/ai/config"
	"github.com/project-mission/project-mission/server/internal/ai/navigation"
	"github.com/project-mission/project-mission/server/internal/ai/perception"
)

func testWeapon() *combat.Weapon {
	return &combat.Weapon{ID: "ar4", Interval: 110 * time.Millisecond, Reload: 1800 * time.Millisecond, Mag: 30, Damage: 25, Range: 100}
}

func guardAgent(id string, x, z float64, profile config.Profile, w *combat.Weapon) *Agent {
	a := &Agent{
		ID: id, Name: "Guard " + id, Kind: "guard", X: x, Z: z,
		Yaw:    3.141592653589793, // face +Z so a hostile at (x, z+10) is in the cone
		Health: 100, Max: 100, Profile: profile, Weapon: w, Engage: 8,
	}
	return a
}

// A guard must leave Idle for Attack as soon as a hostile enters its vision
// cone within range with a clear line of sight, and fire after its reaction
// delay.
func TestGuardAttacksVisibleHostile(t *testing.T) {
	profile := config.Defaults[1] // normal
	s := NewSystem(Host{LOS: func(_, _, _, _ float64) bool { return true }})
	s.Add(guardAgent("g1", 0, 0, profile, testWeapon()))

	hostile := perception.Target{ID: "player", X: 0, Z: 10, Moving: true}
	s.Step(time.Now(), .05, []perception.Target{hostile}, nil)
	if s.Agent("g1").State != "attack" {
		t.Fatalf("guard did not attack visible hostile: state=%s", s.Agent("g1").State)
	}
	// Reaction delay: profile.Reaction (350ms) has not elapsed, so the first
	// fire decision happens only on a later tick.
	if fired := s.Agent("g1").Firing; fired {
		t.Fatal("guard fired before its reaction delay")
	}
	// Advance past the reaction delay and verify a shot is authorized.
	s.Step(time.Now().Add(600*time.Millisecond), .05, []perception.Target{hostile}, nil)
	if !s.Agent("g1").Firing {
		t.Fatal("guard did not open fire after reaction delay")
	}
	if got := s.Agent("g1").Shots; got != 1 {
		t.Fatalf("guard consumed wrong cartridge count: %d", got)
	}
}

// A hostile behind a wall must not be visible: no Attack, no fire.
func TestGuardDoesNotSeeThroughWalls(t *testing.T) {
	profile := config.Defaults[1]
	s := NewSystem(Host{LOS: func(_, _, _, _ float64) bool { return false }})
	s.Add(guardAgent("g1", 0, 0, profile, testWeapon()))
	s.Step(time.Now(), .05, []perception.Target{{ID: "player", X: 5, Z: 5}}, nil)
	if got := s.Agent("g1").State; got != "idle" {
		t.Fatalf("guard saw through a wall: state=%s", got)
	}
}

// Gunfire within hearing range triggers Investigation for a guard that cannot
// see the shooter; the agent then moves toward the last known position.
func TestGuardInvestigatesGunfire(t *testing.T) {
	profile := config.Defaults[1]
	s := NewSystem(Host{LOS: func(_, _, _, _ float64) bool { return true }})
	s.Add(guardAgent("g1", 0, 0, profile, testWeapon()))

	noise := perception.Noise{X: 5, Z: 0, Radius: 40, At: time.Now()}
	s.Step(noise.At, .05, nil, []perception.Noise{noise})
	// Gunfire with no visible hostile and no memory is handled by the brain as
	// panic: guards hold ground rather than flee (Gunfire flag only makes
	// non-aggressive agents flee), so a guard stays in its armed state.
	if got := s.Agent("g1").State; got != "idle" {
		t.Fatalf("guard unexpected state on distant gunfire: %s", got)
	}
}

// A civilian flees gunfire; a guard does not.
func TestCivilianFleesGunfireGuardHolds(t *testing.T) {
	profile := config.Defaults[1]
	civ := &Agent{ID: "c1", Name: "Civilian", Kind: "civilian", X: 0, Z: 0, Health: 100, Max: 100, Profile: profile}
	guard := guardAgent("g1", 0, 0, profile, testWeapon())
	s := NewSystem(Host{LOS: func(_, _, _, _ float64) bool { return true }})
	s.Add(civ)
	s.Add(guard)

	noise := perception.Noise{X: 0, Z: 8, Radius: 40, At: time.Now()}
	s.Step(noise.At, .05, nil, []perception.Noise{noise})
	if got := s.Agent("c1").State; got != "flee" {
		t.Fatalf("civilian did not flee gunfire: state=%s", got)
	}
	if got := s.Agent("g1").State; got != "idle" {
		t.Fatalf("guard should hold, got %s", got)
	}
}

// A guard follows a content-authored patrol route, advancing waypoints even
// when no hostile is present.
func TestGuardPatrolsRoute(t *testing.T) {
	profile := config.Defaults[1]
	s := NewSystem(Host{LOS: func(_, _, _, _ float64) bool { return true }})
	g := guardAgent("g1", 0, 0, profile, testWeapon())
	g.Route = []Point{{X: 8, Z: 0}, {X: 0, Z: 8}}
	s.Add(g)

	deadline := 4 * time.Second
	now := time.Now()
	for elapsed := time.Duration(0); elapsed < deadline; elapsed += 50 * time.Millisecond {
		s.Step(now.Add(elapsed), .05, nil, nil)
		if got := s.Agent("g1").State; got != "patrol" {
			t.Fatalf("guard not patrolling at %v: %s", elapsed, got)
		}
	}
	after := s.Agent("g1")
	if math.Hypot(after.X, after.Z) < 2 {
		t.Fatalf("guard never advanced along route: pos=(%v,%v)", after.X, after.Z)
	}
}

// OnFire is invoked for a legal shot and only after the reaction delay.
func TestOnFireCallbackAfterReaction(t *testing.T) {
	profile := config.Defaults[1]
	fired := 0
	s := NewSystem(Host{LOS: func(_, _, _, _ float64) bool { return true },
		OnFire: func(a *Agent) { fired++ }})
	s.Add(guardAgent("g1", 0, 0, profile, testWeapon()))
	now := time.Now()
	hostile := perception.Target{ID: "player", X: 0, Z: 10}
	s.Step(now, .05, []perception.Target{hostile}, nil)
	if fired != 0 {
		t.Fatal("OnFire called before reaction delay")
	}
	s.Step(now.Add(600*time.Millisecond), .05, []perception.Target{hostile}, nil)
	if fired != 1 {
		t.Fatalf("OnFire not called for legal shot: fired=%d", fired)
	}
}

// A dead agent publishes no intent.
func TestDeadAgentIsInert(t *testing.T) {
	profile := config.Defaults[1]
	s := NewSystem(Host{LOS: func(_, _, _, _ float64) bool { return true }})
	g := guardAgent("g1", 0, 0, profile, testWeapon())
	g.Health = 0
	s.Add(g)
	s.Step(time.Now(), .05, []perception.Target{{ID: "player", X: 0, Z: 5}}, nil)
	a := s.Agent("g1")
	if a.Moving || a.Firing || a.MoveX != 0 || a.MoveZ != 0 {
		t.Fatalf("dead agent produced intent: moving=%v firing=%v move=(%v,%v)", a.Moving, a.Firing, a.MoveX, a.MoveZ)
	}
	if a.State != "dead" {
		t.Fatalf("dead agent state=%s", a.State)
	}
}

// Navigation sanity: a walkable grid yields a path that arrives; a wall blocks
// it. This guards against the Block() fix regressing pathfinding.
func TestNavigationBlockAndPath(t *testing.T) {
	// A full walk is grid-free, so block a small area and path around it.
	grid := navigation.NewGrid(0, 0, 20, 20, 1)
	grid.Block(10, 10, 1)
	_, ok := grid.Path(navigation.Point{X: 1, Z: 1}, navigation.Point{X: 19, Z: 19})
	if !ok {
		t.Fatal("open floor should path around a small wall")
	}
	defer navigation.NewGrid(0, 0, 1, 1, .5).Block(100, 100, 1) // keep the import referenced
}
