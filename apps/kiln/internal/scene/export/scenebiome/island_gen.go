package scenebiome

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// IslandPreset identifies a built-in procedural island or archipelago preset.
type IslandPreset string

const (
	IslandPresetTropical  IslandPreset = "tropical"
	IslandPresetVolcanic  IslandPreset = "volcanic"
	IslandPresetNordic    IslandPreset = "nordic"
	IslandPresetAtoll     IslandPreset = "atoll"
	IslandPresetRockyCrag IslandPreset = "rocky-crag"
)

// Island generator defaults and limits.
const (
	DefaultIslandType       = IslandPresetTropical
	DefaultIslandRadius     = 45.0
	MinIslandRadius         = 8.0
	MaxIslandRadius         = 500.0
	DefaultIslandHeight     = 16.0
	MinIslandHeight         = 1.0
	MaxIslandHeight         = 200.0
	DefaultIslandResolution = 64
	MinIslandResolution     = 16
	MaxIslandResolution     = 160
	DefaultIslandIslets     = 2
	MaxIslandIslets         = 8
	DefaultIslandFoliage    = 0.5
	DefaultIslandSeed       = int64(1)

	islandExtentScale = 3.2
	islandMaxProps    = 240
)

var islandPresetList = []IslandPreset{
	IslandPresetTropical,
	IslandPresetVolcanic,
	IslandPresetNordic,
	IslandPresetAtoll,
	IslandPresetRockyCrag,
}

// IslandPresets returns the canonical ordered list of built-in island preset names.
func IslandPresets() []string {
	out := make([]string, len(islandPresetList))
	for i, p := range islandPresetList {
		out[i] = string(p)
	}
	return out
}

// ParseIslandPreset validates and normalizes an island preset name.
func ParseIslandPreset(name string) (IslandPreset, error) {
	p := IslandPreset(strings.ToLower(strings.TrimSpace(name)))
	if slices.Contains(islandPresetList, p) {
		return p, nil
	}
	return "", fmt.Errorf("unknown island preset %q (valid: %s)", name, strings.Join(IslandPresets(), ", "))
}

// IslandOptions configures procedural coastal island and archipelago generation.
type IslandOptions struct {
	Name           string       // base name for mesh nodes (default "island")
	Type           IslandPreset // tropical|volcanic|nordic|atoll|rocky-crag (default tropical)
	Radius         float64      // main island radius in metres (default 45.0)
	Height         float64      // target peak elevation in metres (default 16.0)
	Resolution     int          // heightfield grid cells per axis, clamped 16..160 (default 64)
	Islets         *int         // satellite islet count around the main island (nil = 2, range 0..8)
	Foliage        *float64     // dry-land foliage/rock scatter density in [0, 1] (nil = 0.5)
	Seed           int64        // deterministic RNG seed
	WantScene      bool         // also generate prop GLB assets and a validated NSGo Game v4 SceneDoc
	IslandModelRef string       // model path referenced by the island object in SceneDoc (default "island.glb")
	PropPrefix     string       // what the prop GLB file names start with, before _tree_0.glb and so on (default "island")
}

// IslandStats summarizes a generated island mesh and optional scene placements.
type IslandStats struct {
	Type       string         `json:"type"`
	Vertices   int            `json:"vertices"`
	Triangles  int            `json:"triangles"`
	Materials  int            `json:"materials"`
	Radius     float64        `json:"radius"`
	PeakHeight float64        `json:"peak_height"`
	Islets     int            `json:"islets"`
	PropCount  int            `json:"prop_count"`
	Bounds     scenecore4.Box `json:"bounds"`
	Seed       int64          `json:"seed"`
}

// IslandPlacement records a deterministic dry-land prop instance on the island.
type IslandPlacement struct {
	ID       string     `json:"id"`
	Category string     `json:"category"` // tree|rock|grass
	Model    string     `json:"model"`
	Position [3]float64 `json:"position"`
	Rotation [3]float64 `json:"rotation"`
	Scale    float64    `json:"scale"`
	SlopeDeg float64    `json:"slopeDeg"`
}

// IslandPropAsset holds a generated GLB-ready companion foliage/rock prop for -scene output.
type IslandPropAsset struct {
	Name      string
	Category  string
	Scene     *sceneclothedit1.Scene
	Vertices  int
	Triangles int
}

// IslandResult holds the built island+ocean scene, heightfield, stats, and optional companion scene.
type IslandResult struct {
	Scene      *sceneclothedit1.Scene
	Stats      IslandStats
	Resolution int
	Extent     float64
	Heights    []float64 // world-space Y elevation in metres, row-major (iz*(Resolution+1) + ix)
	Placements []IslandPlacement
	PropAssets []IslandPropAsset
	SceneDoc   *sceneformat.SceneDoc
	SceneYAML  []byte
}

// SampleHeight returns the elevation in metres, the unit normal and the slope in degrees of the island's surface at world coordinates (x, z), on the triangle of islandBuildTerrainMesh that lies there, so that what is placed at it stands on the mesh.
func (r *IslandResult) SampleHeight(x, z float64) (float64, [3]float64, float64) {
	if r == nil || r.Resolution < 1 || len(r.Heights) != (r.Resolution+1)*(r.Resolution+1) || r.Extent <= 0 {
		return 0, [3]float64{0, 1, 0}, 0
	}
	res := r.Resolution
	stride := res + 1
	half := r.Extent * 0.5
	u := scenesculpt.ClampF64((x+half)/r.Extent, 0, 1)
	v := scenesculpt.ClampF64((z+half)/r.Extent, 0, 1)
	gx := u * float64(res)
	gz := v * float64(res)

	x0 := int(math.Floor(gx))
	z0 := int(math.Floor(gz))
	if x0 >= res {
		x0 = res - 1
	}
	if z0 >= res {
		z0 = res - 1
	}
	x1 := x0 + 1
	z1 := z0 + 1
	fx := gx - float64(x0)
	fz := gz - float64(z0)

	h00 := r.Heights[z0*stride+x0]
	h10 := r.Heights[z0*stride+x1]
	h01 := r.Heights[z1*stride+x0]
	h11 := r.Heights[z1*stride+x1]

	// The two triangles of a cell meet along its diagonal from h00 to h11.
	alongX, alongZ := h10-h00, h11-h10
	if fz > fx {
		alongX, alongZ = h11-h01, h01-h00
	}
	y := h00 + alongX*fx + alongZ*fz

	step := r.Extent / float64(res)
	dhdx, dhdz := alongX/step, alongZ/step
	nx, ny, nz := islandNormalize3(-dhdx, 1.0, -dhdz)
	slopeDeg := math.Acos(scenesculpt.ClampF64(ny, -1, 1)) * 180.0 / math.Pi
	return y, [3]float64{nx, ny, nz}, slopeDeg
}

type islandNormalizedOptions struct {
	name           string
	preset         IslandPreset
	radius         float64
	height         float64
	resolution     int
	islets         int
	foliage        float64
	seed           int64
	wantScene      bool
	islandModelRef string
	propPrefix     string
}

type islandSatellite struct {
	cx, cz float64
	radius float64
	height float64
	phase  float64
}

type islandPresetProfile struct {
	seabedDepth    float64
	oceanColor     math3d.Vec4
	oceanRoughness float32
	waveAmp        float64
	waveFreq       float64
	terrainRough   float32
	moodPreset     string
	moodOpts       scenelighting.MoodOptions
	treeVariants   []islandTreeSpec
	rockVariants   []islandRockSpec
	grassVariants  []islandGrassSpec
	treeBaseCount  int
	rockBaseCount  int
	grassBaseCount int
	treeMinY       float64
	treeMaxFrac    float64
	treeMaxSlope   float64
	rockMinY       float64
	rockMaxSlope   float64
	grassMinY      float64
	grassMaxFrac   float64
	grassMaxSlope  float64
}

type islandTreeSpec struct {
	filename string
	spec     scenevfx.TreeSpec
}

type islandRockSpec struct {
	filename string
	spec     sceneperf.RockSpec
}

type islandGrassSpec struct {
	filename string
	spec     scenevfx.GrassSpec
}

// namePropsAfter makes the names of the prop files start with prefix instead of "island".
func (p *islandPresetProfile) namePropsAfter(prefix string) {
	rename := func(name *string) { *name = prefix + strings.TrimPrefix(*name, "island") }
	for i := range p.treeVariants {
		rename(&p.treeVariants[i].filename)
	}
	for i := range p.rockVariants {
		rename(&p.rockVariants[i].filename)
	}
	for i := range p.grassVariants {
		rename(&p.grassVariants[i].filename)
	}
}

// BuildIsland generates a deterministic procedural coastal island or archipelago
// with a sculpted heightfield terrain mesh, PBR ocean plane at y=0, optional glowing
// volcanic caldera floor, dry-land prop placements, and optional NSGo Game v4 scene.
func BuildIsland(opts IslandOptions) (*IslandResult, error) {
	norm, err := islandNormalizeOptions(opts)
	if err != nil {
		return nil, err
	}

	profile := islandProfileFor(norm.preset)
	profile.namePropsAfter(norm.propPrefix)
	extent := norm.radius * islandExtentScale
	res := norm.resolution
	stride := res + 1

	rng := islandNewRNG(norm.seed ^ 0x49736c616e64476e) // "IslandGn"
	channelAngle := rng.Float64() * 2.0 * math.Pi
	islets := islandGenerateSatellites(norm, channelAngle, rng)

	heights := make([]float64, stride*stride)
	islandBuildHeightfield(norm, profile, extent, channelAngle, islets, heights)
	normals := islandComputeNormals(heights, res, extent)
	vcolors := islandComputeVertexColors(norm, heights, normals, res, extent)

	terrainMesh, err := islandBuildTerrainMesh(heights, normals, vcolors, res, extent)
	if err != nil {
		return nil, err
	}

	oceanRes := sceneproctex.ClampInt(res/2, 24, 96)
	oceanMesh, err := islandBuildOceanMesh(norm, profile, oceanRes, extent)
	if err != nil {
		return nil, err
	}

	// Build combined glTF-ready Scene with terrain, ocean, and optional volcanic caldera lava.
	root := scene3d.NewNode("main")
	objects := map[string]*scene3d.Node{}
	drawables := make([]*scenemodel.Drawable, 0, 3)
	matNames := map[uint32]string{}
	nextMeshID := uint32(1)
	nextMatID := uint32(1)

	totalVerts := 0
	totalTris := 0

	addPartNode := func(nodeName, matName string, mesh render3d.Mesh, vc []math3d.Vec4, mat scenemodel.Material) error {
		node := scene3d.NewNode(nodeName)
		if err := root.AddChild(node); err != nil {
			return err
		}
		objects[nodeName] = node
		meshID := nextMeshID
		nextMeshID++
		matID := nextMatID
		nextMatID++
		matNames[matID] = matName
		mat.Name = matName
		part := scenemodel.Part{
			Mesh:         mesh,
			MeshID:       meshID,
			MaterialID:   matID,
			Material:     mat,
			VertexColors: vc,
		}
		drawables = append(drawables, &scenemodel.Drawable{
			Node:   node,
			Object: nodeName,
			Parts:  []scenemodel.Part{part},
		})
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		return nil
	}

	terrainMat := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness: profile.terrainRough,
		Metallic:  0,
	}
	if err := addPartNode("island_terrain", "island_terrain", terrainMesh, vcolors, terrainMat); err != nil {
		return nil, err
	}

	oceanMat := scenemodel.Material{
		BaseColor: profile.oceanColor,
		Roughness: profile.oceanRoughness,
		Metallic:  0.04,
	}
	if err := addPartNode("island_ocean", "island_ocean", oceanMesh, nil, oceanMat); err != nil {
		return nil, err
	}

	if norm.preset == IslandPresetVolcanic {
		centerH := heights[(res/2)*stride+(res/2)]
		lavaY := math.Max(centerH+0.12, 0.35)
		lavaRadius := norm.radius * 0.145
		lavaMesh, err := islandBuildCalderaLavaMesh(lavaRadius, lavaY, 24)
		if err != nil {
			return nil, err
		}
		lavaMat := scenemodel.Material{
			BaseColor: math3d.Vec4{X: 0.92, Y: 0.24, Z: 0.04, W: 1.0},
			Emissive:  math3d.Vec3{X: 1.85, Y: 0.45, Z: 0.08},
			Roughness: 0.38,
			Metallic:  0.0,
		}
		if err := addPartNode("island_caldera_lava", "island_caldera_lava", lavaMesh, nil, lavaMat); err != nil {
			return nil, err
		}
	}

	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   objects,
		Drawables: drawables,
		Meshes:    int(nextMeshID - 1),
		Materials: int(nextMatID - 1),
	}
	sc := &sceneclothedit1.Scene{
		Path:          norm.name + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}

	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, h := range heights {
		if h < minY {
			minY = h
		}
		if h > maxY {
			maxY = h
		}
	}
	if maxY < 0 {
		maxY = 0
	}
	half := extent * 0.5

	resObj := &IslandResult{
		Scene:      sc,
		Resolution: res,
		Extent:     extent,
		Heights:    heights,
	}

	// Scatter deterministic dry-land prop placements according to foliage density.
	propRNG := islandNewRNG(norm.seed ^ 0x50726f7053636174) // "PropScat"
	placements := islandScatterProps(norm, profile, resObj, maxY, propRNG)
	resObj.Placements = placements

	if norm.wantScene {
		propAssets, err := islandBuildPropAssets(norm, profile)
		if err != nil {
			return nil, err
		}
		resObj.PropAssets = propAssets

		doc := islandBuildSceneDoc(norm, profile, resObj, maxY, placements)
		if _, err := scenelighting.ApplyMood(doc, profile.moodPreset, profile.moodOpts); err != nil {
			return nil, fmt.Errorf("island: apply mood %q: %w", profile.moodPreset, err)
		}
		if err := sceneformat.Validate(doc); err != nil {
			return nil, fmt.Errorf("island: validate scene: %w", err)
		}
		yamlBytes, err := sceneformat.Encode(doc)
		if err != nil {
			return nil, fmt.Errorf("island: encode scene: %w", err)
		}
		resObj.SceneDoc = doc
		resObj.SceneYAML = yamlBytes
	}

	resObj.Stats = IslandStats{
		Type:       string(norm.preset),
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Materials:  built.Materials,
		Radius:     scenescatter.Round6(norm.radius),
		PeakHeight: scenescatter.Round6(maxY),
		Islets:     norm.islets,
		PropCount:  len(placements),
		Bounds: scenecore4.Box{
			Min: [3]float64{scenescatter.Round6(-half), scenescatter.Round6(minY), scenescatter.Round6(-half)},
			Max: [3]float64{scenescatter.Round6(half), scenescatter.Round6(maxY), scenescatter.Round6(half)},
		},
		Seed: norm.seed,
	}
	return resObj, nil
}

func islandNormalizeOptions(opts IslandOptions) (islandNormalizedOptions, error) {
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = "island"
	}

	preset := opts.Type
	if preset == "" {
		preset = DefaultIslandType
	}
	parsed, err := ParseIslandPreset(string(preset))
	if err != nil {
		return islandNormalizedOptions{}, fmt.Errorf("island: %w", err)
	}

	radius := opts.Radius
	if radius == 0 {
		radius = DefaultIslandRadius
	}
	if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < MinIslandRadius || radius > MaxIslandRadius {
		return islandNormalizedOptions{}, fmt.Errorf("island: radius must be within %.0f..%.0f metres, got %v", MinIslandRadius, MaxIslandRadius, opts.Radius)
	}

	height := opts.Height
	if height == 0 {
		height = DefaultIslandHeight
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < MinIslandHeight || height > MaxIslandHeight {
		return islandNormalizedOptions{}, fmt.Errorf("island: height must be within %.0f..%.0f metres, got %v", MinIslandHeight, MaxIslandHeight, opts.Height)
	}

	resolution := opts.Resolution
	if resolution == 0 {
		resolution = DefaultIslandResolution
	}
	if resolution < 0 {
		return islandNormalizedOptions{}, fmt.Errorf("island: resolution must be positive, got %d", resolution)
	}
	resolution = sceneproctex.ClampInt(resolution, MinIslandResolution, MaxIslandResolution)

	islets := DefaultIslandIslets
	if opts.Islets != nil {
		islets = *opts.Islets
	}
	if islets < 0 || islets > MaxIslandIslets {
		return islandNormalizedOptions{}, fmt.Errorf("island: islets must be within 0..%d, got %d", MaxIslandIslets, islets)
	}

	foliage := DefaultIslandFoliage
	if opts.Foliage != nil {
		foliage = *opts.Foliage
	}
	if math.IsNaN(foliage) || math.IsInf(foliage, 0) || foliage < 0 || foliage > 1 {
		return islandNormalizedOptions{}, fmt.Errorf("island: foliage must be within 0..1, got %v", foliage)
	}

	modelRef := strings.TrimSpace(opts.IslandModelRef)
	if modelRef == "" {
		modelRef = "island.glb"
	}
	propPrefix := strings.TrimSpace(opts.PropPrefix)
	if propPrefix == "" {
		propPrefix = "island"
	}

	return islandNormalizedOptions{
		name:           name,
		preset:         parsed,
		radius:         radius,
		height:         height,
		resolution:     resolution,
		islets:         islets,
		foliage:        foliage,
		seed:           opts.Seed,
		wantScene:      opts.WantScene,
		islandModelRef: modelRef,
		propPrefix:     propPrefix,
	}, nil
}

func islandProfileFor(preset IslandPreset) islandPresetProfile {
	flatTrue := true
	strataHigh := 0.82

	switch preset {
	case IslandPresetVolcanic:
		return islandPresetProfile{
			seabedDepth:    -5.8,
			oceanColor:     math3d.Vec4{X: 0.05, Y: 0.14, Z: 0.24, W: 0.90},
			oceanRoughness: 0.11,
			waveAmp:        0.10,
			waveFreq:       0.14,
			terrainRough:   0.94,
			moodPreset:     "sunset",
			moodOpts:       scenelighting.MoodOptions{Intensity: 0.95, Fog: 1.05},
			treeVariants: []islandTreeSpec{
				{filename: "island_tree_0.glb", spec: scenevfx.TreeSpec{Preset: scenevfx.TreePresetDead, Height: 3.8, BarkColor: "#3a3532"}},
				{filename: "island_tree_1.glb", spec: scenevfx.TreeSpec{Preset: scenevfx.TreePresetBush, Height: 1.1, BarkColor: "#3e3730", LeafColor: "#4f5432"}},
			},
			rockVariants: []islandRockSpec{
				{filename: "island_rock_0.glb", spec: sceneperf.RockSpec{Preset: sceneperf.RockPresetCliff, Strata: &strataHigh, FlatBottom: &flatTrue, Color: "#2b2a2e"}},
				{filename: "island_rock_1.glb", spec: sceneperf.RockSpec{Preset: sceneperf.RockPresetBoulder, FlatBottom: &flatTrue, Color: "#353338"}},
			},
			grassVariants: []islandGrassSpec{
				{filename: "island_grass_0.glb", spec: scenevfx.GrassSpec{Preset: scenevfx.GrassPresetTuft, Height: 0.30, Color: "#5e5739"}},
			},
			treeBaseCount:  10,
			rockBaseCount:  26,
			grassBaseCount: 16,
			treeMinY:       0.6,
			treeMaxFrac:    0.45,
			treeMaxSlope:   28,
			rockMinY:       0.3,
			rockMaxSlope:   48,
			grassMinY:      0.5,
			grassMaxFrac:   0.42,
			grassMaxSlope:  30,
		}

	case IslandPresetNordic:
		return islandPresetProfile{
			seabedDepth:    -6.2,
			oceanColor:     math3d.Vec4{X: 0.10, Y: 0.22, Z: 0.33, W: 0.88},
			oceanRoughness: 0.12,
			waveAmp:        0.12,
			waveFreq:       0.15,
			terrainRough:   0.90,
			moodPreset:     "snow",
			moodOpts:       scenelighting.MoodOptions{Intensity: 0.95, Fog: 0.90},
			treeVariants: []islandTreeSpec{
				{filename: "island_tree_0.glb", spec: scenevfx.TreeSpec{Preset: scenevfx.TreePresetPine, Height: 6.4, BarkColor: "#4c3b2e", LeafColor: "#244731"}},
				{filename: "island_tree_1.glb", spec: scenevfx.TreeSpec{Preset: scenevfx.TreePresetPine, Height: 4.8, BarkColor: "#46372b", LeafColor: "#2b5238"}},
			},
			rockVariants: []islandRockSpec{
				{filename: "island_rock_0.glb", spec: sceneperf.RockSpec{Preset: sceneperf.RockPresetBoulder, FlatBottom: &flatTrue, Color: "#5b626b"}},
				{filename: "island_rock_1.glb", spec: sceneperf.RockSpec{Preset: sceneperf.RockPresetCliff, FlatBottom: &flatTrue, Color: "#4f565f"}},
			},
			grassVariants: []islandGrassSpec{
				{filename: "island_grass_0.glb", spec: scenevfx.GrassSpec{Preset: scenevfx.GrassPresetMoss, Color: "#48613b"}},
				{filename: "island_grass_1.glb", spec: scenevfx.GrassSpec{Preset: scenevfx.GrassPresetTuft, Height: 0.34, Color: "#526944"}},
			},
			treeBaseCount:  28,
			rockBaseCount:  22,
			grassBaseCount: 30,
			treeMinY:       0.8,
			treeMaxFrac:    0.62,
			treeMaxSlope:   28,
			rockMinY:       0.3,
			rockMaxSlope:   46,
			grassMinY:      0.5,
			grassMaxFrac:   0.65,
			grassMaxSlope:  34,
		}

	case IslandPresetAtoll:
		return islandPresetProfile{
			seabedDepth:    -5.0,
			oceanColor:     math3d.Vec4{X: 0.11, Y: 0.56, Z: 0.68, W: 0.84},
			oceanRoughness: 0.06,
			waveAmp:        0.06,
			waveFreq:       0.12,
			terrainRough:   0.88,
			moodPreset:     "forest",
			moodOpts:       scenelighting.MoodOptions{Intensity: 1.20, Fog: 0.45},
			treeVariants: []islandTreeSpec{
				{filename: "island_tree_0.glb", spec: scenevfx.TreeSpec{Preset: scenevfx.TreePresetOak, Height: 5.2, BarkColor: "#755d42", LeafColor: "#3b8a36"}},
				{filename: "island_tree_1.glb", spec: scenevfx.TreeSpec{Preset: scenevfx.TreePresetBush, Height: 1.25, BarkColor: "#6d573d", LeafColor: "#4b963d"}},
			},
			rockVariants: []islandRockSpec{
				{filename: "island_rock_0.glb", spec: sceneperf.RockSpec{Preset: sceneperf.RockPresetPebble, FlatBottom: &flatTrue, Color: "#c9be9f"}},
				{filename: "island_rock_1.glb", spec: sceneperf.RockSpec{Preset: sceneperf.RockPresetBoulder, FlatBottom: &flatTrue, Color: "#a89f86"}},
			},
			grassVariants: []islandGrassSpec{
				{filename: "island_grass_0.glb", spec: scenevfx.GrassSpec{Preset: scenevfx.GrassPresetFern, Height: 0.52, Color: "#3d8c38"}},
				{filename: "island_grass_1.glb", spec: scenevfx.GrassSpec{Preset: scenevfx.GrassPresetTuft, Height: 0.35, Color: "#5c9a42"}},
			},
			treeBaseCount:  22,
			rockBaseCount:  14,
			grassBaseCount: 28,
			treeMinY:       0.6,
			treeMaxFrac:    0.96,
			treeMaxSlope:   26,
			rockMinY:       0.25,
			rockMaxSlope:   40,
			grassMinY:      0.4,
			grassMaxFrac:   0.95,
			grassMaxSlope:  32,
		}

	case IslandPresetRockyCrag:
		return islandPresetProfile{
			seabedDepth:    -6.4,
			oceanColor:     math3d.Vec4{X: 0.07, Y: 0.17, Z: 0.26, W: 0.90},
			oceanRoughness: 0.13,
			waveAmp:        0.14,
			waveFreq:       0.16,
			terrainRough:   0.93,
			moodPreset:     "sunset",
			moodOpts:       scenelighting.MoodOptions{Intensity: 0.90, Fog: 0.95},
			treeVariants: []islandTreeSpec{
				{filename: "island_tree_0.glb", spec: scenevfx.TreeSpec{Preset: scenevfx.TreePresetDead, Height: 3.4, BarkColor: "#5c5750"}},
				{filename: "island_tree_1.glb", spec: scenevfx.TreeSpec{Preset: scenevfx.TreePresetBush, Height: 1.0, BarkColor: "#544f46", LeafColor: "#4c633b"}},
			},
			rockVariants: []islandRockSpec{
				{filename: "island_rock_0.glb", spec: sceneperf.RockSpec{Preset: sceneperf.RockPresetCliff, Strata: &strataHigh, FlatBottom: &flatTrue, Color: "#52575e"}},
				{filename: "island_rock_1.glb", spec: sceneperf.RockSpec{Preset: sceneperf.RockPresetSlab, FlatBottom: &flatTrue, Color: "#63686f"}},
			},
			grassVariants: []islandGrassSpec{
				{filename: "island_grass_0.glb", spec: scenevfx.GrassSpec{Preset: scenevfx.GrassPresetTuft, Height: 0.32, Color: "#5a6e42"}},
				{filename: "island_grass_1.glb", spec: scenevfx.GrassSpec{Preset: scenevfx.GrassPresetMoss, Color: "#4b5f3d"}},
			},
			treeBaseCount:  8,
			rockBaseCount:  26,
			grassBaseCount: 20,
			treeMinY:       0.8,
			treeMaxFrac:    0.60,
			treeMaxSlope:   28,
			rockMinY:       0.3,
			rockMaxSlope:   50,
			grassMinY:      0.5,
			grassMaxFrac:   0.65,
			grassMaxSlope:  36,
		}

	default: // IslandPresetTropical
		return islandPresetProfile{
			seabedDepth:    -5.0,
			oceanColor:     math3d.Vec4{X: 0.10, Y: 0.52, Z: 0.66, W: 0.85},
			oceanRoughness: 0.07,
			waveAmp:        0.07,
			waveFreq:       0.12,
			terrainRough:   0.89,
			moodPreset:     "forest",
			moodOpts:       scenelighting.MoodOptions{Intensity: 1.18, Fog: 0.55},
			treeVariants: []islandTreeSpec{
				{filename: "island_tree_0.glb", spec: scenevfx.TreeSpec{Preset: scenevfx.TreePresetOak, Height: 5.8, BarkColor: "#6e553b", LeafColor: "#338030"}},
				{filename: "island_tree_1.glb", spec: scenevfx.TreeSpec{Preset: scenevfx.TreePresetBush, Height: 1.35, BarkColor: "#634c35", LeafColor: "#449139"}},
			},
			rockVariants: []islandRockSpec{
				{filename: "island_rock_0.glb", spec: sceneperf.RockSpec{Preset: sceneperf.RockPresetBoulder, FlatBottom: &flatTrue, Color: "#7c7a70"}},
				{filename: "island_rock_1.glb", spec: sceneperf.RockSpec{Preset: sceneperf.RockPresetPebble, FlatBottom: &flatTrue, Color: "#918c7d"}},
			},
			grassVariants: []islandGrassSpec{
				{filename: "island_grass_0.glb", spec: scenevfx.GrassSpec{Preset: scenevfx.GrassPresetFern, Height: 0.58, Color: "#358534"}},
				{filename: "island_grass_1.glb", spec: scenevfx.GrassSpec{Preset: scenevfx.GrassPresetTuft, Height: 0.38, Color: "#4c963c"}},
			},
			treeBaseCount:  30,
			rockBaseCount:  16,
			grassBaseCount: 38,
			treeMinY:       0.9,
			treeMaxFrac:    0.85,
			treeMaxSlope:   28,
			rockMinY:       0.25,
			rockMaxSlope:   44,
			grassMinY:      0.55,
			grassMaxFrac:   0.82,
			grassMaxSlope:  34,
		}
	}
}

func islandGenerateSatellites(norm islandNormalizedOptions, channelAngle float64, rng *islandRNG) []islandSatellite {
	if norm.islets <= 0 {
		return nil
	}
	out := make([]islandSatellite, 0, norm.islets)
	baseAngle := rng.Float64() * 2.0 * math.Pi
	for i := range norm.islets {
		ang := baseAngle + (float64(i)/float64(norm.islets))*2.0*math.Pi + (rng.Float64()-0.5)*0.45
		// Keep satellite islets away from an atoll's navigable lagoon channel.
		if norm.preset == IslandPresetAtoll {
			diff := islandAngleDiff(ang, channelAngle)
			if math.Abs(diff) < 0.48 {
				ang += 0.65
			}
		}
		distFrac := 1.06 + rng.Float64()*0.20
		radFrac := 0.17 + rng.Float64()*0.10
		hFrac := 0.28 + rng.Float64()*0.24
		if norm.preset == IslandPresetRockyCrag {
			distFrac = 0.96 + rng.Float64()*0.28
			radFrac = 0.18 + rng.Float64()*0.11
			hFrac = 0.42 + rng.Float64()*0.30
		}
		out = append(out, islandSatellite{
			cx:     math.Cos(ang) * norm.radius * distFrac,
			cz:     math.Sin(ang) * norm.radius * distFrac,
			radius: norm.radius * radFrac,
			height: norm.height * hFrac,
			phase:  rng.Float64() * 100.0,
		})
	}
	return out
}

func islandBuildHeightfield(
	norm islandNormalizedOptions,
	profile islandPresetProfile,
	extent float64,
	channelAngle float64,
	islets []islandSatellite,
	out []float64,
) {
	res := norm.resolution
	stride := res + 1
	half := extent * 0.5
	seedU := uint64(norm.seed) ^ 0x9e3779b97f4a7c15
	seabed := profile.seabedDepth

	for iz := range stride {
		v := float64(iz) / float64(res)
		z := (v - 0.5) * extent
		for ix := range stride {
			u := float64(ix) / float64(res)
			x := (u - 0.5) * extent

			h := islandEvalMainHeight(norm, seabed, channelAngle, seedU, x, z)

			// Blend satellite archipelago islets via smooth maximum.
			for k, sat := range islets {
				sh := islandEvalSatelliteHeight(norm.preset, sat, seabed, seedU+uint64(k+1)*0x517cc1b7, x, z)
				h = islandSmoothMax(h, sh, 0.85)
			}

			// Enforce smooth radial/border falloff strictly below sea level at the perimeter.
			edge := math.Max(math.Abs(x), math.Abs(z)) / half
			if edge > 0.82 {
				t := islandSmoothstep(0.82, 0.98, edge)
				h = h*(1.0-t) + seabed*t
			}

			out[iz*stride+ix] = h
		}
	}
}

func islandEvalMainHeight(
	norm islandNormalizedOptions,
	seabed float64,
	channelAngle float64,
	seed uint64,
	x, z float64,
) float64 {
	r := math.Hypot(x, z)
	ang := math.Atan2(z, x)
	invR := 1.0 / norm.radius
	nx := x * invR
	nz := z * invR

	switch norm.preset {
	case IslandPresetVolcanic:
		coastWarp := 0.92 + 0.12*islandFBM(math.Cos(ang)*1.3+2.1, math.Sin(ang)*1.3-1.7, 3, seed+11)
		d := r / (norm.radius * coastWarp)
		rimD := 0.24
		ridge := islandRidgedFBM(nx*2.6+3.1, nz*2.6-2.4, 5, seed+23)
		detail := islandFBM(nx*5.5-1.2, nz*5.5+4.3, 4, seed+37)

		if d < rimD {
			// Steep inner volcanic crater plunging down to a flat-ish caldera floor.
			t := d / rimD // 0 at center, 1 at rim
			craterBowl := math.Pow(t, 2.3)
			floorElev := norm.height * 0.24
			rimElev := norm.height * (0.94 + 0.12*ridge)
			return floorElev + (rimElev-floorElev)*craterBowl + detail*norm.height*0.03
		}

		// Steep basalt cone outer flank falling off below sea level.
		outerT := scenesculpt.ClampF64((d-rimD)/(0.86-rimD), 0, 1)
		cone := math.Pow(1.0-outerT, 1.55)
		flank := cone * norm.height * (0.94 + 0.18*ridge)
		flank += detail * norm.height * 0.06 * (1.0 - outerT*0.7)
		if d > 0.78 {
			seaT := islandSmoothstep(0.78, 1.12, d)
			return flank*(1.0-seaT) + seabed*seaT
		}
		return flank

	case IslandPresetNordic:
		// Carve 2 glacial fjord coves into the coastline.
		cove := 0.16*math.Sin(ang*2.0+0.8) + 0.10*math.Cos(ang*3.0-1.1)
		coastWarp := 0.90 + cove + 0.14*islandFBM(math.Cos(ang)*1.5+1.4, math.Sin(ang)*1.5+2.7, 3, seed+17)
		d := r / (norm.radius * coastWarp)
		// Steep cliff transition from sea to highland plateau/ridge.
		cliffMask := 1.0 - islandSmoothstep(0.58, 0.94, d)
		ridge := islandRidgedFBM(nx*2.3-2.5, nz*2.3+1.8, 5, seed+29)
		hills := islandFBM(nx*3.8+4.2, nz*3.8-3.1, 4, seed+43)
		// Elongated highland spine across the island.
		spine := math.Exp(-math.Pow((nz*0.85+nx*0.35)*1.5, 2.0))
		landH := cliffMask * norm.height * (0.36 + 0.34*spine + 0.32*ridge + 0.12*hills)
		// Subtle glacial cliff terraces.
		if landH > 1.2 {
			landH -= 0.14 * math.Sin(landH*0.9) * cliffMask
		}
		seaMask := islandSmoothstep(0.76, 1.10, d)
		return landH*(1.0-seaMask) + seabed*seaMask

	case IslandPresetAtoll:
		// Ring-shaped coral island with shallow turquoise central lagoon and navigable channel.
		ringWarp := 1.0 + 0.10*islandFBM(math.Cos(ang)*1.4-2.2, math.Sin(ang)*1.4+1.9, 3, seed+19)
		ringCenter := norm.radius * 0.60 * ringWarp
		ringHalfW := norm.radius * 0.19
		distFromRing := math.Abs(r - ringCenter)
		ringProfile := math.Exp(-math.Pow(distFromRing/ringHalfW, 2.1))

		dunes := 0.72 + 0.36*islandFBM(nx*3.4+1.1, nz*3.4-2.8, 4, seed+31)
		atollPeak := norm.height * 0.58
		ringH := ringProfile * atollPeak * dunes

		// Central lagoon floor: shallow turquoise basin strictly below y=0.
		lagoonMask := 1.0 - islandSmoothstep(ringCenter-ringHalfW*0.9, ringCenter+ringHalfW*0.15, r)
		lagoonFloor := -1.8 + 0.35*islandFBM(nx*4.0, nz*4.0, 3, seed+47)

		// Outer reef dropoff into deep ocean.
		outerMask := islandSmoothstep(ringCenter+ringHalfW*0.45, ringCenter+ringHalfW*1.95, r)

		h := ringH
		if r < ringCenter {
			h = h*(1.0-lagoonMask) + lagoonFloor*lagoonMask
		}
		h = h*(1.0-outerMask) + seabed*outerMask

		// Navigable channel opening cutting through the coral ring at channelAngle.
		angDist := math.Abs(islandAngleDiff(ang, channelAngle))
		if angDist < 0.34 && r > ringCenter*0.45 && r < ringCenter*1.65 {
			chanMask := (1.0 - islandSmoothstep(0.10, 0.34, angDist)) *
				islandSmoothstep(ringCenter*0.45, ringCenter*0.65, r) *
				(1.0 - islandSmoothstep(ringCenter*1.35, ringCenter*1.65, r))
			chanDepth := -2.1
			h = h*(1.0-chanMask) + chanDepth*chanMask
		}
		return h

	case IslandPresetRockyCrag:
		// Dramatic multi-spire sea-stack main crag with cliff strata and tidal rock shelves.
		coastWarp := 0.84 + 0.18*islandFBM(math.Cos(ang)*1.8+0.7, math.Sin(ang)*1.8-2.3, 3, seed+13)
		d := r / (norm.radius * coastWarp)

		// Three clustered sea-stack spires around the center.
		spire1 := math.Exp(-math.Pow(math.Hypot(nx-0.06, nz+0.04)/0.34, 2.2))
		spire2 := 0.78 * math.Exp(-math.Pow(math.Hypot(nx+0.28, nz-0.18)/0.25, 2.2))
		spire3 := 0.66 * math.Exp(-math.Pow(math.Hypot(nx-0.24, nz-0.26)/0.22, 2.2))
		spires := math.Max(spire1, math.Max(spire2, spire3))

		ridge := islandRidgedFBM(nx*3.2+2.3, nz*3.2-1.7, 5, seed+41)
		cragH := spires * norm.height * (0.78 + 0.32*ridge)

		// Stepped cliff strata.
		if cragH > 1.0 {
			cragH -= 0.24 * math.Sin(cragH*1.35) * spires
		}

		// Tidal rock shelf near sea level around the crag base.
		shelf := (1.0 - islandSmoothstep(0.50, 0.88, d)) * (0.45 + 0.35*islandFBM(nx*6.0, nz*6.0, 3, seed+53))
		h := islandSmoothMax(cragH, shelf, 0.35)

		seaMask := islandSmoothstep(0.70, 1.06, d)
		return h*(1.0-seaMask) + seabed*seaMask

	default: // IslandPresetTropical
		coastWarp := 0.94 + 0.14*islandFBM(math.Cos(ang)*1.2+1.7, math.Sin(ang)*1.2-0.9, 3, seed+7)
		d := r / (norm.radius * coastWarp)

		// Smooth interior hills rising from a sandy beach ring.
		interiorMask := 1.0 - islandSmoothstep(0.18, 0.88, d)
		hills := islandFBM(nx*2.2+1.5, nz*2.2-2.1, 5, seed+19)
		ridge := islandRidgedFBM(nx*1.8-3.0, nz*1.8+2.4, 4, seed+31)
		hillH := interiorMask * norm.height * (0.58 + 0.30*hills + 0.22*ridge)

		// Gentle sandy beach berm around d in [0.68, 0.95].
		beachMask := (1.0 - islandSmoothstep(0.76, 1.00, d)) * 1.15
		h := islandSmoothMax(hillH, beachMask, 0.55)

		// Shallow turquoise lagoon shelf before dropping to deeper ocean floor.
		if d > 0.86 {
			shelfT := islandSmoothstep(0.86, 1.06, d)
			shallowDepth := -1.1
			h = h*(1.0-shelfT) + shallowDepth*shelfT
		}
		if d > 1.06 {
			deepT := islandSmoothstep(1.06, 1.38, d)
			h = h*(1.0-deepT) + seabed*deepT
		}
		return h
	}
}

func islandEvalSatelliteHeight(preset IslandPreset, sat islandSatellite, seabed float64, seed uint64, x, z float64) float64 {
	dx := x - sat.cx
	dz := z - sat.cz
	r := math.Hypot(dx, dz)
	d := r / sat.radius
	if d > 1.6 {
		return seabed
	}
	nx := dx / sat.radius
	nz := dz / sat.radius
	n := islandFBM(nx*2.4+sat.phase, nz*2.4-sat.phase, 4, seed)
	if preset == IslandPresetRockyCrag {
		ridge := islandRidgedFBM(nx*3.0+sat.phase, nz*3.0, 4, seed+7)
		spire := math.Exp(-math.Pow(d/0.62, 2.2))
		h := spire * sat.height * (0.78 + 0.30*ridge)
		if h > 0.8 {
			h -= 0.18 * math.Sin(h*1.4) * spire
		}
		seaT := islandSmoothstep(0.75, 1.25, d)
		return h*(1.0-seaT) + seabed*seaT
	}
	dome := 1.0 - islandSmoothstep(0.0, 1.0, d)
	h := math.Pow(dome, 1.25) * sat.height * (0.76 + 0.34*n)
	seaT := islandSmoothstep(0.78, 1.28, d)
	return h*(1.0-seaT) + seabed*seaT
}

func islandComputeNormals(heights []float64, res int, extent float64) [][3]float64 {
	stride := res + 1
	step := extent / float64(res)
	normals := make([][3]float64, stride*stride)
	for iz := range stride {
		zm := max(iz-1, 0)
		zp := min(iz+1, res)
		dz := float64(zp-zm) * step
		for ix := range stride {
			xm := max(ix-1, 0)
			xp := min(ix+1, res)
			dx := float64(xp-xm) * step
			dhdx := (heights[iz*stride+xp] - heights[iz*stride+xm]) / dx
			dhdz := (heights[zp*stride+ix] - heights[zm*stride+ix]) / dz
			nx, ny, nz := islandNormalize3(-dhdx, 1.0, -dhdz)
			normals[iz*stride+ix] = [3]float64{nx, ny, nz}
		}
	}
	return normals
}

func islandComputeVertexColors(
	norm islandNormalizedOptions,
	heights []float64,
	normals [][3]float64,
	res int,
	extent float64,
) []math3d.Vec4 {
	stride := res + 1
	half := extent * 0.5
	seed := uint64(norm.seed) ^ 0x436f6c6f725a6f6e
	peak := 1.0
	for _, h := range heights {
		if h > peak {
			peak = h
		}
	}

	colors := make([]math3d.Vec4, stride*stride)
	for iz := range stride {
		z := (float64(iz)/float64(res) - 0.5) * extent
		for ix := range stride {
			x := (float64(ix)/float64(res) - 0.5) * extent
			idx := iz*stride + ix
			y := heights[idx]
			ny := normals[idx][1]
			slope := scenesculpt.ClampF64(1.0-ny, 0, 1)
			jitter := (islandFBM(x/norm.radius*5.0, z/norm.radius*5.0, 3, seed) - 0.5) * 0.16
			hn := y / peak

			var col [3]float64
			switch norm.preset {
			case IslandPresetVolcanic:
				seabed := [3]float64{0.06, 0.07, 0.09}
				blackSand := [3]float64{0.11, 0.10, 0.11}
				basalt := [3]float64{0.16, 0.15, 0.17}
				ashRim := [3]float64{0.26, 0.24, 0.25}
				ember := [3]float64{0.85, 0.24, 0.05}

				if y < -0.5 {
					col = seabed
				} else if y < 0.7 {
					col = islandLerp3(seabed, blackSand, islandSmoothstep(-0.5, 0.7, y))
				} else {
					col = islandLerp3(blackSand, basalt, islandSmoothstep(0.7, 3.0, y))
					col = islandLerp3(col, ashRim, islandSmoothstep(0.55, 0.90, hn+jitter))
				}
				// Glowing ember tint on inner caldera floor.
				r := math.Hypot(x, z)
				if r < norm.radius*0.21 && y > 0 {
					glow := 1.0 - islandSmoothstep(norm.radius*0.10, norm.radius*0.21, r)
					col = islandLerp3(col, ember, glow*0.85)
				}

			case IslandPresetNordic:
				seabed := [3]float64{0.09, 0.14, 0.19}
				pebble := [3]float64{0.34, 0.36, 0.38}
				moss := [3]float64{0.23, 0.34, 0.20}
				cliff := [3]float64{0.27, 0.30, 0.34}
				snow := [3]float64{0.84, 0.89, 0.93}

				if y < -0.6 {
					col = seabed
				} else if y < 0.8 {
					col = islandLerp3(seabed, pebble, islandSmoothstep(-0.6, 0.8, y))
				} else {
					col = islandLerp3(pebble, moss, islandSmoothstep(0.8, 2.6, y))
					col = islandLerp3(col, cliff, islandSmoothstep(0.20, 0.45, slope+jitter*0.5))
					snowMask := islandSmoothstep(0.56, 0.78, hn+jitter) * islandSmoothstep(0.58, 0.82, ny)
					col = islandLerp3(col, snow, snowMask)
				}

			case IslandPresetAtoll:
				deepBed := [3]float64{0.09, 0.28, 0.36}
				lagoonSand := [3]float64{0.30, 0.70, 0.68}
				wetSand := [3]float64{0.72, 0.63, 0.46}
				coralSand := [3]float64{0.88, 0.81, 0.64}
				palms := [3]float64{0.24, 0.52, 0.22}

				if y < -2.4 {
					col = deepBed
				} else if y < -0.2 {
					col = islandLerp3(deepBed, lagoonSand, islandSmoothstep(-2.4, -0.2, y))
				} else if y < 0.65 {
					col = islandLerp3(wetSand, coralSand, islandSmoothstep(-0.2, 0.65, y))
				} else {
					col = islandLerp3(coralSand, palms, islandSmoothstep(0.65, 2.2, y+jitter*1.5))
				}

			case IslandPresetRockyCrag:
				seabed := [3]float64{0.08, 0.11, 0.14}
				tidalShelf := [3]float64{0.24, 0.26, 0.28}
				strataDark := [3]float64{0.27, 0.29, 0.33}
				strataLight := [3]float64{0.44, 0.46, 0.49}
				lichen := [3]float64{0.31, 0.39, 0.25}

				if y < -0.5 {
					col = seabed
				} else if y < 0.7 {
					col = islandLerp3(seabed, tidalShelf, islandSmoothstep(-0.5, 0.7, y))
				} else {
					band := 0.5 + 0.5*math.Sin(y*1.6+jitter*4.0)
					col = islandLerp3(strataDark, strataLight, band)
					ledgeMask := islandSmoothstep(0.75, 0.92, ny) * islandSmoothstep(0.15, 0.65, hn)
					col = islandLerp3(col, lichen, ledgeMask*0.65)
				}

			default: // IslandPresetTropical
				deepBed := [3]float64{0.09, 0.26, 0.34}
				shallowShelf := [3]float64{0.31, 0.68, 0.65}
				wetSand := [3]float64{0.69, 0.59, 0.42}
				beachSand := [3]float64{0.86, 0.78, 0.58}
				lushGreen := [3]float64{0.22, 0.50, 0.19}
				highland := [3]float64{0.16, 0.38, 0.15}
				rock := [3]float64{0.44, 0.43, 0.39}

				if y < -2.0 {
					col = deepBed
				} else if y < -0.25 {
					col = islandLerp3(deepBed, shallowShelf, islandSmoothstep(-2.0, -0.25, y))
				} else if y < 0.9 {
					col = islandLerp3(wetSand, beachSand, islandSmoothstep(-0.25, 0.9, y))
				} else {
					col = islandLerp3(beachSand, lushGreen, islandSmoothstep(0.9, 2.2, y+jitter*1.5))
					col = islandLerp3(col, highland, islandSmoothstep(0.45, 0.85, hn))
					col = islandLerp3(col, rock, islandSmoothstep(0.24, 0.48, slope+jitter*0.4))
				}
			}

			// Subtle atmospheric darkening near the far seabed edge.
			edge := math.Max(math.Abs(x), math.Abs(z)) / half
			if edge > 0.88 {
				fade := islandSmoothstep(0.88, 1.0, edge)
				col = islandLerp3(col, [3]float64{0.05, 0.10, 0.15}, fade*0.35)
			}

			colors[idx] = math3d.Vec4{
				X: float32(scenesculpt.ClampF64(col[0], 0, 1)),
				Y: float32(scenesculpt.ClampF64(col[1], 0, 1)),
				Z: float32(scenesculpt.ClampF64(col[2], 0, 1)),
				W: 1.0,
			}
		}
	}
	return colors
}

func islandBuildTerrainMesh(heights []float64, normals [][3]float64, vcolors []math3d.Vec4, res int, extent float64) (render3d.Mesh, error) {
	stride := res + 1
	vertCount := stride * stride
	triCount := res * res * 2

	positions := make([]math3d.Vec3, vertCount)
	meshNormals := make([]math3d.Vec3, vertCount)
	uvs := make([]math3d.Vec2, vertCount)
	indices := make([]uint32, 0, triCount*3)

	for iz := range stride {
		v := float64(iz) / float64(res)
		z := (v - 0.5) * extent
		for ix := range stride {
			u := float64(ix) / float64(res)
			x := (u - 0.5) * extent
			idx := iz*stride + ix
			positions[idx] = math3d.Vec3{X: float32(x), Y: float32(heights[idx]), Z: float32(z)}
			n := normals[idx]
			meshNormals[idx] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
			uvs[idx] = math3d.Vec2{X: float32(u), Y: float32(v)}
		}
	}

	for iz := range res {
		row0 := uint32(iz * stride)
		row1 := uint32((iz + 1) * stride)
		for ix := range res {
			v00 := row0 + uint32(ix)
			v10 := v00 + 1
			v01 := row1 + uint32(ix)
			v11 := v01 + 1
			indices = append(indices, v00, v01, v11, v00, v11, v10)
		}
	}

	mesh := render3d.Mesh{
		Positions:    positions,
		Normals:      meshNormals,
		UVs:          uvs,
		Indices:      indices,
		LinearColors: vcolors,
	}
	if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
		return render3d.Mesh{}, fmt.Errorf("island terrain tangents: %w", err)
	}
	if err := mesh.Validate(); err != nil {
		return render3d.Mesh{}, fmt.Errorf("island terrain mesh invalid: %w", err)
	}
	return mesh, nil
}

func islandBuildOceanMesh(norm islandNormalizedOptions, profile islandPresetProfile, res int, extent float64) (render3d.Mesh, error) {
	stride := res + 1
	vertCount := stride * stride
	triCount := res * res * 2
	phase := float64(norm.seed%997) * 0.37

	waveY := func(x, z float64) float64 {
		f := profile.waveFreq
		a := profile.waveAmp
		return a * (0.55*math.Sin(x*f+z*f*0.6+phase) +
			0.30*math.Cos(x*f*0.7-z*f*1.2+phase*1.3) +
			0.15*math.Sin((x+z)*f*1.8-phase*0.7))
	}

	heights := make([]float64, vertCount)
	for iz := range stride {
		z := (float64(iz)/float64(res) - 0.5) * extent
		for ix := range stride {
			x := (float64(ix)/float64(res) - 0.5) * extent
			heights[iz*stride+ix] = waveY(x, z)
		}
	}
	normals := islandComputeNormals(heights, res, extent)

	positions := make([]math3d.Vec3, vertCount)
	meshNormals := make([]math3d.Vec3, vertCount)
	uvs := make([]math3d.Vec2, vertCount)
	indices := make([]uint32, 0, triCount*3)

	for iz := range stride {
		v := float64(iz) / float64(res)
		z := (v - 0.5) * extent
		for ix := range stride {
			u := float64(ix) / float64(res)
			x := (u - 0.5) * extent
			idx := iz*stride + ix
			positions[idx] = math3d.Vec3{X: float32(x), Y: float32(heights[idx]), Z: float32(z)}
			n := normals[idx]
			meshNormals[idx] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
			uvs[idx] = math3d.Vec2{X: float32(u * 4.0), Y: float32(v * 4.0)}
		}
	}

	for iz := range res {
		row0 := uint32(iz * stride)
		row1 := uint32((iz + 1) * stride)
		for ix := range res {
			v00 := row0 + uint32(ix)
			v10 := v00 + 1
			v01 := row1 + uint32(ix)
			v11 := v01 + 1
			indices = append(indices, v00, v01, v11, v00, v11, v10)
		}
	}

	mesh := render3d.Mesh{
		Positions: positions,
		Normals:   meshNormals,
		UVs:       uvs,
		Indices:   indices,
	}
	if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
		return render3d.Mesh{}, fmt.Errorf("island ocean tangents: %w", err)
	}
	if err := mesh.Validate(); err != nil {
		return render3d.Mesh{}, fmt.Errorf("island ocean mesh invalid: %w", err)
	}
	return mesh, nil
}

func islandBuildCalderaLavaMesh(radius, y float64, segs int) (render3d.Mesh, error) {
	positions := make([]math3d.Vec3, 0, segs+1)
	normals := make([]math3d.Vec3, 0, segs+1)
	uvs := make([]math3d.Vec2, 0, segs+1)
	indices := make([]uint32, 0, segs*3)

	positions = append(positions, math3d.Vec3{X: 0, Y: float32(y), Z: 0})
	normals = append(normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
	uvs = append(uvs, math3d.Vec2{X: 0.5, Y: 0.5})

	for i := range segs {
		ang := (float64(i) / float64(segs)) * 2.0 * math.Pi
		cx := math.Cos(ang)
		sz := math.Sin(ang)
		positions = append(positions, math3d.Vec3{
			X: float32(cx * radius),
			Y: float32(y),
			Z: float32(sz * radius),
		})
		normals = append(normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
		uvs = append(uvs, math3d.Vec2{X: float32(0.5 + 0.5*cx), Y: float32(0.5 + 0.5*sz)})
	}

	for i := range segs {
		next := (i + 1) % segs
		// CCW upward-facing (+Y)
		indices = append(indices, 0, uint32(next+1), uint32(i+1))
	}

	mesh := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}
	if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
		return render3d.Mesh{}, fmt.Errorf("island caldera lava tangents: %w", err)
	}
	if err := mesh.Validate(); err != nil {
		return render3d.Mesh{}, fmt.Errorf("island caldera lava mesh invalid: %w", err)
	}
	return mesh, nil
}

type islandOccupiedSpot struct {
	X, Z   float64 `json:"-" yaml:"-" xml:"-"`
	Radius float64
}

func islandScatterProps(
	norm islandNormalizedOptions,
	profile islandPresetProfile,
	res *IslandResult,
	peakHeight float64,
	rng *islandRNG,
) []IslandPlacement {
	if norm.foliage <= 0 || peakHeight <= 0.3 {
		return nil
	}

	areaScale := (norm.radius / DefaultIslandRadius) * (norm.radius / DefaultIslandRadius)
	scaleCount := func(base int) int {
		if base <= 0 {
			return 0
		}
		n := int(math.Round(float64(base) * areaScale * norm.foliage))
		if n < 1 {
			n = 1
		}
		return sceneproctex.ClampInt(n, 0, islandMaxProps)
	}

	var occupied []islandOccupiedSpot
	var all []IslandPlacement

	scatterCat := func(
		category string,
		models []string,
		target int,
		minSpacing float64,
		minY, maxY, maxSlope float64,
		scaleMin, scaleMax, normalAlign float64,
	) {
		if target <= 0 || len(models) == 0 {
			return
		}
		span := res.Extent * 0.88
		attempts := max(target*50, 500)
		count := 0
		for a := 0; a < attempts && count < target; a++ {
			x := (rng.Float64() - 0.5) * span
			z := (rng.Float64() - 0.5) * span
			// Keep props out of the volcanic caldera interior.
			if norm.preset == IslandPresetVolcanic && math.Hypot(x, z) < norm.radius*0.26 {
				continue
			}
			y, n, slopeDeg := res.SampleHeight(x, z)
			if y < minY || y > maxY || slopeDeg > maxSlope {
				continue
			}
			tooClose := false
			for _, occ := range occupied {
				dx, dz := x-occ.X, z-occ.Z
				md := minSpacing
				if category == "grass" && occ.Radius > minSpacing {
					md = math.Min(minSpacing, 1.0)
				}
				if dx*dx+dz*dz < md*md {
					tooClose = true
					break
				}
			}
			if tooClose {
				continue
			}

			modelIdx := int(rng.NextUint64() % uint64(len(models)))
			sc := scaleMin + rng.Float64()*(scaleMax-scaleMin)
			yaw := rng.Float64() * 2.0 * math.Pi
			var rotX, rotZ float64
			if normalAlign > 0 {
				rotX = math.Asin(scenesculpt.ClampF64(-n[2], -0.75, 0.75)) * normalAlign
				rotZ = math.Asin(scenesculpt.ClampF64(n[0], -0.75, 0.75)) * normalAlign
			}

			count++
			all = append(all, IslandPlacement{
				ID:       fmt.Sprintf("%s_%03d", category, count),
				Category: category,
				Model:    models[modelIdx],
				Position: [3]float64{scenescatter.Round6(x), scenescatter.Round6(y), scenescatter.Round6(z)},
				Rotation: [3]float64{scenescatter.Round6(rotX), scenescatter.Round6(yaw), scenescatter.Round6(rotZ)},
				Scale:    scenescatter.Round6(sc),
				SlopeDeg: scenescatter.Round6(slopeDeg),
			})
			occupied = append(occupied, islandOccupiedSpot{X: x, Z: z, Radius: minSpacing * 0.5})
		}
	}

	treeModels := make([]string, len(profile.treeVariants))
	for i, v := range profile.treeVariants {
		treeModels[i] = v.filename
	}
	rockModels := make([]string, len(profile.rockVariants))
	for i, v := range profile.rockVariants {
		rockModels[i] = v.filename
	}
	grassModels := make([]string, len(profile.grassVariants))
	for i, v := range profile.grassVariants {
		grassModels[i] = v.filename
	}

	scatterCat("tree", treeModels, scaleCount(profile.treeBaseCount), 3.6,
		profile.treeMinY, peakHeight*profile.treeMaxFrac, profile.treeMaxSlope, 0.80, 1.25, 0.0)
	scatterCat("rock", rockModels, scaleCount(profile.rockBaseCount), 2.8,
		profile.rockMinY, peakHeight*0.95, profile.rockMaxSlope, 0.75, 1.60, 0.35)
	scatterCat("grass", grassModels, scaleCount(profile.grassBaseCount), 1.8,
		profile.grassMinY, peakHeight*profile.grassMaxFrac, profile.grassMaxSlope, 0.80, 1.30, 0.45)

	return all
}

func islandBuildPropAssets(norm islandNormalizedOptions, profile islandPresetProfile) ([]IslandPropAsset, error) {
	assets := make([]IslandPropAsset, 0, len(profile.treeVariants)+len(profile.rockVariants)+len(profile.grassVariants))
	for i, tv := range profile.treeVariants {
		spec := tv.spec
		spec.Seed = norm.seed + 1000 + int64(i)*31
		sc, stats, err := scenevfx.BuildTree(spec)
		if err != nil {
			return nil, fmt.Errorf("island: build %s: %w", tv.filename, err)
		}
		assets = append(assets, IslandPropAsset{
			Name:      tv.filename,
			Category:  "tree",
			Scene:     sc,
			Vertices:  stats.BarkVertices + stats.LeafVertices,
			Triangles: stats.BarkTriangles + stats.LeafTriangles,
		})
	}
	for i, rv := range profile.rockVariants {
		spec := rv.spec
		spec.Seed = norm.seed + 2000 + int64(i)*47
		sc, stats, err := sceneperf.BuildRock(spec)
		if err != nil {
			return nil, fmt.Errorf("island: build %s: %w", rv.filename, err)
		}
		assets = append(assets, IslandPropAsset{
			Name:      rv.filename,
			Category:  "rock",
			Scene:     sc,
			Vertices:  stats.Vertices,
			Triangles: stats.Triangles,
		})
	}
	for i, gv := range profile.grassVariants {
		spec := gv.spec
		spec.Seed = norm.seed + 3000 + int64(i)*61
		sc, stats, err := scenevfx.BuildGrass(spec)
		if err != nil {
			return nil, fmt.Errorf("island: build %s: %w", gv.filename, err)
		}
		assets = append(assets, IslandPropAsset{
			Name:      gv.filename,
			Category:  "grass",
			Scene:     sc,
			Vertices:  stats.Vertices,
			Triangles: stats.Triangles,
		})
	}
	return assets, nil
}

func islandBuildSceneDoc(
	norm islandNormalizedOptions,
	profile islandPresetProfile,
	res *IslandResult,
	peakHeight float64,
	placements []IslandPlacement,
) *sceneformat.SceneDoc {
	// Aerial hero camera framing the island and surrounding archipelago.
	camX := norm.radius * 1.45
	camZ := norm.radius * 1.45
	camY := math.Max(peakHeight*1.65, norm.radius*0.62)
	targetY := math.Max(peakHeight*0.25, 1.0)
	camPitch, camYaw := LookAtEuler(camX, camY, camZ, 0, targetY, 0)

	// Secondary low shoreline vista camera.
	shoreX := -norm.radius * 1.15
	shoreZ := norm.radius * 0.95
	shoreY := math.Max(peakHeight*0.45, 5.0)
	shorePitch, shoreYaw := LookAtEuler(shoreX, shoreY, shoreZ, 0, targetY, 0)

	fov := float32(48)
	near := float32(0.25)
	far := float32(math.Max(600, res.Extent*8))

	objects := make([]sceneformat.ObjectDoc, 0, len(placements)+3)
	objects = append(objects,
		sceneformat.ObjectDoc{
			ID:   "hero_cam",
			Name: "Aerial Hero Camera",
			X:    RoundF32Signed(camX),
			Y:    RoundF32Signed(camY),
			PosZ: RoundF32Signed(camZ),
			RotX: RoundF32Signed(camPitch),
			RotY: RoundF32Signed(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		sceneformat.ObjectDoc{
			ID:   "shore_cam",
			Name: "Shoreline Vista Camera",
			X:    RoundF32Signed(shoreX),
			Y:    RoundF32Signed(shoreY),
			PosZ: RoundF32Signed(shoreZ),
			RotX: RoundF32Signed(shorePitch),
			RotY: RoundF32Signed(shoreYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:  &fov,
				Near: &near,
				Far:  &far,
			},
		},
		sceneformat.ObjectDoc{
			ID:     "island",
			Name:   "Island",
			Groups: []string{"island", "terrain"},
			Model:  norm.islandModelRef,
		},
	)

	for _, p := range placements {
		sc := RoundF32Signed(p.Scale)
		sx, sy, sz := sc, sc, sc
		objects = append(objects, sceneformat.ObjectDoc{
			ID:     p.ID,
			Groups: []string{p.Category},
			X:      RoundF32Signed(p.Position[0]),
			Y:      RoundF32Signed(p.Position[1]),
			PosZ:   RoundF32Signed(p.Position[2]),
			RotX:   RoundF32Signed(p.Rotation[0]),
			RotY:   RoundF32Signed(p.Rotation[1]),
			RotZ:   RoundF32Signed(p.Rotation[2]),
			ScaleX: &sx,
			ScaleY: &sy,
			ScaleZ: &sz,
			Model:  p.Model,
		})
	}

	title := strings.ToUpper(string(norm.preset)[:1]) + string(norm.preset)[1:] + " Island"
	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    title,
		Layers: []sceneformat.LayerDoc{
			{
				Name:    "main",
				Objects: objects,
			},
		},
	}
}

// --- Deterministic Math & Noise Helpers (all island-prefixed) ---

type islandRNG struct {
	state uint64
}

func islandNewRNG(seed int64) *islandRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &islandRNG{state: s}
}

func (r *islandRNG) NextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *islandRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) * (1.0 / (1 << 53))
}

func islandHash2D(ix, iz int, seed uint64) float64 {
	h := uint64(int64(ix))*0x9e3779b185ebca87 ^ uint64(int64(iz))*0xc2b2ae3d27d4eb4f ^ seed
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	h *= 0xc4ceb9fe1a85ec53
	h ^= h >> 33
	return float64(h>>11) * (1.0 / (1 << 53))
}

func islandValueNoise2D(x, z float64, seed uint64) float64 {
	ix := int(math.Floor(x))
	iz := int(math.Floor(z))
	fx := x - float64(ix)
	fz := z - float64(iz)
	ux := fx * fx * (3.0 - 2.0*fx)
	uz := fz * fz * (3.0 - 2.0*fz)

	v00 := islandHash2D(ix, iz, seed)
	v10 := islandHash2D(ix+1, iz, seed)
	v01 := islandHash2D(ix, iz+1, seed)
	v11 := islandHash2D(ix+1, iz+1, seed)

	a := v00 + (v10-v00)*ux
	b := v01 + (v11-v01)*ux
	return a + (b-a)*uz
}

func islandFBM(x, z float64, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	freq := 1.0
	norm := 0.0
	for i := range octaves {
		sum += amp * islandValueNoise2D(x*freq, z*freq, seed+uint64(i)*0x9e3779b9)
		norm += amp
		amp *= 0.5
		freq *= 2.03
	}
	if norm <= 0 {
		return 0
	}
	return sum / norm
}

func islandRidgedFBM(x, z float64, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	freq := 1.0
	norm := 0.0
	for i := range octaves {
		v := islandValueNoise2D(x*freq, z*freq, seed+uint64(i)*0x517cc1b7)
		ridge := 1.0 - math.Abs(2.0*v-1.0)
		sum += amp * ridge * ridge
		norm += amp
		amp *= 0.5
		freq *= 2.07
	}
	if norm <= 0 {
		return 0
	}
	return sum / norm
}

func islandSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := scenesculpt.ClampF64((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func islandSmoothMax(a, b, k float64) float64 {
	if k <= 0 {
		return math.Max(a, b)
	}
	h := math.Max(k-math.Abs(a-b), 0.0) / k
	return math.Max(a, b) + h*h*k*0.25
}

func islandLerp3(a, b [3]float64, t float64) [3]float64 {
	t = scenesculpt.ClampF64(t, 0, 1)
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func islandNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func islandAngleDiff(a, b float64) float64 {
	d := math.Mod(a-b+math.Pi, 2.0*math.Pi)
	if d < 0 {
		d += 2.0 * math.Pi
	}
	return d - math.Pi
}
