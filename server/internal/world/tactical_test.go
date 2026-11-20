package world

import (
	"context"
	"errors"
	"github.com/project-mission/project-mission/server/internal/locomotion"
	"github.com/project-mission/project-mission/server/internal/protocol"
	"math"
	"testing"
)

func TestTacticalCollisionPublicationAndAbuse(t *testing.T) {
	w, now := testWorld(t)
	a, b := joinTest(t, w, "operator", now), joinTest(t, w, "observer", now)
	z := w.zones["hub"]
	p := z.players[a.character]
	z.collision = NewCollisionGrid([]Collider{{ID: "wall", Kind: "fence", Shape: "box", Position: protocol.Vector{X: .6}, Size: protocol.Vector{X: .02, Z: 8}}}, .4, 4)
	intent := &locomotion.Intent{Stance: "run", Dodge: &locomotion.Vector{X: 1}}
	for seq := uint64(1); seq <= 100; seq++ {
		if r := w.apply(command{ctx: context.Background(), kind: "input", sub: a, seq: seq, movement: intent}, now); r.err != nil {
			t.Fatal(r.err)
		}
	}
	if p.entity.Position != (protocol.Vector{}) || p.entity.Movement.Stamina != 100 {
		t.Fatal("packet flood advanced movement")
	}
	if r := w.apply(command{ctx: context.Background(), kind: "input", sub: a, seq: 101, movement: &locomotion.Intent{Stance: "run"}}, now); r.err != nil {
		t.Fatal(r.err)
	}
	for n := 1; n <= 4; n++ {
		w.step(now.Add(TickInterval))
		drain(a)
	}
	if p.entity.Position.X > .19+1e-8 || p.entity.Movement.Mode != "dodge" || math.Abs(p.entity.Movement.Velocity.X) > 1e-7 {
		t.Fatal("dodge crossed wall or stored momentum", p.entity)
	}
	seen := false
	for _, m := range drain(b) {
		for _, e := range append(m.Added, m.Updated...) {
			if e.ID == a.character && e.Movement.Mode == "dodge" && e.Movement.Stamina < 100 {
				seen = true
			}
		}
	}
	if !seen {
		t.Fatal("observer missing authoritative state")
	}
	before := p.entity.Movement
	if r := w.apply(command{ctx: context.Background(), kind: "input", sub: a, seq: 100, movement: intent}, now); !errors.Is(r.err, ErrSequence) || p.entity.Movement != before {
		t.Fatal("replay changed cooldown")
	}
	w.step(now.Add(10 * TickInterval))
	if p.entity.Movement.Velocity != (locomotion.Vector{}) || p.entity.Movement.Remaining != 0 {
		t.Fatal("expired input kept evading")
	}
}

func TestTacticalTransferCannotRefundActions(t *testing.T) {
	w, now := houseWorld(t)
	s := homeJoin(t, w, "traveler", now)
	p := w.zones["hub"].players[s.character]
	p.entity.Movement = locomotion.State{Mode: "dodge", Velocity: locomotion.Vector{X: 10.2}, Stamina: 40, Remaining: .3, DodgeCooldown: 1, SlideCooldown: .5, Exhausted: true}
	w.transfer(p, "hub", protocol.Vector{}, "exited", s.homeID, now)
	state := p.entity.Movement
	if state.Stamina != 40 || state.DodgeCooldown != 1 || state.SlideCooldown != .5 || !state.Exhausted || state.Velocity != (locomotion.Vector{}) || state.Remaining != 0 {
		t.Fatal("portal refunded action or retained momentum", state)
	}
}
