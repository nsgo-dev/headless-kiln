package sceneobject

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/ground"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

// BuildNavMesh extracts a deterministic walkable navigation mesh from all visible world-space geometry in sc.
func BuildNavMesh(sc *sceneclothedit1.Scene, opts scenescatter.NavMeshOptions) (*scenescatter.NavMeshData, error) {
	if sc == nil || sc.Built == nil {
		return nil, errors.New("scene: nil built scene")
	}
	meshes := sceneclothedit3.WorldMeshes(sc)
	totalTris := 0
	for _, m := range meshes {
		totalTris += len(m.Tris)
	}
	tris := make([][3][3]float64, 0, totalTris)
	for _, m := range meshes {
		for _, t := range m.Tris {
			if int(t[0]) >= len(m.Verts) || int(t[1]) >= len(m.Verts) || int(t[2]) >= len(m.Verts) {
				continue
			}
			tris = append(tris, [3][3]float64{
				m.Verts[t[0]],
				m.Verts[t[1]],
				m.Verts[t[2]],
			})
		}
	}
	return BuildNavMeshTriangles(tris, opts)
}

// BuildNavMeshTriangles extracts a deterministic walkable navigation mesh from world-space triangles.
func BuildNavMeshTriangles(inputTris [][3][3]float64, opts scenescatter.NavMeshOptions) (*scenescatter.NavMeshData, error) {
	return buildNavMesh(inputTris, nil, nil, opts)
}

// BuildNavMeshGround is BuildNavMeshTriangles with what each triangle is to someone walking on it: only solid ones are floor, and not where a liquid stands too deep above them. Nil kinds are all solid.
func BuildNavMeshGround(inputTris [][3][3]float64, kinds []ground.Kind, opts scenescatter.NavMeshOptions) (*scenescatter.NavMeshData, error) {
	if kinds != nil && len(kinds) != len(inputTris) {
		return nil, fmt.Errorf("navmesh: %d ground kinds for %d triangles", len(kinds), len(inputTris))
	}
	return buildNavMesh(inputTris, nil, kinds, opts)
}

// BuildNavMeshAreas is BuildNavMeshTriangles with each triangle in an area: polygons never merge across areas, carry their area's name and cost, and unwalkable triangles stay out of the mesh, though they still block headroom unless tags.Ground makes them a liquid, whose bed stays out instead where it is too deep to wade.
func BuildNavMeshAreas(inputTris [][3][3]float64, tags scenescatter.NavAreaTags, opts scenescatter.NavMeshOptions) (*scenescatter.NavMeshData, error) {
	if len(tags.Tri) != len(inputTris) {
		return nil, fmt.Errorf("navmesh: %d area tags for %d triangles", len(tags.Tri), len(inputTris))
	}
	if len(tags.Areas) == 0 {
		return nil, errors.New("navmesh: no areas")
	}
	for i, a := range tags.Areas {
		if math.IsNaN(a.Cost) || math.IsInf(a.Cost, 0) || a.Cost <= 0 {
			return nil, fmt.Errorf("navmesh: area %q cost must be > 0, got %v", a.Name, a.Cost)
		}
		for _, b := range tags.Areas[:i] {
			if b.Name == a.Name {
				return nil, fmt.Errorf("navmesh: area %q listed twice", a.Name)
			}
		}
	}
	for i, t := range tags.Tri {
		if t != scenescatter.NavAreaUnwalkable && (t < 0 || t >= len(tags.Areas)) {
			return nil, fmt.Errorf("navmesh: triangle %d has area %d of %d", i, t, len(tags.Areas))
		}
	}
	if tags.Ground != nil && len(tags.Ground) != len(inputTris) {
		return nil, fmt.Errorf("navmesh: %d ground kinds for %d triangles", len(tags.Ground), len(inputTris))
	}
	return buildNavMesh(inputTris, &tags, tags.Ground, opts)
}

func buildNavMesh(inputTris [][3][3]float64, tags *scenescatter.NavAreaTags, kinds []ground.Kind, opts scenescatter.NavMeshOptions) (*scenescatter.NavMeshData, error) {
	cfg, err := scenescatter.NormalizeNavMeshOptions(opts)
	if err != nil {
		return nil, err
	}

	out := &scenescatter.NavMeshData{
		Vertices: make([][3]float64, 0),
		Polys:    make([]scenescatter.NavPoly, 0),
		Regions:  make([]scenescatter.NavRegion, 0),
		Stats:    scenescatter.NavMeshStats{InputTriangles: len(inputTris)},
	}
	if tags != nil {
		out.Areas = make([]scenescatter.NavArea, len(tags.Areas))
		for i, a := range tags.Areas {
			out.Areas[i] = scenescatter.NavArea{Name: a.Name, Cost: a.Cost}
		}
	}
	if len(inputTris) == 0 {
		return out, nil
	}

	// Filter degenerate triangles while preserving deterministic ordering for BVH construction.
	validTris := make([][3][3]float64, 0, len(inputTris))
	validNormals := make([][3]float64, 0, len(inputTris))
	validAreas := make([]float64, 0, len(inputTris))
	var validSrc []int
	if tags != nil || kinds != nil {
		validSrc = make([]int, 0, len(inputTris))
	}
	cosMaxSlope := math.Cos(cfg.MaxSlopeDeg * math.Pi / 180.0)
	var excluded, liquidTris [][3][3]float64
	var liquidKinds []ground.Kind
	for i, t := range inputTris {
		e1 := scenecore2.QSub3(t[1], t[0])
		e2 := scenecore2.QSub3(t[2], t[0])
		cr := scenecore2.QCross3(e1, e2)
		nLen := scenecore2.QLen3(cr)
		if nLen <= 1e-10 {
			continue
		}
		if kinds != nil && kinds[i].Liquid() {
			liquidTris = append(liquidTris, t)
			liquidKinds = append(liquidKinds, kinds[i])
			if ny := cr[1] / nLen; ny > 0 && ny >= cosMaxSlope-1e-6 {
				out.Stats.SlopeWalkable++
				out.Stats.AreaExcluded++
				excluded = append(excluded, t)
			}
			continue
		}
		validTris = append(validTris, t)
		validNormals = append(validNormals, [3]float64{cr[0] / nLen, cr[1] / nLen, cr[2] / nLen})
		validAreas = append(validAreas, 0.5*nLen)
		if tags != nil || kinds != nil {
			validSrc = append(validSrc, i)
		}
	}
	if len(validTris) == 0 {
		return out, nil
	}

	bvh := scenecore8.NewSurfaceBVH(validTris)
	liquids := ground.NewLiquids(validTris, liquidTris, liquidKinds)
	up := [3]float64{0, 1, 0}
	headroomMax := cfg.AgentHeight - 1e-4
	// headroomBlocked reports whether a surface other than skip lies less than an agent height above p. A walkable surface facing up less than a step above p is a ledge the agent steps onto through a step link, not a ceiling: p lies inside it, as a floor point does under the skirting board where the floor meets a wall. The underside of anything over p still blocks, however low.
	headroomBlocked := func(p [3]float64, skip int32) bool {
		if cfg.AgentHeight <= 0 || headroomMax <= 1e-3 {
			return false
		}
		hit := false
		bvh.Walk(p, up, 1e-3, headroomMax, func(ti int32) bool {
			if ti == skip {
				return true
			}
			t, ok := scenecore6.RayTri(p, up, &validTris[ti])
			if !ok || t <= 1e-3 || t > headroomMax {
				return true
			}
			if n := validNormals[ti]; t <= cfg.MaxStep && n[1] > 0 && n[1] >= cosMaxSlope-1e-6 {
				return true
			}
			hit = true
			return false
		})
		return hit
	}
	// headroomHoles returns, as counter-clockwise convex XZ loops, the parts of walkable triangle ti that headroomBlocked would reject: each surface over the triangle, projected to XZ, clipped to the triangle and to where its height above the triangle's plane lies in the blocking range. Headroom is judged at every point rather than at a few probes, so the strip a stair's nosing hangs over, a railing beside the treads or the lip of a rug cuts only what it covers instead of the whole triangle. The two heights are planes, so each range is a half-plane and every hole is convex.
	headroomHoles := func(ti int) [][][2]float64 {
		if cfg.AgentHeight <= 0 || headroomMax <= 1e-3 {
			return nil
		}
		t := &validTris[ti]
		lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for _, v := range t {
			for k := range 3 {
				lo[k], hi[k] = math.Min(lo[k], v[k]), math.Max(hi[k], v[k])
			}
		}
		var over []int32
		bvh.Visit(func(blo, bhi [3]float64) bool {
			return bhi[0] >= lo[0] && blo[0] <= hi[0] && bhi[2] >= lo[2] && blo[2] <= hi[2] && bhi[1] > lo[1] && blo[1] <= hi[1]+headroomMax
		}, func(oi int32) bool {
			if int(oi) != ti {
				over = append(over, oi)
			}
			return true
		})
		slices.Sort(over)
		base := scenescatter.NavTriXZ(t)
		gx, gz, c := scenescatter.NavPlaneY(t, validNormals[ti])
		var holes [][][2]float64
		for _, oi := range over {
			n := validNormals[oi]
			if math.Abs(n[1]) < 1e-6 {
				continue
			}
			o := &validTris[oi]
			// Height above the triangle's plane is a·p + b over XZ point p.
			ox, oz, oc := scenescatter.NavPlaneY(o, n)
			a := [2]float64{ox - gx, oz - gz}
			b := oc - c
			minH := 1e-3
			if n[1] > 0 && n[1] >= cosMaxSlope-1e-6 {
				minH = math.Max(minH, cfg.MaxStep)
			}
			hole := scenescatter.ClipLoopHalfPlane(base, a, minH-b)
			if hole != nil {
				hole = scenescatter.ClipLoopHalfPlane(hole, [2]float64{-a[0], -a[1]}, b-headroomMax)
			}
			if hole = clipToTriangle(hole, scenescatter.NavTriXZ(o)); hole != nil {
				holes = append(holes, hole)
			}
		}
		return holes
	}

	// liquidHoles returns, as headroomHoles does, the parts of walkable triangle ti that lie too deep under a liquid to wade.
	liquidHoles := func(ti int) [][][2]float64 {
		t := &validTris[ti]
		var over []int
		liquids.Over(ti, t, func(li int) { over = append(over, li) })
		slices.Sort(over)
		base := scenescatter.NavTriXZ(t)
		gx, gz, c := scenescatter.NavPlaneY(t, validNormals[ti])
		var holes [][][2]float64
		for _, li := range over {
			o := &liquidTris[li]
			n := scenecore2.QCross3(scenecore2.QSub3(o[1], o[0]), scenecore2.QSub3(o[2], o[0]))
			if math.Abs(n[1]) < 1e-6*scenecore2.QLen3(n) {
				continue
			}
			ox, oz, oc := scenescatter.NavPlaneY(o, n)
			hole := scenescatter.ClipLoopHalfPlane(base, [2]float64{ox - gx, oz - gz}, liquidKinds[li].Depth()-(oc-c))
			if hole = clipToTriangle(hole, scenescatter.NavTriXZ(o)); hole != nil {
				holes = append(holes, hole)
			}
		}
		return holes
	}

	type walkTri struct {
		srcIdx   int32
		weld     [3]int
		normal   [3]float64
		centroid [3]float64
		area     float64
		navArea  int
		// holes are the parts of the triangle without headroom, as headroomHoles returns them.
		holes [][][2]float64
	}

	weldMap := make(map[scenecore3.QuantVert]int)
	var weldPos [][3]float64
	intern := func(p [3]float64) int {
		k := scenecore3.QuantVert{
			X: int64(math.Round(p[0] * 1e4)),
			Y: int64(math.Round(p[1] * 1e4)),
			Z: int64(math.Round(p[2] * 1e4)),
		}
		if idx, ok := weldMap[k]; ok {
			return idx
		}
		idx := len(weldPos)
		weldMap[k] = idx
		weldPos = append(weldPos, p)
		return idx
	}

	var walkTris []walkTri
	// flooded are the parts of partly flooded triangles under a liquid, as outlines.
	var flooded [][][3]float64
	for ti, t := range validTris {
		n := validNormals[ti]
		if n[1] <= 0 || n[1] < cosMaxSlope-1e-6 {
			continue
		}
		out.Stats.SlopeWalkable++
		navArea := 0
		if tags != nil {
			navArea = tags.Tri[validSrc[ti]]
		}
		if navArea == scenescatter.NavAreaUnwalkable || tags == nil && kinds != nil && kinds[validSrc[ti]] != ground.Solid {
			out.Stats.AreaExcluded++
			excluded = append(excluded, t)
			continue
		}

		cent := [3]float64{
			(t[0][0] + t[1][0] + t[2][0]) / 3.0,
			(t[0][1] + t[1][1] + t[2][1]) / 3.0,
			(t[0][2] + t[1][2] + t[2][2]) / 3.0,
		}
		if (cfg.MinY != nil && cent[1] < *cfg.MinY) || (cfg.MaxY != nil && cent[1] > *cfg.MaxY) {
			out.Stats.HeightExcluded++
			continue
		}

		// A triangle is rejected only when no part of it has headroom; a partly covered one keeps its holes, cut out of its polygon once the polygons are merged.
		holes := headroomHoles(ti)
		if len(holes) > 0 && coveredBy(&t, holes) {
			out.Stats.HeadroomRejected++
			continue
		}
		if wet := liquidHoles(ti); len(wet) > 0 {
			if coveredBy(&t, wet) {
				out.Stats.AreaExcluded++
				excluded = append(excluded, t)
				continue
			}
			if holes = append(holes, wet...); coveredBy(&t, holes) {
				out.Stats.HeadroomRejected++
				continue
			}
			gx, gz, c := scenescatter.NavPlaneY(&t, n)
			for _, h := range wet {
				loop := make([][3]float64, len(h))
				for k, p := range h {
					loop[k] = [3]float64{p[0], gx*p[0] + gz*p[1] + c, p[1]}
				}
				flooded = append(flooded, loop)
			}
		}

		v0, v1, v2 := intern(t[0]), intern(t[1]), intern(t[2])
		if v0 == v1 || v1 == v2 || v2 == v0 {
			continue
		}
		walkTris = append(walkTris, walkTri{
			srcIdx:   int32(ti),
			weld:     [3]int{v0, v1, v2},
			normal:   n,
			centroid: cent,
			area:     validAreas[ti],
			navArea:  navArea,
			holes:    holes,
		})
	}

	if len(excluded) > 0 {
		// The outlines only mark the left-out surfaces, so they skip headroom, pruning and erosion.
		eo := cfg
		eo.AgentHeight, eo.MinArea, eo.AgentRadius = 0, 0, 0
		ex, err := buildNavMesh(excluded, nil, nil, eo)
		if err != nil {
			return nil, err
		}
		for _, p := range ex.Polys {
			loop := make([][3]float64, len(p.Vertices))
			for k, vi := range p.Vertices {
				loop[k] = ex.Vertices[vi]
			}
			out.Excluded = append(out.Excluded, loop)
		}
	}
	out.Excluded = append(out.Excluded, flooded...)
	if len(walkTris) == 0 {
		return out, nil
	}

	// Build direct edge adjacency among walkable triangles.
	edgeTris := make(map[scenecore2.MeshEdge][]int, len(walkTris)*2)
	for wi, wt := range walkTris {
		for e := range 3 {
			me := scenecore5.MakeMeshEdge(wt.weld[e], wt.weld[(e+1)%3])
			edgeTris[me] = append(edgeTris[me], wi)
		}
	}

	adj := make([][]int, len(walkTris))
	addAdj := func(a, b int) {
		if a == b {
			return
		}
		if !slices.Contains(adj[a], b) {
			adj[a] = append(adj[a], b)
		}
		if !slices.Contains(adj[b], a) {
			adj[b] = append(adj[b], a)
		}
	}

	type boundaryEdge struct {
		tri int
		u   int
		v   int
		p0  [3]float64
		p1  [3]float64
		min [2]float64
		max [2]float64
	}
	var bEdges []boundaryEdge

	// Collect direct edge adjacency and boundary edges deterministically.
	for wi, wt := range walkTris {
		for e := range 3 {
			u, v := wt.weld[e], wt.weld[(e+1)%3]
			me := scenecore5.MakeMeshEdge(u, v)
			users := edgeTris[me]
			if len(users) == 1 {
				p0, p1 := weldPos[u], weldPos[v]
				bEdges = append(bEdges, boundaryEdge{
					tri: wi,
					u:   u,
					v:   v,
					p0:  p0,
					p1:  p1,
					min: [2]float64{math.Min(p0[0], p1[0]), math.Min(p0[2], p1[2])},
					max: [2]float64{math.Max(p0[0], p1[0]), math.Max(p0[2], p1[2])},
				})
				continue
			}
			for _, other := range users {
				if other != wi {
					addAdj(wi, other)
				}
			}
		}
	}

	// Connect walkable ledges across vertical steps within MaxStep using boundary edges aligned in XZ.
	type stepPair struct {
		A, B int `json:"-" yaml:"-" xml:"-"`
	}
	var stepLinks []stepPair
	stepSeen := make(map[stepPair]struct{})
	if cfg.MaxStep > 0 && len(bEdges) > 1 {
		const xzTol = 0.05
		const minOverlap = 0.05
		for i := 0; i < len(bEdges); i++ {
			ea := bEdges[i]
			dAx, dAz := ea.p1[0]-ea.p0[0], ea.p1[2]-ea.p0[2]
			lenA := math.Hypot(dAx, dAz)
			if lenA < minOverlap {
				continue
			}
			uAx, uAz := dAx/lenA, dAz/lenA
			for j := i + 1; j < len(bEdges); j++ {
				eb := bEdges[j]
				if ea.tri == eb.tri {
					continue
				}
				if eb.max[0]+xzTol < ea.min[0] || ea.max[0]+xzTol < eb.min[0] ||
					eb.max[1]+xzTol < ea.min[1] || ea.max[1]+xzTol < eb.min[1] {
					continue
				}
				dBx, dBz := eb.p1[0]-eb.p0[0], eb.p1[2]-eb.p0[2]
				lenB := math.Hypot(dBx, dBz)
				if lenB < minOverlap {
					continue
				}
				uBx, uBz := dBx/lenB, dBz/lenB
				if math.Abs(uAx*uBx+uAz*uBz) < 0.98 {
					continue
				}
				// Perpendicular distance in XZ from eb endpoints to line ea.
				perp0 := math.Abs((eb.p0[0]-ea.p0[0])*(-uAz) + (eb.p0[2]-ea.p0[2])*uAx)
				perp1 := math.Abs((eb.p1[0]-ea.p0[0])*(-uAz) + (eb.p1[2]-ea.p0[2])*uAx)
				if perp0 > xzTol || perp1 > xzTol {
					continue
				}
				t0 := (eb.p0[0]-ea.p0[0])*uAx + (eb.p0[2]-ea.p0[2])*uAz
				t1 := (eb.p1[0]-ea.p0[0])*uAx + (eb.p1[2]-ea.p0[2])*uAz
				lo := math.Max(0, math.Min(t0, t1))
				hi := math.Min(lenA, math.Max(t0, t1))
				if hi-lo < minOverlap {
					continue
				}
				yAtA := func(s float64) float64 {
					return ea.p0[1] + (s/lenA)*(ea.p1[1]-ea.p0[1])
				}
				yAtB := func(s float64) float64 {
					denom := t1 - t0
					if math.Abs(denom) < 1e-12 {
						return 0.5 * (eb.p0[1] + eb.p1[1])
					}
					return eb.p0[1] + ((s-t0)/denom)*(eb.p1[1]-eb.p0[1])
				}
				yAlo, yBlo := yAtA(lo), yAtB(lo)
				yAhi, yBhi := yAtA(hi), yAtB(hi)
				if math.Abs(yAlo-yBlo) > cfg.MaxStep+1e-5 || math.Abs(yAhi-yBhi) > cfg.MaxStep+1e-5 {
					continue
				}
				// Check headroom above the step midpoint.
				if cfg.AgentHeight > 0 {
					mid := 0.5 * (lo + hi)
					mx := ea.p0[0] + mid*uAx
					mz := ea.p0[2] + mid*uAz
					my := math.Max(yAtA(mid), yAtB(mid))
					if headroomBlocked([3]float64{mx, my, mz}, -1) {
						continue
					}
				}
				p := stepPair{A: ea.tri, B: eb.tri}
				if p.A > p.B {
					p.A, p.B = p.B, p.A
				}
				if _, exists := stepSeen[p]; !exists {
					stepSeen[p] = struct{}{}
					stepLinks = append(stepLinks, p)
					addAdj(p.A, p.B)
				}
			}
		}
	}
	for i := range adj {
		slices.Sort(adj[i])
	}

	// Connected component region grouping via deterministic BFS.
	compOf := make([]int, len(walkTris))
	for i := range compOf {
		compOf[i] = -1
	}
	type rawRegion struct {
		tris     []int
		area     float64
		centroid [3]float64
	}
	var rawRegions []rawRegion
	queue := make([]int, 0, len(walkTris))
	for i := range walkTris {
		if compOf[i] >= 0 {
			continue
		}
		cid := len(rawRegions)
		compOf[i] = cid
		queue = append(queue[:0], i)
		var rr rawRegion
		var weightedCent [3]float64
		for head := 0; head < len(queue); head++ {
			cur := queue[head]
			rr.tris = append(rr.tris, cur)
			a := walkTris[cur].area
			rr.area += a
			for k := range 3 {
				weightedCent[k] += walkTris[cur].centroid[k] * a
			}
			for _, nb := range adj[cur] {
				if compOf[nb] < 0 {
					compOf[nb] = cid
					queue = append(queue, nb)
				}
			}
		}
		if rr.area > 0 {
			for k := range 3 {
				rr.centroid[k] = weightedCent[k] / rr.area
			}
		}
		rawRegions = append(rawRegions, rr)
	}

	// Prune unreachable islands smaller than MinArea and sort surviving regions deterministically.
	var keptRegions []rawRegion
	for _, rr := range rawRegions {
		if rr.area < cfg.MinArea-1e-9 {
			out.Stats.PrunedIslands++
			out.Stats.PrunedTriangles += len(rr.tris)
			continue
		}
		keptRegions = append(keptRegions, rr)
	}
	if len(keptRegions) == 0 {
		return out, nil
	}

	slices.SortFunc(keptRegions, func(a, b rawRegion) int {
		if math.Abs(a.area-b.area) > 1e-6 {
			return cmp.Compare(b.area, a.area) // largest first
		}
		for k := range 3 {
			if math.Abs(a.centroid[k]-b.centroid[k]) > 1e-6 {
				return cmp.Compare(a.centroid[k], b.centroid[k])
			}
		}
		return cmp.Compare(a.tris[0], b.tris[0])
	})

	// Assign final region IDs to surviving walkable triangles.
	regionOfTri := make([]int, len(walkTris))
	for i := range regionOfTri {
		regionOfTri[i] = -1
	}
	for rid, rr := range keptRegions {
		for _, wi := range rr.tris {
			regionOfTri[wi] = rid
		}
	}

	// Initialize one working polygon per surviving walkable triangle.
	type workPoly struct {
		verts    []int
		normal   [3]float64
		area     float64
		regionID int
		navArea  int
		alive    bool
		members  []int // original walkTri indices merged into this polygon
	}

	var polys []workPoly
	triToWork := make([]int, len(walkTris))
	for i := range triToWork {
		triToWork[i] = -1
	}
	for wi, wt := range walkTris {
		rid := regionOfTri[wi]
		if rid < 0 {
			continue
		}
		pid := len(polys)
		triToWork[wi] = pid
		polys = append(polys, workPoly{
			verts:    []int{wt.weld[0], wt.weld[1], wt.weld[2]},
			normal:   wt.normal,
			area:     wt.area,
			regionID: rid,
			navArea:  wt.navArea,
			alive:    true,
			members:  []int{wi},
		})
	}

	// Iterative deterministic convex polygon merging across direct shared edges within the same region.
	if !cfg.NoMerge && cfg.MaxPolyVerts > 3 {
		maxAngleRad := (cfg.MergeMaxAngleDeg + 1e-3) * math.Pi / 180.0
		type polyEdgeUse struct {
			poly     int
			edgeIdx  int
			directed bool // true when verts[edgeIdx] < verts[(edgeIdx+1)%n]
		}
		type mergeCand struct {
			pA, pB   int
			eA, eB   int
			dihedral float64
			edgeLen  float64
			merged   []int
			normal   [3]float64
		}

		for {
			edgeMap := make(map[scenecore2.MeshEdge][]polyEdgeUse, len(polys)*3)
			for pi := range polys {
				p := &polys[pi]
				if !p.alive {
					continue
				}
				n := len(p.verts)
				for ei := range n {
					u, v := p.verts[ei], p.verts[(ei+1)%n]
					me := scenecore5.MakeMeshEdge(u, v)
					edgeMap[me] = append(edgeMap[me], polyEdgeUse{
						poly:     pi,
						edgeIdx:  ei,
						directed: u < v,
					})
				}
			}

			var cands []mergeCand
			for _, uses := range edgeMap {
				if len(uses) != 2 {
					continue
				}
				u0, u1 := uses[0], uses[1]
				if u0.poly == u1.poly || u0.directed == u1.directed {
					continue
				}
				pA, pB := &polys[u0.poly], &polys[u1.poly]
				if pA.regionID != pB.regionID || pA.navArea != pB.navArea {
					continue
				}
				if len(pA.verts)+len(pB.verts)-2 > cfg.MaxPolyVerts {
					continue
				}
				dot := scenecore2.Clamp64(scenecore2.QDot3(pA.normal, pB.normal), -1, 1)
				dihedral := math.Acos(dot)
				if dihedral > maxAngleRad {
					continue
				}
				merged, avgNorm, ok := scenescatter.TryMergeConvexPolys(pA.verts, u0.edgeIdx, pA.normal, pA.area, pB.verts, u1.edgeIdx, pB.normal, pB.area, weldPos)
				if !ok {
					continue
				}
				pa, pb, ea, eb := u0.poly, u1.poly, u0.edgeIdx, u1.edgeIdx
				if pb < pa {
					pa, pb, ea, eb = pb, pa, eb, ea
				}
				v0 := pA.verts[u0.edgeIdx]
				v1 := pA.verts[(u0.edgeIdx+1)%len(pA.verts)]
				edgeLen := scenecore2.QLen3(scenecore2.QSub3(weldPos[v1], weldPos[v0]))
				cands = append(cands, mergeCand{
					pA:       pa,
					pB:       pb,
					eA:       ea,
					eB:       eb,
					dihedral: dihedral,
					edgeLen:  edgeLen,
					merged:   merged,
					normal:   avgNorm,
				})
			}

			if len(cands) == 0 {
				break
			}
			slices.SortFunc(cands, func(a, b mergeCand) int {
				if math.Abs(a.dihedral-b.dihedral) > 1e-6 {
					return cmp.Compare(a.dihedral, b.dihedral)
				}
				if math.Abs(a.edgeLen-b.edgeLen) > 1e-6 {
					return cmp.Compare(b.edgeLen, a.edgeLen) // longer shared edge first
				}
				if a.pA != b.pA {
					return cmp.Compare(a.pA, b.pA)
				}
				return cmp.Compare(a.pB, b.pB)
			})

			used := make([]bool, len(polys))
			mergesThisPass := 0
			for _, c := range cands {
				if used[c.pA] || used[c.pB] {
					continue
				}
				used[c.pA] = true
				used[c.pB] = true
				polys[c.pA].verts = c.merged
				polys[c.pA].normal = c.normal
				polys[c.pA].area += polys[c.pB].area
				polys[c.pA].members = append(polys[c.pA].members, polys[c.pB].members...)
				for _, wi := range polys[c.pB].members {
					triToWork[wi] = c.pA
				}
				polys[c.pB].alive = false
				polys[c.pB].members = nil
				mergesThisPass++
			}
			if mergesThisPass == 0 {
				break
			}
		}
	}

	// Collect alive polygons, compute centroids, and sort deterministically.
	type finalPolyRec struct {
		workIdx  int
		verts    []int
		normal   [3]float64
		centroid [3]float64
		area     float64
		regionID int
		navArea  int
	}
	var alivePolys []finalPolyRec
	for pi := range polys {
		p := &polys[pi]
		if !p.alive {
			continue
		}
		var cent [3]float64
		for _, vi := range p.verts {
			for k := range 3 {
				cent[k] += weldPos[vi][k]
			}
		}
		invN := 1.0 / float64(len(p.verts))
		for k := range 3 {
			cent[k] *= invN
		}
		alivePolys = append(alivePolys, finalPolyRec{
			workIdx:  pi,
			verts:    p.verts,
			normal:   p.normal,
			centroid: cent,
			area:     p.area,
			regionID: p.regionID,
			navArea:  p.navArea,
		})
	}

	slices.SortFunc(alivePolys, func(a, b finalPolyRec) int {
		if a.regionID != b.regionID {
			return cmp.Compare(a.regionID, b.regionID)
		}
		for k := range 3 {
			if math.Abs(a.centroid[k]-b.centroid[k]) > 1e-6 {
				return cmp.Compare(a.centroid[k], b.centroid[k])
			}
		}
		return cmp.Compare(a.workIdx, b.workIdx)
	})

	// Compact vertices referenced by surviving polygons and remap indices.
	oldToNewVert := make([]int, len(weldPos))
	for i := range oldToNewVert {
		oldToNewVert[i] = -1
	}
	workToFinal := make([]int, len(polys))
	for i := range workToFinal {
		workToFinal[i] = -1
	}

	out.Polys = make([]scenescatter.NavPoly, len(alivePolys))
	var polyHoles [][][][2]float64
	for fi, ap := range alivePolys {
		workToFinal[ap.workIdx] = fi
		for _, wi := range polys[ap.workIdx].members {
			if h := walkTris[wi].holes; len(h) > 0 {
				if polyHoles == nil {
					polyHoles = make([][][][2]float64, len(alivePolys))
				}
				polyHoles[fi] = append(polyHoles[fi], h...)
			}
		}
		remapped := make([]int, len(ap.verts))
		for k, ov := range ap.verts {
			nv := oldToNewVert[ov]
			if nv < 0 {
				nv = len(out.Vertices)
				oldToNewVert[ov] = nv
				out.Vertices = append(out.Vertices, weldPos[ov])
			}
			remapped[k] = nv
		}
		out.Polys[fi] = scenescatter.NavPoly{
			ID:        fi,
			Vertices:  remapped,
			Centroid:  ap.centroid,
			Normal:    ap.normal,
			Area:      ap.area,
			RegionID:  ap.regionID,
			Neighbors: make([]int, 0),
		}
		if tags != nil {
			out.Polys[fi].AreaType, out.Polys[fi].Cost = tags.Areas[ap.navArea].Name, tags.Areas[ap.navArea].Cost
		}
		out.TotalArea += ap.area
	}
	out.Stats.MergedPolys = len(out.Polys)

	// Build final polygon adjacency graph from direct shared edges and step connections.
	finalEdgePolys := make(map[scenecore2.MeshEdge][]int, len(out.Polys)*3)
	for fi := range out.Polys {
		vs := out.Polys[fi].Vertices
		for ei := range vs {
			me := scenecore5.MakeMeshEdge(vs[ei], vs[(ei+1)%len(vs)])
			finalEdgePolys[me] = append(finalEdgePolys[me], fi)
		}
	}
	addPolyNeighbor := func(a, b int) {
		if a == b || a < 0 || b < 0 {
			return
		}
		if !slices.Contains(out.Polys[a].Neighbors, b) {
			out.Polys[a].Neighbors = append(out.Polys[a].Neighbors, b)
		}
		if !slices.Contains(out.Polys[b].Neighbors, a) {
			out.Polys[b].Neighbors = append(out.Polys[b].Neighbors, a)
		}
	}
	for _, users := range finalEdgePolys {
		if len(users) < 2 {
			continue
		}
		for i := 0; i < len(users); i++ {
			for j := i + 1; j < len(users); j++ {
				addPolyNeighbor(users[i], users[j])
			}
		}
	}
	stepPolySeen := make(map[stepPair]struct{})
	for _, sl := range stepLinks {
		wa, wb := triToWork[sl.A], triToWork[sl.B]
		if wa < 0 || wb < 0 {
			continue
		}
		fa, fb := workToFinal[wa], workToFinal[wb]
		if fa < 0 || fb < 0 || fa == fb {
			continue
		}
		if fa > fb {
			fa, fb = fb, fa
		}
		sp := stepPair{A: fa, B: fb}
		if _, ok := stepPolySeen[sp]; !ok {
			stepPolySeen[sp] = struct{}{}
			out.Stats.StepConnections++
			addPolyNeighbor(fa, fb)
		}
	}
	for fi := range out.Polys {
		slices.Sort(out.Polys[fi].Neighbors)
	}

	out.Regions = make([]scenescatter.NavRegion, len(keptRegions))
	scenescatter.SummarizeNavRegions(out)
	if polyHoles != nil {
		scenescatter.CutNavHoles(out, polyHoles, cfg.MinArea)
	}
	if cfg.AgentRadius > 0 {
		scenescatter.ErodeNavMesh(out, cfg)
	}
	scenescatter.SummarizeNavAreas(out)
	return out, nil
}

// clipToTriangle returns the part of the convex XZ loop inside the counter-clockwise XZ triangle tri, nil when it is under NavMinPiece.
func clipToTriangle(loop, tri [][2]float64) [][2]float64 {
	for k := 0; k < 3 && loop != nil; k++ {
		p, q := tri[k], tri[(k+1)%3]
		// The inward normal of a counter-clockwise loop's edge (ex, ez) is (-ez, ex).
		in := [2]float64{-(q[1] - p[1]), q[0] - p[0]}
		loop = scenescatter.ClipLoopHalfPlane(loop, in, in[0]*p[0]+in[1]*p[1])
	}
	if loop == nil || scenescatter.NavLoopArea(loop) < scenescatter.NavMinPiece {
		return nil
	}
	return loop
}

// coveredBy reports whether the convex XZ loops holes leave nothing of t.
func coveredBy(t *[3][3]float64, holes [][][2]float64) bool {
	rest := [][][2]float64{scenescatter.NavTriXZ(t)}
	for _, h := range holes {
		var next [][][2]float64
		for _, pc := range rest {
			next = append(next, scenescatter.SubtractConvex(pc, h)...)
		}
		if rest = next; len(rest) == 0 {
			return true
		}
	}
	return false
}
