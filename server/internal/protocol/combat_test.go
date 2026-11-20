package protocol

import "testing"

func TestCombatIntentStrictFields(t *testing.T) {
	for _, raw := range []string{`{"version":1,"type":"combat","combat":{"action":"fire","yaw":0,"pitch":0}}`, `{"version":1,"type":"combat","combat":{"action":"reload"}}`, `{"version":1,"type":"combat","combat":{"action":"switch","weapon":"ar4"}}`} {
		if _, err := DecodeClient([]byte(raw)); err != nil {
			t.Fatal(raw, err)
		}
	}
	for _, raw := range []string{`{"version":1,"type":"combat","combat":null}`, `{"version":1,"type":"combat","combat":{"action":"fire","damage":100}}`, `{"version":1,"type":"combat","combat":{"action":"fire","yaw":null}}`, `{"version":1,"type":"combat","combat":{"action":"reload","yaw":0}}`, `{"version":1,"type":"combat","combat":{"action":"fire","pitch":2}}`, `{"version":1,"type":"combat","combat":{"action":"switch","weapon":"ar4"},"position":{"x":0,"z":0}}`} {
		if _, err := DecodeClient([]byte(raw)); err == nil {
			t.Fatal("accepted", raw)
		}
	}
}
