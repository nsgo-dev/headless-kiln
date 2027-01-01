package authoruv

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultUDIMMaxTiles is the default maximum number of UDIM tiles for PackBuiltUDIMLayout.
	DefaultUDIMMaxTiles = 4
	// DefaultUDIMMargin is the default UV-space margin between packed islands and tile borders (1% of tile width).
	DefaultUDIMMargin = 0.01

	udimPackGridSize   = 4096
	udimBoundaryEps    = 1e-5
	udimMaxCrossSample = 64
)

// UDIMSplitMode controls how UV islands are partitioned across UDIM tiles.
type UDIMSplitMode string

const (
	UDIMSplitAuto     UDIMSplitMode = "auto"
	UDIMSplitMaterial UDIMSplitMode = "material"
	UDIMSplitIsland   UDIMSplitMode = "island"
)

// ParseUDIMSplitMode parses a -split-by flag value.
func ParseUDIMSplitMode(s string) (UDIMSplitMode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "auto":
		return UDIMSplitAuto, nil
	case "material":
		return UDIMSplitMaterial, nil
	case "island":
		return UDIMSplitIsland, nil
	default:
		return "", fmt.Errorf("unknown split-by mode %q (want material, island or auto)", s)
	}
}

// UDIMTileID returns the standard Mari/Blender UDIM tile ID (1001 + tileU + 10*tileV)
// for tileU in [0..9] and tileV >= 0.
func UDIMTileID(tileU, tileV int) (int, error) {
	if tileU < 0 || tileU > 9 || tileV < 0 {
		return 0, fmt.Errorf("invalid UDIM tile coordinates (%d, %d): want tileU in [0..9], tileV >= 0", tileU, tileV)
	}
	return 1001 + tileU + 10*tileV, nil
}

// UDIMTileForIndex maps a 0-based tile index to its standard UDIM tile ID (1001, 1002, ..., 1010, 1011, ...).
func UDIMTileForIndex(idx int) int {
	if idx < 0 {
		idx = 0
	}
	return 1001 + (idx % 10) + 10*(idx/10)
}

// UDIMTileCoords converts a UDIM tile ID (>= 1001) into (tileU, tileV) integer UV offsets.
func UDIMTileCoords(tileID int) (tileU, tileV int, ok bool) {
	if tileID < 1001 {
		return 0, 0, false
	}
	off := tileID - 1001
	return off % 10, off / 10, true
}

// UDIMPackOptions configures PackBuiltUDIMLayout.
type UDIMPackOptions struct {
	// SplitBy selects island grouping: material, island, or auto (default auto).
	SplitBy UDIMSplitMode
	// MaxTiles caps the number of UDIM tiles allocated (default DefaultUDIMMaxTiles).
	MaxTiles int
	// Margin is the UV-space padding in [0, 0.25) between islands and tile borders (default DefaultUDIMMargin when < 0).
	Margin float64
	// EqualizeTD enforces a single shared texel density across all UDIM tiles.
	EqualizeTD bool
	// AllowRotate permits rotating islands to their minimum-area OBB and quarter-turning during packing (default true when nil).
	AllowRotate *bool
}

// UDIMTileSummary describes one populated UDIM tile after packing.
type UDIMTileSummary struct {
	Tile         int     `json:"tile"`
	TileU        int     `json:"tileU"`
	TileV        int     `json:"tileV"`
	Material     string  `json:"material,omitempty"`
	Islands      int     `json:"islands"`
	Triangles    int     `json:"triangles"`
	CoveragePct  float64 `json:"coveragePct"`
	TexelDensity float64 `json:"texelDensity,omitempty"`
}

// UDIMPackReport summarizes what PackBuiltUDIMLayout packed across UDIM tiles.
type UDIMPackReport struct {
	SplitBy         UDIMSplitMode     `json:"splitBy"`
	EqualizedTD     bool              `json:"equalizedTD"`
	Margin          float64           `json:"margin"`
	TotalIslands    int               `json:"totalIslands"`
	TotalTriangles  int               `json:"totalTriangles"`
	TileIDs         []int             `json:"tileIds"`
	Tiles           []UDIMTileSummary `json:"tiles"`
	MinTexelDensity float64           `json:"minTexelDensity,omitempty"`
	MaxTexelDensity float64           `json:"maxTexelDensity,omitempty"`
}

// UDIMCrossing describes a triangle whose TEXCOORD_0 UVs cross an integer UDIM tile boundary.
type UDIMCrossing struct {
	Object   string  `json:"object,omitempty"`
	Part     int     `json:"part"`
	Triangle int     `json:"triangle"`
	MinU     float64 `json:"minU"`
	MaxU     float64 `json:"maxU"`
	MinV     float64 `json:"minV"`
	MaxV     float64 `json:"maxV"`
	TileFrom int     `json:"tileFrom,omitempty"`
	TileTo   int     `json:"tileTo,omitempty"`
}

// UDIMAuditTile summarizes UV occupancy for one UDIM tile.
type UDIMAuditTile struct {
	Tile        int     `json:"tile"`
	TileU       int     `json:"tileU"`
	TileV       int     `json:"tileV"`
	Islands     int     `json:"islands"`
	Triangles   int     `json:"triangles"`
	CoveragePct float64 `json:"coveragePct"`
}

// UDIMAuditReport summarizes UDIM tile occupancy and boundary crossing compliance for TEXCOORD_0.
type UDIMAuditReport struct {
	Passed              bool            `json:"passed"`
	TotalIslands        int             `json:"totalIslands"`
	TotalTriangles      int             `json:"totalTriangles"`
	TileIDs             []int           `json:"tileIds"`
	Tiles               []UDIMAuditTile `json:"tiles"`
	CrossingTriangles   int             `json:"crossingTriangles"`
	OutOfRangeTriangles int             `json:"outOfRangeTriangles,omitempty"`
	Crossings           []UDIMCrossing  `json:"crossings,omitempty"`
}

// UDIMTileMeshInfo describes one per-tile mesh emitted by SplitBuiltUDIMMeshes.
type UDIMTileMeshInfo struct {
	Tile         int    `json:"tile"`
	TileU        int    `json:"tileU"`
	TileV        int    `json:"tileV"`
	NodeName     string `json:"nodeName"`
	MaterialName string `json:"materialName"`
	Triangles    int    `json:"triangles"`
	Vertices     int    `json:"vertices"`
}

// UDIMSplitReport summarizes per-tile mesh splitting.
type UDIMSplitReport struct {
	TileIDs        []int              `json:"tileIds"`
	Tiles          []UDIMTileMeshInfo `json:"tiles"`
	TotalTriangles int                `json:"totalTriangles"`
}

// UDIMCollapseReport summarizes single-tile extraction and normalization into [0,1]^2.
type UDIMCollapseReport struct {
	Tile             int `json:"tile"`
	TileU            int `json:"tileU"`
	TileV            int `json:"tileV"`
	Triangles        int `json:"triangles"`
	Vertices         int `json:"vertices"`
	DroppedTriangles int `json:"droppedTriangles"`
}

type udimIsland struct {
	uvIsland
	drawable *scenemodel.Drawable
	part     *scenemodel.Part
	matKey   string
	matLabel string
}

// PackBuiltUDIMLayout groups TEXCOORD_0 UV islands into UDIM tiles (1001..100N)
// by material or balanced surface area, packs each group inside its unit tile
// with zero cross-tile bleed, and optionally equalizes texel density across tiles.
func PackBuiltUDIMLayout(b *scenemodel.Built, opts UDIMPackOptions) (UDIMPackReport, error) {
	if b == nil {
		return UDIMPackReport{}, errors.New("udim pack: nil built scene")
	}
	mode := opts.SplitBy
	if mode == "" {
		mode = UDIMSplitAuto
	}
	if _, err := ParseUDIMSplitMode(string(mode)); err != nil {
		return UDIMPackReport{}, fmt.Errorf("udim pack: %w", err)
	}
	maxTiles := opts.MaxTiles
	if maxTiles <= 0 {
		maxTiles = DefaultUDIMMaxTiles
	}
	if maxTiles > 100 {
		return UDIMPackReport{}, fmt.Errorf("udim pack: max-tiles must be between 1 and 100, got %d", maxTiles)
	}
	margin := opts.Margin
	if math.IsNaN(margin) || math.IsInf(margin, 0) || margin < 0 || margin >= 0.25 {
		return UDIMPackReport{}, fmt.Errorf("udim pack: margin must be in [0, 0.25), got %v", margin)
	}
	allowRotate := true
	if opts.AllowRotate != nil {
		allowRotate = *opts.AllowRotate
	}

	islands, err := extractUDIMIslands(b)
	if err != nil {
		return UDIMPackReport{}, err
	}
	if len(islands) == 0 {
		return UDIMPackReport{}, errors.New("udim pack: no visible UV triangles found in TEXCOORD_0")
	}

	// Resolve auto split mode: group by material when multiple distinct materials exist, else by island area.
	effectiveMode := mode
	if effectiveMode == UDIMSplitAuto {
		matSet := make(map[string]struct{}, len(islands))
		for i := range islands {
			matSet[islands[i].matKey] = struct{}{}
		}
		if len(matSet) >= 2 {
			effectiveMode = UDIMSplitMaterial
		} else {
			effectiveMode = UDIMSplitIsland
		}
	}

	type tileBucket struct {
		tile     int
		tileU    int
		tileV    int
		material string
		islands  []*udimIsland
		area     float64
	}
	var buckets []tileBucket

	if effectiveMode == UDIMSplitMaterial {
		type matGroup struct {
			key     string
			label   string
			order   int
			islands []*udimIsland
			area    float64
		}
		matIdx := make(map[string]int)
		var groups []matGroup
		for i := range islands {
			isl := &islands[i]
			gi, ok := matIdx[isl.matKey]
			if !ok {
				gi = len(groups)
				matIdx[isl.matKey] = gi
				groups = append(groups, matGroup{
					key:   isl.matKey,
					label: isl.matLabel,
					order: gi,
				})
			}
			groups[gi].islands = append(groups[gi].islands, isl)
			groups[gi].area += udimIslandWeight(isl)
		}
		if len(groups) <= maxTiles {
			buckets = make([]tileBucket, len(groups))
			for i, g := range groups {
				tid := UDIMTileForIndex(i)
				tu, tv, _ := UDIMTileCoords(tid)
				buckets[i] = tileBucket{
					tile:     tid,
					tileU:    tu,
					tileV:    tv,
					material: g.label,
					islands:  g.islands,
					area:     g.area,
				}
			}
		} else {
			// Balance material groups into maxTiles buckets without splitting a material across tiles.
			order := make([]int, len(groups))
			for i := range order {
				order[i] = i
			}
			slices.SortStableFunc(order, func(a, b int) int {
				if c := cmp.Compare(groups[b].area, groups[a].area); c != 0 {
					return c
				}
				return cmp.Compare(groups[a].order, groups[b].order)
			})
			buckets = make([]tileBucket, maxTiles)
			labels := make([][]string, maxTiles)
			for i := range maxTiles {
				tid := UDIMTileForIndex(i)
				tu, tv, _ := UDIMTileCoords(tid)
				buckets[i] = tileBucket{tile: tid, tileU: tu, tileV: tv}
			}
			for _, gi := range order {
				best := 0
				for bi := 1; bi < len(buckets); bi++ {
					if buckets[bi].area < buckets[best].area {
						best = bi
					}
				}
				buckets[best].islands = append(buckets[best].islands, groups[gi].islands...)
				buckets[best].area += groups[gi].area
				labels[best] = append(labels[best], groups[gi].label)
			}
			for bi := range buckets {
				buckets[bi].material = strings.Join(labels[bi], ",")
			}
		}
	} else {
		numTiles := min(maxTiles, len(islands))
		buckets = make([]tileBucket, numTiles)
		for i := range numTiles {
			tid := UDIMTileForIndex(i)
			tu, tv, _ := UDIMTileCoords(tid)
			buckets[i] = tileBucket{tile: tid, tileU: tu, tileV: tv}
		}
		order := make([]int, len(islands))
		for i := range order {
			order[i] = i
		}
		slices.SortStableFunc(order, func(a, b int) int {
			wa, wb := udimIslandWeight(&islands[a]), udimIslandWeight(&islands[b])
			if c := cmp.Compare(wb, wa); c != 0 {
				return c
			}
			return cmp.Compare(a, b)
		})
		for _, idx := range order {
			best := 0
			for bi := 1; bi < len(buckets); bi++ {
				if buckets[bi].area < buckets[best].area {
					best = bi
				}
			}
			isl := &islands[idx]
			buckets[best].islands = append(buckets[best].islands, isl)
			buckets[best].area += udimIslandWeight(isl)
		}
	}

	type packItem struct {
		isl  *udimIsland
		pts  [][2]float64
		w, h float64
		area float64
	}
	prepareBucket := func(bk *tileBucket) ([]packItem, float64) {
		items := make([]packItem, len(bk.islands))
		totalArea := 0.0
		for i, isl := range bk.islands {
			uvSlice := isl.mesh.UVs
			scale := 1.0
			if isl.uvArea > 1e-18 && isl.worldArea > 1e-18 {
				scale = math.Sqrt(isl.worldArea / isl.uvArea)
			}
			pts := make([][2]float64, len(isl.verts))
			for k, vi := range isl.verts {
				pts[k] = [2]float64{float64(uvSlice[vi].X) * scale, float64(uvSlice[vi].Y) * scale}
			}
			var (
				oriented [][2]float64
				w, h     float64
			)
			if allowRotate {
				oriented, w, h = orientMinRect2D(pts)
			} else {
				oriented, w, h = translateOrigin2D(pts)
			}
			area := isl.uvArea * scale * scale
			if area <= 1e-18 {
				area = max(w*h, 1e-12)
			}
			items[i] = packItem{isl: isl, pts: oriented, w: w, h: h, area: area}
			totalArea += area
		}
		return items, totalArea
	}

	padPx := 0
	if margin > 0 {
		padPx = max(1, int(math.Ceil(margin*float64(udimPackGridSize))))
	}
	if padPx*2 >= udimPackGridSize {
		return UDIMPackReport{}, fmt.Errorf("udim pack: margin %v is too large for packing grid", margin)
	}

	packAt := func(items []packItem, density float64) ([]uvSkyPlacement, bool) {
		for order := range 3 {
			if pl, ok := skylinePackItems(items, density, udimPackGridSize, padPx, allowRotate, order, func(it packItem) (float64, float64) { return it.w, it.h }); ok {
				return pl, true
			}
		}
		return nil, false
	}

	findMaxDensity := func(items []packItem, totalArea float64) (float64, []uvSkyPlacement, error) {
		if !(totalArea > 0) {
			return 0, nil, errors.New("udim pack: UV islands have no area")
		}
		hi := float64(udimPackGridSize) / math.Sqrt(totalArea)
		lo := hi / 64
		var best []uvSkyPlacement
		for range 64 {
			if pl, ok := packAt(items, lo); ok {
				best = pl
				break
			}
			lo /= 2
		}
		if best == nil {
			return 0, nil, errors.New("udim pack: could not fit islands inside UDIM tile with requested margin")
		}
		for range 24 {
			mid := (lo + hi) / 2
			if pl, ok := packAt(items, mid); ok {
				lo, best = mid, pl
			} else {
				hi = mid
			}
		}
		return lo, best, nil
	}

	prepared := make([][]packItem, len(buckets))
	densities := make([]float64, len(buckets))
	placements := make([][]uvSkyPlacement, len(buckets))
	minDensity := math.Inf(1)

	for bi := range buckets {
		items, totalArea := prepareBucket(&buckets[bi])
		prepared[bi] = items
		d, pl, err := findMaxDensity(items, totalArea)
		if err != nil {
			return UDIMPackReport{}, fmt.Errorf("tile %d: %w", buckets[bi].tile, err)
		}
		densities[bi] = d
		placements[bi] = pl
		if d < minDensity {
			minDensity = d
		}
	}

	if opts.EqualizeTD && len(buckets) > 1 && minDensity > 0 && !math.IsInf(minDensity, 0) {
		for bi := range buckets {
			pl, ok := packAt(prepared[bi], minDensity)
			if !ok {
				return UDIMPackReport{}, fmt.Errorf("tile %d: failed to pack at equalized texel density", buckets[bi].tile)
			}
			densities[bi] = minDensity
			placements[bi] = pl
		}
	}

	invGrid := 1.0 / float64(udimPackGridSize)
	clampMin := max(margin, udimBoundaryEps)
	clampMax := 1.0 - clampMin
	if clampMin >= clampMax {
		clampMin, clampMax = udimBoundaryEps, 1.0-udimBoundaryEps
	}

	modifiedMeshes := make(map[*render3d.Mesh]struct{})
	rep := UDIMPackReport{
		SplitBy:     effectiveMode,
		EqualizedTD: opts.EqualizeTD,
		Margin:      round4UV(margin),
		TileIDs:     make([]int, 0, len(buckets)),
		Tiles:       make([]UDIMTileSummary, 0, len(buckets)),
	}

	minTD, maxTD := math.Inf(1), 0.0
	for bi := range buckets {
		bk := &buckets[bi]
		d := densities[bi]
		plSet := placements[bi]
		items := prepared[bi]

		tileTris := 0
		tileUVArea := 0.0
		for i, it := range items {
			pl := plSet[i]
			uvSlice := it.isl.mesh.UVs
			for k, vi := range it.isl.verts {
				px, py := it.pts[k][0]*d, it.pts[k][1]*d
				if pl.turned {
					px, py = py, px
				}
				uLocal := clampFloat64((pl.x+px)*invGrid, clampMin, clampMax)
				vLocal := clampFloat64((pl.y+py)*invGrid, clampMin, clampMax)
				uvSlice[vi] = math3d.Vec2{
					X: float32(float64(bk.tileU) + uLocal),
					Y: float32(float64(bk.tileV) + vLocal),
				}
			}
			modifiedMeshes[it.isl.mesh] = struct{}{}
			refreshSingleIsland(&it.isl.uvIsland)
			tileTris += len(it.isl.tris)
			tileUVArea += it.isl.uvArea
		}

		// Express texel density as px/m at a 1024px reference texture size.
		td := d * (1024.0 / float64(udimPackGridSize))
		if td < minTD {
			minTD = td
		}
		if td > maxTD {
			maxTD = td
		}

		rep.TileIDs = append(rep.TileIDs, bk.tile)
		rep.Tiles = append(rep.Tiles, UDIMTileSummary{
			Tile:         bk.tile,
			TileU:        bk.tileU,
			TileV:        bk.tileV,
			Material:     bk.material,
			Islands:      len(items),
			Triangles:    tileTris,
			CoveragePct:  round4UV(tileUVArea * 100.0),
			TexelDensity: round4UV(td),
		})
		rep.TotalIslands += len(items)
		rep.TotalTriangles += tileTris
	}

	if !math.IsInf(minTD, 0) {
		rep.MinTexelDensity = round4UV(minTD)
		rep.MaxTexelDensity = round4UV(maxTD)
	}

	for m := range modifiedMeshes {
		if len(m.Tangents) == len(m.Positions) && len(m.Positions) > 0 {
			_ = authorcore.GenerateGLTFAwareTangents(m)
		}
	}

	return rep, nil
}

// AuditBuiltUDIM inspects TEXCOORD_0 UVs across visible drawables in b, reporting
// all occupied UDIM tiles, per-tile island/triangle counts and UV coverage %,
// and flagging triangles that cross any UDIM integer tile boundary.
func AuditBuiltUDIM(b *scenemodel.Built) (UDIMAuditReport, error) {
	if b == nil {
		return UDIMAuditReport{}, errors.New("udim audit: nil built scene")
	}
	islands, err := extractUDIMIslands(b)
	if err != nil {
		return UDIMAuditReport{}, err
	}

	type tileAccum struct {
		tileU     int
		tileV     int
		islands   map[int]struct{}
		triangles int
		uvArea    float64
	}
	tileMap := make(map[int]*tileAccum)
	getTile := func(tileID, tu, tv int) *tileAccum {
		acc, ok := tileMap[tileID]
		if !ok {
			acc = &tileAccum{
				tileU:   tu,
				tileV:   tv,
				islands: make(map[int]struct{}),
			}
			tileMap[tileID] = acc
		}
		return acc
	}

	rep := UDIMAuditReport{
		TotalIslands: len(islands),
	}

	for i := range islands {
		isl := &islands[i]
		for ti, triUV := range isl.uvTris {
			rep.TotalTriangles++
			minU := min(triUV[0][0], min(triUV[1][0], triUV[2][0]))
			maxU := max(triUV[0][0], max(triUV[1][0], triUV[2][0]))
			minV := min(triUV[0][1], min(triUV[1][1], triUV[2][1]))
			maxV := max(triUV[0][1], max(triUV[1][1], triUV[2][1]))

			tu0, tu1 := udimAxisTileSpan(minU, maxU)
			tv0, tv1 := udimAxisTileSpan(minV, maxV)

			crosses := tu0 != tu1 || tv0 != tv1
			outOfRange := tu0 < 0 || tu0 > 9 || tv0 < 0 || tu1 < 0 || tu1 > 9 || tv1 < 0

			if crosses {
				rep.CrossingTriangles++
				if len(rep.Crossings) < udimMaxCrossSample {
					fromID, _ := UDIMTileID(tu0, tv0)
					toID, _ := UDIMTileID(tu1, tv1)
					rep.Crossings = append(rep.Crossings, UDIMCrossing{
						Object:   isl.object,
						Part:     isl.partIdx,
						Triangle: ti,
						MinU:     round4UV(minU),
						MaxU:     round4UV(maxU),
						MinV:     round4UV(minV),
						MaxV:     round4UV(maxV),
						TileFrom: fromID,
						TileTo:   toID,
					})
				}
			}
			if outOfRange {
				rep.OutOfRangeTriangles++
			}

			tileID, tu, tv, ok := classifyUDIMTriangle(triUV[0], triUV[1], triUV[2])
			if ok {
				acc := getTile(tileID, tu, tv)
				acc.triangles++
				acc.islands[isl.id] = struct{}{}
				acc.uvArea += 0.5 * math.Abs((triUV[1][0]-triUV[0][0])*(triUV[2][1]-triUV[0][1])-(triUV[1][1]-triUV[0][1])*(triUV[2][0]-triUV[0][0]))
			}
		}
	}

	tileIDs := make([]int, 0, len(tileMap))
	for id := range tileMap {
		tileIDs = append(tileIDs, id)
	}
	slices.Sort(tileIDs)

	rep.TileIDs = tileIDs
	rep.Tiles = make([]UDIMAuditTile, 0, len(tileIDs))
	for _, id := range tileIDs {
		acc := tileMap[id]
		rep.Tiles = append(rep.Tiles, UDIMAuditTile{
			Tile:        id,
			TileU:       acc.tileU,
			TileV:       acc.tileV,
			Islands:     len(acc.islands),
			Triangles:   acc.triangles,
			CoveragePct: round4UV(acc.uvArea * 100.0),
		})
	}
	rep.Passed = rep.TotalTriangles > 0 && rep.CrossingTriangles == 0 && rep.OutOfRangeTriangles == 0
	return rep, nil
}

// CollapseBuiltUDIMTile extracts only the triangles belonging to tileID from b
// and normalizes their TEXCOORD_0 UVs back into [0,1]^2.
func CollapseBuiltUDIMTile(b *scenemodel.Built, tileID int) (*scenemodel.Built, UDIMCollapseReport, error) {
	if b == nil {
		return nil, UDIMCollapseReport{}, errors.New("udim collapse-tile: nil built scene")
	}
	tileU, tileV, ok := UDIMTileCoords(tileID)
	if !ok {
		return nil, UDIMCollapseReport{}, fmt.Errorf("udim collapse-tile: invalid UDIM tile %d (must be >= 1001)", tileID)
	}

	objects := make(map[string]*scene3d.Node)
	var drawables []*scenemodel.Drawable
	nextMeshID := uint32(0)
	matIDMap := make(map[string]uint32)
	nextMatID := uint32(0)

	rep := UDIMCollapseReport{
		Tile:  tileID,
		TileU: tileU,
		TileV: tileV,
	}

	for di, d := range b.Drawables {
		if d == nil || d.Node == nil || !UvNodeChainVisible(d.Node) {
			continue
		}
		var newParts []scenemodel.Part
		bounds := math3d.AABBEmpty()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := &p.Mesh
			n := len(m.Positions)
			if n < 3 || len(m.UVs) != n {
				continue
			}
			tris := meshTriangles(m)
			var kept [][3]int
			for _, tr := range tris {
				u0 := [2]float64{float64(m.UVs[tr[0]].X), float64(m.UVs[tr[0]].Y)}
				u1 := [2]float64{float64(m.UVs[tr[1]].X), float64(m.UVs[tr[1]].Y)}
				u2 := [2]float64{float64(m.UVs[tr[2]].X), float64(m.UVs[tr[2]].Y)}
				tid, _, _, valid := classifyUDIMTriangle(u0, u1, u2)
				if valid && tid == tileID {
					kept = append(kept, tr)
				} else {
					rep.DroppedTriangles++
				}
			}
			if len(kept) == 0 {
				continue
			}
			subMesh, subVC, subSkin := extractSubMesh(p, kept, float32(-tileU), float32(-tileV))
			for _, pos := range subMesh.Positions {
				bounds = bounds.ExpandPoint(pos)
			}
			mKey, _ := udimPartMaterialKey(p)
			mid, exists := matIDMap[mKey]
			if !exists {
				mid = nextMatID
				matIDMap[mKey] = mid
				nextMatID++
			}
			newParts = append(newParts, scenemodel.Part{
				Mesh:         subMesh,
				VertexColors: subVC,
				MeshID:       nextMeshID,
				Material:     p.Material,
				MaterialID:   mid,
				Skin:         subSkin,
			})
			nextMeshID++
			rep.Triangles += len(kept)
			rep.Vertices += len(subMesh.Positions)
		}
		if len(newParts) == 0 {
			continue
		}
		name := d.Object
		if name == "" {
			name = d.Node.Name
		}
		if name == "" {
			name = fmt.Sprintf("mesh_%d", di)
		}
		node := scene3d.NewNode(name)
		node.SetLocal(d.Node.Local)
		node.SetLocalBounds(bounds)
		objects[name] = node
		drawables = append(drawables, &scenemodel.Drawable{
			Object: name,
			Node:   node,
			Parts:  newParts,
			Skin:   d.Skin,
		})
	}

	if rep.Triangles == 0 {
		return nil, UDIMCollapseReport{}, fmt.Errorf("udim collapse-tile: no triangles found in UDIM tile %d", tileID)
	}

	out := &scenemodel.Built{
		Nodes3D: sceneformat.Nodes3D{
			Objects: objects,
		},
		Drawables: drawables,
		Meshes:    int(nextMeshID),
		Materials: int(nextMatID),
	}
	return out, rep, nil
}

type udimTileTriBatch struct {
	drawable *scenemodel.Drawable
	part     *scenemodel.Part
	worldMat math3d.Mat4
	tris     [][3]int
}

// SplitBuiltUDIMMeshes partitions multi-UDIM geometry into one mesh and material
// per occupied UDIM tile, normalizing every tile's TEXCOORD_0 UVs into [0,1]^2.
func SplitBuiltUDIMMeshes(b *scenemodel.Built) (*scenemodel.Built, UDIMSplitReport, error) {
	if b == nil {
		return nil, UDIMSplitReport{}, errors.New("udim split-meshes: nil built scene")
	}

	byTile := make(map[int][]udimTileTriBatch)

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !UvNodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := &p.Mesh
			n := len(m.Positions)
			if n < 3 || len(m.UVs) != n {
				continue
			}
			tris := meshTriangles(m)
			partTiles := make(map[int][][3]int)
			var partTileOrder []int
			for _, tr := range tris {
				u0 := [2]float64{float64(m.UVs[tr[0]].X), float64(m.UVs[tr[0]].Y)}
				u1 := [2]float64{float64(m.UVs[tr[1]].X), float64(m.UVs[tr[1]].Y)}
				u2 := [2]float64{float64(m.UVs[tr[2]].X), float64(m.UVs[tr[2]].Y)}
				tid, _, _, ok := classifyUDIMTriangle(u0, u1, u2)
				if !ok {
					tid = 1001
				}
				if _, seen := partTiles[tid]; !seen {
					partTileOrder = append(partTileOrder, tid)
				}
				partTiles[tid] = append(partTiles[tid], tr)
			}
			for _, tid := range partTileOrder {
				byTile[tid] = append(byTile[tid], udimTileTriBatch{
					drawable: d,
					part:     p,
					worldMat: wm,
					tris:     partTiles[tid],
				})
			}
		}
	}

	if len(byTile) == 0 {
		return nil, UDIMSplitReport{}, errors.New("udim split-meshes: no visible UV triangles found in TEXCOORD_0")
	}

	tileIDs := make([]int, 0, len(byTile))
	for tid := range byTile {
		tileIDs = append(tileIDs, tid)
	}
	slices.Sort(tileIDs)

	objects := make(map[string]*scene3d.Node, len(tileIDs))
	var drawables []*scenemodel.Drawable
	nextMeshID := uint32(0)

	rep := UDIMSplitReport{
		TileIDs: tileIDs,
		Tiles:   make([]UDIMTileMeshInfo, 0, len(tileIDs)),
	}

	for ti, tid := range tileIDs {
		tu, tv, _ := UDIMTileCoords(tid)
		batches := byTile[tid]

		// Determine representative material for this tile.
		baseMat := batches[0].part.Material
		matName := fmt.Sprintf("UDIM_%d", tid)
		if baseMat.Name != "" {
			matName = fmt.Sprintf("%s_UDIM_%d", baseMat.Name, tid)
		}
		tileMat := baseMat
		tileMat.Name = matName
		matID := uint32(ti)

		// Separate rigid batches (merged into one mesh per tile) from skinned batches.
		var rigidBatches, skinnedBatches []udimTileTriBatch
		for _, bt := range batches {
			if bt.drawable.Skin != nil && bt.part.Skin != nil {
				skinnedBatches = append(skinnedBatches, bt)
			} else {
				rigidBatches = append(rigidBatches, bt)
			}
		}

		nodeName := fmt.Sprintf("UDIM_%d", tid)
		tileTris := 0
		tileVerts := 0

		if len(rigidBatches) > 0 {
			mergedMesh, mergedVC := mergeUDIMTileBatches(rigidBatches, float32(-tu), float32(-tv))
			bounds := math3d.AABBEmpty()
			for _, pos := range mergedMesh.Positions {
				bounds = bounds.ExpandPoint(pos)
			}
			node := scene3d.NewNode(nodeName)
			node.SetLocalBounds(bounds)
			objects[nodeName] = node
			drawables = append(drawables, &scenemodel.Drawable{
				Object: nodeName,
				Node:   node,
				Parts: []scenemodel.Part{{
					Mesh:         mergedMesh,
					VertexColors: mergedVC,
					MeshID:       nextMeshID,
					Material:     tileMat,
					MaterialID:   matID,
				}},
			})
			nextMeshID++
			tileTris += len(mergedMesh.Indices) / 3
			tileVerts += len(mergedMesh.Positions)
		}

		for si, bt := range skinnedBatches {
			subMesh, subVC, subSkin := extractSubMesh(bt.part, bt.tris, float32(-tu), float32(-tv))
			bounds := math3d.AABBEmpty()
			for _, pos := range subMesh.Positions {
				bounds = bounds.ExpandPoint(pos)
			}
			sName := nodeName
			if len(rigidBatches) > 0 || si > 0 {
				sName = fmt.Sprintf("%s_skin_%d", nodeName, si)
			}
			node := scene3d.NewNode(sName)
			node.SetLocal(bt.drawable.Node.Local)
			node.SetLocalBounds(bounds)
			objects[sName] = node
			drawables = append(drawables, &scenemodel.Drawable{
				Object: sName,
				Node:   node,
				Skin:   bt.drawable.Skin,
				Parts: []scenemodel.Part{{
					Mesh:         subMesh,
					VertexColors: subVC,
					MeshID:       nextMeshID,
					Material:     tileMat,
					MaterialID:   matID,
					Skin:         subSkin,
				}},
			})
			nextMeshID++
			tileTris += len(bt.tris)
			tileVerts += len(subMesh.Positions)
		}

		rep.Tiles = append(rep.Tiles, UDIMTileMeshInfo{
			Tile:         tid,
			TileU:        tu,
			TileV:        tv,
			NodeName:     nodeName,
			MaterialName: matName,
			Triangles:    tileTris,
			Vertices:     tileVerts,
		})
		rep.TotalTriangles += tileTris
	}

	out := &scenemodel.Built{
		Nodes3D: sceneformat.Nodes3D{
			Objects: objects,
		},
		Drawables: drawables,
		Meshes:    int(nextMeshID),
		Materials: len(tileIDs),
	}
	return out, rep, nil
}

func extractUDIMIslands(b *scenemodel.Built) ([]udimIsland, error) {
	if b == nil {
		return nil, errors.New("udim: nil built scene")
	}
	var islands []udimIsland
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !UvNodeChainVisible(d.Node) {
			continue
		}
		objName := d.Object
		if objName == "" {
			objName = d.Node.Name
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := &p.Mesh
			uvSlice := m.UVs
			n := len(m.Positions)
			if n < 3 || len(uvSlice) != n {
				continue
			}
			indexed := len(m.Indices) >= 3
			nt := n / 3
			if indexed {
				nt = len(m.Indices) / 3
			}
			if nt == 0 {
				continue
			}

			worldPos := make([][3]float64, n)
			for i, v := range m.Positions {
				w := wm.TransformPoint(v)
				worldPos[i] = [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
			}

			parent := make([]int32, n)
			for i := range parent {
				parent[i] = int32(i)
			}
			find := func(x int32) int32 {
				for parent[x] != x {
					parent[x] = parent[parent[x]]
					x = parent[x]
				}
				return x
			}
			union := func(a, b int32) {
				ra, rb := find(a), find(b)
				if ra == rb {
					return
				}
				if ra < rb {
					parent[rb] = ra
				} else {
					parent[ra] = rb
				}
			}

			used := make([]bool, n)
			tris := make([][3]int, 0, nt)
			type posUVKey struct {
				px, py, pz int64
				u, v       int64
			}
			type edgeKey struct {
				a, b posUVKey
			}
			quantKey := func(vi int) posUVKey {
				wp := worldPos[vi]
				uv := uvSlice[vi]
				return posUVKey{
					px: int64(math.Round(wp[0] * 1e5)),
					py: int64(math.Round(wp[1] * 1e5)),
					pz: int64(math.Round(wp[2] * 1e5)),
					u:  int64(math.Round(float64(uv.X) * 1e5)),
					v:  int64(math.Round(float64(uv.Y) * 1e5)),
				}
			}
			lessKey := func(a, b posUVKey) bool {
				if a.px != b.px {
					return a.px < b.px
				}
				if a.py != b.py {
					return a.py < b.py
				}
				if a.pz != b.pz {
					return a.pz < b.pz
				}
				if a.u != b.u {
					return a.u < b.u
				}
				return a.v < b.v
			}
			var edgeOwners map[edgeKey]int32
			if !indexed {
				edgeOwners = make(map[edgeKey]int32, nt*3)
			}

			for t := range nt {
				var i0, i1, i2 int
				if indexed {
					i0, i1, i2 = int(m.Indices[3*t]), int(m.Indices[3*t+1]), int(m.Indices[3*t+2])
				} else {
					i0, i1, i2 = 3*t, 3*t+1, 3*t+2
				}
				if i0 < 0 || i1 < 0 || i2 < 0 || i0 >= n || i1 >= n || i2 >= n {
					continue
				}
				used[i0], used[i1], used[i2] = true, true, true
				union(int32(i0), int32(i1))
				union(int32(i0), int32(i2))
				tris = append(tris, [3]int{i0, i1, i2})

				if !indexed {
					ks := [3]posUVKey{quantKey(i0), quantKey(i1), quantKey(i2)}
					vs := [3]int32{int32(i0), int32(i1), int32(i2)}
					for e := range 3 {
						ka, kb := ks[e], ks[(e+1)%3]
						if lessKey(kb, ka) {
							ka, kb = kb, ka
						}
						ek := edgeKey{a: ka, b: kb}
						if prev, ok := edgeOwners[ek]; ok {
							union(prev, vs[e])
						} else {
							edgeOwners[ek] = vs[e]
						}
					}
				}
			}

			matKey, matLabel := udimPartMaterialKey(p)
			compIdx := make(map[int32]int)
			base := len(islands)
			for v := range n {
				if !used[v] {
					continue
				}
				r := find(int32(v))
				idx, ok := compIdx[r]
				if !ok {
					idx = len(islands)
					compIdx[r] = idx
					islands = append(islands, udimIsland{
						uvIsland: uvIsland{
							id:      idx,
							object:  objName,
							partIdx: pi,
							mesh:    m,
							channel: 0,
						},
						drawable: d,
						part:     p,
						matKey:   matKey,
						matLabel: matLabel,
					})
				}
				islands[idx].verts = append(islands[idx].verts, v)
			}
			for _, tr := range tris {
				idx := compIdx[find(int32(tr[0]))]
				islands[idx].tris = append(islands[idx].tris, tr)
				e1 := sub3UV(worldPos[tr[1]], worldPos[tr[0]])
				e2 := sub3UV(worldPos[tr[2]], worldPos[tr[0]])
				islands[idx].worldArea += 0.5 * norm3UV(cross3UV(e1, e2))
			}
			for idx := base; idx < len(islands); idx++ {
				refreshSingleIsland(&islands[idx].uvIsland)
			}
		}
	}
	return islands, nil
}

func udimPartMaterialKey(p *scenemodel.Part) (key, label string) {
	if p.Material.Name != "" {
		return "name:" + p.Material.Name, p.Material.Name
	}
	if p.MaterialID != 0 {
		lbl := fmt.Sprintf("material_%d", p.MaterialID)
		return fmt.Sprintf("id:%d", p.MaterialID), lbl
	}
	return "default", "default"
}

func udimIslandWeight(isl *udimIsland) float64 {
	if isl.worldArea > 1e-18 {
		return isl.worldArea
	}
	if isl.uvArea > 1e-18 {
		return isl.uvArea
	}
	return 1e-12
}

func udimAxisTileSpan(minVal, maxVal float64) (int, int) {
	if maxVal-minVal <= 2*udimBoundaryEps {
		t := int(math.Floor(0.5*(minVal+maxVal) + udimBoundaryEps))
		return t, t
	}
	return int(math.Floor(minVal + udimBoundaryEps)), int(math.Floor(maxVal - udimBoundaryEps))
}

func classifyUDIMTriangle(u0, u1, u2 [2]float64) (tileID, tileU, tileV int, ok bool) {
	minU := min(u0[0], min(u1[0], u2[0]))
	maxU := max(u0[0], max(u1[0], u2[0]))
	minV := min(u0[1], min(u1[1], u2[1]))
	maxV := max(u0[1], max(u1[1], u2[1]))

	tu0, tu1 := udimAxisTileSpan(minU, maxU)
	tv0, tv1 := udimAxisTileSpan(minV, maxV)

	tu, tv := tu0, tv0
	if tu0 != tu1 {
		tu = int(math.Floor((u0[0] + u1[0] + u2[0]) / 3.0))
	}
	if tv0 != tv1 {
		tv = int(math.Floor((u0[1] + u1[1] + u2[1]) / 3.0))
	}
	if tu < 0 || tu > 9 || tv < 0 {
		return 0, tu, tv, false
	}
	return 1001 + tu + 10*tv, tu, tv, true
}

func meshTriangles(m *render3d.Mesh) [][3]int {
	n := len(m.Positions)
	indexed := len(m.Indices) >= 3
	nt := n / 3
	if indexed {
		nt = len(m.Indices) / 3
	}
	out := make([][3]int, 0, nt)
	for t := range nt {
		var i0, i1, i2 int
		if indexed {
			i0, i1, i2 = int(m.Indices[3*t]), int(m.Indices[3*t+1]), int(m.Indices[3*t+2])
		} else {
			i0, i1, i2 = 3*t, 3*t+1, 3*t+2
		}
		if i0 < 0 || i1 < 0 || i2 < 0 || i0 >= n || i1 >= n || i2 >= n {
			continue
		}
		out = append(out, [3]int{i0, i1, i2})
	}
	return out
}

func extractSubMesh(p *scenemodel.Part, tris [][3]int, du, dv float32) (render3d.Mesh, []math3d.Vec4, *scenemodel.PartSkin) {
	src := &p.Mesh
	n := len(src.Positions)
	hasNormals := len(src.Normals) == n
	hasUVs := len(src.UVs) == n
	hasUV2s := len(src.UV2s) == n
	hasTangents := len(src.Tangents) == n
	hasColors := len(src.Colors) == n
	hasLinearColors := len(src.LinearColors) == n
	hasVC := len(p.VertexColors) == n
	hasSkin := p.Skin != nil && len(p.Skin.Joints) == n && len(p.Skin.Weights) == n

	remap := make(map[int]uint32, len(tris)*3)
	var (
		out     render3d.Mesh
		outVC   []math3d.Vec4
		outSkin *scenemodel.PartSkin
	)
	if hasSkin {
		outSkin = &scenemodel.PartSkin{}
	}
	out.Indices = make([]uint32, 0, len(tris)*3)

	addVert := func(vi int) uint32 {
		if ni, ok := remap[vi]; ok {
			return ni
		}
		ni := uint32(len(out.Positions))
		remap[vi] = ni
		out.Positions = append(out.Positions, src.Positions[vi])
		if hasNormals {
			out.Normals = append(out.Normals, src.Normals[vi])
		}
		if hasUVs {
			uv := src.UVs[vi]
			out.UVs = append(out.UVs, math3d.Vec2{X: uv.X + du, Y: uv.Y + dv})
		}
		if hasUV2s {
			out.UV2s = append(out.UV2s, src.UV2s[vi])
		}
		if hasTangents {
			out.Tangents = append(out.Tangents, src.Tangents[vi])
		}
		if hasColors {
			out.Colors = append(out.Colors, src.Colors[vi])
		}
		if hasLinearColors {
			out.LinearColors = append(out.LinearColors, src.LinearColors[vi])
		}
		if hasVC {
			outVC = append(outVC, p.VertexColors[vi])
		}
		if hasSkin {
			outSkin.Joints = append(outSkin.Joints, p.Skin.Joints[vi])
			outSkin.Weights = append(outSkin.Weights, p.Skin.Weights[vi])
		}
		return ni
	}

	for _, tr := range tris {
		out.Indices = append(out.Indices, addVert(tr[0]), addVert(tr[1]), addVert(tr[2]))
	}
	meshfaces.Carry(&out, &p.Mesh)
	return out, outVC, outSkin
}

func mergeUDIMTileBatches(batches []udimTileTriBatch, du, dv float32) (render3d.Mesh, []math3d.Vec4) {
	// Determine which optional attributes are present across all batches.
	allNormals := true
	allUV2s := true
	allColors := true
	anyVC := false
	for _, bt := range batches {
		n := len(bt.part.Mesh.Positions)
		if len(bt.part.Mesh.Normals) != n {
			allNormals = false
		}
		if len(bt.part.Mesh.UV2s) != n {
			allUV2s = false
		}
		if len(bt.part.Mesh.Colors) != n {
			allColors = false
		}
		if len(bt.part.VertexColors) == n {
			anyVC = true
		}
	}

	var (
		out   render3d.Mesh
		outVC []math3d.Vec4
	)

	for _, bt := range batches {
		src := &bt.part.Mesh
		n := len(src.Positions)
		wm := bt.worldMat
		remap := make(map[int]uint32, len(bt.tris)*3)

		addVert := func(vi int) uint32 {
			if ni, ok := remap[vi]; ok {
				return ni
			}
			ni := uint32(len(out.Positions))
			remap[vi] = ni
			out.Positions = append(out.Positions, wm.TransformPoint(src.Positions[vi]))
			if allNormals {
				nm := wm.TransformDir(src.Normals[vi])
				if l := nm.Len(); l > 1e-7 {
					nm = nm.Scale(1 / l)
				}
				out.Normals = append(out.Normals, nm)
			}
			uv := src.UVs[vi]
			out.UVs = append(out.UVs, math3d.Vec2{X: uv.X + du, Y: uv.Y + dv})
			if allUV2s {
				out.UV2s = append(out.UV2s, src.UV2s[vi])
			}
			if anyVC {
				if len(bt.part.VertexColors) == n {
					outVC = append(outVC, bt.part.VertexColors[vi])
				} else {
					outVC = append(outVC, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
				}
			}
			if allColors {
				out.Colors = append(out.Colors, src.Colors[vi])
			}
			return ni
		}

		for _, tr := range bt.tris {
			out.Indices = append(out.Indices, addVert(tr[0]), addVert(tr[1]), addVert(tr[2]))
		}
	}
	if anyVC {
		out.LinearColors = slices.Clone(outVC)
	}
	from := make([]*render3d.Mesh, len(batches))
	for i := range batches {
		from[i] = &batches[i].part.Mesh
	}
	meshfaces.Carry(&out, from...)
	return out, outVC
}

func clampFloat64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
