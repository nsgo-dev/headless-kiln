package scenevoxel

import (
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
)

// box is the closed box lo..hi, without its top when open.
func box(lo, hi vec3, open bool) [][3]vec3 {
	v := func(n int) vec3 {
		p := lo
		for a := range 3 {
			if n>>a&1 != 0 {
				p[a] = hi[a]
			}
		}
		return p
	}
	var out [][3]vec3
	for _, f := range [][4]int{{0, 2, 3, 1}, {0, 1, 5, 4}, {0, 4, 6, 2}, {1, 3, 7, 5}, {2, 6, 7, 3}, {4, 5, 7, 6}} {
		out = append(out, [3]vec3{v(f[0]), v(f[1]), v(f[2])}, [3]vec3{v(f[0]), v(f[2]), v(f[3])})
	}
	if open {
		out = out[:10]
	}
	return out
}

// sphere is a sphere of rings of quads, cut off above z = top.
func sphere(c vec3, r float64, rings int, top float64) [][3]vec3 {
	at := func(i, j int) vec3 {
		lat, lon := math.Pi*float64(i)/float64(rings), math.Pi*float64(j%(2*rings))/float64(rings)
		if i == 0 || i == rings {
			lon = 0
		}
		return vec3{c[0] + r*math.Sin(lat)*math.Cos(lon), c[1] + r*math.Sin(lat)*math.Sin(lon), c[2] + r*math.Cos(lat)}
	}
	var out [][3]vec3
	for i := range rings {
		for j := range 2 * rings {
			a, b, d, e := at(i, j), at(i+1, j), at(i+1, j+1), at(i, j+1)
			if a[2] > top {
				continue
			}
			if i > 0 {
				out = append(out, [3]vec3{a, b, e})
			}
			if i < rings-1 {
				out = append(out, [3]vec3{b, d, e})
			}
		}
	}
	return out
}

func turned(tris [][3]vec3) [][3]vec3 {
	out := slices.Clone(tris)
	for i, t := range out {
		out[i] = [3]vec3{t[0], t[2], t[1]}
	}
	return out
}

// checkClosed fails unless every edge of s is used once each way.
func checkClosed(t *testing.T, s *Surface) {
	t.Helper()
	uses := map[[2]int32]int{}
	for _, q := range s.Quads {
		for k := range 4 {
			uses[[2]int32{q[k], q[(k+1)%4]}]++
		}
	}
	for e, n := range uses {
		if n != 1 || uses[[2]int32{e[1], e[0]}] != 1 {
			t.Fatalf("edge %v is used %d times one way and %d the other", e, n, uses[[2]int32{e[1], e[0]}])
		}
	}
}

func volume(s *Surface) float64 {
	v := 0.0
	at := func(i int32) vec3 {
		p := s.Positions[i]
		return vec3{float64(p[0]), float64(p[1]), float64(p[2])}
	}
	for _, q := range s.Quads {
		a, b, c, d := at(q[0]), at(q[1]), at(q[2]), at(q[3])
		v += dot3(a, cross3(b, c)) + dot3(a, cross3(c, d))
	}
	return v / 6
}

// TestRemeshInsideIsTheWindingNumber compares every voxel with the generalized winding number there, on closed, crossing, nested, inside-out, open and torn surfaces.
func TestRemeshInsideIsTheWindingNumber(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	var soup [][3]vec3
	for range 40 {
		c := vec3{r.Float64(), r.Float64(), r.Float64()}
		var tri [3]vec3
		for k := range tri {
			tri[k] = add3(c, scale3(vec3{r.Float64() - 0.5, r.Float64() - 0.5, r.Float64() - 0.5}, 0.8))
		}
		soup = append(soup, tri)
	}
	ball := sphere(vec3{}, 1, 12, 2)
	torn := sphere(vec3{}, 1, 12, 2)
	for i := range torn {
		// Every face shrinks a little, so none shares an edge with another.
		m := scale3(add3(add3(torn[i][0], torn[i][1]), torn[i][2]), 1.0/3)
		for k := range 3 {
			torn[i][k] = add3(m, scale3(sub3(torn[i][k], m), 0.97))
		}
	}
	for name, tris := range map[string][][3]vec3{
		"box":        box(vec3{}, vec3{1, 1, 1}, false),
		"ball":       ball,
		"crossing":   slices.Concat(ball, sphere(vec3{0.7, 0.2, 0.1}, 0.8, 10, 2)),
		"nested":     slices.Concat(ball, sphere(vec3{0.1}, 0.5, 8, 2)),
		"cavity":     slices.Concat(ball, turned(sphere(vec3{0.1}, 0.5, 8, 2))),
		"inside out": turned(ball),
		"open box":   box(vec3{}, vec3{1, 1, 1}, true),
		"open ball":  sphere(vec3{}, 1, 16, 0.3),
		"two open":   slices.Concat(sphere(vec3{}, 1, 12, 0.5), turned(sphere(vec3{0.8, 0.3, 0.2}, 0.7, 12, 0.4))),
		"torn":       torn,
		"soup":       soup,
		"two faces":  {{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}}, {{0, 0, 0}, {0, 1, 0}, {0, 0, 1}}},
	} {
		t.Run(name, func(t *testing.T) {
			lo, hi := vec3{9, 9, 9}, vec3{-9, -9, -9}
			for _, tri := range tris {
				for _, p := range tri {
					for a := range 3 {
						lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
					}
				}
			}
			g, err := newGrid(lo, hi, 0.047)
			if err != nil {
				t.Fatal(err)
			}
			in := make([][3]vec3, len(tris))
			for i := range tris {
				for k := range 3 {
					in[i][k] = g.toGrid(tris[i][k])
				}
			}
			s := &solid{grid: g, bits: make([]uint64, g.words*g.n[1]*g.n[2])}
			c := newCaps(in)
			all := in
			if c != nil {
				all = slices.Concat(in, c.tris)
			}
			x, err := g.cast(all, 0)
			if err != nil {
				t.Fatal(err)
			}
			s.fill(x)
			if c != nil {
				s.uncap(x, c)
			}
			w := scenemesh.NewWindingBVH(scenecore8.NewSurfaceBVH(in))
			wrong, inside := 0, 0
			for k := range g.n[2] {
				for j := range g.n[1] {
					for i := range g.n[0] {
						// The reference is itself approximate away from the surface; a voxel it cannot tell is let pass.
						v := math.Abs(w.Eval(vec3{float64(i), float64(j), float64(k)}))
						in := s.inside([3]int{i, j, k})
						if in {
							inside++
						}
						if in != (v >= 0.5) && math.Abs(v-0.5) > 0.02 {
							wrong++
						}
					}
				}
			}
			if wrong > 0 {
				t.Errorf("%d of %d voxels are on the wrong side", wrong, g.n[0]*g.n[1]*g.n[2])
			}
			t.Logf("%d inside, caps %v", inside, c != nil)
			got, err := Remesh(tris, 0.047, false)
			if inside == 0 {
				if !errors.Is(err, ErrEmpty) {
					t.Errorf("error %v without a voxel inside, want ErrEmpty", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			checkClosed(t, got)
		})
	}
}

// TestRemeshLiesOnTheSurface measures a remeshed sphere, whose vertices must lie on it far more closely than the voxels are wide.
func TestRemeshLiesOnTheSurface(t *testing.T) {
	const voxel = 0.05
	s, err := Remesh(sphere(vec3{0.3, -0.2, 0.1}, 1, 400, 2), voxel, false)
	if err != nil {
		t.Fatal(err)
	}
	checkClosed(t, s)
	worst, sum := 0.0, 0.0
	for _, p := range s.Positions {
		d := math.Abs(math.Sqrt(math.Pow(float64(p[0])-0.3, 2)+math.Pow(float64(p[1])+0.2, 2)+math.Pow(float64(p[2])-0.1, 2)) - 1)
		worst, sum = max(worst, d), sum+d*d
	}
	rms := math.Sqrt(sum / float64(len(s.Positions)))
	t.Logf("the vertices are %.2g voxels off the sphere (rms), %.2g at worst", rms/voxel, worst/voxel)
	if rms > 0.002*voxel || worst > 0.01*voxel {
		t.Errorf("the vertices are %.2g voxels off the sphere (rms), %.2g at worst", rms/voxel, worst/voxel)
	}
	if v, want := volume(s), 4*math.Pi/3; math.Abs(v-want) > 0.002*want {
		t.Errorf("volume %v, want %v", v, want)
	}
}

// TestRemeshVoxelSize checks that a box a whole number of voxels wide comes back with that many cells and its own size.
func TestRemeshVoxelSize(t *testing.T) {
	s, err := Remesh(box(vec3{1, 2, 3}, vec3{2, 2.5, 3.75}, false), 0.05, true)
	if err != nil {
		t.Fatal(err)
	}
	// Each side has a row of cells more than voxels inside it, whose corners the vertices on its edges are.
	lo, hi := s.Positions[0], s.Positions[0]
	for _, p := range s.Positions {
		for a := range 3 {
			lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
		}
	}
	if want := 2 * (20*10 + 10*15 + 20*15); len(s.Quads) != want {
		t.Errorf("%d quads, want %d", len(s.Quads), want)
	}
	for a := range 3 {
		if math.Abs(float64(lo[a])-[3]float64{1, 2, 3}[a]) > 1e-5 || math.Abs(float64(hi[a])-[3]float64{2, 2.5, 3.75}[a]) > 1e-5 {
			t.Errorf("the box came back as %v..%v", lo, hi)
		}
	}
}

func TestRemeshSharp(t *testing.T) {
	s, err := Remesh(box(vec3{}, vec3{1, 1, 1}, false), 0.07, true)
	if err != nil {
		t.Fatal(err)
	}
	checkClosed(t, s)
	if s.Feature == nil {
		t.Fatal("no vertex is on an edge of the box")
	}
	corners := 0
	for i, p := range s.Positions {
		on := 0
		for _, x := range p {
			if math.Abs(float64(x)) < 1e-5 || math.Abs(float64(x)-1) < 1e-5 {
				on++
			}
		}
		if on == 0 || s.Feature[i] != (on > 1) {
			t.Fatalf("vertex %v is on %d faces, feature %v", p, on, s.Feature[i])
		}
		if on == 3 {
			corners++
		}
	}
	if corners != 8 {
		t.Errorf("%d corners, want 8", corners)
	}
	if v := volume(s); math.Abs(v-1) > 1e-4 {
		t.Errorf("volume %v, want 1", v)
	}
}

// TestRemeshSharpTouching remeshes two boxes that share an edge, whose surfaces must stay apart there by position too, as a file or a weld would join them.
func TestRemeshSharpTouching(t *testing.T) {
	s, err := Remesh(slices.Concat(box(vec3{}, vec3{1, 1, 1}, false), box(vec3{1, 1, 0}, vec3{2, 2, 1}, false)), 0.05, true)
	if err != nil {
		t.Fatal(err)
	}
	checkClosed(t, s)
	seen := map[[3]float32]bool{}
	for _, p := range s.Positions {
		if seen[p] {
			t.Fatalf("two vertices lie at %v", p)
		}
		seen[p] = true
	}
	if v := volume(s); math.Abs(v-2) > 1e-3 {
		t.Errorf("volume %v, want 2", v)
	}
}

// TestRemeshThin remeshes slanted sheets about a voxel thick, where voxels touch by their corners only, and expects closed surfaces.
func TestRemeshThin(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for range 40 {
		tris := box(vec3{}, vec3{1, 0.8, 0.03 + 0.05*r.Float64()}, false)
		a, b := r.Float64()*3, r.Float64()*3
		for i := range tris {
			for k, p := range tris[i] {
				p = vec3{p[0]*math.Cos(a) - p[2]*math.Sin(a), p[1], p[0]*math.Sin(a) + p[2]*math.Cos(a)}
				tris[i][k] = vec3{p[0], p[1]*math.Cos(b) - p[2]*math.Sin(b), p[1]*math.Sin(b) + p[2]*math.Cos(b)}
			}
		}
		s, err := Remesh(tris, 0.05, false)
		if err != nil {
			t.Fatal(err)
		}
		checkClosed(t, s)
	}
}

// TestRemeshMixedWinding remeshes boxes whose faces do not all face the same way, about which the winding number is over a half well outside, and expects closed surfaces that go no more than half a voxel past the input.
func TestRemeshMixedWinding(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	good := box(vec3{}, vec3{1, 1, 1}, false)
	one := slices.Clone(good)
	copy(one, turned(good[:2]))
	for n := range 30 {
		tris := one
		if n > 0 {
			tris = slices.Clone(good)
			for i, u := range turned(good) {
				if r.IntN(2) == 0 {
					tris[i] = u
				}
			}
			// Some fins between corners of the box as well.
			for range r.IntN(3) {
				a, b, c := good[r.IntN(12)][0], good[r.IntN(12)][1], good[r.IntN(12)][2]
				tris = append(tris, [3]vec3{a, b, c})
			}
		}
		s, err := Remesh(tris, 0.05, n%2 != 0)
		if errors.Is(err, ErrEmpty) && n > 0 {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		checkClosed(t, s)
		for _, p := range s.Positions {
			for _, x := range p {
				if x < -0.0251 || x > 1.0251 {
					t.Fatalf("a vertex lies at %v, well outside the box", p)
				}
			}
		}
	}
}

func TestRemeshRefuses(t *testing.T) {
	if _, err := Remesh(nil, 1, false); !errors.Is(err, ErrEmpty) {
		t.Errorf("no triangles: %v", err)
	}
	if _, err := Remesh(box(vec3{}, vec3{1, 1, 1}, false), 1e-5, false); err == nil {
		t.Error("a grid of 10^15 voxels was not refused")
	}
}

func BenchmarkRemesh(b *testing.B) {
	tris := sphere(vec3{}, 1, 800, 2)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Remesh(tris, 0.005, false); err != nil {
			b.Fatal(err)
		}
	}
}
