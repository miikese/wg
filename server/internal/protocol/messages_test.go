package protocol

import (
	"encoding/json"
	"testing"
)

func TestDecodeClient(t *testing.T) {
	for _, raw := range []string{
		`{"version":1,"type":"join_zone","zone_id":"hub"}`,
		`{"version":1,"type":"input","move":{"x":1,"z":-1},"seq":1}`,
		`{"version":1,"type":"input","move":{"x":0,"z":0},"seq":18446744073709551615}`,
		`{"version":1,"type":"leave"}`,
		`{"version":1,"type":"list_inventory"}`,
		`{"version":1,"type":"equip","item_id":"canvas_cap"}`,
		`{"version":1,"type":"unequip","slot":"head"}`,
		`{"version":1,"type":"save_preset","preset_id":5,"name":"Street clothes"}`,
		`{"version":1,"type":"load_preset","preset_id":1}`,
	} {
		if _, err := DecodeClient([]byte(raw)); err != nil {
			t.Errorf("valid %s: %v", raw, err)
		}
	}
	for _, raw := range []string{
		`{"version":2,"type":"leave"}`, `{"type":"leave"}`, `null`, `{`,
		`{"version":1,"type":"teleport"}`, `{"version":1,"type":"join_zone"}`,
		`{"version":1,"type":"leave","zone_id":""}`, `{"version":1,"type":"leave","move":null}`,
		`{"version":1,"type":"join_zone","zone_id":"hub","character_id":"foreign"}`,
		`{"version":1,"type":"input","move":{"x":2,"z":0},"seq":1}`,
		`{"version":1,"type":"input","move":{"x":1e999,"z":0},"seq":1}`,
		`{"version":1,"type":"input","move":{"x":0},"seq":1}`,
		`{"version":1,"type":"input","move":{"x":null,"z":0},"seq":1}`,
		`{"version":1,"type":"input","move":{"x":0,"z":0,"y":0},"seq":1}`,
		`{"version":1,"type":"input","move":{"x":0,"z":0},"seq":0}`,
		`{"version":1,"type":"input","move":{"x":0,"z":0},"seq":-1}`,
		`{"version":1,"type":"input","move":{"x":0,"z":0},"seq":1.5}`,
		`{"version":1,"type":"input","move":{"x":0,"z":0},"seq":1,"position":{"x":9,"z":9}}`,
		`{"version":1,"type":"input","move":{"x":0,"z":0},"seq":1,"yaw":3.14}`,
		`{"version":1,"type":"leave"} {}`,
		`{"version":1,"type":"list_inventory","player_id":"foreign"}`,
		`{"version":1,"type":"equip","item_id":"canvas_cap","slot":"top"}`,
		`{"version":1,"type":"equip","item_id":"canvas_cap","appearance_version":99}`,
		`{"version":1,"type":"equip","item_id":null}`,
		`{"version":1,"type":"unequip","slot":"head","item_id":null}`,
		`{"version":1,"type":"save_preset","preset_id":6,"name":"Six"}`,
		`{"version":1,"type":"save_preset","preset_id":1,"name":"One","outfit":{}}`,
		`{"version":1,"type":"load_preset","preset_id":null}`,
		`{"version":1,"type":"load_preset","preset_id":1.5}`,
		`{"version":1,"type":"grant","item_id":"solar_halo"}`,
	} {
		if _, err := DecodeClient([]byte(raw)); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}

func TestEntityEncodingPreservesChangedAuthoritativeState(t *testing.T) {
	e := Entity{ID: "one", Name: "Runner", Position: Vector{X: 1}}.WithCachedJSON()
	e.Position.X = 2
	e.Yaw = 1.25
	raw, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	var decoded Entity
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.ID != e.ID || decoded.Name != e.Name || decoded.Position.X != 2 || decoded.Yaw != e.Yaw {
		t.Fatalf("stale encoded entity: %s", raw)
	}
	e = e.WithCachedJSON()
	before := e.encoding
	if e.WithCachedJSON().encoding != before {
		t.Fatal("unchanged entity was reencoded")
	}
	raw, err = json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Position != e.Position {
		t.Fatal("cached state mismatch")
	}
	e.Yaw = -2
	raw, err = json.Marshal(e.WithoutAppearance())
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &decoded); err != nil || decoded.Yaw != -2 {
		t.Fatalf("yaw-only change reused stale movement JSON: %s", raw)
	}
}

// AI state and animation hints ride the immutable entity cache: an animation
// state change must invalidate the cached JSON exactly like position does.
func TestEntityEncodingPreservesAIStateAndAnimHint(t *testing.T) {
	e := Entity{ID: "npc:courier", Name: "Courier", Kind: "civilian", AIState: "patrol", AnimHint: "walk"}.WithCachedJSON()
	raw, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	var decoded Entity
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.AIState != "patrol" || decoded.AnimHint != "walk" {
		t.Fatalf("ai fields lost on cache: %s", raw)
	}
	e.AIState = "flee"
	e.AnimHint = "alert"
	raw, err = json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.AIState != "flee" || decoded.AnimHint != "alert" {
		t.Fatalf("ai fields reused stale cached JSON: %s", raw)
	}
	e = e.WithCachedJSON()
	if e.WithCachedJSON().encoding != e.encoding {
		t.Fatal("unchanged ai fields were reencoded")
	}
}

func TestServerFrameEncodingPreservesEveryField(t *testing.T) {
	entity := Entity{ID: "one", Name: "Runner\"\n", Position: Vector{X: 1, Z: -2}}.WithCachedJSON()
	m := ServerMessage{Version: 1, Type: "delta", ZoneID: "hub", SelfID: "one", SnapshotHz: 5, Tick: 42, LastSeq: 3, Entities: []Entity{entity}, Added: []Entity{entity}, Updated: []Entity{entity}, Removed: []string{"departed\""}, Time: &WorldTime{Phase: "day", DayLengthMS: 20000}, Event: "day", Error: &Error{Code: "invalid_input", Message: "test"}}
	raw, err := m.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var decoded ServerMessage
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("invalid frame: %s: %v", raw, err)
	}
	if decoded.Type != m.Type || decoded.Tick != 42 || decoded.LastSeq != 3 || decoded.SelfID != "one" || decoded.SnapshotHz != 5 || len(decoded.Entities) != 1 || len(decoded.Added) != 1 || len(decoded.Updated) != 1 || len(decoded.Removed) != 1 || decoded.Time.Phase != "day" || decoded.Error.Code != "invalid_input" {
		t.Fatalf("missing frame fields: %s", raw)
	}
	if decoded.Updated[0].Name != entity.Name || decoded.Updated[0].Position != entity.Position || decoded.Removed[0] != m.Removed[0] {
		t.Fatalf("entity escaping/state: %s", raw)
	}
}
