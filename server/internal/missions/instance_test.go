package missions

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math"
	"testing"
	"time"

	"github.com/project-mission/project-mission/server/internal/protocol"
)

type fixedClock struct{ phase string }

func (c fixedClock) At(now time.Time) protocol.WorldTime {
	return protocol.WorldTime{Phase: c.phase, ServerUnixMS: now.UnixMilli()}
}

func TestMissionMovementAndGraphAuthority(t *testing.T) {
	now := time.Now()
	d := delivery(t)
	m := &Manager{ctx: context.Background(), clock: fixedClock{"day"}, logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	i := newInstance(m, "player", "character", "run", d)
	i.state = "running"
	i.startedAt = now
	h := &Handle{instance: i, messages: make(chan State, 32)}
	i.attached = h
	request := func(kind string, move protocol.Vector, seq uint64, step string) error {
		return i.apply(command{ctx: m.ctx, kind: kind, handle: h, move: move, seq: seq, step: step}, now).err
	}
	if err := request("interact", protocol.Vector{}, 0, "deliver"); !errors.Is(err, ErrObjective) {
		t.Fatal("dependency bypass", err)
	}
	if err := request("interact", protocol.Vector{}, 0, "collect"); !errors.Is(err, ErrObjective) {
		t.Fatal("position bypass", err)
	}
	if err := request("input", protocol.Vector{X: 1, Z: 1}, 1, ""); err != nil {
		t.Fatal(err)
	}
	if err := request("input", protocol.Vector{X: 1}, 1, ""); !errors.Is(err, ErrSequence) {
		t.Fatal("replayed sequence", err)
	}
	i.advance(now.Add(tickInterval))
	distance := math.Hypot(i.position.X, i.position.Z)
	if math.Abs(distance-d.Zone.Speed*tickInterval.Seconds()) > 1e-9 {
		t.Fatal("diagonal speed", distance)
	}
	// Sending 100 inputs between ticks cannot add movement.
	before := i.position
	for seq := uint64(2); seq < 102; seq++ {
		if err := request("input", protocol.Vector{X: 1}, seq, ""); err != nil {
			t.Fatal(err)
		}
	}
	if i.position != before {
		t.Fatal("client frames moved position")
	}
	i.advance(now.Add(300 * time.Millisecond))
	if i.position != before {
		t.Fatal("stale movement continued")
	}
	i.position = d.Zone.Bounds.Max
	i.inputAt = now
	i.advance(now.Add(50 * time.Millisecond))
	if i.position.X > d.Zone.Bounds.Max.X {
		t.Fatal("bounds bypass")
	}
	i.position = d.Steps[0].Position
	if err := request("interact", protocol.Vector{}, 0, "collect"); err != nil {
		t.Fatal(err)
	}
	if err := request("interact", protocol.Vector{}, 0, "collect"); err != nil {
		t.Fatal("repeated objective", err)
	}
	if !i.completed["collect"] || i.completed["deliver"] {
		t.Fatal("incorrect graph")
	}
	i.position = d.Steps[1].Position
	if err := request("interact", protocol.Vector{}, 0, "deliver"); err != nil {
		t.Fatal(err)
	}
	i.position = d.Steps[2].Position
	i.inputAt = time.Time{}
	i.advance(now.Add(100 * time.Millisecond))
	if !i.completed["return"] || !i.completionPending {
		t.Fatal("graph did not finish")
	}
	if err := request("input", protocol.Vector{X: 1}, 200, ""); !errors.Is(err, ErrState) {
		t.Fatal("completion intent moved player", err)
	}
	stale := &Handle{instance: i, messages: make(chan State, 1)}
	if err := i.apply(command{ctx: m.ctx, kind: "detach", handle: stale}, now).err; !errors.Is(err, ErrNotFound) || i.attached != h {
		t.Fatal("stale socket detached new lease")
	}
}
