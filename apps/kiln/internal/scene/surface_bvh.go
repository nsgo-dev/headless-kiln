package scene

import (
	"math"
	"slices"
)

// surfaceBVH is a median-split bounding volume hierarchy over world-space triangles, for the ray and distance queries of mesh cleanup and LOD measurement; the median split keeps it about log2 of its triangle count deep, so its walks fit a fixed stack. It holds no attributes: a query answers with a triangle's index into the slice it was built from.
type surfaceBVH struct {
	tris  [][3][3]float64
	order []int32
	nodes []surfaceNode
}

type surfaceNode struct {
	lo, hi [3]float64
	// left is the first child, or -1 for a leaf holding order[start:start+count].
	left, right  int32
	start, count int32
}

const surfaceLeafSize = 4

func newSurfaceBVH(tris [][3][3]float64) *surfaceBVH {
	b := &surfaceBVH{tris: tris, order: make([]int32, len(tris))}
	for i := range b.order {
		b.order[i] = int32(i)
	}
	if len(tris) > 0 {
		cent := make([][3]float64, len(tris))
		for i, t := range tris {
			for a := range 3 {
				cent[i][a] = (t[0][a] + t[1][a] + t[2][a]) / 3
			}
		}
		b.nodes = make([]surfaceNode, 0, 2*len(tris)/surfaceLeafSize+1)
		b.build(0, len(tris), cent)
	}
	return b
}

func (b *surfaceBVH) build(start, end int, cent [][3]float64) int32 {
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	clo, chi := lo, hi
	for _, ti := range b.order[start:end] {
		for _, v := range b.tris[ti] {
			for a := range 3 {
				lo[a], hi[a] = math.Min(lo[a], v[a]), math.Max(hi[a], v[a])
			}
		}
		for a := range 3 {
			clo[a], chi[a] = math.Min(clo[a], cent[ti][a]), math.Max(chi[a], cent[ti][a])
		}
	}
	idx := int32(len(b.nodes))
	b.nodes = append(b.nodes, surfaceNode{lo: lo, hi: hi, left: -1, right: -1, start: int32(start), count: int32(end - start)})
	if end-start <= surfaceLeafSize {
		return idx
	}
	axis := 0
	for a := 1; a < 3; a++ {
		if chi[a]-clo[a] > chi[axis]-clo[axis] {
			axis = a
		}
	}
	if chi[axis]-clo[axis] <= 0 {
		return idx
	}
	slices.SortFunc(b.order[start:end], func(x, y int32) int {
		if c := cent[x][axis] - cent[y][axis]; c != 0 {
			if c < 0 {
				return -1
			}
			return 1
		}
		return int(x - y)
	})
	mid := (start + end) / 2
	l := b.build(start, mid, cent)
	r := b.build(mid, end, cent)
	b.nodes[idx].left, b.nodes[idx].right, b.nodes[idx].count = l, r, 0
	return idx
}

// surfaceRayBox reports whether the ray o + t·d, with inv the reciprocal of d, meets the box for some t in [tmin, tmax].
func surfaceRayBox(o, inv, lo, hi [3]float64, tmin, tmax float64) bool {
	for a := range 3 {
		t0, t1 := (lo[a]-o[a])*inv[a], (hi[a]-o[a])*inv[a]
		if t0 > t1 {
			t0, t1 = t1, t0
		}
		tmin, tmax = math.Max(tmin, t0), math.Min(tmax, t1)
		if tmax < tmin {
			return false
		}
	}
	return true
}

// rayTri returns where the ray o + t·d crosses triangle t, from either side (Möller-Trumbore).
func rayTri(o, d [3]float64, t *[3][3]float64) (float64, bool) {
	return rayTriSlack(o, d, t, 0)
}

// rayTriSlack is rayTri with the triangle grown by slack in barycentric terms, so a ray through a shared edge or corner meets one of the triangles there despite rounding.
func rayTriSlack(o, d [3]float64, t *[3][3]float64, slack float64) (float64, bool) {
	e1, e2 := sub3(t[1], t[0]), sub3(t[2], t[0])
	p := cross3(d, e2)
	det := dot3(e1, p)
	if math.Abs(det) < 1e-18 {
		return 0, false
	}
	inv := 1 / det
	s := sub3(o, t[0])
	u := dot3(s, p) * inv
	if u < -slack || u > 1+slack {
		return 0, false
	}
	q := cross3(s, e1)
	v := dot3(d, q) * inv
	if v < -slack || u+v > 1+slack {
		return 0, false
	}
	return dot3(e2, q) * inv, true
}

// surfaceRayBoxOnFace is surfaceRayBox for a ray that may start on a face of a box it runs parallel to: such a ray lies in that slab for every t, where surfaceRayBox's products of 0 and reciprocal's 1e30 give it only one side of its origin, so walkOnFace finds hits behind a ray as well as ahead.
func surfaceRayBoxOnFace(o, inv, lo, hi [3]float64, tmin, tmax float64) bool {
	for a := range 3 {
		if math.Abs(inv[a]) >= 1e30 {
			if o[a] < lo[a] || o[a] > hi[a] {
				return false
			}
			continue
		}
		t0, t1 := (lo[a]-o[a])*inv[a], (hi[a]-o[a])*inv[a]
		if t0 > t1 {
			t0, t1 = t1, t0
		}
		tmin, tmax = math.Max(tmin, t0), math.Min(tmax, t1)
		if tmax < tmin {
			return false
		}
	}
	return true
}

func reciprocal(d [3]float64) [3]float64 {
	var inv [3]float64
	for a := range 3 {
		if math.Abs(d[a]) < 1e-30 {
			inv[a] = math.Copysign(1e30, d[a])
		} else {
			inv[a] = 1 / d[a]
		}
	}
	return inv
}

// walk calls leaf with every triangle in a leaf whose box the ray meets within [tmin, tmax]; leaf returning false stops the walk.
func (b *surfaceBVH) walk(o, d [3]float64, tmin, tmax float64, leaf func(ti int32) bool) {
	if len(b.nodes) == 0 {
		return
	}
	inv := reciprocal(d)
	var stack [64]int32
	sp := 1
	for sp > 0 {
		sp--
		n := &b.nodes[stack[sp]]
		if !surfaceRayBox(o, inv, n.lo, n.hi, tmin, tmax) {
			continue
		}
		if n.left < 0 {
			for _, ti := range b.order[n.start : n.start+n.count] {
				if !leaf(ti) {
					return
				}
			}
			continue
		}
		stack[sp], stack[sp+1] = n.right, n.left
		sp += 2
	}
}

// walkOnFace is walk with surfaceRayBoxOnFace, for a ray that may start on the faces of the boxes it runs parallel to and looks both ways along itself (a negative tmin).
func (b *surfaceBVH) walkOnFace(o, d [3]float64, tmin, tmax float64, leaf func(ti int32) bool) {
	if len(b.nodes) == 0 {
		return
	}
	inv := reciprocal(d)
	var stack [64]int32
	sp := 1
	for sp > 0 {
		sp--
		n := &b.nodes[stack[sp]]
		if !surfaceRayBoxOnFace(o, inv, n.lo, n.hi, tmin, tmax) {
			continue
		}
		if n.left < 0 {
			for _, ti := range b.order[n.start : n.start+n.count] {
				if !leaf(ti) {
					return
				}
			}
			continue
		}
		stack[sp], stack[sp+1] = n.right, n.left
		sp += 2
	}
}

// anyHit reports whether the ray o + t·d meets a triangle other than skip for some t in (tmin, tmax].
func (b *surfaceBVH) anyHit(o, d [3]float64, tmin, tmax float64, skip int32) bool {
	hit := false
	b.walk(o, d, tmin, tmax, func(ti int32) bool {
		if ti == skip {
			return true
		}
		if t, ok := rayTri(o, d, &b.tris[ti]); ok && t > tmin && t <= tmax {
			hit = true
			return false
		}
		return true
	})
	return hit
}

// crossings counts the triangles the ray o + t·d, t > 0, crosses.
func (b *surfaceBVH) crossings(o, d [3]float64) int {
	n := 0
	b.walk(o, d, 0, math.Inf(1), func(ti int32) bool {
		if t, ok := rayTri(o, d, &b.tris[ti]); ok && t > 0 {
			n++
		}
		return true
	})
	return n
}

// closest returns the triangle accept takes (any, for a nil accept) whose surface lies closest to p, and the distance; -1 when it takes none.
func (b *surfaceBVH) closest(p [3]float64, accept func(ti int32) bool) (int32, float64) {
	best, bestTri := math.Inf(1), int32(-1)
	if len(b.nodes) == 0 {
		return -1, best
	}
	var stack [64]int32
	sp := 1
	for sp > 0 {
		sp--
		n := &b.nodes[stack[sp]]
		if pointAABBDistSq(p, n.lo, n.hi) >= best {
			continue
		}
		if n.left < 0 {
			for _, ti := range b.order[n.start : n.start+n.count] {
				if accept != nil && !accept(ti) {
					continue
				}
				t := &b.tris[ti]
				q, _, _ := closestPointOnTri(p, t[0], t[1], t[2])
				if d := sub3(p, q); dot3(d, d) < best || (dot3(d, d) == best && ti < bestTri) {
					best, bestTri = dot3(d, d), ti
				}
			}
			continue
		}
		l, r := n.left, n.right
		if pointAABBDistSq(p, b.nodes[l].lo, b.nodes[l].hi) < pointAABBDistSq(p, b.nodes[r].lo, b.nodes[r].hi) {
			l, r = r, l
		}
		stack[sp], stack[sp+1] = l, r
		sp += 2
	}
	return bestTri, math.Sqrt(best)
}
