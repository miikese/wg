package world

import (
	"context"
	"testing"

	"github.com/project-mission/project-mission/server/internal/protocol"
)

func TestAppearanceVisibility(t *testing.T) {
	w, now := testWorld(t)
	self := joinTest(t, w, "self", now)
	appearance := protocol.Appearance{Head: "wardrobe/head/canvas_cap"}
	r := w.apply(command{ctx: context.Background(), kind: "join", zone: "hub", character: Character{ID: "wearer", Name: "Wearer", AppearanceVersion: 2, Appearance: appearance}}, now)
	if r.err != nil {
		t.Fatal(r.err)
	}
	snapshot := <-r.sub.messages
	<-r.sub.messages
	for _, e := range snapshot.Entities {
		if e.ID == "wearer" && (e.Appearance == nil || *e.Appearance != appearance || e.AppearanceVersion != 2) {
			t.Fatal("initial appearance missing")
		}
	}
	w.step(now.Add(TickInterval))
	m := drain(self)[0]
	if len(m.Added) != 1 || m.Added[0].Appearance == nil {
		t.Fatal("spawn appearance missing", m)
	}
	drain(r.sub)
	z := w.zones["hub"]
	z.players["wearer"].entity.Position.X = 1
	w.step(now.Add(2 * TickInterval))
	m = drain(self)[0]
	if len(m.Updated) != 1 || m.Updated[0].Appearance != nil || m.Updated[0].AppearanceVersion != 2 {
		t.Fatal("movement resent appearance", m)
	}
	drain(r.sub)
	if changed := w.apply(command{ctx: context.Background(), kind: "appearance", sub: r.sub, appearance: protocol.Appearance{}, appearanceVersion: 3}, now); changed.err != nil {
		t.Fatal(changed.err)
	}
	w.step(now.Add(3 * TickInterval))
	m = drain(self)[0]
	if len(m.Updated) != 1 || m.Updated[0].Appearance == nil || *m.Updated[0].Appearance != (protocol.Appearance{}) || m.Updated[0].AppearanceVersion != 3 {
		t.Fatal("stationary clear missing", m)
	}
	drain(r.sub)
	// Outdated publication never overwrites newer committed state.
	w.apply(command{ctx: context.Background(), kind: "appearance", sub: r.sub, appearance: appearance, appearanceVersion: 2}, now)
	w.step(now.Add(4 * TickInterval))
	if m = drain(self)[0]; len(m.Updated) != 0 {
		t.Fatal("stale version overwrote appearance")
	}
	drain(r.sub)
	z.players["wearer"].entity.Position.X = 200
	w.step(now.Add(5 * TickInterval))
	if m = drain(self)[0]; len(m.Removed) != 1 {
		t.Fatal("interest exit missing")
	}
	drain(r.sub)
	z.players["wearer"].entity.Position.X = 0
	w.step(now.Add(6 * TickInterval))
	m = drain(self)[0]
	if len(m.Added) != 1 || m.Added[0].Appearance == nil || m.Added[0].AppearanceVersion != 3 {
		t.Fatal("reentry appearance missing")
	}
	// A database commit that races removal follows the character's new membership.
	w.remove(r.sub)
	rejoined := joinTest(t, w, "wearer", now)
	w.apply(command{ctx: context.Background(), kind: "appearance", sub: r.sub, appearance: appearance, appearanceVersion: 4}, now)
	if got := z.players[rejoined.character].entity; got.AppearanceVersion != 4 || got.Appearance == nil || *got.Appearance != appearance {
		t.Fatal("committed update lost across rejoin", got)
	}
}
