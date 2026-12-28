package missions

import (
	"context"
	"github.com/project-mission/project-mission/server/internal/combat"
	"math"
	"slices"
	"time"

	"github.com/project-mission/project-mission/server/internal/locomotion"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

const tickInterval = 50 * time.Millisecond

// ObjectiveState is a derived graph state visible only to mission participants.
type ObjectiveState struct {
	Step
	State        string `json:"state"`
	Required     int    `json:"required,omitempty"`
	Contributors int    `json:"contributors,omitempty"`
}

// PickupState is one in-world pickup's admission-visible state: geometry plus
// a server-owned collected flag. It is what clients render as a marker and
// what the interact admission checks against.
type PickupState struct {
	Pickup
	Collected bool `json:"collected"`
}

// State is an immutable private snapshot, including server positions and reward receipt status.
type State struct {
	Combat            *combat.State      `json:"combat,omitempty"`
	Health            *combat.Health     `json:"health,omitempty"`
	Enemies           []protocol.Entity  `json:"enemies,omitempty"`
	Shots             []combat.ShotEvent `json:"shots,omitempty"`
	Pickups           []PickupState      `json:"pickups,omitempty"`
	Dialogue          []string           `json:"dialogue,omitempty"`
	Movement          locomotion.State   `json:"movement"`
	Flight            locomotion.Flight  `json:"flight"`
	Group             *GroupProgress     `json:"group,omitempty"`
	Participants      []Participant      `json:"participants,omitempty"`
	Pings             []Ping             `json:"pings,omitempty"`
	MatchRemainingMS  int64              `json:"match_remaining_ms,omitempty"`
	DownedRemainingMS int64              `json:"downed_remaining_ms,omitempty"`
	TeamworkBonus     bool               `json:"teamwork_bonus,omitempty"`
	RunID             string             `json:"run_id"`
	MissionID         string             `json:"mission_id"`
	Lifecycle         string             `json:"lifecycle"`
	Tick              uint64             `json:"tick"`
	LastSeq           uint64             `json:"last_seq"`
	Position          protocol.Vector    `json:"position"`
	Role              string             `json:"role"`
	Zone              Zone               `json:"zone"`
	Objectives        []ObjectiveState   `json:"objectives"`
	RemainingMS       int64              `json:"remaining_ms"`
	Failure           string             `json:"failure,omitempty"`
	Rewards           *Rewards           `json:"rewards,omitempty"`
	Time              protocol.WorldTime `json:"time"`
}

type command struct {
	combat            *combat.Intent
	movement          *locomotion.Intent
	jump              bool
	player, character string
	ctx               context.Context
	kind              string
	handle            *Handle
	move              protocol.Vector
	seq               uint64
	step              string
	reply             chan result
}
type result struct {
	handle *Handle
	err    error
}

type instance struct {
	encounter                                               *encounter
	movement                                                *locomotion.Intent
	locomotion                                              locomotion.State
	flight                                                  locomotion.Flight
	jumpHeld                                                bool
	manager                                                 *Manager
	player, character, id                                   string
	definition                                              Definition
	commands                                                chan command
	done                                                    chan struct{}
	attached                                                *Handle
	state                                                   string
	failure                                                 string
	position, move                                          protocol.Vector
	seq, tick                                               uint64
	inputAt, phaseAt, startedAt, disconnectedAt, finishedAt time.Time
	completed                                               map[string]bool
	collected                                               map[string]bool
	spoken                                                  []string
	completionPending                                       bool
	rewards                                                 *Rewards
	tookDamage                                              bool
	policeSpawned                                           bool
	guardsDefeated                                          bool
}

func newInstance(m *Manager, player, character, id string, d Definition) *instance {
	return &instance{encounter: newEncounter(d), manager: m, player: player, character: character, id: id, definition: d, commands: make(chan command, 64), done: make(chan struct{}), state: "lobby", position: d.Zone.Spawn, phaseAt: time.Now(), completed: map[string]bool{}, collected: map[string]bool{}}
}
func (i *instance) request(cmd command) result {
	cmd.reply = make(chan result, 1)
	select {
	case i.commands <- cmd:
	case <-cmd.ctx.Done():
		return result{err: cmd.ctx.Err()}
	case <-i.done:
		return result{err: ErrNotFound}
	}
	// Once admitted, wait for the result so cancellation cannot strand a newly attached lease.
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
func (i *instance) run() {
	defer close(i.done)
	defer func() {
		if i.attached != nil {
			close(i.attached.messages)
			i.attached = nil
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
func (i *instance) apply(cmd command, now time.Time) result {
	if err := cmd.ctx.Err(); err != nil {
		return result{err: err}
	}
	if cmd.kind == "attach" {
		if i.attached != nil {
			return result{err: ErrActive}
		}
		if i.state == "cleanup" {
			return result{err: ErrNotFound}
		}
		if !i.disconnectedAt.IsZero() && i.state != "success" && i.state != "fail" && !i.completionPending && now.Sub(i.disconnectedAt) >= time.Duration(i.definition.FailConditions.DisconnectGraceMS)*time.Millisecond {
			if err := i.markFail(cmd.ctx, "disconnect_timeout", now); err != nil {
				return result{err: err}
			}
		}
		h := &Handle{instance: i, messages: make(chan State, 32)}
		i.attached = h
		i.disconnectedAt = time.Time{}
		i.publish(now)
		return result{handle: h}
	}
	if cmd.handle == nil || cmd.handle != i.attached {
		return result{err: ErrNotFound}
	}
	switch cmd.kind {
	case "combat":
		if i.state != "running" || i.completionPending || i.encounter == nil || cmd.combat == nil {
			return result{err: ErrState}
		}
		err := i.encounter.fire(i.character, *cmd.combat, i.position, i.flight, &i.locomotion, now)
		i.publish(now)
		return result{err: err}
	case "detach":
		close(i.attached.messages)
		i.attached = nil
		i.move = protocol.Vector{}
		i.disconnectedAt = now
	case "leave":
		if i.completionPending && i.state == "running" {
			return result{err: ErrState}
		}
		if i.state != "success" && i.state != "fail" {
			if err := i.markFail(cmd.ctx, "abandoned", now); err != nil {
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
		if err := i.manager.service.transition(cmd.ctx, i.id, "lobby", "briefing"); err != nil {
			return result{err: err}
		}
		i.state = "briefing"
		i.phaseAt = now
		i.publish(now)
	case "input":
		if i.state != "running" || i.completionPending || i.encounter != nil && i.encounter.health.Dead {
			return result{err: ErrState}
		}
		if !cmd.move.ValidDirection() || cmd.movement != nil && (!cmd.movement.Valid() || i.definition.Zone.Movement == nil) || cmd.seq == 0 || cmd.seq <= i.seq {
			return result{err: ErrSequence}
		}
		if cmd.jump && !i.jumpHeld {
			i.flight = i.definition.Zone.Jump.Launch(i.flight)
		}
		i.movement = locomotion.MergeIntent(i.movement, cmd.movement)
		i.jumpHeld = cmd.jump
		i.move = cmd.move
		i.seq = cmd.seq
		i.inputAt = now
	case "interact":
		if i.state != "running" || i.completionPending {
			return result{err: ErrState}
		}
		for _, s := range i.definition.Steps {
			if s.ID == cmd.step {
				if i.completed[s.ID] {
					return result{}
				} // Repeated intents do not repeat progress or rewards.
				if s.Kind != "interact" || !i.available(s) || !i.near(s) {
					return result{err: ErrObjective}
				}
				i.completed[s.ID] = true
				i.emitDialogue(s.ID)
				i.checkComplete()
				i.publish(now)
				return result{}
			}
		}
		// In-world pickups are collected through the same interact command: the
		// server admits the grab only when the player is within the pickup radius
		// and the item has not been collected, and grants the weapon/item into the
		// authoritative run state (surfaced in the combat loadout for weapons).
		for _, p := range i.definition.Pickups {
			if p.ID == cmd.step {
				if i.collected[p.ID] {
					return result{}
				}
				if math.Hypot(i.position.X-p.Position.X, i.position.Z-p.Position.Z) > p.Radius {
					return result{err: ErrObjective}
				}
				i.collected[p.ID] = true
				// Grant a picked-up weapon by switching the authoritative combat
				// session to it (prime its magazine/reserve and haptic state),
				// so the player can fire it with the same server ballistics as
				// any other training weapon. This rides the existing switch
				// path; the training block already carries the weapon.
				if p.Weapon != "" && i.encounter != nil && i.encounter.session != nil {
					// Grant a picked-up weapon by switching the authoritative combat
					// session to it (prime its magazine/reserve and haptic state),
					// so the player can fire it with the same server ballistics as
					// any other training weapon. This rides the existing switch
					// path; the training block already carries the weapon. A failed
					// switch is non-fatal: the pick-up above was already recorded.
					_, _ = i.encounter.session.Apply(i.definition.Zone.Training, combat.Intent{Action: "switch", Weapon: p.Weapon}, 0, 0, 0, now, func(float64, float64, float64, float64) bool { return true })
				}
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
func (i *instance) available(s Step) bool {
	if !slices.Contains(s.Roles, i.definition.Roles[0]) {
		return false
	}
	for _, dep := range s.Dependencies {
		if !i.completed[dep] {
			return false
		}
	}
	return true
}
func (i *instance) near(s Step) bool {
	return math.Hypot(i.position.X-s.Position.X, i.position.Z-s.Position.Z) <= s.Radius
}
func (i *instance) checkComplete() {
	if len(i.completed) == len(i.definition.Steps) {
		i.completionPending = true
		i.move = protocol.Vector{}
	}
}

// emitDialogue appends every content-authored line for the step that just
// completed, exactly once per line. The server owns the text and timing;
// clients only show it in the mission HUD feed.
func (i *instance) emitDialogue(stepID string) {
	for _, line := range i.definition.Dialogue {
		if line.StepID != stepID {
			continue
		}
		text := line.Text
		if line.Speaker != "" {
			text = line.Speaker + ": " + line.Text
		}
		already := false
		for _, spoken := range i.spoken {
			if spoken == text {
				already = true
				break
			}
		}
		if already {
			continue
		}
		i.spoken = append(i.spoken, text)
	}
}
func (i *instance) advance(now time.Time) {
	if i.encounter != nil {
		i.flight.Ground = i.encounter.groundAt(i.position, i.flight.Height)
	}
	i.flight = i.definition.Zone.Jump.Advance(i.flight, tickInterval.Seconds())
	i.tick++
	if i.state == "success" || i.state == "fail" {
		if now.Sub(i.finishedAt) >= time.Duration(i.definition.CleanupMS)*time.Millisecond {
			i.state = "cleanup"
		}
		return
	}
	opCtx, cancel := context.WithTimeout(i.manager.ctx, 2*time.Second)
	defer cancel()
	if i.completionPending {
		var rewards Rewards
		var err error
		if i.definition.Bonuses != nil {
			rewards, err = i.manager.service.settleSolo(opCtx, i.id, i.tookDamage, i.policeSpawned, i.guardsDefeated)
		} else {
			rewards, err = i.manager.service.settle(opCtx, i.id)
		}
		if err != nil {
			i.manager.logger.WarnContext(opCtx, "mission reward settlement retry", "run_id", i.id, "error", err)
			return
		}
		i.rewards = &rewards
		i.state = "success"
		i.finishedAt = now
		i.publish(now)
		return
	}
	if !i.disconnectedAt.IsZero() && now.Sub(i.disconnectedAt) >= time.Duration(i.definition.FailConditions.DisconnectGraceMS)*time.Millisecond {
		if err := i.markFail(opCtx, "disconnect_timeout", now); err != nil {
			i.manager.logger.WarnContext(opCtx, "mission failure persistence retry", "run_id", i.id, "error", err)
		}
		return
	}
	switch i.state {
	case "lobby":
		if now.Sub(i.phaseAt) >= time.Duration(i.definition.FailConditions.LobbyTimeoutMS)*time.Millisecond {
			if err := i.markFail(opCtx, "lobby_timeout", now); err != nil {
				i.manager.logger.WarnContext(opCtx, "mission lobby failure retry", "run_id", i.id, "error", err)
			}
		}
	case "briefing":
		if now.Sub(i.phaseAt) >= time.Duration(i.definition.BriefingMS)*time.Millisecond {
			if err := i.manager.service.transition(opCtx, i.id, "briefing", "running"); err != nil {
				i.manager.logger.WarnContext(opCtx, "mission transition retry", "run_id", i.id, "error", err)
				return
			}
			i.state = "running"
			i.startedAt = now
			i.publish(now)
		}
	case "running":
		if now.Sub(i.startedAt) >= time.Duration(i.definition.FailConditions.TimeLimitMS)*time.Millisecond {
			if err := i.markFail(opCtx, "time_limit", now); err != nil {
				i.manager.logger.WarnContext(opCtx, "mission timeout persistence retry", "run_id", i.id, "error", err)
			}
			return
		}
		previousPosition := i.position
		i.position, i.locomotion = advanceMovement(i.definition.Zone, i.position, i.locomotion, i.move, i.movement, i.flight, i.attached != nil && now.Sub(i.inputAt) <= 250*time.Millisecond)
		if i.encounter != nil {
			// Clip the derived movement; client positions never enter the encounter.
			velocity := i.locomotion.Velocity
			previous := previousPosition
			length := math.Hypot(velocity.X, velocity.Z)
			if length > 0 {
				i.position = i.encounter.gridFor(i.flight.Height).Move(previous, protocol.Vector{X: velocity.X / length, Z: velocity.Z / length}, length*tickInterval.Seconds(), i.definition.Zone.Bounds)
			}
			i.locomotion.Velocity = locomotion.Vector{X: (i.position.X - previous.X) / tickInterval.Seconds(), Z: (i.position.Z - previous.Z) / tickInterval.Seconds()}
			i.encounter.advance(i.character, i.position, i.flight, now)
			// Bonus-condition tracking: the server-only flags that decide the
			// clean-run grants at settlement. None of these are client-claimed.
			if i.encounter.health.HP < i.encounter.health.Maximum {
				i.tookDamage = true
			}
			// "No alarm" means police reinforcements actually spawned: a step
			// trigger arms the alert as soon as the drive is taken, but the bonus
			// is only lost when units arrive (i.e. the player was slow).
			if i.encounter.spawned > 0 {
				i.policeSpawned = true
			}
			if i.encounter.health.Dead {
				i.move = protocol.Vector{}
				i.locomotion.Velocity = locomotion.Vector{}
				if err := i.markFail(opCtx, "combat_defeat", now); err != nil {
					i.manager.logger.WarnContext(opCtx, "combat failure persistence retry", "run_id", i.id, "error", err)
					i.publish(now)
				}
				return
			}
		}
		if i.movement != nil {
			i.movement.Dodge = nil
		}

		// Evaluate from the previous tick's completed graph so a chain cannot collapse in one tick.
		ready := []string{}
		for _, s := range i.definition.Steps {
			if !i.completed[s.ID] && i.available(s) && (s.Kind == "reach" && i.near(s) || s.Kind == "eliminate" && i.encounter != nil && i.encounter.complete(s.Targets)) {
				ready = append(ready, s.ID)
			}
		}
		for _, id := range ready {
			i.completed[id] = true
			i.emitDialogue(id)
		}
		// Any guard defeated during this run disqualifies a "no kill" bonus.
		if i.encounter != nil && !i.guardsDefeated {
			for _, g := range i.encounter.guards {
				if g.entity.Health.Dead {
					i.guardsDefeated = true
					break
				}
			}
		}
		// A content-declared alarm with a step trigger arms the police response
		// when that named step completes (and stays armed for the whole run).
		if i.encounter != nil && i.definition.Alarm != nil && i.definition.Alarm.Trigger == "step" && i.completed[i.definition.Alarm.StepID] {
			i.encounter.armAlarm(now)
		}
		i.checkComplete()
	}
}
func (i *instance) markFail(ctx context.Context, reason string, now time.Time) error {
	if err := i.manager.service.fail(ctx, i.id, reason); err != nil {
		return err
	}
	i.state = "fail"
	i.failure = reason
	i.finishedAt = now
	i.move = protocol.Vector{}
	i.publish(now)
	return nil
}
func (i *instance) snapshot(now time.Time) State {
	remaining := int64(0)
	if i.state == "running" {
		remaining = max(int64(0), int64(i.definition.FailConditions.TimeLimitMS)-now.Sub(i.startedAt).Milliseconds())
	}
	s := State{Movement: i.locomotion, Flight: i.flight, RunID: i.id, MissionID: i.definition.ID, Lifecycle: i.state, Tick: i.tick, LastSeq: i.seq, Position: i.position, Role: i.definition.Roles[0], Zone: i.definition.Zone, Objectives: make([]ObjectiveState, 0, len(i.definition.Steps)), RemainingMS: remaining, Failure: i.failure, Rewards: i.rewards, Time: i.manager.clock.At(now)}
	if i.encounter != nil {
		state, health, enemies, shots := i.encounter.snapshot(now)
		if i.encounter.session != nil {
			s.Combat = &state
			s.Health = &health
		}
		s.Enemies = enemies
		s.Shots = shots
	}
	for _, step := range i.definition.Steps {
		step.Dependencies = append([]string{}, step.Dependencies...)
		step.Roles = append([]string{}, step.Roles...)
		step.Targets = append([]string{}, step.Targets...)
		state := "locked"
		if i.completed[step.ID] {
			state = "complete"
		} else if i.available(step) {
			state = "available"
		}
		s.Objectives = append(s.Objectives, ObjectiveState{Step: step, State: state})
	}
	for _, p := range i.definition.Pickups {
		s.Pickups = append(s.Pickups, PickupState{Pickup: p, Collected: i.collected[p.ID]})
	}
	s.Dialogue = append([]string{}, i.spoken...)
	if i.rewards != nil {
		rewards := *i.rewards
		rewards.ItemDrops = append([]string{}, rewards.ItemDrops...)
		s.Rewards = &rewards
	}
	return s
}
func (i *instance) release() {
	i.manager.mu.Lock()
	if i.manager.instances[i.player] == i {
		delete(i.manager.instances, i.player)
	}
	i.manager.mu.Unlock()
}

func (i *instance) publish(now time.Time) {
	if i.attached == nil {
		return
	}
	select {
	case i.attached.messages <- i.snapshot(now):
	default:
		close(i.attached.messages)
		i.attached = nil
		i.move = protocol.Vector{}
		i.disconnectedAt = now
	}
}
