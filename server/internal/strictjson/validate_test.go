package strictjson

import (
	"strings"
	"testing"
)

func TestAmbiguousJSON(t *testing.T) {
	for _, raw := range []string{
		`null`, `[]`, `{`, `{} {}`, `{"a":null}`, `{"A":1}`,
		`{"a":1,"a":2}`, `{"a":1,"\u0061":2}`,
		`{"move":{"x":0,"x":1,"z":0}}`,
		`{"social":{"action":"list","action":"family_disband"}}`,
		"{\"a\":\"" + string([]byte{0xff}) + "\"}",
		`{"a":` + strings.Repeat("[", 16) + `0` + strings.Repeat("]", 16) + `}`,
	} {
		if err := Validate([]byte(raw)); err == nil {
			t.Fatalf("accepted ambiguous JSON: %q", raw)
		}
	}
	for _, raw := range []string{`{}`, `{"text":"Héllo","move":{"x":1,"z":-0.2}}`, `{"a":[{},true,1,"b"]}`} {
		if err := Validate([]byte(raw)); err != nil {
			t.Fatalf("valid object rejected: %s: %v", raw, err)
		}
	}
}

func FuzzValidate(f *testing.F) {
	for _, raw := range []string{`{}`, `{"x":1,"x":2}`, `{"social":{"action":"list"}}`} {
		f.Add([]byte(raw))
	}
	f.Fuzz(func(_ *testing.T, raw []byte) { _ = Validate(raw) })
}
