package world

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/project-mission/project-mission/server/internal/combat"
	"github.com/project-mission/project-mission/server/internal/locomotion"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

func (z *zone) surfaceSnapshot() []combat.Destruction {
	if z.cfg.Training == nil || z.cfg.Training.Rules == nil {
		return nil
	}
	if z.surfaces == nil {
		z.surfaces = map[string]combat.Destruction{}
	}
	for _, b := range z.cfg.Buildings {
		for i, o := range b.Windows {
			if o.Open {
				continue
			}
			id := fmt.Sprintf("%s:window:%d", b.ID, i)
			if _, ok := z.surfaces[id]; !ok {
				health := 100
				for _, m := range z.cfg.Training.Rules.Materials {
					if m.ID == "glass" {
						health = m.Health
					}
				}
				z.surfaces[id] = combat.Destruction{ID: id, Health: health, Maximum: health}
			}
		}
	}
	result := make([]combat.Destruction, 0, len(z.surfaces))
	for _, s := range z.surfaces {
		result = append(result, s)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}

// stanceProfile returns the hitbox scale and eye height of an authoritative
// stance. Clients never supply either value.
func stanceProfile(mode string) (scale, eye float64) {
	switch mode {
	case "crouch", "slide":
		return .65, 1.0
	case "prone":
		return 1, .36
	default:
		return 1, 1.5
	}
}

// hitPart is one body zone. depth is the fore/aft half extent and offset moves
// the zone along the player's facing, which only prone bodies need.
type hitPart struct {
	name          string
	y, h, r       float64
	depth, offset float64
}

// hitParts keeps zones vertically adjacent so one ray never scores the same
// body twice at a single distance. Prone zones form a low, yaw-elongated profile.
func hitParts(mode string) []hitPart {
	if mode == "prone" {
		return []hitPart{
			{"head", .39, .07, .16, .18, .40},
			{"body", .23, .09, .25, .30, 0},
			{"limb", .07, .07, .19, .40, -.45},
		}
	}
	return []hitPart{
		{"head", 1.7, .18, .18, .18, 0},
		{"body", 1.12, .4, .28, .28, 0},
		{"limb", .42, .32, .22, .22, 0},
	}
}

func (z *zone) shotSurfaces(shooter *player) []combat.Surface {
	var surfaces []combat.Surface
	for _, v := range z.cfg.traversalVolumes() {
		material := v.collider.Material
		if material == "" {
			material = "concrete"
			if v.collider.Kind == "crate" || v.collider.Kind == "fence" || v.collider.Kind == "furniture" {
				material = "wood"
			}
		}
		x, z0 := v.collider.Size.X/2, v.collider.Size.Z/2
		if v.collider.Shape == "circle" {
			x, z0 = v.collider.Radius, v.collider.Radius
		}
		surfaces = append(surfaces, combat.Surface{ID: v.collider.ID, Material: material, Center: combat.Point{X: v.collider.Position.X, Y: (v.bottom + v.top) / 2, Z: v.collider.Position.Z}, Half: combat.Point{X: x, Y: (v.top - v.bottom) / 2, Z: z0}, Yaw: v.collider.Yaw})
	}
	for _, t := range z.cfg.Training.Targets {
		surfaces = append(surfaces, combat.Surface{ID: t.ID, Material: "target", Center: combat.Point{X: t.X, Y: t.Y, Z: t.Z}, Radius: t.Radius})
	}
	rules := z.cfg.Training.Rules
	if rules != nil && shooter.entity.Health.Active && rules.Contains(combat.Point{X: shooter.entity.Position.X, Z: shooter.entity.Position.Z}) {
		for _, p := range z.players {
			if p == shooter || !p.entity.Health.Active || p.entity.Health.Dead || !rules.Contains(combat.Point{X: p.entity.Position.X, Z: p.entity.Position.Z}) {
				continue
			}
			base := p.entity.Flight.Height
			mode := p.entity.Movement.Mode
			scale, _ := stanceProfile(mode)
			yaw := 0.0
			if mode == "prone" {
				yaw = p.entity.Yaw
			}
			for _, part := range hitParts(mode) {
				center := combat.Point{X: p.entity.Position.X, Y: base + part.y*scale, Z: p.entity.Position.Z}
				if part.offset != 0 {
					center.X -= math.Sin(yaw) * part.offset
					center.Z -= math.Cos(yaw) * part.offset
				}
				surfaces = append(surfaces, combat.Surface{
					ID: p.entity.ID + ":" + part.name, Victim: p.entity.ID, Zone: part.name, Material: "flesh",
					Center: center,
					Half:   combat.Point{X: part.r, Y: part.h * scale, Z: part.depth},
					Yaw:    yaw,
				})
			}
		}
	}
	return surfaces
}

func (w *World) traceShot(z *zone, p *player, intent combat.Intent, state combat.State, now time.Time) combat.State {
	z.surfaceSnapshot()
	weapon, _, _ := z.cfg.Training.Resolve(state.Loadout)
	_, eye := stanceProfile(p.entity.Movement.Mode)
	origin := combat.Point{X: p.entity.Position.X, Y: eye + p.entity.Flight.Height, Z: p.entity.Position.Z}
	runSpeed := z.cfg.Speed
	if z.cfg.Movement != nil {
		runSpeed *= z.cfg.Movement.Run
	}
	speedFraction := math.Hypot(p.entity.Movement.Velocity.X, p.entity.Movement.Velocity.Z) / runSpeed
	aiming := p.movement != nil && p.movement.Aim
	airborne := p.entity.Flight.Height > p.entity.Flight.Ground+.05
	spread := weapon.SpreadFor(speedFraction, aiming, airborne) * w.spreadFactor(p)
	seed := float64(state.Shots) * 2.399963229728653
	yaw := intent.Yaw + math.Sin(seed)*spread
	pitch := intent.Pitch + math.Cos(seed*1.7)*spread
	direction := combat.Point{X: -math.Sin(yaw) * math.Cos(pitch), Y: math.Sin(pitch), Z: -math.Cos(yaw) * math.Cos(pitch)}
	rays, impacts := combat.TracePattern(origin, yaw, pitch, state.Shots, weapon, z.shotSurfaces(p), z.cfg.Training.Rules.Materials)
	event := combat.ShotEvent{Shooter: p.entity.ID, Weapon: state.Weapon, Sequence: state.Shots, Origin: origin, Direction: direction, Impacts: impacts}
	if len(rays) > 1 {
		event.Rays = rays
	}
	if p.entity.Health.Active {
		p.entity.Health.ProtectedUntil = 0
	}
	hit, zone, damage, score, killed := "", "", 0, 0, false
	totalDamage := 0
	confirmedHit, confirmedZone := "", ""
	killedZone := ""
	var killedVictim *player
	for index := range event.Impacts {
		impact := &event.Impacts[index]
		if impact.Victim != "" && z.blocksFriendlyFire(p.entity.ID, impact.Victim) {
			impact.Damage = 0
			impact.Victim = ""
			impact.Zone = ""
			continue
		}
		hit, zone = impact.ID, impact.Zone
		if impact.Material == "target" {
			score += impact.Damage
			totalDamage += impact.Damage
			confirmedHit, confirmedZone = impact.ID, "target"
		}
		if impact.Victim != "" {
			victim := z.players[impact.Victim]
			if victim != nil && (victim.entity.Health.Dead || victim.entity.Health.ProtectedUntil > now.UnixMilli()) {
				impact.Damage = 0
			}
			if victim != nil && victim.entity.Health.ProtectedUntil <= now.UnixMilli() {
				amount := float64(impact.Damage)
				if impact.Zone == "head" {
					amount *= z.cfg.Training.Rules.HeadMultiplier
				} else if impact.Zone == "limb" {
					amount *= z.cfg.Training.Rules.LimbMultiplier
				}
				damage = int(math.Round(amount))
				totalDamage += damage
				if damage > 0 {
					confirmedHit = impact.ID
					if confirmedZone != "head" {
						confirmedZone = impact.Zone
					}
				}
				impact.Damage = damage
				victim.entity.Health.HP = max(0, victim.entity.Health.HP-damage)
				if victim.entity.Health.HP == 0 && !victim.entity.Health.Dead {
					victim.entity.Health.Dead = true
					killedZone = impact.Zone
					killedVictim = victim
					victim.respawnAt = now.Add(time.Duration(z.cfg.Training.Rules.RespawnSeconds * float64(time.Second)))
					victim.entity.Health.RespawnAt = victim.respawnAt.UnixMilli()
					victim.entity.Movement = locomotion.NewState(z.cfg.Movement)
					victim.entity.Pose = nil
					victim.move = protocol.Vector{}
					victim.movement = nil
					if w.deathLocks == nil {
						w.deathLocks = map[string]time.Time{}
					}
					w.deathLocks[victim.entity.ID] = victim.respawnAt
					killed = true
				}
			}
		}
		if surface, ok := z.surfaces[impact.ID]; ok && !surface.Broken {
			surface.Health = max(0, surface.Health-impact.Damage)
			surface.Hits++
			surface.Broken = surface.Health == 0
			cracks := append([]combat.Point{}, surface.Cracks...)
			cracks = append(cracks, impact.Position)
			if len(cracks) > 4 {
				cracks = cracks[len(cracks)-4:]
			}
			surface.Cracks = cracks
			z.surfaces[impact.ID] = surface
			event.Surfaces = append(event.Surfaces, surface)
			if surface.Broken {
				z.breakWindow(impact.ID)
			}
		}
	}
	damage = totalDamage
	if confirmedHit != "" {
		hit, zone = confirmedHit, confirmedZone
	}
	state = p.training.Confirm(hit, zone, damage, score, killed)
	if killed && killedVictim != nil {
		w.recordKill(z, p, killedVictim, state.Weapon, killedZone, now)
	}
	for _, other := range z.players {
		w.send(other.sub, protocol.ServerMessage{Version: protocol.Version, Type: "shot", Shot: &event})
	}
	return state
}

func (z *zone) breakWindow(id string) {
	for bi, b := range z.cfg.Buildings {
		for wi := range b.Windows {
			if id != fmt.Sprintf("%s:window:%d", b.ID, wi) {
				continue
			}
			buildings := append([]Building{}, z.cfg.Buildings...)
			windows := append([]Opening{}, b.Windows...)
			windows[wi].Open = true
			buildings[bi].Windows = windows
			z.cfg.Buildings = buildings
			return
		}
	}
}

func (w *World) deploy(z *zone, p *player, now time.Time) error {
	r := z.cfg.Training.Rules
	if r == nil || p.entity.Health.Dead || p.entity.Health.Active {
		return ErrInput
	}
	if lock, ok := w.deathLocks[p.entity.ID]; ok && now.Before(lock) {
		return ErrInput
	}
	candidates := r.Arena.Spawns
	team := ""
	if z.cfg.Match != nil {
		m := z.ensureMatch()
		team = m.assignTeam(p.entity.ID)
		if m.deployedCount()-countDeployed(m, p.entity.ID) >= matchCapacity(z.cfg.Match) {
			return ErrInput
		}
		candidates = z.teamSpawns(team)
	}
	var spawn combat.Point
	for _, candidate := range candidates {
		spawn = candidate
		free := true
		for _, other := range z.players {
			if other != p && other.entity.Health.Active && !other.entity.Health.Dead && math.Hypot(other.entity.Position.X-spawn.X, other.entity.Position.Z-spawn.Z) < 1 {
				free = false
			}
		}
		if free {
			break
		}
	}
	p.entity.Position = protocol.Vector{X: spawn.X, Z: spawn.Z}
	p.entity.Flight = locomotion.Flight{}
	p.entity.Movement = locomotion.NewState(z.cfg.Movement)
	p.entity.Pose = nil
	p.move = protocol.Vector{}
	p.movement = nil
	p.entity.Health = combat.Health{HP: w.maxHealthFor(p, r.MaxHealth), Maximum: w.maxHealthFor(p, r.MaxHealth), Active: true, ProtectedUntil: now.Add(time.Duration(r.ProtectionSeconds * float64(time.Second))).UnixMilli()}
	if z.cfg.Match != nil {
		w.joinMatch(z, p.entity.ID, now)
	}
	w.snapshot(p, now)
	return nil
}

// countDeployed reports whether id already holds the deployed flag.
func countDeployed(m *matchState, id string) int {
	if p := m.players[id]; p != nil && p.deployed {
		return 1
	}
	return 0
}

func (w *World) advanceLife(z *zone, p *player, now time.Time) {
	if !p.entity.Health.Dead || now.Before(p.respawnAt) {
		return
	}
	p.entity.Health.Dead = false
	p.entity.Health.Active = false
	p.respawnAt = time.Time{}
	delete(w.deathLocks, p.entity.ID)
	if z.cfg.Training != nil && z.cfg.Training.Rules != nil {
		_ = w.deploy(z, p, now)
	}
}
