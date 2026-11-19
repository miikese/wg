package protocol

import (
	"encoding/json"
	"testing"
)

func TestFurnitureIntentFields(t *testing.T) {
	for _, raw := range []string{
		`{"version":1,"type":"furniture_interact","target_id":"cafe:cafe_sofa:left"}`,
		`{"version":1,"type":"furniture_stand"}`,
	} {
		if _, err := DecodeClient([]byte(raw)); err != nil {
			t.Fatal(err)
		}
	}
	for _, raw := range []string{
		`{"version":1,"type":"furniture_interact"}`,
		`{"version":1,"type":"furniture_interact","target_id":null}`,
		`{"version":1,"type":"furniture_interact","target_id":""}`,
		`{"version":1,"type":"furniture_interact","target_id":"seat","position":{"x":0,"z":0}}`,
		`{"version":1,"type":"furniture_interact","target_id":"seat","pose":{"kind":"sit"}}`,
		`{"version":1,"type":"furniture_stand","target_id":"seat"}`,
	} {
		if _, err := DecodeClient([]byte(raw)); err == nil {
			t.Fatalf("accepted forged intent: %s", raw)
		}
	}
}

func TestPoseEncodingInvalidatesCacheAndExplicitlyClears(t *testing.T) {
	e := Entity{ID: "one", Name: "One", Pose: &Pose{Kind: "sit", TargetID: "seat"}}.WithCachedJSON()
	assertPose := func(want string) {
		t.Helper()
		raw, err := json.Marshal(e.WithoutAppearance())
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatal(err)
		}
		if string(fields["pose"]) != want {
			t.Fatalf("wrong pose: %s", raw)
		}
	}
	assertPose(`{"kind":"sit","target_id":"seat"}`)
	e.Pose.TargetID = "second"
	assertPose(`{"kind":"sit","target_id":"second"}`)
	e = e.WithCachedJSON()
	e.Pose = nil
	assertPose(`null`)
}
