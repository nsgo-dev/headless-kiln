package groundpatch

import (
	"bytes"
	"math"
	"testing"
)

// cube is a stand-in for a stone: a metre in radius on y = 0.
func cube(int64, int) (Mesh, error) {
	var m Mesh
	for _, f := range [][3]vec3{{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}, {{-1, 0, 0}, {0, 0, 1}, {0, 1, 0}}, {{0, 1, 0}, {0, 0, 1}, {1, 0, 0}}, {{0, -1, 0}, {1, 0, 0}, {0, 0, 1}}, {{0, 0, 1}, {1, 0, 0}, {0, 1, 0}}, {{0, 0, -1}, {0, 1, 0}, {1, 0, 0}}} {
		at := uint32(len(m.Positions))
		for _, s := range [][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
			var p vec3
			for k := range p {
				p[k] = f[0][k] + s[0]*f[1][k] + s[1]*f[2][k]
			}
			p[1]++
			m.Positions, m.Normals = append(m.Positions, p), append(m.Normals, f[0])
		}
		m.Indices = append(m.Indices, at, at+1, at+2, at, at+2, at+3)
	}
	return m, nil
}

func options() Options {
	return Options{Width: 8, Depth: 8, Biome: "meadow", Relief: -1, Edge: "cut", Tufts: 1, Stones: 1, Flowers: 1, Texture: 128, Seed: 3, Stone: cube}
}

func build(t *testing.T, o Options) *Ground {
	t.Helper()
	g, err := Build(o)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func square(x, z, r float64) [][3][2]float64 {
	a, b, c, d := [2]float64{x - r, z - r}, [2]float64{x + r, z - r}, [2]float64{x + r, z + r}, [2]float64{x - r, z + r}
	return [][3][2]float64{{a, b, c}, {a, c, d}}
}

func TestBuildIsUnevenAndDeterministic(t *testing.T) {
	g, again := build(t, options()), build(t, options())
	lo, hi := math.Inf(1), math.Inf(-1)
	for i, p := range g.Surface.Positions {
		lo, hi = min(lo, p[1]), max(hi, p[1])
		if g.Surface.Normals[i][1] < 0.5 {
			t.Fatalf("vertex %d faces %v, not up", i, g.Surface.Normals[i])
		}
		if p != again.Surface.Positions[i] {
			t.Fatalf("two builds differ at vertex %d", i)
		}
	}
	if hi-lo < 0.08 || hi-lo > 1 {
		t.Errorf("the ground spans %.3f m in height, want it uneven yet walkable", hi-lo)
	}
	if !bytes.Equal(g.Color.Pix, again.Color.Pix) || len(g.Grass.Indices) != len(again.Grass.Indices) {
		t.Error("two builds paint or strew differently")
	}
	for _, k := range []string{"tufts", "stones", "flowers"} {
		if g.Placed[k] == 0 {
			t.Errorf("no %s on a meadow: %v", k, g.Placed)
		}
	}
	if len(g.Sides.Indices) == 0 || g.SideColor == nil {
		t.Error("a cut edge shows no soil")
	}
}

// TestPropsStandWithoutFloating is the point of the package: under the whole of a prop's foot the ground reaches it, and does not swallow it.
func TestPropsStandWithoutFloating(t *testing.T) {
	o := options()
	o.Relief = 0.8
	o.Clearings = []Circle{}
	// The second stands within the outline of the first, as a fire does between a tent and its pegs, and the third close beside it.
	feet := [][3]float64{{0, 0, 0.9}, {0.5, 0.5, 0.3}, {-1.3, 0.2, 0.3}, {-2.5, 2, 0.4}, {2.6, -2.4, 0.15}, {2.4, 2.5, 0.6}}
	for _, f := range feet {
		o.Props = append(o.Props, square(f[0], f[1], f[2]))
	}
	g := build(t, o)
	for i, f := range feet {
		for k := range 81 {
			x, z := f[0]+f[2]*(float64(k%9)/4-1), f[1]+f[2]*(float64(k/9)/4-1)
			y, ok := g.Height(x, z)
			if !ok {
				t.Fatalf("no ground under prop %d at %g,%g", i, x, z)
			}
			if gap := g.Rest[i] - y; gap > 1e-6 || gap < -0.004 {
				t.Errorf("prop %d at %g,%g: its foot is %.4f m above the ground", i, x, z, gap)
			}
		}
	}
	for _, m := range []*Mesh{&g.Grass, &g.Stones, &g.Flowers} {
		for _, p := range m.Positions {
			for i, f := range feet {
				if max(math.Abs(p[0]-f[0]), math.Abs(p[2]-f[1])) < f[2]*0.8 {
					t.Fatalf("something grows through prop %d at %v", i, p)
				}
			}
		}
	}
}

func TestHeightIsTheMeshes(t *testing.T) {
	for _, edge := range Edges {
		o := options()
		o.Edge = edge
		g := build(t, o)
		m := &g.Surface
		for i := 0; i+2 < len(m.Indices); i += 31 * 3 {
			a, b, c := m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]]
			x, y, z := (a[0]+b[0]+c[0])/3, (a[1]+b[1]+c[1])/3, (a[2]+b[2]+c[2])/3
			if got, ok := g.Height(x, z); !ok || math.Abs(got-y) > 1e-6 {
				t.Fatalf("%s: height at %g,%g is %g %v, the mesh has %g", edge, x, z, got, ok, y)
			}
		}
		if _, ok := g.Height(50, 0); ok {
			t.Errorf("%s: there is ground 50 m away", edge)
		}
	}
}

// TestWornGroundIsBare checks that the path and the clearing show soil where the meadow around them is green, and that nothing grows in the clearing.
func TestWornGroundIsBare(t *testing.T) {
	o := options()
	o.Clearings, o.Paths = []Circle{{X: 1, Z: 1, R: 1.4}}, [][][2]float64{{{1, 1}, {1, 4}}}
	g := build(t, o)
	green := func(x, z float64) float64 {
		n, sum := 0, 0.0
		for dx := -3; dx <= 3; dx++ {
			for dz := -3; dz <= 3; dz++ {
				c := g.Color.RGBAAt(int((x/o.Width+0.5)*128)+dx, int((z/o.Depth+0.5)*128)+dz)
				sum += float64(c.G) - float64(c.R)
				n++
			}
		}
		return sum / float64(n)
	}
	grass := green(-2.5, -2.5)
	for _, p := range [][2]float64{{1, 1}, {1, 3.2}} {
		if bare := green(p[0], p[1]); bare > grass-10 {
			t.Errorf("at %v the ground is as green as the grass: %.1f against %.1f", p, bare, grass)
		}
	}
	for _, p := range g.Grass.Positions {
		if math.Hypot(p[0]-1, p[2]-1) < 0.7 {
			t.Fatalf("grass grows in the clearing at %v", p)
		}
	}
}

func TestSoftEdgeEndsLevel(t *testing.T) {
	o := options()
	o.Edge = "soft"
	g := build(t, o)
	if len(g.Sides.Indices) != 0 {
		t.Error("a soft edge has cut sides")
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for i := range g.nx + 1 {
		for _, k := range []int{i, g.nz*(g.nx+1) + i} {
			lo, hi = min(lo, g.Surface.Positions[k][1]), max(hi, g.Surface.Positions[k][1])
		}
	}
	if hi-lo > 1e-9 {
		t.Errorf("the rim spans %g m in height", hi-lo)
	}
}

func TestBiomesAndShares(t *testing.T) {
	for _, b := range Biomes() {
		o := options()
		o.Biome, o.Width = b, 5
		if g := build(t, o); len(g.Surface.Indices) == 0 || g.Color.Bounds().Dx() != 128 {
			t.Errorf("%s: no ground", b)
		}
	}
	o := options()
	o.Tufts, o.Stones, o.Flowers, o.Clearings, o.Paths = 0, 0, 0, []Circle{}, [][][2]float64{}
	if g := build(t, o); len(g.Grass.Indices)+len(g.Stones.Indices)+len(g.Flowers.Indices)+len(g.Leaves.Indices) > 0 {
		t.Errorf("bare ground has %v on it", g.Placed)
	}
	for _, bad := range []func(*Options){func(o *Options) { o.Biome = "moon" }, func(o *Options) { o.Edge = "torn" }, func(o *Options) { o.Width = 0 }} {
		o := options()
		bad(&o)
		if _, err := Build(o); err == nil {
			t.Errorf("%+v is accepted", o)
		}
	}
}
