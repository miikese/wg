package world

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/project-mission/project-mission/server/internal/houses"
	"github.com/project-mission/project-mission/server/internal/locomotion"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

const maxHouseVisitors = 8
const invitationTTL = 5 * time.Minute

// House errors distinguish proximity, ownership, and capacity rejections.
var (
	ErrHouse            = errors.New("house unavailable")
	ErrProximity        = errors.New("interaction out of range")
	ErrInvitation       = errors.New("house invitation required")
	ErrOwner            = errors.New("only the home owner can do that")
	ErrVisitors         = errors.New("house visitor limit reached")
	ErrWardrobeLocation = errors.New("use a house mirror or clothing store")
)

type homeInstance struct {
	owner   string
	layout  houses.Layout
	invites map[string]time.Time
}

func (w *World) validateHouses() error {
	if len(w.houses.Layouts) == 0 {
		return ErrHouse
	}
	if _, ok := w.houses.Layouts[w.houses.Starter]; !ok {
		return ErrHouse
	}
	for id, l := range w.houses.Layouts {
		z := w.zones[l.ZoneID]
		if id != l.ID || l.Validate() != nil || z == nil || !z.cfg.contains(l.Door.Position) {
			return ErrHouse
		}
		if z.collision == nil {
			z.collision = NewCollisionGrid(z.cfg.Colliders, radiusFor(z.cfg), z.cfg.CollisionCellSize)
		}
		if !z.collision.Clear(l.Door.Position, l.Door.Radius) {
			return ErrHouse
		}
	}
	return nil
}

// HouseAction submits an authenticated interaction to the simulation owner.
func (w *World) HouseAction(ctx context.Context, s *Subscription, action, homeID, targetID string) error {
	return w.request(command{ctx: ctx, kind: action, sub: s, homeID: homeID, targetID: targetID}).err
}

// WardrobeAllowed authorizes a request at its admission time using live membership and position.
func (w *World) WardrobeAllowed(ctx context.Context, s *Subscription) error {
	return w.request(command{ctx: ctx, kind: "wardrobe_location", sub: s}).err
}
func interiorID(homeID string) string { return "house:" + homeID }
func (w *World) publicOccupancy(zoneID string) int {
	n := len(w.zones[zoneID].players)
	for _, s := range w.active {
		if s.returnZone == zoneID {
			n++
		}
	}
	return n
}
func (w *World) applyHouse(cmd command, now time.Time) result {
	s := cmd.sub
	if s == nil || w.active[s.character] != s {
		return result{err: ErrClosed}
	}
	p := w.zones[s.zone].players[s.character]
	switch cmd.kind {
	case "wardrobe_location":
		if strings.HasPrefix(s.zone, "house:") {
			home := w.homes[strings.TrimPrefix(s.zone, "house:")]
			if home != nil && home.layout.Mirror.Contains(p.entity.Position) {
				return result{}
			}
		} else {
			for _, store := range w.zones[s.zone].cfg.ClothingStores {
				if store.Contains(p.entity.Position) {
					return result{}
				}
			}
		}
		return result{err: ErrWardrobeLocation}
	case "enter_house":
		h := w.homes[cmd.homeID]
		if h == nil {
			return result{err: ErrHouse}
		}
		if s.returnZone != "" {
			return result{err: ErrHouse}
		}
		if s.zone != h.layout.ZoneID || !h.layout.Door.Contains(p.entity.Position) {
			return result{err: ErrProximity}
		}
		if s.character != h.owner {
			if until, ok := h.invites[s.character]; !ok || !now.Before(until) {
				delete(h.invites, s.character)
				return result{err: ErrInvitation}
			}
			if w.visitorCount(cmd.homeID) >= maxHouseVisitors {
				return result{err: ErrVisitors}
			}
		}
		zoneID := interiorID(cmd.homeID)
		if w.zones[zoneID] == nil {
			cfg := w.zones[h.layout.ZoneID].cfg
			cfg.ID = zoneID
			cfg.Bounds = Bounds{Min: h.layout.Min, Max: h.layout.Max}
			cfg.Spawn = h.layout.Spawn
			cfg.Speed = h.layout.Speed
			cfg.MaxPlayers = maxHouseVisitors + 1
			cfg.ClothingStores = nil
			cfg.Colliders = nil
			cfg.Buildings = nil
			cfg.BuildingIDs = nil
			cfg.Roads = nil
			cfg.InteractionPoints = nil
			w.zones[zoneID] = &zone{cfg: cfg, players: make(map[string]*player)}
		}
		s.returnZone, s.returnPosition = s.zone, p.entity.Position
		delete(h.invites, s.character)
		w.transfer(p, zoneID, h.layout.Spawn, "entered", cmd.homeID, now)
		return result{}
	case "exit_house":
		if s.returnZone == "" {
			return result{err: ErrHouse}
		}
		h := w.homes[strings.TrimPrefix(s.zone, "house:")]
		if h == nil {
			return result{err: ErrHouse}
		}
		if !h.layout.Exit.Contains(p.entity.Position) {
			return result{err: ErrProximity}
		}
		w.returnOutside(p, "exited", now)
		return result{}
	case "invite_house", "kick_house":
		h := w.homes[s.homeID]
		if h == nil || h.owner != s.character {
			return result{err: ErrOwner}
		}
		target := w.active[cmd.targetID]
		if target == nil || target == s {
			return result{err: ErrHouse}
		}
		if cmd.kind == "invite_house" {
			// Bound the invitation map even if invited players never enter.
			for id, until := range h.invites {
				if !now.Before(until) {
					delete(h.invites, id)
				}
			}
			if len(h.invites) >= maxHouseVisitors {
				if _, ok := h.invites[target.character]; !ok {
					return result{err: ErrVisitors}
				}
			}
			if target.zone == interiorID(s.homeID) {
				return result{err: ErrHouse}
			}
			h.invites[target.character] = now.Add(invitationTTL)
			w.houseMessage(target, "invited", s.homeID)
			w.houseAck(s, "invite_sent", s.homeID, target.character)
		} else {
			if target.zone != interiorID(s.homeID) {
				return result{err: ErrOwner}
			}
			delete(h.invites, target.character)
			w.returnOutside(w.zones[target.zone].players[target.character], "kicked", now)
			w.houseAck(s, "kick_sent", s.homeID, target.character)
		}
		return result{}
	}
	return result{err: ErrInput}
}
func (w *World) visitorCount(homeID string) int {
	h := w.homes[homeID]
	z := w.zones[interiorID(homeID)]
	if h == nil || z == nil {
		return 0
	}
	n := len(z.players)
	if z.players[h.owner] != nil {
		n--
	}
	return n
}
func (w *World) houseState(homeID string) *protocol.HouseState {
	h := w.homes[homeID]
	if h == nil {
		return nil
	}
	raw, _ := json.Marshal(h.layout) // Validated finite layout content always encodes.
	state := &protocol.HouseState{HomeID: homeID, OwnerID: h.owner, LayoutID: h.layout.ID, Layout: raw}
	if z := w.zones[interiorID(homeID)]; z != nil {
		for id := range z.players {
			if id != h.owner {
				state.Visitors = append(state.Visitors, id)
			}
		}
	}
	sort.Strings(state.Visitors)
	return state
}
func (w *World) houseMessage(s *Subscription, action, homeID string) {
	w.send(s, protocol.ServerMessage{Version: protocol.Version, Type: "house", Action: action, House: w.houseState(homeID), Tick: w.tick})
}
func (w *World) houseAck(s *Subscription, action, homeID, target string) {
	w.send(s, protocol.ServerMessage{Version: protocol.Version, Type: "house", Action: action, House: w.houseState(homeID), TargetID: target, Tick: w.tick})
}
func (w *World) snapshot(p *player, now time.Time) {
	z := w.zones[p.sub.zone]
	g := newGrid(z.cfg.CellSize)
	for _, other := range z.players {
		g.add(other)
	}
	entities := g.nearby(p.entity.Position, z.cfg.InterestRadius)
	clear(p.visible)
	clear(p.nextVisible)
	for _, entity := range entities {
		p.visible[entity.ID] = entity
	}
	position := p.entity.Position
	flight := p.entity.Flight
	movement := p.entity.Movement
	w.send(p.sub, protocol.ServerMessage{Surfaces: z.surfaceSnapshot(), SelfMovement: &movement, SelfFlight: &flight, Match: z.matchSnapshot(now), Version: protocol.Version, Type: "snapshot", ZoneID: p.sub.zone, SelfID: p.sub.character, SnapshotHz: z.cfg.SnapshotHz, Tick: w.tick, LastSeq: p.seq, Entities: entities, SelfPosition: &position})
	clock := w.clock.At(now)
	w.send(p.sub, protocol.ServerMessage{Version: protocol.Version, Type: "world_time", Tick: w.tick, Time: &clock})
}
func (w *World) transfer(p *player, zoneID string, position protocol.Vector, action, homeID string, now time.Time) {
	w.clearSeat(p.sub)
	old := p.sub.zone
	delete(w.zones[old].players, p.sub.character)
	w.matchDepart(w.zones[old], p.sub.character, now)
	p.sub.zone = zoneID
	p.entity.Position = position
	p.entity.Flight = locomotion.Flight{}
	p.entity.Pose = nil
	// Portals cancel momentum but cannot refund stamina or reset action cooldowns.
	movement := p.entity.Movement
	movement.Traversal = locomotion.TraversalState{}
	movement.Ledge = locomotion.LedgeState{}
	movement.Mode, movement.Velocity, movement.Remaining, movement.CrouchHeld = "idle", locomotion.Vector{}, 0, false
	p.entity.Movement = movement
	p.movement = nil
	p.jumpHeld = false
	p.move = protocol.Vector{}
	p.inputAt = time.Time{}
	w.zones[zoneID].players[p.sub.character] = p
	// Frames for the previous membership cannot follow the new snapshot.
drainFrames:
	for {
		select {
		case <-p.sub.messages:
		default:
			break drainFrames
		}
	}
	w.houseMessage(p.sub, action, homeID)
	w.snapshot(p, now)
	w.reclaimInterior(old)
}
func (w *World) returnOutside(p *player, action string, now time.Time) {
	homeID := strings.TrimPrefix(p.sub.zone, "house:")
	zoneID, position := p.sub.returnZone, p.sub.returnPosition
	p.sub.returnZone = ""
	p.sub.returnPosition = protocol.Vector{}
	w.transfer(p, zoneID, position, action, homeID, now)
}
func (w *World) reclaimInterior(zoneID string) {
	if strings.HasPrefix(zoneID, "house:") {
		if z := w.zones[zoneID]; z != nil && len(z.players) == 0 {
			delete(w.zones, zoneID)
		}
	}
}
func (w *World) cleanupHome(s *Subscription) {
	for _, h := range w.homes {
		delete(h.invites, s.character)
	}
	h := w.homes[s.homeID]
	if h == nil || h.owner != s.character {
		return
	}
	// Remove the owner first, then force-return remaining guests before deleting home metadata.
	if z := w.zones[interiorID(s.homeID)]; z != nil {
		for _, guest := range z.players {
			w.returnOutside(guest, "owner_left", time.Now())
		}
	}
	delete(w.homes, s.homeID)
}
