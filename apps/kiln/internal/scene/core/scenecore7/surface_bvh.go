package scenecore7

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
)

// surfaceBVH is a median-split bounding volume hierarchy over world-space triangles, for the ray and distance queries of mesh cleanup and LOD measurement; the median split keeps it about log2 of its triangle count deep, so its walks fit a fixed stack. It holds no attributes: a query answers with a triangle's index into the slice it was built from.
type SurfaceBVH struct {
	Tris  [][3][3]float64 `json:"-" yaml:"-" xml:"-"`
	Order []int32
	Nodes []scenecore3.SurfaceNode
}

func (b *SurfaceBVH) Build(start, end int, cent [][3]float64) int32 {
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	clo, chi := lo, hi
	for _, ti := range b.Order[start:end] {
		for _, v := range b.Tris[ti] {
			for a := range 3 {
				lo[a], hi[a] = math.Min(lo[a], v[a]), math.Max(hi[a], v[a])
			}
		}
		for a := range 3 {
			clo[a], chi[a] = math.Min(clo[a], cent[ti][a]), math.Max(chi[a], cent[ti][a])
		}
	}
	idx := int32(len(b.Nodes))
	b.Nodes = append(b.Nodes, scenecore3.SurfaceNode{Lo: lo, Hi: hi, Left: -1, Right: -1, Start: int32(start), Count: int32(end - start)})
	if end-start <= scenecore3.SurfaceLeafSize {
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
	slices.SortFunc(b.Order[start:end], func(x, y int32) int {
		if c := cent[x][axis] - cent[y][axis]; c != 0 {
			if c < 0 {
				return -1
			}
			return 1
		}
		return int(x - y)
	})
	mid := (start + end) / 2
	l := b.Build(start, mid, cent)
	r := b.Build(mid, end, cent)
	b.Nodes[idx].Left, b.Nodes[idx].Right, b.Nodes[idx].Count = l, r, 0
	return idx
}

// walk calls leaf with every triangle in a leaf whose box the ray meets within [tmin, tmax]; leaf returning false stops the walk.
func (b *SurfaceBVH) Walk(o, d [3]float64, tmin, tmax float64, leaf func(ti int32) bool) {
	if len(b.Nodes) == 0 {
		return
	}
	inv := scenecore3.Reciprocal(d)
	var stack [64]int32
	sp := 1
	for sp > 0 {
		sp--
		n := &b.Nodes[stack[sp]]
		if !scenecore3.SurfaceRayBox(o, inv, n.Lo, n.Hi, tmin, tmax) {
			continue
		}
		if n.Left < 0 {
			for _, ti := range b.Order[n.Start : n.Start+n.Count] {
				if !leaf(ti) {
					return
				}
			}
			continue
		}
		stack[sp], stack[sp+1] = n.Right, n.Left
		sp += 2
	}
}

// anyHit reports whether the ray o + t·d meets a triangle other than skip for some t in (tmin, tmax].
func (b *SurfaceBVH) AnyHit(o, d [3]float64, tmin, tmax float64, skip int32) bool {
	if len(b.Nodes) == 0 {
		return false
	}
	inv := scenecore3.Reciprocal(d)
	var stack [64]int32
	sp := 1
	for sp > 0 {
		sp--
		n := &b.Nodes[stack[sp]]
		if !scenecore3.SurfaceRayBox(o, inv, n.Lo, n.Hi, tmin, tmax) {
			continue
		}
		if n.Left >= 0 {
			stack[sp], stack[sp+1] = n.Right, n.Left
			sp += 2
			continue
		}
		for _, ti := range b.Order[n.Start : n.Start+n.Count] {
			if ti == skip {
				continue
			}
			if t, ok := scenecore6.RayTri(o, d, &b.Tris[ti]); ok && t > tmin && t <= tmax {
				return true
			}
		}
	}
	return false
}

// crossings counts the triangles the ray o + t·d, t > 0, crosses.
func (b *SurfaceBVH) Crossings(o, d [3]float64) int {
	n := 0
	b.Walk(o, d, 0, math.Inf(1), func(ti int32) bool {
		if t, ok := scenecore6.RayTri(o, d, &b.Tris[ti]); ok && t > 0 {
			n++
		}
		return true
	})
	return n
}

// closest returns the triangle accept takes (any, for a nil accept) whose surface lies closest to p, and the distance; -1 when it takes none.
func (b *SurfaceBVH) Closest(p [3]float64, accept func(ti int32) bool) (int32, float64) {
	return b.ClosestWithin(p, accept, math.Inf(1))
}

// closestWithin is closest restricted to surfaces nearer than limit, which prunes every node beyond it; it returns -1 and limit when none is.
func (b *SurfaceBVH) ClosestWithin(p [3]float64, accept func(ti int32) bool, limit float64) (int32, float64) {
	best, bestTri := limit*limit, int32(-1)
	if len(b.Nodes) == 0 {
		return -1, best
	}
	type waiting struct {
		node int32
		d    float64
	}
	var stack [64]waiting
	stack[0].d = scenecore1.PointAABBDistSq(p, b.Nodes[0].Lo, b.Nodes[0].Hi)
	sp := 1
	for sp > 0 {
		sp--
		if stack[sp].d >= best {
			continue
		}
		n := &b.Nodes[stack[sp].node]
		if n.Left < 0 {
			for _, ti := range b.Order[n.Start : n.Start+n.Count] {
				if accept != nil && !accept(ti) {
					continue
				}
				t := &b.Tris[ti]
				q, _, _ := scenecore4.ClosestPointOnTri(p, t[0], t[1], t[2])
				if d := scenecore3.Sub3(p, q); scenecore3.Dot3(d, d) < best || (scenecore3.Dot3(d, d) == best && ti < bestTri) {
					best, bestTri = scenecore3.Dot3(d, d), ti
				}
			}
			continue
		}
		far := waiting{n.Left, scenecore1.PointAABBDistSq(p, b.Nodes[n.Left].Lo, b.Nodes[n.Left].Hi)}
		near := waiting{n.Right, scenecore1.PointAABBDistSq(p, b.Nodes[n.Right].Lo, b.Nodes[n.Right].Hi)}
		if far.d < near.d {
			far, near = near, far
		}
		stack[sp], stack[sp+1] = far, near
		sp += 2
	}
	return bestTri, math.Sqrt(best)
}
