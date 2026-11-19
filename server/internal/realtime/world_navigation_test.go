package realtime_test

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"testing"

	"github.com/coder/websocket"
	"github.com/project-mission/project-mission/server/internal/protocol"
	"github.com/project-mission/project-mission/server/internal/world"
)

// The store test follows content instead of assuming a former outdoor anchor.
func walkToStore(ctx context.Context, t *testing.T, c *websocket.Conn, zone world.ZoneConfig, start, goal protocol.Vector) {
	t.Helper()
	distance := func(a, b protocol.Vector) float64 { return math.Hypot(a.X-b.X, a.Z-b.Z) }
	radius := zone.PlayerRadius
	if radius == 0 {
		radius = .4
	}
	grid := world.NewCollisionGrid(zone.Colliders, radius+.04, 8)
	edge := func(a, b protocol.Vector) bool {
		d := distance(a, b)
		if d == 0 {
			return true
		}
		end := grid.Move(a, protocol.Vector{X: (b.X - a.X) / d, Z: (b.Z - a.Z) / d}, d, zone.Bounds)
		return distance(end, b) < .001
	}
	seed := protocol.Vector{X: math.Round(start.X*2) / 2, Z: math.Round(start.Z*2) / 2}
	if !edge(start, seed) {
		t.Fatal("no clear route start")
	}
	queue := []protocol.Vector{seed}
	previous := map[protocol.Vector]protocol.Vector{seed: seed}
	var end protocol.Vector
	found := false
	for i := 0; i < len(queue) && i < 60000; i++ {
		p := queue[i]
		if distance(p, goal) < .8 && edge(p, goal) {
			end, found = p, true
			break
		}
		for _, d := range []protocol.Vector{{X: .5}, {X: -.5}, {Z: .5}, {Z: -.5}, {X: .5, Z: .5}, {X: .5, Z: -.5}, {X: -.5, Z: .5}, {X: -.5, Z: -.5}} {
			next := protocol.Vector{X: p.X + d.X, Z: p.Z + d.Z}
			if _, seen := previous[next]; seen || !grid.Clear(next, radius+.04) || !edge(p, next) {
				continue
			}
			previous[next] = p
			queue = append(queue, next)
		}
	}
	if !found {
		t.Fatal("no collision-safe store route")
	}
	path := []protocol.Vector{goal}
	for p := end; p != seed; p = previous[p] {
		path = append(path, p)
	}
	path = append(path, seed)
	slices.Reverse(path)
	var seq uint64
	position := start
	input := func(move protocol.Vector) {
		t.Helper()
		seq++
		raw, err := json.Marshal(protocol.ClientMessage{Version: 1, Type: "input", Move: &move, Seq: &seq})
		if err != nil {
			t.Fatal(err)
		}
		send(ctx, t, c, string(raw))
		for {
			m := readType(ctx, t, c, "delta")
			if m.LastSeq >= seq && m.SelfPosition != nil {
				position = *m.SelfPosition
				return
			}
		}
	}
	for i := 0; i < len(path); i++ {
		for i+1 < len(path) && edge(position, path[i+1]) {
			i++
		}
		for distance(position, path[i]) > .12 {
			d := distance(position, path[i])
			magnitude := min(1., d/(zone.Speed*.25))
			input(protocol.Vector{X: (path[i].X - position.X) / d * magnitude, Z: (path[i].Z - position.Z) / d * magnitude})
		}
	}
	input(protocol.Vector{})
	if !zone.ClothingStores[0].Contains(position) {
		t.Fatal("walk did not reach the authored mirror")
	}
}
