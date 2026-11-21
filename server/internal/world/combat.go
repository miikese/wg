package world

import (
	"context"
	"time"

	"github.com/project-mission/project-mission/server/internal/combat"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

// Combat routes practice input through the existing simulation owner.
func (w *World) Combat(ctx context.Context, sub *Subscription, intent combat.Intent) error {
	return w.request(command{ctx: ctx, kind: "combat", sub: sub, combat: intent}).err
}

func (w *World) applyCombat(cmd command, now time.Time) result {
	if cmd.sub == nil || w.active[cmd.sub.character] != cmd.sub {
		return result{err: ErrClosed}
	}
	z := w.zones[cmd.sub.zone]
	if z.cfg.Training == nil {
		return result{err: ErrInput}
	}
	p := z.players[cmd.sub.character]
	if p.seatID != "" {
		return result{err: ErrInput}
	}
	if p.training == nil {
		p.training = combat.New(z.cfg.Training)
	}
	clear := func(x, z0, tx, tz float64) bool {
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
	state, err := p.training.Apply(z.cfg.Training, cmd.combat, p.entity.Position.X, 1.5+p.entity.Flight.Height, p.entity.Position.Z, now, clear)
	if err != nil {
		return result{err: ErrInput}
	}
	if !protocol.SameEquipment(p.entity.Equipment, &state.Loadout) {
		equipment := state.Loadout
		p.entity.Equipment = &equipment
	}
	w.send(cmd.sub, protocol.ServerMessage{Version: protocol.Version, Type: "combat", Combat: &state})
	return result{}
}
