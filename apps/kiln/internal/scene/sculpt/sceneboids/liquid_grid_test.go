package sceneboids

import (
	"math"
	"math/rand/v2"
	"runtime"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// TestLiquidPressureSolves solves for a pool with waves round a post and drops over it at two sizes: the answer fits, takes about as many iterations on the finer grid and is the same on one core.
func TestLiquidPressureSolves(t *testing.T) {
	for _, n := range []int{24, 64} {
		rng := rand.New(rand.NewPCG(1, 2))
		solid, wet := make([]bool, n*n*n), make([]bool, n*n*n)
		for c := range solid {
			x, y, z := float64(c%n)/float64(n), float64(c/n%n)/float64(n), float64(c/n/n)/float64(n)
			solid[c] = math.Abs(x-0.6) < 0.06 && math.Abs(z-0.3) < 0.06 && y < 0.5
			wet[c] = !solid[c] && (y < 0.4+0.1*math.Sin(9*x+3*z) || rng.Float64() < 0.002)
		}
		at := func(i, j, k int) int {
			if i < 0 || j < 0 || k < 0 || i >= n || j >= n || k >= n || solid[i+n*(j+n*k)] {
				return -1
			}
			return i + n*(j+n*k)
		}
		sides := [6][3]int{{1}, {-1}, {0, 1}, {0, -1}, {0, 0, 1}, {0, 0, -1}}
		open := func(i, j, k int) float32 {
			var sum float32
			for _, d := range sides {
				if at(i+d[0], j+d[1], k+d[2]) >= 0 {
					sum++
				}
			}
			return sum
		}
		build := func() *liquidPressure {
			return newLiquidPressure([3]int{n, n, n}, func(c int) bool { return wet[c] }, open)
		}
		p := build()
		cells := p.levels[0].cells[:p.levels[0].n]
		b := make([]float64, len(cells))
		for i := range b {
			b[i] = rng.Float64()
		}
		x, iterations := p.solve(slices.Clone(b))
		x = slices.Clone(x)
		if iterations > 20 {
			t.Errorf("%d cells took %d iterations, want at most 20", len(cells), iterations)
		}
		of := map[int]float64{}
		for i, c := range cells {
			of[int(c)] = x[i]
		}
		for i, c := range cells {
			ci, cj, ck := int(c)%n, int(c)/n%n, int(c)/n/n
			ax := float64(open(ci, cj, ck)) * x[i]
			for _, d := range sides {
				if nb := at(ci+d[0], cj+d[1], ck+d[2]); nb >= 0 && wet[nb] {
					ax -= of[nb]
				}
			}
			if open(ci, cj, ck) > 0 && math.Abs(ax-b[i]) > 1e-2 {
				t.Fatalf("cell %d of %d is off by %g", i, len(cells), ax-b[i])
			}
		}
		cores := runtime.GOMAXPROCS(1)
		again, _ := build().solve(slices.Clone(b))
		runtime.GOMAXPROCS(cores)
		if !slices.Equal(x, again) {
			t.Errorf("%d cells solve differently on one core", len(cells))
		}
	}
}

// TestLiquidSurfaceMeshIsClosed meshes distances a surface net finds hard: cut off by walls, full and random.
func TestLiquidSurfaceMeshIsClosed(t *testing.T) {
	size := [3]int{49, 41, 33}
	const hf = 1.0 / 48
	ball := func(cx float64) func(x, y, z float64) float64 {
		return func(x, y, z float64) float64 { return math.Hypot(math.Hypot(x-cx, y-0.4), z-0.33) - 0.25 }
	}
	rng := rand.New(rand.NewPCG(2, 3))
	whole := 4 * math.Pi / 3 * 0.25 * 0.25 * 0.25
	for _, c := range []struct {
		name   string
		phi    func(x, y, z float64) float64
		volume float64
	}{
		{"ball", ball(0.5), whole},
		{"ball in a wall", ball(0), whole / 2},
		{"pool", func(_, y, _ float64) float64 { return y - 0.3 }, 0.3 * 32 / 48},
		{"full", func(_, _, _ float64) float64 { return -1 }, 40.0 / 48 * 32 / 48},
		{"noise", func(_, _, _ float64) float64 { return rng.Float64() - 0.3 }, 0},
	} {
		l := &liquidLevel{n: size, hf: hf, phi: make([]float32, size[0]*size[1]*size[2])}
		for i := range l.phi {
			l.phi[i] = float32(c.phi(float64(i%size[0])*hf, float64(i/size[0]%size[1])*hf, float64(i/size[0]/size[1])*hf))
		}
		m := netSurface(l)
		for _, passes := range []int{0, 1} {
			smoothSurface(&m, l.lo, [3]float64{1, 40.0 / 48, 32.0 / 48}, 2*hf, passes)
			if open := openEdges(m); open > 0 {
				t.Errorf("%s has %d open edges after %d passes", c.name, open, passes)
			}
			if v := meshVolume(m); c.volume > 0 && math.Abs(v-c.volume) > 0.02*c.volume {
				t.Errorf("%s holds %.5f after %d passes, want %.5f", c.name, v, passes, c.volume)
			}
		}
		if c.volume == 0 {
			continue
		}
		// Merging triangles keeps it closed and as full, with a fraction of them.
		sim := &liquidSim{nx: 24, ny: 20, nz: 16, h: 2 * hf}
		m.Normals = make([]math3d.Vec3, len(m.Positions))
		for i := range m.Normals {
			m.Normals[i].Y = 1
		}
		walls := sim.squareWalls(&m)
		m.UVs = make([]math3d.Vec2, len(m.Positions))
		for i := walls; i < len(m.Normals); i++ {
			if n := m.Normals[i]; n.X*n.X+n.Y*n.Y+n.Z*n.Z != 1 || n.X*n.Y != 0 || n.Y*n.Z != 0 {
				t.Fatalf("%s has normal %v on a wall", c.name, n)
			}
		}
		full, held := len(m.Indices), meshVolume(m)
		slim, err := sim.slim(m, walls)
		if err != nil {
			t.Fatal(err)
		}
		if len(slim.UVs) != len(slim.Positions) || len(slim.UV2s) != 0 {
			t.Errorf("%s has %d depths for %d vertices", c.name, len(slim.UVs), len(slim.Positions))
		}
		if open := openEdges(welded(slim)); open > 0 {
			t.Errorf("slimmed %s has %d open edges", c.name, open)
		}
		if v := meshVolume(slim); math.Abs(v-held) > 0.01*held {
			t.Errorf("slimmed %s holds %.5f, want %.5f", c.name, v, held)
		}
		if len(slim.Indices) > full/3 {
			t.Errorf("slimmed %s keeps %d of %d triangles", c.name, len(slim.Indices)/3, full/3)
		}
	}
}

// welded is m with the vertices that share a place made one.
func welded(m render3d.Mesh) render3d.Mesh {
	at := map[math3d.Vec3]uint32{}
	out := render3d.Mesh{Positions: m.Positions, Indices: make([]uint32, len(m.Indices))}
	for i, v := range m.Indices {
		p := m.Positions[v]
		if _, ok := at[p]; !ok {
			at[p] = v
		}
		out.Indices[i] = at[p]
	}
	return out
}

// openEdges counts the edges of m not run through as often one way as the other.
func openEdges(m render3d.Mesh) int {
	edges := map[[2]uint32]int{}
	for t := 0; t+2 < len(m.Indices); t += 3 {
		for c := range 3 {
			edges[[2]uint32{m.Indices[t+c], m.Indices[t+(c+1)%3]}]++
		}
	}
	open := 0
	for e, n := range edges {
		if edges[[2]uint32{e[1], e[0]}] != n {
			open++
		}
	}
	return open
}

// TestLiquidFieldNearASurface compares the field's answers near a ball and a box with the meshes' own: most cells on a surface can use the field, the ones on the box's edges cannot, and no answer is far off.
func TestLiquidFieldNearASurface(t *testing.T) {
	sc := loadRigidScene(t, `      - {id: domain, "y": 0.5, mesh: box}
      - {id: ball, x: -0.2, "y": 0.5, scaleX: 0.4, scaleY: 0.4, scaleZ: 0.4, mesh: sphere}
      - {id: crate, x: 0.25, "y": 0.41, scaleX: 0.3, scaleY: 0.3, scaleZ: 0.3, mesh: box}
`)
	opts := liquidOpts(1)
	opts.Resolution = 48
	var domain *rigidNode
	var things []*rigidNode
	for _, n := range rigidNodes(sc.Built) {
		if n.name == "domain" {
			domain = n
		} else {
			things = append(things, n)
		}
	}
	s, err := newLiquidSim(domain, opts)
	if err != nil {
		t.Fatal(err)
	}
	f := s.meshField(things)
	s.findSmooth(f)
	rng := rand.New(rand.NewPCG(3, 4))
	close, byField := 0, 0
	for range 200000 {
		p := [3]float64{rng.Float64() - 0.5, rng.Float64(), rng.Float64() - 0.5}
		if math.Abs(f.Sample(s, p)) > s.h {
			continue
		}
		close++
		if f.smooth[s.CellOf(p)] {
			byField++
		}
		want, wantN, _ := f.exact(p)
		got, n, _ := f.near(s, p)
		if math.Abs(got-want) > 0.05*s.h {
			t.Fatalf("at %v: %.4f cells from the surface, want %.4f", p, got/s.h, want/s.h)
		}
		if dot := n[0]*wantN[0] + n[1]*wantN[1] + n[2]*wantN[2]; dot < 0.96 {
			t.Fatalf("at %v: normal %v, want %v", p, n, wantN)
		}
	}
	if share := float64(byField) / float64(close); share < 0.5 || share > 0.98 {
		t.Fatalf("the field answers for %.0f %% of the points near a surface", 100*share)
	}
}
