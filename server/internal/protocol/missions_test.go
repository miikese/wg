package protocol

import "testing"

func TestMissionMessagesStrictInputs(t *testing.T) {
	for _, raw := range []string{
		`{"version":1,"type":"mission_start","mission_id":"first_delivery"}`,
		`{"version":1,"type":"mission_ready"}`,
		`{"version":1,"type":"mission_interact","step_id":"collect"}`,
		`{"version":1,"type":"mission_leave"}`,
		`{"version":1,"type":"mission_queue","mission_id":"night_delivery"}`,
		`{"version":1,"type":"mission_invite","mission_id":"night_delivery","target_id":"friend"}`,
		`{"version":1,"type":"mission_accept","target_id":"inviter"}`,
		`{"version":1,"type":"mission_revive"}`,
		`{"version":1,"type":"mission_ping"}`,
	} {
		if _, err := DecodeClient([]byte(raw)); err != nil {
			t.Fatal(raw, err)
		}
	}
	for _, raw := range []string{
		`{"version":1,"type":"mission_start","mission_id":null}`,
		`{"version":1,"type":"mission_start","mission_id":"first_delivery","xp":100000}`,
		`{"version":1,"type":"mission_ready","player_id":"foreign"}`,
		`{"version":1,"type":"mission_interact","step_id":"collect","position":{"x":2,"z":0}}`,
		`{"version":1,"type":"mission_interact","step_id":"collect","complete":true}`,
		`{"version":1,"type":"mission_leave","run_id":"foreign"}`,
		`{"version":1,"type":"mission_queue","mission_id":"night_delivery","role":"driver"}`,
		`{"version":1,"type":"mission_queue","mission_id":"night_delivery","target_id":null}`,
		`{"version":1,"type":"mission_invite","mission_id":"night_delivery","target_id":null}`,
		`{"version":1,"type":"mission_accept","target_id":"friend","mission_id":"night_delivery"}`,
		`{"version":1,"type":"mission_revive","target_id":"foreign"}`,
		`{"version":1,"type":"mission_ping","position":{"x":0,"z":0}}`,
	} {
		if _, err := DecodeClient([]byte(raw)); err == nil {
			t.Fatal("forged mission input accepted", raw)
		}
	}
}
