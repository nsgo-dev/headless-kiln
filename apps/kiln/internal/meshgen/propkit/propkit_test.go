package propkit

import (
	"math"
	"testing"
)

// TestShellsAreClosed checks that every maker of a solid leaves no open edge and winds its faces outwards.
func TestShellsAreClosed(t *testing.T) {
	path := Spline([]Vec{{0, 0, 0}, {0.1, 0.2, 0}, {0.3, 0.3, 0.1}, {0.4, 0.2, 0.2}}, 12)
	flat := func(y float64) func(u, v float64) Vec {
		return func(u, v float64) Vec { return Vec{u, y, v} }
	}
	for name, s := range map[string]*Shell{
		"lathe":    Lathe(Profile([][2]float64{{0, 0}, {0.1, 0}, {0.1, 0}, {0.2, 0.1}, {0.15, 0.3}, {0, 0.35}}, 4), 16),
		"cup":      Lathe([][2]float64{{0, 0}, {0.1, 0}, {0.12, 0.2}, {0.1, 0.2}, {0.08, 0.02}, {0, 0.02}}, 16),
		"tube":     Tube(path, Vec{0, 1, 0}, 8, RoundedEnds(0.2, Round(0.03))),
		"handle":   Handle([]Vec{{0, 0.3, 0}, {0.2, 0.32, 0}, {0.25, 0.1, 0.02}, {0.01, 0, 0}}, 4, 8, 0.02, 0.015, 0.5),
		"bail":     Handle([]Vec{{-0.2, 0, 0}, {0, 0.3, 0}, {0.2, 0, 0}}, 6, 6, 0.01, 0.01, 0),
		"bar":      Handle([]Vec{{0, 0, 0}, {0, 0.3, 0}}, 3, 6, 0.01, 0.01, 0.4),
		"box":      Box(0.4, 0.2, 0.1, 0.02, 3),
		"sharp":    Box(0.4, 0.2, 0.1, 0, 1),
		"ball":     Box(0.2, 0.2, 0.2, 0.1, 4),
		"beam":     Beam(Vec{0, 0, 0}, Vec{0.3, 0.4, 0.1}, Vec{0, 1, 0}, 0.05, 0.03, 0.005, 2),
		"slab":     Slab(4, 3, flat(0.1), flat(0)),
		"extrude":  Extrude([][2]float64{{0, 0}, {0.3, 0}, {0.3, 0.1}, {0.1, 0.1}, {0.1, 0.3}, {0, 0.3}}, 0.1, 0.01, 2),
		"extrude0": Extrude([][2]float64{{0, 0}, {0.3, 0}, {0.1, 0.3}}, 0.1, 0, 0),
	} {
		t.Run(name, func(t *testing.T) {
			ids := map[[3]int64]int{}
			at := func(i int) int {
				p := s.P[i]
				k := [3]int64{int64(math.Round(p[0] * 1e7)), int64(math.Round(p[1] * 1e7)), int64(math.Round(p[2] * 1e7))}
				if _, ok := ids[k]; !ok {
					ids[k] = len(ids)
				}
				return ids[k]
			}
			edges := map[[2]int]int{}
			volume := 0.0
			for _, f := range s.T {
				volume += Dot(s.P[f[0]], Cross(s.P[f[1]], s.P[f[2]])) / 6
				for k := range 3 {
					if a, b := at(f[k]), at(f[(k+1)%3]); a != b {
						edges[[2]int{a, b}]++
					}
				}
			}
			for e, n := range edges {
				if edges[[2]int{e[1], e[0]}] != n {
					t.Fatalf("an edge is open or wound two ways")
				}
			}
			if volume <= 0 {
				t.Errorf("volume %g, want the faces outwards", volume)
			}
		})
	}
}

// TestHandleKeepsItsThickness checks that a handle bends without pinching where a short step follows a long one, and only widens at its ends.
func TestHandleKeepsItsThickness(t *testing.T) {
	const segs, r = 8, 0.011
	s := Handle([]Vec{{0.044, 0.172, 0}, {0.108, 0.164, 0}, {0.122, 0.128, 0}, {0.112, 0.092, 0}, {0.092, 0.076, 0}}, 3, segs, r, r, 0.4)
	rings := len(s.P)/(segs+1) - 2
	for i := range rings {
		ring := s.P[i*(segs+1) : i*(segs+1)+segs]
		var mid Vec
		for _, p := range ring {
			mid = Add(mid, Scale(p, 1.0/segs))
		}
		for k, p := range ring {
			if got := Len(Sub(p, mid)); got < r*0.999 || got > r*1.401 {
				t.Errorf("ring %d is %.4f wide, want %.4f to %.4f", i, got, r, r*1.4)
			}
			if i > 0 {
				// Each ring lies wholly in front of the one before it.
				q := s.P[(i-1)*(segs+1)+k]
				var was Vec
				for _, o := range s.P[(i-1)*(segs+1) : (i-1)*(segs+1)+segs] {
					was = Add(was, Scale(o, 1.0/segs))
				}
				if Dot(Sub(p, q), Sub(mid, was)) <= 0 {
					t.Errorf("ring %d folds back over ring %d", i, i-1)
				}
			}
		}
	}
}

func TestNormalsKeepCreases(t *testing.T) {
	m := &Model{}
	b := m.Mat("box", "#ffffff", 0.5, 0)
	b.Add(Box(1, 1, 1, 0, 1))
	if len(b.pos) != 24 {
		t.Errorf("a sharp box has %d vertices, want 24", len(b.pos))
	}
	r := m.Mat("round", "#ffffff", 0.5, 0)
	r.Add(Box(1, 1, 1, 0.05, 2))
	for i, n := range r.nrm {
		p := r.pos[i]
		// The middle of a broad face stays flat although its neighbours turn.
		if p.X == 0.5 && math.Abs(float64(p.Y)) <= 0.45 && math.Abs(float64(p.Z)) <= 0.45 && n.X < 0.99 {
			t.Errorf("normal %v at %v, want +X", n, p)
		}
	}
	if _, err := m.Built("box"); err != nil {
		t.Fatal(err)
	}
}
