package scenevfx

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

// Supported procedural roadside gas-station, auto-garage, and highway pit-stop presets for BuildGasstation.
const (
	GasstationTypeFuelPump       = "fuel-pump"
	GasstationTypeCanopyBay      = "canopy-bay"
	GasstationTypeTireStack      = "tire-stack"
	GasstationTypeHydraulicLift  = "hydraulic-lift"
	GasstationTypeToolChest      = "tool-chest"
	GasstationTypePricePylon     = "price-pylon"
	GasstationTypeOilDrumRack    = "oil-drum-rack"
	GasstationTypeServiceStation = "service-station"
)

// Supported visual styles for procedural gas-station and auto-garage assets.
const (
	GasstationStyleRoute66Retro  = "route66-retro"
	GasstationStyleModernHighway = "modern-highway"
	GasstationStyleNeonMidnight  = "neon-midnight"
	GasstationStyleWastelandRust = "wasteland-rust"
)

// Defaults for procedural gas-station generation.
const (
	DefaultGasstationType  = GasstationTypeFuelPump
	DefaultGasstationStyle = GasstationStyleRoute66Retro
	DefaultGasstationSeed  = int64(1)
)

// GasstationTypes returns all 8 supported gas-station presets in canonical order.
func GasstationTypes() []string {
	return []string{
		GasstationTypeFuelPump,
		GasstationTypeCanopyBay,
		GasstationTypeTireStack,
		GasstationTypeHydraulicLift,
		GasstationTypeToolChest,
		GasstationTypePricePylon,
		GasstationTypeOilDrumRack,
		GasstationTypeServiceStation,
	}
}

// GasstationStyles returns all 4 supported gas-station visual styles in canonical order.
func GasstationStyles() []string {
	return []string{
		GasstationStyleRoute66Retro,
		GasstationStyleModernHighway,
		GasstationStyleNeonMidnight,
		GasstationStyleWastelandRust,
	}
}

// GasstationOptions configures procedural roadside gas-station and auto-garage prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, UVs, outward unit
// normals, tangents, and distinct PBR materials.
type GasstationOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// GasstationReport summarizes a generated procedural gas-station asset.
type GasstationReport struct {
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

type gstaDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func gstaDefaultDims(preset string) (gstaDefaults, bool) {
	switch preset {
	case GasstationTypeFuelPump:
		return gstaDefaults{Width: 2.80, Depth: 1.60, Height: 2.35}, true
	case GasstationTypeCanopyBay:
		return gstaDefaults{Width: 11.40, Depth: 7.60, Height: 5.60}, true
	case GasstationTypeTireStack:
		return gstaDefaults{Width: 2.40, Depth: 1.35, Height: 1.75}, true
	case GasstationTypeHydraulicLift:
		return gstaDefaults{Width: 3.45, Depth: 2.60, Height: 3.85}, true
	case GasstationTypeToolChest:
		return gstaDefaults{Width: 1.45, Depth: 0.72, Height: 1.32}, true
	case GasstationTypePricePylon:
		return gstaDefaults{Width: 2.40, Depth: 0.85, Height: 7.40}, true
	case GasstationTypeOilDrumRack:
		return gstaDefaults{Width: 2.15, Depth: 1.45, Height: 1.55}, true
	case GasstationTypeServiceStation:
		return gstaDefaults{Width: 15.60, Depth: 13.20, Height: 7.40}, true
	default:
		return gstaDefaults{}, false
	}
}

type gstaStylePalette struct {
	paintedFascia  math3d.Vec4
	fasciaAccent   math3d.Vec4
	concreteIsland math3d.Vec4
	tireRubber     math3d.Vec4
	brushedChrome  math3d.Vec4
	darkSteel      math3d.Vec4
	toolEnamel     math3d.Vec4
	hazardYellow   math3d.Vec4
	displayGlass   math3d.Vec4
	priceLEDBase   math3d.Vec4
	priceLEDEmit   math3d.Vec3
	canopyLEDBase  math3d.Vec4
	canopyLEDEmit  math3d.Vec3
	fasciaRough    float32
	skyZenith      string
	skyHorizon     string
	skyGround      string
	ambientHex     string
	fogHex         string
	keyHex         string
	rimHex         string
	pointHex       string
	ambInt         float32
	iblInt         float32
	keyInt         float32
	rimInt         float32
	pointInt       float32
	fogDensity     float32
	exposure       float32
}

func gstaResolveStyle(style string) (string, gstaStylePalette, error) {
	s := strings.ToLower(strings.TrimSpace(style))
	if s == "" {
		s = DefaultGasstationStyle
	}
	switch s {
	case GasstationStyleRoute66Retro:
		return s, gstaStylePalette{
			paintedFascia:  math3d.Vec4{X: 0.12, Y: 0.56, Z: 0.54, W: 1.0}, // vintage Americana turquoise
			fasciaAccent:   math3d.Vec4{X: 0.92, Y: 0.86, Z: 0.72, W: 1.0}, // warm cream enamel
			concreteIsland: math3d.Vec4{X: 0.62, Y: 0.58, Z: 0.52, W: 1.0},
			tireRubber:     math3d.Vec4{X: 0.11, Y: 0.11, Z: 0.12, W: 1.0},
			brushedChrome:  math3d.Vec4{X: 0.88, Y: 0.89, Z: 0.90, W: 1.0},
			darkSteel:      math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.21, W: 1.0},
			toolEnamel:     math3d.Vec4{X: 0.78, Y: 0.14, Z: 0.12, W: 1.0}, // classic cherry red
			hazardYellow:   math3d.Vec4{X: 0.93, Y: 0.69, Z: 0.10, W: 1.0},
			displayGlass:   math3d.Vec4{X: 0.05, Y: 0.07, Z: 0.08, W: 1.0},
			priceLEDBase:   math3d.Vec4{X: 1.00, Y: 0.76, Z: 0.28, W: 1.0},
			priceLEDEmit:   math3d.Vec3{X: 3.30, Y: 1.85, Z: 0.42},
			canopyLEDBase:  math3d.Vec4{X: 1.00, Y: 0.94, Z: 0.80, W: 1.0},
			canopyLEDEmit:  math3d.Vec3{X: 3.40, Y: 2.95, Z: 2.10},
			fasciaRough:    0.38,
			skyZenith:      "#233a66",
			skyHorizon:     "#e08b55",
			skyGround:      "#4d3728",
			ambientHex:     "#a68b76",
			fogHex:         "#875f4a",
			keyHex:         "#ffe0b8",
			rimHex:         "#ff9c63",
			pointHex:       "#ffcf80",
			ambInt:         0.40,
			iblInt:         0.46,
			keyInt:         2.30,
			rimInt:         0.72,
			pointInt:       2.45,
			fogDensity:     0.008,
			exposure:       1.04,
		}, nil
	case GasstationStyleModernHighway:
		return s, gstaStylePalette{
			paintedFascia:  math3d.Vec4{X: 0.09, Y: 0.30, Z: 0.68, W: 1.0}, // corporate highway blue
			fasciaAccent:   math3d.Vec4{X: 0.95, Y: 0.96, Z: 0.98, W: 1.0}, // crisp white
			concreteIsland: math3d.Vec4{X: 0.66, Y: 0.67, Z: 0.68, W: 1.0},
			tireRubber:     math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.11, W: 1.0},
			brushedChrome:  math3d.Vec4{X: 0.90, Y: 0.92, Z: 0.94, W: 1.0},
			darkSteel:      math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.22, W: 1.0},
			toolEnamel:     math3d.Vec4{X: 0.80, Y: 0.12, Z: 0.15, W: 1.0},
			hazardYellow:   math3d.Vec4{X: 0.97, Y: 0.78, Z: 0.08, W: 1.0},
			displayGlass:   math3d.Vec4{X: 0.04, Y: 0.06, Z: 0.09, W: 1.0},
			priceLEDBase:   math3d.Vec4{X: 0.32, Y: 1.00, Z: 0.56, W: 1.0},
			priceLEDEmit:   math3d.Vec3{X: 0.68, Y: 3.20, Z: 1.25},
			canopyLEDBase:  math3d.Vec4{X: 0.94, Y: 0.98, Z: 1.00, W: 1.0},
			canopyLEDEmit:  math3d.Vec3{X: 3.55, Y: 3.70, Z: 3.95},
			fasciaRough:    0.30,
			skyZenith:      "#2e64b8",
			skyHorizon:     "#b8d4ee",
			skyGround:      "#454b52",
			ambientHex:     "#9fb3c9",
			fogHex:         "#a2b8cc",
			keyHex:         "#fff8ec",
			rimHex:         "#b8d8ff",
			pointHex:       "#e6f4ff",
			ambInt:         0.48,
			iblInt:         0.55,
			keyInt:         2.55,
			rimInt:         0.68,
			pointInt:       2.20,
			fogDensity:     0.005,
			exposure:       1.02,
		}, nil
	case GasstationStyleNeonMidnight:
		return s, gstaStylePalette{
			paintedFascia:  math3d.Vec4{X: 0.14, Y: 0.12, Z: 0.34, W: 1.0}, // midnight indigo
			fasciaAccent:   math3d.Vec4{X: 0.84, Y: 0.14, Z: 0.54, W: 1.0}, // hot magenta trim
			concreteIsland: math3d.Vec4{X: 0.34, Y: 0.35, Z: 0.42, W: 1.0},
			tireRubber:     math3d.Vec4{X: 0.08, Y: 0.08, Z: 0.10, W: 1.0},
			brushedChrome:  math3d.Vec4{X: 0.84, Y: 0.88, Z: 0.94, W: 1.0},
			darkSteel:      math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.18, W: 1.0},
			toolEnamel:     math3d.Vec4{X: 0.72, Y: 0.10, Z: 0.24, W: 1.0},
			hazardYellow:   math3d.Vec4{X: 0.94, Y: 0.68, Z: 0.12, W: 1.0},
			displayGlass:   math3d.Vec4{X: 0.03, Y: 0.04, Z: 0.08, W: 1.0},
			priceLEDBase:   math3d.Vec4{X: 1.00, Y: 0.24, Z: 0.66, W: 1.0},
			priceLEDEmit:   math3d.Vec3{X: 3.90, Y: 0.65, Z: 2.35},
			canopyLEDBase:  math3d.Vec4{X: 0.35, Y: 0.96, Z: 1.00, W: 1.0},
			canopyLEDEmit:  math3d.Vec3{X: 0.85, Y: 3.45, Z: 3.95},
			fasciaRough:    0.28,
			skyZenith:      "#08091a",
			skyHorizon:     "#231942",
			skyGround:      "#0e0f1c",
			ambientHex:     "#4c507a",
			fogHex:         "#1b1836",
			keyHex:         "#8eb0ff",
			rimHex:         "#ff5ca8",
			pointHex:       "#4ae8ff",
			ambInt:         0.24,
			iblInt:         0.30,
			keyInt:         1.15,
			rimInt:         0.92,
			pointInt:       3.40,
			fogDensity:     0.015,
			exposure:       1.08,
		}, nil
	case GasstationStyleWastelandRust:
		return s, gstaStylePalette{
			paintedFascia:  math3d.Vec4{X: 0.48, Y: 0.24, Z: 0.14, W: 1.0}, // oxidized rust-ochre
			fasciaAccent:   math3d.Vec4{X: 0.62, Y: 0.54, Z: 0.38, W: 1.0}, // sun-bleached tan
			concreteIsland: math3d.Vec4{X: 0.46, Y: 0.42, Z: 0.36, W: 1.0},
			tireRubber:     math3d.Vec4{X: 0.14, Y: 0.13, Z: 0.12, W: 1.0},
			brushedChrome:  math3d.Vec4{X: 0.58, Y: 0.55, Z: 0.50, W: 1.0},
			darkSteel:      math3d.Vec4{X: 0.22, Y: 0.17, Z: 0.14, W: 1.0},
			toolEnamel:     math3d.Vec4{X: 0.52, Y: 0.18, Z: 0.12, W: 1.0},
			hazardYellow:   math3d.Vec4{X: 0.68, Y: 0.52, Z: 0.18, W: 1.0},
			displayGlass:   math3d.Vec4{X: 0.09, Y: 0.09, Z: 0.08, W: 1.0},
			priceLEDBase:   math3d.Vec4{X: 0.88, Y: 0.82, Z: 0.36, W: 1.0},
			priceLEDEmit:   math3d.Vec3{X: 1.95, Y: 1.65, Z: 0.48},
			canopyLEDBase:  math3d.Vec4{X: 0.90, Y: 0.94, Z: 0.72, W: 1.0},
			canopyLEDEmit:  math3d.Vec3{X: 1.75, Y: 1.95, Z: 1.05},
			fasciaRough:    0.76,
			skyZenith:      "#3a2d24",
			skyHorizon:     "#9c7652",
			skyGround:      "#362a1f",
			ambientHex:     "#826d58",
			fogHex:         "#6e5842",
			keyHex:         "#e3bc8d",
			rimHex:         "#b88558",
			pointHex:       "#d6b868",
			ambInt:         0.34,
			iblInt:         0.38,
			keyInt:         1.85,
			rimInt:         0.58,
			pointInt:       1.85,
			fogDensity:     0.018,
			exposure:       0.98,
		}, nil
	default:
		return "", gstaStylePalette{}, fmt.Errorf("scene: unsupported gasstation style %q (want one of: %s)", style, strings.Join(GasstationStyles(), ", "))
	}
}

type gstaResolvedOpts struct {
	preset  string
	style   string
	palette gstaStylePalette
	width   float64
	depth   float64
	height  float64
	defDims gstaDefaults
	seed    int64
}

func gstaResolveOptions(opts GasstationOptions) (gstaResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultGasstationType
	}
	defs, ok := gstaDefaultDims(preset)
	if !ok {
		return gstaResolvedOpts{}, fmt.Errorf("scene: unsupported gasstation type %q (want one of: %s)", opts.Type, strings.Join(GasstationTypes(), ", "))
	}

	style, pal, err := gstaResolveStyle(opts.Style)
	if err != nil {
		return gstaResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	}
	if !gstaIsPosFinite(w) {
		return gstaResolvedOpts{}, fmt.Errorf("scene: gasstation width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	}
	if !gstaIsPosFinite(d) {
		return gstaResolvedOpts{}, fmt.Errorf("scene: gasstation depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defs.Height
	}
	if !gstaIsPosFinite(h) {
		return gstaResolvedOpts{}, fmt.Errorf("scene: gasstation height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultGasstationSeed
	}

	return gstaResolvedOpts{
		preset:  preset,
		style:   style,
		palette: pal,
		width:   w,
		depth:   d,
		height:  h,
		defDims: defs,
		seed:    seed,
	}, nil
}

func gstaIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// gstaRNG is a deterministic xorshift64* PRNG for gas-station prop variations.
type gstaRNG struct {
	state uint64
}

func gstaNewRNG(seed int64) *gstaRNG {
	s := uint64(seed) ^ 0x4741535354413336
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &gstaRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *gstaRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *gstaRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *gstaRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

// gstaMeshBuilder accumulates geometry for one PBR material slot.
type gstaMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type gstaBuilderSet struct {
	paintedFascia  gstaMeshBuilder
	fasciaAccent   gstaMeshBuilder
	concreteIsland gstaMeshBuilder
	tireRubber     gstaMeshBuilder
	brushedChrome  gstaMeshBuilder
	darkSteel      gstaMeshBuilder
	toolEnamel     gstaMeshBuilder
	hazardYellow   gstaMeshBuilder
	displayGlass   gstaMeshBuilder
	priceLED       gstaMeshBuilder
	canopyLED      gstaMeshBuilder
}

func gstaAllBuilders(bs *gstaBuilderSet) []*gstaMeshBuilder {
	return []*gstaMeshBuilder{
		&bs.paintedFascia,
		&bs.fasciaAccent,
		&bs.concreteIsland,
		&bs.tireRubber,
		&bs.brushedChrome,
		&bs.darkSteel,
		&bs.toolEnamel,
		&bs.hazardYellow,
		&bs.displayGlass,
		&bs.priceLED,
		&bs.canopyLED,
	}
}

func gstaVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func gstaVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func gstaVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func gstaVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func gstaVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func gstaVecNorm(a [3]float64) [3]float64 {
	l := gstaVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func gstaRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return [3]float64{x, y, z}
}

func gstaRotY(p [3]float64, yaw float64) [3]float64 {
	if yaw == 0 {
		return p
	}
	c, s := math.Cos(yaw), math.Sin(yaw)
	return [3]float64{p[0]*c + p[2]*s, p[1], -p[0]*s + p[2]*c}
}

func gstaClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func gstaToVec3(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func gstaPerpBasis(dir [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := gstaVecNorm(gstaVecCross(up, dir))
	v := gstaVecNorm(gstaVecCross(dir, u))
	return u, v
}

func (b *gstaMeshBuilder) AddTri(a, c, d [3]float64, uvA, uvC, uvD [2]float64) {
	cr := gstaVecCross(gstaVecSub(c, a), gstaVecSub(d, a))
	if gstaVecLen(cr) < 1e-12 {
		return
	}
	nv := gstaToVec3(gstaVecNorm(cr))
	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos, gstaToVec3(a), gstaToVec3(c), gstaToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: float32(uvA[0]), Y: float32(uvA[1])},
		math3d.Vec2{X: float32(uvC[0]), Y: float32(uvC[1])},
		math3d.Vec2{X: float32(uvD[0]), Y: float32(uvD[1])},
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *gstaMeshBuilder) AddQuad(a, c, d, e [3]float64, uScale, vScale float64) {
	if uScale < 1e-4 {
		uScale = 1
	}
	if vScale < 1e-4 {
		vScale = 1
	}
	uvA := [2]float64{0, 0}
	uvC := [2]float64{uScale, 0}
	uvD := [2]float64{uScale, vScale}
	uvE := [2]float64{0, vScale}
	b.AddTri(a, c, d, uvA, uvC, uvD)
	b.AddTri(a, d, e, uvA, uvD, uvE)
}

func (b *gstaMeshBuilder) AddBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	corners := [8][3]float64{
		{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {-hx, hy, -hz},
		{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz},
	}
	for i := range corners {
		corners[i] = gstaVecAdd(gstaRotEuler(corners[i], rx, ry, rz), center)
	}
	b.AddQuad(corners[4], corners[5], corners[6], corners[7], size[0], size[1])
	b.AddQuad(corners[1], corners[0], corners[3], corners[2], size[0], size[1])
	b.AddQuad(corners[5], corners[1], corners[2], corners[6], size[2], size[1])
	b.AddQuad(corners[0], corners[4], corners[7], corners[3], size[2], size[1])
	b.AddQuad(corners[7], corners[6], corners[2], corners[3], size[0], size[2])
	b.AddQuad(corners[0], corners[1], corners[5], corners[4], size[0], size[2])
}

func (b *gstaMeshBuilder) AddCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := gstaVecSub(p1, p0)
	length := gstaVecLen(axis)
	if length < 1e-6 {
		return
	}
	dir := gstaVecScale(axis, 1.0/length)
	u, v := gstaPerpBasis(dir)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := gstaVecAdd(gstaVecScale(u, ca), gstaVecScale(v, sa))
		ring0[i] = gstaVecAdd(p0, gstaVecScale(radial, r0))
		ring1[i] = gstaVecAdd(p1, gstaVecScale(radial, r1))
	}

	circ := math.Pi * (r0 + r1)
	if circ < 0.05 {
		circ = 0.05
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs) * circ
		u1 := float64(i+1) / float64(segs) * circ
		b.AddTri(ring0[i], ring0[ni], ring1[ni], [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length})
		b.AddTri(ring0[i], ring1[ni], ring1[i], [2]float64{u0, 0}, [2]float64{u1, length}, [2]float64{u0, length})
	}
	if cap0 && r0 > 1e-5 {
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(ni) / float64(segs)
			b.AddTri(p0, ring0[ni], ring0[i],
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)})
		}
	}
	if cap1 && r1 > 1e-5 {
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(ni) / float64(segs)
			b.AddTri(p1, ring1[i], ring1[ni],
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)})
		}
	}
}

func (b *gstaMeshBuilder) AddSphere(center [3]float64, radius float64, lonSegs, latSegs int) {
	if radius <= 1e-5 {
		return
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	if latSegs < 4 {
		latSegs = 4
	}
	grid := make([][][3]float64, latSegs+1)
	for lat := 0; lat <= latSegs; lat++ {
		theta := math.Pi * float64(lat) / float64(latSegs)
		st, ct := math.Sin(theta), math.Cos(theta)
		grid[lat] = make([][3]float64, lonSegs+1)
		for lon := 0; lon <= lonSegs; lon++ {
			phi := 2.0 * math.Pi * float64(lon) / float64(lonSegs)
			sp, cp := math.Sin(phi), math.Cos(phi)
			grid[lat][lon] = [3]float64{
				center[0] + radius*st*cp,
				center[1] + radius*ct,
				center[2] + radius*st*sp,
			}
		}
	}
	for lat := 0; lat < latSegs; lat++ {
		v0 := float64(lat) / float64(latSegs)
		v1 := float64(lat+1) / float64(latSegs)
		for lon := 0; lon < lonSegs; lon++ {
			u0 := float64(lon) / float64(lonSegs)
			u1 := float64(lon+1) / float64(lonSegs)
			a := grid[lat][lon]
			c := grid[lat+1][lon]
			d := grid[lat+1][lon+1]
			e := grid[lat][lon+1]
			if lat > 0 {
				b.AddTri(a, e, d, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1})
			}
			if lat < latSegs-1 {
				b.AddTri(a, d, c, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
}

// addTorus builds a full torus lying in the local XZ plane (hole along Y), rotated by Euler (rx, ry, rz).
func (b *gstaMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majSegs, minSegs int, rx, ry, rz float64) {
	if majSegs < 6 {
		majSegs = 6
	}
	if minSegs < 6 {
		minSegs = 6
	}
	grid := make([][][3]float64, majSegs)
	for i := 0; i < majSegs; i++ {
		u := 2.0 * math.Pi * float64(i) / float64(majSegs)
		cu, su := math.Cos(u), math.Sin(u)
		grid[i] = make([][3]float64, minSegs)
		for j := 0; j < minSegs; j++ {
			v := 2.0 * math.Pi * float64(j) / float64(minSegs)
			cv, sv := math.Cos(v), math.Sin(v)
			r := majorR + minorR*cv
			local := [3]float64{r * cu, minorR * sv, r * su}
			grid[i][j] = gstaVecAdd(gstaRotEuler(local, rx, ry, rz), center)
		}
	}
	for i := 0; i < majSegs; i++ {
		ni := (i + 1) % majSegs
		u0 := float64(i) / float64(majSegs)
		u1 := float64(i+1) / float64(majSegs)
		for j := 0; j < minSegs; j++ {
			nj := (j + 1) % minSegs
			v0 := float64(j) / float64(minSegs)
			v1 := float64(j+1) / float64(minSegs)
			p00 := grid[i][j]
			p10 := grid[ni][j]
			p11 := grid[ni][nj]
			p01 := grid[i][nj]
			b.AddTri(p00, p01, p11, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1})
			b.AddTri(p00, p11, p10, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}
}

// addTubePath builds a smooth segmented tube along a polyline of control points.
func (b *gstaMeshBuilder) AddTubePath(pts [][3]float64, radius float64, segs int) {
	if len(pts) < 2 || radius <= 1e-5 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		b.AddCylinderBetween(pts[i], pts[i+1], radius, radius, segs, i == 0, i == len(pts)-2)
		if i > 0 {
			b.AddSphere(pts[i], radius*1.02, segs, 4)
		}
	}
}

func (b *gstaMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)

		nx := float64(b.Nrm[i].X) * invX
		ny := float64(b.Nrm[i].Y) * invY
		nz := float64(b.Nrm[i].Z) * invZ
		nl := math.Sqrt(nx*nx + ny*ny + nz*nz)
		if nl > 1e-9 {
			b.Nrm[i] = math3d.Vec3{X: float32(nx / nl), Y: float32(ny / nl), Z: float32(nz / nl)}
		}
	}
}

func gstaSetBoundsY(bs *gstaBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range gstaAllBuilders(bs) {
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

// gstaLocalPt transforms a local point (lx, ly, lz) by yaw around Y and translates to (ox, 0, oz).
func gstaLocalPt(ox, oz, yaw, lx, ly, lz float64) [3]float64 {
	r := gstaRotY([3]float64{lx, ly, lz}, yaw)
	return [3]float64{ox + r[0], r[1], oz + r[2]}
}

// gstaAddTreadedTire adds a realistic auto tire with sidewall torus, radial tread lugs, and alloy rim.
func gstaAddTreadedTire(bs *gstaBuilderSet, center [3]float64, outerR, width float64, rx, ry, rz float64, withRim bool) {
	minorR := width * 0.44
	majorR := outerR - minorR
	if majorR < 0.08 {
		majorR = 0.08
	}
	bs.tireRubber.AddTorus(center, majorR, minorR, 18, 10, rx, ry, rz)

	// Radial tread lugs around outer circumference.
	lugCount := 16
	lugW := width * 0.64
	lugThick := minorR * 0.16
	lugArc := 2.0 * math.Pi * outerR / float64(lugCount) * 0.48
	for i := 0; i < lugCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(lugCount)
		local := [3]float64{
			(outerR - lugThick*0.25) * math.Cos(ang),
			0,
			(outerR - lugThick*0.25) * math.Sin(ang),
		}
		// Orient lug tangent to the wheel perimeter in local XZ plane, then apply tire Euler rotation.
		lugLocalCorners := [8][3]float64{
			{-lugThick * 0.5, -lugW * 0.5, -lugArc * 0.5},
			{lugThick * 0.5, -lugW * 0.5, -lugArc * 0.5},
			{lugThick * 0.5, lugW * 0.5, -lugArc * 0.5},
			{-lugThick * 0.5, lugW * 0.5, -lugArc * 0.5},
			{-lugThick * 0.5, -lugW * 0.5, lugArc * 0.5},
			{lugThick * 0.5, -lugW * 0.5, lugArc * 0.5},
			{lugThick * 0.5, lugW * 0.5, lugArc * 0.5},
			{-lugThick * 0.5, lugW * 0.5, lugArc * 0.5},
		}
		var world [8][3]float64
		for k := range lugLocalCorners {
			p := gstaRotY(lugLocalCorners[k], -ang)
			p = gstaVecAdd(p, local)
			world[k] = gstaVecAdd(gstaRotEuler(p, rx, ry, rz), center)
		}
		bs.tireRubber.AddQuad(world[4], world[5], world[6], world[7], lugThick, lugW)
		bs.tireRubber.AddQuad(world[1], world[0], world[3], world[2], lugThick, lugW)
		bs.tireRubber.AddQuad(world[5], world[1], world[2], world[6], lugArc, lugW)
		bs.tireRubber.AddQuad(world[0], world[4], world[7], world[3], lugArc, lugW)
		bs.tireRubber.AddQuad(world[7], world[6], world[2], world[3], lugThick, lugArc)
		bs.tireRubber.AddQuad(world[0], world[1], world[5], world[4], lugThick, lugArc)
	}

	if withRim {
		rimR := majorR - minorR*0.62
		if rimR > 0.06 {
			p0 := gstaVecAdd(gstaRotEuler([3]float64{0, -width * 0.28, 0}, rx, ry, rz), center)
			p1 := gstaVecAdd(gstaRotEuler([3]float64{0, width * 0.28, 0}, rx, ry, rz), center)
			bs.brushedChrome.AddCylinderBetween(p0, p1, rimR, rimR, 14, true, true)

			hub0 := gstaVecAdd(gstaRotEuler([3]float64{0, -width * 0.34, 0}, rx, ry, rz), center)
			hub1 := gstaVecAdd(gstaRotEuler([3]float64{0, width * 0.34, 0}, rx, ry, rz), center)
			bs.darkSteel.AddCylinderBetween(hub0, hub1, rimR*0.36, rimR*0.36, 10, true, true)
		}
	}
}

// gstaAddLEDNumberRow adds glowing 7-segment-style LED digit bars on a display face.
func gstaAddLEDNumberRow(bs *gstaBuilderSet, ox, oz, yaw, y, zFace, faceSign, totalW, digitH float64, digits int) {
	if digits < 1 {
		digits = 3
	}
	step := totalW / float64(digits)
	segT := digitH * 0.14
	segD := 0.014
	for i := 0; i < digits; i++ {
		lx := -totalW*0.5 + step*(float64(i)+0.5)
		dw := step * 0.62
		// Top, middle, bottom horizontal bars + left/right vertical bars (stylized "8" / "3" / "9" readouts).
		for _, dy := range []float64{-digitH * 0.40, 0, digitH * 0.40} {
			bs.priceLED.AddBox(gstaLocalPt(ox, oz, yaw, lx, y+dy, zFace+faceSign*segD*0.5), [3]float64{dw, segT, segD}, 0, yaw, 0)
		}
		// Right vertical bar always lit; left vertical bar lit on alternating digits for realistic numerals.
		bs.priceLED.AddBox(gstaLocalPt(ox, oz, yaw, lx+dw*0.42, y, zFace+faceSign*segD*0.5), [3]float64{segT, digitH * 0.88, segD}, 0, yaw, 0)
		if i%2 == 0 {
			bs.priceLED.AddBox(gstaLocalPt(ox, oz, yaw, lx-dw*0.42, y+digitH*0.20, zFace+faceSign*segD*0.5), [3]float64{segT, digitH * 0.46, segD}, 0, yaw, 0)
		}
		if i == 0 {
			// Decimal point dot after first digit (e.g. 3.89).
			bs.priceLED.AddBox(gstaLocalPt(ox, oz, yaw, lx+step*0.48, y-digitH*0.38, zFace+faceSign*segD*0.5), [3]float64{segT * 1.1, segT * 1.1, segD}, 0, yaw, 0)
		}
	}
}

// ---------------------------------------------------------------------------
// 1. fuel-pump: island-mounted multi-grade gas dispenser
// ---------------------------------------------------------------------------

func gstaBuildFuelPump(bs *gstaBuilderSet, ox, oz, yaw, w, d, h float64, rng *gstaRNG) {
	islandH := 0.18
	islandD := d * 0.78
	islandBodyW := w - islandD
	if islandBodyW < 0.4 {
		islandBodyW = 0.4
	}

	// Concrete pump island with rounded cylinder ends and yellow curb rim.
	bs.concreteIsland.AddBox(gstaLocalPt(ox, oz, yaw, 0, islandH*0.5, 0), [3]float64{islandBodyW, islandH, islandD}, 0, yaw, 0)
	for _, side := range []float64{-1, 1} {
		endX := side * islandBodyW * 0.5
		bs.concreteIsland.AddCylinderBetween(
			gstaLocalPt(ox, oz, yaw, endX, 0, 0),
			gstaLocalPt(ox, oz, yaw, endX, islandH, 0),
			islandD*0.5, islandD*0.5, 14, true, true,
		)
	}
	// Hazard-yellow painted curb trim along long edges.
	for _, zSide := range []float64{-1, 1} {
		bs.hazardYellow.AddBox(
			gstaLocalPt(ox, oz, yaw, 0, islandH*0.55, zSide*(islandD*0.5+0.01)),
			[3]float64{islandBodyW * 0.96, islandH * 0.60, 0.025}, 0, yaw, 0,
		)
	}

	// Concrete & hazard-yellow steel bollard guards at both ends of the island.
	bollardH := 1.08
	for _, side := range []float64{-1, 1} {
		bx := side * (islandBodyW*0.5 + islandD*0.18)
		for _, bz := range []float64{-islandD * 0.24, islandD * 0.24} {
			bs.hazardYellow.AddCylinderBetween(
				gstaLocalPt(ox, oz, yaw, bx, islandH, bz),
				gstaLocalPt(ox, oz, yaw, bx, bollardH-0.06, bz),
				0.075, 0.075, 10, true, true,
			)
			bs.darkSteel.AddSphere(gstaLocalPt(ox, oz, yaw, bx, bollardH-0.06, bz), 0.076, 10, 5)
			// Reflective collar ring.
			bs.fasciaAccent.AddCylinderBetween(
				gstaLocalPt(ox, oz, yaw, bx, bollardH-0.26, bz),
				gstaLocalPt(ox, oz, yaw, bx, bollardH-0.18, bz),
				0.079, 0.079, 10, false, false,
			)
		}
		// Horizontal U-guard rail connecting the twin bollards.
		bs.darkSteel.AddCylinderBetween(
			gstaLocalPt(ox, oz, yaw, bx, bollardH*0.72, -islandD*0.24),
			gstaLocalPt(ox, oz, yaw, bx, bollardH*0.72, islandD*0.24),
			0.032, 0.032, 8, true, true,
		)
	}

	// Main dispenser cabinet seated on island.
	cabW := 1.12
	cabD := 0.62
	baseY := islandH
	cabH := h - baseY

	// Dark steel plinth & lower pump cabinet.
	plinthH := 0.14
	bs.darkSteel.AddBox(gstaLocalPt(ox, oz, yaw, 0, baseY+plinthH*0.5, 0), [3]float64{cabW * 0.96, plinthH, cabD * 0.94}, 0, yaw, 0)

	lowerH := cabH * 0.42
	lowerY := baseY + plinthH + lowerH*0.5
	bs.paintedFascia.AddBox(gstaLocalPt(ox, oz, yaw, 0, lowerY, 0), [3]float64{cabW, lowerH, cabD}, 0, yaw, 0)

	// Side upright columns framing the middle dispenser bay.
	midBaseY := baseY + plinthH + lowerH
	midH := cabH * 0.36
	colW := 0.14
	for _, side := range []float64{-1, 1} {
		bs.fasciaAccent.AddBox(
			gstaLocalPt(ox, oz, yaw, side*(cabW*0.5-colW*0.5), midBaseY+midH*0.5, 0),
			[3]float64{colW, midH, cabD * 0.96}, 0, yaw, 0,
		)
	}

	// Central meter core housing with recessed dual-sided digital display.
	coreW := cabW - colW*2.0
	coreD := cabD * 0.84
	bs.darkSteel.AddBox(gstaLocalPt(ox, oz, yaw, 0, midBaseY+midH*0.5, 0), [3]float64{coreW, midH, coreD}, 0, yaw, 0)

	// Top valance header box with illuminated canopy LED brand stripe.
	valBaseY := midBaseY + midH
	valH := h - valBaseY
	if valH < 0.24 {
		valH = 0.24
	}
	bs.paintedFascia.AddBox(gstaLocalPt(ox, oz, yaw, 0, valBaseY+valH*0.5, 0), [3]float64{cabW * 1.08, valH, cabD * 1.08}, 0, yaw, 0)
	// Illuminated fascia strip around header.
	for _, zSide := range []float64{-1, 1} {
		bs.canopyLED.AddBox(
			gstaLocalPt(ox, oz, yaw, 0, valBaseY+valH*0.52, zSide*(cabD*0.54+0.012)),
			[3]float64{cabW * 0.94, valH * 0.44, 0.022}, 0, yaw, 0,
		)
	}

	// Front and back dispenser displays, grade selector buttons, and card readers.
	for _, zSign := range []float64{-1, 1} {
		zFace := zSign * coreD * 0.5
		// Dark glossy display glass backing.
		bs.displayGlass.AddBox(
			gstaLocalPt(ox, oz, yaw, 0, midBaseY+midH*0.64, zFace+zSign*0.008),
			[3]float64{coreW * 0.86, midH * 0.44, 0.016}, 0, yaw, 0,
		)
		// Glowing price & gallon LED digit rows.
		gstaAddLEDNumberRow(bs, ox, oz, yaw, midBaseY+midH*0.72, zFace+zSign*0.016, zSign, coreW*0.68, 0.11, 4)
		gstaAddLEDNumberRow(bs, ox, oz, yaw, midBaseY+midH*0.54, zFace+zSign*0.016, zSign, coreW*0.56, 0.08, 3)

		// Three multi-grade octane selector buttons (87, 89, 93).
		btnY := midBaseY + midH*0.24
		btnBuilders := []*gstaMeshBuilder{&bs.hazardYellow, &bs.fasciaAccent, &bs.toolEnamel}
		for bIdx, bb := range btnBuilders {
			bx := (float64(bIdx) - 1.0) * (coreW * 0.25)
			bb.AddBox(
				gstaLocalPt(ox, oz, yaw, bx, btnY, zFace+zSign*0.018),
				[3]float64{coreW * 0.18, 0.11, 0.030}, 0, yaw, 0,
			)
		}

		// Card reader & keypad console on lower cabinet face.
		bs.darkSteel.AddBox(
			gstaLocalPt(ox, oz, yaw, coreW*0.26, lowerY+lowerH*0.24, zSign*(cabD*0.5+0.018)),
			[3]float64{0.20, 0.24, 0.036}, 0, yaw, 0,
		)
		bs.brushedChrome.AddBox(
			gstaLocalPt(ox, oz, yaw, coreW*0.26, lowerY+lowerH*0.28, zSign*(cabD*0.5+0.038)),
			[3]float64{0.11, 0.025, 0.012}, 0, yaw, 0,
		)
	}

	// Curved rubber hoses and brushed-chrome fuel nozzles on both sides.
	hoseSagJitter := rng.RangeF(-0.04, 0.04)
	for _, side := range []float64{-1, 1} {
		// Nozzle holster boot recessed on side column.
		hx := side * (cabW*0.5 + 0.02)
		holsterY := midBaseY + midH*0.35
		bs.darkSteel.AddBox(gstaLocalPt(ox, oz, yaw, hx, holsterY, 0), [3]float64{0.08, 0.30, 0.18}, 0, yaw, 0)

		// Chrome fuel nozzle handle, trigger guard, and angled spout.
		nozBase := gstaLocalPt(ox, oz, yaw, hx+side*0.05, holsterY-0.06, 0.02)
		nozTop := gstaLocalPt(ox, oz, yaw, hx+side*0.05, holsterY+0.08, 0.02)
		nozSpout := gstaLocalPt(ox, oz, yaw, hx+side*0.02, holsterY+0.18, -0.04)
		bs.brushedChrome.AddCylinderBetween(nozBase, nozTop, 0.024, 0.026, 8, true, true)
		bs.brushedChrome.AddCylinderBetween(nozTop, nozSpout, 0.014, 0.011, 8, true, true)
		bs.toolEnamel.AddBox(gstaLocalPt(ox, oz, yaw, hx+side*0.055, holsterY+0.02, 0.02), [3]float64{0.058, 0.12, 0.068}, 0, yaw, 0)

		// Hose swivel outlet high on valance side.
		outlet := [3]float64{side * (cabW*0.5 + 0.04), valBaseY + valH*0.28, -0.04}
		bs.brushedChrome.AddCylinderBetween(
			gstaLocalPt(ox, oz, yaw, side*cabW*0.48, outlet[1], outlet[2]),
			gstaLocalPt(ox, oz, yaw, outlet[0]+side*0.05, outlet[1], outlet[2]),
			0.026, 0.024, 8, true, true,
		)

		// Catenary rubber hose curve from upper outlet down and back up to nozzle base.
		const steps = 10
		pts := make([][3]float64, steps+1)
		pStart := [3]float64{outlet[0] + side*0.05, outlet[1], outlet[2]}
		pEnd := [3]float64{hx + side*0.05, holsterY - 0.06, 0.02}
		for s := 0; s <= steps; s++ {
			t := float64(s) / float64(steps)
			arch := math.Sin(math.Pi * t)
			lx := pStart[0]*(1-t) + pEnd[0]*t + side*(0.24*arch)
			ly := pStart[1]*(1-t) + pEnd[1]*t - (0.72+hoseSagJitter)*arch
			if ly < baseY+0.12 {
				ly = baseY + 0.12
			}
			lz := pStart[2]*(1-t) + pEnd[2]*t + 0.08*arch
			pts[s] = gstaLocalPt(ox, oz, yaw, lx, ly, lz)
		}
		bs.tireRubber.AddTubePath(pts, 0.021, 7)
	}
}

// ---------------------------------------------------------------------------
// 2. canopy-bay: cantilevered steel forecourt canopy with LED fascia & panels
// ---------------------------------------------------------------------------

func gstaBuildCanopyBay(bs *gstaBuilderSet, ox, oz, yaw, w, d, h float64, rng *gstaRNG) {
	fasciaH := 1.05
	deckBottomY := h - fasciaH
	colSpanX := w * 0.56
	colHalfW := 0.34
	colHalfD := 0.44

	// Twin heavy steel support columns with concrete plinths and yellow bumper guards.
	for _, side := range []float64{-1, 1} {
		cx := side * colSpanX * 0.5
		// Concrete base plinth.
		plinthH := 0.42
		bs.concreteIsland.AddBox(gstaLocalPt(ox, oz, yaw, cx, plinthH*0.5, 0), [3]float64{colHalfW*2 + 0.34, plinthH, colHalfD*2 + 0.34}, 0, yaw, 0)
		// Hazard-yellow bumper band around plinth.
		bs.hazardYellow.AddBox(gstaLocalPt(ox, oz, yaw, cx, plinthH+0.14, 0), [3]float64{colHalfW*2 + 0.20, 0.24, colHalfD*2 + 0.20}, 0, yaw, 0)
		// Main structural steel column core & painted cladding.
		bs.paintedFascia.AddBox(gstaLocalPt(ox, oz, yaw, cx, plinthH+(deckBottomY-plinthH)*0.5, 0), [3]float64{colHalfW * 2, deckBottomY - plinthH, colHalfD * 2}, 0, yaw, 0)
		// Accent vertical reveal strips on column faces.
		for _, zSide := range []float64{-1, 1} {
			bs.fasciaAccent.AddBox(
				gstaLocalPt(ox, oz, yaw, cx, plinthH+(deckBottomY-plinthH)*0.52, zSide*(colHalfD+0.015)),
				[3]float64{colHalfW * 0.55, (deckBottomY - plinthH) * 0.86, 0.025}, 0, yaw, 0,
			)
		}
		// Capital bracket gussets flaring into the canopy roof beams.
		bs.darkSteel.AddBox(gstaLocalPt(ox, oz, yaw, cx, deckBottomY-0.14, 0), [3]float64{colHalfW*2 + 0.52, 0.28, colHalfD*2 + 0.52}, 0, yaw, 0)
	}

	// Cantilevered canopy roof structure.
	// Underside ceiling soffit plate.
	soffitH := 0.14
	bs.fasciaAccent.AddBox(gstaLocalPt(ox, oz, yaw, 0, deckBottomY+soffitH*0.5, 0), [3]float64{w - 0.18, soffitH, d - 0.18}, 0, yaw, 0)
	// Exposed underside structural steel cross-beams.
	for i := -2; i <= 2; i++ {
		bx := float64(i) * (w * 0.19)
		bs.darkSteel.AddBox(gstaLocalPt(ox, oz, yaw, bx, deckBottomY-0.04, 0), [3]float64{0.14, 0.10, d - 0.36}, 0, yaw, 0)
	}
	// Outer painted fascia box.
	bs.paintedFascia.AddBox(gstaLocalPt(ox, oz, yaw, 0, deckBottomY+fasciaH*0.5, 0), [3]float64{w, fasciaH, d}, 0, yaw, 0)
	// Roof-top dark steel weather membrane & parapet cap.
	bs.darkSteel.AddBox(gstaLocalPt(ox, oz, yaw, 0, h-0.04, 0), [3]float64{w + 0.08, 0.08, d + 0.08}, 0, yaw, 0)
	// Lower fascia drip trim.
	bs.fasciaAccent.AddBox(gstaLocalPt(ox, oz, yaw, 0, deckBottomY+0.06, 0), [3]float64{w + 0.06, 0.10, d + 0.06}, 0, yaw, 0)

	// Continuous illuminated fascia stripe wrapping all 4 sides.
	stripeY := deckBottomY + fasciaH*0.52
	stripeH := fasciaH * 0.22
	for _, zSide := range []float64{-1, 1} {
		bs.canopyLED.AddBox(gstaLocalPt(ox, oz, yaw, 0, stripeY, zSide*(d*0.5+0.015)), [3]float64{w + 0.02, stripeH, 0.03}, 0, yaw, 0)
	}
	for _, xSide := range []float64{-1, 1} {
		bs.canopyLED.AddBox(gstaLocalPt(ox, oz, yaw, xSide*(w*0.5+0.015), stripeY, 0), [3]float64{0.03, stripeH, d + 0.02}, 0, yaw, 0)
	}

	// Recessed overhead LED panels (3 x 2 grid) on canopy underside.
	for ix := -1; ix <= 1; ix++ {
		px := float64(ix) * (w * 0.28)
		for _, iz := range []float64{-1, 1} {
			pz := iz * (d * 0.24)
			bs.darkSteel.AddBox(gstaLocalPt(ox, oz, yaw, px, deckBottomY-0.02, pz), [3]float64{1.15, 0.06, 0.72}, 0, yaw, 0)
			bs.canopyLED.AddBox(gstaLocalPt(ox, oz, yaw, px, deckBottomY-0.055, pz), [3]float64{0.98, 0.03, 0.56}, 0, yaw, 0)
		}
	}

	// Rooftop electrical junction box & conduit vent (deterministic subtle offset).
	ventX := rng.RangeF(-0.35, 0.35)
	bs.darkSteel.AddBox(gstaLocalPt(ox, oz, yaw, ventX, h+0.14, 0), [3]float64{0.85, 0.28, 0.65}, 0, yaw, 0)
}

// ---------------------------------------------------------------------------
// 3. tire-stack: nested stack of treaded rubber tires + steel tire-changer rack
// ---------------------------------------------------------------------------

func gstaBuildTireStack(bs *gstaBuilderSet, ox, oz, yaw, w, d, h float64, rng *gstaRNG) {
	tireR := 0.34
	tireW := 0.23

	// Left side: nested stack of 4 treaded auto tires resting on y = 0.
	stackX := -w * 0.26
	stackZ := d * 0.06
	for i := 0; i < 4; i++ {
		ty := tireW*0.5 + float64(i)*(tireW*0.92)
		jx := rng.RangeF(-0.025, 0.025)
		jz := rng.RangeF(-0.025, 0.025)
		jyaw := yaw + rng.RangeF(0, math.Pi*0.5)
		gstaAddTreadedTire(bs, gstaLocalPt(ox, oz, yaw, stackX+jx, ty, stackZ+jz), tireR, tireW, 0, jyaw, 0, i == 3)
	}

	// Spare tire leaning diagonally against the front of the tire stack.
	leanCenter := gstaLocalPt(ox, oz, yaw, stackX+tireR*0.96, tireR*0.88, stackZ+tireR*0.42)
	gstaAddTreadedTire(bs, leanCenter, tireR*0.95, tireW*0.92, math.Pi*0.36, yaw+0.35, 0.12, true)

	// Right side: heavy steel two-tier tire storage & changer rack.
	rackX := w * 0.20
	rackW := w * 0.52
	rackD := d * 0.68
	rackH := h

	// Four vertical corner steel posts with hazard-yellow base pads.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := rackX + sx*(rackW*0.5-0.04)
			pz := sz * (rackD*0.5 - 0.04)
			bs.hazardYellow.AddBox(gstaLocalPt(ox, oz, yaw, px, 0.03, pz), [3]float64{0.11, 0.06, 0.11}, 0, yaw, 0)
			bs.darkSteel.AddBox(gstaLocalPt(ox, oz, yaw, px, rackH*0.5, pz), [3]float64{0.055, rackH, 0.055}, 0, yaw, 0)
		}
	}

	// Horizontal twin cradle rails on lower and upper tiers.
	tierYs := []float64{rackH * 0.44, rackH * 0.94}
	for _, ty := range tierYs {
		for _, sz := range []float64{-1, 1} {
			pz := sz * (rackD * 0.34)
			bs.darkSteel.AddBox(gstaLocalPt(ox, oz, yaw, rackX, ty, pz), [3]float64{rackW, 0.05, 0.05}, 0, yaw, 0)
		}
		for _, sx := range []float64{-1, 1} {
			px := rackX + sx*(rackW*0.5-0.04)
			bs.toolEnamel.AddBox(gstaLocalPt(ox, oz, yaw, px, ty, 0), [3]float64{0.05, 0.06, rackD - 0.04}, 0, yaw, 0)
		}
	}

	// 3 upright treaded tires seated on the lower cradle tier.
	shelfTireY := tierYs[0] + tireR*0.78
	for i := -1; i <= 1; i++ {
		tx := rackX + float64(i)*(tireW*1.12)
		gstaAddTreadedTire(bs, gstaLocalPt(ox, oz, yaw, tx, shelfTireY, 0), tireR*0.92, tireW*0.92, 0, yaw, math.Pi*0.5, i == 0)
	}

	// Tire-changer pedestal & bead-breaker post beneath lower tier.
	chgX := rackX
	chgZ := 0.0
	bs.toolEnamel.AddBox(gstaLocalPt(ox, oz, yaw, chgX, 0.22, chgZ), [3]float64{0.46, 0.44, 0.44}, 0, yaw, 0)
	bs.brushedChrome.AddCylinderBetween(
		gstaLocalPt(ox, oz, yaw, chgX, 0.44, chgZ),
		gstaLocalPt(ox, oz, yaw, chgX, 0.56, chgZ),
		0.22, 0.22, 12, true, true,
	)
	bs.brushedChrome.AddCylinderBetween(
		gstaLocalPt(ox, oz, yaw, chgX, 0.56, chgZ),
		gstaLocalPt(ox, oz, yaw, chgX, 0.72, chgZ),
		0.032, 0.025, 8, true, true,
	)
}

// ---------------------------------------------------------------------------
// 4. hydraulic-lift: twin-post heavy steel automotive garage hoist
// ---------------------------------------------------------------------------

func gstaBuildHydraulicLift(bs *gstaBuilderSet, ox, oz, yaw, w, d, h float64, rng *gstaRNG) {
	postSpan := w * 0.84
	postW := 0.28
	postD := 0.34
	basePlateH := 0.04

	// Twin heavy steel H-columns with bolted floor baseplates.
	for _, side := range []float64{-1, 1} {
		px := side * postSpan * 0.5
		// Floor baseplate.
		bs.darkSteel.AddBox(gstaLocalPt(ox, oz, yaw, px, basePlateH*0.5, 0), [3]float64{0.56, basePlateH, 0.62}, 0, yaw, 0)
		// Anchor bolts.
		for _, bx := range []float64{-0.20, 0.20} {
			for _, bz := range []float64{-0.22, 0.22} {
				bs.brushedChrome.AddCylinderBetween(
					gstaLocalPt(ox, oz, yaw, px+bx, basePlateH, bz),
					gstaLocalPt(ox, oz, yaw, px+bx, basePlateH+0.035, bz),
					0.018, 0.018, 6, true, true,
				)
			}
		}

		// Main vertical post body (painted lift blue/red).
		bs.fasciaAccent.AddBox(gstaLocalPt(ox, oz, yaw, px, basePlateH+(h-basePlateH)*0.5, 0), [3]float64{postW, h - basePlateH, postD}, 0, yaw, 0)
		// Inner dark steel guide track facing the bay.
		bs.darkSteel.AddBox(gstaLocalPt(ox, oz, yaw, px-side*(postW*0.42), h*0.5, 0), [3]float64{0.08, h - 0.16, postD * 0.68}, 0, yaw, 0)
		// Hazard-yellow safety lock strip along column front.
		bs.hazardYellow.AddBox(gstaLocalPt(ox, oz, yaw, px, h*0.45, postD*0.5+0.012), [3]float64{0.07, h * 0.72, 0.02}, 0, yaw, 0)

		// Sliding lifting carriage positioned at realistic garage working height.
		carrY := 0.82 + rng.RangeF(-0.08, 0.14)
		carrX := px - side*(postW*0.5+0.09)
		bs.darkSteel.AddBox(gstaLocalPt(ox, oz, yaw, carrX, carrY, 0), [3]float64{0.18, 0.56, 0.36}, 0, yaw, 0)

		// Internal chrome hydraulic piston ram rising above carriage.
		bs.brushedChrome.AddCylinderBetween(
			gstaLocalPt(ox, oz, yaw, px-side*0.04, carrY+0.28, 0),
			gstaLocalPt(ox, oz, yaw, px-side*0.04, h-0.32, 0),
			0.038, 0.038, 10, true, true,
		)

		// Two swinging telescopic lift arms per carriage (front and rear).
		armY := carrY - 0.18
		for _, zSign := range []float64{-1, 1} {
			pivotX := carrX - side*0.06
			pivotZ := zSign * 0.14
			// Arm swing angle pointing inward toward vehicle jacking points.
			midX := pivotX - side*(w*0.18)
			midZ := pivotZ + zSign*(d*0.24)
			tipX := midX - side*(w*0.09)
			tipZ := midZ + zSign*(d*0.16)

			// Outer enamel steel arm beam.
			pPivot := gstaLocalPt(ox, oz, yaw, pivotX, armY, pivotZ)
			pMid := gstaLocalPt(ox, oz, yaw, midX, armY, midZ)
			pTip := gstaLocalPt(ox, oz, yaw, tipX, armY, tipZ)
			bs.toolEnamel.AddCylinderBetween(pPivot, pMid, 0.058, 0.052, 6, true, true)
			// Inner telescopic dark steel extension.
			bs.darkSteel.AddCylinderBetween(pMid, pTip, 0.042, 0.040, 6, true, true)
			// Pivot pin.
			bs.brushedChrome.AddCylinderBetween(
				gstaLocalPt(ox, oz, yaw, pivotX, armY-0.08, pivotZ),
				gstaLocalPt(ox, oz, yaw, pivotX, armY+0.10, pivotZ),
				0.028, 0.028, 8, true, true,
			)
			// Threaded screw adapter & rubber vehicle contact pad.
			bs.brushedChrome.AddCylinderBetween(
				gstaLocalPt(ox, oz, yaw, tipX, armY, tipZ),
				gstaLocalPt(ox, oz, yaw, tipX, armY+0.12, tipZ),
				0.026, 0.026, 8, true, true,
			)
			bs.tireRubber.AddBox(gstaLocalPt(ox, oz, yaw, tipX, armY+0.14, tipZ), [3]float64{0.15, 0.045, 0.15}, 0, yaw, 0)
		}
	}

	// Overhead equalizer crossbar connecting the twin posts.
	bs.darkSteel.AddBox(gstaLocalPt(ox, oz, yaw, 0, h-0.11, 0), [3]float64{postSpan + postW, 0.22, 0.24}, 0, yaw, 0)
	// Padded hazard-yellow overhead shutoff bar.
	bs.hazardYellow.AddCylinderBetween(
		gstaLocalPt(ox, oz, yaw, -postSpan*0.44, h-0.28, 0),
		gstaLocalPt(ox, oz, yaw, postSpan*0.44, h-0.28, 0),
		0.032, 0.032, 8, true, true,
	)

	// Side-mounted hydraulic power unit & control box on the right post.
	ctrlX := postSpan*0.5 + postW*0.5 + 0.16
	ctrlY := 1.48
	// Enamel hydraulic fluid reservoir tank.
	bs.toolEnamel.AddCylinderBetween(
		gstaLocalPt(ox, oz, yaw, ctrlX, ctrlY-0.36, 0.04),
		gstaLocalPt(ox, oz, yaw, ctrlX, ctrlY+0.08, 0.04),
		0.11, 0.11, 10, true, true,
	)
	// Electric motor housing above reservoir.
	bs.darkSteel.AddCylinderBetween(
		gstaLocalPt(ox, oz, yaw, ctrlX, ctrlY+0.10, 0.04),
		gstaLocalPt(ox, oz, yaw, ctrlX, ctrlY+0.42, 0.04),
		0.10, 0.10, 10, true, true,
	)
	// Control switch box with glowing power LED.
	bs.darkSteel.AddBox(gstaLocalPt(ox, oz, yaw, ctrlX, ctrlY+0.02, -0.14), [3]float64{0.14, 0.26, 0.12}, 0, yaw, 0)
	bs.priceLED.AddBox(gstaLocalPt(ox, oz, yaw, ctrlX+0.075, ctrlY+0.08, -0.14), [3]float64{0.015, 0.035, 0.035}, 0, yaw, 0)
	// Hydraulic hose loop from motor up into column.
	bs.tireRubber.AddTubePath([][3]float64{
		gstaLocalPt(ox, oz, yaw, ctrlX, ctrlY+0.14, 0.04),
		gstaLocalPt(ox, oz, yaw, ctrlX+0.10, ctrlY+0.34, -0.02),
		gstaLocalPt(ox, oz, yaw, postSpan*0.5+postW*0.45, ctrlY+0.55, 0),
	}, 0.018, 6)
}

// ---------------------------------------------------------------------------
// 5. tool-chest: wheeled multi-drawer red steel mechanic roller cabinet
// ---------------------------------------------------------------------------

func gstaBuildToolChest(bs *gstaBuilderSet, ox, oz, yaw, w, d, h float64, rng *gstaRNG) {
	casterH := 0.15
	cabW := w * 0.88
	cabD := d * 0.92
	cabH := h * 0.74
	cabBaseY := casterH

	// Four heavy-duty swivel casters.
	wheelR := 0.062
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (cabW*0.5 - 0.10)
			cz := sz * (cabD*0.5 - 0.10)
			// Mounting plate & fork.
			bs.brushedChrome.AddBox(gstaLocalPt(ox, oz, yaw, cx, cabBaseY-0.015, cz), [3]float64{0.10, 0.025, 0.10}, 0, yaw, 0)
			bs.brushedChrome.AddBox(gstaLocalPt(ox, oz, yaw, cx, wheelR+0.035, cz), [3]float64{0.04, 0.07, 0.06}, 0, yaw, 0)
			// Rubber caster wheel.
			bs.tireRubber.AddCylinderBetween(
				gstaLocalPt(ox, oz, yaw, cx, wheelR, cz-0.028),
				gstaLocalPt(ox, oz, yaw, cx, wheelR, cz+0.028),
				wheelR, wheelR, 12, true, true,
			)
		}
	}

	// Main red enamel roller cabinet body.
	bs.toolEnamel.AddBox(gstaLocalPt(ox, oz, yaw, 0, cabBaseY+cabH*0.5, 0), [3]float64{cabW, cabH, cabD}, 0, yaw, 0)
	// Dark steel corner bumper guards.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.darkSteel.AddBox(
				gstaLocalPt(ox, oz, yaw, sx*(cabW*0.5+0.006), cabBaseY+cabH*0.5, sz*(cabD*0.5+0.006)),
				[3]float64{0.03, cabH, 0.03}, 0, yaw, 0,
			)
		}
	}

	// 6 graduated front drawers with brushed-chrome full-width pulls.
	drawerFracs := []float64{0.11, 0.11, 0.13, 0.16, 0.20, 0.24}
	curY := cabBaseY + cabH - 0.035
	openIdx := 1
	openPull := rng.RangeF(0.06, 0.16)
	for i, frac := range drawerFracs {
		dh := (cabH - 0.07) * frac
		dy := curY - dh*0.5
		pullZ := 0.0
		if i == openIdx {
			pullZ = openPull
		}
		// Drawer front panel.
		bs.toolEnamel.AddBox(
			gstaLocalPt(ox, oz, yaw, 0, dy, cabD*0.5+0.014+pullZ),
			[3]float64{cabW * 0.90, dh * 0.86, 0.026}, 0, yaw, 0,
		)
		// Dark recess shadow strip.
		bs.darkSteel.AddBox(
			gstaLocalPt(ox, oz, yaw, 0, dy+dh*0.44, cabD*0.5+0.006+pullZ),
			[3]float64{cabW * 0.90, 0.008, 0.014}, 0, yaw, 0,
		)
		// Full-width brushed chrome drawer pull bar.
		bs.brushedChrome.AddBox(
			gstaLocalPt(ox, oz, yaw, 0, dy+dh*0.28, cabD*0.5+0.036+pullZ),
			[3]float64{cabW * 0.86, 0.024, 0.024}, 0, yaw, 0,
		)
		curY -= dh
	}

	// Tubular brushed-chrome side push handle on the left end.
	handleX := -cabW*0.5 - 0.07
	handleY := cabBaseY + cabH - 0.12
	bs.brushedChrome.AddCylinderBetween(
		gstaLocalPt(ox, oz, yaw, handleX, handleY, -cabD*0.36),
		gstaLocalPt(ox, oz, yaw, handleX, handleY, cabD*0.36),
		0.018, 0.018, 8, true, true,
	)
	for _, sz := range []float64{-1, 1} {
		bs.brushedChrome.AddCylinderBetween(
			gstaLocalPt(ox, oz, yaw, -cabW*0.5, handleY, sz*cabD*0.34),
			gstaLocalPt(ox, oz, yaw, handleX, handleY, sz*cabD*0.34),
			0.015, 0.015, 8, true, true,
		)
	}

	// Top rubber workbench mat & perimeter lip.
	topY := cabBaseY + cabH
	bs.tireRubber.AddBox(gstaLocalPt(ox, oz, yaw, 0, topY+0.012, 0), [3]float64{cabW * 0.96, 0.024, cabD * 0.94}, 0, yaw, 0)
	bs.darkSteel.AddBox(gstaLocalPt(ox, oz, yaw, 0, topY+0.025, -cabD*0.48), [3]float64{cabW, 0.05, 0.025}, 0, yaw, 0)

	// Socket tray with graduated brushed-chrome sockets & ratchet on the left top surface.
	trayX := -cabW * 0.18
	trayZ := -cabD * 0.06
	bs.darkSteel.AddBox(gstaLocalPt(ox, oz, yaw, trayX, topY+0.042, trayZ), [3]float64{0.46, 0.036, 0.28}, 0, yaw, 0)
	for row := 0; row < 2; row++ {
		sz := trayZ - 0.06 + float64(row)*0.12
		for col := 0; col < 7; col++ {
			sx := trayX - 0.17 + float64(col)*0.056
			sr := 0.012 + float64(col)*0.0018
			sh := 0.034 + float64(col)*0.005
			bs.brushedChrome.AddCylinderBetween(
				gstaLocalPt(ox, oz, yaw, sx, topY+0.055, sz),
				gstaLocalPt(ox, oz, yaw, sx, topY+0.055+sh, sz),
				sr, sr, 8, true, true,
			)
		}
	}
	// Chrome ratchet wrench resting beside the socket tray.
	bs.brushedChrome.AddCylinderBetween(
		gstaLocalPt(ox, oz, yaw, trayX-0.18, topY+0.036, cabD*0.24),
		gstaLocalPt(ox, oz, yaw, trayX+0.12, topY+0.036, cabD*0.28),
		0.011, 0.014, 8, true, true,
	)

	// Heavy cast-steel workbench vise bolted to the front-right top corner.
	viseX := cabW * 0.30
	viseZ := cabD * 0.16
	bs.darkSteel.AddBox(gstaLocalPt(ox, oz, yaw, viseX, topY+0.042, viseZ), [3]float64{0.20, 0.035, 0.22}, 0, yaw, 0)
	// Fixed & sliding vise jaws.
	bs.fasciaAccent.AddBox(gstaLocalPt(ox, oz, yaw, viseX, topY+0.13, viseZ-0.06), [3]float64{0.16, 0.15, 0.075}, 0, yaw, 0)
	bs.fasciaAccent.AddBox(gstaLocalPt(ox, oz, yaw, viseX, topY+0.13, viseZ+0.06), [3]float64{0.16, 0.15, 0.065}, 0, yaw, 0)
	// Steel jaw faces.
	bs.darkSteel.AddBox(gstaLocalPt(ox, oz, yaw, viseX, topY+0.18, viseZ-0.022), [3]float64{0.17, 0.05, 0.018}, 0, yaw, 0)
	bs.darkSteel.AddBox(gstaLocalPt(ox, oz, yaw, viseX, topY+0.18, viseZ+0.026), [3]float64{0.17, 0.05, 0.018}, 0, yaw, 0)
	// Chrome lead screw & T-bar handle.
	bs.brushedChrome.AddCylinderBetween(
		gstaLocalPt(ox, oz, yaw, viseX, topY+0.10, viseZ+0.08),
		gstaLocalPt(ox, oz, yaw, viseX, topY+0.10, viseZ+0.19),
		0.018, 0.018, 8, true, true,
	)
	bs.brushedChrome.AddCylinderBetween(
		gstaLocalPt(ox, oz, yaw, viseX-0.11, topY+0.10, viseZ+0.18),
		gstaLocalPt(ox, oz, yaw, viseX+0.11, topY+0.10, viseZ+0.18),
		0.011, 0.011, 8, true, true,
	)
}

// ---------------------------------------------------------------------------
// 6. price-pylon: tall highway-side fuel-price monolith sign
// ---------------------------------------------------------------------------

func gstaBuildPricePylon(bs *gstaBuilderSet, ox, oz, yaw, w, d, h float64, _ *gstaRNG) {
	plinthH := 0.55
	// Concrete base plinth.
	bs.concreteIsland.AddBox(gstaLocalPt(ox, oz, yaw, 0, plinthH*0.5, 0), [3]float64{w * 0.92, plinthH, d * 1.15}, 0, yaw, 0)
	// Hazard-yellow base bumper strip.
	bs.hazardYellow.AddBox(gstaLocalPt(ox, oz, yaw, 0, plinthH+0.06, 0), [3]float64{w * 0.84, 0.12, d * 0.96}, 0, yaw, 0)

	// Twin steel support pylons rising from plinth into monolith cabinet.
	cabBaseY := h * 0.24
	for _, side := range []float64{-1, 1} {
		px := side * (w * 0.30)
		bs.darkSteel.AddBox(gstaLocalPt(ox, oz, yaw, px, plinthH+(cabBaseY-plinthH)*0.5+0.20, 0), [3]float64{0.26, cabBaseY - plinthH + 0.40, d * 0.56}, 0, yaw, 0)
	}

	// Tall monolith sign cabinet housing the 3 fuel-grade LED price tiers.
	crownH := h * 0.20
	cabH := h - cabBaseY - crownH
	cabD := d * 0.68
	bs.paintedFascia.AddBox(gstaLocalPt(ox, oz, yaw, 0, cabBaseY+cabH*0.5, 0), [3]float64{w, cabH, cabD}, 0, yaw, 0)
	// Vertical accent side pilasters.
	for _, side := range []float64{-1, 1} {
		bs.fasciaAccent.AddBox(gstaLocalPt(ox, oz, yaw, side*(w*0.5+0.03), cabBaseY+cabH*0.5, 0), [3]float64{0.08, cabH * 1.02, cabD * 0.84}, 0, yaw, 0)
	}

	// 3 glowing LED fuel-grade price tiers on both front and back faces.
	rowH := (cabH - 0.40) / 3.0
	badgeBuilders := []*gstaMeshBuilder{&bs.hazardYellow, &bs.fasciaAccent, &bs.toolEnamel}
	for _, zSign := range []float64{-1, 1} {
		zFace := zSign * cabD * 0.5
		for r := 0; r < 3; r++ {
			ry := cabBaseY + 0.20 + rowH*(float64(r)+0.5)
			// Dark display glass readout panel.
			bs.displayGlass.AddBox(
				gstaLocalPt(ox, oz, yaw, w*0.09, ry, zFace+zSign*0.012),
				[3]float64{w * 0.68, rowH * 0.72, 0.024}, 0, yaw, 0,
			)
			// Fuel grade color badge on left side of each tier.
			badgeBuilders[r].AddBox(
				gstaLocalPt(ox, oz, yaw, -w*0.35, ry, zFace+zSign*0.016),
				[3]float64{w * 0.16, rowH * 0.66, 0.030}, 0, yaw, 0,
			)
			// Glowing LED price digits (e.g. 3.89 / 4.19 / 4.49).
			gstaAddLEDNumberRow(bs, ox, oz, yaw, ry, zFace+zSign*0.025, zSign, w*0.56, rowH*0.44, 3)
		}
	}

	// Illuminated brand crown box at top of monolith.
	crownBaseY := cabBaseY + cabH
	crownW := w * 1.14
	crownD := cabD * 1.12
	bs.paintedFascia.AddBox(gstaLocalPt(ox, oz, yaw, 0, crownBaseY+crownH*0.5, 0), [3]float64{crownW, crownH, crownD}, 0, yaw, 0)
	// Brushed-chrome bezel trim top & bottom of crown.
	bs.brushedChrome.AddBox(gstaLocalPt(ox, oz, yaw, 0, crownBaseY+0.05, 0), [3]float64{crownW + 0.06, 0.08, crownD + 0.06}, 0, yaw, 0)
	bs.brushedChrome.AddBox(gstaLocalPt(ox, oz, yaw, 0, h-0.05, 0), [3]float64{crownW + 0.06, 0.08, crownD + 0.06}, 0, yaw, 0)
	// Backlit illuminated brand emblem faces.
	for _, zSign := range []float64{-1, 1} {
		zFace := zSign * (crownD*0.5 + 0.015)
		bs.canopyLED.AddBox(gstaLocalPt(ox, oz, yaw, 0, crownBaseY+crownH*0.5, zFace), [3]float64{crownW * 0.84, crownH * 0.68, 0.026}, 0, yaw, 0)
		// Emblem chevron/diamond accent centered on backlit sign.
		bs.toolEnamel.AddBox(gstaLocalPt(ox, oz, yaw, 0, crownBaseY+crownH*0.5, zFace+zSign*0.020), [3]float64{crownH * 0.44, crownH * 0.44, 0.024}, 0, yaw, math.Pi*0.25)
	}
}

// ---------------------------------------------------------------------------
// 7. oil-drum-rack: containment pallet, ribbed 55-gallon drums, funnel & pump
// ---------------------------------------------------------------------------

func gstaBuildOilDrumRack(bs *gstaBuilderSet, ox, oz, yaw, w, d, h float64, rng *gstaRNG) {
	palletH := 0.22
	// Hazard-yellow steel spill-containment pallet sump basin.
	bs.hazardYellow.AddBox(gstaLocalPt(ox, oz, yaw, 0, palletH*0.5, 0), [3]float64{w, palletH, d}, 0, yaw, 0)
	// Forklift pocket dark cutouts along front/back.
	for _, sx := range []float64{-0.38, 0.38} {
		bs.darkSteel.AddBox(gstaLocalPt(ox, oz, yaw, sx*w, palletH*0.42, 0), [3]float64{0.26, palletH * 0.56, d + 0.015}, 0, yaw, 0)
	}
	// Slatted dark steel top grating resting in pallet rim.
	grateY := palletH + 0.018
	const slats = 7
	for i := 0; i < slats; i++ {
		sz := -d*0.42 + float64(i)*(d*0.84/float64(slats-1))
		bs.darkSteel.AddBox(gstaLocalPt(ox, oz, yaw, 0, grateY, sz), [3]float64{w * 0.94, 0.028, 0.065}, 0, yaw, 0)
	}

	// Three ribbed 55-gallon motor-oil drums seated on the grate.
	drumR := 0.295
	drumH := 0.88
	drumBaseY := grateY + 0.014
	drumSpecs := []struct {
		lx, lz  float64
		builder *gstaMeshBuilder
	}{
		{-w * 0.28, -d * 0.08, &bs.toolEnamel},
		{0.02 + rng.RangeF(-0.03, 0.03), d * 0.10, &bs.fasciaAccent},
		{w * 0.29, -d * 0.06, &bs.paintedFascia},
	}

	for _, ds := range drumSpecs {
		p0 := gstaLocalPt(ox, oz, yaw, ds.lx, drumBaseY, ds.lz)
		p1 := gstaLocalPt(ox, oz, yaw, ds.lx, drumBaseY+drumH, ds.lz)
		ds.builder.AddCylinderBetween(p0, p1, drumR, drumR, 16, true, true)

		// Top and bottom chime rims + two central rolling hoops.
		for _, frac := range []float64{0.02, 0.34, 0.66, 0.98} {
			ry := drumBaseY + drumH*frac
			bs.darkSteel.AddTorus(gstaLocalPt(ox, oz, yaw, ds.lx, ry, ds.lz), drumR+0.006, 0.016, 16, 6, 0, yaw, 0)
		}
		// Top bung plugs.
		bs.brushedChrome.AddCylinderBetween(
			gstaLocalPt(ox, oz, yaw, ds.lx+0.12, drumBaseY+drumH, ds.lz),
			gstaLocalPt(ox, oz, yaw, ds.lx+0.12, drumBaseY+drumH+0.03, ds.lz),
			0.028, 0.028, 8, true, true,
		)
		bs.brushedChrome.AddCylinderBetween(
			gstaLocalPt(ox, oz, yaw, ds.lx-0.12, drumBaseY+drumH, ds.lz+0.06),
			gstaLocalPt(ox, oz, yaw, ds.lx-0.12, drumBaseY+drumH+0.022, ds.lz+0.06),
			0.016, 0.016, 8, true, true,
		)
	}

	// Rotary hand pump mounted on the first drum, reaching up to h.
	pumpX := drumSpecs[0].lx + 0.08
	pumpZ := drumSpecs[0].lz
	pumpTopY := max(drumBaseY+drumH+0.42, h-0.06)
	bs.brushedChrome.AddCylinderBetween(
		gstaLocalPt(ox, oz, yaw, pumpX, drumBaseY+drumH, pumpZ),
		gstaLocalPt(ox, oz, yaw, pumpX, pumpTopY, pumpZ),
		0.024, 0.024, 10, true, true,
	)
	// Rotary pump housing drum.
	bs.darkSteel.AddCylinderBetween(
		gstaLocalPt(ox, oz, yaw, pumpX-0.06, pumpTopY-0.08, pumpZ),
		gstaLocalPt(ox, oz, yaw, pumpX+0.06, pumpTopY-0.08, pumpZ),
		0.075, 0.075, 12, true, true,
	)
	// Hand crank arm & handle grip.
	bs.brushedChrome.AddCylinderBetween(
		gstaLocalPt(ox, oz, yaw, pumpX+0.06, pumpTopY-0.08, pumpZ),
		gstaLocalPt(ox, oz, yaw, pumpX+0.08, pumpTopY+0.06, pumpZ+0.08),
		0.012, 0.012, 6, true, true,
	)
	bs.toolEnamel.AddCylinderBetween(
		gstaLocalPt(ox, oz, yaw, pumpX+0.08, pumpTopY+0.06, pumpZ+0.08),
		gstaLocalPt(ox, oz, yaw, pumpX+0.17, pumpTopY+0.06, pumpZ+0.08),
		0.018, 0.018, 8, true, true,
	)
	// Curved dispensing spout.
	bs.brushedChrome.AddTubePath([][3]float64{
		gstaLocalPt(ox, oz, yaw, pumpX, pumpTopY-0.04, pumpZ+0.06),
		gstaLocalPt(ox, oz, yaw, pumpX, pumpTopY-0.02, pumpZ+0.20),
		gstaLocalPt(ox, oz, yaw, pumpX, pumpTopY-0.14, pumpZ+0.28),
	}, 0.015, 7)

	// Wide chrome filling funnel seated in the second drum's bung.
	funX := drumSpecs[1].lx + 0.06
	funZ := drumSpecs[1].lz
	bs.brushedChrome.AddCylinderBetween(
		gstaLocalPt(ox, oz, yaw, funX, drumBaseY+drumH, funZ),
		gstaLocalPt(ox, oz, yaw, funX, drumBaseY+drumH+0.06, funZ),
		0.024, 0.024, 10, true, true,
	)
	from := len(bs.brushedChrome.Idx)
	bs.brushedChrome.AddCylinderBetween(
		gstaLocalPt(ox, oz, yaw, funX, drumBaseY+drumH+0.06, funZ),
		gstaLocalPt(ox, oz, yaw, funX, drumBaseY+drumH+0.24, funZ),
		0.024, 0.135, 14, false, false,
	)
	authorwinding.Thicken(&bs.brushedChrome.Pos, &bs.brushedChrome.Nrm, &bs.brushedChrome.Uv, &bs.brushedChrome.Idx, from, 0.006)

	// Steel drip pan & small yellow oil can on the front corner of the grate.
	bs.darkSteel.AddBox(gstaLocalPt(ox, oz, yaw, -w*0.28, grateY+0.04, d*0.28), [3]float64{0.34, 0.06, 0.28}, 0, yaw, 0)
	bs.hazardYellow.AddCylinderBetween(
		gstaLocalPt(ox, oz, yaw, w*0.30, grateY+0.014, d*0.30),
		gstaLocalPt(ox, oz, yaw, w*0.30, grateY+0.16, d*0.30),
		0.055, 0.045, 10, true, true,
	)
}

// ---------------------------------------------------------------------------
// 8. service-station: complete curated roadside gas-station vignette
// ---------------------------------------------------------------------------

func gstaBuildServiceStation(bs *gstaBuilderSet, w, d, h float64, rng *gstaRNG) {
	// Concrete forecourt pad with painted approach bay stripes.
	slabH := 0.06
	bs.concreteIsland.AddBox([3]float64{0, slabH * 0.5, 0}, [3]float64{w, slabH, d}, 0, 0, 0)
	// Painted lane guide stripes on the forecourt apron.
	for _, sx := range []float64{-3.6, 0.0, 3.6} {
		bs.hazardYellow.AddBox([3]float64{sx, slabH + 0.008, d*0.5 - 1.05}, [3]float64{0.14, 0.014, 1.45}, 0, 0, 0)
	}

	// Centered forecourt canopy bay.
	canopyDefs, _ := gstaDefaultDims(GasstationTypeCanopyBay)
	gstaBuildCanopyBay(bs, 0.0, -0.45, 0, canopyDefs.Width, canopyDefs.Depth, canopyDefs.Height, rng)

	// Two fuel pump islands beneath the canopy bay in twin fueling lanes.
	pumpDefs, _ := gstaDefaultDims(GasstationTypeFuelPump)
	gstaBuildFuelPump(bs, -2.50, -0.45, 0, pumpDefs.Width, pumpDefs.Depth, pumpDefs.Height, rng)
	gstaBuildFuelPump(bs, 2.50, -0.45, 0, pumpDefs.Width, pumpDefs.Depth, pumpDefs.Height, rng)

	// Tall highway price pylon at the front-left roadside corner.
	pylonDefs, _ := gstaDefaultDims(GasstationTypePricePylon)
	gstaBuildPricePylon(bs, -w*0.38, d*0.34, 0.32, pylonDefs.Width, pylonDefs.Depth, h, rng)

	// Service-apron props arranged cleanly along the rear/right work edge.
	tireDefs, _ := gstaDefaultDims(GasstationTypeTireStack)
	gstaBuildTireStack(bs, -3.40, -d*0.39, 0.08, tireDefs.Width, tireDefs.Depth, tireDefs.Height, rng)

	drumDefs, _ := gstaDefaultDims(GasstationTypeOilDrumRack)
	gstaBuildOilDrumRack(bs, 0.60, -d*0.39, -0.04, drumDefs.Width, drumDefs.Depth, drumDefs.Height, rng)

	chestDefs, _ := gstaDefaultDims(GasstationTypeToolChest)
	gstaBuildToolChest(bs, 3.60, -d*0.39, -0.22, chestDefs.Width, chestDefs.Depth, chestDefs.Height, rng)
}

// BuildGasstation generates a procedural roadside gas-station or auto-garage prop
// aligned flush to y = 0 with clean UVs, outward unit normals, tangents, and distinct PBR materials.
func BuildGasstation(opts GasstationOptions) (*scenemodel.Built, GasstationReport, error) {
	norm, err := gstaResolveOptions(opts)
	if err != nil {
		return nil, GasstationReport{}, err
	}

	rng := gstaNewRNG(norm.seed)
	var bs gstaBuilderSet

	switch norm.preset {
	case GasstationTypeFuelPump:
		gstaBuildFuelPump(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case GasstationTypeCanopyBay:
		gstaBuildCanopyBay(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case GasstationTypeTireStack:
		gstaBuildTireStack(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case GasstationTypeHydraulicLift:
		gstaBuildHydraulicLift(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case GasstationTypeToolChest:
		gstaBuildToolChest(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case GasstationTypePricePylon:
		gstaBuildPricePylon(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case GasstationTypeOilDrumRack:
		gstaBuildOilDrumRack(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case GasstationTypeServiceStation:
		gstaBuildServiceStation(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := gstaSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range gstaAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type gstaSlot struct {
		name      string
		builder   *gstaMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []gstaSlot{
		{
			name:      "painted_fascia",
			builder:   &bs.paintedFascia,
			color:     pal.paintedFascia,
			roughness: pal.fasciaRough,
			metallic:  0.26,
		},
		{
			name:      "fascia_accent",
			builder:   &bs.fasciaAccent,
			color:     pal.fasciaAccent,
			roughness: pal.fasciaRough,
			metallic:  0.22,
		},
		{
			name:      "concrete_island",
			builder:   &bs.concreteIsland,
			color:     pal.concreteIsland,
			roughness: 0.90,
			metallic:  0.0,
		},
		{
			name:      "tire_rubber",
			builder:   &bs.tireRubber,
			color:     pal.tireRubber,
			roughness: 0.88,
			metallic:  0.02,
		},
		{
			name:      "brushed_chrome",
			builder:   &bs.brushedChrome,
			color:     pal.brushedChrome,
			roughness: 0.22,
			metallic:  0.92,
		},
		{
			name:      "dark_steel",
			builder:   &bs.darkSteel,
			color:     pal.darkSteel,
			roughness: 0.46,
			metallic:  0.82,
		},
		{
			name:      "tool_enamel",
			builder:   &bs.toolEnamel,
			color:     pal.toolEnamel,
			roughness: 0.30,
			metallic:  0.34,
		},
		{
			name:      "hazard_yellow",
			builder:   &bs.hazardYellow,
			color:     pal.hazardYellow,
			roughness: 0.44,
			metallic:  0.18,
		},
		{
			name:      "display_glass",
			builder:   &bs.displayGlass,
			color:     pal.displayGlass,
			roughness: 0.10,
			metallic:  0.12,
		},
		{
			name:      "price_led",
			builder:   &bs.priceLED,
			color:     pal.priceLEDBase,
			roughness: 0.16,
			metallic:  0.04,
			emissive:  pal.priceLEDEmit,
		},
		{
			name:      "canopy_led",
			builder:   &bs.canopyLED,
			color:     pal.canopyLEDBase,
			roughness: 0.14,
			metallic:  0.0,
			emissive:  pal.canopyLEDEmit,
		},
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
			return nil, GasstationReport{}, fmt.Errorf("scene: gasstation %s %s tangents: %w", norm.preset, sl.name, err)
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
		if sl.emissive.X > 0 || sl.emissive.Y > 0 || sl.emissive.Z > 0 {
			hasEmissive = true
		}

		mat := scenemodel.Material{
			Name:      sl.name,
			BaseColor: sl.color,
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
			Emissive:  sl.emissive,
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
		return nil, GasstationReport{}, fmt.Errorf("scene: gasstation %q produced no geometry", norm.preset)
	}

	nodeName := "gasstation_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, GasstationReport{}, err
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

	report := GasstationReport{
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

// BuildGasstationSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated gas-station
// GLB asset under atmospheric highway forecourt lighting with hero framing.
func BuildGasstationSceneDoc(glbRelPath string, report GasstationReport) *sceneformat.SceneDoc {
	_, pal, err := gstaResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = gstaResolveStyle(DefaultGasstationStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.4, radius*2.65)

	az := 0.46
	el := 0.22
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.85, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := gstaLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(160.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.72)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "gasstation_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    gstaRoundF32(camX),
			Y:    gstaRoundF32(camY),
			PosZ: gstaRoundF32(camZ),
			RotX: gstaRoundF32(camPitch),
			RotY: gstaRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "highway_key",
			Name: "Highway Key Light",
			X:    gstaRoundF32(cx - dist*0.56),
			Y:    gstaRoundF32(cy + dist*1.05),
			PosZ: gstaRoundF32(cz + dist*0.62),
			RotX: -0.70,
			RotY: -0.50,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "forecourt_rim",
			Name: "Forecourt Rim Light",
			X:    gstaRoundF32(cx + dist*0.80),
			Y:    gstaRoundF32(cy + dist*0.52),
			PosZ: gstaRoundF32(cz - dist*0.76),
			RotX: -0.34,
			RotY: 2.38,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "canopy_accent",
			Name: "Canopy & Sign Accent",
			X:    gstaRoundF32(cx + spanX*0.12),
			Y:    gstaRoundF32(max(1.40, spanY*0.68)),
			PosZ: gstaRoundF32(cz + spanZ*0.28),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     gstaRoundF32(max(7.0, radius*3.6)),
			},
		},
		{
			ID:    modelID,
			Name:  "Gas Station " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Roadside Gas Station - " + report.Type,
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

// BuildGasstationSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated gas-station asset.
func BuildGasstationSceneYAML(glbRelPath string, report GasstationReport) ([]byte, error) {
	doc := BuildGasstationSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate gasstation scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode gasstation scene: %w", err)
	}
	return raw, nil
}

func gstaLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(gstaClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func gstaRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
