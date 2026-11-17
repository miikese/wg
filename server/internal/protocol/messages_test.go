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
		`{"version":1,"type":"leave"} {}`,
	} {
		if _, err := DecodeClient([]byte(raw)); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}

func TestEntityEncodingPreservesChangedAuthoritativeState(t *testing.T) {
	e := Entity{ID: "one", Name: "Runner", Position: Vector{X: 1}}.WithCachedJSON()
	e.Position.X = 2
	raw, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	var decoded Entity
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.ID != e.ID || decoded.Name != e.Name || decoded.Position.X != 2 {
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
}
