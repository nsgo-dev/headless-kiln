package spriteshatter

import (
	"math"
	"math/rand/v2"
)

// newRand is the generator kiln destruct seeds its Voronoi points with, so one -seed means the same draw in both.
func newRand(seed int64) *rand.Rand {
	return rand.New(rand.NewPCG(uint64(seed), uint64(seed)^0x9e3779b97f4a7c15))
}

// opaqueBounds is the rectangle around the opaque pixels.
func opaqueBounds(opaque []bool, w, h int) (x0, y0, x1, y1 float64) {
	x0, y0, x1, y1 = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for i, o := range opaque {
		if o {
			x, y := float64(i%w), float64(i/w)
			x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x+1), max(y1, y+1)
		}
	}
	return
}

// scatterSeeds places n seeds on opaque pixels as kiln destruct places its 3D ones: uniformly over the opaque pixels' bounds, or, for the impactBias share of seeds when impact is set, at a power-law distance from impact that pulls them tighter around it as the bias grows. A point is kept only on an opaque pixel and away from every earlier seed; after 64 misses a seed goes on a random opaque pixel instead.
func scatterSeeds(opaque []bool, w, h, n int, seed int64, impact *Vec, impactBias float64) []Vec {
	rng := newRand(seed)
	x0, y0, x1, y1 := opaqueBounds(opaque, w, h)
	diag := math.Hypot(x1-x0, y1-y0)
	minDist := max(diag*1e-4, 1e-3)
	var solid []int
	for i, o := range opaque {
		if o {
			solid = append(solid, i)
		}
	}
	seeds := make([]Vec, 0, n)
	ok := func(p Vec) bool {
		x, y := int(math.Floor(p[0])), int(math.Floor(p[1]))
		if x < 0 || y < 0 || x >= w || y >= h || !opaque[y*w+x] {
			return false
		}
		for _, s := range seeds {
			if math.Hypot(s[0]-p[0], s[1]-p[1]) < minDist {
				return false
			}
		}
		return true
	}
	for len(seeds) < n {
		wantImpact := impact != nil && impactBias > 0 && rng.Float64() < impactBias
		placed := false
		for range 64 {
			var p Vec
			if wantImpact {
				a := rng.Float64() * 2 * math.Pi
				r := diag * 0.5 * math.Pow(rng.Float64(), 1+2*impactBias)
				p = Vec{impact[0] + r*math.Cos(a), impact[1] + r*math.Sin(a)}
			} else {
				p = Vec{x0 + rng.Float64()*(x1-x0), y0 + rng.Float64()*(y1-y0)}
			}
			if ok(p) {
				seeds, placed = append(seeds, p), true
				break
			}
		}
		if placed {
			continue
		}
		k := solid[rng.IntN(len(solid))]
		p := Vec{float64(k%w) + rng.Float64(), float64(k/w) + rng.Float64()}
		if !ok(p) {
			// The opaque pixels are crowded with seeds already: stop short rather than loop.
			break
		}
		seeds = append(seeds, p)
	}
	return seeds
}

// radialSeeds lays n seeds out as cracked glass around origin: one at origin, then rings of spokes sharing their angles, the rings closer together near origin, so cells between spokes give long wedges and the rings cut them crosswise. Angles and radii are jittered by the seed.
func radialSeeds(opaque []bool, w, h int, origin Vec, n int, seed int64) []Vec {
	rng := newRand(seed)
	seeds := []Vec{origin}
	m := n - 1
	if m < 1 {
		return seeds
	}
	reach := 0.0
	for i, o := range opaque {
		if !o {
			continue
		}
		x, y := float64(i%w), float64(i/w)
		for _, c := range [4]Vec{{x, y}, {x + 1, y}, {x, y + 1}, {x + 1, y + 1}} {
			reach = max(reach, math.Hypot(c[0]-origin[0], c[1]-origin[1]))
		}
	}
	rings := max(1, int(math.Round(math.Sqrt(float64(m)/5))))
	spokes := m / rings
	if spokes < 3 {
		rings, spokes = 1, m
	}
	turn := rng.Float64() * 2 * math.Pi
	angles := make([]float64, spokes)
	for j := range angles {
		angles[j] = turn + 2*math.Pi*(float64(j)+0.6*(rng.Float64()-0.5))/float64(spokes)
	}
	for k := range rings {
		base := reach * math.Pow((float64(k)+1)/(float64(rings)+0.5), 1.4)
		step := reach / float64(rings+1)
		for j := range spokes {
			a := angles[j] + 2*math.Pi*0.08*(rng.Float64()-0.5)/float64(spokes)
			r := base + step*0.25*(rng.Float64()-0.5)
			seeds = append(seeds, Vec{origin[0] + r*math.Cos(a), origin[1] + r*math.Sin(a)})
		}
	}
	return seeds
}
