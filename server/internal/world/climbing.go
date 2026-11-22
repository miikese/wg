package world

import (
	"fmt"
	"math"

	"github.com/project-mission/project-mission/server/internal/locomotion"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

// ClimbingConfig bounds an airborne ledge catch and its stamina/time cost.
type ClimbingConfig struct {
	Reach     float64 `json:"reach"`
	Tolerance float64 `json:"tolerance"`
	Range     float64 `json:"range"`
	Cost      float64 `json:"cost"`
	Drain     float64 `json:"drain"`
	Duration  float64 `json:"duration"`
}

func (c *ClimbingConfig) validate() error {
	if c == nil {
		return nil
	}
	if !finite(c.Reach, c.Tolerance, c.Range, c.Cost, c.Drain, c.Duration) || c.Reach < 1.5 || c.Reach > 2.1 || c.Tolerance <= 0 || c.Tolerance > .25 || c.Range <= 0 || c.Range > .8 || c.Cost <= 0 || c.Cost > 50 || c.Drain <= 0 || c.Drain > 20 || c.Duration < 1 || c.Duration > 10 {
		return fmt.Errorf("invalid ledge climbing configuration")
	}
	return nil
}

type ledge struct {
	id           string
	center, size protocol.Vector
	yaw, height  float64
}

func (z ZoneConfig) ledges() []ledge {
	var result []ledge
	for _, c := range z.Colliders {
		if c.Climbable {
			result = append(result, ledge{c.ID, c.Position, c.Size, c.Yaw, c.Height})
		}
	}
	for _, b := range z.Buildings {
		if b.Roof.Climbable {
			result = append(result, ledge{b.ID, b.Position, b.Footprint, b.Yaw, b.Height + b.Roof.Thickness})
		}
	}
	return result
}

func (l ledge) approach(p protocol.Vector, side int, radius float64) (protocol.Vector, protocol.Vector, protocol.Vector, protocol.Vector) {
	v := local(p, l.center, l.yaw)
	r := radius + .05
	var start, end, contact, normal protocol.Vector
	if side < 2 {
		along := max(-l.size.X/2+radius+.1, min(l.size.X/2-radius-.1, v.X))
		sign := 1.0
		if side == 1 {
			sign = -1
		}
		start = protocol.Vector{X: along, Z: sign * (l.size.Z/2 + r)}
		end = protocol.Vector{X: along, Z: sign * (l.size.Z/2 - radius - .15)}
		contact = protocol.Vector{X: along, Z: sign * l.size.Z / 2}
		normal = protocol.Vector{Z: sign}
	} else {
		along := max(-l.size.Z/2+radius+.1, min(l.size.Z/2-radius-.1, v.Z))
		sign := 1.0
		if side == 2 {
			sign = -1
		}
		start = protocol.Vector{X: sign * (l.size.X/2 + r), Z: along}
		end = protocol.Vector{X: sign * (l.size.X/2 - radius - .15), Z: along}
		contact = protocol.Vector{X: sign * l.size.X / 2, Z: along}
		normal = protocol.Vector{X: sign}
	}
	normal = transformed(normal, protocol.Vector{}, l.yaw)
	return transformed(start, l.center, l.yaw), transformed(end, l.center, l.yaw), transformed(contact, l.center, l.yaw), normal
}

func (z *zone) tryGrip(p *player) {
	c := z.cfg.Climbing
	s := &p.entity.Movement
	f := p.entity.Flight
	if c == nil || p.movement == nil || !p.movement.Grab || s.Ledge.ID != "" || s.Traversal.RouteID != "" || s.TraversalCooldown > 0 || p.seatID != "" || f.Height <= f.Ground+.1 || s.Stamina < c.Cost {
		return
	}
	for _, l := range z.cfg.ledges() {
		if math.Abs(f.Height+c.Reach-l.height) > c.Tolerance {
			continue
		}
		for side := range 4 {
			start, end, contact, normal := l.approach(p.entity.Position, side, radiusFor(z.cfg))
			if math.Hypot(p.entity.Position.X-start.X, p.entity.Position.Z-start.Z) > c.Range || math.Sin(p.entity.Yaw)*normal.X+math.Cos(p.entity.Yaw)*normal.Z < .5 {
				continue
			}
			h := l.height - c.Reach
			if h < f.Ground || !z.cfg.clearVolume(start, h, standingBodyHeight, z.cfg.traversalVolumes()) {
				continue
			}
			tangent := protocol.Vector{X: normal.Z * .18, Z: -normal.X * .18}
			s.Ledge = locomotion.LedgeState{ID: fmt.Sprintf("%s:ledge:%d", l.id, side), Position: locomotion.Vector{X: start.X, Z: start.Z}, Landing: locomotion.Vector{X: end.X, Z: end.Z}, Height: l.height, Ground: f.Ground, HangHeight: h, Remaining: c.Duration, Right: locomotion.Contact{X: contact.X + tangent.X, Y: l.height, Z: contact.Z + tangent.Z}, Left: locomotion.Contact{X: contact.X - tangent.X, Y: l.height, Z: contact.Z - tangent.Z}}
			s.Stamina -= c.Cost
			s.Mode = "hang"
			s.Velocity = locomotion.Vector{}
			s.Remaining = 0
			p.entity.Position = start
			p.entity.Flight = locomotion.Flight{Height: h, Ground: f.Ground}
			p.entity.Yaw = math.Atan2(normal.X, normal.Z)
			p.entity.Pose = &protocol.Pose{Kind: "hang", TargetID: s.Ledge.ID}
			return
		}
	}
}

func (z *zone) advanceHang(p *player) bool {
	s := &p.entity.Movement
	if s.Ledge.ID == "" {
		return false
	}
	s.Ledge.Remaining -= TickInterval.Seconds()
	s.Stamina = max(0, s.Stamina-z.cfg.Climbing.Drain*TickInterval.Seconds())
	if s.Ledge.Remaining <= 0 || s.Stamina <= 0 {
		z.dropLedge(p)
		return false
	}
	s.Mode = "hang"
	s.Velocity = locomotion.Vector{}
	return true
}

func (z *zone) dropLedge(p *player) {
	s := &p.entity.Movement
	p.entity.Flight = locomotion.Flight{Height: s.Ledge.HangHeight, Ground: s.Ledge.Ground, Velocity: -.2}
	s.Ledge = locomotion.LedgeState{}
	s.Mode = "fall"
	s.TraversalCooldown = .6
	p.entity.Pose = nil
}

func (z *zone) climbLedge(p *player) error {
	s := &p.entity.Movement
	l := s.Ledge
	r := locomotion.TraversalRoute{ID: l.ID, Kind: "climb", Start: l.Position, End: l.Landing, StartHeight: l.HangHeight, EndHeight: l.Height, Peak: l.Height + .06, Duration: .9}
	candidate := locomotion.TraversalState{RouteID: l.ID, From: l.Position, ClimbRoute: &r}
	if !r.Valid() || !z.cfg.safePath(r, candidate, z.cfg.traversalVolumes()) || z.cfg.groundAt(protocol.Vector{X: l.Landing.X, Z: l.Landing.Z}, l.Height) != l.Height {
		return ErrInput
	}
	s.Ledge = locomotion.LedgeState{}
	s.Traversal = candidate
	s.Mode = "climb"
	s.TraversalCooldown = r.Duration + .4
	p.entity.Pose = &protocol.Pose{Kind: "climb", TargetID: l.ID}
	p.move = protocol.Vector{}
	return nil
}

func (z ZoneConfig) validateClimbable() error {
	for _, c := range z.Colliders {
		if c.Climbable && (c.Shape != "box" || !finite(c.Height, c.Size.X, c.Size.Z) || c.Height < 1.9 || c.Height > 6 || c.Size.X < 2*radiusFor(z)+.4 || c.Size.Z < 2*radiusFor(z)+.4) {
			return fmt.Errorf("invalid climbable object %q", c.ID)
		}
	}
	return nil
}
