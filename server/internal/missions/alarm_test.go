package missions

import (
	"math"
	"testing"
	"time"

	"github.com/project-mission/project-mission/server/internal/combat"
	"github.com/project-mission/project-mission/server/internal/locomotion"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

// alarmDefinition builds a minimal solo combat mission with an authored alarm
// block and one guard, so police-response behaviour is testable in isolation.
func alarmDefinition(t *testing.T, trigger, stepID string) Definition {
	t.Helper()
	definitions, err := Load("../../../content/missions")
	if err != nil {
		t.Fatal(err)
	}
	var base Definition
	for _, d := range definitions {
		if d.ID == "urban_patrol" {
			base = d
			break
		}
	}
	if base.ID == "" {
		t.Fatal("base mission missing")
	}
	base.Guards = base.Guards[:1]
	// Keep the authored guard position (a real offset from spawn) so the trace
	// from the player is well-defined. The player fires from the spawn point.
	// Rebuild a minimal valid step graph over the single remaining guard so
	// validation (which cross-checks elimination targets) passes.
	var elim *Step
	for i := range base.Steps {
		if base.Steps[i].Kind == "eliminate" {
			elim = &base.Steps[i]
			break
		}
	}
	if elim == nil {
		t.Fatal("base mission has no elimination step")
	}
	elim.Targets = []string{base.Guards[0].ID}
	elim.Dependencies = nil
	base.Steps = []Step{
		*elim,
		{ID: "extract", Title: "Extract", Kind: "reach", Roles: base.Roles, Position: base.Zone.Spawn, Radius: 1.5},
	}

	entries := []protocol.Vector{
		{X: base.Zone.Bounds.Max.X, Z: base.Zone.Bounds.Max.Z},
		{X: base.Zone.Bounds.Min.X, Z: base.Zone.Bounds.Max.Z},
	}
	weapon := base.Zone.Training.Weapons[0].ID
	base.Alarm = &Alarm{
		Trigger:    trigger,
		StepID:     stepID,
		ResponseMS: 200,
		IntervalMS: 300,
		MaxUnits:   3,
		Weapon:     weapon,
		Health:     90,
		Damage:     8,
		Range:      40,
		Speed:      2,
		Engage:     24,
		Entries:    entries,
	}
	if err := base.Validate(); err != nil {
		t.Fatalf("alarm definition must validate: %v", err)
	}
	return base
}

// A guard defeat on a guard_defeated alarm arms the police response: after the
// response delay the first unit spawns at an entry, flows into the guard list
// and snapshot, and converges on the player.
func TestAlarmPoliceSpawnOnGuardDefeat(t *testing.T) {
	d := alarmDefinition(t, "guard_defeated", "")
	e := newEncounter(d)
	if e == nil || e.alarm == nil || e.armed {
		t.Fatal("encounter must own the authored alarm and stay unarmed")
	}
	now := time.Now()
	position := protocol.Vector{}
	movement := locomotion.NewState(d.Zone.Movement)
	g := e.guards[0]
	// Fire toward the guard until it drops (robust to authored HP/damage).
	var armedAt time.Time
	for shot := 0; shot < 8 && !g.entity.Health.Dead; shot++ {
		dx, dz := g.entity.Position.X-position.X, g.entity.Position.Z-position.Z
		intent := combat.Intent{Action: "fire", Yaw: math.Atan2(-dx, -dz), Pitch: math.Atan2(-.30, math.Hypot(dx, dz))}
		t0 := now.Add(time.Duration(shot) * time.Second)
		if err := e.fire("owned", intent, position, locomotion.Flight{}, &movement, t0); err != nil {
			t.Fatal(err)
		}
		if e.armed {
			armedAt = t0
		}
	}
	if !g.entity.Health.Dead {
		t.Fatal("guard did not drop after repeated shots; alarm cannot arm")
	}
	if !e.armed {
		t.Fatal("guard defeat must arm the police alarm")
	}
	// Walk past the response delay and one interval from the arm moment.
	runTicks(t, e, "owned", position, 600*time.Millisecond, armedAt)
	police := 0
	for _, g2 := range e.guards {
		if len(g2.definition.ID) > 0 && g2.definition.ID != "guard_1" {
			t.Fatalf("unexpected authored guard definition post-spawn: %s", g2.definition.ID)
		}
		if g2.agent != nil && g2.agent.Kind == "guard" && g2.entity.ID != "enemy:guard_1" {
			police++
		}
	}
	if police == 0 {
		t.Fatal("no police unit spawned after response delay")
	}
	// The spawned unit is in the replicated snapshot.
	_, _, enemies, _ := e.snapshot(armedAt.Add(600 * time.Millisecond))
	hasPolice := false
	for _, en := range enemies {
		if en.ID != "enemy:guard_1" && en.Kind == "guard" {
			hasPolice = true
		}
	}
	if !hasPolice {
		t.Fatal("police unit missing from snapshot")
	}
	// The cap is respected over a long window past the arm moment.
	runTicks(t, e, "owned", position, 5*time.Second, armedAt)
	if e.spawned < 2 || e.spawned > 3 {
		t.Fatalf("police cap not respected: spawned %d of 3", e.spawned)
	}
}

// A step trigger arms the alarm only when the player reaches the named step,
// not on a guard defeat.
func TestAlarmStepTriggerArmsOnReachingSafe(t *testing.T) {
	d := alarmDefinition(t, "step", "clear_patrol")
	e := newEncounter(d)
	if e == nil || e.alarmStep == nil {
		t.Fatal("step alarm must resolve the named step")
	}
	now := time.Now()
	// The player is far from the step: the alarm stays down even after a kill.
	e.advance("owned", protocol.Vector{Z: 8}, locomotion.Flight{}, now)
	if e.armed {
		t.Fatal("alarm armed before reaching the step")
	}
	// Reaching the step's location arms it.
	step := d.Steps[0]
	for _, s := range d.Steps {
		if s.ID == d.Alarm.StepID {
			step = s
			break
		}
	}
	e.advance("owned", step.Position, locomotion.Flight{}, now.Add(50*time.Millisecond))
	if !e.armed {
		t.Fatal("stepping onto the alarm step must arm the police response")
	}
	// Police then spawn on the cadence.
	runTicks(t, e, "owned", step.Position, 600*time.Millisecond, now)
	if e.spawned == 0 {
		t.Fatal("no police spawned after step-triggered alarm")
	}
}

// Alarm content that violates bounds must be rejected at load validation.
func TestAlarmValidationRejectsUnsafeContent(t *testing.T) {
	d := alarmDefinition(t, "guard_defeated", "")
	bad := d
	bad.Alarm.MaxUnits = 0
	if err := bad.Validate(); err == nil {
		t.Fatal("zero max_units must be rejected")
	}
	bad = d
	bad.Alarm.Trigger = "banana"
	if err := bad.Validate(); err == nil {
		t.Fatal("unknown alarm trigger must be rejected")
	}
	bad = d
	bad.Alarm.Entries = []protocol.Vector{{X: 9999, Z: 9999}}
	if err := bad.Validate(); err == nil {
		t.Fatal("alarm entry outside bounds must be rejected")
	}
	bad = d
	bad.Alarm.StepID = "nope"
	if err := bad.Validate(); err == nil {
		t.Fatal("step trigger with unknown step must be rejected")
	}
}
