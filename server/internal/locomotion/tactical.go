package locomotion

import (
	"fmt"
	"math"
)

// Vector is a horizontal value, independent of transport and collision packages.
type Vector struct {
	X float64 `json:"x"`
	Z float64 `json:"z"`
}

// Intent requests a stance and optionally one camera-relative, client-transformed dodge.
// No position, speed, stamina or duration is accepted from clients.
type Intent struct {
	Stance string  `json:"stance"`
	Aim    bool    `json:"aim,omitempty"`
	Fire   bool    `json:"fire,omitempty"`
	Dodge  *Vector `json:"dodge,omitempty"`
	Grab   bool    `json:"grab,omitempty"`
}

// Valid rejects unknown stances and invalid dodge directions.
func (i Intent) Valid() bool {
	switch i.Stance {
	case "run", "walk", "sprint", "tactical", "crouch", "prone":
	default:
		return false
	}
	return i.Dodge == nil || finiteVector(*i.Dodge) && math.Abs(i.Dodge.X) <= 1 && math.Abs(i.Dodge.Z) <= 1 && math.Hypot(i.Dodge.X, i.Dodge.Z) >= .1
}

// CopyIntent prevents command callers or published frames from sharing mutable pointers.
func CopyIntent(i *Intent) *Intent {
	if i == nil {
		return nil
	}
	value := *i
	if i.Dodge != nil {
		direction := *i.Dodge
		value.Dodge = &direction
	}
	return &value
}

// MergeIntent retains the first unconsumed dodge when later held-input packets
// arrive before the next simulation tick. Only one action can be queued per tick.
func MergeIntent(previous, latest *Intent) *Intent {
	value := CopyIntent(latest)
	if value != nil && previous != nil && previous.Dodge != nil {
		direction := *previous.Dodge
		value.Dodge = &direction
	}
	return value
}

// TacticalConfig is authored content. Speeds are relative to the zone's legacy speed.
type TacticalConfig struct {
	SprintToFire  float64 `json:"sprint_to_fire,omitempty"`
	Run           float64 `json:"run"`
	Walk          float64 `json:"walk"`
	Sprint        float64 `json:"sprint"`
	Tactical      float64 `json:"tactical"`
	Crouch        float64 `json:"crouch"`
	Prone         float64 `json:"prone,omitempty"`
	ProneRecovery float64 `json:"prone_recovery,omitempty"`
	Aim           float64 `json:"aim"`
	Acceleration  float64 `json:"acceleration"`
	Braking       float64 `json:"braking"`
	AirControl    float64 `json:"air_control"`
	DodgeSpeed    float64 `json:"dodge_speed"`
	DodgeDuration float64 `json:"dodge_duration"`
	DodgeCooldown float64 `json:"dodge_cooldown"`
	DodgeCost     float64 `json:"dodge_cost"`
	SlideSpeed    float64 `json:"slide_speed"`
	SlideDuration float64 `json:"slide_duration"`
	SlideFriction float64 `json:"slide_friction"`
	SlideCooldown float64 `json:"slide_cooldown"`
	SlideCost     float64 `json:"slide_cost"`
	Stamina       float64 `json:"stamina"`
	Recovery      float64 `json:"recovery"`
	SprintDrain   float64 `json:"sprint_drain"`
	TacticalDrain float64 `json:"tactical_drain"`
}

// Default tuning keeps zones authored before prone existed playable and safe.
const (
	DefaultProneScale    = .22
	DefaultProneRecovery = .45
)

// Validate rejects unsafe or non-finite authored tuning.
func (c *TacticalConfig) Validate() error {
	if c == nil {
		return nil // Existing zones/callers retain their legacy movement contract.
	}
	if c.Prone == 0 {
		c.Prone = DefaultProneScale
	}
	if c.ProneRecovery == 0 {
		c.ProneRecovery = DefaultProneRecovery
	}
	if math.IsNaN(c.SprintToFire) || c.SprintToFire < 0 || c.SprintToFire > .8 {
		return fmt.Errorf("invalid sprint to fire duration")
	}
	for _, v := range []float64{c.Run, c.Walk, c.Sprint, c.Tactical, c.Crouch, c.Prone, c.ProneRecovery, c.Aim, c.Acceleration, c.Braking, c.AirControl, c.DodgeSpeed, c.DodgeDuration, c.DodgeCooldown, c.DodgeCost, c.SlideSpeed, c.SlideDuration, c.SlideFriction, c.SlideCooldown, c.SlideCost, c.Stamina, c.Recovery, c.SprintDrain, c.TacticalDrain} {
		if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > 200 {
			return fmt.Errorf("invalid tactical movement value")
		}
	}
	if c.Walk > c.Run || c.Crouch > c.Run || c.Aim > c.Run || c.Run > c.Sprint || c.Sprint > c.Tactical || c.Tactical > 1.5 || c.AirControl > 1 || c.DodgeSpeed > 3 || c.SlideSpeed > 3 || c.DodgeDuration > .6 || c.SlideDuration > 1.2 || c.DodgeCooldown < c.DodgeDuration || c.SlideCooldown < c.SlideDuration || c.DodgeCost > c.Stamina || c.SlideCost > c.Stamina {
		return fmt.Errorf("unsafe tactical movement configuration")
	}
	if c.Prone > c.Crouch || c.ProneRecovery > 2 {
		return fmt.Errorf("unsafe prone movement configuration")
	}
	return nil
}

// ProneScale and ProneRecovery fall back to authored defaults for callers that
// build a config directly instead of decoding content through Validate.
func (c *TacticalConfig) ProneScale() float64 {
	if c == nil || c.Prone <= 0 {
		return DefaultProneScale
	}
	return c.Prone
}

// ProneRecoveryDuration returns the prone-exit recovery window, falling back
// to the authored default when the config does not override it.
func (c *TacticalConfig) ProneRecoveryDuration() float64 {
	if c == nil || c.ProneRecovery <= 0 {
		return DefaultProneRecovery
	}
	return c.ProneRecovery
}

// State is server-owned, copyable and sufficient for prediction/reconciliation.
type State struct {
	Ledge             LedgeState     `json:"ledge"`
	FireRecovery      float64        `json:"fire_recovery,omitempty"`
	Traversal         TraversalState `json:"traversal"`
	TraversalCooldown float64        `json:"traversal_cooldown"`
	Mode              string         `json:"mode"`
	Velocity          Vector         `json:"velocity"`
	Stamina           float64        `json:"stamina"`
	Remaining         float64        `json:"remaining"`
	DodgeCooldown     float64        `json:"dodge_cooldown"`
	SlideCooldown     float64        `json:"slide_cooldown"`
	StanceRecovery    float64        `json:"stance_recovery,omitempty"`
	CrouchHeld        bool           `json:"crouch_held"`
	Exhausted         bool           `json:"exhausted"`
}

// NewState starts a stationary player with full authored stamina.
func NewState(c *TacticalConfig) State {
	s := State{Mode: "idle"}
	if c != nil {
		s.Stamina = c.Stamina
	}
	return s
}

func finiteVector(v Vector) bool {
	return !math.IsNaN(v.X) && !math.IsNaN(v.Z) && !math.IsInf(v.X, 0) && !math.IsInf(v.Z, 0)
}

func normalized(v Vector) Vector {
	if n := math.Hypot(v.X, v.Z); n > 1 {
		v.X /= n
		v.Z /= n
	}
	return v
}

func approach(v, target Vector, amount float64) Vector {
	d := Vector{X: target.X - v.X, Z: target.Z - v.Z}
	if n := math.Hypot(d.X, d.Z); n > amount {
		d.X *= amount / n
		d.Z *= amount / n
	}
	return Vector{X: v.X + d.X, Z: v.Z + d.Z}
}

// Advance runs once per fixed simulation step, never once per received message.
// lease=false cancels momentum immediately on disconnect/focus/input expiry.
// Collision remains the world's responsibility; returned velocity is not a position.
func (c *TacticalConfig) Advance(s State, move Vector, request *Intent, speed, dt float64, grounded, lease bool) State {
	if c == nil {
		if !lease {
			move = Vector{}
		}
		return State{Mode: "run", Velocity: Vector{X: normalized(move).X * speed, Z: normalized(move).Z * speed}}
	}
	if s.Mode == "" {
		s = NewState(c)
	}
	s.FireRecovery = max(0, s.FireRecovery-dt)
	if request != nil && request.Fire && (s.Mode == "sprint" || s.Mode == "tactical") {
		s.FireRecovery = max(s.FireRecovery, c.SprintToFire)
	}
	s.DodgeCooldown = max(0, s.DodgeCooldown-dt)
	s.SlideCooldown = max(0, s.SlideCooldown-dt)
	s.StanceRecovery = max(0, s.StanceRecovery-dt)
	if !lease {
		s.Velocity, s.Remaining, s.Mode, s.CrouchHeld, s.StanceRecovery = Vector{}, 0, "idle", false, 0
		s.Stamina = min(c.Stamina, s.Stamina+c.Recovery*dt)
		return s
	}
	move = normalized(move)
	intent := Intent{Stance: "legacy"}
	if request != nil {
		intent = *request
	}
	crouch := intent.Stance == "crouch"
	if s.Exhausted && (intent.Stance != "sprint" && intent.Stance != "tactical" && !(request == nil && math.Hypot(move.X, move.Z) > c.Run) || s.Stamina >= c.Stamina*.25) {
		s.Exhausted = false
	}
	if !grounded && (s.Mode == "slide" || s.Mode == "dodge") {
		s.Remaining = 0
	}
	if s.Remaining <= 1e-9 {
		switch {
		case request != nil && intent.Dodge != nil && grounded && s.DodgeCooldown <= 1e-9 && s.Stamina >= c.DodgeCost:
			d := *intent.Dodge
			n := math.Hypot(d.X, d.Z)
			s.Velocity = Vector{X: d.X / n * speed * c.DodgeSpeed, Z: d.Z / n * speed * c.DodgeSpeed}
			s.Mode, s.Remaining, s.DodgeCooldown = "dodge", c.DodgeDuration, c.DodgeCooldown
			s.Stamina -= c.DodgeCost
		case crouch && !s.CrouchHeld && grounded && !intent.Aim && (s.Mode == "sprint" || s.Mode == "tactical") && math.Hypot(s.Velocity.X, s.Velocity.Z) >= speed*c.Run && s.SlideCooldown <= 1e-9 && s.Stamina >= c.SlideCost:
			n := math.Hypot(s.Velocity.X, s.Velocity.Z)
			s.Velocity.X *= speed * c.SlideSpeed / n
			s.Velocity.Z *= speed * c.SlideSpeed / n
			s.Mode, s.Remaining, s.SlideCooldown = "slide", c.SlideDuration, c.SlideCooldown
			s.Stamina -= c.SlideCost
		default:
			stance := intent.Stance
			scale := 1.0 // Absent tactical intent preserves old input strengths/speed.
			if request == nil {
				stance = "run"
				if n := math.Hypot(move.X, move.Z); n > c.Run {
					if grounded && !s.Exhausted && s.Stamina > 0 {
						stance = "sprint"
					} else {
						scale = c.Run / n
					}
				}
			}
			if s.Mode == "prone" && stance != "prone" && grounded {
				s.StanceRecovery = c.ProneRecoveryDuration()
			}
			if (stance == "sprint" || stance == "tactical") && s.StanceRecovery > 1e-9 {
				stance = "run" // Standing up from prone briefly denies sprinting.
			}
			if stance == "prone" && !grounded && s.Mode != "prone" {
				stance = "run" // Prone cannot be entered mid-air.
			}
			s.Mode = stance
			switch stance {
			case "walk":
				scale = c.Walk
			case "run":
				scale = c.Run
			case "crouch":
				scale = c.Crouch
			case "prone":
				scale = c.ProneScale()
			case "sprint", "tactical":
				scale = c.Run
				if !s.Exhausted && s.Stamina > 0 && grounded && !intent.Aim && !intent.Fire && s.FireRecovery == 0 && math.Hypot(move.X, move.Z) > .1 {
					scale = c.Sprint
					if stance == "tactical" {
						scale = c.Tactical
					}
				} else {
					stance = "run"
					s.Mode = "run"
				}
			}
			if intent.Aim {
				scale = min(scale, c.Aim)
				if !crouch && s.Mode != "prone" {
					s.Mode = "aim"
				}
			}
			target := Vector{X: move.X * speed * scale, Z: move.Z * speed * scale}
			if math.Hypot(move.X, move.Z) < .001 {
				s.Mode = "idle"
				if crouch {
					s.Mode = "crouch"
				}
				if stance == "prone" {
					s.Mode = "prone"
				}
			}
			amount := c.Acceleration
			if target == (Vector{}) {
				amount = c.Braking
			}
			if !grounded {
				amount *= c.AirControl
			}
			if request == nil {
				s.Velocity = target // Backward compatibility for existing bots/clients.
			} else {
				s.Velocity = approach(s.Velocity, target, amount*dt)
			}
		}
	}
	s.CrouchHeld = crouch
	switch {
	case s.Remaining > 1e-9:
		s.Remaining = max(0, s.Remaining-dt)
		if s.Mode == "slide" {
			s.Velocity = approach(s.Velocity, Vector{}, c.SlideFriction*dt)
		}
	case s.Mode == "sprint" || s.Mode == "tactical":
		drain := c.SprintDrain
		if s.Mode == "tactical" {
			drain = c.TacticalDrain
		}
		s.Stamina = max(0, s.Stamina-drain*dt)
		s.Exhausted = s.Stamina == 0
	default:
		s.Stamina = min(c.Stamina, s.Stamina+c.Recovery*dt)
	}
	return s
}
