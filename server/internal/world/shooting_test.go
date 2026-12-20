package world

import (
	"context"
	"github.com/project-mission/project-mission/server/internal/combat"
	"github.com/project-mission/project-mission/server/internal/locomotion"
	"github.com/project-mission/project-mission/server/internal/protocol"
	"math"
	"testing"
	"time"
)

func TestShotgunDamagesWithEightPelletsAndOneCartridge(t *testing.T) {
	w, now := testWorld(t)
	a := joinTest(t, w, "shotgun", now)
	b := joinTest(t, w, "target", now)
	z := w.zones[a.zone]
	apply := func(s *Subscription, intent combat.Intent, at time.Time) {
		t.Helper()
		if err := w.apply(command{ctx: context.Background(), kind: "combat", sub: s, combat: intent}, at).err; err != nil {
			t.Fatal(err)
		}
	}
	apply(a, combat.Intent{Action: "deploy"}, now)
	apply(b, combat.Intent{Action: "deploy"}, now)
	z.players[a.character].entity.Position = protocol.Vector{X: 30, Z: -24}
	z.players[b.character].entity.Position = protocol.Vector{X: 30, Z: -28}
	z.players[b.character].entity.Health.ProtectedUntil = 0
	apply(a, combat.Intent{Action: "switch", Weapon: "sg8"}, now)
	drain(a)
	drain(b)
	apply(a, combat.Intent{Action: "fire", Pitch: math.Atan2(-.35, 4)}, now.Add(time.Second))
	var state *combat.State
	var shot *combat.ShotEvent
	for _, frame := range drain(a) {
		if frame.Combat != nil {
			state = frame.Combat
		}
		if frame.Shot != nil {
			shot = frame.Shot
		}
	}
	if state == nil || shot == nil || state.Shots != 1 || state.Ammo != state.Capacity-1 || len(shot.Rays) != 8 || state.Damage != 70 || z.players[b.character].entity.Health.HP != 30 {
		t.Fatalf("shotgun cartridge/state/health mismatch: state=%+v shot=%+v hp=%d", state, shot, z.players[b.character].entity.Health.HP)
	}
}

func TestAuthoritativeDamageHeadshotDeathRespawnAndPrivateAmmo(t *testing.T) {
	w, now := testWorld(t)
	a := joinTest(t, w, "shooter", now)
	b := joinTest(t, w, "victim", now)
	z := w.zones[a.zone]
	commandAt := func(s *Subscription, i combat.Intent, at time.Time) error {
		return w.apply(command{ctx: context.Background(), kind: "combat", sub: s, combat: i}, at).err
	}
	for _, s := range []*Subscription{a, b} {
		if err := commandAt(s, combat.Intent{Action: "deploy"}, now); err != nil {
			t.Fatal(err)
		}
		drain(s)
	}
	pa, pb := z.players[a.character], z.players[b.character]
	pa.entity.Position = protocol.Vector{X: 30, Z: -24}
	pb.entity.Position = protocol.Vector{X: 30, Z: -28}
	pb.entity.Health.ProtectedUntil = 0
	if err := commandAt(a, combat.Intent{Action: "fire"}, now); err != nil {
		t.Fatal(err)
	}
	if commandAt(b, combat.Intent{Action: "deploy"}, now.Add(time.Millisecond)) == nil {
		t.Fatal("redeploy healed an active combatant")
	}
	if pb.entity.Health.HP != 75 {
		t.Fatal("body damage", pb.entity.Health)
	}
	for _, m := range drain(b) {
		if m.Combat != nil || len(m.Gunsmith) > 0 {
			t.Fatal("private state leaked")
		}
		if m.Shot == nil {
			t.Fatal("missing shared shot")
		}
	}
	if pa.training.Status(now).Ammo != 29 {
		t.Fatal("server ammo")
	}
	if err := commandAt(a, combat.Intent{Action: "fire", Pitch: math.Atan2(.2, 4)}, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if pb.entity.Health.HP != 25 {
		t.Fatal("head damage", pb.entity.Health)
	}
	if err := commandAt(a, combat.Intent{Action: "fire"}, now.Add(2*time.Second)); err != nil {
		t.Fatal(err)
	}
	if w.apply(command{ctx: context.Background(), kind: "input", sub: b, seq: 1, jump: true, move: protocol.Vector{X: 1}}, now.Add(2*time.Second)).err == nil {
		t.Fatal("dead player moved or jumped")
	}
	if !pb.entity.Health.Dead {
		t.Fatal("no death")
	}
	if commandAt(b, combat.Intent{Action: "fire"}, now.Add(2*time.Second)) == nil {
		t.Fatal("dead player fired")
	}
	if commandAt(b, combat.Intent{Action: "deploy"}, now.Add(2*time.Second)) == nil {
		t.Fatal("death cooldown bypassed")
	}
	w.advanceLife(z, pb, now.Add(6*time.Second))
	if pb.entity.Health.Dead || pb.entity.Health.HP != 100 || pb.entity.Health.ProtectedUntil == 0 {
		t.Fatal("respawn", pb.entity.Health)
	}
	old := pa.entity.Aim
	if commandAt(a, combat.Intent{Action: "fire", Pitch: math.NaN()}, now.Add(8*time.Second)) == nil || pa.entity.Aim != old {
		t.Fatal("invalid intent mutated aim")
	}
}

func TestFiringWhileSprintingLandsShotAndDropsToRun(t *testing.T) {
	w, now := testWorld(t)
	a := joinTest(t, w, "sprint_shooter", now)
	z := w.zones[a.zone]
	commandAt := func(i combat.Intent, at time.Time) error {
		return w.apply(command{ctx: context.Background(), kind: "combat", sub: a, combat: i}, at).err
	}
	pa := z.players[a.character]
	pa.entity.Movement = locomotion.State{Mode: "sprint", Velocity: locomotion.Vector{Z: -6}, Stamina: 80}
	drain(a)
	// The very first shot from a full sprint must land: no sprint-to-fire block.
	if err := commandAt(combat.Intent{Action: "fire"}, now); err != nil {
		t.Fatal(err)
	}
	var state *combat.State
	for _, m := range drain(a) {
		if m.Combat != nil {
			state = m.Combat
		}
	}
	if state == nil || state.Shots != 1 {
		t.Fatalf("firing while sprinting withheld the shot: %+v", state)
	}
	if pa.entity.Movement.Mode != "run" {
		t.Fatal("sprint did not drop to run on fire", pa.entity.Movement.Mode)
	}
	if pa.entity.Movement.FireRecovery <= 0 {
		t.Fatal("sprint-to-fire recovery was not armed", pa.entity.Movement)
	}
	// Recovery delays sprint re-entry but must never block a follow-up shot:
	// +150 ms is past the 110 ms weapon cadence yet inside the 200 ms recovery.
	if err := commandAt(combat.Intent{Action: "fire"}, now.Add(150*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	state = nil
	for _, m := range drain(a) {
		if m.Combat != nil {
			state = m.Combat
		}
	}
	if state == nil || state.Shots != 2 {
		t.Fatalf("fire recovery withheld a follow-up shot: %+v", state)
	}
	if pa.entity.Movement.FireRecovery <= 0 {
		t.Fatal("recovery should still be counting", pa.entity.Movement)
	}
}

func TestGlassCracksBreakSnapshotAndWindowTraversal(t *testing.T) {
	w, now := testWorld(t)
	a := joinTest(t, w, "glass_shooter", now)
	b := joinTest(t, w, "glass_observer", now)
	z := w.zones[a.zone]
	p := z.players[a.character]
	var building Building
	for _, candidate := range z.cfg.Buildings {
		if candidate.ID == "cafe" {
			building = candidate
		}
	}
	opening := building.Windows[5]
	p.entity.Position = transformed(*opening.OutsideLanding, building.Position, building.Yaw)
	p.entity.Yaw = building.Yaw + math.Pi/2
	fire := func(at time.Time) {
		if err := w.apply(command{ctx: context.Background(), kind: "combat", sub: a, combat: combat.Intent{Action: "fire", Yaw: p.entity.Yaw}}, at).err; err != nil {
			t.Fatal(err)
		}
	}
	id := "cafe:window:5"
	if err := w.apply(command{ctx: context.Background(), kind: "traverse", sub: a, targetID: id + ":0"}, now).err; err == nil {
		t.Fatal("intact glass traversed")
	}
	fire(now)
	first := z.surfaces[id]
	if first.Hits != 1 || first.Broken || len(first.Cracks) != 1 {
		t.Fatal("missing cracks", first)
	}
	for i := 1; i < 3; i++ {
		fire(now.Add(time.Duration(i) * time.Second))
	}
	if !z.surfaces[id].Broken || first.Broken || len(first.Cracks) != 1 {
		t.Fatal("destruction state/immutability")
	}
	for _, m := range drain(b) {
		if m.Combat != nil {
			t.Fatal("ammo leaked")
		}
	}
	w.snapshot(z.players[b.character], now.Add(4*time.Second))
	found := false
	for _, m := range drain(b) {
		for _, s := range m.Surfaces {
			if s.ID == id && s.Broken {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("reconnect snapshot forgot broken glass")
	}
	if err := w.apply(command{ctx: context.Background(), kind: "traverse", sub: a, targetID: id + ":0"}, now.Add(5*time.Second)).err; err != nil {
		t.Fatal("broken window vault rejected", err)
	}
	for i := 0; i < 20; i++ {
		z.advanceTraversal(p)
	}
	inside := transformed(*opening.InsideLanding, building.Position, building.Yaw)
	if math.Hypot(p.entity.Position.X-inside.X, p.entity.Position.Z-inside.Z) > .01 || p.entity.Pose != nil {
		t.Fatal("stuck at frame", p.entity)
	}
}

func TestProtectionReportsZeroDamageAndAttackEndsImmunity(t *testing.T) {
	w, now := testWorld(t)
	a := joinTest(t, w, "protected_a", now)
	b := joinTest(t, w, "protected_b", now)
	z := w.zones[a.zone]
	for _, s := range []*Subscription{a, b} {
		if err := w.deploy(z, z.players[s.character], now); err != nil {
			t.Fatal(err)
		}
		drain(s)
	}
	pa, pb := z.players[a.character], z.players[b.character]
	pa.entity.Position = protocol.Vector{X: 30, Z: -24}
	pb.entity.Position = protocol.Vector{X: 30, Z: -28}
	if err := w.apply(command{ctx: context.Background(), kind: "combat", sub: a, combat: combat.Intent{Action: "fire"}}, now).err; err != nil {
		t.Fatal(err)
	}
	if pa.entity.Health.ProtectedUntil != 0 || pb.entity.Health.HP != 100 || pa.training.Status(now).Damage != 0 {
		t.Fatal("immunity/feedback", pa.entity.Health, pb.entity.Health, pa.training.Status(now))
	}
	if err := w.apply(command{ctx: context.Background(), kind: "combat", sub: b, combat: combat.Intent{Action: "fire", Yaw: math.Pi}}, now).err; err != nil {
		t.Fatal(err)
	}
	if pb.entity.Health.ProtectedUntil != 0 || pa.entity.Health.HP != 75 {
		t.Fatal("attacking retained immunity", pa.entity.Health, pb.entity.Health)
	}
}

func TestAcceptedShotKeepsFullFacingWhileStrafing(t *testing.T) {
	for _, yaw := range []float64{-math.Pi, -math.Pi / 2, 0, math.Pi / 2, math.Pi - .01} {
		w, now := testWorld(t)
		sub := joinTest(t, w, "angle", now)
		p := w.zones[sub.zone].players[sub.character]
		p.move = protocol.Vector{X: 1}
		p.movement = &locomotion.Intent{Stance: "run"}
		p.inputAt = now
		if err := w.apply(command{ctx: context.Background(), kind: "combat", sub: sub, combat: combat.Intent{Action: "fire", Yaw: yaw}}, now).err; err != nil {
			t.Fatal(err)
		}
		w.step(now.Add(TickInterval))
		if math.Abs(p.entity.Yaw-yaw) > 1e-9 {
			t.Fatalf("shot angle changed under strafe: got %f want %f", p.entity.Yaw, yaw)
		}
		w.step(now.Add(200 * time.Millisecond))
		if math.Abs(p.entity.Yaw+math.Pi/2) > 1e-9 {
			t.Fatal("walking facing did not resume after accepted fire expired", p.entity.Yaw)
		}
	}
}
