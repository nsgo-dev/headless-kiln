package sceneterraingen

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/png"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TerrainPreset identifies a built-in procedural terrain landscape preset.
type TerrainPreset string

const (
	TerrainPresetMountains TerrainPreset = "mountains"
	TerrainPresetHills     TerrainPreset = "hills"
	TerrainPresetCanyon    TerrainPreset = "canyon"
	TerrainPresetIsland    TerrainPreset = "island"
	TerrainPresetDunes     TerrainPreset = "dunes"
	TerrainPresetPlateau   TerrainPreset = "plateau"
)

const (
	DefaultTerrainPreset      = TerrainPresetMountains
	DefaultTerrainRes         = 128
	MinTerrainRes             = 2
	MaxTerrainRes             = 1024
	DefaultTerrainSize        = 64.0
	DefaultTerrainHeight      = 16.0
	DefaultTerrainOctaves     = 6
	MaxTerrainOctaves         = 12
	DefaultTerrainScale       = 1.0
	DefaultTerrainErodeRadius = 3
	MaxTerrainErodeRadius     = 16
	MaxTerrainErodeDroplets   = 1_000_000
	DefaultTerrainUVScale     = 1.0
	DefaultTerrainRoughness   = 0.92
)

var terrainPresets = []TerrainPreset{
	TerrainPresetMountains,
	TerrainPresetHills,
	TerrainPresetCanyon,
	TerrainPresetIsland,
	TerrainPresetDunes,
	TerrainPresetPlateau,
	TerrainPresetRollingHills,
	TerrainPresetRidges,
	TerrainPresetTerracedValley,
	TerrainPresetRoundIsland,
	TerrainPresetLongDunes,
	TerrainPresetCrater,
}

// TerrainPresets returns the canonical ordered list of built-in terrain preset names.
func TerrainPresets() []string {
	out := make([]string, len(terrainPresets))
	for i, p := range terrainPresets {
		out[i] = string(p)
	}
	return out
}

// ParseTerrainPreset validates and normalizes a terrain preset name.
func ParseTerrainPreset(name string) (TerrainPreset, error) {
	p := TerrainPreset(strings.ToLower(strings.TrimSpace(name)))
	if slices.Contains(terrainPresets, p) {
		return p, nil
	}
	return "", diag.Usagef("-style: unknown terrain style %q (want one of %s)", name, strings.Join(TerrainPresets(), ", "))
}

// TerrainOptions configures procedural or heightmap-driven terrain generation,
// hydraulic droplet erosion, mesh construction, and splatmap baking.
type TerrainOptions struct {
	Noise TerrainNoiseControls // noise basis, warp, terrace and falloff overrides (zero value keeps the preset)

	Name          string        // mesh and node name (default "terrain")
	Preset        TerrainPreset // one of TerrainPresets (default mountains)
	Heightmap     image.Image   // optional external heightmap image, or an elevation grid from LoadTerrainHeightmap
	HeightmapPath string        // optional source path recorded in stats
	ResX          int           // grid vertices along X (default 128)
	ResZ          int           // grid vertices along Z (default 128)
	SizeX         float64       // world width along X in metres (default 64)
	SizeZ         float64       // world depth along Z in metres (default 64)
	Height        float64       // maximum vertical amplitude in metres (default 16)
	Seed          int64         // deterministic seed for noise and erosion
	Octaves       int           // multi-octave noise count (default 6)
	Scale         float64       // noise frequency scale multiplier (default 1.0)
	ErodeDroplets int           // hydraulic erosion droplet count (default 0)
	ErodeRadius   int           // Gaussian erosion brush radius in grid cells (default 3)
	SkirtDepth    float64       // vertical border skirt depth in metres (default 0)
	UVScale       float64       // UV0 repeat factor across the terrain (default 1.0)
	SkirtFlat     bool          // level the skirt's bottom edge at SkirtDepth below zero height instead of following the border
	Roughness     float64       // material roughness in [0, 1] (default 0.92)

	VertexColors TerrainVertexColors // what COLOR_0 carries (default splat)

	ThermalIterations int                 // thermal (talus) erosion passes after hydraulic erosion (default 0)
	TalusAngle        float64             // steepest stable slope in degrees for thermal erosion (default 35)
	FlattenPads       []TerrainFlattenPad // gameplay pads levelled after erosion
	FlattenBlend      float64             // smoothstep blend ring width around each pad in metres (0 = hard edge)

	ErosionMaps bool // also record where erosion acted in TerrainResult.ErosionMaps
}

// TerrainStats summarizes a generated terrain mesh and heightfield.
type TerrainStats struct {
	Noise *TerrainNoiseStats `json:"noise,omitempty"` // set only when a noise control overrides the preset

	Preset          string  `json:"preset"`
	Heightmap       string  `json:"heightmap,omitempty"`
	ResX            int     `json:"resX"`
	ResZ            int     `json:"resZ"`
	SizeX           float64 `json:"sizeX"`
	SizeZ           float64 `json:"sizeZ"`
	Height          float64 `json:"height"`
	Seed            int64   `json:"seed"`
	Octaves         int     `json:"octaves"`
	Scale           float64 `json:"scale"`
	ErodeDroplets   int     `json:"erodeDroplets"`
	SkirtDepth      float64 `json:"skirtDepth"`
	MinElevation    float64 `json:"minElevation"`
	MaxElevation    float64 `json:"maxElevation"`
	MeanElevation   float64 `json:"meanElevation"`
	Vertices        int     `json:"vertices"`
	Triangles       int     `json:"triangles"`
	HasSkirt        bool    `json:"hasSkirt"`
	HasTangents     bool    `json:"hasTangents"`
	HasVertexColors bool    `json:"hasVertexColors"`

	ThermalIterations int                 `json:"thermalIterations,omitempty"`
	TalusAngle        float64             `json:"talusAngle,omitempty"`
	FlattenPads       []TerrainFlattenPad `json:"flattenPads,omitempty"`
}

// TerrainResult holds the built terrain scene, heightfield, splatmap and 16-bit heightmap images.
type TerrainResult struct {
	Scene       *sceneclothedit1.Scene
	Stats       TerrainStats
	Heightfield []float64           // normalized [0, 1] heights in row-major order (z*ResX + x)
	Splatmap    *image.NRGBA        // RGBA splatmap (R=grass, G=rock, B=sand, A=snow), channel sum == 255
	HeightImage *image.Gray16       // 16-bit grayscale heightmap
	ErosionMaps *TerrainErosionMaps // set when TerrainOptions.ErosionMaps is
}

// BuildTerrain generates a deterministic procedural (or heightmap-loaded) terrain,
// optionally runs particle-based hydraulic droplet erosion, bakes a normalized RGBA
// game splatmap and 16-bit heightmap PNG, and builds a glTF-ready terrain mesh.
func BuildTerrain(opts TerrainOptions) (*TerrainResult, error) {
	norm, err := normalizeTerrainOptions(opts)
	if err != nil {
		return nil, err
	}

	resX, resZ := norm.ResX, norm.ResZ
	hf := make([]float64, resX*resZ)
	presetLabel := string(norm.Preset)
	if norm.Heightmap != nil {
		sampleHeightmapImage(norm.Heightmap, resX, resZ, hf)
		presetLabel = "heightmap"
	} else {
		generateProceduralHeightfield(norm, hf)
	}

	var track *terrainErosionTrack
	if norm.ErosionMaps {
		track = newTerrainErosionTrack(len(hf))
	}
	if norm.ErodeDroplets > 0 {
		erodeHeightfield(hf, resX, resZ, norm.ErodeDroplets, norm.ErodeRadius, uint64(norm.Seed)^0x9e3779b97f4a7c15, track)
	}
	var talus []float64
	if track != nil {
		talus = track.talus
	}
	thermalErodeHeightfield(hf, resX, resZ, norm.ThermalIterations, norm.TalusAngle, norm.SizeX, norm.SizeZ, norm.Height, talus)
	pads, err := flattenTerrainPads(hf, resX, resZ, norm.SizeX, norm.SizeZ, norm.Height, norm.FlattenBlend, norm.FlattenPads)
	if err != nil {
		return nil, err
	}

	var normals [][3]float64
	if norm.isChunk() {
		normals = computeTerrainFaceNormals(norm, hf)
	} else {
		normals = computeTerrainNormals(hf, resX, resZ, norm.SizeX, norm.SizeZ, norm.Height)
	}
	weights := computeTerrainSplatWeights(hf, normals, resX, resZ, uint64(norm.Seed)^0x517cc1b727220a95)

	splatImg := buildTerrainSplatmapImage(weights, resX, resZ)
	heightImg := buildTerrainHeight16Image(hf, resX, resZ)

	sc, verts, tris, hasTangents, err := buildTerrainMeshScene(norm, hf, normals, weights)
	if err != nil {
		return nil, err
	}

	minH, maxH, sumH := math.Inf(1), math.Inf(-1), 0.0
	for _, h := range hf {
		elev := h * norm.Height
		if elev < minH {
			minH = elev
		}
		if elev > maxH {
			maxH = elev
		}
		sumH += elev
	}
	meanH := sumH / float64(len(hf))

	stats := TerrainStats{
		Noise: norm.Noise.Stats(norm.Preset),

		Preset:          presetLabel,
		Heightmap:       norm.HeightmapPath,
		ResX:            resX,
		ResZ:            resZ,
		SizeX:           scenescatter.Round6(norm.SizeX),
		SizeZ:           scenescatter.Round6(norm.SizeZ),
		Height:          scenescatter.Round6(norm.Height),
		Seed:            norm.Seed,
		Octaves:         norm.Octaves,
		Scale:           scenescatter.Round6(norm.Scale),
		ErodeDroplets:   norm.ErodeDroplets,
		SkirtDepth:      scenescatter.Round6(norm.SkirtDepth),
		MinElevation:    scenescatter.Round6(minH),
		MaxElevation:    scenescatter.Round6(maxH),
		MeanElevation:   scenescatter.Round6(meanH),
		Vertices:        verts,
		Triangles:       tris,
		HasSkirt:        norm.SkirtDepth > 0,
		HasTangents:     hasTangents,
		HasVertexColors: norm.VertexColors != TerrainVertexColorsNone,
		FlattenPads:     pads,
	}
	if norm.ThermalIterations > 0 {
		stats.ThermalIterations = norm.ThermalIterations
		stats.TalusAngle = scenescatter.Round6(norm.TalusAngle)
	}

	res := &TerrainResult{
		Scene:       sc,
		Stats:       stats,
		Heightfield: hf,
		Splatmap:    splatImg,
		HeightImage: heightImg,
	}
	if track != nil {
		res.ErosionMaps = track.maps(resX, resZ, norm.Height)
	}
	return res, nil
}

func normalizeTerrainOptions(opts TerrainOptions) (TerrainOptions, error) {
	if opts.Name == "" {
		opts.Name = "terrain"
	}
	if opts.Heightmap == nil {
		if opts.Preset == "" {
			opts.Preset = DefaultTerrainPreset
		}
		p, err := ParseTerrainPreset(string(opts.Preset))
		if err != nil {
			return opts, fmt.Errorf("terrain: %w", err)
		}
		opts.Preset = p
	}
	if opts.ResX == 0 {
		opts.ResX = DefaultTerrainRes
	}
	if opts.ResZ == 0 {
		opts.ResZ = opts.ResX
	}
	if opts.ResX < MinTerrainRes || opts.ResX > MaxTerrainRes || opts.ResZ < MinTerrainRes || opts.ResZ > MaxTerrainRes {
		return opts, fmt.Errorf("terrain: resolution %dx%d must be within %d..%d", opts.ResX, opts.ResZ, MinTerrainRes, MaxTerrainRes)
	}
	if opts.SizeX == 0 {
		opts.SizeX = DefaultTerrainSize
	}
	if opts.SizeZ == 0 {
		opts.SizeZ = opts.SizeX
	}
	if !IsFinitePositive(opts.SizeX) || !IsFinitePositive(opts.SizeZ) {
		return opts, fmt.Errorf("terrain: size must be positive and finite, got %vx%v", opts.SizeX, opts.SizeZ)
	}
	if opts.Height == 0 {
		opts.Height = DefaultTerrainHeight
	}
	if !IsFinitePositive(opts.Height) {
		return opts, fmt.Errorf("terrain: height must be positive and finite, got %v", opts.Height)
	}
	if opts.Octaves == 0 {
		opts.Octaves = DefaultTerrainOctaves
	}
	if opts.Octaves < 1 || opts.Octaves > MaxTerrainOctaves {
		return opts, fmt.Errorf("terrain: octaves must be in 1..%d, got %d", MaxTerrainOctaves, opts.Octaves)
	}
	if opts.Scale == 0 {
		opts.Scale = DefaultTerrainScale
	}
	if !IsFinitePositive(opts.Scale) {
		return opts, fmt.Errorf("terrain: scale must be positive and finite, got %v", opts.Scale)
	}
	if opts.Heightmap != nil && opts.Noise.Active() {
		return opts, errors.New("terrain: noise basis, warp, terraces and falloff need a procedural preset, not a heightmap")
	}
	noise, err := opts.Noise.Normalize("terrain")
	if err != nil {
		return opts, err
	}
	opts.Noise = noise
	if opts.ErodeDroplets < 0 || opts.ErodeDroplets > MaxTerrainErodeDroplets {
		return opts, fmt.Errorf("terrain: erode droplets must be in 0..%d, got %d", MaxTerrainErodeDroplets, opts.ErodeDroplets)
	}
	if opts.ErodeRadius == 0 {
		opts.ErodeRadius = DefaultTerrainErodeRadius
	}
	if opts.ErodeRadius < 1 || opts.ErodeRadius > MaxTerrainErodeRadius {
		return opts, fmt.Errorf("terrain: erode radius must be in 1..%d, got %d", MaxTerrainErodeRadius, opts.ErodeRadius)
	}
	if math.IsNaN(opts.SkirtDepth) || math.IsInf(opts.SkirtDepth, 0) || opts.SkirtDepth < 0 {
		return opts, fmt.Errorf("terrain: skirt depth must be finite and >= 0, got %v", opts.SkirtDepth)
	}
	if opts.SkirtFlat && opts.SkirtDepth == 0 {
		return opts, errors.New("terrain: a flat skirt needs a skirt depth over 0")
	}
	colors, err := parseTerrainVertexColors(string(opts.VertexColors))
	if err != nil {
		return opts, fmt.Errorf("terrain: %w", err)
	}
	opts.VertexColors = colors
	if opts.UVScale == 0 {
		opts.UVScale = DefaultTerrainUVScale
	}
	if !IsFinitePositive(opts.UVScale) {
		return opts, fmt.Errorf("terrain: uv-scale must be positive and finite, got %v", opts.UVScale)
	}
	if opts.Roughness == 0 {
		opts.Roughness = DefaultTerrainRoughness
	}
	if math.IsNaN(opts.Roughness) || math.IsInf(opts.Roughness, 0) || opts.Roughness < 0 || opts.Roughness > 1 {
		return opts, fmt.Errorf("terrain: roughness must be in [0, 1], got %v", opts.Roughness)
	}
	if err := validateTerrainShapeOptions(&opts); err != nil {
		return opts, err
	}
	return opts, nil
}

// isChunk reports whether the terrain is a chunk preset, not a heightmap or another preset.
func (o TerrainOptions) isChunk() bool {
	return o.Heightmap == nil && isTerrainChunkPreset(o.Preset)
}

func IsFinitePositive(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// --- Deterministic 2D Gradient Noise ---

var perlin2Grads = [8][2]float64{
	{1, 0}, {-1, 0}, {0, 1}, {0, -1},
	{0.7071067811865476, 0.7071067811865476},
	{-0.7071067811865476, 0.7071067811865476},
	{0.7071067811865476, -0.7071067811865476},
	{-0.7071067811865476, -0.7071067811865476},
}

func hash2DU64(ix, iz int, seed uint64) uint64 {
	return scenesculpt.Splitmix64(
		uint64(int64(ix))*0x9e3779b185ebca87 ^
			uint64(int64(iz))*0xc2b2ae3d27d4eb4f ^
			seed,
	)
}

func perlin2GradDot(ix, iz int, dx, dz float64, seed uint64) float64 {
	g := perlin2Grads[hash2DU64(ix, iz, seed)&7]
	return g[0]*dx + g[1]*dz
}

func terrainPerlin2Signed(x, z float64, seed uint64) float64 {
	x0 := int(math.Floor(x))
	z0 := int(math.Floor(z))
	dx := x - float64(x0)
	dz := z - float64(z0)
	tx := sceneproctex.Fade5(dx)
	tz := sceneproctex.Fade5(dz)

	n00 := perlin2GradDot(x0, z0, dx, dz, seed)
	n10 := perlin2GradDot(x0+1, z0, dx-1, dz, seed)
	n01 := perlin2GradDot(x0, z0+1, dx, dz-1, seed)
	n11 := perlin2GradDot(x0+1, z0+1, dx-1, dz-1, seed)

	nx0 := sceneproctex.LerpF64(n00, n10, tx)
	nx1 := sceneproctex.LerpF64(n01, n11, tx)
	return scenesculpt.ClampF64(sceneproctex.LerpF64(nx0, nx1, tz), -1, 1)
}

func terrainFBM2(x, z float64, octaves int, lacunarity, gain float64, seed uint64) float64 {
	var sum, norm float64
	freq, amp := 1.0, 1.0
	for i := range octaves {
		n := 0.5 + 0.5*terrainPerlin2Signed(x*freq, z*freq, seed+uint64(i)*0x100000001b3)
		sum += amp * n
		norm += amp
		freq *= lacunarity
		amp *= gain
	}
	if norm == 0 {
		return 0.5
	}
	return scenesculpt.ClampF64(sum/norm, 0, 1)
}

func terrainRidged2(x, z float64, octaves int, lacunarity, gain float64, seed uint64) float64 {
	var sum, norm float64
	freq, amp, weight := 1.0, 1.0, 1.0
	for i := range octaves {
		n := terrainPerlin2Signed(x*freq, z*freq, seed+uint64(i)*0x100000001b3)
		sig := 1.0 - math.Abs(n)
		sig *= sig
		sig *= weight
		weight = scenesculpt.ClampF64(sig*2.0, 0, 1)
		sum += sig * amp
		norm += amp
		freq *= lacunarity
		amp *= gain
	}
	if norm == 0 {
		return 0
	}
	return scenesculpt.ClampF64(sum/norm, 0, 1)
}

// --- Procedural Heightfield Presets ---

func generateProceduralHeightfield(opts TerrainOptions, hf []float64) {
	resX, resZ := opts.ResX, opts.ResZ
	if opts.isChunk() {
		terrainChunkField{
			preset:  opts.Preset,
			freq:    terrainChunkFrequency * opts.Scale,
			octaves: opts.Octaves,
			seed:    opts.Seed,
			noise:   opts.Noise,
		}.fill(resX, resZ, hf)
		return
	}
	seed := uint64(opts.Seed)
	oct := opts.Octaves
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
				ridge := terrainBasis2(ctl.basisOr(TerrainNoiseRidged), rx, rz, oct, 2.05, 0.52, seed^0x3333)
				base := terrainFBM2(sx*1.5, sz*1.5, max(2, oct-1), 2.0, 0.5, seed^0x4444)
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
				base := terrainBasis2(ctl.basisOr(TerrainNoiseFBM), bx, bz, oct, 2.0, 0.48, seed^0x3737)
				h = sceneproctex.Smoothstep(0.15, 0.88, base)

			case TerrainPresetCanyon:
				// Elevated stratified plateau bisected by a winding river gorge.
				meander := 0.28*terrainPerlin2Signed(wsz*1.3, 0.5, seed^0x4141) +
					0.10*terrainPerlin2Signed(wsz*3.1, 1.7, seed^0x4242)
				riverDist := math.Abs(wcx - meander)
				gorge := sceneproctex.Smoothstep(0.08, 0.34, riverDist)
				mesaNoise := terrainBasis2(ctl.basisOr(TerrainNoiseFBM), wsx*2.0, wsz*2.0, oct, 2.0, 0.5, seed^0x4343)
				raw := scenesculpt.ClampF64(0.12+0.78*gorge*(0.72+0.28*mesaNoise)+0.10*mesaNoise, 0, 1)
				// Smooth geological strata terracing along canyon walls.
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
					core = terrainBasis2(ctl.Basis, wsx*2.2, wsz*2.2, oct, 2.0, 0.5, seed^0x5252)
				} else {
					ridge := terrainRidged2(wsx*2.2, wsz*2.2, oct, 2.0, 0.5, seed^0x5252)
					hills := terrainFBM2(wsx*1.6, wsz*1.6, max(2, oct-1), 2.0, 0.5, seed^0x5353)
					core = 0.55*ridge + 0.45*hills
				}
				h = scenesculpt.ClampF64(mask*(0.22+0.78*core), 0, 1)

			case TerrainPresetDunes:
				// Wind-swept asymmetric sand dunes with fine cross-ripples.
				warp := 0.45 * terrainFBM2(wsx*1.2, wsz*1.2, max(2, oct-2), 2.0, 0.5, seed^0x6161)
				phase := (wsx*0.85+wsz*0.52)*4.2 + warp*2.4
				wave := 1.0 - math.Abs(math.Sin(phase*math.Pi))
				wave = math.Pow(scenesculpt.ClampF64(wave, 0, 1), 1.35)
				macro := terrainBasis2(ctl.basisOr(TerrainNoiseFBM), wsx*1.1, wsz*1.1, max(2, oct-2), 2.0, 0.5, seed^0x6262)
				ripple := 0.5 + 0.5*math.Sin(((wsx*0.4-wsz*0.9)*14.0+warp*4.0)*math.Pi)
				h = scenesculpt.ClampF64(0.60*wave+0.34*macro+0.06*ripple, 0, 1)

			case TerrainPresetPlateau:
				base := terrainBasis2(ctl.basisOr(TerrainNoiseFBM), wsx*1.6, wsz*1.6, oct, 2.0, 0.5, seed^0x7171)
				escarpment := sceneproctex.Smoothstep(0.34, 0.54, base)
				detail := terrainFBM2(wsx*4.5, wsz*4.5, max(2, oct-2), 2.0, 0.5, seed^0x7272)
				h = scenesculpt.ClampF64(0.08+0.78*escarpment+0.14*(detail-0.5)*0.7+0.06*base, 0, 1)
			}
			h = ctl.postShape(opts.Preset, h, ux*2-1, vz*2-1)
			hf[iz*resX+ix] = scenesculpt.ClampF64(h, 0, 1)
		}
	}

	// Normalize heightfield so the terrain uses its full [0, 1] vertical range,
	// preserving zero sea-level edges for the island preset.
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

// --- External Heightmap Sampling ---

func sampleHeightmapImage(img image.Image, resX, resZ int, hf []float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return
	}
	readGray := func(x, y int) float64 {
		px := b.Min.X + sceneproctex.ClampInt(x, 0, w-1)
		py := b.Min.Y + sceneproctex.ClampInt(y, 0, h-1)
		switch src := img.(type) {
		case *terrainHeightGrid:
			return src.norm[py*src.cols+px]
		case *image.Gray16:
			return float64(src.Gray16At(px, py).Y) / 65535.0
		case *image.Gray:
			return float64(src.GrayAt(px, py).Y) / 255.0
		default:
			r, g, bl, _ := img.At(px, py).RGBA()
			lum := 0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(bl)
			return scenesculpt.ClampF64(lum/65535.0, 0, 1)
		}
	}
	for iz := range resZ {
		fy := float64(iz) / float64(resZ-1) * float64(h-1)
		y0 := int(math.Floor(fy))
		y1 := min(y0+1, h-1)
		ty := fy - float64(y0)
		for ix := range resX {
			fx := float64(ix) / float64(resX-1) * float64(w-1)
			x0 := int(math.Floor(fx))
			x1 := min(x0+1, w-1)
			tx := fx - float64(x0)

			v00 := readGray(x0, y0)
			v10 := readGray(x1, y0)
			v01 := readGray(x0, y1)
			v11 := readGray(x1, y1)
			hf[iz*resX+ix] = scenesculpt.ClampF64(sceneproctex.LerpF64(sceneproctex.LerpF64(v00, v10, tx), sceneproctex.LerpF64(v01, v11, tx), ty), 0, 1)
		}
	}
}

// --- Deterministic Hydraulic Droplet Erosion ---

type erosionBrushOffset struct {
	dx, dz int
	weight float64
}

func buildGaussianErosionBrush(radius int) []erosionBrushOffset {
	sigma := math.Max(float64(radius)*0.5, 0.75)
	invTwoSig2 := 1.0 / (2.0 * sigma * sigma)
	var brush []erosionBrushOffset
	sumW := 0.0
	r2 := float64(radius * radius)
	for dz := -radius; dz <= radius; dz++ {
		for dx := -radius; dx <= radius; dx++ {
			d2 := float64(dx*dx + dz*dz)
			if d2 > r2 {
				continue
			}
			w := math.Exp(-d2 * invTwoSig2)
			brush = append(brush, erosionBrushOffset{dx: dx, dz: dz, weight: w})
			sumW += w
		}
	}
	if sumW > 0 {
		inv := 1.0 / sumW
		for i := range brush {
			brush[i].weight *= inv
		}
	}
	return brush
}

// erodeHeightfield runs droplets of hydraulic erosion over hf. A non-nil track records where water passed and where material was removed and deposited; it never changes the heights.
func erodeHeightfield(hf []float64, resX, resZ, droplets, radius int, seed uint64, track *terrainErosionTrack) {
	if droplets <= 0 || resX < 3 || resZ < 3 {
		return
	}
	brush := buildGaussianErosionBrush(radius)
	rngState := seed
	nextFloat := func() float64 {
		rngState += 0x9e3779b97f4a7c15
		h := scenesculpt.Splitmix64(rngState)
		return float64(h>>11) * (1.0 / (1 << 53))
	}

	const (
		inertia                = 0.05
		sedimentCapacityFactor = 4.0
		minSedimentCapacity    = 0.004
		erodeSpeed             = 0.30
		depositSpeed           = 0.30
		evaporateSpeed         = 0.015
		gravity                = 4.0
		maxSteps               = 64
	)

	maxX := float64(resX - 1)
	maxZ := float64(resZ - 1)

	sampleHeightAndGrad := func(px, pz float64) (h, gx, gz float64) {
		cx := sceneproctex.ClampInt(int(px), 0, resX-2)
		cz := sceneproctex.ClampInt(int(pz), 0, resZ-2)
		u := px - float64(cx)
		v := pz - float64(cz)

		idx00 := cz*resX + cx
		h00 := hf[idx00]
		h10 := hf[idx00+1]
		h01 := hf[idx00+resX]
		h11 := hf[idx00+resX+1]

		gx = (h10-h00)*(1-v) + (h11-h01)*v
		gz = (h01-h00)*(1-u) + (h11-h10)*u
		h = h00*(1-u)*(1-v) + h10*u*(1-v) + h01*(1-u)*v + h11*u*v
		return h, gx, gz
	}

	for range droplets {
		px := nextFloat() * (maxX - 1e-4)
		pz := nextFloat() * (maxZ - 1e-4)
		dirX, dirZ := 0.0, 0.0
		speed := 1.0
		water := 1.0
		sediment := 0.0

		for range maxSteps {
			cellX := sceneproctex.ClampInt(int(px), 0, resX-2)
			cellZ := sceneproctex.ClampInt(int(pz), 0, resZ-2)
			u := px - float64(cellX)
			v := pz - float64(cellZ)

			height, gx, gz := sampleHeightAndGrad(px, pz)
			if track != nil {
				track.splat(track.flow, resX, cellX, cellZ, u, v, water)
			}

			dirX = dirX*inertia - gx*(1.0-inertia)
			dirZ = dirZ*inertia - gz*(1.0-inertia)
			dLen := math.Sqrt(dirX*dirX + dirZ*dirZ)
			if dLen < 1e-12 {
				ang := nextFloat() * 2.0 * math.Pi
				dirX = math.Cos(ang)
				dirZ = math.Sin(ang)
			} else {
				dirX /= dLen
				dirZ /= dLen
			}

			newX := px + dirX
			newZ := pz + dirZ
			if newX < 0 || newX >= maxX || newZ < 0 || newZ >= maxZ {
				break
			}

			newHeight, _, _ := sampleHeightAndGrad(newX, newZ)
			deltaH := newHeight - height
			capacity := math.Max(-deltaH*speed*water*sedimentCapacityFactor, minSedimentCapacity)

			if sediment > capacity || deltaH > 0 {
				var deposit float64
				if deltaH > 0 {
					deposit = math.Min(deltaH, sediment)
				} else {
					deposit = (sediment - capacity) * depositSpeed
				}
				sediment -= deposit
				if track != nil {
					track.splat(track.deposit, resX, cellX, cellZ, u, v, deposit)
				}
				idx00 := cellZ*resX + cellX
				hf[idx00] += deposit * (1 - u) * (1 - v)
				hf[idx00+1] += deposit * u * (1 - v)
				hf[idx00+resX] += deposit * (1 - u) * v
				hf[idx00+resX+1] += deposit * u * v
			} else {
				erodeAmt := math.Min((capacity-sediment)*erodeSpeed, -deltaH)
				// Re-normalize brush weights for cells inside the heightfield bounds.
				wSum := 0.0
				for _, b := range brush {
					bx := cellX + b.dx
					bz := cellZ + b.dz
					if bx >= 0 && bx < resX && bz >= 0 && bz < resZ {
						wSum += b.weight
					}
				}
				if wSum > 0 {
					invW := 1.0 / wSum
					for _, b := range brush {
						bx := cellX + b.dx
						bz := cellZ + b.dz
						if bx < 0 || bx >= resX || bz < 0 || bz >= resZ {
							continue
						}
						idx := bz*resX + bx
						delta := erodeAmt * b.weight * invW
						if delta > hf[idx] {
							delta = hf[idx]
						}
						hf[idx] -= delta
						sediment += delta
						if track != nil {
							track.wear[idx] += delta
						}
					}
				}
			}

			speed = math.Sqrt(math.Max(speed*speed+deltaH*gravity, 0.01))
			water *= (1.0 - evaporateSpeed)
			px, pz = newX, newZ
			if water < 0.01 {
				break
			}
		}
	}

	for i, h := range hf {
		hf[i] = scenesculpt.ClampF64(h, 0, 1)
	}
}

// --- Normals, Splatmap Weights & Images ---

func computeTerrainNormals(hf []float64, resX, resZ int, sizeX, sizeZ, height float64) [][3]float64 {
	stepX := sizeX / float64(resX-1)
	stepZ := sizeZ / float64(resZ-1)
	normals := make([][3]float64, resX*resZ)
	at := func(ix, iz int) float64 {
		return hf[iz*resX+ix] * height
	}
	for iz := range resZ {
		z0 := max(iz-1, 0)
		z1 := min(iz+1, resZ-1)
		dz := float64(z1-z0) * stepZ
		for ix := range resX {
			x0 := max(ix-1, 0)
			x1 := min(ix+1, resX-1)
			dx := float64(x1-x0) * stepX

			dhdx := (at(x1, iz) - at(x0, iz)) / dx
			dhdz := (at(ix, z1) - at(ix, z0)) / dz
			n := scenesculpt.Unit3([3]float64{-dhdx, 1.0, -dhdz})
			if scenecore3.Dot3(n, n) < 1e-12 {
				n = [3]float64{0, 1, 0}
			}
			normals[iz*resX+ix] = n
		}
	}
	return normals
}

// computeTerrainSplatWeights computes normalized 4-channel biome weights per grid vertex:
// R = flat grass, G = steep rock/cliffs, B = low sand/beach, A = high snow/peaks.
// Every weight vector sums to 1.0.
func computeTerrainSplatWeights(hf []float64, normals [][3]float64, resX, resZ int, seed uint64) [][4]float64 {
	weights := make([][4]float64, resX*resZ)
	for iz := range resZ {
		vz := float64(iz) / float64(resZ-1)
		for ix := range resX {
			ux := float64(ix) / float64(resX-1)
			idx := iz*resX + ix
			h := hf[idx]
			ny := scenesculpt.ClampF64(normals[idx][1], 0, 1)
			slope := 1.0 - ny

			// Subtle deterministic biome breakup noise so transitions look organic.
			jitter := (terrainFBM2(ux*6.0, vz*6.0, 3, 2.0, 0.5, seed) - 0.5) * 0.08

			// Steep cliffs become rock (G).
			rock := sceneproctex.Smoothstep(0.18, 0.48, slope+jitter*0.6)
			// High altitude peaks become snow (A), modulated so vertical cliffs stay rocky.
			snowAlt := sceneproctex.Smoothstep(0.68, 0.86, h+jitter)
			snow := snowAlt * sceneproctex.Smoothstep(0.35, 0.65, ny)
			// Low beaches and alluvial valley floors become sand (B) on gentler slopes.
			sandAlt := 1.0 - sceneproctex.Smoothstep(0.08, 0.28, h+jitter*0.8)
			sand := sandAlt * sceneproctex.Smoothstep(0.35, 0.65, ny)

			// Combine into exclusive normalized weights: rock > snow > sand > grass.
			wRock := rock
			rem := 1.0 - wRock
			wSnow := snow * rem
			rem -= wSnow
			wSand := sand * rem
			wGrass := math.Max(0, rem-wSand)

			sum := wGrass + wRock + wSand + wSnow
			if sum <= 1e-12 {
				weights[idx] = [4]float64{1, 0, 0, 0}
			} else {
				inv := 1.0 / sum
				weights[idx] = [4]float64{wGrass * inv, wRock * inv, wSand * inv, wSnow * inv}
			}
		}
	}
	return weights
}

// buildTerrainSplatmapImage quantizes normalized 4-channel weights into a non-premultiplied
// RGBA PNG (image.NRGBA) whose four bytes sum to exactly 255 at every pixel.
func buildTerrainSplatmapImage(weights [][4]float64, resX, resZ int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, resX, resZ))
	for iz := range resZ {
		for ix := range resX {
			w := weights[iz*resX+ix]
			var q [4]int
			var frac [4]float64
			sum := 0
			for c := range 4 {
				scaled := scenesculpt.ClampF64(w[c], 0, 1) * 255.0
				fl := int(math.Floor(scaled))
				q[c] = fl
				frac[c] = scaled - float64(fl)
				sum += fl
			}
			// Largest-remainder rounding so R+G+B+A == 255 deterministically.
			for sum < 255 {
				best := 0
				for c := 1; c < 4; c++ {
					if frac[c] > frac[best] {
						best = c
					}
				}
				q[best]++
				frac[best] = -1
				sum++
			}
			for sum > 255 {
				best := 0
				for c := 1; c < 4; c++ {
					if q[c] > q[best] {
						best = c
					}
				}
				q[best]--
				sum--
			}
			img.SetNRGBA(ix, iz, color.NRGBA{
				R: uint8(q[0]),
				G: uint8(q[1]),
				B: uint8(q[2]),
				A: uint8(q[3]),
			})
		}
	}
	return img
}

func buildTerrainHeight16Image(hf []float64, resX, resZ int) *image.Gray16 {
	img := image.NewGray16(image.Rect(0, 0, resX, resZ))
	for iz := range resZ {
		for ix := range resX {
			v := uint16(math.Round(scenesculpt.ClampF64(hf[iz*resX+ix], 0, 1) * 65535.0))
			img.SetGray16(ix, iz, color.Gray16{Y: v})
		}
	}
	return img
}

// --- Mesh & glTF Scene Construction ---

// TerrainSplatAttribute names the glTF vertex attribute (FLOAT VEC4) that carries a terrain mesh's per-vertex splat weights in splatmap channel order (grass, rock, sand, snow), summing to 1. The weights stay out of COLOR_0 because glTF multiplies COLOR_0 into the base colour, so every viewer would draw them as colours; COLOR_0 carries terrainPreviewColor instead.
const TerrainSplatAttribute = "_SPLAT"

// terrainLayerPreviewColors are the linear-light preview albedos of the grass, rock, sand and snow layers.
var terrainLayerPreviewColors = [4]math3d.Vec4{
	{X: 0.107, Y: 0.196, Z: 0.040, W: 1},
	{X: 0.171, Y: 0.147, Z: 0.127, W: 1},
	{X: 0.539, Y: 0.448, Z: 0.214, W: 1},
	{X: 0.850, Y: 0.870, Z: 0.910, W: 1},
}

// terrainPreviewColor blends the layer preview albedos by the splat weights w, so a terrain .glb looks like terrain in any glTF viewer before an engine applies its own layer materials.
func TerrainPreviewColor(w math3d.Vec4) math3d.Vec4 {
	ws := [4]float32{w.X, w.Y, w.Z, w.W}
	out := math3d.Vec4{W: 1}
	for i, c := range terrainLayerPreviewColors {
		out.X += ws[i] * c.X
		out.Y += ws[i] * c.Y
		out.Z += ws[i] * c.Z
	}
	return out
}

// terrainSplatVertexData returns the preview vertex colours for COLOR_0 and the TerrainSplatAttribute custom attributes carrying the splat weights themselves.
func terrainSplatVertexData(weights []math3d.Vec4) ([]math3d.Vec4, map[string]render3d.VertexAttribute) {
	colors := make([]math3d.Vec4, len(weights))
	data := make([]float32, 0, 4*len(weights))
	for i, w := range weights {
		colors[i] = TerrainPreviewColor(w)
		data = append(data, w.X, w.Y, w.Z, w.W)
	}
	return colors, scenecore1.WithCustomAttribute(nil, TerrainSplatAttribute, 4, data)
}

func buildTerrainMeshScene(opts TerrainOptions, hf []float64, normals [][3]float64, weights [][4]float64) (*sceneclothedit1.Scene, int, int, bool, error) {
	resX, resZ := opts.ResX, opts.ResZ
	topVerts := resX * resZ
	topTris := (resX - 1) * (resZ - 1) * 2

	skirtVerts := 0
	skirtTris := 0
	if opts.SkirtDepth > 0 {
		skirtVerts = 4 * (resX + resZ)
		skirtTris = 4 * ((resX - 1) + (resZ - 1))
	}

	positions := make([]math3d.Vec3, 0, topVerts+skirtVerts)
	meshNormals := make([]math3d.Vec3, 0, topVerts+skirtVerts)
	uvs := make([]math3d.Vec2, 0, topVerts+skirtVerts)
	vcolors := make([]math3d.Vec4, 0, topVerts+skirtVerts)
	indices := make([]uint32, 0, (topTris+skirtTris)*3)

	var biome []math3d.Vec4
	if opts.VertexColors == TerrainVertexColorsBiome {
		biome = terrainBiomeColors(hf, normals, opts.Height)
	}

	posAt := func(ix, iz int) math3d.Vec3 {
		return terrainVertex(opts, hf, ix, iz)
	}
	uvAt := func(ix, iz int) math3d.Vec2 {
		u := float64(ix) / float64(resX-1) * opts.UVScale
		v := float64(iz) / float64(resZ-1) * opts.UVScale
		return math3d.Vec2{X: float32(u), Y: float32(v)}
	}
	colAt := func(ix, iz int) math3d.Vec4 {
		w := weights[iz*resX+ix]
		return math3d.Vec4{X: float32(w[0]), Y: float32(w[1]), Z: float32(w[2]), W: float32(w[3])}
	}

	// Top heightfield surface vertices.
	for iz := range resZ {
		for ix := range resX {
			positions = append(positions, posAt(ix, iz))
			n := normals[iz*resX+ix]
			meshNormals = append(meshNormals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
			uvs = append(uvs, uvAt(ix, iz))
			vcolors = append(vcolors, colAt(ix, iz))
		}
	}

	// Top surface triangles (CCW upward-facing +Y).
	chunk := opts.isChunk()
	for iz := range resZ - 1 {
		row0 := uint32(iz * resX)
		row1 := uint32((iz + 1) * resX)
		for ix := range resX - 1 {
			v00 := row0 + uint32(ix)
			v10 := v00 + 1
			v01 := row1 + uint32(ix)
			v11 := v01 + 1
			if chunk {
				indices = append(indices, v00, v01, v10, v10, v01, v11)
			} else {
				indices = append(indices, v00, v01, v11, v00, v11, v10)
			}
		}
	}

	// Optional vertical border skirt walls so adjacent terrain chunks never show cracks.
	if opts.SkirtDepth > 0 {
		depth := float32(opts.SkirtDepth)
		addSkirtStrip := func(n int, gridCoord func(i int) (int, int), outNorm math3d.Vec3, flipWinding bool) {
			base := uint32(len(positions))
			for i := range n {
				ix, iz := gridCoord(i)
				pTop := posAt(ix, iz)
				pBot := math3d.Vec3{X: pTop.X, Y: pTop.Y - depth, Z: pTop.Z}
				uv := uvAt(ix, iz)
				uvBot := uv
				if opts.SkirtFlat {
					pBot.Y = -depth
					uvBot.Y -= float32((float64(pTop.Y) + opts.SkirtDepth) / opts.Height)
				}
				col := colAt(ix, iz)
				positions = append(positions, pTop, pBot)
				meshNormals = append(meshNormals, outNorm, outNorm)
				uvs = append(uvs, uv, uvBot)
				vcolors = append(vcolors, col, col)
				if biome != nil {
					rock := terrainBiomeSkirt
					biome = append(biome, biome[iz*resX+ix], math3d.Vec4{X: rock.X, Y: rock.Y, Z: rock.Z, W: 1})
				}
			}
			for i := range n - 1 {
				t0 := base + uint32(2*i)
				b0 := t0 + 1
				t1 := base + uint32(2*(i+1))
				b1 := t1 + 1
				switch {
				case opts.SkirtFlat && flipWinding:
					indices = append(indices, t0, b0, t1, t1, b0, b1)
				case opts.SkirtFlat:
					indices = append(indices, t0, t1, b0, t1, b1, b0)
				case flipWinding:
					indices = append(indices, t0, b0, b1, t0, b1, t1)
				default:
					indices = append(indices, t0, t1, b1, t0, b1, b0)
				}
			}
		}

		// North edge (iz = 0, outward -Z): (t0, t1, b1), (t0, b1, b0)
		addSkirtStrip(resX, func(i int) (int, int) { return i, 0 }, math3d.Vec3{Z: -1}, false)
		// South edge (iz = resZ-1, outward +Z): (t0, b0, b1), (t0, b1, t1)
		addSkirtStrip(resX, func(i int) (int, int) { return i, resZ - 1 }, math3d.Vec3{Z: 1}, true)
		// West edge (ix = 0, outward -X): (t0, b0, b1), (t0, b1, t1)
		addSkirtStrip(resZ, func(i int) (int, int) { return 0, i }, math3d.Vec3{X: -1}, true)
		// East edge (ix = resX-1, outward +X): (t0, t1, b1), (t0, b1, b0)
		addSkirtStrip(resZ, func(i int) (int, int) { return resX - 1, i }, math3d.Vec3{X: 1}, false)
	}

	vcolors, splat := terrainSplatVertexData(vcolors)
	switch opts.VertexColors {
	case TerrainVertexColorsBiome:
		vcolors = biome
	case TerrainVertexColorsNone:
		vcolors = nil
	}
	mesh := render3d.Mesh{
		Positions:    positions,
		Normals:      meshNormals,
		UVs:          uvs,
		Indices:      indices,
		LinearColors: vcolors,
		Custom:       splat,
	}
	if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
		return nil, 0, 0, false, fmt.Errorf("terrain: tangents: %w", err)
	}

	mat := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness: float32(opts.Roughness),
		Metallic:  0,
	}

	nodeName := opts.Name
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, 0, 0, false, err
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
		Path:          nodeName + ".terrain.glb",
		Built:         built,
		MaterialNames: map[uint32]string{1: nodeName + "_mat"},
	}
	if len(mesh.Positions) == 0 {
		return nil, 0, 0, false, errors.New("terrain: generated empty mesh")
	}
	return sc, len(mesh.Positions), len(mesh.Indices) / 3, len(mesh.Tangents) == len(mesh.Positions), nil
}
