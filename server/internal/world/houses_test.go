package world

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/project-mission/project-mission/server/internal/houses"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

func houseWorld(t *testing.T) (*World, time.Time) {
	t.Helper()
	w, now := testWorld(t)
	c, err := houses.Load("../../../content/houses")
	if err != nil {
		t.Fatal(err)
	}
	w.houses = c
	w.homes = make(map[string]*homeInstance)
	if err := w.validateHouses(); err != nil {
		t.Fatal(err)
	}
	return w, now
}
func homeJoin(t *testing.T, w *World, id string, now time.Time) *Subscription {
	t.Helper()
	r := w.apply(command{ctx: context.Background(), kind: "join", zone: "hub", character: Character{ID: id, Name: id, HomeID: "home-" + id, HomeLayout: w.houses.Starter, AppearanceVersion: 1}}, now)
	if r.err != nil {
		t.Fatal(r.err)
	}
	drain(r.sub)
	return r.sub
}
func houseAction(t *testing.T, w *World, s *Subscription, kind, home, target string, now time.Time, want error) {
	t.Helper()
	r := w.apply(command{ctx: context.Background(), kind: kind, sub: s, homeID: home, targetID: target}, now)
	if !errors.Is(r.err, want) {
		t.Fatalf("%s: got %v want %v", kind, r.err, want)
	}
}
func TestPrivateHouseAuthorityAndOutfitReturn(t *testing.T) {
	w, now := houseWorld(t)
	a := homeJoin(t, w, "owner", now)
	b := homeJoin(t, w, "other", now)
	houseAction(t, w, a, "wardrobe_location", "", "", now, ErrWardrobeLocation)
	houseAction(t, w, b, "enter_house", a.homeID, "", now, ErrInvitation)
	w.zones["hub"].players[a.character].entity.Position = protocol.Vector{X: 5}
	houseAction(t, w, a, "enter_house", a.homeID, "", now, ErrProximity)
	w.zones["hub"].players[a.character].entity.Position = protocol.Vector{}
	houseAction(t, w, a, "enter_house", a.homeID, "", now, nil)
	houseAction(t, w, b, "enter_house", b.homeID, "", now, nil)
	if a.zone == b.zone {
		t.Fatal("private houses share an instance")
	}
	for _, s := range []*Subscription{a, b} {
		for _, m := range drain(s) {
			for _, e := range m.Entities {
				if e.ID != s.character {
					t.Fatal("cross-instance entity leak")
				}
			}
		}
	}
	// Direct join cannot bypass the invitation gate even when an interior exists.
	if r := w.apply(command{ctx: context.Background(), kind: "join", zone: a.zone, character: Character{ID: "intruder", Name: "Intruder"}}, now); !errors.Is(r.err, ErrZone) {
		t.Fatal("direct interior join accepted", r.err)
	}
	houseAction(t, w, a, "wardrobe_location", "", "", now, nil)
	p := w.zones[a.zone].players[a.character]
	p.entity.Position = protocol.Vector{X: 7}
	houseAction(t, w, a, "wardrobe_location", "", "", now, ErrWardrobeLocation)
	houseAction(t, w, a, "exit_house", "", "", now, ErrProximity)
	p.entity.Position = protocol.Vector{}
	if r := w.apply(command{ctx: context.Background(), kind: "appearance", sub: a, appearance: protocol.Appearance{Head: "wardrobe/head/canvas_cap"}, appearanceVersion: 2}, now); r.err != nil {
		t.Fatal(r.err)
	}
	p.move = protocol.Vector{X: 1}
	p.seq = 7
	p.inputAt = now
	houseAction(t, w, a, "exit_house", "", "", now, nil)
	if a.zone != "hub" || a.returnZone != "" || p.move != (protocol.Vector{}) || p.seq != 7 || p.entity.Appearance.Head != "wardrobe/head/canvas_cap" {
		t.Fatal("return lost state", p)
	}
	for _, m := range drain(a) {
		if m.Type == "snapshot" && (m.ZoneID != "hub" || m.LastSeq != 7 || len(m.Entities) != 1 || m.Entities[0].AppearanceVersion != 2) {
			t.Fatal("stale return snapshot", m)
		}
	}
	if w.zones[interiorID(a.homeID)] != nil {
		t.Fatal("empty instance retained")
	}
	p.entity.Position = w.zones["hub"].cfg.ClothingStores[0].Position
	houseAction(t, w, a, "wardrobe_location", "", "", now, nil)
	p.entity.Position = protocol.Vector{X: 15}
	houseAction(t, w, a, "wardrobe_location", "", "", now, ErrWardrobeLocation)
	w.remove(a)
	houseAction(t, w, a, "wardrobe_location", "", "", now, ErrClosed)
}
func TestHouseInvitationCapacityKickAndOwnerDisconnect(t *testing.T) {
	w, now := houseWorld(t)
	owner := homeJoin(t, w, "owner", now)
	guests := make([]*Subscription, 9)
	for i := range guests {
		guests[i] = homeJoin(t, w, fmt.Sprintf("guest%d", i), now)
	}
	for i := 0; i < 8; i++ {
		houseAction(t, w, owner, "invite_house", "", guests[i].character, now, nil)
	}
	houseAction(t, w, owner, "invite_house", "", guests[8].character, now, ErrVisitors)
	for i := 0; i < 8; i++ {
		houseAction(t, w, guests[i], "enter_house", owner.homeID, "", now, nil)
	}
	houseAction(t, w, owner, "invite_house", "", guests[8].character, now, nil)
	houseAction(t, w, guests[8], "enter_house", owner.homeID, "", now, ErrVisitors)
	// Owner's slot is separate from the eight guest slots.
	houseAction(t, w, owner, "enter_house", owner.homeID, "", now, nil)
	if len(w.zones[owner.zone].players) != 9 {
		t.Fatal("owner slot not reserved")
	}
	houseAction(t, w, guests[0], "kick_house", "", guests[1].character, now, ErrOwner)
	// Full exterior still has a reserved slot for every interior occupant.
	w.zones["hub"].cfg.MaxPlayers = 10
	if r := w.apply(command{ctx: context.Background(), kind: "join", zone: "hub", character: Character{ID: "extra", Name: "Extra"}}, now); !errors.Is(r.err, ErrCapacity) {
		t.Fatal("return slot not reserved", r.err)
	}
	houseAction(t, w, owner, "kick_house", "", guests[0].character, now, nil)
	if guests[0].zone != "hub" {
		t.Fatal("kick did not return guest")
	}
	houseAction(t, w, guests[0], "enter_house", owner.homeID, "", now, ErrInvitation)
	houseAction(t, w, guests[8], "enter_house", owner.homeID, "", now, nil)
	oldHome := owner.homeID
	w.remove(owner)
	for _, s := range guests {
		if s.zone != "hub" || s.returnZone != "" {
			t.Fatal("owner disconnect stranded guest", s.zone)
		}
	}
	if w.homes[oldHome] != nil || w.zones[interiorID(oldHome)] != nil {
		t.Fatal("owner state leaked")
	}
}
func TestHouseInvitationExpiryLeaveAndCancellation(t *testing.T) {
	w, now := houseWorld(t)
	a := homeJoin(t, w, "a", now)
	b := homeJoin(t, w, "b", now)
	houseAction(t, w, a, "invite_house", "", b.character, now, nil)
	houseAction(t, w, b, "enter_house", a.homeID, "", now.Add(invitationTTL), ErrInvitation)
	houseAction(t, w, a, "invite_house", "", b.character, now, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if r := w.apply(command{ctx: ctx, kind: "enter_house", sub: b, homeID: a.homeID}, now); !errors.Is(r.err, context.Canceled) {
		t.Fatal("cancelled transfer", r.err)
	}
	houseAction(t, w, b, "enter_house", a.homeID, "", now, nil)
	houseAction(t, w, a, "enter_house", a.homeID, "", now, nil)
	houseAction(t, w, a, "exit_house", "", "", now, nil)
	if b.zone == "hub" {
		t.Fatal("owner exit should preserve guests")
	}
	houseAction(t, w, b, "exit_house", "", "", now, nil)
	houseAction(t, w, b, "enter_house", a.homeID, "", now, ErrInvitation)
	houseAction(t, w, a, "invite_house", "", b.character, now, nil)
	w.remove(b)
	if len(w.homes[a.homeID].invites) != 0 {
		t.Fatal("disconnected invite retained")
	}
}
