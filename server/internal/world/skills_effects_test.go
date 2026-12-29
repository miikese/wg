package world

import (
	"context"
	"testing"

	"github.com/project-mission/project-mission/server/internal/combat"
	"github.com/project-mission/project-mission/server/internal/skills"
)

func testSkillsTree(t *testing.T) *skills.Tree {
	t.Helper()
	tree, err := skills.LoadTree("../../../content/skills.json")
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

// TestDeployAppliesSkillMaxHealth proves the deploy choke point feeds the
// character's progression into the additive max-health effect. A character
// with two ranks of margin_of_life (+6/rank) must deploy with +12 maximum
// health; a character whose progression is nil deploys at the content base.
func TestDeployAppliesSkillMaxHealth(t *testing.T) {
	w, now := testWorld(t)
	tree := testSkillsTree(t)
	w.skillTree = tree
	w.onSkills = func(characterID string) *skills.Progression {
		if characterID == "healthy" {
			return &skills.Progression{Ranks: map[string]int{"margin_of_life": 2}}
		}
		return nil
	}
	a := joinTest(t, w, "healthy", now)
	b := joinTest(t, w, "plain", now)
	z := w.zones[a.zone]
	base := z.cfg.Training.Rules.MaxHealth

	if r := w.apply(command{ctx: context.Background(), kind: "combat", sub: a, combat: combat.Intent{Action: "deploy"}}, now); r.err != nil {
		t.Fatal(r.err)
	}
	if r := w.apply(command{ctx: context.Background(), kind: "combat", sub: b, combat: combat.Intent{Action: "deploy"}}, now); r.err != nil {
		t.Fatal(r.err)
	}

	if got := z.players[a.character].entity.Health.Maximum; got != base+12 {
		t.Fatalf("skilled max health = %d, want %d (base %d + 2*6)", got, base+12, base)
	}
	if got := z.players[b.character].entity.Health.Maximum; got != base {
		t.Fatalf("identity max health = %d, want base %d", got, base)
	}
}

func TestSkillEffectsHelperIdentityAndClamps(t *testing.T) {
	w, now := testWorld(t)
	w.skillTree = testSkillsTree(t)
	w.onSkills = func(characterID string) *skills.Progression {
		if characterID == "marksman" {
			return &skills.Progression{Ranks: map[string]int{"steady_hands": 3}}
		}
		return nil
	}
	a := joinTest(t, w, "marksman", now)
	b := joinTest(t, w, "civilian", now)
	z := w.zones[a.zone]
	pMark := z.players[a.character]
	pCiv := z.players[b.character]

	// steady_hands per_level 0.03 -> rank 3 gives 1 - 0.09 = 0.91.
	if got, want := w.spreadFactor(pMark), 0.91; got != want {
		t.Fatalf("aim spread multiplier = %v, want %v", got, want)
	}
	// Nil progression means identity, never a nil-pointer or panic.
	if got := w.spreadFactor(pCiv); got != 1 {
		t.Fatalf("identity spread multiplier = %v, want 1", got)
	}
	if got := w.spreadFactor(nil); got != 1 {
		t.Fatalf("nil player spread multiplier = %v, want 1", got)
	}
	// maxHealthFor with nil progression returns the base unchanged.
	if got := w.maxHealthFor(pCiv, 100); got != 100 {
		t.Fatalf("identity max health = %d, want 100", got)
	}
	// A world without a skill tree (nil) must stay identity too.
	plain := &World{}
	if got := plain.spreadFactor(pMark); got != 1 {
		t.Fatalf("no-tree spread multiplier = %v, want 1 (no regression)", got)
	}
	if got := plain.maxHealthFor(pMark, 100); got != 100 {
		t.Fatalf("no-tree max health = %d, want 100 (no regression)", got)
	}
}
