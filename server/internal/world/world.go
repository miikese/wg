package world

import (
	"context"
	"errors"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/project-mission/project-mission/server/internal/combat"
	"github.com/project-mission/project-mission/server/internal/houses"
	"github.com/project-mission/project-mission/server/internal/locomotion"
	"github.com/project-mission/project-mission/server/internal/protocol"
	"github.com/project-mission/project-mission/server/internal/skills"
)

// TickInterval is the authoritative 20 Hz simulation step.
const TickInterval = 50 * time.Millisecond
const inputLease = 250 * time.Millisecond

// ErrClosed indicates a stopped world; other errors describe rejected client actions.
var (
	ErrClosed       = errors.New("world closed")
	ErrZone         = errors.New("unknown zone")
	ErrJoined       = errors.New("character already joined")
	ErrCapacity     = errors.New("zone full")
	ErrSequence     = errors.New("sequence must increase")
	ErrInput        = errors.New("invalid movement")
	ErrSeatOccupied = errors.New("seat is already occupied")
)

// Character is obtained from trusted account storage, never a client message.
type Character struct {
	HomeID, HomeLayout string
	ID, Name           string
	AppearanceVersion  uint64
	Appearance         protocol.Appearance
}

// Subscription is one zone membership; the world owns and closes its output queue.
type Subscription struct {
	messages       chan protocol.ServerMessage
	character      string
	zone           string
	homeID         string
	returnZone     string
	returnPosition protocol.Vector
}

// Messages delivers ordered world updates. Closure requires disconnecting the client.
func (s *Subscription) Messages() <-chan protocol.ServerMessage { return s.messages }

type player struct {
	respawnAt      time.Time
	movement       *locomotion.Intent
	training       *combat.Session
	jumpHeld       bool
	seatID         string
	entity         protocol.Entity
	sub            *Subscription
	move           protocol.Vector
	seq            uint64
	inputAt        time.Time
	visible        map[string]protocol.Entity
	nextVisible    map[string]protocol.Entity
	progression    *skills.Progression // authoritative skill effects; nil = identity
}
type zone struct {
	surfaces    map[string]combat.Destruction
	seatTargets map[string]seatTarget
	occupants   map[string]string
	match       *matchState
	cfg         ZoneConfig
	collision   *CollisionGrid
	players     map[string]*player
}
type result struct {
	audience *ChatAudience
	sub      *Subscription
	view     *View
	err      error
}
type command struct {
	aim               *protocol.AimAngles
	movement          *locomotion.Intent
	combat            combat.Intent
	jump              bool
	ctx               context.Context
	homeID, targetID  string
	kind              string
	character         Character
	progression       *skills.Progression
	zone              string
	sub               *Subscription
	move              protocol.Vector
	seq               uint64
	appearance        protocol.Appearance
	appearanceVersion uint64
	reply             chan result
}

// World serializes membership, movement, and interest in a single simulation goroutine.
type World struct {
	deathLocks          map[string]time.Time
	observeTick         func(time.Duration, int)
	houses              houses.Content
	homes               map[string]*homeInstance
	commands            chan command
	done                chan struct{}
	cancel              context.CancelFunc
	zones               map[string]*zone
	active              map[string]*Subscription
	clock               *Clock
	tick                uint64
	lastTick, lastClock time.Time
	skillTree *skills.Tree // catalog required to resolve progression effects; nil disables
}

// Start validates content and starts the cancellable world loop.
func Start(ctx context.Context, c Content, clock *Clock, houseContent ...houses.Content) (*World, error) {
	return StartObserved(ctx, c, clock, nil, houseContent...)
}

// StartObserved observes tick work/population without exposing private entities.
// The observer is immutable after startup and runs on the simulation owner.
func StartObserved(ctx context.Context, c Content, clock *Clock, observe func(time.Duration, int), houseContent ...houses.Content) (*World, error) {
	return startObserved(ctx, c, clock, observe, nil, houseContent...)
}

// StartObservedWithSkills is StartObserved plus the skill catalog used to
// resolve authoritative stat effects from each join's progression. tree may be
// nil (identity: content-base stats, no effects).
func StartObservedWithSkills(ctx context.Context, c Content, clock *Clock, observe func(time.Duration, int), tree *skills.Tree, houseContent ...houses.Content) (*World, error) {
	return startObserved(ctx, c, clock, observe, tree, houseContent...)
}

func startObserved(ctx context.Context, c Content, clock *Clock, observe func(time.Duration, int), tree *skills.Tree, houseContent ...houses.Content) (*World, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if clock == nil {
		return nil, ErrInput
	}
	runCtx, cancel := context.WithCancel(ctx)
	now := time.Now()
	w := &World{observeTick: observe, commands: make(chan command, 256), done: make(chan struct{}), cancel: cancel, zones: make(map[string]*zone), active: make(map[string]*Subscription), clock: clock, lastTick: now, lastClock: now, skillTree: tree}
	for _, cfg := range c.Zones {
		w.zones[cfg.ID] = &zone{cfg: cfg, collision: NewCollisionGrid(cfg.Colliders, radiusFor(cfg), cfg.CollisionCellSize), players: make(map[string]*player)}
	}
	if len(houseContent) > 0 {
		w.houses = houseContent[0]
		if err := w.validateHouses(); err != nil {
			cancel()
			return nil, err
		}
		w.homes = make(map[string]*homeInstance)
	}
	go w.run(runCtx)
	return w, nil
}

// maxHealthFor applies the additive max-health skill effect when present.
func (w *World) maxHealthFor(p *player, base int) int {
	if w.skillTree == nil || p == nil || p.progression == nil {
		return base
	}
	added := int(w.skillTree.EffectValue(skills.EffectMaxHealth, p.progression))
	if added < 0 {
		return base
	}
	return base + added
}

// spreadFactor returns the aim-spread multiplier from skill effects, or 1.
func (w *World) spreadFactor(p *player) float64 {
	if w.skillTree == nil || p == nil || p.progression == nil {
		return 1
	}
	f := w.skillTree.EffectValue(skills.EffectAimSpread, p.progression)
	if f <= 0 || f > 1 {
		return 1
	}
	return f
}

// Done closes after all memberships are removed and the world loop exits.
func (w *World) Done() <-chan struct{} { return w.done }

// Close stops the world and waits for its goroutine.
func (w *World) Close() { w.cancel(); <-w.done }

func (w *World) request(cmd command) result {
	cmd.reply = make(chan result, 1)
	select {
	case <-cmd.ctx.Done():
		return result{err: cmd.ctx.Err()}
	case <-w.done:
		return result{err: ErrClosed}
	case w.commands <- cmd:
	}
	// Once enqueued, wait for ownership transfer. A cancelled join cannot leak a membership.
	select {
	case reply := <-cmd.reply:
		return reply
	case <-w.done:
		return result{err: ErrClosed}
	}
}

// Join creates a membership with an immediate interest-filtered snapshot and clock.
func (w *World) Join(ctx context.Context, c Character, zoneID string) (*Subscription, error) {
	r := w.request(command{ctx: ctx, kind: "join", character: c, zone: zoneID})
	return r.sub, r.err
}

// JoinWithSkills joins a zone with a pre-resolved authoritative skill
// progression. prog may be nil (identity: content-base stats).
func (w *World) JoinWithSkills(ctx context.Context, c Character, prog *skills.Progression, zoneID string) (*Subscription, error) {
	r := w.request(command{ctx: ctx, kind: "join", character: c, progression: prog, zone: zoneID})
	return r.sub, r.err
}

// Input replaces direction and optional jump intent; more messages never increase movement per tick.
func (w *World) Input(ctx context.Context, s *Subscription, move protocol.Vector, seq uint64, jump ...bool) error {
	return w.request(command{ctx: ctx, kind: "input", sub: s, move: move, seq: seq, jump: len(jump) > 0 && jump[0]}).err
}

// InputMovement adds validated stance requests without changing the legacy Input API.
func (w *World) InputMovement(ctx context.Context, s *Subscription, move protocol.Vector, seq uint64, jump bool, movement *locomotion.Intent) error {
	return w.request(command{ctx: ctx, kind: "input", sub: s, move: move, seq: seq, jump: jump, movement: movement}).err
}

// InputView adds bounded camera angles while retaining all existing movement APIs.
func (w *World) InputView(ctx context.Context, sub *Subscription, move protocol.Vector, seq uint64, jump bool, movement *locomotion.Intent, view *protocol.AimAngles) error {
	return w.request(command{ctx: ctx, kind: "input", sub: sub, move: move, seq: seq, jump: jump, movement: movement, aim: view}).err
}

// Leave removes exactly this membership, allowing a later rejoin.
func (w *World) Leave(ctx context.Context, s *Subscription) error {
	return w.request(command{ctx: ctx, kind: "leave", sub: s}).err
}

// SetAppearance publishes a committed, server-validated wardrobe to the active membership.
func (w *World) SetAppearance(ctx context.Context, s *Subscription, appearance protocol.Appearance, version uint64) error {
	return w.request(command{ctx: ctx, kind: "appearance", sub: s, appearance: appearance, appearanceVersion: version}).err
}

func (w *World) run(ctx context.Context) {
	defer close(w.done)
	defer func() {
		for _, s := range w.active {
			w.remove(s)
		}
	}()
	ticker := time.NewTicker(TickInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case cmd := <-w.commands:
			cmd.reply <- w.apply(cmd, time.Now())
		case <-ticker.C:
			start := time.Now()
			w.step(time.Now())
			if w.observeTick != nil {
				w.observeTick(time.Since(start), len(w.active))
			}
		}
	}
}

func (w *World) apply(cmd command, now time.Time) result {
	if err := cmd.ctx.Err(); err != nil {
		return result{err: err}
	}
	switch cmd.kind {
	case "chat_audience":
		if cmd.sub == nil || w.active[cmd.sub.character] != cmd.sub {
			return result{err: ErrClosed}
		}
		audience := &ChatAudience{ZoneID: cmd.sub.zone, Characters: []string{}}
		for id := range w.zones[cmd.sub.zone].players {
			audience.Characters = append(audience.Characters, id)
		}
		return result{audience: audience}
	case "view":
		return result{view: w.view(now)}
	case "join":
		z, ok := w.zones[cmd.zone]
		if !ok || strings.HasPrefix(cmd.zone, "house:") {
			return result{err: ErrZone}
		}
		z.ensureMatch()
		if cmd.character.ID == "" || cmd.character.Name == "" {
			return result{err: ErrInput}
		}
		if w.active[cmd.character.ID] != nil {
			return result{err: ErrJoined}
		}
		if w.publicOccupancy(cmd.zone) >= z.cfg.MaxPlayers {
			return result{err: ErrCapacity}
		}
		if cmd.character.HomeID != "" {
			if _, ok := w.houses.Layouts[cmd.character.HomeLayout]; !ok || w.homes == nil {
				return result{err: ErrHouse}
			}
			if existing := w.homes[cmd.character.HomeID]; existing != nil {
				return result{err: ErrJoined}
			}
		}
		s := &Subscription{homeID: cmd.character.HomeID, messages: make(chan protocol.ServerMessage, 64), character: cmd.character.ID, zone: cmd.zone}
		p := &player{entity: protocol.Entity{ID: cmd.character.ID, Name: cmd.character.Name, Position: z.cfg.Spawn, Movement: locomotion.NewState(z.cfg.Movement)}, sub: s, visible: make(map[string]protocol.Entity), nextVisible: make(map[string]protocol.Entity), progression: cmd.progression}
		if cmd.character.AppearanceVersion > 0 {
			appearance := cmd.character.Appearance
			p.entity.Appearance, p.entity.AppearanceVersion = &appearance, cmd.character.AppearanceVersion
		}
		z.players[s.character] = p
		w.active[s.character] = s
		if s.homeID != "" {
			w.homes[s.homeID] = &homeInstance{owner: s.character, layout: w.houses.Layouts[cmd.character.HomeLayout], invites: make(map[string]time.Time)}
		}
		w.snapshot(p, now)
		if s.homeID != "" {
			w.houseMessage(s, "home", s.homeID)
		}
		return result{sub: s}
	case "enter_house", "exit_house", "invite_house", "kick_house", "wardrobe_location":
		return w.applyHouse(cmd, now)
	case "furniture_interact", "furniture_stand":
		return w.applyFurniture(cmd, now)
	case "appearance":
		if cmd.sub == nil {
			return result{err: ErrInput}
		}
		active := w.active[cmd.sub.character]
		if active == nil {
			return result{}
		}
		// A committed update follows its character across a concurrent leave/rejoin.
		// The subscription supplies trusted identity; the persisted version prevents stale writes.
		p := w.zones[active.zone].players[active.character]
		if cmd.appearanceVersion > p.entity.AppearanceVersion {
			appearance := cmd.appearance
			p.entity.Appearance, p.entity.AppearanceVersion = &appearance, cmd.appearanceVersion
		}
		return result{}
	case "combat":
		return w.applyCombat(cmd, now)
	case "traverse":
		return w.applyTraverse(cmd)
	case "input":
		if cmd.sub == nil || w.active[cmd.sub.character] != cmd.sub {
			return result{err: ErrClosed}
		}
		if cmd.aim != nil && !cmd.aim.Valid() {
			return result{err: ErrInput}
		}
		if !cmd.move.ValidDirection() || cmd.movement != nil && (!cmd.movement.Valid() || w.zones[cmd.sub.zone].cfg.Movement == nil) {
			return result{err: ErrInput}
		}
		p := w.zones[cmd.sub.zone].players[cmd.sub.character]
		if p.entity.Health.Dead {
			return result{err: ErrInput}
		}
		if p.entity.Movement.Ledge.ID != "" {
			if cmd.seq <= p.seq {
				return result{err: ErrSequence}
			}
			p.seq = cmd.seq
			p.inputAt = now
			z := w.zones[cmd.sub.zone]
			if cmd.movement != nil && cmd.movement.Stance == "crouch" {
				z.dropLedge(p)
			} else if cmd.jump && !p.jumpHeld {
				if err := z.climbLedge(p); err != nil {
					return result{err: err}
				}
			}
			p.jumpHeld = cmd.jump
			return result{}
		}
		if p.entity.Movement.Traversal.RouteID != "" {
			if cmd.seq <= p.seq {
				return result{err: ErrSequence}
			}
			p.seq = cmd.seq
			return result{}
		}
		if cmd.seq <= p.seq {
			return result{err: ErrSequence}
		}
		if cmd.move.X != 0 || cmd.move.Z != 0 || cmd.jump {
			w.clearSeat(cmd.sub)
		}
		if cmd.jump && !p.jumpHeld && p.entity.Movement.Traversal.RouteID == "" {
			p.entity.Flight = w.zones[cmd.sub.zone].cfg.Jump.Launch(p.entity.Flight)
		}
		if cmd.aim != nil {
			p.entity.Aim = *cmd.aim
		}
		p.entity.Handling.Aim = cmd.movement != nil && cmd.movement.Aim
		p.movement = locomotion.MergeIntent(p.movement, cmd.movement)
		p.jumpHeld = cmd.jump
		p.move, p.seq, p.inputAt = cmd.move, cmd.seq, now
		return result{}
	case "leave":
		w.removeAt(cmd.sub, now)
		return result{}
	default:
		return result{err: ErrInput}
	}
}

func (w *World) remove(s *Subscription) {
	w.removeAt(s, time.Time{})
}

// removeAt drops a subscription; a zero now skips the match scoreboard refresh timing.
func (w *World) removeAt(s *Subscription, now time.Time) {
	if s == nil || w.active[s.character] != s {
		return
	}
	w.clearSeat(s)
	z := w.zones[s.zone]
	p := z.players[s.character]
	p.entity.Movement.Traversal = locomotion.TraversalState{}
	p.entity.Pose = nil
	delete(z.players, s.character)
	if !now.IsZero() {
		w.matchDepart(z, s.character, now)
	} else if z.match != nil {
		if row := z.match.players[s.character]; row != nil {
			row.deployed = false
		}
	}
	delete(w.active, s.character)
	close(s.messages)
	w.cleanupHome(s)
	w.reclaimInterior(s.zone)
}

func (w *World) step(now time.Time) {
	for id, until := range w.deathLocks {
		if !now.Before(until) {
			delete(w.deathLocks, id)
		}
	}
	w.tick++
	for _, z := range w.zones {
		w.advanceMatch(z, now)
		var g *grid
		publicationStep := uint64(20 / z.cfg.SnapshotHz) //nolint:gosec // Validated content limits this divisor to 1–20.
		if w.tick%publicationStep == 0 {
			g = newGrid(z.cfg.CellSize)
		}
		if z.collision == nil {
			z.collision = NewCollisionGrid(z.cfg.Colliders, radiusFor(z.cfg), z.cfg.CollisionCellSize)
		}
		for _, p := range z.players {
			if p.entity.Movement.Traversal.RouteID != "" {
				g = newGrid(z.cfg.CellSize)
				break
			}
		}
		for _, p := range z.players {
			w.advanceLife(z, p, now)
			if p.training != nil && z.cfg.Training != nil {
				if state, completed := p.training.FinishReload(z.cfg.Training, now); completed {
					p.entity.Handling.ReloadUntil = 0
					w.send(p.sub, protocol.ServerMessage{Version: protocol.Version, Type: "combat", Combat: &state})
				}
			}
			lease := !p.entity.Health.Dead && p.seatID == "" && now.Sub(p.inputAt) <= inputLease
			if z.advanceHang(p) {
				if g == nil {
					g = newGrid(z.cfg.CellSize)
				}
			}
			traversing := z.advanceTraversal(p) || p.entity.Movement.Ledge.ID != ""
			if !traversing {
				p.entity.Flight.Ground = z.cfg.groundAt(p.entity.Position, p.entity.Flight.Height)
				p.entity.Flight = z.cfg.Jump.Advance(p.entity.Flight, TickInterval.Seconds())
				p.entity.Movement = z.cfg.Movement.Advance(p.entity.Movement, locomotion.Vector{X: p.move.X, Z: p.move.Z}, p.movement, z.cfg.Speed, TickInterval.Seconds(), p.entity.Flight.Height == p.entity.Flight.Ground && p.entity.Flight.Velocity == 0, lease)
				if p.movement != nil {
					p.movement.Dodge = nil
				}
				velocity := p.entity.Movement.Velocity
				if velocity.X != 0 || velocity.Z != 0 {
					p.entity.Yaw = math.Atan2(-velocity.X, -velocity.Z)
				}
				if lease && p.movement != nil && (p.movement.Aim || p.movement.Fire) || p.entity.Handling.FireUntil > now.UnixMilli() {
					p.entity.Yaw = p.entity.Aim.Yaw
				}
				oldPosition := p.entity.Position
				magnitude := math.Hypot(velocity.X, velocity.Z)
				direction := protocol.Vector{}
				if magnitude > 0 {
					direction = protocol.Vector{X: velocity.X / magnitude, Z: velocity.Z / magnitude}
				}
				p.entity.Position = z.movementGrid(p.entity.Flight.Height).Move(oldPosition, direction, magnitude*TickInterval.Seconds(), z.cfg.Bounds)
				// Project velocity onto actual displacement, so a wall cannot store momentum.
				p.entity.Movement.Velocity = locomotion.Vector{X: (p.entity.Position.X - oldPosition.X) / TickInterval.Seconds(), Z: (p.entity.Position.Z - oldPosition.Z) / TickInterval.Seconds()}

			}

			z.tryGrip(p)
			if p.entity.Movement.Ledge.ID != "" && g == nil {
				g = newGrid(z.cfg.CellSize)
			}
			if g != nil {
				p.entity = p.entity.WithCachedJSON()
				g.add(p)
			}
		}
		if g == nil {
			continue
		}
		for _, p := range z.players {
			position := p.entity.Position
			flight := p.entity.Flight
			movement := p.entity.Movement
			msg := protocol.ServerMessage{SelfMovement: &movement, SelfFlight: &flight, Version: protocol.Version, Type: "delta", ZoneID: z.cfg.ID, Tick: w.tick, LastSeq: p.seq, SelfPosition: &position}
			visible := p.nextVisible
			clear(visible)
			g.visit(p.entity.Position, z.cfg.InterestRadius, func(entity protocol.Entity) {
				visible[entity.ID] = entity
				if old, ok := p.visible[entity.ID]; !ok {
					msg.Added = append(msg.Added, entity)
				} else if old.ID != entity.ID || old.Name != entity.Name || old.Position != entity.Position || old.Yaw != entity.Yaw || old.Aim != entity.Aim || old.Health != entity.Health || old.Handling != entity.Handling || old.Flight != entity.Flight || old.Movement != entity.Movement || old.Pose != entity.Pose || !protocol.SameEquipment(old.Equipment, entity.Equipment) || old.AppearanceVersion != entity.AppearanceVersion {
					if msg.Updated == nil {
						msg.Updated = make([]protocol.Entity, 0, len(p.visible))
					}
					if old.AppearanceVersion == entity.AppearanceVersion {
						entity = entity.WithoutAppearance()
					}
					msg.Updated = append(msg.Updated, entity)
				}
			})
			for id := range p.visible {
				if _, ok := visible[id]; !ok {
					msg.Removed = append(msg.Removed, id)
				}
			}
			sort.Strings(msg.Removed)
			p.nextVisible, p.visible = p.visible, visible
			w.send(p.sub, msg)
		}
	}
	clock := w.clock.At(now)
	for _, event := range w.clock.Events(w.lastTick, now) {
		w.broadcast(protocol.ServerMessage{Version: protocol.Version, Type: "time_event", Tick: w.tick, Time: &clock, Event: event})
	}
	if now.Sub(w.lastClock) >= 5*time.Second {
		w.broadcast(protocol.ServerMessage{Version: protocol.Version, Type: "world_time", Tick: w.tick, Time: &clock})
		w.lastClock = now
	}
	w.lastTick = now
}

func (w *World) send(s *Subscription, msg protocol.ServerMessage) {
	if w.active[s.character] != s {
		return
	}
	select {
	case s.messages <- msg:
	default:
		w.remove(s)
	}
}
func (w *World) broadcast(msg protocol.ServerMessage) {
	for _, s := range w.active {
		w.send(s, msg)
	}
}
