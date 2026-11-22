package combat

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/project-mission/project-mission/server/internal/strictjson"
	"math"
	"slices"
)

// Loadout describes catalog selections only. Handling values come from content.
type Loadout struct {
	Barrel     string `json:"barrel,omitempty"`
	Stock      string `json:"stock,omitempty"`
	Magazine   string `json:"magazine,omitempty"`
	Ammunition string `json:"ammunition,omitempty"`
	Weapon     string `json:"weapon"`
	Optic      string `json:"optic,omitempty"`
	Muzzle     string `json:"muzzle,omitempty"`
	Grip       string `json:"grip,omitempty"`
}

// Attachment is a bounded compatible attachment and its authored visible shape.
type Attachment struct {
	MagazineMultiplier float64    `json:"magazine_multiplier,omitempty"`
	DamageMultiplier   float64    `json:"damage_multiplier,omitempty"`
	PowerMultiplier    float64    `json:"power_multiplier,omitempty"`
	ID                 string     `json:"id"`
	Name               string     `json:"name"`
	Slot               string     `json:"slot"`
	Classes            []string   `json:"classes"`
	Magnification      float64    `json:"magnification"`
	RecoilMultiplier   float64    `json:"recoil_multiplier"`
	RangeMultiplier    float64    `json:"range_multiplier"`
	Position           [3]float64 `json:"position"`
	Size               [3]float64 `json:"size"`
}

// Resolve rejects unknown or incompatible parts and derives effective handling.
func (c *Config) Resolve(l Loadout) (Weapon, float64, error) {
	var w Weapon
	for _, candidate := range c.Weapons {
		if candidate.ID == l.Weapon {
			w = candidate
			break
		}
	}
	if w.ID == "" {
		return w, 0, errors.New("unknown weapon")
	}
	zoom := 1.0
	for slot, id := range map[string]string{"optic": l.Optic, "muzzle": l.Muzzle, "grip": l.Grip, "barrel": l.Barrel, "stock": l.Stock, "magazine": l.Magazine, "ammunition": l.Ammunition} {
		if id == "" {
			continue
		}
		found := false
		for _, a := range c.Attachments {
			if a.ID != id {
				continue
			}
			if a.Slot != slot || !slices.Contains(a.Classes, w.Class) {
				return w, 0, errors.New("incompatible attachment")
			}
			found = true
			w.Recoil *= a.RecoilMultiplier
			w.Range *= a.RangeMultiplier
			if a.MagazineMultiplier > 0 {
				w.Magazine = min(150, int(math.Round(float64(w.Magazine)*a.MagazineMultiplier)))
			}
			if a.DamageMultiplier > 0 {
				w.Damage = min(150, int(math.Round(float64(w.Damage)*a.DamageMultiplier)))
			}
			if a.PowerMultiplier > 0 {
				w.Penetration *= a.PowerMultiplier
			}
			if slot == "optic" {
				zoom = a.Magnification
			}
		}
		if !found {
			return w, 0, errors.New("unknown attachment")
		}
	}
	w.Range = min(200, w.Range)
	return w, zoom, nil
}

// GunsmithRequest is an owner-scoped command; clients cannot send handling stats.
type GunsmithRequest struct {
	Action   string   `json:"action"`
	Loadout  *Loadout `json:"loadout,omitempty"`
	PresetID *int     `json:"preset_id,omitempty"`
	Name     string   `json:"name,omitempty"`
}

// DecodeGunsmith rejects extra fields and accepts only owner-scoped catalog commands.
func DecodeGunsmith(raw []byte) (GunsmithRequest, error) {
	var r GunsmithRequest
	if err := strictjson.Validate(raw); err != nil {
		return r, err
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&r); err != nil {
		return r, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return r, err
	}
	allowed := map[string]bool{"action": true}
	switch r.Action {
	case "list":
	case "configure":
		allowed["loadout"] = true
	case "save":
		allowed["loadout"], allowed["preset_id"], allowed["name"] = true, true, true
	case "load":
		allowed["preset_id"] = true
	default:
		return r, errors.New("unknown gunsmith action")
	}
	for key, value := range fields {
		if !allowed[key] || bytes.Equal(value, []byte("null")) {
			return r, errors.New("unexpected gunsmith field")
		}
	}
	if (r.Action == "configure" || r.Action == "save") && (r.Loadout == nil || r.Loadout.Weapon == "" || len(r.Loadout.Weapon) > 64) {
		return r, errors.New("missing loadout")
	}
	if (r.Action == "save" || r.Action == "load") && (r.PresetID == nil || *r.PresetID < 1 || *r.PresetID > 5) {
		return r, errors.New("invalid loadout slot")
	}
	if len(r.Name) > 40 {
		return r, errors.New("loadout name too long")
	}
	return r, nil
}
