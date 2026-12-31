package expr

import (
	"errors"
	"math"
	"strings"
	"testing"
)

func run(t *testing.T, src string, vars map[string]float64) float64 {
	t.Helper()
	var names []string
	var vals []float64
	for _, n := range []string{"x", "y"} {
		names, vals = append(names, n), append(vals, vars[n])
	}
	p, err := NewProgram(src, names, map[string]Fn{"twice": {Min: 1, Max: 1, Eval: func(a []float64) float64 { return 2 * a[0] }}})
	if err != nil {
		t.Fatalf("%s: %v", src, err)
	}
	var stack []float64
	return p.Eval(vals, &stack)
}

// TestProgramMatchesEval holds a compiled program to Eval over the grammar and functions they share.
func TestProgramMatchesEval(t *testing.T) {
	vars := map[string]float64{"x": 0.3, "y": -1.7}
	for _, src := range []string{
		"1 + 2*3 - 4/5", "-x^2", "2^3^2", "(x + y) * -3", "7 % 4", "pi*e - tau", "sin(x) + cos(y) + tan(x)", "asin(x) + acos(x) + atan(y)", "atan2(y, x)",
		"sqrt(abs(y))", "floor(y) + ceil(x) + round(y)", "deg(90) + rad(1)", "pow(2, x) + hypot(x, y)", "clamp(y, -1, 1)", "min(3, x, y) + max(1, x)",
	} {
		want, err := Eval(src, vars, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := run(t, src, vars); got != want {
			t.Errorf("%s = %v, Eval gives %v", src, got, want)
		}
	}
	for _, f := range Funcs {
		if builtin[f] == nil {
			t.Errorf("no compiled function %s", f)
		}
	}
}

func TestProgramLogic(t *testing.T) {
	vars := map[string]float64{"x": 2, "y": 0}
	for src, want := range map[string]float64{
		"x > 1": 1, "x < 1": 0, "x >= 2 && y == 0": 1, "x != 2 || y > 0": 0, "!y": 1, "!(x > 1)": 0,
		"x > 1 ? 10 : 20": 10, "x < 1 ? 10 : x == 2 ? 30 : 40": 30, "1 + (x > 1)*3": 4, "y != 0 ? 1/y : 7": 7, "twice(x) + 1": 5,
		"1 < 2 + 3": 1, "x > 1 && x < 3 ? 1 : 0": 1,
	} {
		if got := run(t, src, vars); got != want {
			t.Errorf("%s = %v, want %v", src, got, want)
		}
	}
	if got := run(t, "1/y", vars); !math.IsInf(got, 1) {
		t.Errorf("1/0 = %v, want the infinity the caller checks for", got)
	}
}

// TestProgramErrors holds each error to the column it names.
func TestProgramErrors(t *testing.T) {
	for _, c := range []struct {
		src     string
		column  int
		msg     string
		unknown string
	}{
		{"x * (1 + hieght)", 10, `unknown parameter "hieght"`, "hieght"},
		{"  x + wobble(y)", 7, `unknown function "wobble"`, "wobble"},
		{"x + ", 4, "unexpected end", ""},
		{"x + (y * 2", 11, "missing closing ')'", ""},
		{"sin(x, y)", 1, "function sin expects 1 argument(s), got 2", ""},
		{"x + twice()", 5, "function twice expects 1 argument(s), got 0", ""},
		{"x = 2", 3, "write == to compare", ""},
		{"x > 1 ? 2", 10, "missing ':'", ""},
		{"x y", 3, "unexpected token", ""},
		{"x + 5mm", 6, "has a unit", ""},
		{"", 1, "empty expression", ""},
	} {
		_, err := NewProgram(c.src, []string{"x", "y"}, map[string]Fn{"twice": {Min: 1, Max: 1}})
		var e *Error
		if !errors.As(err, &e) {
			t.Errorf("%q: error %v is no *Error", c.src, err)
			continue
		}
		if e.Column != c.column || !strings.Contains(e.Msg, c.msg) || e.Unknown != c.unknown {
			t.Errorf("%q: column %d, %q, unknown %q; want column %d, %q, %q", c.src, e.Column, e.Msg, e.Unknown, c.column, c.msg, c.unknown)
		}
	}
}

// TestEvalHasNoLogic keeps the comparisons out of the files whose expressions Eval reads, whose compiled form engines run.
func TestEvalHasNoLogic(t *testing.T) {
	for _, src := range []string{"1 < 2", "1 ? 2 : 3", "!1", "1 && 1"} {
		if _, err := Eval(src, nil, nil); err == nil {
			t.Errorf("Eval takes %q", src)
		}
	}
}
