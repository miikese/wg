package combat

import (
	"math"
	"testing"
	"time"
)

func TestLoadoutCompatibilityHandlingAndNoAmmoRefill(t *testing.T) {
	c := fixture()
	c.Weapons[0].Class = "rifle"
	c.Weapons[1].Class = "pistol"
	c.Attachments = []Attachment{{ID: "scope", Slot: "optic", Classes: []string{"rifle"}, Magnification: 4, RecoilMultiplier: 1, RangeMultiplier: 1, Size: [3]float64{.1, .1, .1}}, {ID: "grip", Slot: "grip", Classes: []string{"rifle"}, Magnification: 1, RecoilMultiplier: .8, RangeMultiplier: 1, Size: [3]float64{.1, .1, .1}}}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, l := range []Loadout{{Weapon: "unknown"}, {Weapon: "pistol", Optic: "scope"}, {Weapon: "rifle", Muzzle: "grip"}, {Weapon: "rifle", Optic: "unknown"}} {
		if _, _, err := c.Resolve(l); err == nil {
			t.Fatal("accepted incompatible build", l)
		}
	}
	s := New(c)
	now := time.Unix(100, 0)
	clear := func(float64, float64, float64, float64) bool { return true }
	fired, err := s.Apply(c, Intent{Action: "fire"}, 0, 1.5, 0, now, clear)
	if err != nil {
		t.Fatal(err)
	}
	l := Loadout{Weapon: "rifle", Optic: "scope", Grip: "grip"}
	state, err := s.Apply(c, Intent{Action: "configure", Loadout: &l}, 0, 1.5, 0, now.Add(time.Second), clear)
	if err != nil || state.Ammo != fired.Ammo || state.Shots != fired.Shots || state.Magnification != 4 || math.Abs(state.Recoil-.8) > 1e-8 {
		t.Fatal(state, err)
	}
	state, err = s.Apply(c, Intent{Action: "fire"}, 0, 1.5, 0, now.Add(1100*time.Millisecond), clear)
	if err != nil || state.Shots != fired.Shots {
		t.Fatal("configure bypassed switch delay", state, err)
	}
}

func TestGunsmithStrictCommandFields(t *testing.T) {
	for _, raw := range []string{`{"action":"list"}`, `{"action":"configure","loadout":{"weapon":"ar4","optic":"reflex"}}`, `{"action":"save","preset_id":1,"name":"Range","loadout":{"weapon":"ar4"}}`, `{"action":"load","preset_id":5}`} {
		if _, err := DecodeGunsmith([]byte(raw)); err != nil {
			t.Fatal(raw, err)
		}
	}
	for _, raw := range []string{`null`, `{"action":"load","preset_id":6}`, `{"action":"configure","loadout":{"weapon":"ar4","damage":100}}`, `{"action":"list","loadout":{"weapon":"ar4"}}`, `{"action":"save","preset_id":1}`, `{"action":"configure","loadout":null}`} {
		if _, err := DecodeGunsmith([]byte(raw)); err == nil {
			t.Fatal("accepted", raw)
		}
	}
}
