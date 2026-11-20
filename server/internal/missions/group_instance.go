package missions

import (
	"context"
	"slices"
	"time"

	"github.com/project-mission/project-mission/server/internal/locomotion"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

// GroupProgress describes difficulty and measured simulation cadence for this frozen roster.
type GroupProgress struct {
	Stage             string  `json:"stage"`
	PlayerCount       int     `json:"player_count"`
	DistrictRequired  []int   `json:"district_required"`
	HoldRequiredMS    int64   `json:"hold_required_ms"`
	HoldProgressMS    int64   `json:"hold_progress_ms"`
	ActionsRequired   int     `json:"actions_required"`
	SimulationHz      int     `json:"simulation_hz"`
	SnapshotHz        int     `json:"snapshot_hz"`
	RunningTicks      uint64  `json:"running_ticks"`
	SimulationSeconds float64 `json:"simulation_seconds"`
	MaxTickGapMS      float64 `json:"max_tick_gap_ms"`
	MaxWorkMS         float64 `json:"max_work_ms"`
}
type groupMember struct {
	movement *locomotion.Intent
	jumpHeld bool
	Participant
	player, run             string
	handle                  *Handle
	move                    protocol.Vector
	seq                     uint64
	inputAt, disconnectedAt time.Time
}
type groupInstance struct {
	manager                                               *Manager
	id                                                    string
	definition                                            Definition
	count                                                 int
	commands                                              chan command
	done                                                  chan struct{}
	members                                               []*groupMember
	completed                                             map[string]bool
	actions                                               map[string]map[string]bool
	powerCredits                                          map[string]int64
	holdTicks                                             int64
	state, failure                                        string
	phaseAt, startedAt, finishedAt, completedAt, lastTick time.Time
	tick, runningTicks                                    uint64
	maxTickGap, maxWork                                   time.Duration
	completionPending                                     bool
	rewards                                               map[string]Rewards
}

func newGroupInstance(m *Manager, id string, d Definition, count int) *groupInstance {
	return &groupInstance{manager: m, id: id, definition: d, count: count, commands: make(chan command, 128), done: make(chan struct{}), completed: map[string]bool{}, actions: map[string]map[string]bool{}, powerCredits: map[string]int64{}, state: "lobby", phaseAt: time.Now()}
}
func (i *groupInstance) add(player, character, run string) *Handle {
	index := len(i.members)
	p := &groupMember{Participant: Participant{CharacterID: character, Role: i.definition.Roles[index%4], Squad: index/4 + 1, Position: i.definition.Zone.Spawn, Connected: true}, player: player, run: run}
	h := &Handle{group: i, player: player, messages: make(chan State, 32)}
	p.handle = h
	i.members = append(i.members, p)
	return h
}
func (i *groupInstance) request(cmd command) result {
	cmd.reply = make(chan result, 1)
	select {
	case i.commands <- cmd:
	case <-cmd.ctx.Done():
		return result{err: cmd.ctx.Err()}
	case <-i.done:
		return result{err: ErrNotFound}
	}
	// Wait for accepted commands so cancellation cannot strand a newly attached lease.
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
func (i *groupInstance) run() {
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
			cmd.reply <- i.apply(cmd, time.Now())
			if i.state == "cleanup" {
				return
			}
		case <-ticker.C:
			start := time.Now()
			measured := i.state == "running" && !i.completionPending
			i.advance(start)
			if i.state == "cleanup" {
				i.release()
				i.publish(start)
				return
			}
			if i.tick%4 == 0 {
				i.publish(start)
			}
			if measured {
				i.maxWork = max(i.maxWork, time.Since(start))
			}
		}
	}
}
func (i *groupInstance) admit(ctx context.Context, now time.Time) error {
	if !phaseAllowed(i.definition, i.manager.clock.At(now).Phase) {
		return ErrUnavailable
	}
	for _, p := range i.members {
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
func (i *groupInstance) failureAt(now time.Time) string {
	if i.state == "success" || i.state == "fail" || i.state == "cleanup" || i.completionPending {
		return ""
	}
	if i.state == "lobby" && now.Sub(i.phaseAt) >= time.Duration(i.definition.FailConditions.LobbyTimeoutMS)*time.Millisecond {
		return "lobby_timeout"
	}
	if i.state == "running" && now.Sub(i.startedAt) >= time.Duration(i.definition.FailConditions.TimeLimitMS)*time.Millisecond {
		return "time_limit"
	}
	for _, p := range i.members {
		if !p.disconnectedAt.IsZero() && now.Sub(p.disconnectedAt) >= time.Duration(i.definition.FailConditions.DisconnectGraceMS)*time.Millisecond {
			return "disconnect_timeout"
		}
	}
	return ""
}
func (i *groupInstance) apply(cmd command, now time.Time) result {
	if err := cmd.ctx.Err(); err != nil {
		return result{err: err}
	}
	if reason := i.failureAt(now); reason != "" {
		if err := i.fail(cmd.ctx, reason, now); err != nil {
			return result{err: err}
		}
	}
	if cmd.kind == "join" {
		if i.state != "lobby" || len(i.members) >= i.count {
			return result{err: ErrState}
		}
		if err := i.admit(cmd.ctx, now); err != nil {
			return result{err: err}
		}
		if !phaseAllowed(i.definition, i.manager.clock.At(now).Phase) {
			return result{err: ErrUnavailable}
		}
		run, err := i.manager.service.joinGroup(cmd.ctx, i.id, cmd.player, cmd.character)
		if err != nil {
			return result{err: err}
		}
		h := i.add(cmd.player, cmd.character, run)
		h.messages <- i.snapshot(i.members[len(i.members)-1], now)
		return result{handle: h}
	}
	var p *groupMember
	for _, v := range i.members {
		if cmd.kind == "attach" && v.player == cmd.player && v.CharacterID == cmd.character || cmd.handle != nil && v.handle == cmd.handle {
			p = v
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
		h := &Handle{group: i, player: p.player, messages: make(chan State, 32)}
		p.handle = h
		p.Connected = true
		p.disconnectedAt = time.Time{}
		i.publish(now)
		return result{handle: h}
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
	case "input":
		if i.state != "running" || i.completionPending {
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
		if i.state != "running" || i.completionPending {
			return result{err: ErrState}
		}
		for _, s := range i.definition.Steps {
			if s.ID == cmd.step {
				if !slices.Contains(s.Roles, p.Role) || s.Kind != "interact" {
					return result{err: ErrObjective}
				}
				if i.actions[s.ID][p.player] {
					return result{}
				}
				if !i.available(s, p) || distance(p.Position, s.Position) > s.Radius {
					return result{err: ErrObjective}
				}
				i.credit(s, p, now)
				i.publish(now)
				return result{}
			}
		}
		return result{err: ErrObjective}
	default:
		return result{err: ErrState}
	}
	return result{}
}
func (i *groupInstance) available(s Step, p *groupMember) bool {
	if !p.Connected || !slices.Contains(s.Roles, p.Role) || i.completed[s.ID] {
		return false
	}
	for _, dep := range s.Dependencies {
		if !i.completed[dep] {
			return false
		}
	}
	return true
}
func (i *groupInstance) credit(s Step, p *groupMember, now time.Time) {
	if i.actions[s.ID] == nil {
		i.actions[s.ID] = map[string]bool{}
	}
	if i.actions[s.ID][p.player] {
		return
	}
	i.actions[s.ID][p.player] = true
	p.Contribution += i.definition.Group.ActionScore
	required := i.count / 4
	if s.Kind == "reach" {
		required = i.count
	}
	if len(i.actions[s.ID]) >= required {
		i.completed[s.ID] = true
	}
	i.checkComplete(now)
}
func (i *groupInstance) checkComplete(now time.Time) {
	if len(i.completed) == len(i.definition.Steps) {
		i.completionPending = true
		i.completedAt = now
		for _, p := range i.members {
			p.move = protocol.Vector{}
		}
	}
}
func (i *groupInstance) districts() []int {
	required := make([]int, 4)
	for n := range required {
		required[n] = i.count / 4
		if n < i.count%4 {
			required[n]++
		}
	}
	return required
}
func (i *groupInstance) holdRequired() int64 {
	return int64(i.definition.Group.HoldMS + (i.count-i.definition.MinPlayers)*i.definition.Group.HoldMSPerExtraPlayer)
}
func (i *groupInstance) powerDone() bool {
	for _, id := range i.definition.Group.PowerSteps {
		if !i.completed[id] {
			return false
		}
	}
	return true
}
func (i *groupInstance) advancePower(now time.Time) {
	if i.powerDone() {
		return
	}
	required := i.districts()
	occupants := make([][]*groupMember, 4)
	for n, id := range i.definition.Group.PowerSteps {
		for _, s := range i.definition.Steps {
			if s.ID == id {
				for _, p := range i.members {
					if p.Connected && distance(p.Position, s.Position) <= s.Radius {
						occupants[n] = append(occupants[n], p)
					}
				}
			}
		}
		if len(occupants[n]) < required[n] {
			i.holdTicks = 0
			clear(i.powerCredits)
			return
		}
	}
	i.holdTicks++
	for _, district := range occupants {
		for _, p := range district {
			i.powerCredits[p.player] += i.definition.Group.HoldScorePerTick
		}
	}
	if i.holdTicks*50 >= i.holdRequired() {
		for _, id := range i.definition.Group.PowerSteps {
			i.completed[id] = true
		}
		for _, p := range i.members {
			p.Contribution += i.powerCredits[p.player]
		}
		i.publish(now)
	}
}
func (i *groupInstance) advance(now time.Time) {
	for _, p := range i.members {
		p.Flight = i.definition.Zone.Jump.Advance(p.Flight, tickInterval.Seconds())
	}
	i.tick++
	if i.state == "success" || i.state == "fail" {
		if now.Sub(i.finishedAt) >= time.Duration(i.definition.CleanupMS)*time.Millisecond {
			i.state = "cleanup"
		}
		return
	}
	ctx, cancel := context.WithTimeout(i.manager.ctx, 2*time.Second)
	defer cancel()
	if i.completionPending {
		scores := make(map[string]int64, len(i.members))
		for _, p := range i.members {
			scores[p.run] = p.Contribution
		}
		r, err := i.manager.service.settleGroup(ctx, i.id, scores)
		if err != nil {
			i.manager.logger.WarnContext(ctx, "group settlement retry", "team_id", i.id, "error", err)
			return
		}
		i.rewards = r
		i.state = "success"
		i.finishedAt = now
		i.publish(now)
		return
	}
	if reason := i.failureAt(now); reason != "" {
		i.retryFail(ctx, reason, now)
		return
	}
	switch i.state {
	case "lobby":
		if len(i.members) != i.count {
			return
		}
		for _, p := range i.members {
			if !p.Ready || !p.Connected {
				return
			}
		}
		if err := i.admit(ctx, now); err != nil {
			i.retryFail(ctx, "admission_changed", now)
			return
		}
		if err := i.manager.service.transitionTeam(ctx, i.id, "lobby", "briefing"); err != nil {
			i.manager.logger.WarnContext(ctx, "group briefing retry", "error", err)
			return
		}
		i.state = "briefing"
		i.phaseAt = now
		i.unlist()
		i.publish(now)
	case "briefing":
		if now.Sub(i.phaseAt) >= time.Duration(i.definition.BriefingMS)*time.Millisecond {
			if err := i.manager.service.transitionTeam(ctx, i.id, "briefing", "running"); err != nil {
				i.manager.logger.WarnContext(ctx, "group running retry", "error", err)
				return
			}
			i.state = "running"
			i.startedAt = now
			i.lastTick = now
			i.publish(now)
		}
	case "running":
		i.runningTicks++
		i.maxTickGap = max(i.maxTickGap, now.Sub(i.lastTick))
		i.lastTick = now
		for _, p := range i.members {
			p.Position, p.Movement = advanceMovement(i.definition.Zone, p.Position, p.Movement, p.move, p.movement, p.Flight, p.Connected && now.Sub(p.inputAt) <= 250*time.Millisecond)
			if p.movement != nil {
				p.movement.Dodge = nil
			}
		}

		i.advancePower(now)
		// Use the graph from the previous tick for extraction gates.
		type reached struct {
			s Step
			p *groupMember
		}
		var ready []reached
		for _, s := range i.definition.Steps {
			if s.Kind == "reach" && !i.completed[s.ID] {
				for _, p := range i.members {
					if i.available(s, p) && !i.actions[s.ID][p.player] && distance(p.Position, s.Position) <= s.Radius {
						ready = append(ready, reached{s, p})
					}
				}
			}
		}
		for _, r := range ready {
			i.credit(r.s, r.p, now)
		}
	}
}
func (i *groupInstance) fail(ctx context.Context, reason string, now time.Time) error {
	if err := i.manager.service.failTeam(ctx, i.id, reason); err != nil {
		return err
	}
	i.state = "fail"
	i.failure = reason
	i.finishedAt = now
	i.unlist()
	for _, p := range i.members {
		p.move = protocol.Vector{}
	}
	i.publish(now)
	return nil
}
func (i *groupInstance) retryFail(ctx context.Context, reason string, now time.Time) {
	if err := i.fail(ctx, reason, now); err != nil {
		i.manager.logger.WarnContext(ctx, "group failure retry", "team_id", i.id, "error", err)
	}
}
func (i *groupInstance) detach(p *groupMember, now time.Time) {
	if p.handle != nil {
		close(p.handle.messages)
		p.handle = nil
	}
	p.Connected = false
	p.disconnectedAt = now
	p.move = protocol.Vector{}
}
func (i *groupInstance) snapshot(p *groupMember, now time.Time) State {
	stage := "power"
	if i.powerDone() {
		stage = "breach"
		all := true
		for _, s := range i.definition.Steps {
			if s.Stage == "breach" && !i.completed[s.ID] {
				all = false
			}
		}
		if all {
			stage = "escape"
		}
	}
	seconds := float64(0)
	if !i.startedAt.IsZero() {
		end := now
		if !i.completedAt.IsZero() {
			end = i.completedAt
		} else if !i.finishedAt.IsZero() {
			end = i.finishedAt
		}
		seconds = max(0, end.Sub(i.startedAt).Seconds())
	}
	g := &GroupProgress{Stage: stage, PlayerCount: i.count, DistrictRequired: i.districts(), HoldRequiredMS: i.holdRequired(), HoldProgressMS: min(i.holdTicks*50, i.holdRequired()), ActionsRequired: i.count / 4, SimulationHz: 20, SnapshotHz: 5, RunningTicks: i.runningTicks, SimulationSeconds: seconds, MaxTickGapMS: float64(i.maxTickGap) / float64(time.Millisecond), MaxWorkMS: float64(i.maxWork) / float64(time.Millisecond)}
	s := State{Movement: p.Movement, Flight: p.Flight, RunID: i.id, MissionID: i.definition.ID, Lifecycle: i.state, Tick: i.tick, LastSeq: p.seq, Position: p.Position, Role: p.Role, Zone: i.definition.Zone, Failure: i.failure, Time: i.manager.clock.At(now), Group: g}
	if i.state == "running" {
		s.RemainingMS = max(0, int64(i.definition.FailConditions.TimeLimitMS)-now.Sub(i.startedAt).Milliseconds())
	}
	for _, v := range i.members {
		s.Participants = append(s.Participants, v.Participant)
	}
	for _, step := range i.definition.Steps {
		step.Dependencies = append([]string{}, step.Dependencies...)
		step.Roles = append([]string{}, step.Roles...)
		state := "locked"
		switch {
		case i.completed[step.ID]:
			state = "complete"
		case i.actions[step.ID][p.player]:
			state = "contributed"
		case i.available(step, p):
			state = "available"
		}
		required := i.count / 4
		if step.Kind == "reach" {
			required = i.count
		} else if step.Kind == "hold" {
			for n, id := range i.definition.Group.PowerSteps {
				if id == step.ID {
					required = g.DistrictRequired[n]
				}
			}
		}
		s.Objectives = append(s.Objectives, ObjectiveState{Step: step, State: state, Required: required, Contributors: len(i.actions[step.ID])})
	}
	if r, ok := i.rewards[p.run]; ok {
		r.ItemDrops = append([]string{}, r.ItemDrops...)
		s.Rewards = &r
	}
	return s
}
func (i *groupInstance) publish(now time.Time) {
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
