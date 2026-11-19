package protocol

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/project-mission/project-mission/server/internal/locomotion"
)

func TestJumpIntentStrictFields(t *testing.T) {
	for _, raw := range []string{
		`{"version":1,"type":"input","seq":1,"move":{"x":0,"z":0}}`,
		`{"version":1,"type":"input","seq":1,"move":{"x":0,"z":0},"jump":true}`,
		`{"version":1,"type":"input","seq":1,"move":{"x":0,"z":0},"jump":false}`,
	} {
		if _, err := DecodeClient([]byte(raw)); err != nil {
			t.Fatal(err)
		}
	}
	for _, raw := range []string{
		`{"version":1,"type":"input","seq":1,"move":{"x":0,"z":0},"jump":null}`,
		`{"version":1,"type":"input","seq":1,"move":{"x":0,"z":0},"jump":1}`,
		`{"version":1,"type":"input","seq":1,"move":{"x":0,"z":0},"jump":"true"}`,
		`{"version":1,"type":"input","seq":1,"move":{"x":0,"z":0},"jump":true,"height":100}`,
		`{"version":1,"type":"leave","jump":true}`,
	} {
		if _, err := DecodeClient([]byte(raw)); err == nil {
			t.Fatal("invalid jump intent accepted", raw)
		}
	}
}

func TestCachedFlightChangesAndLanding(t *testing.T) {
	e := Entity{ID: "self", Name: "Self", AppearanceVersion: 1, Appearance: &Appearance{Top: "tee"}}
	grounded := e.WithCachedJSON()
	e.Flight = locomotion.Flight{Height: 0.5, Velocity: 4}
	airborne := e.WithCachedJSON().WithoutAppearance()
	airJSON, err := json.Marshal(airborne)
	if err != nil || !bytes.Contains(airJSON, []byte(`"flight":{"height":0.5,"velocity":4}`)) || bytes.Contains(airJSON, []byte(`"appearance":`)) {
		t.Fatalf("flight-only cached publication: %s %v", airJSON, err)
	}
	e.Flight = locomotion.Flight{}
	landJSON, err := json.Marshal(e.WithCachedJSON().WithoutAppearance())
	if err != nil || !bytes.Contains(landJSON, []byte(`"flight":{"height":0,"velocity":0}`)) {
		t.Fatalf("landing missing: %s %v", landJSON, err)
	}
	oldJSON, _ := json.Marshal(grounded)
	if !bytes.Contains(oldJSON, []byte(`"flight":{"height":0,"velocity":0}`)) {
		t.Fatal("queued grounded frame was mutated")
	}
}
