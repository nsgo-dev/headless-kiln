package scenelook

import "math"

// The factors a lattice cell's coordinates are hashed by.
const (
	hashX = 0x9e3779b97f4a7c15
	hashY = 0xc2b2ae3d27d4eb4f
	hashZ = 0x165667b19e3779f9
)

// hash3 mixes a lattice cell's coordinates and a seed into 64 well-spread bits.
func hash3(x, y, z int64, seed uint64) uint64 {
	return mixed(uint64(x)*hashX ^ uint64(y)*hashY ^ uint64(z)*hashZ ^ seed)
}

// mixed spreads the bits of h, a cell's coordinates times their factors and a seed xored together, into 64 well-spread ones.
func mixed(h uint64) uint64 {
	h ^= h >> 32
	h *= 0xd6e8feb86659fd93
	h ^= h >> 32
	h *= 0xd6e8feb86659fd93
	return h ^ h>>32
}

// unit01 is the top 53 bits of h as a number in [0, 1).
func unit01(h uint64) float64 { return float64(h>>11) * (1.0 / (1 << 53)) }

// edges are the 12 edge gradients of improved Perlin noise, by the top six bits of a hash: four bits choose the two axes, the spare values repeating gradients as Perlin's own table does, and the lowest two the signs.
var edges = func() (t [64][3]float64) {
	for i := range t {
		u, v := 0, 1
		switch g := i >> 2; {
		case g >= 12 && g&1 == 0, g >= 4 && g < 8:
			v = 2
		case g >= 8:
			u, v = 1, 2
		}
		t[i][u], t[i][v] = 1-2*float64(i&1), 1-2*float64(i>>1&1)
	}
	return t
}()

// corner is the dot product of (x, y, z) with the edge gradient of a hash.
func corner(h uint64, x, y, z float64) float64 {
	g := &edges[h>>58]
	return g[0]*x + g[1]*y + g[2]*z
}

func fade(t float64) float64 { return t * t * t * (t*(t*6-15) + 10) }

func lerp(a, b, t float64) float64 { return a + t*(b-a) }

// held is a pattern v of which the texels hold the share see, where the rest of it shows as mean, what the pattern comes to over a patch: a surface is then as light in a coarse map as in a fine one.
func held(v, mean, see float64) float64 {
	if see >= 1 {
		return v
	}
	return lerp(mean, v, see)
}

// noise is gradient noise in [-1, 1], mostly within ±0.7, one lattice cell per unit.
func noise(p [3]float64, seed uint64) float64 {
	fx, fy, fz := math.Floor(p[0]), math.Floor(p[1]), math.Floor(p[2])
	x, y, z := p[0]-fx, p[1]-fy, p[2]-fz
	x1, y1, z1 := x-1, y-1, z-1
	hx, hy, hz := uint64(int64(fx))*hashX, uint64(int64(fy))*hashY, uint64(int64(fz))*hashZ
	hx1, hy1, hz1 := hx+hashX, hy+hashY, (hz+hashZ)^seed
	hz ^= seed
	u, v, w := fade(x), fade(y), fade(z)
	a := lerp(corner(mixed(hx^hy^hz), x, y, z), corner(mixed(hx1^hy^hz), x1, y, z), u)
	b := lerp(corner(mixed(hx^hy1^hz), x, y1, z), corner(mixed(hx1^hy1^hz), x1, y1, z), u)
	c := lerp(corner(mixed(hx^hy^hz1), x, y, z1), corner(mixed(hx1^hy^hz1), x1, y, z1), u)
	d := lerp(corner(mixed(hx^hy1^hz1), x, y1, z1), corner(mixed(hx1^hy1^hz1), x1, y1, z1), u)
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
	x, y, z := p[0]-fx, p[1]-fy, p[2]-fz
	hx, hy, hz := uint64(int64(fx)-1)*hashX, uint64(int64(fy)-1)*hashY, uint64(int64(fz)-1)*hashZ
	const lo, unit = (1 - cellJitter) / 2, cellJitter / (1 << 21)
	// Of the 27 feature points around, most are too far to be the nearest or to have a border near p, which the least their cells' places allow already tells: away is that along each axis, squared.
	away := [3][3]float64{{sq(x + lo), 0, sq(1 + lo - x)}, {sq(y + lo), 0, sq(1 + lo - y)}, {sq(z + lo), 0, sq(1 + lo - z)}}
	var pts [27][3]float64
	var ids [27]uint64
	var far [27]float64
	var read [27]bool
	look := func(n int) float64 {
		i, j, k := n/9, n/3%3, n%3
		h := mixed((hx + uint64(i)*hashX) ^ (hy + uint64(j)*hashY) ^ (hz + uint64(k)*hashZ) ^ seed)
		q := [3]float64{
			float64(i-1) + lo + float64(h&(1<<21-1))*unit - x,
			float64(j-1) + lo + float64(h>>21&(1<<21-1))*unit - y,
			float64(k-1) + lo + float64(h>>42&(1<<21-1))*unit - z,
		}
		pts[n], ids[n], read[n] = q, h, true
		return float64(q[0]*q[0]) + q[1]*q[1] + q[2]*q[2]
	}
	const middle = 13
	best, bd := middle, look(middle)
	far[middle] = bd
	for n := range pts {
		if n == middle {
			continue
		}
		if far[n] = away[0][n/9] + away[1][n/3%3] + away[2][n%3]; far[n]*(1-1e-9) > bd {
			continue
		}
		if d := look(n); d < bd || d == bd && n < best {
			best, bd = n, d
		}
	}
	a := pts[best]
	edge := math.Inf(1)
	border := func(b *[3]float64) {
		dx, dy, dz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
		// The rounded products are those arm64 does not fuse with their sum, whatever stands around them.
		l2 := float64(dx*dx) + dy*dy + dz*dz
		// Half of |b|² - |a|² over |b - a| is the distance from the point, the origin here, to the plane halfway between a and b.
		num := float64(b[0]*b[0]) + b[1]*b[1] + b[2]*b[2] - bd
		if num*num < 4*edge*edge*l2 {
			edge = num / (2 * math.Sqrt(l2))
		}
	}
	for n := range pts {
		if read[n] && n != best {
			border(&pts[n])
		}
	}
	// The border towards a point lies at least half as far away as the point is farther than the nearest.
	centre := math.Sqrt(bd)
	reach := sq(centre+2*edge) * (1 + 1e-9)
	for n := range pts {
		if !read[n] && far[n] <= reach {
			look(n)
			border(&pts[n])
			reach = sq(centre+2*edge) * (1 + 1e-9)
		}
	}
	return cell{centre: centre, edge: edge, id: ids[best] * 0x9e3779b97f4a7c15, off: [3]float64{-a[0], -a[1], -a[2]}}
}

// sq is v squared.
func sq(v float64) float64 { return v * v }

// clamp01 is v held to [0, 1].
func clamp01(v float64) float64 { return min(1, max(0, v)) }

// step is the smoothstep of v from 0 at a to 1 at b; a above b runs it downwards.
func step(a, b, v float64) float64 {
	t := clamp01((v - a) / (b - a))
	return t * t * (3 - 2*t)
}

// noiseRMS is the root mean square of noise.
const noiseRMS = 0.269

// blurred is step(a, b, v) where v lacks noise of root mean square rms that the texels cannot hold: as wide as leaves as much on either side of the threshold as that noise would.
func blurred(a, b, v, rms float64) float64 {
	if rms == 0 {
		return step(a, b, v)
	}
	// The variance of a smooth step of width w is w*w/20.
	half := math.Copysign(math.Sqrt((b-a)*(b-a)+20*rms*rms)/2, b-a)
	mid := (a + b) / 2
	return step(mid-half, mid+half, v)
}

// above is max(0, v) where v lacks noise of root mean square rms, as if that were spread evenly.
func above(v, rms float64) float64 {
	if w := math.Sqrt(3) * rms; math.Abs(v) < w {
		return (v + w) * (v + w) / (4 * w)
	}
	return max(0, v)
}

// scaled is p times s.
func scaled(p [3]float64, s float64) [3]float64 { return [3]float64{p[0] * s, p[1] * s, p[2] * s} }
