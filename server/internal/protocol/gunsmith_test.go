package protocol

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/project-mission/project-mission/server/internal/combat"
)

func TestGunsmithProtocolAndEquipmentCache(t *testing.T) {
	if _, err := DecodeClient([]byte(`{"version":1,"type":"gunsmith","gunsmith":{"action":"configure","loadout":{"weapon":"ar4"}}}`)); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{`{"version":1,"type":"combat","combat":{"action":"configure","loadout":{"weapon":"ar4"}}}`, `{"version":1,"type":"gunsmith","gunsmith":{"action":"save","preset_id":1,"loadout":{"weapon":"ar4","recoil":0}}}`, `{"version":1,"type":"gunsmith","gunsmith":{"action":"list"},"player_id":"other"}`} {
		if _, err := DecodeClient([]byte(raw)); err == nil {
			t.Fatal("accepted", raw)
		}
	}
	l := combat.Loadout{Weapon: "ar4"}
	e := Entity{ID: "me", Equipment: &l}.WithCachedJSON()
	l.Optic = "scope4"
	raw, err := json.Marshal(e.WithCachedJSON().WithoutAppearance())
	if err != nil || !strings.Contains(string(raw), "scope4") {
		t.Fatal("stale equipment encoding", string(raw), err)
	}
}
