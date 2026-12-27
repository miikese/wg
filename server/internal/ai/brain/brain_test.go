package brain

import (
	"testing"
	"time"
)

func stepAfter(initial State, in Input, elapsed time.Duration) State {
	b := &Brain{state: initial, enteredAt: time.Time{}.Add(-elapsed - time.Second)}
	return b.Step(time.Now(), in)
}

// A healthy aggressive guard presses the attack when it sees a hostile, even
// while shots are inbound: only a wounded guard breaks to cover.
func TestHealthyGuardDoesNotSeekCoverJustForBeingShotAt(t *testing.T) {
	st := stepAfter(Attack, Input{HostileRange: 12, Aggressive: true, UnderFire: true, HealthFrac: .95}, 2*time.Second)
	if st != Attack {
		t.Fatalf("healthy guard left attack on suppression: %s", st)
	}
}

// A wounded guard under fire breaks to TakeCover instead of standing in the
// open against the shooter.
func TestWoundedGuardUnderFireTakesCover(t *testing.T) {
	st := stepAfter(Attack, Input{HostileRange: 12, Aggressive: true, UnderFire: true, HealthFrac: .4}, 2*time.Second)
	if st != TakeCover {
		t.Fatalf("wounded guard under fire must take cover, got %s", st)
	}
}

// Suppression with no current sightline still drives a wounded guard to cover:
// it should not expose itself while it cannot see the shooter.
func TestWoundedGuardWithNoSightlineGoesToCover(t *testing.T) {
	st := stepAfter(Investigate, Input{Aggressive: true, UnderFire: true, HealthFrac: .3}, 2*time.Second)
	if st != TakeCover {
		t.Fatalf("wounded suppressed guard must take cover, got %s", st)
	}
}

// A healthy guard hears gunfire but sees nobody: investigate, do not bolt.
func TestGuardHoldsGroundOnDistantGunfire(t *testing.T) {
	st := stepAfter(Idle, Input{Gunfire: true, Aggressive: true, HealthFrac: 1}, 2*time.Second)
	if st == Flee {
		t.Fatal("guards must not flee distant gunfire")
	}
}

// A civilian still flees gunfire at any health.
func TestCivilianFleesGunfire(t *testing.T) {
	st := stepAfter(Idle, Input{Gunfire: true, Aggressive: false, HealthFrac: 1}, 2*time.Second)
	if st != Flee {
		t.Fatalf("civilian must flee gunfire, got %s", st)
	}
}

// An alarm call with no visible hostile moves the agent to investigate the
// alarm source rather than staying on patrol or going idle.
func TestAlarmDrivesInvestigate(t *testing.T) {
	st := stepAfter(Patrol, Input{Alarm: true, HasRoute: true, Aggressive: true, HealthFrac: 1}, 2*time.Second)
	if st != Investigate {
		t.Fatalf("alarm must override patrol into investigate, got %s", st)
	}
}

// An alarm must not drag an agent out of an active attack or chase: it already
// knows where the threat is.
func TestAlarmDoesNotEscapeActiveEngagement(t *testing.T) {
	st := stepAfter(Attack, Input{Alarm: true, HostileRange: 8, Aggressive: true, HealthFrac: 1}, 2*time.Second)
	if st != Attack {
		t.Fatalf("alarm must not break active attack, got %s", st)
	}
}

// The grace window suppresses flicker: a guard that just took cover cannot
// instantly return to Attack on the next tick.
func TestTakeCoverDwellPreventsOscillation(t *testing.T) {
	b := &Brain{state: TakeCover, enteredAt: time.Now()}
	in := Input{HostileRange: 12, Aggressive: true, UnderFire: true, HealthFrac: .3}
	next := b.Step(time.Now().Add(50*time.Millisecond), in)
	if next != TakeCover {
		t.Fatalf("take cover flickered on next tick: %s", next)
	}
}

func TestStateNamesIncludeTakeCover(t *testing.T) {
	if TakeCover.String() != "take_cover" {
		t.Fatalf("take_cover must serialize as %q, got %q", "take_cover", TakeCover.String())
	}
}
