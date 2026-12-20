package scenescatter

import (
	"cmp"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
)

const (
	// navPortalTol is how far apart in XZ two polygon edges may lie and still be one portal, as step links allow.
	navPortalTol = 0.05
	// navPortalDot is the least |cos| between two edges that form a portal.
	navPortalDot = 0.98
	// navMinPortal is the shortest shared span in metres that still connects two eroded polygons.
	navMinPortal = 1e-3
)

// summarizeNavRegions fills nm.Regions, one per region ID already, with each region's polygon count, area, area-weighted centroid and bounds.
func SummarizeNavRegions(nm *NavMeshData) {
	regionInit := make([]bool, len(nm.Regions))
	regionWeightedCent := make([][3]float64, len(nm.Regions))
	for rid := range nm.Regions {
		nm.Regions[rid] = NavRegion{ID: rid}
	}
	for _, p := range nm.Polys {
		r := &nm.Regions[p.RegionID]
		r.PolyCount++
		r.Area += p.Area
		for k := range 3 {
			regionWeightedCent[p.RegionID][k] += p.Centroid[k] * p.Area
		}
		for _, vi := range p.Vertices {
			v := nm.Vertices[vi]
			if !regionInit[p.RegionID] {
				regionInit[p.RegionID] = true
				r.Bounds = scenecore4.Box{Min: scenecore2.Vec(v), Max: scenecore2.Vec(v)}
			} else {
				for k := range 3 {
					r.Bounds.Min[k] = math.Min(r.Bounds.Min[k], v[k])
					r.Bounds.Max[k] = math.Max(r.Bounds.Max[k], v[k])
				}
			}
		}
	}
	for rid := range nm.Regions {
		if nm.Regions[rid].Area > 0 {
			for k := range 3 {
				nm.Regions[rid].Centroid[k] = regionWeightedCent[rid][k] / nm.Regions[rid].Area
			}
		}
	}
}

// summarizeNavAreas counts each area's polygons and square metres.
func SummarizeNavAreas(nm *NavMeshData) {
	for i := range nm.Areas {
		nm.Areas[i].Polys, nm.Areas[i].Area = 0, 0
	}
	for _, p := range nm.Polys {
		for i := range nm.Areas {
			if nm.Areas[i].Name == p.AreaType {
				nm.Areas[i].Polys++
				nm.Areas[i].Area += p.Area
				break
			}
		}
	}
}

// navWall is a stretch of the walkable boundary no other polygon continues across: a wall's foot, a drop or the edge of an unwalkable area.
type navWall struct {
	poly       int
	p0, p1     [3]float64
	minX, maxX float64
	minZ, maxZ float64
	minY, maxY float64
}

type navEdge struct {
	poly       int
	p0, p1     [3]float64
	minX, maxX float64
	minZ, maxZ float64
}

// navWalls returns the parts of nm's unshared polygon edges that no edge of another polygon covers in XZ within yTol, the step links and seams between separately meshed floors being covered.
func navWalls(nm *NavMeshData, yTol float64) []navWall {
	uses := make(map[scenecore2.MeshEdge]int, len(nm.Polys)*3)
	for _, p := range nm.Polys {
		for i := range p.Vertices {
			uses[scenecore5.MakeMeshEdge(p.Vertices[i], p.Vertices[(i+1)%len(p.Vertices)])]++
		}
	}
	var edges []navEdge
	for pi, p := range nm.Polys {
		for i := range p.Vertices {
			a, b := p.Vertices[i], p.Vertices[(i+1)%len(p.Vertices)]
			if uses[scenecore5.MakeMeshEdge(a, b)] != 1 {
				continue
			}
			p0, p1 := nm.Vertices[a], nm.Vertices[b]
			edges = append(edges, navEdge{
				poly: pi, p0: p0, p1: p1,
				minX: math.Min(p0[0], p1[0]), maxX: math.Max(p0[0], p1[0]),
				minZ: math.Min(p0[2], p1[2]), maxZ: math.Max(p0[2], p1[2]),
			})
		}
	}
	order := make([]int, len(edges))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(edges[a].minX, edges[b].minX) })

	var walls []navWall
	var cover [][2]float64
	for _, e := range edges {
		dx, dz := e.p1[0]-e.p0[0], e.p1[2]-e.p0[2]
		l := math.Hypot(dx, dz)
		if l < 1e-9 {
			continue
		}
		ux, uz := dx/l, dz/l
		at := func(s float64) [3]float64 {
			f := s / l
			return [3]float64{e.p0[0] + f*dx, e.p0[1] + f*(e.p1[1]-e.p0[1]), e.p0[2] + f*dz}
		}
		cover = cover[:0]
		for _, j := range order {
			c := edges[j]
			if c.minX > e.maxX+navPortalTol {
				break
			}
			if c.poly == e.poly || c.maxX < e.minX-navPortalTol || c.maxZ < e.minZ-navPortalTol || c.minZ > e.maxZ+navPortalTol {
				continue
			}
			cdx, cdz := c.p1[0]-c.p0[0], c.p1[2]-c.p0[2]
			cl := math.Hypot(cdx, cdz)
			if cl < 1e-9 || math.Abs(ux*cdx/cl+uz*cdz/cl) < navPortalDot {
				continue
			}
			if math.Abs((c.p0[0]-e.p0[0])*-uz+(c.p0[2]-e.p0[2])*ux) > navPortalTol || math.Abs((c.p1[0]-e.p0[0])*-uz+(c.p1[2]-e.p0[2])*ux) > navPortalTol {
				continue
			}
			t0 := (c.p0[0]-e.p0[0])*ux + (c.p0[2]-e.p0[2])*uz
			t1 := (c.p1[0]-e.p0[0])*ux + (c.p1[2]-e.p0[2])*uz
			lo, hi := math.Max(0, math.Min(t0, t1)), math.Min(l, math.Max(t0, t1))
			if hi-lo < 1e-6 {
				continue
			}
			yC := func(s float64) float64 {
				if math.Abs(t1-t0) < 1e-12 {
					return 0.5 * (c.p0[1] + c.p1[1])
				}
				return c.p0[1] + (s-t0)/(t1-t0)*(c.p1[1]-c.p0[1])
			}
			if math.Abs(at(lo)[1]-yC(lo)) > yTol || math.Abs(at(hi)[1]-yC(hi)) > yTol {
				continue
			}
			cover = append(cover, [2]float64{lo, hi})
		}
		slices.SortFunc(cover, func(a, b [2]float64) int { return cmp.Compare(a[0], b[0]) })
		addWall := func(s0, s1 float64) {
			if s1-s0 <= 1e-4 {
				return
			}
			p0, p1 := at(s0), at(s1)
			walls = append(walls, navWall{
				poly: e.poly, p0: p0, p1: p1,
				minX: math.Min(p0[0], p1[0]), maxX: math.Max(p0[0], p1[0]),
				minZ: math.Min(p0[2], p1[2]), maxZ: math.Max(p0[2], p1[2]),
				minY: math.Min(p0[1], p1[1]), maxY: math.Max(p0[1], p1[1]),
			})
		}
		s := 0.0
		for _, c := range cover {
			if c[0] > s {
				addWall(s, c[0])
			}
			s = math.Max(s, c[1])
		}
		addWall(s, l)
	}
	return walls
}

// NavBoundarySegment is one stretch of a navigation mesh's walkable boundary, running from A to B along an edge of polygon Poly.
type NavBoundarySegment struct {
	A, B [3]float64
	Poly int
}

// NavBoundary returns the stretches of nm's polygon edges no other polygon continues across within yTol in height, as erosion finds the walls: a wall's foot, a drop or the edge of an unwalkable area.
func NavBoundary(nm *NavMeshData, yTol float64) []NavBoundarySegment {
	walls := navWalls(nm, yTol)
	out := make([]NavBoundarySegment, len(walls))
	for i, w := range walls {
		out[i] = NavBoundarySegment{A: w.p0, B: w.p1, Poly: w.poly}
	}
	return out
}

// erodeNavMesh keeps every polygon of nm at least cfg.AgentRadius in XZ from the walls of its floor by subtracting from it each nearby wall swept by a disc of that radius, a capsule whose round ends are circumscribed polygons, so the clearance is exact along a wall and errs on the generous side at its ends. What is left of a polygon is split into convex pieces; slivers are dropped, pieces still touching are neighbours, and regions are regrouped, as a passage narrower than twice the radius splits a region.
func ErodeNavMesh(nm *NavMeshData, cfg NavMeshOptions) {
	r := cfg.AgentRadius
	nm.AgentRadius = r
	if len(nm.Polys) == 0 {
		return
	}
	yTol := math.Max(cfg.MaxStep, 1e-3) + 1e-5
	walls := navWalls(nm, yTol)

	// Bucket the walls in an XZ grid so each polygon only meets the walls near it.
	cell := math.Max(4*r, 2)
	type cellKey struct{ x, z int64 }
	grid := map[cellKey][]int{}
	cellOf := func(v float64) int64 { return int64(math.Floor(v / cell)) }
	for wi, w := range walls {
		for cx := cellOf(w.minX); cx <= cellOf(w.maxX); cx++ {
			for cz := cellOf(w.minZ); cz <= cellOf(w.maxZ); cz++ {
				k := cellKey{cx, cz}
				grid[k] = append(grid[k], wi)
			}
		}
	}

	firstPiece := make([]int, len(nm.Polys)+1)
	var kept []navPiece
	stamp := make([]int, len(walls))
	var near []int
	for pi := range nm.Polys {
		p := &nm.Polys[pi]
		loop := make([][2]float64, len(p.Vertices))
		minX, maxX, minZ, maxZ := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
		minY, maxY := math.Inf(1), math.Inf(-1)
		for k, vi := range p.Vertices {
			v := nm.Vertices[vi]
			loop[k] = [2]float64{v[0], v[2]}
			minX, maxX = math.Min(minX, v[0]), math.Max(maxX, v[0])
			minZ, maxZ = math.Min(minZ, v[2]), math.Max(maxZ, v[2])
			minY, maxY = math.Min(minY, v[1]), math.Max(maxY, v[1])
		}
		near = near[:0]
		for cx := cellOf(minX - r); cx <= cellOf(maxX+r); cx++ {
			for cz := cellOf(minZ - r); cz <= cellOf(maxZ+r); cz++ {
				for _, wi := range grid[cellKey{cx, cz}] {
					if stamp[wi] == pi+1 {
						continue
					}
					stamp[wi] = pi + 1
					w := &walls[wi]
					if w.maxX < minX-r || w.minX > maxX+r || w.maxZ < minZ-r || w.minZ > maxZ+r || w.maxY < minY-yTol || w.minY > maxY+yTol {
						continue
					}
					near = append(near, wi)
				}
			}
		}
		slices.Sort(near)
		pieces := [][][2]float64{loop}
		for _, wi := range near {
			w := &walls[wi]
			a, b := [2]float64{w.p0[0], w.p0[2]}, [2]float64{w.p1[0], w.p1[2]}
			var next [][][2]float64
			for _, pc := range pieces {
				next = append(next, subtractCapsule(pc, a, b, r)...)
			}
			if pieces = next; len(pieces) == 0 {
				break
			}
		}
		firstPiece[pi] = len(kept)
		for _, pc := range pieces {
			kept = append(kept, navPiece{old: pi, loop: pc})
		}
	}
	firstPiece[len(nm.Polys)] = len(kept)
	rebuildNavPieces(nm, kept, firstPiece, cfg.MinArea)
}

// navPiece is a convex XZ piece of polygon old that clipping left.
type navPiece struct {
	old  int
	loop [][2]float64
}

// cutNavHoles removes holes[i], convex counter-clockwise XZ loops, from each polygon i of nm, as erodeNavMesh removes walls.
func CutNavHoles(nm *NavMeshData, holes [][][][2]float64, minArea float64) {
	firstPiece := make([]int, len(nm.Polys)+1)
	var kept []navPiece
	for pi := range nm.Polys {
		p := &nm.Polys[pi]
		loop := make([][2]float64, len(p.Vertices))
		for k, vi := range p.Vertices {
			loop[k] = [2]float64{nm.Vertices[vi][0], nm.Vertices[vi][2]}
		}
		pieces := [][][2]float64{loop}
		for _, h := range holes[pi] {
			var next [][][2]float64
			for _, pc := range pieces {
				next = append(next, SubtractConvex(pc, h)...)
			}
			if pieces = next; len(pieces) == 0 {
				break
			}
		}
		firstPiece[pi] = len(kept)
		for _, pc := range pieces {
			kept = append(kept, navPiece{old: pi, loop: pc})
		}
	}
	firstPiece[len(nm.Polys)] = len(kept)
	rebuildNavPieces(nm, kept, firstPiece, minArea)
}

// rebuildNavPieces replaces nm's polygons with kept, the pieces of polygon i being kept[firstPiece[i]:firstPiece[i+1]]: pieces still touching are neighbours, and regions are regrouped, pruning those under minArea.
func rebuildNavPieces(nm *NavMeshData, kept []navPiece, firstPiece []int, minArea float64) {
	// Lift the clipped outlines back onto their polygons' planes and weld the vertices again.
	weld := map[scenecore3.QuantVert]int{}
	var verts [][3]float64
	intern := func(p [3]float64) int {
		k := scenecore3.QuantVert{X: int64(math.Round(p[0] * 1e4)), Y: int64(math.Round(p[1] * 1e4)), Z: int64(math.Round(p[2] * 1e4))}
		if i, ok := weld[k]; ok {
			return i
		}
		weld[k] = len(verts)
		verts = append(verts, p)
		return len(verts) - 1
	}
	newOf := make([]int, len(kept))
	for i := range newOf {
		newOf[i] = -1
	}
	var polys []NavPoly
	for ki, ep := range kept {
		old := &nm.Polys[ep.old]
		n, c := old.Normal, old.Centroid
		var idx []int
		for _, q := range ep.loop {
			y := c[1] - ((q[0]-c[0])*n[0]+(q[1]-c[2])*n[2])/n[1]
			vi := intern([3]float64{q[0], y, q[1]})
			if len(idx) > 0 && idx[len(idx)-1] == vi {
				continue
			}
			idx = append(idx, vi)
		}
		for len(idx) > 1 && idx[0] == idx[len(idx)-1] {
			idx = idx[:len(idx)-1]
		}
		if len(idx) < 3 {
			continue
		}
		np := NavPoly{Vertices: idx, Normal: n, AreaType: old.AreaType, Cost: old.Cost, Neighbors: []int{}, RegionID: -1}
		for _, vi := range idx {
			for k := range 3 {
				np.Centroid[k] += verts[vi][k]
			}
		}
		for k := range 3 {
			np.Centroid[k] /= float64(len(idx))
		}
		np.Area = math.Abs(NavLoopArea(ep.loop)) / n[1]
		newOf[ki] = len(polys)
		polys = append(polys, np)
	}
	eroded := &NavMeshData{Vertices: verts, Polys: polys}
	link := func(ka, kb int, tol float64) {
		a, b := newOf[ka], newOf[kb]
		if a < 0 || b < 0 {
			return
		}
		if _, l, ok := eroded.navPortal(a, b, tol); ok && l >= navMinPortal {
			polys[a].Neighbors = append(polys[a].Neighbors, b)
			polys[b].Neighbors = append(polys[b].Neighbors, a)
		}
	}
	for oi := range nm.Polys {
		// Pieces of one polygon meet along the exact lines that cut them; pieces of neighbours meet where the neighbours did, across seams and steps.
		for ka := firstPiece[oi]; ka < firstPiece[oi+1]; ka++ {
			for kb := ka + 1; kb < firstPiece[oi+1]; kb++ {
				link(ka, kb, 1e-4)
			}
		}
		for _, onb := range nm.Polys[oi].Neighbors {
			if onb <= oi {
				continue
			}
			for ka := firstPiece[oi]; ka < firstPiece[oi+1]; ka++ {
				for kb := firstPiece[onb]; kb < firstPiece[onb+1]; kb++ {
					link(ka, kb, navPortalTol)
				}
			}
		}
	}
	for i := range polys {
		slices.Sort(polys[i].Neighbors)
		polys[i].Neighbors = slices.Compact(polys[i].Neighbors)
	}
	regroupNavMesh(nm, eroded, minArea)
}

// regroupNavMesh replaces nm's polygons, vertices and regions with those of src regrouped into connected regions: regions under minArea are pruned, the rest sorted largest first, polygons by region and centroid, and vertices compacted in polygon order.
func regroupNavMesh(nm, src *NavMeshData, minArea float64) {
	type group struct {
		polys    []int
		area     float64
		centroid [3]float64
	}
	comp := make([]int, len(src.Polys))
	for i := range comp {
		comp[i] = -1
	}
	var groups []group
	for i := range src.Polys {
		if comp[i] >= 0 {
			continue
		}
		g := group{}
		comp[i] = len(groups)
		queue := []int{i}
		var wc [3]float64
		for head := 0; head < len(queue); head++ {
			cur := queue[head]
			g.polys = append(g.polys, cur)
			a := src.Polys[cur].Area
			g.area += a
			for k := range 3 {
				wc[k] += src.Polys[cur].Centroid[k] * a
			}
			for _, nb := range src.Polys[cur].Neighbors {
				if comp[nb] < 0 {
					comp[nb] = comp[i]
					queue = append(queue, nb)
				}
			}
		}
		if g.area > 0 {
			for k := range 3 {
				g.centroid[k] = wc[k] / g.area
			}
		}
		groups = append(groups, g)
	}
	var keptGroups []group
	for _, g := range groups {
		if g.area < minArea-1e-9 {
			nm.Stats.PrunedIslands++
			continue
		}
		keptGroups = append(keptGroups, g)
	}
	slices.SortFunc(keptGroups, func(a, b group) int {
		if math.Abs(a.area-b.area) > 1e-6 {
			return cmp.Compare(b.area, a.area)
		}
		for k := range 3 {
			if math.Abs(a.centroid[k]-b.centroid[k]) > 1e-6 {
				return cmp.Compare(a.centroid[k], b.centroid[k])
			}
		}
		return cmp.Compare(a.polys[0], b.polys[0])
	})
	var order []int
	for rid, g := range keptGroups {
		for _, pi := range g.polys {
			src.Polys[pi].RegionID = rid
			order = append(order, pi)
		}
	}
	slices.SortFunc(order, func(a, b int) int {
		pa, pb := &src.Polys[a], &src.Polys[b]
		if pa.RegionID != pb.RegionID {
			return cmp.Compare(pa.RegionID, pb.RegionID)
		}
		for k := range 3 {
			if math.Abs(pa.Centroid[k]-pb.Centroid[k]) > 1e-6 {
				return cmp.Compare(pa.Centroid[k], pb.Centroid[k])
			}
		}
		return cmp.Compare(a, b)
	})
	final := make([]int, len(src.Polys))
	for i := range final {
		final[i] = -1
	}
	for fi, si := range order {
		final[si] = fi
	}
	vertOf := make([]int, len(src.Vertices))
	for i := range vertOf {
		vertOf[i] = -1
	}
	nm.Vertices = make([][3]float64, 0, len(src.Vertices))
	nm.Polys = make([]NavPoly, len(order))
	nm.TotalArea = 0
	for fi, si := range order {
		p := src.Polys[si]
		p.ID = fi
		vs := make([]int, len(p.Vertices))
		for k, vi := range p.Vertices {
			if vertOf[vi] < 0 {
				vertOf[vi] = len(nm.Vertices)
				nm.Vertices = append(nm.Vertices, src.Vertices[vi])
			}
			vs[k] = vertOf[vi]
		}
		p.Vertices = vs
		nbs := make([]int, 0, len(p.Neighbors))
		for _, nb := range p.Neighbors {
			if final[nb] >= 0 {
				nbs = append(nbs, final[nb])
			}
		}
		slices.Sort(nbs)
		p.Neighbors = nbs
		nm.Polys[fi] = p
		nm.TotalArea += p.Area
	}
	nm.Stats.MergedPolys = len(nm.Polys)
	nm.Regions = make([]NavRegion, len(keptGroups))
	SummarizeNavRegions(nm)
}

// NavPortal returns the midpoint on polygon a's edge and the length of the longest span where an edge of a and an edge of b run together in XZ, as FindPath crosses between neighbours.
func (nm *NavMeshData) NavPortal(a, b int) ([3]float64, float64, bool) {
	return nm.navPortal(a, b, navPortalTol)
}

// navPortal returns the midpoint and length of the longest span where an edge of polygon a and an edge of polygon b run together in XZ, no more than tol apart.
func (nm *NavMeshData) navPortal(a, b int, tol float64) ([3]float64, float64, bool) {
	va, vb := nm.Polys[a].Vertices, nm.Polys[b].Vertices
	best, bestLen, found := [3]float64{}, 0.0, false
	for i := range va {
		p0, p1 := nm.Vertices[va[i]], nm.Vertices[va[(i+1)%len(va)]]
		dx, dz := p1[0]-p0[0], p1[2]-p0[2]
		l := math.Hypot(dx, dz)
		if l < 1e-9 {
			continue
		}
		ux, uz := dx/l, dz/l
		for j := range vb {
			q0, q1 := nm.Vertices[vb[j]], nm.Vertices[vb[(j+1)%len(vb)]]
			qdx, qdz := q1[0]-q0[0], q1[2]-q0[2]
			ql := math.Hypot(qdx, qdz)
			if ql < 1e-9 || math.Abs(ux*qdx/ql+uz*qdz/ql) < navPortalDot {
				continue
			}
			if math.Abs((q0[0]-p0[0])*-uz+(q0[2]-p0[2])*ux) > tol || math.Abs((q1[0]-p0[0])*-uz+(q1[2]-p0[2])*ux) > tol {
				continue
			}
			t0 := (q0[0]-p0[0])*ux + (q0[2]-p0[2])*uz
			t1 := (q1[0]-p0[0])*ux + (q1[2]-p0[2])*uz
			lo, hi := math.Max(0, math.Min(t0, t1)), math.Min(l, math.Max(t0, t1))
			if hi-lo <= bestLen+1e-12 {
				continue
			}
			s := 0.5 * (lo + hi) / l
			best = [3]float64{p0[0] + s*dx, p0[1] + s*(p1[1]-p0[1]), p0[2] + s*dz}
			bestLen, found = hi-lo, true
		}
	}
	return best, bestLen, found
}

// navCapsuleSides is how many edges approximate each round end of an eroded wall.
const navCapsuleSides = 4

// navMinPiece is the smallest piece in square metres erosion keeps.
const NavMinPiece = 1e-4

// subtractConvex returns the convex pieces of the convex XZ loop poly that lie outside hole, a convex counter-clockwise loop; a hole that covers less than navMinPiece of poly leaves it whole.
func SubtractConvex(poly, hole [][2]float64) [][][2]float64 {
	inside := poly
	for i := range hole {
		p, q := hole[i], hole[(i+1)%len(hole)]
		// The inward normal of a counter-clockwise loop's edge (ex, ez) is (-ez, ex).
		d := [2]float64{-(q[1] - p[1]), q[0] - p[0]}
		if inside = ClipLoopHalfPlane(inside, d, d[0]*p[0]+d[1]*p[1]); inside == nil {
			break
		}
	}
	if inside == nil || math.Abs(NavLoopArea(inside)) < NavMinPiece {
		return [][][2]float64{poly}
	}
	return navPiecesOutside(poly, hole)
}

// navTriXZ returns t's XZ projection, counter-clockwise.
func NavTriXZ(t *[3][3]float64) [][2]float64 {
	loop := [][2]float64{{t[0][0], t[0][2]}, {t[1][0], t[1][2]}, {t[2][0], t[2][2]}}
	if NavLoopArea(loop) < 0 {
		loop[1], loop[2] = loop[2], loop[1]
	}
	return loop
}

// navPlaneY returns the plane of t, with normal n, as y = gx·x + gz·z + c.
func NavPlaneY(t *[3][3]float64, n [3]float64) (gx, gz, c float64) {
	gx, gz = -n[0]/n[1], -n[2]/n[1]
	return gx, gz, t[0][1] - gx*t[0][0] - gz*t[0][2]
}

// subtractCapsule returns the convex pieces of the convex XZ loop poly that lie outside the segment ab swept by a disc of radius r. The capsule's long sides are exact and its ends circumscribe the disc, so every point within r of ab is removed; the pieces are poly cut by one capsule side each, outside it and inside the sides before it.
func subtractCapsule(poly [][2]float64, a, b [2]float64, r float64) [][][2]float64 {
	if NavLoopSegDist(poly, a, b) >= r-1e-9 {
		return [][][2]float64{poly}
	}
	tx, tz := b[0]-a[0], b[1]-a[1]
	if l := math.Hypot(tx, tz); l > 1e-12 {
		tx, tz = tx/l, tz/l
	} else {
		tx, tz = 1, 0
	}
	nx, nz := -tz, tx
	// The capsule counter-clockwise in (x, z): the end at b from -n to +n, then the end at a from +n to -n.
	var caps [][2]float64
	step := math.Pi / navCapsuleSides
	corner := r / math.Cos(step/2)
	end := func(c [2]float64, from float64) {
		at := func(phi, rad float64) [2]float64 {
			cx, cz := math.Cos(phi), math.Sin(phi)
			return [2]float64{c[0] + rad*(cx*tx+cz*nx), c[1] + rad*(cx*tz+cz*nz)}
		}
		caps = append(caps, at(from, r))
		for j := range navCapsuleSides {
			caps = append(caps, at(from+(float64(j)+0.5)*step, corner))
		}
		caps = append(caps, at(from+math.Pi, r))
	}
	end(b, -math.Pi/2)
	end(a, math.Pi/2)

	return navPiecesOutside(poly, caps)
}

// navPiecesOutside returns the convex pieces of the convex loop poly outside the convex counter-clockwise loop hole: poly cut by one side of hole each, outside it and inside the sides before it, dropping slivers under navMinPiece.
func navPiecesOutside(poly, hole [][2]float64) [][][2]float64 {
	var out [][][2]float64
	rest := poly
	for i := range hole {
		p, q := hole[i], hole[(i+1)%len(hole)]
		ex, ez := q[0]-p[0], q[1]-p[1]
		l := math.Hypot(ex, ez)
		if l < 1e-12 {
			continue
		}
		// The outward normal of a counter-clockwise loop's edge (ex, ez) is (ez, -ex).
		o := [2]float64{ez / l, -ex / l}
		h := o[0]*p[0] + o[1]*p[1]
		if piece := ClipLoopHalfPlane(rest, o, h); piece != nil && math.Abs(NavLoopArea(piece)) >= NavMinPiece {
			out = append(out, piece)
		}
		if rest = ClipLoopHalfPlane(rest, [2]float64{-o[0], -o[1]}, -h); rest == nil {
			break
		}
	}
	return out
}

// clipLoopHalfPlane keeps the part of the convex loop where p·d >= h; nil when under three vertices remain.
func ClipLoopHalfPlane(poly [][2]float64, d [2]float64, h float64) [][2]float64 {
	n := len(poly)
	out := make([][2]float64, 0, n+1)
	push := func(p [2]float64) {
		if m := len(out); m > 0 && math.Abs(out[m-1][0]-p[0]) < 1e-9 && math.Abs(out[m-1][1]-p[1]) < 1e-9 {
			return
		}
		out = append(out, p)
	}
	for i := range n {
		cur, nxt := poly[i], poly[(i+1)%n]
		fc := cur[0]*d[0] + cur[1]*d[1] - h
		fn := nxt[0]*d[0] + nxt[1]*d[1] - h
		if fc >= 0 {
			push(cur)
		}
		if (fc >= 0) != (fn >= 0) {
			t := fc / (fc - fn)
			push([2]float64{cur[0] + t*(nxt[0]-cur[0]), cur[1] + t*(nxt[1]-cur[1])})
		}
	}
	if m := len(out); m > 1 && math.Abs(out[0][0]-out[m-1][0]) < 1e-9 && math.Abs(out[0][1]-out[m-1][1]) < 1e-9 {
		out = out[:m-1]
	}
	if len(out) < 3 {
		return nil
	}
	return out
}

// navLoopArea is the signed shoelace area of an XZ loop.
func NavLoopArea(poly [][2]float64) float64 {
	s := 0.0
	for i := range poly {
		p, q := poly[i], poly[(i+1)%len(poly)]
		s += p[0]*q[1] - q[0]*p[1]
	}
	return 0.5 * s
}

func navClosestOnSeg(p, a, b [2]float64) [2]float64 {
	dx, dz := b[0]-a[0], b[1]-a[1]
	l2 := dx*dx + dz*dz
	if l2 < 1e-24 {
		return a
	}
	t := scenecore2.Clamp64(((p[0]-a[0])*dx+(p[1]-a[1])*dz)/l2, 0, 1)
	return [2]float64{a[0] + t*dx, a[1] + t*dz}
}

func NavPointSegDist(p, a, b [2]float64) float64 {
	q := navClosestOnSeg(p, a, b)
	return math.Hypot(p[0]-q[0], p[1]-q[1])
}

// navLoopSegDist is the XZ distance between the convex loop poly and the segment ab, zero when they touch or overlap.
func NavLoopSegDist(poly [][2]float64, a, b [2]float64) float64 {
	if navInConvexLoop(poly, a) || navInConvexLoop(poly, b) {
		return 0
	}
	best := math.Inf(1)
	for i := range poly {
		p, q := poly[i], poly[(i+1)%len(poly)]
		if NavSegsCross(p, q, a, b) {
			return 0
		}
		best = min(best, NavPointSegDist(p, a, b), NavPointSegDist(a, p, q), NavPointSegDist(b, p, q))
	}
	return best
}

func navInConvexLoop(poly [][2]float64, p [2]float64) bool {
	pos, neg := false, false
	for i := range poly {
		a, b := poly[i], poly[(i+1)%len(poly)]
		c := (b[0]-a[0])*(p[1]-a[1]) - (b[1]-a[1])*(p[0]-a[0])
		if c > 1e-12 {
			pos = true
		} else if c < -1e-12 {
			neg = true
		}
		if pos && neg {
			return false
		}
	}
	return true
}

func NavSegsCross(p, q, a, b [2]float64) bool {
	o := func(u, v, w [2]float64) float64 { return (v[0]-u[0])*(w[1]-u[1]) - (v[1]-u[1])*(w[0]-u[0]) }
	d1, d2 := o(a, b, p), o(a, b, q)
	d3, d4 := o(p, q, a), o(p, q, b)
	return (d1 > 0) != (d2 > 0) && (d3 > 0) != (d4 > 0) && d1 != 0 && d2 != 0 && d3 != 0 && d4 != 0
}
