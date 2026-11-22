package combat

import (
	"fmt"
	"math"
	"testing"
)

func TestMaterialThicknessAndRemainingDamage(t *testing.T) {
	materials := []Material{{ID: "glass", Resistance: 1, Penetrable: true}, {ID: "wood", Resistance: 3, Penetrable: true}, {ID: "metal", Resistance: 24, Penetrable: true}, {ID: "concrete", Resistance: 100}}
	weapon := Weapon{Range: 100, Damage: 50, Penetration: 1.5}
	target := Surface{ID: "target", Material: "target", Center: Point{Z: -10}, Radius: .3}
	for _, tc := range []struct {
		material  string
		thickness float64
		passes    bool
	}{{"glass", .03, true}, {"wood", .2, true}, {"wood", 1, false}, {"metal", .02, true}, {"metal", .2, false}, {"concrete", .01, false}, {"unknown", .01, false}} {
		t.Run(fmt.Sprintf("%s/%g", tc.material, tc.thickness), func(t *testing.T) {
			wall := Surface{ID: "wall", Material: tc.material, Center: Point{Z: -5}, Half: Point{X: 2, Y: 2, Z: tc.thickness / 2}}
			impacts := Trace(Point{}, Point{Z: -1}, weapon, []Surface{target, wall}, materials)
			if len(impacts) == 0 || impacts[0].ID != "wall" || impacts[0].Penetrated != tc.passes {
				t.Fatal(impacts)
			}
			if tc.passes && (len(impacts) != 2 || impacts[1].ID != "target" || impacts[1].Damage >= weapon.Damage) {
				t.Fatal("missing attenuation", impacts)
			}
			if !tc.passes && len(impacts) != 1 {
				t.Fatal("blocked material passed bullet", impacts)
			}
		})
	}
	hits := Intersections(Point{Y: 1}, Point{Z: -1}, 100, []Surface{{ID: "rotated", Center: Point{Z: -5, Y: 1}, Half: Point{X: 2, Y: 1, Z: .1}, Yaw: math.Pi / 4}})
	if len(hits) != 1 || math.Abs(hits[0].Exit-hits[0].Distance-.2/math.Cos(math.Pi/4)) > 1e-8 || hits[0].Normal.Length() < .99 {
		t.Fatal(hits)
	}
}

func TestInsideSurfaceImpactsKeepAUnitNormal(t *testing.T) {
	for _, surface := range []Surface{{ID: "target", Radius: .4}, {ID: "box", Half: Point{X: 1, Y: 1, Z: 1}}} {
		hits := Intersections(Point{}, Point{Z: -1}, 20, []Surface{surface})
		if len(hits) != 1 || hits[0].Distance != 0 || hits[0].Normal.Length() < .99 {
			t.Fatal("inside impact had no valid decal normal", hits)
		}
	}
}
