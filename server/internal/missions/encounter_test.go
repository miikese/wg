package missions

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math"
	"testing"
	"time"

	"github.com/project-mission/project-mission/server/internal/combat"
	"github.com/project-mission/project-mission/server/internal/locomotion"
	"github.com/project-mission/project-mission/server/internal/protocol"
	"github.com/project-mission/project-mission/server/internal/world"
)

func patrol(t *testing.T) Definition {
	t.Helper()
	definitions, err := Load("../../../content/missions")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range definitions {
		if d.ID == "urban_patrol" {
			return d
		}
	}
	t.Fatal("combat mission missing")
	return Definition{}
}

func TestEncounterDamageAmmunitionEliminationAndSnapshotIsolation(t *testing.T) {
	d := patrol(t)
	e := newEncounter(d)
	now := time.Now()
	position := protocol.Vector{}
	movement := locomotion.NewState(d.Zone.Movement)
	for shot := 0; shot < 3; shot++ {
		g := e.guards[0]
		dx, dz := g.entity.Position.X-position.X, g.entity.Position.Z-position.Z
		intent := combat.Intent{Action: "fire", Yaw: math.Atan2(-dx, -dz), Pitch: math.Atan2(-.30, math.Hypot(dx, dz))}
		if err := e.fire("owned", intent, position, locomotion.Flight{}, &movement, now.Add(time.Duration(shot)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	state, health, enemies, events := e.snapshot(now.Add(3 * time.Second))
	if state.Ammo != 27 || state.Shots != 3 || state.Damage != 25 || state.Kills != 1 || !enemies[0].Health.Dead || health.HP != 100 || len(events) != 3 {
		t.Fatalf("invalid accepted combat state: %+v", state)
	}
	if !e.complete([]string{"guard_1"}) || e.complete([]string{"guard_1", "guard_2"}) {
		t.Fatal("elimination progress trusts something other than enemy deaths")
	}
	enemies[0].Health.HP = 999
	events[0].Impacts[0].Damage = 999
	_, _, again, againEvents := e.snapshot(now)
	if again[0].Health.HP != 0 || againEvents[0].Impacts[0].Damage == 999 {
		t.Fatal("published snapshots share mutable combat state")
	}
	if err := e.fire("owned", combat.Intent{Action: "deploy"}, position, locomotion.Flight{}, &movement, now); err == nil {
		t.Fatal("redeploy healed a combat mission")
	}
}

// runTicks advances an encounter like the simulation owner does: 20 Hz over a
// wall-clock timeline, so AI reaction delays and FSM grace periods elapse.
func runTicks(t *testing.T, e *encounter, player string, position protocol.Vector, duration time.Duration, start time.Time) {
	t.Helper()
	ticks := int(duration / (50 * time.Millisecond))
	for i := 0; i < ticks; i++ {
		e.advance(player, position, locomotion.Flight{}, start.Add(time.Duration(i)*50*time.Millisecond))
	}
}

func TestMissionGuardCannotShootThroughCover(t *testing.T) {
	d := patrol(t)
	d.Guards = d.Guards[:1]
	d.Guards[0].Position = protocol.Vector{}
	d.Guards[0].EngageDistance = 24
	d.Guards[0].Route = nil // stand in place facing +Z so perception sees the player
	d.Zone.Colliders = []world.Collider{{ID: "wall", Shape: "box", Kind: "building", Position: protocol.Vector{Z: 6}, Size: protocol.Vector{X: 8, Z: .5}, Height: 3, Material: "concrete"}}
	e := newEncounter(d)
	start := time.Now()
	runTicks(t, e, "owned", protocol.Vector{Z: 12}, 3*time.Second, start)
	// Line of sight is blocked by the wall: the guard must not fire at the
	// player at all (no wall-hacks). Any event that exists must hit the wall,
	// not the player behind it.
	if e.health.HP != 100 {
		t.Fatal("guard shot through cover", e.health)
	}
	for _, ev := range e.events {
		for _, im := range ev.Impacts {
			if im.Victim == "owned" {
				t.Fatal("guard shot through cover")
			}
		}
	}
	d.Zone.Colliders = nil
	e = newEncounter(d)
	runTicks(t, e, "owned", protocol.Vector{Z: 12}, 3*time.Second, start)
	// A visible guard connects: the player took server-configured damage. The
	// exact total depends on AI cadence (interval 1500ms), so assert a hit.
	if e.health.HP >= 100 {
		t.Fatal("visible guard failed to deal server-configured damage", e.health)
	}
}

func TestEncounterFeedbackReportsActualHealthLostOnLethalHits(t *testing.T) {
	d := patrol(t)
	e := newEncounter(d)
	e.guards[0].entity.Health.HP = 13
	g := e.guards[0]
	now := time.Now()
	movement := locomotion.NewState(d.Zone.Movement)
	intent := combat.Intent{Action: "fire", Yaw: math.Atan2(-g.entity.Position.X, -g.entity.Position.Z), Pitch: math.Atan2(-.3, math.Hypot(g.entity.Position.X, g.entity.Position.Z))}
	if err := e.fire("owned", intent, protocol.Vector{}, locomotion.Flight{}, &movement, now); err != nil {
		t.Fatal(err)
	}
	state, _, enemies, events := e.snapshot(now)
	if state.Damage != 13 || !enemies[0].Health.Dead || events[0].Impacts[0].Damage != 13 {
		t.Fatalf("lethal feedback exceeded remaining enemy health: %+v", state)
	}
	d.Guards = d.Guards[:1]
	d.Guards[0].Position = protocol.Vector{}
	d.Guards[0].EngageDistance = 24
	d.Guards[0].Route = nil // face +Z toward the player so perception engages
	d.Zone.Colliders = nil
	e = newEncounter(d)
	e.health.HP = 3
	// Reaction delay: the guard must observe, react and fire, so run a short
	// 20 Hz sequence rather than a single tick.
	runTicks(t, e, "owned", protocol.Vector{Z: 12}, 3*time.Second, time.Now())
	if e.health.HP != 0 || !e.health.Dead || e.events[0].Impacts[0].Damage != 3 {
		t.Fatal("incoming lethal feedback exceeded remaining player health")
	}
}

func TestCombatMissionRejectsForgedOwnershipAndObjectiveCompletion(t *testing.T) {
	d := patrol(t)
	m := &Manager{ctx: context.Background(), clock: fixedClock{"day"}, logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	i := newInstance(m, "player", "owned", "run", d)
	i.state = "running"
	h := &Handle{instance: i, messages: make(chan State, 32)}
	i.attached = h
	intent := combat.Intent{Action: "fire"}
	if err := i.apply(command{ctx: m.ctx, kind: "combat", handle: &Handle{}, combat: &intent}, time.Now()).err; !errors.Is(err, ErrNotFound) {
		t.Fatal("forged combat lease", err)
	}
	if err := i.apply(command{ctx: m.ctx, kind: "interact", handle: h, step: "clear_patrol"}, time.Now()).err; !errors.Is(err, ErrObjective) {
		t.Fatal("client completed an elimination objective", err)
	}
	bad := patrol(t)
	bad.Guards[0].Damage = -1
	if bad.Validate() == nil {
		t.Fatal("unsafe enemy damage accepted")
	}
	bad = patrol(t)
	bad.Steps[0].Targets = []string{"foreign_guard"}
	if bad.Validate() == nil {
		t.Fatal("foreign elimination target accepted")
	}
}
