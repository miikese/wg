package wardrobe

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCatalog(t *testing.T) {
	items, err := LoadItems("../../../content/items.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) < 30 {
		t.Fatalf("catalog has %d items", len(items))
	}
	slots, rarities, sources := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, item := range items {
		slots[item.Slot] = true
		rarities[item.Rarity] = true
		sources[item.UnlockSource] = true
	}
	for _, slot := range []string{"head", "top", "bottom", "shoes", "accessory", "vest", "full_skin"} {
		if !slots[slot] {
			t.Fatalf("catalog missing %s slot", slot)
		}
	}
	if len(slots) < 7 || len(rarities) != 5 || len(sources) != 3 {
		t.Fatal("catalog coverage incomplete")
	}
	for _, raw := range []string{`[]`, `null`, `[{}]`, `[{"id":"bad","unknown":true}]`, `[] {}`} {
		path := filepath.Join(t.TempDir(), "items.json")
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadItems(path); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
}
