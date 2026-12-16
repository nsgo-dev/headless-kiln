package expr

import (
	"math"
	"testing"
)

func TestSeeded(t *testing.T) {
	eval := func(seed int64, key, src string) float64 {
		t.Helper()
		v, err := Eval(src, map[string]float64{"w": 2}, Seeded(seed, key))
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		return v
	}
	a := eval(1, "params.w", "rand(0, 1)")
	if a != eval(1, "params.w", "rand(0, 1)") {
		t.Error("the same seed and key give different values")
	}
	if a == eval(2, "params.w", "rand(0, 1)") || a == eval(1, "params.h", "rand(0, 1)") {
		t.Error("another seed or key gives the same value")
	}
	if two := eval(1, "k", "rand(0, 1) - rand(0, 1)"); two == 0 {
		t.Error("two calls in one expression return the same value")
	}
	for seed := range int64(200) {
		if v := eval(seed, "k", "rand(w, 3)"); v < 2 || v >= 3 {
			t.Fatalf("rand(2, 3) = %v", v)
		}
		if v := eval(seed, "k", "randint(1, 3)"); v != math.Trunc(v) || v < 1 || v > 3 {
			t.Fatalf("randint(1, 3) = %v", v)
		}
		if v := eval(seed, "k", "jitter(10, 0.5)"); v < 9.5 || v > 10.5 {
			t.Fatalf("jitter(10, 0.5) = %v", v)
		}
	}
	for _, src := range []string{"rand(1)", "rand(2, 1)", "randint(0.5, 2)", "jitter(1, -1)"} {
		if _, err := Eval(src, nil, Seeded(1, "k")); err == nil {
			t.Errorf("%s: no error", src)
		}
	}
	if _, err := Eval("rand(0, 1)", nil, nil); err == nil {
		t.Error("rand evaluates without Seeded")
	}
}

func TestCheck(t *testing.T) {
	names := []string{"a", "b"}
	for _, src := range []string{"a / (b - 1)", "asin(a * 3) + sqrt(-b)", "a % 0", "clamp(a / rad(90), 0, 1)"} {
		if err := Check(src, names, nil); err != nil {
			t.Errorf("%s: %v", src, err)
		}
	}
	for _, src := range []string{"a + c", "a +", "foo(a)", "clamp(a, 1)", "(a"} {
		if err := Check(src, names, nil); err == nil {
			t.Errorf("%s: no error", src)
		}
	}
}
