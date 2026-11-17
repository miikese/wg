// Package realtime authenticates and serves the versioned world WebSocket gateway.
package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/project-mission/project-mission/server/internal/auth"
	"github.com/project-mission/project-mission/server/internal/protocol"
	"github.com/project-mission/project-mission/server/internal/world"
)

// Accounts supplies the character owned by an authenticated player.
type Accounts interface {
	Characters(context.Context, string) ([]auth.Character, error)
}

// Handler owns the lifetime of all upgraded connections.
type Handler struct {
	world       *world.World
	tokens      *auth.Tokens
	accounts    Accounts
	logger      *slog.Logger
	ctx         context.Context
	cancel      context.CancelFunc
	mu          sync.Mutex
	closing     bool
	connections sync.WaitGroup
}

// NewHandler binds connection lifetime to gateway cancellation.
func NewHandler(ctx context.Context, w *world.World, tokens *auth.Tokens, accounts Accounts, logger *slog.Logger) *Handler {
	runCtx, cancel := context.WithCancel(ctx)
	return &Handler{world: w, tokens: tokens, accounts: accounts, logger: logger, ctx: runCtx, cancel: cancel}
}

// Routes registers the authenticated realtime endpoint.
func (h *Handler) Routes(mux *http.ServeMux) { mux.HandleFunc("GET /api/v1/ws", h.serve) }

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
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{CompressionMode: websocket.CompressionContextTakeover})
	if err != nil {
		return
	}
	defer func() { _ = conn.CloseNow() }()
	conn.SetReadLimit(4096)
	h.session(ctx, conn, world.Character{ID: characters[0].ID, Name: characters[0].Name})
}

type incoming struct {
	message protocol.ClientMessage
	err     error
	code    websocket.StatusCode
}

func readMessages(ctx context.Context, conn *websocket.Conn, ch chan<- incoming) {
	window := time.Now()
	count := 0
	for {
		kind, data, err := conn.Read(ctx)
		in := incoming{err: err}
		if err == nil {
			if time.Since(window) >= time.Second {
				window = time.Now()
				count = 0
			}
			count++
			switch {
			case count > 60:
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
	raw, err := json.Marshal(m)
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
	}
	return errorMessage(code, err.Error())
}

func (h *Handler) session(ctx context.Context, conn *websocket.Conn, character world.Character) {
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
	for {
		var outgoing <-chan protocol.ServerMessage
		if sub != nil {
			outgoing = sub.Messages()
		}
		select {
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
			if sub == nil {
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
					_ = writeMessage(readCtx, conn, errorMessage(code, "Invalid realtime message."))
					_ = conn.Close(in.code, "Invalid realtime message.")
				}
				return
			}
			var response *protocol.ServerMessage
			switch in.message.Type {
			case "join_zone":
				if sub != nil {
					m := errorMessage("already_joined", "Leave before joining again.")
					response = &m
					break
				}
				joined, err := h.world.Join(ctx, character, in.message.ZoneID)
				if err != nil {
					m := worldError(err)
					response = &m
				} else {
					sub = joined
					joinTimer.Stop()
				}
			case "input":
				if sub == nil {
					m := errorMessage("not_joined", "Join a zone first.")
					response = &m
					break
				}
				if err := h.world.Input(ctx, sub, *in.message.Move, *in.message.Seq); err != nil {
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
				if err := writeMessage(readCtx, conn, *response); err != nil {
					return
				}
			}
		}
	}
}
