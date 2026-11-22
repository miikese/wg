package world

import (
	"context"
	"fmt"
	"math"
	"sort"

	"github.com/project-mission/project-mission/server/internal/locomotion"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

const traversalBodyHeight = 1.0
const standingBodyHeight = 1.9

type traversalVolume struct {
	collider    Collider
	bottom, top float64
}

func (b Building) windowRoutes(radius float64) []locomotion.TraversalRoute {
	var routes []locomotion.TraversalRoute
	for i, o := range b.Windows {
		if !(o.Traversable && o.Open) {
			continue
		}
		if !o.Open || !openingValid(b, o, false, radius) {
			continue
		}
		a := transformed(*o.OutsideLanding, b.Position, b.Yaw)
		z := transformed(*o.InsideLanding, b.Position, b.Yaw)
		for direction := 0; direction < 2; direction++ {
			start, end := a, z
			if direction == 1 {
				start, end = z, a
			}
			routes = append(routes, locomotion.TraversalRoute{ID: fmt.Sprintf("%s:window:%d:%d", b.ID, i, direction), Kind: "vault", Start: locomotion.Vector{X: start.X, Z: start.Z}, End: locomotion.Vector{X: end.X, Z: end.Z}, Peak: o.Position.Y - o.Size.Height/2 + .06, Duration: .9})
		}
	}
	return routes
}

// MantleTarget marks one authored obstacle approach and landing.
type MantleTarget struct {
	Height        float64         `json:"height"`
	Depth         float64         `json:"depth"`
	Start         protocol.Vector `json:"start"`
	Landing       protocol.Vector `json:"landing"`
	LandingHeight float64         `json:"landing_height"`
}

func (z ZoneConfig) routes() []locomotion.TraversalRoute {
	var routes []locomotion.TraversalRoute
	for _, b := range z.Buildings {
		routes = append(routes, b.windowRoutes(radiusFor(z))...)
	}
	for _, c := range z.Colliders {
		if c.Mantle != nil {
			m := c.Mantle
			routes = append(routes, locomotion.TraversalRoute{ID: c.ID, Kind: "mantle", Start: locomotion.Vector{X: m.Start.X, Z: m.Start.Z}, End: locomotion.Vector{X: m.Landing.X, Z: m.Landing.Z}, EndHeight: m.LandingHeight, Peak: m.Height + .06, Duration: .7})
		}
	}
	return routes
}

// Window volumes match the real render apertures. Closed glass remains solid.
// Normal ground movement retains the existing sill-blocking horizontal grid.
func (z ZoneConfig) traversalVolumes() []traversalVolume {
	var volumes []traversalVolume
	for _, c := range z.Colliders {
		generated := false
		for _, b := range z.Buildings {
			if c.Source == b.ID && c.Kind == "building" {
				generated = true
				break
			}
		}
		if !generated {
			volumes = append(volumes, traversalVolume{c, 0, c.Height})
		}
	}
	for _, b := range z.Buildings {
		volumes = append(volumes, traversalVolume{Collider{ID: b.ID + ":roof", Material: "concrete", Shape: "box", Position: b.Position, Size: b.Footprint, Yaw: b.Yaw}, b.Height, b.Height + b.Roof.Thickness})
		for _, side := range []string{"front", "back", "left", "right"} {
			xs, ys := []float64{-wallLength(b, side) / 2, wallLength(b, side) / 2}, []float64{0, b.Height}
			var openings []Opening
			for _, o := range append([]Opening{b.Door}, b.Windows...) {
				if o.Side == side {
					openings = append(openings, o)
					xs = append(xs, o.Position.Along-o.Size.Width/2, o.Position.Along+o.Size.Width/2)
					ys = append(ys, o.Position.Y-o.Size.Height/2, o.Position.Y+o.Size.Height/2)
				}
			}
			sort.Float64s(xs)
			sort.Float64s(ys)
			for i := 1; i < len(xs); i++ {
				for j := 1; j < len(ys); j++ {
					along, y := (xs[i-1]+xs[i])/2, (ys[j-1]+ys[j])/2
					hole := false
					for _, o := range openings {
						if math.Abs(along-o.Position.Along) < o.Size.Width/2 && math.Abs(y-o.Position.Y) < o.Size.Height/2 {
							hole = true
							break
						}
					}
					if hole || xs[i]-xs[i-1] < collisionEpsilon || ys[j]-ys[j-1] < collisionEpsilon {
						continue
					}
					volumes = append(volumes, b.wallVolume(side, along, xs[i]-xs[i-1], ys[j-1], ys[j], b.WallThickness))
				}
			}
			for index, o := range b.Windows {
				if o.Side == side && !o.Open {
					glass := b.wallVolume(side, o.Position.Along, o.Size.Width, o.Position.Y-o.Size.Height/2, o.Position.Y+o.Size.Height/2, .03)
					glass.collider.ID = fmt.Sprintf("%s:window:%d", b.ID, index)
					glass.collider.Material = "glass"
					volumes = append(volumes, glass)
				}
			}
		}
	}
	return volumes
}

func (b Building) wallVolume(side string, along, width, bottom, top, thickness float64) traversalVolume {
	p, size := protocol.Vector{}, protocol.Vector{}
	switch side {
	case "front", "back":
		p.X = along
		p.Z = (b.Footprint.Z - b.WallThickness) / 2
		if side == "back" {
			p.Z = -p.Z
		}
		size = protocol.Vector{X: width, Z: thickness}
	case "left", "right":
		p.Z = along
		p.X = (b.Footprint.X - b.WallThickness) / 2
		if side == "left" {
			p.X = -p.X
		}
		size = protocol.Vector{X: thickness, Z: width}
	}
	return traversalVolume{Collider{ID: fmt.Sprintf("%s:wall:%s:%g:%g", b.ID, side, along, bottom), Material: b.WallMaterial, Shape: "box", Position: transformed(p, b.Position, b.Yaw), Size: size, Yaw: b.Yaw}, bottom, top}
}

func (z ZoneConfig) clearVolume(p protocol.Vector, height, body float64, volumes []traversalVolume) bool {
	if !z.contains(p) {
		return false
	}
	for _, v := range volumes {
		if height >= v.top-collisionEpsilon || height+body <= v.bottom+collisionEpsilon {
			continue
		}
		for _, part := range v.collider.parts() {
			if part.overlaps(p, radiusFor(z)) {
				return false
			}
		}
	}
	return true
}

func (z ZoneConfig) safePath(r locomotion.TraversalRoute, s locomotion.TraversalState, volumes []traversalVolume) bool {
	// Swept horizontal capsule segments and conservative vertical intervals check
	// the entire controlled path; tiny obstacles cannot fall between samples.
	previous, height := r.Sample(s)
	if !z.clearVolume(protocol.Vector{X: previous.X, Z: previous.Z}, height, traversalBodyHeight, volumes) {
		return false
	}
	for elapsed := s.Elapsed; elapsed < r.Duration-collisionEpsilon; {
		elapsed = min(r.Duration, elapsed+.01)
		s.Elapsed = elapsed
		next, nextHeight := r.Sample(s)
		a, b := protocol.Vector{X: previous.X, Z: previous.Z}, protocol.Vector{X: next.X, Z: next.Z}
		if !z.contains(b) {
			return false
		}
		for _, v := range volumes {
			if min(height, nextHeight) >= v.top-collisionEpsilon || max(height, nextHeight)+traversalBodyHeight <= v.bottom+collisionEpsilon {
				continue
			}
			for _, part := range v.collider.parts() {
				if part.overlaps(b, radiusFor(z)) || part.contact(a, b, radiusFor(z)) < 1 {
					return false
				}
			}
		}
		previous, height = next, nextHeight
	}
	return z.clearVolume(protocol.Vector{X: r.End.X, Z: r.End.Z}, r.EndHeight, standingBodyHeight, volumes)
}

func (z ZoneConfig) validateTraversal() error {
	routes := z.routes()
	if len(routes) > 256 {
		return fmt.Errorf("too many traversal routes in %q", z.ID)
	}
	seen := map[string]bool{}
	volumes := z.traversalVolumes()
	for _, c := range z.Colliders {
		if c.Mantle != nil {
			m := c.Mantle
			direction := local(m.Landing, m.Start, c.Yaw)
			length := math.Hypot(direction.X, direction.Z)
			if length < .5 {
				return fmt.Errorf("invalid mantle approach %q", c.ID)
			}
			depth := (math.Abs(direction.X)*c.Size.X + math.Abs(direction.Z)*c.Size.Z) / length
			if math.Abs(depth-m.Depth) > collisionEpsilon || m.LandingHeight != 0 && m.LandingHeight != m.Height {
				return fmt.Errorf("invalid mantle depth/landing %q", c.ID)
			}
			if m.LandingHeight > 0 {
				v := local(m.Landing, c.Position, c.Yaw)
				if math.Abs(v.X)+radiusFor(z) > c.Size.X/2 || math.Abs(v.Z)+radiusFor(z) > c.Size.Z/2 {
					return fmt.Errorf("unsupported mantle footprint %q", c.ID)
				}
			}
			if !finite(m.Height, m.Depth, m.LandingHeight) || c.Shape != "box" || !(c.Kind == "crate" || c.Kind == "fence") || m.Height != c.Height || m.Height < .4 || m.Height > 1.6 || m.Depth <= 0 || m.Depth > 4 || m.LandingHeight < 0 || m.LandingHeight > m.Height {
				return fmt.Errorf("invalid mantle target %q", c.ID)
			}
		}
	}
	for _, r := range routes {
		if !r.Valid() || seen[r.ID] || !z.safePath(r, locomotion.TraversalState{From: r.Start}, volumes) {
			return fmt.Errorf("unsafe traversal route %q", r.ID)
		}
		if r.EndHeight > 0 && z.groundAt(protocol.Vector{X: r.End.X, Z: r.End.Z}, r.EndHeight) != r.EndHeight {
			return fmt.Errorf("unsupported traversal landing %q", r.ID)
		}
		seen[r.ID] = true
	}
	return nil
}

func (z ZoneConfig) groundAt(p protocol.Vector, height float64) float64 {
	ground := 0.0
	for _, c := range z.Colliders {
		if c.Kind == "building" || c.Height > height+collisionEpsilon || c.Height <= ground {
			continue
		}
		for _, part := range c.parts() {
			if part.overlaps(p, radiusFor(z)) {
				ground = c.Height
			}
		}
	}
	for _, b := range z.Buildings {
		if !b.Roof.Climbable {
			continue
		}
		top := b.Height + b.Roof.Thickness
		v := local(p, b.Position, b.Yaw)
		if top <= height+collisionEpsilon && math.Abs(v.X) <= b.Footprint.X/2-radiusFor(z) && math.Abs(v.Z) <= b.Footprint.Z/2-radiusFor(z) {
			ground = max(ground, top)
		}
	}
	return ground
}

func (z *zone) movementGrid(height float64) *CollisionGrid {
	if height <= collisionEpsilon || len(z.cfg.Colliders) == 0 {
		return z.collision
	}
	var colliders []Collider
	for _, c := range z.cfg.Colliders {
		if c.Height > height+collisionEpsilon {
			colliders = append(colliders, c)
		}
	}
	return NewCollisionGrid(colliders, radiusFor(z.cfg), z.cfg.CollisionCellSize)
}

// Traverse requests a content target using the authenticated subscription only.
func (w *World) Traverse(ctx context.Context, sub *Subscription, targetID string) error {
	return w.request(command{ctx: ctx, kind: "traverse", sub: sub, targetID: targetID}).err
}

func (w *World) applyTraverse(cmd command) result {
	if cmd.sub == nil || w.active[cmd.sub.character] != cmd.sub {
		return result{err: ErrClosed}
	}
	z := w.zones[cmd.sub.zone]
	p := z.players[cmd.sub.character]
	s := &p.entity.Movement
	if p.entity.Health.Dead || p.seatID != "" || s.Traversal.RouteID != "" || s.TraversalCooldown > 0 || s.Remaining > collisionEpsilon || p.entity.Flight.Height != p.entity.Flight.Ground || p.entity.Flight.Velocity != 0 {
		return result{err: ErrInput}
	}
	for _, r := range z.cfg.routes() {
		if r.ID == cmd.targetID {
			dx, dz := r.End.X-r.Start.X, r.End.Z-r.Start.Z
			if math.Hypot(p.entity.Position.X-(r.Start.X+r.End.X)/2, p.entity.Position.Z-(r.Start.Z+r.End.Z)/2) > 1.6 || math.Hypot(p.entity.Position.X-r.Start.X, p.entity.Position.Z-r.Start.Z) > .8 {
				return result{err: ErrProximity}
			}
			if math.Abs(p.entity.Flight.Height-r.StartHeight) > collisionEpsilon || (-math.Sin(p.entity.Yaw)*dx-math.Cos(p.entity.Yaw)*dz)/math.Hypot(dx, dz) < .4 {
				return result{err: ErrInput}
			}
			candidate := locomotion.TraversalState{RouteID: r.ID, From: locomotion.Vector{X: p.entity.Position.X, Z: p.entity.Position.Z}}
			if !z.cfg.safePath(r, candidate, z.cfg.traversalVolumes()) {
				return result{err: ErrInput}
			}
			s.Traversal = candidate
			s.Mode = r.Kind
			s.Remaining = 0
			s.Velocity = locomotion.Vector{}
			s.TraversalCooldown = r.Duration + .4
			p.entity.Pose = &protocol.Pose{Kind: r.Kind, TargetID: r.ID}
			p.entity.Yaw = math.Atan2(-dx, -dz)
			p.move = protocol.Vector{}
			p.movement = nil
			return result{}
		}
	}
	return result{err: ErrInput}
}

// advanceTraversal advances once per world tick; movement input cannot alter it.
func (z *zone) advanceTraversal(p *player) bool {
	s := &p.entity.Movement
	s.TraversalCooldown = max(0, s.TraversalCooldown-TickInterval.Seconds())
	if s.Traversal.RouteID == "" {
		return false
	}
	routes := z.cfg.routes()
	if s.Traversal.ClimbRoute != nil {
		routes = append(routes, *s.Traversal.ClimbRoute)
	}
	for _, r := range routes {
		if r.ID == s.Traversal.RouteID {
			if s.Traversal.Returning || !z.cfg.safePath(r, s.Traversal, z.cfg.traversalVolumes()) {
				s.Traversal.Returning = true
				// Reverse along the same checked path rather than teleport to the origin.
				s.Traversal.Elapsed = max(0, s.Traversal.Elapsed-TickInterval.Seconds())
				point, height := r.Sample(s.Traversal)
				p.entity.Position = protocol.Vector{X: point.X, Z: point.Z}
				p.entity.Flight = locomotion.Flight{Height: height, Ground: r.StartHeight}
				if s.Traversal.Elapsed <= collisionEpsilon {
					s.Traversal = locomotion.TraversalState{}
					s.Mode = "idle"
					p.entity.Pose = nil
				}
				return true
			}
			s.Traversal.Elapsed = min(r.Duration, s.Traversal.Elapsed+TickInterval.Seconds())
			point, height := r.Sample(s.Traversal)
			p.entity.Position = protocol.Vector{X: point.X, Z: point.Z}
			p.entity.Flight = locomotion.Flight{Height: height, Ground: r.StartHeight}
			if s.Traversal.Elapsed >= r.Duration-collisionEpsilon {
				s.Traversal = locomotion.TraversalState{}
				s.Mode = "idle"
				p.entity.Pose = nil
				p.entity.Flight = locomotion.Flight{Height: r.EndHeight, Ground: r.EndHeight}
			}
			return true
		}
	}
	// Content is immutable at runtime. Unknown active routes are canceled in place.
	s.Traversal = locomotion.TraversalState{}
	s.Mode = "idle"
	p.entity.Pose = nil
	return true
}
