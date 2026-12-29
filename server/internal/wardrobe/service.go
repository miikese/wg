package wardrobe

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Service errors distinguish invalid fields, unowned items, and absent presets.
var (
	ErrInvalid  = errors.New("invalid wardrobe input")
	ErrNotOwned = errors.New("item is not owned")
	ErrPreset   = errors.New("preset does not exist")
	ErrPlayer   = errors.New("player does not exist")
)

// Outfit maps slots to catalog item IDs; the server always validates its ownership.
type Outfit map[string]string

// Preset is one of the five numbered saved outfits belonging to a player.
type Preset struct {
	ID     int    `json:"preset_id"`
	Name   string `json:"name"`
	Outfit Outfit `json:"outfit"`
}

// State is the private inventory and equipped state returned to its owner.
type State struct {
	Items             []Item   `json:"items"`
	Equipped          Outfit   `json:"equipped"`
	Presets           []Preset `json:"presets"`
	AppearanceVersion uint64   `json:"appearance_version"`
}

// Service serializes all player wardrobe operations with the existing player row lock.
type Service struct {
	db      *pgxpool.Pool
	outfits []OutfitSet
}

// NewService binds wardrobe persistence to the gateway's pool.
func NewService(db *pgxpool.Pool) *Service { return &Service{db: db} }

func (s *Service) transaction(ctx context.Context, player string, action func(pgx.Tx) error) (State, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return State{}, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var id string
	if err := tx.QueryRow(ctx, "SELECT id::text FROM players WHERE id=$1 FOR UPDATE", player).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return State{}, ErrPlayer
		}
		return State{}, err
	}
	// Lazy initialization supports both existing accounts and newly created ones.
	if _, err := tx.Exec(ctx, `INSERT INTO inventory(player_id,item_id) SELECT $1,id FROM items WHERE starter ON CONFLICT DO NOTHING`, player); err != nil {
		return State{}, err
	}
	if action != nil {
		if err := action(tx); err != nil {
			return State{}, err
		}
	}
	state, err := readState(ctx, tx, player)
	if err != nil {
		return State{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return State{}, err
	}
	return state, nil
}

func readState(ctx context.Context, tx pgx.Tx, player string) (State, error) {
	state := State{Items: []Item{}, Equipped: Outfit{}, Presets: []Preset{}}
	if err := tx.QueryRow(ctx, "SELECT appearance_version FROM players WHERE id=$1", player).Scan(&state.AppearanceVersion); err != nil {
		return state, err
	}
	rows, err := tx.Query(ctx, `SELECT i.id,i.name,i.slot,i.rarity,i.asset_key,i.unlock_source,i.starter FROM items i JOIN inventory inv ON inv.item_id=i.id WHERE inv.player_id=$1 ORDER BY i.slot,i.id`, player)
	if err != nil {
		return state, err
	}
	for rows.Next() {
		var item Item
		if err := rows.Scan(&item.ID, &item.Name, &item.Slot, &item.Rarity, &item.AssetKey, &item.UnlockSource, &item.Starter); err != nil {
			rows.Close()
			return state, err
		}
		state.Items = append(state.Items, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return state, err
	}
	outfit, err := readOutfit(ctx, tx, player)
	if err != nil {
		return state, err
	}
	state.Equipped = outfit
	rows, err = tx.Query(ctx, "SELECT preset_id,name,outfit FROM outfit_presets WHERE player_id=$1 ORDER BY preset_id", player)
	if err != nil {
		return state, err
	}
	defer rows.Close()
	for rows.Next() {
		var preset Preset
		if err := rows.Scan(&preset.ID, &preset.Name, &preset.Outfit); err != nil {
			return state, err
		}
		state.Presets = append(state.Presets, preset)
	}
	return state, rows.Err()
}

func readOutfit(ctx context.Context, tx pgx.Tx, player string) (Outfit, error) {
	rows, err := tx.Query(ctx, "SELECT slot,item_id FROM equipped_outfit WHERE player_id=$1 ORDER BY slot", player)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	outfit := Outfit{}
	for rows.Next() {
		var slot, id string
		if err := rows.Scan(&slot, &id); err != nil {
			return nil, err
		}
		outfit[slot] = id
	}
	return outfit, rows.Err()
}

// ListInventory returns only the authenticated player's wardrobe.
func (s *Service) ListInventory(ctx context.Context, player string) (State, error) {
	return s.transaction(ctx, player, nil)
}

// WithState holds the player row lock while a trusted consumer installs current appearance.
// The consumer must not call wardrobe methods recursively. Callers undo external effects on error.
func (s *Service) WithState(ctx context.Context, player string, consume func(State) error) error {
	_, err := s.transaction(ctx, player, func(tx pgx.Tx) error {
		state, err := readState(ctx, tx, player)
		if err != nil {
			return err
		}
		return consume(state)
	})
	return err
}

// Equip checks ownership and derives the destination slot from stored item metadata.
func (s *Service) Equip(ctx context.Context, player, item string) (State, error) {
	if item == "" || len(item) > 128 {
		return State{}, ErrInvalid
	}
	return s.transaction(ctx, player, func(tx pgx.Tx) error {
		var slot string
		err := tx.QueryRow(ctx, `SELECT i.slot FROM inventory inv JOIN items i ON i.id=inv.item_id WHERE inv.player_id=$1 AND inv.item_id=$2`, player, item).Scan(&slot)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotOwned
		}
		if err != nil {
			return err
		}
		outfit, err := readOutfit(ctx, tx, player)
		if err != nil {
			return err
		}
		if outfit[slot] == item {
			return nil
		}
		if slot == "full_skin" {
			clear(outfit)
		} else {
			delete(outfit, "full_skin")
		}
		outfit[slot] = item
		return replaceOutfit(ctx, tx, player, outfit)
	})
}

// Unequip removes one validated slot, with an empty slot treated as an idempotent operation.
func (s *Service) Unequip(ctx context.Context, player, slot string) (State, error) {
	if !ValidSlot(slot) {
		return State{}, ErrInvalid
	}
	return s.transaction(ctx, player, func(tx pgx.Tx) error {
		outfit, err := readOutfit(ctx, tx, player)
		if err != nil {
			return err
		}
		if _, ok := outfit[slot]; !ok {
			return nil
		}
		delete(outfit, slot)
		return replaceOutfit(ctx, tx, player, outfit)
	})
}

func replaceOutfit(ctx context.Context, tx pgx.Tx, player string, outfit Outfit) error {
	if _, err := tx.Exec(ctx, "DELETE FROM equipped_outfit WHERE player_id=$1", player); err != nil {
		return err
	}
	for slot, item := range outfit {
		if _, err := tx.Exec(ctx, "INSERT INTO equipped_outfit(player_id,slot,item_id) VALUES ($1,$2,$3)", player, slot, item); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, "UPDATE players SET appearance_version=appearance_version+1 WHERE id=$1", player)
	return err
}

// SavePreset snapshots the current server outfit, replacing the selected numbered preset.
func (s *Service) SavePreset(ctx context.Context, player string, id int, name string) (State, error) {
	name = strings.TrimSpace(name)
	if id < 1 || id > 5 || !utf8.ValidString(name) || utf8.RuneCountInString(name) < 1 || utf8.RuneCountInString(name) > 32 || strings.ContainsAny(name, "\r\n\x00") {
		return State{}, ErrInvalid
	}
	return s.transaction(ctx, player, func(tx pgx.Tx) error {
		outfit, err := readOutfit(ctx, tx, player)
		if err != nil {
			return err
		}
		raw, err := json.Marshal(outfit)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO outfit_presets(player_id,preset_id,name,outfit) VALUES ($1,$2,$3,$4) ON CONFLICT(player_id,preset_id) DO UPDATE SET name=EXCLUDED.name,outfit=EXCLUDED.outfit`, player, id, name, raw)
		return err
	})
}

// LoadPreset revalidates every saved item's current ownership before atomically replacing the outfit.
func (s *Service) LoadPreset(ctx context.Context, player string, id int) (State, error) {
	if id < 1 || id > 5 {
		return State{}, ErrInvalid
	}
	return s.transaction(ctx, player, func(tx pgx.Tx) error {
		var outfit Outfit
		err := tx.QueryRow(ctx, "SELECT outfit FROM outfit_presets WHERE player_id=$1 AND preset_id=$2", player, id).Scan(&outfit)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrPreset
		}
		if err != nil {
			return err
		}
		if outfit == nil || len(outfit) > 7 || (outfit["full_skin"] != "" && len(outfit) > 1) {
			return ErrInvalid
		}
		for slot, item := range outfit {
			if !ValidSlot(slot) || item == "" {
				return ErrInvalid
			}
			var owned bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM inventory inv JOIN items i ON i.id=inv.item_id WHERE inv.player_id=$1 AND inv.item_id=$2 AND i.slot=$3)`, player, item, slot).Scan(&owned); err != nil {
				return err
			}
			if !owned {
				return ErrNotOwned
			}
		}
		current, err := readOutfit(ctx, tx, player)
		if err != nil {
			return err
		}
		equal := len(current) == len(outfit)
		for slot, item := range current {
			if outfit[slot] != item {
				equal = false
			}
		}
		if equal {
			return nil
		}
		return replaceOutfit(ctx, tx, player, outfit)
	})
}

// Grant is a trusted server-only unlock hook for future mission, shop, and event systems.
// No public route accepts player identity, grants, rewards, or unlock sources.
func (s *Service) Grant(ctx context.Context, player, item, source string) error {
	switch source {
	case "mission", "shop", "event":
	default:
		return ErrInvalid
	}
	_, err := s.transaction(ctx, player, func(tx pgx.Tx) error {
		var allowed bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM items WHERE id=$1 AND unlock_source=$2)", item, source).Scan(&allowed); err != nil {
			return err
		}
		if !allowed {
			return ErrInvalid
		}
		_, err := tx.Exec(ctx, "INSERT INTO inventory(player_id,item_id) VALUES ($1,$2) ON CONFLICT DO NOTHING", player, item)
		return err
	})
	return err
}
