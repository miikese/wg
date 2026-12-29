package host

import (
	"math"
	"testing"
	"time"

	"github.com/project-mission/project-mission/server/internal/ai/config"
	"github.com/project-mission/project-mission/server/internal/ai/perception"
	"github.com/project-mission/project-mission/server/internal/ai/squad"
)

// A blind squadmate must act on the target its partner relayed (ai-design §8):
// g2 at (25,0) sees the player at (30,0); g1 at (-20,0) sits west of a wall that
// blocks every sightline to the player, so the only way g1 learns the player
// exists is the group-shared sighting. After a few ticks g1 must know the target
// and chase toward it, even though its own perception never sees it.
func TestSquadRelayChase(t *testing.T) {
	profile := config.Defaults[1] // normal; vision range ~25 m so 50 m is blind
	s := NewSystem(Host{LOS: clearThroughWall})

	a := guardAgent("squad-g1", -20, 0, profile, testWeapon()) // blind (wall + range)
	b := guardAgent("squad-g2", 25, 0, profile, testWeapon())  // seer, clear LOS
	b.Yaw = -math.Pi / 2                                       // face +X toward the player at (30,0)
	s.Add(a)
	s.Add(b)

	g, err := squad.New("s1", "test-squad", []string{"squad-g1", "squad-g2"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AddGroup(g); err != nil {
		t.Fatal(err)
	}

	hostile := perception.Target{ID: "player", X: 30, Z: 0, Moving: true}
	now := time.Now()
	for i := 1; i <= 20; i++ {
		s.Step(now.Add(time.Duration(i)*50*time.Millisecond), .05, []perception.Target{hostile}, nil)
	}

	// g2 saw it: it must have shared the sighting into the group.
	tid, _, _, _ := g.Target()
	if tid != "player" {
		t.Fatalf("seer never shared the target into the group: shared=%q", tid)
	}
	// g1 is blind (wall + range): it must never pick up the player through its own
	// eyes, but the relay must still give it the shared knowledge and drive a chase.
	if a.Target != "player" {
		t.Fatalf("blind squadmate did not adopt the shared target, target=%q", a.Target)
	}
	if !a.Moving || a.X <= -19 {
		t.Fatalf("blind squadmate did not move toward the relayed target (x=%.2f moving=%v)", a.X, a.Moving)
	}
	switch a.State {
	case "chase", "investigate":
		// Both are valid "act on the last-known position" labels; what matters is
		// that the relay drove the blind member toward the shared sighting.
	default:
		t.Fatalf("blind squadmate should engage the shared target, state=%s", a.State)
	}
}
