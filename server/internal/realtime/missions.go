package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/project-mission/project-mission/server/internal/auth"
	"github.com/project-mission/project-mission/server/internal/houses"
	"github.com/project-mission/project-mission/server/internal/missions"
	"github.com/project-mission/project-mission/server/internal/protocol"
	"github.com/project-mission/project-mission/server/internal/wardrobe"
	"github.com/project-mission/project-mission/server/internal/world"
)

// NewMissionHandler composes the mission instance manager with houses and the world.
func NewMissionHandler(ctx context.Context, w *world.World, tokens *auth.Tokens, accounts Accounts, logger *slog.Logger, wardrobes *wardrobe.Service, homes *houses.Service, manager *missions.Manager) *Handler {
	h := NewHouseHandler(ctx, w, tokens, accounts, logger, wardrobes, homes)
	h.missions = manager
	return h
}
func missionError(err error) protocol.ServerMessage {
	code := "service_unavailable"
	switch {
	case errors.Is(err, missions.ErrUnavailable):
		code = "mission_unavailable"
	case errors.Is(err, missions.ErrActive):
		code = "mission_active"
	case errors.Is(err, missions.ErrNotFound):
		code = "mission_not_found"
	case errors.Is(err, missions.ErrState):
		code = "mission_state"
	case errors.Is(err, missions.ErrObjective):
		code = "objective_unavailable"
	case errors.Is(err, missions.ErrSequence):
		code = "invalid_sequence"
	}
	return errorMessage(code, err.Error())
}
func missionMessage(state missions.State) protocol.ServerMessage {
	if state.Combat != nil && state.Lifecycle != "lobby" {
		// The content/board supplies immutable combat catalog and geometry once.
		state.Zone.Training = nil
		state.Zone.Colliders = nil
	}
	var payload any = state
	if state.Group != nil {
		// The board supplies the immutable graph once. Group snapshots carry
		// only objective progress, avoiding repeated graph encoding for 20 peers.
		type objectiveUpdate struct {
			ID           string `json:"id"`
			State        string `json:"state"`
			Required     int    `json:"required"`
			Contributors int    `json:"contributors,omitempty"`
		}
		updates := make([]objectiveUpdate, 0, len(state.Objectives))
		for _, objective := range state.Objectives {
			updates = append(updates, objectiveUpdate{ID: objective.ID, State: objective.State, Required: objective.Required, Contributors: objective.Contributors})
		}
		type fields missions.State
		payload = struct {
			fields
			Objectives []objectiveUpdate `json:"objectives"`
		}{fields: fields(state), Objectives: updates}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return errorMessage("service_unavailable", "Mission state unavailable.")
	}
	return protocol.ServerMessage{Version: protocol.Version, Type: "mission", Mission: raw}
}
func (h *Handler) missionBoard(w http.ResponseWriter, r *http.Request) {
	fields := strings.Fields(r.Header.Get("Authorization"))
	if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") || r.URL.RawQuery != "" {
		httpError(w, 401, "unauthorized", "Use an access token in the authorization header.")
		return
	}
	claims, err := h.tokens.Parse(fields[1], "access")
	if err != nil {
		httpError(w, 401, "unauthorized", "Invalid access token.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	chars, err := h.accounts.Characters(ctx, claims.Subject)
	if err != nil {
		httpError(w, 503, "service_unavailable", "Character service unavailable.")
		return
	}
	if len(chars) != 1 {
		httpError(w, 409, "character_required", "Create a character first.")
		return
	}
	definitions, now, err := h.missions.Board(ctx, claims.Subject, chars[0].ID)
	if err != nil {
		httpError(w, 503, "service_unavailable", "Mission board unavailable.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(struct {
		Invitations []missions.Invitation `json:"invitations"`
		Version     int                   `json:"version"`
		Time        protocol.WorldTime    `json:"time"`
		Missions    []missions.Definition `json:"missions"`
	}{Version: protocol.Version, Time: now, Missions: definitions, Invitations: h.missions.Invitations(chars[0].ID)})
}
