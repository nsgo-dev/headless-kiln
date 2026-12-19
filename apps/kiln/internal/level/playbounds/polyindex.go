package playbounds

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

// polyCell is the size in metres of the XZ grid cells polyIndex buckets polygons by.
const polyCell = 2.0

// polyIndex finds the navigation polygons near an XZ point through a grid of their bounds.
type polyIndex struct {
	nm    *scenescatter.NavMeshData
	cells map[[2]int][]int
	loops [][][2]float64
}

func newPolyIndex(nm *scenescatter.NavMeshData) *polyIndex {
	x := &polyIndex{nm: nm, cells: map[[2]int][]int{}, loops: make([][][2]float64, len(nm.Polys))}
	for i, p := range nm.Polys {
		lo := [2]float64{math.Inf(1), math.Inf(1)}
		hi := [2]float64{math.Inf(-1), math.Inf(-1)}
		for _, v := range p.Vertices {
			q := nm.Vertices[v]
			x.loops[i] = append(x.loops[i], [2]float64{q[0], q[2]})
			lo = [2]float64{math.Min(lo[0], q[0]), math.Min(lo[1], q[2])}
			hi = [2]float64{math.Max(hi[0], q[0]), math.Max(hi[1], q[2])}
		}
		for cx := cellOf(lo[0]); cx <= cellOf(hi[0]); cx++ {
			for cz := cellOf(lo[1]); cz <= cellOf(hi[1]); cz++ {
				x.cells[[2]int{cx, cz}] = append(x.cells[[2]int{cx, cz}], i)
			}
		}
	}
	return x
}

func cellOf(v float64) int { return int(math.Floor(v / polyCell)) }

// near calls f with every polygon whose cell lies within tol of (px, pz), each once, in ascending order of cell then polygon.
func (x *polyIndex) near(px, pz, tol float64, f func(i int)) {
	var seen map[int]bool
	multi := tol > 0
	for cx := cellOf(px - tol); cx <= cellOf(px+tol); cx++ {
		for cz := cellOf(pz - tol); cz <= cellOf(pz+tol); cz++ {
			for _, i := range x.cells[[2]int{cx, cz}] {
				if multi {
					if seen == nil {
						seen = map[int]bool{}
					}
					if seen[i] {
						continue
					}
					seen[i] = true
				}
				f(i)
			}
		}
	}
}

// distXZ is how far (px, pz) lies outside polygon i in XZ, 0 inside it.
func (x *polyIndex) distXZ(i int, px, pz float64) float64 {
	loop := x.loops[i]
	inside := true
	sign := 0.0
	best := math.Inf(1)
	for k := range loop {
		a, b := loop[k], loop[(k+1)%len(loop)]
		cr := (b[0]-a[0])*(pz-a[1]) - (b[1]-a[1])*(px-a[0])
		if sign == 0 && math.Abs(cr) > 1e-12 {
			sign = math.Copysign(1, cr)
		} else if cr*sign < -1e-12 {
			inside = false
		}
		best = math.Min(best, segDist(px, pz, a, b))
	}
	if inside {
		return 0
	}
	return best
}

func segDist(px, pz float64, a, b [2]float64) float64 {
	dx, dz := b[0]-a[0], b[1]-a[1]
	l2 := dx*dx + dz*dz
	t := 0.0
	if l2 > 0 {
		t = math.Max(0, math.Min(1, ((px-a[0])*dx+(pz-a[1])*dz)/l2))
	}
	return math.Hypot(px-(a[0]+t*dx), pz-(a[1]+t*dz))
}

// planeY is the height of polygon i's plane over (px, pz).
func (x *polyIndex) planeY(i int, px, pz float64) float64 {
	p := &x.nm.Polys[i]
	if math.Abs(p.Normal[1]) < 1e-9 {
		return p.Centroid[1]
	}
	return p.Centroid[1] - (p.Normal[0]*(px-p.Centroid[0])+p.Normal[2]*(pz-p.Centroid[2]))/p.Normal[1]
}

// region returns the region of the polygon nearest p within tolXZ in XZ and tolY in height, -1 for none; ties go to the lower polygon index.
func (x *polyIndex) region(p [3]float64, tolXZ, tolY float64) int {
	best, bestScore := -1, math.Inf(1)
	x.near(p[0], p[2], tolXZ, func(i int) {
		d := x.distXZ(i, p[0], p[2])
		if d > tolXZ {
			return
		}
		dy := math.Abs(x.planeY(i, p[0], p[2]) - p[1])
		if dy > tolY {
			return
		}
		if s := d + dy; s < bestScore || (s == bestScore && i < best) {
			best, bestScore = i, s
		}
	})
	if best < 0 {
		return -1
	}
	return x.nm.Polys[best].RegionID
}

// inRegionXZ reports whether (px, pz) lies inside a polygon of region at any height.
func (x *polyIndex) inRegionXZ(px, pz float64, region int) bool {
	found := false
	x.near(px, pz, 0, func(i int) {
		if !found && x.nm.Polys[i].RegionID == region && x.distXZ(i, px, pz) == 0 {
			found = true
		}
	})
	return found
}
