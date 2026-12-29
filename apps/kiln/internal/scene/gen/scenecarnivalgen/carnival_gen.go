package scenecarnivalgen

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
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

// Supported procedural carnival and fairground prop presets for BuildCarnival.
const (
	CarnivalTypeCarousel        = "carousel"
	CarnivalTypeFerrisWheel     = "ferris-wheel"
	CarnivalTypeTicketBooth     = "ticket-booth"
	CarnivalTypeGameTent        = "game-tent"
	CarnivalTypePrizeWheel      = "prize-wheel"
	CarnivalTypePopcornCart     = "popcorn-cart"
	CarnivalTypeStringLights    = "string-lights"
	CarnivalTypeFairgroundPlaza = "fairground-plaza"
)

// Supported visual styles for procedural carnival and fairground assets.
const (
	CarnivalStyleClassicRed   = "classic-red"
	CarnivalStylePastelSummer = "pastel-summer"
	CarnivalStyleNeonNight    = "neon-night"
	CarnivalStyleHauntedFaded = "haunted-faded"
)

// Defaults for procedural carnival and fairground generation.
const (
	DefaultCarnivalType  = CarnivalTypeCarousel
	DefaultCarnivalStyle = CarnivalStyleClassicRed
	DefaultCarnivalSeed  = int64(1)
)

// CarnivalTypes returns all 8 supported carnival and fairground presets in canonical order.
func CarnivalTypes() []string {
	return []string{
		CarnivalTypeCarousel,
		CarnivalTypeFerrisWheel,
		CarnivalTypeTicketBooth,
		CarnivalTypeGameTent,
		CarnivalTypePrizeWheel,
		CarnivalTypePopcornCart,
		CarnivalTypeStringLights,
		CarnivalTypeFairgroundPlaza,
	}
}

// CarnivalStyles returns all 4 supported carnival material styles in canonical order.
func CarnivalStyles() []string {
	return []string{
		CarnivalStyleClassicRed,
		CarnivalStylePastelSummer,
		CarnivalStyleNeonNight,
		CarnivalStyleHauntedFaded,
	}
}

// CarnivalOptions configures procedural carnival and fairground prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, UVs,
// outward unit normals, tangents, and distinct PBR materials.
type CarnivalOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// CarnivalReport summarizes a generated procedural carnival or fairground asset.
type CarnivalReport struct {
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

type carnDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func carnDefaultDims(preset string) (carnDefaults, bool) {
	switch preset {
	case CarnivalTypeCarousel:
		return carnDefaults{Width: 5.80, Depth: 5.80, Height: 4.90}, true
	case CarnivalTypeFerrisWheel:
		return carnDefaults{Width: 7.40, Depth: 3.60, Height: 8.80}, true
	case CarnivalTypeTicketBooth:
		return carnDefaults{Width: 2.10, Depth: 1.95, Height: 3.15}, true
	case CarnivalTypeGameTent:
		return carnDefaults{Width: 3.40, Depth: 2.35, Height: 3.25}, true
	case CarnivalTypePrizeWheel:
		return carnDefaults{Width: 1.45, Depth: 0.95, Height: 2.30}, true
	case CarnivalTypePopcornCart:
		return carnDefaults{Width: 1.55, Depth: 0.96, Height: 2.25}, true
	case CarnivalTypeStringLights:
		return carnDefaults{Width: 6.40, Depth: 2.60, Height: 3.40}, true
	case CarnivalTypeFairgroundPlaza:
		return carnDefaults{Width: 13.60, Depth: 11.40, Height: 5.10}, true
	default:
		return carnDefaults{}, false
	}
}

type carnStylePalette struct {
	canvasPrimary   math3d.Vec4
	canvasSecondary math3d.Vec4
	paintedWood     math3d.Vec4
	darkTimber      math3d.Vec4
	brass           math3d.Vec4
	steel           math3d.Vec4
	glass           math3d.Vec4
	accentPrimary   math3d.Vec4
	accentSecondary math3d.Vec4
	cable           math3d.Vec4
	bulbBase        math3d.Vec4
	bulbEmit        math3d.Vec3
	neonBase        math3d.Vec4
	neonEmit        math3d.Vec3
	skyZenith       string
	skyHorizon      string
	skyGround       string
	ambientHex      string
	fogHex          string
	keyHex          string
	rimHex          string
	pointHex        string
	ambInt          float32
	iblInt          float32
	keyInt          float32
	rimInt          float32
	pointInt        float32
	fogDensity      float32
	exposure        float32
}

func carnResolveStyle(style string) (string, carnStylePalette, error) {
	s := strings.ToLower(strings.TrimSpace(style))
	if s == "" {
		s = DefaultCarnivalStyle
	}
	switch s {
	case CarnivalStyleClassicRed:
		return s, carnStylePalette{
			canvasPrimary:   math3d.Vec4{X: 0.74, Y: 0.11, Z: 0.13, W: 1.0},
			canvasSecondary: math3d.Vec4{X: 0.95, Y: 0.90, Z: 0.79, W: 1.0},
			paintedWood:     math3d.Vec4{X: 0.62, Y: 0.14, Z: 0.15, W: 1.0},
			darkTimber:      math3d.Vec4{X: 0.25, Y: 0.15, Z: 0.09, W: 1.0},
			brass:           math3d.Vec4{X: 0.88, Y: 0.68, Z: 0.24, W: 1.0},
			steel:           math3d.Vec4{X: 0.24, Y: 0.28, Z: 0.34, W: 1.0},
			glass:           math3d.Vec4{X: 0.72, Y: 0.88, Z: 0.94, W: 1.0},
			accentPrimary:   math3d.Vec4{X: 0.14, Y: 0.42, Z: 0.64, W: 1.0},
			accentSecondary: math3d.Vec4{X: 0.92, Y: 0.70, Z: 0.18, W: 1.0},
			cable:           math3d.Vec4{X: 0.11, Y: 0.11, Z: 0.12, W: 1.0},
			bulbBase:        math3d.Vec4{X: 1.00, Y: 0.90, Z: 0.56, W: 1.0},
			bulbEmit:        math3d.Vec3{X: 3.10, Y: 2.25, Z: 0.78},
			neonBase:        math3d.Vec4{X: 1.00, Y: 0.78, Z: 0.42, W: 1.0},
			neonEmit:        math3d.Vec3{X: 2.40, Y: 1.45, Z: 0.45},
			skyZenith:       "#172244",
			skyHorizon:      "#7a4836",
			skyGround:       "#251814",
			ambientHex:      "#9c7c64",
			fogHex:          "#422b26",
			keyHex:          "#ffd49b",
			rimHex:          "#8ab0e8",
			pointHex:        "#ffae4a",
			ambInt:          0.38,
			iblInt:          0.42,
			keyInt:          2.05,
			rimInt:          0.66,
			pointInt:        3.10,
			fogDensity:      0.011,
			exposure:        1.05,
		}, nil
	case CarnivalStylePastelSummer:
		return s, carnStylePalette{
			canvasPrimary:   math3d.Vec4{X: 0.92, Y: 0.48, Z: 0.54, W: 1.0},
			canvasSecondary: math3d.Vec4{X: 0.97, Y: 0.95, Z: 0.86, W: 1.0},
			paintedWood:     math3d.Vec4{X: 0.88, Y: 0.85, Z: 0.78, W: 1.0},
			darkTimber:      math3d.Vec4{X: 0.54, Y: 0.42, Z: 0.30, W: 1.0},
			brass:           math3d.Vec4{X: 0.93, Y: 0.80, Z: 0.46, W: 1.0},
			steel:           math3d.Vec4{X: 0.56, Y: 0.76, Z: 0.86, W: 1.0},
			glass:           math3d.Vec4{X: 0.80, Y: 0.93, Z: 0.97, W: 1.0},
			accentPrimary:   math3d.Vec4{X: 0.46, Y: 0.82, Z: 0.74, W: 1.0},
			accentSecondary: math3d.Vec4{X: 0.96, Y: 0.82, Z: 0.44, W: 1.0},
			cable:           math3d.Vec4{X: 0.28, Y: 0.26, Z: 0.26, W: 1.0},
			bulbBase:        math3d.Vec4{X: 1.00, Y: 0.96, Z: 0.82, W: 1.0},
			bulbEmit:        math3d.Vec3{X: 2.55, Y: 2.25, Z: 1.55},
			neonBase:        math3d.Vec4{X: 0.98, Y: 0.72, Z: 0.78, W: 1.0},
			neonEmit:        math3d.Vec3{X: 2.15, Y: 1.40, Z: 1.50},
			skyZenith:       "#4f88c8",
			skyHorizon:      "#f5d6bd",
			skyGround:       "#968674",
			ambientHex:      "#e6ddd2",
			fogHex:          "#e5d7c8",
			keyHex:          "#fff3db",
			rimHex:          "#c0dff8",
			pointHex:        "#ffe09e",
			ambInt:          0.52,
			iblInt:          0.56,
			keyInt:          2.30,
			rimInt:          0.72,
			pointInt:        1.95,
			fogDensity:      0.007,
			exposure:        1.02,
		}, nil
	case CarnivalStyleNeonNight:
		return s, carnStylePalette{
			canvasPrimary:   math3d.Vec4{X: 0.78, Y: 0.10, Z: 0.56, W: 1.0},
			canvasSecondary: math3d.Vec4{X: 0.12, Y: 0.14, Z: 0.34, W: 1.0},
			paintedWood:     math3d.Vec4{X: 0.16, Y: 0.12, Z: 0.26, W: 1.0},
			darkTimber:      math3d.Vec4{X: 0.08, Y: 0.07, Z: 0.13, W: 1.0},
			brass:           math3d.Vec4{X: 0.84, Y: 0.78, Z: 0.92, W: 1.0},
			steel:           math3d.Vec4{X: 0.18, Y: 0.22, Z: 0.34, W: 1.0},
			glass:           math3d.Vec4{X: 0.38, Y: 0.82, Z: 0.96, W: 1.0},
			accentPrimary:   math3d.Vec4{X: 0.10, Y: 0.76, Z: 0.88, W: 1.0},
			accentSecondary: math3d.Vec4{X: 0.96, Y: 0.26, Z: 0.64, W: 1.0},
			cable:           math3d.Vec4{X: 0.07, Y: 0.07, Z: 0.10, W: 1.0},
			bulbBase:        math3d.Vec4{X: 0.42, Y: 0.94, Z: 1.00, W: 1.0},
			bulbEmit:        math3d.Vec3{X: 0.70, Y: 2.85, Z: 3.60},
			neonBase:        math3d.Vec4{X: 1.00, Y: 0.34, Z: 0.76, W: 1.0},
			neonEmit:        math3d.Vec3{X: 3.50, Y: 0.65, Z: 2.25},
			skyZenith:       "#060718",
			skyHorizon:      "#1d1038",
			skyGround:       "#0a0716",
			ambientHex:      "#4c4678",
			fogHex:          "#140e28",
			keyHex:          "#9cbcff",
			rimHex:          "#ff66c4",
			pointHex:        "#4ee6ff",
			ambInt:          0.28,
			iblInt:          0.32,
			keyInt:          1.55,
			rimInt:          0.95,
			pointInt:        3.60,
			fogDensity:      0.015,
			exposure:        1.10,
		}, nil
	case CarnivalStyleHauntedFaded:
		return s, carnStylePalette{
			canvasPrimary:   math3d.Vec4{X: 0.34, Y: 0.14, Z: 0.15, W: 1.0},
			canvasSecondary: math3d.Vec4{X: 0.56, Y: 0.52, Z: 0.43, W: 1.0},
			paintedWood:     math3d.Vec4{X: 0.24, Y: 0.21, Z: 0.18, W: 1.0},
			darkTimber:      math3d.Vec4{X: 0.12, Y: 0.10, Z: 0.09, W: 1.0},
			brass:           math3d.Vec4{X: 0.44, Y: 0.46, Z: 0.34, W: 1.0},
			steel:           math3d.Vec4{X: 0.26, Y: 0.20, Z: 0.17, W: 1.0},
			glass:           math3d.Vec4{X: 0.44, Y: 0.52, Z: 0.46, W: 1.0},
			accentPrimary:   math3d.Vec4{X: 0.24, Y: 0.32, Z: 0.28, W: 1.0},
			accentSecondary: math3d.Vec4{X: 0.48, Y: 0.38, Z: 0.22, W: 1.0},
			cable:           math3d.Vec4{X: 0.10, Y: 0.09, Z: 0.09, W: 1.0},
			bulbBase:        math3d.Vec4{X: 0.68, Y: 0.92, Z: 0.56, W: 1.0},
			bulbEmit:        math3d.Vec3{X: 1.25, Y: 2.45, Z: 0.85},
			neonBase:        math3d.Vec4{X: 0.92, Y: 0.68, Z: 0.34, W: 1.0},
			neonEmit:        math3d.Vec3{X: 2.15, Y: 1.15, Z: 0.32},
			skyZenith:       "#07090d",
			skyHorizon:      "#1d2421",
			skyGround:       "#0d0f0d",
			ambientHex:      "#45504a",
			fogHex:          "#171e1b",
			keyHex:          "#b5c6c2",
			rimHex:          "#6e8a78",
			pointHex:        "#a2d86e",
			ambInt:          0.25,
			iblInt:          0.26,
			keyInt:          1.35,
			rimInt:          0.62,
			pointInt:        2.95,
			fogDensity:      0.022,
			exposure:        1.08,
		}, nil
	default:
		return "", carnStylePalette{}, fmt.Errorf("scene: unsupported carnival style %q (want one of: %s)", style, strings.Join(CarnivalStyles(), ", "))
	}
}

type carnResolvedOpts struct {
	preset  string
	style   string
	palette carnStylePalette
	width   float64
	depth   float64
	height  float64
	defDims carnDefaults
	seed    int64
}

func carnResolveOptions(opts CarnivalOptions) (carnResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultCarnivalType
	}
	defs, ok := carnDefaultDims(preset)
	if !ok {
		return carnResolvedOpts{}, fmt.Errorf("scene: unsupported carnival type %q (want one of: %s)", opts.Type, strings.Join(CarnivalTypes(), ", "))
	}

	style, pal, err := carnResolveStyle(opts.Style)
	if err != nil {
		return carnResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	}
	if !carnIsPosFinite(w) {
		return carnResolvedOpts{}, fmt.Errorf("scene: carnival width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	}
	if !carnIsPosFinite(d) {
		return carnResolvedOpts{}, fmt.Errorf("scene: carnival depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defs.Height
	}
	if !carnIsPosFinite(h) {
		return carnResolvedOpts{}, fmt.Errorf("scene: carnival height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultCarnivalSeed
	}

	return carnResolvedOpts{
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

func carnIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// carnRNG is a deterministic xorshift64* PRNG for carnival asset generation.
type carnRNG struct {
	state uint64
}

func carnNewRNG(seed int64) *carnRNG {
	s := uint64(seed) ^ 0x4341524e4956414c
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &carnRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *carnRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *carnRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *carnRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

func (r *carnRNG) IntN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// carnMeshBuilder accumulates geometry for one PBR material slot.
type carnMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type carnBuilderSet struct {
	canvasPrimary   carnMeshBuilder
	canvasSecondary carnMeshBuilder
	paintedWood     carnMeshBuilder
	darkTimber      carnMeshBuilder
	brass           carnMeshBuilder
	steel           carnMeshBuilder
	glass           carnMeshBuilder
	accentPrimary   carnMeshBuilder
	accentSecondary carnMeshBuilder
	cable           carnMeshBuilder
	bulbGlow        carnMeshBuilder
	neonGlow        carnMeshBuilder
}

func carnAllBuilders(bs *carnBuilderSet) []*carnMeshBuilder {
	return []*carnMeshBuilder{
		&bs.canvasPrimary,
		&bs.canvasSecondary,
		&bs.paintedWood,
		&bs.darkTimber,
		&bs.brass,
		&bs.steel,
		&bs.glass,
		&bs.accentPrimary,
		&bs.accentSecondary,
		&bs.cable,
		&bs.bulbGlow,
		&bs.neonGlow,
	}
}

func carnVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func carnVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func carnVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func carnVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func carnVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func carnVecNorm(a [3]float64) [3]float64 {
	l := carnVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func carnRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func carnClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func carnToVec3(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func carnPerpBasis(dir [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := carnVecNorm(carnVecCross(up, dir))
	v := carnVecNorm(carnVecCross(dir, u))
	return u, v
}

func (b *carnMeshBuilder) AddTri(a, c, d [3]float64, uvA, uvC, uvD [2]float64) {
	cr := carnVecCross(carnVecSub(c, a), carnVecSub(d, a))
	if carnVecLen(cr) < 1e-12 {
		return
	}
	nv := carnToVec3(carnVecNorm(cr))
	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos, carnToVec3(a), carnToVec3(c), carnToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: float32(uvA[0]), Y: float32(uvA[1])},
		math3d.Vec2{X: float32(uvC[0]), Y: float32(uvC[1])},
		math3d.Vec2{X: float32(uvD[0]), Y: float32(uvD[1])},
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *carnMeshBuilder) AddQuad(a, c, d, e [3]float64, uScale, vScale float64) {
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

// addSheetQuad adds a quad of cloth that is seen from both sides.
func (b *carnMeshBuilder) addSheetQuad(a, c, d, e [3]float64, uScale, vScale float64) {
	b.AddQuad(a, c, d, e, uScale, vScale)
	b.AddQuad(a, e, d, c, vScale, uScale)
}

// addSheetTri adds a triangle of cloth that is seen from both sides.
func (b *carnMeshBuilder) addSheetTri(a, c, d [3]float64, uvA, uvC, uvD [2]float64) {
	b.AddTri(a, c, d, uvA, uvC, uvD)
	b.AddTri(d, c, a, uvD, uvC, uvA)
}

func (b *carnMeshBuilder) AddBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	corners := [8][3]float64{
		{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {-hx, hy, -hz},
		{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz},
	}
	for i := range corners {
		corners[i] = carnVecAdd(carnRotEuler(corners[i], rx, ry, rz), center)
	}
	b.AddQuad(corners[4], corners[5], corners[6], corners[7], size[0], size[1])
	b.AddQuad(corners[1], corners[0], corners[3], corners[2], size[0], size[1])
	b.AddQuad(corners[5], corners[1], corners[2], corners[6], size[2], size[1])
	b.AddQuad(corners[0], corners[4], corners[7], corners[3], size[2], size[1])
	b.AddQuad(corners[7], corners[6], corners[2], corners[3], size[0], size[2])
	b.AddQuad(corners[0], corners[1], corners[5], corners[4], size[0], size[2])
}

func (b *carnMeshBuilder) AddCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := carnVecSub(p1, p0)
	length := carnVecLen(axis)
	if length < 1e-6 {
		return
	}
	dir := carnVecScale(axis, 1.0/length)
	u, v := carnPerpBasis(dir)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := carnVecAdd(carnVecScale(u, ca), carnVecScale(v, sa))
		ring0[i] = carnVecAdd(p0, carnVecScale(radial, r0))
		ring1[i] = carnVecAdd(p1, carnVecScale(radial, r1))
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		if r0 > 1e-6 {
			b.AddTri(ring0[i], ring0[j], ring1[j], [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length})
		}
		if r1 > 1e-6 {
			b.AddTri(ring0[i], ring1[j], ring1[i], [2]float64{u0, 0}, [2]float64{u1, length}, [2]float64{u0, length})
		}
	}
	if cap0 && r0 > 1e-6 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.AddTri(p0, ring0[j], ring0[i], [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		}
	}
	if cap1 && r1 > 1e-6 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.AddTri(p1, ring1[i], ring1[j], [2]float64{0.5, 0.5}, [2]float64{0, 1}, [2]float64{1, 1})
		}
	}
}

func (b *carnMeshBuilder) AddPrismRing(cx, cz, y0, y1, r0, r1 float64, sides int, rotY float64, cap0, cap1 bool) {
	if sides < 3 {
		sides = 3
	}
	ring0 := make([][3]float64, sides)
	ring1 := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		ang := rotY + 2.0*math.Pi*float64(i)/float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring0[i] = [3]float64{cx + r0*ca, y0, cz + r0*sa}
		ring1[i] = [3]float64{cx + r1*ca, y1, cz + r1*sa}
	}
	h := math.Abs(y1 - y0)
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		if r0 > 1e-6 && r1 > 1e-6 {
			b.AddQuad(ring0[i], ring1[i], ring1[j], ring0[j], 1.0/float64(sides), h)
		} else if r0 > 1e-6 {
			b.AddTri(ring0[i], [3]float64{cx, y1, cz}, ring0[j], [2]float64{0, 0}, [2]float64{0.5, h}, [2]float64{1, 0})
		} else if r1 > 1e-6 {
			b.AddTri([3]float64{cx, y0, cz}, ring1[i], ring1[j], [2]float64{0.5, 0}, [2]float64{0, h}, [2]float64{1, h})
		}
	}
	if cap0 && r0 > 1e-6 {
		center0 := [3]float64{cx, y0, cz}
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			b.AddTri(center0, ring0[i], ring0[j], [2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
		}
	}
	if cap1 && r1 > 1e-6 {
		center1 := [3]float64{cx, y1, cz}
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			b.AddTri(center1, ring1[j], ring1[i], [2]float64{0.5, 0.5}, [2]float64{1, 1}, [2]float64{0, 1})
		}
	}
}

func (b *carnMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, latSegs, lonSegs int) {
	if latSegs < 4 {
		latSegs = 4
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	grid := make([][][3]float64, latSegs+1)
	for lat := 0; lat <= latSegs; lat++ {
		phi := math.Pi * float64(lat) / float64(latSegs)
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[lat] = make([][3]float64, lonSegs)
		for lon := 0; lon < lonSegs; lon++ {
			theta := 2.0 * math.Pi * float64(lon) / float64(lonSegs)
			st, ct := math.Sin(theta), math.Cos(theta)
			grid[lat][lon] = [3]float64{
				center[0] + rx*sp*ct,
				center[1] + ry*cp,
				center[2] + rz*sp*st,
			}
		}
	}
	for lat := 0; lat < latSegs; lat++ {
		v0 := float64(lat) / float64(latSegs)
		v1 := float64(lat+1) / float64(latSegs)
		for lon := 0; lon < lonSegs; lon++ {
			nlon := (lon + 1) % lonSegs
			u0 := float64(lon) / float64(lonSegs)
			u1 := float64(lon+1) / float64(lonSegs)
			a := grid[lat][lon]
			c := grid[lat+1][lon]
			d := grid[lat+1][nlon]
			e := grid[lat][nlon]
			if lat > 0 {
				b.AddTri(a, e, d, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1})
			}
			if lat < latSegs-1 {
				b.AddTri(a, d, c, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
}

func (b *carnMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majSegs, minSegs int, rx, ry, rz float64) {
	if majSegs < 8 {
		majSegs = 8
	}
	if minSegs < 4 {
		minSegs = 4
	}
	grid := make([][][3]float64, majSegs)
	for i := 0; i < majSegs; i++ {
		u := 2.0 * math.Pi * float64(i) / float64(majSegs)
		cu, su := math.Cos(u), math.Sin(u)
		grid[i] = make([][3]float64, minSegs)
		for j := 0; j < minSegs; j++ {
			v := 2.0 * math.Pi * float64(j) / float64(minSegs)
			cv, sv := math.Cos(v), math.Sin(v)
			rr := majorR + minorR*cv
			local := [3]float64{rr * cu, minorR * sv, rr * su}
			grid[i][j] = carnVecAdd(carnRotEuler(local, rx, ry, rz), center)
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
			a := grid[i][j]
			c := grid[i][nj]
			d := grid[ni][nj]
			e := grid[ni][j]
			b.AddTri(a, c, d, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1})
			b.AddTri(a, d, e, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}
}

func (b *carnMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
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

func carnSetBoundsY(bs *carnBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range carnAllBuilders(bs) {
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

// carnAddStripedConicalCanopy builds an alternating primary/secondary striped conical canopy
// with slight concave tent droop and scalloped hanging valance tabs.
func carnAddStripedConicalCanopy(bs *carnBuilderSet, cx, cz, yBase, yPeak, radius float64, stripes int) {
	if stripes < 8 {
		stripes = 8
	}
	rings := 4
	for i := 0; i < stripes; i++ {
		matB := &bs.canvasPrimary
		if i%2 == 1 {
			matB = &bs.canvasSecondary
		}
		a0 := 2.0 * math.Pi * float64(i) / float64(stripes)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(stripes)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		for r := 0; r < rings; r++ {
			t0 := float64(r) / float64(rings)
			t1 := float64(r+1) / float64(rings)
			rad0 := radius * (1.0 - t0)
			rad1 := radius * (1.0 - t1)
			// Slight concave tent curve
			sag0 := -0.09 * (yPeak - yBase) * math.Sin(math.Pi*t0)
			sag1 := -0.09 * (yPeak - yBase) * math.Sin(math.Pi*t1)
			y0 := yBase + (yPeak-yBase)*t0 + sag0
			y1 := yBase + (yPeak-yBase)*t1 + sag1

			p00 := [3]float64{cx + rad0*c0, y0, cz + rad0*s0}
			p01 := [3]float64{cx + rad0*c1, y0, cz + rad0*s1}
			if r == rings-1 {
				peak := [3]float64{cx, yPeak, cz}
				matB.AddTri(p00, peak, p01, [2]float64{0, t0}, [2]float64{0.5, 1}, [2]float64{1, t0})
				// Underside of top wedge
				matB.AddTri(p01, [3]float64{cx, yPeak - 0.04, cz}, p00, [2]float64{1, t0}, [2]float64{0.5, 1}, [2]float64{0, t0})
			} else {
				p10 := [3]float64{cx + rad1*c0, y1, cz + rad1*s0}
				p11 := [3]float64{cx + rad1*c1, y1, cz + rad1*s1}
				matB.AddQuad(p00, p10, p11, p01, 1.0, (y1-y0)+0.2)
				// Underside
				u00 := [3]float64{p00[0], p00[1] - 0.03, p00[2]}
				u01 := [3]float64{p01[0], p01[1] - 0.03, p01[2]}
				u10 := [3]float64{p10[0], p10[1] - 0.03, p10[2]}
				u11 := [3]float64{p11[0], p11[1] - 0.03, p11[2]}
				matB.AddQuad(u01, u11, u10, u00, 1.0, (y1-y0)+0.2)
			}
		}

		// Scalloped hanging valance skirt
		valDrop := 0.24
		am := 0.5 * (a0 + a1)
		cm, sm := math.Cos(am), math.Sin(am)
		topL := [3]float64{cx + radius*c0, yBase, cz + radius*s0}
		topR := [3]float64{cx + radius*c1, yBase, cz + radius*s1}
		botL := [3]float64{cx + (radius+0.02)*c0, yBase - valDrop*0.68, cz + (radius+0.02)*s0}
		botM := [3]float64{cx + (radius+0.03)*cm, yBase - valDrop, cz + (radius+0.03)*sm}
		botR := [3]float64{cx + (radius+0.02)*c1, yBase - valDrop*0.68, cz + (radius+0.02)*s1}
		matB.AddTri(topL, botM, botL, [2]float64{0, 1}, [2]float64{0.5, 0}, [2]float64{0, 0.3})
		matB.AddTri(topL, topR, botM, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{0.5, 0})
		matB.AddTri(topR, botR, botM, [2]float64{1, 1}, [2]float64{1, 0.3}, [2]float64{0.5, 0})
	}
}

// carnAddCarouselSteed builds a stylized carousel horse mount positioned at (cx, cy, cz)
// facing tangent direction yaw.
func carnAddCarouselSteed(bs *carnBuilderSet, cx, cy, cz, yaw, scale float64, primaryBody bool) {
	bodyMat := &bs.accentPrimary
	saddleMat := &bs.accentSecondary
	if !primaryBody {
		bodyMat = &bs.canvasSecondary
		saddleMat = &bs.paintedWood
	}

	xf := func(lx, ly, lz float64) [3]float64 {
		p := carnRotEuler([3]float64{lx * scale, ly * scale, lz * scale}, 0, yaw, 0)
		return [3]float64{cx + p[0], cy + p[1], cz + p[2]}
	}

	// Torso
	bodyMat.AddBox(xf(0, 0, 0), [3]float64{0.28 * scale, 0.30 * scale, 0.82 * scale}, 0, yaw, 0)
	bodyMat.AddSphere(xf(0, 0.02, 0.34), 0.16*scale, 0.17*scale, 0.22*scale, 6, 10)
	bodyMat.AddSphere(xf(0, 0.02, -0.34), 0.16*scale, 0.17*scale, 0.22*scale, 6, 10)

	// Arched neck and sculpted head
	bodyMat.AddCylinderBetween(xf(0, 0.06, 0.30), xf(0, 0.42, 0.48), 0.12*scale, 0.09*scale, 8, true, true)
	bodyMat.AddBox(xf(0, 0.46, 0.56), [3]float64{0.15 * scale, 0.16 * scale, 0.30 * scale}, 0.35, yaw, 0)
	// Ears
	bodyMat.AddCylinderBetween(xf(-0.05, 0.53, 0.48), xf(-0.06, 0.64, 0.46), 0.028*scale, 0.008*scale, 6, true, true)
	bodyMat.AddCylinderBetween(xf(0.05, 0.53, 0.48), xf(0.06, 0.64, 0.46), 0.028*scale, 0.008*scale, 6, true, true)
	// Flowing mane & tail
	saddleMat.AddBox(xf(0, 0.32, 0.34), [3]float64{0.05 * scale, 0.32 * scale, 0.10 * scale}, -0.45, yaw, 0)
	saddleMat.AddCylinderBetween(xf(0, 0.04, -0.44), xf(0, -0.26, -0.62), 0.06*scale, 0.02*scale, 7, true, true)

	// Saddle & brass stirrup trim
	saddleMat.AddBox(xf(0, 0.16, 0.0), [3]float64{0.31 * scale, 0.08 * scale, 0.36 * scale}, 0, yaw, 0)
	bs.brass.AddBox(xf(0, 0.18, 0.0), [3]float64{0.33 * scale, 0.04 * scale, 0.28 * scale}, 0, yaw, 0)

	// Prancing legs
	bodyMat.AddCylinderBetween(xf(-0.10, -0.08, 0.28), xf(-0.11, -0.34, 0.48), 0.048*scale, 0.032*scale, 7, true, true)
	bodyMat.AddCylinderBetween(xf(0.10, -0.08, 0.28), xf(0.11, -0.38, 0.36), 0.048*scale, 0.032*scale, 7, true, true)
	bodyMat.AddCylinderBetween(xf(-0.10, -0.08, -0.30), xf(-0.11, -0.42, -0.44), 0.048*scale, 0.032*scale, 7, true, true)
	bodyMat.AddCylinderBetween(xf(0.10, -0.08, -0.30), xf(0.11, -0.40, -0.38), 0.048*scale, 0.032*scale, 7, true, true)
}

// carnBuildCarousel builds a classic fairground carousel with striped conical canopy,
// tiered circular deck, brass poles, stylized mounts, and glowing marquee bulbs.
func carnBuildCarousel(bs *carnBuilderSet, cx, cz, w, d, h float64, rng *carnRNG) {
	radius := 0.5 * math.Min(w, d)
	deckR := radius * 0.96
	deckH := h * 0.085
	eaveY := h * 0.64
	peakY := h * 0.94

	// Tiered circular platform base + steps
	bs.darkTimber.AddPrismRing(cx, cz, 0, deckH*0.55, deckR*1.04, deckR*1.02, 24, 0, true, true)
	bs.paintedWood.AddPrismRing(cx, cz, deckH*0.55, deckH, deckR*0.97, deckR*0.96, 24, 0, true, true)
	bs.brass.AddTorus([3]float64{cx, deckH, cz}, deckR*0.95, 0.035, 32, 6, 0, 0, 0)

	// Entry steps on +Z side
	bs.darkTimber.AddBox([3]float64{cx, deckH * 0.25, cz + deckR*1.06}, [3]float64{deckR * 0.52, deckH * 0.50, 0.34}, 0, 0, 0)
	bs.brass.AddBox([3]float64{cx, deckH * 0.51, cz + deckR*1.06}, [3]float64{deckR * 0.54, 0.03, 0.36}, 0, 0, 0)

	// Central column with decorative panels & brass rings
	colR := radius * 0.20
	bs.paintedWood.AddPrismRing(cx, cz, deckH, eaveY, colR, colR*0.92, 12, 0, true, true)
	bs.brass.AddPrismRing(cx, cz, deckH, deckH+0.18, colR*1.12, colR*1.06, 12, 0, true, true)
	bs.brass.AddPrismRing(cx, cz, eaveY-0.22, eaveY, colR*1.04, colR*1.16, 12, 0, true, true)
	// Decorative mirror/accent strips around central column
	for i := 0; i < 6; i++ {
		ang := 2.0 * math.Pi * float64(i) / 6.0
		px := cx + (colR+0.015)*math.Cos(ang)
		pz := cz + (colR+0.015)*math.Sin(ang)
		bs.accentSecondary.AddBox([3]float64{px, 0.5 * (deckH + eaveY), pz}, [3]float64{0.04, (eaveY - deckH) * 0.70, colR * 0.52}, 0, -ang, 0)
	}

	// Crown frieze & marquee rim
	friezeH := h * 0.11
	friezeBot := eaveY - friezeH*0.35
	friezeTop := eaveY + friezeH*0.65
	bs.paintedWood.AddPrismRing(cx, cz, friezeBot, friezeTop, deckR*1.01, deckR*1.03, 24, 0, true, true)
	bs.brass.AddTorus([3]float64{cx, friezeBot, cz}, deckR*1.01, 0.04, 32, 6, 0, 0, 0)
	bs.brass.AddTorus([3]float64{cx, friezeTop, cz}, deckR*1.03, 0.04, 32, 6, 0, 0, 0)

	// Marquee bulbs around crown frieze
	bulbCount := 24
	for i := 0; i < bulbCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(bulbCount)
		br := deckR*1.03 + 0.04
		bx := cx + br*math.Cos(ang)
		bz := cz + br*math.Sin(ang)
		by := 0.5 * (friezeBot + friezeTop)
		bs.bulbGlow.AddSphere([3]float64{bx, by, bz}, 0.055, 0.055, 0.055, 5, 8)
		if i%2 == 0 {
			bs.neonGlow.AddBox([3]float64{cx + (deckR*1.02)*math.Cos(ang), by, cz + (deckR*1.02)*math.Sin(ang)}, [3]float64{0.03, friezeH * 0.45, 0.24}, 0, -ang, 0)
		}
	}

	// Striped conical canopy & finial spire
	carnAddStripedConicalCanopy(bs, cx, cz, friezeTop, peakY, deckR*1.06, 16)
	bs.brass.AddCylinderBetween([3]float64{cx, peakY - 0.04, cz}, [3]float64{cx, h, cz}, 0.07, 0.015, 10, true, true)
	bs.brass.AddSphere([3]float64{cx, peakY + (h-peakY)*0.45, cz}, 0.14, 0.14, 0.14, 6, 10)
	bs.bulbGlow.AddSphere([3]float64{cx, h, cz}, 0.07, 0.07, 0.07, 5, 8)

	// Brass poles and stylized carousel mounts
	mountCount := 8
	mountR := radius * 0.64
	steedScale := carnClamp(radius/2.9, 0.55, 1.35)
	phase := rng.RangeF(0, 0.4)
	for i := 0; i < mountCount; i++ {
		ang := phase + 2.0*math.Pi*float64(i)/float64(mountCount)
		px := cx + mountR*math.Cos(ang)
		pz := cz + mountR*math.Sin(ang)
		bs.brass.AddCylinderBetween([3]float64{px, deckH, pz}, [3]float64{px, friezeBot + 0.05, pz}, 0.036, 0.036, 8, true, true)

		// Alternating ride elevation
		bob := 0.24 * math.Sin(float64(i)*math.Pi*0.5+0.4)
		mountY := deckH + 1.05*steedScale + bob
		// Tangent yaw facing counter-clockwise around the platform
		tangentYaw := -ang
		carnAddCarouselSteed(bs, px, mountY, pz, tangentYaw, steedScale, i%2 == 0)
	}

	// Outer perimeter support columns & low safety rail
	for i := 0; i < 8; i++ {
		ang := 2.0 * math.Pi * float64(i) / 8.0
		// Leave entry gap at +Z
		if math.Abs(math.Sin(ang)-1.0) < 0.15 {
			continue
		}
		px := cx + deckR*0.92*math.Cos(ang)
		pz := cz + deckR*0.92*math.Sin(ang)
		bs.brass.AddCylinderBetween([3]float64{px, deckH, pz}, [3]float64{px, deckH + 0.76, pz}, 0.025, 0.025, 6, true, true)
	}
}

// carnBuildFerrisWheel builds a fairground Ferris wheel with A-frame steel support towers,
// twin spoked wheel rims, hanging passenger gondolas, and hub/rim lights.
func carnBuildFerrisWheel(bs *carnBuilderSet, cx, cz, w, d, h float64, rng *carnRNG) {
	wheelR := math.Min(w*0.44, h*0.41)
	hubY := h - wheelR - 0.35
	if hubY < wheelR+0.95 {
		hubY = wheelR + 0.95
	}
	rimHalfZ := d * 0.20
	towerHalfZ := d * 0.36
	legSpreadX := wheelR * 0.62

	// Heavy timber/steel boarding deck
	deckW := legSpreadX*2.3 + 0.8
	deckD := d * 0.96
	deckH := 0.28
	bs.darkTimber.AddBox([3]float64{cx, deckH * 0.5, cz}, [3]float64{deckW, deckH, deckD}, 0, 0, 0)
	bs.paintedWood.AddBox([3]float64{cx, deckH + 0.03, cz}, [3]float64{deckW * 0.94, 0.06, deckD * 0.92}, 0, 0, 0)

	// Boarding ramp on +Z side
	bs.darkTimber.AddBox([3]float64{cx, deckH * 0.35, cz + deckD*0.56}, [3]float64{1.35, deckH * 0.70, 0.52}, 0, 0, 0)

	// Twin A-frame steel support towers (front and back along Z)
	for _, zSign := range []float64{-1, 1} {
		tz := cz + zSign*towerHalfZ
		topP := [3]float64{cx, hubY, tz}
		leftFoot := [3]float64{cx - legSpreadX, deckH, tz + zSign*0.18}
		rightFoot := [3]float64{cx + legSpreadX, deckH, tz + zSign*0.18}

		bs.steel.AddCylinderBetween(leftFoot, topP, 0.13, 0.09, 8, true, true)
		bs.steel.AddCylinderBetween(rightFoot, topP, 0.13, 0.09, 8, true, true)
		// Base anchor plates
		bs.steel.AddBox([3]float64{leftFoot[0], deckH + 0.08, leftFoot[2]}, [3]float64{0.42, 0.16, 0.42}, 0, 0, 0)
		bs.steel.AddBox([3]float64{rightFoot[0], deckH + 0.08, rightFoot[2]}, [3]float64{0.42, 0.16, 0.42}, 0, 0, 0)

		// Horizontal cross-braces on each A-frame
		for _, frac := range []float64{0.32, 0.62} {
			lx := leftFoot[0]*(1-frac) + topP[0]*frac
			rx := rightFoot[0]*(1-frac) + topP[0]*frac
			by := deckH*(1-frac) + hubY*frac
			bz := leftFoot[2]*(1-frac) + topP[2]*frac
			bs.steel.AddCylinderBetween([3]float64{lx, by, bz}, [3]float64{rx, by, bz}, 0.055, 0.055, 6, true, true)
		}
		// Bearing housing cap
		bs.brass.AddCylinderBetween([3]float64{cx, hubY, tz - 0.14}, [3]float64{cx, hubY, tz + 0.14}, 0.24, 0.24, 12, true, true)
	}

	// Main horizontal steel axle & glowing hub caps
	bs.steel.AddCylinderBetween([3]float64{cx, hubY, cz - towerHalfZ - 0.22}, [3]float64{cx, hubY, cz + towerHalfZ + 0.22}, 0.14, 0.14, 12, true, true)
	for _, zSign := range []float64{-1, 1} {
		hz := cz + zSign*(towerHalfZ+0.25)
		bs.brass.AddCylinderBetween([3]float64{cx, hubY, hz - 0.04*zSign}, [3]float64{cx, hubY, hz + 0.06*zSign}, 0.46, 0.38, 16, true, true)
		bs.neonGlow.AddSphere([3]float64{cx, hubY, hz + 0.09*zSign}, 0.22, 0.22, 0.10, 6, 12)
		for k := 0; k < 8; k++ {
			a := 2.0 * math.Pi * float64(k) / 8.0
			bs.bulbGlow.AddSphere([3]float64{cx + 0.34*math.Cos(a), hubY + 0.34*math.Sin(a), hz + 0.06*zSign}, 0.045, 0.045, 0.045, 4, 6)
		}
	}

	// Twin spoked wheel rims (outer + inner structural rings)
	gondolaCount := 12
	phase := rng.RangeF(0, 0.25)
	innerR := wheelR * 0.62

	for _, zSign := range []float64{-1, 1} {
		rz := cz + zSign*rimHalfZ
		// Outer and inner circular torus rims in XY plane (rotated 90 deg around X)
		bs.steel.AddTorus([3]float64{cx, hubY, rz}, wheelR, 0.075, 36, 6, math.Pi*0.5, 0, 0)
		bs.steel.AddTorus([3]float64{cx, hubY, rz}, innerR, 0.05, 32, 6, math.Pi*0.5, 0, 0)
		bs.brass.AddTorus([3]float64{cx, hubY, rz + 0.06*zSign}, wheelR*0.97, 0.025, 36, 5, math.Pi*0.5, 0, 0)
	}

	// Radial spokes, crossbars, rim lights, and hanging passenger gondolas
	for i := 0; i < gondolaCount; i++ {
		ang := phase + 2.0*math.Pi*float64(i)/float64(gondolaCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := cx + wheelR*ca
		ry := hubY + wheelR*sa

		for _, zSign := range []float64{-1, 1} {
			rz := cz + zSign*rimHalfZ
			bs.steel.AddCylinderBetween([3]float64{cx, hubY, rz}, [3]float64{rx, ry, rz}, 0.04, 0.032, 6, true, true)
			// Glowing rim marquee bulb at every spoke tip
			bs.bulbGlow.AddSphere([3]float64{rx, ry, rz + 0.11*zSign}, 0.06, 0.06, 0.06, 5, 8)
		}

		// Crossbar axle connecting the two rims at the gondola pivot
		bs.brass.AddCylinderBetween([3]float64{rx, ry, cz - rimHalfZ}, [3]float64{rx, ry, cz + rimHalfZ}, 0.036, 0.036, 6, true, true)

		// Hanging passenger gondola (always hangs straight down under gravity)
		gonW := 0.66
		gonD := rimHalfZ * 1.48
		gonDrop := 0.72
		cabY := ry - gonDrop

		cabMat := &bs.accentPrimary
		if i%2 == 1 {
			cabMat = &bs.accentSecondary
		}
		if i%3 == 2 {
			cabMat = &bs.paintedWood
		}

		// Suspension yoke rods
		bs.steel.AddCylinderBetween([3]float64{rx, ry, cz - gonD*0.42}, [3]float64{rx, cabY + 0.20, cz - gonD*0.42}, 0.022, 0.022, 5, true, true)
		bs.steel.AddCylinderBetween([3]float64{rx, ry, cz + gonD*0.42}, [3]float64{rx, cabY + 0.20, cz + gonD*0.42}, 0.022, 0.022, 5, true, true)

		// Cabin bucket body
		cabMat.AddBox([3]float64{rx, cabY - 0.14, cz}, [3]float64{gonW, 0.34, gonD}, 0, 0, 0)
		// Bench seat & brass handrail
		bs.darkTimber.AddBox([3]float64{rx, cabY - 0.06, cz}, [3]float64{gonW * 0.84, 0.05, gonD * 0.82}, 0, 0, 0)
		bs.brass.AddBox([3]float64{rx, cabY + 0.05, cz}, [3]float64{gonW * 1.04, 0.04, gonD * 1.04}, 0, 0, 0)
		// Small striped gondola roof canopy
		roofMat := &bs.canvasPrimary
		if i%2 == 1 {
			roofMat = &bs.canvasSecondary
		}
		roofMat.AddBox([3]float64{rx, cabY + 0.28, cz}, [3]float64{gonW * 1.08, 0.08, gonD * 1.06}, 0, 0, 0)
	}
}

// carnBuildTicketBooth builds a striped fairground ticket pavilion kiosk with service window,
// brass grille bars, projecting counter ledge, and illuminated marquee sign.
func carnBuildTicketBooth(bs *carnBuilderSet, cx, cz, w, d, h float64, rng *carnRNG) {
	_ = rng
	baseH := 0.14
	bodyW := w * 0.80
	bodyD := d * 0.78
	counterY := h * 0.34
	eaveY := h * 0.68
	peakY := h * 0.94

	// Stepped timber platform base
	bs.darkTimber.AddBox([3]float64{cx, baseH * 0.5, cz}, [3]float64{w * 0.98, baseH, d * 0.96}, 0, 0, 0)

	// Lower solid booth cabinet (wainscoting)
	lowerH := counterY - baseH
	bs.paintedWood.AddBox([3]float64{cx, baseH + lowerH*0.5, cz}, [3]float64{bodyW, lowerH, bodyD}, 0, 0, 0)

	// Vertical striped wainscot trim slats on front and sides
	slatCount := 7
	for i := 0; i < slatCount; i++ {
		frac := -0.42 + 0.84*float64(i)/float64(slatCount-1)
		matB := &bs.canvasSecondary
		if i%2 == 1 {
			matB = &bs.canvasPrimary
		}
		matB.AddBox([3]float64{cx + bodyW*frac, baseH + lowerH*0.5, cz + bodyD*0.5 + 0.015}, [3]float64{bodyW * 0.10, lowerH * 0.86, 0.03}, 0, 0, 0)
	}

	// Projecting wooden ticket counter ledge
	bs.darkTimber.AddBox([3]float64{cx, counterY + 0.03, cz + bodyD*0.10}, [3]float64{bodyW * 1.16, 0.07, bodyD * 1.18}, 0, 0, 0)
	bs.brass.AddBox([3]float64{cx, counterY + 0.075, cz + bodyD*0.58}, [3]float64{bodyW * 0.58, 0.025, 0.16}, 0, 0, 0)

	// Corner timber posts from counter up to roof eave
	winH := eaveY - counterY
	postR := 0.075
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := cx + sx*(bodyW*0.46)
			pz := cz + sz*(bodyD*0.46)
			bs.paintedWood.AddBox([3]float64{px, counterY + winH*0.5, pz}, [3]float64{postR * 2, winH, postR * 2}, 0, 0, 0)
			bs.brass.AddBox([3]float64{px, counterY + 0.08, pz}, [3]float64{postR * 2.25, 0.06, postR * 2.25}, 0, 0, 0)
		}
	}

	// Back wall & side upper window frames
	bs.paintedWood.AddBox([3]float64{cx, counterY + winH*0.5, cz - bodyD*0.47}, [3]float64{bodyW * 0.94, winH, 0.09}, 0, 0, 0)
	bs.glass.AddBox([3]float64{cx, counterY + winH*0.52, cz + bodyD*0.44}, [3]float64{bodyW * 0.78, winH * 0.80, 0.03}, 0, 0, 0)
	bs.glass.AddBox([3]float64{cx - bodyW*0.45, counterY + winH*0.52, cz}, [3]float64{0.03, winH * 0.80, bodyD * 0.76}, 0, 0, 0)
	bs.glass.AddBox([3]float64{cx + bodyW*0.45, counterY + winH*0.52, cz}, [3]float64{0.03, winH * 0.80, bodyD * 0.76}, 0, 0, 0)

	// Brass ticket window grille bars + speaking slot arch
	for i := -2; i <= 2; i++ {
		gx := cx + float64(i)*bodyW*0.14
		bs.brass.AddCylinderBetween([3]float64{gx, counterY + 0.16, cz + bodyD*0.47}, [3]float64{gx, eaveY - 0.10, cz + bodyD*0.47}, 0.014, 0.014, 6, true, true)
	}
	bs.brass.AddTorus([3]float64{cx, counterY + 0.34, cz + bodyD*0.48}, 0.14, 0.018, 16, 5, math.Pi*0.5, 0, 0)

	// Illuminated marquee header sign board above the window
	signW := bodyW * 1.18
	signH := h * 0.12
	signY := eaveY + signH*0.35
	bs.paintedWood.AddBox([3]float64{cx, signY, cz + bodyD*0.54}, [3]float64{signW, signH, 0.12}, 0, 0, 0)
	bs.neonGlow.AddBox([3]float64{cx, signY, cz + bodyD*0.605}, [3]float64{signW * 0.84, signH * 0.62, 0.03}, 0, 0, 0)
	// Perimeter marquee bulbs on sign board
	for i := 0; i < 7; i++ {
		bx := cx - signW*0.46 + signW*0.92*float64(i)/6.0
		bs.bulbGlow.AddSphere([3]float64{bx, signY + signH*0.46, cz + bodyD*0.61}, 0.036, 0.036, 0.036, 4, 6)
		bs.bulbGlow.AddSphere([3]float64{bx, signY - signH*0.46, cz + bodyD*0.61}, 0.036, 0.036, 0.036, 4, 6)
	}

	// Striped pagoda/pavilion canopy roof & brass finial
	roofR := math.Max(w, d) * 0.60
	carnAddStripedConicalCanopy(bs, cx, cz, eaveY+0.08, peakY, roofR, 12)
	bs.brass.AddCylinderBetween([3]float64{cx, peakY - 0.04, cz}, [3]float64{cx, h, cz}, 0.045, 0.012, 8, true, true)
	bs.bulbGlow.AddSphere([3]float64{cx, h, cz}, 0.055, 0.055, 0.055, 5, 8)
}

// carnBuildGameTent builds a striped carnival midway game tent with wooden counter,
// stacked tin-can pyramid, ring-toss pegs & rings, and hanging plush prizes.
func carnBuildGameTent(bs *carnBuilderSet, cx, cz, w, d, h float64, rng *carnRNG) {
	halfW := w * 0.48
	halfD := d * 0.46
	counterH := h * 0.30
	eaveY := h * 0.72
	ridgeY := h * 0.96

	// Ground floor platform
	bs.darkTimber.AddBox([3]float64{cx, 0.05, cz}, [3]float64{w * 0.98, 0.10, d * 0.96}, 0, 0, 0)

	// Four corner tent poles
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := cx + sx*halfW
			pz := cz + sz*halfD
			bs.darkTimber.AddCylinderBetween([3]float64{px, 0.10, pz}, [3]float64{px, eaveY, pz}, 0.055, 0.048, 8, true, true)
			bs.brass.AddSphere([3]float64{px, eaveY + 0.04, pz}, 0.06, 0.06, 0.06, 5, 8)
		}
	}

	// Striped back and side canvas curtains
	backStripes := 8
	for i := 0; i < backStripes; i++ {
		matB := &bs.canvasPrimary
		if i%2 == 1 {
			matB = &bs.canvasSecondary
		}
		sw := (halfW * 2.0) / float64(backStripes)
		sx := cx - halfW + (float64(i)+0.5)*sw
		matB.AddBox([3]float64{sx, 0.10 + (eaveY-0.10)*0.5, cz - halfD}, [3]float64{sw * 0.99, eaveY - 0.10, 0.04}, 0, 0, 0)
	}
	sideStripes := 5
	for _, side := range []float64{-1, 1} {
		for i := 0; i < sideStripes; i++ {
			matB := &bs.canvasPrimary
			if i%2 == 1 {
				matB = &bs.canvasSecondary
			}
			sd := (halfD * 2.0) / float64(sideStripes)
			sz := cz - halfD + (float64(i)+0.5)*sd
			matB.AddBox([3]float64{cx + side*halfW, 0.10 + (eaveY-0.10)*0.5, sz}, [3]float64{0.04, eaveY - 0.10, sd * 0.99}, 0, 0, 0)
		}
	}

	// Front game counter with striped apron skirt & shelf
	bs.paintedWood.AddBox([3]float64{cx, 0.10 + (counterH-0.10)*0.5, cz + halfD*0.74}, [3]float64{w * 0.94, counterH - 0.10, d * 0.24}, 0, 0, 0)
	bs.darkTimber.AddBox([3]float64{cx, counterH + 0.03, cz + halfD*0.76}, [3]float64{w * 0.98, 0.06, d * 0.30}, 0, 0, 0)
	// Back prize shelf
	shelfY := counterH + 0.22
	bs.darkTimber.AddBox([3]float64{cx, shelfY, cz - halfD*0.64}, [3]float64{w * 0.86, 0.06, d * 0.28}, 0, 0, 0)
	bs.darkTimber.AddBox([3]float64{cx - w*0.36, 0.10 + (shelfY-0.10)*0.5, cz - halfD*0.64}, [3]float64{0.08, shelfY - 0.10, d * 0.24}, 0, 0, 0)
	bs.darkTimber.AddBox([3]float64{cx + w*0.36, 0.10 + (shelfY-0.10)*0.5, cz - halfD*0.64}, [3]float64{0.08, shelfY - 0.10, d * 0.24}, 0, 0, 0)

	// Stacked tin-can pyramid on left side of back shelf
	canR := 0.062
	canH := 0.16
	baseCanX := cx - w*0.22
	baseCanZ := cz - halfD*0.60
	for row := 0; row < 3; row++ {
		count := 3 - row
		for c := 0; c < count; c++ {
			ox := (float64(c) - float64(count-1)*0.5) * (canR * 2.25)
			cy0 := shelfY + 0.03 + float64(row)*canH
			canMat := &bs.steel
			if (row+c)%2 == 1 {
				canMat = &bs.accentPrimary
			}
			canMat.AddCylinderBetween([3]float64{baseCanX + ox, cy0, baseCanZ}, [3]float64{baseCanX + ox, cy0 + canH, baseCanZ}, canR, canR, 10, true, true)
		}
	}

	// Ring-toss peg board with colorful toss rings on right side of counter
	boardX := cx + w*0.20
	boardZ := cz + halfD*0.74
	bs.paintedWood.AddBox([3]float64{boardX, counterH + 0.08, boardZ}, [3]float64{0.68, 0.04, 0.36}, 0, 0, 0)
	for r := 0; r < 2; r++ {
		for c := 0; c < 3; c++ {
			px := boardX + (float64(c)-1.0)*0.20
			pz := boardZ + (float64(r)-0.5)*0.16
			bs.brass.AddCylinderBetween([3]float64{px, counterH + 0.10, pz}, [3]float64{px, counterH + 0.30, pz}, 0.018, 0.014, 7, true, true)
			if (r+c)%2 == 0 {
				bs.accentSecondary.AddTorus([3]float64{px, counterH + 0.15, pz}, 0.065, 0.014, 12, 5, 0, 0, 0)
			}
		}
	}
	// Toss balls on front counter left
	for i := 0; i < 3; i++ {
		bs.accentSecondary.AddSphere([3]float64{cx - w*0.28 + float64(i)*0.11, counterH + 0.10, cz + halfD*0.78}, 0.045, 0.045, 0.045, 5, 8)
	}

	// Hanging plush prizes suspended from top front crossbar
	bs.brass.AddCylinderBetween([3]float64{cx - halfW, eaveY - 0.06, cz + halfD*0.65}, [3]float64{cx + halfW, eaveY - 0.06, cz + halfD*0.65}, 0.022, 0.022, 6, true, true)
	prizeCount := 4
	for i := 0; i < prizeCount; i++ {
		px := cx - halfW*0.68 + halfW*1.36*float64(i)/float64(prizeCount-1)
		pz := cz + halfD*0.65
		hangLen := 0.22 + rng.RangeF(0, 0.10)
		py := eaveY - 0.06 - hangLen
		bs.cable.AddCylinderBetween([3]float64{px, eaveY - 0.06, pz}, [3]float64{px, py + 0.12, pz}, 0.008, 0.008, 5, true, true)
		pMat := &bs.accentPrimary
		if i%2 == 1 {
			pMat = &bs.accentSecondary
		}
		// Stylized plush bear silhouette (torso, head, ears, limbs)
		pMat.AddSphere([3]float64{px, py - 0.05, pz}, 0.10, 0.12, 0.09, 6, 8)
		pMat.AddSphere([3]float64{px, py + 0.10, pz}, 0.08, 0.08, 0.08, 6, 8)
		pMat.AddSphere([3]float64{px - 0.06, py + 0.17, pz}, 0.03, 0.03, 0.025, 4, 6)
		pMat.AddSphere([3]float64{px + 0.06, py + 0.17, pz}, 0.03, 0.03, 0.025, 4, 6)
		pMat.AddSphere([3]float64{px - 0.09, py - 0.15, pz}, 0.04, 0.05, 0.04, 4, 6)
		pMat.AddSphere([3]float64{px + 0.09, py - 0.15, pz}, 0.04, 0.05, 0.04, 4, 6)
	}

	// Striped pitched roof canopy with scalloped front awning
	roofStripes := 10
	overX := halfW + 0.18
	overZ := halfD + 0.20
	for i := 0; i < roofStripes; i++ {
		matB := &bs.canvasPrimary
		if i%2 == 1 {
			matB = &bs.canvasSecondary
		}
		x0 := cx - overX + (2*overX)*float64(i)/float64(roofStripes)
		x1 := cx - overX + (2*overX)*float64(i+1)/float64(roofStripes)
		// Front roof slope (+Z)
		f00 := [3]float64{x0, eaveY, cz + overZ}
		f01 := [3]float64{x1, eaveY, cz + overZ}
		f10 := [3]float64{x0, ridgeY, cz}
		f11 := [3]float64{x1, ridgeY, cz}
		matB.AddQuad(f00, f01, f11, f10, 1.0, 1.4)
		// Back roof slope (-Z)
		b00 := [3]float64{x1, eaveY, cz - overZ}
		b01 := [3]float64{x0, eaveY, cz - overZ}
		matB.AddQuad(b00, b01, f10, f11, 1.0, 1.4)
		// Front scalloped valance tab
		xm := 0.5 * (x0 + x1)
		matB.AddTri(f00, [3]float64{xm, eaveY - 0.22, cz + overZ}, f01, [2]float64{0, 1}, [2]float64{0.5, 0}, [2]float64{1, 1})
	}
	// Gable end triangles
	for _, sx := range []float64{-1, 1} {
		gx := cx + sx*overX
		if sx > 0 {
			bs.canvasSecondary.AddTri([3]float64{gx, eaveY, cz + overZ}, [3]float64{gx, eaveY, cz - overZ}, [3]float64{gx, ridgeY, cz}, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 1})
		} else {
			bs.canvasSecondary.AddTri([3]float64{gx, eaveY, cz - overZ}, [3]float64{gx, eaveY, cz + overZ}, [3]float64{gx, ridgeY, cz}, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 1})
		}
	}
	// Glowing marquee bulbs along front eave
	for i := 0; i < 9; i++ {
		bx := cx - halfW*0.92 + halfW*1.84*float64(i)/8.0
		bs.bulbGlow.AddSphere([3]float64{bx, eaveY - 0.04, cz + overZ + 0.04}, 0.042, 0.042, 0.042, 4, 6)
	}
}

// carnBuildPrizeWheel builds a tall standing segmented carnival prize spin-wheel on a
// pedestal with brass divider pins, top pointer flapper, and marquee crown bulbs.
func carnBuildPrizeWheel(bs *carnBuilderSet, cx, cz, w, d, h float64, rng *carnRNG) {
	wheelR := math.Min(w*0.44, h*0.31)
	wheelCenterY := h - wheelR - 0.16
	baseW := w * 0.72
	baseD := d * 0.86

	// Heavy stepped pedestal base
	bs.darkTimber.AddBox([3]float64{cx, 0.07, cz}, [3]float64{baseW, 0.14, baseD}, 0, 0, 0)
	bs.paintedWood.AddBox([3]float64{cx, 0.18, cz}, [3]float64{baseW * 0.80, 0.10, baseD * 0.78}, 0, 0, 0)
	bs.brass.AddBox([3]float64{cx, 0.24, cz}, [3]float64{baseW * 0.64, 0.03, baseD * 0.62}, 0, 0, 0)

	// Upright support column with side A-frame struts
	colZ := cz - 0.10
	bs.paintedWood.AddBox([3]float64{cx, 0.24 + (wheelCenterY-0.24)*0.5, colZ}, [3]float64{0.18, wheelCenterY - 0.24, 0.16}, 0, 0, 0)
	bs.steel.AddCylinderBetween([3]float64{cx - baseW*0.32, 0.20, cz + baseD*0.12}, [3]float64{cx - 0.07, wheelCenterY * 0.55, colZ}, 0.032, 0.026, 6, true, true)
	bs.steel.AddCylinderBetween([3]float64{cx + baseW*0.32, 0.20, cz + baseD*0.12}, [3]float64{cx + 0.07, wheelCenterY * 0.55, colZ}, 0.032, 0.026, 6, true, true)
	bs.steel.AddCylinderBetween([3]float64{cx, 0.20, cz - baseD*0.34}, [3]float64{cx, wheelCenterY * 0.68, colZ - 0.04}, 0.035, 0.028, 6, true, true)

	// Axle shaft
	wheelZ := cz + 0.08
	bs.steel.AddCylinderBetween([3]float64{cx, wheelCenterY, colZ - 0.08}, [3]float64{cx, wheelCenterY, wheelZ + 0.12}, 0.05, 0.05, 10, true, true)

	// Segmented wheel wedges (12 alternating carnival colors)
	wedges := 12
	thick := 0.09
	frontZ := wheelZ + thick*0.5
	backZ := wheelZ - thick*0.5
	spinOff := rng.RangeF(0, 2.0*math.Pi/float64(wedges))

	for i := 0; i < wedges; i++ {
		var wMat *carnMeshBuilder
		switch i % 4 {
		case 0:
			wMat = &bs.canvasPrimary
		case 1:
			wMat = &bs.canvasSecondary
		case 2:
			wMat = &bs.accentPrimary
		default:
			wMat = &bs.accentSecondary
		}
		a0 := spinOff + 2.0*math.Pi*float64(i)/float64(wedges)
		a1 := spinOff + 2.0*math.Pi*float64(i+1)/float64(wedges)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		cf := [3]float64{cx, wheelCenterY, frontZ}
		cb := [3]float64{cx, wheelCenterY, backZ}
		p0f := [3]float64{cx + wheelR*c0, wheelCenterY + wheelR*s0, frontZ}
		p1f := [3]float64{cx + wheelR*c1, wheelCenterY + wheelR*s1, frontZ}
		p0b := [3]float64{cx + wheelR*c0, wheelCenterY + wheelR*s0, backZ}
		p1b := [3]float64{cx + wheelR*c1, wheelCenterY + wheelR*s1, backZ}

		// Front wedge face (+Z)
		wMat.AddTri(cf, p0f, p1f, [2]float64{0.5, 0.5}, [2]float64{0, 1}, [2]float64{1, 1})
		// Back wedge face (-Z)
		wMat.AddTri(cb, p1b, p0b, [2]float64{0.5, 0.5}, [2]float64{1, 1}, [2]float64{0, 1})
		// Rim edge
		wMat.AddQuad(p0b, p1b, p1f, p0f, 0.3, thick)

		// Brass divider peg near outer rim on front face
		pegR := wheelR * 0.90
		px := cx + pegR*c0
		py := wheelCenterY + pegR*s0
		bs.brass.AddCylinderBetween([3]float64{px, py, frontZ}, [3]float64{px, py, frontZ + 0.085}, 0.015, 0.012, 6, true, true)
		bs.brass.AddSphere([3]float64{px, py, frontZ + 0.09}, 0.018, 0.018, 0.018, 4, 6)
	}

	// Outer brass bezel & center hub medallion
	bs.brass.AddTorus([3]float64{cx, wheelCenterY, wheelZ}, wheelR+0.02, 0.045, 32, 6, math.Pi*0.5, 0, 0)
	bs.brass.AddCylinderBetween([3]float64{cx, wheelCenterY, frontZ}, [3]float64{cx, wheelCenterY, frontZ + 0.08}, 0.14, 0.11, 12, true, true)
	bs.neonGlow.AddSphere([3]float64{cx, wheelCenterY, frontZ + 0.085}, 0.08, 0.08, 0.04, 5, 10)

	// Top bracket, pointer flapper, and marquee crown bulbs
	topY := wheelCenterY + wheelR + 0.12
	bs.paintedWood.AddBox([3]float64{cx, topY, colZ + 0.10}, [3]float64{0.56, 0.12, 0.28}, 0, 0, 0)
	// Leather/rubber pointer flapper hanging down into the pegs
	bs.cable.AddBox([3]float64{cx, topY - 0.13, frontZ + 0.055}, [3]float64{0.05, 0.22, 0.025}, 0, 0, 0)
	bs.brass.AddSphere([3]float64{cx, topY - 0.03, frontZ + 0.07}, 0.028, 0.028, 0.028, 4, 6)
	for i := -2; i <= 2; i++ {
		bs.bulbGlow.AddSphere([3]float64{cx + float64(i)*0.11, topY + 0.08, wheelZ + 0.04}, 0.036, 0.036, 0.036, 4, 6)
	}
}

// carnBuildPopcornCart builds a vintage wheeled brass-and-glass popcorn wagon with
// spoked wagon wheels, display glass case, golden popcorn mound, and scalloped striped canopy.
func carnBuildPopcornCart(bs *carnBuilderSet, cx, cz, w, d, h float64, rng *carnRNG) {
	_ = rng
	wheelR := h * 0.17
	chassisY := wheelR + 0.06
	cabW := w * 0.64
	cabD := d * 0.74
	cabH := h * 0.25
	caseH := h * 0.30
	caseBot := chassisY + cabH
	caseTop := caseBot + caseH
	roofPeakY := h * 0.96

	// Two large spoked wagon wheels on the left side (-X)
	wheelX := cx - cabW*0.26
	for _, zSign := range []float64{-1, 1} {
		wz := cz + zSign*(cabD*0.56)
		bs.cable.AddTorus([3]float64{wheelX, wheelR, wz}, wheelR-0.02, 0.024, 24, 6, math.Pi*0.5, 0, 0)
		bs.brass.AddTorus([3]float64{wheelX, wheelR, wz}, wheelR-0.045, 0.022, 24, 6, math.Pi*0.5, 0, 0)
		bs.brass.AddCylinderBetween([3]float64{wheelX, wheelR, wz - 0.04}, [3]float64{wheelX, wheelR, wz + 0.04}, 0.055, 0.055, 10, true, true)
		for sp := 0; sp < 8; sp++ {
			a := 2.0 * math.Pi * float64(sp) / 8.0
			bs.brass.AddCylinderBetween(
				[3]float64{wheelX, wheelR, wz},
				[3]float64{wheelX + (wheelR-0.05)*math.Cos(a), wheelR + (wheelR-0.05)*math.Sin(a), wz},
				0.014, 0.012, 5, true, true,
			)
		}
	}
	// Axle connecting wheels
	bs.steel.AddCylinderBetween([3]float64{wheelX, wheelR, cz - cabD*0.60}, [3]float64{wheelX, wheelR, cz + cabD*0.60}, 0.026, 0.026, 8, true, true)

	// Support legs & small caster wheels on the right side (+X)
	legX := cx + cabW*0.36
	for _, zSign := range []float64{-1, 1} {
		lz := cz + zSign*(cabD*0.38)
		bs.steel.AddCylinderBetween([3]float64{legX, 0.09, lz}, [3]float64{legX, chassisY, lz}, 0.024, 0.024, 6, true, true)
		bs.cable.AddTorus([3]float64{legX, 0.055, lz}, 0.042, 0.015, 12, 5, math.Pi*0.5, 0, 0)
	}

	// Lower painted wood wagon cabinet + brass corner trim
	bs.paintedWood.AddBox([3]float64{cx, chassisY + cabH*0.5, cz}, [3]float64{cabW, cabH, cabD}, 0, 0, 0)
	bs.brass.AddBox([3]float64{cx, chassisY + 0.02, cz}, [3]float64{cabW * 1.04, 0.04, cabD * 1.04}, 0, 0, 0)
	bs.brass.AddBox([3]float64{cx, caseBot, cz}, [3]float64{cabW * 1.06, 0.05, cabD * 1.06}, 0, 0, 0)
	// Decorative side panel accent
	bs.accentSecondary.AddBox([3]float64{cx, chassisY + cabH*0.5, cz + cabD*0.51}, [3]float64{cabW * 0.74, cabH * 0.56, 0.025}, 0, 0, 0)
	bs.accentSecondary.AddBox([3]float64{cx, chassisY + cabH*0.5, cz - cabD*0.51}, [3]float64{cabW * 0.74, cabH * 0.56, 0.025}, 0, 0, 0)

	// Push handle on +X side
	handleX := cx + cabW*0.5 + 0.24
	for _, zSign := range []float64{-1, 1} {
		hz := cz + zSign*(cabD*0.34)
		bs.steel.AddCylinderBetween([3]float64{cx + cabW*0.5, caseBot - 0.05, hz}, [3]float64{handleX, caseBot + 0.06, hz}, 0.018, 0.018, 6, true, true)
	}
	bs.darkTimber.AddCylinderBetween([3]float64{handleX, caseBot + 0.06, cz - cabD*0.38}, [3]float64{handleX, caseBot + 0.06, cz + cabD*0.38}, 0.025, 0.025, 8, true, true)

	// Upper brass-framed glass popcorn display case
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := cx + sx*(cabW*0.48)
			pz := cz + sz*(cabD*0.48)
			bs.brass.AddCylinderBetween([3]float64{px, caseBot, pz}, [3]float64{px, caseTop + 0.22, pz}, 0.026, 0.026, 8, true, true)
		}
	}
	// Glass panes
	bs.glass.AddBox([3]float64{cx, caseBot + caseH*0.5, cz + cabD*0.47}, [3]float64{cabW * 0.90, caseH * 0.92, 0.02}, 0, 0, 0)
	bs.glass.AddBox([3]float64{cx, caseBot + caseH*0.5, cz - cabD*0.47}, [3]float64{cabW * 0.90, caseH * 0.92, 0.02}, 0, 0, 0)
	bs.glass.AddBox([3]float64{cx - cabW*0.47, caseBot + caseH*0.5, cz}, [3]float64{0.02, caseH * 0.92, cabD * 0.90}, 0, 0, 0)
	bs.glass.AddBox([3]float64{cx + cabW*0.47, caseBot + caseH*0.5, cz}, [3]float64{0.02, caseH * 0.92, cabD * 0.90}, 0, 0, 0)
	bs.brass.AddBox([3]float64{cx, caseTop, cz}, [3]float64{cabW * 1.04, 0.05, cabD * 1.04}, 0, 0, 0)

	// Golden popcorn mound + hanging brass kettle + warm interior lamp
	bs.accentSecondary.AddSphere([3]float64{cx, caseBot + 0.14, cz}, cabW*0.36, 0.16, cabD*0.34, 6, 10)
	bs.brass.AddCylinderBetween([3]float64{cx, caseTop - 0.22, cz}, [3]float64{cx, caseTop - 0.08, cz}, 0.14, 0.11, 10, true, true)
	bs.neonGlow.AddSphere([3]float64{cx, caseTop - 0.06, cz}, 0.06, 0.05, 0.06, 5, 8)

	// Striped scalloped canopy roof over the popcorn cart
	eaveY := caseTop + 0.22
	roofW := cabW * 1.38
	roofD := cabD * 1.36
	stripes := 8
	for i := 0; i < stripes; i++ {
		matB := &bs.canvasPrimary
		if i%2 == 1 {
			matB = &bs.canvasSecondary
		}
		x0 := cx - roofW*0.5 + roofW*float64(i)/float64(stripes)
		x1 := cx - roofW*0.5 + roofW*float64(i+1)/float64(stripes)
		xm := 0.5 * (x0 + x1)
		// Front & back pitched slopes
		matB.addSheetQuad(
			[3]float64{x0, eaveY, cz + roofD*0.5},
			[3]float64{x1, eaveY, cz + roofD*0.5},
			[3]float64{x1, roofPeakY, cz},
			[3]float64{x0, roofPeakY, cz},
			1.0, 0.9,
		)
		matB.addSheetQuad(
			[3]float64{x1, eaveY, cz - roofD*0.5},
			[3]float64{x0, eaveY, cz - roofD*0.5},
			[3]float64{x0, roofPeakY, cz},
			[3]float64{x1, roofPeakY, cz},
			1.0, 0.9,
		)
		// Scalloped front & back valence
		matB.addSheetTri([3]float64{x0, eaveY, cz + roofD*0.5}, [3]float64{xm, eaveY - 0.14, cz + roofD*0.5}, [3]float64{x1, eaveY, cz + roofD*0.5}, [2]float64{0, 1}, [2]float64{0.5, 0}, [2]float64{1, 1})
		matB.addSheetTri([3]float64{x1, eaveY, cz - roofD*0.5}, [3]float64{xm, eaveY - 0.14, cz - roofD*0.5}, [3]float64{x0, eaveY, cz - roofD*0.5}, [2]float64{0, 1}, [2]float64{0.5, 0}, [2]float64{1, 1})
	}
	// Brass finials at ridge ends
	bs.brass.AddSphere([3]float64{cx - roofW*0.5, roofPeakY + 0.03, cz}, 0.045, 0.045, 0.045, 5, 8)
	bs.brass.AddSphere([3]float64{cx + roofW*0.5, roofPeakY + 0.03, cz}, 0.045, 0.045, 0.045, 5, 8)
	bs.bulbGlow.AddSphere([3]float64{cx, roofPeakY + 0.06, cz}, 0.05, 0.05, 0.05, 5, 8)
}

// carnAddCatenaryFestoon spans a sagging catenary cable between p0 and p1 with evenly
// spaced glowing festoon bulbs and triangular carnival pennant flags.
func carnAddCatenaryFestoon(bs *carnBuilderSet, p0, p1 [3]float64, sag float64, bulbs int, withPennants bool) {
	if bulbs < 3 {
		bulbs = 3
	}
	segs := bulbs * 2
	pts := make([][3]float64, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		// Parabolic catenary approximation
		drop := 4.0 * sag * t * (1.0 - t)
		pts[i] = [3]float64{
			p0[0]*(1-t) + p1[0]*t,
			p0[1]*(1-t) + p1[1]*t - drop,
			p0[2]*(1-t) + p1[2]*t,
		}
	}
	for i := 0; i < segs; i++ {
		bs.cable.AddCylinderBetween(pts[i], pts[i+1], 0.014, 0.014, 5, false, false)
	}
	for i := 1; i <= bulbs; i++ {
		idx := i * 2
		if idx >= segs {
			idx = segs - 1
		}
		p := pts[idx]
		// Hanging lamp socket & glowing bulb
		bs.cable.AddCylinderBetween(p, [3]float64{p[0], p[1] - 0.07, p[2]}, 0.016, 0.014, 5, true, true)
		bs.bulbGlow.AddSphere([3]float64{p[0], p[1] - 0.115, p[2]}, 0.044, 0.052, 0.044, 5, 8)

		if withPennants && idx > 0 {
			prev := pts[idx-1]
			mid := [3]float64{0.5 * (prev[0] + p[0]), 0.5*(prev[1]+p[1]) - 0.18, 0.5 * (prev[2] + p[2])}
			flagMat := &bs.canvasPrimary
			switch i % 3 {
			case 1:
				flagMat = &bs.accentSecondary
			case 2:
				flagMat = &bs.accentPrimary
			}
			flagMat.AddTri(prev, mid, p, [2]float64{0, 1}, [2]float64{0.5, 0}, [2]float64{1, 1})
			flagMat.AddTri(p, mid, prev, [2]float64{1, 1}, [2]float64{0.5, 0}, [2]float64{0, 1})
		}
	}
}

// carnBuildStringLights builds wooden festival poles with weighted bases, brass finials,
// sagging catenary cables, glowing festoon bulbs, and carnival pennant bunting.
func carnBuildStringLights(bs *carnBuilderSet, cx, cz, w, d, h float64, rng *carnRNG) {
	_ = rng
	halfW := w * 0.46
	halfD := d * 0.42
	poleTop := h * 0.94

	poles := [4][2]float64{
		{cx - halfW, cz - halfD},
		{cx + halfW, cz - halfD},
		{cx + halfW, cz + halfD},
		{cx - halfW, cz + halfD},
	}

	for _, pos := range poles {
		px, pz := pos[0], pos[1]
		// Weighted timber planter/anchor base
		bs.paintedWood.AddBox([3]float64{px, 0.18, pz}, [3]float64{0.44, 0.36, 0.44}, 0, 0, 0)
		bs.brass.AddBox([3]float64{px, 0.37, pz}, [3]float64{0.48, 0.04, 0.48}, 0, 0, 0)
		// Tapered wooden festival pole
		bs.darkTimber.AddCylinderBetween([3]float64{px, 0.36, pz}, [3]float64{px, poleTop, pz}, 0.068, 0.048, 10, true, true)
		// Decorative painted collar & brass finial
		bs.brass.AddTorus([3]float64{px, poleTop - 0.16, pz}, 0.062, 0.018, 12, 5, 0, 0, 0)
		bs.brass.AddCylinderBetween([3]float64{px, poleTop, pz}, [3]float64{px, h, pz}, 0.055, 0.015, 8, true, true)
		bs.bulbGlow.AddSphere([3]float64{px, h, pz}, 0.055, 0.055, 0.055, 5, 8)
	}

	hookY := poleTop - 0.14
	// Perimeter catenary festoon cables + criss-cross overhead diagonal spans
	carnAddCatenaryFestoon(bs, [3]float64{poles[0][0], hookY, poles[0][1]}, [3]float64{poles[1][0], hookY, poles[1][1]}, 0.58, 9, true)
	carnAddCatenaryFestoon(bs, [3]float64{poles[3][0], hookY, poles[3][1]}, [3]float64{poles[2][0], hookY, poles[2][1]}, 0.58, 9, true)
	carnAddCatenaryFestoon(bs, [3]float64{poles[0][0], hookY, poles[0][1]}, [3]float64{poles[3][0], hookY, poles[3][1]}, 0.34, 5, false)
	carnAddCatenaryFestoon(bs, [3]float64{poles[1][0], hookY, poles[1][1]}, [3]float64{poles[2][0], hookY, poles[2][1]}, 0.34, 5, false)
	// Overhead X-crossing festoon
	carnAddCatenaryFestoon(bs, [3]float64{poles[0][0], hookY, poles[0][1]}, [3]float64{poles[2][0], hookY, poles[2][1]}, 0.72, 11, false)
	carnAddCatenaryFestoon(bs, [3]float64{poles[1][0], hookY, poles[1][1]}, [3]float64{poles[3][0], hookY, poles[3][1]}, 0.72, 11, false)
}

// carnBuildFairgroundPlaza builds a curated carnival plaza vignette combining a central
// carousel, ticket booth, game tent, popcorn cart, prize wheel, and perimeter string lights.
func carnBuildFairgroundPlaza(bs *carnBuilderSet, w, d, h float64, rng *carnRNG) {
	// Grounded fairground boardwalk & central plaza apron
	plazaH := 0.12
	bs.darkTimber.AddBox([3]float64{0, plazaH * 0.5, 0}, [3]float64{w * 0.98, plazaH, d * 0.96}, 0, 0, 0)
	// Decorative perimeter trim & boardwalk stripes
	bs.paintedWood.AddBox([3]float64{0, plazaH + 0.015, d * 0.47}, [3]float64{w * 0.96, 0.03, 0.22}, 0, 0, 0)
	bs.paintedWood.AddBox([3]float64{0, plazaH + 0.015, -d * 0.47}, [3]float64{w * 0.96, 0.03, 0.22}, 0, 0, 0)

	// Hero carousel placed rear-center
	carnBuildCarousel(bs, -0.40, -1.60, 5.40, 5.40, h*0.96, rng)

	// Striped ticket booth near front-left entrance
	carnBuildTicketBooth(bs, -4.35, 3.10, 2.00, 1.85, 3.05, rng)

	// Midway game tent on right flank
	carnBuildGameTent(bs, 4.15, -0.55, 3.30, 2.30, 3.15, rng)

	// Vintage popcorn cart in front-right promenade
	carnBuildPopcornCart(bs, 3.35, 3.25, 1.50, 0.94, 2.20, rng)

	// Prize wheel near center-left midway
	carnBuildPrizeWheel(bs, -4.60, -0.60, 1.40, 0.92, 2.25, rng)

	// Perimeter festival string lights arching across the plaza
	poleY := 3.55
	plazaPoles := [4][2]float64{
		{-w * 0.45, -d * 0.44},
		{w * 0.45, -d * 0.44},
		{w * 0.45, d * 0.44},
		{-w * 0.45, d * 0.44},
	}
	for _, pos := range plazaPoles {
		px, pz := pos[0], pos[1]
		bs.paintedWood.AddBox([3]float64{px, plazaH + 0.16, pz}, [3]float64{0.42, 0.32, 0.42}, 0, 0, 0)
		bs.darkTimber.AddCylinderBetween([3]float64{px, plazaH + 0.32, pz}, [3]float64{px, poleY, pz}, 0.068, 0.05, 8, true, true)
		bs.brass.AddSphere([3]float64{px, poleY + 0.05, pz}, 0.065, 0.065, 0.065, 5, 8)
		bs.bulbGlow.AddSphere([3]float64{px, poleY + 0.13, pz}, 0.055, 0.055, 0.055, 5, 8)
	}
	hookY := poleY - 0.12
	carnAddCatenaryFestoon(bs, [3]float64{plazaPoles[3][0], hookY, plazaPoles[3][1]}, [3]float64{plazaPoles[2][0], hookY, plazaPoles[2][1]}, 0.72, 13, true)
	carnAddCatenaryFestoon(bs, [3]float64{plazaPoles[0][0], hookY, plazaPoles[0][1]}, [3]float64{plazaPoles[3][0], hookY, plazaPoles[3][1]}, 0.62, 11, true)
	carnAddCatenaryFestoon(bs, [3]float64{plazaPoles[1][0], hookY, plazaPoles[1][1]}, [3]float64{plazaPoles[2][0], hookY, plazaPoles[2][1]}, 0.62, 11, true)
}

// BuildCarnival generates a procedural carnival or fairground prop aligned flush to y = 0
// with clean UVs, outward unit normals, tangents, and distinct PBR materials.
func BuildCarnival(opts CarnivalOptions) (*sceneclothedit1.Scene, CarnivalReport, error) {
	norm, err := carnResolveOptions(opts)
	if err != nil {
		return nil, CarnivalReport{}, err
	}

	rng := carnNewRNG(norm.seed)
	var bs carnBuilderSet

	switch norm.preset {
	case CarnivalTypeCarousel:
		carnBuildCarousel(&bs, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CarnivalTypeFerrisWheel:
		carnBuildFerrisWheel(&bs, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CarnivalTypeTicketBooth:
		carnBuildTicketBooth(&bs, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CarnivalTypeGameTent:
		carnBuildGameTent(&bs, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CarnivalTypePrizeWheel:
		carnBuildPrizeWheel(&bs, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CarnivalTypePopcornCart:
		carnBuildPopcornCart(&bs, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CarnivalTypeStringLights:
		carnBuildStringLights(&bs, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CarnivalTypeFairgroundPlaza:
		carnBuildFairgroundPlaza(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := carnSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range carnAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type carnSlot struct {
		name      string
		builder   *carnMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []carnSlot{
		{
			name:      "canvas_primary",
			builder:   &bs.canvasPrimary,
			color:     pal.canvasPrimary,
			roughness: 0.78,
			metallic:  0.0,
		},
		{
			name:      "canvas_secondary",
			builder:   &bs.canvasSecondary,
			color:     pal.canvasSecondary,
			roughness: 0.80,
			metallic:  0.0,
		},
		{
			name:      "painted_wood",
			builder:   &bs.paintedWood,
			color:     pal.paintedWood,
			roughness: 0.48,
			metallic:  0.02,
		},
		{
			name:      "dark_timber",
			builder:   &bs.darkTimber,
			color:     pal.darkTimber,
			roughness: 0.62,
			metallic:  0.02,
		},
		{
			name:      "polished_brass",
			builder:   &bs.brass,
			color:     pal.brass,
			roughness: 0.24,
			metallic:  0.90,
		},
		{
			name:      "painted_steel",
			builder:   &bs.steel,
			color:     pal.steel,
			roughness: 0.36,
			metallic:  0.78,
		},
		{
			name:      "clear_glass",
			builder:   &bs.glass,
			color:     pal.glass,
			roughness: 0.08,
			metallic:  0.12,
		},
		{
			name:      "accent_paint",
			builder:   &bs.accentPrimary,
			color:     pal.accentPrimary,
			roughness: 0.38,
			metallic:  0.06,
		},
		{
			name:      "accent_secondary",
			builder:   &bs.accentSecondary,
			color:     pal.accentSecondary,
			roughness: 0.42,
			metallic:  0.08,
		},
		{
			name:      "cable_rubber",
			builder:   &bs.cable,
			color:     pal.cable,
			roughness: 0.72,
			metallic:  0.04,
		},
		{
			name:      "marquee_bulb_glow",
			builder:   &bs.bulbGlow,
			color:     pal.bulbBase,
			roughness: 0.18,
			metallic:  0.0,
			emissive:  pal.bulbEmit,
		},
		{
			name:      "neon_accent_glow",
			builder:   &bs.neonGlow,
			color:     pal.neonBase,
			roughness: 0.22,
			metallic:  0.0,
			emissive:  pal.neonEmit,
		},
	}

	var (
		parts       []scenemodel.Part
		matNames    = make(map[uint32]string)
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
			return nil, CarnivalReport{}, fmt.Errorf("scene: carnival %s %s tangents: %w", norm.preset, sl.name, err)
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
		matNames[nextID] = sl.name
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, CarnivalReport{}, fmt.Errorf("scene: carnival %q produced no geometry", norm.preset)
	}

	nodeName := "carnival_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, CarnivalReport{}, err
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

	sc := &sceneclothedit1.Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}
	report := CarnivalReport{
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
	return sc, report, nil
}

// BuildCarnivalSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated carnival
// or fairground GLB asset under festive dusk/summer/neon/haunted lighting with hero framing.
func BuildCarnivalSceneDoc(glbRelPath string, report CarnivalReport) *sceneformat.SceneDoc {
	_, pal, err := carnResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = carnResolveStyle(DefaultCarnivalStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.4, radius*2.70)

	az := 0.44
	el := 0.22
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.75, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := carnLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(140.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.76)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "carnival_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    carnRoundF32(camX),
			Y:    carnRoundF32(camY),
			PosZ: carnRoundF32(camZ),
			RotX: carnRoundF32(camPitch),
			RotY: carnRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "midway_key",
			Name: "Fairground Key Light",
			X:    carnRoundF32(cx - dist*0.65),
			Y:    carnRoundF32(cy + dist*1.05),
			PosZ: carnRoundF32(cz + dist*0.65),
			RotX: -0.68,
			RotY: -0.56,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "festival_rim",
			Name: "Festival Sky Rim",
			X:    carnRoundF32(cx + dist*0.80),
			Y:    carnRoundF32(cy + dist*0.55),
			PosZ: carnRoundF32(cz - dist*0.80),
			RotX: -0.34,
			RotY: 2.38,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "marquee_glow",
			Name: "Marquee Festoon Accent",
			X:    carnRoundF32(cx + spanX*0.18),
			Y:    carnRoundF32(max(1.20, spanY*0.65)),
			PosZ: carnRoundF32(cz + spanZ*0.30),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     carnRoundF32(max(6.5, radius*3.5)),
			},
		},
		{
			ID:    modelID,
			Name:  "Carnival " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Carnival & Fairground - " + report.Type,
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

// BuildCarnivalSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated carnival or fairground asset.
func BuildCarnivalSceneYAML(glbRelPath string, report CarnivalReport) ([]byte, error) {
	doc := BuildCarnivalSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate carnival scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode carnival scene: %w", err)
	}
	return raw, nil
}

func carnLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(carnClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func carnRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
