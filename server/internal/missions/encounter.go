package missions

import (
	"errors"
	"math"
	"slices"
	"time"

	"github.com/project-mission/project-mission/server/internal/combat"
	"github.com/project-mission/project-mission/server/internal/locomotion"
	"github.com/project-mission/project-mission/server/internal/protocol"
	"github.com/project-mission/project-mission/server/internal/world"
)

// GuardDefinition is immutable mission content, not a client-controlled actor.
type GuardDefinition struct {
	ID             string          `json:"id"`
	Name           string          `json:"name"`
	Position       protocol.Vector `json:"position"`
	Weapon         string          `json:"weapon"`
	Health         int             `json:"health"`
	Damage         int             `json:"damage"`
	Speed          float64         `json:"speed"`
	Range          float64         `json:"range"`
	EngageDistance float64         `json:"engage_distance"`
	IntervalMS     int             `json:"interval_ms"`
}

type guard struct {
	definition GuardDefinition
	entity     protocol.Entity
	shot       uint64
	next       time.Time
}

// encounter lives on its mission owner's fixed tick; it starts no goroutines.
type encounter struct {
	zone    Zone
	guards  []*guard
	session *combat.Session
	health  combat.Health
	events  []combat.ShotEvent
	grid    *world.CollisionGrid
}

func validateGuards(d Definition) error {
	if d.Zone.Training == nil {
		if len(d.Guards) != 0 {
			return errors.New("guards require mission combat content")
		}
		return nil
	}
	if d.Type != "solo" || d.Zone.Training.Rules == nil || len(d.Guards) < 1 || len(d.Guards) > 12 {
		return errors.New("invalid solo combat encounter")
	}
	if err := d.Zone.Training.Validate(); err != nil {
		return err
	}
	ids := map[string]bool{}
	for _, c := range d.Zone.Colliders {
		if c.Shape != "box" || c.ID == "" || !contains(d.Zone.Bounds, c.Position) || !finiteRange(c.Size.X, .01, 40) || !finiteRange(c.Size.Z, .01, 40) || !finiteRange(c.Height, .1, 5) || !finiteRange(c.Yaw, -math.Pi, math.Pi) {
			return errors.New("invalid combat mission cover")
		}
	}
	for _, g := range d.Guards {
		if g.ID == "" || len(g.ID) > 64 || ids[g.ID] || g.Name == "" || len(g.Name) > 80 || !contains(d.Zone.Bounds, g.Position) || g.Health < 1 || g.Health > 1000 || g.Damage < 1 || g.Damage > 100 || !finiteRange(g.Speed, .1, 5) || !finiteRange(g.Range, 2, 100) || !finiteRange(g.EngageDistance, 1, g.Range) || g.IntervalMS < 300 || g.IntervalMS > 5000 {
			return errors.New("invalid mission guard")
		}
		if _, _, err := d.Zone.Training.Resolve(combat.Loadout{Weapon: g.Weapon}); err != nil {
			return err
		}
		ids[g.ID] = true
	}
	for _, s := range d.Steps {
		if s.Kind != "eliminate" {
			continue
		}
		if len(s.Targets) < 1 || len(s.Targets) > len(d.Guards) {
			return errors.New("invalid elimination objective")
		}
		seen := map[string]bool{}
		for _, id := range s.Targets {
			if !ids[id] || seen[id] {
				return errors.New("unknown or duplicate elimination target")
			}
			seen[id] = true
		}
	}
	return nil
}

func newEncounter(d Definition) *encounter {
	if d.Zone.Training == nil {
		return nil
	}
	e := &encounter{zone: d.Zone, session: combat.New(d.Zone.Training), health: combat.Health{HP: d.Zone.Training.Rules.MaxHealth, Maximum: d.Zone.Training.Rules.MaxHealth, Active: true}, grid: world.NewCollisionGrid(d.Zone.Colliders, .4, 4)}
	for _, g := range d.Guards {
		loadout := combat.Loadout{Weapon: g.Weapon}
		e.guards = append(e.guards, &guard{definition: g, entity: protocol.Entity{ID: "enemy:" + g.ID, Name: g.Name, Kind: "guard", Position: g.Position, Health: combat.Health{HP: g.Health, Maximum: g.Health, Active: true}, Equipment: &loadout}})
	}
	return e
}

func (e *encounter) gridFor(height float64) *world.CollisionGrid {
	if height < .05 {
		return e.grid
	}
	var colliders []world.Collider
	for _, c := range e.zone.Colliders {
		if c.Height > height+.01 {
			colliders = append(colliders, c)
		}
	}
	return world.NewCollisionGrid(colliders, .4, 4)
}

func (e *encounter) groundAt(position protocol.Vector, height float64) float64 {
	ground := 0.0
	for _, c := range e.zone.Colliders {
		dx, dz := position.X-c.Position.X, position.Z-c.Position.Z
		x, z := dx*math.Cos(c.Yaw)-dz*math.Sin(c.Yaw), dx*math.Sin(c.Yaw)+dz*math.Cos(c.Yaw)
		if height >= c.Height-.05 && math.Abs(x) <= c.Size.X/2 && math.Abs(z) <= c.Size.Z/2 {
			ground = max(ground, c.Height)
		}
	}
	return ground
}

func (e *encounter) surfaces(position protocol.Vector, height float64, player string, includePlayer bool) []combat.Surface {
	var result []combat.Surface
	for _, c := range e.zone.Colliders {
		material := c.Material
		if material == "" {
			material = "concrete"
		}
		result = append(result, combat.Surface{ID: c.ID, Material: material, Center: combat.Point{X: c.Position.X, Y: c.Height / 2, Z: c.Position.Z}, Half: combat.Point{X: c.Size.X / 2, Y: c.Height / 2, Z: c.Size.Z / 2}, Yaw: c.Yaw})
	}
	add := func(id string, p protocol.Vector, base float64) {
		for _, part := range []struct {
			name    string
			y, h, r float64
		}{{"head", 1.7, .18, .18}, {"body", 1.12, .4, .28}, {"limb", .42, .32, .22}} {
			result = append(result, combat.Surface{ID: id + ":" + part.name, Victim: id, Zone: part.name, Material: "flesh", Center: combat.Point{X: p.X, Y: base + part.y, Z: p.Z}, Half: combat.Point{X: part.r, Y: part.h, Z: part.r}})
		}
	}
	if includePlayer {
		add(player, position, height)
	} else {
		for _, g := range e.guards {
			if !g.entity.Health.Dead {
				add(g.entity.ID, g.entity.Position, 0)
			}
		}
	}
	return result
}

func (e *encounter) appendEvent(event combat.ShotEvent) {
	e.events = append(e.events, event)
	if len(e.events) > 16 {
		e.events = append([]combat.ShotEvent{}, e.events[len(e.events)-16:]...)
	}
}

func (e *encounter) fire(player string, intent combat.Intent, position protocol.Vector, flight locomotion.Flight, movement *locomotion.State, now time.Time) error {
	if e.health.Dead || !intent.Valid() || !slices.Contains([]string{"fire", "reload", "switch", "mode", "release"}, intent.Action) {
		return ErrState
	}
	// Firing lands immediately: sprint drops to a run and arms FireRecovery,
	// which delays re-entering sprint speed but never withholds the shot.
	if intent.Action == "fire" && e.zone.Movement != nil && (movement.Mode == "sprint" || movement.Mode == "tactical") {
		movement.FireRecovery = max(movement.FireRecovery, e.zone.Movement.SprintToFire)
		movement.Mode = "run"
	}
	before := e.session.Status(now).Shots
	state, err := e.session.Apply(e.zone.Training, intent, position.X, 1.5+flight.Height, position.Z, now, func(float64, float64, float64, float64) bool { return false })
	if err != nil {
		return ErrState
	}
	if state.Shots == before {
		return nil
	}
	w, _, _ := e.zone.Training.Resolve(state.Loadout)
	spread := w.Spread + min(1, math.Hypot(movement.Velocity.X, movement.Velocity.Z)/e.zone.Speed)*w.MoveSpread
	if movement.Mode == "aim" {
		spread *= .4
	}
	if flight.Height > flight.Ground+.05 {
		spread += w.AirSpread
	}
	seed := float64(state.Shots) * 2.399963229728653
	yaw, pitch := intent.Yaw+math.Sin(seed)*spread, intent.Pitch+math.Cos(seed*1.7)*spread
	origin := combat.Point{X: position.X, Y: 1.5 + flight.Height, Z: position.Z}
	rays, impacts := combat.TracePattern(origin, yaw, pitch, state.Shots, w, e.surfaces(position, flight.Height, player, false), e.zone.Training.Rules.Materials)
	hit, zone, damage, killed := "", "", 0, false
	for n := range impacts {
		impact := &impacts[n]
		for _, g := range e.guards {
			if impact.Victim != g.entity.ID {
				continue
			}
			if g.entity.Health.Dead {
				impact.Damage = 0
				continue
			}
			amount := impact.Damage
			if impact.Zone == "head" {
				amount = int(math.Round(float64(amount) * e.zone.Training.Rules.HeadMultiplier))
			} else if impact.Zone == "limb" {
				amount = int(math.Round(float64(amount) * e.zone.Training.Rules.LimbMultiplier))
			}
			amount = min(g.entity.Health.HP, amount)
			impact.Damage = amount
			damage += amount
			hit, zone = impact.ID, impact.Zone
			g.entity.Health.HP = max(0, g.entity.Health.HP-amount)
			if g.entity.Health.HP == 0 {
				g.entity.Health.Dead = true
				g.entity.Movement = locomotion.State{Mode: "idle"}
				killed = true
			}
		}
	}
	e.session.Confirm(hit, zone, damage, damage, killed)
	e.appendEvent(combat.ShotEvent{Shooter: player, Weapon: w.ID, Sequence: state.Shots, Origin: origin, Direction: rays[0], Rays: rays, Impacts: impacts})
	return nil
}

func (e *encounter) advance(player string, position protocol.Vector, flight locomotion.Flight, now time.Time) {
	e.session.FinishReload(e.zone.Training, now)
	if e.health.Dead {
		return
	}
	for _, g := range e.guards {
		if e.health.Dead {
			break
		}
		if g.entity.Health.Dead {
			continue
		}
		d := protocol.Vector{X: position.X - g.entity.Position.X, Z: position.Z - g.entity.Position.Z}
		distance := math.Hypot(d.X, d.Z)
		if distance < .01 || distance > g.definition.Range {
			g.entity.Movement = locomotion.State{Mode: "idle"}
			continue
		}
		g.entity.Yaw = math.Atan2(-d.X, -d.Z)
		if distance > g.definition.EngageDistance {
			before := g.entity.Position
			g.entity.Position = e.grid.Move(before, protocol.Vector{X: d.X / distance, Z: d.Z / distance}, g.definition.Speed*tickInterval.Seconds(), e.zone.Bounds)
			g.entity.Movement = locomotion.State{Mode: "run", Velocity: locomotion.Vector{X: (g.entity.Position.X - before.X) / tickInterval.Seconds(), Z: (g.entity.Position.Z - before.Z) / tickInterval.Seconds()}}
		} else {
			g.entity.Movement = locomotion.State{Mode: "aim"}
		}
		g.entity.Handling.Aim = true
		if now.Before(g.next) {
			continue
		}
		g.next = now.Add(time.Duration(g.definition.IntervalMS) * time.Millisecond)
		g.shot++
		w, _, _ := e.zone.Training.Resolve(*g.entity.Equipment)
		w.Damage = g.definition.Damage
		pitch := math.Atan2(flight.Height-.35, distance)
		origin := combat.Point{X: g.entity.Position.X, Y: 1.5, Z: g.entity.Position.Z}
		rays, impacts := combat.TracePattern(origin, g.entity.Yaw, pitch, g.shot, w, e.surfaces(position, flight.Height, player, true), e.zone.Training.Rules.Materials)
		for n := range impacts {
			impact := &impacts[n]
			if impact.Victim == player {
				impact.Damage = min(e.health.HP, impact.Damage)
				e.health.HP -= impact.Damage
				e.health.Dead = e.health.HP == 0
			}
		}
		g.entity.Handling.FireUntil = now.Add(140 * time.Millisecond).UnixMilli()
		g.entity.Aim = protocol.AimAngles{Yaw: g.entity.Yaw, Pitch: pitch}
		e.appendEvent(combat.ShotEvent{Shooter: g.entity.ID, Weapon: w.ID, Sequence: g.shot, Origin: origin, Direction: rays[0], Impacts: impacts})
	}
}

func (e *encounter) complete(ids []string) bool {
	for _, id := range ids {
		for _, g := range e.guards {
			if g.definition.ID == id && !g.entity.Health.Dead {
				return false
			}
		}
	}
	return true
}

func (e *encounter) snapshot(now time.Time) (combat.State, combat.Health, []protocol.Entity, []combat.ShotEvent) {
	entities := make([]protocol.Entity, 0, len(e.guards))
	for _, g := range e.guards {
		entity := g.entity
		if entity.Equipment != nil {
			equipment := *entity.Equipment
			entity.Equipment = &equipment
		}
		entities = append(entities, entity)
	}
	events := append([]combat.ShotEvent{}, e.events...)
	for i := range events {
		events[i].Impacts = append([]combat.Impact{}, events[i].Impacts...)
		events[i].Rays = append([]combat.Point{}, events[i].Rays...)
	}
	return e.session.Status(now), e.health, entities, events
}
