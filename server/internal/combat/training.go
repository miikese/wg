// Package combat implements a server-owned practice range without changing mission rewards.
package combat

import (
	"errors"
	"fmt"
	"math"
	"time"
)

// Weapon defines distinct handling characteristics in world content.
type Weapon struct {
	Reserve             int      `json:"reserve,omitempty"`
	ID                  string   `json:"id"`
	Name                string   `json:"name"`
	Class               string   `json:"class"`
	Asset               string   `json:"asset,omitempty"`
	Penetration         float64  `json:"penetration,omitempty"`
	Spread              float64  `json:"spread,omitempty"`
	MoveSpread          float64  `json:"move_spread,omitempty"`
	AirSpread           float64  `json:"air_spread,omitempty"`
	AimSpreadMultiplier float64  `json:"aim_spread_multiplier,omitempty"`
	Pellets             int      `json:"pellets,omitempty"`
	PelletSpread        float64  `json:"pellet_spread,omitempty"`
	FireModes           []string `json:"fire_modes,omitempty"`
	Magazine            int      `json:"magazine"`
	IntervalMS          int      `json:"interval_ms"`
	ReloadMS            int      `json:"reload_ms"`
	SwitchMS            int      `json:"switch_ms,omitempty"`
	RecoilRecoveryMS    int      `json:"recoil_recovery_ms,omitempty"`
	Damage              int      `json:"damage"`
	Range               float64  `json:"range"`
	Recoil              float64  `json:"recoil"`
	BlastRadius         float64  `json:"blast_radius,omitempty"` // throwable AoE blast in metres
	GasDurationMS       int      `json:"gas_duration_ms,omitempty"` // smoke/tear-gas cloud lifetime
	GasDPS              int      `json:"gas_dps,omitempty"`      // tear-gas damage per second
	GasMaskResistant    bool     `json:"gas_mask_resistant,omitempty"` // tear-gas pierces masks
	Effect              string   `json:"effect,omitempty"`       // throwable effect: frag/smoke/gas
}

// Kind classifies how the session resolves a hit or throw.
func (w Weapon) Kind() string {
	switch w.Class {
	case "melee", "throwable":
		return w.Class
	default:
		return "gun"
	}
}

const (
	defaultSwitchMS         = 300
	defaultAimSpreadScale   = .4
	defaultRecoilRecoveryMS = 120
)

// SwitchDelay is the server-enforced draw/ready window for this weapon.
func (w Weapon) SwitchDelay() time.Duration {
	ms := w.SwitchMS
	if ms == 0 {
		ms = defaultSwitchMS
	}
	return time.Duration(ms) * time.Millisecond
}

// AimSpreadScale multiplies movement/base spread while aiming.
func (w Weapon) AimSpreadScale() float64 {
	if w.AimSpreadMultiplier == 0 {
		return defaultAimSpreadScale
	}
	return w.AimSpreadMultiplier
}

// RecoilRecovery is the client presentation recovery constant in milliseconds.
func (w Weapon) RecoilRecovery() time.Duration {
	ms := w.RecoilRecoveryMS
	if ms == 0 {
		ms = defaultRecoilRecoveryMS
	}
	return time.Duration(ms) * time.Millisecond
}

// SpreadFor derives shot cone radius from authoritative movement state.
func (w Weapon) SpreadFor(speedFraction float64, aiming, airborne bool) float64 {
	speedFraction = math.Max(0, math.Min(1, speedFraction))
	spread := w.Spread + speedFraction*w.MoveSpread
	if aiming {
		spread *= w.AimSpreadScale()
	}
	if airborne {
		spread += w.AirSpread
	}
	return spread
}

// Target is an authored practice silhouette; clients never supply hits.
type Target struct {
	ID     string  `json:"id"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Z      float64 `json:"z"`
	Radius float64 `json:"radius"`
}

// Config is an immutable, validated practice-range definition.
type Config struct {
	Weapons     []Weapon     `json:"weapons"`
	Targets     []Target     `json:"targets"`
	Attachments []Attachment `json:"attachments,omitempty"`
	Rules       *Rules       `json:"rules,omitempty"`
}

// Validate bounds content cost and rejects unsafe handling or target values.
func (c *Config) Validate() error {
	if c == nil {
		return nil
	}
	if err := c.Rules.Validate(); err != nil {
		return err
	}
	if len(c.Weapons) < 1 || len(c.Weapons) > 32 || len(c.Targets) < 1 || len(c.Targets) > 32 {
		return errors.New("invalid practice range size")
	}
	if len(c.Attachments) > 32 {
		return errors.New("too many attachments")
	}
	parts := map[string]bool{}
	for _, a := range c.Attachments {
		if !finite(a.MagazineMultiplier, a.DamageMultiplier, a.PowerMultiplier) || a.MagazineMultiplier < 0 || a.MagazineMultiplier > 1.5 || a.DamageMultiplier < 0 || a.DamageMultiplier > 1.3 || a.PowerMultiplier < 0 || a.PowerMultiplier > 1.5 || a.ID == "" || parts[a.ID] || (a.Slot != "optic" && a.Slot != "muzzle" && a.Slot != "grip" && a.Slot != "barrel" && a.Slot != "stock" && a.Slot != "magazine" && a.Slot != "ammunition") || len(a.Classes) == 0 || len(a.Classes) > 8 || !finite(a.Magnification, a.RecoilMultiplier, a.RangeMultiplier) || a.Magnification < 1 || a.Magnification > 12 || a.RecoilMultiplier < .5 || a.RecoilMultiplier > 1.5 || a.RangeMultiplier < .5 || a.RangeMultiplier > 1.5 {
			return errors.New("invalid attachment")
		}
		for i := range 3 {
			if !finite(a.Position[i], a.Size[i]) || math.Abs(a.Position[i]) > 2 || a.Size[i] <= 0 || a.Size[i] > 1 {
				return errors.New("invalid attachment shape")
			}
		}
		parts[a.ID] = true
	}
	seen := map[string]bool{}
	for _, w := range c.Weapons {
		if w.ID == "" || seen[w.ID] || w.Reserve < 0 || w.Reserve > 600 || !finite(w.BlastRadius, w.Recoil) || w.BlastRadius < 0 || w.BlastRadius > 20 || w.GasDurationMS < 0 || w.GasDurationMS > 60000 || w.GasDPS < 0 || w.GasDPS > 60 {
			return fmt.Errorf("invalid weapon %q", w.ID)
		}
		switch w.Kind() {
		case "melee":
			// A knife-like swing: no magazine, no reload. Damage and reach are
			// bounded and the interval is the swing cooldown.
			if w.Magazine != 0 || w.ReloadMS != 0 || !finite(w.Range) || w.Range <= 0 || w.Range > 4 || w.Damage < 1 || w.Damage > 100 || w.IntervalMS < 200 || w.IntervalMS > 2000 {
				return fmt.Errorf("invalid melee weapon %q", w.ID)
			}
		case "throwable":
			// A throwable (frag/smoke/tear gas): a small per-use count, a short
			// throw reach, and always a blast radius or a gas cloud effect.
			if w.Magazine < 1 || w.Magazine > 6 || w.ReloadMS < 300 || w.ReloadMS > 10000 || !finite(w.Range) || w.Range <= 0 || w.Range > 30 || w.BlastRadius <= 0 {
				return fmt.Errorf("invalid throwable weapon %q", w.ID)
			}
		default:
			// Firearm: existing bounds.
			if w.Magazine < 1 || w.Magazine > 100 || w.IntervalMS < 80 || w.IntervalMS > 3000 || w.ReloadMS < 300 || w.ReloadMS > 10000 || w.Damage < 1 || w.Damage > 100 || !finite(w.Range, w.Recoil) || w.Range <= 0 || w.Range > 200 || w.Recoil < 0 || w.Recoil > 10 {
				return fmt.Errorf("invalid weapon %q", w.ID)
			}
		}
		if !finite(w.Penetration, w.Spread, w.MoveSpread, w.AirSpread, w.AimSpreadMultiplier, w.PelletSpread) || w.Penetration < 0 || w.Penetration > 10 || w.Spread < 0 || w.MoveSpread < 0 || w.AirSpread < 0 || w.Spread+w.MoveSpread+w.AirSpread > .15 || w.Pellets < 0 || w.Pellets > 12 || w.PelletSpread < 0 || w.PelletSpread > .12 || w.Pellets > 1 && (w.PelletSpread == 0 || w.Pellets > w.Damage) {
			return errors.New("invalid weapon ballistics")
		}
		if w.SwitchMS != 0 && (w.SwitchMS < 100 || w.SwitchMS > 1500) || w.AimSpreadMultiplier != 0 && (w.AimSpreadMultiplier < .05 || w.AimSpreadMultiplier > 1) || w.RecoilRecoveryMS != 0 && (w.RecoilRecoveryMS < 40 || w.RecoilRecoveryMS > 1000) {
			return errors.New("invalid weapon handling")
		}
		for _, mode := range w.FireModes {
			if mode != "semi" && mode != "auto" {
				return errors.New("unsupported fire mode")
			}
		}
		seen[w.ID] = true
	}
	seen = map[string]bool{}
	for _, t := range c.Targets {
		if t.ID == "" || seen[t.ID] || !finite(t.X, t.Y, t.Z, t.Radius) || t.Y < 0 || t.Y > 4 || t.Radius <= 0 || t.Radius > 2 {
			return fmt.Errorf("invalid target %q", t.ID)
		}
		seen[t.ID] = true
	}
	return nil
}

func finite(values ...float64) bool {
	for _, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

// Intent contains actions and view angles, never damage, ammunition or position.
type Intent struct {
	FireMode string   `json:"fire_mode,omitempty"`
	Action   string   `json:"action"`
	Weapon   string   `json:"weapon,omitempty"`
	Yaw      float64  `json:"yaw,omitempty"`
	Pitch    float64  `json:"pitch,omitempty"`
	Loadout  *Loadout `json:"loadout,omitempty"`
}

// Valid accepts only finite view angles and supported action fields.
func (i Intent) Valid() bool {
	if i.Action == "configure" {
		return i.Loadout != nil && i.FireMode == "" && i.Weapon == "" && i.Yaw == 0 && i.Pitch == 0
	}
	if i.Action == "mode" {
		return i.FireMode != "" && i.Weapon == "" && i.Loadout == nil && i.Yaw == 0 && i.Pitch == 0
	}
	if i.Action == "deploy" || i.Action == "leave" || i.Action == "release" {
		return i.FireMode == "" && i.Weapon == "" && i.Loadout == nil && i.Yaw == 0 && i.Pitch == 0
	}
	return i.FireMode == "" && i.Loadout == nil && finite(i.Yaw, i.Pitch) && math.Abs(i.Yaw) <= math.Pi*2 && math.Abs(i.Pitch) <= math.Pi/2 && ((i.Action == "fire" && i.Weapon == "") || (i.Action == "reload" && i.Weapon == "" && i.Yaw == 0 && i.Pitch == 0) || (i.Action == "switch" && i.Weapon != "" && i.Yaw == 0 && i.Pitch == 0))
}

// State is private, ephemeral range state. Shots and score are server-assigned.
type State struct {
	Reserve       int     `json:"reserve"`
	Capacity      int     `json:"capacity"`
	FireMode      string  `json:"fire_mode"`
	Kills         int     `json:"kills"`
	HitZone       string  `json:"hit_zone,omitempty"`
	Damage        int     `json:"damage,omitempty"`
	ReadyMS       int64   `json:"ready_ms,omitempty"`
	Weapon        string  `json:"weapon"`
	Loadout       Loadout `json:"loadout"`
	Magnification float64 `json:"magnification"`
	Recoil        float64 `json:"recoil"`
	Range         float64 `json:"range"`
	Ammo          int     `json:"ammo"`
	Shots         uint64  `json:"shots"`
	Score         int     `json:"score"`
	Hit           string  `json:"hit,omitempty"`
	ReloadMS      int64   `json:"reload_ms"`
	// Throw/effect outcome for throwable weapons. When a throw lands, Effect is
	// "frag"/"smoke"/"gas", BlastX/BlastY/BlastZ is the authoritative landing
	// point, and BlastRadius/GasDurationMS from the weapon carry the AoE size.
	Effect   string  `json:"effect,omitempty"`
	BlastX   float64 `json:"blast_x,omitempty"`
	BlastY   float64 `json:"blast_y,omitempty"`
	BlastZ   float64 `json:"blast_z,omitempty"`
	Blast    float64 `json:"blast_radius,omitempty"`
	GasMS    int     `json:"gas_ms,omitempty"`
	Throw    bool    `json:"throw,omitempty"`
	MeleeHit bool    `json:"melee_hit,omitempty"`
}

// Session owns ammunition, score and cooldowns for one connected operator.
type Session struct {
	reserve     map[string]int
	triggerHeld bool
	state       State
	ammo        map[string]int
	nextShot    time.Time
	reloadUntil time.Time
	switchUntil time.Time
}

// New starts a practice session from previously validated content.
func New(c *Config) *Session {
	s := &Session{ammo: map[string]int{}, reserve: map[string]int{}}
	for _, w := range c.Weapons {
		s.ammo[w.ID] = w.Magazine
		s.reserve[w.ID] = w.Reserve
	}
	s.state.Weapon = c.Weapons[0].ID
	s.state.Ammo = c.Weapons[0].Magazine
	s.state.Loadout = Loadout{Weapon: s.state.Weapon}
	s.handling(c)
	s.state.FireMode = "auto"
	if len(c.Weapons[0].FireModes) > 0 {
		s.state.FireMode = c.Weapons[0].FireModes[0]
	}
	return s
}

// Apply uses a trusted muzzle origin and an obstruction callback owned by world collision.
func (s *Session) Apply(c *Config, i Intent, x, y, z float64, now time.Time, clear func(float64, float64, float64, float64) bool) (State, error) {
	if !i.Valid() {
		return State{}, errors.New("invalid combat intent")
	}
	weapon, _, err := c.Resolve(s.state.Loadout)
	if err != nil {
		return State{}, err
	}
	if i.Action == "release" {
		s.triggerHeld = false
		return s.Status(now), nil
	}
	if i.Action == "mode" {
		for _, mode := range weapon.FireModes {
			if mode == i.FireMode {
				s.state.FireMode = mode
				s.triggerHeld = false
				return s.Status(now), nil
			}
		}
		return State{}, errors.New("unsupported fire mode")
	}
	s.FinishReload(c, now)

	s.state.Hit = ""
	s.state.HitZone, s.state.Damage = "", 0
	s.state.ReloadMS = max(0, s.reloadUntil.Sub(now).Milliseconds())
	s.state.ReadyMS = max(0, s.nextShot.Sub(now).Milliseconds(), s.switchUntil.Sub(now).Milliseconds())
	s.state.Ammo = s.ammo[weapon.ID]
	s.state.Reserve = s.reserve[weapon.ID]
	s.state.Capacity = weapon.Magazine
	if i.Action == "configure" {
		if now.Before(s.switchUntil) || now.Before(s.reloadUntil) {
			return State{}, errors.New("weapon busy")
		}
		if _, _, err := c.Resolve(*i.Loadout); err != nil {
			return State{}, err
		}
		s.triggerHeld = false
		s.state.FireMode = "auto"
		selected, _, _ := c.Resolve(*i.Loadout)
		if len(selected.FireModes) > 0 {
			s.state.FireMode = selected.FireModes[0]
		}
		if s.ammo[selected.ID] > selected.Magazine {
			s.reserve[selected.ID] += s.ammo[selected.ID] - selected.Magazine
			s.ammo[selected.ID] = selected.Magazine
		}
		s.state.Loadout = *i.Loadout
		s.state.Weapon = i.Loadout.Weapon
		s.state.Ammo = s.ammo[s.state.Weapon]
		s.switchUntil = now.Add(selected.SwitchDelay())
		s.handling(c)
		s.state.ReadyMS = max(0, s.nextShot.Sub(now).Milliseconds(), s.switchUntil.Sub(now).Milliseconds())
		return s.state, nil
	}
	if i.Action == "switch" {
		if now.Before(s.switchUntil) || now.Before(s.reloadUntil) {
			return s.state, nil
		}
		for _, w := range c.Weapons {
			if w.ID == i.Weapon {
				s.triggerHeld = false
				s.state.FireMode = "auto"
				if len(w.FireModes) > 0 {
					s.state.FireMode = w.FireModes[0]
				}
				s.state.Weapon = w.ID
				s.state.Loadout = Loadout{Weapon: w.ID}
				s.handling(c)
				s.state.Ammo = s.ammo[w.ID]
				s.switchUntil = now.Add(w.SwitchDelay())
				s.state.ReadyMS = max(0, s.nextShot.Sub(now).Milliseconds(), s.switchUntil.Sub(now).Milliseconds())
				return s.state, nil
			}
		}
		return State{}, errors.New("unknown weapon")
	}
	if i.Action == "reload" {
		if now.Before(s.switchUntil) {
			return s.state, nil
		}
		if s.state.Ammo < weapon.Magazine && s.reloadUntil.IsZero() && (s.reserve[weapon.ID] > 0 || weapon.Reserve == 0) {
			s.reloadUntil = now.Add(time.Duration(weapon.ReloadMS) * time.Millisecond)
			s.state.ReloadMS = int64(weapon.ReloadMS)
		}
		return s.state, nil
	}
	if i.Action != "fire" {
		return State{}, errors.New("unsupported session action")
	}
	if now.Before(s.reloadUntil) || now.Before(s.switchUntil) || now.Before(s.nextShot) || s.state.Ammo == 0 {
		return s.state, nil
	}
	if s.state.FireMode == "semi" && s.triggerHeld {
		return s.state, nil
	}
	s.triggerHeld = true
	s.nextShot = now.Add(time.Duration(weapon.IntervalMS) * time.Millisecond)
	s.ammo[weapon.ID]--
	s.state.Ammo--
	s.state.Shots++
	// Reset per-shot throw/melee outcome.
	s.state.Effect, s.state.Throw, s.state.MeleeHit = "", false, false
	dx, dy, dz := -math.Sin(i.Yaw)*math.Cos(i.Pitch), math.Sin(i.Pitch), -math.Cos(i.Yaw)*math.Cos(i.Pitch)
	switch weapon.Kind() {
	case "melee":
		// A knife swing connects at point-blank reach: any target whose disc the
		// swing's short cone intersects within arm's reach and with a clear line
		// takes full melee damage. No projectile, no falloff.
		nearest := weapon.Range
		for _, t := range c.Targets {
			ox, oy, oz := t.X-x, t.Y-y, t.Z-z
			distance := ox*dx + oy*dy + oz*dz
			perp := ox*ox + oy*oy + oz*oz - distance*distance
			if distance <= 0 || perp > t.Radius*t.Radius {
				continue
			}
			entry := distance - math.Sqrt(max(0, t.Radius*t.Radius-perp))
			if entry < nearest && clear(x, z, t.X, t.Z) {
				nearest = entry
				s.state.Hit = t.ID
			}
		}
		if s.state.Hit != "" {
			s.state.MeleeHit = true
			s.state.Damage = weapon.Damage
			s.state.Score += weapon.Damage
		}
	case "throwable":
		// A throw lands at the view ray's ground point up to the weapon's throw
		// reach. The caller (mission/world) resolves the effect: frag blast,
		// smoke cloud, or tear-gas zone, using the authoritative landing point
		// and weapon AoE fields. Clients never supply the landing point.
		reach := weapon.Range
		ly := y + math.Sin(i.Pitch)*reach
		lx := x + dx*reach
		lz := z + dz*reach
		if ly > 0 && ly > y+0.05 {
			// The ray left the ground plane before reach; clamp to where it
			// would intersect the ground along the pitch.
			tGround := -y / math.Sin(i.Pitch)
			lx = x + dx*tGround
			lz = z + dz*tGround
			ly = 0
		} else if ly < 0 {
			tGround := -y / math.Sin(i.Pitch)
			lx = x + dx*tGround
			lz = z + dz*tGround
			ly = 0
		}
		s.state.Throw = true
		s.state.Effect = weapon.Effect
		s.state.BlastX, s.state.BlastY, s.state.BlastZ = lx, ly, lz
		s.state.Blast = weapon.BlastRadius
		s.state.GasMS = weapon.GasDurationMS
		s.state.Damage = weapon.Damage
		// A throw is not a scored hit by itself; the caller resolves blast/kills.
	default:
		nearest := weapon.Range
		for _, t := range c.Targets {
			ox, oy, oz := t.X-x, t.Y-y, t.Z-z
			distance := ox*dx + oy*dy + oz*dz
			perp := ox*ox + oy*oy + oz*oz - distance*distance
			if distance <= 0 || perp > t.Radius*t.Radius {
				continue
			}
			entry := distance - math.Sqrt(max(0, t.Radius*t.Radius-perp))
			if entry < nearest && clear(x, z, t.X, t.Z) {
				nearest = entry
				s.state.Hit = t.ID
			}
		}
		if s.state.Hit != "" {
			s.state.Score += weapon.Damage
		}
	}
	return s.state, nil
}

func (s *Session) handling(c *Config) {
	w, zoom, err := c.Resolve(s.state.Loadout)
	if err == nil {
		s.state.Magnification = zoom
		s.state.Recoil = w.Recoil
		s.state.Range = w.Range
		s.state.Capacity = w.Magazine
		s.state.Reserve = s.reserve[w.ID]
	}
}

// Status returns private ammo and remaining reload time without firing.
func (s *Session) Status(now time.Time) State {
	state := s.state
	state.ReloadMS = max(0, s.reloadUntil.Sub(now).Milliseconds())
	state.ReadyMS = max(0, s.nextShot.Sub(now).Milliseconds(), s.switchUntil.Sub(now).Milliseconds())
	return state
}

// Confirm records server-resolved impacts after 3D world tracing.
func (s *Session) Confirm(hit, zone string, damage, score int, killed bool) State {
	s.state.Hit = hit
	s.state.HitZone = zone
	s.state.Damage = damage
	s.state.Score += score
	if killed {
		s.state.Kills++
	}
	return s.state
}

// FinishReload completes ammunition transfer exactly once, including without fire input.
func (s *Session) FinishReload(c *Config, now time.Time) (State, bool) {
	if s.reloadUntil.IsZero() || now.Before(s.reloadUntil) {
		return s.Status(now), false
	}
	weapon, _, err := c.Resolve(s.state.Loadout)
	if err != nil {
		return s.Status(now), false
	}
	amount := min(weapon.Magazine-s.ammo[weapon.ID], s.reserve[weapon.ID])
	if weapon.Reserve == 0 {
		amount = weapon.Magazine - s.ammo[weapon.ID]
	}
	s.ammo[weapon.ID] += max(0, amount)
	s.reserve[weapon.ID] -= min(s.reserve[weapon.ID], max(0, amount))
	s.reloadUntil = time.Time{}
	s.state.Ammo, s.state.Reserve, s.state.ReloadMS = s.ammo[weapon.ID], s.reserve[weapon.ID], 0
	return s.state, true
}
