package sceneuvslim

import (
	"math"
	"runtime"
	"slices"
	"testing"
)

// revolved is a surface of revolution around y: ring by ring the radius and height of profile, sides vertices around. Rings of no radius are one vertex. closed joins the last ring to the first.
func revolved(profile [][2]float64, sides int, closed bool) ([][3]float64, [][3]int32) {
	var pos [][3]float64
	var tris [][3]int32
	rings := make([][]int32, len(profile))
	for r, p := range profile {
		for i := range sides {
			if p[0] == 0 && i > 0 {
				rings[r] = append(rings[r], rings[r][0])
				continue
			}
			sin, cos := math.Sincos(2 * math.Pi * float64(i) / float64(sides))
			rings[r] = append(rings[r], int32(len(pos)))
			pos = append(pos, [3]float64{p[0] * cos, p[1], -p[0] * sin})
		}
	}
	add := func(a, b, c int32) {
		if a != b && b != c && c != a {
			tris = append(tris, [3]int32{a, b, c})
		}
	}
	last := len(rings) - 1
	if closed {
		last++
	}
	for r := range last {
		lo, hi := rings[r], rings[(r+1)%len(rings)]
		for i := range sides {
			j := (i + 1) % sides
			add(lo[i], lo[j], hi[j])
			add(lo[i], hi[j], hi[i])
		}
	}
	return pos, tris
}

// ball is a profile of revolved from one pole to the latitude end, in radians from it.
func ball(rings int, end float64) [][2]float64 {
	var out [][2]float64
	for i := range rings + 1 {
		sin, cos := math.Sincos(end * float64(i) / float64(rings))
		if sin < 1e-9 {
			sin = 0
		}
		out = append(out, [2]float64{sin, -cos})
	}
	return out
}

// snowman is two balls and a long thin arm along the axis, as a body with a limb.
func snowman() [][2]float64 {
	var out [][2]float64
	for i := range 81 {
		y := float64(i) / 80 * 6
		r := 0.18
		if y < 2 {
			r = math.Max(r, math.Sqrt(max(1-(y-1)*(y-1), 0)))
		}
		if i == 0 || i == 80 {
			r = 0
		}
		out = append(out, [2]float64{r, y})
	}
	return out
}

func joined(a, b, t, o int32) Join { return Joined }

func problemOf(pos [][3]float64, tris [][3]int32) ([]Rest, *Problem) {
	rests := make([]Rest, len(tris))
	for i, t := range tris {
		rests[i] = RestOf(pos[t[0]], pos[t[1]], pos[t[2]])
	}
	return rests, New(len(pos), tris, rests, nil)
}

func TestMinimizeFlattensWhatIsFlat(t *testing.T) {
	// A cone opens flat without any stretch, however it starts.
	pos, tris := revolved([][2]float64{{0.2, 0}, {0.5, 1}, {0.8, 2}, {1.1, 3}}, 24, false)
	s := NewSurface(pos, tris, joined)
	p := s.open(s.Pieces(nil)[0])
	if !p.disk() {
		t.Fatalf("a cone with two rims was not opened into a disk: %d loops", len(p.loops))
	}
	_, problem := problemOf(p.pos, p.tris)
	uv := Circle(len(p.pos), p.tris, p.loops[0], func(a, b int32) float64 { return 1 }, problem.area)
	if !Whole(p.tris, uv) {
		t.Fatal("the circle turns triangles over")
	}
	problem.Minimize(uv, 200, nil)
	if !Whole(p.tris, uv) {
		t.Fatal("minimizing turned triangles over")
	}
	if e := problem.Energy(uv); e > 4.0001 {
		t.Errorf("energy %v, want 4", e)
	}
	if l2 := problem.Stretch(uv); l2 > 1.0001 {
		t.Errorf("stretch %v, want 1", l2)
	}
}

// TestEnergyGradient checks the gradient and that both quadratics share it by taking a tiny step.
func TestEnergyGradient(t *testing.T) {
	pos, tris := revolved(ball(8, 1.2), 12, false)
	_, problem := problemOf(pos, tris)
	uv := make([][2]float64, len(pos))
	for v, p := range pos {
		uv[v] = [2]float64{1.3*p[0] + 0.2*p[2] + 0.1*p[0]*p[0], -0.7*p[2] + 0.1*p[0]}
	}
	problem.linearize(uv, false)
	grad := make([][2]float64, len(uv))
	for i, tri := range tris {
		for k, v := range tri {
			grad[v][0] += problem.pull[i][2*k]
			grad[v][1] += problem.pull[i][2*k+1]
		}
	}
	const h = 1e-6
	for v := range uv {
		for c := range 2 {
			at := uv[v][c]
			uv[v][c] = at + h
			up := problem.Energy(uv)
			uv[v][c] = at - h
			down := problem.Energy(uv)
			uv[v][c] = at
			if want := (up - down) / (2 * h); math.Abs(want-grad[v][c]) > 1e-6*(1+math.Abs(want)) {
				t.Fatalf("vertex %d, coordinate %d: gradient %v, want %v", v, c, grad[v][c], want)
			}
		}
	}
}

func TestCharts(t *testing.T) {
	ring := func() [][2]float64 {
		var out [][2]float64
		for i := range 24 {
			sin, cos := math.Sincos(2 * math.Pi * float64(i) / 24)
			out = append(out, [2]float64{1 + 0.35*cos, 0.35 * sin})
		}
		return out
	}
	for _, tc := range []struct {
		name   string
		mesh   func() ([][3]float64, [][3]int32)
		charts int // at most
	}{
		{"ball", func() ([][3]float64, [][3]int32) { return revolved(ball(24, math.Pi), 32, false) }, 4},
		{"torus", func() ([][3]float64, [][3]int32) { return revolved(ring(), 48, true) }, 8},
		{"snowman", func() ([][3]float64, [][3]int32) { return revolved(snowman(), 32, false) }, 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pos, tris := tc.mesh()
			run := func(procs int) []Chart {
				defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(procs))
				return NewSurface(pos, tris, joined).Charts(1.1)
			}
			charts := run(1)
			t.Logf("%d charts", len(charts))
			if len(charts) > tc.charts {
				t.Errorf("%d charts, want at most %d", len(charts), tc.charts)
			}
			seen := make([]bool, len(tris))
			for i, c := range charts {
				if !c.Whole || !c.Clear || c.Stretch > 1.1 || !Whole(c.Tris, c.UV) {
					t.Errorf("chart %d of %d faces: stretch %v, whole %v, clear %v", i, len(c.Faces), c.Stretch, c.Whole, c.Clear)
				}
				for _, f := range c.Faces {
					if seen[f] {
						t.Fatalf("face %d is in two charts", f)
					}
					seen[f] = true
				}
			}
			if slices.Contains(seen, false) {
				t.Error("a face is in no chart")
			}
			for i, c := range run(8) {
				if !slices.Equal(c.Faces, charts[i].Faces) || !slices.Equal(c.UV, charts[i].UV) {
					t.Fatalf("chart %d differs on eight processors", i)
				}
			}
		})
	}
}

// spiral is a flat strip that runs around the origin for so many turns.
func spiral(turns float64) (uv [][2]float64, tris [][3]int32) {
	const n = 60
	for i := range n + 1 {
		sin, cos := math.Sincos(2 * math.Pi * turns * float64(i) / n)
		uv = append(uv, [2]float64{cos, sin}, [2]float64{2 * cos, 2 * sin})
		if i > 0 {
			a := int32(2 * i)
			tris = append(tris, [3]int32{a - 2, a - 1, a + 1}, [3]int32{a - 2, a + 1, a})
		}
	}
	return uv, tris
}

// TestMinimizeApart lays out a strip whose true shape lies over itself.
func TestMinimizeApart(t *testing.T) {
	flat, tris := spiral(1.05)
	pos := make([][3]float64, len(flat))
	for v, p := range flat {
		pos[v] = [3]float64{p[0], p[1], 0}
	}
	rests, problem := problemOf(pos, tris)
	loops := Loops(len(pos), tris)
	free := InCircle(pos, tris, loops[0], problem.Area())
	uv := slices.Clone(free)
	problem.Minimize(free, 100, nil)
	if !Overlaps(free, loops) || problem.Stretch(free) > 1.001 {
		t.Fatalf("the strip does not lie over itself to begin with, or is stretched: %v", problem.Stretch(free))
	}
	l2 := MinimizeApart(uv, tris, rests, loops, nil, 60, -1, func(_ int, last, now float64) bool { return last-now > 1e-4 })
	if Overlaps(uv, loops) || !Whole(tris, uv) {
		t.Error("the strip lies over itself or has turned triangles")
	}
	if l2 > 1.1 {
		t.Errorf("stretch %v", l2)
	}
}

func TestOverlaps(t *testing.T) {
	// A spiral strip that runs one and a half times around lies over itself; one that stops short of a turn does not.
	for _, tc := range []struct {
		turns float64
		want  bool
	}{{0.9, false}, {1.5, true}} {
		uv, tris := spiral(tc.turns)
		if !Whole(tris, uv) {
			t.Fatal("the strip is turned over")
		}
		loops := Loops(len(uv), tris)
		if len(loops) != 1 || len(loops[0]) != len(uv) {
			t.Fatalf("loops %v", loops)
		}
		if got := Overlaps(uv, loops); got != tc.want {
			t.Errorf("%v turns: overlaps %v", tc.turns, got)
		}
	}
}

func TestRestOfSlivers(t *testing.T) {
	for _, p := range [][3][3]float64{
		{{0, 0, 0}, {1, 0, 0}, {0.5, 0, 0}},
		{{0, 0, 0}, {1e-9, 0, 0}, {1, 0, 0}},
		{{0, 0, 0}, {1, 0, 0}, {1, 1e-12, 0}},
		{{0, 0, 0}, {0, 0, 0}, {1, 0, 0}},
	} {
		if r := RestOf(p[0], p[1], p[2]); !(r.area() > 1e-4) || math.Abs(r.X) > 1 || r.L > 1 || r.Y > 1.001 {
			t.Errorf("%v: %+v", p, r)
		}
	}
	if r := RestOf([3]float64{}, [3]float64{}, [3]float64{}); r != (Rest{}) {
		t.Errorf("a point has the shape %+v", r)
	}
}
