package protocol

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAppearanceEncoding(t *testing.T) {
	e := Entity{ID: "one", AppearanceVersion: 2, Appearance: &Appearance{Head: "wardrobe/head/canvas_cap"}}.WithCachedJSON()
	raw, err := e.MarshalJSON()
	if err != nil || !strings.Contains(string(raw), `"appearance":{"head":`) {
		t.Fatalf("full: %s %v", raw, err)
	}
	raw, err = e.WithoutAppearance().MarshalJSON()
	if err != nil || strings.Contains(string(raw), `"appearance":`) || !strings.Contains(string(raw), `"appearance_version":2`) {
		t.Fatalf("movement: %s %v", raw, err)
	}
	// Public state changes cannot reuse stale bytes even if a pointer is reused.
	e.Appearance.Head = "wardrobe/head/solar_halo"
	raw, err = e.MarshalJSON()
	if err != nil || !strings.Contains(string(raw), "solar_halo") {
		t.Fatalf("stale appearance: %s %v", raw, err)
	}
	e.Appearance = &Appearance{}
	e.AppearanceVersion = 3
	e = e.WithCachedJSON()
	raw, err = json.Marshal(ServerMessage{Version: 1, Type: "delta", Updated: []Entity{e}})
	if err != nil || !strings.Contains(string(raw), `"appearance":{}`) {
		t.Fatalf("clear: %s %v", raw, err)
	}
}
