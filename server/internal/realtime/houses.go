package realtime

import (
	"context"
	"errors"
	"log/slog"

	"github.com/project-mission/project-mission/server/internal/auth"
	"github.com/project-mission/project-mission/server/internal/houses"
	"github.com/project-mission/project-mission/server/internal/protocol"
	"github.com/project-mission/project-mission/server/internal/wardrobe"
	"github.com/project-mission/project-mission/server/internal/world"
)

// NewHouseHandler composes home persistence with the authoritative world gateway.
func NewHouseHandler(ctx context.Context, w *world.World, tokens *auth.Tokens, accounts Accounts, logger *slog.Logger, wardrobes *wardrobe.Service, homes *houses.Service) *Handler {
	h := NewHandler(ctx, w, tokens, accounts, logger, wardrobes)
	h.houses = homes
	return h
}
func houseError(err error) protocol.ServerMessage {
	code := "house_unavailable"
	switch {
	case errors.Is(err, world.ErrProximity):
		code = "out_of_range"
	case errors.Is(err, world.ErrInvitation):
		code = "invitation_required"
	case errors.Is(err, world.ErrOwner):
		code = "not_house_owner"
	case errors.Is(err, world.ErrVisitors):
		code = "house_full"
	case errors.Is(err, world.ErrWardrobeLocation):
		code = "wardrobe_location_required"
	case errors.Is(err, world.ErrClosed):
		code = "not_joined"
	}
	return errorMessage(code, err.Error())
}
