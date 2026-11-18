package missions

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
)

func TestPartnerQueueInvitationsAndReconnect(t *testing.T) {
	ctx, s, p, c := missionDB(t)
	p2, c2 := secondRunner(t, s)
	d := nightDelivery(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	m, err := NewManager(ctx, s, fixedClock{"night"}, logger, []Definition{d}, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	a, err := m.StartPartner(ctx, p, c, d.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.StartPartner(ctx, p, c, d.ID, ""); !errors.Is(err, ErrActive) {
		t.Fatal("duplicate queue", err)
	}
	if err := a.Ready(ctx); err != nil {
		t.Fatal(err)
	}
	// A canceled reservation must leave the original queue matchable.
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	m.mu.Lock()
	m.waiting[0].joining = true
	m.partners[p2] = a.partner
	m.mu.Unlock()
	if _, err := m.joinPartner(canceled, a.partner, p2, c2); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled pairing", err)
	}
	b, err := m.StartPartner(ctx, p2, c2, d.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Ready(ctx); err != nil {
		t.Fatal(err)
	}
	first := stateUntil(ctx, t, a, "running")
	second := stateUntil(ctx, t, b, "running")
	if first.RunID != second.RunID || first.Role == second.Role || len(first.Participants) != 2 {
		t.Fatal("not shared", first, second)
	}
	if _, err := m.Attach(ctx, p2, c2); !errors.Is(err, ErrActive) {
		t.Fatal("duplicate lease", err)
	}
	if _, err := m.Attach(ctx, p2, c); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign character", err)
	}
	if err := b.Input(ctx, first.Position, 1); err != nil {
		t.Fatal(err)
	}
	b.Detach(ctx)
	resumed, err := m.Attach(ctx, p2, c2)
	if err != nil {
		t.Fatal(err)
	}
	r := stateUntil(ctx, t, resumed, "running")
	if r.RunID != first.RunID || r.LastSeq != 1 || r.Role != second.Role {
		t.Fatal("lost reconnect state", r)
	}
	b.Detach(ctx)
	if err := resumed.Input(ctx, first.Position, 2); err != nil {
		t.Fatal("stale detach", err)
	}
	if err := a.Leave(ctx); err != nil {
		t.Fatal(err)
	}
	released(t, m, p)
	released(t, m, p2)
	assertRewards(ctx, t, s, p, c, 0, 0, 0)
	assertRewards(ctx, t, s, p2, c2, 0, 0, 0)
	a, err = m.StartPartner(ctx, p, c, d.ID, c2)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Invitations(c)) != 0 || len(m.Invitations(c2)) != 1 || m.Invitations(c2)[0].InviterID != c {
		t.Fatal("invitation visibility")
	}
	if _, err := m.AcceptPartner(ctx, p2, c, "wrong"); !errors.Is(err, ErrNotFound) {
		t.Fatal("forged acceptance", err)
	}
	b, err = m.AcceptPartner(ctx, p2, c2, c)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Invitations(c2)) != 0 {
		t.Fatal("consumed invitation visible")
	}
	if err := a.Ready(ctx); err != nil {
		t.Fatal(err)
	}
	if err := b.Ready(ctx); err != nil {
		t.Fatal(err)
	}
	stateUntil(ctx, t, a, "running")
	if err := b.Leave(ctx); err != nil {
		t.Fatal(err)
	}
	released(t, m, p)
	released(t, m, p2)
	if _, err := m.StartPartner(ctx, p, c, d.ID, c); !errors.Is(err, ErrUnavailable) {
		t.Fatal("self invite", err)
	}
	if _, err := m.AcceptPartner(ctx, p2, c2, c); !errors.Is(err, ErrNotFound) {
		t.Fatal("stale invitation", err)
	}
	m.Close()
	if _, err := m.StartPartner(ctx, p, c, d.ID, ""); !errors.Is(err, ErrUnavailable) {
		t.Fatal("shutdown queue", err)
	}
	day, err := NewManager(ctx, s, fixedClock{"day"}, logger, []Definition{d}, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer day.Close()
	board, _, err := day.Board(ctx, p, c)
	if err != nil || len(board) != 0 {
		t.Fatal("day board", board, err)
	}
	if _, err := day.StartPartner(ctx, p, c, d.ID, ""); !errors.Is(err, ErrUnavailable) {
		t.Fatal("day admission", err)
	}
}
