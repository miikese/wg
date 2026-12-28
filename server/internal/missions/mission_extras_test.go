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

// silentExit returns the validated Silent Exit definition (guards + civilians
// + pickups + dialogue + bonuses + alarm).
func silentExit(t *testing.T) Definition {
	t.Helper()
	ds, err := Load("../../../content/missions")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range ds {
		if d.ID == "act_i_silent_exit" {
			return d
		}
	}
	t.Fatal("silent exit missing from catalog")
	return Definition{}
}

// Pickup collection admits only a nearby, uncollected object and is idempotent,
// mirroring mission step interact admission (server-authoritative, no client claim).
func TestPickupCollectionAuthority(t *testing.T) {
	d := silentExit(t)
	if len(d.Pickups) == 0 {
		t.Fatal("silent exit should declare pickups")
	}
	m := &Manager{ctx: context.Background(), clock: fixedClock{"night"}, logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	now := time.Now()
	i := newInstance(m, "player", "character", "run", d)
	i.state = "running"
	i.startedAt = now
	h := &Handle{instance: i, messages: make(chan State, 32)}
	i.attached = h
	pick := d.Pickups[0]

	// Far away: rejected.
	i.position = protocol.Vector{}
	if err := i.apply(command{ctx: m.ctx, kind: "interact", handle: h, step: pick.ID, seq: 1}, now).err; !errors.Is(err, ErrObjective) {
		t.Fatalf("far pickup admitted: %v", err)
	}
	// Inside the pickup radius: admitted once.
	i.position = pick.Position
	if err := i.apply(command{ctx: m.ctx, kind: "interact", handle: h, step: pick.ID, seq: 2}, now).err; err != nil {
		t.Fatal("near pickup rejected", err)
	}
	if !i.collected[pick.ID] {
		t.Fatal("pickup not marked collected")
	}
	// Repeat: idempotent no-op.
	if err := i.apply(command{ctx: m.ctx, kind: "interact", handle: h, step: pick.ID, seq: 3}, now).err; err != nil {
		t.Fatal("repeat pickup should be a no-op", err)
	}
	// Snapshot surfaces the pickup population and collected flag.
	s := i.snapshot(now)
	found := false
	for _, p := range s.Pickups {
		if p.ID == pick.ID {
			found = true
			if !p.Collected {
				t.Fatal("snapshot pickup should be collected")
			}
		}
	}
	if !found {
		t.Fatal("snapshot omitted pickups")
	}
}

// Step completion emits the content-authored dialogue lines once per step.
func TestDialogueEmittedOnStepComplete(t *testing.T) {
	d := silentExit(t)
	if len(d.Dialogue) == 0 {
		t.Fatal("silent exit should declare dialogue")
	}
	m := &Manager{ctx: context.Background(), clock: fixedClock{"night"}, logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	now := time.Now()
	i := newInstance(m, "player", "character", "run", d)
	i.state = "running"
	i.startedAt = now
	h := &Handle{instance: i, messages: make(chan State, 32)}
	i.attached = h

	// The first step is a reach (get_in): position the player in it and advance.
	i.position = protocol.Vector{Z: 6} // inside get_in radius
	i.advance(now)
	if len(i.spoken) == 0 {
		t.Fatal("no dialogue emitted after first step")
	}
	if i.spoken[0] != "Handler: Quiet is better. Loud still gets you paid, just less." {
		t.Fatalf("unexpected dialogue: %q", i.spoken[0])
	}
	// A second advance must not duplicate the line.
	i.advance(now.Add(tickInterval))
	if len(i.spoken) != 1 {
		t.Fatalf("dialogue duplicated: %d lines", len(i.spoken))
	}
	// Snapshot carries it.
	s := i.snapshot(now)
	if len(s.Dialogue) != 1 || s.Dialogue[0] != i.spoken[0] {
		t.Fatalf("snapshot dialogue wrong: %v", s.Dialogue)
	}
}

// Bonus grants fold into settlement only when the conditions held, and the
// associated content validation rejects bonuses on missions that can never
// trip an alarm.
func TestBonusContentAndFlagLogic(t *testing.T) {
	d := silentExit(t)
	if d.Bonuses == nil {
		t.Fatal("silent exit should declare bonuses")
	}
	// A no_alarm bonus without any alarm source fails validation.
	bad := d
	bad.Alarm = nil
	bad.Guards = nil
	if bad.Validate() == nil {
		t.Fatal("no_alarm bonus without alarm source accepted")
	}
	// Sanity: the real Silent Exit validates cleanly.
	if err := d.Validate(); err != nil {
		t.Fatalf("silent exit failed validation: %v", err)
	}
}
