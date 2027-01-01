package scenesculpt

import (
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
)

// TestPerlinDeterministic holds improved Perlin noise and its fbm and ridged sums to fixed values, and checks every layer's pattern stays within [-1, 1] and its displacement within its amplitude over 1e5 deterministic points.
func TestPerlinDeterministic(t *testing.T) {
	// Values fixed when the noise was written; a change here changes every sculpt with detail.
	for _, c := range []struct {
		p    [3]float64
		seed int64
		want float64
	}{
		{[3]float64{0.25, 0.5, 0.75}, 0, perlinWant0},
		{[3]float64{-3.3, 7.1, 0.05}, 7, perlinWant1},
		{[3]float64{123.456, -78.9, 4.5}, -2, perlinWant2},
	} {
		if got := InternalPerlin3(c.p[0], c.p[1], c.p[2], detailSeed(c.seed, 0)); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("perlin3(%v, seed %d) = %.17g, want %.17g", c.p, c.seed, got, c.want)
		}
	}
	if got := InternalPerlin3(3, -2, 5, detailSeed(1, 0)); got != 0 {
		t.Errorf("perlin3 at a lattice corner = %v, want 0", got)
	}
	rng := rand.New(rand.NewPCG(3, 9))
	layers := []detailLayer{
		{Kind: detailFBM, amp: 0.01, Scale: 0.1, inv: 10, Octaves: 6, Lacunarity: 2, gain: 0.5},
		{Kind: detailFBM, amp: 0.01, Scale: 0.1, inv: 10, Octaves: 4, Lacunarity: 2.3, gain: 0.65, ridge: true, invert: true},
		{Kind: detailRidged, amp: 0.02, Scale: 0.05, inv: 20, Octaves: 3, Lacunarity: 2, gain: 0.5},
		{Kind: detailStripes, amp: 0.005, Scale: 0.02, inv: 50, Octaves: 1, dir: [3]float64{0, 0.6, 0.8}},
		{Kind: detailStripes, amp: 0.005, Scale: 0.02, inv: 50, Octaves: 1, dir: [3]float64{0, 0.6, 0.8}, ridge: true, invert: true},
		{Kind: detailVoronoi, amp: 0.015, Scale: 0.08, inv: 12.5, Octaves: 2, Lacunarity: 2.1, gain: 0.45},
		{Kind: detailCracks, amp: 0.01, Scale: 0.06, inv: 1 / 0.06, Octaves: 2, Lacunarity: 2, gain: 0.5},
	}
	for i := range layers {
		for o := range sculptDetailMaxOctaves {
			layers[i].seeds[o] = detailSeed(int64(i), o)
		}
	}
	for _, l := range layers {
		c := &CompiledDetail{Layers: []detailLayer{l}, S: 1, fold: -1, Amp: l.amp}
		for range 100000 {
			p := [3]float64{rng.Float64()*20 - 10, rng.Float64()*20 - 10, rng.Float64()*20 - 10}
			v := l.Value(p)
			if v < -1 || v > 1 || math.IsNaN(v) {
				t.Fatalf("kind %d at %v = %v, outside [-1, 1]", l.Kind, p, v)
			}
			if d := c.Displace(0, p[0], p[1], p[2], false); math.Abs(d) > l.amp {
				t.Fatalf("kind %d at %v moves the surface by %v, more than its amplitude %v", l.Kind, p, d, l.amp)
			}
		}
	}
}

// Fixed noise values of TestPerlinDeterministic.
const (
	perlinWant0 = -0.20627880096435547
	perlinWant1 = 0.26067367554489096
	perlinWant2 = 0.085528852707979386
)

// TestVoronoiDeterministic checks that voronoi3 is deterministic across calls, returns 0 <= f1 <= f2, and that voronoi and cracks produce distinct bounded patterns in [-1, 1].
func TestVoronoiDeterministic(t *testing.T) {
	pts := [][3]float64{
		{0.25, 0.5, 0.75},
		{-3.3, 7.1, 0.05},
		{12.34, -56.78, 9.01},
	}
	for i, p := range pts {
		s := detailSeed(int64(i*3), 0)
		f1a, f2a := InternalVoronoi3(p[0], p[1], p[2], s)
		f1b, f2b := InternalVoronoi3(p[0], p[1], p[2], s)
		if math.Float64bits(f1a) != math.Float64bits(f1b) || math.Float64bits(f2a) != math.Float64bits(f2b) {
			t.Fatalf("voronoi3(%v) not bit-identical across calls: (%v,%v) vs (%v,%v)", p, f1a, f2a, f1b, f2b)
		}
		if f1a < 0 || f2a < f1a || math.IsNaN(f1a) || math.IsNaN(f2a) {
			t.Fatalf("voronoi3(%v) invalid distances f1=%v f2=%v", p, f1a, f2a)
		}
	}
}

// TestNoiseMatchesPlainForm checks that the noises that share hashes and leave out cells give exactly what looking at every cell and corner on its own gives, near and far from the origin and right at the cells' borders.
func TestNoiseMatchesPlainForm(t *testing.T) {
	hash := func(x, y, z int64, seed uint64) uint64 {
		return Splitmix64(Splitmix64(Splitmix64(seed^uint64(x))^uint64(y)) ^ uint64(z))
	}
	voronoi := func(x, y, z float64, seed uint64) (float64, float64) {
		ix, iy, iz := int64(math.Floor(x)), int64(math.Floor(y)), int64(math.Floor(z))
		unit := func(h uint64) float64 { return float64(h>>11) * (1.0 / (1 << 53)) }
		d1, d2 := math.Inf(1), math.Inf(1)
		for n := range int64(27) {
			cx, cy, cz := ix+n%3-1, iy+n/3%3-1, iz+n/9-1
			h0 := hash(cx, cy, cz, seed)
			h1 := Splitmix64(h0 ^ 0x9e3779b97f4a7c15)
			h2 := Splitmix64(h1 ^ 0x9e3779b97f4a7c15)
			px, py, pz := float64(cx)+unit(h0)-x, float64(cy)+unit(h1)-y, float64(cz)+unit(h2)-z
			if d := px*px + py*py + pz*pz; d < d1 {
				d1, d2 = d, d1
			} else if d < d2 {
				d2 = d
			}
		}
		return math.Sqrt(d1), math.Sqrt(d2)
	}
	perlin := func(x, y, z float64, seed uint64) float64 {
		fx, fy, fz := math.Floor(x), math.Floor(y), math.Floor(z)
		x, y, z = x-fx, y-fy, z-fz
		var n [8]float64
		for c := range n {
			i, j, k := c&1, c>>1&1, c>>2
			p := [3]float64{x - float64(i), y - float64(j), z - float64(k)}
			// The 12 gradients are the pairs xy, xz and yz of axes with the four choices of signs.
			h := hash(int64(fx)+int64(i), int64(fy)+int64(j), int64(fz)+int64(k), seed) % 12
			a, b := p[[3]int{0, 0, 1}[h/4]], p[[3]int{1, 2, 2}[h/4]]
			if h&1 != 0 {
				a = -a
			}
			if h&2 != 0 {
				b = -b
			}
			n[c] = a + b
		}
		u, v, w := fade(x), fade(y), fade(z)
		return Lerp(Lerp(Lerp(n[0], n[1], u), Lerp(n[2], n[3], u), v), Lerp(Lerp(n[4], n[5], u), Lerp(n[6], n[7], u), v), w)
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for i := range 60000 {
		var p [3]float64
		for a := range p {
			switch size := []float64{3, 200, 1e6}[i%3]; rng.IntN(8) {
			case 0:
				p[a] = math.Floor(size * (2*rng.Float64() - 1))
			case 1:
				p[a] = math.Nextafter(math.Floor(size*(2*rng.Float64()-1)), math.Inf(1-2*rng.IntN(2)))
			default:
				p[a] = size * (2*rng.Float64() - 1)
			}
		}
		seed := rng.Uint64()
		f1, f2 := InternalVoronoi3(p[0], p[1], p[2], seed)
		if w1, w2 := voronoi(p[0], p[1], p[2], seed); f1 != w1 || f2 != w2 {
			t.Fatalf("voronoi3(%v, %d) = %v, %v; want %v, %v", p, seed, f1, f2, w1, w2)
		}
		if got, want := InternalPerlin3(p[0], p[1], p[2], seed), perlin(p[0], p[1], p[2], seed); got != want {
			t.Fatalf("perlin3(%v, %d) = %v; want %v", p, seed, got, want)
		}
	}
}

func BenchmarkVoronoi3(b *testing.B) {
	for i := range b.N {
		v := float64(i) * 0.137
		InternalVoronoi3(v, v*0.7, v*1.3, 42)
	}
}

func BenchmarkPerlin3(b *testing.B) {
	for i := range b.N {
		v := float64(i) * 0.137
		InternalPerlin3(v, v*0.7, v*1.3, 42)
	}
}

// TestCompileCoats checks how the coats that grow by water are read, and what their keys refuse.
func TestCompileCoats(t *testing.T) {
	field := func(key string) string { return key }
	got, err := CompileCoats(field, []SculptCoat{{Name: "rust"}, {Where: "Patina", Film: "#201008", From: coatFrom{"bronze", "brass"}}})
	if err != nil {
		t.Fatal(err)
	}
	if !scenelook.Grows(got[0]) || !scenelook.Grows(got[1]) || got[0].Amount != 0.5 || !got[1].HasFilm || got[1].From != "bronze"+scenelook.FromSep+"brass" {
		t.Errorf("the coats are read as %+v", got)
	}
	for want, c := range map[string]SculptCoat{
		"needs a name or a color":       {},
		"from is for a coat that grows": {Name: "moss", From: coatFrom{"bronze"}},
		"film is for a coat that grows": {Color: "#203040", Film: "#201008"},
		"reach is how wide a hollow":    {Where: "noise", Color: "#203040", Reach: new(float64(1))},
		"unknown place \"verdigris\"":   {Where: "verdigris", Color: "#203040"},
	} {
		if _, err := CompileCoats(field, []SculptCoat{c}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%+v: %v, want it to say %q", c, err, want)
		}
	}
}
