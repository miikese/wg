package world

import (
	"context"
	"math"
	"testing"

	"github.com/project-mission/project-mission/server/internal/locomotion"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

func TestAirborneGripClimbAndRoofSupport(t *testing.T) {
	w, now := testWorld(t)
	sub := joinTest(t, w, "climber", now)
	z := w.zones[sub.zone]
	p := z.players[sub.character]
	p.entity.Position = protocol.Vector{X: 18, Z: -4.55}
	p.entity.Yaw = 0
	p.movement = &locomotion.Intent{Stance: "run", Grab: true}
	z.tryGrip(p)
	if p.entity.Movement.Ledge.ID != "" {
		t.Fatal("grounded grip bypassed jump")
	}
	p.entity.Flight = locomotion.Flight{Height: .35}
	z.tryGrip(p)
	if p.entity.Movement.Ledge.ID != "climbing_crate:ledge:0" || p.entity.Pose.Kind != "hang" {
		t.Fatal(p.entity)
	}
	if err := z.climbLedge(p); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		if z.advanceTraversal(p) {
			continue
		}
		break
	}
	if math.Abs(p.entity.Flight.Height-2.2) > 1e-6 || p.entity.Movement.Traversal.RouteID != "" || z.cfg.groundAt(p.entity.Position, 2.2) != 2.2 {
		t.Fatal("climb did not land on real support", p.entity)
	}
	// A cafe roof is catchable only at its actual hand reach and safely supports landing.
	b := z.cfg.Buildings[0]
	for _, candidate := range z.cfg.Buildings {
		if candidate.ID == "cafe" {
			b = candidate
		}
	}
	l := ledge{b.ID, b.Position, b.Footprint, b.Yaw, b.Height + b.Roof.Thickness}
	start, _, _, normal := l.approach(b.Position, 0, radiusFor(z.cfg))
	p.entity.Position = start
	p.entity.Yaw = math.Atan2(normal.X, normal.Z)
	p.entity.Movement.TraversalCooldown = 0
	p.entity.Flight = locomotion.Flight{Height: l.height - z.cfg.Climbing.Reach}
	z.tryGrip(p)
	if p.entity.Movement.Ledge.ID == "" {
		t.Fatal("roof grip rejected")
	}
	if err := z.climbLedge(p); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		z.advanceTraversal(p)
	}
	if z.cfg.groundAt(p.entity.Position, l.height) != l.height {
		t.Fatal("roof landing lost its floor")
	}
	if err := w.apply(command{ctx: context.Background(), kind: "input", sub: sub, seq: 1, move: protocol.Vector{}}, now).err; err != nil {
		t.Fatal(err)
	}
}

func TestGripRejectsUnreachableAndTimesOut(t *testing.T) {
	w, now := testWorld(t)
	sub := joinTest(t, w, "hanger", now)
	z := w.zones[sub.zone]
	p := z.players[sub.character]
	p.entity.Position = protocol.Vector{X: 18, Z: -4.55}
	p.entity.Yaw = 0
	p.movement = &locomotion.Intent{Stance: "run", Grab: true}
	p.entity.Flight = locomotion.Flight{Height: 1.5}
	z.tryGrip(p)
	if p.entity.Movement.Ledge.ID != "" {
		t.Fatal("gripped above hand reach")
	}
	p.entity.Flight = locomotion.Flight{Height: .35}
	p.entity.Yaw = math.Pi
	z.tryGrip(p)
	if p.entity.Movement.Ledge.ID != "" {
		t.Fatal("gripped behind player")
	}
	p.entity.Yaw = 0
	z.tryGrip(p)
	if p.entity.Movement.Ledge.ID == "" {
		t.Fatal("valid grip missing")
	}
	p.entity.Movement.Ledge.Remaining = .01
	if z.advanceHang(p) || p.entity.Movement.Ledge.ID != "" || p.entity.Flight.Velocity >= 0 {
		t.Fatal("hang timeout did not release grip")
	}
	// Repeated requests cannot spend time or stamina without a fixed world tick.
	p.entity.Movement.TraversalCooldown = 0
	p.entity.Flight = locomotion.Flight{Height: .35}
	z.tryGrip(p)
	stamina := p.entity.Movement.Stamina
	for i := 0; i < 100; i++ {
		z.tryGrip(p)
	}
	if p.entity.Movement.Stamina != stamina {
		t.Fatal("replayed grip cost/advanced hang")
	}
	z.advanceHang(p)
	if p.entity.Movement.Stamina >= stamina {
		t.Fatal("hang did not consume fixed-step stamina")
	}
}

func TestJumpInputClimbsHeldLedge(t *testing.T) {
	w, now := testWorld(t)
	sub := joinTest(t, w, "jump_climber", now)
	z := w.zones[sub.zone]
	p := z.players[sub.character]
	p.entity.Position = protocol.Vector{X: 18.5, Z: -4.55}
	p.entity.Flight = locomotion.Flight{Height: .35}
	p.entity.Yaw = 0
	p.movement = &locomotion.Intent{Stance: "run", Grab: true}
	z.tryGrip(p)
	if p.entity.Movement.Ledge.ID == "" {
		t.Fatal("grip missing")
	}
	if err := w.apply(command{ctx: context.Background(), kind: "input", sub: sub, seq: 1, jump: true, move: protocol.Vector{}, movement: &locomotion.Intent{Stance: "run", Grab: true}}, now).err; err != nil {
		t.Fatal(err)
	}
	if p.entity.Movement.Mode != "climb" {
		t.Fatal("jump did not climb", p.entity.Movement)
	}
}
