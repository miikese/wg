package world

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/project-mission/project-mission/server/internal/protocol"
)

func testContent(t *testing.T) Content {
	t.Helper()
	c, err := LoadContent("../../../content/world.json")
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func testWorld(t *testing.T) (*World, time.Time) {
	t.Helper()
	c := testContent(t)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	clock, err := NewClock(now, 24*time.Minute, c.Clock)
	if err != nil {
		t.Fatal(err)
	}
	w := &World{zones: make(map[string]*zone), active: make(map[string]*Subscription), clock: clock, lastTick: now, lastClock: now}
	for _, cfg := range c.Zones {
		cfg.SnapshotHz = 20
		w.zones[cfg.ID] = &zone{cfg: cfg, players: make(map[string]*player)}
	}
	return w, now
}
func joinTest(t *testing.T, w *World, id string, now time.Time) *Subscription {
	t.Helper()
	r := w.apply(command{ctx: context.Background(), kind: "join", zone: "hub", character: Character{ID: id, Name: id}}, now)
	if r.err != nil {
		t.Fatal(r.err)
	}
	<-r.sub.messages
	<-r.sub.messages
	return r.sub
}
func drain(s *Subscription) []protocol.ServerMessage {
	var messages []protocol.ServerMessage
	for {
		select {
		case m, ok := <-s.messages:
			if !ok {
				return messages
			}
			messages = append(messages, m)
		default:
			return messages
		}
	}
}

func TestMovementAuthority(t *testing.T) {
	w, now := testWorld(t)
	s := joinTest(t, w, "self", now)
	// One hundred inputs between ticks still allow only one speed-capped step.
	for seq := uint64(1); seq <= 100; seq++ {
		if r := w.apply(command{ctx: context.Background(), kind: "input", sub: s, move: protocol.Vector{X: 1, Z: 1}, seq: seq}, now); r.err != nil {
			t.Fatal(r.err)
		}
	}
	w.step(now.Add(TickInterval))
	p := w.zones["hub"].players["self"]
	distance := math.Hypot(p.entity.Position.X, p.entity.Position.Z)
	if math.Abs(distance-0.3) > 1e-9 {
		t.Fatalf("speed cap: %v", distance)
	}
	m := <-s.messages
	if m.Type != "delta" || m.LastSeq != 100 || len(m.Updated) != 1 {
		t.Fatalf("acknowledgment: %+v", m)
	}
	for _, tc := range []struct {
		move protocol.Vector
		seq  uint64
		want error
	}{
		{protocol.Vector{X: 1}, 100, ErrSequence}, {protocol.Vector{X: 2}, 101, ErrInput}, {protocol.Vector{X: math.NaN()}, 101, ErrInput},
	} {
		if r := w.apply(command{ctx: context.Background(), kind: "input", sub: s, move: tc.move, seq: tc.seq}, now); !errors.Is(r.err, tc.want) {
			t.Fatalf("validation: %v", r.err)
		}
	}
	p.entity.Position = protocol.Vector{X: 499.9, Z: 499.9}
	w.step(now.Add(2 * TickInterval))
	if p.entity.Position.X != 500 || p.entity.Position.Z != 500 {
		t.Fatalf("bounds: %+v", p.entity.Position)
	}
	old := p.entity.Position
	w.step(now.Add(time.Second))
	if p.entity.Position != old {
		t.Fatal("stale input moved player")
	}
}

func TestFacingAuthorityPublishesTurnsAtBoundsAndRetainsStop(t *testing.T) {
	w, now := testWorld(t)
	s := joinTest(t, w, "self", now)
	p := w.zones["hub"].players["self"]
	p.entity.Position = w.zones["hub"].cfg.Bounds.Max
	for i, move := range []protocol.Vector{{X: 1}, {Z: 1}, {}, {X: -1, Z: -1}} {
		at := now.Add(time.Duration(i+1) * TickInterval)
		before := p.entity.Position
		if r := w.apply(command{ctx: context.Background(), kind: "input", sub: s, move: move, seq: uint64(i + 1)}, at); r.err != nil {
			t.Fatal(r.err)
		}
		w.step(at)
		want := []float64{-math.Pi / 2, -math.Pi, -math.Pi, math.Pi / 4}[i]
		if math.Abs(p.entity.Yaw-want) > 1e-9 {
			t.Fatalf("facing %d: got %v, want %v", i, p.entity.Yaw, want)
		}
		m := <-s.messages
		if i < 2 && (p.entity.Position != before || len(m.Updated) != 1 || m.Updated[0].Yaw != want) {
			t.Fatalf("stationary turn must be published: %+v", m)
		}
	}
	w.step(now.Add(time.Second))
	if p.entity.Yaw != math.Pi/4 {
		t.Fatal("expired input changed facing")
	}
}

func TestInterestEnterExitAndLeave(t *testing.T) {
	w, now := testWorld(t)
	a := joinTest(t, w, "a", now)
	b := joinTest(t, w, "b", now)
	far := joinTest(t, w, "far", now)
	w.step(now)
	drain(a)
	drain(b)
	drain(far)
	z := w.zones["hub"]
	z.players["b"].entity.Position = protocol.Vector{X: 32}
	z.players["far"].entity.Position = protocol.Vector{X: 200}
	w.step(now.Add(TickInterval))
	msgs := drain(a)
	m := msgs[0]
	if !reflect.DeepEqual(m.Removed, []string{"far"}) || len(m.Updated) != 1 || m.Updated[0].ID != "b" {
		t.Fatalf("nearby filtering: %+v", m)
	}
	z.players["far"].entity.Position = protocol.Vector{X: -32}
	w.step(now.Add(2 * TickInterval))
	m = drain(a)[0]
	if len(m.Added) != 1 || m.Added[0].ID != "far" {
		t.Fatalf("interest entry: %+v", m)
	}
	z.players["far"].entity.Position = protocol.Vector{X: -65}
	w.step(now.Add(3 * TickInterval))
	m = drain(a)[0]
	if !reflect.DeepEqual(m.Removed, []string{"far"}) {
		t.Fatalf("interest exit: %+v", m)
	}
	w.remove(b)
	w.step(now.Add(4 * TickInterval))
	m = drain(a)[0]
	if !reflect.DeepEqual(m.Removed, []string{"b"}) {
		t.Fatalf("leave: %+v", m)
	}
	w.remove(far)
	// A stale subscription must not remove a newly rejoined character.
	b2 := joinTest(t, w, "b", now)
	w.remove(b)
	if w.active["b"] != b2 {
		t.Fatal("stale leave removed rejoin")
	}
}

func TestGridExactRadiusAndNegativeCells(t *testing.T) {
	g := newGrid(32)
	for id, pos := range map[string]protocol.Vector{"self": {X: -32, Z: -32}, "edge": {X: 32, Z: -32}, "outside": {X: 32.001, Z: -32}, "corner": {X: 20, Z: 20}} {
		g.add(&player{entity: protocol.Entity{ID: id, Position: pos}})
	}
	nearby := g.nearby(protocol.Vector{X: -32, Z: -32}, 64)
	if len(nearby) != 2 || nearby[0].ID != "edge" || nearby[1].ID != "self" {
		t.Fatalf("radius filtering: %+v", nearby)
	}
}

func TestMembershipAndBackpressure(t *testing.T) {
	w, now := testWorld(t)
	s := joinTest(t, w, "one", now)
	if r := w.apply(command{ctx: context.Background(), kind: "join", zone: "hub", character: Character{ID: "one", Name: "one"}}, now); !errors.Is(r.err, ErrJoined) {
		t.Fatal(r.err)
	}
	w.zones["hub"].cfg.MaxPlayers = 1
	if r := w.apply(command{ctx: context.Background(), kind: "join", zone: "hub", character: Character{ID: "two", Name: "two"}}, now); !errors.Is(r.err, ErrCapacity) {
		t.Fatal(r.err)
	}
	if r := w.apply(command{ctx: context.Background(), kind: "join", zone: "missing", character: Character{ID: "two", Name: "two"}}, now); !errors.Is(r.err, ErrZone) {
		t.Fatal(r.err)
	}
	for i := 0; i < 65; i++ {
		w.send(s, protocol.ServerMessage{Type: "delta"})
	}
	if len(w.active) != 0 {
		t.Fatal("slow consumer retained")
	}
	drain(s)
	if _, ok := <-s.messages; ok {
		t.Fatal("slow consumer channel not closed")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if r := w.apply(command{ctx: cancelled, kind: "join", zone: "hub", character: Character{ID: "one", Name: "one"}}, now); !errors.Is(r.err, context.Canceled) {
		t.Fatal(r.err)
	}
}

func TestWorldLoopLifecycle(t *testing.T) {
	c := testContent(t)
	clock, err := NewClock(time.Now(), 24*time.Minute, c.Clock)
	if err != nil {
		t.Fatal(err)
	}
	w, err := Start(context.Background(), c, clock)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	s, err := w.Join(ctx, Character{ID: "one", Name: "one"}, "hub")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		<-s.Messages()
	}
	if err := w.Input(ctx, s, protocol.Vector{X: 1}, 1); err != nil {
		t.Fatal(err)
	}
	select {
	case m := <-s.Messages():
		if m.Tick != 4 || m.LastSeq != 1 {
			t.Fatalf("first tick: %+v", m)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := w.Leave(ctx, s); err != nil {
		t.Fatal(err)
	}
	w.Close()
	if _, err := w.Join(ctx, Character{ID: "one", Name: "one"}, "hub"); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
}

func TestContentValidation(t *testing.T) {
	for _, mutate := range []func(*Content){
		func(c *Content) { c.Zones = nil }, func(c *Content) { c.Zones = append(c.Zones, c.Zones[0]) },
		func(c *Content) { c.Zones[0].Spawn.X = 501 }, func(c *Content) { c.Zones[0].Speed = -1 },
		func(c *Content) { c.Zones[0].CellSize = 0 }, func(c *Content) { c.Zones[0].InterestRadius = 1e6 },
		func(c *Content) { c.Clock.Day = c.Clock.Dawn }, func(c *Content) { c.Clock.Night = math.NaN() },
	} {
		c := testContent(t)
		mutate(&c)
		if c.Validate() == nil {
			t.Fatal("invalid content accepted")
		}
	}
	path := filepath.Join(t.TempDir(), "world.json")
	if err := os.WriteFile(path, []byte(`{"zones":[],"clock":{},"unexpected":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadContent(path); err == nil {
		t.Fatal("unknown content fields accepted")
	}
}

func TestClockConsistencyAndTransitions(t *testing.T) {
	c := testContent(t)
	epoch := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	clock, err := NewClock(epoch, 24*time.Minute, c.Clock)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		offset time.Duration
		day    int64
		phase  string
	}{
		{-time.Second, -1, "night"}, {0, 0, "night"}, {6 * time.Minute, 0, "dawn"}, {8 * time.Minute, 0, "day"},
		{18 * time.Minute, 0, "dusk"}, {20 * time.Minute, 0, "night"}, {30 * time.Minute, 1, "dawn"},
	} {
		now := epoch.Add(tc.offset)
		a, b := clock.At(now), clock.At(now)
		if a != b || a.Day != tc.day || a.Phase != tc.phase || a.Fraction < 0 || a.Fraction >= 1 {
			t.Fatalf("clock at %v: %+v", tc.offset, a)
		}
	}
	events := clock.Events(epoch, epoch.Add(24*time.Minute))
	if !reflect.DeepEqual(events, []string{"dawn", "day", "dusk", "night"}) {
		t.Fatalf("events: %v", events)
	}
	if len(clock.Events(epoch.Add(24*time.Minute), epoch.Add(24*time.Minute))) != 0 {
		t.Fatal("duplicate events")
	}
	w, now := testWorld(t)
	a := joinTest(t, w, "a", now)
	b := joinTest(t, w, "b", now)
	w.step(now.Add(6 * time.Minute))
	ma, mb := drain(a), drain(b)
	if len(ma) != 3 || ma[1].Event != "dawn" || ma[2].Type != "world_time" || *ma[2].Time != *mb[2].Time {
		t.Fatalf("clock broadcast: %+v %+v", ma, mb)
	}
}

func TestZonesDoNotLeakEntities(t *testing.T) {
	w, now := testWorld(t)
	a := joinTest(t, w, "a", now)
	other := w.zones["hub"].cfg
	other.ID = "other"
	w.zones[other.ID] = &zone{cfg: other, players: make(map[string]*player)}
	r := w.apply(command{ctx: context.Background(), kind: "join", zone: "other", character: Character{ID: "b", Name: "b"}}, now)
	if r.err != nil {
		t.Fatal(r.err)
	}
	snapshot := <-r.sub.messages
	if len(snapshot.Entities) != 1 || snapshot.Entities[0].ID != "b" {
		t.Fatal("cross-zone snapshot")
	}
	w.step(now.Add(TickInterval))
	m := drain(a)[0]
	if len(m.Added) != 0 || len(m.Updated) != 0 {
		t.Fatalf("cross-zone delta: %+v", m)
	}
}

func BenchmarkHundredPlayerTick(b *testing.B) {
	content, err := LoadContent("../../../content/world.json")
	if err != nil {
		b.Fatal(err)
	}
	now := time.Now()
	clock, err := NewClock(now, 24*time.Minute, content.Clock)
	if err != nil {
		b.Fatal(err)
	}
	cfg := content.Zones[0]
	w := &World{zones: map[string]*zone{cfg.ID: {cfg: cfg, players: make(map[string]*player)}}, active: make(map[string]*Subscription), clock: clock, lastTick: now, lastClock: now}
	for i := 0; i < 100; i++ {
		id := fmt.Sprintf("player%03d", i)
		r := w.apply(command{ctx: context.Background(), kind: "join", zone: cfg.ID, character: Character{ID: id, Name: id}}, now)
		if r.err != nil {
			b.Fatal(r.err)
		}
		drain(r.sub)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, p := range w.zones[cfg.ID].players {
			p.move = protocol.Vector{X: 1}
			p.inputAt = now
		}
		w.step(now)
		for _, s := range w.active {
			drain(s)
		}
	}
}

func TestContentRejectsInvalidSnapshotCadence(t *testing.T) {
	for _, hz := range []int{0, 3, 21} {
		c := testContent(t)
		c.Zones[0].SnapshotHz = hz
		if c.Validate() == nil {
			t.Fatalf("accepted snapshot_hz %d", hz)
		}
	}
}

func TestWeaponContentAuthorsDistinctHandlingProfiles(t *testing.T) {
	c, err := LoadContent("../../../content/world.json")
	if err != nil {
		t.Fatal(err)
	}
	weapons := c.Zones[0].Training.Weapons
	classes := map[string]bool{}
	profiles := map[string][6]float64{}
	for _, w := range weapons {
		classes[w.Class] = true
		if w.SwitchMS == 0 || w.AimSpreadMultiplier == 0 || w.RecoilRecoveryMS == 0 || w.MoveSpread == 0 || w.AirSpread == 0 || w.Spread == 0 {
			t.Fatalf("weapon %s missing explicit handling profile: %+v", w.ID, w)
		}
		profiles[w.ID] = [6]float64{w.Spread, w.MoveSpread, w.AirSpread, w.AimSpreadMultiplier, float64(w.SwitchMS), float64(w.RecoilRecoveryMS)}
	}
	if len(classes) != 7 {
		t.Fatalf("weapon classes = %d, want 7", len(classes))
	}
	// Each class's average profile must be distinct so tuning is class-driven.
	totals := map[string][6]float64{}
	counts := map[string]int{}
	for _, w := range weapons {
		p := profiles[w.ID]
		sum := totals[w.Class]
		for i := range p {
			sum[i] += p[i]
		}
		totals[w.Class] = sum
		counts[w.Class]++
	}
	seen := map[[6]float64]string{}
	for class, sum := range totals {
		var avg [6]float64
		for i := range sum {
			avg[i] = math.Round(sum[i]/float64(counts[class])*1e6) / 1e6
		}
		if other, ok := seen[avg]; ok {
			t.Fatalf("classes %s and %s share a handling profile %v", class, other, avg)
		}
		seen[avg] = class
	}
}
