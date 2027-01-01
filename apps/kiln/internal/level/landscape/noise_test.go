package landscape

import (
	"math"
	"math/rand/v2"
	"testing"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// plainNoise2, plainNoise3 and plainCracks are the noises of the ground written out plainly, without what makes them fast.
func plainNoise2(x, y float64, seed uint64) float64 {
	fx, fy := math.Floor(x), math.Floor(y)
	at := func(i, j int64) float64 {
		g := slopes[hash2(int64(fx)+i, int64(fy)+j, seed)>>61]
		return g[0]*(x-fx-float64(i)) + g[1]*(y-fy-float64(j))
	}
	ease := func(t float64) float64 { return t * t * t * (t*(t*6-15) + 10) }
	u, v := ease(x-fx), ease(y-fy)
	return 1.45 * Mix(Mix(at(0, 0), at(1, 0), u), Mix(at(0, 1), at(1, 1), u), v)
}

func plainNoise3(p Vec, seed uint64) float64 {
	var i [3]int64
	var t [3]float64
	for k := range 3 {
		f := math.Floor(p[k])
		i[k], t[k] = int64(f), p[k]-f
		t[k] = t[k] * t[k] * t[k] * (t[k]*(t[k]*6-15) + 10)
	}
	sum := 0.0
	for c := range int64(8) {
		o, w := [3]int64{c & 1, c >> 1 & 1, c >> 2}, 1.0
		for k := range o {
			if o[k] == 1 {
				w *= t[k]
			} else {
				w *= 1 - t[k]
			}
		}
		sum += w * tone(hash2(i[0]+o[0], i[1]+o[1]+(i[2]+o[2])*7349, seed)>>20)
	}
	return sum
}

func plainCracks(x, y float64, seed uint64) (float64, uint64) {
	fx, fy := math.Floor(x), math.Floor(y)
	point := func(i, j int) ([2]float64, uint64) {
		h := hash2(int64(fx)+int64(i), int64(fy)+int64(j), seed)
		return [2]float64{float64(i) + 0.1 + 0.8*float64(h>>40&0xffff)/65535 - (x - fx), float64(j) + 0.1 + 0.8*float64(h>>16&0xffff)/65535 - (y - fy)}, h
	}
	best, id := math.Inf(1), uint64(0)
	var near [2]float64
	for n := range 9 {
		if p, h := point(n%3-1, n/3-1); p[0]*p[0]+p[1]*p[1] < best {
			best, near, id = p[0]*p[0]+p[1]*p[1], p, h
		}
	}
	edge := math.Inf(1)
	for n := range 25 {
		p, h := point(n%5-2, n/5-2)
		dx, dy := p[0]-near[0], p[1]-near[1]
		if l := math.Hypot(dx, dy); h != id && l > 1e-9 {
			edge = min(edge, ((p[0]+near[0])*dx+(p[1]+near[1])*dy)/(2*l))
		}
	}
	return edge, id
}

// TestNoiseMatchesPlain holds the noises to their plain forms, over points far from the origin and on the lattice too.
func TestNoiseMatchesPlain(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 5))
	for n := range 200000 {
		var p Vec
		for a := range p {
			p[a] = (r.Float64() - 0.5) * []float64{4, 60, 9000}[n%3]
			if n%17 == 0 {
				p[a] = math.Round(p[a])
			}
		}
		seed := r.Uint64()
		if got, want := noise2(p[0], p[1], seed), plainNoise2(p[0], p[1], seed); math.Abs(got-want) > 1e-15 {
			t.Fatalf("noise2(%v, %d) = %v, want %v", p, seed, got, want)
		}
		if got, want := noise3(p, seed), plainNoise3(p, seed); math.Abs(got-want) > 1e-15 {
			t.Fatalf("noise3(%v, %d) = %v, want %v", p, seed, got, want)
		}
		got, id := cracks(p[0], p[1], seed)
		if want, wantID := plainCracks(p[0], p[1], seed); id != wantID || math.Abs(got-want) > 1e-15 {
			t.Fatalf("cracks(%v, %d) = %v of %d, want %v of %d", p, seed, got, id, want, wantID)
		}
	}
}
