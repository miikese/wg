package squad

import (
	"testing"
	"time"
)

func TestNewValidates(t *testing.T) {
	if _, err := New("s1", "", nil); err == nil {
		t.Fatal("empty members must fail")
	}
	if _, err := New("s1", "squad", []string{"a"}); err == nil {
		t.Fatal("1 member must fail")
	}
	if _, err := New("s1", "squad", []string{"a", "a"}); err == nil {
		t.Fatal("duplicate member must fail")
	}
	if _, err := New("s1", "squad", []string{"a", "b", "c", "d", "e", "f"}); err == nil {
		t.Fatal("6 members must fail")
	}
}

func TestRolesDeterministic(t *testing.T) {
	for _, n := range []int{2, 3, 4, 5} {
		ids := make([]string, n)
		for i := range ids {
			ids[i] = string(rune('a' + i))
		}
		one, err := New("g", "g", ids)
		if err != nil {
			t.Fatal(err)
		}
		two, _ := New("g", "g", ids)
		for i := range ids {
			if one.Members[i].Role != two.Members[i].Role {
				t.Fatalf("roles not deterministic at roster size %d", n)
			}
		}
		// Roster of 5: exactly two suppressors.
		if n == 5 {
			suppressors := 0
			for _, m := range one.Members {
				if m.Role == RoleSuppressor {
					suppressors++
				}
			}
			if suppressors != 2 {
				t.Fatalf("want 2 suppressors, got %d", suppressors)
			}
		}
	}
}

func TestAttackCap(t *testing.T) {
	g, err := New("g", "g", []string{"a", "b", "c", "d", "e"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if !g.ClaimAttack("a", "tgt", now) {
		t.Fatal("first claim denied")
	}
	if !g.ClaimAttack("b", "tgt", now) {
		t.Fatal("second claim denied")
	}
	if !g.ClaimAttack("c", "tgt", now) {
		t.Fatal("third claim denied")
	}
	// The cap counts members, never shots: repeated claims by the same member
	// keep the count at 3, holding the squad's fire discipline across ticks.
	if !g.ClaimAttack("a", "tgt", now.Add(time.Second)) {
		t.Fatal("still-attacking member must retain its own claim")
	}
	if n := g.AttackersOf("tgt"); n != 3 {
		t.Fatalf("attackers=%d want 3 after idempotent re-claim", n)
	}
	if g.ClaimAttack("d", "tgt", now) {
		t.Fatal("fourth attacker must be denied by cap")
	}
	if n := g.AttackersOf("tgt"); n != 3 {
		t.Fatalf("attackers=%d want 3", n)
	}
	g.Release("a", "tgt")
	if !g.ClaimAttack("d", "tgt", now) {
		t.Fatal("slot should free after release")
	}
	// A second target has its own independent cap.
	if !g.ClaimAttack("e", "tgt2", now) {
		t.Fatal("second target blocked by first")
	}
}

func TestSharedTargetMemoryAndCallouts(t *testing.T) {
	g, err := New("g", "g", []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	at := time.Unix(0, 0)
	g.Recall("a", "hostile1", 5, 5, at)
	id, x, z, _ := g.Target()
	if id != "hostile1" || x != 5 || z != 5 {
		t.Fatalf("shared target wrong: id=%s pos=%.0f,%.0f", id, x, z)
	}
	calls := g.Callouts()
	if len(calls) != 1 || calls[0].Text != "contact: hostile1" {
		t.Fatalf("expected one contact callout, got %+v", calls)
	}
	if len(g.Callouts()) != 0 {
		t.Fatal("callouts must drain after read")
	}
	g.ClearTarget(at.Add(time.Second))
	id, _, _, _ = g.Target()
	if id != "" {
		t.Fatal("target must clear")
	}
	calls = g.Callouts()
	if len(calls) != 1 || calls[0].Text != "target lost" {
		t.Fatalf("expected lost callout, got %+v", calls)
	}
	// Re-spotting the same target announces a fresh contact.
	g.Recall("b", "hostile1", 5, 5, at.Add(2*time.Second))
	if calls = g.Callouts(); len(calls) != 1 || calls[0].Text != "contact: hostile1" {
		t.Fatalf("expected a fresh contact callout, got %+v", calls)
	}
}

func TestUnknownMemberIgnored(t *testing.T) {
	g, err := New("g", "g", []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	g.Recall("outsider", "hostile", 0, 0, time.Now())
	if g.RoleOf("outsider") != RoleAdvancer {
		t.Fatal("outsider must default to advancer")
	}
	if id, _, _, _ := g.Target(); id != "" {
		t.Fatal("outsider must never set the squad target")
	}
}
