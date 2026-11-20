package world

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/project-mission/project-mission/server/internal/protocol"
)

func TestBuildingContentAndDoorPassage(t *testing.T) {
	c := testContent(t)
	z := c.Zones[0]
	if len(z.Buildings) != 6 {
		t.Fatal("expected original five rooms and the Outrider depot")
	}
	for _, b := range z.Buildings {
		t.Run(b.ID, func(t *testing.T) {
			g := NewCollisionGrid(b.WallColliders(), .4, 8)
			p := transformed(protocol.Vector{Z: b.Footprint.Z/2 + 1}, b.Position, b.Yaw)
			move := transformed(protocol.Vector{Z: -1}, protocol.Vector{}, b.Yaw)
			for i := 0; i < 10; i++ {
				p = g.Move(p, move, .3, z.Bounds)
				if !g.Clear(p, .4) {
					t.Fatal("door passage penetrated wall")
				}
			}
			if local(p, b.Position, b.Yaw).Z >= b.Footprint.Z/2-1 {
				t.Fatal("door did not enter the room")
			}
			p = transformed(protocol.Vector{X: b.Footprint.X/2 + 1, Z: -2}, b.Position, b.Yaw)
			move = transformed(protocol.Vector{X: -1}, protocol.Vector{}, b.Yaw)
			for i := 0; i < 10; i++ {
				p = g.Move(p, move, .3, z.Bounds)
			}
			if !g.Clear(p, .4) || local(p, b.Position, b.Yaw).X < b.Footprint.X/2+.39 {
				t.Fatal("right wall/window sill permitted passage")
			}
		})
	}
}

func TestBuildingValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Building)
	}{
		{"floors", func(b *Building) { b.Floors = 2 }},
		{"narrow door", func(b *Building) { b.Door.Size.Width = .7 }},
		{"floating door", func(b *Building) { b.Door.Position.Y += .1 }},
		{"window on ground", func(b *Building) { b.Windows[0].Position.Y = .2 }},
		{"overlap", func(b *Building) { b.Windows[0] = b.Windows[1] }},
		{"outside wall", func(b *Building) { b.Windows[0].Position.Along = 100 }},
		{"nonfinite", func(b *Building) { b.Yaw = math.Inf(1) }},
		{"color", func(b *Building) { b.InteriorLightColor = "yellow" }},
		{"thick wall", func(b *Building) { b.WallThickness = 2 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := testContent(t).Zones[0].Buildings[0]
			tc.change(&b)
			if b.Validate(.4) == nil {
				t.Fatal("invalid building accepted")
			}
		})
	}
	z := testContent(t).Zones[0]
	for i, c := range z.Colliders {
		if c.Source != "" {
			z.Colliders[i].Size.X += .1
			break
		}
	}
	if z.validateBuildings() == nil {
		t.Fatal("altered generated wall accepted")
	}
}

func TestBuildingLoaderRejectsUnknownFieldsAndUnsafeReferences(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "buildings"), 0700); err != nil {
		t.Fatal(err)
	}
	c := testContent(t)
	z := &c.Zones[0]
	b := z.Buildings[0]
	b.InteriorID = ""
	b.Furniture = nil
	z.BuildingIDs = []string{b.ID}
	z.Buildings = nil
	z.Colliders = nil
	z.ClothingStores = nil
	z.InteractionPoints = nil
	z.Roads = nil
	write := func(path string, v any) {
		t.Helper()
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	worldPath := filepath.Join(root, "world.json")
	buildingPath := filepath.Join(root, "buildings", b.ID+".json")
	write(worldPath, c)
	write(buildingPath, b)
	if _, err := LoadContent(worldPath); err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	encoded, _ := json.Marshal(b)
	if err := json.Unmarshal(encoded, &raw); err != nil {
		t.Fatal(err)
	}
	raw["unknown"] = true
	write(buildingPath, raw)
	if _, err := LoadContent(worldPath); err == nil {
		t.Fatal("unknown building field accepted")
	}
	z.BuildingIDs = []string{"../outside"}
	write(worldPath, c)
	if _, err := LoadContent(worldPath); err == nil {
		t.Fatal("unsafe reference accepted")
	}
}
