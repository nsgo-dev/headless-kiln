package upholstery

import (
	"math"
	"reflect"
	"testing"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// closed checks that every edge of s has a face on both sides and that the faces look outwards.
func closed(t *testing.T, name string, s *Shell) {
	t.Helper()
	at := func(i int) [3]int64 {
		p := s.P[i]
		return [3]int64{int64(math.Round(p[0] * 1e7)), int64(math.Round(p[1] * 1e7)), int64(math.Round(p[2] * 1e7))}
	}
	edges := map[[2][3]int64]int{}
	volume := 0.0
	for _, f := range s.T {
		volume += Dot(s.P[f[0]], Cross(s.P[f[1]], s.P[f[2]])) / 6
		for k := range 3 {
			if a, b := at(f[k]), at(f[(k+1)%3]); a != b {
				edges[[2][3]int64{a, b}]++
			}
		}
	}
	open := 0
	for e, n := range edges {
		if edges[[2][3]int64{e[1], e[0]}] != n {
			open++
		}
	}
	if open > 0 || volume <= 0 {
		t.Errorf("%s: %d open edges and a volume of %g", name, open, volume)
	}
}

func bounds(s *Shell) (lo, hi Vec) {
	lo, hi = s.P[0], s.P[0]
	for _, p := range s.P {
		for k := range 3 {
			lo[k], hi[k] = min(lo[k], p[k]), max(hi[k], p[k])
		}
	}
	return lo, hi
}

func TestCushionsAndPillowsAreClosed(t *testing.T) {
	c := Cushion{W: 0.64, H: 0.12, D: 0.72, Crown: 0.02, Under: 0.004, Sag: 0.01, Bulge: 0.006, Welt: 0.0045, Seed: 3}
	s := c.Shell()
	closed(t, "cushion", s)
	lo, hi := bounds(s)
	if hi[1] < 0.07 || hi[1] > 0.09 || lo[1] > -0.06 || lo[1] < -0.07 || hi[0] > 0.335 {
		t.Errorf("cushion from %v to %v", lo, hi)
	}
	closed(t, "arm", Cushion{W: 0.12, H: 0.86, D: 0.48, Corner: 0.026, Crown: 0.004, Under: 0.004, Welt: 0.0045}.Shell())

	p := Pillow{W: 0.46, H: 0.46, T: 0.16, Hollow: 0.06, Seed: 2}
	q := p.Shell()
	closed(t, "pillow", q)
	if !reflect.DeepEqual(q, p.Shell()) {
		t.Error("two pillows of one seed differ")
	}
	// The corners are pinched thin, and the upper edge is lower in its middle than at its corners.
	thick := func(x, y float64) float64 {
		z := 0.0
		for _, v := range q.P {
			if math.Hypot(v[0]-x, v[1]-y) < 0.03 {
				z = max(z, v[2])
			}
		}
		return z
	}
	if mid, corner := thick(0, 0), thick(0.215, -0.215); corner > mid*0.35 {
		t.Errorf("half as thick as %g in the corner and %g in the middle", corner, mid)
	}
	top, middle := 0.0, 0.0
	for _, v := range q.P {
		top = max(top, v[1])
		if math.Abs(v[0]) < 0.02 {
			middle = max(middle, v[1])
		}
	}
	if top-middle < 0.02 {
		t.Errorf("the upper edge is %g high in its middle and %g at its corners", middle, top)
	}
}

// TestPillowsRestApart leans pillows on cushions and on each other: each touches what is behind and below it and is not in it.
func TestPillowsRestApart(t *testing.T) {
	seat := Box(1.9, 0.1, 0.8, 0.02, 2).Move(0, 0.35, 0)
	back := Box(1.9, 0.5, 0.1, 0.02, 2).Move(0, 0.62, -0.4)
	n := NewNook(1.9, []*Shell{seat}, []*Shell{back})
	var all []*Shell
	for i, x := range []float64{-0.75, 0.75, -0.4} {
		p := Pillow{W: 0.46, H: 0.45, T: 0.16, Hollow: 0.05, Seed: uint64(i)}
		s := n.Rest(p.Shell(), x, 0.3, 0.15, 0.05)
		lo, hi := bounds(s)
		if lo[1] < 0.4-0.006 || lo[1] > 0.41 || lo[0] < -0.951 || hi[0] > 0.951 {
			t.Errorf("pillow %d stands from %v to %v", i, lo, hi)
		}
		if lo[2] < -0.35-0.012 || i < 2 && lo[2] > -0.33 {
			t.Errorf("pillow %d is at %g, the back at -0.35", i, lo[2])
		}
		all = append(all, s)
	}
	for _, p := range all[2].P {
		if inside(all[0], Add(p, Vec{0, 0, 0.008})) {
			t.Fatalf("the third pillow is in the first at %v", p)
		}
	}
}

// inside counts the faces of s that a ray along +Z from p passes.
func inside(s *Shell, p Vec) bool {
	n := 0
	for _, t := range s.T {
		a, b, c := s.P[t[0]], s.P[t[1]], s.P[t[2]]
		side := func(a, b Vec) float64 { return (b[0]-a[0])*(p[1]-a[1]) - (b[1]-a[1])*(p[0]-a[0]) }
		u, v, w := side(b, c), side(c, a), side(a, b)
		if !(u > 0 && v > 0 && w > 0 || u < 0 && v < 0 && w < 0) {
			continue
		}
		if z := (u*a[2] + v*b[2] + w*c[2]) / (u + v + w); z > p[2] {
			n++
		}
	}
	return n%2 == 1
}

// TestThrowLiesOnArm checks that the blanket is closed on either side, stays outside the arm and the seat and hangs as far down as asked.
func TestThrowLiesOnArm(t *testing.T) {
	arm := Arm{In: 0.97, Out: 1.1, Top: 0.64, Turn: 0.026, Seat: 0.44}
	for _, left := range []bool{false, true} {
		cloth, fringe := Throw{Arm: arm, Z: 0.1, W: 0.45, Low: 0.24, Left: left, Seed: 1}.Shells()
		closed(t, "cloth", cloth)
		closed(t, "fringe", fringe)
		lo, hi := bounds(cloth)
		if math.Abs(lo[1]-0.24) > 0.01 || hi[1] < arm.Top || hi[2]-lo[2] < 0.38 {
			t.Errorf("left %v: the blanket hangs from %v to %v", left, hi, lo)
		}
		side := 1.0
		if left {
			side = -1
		}
		for _, p := range append(append([]Vec{}, cloth.P...), fringe.P...) {
			x := p[0] * side
			if x > arm.In && x < arm.Out && p[1] < arm.Top-arm.Turn || x < arm.In && p[1] < arm.Seat {
				t.Fatalf("left %v: the blanket is in the sofa at %v", left, p)
			}
		}
	}
}
