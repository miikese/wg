package world

import (
	"fmt"
	"math"
	"sort"

	"github.com/project-mission/project-mission/server/internal/houses"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

const defaultPlayerRadius = 0.4
const defaultAIClearance = 0.15
const collisionEpsilon = 1e-8

// Collider is both authoritative geometry and the browser's solid-object source.
// Sizes are full horizontal dimensions; yaw follows Three.js rotation about Y.
type Collider struct {
	Material  string          `json:"material,omitempty"`
	Climbable bool            `json:"climbable,omitempty"`
	Mantle    *MantleTarget   `json:"mantle,omitempty"`
	Source    string          `json:"source,omitempty"`
	ID        string          `json:"id"`
	Kind      string          `json:"kind"`
	Shape     string          `json:"shape"`
	Position  protocol.Vector `json:"position"`
	Size      protocol.Vector `json:"size,omitempty"`
	Radius    float64         `json:"radius,omitempty"`
	Yaw       float64         `json:"yaw,omitempty"`
	Height    float64         `json:"height"`
	Color     string          `json:"color"`
	Gap       *DoorGap        `json:"gap,omitempty"`
}

// DoorGap cuts a rectangular recess from an edge of a building footprint.
type DoorGap struct {
	Side   string  `json:"side"`
	Offset float64 `json:"offset"`
	Width  float64 `json:"width"`
	Depth  float64 `json:"depth"`
}

// Road reserves a navigable rectangle and supplies the matching rendered road.
type Road struct {
	Position protocol.Vector `json:"position"`
	Size     protocol.Vector `json:"size"`
}

type collisionPart struct {
	position, size protocol.Vector
	radius, yaw    float64
}

func radiusFor(z ZoneConfig) float64 {
	if z.PlayerRadius > 0 {
		return z.PlayerRadius
	}
	return defaultPlayerRadius
}

func local(p, center protocol.Vector, yaw float64) protocol.Vector {
	x, z := p.X-center.X, p.Z-center.Z
	c, s := math.Cos(yaw), math.Sin(yaw)
	return protocol.Vector{X: x*c - z*s, Z: x*s + z*c}
}

func transformed(p, center protocol.Vector, yaw float64) protocol.Vector {
	c, s := math.Cos(yaw), math.Sin(yaw)
	return protocol.Vector{X: center.X + p.X*c + p.Z*s, Z: center.Z - p.X*s + p.Z*c}
}

func (c Collider) parts() []collisionPart {
	if c.Gap == nil || c.Shape == "circle" {
		return []collisionPart{{position: c.Position, size: c.Size, radius: c.Radius, yaw: c.Yaw}}
	}
	hx, hz, g := c.Size.X/2, c.Size.Z/2, c.Gap
	x0, x1, z0, z1 := g.Offset-g.Width/2, g.Offset+g.Width/2, -hz, hz
	switch g.Side {
	case "front":
		z0 = hz - g.Depth
	case "back":
		z1 = -hz + g.Depth
	case "left":
		x0, x1, z0, z1 = -hx, -hx+g.Depth, g.Offset-g.Width/2, g.Offset+g.Width/2
	case "right":
		x0, x1, z0, z1 = hx-g.Depth, hx, g.Offset-g.Width/2, g.Offset+g.Width/2
	}
	parts := make([]collisionPart, 0, 4)
	for _, rect := range [][4]float64{{-hx, x0, -hz, hz}, {x1, hx, -hz, hz}, {x0, x1, -hz, z0}, {x0, x1, z1, hz}} {
		if rect[1]-rect[0] <= collisionEpsilon || rect[3]-rect[2] <= collisionEpsilon {
			continue
		}
		p := protocol.Vector{X: (rect[0] + rect[1]) / 2, Z: (rect[2] + rect[3]) / 2}
		parts = append(parts, collisionPart{position: transformed(p, c.Position, c.Yaw), size: protocol.Vector{X: rect[1] - rect[0], Z: rect[3] - rect[2]}, yaw: c.Yaw})
	}
	return parts
}

func (p collisionPart) overlaps(center protocol.Vector, radius float64) bool {
	v := local(center, p.position, p.yaw)
	if p.radius > 0 {
		return math.Hypot(v.X, v.Z) < p.radius+radius-collisionEpsilon
	}
	x := v.X - max(-p.size.X/2, min(p.size.X/2, v.X))
	z := v.Z - max(-p.size.Z/2, min(p.size.Z/2, v.Z))
	return math.Hypot(x, z) < radius-collisionEpsilon
}

// segmentBox and segmentCircle return first contact of a swept point. A circle
// against an OBB is exactly the union of two expanded strips and four round caps.
func segmentBox(p, d protocol.Vector, hx, hz float64) float64 {
	entry, exit := math.Inf(-1), math.Inf(1)
	for _, axis := range [][3]float64{{p.X, d.X, hx}, {p.Z, d.Z, hz}} {
		if math.Abs(axis[1]) < 1e-15 {
			if math.Abs(axis[0]) >= axis[2]-collisionEpsilon {
				return 1
			}
			continue
		}
		a, b := (-axis[2]-axis[0])/axis[1], (axis[2]-axis[0])/axis[1]
		if a > b {
			a, b = b, a
		}
		entry, exit = max(entry, a), min(exit, b)
	}
	if entry > exit || exit <= collisionEpsilon || entry >= 1 {
		return 1
	}
	return max(0, entry)
}

func segmentCircle(p, d protocol.Vector, radius float64) float64 {
	a := d.X*d.X + d.Z*d.Z
	if a == 0 {
		return 1
	}
	b := p.X*d.X + p.Z*d.Z
	c := p.X*p.X + p.Z*p.Z - radius*radius
	discriminant := b*b - a*c
	if discriminant <= 1e-12*a*radius*radius || b >= 0 {
		return 1
	}
	entry := (-b - math.Sqrt(discriminant)) / a
	if entry < -collisionEpsilon || entry >= 1 {
		return 1
	}
	return max(0, entry)
}

func (p collisionPart) contact(start, end protocol.Vector, radius float64) float64 {
	v, finish := local(start, p.position, p.yaw), local(end, p.position, p.yaw)
	d := protocol.Vector{X: finish.X - v.X, Z: finish.Z - v.Z}
	if p.radius > 0 {
		return segmentCircle(v, d, p.radius+radius)
	}
	hx, hz := p.size.X/2, p.size.Z/2
	t := min(segmentBox(v, d, hx+radius, hz), segmentBox(v, d, hx, hz+radius))
	for _, x := range []float64{-hx, hx} {
		for _, z := range []float64{-hz, hz} {
			t = min(t, segmentCircle(protocol.Vector{X: v.X - x, Z: v.Z - z}, d, radius))
		}
	}
	return t
}

func (p collisionPart) aabb() Bounds {
	hx, hz := p.radius, p.radius
	if p.radius == 0 {
		c, s := math.Abs(math.Cos(p.yaw)), math.Abs(math.Sin(p.yaw))
		hx = (p.size.X*c + p.size.Z*s) / 2
		hz = (p.size.X*s + p.size.Z*c) / 2
	}
	return Bounds{Min: protocol.Vector{X: p.position.X - hx, Z: p.position.Z - hz}, Max: protocol.Vector{X: p.position.X + hx, Z: p.position.Z + hz}}
}

// CollisionGrid is immutable after construction, owned by one world zone.
type CollisionGrid struct {
	parts            []collisionPart
	cells            map[cell][]int
	cellSize, radius float64
}

// NewCollisionGrid indexes solid parts once for a zone's movement and validation.
func NewCollisionGrid(colliders []Collider, radius, cellSize float64) *CollisionGrid {
	if radius <= 0 {
		radius = defaultPlayerRadius
	}
	if cellSize <= 0 {
		cellSize = 8
	}
	g := &CollisionGrid{cells: make(map[cell][]int), cellSize: cellSize, radius: radius}
	for _, c := range colliders {
		g.parts = append(g.parts, c.parts()...)
	}
	for i, p := range g.parts {
		b := p.aabb()
		for x := int(math.Floor(b.Min.X / cellSize)); x <= int(math.Floor(b.Max.X/cellSize)); x++ {
			for z := int(math.Floor(b.Min.Z / cellSize)); z <= int(math.Floor(b.Max.Z/cellSize)); z++ {
				g.cells[cell{x, z}] = append(g.cells[cell{x, z}], i)
			}
		}
	}
	return g
}

func (g *CollisionGrid) query(start, end protocol.Vector, radius float64) []int {
	seen := make(map[int]bool)
	for x := int(math.Floor((min(start.X, end.X) - radius) / g.cellSize)); x <= int(math.Floor((max(start.X, end.X)+radius)/g.cellSize)); x++ {
		for z := int(math.Floor((min(start.Z, end.Z) - radius) / g.cellSize)); z <= int(math.Floor((max(start.Z, end.Z)+radius)/g.cellSize)); z++ {
			for _, i := range g.cells[cell{x, z}] {
				seen[i] = true
			}
		}
	}
	ids := make([]int, 0, len(seen))
	for i := range seen {
		ids = append(ids, i)
	}
	sort.Ints(ids)
	return ids
}

// Clear reports whether a circle at p is outside every nearby solid part.
func (g *CollisionGrid) Clear(p protocol.Vector, radius float64) bool {
	for _, i := range g.query(p, p, radius) {
		if g.parts[i].overlaps(p, radius) {
			return false
		}
	}
	return true
}

// LineOfSight reports whether the segment from start to end is unobstructed by
// solid geometry (used by server-side AI perception; never fed by clients).
// A thin clearance radius keeps dodging around a corner from counting as a
// line of sight.
func (g *CollisionGrid) LineOfSight(start, end protocol.Vector) bool {
	if g == nil {
		return true
	}
	contact := g.axis(start, end, defaultAIClearance)
	return math.Hypot(contact.X-start.X, contact.Z-start.Z) >= math.Hypot(end.X-start.X, end.Z-start.Z)-collisionEpsilon
}

func (g *CollisionGrid) axis(start, end protocol.Vector, radius float64) protocol.Vector {
	t := 1.0
	for _, i := range g.query(start, end, max(g.radius, radius)) {
		t = min(t, g.parts[i].contact(start, end, radius))
	}
	dx, dz := end.X-start.X, end.Z-start.Z
	if t < 1 {
		t = max(0, t-collisionEpsilon/math.Max(math.Hypot(dx, dz), collisionEpsilon))
	}
	return protocol.Vector{X: start.X + dx*t, Z: start.Z + dz*t}
}

// Move normalizes intent, sweeps X then Z in <= radius/2 steps and preserves the
// center bounds. Swept contact prevents even a thin, rotated wall being skipped.
func (g *CollisionGrid) Move(p, move protocol.Vector, distance float64, bounds Bounds) protocol.Vector {
	if length := math.Hypot(move.X, move.Z); length > 1 {
		move.X /= length
		move.Z /= length
	}
	dx, dz := move.X*distance, move.Z*distance
	if dx == 0 && dz == 0 {
		return protocol.Vector{X: max(bounds.Min.X, min(bounds.Max.X, p.X)), Z: max(bounds.Min.Z, min(bounds.Max.Z, p.Z))}
	}
	if g == nil || len(g.parts) == 0 {
		return protocol.Vector{X: max(bounds.Min.X, min(bounds.Max.X, p.X+dx)), Z: max(bounds.Min.Z, min(bounds.Max.Z, p.Z+dz))}
	}
	steps := max(1, int(math.Ceil(math.Max(math.Abs(dx), math.Abs(dz))/(g.radius*.5))))
	for i := 0; i < steps; i++ {
		p = g.axis(p, protocol.Vector{X: max(bounds.Min.X, min(bounds.Max.X, p.X+dx/float64(steps))), Z: p.Z}, g.radius)
		p = g.axis(p, protocol.Vector{X: p.X, Z: max(bounds.Min.Z, min(bounds.Max.Z, p.Z+dz/float64(steps)))}, g.radius)
	}
	return p
}

func finite(values ...float64) bool {
	for _, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 1e6 {
			return false
		}
	}
	return true
}

func (z ZoneConfig) validateCollision() error {
	if len(z.Colliders) > 4096 || !finite(z.PlayerRadius, z.CollisionCellSize) || z.PlayerRadius < 0 || z.PlayerRadius > 2 || z.CollisionCellSize < 0 || z.CollisionCellSize > 64 {
		return fmt.Errorf("invalid collision settings in %q", z.ID)
	}
	if len(z.Colliders) > 0 && (z.Speed > 40 || z.CollisionCellSize < 1 || radiusFor(z) < .1) {
		return fmt.Errorf("unsafe collision speed/grid/radius in %q", z.ID)
	}
	seen := make(map[string]bool)
	for _, c := range z.Colliders {
		if c.ID == "" || len(c.ID) > 128 || seen[c.ID] || !finite(c.Position.X, c.Position.Z, c.Size.X, c.Size.Z, c.Radius, c.Yaw, c.Height) || c.Height <= 0 || c.Height > 100 {
			return fmt.Errorf("invalid collider %q", c.ID)
		}
		seen[c.ID] = true
		if !(c.Kind == "building" || c.Kind == "tree" || c.Kind == "lamp" || c.Kind == "bench" || c.Kind == "car" || c.Kind == "crate" || c.Kind == "fence") {
			return fmt.Errorf("invalid collider kind %q", c.ID)
		}
		if !(c.Shape == "circle" && c.Radius > 0 && c.Radius <= 32 && c.Size == (protocol.Vector{}) || c.Shape == "box" && c.Size.X > 0 && c.Size.X <= 64 && c.Size.Z > 0 && c.Size.Z <= 64 && c.Radius == 0) {
			return fmt.Errorf("invalid collider shape %q", c.ID)
		}
		boxKind := c.Kind == "building" || c.Kind == "car" || c.Kind == "crate" || c.Kind == "fence"
		if boxKind != (c.Shape == "box") {
			return fmt.Errorf("collider shape does not match kind %q", c.ID)
		}
		if len(c.Color) != 6 {
			return fmt.Errorf("invalid collider color %q", c.ID)
		}
		for _, ch := range c.Color {
			if !stringsContainsHex(ch) {
				return fmt.Errorf("invalid collider color %q", c.ID)
			}
		}
		if c.Gap != nil {
			g := c.Gap
			width, depth := c.Size.X, c.Size.Z
			if g.Side == "left" || g.Side == "right" {
				width, depth = depth, width
			}
			if c.Shape != "box" || c.Kind != "building" || !finite(g.Offset, g.Width, g.Depth) || !(g.Side == "front" || g.Side == "back" || g.Side == "left" || g.Side == "right") || g.Width < radiusFor(z)*2+.1 || g.Depth <= 0 || g.Depth > depth || math.Abs(g.Offset)+g.Width/2 > width/2 {
				return fmt.Errorf("invalid doorway %q", c.ID)
			}
		}
		for _, p := range c.parts() {
			b := p.aabb()
			if !z.contains(b.Min) || !z.contains(b.Max) {
				return fmt.Errorf("collider %q outside bounds", c.ID)
			}
		}
	}
	g := NewCollisionGrid(z.Colliders, radiusFor(z), z.CollisionCellSize)
	protected := append([]houses.Point{{Position: z.Spawn, Radius: radiusFor(z)}}, z.InteractionPoints...)
	protected = append(protected, z.ClothingStores...)
	for _, p := range protected {
		if !finite(p.Position.X, p.Position.Z, p.Radius) || p.Radius <= 0 || p.Radius > 100 || !z.contains(p.Position) || !g.Clear(p.Position, p.Radius) {
			return fmt.Errorf("collider covers spawn or interaction in %q", z.ID)
		}
	}
	for _, road := range z.Roads {
		if !finite(road.Position.X, road.Position.Z, road.Size.X, road.Size.Z) || road.Size.X <= 0 || road.Size.Z <= 0 || !z.contains(protocol.Vector{X: road.Position.X - road.Size.X/2, Z: road.Position.Z - road.Size.Z/2}) || !z.contains(protocol.Vector{X: road.Position.X + road.Size.X/2, Z: road.Position.Z + road.Size.Z/2}) {
			return fmt.Errorf("invalid road in %q", z.ID)
		}
		for _, part := range g.parts {
			if part.overlapsRoad(road, radiusFor(z)) {
				return fmt.Errorf("collider covers road in %q", z.ID)
			}
		}
	}
	return nil
}

func stringsContainsHex(ch rune) bool {
	return ch >= '0' && ch <= '9' || ch >= 'a' && ch <= 'f' || ch >= 'A' && ch <= 'F'
}

func (p collisionPart) overlapsRoad(r Road, margin float64) bool {
	hx, hz := r.Size.X/2+margin, r.Size.Z/2+margin
	if p.radius > 0 {
		return (collisionPart{position: r.Position, size: protocol.Vector{X: hx * 2, Z: hz * 2}}).overlaps(p.position, p.radius)
	}
	dx, dz := p.position.X-r.Position.X, p.position.Z-r.Position.Z
	c, s := math.Cos(p.yaw), math.Sin(p.yaw)
	for _, axis := range []protocol.Vector{{X: 1}, {Z: 1}, {X: c, Z: -s}, {X: s, Z: c}} {
		gap := math.Abs(dx*axis.X + dz*axis.Z)
		a := hx*math.Abs(axis.X) + hz*math.Abs(axis.Z)
		b := p.size.X/2*math.Abs(axis.X*c-axis.Z*s) + p.size.Z/2*math.Abs(axis.X*s+axis.Z*c)
		if gap >= a+b-collisionEpsilon {
			return false
		}
	}
	return true
}
