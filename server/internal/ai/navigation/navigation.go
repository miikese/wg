// Package navigation provides a cell-based walkable grid and A* pathfinding
// for server-owned AI agents (docs/ai-design.md §6).
//
// The package is pure: the host (a world zone) marks blocked cells from its
// own collision geometry, then asks for waypoints. Agents never navigate
// through cells the host has not validated.
package navigation

import (
	"container/heap"
	"math"
)

// Point is a horizontal grid coordinate in server metres.
type Point struct {
	X, Z float64
}

// Grid is a uniform cell discretisation of a bounded area. blocked holds one
// bit per cell; true means the cell centre is inside geometry (or a margin
// around it) and is not walkable.
type Grid struct {
	minX, minZ float64
	cell       float64
	cols, rows int
	blocked    []bool
}

// NewGrid builds a grid covering the axis-aligned box with the given cell
// size. cell must be positive.
func NewGrid(minX, minZ, maxX, maxZ, cell float64) *Grid {
	if cell <= 0 {
		cell = 1
	}
	cols := int(math.Ceil((maxX - minX) / cell))
	rows := int(math.Ceil((maxZ - minZ) / cell))
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	return &Grid{minX: minX, minZ: minZ, cell: cell, cols: cols, rows: rows, blocked: make([]bool, cols*rows)}
}

func (g *Grid) col(x float64) int {
	c := int(math.Floor((x - g.minX) / g.cell))
	if c < 0 {
		return 0
	}
	if c >= g.cols {
		return g.cols - 1
	}
	return c
}

func (g *Grid) row(z float64) int {
	r := int(math.Floor((z - g.minZ) / g.cell))
	if r < 0 {
		return 0
	}
	if r >= g.rows {
		return g.rows - 1
	}
	return r
}

// Center returns the centre of the cell containing the point.
func (g *Grid) Center(p Point) Point {
	return g.cellCenter(g.col(p.X), g.row(p.Z))
}

func (g *Grid) cellCenter(c, r int) Point {
	return Point{X: g.minX + (float64(c)+.5)*g.cell, Z: g.minZ + (float64(r)+.5)*g.cell}
}

// Block marks every cell whose centre is within radius of (x,z) as blocked.
// Hosts call this once per collider at startup.
func (g *Grid) Block(x, z, radius float64) {
	c0, r0 := g.col(x), g.row(z)
	span := int(math.Ceil(radius / g.cell))
	for dr := -span; dr <= span; dr++ {
		for dc := -span; dc <= span; dc++ {
			c, r := c0+dc, r0+dr
			if c < 0 || c >= g.cols || r < 0 || r >= g.rows {
				continue
			}
			center := g.cellCenter(c, r)
			if math.Hypot(center.X-x, center.Z-z) <= radius {
				g.blocked[r*g.cols+c] = true
			}
		}
	}
}

// Blocked reports whether the cell containing (x,z) is blocked.
func (g *Grid) Blocked(x, z float64) bool {
	return g.blocked[g.row(z)*g.cols+g.col(x)]
}

// Walkable reports whether the cell at (x,z) and its clearance-neighbours are
// free. clearance counts extra cells in each cardinal direction, so a body
// with a footprint wider than one cell can still move along a corridor.
func (g *Grid) Walkable(x, z float64, clearance int) bool {
	c, r := g.col(x), g.row(z)
	for dr := -clearance; dr <= clearance; dr++ {
		for dc := -clearance; dc <= clearance; dc++ {
			cc, rr := c+dc, r+dr
			if cc < 0 || cc >= g.cols || rr < 0 || rr >= g.rows {
				return false
			}
			if g.blocked[rr*g.cols+cc] {
				return false
			}
		}
	}
	return true
}

// Path finds an 8-connected A* route from start to the walkable cell nearest
// to goal. The returned slice starts at the cell adjacent to start and ends at
// the goal cell centre; ok is false when no path exists inside the grid.
func (g *Grid) Path(start, goal Point) ([]Point, bool) {
	sc, sr := g.col(start.X), g.row(start.Z)
	gc, gr := g.col(goal.X), g.row(goal.Z)
	if g.blocked[sr*g.cols+sc] {
		// Rounded start: step to the nearest free neighbour first.
		b, found := g.nearestFree(sc, sr)
		if !found {
			return nil, false
		}
		sc, sr = b.c, b.r
	}
	if g.blocked[gr*g.cols+gc] {
		near, found := g.nearestFree(gc, gr)
		if !found {
			return nil, false
		}
		gc, gr = near.c, near.r
	}
	if sc == gc && sr == gr {
		return []Point{g.cellCenter(gc, gr)}, true
	}

	const (
		openMask   = 1
		closedMask = 2
	)
	visited := make([]uint8, g.cols*g.rows)
	gScore := make([]float64, g.cols*g.rows)
	came := make([]int32, g.cols*g.rows)
	for i := range gScore {
		gScore[i] = math.Inf(1)
		came[i] = -1
	}
	startIdx := sr*g.cols + sc
	gScore[startIdx] = 0
	frontier := &aStarHeap{{idx: startIdx, f: octile(float64(sc), float64(sr), float64(gc), float64(gr))}}
	heap.Init(frontier)
	visited[startIdx] = openMask

	for frontier.Len() > 0 {
		cur := heap.Pop(frontier).(aStarNode)
		c, r := cur.idx%g.cols, cur.idx/g.cols
		if c == gc && r == gr {
			return g.reconstruct(came, gc, gr, sc, sr), true
		}
		visited[cur.idx] |= closedMask
		gc0 := gScore[cur.idx]
		for d := 0; d < 8; d++ {
			nc, nr := c+dirs[d][0], r+dirs[d][1]
			if nc < 0 || nc >= g.cols || nr < 0 || nr >= g.rows {
				continue
			}
			ni := nr*g.cols + nc
			if g.blocked[ni] || visited[ni]&closedMask != 0 {
				continue
			}
			step := 1.0
			if d&1 == 1 {
				step = math.Sqrt2
			}
			alt := gc0 + step
			if visited[ni]&openMask == 0 || alt < gScore[ni] {
				gScore[ni] = alt
				came[ni] = int32(cur.idx)
				if visited[ni]&openMask == 0 {
					visited[ni] |= openMask
					heap.Push(frontier, aStarNode{idx: ni, f: alt + octile(float64(nc), float64(nr), float64(gc), float64(gr))})
				}
			}
		}
	}
	return nil, false
}

// nearestFree returns a free cell reachable from (c,r) by 8-directional
// search, used to round blocked start/goal positions out of geometry.
func (g *Grid) nearestFree(c, r int) (struct{ c, r int }, bool) {
	for radius := 1; radius <= 12; radius++ {
		for dc := -radius; dc <= radius; dc++ {
			for dr := -radius; dr <= radius; dr++ {
				nc, nr := c+dc, r+dr
				if nc < 0 || nc >= g.cols || nr < 0 || nr >= g.rows {
					continue
				}
				if !g.blocked[nr*g.cols+nc] {
					return struct{ c, r int }{nc, nr}, true
				}
			}
		}
	}
	return struct{ c, r int }{}, false
}

func (g *Grid) reconstruct(came []int32, gc, gr, sc, sr int) []Point {
	idx := gr*g.cols + gc
	cells := []Point{g.cellCenter(gc, gr)}
	for came[idx] >= 0 {
		idx = int(came[idx])
		c, r := idx%g.cols, idx/g.cols
		if c == sc && r == sr {
			break
		}
		cells = append(cells, g.cellCenter(c, r))
	}
	// Reverse so the caller walks from closest to goal.
	for i, j := 0, len(cells)-1; i < j; i, j = i+1, j-1 {
		cells[i], cells[j] = cells[j], cells[i]
	}
	return cells
}

// Step moves pos toward target by speed*dt (clamped at the remaining
// distance). Collision is the host's concern; this only supplies geometry-free
// straight-line movement toward a waypoint.
func Step(pos, target Point, speed, dt float64) Point {
	dx, dz := target.X-pos.X, target.Z-pos.Z
	d := math.Hypot(dx, dz)
	if d <= 1e-9 {
		return pos
	}
	distance := speed * dt
	if distance >= d {
		return target
	}
	return Point{X: pos.X + dx/d*distance, Z: pos.Z + dz/d*distance}
}

func octile(c1, r1, c2, r2 float64) float64 {
	dx := math.Abs(c1 - c2)
	dz := math.Abs(r1 - r2)
	return dx + dz + (math.Sqrt2-2)*math.Min(dx, dz)
}

var dirs = [8][2]int{{0, -1}, {1, -1}, {1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}}

type aStarNode struct {
	idx int
	f   float64
}

type aStarHeap []aStarNode

func (h aStarHeap) Len() int           { return len(h) }
func (h aStarHeap) Less(i, j int) bool { return h[i].f < h[j].f }
func (h aStarHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *aStarHeap) Push(v any)        { *h = append(*h, v.(aStarNode)) }
func (h *aStarHeap) Pop() any {
	old := *h
	n := len(old)
	v := old[n-1]
	*h = old[:n-1]
	return v
}
