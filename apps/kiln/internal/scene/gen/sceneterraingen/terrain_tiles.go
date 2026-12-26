package sceneterraingen

import (
	"errors"
	"fmt"
	"image"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	DefaultTerrainTileCount      = 2
	MinTerrainTileCount          = 1
	MaxTerrainTileCount          = 32
	DefaultTerrainTileRes        = 32
	MinTerrainTileRes            = 2
	MaxTerrainTileRes            = 256
	MaxTerrainTileGlobalRes      = 2049
	DefaultTerrainTileLODs       = 3
	MinTerrainTileLODs           = 1
	MaxTerrainTileLODs           = 6
	DefaultTerrainTileSize       = 128.0
	DefaultTerrainTileHeight     = 24.0
	DefaultTerrainTileRoughness  = 0.5
	DefaultTerrainTileSkirt      = 1.5
	DefaultTerrainTilePixelError = 2.0
	terrainTileRefHeight         = 1080.0
)

// TerrainTileOptions configures streaming multi-tile terrain generation,
// cross-tile boundary normal stitching, downward LOD skirts and LOD chains.
type TerrainTileOptions struct {
	Noise TerrainNoiseControls // noise basis, warp, terrace and falloff overrides (zero value keeps the preset)

	Name          string        // world name prefix (default "terrain")
	Preset        TerrainPreset // procedural preset when Heightmap is nil (default mountains)
	Heightmap     image.Image   // optional external heightmap image, or an elevation grid from LoadTerrainHeightmap
	HeightmapPath string        // optional heightmap path recorded in manifest
	TilesX        int           // tile count along X (default 2)
	TilesZ        int           // tile count along Z (default 2)
	TileRes       int           // grid cells per tile per axis at LOD0 (default 32)
	LODs          int           // number of halving-resolution LOD levels per tile (default 3)
	SizeX         float64       // total world width along X in metres (default 128)
	SizeZ         float64       // total world depth along Z in metres (default 128)
	Height        float64       // maximum vertical amplitude in metres (default 24)
	Seed          int64         // deterministic seed for procedural generation
	Octaves       int           // noise octave count (default 6)
	Scale         float64       // noise frequency scale multiplier (default 1.0)
	Roughness     float64       // procedural fBm persistence/roughness in [0, 1] (default 0.5)
	RoughnessSet  bool          // when true, Roughness == 0 is kept instead of defaulting
	SkirtDepth    float64       // downward boundary skirt depth in metres (>= 0; 0 disables skirts)
	MatRoughness  float64       // PBR material roughness in [0, 1] (default 0.92)
}

// TerrainTileSphere is a world-space bounding sphere for frustum and distance culling.
type TerrainTileSphere struct {
	Center [3]float64 `json:"center"`
	Radius float64    `json:"radius"`
}

// TerrainTileNeighbors names the four cardinal neighbor tile IDs when present.
type TerrainTileNeighbors struct {
	North string `json:"north,omitempty"`
	South string `json:"south,omitempty"`
	East  string `json:"east,omitempty"`
	West  string `json:"west,omitempty"`
}

// TerrainTileLODInfo records metadata for one LOD mesh of a streaming terrain tile.
type TerrainTileLODInfo struct {
	Level      int     `json:"level"`
	File       string  `json:"file"`
	Resolution int     `json:"resolution"`
	Vertices   int     `json:"vertices"`
	Triangles  int     `json:"triangles"`
	ScreenSize float64 `json:"screenSize"`
	MaxError   float64 `json:"maxError"`
	Bytes      int     `json:"bytes,omitempty"`
}

// TerrainTileLOD pairs a built LOD scene with its manifest metadata.
type TerrainTileLOD struct {
	Info  TerrainTileLODInfo
	Scene *sceneclothedit1.Scene
}

// TerrainTileInfo describes one tile in tiles.json.
type TerrainTileInfo struct {
	ID             string               `json:"id"`
	Grid           [2]int               `json:"grid"`
	Bounds         *scenecore4.Box      `json:"bounds"`
	Center         [3]float64           `json:"center"`
	BoundingSphere TerrainTileSphere    `json:"boundingSphere"`
	MinElevation   float64              `json:"minElevation"`
	MaxElevation   float64              `json:"maxElevation"`
	Neighbors      TerrainTileNeighbors `json:"neighbors"`
	LODs           []TerrainTileLODInfo `json:"lods"`
}

// TerrainTile pairs a tile's manifest metadata with its built per-LOD scenes.
type TerrainTile struct {
	Info TerrainTileInfo
	LODs []TerrainTileLOD
}

// TerrainTileManifest is the streaming manifest written to tiles.json.
type TerrainTileManifest struct {
	Version        int               `json:"version"`
	Source         string            `json:"source"`
	Heightmap      string            `json:"heightmap,omitempty"`
	Bounds         *scenecore4.Box   `json:"bounds"`
	NX             int               `json:"nx"`
	NZ             int               `json:"nz"`
	TileCount      int               `json:"tileCount"`
	TileSize       [2]float64        `json:"tileSize"`
	WorldSize      [2]float64        `json:"worldSize"`
	Height         float64           `json:"height"`
	TileRes        int               `json:"tileRes"`
	LODCount       int               `json:"lodCount"`
	SkirtDepth     float64           `json:"skirtDepth"`
	Seed           int64             `json:"seed,omitempty"`
	Roughness      float64           `json:"roughness,omitempty"`
	TotalVertices  int               `json:"totalVertices"`
	TotalTriangles int               `json:"totalTriangles"`
	Tiles          []TerrainTileInfo `json:"tiles"`
}

// TerrainTileResult holds all generated streaming tiles and their manifest.
type TerrainTileResult struct {
	Tiles    []TerrainTile
	Manifest TerrainTileManifest
}

// BuildTerrainTiles generates a continuous global heightfield (from an external
// heightmap PNG or deterministic procedural synthesis), computes cross-tile
// finite-difference normals once on the global grid so adjacent tile edges share
// identical world positions and normals, and splits the terrain into an NX x NZ
// grid of streaming tiles with halving-resolution LOD chains and crack-hiding
// downward boundary skirts.
func BuildTerrainTiles(opts TerrainTileOptions) (*TerrainTileResult, error) {
	norm, err := normalizeTerrainTileOptions(opts)
	if err != nil {
		return nil, err
	}

	globalCellsX := norm.TilesX * norm.TileRes
	globalCellsZ := norm.TilesZ * norm.TileRes
	globalVertsX := globalCellsX + 1
	globalVertsZ := globalCellsZ + 1

	hf := make([]float64, globalVertsX*globalVertsZ)
	sourceLabel := string(norm.Preset)
	if norm.Heightmap != nil {
		sampleHeightmapImage(norm.Heightmap, globalVertsX, globalVertsZ, hf)
		sourceLabel = "heightmap"
	} else {
		generateTiledProceduralHeightfield(norm, globalVertsX, globalVertsZ, hf)
	}

	// Compute normals and biome splat weights on the full global heightfield so
	// every shared tile edge uses exact cross-tile central differences.
	globalNormals := computeTerrainNormals(hf, globalVertsX, globalVertsZ, norm.SizeX, norm.SizeZ, norm.Height)
	globalWeights := computeTerrainSplatWeights(hf, globalNormals, globalVertsX, globalVertsZ, uint64(norm.Seed)^0x517cc1b727220a95)

	// Build strictly decreasing per-LOD cell resolutions (halving each level).
	lodResolutions := make([]int, 0, norm.LODs)
	for l := range norm.LODs {
		r := max(1, norm.TileRes>>l)
		if l > 0 && r >= lodResolutions[l-1] {
			break
		}
		lodResolutions = append(lodResolutions, r)
	}

	tileSizeX := norm.SizeX / float64(norm.TilesX)
	tileSizeZ := norm.SizeZ / float64(norm.TilesZ)

	tiles := make([]TerrainTile, 0, norm.TilesX*norm.TilesZ)
	manifestTiles := make([]TerrainTileInfo, 0, norm.TilesX*norm.TilesZ)
	globalAABB := math3d.AABBEmpty()
	hasGlobalBounds := false
	totalVerts := 0
	totalTris := 0

	for tz := range norm.TilesZ {
		for tx := range norm.TilesX {
			tileID := fmt.Sprintf("tile_%d_%d", tx, tz)
			tile, err := buildSingleTerrainTile(
				norm, tx, tz, tileID,
				globalVertsX, globalVertsZ,
				hf, globalNormals, globalWeights,
				lodResolutions,
			)
			if err != nil {
				return nil, err
			}

			if tile.Info.Bounds != nil {
				tileBox := math3d.AABB{
					Min: math3d.Vec3{
						X: float32(tile.Info.Bounds.Min[0]),
						Y: float32(tile.Info.Bounds.Min[1]),
						Z: float32(tile.Info.Bounds.Min[2]),
					},
					Max: math3d.Vec3{
						X: float32(tile.Info.Bounds.Max[0]),
						Y: float32(tile.Info.Bounds.Max[1]),
						Z: float32(tile.Info.Bounds.Max[2]),
					},
				}
				if !hasGlobalBounds {
					globalAABB = tileBox
					hasGlobalBounds = true
				} else {
					globalAABB = globalAABB.Union(tileBox)
				}
			}

			totalVerts += tile.Info.LODs[0].Vertices
			totalTris += tile.Info.LODs[0].Triangles
			tiles = append(tiles, tile)
			manifestTiles = append(manifestTiles, tile.Info)
		}
	}

	manifest := TerrainTileManifest{
		Version:        1,
		Source:         sourceLabel,
		Heightmap:      norm.HeightmapPath,
		Bounds:         scenescatter.InternalBox(globalAABB),
		NX:             norm.TilesX,
		NZ:             norm.TilesZ,
		TileCount:      len(tiles),
		TileSize:       [2]float64{scenescatter.Round6(tileSizeX), scenescatter.Round6(tileSizeZ)},
		WorldSize:      [2]float64{scenescatter.Round6(norm.SizeX), scenescatter.Round6(norm.SizeZ)},
		Height:         scenescatter.Round6(norm.Height),
		TileRes:        norm.TileRes,
		LODCount:       len(lodResolutions),
		SkirtDepth:     scenescatter.Round6(norm.SkirtDepth),
		TotalVertices:  totalVerts,
		TotalTriangles: totalTris,
		Tiles:          manifestTiles,
	}
	if norm.Heightmap == nil {
		manifest.Seed = norm.Seed
		manifest.Roughness = scenescatter.Round6(norm.Roughness)
	}

	return &TerrainTileResult{
		Tiles:    tiles,
		Manifest: manifest,
	}, nil
}

func normalizeTerrainTileOptions(opts TerrainTileOptions) (TerrainTileOptions, error) {
	if opts.Name == "" {
		opts.Name = "terrain"
	}
	if opts.Heightmap == nil {
		if opts.Preset == "" {
			opts.Preset = DefaultTerrainPreset
		}
		p, err := ParseTerrainPreset(string(opts.Preset))
		if err != nil {
			return opts, fmt.Errorf("terraintile: %w", err)
		}
		opts.Preset = p
	}
	if opts.TilesX == 0 {
		opts.TilesX = DefaultTerrainTileCount
	}
	if opts.TilesZ == 0 {
		opts.TilesZ = opts.TilesX
	}
	if opts.TilesX < MinTerrainTileCount || opts.TilesX > MaxTerrainTileCount ||
		opts.TilesZ < MinTerrainTileCount || opts.TilesZ > MaxTerrainTileCount {
		return opts, fmt.Errorf("terraintile: tile grid %dx%d must be within %d..%d per axis",
			opts.TilesX, opts.TilesZ, MinTerrainTileCount, MaxTerrainTileCount)
	}
	if opts.TileRes == 0 {
		opts.TileRes = DefaultTerrainTileRes
	}
	if opts.TileRes < MinTerrainTileRes || opts.TileRes > MaxTerrainTileRes {
		return opts, fmt.Errorf("terraintile: tile-res must be in %d..%d, got %d",
			MinTerrainTileRes, MaxTerrainTileRes, opts.TileRes)
	}
	if opts.TilesX*opts.TileRes+1 > MaxTerrainTileGlobalRes || opts.TilesZ*opts.TileRes+1 > MaxTerrainTileGlobalRes {
		return opts, fmt.Errorf("terraintile: total global grid (%dx%d vertices) exceeds maximum %d per axis",
			opts.TilesX*opts.TileRes+1, opts.TilesZ*opts.TileRes+1, MaxTerrainTileGlobalRes)
	}
	if opts.LODs == 0 {
		opts.LODs = DefaultTerrainTileLODs
	}
	if opts.LODs < MinTerrainTileLODs || opts.LODs > MaxTerrainTileLODs {
		return opts, fmt.Errorf("terraintile: lods must be in %d..%d, got %d",
			MinTerrainTileLODs, MaxTerrainTileLODs, opts.LODs)
	}
	if opts.SizeX == 0 {
		opts.SizeX = DefaultTerrainTileSize
	}
	if opts.SizeZ == 0 {
		opts.SizeZ = opts.SizeX
	}
	if !IsFinitePositive(opts.SizeX) || !IsFinitePositive(opts.SizeZ) {
		return opts, fmt.Errorf("terraintile: size must be positive and finite, got %vx%v", opts.SizeX, opts.SizeZ)
	}
	if opts.Height == 0 {
		opts.Height = DefaultTerrainTileHeight
	}
	if !IsFinitePositive(opts.Height) {
		return opts, fmt.Errorf("terraintile: height must be positive and finite, got %v", opts.Height)
	}
	if opts.Octaves == 0 {
		opts.Octaves = DefaultTerrainOctaves
	}
	if opts.Octaves < 1 || opts.Octaves > MaxTerrainOctaves {
		return opts, fmt.Errorf("terraintile: octaves must be in 1..%d, got %d", MaxTerrainOctaves, opts.Octaves)
	}
	if opts.Scale == 0 {
		opts.Scale = DefaultTerrainScale
	}
	if !IsFinitePositive(opts.Scale) {
		return opts, fmt.Errorf("terraintile: scale must be positive and finite, got %v", opts.Scale)
	}
	if opts.Heightmap != nil && opts.Noise.Active() {
		return opts, errors.New("terraintile: noise basis, warp, terraces and falloff need a procedural preset, not a heightmap")
	}
	noise, err := opts.Noise.Normalize("terraintile")
	if err != nil {
		return opts, err
	}
	opts.Noise = noise
	if !opts.RoughnessSet && opts.Roughness == 0 {
		opts.Roughness = DefaultTerrainTileRoughness
	}
	if math.IsNaN(opts.Roughness) || math.IsInf(opts.Roughness, 0) || opts.Roughness < 0 || opts.Roughness > 1 {
		return opts, fmt.Errorf("terraintile: roughness must be in [0, 1], got %v", opts.Roughness)
	}
	if math.IsNaN(opts.SkirtDepth) || math.IsInf(opts.SkirtDepth, 0) || opts.SkirtDepth < 0 {
		return opts, fmt.Errorf("terraintile: skirt depth must be finite and >= 0, got %v", opts.SkirtDepth)
	}
	if opts.MatRoughness == 0 {
		opts.MatRoughness = DefaultTerrainRoughness
	}
	if math.IsNaN(opts.MatRoughness) || math.IsInf(opts.MatRoughness, 0) || opts.MatRoughness < 0 || opts.MatRoughness > 1 {
		return opts, fmt.Errorf("terraintile: material roughness must be in [0, 1], got %v", opts.MatRoughness)
	}
	return opts, nil
}

// generateTiledProceduralHeightfield synthesizes a continuous global heightfield
// whose detail persistence is controlled by opts.Roughness in [0, 1].
func generateTiledProceduralHeightfield(opts TerrainTileOptions, resX, resZ int, hf []float64) {
	seed := uint64(opts.Seed)
	oct := opts.Octaves
	gain := 0.25 + 0.55*opts.Roughness
	if isTerrainChunkPreset(opts.Preset) {
		terrainChunkField{
			preset:  opts.Preset,
			freq:    terrainChunkFrequency * opts.Scale,
			octaves: oct,
			seed:    opts.Seed,
			gain:    gain,
			noise:   opts.Noise,
		}.fill(resX, resZ, hf)
		return
	}
	maxSide := math.Max(opts.SizeX, opts.SizeZ)
	aspectX := opts.SizeX / maxSide
	aspectZ := opts.SizeZ / maxSide
	ctl := opts.Noise
	steps := ctl.terracesOr(terrainPresetTerraces(opts.Preset))

	for iz := range resZ {
		vz := float64(iz) / float64(resZ-1)
		cz := (vz*2.0 - 1.0) * aspectZ
		for ix := range resX {
			ux := float64(ix) / float64(resX-1)
			cx := (ux*2.0 - 1.0) * aspectX
			sx := cx * opts.Scale
			sz := cz * opts.Scale
			// sx and sz stay single-assignment: rebinding them changes how the compiler fuses the mountains and hills warp, and with it their default output bits.
			wsx, wsz := ctl.extraWarp(opts.Preset, sx, sz, seed)
			wcx, wcz := cx, cz
			if wsx != sx || wsz != sz {
				wcx, wcz = wsx/opts.Scale, wsz/opts.Scale
			}

			var h float64
			switch opts.Preset {
			case TerrainPresetMountains:
				// Each branch keeps its expression whole so the default floating-point results stay bit-identical.
				var rx, rz float64
				if ctl.WarpSet {
					wx := ctl.Warp * terrainPerlin2Signed(sx*1.4, sz*1.4, seed^0x1111)
					wz := ctl.Warp * terrainPerlin2Signed(sx*1.4+5.2, sz*1.4+1.3, seed^0x2222)
					rx, rz = (sx+wx)*2.1, (sz+wz)*2.1
				} else {
					wx := 0.32 * terrainPerlin2Signed(sx*1.4, sz*1.4, seed^0x1111)
					wz := 0.32 * terrainPerlin2Signed(sx*1.4+5.2, sz*1.4+1.3, seed^0x2222)
					rx, rz = (sx+wx)*2.1, (sz+wz)*2.1
				}
				ridge := terrainBasis2(ctl.basisOr(TerrainNoiseRidged), rx, rz, oct, 2.05, gain, seed^0x3333)
				base := terrainFBM2(sx*1.5, sz*1.5, max(2, oct-1), 2.0, gain, seed^0x4444)
				h = math.Pow(scenesculpt.ClampF64(0.68*ridge+0.32*base, 0, 1), 1.30)

			case TerrainPresetHills:
				var bx, bz float64
				if ctl.WarpSet {
					wx := ctl.Warp * terrainPerlin2Signed(sx*1.1, sz*1.1, seed^0x1515)
					wz := ctl.Warp * terrainPerlin2Signed(sx*1.1+3.7, sz*1.1+2.1, seed^0x2626)
					bx, bz = (sx+wx)*1.8, (sz+wz)*1.8
				} else {
					wx := 0.20 * terrainPerlin2Signed(sx*1.1, sz*1.1, seed^0x1515)
					wz := 0.20 * terrainPerlin2Signed(sx*1.1+3.7, sz*1.1+2.1, seed^0x2626)
					bx, bz = (sx+wx)*1.8, (sz+wz)*1.8
				}
				base := terrainBasis2(ctl.basisOr(TerrainNoiseFBM), bx, bz, oct, 2.0, gain, seed^0x3737)
				h = sceneproctex.Smoothstep(0.15, 0.88, base)

			case TerrainPresetCanyon:
				meander := 0.28*terrainPerlin2Signed(wsz*1.3, 0.5, seed^0x4141) +
					0.10*terrainPerlin2Signed(wsz*3.1, 1.7, seed^0x4242)
				riverDist := math.Abs(wcx - meander)
				gorge := sceneproctex.Smoothstep(0.08, 0.34, riverDist)
				mesaNoise := terrainBasis2(ctl.basisOr(TerrainNoiseFBM), wsx*2.0, wsz*2.0, oct, 2.0, gain, seed^0x4343)
				raw := scenesculpt.ClampF64(0.12+0.78*gorge*(0.72+0.28*mesaNoise)+0.10*mesaNoise, 0, 1)
				h = terrace(raw, steps, 0.60)

			case TerrainPresetIsland:
				dist := math.Sqrt(wcx*wcx + wcz*wcz)
				coastWarp := 0.16 * terrainPerlin2Signed(wsx*1.8, wsz*1.8, seed^0x5151)
				mask := 1.0 - sceneproctex.Smoothstep(0.22, 0.90, dist+coastWarp)
				if ctl.Falloff != "" {
					mask = 1 // the -falloff mask replaces the coastline below
				}
				var core float64
				if ctl.Basis != "" {
					core = terrainBasis2(ctl.Basis, wsx*2.2, wsz*2.2, oct, 2.0, gain, seed^0x5252)
				} else {
					ridge := terrainRidged2(wsx*2.2, wsz*2.2, oct, 2.0, gain, seed^0x5252)
					hills := terrainFBM2(wsx*1.6, wsz*1.6, max(2, oct-1), 2.0, gain, seed^0x5353)
					core = 0.55*ridge + 0.45*hills
				}
				h = scenesculpt.ClampF64(mask*(0.22+0.78*core), 0, 1)

			case TerrainPresetDunes:
				warp := 0.45 * terrainFBM2(wsx*1.2, wsz*1.2, max(2, oct-2), 2.0, gain, seed^0x6161)
				phase := (wsx*0.85+wsz*0.52)*4.2 + warp*2.4
				wave := 1.0 - math.Abs(math.Sin(phase*math.Pi))
				wave = math.Pow(scenesculpt.ClampF64(wave, 0, 1), 1.35)
				macro := terrainBasis2(ctl.basisOr(TerrainNoiseFBM), wsx*1.1, wsz*1.1, max(2, oct-2), 2.0, gain, seed^0x6262)
				ripple := 0.5 + 0.5*math.Sin(((wsx*0.4-wsz*0.9)*14.0+warp*4.0)*math.Pi)
				h = scenesculpt.ClampF64(0.60*wave+0.34*macro+0.06*ripple, 0, 1)

			case TerrainPresetPlateau:
				base := terrainBasis2(ctl.basisOr(TerrainNoiseFBM), wsx*1.6, wsz*1.6, oct, 2.0, gain, seed^0x7171)
				escarpment := sceneproctex.Smoothstep(0.34, 0.54, base)
				detail := terrainFBM2(wsx*4.5, wsz*4.5, max(2, oct-2), 2.0, gain, seed^0x7272)
				h = scenesculpt.ClampF64(0.08+0.78*escarpment+0.14*(detail-0.5)*0.7+0.06*base, 0, 1)
			}
			h = ctl.postShape(opts.Preset, h, ux*2-1, vz*2-1)
			hf[iz*resX+ix] = scenesculpt.ClampF64(h, 0, 1)
		}
	}

	minH, maxH := math.Inf(1), math.Inf(-1)
	for _, h := range hf {
		if h < minH {
			minH = h
		}
		if h > maxH {
			maxH = h
		}
	}
	if opts.Preset == TerrainPresetIsland {
		if maxH > 1e-6 {
			inv := 1.0 / maxH
			for i, h := range hf {
				hf[i] = scenesculpt.ClampF64(h*inv, 0, 1)
			}
		}
		return
	}
	span := maxH - minH
	if span > 1e-6 {
		inv := 1.0 / span
		for i, h := range hf {
			hf[i] = scenesculpt.ClampF64((h-minH)*inv, 0, 1)
		}
	}
}

func buildSingleTerrainTile(
	opts TerrainTileOptions,
	tx, tz int,
	tileID string,
	globalVertsX, globalVertsZ int,
	hf []float64,
	globalNormals [][3]float64,
	globalWeights [][4]float64,
	lodResolutions []int,
) (TerrainTile, error) {
	tileRes := opts.TileRes
	baseGX := tx * tileRes
	baseGZ := tz * tileRes

	// Compute surface elevation range for LOD0 of this tile.
	minElev, maxElev := math.Inf(1), math.Inf(-1)
	for iz := 0; iz <= tileRes; iz++ {
		gz := baseGZ + iz
		for ix := 0; ix <= tileRes; ix++ {
			gx := baseGX + ix
			elev := hf[gz*globalVertsX+gx] * opts.Height
			if elev < minElev {
				minElev = elev
			}
			if elev > maxElev {
				maxElev = elev
			}
		}
	}

	lodList := make([]TerrainTileLOD, 0, len(lodResolutions))
	lodInfos := make([]TerrainTileLODInfo, 0, len(lodResolutions))
	var lod0AABB math3d.AABB
	var lod0Radius float64
	var lod0Center [3]float64

	for level, lodCells := range lodResolutions {
		lodFile := fmt.Sprintf("%s_LOD%d.glb", tileID, level)
		nodeName := fmt.Sprintf("%s_LOD%d", tileID, level)

		sc, aabb, verts, tris, lodHeights, err := buildTerrainTileLODScene(
			opts, tx, tz, nodeName,
			globalVertsX, globalVertsZ,
			hf, globalNormals, globalWeights,
			lodCells,
		)
		if err != nil {
			return TerrainTile{}, err
		}

		maxErr := 0.0
		if level == 0 {
			lod0AABB = aabb
			cx := 0.5 * (float64(aabb.Min.X) + float64(aabb.Max.X))
			cy := 0.5 * (float64(aabb.Min.Y) + float64(aabb.Max.Y))
			cz := 0.5 * (float64(aabb.Min.Z) + float64(aabb.Max.Z))
			lod0Center = [3]float64{scenescatter.Round6(cx), scenescatter.Round6(cy), scenescatter.Round6(cz)}
			dx := 0.5 * (float64(aabb.Max.X) - float64(aabb.Min.X))
			dy := 0.5 * (float64(aabb.Max.Y) - float64(aabb.Min.Y))
			dz := 0.5 * (float64(aabb.Max.Z) - float64(aabb.Min.Z))
			lod0Radius = math.Sqrt(dx*dx + dy*dy + dz*dz)
		} else {
			maxErr = computeTileLODMaxError(hf, globalVertsX, baseGX, baseGZ, tileRes, lodHeights, lodCells, opts.Height)
		}

		info := TerrainTileLODInfo{
			Level:      level,
			File:       lodFile,
			Resolution: lodCells,
			Vertices:   verts,
			Triangles:  tris,
			MaxError:   scenescatter.Round6(maxErr),
		}
		lodList = append(lodList, TerrainTileLOD{Info: info, Scene: sc})
		lodInfos = append(lodInfos, info)
	}

	AssignTerrainTileScreenSizes(lodInfos, lod0Radius)
	for i := range lodInfos {
		lodList[i].Info.ScreenSize = lodInfos[i].ScreenSize
	}

	var nb TerrainTileNeighbors
	if tz > 0 {
		nb.North = fmt.Sprintf("tile_%d_%d", tx, tz-1)
	}
	if tz+1 < opts.TilesZ {
		nb.South = fmt.Sprintf("tile_%d_%d", tx, tz+1)
	}
	if tx+1 < opts.TilesX {
		nb.East = fmt.Sprintf("tile_%d_%d", tx+1, tz)
	}
	if tx > 0 {
		nb.West = fmt.Sprintf("tile_%d_%d", tx-1, tz)
	}

	tileInfo := TerrainTileInfo{
		ID:     tileID,
		Grid:   [2]int{tx, tz},
		Bounds: scenescatter.InternalBox(lod0AABB),
		Center: lod0Center,
		BoundingSphere: TerrainTileSphere{
			Center: lod0Center,
			Radius: scenescatter.Round6(lod0Radius),
		},
		MinElevation: scenescatter.Round6(minElev),
		MaxElevation: scenescatter.Round6(maxElev),
		Neighbors:    nb,
		LODs:         lodInfos,
	}

	return TerrainTile{
		Info: tileInfo,
		LODs: lodList,
	}, nil
}

func buildTerrainTileLODScene(
	opts TerrainTileOptions,
	tx, tz int,
	nodeName string,
	globalVertsX, globalVertsZ int,
	hf []float64,
	globalNormals [][3]float64,
	globalWeights [][4]float64,
	lodCells int,
) (*sceneclothedit1.Scene, math3d.AABB, int, int, []float64, error) {
	globalCellsX := float64(globalVertsX - 1)
	globalCellsZ := float64(globalVertsZ - 1)
	baseGX := float64(tx * opts.TileRes)
	baseGZ := float64(tz * opts.TileRes)
	tileResF := float64(opts.TileRes)

	sideVerts := lodCells + 1
	topVerts := sideVerts * sideVerts
	topTris := lodCells * lodCells * 2

	skirtVerts := 0
	skirtTris := 0
	if opts.SkirtDepth > 0 {
		skirtVerts = 8 * sideVerts
		skirtTris = 8 * lodCells
	}

	positions := make([]math3d.Vec3, 0, topVerts+skirtVerts)
	meshNormals := make([]math3d.Vec3, 0, topVerts+skirtVerts)
	uvs := make([]math3d.Vec2, 0, topVerts+skirtVerts)
	uv2s := make([]math3d.Vec2, 0, topVerts+skirtVerts)
	vcolors := make([]math3d.Vec4, 0, topVerts+skirtVerts)
	indices := make([]uint32, 0, (topTris+skirtTris)*3)
	lodHeights := make([]float64, topVerts)

	sampleGlobal := func(ix, iz int) (pos math3d.Vec3, norm math3d.Vec3, uvLocal, uvWorld math3d.Vec2, col math3d.Vec4, hNorm float64) {
		lu := float64(ix) / float64(lodCells)
		lv := float64(iz) / float64(lodCells)

		// Compute exact global grid coordinates so shared boundaries evaluate identically.
		gxF := baseGX + lu*tileResF
		gzF := baseGZ + lv*tileResF
		if ix == 0 {
			gxF = float64(tx * opts.TileRes)
		} else if ix == lodCells {
			gxF = float64((tx + 1) * opts.TileRes)
		}
		if iz == 0 {
			gzF = float64(tz * opts.TileRes)
		} else if iz == lodCells {
			gzF = float64((tz + 1) * opts.TileRes)
		}

		hNorm, n3, w4 := sampleGlobalField(hf, globalNormals, globalWeights, globalVertsX, globalVertsZ, gxF, gzF)

		wu := gxF / globalCellsX
		wv := gzF / globalCellsZ
		x := (wu - 0.5) * opts.SizeX
		z := (wv - 0.5) * opts.SizeZ
		y := hNorm * opts.Height

		pos = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
		norm = math3d.Vec3{X: float32(n3[0]), Y: float32(n3[1]), Z: float32(n3[2])}
		uvLocal = math3d.Vec2{X: float32(lu), Y: float32(lv)}
		uvWorld = math3d.Vec2{X: float32(wu), Y: float32(wv)}
		col = math3d.Vec4{X: float32(w4[0]), Y: float32(w4[1]), Z: float32(w4[2]), W: float32(w4[3])}
		return pos, norm, uvLocal, uvWorld, col, hNorm
	}

	aabb := math3d.AABBEmpty()
	for iz := range sideVerts {
		for ix := range sideVerts {
			pos, norm, uvLocal, uvWorld, col, hNorm := sampleGlobal(ix, iz)
			lodHeights[iz*sideVerts+ix] = hNorm
			positions = append(positions, pos)
			meshNormals = append(meshNormals, norm)
			uvs = append(uvs, uvLocal)
			uv2s = append(uv2s, uvWorld)
			vcolors = append(vcolors, col)
			aabb = aabb.ExpandPoint(pos)
		}
	}

	// Top surface triangles (CCW upward-facing +Y).
	for iz := range lodCells {
		row0 := uint32(iz * sideVerts)
		row1 := uint32((iz + 1) * sideVerts)
		for ix := range lodCells {
			v00 := row0 + uint32(ix)
			v10 := v00 + 1
			v01 := row1 + uint32(ix)
			v11 := v01 + 1
			indices = append(indices, v00, v01, v11, v00, v11, v10)
		}
	}

	// Optional downward boundary skirt strips on all 4 outer edges to hide LOD T-junctions.
	if opts.SkirtDepth > 0 {
		depth := float32(opts.SkirtDepth)
		addSkirtStrip := func(edgeVert func(i int) int, outNorm math3d.Vec3, flipWinding bool) {
			base := uint32(len(positions))
			for i := range sideVerts {
				src := edgeVert(i)
				pTop := positions[src]
				pBot := math3d.Vec3{X: pTop.X, Y: pTop.Y - depth, Z: pTop.Z}
				uv := uvs[src]
				uv2 := uv2s[src]
				col := vcolors[src]
				positions = append(positions, pTop, pBot)
				meshNormals = append(meshNormals, outNorm, outNorm)
				uvs = append(uvs, uv, uv)
				uv2s = append(uv2s, uv2, uv2)
				vcolors = append(vcolors, col, col)
				aabb = aabb.ExpandPoint(pBot)
			}
			for i := range lodCells {
				t0 := base + uint32(2*i)
				b0 := t0 + 1
				t1 := base + uint32(2*(i+1))
				b1 := t1 + 1
				if flipWinding {
					indices = append(indices, t0, b0, b1, t0, b1, t1)
				} else {
					indices = append(indices, t0, t1, b1, t0, b1, b0)
				}
			}
		}

		// North edge (iz = 0, outward -Z)
		addSkirtStrip(func(i int) int { return i }, math3d.Vec3{Z: -1}, false)
		// South edge (iz = lodCells, outward +Z)
		addSkirtStrip(func(i int) int { return lodCells*sideVerts + i }, math3d.Vec3{Z: 1}, true)
		// West edge (ix = 0, outward -X)
		addSkirtStrip(func(i int) int { return i * sideVerts }, math3d.Vec3{X: -1}, true)
		// East edge (ix = lodCells, outward +X)
		addSkirtStrip(func(i int) int { return i*sideVerts + lodCells }, math3d.Vec3{X: 1}, false)
	}

	vcolors, splat := terrainSplatVertexData(vcolors)
	mesh := render3d.Mesh{
		Positions:    positions,
		Normals:      meshNormals,
		UVs:          uvs,
		UV2s:         uv2s,
		Indices:      indices,
		LinearColors: vcolors,
		Custom:       splat,
	}
	if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
		return nil, math3d.AABB{}, 0, 0, nil, fmt.Errorf("terraintile: tangents for %s: %w", nodeName, err)
	}

	mat := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness: float32(opts.MatRoughness),
		Metallic:  0,
	}

	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	meshNode.SetLocalBounds(aabb)
	if err := root.AddChild(meshNode); err != nil {
		return nil, math3d.AABB{}, 0, 0, nil, err
	}
	part := scenemodel.Part{
		Mesh:         mesh,
		MeshID:       1,
		MaterialID:   1,
		Material:     mat,
		VertexColors: vcolors,
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  []scenemodel.Part{part},
		}},
		Meshes:    1,
		Materials: 1,
	}
	sc := &sceneclothedit1.Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: map[uint32]string{1: opts.Name + "_mat"},
	}
	if len(mesh.Positions) == 0 {
		return nil, math3d.AABB{}, 0, 0, nil, errors.New("terraintile: generated empty tile mesh")
	}
	return sc, aabb, len(mesh.Positions), len(mesh.Indices) / 3, lodHeights, nil
}

// sampleGlobalField reads an exact grid vertex when (gxF, gzF) lands on integer
// coordinates, and bilinearly interpolates height, normal and splat weights otherwise.
func sampleGlobalField(
	hf []float64,
	normals [][3]float64,
	weights [][4]float64,
	resX, resZ int,
	gxF, gzF float64,
) (float64, [3]float64, [4]float64) {
	gxF = scenesculpt.ClampF64(gxF, 0, float64(resX-1))
	gzF = scenesculpt.ClampF64(gzF, 0, float64(resZ-1))

	rx := math.Round(gxF)
	rz := math.Round(gzF)
	if math.Abs(gxF-rx) < 1e-9 && math.Abs(gzF-rz) < 1e-9 {
		ix := sceneproctex.ClampInt(int(rx), 0, resX-1)
		iz := sceneproctex.ClampInt(int(rz), 0, resZ-1)
		idx := iz*resX + ix
		return hf[idx], normals[idx], weights[idx]
	}

	x0 := sceneproctex.ClampInt(int(math.Floor(gxF)), 0, resX-1)
	z0 := sceneproctex.ClampInt(int(math.Floor(gzF)), 0, resZ-1)
	x1 := min(x0+1, resX-1)
	z1 := min(z0+1, resZ-1)
	tx := gxF - float64(x0)
	tz := gzF - float64(z0)

	i00 := z0*resX + x0
	i10 := z0*resX + x1
	i01 := z1*resX + x0
	i11 := z1*resX + x1

	w00 := (1 - tx) * (1 - tz)
	w10 := tx * (1 - tz)
	w01 := (1 - tx) * tz
	w11 := tx * tz

	h := hf[i00]*w00 + hf[i10]*w10 + hf[i01]*w01 + hf[i11]*w11
	n := scenesculpt.Unit3([3]float64{
		normals[i00][0]*w00 + normals[i10][0]*w10 + normals[i01][0]*w01 + normals[i11][0]*w11,
		normals[i00][1]*w00 + normals[i10][1]*w10 + normals[i01][1]*w01 + normals[i11][1]*w11,
		normals[i00][2]*w00 + normals[i10][2]*w10 + normals[i01][2]*w01 + normals[i11][2]*w11,
	})
	if scenecore3.Dot3(n, n) < 1e-12 {
		n = [3]float64{0, 1, 0}
	}
	var wt [4]float64
	for c := range 4 {
		wt[c] = weights[i00][c]*w00 + weights[i10][c]*w10 + weights[i01][c]*w01 + weights[i11][c]*w11
	}
	return h, n, wt
}

// computeTileLODMaxError measures the maximum vertical deviation in metres
// between a coarser LOD triangulated surface and the LOD0 heightfield.
func computeTileLODMaxError(
	hf []float64,
	globalVertsX, baseGX, baseGZ, tileRes int,
	lodHeights []float64,
	lodCells int,
	height float64,
) float64 {
	sideVerts := lodCells + 1
	maxErr := 0.0
	for iz := 0; iz <= tileRes; iz++ {
		v := float64(iz) / float64(tileRes) * float64(lodCells)
		cz := sceneproctex.ClampInt(int(math.Floor(v)), 0, lodCells-1)
		tz := v - float64(cz)
		for ix := 0; ix <= tileRes; ix++ {
			u := float64(ix) / float64(tileRes) * float64(lodCells)
			cx := sceneproctex.ClampInt(int(math.Floor(u)), 0, lodCells-1)
			tx := u - float64(cx)

			// Match the diagonal split used by buildTerrainTileLODScene:
			// (v00, v01, v11) for tx <= tz, and (v00, v11, v10) for tx > tz.
			h00 := lodHeights[cz*sideVerts+cx]
			h10 := lodHeights[cz*sideVerts+cx+1]
			h01 := lodHeights[(cz+1)*sideVerts+cx]
			h11 := lodHeights[(cz+1)*sideVerts+cx+1]
			var hLOD float64
			if tx <= tz {
				hLOD = h00 + (h01-h00)*tz + (h11-h01)*tx
			} else {
				hLOD = h00 + (h10-h00)*tx + (h11-h10)*tz
			}
			h0 := hf[(baseGZ+iz)*globalVertsX+(baseGX+ix)]
			diff := math.Abs(h0-hLOD) * height
			if diff > maxErr {
				maxErr = diff
			}
		}
	}
	return maxErr
}

// AssignTerrainTileScreenSizes computes strictly decreasing Unreal/Unity
// screen-height switch thresholds in (0, 1] calibrated to each LOD's geometric error.
func AssignTerrainTileScreenSizes(lods []TerrainTileLODInfo, radius float64) {
	if len(lods) == 0 {
		return
	}
	lods[0].ScreenSize = 1.0
	for i := 1; i < len(lods); i++ {
		prev := lods[i-1].ScreenSize
		fallback := prev * 0.5
		s := fallback
		if lods[i].MaxError > 1e-9 && radius > 1e-9 {
			// e_px = (maxError / (2*R)) * screenSize * refHeight <= pixelTol
			cal := (2.0 * radius * DefaultTerrainTilePixelError) / (lods[i].MaxError * terrainTileRefHeight)
			if cal < s {
				s = cal
			}
		}
		if s >= prev {
			s = prev * 0.5
		}
		if s < 0.01 {
			s = max(0.001, prev*0.5)
		}
		lods[i].ScreenSize = scenescatter.Round6(s)
	}
}

// BuildTerrainTilesSceneYAML formats a ready-to-render NSGo Game version-4
// scene YAML file assembling all LOD0 tiles in world space with a sky
// environment, directional sun light and overview camera.
func BuildTerrainTilesSceneYAML(name string, manifest TerrainTileManifest, lod0RelPaths []string) string {
	if strings.TrimSpace(name) == "" {
		name = "TerrainWorld"
	}
	var b strings.Builder
	b.WriteString("version: 4\n")
	fmt.Fprintf(&b, "name: %s\n", name)
	b.WriteString("environment:\n")
	b.WriteString("  sky:\n")
	b.WriteString("    kind: color\n")
	b.WriteString("    color: '#8db4d8'\n")
	b.WriteString("  ambientIntensity: 0.35\n")
	b.WriteString("  tonemapping: aces\n")
	b.WriteString("  exposure: 1.0\n")
	b.WriteString("layers:\n")
	b.WriteString("  - name: main\n")
	b.WriteString("    objects:\n")

	spanX := manifest.WorldSize[0]
	spanZ := manifest.WorldSize[1]
	span := math.Max(spanX, spanZ)
	if span < 8 {
		span = 8
	}
	camX := 0.0
	camY := manifest.Height + span*0.55
	camZ := span * 0.85
	rotX := -0.58
	rotY := 0.0
	if manifest.Bounds != nil {
		camX = 0.5 * (manifest.Bounds.Min[0] + manifest.Bounds.Max[0])
		midZ := 0.5 * (manifest.Bounds.Min[2] + manifest.Bounds.Max[2])
		camZ = midZ + span*0.85
	}

	b.WriteString("      - id: cam\n")
	fmt.Fprintf(&b, "        x: %.4f\n", camX)
	fmt.Fprintf(&b, "        \"y\": %.4f\n", camY)
	fmt.Fprintf(&b, "        posZ: %.4f\n", camZ)
	fmt.Fprintf(&b, "        rotX: %.4f\n", rotX)
	fmt.Fprintf(&b, "        rotY: %.4f\n", rotY)
	b.WriteString("        camera:\n")
	b.WriteString("          fov: 48\n")
	b.WriteString("          current: true\n")

	b.WriteString("      - id: sun\n")
	fmt.Fprintf(&b, "        \"y\": %.4f\n", manifest.Height+span*0.5)
	b.WriteString("        rotX: -0.75\n")
	b.WriteString("        rotY: 0.65\n")
	b.WriteString("        light:\n")
	b.WriteString("          kind: directional\n")
	b.WriteString("          color: '#fff4e0'\n")
	b.WriteString("          intensity: 2.2\n")

	for i, tile := range manifest.Tiles {
		if i >= len(lod0RelPaths) {
			break
		}
		fmt.Fprintf(&b, "      - id: %s\n", tile.ID)
		fmt.Fprintf(&b, "        model: %q\n", lod0RelPaths[i])
	}

	return b.String()
}
