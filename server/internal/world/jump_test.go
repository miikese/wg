package world

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/project-mission/project-mission/server/internal/locomotion"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

func TestJumpAuthorityPublicationAndHeldIntent(t *testing.T) {
	w, now := testWorld(t)
	a, b := joinTest(t, w, "jumper", now), joinTest(t, w, "observer", now)
	p := w.zones["hub"].players[a.character]
	input := func(seq uint64, jump bool) error {
		return w.apply(command{ctx: context.Background(), kind: "input", sub: a, seq: seq, jump: jump}, now).err
	}
	for seq := uint64(1); seq <= 100; seq++ {
		if err := input(seq, true); err != nil {
			t.Fatal(err)
		}
	}
	if p.entity.Flight.Height != 0 || p.entity.Flight.Velocity != w.zones[a.zone].cfg.Jump.Speed {
		t.Fatal("input spam advanced simulation", p.entity.Flight)
	}
	w.step(now.Add(TickInterval))
	if math.Abs(p.entity.Flight.Height-(w.zones[a.zone].cfg.Jump.Speed*TickInterval.Seconds()-.5*w.zones[a.zone].cfg.Jump.Gravity*TickInterval.Seconds()*TickInterval.Seconds())) > 1e-9 || p.entity.Position != (protocol.Vector{}) {
		t.Fatal("wrong stationary takeoff", p.entity)
	}
	// Remember both queued immutable entities and owner feedback.
	var takeoff protocol.Entity
	for _, msg := range drain(b) {
		for _, e := range append(msg.Added, msg.Updated...) {
			if e.ID == a.character {
				takeoff = e
			}
		}
	}
	if takeoff.Flight != p.entity.Flight {
		t.Fatal("observer did not receive takeoff")
	}
	owner := drain(a)
	if len(owner) == 0 || owner[0].SelfFlight == nil || *owner[0].SelfFlight != p.entity.Flight {
		t.Fatal("owner feedback missing flight")
	}
	if err := input(100, false); !errors.Is(err, ErrSequence) || !p.jumpHeld {
		t.Fatal("replayed sequence altered jump state", err)
	}
	for n := 2; n <= 20; n++ {
		w.step(now.Add(TickInterval * 20))
	}
	if p.entity.Flight != (locomotion.Flight{}) {
		t.Fatal("gravity did not land after input expired")
	}
	landed := false
	for _, msg := range drain(b) {
		for _, e := range msg.Updated {
			if e.ID == a.character && e.Flight == (locomotion.Flight{}) {
				landed = true
			}
		}
	}
	if !landed || takeoff.Flight.Height == 0 {
		t.Fatal("missing landing or mutated queued takeoff")
	}
	if err := input(101, true); err != nil || p.entity.Flight != (locomotion.Flight{}) {
		t.Fatal("held intent repeated jump after landing", err)
	}
	if err := input(102, false); err != nil {
		t.Fatal(err)
	}
	if err := input(103, true); err != nil || p.entity.Flight.Velocity != w.zones[a.zone].cfg.Jump.Speed {
		t.Fatal("released jump could not take off again", err)
	}
}

func TestJumpReleasesSeatAndTransferResetsFlight(t *testing.T) {
	w, now := houseWorld(t)
	z := w.zones["hub"]
	z.indexSeats()
	id := "cafe:cafe_sofa:left"
	s := homeJoin(t, w, "jumper", now)
	p := z.players[s.character]
	p.entity.Position = z.seatTargets[id].position
	if r := w.apply(command{ctx: context.Background(), kind: "furniture_interact", sub: s, targetID: id}, now); r.err != nil {
		t.Fatal(r.err)
	}
	if r := w.apply(command{ctx: context.Background(), kind: "input", sub: s, seq: 1, jump: true}, now); r.err != nil {
		t.Fatal(r.err)
	}
	if p.entity.Pose != nil || z.occupants[id] != "" || p.entity.Flight.Velocity != z.cfg.Jump.Speed {
		t.Fatal("jump did not release occupied seat")
	}
	if r := w.apply(command{ctx: context.Background(), kind: "furniture_interact", sub: s, targetID: id}, now); !errors.Is(r.err, ErrInput) {
		t.Fatal("airborne character sat down", r.err)
	}
	w.transfer(p, "hub", protocol.Vector{}, "exited", s.homeID, now)
	if p.entity.Flight != (locomotion.Flight{}) || p.jumpHeld {
		t.Fatal("transfer retained flight")
	}
}

func TestJumpStillCollidesWithWalls(t *testing.T) {
	w, now := testWorld(t)
	s := joinTest(t, w, "jumper", now)
	z := w.zones["hub"]
	// A thin wall immediately in front of the trusted fixture spawn.
	z.cfg.Colliders = []Collider{{ID: "wall", Kind: "fence", Shape: "box", Position: protocol.Vector{X: .6}, Size: protocol.Vector{X: .1, Z: 4}, Height: 3}}
	z.collision = NewCollisionGrid(z.cfg.Colliders, .4, 4)
	if r := w.apply(command{ctx: context.Background(), kind: "input", sub: s, seq: 1, move: protocol.Vector{X: 1}, jump: true}, now); r.err != nil {
		t.Fatal(r.err)
	}
	for n := 1; n <= 5; n++ {
		w.step(now.Add(TickInterval))
	}
	p := z.players[s.character]
	if p.entity.Position.X > 0.15+1e-8 || p.entity.Flight.Height <= 0 {
		t.Fatal("jump bypassed wall or failed takeoff", p.entity)
	}
}
