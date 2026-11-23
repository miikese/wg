package missions

import (
	"context"
	"encoding/json"
	"github.com/project-mission/project-mission/server/internal/combat"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/project-mission/project-mission/server/internal/locomotion"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

// Clock is the server-owned world clock shared with public zones.
type Clock interface {
	At(time.Time) protocol.WorldTime
}

// Manager owns the registry; each instance serializes its own gameplay state.
type Manager struct {
	ctx          context.Context
	cancel       context.CancelFunc
	service      *Service
	clock        Clock
	logger       *slog.Logger
	definitions  []Definition
	limit        int
	mu           sync.Mutex
	groups       map[string]*groupInstance
	groupLobbies map[string]*groupInstance
	partners     map[string]*partnerInstance
	waiting      []waitingPartner
	instances    map[string]*instance
	wg           sync.WaitGroup
}

// NewManager validates content and recovers abandoned runs before accepting traffic.
func NewManager(ctx context.Context, s *Service, clock Clock, logger *slog.Logger, definitions []Definition, limit int) (*Manager, error) {
	if s == nil || clock == nil || logger == nil || limit < 1 || limit > 10000 || len(definitions) == 0 {
		return nil, ErrUnavailable
	}
	raw, err := json.Marshal(definitions)
	if err != nil {
		return nil, err
	}
	var frozen []Definition
	if err = json.Unmarshal(raw, &frozen); err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	for _, d := range frozen {
		if err = d.Validate(); err != nil {
			return nil, err
		}
		if ids[d.ID] {
			return nil, ErrUnavailable
		}
		ids[d.ID] = true
	}
	startupCtx, startupCancel := context.WithTimeout(ctx, 10*time.Second)
	defer startupCancel()
	if err = s.ValidateDrops(startupCtx, frozen); err != nil {
		return nil, err
	}
	if err = s.recover(startupCtx); err != nil {
		return nil, err
	}
	runCtx, cancel := context.WithCancel(ctx)
	return &Manager{ctx: runCtx, cancel: cancel, service: s, clock: clock, logger: logger, definitions: frozen, limit: limit, instances: map[string]*instance{}, partners: map[string]*partnerInstance{}, groups: map[string]*groupInstance{}, groupLobbies: map[string]*groupInstance{}}, nil
}

// Close cancels all mission ticks and waits for goroutines before storage closes.
func (m *Manager) Close() { m.mu.Lock(); m.cancel(); m.mu.Unlock(); m.wg.Wait() }

// Board returns runnable missions filtered by owned character level and current world time.
func (m *Manager) Board(ctx context.Context, player, character string) ([]Definition, protocol.WorldTime, error) {
	level, err := m.service.level(ctx, player, character)
	if err != nil {
		return nil, protocol.WorldTime{}, err
	}
	now := m.clock.At(time.Now())
	board := make([]Definition, 0)
	for _, d := range m.definitions {
		if (d.Type == "solo" || d.Partner != nil || d.Group != nil) && level >= d.MinLevel && slices.Contains(d.TimeOfDay, now.Phase) {
			board = append(board, d)
		}
	}
	// Public callers receive a copy, never slices owned by live instances.
	raw, err := json.Marshal(board)
	if err != nil {
		return nil, now, err
	}
	var result []Definition
	err = json.Unmarshal(raw, &result)
	return result, now, err
}

// Has reports an active or retained terminal instance without revealing its identity.
func (m *Manager) Has(player string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.active(player)
}

// Start admits one owned solo run and attaches the initiating connection.
func (m *Manager) Start(ctx context.Context, player, character, id string) (*Handle, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ctx.Err() != nil {
		return nil, ErrUnavailable
	}
	if m.active(player) {
		return nil, ErrActive
	}
	if m.instanceCount() >= m.limit {
		return nil, ErrUnavailable
	}
	board, _, err := m.Board(ctx, player, character)
	if err != nil {
		return nil, err
	}
	var definition *Definition
	for i := range board {
		if board[i].ID == id && board[i].Type == "solo" {
			definition = &board[i]
			break
		}
	}
	if definition == nil {
		return nil, ErrUnavailable
	}
	runID, err := m.service.create(ctx, player, character, *definition)
	if err != nil {
		return nil, err
	}
	i := newInstance(m, player, character, runID, *definition)
	h := &Handle{instance: i, messages: make(chan State, 32)}
	i.attached = h
	m.instances[player] = i
	m.wg.Add(1)
	go func() { //nolint:contextcheck // Mission lifetime derives from the gateway context, not the starting socket request.
		defer m.wg.Done()
		i.run()
		m.mu.Lock()
		if m.instances[player] == i {
			delete(m.instances, player)
		}
		m.mu.Unlock()
	}()
	return h, nil
}

// Attach resumes the authenticated player's retained instance; a second socket is rejected.
func (m *Manager) Attach(ctx context.Context, player, character string) (*Handle, error) {
	m.mu.Lock()
	i := m.instances[player]
	partner := m.partners[player]
	group := m.groups[player]
	m.mu.Unlock()
	if group != nil {
		r := group.request(command{ctx: ctx, kind: "attach", player: player, character: character})
		return r.handle, r.err
	}
	if partner != nil {
		r := partner.request(command{ctx: ctx, kind: "attach", player: player, character: character})
		return r.handle, r.err
	}
	if i == nil || i.character != character {
		return nil, ErrNotFound
	}
	result := i.request(command{ctx: ctx, kind: "attach"})
	return result.handle, result.err
}

// Handle is an unforgeable connection lease, never a client-provided instance ID.
type Handle struct {
	instance *instance
	group    *groupInstance
	partner  *partnerInstance
	player   string
	messages chan State
}

// Messages delivers immutable private mission snapshots; closure releases the lease.
func (h *Handle) Messages() <-chan State { return h.messages }

// Combat routes view/action inputs through the owned solo encounter.
func (h *Handle) Combat(ctx context.Context, intent combat.Intent) error {
	if h.instance == nil {
		return ErrState
	}
	return h.request(command{ctx: ctx, kind: "combat", handle: h, combat: &intent}).err
}

// Input applies validated direction and optional jump intent to this private mission.
func (h *Handle) Input(ctx context.Context, move protocol.Vector, seq uint64, jump ...bool) error {
	return h.request(command{ctx: ctx, kind: "input", handle: h, move: move, seq: seq, jump: len(jump) > 0 && jump[0]}).err
}

// InputMovement uses the same tactical rules as the public world.
func (h *Handle) InputMovement(ctx context.Context, move protocol.Vector, seq uint64, jump bool, movement *locomotion.Intent) error {
	return h.request(command{ctx: ctx, kind: "input", handle: h, move: move, seq: seq, jump: jump, movement: movement}).err
}

// Ready advances the lobby to its content-defined briefing.
func (h *Handle) Ready(ctx context.Context) error {
	return h.request(command{ctx: ctx, kind: "ready", handle: h}).err
}

// Interact requests a server-validated objective interaction.
func (h *Handle) Interact(ctx context.Context, step string) error {
	return h.request(command{ctx: ctx, kind: "interact", handle: h, step: step}).err
}

// Leave abandons an unfinished mission or releases a terminal result for cleanup.
func (h *Handle) Leave(ctx context.Context) error {
	return h.request(command{ctx: ctx, kind: "leave", handle: h}).err
}

// Detach stops motion and starts reconnect grace only if this lease is still current.
func (h *Handle) Detach(ctx context.Context) {
	_ = h.request(command{ctx: ctx, kind: "detach", handle: h}).err
}

func (h *Handle) request(cmd command) result {
	if h.group != nil {
		return h.group.request(cmd)
	}
	if h.partner != nil {
		return h.partner.request(cmd)
	}
	return h.instance.request(cmd)
}

// Revive requests a proximity-checked revival of the other participant.
func (h *Handle) Revive(ctx context.Context) error {
	return h.request(command{ctx: ctx, kind: "revive", handle: h}).err
}

// Ping places an expiring marker at the sender's server-owned position.
func (h *Handle) Ping(ctx context.Context) error {
	return h.request(command{ctx: ctx, kind: "ping", handle: h}).err
}
func phaseAllowed(d Definition, phase string) bool { return slices.Contains(d.TimeOfDay, phase) }
