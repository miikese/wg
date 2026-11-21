package world

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/project-mission/project-mission/server/internal/locomotion"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

func traversalFixture(t *testing.T) (*World, *Subscription, locomotion.TraversalRoute, time.Time) {
	t.Helper()
	w, now := testWorld(t)
	sub := joinTest(t, w, "climber", now)
	z := w.zones["hub"]
	var route locomotion.TraversalRoute
	for _, r := range z.cfg.routes() {
		if r.Kind == "vault" {
			route = r
			break
		}
	}
	if route.ID == "" {
		t.Fatal("missing content window")
	}
	p := z.players[sub.character]
	p.entity.Position = protocol.Vector{X: route.Start.X, Z: route.Start.Z}
	p.entity.Yaw = math.Atan2(route.Start.X-route.End.X, route.Start.Z-route.End.Z)
	return w, sub, route, now
}

func TestTraversalAuthorityAndObserver(t *testing.T) {
	w, sub, r, now := traversalFixture(t)
	observer := joinTest(t, w, "watcher", now)
	z := w.zones["hub"]
	z.players[observer.character].entity.Position = z.players[sub.character].entity.Position
	z.cfg.SnapshotHz = 5
	p := z.players[sub.character]
	start := p.entity.Position
	if result := w.apply(command{ctx: context.Background(), kind: "traverse", sub: sub, targetID: r.ID}, now); result.err != nil {
		t.Fatal(result.err)
	}
	if p.entity.Position != start || p.entity.Pose.Kind != "vault" {
		t.Fatal("request teleported or omitted pose")
	}
	for seq := uint64(1); seq <= 100; seq++ {
		if result := w.apply(command{ctx: context.Background(), kind: "input", sub: sub, seq: seq, move: protocol.Vector{X: 1}, jump: true}, now); result.err != nil {
			t.Fatal(result.err)
		}
	}
	if p.entity.Position != start || p.entity.Flight.Height != 0 {
		t.Fatal("packet flood advanced traversal")
	}
	for i := 1; i <= 18; i++ {
		previous := p.entity.Position
		w.step(now.Add(time.Duration(i) * TickInterval))
		if math.Hypot(previous.X-p.entity.Position.X, previous.Z-p.entity.Position.Z) > .2 {
			t.Fatal("path teleported")
		}
		messages := drain(observer)
		seen := false
		for _, m := range messages {
			for _, e := range append(m.Added, m.Updated...) {
				if e.ID == sub.character {
					seen = true
					if i < 18 && (e.Pose == nil || e.Pose.Kind != "vault") {
						t.Fatal("observer lost traversal pose")
					}
				}
			}
		}
		if !seen {
			t.Fatalf("missing per-tick traversal publication at %d", i)
		}
		drain(sub)
	}
	if math.Hypot(p.entity.Position.X-r.End.X, p.entity.Position.Z-r.End.Z) > 1e-8 || p.entity.Pose != nil || p.entity.Flight.Height != 0 {
		t.Fatal("unsafe or unfinished landing", p.entity)
	}
	w.step(now.Add(time.Second))
	if p.entity.Position != (protocol.Vector{X: r.End.X, Z: r.End.Z}) {
		t.Fatal("ignored input resumed without fresh intent")
	}
}

func TestTraversalRejectsUnsafeRequests(t *testing.T) {
	for _, name := range []string{"closed", "narrow", "sill", "landing", "too far", "wrong facing", "airborne", "unknown"} {
		t.Run(name, func(t *testing.T) {
			w, sub, r, now := traversalFixture(t)
			z := w.zones["hub"]
			p := z.players[sub.character]
			id := r.ID
			switch name {
			case "closed", "narrow", "sill":
				for i := range z.cfg.Buildings {
					for j := range z.cfg.Buildings[i].Windows {
						o := &z.cfg.Buildings[i].Windows[j]
						if o.Traversable {
							switch name {
							case "closed":
								o.Open = false
							case "narrow":
								o.Size.Width = .79
							case "sill":
								o.SillHeight = 1.3
							}
						}
					}
				}
			case "landing":
				z.cfg.Colliders = append(z.cfg.Colliders, Collider{ID: "blocked", Shape: "box", Kind: "crate", Position: protocol.Vector{X: r.End.X, Z: r.End.Z}, Size: protocol.Vector{X: 1, Z: 1}, Height: 2})
			case "too far":
				p.entity.Position.X += 2
			case "wrong facing":
				p.entity.Yaw += math.Pi
			case "airborne":
				p.entity.Flight.Height = .5
			case "unknown":
				id = "fake-window"
			}
			before := p.entity.Position
			if result := w.apply(command{ctx: context.Background(), kind: "traverse", sub: sub, targetID: id}, now); result.err == nil {
				t.Fatal("unsafe traversal accepted")
			}
			if p.entity.Position != before || p.entity.Pose != nil {
				t.Fatal("rejection changed player")
			}
		})
	}
}

func TestMantleLandingSupportsMovementAndJump(t *testing.T) {
	w, now := testWorld(t)
	sub := joinTest(t, w, "climber", now)
	z := w.zones["hub"]
	p := z.players[sub.character]
	var r locomotion.TraversalRoute
	for _, candidate := range z.cfg.routes() {
		if candidate.ID == "traversal_platform" {
			r = candidate
		}
	}
	p.entity.Position = protocol.Vector{X: r.Start.X, Z: r.Start.Z}
	p.entity.Yaw = 0
	if result := w.apply(command{ctx: context.Background(), kind: "traverse", sub: sub, targetID: r.ID}, now); result.err != nil {
		t.Fatal(result.err)
	}
	for i := 1; i <= 14; i++ {
		w.step(now.Add(time.Duration(i) * TickInterval))
		drain(sub)
	}
	if p.entity.Flight.Height != 1.2 || p.entity.Flight.Ground != 1.2 || p.entity.Pose != nil {
		t.Fatal("mantle did not land on crate", p.entity.Flight)
	}
	w.step(now.Add(time.Second))
	if p.entity.Flight.Height != 1.2 {
		t.Fatal("standing player fell through crate")
	}
	if result := w.apply(command{ctx: context.Background(), kind: "input", sub: sub, seq: 1, jump: true}, now.Add(time.Second)); result.err != nil {
		t.Fatal(result.err)
	}
	w.step(now.Add(time.Second + TickInterval))
	if p.entity.Flight.Height <= 1.2 {
		t.Fatal("could not jump from mantle landing")
	}
}

func TestTraversalInterruptedMembershipAndTransfer(t *testing.T) {
	for _, leave := range []bool{true, false} {
		w, sub, r, now := traversalFixture(t)
		p := w.zones["hub"].players[sub.character]
		if result := w.apply(command{ctx: context.Background(), kind: "traverse", sub: sub, targetID: r.ID}, now); result.err != nil {
			t.Fatal(result.err)
		}
		w.step(now.Add(TickInterval))
		if leave {
			w.remove(sub)
			if w.active[sub.character] != nil {
				t.Fatal("disconnect retained traversal")
			}
			if result := w.apply(command{ctx: context.Background(), kind: "traverse", sub: sub, targetID: r.ID}, now); !errors.Is(result.err, ErrClosed) {
				t.Fatal("stale subscription accepted")
			}
		} else {
			w.transfer(p, "hub", protocol.Vector{}, "exited", sub.homeID, now)
			if p.entity.Pose != nil || p.entity.Movement.Traversal.RouteID != "" || p.entity.Flight != (locomotion.Flight{}) {
				t.Fatal("transfer retained traversal")
			}
		}
	}
}

func TestTraversalContentRejectsBlockedLanding(t *testing.T) {
	c := testContent(t)
	z := &c.Zones[0]
	r := z.routes()[0]
	z.Colliders = append(z.Colliders, Collider{ID: "landing_block", Kind: "crate", Shape: "box", Position: protocol.Vector{X: r.End.X, Z: r.End.Z}, Size: protocol.Vector{X: 1, Z: 1}, Height: 2, Color: "626951"})
	if z.validateTraversal() == nil {
		t.Fatal("content admitted blocked landing")
	}
}

func TestMarkedWindowWidthBoundary(t *testing.T) {
	c := testContent(t)
	for _, b := range c.Zones[0].Buildings {
		for _, o := range b.Windows {
			if o.Traversable {
				o.Size.Width = .8
				if !openingValid(b, o, false, .4) {
					t.Fatal("0.8 m opening should fit 0.4 m player radius")
				}
				o.Size.Width = .79
				if openingValid(b, o, false, .4) {
					t.Fatal("narrow opening admitted")
				}
			}
		}
	}
}

func TestMantleCanWalkOffRaisedLanding(t *testing.T) {
	w, now := testWorld(t)
	sub := joinTest(t, w, "climber", now)
	z := w.zones["hub"]
	p := z.players[sub.character]
	p.entity.Position = protocol.Vector{X: 8, Z: -6.1}
	p.entity.Yaw = 0
	if result := w.apply(command{ctx: context.Background(), kind: "traverse", sub: sub, targetID: "traversal_platform"}, now); result.err != nil {
		t.Fatal(result.err)
	}
	for i := 1; i <= 14; i++ {
		w.step(now.Add(time.Duration(i) * TickInterval))
		drain(sub)
	}
	for i := 1; i <= 30; i++ {
		at := now.Add(time.Second + time.Duration(i)*TickInterval)
		if result := w.apply(command{ctx: context.Background(), kind: "input", sub: sub, seq: uint64(i), move: protocol.Vector{X: 1}, movement: &locomotion.Intent{Stance: "walk"}}, at); result.err != nil {
			t.Fatal(result.err)
		}
		w.step(at)
		drain(sub)
	}
	if p.entity.Position.X < 10.5 || p.entity.Flight.Height != 0 || p.entity.Flight.Ground != 0 {
		t.Fatal("player stuck at crate edge", p.entity.Position, p.entity.Flight)
	}
}
