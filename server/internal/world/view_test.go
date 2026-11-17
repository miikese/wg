package world

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/project-mission/project-mission/server/internal/protocol"
)

func TestViewCopiesAllZonesWithoutChangingMembership(t *testing.T) {
	w, now := testWorld(t)
	a := joinTest(t, w, "a", now)
	b := joinTest(t, w, "b", now)
	w.zones["hub"].players["b"].entity.Position = protocol.Vector{X: 200, Z: 200}
	cfg := w.zones["hub"].cfg
	cfg.ID = "empty"
	w.zones[cfg.ID] = &zone{cfg: cfg, players: make(map[string]*player)}
	view := w.view(now)
	if view.PlayerCount != 2 || len(view.Zones) != 2 || view.Zones[0].ID != "empty" || len(view.Zones[0].Entities) != 0 || len(view.Zones[1].Entities) != 2 {
		t.Fatalf("view excluded distant players or empty zones: %+v", view)
	}
	if view.Time != w.clock.At(now) || view.Zones[1].SnapshotHz != cfg.SnapshotHz {
		t.Fatal("view did not use the server clock and content")
	}
	view.Zones[1].Entities[0].Position.X = 400
	if w.zones["hub"].players["a"].entity.Position.X != 0 || len(w.active) != 2 || len(a.messages) != 0 || len(b.messages) != 0 {
		t.Fatal("inspection mutated gameplay or subscribed to updates")
	}
}

func TestInspectLifecycle(t *testing.T) {
	content := testContent(t)
	clock, err := NewClock(time.Now(), 24*time.Minute, content.Clock)
	if err != nil {
		t.Fatal(err)
	}
	w, err := Start(context.Background(), content, clock)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := w.Join(ctx, Character{ID: "player", Name: "Player"}, "hub"); err != nil {
		t.Fatal(err)
	}
	view, err := w.Inspect(ctx)
	if err != nil || view.PlayerCount != 1 {
		t.Fatalf("inspect: %+v %v", view, err)
	}
	cancel()
	if _, err := w.Inspect(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
	w.Close()
	if _, err := w.Inspect(context.Background()); !errors.Is(err, ErrClosed) {
		t.Fatalf("closed world: %v", err)
	}
}
