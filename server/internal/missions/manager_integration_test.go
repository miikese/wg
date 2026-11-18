package missions

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/project-mission/project-mission/server/internal/protocol"
)

func stateUntil(ctx context.Context, t *testing.T, h *Handle, state string) State {
	t.Helper()
	for {
		select {
		case s, ok := <-h.Messages():
			if !ok {
				t.Fatal("mission channel closed before", state)
			}
			if s.Lifecycle == state {
				return s
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}
func released(t *testing.T, m *Manager, p string) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for m.Has(p) {
		if time.Now().After(deadline) {
			t.Fatal("instance not reclaimed")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
func TestMissionLifecycleReconnectAndFailures(t *testing.T) {
	ctx, s, p, c := missionDB(t)
	d := delivery(t)
	d.BriefingMS = 50
	d.CleanupMS = 100
	d.FailConditions.DisconnectGraceMS = 150
	d.FailConditions.LobbyTimeoutMS = 300
	restricted := delivery(t)
	restricted.ID = "level_only"
	restricted.MinLevel = 2
	night := delivery(t)
	night.ID = "night_only"
	night.TimeOfDay = []string{"night"}
	partner := delivery(t)
	partner.ID = "partner_only"
	partner.Type = "partner"
	partner.MinPlayers = 2
	partner.MaxPlayers = 2
	m, err := NewManager(ctx, s, fixedClock{"day"}, slog.New(slog.NewTextHandler(io.Discard, nil)), []Definition{d, restricted, night, partner}, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	board, _, err := m.Board(ctx, p, c)
	if err != nil || len(board) != 1 || board[0].ID != d.ID {
		t.Fatal("board filters", board, err)
	}
	for _, id := range []string{restricted.ID, night.ID, partner.ID, "unknown"} {
		if _, err := m.Start(ctx, p, c, id); !errors.Is(err, ErrUnavailable) {
			t.Fatal("admission bypass", id, err)
		}
	}
	h, err := m.Start(ctx, p, c, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	initial := stateUntil(ctx, t, h, "lobby")
	var otherPlayer, otherCharacter string
	if err := s.db.QueryRow(ctx, "INSERT INTO players(email,password_hash) VALUES ('other@example.com','hash') RETURNING id::text").Scan(&otherPlayer); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow(ctx, "INSERT INTO characters(player_id,name) VALUES ($1,'OtherRunner') RETURNING id::text", otherPlayer).Scan(&otherCharacter); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Start(ctx, otherPlayer, otherCharacter, d.ID); !errors.Is(err, ErrUnavailable) {
		t.Fatal("instance capacity bypass", err)
	}
	if _, err := m.Start(ctx, p, c, d.ID); !errors.Is(err, ErrActive) {
		t.Fatal("duplicate run", err)
	}
	if _, err := m.Attach(ctx, p, c); !errors.Is(err, ErrActive) {
		t.Fatal("duplicate connection", err)
	}
	if _, err := m.Attach(ctx, c, c); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign reconnect", err)
	}
	if err := h.Ready(ctx); err != nil {
		t.Fatal(err)
	}
	stateUntil(ctx, t, h, "briefing")
	stateUntil(ctx, t, h, "running")
	if err := h.Interact(ctx, "collect"); !errors.Is(err, ErrObjective) {
		t.Fatal("interaction range", err)
	}
	if err := h.Input(ctx, protocol.Vector{X: 1}, 1); err != nil {
		t.Fatal(err)
	}
	h.Detach(ctx)
	resumed, err := m.Attach(ctx, p, c)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := stateUntil(ctx, t, resumed, "running")
	if snapshot.RunID != initial.RunID || snapshot.LastSeq != 1 {
		t.Fatal("reconnect lost state", snapshot)
	}
	h.Detach(ctx) // Old socket cannot release a replacement lease.
	if err := resumed.Input(ctx, protocol.Vector{}, 2); err != nil {
		t.Fatal(err)
	}
	resumed.Detach(ctx)
	time.Sleep(350 * time.Millisecond)
	// The failed instance is either retained or already cleaned up, both prohibit rewards.
	if m.Has(p) {
		failed, err := m.Attach(ctx, p, c)
		if err != nil {
			t.Fatal(err)
		}
		terminal := stateUntil(ctx, t, failed, "fail")
		if terminal.Failure != "disconnect_timeout" {
			t.Fatal(terminal)
		}
		if err := failed.Leave(ctx); err != nil && !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	}
	released(t, m, p)
	assertRewards(ctx, t, s, p, c, 0, 0, 0)
	h, err = m.Start(ctx, p, c, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	failure := stateUntil(ctx, t, h, "fail")
	if failure.Failure != "lobby_timeout" {
		t.Fatal(failure)
	}
	stateUntil(ctx, t, h, "cleanup")
	released(t, m, p)
	h, err = m.Start(ctx, p, c, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	stateUntil(ctx, t, h, "lobby")
	if err := h.Leave(ctx); err != nil && !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	released(t, m, p)
	assertRewards(ctx, t, s, p, c, 0, 0, 0)
	// A short gameplay timer is authoritative even when a socket remains connected.
	d.FailConditions.TimeLimitMS = 100
	m.Close()
	m2, err := NewManager(ctx, s, fixedClock{"day"}, slog.New(slog.NewTextHandler(io.Discard, nil)), []Definition{d}, 1)
	if err != nil {
		t.Fatal(err)
	}
	h, err = m2.Start(ctx, p, c, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	stateUntil(ctx, t, h, "lobby")
	if err := h.Ready(ctx); err != nil {
		t.Fatal(err)
	}
	failure = stateUntil(ctx, t, h, "fail")
	if failure.Failure != "time_limit" {
		t.Fatal(failure)
	}
	m2.Close()
	if _, err := m2.Start(ctx, p, c, d.ID); !errors.Is(err, ErrUnavailable) {
		t.Fatal("start after shutdown", err)
	}
	assertRewards(ctx, t, s, p, c, 0, 0, 0)
	// Filter and admission both read the latest owned level and shared clock phase.
	m3, err := NewManager(ctx, s, fixedClock{"night"}, slog.New(slog.NewTextHandler(io.Discard, nil)), []Definition{restricted, night}, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer m3.Close()
	board, _, err = m3.Board(ctx, p, c)
	if err != nil || len(board) != 1 || board[0].ID != night.ID {
		t.Fatal("night board filter", board, err)
	}
	if _, err := s.db.Exec(ctx, "UPDATE characters SET level=2 WHERE id=$1", c); err != nil {
		t.Fatal(err)
	}
	board, _, err = m3.Board(ctx, p, c)
	if err != nil || len(board) != 2 {
		t.Fatal("fresh level filter", board, err)
	}
	if _, err := s.db.Exec(ctx, "UPDATE characters SET level=1 WHERE id=$1", c); err != nil {
		t.Fatal(err)
	}
	if _, err := m3.Start(ctx, p, c, restricted.ID); !errors.Is(err, ErrUnavailable) {
		t.Fatal("stale level board bypass", err)
	}
	h, err = m3.Start(ctx, p, c, night.ID)
	if err != nil {
		t.Fatal("night admission", err)
	}
	stateUntil(ctx, t, h, "lobby")
	if err := h.Leave(ctx); err != nil {
		t.Fatal(err)
	}
	released(t, m3, p)
}
