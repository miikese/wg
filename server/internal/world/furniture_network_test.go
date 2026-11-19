package world

import (
	"context"
	"errors"
	"testing"

	"github.com/project-mission/project-mission/server/internal/protocol"
)

func TestPoseOnlyChangesPublishAndTransferReleasesSeat(t *testing.T) {
	w, now := houseWorld(t)
	z := w.zones["hub"]
	z.indexSeats()
	id := "cafe:cafe_sofa:left"
	target := z.seatTargets[id]
	a, observer := homeJoin(t, w, "seated", now), joinTest(t, w, "observer", now)
	p := z.players[a.character]
	p.entity.Position = target.position
	p.entity.Yaw = target.yaw
	z.players[observer.character].entity.Position = target.position
	w.step(now.Add(TickInterval))
	drain(a)
	drain(observer)
	apply := func(kind string) {
		t.Helper()
		if r := w.apply(command{ctx: context.Background(), kind: kind, sub: a, targetID: id}, now); r.err != nil {
			t.Fatal(r.err)
		}
	}
	assertPose := func(wantSit bool) {
		t.Helper()
		for _, s := range []*Subscription{a, observer} {
			found := false
			for _, frame := range drain(s) {
				for _, entity := range frame.Updated {
					if entity.ID == a.character {
						found = true
						if (entity.Pose != nil) != wantSit || entity.Position != target.position {
							t.Fatalf("wrong shared pose: %+v", entity)
						}
					}
				}
			}
			if !found {
				t.Fatal("stationary pose change not published")
			}
		}
	}
	apply("furniture_interact")
	w.step(now.Add(2 * TickInterval))
	assertPose(true)
	apply("furniture_stand")
	w.step(now.Add(3 * TickInterval))
	assertPose(false)
	apply("furniture_interact")
	w.transfer(p, "hub", protocol.Vector{}, "exited", a.homeID, now)
	if p.entity.Pose != nil || z.occupants[id] != "" {
		t.Fatal("transfer retained pose or occupancy")
	}
	w.remove(a)
	replacement := homeJoin(t, w, "seated", now)
	if r := w.apply(command{ctx: context.Background(), kind: "furniture_interact", sub: a, targetID: id}, now); !errors.Is(r.err, ErrClosed) {
		t.Fatal("stale membership seated replacement")
	}
	if z.players[replacement.character].entity.Pose != nil {
		t.Fatal("reconnect retained sitting")
	}
}
