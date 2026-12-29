package scenelighting

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/ground"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultNavLinkCellSize is the default XZ sampling cell size in metres for walkable surface extraction.
	DefaultNavLinkCellSize = 0.5
	// DefaultNavLinkMaxDrop is the default maximum vertical drop-down height in metres.
	DefaultNavLinkMaxDrop = 4.0
	// DefaultNavLinkMaxJumpDist is the default maximum horizontal jump-gap distance in metres.
	DefaultNavLinkMaxJumpDist = 3.5
	// DefaultNavLinkMaxJumpHeight is the default maximum vertical elevation delta for a jump-gap in metres.
	DefaultNavLinkMaxJumpHeight = 1.2
	// DefaultNavLinkMaxClimb is the default maximum vertical climb-up / mantle height in metres.
	DefaultNavLinkMaxClimb = 2.5
	// DefaultNavLinkMinSpacing is the default minimum spatial spacing in metres between parallel links of the same type.
	DefaultNavLinkMinSpacing = 1.5
	// DefaultNavLinkMaxSlopeDeg is the default maximum walkable slope angle from +Y in degrees.
	DefaultNavLinkMaxSlopeDeg = 45.0
	// DefaultNavLinkAgentHeight is the default agent standing headroom height in metres.
	DefaultNavLinkAgentHeight = 1.8
	// DefaultNavLinkAgentRadius is the default agent horizontal clearance radius in metres.
	DefaultNavLinkAgentRadius = 0.3
	// DefaultNavLinkMaxStep is the default maximum walkable step height in metres.
	DefaultNavLinkMaxStep = 0.4
	// DefaultNavLinkMinVaultHeight is the default minimum barrier height in metres for a vault link.
	DefaultNavLinkMinVaultHeight = 0.5
	// DefaultNavLinkMaxVaultHeight is the default maximum barrier height in metres for a vault link.
	DefaultNavLinkMaxVaultHeight = 1.35
	// NavLinkVaultApexLift is how far in metres a vault link's arc apex rises above the barrier's top, so the barrier stands ArcApex[1] - NavLinkVaultApexLift above the higher of its two floors.
	NavLinkVaultApexLift = 0.35

	maxNavLinkGridCells = 2_000_000
)

// NavLinkType classifies an extracted off-mesh AI traversal link.
type NavLinkType string

const (
	NavLinkJumpGap  NavLinkType = "jump-gap"
	NavLinkDropDown NavLinkType = "drop-down"
	NavLinkVault    NavLinkType = "vault"
	NavLinkClimbUp  NavLinkType = "climb-up"
)

func navLinkTypeOrder(t NavLinkType) int {
	switch t {
	case NavLinkJumpGap:
		return 0
	case NavLinkDropDown:
		return 1
	case NavLinkVault:
		return 2
	case NavLinkClimbUp:
		return 3
	default:
		return 4
	}
}

// NavLinkOptions configures walkable surface sampling, traversal link detection and deduplication.
type NavLinkOptions struct {
	CellSize      float64
	MaxDrop       float64
	MaxJumpDist   float64
	MaxJumpHeight float64
	MaxClimb      float64
	MinSpacing    float64
	MaxSlopeDeg   float64
	AgentHeight   float64
	AgentRadius   float64
	MaxStep       float64
}

// DefaultNavLinkOptions returns the default off-mesh link extraction settings.
func DefaultNavLinkOptions() NavLinkOptions {
	return NavLinkOptions{
		CellSize:      DefaultNavLinkCellSize,
		MaxDrop:       DefaultNavLinkMaxDrop,
		MaxJumpDist:   DefaultNavLinkMaxJumpDist,
		MaxJumpHeight: DefaultNavLinkMaxJumpHeight,
		MaxClimb:      DefaultNavLinkMaxClimb,
		MinSpacing:    DefaultNavLinkMinSpacing,
		MaxSlopeDeg:   DefaultNavLinkMaxSlopeDeg,
		AgentHeight:   DefaultNavLinkAgentHeight,
		AgentRadius:   DefaultNavLinkAgentRadius,
		MaxStep:       DefaultNavLinkMaxStep,
	}
}

// NavLink is a single Recast/Detour/Unity/Unreal-ready off-mesh navigation link.
type NavLink struct {
	ID             int         `json:"id"`
	Type           NavLinkType `json:"type"`
	Start          [3]float64  `json:"start"`
	End            [3]float64  `json:"end"`
	Bidirectional  bool        `json:"bidirectional"`
	HorizontalDist float64     `json:"horizontalDist"`
	VerticalDelta  float64     `json:"verticalDelta"`
	ArcApex        [3]float64  `json:"arcApex"`
	CostMultiplier float64     `json:"costMultiplier"`
}

// NavLinkStats summarizes walkable surface sampling and detected off-mesh link counts.
type NavLinkStats struct {
	InputTriangles int `json:"inputTriangles"`
	WalkableCells  int `json:"walkableCells"`
	LedgeCells     int `json:"ledgeCells"`
	Regions        int `json:"regions"`
	JumpGap        int `json:"jumpGap"`
	DropDown       int `json:"dropDown"`
	Vault          int `json:"vault"`
	ClimbUp        int `json:"climbUp"`
	TotalLinks     int `json:"totalLinks"`
}

// NavLinkSet is the complete deterministic off-mesh link extraction result.
type NavLinkSet struct {
	CellSize      float64        `json:"cellSize"`
	MaxDrop       float64        `json:"maxDrop"`
	MaxJumpDist   float64        `json:"maxJumpDist"`
	MaxJumpHeight float64        `json:"maxJumpHeight"`
	MaxClimb      float64        `json:"maxClimb"`
	MinSpacing    float64        `json:"minSpacing"`
	Bounds        scenecore4.Box `json:"bounds"`
	Links         []NavLink      `json:"links"`
	Stats         NavLinkStats   `json:"stats"`
}

func normalizeNavLinkOptions(opts NavLinkOptions) (NavLinkOptions, error) {
	if opts == (NavLinkOptions{}) {
		return DefaultNavLinkOptions(), nil
	}
	if opts.CellSize == 0 {
		opts.CellSize = DefaultNavLinkCellSize
	}
	if opts.MaxDrop == 0 {
		opts.MaxDrop = DefaultNavLinkMaxDrop
	}
	if opts.MaxJumpDist == 0 {
		opts.MaxJumpDist = DefaultNavLinkMaxJumpDist
	}
	if opts.MaxJumpHeight == 0 {
		opts.MaxJumpHeight = DefaultNavLinkMaxJumpHeight
	}
	if opts.MaxClimb == 0 {
		opts.MaxClimb = DefaultNavLinkMaxClimb
	}
	if opts.MinSpacing == 0 {
		opts.MinSpacing = DefaultNavLinkMinSpacing
	}
	if opts.MaxSlopeDeg == 0 {
		opts.MaxSlopeDeg = DefaultNavLinkMaxSlopeDeg
	}
	if opts.AgentHeight == 0 {
		opts.AgentHeight = DefaultNavLinkAgentHeight
	}
	if opts.AgentRadius == 0 {
		opts.AgentRadius = DefaultNavLinkAgentRadius
	}
	if opts.MaxStep == 0 {
		opts.MaxStep = DefaultNavLinkMaxStep
	}
	if math.IsNaN(opts.CellSize) || math.IsInf(opts.CellSize, 0) || opts.CellSize <= 0 {
		return opts, fmt.Errorf("navlink: cell-size must be positive and finite, got %v", opts.CellSize)
	}
	if math.IsNaN(opts.MaxDrop) || math.IsInf(opts.MaxDrop, 0) || opts.MaxDrop < 0 {
		return opts, fmt.Errorf("navlink: max-drop must be >= 0 and finite, got %v", opts.MaxDrop)
	}
	if math.IsNaN(opts.MaxJumpDist) || math.IsInf(opts.MaxJumpDist, 0) || opts.MaxJumpDist < 0 {
		return opts, fmt.Errorf("navlink: max-jump-dist must be >= 0 and finite, got %v", opts.MaxJumpDist)
	}
	if math.IsNaN(opts.MaxJumpHeight) || math.IsInf(opts.MaxJumpHeight, 0) || opts.MaxJumpHeight < 0 {
		return opts, fmt.Errorf("navlink: max-jump-height must be >= 0 and finite, got %v", opts.MaxJumpHeight)
	}
	if math.IsNaN(opts.MaxClimb) || math.IsInf(opts.MaxClimb, 0) || opts.MaxClimb < 0 {
		return opts, fmt.Errorf("navlink: max-climb must be >= 0 and finite, got %v", opts.MaxClimb)
	}
	if math.IsNaN(opts.MinSpacing) || math.IsInf(opts.MinSpacing, 0) || opts.MinSpacing < 0 {
		return opts, fmt.Errorf("navlink: min-spacing must be >= 0 and finite, got %v", opts.MinSpacing)
	}
	if math.IsNaN(opts.MaxSlopeDeg) || math.IsInf(opts.MaxSlopeDeg, 0) || opts.MaxSlopeDeg < 0 || opts.MaxSlopeDeg >= 90 {
		return opts, fmt.Errorf("navlink: max-slope must be in [0, 90), got %v", opts.MaxSlopeDeg)
	}
	if math.IsNaN(opts.AgentHeight) || math.IsInf(opts.AgentHeight, 0) || opts.AgentHeight < 0 {
		return opts, fmt.Errorf("navlink: agent-height must be >= 0 and finite, got %v", opts.AgentHeight)
	}
	if math.IsNaN(opts.AgentRadius) || math.IsInf(opts.AgentRadius, 0) || opts.AgentRadius < 0 {
		return opts, fmt.Errorf("navlink: agent-radius must be >= 0 and finite, got %v", opts.AgentRadius)
	}
	if math.IsNaN(opts.MaxStep) || math.IsInf(opts.MaxStep, 0) || opts.MaxStep < 0 {
		return opts, fmt.Errorf("navlink: max-step must be >= 0 and finite, got %v", opts.MaxStep)
	}
	return opts, nil
}

// BuildNavLinks extracts deterministic off-mesh navigation links from all visible world-space geometry in sc.
func BuildNavLinks(sc *sceneclothedit1.Scene, opts NavLinkOptions) (*NavLinkSet, error) {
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
	return BuildNavLinksTriangles(tris, opts)
}

type navWalkCell struct {
	id       int
	ix, iz   int
	pos      [3]float64
	normal   [3]float64
	region   int
	isEdge   bool
	edgeDirs [][2]int
}

type navColumnHit struct {
	y      float64
	normal [3]float64
	triIdx int32
}

// navRayTriEps is a Möller-Trumbore ray-triangle test with a tiny barycentric tolerance so vertical column rays on shared quad diagonals never fall through floor seams.
func navRayTriEps(o, d [3]float64, t *[3][3]float64) (float64, bool) {
	const eps = 1e-7
	e1, e2 := scenecore3.Sub3(t[1], t[0]), scenecore3.Sub3(t[2], t[0])
	p := scenecore3.Cross3(d, e2)
	det := scenecore3.Dot3(e1, p)
	if math.Abs(det) < 1e-18 {
		return 0, false
	}
	inv := 1 / det
	s := scenecore3.Sub3(o, t[0])
	u := scenecore3.Dot3(s, p) * inv
	if u < -eps || u > 1+eps {
		return 0, false
	}
	q := scenecore3.Cross3(s, e1)
	v := scenecore3.Dot3(d, q) * inv
	if v < -eps || u+v > 1+eps {
		return 0, false
	}
	return scenecore3.Dot3(e2, q) * inv, true
}

// BuildNavLinksTriangles extracts deterministic off-mesh navigation links from world-space triangles.
func BuildNavLinksTriangles(inputTris [][3][3]float64, opts NavLinkOptions) (*NavLinkSet, error) {
	return BuildNavLinksGround(inputTris, nil, opts)
}

// BuildNavLinksGround is BuildNavLinksTriangles with what each triangle is to someone walking on it: links join only solid ones, and not where a liquid stands too deep above them. Nil kinds are all solid.
func BuildNavLinksGround(inputTris [][3][3]float64, kinds []ground.Kind, opts NavLinkOptions) (*NavLinkSet, error) {
	cfg, err := normalizeNavLinkOptions(opts)
	if err != nil {
		return nil, err
	}
	if kinds != nil && len(kinds) != len(inputTris) {
		return nil, fmt.Errorf("navlink: %d ground kinds for %d triangles", len(kinds), len(inputTris))
	}

	out := &NavLinkSet{
		CellSize:      cfg.CellSize,
		MaxDrop:       cfg.MaxDrop,
		MaxJumpDist:   cfg.MaxJumpDist,
		MaxJumpHeight: cfg.MaxJumpHeight,
		MaxClimb:      cfg.MaxClimb,
		MinSpacing:    cfg.MinSpacing,
		Links:         make([]NavLink, 0),
		Stats:         NavLinkStats{InputTriangles: len(inputTris)},
	}
	if len(inputTris) == 0 {
		return out, nil
	}

	validTris := make([][3][3]float64, 0, len(inputTris))
	validNormals := make([][3]float64, 0, len(inputTris))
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
			validNormals = append(validNormals, [3]float64{cr[0] / nLen, cr[1] / nLen, cr[2] / nLen})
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
	if int64(nx)*int64(nz) > maxNavLinkGridCells {
		return nil, fmt.Errorf("navlink: XZ grid %dx%d (%d cells) exceeds limit %d; increase -cell-size", nx, nz, int64(nx)*int64(nz), maxNavLinkGridCells)
	}

	bvh := scenecore8.NewSurfaceBVH(validTris)
	liquids := ground.NewLiquids(validTris, liquidTris, liquidKinds)
	cosMaxSlope := math.Cos(cfg.MaxSlopeDeg * math.Pi / 180.0)
	yTop := bMax[1] + 1.0
	rayLen := (bMax[1] - bMin[1]) + 2.0
	downDir := [3]float64{0, -1, 0}

	// 1. Extract multi-layer walkable surface cells per (ix, iz) column.
	colCells := make([][]int, nx*nz)
	var cells []navWalkCell
	var hitsBuf []navColumnHit

	for iz := range nz {
		cz := bMin[2] + (float64(iz)+0.5)*cs
		for ix := range nx {
			cx := bMin[0] + (float64(ix)+0.5)*cs
			hitsBuf = hitsBuf[:0]
			orig := [3]float64{cx, yTop, cz}
			bvh.Walk(orig, downDir, 0, rayLen, func(ti int32) bool {
				if t, ok := navRayTriEps(orig, downDir, &validTris[ti]); ok && t >= 0 && t <= rayLen {
					hitsBuf = append(hitsBuf, navColumnHit{
						y:      yTop - t,
						normal: validNormals[ti],
						triIdx: ti,
					})
				}
				return true
			})
			if len(hitsBuf) == 0 {
				continue
			}
			slices.SortFunc(hitsBuf, func(a, b navColumnHit) int {
				if c := cmp.Compare(a.y, b.y); c != 0 {
					return c
				}
				return cmp.Compare(a.triIdx, b.triIdx)
			})

			// Keep walkable hits that have vertical headroom clearance and merge near-coplanar duplicates.
			for hi, h := range hitsBuf {
				if h.normal[1] <= 0 || h.normal[1] < cosMaxSlope-1e-6 || triKinds != nil && triKinds[h.triIdx] != ground.Solid || liquids.Flooded(int(h.triIdx), [3]float64{cx, h.y, cz}) {
					continue
				}
				// Check headroom against any higher hit in this column.
				if cfg.AgentHeight > 0 {
					blocked := false
					for j := hi + 1; j < len(hitsBuf); j++ {
						dy := hitsBuf[j].y - h.y
						if dy <= 0.05 {
							continue
						}
						if dy < cfg.AgentHeight-0.02 {
							blocked = true
						}
						break
					}
					if blocked {
						continue
					}
				}
				colIdx := iz*nx + ix
				// Merge with previous walkable layer in the same column if within 0.15 m.
				if prev := colCells[colIdx]; len(prev) > 0 {
					lastID := prev[len(prev)-1]
					if math.Abs(h.y-cells[lastID].pos[1]) < 0.15 {
						if h.y > cells[lastID].pos[1] {
							cells[lastID].pos[1] = h.y
							cells[lastID].normal = h.normal
						}
						continue
					}
				}
				id := len(cells)
				cells = append(cells, navWalkCell{
					id:     id,
					ix:     ix,
					iz:     iz,
					pos:    [3]float64{cx, h.y, cz},
					normal: h.normal,
					region: -1,
				})
				colCells[colIdx] = append(colCells[colIdx], id)
			}
		}
	}

	out.Stats.WalkableCells = len(cells)
	if len(cells) == 0 {
		return out, nil
	}

	// 2. Build 4-connected walkable adjacency, find connected regions and mark boundary ledge cells.
	cardinalDirs := [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	adj := make([][]int, len(cells))

	torsoStep := max(cfg.MaxStep+0.08, 0.48)
	headCheck := max(torsoStep+0.2, cfg.AgentHeight-0.15)

	walkableConnected := func(a, b *navWalkCell) bool {
		if math.Abs(a.pos[1]-b.pos[1]) > cfg.MaxStep+1e-4 {
			return false
		}
		baseY := math.Max(a.pos[1], b.pos[1])
		// Check torso and head clearance along the horizontal step so waist-high barriers break walkability.
		for _, h := range [2]float64{torsoStep, headCheck} {
			if cfg.AgentHeight > 0 && h > cfg.AgentHeight {
				continue
			}
			p0 := [3]float64{a.pos[0], baseY + h, a.pos[2]}
			p1 := [3]float64{b.pos[0], baseY + h, b.pos[2]}
			if !navSegmentClear(bvh, p0, p1) {
				return false
			}
		}
		return true
	}

	var ledgeCells []int
	for i := range cells {
		c := &cells[i]
		for _, d := range cardinalDirs {
			nxIdx, nzIdx := c.ix+d[0], c.iz+d[1]
			foundNeighbor := false
			if nxIdx >= 0 && nxIdx < nx && nzIdx >= 0 && nzIdx < nz {
				for _, nbID := range colCells[nzIdx*nx+nxIdx] {
					if walkableConnected(c, &cells[nbID]) {
						adj[i] = append(adj[i], nbID)
						foundNeighbor = true
						break
					}
				}
			}
			if !foundNeighbor {
				c.isEdge = true
				c.edgeDirs = append(c.edgeDirs, d)
			}
		}
		if c.isEdge {
			ledgeCells = append(ledgeCells, i)
		}
	}
	out.Stats.LedgeCells = len(ledgeCells)

	// Flood-fill walkable connected components.
	regionCount := 0
	queue := make([]int, 0, len(cells))
	for i := range cells {
		if cells[i].region >= 0 {
			continue
		}
		rid := regionCount
		regionCount++
		cells[i].region = rid
		queue = append(queue[:0], i)
		for head := 0; head < len(queue); head++ {
			cur := queue[head]
			for _, nb := range adj[cur] {
				if cells[nb].region < 0 {
					cells[nb].region = rid
					queue = append(queue, nb)
				}
			}
		}
	}
	out.Stats.Regions = regionCount

	// 3. Detect the 4 off-mesh traversal link types from boundary ledge cells.
	var candidates []NavLink

	maxDropSteps := max(2, int(math.Ceil(2.0/cs)))
	maxClimbSteps := max(1, int(math.Ceil(1.5/cs)))
	maxJumpSteps := int(math.Floor(cfg.MaxJumpDist / cs))
	maxVaultSteps := max(1, int(math.Ceil(2.0/cs)))

	for _, cid := range ledgeCells {
		a := &cells[cid]
		for _, d := range a.edgeDirs {
			// --- 3a. Drop-down (one-way safe fall from high ledge A to lower floor B) ---
			if cfg.MaxDrop > cfg.MaxStep {
				for k := 1; k <= maxDropSteps; k++ {
					tx, tz := a.ix+k*d[0], a.iz+k*d[1]
					if tx < 0 || tx >= nx || tz < 0 || tz >= nz {
						break
					}
					bestB := -1
					bestY := math.Inf(-1)
					for _, bid := range colCells[tz*nx+tx] {
						b := &cells[bid]
						drop := a.pos[1] - b.pos[1]
						if drop > cfg.MaxStep+1e-4 && drop <= cfg.MaxDrop+1e-4 {
							if b.pos[1] > bestY {
								bestY = b.pos[1]
								bestB = bid
							}
						}
					}
					if bestB < 0 {
						continue
					}
					b := &cells[bestB]
					hd := math.Hypot(b.pos[0]-a.pos[0], b.pos[2]-a.pos[2])
					drop := a.pos[1] - b.pos[1]
					apexY := a.pos[1] + 0.15
					if !navArcClear(bvh, a.pos, b.pos, apexY, cfg.AgentHeight, cfg.AgentRadius, 10) {
						continue
					}
					// Verify clear vertical shaft above landing cell B up to A's height.
					if !navSegmentClear(bvh, [3]float64{b.pos[0], b.pos[1] + 0.25, b.pos[2]}, [3]float64{b.pos[0], a.pos[1] + 0.25, b.pos[2]}) {
						continue
					}
					candidates = append(candidates, NavLink{
						Type:           NavLinkDropDown,
						Start:          a.pos,
						End:            b.pos,
						Bidirectional:  false,
						HorizontalDist: hd,
						VerticalDelta:  b.pos[1] - a.pos[1],
						ArcApex:        navParabolaApex(a.pos, b.pos, apexY),
						CostMultiplier: 1.0 + 0.25*(drop/math.Max(cfg.MaxDrop, 0.1)),
					})
					break
				}
			}

			// --- 3b. Climb-up (one-way vertical climb/mantle from lower floor B up to elevated ledge A) ---
			if cfg.MaxClimb > cfg.MaxStep {
				for k := 1; k <= maxClimbSteps; k++ {
					tx, tz := a.ix+k*d[0], a.iz+k*d[1]
					if tx < 0 || tx >= nx || tz < 0 || tz >= nz {
						break
					}
					bestB := -1
					bestY := math.Inf(-1)
					for _, bid := range colCells[tz*nx+tx] {
						b := &cells[bid]
						rise := a.pos[1] - b.pos[1]
						if rise > cfg.MaxStep+1e-4 && rise <= cfg.MaxClimb+1e-4 {
							if b.pos[1] > bestY {
								bestY = b.pos[1]
								bestB = bid
							}
						}
					}
					if bestB < 0 {
						continue
					}
					b := &cells[bestB]
					hd := math.Hypot(a.pos[0]-b.pos[0], a.pos[2]-b.pos[2])
					rise := a.pos[1] - b.pos[1]
					// Clear vertical climb shaft above B up to A.y + headroom margin.
					topShaftY := a.pos[1] + math.Max(0.4, cfg.AgentHeight*0.5)
					if !navSegmentClear(bvh, [3]float64{b.pos[0], b.pos[1] + 0.25, b.pos[2]}, [3]float64{b.pos[0], topShaftY, b.pos[2]}) {
						continue
					}
					// Clear horizontal mantle onto ledge A above lip (rejects ledges blocked by railings or walls).
					mantleClear := true
					for _, lift := range [2]float64{0.25, math.Max(0.5, cfg.AgentHeight-0.15)} {
						if !navSegmentClear(bvh, [3]float64{b.pos[0], a.pos[1] + lift, b.pos[2]}, [3]float64{a.pos[0], a.pos[1] + lift, a.pos[2]}) {
							mantleClear = false
							break
						}
					}
					if !mantleClear {
						continue
					}
					apexY := a.pos[1] + 0.35
					candidates = append(candidates, NavLink{
						Type:           NavLinkClimbUp,
						Start:          b.pos,
						End:            a.pos,
						Bidirectional:  false,
						HorizontalDist: hd,
						VerticalDelta:  rise,
						ArcApex:        navParabolaApex(b.pos, a.pos, apexY),
						CostMultiplier: 2.0 + 0.5*(rise/math.Max(cfg.MaxClimb, 0.1)),
					})
					break
				}
			}

			// --- 3c. Vault (bidirectional hop over low obstacle/wall 0.5m..1.35m tall) ---
			for k := 1; k <= maxVaultSteps; k++ {
				tx, tz := a.ix+k*d[0], a.iz+k*d[1]
				if tx < 0 || tx >= nx || tz < 0 || tz >= nz {
					break
				}
				foundVault := false
				for _, bid := range colCells[tz*nx+tx] {
					if bid <= cid {
						continue
					}
					b := &cells[bid]
					if math.Abs(a.pos[1]-b.pos[1]) > math.Max(cfg.MaxStep, 0.6) {
						continue
					}
					if k == 1 && slices.Contains(adj[cid], bid) {
						continue
					}
					hd := math.Hypot(b.pos[0]-a.pos[0], b.pos[2]-a.pos[2])
					if hd > 2.0+1e-4 {
						continue
					}
					baseY := math.Max(a.pos[1], b.pos[1])
					barrierH, ok := measureVaultBarrier(bvh, a.pos, b.pos, baseY)
					if !ok {
						continue
					}
					apexY := baseY + barrierH + NavLinkVaultApexLift
					if !navArcClear(bvh, a.pos, b.pos, apexY, cfg.AgentHeight, cfg.AgentRadius, 10) {
						continue
					}
					candidates = append(candidates, NavLink{
						Type:           NavLinkVault,
						Start:          a.pos,
						End:            b.pos,
						Bidirectional:  true,
						HorizontalDist: hd,
						VerticalDelta:  b.pos[1] - a.pos[1],
						ArcApex:        navParabolaApex(a.pos, b.pos, apexY),
						CostMultiplier: 1.4 + 0.3*(barrierH/DefaultNavLinkMaxVaultHeight),
					})
					foundVault = true
					break
				}
				if foundVault {
					break
				}
			}

			// --- 3d. Jump-gap (bidirectional horizontal jump across chasm/pit) ---
			if cfg.MaxJumpDist > cs {
				for k := 2; k <= maxJumpSteps; k++ {
					tx, tz := a.ix+k*d[0], a.iz+k*d[1]
					if tx < 0 || tx >= nx || tz < 0 || tz >= nz {
						break
					}
					for _, bid := range colCells[tz*nx+tx] {
						if bid <= cid {
							continue
						}
						b := &cells[bid]
						if !b.isEdge {
							continue
						}
						dy := b.pos[1] - a.pos[1]
						if math.Abs(dy) > cfg.MaxJumpHeight+1e-4 {
							continue
						}
						hd := math.Hypot(b.pos[0]-a.pos[0], b.pos[2]-a.pos[2])
						if hd <= cs*1.2 || hd > cfg.MaxJumpDist+1e-4 {
							continue
						}
						// Verify at least one intermediate column is an actual gap/chasm (no floor within MaxStep).
						minY := math.Min(a.pos[1], b.pos[1])
						maxY := math.Max(a.pos[1], b.pos[1])
						hasGap := false
						for m := 1; m < k; m++ {
							mx, mz := a.ix+m*d[0], a.iz+m*d[1]
							colHasFloor := false
							for _, mid := range colCells[mz*nx+mx] {
								my := cells[mid].pos[1]
								if my >= minY-cfg.MaxStep-1e-4 && my <= maxY+cfg.MaxStep+1e-4 {
									colHasFloor = true
									break
								}
							}
							if !colHasFloor {
								hasGap = true
								break
							}
						}
						if !hasGap {
							continue
						}
						// Reject if a low wall rises between A and B (that belongs to vault, not jump-gap).
						if !navSegmentClear(bvh, [3]float64{a.pos[0], maxY + 0.35, a.pos[2]}, [3]float64{b.pos[0], maxY + 0.35, b.pos[2]}) {
							continue
						}
						jumpLift := math.Max(0.4, math.Min(1.2, 0.35+0.15*hd))
						apexY := maxY + jumpLift
						if !navArcClear(bvh, a.pos, b.pos, apexY, cfg.AgentHeight, cfg.AgentRadius, 12) {
							continue
						}
						candidates = append(candidates, NavLink{
							Type:           NavLinkJumpGap,
							Start:          a.pos,
							End:            b.pos,
							Bidirectional:  true,
							HorizontalDist: hd,
							VerticalDelta:  dy,
							ArcApex:        navParabolaApex(a.pos, b.pos, apexY),
							CostMultiplier: 1.5 + 0.3*(hd/math.Max(cfg.MaxJumpDist, 0.1)),
						})
					}
				}
			}
		}
	}

	// 4. Deterministic sort and spatial deduplication per link type.
	slices.SortFunc(candidates, func(a, b NavLink) int {
		if c := cmp.Compare(navLinkTypeOrder(a.Type), navLinkTypeOrder(b.Type)); c != 0 {
			return c
		}
		if c := cmp.Compare(a.HorizontalDist, b.HorizontalDist); c != 0 {
			return c
		}
		if c := navCmpVec3(a.Start, b.Start); c != 0 {
			return c
		}
		return navCmpVec3(a.End, b.End)
	})

	kept := make([]NavLink, 0, len(candidates))
	minSpacingSq := cfg.MinSpacing * cfg.MinSpacing
	for _, cand := range candidates {
		dup := false
		if cfg.MinSpacing > 0 {
			for i := range kept {
				if kept[i].Type != cand.Type {
					continue
				}
				if navDistSq3(cand.Start, kept[i].Start) < minSpacingSq && navDistSq3(cand.End, kept[i].End) < minSpacingSq {
					dup = true
					break
				}
				if cand.Bidirectional && navDistSq3(cand.Start, kept[i].End) < minSpacingSq && navDistSq3(cand.End, kept[i].Start) < minSpacingSq {
					dup = true
					break
				}
			}
		}
		if !dup {
			kept = append(kept, cand)
		}
	}

	// Final deterministic ordering and sequential ID assignment.
	slices.SortFunc(kept, func(a, b NavLink) int {
		if c := cmp.Compare(navLinkTypeOrder(a.Type), navLinkTypeOrder(b.Type)); c != 0 {
			return c
		}
		if c := navCmpVec3(a.Start, b.Start); c != 0 {
			return c
		}
		return navCmpVec3(a.End, b.End)
	})

	for i := range kept {
		kept[i].ID = i
		switch kept[i].Type {
		case NavLinkJumpGap:
			out.Stats.JumpGap++
		case NavLinkDropDown:
			out.Stats.DropDown++
		case NavLinkVault:
			out.Stats.Vault++
		case NavLinkClimbUp:
			out.Stats.ClimbUp++
		}
	}
	out.Links = kept
	out.Stats.TotalLinks = len(kept)
	return out, nil
}

// measureVaultBarrier checks whether a barrier of height in [0.5m, 1.35m] separates a and b above baseY.
func measureVaultBarrier(bvh *scenecore7.SurfaceBVH, a, b [3]float64, baseY float64) (float64, bool) {
	// Must have solid obstacle at minimum vault height (0.50 m).
	if navSegmentClear(bvh, [3]float64{a[0], baseY + DefaultNavLinkMinVaultHeight, a[2]}, [3]float64{b[0], baseY + DefaultNavLinkMinVaultHeight, b[2]}) {
		return 0, false
	}
	// Must be open just above maximum vault height (1.35 m + 0.05 m margin).
	if !navSegmentClear(bvh, [3]float64{a[0], baseY + DefaultNavLinkMaxVaultHeight + 0.05, a[2]}, [3]float64{b[0], baseY + DefaultNavLinkMaxVaultHeight + 0.05, b[2]}) {
		return 0, false
	}
	// Sweep upward in 0.05 m increments to locate the top of the barrier.
	highestHit := DefaultNavLinkMinVaultHeight
	const step = 0.05
	for h := DefaultNavLinkMinVaultHeight + step; h <= DefaultNavLinkMaxVaultHeight+1e-6; h += step {
		if !navSegmentClear(bvh, [3]float64{a[0], baseY + h, a[2]}, [3]float64{b[0], baseY + h, b[2]}) {
			highestHit = h
		}
	}
	if highestHit < DefaultNavLinkMinVaultHeight || highestHit > DefaultNavLinkMaxVaultHeight+1e-6 {
		return 0, false
	}
	return highestHit, true
}

func navSegmentClear(bvh *scenecore7.SurfaceBVH, p0, p1 [3]float64) bool {
	d := scenecore3.Sub3(p1, p0)
	dist := math.Sqrt(scenecore3.Dot3(d, d))
	if dist < 1e-6 {
		return true
	}
	dir := [3]float64{d[0] / dist, d[1] / dist, d[2] / dist}
	eps := math.Min(1e-3, dist*0.05)
	return !bvh.AnyHit(p0, dir, eps, dist-eps, -1)
}

func navParabolaPoint(start, end [3]float64, apexY, u float64) [3]float64 {
	x := start[0] + (end[0]-start[0])*u
	z := start[2] + (end[2]-start[2])*u
	y0, y1 := start[1], end[1]
	top := math.Max(apexY, math.Max(y0, y1))
	s0 := math.Sqrt(math.Max(0, top-y0))
	s1 := math.Sqrt(math.Max(0, top-y1))
	var y float64
	if s0+s1 < 1e-9 {
		y = y0 + (y1-y0)*u
	} else {
		uPeak := s0 / (s0 + s1)
		du := u - uPeak
		y = top - (s0+s1)*(s0+s1)*du*du
	}
	return [3]float64{x, y, z}
}

func navParabolaApex(start, end [3]float64, apexY float64) [3]float64 {
	y0, y1 := start[1], end[1]
	top := math.Max(apexY, math.Max(y0, y1))
	s0 := math.Sqrt(math.Max(0, top-y0))
	s1 := math.Sqrt(math.Max(0, top-y1))
	uPeak := 0.5
	if s0+s1 > 1e-9 {
		uPeak = s0 / (s0 + s1)
	}
	return navParabolaPoint(start, end, top, uPeak)
}

func navArcClear(bvh *scenecore7.SurfaceBVH, start, end [3]float64, apexY, agentHeight, agentRadius float64, samples int) bool {
	if samples < 2 {
		samples = 2
	}
	lifts := []float64{0.25}
	if agentHeight > 0.5 {
		lifts = append(lifts, agentHeight*0.5, math.Max(0.4, agentHeight-0.1))
	}

	dx, dz := end[0]-start[0], end[2]-start[2]
	hd := math.Hypot(dx, dz)
	var lat [3]float64
	hasLat := false
	if hd > 1e-6 && agentRadius > 0.05 {
		lat = [3]float64{-dz / hd * (agentRadius * 0.5), 0, dx / hd * (agentRadius * 0.5)}
		hasLat = true
	}

	prev := navParabolaPoint(start, end, apexY, 0)
	for i := 1; i <= samples; i++ {
		u := float64(i) / float64(samples)
		cur := navParabolaPoint(start, end, apexY, u)
		for li, lift := range lifts {
			p0 := [3]float64{prev[0], prev[1] + lift, prev[2]}
			p1 := [3]float64{cur[0], cur[1] + lift, cur[2]}
			if !navSegmentClear(bvh, p0, p1) {
				return false
			}
			// Check lateral agent width at torso height.
			if hasLat && li == 1 {
				if !navSegmentClear(bvh, scenecore1.Add3(p0, lat), scenecore1.Add3(p1, lat)) {
					return false
				}
				if !navSegmentClear(bvh, scenecore3.Sub3(p0, lat), scenecore3.Sub3(p1, lat)) {
					return false
				}
			}
		}
		prev = cur
	}
	return true
}

func navCmpVec3(a, b [3]float64) int {
	if c := cmp.Compare(a[0], b[0]); c != 0 {
		return c
	}
	if c := cmp.Compare(a[1], b[1]); c != 0 {
		return c
	}
	return cmp.Compare(a[2], b[2])
}

func navDistSq3(a, b [3]float64) float64 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return dx*dx + dy*dy + dz*dz
}

// navLinkColor returns the sRGB color for each off-mesh link type:
// green = jump-gap, blue = drop-down, yellow = vault, magenta = climb-up.
func navLinkColor(t NavLinkType) [3]float64 {
	switch t {
	case NavLinkJumpGap:
		return [3]float64{0.16, 0.90, 0.30}
	case NavLinkDropDown:
		return [3]float64{0.18, 0.52, 0.98}
	case NavLinkVault:
		return [3]float64{0.98, 0.85, 0.16}
	case NavLinkClimbUp:
		return [3]float64{0.92, 0.24, 0.88}
	default:
		return [3]float64{0.90, 0.90, 0.90}
	}
}

// BuildNavLinksDebugScene builds a color-coded 3D visualization Scene with parabolic arc ribbons and endpoint markers.
func BuildNavLinksDebugScene(set *NavLinkSet) (*sceneclothedit1.Scene, error) {
	if set == nil {
		return nil, errors.New("navlink: nil link set")
	}
	if len(set.Links) == 0 {
		return nil, errors.New("navlink: no off-mesh links to visualize")
	}

	typeOrder := []NavLinkType{NavLinkJumpGap, NavLinkDropDown, NavLinkVault, NavLinkClimbUp}
	byType := make(map[NavLinkType][]NavLink, len(typeOrder))
	for _, l := range set.Links {
		byType[l.Type] = append(byType[l.Type], l)
	}

	parts := make([]scenemodel.Part, 0, len(typeOrder))
	matNames := make(map[uint32]string, len(typeOrder))

	const (
		arcSamples   = 16
		ribbonHalfW  = 0.07
		markerHalf   = 0.11
		endpointLift = 0.04
	)

	for _, lt := range typeOrder {
		links := byType[lt]
		if len(links) == 0 {
			continue
		}
		var pos []math3d.Vec3
		var nrm []math3d.Vec3
		var idx []uint32

		for _, l := range links {
			s := [3]float64{l.Start[0], l.Start[1] + endpointLift, l.Start[2]}
			e := [3]float64{l.End[0], l.End[1] + endpointLift, l.End[2]}
			apexY := l.ArcApex[1] + endpointLift

			// Compute horizontal lateral direction for ribbon width.
			dx, dz := e[0]-s[0], e[2]-s[2]
			hd := math.Hypot(dx, dz)
			side := [3]float64{1, 0, 0}
			if hd > 1e-6 {
				side = [3]float64{-dz / hd, 0, dx / hd}
			}

			pts := make([][3]float64, arcSamples+1)
			for i := 0; i <= arcSamples; i++ {
				u := float64(i) / float64(arcSamples)
				pts[i] = navParabolaPoint(s, e, apexY, u)
			}

			base := uint32(len(pos))
			for i := 0; i <= arcSamples; i++ {
				var tang [3]float64
				if i == 0 {
					tang = scenecore3.Sub3(pts[1], pts[0])
				} else if i == arcSamples {
					tang = scenecore3.Sub3(pts[arcSamples], pts[arcSamples-1])
				} else {
					tang = scenecore3.Sub3(pts[i+1], pts[i-1])
				}
				n := scenecore3.Cross3(side, tang)
				nLen := math.Sqrt(scenecore3.Dot3(n, n))
				if nLen > 1e-9 {
					n = [3]float64{n[0] / nLen, n[1] / nLen, n[2] / nLen}
				} else {
					n = [3]float64{0, 1, 0}
				}
				nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
				left := [3]float64{pts[i][0] - side[0]*ribbonHalfW, pts[i][1] - side[1]*ribbonHalfW, pts[i][2] - side[2]*ribbonHalfW}
				right := [3]float64{pts[i][0] + side[0]*ribbonHalfW, pts[i][1] + side[1]*ribbonHalfW, pts[i][2] + side[2]*ribbonHalfW}
				pos = append(pos,
					math3d.Vec3{X: float32(left[0]), Y: float32(left[1]), Z: float32(left[2])},
					math3d.Vec3{X: float32(right[0]), Y: float32(right[1]), Z: float32(right[2])},
				)
				nrm = append(nrm, nv, nv)
			}
			for i := 0; i < arcSamples; i++ {
				r0 := base + uint32(i*2)
				r1 := r0 + 2
				idx = append(idx, r0, r0+1, r1+1, r0, r1+1, r1)
			}

			// Add start and end marker cubes.
			for _, ep := range [2][3]float64{l.Start, l.End} {
				lo := [3]float64{ep[0] - markerHalf, ep[1] + 0.01, ep[2] - markerHalf}
				hi := [3]float64{ep[0] + markerHalf, ep[1] + 0.01 + markerHalf*2, ep[2] + markerHalf}
				bPos, bNrm, bIdx := buildDebugBoxMesh(lo, hi)
				mBase := uint32(len(pos))
				pos = append(pos, bPos...)
				nrm = append(nrm, bNrm...)
				for _, bi := range bIdx {
					idx = append(idx, mBase+bi)
				}
			}
		}

		c := navLinkColor(lt)
		matID := uint32(len(parts) + 1)
		matName := fmt.Sprintf("navlink_%s", string(lt))
		matNames[matID] = matName
		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: pos,
				Normals:   nrm,
				Indices:   idx,
			},
			MeshID:     matID,
			MaterialID: matID,
			Material: scenemodel.Material{
				Name: matName,
				BaseColor: math3d.Vec4{
					X: float32(scenecore1.SrgbToLinear(c[0])),
					Y: float32(scenecore1.SrgbToLinear(c[1])),
					Z: float32(scenecore1.SrgbToLinear(c[2])),
					W: 0.92,
				},
				Emissive: math3d.Vec3{
					X: float32(scenecore1.SrgbToLinear(c[0]) * 0.45),
					Y: float32(scenecore1.SrgbToLinear(c[1]) * 0.45),
					Z: float32(scenecore1.SrgbToLinear(c[2]) * 0.45),
				},
				Roughness:   0.35,
				DoubleSided: true,
			},
		})
	}

	root := scene3d.NewNode("main")
	dbgNode := scene3d.NewNode("navlinks_debug")
	if err := root.AddChild(dbgNode); err != nil {
		return nil, err
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"navlinks_debug": dbgNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   dbgNode,
			Object: "navlinks_debug",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}
	return &sceneclothedit1.Scene{
		Path:          "navlinks_debug.glb",
		Built:         built,
		MaterialNames: matNames,
	}, nil
}

// EncodeNavLinksDebugGLB encodes color-coded off-mesh link parabolic ribbons and endpoint markers as a binary .glb.
func EncodeNavLinksDebugGLB(set *NavLinkSet) ([]byte, error) {
	sc, err := BuildNavLinksDebugScene(set)
	if err != nil {
		return nil, err
	}
	return sceneexportglb.EncodeGLBFull(sc.Built, nil)
}
