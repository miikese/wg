package protocol

import (
	"encoding/json"
	"testing"
)

func TestWorldSelfPositionSurvivesCachedEntityMarshalling(t *testing.T) {
	position := Vector{}
	for _, kind := range []string{"snapshot", "delta"} {
		m := ServerMessage{Version: Version, Type: kind, SelfPosition: &position, Updated: []Entity{{ID: "self", Position: Vector{X: 1}}}}
		raw, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		var decoded ServerMessage
		if err = json.Unmarshal(raw, &decoded); err != nil {
			t.Fatal(err)
		}
		if decoded.SelfPosition == nil || *decoded.SelfPosition != position || len(decoded.Updated) != 1 {
			t.Fatalf("lost additive position: %s", raw)
		}
	}
}
