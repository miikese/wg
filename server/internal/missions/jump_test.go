package missions

import (
	"context"
	"errors"
	"testing"

	"github.com/project-mission/project-mission/server/internal/locomotion"
)

func TestMissionJumpAuthority(t *testing.T) {
	t.Run("solo", func(t *testing.T) {
		d := delivery(t)
		i := newInstance(&Manager{ctx: context.Background()}, "player", "character", "run", d)
		h := &Handle{instance: i, messages: make(chan State, 32)}
		i.attached = h
		cmd := command{ctx: context.Background(), kind: "input", handle: h, seq: 1, jump: true}
		if r := i.apply(cmd, i.phaseAt); !errors.Is(r.err, ErrState) {
			t.Fatal("lobby jump accepted", r.err)
		}
		i.state = "running"
		if r := i.apply(cmd, i.phaseAt); r.err != nil || i.flight.Velocity != 6 {
			t.Fatal("solo takeoff failed", r.err)
		}
		cmd.seq++
		if r := i.apply(cmd, i.phaseAt); r.err != nil || i.flight.Velocity != 6 {
			t.Fatal("repeat boosted jump", r.err)
		}
	})
	t.Run("partner", func(t *testing.T) {
		i, a, b, now := partnerGame(t)
		cmd := command{ctx: context.Background(), kind: "input", handle: a.handle, seq: 1, jump: true}
		if r := i.apply(cmd, now); r.err != nil || a.Flight.Velocity != 6 || b.Flight != (locomotion.Flight{}) {
			t.Fatal("partner jump affected other member", r.err)
		}
		i.advance(now.Add(tickInterval))
		if s := i.snapshot(b, now); s.Participants[0].Flight.Height <= 0 || s.Flight != (locomotion.Flight{}) {
			t.Fatal("partner snapshot omitted shared flight", s)
		}
		b.Downed = true
		b.downedAt = now
		cmd.handle = b.handle
		if r := i.apply(cmd, now); !errors.Is(r.err, ErrState) || b.Flight != (locomotion.Flight{}) {
			t.Fatal("downed member jumped", r.err)
		}
	})
	t.Run("group", func(t *testing.T) {
		i, now := groupGame(t, 8)
		a, b := i.members[0], i.members[1]
		cmd := command{ctx: context.Background(), kind: "input", handle: a.handle, seq: 1, jump: true}
		if r := i.apply(cmd, now); r.err != nil || a.Flight.Velocity != 6 || b.Flight != (locomotion.Flight{}) {
			t.Fatal("group takeoff failed", r.err)
		}
		i.advance(now.Add(tickInterval))
		if s := i.snapshot(b, now); s.Participants[0].Flight.Height <= 0 {
			t.Fatal("group snapshot omitted flight")
		}
	})
}
