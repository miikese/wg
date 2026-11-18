package protocol

import "testing"

func TestStrictHouseMessages(t *testing.T) {
	for _, raw := range []string{
		`{"version":1,"type":"enter_house","home_id":"home"}`,
		`{"version":1,"type":"exit_house"}`,
		`{"version":1,"type":"invite_house","target_id":"character"}`,
		`{"version":1,"type":"kick_house","target_id":"character"}`,
	} {
		if _, err := DecodeClient([]byte(raw)); err != nil {
			t.Fatal(raw, err)
		}
	}
	for _, raw := range []string{
		`{"version":1,"type":"enter_house"}`,
		`{"version":1,"type":"enter_house","home_id":null}`,
		`{"version":1,"type":"enter_house","home_id":"home","position":{"x":0,"z":0}}`,
		`{"version":1,"type":"exit_house","home_id":"other"}`,
		`{"version":1,"type":"invite_house","target_id":""}`,
		`{"version":1,"type":"kick_house","target_id":"character","owner_id":"other"}`,
	} {
		if _, err := DecodeClient([]byte(raw)); err == nil {
			t.Fatal("forged house message accepted", raw)
		}
	}
}
