package world

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/project-mission/project-mission/server/internal/protocol"
)

func TestInteriorContentAndCollision(t *testing.T) {
	z := testContent(t).Zones[0]
	types := make(map[string]bool)
	g := NewCollisionGrid(z.Colliders, .4, 8)
	for _, b := range z.Buildings {
		if len(b.Furniture) == 0 {
			t.Fatal("unfurnished room")
		}
		for _, f := range b.Furniture {
			types[f.Type] = true
			if err := f.Validate(b); err != nil {
				t.Fatal(err)
			}
			if f.Interaction != nil {
				for _, s := range f.Interaction.Seats {
					if !g.Clear(b.furniturePoint(f, s.Position), .4) {
						t.Fatal("blocked seat")
					}
				}
			}
		}
	}
	if len(types) != 19 || len(z.ClothingStores) != 1 {
		t.Fatal("missing catalogue or duplicate store anchors")
	}
	if err := z.validateInteriors(); err != nil {
		t.Fatal(err)
	}
}

func TestInteriorValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Furniture)
	}{
		{"unknown type", func(f *Furniture) { f.Type = "unknown" }},
		{"bounds", func(f *Furniture) { f.Position.X = 100 }},
		{"height", func(f *Furniture) { f.Size.Y = 100 }},
		{"rotation", func(f *Furniture) { f.Rotation = math.NaN() }},
		{"collision", func(f *Furniture) { f.Collision.Size.X = -1 }},
		{"offset", func(f *Furniture) { f.Collision.Offset.X = 100 }},
		{"non-solid", func(f *Furniture) { f.Collision.Solid = false }},
		{"color", func(f *Furniture) { f.Colors.Body = "invalid" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := testContent(t).Zones[0].Buildings[0]
			f := b.Furniture[0]
			tc.change(&f)
			if f.Validate(b) == nil {
				t.Fatal("bad furniture accepted")
			}
		})
	}
	z := testContent(t).Zones[0]
	for i, b := range z.Buildings {
		if b.Kind == "cafe" {
			for j, f := range b.Furniture {
				if f.Interaction != nil && f.Interaction.Kind == "seat" {
					z.Buildings[i].Furniture[j].Interaction.Seats[0].Position = protocol.Vector{}
					break
				}
			}
			break
		}
	}
	if z.validateInteriors() == nil {
		t.Fatal("seat inside chair accepted")
	}
}

func TestAuthoritativeSittingOwnershipProximityAndCleanup(t *testing.T) {
	w, now := houseWorld(t)
	z := w.zones["hub"]
	z.indexSeats()
	leftID, rightID := "cafe:cafe_sofa:left", "cafe:cafe_sofa:right"
	left, right := z.seatTargets[leftID], z.seatTargets[rightID]
	a, b := joinTest(t, w, "seat_a", now), joinTest(t, w, "seat_b", now)
	pa, pb := z.players[a.character], z.players[b.character]
	commandFor := func(s *Subscription, id string) result {
		return w.apply(command{ctx: context.Background(), kind: "furniture_interact", sub: s, targetID: id}, now)
	}
	if !errors.Is(commandFor(a, leftID).err, ErrProximity) {
		t.Fatal("remote sitting accepted")
	}
	if !errors.Is(commandFor(a, "foreign").err, ErrInput) {
		t.Fatal("unknown object accepted")
	}
	pa.entity.Position = left.position
	pb.entity.Position = left.position
	if r := commandFor(a, leftID); r.err != nil {
		t.Fatal(r.err)
	}
	if !errors.Is(commandFor(b, leftID).err, ErrSeatOccupied) {
		t.Fatal("occupied seat accepted")
	}
	if r := commandFor(b, rightID); r.err != nil {
		t.Fatal(r.err)
	}
	if pa.seatID != leftID || pb.seatID != rightID || pa.entity.Position != left.position || pb.entity.Yaw != right.yaw {
		t.Fatal("untrusted seat state")
	}
	w.step(now.Add(TickInterval))
	if pa.entity.Position != left.position {
		t.Fatal("seated player moved")
	}
	if r := w.apply(command{ctx: context.Background(), kind: "input", sub: a, seq: 1, move: protocol.Vector{X: 1}}, now); r.err != nil {
		t.Fatal(r.err)
	}
	if pa.seatID != "" || z.occupants[leftID] != "" {
		t.Fatal("movement did not release seat")
	}
	w.remove(b)
	if z.occupants[rightID] != "" {
		t.Fatal("disconnect leaked seat")
	}
}

func TestLiveSittingAPIAndCancellation(t *testing.T) {
	c := testContent(t)
	z := &c.Zones[0]
	b := z.Buildings[2]
	var f Furniture
	for _, item := range b.Furniture {
		if item.ID == "cafe_sofa" {
			f = item
		}
	}
	z.Spawn = b.furniturePoint(f, f.Interaction.Seats[0].Position)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	clock, err := NewClock(time.Now(), 24*time.Minute, c.Clock)
	if err != nil {
		t.Fatal(err)
	}
	w, err := Start(ctx, c, clock)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	a, err := w.Join(ctx, Character{ID: "a", Name: "A"}, "hub")
	if err != nil {
		t.Fatal(err)
	}
	other, err := w.Join(ctx, Character{ID: "b", Name: "B"}, "hub")
	if err != nil {
		t.Fatal(err)
	}
	if err = w.Interact(ctx, a, "cafe:cafe_sofa:left"); err != nil {
		t.Fatal(err)
	}
	if err = w.Interact(ctx, other, "cafe:cafe_sofa:right"); err != nil {
		t.Fatal(err)
	}
	dead, stop := context.WithCancel(ctx)
	stop()
	if err = w.Stand(dead, a); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled action accepted", err)
	}
	if err = w.Interact(ctx, other, "cafe:cafe_sofa:left"); !errors.Is(err, ErrSeatOccupied) {
		t.Fatal("cancellation released seat", err)
	}
	if err = w.Stand(ctx, a); err != nil {
		t.Fatal(err)
	}
	if err = w.Interact(ctx, other, "cafe:cafe_sofa:left"); err != nil {
		t.Fatal(err)
	}
}
