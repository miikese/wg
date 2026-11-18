package missions

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math"
	"sync/atomic"
	"testing"
	"time"

	"github.com/project-mission/project-mission/server/internal/protocol"
)

func partnerGame(t *testing.T) (*partnerInstance, *partnerMember, *partnerMember, time.Time) {
	t.Helper()
	now := time.Now()
	m := &Manager{ctx: context.Background(), clock: fixedClock{"night"}, logger: slog.New(slog.NewTextHandler(io.Discard, nil)), partners: map[string]*partnerInstance{}}
	i := newPartnerInstance(m, "team", nightDelivery(t))
	i.addInitial("a", "driver", "run_a")
	b := &partnerMember{Participant: Participant{CharacterID: "infiltrator", Role: i.definition.Roles[1], Position: i.definition.Zone.Spawn, Connected: true}, player: "b", run: "run_b"}
	b.handle = &Handle{partner: i, player: "b", messages: make(chan State, 32)}
	i.members = append(i.members, b)
	i.state = "running"
	i.startedAt = now
	return i, i.members[0], b, now
}
func TestPartnerAuthorityReviveAndPings(t *testing.T) {
	i, a, b, now := partnerGame(t)
	request := func(p *partnerMember, kind, step string) error {
		return i.apply(command{ctx: i.manager.ctx, handle: p.handle, kind: kind, step: step}, now).err
	}
	if err := request(b, "interact", "distract"); !errors.Is(err, ErrObjective) {
		t.Fatal("role bypass", err)
	}
	if err := request(a, "interact", "handoff"); !errors.Is(err, ErrObjective) {
		t.Fatal("dependency bypass", err)
	}
	a.Position = i.definition.Steps[0].Position
	if err := request(a, "interact", "distract"); err != nil {
		t.Fatal(err)
	}
	b.Position = i.definition.Steps[1].Position
	a.Position = protocol.Vector{X: -8}
	if err := request(b, "interact", "infiltrate"); !errors.Is(err, ErrObjective) {
		t.Fatal("missing live distraction", err)
	}
	a.Position = i.definition.Steps[0].Position
	if err := request(b, "interact", "infiltrate"); err != nil || !b.Downed {
		t.Fatal("trap", err, b)
	}
	if err := request(b, "revive", ""); !errors.Is(err, ErrState) {
		t.Fatal("downed revival", err)
	}
	if err := request(a, "revive", ""); !errors.Is(err, ErrObjective) {
		t.Fatal("remote revive", err)
	}
	if err := i.apply(command{ctx: i.manager.ctx, handle: b.handle, kind: "input", seq: 1, move: protocol.Vector{X: 1}}, now).err; !errors.Is(err, ErrState) {
		t.Fatal("downed moved", err)
	}
	a.Position = b.Position
	if err := request(a, "revive", ""); err != nil || b.Downed {
		t.Fatal("near revive", err)
	}
	a.Position = i.definition.Steps[2].Position
	if err := request(a, "interact", "handoff"); !errors.Is(err, ErrObjective) {
		t.Fatal("one-sided handoff", err)
	}
	b.Position = a.Position
	if err := request(a, "interact", "handoff"); err != nil {
		t.Fatal(err)
	}
	if err := request(a, "ping", ""); err != nil {
		t.Fatal(err)
	}
	if err := request(a, "ping", ""); !errors.Is(err, ErrState) {
		t.Fatal("ping spam", err)
	}
	s := i.snapshot(b, now)
	if len(s.Pings) != 1 || s.Pings[0].Position != a.Position {
		t.Fatal("forged ping", s)
	}
	s.Participants[0].Position.X = 999
	s.Pings[0].Position.X = 999
	s.Objectives[0].Roles[0] = "forged"
	if i.members[0].Position.X == 999 || i.pings[0].Position.X == 999 || i.definition.Steps[0].Roles[0] == "forged" {
		t.Fatal("mutable snapshot")
	}
	stale := &Handle{partner: i, player: a.player, messages: make(chan State, 1)}
	if err := i.apply(command{ctx: i.manager.ctx, kind: "detach", handle: stale}, now).err; !errors.Is(err, ErrNotFound) || a.handle == nil {
		t.Fatal("stale lease", err)
	}
	// Independent sequences, capped diagonal movement, stale intent, and bounded geometry.
	for _, p := range []*partnerMember{a, b} {
		if err := i.apply(command{ctx: i.manager.ctx, kind: "input", handle: p.handle, move: protocol.Vector{X: 1, Z: 1}, seq: 1}, now).err; err != nil {
			t.Fatal(err)
		}
	}
	before := a.Position
	i.advance(now.Add(tickInterval))
	if math.Abs(distance(before, a.Position)-i.definition.Zone.Speed*tickInterval.Seconds()) > 1e-9 {
		t.Fatal("speed cap")
	}
	if err := i.apply(command{ctx: i.manager.ctx, kind: "input", handle: a.handle, seq: 1}, now).err; !errors.Is(err, ErrSequence) {
		t.Fatal("replayed sequence", err)
	}
	before = a.Position
	i.advance(now.Add(300 * time.Millisecond))
	if a.Position != before {
		t.Fatal("stale movement")
	}
	i.advance(now.Add(6 * time.Second))
	if len(i.pings) != 0 {
		t.Fatal("ping did not expire")
	}
}
func TestPartnerFallbackBoundaryAndSharedFailTimer(t *testing.T) {
	ctx, s, p, c := missionDB(t)
	d := nightDelivery(t)
	m := &Manager{ctx: ctx, service: s, clock: fixedClock{"night"}, logger: slog.New(slog.NewTextHandler(io.Discard, nil)), partners: map[string]*partnerInstance{}}
	team, run, err := s.createTeam(ctx, p, c, d)
	if err != nil {
		t.Fatal(err)
	}
	i := newPartnerInstance(m, team, d)
	h := i.addInitial(p, c, run)
	now := i.phaseAt
	if err := i.apply(command{ctx: ctx, kind: "ready", handle: h}, now).err; err != nil {
		t.Fatal(err)
	}
	i.advance(now.Add(29999 * time.Millisecond))
	if len(i.members) != 1 {
		t.Fatal("early fallback")
	}
	i.advance(now.Add(30 * time.Second))
	if len(i.members) != 2 || !i.members[1].NPC || i.state != "briefing" {
		t.Fatal("fallback", i.state, i.members)
	}
	i.advance(now.Add(31 * time.Second))
	if i.state != "running" {
		t.Fatal(i.state)
	}
	i.members[1].Downed = true
	i.members[1].downedAt = now.Add(31 * time.Second)
	i.advance(now.Add(46*time.Second - time.Millisecond))
	if i.state != "running" {
		t.Fatal("early downed failure", i.state)
	}
	i.members[0].Position = i.members[1].Position
	if err := i.apply(command{ctx: ctx, kind: "revive", handle: h}, now.Add(46*time.Second)).err; !errors.Is(err, ErrState) {
		t.Fatal("late revive reset shared deadline", err)
	}
	if i.state != "fail" || i.failure != "downed_timeout" {
		t.Fatal("shared fail timer", i.state, i.failure)
	}
	assertRewards(ctx, t, s, p, c, 0, 0, 0)
}
func TestPartnerTeamworkThreshold(t *testing.T) {
	for _, test := range []struct {
		close uint64
		bonus bool
	}{{79, false}, {80, true}, {100, true}} {
		i, a, _, now := partnerGame(t)
		i.runningTicks = 100
		i.closeTicks = test.close
		for _, step := range i.definition.Steps[:3] {
			i.completed[step.ID] = true
		}
		i.complete(i.definition.Steps[3], a, now)
		if !i.completionPending || i.bonus != test.bonus {
			t.Fatal("teamwork threshold", test, i.bonus)
		}
	}
}
func TestPartnerNPCRevivesHuman(t *testing.T) {
	i, a, b, now := partnerGame(t)
	b.NPC = true
	a.Downed = true
	a.downedAt = now
	b.Position = protocol.Vector{X: -5}
	for n := 0; n < 100 && a.Downed; n++ {
		i.advanceNPC(b, now.Add(time.Duration(n)*tickInterval))
	}
	if a.Downed {
		t.Fatal("NPC did not revive human")
	}
}

// switchClock lets tests change admission time without sharing mutable clock state.
type switchClock struct{ phase atomic.Value }

func (c *switchClock) At(now time.Time) protocol.WorldTime {
	return protocol.WorldTime{Phase: c.phase.Load().(string), ServerUnixMS: now.UnixMilli()}
}
func TestPartnerFreshFallbackAdmission(t *testing.T) {
	for _, change := range []string{"phase", "level"} {
		t.Run(change, func(t *testing.T) {
			ctx, s, p, c := missionDB(t)
			d := nightDelivery(t)
			clock := &switchClock{}
			clock.phase.Store("night")
			m := &Manager{ctx: ctx, service: s, clock: clock, logger: slog.New(slog.NewTextHandler(io.Discard, nil)), partners: map[string]*partnerInstance{}}
			if change == "level" {
				d.MinLevel = 2
				if _, err := s.db.Exec(ctx, "UPDATE characters SET level=2 WHERE id=$1", c); err != nil {
					t.Fatal(err)
				}
			}
			team, run, err := s.createTeam(ctx, p, c, d)
			if err != nil {
				t.Fatal(err)
			}
			i := newPartnerInstance(m, team, d)
			i.addInitial(p, c, run)
			if change == "phase" {
				clock.phase.Store("day")
			} else {
				if _, err := s.db.Exec(ctx, "UPDATE characters SET level=1 WHERE id=$1", c); err != nil {
					t.Fatal(err)
				}
			}
			i.advance(i.phaseAt.Add(30 * time.Second))
			if i.state != "fail" || i.failure != "admission_changed" || len(i.members) != 1 {
				t.Fatal("stale fallback admission", i.state, i.failure)
			}
			assertRewards(ctx, t, s, p, c, 0, 0, 0)
		})
	}
}
func TestPartnerBackpressureDetachesOnlySlowHuman(t *testing.T) {
	i, a, b, now := partnerGame(t)
	for n := 0; n < cap(a.handle.messages); n++ {
		a.handle.messages <- State{}
	}
	i.publish(now)
	if a.handle != nil || a.Connected || b.handle == nil || !b.Connected {
		t.Fatal("slow human damaged partner lease")
	}
	select {
	case <-b.handle.Messages():
	default:
		t.Fatal("live partner lost snapshot")
	}
}
