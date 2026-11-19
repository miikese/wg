package world

import (
	"context"
	"math"
	"time"

	"github.com/project-mission/project-mission/server/internal/locomotion"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

type seatTarget struct {
	building    Building
	position    protocol.Vector
	radius, yaw float64
}

func (z *zone) indexSeats() {
	if z.seatTargets != nil {
		return
	}
	z.seatTargets = make(map[string]seatTarget)
	z.occupants = make(map[string]string)
	for _, b := range z.cfg.Buildings {
		for _, f := range b.Furniture {
			if f.Interaction == nil || f.Interaction.Kind != "seat" {
				continue
			}
			for _, s := range f.Interaction.Seats {
				id := b.ID + ":" + f.ID + ":" + s.ID
				z.seatTargets[id] = seatTarget{building: b, position: b.furniturePoint(f, s.Position), radius: f.Interaction.Radius, yaw: b.Yaw + f.Rotation + s.Yaw}
			}
		}
	}
}

// Interact selects an authored seat using trusted membership and server position.
func (w *World) Interact(ctx context.Context, sub *Subscription, targetID string) error {
	return w.request(command{ctx: ctx, kind: "furniture_interact", sub: sub, targetID: targetID}).err
}

// Stand releases the caller's seat; movement and disconnect also release it.
func (w *World) Stand(ctx context.Context, sub *Subscription) error {
	return w.request(command{ctx: ctx, kind: "furniture_stand", sub: sub}).err
}

func (w *World) clearSeat(s *Subscription) {
	if s == nil || w.active[s.character] != s {
		return
	}
	z := w.zones[s.zone]
	p := z.players[s.character]
	if p == nil || p.seatID == "" {
		return
	}
	delete(z.occupants, p.seatID)
	p.seatID = ""
	p.entity.Pose = nil
	p.move = protocol.Vector{}
	p.inputAt = time.Time{}
}

func (w *World) applyFurniture(cmd command, now time.Time) result {
	s := cmd.sub
	if s == nil || w.active[s.character] != s {
		return result{err: ErrClosed}
	}
	z := w.zones[s.zone]
	p := z.players[s.character]
	if cmd.kind == "furniture_stand" {
		w.clearSeat(s)
		return result{}
	}
	if p.entity.Flight != (locomotion.Flight{}) {
		return result{err: ErrInput}
	}
	z.indexSeats()
	target, ok := z.seatTargets[cmd.targetID]
	if !ok {
		return result{err: ErrInput}
	}
	v := local(p.entity.Position, target.building.Position, target.building.Yaw)
	if math.Abs(v.X) >= target.building.Footprint.X/2-target.building.WallThickness || math.Abs(v.Z) >= target.building.Footprint.Z/2-target.building.WallThickness || math.Hypot(p.entity.Position.X-target.position.X, p.entity.Position.Z-target.position.Z) > target.radius {
		return result{err: ErrProximity}
	}
	if occupant := z.occupants[cmd.targetID]; occupant != "" && occupant != s.character {
		return result{err: ErrSeatOccupied}
	}
	w.clearSeat(s)
	z.occupants[cmd.targetID] = s.character
	p.seatID = cmd.targetID
	p.entity.Position = target.position
	p.entity.Yaw = target.yaw
	p.entity.Pose = &protocol.Pose{Kind: "sit", TargetID: cmd.targetID}
	p.move = protocol.Vector{}
	p.inputAt = now
	return result{}
}
