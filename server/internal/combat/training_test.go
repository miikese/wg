package combat

import (
	"math"
	"testing"
	"time"
)

func fixture() *Config {
	return &Config{Weapons: []Weapon{{ID: "rifle", Magazine: 3, IntervalMS: 100, ReloadMS: 1000, Damage: 25, Range: 100, Recoil: 1}, {ID: "pistol", Magazine: 5, IntervalMS: 250, ReloadMS: 700, Damage: 15, Range: 30, Recoil: 1}}, Targets: []Target{{ID: "near", Y: 1.5, Z: -10, Radius: .4}, {ID: "far", Y: 1.5, Z: -20, Radius: .4}}}
}
func TestAuthoritativeCadenceAmmoOcclusionAndReload(t *testing.T) {
	c := fixture()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	s := New(c)
	now := time.Unix(100, 0)
	clear := func(float64, float64, float64, float64) bool { return true }
	fire := func(at time.Time) State {
		t.Helper()
		state, err := s.Apply(c, Intent{Action: "fire"}, 0, 1.5, 0, at, clear)
		if err != nil {
			t.Fatal(err)
		}
		return state
	}
	state := fire(now)
	if state.Hit != "near" || state.Score != 25 || state.Ammo != 2 || state.Shots != 1 {
		t.Fatal(state)
	}
	for n := 0; n < 100; n++ {
		state = fire(now)
	}
	if state.Shots != 1 || state.Ammo != 2 {
		t.Fatal("spam bypassed cadence", state)
	}
	state = fire(now.Add(100 * time.Millisecond))
	state = fire(now.Add(200 * time.Millisecond))
	state = fire(now.Add(time.Second))
	if state.Shots != 3 || state.Ammo != 0 {
		t.Fatal("empty magazine fired", state)
	}
	state, err := s.Apply(c, Intent{Action: "reload"}, 0, 1.5, 0, now.Add(time.Second), clear)
	if err != nil || state.ReloadMS != 1000 {
		t.Fatal(state, err)
	}
	if state = fire(now.Add(1500 * time.Millisecond)); state.Ammo != 0 || state.Shots != 3 {
		t.Fatal("reload completed early", state)
	}
	if state = fire(now.Add(2 * time.Second)); state.Ammo != 2 || state.Shots != 4 {
		t.Fatal("reload failed", state)
	}
	state, err = s.Apply(c, Intent{Action: "fire"}, 0, 1.5, 0, now.Add(3*time.Second), func(float64, float64, float64, float64) bool { return false })
	if err != nil || state.Hit != "" || state.Score != 100 {
		t.Fatal("shot passed through wall", state, err)
	}
}
func TestAnglesWeaponSwitchAndValidation(t *testing.T) {
	c := fixture()
	s := New(c)
	now := time.Unix(100, 0)
	clear := func(float64, float64, float64, float64) bool { return true }
	if _, err := s.Apply(c, Intent{Action: "switch", Weapon: "forged"}, 0, 1.5, 0, now, clear); err == nil {
		t.Fatal("unknown weapon accepted")
	}
	state, err := s.Apply(c, Intent{Action: "switch", Weapon: "pistol"}, 0, 1.5, 0, now, clear)
	if err != nil || state.Ammo != 5 {
		t.Fatal(state, err)
	}
	state, _ = s.Apply(c, Intent{Action: "fire"}, 0, 1.5, 0, now, clear)
	if state.Shots != 0 {
		t.Fatal("switch delay bypassed")
	}
	state, _ = s.Apply(c, Intent{Action: "fire", Yaw: math.Pi}, 0, 1.5, 0, now.Add(time.Second), clear)
	if state.Hit != "" {
		t.Fatal("target behind muzzle hit")
	}
	for _, i := range []Intent{{Action: "fire", Yaw: math.NaN()}, {Action: "fire", Pitch: math.Inf(1)}, {Action: "award"}, {Action: "reload", Weapon: "rifle"}} {
		if i.Valid() {
			t.Fatal("invalid intent", i)
		}
	}
	c.Weapons[0].IntervalMS = 0
	if c.Validate() == nil {
		t.Fatal("zero cooldown accepted")
	}
}
