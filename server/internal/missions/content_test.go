package missions

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func delivery(t *testing.T) Definition {
	t.Helper()
	ds, err := Load("../../../content/missions")
	if err != nil {
		t.Fatal(err)
	}
	// Select by ID rather than catalog order: mission content is order
	// independent and new missions must not reorder existing tests.
	for _, d := range ds {
		if d.ID == "first_delivery" {
			return d
		}
	}
	t.Fatal("first_delivery missing from mission catalog")
	return Definition{}
}

func TestMissionContentValidation(t *testing.T) {
	d := delivery(t)
	for name, mutate := range map[string]func(*Definition){
		"cycle":                func(d *Definition) { d.Steps[0].Dependencies = []string{"return"} },
		"missing dependency":   func(d *Definition) { d.Steps[1].Dependencies = []string{"unknown"} },
		"duplicate dependency": func(d *Definition) { d.Steps[1].Dependencies = []string{"collect", "collect"} },
		"foreign role":         func(d *Definition) { d.Steps[0].Roles = []string{"hacker"} },
		"duplicate step":       func(d *Definition) { d.Steps[1].ID = d.Steps[0].ID },
		"bad bounds":           func(d *Definition) { d.Zone.Bounds.Max.X = d.Zone.Bounds.Min.X },
		"outside objective":    func(d *Definition) { d.Steps[0].Position.X = 100 },
		"unsafe rewards":       func(d *Definition) { d.Rewards.Coins = -1 },
		"duplicate drops":      func(d *Definition) { d.Rewards.ItemDrops = []string{"solar_halo", "solar_halo"} },
		"foreign phase":        func(d *Definition) { d.TimeOfDay = []string{"midnight"} },
		"wrong cardinality":    func(d *Definition) { d.MaxPlayers = 2 },
		"unbounded timeout":    func(d *Definition) { d.FailConditions.TimeLimitMS = 0 },
		"unknown mechanic":     func(d *Definition) { d.Steps[0].Kind = "client_complete" },
	} {
		t.Run(name, func(t *testing.T) {
			raw, _ := json.Marshal(d)
			var candidate Definition
			if err := json.Unmarshal(raw, &candidate); err != nil {
				t.Fatal(err)
			}
			mutate(&candidate)
			if candidate.Validate() == nil {
				t.Fatal("invalid mission accepted")
			}
		})
	}
	dir := t.TempDir()
	raw, _ := json.Marshal(d)
	path := filepath.Join(dir, "one.json")
	for _, data := range [][]byte{append(raw, []byte(`{}`)...), []byte(`{"id":"test","client_rewards":1}`)} {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(dir); err == nil {
			t.Fatal("malformed content accepted")
		}
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "two.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil {
		t.Fatal("duplicate catalog accepted")
	}
	if _, err := Load(t.TempDir()); err == nil {
		t.Fatal("empty catalog accepted")
	}
	d.Type = "partner"
	d.MinPlayers = 2
	d.MaxPlayers = 2
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	d.Type = "group"
	d.MinPlayers = 8
	d.MaxPlayers = 20
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
}
