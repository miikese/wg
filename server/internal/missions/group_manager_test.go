package missions

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/project-mission/project-mission/server/internal/protocol"
)

func TestGroupAdmissionLeasesCapacityAndCleanup(t *testing.T) {
	ctx, s, _, _ := missionDB(t)
	players, chars := groupRunners(ctx, t, s, 9)
	d := blackout(t)
	d.BriefingMS = 50
	d.CleanupMS = 100
	clock := &switchClock{}
	clock.phase.Store("day")
	m, err := NewManager(ctx, s, clock, slog.New(slog.NewTextHandler(io.Discard, nil)), []Definition{d, delivery(t), nightDelivery(t)}, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if _, err := m.StartGroup(ctx, players[0], chars[0], d.ID, 8); !errors.Is(err, ErrUnavailable) {
		t.Fatal("day bypass", err)
	}
	clock.phase.Store("night")
	if _, err := m.StartGroup(ctx, players[0], chars[1], d.ID, 8); err == nil {
		t.Fatal("foreign character")
	}
	h, err := m.StartGroup(ctx, players[0], chars[0], d.ID, 8)
	if err != nil {
		t.Fatal(err)
	}
	team := stateUntil(ctx, t, h, "lobby").RunID
	if err := h.Ready(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Start(ctx, players[0], chars[0], "first_delivery"); !errors.Is(err, ErrActive) {
		t.Fatal("solo overlap", err)
	}
	if _, err := m.StartPartner(ctx, players[0], chars[0], "night_delivery", ""); !errors.Is(err, ErrActive) {
		t.Fatal("partner overlap", err)
	}
	if _, err := m.StartGroup(ctx, players[1], chars[1], d.ID, 8); !errors.Is(err, ErrUnavailable) {
		t.Fatal("instance capacity", err)
	}
	if _, err := m.JoinGroup(ctx, players[1], chars[1], "unknown"); !errors.Is(err, ErrNotFound) {
		t.Fatal("unknown lobby", err)
	}
	clock.phase.Store("day")
	if _, err := m.JoinGroup(ctx, players[1], chars[1], team); !errors.Is(err, ErrUnavailable) || m.Has(players[1]) {
		t.Fatal("join reservation or night", err)
	}
	clock.phase.Store("night")
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := m.JoinGroup(canceled, players[1], chars[1], team); !errors.Is(err, context.Canceled) || m.Has(players[1]) {
		t.Fatal("canceled reservation", err)
	}
	handles := []*Handle{h}
	for n := 1; n < 8; n++ {
		joined, err := m.JoinGroup(ctx, players[n], chars[n], team)
		if err != nil {
			t.Fatal(err)
		}
		handles = append(handles, joined)
	}
	if _, err := m.JoinGroup(ctx, players[8], chars[8], team); !errors.Is(err, ErrState) || m.Has(players[8]) {
		t.Fatal("overflow", err)
	}
	if _, err := m.Attach(ctx, players[0], chars[0]); !errors.Is(err, ErrActive) {
		t.Fatal("duplicate socket", err)
	}
	if _, err := m.Attach(ctx, players[0], chars[1]); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign reconnect", err)
	}
	for _, handle := range handles[1:] {
		if err := handle.Ready(ctx); err != nil {
			t.Fatal(err)
		}
	}
	running := stateUntil(ctx, t, h, "running")
	if len(running.Participants) != 8 || running.Group == nil {
		t.Fatal("shared roster", running)
	}
	if err := h.Input(ctx, protocol.Vector{X: 1}, 1); err != nil {
		t.Fatal(err)
	}
	h.Detach(ctx)
	resumed, err := m.Attach(ctx, players[0], chars[0])
	if err != nil {
		t.Fatal(err)
	}
	snap := stateUntil(ctx, t, resumed, "running")
	if snap.LastSeq != 1 || snap.Role != running.Role || snap.RunID != team {
		t.Fatal("reconnect lost identity", snap)
	}
	h.Detach(ctx)
	if err := resumed.Input(ctx, protocol.Vector{}, 2); err != nil {
		t.Fatal("stale detach damaged replacement", err)
	}
	if err := resumed.Leave(ctx); err != nil {
		t.Fatal(err)
	}
	for n, p := range players[:8] {
		released(t, m, p)
		assertRewards(ctx, t, s, p, chars[n], 0, 0, 0)
	}
}

func TestGroupFreshReadinessAndTimeouts(t *testing.T) {
	for _, scenario := range []string{"night", "level", "lobby_timeout", "disconnect_timeout", "time_limit"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, s, _, _ := missionDB(t)
			players, chars := groupRunners(ctx, t, s, 8)
			d := blackout(t)
			clock := &switchClock{}
			clock.phase.Store("night")
			m := &Manager{ctx: ctx, service: s, clock: clock, logger: slog.New(slog.NewTextHandler(io.Discard, nil)), groups: map[string]*groupInstance{}, groupLobbies: map[string]*groupInstance{}}
			team, run, err := s.createGroup(ctx, players[0], chars[0], d, 8)
			if err != nil {
				t.Fatal(err)
			}
			i := newGroupInstance(m, team, d, 8)
			i.add(players[0], chars[0], run)
			for n := 1; n < 8; n++ {
				r, err := s.joinGroup(ctx, team, players[n], chars[n])
				if err != nil {
					t.Fatal(err)
				}
				i.add(players[n], chars[n], r)
			}
			for _, p := range i.members {
				p.Ready = true
			}
			now := i.phaseAt
			switch scenario {
			case "night":
				clock.phase.Store("day")
				i.advance(now)
			case "level":
				i.definition.MinLevel = 2
				i.advance(now)
			case "lobby_timeout":
				i.advance(now.Add(time.Duration(d.FailConditions.LobbyTimeoutMS) * time.Millisecond))
			case "disconnect_timeout":
				i.detach(i.members[0], now)
				i.advance(now.Add(time.Duration(d.FailConditions.DisconnectGraceMS) * time.Millisecond))
			case "time_limit":
				if err := s.transitionTeam(ctx, team, "lobby", "running"); err != nil {
					t.Fatal(err)
				}
				i.state = "running"
				i.startedAt = now
				late := now.Add(15 * time.Minute)
				if err := i.apply(command{ctx: ctx, kind: "input", handle: i.members[0].handle, seq: 1}, late).err; !errors.Is(err, ErrState) {
					t.Fatal("late input", err)
				}
			}
			if i.state != "fail" {
				t.Fatal("fresh admission/deadline bypass", scenario, i.state)
			}
			for n, p := range players {
				assertRewards(ctx, t, s, p, chars[n], 0, 0, 0)
			}
		})
	}
}
