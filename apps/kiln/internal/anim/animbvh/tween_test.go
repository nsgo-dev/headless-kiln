package animbvh

import (
	"math"
	"testing"
)

func TestEaseAllCurves(t *testing.T) {
	curves := []string{"linear", "sine", "quad", "cubic", "quart", "quint", "expo", "circ", "back", "bounce", "elastic"}
	dirs := []string{EaseDirIn, EaseDirOut, EaseDirInOut}

	for _, c := range curves {
		// Default direction must match in-out.
		vDef, err := EvalEase(c, 0.37)
		if err != nil {
			t.Fatalf("EvalEase(%q): %v", c, err)
		}
		vIO, err := EvalEaseCurve(c, EaseDirInOut, 0.37)
		if err != nil {
			t.Fatalf("EvalEaseCurve(%q, in-out): %v", c, err)
		}
		if math.Abs(vDef-vIO) > 1e-12 {
			t.Errorf("%s default dir != in-out: %g vs %g", c, vDef, vIO)
		}

		for _, d := range dirs {
			spec := c + "-" + d
			if c == "linear" {
				spec = "linear"
			}
			v0, err := EvalEase(spec, 0)
			if err != nil {
				t.Fatalf("EvalEase(%q, 0): %v", spec, err)
			}
			v1, err := EvalEase(spec, 1)
			if err != nil {
				t.Fatalf("EvalEase(%q, 1): %v", spec, err)
			}
			if math.Abs(v0) > 1e-9 || math.Abs(v1-1) > 1e-9 {
				t.Errorf("%s endpoints: f(0)=%g f(1)=%g (want 0, 1)", spec, v0, v1)
			}
			// Midpoint symmetry for in-out.
			if d == EaseDirInOut {
				vm, err := EvalEase(spec, 0.5)
				if err != nil {
					t.Fatalf("EvalEase(%q, 0.5): %v", spec, err)
				}
				if math.Abs(vm-0.5) > 1e-9 {
					t.Errorf("%s midpoint f(0.5)=%g (want 0.5)", spec, vm)
				}
			}
		}
	}

	// Step / constant holds 0 until t == 1.
	for _, s := range []string{"step", "constant"} {
		for _, u := range []float64{0, 0.25, 0.5, 0.999} {
			v, err := EvalEase(s, u)
			if err != nil || v != 0 {
				t.Errorf("%s(%g) = %g, %v (want 0)", s, u, v, err)
			}
		}
		if v, err := EvalEase(s, 1); err != nil || v != 1 {
			t.Errorf("%s(1) = %g, %v (want 1)", s, v, err)
		}
	}

	// Monotonic in < linear < out at t = 0.25 for sine..circ.
	for _, c := range []string{"sine", "quad", "cubic", "quart", "quint", "expo", "circ"} {
		vin, _ := EvalEase(c+"-in", 0.25)
		vout, _ := EvalEase(c+"-out", 0.25)
		if !(vin < 0.25 && vout > 0.25) {
			t.Errorf("%s at 0.25: in=%g out=%g (want in < 0.25 < out)", c, vin, vout)
		}
	}

	// Back and elastic must overshoot/undershoot.
	if v, _ := EvalEase("back-in", 0.3); v >= 0 {
		t.Errorf("back-in(0.3) = %g, expected < 0 undershoot", v)
	}
	if v, _ := EvalEase("back-out", 0.7); v <= 1 {
		t.Errorf("back-out(0.7) = %g, expected > 1 overshoot", v)
	}
	if v, _ := EvalEase("elastic-out", 0.15); v <= 1 {
		t.Errorf("elastic-out(0.15) = %g, expected > 1 overshoot", v)
	}
	if v, _ := EvalEase("elastic-in", 0.85); v >= 0 {
		t.Errorf("elastic-in(0.85) = %g, expected < 0 undershoot", v)
	}

	// Bounce stays within [0, 1].
	for i := range 101 {
		u := float64(i) / 100.0
		v, err := EvalEase("bounce-out", u)
		if err != nil || v < -1e-9 || v > 1+1e-9 {
			t.Errorf("bounce-out(%g) = %g, %v (out of [0,1])", u, v, err)
		}
	}

	// Invalid curve returns error.
	if _, err := EvalEase("bogus-in", 0.5); err == nil {
		t.Error("expected error for unknown easing curve")
	}
}
