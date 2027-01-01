// Package scenelay holds the distance fields of parts a sculpt lays over a solid built before them, given only that solid's own distance: a band, which is a layer of even thickness between two planes, a beard, which grows from a line over a face to its tips, and the stitches along an edge.
package scenelay

import "math"

// Vec is a point or direction in sculpt space.
type Vec = [3]float64

// Solid is the signed distance to the solid a part lies on, negative inside. It may be an estimate, as an ellipsoid's or a cone's is.
type Solid func(p Vec) float64

// Error is a mistake at Key, a key of the part and an index into it (-1 for none), and the change that resolves it.
type Error struct {
	Key   string
	Index int
	Msg   string
	Fix   string
	// Near is a place that fits, for a Pos that does not.
	Near *Vec
}

func (e *Error) Error() string { return e.Key + ": " + e.Msg }

// Layer is a part laid over a solid.
type Layer interface {
	// Dist is the signed distance to the part, and Interval bounds on it within r of p.
	// Under is Dist, except that a distance of lose or more may come out as any value of lose or more, which a point far outside the part gets without a look at the solid.
	Dist(p Vec) float64
	Under(p Vec, lose float64) float64
	Interval(p Vec, r float64) (lo, hi float64)
	Bounds() (lo, hi Vec)
	// Thickness is how thin the part gets, and Thickened the part with a layer of at least min, for a draft's coarse grid.
	Thickness() float64
	Thickened(min float64) Layer
	// Ground is the point of the solid under p.
	Ground(p Vec) Vec
	// Over is the part laid over another solid of the same shape.
	Over(s Solid) Layer
	// Seam is where p lies along the part's edge, and Fine the relief only maps carry, for texels of the given size.
	Seam(p Vec) Seam
	Fine(p Vec, texel float64) Fine
}

// Seam is a place along an edge: Depth metres in from it, Along metres along it, of Total for the whole edge.
type Seam struct{ Depth, Along, Total float64 }

// Fine is what the maps add at a point: a height in metres over the surface, the share of a second colour, and how much darker the surface is, both 0 to 1.
type Fine struct{ Height, Share, Dark float64 }

func add(a, b Vec) Vec             { return Vec{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub(a, b Vec) Vec             { return Vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func mul(a Vec, s float64) Vec     { return Vec{a[0] * s, a[1] * s, a[2] * s} }
func dot(a, b Vec) float64         { return float64(a[0]*b[0]) + float64(a[1]*b[1]) + float64(a[2]*b[2]) }
func norm(a Vec) float64           { return math.Sqrt(dot(a, a)) }
func clamp01(v float64) float64    { return min(max(v, 0), 1) }
func lerp(a, b Vec, t float64) Vec { return add(a, mul(sub(b, a), t)) }

func cross(a, b Vec) Vec {
	return Vec{float64(a[1]*b[2]) - float64(a[2]*b[1]), float64(a[2]*b[0]) - float64(a[0]*b[2]), float64(a[0]*b[1]) - float64(a[1]*b[0])}
}

// unit is a over its length, or zero when it has none.
func unit(a Vec) Vec {
	l := norm(a)
	if l < 1e-12 {
		return Vec{}
	}
	return mul(a, 1/l)
}

// smooth is 0 below 0, 1 above 1 and eases between them.
func smooth(t float64) float64 {
	t = clamp01(t)
	return t * t * (3 - 2*t)
}

// smax is the larger of a and b, its crease rounded over k.
func smax(a, b, k float64) float64 {
	if k <= 0 {
		return max(a, b)
	}
	h := max(k-math.Abs(a-b), 0) / k
	return max(a, b) + h*h*k*.25
}

// skin measures how far points lie over a solid. Near the surface, within four of its reach, it divides the solid's own distance by its slope and corrects that once at the foot of the point, so a layer over an ellipsoid or a cone is as thick as it says although their distances are estimates.
type skin struct {
	solid Solid
	reach float64
	// Creased says that the solid has grooves whose two sides slope differently, such as a lantern's lobes: the height jumps across them, and heights bounds it by the solid's distance alone.
	Creased bool
}

// slope is the gradient of the solid's distance at p, by the corners of a small tetrahedron.
func (s *skin) slope(p Vec) Vec {
	const h = 1e-5
	// A hair off p, so that on the crease between two walls, such as the mirror plane between two balls, it takes the slope of one and not their mean.
	p = Vec{p[0] + 3.1*h, p[1] + 2.3*h, p[2] + 4.7*h}
	a := s.solid(Vec{p[0] + h, p[1] - h, p[2] - h})
	b := s.solid(Vec{p[0] - h, p[1] - h, p[2] + h})
	c := s.solid(Vec{p[0] - h, p[1] + h, p[2] - h})
	d := s.solid(Vec{p[0] + h, p[1] + h, p[2] + h})
	return Vec{(a - b - c + d) / (4 * h), (-a - b + c + d) / (4 * h), (-a + b - c + d) / (4 * h)}
}

// over is the height of p over the solid and the point of the solid under it.
func (s *skin) over(p Vec) (float64, Vec) {
	d := s.solid(p)
	far := 4 * s.reach
	if math.Abs(d) >= far {
		return d, p
	}
	g := s.slope(p)
	// Where two walls meet inside the solid the slope fades to nothing; a layer never reaches there.
	l := max(norm(g), .5)
	n := d / l
	q := sub(p, mul(g, n/l))
	rest := s.solid(q) / l
	n += rest
	w := clamp01((far - math.Abs(d)) / s.reach)
	return d + (n-d)*w, sub(q, mul(g, rest/l))
}

func (s *skin) height(p Vec) float64 {
	n, _ := s.over(p)
	return n
}

// settle moves p onto the solid, and reports false when it does not get there within reach.
func (s *skin) settle(p Vec, reach float64) (Vec, bool) {
	q := p
	for range 48 {
		d := s.solid(q)
		if math.Abs(d) < 1e-7 {
			break
		}
		g := s.slope(q)
		l2 := dot(g, g)
		if l2 < 1e-8 {
			// On the solid's inmost line no side is nearer; step off it.
			q = add(q, Vec{0, 0, 1e-4})
			continue
		}
		q = sub(q, mul(g, d/max(l2, .25)))
	}
	return q, math.Abs(s.solid(q)) < 1e-4 && norm(sub(p, q)) <= reach
}

// heights bounds the height within r of p.
func (s *skin) heights(p Vec, r float64) span {
	if !s.Creased {
		h := s.height(p)
		return span{h - slack*r, h + slack*r}
	}
	d := s.solid(p)
	a := span{d - slack*r, d + slack*r}
	if far := 4 * s.reach; a.lo >= far || a.hi <= -far {
		return a
	}
	// over divides the distance d, and the one at a foot at most |d|/l away, by a slope l of .5 or more: that comes to between 0 and 8 d.
	return span{min(8*a.lo, 0), max(8*a.hi, 0)}
}

// slack is how much faster than the distance walked a height may change near the surface, where it is corrected for its slope.
const slack = 2

// boxDist is a lower bound on the distance from p to anything inside the box.
func boxDist(p, lo, hi Vec) float64 {
	var o Vec
	for k := range 3 {
		o[k] = max(lo[k]-p[k], p[k]-hi[k], 0)
	}
	return norm(o)
}

// beyond raises the distance d of a layer at p to that of the box the layer lies in.
func beyond(d float64, p, lo, hi Vec) float64 {
	if box := boxDist(p, lo, hi); box > 0 {
		return max(d, box)
	}
	return d
}

// least raises lo, the least distance within r of a point, by what the point's distance box to the layer's box says of it: nothing when the ball reaches into the box.
func least(lo, box, r float64) float64 {
	if box > r {
		return max(lo, box-r)
	}
	return lo
}

// most raises d, the greatest distance within r of p before the layer's box cuts it off, to the greatest of the box itself where the ball reaches out of it: there the distance jumps from that of what was cut off to the box's.
func most(d float64, p, lo, hi Vec, r float64) float64 {
	for k := range 3 {
		if p[k]-r < lo[k] || p[k]+r > hi[k] {
			return max(d, boxDist(p, lo, hi)+r)
		}
	}
	return d
}

// hash is a number in [0, 1) for a pair of integers.
func hash(a, b int) float64 {
	x := uint64(a+1)*0x9e3779b97f4a7c15 ^ uint64(b+7)*0xbf58476d1ce4e5b9
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	return float64(x>>11) / (1 << 53)
}
