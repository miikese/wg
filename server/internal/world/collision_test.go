package world

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"testing"
	"time"

	"github.com/project-mission/project-mission/server/internal/protocol"
)

func TestSharedCollisionFixture(t *testing.T) {
	raw, err := os.ReadFile("../../../content/tests/collision_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Tolerance float64 `json:"tolerance"`
		Cases     []struct {
			Name                  string     `json:"name"`
			Colliders             []Collider `json:"colliders"`
			Radius                float64    `json:"player_radius"`
			CellSize              float64    `json:"cell_size"`
			Start, Move, Expected protocol.Vector
			Speed                 float64
			Steps                 int
			Bounds                Bounds
		} `json:"cases"`
	}
	if err = json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) < 30 {
		t.Fatal("need at least 30 shared cases")
	}
	for _, tc := range fixture.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			g := NewCollisionGrid(tc.Colliders, tc.Radius, tc.CellSize)
			p := tc.Start
			if !g.Clear(p, tc.Radius) {
				t.Fatal("fixture must begin outside solids")
			}
			for i := 0; i < tc.Steps; i++ {
				before := p
				p = g.Move(p, tc.Move, tc.Speed*TickInterval.Seconds(), tc.Bounds)
				if !g.Clear(p, tc.Radius) {
					t.Fatalf("penetration at step %d: %+v", i, p)
				}
				if math.Hypot(p.X-before.X, p.Z-before.Z) > tc.Speed*TickInterval.Seconds()+fixture.Tolerance {
					t.Fatal("collision exceeded speed cap")
				}
			}
			if math.Hypot(p.X-tc.Expected.X, p.Z-tc.Expected.Z) > fixture.Tolerance {
				t.Fatalf("got %+v expected %+v", p, tc.Expected)
			}
		})
	}
}

func TestCollisionAuthorityStopsSlidingPlayerAndAcknowledgesInput(t *testing.T) {
	w, now := testWorld(t)
	z := w.zones["hub"]
	z.cfg.Colliders = []Collider{{ID: "wall", Kind: "building", Shape: "box", Position: protocol.Vector{X: 2}, Size: protocol.Vector{X: 1, Z: 10}, Height: 3, Color: "64788c"}}
	z.collision = NewCollisionGrid(z.cfg.Colliders, .4, 8)
	s := joinTest(t, w, "self", now)
	p := z.players["self"]
	for i := 1; i <= 12; i++ {
		at := now.Add(time.Duration(i) * TickInterval)
		if r := w.apply(command{ctx: context.Background(), kind: "input", sub: s, move: protocol.Vector{X: 1, Z: 1}, seq: uint64(i)}, at); r.err != nil {
			t.Fatal(r.err)
		}
		w.step(at)
		messages := drain(s)
		last := messages[len(messages)-1]
		if last.SelfPosition == nil || *last.SelfPosition != p.entity.Position || last.LastSeq != uint64(i) {
			t.Fatalf("missing authoritative feedback: %+v", last)
		}
	}
	if math.Abs(p.entity.Position.X-1.1) > 1e-6 || p.entity.Position.Z < 2 {
		t.Fatalf("failed wall slide: %+v", p.entity.Position)
	}
}

func TestCollisionContentRejectsBlockedRoutesAndInvalidGeometry(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*ZoneConfig)
	}{
		{"spawn", func(z *ZoneConfig) { z.Colliders[0].Position = z.Spawn }},
		{"store", func(z *ZoneConfig) { z.Colliders[0].Position = z.ClothingStores[0].Position }},
		{"road", func(z *ZoneConfig) { z.Colliders[0].Position = protocol.Vector{Z: -42} }},
		{"duplicate", func(z *ZoneConfig) { z.Colliders[1].ID = z.Colliders[0].ID }},
		{"negative size", func(z *ZoneConfig) { z.Colliders[0].Size.X = -1 }},
		{"nonfinite", func(z *ZoneConfig) { z.Colliders[0].Yaw = math.NaN() }},
		{"narrow door", func(z *ZoneConfig) { z.Colliders[0].Gap.Width = .6 }},
		{"unknown shape", func(z *ZoneConfig) { z.Colliders[0].Shape = "triangle" }},
		{"incompatible kind", func(z *ZoneConfig) { z.Colliders[0].Kind = "tree" }},
		{"speed cap", func(z *ZoneConfig) { z.Speed = 41 }},
		{"too small grid", func(z *ZoneConfig) { z.CollisionCellSize = .1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := testContent(t)
			tc.change(&c.Zones[0])
			if c.Validate() == nil {
				t.Fatal("invalid collision content accepted")
			}
		})
	}
}

func TestCollisionGridQueriesOnlyNearbyObjects(t *testing.T) {
	c := testContent(t)
	g := NewCollisionGrid(c.Zones[0].Colliders, .4, 8)
	if got := len(g.query(protocol.Vector{}, protocol.Vector{X: .3}, .4)); got >= len(g.parts)/4 {
		t.Fatalf("spawn query visited too many remote parts: %d/%d", got, len(g.parts))
	}
	if len(g.query(protocol.Vector{X: -21, Z: -16}, protocol.Vector{X: -20, Z: -16}, .4)) == 0 {
		t.Fatal("building missing from spatial grid")
	}
}

func BenchmarkCollisionGridMove(b *testing.B) {
	c, err := LoadContent("../../../content/world.json")
	if err != nil {
		b.Fatal(err)
	}
	z := c.Zones[0]
	g := NewCollisionGrid(z.Colliders, .4, 8)
	start := protocol.Vector{X: -21, Z: -17}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		g.Move(start, protocol.Vector{X: 1, Z: 1}, .3, z.Bounds)
	}
}

func TestLiveCollisionWorldStopsAndSlides(t *testing.T) {
	c := testContent(t)
	z := &c.Zones[0]
	z.Roads = nil
	z.Buildings = nil
	z.BuildingIDs = nil
	z.InteractionPoints = nil
	z.ClothingStores = nil
	z.Colliders = []Collider{{ID: "wall", Kind: "building", Shape: "box", Position: protocol.Vector{X: 1.5}, Size: protocol.Vector{X: 1, Z: 30}, Height: 3, Color: "64788c"}}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	now := time.Now()
	clock, err := NewClock(now, 24*time.Minute, c.Clock)
	if err != nil {
		t.Fatal(err)
	}
	w, err := Start(ctx, c, clock)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	s, err := w.Join(ctx, Character{ID: "self", Name: "self"}, "hub")
	if err != nil {
		t.Fatal(err)
	}
	ticker := time.NewTicker(TickInterval)
	defer ticker.Stop()
	var seq uint64
	for {
		select {
		case <-ctx.Done():
			t.Fatal("live collision feedback timed out")
		case <-ticker.C:
			seq++
			if err = w.Input(ctx, s, protocol.Vector{X: 1, Z: 1}, seq); err != nil {
				t.Fatal(err)
			}
		case m := <-s.Messages():
			if m.SelfPosition != nil && m.Type == "delta" {
				if m.SelfPosition.X > .600001 {
					t.Fatalf("live player crossed wall: %+v", m.SelfPosition)
				}
				if m.SelfPosition.Z > 1.5 {
					if m.SelfPosition.X < .59 || m.LastSeq == 0 {
						t.Fatal("slide or acknowledgment missing")
					}
					return
				}
			}
		}
	}
}
