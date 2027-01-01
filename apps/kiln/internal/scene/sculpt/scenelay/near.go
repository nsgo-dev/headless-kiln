package scenelay

import "math"

// inside is the place in the solid nearest to the band's Pos: in the band's plane, in the middle of what a ray from Pos crosses there, or, when the plane misses the solid, anywhere in the box it fills from lo to hi.
func (b *Band) inside(lo, hi Vec) (Vec, bool) {
	far := norm(sub(hi, lo)) + norm(sub(b.Pos, mul(add(lo, hi), .5)))
	const rings, rays, grid = 96, 48, 24
	for r := range rings {
		best, at := 0.0, Vec{}
		for k := range rays {
			d := b.ray(2 * math.Pi * float64(k) / rays)
			step := far / rings
			from := float64(r+1) * step
			if b.solid(add(b.Pos, mul(d, from))) >= 0 {
				continue
			}
			to := from
			for to < far && b.solid(add(b.Pos, mul(d, to+step/4))) < 0 {
				to += step / 4
			}
			p := add(b.Pos, mul(d, (from+to)/2))
			if h := b.solid(p); h < best {
				best, at = h, p
			}
		}
		if best < 0 {
			return at, true
		}
	}
	near, at := math.Inf(1), Vec{}
	for i := range grid * grid * grid {
		f := Vec{float64(i%grid) + .5, float64(i/grid%grid) + .5, float64(i/grid/grid) + .5}
		p := lo
		for c := range 3 {
			p[c] += (hi[c] - lo[c]) * f[c] / grid
		}
		if l := norm(sub(p, b.Pos)); l < near && b.solid(p) < 0 {
			near, at = l, p
		}
	}
	return at, !math.IsInf(near, 1)
}
