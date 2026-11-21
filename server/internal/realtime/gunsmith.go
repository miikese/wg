package realtime

import (
	"context"
	"encoding/json"
	"time"

	"github.com/project-mission/project-mission/server/internal/combat"
	"github.com/project-mission/project-mission/server/internal/protocol"
	"github.com/project-mission/project-mission/server/internal/world"
)

// WithGunsmith installs persistent practice builds before serving connections.
func (h *Handler) WithGunsmith(s *combat.Service, c *combat.Config) *Handler {
	h.gunsmith = s
	h.gunsmithConfig = c
	return h
}

func (h *Handler) gunsmithRequest(ctx context.Context, player string, sub *world.Subscription, raw json.RawMessage) protocol.ServerMessage {
	if h.gunsmith == nil || h.gunsmithConfig == nil {
		return errorMessage("service_unavailable", "Gunsmith unavailable.")
	}
	request, err := combat.DecodeGunsmith(raw)
	if err != nil {
		return errorMessage("invalid_input", "Invalid gunsmith request.")
	}
	operationCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if request.Loadout != nil {
		if _, _, err = h.gunsmithConfig.Resolve(*request.Loadout); err != nil {
			return errorMessage("invalid_loadout", err.Error())
		}
	}
	if request.Action == "configure" || request.Action == "load" {
		if sub == nil {
			return errorMessage("not_joined", "Join town before equipping a weapon.")
		}
		var l combat.Loadout
		if request.Action == "load" {
			l, err = h.gunsmith.Load(operationCtx, player, *request.PresetID)
		} else {
			l = *request.Loadout
		}
		if err != nil {
			return errorMessage("preset_not_found", "Saved build unavailable.")
		}
		if err = h.world.Combat(operationCtx, sub, combat.Intent{Action: "configure", Loadout: &l}); err != nil {
			return worldError(err)
		}
	}
	if request.Action == "save" {
		if err = h.gunsmith.Save(operationCtx, player, combat.Preset{ID: *request.PresetID, Name: request.Name, Loadout: *request.Loadout}); err != nil {
			h.logger.WarnContext(ctx, "save weapon build failed", "error", err)
			return errorMessage("service_unavailable", "Could not save weapon build.")
		}
	}
	presets, err := h.gunsmith.List(operationCtx, player)
	if err != nil {
		h.logger.WarnContext(ctx, "list weapon builds failed", "error", err)
		return errorMessage("service_unavailable", "Could not list weapon builds.")
	}
	data, _ := json.Marshal(struct {
		Presets []combat.Preset `json:"presets"`
	}{presets})
	return protocol.ServerMessage{Version: protocol.Version, Type: "gunsmith", Action: request.Action, Gunsmith: data}
}
