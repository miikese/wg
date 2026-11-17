package world

import (
	"math"
	"slices"
	"strings"

	"github.com/project-mission/project-mission/server/internal/protocol"
)

type cell struct{ x, z int }
type grid struct {
	size  float64
	cells map[cell][]*player
}

func newGrid(size float64) *grid { return &grid{size: size, cells: make(map[cell][]*player)} }
func (g *grid) key(v protocol.Vector) cell {
	return cell{int(math.Floor(v.X / g.size)), int(math.Floor(v.Z / g.size))}
}
func (g *grid) add(p *player) { k := g.key(p.entity.Position); g.cells[k] = append(g.cells[k], p) }
func (g *grid) nearby(v protocol.Vector, radius float64) []protocol.Entity {
	entities := make([]protocol.Entity, 0)
	g.visit(v, radius, func(entity protocol.Entity) { entities = append(entities, entity) })
	slices.SortFunc(entities, func(a, b protocol.Entity) int { return strings.Compare(a.ID, b.ID) })
	return entities
}

func (g *grid) visit(v protocol.Vector, radius float64, visit func(protocol.Entity)) {
	min := g.key(protocol.Vector{X: v.X - radius, Z: v.Z - radius})
	max := g.key(protocol.Vector{X: v.X + radius, Z: v.Z + radius})
	for x := min.x; x <= max.x; x++ {
		for z := min.z; z <= max.z; z++ {
			for _, p := range g.cells[cell{x, z}] {
				dx, dz := p.entity.Position.X-v.X, p.entity.Position.Z-v.Z
				if dx*dx+dz*dz <= radius*radius {
					visit(p.entity)
				}
			}
		}
	}
}
