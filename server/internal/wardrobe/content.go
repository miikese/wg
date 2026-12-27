// Package wardrobe owns persistent inventory, outfits, and presets.
package wardrobe

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Item is a content-defined unlockable cosmetic.
type Item struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Slot         string `json:"slot"`
	Rarity       string `json:"rarity"`
	AssetKey     string `json:"asset_key"`
	UnlockSource string `json:"unlock_source"`
	Starter      bool   `json:"starter,omitempty"`
}

// ValidSlot recognizes the seven wardrobe slots.
func ValidSlot(slot string) bool {
	switch slot {
	case "head", "top", "bottom", "shoes", "accessory", "vest", "full_skin":
		return true
	}
	return false
}

// LoadItems strictly validates a data-driven catalog before touching the database.
func LoadItems(path string) ([]Item, error) {
	data, err := os.ReadFile(path) //nolint:gosec // Catalog path is trusted operator configuration, never client input.
	if err != nil {
		return nil, err
	}
	var items []Item
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&items); err != nil {
		return nil, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("trailing catalog JSON")
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("empty item catalog")
	}
	ids := make(map[string]bool)
	key := regexp.MustCompile(`^[a-z0-9][a-z0-9_/-]{0,127}$`)
	for _, item := range items {
		if !key.MatchString(item.ID) || ids[item.ID] || item.Name == "" || len(item.Name) > 128 || !ValidSlot(item.Slot) || !key.MatchString(item.AssetKey) {
			return nil, fmt.Errorf("invalid or duplicate item %q", item.ID)
		}
		switch item.Rarity {
		case "common", "uncommon", "rare", "epic", "legendary":
		default:
			return nil, fmt.Errorf("invalid rarity for %q", item.ID)
		}
		switch item.UnlockSource {
		case "mission", "shop", "event":
		default:
			return nil, fmt.Errorf("invalid unlock source for %q", item.ID)
		}
		ids[item.ID] = true
	}
	return items, nil
}

// SeedItems upserts catalog metadata atomically, preserving inventory and stable item slots.
func SeedItems(ctx context.Context, db *pgxpool.Pool, path string) error {
	items, err := LoadItems(path)
	if err != nil {
		return err
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	for _, item := range items {
		tag, err := tx.Exec(ctx, `INSERT INTO items(id,name,slot,rarity,asset_key,unlock_source,starter) VALUES ($1,$2,$3,$4,$5,$6,$7)
            ON CONFLICT (id) DO UPDATE SET name=EXCLUDED.name,rarity=EXCLUDED.rarity,asset_key=EXCLUDED.asset_key,unlock_source=EXCLUDED.unlock_source,starter=EXCLUDED.starter
            WHERE items.slot=EXCLUDED.slot AND items.asset_key=EXCLUDED.asset_key`, item.ID, item.Name, item.Slot, item.Rarity, item.AssetKey, item.UnlockSource, item.Starter)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return fmt.Errorf("item %q changes stable slot or asset key", item.ID)
		}
	}
	return tx.Commit(ctx)
}
