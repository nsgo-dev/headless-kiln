package scenebiome

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/landscape"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// BiomePreset identifies a built-in procedural game biome level preset.
type BiomePreset string

const (
	BiomePresetAlpine   BiomePreset = "alpine"
	BiomePresetDesert   BiomePreset = "desert"
	BiomePresetSwamp    BiomePreset = "swamp"
	BiomePresetVolcanic BiomePreset = "volcanic"
	BiomePresetCoastal  BiomePreset = "coastal"
	BiomePresetRuins    BiomePreset = "ruins"
)

// Biome generator defaults and limits.
const (
	DefaultBiomePreset  = BiomePresetAlpine
	DefaultBiomeSize    = 64.0
	MinBiomeSize        = 16.0
	MaxBiomeSize        = 512.0
	DefaultBiomeDensity = 1.0
	MinBiomeDensity     = 0.1
	MaxBiomeDensity     = 4.0
	DefaultBiomeSeed    = int64(42)

	maxBiomeInstancesPerCategory = 400
)

var biomePresets = []BiomePreset{
	BiomePresetAlpine,
	BiomePresetDesert,
	BiomePresetSwamp,
	BiomePresetVolcanic,
	BiomePresetCoastal,
	BiomePresetRuins,
}

// BiomePresets returns the canonical ordered list of built-in biome preset names.
func BiomePresets() []string {
	out := make([]string, len(biomePresets))
	for i, p := range biomePresets {
		out[i] = string(p)
	}
	return out
}

// ParseBiomePreset validates and normalizes a biome preset name.
func ParseBiomePreset(name string) (BiomePreset, error) {
	p := BiomePreset(strings.ToLower(strings.TrimSpace(name)))
	if slices.Contains(biomePresets, p) {
		return p, nil
	}
	return "", fmt.Errorf("unknown biome preset %q (valid: %s)", name, strings.Join(BiomePresets(), ", "))
}

// BiomeOptions configures one-command procedural biome level composition.
type BiomeOptions struct {
	Preset  BiomePreset // alpine|desert|swamp|volcanic|coastal|ruins (default alpine)
	Size    float64     // terrain extent along X and Z in metres (default 64)
	Density float64     // placement density multiplier in [0.1, 4.0] (default 1.0)
	Seed    int64       // deterministic RNG seed (default 42)
}

// BiomeAsset holds one generated GLB-ready asset in a biome bundle.
type BiomeAsset struct {
	Name      string
	Category  string // terrain|water|tree|rock|grass|prop
	Scene     *sceneclothedit1.Scene
	Vertices  int
	Triangles int
}

// BiomePlacement records one terrain-conforming instanced asset placement in the biome.
type BiomePlacement struct {
	ID       string     `json:"id"`
	Category string     `json:"category"`
	Model    string     `json:"model"`
	Position [3]float64 `json:"position"`
	Rotation [3]float64 `json:"rotation"`
	Scale    float64    `json:"scale"`
	SlopeDeg float64    `json:"slopeDeg"`
}

// BiomeInstanceCounts summarizes placed instance counts by category.
type BiomeInstanceCounts struct {
	Trees int `json:"trees"`
	Rocks int `json:"rocks"`
	Grass int `json:"grass"`
	Props int `json:"props,omitempty"`
	Total int `json:"total"`
}

// BiomeSummary is the JSON summary written to biome.json and returned by the CLI.
type BiomeSummary struct {
	Biome      string              `json:"biome"`
	Seed       int64               `json:"seed"`
	Size       float64             `json:"size"`
	Density    float64             `json:"density"`
	Mood       string              `json:"mood"`
	HasWater   bool                `json:"hasWater"`
	WaterLevel *float64            `json:"waterLevel,omitempty"`
	Bounds     scenecore4.Box      `json:"bounds"`
	Counts     BiomeInstanceCounts `json:"counts"`
	Assets     []string            `json:"assets"`
	SceneFile  string              `json:"sceneFile"`
}

// BiomeResult holds the complete composed biome: summary, validated SceneDoc, encoded YAML, the panorama of its sky for BiomeSkyFile, generated GLB-ready assets, placements, and underlying terrain/water results.
type BiomeResult struct {
	Summary    BiomeSummary
	SceneDoc   *sceneformat.SceneDoc
	SceneYAML  []byte
	Sky        []byte
	Assets     []BiomeAsset
	Placements []BiomePlacement
	Terrain    *sceneterraingen.TerrainResult
	Water      *sceneterraingen.WaterMeshResult
}

func normalizeBiomeOptions(opts BiomeOptions) (BiomeOptions, error) {
	if opts.Preset == "" {
		opts.Preset = DefaultBiomePreset
	}
	p, err := ParseBiomePreset(string(opts.Preset))
	if err != nil {
		return opts, fmt.Errorf("biome: %w", err)
	}
	opts.Preset = p

	if opts.Size == 0 {
		opts.Size = DefaultBiomeSize
	}
	if math.IsNaN(opts.Size) || math.IsInf(opts.Size, 0) || opts.Size < MinBiomeSize || opts.Size > MaxBiomeSize {
		return opts, fmt.Errorf("biome: size must be between %.0f and %.0f metres, got %v", MinBiomeSize, MaxBiomeSize, opts.Size)
	}

	if opts.Density == 0 {
		opts.Density = DefaultBiomeDensity
	}
	if math.IsNaN(opts.Density) || math.IsInf(opts.Density, 0) || opts.Density < MinBiomeDensity || opts.Density > MaxBiomeDensity {
		return opts, fmt.Errorf("biome: density must be between %.1f and %.1f, got %v", MinBiomeDensity, MaxBiomeDensity, opts.Density)
	}
	return opts, nil
}

// SampleTerrainHeight evaluates the exact triangle-mesh elevation, unit surface normal,
// and slope angle (in degrees from +Y) on a BuildTerrain heightfield at world (x, z).
func SampleTerrainHeight(res *sceneterraingen.TerrainResult, x, z float64) (y float64, normal [3]float64, slopeDeg float64) {
	if res == nil || len(res.Heightfield) == 0 || res.Stats.ResX < 2 || res.Stats.ResZ < 2 {
		return 0, [3]float64{0, 1, 0}, 0
	}
	resX, resZ := res.Stats.ResX, res.Stats.ResZ
	sizeX, sizeZ, height := res.Stats.SizeX, res.Stats.SizeZ, res.Stats.Height

	u := scenesculpt.ClampF64(x/sizeX+0.5, 0, 1)
	v := scenesculpt.ClampF64(z/sizeZ+0.5, 0, 1)
	gx := u * float64(resX-1)
	gz := v * float64(resZ-1)

	cx := sceneproctex.ClampInt(int(math.Floor(gx)), 0, resX-2)
	cz := sceneproctex.ClampInt(int(math.Floor(gz)), 0, resZ-2)
	fx := scenesculpt.ClampF64(gx-float64(cx), 0, 1)
	fz := scenesculpt.ClampF64(gz-float64(cz), 0, 1)

	idx00 := cz*resX + cx
	h00 := res.Heightfield[idx00] * height
	h10 := res.Heightfield[idx00+1] * height
	h01 := res.Heightfield[idx00+resX] * height
	h11 := res.Heightfield[idx00+resX+1] * height

	stepX := sizeX / float64(resX-1)
	stepZ := sizeZ / float64(resZ-1)

	// Match the exact triangulation in buildTerrainMeshScene: (v00, v01, v11) and (v00, v11, v10).
	var dhdx, dhdz float64
	if fz >= fx {
		y = h00 + fx*(h11-h01) + fz*(h01-h00)
		dhdx = (h11 - h01) / stepX
		dhdz = (h01 - h00) / stepZ
	} else {
		y = h00 + fx*(h10-h00) + fz*(h11-h10)
		dhdx = (h10 - h00) / stepX
		dhdz = (h11 - h10) / stepZ
	}

	normal = scenesculpt.Unit3([3]float64{-dhdx, 1.0, -dhdz})
	if scenecore3.Dot3(normal, normal) < 1e-12 {
		normal = [3]float64{0, 1, 0}
	}
	slopeDeg = math.Acos(scenesculpt.ClampF64(normal[1], -1, 1)) * 180.0 / math.Pi
	return y, normal, slopeDeg
}

// BuildBiome composes a complete deterministic game biome level: painted terrain, the land around it, water or lava, trees with bark and leaves, rocks set into the ground, a cover of small plants, props, a painted sky with a low sun, a vista camera, and a validated NSGo Game version-4 scene YAML document.
func BuildBiome(opts BiomeOptions) (*BiomeResult, error) {
	norm, err := normalizeBiomeOptions(opts)
	if err != nil {
		return nil, err
	}
	b := &biomeBuilder{opts: norm, cfg: biomeConfigFor(norm.Preset), style: landscape.New(string(norm.Preset), norm.Size, norm.Seed), rng: propkit.NewRand(norm.Seed ^ 0x42696f6d65536361)}
	for _, step := range []struct {
		what string
		do   func() error
	}{
		{"terrain", b.terrainMesh}, {"models", b.models}, {"placements", b.place}, {"ground", b.ground}, {"scene", b.scene},
	} {
		if err := step.do(); err != nil {
			return nil, fmt.Errorf("biome: %s: %w", step.what, err)
		}
	}
	return &b.res, nil
}

const (
	// vistaAspect is the width over height of the picture a scene's cameras are placed for, that of the pictures kiln check and kiln render make by default.
	vistaAspect = 16.0 / 9.0
	// vistaMargin is how much of the half picture, from its centre to an edge, StepBackToFit lets points use.
	vistaMargin = 0.92
)

// StepBackToFit moves a camera at eye that looks at target straight back until every point of inView is in its picture and every point of inFront is ahead of it, and returns where it then stands and how far that is from target. It never moves the camera closer. fovDeg is the vertical field of view.
func StepBackToFit(eye, target [3]float64, fovDeg float64, inView, inFront [][3]float64) ([3]float64, float64) {
	back := scenecore3.Sub3(eye, target)
	dist := math.Sqrt(scenecore3.Dot3(back, back))
	if dist < 1e-9 {
		return eye, 0
	}
	back = scenesculpt.Unit3(back)
	right := scenesculpt.Unit3(scenecore3.Cross3([3]float64{0, 1, 0}, back))
	up := scenecore3.Cross3(back, right)
	tanV := math.Tan(fovDeg*math.Pi/360) * vistaMargin
	tanH := tanV * vistaAspect
	for _, p := range inView {
		v := scenecore3.Sub3(p, target)
		need := max(math.Abs(scenecore3.Dot3(v, right))/tanH, math.Abs(scenecore3.Dot3(v, up))/tanV)
		dist = max(dist, scenecore3.Dot3(v, back)+need)
	}
	for _, p := range inFront {
		dist = max(dist, scenecore3.Dot3(scenecore3.Sub3(p, target), back)+1)
	}
	return [3]float64{target[0] + back[0]*dist, target[1] + back[1]*dist, target[2] + back[2]*dist}, dist
}

// TerrainCorners returns the four corners of a terrain's bounds at height y.
func TerrainCorners(minX, maxX, y, minZ, maxZ float64) [][3]float64 {
	return [][3]float64{{minX, y, minZ}, {maxX, y, minZ}, {minX, y, maxZ}, {maxX, y, maxZ}}
}

// lookAtEuler computes (pitch, yaw) in radians for a 3D camera whose forward axis is local -Z
// under the Rz * Ry * Rx rotation convention.
func LookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(scenesculpt.ClampF64(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

// roundF32Signed rounds v to 4 decimal places preserving sign and normalizing -0 to 0.
func RoundF32Signed(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
