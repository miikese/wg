package missions

import "context"

// StartGroup creates a roster of the requested size; all slots must join and become ready.
func (m *Manager) StartGroup(ctx context.Context, player, character, id string, count int) (*Handle, error) {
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
	var d *Definition
	for n := range board {
		if board[n].ID == id && board[n].Group != nil {
			d = &board[n]
			break
		}
	}
	if d == nil || count < d.MinPlayers || count > d.MaxPlayers {
		return nil, ErrUnavailable
	}
	team, run, err := m.service.createGroup(ctx, player, character, *d, count)
	if err != nil {
		return nil, err
	}
	i := newGroupInstance(m, team, *d, count)
	h := i.add(player, character, run)
	m.groups[player] = i
	m.groupLobbies[team] = i
	m.wg.Add(1)
	go func() { //nolint:contextcheck // Group lifetime belongs to the gateway, independent of participant sockets.
		defer m.wg.Done()
		i.run()
		i.release()
	}()
	return h, nil
}

// JoinGroup reserves only the authenticated player and consumes a server-created lobby ID.
func (m *Manager) JoinGroup(ctx context.Context, player, character, team string) (*Handle, error) {
	m.mu.Lock()
	if m.ctx.Err() != nil {
		m.mu.Unlock()
		return nil, ErrUnavailable
	}
	if m.active(player) {
		m.mu.Unlock()
		return nil, ErrActive
	}
	i := m.groupLobbies[team]
	if i == nil {
		m.mu.Unlock()
		return nil, ErrNotFound
	}
	m.groups[player] = i
	m.mu.Unlock()
	r := i.request(command{ctx: ctx, kind: "join", player: player, character: character})
	if r.err != nil {
		m.mu.Lock()
		if m.groups[player] == i {
			delete(m.groups, player)
		}
		m.mu.Unlock()
	}
	return r.handle, r.err
}
func (m *Manager) active(player string) bool {
	return m.instances[player] != nil || m.partners[player] != nil || m.groups[player] != nil
}
func (i *groupInstance) unlist() {
	i.manager.mu.Lock()
	delete(i.manager.groupLobbies, i.id)
	i.manager.mu.Unlock()
}
func (i *groupInstance) release() {
	m := i.manager
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.groupLobbies, i.id)
	for player, group := range m.groups {
		if group == i {
			delete(m.groups, player)
		}
	}
}
