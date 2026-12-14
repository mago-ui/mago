package motion

import (
	"math"
	"testing"
	"time"
)

func TestCubicBezier(t *testing.T) {
	// The CSS "ease" curve at known points (from browsers).
	ease := CubicBezier{0.25, 0.1, 0.25, 1}
	for _, c := range []struct{ t, want float64 }{
		{0, 0}, {0.25, 0.4085}, {0.5, 0.8024}, {0.75, 0.9604}, {1, 1},
	} {
		if got := ease.At(c.t); math.Abs(got-c.want) > 0.001 {
			t.Errorf("ease(%g) = %.4f, want %.4f", c.t, got, c.want)
		}
	}
	// Monotonic for the M3 tokens.
	for _, c := range []Curve{Emphasized, EmphasizedDecelerate, EmphasizedAccelerate, Standard, StandardDecelerate, StandardAccelerate} {
		prev := -1.0
		for i := 0; i <= 100; i++ {
			v := c.At(float64(i) / 100)
			if v < prev-1e-9 {
				t.Errorf("%v not monotonic at %d", c, i)
				break
			}
			prev = v
		}
	}
}

func TestSpring(t *testing.T) {
	for _, s := range []Spring{SpatialFast, SpatialDefault, SpatialSlow, EffectsFast, EffectsDefault, EffectsSlow, ExpressiveSpatialFast, {2, 500}} {
		if s.At(0) != 0 {
			t.Errorf("%v starts at %g", s, s.At(0))
		}
		d := s.Duration()
		if d <= 0 || d > 2*time.Second {
			t.Errorf("%v settles in %v", s, d)
		}
		if v := s.At(d); math.Abs(v-1) > 1e-3 {
			t.Errorf("%v at %v is %g", s, d, v)
		}
		peak := 0.0
		for tt := time.Duration(0); tt < d; tt += time.Millisecond {
			peak = max(peak, s.At(tt))
		}
		if s.Damping >= 1 && peak > 1+1e-9 {
			t.Errorf("%v overshoots to %g", s, peak)
		}
		if s.Damping < 0.9 && peak <= 1.01 {
			t.Errorf("%v does not overshoot", s)
		}
	}
	if EffectsFast.Duration() >= EffectsSlow.Duration() {
		t.Error("fast springs are not faster")
	}
}

func TestTween(t *testing.T) {
	tw := Tween{Start: time.Second, Duration: Medium2, Curve: Linear}
	if tw.At(0) != 0 || tw.At(time.Second+150*time.Millisecond) != 0.5 || tw.At(2*time.Second) != 1 || !tw.Done(2*time.Second) {
		t.Error("tween progress")
	}
}
