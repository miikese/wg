package skills

import (
	"os"
	"path/filepath"
	"testing"
)

func testTree(t *testing.T) *Tree {
	t.Helper()
	tree, err := LoadTree(filepath.Join("..", "..", "..", "content", "skills.json"))
	if err != nil {
		t.Fatalf("load skills tree: %v", err)
	}
	return tree
}

func TestLoadTreeRejectsUnknownFields(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "skills.json")
	good := `{"categories":["combat"],"skills":[{"id":"steady_hands","category":"combat","name":"Steady Hands","description":"d","max_level":5,"unlock_level":1,"effect":"aim_spread_multiplier","per_level":0.03}]}`
	if err := os.WriteFile(path, []byte(good), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadTree(path); err != nil {
		t.Fatalf("valid tree rejected: %v", err)
	}
	bad := `{"categories":["combat"],"skills":[{"id":"steady_hands","category":"combat","name":"Steady Hands","description":"d","max_level":5,"unlock_level":1,"effect":"aim_spread_multiplier","per_level":0.03,"bogus":1}]}`
	if err := os.WriteFile(path, []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadTree(path); err == nil {
		t.Fatal("expected rejection of unknown field")
	}
}

func TestLevelFromXP(t *testing.T) {
	cases := []struct {
		xp    int64
		level int
	}{
		{0, 1}, {119, 1}, {120, 2}, {120 + 240, 3}, {5000, 9},
	}
	for _, c := range cases {
		if got := LevelFromXP(c.xp); got != c.level {
			t.Errorf("LevelFromXP(%d)=%d, want %d", c.xp, got, c.level)
		}
	}
}

func TestProgressionApplyXPRanksAndEffects(t *testing.T) {
	tree := testTree(t)
	p := &Progression{AccountID: "a1"}
	// No points before any XP/level.
	p.ApplyXP(120) // level 2
	if p.Level != 2 {
		t.Fatalf("level = %d, want 2", p.Level)
	}
	if p.PointsAvailable() != 2 {
		t.Fatalf("points = %d, want 2", p.PointsAvailable())
	}
	if ok, err := p.CanRank("steady_hands", tree); !ok || err != nil {
		t.Fatalf("steady_hands should be rankable: ok=%v err=%v", ok, err)
	}
	if err := p.RankUp("steady_hands", tree); err != nil {
		t.Fatal(err)
	}
	if got := tree.EffectValue(EffectAimSpread, p); got != 0.97 {
		t.Fatalf("aim spread = %.3f, want 0.97", got)
	}
	if got := tree.EffectValue(EffectSpeed, p); got != 1 {
		t.Fatalf("speed = %.3f, want 1", got)
	}
	// Bounded by max rank: grant plenty of levels, then all ranks fit.
	for p.Level < 8 {
		p.ApplyXP(500)
	}
	for p.PointsAvailable() > 0 {
		if err := p.RankUp("steady_hands", tree); err != nil {
			break
		}
	}
	if p.Ranks["steady_hands"] != tree.MaxLevel("steady_hands") {
		t.Fatalf("rank = %d, want %d", p.Ranks["steady_hands"], tree.MaxLevel("steady_hands"))
	}
	// Multiple skills stack.
	p2 := &Progression{}
	p2.XP = 5000
	p2.Level = LevelFromXP(p2.XP)
	p2.Ranks = map[string]int{"spring_step": 3}
	if got := tree.EffectValue(EffectSpeed, p2); got != 1.06 {
		t.Fatalf("speed = %.3f, want 1.06", got)
	}
}

func TestEffectClamping(t *testing.T) {
	tree := testTree(t)
	p := &Progression{Ranks: map[string]int{"silent_step": 20}}
	// Even an out-of-range content rank must not drive a multiplier to zero.
	if got := tree.EffectValue(EffectNoise, p); got < 0.35 || got > 1 {
		t.Fatalf("noise multiplier out of safe range: %v", got)
	}
}

func TestLoadRealTreeIntegrity(t *testing.T) {
	tree := testTree(t)
	if len(tree.Categories) != 3 || len(tree.Skills) == 0 {
		t.Fatalf("unexpected tree shape: %d cats, %d skills", len(tree.Categories), len(tree.Skills))
	}
	for _, s := range tree.Skills {
		if !ValidCategory(s.Category) || !ValidEffect(Effect(s.Effect)) {
			t.Errorf("skill %q invalid", s.ID)
		}
	}
}
