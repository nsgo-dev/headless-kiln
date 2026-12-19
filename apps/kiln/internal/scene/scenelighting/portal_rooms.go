package scenelighting

import (
	"cmp"
	"math"
	"slices"
)

// What a portal graph's rooms are bounded by, for callers that measure the rooms themselves, such as `kiln acoustics`, which needs each room's walls, volume and the real size of its doorways rather than the voxels the graph segmented.

// Enclosed reports whether the rooms are air the level's geometry closes off. It is false when no air was closed off and BuildPortalGraph fell back to the air above floors, as on an outdoor level or a roofless box.
func (pg *PortalGraph) Enclosed() bool { return pg != nil && pg.enclosed }

// cellOf is the grid cell holding p, which may lie outside the grid.
func (pg *PortalGraph) CellOf(p [3]float64) [3]int {
	var c [3]int
	for a := range 3 {
		c[a] = int(math.Floor((p[a] - pg.Bounds.Min[a]) / pg.CellSize))
	}
	return c
}

// roomOfCell is the room of cell c, -1 outside the grid or every room.
func (pg *PortalGraph) roomOfCell(c [3]int) int {
	d := pg.OccluderStats.GridDims
	for a := range 3 {
		if c[a] < 0 || c[a] >= d[a] {
			return -1
		}
	}
	return int(pg.roomCell[(c[1]*d[2]+c[2])*d[0]+c[0]])
}

// FacingRoom is the room the surface point p faces in the unit direction dir. Stepping a quarter cell at a time up to one and a half cells along dir, it takes the room voxel nearest the step among the step's voxel and its 26 neighbours that lies ahead of p and is reached from p without crossing another of the graph's triangles; the neighbours reach the room from a floor or wall piece whose own column of voxels is all surface, as along every wall. It is -1 when there is none, as on a wall's outer face, inside a thick wall, or at a doorway's jamb, whose voxels belong to the portal.
func (pg *PortalGraph) FacingRoom(p, dir [3]float64) int {
	if pg == nil || pg.bvh == nil || len(pg.roomCell) == 0 {
		return -1
	}
	const steps = 6
	cs := pg.CellSize
	type cand struct {
		room int
		q    [3]float64
		d2   float64
	}
	var cands []cand
	for k := 1; k <= steps; k++ {
		t := float64(k) * cs / 4
		s := [3]float64{p[0] + dir[0]*t, p[1] + dir[1]*t, p[2] + dir[2]*t}
		c := pg.CellOf(s)
		cands = cands[:0]
		for dy := -1; dy <= 1; dy++ {
			for dz := -1; dz <= 1; dz++ {
				for dx := -1; dx <= 1; dx++ {
					n := [3]int{c[0] + dx, c[1] + dy, c[2] + dz}
					r := pg.roomOfCell(n)
					if r < 0 {
						continue
					}
					var q [3]float64
					for a := range 3 {
						q[a] = pg.Bounds.Min[a] + (float64(n[a])+0.5)*cs
					}
					if (q[0]-p[0])*dir[0]+(q[1]-p[1])*dir[1]+(q[2]-p[2])*dir[2] <= 0 {
						continue
					}
					d2 := (q[0]-s[0])*(q[0]-s[0]) + (q[1]-s[1])*(q[1]-s[1]) + (q[2]-s[2])*(q[2]-s[2])
					cands = append(cands, cand{r, q, d2})
				}
			}
		}
		// Stable: equal distances keep the fixed neighbour order.
		slices.SortStableFunc(cands, func(a, b cand) int { return cmp.Compare(a.d2, b.d2) })
		for _, cd := range cands {
			v := [3]float64{cd.q[0] - p[0], cd.q[1] - p[1], cd.q[2] - p[2]}
			l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
			if !pg.bvh.AnyHit(p, [3]float64{v[0] / l, v[1] / l, v[2] / l}, 1e-6, l, -1) {
				return cd.room
			}
		}
	}
	return -1
}

// PortalOpening measures portal i's opening in its plane instead of in voxels: the open region around the portal's centre, sampled every tenth of a cell, where a sample is open when nothing lies within two cells of it along the portal's normal and it is reached from the centre without crossing a surface. It returns the region's centre and its extent along the portal's Right and Up axes, and false when the centre itself is closed, in which case the voxel quad is the best answer.
func (pg *PortalGraph) PortalOpening(i int) (center [3]float64, width, height float64, ok bool) {
	if pg == nil || pg.bvh == nil || i < 0 || i >= len(pg.Portals) {
		return center, 0, 0, false
	}
	p := pg.Portals[i]
	cs := pg.CellSize
	s := cs / 10
	depth := 2 * cs
	nu := int(math.Ceil((p.Width/2+2*cs)/s)) * 2
	nv := int(math.Ceil((p.Height/2+2*cs)/s)) * 2
	at := func(u, v int) [3]float64 {
		du, dv := (float64(u)-float64(nu)/2)*s, (float64(v)-float64(nv)/2)*s
		return [3]float64{
			p.Center[0] + p.Right[0]*du + p.Up[0]*dv,
			p.Center[1] + p.Right[1]*du + p.Up[1]*dv,
			p.Center[2] + p.Right[2]*du + p.Up[2]*dv,
		}
	}
	// One segment through q rather than two rays from it, so a sample lying on a thin wall's plane still meets the wall.
	open := func(q [3]float64) bool {
		from := [3]float64{q[0] - p.Normal[0]*depth, q[1] - p.Normal[1]*depth, q[2] - p.Normal[2]*depth}
		return !pg.bvh.AnyHit(from, p.Normal, 0, 2*depth, -1)
	}
	if !open(at(nu/2, nv/2)) {
		return center, 0, 0, false
	}
	seen := make([]bool, (nu+1)*(nv+1))
	idx := func(u, v int) int { return v*(nu+1) + u }
	queue := [][2]int{{nu / 2, nv / 2}}
	seen[idx(nu/2, nv/2)] = true
	lo, hi := [2]int{nu / 2, nv / 2}, [2]int{nu / 2, nv / 2}
	for head := 0; head < len(queue); head++ {
		cu, cv := queue[head][0], queue[head][1]
		lo = [2]int{min(lo[0], cu), min(lo[1], cv)}
		hi = [2]int{max(hi[0], cu), max(hi[1], cv)}
		from := at(cu, cv)
		for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			u, v := cu+d[0], cv+d[1]
			if u < 0 || u > nu || v < 0 || v > nv || seen[idx(u, v)] {
				continue
			}
			to := at(u, v)
			if !open(to) {
				continue
			}
			dir := [3]float64{(to[0] - from[0]) / s, (to[1] - from[1]) / s, (to[2] - from[2]) / s}
			if pg.bvh.AnyHit(from, dir, 0, s, -1) {
				continue
			}
			seen[idx(u, v)] = true
			queue = append(queue, [2]int{u, v})
		}
	}
	// Each open sample stands for the s-wide strip around it.
	width = float64(hi[0]-lo[0]+1) * s
	height = float64(hi[1]-lo[1]+1) * s
	a, b := at(lo[0], lo[1]), at(hi[0], hi[1])
	center = [3]float64{(a[0] + b[0]) / 2, (a[1] + b[1]) / 2, (a[2] + b[2]) / 2}
	return center, width, height, true
}
