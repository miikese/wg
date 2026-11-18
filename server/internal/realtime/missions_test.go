package realtime

import (
	"encoding/json"
	"testing"

	"github.com/project-mission/project-mission/server/internal/missions"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

func TestGroupProgressWireContract(t *testing.T) {
	s := missions.State{
		RunID: "team", Lifecycle: "running", LastSeq: 7, Role: "hacker",
		Position: protocol.Vector{X: 3}, Group: &missions.GroupProgress{PlayerCount: 20},
		Objectives: []missions.ObjectiveState{{Step: missions.Step{
			ID: "vault", Title: "Vault", Kind: "interact", Roles: []string{"hacker"},
		}, State: "contributed", Required: 5, Contributors: 2}},
	}
	for _, group := range []bool{false, true} {
		state := s
		if !group {
			state.Group = nil
		}
		m := missionMessage(state)
		frame, err := m.MarshalJSON()
		if err != nil || !json.Valid(frame) {
			t.Fatal("invalid envelope", err)
		}
		var got struct {
			RunID      string           `json:"run_id"`
			LastSeq    uint64           `json:"last_seq"`
			Role       string           `json:"role"`
			Position   protocol.Vector  `json:"position"`
			Objectives []map[string]any `json:"objectives"`
		}
		if err := json.Unmarshal(m.Mission, &got); err != nil {
			t.Fatal(err)
		}
		if got.RunID != "team" || got.LastSeq != 7 || got.Role != "hacker" || got.Position.X != 3 || len(got.Objectives) != 1 {
			t.Fatal("receiver state lost", got)
		}
		objective := got.Objectives[0]
		if objective["id"] != "vault" || objective["state"] != "contributed" || objective["required"] != float64(5) || objective["contributors"] != float64(2) {
			t.Fatal("objective progress lost", objective)
		}
		_, hasTitle := objective["title"]
		if hasTitle == group {
			t.Fatal("group graph omission or prior mission contract", objective)
		}
	}
}
