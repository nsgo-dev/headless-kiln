package scenescatter

import (
	"container/heap"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/ground"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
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
	// MinY and MaxY, when set, leave out the walkable triangles whose centroid lies below MinY or above MaxY metres, such as to keep one floor of a building; the triangles left out still block headroom.
	MinY, MaxY *float64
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

// NavAreaTags assigns BuildNavMeshAreas' input triangles their areas: Tri[i] indexes Areas, or is NavAreaUnwalkable. Ground, when not nil, says which of them are liquids, whose bed is no floor either below wading depth.
type NavAreaTags struct {
	Areas  []NavArea
	Tri    []int
	Ground []ground.Kind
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
	ID        int            `json:"id"`
	PolyCount int            `json:"polyCount"`
	Area      float64        `json:"area"`
	Centroid  [3]float64     `json:"centroid"`
	Bounds    scenecore4.Box `json:"bounds"`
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
	// AreaExcluded counts walkable-slope triangles left out as unwalkable areas or as the bed of a liquid.
	AreaExcluded int `json:"areaExcluded,omitempty"`
	// HeightExcluded counts walkable-slope triangles left out by NavMeshOptions.MinY and MaxY.
	HeightExcluded int `json:"heightExcluded,omitempty"`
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
	// Excluded holds the convex outlines of the walkable-slope surfaces left out as unwalkable areas or as the bed of a liquid, for engines that bake their own mesh and need to block them.
	Excluded [][][3]float64 `json:"excluded,omitempty"`
}

// NavPath is the result of an A* pathfinding query over a NavMeshData polygon graph.
type NavPath struct {
	Found     bool         `json:"found"`
	PolyIDs   []int        `json:"polyIds,omitempty"`
	Waypoints [][3]float64 `json:"waypoints,omitempty"`
	Length    float64      `json:"length"`
}

func NormalizeNavMeshOptions(opts NavMeshOptions) (NavMeshOptions, error) {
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
	for _, y := range []*float64{opts.MinY, opts.MaxY} {
		if y != nil && (math.IsNaN(*y) || math.IsInf(*y, 0)) {
			return opts, fmt.Errorf("navmesh: height band bounds must be finite, got %v", *y)
		}
	}
	if opts.MinY != nil && opts.MaxY != nil && *opts.MinY > *opts.MaxY {
		return opts, fmt.Errorf("navmesh: min y %v must not exceed max y %v", *opts.MinY, *opts.MaxY)
	}
	return opts, nil
}

// tryMergeConvexPolys attempts to merge two consistently oriented polygons sharing edge eA in A and eB in B, returning the merged vertex loop and average normal when the result is strictly convex in XZ and 3D and planar within tolerance.
func TryMergeConvexPolys(vertsA []int, eA int, normA [3]float64, areaA float64, vertsB []int, eB int, normB [3]float64, areaB float64, pos [][3]float64) ([]int, [3]float64, bool) {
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
	nLen := scenecore2.QLen3(nSum)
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

		if math.Abs(scenecore2.QDot3(scenecore2.QSub3(pCurr, cent), nAvg)) > 1e-2 {
			return nil, [3]float64{}, false
		}

		e1 := scenecore2.QSub3(pCurr, pPrev)
		e2 := scenecore2.QSub3(pNext, pCurr)
		l1, l2 := scenecore2.QLen3(e1), scenecore2.QLen3(e2)
		if l1 <= 1e-9 || l2 <= 1e-9 {
			return nil, [3]float64{}, false
		}
		cr := scenecore2.QCross3(e1, e2)
		if scenecore2.QDot3(cr, nAvg)/(l1*l2) <= 1e-4 {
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
			Length:    scenecore2.QLen3(scenecore2.QSub3(goalSnap, startSnap)),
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
		f:    scenecore2.QLen3(scenecore2.QSub3(nm.Polys[startPoly].Centroid, goalSnap)) * minCost,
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
			stepCost := scenecore2.QLen3(scenecore2.QSub3(nm.Polys[nb].Centroid, pCur.Centroid)) * (0.5 * (navCost(pCur) + navCost(&nm.Polys[nb])))
			tentative := cur.g + stepCost
			if tentative+1e-9 < gScore[nb] {
				gScore[nb] = tentative
				cameFrom[nb] = cur.poly
				h := scenecore2.QLen3(scenecore2.QSub3(nm.Polys[nb].Centroid, goalSnap)) * minCost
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
		length += scenecore2.QLen3(scenecore2.QSub3(waypoints[i], waypoints[i-1]))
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
		eA := scenecore5.MakeMeshEdge(va[i], va[(i+1)%len(va)])
		for j := range vb {
			eB := scenecore5.MakeMeshEdge(vb[j], vb[(j+1)%len(vb)])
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
			q, _, _ := scenecore4.ClosestPointOnTri(p, v0, nm.Vertices[poly.Vertices[k]], nm.Vertices[poly.Vertices[k+1]])
			d := scenecore2.QSub3(p, q)
			dSq := scenecore2.QDot3(d, d)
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

func (h *navAStarHeap) Push(x any) { *h = append(*h, x.(navAStarItem)) }

func (h *navAStarHeap) Pop() any {
	old := *h
	n := len(old)
	item := old[n-1]
	*h = old[:n-1]
	return item
}

// navRegionPalette holds distinct translucent cyan/teal sRGB colors tinted per connected region.
var NavRegionPalette = [][3]float64{
	{0.00, 0.85, 1.00}, // bright cyan
	{0.00, 0.95, 0.72}, // aqua mint
	{0.22, 0.72, 1.00}, // sky cyan
	{0.00, 0.75, 0.65}, // teal
	{0.40, 0.92, 1.00}, // ice cyan
	{0.15, 0.88, 0.88}, // turquoise
}

// navAreaPalette tints the areas of a mesh built with areas by name; other areas take navRegionPalette in table order.
var NavAreaPalette = map[string][3]float64{
	"walk":   {0.00, 0.85, 1.00},
	"road":   {1.00, 0.80, 0.10},
	"rough":  {0.70, 0.45, 0.20},
	"water":  {0.10, 0.30, 1.00},
	"hazard": {1.00, 0.15, 0.10},
}
