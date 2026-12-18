package scene

import (
	"cmp"
	"container/heap"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

const (
	// DefaultNavMaxSlopeDeg is the default maximum walkable slope angle from +Y in degrees.
	DefaultNavMaxSlopeDeg = 45.0
	// DefaultNavAgentHeight is the default vertical headroom clearance required above walkable surfaces in metres.
	DefaultNavAgentHeight = 1.8
	// DefaultNavMaxStep is the default maximum vertical step height between adjacent walkable ledges in metres.
	DefaultNavMaxStep = 0.4
	// DefaultNavMinArea is the default minimum connected walkable region area in square metres.
	DefaultNavMinArea = 0.5
	// DefaultNavMaxPolyVerts is the default maximum vertex count per merged convex navigation polygon.
	DefaultNavMaxPolyVerts = 6
	// DefaultNavMergeMaxAngleDeg is the default maximum dihedral angle in degrees between merged navigation polygons.
	DefaultNavMergeMaxAngleDeg = 5.0
	// DefaultNavVisualLift is the default vertical offset in metres applied to exported visual NavMesh geometry.
	DefaultNavVisualLift = 0.02
)

// NavMeshOptions configures walkable surface extraction, island pruning and convex polygon merging.
type NavMeshOptions struct {
	MaxSlopeDeg      float64
	AgentHeight      float64
	MaxStep          float64
	MinArea          float64
	NoMerge          bool
	MaxPolyVerts     int
	MergeMaxAngleDeg float64
	// AgentRadius erodes the walkable area by this many metres in XZ away from walls, drops and unwalkable areas; 0 keeps the walkable boundary.
	AgentRadius float64
}

// NavAreaUnwalkable in NavAreaTags.Tri leaves a triangle out of the navigation mesh.
const NavAreaUnwalkable = -1

// NavArea is a navigation area type and its traversal cost per metre, relative to 1 for plain walking.
type NavArea struct {
	Name string  `json:"name"`
	Cost float64 `json:"cost"`
	// Polys and Area count the polygons and square metres of the built mesh in this area.
	Polys int     `json:"polys"`
	Area  float64 `json:"area"`
}

// NavAreaTags assigns BuildNavMeshAreas' input triangles their areas: Tri[i] indexes Areas, or is NavAreaUnwalkable.
type NavAreaTags struct {
	Areas []NavArea
	Tri   []int
}

// DefaultNavMeshOptions returns the default Recast-style navigation mesh extraction settings.
func DefaultNavMeshOptions() NavMeshOptions {
	return NavMeshOptions{
		MaxSlopeDeg:      DefaultNavMaxSlopeDeg,
		AgentHeight:      DefaultNavAgentHeight,
		MaxStep:          DefaultNavMaxStep,
		MinArea:          DefaultNavMinArea,
		MaxPolyVerts:     DefaultNavMaxPolyVerts,
		MergeMaxAngleDeg: DefaultNavMergeMaxAngleDeg,
	}
}

// NavPoly is one convex walkable navigation polygon and its adjacency links.
type NavPoly struct {
	ID        int        `json:"id"`
	Vertices  []int      `json:"vertices"`
	Centroid  [3]float64 `json:"centroid"`
	Normal    [3]float64 `json:"normal"`
	Area      float64    `json:"area"`
	RegionID  int        `json:"regionId"`
	Neighbors []int      `json:"neighbors"`
	// AreaType and Cost are the polygon's NavArea, set only on a mesh built with areas.
	AreaType string  `json:"areaType,omitempty"`
	Cost     float64 `json:"cost,omitempty"`
}

// NavRegion summarizes one connected walkable navigation region.
type NavRegion struct {
	ID        int        `json:"id"`
	PolyCount int        `json:"polyCount"`
	Area      float64    `json:"area"`
	Centroid  [3]float64 `json:"centroid"`
	Bounds    Box        `json:"bounds"`
}

// NavMeshStats reports extraction counts from each filtering and merging stage.
type NavMeshStats struct {
	InputTriangles   int `json:"inputTriangles"`
	SlopeWalkable    int `json:"slopeWalkable"`
	HeadroomRejected int `json:"headroomRejected"`
	PrunedIslands    int `json:"prunedIslands"`
	PrunedTriangles  int `json:"prunedTriangles"`
	MergedPolys      int `json:"mergedPolys"`
	StepConnections  int `json:"stepConnections"`
	// AreaExcluded counts walkable-slope triangles left out as unwalkable areas.
	AreaExcluded int `json:"areaExcluded,omitempty"`
}

// NavMeshData is the extracted walkable navigation mesh and polygon neighbor graph.
type NavMeshData struct {
	Vertices  [][3]float64 `json:"vertices"`
	Polys     []NavPoly    `json:"polys"`
	TotalArea float64      `json:"totalArea"`
	Regions   []NavRegion  `json:"regions"`
	Stats     NavMeshStats `json:"stats"`
	// AgentRadius is the erosion the polygons were built with.
	AgentRadius float64 `json:"agentRadius,omitempty"`
	// Areas is the area table of a mesh built with areas, in NavAreaTags order.
	Areas []NavArea `json:"areas,omitempty"`
	// Excluded holds the convex outlines of the walkable-slope surfaces left out as unwalkable areas, for engines that bake their own mesh and need to block them.
	Excluded [][][3]float64 `json:"excluded,omitempty"`
}

// NavPath is the result of an A* pathfinding query over a NavMeshData polygon graph.
type NavPath struct {
	Found     bool         `json:"found"`
	PolyIDs   []int        `json:"polyIds,omitempty"`
	Waypoints [][3]float64 `json:"waypoints,omitempty"`
	Length    float64      `json:"length"`
}

// BuildNavMesh extracts a deterministic walkable navigation mesh from all visible world-space geometry in sc.
func BuildNavMesh(sc *Scene, opts NavMeshOptions) (*NavMeshData, error) {
	if sc == nil || sc.Built == nil {
		return nil, errors.New("scene: nil built scene")
	}
	meshes := WorldMeshes(sc)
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

func normalizeNavMeshOptions(opts NavMeshOptions) (NavMeshOptions, error) {
	if opts == (NavMeshOptions{}) {
		return DefaultNavMeshOptions(), nil
	}
	if opts.MaxPolyVerts == 0 {
		opts.MaxPolyVerts = DefaultNavMaxPolyVerts
	}
	if opts.MergeMaxAngleDeg == 0 {
		opts.MergeMaxAngleDeg = DefaultNavMergeMaxAngleDeg
	}
	if math.IsNaN(opts.MaxSlopeDeg) || math.IsInf(opts.MaxSlopeDeg, 0) || opts.MaxSlopeDeg < 0 || opts.MaxSlopeDeg >= 90 {
		return opts, fmt.Errorf("navmesh: max slope must be in [0, 90), got %v", opts.MaxSlopeDeg)
	}
	if math.IsNaN(opts.AgentHeight) || math.IsInf(opts.AgentHeight, 0) || opts.AgentHeight < 0 {
		return opts, fmt.Errorf("navmesh: agent height must be >= 0, got %v", opts.AgentHeight)
	}
	if math.IsNaN(opts.MaxStep) || math.IsInf(opts.MaxStep, 0) || opts.MaxStep < 0 {
		return opts, fmt.Errorf("navmesh: max step must be >= 0, got %v", opts.MaxStep)
	}
	if math.IsNaN(opts.MinArea) || math.IsInf(opts.MinArea, 0) || opts.MinArea < 0 {
		return opts, fmt.Errorf("navmesh: min area must be >= 0, got %v", opts.MinArea)
	}
	if opts.MaxPolyVerts < 3 {
		return opts, fmt.Errorf("navmesh: max poly vertices must be >= 3, got %d", opts.MaxPolyVerts)
	}
	if math.IsNaN(opts.MergeMaxAngleDeg) || math.IsInf(opts.MergeMaxAngleDeg, 0) || opts.MergeMaxAngleDeg < 0 || opts.MergeMaxAngleDeg > 90 {
		return opts, fmt.Errorf("navmesh: merge max angle must be in [0, 90], got %v", opts.MergeMaxAngleDeg)
	}
	if math.IsNaN(opts.AgentRadius) || math.IsInf(opts.AgentRadius, 0) || opts.AgentRadius < 0 {
		return opts, fmt.Errorf("navmesh: agent radius must be >= 0, got %v", opts.AgentRadius)
	}
	return opts, nil
}

// BuildNavMeshTriangles extracts a deterministic walkable navigation mesh from world-space triangles.
func BuildNavMeshTriangles(inputTris [][3][3]float64, opts NavMeshOptions) (*NavMeshData, error) {
	return buildNavMesh(inputTris, nil, opts)
}

// BuildNavMeshAreas is BuildNavMeshTriangles with each triangle in an area: polygons never merge across areas, carry their area's name and cost, and unwalkable triangles stay out of the mesh, though they still block headroom.
func BuildNavMeshAreas(inputTris [][3][3]float64, tags NavAreaTags, opts NavMeshOptions) (*NavMeshData, error) {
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
		if t != NavAreaUnwalkable && (t < 0 || t >= len(tags.Areas)) {
			return nil, fmt.Errorf("navmesh: triangle %d has area %d of %d", i, t, len(tags.Areas))
		}
	}
	return buildNavMesh(inputTris, &tags, opts)
}

func buildNavMesh(inputTris [][3][3]float64, tags *NavAreaTags, opts NavMeshOptions) (*NavMeshData, error) {
	cfg, err := normalizeNavMeshOptions(opts)
	if err != nil {
		return nil, err
	}

	out := &NavMeshData{
		Vertices: make([][3]float64, 0),
		Polys:    make([]NavPoly, 0),
		Regions:  make([]NavRegion, 0),
		Stats:    NavMeshStats{InputTriangles: len(inputTris)},
	}
	if tags != nil {
		out.Areas = make([]NavArea, len(tags.Areas))
		for i, a := range tags.Areas {
			out.Areas[i] = NavArea{Name: a.Name, Cost: a.Cost}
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
	if tags != nil {
		validSrc = make([]int, 0, len(inputTris))
	}
	for i, t := range inputTris {
		e1 := qSub3(t[1], t[0])
		e2 := qSub3(t[2], t[0])
		cr := qCross3(e1, e2)
		nLen := qLen3(cr)
		if nLen <= 1e-10 {
			continue
		}
		validTris = append(validTris, t)
		validNormals = append(validNormals, [3]float64{cr[0] / nLen, cr[1] / nLen, cr[2] / nLen})
		validAreas = append(validAreas, 0.5*nLen)
		if tags != nil {
			validSrc = append(validSrc, i)
		}
	}
	if len(validTris) == 0 {
		return out, nil
	}

	bvh := newSurfaceBVH(validTris)
	cosMaxSlope := math.Cos(cfg.MaxSlopeDeg * math.Pi / 180.0)
	up := [3]float64{0, 1, 0}
	headroomMax := cfg.AgentHeight - 1e-4
	// headroomBlocked reports whether a surface other than skip lies less than an agent height above p. A walkable surface facing up less than a step above p is a ledge the agent steps onto through a step link, not a ceiling: p lies inside it, as a floor point does under the skirting board where the floor meets a wall. The underside of anything over p still blocks, however low.
	headroomBlocked := func(p [3]float64, skip int32) bool {
		if cfg.AgentHeight <= 0 || headroomMax <= 1e-3 {
			return false
		}
		hit := false
		bvh.walk(p, up, 1e-3, headroomMax, func(ti int32) bool {
			if ti == skip {
				return true
			}
			t, ok := rayTri(p, up, &validTris[ti])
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
		bvh.visit(func(blo, bhi [3]float64) bool {
			return bhi[0] >= lo[0] && blo[0] <= hi[0] && bhi[2] >= lo[2] && blo[2] <= hi[2] && bhi[1] > lo[1] && blo[1] <= hi[1]+headroomMax
		}, func(oi int32) bool {
			if int(oi) != ti {
				over = append(over, oi)
			}
			return true
		})
		slices.Sort(over)
		base := navTriXZ(t)
		gx, gz, c := navPlaneY(t, validNormals[ti])
		var holes [][][2]float64
		for _, oi := range over {
			n := validNormals[oi]
			if math.Abs(n[1]) < 1e-6 {
				continue
			}
			o := &validTris[oi]
			// Height above the triangle's plane is a·p + b over XZ point p.
			ox, oz, oc := navPlaneY(o, n)
			a := [2]float64{ox - gx, oz - gz}
			b := oc - c
			minH := 1e-3
			if n[1] > 0 && n[1] >= cosMaxSlope-1e-6 {
				minH = math.Max(minH, cfg.MaxStep)
			}
			hole := clipLoopHalfPlane(base, a, minH-b)
			if hole != nil {
				hole = clipLoopHalfPlane(hole, [2]float64{-a[0], -a[1]}, b-headroomMax)
			}
			proj := navTriXZ(o)
			for k := 0; k < 3 && hole != nil; k++ {
				p, q := proj[k], proj[(k+1)%3]
				// The inward normal of a counter-clockwise loop's edge (ex, ez) is (-ez, ex).
				in := [2]float64{-(q[1] - p[1]), q[0] - p[0]}
				hole = clipLoopHalfPlane(hole, in, in[0]*p[0]+in[1]*p[1])
			}
			if hole != nil && navLoopArea(hole) >= navMinPiece {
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

	weldMap := make(map[quantVert]int)
	var weldPos [][3]float64
	intern := func(p [3]float64) int {
		k := quantVert{
			x: int64(math.Round(p[0] * 1e4)),
			y: int64(math.Round(p[1] * 1e4)),
			z: int64(math.Round(p[2] * 1e4)),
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
	var excluded [][3][3]float64
	for ti, t := range validTris {
		n := validNormals[ti]
		if n[1] <= 0 || n[1] < cosMaxSlope-1e-6 {
			continue
		}
		out.Stats.SlopeWalkable++
		navArea := 0
		if tags != nil {
			if navArea = tags.Tri[validSrc[ti]]; navArea == NavAreaUnwalkable {
				out.Stats.AreaExcluded++
				excluded = append(excluded, t)
				continue
			}
		}

		cent := [3]float64{
			(t[0][0] + t[1][0] + t[2][0]) / 3.0,
			(t[0][1] + t[1][1] + t[2][1]) / 3.0,
			(t[0][2] + t[1][2] + t[2][2]) / 3.0,
		}

		// A triangle is rejected only when no part of it has headroom; a partly covered one keeps its holes, cut out of its polygon once the polygons are merged.
		holes := headroomHoles(ti)
		if len(holes) > 0 {
			rest := [][][2]float64{navTriXZ(&t)}
			for _, h := range holes {
				var next [][][2]float64
				for _, pc := range rest {
					next = append(next, subtractConvex(pc, h)...)
				}
				if rest = next; len(rest) == 0 {
					break
				}
			}
			if len(rest) == 0 {
				out.Stats.HeadroomRejected++
				continue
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
		ex, err := buildNavMesh(excluded, nil, eo)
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
	if len(walkTris) == 0 {
		return out, nil
	}

	// Build direct edge adjacency among walkable triangles.
	edgeTris := make(map[MeshEdge][]int, len(walkTris)*2)
	for wi, wt := range walkTris {
		for e := range 3 {
			me := makeMeshEdge(wt.weld[e], wt.weld[(e+1)%3])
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
			me := makeMeshEdge(u, v)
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
	type stepPair struct{ a, b int }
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
				p := stepPair{a: ea.tri, b: eb.tri}
				if p.a > p.b {
					p.a, p.b = p.b, p.a
				}
				if _, exists := stepSeen[p]; !exists {
					stepSeen[p] = struct{}{}
					stepLinks = append(stepLinks, p)
					addAdj(p.a, p.b)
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
			edgeMap := make(map[MeshEdge][]polyEdgeUse, len(polys)*3)
			for pi := range polys {
				p := &polys[pi]
				if !p.alive {
					continue
				}
				n := len(p.verts)
				for ei := range n {
					u, v := p.verts[ei], p.verts[(ei+1)%n]
					me := makeMeshEdge(u, v)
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
				dot := clamp64(qDot3(pA.normal, pB.normal), -1, 1)
				dihedral := math.Acos(dot)
				if dihedral > maxAngleRad {
					continue
				}
				merged, avgNorm, ok := tryMergeConvexPolys(pA.verts, u0.edgeIdx, pA.normal, pA.area, pB.verts, u1.edgeIdx, pB.normal, pB.area, weldPos)
				if !ok {
					continue
				}
				pa, pb, ea, eb := u0.poly, u1.poly, u0.edgeIdx, u1.edgeIdx
				if pb < pa {
					pa, pb, ea, eb = pb, pa, eb, ea
				}
				v0 := pA.verts[u0.edgeIdx]
				v1 := pA.verts[(u0.edgeIdx+1)%len(pA.verts)]
				edgeLen := qLen3(qSub3(weldPos[v1], weldPos[v0]))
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

	out.Polys = make([]NavPoly, len(alivePolys))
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
		out.Polys[fi] = NavPoly{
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
	finalEdgePolys := make(map[MeshEdge][]int, len(out.Polys)*3)
	for fi := range out.Polys {
		vs := out.Polys[fi].Vertices
		for ei := range vs {
			me := makeMeshEdge(vs[ei], vs[(ei+1)%len(vs)])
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
		wa, wb := triToWork[sl.a], triToWork[sl.b]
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
		sp := stepPair{a: fa, b: fb}
		if _, ok := stepPolySeen[sp]; !ok {
			stepPolySeen[sp] = struct{}{}
			out.Stats.StepConnections++
			addPolyNeighbor(fa, fb)
		}
	}
	for fi := range out.Polys {
		slices.Sort(out.Polys[fi].Neighbors)
	}

	out.Regions = make([]NavRegion, len(keptRegions))
	summarizeNavRegions(out)
	if polyHoles != nil {
		cutNavHoles(out, polyHoles, cfg.MinArea)
	}
	if cfg.AgentRadius > 0 {
		erodeNavMesh(out, cfg)
	}
	summarizeNavAreas(out)
	return out, nil
}

// tryMergeConvexPolys attempts to merge two consistently oriented polygons sharing edge eA in A and eB in B, returning the merged vertex loop and average normal when the result is strictly convex in XZ and 3D and planar within tolerance.
func tryMergeConvexPolys(vertsA []int, eA int, normA [3]float64, areaA float64, vertsB []int, eB int, normB [3]float64, areaB float64, pos [][3]float64) ([]int, [3]float64, bool) {
	lenA, lenB := len(vertsA), len(vertsB)
	merged := make([]int, 0, lenA+lenB-2)
	// Walk A from v (eA+1) around to u (eA).
	for k := 0; k < lenA; k++ {
		merged = append(merged, vertsA[(eA+1+k)%lenA])
	}
	// Walk B from vertex after u (eB+2) around to vertex before v (eB-1).
	for k := 2; k < lenB; k++ {
		merged = append(merged, vertsB[(eB+k)%lenB])
	}

	// Reject duplicate vertices (prevents bowties or interior holes).
	for i := 0; i < len(merged); i++ {
		for j := i + 1; j < len(merged); j++ {
			if merged[i] == merged[j] {
				return nil, [3]float64{}, false
			}
		}
	}

	nSum := [3]float64{
		normA[0]*areaA + normB[0]*areaB,
		normA[1]*areaA + normB[1]*areaB,
		normA[2]*areaA + normB[2]*areaB,
	}
	nLen := qLen3(nSum)
	if nLen <= 1e-12 {
		return nil, [3]float64{}, false
	}
	nAvg := [3]float64{nSum[0] / nLen, nSum[1] / nLen, nSum[2] / nLen}

	var cent [3]float64
	for _, vi := range merged {
		for k := range 3 {
			cent[k] += pos[vi][k]
		}
	}
	invN := 1.0 / float64(len(merged))
	for k := range 3 {
		cent[k] *= invN
	}

	// Verify planarity and strict convexity in both XZ and 3D.
	mLen := len(merged)
	for i := range mLen {
		pPrev := pos[merged[(i+mLen-1)%mLen]]
		pCurr := pos[merged[i]]
		pNext := pos[merged[(i+1)%mLen]]

		if math.Abs(qDot3(qSub3(pCurr, cent), nAvg)) > 1e-2 {
			return nil, [3]float64{}, false
		}

		e1 := qSub3(pCurr, pPrev)
		e2 := qSub3(pNext, pCurr)
		l1, l2 := qLen3(e1), qLen3(e2)
		if l1 <= 1e-9 || l2 <= 1e-9 {
			return nil, [3]float64{}, false
		}
		cr := qCross3(e1, e2)
		if qDot3(cr, nAvg)/(l1*l2) <= 1e-4 {
			return nil, [3]float64{}, false
		}
		// Strict convexity in XZ (CCW from +Y: cross(e1, e2).y > 0).
		l1xz := math.Hypot(e1[0], e1[2])
		l2xz := math.Hypot(e2[0], e2[2])
		if l1xz <= 1e-9 || l2xz <= 1e-9 {
			return nil, [3]float64{}, false
		}
		if (e1[2]*e2[0]-e1[0]*e2[2])/(l1xz*l2xz) <= 1e-4 {
			return nil, [3]float64{}, false
		}
	}

	return merged, nAvg, true
}

// navCost is polygon p's cost per metre: its area's, or 1 on a mesh built without areas.
func navCost(p *NavPoly) float64 {
	if p.Cost > 0 {
		return p.Cost
	}
	return 1
}

// FindPath runs a deterministic A* search over the NavMeshData polygon graph between start and goal. A step between two polygons' centroids costs its length times the mean of their area costs, and the heuristic, the straight distance times the cheapest cost, stays admissible.
func (nm *NavMeshData) FindPath(start, goal [3]float64) NavPath {
	if nm == nil || len(nm.Polys) == 0 {
		return NavPath{Found: false}
	}
	startPoly, startSnap := nm.locatePoly(start)
	goalPoly, goalSnap := nm.locatePoly(goal)
	if startPoly < 0 || goalPoly < 0 {
		return NavPath{Found: false}
	}
	if startPoly == goalPoly {
		return NavPath{
			Found:     true,
			PolyIDs:   []int{startPoly},
			Waypoints: [][3]float64{startSnap, goalSnap},
			Length:    qLen3(qSub3(goalSnap, startSnap)),
		}
	}

	n := len(nm.Polys)
	gScore := make([]float64, n)
	cameFrom := make([]int, n)
	closed := make([]bool, n)
	for i := range n {
		gScore[i] = math.Inf(1)
		cameFrom[i] = -1
	}

	minCost := 1.0
	if len(nm.Areas) > 0 {
		minCost = math.Inf(1)
		for i := range nm.Polys {
			minCost = math.Min(minCost, navCost(&nm.Polys[i]))
		}
	}
	gScore[startPoly] = 0
	open := &navAStarHeap{{
		poly: startPoly,
		g:    0,
		f:    qLen3(qSub3(nm.Polys[startPoly].Centroid, goalSnap)) * minCost,
	}}
	heap.Init(open)

	found := false
	for open.Len() > 0 {
		cur := heap.Pop(open).(navAStarItem)
		if closed[cur.poly] {
			continue
		}
		if cur.poly == goalPoly {
			found = true
			break
		}
		closed[cur.poly] = true
		pCur := &nm.Polys[cur.poly]
		for _, nb := range pCur.Neighbors {
			if closed[nb] {
				continue
			}
			stepCost := qLen3(qSub3(nm.Polys[nb].Centroid, pCur.Centroid)) * (0.5 * (navCost(pCur) + navCost(&nm.Polys[nb])))
			tentative := cur.g + stepCost
			if tentative+1e-9 < gScore[nb] {
				gScore[nb] = tentative
				cameFrom[nb] = cur.poly
				h := qLen3(qSub3(nm.Polys[nb].Centroid, goalSnap)) * minCost
				heap.Push(open, navAStarItem{poly: nb, g: tentative, f: tentative + h})
			}
		}
	}

	if !found {
		return NavPath{Found: false}
	}

	var polyIDs []int
	for cur := goalPoly; cur >= 0; cur = cameFrom[cur] {
		polyIDs = append(polyIDs, cur)
	}
	slices.Reverse(polyIDs)

	waypoints := make([][3]float64, 0, len(polyIDs)+1)
	waypoints = append(waypoints, startSnap)
	for i := 0; i < len(polyIDs)-1; i++ {
		if mid, ok := nm.sharedEdgeMidpoint(polyIDs[i], polyIDs[i+1]); ok {
			waypoints = append(waypoints, mid)
		} else if mid, _, ok := nm.navPortal(polyIDs[i], polyIDs[i+1], navPortalTol); ok && nm.AgentRadius > 0 {
			// Eroded neighbours rarely keep their shared edge's exact ends; the span they still share is the portal.
			waypoints = append(waypoints, mid)
		} else {
			cA := nm.Polys[polyIDs[i]].Centroid
			cB := nm.Polys[polyIDs[i+1]].Centroid
			waypoints = append(waypoints, [3]float64{
				0.5 * (cA[0] + cB[0]),
				0.5 * (cA[1] + cB[1]),
				0.5 * (cA[2] + cB[2]),
			})
		}
	}
	waypoints = append(waypoints, goalSnap)

	length := 0.0
	for i := 1; i < len(waypoints); i++ {
		length += qLen3(qSub3(waypoints[i], waypoints[i-1]))
	}
	return NavPath{
		Found:     true,
		PolyIDs:   polyIDs,
		Waypoints: waypoints,
		Length:    length,
	}
}

func (nm *NavMeshData) sharedEdgeMidpoint(a, b int) ([3]float64, bool) {
	va := nm.Polys[a].Vertices
	vb := nm.Polys[b].Vertices
	for i := range va {
		eA := makeMeshEdge(va[i], va[(i+1)%len(va)])
		for j := range vb {
			eB := makeMeshEdge(vb[j], vb[(j+1)%len(vb)])
			if eA == eB {
				p0, p1 := nm.Vertices[eA.A], nm.Vertices[eA.B]
				return [3]float64{
					0.5 * (p0[0] + p1[0]),
					0.5 * (p0[1] + p1[1]),
					0.5 * (p0[2] + p1[2]),
				}, true
			}
		}
	}
	return [3]float64{}, false
}

// Locate returns the polygon under p (closest in Y), else the nearest polygon, and the point on it; -1 on an empty mesh.
func (nm *NavMeshData) Locate(p [3]float64) (int, [3]float64) {
	if nm == nil {
		return -1, p
	}
	return nm.locatePoly(p)
}

// locatePoly finds the polygon containing p in XZ with closest Y, falling back to the nearest polygon surface in 3D.
func (nm *NavMeshData) locatePoly(p [3]float64) (int, [3]float64) {
	bestContain := -1
	bestContainDY := math.Inf(1)
	var bestContainPt [3]float64

	bestAny := -1
	bestAnyDistSq := math.Inf(1)
	var bestAnyPt [3]float64

	for pi := range nm.Polys {
		poly := &nm.Polys[pi]
		if len(poly.Vertices) < 3 {
			continue
		}
		if nm.pointInPolyXZ(p, poly) {
			y := p[1]
			if math.Abs(poly.Normal[1]) > 1e-6 {
				// Plane equation: dot(x - centroid, normal) = 0
				y = poly.Centroid[1] - ((p[0]-poly.Centroid[0])*poly.Normal[0]+(p[2]-poly.Centroid[2])*poly.Normal[2])/poly.Normal[1]
			}
			dy := math.Abs(p[1] - y)
			if dy < bestContainDY {
				bestContainDY = dy
				bestContain = pi
				bestContainPt = [3]float64{p[0], y, p[2]}
			}
		}
		v0 := nm.Vertices[poly.Vertices[0]]
		for k := 1; k+1 < len(poly.Vertices); k++ {
			q, _, _ := closestPointOnTri(p, v0, nm.Vertices[poly.Vertices[k]], nm.Vertices[poly.Vertices[k+1]])
			d := qSub3(p, q)
			dSq := qDot3(d, d)
			if dSq < bestAnyDistSq {
				bestAnyDistSq = dSq
				bestAny = pi
				bestAnyPt = q
			}
		}
	}
	if bestContain >= 0 {
		return bestContain, bestContainPt
	}
	return bestAny, bestAnyPt
}

func (nm *NavMeshData) pointInPolyXZ(p [3]float64, poly *NavPoly) bool {
	vs := poly.Vertices
	n := len(vs)
	for i := range n {
		a := nm.Vertices[vs[i]]
		b := nm.Vertices[vs[(i+1)%n]]
		ex, ez := b[0]-a[0], b[2]-a[2]
		px, pz := p[0]-a[0], p[2]-a[2]
		// CCW from +Y: cross(edge, toPoint).y = ez*px - ex*pz >= 0
		if ez*px-ex*pz < -1e-6 {
			return false
		}
	}
	return true
}

type navAStarItem struct {
	poly int
	g    float64
	f    float64
}

type navAStarHeap []navAStarItem

func (h navAStarHeap) Len() int { return len(h) }
func (h navAStarHeap) Less(i, j int) bool {
	if math.Abs(h[i].f-h[j].f) > 1e-9 {
		return h[i].f < h[j].f
	}
	if math.Abs(h[i].g-h[j].g) > 1e-9 {
		return h[i].g < h[j].g
	}
	return h[i].poly < h[j].poly
}
func (h navAStarHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *navAStarHeap) Push(x any)   { *h = append(*h, x.(navAStarItem)) }
func (h *navAStarHeap) Pop() any {
	old := *h
	n := len(old)
	item := old[n-1]
	*h = old[:n-1]
	return item
}

// navRegionPalette holds distinct translucent cyan/teal sRGB colors tinted per connected region.
var navRegionPalette = [][3]float64{
	{0.00, 0.85, 1.00}, // bright cyan
	{0.00, 0.95, 0.72}, // aqua mint
	{0.22, 0.72, 1.00}, // sky cyan
	{0.00, 0.75, 0.65}, // teal
	{0.40, 0.92, 1.00}, // ice cyan
	{0.15, 0.88, 0.88}, // turquoise
}

// navAreaPalette tints the areas of a mesh built with areas by name; other areas take navRegionPalette in table order.
var navAreaPalette = map[string][3]float64{
	"walk":   {0.00, 0.85, 1.00},
	"road":   {1.00, 0.80, 0.10},
	"rough":  {0.70, 0.45, 0.20},
	"water":  {0.10, 0.30, 1.00},
	"hazard": {1.00, 0.15, 0.10},
}

// BuildNavMeshScene builds a visual Scene from nm with polygons lifted along +Y by lift metres and tinted translucent cyan per region, or per area on a mesh built with areas.
func BuildNavMeshScene(nm *NavMeshData, lift float64) (*Scene, error) {
	if nm == nil {
		return nil, errors.New("scene: nil navmesh")
	}
	if len(nm.Polys) == 0 {
		return nil, errors.New("scene: navmesh has no walkable polygons to export")
	}

	// Group polygons by region ID, or by area.
	regionPolys := make([][]int, len(nm.Regions))
	if len(nm.Areas) > 0 {
		regionPolys = make([][]int, len(nm.Areas))
	}
	for pi, p := range nm.Polys {
		g := p.RegionID
		if len(nm.Areas) > 0 {
			g = slices.IndexFunc(nm.Areas, func(a NavArea) bool { return a.Name == p.AreaType })
		}
		if g >= 0 && g < len(regionPolys) {
			regionPolys[g] = append(regionPolys[g], pi)
		}
	}

	parts := make([]scenemodel.Part, 0, len(nm.Regions))
	matNames := make(map[uint32]string, len(nm.Regions))
	for rid, pIndices := range regionPolys {
		if len(pIndices) == 0 {
			continue
		}
		var positions []math3d.Vec3
		var normals []math3d.Vec3
		var indices []uint32

		for _, pi := range pIndices {
			poly := &nm.Polys[pi]
			if len(poly.Vertices) < 3 {
				continue
			}
			base := uint32(len(positions))
			nrm := math3d.Vec3{
				X: float32(poly.Normal[0]),
				Y: float32(poly.Normal[1]),
				Z: float32(poly.Normal[2]),
			}
			for _, vi := range poly.Vertices {
				v := nm.Vertices[vi]
				positions = append(positions, math3d.Vec3{
					X: float32(v[0]),
					Y: float32(v[1] + lift),
					Z: float32(v[2]),
				})
				normals = append(normals, nrm)
			}
			// Fan-triangulate the convex polygon.
			for k := 1; k+1 < len(poly.Vertices); k++ {
				indices = append(indices, base, base+uint32(k), base+uint32(k+1))
			}
		}
		if len(indices) == 0 {
			continue
		}

		c := navRegionPalette[rid%len(navRegionPalette)]
		matID := uint32(len(parts) + 1)
		matName := fmt.Sprintf("navmesh_region_%d", rid)
		if len(nm.Areas) > 0 {
			matName = "navmesh_area_" + nm.Areas[rid].Name
			if ac, ok := navAreaPalette[nm.Areas[rid].Name]; ok {
				c = ac
			}
		}
		matNames[matID] = matName
		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: positions,
				Normals:   normals,
				Indices:   indices,
			},
			MeshID:     matID,
			MaterialID: matID,
			Material: scenemodel.Material{
				Name: matName,
				BaseColor: math3d.Vec4{
					X: float32(srgbToLinear(c[0])),
					Y: float32(srgbToLinear(c[1])),
					Z: float32(srgbToLinear(c[2])),
					W: 0.55,
				},
				Roughness:   0.8,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		})
	}

	root := scene3d.NewNode("main")
	navNode := scene3d.NewNode("navmesh")
	if err := root.AddChild(navNode); err != nil {
		return nil, err
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"navmesh": navNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   navNode,
			Object: "navmesh",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}
	return &Scene{
		Path:          "navmesh.glb",
		Built:         built,
		MaterialNames: matNames,
	}, nil
}

// EncodeNavMeshGLB encodes nm as a visual translucent-cyan .glb lifted along +Y by lift metres.
func EncodeNavMeshGLB(nm *NavMeshData, lift float64) ([]byte, error) {
	sc, err := BuildNavMeshScene(nm, lift)
	if err != nil {
		return nil, err
	}
	return EncodeGLBFull(sc.Built, nil)
}
