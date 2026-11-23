package combat

import (
	"fmt"
	"math"
	"sort"
)

// Point is a server-derived three-dimensional position or direction.
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
}

// Add returns a translated point.
func (p Point) Add(q Point) Point { return Point{p.X + q.X, p.Y + q.Y, p.Z + q.Z} }

// Scale multiplies all coordinates by n.
func (p Point) Scale(n float64) Point { return Point{p.X * n, p.Y * n, p.Z * n} }

// Length returns the Euclidean vector length.
func (p Point) Length() float64 { return math.Sqrt(p.X*p.X + p.Y*p.Y + p.Z*p.Z) }

// Unit returns a normalized direction, or zero for a zero vector.
func (p Point) Unit() Point {
	n := p.Length()
	if n == 0 {
		return Point{}
	}
	return p.Scale(1 / n)
}

// Material bounds penetration by path thickness; zero health means indestructible.
type Material struct {
	ID         string  `json:"id"`
	Resistance float64 `json:"resistance"`
	Penetrable bool    `json:"penetrable"`
	Health     int     `json:"health,omitempty"`
}

// Arena is authored separately from the protected social town.
type Arena struct {
	Min    Point   `json:"min"`
	Max    Point   `json:"max"`
	Spawns []Point `json:"spawns"`
}

// Rules defines live-fire health, respawn and world-material behavior.
type Rules struct {
	MaxHealth         int        `json:"max_health"`
	HeadMultiplier    float64    `json:"head_multiplier"`
	LimbMultiplier    float64    `json:"limb_multiplier"`
	RespawnSeconds    float64    `json:"respawn_seconds"`
	ProtectionSeconds float64    `json:"protection_seconds"`
	Arena             Arena      `json:"arena"`
	Materials         []Material `json:"materials"`
}

// Validate bounds authored arena, damage and material configuration.
func (r *Rules) Validate() error {
	if r == nil {
		return nil
	}
	if r.MaxHealth < 1 || r.MaxHealth > 1000 || !finite(r.HeadMultiplier, r.LimbMultiplier, r.RespawnSeconds, r.ProtectionSeconds) || r.HeadMultiplier < 1 || r.HeadMultiplier > 4 || r.LimbMultiplier <= 0 || r.LimbMultiplier > 1 || r.RespawnSeconds < 1 || r.RespawnSeconds > 20 || r.ProtectionSeconds < 0 || r.ProtectionSeconds > 10 || len(r.Arena.Spawns) < 1 || len(r.Arena.Spawns) > 16 || len(r.Materials) < 1 || len(r.Materials) > 16 || !finite(r.Arena.Min.X, r.Arena.Min.Z, r.Arena.Max.X, r.Arena.Max.Z) || r.Arena.Min.X >= r.Arena.Max.X || r.Arena.Min.Z >= r.Arena.Max.Z {
		return fmt.Errorf("invalid combat rules")
	}
	for _, s := range r.Arena.Spawns {
		if !finite(s.X, s.Y, s.Z) || s.Y != 0 || !r.Contains(s) {
			return fmt.Errorf("invalid arena spawn")
		}
	}
	seen := map[string]bool{}
	for _, m := range r.Materials {
		if m.ID == "" || seen[m.ID] || !finite(m.Resistance) || m.Resistance <= 0 || m.Resistance > 1000 || m.Health < 0 || m.Health > 10000 {
			return fmt.Errorf("invalid ballistic material")
		}
		seen[m.ID] = true
	}
	return nil
}

// Contains checks the authored horizontal arena; clients never select its bounds.
func (r *Rules) Contains(p Point) bool {
	return r != nil && p.X >= r.Arena.Min.X && p.X <= r.Arena.Max.X && p.Z >= r.Arena.Min.Z && p.Z <= r.Arena.Max.Z
}

// Surface is one authoritative oriented box or sphere, including a hit zone.
type Surface struct {
	ID, Material, Victim, Zone string
	Center, Half               Point
	Yaw, Radius                float64
	Distance, Exit             float64
	Normal                     Point
}

// Impact is produced from a validated shot and drives all damage/visual feedback.
type Impact struct {
	ID         string `json:"id"`
	Material   string `json:"material"`
	Victim     string `json:"victim,omitempty"`
	Zone       string `json:"zone,omitempty"`
	Position   Point  `json:"position"`
	Normal     Point  `json:"normal"`
	Damage     int    `json:"damage"`
	Penetrated bool   `json:"penetrated"`
}

// Destruction is a bounded public material state, retained for reconnects.
type Destruction struct {
	ID      string  `json:"id"`
	Health  int     `json:"health"`
	Maximum int     `json:"maximum"`
	Broken  bool    `json:"broken"`
	Hits    int     `json:"hits"`
	Cracks  []Point `json:"cracks,omitempty"`
}

// ShotEvent carries accepted shots only, never client-supplied hit declarations.
type ShotEvent struct {
	Shooter   string        `json:"shooter"`
	Weapon    string        `json:"weapon"`
	Sequence  uint64        `json:"sequence"`
	Origin    Point         `json:"origin"`
	Direction Point         `json:"direction"`
	Rays      []Point       `json:"rays,omitempty"`
	Impacts   []Impact      `json:"impacts"`
	Surfaces  []Destruction `json:"surfaces,omitempty"`
}

// TracePattern conserves one cartridge's total damage across bounded pellet rays.
// The server supplies the shot sequence; no client random seed or hit is used.
func TracePattern(origin Point, yaw, pitch float64, sequence uint64, w Weapon, surfaces []Surface, materials []Material) ([]Point, []Impact) {
	count := max(1, w.Pellets)
	rays := make([]Point, 0, count)
	impacts := make([]Impact, 0)
	for pellet := 0; pellet < count; pellet++ {
		y, p := yaw, pitch
		if pellet > 0 {
			angle := float64(pellet)*2.399963229728653 + float64(sequence%1024)*.37
			radius := math.Sqrt(float64(pellet)/float64(count-1)) * w.PelletSpread
			y += math.Cos(angle) * radius
			p += math.Sin(angle) * radius
		}
		direction := Point{X: -math.Sin(y) * math.Cos(p), Y: math.Sin(p), Z: -math.Cos(y) * math.Cos(p)}
		rays = append(rays, direction)
		part := w
		part.Damage = w.Damage / count
		if pellet < w.Damage%count {
			part.Damage++
		}
		impacts = append(impacts, Trace(origin, direction, part, surfaces, materials)...)
	}
	return rays, impacts
}

// Health is immutable public combat state; ammo and saved builds stay private.
type Health struct {
	HP             int   `json:"hp"`
	Maximum        int   `json:"maximum"`
	Active         bool  `json:"active"`
	Dead           bool  `json:"dead"`
	RespawnAt      int64 `json:"respawn_at,omitempty"`
	ProtectedUntil int64 `json:"protected_until,omitempty"`
}

// Intersections computes real three-dimensional entry/exit distances and normals.
func Intersections(origin, direction Point, rangeLimit float64, surfaces []Surface) []Surface {
	var hits []Surface
	for _, s := range surfaces {
		p := origin.Add(s.Center.Scale(-1))
		d := direction
		c, sn := math.Cos(s.Yaw), math.Sin(s.Yaw)
		p.X, p.Z = p.X*c-p.Z*sn, p.X*sn+p.Z*c
		d.X, d.Z = d.X*c-d.Z*sn, d.X*sn+d.Z*c
		entry, exit := 0.0, rangeLimit
		normal := Point{}
		if s.Radius > 0 {
			b := p.X*d.X + p.Y*d.Y + p.Z*d.Z
			disc := b*b - p.Length()*p.Length() + s.Radius*s.Radius
			if disc < 0 {
				continue
			}
			entry, exit = -b-math.Sqrt(disc), -b+math.Sqrt(disc)
			if exit < 0 || entry > rangeLimit {
				continue
			}
			entry = max(0, entry)
			normal = p.Add(d.Scale(entry)).Unit()
		} else {
			valid := true
			for axis, a := range [][3]float64{{p.X, d.X, s.Half.X}, {p.Y, d.Y, s.Half.Y}, {p.Z, d.Z, s.Half.Z}} {
				if math.Abs(a[1]) < 1e-10 {
					if math.Abs(a[0]) > a[2] {
						valid = false
						break
					}
					continue
				}
				near, far := (-a[2]-a[0])/a[1], (a[2]-a[0])/a[1]
				sign := -1.0
				if near > far {
					near, far = far, near
					sign = 1
				}
				if near >= entry {
					entry = near
					normal = Point{}
					switch axis {
					case 0:
						normal.X = sign
					case 1:
						normal.Y = sign
					case 2:
						normal.Z = sign
					}
				}
				exit = min(exit, far)
				if entry > exit {
					valid = false
					break
				}
			}
			if !valid || exit <= 0 || entry >= rangeLimit {
				continue
			}
		}
		s.Distance, s.Exit = max(0, entry), min(rangeLimit, exit)
		if normal.Length() < .5 {
			normal = d.Unit().Scale(-1)
		}
		normal.X, normal.Z = normal.X*c+normal.Z*sn, -normal.X*sn+normal.Z*c
		s.Normal = normal
		hits = append(hits, s)
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Distance < hits[j].Distance })
	return hits
}

// Trace attenuates damage/power according to actual material path thickness.
func Trace(origin, direction Point, w Weapon, surfaces []Surface, materials []Material) []Impact {
	hits := Intersections(origin, direction, w.Range, surfaces)
	power := w.Penetration
	damage := float64(w.Damage)
	impacts := make([]Impact, 0)
	for _, s := range hits {
		if len(impacts) >= 16 || damage < 1 {
			break
		}
		impact := Impact{ID: s.ID, Material: s.Material, Victim: s.Victim, Zone: s.Zone, Position: origin.Add(direction.Scale(s.Distance)), Normal: s.Normal, Damage: int(math.Round(damage))}
		if s.Victim != "" || s.Material == "target" {
			impacts = append(impacts, impact)
			break
		}
		var material Material
		for _, m := range materials {
			if m.ID == s.Material {
				material = m
				break
			}
		}
		cost := (s.Exit - s.Distance) * material.Resistance
		if material.ID != "" && material.Penetrable && power > cost && power > 0 {
			impact.Penetrated = true
			damage *= max(.15, 1-cost/power)
			power -= cost
		}
		impacts = append(impacts, impact)
		if !impact.Penetrated {
			break
		}
	}
	return impacts
}
