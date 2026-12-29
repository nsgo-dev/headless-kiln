// Package ground says which surfaces of a level are no floor because of what they are: liquids, whatever lies too deep under one, and what the user bars. kiln navmesh -areas, spawns, patrol, navlink, vcams, minimap and -visible-from share it, so they agree on it; navarea reads the kinds from a level's materials.
package ground

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
)

// WadeDepth is how deep in metres the ground under water may lie and still be floor: knee to thigh deep.
const WadeDepth = 0.5

// roofClearance is how far above the ground, in metres, something under a liquid must be to keep the ground dry, as the ceiling of a cellar under a pool does. What lies lower is a layer on the bed, such as rocks or a second sheet of sand.
const roofClearance = 1.5

// Kind is what a triangle is to someone walking on it.
type Kind uint8

const (
	// Solid is floor wherever it is flat enough.
	Solid Kind = iota
	// Barred is solid, but never floor.
	Barred
	// Water is the surface of a liquid to wade in, up to WadeDepth.
	Water
	// Lava is the surface of a liquid that kills at any depth.
	Lava
)

// Liquid reports whether k is the surface of a liquid, which neither carries nor blocks anyone.
func (k Kind) Liquid() bool { return k >= Water }

// Depth is how deep in metres the ground under a liquid of kind k may lie and still be floor.
func (k Kind) Depth() float64 {
	if k == Water {
		return WadeDepth
	}
	return 1e-3
}

// Liquids are the liquid surfaces of a level and the ground they lie over. A nil Liquids floods nothing.
type Liquids struct {
	Kinds []Kind
	bvh   *scenecore7.SurfaceBVH
	// body numbers the connected liquid surface each liquid triangle is part of, floor the connected surface facing up each solid one is, -1 for the others.
	body, floor []int
	// floods holds the pairs of a body and a floor it floods.
	floods map[[2]int]bool
	// low lies below every liquid.
	low float64
}

// NewLiquids returns the liquid triangles liquid, of the given kinds, over the solid triangles solid, or nil without any.
//
// Whether a liquid floods the ground below is decided for each connected surface as a whole: a sea floods its bed though a boat's hull or a rock's overhang is between them here and there, and a pool leaves the storeys below it dry though its water reaches a little beyond its basin.
func NewLiquids(solid, liquid [][3][3]float64, kinds []Kind) *Liquids {
	if len(liquid) == 0 {
		return nil
	}
	l := &Liquids{Kinds: kinds, bvh: scenecore8.NewSurfaceBVH(liquid), floods: map[[2]int]bool{}}
	for _, t := range liquid {
		l.low = min(l.low, t[0][1]-1, t[1][1]-1, t[2][1]-1)
	}
	l.body = connected(liquid, func([3][3]float64) bool { return true })
	l.floor = connected(solid, func(t [3][3]float64) bool { return AreaFromAbove(t) > 0 })
	roof := scenecore8.NewSurfaceBVH(solid)
	up := [3]float64{0, 1, 0}
	// open is the area of the floor a body lies over with nothing between, less the area something keeps dry.
	open := map[[2]int]float64{}
	for ti, t := range solid {
		if l.floor[ti] < 0 {
			continue
		}
		area := AreaFromAbove(t) / 4
		for _, w := range [4][3]float64{{1. / 3, 1. / 3, 1. / 3}, {2. / 3, 1. / 6, 1. / 6}, {1. / 6, 2. / 3, 1. / 6}, {1. / 6, 1. / 6, 2. / 3}} {
			var p [3]float64
			for k := range p {
				p[k] = w[0]*t[0][k] + w[1]*t[1][k] + w[2]*t[2][k]
			}
			over := map[int]float64{}
			l.above(p, func(li int, depth float64) bool {
				if d, ok := over[l.body[li]]; !ok || depth < d {
					over[l.body[li]] = depth
				}
				return true
			})
			for body, depth := range over {
				if depth > roofClearance && roof.AnyHit(p, up, roofClearance, depth-1e-3, int32(ti)) {
					open[[2]int{body, l.floor[ti]}] -= area
				} else {
					open[[2]int{body, l.floor[ti]}] += area
				}
			}
		}
	}
	for pair, area := range open {
		l.floods[pair] = area >= 0
	}
	return l
}

// Flooded reports whether point p of solid triangle ti lies too deep under a liquid to be floor.
func (l *Liquids) Flooded(ti int, p [3]float64) bool {
	if l == nil {
		return false
	}
	wet := false
	l.above(p, func(li int, _ float64) bool {
		wet = l.floods[[2]int{l.body[li], l.floor[ti]}]
		return !wet
	})
	return wet
}

// Level returns the height of the highest liquid surface at (x, z), if there is one.
func (l *Liquids) Level(x, z float64) (y float64, ok bool) {
	if l == nil {
		return 0, false
	}
	p, up := [3]float64{x, l.low, z}, [3]float64{0, 1, 0}
	l.bvh.Walk(p, up, 0, math.Inf(1), func(li int32) bool {
		if h, hit := scenecore5.RayTriSlack(p, up, &l.bvh.Tris[li], 1e-7); hit && (!ok || l.low+h > y) {
			y, ok = l.low+h, true
		}
		return true
	})
	return y, ok
}

// Over calls visit with every liquid triangle that floods the surface of solid triangle ti and may lie above a part of it, in no particular order.
func (l *Liquids) Over(ti int, t *[3][3]float64, visit func(li int)) {
	if l == nil || l.floor[ti] < 0 {
		return
	}
	lo, hi := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, v := range t {
		for k := range v {
			lo[k], hi[k] = min(lo[k], v[k]), max(hi[k], v[k])
		}
	}
	l.bvh.Visit(func(blo, bhi [3]float64) bool {
		return bhi[0] >= lo[0] && blo[0] <= hi[0] && bhi[2] >= lo[2] && blo[2] <= hi[2] && bhi[1] > lo[1]
	}, func(li int32) bool {
		if l.floods[[2]int{l.body[li], l.floor[ti]}] {
			visit(int(li))
		}
		return true
	})
}

// above calls visit with the liquid triangles above p by more than their Depth, until visit returns false.
func (l *Liquids) above(p [3]float64, visit func(li int, depth float64) bool) {
	up := [3]float64{0, 1, 0}
	l.bvh.Walk(p, up, 0, math.Inf(1), func(li int32) bool {
		// The slack closes the seams between the triangles of a surface.
		if depth, ok := scenecore5.RayTriSlack(p, up, &l.bvh.Tris[li], 1e-7); ok && depth > l.Kinds[li].Depth() {
			return visit(int(li), depth)
		}
		return true
	})
}

// AreaFromAbove is the area of t seen from above, negative or zero for a triangle that does not face up.
func AreaFromAbove(t [3][3]float64) float64 {
	return 0.5 * ((t[1][2]-t[0][2])*(t[2][0]-t[0][0]) - (t[1][0]-t[0][0])*(t[2][2]-t[0][2]))
}

// connected numbers the surfaces the triangles in accepts form through shared corners, giving -1 to the others.
func connected(tris [][3][3]float64, in func([3][3]float64) bool) []int {
	parent := make([]int, len(tris))
	var find func(i int) int
	find = func(i int) int {
		if parent[i] != i {
			parent[i] = find(parent[i])
		}
		return parent[i]
	}
	corner := map[[3]int64]int{}
	for i, t := range tris {
		if parent[i] = i; !in(t) {
			continue
		}
		for _, v := range t {
			k := [3]int64{int64(math.Round(v[0] * 1e4)), int64(math.Round(v[1] * 1e4)), int64(math.Round(v[2] * 1e4))}
			if j, ok := corner[k]; ok {
				parent[find(i)] = find(j)
			} else {
				corner[k] = i
			}
		}
	}
	out := make([]int, len(tris))
	for i, t := range tris {
		if out[i] = -1; in(t) {
			out[i] = find(i)
		}
	}
	return out
}
