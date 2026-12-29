package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/project-mission/project-mission/server/internal/protocol"
	"github.com/project-mission/project-mission/server/internal/skills"
	"github.com/project-mission/project-mission/server/internal/wardrobe"
	"github.com/project-mission/project-mission/server/internal/world"
)

func (h *Handler) joinZone(ctx context.Context, player string, character world.Character, zoneID string) (*world.Subscription, *protocol.ServerMessage) {
	operationCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if h.houses != nil {
		home, err := h.houses.Ensure(operationCtx, player)
		if err != nil {
			m := h.wardrobeError(ctx, err)
			return nil, &m
		}
		character.HomeID, character.HomeLayout = home.ID, home.LayoutID
	}
	var joined *world.Subscription
	var joinErr error
	join := func(state wardrobe.State) error {
		character.Appearance, character.AppearanceVersion = state.Appearance(), state.AppearanceVersion
		joined, joinErr = h.world.JoinWithSkills(operationCtx, character, h.progressionFor(operationCtx, player, character.ID), zoneID)
		return joinErr
	}
	var err error
	if h.wardrobe != nil {
		// Holding the player row lock through membership creation prevents a stale join snapshot.
		err = h.wardrobe.WithState(operationCtx, player, join)
	} else {
		joined, joinErr = h.world.JoinWithSkills(operationCtx, character, h.progressionFor(operationCtx, player, character.ID), zoneID)
		err = joinErr
	}
	if err != nil {
		if joined != nil {
			_ = h.world.Leave(context.WithoutCancel(ctx), joined)
		}
		var m protocol.ServerMessage
		if joinErr != nil {
			m = worldError(joinErr)
		} else {
			m = h.wardrobeError(ctx, err)
		}
		return nil, &m
	}
	return joined, nil
}

// progressionService is implemented by an account layer that can resolve a
// character's authoritative skill progression. auth.Service satisfies it.
type progressionService interface {
	ProgressionFor(context.Context, string, string) (*skills.Progression, error)
}

// progressionFor resolves the progression for a join, or nil when the account
// service does not expose one (identity: content-base stats, no effects).
func (h *Handler) progressionFor(ctx context.Context, player, character string) *skills.Progression {
	accounts, ok := h.accounts.(progressionService)
	if !ok {
		return nil
	}
	prog, err := accounts.ProgressionFor(ctx, player, character)
	if err != nil || prog == nil {
		return nil
	}
	return prog
}

func (h *Handler) wardrobeError(ctx context.Context, err error) protocol.ServerMessage {
	switch {
	case errors.Is(err, wardrobe.ErrInvalid):
		return errorMessage("invalid_input", "Invalid wardrobe fields.")
	case errors.Is(err, wardrobe.ErrNotOwned):
		return errorMessage("item_not_owned", "Item is not in your inventory.")
	case errors.Is(err, wardrobe.ErrPreset):
		return errorMessage("preset_not_found", "Save this preset before loading it.")
	default:
		h.logger.WarnContext(ctx, "wardrobe request failed", "error", err)
		return errorMessage("service_unavailable", "Wardrobe temporarily unavailable.")
	}
}

func (h *Handler) wardrobeRequest(ctx context.Context, player string, sub *world.Subscription, message protocol.ClientMessage) protocol.ServerMessage {
	if h.wardrobe == nil {
		return errorMessage("service_unavailable", "Wardrobe unavailable.")
	}
	if sub == nil && message.Type != "list_inventory" {
		return errorMessage("not_joined", "Join a zone before changing your wardrobe.")
	}
	operationCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if message.Type == "equip" || message.Type == "unequip" || message.Type == "load_preset" || message.Type == "apply_outfit_set" {
		if err := h.world.WardrobeAllowed(operationCtx, sub); err != nil {
			return houseError(err)
		}
	}
	var state wardrobe.State
	var err error
	switch message.Type {
	case "list_inventory":
		state, err = h.wardrobe.ListInventory(operationCtx, player)
	case "equip":
		state, err = h.wardrobe.Equip(operationCtx, player, message.ItemID)
	case "unequip":
		state, err = h.wardrobe.Unequip(operationCtx, player, message.Slot)
	case "save_preset":
		state, err = h.wardrobe.SavePreset(operationCtx, player, *message.PresetID, message.Name)
	case "load_preset":
		state, err = h.wardrobe.LoadPreset(operationCtx, player, *message.PresetID)
	case "apply_outfit_set":
		state, err = h.wardrobe.ApplyOutfitSet(operationCtx, player, message.OutfitID)
	}
	if err != nil {
		return h.wardrobeError(ctx, err)
	}
	if sub != nil && (message.Type == "equip" || message.Type == "unequip" || message.Type == "load_preset" || message.Type == "apply_outfit_set") {
		if err := h.world.SetAppearance(operationCtx, sub, state.Appearance(), state.AppearanceVersion); err != nil {
			return h.wardrobeError(ctx, err)
		}
	}
	raw, err := json.Marshal(state)
	if err != nil {
		return h.wardrobeError(ctx, err)
	}
	return protocol.ServerMessage{Version: protocol.Version, Type: "wardrobe", Action: message.Type, Wardrobe: raw}
}
