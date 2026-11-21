package protocol

import "testing"

func TestTraverseMessageContainsOnlyTarget(t *testing.T) {
	if _, err := DecodeClient([]byte(`{"version":1,"type":"traverse","target_id":"cafe:window:2:0"}`)); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{
		`{"version":1,"type":"traverse"}`,
		`{"version":1,"type":"traverse","target_id":null}`,
		`{"version":1,"type":"traverse","target_id":""}`,
		`{"version":1,"type":"traverse","target_id":"crate_0","position":{"x":1,"z":2}}`,
		`{"version":1,"type":"traverse","target_id":"crate_0","duration":0.1}`,
		`{"version":1,"type":"traverse","target_id":"crate_0","jump":true}`,
		`{"version":1,"type":"input","seq":1,"move":{"x":0,"z":0},"movement":{"stance":"run","traverse":"crate_0"}}`,
	} {
		if _, err := DecodeClient([]byte(raw)); err == nil {
			t.Fatal("forged traversal accepted", raw)
		}
	}
}
