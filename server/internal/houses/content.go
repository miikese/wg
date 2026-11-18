// Package houses defines persistent private homes and data-driven interiors.
package houses

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"

	"github.com/project-mission/project-mission/server/internal/protocol"
)

// Point defines an interaction circle in authoritative horizontal coordinates.
type Point struct {
	Position protocol.Vector `json:"position"`
	Radius   float64         `json:"radius"`
}

// Contains validates proximity without accepting client positions.
func (p Point) Contains(v protocol.Vector) bool {
	return math.Hypot(v.X-p.Position.X, v.Z-p.Position.Z) <= p.Radius
}
func (p Point) valid() bool {
	return finite(p.Position.X) && finite(p.Position.Z) && finite(p.Radius) && p.Radius > 0 && p.Radius <= 100
}
func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) && math.Abs(v) <= 1e6 }

// Layout describes a shared exterior door and an independently instanced interior.
type Layout struct {
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	Starter  bool            `json:"starter"`
	ZoneID   string          `json:"zone_id"`
	Door     Point           `json:"door"`
	Min      protocol.Vector `json:"min"`
	Max      protocol.Vector `json:"max"`
	Spawn    protocol.Vector `json:"spawn"`
	Exit     Point           `json:"exit"`
	Mirror   Point           `json:"mirror"`
	Speed    float64         `json:"speed"`
	AssetKey string          `json:"asset_key"`
}

// Contains reports whether a point is within the interior bounds.
func (l Layout) Contains(v protocol.Vector) bool {
	return v.X >= l.Min.X && v.X <= l.Max.X && v.Z >= l.Min.Z && v.Z <= l.Max.Z
}

// Validate rejects unsafe or ambiguous layouts.
func (l Layout) Validate() error {
	if !regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`).MatchString(l.ID) || l.Name == "" || len(l.Name) > 128 || l.ZoneID == "" || len(l.ZoneID) > 64 || l.AssetKey == "" || len(l.AssetKey) > 256 || !l.Door.valid() || !l.Exit.valid() || !l.Mirror.valid() {
		return fmt.Errorf("invalid house layout %q", l.ID)
	}
	for _, v := range []float64{l.Min.X, l.Min.Z, l.Max.X, l.Max.Z, l.Spawn.X, l.Spawn.Z, l.Speed} {
		if !finite(v) {
			return fmt.Errorf("invalid house numbers %q", l.ID)
		}
	}
	if l.Min.X >= l.Max.X || l.Min.Z >= l.Max.Z || l.Speed <= 0 || !l.Contains(l.Spawn) || !l.Contains(l.Exit.Position) || !l.Contains(l.Mirror.Position) || !l.Exit.Contains(l.Spawn) {
		return fmt.Errorf("invalid house bounds %q", l.ID)
	}
	return nil
}

// Content is immutable after startup.
type Content struct {
	Layouts map[string]Layout
	Starter string
}

// Load reads every strict JSON layout in a configured directory.
func Load(dir string) (Content, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return Content{}, err
	}
	if len(paths) == 0 || len(paths) > 64 {
		return Content{}, fmt.Errorf("houses require 1–64 layouts")
	}
	c := Content{Layouts: make(map[string]Layout)}
	for _, path := range paths {
		l, err := loadLayout(path)
		if err != nil {
			return Content{}, err
		}
		if _, ok := c.Layouts[l.ID]; ok {
			return Content{}, fmt.Errorf("duplicate house %q", l.ID)
		}
		c.Layouts[l.ID] = l
		if l.Starter {
			if c.Starter != "" {
				return Content{}, fmt.Errorf("multiple starter houses")
			}
			c.Starter = l.ID
		}
	}
	if c.Starter == "" {
		return Content{}, fmt.Errorf("missing starter house")
	}
	return c, nil
}
func loadLayout(path string) (Layout, error) {
	f, err := os.Open(path) // #nosec G304 -- Enumerated from the operator-configured content directory, never client input.
	if err != nil {
		return Layout{}, err
	}
	defer func() { _ = f.Close() }()
	d := json.NewDecoder(io.LimitReader(f, 1<<20))
	d.DisallowUnknownFields()
	var l Layout
	if err := d.Decode(&l); err != nil {
		return l, err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return l, fmt.Errorf("trailing house content")
	}
	return l, l.Validate()
}
