package scenelay

import (
	"math"
	"math/rand/v2"
	"testing"
)

// coatOn is a coat over an egg, its area round the top of it.
func coatOn(t *testing.T, thickness, ragged float64) (*Coat, Solid) {
	t.Helper()
	r := Vec{.5, .3, .7}
	s := egg(r)
	c, err := NewCoat(s, mul(r, -1), r, Vec{0, .25, .05}, level, Vec{.4, .3, .55}, thickness, ragged, 7)
	if err != nil {
		t.Fatal(err)
	}
	return c, s
}

// top is the height of the coat's upper side over x, z, or NaN.
func top(d Solid, x, z float64) float64 {
	for y := .5; y > -.1; y -= .0005 {
		if d(Vec{x, y, z}) <= 0 {
			return y
		}
	}
	return math.NaN()
}

// TestCoatFollowsTheBody checks that a smooth coat is as thick as it says over the middle of its area and thins to nothing at the edge, and that a ragged one stays within its relief of that.
func TestCoatFollowsTheBody(t *testing.T) {
	const thick = .03
	smooth, s := coatOn(t, thick, 0)
	for _, q := range [][2]float64{{0, 0}, {.12, .1}, {-.1, .25}} {
		y := top(smooth.Dist, q[0], q[1])
		if h := stands(s, Vec{q[0], y, q[1]}); math.Abs(h-thick) > .002 {
			t.Errorf("the coat stands %.4f m over the body at %v, want %.4f", h, q, thick)
		}
	}
	out := Vec{0, .05, -.69}
	if d := smooth.Dist(out); d <= 0 {
		t.Errorf("the coat reaches %v, outside its area", out)
	}
	ragged, _ := coatOn(t, thick, 1)
	low, high := math.Inf(1), 0.0
	for k := range 400 {
		x, z := .2*(float64(k%20)/19-.5), .3*(float64(k/20)/19-.5)
		y := top(ragged.Dist, x, z)
		h := stands(s, Vec{x, y, z})
		low, high = min(low, h), max(high, h)
	}
	if low < thick*(2-coatHigh)-.001 || high > thick*coatHigh+.001 {
		t.Errorf("the ragged coat stands %.4f to %.4f m over the body, want %.4f to %.4f", low, high, thick*(2-coatHigh), thick*coatHigh)
	}
	if high-low < .3*thick {
		t.Errorf("the ragged coat stands %.4f to %.4f m over the body, too even for tufts", low, high)
	}
}

// TestCoatEdgeFrays checks that the edge of a ragged coat wanders in and out, and that of a smooth one does not.
func TestCoatEdgeFrays(t *testing.T) {
	spread := func(ragged float64) float64 {
		c, s := coatOn(t, .03, ragged)
		lo, hi := math.Inf(1), math.Inf(-1)
		for k := range 90 {
			a := 2 * math.Pi * float64(k) / 90
			sin, cos := math.Sincos(a)
			// From the top of the body outwards, the last place the coat still stands over it.
			last := 0.0
			for f := .2; f < 1; f += .004 {
				x, z := .5*f*sin, .7*f*cos
				y := top(s, x, z)
				if math.IsNaN(y) {
					break
				}
				if c.Dist(Vec{x, y + .001, z}) < 0 {
					last = c.within(Vec{x, y, z})
				}
			}
			lo, hi = min(lo, last), max(hi, last)
		}
		return hi - lo
	}
	if clean, frayed := spread(0), spread(1); clean > .012 || frayed < 3*clean || frayed < .04 {
		t.Errorf("the edge wanders over %.4f m when smooth and %.4f m when ragged", clean, frayed)
	}
}

// TestCoatFringe checks that the fringe of a ragged coat covers what the coat does and that crumbs lie beyond that, and that a smooth coat has none.
func TestCoatFringe(t *testing.T) {
	if c, _ := coatOn(t, .03, 0); c.Fringe() != nil {
		t.Error("a coat with a clean edge has a fringe")
	}
	c, s := coatOn(t, .03, 1)
	f := c.Fringe()
	crumbs := 0
	for k := range 180 {
		sin, cos := math.Sincos(2 * math.Pi * float64(k) / 180)
		ended, gap := false, 0
		for g := .2; g < 1; g += .002 {
			x, z := .5*g*sin, .7*g*cos
			y := top(s, x, z)
			if math.IsNaN(y) {
				break
			}
			p := Vec{x, y, z}
			if c.edge(p, c.within(p)) > 0 && f.Dist(p) > 0 {
				t.Fatalf("the fringe leaves out %v, %.4f m from the edge of its coat", p, c.edge(p, c.within(p)))
			}
			switch {
			case f.Dist(p) >= 0:
				ended, gap = true, gap+1
			case ended && gap > 1:
				crumbs, gap = crumbs+1, 0
			default:
				gap = 0
			}
		}
	}
	if crumbs < 60 {
		t.Errorf("180 rays over the edge meet %d crumbs", crumbs)
	}
}

func TestCoatIntervalHolds(t *testing.T) {
	rnd := rand.New(rand.NewPCG(5, 1))
	for _, ragged := range []float64{0, .4, 1} {
		coat, _ := coatOn(t, .03, ragged)
		lo, hi := coat.Bounds()
		layers := []Layer{coat}
		if f := coat.Fringe(); f != nil {
			layers = append(layers, f)
		}
		for range 20000 {
			var p Vec
			for k := range 3 {
				p[k] = lo[k] - .05 + (hi[k]-lo[k]+.1)*rnd.Float64()
			}
			r := .1 * math.Pow(10, -3*rnd.Float64())
			for _, c := range layers {
				a, b := c.Interval(p, r)
				for range 8 {
					dir := unit(Vec{rnd.NormFloat64(), rnd.NormFloat64(), rnd.NormFloat64()})
					if d := c.Dist(add(p, mul(dir, r*math.Cbrt(rnd.Float64())))); d < a || d > b {
						t.Fatalf("%T, ragged %g: %v within %g of %v is outside %v to %v", c, ragged, d, r, p, a, b)
					}
				}
			}
		}
	}
}

func TestCoatRefuses(t *testing.T) {
	s, r := ball(.5), Vec{.5, .5, .5}
	for _, c := range []struct {
		pos, radii    Vec
		thick, ragged float64
		key           string
	}{
		{Vec{0, .5, 0}, Vec{.2, 0, .2}, .03, 1, "radii"},
		{Vec{0, .5, 0}, Vec{.2, .2, .2}, 0, 1, "thickness"},
		{Vec{0, .5, 0}, Vec{.2, .2, .2}, .03, 1.5, "ragged"},
		{Vec{0, 2, 0}, Vec{.2, .2, .2}, .03, 1, "pos"},
		{Vec{}, Vec{.2, .2, .2}, .03, 1, "pos"},
	} {
		_, err := NewCoat(s, mul(r, -1), r, c.pos, level, c.radii, c.thick, c.ragged, 1)
		le, ok := err.(*Error)
		if !ok || le.Key != c.key || le.Fix == "" {
			t.Errorf("%+v: %v, want an error at %s with a fix", c, err, c.key)
		}
	}
}
