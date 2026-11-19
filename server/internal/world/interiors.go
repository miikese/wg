package world

import (
	"fmt"
	"math"
	"path/filepath"

	"github.com/project-mission/project-mission/server/internal/protocol"
)

// FurnitureVector includes visual height while movement stays on the x/z plane.
type FurnitureVector struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
}

// Furniture is a procedural object and its explicitly authored collision box.
type Furniture struct {
	ID       string          `json:"id"`
	Type     string          `json:"type"`
	Title    string          `json:"title"`
	Position FurnitureVector `json:"position"`
	Rotation float64         `json:"rotation"`
	Size     FurnitureVector `json:"size"`
	Colors   struct {
		Body   string `json:"body"`
		Trim   string `json:"trim"`
		Detail string `json:"detail"`
	} `json:"colors"`
	Collision struct {
		Offset protocol.Vector `json:"offset"`
		Size   protocol.Vector `json:"size"`
		Height float64         `json:"height"`
		Solid  bool            `json:"solid"`
	} `json:"collision"`
	Interaction *FurnitureInteraction `json:"interaction,omitempty"`
}

// FurnitureInteraction identifies existing wardrobe/board use or public seats.
type FurnitureInteraction struct {
	Kind     string          `json:"kind"`
	Position protocol.Vector `json:"position"`
	Radius   float64         `json:"radius"`
	Seats    []FurnitureSeat `json:"seats,omitempty"`
}

// FurnitureSeat is a clear ground anchor in front of the seat cushion.
type FurnitureSeat struct {
	ID       string          `json:"id"`
	Position protocol.Vector `json:"position"`
	Yaw      float64         `json:"yaw"`
}

type interiorDefinition struct {
	ID         string      `json:"id"`
	BuildingID string      `json:"building_id"`
	LightColor string      `json:"light_color"`
	Furniture  []Furniture `json:"furniture"`
}

func furnitureType(kind string) bool {
	switch kind {
	case "clothes_shelf", "clothes_rack", "counter", "cash_register", "mannequin", "mirror", "wardrobe", "table", "chair", "sofa", "bed", "tv", "lamp", "plant", "rug", "crate", "kitchen_counter", "coffee_machine", "briefing_table":
		return true
	default:
		return false
	}
}

func (b *Building) loadInterior(root string) error {
	if b.InteriorID == "" {
		return nil
	}
	if !contentID(b.InteriorID) {
		return fmt.Errorf("invalid interior reference %q", b.InteriorID)
	}
	var interior interiorDefinition
	if err := readDefinition(filepath.Join(root, "interiors", b.InteriorID+".json"), &interior); err != nil {
		return fmt.Errorf("interior %q: %w", b.InteriorID, err)
	}
	if interior.ID != b.InteriorID || interior.BuildingID != b.ID || !colorValid(interior.LightColor) || len(interior.Furniture) == 0 || len(interior.Furniture) > 64 {
		return fmt.Errorf("invalid interior %q", b.InteriorID)
	}
	seen := make(map[string]bool)
	for _, f := range interior.Furniture {
		if seen[f.ID] {
			return fmt.Errorf("duplicate furniture %q", f.ID)
		}
		seen[f.ID] = true
		if err := f.Validate(*b); err != nil {
			return err
		}
	}
	b.Furniture = interior.Furniture
	b.InteriorLightColor = interior.LightColor
	return nil
}

// Validate checks silhouettes, bounds, floor collision and interaction roles.
func (f Furniture) Validate(b Building) error {
	if math.Abs(f.Collision.Offset.X)+f.Collision.Size.X/2 > f.Size.X/2+.01 || math.Abs(f.Collision.Offset.Z)+f.Collision.Size.Z/2 > f.Size.Z/2+.01 {
		return fmt.Errorf("collision outside furniture %q", f.ID)
	}
	if !contentID(f.ID) || len(f.ID) > 32 || !furnitureType(f.Type) || f.Title == "" || len(f.Title) > 80 || !finite(f.Position.X, f.Position.Y, f.Position.Z, f.Rotation, f.Size.X, f.Size.Y, f.Size.Z, f.Collision.Offset.X, f.Collision.Offset.Z, f.Collision.Size.X, f.Collision.Size.Z, f.Collision.Height) || f.Size.X < .05 || f.Size.Z < .05 || f.Size.Y < .01 || f.Position.Y < 0 || f.Position.Y+f.Size.Y > b.Height-.15 || f.Collision.Size.X <= 0 || f.Collision.Size.Z <= 0 || f.Collision.Size.X > f.Size.X+.01 || f.Collision.Size.Z > f.Size.Z+.01 || f.Collision.Height <= 0 || math.Abs(f.Collision.Height-(f.Position.Y+f.Size.Y)) > .05 || !colorValid(f.Colors.Body) || !colorValid(f.Colors.Trim) || !colorValid(f.Colors.Detail) || !f.Collision.Solid && f.Type != "rug" {
		return fmt.Errorf("invalid furniture %q", f.ID)
	}
	for _, v := range []protocol.Vector{{X: -f.Size.X / 2, Z: -f.Size.Z / 2}, {X: f.Size.X / 2, Z: -f.Size.Z / 2}, {X: f.Size.X / 2, Z: f.Size.Z / 2}, {X: -f.Size.X / 2, Z: f.Size.Z / 2}} {
		p := transformed(v, protocol.Vector{X: f.Position.X, Z: f.Position.Z}, f.Rotation)
		if math.Abs(p.X) > b.Footprint.X/2-b.WallThickness || math.Abs(p.Z) > b.Footprint.Z/2-b.WallThickness {
			return fmt.Errorf("furniture outside room %q", f.ID)
		}
	}
	if f.Interaction == nil {
		return nil
	}
	i := f.Interaction
	if !finite(i.Position.X, i.Position.Z, i.Radius) || i.Radius < .5 || i.Radius > 2 {
		return fmt.Errorf("invalid interaction %q", f.ID)
	}
	switch i.Kind {
	case "wardrobe":
		if b.Kind != "clothing_store" || (f.Type != "mirror" && f.Type != "wardrobe") || len(i.Seats) > 0 {
			return fmt.Errorf("invalid wardrobe interaction %q", f.ID)
		}
	case "missions":
		if b.Kind != "missions_hub" || f.Type != "briefing_table" || len(i.Seats) > 0 {
			return fmt.Errorf("invalid board interaction %q", f.ID)
		}
	case "seat":
		if !(f.Type == "chair" && len(i.Seats) == 1 || f.Type == "sofa" && len(i.Seats) == 2) {
			return fmt.Errorf("invalid seats %q", f.ID)
		}
		seen := make(map[string]bool)
		for _, s := range i.Seats {
			if !contentID(s.ID) || len(b.ID)+len(f.ID)+len(s.ID)+2 > 128 || seen[s.ID] || !finite(s.Position.X, s.Position.Z, s.Yaw) {
				return fmt.Errorf("invalid seat %q", f.ID)
			}
			seen[s.ID] = true
		}
	default:
		return fmt.Errorf("unknown furniture interaction %q", f.ID)
	}
	return nil
}

func (b Building) furniturePoint(f Furniture, point protocol.Vector) protocol.Vector {
	p := transformed(point, protocol.Vector{X: f.Position.X, Z: f.Position.Z}, f.Rotation)
	return transformed(p, b.Position, b.Yaw)
}

// FurnitureColliders uses the same local rotation and authored boxes as rendering.
func (b Building) FurnitureColliders() []Collider {
	var result []Collider
	for _, f := range b.Furniture {
		if f.Collision.Solid {
			result = append(result, Collider{ID: b.ID + ":furniture:" + f.ID, Source: b.ID, Kind: "crate", Shape: "box", Position: b.furniturePoint(f, f.Collision.Offset), Size: f.Collision.Size, Yaw: b.Yaw + f.Rotation, Height: f.Collision.Height, Color: f.Colors.Body})
		}
	}
	return result
}

func (z ZoneConfig) validateInteriors() error {
	g := NewCollisionGrid(z.Colliders, radiusFor(z), z.CollisionCellSize)
	for _, b := range z.Buildings {
		seen := make(map[string]bool)
		for _, f := range b.Furniture {
			if seen[f.ID] {
				return fmt.Errorf("duplicate furniture %q", f.ID)
			}
			seen[f.ID] = true
			if err := f.Validate(b); err != nil {
				return err
			}
			if f.Interaction == nil {
				continue
			}
			if f.Interaction.Kind != "seat" {
				p := b.furniturePoint(f, f.Interaction.Position)
				v := local(p, b.Position, b.Yaw)
				if math.Abs(v.X) > b.Footprint.X/2-b.WallThickness-radiusFor(z) || math.Abs(v.Z) > b.Footprint.Z/2-b.WallThickness-radiusFor(z) || !g.Clear(p, f.Interaction.Radius) {
					return fmt.Errorf("blocked furniture interaction %q", f.ID)
				}
			}
			for _, seat := range f.Interaction.Seats {
				p := b.furniturePoint(f, seat.Position)
				v := local(p, b.Position, b.Yaw)
				if math.Abs(v.X) > b.Footprint.X/2-b.WallThickness-radiusFor(z) || math.Abs(v.Z) > b.Footprint.Z/2-b.WallThickness-radiusFor(z) || !g.Clear(p, radiusFor(z)) {
					return fmt.Errorf("blocked seat %q", f.ID)
				}
			}
		}
		for _, expected := range b.FurnitureColliders() {
			found := false
			for _, actual := range z.Colliders {
				if actual == expected {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("missing furniture collider %q", expected.ID)
			}
		}
	}
	return nil
}
