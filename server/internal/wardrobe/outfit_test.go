package wardrobe

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/project-mission/project-mission/server/internal/testutil"
	"github.com/project-mission/project-mission/server/migrations"
)

func TestLoadOutfits(t *testing.T) {
	sets, err := LoadOutfits("../../../content/outfits.json", "../../../content/items.json")
	if err != nil {
		t.Fatalf("load outfits: %v", err)
	}
	if len(sets) < 5 {
		t.Fatalf("expected at least five outfit sets, got %d", len(sets))
	}

	// Unknown item reference.
	bad := append([]OutfitSet{}, sets...)
	bad[0] = OutfitSet{ID: "x_a", Name: "Bad", Outfit: map[string]string{"head": "does_not_exist"}}
	if err := validateOutfitSample(bad); err == nil {
		t.Fatal("unknown item accepted")
	}

	// Item in the wrong slot.
	bad = append([]OutfitSet{}, sets...)
	bad[0] = OutfitSet{ID: "x_b", Name: "Bad", Outfit: map[string]string{"head": "street_tee"}}
	if err := validateOutfitSample(bad); err == nil {
		t.Fatal("slot mismatch accepted")
	}

	// full_skin mixed with another slot.
	bad = append([]OutfitSet{}, sets...)
	bad[0] = OutfitSet{ID: "x_c", Name: "Bad", Outfit: map[string]string{"full_skin": "courier", "head": "canvas_cap"}}
	if err := validateOutfitSample(bad); err == nil {
		t.Fatal("full_skin mix accepted")
	}
}

// validateOutfitSample runs the same structural checks as LoadOutfits against
// the real catalog without needing the file on disk per case.
func validateOutfitSample(sets []OutfitSet) error {
	items, err := LoadItems("../../../content/items.json")
	if err != nil {
		return err
	}
	byID := make(map[string]Item, len(items))
	for _, item := range items {
		byID[item.ID] = item
	}
	seen := make(map[string]bool)
	for _, set := range sets {
		if !outfitID.MatchString(set.ID) || seen[set.ID] || set.Name == "" || set.Outfit == nil {
			return fmt.Errorf("invalid outfit set %q", set.ID)
		}
		seen[set.ID] = true
		hasFullSkin := false
		for slot, itemID := range set.Outfit {
			if !ValidSlot(slot) || itemID == "" {
				return fmt.Errorf("invalid slot pair")
			}
			catalogItem, ok := byID[itemID]
			if !ok {
				return fmt.Errorf("unknown item %q", itemID)
			}
			if catalogItem.Slot != slot {
				return fmt.Errorf("slot mismatch")
			}
			hasFullSkin = hasFullSkin || slot == "full_skin"
		}
		if hasFullSkin && len(set.Outfit) > 1 {
			return fmt.Errorf("full_skin mix")
		}
	}
	return nil
}

func TestApplyOutfitSetIntegration(t *testing.T) {
	deps := testutil.StartDependencies(t)
	if err := migrations.Apply(deps.DatabaseURL, false); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, deps.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := SeedItems(ctx, db, "../../../content/items.json"); err != nil {
		t.Fatal(err)
	}
	s := NewService(db)
	player := "00000000-0000-0000-0000-000000000000"
	set := OutfitSet{ID: "look", Name: "Look", Outfit: map[string]string{
		"head": "canvas_cap", "top": "street_tee", "bottom": "cargo_trousers",
		"shoes": "canvas_sneakers", "accessory": "simple_wristband", "vest": "tactical_vest",
	}}
	s.SetOutfitCatalog([]OutfitSet{set})

	// Unknown player is rejected without an outfit.
	if _, err := s.ApplyOutfitSet(ctx, player, "look"); !errors.Is(err, ErrPlayer) {
		t.Fatalf("unknown player: %v", err)
	}
	if err := db.QueryRow(ctx, "INSERT INTO players(email,password_hash) VALUES('outfits@example.com','hash') RETURNING id::text").Scan(&player); err != nil {
		t.Fatal(err)
	}
	// All items are starters, so the new player owns them.
	state, err := s.ApplyOutfitSet(ctx, player, "look")
	if err != nil {
		t.Fatal(err)
	}
	for _, slot := range []string{"head", "top", "bottom", "shoes", "accessory", "vest"} {
		if state.Equipped[slot] == "" {
			t.Fatalf("set missing %s", slot)
		}
	}
	if state.Equipped["head"] != "canvas_cap" || state.Equipped["full_skin"] != "" {
		t.Fatal("wrong look applied", state.Equipped)
	}
	// Applying an unowned set fails closed without a mutation.
	unowned := OutfitSet{ID: "gold", Name: "Gold", Outfit: map[string]string{"full_skin": "neon_phantom"}}
	s.SetOutfitCatalog([]OutfitSet{set, unowned})
	if _, err := s.ApplyOutfitSet(ctx, player, "gold"); !errors.Is(err, ErrNotOwned) {
		t.Fatalf("unowned set: %v", err)
	}
	state, err = s.ListInventory(ctx, player)
	if err != nil {
		t.Fatal(err)
	}
	if state.Equipped["head"] != "canvas_cap" {
		t.Fatal("unowned application mutated outfit", state.Equipped)
	}
	// Unknown set id is invalid input.
	if _, err := s.ApplyOutfitSet(ctx, player, "missing"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown set: %v", err)
	}
}
