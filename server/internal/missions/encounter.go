package missions

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"time"

	aicombat "github.com/project-mission/project-mission/server/internal/ai/combat"
	"github.com/project-mission/project-mission/server/internal/ai/host"
	"github.com/project-mission/project-mission/server/internal/ai/perception"
	"github.com/project-mission/project-mission/server/internal/combat"
	"github.com/project-mission/project-mission/server/internal/locomotion"
	"github.com/project-mission/project-mission/server/internal/protocol"
	"github.com/project-mission/project-mission/server/internal/world"
)

// GuardDefinition is immutable mission content, not a client-controlled actor.
type GuardDefinition struct {
	ID             string               `json:"id"`
	Name           string               `json:"name"`
	Position       protocol.Vector      `json:"position"`
	Weapon         string               `json:"weapon"`
	Health         int                  `json:"health"`
	Damage         int                  `json:"damage"`
	Speed          float64              `json:"speed"`
	Range          float64              `json:"range"`
	EngageDistance float64              `json:"engage_distance"`
	IntervalMS     int                  `json:"interval_ms"`
	Profile        string               `json:"profile,omitempty"`    // ai difficulty id; "normal" when empty
	Route          []protocol.Vector    `json:"route,omitempty"`      // optional patrol waypoints
	Appearance     *protocol.Appearance `json:"appearance,omitempty"` // server-authored NPC skin, never client-chosen
}

type guard struct {
	definition GuardDefinition
	entity     protocol.Entity
	agent      *host.Agent
}

type civilian struct {
	definition CivilianDefinition
	entity     protocol.Entity
	agent      *host.Agent
}

// encounter lives on its mission owner's fixed tick; it starts no goroutines.
type encounter struct {
	zone           Zone
	guards         []*guard
	civilians      []*civilian
	session        *combat.Session // nil when the mission has no combat training
	health         combat.Health   // Active only when a training block exists
	events         []combat.ShotEvent
	grid           *world.CollisionGrid
	ai             *host.System       // guards: perceive the player as a hostile
	civAI          *host.System       // civilians: hear gunfire, never see the player
	playerID       string             // set by fire/advance from trusted membership
	playerPosition protocol.Vector    // authoritative player position for guard ballistics
	shots          []perception.Noise // gunfire events for AI hearing this tick

	// Alarm escalation. alarm is the content-driven police-response rules (nil
	// when the mission has none). armed tracks whether the call has gone out;
	// nextSpawn and spawned bound the configured police response. Replicated
	// police are ordinary guards appended to e.guards, so snapshots and
	// elimination checks keep working unchanged.
	alarm     *Alarm
	armed     bool
	armedAt   time.Time
	nextSpawn time.Time
	spawned   int
	// alarmStep is the step that arms a step-triggered alarm when the player
	// reaches it (e.g. reaching the safe in a heist). Only set when
	// Alarm.Trigger == "step" and the step exists.
	alarmStep   *Step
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
		if g.Profile != "" && len(g.Profile) > 32 {
			return errors.New("invalid mission guard profile")
		}
		if err := validateGuardAppearance(g.Appearance); err != nil {
			return fmt.Errorf("guard %s: %w", g.ID, err)
		}
		seenRoute := map[string]bool{}
		for n, wp := range g.Route {
			key := fmt.Sprintf("%.3f,%.3f", wp.X, wp.Z)
			if len(g.Route) > 32 || !contains(d.Zone.Bounds, wp) || seenRoute[key] {
				return fmt.Errorf("invalid mission guard patrol waypoint %d", n)
			}
			seenRoute[key] = true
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
	if d.Zone.Training == nil && len(d.Guards) == 0 && len(d.Civilians) == 0 {
		return nil
	}
	e := &encounter{zone: d.Zone, grid: world.NewCollisionGrid(d.Zone.Colliders, .4, 4), alarm: d.Alarm}
	if d.Alarm != nil && d.Alarm.Trigger == "step" {
		for i := range d.Steps {
			if d.Steps[i].ID == d.Alarm.StepID {
				e.alarmStep = &d.Steps[i]
				break
			}
		}
	}
	if d.Zone.Training != nil {
		e.session = combat.New(d.Zone.Training)
		e.health = combat.Health{HP: d.Zone.Training.Rules.MaxHealth, Maximum: d.Zone.Training.Rules.MaxHealth, Active: true}
	}
	los := func(ax, az, bx, bz float64) bool {
		return e.grid.LineOfSight(protocol.Vector{X: ax, Z: az}, protocol.Vector{X: bx, Z: bz})
	}
	occupied := func(x, z float64) bool { return !e.grid.Clear(protocol.Vector{X: x, Z: z}, .4) }
	// Host engine: perception + FSM + fire discipline for every guard. The owner
	// (this encounter) resolves all ballistics through its own combat path.
	if len(d.Guards) > 0 {
		e.ai = host.NewSystem(host.Host{LOS: los, Occupied: occupied, OnFire: e.agentFire})
		for _, g := range d.Guards {
			loadout := combat.Loadout{Weapon: g.Weapon}
			w, _, _ := d.Zone.Training.Resolve(loadout)
			profile := host.DefaultProfile(g.Profile)
			// Authoritative damage stays the authored guard damage, not the shared
			// weapon damage, so existing mission tuning is preserved exactly.
			aw := &aicombat.Weapon{ID: w.ID, Interval: time.Duration(g.IntervalMS) * time.Millisecond, Reload: 3 * time.Second, Mag: w.Magazine, Damage: g.Damage, Range: g.Range}
			route := make([]host.Point, 0, len(g.Route))
			for _, p := range g.Route {
				route = append(route, host.Point{X: p.X, Z: p.Z})
			}
			agent := &host.Agent{ID: "enemy:" + g.ID, Name: g.Name, Kind: "guard", X: g.Position.X, Z: g.Position.Z, Health: g.Health, Max: g.Health, Profile: profile, Weapon: aw, Engage: g.EngageDistance, Route: route}
			if len(route) > 0 {
				agent.Yaw = facing(agent.X, agent.Z, route[0].X, route[0].Z)
			} else {
				agent.Yaw = math.Pi // face +Z by default
			}
			e.ai.Add(agent)
			entity := protocol.Entity{ID: "enemy:" + g.ID, Name: g.Name, Kind: "guard", Position: g.Position, Health: combat.Health{HP: g.Health, Maximum: g.Health, Active: true}, Equipment: &loadout}
			if g.Appearance != nil {
				appearance := *g.Appearance
				entity.Appearance = &appearance
			}
			e.guards = append(e.guards, &guard{definition: g, entity: entity, agent: agent})
		}
	}
	// Civilian host engine: civilians hear gunfire and flee, but never perceive
	// the player as a target — they get no hostile list, so they can only be
	// alarmed by server-authored noise. Their movement is applied by the owner
	// exactly like guards, so they walk their routes and flee on gunfire.
	if len(d.Civilians) > 0 {
		e.civAI = host.NewSystem(host.Host{LOS: los, Occupied: occupied})
		for _, c := range d.Civilians {
			profile := host.DefaultProfile(c.Profile)
			route := make([]host.Point, 0, len(c.Route))
			for _, p := range c.Route {
				route = append(route, host.Point{X: p.X, Z: p.Z})
			}
			// Civilians never take damage (they are never elimination targets and
			// guard fire cannot target them), so they keep a nominal full health
			// for host FSM purposes; their published entity is always alive.
			agent := &host.Agent{ID: "npc:" + c.ID, Name: c.Name, Kind: "civilian", X: c.Position.X, Z: c.Position.Z, Health: civilianHealth, Max: civilianHealth, Profile: profile, Route: route}
			if len(route) > 0 {
				agent.Yaw = facing(agent.X, agent.Z, route[0].X, route[0].Z)
			} else {
				agent.Yaw = math.Pi // face +Z by default
			}
			e.civAI.Add(agent)
			entity := protocol.Entity{ID: "npc:" + c.ID, Name: c.Name, Kind: "civilian", Position: c.Position, Health: combat.Health{HP: civilianHealth, Maximum: civilianHealth, Active: true}}
			if c.Appearance != nil {
				appearance := *c.Appearance
				entity.Appearance = &appearance
			}
			e.civilians = append(e.civilians, &civilian{definition: c, entity: entity, agent: agent})
		}
	}
	return e
}

// facing returns the world yaw (atan2(-dx,-dz)) from (x,z) toward (tx,tz).
func facing(x, z, tx, tz float64) float64 {
	dx, dz := tx-x, tz-z
	return math.Atan2(-dx, -dz)
}

// civilianHealth is the nominal full health of a civilian NPC: they never take
// damage in the current design, so the host FSM sees a healthy agent and the
// published entity stays alive for the whole run.
const civilianHealth = 100

// guardAssetKey mirrors the wardrobe catalog key constraint so a mission can
// only reference well-formed skin paths, never arbitrary replicates.
var guardAssetKey = regexp.MustCompile(`^[a-z0-9][a-z0-9_/-]{0,127}$`)

func validateGuardAppearance(a *protocol.Appearance) error {
	if a == nil {
		return nil
	}
	for _, slot := range []string{a.Head, a.Top, a.Bottom, a.Shoes, a.Accessory, a.Vest, a.FullSkin} {
		if slot != "" && !guardAssetKey.MatchString(slot) {
			return errors.New("invalid guard appearance key")
		}
	}
	return nil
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
	if e.session == nil {
		// A civilians-only (or otherwise non-combat) encounter has no combat
		// session: any fire/reload/switch intent is rejected, never a panic.
		return ErrState
	}
	if e.health.Dead || !intent.Valid() || !slices.Contains([]string{"fire", "reload", "switch", "mode", "release"}, intent.Action) {
		return ErrState
	}
	e.playerID = player
	e.playerPosition = position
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
			if g.agent != nil {
				g.agent.Health = g.entity.Health.HP
				// The guard is being shot at: it breaks for cover rather than
				// standing in the open. The player's origin is remembered as the
				// threat even without a clear sightline (locating incoming fire).
				g.agent.MarkUnderFire(now, 2500*time.Millisecond, position.X, position.Z)
				if g.entity.Health.HP == 0 {
					g.agent.Brain.SetDead(now)
				}
			}
			if g.entity.Health.HP == 0 {
				g.entity.Health.Dead = true
				g.entity.Movement = locomotion.State{Mode: "idle"}
				killed = true
				// A defeated guard raises the police alarm on heist missions.
				e.onGuardDefeated(now)
			}
		}
	}
	e.session.Confirm(hit, zone, damage, damage, killed)
	e.appendEvent(combat.ShotEvent{Shooter: player, Weapon: w.ID, Sequence: state.Shots, Origin: origin, Direction: rays[0], Rays: rays, Impacts: impacts})
	// The shot is audible to nearby AI: guards can investigate the source
	// without wall-hack vision, and armed guards hold their ground.
	e.shots = append(e.shots, perception.Noise{X: position.X, Z: position.Z, Radius: 35, At: now})
	return nil
}

func (e *encounter) advance(player string, position protocol.Vector, _ locomotion.Flight, now time.Time) {
	if e.session != nil {
		e.session.FinishReload(e.zone.Training, now)
	}
	if e.health.Active && e.health.Dead {
		return
	}
	e.playerID = player
	e.playerPosition = position
	// A step-triggered alarm arms when the player reaches the named step (e.g.
	// stepping into the safe room during a heist). The encounter holds the
	// step's authored geometry; the player position is authoritative.
	if !e.armed && e.alarmStep != nil {
		sp := e.alarmStep.Position
		if math.Hypot(position.X-sp.X, position.Z-sp.Z) <= e.alarmStep.Radius {
			e.armAlarm(now)
		}
	}
	// AI perception input: the single player as a hostile. Guards are
	// server-owned; the player's position is authoritative and never client-claimed.
	if e.ai != nil {
		targets := []perception.Target{{ID: player, X: position.X, Z: position.Z, Moving: true}}
		e.ai.Step(now, tickInterval.Seconds(), targets, e.shots)
	}
	// Civilians hear gunfire (server noise) but never see the player; each
	// civil system steps with the *same* noise list, which the owner clears
	// after both systems have consumed it.
	if e.civAI != nil {
		e.civAI.Step(now, tickInterval.Seconds(), nil, e.shots)
	}
	e.shots = e.shots[:0]

	// The owner applies collision and writes true positions back, then syncs
	// the replicated entity from the agent. Ballistics resolve in agentFire.
	for _, g := range e.guards {
		if g.agent == nil || g.entity.Health.Dead {
			continue
		}
		// Collision-clamp the agent's desired motion (MoveX/MoveZ set inside Step).
		if g.agent.Moving {
			old := protocol.Vector{X: g.agent.X, Z: g.agent.Z}
			moved := e.grid.Move(old, protocol.Vector{X: g.agent.MoveX, Z: g.agent.MoveZ}, g.agent.Speed*tickInterval.Seconds(), e.zone.Bounds)
			g.agent.SetPosition(moved.X, moved.Z)
			g.agent.Moving = false // owner consumed the intent
			g.entity.Movement = locomotion.State{Mode: "run", Velocity: locomotion.Vector{X: (g.agent.X - old.X) / tickInterval.Seconds(), Z: (g.agent.Z - old.Z) / tickInterval.Seconds()}}
		} else {
			g.entity.Movement = locomotion.State{Mode: "idle"}
		}
		g.entity.Yaw = g.agent.Yaw
		g.entity.Position = protocol.Vector{X: g.agent.X, Z: g.agent.Z}
		g.entity.Handling.Aim = g.agent.Firing || g.agent.State == "attack"
		g.entity.Aim = protocol.AimAngles{Yaw: g.agent.AimYaw, Pitch: g.agent.AimPitch}
		if g.agent.Firing {
			g.entity.Handling.FireUntil = now.Add(140 * time.Millisecond).UnixMilli()
		}
		e.annotate(&g.entity, g.agent, now)
	}
	// Civilian NPCs share the same movement/pose replication so clients render
	// them as live people; they have no aim or fire.
	for _, c := range e.civilians {
		if c.agent == nil || c.entity.Health.Dead {
			continue
		}
		if c.agent.Moving {
			old := protocol.Vector{X: c.agent.X, Z: c.agent.Z}
			moved := e.grid.Move(old, protocol.Vector{X: c.agent.MoveX, Z: c.agent.MoveZ}, c.agent.Speed*tickInterval.Seconds(), e.zone.Bounds)
			c.agent.SetPosition(moved.X, moved.Z)
			c.agent.Moving = false // owner consumed the intent
			c.entity.Movement = locomotion.State{Mode: "run", Velocity: locomotion.Vector{X: (c.agent.X - old.X) / tickInterval.Seconds(), Z: (c.agent.Z - old.Z) / tickInterval.Seconds()}}
		} else {
			c.entity.Movement = locomotion.State{Mode: "idle"}
		}
		c.entity.Yaw = c.agent.Yaw
		c.entity.Position = protocol.Vector{X: c.agent.X, Z: c.agent.Z}
		e.annotate(&c.entity, c.agent, now)
	}
	// Police escalation: after the alarm arms, spawn one unit per interval at
	// each entry point until the cap. This keeps heist missions escalating even
	// when the player stops firing (which is the last armed trigger to fire).
	e.advanceAlarm(now)
}

// agentFire resolves one guard shot through the encounter's authoritative
// ballistics, exactly as the legacy guard loop did: the shot travels from the
// agent's position along its AI-chosen aim, and any impact on the player is
// applied to the mission's combat health. The AI cartridge was already consumed
// by the host, so there is no double-count.
func (e *encounter) agentFire(agent *host.Agent) {
	w, _, _ := e.zone.Training.Resolve(combat.Loadout{Weapon: agent.Weapon.ID})
	w.Damage = agent.Weapon.Damage
	origin := combat.Point{X: agent.X, Y: 1.5, Z: agent.Z}
	// Surfaces include the authoritative player hit boxes so a legal shot can
	// connect, plus cover/world geometry so walls still stop guard fire.
	position := e.playerPosition
	rays, impacts := combat.TracePattern(origin, agent.AimYaw, agent.AimPitch, agent.Shots, w, e.surfaces(position, 0, e.playerID, true), e.zone.Training.Rules.Materials)
	for n := range impacts {
		impact := &impacts[n]
		dead := e.health.Dead
		if impact.Victim == e.playerID {
			impact.Damage = min(e.health.HP, impact.Damage)
			e.health.HP -= impact.Damage
			e.health.Dead = e.health.HP == 0
		}
		if dead != e.health.Dead {
			break
		}
	}
	e.appendEvent(combat.ShotEvent{Shooter: agent.ID, Weapon: w.ID, Sequence: agent.Shots, Origin: origin, Direction: rays[0], Impacts: impacts})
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

// armAlarm arms the police-response clock once. It is a no-op when no alarm
// content exists or the alarm already went out. now stamps the response delay.
func (e *encounter) armAlarm(now time.Time) {
	if e.zoneAlarm() == nil || e.armed {
		return
	}
	e.armed = true
	e.armedAt = now
	e.nextSpawn = now.Add(time.Duration(e.zoneAlarm().ResponseMS) * time.Millisecond)
}

// onGuardDefeated raises the alarm on heist missions: a guard that drops (the
// player fired or beat it) is the "rob the bank" moment that calls the cops.
func (e *encounter) onGuardDefeated(now time.Time) {
	a := e.zoneAlarm()
	if a == nil {
		return
	}
	if a.Trigger == "guard_defeated" || a.Trigger == "" {
		e.armAlarm(now)
		return
	}
	// Step triggers are armed from advance() when the player reaches the step.
}

// zoneAlarm returns the content alarm rules, or nil.
func (e *encounter) zoneAlarm() *Alarm {
	return e.alarm
}

// advanceAlarm drives the police response each tick after the alarm has armed.
// It spawns one unit per interval at the next entry, capped by MaxUnits,
// until the mission ends. Spawned units are ordinary guards, so they flow
// through the same perception/combat/snapshot path as authored guards.
func (e *encounter) advanceAlarm(now time.Time) {
	a := e.zoneAlarm()
	if a == nil || !e.armed || e.health.Dead || now.Before(e.nextSpawn) || e.spawned >= a.MaxUnits || e.playerID == "" {
		return
	}
	e.spawned++
	e.nextSpawn = now.Add(time.Duration(a.IntervalMS) * time.Millisecond)
	e.spawnPolice(a, now)
}

// spawnPolice creates one police agent at the next entry point facing the
// player's last known position, added to both the volatile host engine and the
// replicated guard list. All stats are content-derived; clients never supply
// them.
func (e *encounter) spawnPolice(a *Alarm, now time.Time) {
	if e.ai == nil {
		return // only missions with a guard host can receive police
	}
	entry := a.Entries[e.spawned%len(a.Entries)]
	id := fmt.Sprintf("enemy:police:%d", e.spawned)
	w, _, err := e.zone.Training.Resolve(combat.Loadout{Weapon: a.Weapon})
	if err != nil {
		return
	}
	interval := 1100
	if a.IntervalMS >= 100 {
		interval = a.IntervalMS
	}
	rangeM := w.Range
	if a.Range > 0 {
		rangeM = float64(a.Range)
	}
	speed := 1.6
	if a.Speed > 0 {
		speed = float64(a.Speed)
	}
	engage := 22.0
	if a.Engage > 0 {
		engage = float64(a.Engage)
	}
	health := w.Damage * 6
	if a.Health > 0 {
		health = a.Health
	}
	damage := 6
	if a.Damage > 0 {
		damage = a.Damage
	}
	aw := &aicombat.Weapon{ID: w.ID, Interval: time.Duration(interval) * time.Millisecond, Reload: 3 * time.Second, Mag: w.Magazine, Damage: damage, Range: rangeM}
	profile := host.DefaultProfile(a.Profile)
	if profile.Speed < speed {
		profile.Speed = speed
	}
	agent := &host.Agent{ID: id, Name: "P.D. Response", Kind: "guard", X: entry.X, Z: entry.Z, Health: health, Max: health, Profile: profile, Weapon: aw, Engage: engage}
	agent.Yaw = facing(agent.X, agent.Z, e.playerPosition.X, e.playerPosition.Z)
	e.ai.Add(agent)
	// Route to the player's last known position so the unit actually converges.
	agent.StartRecall(e.playerPosition.X, e.playerPosition.Z, now)
	entity := protocol.Entity{ID: id, Name: "P.D. Response", Kind: "guard", Position: entry, Health: combat.Health{HP: health, Maximum: health, Active: true}, Equipment: &combat.Loadout{Weapon: a.Weapon}}
	if a.Appearance != nil {
		appearance := *a.Appearance
		entity.Appearance = &appearance
	}
	e.guards = append(e.guards, &guard{entity: entity, agent: agent})
}

// annotate publishes coarse animation and FSM state to clients so they pick a
// pose without simulating AI (docs/ai-design.md section 12). Movement mode is
// derived from the FSM state after the agent has decided this tick; the anim
// hint is a stable, finite, small vocabulary clients already understand. The
// entity is taken by pointer because these fields are written in place on the
// live replicated entity this tick.
func (e *encounter) annotate(entity *protocol.Entity, agent *host.Agent, now time.Time) {
	state := agent.State
	if state == "" {
		state = "idle"
	}
	switch state {
	case "dead":
		entity.AnimHint = "death"
	case "attack", "investigate":
		entity.AnimHint = "alert"
	default:
		// Prefer the freshly-written replicated velocity: the owner consumes
		// agent.Moving (sets it false) immediately after applying collision, so
		// the intent flag is not a reliable hint source at annotate time.
		if agent.Moving || entity.Movement.Velocity.X != 0 || entity.Movement.Velocity.Z != 0 {
			entity.AnimHint = "walk"
		} else {
			entity.AnimHint = "idle"
		}
	}
	entity.AIState = state
	if state == "attack" && agent.Firing {
		entity.Handling.Aim = true
		entity.Handling.FireUntil = now.Add(140 * time.Millisecond).UnixMilli()
	}
}

func (e *encounter) snapshot(now time.Time) (combat.State, combat.Health, []protocol.Entity, []combat.ShotEvent) {
	entities := make([]protocol.Entity, 0, len(e.guards)+len(e.civilians))
	for _, g := range e.guards {
		entity := g.entity
		if entity.Equipment != nil {
			equipment := *entity.Equipment
			entity.Equipment = &equipment
		}
		entities = append(entities, entity)
	}
	for _, c := range e.civilians {
		entities = append(entities, c.entity)
	}
	if e.session == nil {
		return combat.State{}, e.health, entities, nil
	}
	events := append([]combat.ShotEvent{}, e.events...)
	for i := range events {
		events[i].Impacts = append([]combat.Impact{}, events[i].Impacts...)
		events[i].Rays = append([]combat.Point{}, events[i].Rays...)
	}
	return e.session.Status(now), e.health, entities, events
}
