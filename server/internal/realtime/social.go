package realtime

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/coder/websocket"
	"github.com/project-mission/project-mission/server/internal/protocol"
	"github.com/project-mission/project-mission/server/internal/social"
	"github.com/project-mission/project-mission/server/internal/world"
	"github.com/redis/go-redis/v9"
)

// WithSocial attaches social authority before serving any requests.
func (h *Handler) WithSocial(service *social.Service) *Handler { h.social = service; return h }

type socialSession struct {
	service *social.Service
	player  string
	lease   string
	sub     *redis.PubSub
	inbox   <-chan *redis.Message
	ticker  *time.Ticker
}

func (h *Handler) openSocial(ctx context.Context, player string) (*socialSession, error) {
	if h.social == nil {
		return nil, nil
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return nil, err
	}
	lease := fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
	operationCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	sub, err := h.social.Subscribe(operationCtx, player)
	if err != nil {
		return nil, err
	}
	if err = h.social.TouchPresence(operationCtx, player, lease); err != nil {
		_ = sub.Close()
		return nil, err
	}
	return &socialSession{service: h.social, player: player, lease: lease, sub: sub, inbox: sub.Channel(redis.WithChannelSize(32), redis.WithChannelSendTimeout(100*time.Millisecond)), ticker: time.NewTicker(h.social.PresenceHeartbeat())}, nil
}

func (s *socialSession) close(ctx context.Context) {
	s.ticker.Stop()
	_ = s.sub.Close()
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	_ = s.service.DropPresence(cleanupCtx, s.player, s.lease)
}

func socialError(err error) protocol.ServerMessage {
	code, message := "service_unavailable", "Social service temporarily unavailable."
	switch {
	case errors.Is(err, social.ErrInvalid):
		code, message = "invalid_input", "Invalid social fields."
	case errors.Is(err, social.ErrDenied):
		code, message = "social_denied", "Social permission or channel membership required."
	case errors.Is(err, social.ErrNotFound):
		code, message = "social_not_found", "Social target or active invitation not found."
	case errors.Is(err, social.ErrConflict):
		code, message = "social_conflict", "Membership, name, relationship, or retry key conflicts."
	case errors.Is(err, social.ErrFull):
		code, message = "social_full", "Group or invitation capacity reached."
	case errors.Is(err, social.ErrFunds):
		code, message = "insufficient_funds", "Insufficient coins or vault balance limit."
	case errors.Is(err, social.ErrRate):
		code, message = "rate_limited", "Too many social requests."
	case errors.Is(err, social.ErrFiltered):
		code, message = "chat_filtered", "Message rejected by moderation."
	}
	return errorMessage(code, message)
}

func (h *Handler) socialRequest(ctx context.Context, player string, sub *world.Subscription, raw json.RawMessage) protocol.ServerMessage {
	if h.social == nil {
		return socialError(errors.New("social disabled"))
	}
	command, err := social.DecodeCommand(raw)
	if err != nil {
		return socialError(err)
	}
	operationCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err = h.social.AllowRequest(operationCtx, player, false); err != nil {
		return socialError(err)
	}
	var payload []byte
	if command.Action == "chat" {
		var zone string
		var characters []string
		if command.Channel == "zone" {
			audience, e := h.world.SocialAudience(operationCtx, sub)
			if e != nil {
				return errorMessage("not_joined", "Join a zone before zone chat.")
			}
			zone, characters = audience.ZoneID, audience.Characters
		}
		err = h.social.SendChat(operationCtx, player, command, zone, characters)
		payload = []byte(`{"sent":true}`)
	} else {
		var state social.State
		state, err = h.social.Execute(operationCtx, player, command)
		if err == nil {
			payload, err = json.Marshal(state)
		}
	}
	if err != nil {
		response := socialError(err)
		if response.Error.Code == "service_unavailable" {
			h.logger.WarnContext(ctx, "social request failed", "action", command.Action, "error", err)
		}
		return response
	}
	return protocol.ServerMessage{Version: protocol.Version, Type: "social", Action: command.Action, Social: payload}
}

func (h *Handler) deliverChat(ctx context.Context, conn *websocket.Conn, player string, sub *world.Subscription, payload string) error {
	var chat social.Chat
	if err := json.Unmarshal([]byte(payload), &chat); err != nil {
		return err
	}
	operationCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	allowed, err := h.social.DeliveryAllowed(operationCtx, player, chat)
	if err != nil {
		return err
	}
	if !allowed {
		return nil
	}
	if chat.Channel == "zone" {
		audience, e := h.world.SocialAudience(operationCtx, sub)
		if e != nil || audience.ZoneID != chat.ScopeID {
			return nil
		}
		senderPresent := false
		for _, id := range audience.Characters {
			if id == chat.CharacterID {
				senderPresent = true
			}
		}
		if !senderPresent {
			return nil
		}
	}
	return writeMessage(ctx, conn, protocol.ServerMessage{Version: protocol.Version, Type: "chat", Chat: json.RawMessage(payload)})
}
