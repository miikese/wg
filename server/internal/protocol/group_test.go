package protocol

import "testing"

func TestGroupIntentContract(t *testing.T) {
	for _, raw := range []string{
		`{"version":1,"type":"mission_group_create","mission_id":"operation_blackout","player_count":8}`,
		`{"version":1,"type":"mission_group_create","mission_id":"operation_blackout","player_count":20}`,
		`{"version":1,"type":"mission_group_join","run_id":"server-lobby"}`,
	} {
		if _, err := DecodeClient([]byte(raw)); err != nil {
			t.Fatal(raw, err)
		}
	}
	for _, raw := range []string{
		`{"version":1,"type":"mission_group_create","mission_id":"operation_blackout","player_count":7}`,
		`{"version":1,"type":"mission_group_create","mission_id":"operation_blackout","player_count":21}`,
		`{"version":1,"type":"mission_group_create","mission_id":"operation_blackout","player_count":null}`,
		`{"version":1,"type":"mission_group_create","mission_id":"operation_blackout","player_count":8,"role":"hacker"}`,
		`{"version":1,"type":"mission_group_join","run_id":null}`,
		`{"version":1,"type":"mission_group_join","run_id":"team","player_id":"foreign"}`,
		`{"version":1,"type":"mission_group_join","run_id":"team","squad":1}`,
		`{"version":1,"type":"mission_interact","step_id":"power_1","contribution":99999}`,
		`{"version":1,"type":"mission_ready","player_count":20}`,
	} {
		if _, err := DecodeClient([]byte(raw)); err == nil {
			t.Fatal("forged group intent accepted", raw)
		}
	}
}
