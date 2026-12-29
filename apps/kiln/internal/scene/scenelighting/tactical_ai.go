package scenelighting

import (
	"cmp"
	"container/heap"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/ground"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/raised"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultTacticalCellSize is the default XZ grid cell size in metres for walkable floor sampling.
	DefaultTacticalCellSize = 0.5
	// DefaultTacticalMaxSlopeDeg is the default maximum walkable slope angle from +Y in degrees.
	DefaultTacticalMaxSlopeDeg = 45.0
	// DefaultTacticalAgentHeight is the default vertical headroom clearance in metres.
	DefaultTacticalAgentHeight = 1.8
	// DefaultTacticalMaxStep is the default maximum vertical step height between adjacent walkable cells in metres.
	DefaultTacticalMaxStep = 0.4
	// DefaultTacticalWaypointSpacing is the default target spacing between patrol graph waypoints in metres.
	DefaultTacticalWaypointSpacing = 3.0

	// LowCoverMinHeight is the minimum obstacle height in metres for crouch-behind low cover.
	LowCoverMinHeight = 0.7
	// LowCoverMaxHeight is the maximum obstacle height in metres for low cover; taller obstacles are high cover.
	LowCoverMaxHeight = 1.35

	maxTacticalGridColumns   = 4_000_000
	vantageMinElevationAdv   = 1.4
	vantageMinVisiblePercent = 15.0
	maxVantageSampleTargets  = 240

	// tacticalAgentRadius is the smallest clearance a walkable region detached from the main floor needs to hold an agent; narrower ones, such as pillar tops, are dropped.
	tacticalAgentRadius = 0.45
)

// TacticalAIOptions configures walkable surface rasterization and tactical AI feature extraction.
type TacticalAIOptions struct {
	CellSize        float64
	MaxSlopeDeg     float64
	AgentHeight     float64
	MaxStep         float64
	WaypointSpacing float64
}

// DefaultTacticalAIOptions returns the default settings for AnalyzeTacticalAI.
func DefaultTacticalAIOptions() TacticalAIOptions {
	return TacticalAIOptions{
		CellSize:        DefaultTacticalCellSize,
		MaxSlopeDeg:     DefaultTacticalMaxSlopeDeg,
		AgentHeight:     DefaultTacticalAgentHeight,
		MaxStep:         DefaultTacticalMaxStep,
		WaypointSpacing: DefaultTacticalWaypointSpacing,
	}
}

// CoverType classifies a cover position as waist-high (shoot-over) or full-height (peek-around).
type CoverType string

const (
	// CoverTypeLow is waist-high cover (0.7m..1.35m) suitable for crouching behind and shooting over.
	CoverTypeLow CoverType = "low-cover"
	// CoverTypeHigh is full-height cover (>1.35m) suitable for standing behind and peeking around corners.
	CoverTypeHigh CoverType = "high-cover"
)

// CoverPoint describes a walkable position adjacent to solid obstacle geometry providing tactical cover.
type CoverPoint struct {
	ID          int        `json:"id"`
	Type        CoverType  `json:"type"`
	Position    [3]float64 `json:"position"`
	CoverNormal [3]float64 `json:"coverNormal"`
	Height      float64    `json:"height"`
	PeekLeft    bool       `json:"peekLeft"`
	PeekRight   bool       `json:"peekRight"`
}

// VantagePoint describes an elevated walkable position with wide unobstructed sightlines over lower areas.
type VantagePoint struct {
	ID                     int        `json:"id"`
	Position               [3]float64 `json:"position"`
	ElevationAdvantage     float64    `json:"elevationAdvantage"`
	VisibleWalkablePercent float64    `json:"visibleWalkablePercent"`
	SightlineCount         int        `json:"sightlineCount"`
}

// ChokePoint describes a narrow corridor bottleneck or doorway pinch-point between wider walkable regions.
type ChokePoint struct {
	ID        int        `json:"id"`
	Position  [3]float64 `json:"position"`
	Direction [3]float64 `json:"direction"`
	Width     float64    `json:"width"`
	Clearance float64    `json:"clearance"`
}

// PatrolWaypoint is a node in the sparse tactical patrol navigation graph.
type PatrolWaypoint struct {
	ID        int        `json:"id"`
	Position  [3]float64 `json:"position"`
	RegionID  int        `json:"regionId"`
	Clearance float64    `json:"clearance"`
	Neighbors []int      `json:"neighbors"`
}

// PatrolEdge is an undirected line-of-sight navigable connection between two patrol waypoints.
type PatrolEdge struct {
	From   int     `json:"from"`
	To     int     `json:"to"`
	Length float64 `json:"length"`
}

// PatrolRoute is a guard patrol loop (closed cycle) or linear route through the waypoint graph.
type PatrolRoute struct {
	ID          int     `json:"id"`
	RegionID    int     `json:"regionId"`
	Waypoints   []int   `json:"waypoints"`
	Closed      bool    `json:"closed"`
	TotalLength float64 `json:"totalLength"`
}

// TacticalAIStats reports grid rasterization and tactical feature counts.
type TacticalAIStats struct {
	InputTriangles   int     `json:"inputTriangles"`
	WalkableCells    int     `json:"walkableCells"`
	WalkableArea     float64 `json:"walkableArea"`
	WalkableRegions  int     `json:"walkableRegions"`
	LowCoverCount    int     `json:"lowCoverCount"`
	HighCoverCount   int     `json:"highCoverCount"`
	VantageCount     int     `json:"vantageCount"`
	ChokeCount       int     `json:"chokeCount"`
	WaypointCount    int     `json:"waypointCount"`
	PatrolEdgeCount  int     `json:"patrolEdgeCount"`
	PatrolRouteCount int     `json:"patrolRouteCount"`
	ClosedLoopCount  int     `json:"closedLoopCount"`
}

// TacticalAIData is the complete engine-ready tactical AI analysis manifest.
type TacticalAIData struct {
	CellSize        float64          `json:"cellSize"`
	MaxSlopeDeg     float64          `json:"maxSlopeDeg"`
	AgentHeight     float64          `json:"agentHeight"`
	WaypointSpacing float64          `json:"waypointSpacing"`
	Bounds          scenecore4.Box   `json:"bounds"`
	CoverPoints     []CoverPoint     `json:"coverPoints"`
	VantagePoints   []VantagePoint   `json:"vantagePoints"`
	ChokePoints     []ChokePoint     `json:"chokePoints"`
	Waypoints       []PatrolWaypoint `json:"waypoints"`
	PatrolEdges     []PatrolEdge     `json:"patrolEdges"`
	PatrolRoutes    []PatrolRoute    `json:"patrolRoutes"`
	Stats           TacticalAIStats  `json:"stats"`
}

func normalizeTacticalAIOptions(opts TacticalAIOptions) (TacticalAIOptions, error) {
	if opts == (TacticalAIOptions{}) {
		return DefaultTacticalAIOptions(), nil
	}
	if opts.CellSize == 0 {
		opts.CellSize = DefaultTacticalCellSize
	}
	if opts.MaxStep == 0 {
		opts.MaxStep = DefaultTacticalMaxStep
	}
	if opts.WaypointSpacing == 0 {
		opts.WaypointSpacing = DefaultTacticalWaypointSpacing
	}
	if math.IsNaN(opts.CellSize) || math.IsInf(opts.CellSize, 0) || opts.CellSize <= 0 {
		return opts, fmt.Errorf("patrol: cell-size must be positive and finite, got %v", opts.CellSize)
	}
	if math.IsNaN(opts.MaxSlopeDeg) || math.IsInf(opts.MaxSlopeDeg, 0) || opts.MaxSlopeDeg < 0 || opts.MaxSlopeDeg >= 90 {
		return opts, fmt.Errorf("patrol: max-slope must be in [0, 90), got %v", opts.MaxSlopeDeg)
	}
	if math.IsNaN(opts.AgentHeight) || math.IsInf(opts.AgentHeight, 0) || opts.AgentHeight < 0 {
		return opts, fmt.Errorf("patrol: agent-height must be >= 0, got %v", opts.AgentHeight)
	}
	if math.IsNaN(opts.MaxStep) || math.IsInf(opts.MaxStep, 0) || opts.MaxStep < 0 {
		return opts, fmt.Errorf("patrol: max-step must be >= 0, got %v", opts.MaxStep)
	}
	if math.IsNaN(opts.WaypointSpacing) || math.IsInf(opts.WaypointSpacing, 0) || opts.WaypointSpacing <= 0 {
		return opts, fmt.Errorf("patrol: waypoint-spacing must be positive and finite, got %v", opts.WaypointSpacing)
	}
	return opts, nil
}

// AnalyzeTacticalAI runs deterministic walkable floor sampling and tactical AI analysis
// (cover points, vantage points, choke points and patrol waypoint loops) on all visible
// world-space geometry in sc.
func AnalyzeTacticalAI(sc *sceneclothedit1.Scene, opts TacticalAIOptions) (*TacticalAIData, error) {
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
	return AnalyzeTacticalAITriangles(tris, opts)
}

type tacticalCell struct {
	id        int
	ix, iz    int
	pos       [3]float64
	normal    [3]float64
	regionID  int
	clearance float64
	// Cardinal neighbor cell IDs in order: 0=+X, 1=-X, 2=+Z, 3=-Z; -1 if none/blocked.
	nbr [4]int
}

var cardinalDirs2D = [4][2]int{
	{1, 0},  // +X
	{-1, 0}, // -X
	{0, 1},  // +Z
	{0, -1}, // -Z
}

// AnalyzeTacticalAITriangles runs deterministic tactical AI analysis on raw world-space triangles.
func AnalyzeTacticalAITriangles(inputTris [][3][3]float64, opts TacticalAIOptions) (*TacticalAIData, error) {
	return AnalyzeTacticalAIGround(inputTris, nil, opts)
}

// AnalyzeTacticalAIGround is AnalyzeTacticalAITriangles with what each triangle is to someone walking on it: only solid ones are floor, and not where a liquid stands too deep above them. Nil kinds are all solid.
func AnalyzeTacticalAIGround(inputTris [][3][3]float64, kinds []ground.Kind, opts TacticalAIOptions) (*TacticalAIData, error) {
	cfg, err := normalizeTacticalAIOptions(opts)
	if err != nil {
		return nil, err
	}
	if kinds != nil && len(kinds) != len(inputTris) {
		return nil, fmt.Errorf("patrol: %d ground kinds for %d triangles", len(kinds), len(inputTris))
	}

	out := &TacticalAIData{
		CellSize:        cfg.CellSize,
		MaxSlopeDeg:     cfg.MaxSlopeDeg,
		AgentHeight:     cfg.AgentHeight,
		WaypointSpacing: cfg.WaypointSpacing,
		CoverPoints:     make([]CoverPoint, 0),
		VantagePoints:   make([]VantagePoint, 0),
		ChokePoints:     make([]ChokePoint, 0),
		Waypoints:       make([]PatrolWaypoint, 0),
		PatrolEdges:     make([]PatrolEdge, 0),
		PatrolRoutes:    make([]PatrolRoute, 0),
		Stats:           TacticalAIStats{InputTriangles: len(inputTris)},
	}
	if len(inputTris) == 0 {
		return out, nil
	}

	validTris := make([][3][3]float64, 0, len(inputTris))
	triNormals := make([][3]float64, 0, len(inputTris))
	var liquidTris [][3][3]float64
	var triKinds, liquidKinds []ground.Kind
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i, t := range inputTris {
		e1 := scenecore3.Sub3(t[1], t[0])
		e2 := scenecore3.Sub3(t[2], t[0])
		cr := scenecore3.Cross3(e1, e2)
		nLen := math.Sqrt(scenecore3.Dot3(cr, cr))
		if nLen <= 1e-10 {
			continue
		}
		if kinds != nil && kinds[i].Liquid() {
			liquidTris = append(liquidTris, t)
			liquidKinds = append(liquidKinds, kinds[i])
		} else {
			validTris = append(validTris, t)
			triNormals = append(triNormals, [3]float64{cr[0] / nLen, cr[1] / nLen, cr[2] / nLen})
			if kinds != nil {
				triKinds = append(triKinds, kinds[i])
			}
		}
		for _, v := range t {
			for a := range 3 {
				if v[a] < bMin[a] {
					bMin[a] = v[a]
				}
				if v[a] > bMax[a] {
					bMax[a] = v[a]
				}
			}
		}
	}
	if len(validTris) == 0 {
		return out, nil
	}
	out.Bounds = scenecore4.Box{Min: scenecore2.Vec(bMin), Max: scenecore2.Vec(bMax)}

	cs := cfg.CellSize
	nx := max(1, int(math.Ceil((bMax[0]-bMin[0])/cs)))
	nz := max(1, int(math.Ceil((bMax[2]-bMin[2])/cs)))
	if int64(nx)*int64(nz) > maxTacticalGridColumns {
		return nil, fmt.Errorf("patrol: XZ grid %dx%d exceeds limit %d; increase -cell-size", nx, nz, maxTacticalGridColumns)
	}

	bvh := scenecore8.NewSurfaceBVH(validTris)
	liquids := ground.NewLiquids(validTris, liquidTris, liquidKinds)
	cosMaxSlope := math.Cos(cfg.MaxSlopeDeg * math.Pi / 180.0)

	// 1. Sample walkable floor cells across all vertical layers per XZ column.
	colCells := make([][]int, nx*nz)
	solid := make([]bool, nx*nz)
	cells := make([]tacticalCell, 0, nx*nz)

	type colHit struct {
		y  float64
		ti int32
	}
	var hits []colHit
	rayStartY := bMax[1] + 1.0
	raySpan := (bMax[1] - bMin[1]) + 2.0
	downDir := [3]float64{0, -1, 0}
	xzSpan := (bMax[0] - bMin[0]) + (bMax[2] - bMin[2]) + 1.0

	for iz := range nz {
		cz := bMin[2] + (float64(iz)+0.5)*cs
		for ix := range nx {
			cx := bMin[0] + (float64(ix)+0.5)*cs
			hits = hits[:0]
			origin := [3]float64{cx, rayStartY, cz}
			bvh.Walk(origin, downDir, 0, raySpan, func(ti int32) bool {
				if t, ok := scenecore6.RayTri(origin, downDir, &bvh.Tris[ti]); ok && t >= 0 && t <= raySpan {
					hits = append(hits, colHit{y: rayStartY - t, ti: ti})
				}
				return true
			})
			if len(hits) == 0 {
				continue
			}
			slices.SortFunc(hits, func(a, b colHit) int {
				if math.Abs(a.y-b.y) > 1e-6 {
					return cmp.Compare(a.y, b.y)
				}
				return cmp.Compare(a.ti, b.ti)
			})
			// Deduplicate coplanar hits within 1mm, keeping the most upward-facing normal.
			merged := hits[:0]
			for _, h := range hits {
				if len(merged) > 0 && math.Abs(h.y-merged[len(merged)-1].y) <= 1e-3 {
					if triNormals[h.ti][1] > triNormals[merged[len(merged)-1].ti][1] {
						merged[len(merged)-1] = h
					}
					continue
				}
				merged = append(merged, h)
			}
			hits = merged

			colIdx := iz*nx + ix
			solid[colIdx] = true
			for i, h := range hits {
				n := triNormals[h.ti]
				if n[1] <= 0 || n[1] < cosMaxSlope-1e-6 || triKinds != nil && triKinds[h.ti] != ground.Solid {
					continue
				}
				if liquids.Flooded(int(h.ti), [3]float64{cx, h.y, cz}) {
					// A liquid's bed is as good as void, not a slope too steep to walk.
					solid[colIdx] = false
					continue
				}
				// Headroom clearance check: no geometry above within AgentHeight.
				if cfg.AgentHeight > 0 {
					blocked := false
					for j := i + 1; j < len(hits); j++ {
						dy := hits[j].y - h.y
						if dy > 0.05 && dy < cfg.AgentHeight-0.02 {
							blocked = true
							break
						}
						if dy >= cfg.AgentHeight-0.02 {
							break
						}
					}
					if blocked {
						continue
					}
				}
				// A floor under a solid taller than the agent (a wall or pillar standing on it) passes the headroom check, because the solid's bottom is coplanar with the floor and its top is out of reach; reject it when the face above is the solid's top seen from inside.
				if i+1 < len(hits) && triNormals[hits[i+1].ti][1] > 0 && tacticalInsideSolid(bvh, triNormals, [3]float64{cx, h.y + 0.1, cz}, xzSpan) {
					continue
				}
				cid := len(cells)
				cells = append(cells, tacticalCell{
					id:       cid,
					ix:       ix,
					iz:       iz,
					pos:      [3]float64{cx, h.y, cz},
					normal:   n,
					regionID: -1,
					nbr:      [4]int{-1, -1, -1, -1},
				})
				colCells[colIdx] = append(colCells[colIdx], cid)
			}
		}
	}

	if len(cells) == 0 {
		return out, nil
	}

	// 2. Connect 4-adjacent walkable cells respecting MaxStep and horizontal wall obstruction.
	waistOffset := 0.45
	headOffset := math.Min(1.35, math.Max(0.6, cfg.AgentHeight-0.3))
	if cfg.AgentHeight <= 0 {
		headOffset = 1.35
	}
	for i := range cells {
		c := &cells[i]
		for di, d := range cardinalDirs2D {
			nix, niz := c.ix+d[0], c.iz+d[1]
			if nix < 0 || nix >= nx || niz < 0 || niz >= nz {
				continue
			}
			cands := colCells[niz*nx+nix]
			if len(cands) == 0 {
				continue
			}
			bestID := -1
			bestDY := cfg.MaxStep + 1e-4
			for _, nid := range cands {
				dy := math.Abs(cells[nid].pos[1] - c.pos[1])
				if dy <= bestDY {
					bestDY = dy
					bestID = nid
				}
			}
			if bestID < 0 {
				continue
			}
			nb := &cells[bestID]
			// Check horizontal wall obstruction between cell centers at waist and chest height.
			yBase := math.Max(c.pos[1], nb.pos[1])
			dir := [3]float64{float64(d[0]), 0, float64(d[1])}
			oWaist := [3]float64{c.pos[0], yBase + waistOffset, c.pos[2]}
			if bvh.AnyHit(oWaist, dir, 1e-4, cs-1e-4, -1) {
				continue
			}
			oHead := [3]float64{c.pos[0], yBase + headOffset, c.pos[2]}
			if bvh.AnyHit(oHead, dir, 1e-4, cs-1e-4, -1) {
				continue
			}
			c.nbr[di] = bestID
		}
	}
	// Ensure symmetry of neighbor links.
	oppDir := [4]int{1, 0, 3, 2}
	for i := range cells {
		for di := range 4 {
			nid := cells[i].nbr[di]
			if nid >= 0 && cells[nid].nbr[oppDir[di]] != i {
				cells[i].nbr[di] = -1
			}
		}
	}

	// 3. Connected walkable regions via deterministic BFS.
	regionSizes := assignTacticalRegions(cells)

	// 4. Obstacle clearance distance transform via multi-source Dijkstra.
	computeCellClearance(cells, cs)
	var liquidLevel func(ix, iz int) (float64, bool)
	if liquids != nil {
		liquidLevel = func(ix, iz int) (float64, bool) {
			return liquids.Level(bMin[0]+(float64(ix)+0.5)*cs, bMin[2]+(float64(iz)+0.5)*cs)
		}
	}
	raisedRegions, platforms := findRaisedRegions(cells, len(regionSizes), raised.Step(cfg.MaxStep, cfg.MaxSlopeDeg, cs), func(ix, iz int) bool {
		return ix >= 0 && ix < nx && iz >= 0 && iz < nz && solid[iz*nx+ix]
	}, liquidLevel)
	// The platforms out of reach stay for the vantage points alone.
	overlook, _, _ := dropNarrowDetachedRegions(slices.Clone(cells), nil, regionSizes, func(rid int) bool { return raisedRegions[rid] && !platforms[rid] })
	cells, colCells, regionSizes = dropNarrowDetachedRegions(cells, colCells, regionSizes, func(rid int) bool { return raisedRegions[rid] })

	// 5. Extract Cover Points (low-cover & high-cover).
	coverPoints := detectCoverPoints(cells, bvh, triNormals, bMax[1], cfg)

	// 6. Extract Vantage / High-Ground Points.
	vantagePoints := detectVantagePoints(overlook, bvh, cfg)

	// 7. Extract Choke Points (corridor bottlenecks / doorway pinch-points).
	chokePoints := detectChokePoints(cells, cs)

	// 8. Build sparse Patrol Waypoint Graph and extract Patrol Loops.
	waypoints, edges, routes := buildPatrolGraphAndRoutes(cells, colCells, nx, nz, bMin, regionSizes, chokePoints, bvh, cfg)

	out.CoverPoints = coverPoints
	out.VantagePoints = vantagePoints
	out.ChokePoints = chokePoints
	out.Waypoints = waypoints
	out.PatrolEdges = edges
	out.PatrolRoutes = routes

	lowCount, highCount := 0, 0
	for _, cp := range coverPoints {
		if cp.Type == CoverTypeLow {
			lowCount++
		} else {
			highCount++
		}
	}
	closedCount := 0
	for _, r := range routes {
		if r.Closed {
			closedCount++
		}
	}
	out.Stats = TacticalAIStats{
		InputTriangles:   len(inputTris),
		WalkableCells:    len(cells),
		WalkableArea:     roundTactical(float64(len(cells)) * cs * cs),
		WalkableRegions:  len(regionSizes),
		LowCoverCount:    lowCount,
		HighCoverCount:   highCount,
		VantageCount:     len(vantagePoints),
		ChokeCount:       len(chokePoints),
		WaypointCount:    len(waypoints),
		PatrolEdgeCount:  len(edges),
		PatrolRouteCount: len(routes),
		ClosedLoopCount:  closedCount,
	}
	return out, nil
}

func assignTacticalRegions(cells []tacticalCell) []int {
	type rawReg struct {
		members []int
		cent    [3]float64
	}
	var regs []rawReg
	queue := make([]int, 0, len(cells))
	for i := range cells {
		if cells[i].regionID >= 0 {
			continue
		}
		rid := len(regs)
		cells[i].regionID = rid
		queue = append(queue[:0], i)
		var rr rawReg
		for head := 0; head < len(queue); head++ {
			cur := queue[head]
			rr.members = append(rr.members, cur)
			for k := range 3 {
				rr.cent[k] += cells[cur].pos[k]
			}
			for _, nb := range cells[cur].nbr {
				if nb >= 0 && cells[nb].regionID < 0 {
					cells[nb].regionID = rid
					queue = append(queue, nb)
				}
			}
		}
		inv := 1.0 / float64(len(rr.members))
		for k := range 3 {
			rr.cent[k] *= inv
		}
		regs = append(regs, rr)
	}

	slices.SortFunc(regs, func(a, b rawReg) int {
		if len(a.members) != len(b.members) {
			return cmp.Compare(len(b.members), len(a.members)) // largest first
		}
		for k := range 3 {
			if math.Abs(a.cent[k]-b.cent[k]) > 1e-6 {
				return cmp.Compare(a.cent[k], b.cent[k])
			}
		}
		return cmp.Compare(a.members[0], b.members[0])
	})

	sizes := make([]int, len(regs))
	for rid, rr := range regs {
		sizes[rid] = len(rr.members)
		for _, cid := range rr.members {
			cells[cid].regionID = rid
		}
	}
	return sizes
}

// tacticalInsideSolid reports whether p is enclosed by a closed solid: the first face hit in every horizontal cardinal direction is seen from its back side.
func tacticalInsideSolid(bvh *scenecore7.SurfaceBVH, triNormals [][3]float64, p [3]float64, span float64) bool {
	for _, d := range cardinalDirs2D {
		dir := [3]float64{float64(d[0]), 0, float64(d[1])}
		_, ti, ok := rayClosestHit(bvh, p, dir, 1e-4, span)
		if !ok {
			return false
		}
		n := triNormals[ti]
		if n[0]*dir[0]+n[2]*dir[2] <= 1e-6 {
			return false
		}
	}
	return true
}

// findRaisedRegions reports the walkable regions that stand above the floor beside them with no step or slope up to them, such as the tops of walls and furniture, and which of those are platforms: no larger than the floor below, and not reaching around it as the solid walls of a level do. liquid gives the height of the liquid in a column, nil in a level without any. When no region would be left as floor, none is raised.
func findRaisedRegions(cells []tacticalCell, regions int, step float64, steep func(ix, iz int) bool, liquid func(ix, iz int) (float64, bool)) (isRaised, platform []bool) {
	isRaised, platform = make([]bool, regions), make([]bool, regions)
	grid := make([]raised.Cell, len(cells))
	bounds := make([][4]int, regions)
	for i := range bounds {
		bounds[i] = [4]int{math.MaxInt, math.MaxInt, math.MinInt, math.MinInt}
	}
	for i := range cells {
		c := &cells[i]
		grid[i] = raised.Cell{I: c.ix, J: c.iz, Y: c.pos[1], Surface: c.regionID}
		b := &bounds[c.regionID]
		*b = [4]int{min(b[0], c.ix), min(b[1], c.iz), max(b[2], c.ix), max(b[3], c.iz)}
	}
	surfaces := raised.FromCells(grid, regions, step, steep)
	if liquid != nil {
		surfaces.AddShores(grid, liquid)
	}
	under := surfaces.Under()
	// Regions are in order of size, so the first one that is not raised is the main floor.
	floor := slices.Index(under, 0)
	if floor < 0 {
		return isRaised, platform
	}
	for rid, n := range under {
		b, f := bounds[rid], bounds[floor]
		around := b[0] <= f[0] && b[1] <= f[1] && b[2] >= f[2] && b[3] >= f[3]
		isRaised[rid] = n > 0
		platform[rid] = n > 0 && surfaces.Area[rid] <= n && !around
	}
	return isRaised, platform
}

// dropNarrowDetachedRegions removes every walkable region drop reports, and of the others every one but the largest whose widest point cannot hold an agent of tacticalAgentRadius, such as the tops of walls and pillars, and renumbers the remaining cells and regions in their original order. drop must leave a region.
func dropNarrowDetachedRegions(cells []tacticalCell, colCells [][]int, regionSizes []int, drop func(rid int) bool) ([]tacticalCell, [][]int, []int) {
	maxClear := make([]float64, len(regionSizes))
	for i := range cells {
		maxClear[cells[i].regionID] = math.Max(maxClear[cells[i].regionID], cells[i].clearance)
	}
	regionMap := make([]int, len(regionSizes))
	keptSizes := make([]int, 0, len(regionSizes))
	for rid := range regionSizes {
		if drop(rid) || len(keptSizes) > 0 && maxClear[rid] < tacticalAgentRadius-1e-9 {
			regionMap[rid] = -1
			continue
		}
		regionMap[rid] = len(keptSizes)
		keptSizes = append(keptSizes, regionSizes[rid])
	}
	if len(keptSizes) == len(regionSizes) {
		return cells, colCells, regionSizes
	}
	idMap := make([]int, len(cells))
	kept := make([]tacticalCell, 0, len(cells))
	for i := range cells {
		if regionMap[cells[i].regionID] < 0 {
			idMap[i] = -1
			continue
		}
		idMap[i] = len(kept)
		kept = append(kept, cells[i])
	}
	for i := range kept {
		c := &kept[i]
		c.id = i
		c.regionID = regionMap[c.regionID]
		for k, nb := range c.nbr {
			if nb >= 0 {
				c.nbr[k] = idMap[nb]
			}
		}
	}
	for col, ids := range colCells {
		out := ids[:0]
		for _, id := range ids {
			if idMap[id] >= 0 {
				out = append(out, idMap[id])
			}
		}
		colCells[col] = out
	}
	return kept, colCells, keptSizes
}

type clearItem struct {
	id   int
	dist float64
}

type clearHeap []clearItem

func (h clearHeap) Len() int { return len(h) }

func (h clearHeap) Less(i, j int) bool {
	if math.Abs(h[i].dist-h[j].dist) > 1e-9 {
		return h[i].dist < h[j].dist
	}
	return h[i].id < h[j].id
}

func (h clearHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }

func (h *clearHeap) Push(x any) { *h = append(*h, x.(clearItem)) }

func (h *clearHeap) Pop() any {
	old := *h
	n := len(old)
	item := old[n-1]
	*h = old[:n-1]
	return item
}

func computeCellClearance(cells []tacticalCell, cs float64) {
	pq := make(clearHeap, 0, len(cells))
	for i := range cells {
		isBoundary := false
		for _, nb := range cells[i].nbr {
			if nb < 0 {
				isBoundary = true
				break
			}
		}
		if isBoundary {
			cells[i].clearance = 0.5 * cs
			pq = append(pq, clearItem{id: i, dist: 0.5 * cs})
		} else {
			cells[i].clearance = math.Inf(1)
		}
	}
	heap.Init(&pq)
	diagStep := cs * math.Sqrt2
	// Diagonal combinations of cardinal directions: (+X,+Z), (+X,-Z), (-X,+Z), (-X,-Z).
	diagPairs := [4][2]int{{0, 2}, {0, 3}, {1, 2}, {1, 3}}

	for pq.Len() > 0 {
		cur := heap.Pop(&pq).(clearItem)
		if cur.dist > cells[cur.id].clearance+1e-9 {
			continue
		}
		c := &cells[cur.id]
		for _, nb := range c.nbr {
			if nb < 0 {
				continue
			}
			nd := cur.dist + cs
			if nd < cells[nb].clearance-1e-9 {
				cells[nb].clearance = nd
				heap.Push(&pq, clearItem{id: nb, dist: nd})
			}
		}
		for _, dp := range diagPairs {
			n1, n2 := c.nbr[dp[0]], c.nbr[dp[1]]
			if n1 < 0 || n2 < 0 {
				continue
			}
			// Diagonal cell reachable through both cardinal neighbors.
			d1 := cells[n1].nbr[dp[1]]
			d2 := cells[n2].nbr[dp[0]]
			if d1 >= 0 && d1 == d2 {
				nd := cur.dist + diagStep
				if nd < cells[d1].clearance-1e-9 {
					cells[d1].clearance = nd
					heap.Push(&pq, clearItem{id: d1, dist: nd})
				}
			}
		}
	}
	for i := range cells {
		if math.IsInf(cells[i].clearance, 1) {
			cells[i].clearance = 0.5 * cs
		}
	}
}

func rayClosestHit(bvh *scenecore7.SurfaceBVH, o, d [3]float64, tmin, tmax float64) (float64, int32, bool) {
	bestT := tmax + 1.0
	bestTri := int32(-1)
	bvh.Walk(o, d, tmin, tmax, func(ti int32) bool {
		if t, ok := scenecore6.RayTri(o, d, &bvh.Tris[ti]); ok && t > tmin && t <= tmax {
			if t < bestT || (t == bestT && ti < bestTri) {
				bestT = t
				bestTri = ti
			}
		}
		return true
	})
	if bestTri < 0 {
		return 0, -1, false
	}
	return bestT, bestTri, true
}

func detectCoverPoints(
	cells []tacticalCell,
	bvh *scenecore7.SurfaceBVH,
	triNormals [][3]float64,
	worldMaxY float64,
	cfg TacticalAIOptions,
) []CoverPoint {
	cs := cfg.CellSize
	probeMax := cs * 1.25
	peekOffset := math.Max(0.6, cs*1.2)
	peekSightDist := math.Max(1.5, cs*3.0)

	var cands []CoverPoint
	for i := range cells {
		c := &cells[i]
		for di, d2 := range cardinalDirs2D {
			if c.nbr[di] >= 0 {
				continue
			}
			dir := [3]float64{float64(d2[0]), 0, float64(d2[1])}
			// Probe at waist height (0.45m) to find an adjacent solid obstacle.
			oMid := [3]float64{c.pos[0], c.pos[1] + 0.45, c.pos[2]}
			tHit, ti, ok := rayClosestHit(bvh, oMid, dir, 1e-3, probeMax)
			if !ok {
				continue
			}
			// Require base contact near floor (0.2m) so floating overhangs do not count as cover.
			oBase := [3]float64{c.pos[0], c.pos[1] + 0.2, c.pos[2]}
			tBase, _, okBase := rayClosestHit(bvh, oBase, dir, 1e-3, tHit+0.35)
			if !okBase || math.Abs(tBase-tHit) > 0.35 {
				continue
			}

			// Scan upward to measure continuous cover height above the walkable floor.
			maxScanH := math.Min(3.5, math.Max(2.2, worldMaxY-c.pos[1]+0.2))
			hitTol := tHit + 0.35
			lastHitH := 0.45
			firstMissH := -1.0
			for h := 0.55; h <= maxScanH; h += 0.1 {
				oh := [3]float64{c.pos[0], c.pos[1] + h, c.pos[2]}
				if _, _, hit := rayClosestHit(bvh, oh, dir, 1e-3, hitTol); hit {
					lastHitH = h
				} else {
					firstMissH = h
					break
				}
			}
			coverH := lastHitH
			if firstMissH > 0 {
				// Binary search between lastHitH and firstMissH for accurate height.
				lo, hi := lastHitH, firstMissH
				for range 6 {
					mid := 0.5 * (lo + hi)
					om := [3]float64{c.pos[0], c.pos[1] + mid, c.pos[2]}
					if _, _, hit := rayClosestHit(bvh, om, dir, 1e-3, hitTol); hit {
						lo = mid
					} else {
						hi = mid
					}
				}
				coverH = lo
			}

			if coverH < LowCoverMinHeight {
				continue
			}
			ctype := CoverTypeHigh
			if coverH <= LowCoverMaxHeight {
				ctype = CoverTypeLow
			}

			// Compute unit XZ cover normal facing INTO the obstacle.
			nTri := triNormals[ti]
			nxzLen := math.Hypot(nTri[0], nTri[2])
			coverNormal := dir
			if nxzLen > 0.2 {
				cn := [3]float64{nTri[0] / nxzLen, 0, nTri[2] / nxzLen}
				if cn[0]*dir[0]+cn[2]*dir[2] < 0 {
					cn[0], cn[2] = -cn[0], -cn[2]
				}
				coverNormal = cn
			}

			// Right-handed Y-up: right = forward x up = [-fz, 0, fx], left = -right.
			right := [3]float64{-coverNormal[2], 0, coverNormal[0]}
			left := [3]float64{coverNormal[2], 0, -coverNormal[0]}
			peekY := 1.4
			if ctype == CoverTypeLow {
				peekY = 1.0
			}
			if cfg.AgentHeight > 0 && peekY > cfg.AgentHeight-0.25 {
				peekY = math.Max(0.6, cfg.AgentHeight-0.25)
			}

			canPeek := func(lat [3]float64) bool {
				eye := [3]float64{c.pos[0], c.pos[1] + peekY, c.pos[2]}
				if bvh.AnyHit(eye, lat, 1e-3, peekOffset, -1) {
					return false
				}
				leaned := [3]float64{
					eye[0] + lat[0]*peekOffset,
					eye[1],
					eye[2] + lat[2]*peekOffset,
				}
				return !bvh.AnyHit(leaned, coverNormal, 1e-3, peekSightDist, -1)
			}

			cands = append(cands, CoverPoint{
				Type:        ctype,
				Position:    tacticalRoundVec3(c.pos),
				CoverNormal: tacticalRoundVec3(coverNormal),
				Height:      roundTactical(coverH),
				PeekLeft:    canPeek(left),
				PeekRight:   canPeek(right),
			})
		}
	}

	// Prioritize corner peek points when deduplicating dense cover strips.
	slices.SortFunc(cands, func(a, b CoverPoint) int {
		aPeek := 0
		if a.PeekLeft {
			aPeek++
		}
		if a.PeekRight {
			aPeek++
		}
		bPeek := 0
		if b.PeekLeft {
			bPeek++
		}
		if b.PeekRight {
			bPeek++
		}
		if aPeek != bPeek {
			return cmp.Compare(bPeek, aPeek)
		}
		if a.Type != b.Type {
			return cmp.Compare(string(a.Type), string(b.Type))
		}
		return cmpVec3(a.Position, b.Position)
	})

	minSpacing := math.Max(1.0, cs*2.0)
	kept := make([]CoverPoint, 0, len(cands))
	for _, cand := range cands {
		tooClose := false
		for _, k := range kept {
			if k.Type != cand.Type {
				continue
			}
			if scenecore3.Dot3(k.CoverNormal, cand.CoverNormal) < 0.7 {
				continue
			}
			if math.Abs(k.Position[1]-cand.Position[1]) > 0.5 {
				continue
			}
			if tacticalDistXZ(k.Position, cand.Position) < minSpacing-1e-6 {
				tooClose = true
				break
			}
		}
		if !tooClose {
			kept = append(kept, cand)
		}
	}

	slices.SortFunc(kept, func(a, b CoverPoint) int {
		if a.Type != b.Type {
			return cmp.Compare(string(a.Type), string(b.Type))
		}
		return cmpVec3(a.Position, b.Position)
	})
	for i := range kept {
		kept[i].ID = i
	}
	return kept
}

func detectVantagePoints(cells []tacticalCell, bvh *scenecore7.SurfaceBVH, cfg TacticalAIOptions) []VantagePoint {
	if len(cells) < 2 {
		return make([]VantagePoint, 0)
	}
	minY := cells[0].pos[1]
	maxY := cells[0].pos[1]
	for i := range cells {
		if cells[i].pos[1] < minY {
			minY = cells[i].pos[1]
		}
		if cells[i].pos[1] > maxY {
			maxY = cells[i].pos[1]
		}
	}
	if maxY-minY < vantageMinElevationAdv {
		return make([]VantagePoint, 0)
	}

	// Select deterministic representative target cells across the walkable floor.
	stride := 1
	if len(cells) > maxVantageSampleTargets {
		stride = len(cells) / maxVantageSampleTargets
	}
	targets := make([]int, 0, min(len(cells), maxVantageSampleTargets+1))
	for i := 0; i < len(cells); i += stride {
		targets = append(targets, i)
	}

	eyeOffset := 1.5
	if cfg.AgentHeight > 0 && eyeOffset > cfg.AgentHeight-0.2 {
		eyeOffset = math.Max(0.8, cfg.AgentHeight-0.2)
	}
	targetOffset := 1.0

	var cands []VantagePoint
	for i := range cells {
		c := &cells[i]
		if c.pos[1]-minY < vantageMinElevationAdv {
			continue
		}
		eye := [3]float64{c.pos[0], c.pos[1] + eyeOffset, c.pos[2]}
		visibleTotal := 0
		lowerVisible := 0
		elevSum := 0.0
		for _, tid := range targets {
			if tid == i {
				visibleTotal++
				continue
			}
			tp := cells[tid].pos
			tgt := [3]float64{tp[0], tp[1] + targetOffset, tp[2]}
			delta := scenecore3.Sub3(tgt, eye)
			dist := math.Sqrt(scenecore3.Dot3(delta, delta))
			if dist < 1e-4 {
				visibleTotal++
				continue
			}
			dir := [3]float64{delta[0] / dist, delta[1] / dist, delta[2] / dist}
			if !bvh.AnyHit(eye, dir, 0.05, dist-0.05, -1) {
				visibleTotal++
				if adv := c.pos[1] - tp[1]; adv >= vantageMinElevationAdv {
					lowerVisible++
					elevSum += adv
				}
			}
		}
		if lowerVisible == 0 {
			continue
		}
		visPct := 100.0 * float64(visibleTotal) / float64(len(targets))
		elevAdv := elevSum / float64(lowerVisible)
		if visPct < vantageMinVisiblePercent || elevAdv < vantageMinElevationAdv {
			continue
		}
		cands = append(cands, VantagePoint{
			Position:               tacticalRoundVec3(c.pos),
			ElevationAdvantage:     roundTactical(elevAdv),
			VisibleWalkablePercent: roundTactical(visPct),
			SightlineCount:         visibleTotal,
		})
	}

	slices.SortFunc(cands, func(a, b VantagePoint) int {
		if math.Abs(a.VisibleWalkablePercent-b.VisibleWalkablePercent) > 1e-3 {
			return cmp.Compare(b.VisibleWalkablePercent, a.VisibleWalkablePercent)
		}
		if math.Abs(a.ElevationAdvantage-b.ElevationAdvantage) > 1e-3 {
			return cmp.Compare(b.ElevationAdvantage, a.ElevationAdvantage)
		}
		return cmpVec3(a.Position, b.Position)
	})

	minSpacing := math.Max(2.0, cfg.WaypointSpacing*0.75)
	kept := make([]VantagePoint, 0, len(cands))
	for _, cand := range cands {
		tooClose := false
		for _, k := range kept {
			if tacticalDist3(k.Position, cand.Position) < minSpacing-1e-6 {
				tooClose = true
				break
			}
		}
		if !tooClose {
			kept = append(kept, cand)
		}
	}

	for i := range kept {
		kept[i].ID = i
	}
	return kept
}

func detectChokePoints(cells []tacticalCell, cs float64) []ChokePoint {
	if len(cells) == 0 {
		return make([]ChokePoint, 0)
	}
	maxChokeWidth := math.Max(4.0, cs*6.0)
	searchSteps := max(6, int(math.Ceil(8.0/cs)))

	// Measure contiguous walkable span along an axis pair (negDir, posDir) at cell id.
	spanAlong := func(id, negDir, posDir int) (int, bool) {
		count := 1
		cur := id
		for cells[cur].nbr[negDir] >= 0 {
			cur = cells[cur].nbr[negDir]
			count++
		}
		cur = id
		for cells[cur].nbr[posDir] >= 0 {
			cur = cells[cur].nbr[posDir]
			count++
		}
		// Walkable neighbor graphs naturally terminate at walls/drop-offs on both ends.
		return count, true
	}

	spanX := make([]int, len(cells))
	spanZ := make([]int, len(cells))
	for i := range cells {
		spanX[i], _ = spanAlong(i, 1, 0)
		spanZ[i], _ = spanAlong(i, 3, 2)
	}

	const (
		axisNone uint8 = 0
		axisX    uint8 = 1 // passage runs along X (narrow in Z)
		axisZ    uint8 = 2 // passage runs along Z (narrow in X)
	)
	chokeAxis := make([]uint8, len(cells))

	checkAxis := func(id int, passageNeg, passagePos int, perpSpan []int) bool {
		s := perpSpan[id]
		w := float64(s) * cs
		if w < cs-1e-6 || w > maxChokeWidth+1e-6 {
			return false
		}
		// Require strictly wider walkable regions on both sides along the passage axis.
		widerNeg := false
		cur := id
		for range searchSteps {
			nb := cells[cur].nbr[passageNeg]
			if nb < 0 {
				break
			}
			cur = nb
			if perpSpan[cur] < s {
				return false
			}
			if perpSpan[cur] > s {
				widerNeg = true
				break
			}
		}
		if !widerNeg {
			return false
		}
		widerPos := false
		cur = id
		for range searchSteps {
			nb := cells[cur].nbr[passagePos]
			if nb < 0 {
				break
			}
			cur = nb
			if perpSpan[cur] < s {
				return false
			}
			if perpSpan[cur] > s {
				widerPos = true
				break
			}
		}
		return widerPos
	}

	for i := range cells {
		isX := checkAxis(i, 1, 0, spanZ)
		isZ := checkAxis(i, 3, 2, spanX)
		switch {
		case isX && !isZ:
			chokeAxis[i] = axisX
		case isZ && !isX:
			chokeAxis[i] = axisZ
		case isX && isZ:
			if spanZ[i] <= spanX[i] {
				chokeAxis[i] = axisX
			} else {
				chokeAxis[i] = axisZ
			}
		}
	}

	// Group connected choke cells with the same passage axis into one choke point per bottleneck.
	visited := make([]bool, len(cells))
	var raw []ChokePoint
	queue := make([]int, 0, 64)
	for i := range cells {
		if chokeAxis[i] == axisNone || visited[i] {
			continue
		}
		ax := chokeAxis[i]
		visited[i] = true
		queue = append(queue[:0], i)
		var members []int
		for head := 0; head < len(queue); head++ {
			cur := queue[head]
			members = append(members, cur)
			for _, nb := range cells[cur].nbr {
				if nb >= 0 && !visited[nb] && chokeAxis[nb] == ax {
					visited[nb] = true
					queue = append(queue, nb)
				}
			}
		}

		minSpan := math.MaxInt
		var cent [3]float64
		for _, cid := range members {
			s := spanZ[cid]
			if ax == axisZ {
				s = spanX[cid]
			}
			if s < minSpan {
				minSpan = s
			}
			for k := range 3 {
				cent[k] += cells[cid].pos[k]
			}
		}
		inv := 1.0 / float64(len(members))
		for k := range 3 {
			cent[k] *= inv
		}

		// Pick the walkable cell in the cluster closest to the cluster centroid, and record max clearance.
		bestCell := members[0]
		bestDist := math.Inf(1)
		maxClear := 0.0
		for _, cid := range members {
			if cells[cid].clearance > maxClear {
				maxClear = cells[cid].clearance
			}
			d := tacticalDist3(cells[cid].pos, cent)
			if d < bestDist-1e-9 || (math.Abs(d-bestDist) <= 1e-9 && cid < bestCell) {
				bestDist = d
				bestCell = cid
			}
		}
		dir := [3]float64{1, 0, 0}
		if ax == axisZ {
			dir = [3]float64{0, 0, 1}
		}
		raw = append(raw, ChokePoint{
			Position:  tacticalRoundVec3(cells[bestCell].pos),
			Direction: dir,
			Width:     roundTactical(float64(minSpan) * cs),
			Clearance: roundTactical(maxClear),
		})
	}

	// Deduplicate nearby choke points keeping the narrower bottleneck.
	slices.SortFunc(raw, func(a, b ChokePoint) int {
		if math.Abs(a.Width-b.Width) > 1e-6 {
			return cmp.Compare(a.Width, b.Width)
		}
		return cmpVec3(a.Position, b.Position)
	})
	minSep := math.Max(1.5, cs*3.0)
	kept := make([]ChokePoint, 0, len(raw))
	for _, cand := range raw {
		tooClose := false
		for _, k := range kept {
			if scenesculpt.Dist3(k.Position, cand.Position) < minSep-1e-6 {
				tooClose = true
				break
			}
		}
		if !tooClose {
			kept = append(kept, cand)
		}
	}
	slices.SortFunc(kept, func(a, b ChokePoint) int {
		return cmpVec3(a.Position, b.Position)
	})
	for i := range kept {
		kept[i].ID = i
	}
	return kept
}

func buildPatrolGraphAndRoutes(
	cells []tacticalCell,
	colCells [][]int,
	nx, nz int,
	bMin [3]float64,
	regionSizes []int,
	chokePoints []ChokePoint,
	bvh *scenecore7.SurfaceBVH,
	cfg TacticalAIOptions,
) ([]PatrolWaypoint, []PatrolEdge, []PatrolRoute) {
	cs := cfg.CellSize
	spacing := cfg.WaypointSpacing

	// Group cells by region.
	regCells := make([][]int, len(regionSizes))
	for i := range cells {
		rid := cells[i].regionID
		if rid >= 0 && rid < len(regCells) {
			regCells[rid] = append(regCells[rid], i)
		}
	}

	// Map choke point positions to their nearest walkable cell so choke points anchor patrol routes.
	chokeCellSet := make(map[int]bool, len(chokePoints))
	for _, cp := range chokePoints {
		ix := sceneproctex.ClampInt(int(math.Floor((cp.Position[0]-bMin[0])/cs)), 0, nx-1)
		iz := sceneproctex.ClampInt(int(math.Floor((cp.Position[2]-bMin[2])/cs)), 0, nz-1)
		best := -1
		bestD := math.Inf(1)
		for _, cid := range colCells[iz*nx+ix] {
			d := tacticalDist3(cells[cid].pos, cp.Position)
			if d < bestD {
				bestD = d
				best = cid
			}
		}
		if best >= 0 {
			chokeCellSet[best] = true
		}
	}

	minRegionCells := max(2, int(math.Round(1.0/(cs*cs))))
	waypoints := make([]PatrolWaypoint, 0)
	wpCellID := make([]int, 0)

	for rid, rCells := range regCells {
		if len(rCells) < minRegionCells && len(regCells) > 1 {
			continue
		}
		// Sort cells: choke anchors first, then highest clearance first, then deterministic position.
		ordered := slices.Clone(rCells)
		slices.SortFunc(ordered, func(a, b int) int {
			aChoke := chokeCellSet[a]
			bChoke := chokeCellSet[b]
			if aChoke != bChoke {
				if aChoke {
					return -1
				}
				return 1
			}
			if math.Abs(cells[a].clearance-cells[b].clearance) > 1e-6 {
				return cmp.Compare(cells[b].clearance, cells[a].clearance)
			}
			return cmpVec3(cells[a].pos, cells[b].pos)
		})

		regStart := len(waypoints)
		for _, cid := range ordered {
			pos := cells[cid].pos
			tooClose := false
			for j := regStart; j < len(waypoints); j++ {
				if tacticalDist3(waypoints[j].Position, pos) < spacing-1e-6 {
					tooClose = true
					break
				}
			}
			if !tooClose {
				waypoints = append(waypoints, PatrolWaypoint{
					ID:        len(waypoints),
					Position:  tacticalRoundVec3(pos),
					RegionID:  rid,
					Clearance: roundTactical(cells[cid].clearance),
					Neighbors: make([]int, 0),
				})
				wpCellID = append(wpCellID, cid)
			}
		}
	}

	if len(waypoints) == 0 {
		return waypoints, make([]PatrolEdge, 0), make([]PatrolRoute, 0)
	}

	// Line-of-sight and continuous walkable floor check between two waypoints.
	waistY := 0.6
	eyeY := math.Min(1.4, math.Max(0.8, cfg.AgentHeight-0.3))
	if cfg.AgentHeight <= 0 {
		eyeY = 1.4
	}
	hasWalkableLOS := func(u, v int) bool {
		if waypoints[u].RegionID != waypoints[v].RegionID {
			return false
		}
		p0 := cells[wpCellID[u]].pos
		p1 := cells[wpCellID[v]].pos
		delta := scenecore3.Sub3(p1, p0)
		dist := math.Sqrt(scenecore3.Dot3(delta, delta))
		if dist < 1e-4 {
			return false
		}
		dir := [3]float64{delta[0] / dist, delta[1] / dist, delta[2] / dist}
		// Check unobstructed ray at waist and eye heights.
		for _, yOff := range [2]float64{waistY, eyeY} {
			o := [3]float64{p0[0], p0[1] + yOff, p0[2]}
			if bvh.AnyHit(o, dir, 0.05, dist-0.05, -1) {
				return false
			}
		}
		// Verify continuous walkable support along the segment so edges do not cross pits.
		steps := max(2, int(math.Ceil(dist/(cs*0.75))))
		rid := waypoints[u].RegionID
		for s := 1; s < steps; s++ {
			t := float64(s) / float64(steps)
			sx := p0[0] + delta[0]*t
			sy := p0[1] + delta[1]*t
			sz := p0[2] + delta[2]*t
			ix := sceneproctex.ClampInt(int(math.Floor((sx-bMin[0])/cs)), 0, nx-1)
			iz := sceneproctex.ClampInt(int(math.Floor((sz-bMin[2])/cs)), 0, nz-1)
			supported := false
			for dz := -1; dz <= 1 && !supported; dz++ {
				for dx := -1; dx <= 1 && !supported; dx++ {
					cx, cz := ix+dx, iz+dz
					if cx < 0 || cx >= nx || cz < 0 || cz >= nz {
						continue
					}
					for _, cid := range colCells[cz*nx+cx] {
						if cells[cid].regionID == rid && math.Abs(cells[cid].pos[1]-sy) <= cfg.MaxStep+0.35 {
							supported = true
							break
						}
					}
				}
			}
			if !supported {
				return false
			}
		}
		return true
	}

	// Collect candidate LOS edges within reasonable distance and sort shortest first.
	type candEdge struct {
		u, v   int
		length float64
	}
	maxEdgeDist := spacing * 2.8
	var cands []candEdge
	for i := 0; i < len(waypoints); i++ {
		for j := i + 1; j < len(waypoints); j++ {
			if waypoints[i].RegionID != waypoints[j].RegionID {
				continue
			}
			d := tacticalDist3(waypoints[i].Position, waypoints[j].Position)
			if d > maxEdgeDist {
				continue
			}
			if hasWalkableLOS(i, j) {
				cands = append(cands, candEdge{u: i, v: j, length: d})
			}
		}
	}
	slices.SortFunc(cands, func(a, b candEdge) int {
		if math.Abs(a.length-b.length) > 1e-6 {
			return cmp.Compare(a.length, b.length)
		}
		if a.u != b.u {
			return cmp.Compare(a.u, b.u)
		}
		return cmp.Compare(a.v, b.v)
	})

	// Add edges while skipping nearly-collinear redundant shortcuts through an existing shared neighbor.
	edgeSet := make(map[[2]int]bool)
	edges := make([]PatrolEdge, 0, len(cands))
	addEdge := func(u, v int, length float64) {
		if u > v {
			u, v = v, u
		}
		key := [2]int{u, v}
		if edgeSet[key] {
			return
		}
		edgeSet[key] = true
		waypoints[u].Neighbors = append(waypoints[u].Neighbors, v)
		waypoints[v].Neighbors = append(waypoints[v].Neighbors, u)
		edges = append(edges, PatrolEdge{From: u, To: v, Length: roundTactical(length)})
	}

	for _, ce := range cands {
		redundant := false
		for _, w := range waypoints[ce.u].Neighbors {
			if slices.Contains(waypoints[ce.v].Neighbors, w) {
				dUW := tacticalDist3(waypoints[ce.u].Position, waypoints[w].Position)
				dWV := tacticalDist3(waypoints[w].Position, waypoints[ce.v].Position)
				if dUW+dWV < 1.12*ce.length {
					redundant = true
					break
				}
			}
		}
		if !redundant {
			addEdge(ce.u, ce.v, ce.length)
		}
	}

	// Ensure any disconnected waypoint pairs in the same region are bridged if they have LOS.
	for i := 0; i < len(waypoints); i++ {
		if len(waypoints[i].Neighbors) > 0 {
			continue
		}
		bestJ := -1
		bestD := math.Inf(1)
		for j := 0; j < len(waypoints); j++ {
			if i == j || waypoints[i].RegionID != waypoints[j].RegionID {
				continue
			}
			d := tacticalDist3(waypoints[i].Position, waypoints[j].Position)
			if d < bestD && hasWalkableLOS(i, j) {
				bestD = d
				bestJ = j
			}
		}
		if bestJ >= 0 {
			addEdge(i, bestJ, bestD)
		}
	}

	for i := range waypoints {
		slices.Sort(waypoints[i].Neighbors)
	}
	slices.SortFunc(edges, func(a, b PatrolEdge) int {
		if a.From != b.From {
			return cmp.Compare(a.From, b.From)
		}
		return cmp.Compare(a.To, b.To)
	})

	routes := extractPatrolRoutes(waypoints)
	return waypoints, edges, routes
}

func extractPatrolRoutes(waypoints []PatrolWaypoint) []PatrolRoute {
	n := len(waypoints)
	if n < 2 {
		return make([]PatrolRoute, 0)
	}

	// Find connected components of the waypoint graph.
	compOf := make([]int, n)
	for i := range compOf {
		compOf[i] = -1
	}
	var comps [][]int
	queue := make([]int, 0, n)
	for i := range n {
		if compOf[i] >= 0 {
			continue
		}
		cid := len(comps)
		compOf[i] = cid
		queue = append(queue[:0], i)
		var members []int
		for head := 0; head < len(queue); head++ {
			cur := queue[head]
			members = append(members, cur)
			for _, nb := range waypoints[cur].Neighbors {
				if compOf[nb] < 0 {
					compOf[nb] = cid
					queue = append(queue, nb)
				}
			}
		}
		slices.Sort(members)
		comps = append(comps, members)
	}

	// Find bridge edges via Tarjan's algorithm so removing bridges isolates 2-edge-connected blocks.
	bridges := findGraphBridges(waypoints)

	var routes []PatrolRoute
	for _, members := range comps {
		if len(members) < 2 {
			continue
		}
		regID := waypoints[members[0]].RegionID

		// Collect 2-edge-connected blocks (sub-components without bridges) of size >= 3.
		inBlock := make(map[int]bool, len(members))
		foundClosed := false
		for _, start := range members {
			if inBlock[start] {
				continue
			}
			inBlock[start] = true
			q := []int{start}
			var block []int
			for head := 0; head < len(q); head++ {
				cur := q[head]
				block = append(block, cur)
				for _, nb := range waypoints[cur].Neighbors {
					if isBridgeEdge(bridges, cur, nb) || inBlock[nb] {
						continue
					}
					inBlock[nb] = true
					q = append(q, nb)
				}
			}
			if len(block) < 3 {
				continue
			}
			slices.Sort(block)
			if loop := extractBlockCycle(waypoints, block, bridges); len(loop) >= 4 {
				routes = append(routes, PatrolRoute{
					RegionID:    regID,
					Waypoints:   loop,
					Closed:      true,
					TotalLength: roundTactical(routeLength(waypoints, loop)),
				})
				foundClosed = true
			}
		}

		// If the component is a tree (no closed cycles), emit its longest simple path as a linear patrol route.
		if !foundClosed {
			path := treeDiameterPath(waypoints, members[0])
			if len(path) >= 2 {
				routes = append(routes, PatrolRoute{
					RegionID:    regID,
					Waypoints:   path,
					Closed:      false,
					TotalLength: roundTactical(routeLength(waypoints, path)),
				})
			}
		}
	}

	slices.SortFunc(routes, func(a, b PatrolRoute) int {
		if a.Closed != b.Closed {
			if a.Closed {
				return -1
			}
			return 1
		}
		if math.Abs(a.TotalLength-b.TotalLength) > 1e-6 {
			return cmp.Compare(b.TotalLength, a.TotalLength)
		}
		return cmp.Compare(a.Waypoints[0], b.Waypoints[0])
	})
	for i := range routes {
		routes[i].ID = i
	}
	return routes
}

func isBridgeEdge(bridges map[[2]int]bool, u, v int) bool {
	if u > v {
		u, v = v, u
	}
	return bridges[[2]int{u, v}]
}

func findGraphBridges(waypoints []PatrolWaypoint) map[[2]int]bool {
	n := len(waypoints)
	disc := make([]int, n)
	low := make([]int, n)
	for i := range disc {
		disc[i] = -1
	}
	bridges := make(map[[2]int]bool)
	timer := 0
	var dfs func(u, parent int)
	dfs = func(u, parent int) {
		disc[u] = timer
		low[u] = timer
		timer++
		for _, v := range waypoints[u].Neighbors {
			if v == parent {
				continue
			}
			if disc[v] < 0 {
				dfs(v, u)
				if low[v] < low[u] {
					low[u] = low[v]
				}
				if low[v] > disc[u] {
					a, b := u, v
					if a > b {
						a, b = b, a
					}
					bridges[[2]int{a, b}] = true
				}
			} else if disc[v] < low[u] {
				low[u] = disc[v]
			}
		}
	}
	for i := range n {
		if disc[i] < 0 {
			dfs(i, -1)
		}
	}
	return bridges
}

// extractBlockCycle extracts a clean, deterministic simple closed cycle inside a 2-edge-connected block.
// It tries an outer-perimeter angular walk first, falling back to the longest fundamental cycle via BFS.
func extractBlockCycle(waypoints []PatrolWaypoint, block []int, bridges map[[2]int]bool) []int {
	inBlock := make(map[int]bool, len(block))
	for _, id := range block {
		inBlock[id] = true
	}

	// Pick leftmost-then-lowest-Z vertex as perimeter start.
	start := block[0]
	for _, id := range block[1:] {
		pa, pb := waypoints[id].Position, waypoints[start].Position
		if pa[0] < pb[0]-1e-6 || (math.Abs(pa[0]-pb[0]) <= 1e-6 && pa[2] < pb[2]-1e-6) {
			start = id
		}
	}

	// Attempt deterministic outer-perimeter walk (always choosing the rightmost turn in XZ).
	if loop := perimeterCycleWalk(waypoints, start, inBlock, bridges); len(loop) >= 4 {
		return loop
	}

	// Guaranteed fallback: for each non-bridge edge (u, v) in the block, find the shortest
	// path from u to v without using (u, v), and pick the cycle with largest perimeter.
	var bestLoop []int
	bestLen := -1.0
	for _, u := range block {
		for _, v := range waypoints[u].Neighbors {
			if v <= u || !inBlock[v] || isBridgeEdge(bridges, u, v) {
				continue
			}
			path := bfsAvoidEdge(waypoints, u, v, inBlock, bridges)
			if len(path) < 3 {
				continue
			}
			cand := append(path, u)
			l := routeLength(waypoints, cand)
			if l > bestLen+1e-6 {
				bestLen = l
				bestLoop = cand
			}
		}
	}
	return bestLoop
}

func perimeterCycleWalk(waypoints []PatrolWaypoint, start int, inBlock map[int]bool, bridges map[[2]int]bool) []int {
	visited := make(map[int]bool, len(inBlock))
	visited[start] = true
	path := []int{start}
	prevDir := [2]float64{0, -1} // incoming along -Z
	cur := start

	for range len(inBlock) + 1 {
		bestNext := -1
		bestAngle := -math.Inf(1)
		for _, nb := range waypoints[cur].Neighbors {
			if !inBlock[nb] || isBridgeEdge(bridges, cur, nb) {
				continue
			}
			if nb == start && len(path) >= 3 {
				// Allow closing the loop if it's the most outer turn.
			} else if visited[nb] {
				continue
			}
			dx := waypoints[nb].Position[0] - waypoints[cur].Position[0]
			dz := waypoints[nb].Position[2] - waypoints[cur].Position[2]
			l := math.Hypot(dx, dz)
			if l < 1e-9 {
				continue
			}
			dx /= l
			dz /= l
			// Signed turn angle relative to incoming direction (-prevDir) in (-pi, pi].
			dot := prevDir[0]*dx + prevDir[1]*dz
			cross := prevDir[0]*dz - prevDir[1]*dx
			ang := math.Atan2(cross, dot)
			if ang > bestAngle+1e-9 || (math.Abs(ang-bestAngle) <= 1e-9 && (bestNext < 0 || nb < bestNext)) {
				bestAngle = ang
				bestNext = nb
			}
		}
		if bestNext < 0 {
			return nil
		}
		if bestNext == start {
			return append(path, start)
		}
		dx := waypoints[bestNext].Position[0] - waypoints[cur].Position[0]
		dz := waypoints[bestNext].Position[2] - waypoints[cur].Position[2]
		l := math.Hypot(dx, dz)
		prevDir = [2]float64{dx / l, dz / l}
		visited[bestNext] = true
		path = append(path, bestNext)
		cur = bestNext
	}
	return nil
}

func bfsAvoidEdge(waypoints []PatrolWaypoint, src, dst int, inBlock map[int]bool, bridges map[[2]int]bool) []int {
	parent := make(map[int]int, len(inBlock))
	parent[src] = -1
	queue := []int{src}
	for head := 0; head < len(queue); head++ {
		cur := queue[head]
		if cur == dst {
			break
		}
		for _, nb := range waypoints[cur].Neighbors {
			if !inBlock[nb] || isBridgeEdge(bridges, cur, nb) {
				continue
			}
			if (cur == src && nb == dst) || (cur == dst && nb == src) {
				continue
			}
			if _, seen := parent[nb]; seen {
				continue
			}
			parent[nb] = cur
			queue = append(queue, nb)
		}
	}
	if _, ok := parent[dst]; !ok {
		return nil
	}
	var rev []int
	for cur := dst; cur != -1; cur = parent[cur] {
		rev = append(rev, cur)
	}
	slices.Reverse(rev)
	return rev
}

func treeDiameterPath(waypoints []PatrolWaypoint, start int) []int {
	bfsFar := func(src int) (int, map[int]int) {
		parent := map[int]int{src: -1}
		dist := map[int]int{src: 0}
		q := []int{src}
		far := src
		for head := 0; head < len(q); head++ {
			cur := q[head]
			if dist[cur] > dist[far] || (dist[cur] == dist[far] && cur < far) {
				far = cur
			}
			for _, nb := range waypoints[cur].Neighbors {
				if _, ok := parent[nb]; ok {
					continue
				}
				parent[nb] = cur
				dist[nb] = dist[cur] + 1
				q = append(q, nb)
			}
		}
		return far, parent
	}
	endA, _ := bfsFar(start)
	endB, parent := bfsFar(endA)
	var path []int
	for cur := endB; cur != -1; cur = parent[cur] {
		path = append(path, cur)
	}
	slices.Reverse(path)
	return path
}

func routeLength(waypoints []PatrolWaypoint, seq []int) float64 {
	total := 0.0
	for i := 0; i+1 < len(seq); i++ {
		total += tacticalDist3(waypoints[seq[i]].Position, waypoints[seq[i+1]].Position)
	}
	return total
}

func tacticalDist3(a, b [3]float64) float64 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

func tacticalDistXZ(a, b [3]float64) float64 {
	return math.Hypot(a[0]-b[0], a[2]-b[2])
}

func cmpVec3(a, b [3]float64) int {
	for k := range 3 {
		if math.Abs(a[k]-b[k]) > 1e-6 {
			return cmp.Compare(a[k], b[k])
		}
	}
	return 0
}

func roundTactical(v float64) float64 {
	return math.Round(v*1e4) / 1e4
}

func tacticalRoundVec3(v [3]float64) [3]float64 {
	return [3]float64{roundTactical(v[0]), roundTactical(v[1]), roundTactical(v[2])}
}

// BuildTacticalDebugScene builds a color-coded 3D debug visualization Scene for TacticalAIData:
// blue = low-cover, cyan = high-cover, gold = vantage, red = choke, green = patrol waypoints & route links.
func BuildTacticalDebugScene(data *TacticalAIData) (*sceneclothedit1.Scene, error) {
	if data == nil {
		return nil, errors.New("patrol: nil tactical data")
	}
	if len(data.CoverPoints) == 0 && len(data.VantagePoints) == 0 && len(data.ChokePoints) == 0 && len(data.Waypoints) == 0 {
		return nil, errors.New("patrol: no tactical features to visualize")
	}

	type meshBuf struct {
		pos []math3d.Vec3
		nrm []math3d.Vec3
		idx []uint32
	}
	appendBox := func(b *meshBuf, lo, hi [3]float64) {
		p, n, ix := buildDebugBoxMesh(lo, hi)
		base := uint32(len(b.pos))
		b.pos = append(b.pos, p...)
		b.nrm = append(b.nrm, n...)
		for _, k := range ix {
			b.idx = append(b.idx, base+k)
		}
	}
	appendOrientedBox := func(b *meshBuf, center, fwd [3]float64, halfW, halfH, halfD float64) {
		fl := math.Hypot(fwd[0], fwd[2])
		fx, fz := 0.0, 1.0
		if fl > 1e-6 {
			fx, fz = fwd[0]/fl, fwd[2]/fl
		}
		rx, rz := -fz, fx
		localPos, localNrm, localIdx := buildDebugBoxMesh(
			[3]float64{-halfW, -halfH, -halfD},
			[3]float64{halfW, halfH, halfD},
		)
		base := uint32(len(b.pos))
		for i, lp := range localPos {
			lx, ly, lz := float64(lp.X), float64(lp.Y), float64(lp.Z)
			wx := center[0] + rx*lx + fx*lz
			wy := center[1] + ly
			wz := center[2] + rz*lx + fz*lz
			ln := localNrm[i]
			nx := rx*float64(ln.X) + fx*float64(ln.Z)
			ny := float64(ln.Y)
			nz := rz*float64(ln.X) + fz*float64(ln.Z)
			b.pos = append(b.pos, math3d.Vec3{X: float32(wx), Y: float32(wy), Z: float32(wz)})
			b.nrm = append(b.nrm, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
		}
		for _, k := range localIdx {
			b.idx = append(b.idx, base+k)
		}
	}
	appendBeam := func(b *meshBuf, p0, p1 [3]float64, halfW, halfH float64) {
		mid := [3]float64{0.5 * (p0[0] + p1[0]), 0.5 * (p0[1] + p1[1]), 0.5 * (p0[2] + p1[2])}
		d := scenecore3.Sub3(p1, p0)
		l := math.Sqrt(scenecore3.Dot3(d, d))
		if l < 1e-4 {
			return
		}
		// Orient beam along XZ projection with vertical midpoint.
		appendOrientedBox(b, mid, [3]float64{d[0], 0, d[2]}, halfW, halfH, 0.5*l)
	}

	var lowBuf, highBuf, vantageBuf, chokeBuf, patrolBuf meshBuf

	for _, cp := range data.CoverPoints {
		if cp.Type == CoverTypeLow {
			c := [3]float64{cp.Position[0], cp.Position[1] + 0.45, cp.Position[2]}
			appendOrientedBox(&lowBuf, c, cp.CoverNormal, 0.22, 0.45, 0.08)
		} else {
			c := [3]float64{cp.Position[0], cp.Position[1] + 0.85, cp.Position[2]}
			appendOrientedBox(&highBuf, c, cp.CoverNormal, 0.22, 0.85, 0.08)
		}
	}

	for _, vp := range data.VantagePoints {
		// Vertical beacon post + elevated gold crown box.
		appendBox(&vantageBuf,
			[3]float64{vp.Position[0] - 0.06, vp.Position[1], vp.Position[2] - 0.06},
			[3]float64{vp.Position[0] + 0.06, vp.Position[1] + 1.1, vp.Position[2] + 0.06},
		)
		appendBox(&vantageBuf,
			[3]float64{vp.Position[0] - 0.28, vp.Position[1] + 1.1, vp.Position[2] - 0.28},
			[3]float64{vp.Position[0] + 0.28, vp.Position[1] + 1.6, vp.Position[2] + 0.28},
		)
	}

	for _, ch := range data.ChokePoints {
		halfSpan := math.Max(0.25, math.Min(2.0, ch.Width*0.45))
		c := [3]float64{ch.Position[0], ch.Position[1] + 0.6, ch.Position[2]}
		appendOrientedBox(&chokeBuf, c, ch.Direction, halfSpan, 0.6, 0.12)
	}

	for _, wp := range data.Waypoints {
		appendBox(&patrolBuf,
			[3]float64{wp.Position[0] - 0.16, wp.Position[1] + 0.02, wp.Position[2] - 0.16},
			[3]float64{wp.Position[0] + 0.16, wp.Position[1] + 0.65, wp.Position[2] + 0.16},
		)
	}
	for _, e := range data.PatrolEdges {
		if e.From < 0 || e.From >= len(data.Waypoints) || e.To < 0 || e.To >= len(data.Waypoints) {
			continue
		}
		p0 := data.Waypoints[e.From].Position
		p1 := data.Waypoints[e.To].Position
		p0[1] += 0.35
		p1[1] += 0.35
		appendBeam(&patrolBuf, p0, p1, 0.06, 0.05)
	}

	type layerSpec struct {
		name  string
		buf   *meshBuf
		color [3]float64
	}
	specs := []layerSpec{
		{"tactical_low_cover", &lowBuf, [3]float64{0.15, 0.40, 0.95}},   // blue
		{"tactical_high_cover", &highBuf, [3]float64{0.08, 0.85, 0.95}}, // cyan
		{"tactical_vantage", &vantageBuf, [3]float64{0.96, 0.75, 0.10}}, // gold
		{"tactical_choke", &chokeBuf, [3]float64{0.95, 0.15, 0.15}},     // red
		{"tactical_patrol", &patrolBuf, [3]float64{0.15, 0.85, 0.30}},   // green
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make(map[uint32]string, len(specs))
	for _, sp := range specs {
		if len(sp.buf.idx) == 0 {
			continue
		}
		matID := uint32(len(parts) + 1)
		matNames[matID] = sp.name
		lr := float32(scenecore1.SrgbToLinear(sp.color[0]))
		lg := float32(scenecore1.SrgbToLinear(sp.color[1]))
		lb := float32(scenecore1.SrgbToLinear(sp.color[2]))
		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: sp.buf.pos,
				Normals:   sp.buf.nrm,
				Indices:   sp.buf.idx,
			},
			MeshID:     matID,
			MaterialID: matID,
			Material: scenemodel.Material{
				Name:        sp.name,
				BaseColor:   math3d.Vec4{X: lr, Y: lg, Z: lb, W: 0.82},
				Emissive:    math3d.Vec3{X: lr * 0.35, Y: lg * 0.35, Z: lb * 0.35},
				Roughness:   0.45,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		})
	}

	root := scene3d.NewNode("main")
	dbgNode := scene3d.NewNode("tactical_debug")
	if err := root.AddChild(dbgNode); err != nil {
		return nil, err
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"tactical_debug": dbgNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   dbgNode,
			Object: "tactical_debug",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}
	return &sceneclothedit1.Scene{
		Path:          "tactical_debug.glb",
		Built:         built,
		MaterialNames: matNames,
	}, nil
}

// EncodeTacticalDebugGLB encodes the color-coded tactical AI debug visualization as a binary .glb.
func EncodeTacticalDebugGLB(data *TacticalAIData) ([]byte, error) {
	sc, err := BuildTacticalDebugScene(data)
	if err != nil {
		return nil, err
	}
	return sceneexportglb.EncodeGLBFull(sc.Built, nil)
}
