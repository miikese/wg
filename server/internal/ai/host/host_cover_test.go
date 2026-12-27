package host

import (
	"math"
	"testing"
	"time"

	"github.com/project-mission/project-mission/server/internal/ai/config"
	"github.com/project-mission/project-mission/server/internal/ai/perception"
)

// blockedByWall models a horizontal wall lying along the x axis from x=-2..2 at
// z=0 (half-height .4). LOS is blocked when the horizontal segment between two
// points passes through that slab.
func blockedByWall(ax, az, bx, bz float64) bool {
	// Parametric intersection with the rectangle |x|<=2, 0<=z<=.4.
	x1, z1, x2, z2 := ax, az, bx, bz
	for _, t := range []float64{0, 1} {
		_ = t // placeholder for readability
	}
	// Sample the segment finely; if any sample lies inside the slab, it is blocked.
	steps := 24
	for i := 0; i <= steps; i++ {
		f := float64(i) / float64(steps)
		x := x1 + (x2-x1)*f
		z := z1 + (z2-z1)*f
		if math.Abs(x) <= 2 && z >= 0 && z <= .4 {
			return true
		}
	}
	return false
}

// A wounded suppressed guard must break to a cover point rather than remain in
// the open: it moves behind the wall (south side) and stops where the threat's
// sightline is blocked by the wall.
func TestWoundedGuardMovesToCoverUnderFire(t *testing.T) {
	profile := config.Defaults[1] // normal
	s := NewSystem(Host{
		LOS: blockedByWall,
	})
	a := guardAgent("g1", 0, -5, profile, testWeapon())
	a.Health = 40 // wounded
	s.Add(a)

	hostile := perception.Target{ID: "player", X: 0, Z: 10, Moving: true}
	now := time.Now()
	a.MarkUnderFire(now, 2*time.Second)
	start := Point{X: a.X, Z: a.Z}
	for i := 0; i < 60; i++ {
		s.Step(now.Add(time.Duration(i)*50*time.Millisecond), .05, []perception.Target{hostile}, nil)
		if a.State == "take_cover" {
			break
		}
	}
	if a.State != "take_cover" {
		t.Fatalf("wounded suppressed guard never entered take cover: %s", a.State)
	}
	moved := math.Hypot(a.X-start.X, a.Z-start.Z)
	if moved < .3 {
		t.Fatalf("guard did not move toward cover (moved %.2f m)", moved)
	}
	if a.Cover == nil {
		t.Fatal("guard has no selected cover point")
	}
	// The cover point hides the guard from the threat: threat->cover is blocked.
	if s.host.LOS(hostile.X, hostile.Z, a.Cover.X, a.Cover.Z) {
		t.Fatalf("cover point %+v is exposed to threat %+v", a.Cover, hostile)
	}
	// The cover point itself is walkable (not inside the wall).
	if blockedByWall(a.Cover.X, a.Cover.Z, a.Cover.X, a.Cover.Z) {
		t.Fatalf("cover point %+v is inside geometry", a.Cover)
	}
}

// Healthy guards keep attacking when shot at: suppression only changes
// behaviour once the agent is hurt.
func TestHealthyGuardKeepsAttackingWhileFiredOn(t *testing.T) {
	profile := config.Defaults[1]
	s := NewSystem(Host{LOS: blockedByWall})
	a := guardAgent("g2", 0, -5, profile, testWeapon())
	a.Health = 100
	s.Add(a)

	hostile := perception.Target{ID: "player", X: 0, Z: 10, Moving: true}
	now := time.Now()
	a.MarkUnderFire(now, 2*time.Second)
	for i := 0; i < 30; i++ {
		s.Step(now.Add(time.Duration(i)*50*time.Millisecond), .05, []perception.Target{hostile}, nil)
	}
	if a.State != "attack" {
		t.Fatalf("healthy fired-on guard should stay in attack, got %s", a.State)
	}
}

// An alarm arms the escalation window; while armed the FSM input reports Alarm
// and the agent moves to investigate, and the host can see Alarmed agents for
// the reinforcement spawner.
func TestAlarmArmsEscalationWindow(t *testing.T) {
	profile := config.Defaults[1]
	s := NewSystem(Host{LOS: blockedByWall})
	a := guardAgent("g3", 0, -5, profile, testWeapon())
	s.Add(a)
	now := time.Now()
	a.RaiseAlarm(now, 4*time.Second)

	if !a.Alarmed {
		t.Fatal("agent did not mark itself alarmed")
	}
	if a.AlertUntil.IsZero() || !now.Add(2*time.Second).Before(a.AlertUntil) {
		t.Fatalf("alarm window not armed into the future: %v", a.AlertUntil)
	}
}

// An alarm-bearing guard with no hostile sightline investigates the alarm.
func TestAlarmedGuardInvestigates(t *testing.T) {
	profile := config.Defaults[1]
	s := NewSystem(Host{LOS: blockedByWall})
	a := guardAgent("g4", 0, -5, profile, testWeapon())
	s.Add(a)
	now := time.Now()
	a.RaiseAlarm(now, 4*time.Second)
	s.Step(now, .05, nil, nil)
	if a.State != "investigate" {
		t.Fatalf("alarmed guard must investigate, got %s", a.State)
	}
}
