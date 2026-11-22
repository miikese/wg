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

func TestFiniteReserveExtendedMagazineAndReloadCannotCreateAmmo(t *testing.T) {
	c := fixture()
	c.Weapons[0].Class = "rifle"
	c.Weapons[0].Reserve = 2
	c.Attachments = []Attachment{{ID: "extended", Slot: "magazine", Classes: []string{"rifle"}, Magnification: 1, RecoilMultiplier: 1, RangeMultiplier: 1, MagazineMultiplier: 1.5, Size: [3]float64{.1, .1, .1}}}
	s := New(c)
	now := time.Unix(100, 0)
	clear := func(float64, float64, float64, float64) bool { return true }
	first, _ := s.Apply(c, Intent{Action: "fire"}, 0, 0, 0, now, clear)
	l := Loadout{Weapon: c.Weapons[0].ID, Magazine: "extended"}
	state, err := s.Apply(c, Intent{Action: "configure", Loadout: &l}, 0, 0, 0, now.Add(time.Second), clear)
	if err != nil || state.Ammo != first.Ammo || state.Capacity != int(math.Round(float64(c.Weapons[0].Magazine)*1.5)) {
		t.Fatal(state, err)
	}
	if _, err := s.Apply(c, Intent{Action: "reload"}, 0, 0, 0, now.Add(2*time.Second), clear); err != nil {
		t.Fatal(err)
	}
	state, done := s.FinishReload(c, now.Add(12*time.Second))
	if !done || state.Reserve != 0 || state.Ammo != first.Ammo+2 {
		t.Fatal("reserve created ammo", state)
	}
	if _, done = s.FinishReload(c, now.Add(13*time.Second)); done {
		t.Fatal("reload transferred twice")
	}
	l.Magazine = ""
	state, err = s.Apply(c, Intent{Action: "configure", Loadout: &l}, 0, 0, 0, now.Add(14*time.Second), clear)
	if err != nil || state.Ammo+state.Reserve != first.Ammo+2 || state.Ammo > c.Weapons[0].Magazine {
		t.Fatal("removing magazine lost/created ammunition", state, err)
	}
	if _, _, err = c.Resolve(Loadout{Weapon: c.Weapons[1].ID, Magazine: "extended"}); err == nil {
		t.Fatal("incompatible magazine")
	}
}

func TestSwitchUsesLastFiredWeaponCooldown(t *testing.T) {
	c := fixture()
	c.Weapons[0].IntervalMS = 100
	c.Weapons[1].IntervalMS = 1000
	s := New(c)
	now := time.Unix(100, 0)
	clear := func(float64, float64, float64, float64) bool { return true }
	first, err := s.Apply(c, Intent{Action: "fire"}, 0, 0, 0, now, clear)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Apply(c, Intent{Action: "switch", Weapon: c.Weapons[1].ID}, 0, 0, 0, now.Add(150*time.Millisecond), clear); err != nil {
		t.Fatal(err)
	}
	state, err := s.Apply(c, Intent{Action: "fire"}, 0, 0, 0, now.Add(500*time.Millisecond), clear)
	if err != nil || state.Shots != first.Shots+1 {
		t.Fatal("fresh slow weapon inherited a cooldown it never fired", state, err)
	}
	if _, err = s.Apply(c, Intent{Action: "switch", Weapon: c.Weapons[0].ID}, 0, 0, 0, now.Add(550*time.Millisecond), clear); err != nil {
		t.Fatal(err)
	}
	state, err = s.Apply(c, Intent{Action: "fire"}, 0, 0, 0, now.Add(time.Second), clear)
	if err != nil || state.Shots != first.Shots+1 {
		t.Fatal("switch bypassed slow-shot recovery", state, err)
	}
}
