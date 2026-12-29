// Package realtime authenticates and serves the versioned world WebSocket gateway.
package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/project-mission/project-mission/server/internal/auth"
	"github.com/project-mission/project-mission/server/internal/combat"
	"github.com/project-mission/project-mission/server/internal/houses"
	"github.com/project-mission/project-mission/server/internal/missions"
	"github.com/project-mission/project-mission/server/internal/observability"
	"github.com/project-mission/project-mission/server/internal/protocol"
	"github.com/project-mission/project-mission/server/internal/social"
	"github.com/project-mission/project-mission/server/internal/wardrobe"
	"github.com/project-mission/project-mission/server/internal/world"
	"github.com/redis/go-redis/v9"
)

// Accounts supplies the character owned by an authenticated player.
type Accounts interface {
	Characters(context.Context, string) ([]auth.Character, error)
}

// Handler owns the lifetime of all upgraded connections.
type Handler struct {
	metrics        *observability.Metrics
	maxConnections int
	maxPerPlayer   int
	activeSockets  int
	playerSockets  map[string]int
	social         *social.Service
	world          *world.World
	tokens         *auth.Tokens
	accounts       Accounts
	logger         *slog.Logger
	ctx            context.Context
	cancel         context.CancelFunc
	mu             sync.Mutex
	closing        bool
	connections    sync.WaitGroup
	missions       *missions.Manager
	houses         *houses.Service
	wardrobe       *wardrobe.Service
	gunsmith       *combat.Service
	gunsmithConfig *combat.Config
}

// NewHandler binds connection lifetime to gateway cancellation.
func NewHandler(ctx context.Context, w *world.World, tokens *auth.Tokens, accounts Accounts, logger *slog.Logger, wardrobes ...*wardrobe.Service) *Handler {
	runCtx, cancel := context.WithCancel(ctx)
	h := &Handler{world: w, tokens: tokens, accounts: accounts, logger: logger, ctx: runCtx, cancel: cancel, maxConnections: 1024, maxPerPlayer: 2, playerSockets: make(map[string]int)}
	if len(wardrobes) > 0 {
		h.wardrobe = wardrobes[0]
	}
	return h
}

// WithLimits configures validated connection caps before serving requests.
func (h *Handler) WithLimits(total, perPlayer int) *Handler {
	h.maxConnections, h.maxPerPlayer = total, perPlayer
	return h
}

// WithMetrics binds gateway-owned telemetry before requests are accepted.
func (h *Handler) WithMetrics(metrics *observability.Metrics) *Handler {
	h.metrics = metrics
	return h
}

func (h *Handler) reserveSocket(player string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closing || h.ctx.Err() != nil || h.activeSockets >= h.maxConnections || h.playerSockets[player] >= h.maxPerPlayer {
		return false
	}
	h.activeSockets++
	h.playerSockets[player]++
	return true
}

func (h *Handler) releaseSocket(player string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.activeSockets--
	h.playerSockets[player]--
	if h.playerSockets[player] == 0 {
		delete(h.playerSockets, player)
	}
}

// Routes registers the authenticated realtime endpoint.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/ws", h.serve)
	if h.missions != nil {
		mux.HandleFunc("GET /api/v1/missions", h.missionBoard)
	}
}

// Shutdown closes upgraded sockets and waits before account dependencies are released.
func (h *Handler) Shutdown(ctx context.Context) error {
	h.mu.Lock()
	h.closing = true
	h.cancel()
	h.mu.Unlock()
	done := make(chan struct{})
	go func() { h.connections.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func httpError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": protocol.Error{Code: code, Message: message}})
}

func (h *Handler) serve(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	if h.closing || h.ctx.Err() != nil {
		h.mu.Unlock()
		httpError(w, 503, "service_unavailable", "Realtime service unavailable.")
		return
	}
	h.connections.Add(1)
	h.mu.Unlock()
	defer h.connections.Done()
	token, browser, valid := socketCredential(r)
	if !valid {
		httpError(w, 401, "unauthorized", "Use an access token with a supported authentication transport.")
		return
	}
	claims, err := h.tokens.Parse(token, "access")
	if err != nil {
		httpError(w, 401, "unauthorized", "Invalid access token.")
		return
	}
	if !h.reserveSocket(claims.Subject) {
		if h.metrics != nil {
			h.metrics.Reject("connection_limit")
		}
		w.Header().Set("Retry-After", "1")
		httpError(w, 429, "rate_limited", "Realtime connection limit reached.")
		return
	}
	defer h.releaseSocket(claims.Subject)
	ctx, cancel := context.WithDeadline(r.Context(), claims.ExpiresAt.Time)
	stop := context.AfterFunc(h.ctx, cancel) //nolint:contextcheck // Gateway lifetime must also cancel the request-derived JWT deadline.
	defer stop()
	defer cancel()
	lookupCtx, lookupCancel := context.WithTimeout(ctx, 2*time.Second)
	characters, err := h.accounts.Characters(lookupCtx, claims.Subject)
	lookupCancel()
	if err != nil {
		h.logger.WarnContext(ctx, "realtime character lookup failed", "error", err)
		httpError(w, 503, "service_unavailable", "Character service unavailable.")
		return
	}
	if len(characters) != 1 {
		httpError(w, 409, "character_required", "Create a character before joining the world.")
		return
	}
	if ctx.Err() != nil {
		httpError(w, 401, "unauthorized", "Access token expired.")
		return
	}
	select {
	case <-h.world.Done():
		httpError(w, 503, "service_unavailable", "World unavailable.")
		return
	default:
	}
	options := &websocket.AcceptOptions{CompressionMode: websocket.CompressionContextTakeover}
	if browser {
		options.Subprotocols = []string{"mission.v1"}
	}
	conn, err := websocket.Accept(w, r, options)
	if err != nil {
		return
	}
	defer func() { _ = conn.CloseNow() }()
	if h.metrics != nil {
		h.metrics.SocketOpened()
		defer h.metrics.SocketClosed()
	}
	conn.SetReadLimit(4096)
	h.session(ctx, conn, claims.Subject, world.Character{ID: characters[0].ID, Name: characters[0].Name})
}

type incoming struct {
	message protocol.ClientMessage
	err     error
	code    websocket.StatusCode
}

func readMessages(ctx context.Context, conn *websocket.Conn, ch chan<- incoming) {
	limiter := newFrameLimiter(time.Now())
	for {
		kind, data, err := conn.Read(ctx)
		in := incoming{err: err}
		if err == nil {
			switch {
			case !limiter.allow(time.Now()):
				in.err = errors.New("rate limited")
				in.code = websocket.StatusPolicyViolation
			case kind != websocket.MessageText:
				in.err = errors.New("text frames required")
				in.code = websocket.StatusUnsupportedData
			default:
				in.message, in.err = protocol.DecodeClient(data)
				if in.err != nil {
					in.code = websocket.StatusPolicyViolation
				}
			}
		}
		select {
		case ch <- in:
		case <-ctx.Done():
			return
		}
		if in.err != nil {
			return
		}
	}
}

func writeMessage(ctx context.Context, conn *websocket.Conn, m protocol.ServerMessage) error {
	raw, err := m.MarshalJSON()
	if err != nil {
		return err
	}
	writeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return conn.Write(writeCtx, websocket.MessageText, raw)
}
func errorMessage(code, message string) protocol.ServerMessage {
	return protocol.ServerMessage{Version: protocol.Version, Type: "error", Error: &protocol.Error{Code: code, Message: message}}
}
func worldError(err error) protocol.ServerMessage {
	code := "invalid_input"
	switch {
	case errors.Is(err, world.ErrZone):
		code = "unknown_zone"
	case errors.Is(err, world.ErrJoined):
		code = "already_joined"
	case errors.Is(err, world.ErrCapacity):
		code = "zone_full"
	case errors.Is(err, world.ErrSequence):
		code = "invalid_sequence"
	case errors.Is(err, world.ErrProximity):
		code = "not_near_furniture"
	case errors.Is(err, world.ErrSeatOccupied):
		code = "seat_occupied"
	}
	return errorMessage(code, err.Error())
}

func (h *Handler) session(ctx context.Context, conn *websocket.Conn, playerID string, character world.Character) {
	socialSession, err := h.openSocial(ctx, playerID)
	if err != nil {
		_ = writeMessage(ctx, conn, socialError(err))
		return
	}
	var socialInbox <-chan *redis.Message
	var heartbeat <-chan time.Time
	if socialSession != nil {
		socialInbox = socialSession.inbox
		heartbeat = socialSession.ticker.C
		defer socialSession.close(ctx)
	}
	readCtx, readCancel := context.WithCancel(context.WithoutCancel(ctx))
	incomingMessages := make(chan incoming, 32)
	readerDone := make(chan struct{})
	go func() { defer close(readerDone); readMessages(readCtx, conn, incomingMessages) }()
	defer func() { readCancel(); _ = conn.CloseNow(); <-readerDone }()
	var sub *world.Subscription
	defer func() {
		if sub != nil {
			_ = h.world.Leave(context.WithoutCancel(ctx), sub)
		}
	}()
	joinTimer := time.NewTimer(5 * time.Second)
	defer joinTimer.Stop()
	var mission *missions.Handle
	if h.missions != nil {
		operationCtx, operationCancel := context.WithTimeout(ctx, 2*time.Second)
		resumed, err := h.missions.Attach(operationCtx, playerID, character.ID)
		operationCancel()
		if err == nil {
			mission = resumed
			joinTimer.Stop()
		} else if !errors.Is(err, missions.ErrNotFound) {
			_ = writeMessage(readCtx, conn, missionError(err))
			return
		}
	}
	defer func() {
		if mission != nil {
			mission.Detach(context.WithoutCancel(ctx))
		}
	}()
	for {
		var outgoing <-chan protocol.ServerMessage
		if sub != nil {
			outgoing = sub.Messages()
		}
		var missionOutgoing <-chan missions.State
		if mission != nil {
			missionOutgoing = mission.Messages()
		}
		select {
		case <-heartbeat:
			operationCtx, operationCancel := context.WithTimeout(ctx, 2*time.Second)
			err := h.social.TouchPresence(operationCtx, playerID, socialSession.lease)
			operationCancel()
			if err != nil {
				_ = writeMessage(readCtx, conn, socialError(err))
				return
			}
		case message, ok := <-socialInbox:
			if !ok {
				return
			}
			if err := h.deliverChat(ctx, conn, playerID, sub, message.Payload); err != nil {
				return
			}
		case state, ok := <-missionOutgoing:
			if !ok {
				_ = conn.Close(websocket.StatusTryAgainLater, "Mission membership ended.")
				return
			}
			if err := writeMessage(readCtx, conn, missionMessage(state)); err != nil {
				return
			}
			if state.Lifecycle == "cleanup" {
				mission = nil
				joinTimer.Reset(5 * time.Second)
			}
		case <-ctx.Done():
			code := websocket.StatusPolicyViolation
			if h.ctx.Err() != nil {
				code = websocket.StatusGoingAway
			}
			_ = conn.Close(code, "Session ended.")
			return
		case <-h.world.Done():
			_ = conn.Close(websocket.StatusGoingAway, "World stopped.")
			return
		case <-joinTimer.C:
			if sub == nil && mission == nil {
				_ = conn.Close(websocket.StatusPolicyViolation, "Join timeout.")
				return
			}
		case m, ok := <-outgoing:
			if !ok {
				code := websocket.StatusTryAgainLater
				if h.ctx.Err() != nil {
					code = websocket.StatusGoingAway
				}
				_ = conn.Close(code, "World membership ended.")
				return
			}
			if err := writeMessage(readCtx, conn, m); err != nil {
				h.logger.WarnContext(ctx, "realtime write failed", "character", character.ID, "error", err)
				return
			}
		case in := <-incomingMessages:
			if in.err != nil {
				if ctx.Err() == nil {
					h.logger.DebugContext(ctx, "realtime reader ended", "character", character.ID, "error", in.err, "code", in.code)
				}
				if in.code != 0 {
					code := "invalid_input"
					if in.err.Error() == "rate limited" {
						code = "rate_limited"
					}
					if h.metrics != nil {
						h.metrics.Reject(code)
					}
					_ = writeMessage(readCtx, conn, errorMessage(code, "Invalid realtime message."))
					_ = conn.Close(in.code, "Invalid realtime message.")
				}
				return
			}
			var response *protocol.ServerMessage
			if h.metrics != nil {
				h.metrics.Message(in.message.Type)
			}
			switch in.message.Type {
			case "social":
				m := h.socialRequest(ctx, playerID, sub, in.message.Social)
				response = &m
			case "join_zone":
				if mission != nil || h.missions != nil && h.missions.Has(playerID) {
					m := missionError(missions.ErrActive)
					response = &m
					break
				}
				if sub != nil {
					m := errorMessage("already_joined", "Leave before joining again.")
					response = &m
					break
				}
				joined, failure := h.joinZone(ctx, playerID, character, in.message.ZoneID)
				if failure != nil {
					response = failure
				} else {
					sub = joined
					joinTimer.Stop()
				}
			case "mission_group_create", "mission_group_join", "mission_start", "mission_queue", "mission_invite", "mission_accept", "mission_ready", "mission_interact", "mission_leave", "mission_revive", "mission_ping":
				operationCtx, operationCancel := context.WithTimeout(ctx, 2*time.Second)
				var err error
				switch {
				case h.missions == nil:
					err = missions.ErrUnavailable
				case in.message.Type == "mission_group_create" || in.message.Type == "mission_group_join" || in.message.Type == "mission_start" || in.message.Type == "mission_queue" || in.message.Type == "mission_invite" || in.message.Type == "mission_accept":
					switch {
					case mission != nil:
						err = missions.ErrActive
					case sub == nil:
						m := errorMessage("not_joined", "Join a zone first.")
						response = &m
					default:
						switch in.message.Type {
						case "mission_group_create":
							mission, err = h.missions.StartGroup(operationCtx, playerID, character.ID, in.message.MissionID, *in.message.PlayerCount)
						case "mission_group_join":
							mission, err = h.missions.JoinGroup(operationCtx, playerID, character.ID, in.message.RunID)
						case "mission_start":
							mission, err = h.missions.Start(operationCtx, playerID, character.ID, in.message.MissionID)
						case "mission_queue", "mission_invite":
							mission, err = h.missions.StartPartner(operationCtx, playerID, character.ID, in.message.MissionID, in.message.TargetID)
						case "mission_accept":
							mission, err = h.missions.AcceptPartner(operationCtx, playerID, character.ID, in.message.TargetID)
						}
						if err == nil {
							_ = h.world.Leave(context.WithoutCancel(ctx), sub)
							sub = nil
							joinTimer.Stop()
						}
					}
				case mission == nil:
					err = missions.ErrNotFound
				case in.message.Type == "mission_ready":
					err = mission.Ready(operationCtx)
				case in.message.Type == "mission_interact":
					err = mission.Interact(operationCtx, in.message.StepID)
				case in.message.Type == "mission_revive":
					err = mission.Revive(operationCtx)
				case in.message.Type == "mission_ping":
					err = mission.Ping(operationCtx)
				case in.message.Type == "mission_leave":
					err = mission.Leave(operationCtx)
				}
				operationCancel()
				if err != nil {
					m := missionError(err)
					response = &m
				}
			case "enter_house", "exit_house", "invite_house", "kick_house":
				if sub == nil {
					m := errorMessage("not_joined", "Join a zone first.")
					response = &m
					break
				}
				if err := h.world.HouseAction(ctx, sub, in.message.Type, in.message.HomeID, in.message.TargetID); err != nil {
					m := houseError(err)
					response = &m
				}
			case "traverse":
				if sub == nil || mission != nil {
					m := errorMessage("not_joined", "Traverse requires a public zone target.")
					response = &m
					break
				}
				if err := h.world.Traverse(ctx, sub, in.message.TargetID); err != nil {
					m := worldError(err)
					response = &m
				}
			case "furniture_interact", "furniture_stand":
				if sub == nil {
					m := errorMessage("not_joined", "Join a public zone first.")
					response = &m
					break
				}
				var err error
				if in.message.Type == "furniture_stand" {
					err = h.world.Stand(ctx, sub)
				} else {
					err = h.world.Interact(ctx, sub, in.message.TargetID)
				}
				if err != nil {
					m := worldError(err)
					response = &m
				}
			case "list_inventory", "equip", "unequip", "save_preset", "load_preset", "apply_outfit_set":
				m := h.wardrobeRequest(ctx, playerID, sub, in.message)
				response = &m
			case "gunsmith":
				if mission != nil {
					m := errorMessage("range_unavailable", "Practice builds can be equipped in town.")
					response = &m
					break
				}
				m := h.gunsmithRequest(ctx, playerID, sub, in.message.Gunsmith)
				response = &m
			case "combat":
				if mission != nil {
					if err := mission.Combat(ctx, *in.message.Combat); err != nil {
						m := missionError(err)
						response = &m
					}
					break
				}
				if sub == nil || mission != nil {
					m := errorMessage("range_unavailable", "Practice weapons are available in town only.")
					response = &m
					break
				}
				if err := h.world.Combat(ctx, sub, *in.message.Combat); err != nil {
					m := worldError(err)
					response = &m
				}
			case "input":
				if mission != nil {
					if err := mission.InputMovement(ctx, *in.message.Move, *in.message.Seq, in.message.Jump != nil && *in.message.Jump, in.message.Movement); err != nil {
						m := missionError(err)
						response = &m
					}
					break
				}
				if sub == nil {
					m := errorMessage("not_joined", "Join a zone first.")
					response = &m
					break
				}
				if err := h.world.InputView(ctx, sub, *in.message.Move, *in.message.Seq, in.message.Jump != nil && *in.message.Jump, in.message.Movement, in.message.View); err != nil {
					m := worldError(err)
					response = &m
				}
			case "leave":
				if sub == nil {
					m := errorMessage("not_joined", "Join a zone first.")
					response = &m
					break
				}
				_ = h.world.Leave(ctx, sub)
				sub = nil
				joinTimer.Reset(5 * time.Second)
				m := protocol.ServerMessage{Version: protocol.Version, Type: "left"}
				response = &m
			}
			if response != nil {
				if response.Error != nil && h.metrics != nil {
					h.metrics.Reject(response.Error.Code)
				}
				if err := writeMessage(readCtx, conn, *response); err != nil {
					return
				}
			}
		}
	}
}
