package world

import (
	"context"
	"errors"
	"testing"
)

func TestChatAudienceFollowsPrivateMembership(t *testing.T) {
	w, now := houseWorld(t)
	a := homeJoin(t, w, "owner", now)
	b := homeJoin(t, w, "other", now)
	check := func(sub *Subscription, zone string, count int) {
		t.Helper()
		r := w.apply(command{ctx: context.Background(), kind: "chat_audience", sub: sub}, now)
		if r.err != nil || r.audience == nil || r.audience.ZoneID != zone || len(r.audience.Characters) != count {
			t.Fatal(r.audience, r.err)
		}
	}
	check(a, "hub", 2)
	houseAction(t, w, a, "enter_house", a.homeID, "", now, nil)
	check(a, "house:"+a.homeID, 1)
	check(b, "hub", 1)
	houseAction(t, w, b, "enter_house", b.homeID, "", now, nil)
	check(b, "house:"+b.homeID, 1)
	check(a, "house:"+a.homeID, 1)
	houseAction(t, w, a, "exit_house", "", "", now, nil)
	check(a, "hub", 1)
	w.remove(a)
	if r := w.apply(command{ctx: context.Background(), kind: "chat_audience", sub: a}, now); !errors.Is(r.err, ErrClosed) {
		t.Fatal("stale subscription admitted", r.err)
	}
	if r := w.apply(command{ctx: context.Background(), kind: "chat_audience"}, now); !errors.Is(r.err, ErrClosed) {
		t.Fatal("missing subscription admitted", r.err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if r := w.apply(command{ctx: ctx, kind: "chat_audience", sub: b}, now); !errors.Is(r.err, context.Canceled) {
		t.Fatal("canceled audience lookup", r.err)
	}
}
