package scenewall

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// plane is the signed distance of p from the plane through at with the unit normal n.
func plane(p, at, n [2]float64) float64 { return (p[0]-at[0])*n[0] + (p[1]-at[1])*n[1] }

// sheet is the field of Sheet alone.
func sheet(a, c, k, thick, facing float64) float64 {
	d, _ := Sheet(a, c, k, thick, facing)
	return d
}

// join adds the cut c with its sheet.
func join(w *Cuts, c, facing float64) {
	d, share := Sheet(w.A, c, w.K, w.Thick, facing)
	w.Join(c, d, share)
}

// TestHoldWall checks that a wall thinner than asked for comes out as thick as asked for, and one that is thick enough stays as it is.
func TestHoldWall(t *testing.T) {
	for _, wall := range []float64{0, .5, 1, 1.9, 2, 5} {
		width := 0.0
		for x := -4.0; x < 4; x += .001 {
			a, c := x-wall/2, -x-wall/2
			if min(max(a, c), sheet(a, c, 0, 2, -1)) < 0 {
				width += .001
			}
		}
		if want := max(wall, 2); wall > 0 && math.Abs(width-want) > .01 {
			t.Errorf("a wall %.1f thick came out %.3f thick, want %.1f", wall, width, want)
		}
	}
}

// TestHoldRim checks that a knife edge comes out as thick as asked for right up to a round rim that stands where the edge was, and that a square edge stays as it is.
func TestHoldRim(t *testing.T) {
	for _, deg := range []float64{15, 30, 40} {
		half := deg / 2 * math.Pi / 180
		up, down := [2]float64{math.Sin(half), math.Cos(half)}, [2]float64{math.Sin(half), -math.Cos(half)}
		facing := up[0]*down[0] + up[1]*down[1]
		at := func(x, y float64) float64 {
			a, c := plane([2]float64{x, y}, [2]float64{}, up), plane([2]float64{x, y}, [2]float64{}, down)
			return min(max(a, c), sheet(a, c, 0, 2, facing))
		}
		rim := math.Inf(-1)
		for x := -3.0; x < 3; x += .001 {
			if at(x, 0) < 0 {
				rim = x
			}
		}
		if math.Abs(rim) > .01 {
			t.Errorf("the rim of a wedge of %.0f degrees stands at %.3f, want 0", deg, rim)
		}
		width := 0.0
		for y := -3.0; y < 3; y += .001 {
			if at(-1, y) < 0 {
				width += .001
			}
		}
		if width < 1.99 || width > 2.1 {
			t.Errorf("a wedge of %.0f degrees is %.3f thick one behind its rim, want 2", deg, width)
		}
	}
	for _, p := range [][2]float64{{.1, -.3}, {-.2, -.1}, {.3, .3}} {
		if q := sheet(p[0], p[1], 0, 2, 0); !math.IsInf(q, 1) {
			t.Errorf("a square edge has a sheet at %v", p)
		}
	}
}

// TestSpan checks that the bounds hold every value the field takes, and that a cut is dropped only where it and its wall change nothing.
func TestSpan(t *testing.T) {
	const thick, k = 2.0, .5
	run := Run{1, thick, k}
	for x := -6.0; x < 6; x += .37 {
		for wall := 0.0; wall < 6; wall += .41 {
			a, dp := x-wall/2, x+wall/2
			lo, hi, plo, phi := a-.2, a+.2, dp-.2, dp+.2
			var w Span
			w.Next(run, lo, hi)
			drop, l, h := scenesculpt.FoldInterval(lo, hi, plo, phi, "subtract", k, k)
			drop = !w.Joins(l, plo, phi, "subtract") && drop
			l, h = w.Next(Run{}, l, h)
			for _, e := range []float64{-.2, 0, .2} {
				var c Cuts
				c.Start(run, 0, a+e)
				join(&c, -dp-e, -1)
				v := c.Hold(scenesculpt.SculptCombine(a+e, dp+e, "subtract", k))
				if drop && v != a+e {
					t.Fatalf("dropped at %.2f behind a wall of %.2f, where the field is %.3f, not %.3f", x, wall, v, a+e)
				}
				if v < l-1e-9 || v > h+1e-9 {
					t.Fatalf("at %.2f behind a wall of %.2f the field is %.3f, outside [%.3f, %.3f]", x, wall, v, l, h)
				}
			}
		}
	}
}

// TestRimOfTwoCuts checks that a cut across a held wall leaves an end that is round, in place and nowhere thinner than the wall, whichever of the two cuts comes first.
func TestRimOfTwoCuts(t *testing.T) {
	const thick = 2.0
	at := func(x, y float64, hollowFirst bool) float64 { // a wall .8 thick along y, cut off above y = 0
		a, in, top := x-.4, -x-.4, y
		var w Cuts
		w.Start(Run{1, thick, 0}, 0, a)
		if hollowFirst {
			join(&w, in, -1)
			join(&w, top, 0)
		} else {
			join(&w, top, 0)
			join(&w, in, -1)
		}
		return w.Hold(max(a, in, top))
	}
	for _, first := range []bool{true, false} {
		width := func(y float64) (n float64) {
			for x := -3.0; x < 3; x += .001 {
				if at(x, y, first) < 0 {
					n += .001
				}
			}
			return n
		}
		if w := width(-3); math.Abs(w-thick) > .01 {
			t.Errorf("hollow first %v: the wall is %.3f thick below its rim, want %.0f", first, w, thick)
		}
		if w := width(.01); w > 0 {
			t.Errorf("hollow first %v: the rim stands %.3f wide above the cut", first, w)
		}
		if high, low := width(-.3), width(-1); high < .1*thick || high > .8*thick || low < .75*thick {
			t.Errorf("hollow first %v: the wall is %.3f and %.3f wide .3 and 1 below the cut, want a round end", first, high, low)
		}
	}
}

// TestSheetEndsAtBlocks checks that the sheet of a wedge reaches no further out than the wedge where its sides open to the edge of a block, and nowhere gets thinner than asked for on the way.
func TestSheetEndsAtBlocks(t *testing.T) {
	for deg := 30.0; deg < 60; deg += 2.5 {
		half := deg / 2 * math.Pi / 180
		up, down := [2]float64{math.Sin(half), math.Cos(half)}, [2]float64{math.Sin(half), -math.Cos(half)}
		deepest, out := 0.0, 0.0
		for x := -5.0; x < 1; x += .01 {
			for y := 0.0; y < 2; y += .01 {
				p := [2]float64{x, y}
				a, c := plane(p, [2]float64{}, up), plane(p, [2]float64{}, down)
				d := sheet(a, c, 0, 2, up[0]*down[0]+up[1]*down[1])
				deepest = min(deepest, d)
				if d < 0 {
					out = max(out, max(a, c))
				}
			}
		}
		if deepest > -.98 {
			t.Errorf("the sheet of a wedge of %.1f degrees is %.2f deep, want 1", deg, -deepest)
		}
		if deg > 57 && out > .05 {
			t.Errorf("the sheet of a wedge of %.1f degrees stands %.3f out of it", deg, out)
		}
	}
}

// TestRimOfBlend checks that the sheet of a wedge cut with a blend stands no further out than the wedge the blend leaves, which ends well before its sides meet, and is as thick as asked for behind that.
func TestRimOfBlend(t *testing.T) {
	const thick = 2.0
	for _, k := range []float64{0, .5, 2, 6.5} {
		for _, deg := range []float64{20, 35, 50} {
			half := deg / 2 * math.Pi / 180
			up, down := [2]float64{math.Sin(half), math.Cos(half)}, [2]float64{math.Sin(half), -math.Cos(half)}
			facing := up[0]*down[0] + up[1]*down[1]
			at := func(x, y float64) (bare, held float64) {
				p := [2]float64{x, y}
				a, c := plane(p, [2]float64{}, up), plane(p, [2]float64{}, down)
				bare = scenesculpt.Smax(a, c, k)
				return bare, min(bare, sheet(a, c, k, thick, facing))
			}
			rim, held := math.Inf(-1), math.Inf(-1)
			for x := -20.0; x < 3; x += .005 {
				b, h := at(x, 0)
				if b < 0 {
					rim = x
				}
				if h < 0 {
					held = x
				}
			}
			if held > rim+.01 {
				t.Errorf("a wedge of %.0f degrees cut with a blend of %g ends at %.2f, and its sheet at %.2f", deg, k, rim, held)
			}
			width := 0.0
			for y := -4.0; y < 4; y += .001 {
				if _, h := at(rim-thick*1.5, y); h < 0 {
					width += .001
				}
			}
			if width < thick-.05 {
				t.Errorf("a wedge of %.0f degrees cut with a blend of %g is %.2f thick behind its rim, want %g or more", deg, k, width, thick)
			}
		}
	}
}
