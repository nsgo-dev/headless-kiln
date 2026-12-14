package scene

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// Supported procedural shopping mall, atrium, and retail storefront prop presets for BuildMall.
const (
	MallTypeGlassKiosk       = "glass-kiosk"
	MallTypeMannequinDisplay = "mannequin-display"
	MallTypeCheckoutLane     = "checkout-lane"
	MallTypeAtriumFountain   = "atrium-fountain"
	MallTypeDirectoryTotem   = "directory-totem"
	MallTypeFoodcourtTable   = "foodcourt-table"
	MallTypePlanterBench     = "planter-bench"
	MallTypeMallConcourse    = "mall-concourse"
)

// Supported shopping mall architectural and atmospheric material styles for BuildMall.
const (
	MallStyleRetro80sNeon    = "retro-80s-neon"
	MallStyleModernTerrazzo  = "modern-terrazzo"
	MallStyleLuxuryBrass     = "luxury-brass"
	MallStyleAbandonedMall   = "abandoned-mall"
)

// Default parameters for procedural shopping mall prop generation.
const (
	DefaultMallType  = MallTypeGlassKiosk
	DefaultMallStyle = MallStyleModernTerrazzo
	DefaultMallSeed  = int64(1)
)

// MallTypes returns all 8 supported shopping mall preset names in canonical order.
func MallTypes() []string {
	return []string{
		MallTypeGlassKiosk,
		MallTypeMannequinDisplay,
		MallTypeCheckoutLane,
		MallTypeAtriumFountain,
		MallTypeDirectoryTotem,
		MallTypeFoodcourtTable,
		MallTypePlanterBench,
		MallTypeMallConcourse,
	}
}

// MallStyles returns all 4 supported shopping mall style names in canonical order.
func MallStyles() []string {
	return []string{
		MallStyleRetro80sNeon,
		MallStyleModernTerrazzo,
		MallStyleLuxuryBrass,
		MallStyleAbandonedMall,
	}
}

// MallOptions configures procedural shopping mall, atrium, and retail storefront prop generation.
// Generated assets rest flush on Y = 0 with deterministic geometry, UVs, outward unit normals,
// tangents, and multi-material PBR slots.
type MallOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// MallReport summarizes a generated procedural shopping mall prop asset.
type MallReport struct {
	Type        string   `json:"type"`
	Style       string   `json:"style"`
	Width       float64  `json:"width"`
	Depth       float64  `json:"depth"`
	Height      float64  `json:"height"`
	Seed        int64    `json:"seed"`
	Vertices    int      `json:"vertices"`
	Triangles   int      `json:"triangles"`
	Materials   []string `json:"materials"`
	Bounds      Box      `json:"bounds"`
	HasUVs      bool     `json:"hasUVs"`
	HasTangents bool     `json:"hasTangents"`
	HasEmissive bool     `json:"hasEmissive"`
}

type mallMatDef struct {
	color     math3d.Vec4
	roughness float32
	metallic  float32
	emissive  math3d.Vec3
}

type mallPalette struct {
	terrazzoStone     mallMatDef
	darkGranite       mallMatDef
	brushedMetal      mallMatDef
	brassTrim         mallMatDef
	displayGlass      mallMatDef
	fountainWater     mallMatDef
	slattedWood       mallMatDef
	moldedPlastic     mallMatDef
	conveyorRubber    mallMatDef
	retailFabric      mallMatDef
	ornamentalFoliage mallMatDef
	planterSoil       mallMatDef
	screenGlow        mallMatDef
	neonSign          mallMatDef

	skyZenith  string
	skyHorizon string
	skyGround  string
	ambientHex string
	fogHex     string
	keyHex     string
	rimHex     string
	pointHex   string
	ambInt     float32
	iblInt     float32
	keyInt     float32
	rimInt     float32
	pointInt   float32
	fogDensity float32
	exposure   float32
}

type mallDefaults struct {
	width  float64
	depth  float64
	height float64
}

func mallDefaultDims(preset string) (mallDefaults, bool) {
	switch preset {
	case MallTypeGlassKiosk:
		return mallDefaults{width: 4.20, depth: 4.20, height: 3.10}, true
	case MallTypeMannequinDisplay:
		return mallDefaults{width: 3.20, depth: 2.00, height: 2.45}, true
	case MallTypeCheckoutLane:
		return mallDefaults{width: 1.70, depth: 3.40, height: 1.55}, true
	case MallTypeAtriumFountain:
		return mallDefaults{width: 4.80, depth: 4.80, height: 2.55}, true
	case MallTypeDirectoryTotem:
		return mallDefaults{width: 1.25, depth: 0.65, height: 2.55}, true
	case MallTypeFoodcourtTable:
		return mallDefaults{width: 2.40, depth: 2.40, height: 1.35}, true
	case MallTypePlanterBench:
		return mallDefaults{width: 3.40, depth: 2.20, height: 2.35}, true
	case MallTypeMallConcourse:
		return mallDefaults{width: 14.80, depth: 13.60, height: 3.60}, true
	default:
		return mallDefaults{}, false
	}
}

func mallResolvePalette(style string) (mallPalette, bool) {
	switch style {
	case MallStyleRetro80sNeon:
		return mallPalette{
			terrazzoStone:     mallMatDef{color: math3d.Vec4{X: 0.88, Y: 0.82, Z: 0.84, W: 1}, roughness: 0.24, metallic: 0.04},
			darkGranite:       mallMatDef{color: math3d.Vec4{X: 0.18, Y: 0.15, Z: 0.26, W: 1}, roughness: 0.36, metallic: 0.08},
			brushedMetal:      mallMatDef{color: math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.86, W: 1}, roughness: 0.26, metallic: 0.90},
			brassTrim:         mallMatDef{color: math3d.Vec4{X: 0.90, Y: 0.70, Z: 0.34, W: 1}, roughness: 0.22, metallic: 0.92},
			displayGlass:      mallMatDef{color: math3d.Vec4{X: 0.45, Y: 0.88, Z: 0.94, W: 0.46}, roughness: 0.08, metallic: 0.08},
			fountainWater:     mallMatDef{color: math3d.Vec4{X: 0.18, Y: 0.76, Z: 0.86, W: 0.62}, roughness: 0.06, metallic: 0.05},
			slattedWood:       mallMatDef{color: math3d.Vec4{X: 0.66, Y: 0.44, Z: 0.30, W: 1}, roughness: 0.64, metallic: 0.0},
			moldedPlastic:     mallMatDef{color: math3d.Vec4{X: 0.16, Y: 0.72, Z: 0.74, W: 1}, roughness: 0.34, metallic: 0.02},
			conveyorRubber:    mallMatDef{color: math3d.Vec4{X: 0.13, Y: 0.12, Z: 0.16, W: 1}, roughness: 0.86, metallic: 0.02},
			retailFabric:      mallMatDef{color: math3d.Vec4{X: 0.86, Y: 0.24, Z: 0.56, W: 1}, roughness: 0.78, metallic: 0.0},
			ornamentalFoliage: mallMatDef{color: math3d.Vec4{X: 0.18, Y: 0.54, Z: 0.30, W: 1}, roughness: 0.66, metallic: 0.0},
			planterSoil:       mallMatDef{color: math3d.Vec4{X: 0.24, Y: 0.18, Z: 0.14, W: 1}, roughness: 0.94, metallic: 0.0},
			screenGlow:        mallMatDef{color: math3d.Vec4{X: 0.40, Y: 0.94, Z: 1.00, W: 1}, roughness: 0.16, metallic: 0.0, emissive: math3d.Vec3{X: 0.42, Y: 1.45, Z: 1.70}},
			neonSign:          mallMatDef{color: math3d.Vec4{X: 1.00, Y: 0.32, Z: 0.76, W: 1}, roughness: 0.14, metallic: 0.0, emissive: math3d.Vec3{X: 2.15, Y: 0.38, Z: 1.38}},
			skyZenith:         "#1b1235",
			skyHorizon:        "#5c2a6b",
			skyGround:         "#1a1428",
			ambientHex:        "#b88ed4",
			fogHex:            "#3e2454",
			keyHex:            "#ffd8f0",
			rimHex:            "#4ae8ff",
			pointHex:          "#ff4db8",
			ambInt:            0.46,
			iblInt:            0.52,
			keyInt:            1.85,
			rimInt:            0.95,
			pointInt:          2.10,
			fogDensity:        0.012,
			exposure:          1.06,
		}, true
	case MallStyleModernTerrazzo:
		return mallPalette{
			terrazzoStone:     mallMatDef{color: math3d.Vec4{X: 0.90, Y: 0.89, Z: 0.86, W: 1}, roughness: 0.22, metallic: 0.02},
			darkGranite:       mallMatDef{color: math3d.Vec4{X: 0.22, Y: 0.24, Z: 0.27, W: 1}, roughness: 0.38, metallic: 0.06},
			brushedMetal:      mallMatDef{color: math3d.Vec4{X: 0.74, Y: 0.76, Z: 0.79, W: 1}, roughness: 0.30, metallic: 0.88},
			brassTrim:         mallMatDef{color: math3d.Vec4{X: 0.78, Y: 0.66, Z: 0.42, W: 1}, roughness: 0.30, metallic: 0.86},
			displayGlass:      mallMatDef{color: math3d.Vec4{X: 0.78, Y: 0.90, Z: 0.94, W: 0.42}, roughness: 0.08, metallic: 0.06},
			fountainWater:     mallMatDef{color: math3d.Vec4{X: 0.32, Y: 0.74, Z: 0.82, W: 0.58}, roughness: 0.06, metallic: 0.04},
			slattedWood:       mallMatDef{color: math3d.Vec4{X: 0.68, Y: 0.53, Z: 0.36, W: 1}, roughness: 0.62, metallic: 0.0},
			moldedPlastic:     mallMatDef{color: math3d.Vec4{X: 0.92, Y: 0.93, Z: 0.94, W: 1}, roughness: 0.36, metallic: 0.0},
			conveyorRubber:    mallMatDef{color: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.16, W: 1}, roughness: 0.84, metallic: 0.02},
			retailFabric:      mallMatDef{color: math3d.Vec4{X: 0.22, Y: 0.38, Z: 0.56, W: 1}, roughness: 0.80, metallic: 0.0},
			ornamentalFoliage: mallMatDef{color: math3d.Vec4{X: 0.20, Y: 0.48, Z: 0.24, W: 1}, roughness: 0.64, metallic: 0.0},
			planterSoil:       mallMatDef{color: math3d.Vec4{X: 0.26, Y: 0.22, Z: 0.18, W: 1}, roughness: 0.94, metallic: 0.0},
			screenGlow:        mallMatDef{color: math3d.Vec4{X: 0.88, Y: 0.96, Z: 1.00, W: 1}, roughness: 0.14, metallic: 0.0, emissive: math3d.Vec3{X: 1.15, Y: 1.38, Z: 1.62}},
			neonSign:          mallMatDef{color: math3d.Vec4{X: 0.98, Y: 0.96, Z: 0.92, W: 1}, roughness: 0.16, metallic: 0.0, emissive: math3d.Vec3{X: 1.48, Y: 1.44, Z: 1.32}},
			skyZenith:         "#5c8ec4",
			skyHorizon:        "#e4eef5",
			skyGround:         "#6c747a",
			ambientHex:        "#d8e4ec",
			fogHex:            "#e4ecf2",
			keyHex:            "#fffcf5",
			rimHex:            "#b8d8f0",
			pointHex:          "#fff2dc",
			ambInt:            0.56,
			iblInt:            0.66,
			keyInt:            2.40,
			rimInt:            0.72,
			pointInt:          1.45,
			fogDensity:        0.006,
			exposure:          1.04,
		}, true
	case MallStyleLuxuryBrass:
		return mallPalette{
			terrazzoStone:     mallMatDef{color: math3d.Vec4{X: 0.94, Y: 0.91, Z: 0.84, W: 1}, roughness: 0.16, metallic: 0.03},
			darkGranite:       mallMatDef{color: math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.11, W: 1}, roughness: 0.22, metallic: 0.08},
			brushedMetal:      mallMatDef{color: math3d.Vec4{X: 0.56, Y: 0.54, Z: 0.50, W: 1}, roughness: 0.26, metallic: 0.90},
			brassTrim:         mallMatDef{color: math3d.Vec4{X: 0.88, Y: 0.70, Z: 0.30, W: 1}, roughness: 0.20, metallic: 0.95},
			displayGlass:      mallMatDef{color: math3d.Vec4{X: 0.92, Y: 0.90, Z: 0.82, W: 0.40}, roughness: 0.06, metallic: 0.08},
			fountainWater:     mallMatDef{color: math3d.Vec4{X: 0.24, Y: 0.62, Z: 0.66, W: 0.60}, roughness: 0.06, metallic: 0.05},
			slattedWood:       mallMatDef{color: math3d.Vec4{X: 0.34, Y: 0.22, Z: 0.14, W: 1}, roughness: 0.48, metallic: 0.0},
			moldedPlastic:     mallMatDef{color: math3d.Vec4{X: 0.82, Y: 0.76, Z: 0.66, W: 1}, roughness: 0.32, metallic: 0.04},
			conveyorRubber:    mallMatDef{color: math3d.Vec4{X: 0.11, Y: 0.10, Z: 0.10, W: 1}, roughness: 0.80, metallic: 0.02},
			retailFabric:      mallMatDef{color: math3d.Vec4{X: 0.46, Y: 0.12, Z: 0.18, W: 1}, roughness: 0.74, metallic: 0.02},
			ornamentalFoliage: mallMatDef{color: math3d.Vec4{X: 0.14, Y: 0.38, Z: 0.20, W: 1}, roughness: 0.58, metallic: 0.0},
			planterSoil:       mallMatDef{color: math3d.Vec4{X: 0.18, Y: 0.15, Z: 0.12, W: 1}, roughness: 0.92, metallic: 0.0},
			screenGlow:        mallMatDef{color: math3d.Vec4{X: 1.00, Y: 0.94, Z: 0.80, W: 1}, roughness: 0.14, metallic: 0.0, emissive: math3d.Vec3{X: 1.42, Y: 1.24, Z: 0.86}},
			neonSign:          mallMatDef{color: math3d.Vec4{X: 1.00, Y: 0.86, Z: 0.52, W: 1}, roughness: 0.16, metallic: 0.0, emissive: math3d.Vec3{X: 1.85, Y: 1.40, Z: 0.68}},
			skyZenith:         "#26222c",
			skyHorizon:        "#6e5e4e",
			skyGround:         "#241f1a",
			ambientHex:        "#d8c6a8",
			fogHex:            "#4a4036",
			keyHex:            "#fff0d2",
			rimHex:            "#e8c488",
			pointHex:          "#ffd48c",
			ambInt:            0.48,
			iblInt:            0.64,
			keyInt:            2.15,
			rimInt:            0.84,
			pointInt:          1.85,
			fogDensity:        0.008,
			exposure:          1.02,
		}, true
	case MallStyleAbandonedMall:
		return mallPalette{
			terrazzoStone:     mallMatDef{color: math3d.Vec4{X: 0.62, Y: 0.60, Z: 0.54, W: 1}, roughness: 0.76, metallic: 0.02},
			darkGranite:       mallMatDef{color: math3d.Vec4{X: 0.20, Y: 0.20, Z: 0.18, W: 1}, roughness: 0.82, metallic: 0.04},
			brushedMetal:      mallMatDef{color: math3d.Vec4{X: 0.44, Y: 0.45, Z: 0.42, W: 1}, roughness: 0.64, metallic: 0.68},
			brassTrim:         mallMatDef{color: math3d.Vec4{X: 0.48, Y: 0.42, Z: 0.24, W: 1}, roughness: 0.68, metallic: 0.62},
			displayGlass:      mallMatDef{color: math3d.Vec4{X: 0.56, Y: 0.62, Z: 0.58, W: 0.58}, roughness: 0.42, metallic: 0.04},
			fountainWater:     mallMatDef{color: math3d.Vec4{X: 0.24, Y: 0.36, Z: 0.28, W: 0.74}, roughness: 0.36, metallic: 0.02},
			slattedWood:       mallMatDef{color: math3d.Vec4{X: 0.42, Y: 0.35, Z: 0.26, W: 1}, roughness: 0.88, metallic: 0.0},
			moldedPlastic:     mallMatDef{color: math3d.Vec4{X: 0.64, Y: 0.60, Z: 0.48, W: 1}, roughness: 0.72, metallic: 0.0},
			conveyorRubber:    mallMatDef{color: math3d.Vec4{X: 0.16, Y: 0.15, Z: 0.14, W: 1}, roughness: 0.92, metallic: 0.0},
			retailFabric:      mallMatDef{color: math3d.Vec4{X: 0.46, Y: 0.36, Z: 0.34, W: 1}, roughness: 0.92, metallic: 0.0},
			ornamentalFoliage: mallMatDef{color: math3d.Vec4{X: 0.28, Y: 0.38, Z: 0.18, W: 1}, roughness: 0.82, metallic: 0.0},
			planterSoil:       mallMatDef{color: math3d.Vec4{X: 0.22, Y: 0.20, Z: 0.16, W: 1}, roughness: 0.96, metallic: 0.0},
			screenGlow:        mallMatDef{color: math3d.Vec4{X: 0.58, Y: 0.76, Z: 0.64, W: 1}, roughness: 0.34, metallic: 0.0, emissive: math3d.Vec3{X: 0.26, Y: 0.52, Z: 0.34}},
			neonSign:          mallMatDef{color: math3d.Vec4{X: 0.84, Y: 0.62, Z: 0.34, W: 1}, roughness: 0.32, metallic: 0.0, emissive: math3d.Vec3{X: 0.74, Y: 0.44, Z: 0.16}},
			skyZenith:         "#3a4240",
			skyHorizon:        "#7e867c",
			skyGround:         "#2a2e28",
			ambientHex:        "#8c9488",
			fogHex:            "#6e756c",
			keyHex:            "#d8dec8",
			rimHex:            "#7e9284",
			pointHex:          "#c49a5a",
			ambInt:            0.34,
			iblInt:            0.38,
			keyInt:            1.45,
			rimInt:            0.52,
			pointInt:          0.95,
			fogDensity:        0.022,
			exposure:          0.94,
		}, true
	default:
		return mallPalette{}, false
	}
}

type mallResolvedOpts struct {
	preset  string
	style   string
	palette mallPalette
	defDims mallDefaults
	width   float64
	depth   float64
	height  float64
	seed    int64
}

func mallResolveOptions(opts MallOptions) (mallResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultMallType
	}
	defDims, ok := mallDefaultDims(preset)
	if !ok {
		return mallResolvedOpts{}, fmt.Errorf("scene: unsupported mall type %q (want one of: %s)", opts.Type, strings.Join(MallTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultMallStyle
	}
	pal, ok := mallResolvePalette(style)
	if !ok {
		return mallResolvedOpts{}, fmt.Errorf("scene: unsupported mall style %q (want one of: %s)", opts.Style, strings.Join(MallStyles(), ", "))
	}

	if opts.Width < 0 || math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) {
		return mallResolvedOpts{}, fmt.Errorf("scene: mall width must be non-negative, got %v", opts.Width)
	}
	if opts.Depth < 0 || math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) {
		return mallResolvedOpts{}, fmt.Errorf("scene: mall depth must be non-negative, got %v", opts.Depth)
	}
	if opts.Height < 0 || math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) {
		return mallResolvedOpts{}, fmt.Errorf("scene: mall height must be non-negative, got %v", opts.Height)
	}

	w := opts.Width
	if w == 0 {
		w = defDims.width
	}
	d := opts.Depth
	if d == 0 {
		d = defDims.depth
	}
	h := opts.Height
	if h == 0 {
		h = defDims.height
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultMallSeed
	}

	return mallResolvedOpts{
		preset:  preset,
		style:   style,
		palette: pal,
		defDims: defDims,
		width:   w,
		depth:   d,
		height:  h,
		seed:    seed,
	}, nil
}

// Deterministic xorshift64* PRNG for shopping mall variations.
type mallRNG struct {
	state uint64
}

func mallNewRNG(seed int64) *mallRNG {
	s := uint64(seed) ^ 0x6a09e667f3bcc908
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mallRNG{state: s}
}

func (r *mallRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mallRNG) nextF() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mallRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.nextF()
}

// mallMeshBuilder accumulates indexed triangle geometry with world-scale UVs and outward unit normals.
type mallMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func mallNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mallCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mallSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mallClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mallTriplanarUV(p, n [3]float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	switch {
	case ay >= ax && ay >= az:
		return math3d.Vec2{X: float32(p[0]), Y: float32(p[2])}
	case ax >= ay && ax >= az:
		return math3d.Vec2{X: float32(p[2]), Y: float32(p[1])}
	default:
		return math3d.Vec2{X: float32(p[0]), Y: float32(p[1])}
	}
}

func (b *mallMeshBuilder) addVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.uv = append(b.uv, uv)
	return id
}

func (b *mallMeshBuilder) addTri(p0, p1, p2, n [3]float64) {
	nn := mallNormalize3(n)
	i0 := b.addVertex(p0, nn, mallTriplanarUV(p0, nn))
	i1 := b.addVertex(p1, nn, mallTriplanarUV(p1, nn))
	i2 := b.addVertex(p2, nn, mallTriplanarUV(p2, nn))
	b.idx = append(b.idx, i0, i1, i2)
}

func (b *mallMeshBuilder) addQuad(p0, p1, p2, p3, n [3]float64) {
	nn := mallNormalize3(n)
	i0 := b.addVertex(p0, nn, mallTriplanarUV(p0, nn))
	i1 := b.addVertex(p1, nn, mallTriplanarUV(p1, nn))
	i2 := b.addVertex(p2, nn, mallTriplanarUV(p2, nn))
	i3 := b.addVertex(p3, nn, mallTriplanarUV(p3, nn))
	b.idx = append(b.idx, i0, i1, i2, i0, i2, i3)
}

func (b *mallMeshBuilder) addBox(x0, x1, y0, y1, z0, z1 float64) {
	if x1 <= x0+1e-7 || y1 <= y0+1e-7 || z1 <= z0+1e-7 {
		return
	}
	b.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0})
	b.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0})
	b.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1})
	b.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1})
	b.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0})
	b.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0})
}

func (b *mallMeshBuilder) addOrientedBox(center, size [3]float64, pitch, yaw, roll float64) {
	if size[0] <= 1e-7 || size[1] <= 1e-7 || size[2] <= 1e-7 {
		return
	}
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	cr, sr := math.Cos(roll), math.Sin(roll)

	rot := func(x, y, z float64) [3]float64 {
		x1 := x*cr - y*sr
		y1 := x*sr + y*cr
		z1 := z
		y2 := y1*cp - z1*sp
		z2 := y1*sp + z1*cp
		x2 := x1
		x3 := x2*cy + z2*sy
		z3 := -x2*sy + z2*cy
		return [3]float64{x3, y2, z3}
	}
	xf := func(lx, ly, lz float64) [3]float64 {
		r := rot(lx, ly, lz)
		return [3]float64{center[0] + r[0], center[1] + r[1], center[2] + r[2]}
	}
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	b.addQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), rot(0, 1, 0))
	b.addQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), rot(0, -1, 0))
	b.addQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), rot(0, 0, 1))
	b.addQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), rot(0, 0, -1))
	b.addQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), rot(1, 0, 0))
	b.addQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), rot(-1, 0, 0))
}

func (b *mallMeshBuilder) addCylinderY(cx, cz, y0, y1, rBot, rTop float64, segs int) {
	if y1 <= y0+1e-7 || (rBot <= 1e-7 && rTop <= 1e-7) || segs < 3 {
		return
	}
	dy := y1 - y0
	slope := (rBot - rTop) / dy
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		pb0 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		pb1 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		pt0 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}
		pt1 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}

		n0 := mallNormalize3([3]float64{c0, slope, s0})
		n1 := mallNormalize3([3]float64{c1, slope, s1})

		if rBot > 1e-7 && rTop > 1e-7 {
			i0 := b.addVertex(pb0, n0, mallTriplanarUV(pb0, n0))
			i1 := b.addVertex(pt0, n0, mallTriplanarUV(pt0, n0))
			i2 := b.addVertex(pt1, n1, mallTriplanarUV(pt1, n1))
			i3 := b.addVertex(pb1, n1, mallTriplanarUV(pb1, n1))
			b.idx = append(b.idx, i0, i1, i2, i0, i2, i3)
		} else if rBot > 1e-7 {
			nm := mallNormalize3([3]float64{0.5 * (c0 + c1), slope, 0.5 * (s0 + s1)})
			b.addTri(pb0, pt0, pb1, nm)
		} else {
			nm := mallNormalize3([3]float64{0.5 * (c0 + c1), slope, 0.5 * (s0 + s1)})
			b.addTri(pt0, pt1, pb0, nm)
		}

		if rTop > 1e-7 {
			b.addTri([3]float64{cx, y1, cz}, pt1, pt0, [3]float64{0, 1, 0})
		}
		if rBot > 1e-7 {
			b.addTri([3]float64{cx, y0, cz}, pb0, pb1, [3]float64{0, -1, 0})
		}
	}
}

// addRingY emits a closed hollow ring extruded vertically from y0 to y1 across [startAng, endAng].
func (b *mallMeshBuilder) addRingY(cx, cz, y0, y1, innerR, outerR, startAng, endAng float64, segs int) {
	if y1 <= y0+1e-7 || outerR <= innerR+1e-7 || segs < 1 {
		return
	}
	full := math.Abs((endAng-startAng)-2.0*math.Pi) < 1e-5
	for i := range segs {
		a0 := startAng + (endAng-startAng)*float64(i)/float64(segs)
		a1 := startAng + (endAng-startAng)*float64(i+1)/float64(segs)
		am := 0.5 * (a0 + a1)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(am), math.Sin(am)

		in0B := [3]float64{cx + innerR*c0, y0, cz + innerR*s0}
		in1B := [3]float64{cx + innerR*c1, y0, cz + innerR*s1}
		out0B := [3]float64{cx + outerR*c0, y0, cz + outerR*s0}
		out1B := [3]float64{cx + outerR*c1, y0, cz + outerR*s1}

		in0T := [3]float64{cx + innerR*c0, y1, cz + innerR*s0}
		in1T := [3]float64{cx + innerR*c1, y1, cz + innerR*s1}
		out0T := [3]float64{cx + outerR*c0, y1, cz + outerR*s0}
		out1T := [3]float64{cx + outerR*c1, y1, cz + outerR*s1}

		// Top and bottom annular caps
		b.addQuad(in0T, in1T, out1T, out0T, [3]float64{0, 1, 0})
		b.addQuad(out0B, out1B, in1B, in0B, [3]float64{0, -1, 0})
		// Outer and inner walls
		b.addQuad(out0B, out0T, out1T, out1B, [3]float64{cm, 0, sm})
		b.addQuad(in1B, in1T, in0T, in0B, [3]float64{-cm, 0, -sm})

		if !full && i == 0 {
			capN := [3]float64{s0, 0, -c0}
			b.addQuad(in0B, out0B, out0T, in0T, capN)
		}
		if !full && i == segs-1 {
			capN := [3]float64{-s1, 0, c1}
			b.addQuad(out1B, in1B, in1T, out1T, capN)
		}
	}
}

func (b *mallMeshBuilder) addCylinderSegment(p0, p1 [3]float64, r0, r1 float64, segs int) {
	axis := mallSub3(p1, p0)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < 1e-7 || (r0 <= 1e-7 && r1 <= 1e-7) || segs < 3 {
		return
	}
	dir := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	uAxis := mallNormalize3(mallCross3(up, dir))
	vAxis := mallNormalize3(mallCross3(dir, uAxis))
	slope := (r0 - r1) / length

	ringPt := func(base [3]float64, r, ang float64) ([3]float64, [3]float64) {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := [3]float64{
			ca*uAxis[0] + sa*vAxis[0],
			ca*uAxis[1] + sa*vAxis[1],
			ca*uAxis[2] + sa*vAxis[2],
		}
		p := [3]float64{base[0] + r*rad[0], base[1] + r*rad[1], base[2] + r*rad[2]}
		n := mallNormalize3([3]float64{rad[0] + slope*dir[0], rad[1] + slope*dir[1], rad[2] + slope*dir[2]})
		return p, n
	}

	negDir := [3]float64{-dir[0], -dir[1], -dir[2]}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		b0, nb0 := ringPt(p0, r0, a0)
		b1, nb1 := ringPt(p0, r0, a1)
		t0, nt0 := ringPt(p1, r1, a0)
		t1, nt1 := ringPt(p1, r1, a1)

		if r0 > 1e-7 && r1 > 1e-7 {
			i0 := b.addVertex(b0, nb0, mallTriplanarUV(b0, nb0))
			i1 := b.addVertex(b1, nb1, mallTriplanarUV(b1, nb1))
			i2 := b.addVertex(t1, nt1, mallTriplanarUV(t1, nt1))
			i3 := b.addVertex(t0, nt0, mallTriplanarUV(t0, nt0))
			b.idx = append(b.idx, i0, i1, i2, i0, i2, i3)
		} else if r0 > 1e-7 {
			b.addTri(b0, b1, t0, mallCross3(mallSub3(b1, b0), mallSub3(t0, b0)))
		} else {
			b.addTri(t0, b0, t1, mallCross3(mallSub3(b0, t0), mallSub3(t1, t0)))
		}

		if r0 > 1e-7 {
			b.addTri(p0, b1, b0, negDir)
		}
		if r1 > 1e-7 {
			b.addTri(p1, t0, t1, dir)
		}
	}
}

func (b *mallMeshBuilder) addEllipsoid(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 || rings < 2 || segs < 3 {
		return
	}
	pt := func(phi, theta float64) ([3]float64, [3]float64) {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		p := [3]float64{cx + rx*sp*ct, cy + ry*cp, cz + rz*sp*st}
		n := mallNormalize3([3]float64{(sp * ct) / rx, cp / ry, (sp * st) / rz})
		return p, n
	}
	for r := range rings {
		p0 := math.Pi * float64(r) / float64(rings)
		p1 := math.Pi * float64(r+1) / float64(rings)
		for s := range segs {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			v00, n00 := pt(p0, t0)
			v01, n01 := pt(p0, t1)
			v10, n10 := pt(p1, t0)
			v11, n11 := pt(p1, t1)
			if r == 0 {
				i0 := b.addVertex(v00, n00, mallTriplanarUV(v00, n00))
				i1 := b.addVertex(v11, n11, mallTriplanarUV(v11, n11))
				i2 := b.addVertex(v10, n10, mallTriplanarUV(v10, n10))
				b.idx = append(b.idx, i0, i1, i2)
			} else if r == rings-1 {
				i0 := b.addVertex(v00, n00, mallTriplanarUV(v00, n00))
				i1 := b.addVertex(v01, n01, mallTriplanarUV(v01, n01))
				i2 := b.addVertex(v10, n10, mallTriplanarUV(v10, n10))
				b.idx = append(b.idx, i0, i1, i2)
			} else {
				i0 := b.addVertex(v00, n00, mallTriplanarUV(v00, n00))
				i1 := b.addVertex(v01, n01, mallTriplanarUV(v01, n01))
				i2 := b.addVertex(v11, n11, mallTriplanarUV(v11, n11))
				i3 := b.addVertex(v10, n10, mallTriplanarUV(v10, n10))
				b.idx = append(b.idx, i0, i1, i2, i0, i2, i3)
			}
		}
	}
}

func (b *mallMeshBuilder) translate(dx, dy, dz float64) {
	fdx, fdy, fdz := float32(dx), float32(dy), float32(dz)
	for i := range b.pos {
		b.pos[i].X += fdx
		b.pos[i].Y += fdy
		b.pos[i].Z += fdz
	}
}

func (b *mallMeshBuilder) rotateY(yaw float64) {
	if math.Abs(yaw) < 1e-9 {
		return
	}
	c, s := math.Cos(yaw), math.Sin(yaw)
	for i := range b.pos {
		x, z := float64(b.pos[i].X), float64(b.pos[i].Z)
		b.pos[i].X = float32(x*c + z*s)
		b.pos[i].Z = float32(-x*s + z*c)
		nx, nz := float64(b.nrm[i].X), float64(b.nrm[i].Z)
		b.nrm[i].X = float32(nx*c + nz*s)
		b.nrm[i].Z = float32(-nx*s + nz*c)
	}
}

func (b *mallMeshBuilder) appendFrom(src *mallMeshBuilder) {
	if len(src.pos) == 0 {
		return
	}
	base := uint32(len(b.pos))
	b.pos = append(b.pos, src.pos...)
	b.nrm = append(b.nrm, src.nrm...)
	b.uv = append(b.uv, src.uv...)
	for _, id := range src.idx {
		b.idx = append(b.idx, base+id)
	}
}

func (b *mallMeshBuilder) scaleShift(sx, sy, sz, dy float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.pos {
		b.pos[i].X = float32(float64(b.pos[i].X) * sx)
		b.pos[i].Y = float32(float64(b.pos[i].Y)*sy + dy)
		b.pos[i].Z = float32(float64(b.pos[i].Z) * sz)

		n := mallNormalize3([3]float64{
			float64(b.nrm[i].X) * invX,
			float64(b.nrm[i].Y) * invY,
			float64(b.nrm[i].Z) * invZ,
		})
		b.nrm[i] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	}
}

type mallBuilderSet struct {
	terrazzoStone     mallMeshBuilder
	darkGranite       mallMeshBuilder
	brushedMetal      mallMeshBuilder
	brassTrim         mallMeshBuilder
	displayGlass      mallMeshBuilder
	fountainWater     mallMeshBuilder
	slattedWood       mallMeshBuilder
	moldedPlastic     mallMeshBuilder
	conveyorRubber    mallMeshBuilder
	retailFabric      mallMeshBuilder
	ornamentalFoliage mallMeshBuilder
	planterSoil       mallMeshBuilder
	screenGlow        mallMeshBuilder
	neonSign          mallMeshBuilder
}

func mallAllBuilders(bs *mallBuilderSet) []*mallMeshBuilder {
	return []*mallMeshBuilder{
		&bs.terrazzoStone,
		&bs.darkGranite,
		&bs.brushedMetal,
		&bs.brassTrim,
		&bs.displayGlass,
		&bs.fountainWater,
		&bs.slattedWood,
		&bs.moldedPlastic,
		&bs.conveyorRubber,
		&bs.retailFabric,
		&bs.ornamentalFoliage,
		&bs.planterSoil,
		&bs.screenGlow,
		&bs.neonSign,
	}
}

func mallBoundsY(bs *mallBuilderSet) (float64, float64) {
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, b := range mallAllBuilders(bs) {
		for _, p := range b.pos {
			y := float64(p.Y)
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	return minY, maxY
}

func mallMergePlaced(dst, src *mallBuilderSet, yaw, dx, dy, dz float64) {
	dstList := mallAllBuilders(dst)
	srcList := mallAllBuilders(src)
	for i := range dstList {
		srcList[i].rotateY(yaw)
		srcList[i].translate(dx, dy, dz)
		dstList[i].appendFrom(srcList[i])
	}
}

// mallAddPalmPlant builds an indoor ornamental palm/ficus plant rooted at (cx, yBase, cz).
func mallAddPalmPlant(bs *mallBuilderSet, cx, yBase, cz, height float64, fronds int, rng *mallRNG) {
	if height <= 0.25 {
		return
	}
	// Tapered ringed trunk in 3 gently leaning segments
	leanX := rng.rangeF(-0.08, 0.08) * height
	leanZ := rng.rangeF(-0.08, 0.08) * height
	p0 := [3]float64{cx, yBase, cz}
	p1 := [3]float64{cx + leanX*0.35, yBase + height*0.34, cz + leanZ*0.35}
	p2 := [3]float64{cx + leanX*0.75, yBase + height*0.66, cz + leanZ*0.75}
	p3 := [3]float64{cx + leanX, yBase + height*0.86, cz + leanZ}
	rBase := max(0.032, height*0.042)
	bs.slattedWood.addCylinderSegment(p0, p1, rBase, rBase*0.82, 8)
	bs.slattedWood.addCylinderSegment(p1, p2, rBase*0.82, rBase*0.64, 8)
	bs.slattedWood.addCylinderSegment(p2, p3, rBase*0.64, rBase*0.44, 8)

	// Crown foliage cluster + arching palm fronds
	bs.ornamentalFoliage.addEllipsoid(p3[0], p3[1]+0.05, p3[2], rBase*2.0, rBase*1.4, rBase*2.0, 5, 8)
	if fronds < 5 {
		fronds = 5
	}
	baseYaw := rng.rangeF(0, 2*math.Pi)
	for i := range fronds {
		ang := baseYaw + 2.0*math.Pi*float64(i)/float64(fronds) + rng.rangeF(-0.14, 0.14)
		flen := height * rng.rangeF(0.38, 0.54)
		rise := height * rng.rangeF(0.14, 0.24)
		ca, sa := math.Cos(ang), math.Sin(ang)

		mid := [3]float64{p3[0] + ca*flen*0.52, p3[1] + rise, p3[2] + sa*flen*0.52}
		tip := [3]float64{p3[0] + ca*flen, p3[1] + rise*0.35, p3[2] + sa*flen}

		bs.ornamentalFoliage.addCylinderSegment(p3, mid, 0.014, 0.010, 5)
		bs.ornamentalFoliage.addCylinderSegment(mid, tip, 0.010, 0.005, 5)

		// Frond blade leaflets as angled slim ellipsoids/boxes along the stem
		bladeW := max(0.06, flen*0.26)
		bs.ornamentalFoliage.addOrientedBox(
			[3]float64{0.5 * (p3[0] + mid[0]), 0.5*(p3[1]+mid[1]) + 0.01, 0.5 * (p3[2] + mid[2])},
			[3]float64{flen * 0.46, 0.018, bladeW},
			0, -ang, 0.28,
		)
		bs.ornamentalFoliage.addOrientedBox(
			[3]float64{0.5 * (mid[0] + tip[0]), 0.5*(mid[1]+tip[1]) + 0.005, 0.5 * (mid[2] + tip[2])},
			[3]float64{flen * 0.44, 0.016, bladeW * 0.78},
			0, -ang, -0.34,
		)
	}
}

// mallAddFicusShrub builds a compact ornamental mall bush/ficus cluster rooted at (cx, yBase, cz).
func mallAddFicusShrub(bs *mallBuilderSet, cx, yBase, cz, radius float64, rng *mallRNG) {
	bs.slattedWood.addCylinderY(cx, cz, yBase, yBase+radius*0.65, radius*0.14, radius*0.09, 6)
	bs.ornamentalFoliage.addEllipsoid(cx, yBase+radius*0.85, cz, radius*0.95, radius*0.72, radius*0.95, 6, 10)
	for i := range 4 {
		a := float64(i)*0.5*math.Pi + rng.rangeF(-0.3, 0.3)
		ox := math.Cos(a) * radius * 0.48
		oz := math.Sin(a) * radius * 0.48
		bs.ornamentalFoliage.addEllipsoid(cx+ox, yBase+radius*0.62, cz+oz, radius*0.56, radius*0.46, radius*0.56, 5, 8)
	}
}

// Preset 1: glass-kiosk (octagonal retail mall island kiosk with translucent display counters,
// merchandise boxes, and illuminated canopy sign crown).
func mallBuildGlassKiosk(bs *mallBuilderSet, w, d, h float64, rng *mallRNG) {
	outerR := 0.5 * min(w, d) * 0.94
	innerR := outerR - 0.56
	plinthH := 0.10
	counterH := 0.88
	glassTop := 1.24
	canopyBot := h - 0.52
	canopyTop := h - 0.10

	// Grounded octagonal terrazzo plinth + dark granite toe-kick
	bs.darkGranite.addCylinderY(0, 0, 0, plinthH*0.55, outerR+0.04, outerR+0.04, 8)
	bs.terrazzoStone.addCylinderY(0, 0, plinthH*0.55, plinthH, outerR, outerR, 8)

	// 7 of 8 octagonal counter bays closed (side 0 at +X/+Z left open as staff entry)
	for side := 1; side < 8; side++ {
		a0 := 2.0 * math.Pi * float64(side) / 8.0
		a1 := 2.0 * math.Pi * float64(side+1) / 8.0
		am := 0.5 * (a0 + a1)
		cm, sm := math.Cos(am), math.Sin(am)
		chord := 2.0 * outerR * math.Sin(math.Pi/8.0)
		midR := 0.5 * (outerR + innerR)
		cx, cz := midR*cm, midR*sm
		yaw := -am + math.Pi*0.5

		// Lower solid counter body (terrazzo) + recessed wood accent fascia
		bs.terrazzoStone.addOrientedBox(
			[3]float64{cx, 0.5 * (plinthH + counterH), cz},
			[3]float64{chord * 0.90, counterH - plinthH, outerR - innerR},
			0, yaw, 0,
		)
		bs.slattedWood.addOrientedBox(
			[3]float64{(outerR - 0.02) * cm, 0.5 * (plinthH + counterH), (outerR - 0.02) * sm},
			[3]float64{chord * 0.72, (counterH - plinthH) * 0.68, 0.04},
			0, yaw, 0,
		)
		// Dark granite counter deck lip
		bs.darkGranite.addOrientedBox(
			[3]float64{cx, counterH + 0.02, cz},
			[3]float64{chord * 0.92, 0.04, (outerR - innerR) + 0.04},
			0, yaw, 0,
		)

		// Translucent glass display vitrine on top of the counter
		vitH := glassTop - (counterH + 0.04)
		vitMidY := counterH + 0.04 + vitH*0.5
		bs.displayGlass.addOrientedBox(
			[3]float64{(outerR - 0.03) * cm, vitMidY, (outerR - 0.03) * sm},
			[3]float64{chord * 0.86, vitH, 0.025},
			0, yaw, 0,
		)
		bs.displayGlass.addOrientedBox(
			[3]float64{cx, glassTop - 0.012, cz},
			[3]float64{chord * 0.86, 0.024, (outerR - innerR) * 0.92},
			0, yaw, 0,
		)
		// Brass top rail along vitrine front edge
		bs.brassTrim.addOrientedBox(
			[3]float64{(outerR - 0.02) * cm, glassTop + 0.015, (outerR - 0.02) * sm},
			[3]float64{chord * 0.92, 0.03, 0.04},
			0, yaw, 0,
		)

		// Merchandise display boxes inside each glass vitrine
		for m := -1; m <= 1; m++ {
			along := float64(m) * chord * 0.24
			tx, tz := -sm*along, cm*along
			boxH := rng.rangeF(0.11, 0.22)
			boxW := rng.rangeF(0.14, 0.22)
			boxD := rng.rangeF(0.12, 0.20)
			target := &bs.moldedPlastic
			if (side+m)&1 == 0 {
				target = &bs.retailFabric
			}
			target.addOrientedBox(
				[3]float64{cx + tx, counterH + 0.04 + boxH*0.5, cz + tz},
				[3]float64{boxW, boxH, boxD},
				0, yaw+rng.rangeF(-0.18, 0.18), 0,
			)
		}
	}

	// 4 brushed-metal & brass structural corner columns supporting the canopy
	for c := range 4 {
		ang := 2.0*math.Pi*float64(c*2)/8.0 + math.Pi/8.0
		colR := outerR - 0.12
		px, pz := colR*math.Cos(ang), colR*math.Sin(ang)
		bs.brushedMetal.addCylinderY(px, pz, plinthH, canopyBot, 0.048, 0.044, 10)
		bs.brassTrim.addCylinderY(px, pz, plinthH, plinthH+0.12, 0.068, 0.062, 10)
		bs.brassTrim.addCylinderY(px, pz, canopyBot-0.10, canopyBot, 0.064, 0.068, 10)
	}

	// Central island POS pedestal & glowing touchscreen inside the kiosk
	bs.darkGranite.addBox(-0.34, 0.34, plinthH, plinthH+0.84, -0.26, 0.26)
	bs.brushedMetal.addCylinderY(0, 0, plinthH+0.84, plinthH+1.06, 0.032, 0.028, 8)
	bs.brushedMetal.addOrientedBox([3]float64{0, plinthH + 1.15, 0.02}, [3]float64{0.34, 0.24, 0.04}, -0.35, 0, 0)
	bs.screenGlow.addOrientedBox([3]float64{0, plinthH + 1.15, 0.042}, [3]float64{0.29, 0.19, 0.012}, -0.35, 0, 0)

	// Octagonal suspended canopy fascia + illuminated neon sign crown + glowing soffit ring
	bs.brushedMetal.addRingY(0, 0, canopyBot, canopyTop, innerR*0.65, outerR+0.12, 0, 2*math.Pi, 8)
	bs.brassTrim.addRingY(0, 0, canopyTop, canopyTop+0.08, innerR*0.62, outerR+0.16, 0, 2*math.Pi, 8)
	bs.brassTrim.addRingY(0, 0, canopyBot-0.04, canopyBot, outerR+0.02, outerR+0.15, 0, 2*math.Pi, 8)
	// Emissive canopy neon crown band
	bs.neonSign.addRingY(0, 0, canopyBot+0.10, canopyTop-0.10, outerR+0.11, outerR+0.15, 0, 2*math.Pi, 8)
	// Emissive soffit under-canopy downlight band
	bs.screenGlow.addRingY(0, 0, canopyBot-0.015, canopyBot+0.01, innerR*0.72, outerR-0.04, 0, 2*math.Pi, 8)
}

// mallAddMannequin builds a stylized articulated fashion display mannequin standing at (cx, yBase, cz).
func mallAddMannequin(bs *mallBuilderSet, cx, yBase, cz, scale, yaw float64, rng *mallRNG) {
	var m mallBuilderSet

	// Weighted brushed-metal stand base and waist support rod
	m.brushedMetal.addCylinderY(0, 0, 0, 0.03*scale, 0.22*scale, 0.20*scale, 12)
	m.brushedMetal.addCylinderY(0, -0.06*scale, 0.03*scale, 0.96*scale, 0.014*scale, 0.014*scale, 8)

	// Legs (slight contrapposto stance)
	hipY := 0.92 * scale
	kneeY := 0.50 * scale
	m.moldedPlastic.addCylinderSegment([3]float64{-0.09 * scale, 0.04 * scale, 0.03 * scale}, [3]float64{-0.09 * scale, kneeY, 0.02 * scale}, 0.040*scale, 0.052*scale, 10)
	m.moldedPlastic.addCylinderSegment([3]float64{-0.09 * scale, kneeY, 0.02 * scale}, [3]float64{-0.08 * scale, hipY, 0}, 0.052*scale, 0.068*scale, 10)
	m.moldedPlastic.addCylinderSegment([3]float64{0.10 * scale, 0.04 * scale, -0.04 * scale}, [3]float64{0.10 * scale, kneeY, -0.01 * scale}, 0.040*scale, 0.052*scale, 10)
	m.moldedPlastic.addCylinderSegment([3]float64{0.10 * scale, kneeY, -0.01 * scale}, [3]float64{0.08 * scale, hipY, 0}, 0.052*scale, 0.068*scale, 10)

	// Sculpted pelvis, waist, chest torso
	m.moldedPlastic.addEllipsoid(0, hipY+0.04*scale, 0, 0.15*scale, 0.10*scale, 0.10*scale, 6, 10)
	m.moldedPlastic.addCylinderY(0, 0, hipY+0.04*scale, 1.16*scale, 0.12*scale, 0.105*scale, 10)
	m.moldedPlastic.addCylinderY(0, 0, 1.16*scale, 1.42*scale, 0.105*scale, 0.165*scale, 12)
	m.moldedPlastic.addEllipsoid(0, 1.40*scale, 0, 0.18*scale, 0.08*scale, 0.11*scale, 6, 10)

	// Boutique garment silhouette (draped dress/coat + brass belt)
	m.retailFabric.addCylinderY(0, 0, 0.64*scale, 1.06*scale, 0.24*scale, 0.125*scale, 14)
	m.retailFabric.addCylinderY(0, 0, 1.06*scale, 1.41*scale, 0.122*scale, 0.178*scale, 14)
	m.brassTrim.addCylinderY(0, 0, 1.04*scale, 1.09*scale, 0.132*scale, 0.132*scale, 14)

	// Articulated arms with slight seeded pose variation
	armLift := rng.rangeF(-0.04, 0.08) * scale
	shL := [3]float64{-0.19 * scale, 1.39 * scale, 0}
	elL := [3]float64{-0.26 * scale, 1.14*scale + armLift, 0.04 * scale}
	hdL := [3]float64{-0.20 * scale, 0.94*scale + armLift, 0.11 * scale}
	m.moldedPlastic.addCylinderSegment(shL, elL, 0.042*scale, 0.034*scale, 8)
	m.moldedPlastic.addCylinderSegment(elL, hdL, 0.034*scale, 0.026*scale, 8)

	shR := [3]float64{0.19 * scale, 1.39 * scale, 0}
	elR := [3]float64{0.25 * scale, 1.13 * scale, -0.02 * scale}
	hdR := [3]float64{0.22 * scale, 0.88 * scale, 0.05 * scale}
	m.moldedPlastic.addCylinderSegment(shR, elR, 0.042*scale, 0.034*scale, 8)
	m.moldedPlastic.addCylinderSegment(elR, hdR, 0.034*scale, 0.026*scale, 8)

	// Neck & stylized featureless mannequin head
	m.moldedPlastic.addCylinderY(0, 0, 1.44*scale, 1.54*scale, 0.048*scale, 0.044*scale, 10)
	m.moldedPlastic.addEllipsoid(0, 1.65*scale, 0.01*scale, 0.088*scale, 0.115*scale, 0.098*scale, 8, 12)

	mallMergePlaced(bs, &m, yaw, cx, yBase, cz)
}

// Preset 2: mannequin-display (lit boutique plinth holding stylized articulated fashion display
// mannequin silhouettes and a freestanding clothing rack).
func mallBuildMannequinDisplay(bs *mallBuilderSet, w, d, h float64, rng *mallRNG) {
	halfW, halfD := w*0.5, d*0.5
	plinthH := 0.22

	// Stepped boutique display plinth with recessed glowing perimeter uplight strip
	bs.darkGranite.addBox(-halfW, halfW, 0, 0.06, -halfD, halfD)
	bs.screenGlow.addBox(-halfW+0.03, halfW-0.03, 0.06, 0.095, -halfD+0.03, halfD-0.03)
	bs.terrazzoStone.addBox(-halfW+0.02, halfW-0.02, 0.095, plinthH, -halfD+0.02, halfD-0.02)
	bs.brassTrim.addBox(-halfW+0.01, halfW-0.01, plinthH-0.03, plinthH+0.005, -halfD+0.01, halfD-0.01)

	// Secondary raised hero riser on the left for the primary mannequin
	bs.terrazzoStone.addCylinderY(-0.62, 0.08, plinthH, plinthH+0.14, 0.48, 0.46, 16)
	bs.brassTrim.addCylinderY(-0.62, 0.08, plinthH+0.12, plinthH+0.145, 0.47, 0.47, 16)

	// Two stylized articulated fashion mannequins
	mallAddMannequin(bs, -0.62, plinthH+0.14, 0.08, 0.96, 0.22, rng)
	mallAddMannequin(bs, 0.12, plinthH, -0.18, 0.92, -0.28, rng)

	// Freestanding boutique clothing rack on the right side of the plinth
	rackX0, rackX1 := 0.62, halfW-0.22
	rackZ := 0.06
	rackTop := plinthH + 1.52
	bs.darkGranite.addBox(rackX0-0.08, rackX0+0.08, plinthH, plinthH+0.04, rackZ-0.28, rackZ+0.28)
	bs.darkGranite.addBox(rackX1-0.08, rackX1+0.08, plinthH, plinthH+0.04, rackZ-0.28, rackZ+0.28)
	bs.brushedMetal.addCylinderY(rackX0, rackZ, plinthH+0.04, rackTop, 0.022, 0.022, 8)
	bs.brushedMetal.addCylinderY(rackX1, rackZ, plinthH+0.04, rackTop, 0.022, 0.022, 8)
	bs.brassTrim.addCylinderSegment([3]float64{rackX0 - 0.05, rackTop, rackZ}, [3]float64{rackX1 + 0.05, rackTop, rackZ}, 0.020, 0.020, 8)

	// Hanging garments along the rack crossbar
	garments := 6
	for i := range garments {
		u := float64(i+1) / float64(garments+1)
		gx := rackX0 + (rackX1-rackX0)*u
		gLen := rng.rangeF(0.62, 0.84)
		gYaw := rng.rangeF(-0.08, 0.08)
		// Hanger hook & shoulders
		bs.brushedMetal.addCylinderY(gx, rackZ, rackTop-0.09, rackTop+0.02, 0.006, 0.006, 6)
		bs.slattedWood.addOrientedBox([3]float64{gx, rackTop - 0.11, rackZ}, [3]float64{0.024, 0.028, 0.36}, 0, gYaw, 0)
		// Draped garment body
		target := &bs.retailFabric
		if i%2 == 1 {
			target = &bs.moldedPlastic
		}
		target.addOrientedBox(
			[3]float64{gx, rackTop - 0.12 - gLen*0.5, rackZ},
			[3]float64{0.055, gLen, 0.38},
			0, gYaw, 0,
		)
	}

	// Overhead slender boutique spotlight portal arch
	archTop := h - 0.08
	bs.brushedMetal.addBox(-halfW+0.08, -halfW+0.15, plinthH, archTop, -halfD+0.10, -halfD+0.17)
	bs.brushedMetal.addBox(halfW-0.15, halfW-0.08, plinthH, archTop, -halfD+0.10, -halfD+0.17)
	bs.brushedMetal.addBox(-halfW+0.08, halfW-0.08, archTop-0.08, archTop, -halfD+0.10, -halfD+0.17)
	bs.brassTrim.addBox(-halfW+0.12, halfW-0.12, archTop-0.10, archTop-0.08, -halfD+0.10, -halfD+0.18)
	// 3 track-light spotlight cans pointing toward mannequins
	for _, lx := range []float64{-0.75, 0.0, 0.75} {
		bs.darkGranite.addCylinderSegment(
			[3]float64{lx, archTop - 0.10, -halfD + 0.16},
			[3]float64{lx, archTop - 0.24, -halfD + 0.30},
			0.036, 0.044, 8,
		)
		bs.neonSign.addEllipsoid(lx, archTop-0.24, -halfD+0.30, 0.034, 0.024, 0.034, 4, 8)
	}
}

// Preset 3: checkout-lane (modern retail checkout counter with conveyor belt, POS touchscreen,
// barcode scanner, and impulse-buy shelf).
func mallBuildCheckoutLane(bs *mallBuilderSet, w, d, h float64, rng *mallRNG) {
	halfW, halfD := w*0.5, d*0.5
	counterH := 0.88
	bodyX0, bodyX1 := -0.46, 0.44

	// Dark granite toe-kick & main retail checkout body
	bs.darkGranite.addBox(bodyX0+0.04, bodyX1-0.04, 0, 0.10, -halfD+0.06, halfD-0.06)
	bs.terrazzoStone.addBox(bodyX0, bodyX1, 0.10, counterH-0.04, -halfD+0.04, halfD-0.04)
	bs.slattedWood.addBox(bodyX0-0.02, bodyX0, 0.14, counterH-0.08, -halfD+0.14, halfD-0.14)
	bs.brushedMetal.addBox(bodyX0-0.01, bodyX1+0.01, counterH-0.04, counterH, -halfD+0.02, halfD-0.02)

	// Conveyor belt deck (rear half: z = -halfD+0.12 .. 0.35)
	beltZ0, beltZ1 := -halfD+0.14, 0.34
	bs.conveyorRubber.addBox(-0.26, 0.26, counterH, counterH+0.025, beltZ0, beltZ1)
	bs.brushedMetal.addBox(-0.31, -0.26, counterH, counterH+0.055, beltZ0-0.04, beltZ1+0.04)
	bs.brushedMetal.addBox(0.26, 0.31, counterH, counterH+0.055, beltZ0-0.04, beltZ1+0.04)
	// End rollers
	bs.brushedMetal.addCylinderSegment([3]float64{-0.26, counterH + 0.012, beltZ0}, [3]float64{0.26, counterH + 0.012, beltZ0}, 0.018, 0.018, 8)
	bs.brushedMetal.addCylinderSegment([3]float64{-0.26, counterH + 0.012, beltZ1}, [3]float64{0.26, counterH + 0.012, beltZ1}, 0.018, 0.018, 8)
	// Next-customer divider bar & groceries/boxes on the belt
	bs.moldedPlastic.addBox(-0.22, 0.22, counterH+0.025, counterH+0.065, -0.34, -0.29)
	for i := range 3 {
		gz := beltZ0 + 0.28 + float64(i)*0.42 + rng.rangeF(-0.04, 0.04)
		gx := rng.rangeF(-0.12, 0.12)
		bw := rng.rangeF(0.14, 0.22)
		bh := rng.rangeF(0.12, 0.24)
		bd := rng.rangeF(0.12, 0.20)
		target := &bs.moldedPlastic
		if i == 1 {
			target = &bs.retailFabric
		}
		target.addOrientedBox([3]float64{gx, counterH + 0.025 + bh*0.5, gz}, [3]float64{bw, bh, bd}, 0, rng.rangeF(-0.25, 0.25), 0)
	}

	// Flush barcode scanner plate & laser window (z = 0.42 .. 0.78)
	bs.brushedMetal.addBox(-0.24, 0.24, counterH, counterH+0.018, 0.42, 0.78)
	bs.screenGlow.addBox(-0.12, 0.12, counterH+0.016, counterH+0.024, 0.50, 0.70)

	// POS touchscreen monitor on articulated brushed-metal stand + card terminal
	posX, posZ := 0.30, 0.60
	bs.brushedMetal.addCylinderY(posX, posZ, counterH, counterH+0.34, 0.026, 0.022, 8)
	bs.darkGranite.addOrientedBox([3]float64{posX - 0.02, counterH + 0.42, posZ}, [3]float64{0.36, 0.26, 0.04}, -0.28, -0.35, 0)
	bs.screenGlow.addOrientedBox([3]float64{posX - 0.03, counterH + 0.42, posZ + 0.022}, [3]float64{0.31, 0.21, 0.010}, -0.28, -0.35, 0)
	// Customer card reader on small swivel pole
	bs.brushedMetal.addCylinderY(-0.34, 0.62, counterH, counterH+0.18, 0.016, 0.014, 8)
	bs.darkGranite.addOrientedBox([3]float64{-0.34, counterH + 0.21, 0.62}, [3]float64{0.10, 0.04, 0.15}, 0.42, 0.30, 0)
	bs.screenGlow.addOrientedBox([3]float64{-0.34, counterH + 0.232, 0.60}, [3]float64{0.07, 0.008, 0.06}, 0.42, 0.30, 0)

	// Stainless bagging well at the exit end (z = 0.86 .. halfD-0.08)
	bs.brushedMetal.addBox(-0.36, 0.36, counterH-0.10, counterH-0.04, 0.86, halfD-0.08)
	bs.brushedMetal.addBox(-0.38, -0.34, counterH-0.04, counterH+0.08, 0.86, halfD-0.06)
	bs.brushedMetal.addBox(0.34, 0.38, counterH-0.04, counterH+0.08, 0.86, halfD-0.06)
	bs.brushedMetal.addBox(-0.38, 0.38, counterH-0.04, counterH+0.08, halfD-0.10, halfD-0.06)

	// Side impulse-buy 3-tier merchandiser shelf attached on the customer side (-X)
	shelfX0, shelfX1 := -halfW+0.06, bodyX0-0.02
	bs.slattedWood.addBox(shelfX0, shelfX1, 0.08, counterH+0.08, -1.10, 0.10)
	bs.darkGranite.addBox(shelfX0+0.02, shelfX1, 0, 0.08, -1.08, 0.08)
	for tier := range 3 {
		ty := 0.26 + float64(tier)*0.24
		bs.brassTrim.addBox(shelfX0-0.02, shelfX0+0.02, ty, ty+0.04, -1.06, 0.06)
		for k := range 4 {
			kz := -0.94 + float64(k)*0.28
			bs.moldedPlastic.addBox(shelfX0+0.03, shelfX1-0.03, ty+0.01, ty+0.13, kz, kz+0.18)
		}
	}

	// Illuminated lane number pole rising to h
	poleX, poleZ := 0.36, -halfD+0.14
	bs.brushedMetal.addCylinderY(poleX, poleZ, counterH, h-0.18, 0.022, 0.020, 8)
	bs.brushedMetal.addBox(poleX-0.12, poleX+0.12, h-0.22, h, poleZ-0.04, poleZ+0.04)
	bs.neonSign.addBox(poleX-0.10, poleX+0.10, h-0.20, h-0.02, poleZ-0.046, poleZ+0.046)
}

// Preset 4: atrium-fountain (tiered terrazzo-and-brass mall courtyard water fountain
// with translucent pool and integrated planter rim).
func mallBuildAtriumFountain(bs *mallBuilderSet, w, d, h float64, rng *mallRNG) {
	outerR := 0.5 * min(w, d) * 0.94
	basinR := outerR - 0.34
	wallH := 0.52

	// Grounded 12-sided dark granite plinth & terrazzo courtyard basin wall
	bs.darkGranite.addCylinderY(0, 0, 0, 0.08, outerR+0.05, outerR+0.05, 12)
	bs.terrazzoStone.addRingY(0, 0, 0.08, wallH, basinR, outerR, 0, 2*math.Pi, 12)
	// Coping rim & brass inlay band
	bs.darkGranite.addRingY(0, 0, wallH, wallH+0.06, basinR-0.04, outerR+0.04, 0, 2*math.Pi, 12)
	bs.brassTrim.addRingY(0, 0, wallH-0.08, wallH-0.03, outerR-0.01, outerR+0.02, 0, 2*math.Pi, 12)
	// Basin floor
	bs.darkGranite.addCylinderY(0, 0, 0.08, 0.16, basinR+0.02, basinR+0.02, 12)

	// Translucent main pool water surface
	poolY := 0.42
	bs.fountainWater.addCylinderY(0, 0, poolY-0.04, poolY, basinR-0.01, basinR-0.01, 16)

	// Underwater glowing accent ring around the pedestal base
	bs.screenGlow.addRingY(0, 0, 0.16, 0.22, 0.56, 0.68, 0, 2*math.Pi, 16)

	// Central tiered terrazzo & brass fountain pedestal + 2 cantilevered bowls
	tier1Y := h * 0.46
	tier2Y := h * 0.74
	finialTop := h - 0.05

	// Lower pedestal column & wide lower bowl
	bs.terrazzoStone.addCylinderY(0, 0, 0.16, tier1Y-0.14, 0.46, 0.32, 12)
	bs.brassTrim.addCylinderY(0, 0, 0.40, 0.48, 0.44, 0.42, 12)
	bs.terrazzoStone.addCylinderY(0, 0, tier1Y-0.14, tier1Y, 0.34, 1.04, 16)
	bs.brassTrim.addRingY(0, 0, tier1Y-0.03, tier1Y+0.03, 0.96, 1.07, 0, 2*math.Pi, 16)
	bs.fountainWater.addCylinderY(0, 0, tier1Y-0.03, tier1Y+0.01, 0.96, 0.96, 16)

	// Upper pedestal column & upper bowl
	bs.terrazzoStone.addCylinderY(0, 0, tier1Y, tier2Y-0.12, 0.28, 0.20, 12)
	bs.terrazzoStone.addCylinderY(0, 0, tier2Y-0.12, tier2Y, 0.22, 0.62, 16)
	bs.brassTrim.addRingY(0, 0, tier2Y-0.025, tier2Y+0.025, 0.56, 0.65, 0, 2*math.Pi, 16)
	bs.fountainWater.addCylinderY(0, 0, tier2Y-0.025, tier2Y+0.01, 0.56, 0.56, 16)

	// Brass central finial nozzle & vertical water plume
	bs.brassTrim.addCylinderY(0, 0, tier2Y, tier2Y+0.34, 0.11, 0.04, 12)
	bs.brassTrim.addEllipsoid(0, tier2Y+0.36, 0, 0.08, 0.06, 0.08, 6, 10)
	bs.fountainWater.addCylinderY(0, 0, tier2Y+0.38, finialTop, 0.035, 0.11, 10)

	// Translucent cascading water streams from upper bowl -> lower bowl -> main pool
	for i := range 8 {
		ang := 2.0 * math.Pi * float64(i) / 8.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		bs.fountainWater.addCylinderSegment(
			[3]float64{ca * 0.58, tier2Y, sa * 0.58},
			[3]float64{ca * 0.72, tier1Y, sa * 0.72},
			0.024, 0.036, 6,
		)
		bs.fountainWater.addCylinderSegment(
			[3]float64{ca * 1.00, tier1Y, sa * 1.00},
			[3]float64{ca * 1.24, poolY, sa * 1.24},
			0.030, 0.046, 6,
		)
	}

	// 4 cardinal integrated perimeter planter rim pockets with ornamental mall greenery
	for i := range 4 {
		a0 := float64(i)*0.5*math.Pi - 0.34
		a1 := float64(i)*0.5*math.Pi + 0.34
		am := float64(i) * 0.5 * math.Pi
		bs.terrazzoStone.addRingY(0, 0, 0.06, wallH+0.12, outerR-0.04, outerR+0.32, a0, a1, 4)
		bs.planterSoil.addRingY(0, 0, wallH-0.04, wallH+0.06, outerR, outerR+0.28, a0+0.04, a1-0.04, 4)
		px, pz := (outerR+0.14)*math.Cos(am), (outerR+0.14)*math.Sin(am)
		mallAddFicusShrub(bs, px, wallH+0.04, pz, 0.24, rng)
	}
}

// Preset 5: directory-totem (tall backlit floor-standing shopping-center map kiosk with
// brushed steel frame and glowing screen).
func mallBuildDirectoryTotem(bs *mallBuilderSet, w, d, h float64, rng *mallRNG) {
	halfW, halfD := w*0.5, d*0.5
	plinthH := 0.18
	bodyW := w * 0.78
	bodyD := d * 0.54
	hbW, hbD := bodyW*0.5, bodyD*0.5

	// Heavy terrazzo & granite floor plinth
	bs.darkGranite.addBox(-halfW, halfW, 0, 0.06, -halfD, halfD)
	bs.terrazzoStone.addBox(-halfW+0.04, halfW-0.04, 0.06, plinthH, -halfD+0.04, halfD-0.04)
	bs.brassTrim.addBox(-halfW+0.03, halfW-0.03, plinthH-0.025, plinthH+0.005, -halfD+0.03, halfD-0.03)

	// Main brushed-metal monolith cabinet with brass side reveal channels
	bs.brushedMetal.addBox(-hbW, hbW, plinthH, h-0.08, -hbD, hbD)
	bs.brassTrim.addBox(-hbW-0.025, -hbW+0.005, plinthH+0.06, h-0.14, -hbD*0.55, hbD*0.55)
	bs.brassTrim.addBox(hbW-0.005, hbW+0.025, plinthH+0.06, h-0.14, -hbD*0.55, hbD*0.55)
	// Top beveled cap
	bs.darkGranite.addBox(-hbW-0.02, hbW+0.02, h-0.08, h, -hbD-0.02, hbD+0.02)

	// Dual-sided glowing backlit shopping-center map screens & header lightbars
	screenY0, screenY1 := plinthH+0.44, h-0.46
	headerY0, headerY1 := h-0.38, h-0.14
	for _, side := range []float64{-1, 1} {
		faceZ := side * (hbD + 0.006)
		// Dark bezel frame around screen
		bs.darkGranite.addBox(-hbW+0.06, hbW-0.06, screenY0-0.03, screenY1+0.03, faceZ-0.01, faceZ+0.01)
		// Glowing backlit map panel
		bs.screenGlow.addBox(-hbW+0.09, hbW-0.09, screenY0, screenY1, faceZ+side*0.004-0.006, faceZ+side*0.004+0.006)
		// Stylized 3D mall-wing map blocks overlaid on the screen
		for row := range 3 {
			ry := screenY0 + 0.18 + float64(row)*0.34
			for col := range 2 {
				rx := -0.22 + float64(col)*0.44 + rng.rangeF(-0.02, 0.02)
				bs.moldedPlastic.addBox(rx-0.12, rx+0.12, ry, ry+0.14, faceZ+side*0.010-0.004, faceZ+side*0.010+0.004)
			}
		}
		// Illuminated "YOU ARE HERE" pin & top DIRECTORY header bar
		bs.neonSign.addEllipsoid(0, 0.5*(screenY0+screenY1), faceZ+side*0.016, 0.032, 0.032, 0.016, 5, 8)
		bs.neonSign.addBox(-hbW+0.09, hbW-0.09, headerY0, headerY1, faceZ+side*0.004-0.008, faceZ+side*0.004+0.008)
	}

	// Side brochure pocket rack on +X face
	bs.brushedMetal.addBox(hbW, hbW+0.10, plinthH+0.68, plinthH+0.72, -0.14, 0.14)
	bs.displayGlass.addBox(hbW+0.08, hbW+0.10, plinthH+0.72, plinthH+0.96, -0.14, 0.14)
	bs.moldedPlastic.addBox(hbW+0.02, hbW+0.07, plinthH+0.72, plinthH+1.00, -0.10, 0.10)
}

// mallAddFoodcourtChair builds a molded plastic mall food-court chair at (cx, yBase, cz).
func mallAddFoodcourtChair(bs *mallBuilderSet, cx, yBase, cz, yaw float64) {
	var c mallBuilderSet
	seatY := 0.45

	// Four splayed tubular brushed-metal legs
	legs := [][2]float64{{-0.19, -0.19}, {0.19, -0.19}, {-0.19, 0.19}, {0.19, 0.19}}
	for _, lg := range legs {
		c.brushedMetal.addCylinderSegment(
			[3]float64{lg[0] * 1.12, 0, lg[1] * 1.12},
			[3]float64{lg[0] * 0.88, seatY, lg[1] * 0.88},
			0.014, 0.014, 6,
		)
	}
	// Under-seat support frame
	c.brushedMetal.addBox(-0.16, 0.16, seatY-0.03, seatY, -0.16, 0.16)
	// Contoured molded plastic seat shell & slightly reclined curved backrest
	c.moldedPlastic.addBox(-0.22, 0.22, seatY, seatY+0.04, -0.21, 0.21)
	c.moldedPlastic.addOrientedBox([3]float64{0, seatY + 0.22, -0.20}, [3]float64{0.42, 0.36, 0.036}, -0.14, 0, 0)
	c.moldedPlastic.addOrientedBox([3]float64{-0.20, seatY + 0.20, -0.16}, [3]float64{0.035, 0.30, 0.09}, -0.14, 0.25, 0)
	c.moldedPlastic.addOrientedBox([3]float64{0.20, seatY + 0.20, -0.16}, [3]float64{0.035, 0.30, 0.09}, -0.14, -0.25, 0)

	mallMergePlaced(bs, &c, yaw, cx, yBase, cz)
}

// Preset 6: foodcourt-table (pedestal food-court dining table with 4 molded plastic chairs,
// food trays, and a terrazzo-and-glass planter divider).
func mallBuildFoodcourtTable(bs *mallBuilderSet, w, d, h float64, rng *mallRNG) {
	halfW, halfD := w*0.5, d*0.5
	tableY := 0.74
	tableR := 0.52

	// Central pedestal table (weighted dark granite base, metal column, terrazzo top + brass edge)
	bs.darkGranite.addCylinderY(0, 0.14, 0, 0.04, 0.32, 0.28, 12)
	bs.brushedMetal.addCylinderY(0, 0.14, 0.04, tableY-0.04, 0.048, 0.044, 10)
	bs.terrazzoStone.addCylinderY(0, 0.14, tableY-0.04, tableY, tableR, tableR, 16)
	bs.brassTrim.addRingY(0, 0.14, tableY-0.042, tableY+0.004, tableR-0.015, tableR+0.015, 0, 2*math.Pi, 16)

	// 4 molded plastic chairs arranged around the pedestal table
	chairDist := tableR + 0.30
	for i := range 4 {
		ang := float64(i)*0.5*math.Pi + 0.25*math.Pi + rng.rangeF(-0.08, 0.08)
		cx := chairDist * math.Sin(ang)
		cz := 0.14 + chairDist*math.Cos(ang)
		mallAddFoodcourtChair(bs, cx, 0, cz, ang+math.Pi)
	}

	// Food trays, beverage cups, and napkin dispenser on the tabletop
	for _, side := range []float64{-1, 1} {
		tx := side * 0.22
		tz := 0.14 + side*0.06
		tyaw := rng.rangeF(-0.22, 0.22)
		bs.moldedPlastic.addOrientedBox([3]float64{tx, tableY + 0.012, tz}, [3]float64{0.32, 0.018, 0.22}, 0, tyaw, 0)
		bs.retailFabric.addCylinderY(tx+0.08, tz-0.03, tableY+0.02, tableY+0.15, 0.032, 0.040, 8)
		bs.moldedPlastic.addCylinderY(tx+0.08, tz-0.03, tableY+0.15, tableY+0.21, 0.006, 0.006, 6)
		bs.slattedWood.addOrientedBox([3]float64{tx - 0.05, tableY + 0.05, tz + 0.02}, [3]float64{0.12, 0.06, 0.11}, 0, tyaw, 0)
	}
	bs.brushedMetal.addBox(-0.05, 0.05, tableY, tableY+0.11, 0.10, 0.18)

	// Food-court planter & glass privacy divider along the back (-Z) edge
	divZ0, divZ1 := -halfD+0.06, -halfD+0.44
	divH := 0.68
	bs.darkGranite.addBox(-halfW+0.12, halfW-0.12, 0, 0.08, divZ0+0.02, divZ1-0.02)
	bs.terrazzoStone.addBox(-halfW+0.10, halfW-0.10, 0.08, divH, divZ0, divZ1)
	bs.planterSoil.addBox(-halfW+0.16, halfW-0.16, divH-0.08, divH+0.01, divZ0+0.05, divZ1-0.05)
	// Translucent glass divider panel rising to h
	bs.brushedMetal.addCylinderY(-halfW+0.22, divZ0+0.04, divH, h, 0.020, 0.020, 8)
	bs.brushedMetal.addCylinderY(halfW-0.22, divZ0+0.04, divH, h, 0.020, 0.020, 8)
	bs.brassTrim.addBox(-halfW+0.20, halfW-0.20, h-0.03, h, divZ0+0.02, divZ0+0.06)
	bs.displayGlass.addBox(-halfW+0.22, halfW-0.22, divH+0.04, h-0.03, divZ0+0.03, divZ0+0.05)

	// Ornamental divider shrubs along the planter trough
	for i := range 3 {
		sx := -0.68 + float64(i)*0.68
		mallAddFicusShrub(bs, sx, divH, 0.5*(divZ0+divZ1)+0.04, 0.22, rng)
	}
}

// Preset 7: planter-bench (curved terrazzo mall planter box with integrated slatted wood
// bench and ornamental indoor palm/ficus foliage).
func mallBuildPlanterBench(bs *mallBuilderSet, w, d, h float64, rng *mallRNG) {
	halfW := w * 0.5
	planterH := 0.68
	benchY := 0.44
	// Curved arc centered at (0, -0.45) spanning front-facing arc
	arcCZ := -0.55
	innerR := max(0.75, halfW-0.95)
	outerR := max(innerR+0.55, halfW-0.18)
	startAng := 0.16 * math.Pi
	endAng := 0.84 * math.Pi

	// Recessed dark granite kickplate + curved terrazzo planter shell + brass rim
	bs.darkGranite.addRingY(0, arcCZ, 0, 0.08, innerR+0.04, outerR-0.04, startAng, endAng, 10)
	bs.terrazzoStone.addRingY(0, arcCZ, 0.08, planterH, innerR, outerR, startAng, endAng, 10)
	bs.brassTrim.addRingY(0, arcCZ, planterH-0.03, planterH+0.015, innerR-0.01, outerR+0.01, startAng, endAng, 10)
	// Planter potting soil bed
	bs.planterSoil.addRingY(0, arcCZ, planterH-0.10, planterH-0.02, innerR+0.08, outerR-0.08, startAng+0.04, endAng-0.04, 8)

	// Integrated curved slatted wood bench cantilevered along the front (+Z) outer arc
	benchInnerR := outerR - 0.02
	benchOuterR := outerR + 0.44
	for slat := range 4 {
		u0 := float64(slat) / 4.0
		u1 := (float64(slat) + 0.82) / 4.0
		r0 := benchInnerR + (benchOuterR-benchInnerR)*u0
		r1 := benchInnerR + (benchOuterR-benchInnerR)*u1
		bs.slattedWood.addRingY(0, arcCZ, benchY-0.04, benchY, r0, r1, startAng+0.02, endAng-0.02, 10)
	}
	// Brushed-metal cantilevered bench support brackets & recessed under-bench accent light
	for b := range 5 {
		ang := startAng + 0.06 + (endAng-startAng-0.12)*float64(b)/4.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		pWall := [3]float64{outerR * ca, benchY - 0.18, arcCZ + outerR*sa}
		pTip := [3]float64{(benchOuterR - 0.05) * ca, benchY - 0.05, arcCZ + (benchOuterR-0.05)*sa}
		bs.brushedMetal.addCylinderSegment(pWall, pTip, 0.022, 0.020, 6)
		bs.brushedMetal.addCylinderSegment(
			[3]float64{(outerR + 0.02) * ca, benchY - 0.05, arcCZ + (outerR+0.02)*sa},
			pTip, 0.020, 0.020, 6,
		)
	}
	bs.screenGlow.addRingY(0, arcCZ, benchY-0.06, benchY-0.04, outerR-0.01, outerR+0.04, startAng+0.04, endAng-0.04, 10)

	// Ornamental indoor palms & ficus shrubs rooted in the curved soil bed
	midR := 0.5 * (innerR + outerR)
	palmAngles := []float64{0.34 * math.Pi, 0.50 * math.Pi, 0.66 * math.Pi}
	palmHeights := []float64{h * 0.58, h * 0.72, h * 0.54}
	for i, ang := range palmAngles {
		px := midR * math.Cos(ang)
		pz := arcCZ + midR*math.Sin(ang)
		mallAddPalmPlant(bs, px, planterH-0.04, pz, palmHeights[i], 7, rng)
	}
	for _, ang := range []float64{0.24 * math.Pi, 0.76 * math.Pi} {
		sx := midR * math.Cos(ang)
		sz := arcCZ + midR*math.Sin(ang)
		mallAddFicusShrub(bs, sx, planterH-0.04, sz, 0.24, rng)
	}
	_ = d
}

// Preset 8: mall-concourse (complete curated shopping mall concourse vignette combining
// atrium fountain, glass kiosk, directory totem, planter benches, and foodcourt tables).
func mallBuildMallConcourse(bs *mallBuilderSet, w, d, h float64, rng *mallRNG) {
	halfW, halfD := w*0.5, d*0.5
	floorH := 0.08

	// Grounded polished terrazzo concourse floor slab + dark granite walkway inlay bands
	bs.terrazzoStone.addBox(-halfW, halfW, 0, floorH, -halfD, halfD)
	bs.darkGranite.addBox(-halfW+0.40, halfW-0.40, floorH-0.005, floorH+0.004, -0.45, 0.45)
	bs.darkGranite.addBox(-0.45, 0.45, floorH-0.005, floorH+0.004, -halfD+0.40, halfD-0.40)
	bs.brassTrim.addRingY(0, 0, floorH-0.004, floorH+0.006, 2.80, 2.90, 0, 2*math.Pi, 24)

	// 1. Centerpiece atrium fountain at concourse center
	var ftn mallBuilderSet
	mallBuildAtriumFountain(&ftn, 4.40, 4.40, 2.45, rng)
	mallMergePlaced(bs, &ftn, 0, 0, floorH, 0)

	// 2. Octagonal glass retail kiosk in back-left concourse quadrant
	var kiosk mallBuilderSet
	mallBuildGlassKiosk(&kiosk, 3.80, 3.80, 2.95, rng)
	mallMergePlaced(bs, &kiosk, 0.35, -4.35, floorH, -3.55)

	// 3. Backlit directory totem near front-left entrance
	var totem mallBuilderSet
	mallBuildDirectoryTotem(&totem, 1.20, 0.62, 2.45, rng)
	mallMergePlaced(bs, &totem, 0.42, -4.60, floorH, 3.80)

	// 4. Two curved terrazzo planter benches framing the atrium court
	var bench1 mallBuilderSet
	mallBuildPlanterBench(&bench1, 3.20, 2.00, 2.25, rng)
	mallMergePlaced(bs, &bench1, -0.55, 4.45, floorH, -3.65)

	var bench2 mallBuilderSet
	mallBuildPlanterBench(&bench2, 3.20, 2.00, 2.20, rng)
	mallMergePlaced(bs, &bench2, 2.55, -0.40, floorH, 4.75)

	// 5. Two food-court dining table sets in the right concourse seating wing
	var fc1 mallBuilderSet
	mallBuildFoodcourtTable(&fc1, 2.25, 2.25, 1.30, rng)
	mallMergePlaced(bs, &fc1, -0.15, 4.65, floorH, 1.65)

	var fc2 mallBuilderSet
	mallBuildFoodcourtTable(&fc2, 2.25, 2.25, 1.30, rng)
	mallMergePlaced(bs, &fc2, 0.20, 4.45, floorH, 4.55)

	// 6. Four perimeter atrium architectural columns with overhead neon frieze beams
	colX := halfW - 0.55
	colZ := halfD - 0.55
	beamY := h - 0.24
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx, cz := sx*colX, sz*colZ
			bs.darkGranite.addCylinderY(cx, cz, floorH, floorH+0.26, 0.28, 0.25, 12)
			bs.brushedMetal.addCylinderY(cx, cz, floorH+0.26, h, 0.20, 0.20, 12)
			bs.brassTrim.addCylinderY(cx, cz, beamY-0.06, beamY+0.02, 0.23, 0.23, 12)
		}
	}
	// Back and side perimeter neon frieze beams (front left open for unobstructed hero view)
	bs.brushedMetal.addBox(-colX, colX, beamY, h, -colZ-0.14, -colZ+0.14)
	bs.neonSign.addBox(-colX+0.30, colX-0.30, beamY+0.04, beamY+0.12, -colZ+0.14, -colZ+0.18)
	bs.brushedMetal.addBox(-colX-0.14, -colX+0.14, beamY, h, -colZ, colZ)
	bs.neonSign.addBox(-colX+0.14, -colX+0.18, beamY+0.04, beamY+0.12, -colZ+0.30, colZ-0.30)
	bs.brushedMetal.addBox(colX-0.14, colX+0.14, beamY, h, -colZ, colZ)
	bs.neonSign.addBox(colX-0.18, colX-0.14, beamY+0.04, beamY+0.12, -colZ+0.30, colZ-0.30)
}

// BuildMall builds a procedural shopping mall, atrium, or retail storefront prop asset
// aligned flush to Y = 0 with deterministic geometry, UVs, outward unit normals,
// tangents, and multi-material PBR slots.
func BuildMall(opts MallOptions) (*scenemodel.Built, MallReport, error) {
	norm, err := mallResolveOptions(opts)
	if err != nil {
		return nil, MallReport{}, err
	}

	rng := mallNewRNG(norm.seed)
	var bs mallBuilderSet

	switch norm.preset {
	case MallTypeGlassKiosk:
		mallBuildGlassKiosk(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case MallTypeMannequinDisplay:
		mallBuildMannequinDisplay(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case MallTypeCheckoutLane:
		mallBuildCheckoutLane(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case MallTypeAtriumFountain:
		mallBuildAtriumFountain(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case MallTypeDirectoryTotem:
		mallBuildDirectoryTotem(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case MallTypeFoodcourtTable:
		mallBuildFoodcourtTable(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case MallTypePlanterBench:
		mallBuildPlanterBench(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case MallTypeMallConcourse:
		mallBuildMallConcourse(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	}

	sx := norm.width / norm.defDims.width
	sy := norm.height / norm.defDims.height
	sz := norm.depth / norm.defDims.depth

	minY, _ := mallBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range mallAllBuilders(&bs) {
		b.scaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type mallSlot struct {
		name    string
		builder *mallMeshBuilder
		mat     mallMatDef
	}
	slots := []mallSlot{
		{name: "terrazzo_stone", builder: &bs.terrazzoStone, mat: pal.terrazzoStone},
		{name: "dark_granite", builder: &bs.darkGranite, mat: pal.darkGranite},
		{name: "brushed_metal", builder: &bs.brushedMetal, mat: pal.brushedMetal},
		{name: "brass_trim", builder: &bs.brassTrim, mat: pal.brassTrim},
		{name: "display_glass", builder: &bs.displayGlass, mat: pal.displayGlass},
		{name: "fountain_water", builder: &bs.fountainWater, mat: pal.fountainWater},
		{name: "slatted_wood", builder: &bs.slattedWood, mat: pal.slattedWood},
		{name: "molded_plastic", builder: &bs.moldedPlastic, mat: pal.moldedPlastic},
		{name: "conveyor_rubber", builder: &bs.conveyorRubber, mat: pal.conveyorRubber},
		{name: "retail_fabric", builder: &bs.retailFabric, mat: pal.retailFabric},
		{name: "ornamental_foliage", builder: &bs.ornamentalFoliage, mat: pal.ornamentalFoliage},
		{name: "planter_soil", builder: &bs.planterSoil, mat: pal.planterSoil},
		{name: "screen_glow", builder: &bs.screenGlow, mat: pal.screenGlow},
		{name: "neon_sign", builder: &bs.neonSign, mat: pal.neonSign},
	}

	var (
		parts       []scenemodel.Part
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasUVs      = true
		hasTangents = true
		hasEmissive = false
		bounds      = Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.builder.pos) == 0 || len(sl.builder.idx) == 0 {
			continue
		}
		mesh := render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   sl.builder.idx,
		}
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := regeneratePartTangents(&mesh); err != nil {
			return nil, MallReport{}, fmt.Errorf("scene: mall %s %s tangents: %w", norm.preset, sl.name, err)
		}
		if len(mesh.Tangents) != len(mesh.Positions) {
			hasTangents = false
		}
		for _, p := range mesh.Positions {
			bounds.Min[0] = min(bounds.Min[0], float64(p.X))
			bounds.Min[1] = min(bounds.Min[1], float64(p.Y))
			bounds.Min[2] = min(bounds.Min[2], float64(p.Z))
			bounds.Max[0] = max(bounds.Max[0], float64(p.X))
			bounds.Max[1] = max(bounds.Max[1], float64(p.Y))
			bounds.Max[2] = max(bounds.Max[2], float64(p.Z))
		}
		if sl.mat.emissive.X > 0 || sl.mat.emissive.Y > 0 || sl.mat.emissive.Z > 0 {
			hasEmissive = true
		}

		mat := scenemodel.Material{
			Name:      sl.name,
			BaseColor: sl.mat.color,
			Roughness: sl.mat.roughness,
			Metallic:  sl.mat.metallic,
			Emissive:  sl.mat.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, MallReport{}, fmt.Errorf("scene: mall %q produced no geometry", norm.preset)
	}

	nodeName := "mall_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MallReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	report := MallReport{
		Type:        norm.preset,
		Style:       norm.style,
		Width:       round6(bounds.Max[0] - bounds.Min[0]),
		Depth:       round6(bounds.Max[2] - bounds.Min[2]),
		Height:      round6(bounds.Max[1] - bounds.Min[1]),
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
		HasEmissive: hasEmissive,
	}
	return built, report, nil
}

// BuildMallSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated shopping mall
// GLB asset under atrium skylight and neon/accent lighting with hero camera framing.
func BuildMallSceneDoc(glbRelPath string, report MallReport) *sceneformat.SceneDoc {
	pal, ok := mallResolvePalette(report.Style)
	if !ok {
		pal, _ = mallResolvePalette(DefaultMallStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.55)

	az := 0.52
	el := 0.30
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.65, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := mallLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(120.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.80)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "mall_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    mallRoundF32(camX),
			Y:    mallRoundF32(camY),
			PosZ: mallRoundF32(camZ),
			RotX: mallRoundF32(camPitch),
			RotY: mallRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "atrium_skylight",
			Name: "Atrium Skylight Key",
			X:    mallRoundF32(cx - dist*0.64),
			Y:    mallRoundF32(cy + dist*1.18),
			PosZ: mallRoundF32(cz + dist*0.54),
			RotX: -0.78,
			RotY: -0.54,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "concourse_rim",
			Name: "Concourse Fill Rim",
			X:    mallRoundF32(cx + dist*0.78),
			Y:    mallRoundF32(cy + dist*0.52),
			PosZ: mallRoundF32(cz - dist*0.78),
			RotX: -0.36,
			RotY: 2.34,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "kiosk_accent",
			Name: "Retail Accent Glow",
			X:    mallRoundF32(cx + spanX*0.24),
			Y:    mallRoundF32(max(1.1, spanY*0.55)),
			PosZ: mallRoundF32(cz + spanZ*0.28),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     mallRoundF32(max(6.0, radius*3.2)),
			},
		},
		{
			ID:    modelID,
			Name:  "Mall " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Shopping Mall - " + report.Type,
		Environment: &sceneformat.EnvironmentDoc{
			Sky: &sceneformat.SkyDoc{
				Kind:    "gradient",
				Zenith:  pal.skyZenith,
				Horizon: pal.skyHorizon,
				Ground:  pal.skyGround,
			},
			AmbientColor:     pal.ambientHex,
			AmbientIntensity: &ambInt,
			IBLIntensity:     &iblInt,
			Fog: &sceneformat.FogDoc{
				Mode:          sceneformat.FogExp2,
				Color:         pal.fogHex,
				Density:       fogDensity,
				MaxOpacity:    &fogMaxOp,
				HeightEnabled: true,
				HeightBase:    0,
				HeightFalloff: 0.24,
				HeightDensity: fogDensity,
			},
			Tonemapping: "aces",
			Exposure:    &expVal,
		},
		Layers: []sceneformat.LayerDoc{
			{
				Name:    "main",
				Objects: objects,
			},
		},
	}
}

// BuildMallSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated shopping mall prop asset.
func BuildMallSceneYAML(glbRelPath string, report MallReport) ([]byte, error) {
	doc := BuildMallSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate mall scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode mall scene: %w", err)
	}
	return raw, nil
}

func mallLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(mallClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func mallRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
