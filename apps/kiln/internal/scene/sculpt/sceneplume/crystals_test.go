package sceneplume

import (
	"errors"
	"math"
	"slices"
	"testing"
)

// boulder is a ball of radius r standing on the ground.
func boulder(r float64) DruseBody {
	return DruseBody{Solid: func(p Vec) float64 { return norm(sub(p, Vec{0, r, 0})) - r }, Lo: Vec{-r, 0, -r}, Hi: Vec{r, 2 * r, r}}
}

func grown(t *testing.T, d Druse, bodies ...DruseBody) *Plumage {
	t.Helper()
	p, err := Grow(d, bodies, 5)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// TestCrystalsGrow covers a boulder: few crystals are long and many short, they lean by up to 30 degrees, none reaches under the ground, and all of them together stay within 20000 triangles.
func TestCrystalsGrow(t *testing.T) {
	b := boulder(.2)
	p := grown(t, Druse{Length: .12}, b)
	if n := len(p.crystals); n < 150 || p.Triangles() > 20000 {
		t.Errorf("%d crystals of %d triangles", n, p.Triangles())
	}
	var long []float64
	leant := 0.0
	for i, g := range p.crystals {
		// Where the surface is crossed tells how much of it is under.
		lo, hi := 0.0, g.long
		for range 40 {
			if m := (lo + hi) / 2; b.Solid(g.world(Vec{0, 0, m})) < 0 {
				lo = m
			} else {
				hi = m
			}
		}
		long = append(long, g.long-lo)
		out := unit(sub(g.world(Vec{0, 0, lo}), Vec{0, .2, 0}), Vec{})
		leant = max(leant, math.Acos(min(1, dot(out, g.axes[2]))))
		if low := g.root[1]; low < 0 {
			t.Errorf("crystal %d starts %.3f m under the ground", i, -low)
		}
	}
	slices.Sort(long)
	n := len(long)
	if long[n-1] < .1 || long[n-1] > .135 || long[n/2] > .4*long[n-1] || long[n*9/10] > .7*long[n-1] {
		t.Errorf("lengths of %.3f, %.3f and %.3f m at the middle, a tenth from the top and the top", long[n/2], long[n*9/10], long[n-1])
	}
	if leant < .35 || leant > .58 {
		t.Errorf("the crystals lean by up to %.0f degrees", leant*180/math.Pi)
	}
}

// TestCrystalsAreWhole checks that every crystal is a closed body, each of whose edges two of its faces share to the last bit, with no triangle that is a mere line.
func TestCrystalsAreWhole(t *testing.T) {
	p := grown(t, Druse{Length: .12, At: &Vec{0, .4, 0}, Radius: .1}, boulder(.2))
	pos, nrm, idx := p.Mesh()
	type edge struct {
		of   int32
		a, b Vec
	}
	edges := map[edge]int{}
	for i := 0; i < len(idx); i += 3 {
		k := p.mesh.owner[i/3]
		g, a, b, c := p.crystals[k], pos[idx[i]], pos[idx[i+1]], pos[idx[i+2]]
		edges[edge{k, a, b}]++
		edges[edge{k, b, c}]++
		edges[edge{k, c, a}]++
		if out := sub(a, g.world(Vec{0, 0, g.long / 2})); dot(out, nrm[idx[i]]) <= 0 {
			t.Fatalf("triangle %d looks inwards", i/3)
		}
		if n := cross(sub(b, a), sub(c, a)); dot(n, nrm[idx[i]]) < 1e-5*g.half*g.half {
			t.Errorf("triangle %d of a crystal %.4f m wide has no area", i/3, 2*g.half)
		}
	}
	open := 0
	for e, n := range edges {
		if n != 1 || edges[edge{e.of, e.b, e.a}] != 1 {
			open++
		}
	}
	if open > 0 {
		t.Errorf("%d of %d edges are open", open, len(edges))
	}
	for i := range pos {
		if d := norm(sub(pos[i], Vec{0, .4, 0})); d > .29 {
			t.Fatalf("a crystal reaches %.3f m from the middle of the clump", d)
		}
	}
}

// TestCrystalsStayOverACut checks that a clump beside the foot of a body keeps over the face that a cut made there, though the body without it would reach lower.
func TestCrystalsStayOverACut(t *testing.T) {
	b := boulder(.2)
	ball := b.Solid
	b.Solid = func(p Vec) float64 { return max(ball(p), .05-p[1]) }
	pos, _, _ := grown(t, Druse{Length: .12, At: &Vec{.17, .1, 0}, Radius: .12}, b).Mesh()
	low := math.Inf(1)
	for _, p := range pos {
		low = min(low, p[1])
	}
	if low < .049 || low > .09 {
		t.Errorf("the lowest crystal reaches down to %.3f m and the body to 0.05 m", low)
	}
}

// TestCrystalsStandAtTheBorder checks that the short crystals round a clump stand up from the body, while those in it lean every way.
func TestCrystalsStandAtTheBorder(t *testing.T) {
	d := Druse{Length: .12, At: &Vec{0, .4, 0}, Radius: .14}
	inner, outer := 0.0, 0.0
	for _, g := range grown(t, d, boulder(.2)).crystals {
		lean := math.Acos(min(1, dot(unit(sub(g.root, Vec{0, .2, 0}), Vec{}), g.axes[2]))) * 180 / math.Pi
		if out := d.border(g.root, 5); out == 0 {
			inner = max(inner, lean)
		} else if out > .95 {
			outer = max(outer, lean)
		}
	}
	if inner < 25 || outer == 0 || outer > 22 {
		t.Errorf("crystals lean by up to %.0f degrees in the clump and %.0f round it", inner, outer)
	}
}

// TestCrystalsFit checks that a budget makes the crystals fewer, and that no budget brings them back.
func TestCrystalsFit(t *testing.T) {
	p := grown(t, Druse{Length: .08}, boulder(.2))
	all := p.Triangles()
	if err := Fit([]*Plumage{p}, []int{1}, all/3); err != nil {
		t.Fatal(err)
	}
	if n := p.Triangles(); n > all/3 || n < all/12 {
		t.Errorf("%d triangles for a budget of %d", n, all/3)
	}
	if err := Fit([]*Plumage{p}, []int{1}, 0); err != nil {
		t.Fatal(err)
	}
	if n := p.Triangles(); n != all {
		t.Errorf("%d triangles without a budget, want %d", n, all)
	}
}

// TestLode checks the frame the surface of crystal is drawn in: it runs from the root of each crystal to its tip, and is as broad for a small one as for a large one.
func TestLode(t *testing.T) {
	p := grown(t, Druse{Length: .12}, boulder(.2))
	for i, g := range p.crystals[:20] {
		l, ok := p.Lode(g.world(Vec{0, 0, g.long}))
		if !ok || l.Along < .9 && l.Axes == g.axes {
			t.Errorf("the tip of crystal %d lies at %.2f of its length", i, l.Along)
		}
		if w := 2 * g.half * p.breadth / (2 * g.half); math.Abs(w-p.Breadth()) > 1e-9 {
			t.Errorf("crystal %d is %.3f broad", i, w)
		}
	}
}

func TestCrystalsNowhere(t *testing.T) {
	_, err := Grow(Druse{Length: .1, At: &Vec{5, 5, 5}, Radius: .1}, []DruseBody{boulder(.2)}, 1)
	if _, ok := errors.AsType[*Error](err); !ok {
		t.Errorf("crystals beside the body: %v", err)
	}
}
