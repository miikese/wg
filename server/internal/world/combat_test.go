package world

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/project-mission/project-mission/server/internal/combat"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

func TestPracticeRangeUsesServerPositionAndPrivateState(t *testing.T) {
	w, now := testWorld(t)
	a := joinTest(t, w, "operator", now)
	b := joinTest(t, w, "observer", now)
	z := w.zones[a.zone]
	z.collision = NewCollisionGrid(nil, .4, 8)
	fire := func(sub *Subscription, at time.Time) error {
		return w.apply(command{ctx: context.Background(), kind: "combat", sub: sub, combat: combat.Intent{Action: "fire"}}, at).err
	}
	if err := fire(a, now); err != nil {
		t.Fatal(err)
	}
	messages := drain(a)
	if len(messages) != 1 || messages[0].Combat == nil || messages[0].Combat.Hit != "bravo" || messages[0].Combat.Ammo != 29 {
		t.Fatal(messages)
	}
	if len(drain(b)) != 0 {
		t.Fatal("private ammo or score leaked")
	}
	if err := fire(&Subscription{character: a.character, zone: a.zone}, now); !errors.Is(err, ErrClosed) {
		t.Fatal("forged membership", err)
	}
	// Even a 1 cm wall blocks a shot; sampling cannot skip it.
	z.collision = NewCollisionGrid([]Collider{{Position: protocol.Vector{Z: -8}, Size: protocol.Vector{X: 5, Z: .01}, Shape: "box"}}, .4, 8)
	if err := fire(a, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	state := drain(a)[0].Combat
	if state.Hit != "" || state.Score != 25 {
		t.Fatal("shot passed through thin wall", state)
	}
	z.players[a.character].entity.Position = protocol.Vector{X: 30}
	if err := fire(a, now.Add(2*time.Second)); err != nil {
		t.Fatal(err)
	}
	if drain(a)[0].Combat.Hit != "" {
		t.Fatal("client ray origin replaced server position")
	}
	z.cfg.Training = nil
	if err := fire(a, now.Add(3*time.Second)); !errors.Is(err, ErrInput) {
		t.Fatal("weapons accepted outside range", err)
	}
}
