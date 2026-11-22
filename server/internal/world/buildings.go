package world

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"

	"github.com/project-mission/project-mission/server/internal/houses"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

// Opening uses metres along a local wall and metres above the ground.
type Opening struct {
	Open           bool             `json:"open,omitempty"`
	SillHeight     float64          `json:"sill_height,omitempty"`
	InsideLanding  *protocol.Vector `json:"inside_landing,omitempty"`
	OutsideLanding *protocol.Vector `json:"outside_landing,omitempty"`
	Traversable    bool             `json:"traversable,omitempty"`
	Side           string           `json:"side"`
	Position       struct {
		Along float64 `json:"along"`
		Y     float64 `json:"y"`
	} `json:"position"`
	Size struct {
		Width  float64 `json:"width"`
		Height float64 `json:"height"`
	} `json:"size"`
}

// Building describes one shared, ground-floor room, never a private instance.
type Building struct {
	InteriorID         string          `json:"interior_id,omitempty"`
	Furniture          []Furniture     `json:"furniture,omitempty"`
	ID                 string          `json:"id"`
	Title              string          `json:"title"`
	Kind               string          `json:"kind"`
	Position           protocol.Vector `json:"position"`
	Footprint          protocol.Vector `json:"footprint"`
	Yaw                float64         `json:"yaw"`
	Floors             int             `json:"floors"`
	Height             float64         `json:"height"`
	WallThickness      float64         `json:"wall_thickness"`
	WallMaterial       string          `json:"wall_material,omitempty"`
	WallColor          string          `json:"wall_color"`
	FloorColor         string          `json:"floor_color"`
	InteriorLightColor string          `json:"interior_light_color"`
	Door               Opening         `json:"door"`
	Windows            []Opening       `json:"windows"`
	Roof               struct {
		Climbable bool    `json:"climbable,omitempty"`
		Color     string  `json:"color"`
		Thickness float64 `json:"thickness"`
	} `json:"roof"`
}

func contentID(id string) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

func colorValid(color string) bool {
	if len(color) != 6 {
		return false
	}
	for _, r := range color {
		if !stringsContainsHex(r) {
			return false
		}
	}
	return true
}

func readDefinition(path string, target any) error {
	f, err := os.Open(path) // #nosec G304 -- Validated content ID beneath operator-configured content directory.
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	d := json.NewDecoder(io.LimitReader(f, 1<<20))
	d.DisallowUnknownFields()
	if err = d.Decode(target); err != nil {
		return err
	}
	if err = d.Decode(new(any)); !errors.Is(err, io.EOF) {
		return fmt.Errorf("definition has trailing data")
	}
	return nil
}

func (c *Content) loadBuildings(root string) error {
	for i := range c.Zones {
		z := &c.Zones[i]
		if len(z.Buildings) != 0 || len(z.BuildingIDs) > 32 {
			return fmt.Errorf("buildings must be referenced by ID")
		}
		for _, id := range z.BuildingIDs {
			if !contentID(id) {
				return fmt.Errorf("invalid building ID %q", id)
			}
			var b Building
			if err := readDefinition(filepath.Join(root, "buildings", id+".json"), &b); err != nil {
				return fmt.Errorf("building %q: %w", id, err)
			}
			if b.ID != id {
				return fmt.Errorf("building ID mismatch %q", id)
			}
			if err := b.Validate(radiusFor(*z)); err != nil {
				return err
			}
			if len(b.Furniture) != 0 {
				return fmt.Errorf("furniture must come from an interior file")
			}
			if err := b.loadInterior(root); err != nil {
				return err
			}
			z.Buildings = append(z.Buildings, b)
			z.Colliders = append(z.Colliders, b.WallColliders()...)
			z.Colliders = append(z.Colliders, b.FurnitureColliders()...)
			for _, f := range b.Furniture {
				if f.Interaction == nil {
					continue
				}
				point := houses.Point{Position: b.furniturePoint(f, f.Interaction.Position), Radius: f.Interaction.Radius}
				if f.Interaction.Kind == "wardrobe" {
					z.ClothingStores = append(z.ClothingStores, point)
				}
				if f.Interaction.Kind == "missions" {
					z.InteractionPoints = append(z.InteractionPoints, point)
				}
			}
		}
	}
	return nil
}

func wallLength(b Building, side string) float64 {
	if side == "front" || side == "back" {
		return b.Footprint.X
	}
	return b.Footprint.Z
}

func normalFootprint(b Building, side string) float64 {
	if side == "front" || side == "back" {
		return b.Footprint.Z
	}
	return b.Footprint.X
}

func openingValid(b Building, o Opening, door bool, radius float64) bool {
	if o.Traversable && (door || o.Size.Width < max(.8, 2*radius) || o.Size.Height < 1.15 || o.SillHeight < .6 || o.SillHeight > 1.2 || math.Abs(o.SillHeight-(o.Position.Y-o.Size.Height/2)) > 1e-8 || o.InsideLanding == nil || o.OutsideLanding == nil) {
		return false
	}
	if o.Traversable {
		if !finite(o.InsideLanding.X, o.InsideLanding.Z, o.OutsideLanding.X, o.OutsideLanding.Z) {
			return false
		}
		a, landingOutside := *o.InsideLanding, *o.OutsideLanding
		inside, outside, alongInside, alongOutside := a.Z, landingOutside.Z, a.X, landingOutside.X
		sign, wall := 1.0, (normalFootprint(b, o.Side)-b.WallThickness)/2
		if o.Side == "left" || o.Side == "right" {
			inside, outside, alongInside, alongOutside = a.X, landingOutside.X, a.Z, landingOutside.Z
		}
		if o.Side == "back" || o.Side == "left" {
			sign = -1
		}
		if sign*inside > wall-radius-.05 || sign*outside < wall+radius+.05 || math.Abs(alongInside-o.Position.Along) > o.Size.Width/2-radius || math.Abs(alongOutside-o.Position.Along) > o.Size.Width/2-radius {
			return false
		}
	}
	if !(o.Side == "front" || o.Side == "back" || o.Side == "left" || o.Side == "right") || !finite(o.Position.Along, o.Position.Y, o.Size.Width, o.Size.Height) || o.Size.Width <= 0 || o.Size.Height <= 0 {
		return false
	}
	lo, hi := o.Position.Along-o.Size.Width/2, o.Position.Along+o.Size.Width/2
	bottom, top := o.Position.Y-o.Size.Height/2, o.Position.Y+o.Size.Height/2
	if lo < -wallLength(b, o.Side)/2+b.WallThickness || hi > wallLength(b, o.Side)/2-b.WallThickness || bottom < 0 || top > b.Height-.15 {
		return false
	}
	if door {
		return bottom == 0 && o.Size.Width >= 2*radius+.1 && o.Size.Height >= 2.2
	}
	return bottom >= .55
}

// Validate rejects unsupported floors, overlapping openings and unsafe dimensions.
func (b Building) Validate(radius float64) error {
	if !contentID(b.ID) || b.Title == "" || len(b.Title) > 80 || !(b.Kind == "clothing_store" || b.Kind == "missions_hub" || b.Kind == "cafe" || b.Kind == "apartment") || b.Floors != 1 || !finite(b.Position.X, b.Position.Z, b.Footprint.X, b.Footprint.Z, b.Yaw, b.Height, b.WallThickness, b.Roof.Thickness) || b.Footprint.X < 5 || b.Footprint.Z < 5 || b.Footprint.X > 24 || b.Footprint.Z > 24 || b.Height < 2.8 || b.Height > 5 || b.WallThickness < .12 || b.WallThickness > .4 || b.Roof.Thickness < .1 || b.Roof.Thickness > .5 || len(b.Windows) > 16 || !colorValid(b.WallColor) || !colorValid(b.FloorColor) || !colorValid(b.Roof.Color) || !colorValid(b.InteriorLightColor) || !openingValid(b, b.Door, true, radius) {
		return fmt.Errorf("invalid building %q", b.ID)
	}
	openings := append([]Opening{b.Door}, b.Windows...)
	for i, o := range openings {
		if !openingValid(b, o, i == 0, radius) {
			return fmt.Errorf("invalid opening in %q", b.ID)
		}
		for _, other := range openings[:i] {
			if o.Side == other.Side && abs(o.Position.Along-other.Position.Along) < (o.Size.Width+other.Size.Width)/2+.08 && abs(o.Position.Y-other.Position.Y) < (o.Size.Height+other.Size.Height)/2+.08 {
				return fmt.Errorf("overlapping openings in %q", b.ID)
			}
		}
	}
	return nil
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// WallColliders retain window sills but split the ground-level doorway exactly.
func (b Building) WallColliders() []Collider {
	var result []Collider
	for _, side := range []string{"front", "back", "left", "right"} {
		length := wallLength(b, side)
		spans := [][2]float64{{-length / 2, length / 2}}
		if b.Door.Side == side {
			spans = [][2]float64{{-length / 2, b.Door.Position.Along - b.Door.Size.Width/2}, {b.Door.Position.Along + b.Door.Size.Width/2, length / 2}}
		}
		for i, span := range spans {
			p, size := protocol.Vector{}, protocol.Vector{}
			along := (span[0] + span[1]) / 2
			switch side {
			case "front", "back":
				p.X, p.Z = along, (b.Footprint.Z-b.WallThickness)/2
				if side == "back" {
					p.Z = -p.Z
				}
				size.X, size.Z = span[1]-span[0], b.WallThickness
			case "left", "right":
				p.X, p.Z = (b.Footprint.X-b.WallThickness)/2, along
				if side == "left" {
					p.X = -p.X
				}
				size.X, size.Z = b.WallThickness, span[1]-span[0]
			}
			result = append(result, Collider{ID: fmt.Sprintf("%s:wall:%s:%d", b.ID, side, i), Source: b.ID, Kind: "building", Shape: "box", Position: transformed(p, b.Position, b.Yaw), Size: size, Yaw: b.Yaw, Height: b.Height, Color: b.WallColor})
		}
	}
	return result
}

func (z ZoneConfig) validateBuildings() error {
	if len(z.Buildings) != len(z.BuildingIDs) || len(z.Buildings) > 32 {
		return fmt.Errorf("unresolved building content in %q", z.ID)
	}
	seen := make(map[string]bool)
	for i, b := range z.Buildings {
		if b.ID != z.BuildingIDs[i] {
			return fmt.Errorf("building reference mismatch %q", b.ID)
		}
		if seen[b.ID] {
			return fmt.Errorf("duplicate building %q", b.ID)
		}
		seen[b.ID] = true
		if err := b.Validate(radiusFor(z)); err != nil {
			return err
		}
		for _, corner := range []protocol.Vector{{X: -b.Footprint.X / 2, Z: -b.Footprint.Z / 2}, {X: b.Footprint.X / 2, Z: -b.Footprint.Z / 2}, {X: b.Footprint.X / 2, Z: b.Footprint.Z / 2}, {X: -b.Footprint.X / 2, Z: b.Footprint.Z / 2}} {
			if !z.contains(transformed(corner, b.Position, b.Yaw)) {
				return fmt.Errorf("building outside zone %q", b.ID)
			}
		}
		for _, expected := range b.WallColliders() {
			found := false
			for _, actual := range z.Colliders {
				if actual == expected {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("missing or altered building wall %q", expected.ID)
			}
		}
	}
	return nil
}
