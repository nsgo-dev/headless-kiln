package scenesurface

import "math"

// hash3 mixes a lattice cell's coordinates and a seed into 64 well-spread bits.
func hash3(x, y, z int64, seed uint64) uint64 {
	h := uint64(x)*0x9e3779b97f4a7c15 ^ uint64(y)*0xc2b2ae3d27d4eb4f ^ uint64(z)*0x165667b19e3779f9 ^ seed
	h ^= h >> 32
	h *= 0xd6e8feb86659fd93
	h ^= h >> 32
	h *= 0xd6e8feb86659fd93
	return h ^ h>>32
}

// unit01 is the top 53 bits of h as a number in [0, 1).
func unit01(h uint64) float64 { return float64(h>>11) * (1.0 / (1 << 53)) }

// corner is the dot product of (x, y, z) with one of the 12 edge gradients of improved Perlin noise.
func corner(h uint64, x, y, z float64) float64 {
	u, v := x, y
	switch g := h >> 60; {
	case g >= 12:
		// The four spare values repeat gradients, as Perlin's own table does.
		if g&1 == 0 {
			v = z
		} else {
			u, v = y, z
		}
	case g >= 8:
		u, v = y, z
	case g >= 4:
		v = z
	}
	if h>>58&1 != 0 {
		u = -u
	}
	if h>>59&1 != 0 {
		v = -v
	}
	return u + v
}

func fade(t float64) float64 { return t * t * t * (t*(t*6-15) + 10) }

func lerp(a, b, t float64) float64 { return a + t*(b-a) }

// noise is gradient noise in [-1, 1], mostly within ±0.7, one lattice cell per unit.
func noise(p [3]float64, seed uint64) float64 {
	fx, fy, fz := math.Floor(p[0]), math.Floor(p[1]), math.Floor(p[2])
	ix, iy, iz := int64(fx), int64(fy), int64(fz)
	x, y, z := p[0]-fx, p[1]-fy, p[2]-fz
	u, v, w := fade(x), fade(y), fade(z)
	a := lerp(corner(hash3(ix, iy, iz, seed), x, y, z), corner(hash3(ix+1, iy, iz, seed), x-1, y, z), u)
	b := lerp(corner(hash3(ix, iy+1, iz, seed), x, y-1, z), corner(hash3(ix+1, iy+1, iz, seed), x-1, y-1, z), u)
	c := lerp(corner(hash3(ix, iy, iz+1, seed), x, y, z-1), corner(hash3(ix+1, iy, iz+1, seed), x-1, y, z-1), u)
	d := lerp(corner(hash3(ix, iy+1, iz+1, seed), x, y-1, z-1), corner(hash3(ix+1, iy+1, iz+1, seed), x-1, y-1, z-1), u)
	return lerp(lerp(a, b, v), lerp(c, d, v), w)
}

// cell is where a point lies among the cells of a jittered lattice: the distance to its cell's feature point, the distance to the nearest border between two cells, both in lattice units, the cell's hash, and the offset from the feature point.
type cell struct {
	centre, edge float64
	id           uint64
	off          [3]float64
}

// cellJitter is how far a feature point strays from its lattice cell's middle, short of the whole cell so the 27 cells around a point always hold the nearest one.
const cellJitter = 0.86

// cells finds the cell of p. Unlike the difference of the two nearest distances, edge is measured to the plane between two cells, so lines drawn along the borders keep their width.
func cells(p [3]float64, seed uint64) cell {
	fx, fy, fz := math.Floor(p[0]), math.Floor(p[1]), math.Floor(p[2])
	ix, iy, iz := int64(fx), int64(fy), int64(fz)
	x, y, z := p[0]-fx, p[1]-fy, p[2]-fz
	const lo = (1 - cellJitter) / 2
	var pts [27][3]float64
	var ids [27]uint64
	best, bd := 0, math.Inf(1)
	n := 0
	for i := int64(-1); i <= 1; i++ {
		for j := int64(-1); j <= 1; j++ {
			for k := int64(-1); k <= 1; k++ {
				h := hash3(ix+i, iy+j, iz+k, seed)
				const unit = cellJitter / (1 << 21)
				q := [3]float64{
					float64(i) + lo + float64(h&(1<<21-1))*unit - x,
					float64(j) + lo + float64(h>>21&(1<<21-1))*unit - y,
					float64(k) + lo + float64(h>>42&(1<<21-1))*unit - z,
				}
				d := q[0]*q[0] + q[1]*q[1] + q[2]*q[2]
				if d < bd {
					best, bd = n, d
				}
				pts[n], ids[n] = q, h
				n++
			}
		}
	}
	a := pts[best]
	edge := math.Inf(1)
	for m := range pts {
		if m == best {
			continue
		}
		b := pts[m]
		dx, dy, dz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
		l2 := dx*dx + dy*dy + dz*dz
		// Half of |b|² - |a|² over |b - a| is the distance from the point, the origin here, to the plane halfway between a and b.
		num := b[0]*b[0] + b[1]*b[1] + b[2]*b[2] - bd
		if num*num < 4*edge*edge*l2 {
			edge = num / (2 * math.Sqrt(l2))
		}
	}
	return cell{centre: math.Sqrt(bd), edge: edge, id: ids[best] * 0x9e3779b97f4a7c15, off: [3]float64{-a[0], -a[1], -a[2]}}
}

// clamp01 is v held to [0, 1].
func clamp01(v float64) float64 { return min(1, max(0, v)) }

// step is the smoothstep of v from 0 at a to 1 at b; a above b runs it downwards.
func step(a, b, v float64) float64 {
	t := clamp01((v - a) / (b - a))
	return t * t * (3 - 2*t)
}

// scaled is p times s.
func scaled(p [3]float64, s float64) [3]float64 { return [3]float64{p[0] * s, p[1] * s, p[2] * s} }
