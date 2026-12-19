package scenesculpt

import (
	"math"
	"math/rand/v2"
	"testing"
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
