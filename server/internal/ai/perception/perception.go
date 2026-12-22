// Package perception gives agents vision, line of sight, hearing and target
// memory (docs/ai-design.md §5).
//
// Everything here is a pure function over server-owned data plus the narrow
// line-of-sight callback the host supplies; there are no wall-hacks and no
// client inputs feed perception.
package perception

import (
	"math"
	"time"
)

// Target is the minimal description of a living thing an agent perceives.
type Target struct {
	ID     string
	X, Z   float64
	Moving bool
}

// Memory is a recent sighting that the target may no longer be visible.
type Memory struct {
	Target Target
	At     time.Time
}

// Memories tracks last-known positions per target id.
type Memories map[string]Memory

// Remember stores a fresh sighting, replacing any older one for the same id.
func (m Memories) Remember(now time.Time, t Target) {
	m[t.ID] = Memory{Target: t, At: now}
}

// Forget prunes entries older than ttl.
func (m Memories) Forget(now time.Time, ttl time.Duration) {
	for id, mem := range m {
		if now.Sub(mem.At) > ttl {
			delete(m, id)
		}
	}
}

// Noise is an audible event (gunshot, explosion), fully server-authored.
type Noise struct {
	X, Z   float64
	Radius float64
	At     time.Time
}

// Visible reports whether target t lies inside the observer's vision cone
// (halfAngleDeg on each side of the facing), within maxRange, and with an
// unobstructed line of sight. yaw uses the world convention
// atan2(-vx,-vz) so forward is (-sin yaw, -cos yaw). los must report true
// when nothing blocks the segment (ax,az)->(bx,bz).
func Visible(ox, oz, yaw, halfAngleDeg, maxRange float64, t Target, los func(ax, az, bx, bz float64) bool) bool {
	dx, dz := t.X-ox, t.Z-oz
	d := math.Hypot(dx, dz)
	if d > maxRange || d <= .01 {
		return false
	}
	facing := math.Atan2(-dx, -dz)
	delta := facing - yaw
	for delta > math.Pi {
		delta -= 2 * math.Pi
	}
	for delta < -math.Pi {
		delta += 2 * math.Pi
	}
	if math.Abs(delta) > halfAngleDeg*math.Pi/180 {
		return false
	}
	return los(ox, oz, t.X, t.Z)
}

// Heard reports whether the observer at (ox,oz) hears noise n right now.
// Wall attenuation is the host's concern; this is pure distance + recency.
func Heard(ox, oz float64, n Noise, now time.Time) bool {
	return n.At.Before(now) && math.Hypot(n.X-ox, n.Z-oz) <= n.Radius
}
