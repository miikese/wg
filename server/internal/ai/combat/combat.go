// Package combat is the aim and fire discipline for AI agents
// (docs/ai-design.md §7). Damage still flows through the authoritative combat
// path in the host; this package only decides when to pull the trigger and
// how inaccurate the shot is. Accuracy is capped below perfection at every
// difficulty and degrades with distance and target movement.
package combat

import (
	"math"
	"time"
)

// Weapon mirrors the subclass of player weapon stats an agent needs. The host
// copies values from its own validated definitions so this package stays free
// of any combat dependency and remains unit-testable in isolation.
type Weapon struct {
	ID          string
	Interval    time.Duration
	Reload      time.Duration
	Mag         int
	Damage      int
	Range       float64
	Penetration float64
}

// FireState gates one agent's trigger: cadence, magazine and reload timing.
// All times are server wall clock; the host advances it on the sim goroutine.
type FireState struct {
	next      time.Time
	reloading time.Time
	mag       int
}

// Init sets a full magazine for the weapon.
func (f *FireState) Init(w *Weapon) { f.mag = w.Mag }

// CanShoot reports whether the agent may fire now: no reload in flight, the
// fire interval elapsed, and a round remaining.
func (f *FireState) CanShoot(now time.Time, w *Weapon) bool {
	if f.mag <= 0 || f.reloading.After(now) {
		return false
	}
	return !now.Before(f.next)
}

// Track consumes one round and arms the next shot at the weapon interval.
func (f *FireState) Track(now time.Time, w *Weapon) {
	f.mag--
	f.next = now.Add(w.Interval)
}

// NeedsReload reports an empty magazine when not already reloading.
func (f *FireState) NeedsReload(w *Weapon) bool { return f.mag <= 0 && f.reloading.IsZero() }

// StartReload begins a reload; Refresh completes it when the timer lapses.
func (f *FireState) StartReload(now time.Time, w *Weapon) { f.reloading = now.Add(w.Reload) }

// Refresh completes an in-flight reload once its timer lapses and refills the
// magazine.
func (f *FireState) Refresh(now time.Time, w *Weapon) {
	if !f.reloading.IsZero() && !now.Before(f.reloading) {
		f.reloading = time.Time{}
		f.mag = w.Mag
	}
}

// Aim returns the yaw (world convention atan2(-dx,-dz)) and pitch (radians,
// positive up) from the shooter's eye at (ox,oy,oz) to the target point.
func Aim(ox, oy, oz, tx, ty, tz float64) (yaw, pitch float64) {
	dx, dy, dz := tx-ox, ty-oy, tz-oz
	d := math.Hypot(dx, dz)
	yaw = math.Atan2(-dx, -dz)
	if d < 1e-9 {
		return yaw, 0
	}
	return yaw, math.Asin(dy / d)
}

// Spread returns the maximum angular error (radians) for a shot: the inverse
// of profile accuracy, worsened by target movement and by the distance beyond
// 10 m. The host samples an offset within [-Spread, Spread]; a zero accuracy
// profile would still not exceed maxSpread.
const maxSpread = 0.03

// Spread derives an angular aim error in radians for the given profile
// accuracy (0..1) and range.
func Spread(accuracy, distance float64, targetMoving bool) float64 {
	base := 1 - accuracy
	if targetMoving {
		base += .15
	}
	if distance > 10 {
		base += (distance - 10) / 200
	}
	if base > 1 {
		base = 1
	}
	if base < 0 {
		base = 0
	}
	return base * maxSpread
}
