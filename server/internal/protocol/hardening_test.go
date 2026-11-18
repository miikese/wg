package protocol

import "testing"

func TestAmbiguousClientMessages(t *testing.T) {
	for _, raw := range []string{
		`{"Version":1,"type":"leave"}`,
		`{"version":1,"Type":"leave"}`,
		`{"version":1,"type":"leave","type":"leave"}`,
		`{"version":1,"type":"input","seq":1,"move":{"x":0,"x":1,"z":0}}`,
		`{"version":1,"type":"social","social":{"action":"list","action":"party_create"}}`,
	} {
		if _, err := DecodeClient([]byte(raw)); err == nil {
			t.Fatalf("ambiguous message accepted: %s", raw)
		}
	}
}
