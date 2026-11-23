package combat

import (
	"math"
	"testing"
)

func TestPelletPatternConservesCartridgeDamageAndSpreads(t *testing.T) {
	w := Weapon{Damage: 70, Pellets: 8, PelletSpread: .035, Range: 50}
	surfaces := []Surface{{ID: "target", Material: "target", Center: Point{Z: -4}, Half: Point{X: 2, Y: 2, Z: .01}}}
	materials := []Material{{ID: "target", Resistance: 1}}
	rays, impacts := TracePattern(Point{}, 0, 0, 7, w, surfaces, materials)
	if len(rays) != 8 || len(impacts) != 8 {
		t.Fatalf("pellet counts: %d rays, %d impacts", len(rays), len(impacts))
	}
	damage := 0
	for _, impact := range impacts {
		damage += impact.Damage
	}
	if damage != 70 {
		t.Fatalf("one cartridge dealt %d damage instead of 70", damage)
	}
	for i, ray := range rays {
		if math.Abs(ray.Length()-1) > 1e-10 || i > 0 && ray == rays[0] {
			t.Fatal("invalid or collapsed pellet pattern", ray)
		}
	}
	_, repeated := TracePattern(Point{}, 0, 0, 7, w, surfaces, materials)
	if len(repeated) != len(impacts) || repeated[1].Position != impacts[1].Position {
		t.Fatal("pattern is not reproducible from the accepted server sequence")
	}
}

func TestRiflesKeepSingleRayAndCoverBlocksPellets(t *testing.T) {
	w := Weapon{Damage: 25, Range: 50}
	rays, impacts := TracePattern(Point{}, 0, 0, 1, w, nil, nil)
	if len(rays) != 1 || len(impacts) != 0 {
		t.Fatal("legacy rifle ray changed")
	}
	w.Pellets, w.PelletSpread = 8, .035
	surfaces := []Surface{{ID: "wall", Material: "concrete", Center: Point{Z: -2}, Half: Point{X: 3, Y: 3, Z: .2}}, {ID: "target", Material: "target", Center: Point{Z: -4}, Half: Point{X: 3, Y: 3, Z: .1}}}
	_, impacts = TracePattern(Point{}, 0, 0, 1, w, surfaces, []Material{{ID: "concrete", Resistance: 1000}, {ID: "target", Resistance: 1}})
	for _, impact := range impacts {
		if impact.ID != "wall" {
			t.Fatal("pellet passed through solid cover")
		}
	}
}
