package missions

import (
	"context"
	"time"
)

type waitingPartner struct {
	instance  *partnerInstance
	target    string
	character string
	joining   bool
	expires   int64
}

// StartPartner queues for another human or sends a targeted invitation by character ID.
func (m *Manager) StartPartner(ctx context.Context, player, character, id, target string) (*Handle, error) {
	m.mu.Lock()
	if m.ctx.Err() != nil {
		m.mu.Unlock()
		return nil, ErrUnavailable
	}
	if m.active(player) {
		m.mu.Unlock()
		return nil, ErrActive
	}
	board, _, err := m.Board(ctx, player, character)
	if err != nil {
		m.mu.Unlock()
		return nil, err
	}
	var d *Definition
	for n := range board {
		if board[n].ID == id && board[n].Partner != nil {
			d = &board[n]
			break
		}
	}
	if d == nil {
		m.mu.Unlock()
		return nil, ErrUnavailable
	}
	if target != "" {
		var exists bool
		if err = m.service.db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM characters WHERE id::text=$1 AND id::text<>$2)", target, character).Scan(&exists); err != nil || !exists {
			m.mu.Unlock()
			return nil, ErrUnavailable
		}
	} else {
		for n, w := range m.waiting {
			if !w.joining && w.target == "" && w.instance.definition.ID == id {
				m.waiting[n].joining = true
				m.partners[player] = w.instance
				m.mu.Unlock()
				return m.joinPartner(ctx, w.instance, player, character)
			}
		}
	}
	if m.instanceCount() >= m.limit {
		m.mu.Unlock()
		return nil, ErrUnavailable
	}
	team, run, err := m.service.createTeam(ctx, player, character, *d)
	if err != nil {
		m.mu.Unlock()
		return nil, err
	}
	i := newPartnerInstance(m, team, *d)
	h := i.addInitial(player, character, run)
	m.partners[player] = i
	m.waiting = append(m.waiting, waitingPartner{instance: i, target: target, character: character, expires: i.phaseAt.Add(time.Duration(d.Partner.MatchWaitMS) * time.Millisecond).UnixMilli()})
	m.wg.Add(1)
	m.mu.Unlock()
	go func() { //nolint:contextcheck // Team lifetime belongs to the gateway, independent of either socket.
		defer m.wg.Done()
		i.run()
		i.release()
	}()
	return h, nil
}

// AcceptPartner consumes only the invitation addressed to this authenticated character.
func (m *Manager) AcceptPartner(ctx context.Context, player, character, inviter string) (*Handle, error) {
	m.mu.Lock()
	if m.ctx.Err() != nil {
		m.mu.Unlock()
		return nil, ErrUnavailable
	}
	if m.active(player) {
		m.mu.Unlock()
		return nil, ErrActive
	}
	for n, w := range m.waiting {
		if !w.joining && w.target == character && w.character == inviter {
			board, _, err := m.Board(ctx, player, character)
			if err != nil {
				m.mu.Unlock()
				return nil, err
			}
			allowed := false
			for _, d := range board {
				if d.ID == w.instance.definition.ID {
					allowed = true
				}
			}
			if !allowed {
				m.mu.Unlock()
				return nil, ErrUnavailable
			}
			m.waiting[n].joining = true
			m.partners[player] = w.instance
			m.mu.Unlock()
			return m.joinPartner(ctx, w.instance, player, character)
		}
	}
	m.mu.Unlock()
	return nil, ErrNotFound
}
func (m *Manager) joinPartner(ctx context.Context, i *partnerInstance, player, character string) (*Handle, error) {
	r := i.request(command{ctx: ctx, kind: "join", player: player, character: character})
	if r.err != nil {
		m.mu.Lock()
		if m.partners[player] == i {
			delete(m.partners, player)
		}
		for n := range m.waiting {
			if m.waiting[n].instance == i {
				m.waiting[n].joining = false
			}
		}
		m.mu.Unlock()
	}
	return r.handle, r.err
}

// instanceCount is called only with the registry lock held.
func (m *Manager) instanceCount() int {
	seen := map[*partnerInstance]bool{}
	for _, i := range m.partners {
		seen[i] = true
	}
	groups := map[*groupInstance]bool{}
	for _, i := range m.groups {
		groups[i] = true
	}
	return len(m.instances) + len(seen) + len(groups)
}
func (i *partnerInstance) unqueue() {
	m := i.manager
	m.mu.Lock()
	defer m.mu.Unlock()
	for n := len(m.waiting) - 1; n >= 0; n-- {
		if m.waiting[n].instance == i {
			m.waiting = append(m.waiting[:n], m.waiting[n+1:]...)
		}
	}
}
func (i *partnerInstance) release() {
	m := i.manager
	m.mu.Lock()
	defer m.mu.Unlock()
	for p, v := range m.partners {
		if v == i {
			delete(m.partners, p)
		}
	}
	for n := len(m.waiting) - 1; n >= 0; n-- {
		if m.waiting[n].instance == i {
			m.waiting = append(m.waiting[:n], m.waiting[n+1:]...)
		}
	}
}
func (i *partnerInstance) admitNow(ctx context.Context, now time.Time) error {
	if !phaseAllowed(i.definition, i.manager.clock.At(now).Phase) {
		return ErrUnavailable
	}
	for _, p := range i.members {
		if p.NPC {
			continue
		}
		level, err := i.manager.service.level(ctx, p.player, p.CharacterID)
		if err != nil {
			return err
		}
		if level < i.definition.MinLevel {
			return ErrUnavailable
		}
	}
	return nil
}

// Invitation is visible only on its recipient's authenticated mission board.
type Invitation struct {
	MissionID     string `json:"mission_id"`
	InviterID     string `json:"inviter_id"`
	ExpiresUnixMS int64  `json:"expires_unix_ms"`
}

// Invitations returns pending entries for the owned character selected by the gateway.
func (m *Manager) Invitations(character string) []Invitation {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := make([]Invitation, 0)
	for _, w := range m.waiting {
		if !w.joining && w.target == character && w.expires > time.Now().UnixMilli() {
			result = append(result, Invitation{MissionID: w.instance.definition.ID, InviterID: w.character, ExpiresUnixMS: w.expires})
		}
	}
	return result
}
