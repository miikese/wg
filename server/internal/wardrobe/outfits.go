package wardrobe

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"

	"github.com/jackc/pgx/v5"
)

// OutfitSet is a content-defined named outfit: a complete look players apply
// in one click. Slots reference catalog item IDs, never asset keys, so every
// item is ownership-revalidated exactly like the numbered presets.
type OutfitSet struct {
	ID     string         `json:"id"`
	Name   string         `json:"name"`
	Outfit map[string]string `json:"outfit"`
}

var outfitID = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// LoadOutfits strictly validates a data-driven outfit-set catalog against the
// item catalog before anything touches the database.
func LoadOutfits(path string) ([]OutfitSet, error) {
	data, err := os.ReadFile(path) //nolint:gosec // Catalog path is trusted operator configuration.
	if err != nil {
		return nil, err
	}
	var sets []OutfitSet
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&sets); err != nil {
		return nil, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("trailing outfit JSON")
	}
	items, err := LoadItems("../../../content/items.json")
	if err != nil {
		return nil, err
	}
	byID := make(map[string]Item, len(items))
	for _, item := range items {
		byID[item.ID] = item
	}
	seen := make(map[string]bool)
	for _, set := range sets {
		if !outfitID.MatchString(set.ID) || seen[set.ID] || set.Name == "" || len(set.Name) > 64 || set.Outfit == nil {
			return nil, fmt.Errorf("invalid outfit set %q", set.ID)
		}
		seen[set.ID] = true
		if len(set.Outfit) > 7 {
			return nil, fmt.Errorf("outfit %q has too many slots", set.ID)
		}
		hasFullSkin := false
		for slot, itemID := range set.Outfit {
			if !ValidSlot(slot) || itemID == "" || !outfitID.MatchString(itemID) {
				return nil, fmt.Errorf("outfit %q invalid slot pair", set.ID)
			}
			catalogItem, ok := byID[itemID]
			if !ok {
				return nil, fmt.Errorf("outfit %q references unknown item %q", set.ID, itemID)
			}
			if catalogItem.Slot != slot {
				return nil, fmt.Errorf("outfit %q item %q is slot %q, not %q", set.ID, itemID, catalogItem.Slot, slot)
			}
			hasFullSkin = hasFullSkin || slot == "full_skin"
		}
		if hasFullSkin && len(set.Outfit) > 1 {
			return nil, fmt.Errorf("outfit %q cannot mix full_skin with other slots", set.ID)
		}
	}
	return sets, nil
}

// SetOutfitCatalog installs the validated outfit sets used by ApplyOutfitSet.
// It is safe to call once at startup; tests load a small catalog directly.
func (s *Service) SetOutfitCatalog(sets []OutfitSet) { s.outfits = sets }

// ApplyOutfitSet revalidates every item's current ownership before atomically
// replacing the outfit with the named content-defined set.
func (s *Service) ApplyOutfitSet(ctx context.Context, player, id string) (State, error) {
	var set *OutfitSet
	for i := range s.outfits {
		if s.outfits[i].ID == id {
			set = &s.outfits[i]
			break
		}
	}
	if set == nil {
		return State{}, ErrInvalid
	}
	return s.transaction(ctx, player, func(tx pgx.Tx) error {
		for slot, itemID := range set.Outfit {
			var owned bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM inventory inv JOIN items i ON i.id=inv.item_id WHERE inv.player_id=$1 AND inv.item_id=$2 AND i.slot=$3)`, player, itemID, slot).Scan(&owned); err != nil {
				return err
			}
			if !owned {
				return ErrNotOwned
			}
		}
		return replaceOutfit(ctx, tx, player, set.Outfit)
	})
}
