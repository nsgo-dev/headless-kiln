package scenesculpt

import (
	"math"
	"math/rand/v2"
	"testing"
)

// TestSculptTubeEllipseDist checks the ellipse section's core distance against the distance to 40,000 points on the ellipse, for round to very flat ellipses, inside and out.
func TestSculptTubeEllipseDist(t *testing.T) {
	rng := rand.New(rand.NewPCG(2, 9))
	for range 60 {
		b := 0.001 + 0.05*rng.Float64()
		a := b * (1 + 20*rng.Float64()*rng.Float64())
		for range 20 {
			u, v := 3*a*rng.Float64(), 3*b*rng.Float64()+0.5*a*rng.Float64()*rng.Float64()
			best := math.Inf(1)
			const n = 40000
			for k := 0; k <= n; k++ {
				th := math.Pi / 2 * float64(k) / n
				best = math.Min(best, math.Hypot(u-a*math.Cos(th), v-b*math.Sin(th)))
			}
			if Sq(u/a)+Sq(v/b) < 1 {
				best = -best
			}
			if got := sectionCore(tubeEllipse, u, v, a, b); math.Abs(got-best) > 2e-7*a+1e-8 {
				t.Fatalf("ellipse %v × %v at (%v, %v): %v, brute force %v", a, b, u, v, got, best)
			}
		}
	}
}

// TestSculptTubeNearKeepsTheNearest folds random points of random balls over the sub-segments Near and Bound keep and over every one in order, and wants the same distance, within the bounds.
func TestSculptTubeNearKeepsTheNearest(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 3))
	round := 1.0
	for n, c := range []struct {
		section string
		edge    *float64
		width   float64
		twist   float64
		closed  bool
	}{
		{section: "ellipse", width: .04}, {section: "ellipse", width: .04, twist: 1.5}, {section: "ellipse", edge: &round, width: .03}, {section: "ellipse", width: .05, closed: true},
		{section: "lens", width: .06}, {section: "crescent", width: .05}, {width: .05, twist: .6}, {}, {section: "ellipse"}, {section: "ellipse", width: .2},
	} {
		p := SculptPrimitive{Shape: "tube", Section: c.section, Edge: c.edge, Closed: c.closed}
		for k := range 6 {
			a := float64(k) * .9
			q := SculptTubePoint{Pos: [3]float64{.25 * math.Cos(a), .12 * float64(k), .2 * math.Sin(a)}, Radius: .03 + .02*rng.Float64(), Width: c.width * (.7 + .6*rng.Float64()), Twist: c.twist * float64(k)}
			if c.closed {
				q.Pos[1] = .05 * float64(k%2)
			}
			p.Points = append(p.Points, q)
		}
		coarse, err := CompileTube("t", &p, 0, nil, nil, false)
		if err != nil {
			t.Fatal(n, err)
		}
		for _, tube := range []*compiledTube{coarse, coarse.Smoothed(tubeSmoothPieces)} {
			all, kept, listed := 0, 0, 0
			for range 300 {
				at := tube.Segs[rng.IntN(len(tube.Segs))].A
				for k := range 3 {
					at[k] += .1 * rng.NormFloat64()
				}
				r := .03 * math.Pow(rng.Float64(), 2)
				centres := [][3]float64{at}
				if rng.IntN(3) == 0 {
					centres = append(centres, [3]float64{-at[0], at[1], at[2]})
				}
				var near, bound []int32
				lo, hi := tube.Near(centres, r, &near)
				tube.Bound(centres, r, &bound)
				all, kept, listed = all+len(tube.Segs), kept+len(near), listed+len(bound)
				for range 6 {
					off := Scale3(Unit3([3]float64{rng.NormFloat64(), rng.NormFloat64(), rng.NormFloat64()}), r*math.Cbrt(rng.Float64()))
					got, least, want := math.Inf(1), math.Inf(1), math.Inf(1)
					for k, c := range centres {
						if k == 1 {
							off[0] = -off[0]
						}
						x, y, z := c[0]+off[0], c[1]+off[1], c[2]+off[2]
						one := math.Inf(1)
						for j := range tube.Segs {
							one = min(one, tube.Segs[j].Dist(x, y, z))
						}
						if d := tube.Eval(nil, x, y, z); d != one {
							t.Fatalf("tube %d is %v from (%v, %v, %v), but its nearest sub-segment %v", n, d, x, y, z, one)
						}
						want, got, least = min(want, one), min(got, tube.EvalUnder(near, math.Inf(1), x, y, z)), min(least, tube.Eval(bound, x, y, z))
					}
					if got != want || least != want {
						t.Fatalf("tube %d within %v of %v: %v over the near sub-segments, %v over the bound's, want %v", n, r, centres, got, least, want)
					}
					if want < lo-SculptMargin(lo) || want > hi+SculptMargin(hi) {
						t.Fatalf("tube %d within %v of %v: %v lies outside %v to %v", n, r, centres, want, lo, hi)
					}
				}
			}
			t.Logf("tube %d of %d sub-segments: Bound keeps %.1f, Near %.1f", n, len(tube.Segs), float64(listed)/300, float64(kept)/300)
		}
	}
}

// TestLobedTubeNear holds that the sub-segments Near keeps of a tube with lobes give its distance with the grooves, within the bounds.
func TestLobedTubeNear(t *testing.T) {
	rng := rand.New(rand.NewPCG(11, 5))
	p := SculptPrimitive{Shape: "tube", Section: "ellipse"}
	for k := range 6 {
		p.Points = append(p.Points, SculptTubePoint{Pos: [3]float64{.05 * math.Sin(float64(k)), .08 * float64(k), 0}, Radius: .06, Width: .05})
	}
	tube, err := CompileTube("t", &p, 0, nil, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	cp := CompiledPrim{Shape: "tube", Tube: tube}
	if err := CompileLobes(func(...any) string { return "lobes" }, &SculptLobes{Count: 9}, &cp, 1); err != nil {
		t.Fatal(err)
	}
	grooved := 0
	for range 1500 {
		at := cp.Tube.Segs[rng.IntN(len(cp.Tube.Segs))].A
		for k := range 3 {
			at[k] += .08 * rng.NormFloat64()
		}
		r := .03 * rng.Float64()
		var near []int32
		lo, hi := cp.Tube.Near([][3]float64{at}, r, &near)
		for range 4 {
			off := Scale3(Unit3([3]float64{rng.NormFloat64(), rng.NormFloat64(), rng.NormFloat64()}), r*math.Cbrt(rng.Float64()))
			x, y, z := at[0]+off[0], at[1]+off[1], at[2]+off[2]
			want := cp.Tube.Eval(nil, x, y, z)
			if got := cp.Tube.EvalUnder(near, math.Inf(1), x, y, z); got != want {
				t.Fatalf("(%v, %v, %v) is %v over the near sub-segments, want %v", x, y, z, got, want)
			}
			if want < lo-SculptMargin(lo) || want > hi+SculptMargin(hi) {
				t.Fatalf("within %v of %v: %v lies outside %v to %v", r, at, want, lo, hi)
			}
			if want != tube.Eval(nil, x, y, z) {
				grooved++
			}
		}
	}
	if grooved == 0 {
		t.Error("the lobes changed no distance")
	}
}
