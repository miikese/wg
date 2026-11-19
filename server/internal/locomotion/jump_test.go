package locomotion

import (
	"math"
	"testing"
)

func TestJumpArcAndLanding(t *testing.T) {
	c := JumpConfig{Speed: 6, Gravity: 20}
	f := c.Launch(Flight{})
	peak := 0.0
	for tick := 1; tick <= 20; tick++ {
		// Even a press every tick cannot boost an airborne jump.
		if tick < 10 && c.Launch(f) != f {
			t.Fatal("airborne press boosted velocity")
		}
		f = c.Advance(f, 0.05)
		peak = math.Max(peak, f.Height)
		if tick == 6 && (math.Abs(f.Height-0.9) > 1e-9 || math.Abs(f.Velocity) > 1e-9) {
			t.Fatalf("wrong apex: %+v", f)
		}
		if tick >= 13 && f != (Flight{}) {
			t.Fatal("landing failed to reset height/velocity")
		}
	}
	if math.Abs(peak-0.9) > 1e-9 {
		t.Fatal("wrong jump height", peak)
	}
}

func TestJumpContentValidation(t *testing.T) {
	for _, c := range []JumpConfig{{}, {Speed: 6, Gravity: 20}} {
		if err := c.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []JumpConfig{{Speed: -1, Gravity: 20}, {Speed: 6}, {Gravity: 20}, {Speed: math.NaN(), Gravity: 20}, {Speed: 6, Gravity: math.Inf(1)}, {Speed: 20, Gravity: 1}, {Speed: 6, Gravity: 0.5}, {Speed: 21, Gravity: 100}} {
		if c.Validate() == nil {
			t.Fatalf("unsafe jump content accepted: %+v", c)
		}
	}
	if (JumpConfig{}).Launch(Flight{}) != (Flight{}) {
		t.Fatal("omitted content enabled jumping")
	}
}
