package scenepreflight

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural industrial power plant, substation, and energy facility presets for BuildPowerplant.
const (
	PowerplantTypeCoolingTower     = "cooling-tower"
	PowerplantTypeTransformerBank  = "transformer-bank"
	PowerplantTypeTurbineGenerator = "turbine-generator"
	PowerplantTypePylonTower       = "pylon-tower"
	PowerplantTypeControlPanel     = "control-panel"
	PowerplantTypePipeManifold     = "pipe-manifold"
	PowerplantTypeSolarArray       = "solar-array"
	PowerplantTypeSubstationYard   = "substation-yard"
)

// Supported architectural and atmospheric material styles for BuildPowerplant.
const (
	PowerplantStyleIndustrialSteel = "industrial-steel"
	PowerplantStyleSovietConcrete  = "soviet-concrete"
	PowerplantStyleCleanSolar      = "clean-solar"
	PowerplantStyleReactorAlert    = "reactor-alert"
)

// Default parameters for procedural power plant and substation generation.
const (
	DefaultPowerplantType  = PowerplantTypeCoolingTower
	DefaultPowerplantStyle = PowerplantStyleIndustrialSteel
	DefaultPowerplantSeed  = int64(1)
)

// PowerplantTypes returns all 8 supported power plant preset names in canonical order.
func PowerplantTypes() []string {
	return []string{
		PowerplantTypeCoolingTower,
		PowerplantTypeTransformerBank,
		PowerplantTypeTurbineGenerator,
		PowerplantTypePylonTower,
		PowerplantTypeControlPanel,
		PowerplantTypePipeManifold,
		PowerplantTypeSolarArray,
		PowerplantTypeSubstationYard,
	}
}

// PowerplantStyles returns all 4 supported power plant style names in canonical order.
func PowerplantStyles() []string {
	return []string{
		PowerplantStyleIndustrialSteel,
		PowerplantStyleSovietConcrete,
		PowerplantStyleCleanSolar,
		PowerplantStyleReactorAlert,
	}
}

// PowerplantOptions configures procedural industrial power plant, electrical substation,
// and energy facility prop generation. Generated assets rest flush on Y = 0 with front
// facing +Z, deterministic geometry, UVs, outward unit normals, tangents, and distinct PBR materials.
type PowerplantOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// PowerplantReport summarizes a generated procedural power plant or substation asset.
type PowerplantReport struct {
	Type        string         `json:"type"`
	Style       string         `json:"style"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Seed        int64          `json:"seed"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
	HasEmissive bool           `json:"hasEmissive"`
}

type pwplMatDef struct {
	color        math3d.Vec4
	roughness    float32
	metallic     float32
	emissive     math3d.Vec3
	transmission float32
	ior          float32
	alphaMode    render3d.AlphaMode
	doubleSided  bool
}

type pwplPalette struct {
	pouredConcrete   pwplMatDef
	galvanizedSteel  pwplMatDef
	darkIron         pwplMatDef
	turbineEnamel    pwplMatDef
	ceramicInsulator pwplMatDef
	copperBusbar     pwplMatDef
	hazardYellow     pwplMatDef
	solarSilicon     pwplMatDef
	beaconEmissive   pwplMatDef
	panelEmissive    pwplMatDef
	gaugeGlass       pwplMatDef
	gravelPad        pwplMatDef
	alertMode        bool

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
	exposure   float32
	fogDensity float32
}

type pwplDims struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

type pwplResolvedOptions struct {
	preset  string
	style   string
	defDims pwplDims
	width   float64
	depth   float64
	height  float64
	seed    int64
	palette pwplPalette
}

func pwplDefaultDims(preset string) (pwplDims, bool) {
	switch preset {
	case PowerplantTypeCoolingTower:
		return pwplDims{Width: 8.60, Depth: 8.60, Height: 11.40}, true
	case PowerplantTypeTransformerBank:
		return pwplDims{Width: 4.40, Depth: 3.10, Height: 3.60}, true
	case PowerplantTypeTurbineGenerator:
		return pwplDims{Width: 6.20, Depth: 3.40, Height: 3.10}, true
	case PowerplantTypePylonTower:
		return pwplDims{Width: 5.20, Depth: 3.80, Height: 12.60}, true
	case PowerplantTypeControlPanel:
		return pwplDims{Width: 3.40, Depth: 1.55, Height: 1.65}, true
	case PowerplantTypePipeManifold:
		return pwplDims{Width: 3.60, Depth: 2.20, Height: 2.15}, true
	case PowerplantTypeSolarArray:
		return pwplDims{Width: 4.60, Depth: 3.20, Height: 3.15}, true
	case PowerplantTypeSubstationYard:
		return pwplDims{Width: 18.00, Depth: 15.00, Height: 11.40}, true
	default:
		return pwplDims{}, false
	}
}

func pwplResolvePalette(style string) (pwplPalette, bool) {
	switch style {
	case PowerplantStyleIndustrialSteel:
		return pwplPalette{
			pouredConcrete:   pwplMatDef{color: math3d.Vec4{X: 0.56, Y: 0.57, Z: 0.55, W: 1.0}, roughness: 0.88, metallic: 0.02},
			galvanizedSteel:  pwplMatDef{color: math3d.Vec4{X: 0.64, Y: 0.67, Z: 0.70, W: 1.0}, roughness: 0.38, metallic: 0.80},
			darkIron:         pwplMatDef{color: math3d.Vec4{X: 0.22, Y: 0.24, Z: 0.26, W: 1.0}, roughness: 0.48, metallic: 0.82},
			turbineEnamel:    pwplMatDef{color: math3d.Vec4{X: 0.22, Y: 0.36, Z: 0.44, W: 1.0}, roughness: 0.36, metallic: 0.32},
			ceramicInsulator: pwplMatDef{color: math3d.Vec4{X: 0.46, Y: 0.25, Z: 0.18, W: 1.0}, roughness: 0.18, metallic: 0.02},
			copperBusbar:     pwplMatDef{color: math3d.Vec4{X: 0.84, Y: 0.48, Z: 0.26, W: 1.0}, roughness: 0.24, metallic: 0.92},
			hazardYellow:     pwplMatDef{color: math3d.Vec4{X: 0.92, Y: 0.70, Z: 0.10, W: 1.0}, roughness: 0.42, metallic: 0.08},
			solarSilicon:     pwplMatDef{color: math3d.Vec4{X: 0.09, Y: 0.18, Z: 0.38, W: 1.0}, roughness: 0.14, metallic: 0.42},
			beaconEmissive: pwplMatDef{
				color:     math3d.Vec4{X: 0.98, Y: 0.20, Z: 0.14, W: 1.0},
				roughness: 0.22,
				metallic:  0.05,
				emissive:  math3d.Vec3{X: 2.60, Y: 0.28, Z: 0.14},
			},
			panelEmissive: pwplMatDef{
				color:     math3d.Vec4{X: 0.26, Y: 0.92, Z: 0.62, W: 1.0},
				roughness: 0.28,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 0.32, Y: 1.65, Z: 0.96},
			},
			gaugeGlass: pwplMatDef{
				color:        math3d.Vec4{X: 0.78, Y: 0.88, Z: 0.92, W: 0.42},
				roughness:    0.08,
				metallic:     0.05,
				transmission: 0.55,
				ior:          1.50,
				alphaMode:    render3d.AlphaBlend,
				doubleSided:  true,
			},
			gravelPad: pwplMatDef{color: math3d.Vec4{X: 0.38, Y: 0.39, Z: 0.37, W: 1.0}, roughness: 0.94, metallic: 0.0},
			alertMode: false,

			skyZenith:  "#3c5d7e",
			skyHorizon: "#b9c5ce",
			skyGround:  "#3f4346",
			ambientHex: "#9aaab6",
			fogHex:     "#b8c2ca",
			keyHex:     "#fff3e0",
			rimHex:     "#9ec2dc",
			pointHex:   "#ff8a48",
			ambInt:     0.44,
			iblInt:     0.52,
			keyInt:     2.25,
			rimInt:     0.70,
			pointInt:   1.35,
			exposure:   1.02,
			fogDensity: 0.008,
		}, true

	case PowerplantStyleSovietConcrete:
		return pwplPalette{
			pouredConcrete:   pwplMatDef{color: math3d.Vec4{X: 0.48, Y: 0.48, Z: 0.45, W: 1.0}, roughness: 0.92, metallic: 0.02},
			galvanizedSteel:  pwplMatDef{color: math3d.Vec4{X: 0.52, Y: 0.54, Z: 0.51, W: 1.0}, roughness: 0.50, metallic: 0.72},
			darkIron:         pwplMatDef{color: math3d.Vec4{X: 0.24, Y: 0.22, Z: 0.20, W: 1.0}, roughness: 0.60, metallic: 0.76},
			turbineEnamel:    pwplMatDef{color: math3d.Vec4{X: 0.30, Y: 0.40, Z: 0.32, W: 1.0}, roughness: 0.52, metallic: 0.22},
			ceramicInsulator: pwplMatDef{color: math3d.Vec4{X: 0.56, Y: 0.52, Z: 0.44, W: 1.0}, roughness: 0.24, metallic: 0.02},
			copperBusbar:     pwplMatDef{color: math3d.Vec4{X: 0.72, Y: 0.44, Z: 0.24, W: 1.0}, roughness: 0.34, metallic: 0.86},
			hazardYellow:     pwplMatDef{color: math3d.Vec4{X: 0.82, Y: 0.58, Z: 0.14, W: 1.0}, roughness: 0.54, metallic: 0.05},
			solarSilicon:     pwplMatDef{color: math3d.Vec4{X: 0.14, Y: 0.22, Z: 0.32, W: 1.0}, roughness: 0.20, metallic: 0.38},
			beaconEmissive: pwplMatDef{
				color:     math3d.Vec4{X: 0.95, Y: 0.26, Z: 0.12, W: 1.0},
				roughness: 0.28,
				metallic:  0.04,
				emissive:  math3d.Vec3{X: 2.30, Y: 0.40, Z: 0.12},
			},
			panelEmissive: pwplMatDef{
				color:     math3d.Vec4{X: 0.94, Y: 0.74, Z: 0.26, W: 1.0},
				roughness: 0.32,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 1.55, Y: 1.08, Z: 0.24},
			},
			gaugeGlass: pwplMatDef{
				color:        math3d.Vec4{X: 0.76, Y: 0.80, Z: 0.72, W: 0.46},
				roughness:    0.14,
				metallic:     0.04,
				transmission: 0.48,
				ior:          1.50,
				alphaMode:    render3d.AlphaBlend,
				doubleSided:  true,
			},
			gravelPad: pwplMatDef{color: math3d.Vec4{X: 0.34, Y: 0.34, Z: 0.31, W: 1.0}, roughness: 0.95, metallic: 0.0},
			alertMode: false,

			skyZenith:  "#505c64",
			skyHorizon: "#a6aba6",
			skyGround:  "#3b3c38",
			ambientHex: "#8c928e",
			fogHex:     "#9ea49e",
			keyHex:     "#ebe4d4",
			rimHex:     "#a4b2b0",
			pointHex:   "#ff9642",
			ambInt:     0.42,
			iblInt:     0.46,
			keyInt:     1.85,
			rimInt:     0.58,
			pointInt:   1.50,
			exposure:   0.98,
			fogDensity: 0.012,
		}, true

	case PowerplantStyleCleanSolar:
		return pwplPalette{
			pouredConcrete:   pwplMatDef{color: math3d.Vec4{X: 0.74, Y: 0.75, Z: 0.73, W: 1.0}, roughness: 0.80, metallic: 0.02},
			galvanizedSteel:  pwplMatDef{color: math3d.Vec4{X: 0.78, Y: 0.81, Z: 0.84, W: 1.0}, roughness: 0.28, metallic: 0.86},
			darkIron:         pwplMatDef{color: math3d.Vec4{X: 0.28, Y: 0.31, Z: 0.35, W: 1.0}, roughness: 0.40, metallic: 0.80},
			turbineEnamel:    pwplMatDef{color: math3d.Vec4{X: 0.88, Y: 0.90, Z: 0.92, W: 1.0}, roughness: 0.26, metallic: 0.20},
			ceramicInsulator: pwplMatDef{color: math3d.Vec4{X: 0.82, Y: 0.88, Z: 0.90, W: 1.0}, roughness: 0.14, metallic: 0.02},
			copperBusbar:     pwplMatDef{color: math3d.Vec4{X: 0.88, Y: 0.56, Z: 0.30, W: 1.0}, roughness: 0.20, metallic: 0.94},
			hazardYellow:     pwplMatDef{color: math3d.Vec4{X: 0.96, Y: 0.76, Z: 0.12, W: 1.0}, roughness: 0.34, metallic: 0.08},
			solarSilicon:     pwplMatDef{color: math3d.Vec4{X: 0.06, Y: 0.16, Z: 0.46, W: 1.0}, roughness: 0.10, metallic: 0.48},
			beaconEmissive: pwplMatDef{
				color:     math3d.Vec4{X: 1.00, Y: 0.28, Z: 0.18, W: 1.0},
				roughness: 0.20,
				metallic:  0.04,
				emissive:  math3d.Vec3{X: 2.20, Y: 0.36, Z: 0.18},
			},
			panelEmissive: pwplMatDef{
				color:     math3d.Vec4{X: 0.22, Y: 0.84, Z: 0.98, W: 1.0},
				roughness: 0.22,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 0.28, Y: 1.50, Z: 2.05},
			},
			gaugeGlass: pwplMatDef{
				color:        math3d.Vec4{X: 0.84, Y: 0.94, Z: 0.98, W: 0.38},
				roughness:    0.06,
				metallic:     0.04,
				transmission: 0.62,
				ior:          1.50,
				alphaMode:    render3d.AlphaBlend,
				doubleSided:  true,
			},
			gravelPad: pwplMatDef{color: math3d.Vec4{X: 0.58, Y: 0.57, Z: 0.54, W: 1.0}, roughness: 0.90, metallic: 0.0},
			alertMode: false,

			skyZenith:  "#2b74c2",
			skyHorizon: "#d6e8f6",
			skyGround:  "#747972",
			ambientHex: "#c2d6e8",
			fogHex:     "#d8e6f0",
			keyHex:     "#fffaf0",
			rimHex:     "#bfe4ff",
			pointHex:   "#58c8ff",
			ambInt:     0.52,
			iblInt:     0.62,
			keyInt:     2.65,
			rimInt:     0.78,
			pointInt:   1.20,
			exposure:   1.04,
			fogDensity: 0.005,
		}, true

	case PowerplantStyleReactorAlert:
		return pwplPalette{
			pouredConcrete:   pwplMatDef{color: math3d.Vec4{X: 0.34, Y: 0.35, Z: 0.37, W: 1.0}, roughness: 0.90, metallic: 0.04},
			galvanizedSteel:  pwplMatDef{color: math3d.Vec4{X: 0.44, Y: 0.46, Z: 0.50, W: 1.0}, roughness: 0.42, metallic: 0.82},
			darkIron:         pwplMatDef{color: math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.18, W: 1.0}, roughness: 0.46, metallic: 0.86},
			turbineEnamel:    pwplMatDef{color: math3d.Vec4{X: 0.42, Y: 0.16, Z: 0.16, W: 1.0}, roughness: 0.38, metallic: 0.34},
			ceramicInsulator: pwplMatDef{color: math3d.Vec4{X: 0.36, Y: 0.22, Z: 0.20, W: 1.0}, roughness: 0.20, metallic: 0.02},
			copperBusbar:     pwplMatDef{color: math3d.Vec4{X: 0.86, Y: 0.46, Z: 0.22, W: 1.0}, roughness: 0.26, metallic: 0.92},
			hazardYellow:     pwplMatDef{color: math3d.Vec4{X: 0.96, Y: 0.62, Z: 0.08, W: 1.0}, roughness: 0.40, metallic: 0.10},
			solarSilicon:     pwplMatDef{color: math3d.Vec4{X: 0.08, Y: 0.12, Z: 0.26, W: 1.0}, roughness: 0.14, metallic: 0.46},
			beaconEmissive: pwplMatDef{
				color:     math3d.Vec4{X: 1.00, Y: 0.14, Z: 0.08, W: 1.0},
				roughness: 0.18,
				metallic:  0.04,
				emissive:  math3d.Vec3{X: 4.20, Y: 0.34, Z: 0.14},
			},
			panelEmissive: pwplMatDef{
				color:     math3d.Vec4{X: 1.00, Y: 0.46, Z: 0.14, W: 1.0},
				roughness: 0.24,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 3.10, Y: 0.95, Z: 0.18},
			},
			gaugeGlass: pwplMatDef{
				color:        math3d.Vec4{X: 0.86, Y: 0.72, Z: 0.70, W: 0.44},
				roughness:    0.10,
				metallic:     0.06,
				transmission: 0.50,
				ior:          1.50,
				alphaMode:    render3d.AlphaBlend,
				doubleSided:  true,
			},
			gravelPad: pwplMatDef{color: math3d.Vec4{X: 0.22, Y: 0.22, Z: 0.24, W: 1.0}, roughness: 0.94, metallic: 0.0},
			alertMode: true,

			skyZenith:  "#141624",
			skyHorizon: "#442228",
			skyGround:  "#1a181c",
			ambientHex: "#624652",
			fogHex:     "#382228",
			keyHex:     "#9eb4dc",
			rimHex:     "#ff5838",
			pointHex:   "#ff341e",
			ambInt:     0.28,
			iblInt:     0.32,
			keyInt:     1.15,
			rimInt:     1.10,
			pointInt:   3.20,
			exposure:   1.08,
			fogDensity: 0.015,
		}, true

	default:
		return pwplPalette{}, false
	}
}

func pwplIsPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func pwplResolveOptions(opts PowerplantOptions) (pwplResolvedOptions, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultPowerplantType
	}
	defDims, ok := pwplDefaultDims(preset)
	if !ok {
		return pwplResolvedOptions{}, fmt.Errorf("scene: unknown powerplant type %q (supported: %s)", opts.Type, strings.Join(PowerplantTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultPowerplantStyle
	}
	pal, ok := pwplResolvePalette(style)
	if !ok {
		return pwplResolvedOptions{}, fmt.Errorf("scene: unknown powerplant style %q (supported: %s)", opts.Style, strings.Join(PowerplantStyles(), ", "))
	}

	w := opts.Width
	if w == 0 {
		w = defDims.Width
	} else if !pwplIsPositiveFinite(w) {
		return pwplResolvedOptions{}, fmt.Errorf("scene: powerplant width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defDims.Depth
	} else if !pwplIsPositiveFinite(d) {
		return pwplResolvedOptions{}, fmt.Errorf("scene: powerplant depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defDims.Height
	} else if !pwplIsPositiveFinite(h) {
		return pwplResolvedOptions{}, fmt.Errorf("scene: powerplant height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultPowerplantSeed
	}

	return pwplResolvedOptions{
		preset:  preset,
		style:   style,
		defDims: defDims,
		width:   w,
		depth:   d,
		height:  h,
		seed:    seed,
		palette: pal,
	}, nil
}

// pwplRNG is a deterministic xorshift64* PRNG for industrial prop variation.
type pwplRNG struct {
	state uint64
}

func pwplNewRNG(seed int64) *pwplRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x51a7b3c9d1e2f405
	}
	return &pwplRNG{state: s}
}

func (r *pwplRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *pwplRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *pwplRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

// pwplMeshBuilder accumulates indexed triangle geometry with world-scale UVs and outward unit normals.
type pwplMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func pwplNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func pwplCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func pwplSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func pwplClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func pwplTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *pwplMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *pwplMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := pwplNormalize3(n)
	i0 := b.AddVertex(p0, nn, pwplTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, pwplTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, pwplTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *pwplMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := pwplNormalize3(n)
	i0 := b.AddVertex(p0, nn, pwplTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, pwplTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, pwplTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, pwplTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

func (b *pwplMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
	if x1 <= x0+1e-7 || y1 <= y0+1e-7 || z1 <= z0+1e-7 {
		return
	}
	b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0})
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0})
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1})
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1})
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0})
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0})
}

func (b *pwplMeshBuilder) AddRotatedBoxY(cx, cz, sx, sz, y0, y1, yawRad float64) {
	if sx <= 1e-7 || sz <= 1e-7 || y1 <= y0+1e-7 {
		return
	}
	hx, hz := sx*0.5, sz*0.5
	c, s := math.Cos(yawRad), math.Sin(yawRad)
	xf := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{cx + lx*c + lz*s, ly, cz - lx*s + lz*c}
	}
	nxf := func(nx, ny, nz float64) [3]float64 {
		return [3]float64{nx*c + nz*s, ny, -nx*s + nz*c}
	}
	b.AddQuad(xf(-hx, y1, hz), xf(hx, y1, hz), xf(hx, y1, -hz), xf(-hx, y1, -hz), [3]float64{0, 1, 0})
	b.AddQuad(xf(-hx, y0, -hz), xf(hx, y0, -hz), xf(hx, y0, hz), xf(-hx, y0, hz), [3]float64{0, -1, 0})
	b.AddQuad(xf(-hx, y0, hz), xf(hx, y0, hz), xf(hx, y1, hz), xf(-hx, y1, hz), nxf(0, 0, 1))
	b.AddQuad(xf(hx, y0, -hz), xf(-hx, y0, -hz), xf(-hx, y1, -hz), xf(hx, y1, -hz), nxf(0, 0, -1))
	b.AddQuad(xf(hx, y0, hz), xf(hx, y0, -hz), xf(hx, y1, -hz), xf(hx, y1, hz), nxf(1, 0, 0))
	b.AddQuad(xf(-hx, y0, -hz), xf(-hx, y0, hz), xf(-hx, y1, hz), xf(-hx, y1, -hz), nxf(-1, 0, 0))
}

// addTiltedBoxX emits a box centered at (cx, cy, cz) pitched around the X axis by pitchRad.
func (b *pwplMeshBuilder) AddTiltedBoxX(cx, cy, cz, sx, sy, sz, pitchRad float64) {
	if sx <= 1e-7 || sy <= 1e-7 || sz <= 1e-7 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c, s := math.Cos(pitchRad), math.Sin(pitchRad)
	xf := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			cx + lx,
			cy + ly*c - lz*s,
			cz + ly*s + lz*c,
		}
	}
	nxf := func(nx, ny, nz float64) [3]float64 {
		return [3]float64{nx, ny*c - nz*s, ny*s + nz*c}
	}
	b.AddQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), nxf(0, 1, 0))
	b.AddQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), nxf(0, -1, 0))
	b.AddQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), nxf(0, 0, 1))
	b.AddQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), nxf(0, 0, -1))
	b.AddQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), nxf(1, 0, 0))
	b.AddQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), nxf(-1, 0, 0))
}

func (b *pwplMeshBuilder) AddCylinderY(cx, cz, y0, y1, rBot, rTop float64, segs int) {
	if y1 <= y0+1e-7 || (rBot <= 1e-7 && rTop <= 1e-7) || segs < 3 {
		return
	}
	dy := y1 - y0
	dr := rBot - rTop
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		pB0 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		pB1 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		pT0 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}
		pT1 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}

		n0 := pwplNormalize3([3]float64{c0 * dy, dr, s0 * dy})
		n1 := pwplNormalize3([3]float64{c1 * dy, dr, s1 * dy})

		i0 := b.AddVertex(pB0, n0, math3d.Vec2{X: u0, Y: 0})
		i1 := b.AddVertex(pB1, n1, math3d.Vec2{X: u1, Y: 0})
		i2 := b.AddVertex(pT1, n1, math3d.Vec2{X: u1, Y: float32(dy)})
		i3 := b.AddVertex(pT0, n0, math3d.Vec2{X: u0, Y: float32(dy)})
		b.Idx = append(b.Idx, i0, i2, i1, i0, i3, i2)

		if rTop > 1e-7 {
			b.AddTri([3]float64{cx, y1, cz}, pT1, pT0, [3]float64{0, 1, 0})
		}
		if rBot > 1e-7 {
			b.AddTri([3]float64{cx, y0, cz}, pB0, pB1, [3]float64{0, -1, 0})
		}
	}
}

func (b *pwplMeshBuilder) AddHollowRingY(cx, cz, y0, y1, rOut, rIn float64, segs int) {
	if y1 <= y0+1e-7 || rOut <= rIn+1e-6 || rIn <= 1e-6 || segs < 6 {
		return
	}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		oB0 := [3]float64{cx + rOut*c0, y0, cz + rOut*s0}
		oB1 := [3]float64{cx + rOut*c1, y0, cz + rOut*s1}
		oT0 := [3]float64{cx + rOut*c0, y1, cz + rOut*s0}
		oT1 := [3]float64{cx + rOut*c1, y1, cz + rOut*s1}

		iB0 := [3]float64{cx + rIn*c0, y0, cz + rIn*s0}
		iB1 := [3]float64{cx + rIn*c1, y0, cz + rIn*s1}
		iT0 := [3]float64{cx + rIn*c0, y1, cz + rIn*s0}
		iT1 := [3]float64{cx + rIn*c1, y1, cz + rIn*s1}

		nOut := pwplNormalize3([3]float64{c0 + c1, 0, s0 + s1})
		b.AddQuad(oB0, oT0, oT1, oB1, nOut)
		nIn := pwplNormalize3([3]float64{-(c0 + c1), 0, -(s0 + s1)})
		b.AddQuad(iB1, iT1, iT0, iB0, nIn)
		b.AddQuad(oT0, iT0, iT1, oT1, [3]float64{0, 1, 0})
		b.AddQuad(oB1, iB1, iB0, oB0, [3]float64{0, -1, 0})
	}
}

// addTubeBetween emits a capped cylindrical strut or pipe between p0 and p1.
func (b *pwplMeshBuilder) AddTubeBetween(p0, p1 [3]float64, r0, r1 float64, segs int) {
	dir := pwplSub3(p1, p0)
	length := math.Sqrt(dir[0]*dir[0] + dir[1]*dir[1] + dir[2]*dir[2])
	if length < 1e-6 || (r0 <= 1e-7 && r1 <= 1e-7) || segs < 3 {
		return
	}
	w := [3]float64{dir[0] / length, dir[1] / length, dir[2] / length}
	ref := [3]float64{0, 1, 0}
	if math.Abs(w[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u := pwplNormalize3(pwplCross3(ref, w))
	v := pwplNormalize3(pwplCross3(w, u))

	ringPt := func(c [3]float64, r, a float64) [3]float64 {
		ca, sa := math.Cos(a), math.Sin(a)
		return [3]float64{
			c[0] + r*(u[0]*ca+v[0]*sa),
			c[1] + r*(u[1]*ca+v[1]*sa),
			c[2] + r*(u[2]*ca+v[2]*sa),
		}
	}
	ringNrm := func(a float64) [3]float64 {
		ca, sa := math.Cos(a), math.Sin(a)
		return pwplNormalize3([3]float64{
			u[0]*ca + v[0]*sa,
			u[1]*ca + v[1]*sa,
			u[2]*ca + v[2]*sa,
		})
	}

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		q00 := ringPt(p0, r0, a0)
		q01 := ringPt(p0, r0, a1)
		q10 := ringPt(p1, r1, a0)
		q11 := ringPt(p1, r1, a1)

		nMid := pwplNormalize3([3]float64{
			ringNrm(a0)[0] + ringNrm(a1)[0],
			ringNrm(a0)[1] + ringNrm(a1)[1],
			ringNrm(a0)[2] + ringNrm(a1)[2],
		})
		b.AddQuad(q00, q01, q11, q10, nMid)
		if r0 > 1e-7 {
			b.AddTri(p0, q01, q00, [3]float64{-w[0], -w[1], -w[2]})
		}
		if r1 > 1e-7 {
			b.AddTri(p1, q10, q11, w)
		}
	}
}

// addSphere emits a UV sphere centered at (cx, cy, cz) with radius r.
func (b *pwplMeshBuilder) AddSphere(cx, cy, cz, r float64, rings, segs int) {
	if r <= 1e-7 || rings < 3 || segs < 5 {
		return
	}
	pt := func(ri, si int) ([3]float64, [3]float64) {
		theta := math.Pi * float64(ri) / float64(rings)
		phi := 2 * math.Pi * float64(si) / float64(segs)
		st, ct := math.Sin(theta), math.Cos(theta)
		cp, sp := math.Cos(phi), math.Sin(phi)
		nx, ny, nz := st*cp, ct, st*sp
		return [3]float64{cx + r*nx, cy + r*ny, cz + r*nz}, [3]float64{nx, ny, nz}
	}
	for ri := 0; ri < rings; ri++ {
		for si := 0; si < segs; si++ {
			p00, n00 := pt(ri, si)
			p01, n01 := pt(ri, si+1)
			p10, n10 := pt(ri+1, si)
			p11, n11 := pt(ri+1, si+1)
			u0 := float32(float64(si) / float64(segs))
			u1 := float32(float64(si+1) / float64(segs))
			v0 := float32(float64(ri) / float64(rings))
			v1 := float32(float64(ri+1) / float64(rings))
			if ri > 0 {
				i0 := b.AddVertex(p00, n00, math3d.Vec2{X: u0, Y: v0})
				i1 := b.AddVertex(p10, n10, math3d.Vec2{X: u0, Y: v1})
				i2 := b.AddVertex(p01, n01, math3d.Vec2{X: u1, Y: v0})
				b.Idx = append(b.Idx, i0, i1, i2)
			}
			if ri < rings-1 {
				i0 := b.AddVertex(p01, n01, math3d.Vec2{X: u1, Y: v0})
				i1 := b.AddVertex(p10, n10, math3d.Vec2{X: u0, Y: v1})
				i2 := b.AddVertex(p11, n11, math3d.Vec2{X: u1, Y: v1})
				b.Idx = append(b.Idx, i0, i1, i2)
			}
		}
	}
}

// addHyperboloidShell emits a thick-walled natural-draft cooling tower hyperboloid shell
// from y0 to y1 with throat height yThroat, waist radius rThroat, base radius rBase,
// top radius rTop, and wall thickness wallT.
func (b *pwplMeshBuilder) addHyperboloidShell(cx, cz, y0, y1, yThroat, rBase, rThroat, rTop, wallT float64, rings, segs int) {
	if y1 <= y0+1e-6 || rings < 4 || segs < 12 || wallT <= 1e-6 {
		return
	}
	radiusAt := func(y float64) float64 {
		if y <= yThroat {
			denom := max(1e-6, yThroat-y0)
			u := (yThroat - y) / denom
			return math.Sqrt(rThroat*rThroat + (rBase*rBase-rThroat*rThroat)*u*u)
		}
		denom := max(1e-6, y1-yThroat)
		u := (y - yThroat) / denom
		return math.Sqrt(rThroat*rThroat + (rTop*rTop-rThroat*rThroat)*u*u)
	}
	slopeAt := func(y float64) float64 {
		eps := (y1 - y0) * 1e-3
		ya := pwplClamp(y-eps, y0, y1)
		yb := pwplClamp(y+eps, y0, y1)
		if yb <= ya+1e-9 {
			return 0
		}
		return (radiusAt(yb) - radiusAt(ya)) / (yb - ya)
	}

	for ri := 0; ri < rings; ri++ {
		ya := y0 + (y1-y0)*float64(ri)/float64(rings)
		yb := y0 + (y1-y0)*float64(ri+1)/float64(rings)
		rOutA, rOutB := radiusAt(ya), radiusAt(yb)
		rInA, rInB := max(0.2, rOutA-wallT), max(0.2, rOutB-wallT)
		drdyA, drdyB := slopeAt(ya), slopeAt(yb)
		vA := float32(ya - y0)
		vB := float32(yb - y0)

		for si := 0; si < segs; si++ {
			a0 := 2 * math.Pi * float64(si) / float64(segs)
			a1 := 2 * math.Pi * float64(si+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			u0 := float32(float64(si) / float64(segs) * 4.0)
			u1 := float32(float64(si+1) / float64(segs) * 4.0)

			// Outer wall
			oA0 := [3]float64{cx + rOutA*c0, ya, cz + rOutA*s0}
			oA1 := [3]float64{cx + rOutA*c1, ya, cz + rOutA*s1}
			oB0 := [3]float64{cx + rOutB*c0, yb, cz + rOutB*s0}
			oB1 := [3]float64{cx + rOutB*c1, yb, cz + rOutB*s1}

			noA0 := pwplNormalize3([3]float64{c0, -drdyA, s0})
			noA1 := pwplNormalize3([3]float64{c1, -drdyA, s1})
			noB0 := pwplNormalize3([3]float64{c0, -drdyB, s0})
			noB1 := pwplNormalize3([3]float64{c1, -drdyB, s1})

			i0 := b.AddVertex(oA0, noA0, math3d.Vec2{X: u0, Y: vA})
			i1 := b.AddVertex(oA1, noA1, math3d.Vec2{X: u1, Y: vA})
			i2 := b.AddVertex(oB1, noB1, math3d.Vec2{X: u1, Y: vB})
			i3 := b.AddVertex(oB0, noB0, math3d.Vec2{X: u0, Y: vB})
			b.Idx = append(b.Idx, i0, i2, i1, i0, i3, i2)

			// Inner wall
			inA0 := [3]float64{cx + rInA*c0, ya, cz + rInA*s0}
			inA1 := [3]float64{cx + rInA*c1, ya, cz + rInA*s1}
			inB0 := [3]float64{cx + rInB*c0, yb, cz + rInB*s0}
			inB1 := [3]float64{cx + rInB*c1, yb, cz + rInB*s1}

			niA0 := pwplNormalize3([3]float64{-c0, drdyA, -s0})
			niA1 := pwplNormalize3([3]float64{-c1, drdyA, -s1})
			niB0 := pwplNormalize3([3]float64{-c0, drdyB, -s0})
			niB1 := pwplNormalize3([3]float64{-c1, drdyB, -s1})

			j0 := b.AddVertex(inA0, niA0, math3d.Vec2{X: u0, Y: vA})
			j1 := b.AddVertex(inA1, niA1, math3d.Vec2{X: u1, Y: vA})
			j2 := b.AddVertex(inB1, niB1, math3d.Vec2{X: u1, Y: vB})
			j3 := b.AddVertex(inB0, niB0, math3d.Vec2{X: u0, Y: vB})
			b.Idx = append(b.Idx, j0, j1, j2, j0, j2, j3)

			// Bottom rim on first ring
			if ri == 0 {
				b.AddQuad(oA1, inA1, inA0, oA0, [3]float64{0, -1, 0})
			}
			// Top rim on last ring
			if ri == rings-1 {
				b.AddQuad(oB0, inB0, inB1, oB1, [3]float64{0, 1, 0})
			}
		}
	}
}

// addTorus emits a torus in a plane perpendicular to axis (ax, ay, az), used for handwheels and rings.
func (b *pwplMeshBuilder) AddTorus(center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majorSegs < 8 || minorSegs < 5 {
		return
	}
	w := pwplNormalize3(axis)
	ref := [3]float64{0, 1, 0}
	if math.Abs(w[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u := pwplNormalize3(pwplCross3(ref, w))
	v := pwplNormalize3(pwplCross3(w, u))

	ptNrm := func(i, j int) ([3]float64, [3]float64) {
		a := 2 * math.Pi * float64(i) / float64(majorSegs)
		bAng := 2 * math.Pi * float64(j) / float64(minorSegs)
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(bAng), math.Sin(bAng)
		rad := [3]float64{u[0]*ca + v[0]*sa, u[1]*ca + v[1]*sa, u[2]*ca + v[2]*sa}
		nrm := pwplNormalize3([3]float64{rad[0]*cb + w[0]*sb, rad[1]*cb + w[1]*sb, rad[2]*cb + w[2]*sb})
		pt := [3]float64{
			center[0] + majorR*rad[0] + minorR*nrm[0],
			center[1] + majorR*rad[1] + minorR*nrm[1],
			center[2] + majorR*rad[2] + minorR*nrm[2],
		}
		return pt, nrm
	}

	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			p00, n00 := ptNrm(i, j)
			p10, n10 := ptNrm(i+1, j)
			p11, n11 := ptNrm(i+1, j+1)
			p01, n01 := ptNrm(i, j+1)
			u0 := float32(float64(i) / float64(majorSegs))
			u1 := float32(float64(i+1) / float64(majorSegs))
			v0 := float32(float64(j) / float64(minorSegs))
			v1 := float32(float64(j+1) / float64(minorSegs))

			i0 := b.AddVertex(p00, n00, math3d.Vec2{X: u0, Y: v0})
			i1 := b.AddVertex(p10, n10, math3d.Vec2{X: u1, Y: v0})
			i2 := b.AddVertex(p11, n11, math3d.Vec2{X: u1, Y: v1})
			i3 := b.AddVertex(p01, n01, math3d.Vec2{X: u0, Y: v1})
			b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
		}
	}
}

func (b *pwplMeshBuilder) InternalAppendTransformed(src *pwplMeshBuilder, dx, dy, dz, yawRad, scale float64) {
	if len(src.Pos) == 0 {
		return
	}
	c, s := math.Cos(yawRad), math.Sin(yawRad)
	base := uint32(len(b.Pos))
	for i := range src.Pos {
		p := src.Pos[i]
		px := float64(p.X) * scale
		py := float64(p.Y) * scale
		pz := float64(p.Z) * scale
		rx := px*c + pz*s + dx
		ry := py + dy
		rz := -px*s + pz*c + dz
		b.Pos = append(b.Pos, math3d.Vec3{X: float32(rx), Y: float32(ry), Z: float32(rz)})

		n := src.Nrm[i]
		nx := float64(n.X)*c + float64(n.Z)*s
		ny := float64(n.Y)
		nz := -float64(n.X)*s + float64(n.Z)*c
		nn := pwplNormalize3([3]float64{nx, ny, nz})
		b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func (b *pwplMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	if len(b.Pos) == 0 {
		return
	}
	invSx, invSy, invSz := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		p := b.Pos[i]
		b.Pos[i] = math3d.Vec3{
			X: float32(float64(p.X) * sx),
			Y: float32(float64(p.Y)*sy + dy),
			Z: float32(float64(p.Z) * sz),
		}
		n := b.Nrm[i]
		nn := pwplNormalize3([3]float64{
			float64(n.X) * invSx,
			float64(n.Y) * invSy,
			float64(n.Z) * invSz,
		})
		b.Nrm[i] = math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])}
	}
}

type pwplBuilderSet struct {
	pouredConcrete   pwplMeshBuilder
	galvanizedSteel  pwplMeshBuilder
	darkIron         pwplMeshBuilder
	turbineEnamel    pwplMeshBuilder
	ceramicInsulator pwplMeshBuilder
	copperBusbar     pwplMeshBuilder
	hazardYellow     pwplMeshBuilder
	solarSilicon     pwplMeshBuilder
	beaconEmissive   pwplMeshBuilder
	panelEmissive    pwplMeshBuilder
	gaugeGlass       pwplMeshBuilder
	gravelPad        pwplMeshBuilder
}

func pwplAllBuilders(bs *pwplBuilderSet) []*pwplMeshBuilder {
	return []*pwplMeshBuilder{
		&bs.pouredConcrete,
		&bs.galvanizedSteel,
		&bs.darkIron,
		&bs.turbineEnamel,
		&bs.ceramicInsulator,
		&bs.copperBusbar,
		&bs.hazardYellow,
		&bs.solarSilicon,
		&bs.beaconEmissive,
		&bs.panelEmissive,
		&bs.gaugeGlass,
		&bs.gravelPad,
	}
}

func pwplBoundsY(bs *pwplBuilderSet) (float64, float64) {
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, b := range pwplAllBuilders(bs) {
		for _, p := range b.Pos {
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

func pwplAppendSub(dst *pwplBuilderSet, dx, dy, dz, yawRad, scale float64, build func(*pwplBuilderSet)) {
	var sub pwplBuilderSet
	build(&sub)
	dstAll := pwplAllBuilders(dst)
	subAll := pwplAllBuilders(&sub)
	for i := range dstAll {
		dstAll[i].InternalAppendTransformed(subAll[i], dx, dy, dz, yawRad, scale)
	}
}

// pwplAddInsulatorStack emits a ribbed glazed ceramic high-voltage insulator bushing along p0 -> p1.
func pwplAddInsulatorStack(bs *pwplBuilderSet, p0, p1 [3]float64, coreR, shedR float64, sheds int) {
	dir := pwplSub3(p1, p0)
	length := math.Sqrt(dir[0]*dir[0] + dir[1]*dir[1] + dir[2]*dir[2])
	if length < 1e-5 || sheds < 2 {
		return
	}
	bs.ceramicInsulator.AddTubeBetween(p0, p1, coreR, coreR*0.92, 10)
	for i := 0; i < sheds; i++ {
		t0 := 0.12 + 0.76*float64(i)/float64(sheds)
		t1 := t0 + 0.36/float64(sheds)
		if t1 > 0.94 {
			t1 = 0.94
		}
		a := [3]float64{p0[0] + dir[0]*t0, p0[1] + dir[1]*t0, p0[2] + dir[2]*t0}
		bPt := [3]float64{p0[0] + dir[0]*t1, p0[1] + dir[1]*t1, p0[2] + dir[2]*t1}
		bs.ceramicInsulator.AddTubeBetween(a, bPt, shedR, shedR*0.76, 10)
	}
	// Top metallic terminal cap
	capStart := [3]float64{p0[0] + dir[0]*0.92, p0[1] + dir[1]*0.92, p0[2] + dir[2]*0.92}
	bs.copperBusbar.AddTubeBetween(capStart, p1, coreR*1.15, coreR*0.85, 8)
}

// pwplAddHandwheel emits a spoked industrial valve handwheel centered at center with axle direction axis.
func pwplAddHandwheel(bs *pwplBuilderSet, center, axis [3]float64, radius float64, hazardRim bool) {
	rimBuilder := &bs.darkIron
	if hazardRim {
		rimBuilder = &bs.hazardYellow
	}
	rimBuilder.AddTorus(center, axis, radius, radius*0.14, 16, 6)
	w := pwplNormalize3(axis)
	ref := [3]float64{0, 1, 0}
	if math.Abs(w[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u := pwplNormalize3(pwplCross3(ref, w))
	v := pwplNormalize3(pwplCross3(w, u))
	for k := 0; k < 4; k++ {
		ang := math.Pi * 0.5 * float64(k)
		ca, sa := math.Cos(ang), math.Sin(ang)
		tip := [3]float64{
			center[0] + radius*(u[0]*ca+v[0]*sa),
			center[1] + radius*(u[1]*ca+v[1]*sa),
			center[2] + radius*(u[2]*ca+v[2]*sa),
		}
		bs.darkIron.AddTubeBetween(center, tip, radius*0.09, radius*0.07, 6)
	}
	hubA := [3]float64{center[0] - w[0]*radius*0.18, center[1] - w[1]*radius*0.18, center[2] - w[2]*radius*0.18}
	hubB := [3]float64{center[0] + w[0]*radius*0.18, center[1] + w[1]*radius*0.18, center[2] + w[2]*radius*0.18}
	bs.copperBusbar.AddTubeBetween(hubA, hubB, radius*0.22, radius*0.22, 8)
}

// -----------------------------------------------------------------------------
// Preset 1: cooling-tower
// Hyperboloid reinforced-concrete natural-draft cooling tower with diagonal
// intake support struts, water basin ring, upper stiffening crown, ladder,
// and red aviation warning beacons.
// -----------------------------------------------------------------------------
func pwplBuildCoolingTower(bs *pwplBuilderSet, w, d, h float64, alertMode bool, rng *pwplRNG) {
	rFoot := min(w, d) * 0.49
	basinH := h * 0.065
	strutTopY := h * 0.165
	shellTopY := h * 0.955
	throatY := h * 0.72
	rBase := rFoot * 0.92
	rThroat := rFoot * (0.56 + rng.RangeF(-0.02, 0.02))
	rTop := rFoot * 0.63
	wallT := max(0.18, rFoot*0.055)

	// Cold-water concrete basin ring & inner sump floor
	bs.pouredConcrete.AddHollowRingY(0, 0, 0, basinH, rFoot, rFoot*0.86, 32)
	bs.pouredConcrete.AddCylinderY(0, 0, 0, basinH*0.55, rFoot*0.87, rFoot*0.87, 24)
	bs.darkIron.AddCylinderY(0, 0, basinH*0.55, basinH*0.72, rFoot*0.85, rFoot*0.85, 24)

	// Diagonal V-shaped intake support struts around perimeter
	strutPairs := 16
	for i := 0; i < strutPairs; i++ {
		aMid := 2 * math.Pi * float64(i) / float64(strutPairs)
		aLeft := aMid - math.Pi/float64(strutPairs)*0.82
		aRight := aMid + math.Pi/float64(strutPairs)*0.82
		rBot := rFoot * 0.93
		rTopRing := rBase * 0.975
		pTop := [3]float64{rTopRing * math.Cos(aMid), strutTopY + 0.08, rTopRing * math.Sin(aMid)}
		pBotL := [3]float64{rBot * math.Cos(aLeft), basinH * 0.85, rBot * math.Sin(aLeft)}
		pBotR := [3]float64{rBot * math.Cos(aRight), basinH * 0.85, rBot * math.Sin(aRight)}
		strutR := max(0.08, rFoot*0.026)
		bs.pouredConcrete.AddTubeBetween(pBotL, pTop, strutR, strutR*0.92, 6)
		bs.pouredConcrete.AddTubeBetween(pBotR, pTop, strutR, strutR*0.92, 6)
	}

	// Lower lintel ring beam supporting hyperboloid shell
	bs.pouredConcrete.AddHollowRingY(0, 0, strutTopY-0.14, strutTopY+0.16, rBase*1.03, rBase-wallT*1.15, 32)

	// Hyperboloid reinforced concrete shell
	bs.pouredConcrete.addHyperboloidShell(0, 0, strutTopY, shellTopY, throatY, rBase, rThroat, rTop, wallT, 18, 32)

	// Upper stiffening cornice ring + red/white-style hazard collar band
	bs.pouredConcrete.AddHollowRingY(0, 0, shellTopY-0.18, shellTopY+0.06, rTop+0.14, rTop-wallT, 32)
	bs.hazardYellow.AddHollowRingY(0, 0, shellTopY-0.46, shellTopY-0.22, rTop+0.04, rTop-0.02, 32)

	// External steel access ladder up +Z side
	ladZ := func(y float64) float64 {
		if y <= throatY {
			u := (throatY - y) / max(1e-6, throatY-strutTopY)
			return math.Sqrt(rThroat*rThroat+(rBase*rBase-rThroat*rThroat)*u*u) + 0.16
		}
		u := (y - throatY) / max(1e-6, shellTopY-throatY)
		return math.Sqrt(rThroat*rThroat+(rTop*rTop-rThroat*rThroat)*u*u) + 0.16
	}
	rungs := 22
	for i := 0; i < rungs; i++ {
		ya := strutTopY + (shellTopY-strutTopY)*float64(i)/float64(rungs)
		yb := strutTopY + (shellTopY-strutTopY)*float64(i+1)/float64(rungs)
		za, zb := ladZ(ya), ladZ(yb)
		bs.galvanizedSteel.AddTubeBetween([3]float64{-0.20, ya, za}, [3]float64{-0.20, yb, zb}, 0.028, 0.028, 5)
		bs.galvanizedSteel.AddTubeBetween([3]float64{0.20, ya, za}, [3]float64{0.20, yb, zb}, 0.028, 0.028, 5)
		bs.galvanizedSteel.AddTubeBetween([3]float64{-0.20, ya, za}, [3]float64{0.20, ya, za}, 0.020, 0.020, 5)
	}

	// Aviation warning beacons around upper rim
	beaconCount := 4
	if alertMode {
		beaconCount = 8
	}
	for i := 0; i < beaconCount; i++ {
		ang := 2*math.Pi*float64(i)/float64(beaconCount) + math.Pi*0.25
		bx := (rTop + 0.02) * math.Cos(ang)
		bz := (rTop + 0.02) * math.Sin(ang)
		mastTop := h
		bs.darkIron.AddCylinderY(bx, bz, shellTopY, mastTop-0.18, 0.05, 0.04, 8)
		bs.beaconEmissive.AddSphere(bx, mastTop-0.10, bz, 0.12, 6, 10)
	}

	// Side water supply riser pipe
	pipeX := rFoot * 0.94
	bs.turbineEnamel.AddTubeBetween([3]float64{pipeX, basinH, 0}, [3]float64{pipeX, strutTopY + 1.2, 0}, 0.22, 0.22, 10)
	bs.darkIron.AddCylinderY(pipeX, 0, basinH+0.4, basinH+0.52, 0.28, 0.28, 10)
	bs.darkIron.AddCylinderY(pipeX, 0, strutTopY+0.6, strutTopY+0.72, 0.28, 0.28, 10)
}

// -----------------------------------------------------------------------------
// Preset 2: transformer-bank
// Heavy ribbed steel high-voltage power transformer with radiator cooling fins,
// conservator oil tank, glazed ceramic bushing insulators, and copper busbars.
// -----------------------------------------------------------------------------
func pwplBuildTransformerBank(bs *pwplBuilderSet, w, d, h float64, alertMode bool, rng *pwplRNG) {
	padH := 0.22
	bs.pouredConcrete.AddBox(-w*0.49, w*0.49, 0, padH, -d*0.49, d*0.49)

	// Oil containment steel curb with hazard corners
	bs.darkIron.AddBox(-w*0.46, w*0.46, padH, padH+0.12, -d*0.45, d*0.45)
	bs.hazardYellow.AddBox(-w*0.47, w*0.47, padH+0.02, padH+0.09, d*0.44, d*0.47)
	bs.hazardYellow.AddBox(-w*0.47, w*0.47, padH+0.02, padH+0.09, -d*0.47, -d*0.44)

	// Main steel transformer tank
	tankX := w * 0.30
	tankZ := d * 0.32
	tankY0 := padH + 0.12
	tankY1 := h * 0.62
	bs.turbineEnamel.AddBox(-tankX, tankX, tankY0, tankY1, -tankZ, tankZ)

	// Vertical structural stiffener ribs on front and back tank walls
	ribCount := 5
	for i := 0; i < ribCount; i++ {
		rx := -tankX*0.82 + (2*tankX*0.82)*float64(i)/float64(ribCount-1)
		bs.darkIron.AddBox(rx-0.04, rx+0.04, tankY0+0.05, tankY1-0.05, tankZ, tankZ+0.08)
		bs.darkIron.AddBox(rx-0.04, rx+0.04, tankY0+0.05, tankY1-0.05, -tankZ-0.08, -tankZ)
	}
	// Top bolted cover flange
	bs.darkIron.AddBox(-tankX-0.08, tankX+0.08, tankY1, tankY1+0.09, -tankZ-0.08, tankZ+0.08)

	// Side radiator cooling fin banks (left & right of tank)
	finCount := 8
	finSpanZ := tankZ * 1.75
	for _, side := range []float64{-1, 1} {
		xInner := side * (tankX + 0.08)
		xOuter := side * (w * 0.46)
		xMin, xMax := min(xInner, xOuter), max(xInner, xOuter)
		// Upper & lower header manifolds
		bs.galvanizedSteel.AddTubeBetween(
			[3]float64{side * tankX, tankY1 - 0.28, -finSpanZ * 0.45},
			[3]float64{side * tankX, tankY1 - 0.28, finSpanZ * 0.45}, 0.07, 0.07, 8)
		bs.galvanizedSteel.AddTubeBetween(
			[3]float64{side * tankX, tankY0 + 0.28, -finSpanZ * 0.45},
			[3]float64{side * tankX, tankY0 + 0.28, finSpanZ * 0.45}, 0.07, 0.07, 8)
		for i := 0; i < finCount; i++ {
			fz := -finSpanZ*0.44 + finSpanZ*0.88*float64(i)/float64(finCount-1)
			bs.galvanizedSteel.AddBox(xMin, xMax, tankY0+0.20, tankY1-0.16, fz-0.025, fz+0.025)
			bs.darkIron.AddTubeBetween([3]float64{side * tankX, tankY1 - 0.28, fz}, [3]float64{(xMin + xMax) * 0.5, tankY1 - 0.28, fz}, 0.04, 0.04, 6)
			bs.darkIron.AddTubeBetween([3]float64{side * tankX, tankY0 + 0.28, fz}, [3]float64{(xMin + xMax) * 0.5, tankY0 + 0.28, fz}, 0.04, 0.04, 6)
		}
	}

	// Cylindrical oil conservator expansion tank elevated at rear
	consY := tankY1 + (h-tankY1)*0.48
	consZ := -tankZ * 0.55
	consR := 0.28 + rng.RangeF(-0.02, 0.02)
	bs.turbineEnamel.AddTubeBetween([3]float64{-tankX * 0.78, consY, consZ}, [3]float64{tankX * 0.78, consY, consZ}, consR, consR, 14)
	bs.darkIron.AddBox(-tankX*0.58-0.04, -tankX*0.58+0.04, tankY1+0.08, consY-consR*0.6, consZ-0.05, consZ+0.05)
	bs.darkIron.AddBox(tankX*0.58-0.04, tankX*0.58+0.04, tankY1+0.08, consY-consR*0.6, consZ-0.05, consZ+0.05)
	// Oil sight glass on conservator end
	bs.gaugeGlass.AddCylinderY(tankX*0.79, consZ, consY-0.08, consY+0.08, 0.06, 0.06, 8)

	// 3 high-voltage ceramic bushing insulators + busbar conduits
	bushTopY := h * 0.97
	for i := 0; i < 3; i++ {
		bx := -tankX*0.62 + tankX*0.62*float64(i)
		p0 := [3]float64{bx, tankY1 + 0.09, tankZ * 0.28}
		p1 := [3]float64{bx, bushTopY, tankZ*0.28 + 0.22}
		pwplAddInsulatorStack(bs, p0, p1, 0.085, 0.165, 7)
		// Busbar jumper arching forward
		bs.copperBusbar.AddTubeBetween(p1, [3]float64{bx, bushTopY + 0.04, tankZ*0.28 - 0.35}, 0.028, 0.028, 6)
	}
	// Cross busbar rail connecting LV secondary terminals
	bs.copperBusbar.AddTubeBetween(
		[3]float64{-tankX * 0.65, tankY1 + 0.58, -tankZ * 0.05},
		[3]float64{tankX * 0.65, tankY1 + 0.58, -tankZ * 0.05}, 0.032, 0.032, 8)
	for i := 0; i < 3; i++ {
		bx := -tankX*0.55 + tankX*0.55*float64(i)
		pwplAddInsulatorStack(bs,
			[3]float64{bx, tankY1 + 0.09, -tankZ * 0.05},
			[3]float64{bx, tankY1 + 0.58, -tankZ * 0.05}, 0.055, 0.105, 4)
	}

	// Front marshalling control cabinet with status lamp
	bs.galvanizedSteel.AddBox(-0.42, 0.42, tankY0+0.35, tankY0+1.18, tankZ+0.08, tankZ+0.34)
	bs.panelEmissive.AddBox(-0.24, 0.06, tankY0+0.88, tankY0+1.04, tankZ+0.335, tankZ+0.36)
	if alertMode {
		bs.beaconEmissive.AddSphere(0.28, tankY0+1.26, tankZ+0.20, 0.08, 6, 8)
	} else {
		bs.beaconEmissive.AddSphere(0.28, tankY0+1.24, tankZ+0.20, 0.06, 6, 8)
	}
}

// -----------------------------------------------------------------------------
// Preset 3: turbine-generator
// Industrial cylindrical steam-turbine casing with bolted flanges, stepped
// housings, pressure gauges, steam manifolds, and steel catwalk with railings.
// -----------------------------------------------------------------------------
func pwplBuildTurbineGenerator(bs *pwplBuilderSet, w, d, h float64, alertMode bool, rng *pwplRNG) {
	plinthH := h * 0.16
	bs.pouredConcrete.AddBox(-w*0.48, w*0.48, 0, plinthH, -d*0.36, d*0.36)
	bs.darkIron.AddBox(-w*0.46, w*0.46, plinthH, plinthH+0.12, -d*0.32, d*0.32)

	axisY := plinthH + 0.12 + h*0.35
	turbZ := -d * 0.04

	// High-pressure (HP) steam turbine barrel (left)
	hpX0, hpX1 := -w*0.42, -w*0.08
	hpR := min(d*0.24, h*0.28) * (1.0 + rng.RangeF(-0.02, 0.02))
	bs.turbineEnamel.AddTubeBetween([3]float64{hpX0, axisY, turbZ}, [3]float64{hpX1, axisY, turbZ}, hpR*0.86, hpR, 18)

	// Bolted horizontal split casing flange on HP turbine
	bs.darkIron.AddBox(hpX0, hpX1, axisY-0.07, axisY+0.07, turbZ-hpR*1.12, turbZ+hpR*1.12)
	// Vertical bolted flange rings
	for _, fx := range []float64{hpX0 + 0.12, (hpX0 + hpX1) * 0.5, hpX1 - 0.06} {
		bs.darkIron.AddTubeBetween([3]float64{fx - 0.05, axisY, turbZ}, [3]float64{fx + 0.05, axisY, turbZ}, hpR*1.08, hpR*1.08, 18)
	}

	// Rotor shaft coupling between turbine and generator
	bs.galvanizedSteel.AddTubeBetween([3]float64{hpX1, axisY, turbZ}, [3]float64{w * 0.06, axisY, turbZ}, hpR*0.38, hpR*0.38, 14)
	bs.darkIron.AddTubeBetween([3]float64{-w*0.02 - 0.07, axisY, turbZ}, [3]float64{-w*0.02 + 0.07, axisY, turbZ}, hpR*0.56, hpR*0.56, 14)

	// Main synchronous generator housing (right)
	genX0, genX1 := w*0.06, w*0.38
	genR := hpR * 1.06
	bs.turbineEnamel.AddTubeBetween([3]float64{genX0, axisY, turbZ}, [3]float64{genX1, axisY, turbZ}, genR, genR, 18)
	// Generator cooling louver top box
	bs.galvanizedSteel.AddBox(genX0+0.15, genX1-0.15, axisY+genR*0.72, axisY+genR*1.16, turbZ-genR*0.58, turbZ+genR*0.58)
	// Exciter end cap
	bs.darkIron.AddTubeBetween([3]float64{genX1, axisY, turbZ}, [3]float64{w * 0.45, axisY, turbZ}, genR*0.64, genR*0.54, 14)

	// Saddle pedestals anchoring turbine & generator to skid
	for _, sx := range []float64{-w * 0.34, -w * 0.14, w * 0.14, w * 0.32} {
		bs.darkIron.AddBox(sx-0.14, sx+0.14, plinthH+0.12, axisY-hpR*0.45, turbZ-hpR*0.85, turbZ+hpR*0.85)
	}

	// Overhead steam crossover & inlet pipes
	steamTopY := h * 0.92
	bs.galvanizedSteel.AddTubeBetween([3]float64{hpX0 + 0.45, axisY + hpR*0.8, turbZ}, [3]float64{hpX0 + 0.45, steamTopY, turbZ}, 0.16, 0.16, 12)
	bs.galvanizedSteel.AddTubeBetween([3]float64{hpX0 + 0.45, steamTopY, turbZ}, [3]float64{hpX1 - 0.25, steamTopY, turbZ}, 0.16, 0.16, 12)
	bs.galvanizedSteel.AddTubeBetween([3]float64{hpX1 - 0.25, steamTopY, turbZ}, [3]float64{hpX1 - 0.25, axisY + hpR*0.8, turbZ}, 0.16, 0.16, 12)
	bs.copperBusbar.AddTubeBetween([3]float64{hpX0 + 0.35, steamTopY, turbZ}, [3]float64{hpX0 + 0.55, steamTopY, turbZ}, 0.22, 0.22, 12)
	// Main steam stop valve handwheel
	pwplAddHandwheel(bs, [3]float64{hpX0 + 0.45, axisY + hpR*1.25, turbZ + 0.36}, [3]float64{0, 0, 1}, 0.22, true)

	// Pressure gauge cluster on front side of turbine
	for i := 0; i < 3; i++ {
		gx := -w*0.26 + float64(i)*0.28
		gy := axisY + 0.18
		gz := turbZ + hpR*1.12
		bs.copperBusbar.AddTubeBetween([3]float64{gx, gy, gz}, [3]float64{gx, gy, gz + 0.10}, 0.085, 0.085, 10)
		bs.gaugeGlass.AddTubeBetween([3]float64{gx, gy, gz + 0.10}, [3]float64{gx, gy, gz + 0.12}, 0.072, 0.072, 10)
	}

	// Steel operator catwalk along +Z front with yellow safety handrails
	walkY := plinthH + 0.72
	walkZ0 := d * 0.20
	walkZ1 := d * 0.49
	bs.galvanizedSteel.AddBox(-w*0.44, w*0.44, walkY-0.06, walkY, walkZ0, walkZ1)
	// Support legs
	for _, lx := range []float64{-w * 0.40, -w * 0.12, w * 0.16, w * 0.40} {
		bs.darkIron.AddBox(lx-0.04, lx+0.04, 0, walkY-0.06, walkZ1-0.08, walkZ1)
		bs.darkIron.AddBox(lx-0.04, lx+0.04, 0, walkY-0.06, walkZ0, walkZ0+0.08)
	}
	// Safety railing posts and rails
	railY := walkY + 0.92
	for _, px := range []float64{-w * 0.42, -w * 0.20, 0, w * 0.20, w * 0.42} {
		bs.hazardYellow.AddCylinderY(px, walkZ1-0.04, walkY, railY, 0.025, 0.025, 6)
	}
	bs.hazardYellow.AddTubeBetween([3]float64{-w * 0.42, railY, walkZ1 - 0.04}, [3]float64{w * 0.42, railY, walkZ1 - 0.04}, 0.026, 0.026, 6)
	bs.hazardYellow.AddTubeBetween([3]float64{-w * 0.42, walkY + 0.48, walkZ1 - 0.04}, [3]float64{w * 0.42, walkY + 0.48, walkZ1 - 0.04}, 0.022, 0.022, 6)

	// Access ladder on +X end of catwalk
	ladX := w * 0.45
	bs.galvanizedSteel.AddCylinderY(ladX, walkZ0+0.12, 0, walkY+0.35, 0.024, 0.024, 6)
	bs.galvanizedSteel.AddCylinderY(ladX, walkZ1-0.12, 0, walkY+0.35, 0.024, 0.024, 6)
	for step := 1; step <= 4; step++ {
		sy := walkY * float64(step) / 4.5
		bs.galvanizedSteel.AddTubeBetween([3]float64{ladX, sy, walkZ0 + 0.12}, [3]float64{ladX, sy, walkZ1 - 0.12}, 0.018, 0.018, 5)
	}

	// Generator status beacon
	bs.beaconEmissive.AddSphere(genX1-0.12, axisY+genR*1.24, turbZ, 0.09, 6, 8)
	if alertMode {
		bs.beaconEmissive.AddSphere(hpX0+0.12, axisY+hpR*1.12, turbZ, 0.09, 6, 8)
	}
}

// -----------------------------------------------------------------------------
// Preset 4: pylon-tower
// Tapered galvanized lattice transmission tower with concrete footings,
// X-braced corner legs, 3 cross-arm tiers, hanging ceramic insulator strings,
// and peak warning beacon.
// -----------------------------------------------------------------------------
func pwplBuildPylonTower(bs *pwplBuilderSet, w, d, h float64, alertMode bool, rng *pwplRNG) {
	baseHalfX := min(w, d) * 0.36
	baseHalfZ := min(w, d) * 0.36
	waistY := h * 0.48
	topY := h * 0.90
	peakY := h * 0.98

	halfAt := func(y float64) (float64, float64) {
		if y <= waistY {
			t := y / waistY
			hx := baseHalfX*(1-t) + baseHalfX*0.36*t
			hz := baseHalfZ*(1-t) + baseHalfZ*0.36*t
			return hx, hz
		}
		if y <= topY {
			t := (y - waistY) / (topY - waistY)
			hx := baseHalfX*0.36*(1-t) + baseHalfX*0.18*t
			hz := baseHalfZ*0.36*(1-t) + baseHalfZ*0.18*t
			return hx, hz
		}
		t := (y - topY) / max(1e-6, peakY-topY)
		hx := baseHalfX * 0.18 * (1 - t)
		hz := baseHalfZ * 0.18 * (1 - t)
		return hx, hz
	}

	// 4 concrete footing pads
	footH := 0.42
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx, fz := sx*baseHalfX, sz*baseHalfZ
			bs.pouredConcrete.AddBox(fx-0.32, fx+0.32, 0, footH, fz-0.32, fz+0.32)
			bs.darkIron.AddBox(fx-0.22, fx+0.22, footH, footH+0.06, fz-0.22, fz+0.22)
		}
	}

	// Tapered lattice bays with 4 corner legs and X-bracing
	bays := 8
	for bIdx := 0; bIdx < bays; bIdx++ {
		ya := footH + (topY-footH)*float64(bIdx)/float64(bays)
		yb := footH + (topY-footH)*float64(bIdx+1)/float64(bays)
		hxa, hza := halfAt(ya)
		hxb, hzb := halfAt(yb)
		legR := 0.068 - 0.024*float64(bIdx)/float64(bays)
		braceR := legR * 0.56

		cA := [4][3]float64{
			{-hxa, ya, -hza}, {hxa, ya, -hza}, {hxa, ya, hza}, {-hxa, ya, hza},
		}
		cB := [4][3]float64{
			{-hxb, yb, -hzb}, {hxb, yb, -hzb}, {hxb, yb, hzb}, {-hxb, yb, hzb},
		}
		for k := 0; k < 4; k++ {
			next := (k + 1) % 4
			// Corner leg
			bs.galvanizedSteel.AddTubeBetween(cA[k], cB[k], legR, legR*0.95, 6)
			// Horizontal girt
			bs.galvanizedSteel.AddTubeBetween(cB[k], cB[next], braceR, braceR, 5)
			// X-braces on each face
			bs.galvanizedSteel.AddTubeBetween(cA[k], cB[next], braceR*0.85, braceR*0.85, 5)
			bs.galvanizedSteel.AddTubeBetween(cA[next], cB[k], braceR*0.85, braceR*0.85, 5)
		}
	}

	// Peak pyramid & lightning mast
	hxTop, hzTop := halfAt(topY)
	peakPt := [3]float64{0, peakY, 0}
	for _, corner := range [4][3]float64{
		{-hxTop, topY, -hzTop}, {hxTop, topY, -hzTop}, {hxTop, topY, hzTop}, {-hxTop, topY, hzTop},
	} {
		bs.galvanizedSteel.AddTubeBetween(corner, peakPt, 0.042, 0.032, 6)
	}
	bs.darkIron.AddCylinderY(0, 0, peakY, h-0.12, 0.032, 0.022, 6)
	bs.beaconEmissive.AddSphere(0, h-0.08, 0, 0.11, 6, 8)

	// 3 cross-arm tiers with diagonal truss chords and hanging ceramic insulator strings
	armHeights := []float64{h * 0.56, h * 0.72, h * 0.87}
	armSpans := []float64{w * 0.44, w * 0.50, w * 0.36}
	insulLen := h * (0.095 + rng.RangeF(-0.006, 0.006))

	for tier, ay := range armHeights {
		span := armSpans[tier]
		hx, hz := halfAt(ay)
		upperY := ay + h*0.048
		hxU, hzU := halfAt(upperY)

		for _, side := range []float64{-1, 1} {
			tip := [3]float64{side * span, ay, 0}
			// Bottom horizontal chords (front & back)
			bs.galvanizedSteel.AddTubeBetween([3]float64{side * hx, ay, -hz}, tip, 0.042, 0.034, 6)
			bs.galvanizedSteel.AddTubeBetween([3]float64{side * hx, ay, hz}, tip, 0.042, 0.034, 6)
			// Upper tension chords
			bs.galvanizedSteel.AddTubeBetween([3]float64{side * hxU, upperY, -hzU}, tip, 0.034, 0.030, 6)
			bs.galvanizedSteel.AddTubeBetween([3]float64{side * hxU, upperY, hzU}, tip, 0.034, 0.030, 6)
			// Mid cross-brace
			midX := side * (hx + span) * 0.5
			bs.galvanizedSteel.AddTubeBetween([3]float64{midX, ay, -hz * 0.5}, [3]float64{midX, ay, hz * 0.5}, 0.028, 0.028, 5)

			// Hanging ceramic insulator string
			pBottom := [3]float64{tip[0], tip[1] - insulLen, 0}
			pwplAddInsulatorStack(bs, tip, pBottom, 0.045, 0.115, 6)
			// Conductor clamp shoe
			bs.copperBusbar.AddTubeBetween(
				[3]float64{pBottom[0], pBottom[1] - 0.04, -0.22},
				[3]float64{pBottom[0], pBottom[1] - 0.04, 0.22}, 0.026, 0.026, 6)
		}
	}

	// Lower danger-high-voltage hazard plates on front & back legs
	hxLow, hzLow := halfAt(h * 0.22)
	bs.hazardYellow.AddBox(-hxLow*0.55, hxLow*0.55, h*0.19, h*0.24, hzLow-0.02, hzLow+0.04)
	bs.hazardYellow.AddBox(-hxLow*0.55, hxLow*0.55, h*0.19, h*0.24, -hzLow-0.04, -hzLow+0.02)
	if alertMode {
		bs.beaconEmissive.AddSphere(-armSpans[1], armHeights[1]+0.10, 0, 0.09, 6, 8)
		bs.beaconEmissive.AddSphere(armSpans[1], armHeights[1]+0.10, 0, 0.09, 6, 8)
	}
}

// -----------------------------------------------------------------------------
// Preset 5: control-panel
// Curved 3-bay retro-industrial reactor control desk with backlit annunciator
// tiles, analog dials, telemetry screens, toggle levers, and emergency stop buttons.
// -----------------------------------------------------------------------------
func pwplBuildControlPanel(bs *pwplBuilderSet, w, d, h float64, alertMode bool, rng *pwplRNG) {
	// Build a single modular console bay then place center + angled left/right wings
	bayW := w * 0.34
	bayD := d * 0.72
	deskH := h * 0.54
	backH := h * 0.96

	buildBay := func(sub *pwplBuilderSet, bayIdx int) {
		// Base kickplate & heavy cabinet body
		sub.darkIron.AddBox(-bayW*0.49, bayW*0.49, 0, 0.12, -bayD*0.45, bayD*0.42)
		sub.turbineEnamel.AddBox(-bayW*0.48, bayW*0.48, 0.12, deskH, -bayD*0.44, bayD*0.36)
		// Rear vertical annunciator housing
		sub.turbineEnamel.AddBox(-bayW*0.48, bayW*0.48, deskH, backH, -bayD*0.44, -bayD*0.04)
		// Top trim hood
		sub.darkIron.AddBox(-bayW*0.49, bayW*0.49, backH, h, -bayD*0.46, 0.02)

		// Sloped operator control desk deck
		sub.galvanizedSteel.AddTiltedBoxX(0, deskH+0.04, bayD*0.18, bayW*0.94, 0.07, bayD*0.54, 0.24)
		// Front armrest bumper
		sub.darkIron.AddBox(-bayW*0.49, bayW*0.49, deskH-0.06, deskH+0.02, bayD*0.36, bayD*0.46)

		// Backlit annunciator tile matrix on upper vertical panel
		cols, rows := 4, 2
		tileW := (bayW * 0.80) / float64(cols)
		tileH := 0.10
		for r := 0; r < rows; r++ {
			for c := 0; c < cols; c++ {
				tx := -bayW*0.40 + tileW*(float64(c)+0.5)
				ty := backH - 0.16 - float64(r)*(tileH+0.03)
				// Dark bezel
				sub.darkIron.AddBox(tx-tileW*0.44, tx+tileW*0.44, ty-tileH*0.46, ty+tileH*0.46, -bayD*0.04, -bayD*0.01)
				// Emissive tile (mix of normal green/cyan panel and red alert tiles)
				isRed := (alertMode && (r+c+bayIdx)%2 == 0) || (!alertMode && r == 0 && c == cols-1 && bayIdx == 1)
				if isRed {
					sub.beaconEmissive.AddBox(tx-tileW*0.38, tx+tileW*0.38, ty-tileH*0.38, ty+tileH*0.38, -bayD*0.01, 0.008)
				} else {
					sub.panelEmissive.AddBox(tx-tileW*0.38, tx+tileW*0.38, ty-tileH*0.38, ty+tileH*0.38, -bayD*0.01, 0.008)
				}
			}
		}

		// Middle instrumentation row: analog dials on wings, telemetry CRT on center bay
		midY := deskH + (backH-deskH)*0.34
		if bayIdx == 1 {
			// Recessed telemetry screen with glass face
			sub.darkIron.AddBox(-bayW*0.32, bayW*0.32, midY-0.14, midY+0.14, -bayD*0.05, 0.005)
			sub.panelEmissive.AddBox(-bayW*0.27, bayW*0.27, midY-0.10, midY+0.10, 0.002, 0.012)
			sub.gaugeGlass.AddBox(-bayW*0.29, bayW*0.29, midY-0.12, midY+0.12, 0.013, 0.020)
		} else {
			for dIdx := 0; dIdx < 3; dIdx++ {
				dx := -bayW*0.28 + bayW*0.28*float64(dIdx)
				sub.copperBusbar.AddTubeBetween([3]float64{dx, midY, -bayD * 0.04}, [3]float64{dx, midY, 0.025}, 0.085, 0.085, 12)
				sub.gaugeGlass.AddTubeBetween([3]float64{dx, midY, 0.025}, [3]float64{dx, midY, 0.036}, 0.072, 0.072, 12)
			}
		}

		// Controls on sloped desk: switches, levers, and red emergency stop button
		for k := 0; k < 5; k++ {
			kx := -bayW*0.36 + bayW*0.18*float64(k)
			kz := bayD * 0.16
			ky := deskH + 0.08 + rng.RangeF(-0.004, 0.004)
			if k == 2 && bayIdx == 1 {
				// Prominent red mushroom Emergency Stop button with yellow hazard collar
				sub.hazardYellow.AddBox(kx-0.085, kx+0.085, ky-0.01, ky+0.03, kz-0.085, kz+0.085)
				sub.beaconEmissive.AddCylinderY(kx, kz, ky+0.03, ky+0.085, 0.052, 0.058, 12)
			} else if k%2 == 0 {
				// Rotary selector knob
				sub.darkIron.AddCylinderY(kx, kz, ky, ky+0.045, 0.032, 0.028, 8)
				sub.copperBusbar.AddCylinderY(kx, kz, ky+0.045, ky+0.056, 0.018, 0.018, 6)
			} else {
				// Toggle lever
				sub.galvanizedSteel.AddTubeBetween([3]float64{kx, ky, kz}, [3]float64{kx, ky + 0.09, kz + 0.03}, 0.012, 0.010, 6)
				sub.hazardYellow.AddSphere(kx, ky+0.095, kz+0.032, 0.022, 5, 8)
			}
		}
	}

	// Center bay
	pwplAppendSub(bs, 0, 0, -d*0.10, 0, 1.0, func(sub *pwplBuilderSet) { buildBay(sub, 1) })
	// Left wing angled inward
	wingAngle := 0.34
	wingOffsetX := bayW * 0.96
	wingOffsetZ := bayW * 0.18
	pwplAppendSub(bs, -wingOffsetX, 0, -d*0.10+wingOffsetZ, -wingAngle, 1.0, func(sub *pwplBuilderSet) { buildBay(sub, 0) })
	// Right wing angled inward
	pwplAppendSub(bs, wingOffsetX, 0, -d*0.10+wingOffsetZ, wingAngle, 1.0, func(sub *pwplBuilderSet) { buildBay(sub, 2) })
}

// -----------------------------------------------------------------------------
// Preset 6: pipe-manifold
// Bolted industrial valve-and-pipe junction skid with flanged elbows, tees,
// spoked handwheels, pressure gauges, and yellow hazard striping.
// -----------------------------------------------------------------------------
func pwplBuildPipeManifold(bs *pwplBuilderSet, w, d, h float64, alertMode bool, rng *pwplRNG) {
	skidH := 0.18
	// Steel I-beam base skid frame + grated deck
	bs.darkIron.AddBox(-w*0.49, w*0.49, 0, skidH, -d*0.48, -d*0.36)
	bs.darkIron.AddBox(-w*0.49, w*0.49, 0, skidH, d*0.36, d*0.48)
	bs.darkIron.AddBox(-w*0.49, -w*0.38, 0, skidH, -d*0.36, d*0.36)
	bs.darkIron.AddBox(w*0.38, w*0.49, 0, skidH, -d*0.36, d*0.36)
	bs.galvanizedSteel.AddBox(-w*0.45, w*0.45, skidH*0.65, skidH, -d*0.42, d*0.42)

	// Yellow hazard striping along front and back skid rails
	stripes := 6
	stripeW := (w * 0.90) / float64(stripes*2)
	for i := 0; i < stripes; i++ {
		sx0 := -w*0.45 + float64(i*2)*stripeW
		bs.hazardYellow.AddBox(sx0, sx0+stripeW, 0.03, skidH-0.02, d*0.475, d*0.495)
		bs.hazardYellow.AddBox(sx0, sx0+stripeW, 0.03, skidH-0.02, -d*0.495, -d*0.475)
	}

	// Main horizontal header pipe along X
	headerY := skidH + h*0.34
	headerR := 0.21 + rng.RangeF(-0.015, 0.015)
	bs.turbineEnamel.AddTubeBetween([3]float64{-w * 0.46, headerY, -d * 0.08}, [3]float64{w * 0.46, headerY, -d * 0.08}, headerR, headerR, 14)

	// Bolted flange collars at ends and mid-span
	for _, fx := range []float64{-w * 0.45, -w * 0.16, w * 0.16, w * 0.45} {
		bs.darkIron.AddTubeBetween([3]float64{fx - 0.045, headerY, -d * 0.08}, [3]float64{fx + 0.045, headerY, -d * 0.08}, headerR*1.36, headerR*1.36, 14)
	}
	// Pipe support saddles
	for _, sx := range []float64{-w * 0.34, 0, w * 0.34} {
		bs.darkIron.AddBox(sx-0.08, sx+0.08, skidH, headerY-headerR*0.65, -d*0.08-0.18, -d*0.08+0.18)
	}

	// 3 vertical riser branches with gate valves, spoked handwheels, and upper flanged elbows
	branchXs := []float64{-w * 0.30, 0, w * 0.30}
	topPipeY := h * 0.84
	branchR := headerR * 0.66
	for i, bx := range branchXs {
		// Vertical riser from main header
		bs.galvanizedSteel.AddTubeBetween([3]float64{bx, headerY, -d * 0.08}, [3]float64{bx, topPipeY, -d * 0.08}, branchR, branchR, 12)
		// Elbow sphere + forward stub
		bs.darkIron.AddSphere(bx, topPipeY, -d*0.08, branchR*1.12, 6, 10)
		bs.galvanizedSteel.AddTubeBetween([3]float64{bx, topPipeY, -d * 0.08}, [3]float64{bx, topPipeY, d * 0.34}, branchR, branchR, 12)
		// End flange on forward branch
		bs.darkIron.AddTubeBetween([3]float64{bx, topPipeY, d*0.34 - 0.04}, [3]float64{bx, topPipeY, d*0.34 + 0.04}, branchR*1.42, branchR*1.42, 12)

		// Gate valve bonnet + spoked handwheel facing +Z
		valveY := headerY + (topPipeY-headerY)*0.52
		bs.darkIron.AddTubeBetween([3]float64{bx, valveY, -d * 0.08}, [3]float64{bx, valveY, -d*0.08 + 0.36}, branchR*0.52, branchR*0.34, 8)
		pwplAddHandwheel(bs, [3]float64{bx, valveY, -d*0.08 + 0.38}, [3]float64{0, 0, 1}, 0.21, i == 1)

		// Top pressure gauge on each riser
		bs.copperBusbar.AddCylinderY(bx, -d*0.08, topPipeY+branchR*0.9, topPipeY+branchR*0.9+0.14, 0.022, 0.022, 6)
		bs.copperBusbar.AddTubeBetween([3]float64{bx, topPipeY + branchR*0.9 + 0.20, -d*0.08 - 0.03}, [3]float64{bx, topPipeY + branchR*0.9 + 0.20, -d*0.08 + 0.04}, 0.075, 0.075, 10)
		bs.gaugeGlass.AddTubeBetween([3]float64{bx, topPipeY + branchR*0.9 + 0.20, -d*0.08 + 0.04}, [3]float64{bx, topPipeY + branchR*0.9 + 0.20, -d*0.08 + 0.055}, 0.062, 0.062, 10)
	}

	// Secondary bypass collector pipe connecting risers
	bs.turbineEnamel.AddTubeBetween([3]float64{-w * 0.30, topPipeY - 0.36, -d * 0.34}, [3]float64{w * 0.30, topPipeY - 0.36, -d * 0.34}, branchR*0.78, branchR*0.78, 10)
	for _, bx := range branchXs {
		bs.darkIron.AddTubeBetween([3]float64{bx, topPipeY - 0.36, -d * 0.08}, [3]float64{bx, topPipeY - 0.36, -d * 0.34}, branchR*0.65, branchR*0.65, 8)
	}

	// Flow-pressure alarm beacon on skid corner
	bs.darkIron.AddCylinderY(w*0.42, d*0.36, skidH, h*0.65, 0.032, 0.028, 6)
	bs.beaconEmissive.AddSphere(w*0.42, h*0.68, d*0.36, 0.08, 6, 8)
	if alertMode {
		bs.beaconEmissive.AddSphere(-w*0.42, h*0.68, d*0.36, 0.08, 6, 8)
		bs.darkIron.AddCylinderY(-w*0.42, d*0.36, skidH, h*0.65, 0.032, 0.028, 6)
	}
}

// -----------------------------------------------------------------------------
// Preset 7: solar-array
// Dual-axis galvanized steel tracker pedestal supporting tilted photovoltaic
// blue-silicon solar panel frames with cell mullions and inverter junction box.
// -----------------------------------------------------------------------------
func pwplBuildSolarArray(bs *pwplBuilderSet, w, d, h float64, alertMode bool, rng *pwplRNG) {
	padH := 0.24
	bs.pouredConcrete.AddCylinderY(0, 0, 0, padH, 0.82, 0.76, 16)
	bs.darkIron.AddCylinderY(0, 0, padH, padH+0.07, 0.42, 0.42, 12)

	// Main vertical tracker pedestal mast
	pivotY := h * 0.56
	bs.galvanizedSteel.AddCylinderY(0, 0, padH+0.07, pivotY, 0.22, 0.19, 14)

	// Azimuth slew drive housing & elevation yoke
	bs.darkIron.AddCylinderY(0, 0, pivotY-0.14, pivotY+0.14, 0.32, 0.32, 14)
	bs.galvanizedSteel.AddBox(-0.28, 0.28, pivotY+0.10, pivotY+0.34, -0.22, 0.22)

	// Hydraulic elevation actuator strut
	bs.darkIron.AddTubeBetween([3]float64{0, pivotY - 0.58, -0.18}, [3]float64{0, pivotY + 0.12, -0.68}, 0.055, 0.042, 8)
	bs.copperBusbar.AddTubeBetween([3]float64{0, pivotY + 0.12, -0.68}, [3]float64{0, pivotY + 0.38, -0.84}, 0.032, 0.032, 8)

	// Tilted photovoltaic array frame (pitched toward +Z sun)
	tilt := 0.48 + rng.RangeF(-0.04, 0.04)
	arrayCenterY := pivotY + 0.40
	arrayW := w * 0.96
	arrayD := min(d*1.08, (h-arrayCenterY)*2.1/math.Sin(tilt))
	if arrayD < d*0.75 {
		arrayD = d * 0.75
	}

	// Main torque tube & longitudinal support rails behind panels
	bs.galvanizedSteel.AddTubeBetween([3]float64{-arrayW * 0.46, arrayCenterY - 0.12, 0}, [3]float64{arrayW * 0.46, arrayCenterY - 0.12, 0}, 0.085, 0.085, 10)
	for _, rx := range []float64{-arrayW * 0.36, -arrayW * 0.12, arrayW * 0.12, arrayW * 0.36} {
		bs.galvanizedSteel.AddTiltedBoxX(rx, arrayCenterY-0.06, 0, 0.06, 0.07, arrayD*0.92, tilt)
	}

	// Outer aluminum frame perimeter
	bs.galvanizedSteel.AddTiltedBoxX(0, arrayCenterY, 0, arrayW, 0.06, arrayD, tilt)

	// Photovoltaic blue-silicon cell panels (4x2 module grid with silver mullions)
	cols, rows := 4, 2
	cellW := (arrayW - 0.14) / float64(cols)
	cellD := (arrayD - 0.14) / float64(rows)
	cT, sT := math.Cos(tilt), math.Sin(tilt)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			lx := -arrayW*0.5 + 0.07 + cellW*(float64(c)+0.5)
			lz := -arrayD*0.5 + 0.07 + cellD*(float64(r)+0.5)
			ly := 0.038
			wy := arrayCenterY + ly*cT - lz*sT
			wz := ly*sT + lz*cT
			bs.solarSilicon.AddTiltedBoxX(lx, wy, wz, cellW-0.05, 0.022, cellD-0.05, tilt)
			// Protective glass sheen layer
			wyG := arrayCenterY + (ly+0.015)*cT - lz*sT
			wzG := (ly+0.015)*sT + lz*cT
			bs.gaugeGlass.AddTiltedBoxX(lx, wyG, wzG, cellW-0.06, 0.008, cellD-0.06, tilt)
		}
	}

	// Inverter & telemetry junction box mounted on pedestal mast
	bs.turbineEnamel.AddBox(-0.26, 0.26, padH+0.42, padH+0.96, 0.20, 0.44)
	bs.hazardYellow.AddBox(-0.22, 0.22, padH+0.46, padH+0.52, 0.435, 0.45)
	if alertMode {
		bs.beaconEmissive.AddBox(-0.14, 0.14, padH+0.78, padH+0.88, 0.435, 0.455)
	} else {
		bs.panelEmissive.AddBox(-0.14, 0.14, padH+0.78, padH+0.88, 0.435, 0.455)
	}
}

// -----------------------------------------------------------------------------
// Preset 8: substation-yard
// Curated power substation vignette combining a cooling tower, transformer bank,
// pylon tower, pipe manifold, operator control kiosk, cable trench, and
// perimeter warning lights on a concrete/gravel yard slab.
// -----------------------------------------------------------------------------
func pwplBuildSubstationYard(bs *pwplBuilderSet, w, d, h float64, alertMode bool, rng *pwplRNG) {
	padH := 0.16
	// Crushed gravel yard pad with concrete perimeter curb
	bs.gravelPad.AddBox(-w*0.50, w*0.50, 0, padH, -d*0.50, d*0.50)
	bs.pouredConcrete.AddBox(-w*0.50, w*0.50, 0, padH+0.08, -d*0.50, -d*0.47)
	bs.pouredConcrete.AddBox(-w*0.50, w*0.50, 0, padH+0.08, d*0.47, d*0.50)
	bs.pouredConcrete.AddBox(-w*0.50, -w*0.47, 0, padH+0.08, -d*0.47, d*0.47)
	bs.pouredConcrete.AddBox(w*0.47, w*0.50, 0, padH+0.08, -d*0.47, d*0.47)

	// Central concrete service walkway & cable trench grating
	bs.pouredConcrete.AddBox(-w*0.45, w*0.45, padH, padH+0.05, -0.65, 0.65)
	bs.galvanizedSteel.AddBox(-w*0.42, w*0.42, padH+0.04, padH+0.07, -0.32, 0.32)

	// 1. Cooling tower (back-left hero landmark)
	pwplAppendSub(bs, -w*0.24, padH, -d*0.18, 0.18, 1.0, func(sub *pwplBuilderSet) {
		pwplBuildCoolingTower(sub, 6.8, 6.8, h-padH, alertMode, rng)
	})

	// 2. High-voltage transmission pylon tower (back-right)
	pwplAppendSub(bs, w*0.28, padH, -d*0.20, -0.25, 1.0, func(sub *pwplBuilderSet) {
		pwplBuildPylonTower(sub, 4.4, 3.4, (h-padH)*0.96, alertMode, rng)
	})

	// 3. Transformer bank (front-right)
	pwplAppendSub(bs, w*0.22, padH, d*0.22, 0, 1.0, func(sub *pwplBuilderSet) {
		pwplBuildTransformerBank(sub, 4.2, 2.9, 3.4, alertMode, rng)
	})

	// 4. Pipe manifold skid (front-left)
	pwplAppendSub(bs, -w*0.24, padH, d*0.24, 0.08, 1.0, func(sub *pwplBuilderSet) {
		pwplBuildPipeManifold(sub, 3.4, 2.1, 2.1, alertMode, rng)
	})

	// 5. Compact control desk station (front-center)
	pwplAppendSub(bs, -w*0.01, padH, d*0.32, 0, 0.72, func(sub *pwplBuilderSet) {
		pwplBuildControlPanel(sub, 3.2, 1.5, 1.6, alertMode, rng)
	})

	// Overhead busbar link from transformer bank to pylon tower
	bs.copperBusbar.AddTubeBetween(
		[3]float64{w * 0.22, padH + 3.35, d*0.22 + 0.35},
		[3]float64{w*0.28 - 1.5, padH + (h-padH)*0.52, -d * 0.20}, 0.032, 0.032, 6)
	bs.copperBusbar.AddTubeBetween(
		[3]float64{w*0.22 + 0.8, padH + 3.35, d*0.22 + 0.35},
		[3]float64{w*0.28 + 1.5, padH + (h-padH)*0.52, -d * 0.20}, 0.032, 0.032, 6)

	// Perimeter chain-link/steel fence posts & corner warning light standards
	corners := [4][2]float64{
		{-w * 0.46, -d * 0.46},
		{w * 0.46, -d * 0.46},
		{w * 0.46, d * 0.46},
		{-w * 0.46, d * 0.46},
	}
	postH := 2.85
	for _, c := range corners {
		bs.darkIron.AddCylinderY(c[0], c[1], padH, padH+postH, 0.065, 0.052, 8)
		bs.hazardYellow.AddCylinderY(c[0], c[1], padH+0.4, padH+0.75, 0.072, 0.072, 8)
		bs.beaconEmissive.AddSphere(c[0], padH+postH+0.10, c[1], 0.13, 6, 8)
	}
	// Perimeter security rail bars along left, right, and back edges
	for _, ry := range []float64{padH + 0.9, padH + 1.7} {
		bs.galvanizedSteel.AddTubeBetween([3]float64{-w * 0.46, ry, -d * 0.46}, [3]float64{w * 0.46, ry, -d * 0.46}, 0.028, 0.028, 6)
		bs.galvanizedSteel.AddTubeBetween([3]float64{-w * 0.46, ry, -d * 0.46}, [3]float64{-w * 0.46, ry, d * 0.46}, 0.028, 0.028, 6)
		bs.galvanizedSteel.AddTubeBetween([3]float64{w * 0.46, ry, -d * 0.46}, [3]float64{w * 0.46, ry, d * 0.46}, 0.028, 0.028, 6)
	}
}

// BuildPowerplant generates a procedural industrial power plant, electrical substation,
// or energy facility prop aligned flush to Y = 0 with deterministic geometry, UVs,
// outward unit normals, tangents, and rich multi-material PBR slots.
func BuildPowerplant(opts PowerplantOptions) (*scenemodel.Built, PowerplantReport, error) {
	norm, err := pwplResolveOptions(opts)
	if err != nil {
		return nil, PowerplantReport{}, err
	}

	rng := pwplNewRNG(norm.seed)
	var bs pwplBuilderSet
	alertMode := norm.palette.alertMode

	switch norm.preset {
	case PowerplantTypeCoolingTower:
		pwplBuildCoolingTower(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, alertMode, rng)
	case PowerplantTypeTransformerBank:
		pwplBuildTransformerBank(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, alertMode, rng)
	case PowerplantTypeTurbineGenerator:
		pwplBuildTurbineGenerator(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, alertMode, rng)
	case PowerplantTypePylonTower:
		pwplBuildPylonTower(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, alertMode, rng)
	case PowerplantTypeControlPanel:
		pwplBuildControlPanel(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, alertMode, rng)
	case PowerplantTypePipeManifold:
		pwplBuildPipeManifold(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, alertMode, rng)
	case PowerplantTypeSolarArray:
		pwplBuildSolarArray(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, alertMode, rng)
	case PowerplantTypeSubstationYard:
		pwplBuildSubstationYard(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, alertMode, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := pwplBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range pwplAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type pwplSlot struct {
		name    string
		builder *pwplMeshBuilder
		mat     pwplMatDef
	}
	slots := []pwplSlot{
		{name: "poured_concrete", builder: &bs.pouredConcrete, mat: pal.pouredConcrete},
		{name: "galvanized_steel", builder: &bs.galvanizedSteel, mat: pal.galvanizedSteel},
		{name: "dark_iron", builder: &bs.darkIron, mat: pal.darkIron},
		{name: "turbine_enamel", builder: &bs.turbineEnamel, mat: pal.turbineEnamel},
		{name: "ceramic_insulator", builder: &bs.ceramicInsulator, mat: pal.ceramicInsulator},
		{name: "copper_busbar", builder: &bs.copperBusbar, mat: pal.copperBusbar},
		{name: "hazard_yellow", builder: &bs.hazardYellow, mat: pal.hazardYellow},
		{name: "solar_silicon", builder: &bs.solarSilicon, mat: pal.solarSilicon},
		{name: "beacon_emissive", builder: &bs.beaconEmissive, mat: pal.beaconEmissive},
		{name: "panel_emissive", builder: &bs.panelEmissive, mat: pal.panelEmissive},
		{name: "gauge_glass", builder: &bs.gaugeGlass, mat: pal.gaugeGlass},
		{name: "gravel_pad", builder: &bs.gravelPad, mat: pal.gravelPad},
	}

	var (
		parts       []scenemodel.Part
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasUVs      = true
		hasTangents = true
		hasEmissive = false
		bounds      = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.builder.Pos) == 0 || len(sl.builder.Idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.Pos,
			Normals:   sl.builder.Nrm,
			UVs:       sl.builder.Uv,
			Indices:   authorwinding.FaceOutward(sl.builder.Pos, sl.builder.Nrm, sl.builder.Idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, PowerplantReport{}, fmt.Errorf("scene: powerplant %s %s tangents: %w", norm.preset, sl.name, err)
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
			Name:         sl.name,
			BaseColor:    sl.mat.color,
			Roughness:    sl.mat.roughness,
			Metallic:     sl.mat.metallic,
			Emissive:     sl.mat.emissive,
			Transmission: sl.mat.transmission,
			IOR:          sl.mat.ior,
			AlphaMode:    sl.mat.alphaMode,
			DoubleSided:  sl.mat.doubleSided,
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
		return nil, PowerplantReport{}, fmt.Errorf("scene: powerplant %q produced no geometry", norm.preset)
	}

	nodeName := "powerplant_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, PowerplantReport{}, err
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

	report := PowerplantReport{
		Type:        norm.preset,
		Style:       norm.style,
		Width:       scenescatter.Round6(bounds.Max[0] - bounds.Min[0]),
		Depth:       scenescatter.Round6(bounds.Max[2] - bounds.Min[2]),
		Height:      scenescatter.Round6(bounds.Max[1] - bounds.Min[1]),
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

// BuildPowerplantSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// power plant or substation GLB asset under industrial lighting with hero camera framing.
func BuildPowerplantSceneDoc(glbRelPath string, report PowerplantReport) *sceneformat.SceneDoc {
	pal, ok := pwplResolvePalette(report.Style)
	if !ok {
		pal, _ = pwplResolvePalette(DefaultPowerplantStyle)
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
	el := 0.26
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.75, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := pwplLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(120.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.82)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "powerplant_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    pwplRoundF32(camX),
			Y:    pwplRoundF32(camY),
			PosZ: pwplRoundF32(camZ),
			RotX: pwplRoundF32(camPitch),
			RotY: pwplRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "facility_key",
			Name: "Facility Key Light",
			X:    pwplRoundF32(cx - dist*0.72),
			Y:    pwplRoundF32(cy + dist*1.15),
			PosZ: pwplRoundF32(cz + dist*0.64),
			RotX: -0.76,
			RotY: -0.58,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "facility_rim",
			Name: "Industrial Rim Light",
			X:    pwplRoundF32(cx + dist*0.82),
			Y:    pwplRoundF32(cy + dist*0.56),
			PosZ: pwplRoundF32(cz - dist*0.78),
			RotX: -0.34,
			RotY: 2.36,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "beacon_accent",
			Name: "Warning Beacon Accent",
			X:    pwplRoundF32(cx + spanX*0.28),
			Y:    pwplRoundF32(max(0.85, spanY*0.62)),
			PosZ: pwplRoundF32(cz + spanZ*0.32),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     pwplRoundF32(max(6.0, radius*3.2)),
			},
		},
		{
			ID:    modelID,
			Name:  "Powerplant " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Power Plant Facility - " + report.Type,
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
				HeightFalloff: 0.22,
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

// BuildPowerplantSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated power plant or substation asset.
func BuildPowerplantSceneYAML(glbRelPath string, report PowerplantReport) ([]byte, error) {
	doc := BuildPowerplantSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate powerplant scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode powerplant scene: %w", err)
	}
	return raw, nil
}

func pwplLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(pwplClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func pwplRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
