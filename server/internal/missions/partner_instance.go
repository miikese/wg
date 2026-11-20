package missions

import (
	"context"
	"math"
	"slices"
	"time"

	"github.com/project-mission/project-mission/server/internal/locomotion"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

// Participant exposes only mission-local character identity and authoritative state.
type Participant struct {
	Movement     locomotion.State  `json:"movement"`
	Flight       locomotion.Flight `json:"flight"`
	Squad        int               `json:"squad,omitempty"`
	Contribution int64             `json:"contribution,omitempty"`
	CharacterID  string            `json:"character_id"`
	Role         string            `json:"role"`
	Position     protocol.Vector   `json:"position"`
	NPC          bool              `json:"npc"`
	Connected    bool              `json:"connected"`
	Ready        bool              `json:"ready"`
	Downed       bool              `json:"downed"`
}

// Ping is an expiring, server-position marker shared only inside a team.
type Ping struct {
	CharacterID   string          `json:"character_id"`
	Position      protocol.Vector `json:"position"`
	ExpiresUnixMS int64           `json:"expires_unix_ms"`
}
type partnerMember struct {
	movement *locomotion.Intent
	jumpHeld bool
	Participant
	player, run                               string
	handle                                    *Handle
	move                                      protocol.Vector
	seq                                       uint64
	inputAt, disconnectedAt, downedAt, pingAt time.Time
}
type partnerInstance struct {
	manager                        *Manager
	id                             string
	definition                     Definition
	commands                       chan command
	done                           chan struct{}
	members                        []*partnerMember
	completed                      map[string]bool
	state, failure                 string
	phaseAt, startedAt, finishedAt time.Time
	tick, closeTicks, runningTicks uint64
	completionPending, bonus       bool
	rewards                        map[string]Rewards
	pings                          []Ping
}

func newPartnerInstance(m *Manager, id string, d Definition) *partnerInstance {
	return &partnerInstance{manager: m, id: id, definition: d, commands: make(chan command, 64), done: make(chan struct{}), completed: map[string]bool{}, state: "lobby", phaseAt: time.Now()}
}
func (i *partnerInstance) addInitial(player, character, run string) *Handle {
	p := &partnerMember{Participant: Participant{CharacterID: character, Role: i.definition.Roles[0], Position: i.definition.Zone.Spawn, Connected: true}, player: player, run: run}
	h := &Handle{partner: i, player: player, messages: make(chan State, 32)}
	p.handle = h
	i.members = append(i.members, p)
	return h
}
func (i *partnerInstance) request(cmd command) result {
	cmd.reply = make(chan result, 1)
	select {
	case i.commands <- cmd:
	case <-cmd.ctx.Done():
		return result{err: cmd.ctx.Err()}
	case <-i.done:
		return result{err: ErrNotFound}
	}
	select {
	case r := <-cmd.reply:
		return r
	case <-i.done:
		select {
		case r := <-cmd.reply:
			return r
		default:
			return result{err: ErrNotFound}
		}
	}
}
func (i *partnerInstance) run() {
	defer close(i.done)
	defer func() {
		for _, p := range i.members {
			if p.handle != nil {
				close(p.handle.messages)
				p.handle = nil
			}
		}
	}()
	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()
	i.publish(time.Now())
	for {
		select {
		case <-i.manager.ctx.Done():
			return
		case cmd := <-i.commands:
			now := time.Now()
			r := i.apply(cmd, now)
			cmd.reply <- r
			if i.state == "cleanup" {
				return
			}
		case <-ticker.C:
			now := time.Now()
			i.advance(now)
			if i.state == "cleanup" {
				i.release()
				i.publish(now)
				return
			}
			if i.tick%4 == 0 {
				i.publish(now)
			}
		}
	}
}
func (i *partnerInstance) apply(cmd command, now time.Time) result {
	if err := cmd.ctx.Err(); err != nil {
		return result{err: err}
	}
	if cmd.kind == "join" {
		if i.state != "lobby" || len(i.members) != 1 || now.Sub(i.phaseAt) >= time.Duration(i.definition.Partner.MatchWaitMS)*time.Millisecond {
			return result{err: ErrState}
		}
		if err := i.admitNow(cmd.ctx, now); err != nil {
			return result{err: err}
		}
		run, err := i.manager.service.joinTeam(cmd.ctx, i.id, cmd.player, cmd.character, i.definition)
		if err != nil {
			return result{err: err}
		}
		p := &partnerMember{Participant: Participant{CharacterID: cmd.character, Role: i.definition.Roles[1], Position: i.definition.Zone.Spawn, Connected: true}, player: cmd.player, run: run}
		h := &Handle{partner: i, player: cmd.player, messages: make(chan State, 32)}
		p.handle = h
		i.members = append(i.members, p)
		i.unqueue()
		i.publish(now)
		return result{handle: h}
	}
	var p *partnerMember
	for _, member := range i.members {
		if cmd.kind == "attach" && member.player == cmd.player && member.CharacterID == cmd.character && !member.NPC {
			p = member
			break
		}
		if cmd.handle != nil && member.handle == cmd.handle {
			p = member
			break
		}
	}
	if p == nil {
		return result{err: ErrNotFound}
	}
	if cmd.kind == "attach" {
		if p.handle != nil {
			return result{err: ErrActive}
		}
		if i.state == "cleanup" {
			return result{err: ErrNotFound}
		}
		if !p.disconnectedAt.IsZero() && i.state != "success" && i.state != "fail" && !i.completionPending && now.Sub(p.disconnectedAt) >= time.Duration(i.definition.FailConditions.DisconnectGraceMS)*time.Millisecond {
			if err := i.fail(cmd.ctx, "disconnect_timeout", now); err != nil {
				return result{err: err}
			}
		}
		h := &Handle{partner: i, player: p.player, messages: make(chan State, 32)}
		p.handle = h
		p.Connected = true
		p.disconnectedAt = time.Time{}
		i.publish(now)
		return result{handle: h}
	}
	if i.state == "running" && !i.completionPending && (cmd.kind == "input" || cmd.kind == "interact" || cmd.kind == "revive" || cmd.kind == "ping") {
		reason := ""
		if now.Sub(i.startedAt) >= time.Duration(i.definition.FailConditions.TimeLimitMS)*time.Millisecond {
			reason = "time_limit"
		}
		for _, v := range i.members {
			if v.Downed && now.Sub(v.downedAt) >= time.Duration(i.definition.Partner.DownedTimeoutMS)*time.Millisecond {
				reason = "downed_timeout"
			}
			if !v.NPC && !v.disconnectedAt.IsZero() && now.Sub(v.disconnectedAt) >= time.Duration(i.definition.FailConditions.DisconnectGraceMS)*time.Millisecond {
				reason = "disconnect_timeout"
			}
		}
		if reason != "" {
			if err := i.fail(cmd.ctx, reason, now); err != nil {
				return result{err: err}
			}
			return result{err: ErrState}
		}
	}
	switch cmd.kind {
	case "detach":
		i.detach(p, now)
	case "leave":
		if i.completionPending && i.state == "running" {
			return result{err: ErrState}
		}
		if i.state != "success" && i.state != "fail" {
			if err := i.fail(cmd.ctx, "abandoned", now); err != nil {
				return result{err: err}
			}
		}
		i.state = "cleanup"
		i.release()
		i.publish(now)
	case "ready":
		if i.state != "lobby" {
			return result{err: ErrState}
		}
		p.Ready = true
		i.publish(now)
	case "input":
		if i.state != "running" || i.completionPending || p.Downed {
			return result{err: ErrState}
		}
		if !cmd.move.ValidDirection() || cmd.movement != nil && (!cmd.movement.Valid() || i.definition.Zone.Movement == nil) || cmd.seq == 0 || cmd.seq <= p.seq {
			return result{err: ErrSequence}
		}
		if cmd.jump && !p.jumpHeld {
			p.Flight = i.definition.Zone.Jump.Launch(p.Flight)
		}
		p.movement = locomotion.MergeIntent(p.movement, cmd.movement)
		p.jumpHeld = cmd.jump
		p.move = cmd.move
		p.seq = cmd.seq
		p.inputAt = now
	case "interact":
		if i.state != "running" || i.completionPending || p.Downed {
			return result{err: ErrState}
		}
		for _, s := range i.definition.Steps {
			if s.ID == cmd.step {
				if !slices.Contains(s.Roles, p.Role) {
					return result{err: ErrObjective}
				}
				if i.completed[s.ID] {
					return result{}
				}
				if s.Kind != "interact" || !i.available(s, p) || !i.nearStep(s, p) {
					return result{err: ErrObjective}
				}
				i.complete(s, p, now)
				i.publish(now)
				return result{}
			}
		}
		return result{err: ErrObjective}
	case "revive":
		if i.state != "running" || i.completionPending || p.Downed {
			return result{err: ErrState}
		}
		other := i.other(p)
		if other == nil || !other.Downed || !other.Connected || distance(p.Position, other.Position) > i.definition.Partner.ReviveRadius {
			return result{err: ErrObjective}
		}
		other.Downed = false
		other.downedAt = time.Time{}
		i.publish(now)
	case "ping":
		if i.state != "running" || i.completionPending {
			return result{err: ErrState}
		}
		if !p.pingAt.IsZero() && now.Sub(p.pingAt) < time.Second {
			return result{err: ErrState}
		}
		p.pingAt = now
		for n := len(i.pings) - 1; n >= 0; n-- {
			if i.pings[n].CharacterID == p.CharacterID {
				i.pings = append(i.pings[:n], i.pings[n+1:]...)
			}
		}
		i.pings = append(i.pings, Ping{CharacterID: p.CharacterID, Position: p.Position, ExpiresUnixMS: now.Add(5 * time.Second).UnixMilli()})
		i.publish(now)
	default:
		return result{err: ErrState}
	}
	return result{}
}
func distance(a, b protocol.Vector) float64 { return math.Hypot(a.X-b.X, a.Z-b.Z) }
func (i *partnerInstance) other(p *partnerMember) *partnerMember {
	for _, v := range i.members {
		if v != p {
			return v
		}
	}
	return nil
}
func (i *partnerInstance) available(s Step, p *partnerMember) bool {
	if p.Downed || !p.Connected || !slices.Contains(s.Roles, p.Role) {
		return false
	}
	for _, dep := range s.Dependencies {
		if !i.completed[dep] {
			return false
		}
	}
	if s.SupportStep != "" {
		other := i.other(p)
		if other == nil || other.Downed || !other.Connected {
			return false
		}
		for _, support := range i.definition.Steps {
			if support.ID == s.SupportStep && distance(other.Position, support.Position) > support.Radius {
				return false
			}
		}
	}
	return true
}
func (i *partnerInstance) nearStep(s Step, p *partnerMember) bool {
	if distance(p.Position, s.Position) > s.Radius {
		return false
	}
	if s.Both {
		other := i.other(p)
		return other != nil && !other.Downed && other.Connected && distance(other.Position, s.Position) <= s.Radius
	}
	return true
}
func (i *partnerInstance) complete(s Step, p *partnerMember, now time.Time) {
	i.completed[s.ID] = true
	if s.DownOnComplete {
		p.Downed = true
		p.downedAt = now
		p.move = protocol.Vector{}
	}
	if len(i.completed) == len(i.definition.Steps) {
		i.completionPending = true
		i.bonus = i.runningTicks > 0 && float64(i.closeTicks)/float64(i.runningTicks) >= i.definition.Partner.TeamworkFraction
		for _, v := range i.members {
			v.move = protocol.Vector{}
		}
	}
}
func (i *partnerInstance) advance(now time.Time) {
	for _, p := range i.members {
		p.Flight = i.definition.Zone.Jump.Advance(p.Flight, tickInterval.Seconds())
	}
	i.tick++
	for n := len(i.pings) - 1; n >= 0; n-- {
		if i.pings[n].ExpiresUnixMS <= now.UnixMilli() {
			i.pings = append(i.pings[:n], i.pings[n+1:]...)
		}
	}
	if i.state == "success" || i.state == "fail" {
		if now.Sub(i.finishedAt) >= time.Duration(i.definition.CleanupMS)*time.Millisecond {
			i.state = "cleanup"
		}
		return
	}
	ctx, cancel := context.WithTimeout(i.manager.ctx, 2*time.Second)
	defer cancel()
	if i.completionPending {
		r, err := i.manager.service.settleTeam(ctx, i.id, i.bonus)
		if err != nil {
			i.manager.logger.WarnContext(ctx, "partner settlement retry", "team_id", i.id, "error", err)
			return
		}
		i.rewards = r
		i.state = "success"
		i.finishedAt = now
		i.publish(now)
		return
	}
	for _, p := range i.members {
		if !p.NPC && !p.disconnectedAt.IsZero() && now.Sub(p.disconnectedAt) >= time.Duration(i.definition.FailConditions.DisconnectGraceMS)*time.Millisecond {
			i.retryFail(ctx, "disconnect_timeout", now)
			return
		}
	}
	switch i.state {
	case "lobby":
		if now.Sub(i.phaseAt) >= time.Duration(i.definition.FailConditions.LobbyTimeoutMS)*time.Millisecond {
			i.retryFail(ctx, "lobby_timeout", now)
			return
		}
		if len(i.members) == 1 && now.Sub(i.phaseAt) >= time.Duration(i.definition.Partner.MatchWaitMS)*time.Millisecond {
			if err := i.admitNow(ctx, now); err != nil {
				i.retryFail(ctx, "admission_changed", now)
				return
			}
			i.members = append(i.members, &partnerMember{Participant: Participant{CharacterID: "npc_partner", Role: i.definition.Roles[1], Position: i.definition.Zone.Spawn, NPC: true, Connected: true, Ready: true}})
			i.unqueue()
			i.publish(now)
		}
		if len(i.members) != 2 {
			return
		}
		for _, p := range i.members {
			if !p.Ready || !p.Connected {
				return
			}
		}
		if err := i.admitNow(ctx, now); err != nil {
			i.retryFail(ctx, "admission_changed", now)
			return
		}
		if err := i.manager.service.transitionTeam(ctx, i.id, "lobby", "briefing"); err != nil {
			i.manager.logger.WarnContext(ctx, "partner briefing retry", "error", err)
			return
		}
		i.state = "briefing"
		i.phaseAt = now
		i.publish(now)
	case "briefing":
		if now.Sub(i.phaseAt) >= time.Duration(i.definition.BriefingMS)*time.Millisecond {
			if err := i.manager.service.transitionTeam(ctx, i.id, "briefing", "running"); err != nil {
				i.manager.logger.WarnContext(ctx, "partner running retry", "error", err)
				return
			}
			i.state = "running"
			i.startedAt = now
			i.publish(now)
		}
	case "running":
		if now.Sub(i.startedAt) >= time.Duration(i.definition.FailConditions.TimeLimitMS)*time.Millisecond {
			i.retryFail(ctx, "time_limit", now)
			return
		}
		for _, p := range i.members {
			if p.Downed && now.Sub(p.downedAt) >= time.Duration(i.definition.Partner.DownedTimeoutMS)*time.Millisecond {
				i.retryFail(ctx, "downed_timeout", now)
				return
			}
		}
		i.runningTicks++
		if len(i.members) == 2 && i.members[0].Connected && i.members[1].Connected && distance(i.members[0].Position, i.members[1].Position) <= i.definition.Partner.TeamworkRadius {
			i.closeTicks++
		}
		for _, p := range i.members {
			if !p.NPC {
				p.Position, p.Movement = advanceMovement(i.definition.Zone, p.Position, p.Movement, p.move, p.movement, p.Flight, !p.Downed && p.Connected && now.Sub(p.inputAt) <= 250*time.Millisecond)
				if p.movement != nil {
					p.movement.Dodge = nil
				}
			}
		}
		for _, p := range i.members {
			if p.NPC {
				i.advanceNPC(p, now)
			}
		}
		type reached struct {
			s Step
			p *partnerMember
		}
		var ready []reached
		for _, s := range i.definition.Steps {
			if i.completed[s.ID] || s.Kind != "reach" {
				continue
			}
			for _, p := range i.members {
				if i.available(s, p) && i.nearStep(s, p) {
					ready = append(ready, reached{s, p})
					break
				}
			}
		}
		for _, r := range ready {
			i.complete(r.s, r.p, now)
		}
	}
}
func (i *partnerInstance) moveMember(p *partnerMember, move protocol.Vector) {
	length := math.Hypot(move.X, move.Z)
	if length > 1 {
		move.X /= length
		move.Z /= length
	}
	b := i.definition.Zone.Bounds
	amount := i.definition.Zone.Speed * tickInterval.Seconds()
	p.Position.X = max(b.Min.X, min(b.Max.X, p.Position.X+move.X*amount))
	p.Position.Z = max(b.Min.Z, min(b.Max.Z, p.Position.Z+move.Z*amount))
}
func (i *partnerInstance) advanceNPC(p *partnerMember, now time.Time) {
	if p.Downed {
		return
	}
	other := i.other(p)
	if other == nil || !other.Connected {
		return
	}
	if other.Downed {
		if distance(p.Position, other.Position) <= i.definition.Partner.ReviveRadius {
			other.Downed = false
			other.downedAt = time.Time{}
			i.publish(now)
		} else {
			i.walkTo(p, other.Position)
		}
		return
	}
	for _, s := range i.definition.Steps {
		if !i.completed[s.ID] && i.available(s, p) {
			if distance(p.Position, s.Position) > s.Radius*.7 {
				i.walkTo(p, s.Position)
			} else if s.Kind == "interact" && i.nearStep(s, p) {
				i.complete(s, p, now)
				i.publish(now)
			}
			return
		}
	}
	if distance(p.Position, other.Position) > 1 {
		i.walkTo(p, other.Position)
	}
}
func (i *partnerInstance) walkTo(p *partnerMember, target protocol.Vector) {
	d := distance(p.Position, target)
	if d == 0 {
		return
	}
	scale := min(1, d/(i.definition.Zone.Speed*tickInterval.Seconds()))
	i.moveMember(p, protocol.Vector{X: (target.X - p.Position.X) / d * scale, Z: (target.Z - p.Position.Z) / d * scale})
}
func (i *partnerInstance) retryFail(ctx context.Context, reason string, now time.Time) {
	if err := i.fail(ctx, reason, now); err != nil {
		i.manager.logger.WarnContext(ctx, "partner failure retry", "team_id", i.id, "error", err)
	}
}
func (i *partnerInstance) fail(ctx context.Context, reason string, now time.Time) error {
	if err := i.manager.service.failTeam(ctx, i.id, reason); err != nil {
		return err
	}
	i.state = "fail"
	i.failure = reason
	i.finishedAt = now
	i.unqueue()
	for _, p := range i.members {
		p.move = protocol.Vector{}
	}
	i.publish(now)
	return nil
}
func (i *partnerInstance) detach(p *partnerMember, now time.Time) {
	if p.handle != nil {
		close(p.handle.messages)
		p.handle = nil
	}
	p.Connected = false
	p.disconnectedAt = now
	p.move = protocol.Vector{}
}
func (i *partnerInstance) snapshot(p *partnerMember, now time.Time) State {
	s := State{Movement: p.Movement, Flight: p.Flight, RunID: i.id, MissionID: i.definition.ID, Lifecycle: i.state, Tick: i.tick, LastSeq: p.seq, Position: p.Position, Role: p.Role, Zone: i.definition.Zone, Failure: i.failure, Time: i.manager.clock.At(now), TeamworkBonus: i.bonus}
	if i.state == "lobby" && len(i.members) == 1 {
		s.MatchRemainingMS = max(int64(0), int64(i.definition.Partner.MatchWaitMS)-now.Sub(i.phaseAt).Milliseconds())
	}
	if i.state == "running" {
		s.RemainingMS = max(int64(0), int64(i.definition.FailConditions.TimeLimitMS)-now.Sub(i.startedAt).Milliseconds())
	}
	for _, v := range i.members {
		s.Participants = append(s.Participants, v.Participant)
		if v.Downed {
			remaining := max(int64(0), int64(i.definition.Partner.DownedTimeoutMS)-now.Sub(v.downedAt).Milliseconds())
			if s.DownedRemainingMS == 0 || remaining < s.DownedRemainingMS {
				s.DownedRemainingMS = remaining
			}
		}
	}
	s.Pings = append([]Ping(nil), i.pings...)
	for _, step := range i.definition.Steps {
		step.Dependencies = append([]string{}, step.Dependencies...)
		step.Roles = append([]string{}, step.Roles...)
		state := "locked"
		if i.completed[step.ID] {
			state = "complete"
		} else if i.available(step, p) {
			state = "available"
		}
		s.Objectives = append(s.Objectives, ObjectiveState{Step: step, State: state})
	}
	if r, ok := i.rewards[p.run]; ok {
		r.ItemDrops = append([]string{}, r.ItemDrops...)
		s.Rewards = &r
	}
	return s
}
func (i *partnerInstance) publish(now time.Time) {
	for _, p := range i.members {
		if p.handle == nil {
			continue
		}
		select {
		case p.handle.messages <- i.snapshot(p, now):
		default:
			i.detach(p, now)
		}
	}
}
