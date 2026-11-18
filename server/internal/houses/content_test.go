package houses

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestContentValidation(t *testing.T) {
	c, err := Load("../../../content/houses")
	if err != nil {
		t.Fatal(err)
	}
	good := c.Layouts[c.Starter]
	for _, mutate := range []func(*Layout){
		func(l *Layout) { l.ID = "house:forged" }, func(l *Layout) { l.Speed = math.NaN() },
		func(l *Layout) { l.Mirror.Position.X = 100 }, func(l *Layout) { l.Exit.Radius = 0 },
		func(l *Layout) { l.Spawn.X = 7 }, func(l *Layout) { l.Min = l.Max },
	} {
		l := good
		mutate(&l)
		if l.Validate() == nil {
			t.Fatalf("accepted invalid layout: %+v", l)
		}
	}
	raw, err := os.ReadFile("../../../content/houses/starter.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{string(raw) + "{}", `{"id":"bad","unknown":true}`} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "bad.json"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(dir); err == nil {
			t.Fatal("accepted bad JSON")
		}
	}
	if _, err := Load(t.TempDir()); err == nil {
		t.Fatal("accepted empty content")
	}
}
