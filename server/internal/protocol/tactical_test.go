package protocol

import "testing"

func TestTacticalIntentStrictValidation(t *testing.T) {
	for _, movement := range []string{`{"stance":"run"}`, `{"stance":"tactical","aim":false}`, `{"stance":"crouch","dodge":{"x":-1,"z":1}}`} {
		if _, err := DecodeClient([]byte(`{"version":1,"type":"input","seq":1,"move":{"x":0,"z":-1},"movement":` + movement + `}`)); err != nil {
			t.Fatal(err)
		}
	}
	for _, movement := range []string{`null`, `{}`, `{"stance":"teleport"}`, `{"stance":"run","stamina":100}`, `{"stance":"run","speed":30}`, `{"stance":"run","aim":null}`, `{"stance":"run","dodge":null}`, `{"stance":"run","dodge":{"x":0,"z":0}}`, `{"stance":"run","dodge":{"x":2,"z":0}}`, `{"stance":"run","dodge":{"x":1}}`, `{"stance":"run","dodge":{"x":1,"z":null}}`, `{"stance":"run","dodge":{"x":1,"z":0,"duration":10}}`, `{"stance":"run","stance":"sprint"}`} {
		if _, err := DecodeClient([]byte(`{"version":1,"type":"input","seq":1,"move":{"x":0,"z":-1},"movement":` + movement + `}`)); err == nil {
			t.Fatal("forged input accepted", movement)
		}
	}
	if _, err := DecodeClient([]byte(`{"version":1,"type":"leave","movement":{"stance":"run"}}`)); err == nil {
		t.Fatal("movement outside input")
	}
}
