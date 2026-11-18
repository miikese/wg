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

func groupGame(t *testing.T, count int) (*groupInstance, time.Time) {
	t.Helper()
	m := &Manager{ctx: context.Background(), clock: fixedClock{"night"}, logger: slog.New(slog.NewTextHandler(io.Discard, nil)), groups: map[string]*groupInstance{}, groupLobbies: map[string]*groupInstance{}}
	i := newGroupInstance(m, "group", blackout(t), count)
	for n := 0; n < count; n++ {
		key := string(rune('a' + n))
		i.add(key, key, key)
	}
	now := time.Now()
	i.state = "running"
	i.startedAt = now
	i.lastTick = now
	return i, now
}
func TestGroupSimultaneousPowerAndScaledDifficulty(t *testing.T) {
	for _, count := range []int{8, 9, 12, 16, 20} {
		i, now := groupGame(t, count)
		for n, p := range i.members {
			if p.Squad != n/4+1 || p.Role != i.definition.Roles[n%4] {
				t.Fatal("squad role assignment")
			}
			p.Position = i.definition.Steps[n%4].Position
		}
		needed := i.holdRequired() / 50
		for n := int64(0); n < needed-1; n++ {
			i.advancePower(now)
		}
		if i.powerDone() {
			t.Fatal("early power completion", count)
		}
		// One absent participant breaks all four holds and discards provisional scores.
		p := i.members[count-1]
		saved := p.Position
		p.Position = protocol.Vector{}
		i.advancePower(now)
		if i.holdTicks != 0 || len(i.powerCredits) != 0 {
			t.Fatal("partial districts retained progress")
		}
		for _, member := range i.members {
			if member.Contribution != 0 {
				t.Fatal("failed hold rewarded")
			}
		}
		p.Position = saved
		for n := int64(0); n < needed; n++ {
			i.advancePower(now)
		}
		if !i.powerDone() || len(i.completed) != 4 {
			t.Fatal("districts did not complete together", count)
		}
		for _, member := range i.members {
			if member.Contribution != needed {
				t.Fatal("district credit", member.Contribution, needed)
			}
		}
		snap := i.snapshot(i.members[0], now)
		if snap.Group.ActionsRequired != count/4 || snap.Group.HoldRequiredMS != int64(2000+(count-8)*100) {
			t.Fatal("difficulty", snap.Group)
		}
	}
}
func TestGroupRoleAuthorityContributionAndExtraction(t *testing.T) {
	i, now := groupGame(t, 20)
	interact := func(p *groupMember, id string) error {
		return i.apply(command{ctx: i.manager.ctx, handle: p.handle, kind: "interact", step: id}, now).err
	}
	if err := interact(i.members[0], "breach_vault"); !errors.Is(err, ErrObjective) {
		t.Fatal("role bypass", err)
	}
	if err := interact(i.members[3], "breach_vault"); !errors.Is(err, ErrObjective) {
		t.Fatal("power bypass", err)
	}
	if err := interact(i.members[0], "power_1"); !errors.Is(err, ErrObjective) {
		t.Fatal("forged hold", err)
	}
	for _, id := range i.definition.Group.PowerSteps {
		i.completed[id] = true
	}
	for _, step := range i.definition.Steps[4:8] {
		used := 0
		for _, p := range i.members {
			if p.Role == step.Roles[0] {
				p.Position = protocol.Vector{X: -16, Z: -16}
				if err := interact(p, step.ID); !errors.Is(err, ErrObjective) {
					t.Fatal("remote action", err)
				}
				p.Position = step.Position
				if err := interact(p, step.ID); err != nil {
					t.Fatal(err)
				}
				before := p.Contribution
				if err := interact(p, step.ID); err != nil || p.Contribution != before {
					t.Fatal("duplicate contribution", err)
				}
				used++
				if used < 5 && i.completed[step.ID] {
					t.Fatal("difficulty quorum bypass")
				}
			}
		}
		if !i.completed[step.ID] {
			t.Fatal("role quorum", step.ID)
		}
	}
	escape := i.definition.Steps[8]
	for n, p := range i.members {
		if n < 19 {
			p.Position = escape.Position
		} else {
			p.Position = protocol.Vector{}
		}
	}
	i.advance(now.Add(tickInterval))
	if i.completionPending || i.completed[escape.ID] {
		t.Fatal("one player left behind")
	}
	before := i.members[0].Contribution
	i.advance(now.Add(2 * tickInterval))
	if i.members[0].Contribution != before {
		t.Fatal("repeat reach contribution")
	}
	i.members[19].Position = escape.Position
	i.advance(now.Add(3 * tickInterval))
	if !i.completionPending {
		t.Fatal("all participants did not extract")
	}
	for _, p := range i.members {
		if p.Contribution != 200 {
			t.Fatal("unique role and extraction points", p.Contribution)
		}
	}
}
func TestGroupInputSnapshotsAndBackpressure(t *testing.T) {
	i, now := groupGame(t, 8)
	p := i.members[0]
	if err := i.apply(command{ctx: i.manager.ctx, kind: "input", handle: p.handle, seq: 1, move: protocol.Vector{X: 1, Z: 1}}, now).err; err != nil {
		t.Fatal(err)
	}
	before := p.Position
	i.advance(now.Add(tickInterval))
	if math.Abs(distance(before, p.Position)-6*tickInterval.Seconds()) > 1e-9 {
		t.Fatal("speed cap")
	}
	if err := i.apply(command{ctx: i.manager.ctx, kind: "input", handle: p.handle, seq: 1}, now).err; !errors.Is(err, ErrSequence) {
		t.Fatal("replay", err)
	}
	before = p.Position
	i.advance(now.Add(300 * time.Millisecond))
	if p.Position != before {
		t.Fatal("stale movement")
	}
	p.Position = protocol.Vector{X: 16, Z: 16}
	i.apply(command{ctx: i.manager.ctx, kind: "input", handle: p.handle, seq: 2, move: protocol.Vector{X: 1, Z: 1}}, now.Add(time.Second))
	i.advance(now.Add(time.Second + tickInterval))
	if p.Position.X != 16 || p.Position.Z != 16 {
		t.Fatal("bounds bypass")
	}
	snap := i.snapshot(p, now)
	snap.Participants[0].Position.X = 999
	snap.Group.DistrictRequired[0] = 999
	snap.Objectives[0].Roles[0] = "forged"
	if i.members[0].Position.X == 999 || i.districts()[0] == 999 || i.definition.Steps[0].Roles[0] == "forged" {
		t.Fatal("mutable snapshot")
	}
	stale := &Handle{group: i, player: p.player}
	if err := i.apply(command{ctx: i.manager.ctx, kind: "detach", handle: stale}, now).err; !errors.Is(err, ErrNotFound) {
		t.Fatal("stale lease", err)
	}
	for n := 0; n < cap(p.handle.messages); n++ {
		p.handle.messages <- State{}
	}
	i.publish(now)
	if p.handle != nil || p.Connected || i.members[1].handle == nil {
		t.Fatal("backpressure isolation")
	}
}
