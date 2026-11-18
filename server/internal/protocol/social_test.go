package protocol

import (
	"encoding/json"
	"testing"
)

func TestSocialWireContract(t *testing.T) {
	for _, raw := range []string{`{"version":1,"type":"social","social":{"action":"list"}}`, `{"version":1,"type":"social","social":{"action":"chat","channel":"zone","text":"Hello"}}`} {
		m, err := DecodeClient([]byte(raw))
		if err != nil || len(m.Social) == 0 {
			t.Fatal(m, err)
		}
	}
	for _, raw := range []string{`{"version":1,"type":"social"}`, `{"version":1,"type":"social","social":null}`, `{"version":1,"type":"social","social":{"action":"list","actor_id":"forged"}}`, `{"version":1,"type":"social","social":{"action":"list"},"zone_id":"hub"}`, `{"version":2,"type":"social","social":{"action":"list"}}`, `{"version":1,"type":"join_zone","zone_id":"hub","social":{"action":"list"}}`} {
		if _, err := DecodeClient([]byte(raw)); err == nil {
			t.Fatal("accepted", raw)
		}
	}
	for _, m := range []ServerMessage{{Version: 1, Type: "social", Action: "list", Social: json.RawMessage(`{"self_id":"player"}`)}, {Version: 1, Type: "chat", Chat: json.RawMessage(`{"text":"hello"}`)}} {
		raw, err := m.MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		var got ServerMessage
		if err = json.Unmarshal(raw, &got); err != nil {
			t.Fatal(err)
		}
		if string(got.Social) != string(m.Social) || string(got.Chat) != string(m.Chat) {
			t.Fatal("social payload lost", string(raw))
		}
	}
}
