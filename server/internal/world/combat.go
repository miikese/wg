package world

import (
	"context"
	"time"

	"github.com/project-mission/project-mission/server/internal/combat"
	"github.com/project-mission/project-mission/server/internal/locomotion"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

// Combat routes practice input through the existing simulation owner.
func (w *World) Combat(ctx context.Context, sub *Subscription, intent combat.Intent) error {
	return w.request(command{ctx: ctx, kind: "combat", sub: sub, combat: intent}).err
}

func (w *World) applyCombat(cmd command, now time.Time) result {
	if !cmd.combat.Valid() {
		return result{err: ErrInput}
	}
	if cmd.sub == nil || w.active[cmd.sub.character] != cmd.sub {
		return result{err: ErrClosed}
	}
	z := w.zones[cmd.sub.zone]
	if z.cfg.Training == nil {
		return result{err: ErrInput}
	}
	p := z.players[cmd.sub.character]
	if cmd.combat.Action == "deploy" {
		return result{err: w.deploy(z, p, now)}
	}
	if p.entity.Health.Dead {
		return result{err: ErrInput}
	}
	if cmd.combat.Action == "leave" {
		p.entity.Health = combat.Health{}
		p.entity.Position = z.cfg.Spawn
		p.entity.Flight = locomotion.Flight{}
		p.entity.Movement = locomotion.NewState(z.cfg.Movement)
		p.entity.Pose = nil
		p.move, p.movement = protocol.Vector{}, nil
		w.matchDepart(z, p.entity.ID, now)
		w.snapshot(p, now)
		return result{}
	}
	if p.seatID != "" || p.entity.Movement.Ledge.ID != "" || p.entity.Movement.Traversal.RouteID != "" {
		return result{err: ErrInput}
	}
	if p.training == nil {
		p.training = combat.New(z.cfg.Training)
	}
	if cmd.combat.Action == "fire" {
		if z.cfg.Movement != nil && (p.entity.Movement.Mode == "sprint" || p.entity.Movement.Mode == "tactical") {
			p.entity.Movement.FireRecovery = max(p.entity.Movement.FireRecovery, z.cfg.Movement.SprintToFire)
			p.entity.Movement.Mode = "run"
		}
		if p.entity.Movement.FireRecovery > 0 {
			state := p.training.Status(now)
			state.ReadyMS = max(state.ReadyMS, int64(p.entity.Movement.FireRecovery*1000))
			w.send(cmd.sub, protocol.ServerMessage{Version: protocol.Version, Type: "combat", Combat: &state})
			return result{}
		}
		p.entity.Aim = protocol.AimAngles{Yaw: cmd.combat.Yaw, Pitch: cmd.combat.Pitch}
		p.entity.Yaw = cmd.combat.Yaw
	}
	clear := func(x, z0, tx, tz float64) bool {
		if z.cfg.Training.Rules != nil {
			return false // 3D tracing below owns all hits and scoring.
		}
		origin := protocol.Vector{X: x, Z: z0}
		displacement := protocol.Vector{X: tx - x, Z: tz - z0}
		for _, part := range z.collision.parts {
			p := local(origin, part.position, part.yaw)
			d := local(protocol.Vector{X: origin.X + displacement.X, Z: origin.Z + displacement.Z}, part.position, part.yaw)
			d.X -= p.X
			d.Z -= p.Z
			var contact float64
			if part.radius > 0 {
				contact = segmentCircle(p, d, part.radius)
			} else {
				contact = segmentBox(p, d, part.size.X/2, part.size.Z/2)
			}
			if contact < 1 {
				return false
			}
		}
		return true
	}
	before := p.training.Status(now).Shots
	_, eye := stanceProfile(p.entity.Movement.Mode)
	state, err := p.training.Apply(z.cfg.Training, cmd.combat, p.entity.Position.X, eye+p.entity.Flight.Height, p.entity.Position.Z, now, clear)
	if err != nil {
		return result{err: ErrInput}
	}
	p.entity.Handling.ReloadUntil = now.UnixMilli() + state.ReloadMS
	if state.ReloadMS == 0 {
		p.entity.Handling.ReloadUntil = 0
	}
	if state.Shots > before {
		p.entity.Handling.FireUntil = now.Add(140 * time.Millisecond).UnixMilli()
	}
	if state.Shots > before && z.cfg.Training.Rules != nil {
		state = w.traceShot(z, p, cmd.combat, state, now)
	}
	if !protocol.SameEquipment(p.entity.Equipment, &state.Loadout) {
		equipment := state.Loadout
		p.entity.Equipment = &equipment
	}
	w.send(cmd.sub, protocol.ServerMessage{Version: protocol.Version, Type: "combat", Combat: &state})
	return result{}
}
