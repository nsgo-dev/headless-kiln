package scenevertex

import (
	"fmt"
	"math"
	"strings"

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

// Supported procedural Japanese izakaya, ramen yatai, and night alleyway preset types for BuildIzakaya.
const (
	IzakayaTypeRamenYatai     = "ramen-yatai"
	IzakayaTypeSushiCounter   = "sushi-counter"
	IzakayaTypeNorenArch      = "noren-arch"
	IzakayaTypeLanternCluster = "lantern-cluster"
	IzakayaTypeSakeWall       = "sake-wall"
	IzakayaTypeVendingMachine = "vending-machine"
	IzakayaTypeTatamiBooth    = "tatami-booth"
	IzakayaTypeIzakayaAlley   = "izakaya-alley"
)

// Supported visual and atmospheric styles for BuildIzakaya.
const (
	IzakayaStyleShinjukuNight = "shinjuku-night"
	IzakayaStyleKyotoCedar    = "kyoto-cedar"
	IzakayaStyleNeonAlley     = "neon-alley"
	IzakayaStyleRainyNoir     = "rainy-noir"
)

// Defaults for procedural Japanese izakaya and night alleyway generation.
const (
	DefaultIzakayaType  = IzakayaTypeRamenYatai
	DefaultIzakayaStyle = IzakayaStyleShinjukuNight
	DefaultIzakayaSeed  = int64(1)
)

// IzakayaTypes returns all 8 supported izakaya and night alleyway presets in canonical order.
func IzakayaTypes() []string {
	return []string{
		IzakayaTypeRamenYatai,
		IzakayaTypeSushiCounter,
		IzakayaTypeNorenArch,
		IzakayaTypeLanternCluster,
		IzakayaTypeSakeWall,
		IzakayaTypeVendingMachine,
		IzakayaTypeTatamiBooth,
		IzakayaTypeIzakayaAlley,
	}
}

// IzakayaStyles returns all 4 supported material and lighting styles in canonical order.
func IzakayaStyles() []string {
	return []string{
		IzakayaStyleShinjukuNight,
		IzakayaStyleKyotoCedar,
		IzakayaStyleNeonAlley,
		IzakayaStyleRainyNoir,
	}
}

// IzakayaOptions configures procedural Japanese izakaya, ramen yatai, and night alleyway
// prop generation. Generated assets rest flush on y = 0 with deterministic geometry,
// clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type IzakayaOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// IzakayaReport summarizes a generated procedural izakaya or night alleyway asset.
type IzakayaReport struct {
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

type izkyDims struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func izkyDefaultDims(preset string) (izkyDims, bool) {
	switch preset {
	case IzakayaTypeRamenYatai:
		return izkyDims{Width: 2.60, Depth: 1.75, Height: 2.40}, true
	case IzakayaTypeSushiCounter:
		return izkyDims{Width: 3.20, Depth: 2.10, Height: 1.25}, true
	case IzakayaTypeNorenArch:
		return izkyDims{Width: 3.10, Depth: 1.20, Height: 2.95}, true
	case IzakayaTypeLanternCluster:
		return izkyDims{Width: 3.40, Depth: 0.90, Height: 3.60}, true
	case IzakayaTypeSakeWall:
		return izkyDims{Width: 2.60, Depth: 0.95, Height: 2.35}, true
	case IzakayaTypeVendingMachine:
		return izkyDims{Width: 1.15, Depth: 0.82, Height: 1.92}, true
	case IzakayaTypeTatamiBooth:
		return izkyDims{Width: 2.70, Depth: 2.30, Height: 1.85}, true
	case IzakayaTypeIzakayaAlley:
		return izkyDims{Width: 9.60, Depth: 7.40, Height: 3.90}, true
	default:
		return izkyDims{}, false
	}
}

type izkyPalette struct {
	hinoki       math3d.Vec4
	cedar        math3d.Vec4
	shingle      math3d.Vec4
	noren        math3d.Vec4
	lacquer      math3d.Vec4
	straw        math3d.Vec4
	iron         math3d.Vec4
	vendingSteel math3d.Vec4
	glass        math3d.Vec4
	tatami       math3d.Vec4
	ceramic      math3d.Vec4
	lanternRed   math3d.Vec4
	lanternRedEm math3d.Vec3
	lanternCrm   math3d.Vec4
	lanternCrmEm math3d.Vec3
	neonBase     math3d.Vec4
	neonEmit     math3d.Vec3
	paving       math3d.Vec4
	pavingRough  float32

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

func izkyResolveStyle(style string) (string, izkyPalette, error) {
	s := strings.ToLower(strings.TrimSpace(style))
	if s == "" {
		s = DefaultIzakayaStyle
	}
	switch s {
	case IzakayaStyleShinjukuNight:
		return s, izkyPalette{
			hinoki:       math3d.Vec4{X: 0.78, Y: 0.62, Z: 0.42, W: 1.0},
			cedar:        math3d.Vec4{X: 0.20, Y: 0.13, Z: 0.09, W: 1.0},
			shingle:      math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.22, W: 1.0},
			noren:        math3d.Vec4{X: 0.11, Y: 0.19, Z: 0.36, W: 1.0},
			lacquer:      math3d.Vec4{X: 0.58, Y: 0.09, Z: 0.08, W: 1.0},
			straw:        math3d.Vec4{X: 0.72, Y: 0.60, Z: 0.36, W: 1.0},
			iron:         math3d.Vec4{X: 0.15, Y: 0.16, Z: 0.18, W: 1.0},
			vendingSteel: math3d.Vec4{X: 0.86, Y: 0.88, Z: 0.90, W: 1.0},
			glass:        math3d.Vec4{X: 0.76, Y: 0.88, Z: 0.94, W: 1.0},
			tatami:       math3d.Vec4{X: 0.64, Y: 0.63, Z: 0.38, W: 1.0},
			ceramic:      math3d.Vec4{X: 0.88, Y: 0.85, Z: 0.80, W: 1.0},
			lanternRed:   math3d.Vec4{X: 0.94, Y: 0.22, Z: 0.14, W: 1.0},
			lanternRedEm: math3d.Vec3{X: 2.30, Y: 0.48, Z: 0.22},
			lanternCrm:   math3d.Vec4{X: 0.98, Y: 0.91, Z: 0.76, W: 1.0},
			lanternCrmEm: math3d.Vec3{X: 1.75, Y: 1.25, Z: 0.65},
			neonBase:     math3d.Vec4{X: 0.96, Y: 0.98, Z: 1.00, W: 1.0},
			neonEmit:     math3d.Vec3{X: 1.15, Y: 1.95, Z: 2.40},
			paving:       math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.20, W: 1.0},
			pavingRough:  0.42,
			skyZenith:    "#0c1020",
			skyHorizon:   "#2b1e34",
			skyGround:    "#121218",
			ambientHex:   "#3f4868",
			fogHex:       "#1e1b2c",
			keyHex:       "#ffd2a6",
			rimHex:       "#5898ff",
			pointHex:     "#ff6b38",
			ambInt:       0.28,
			iblInt:       0.36,
			keyInt:       1.45,
			rimInt:       0.85,
			pointInt:     2.60,
			fogDensity:   0.022,
			exposure:     1.08,
		}, nil
	case IzakayaStyleKyotoCedar:
		return s, izkyPalette{
			hinoki:       math3d.Vec4{X: 0.82, Y: 0.66, Z: 0.45, W: 1.0},
			cedar:        math3d.Vec4{X: 0.26, Y: 0.16, Z: 0.10, W: 1.0},
			shingle:      math3d.Vec4{X: 0.22, Y: 0.20, Z: 0.19, W: 1.0},
			noren:        math3d.Vec4{X: 0.48, Y: 0.14, Z: 0.12, W: 1.0},
			lacquer:      math3d.Vec4{X: 0.46, Y: 0.08, Z: 0.06, W: 1.0},
			straw:        math3d.Vec4{X: 0.76, Y: 0.64, Z: 0.39, W: 1.0},
			iron:         math3d.Vec4{X: 0.19, Y: 0.17, Z: 0.16, W: 1.0},
			vendingSteel: math3d.Vec4{X: 0.30, Y: 0.21, Z: 0.15, W: 1.0},
			glass:        math3d.Vec4{X: 0.82, Y: 0.88, Z: 0.86, W: 1.0},
			tatami:       math3d.Vec4{X: 0.68, Y: 0.66, Z: 0.42, W: 1.0},
			ceramic:      math3d.Vec4{X: 0.86, Y: 0.82, Z: 0.74, W: 1.0},
			lanternRed:   math3d.Vec4{X: 0.90, Y: 0.26, Z: 0.15, W: 1.0},
			lanternRedEm: math3d.Vec3{X: 1.85, Y: 0.56, Z: 0.20},
			lanternCrm:   math3d.Vec4{X: 0.98, Y: 0.90, Z: 0.72, W: 1.0},
			lanternCrmEm: math3d.Vec3{X: 1.90, Y: 1.32, Z: 0.62},
			neonBase:     math3d.Vec4{X: 0.99, Y: 0.92, Z: 0.76, W: 1.0},
			neonEmit:     math3d.Vec3{X: 1.80, Y: 1.28, Z: 0.58},
			paving:       math3d.Vec4{X: 0.30, Y: 0.28, Z: 0.26, W: 1.0},
			pavingRough:  0.74,
			skyZenith:    "#1e2638",
			skyHorizon:   "#6b4738",
			skyGround:    "#241d18",
			ambientHex:   "#8a7360",
			fogHex:       "#4a382c",
			keyHex:       "#ffcf92",
			rimHex:       "#c9845a",
			pointHex:     "#ff9a42",
			ambInt:       0.38,
			iblInt:       0.42,
			keyInt:       1.85,
			rimInt:       0.68,
			pointInt:     2.20,
			fogDensity:   0.016,
			exposure:     1.04,
		}, nil
	case IzakayaStyleNeonAlley:
		return s, izkyPalette{
			hinoki:       math3d.Vec4{X: 0.70, Y: 0.54, Z: 0.38, W: 1.0},
			cedar:        math3d.Vec4{X: 0.15, Y: 0.12, Z: 0.16, W: 1.0},
			shingle:      math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.22, W: 1.0},
			noren:        math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.44, W: 1.0},
			lacquer:      math3d.Vec4{X: 0.76, Y: 0.08, Z: 0.28, W: 1.0},
			straw:        math3d.Vec4{X: 0.68, Y: 0.55, Z: 0.34, W: 1.0},
			iron:         math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.20, W: 1.0},
			vendingSteel: math3d.Vec4{X: 0.84, Y: 0.16, Z: 0.22, W: 1.0},
			glass:        math3d.Vec4{X: 0.68, Y: 0.90, Z: 0.98, W: 1.0},
			tatami:       math3d.Vec4{X: 0.56, Y: 0.58, Z: 0.36, W: 1.0},
			ceramic:      math3d.Vec4{X: 0.90, Y: 0.88, Z: 0.92, W: 1.0},
			lanternRed:   math3d.Vec4{X: 0.98, Y: 0.16, Z: 0.32, W: 1.0},
			lanternRedEm: math3d.Vec3{X: 2.80, Y: 0.34, Z: 0.95},
			lanternCrm:   math3d.Vec4{X: 0.98, Y: 0.90, Z: 0.78, W: 1.0},
			lanternCrmEm: math3d.Vec3{X: 2.05, Y: 1.25, Z: 0.55},
			neonBase:     math3d.Vec4{X: 0.65, Y: 0.96, Z: 1.00, W: 1.0},
			neonEmit:     math3d.Vec3{X: 0.55, Y: 2.45, Z: 2.90},
			paving:       math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.19, W: 1.0},
			pavingRough:  0.26,
			skyZenith:    "#09081a",
			skyHorizon:   "#361442",
			skyGround:    "#0e0b16",
			ambientHex:   "#4a3868",
			fogHex:       "#221330",
			keyHex:       "#ff78b4",
			rimHex:       "#3ce8ff",
			pointHex:     "#ff4872",
			ambInt:       0.26,
			iblInt:       0.34,
			keyInt:       1.35,
			rimInt:       1.15,
			pointInt:     2.90,
			fogDensity:   0.025,
			exposure:     1.12,
		}, nil
	case IzakayaStyleRainyNoir:
		return s, izkyPalette{
			hinoki:       math3d.Vec4{X: 0.62, Y: 0.50, Z: 0.36, W: 1.0},
			cedar:        math3d.Vec4{X: 0.13, Y: 0.11, Z: 0.10, W: 1.0},
			shingle:      math3d.Vec4{X: 0.11, Y: 0.13, Z: 0.15, W: 1.0},
			noren:        math3d.Vec4{X: 0.08, Y: 0.14, Z: 0.24, W: 1.0},
			lacquer:      math3d.Vec4{X: 0.42, Y: 0.08, Z: 0.08, W: 1.0},
			straw:        math3d.Vec4{X: 0.58, Y: 0.49, Z: 0.32, W: 1.0},
			iron:         math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.15, W: 1.0},
			vendingSteel: math3d.Vec4{X: 0.72, Y: 0.76, Z: 0.80, W: 1.0},
			glass:        math3d.Vec4{X: 0.66, Y: 0.78, Z: 0.86, W: 1.0},
			tatami:       math3d.Vec4{X: 0.52, Y: 0.52, Z: 0.34, W: 1.0},
			ceramic:      math3d.Vec4{X: 0.80, Y: 0.80, Z: 0.78, W: 1.0},
			lanternRed:   math3d.Vec4{X: 0.92, Y: 0.20, Z: 0.12, W: 1.0},
			lanternRedEm: math3d.Vec3{X: 2.10, Y: 0.40, Z: 0.18},
			lanternCrm:   math3d.Vec4{X: 0.94, Y: 0.88, Z: 0.74, W: 1.0},
			lanternCrmEm: math3d.Vec3{X: 1.55, Y: 1.15, Z: 0.64},
			neonBase:     math3d.Vec4{X: 0.86, Y: 0.94, Z: 1.00, W: 1.0},
			neonEmit:     math3d.Vec3{X: 0.92, Y: 1.50, Z: 2.05},
			paving:       math3d.Vec4{X: 0.10, Y: 0.12, Z: 0.14, W: 1.0},
			pavingRough:  0.16,
			skyZenith:    "#0c1218",
			skyHorizon:   "#24303c",
			skyGround:    "#0d1014",
			ambientHex:   "#4a5a6a",
			fogHex:       "#1d2630",
			keyHex:       "#a8c4dc",
			rimHex:       "#6c8aa8",
			pointHex:     "#ff7a44",
			ambInt:       0.24,
			iblInt:       0.38,
			keyInt:       1.25,
			rimInt:       0.92,
			pointInt:     2.45,
			fogDensity:   0.030,
			exposure:     1.06,
		}, nil
	default:
		return "", izkyPalette{}, fmt.Errorf("scene: unsupported izakaya style %q (want one of: %s)", style, strings.Join(IzakayaStyles(), ", "))
	}
}

type izkyResolvedOpts struct {
	preset  string
	style   string
	palette izkyPalette
	width   float64
	depth   float64
	height  float64
	defDims izkyDims
	seed    int64
}

func izkyResolveOptions(opts IzakayaOptions) (izkyResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultIzakayaType
	}
	defs, ok := izkyDefaultDims(preset)
	if !ok {
		return izkyResolvedOpts{}, fmt.Errorf("scene: unsupported izakaya type %q (want one of: %s)", opts.Type, strings.Join(IzakayaTypes(), ", "))
	}

	style, pal, err := izkyResolveStyle(opts.Style)
	if err != nil {
		return izkyResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if w < 0 || math.IsNaN(w) || math.IsInf(w, 0) {
		return izkyResolvedOpts{}, fmt.Errorf("scene: izakaya width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if d < 0 || math.IsNaN(d) || math.IsInf(d, 0) {
		return izkyResolvedOpts{}, fmt.Errorf("scene: izakaya depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if h < 0 || math.IsNaN(h) || math.IsInf(h, 0) {
		return izkyResolvedOpts{}, fmt.Errorf("scene: izakaya height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultIzakayaSeed
	}

	return izkyResolvedOpts{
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

// izkyRNG is a deterministic xorshift64* PRNG for izakaya asset generation.
type izkyRNG struct {
	state uint64
}

func izkyNewRNG(seed int64) *izkyRNG {
	s := uint64(seed) ^ 0x495a414b41594131
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &izkyRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *izkyRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *izkyRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *izkyRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

func (r *izkyRNG) Signed(amp float64) float64 {
	return (r.Unit()*2.0 - 1.0) * amp
}

func (r *izkyRNG) IntN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// izkyMeshBuilder accumulates geometry for one PBR material slot.
type izkyMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type izkyBuilderSet struct {
	hinoki       izkyMeshBuilder
	cedar        izkyMeshBuilder
	shingle      izkyMeshBuilder
	noren        izkyMeshBuilder
	lacquer      izkyMeshBuilder
	straw        izkyMeshBuilder
	iron         izkyMeshBuilder
	vendingSteel izkyMeshBuilder
	glass        izkyMeshBuilder
	tatami       izkyMeshBuilder
	ceramic      izkyMeshBuilder
	lanternRed   izkyMeshBuilder
	lanternCrm   izkyMeshBuilder
	neon         izkyMeshBuilder
	paving       izkyMeshBuilder
}

func izkyAllBuilders(bs *izkyBuilderSet) []*izkyMeshBuilder {
	return []*izkyMeshBuilder{
		&bs.hinoki,
		&bs.cedar,
		&bs.shingle,
		&bs.noren,
		&bs.lacquer,
		&bs.straw,
		&bs.iron,
		&bs.vendingSteel,
		&bs.glass,
		&bs.tatami,
		&bs.ceramic,
		&bs.lanternRed,
		&bs.lanternCrm,
		&bs.neon,
		&bs.paving,
	}
}

func izkyVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func izkyVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func izkyVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func izkyVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func izkyVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func izkyVecNorm(a [3]float64) [3]float64 {
	l := izkyVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func izkyClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (b *izkyMeshBuilder) AddVertex(p, n [3]float64, u, v float64) uint32 {
	n = izkyVecNorm(n)
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *izkyMeshBuilder) AddTriFlat(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	e1 := izkyVecSub(p1, p0)
	e2 := izkyVecSub(p2, p0)
	cr := izkyVecCross(e1, e2)
	if izkyVecLen(cr) < 1e-10 {
		return
	}
	n := izkyVecNorm(cr)
	i0 := b.AddVertex(p0, n, uv0[0], uv0[1])
	i1 := b.AddVertex(p1, n, uv1[0], uv1[1])
	i2 := b.AddVertex(p2, n, uv2[0], uv2[1])
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *izkyMeshBuilder) AddQuadFlat(p0, p1, p2, p3 [3]float64, uvScale float64) {
	if uvScale <= 0 {
		uvScale = 1
	}
	w := izkyVecLen(izkyVecSub(p1, p0))
	h := izkyVecLen(izkyVecSub(p3, p0))
	uMax := max(0.05, w*uvScale)
	vMax := max(0.05, h*uvScale)
	b.AddTriFlat(p0, p1, p2, [2]float64{0, 0}, [2]float64{uMax, 0}, [2]float64{uMax, vMax})
	b.AddTriFlat(p0, p2, p3, [2]float64{0, 0}, [2]float64{uMax, vMax}, [2]float64{0, vMax})
}

// izkyAddBox adds an axis-aligned box with min corner (x0,y0,z0) and max corner (x1,y1,z1).
func izkyAddBox(b *izkyMeshBuilder, x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-6 || y1-y0 < 1e-6 || z1-z0 < 1e-6 {
		return
	}
	// +Z front
	b.AddQuadFlat([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, 1)
	// -Z back
	b.AddQuadFlat([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, 1)
	// +X right
	b.AddQuadFlat([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, 1)
	// -X left
	b.AddQuadFlat([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, 1)
	// +Y top
	b.AddQuadFlat([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, 1)
	// -Y bottom
	b.AddQuadFlat([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, 1)
}

// izkyAddCenteredBox adds an axis-aligned box centered in X/Z with bottom at y0 and height h.
func izkyAddCenteredBox(b *izkyMeshBuilder, cx, y0, cz, w, h, d float64) {
	izkyAddBox(b, cx-w*0.5, y0, cz-d*0.5, cx+w*0.5, y0+h, cz+d*0.5)
}

// izkyAddRotBox adds a box centered at (cx, cy, cz) rotated around Y by yawRad.
func izkyAddRotBox(b *izkyMeshBuilder, cx, cy, cz, w, h, d, yawRad float64) {
	if w < 1e-6 || h < 1e-6 || d < 1e-6 {
		return
	}
	co, si := math.Cos(yawRad), math.Sin(yawRad)
	hw, hh, hd := w*0.5, h*0.5, d*0.5
	xf := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			cx + lx*co + lz*si,
			cy + ly,
			cz - lx*si + lz*co,
		}
	}
	p000 := xf(-hw, -hh, -hd)
	p100 := xf(+hw, -hh, -hd)
	p110 := xf(+hw, +hh, -hd)
	p010 := xf(-hw, +hh, -hd)
	p001 := xf(-hw, -hh, +hd)
	p101 := xf(+hw, -hh, +hd)
	p111 := xf(+hw, +hh, +hd)
	p011 := xf(-hw, +hh, +hd)
	b.AddQuadFlat(p001, p101, p111, p011, 1)
	b.AddQuadFlat(p100, p000, p010, p110, 1)
	b.AddQuadFlat(p101, p100, p110, p111, 1)
	b.AddQuadFlat(p000, p001, p011, p010, 1)
	b.AddQuadFlat(p011, p111, p110, p010, 1)
	b.AddQuadFlat(p000, p100, p101, p001, 1)
}

// izkyAddCylinder adds a vertical tapered cylinder centered at (cx, cz) from y0 to y1.
func izkyAddCylinder(b *izkyMeshBuilder, cx, cz, y0, y1, rBot, rTop float64, segs int, capBot, capTop bool) {
	if segs < 3 || y1-y0 < 1e-6 {
		return
	}
	h := y1 - y0
	slope := (rBot - rTop) / h
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}

		n0 := izkyVecNorm([3]float64{c0, slope, s0})
		n1 := izkyVecNorm([3]float64{c1, slope, s1})
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		if rBot > 1e-6 && rTop > 1e-6 {
			v00 := b.AddVertex(p00, n0, u0, 0)
			v01 := b.AddVertex(p01, n0, u0, 1)
			v11 := b.AddVertex(p11, n1, u1, 1)
			v10 := b.AddVertex(p10, n1, u1, 0)
			b.Idx = append(b.Idx, v00, v01, v11, v00, v11, v10)
		} else if rBot > 1e-6 {
			v00 := b.AddVertex(p00, n0, u0, 0)
			v01 := b.AddVertex([3]float64{cx, y1, cz}, [3]float64{0, 1, 0}, 0.5*(u0+u1), 1)
			v10 := b.AddVertex(p10, n1, u1, 0)
			b.Idx = append(b.Idx, v00, v01, v10)
		} else if rTop > 1e-6 {
			v00 := b.AddVertex([3]float64{cx, y0, cz}, [3]float64{0, -1, 0}, 0.5*(u0+u1), 0)
			v01 := b.AddVertex(p01, n0, u0, 1)
			v11 := b.AddVertex(p11, n1, u1, 1)
			b.Idx = append(b.Idx, v00, v01, v11)
		}

		if capTop && rTop > 1e-6 {
			vc := b.AddVertex([3]float64{cx, y1, cz}, [3]float64{0, 1, 0}, 0.5, 0.5)
			v0 := b.AddVertex(p01, [3]float64{0, 1, 0}, 0.5+0.5*c0, 0.5+0.5*s0)
			v1 := b.AddVertex(p11, [3]float64{0, 1, 0}, 0.5+0.5*c1, 0.5+0.5*s1)
			b.Idx = append(b.Idx, vc, v1, v0)
		}
		if capBot && rBot > 1e-6 {
			vc := b.AddVertex([3]float64{cx, y0, cz}, [3]float64{0, -1, 0}, 0.5, 0.5)
			v0 := b.AddVertex(p00, [3]float64{0, -1, 0}, 0.5+0.5*c0, 0.5+0.5*s0)
			v1 := b.AddVertex(p10, [3]float64{0, -1, 0}, 0.5+0.5*c1, 0.5+0.5*s1)
			b.Idx = append(b.Idx, vc, v0, v1)
		}
	}
}

// izkyAddTube adds a cylindrical strut or cable segment from p0 to p1 with radius r0..r1.
func izkyAddTube(b *izkyMeshBuilder, p0, p1 [3]float64, r0, r1 float64, segs int, capEnds bool) {
	if segs < 3 {
		segs = 6
	}
	axis := izkyVecSub(p1, p0)
	length := izkyVecLen(axis)
	if length < 1e-6 {
		return
	}
	dir := izkyVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := izkyVecNorm(izkyVecCross(ref, dir))
	vAxis := izkyVecNorm(izkyVecCross(dir, uAxis))

	ringPt := func(center [3]float64, r, a float64) ([3]float64, [3]float64) {
		ca, sa := math.Cos(a), math.Sin(a)
		radial := izkyVecAdd(izkyVecScale(uAxis, ca), izkyVecScale(vAxis, sa))
		return izkyVecAdd(center, izkyVecScale(radial, r)), izkyVecNorm(radial)
	}

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		q00, n0 := ringPt(p0, r0, a0)
		q10, n1 := ringPt(p0, r0, a1)
		q01, _ := ringPt(p1, r1, a0)
		q11, _ := ringPt(p1, r1, a1)

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		v00 := b.AddVertex(q00, n0, u0, 0)
		v10 := b.AddVertex(q10, n1, u1, 0)
		v11 := b.AddVertex(q11, n1, u1, length)
		v01 := b.AddVertex(q01, n0, u0, length)
		b.Idx = append(b.Idx, v00, v10, v11, v00, v11, v01)

		if capEnds && r0 > 1e-6 {
			nStart := izkyVecScale(dir, -1)
			vc := b.AddVertex(p0, nStart, 0.5, 0.5)
			c0 := b.AddVertex(q00, nStart, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			c1 := b.AddVertex(q10, nStart, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			b.Idx = append(b.Idx, vc, c1, c0)
		}
		if capEnds && r1 > 1e-6 {
			vc := b.AddVertex(p1, dir, 0.5, 0.5)
			c0 := b.AddVertex(q01, dir, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			c1 := b.AddVertex(q11, dir, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			b.Idx = append(b.Idx, vc, c0, c1)
		}
	}
}

// izkyAddLathe revolves a profile of (radius, y) pairs around (cx, cz).
func izkyAddLathe(b *izkyMeshBuilder, cx, cz float64, profile [][2]float64, segs int, capBot, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for r := 0; r < len(profile)-1; r++ {
		r0, y0 := profile[r][0], profile[r][1]
		r1, y1 := profile[r+1][0], profile[r+1][1]
		if math.Abs(y1-y0) < 1e-6 && math.Abs(r1-r0) < 1e-6 {
			continue
		}
		dy := y1 - y0
		dr := r1 - r0
		// Outward normal in (radial, y) plane is (dy, -dr) when y increases upward.
		nRad, nY := dy, -dr
		nLen := math.Sqrt(nRad*nRad + nY*nY)
		if nLen < 1e-9 {
			nRad, nY = 1, 0
		} else {
			nRad /= nLen
			nY /= nLen
		}
		v0 := float64(r) / float64(len(profile)-1)
		v1 := float64(r+1) / float64(len(profile)-1)

		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)

			p00 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
			p10 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
			p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
			p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}

			nm0 := izkyVecNorm([3]float64{nRad * c0, nY, nRad * s0})
			nm1 := izkyVecNorm([3]float64{nRad * c1, nY, nRad * s1})

			if r0 > 1e-6 && r1 > 1e-6 {
				i00 := b.AddVertex(p00, nm0, u0, v0)
				i01 := b.AddVertex(p01, nm0, u0, v1)
				i11 := b.AddVertex(p11, nm1, u1, v1)
				i10 := b.AddVertex(p10, nm1, u1, v0)
				b.Idx = append(b.Idx, i00, i01, i11, i00, i11, i10)
			} else if r0 > 1e-6 {
				i00 := b.AddVertex(p00, nm0, u0, v0)
				i01 := b.AddVertex([3]float64{cx, y1, cz}, [3]float64{0, 1, 0}, 0.5*(u0+u1), v1)
				i10 := b.AddVertex(p10, nm1, u1, v0)
				b.Idx = append(b.Idx, i00, i01, i10)
			} else if r1 > 1e-6 {
				i00 := b.AddVertex([3]float64{cx, y0, cz}, [3]float64{0, -1, 0}, 0.5*(u0+u1), v0)
				i01 := b.AddVertex(p01, nm0, u0, v1)
				i11 := b.AddVertex(p11, nm1, u1, v1)
				b.Idx = append(b.Idx, i00, i01, i11)
			}
		}
	}

	first := profile[0]
	last := profile[len(profile)-1]
	if capBot && first[0] > 1e-6 {
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			vc := b.AddVertex([3]float64{cx, first[1], cz}, [3]float64{0, -1, 0}, 0.5, 0.5)
			v0 := b.AddVertex([3]float64{cx + first[0]*c0, first[1], cz + first[0]*s0}, [3]float64{0, -1, 0}, 0.5+0.5*c0, 0.5+0.5*s0)
			v1 := b.AddVertex([3]float64{cx + first[0]*c1, first[1], cz + first[0]*s1}, [3]float64{0, -1, 0}, 0.5+0.5*c1, 0.5+0.5*s1)
			b.Idx = append(b.Idx, vc, v0, v1)
		}
	}
	if capTop && last[0] > 1e-6 {
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			vc := b.AddVertex([3]float64{cx, last[1], cz}, [3]float64{0, 1, 0}, 0.5, 0.5)
			v0 := b.AddVertex([3]float64{cx + last[0]*c0, last[1], cz + last[0]*s0}, [3]float64{0, 1, 0}, 0.5+0.5*c0, 0.5+0.5*s0)
			v1 := b.AddVertex([3]float64{cx + last[0]*c1, last[1], cz + last[0]*s1}, [3]float64{0, 1, 0}, 0.5+0.5*c1, 0.5+0.5*s1)
			b.Idx = append(b.Idx, vc, v1, v0)
		}
	}
}

// izkyAddChochin builds a ribbed Japanese chochin paper lantern hanging down from topY.
func izkyAddChochin(bs *izkyBuilderSet, cx, topY, cz, radius, bodyH float64, red bool) {
	cordH := 0.09
	capH := 0.032
	bodyTop := topY - cordH - capH
	bodyBot := bodyTop - bodyH

	// Hanging cord
	izkyAddCylinder(&bs.iron, cx, cz, topY-cordH, topY, 0.006, 0.006, 6, true, true)
	// Top and bottom black lacquer collars
	izkyAddCylinder(&bs.cedar, cx, cz, bodyTop, bodyTop+capH, radius*0.58, radius*0.48, 12, true, true)
	izkyAddCylinder(&bs.cedar, cx, cz, bodyBot-capH, bodyBot, radius*0.46, radius*0.58, 12, true, true)
	// Bottom tassel ring
	izkyAddCylinder(&bs.iron, cx, cz, bodyBot-capH-0.025, bodyBot-capH, 0.012, 0.012, 6, true, true)

	// Ribbed glowing lantern body
	rings := 10
	profile := make([][2]float64, 0, rings+1)
	for i := 0; i <= rings; i++ {
		t := float64(i) / float64(rings)
		y := bodyBot + t*bodyH
		bulge := math.Sin(t * math.Pi)
		rib := 1.0 + 0.055*math.Sin(t*math.Pi*8.0)
		r := radius * (0.50 + 0.50*math.Pow(bulge, 0.58)) * rib
		profile = append(profile, [2]float64{r, y})
	}
	target := &bs.lanternCrm
	if red {
		target = &bs.lanternRed
	}
	izkyAddLathe(target, cx, cz, profile, 14, true, true)
}

// izkyAddStool builds a traditional wooden counter stool resting on y = baseY.
func izkyAddStool(bs *izkyBuilderSet, cx, baseY, cz, seatH, seatR, yaw float64) {
	seatThick := 0.042
	izkyAddCylinder(&bs.hinoki, cx, cz, baseY+seatH-seatThick, baseY+seatH, seatR, seatR*1.02, 14, true, true)

	legTopR := seatR * 0.62
	legBotR := seatR * 0.84
	for i := 0; i < 4; i++ {
		a := yaw + math.Pi*0.25 + float64(i)*math.Pi*0.5
		ca, sa := math.Cos(a), math.Sin(a)
		pBot := [3]float64{cx + legBotR*ca, baseY, cz + legBotR*sa}
		pTop := [3]float64{cx + legTopR*ca, baseY + seatH - seatThick, cz + legTopR*sa}
		izkyAddTube(&bs.cedar, pBot, pTop, 0.022, 0.024, 6, true)

		// Footrest rung connecting adjacent legs
		aNext := yaw + math.Pi*0.25 + float64((i+1)%4)*math.Pi*0.5
		rRung := legBotR*0.66 + legTopR*0.34
		yRung := baseY + seatH*0.32
		r0 := [3]float64{cx + rRung*ca, yRung, cz + rRung*sa}
		r1 := [3]float64{cx + rRung*math.Cos(aNext), yRung, cz + rRung*math.Sin(aNext)}
		izkyAddTube(&bs.cedar, r0, r1, 0.013, 0.013, 6, true)
	}
}

// izkyAddNorenRow builds a row of split cloth noren panels hanging from a cedar rod along X.
func izkyAddNorenRow(bs *izkyBuilderSet, x0, x1, topY, z, panelH float64, panels int, rng *izkyRNG) {
	if panels < 2 {
		panels = 4
	}
	// Bamboo/cedar hanging rod
	izkyAddTube(&bs.cedar, [3]float64{x0 - 0.08, topY, z}, [3]float64{x1 + 0.08, topY, z}, 0.018, 0.018, 8, true)

	totalW := x1 - x0
	gap := 0.032
	pw := (totalW - gap*float64(panels-1)) / float64(panels)
	if pw < 0.06 {
		pw = 0.06
	}
	for i := 0; i < panels; i++ {
		px0 := x0 + float64(i)*(pw+gap)
		px1 := px0 + pw
		sway := rng.Signed(0.018)
		// Rod loops
		izkyAddCenteredBox(&bs.noren, px0+pw*0.22, topY-0.015, z, 0.03, 0.045, 0.042)
		izkyAddCenteredBox(&bs.noren, px1-pw*0.22, topY-0.015, z, 0.03, 0.045, 0.042)

		// Split cloth panel with gentle drape wave in Z (3 vertical segments)
		segs := 3
		thick := 0.012
		for s := 0; s < segs; s++ {
			t0 := float64(s) / float64(segs)
			t1 := float64(s+1) / float64(segs)
			yA := topY - 0.02 - t0*panelH
			yB := topY - 0.02 - t1*panelH
			zA := z + sway*t0*t0 + 0.012*math.Sin(t0*math.Pi)
			zB := z + sway*t1*t1 + 0.012*math.Sin(t1*math.Pi)

			f00 := [3]float64{px0, yB, zB + thick*0.5}
			f10 := [3]float64{px1, yB, zB + thick*0.5}
			f11 := [3]float64{px1, yA, zA + thick*0.5}
			f01 := [3]float64{px0, yA, zA + thick*0.5}
			bs.noren.AddQuadFlat(f00, f10, f11, f01, 2.0)

			b00 := [3]float64{px1, yB, zB - thick*0.5}
			b10 := [3]float64{px0, yB, zB - thick*0.5}
			b11 := [3]float64{px0, yA, zA - thick*0.5}
			b01 := [3]float64{px1, yA, zA - thick*0.5}
			bs.noren.AddQuadFlat(b00, b10, b11, b01, 2.0)

			// Left & right cloth edges
			bs.noren.AddQuadFlat(b10, f00, f01, b11, 2.0)
			bs.noren.AddQuadFlat(f10, b00, b01, f11, 2.0)
		}
		// White/cream kamon crest patch near center of each panel
		crestY := topY - 0.02 - panelH*0.42
		izkyAddCenteredBox(&bs.ceramic, 0.5*(px0+px1), crestY-0.055, z+sway*0.2+0.012, min(pw*0.42, 0.14), 0.11, 0.018)
	}
}

// izkyAddBowl builds a tapered ceramic ramen bowl with chopsticks resting across the rim.
func izkyAddBowl(bs *izkyBuilderSet, cx, baseY, cz, radius, height float64, withChopsticks bool, yaw float64) {
	prof := [][2]float64{
		{radius * 0.44, baseY},
		{radius * 0.48, baseY + height*0.18},
		{radius * 0.88, baseY + height*0.62},
		{radius, baseY + height},
		{radius * 0.90, baseY + height},
		{radius * 0.65, baseY + height*0.55},
	}
	izkyAddLathe(&bs.ceramic, cx, cz, prof, 12, true, true)
	// Broth surface inside bowl
	izkyAddCylinder(&bs.hinoki, cx, cz, baseY+height*0.66, baseY+height*0.72, radius*0.76, radius*0.78, 12, false, true)
	if withChopsticks {
		co, si := math.Cos(yaw), math.Sin(yaw)
		for _, off := range []float64{-0.012, 0.012} {
			p0 := [3]float64{cx - 0.11*co - off*si, baseY + height + 0.008, cz - 0.11*si + off*co}
			p1 := [3]float64{cx + 0.11*co - off*si, baseY + height + 0.008, cz + 0.11*si + off*co}
			izkyAddTube(&bs.hinoki, p0, p1, 0.004, 0.0025, 5, true)
		}
	}
}

// izkyAddSakeSet adds a ceramic tokkuri sake flask and two ochoko cups.
func izkyAddSakeSet(bs *izkyBuilderSet, cx, baseY, cz float64) {
	prof := [][2]float64{
		{0.028, baseY},
		{0.042, baseY + 0.055},
		{0.038, baseY + 0.105},
		{0.014, baseY + 0.145},
		{0.018, baseY + 0.175},
	}
	izkyAddLathe(&bs.ceramic, cx, cz, prof, 10, true, true)
	// Lacquer accent band around flask belly
	izkyAddCylinder(&bs.lacquer, cx, cz, baseY+0.060, baseY+0.082, 0.043, 0.043, 10, false, false)
	// Two ochoko cups
	izkyAddCylinder(&bs.ceramic, cx+0.075, cz+0.025, baseY, baseY+0.042, 0.016, 0.024, 10, true, true)
	izkyAddCylinder(&bs.lacquer, cx+0.068, cz-0.052, baseY, baseY+0.040, 0.016, 0.023, 10, true, true)
}

// izkyAddGableRoof adds a traditional pitched Japanese shingled roof with eaves, ridge, and rafters.
func izkyAddGableRoof(bs *izkyBuilderSet, cx, eaveY, cz, width, depth, ridgeH float64) {
	hw := width * 0.5
	hd := depth * 0.5
	thick := 0.055
	ridgeY := eaveY + ridgeH

	// Front slope (+Z) and Back slope (-Z)
	for _, sign := range []float64{1, -1} {
		p0 := [3]float64{cx - hw, eaveY, cz + sign*hd}
		p1 := [3]float64{cx + hw, eaveY, cz + sign*hd}
		p2 := [3]float64{cx + hw, ridgeY, cz}
		p3 := [3]float64{cx - hw, ridgeY, cz}

		// Top face
		if sign > 0 {
			bs.shingle.AddQuadFlat(p0, p1, p2, p3, 2.0)
		} else {
			bs.shingle.AddQuadFlat(p1, p0, p3, p2, 2.0)
		}
		// Bottom face
		b0 := [3]float64{p0[0], p0[1] - thick, p0[2]}
		b1 := [3]float64{p1[0], p1[1] - thick, p1[2]}
		b2 := [3]float64{p2[0], p2[1] - thick, p2[2]}
		b3 := [3]float64{p3[0], p3[1] - thick, p3[2]}
		if sign > 0 {
			bs.cedar.AddQuadFlat(b1, b0, b3, b2, 2.0)
			// Front fascia edge
			bs.cedar.AddQuadFlat(b0, b1, p1, p0, 2.0)
		} else {
			bs.cedar.AddQuadFlat(b0, b1, b2, b3, 2.0)
			// Back fascia edge
			bs.cedar.AddQuadFlat(b1, b0, p0, p1, 2.0)
		}
		// Side gable edges
		if sign > 0 {
			bs.cedar.AddQuadFlat(p1, b1, b2, p2, 2.0)
			bs.cedar.AddQuadFlat(b0, p0, p3, b3, 2.0)
		} else {
			bs.cedar.AddQuadFlat(b1, p1, p2, b2, 2.0)
			bs.cedar.AddQuadFlat(p0, b0, b3, p3, 2.0)
		}

		// Shingle ridge strips along the slope
		strips := 5
		for s := 1; s < strips; s++ {
			t := float64(s) / float64(strips)
			sy := eaveY + t*ridgeH + 0.012
			sz := cz + sign*hd*(1.0-t)
			izkyAddCenteredBox(&bs.shingle, cx, sy, sz, width+0.02, 0.022, 0.045)
		}
	}

	// Ridge beam cap
	izkyAddCenteredBox(&bs.shingle, cx, ridgeY-0.01, cz, width+0.12, 0.09, 0.11)
	// End gable triangular infill boards
	for _, xSide := range []float64{cx - hw + 0.08, cx + hw - 0.08} {
		izkyAddBox(&bs.cedar, xSide-0.02, eaveY-0.05, cz-hd*0.86, xSide+0.02, eaveY+ridgeH*0.55, cz+hd*0.86)
	}
	// Exposed rafter tails
	rafterCount := max(4, int(width/0.42))
	for i := 0; i <= rafterCount; i++ {
		rx := cx - hw + 0.06 + (width-0.12)*float64(i)/float64(rafterCount)
		izkyAddTube(&bs.cedar, [3]float64{rx, eaveY - 0.04, cz + hd*0.95}, [3]float64{rx, ridgeY - 0.05, cz}, 0.022, 0.022, 5, true)
		izkyAddTube(&bs.cedar, [3]float64{rx, eaveY - 0.04, cz - hd*0.95}, [3]float64{rx, ridgeY - 0.05, cz}, 0.022, 0.022, 5, true)
	}
}

// izkyAddSpokedWheel builds a wooden/iron cart wheel centered at (cx, cy, cz) with axle along X.
func izkyAddSpokedWheel(bs *izkyBuilderSet, cx, cy, cz, radius, width float64) {
	// Outer iron rim & inner wooden felloe built from polygonal segments
	segs := 16
	rimThick := 0.036
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		p0 := [3]float64{cx, cy + radius*math.Cos(a0), cz + radius*math.Sin(a0)}
		p1 := [3]float64{cx, cy + radius*math.Cos(a1), cz + radius*math.Sin(a1)}
		izkyAddTube(&bs.iron, p0, p1, rimThick*0.55, rimThick*0.55, 6, true)

		rIn := radius - 0.035
		w0 := [3]float64{cx, cy + rIn*math.Cos(a0), cz + rIn*math.Sin(a0)}
		w1 := [3]float64{cx, cy + rIn*math.Cos(a1), cz + rIn*math.Sin(a1)}
		izkyAddTube(&bs.cedar, w0, w1, rimThick*0.52, rimThick*0.52, 6, true)
	}
	// Hub along X
	izkyAddTube(&bs.iron, [3]float64{cx - width*0.65, cy, cz}, [3]float64{cx + width*0.65, cy, cz}, 0.062, 0.062, 10, true)
	// 8 wooden spokes
	for i := 0; i < 8; i++ {
		a := 2 * math.Pi * float64(i) / 8.0
		pEnd := [3]float64{cx, cy + (radius-0.03)*math.Cos(a), cz + (radius-0.03)*math.Sin(a)}
		izkyAddTube(&bs.cedar, [3]float64{cx, cy, cz}, pEnd, 0.018, 0.015, 6, true)
	}
}

// --- Preset 1: ramen-yatai ---

func izkyBuildRamenYatai(bs *izkyBuilderSet, ox, oz float64, rng *izkyRNG) {
	wheelR := 0.36
	axleY := wheelR
	bodyBot := 0.34
	counterY := 0.96
	cartW := 1.92
	cartD := 0.86

	// Main cart lower timber cabinet
	izkyAddCenteredBox(&bs.cedar, ox, bodyBot, oz, cartW, counterY-bodyBot-0.05, cartD)
	// Vertical slat cladding along front & sides
	slats := 11
	for i := 0; i < slats; i++ {
		sx := ox - cartW*0.46 + cartW*0.92*float64(i)/float64(slats-1)
		izkyAddCenteredBox(&bs.hinoki, sx, bodyBot+0.03, oz+cartD*0.5+0.012, 0.05, counterY-bodyBot-0.10, 0.022)
	}

	// Pale hinoki wrap-around counter slab (overhanging +Z for diners)
	izkyAddCenteredBox(&bs.hinoki, ox, counterY-0.05, oz+0.12, cartW+0.26, 0.055, cartD+0.34)
	// Side folding shelf tray
	izkyAddCenteredBox(&bs.hinoki, ox+cartW*0.5+0.16, counterY-0.05, oz+0.06, 0.24, 0.04, cartD*0.72)

	// Two spoked cart wheels on left & right + axle + rear support legs resting on y = 0
	izkyAddSpokedWheel(bs, ox-cartW*0.5-0.07, axleY, oz-0.04, wheelR, 0.08)
	izkyAddSpokedWheel(bs, ox+cartW*0.5+0.07, axleY, oz-0.04, wheelR, 0.08)
	izkyAddTube(&bs.iron, [3]float64{ox - cartW*0.5 - 0.14, axleY, oz - 0.04}, [3]float64{ox + cartW*0.5 + 0.14, axleY, oz - 0.04}, 0.026, 0.026, 8, true)

	// Front & rear support legs grounding the parked cart to y = 0
	for _, lx := range []float64{ox - cartW*0.40, ox + cartW*0.40} {
		izkyAddCenteredBox(&bs.cedar, lx, 0, oz+cartD*0.36, 0.065, bodyBot+0.02, 0.065)
		izkyAddCenteredBox(&bs.cedar, lx, 0, oz-cartD*0.38, 0.065, bodyBot+0.02, 0.065)
	}
	// Pulling handles extending to -X
	for _, hz := range []float64{oz - 0.26, oz + 0.26} {
		izkyAddTube(&bs.cedar, [3]float64{ox - cartW*0.5, bodyBot + 0.22, hz}, [3]float64{ox - cartW*0.5 - 0.44, bodyBot + 0.34, hz}, 0.024, 0.020, 6, true)
	}

	// Four corner posts supporting the shingled gable roof
	eaveY := 2.02
	postPositions := [][2]float64{
		{ox - cartW*0.46, oz - cartD*0.42},
		{ox + cartW*0.46, oz - cartD*0.42},
		{ox - cartW*0.46, oz + cartD*0.42},
		{ox + cartW*0.46, oz + cartD*0.42},
	}
	for _, pp := range postPositions {
		izkyAddCenteredBox(&bs.cedar, pp[0], counterY, pp[1], 0.075, eaveY-counterY, 0.075)
	}
	// Upper header beams & rear backdrop panel
	izkyAddCenteredBox(&bs.cedar, ox, eaveY-0.08, oz+cartD*0.42, cartW+0.08, 0.08, 0.07)
	izkyAddCenteredBox(&bs.cedar, ox, eaveY-0.08, oz-cartD*0.42, cartW+0.08, 0.08, 0.07)
	izkyAddCenteredBox(&bs.cedar, ox, counterY+0.02, oz-cartD*0.44, cartW-0.08, 0.46, 0.03)
	// Menu wooden plaques hanging on the rear upper rail
	for i := 0; i < 4; i++ {
		mx := ox - 0.56 + float64(i)*0.37
		izkyAddCenteredBox(&bs.hinoki, mx, eaveY-0.44, oz-cartD*0.40, 0.14, 0.32, 0.022)
	}

	// Shingled gable roof
	izkyAddGableRoof(bs, ox, eaveY, oz+0.06, cartW+0.52, cartD+0.78, 0.38)

	// Split indigo noren curtains across front eaves
	izkyAddNorenRow(bs, ox-cartW*0.44, ox+cartW*0.44, eaveY-0.06, oz+cartD*0.48, 0.46, 5, rng)

	// Steaming iron broth pot (nabe) + ladle
	potX, potZ := ox-0.44, oz-0.08
	izkyAddCylinder(&bs.iron, potX, potZ, counterY, counterY+0.26, 0.20, 0.21, 16, true, true)
	izkyAddCylinder(&bs.iron, potX, potZ, counterY+0.25, counterY+0.28, 0.22, 0.22, 16, true, true)
	// Broth surface + ladle handle
	izkyAddCylinder(&bs.hinoki, potX, potZ, counterY+0.24, counterY+0.265, 0.185, 0.185, 14, false, true)
	izkyAddTube(&bs.iron, [3]float64{potX + 0.04, counterY + 0.24, potZ}, [3]float64{potX + 0.22, counterY + 0.44, potZ + 0.08}, 0.010, 0.008, 6, true)

	// Three ceramic ramen bowls + condiment jars on counter
	izkyAddBowl(bs, ox+0.12, counterY+0.005, oz+0.34, 0.105, 0.088, true, 0.15)
	izkyAddBowl(bs, ox+0.54, counterY+0.005, oz+0.36, 0.105, 0.088, true, -0.22)
	izkyAddBowl(bs, ox-0.16, counterY+0.005, oz+0.35, 0.098, 0.082, false, 0)
	// Stacked spare bowls
	for s := 0; s < 3; s++ {
		izkyAddCylinder(&bs.ceramic, ox+0.72, oz-0.14, counterY+float64(s)*0.045, counterY+0.06+float64(s)*0.045, 0.065, 0.095, 12, true, true)
	}
	// Soy sauce & chili oil bottles
	izkyAddCylinder(&bs.lacquer, ox+0.34, oz+0.18, counterY, counterY+0.14, 0.028, 0.018, 8, true, true)
	izkyAddCylinder(&bs.ceramic, ox+0.42, oz+0.16, counterY, counterY+0.12, 0.025, 0.022, 8, true, true)

	// Hanging red chochin lanterns at front eaves corners
	izkyAddChochin(bs, ox-cartW*0.5-0.14, eaveY-0.02, oz+cartD*0.5+0.20, 0.135, 0.34, true)
	izkyAddChochin(bs, ox+cartW*0.5+0.14, eaveY-0.02, oz+cartD*0.5+0.20, 0.135, 0.34, true)

	// Three wooden counter stools along +Z side
	for i := 0; i < 3; i++ {
		sx := ox - 0.62 + float64(i)*0.62 + rng.Signed(0.03)
		sz := oz + cartD*0.5 + 0.44 + rng.Signed(0.03)
		izkyAddStool(bs, sx, 0, sz, 0.60, 0.165, rng.Signed(0.35))
	}
}

// --- Preset 2: sushi-counter ---

func izkyBuildSushiCounter(bs *izkyBuilderSet, rng *izkyRNG) {
	baseH := 0.92
	slabT := 0.065
	mainW := 2.90
	mainD := 0.68
	wingW := 0.68
	wingD := 1.45

	// Main counter run along X (centered near z = -0.45)
	mainZ := -0.45
	// Recessed dark toe-kick plinth
	izkyAddCenteredBox(&bs.iron, 0, 0, mainZ, mainW-0.12, 0.10, mainD-0.14)
	// Cedar cabinet body
	izkyAddCenteredBox(&bs.cedar, 0, 0.10, mainZ, mainW-0.06, baseH-0.10-slabT, mainD-0.06)
	// Decorative vertical cedar battens on front face
	for i := 0; i < 16; i++ {
		bx := -mainW*0.46 + mainW*0.92*float64(i)/15.0
		izkyAddCenteredBox(&bs.cedar, bx, 0.12, mainZ+mainD*0.5-0.015, 0.038, baseH-0.20, 0.026)
	}
	// Thick pale hinoki slab top
	izkyAddCenteredBox(&bs.hinoki, 0, baseH-slabT, mainZ+0.04, mainW+0.06, slabT, mainD+0.10)

	// Return wing along +Z on the right (+X) side forming an L-counter
	wingX := mainW*0.5 - wingW*0.5
	wingZ := mainZ + mainD*0.5 + wingD*0.5 - 0.04
	izkyAddCenteredBox(&bs.iron, wingX, 0, wingZ, wingW-0.12, 0.10, wingD-0.10)
	izkyAddCenteredBox(&bs.cedar, wingX, 0.10, wingZ, wingW-0.06, baseH-0.10-slabT, wingD-0.04)
	izkyAddCenteredBox(&bs.hinoki, wingX+0.02, baseH-slabT, wingZ+0.02, wingW+0.08, slabT, wingD+0.06)

	// Chilled glass neta display case along rear of main counter
	caseW := 1.48
	caseD := 0.34
	caseH := 0.28
	caseX := -0.35
	caseZ := mainZ - 0.12
	// Cedar base & top rails of display case
	izkyAddCenteredBox(&bs.cedar, caseX, baseH, caseZ, caseW, 0.045, caseD)
	izkyAddCenteredBox(&bs.cedar, caseX, baseH+caseH-0.025, caseZ-0.04, caseW, 0.028, caseD*0.72)
	// Corner frame posts
	for _, fx := range []float64{caseX - caseW*0.48, caseX + caseW*0.48} {
		izkyAddCenteredBox(&bs.iron, fx, baseH+0.04, caseZ-caseD*0.42, 0.024, caseH-0.05, 0.024)
		izkyAddCenteredBox(&bs.iron, fx, baseH+0.04, caseZ+caseD*0.42, 0.024, caseH*0.72, 0.024)
	}
	// Glass showcase enclosure
	izkyAddCenteredBox(&bs.glass, caseX, baseH+0.045, caseZ, caseW-0.04, caseH-0.07, caseD-0.03)
	// Chilled ceramic trays & sushi fish fillets inside display case
	for i := 0; i < 4; i++ {
		tx := caseX - 0.50 + float64(i)*0.33
		izkyAddCenteredBox(&bs.ceramic, tx, baseH+0.052, caseZ, 0.26, 0.022, 0.22)
		if i%2 == 0 {
			izkyAddCenteredBox(&bs.lacquer, tx, baseH+0.075, caseZ, 0.18, 0.038, 0.10)
		} else {
			izkyAddCenteredBox(&bs.hinoki, tx, baseH+0.075, caseZ, 0.18, 0.035, 0.10)
		}
	}

	// Place settings along main counter: geta wooden boards, chopstick rests, sake flasks
	for i := 0; i < 4; i++ {
		px := -1.05 + float64(i)*0.68
		pz := mainZ + 0.22
		// Wooden sushi geta board on two tiny feet
		izkyAddCenteredBox(&bs.hinoki, px, baseH+0.022, pz, 0.24, 0.018, 0.14)
		izkyAddCenteredBox(&bs.cedar, px-0.075, baseH, pz, 0.024, 0.022, 0.13)
		izkyAddCenteredBox(&bs.cedar, px+0.075, baseH, pz, 0.024, 0.022, 0.13)
		// Ceramic chopstick rest + paired chopsticks
		izkyAddCenteredBox(&bs.ceramic, px+0.17, baseH, pz+0.03, 0.045, 0.016, 0.022)
		izkyAddTube(&bs.cedar, [3]float64{px + 0.14, baseH + 0.020, pz - 0.06}, [3]float64{px + 0.18, baseH + 0.020, pz + 0.11}, 0.004, 0.0025, 5, true)
		izkyAddTube(&bs.cedar, [3]float64{px + 0.16, baseH + 0.020, pz - 0.06}, [3]float64{px + 0.20, baseH + 0.020, pz + 0.11}, 0.004, 0.0025, 5, true)
		if i == 0 || i == 2 {
			izkyAddSakeSet(bs, px-0.18, baseH, pz-0.03)
		}
	}
	// Extra sake set on the L-wing
	izkyAddSakeSet(bs, wingX, baseH, wingZ+0.12)

	// 4 stools along front of main counter + 2 along outer side of L-wing
	for i := 0; i < 4; i++ {
		sx := -1.05 + float64(i)*0.68 + rng.Signed(0.02)
		izkyAddStool(bs, sx, 0, mainZ+mainD*0.5+0.36+rng.Signed(0.02), 0.64, 0.17, rng.Signed(0.3))
	}
	izkyAddStool(bs, wingX+wingW*0.5+0.36, 0, wingZ-0.20, 0.64, 0.17, 0.2)
	izkyAddStool(bs, wingX+wingW*0.5+0.36, 0, wingZ+0.36, 0.64, 0.17, -0.15)
}

// --- Preset 3: noren-arch ---

func izkyBuildNorenArch(bs *izkyBuilderSet, ox, oz float64, rng *izkyRNG) {
	archW := 2.95
	doorW := 1.48
	wallH := 2.48
	wallD := 0.28

	// Stone/iron plinth bases at y = 0
	for _, px := range []float64{ox - archW*0.48, ox - doorW*0.5, ox + doorW*0.5, ox + archW*0.48} {
		izkyAddCenteredBox(&bs.paving, px, 0, oz, 0.20, 0.14, wallD+0.08)
		izkyAddCenteredBox(&bs.cedar, px, 0.14, oz, 0.14, wallH-0.14, 0.14)
	}
	// Threshold sill & upper transom lintels
	izkyAddCenteredBox(&bs.paving, ox, 0, oz, archW+0.08, 0.08, wallD+0.10)
	izkyAddCenteredBox(&bs.cedar, ox, 2.02, oz, archW+0.14, 0.12, wallD+0.04)
	izkyAddCenteredBox(&bs.cedar, ox, wallH-0.10, oz, archW+0.20, 0.12, wallD+0.08)

	// Side cedar wall panels with glowing kumiko lattice windows
	for _, side := range []float64{-1, 1} {
		wx0 := ox + side*(doorW*0.5+0.07)
		wx1 := ox + side*(archW*0.48-0.07)
		wCx := 0.5 * (wx0 + wx1)
		wSpan := math.Abs(wx1 - wx0)
		// Lower solid timber wainscot
		izkyAddCenteredBox(&bs.cedar, wCx, 0.08, oz, wSpan, 0.88, 0.14)
		// Upper warm backlit shoji panel
		izkyAddCenteredBox(&bs.lanternCrm, wCx, 0.96, oz, wSpan-0.04, 1.04, 0.04)
		// Kumiko wooden lattice grid over shoji
		for v := 0; v <= 3; v++ {
			vx := min(wx0, wx1) + wSpan*float64(v)/3.0
			izkyAddCenteredBox(&bs.cedar, vx, 0.96, oz+0.025, 0.022, 1.04, 0.025)
		}
		for h := 0; h <= 4; h++ {
			hy := 0.96 + 1.04*float64(h)/4.0
			izkyAddCenteredBox(&bs.cedar, wCx, hy-0.011, oz+0.025, wSpan, 0.022, 0.025)
		}
	}

	// Sliding kumiko lattice doors (partially slid open) inside doorway
	for _, side := range []float64{-1, 1} {
		dx := ox + side*0.48
		dw := 0.52
		// Door frame
		izkyAddCenteredBox(&bs.cedar, dx, 0.08, oz-0.05, dw, 0.72, 0.05)
		izkyAddCenteredBox(&bs.lanternCrm, dx, 0.80, oz-0.05, dw-0.06, 1.18, 0.025)
		for v := 0; v <= 3; v++ {
			vx := dx - dw*0.5 + dw*float64(v)/3.0
			izkyAddCenteredBox(&bs.cedar, vx, 0.80, oz-0.03, 0.02, 1.18, 0.024)
		}
		for h := 0; h <= 5; h++ {
			hy := 0.80 + 1.18*float64(h)/5.0
			izkyAddCenteredBox(&bs.cedar, dx, hy-0.01, oz-0.03, dw, 0.02, 0.024)
		}
	}

	// Pitched shingled awning roof projecting forward (+Z)
	izkyAddGableRoof(bs, ox, wallH-0.06, oz+0.24, archW+0.34, 1.10, 0.44)

	// Split cloth noren banners across the doorway
	izkyAddNorenRow(bs, ox-doorW*0.48, ox+doorW*0.48, 2.04, oz+0.20, 0.62, 4, rng)

	// Glowing vertical signboard (kanban) on right pier
	signX := ox + archW*0.48 + 0.14
	izkyAddCenteredBox(&bs.cedar, signX, 1.18, oz+0.20, 0.34, 0.96, 0.12)
	izkyAddCenteredBox(&bs.neon, signX, 1.24, oz+0.25, 0.26, 0.84, 0.04)
	// Horizontal glowing fascia signboard above doorway
	izkyAddCenteredBox(&bs.cedar, ox, 2.14, oz+0.18, 1.32, 0.28, 0.10)
	izkyAddCenteredBox(&bs.lanternCrm, ox, 2.18, oz+0.23, 1.22, 0.20, 0.04)

	// Flanking red chochin lanterns under awning eaves
	izkyAddChochin(bs, ox-doorW*0.5-0.28, wallH-0.08, oz+0.48, 0.145, 0.38, true)
	izkyAddChochin(bs, ox+doorW*0.5+0.28, wallH-0.08, oz+0.48, 0.145, 0.38, true)
}

// --- Preset 4: lantern-cluster ---

func izkyBuildLanternCluster(bs *izkyBuilderSet, ox, oz, spanW, poleH float64, rng *izkyRNG) {
	halfSpan := spanW * 0.5
	for _, sign := range []float64{-1, 1} {
		px := ox + sign*halfSpan
		// Stepped cast-iron plinth base resting on y = 0
		izkyAddCylinder(&bs.iron, px, oz, 0, 0.12, 0.18, 0.15, 10, true, true)
		izkyAddCylinder(&bs.iron, px, oz, 0.12, 0.42, 0.11, 0.08, 10, true, true)
		// Main tapered wrought-iron alley pole
		izkyAddCylinder(&bs.iron, px, oz, 0.42, poleH, 0.062, 0.042, 10, true, true)
		// Ornamental top collar & finial ball
		izkyAddCylinder(&bs.iron, px, oz, poleH-0.14, poleH-0.08, 0.072, 0.072, 10, true, true)
		izkyAddCylinder(&bs.iron, px, oz, poleH, poleH+0.10, 0.055, 0.015, 10, true, true)
		// Inward bracket arm
		izkyAddTube(&bs.iron, [3]float64{px, poleH - 0.12, oz}, [3]float64{px - sign*0.24, poleH - 0.06, oz}, 0.018, 0.016, 6, true)
		izkyAddTube(&bs.iron, [3]float64{px, poleH - 0.36, oz}, [3]float64{px - sign*0.20, poleH - 0.08, oz}, 0.012, 0.012, 6, true)
	}

	// Primary sagging catenary cable + secondary lower swag cable
	cables := []struct {
		yEnd  float64
		sag   float64
		count int
		zOff  float64
	}{
		{poleH - 0.08, 0.42, 7, 0.0},
		{poleH - 0.55, 0.28, 5, 0.18},
	}

	for ci, cb := range cables {
		segs := 14
		xStart := ox - halfSpan + 0.18
		xEnd := ox + halfSpan - 0.18
		for s := 0; s < segs; s++ {
			t0 := float64(s) / float64(segs)
			t1 := float64(s+1) / float64(segs)
			x0 := xStart + (xEnd-xStart)*t0
			x1 := xStart + (xEnd-xStart)*t1
			y0 := cb.yEnd - cb.sag*4.0*t0*(1.0-t0)
			y1 := cb.yEnd - cb.sag*4.0*t1*(1.0-t1)
			izkyAddTube(&bs.iron, [3]float64{x0, y0, oz + cb.zOff}, [3]float64{x1, y1, oz + cb.zOff}, 0.012, 0.012, 6, true)
		}

		// Hang glowing red and cream chochin lanterns along the sagging cable
		for i := 0; i < cb.count; i++ {
			t := float64(i+1) / float64(cb.count+1)
			lx := xStart + (xEnd-xStart)*t
			ly := cb.yEnd - cb.sag*4.0*t*(1.0-t)
			rad := 0.125 + rng.RangeF(-0.015, 0.020)
			bh := 0.30 + rng.RangeF(-0.03, 0.05)
			isRed := (i+ci)%2 == 0
			izkyAddChochin(bs, lx, ly, oz+cb.zOff, rad, bh, isRed)
		}
	}
}

// --- Preset 5: sake-wall ---

func izkyAddKomodaruCask(bs *izkyBuilderSet, cx, cy, cz, radius, length float64, redBand bool) {
	// Horizontal straw-wrapped cask barrel along Z axis
	pBack := [3]float64{cx, cy, cz - length*0.5}
	pFront := [3]float64{cx, cy, cz + length*0.5}
	izkyAddTube(&bs.straw, pBack, pFront, radius, radius, 14, true)
	// Decorative front wooden label medallion
	izkyAddTube(&bs.ceramic, [3]float64{cx, cy, cz + length*0.5 - 0.01}, [3]float64{cx, cy, cz + length*0.5 + 0.012}, radius*0.76, radius*0.76, 12, true)
	if redBand {
		izkyAddTube(&bs.lacquer, [3]float64{cx, cy, cz + length*0.5 + 0.008}, [3]float64{cx, cy, cz + length*0.5 + 0.022}, radius*0.42, radius*0.42, 12, true)
	} else {
		izkyAddTube(&bs.noren, [3]float64{cx, cy, cz + length*0.5 + 0.008}, [3]float64{cx, cy, cz + length*0.5 + 0.022}, radius*0.42, radius*0.42, 12, true)
	}
	// Braided ceremonial straw rope hoops around cask
	for _, zOff := range []float64{-length * 0.32, length * 0.32} {
		izkyAddTube(&bs.cedar, [3]float64{cx, cy, cz + zOff - 0.022}, [3]float64{cx, cy, cz + zOff + 0.022}, radius+0.014, radius+0.014, 14, false)
	}
}

func izkyBuildSakeWall(bs *izkyBuilderSet, ox, oz float64, rng *izkyRNG) {
	rackW := 2.45
	rackD := 0.68
	rackH := 2.02

	// Heavy timber base sleepers resting on y = 0
	for _, sx := range []float64{ox - rackW*0.46, ox, ox + rackW*0.46} {
		izkyAddCenteredBox(&bs.cedar, sx, 0, oz, 0.12, 0.12, rackD+0.14)
	}
	// Vertical support posts
	for _, sx := range []float64{ox - rackW*0.46, ox + rackW*0.46} {
		for _, sz := range []float64{oz - rackD*0.42, oz + rackD*0.42} {
			izkyAddCenteredBox(&bs.cedar, sx, 0.12, sz, 0.095, rackH-0.12, 0.095)
		}
	}
	// Three horizontal shelf tiers
	tierYs := []float64{0.16, 0.78, 1.40}
	for _, ty := range tierYs {
		izkyAddCenteredBox(&bs.hinoki, ox, ty-0.04, oz, rackW, 0.045, rackD)
		// Front retainer rail
		izkyAddCenteredBox(&bs.cedar, ox, ty+0.01, oz+rackD*0.44, rackW, 0.045, 0.04)
	}

	// Stack straw-wrapped komodaru sake casks across the 3 tiers
	caskR := 0.255
	caskL := 0.56
	cols := 4
	for ti, ty := range tierYs {
		for c := 0; c < cols; c++ {
			cx := ox - rackW*0.36 + rackW*0.72*float64(c)/float64(cols-1) + rng.Signed(0.01)
			cy := ty + caskR + 0.005
			izkyAddKomodaruCask(bs, cx, cy, oz+0.02, caskR, caskL, (ti+c)%2 == 0)
		}
	}

	// Ceremonial twisted shimenawa rope & white paper shide along upper lintel
	izkyAddTube(&bs.straw, [3]float64{ox - rackW*0.48, rackH - 0.04, oz + rackD*0.48}, [3]float64{ox + rackW*0.48, rackH - 0.04, oz + rackD*0.48}, 0.036, 0.036, 8, true)
	for i := 0; i < 5; i++ {
		sx := ox - 0.85 + float64(i)*0.425
		izkyAddCenteredBox(&bs.ceramic, sx, rackH-0.22, oz+rackD*0.50, 0.06, 0.16, 0.014)
	}

	// Shingled protective rain hood roof on top of the sake rack
	izkyAddGableRoof(bs, ox, rackH, oz+0.04, rackW+0.32, rackD+0.48, 0.32)
}

// --- Preset 6: vending-machine ---

func izkyBuildVendingMachine(bs *izkyBuilderSet, ox, oz float64, rng *izkyRNG) {
	w := 1.12
	d := 0.78
	h := 1.90
	footH := 0.04

	// Four low leveling feet resting on y = 0
	for _, fx := range []float64{ox - w*0.42, ox + w*0.42} {
		for _, fz := range []float64{oz - d*0.40, oz + d*0.40} {
			izkyAddCylinder(&bs.iron, fx, fz, 0, footH, 0.035, 0.032, 8, true, true)
		}
	}

	// Main painted steel cabinet
	izkyAddCenteredBox(&bs.vendingSteel, ox, footH, oz-0.03, w, h-footH, d-0.06)
	// Side dark trim frames & top glowing header fascia
	izkyAddCenteredBox(&bs.iron, ox-w*0.5-0.012, footH+0.02, oz, 0.028, h-footH-0.04, d-0.04)
	izkyAddCenteredBox(&bs.iron, ox+w*0.5+0.012, footH+0.02, oz, 0.028, h-footH-0.04, d-0.04)
	izkyAddCenteredBox(&bs.lacquer, ox, h-0.18, oz+d*0.5-0.02, w-0.02, 0.16, 0.04)
	izkyAddCenteredBox(&bs.neon, ox, h-0.15, oz+d*0.5+0.005, w-0.18, 0.09, 0.02)

	// Upper illuminated product display window (recessed)
	dispBot := 0.88
	dispTop := 1.66
	dispW := w - 0.12
	// Luminous backlit rear panel inside showcase
	izkyAddCenteredBox(&bs.neon, ox, dispBot+0.02, oz+d*0.5-0.14, dispW-0.04, dispTop-dispBot-0.04, 0.02)
	// Three horizontal product shelves + rows of drink cans & bottles
	shelfYs := []float64{0.94, 1.18, 1.42}
	for si, sy := range shelfYs {
		izkyAddCenteredBox(&bs.iron, ox, sy-0.012, oz+d*0.5-0.08, dispW-0.04, 0.014, 0.12)
		cans := 8
		for c := 0; c < cans; c++ {
			cx := ox - dispW*0.42 + dispW*0.84*float64(c)/float64(cans-1)
			canH := 0.115 + rng.RangeF(0.0, 0.035)
			canR := 0.028
			var target *izkyMeshBuilder
			switch (si*3 + c) % 4 {
			case 0:
				target = &bs.lacquer
			case 1:
				target = &bs.noren
			case 2:
				target = &bs.ceramic
			default:
				target = &bs.hinoki
			}
			izkyAddCylinder(target, cx, oz+d*0.5-0.07, sy, sy+canH, canR, canR, 8, true, true)
			// Illuminated selection push button below each product
			izkyAddCenteredBox(&bs.neon, cx, sy-0.042, oz+d*0.5+0.005, 0.055, 0.024, 0.018)
		}
	}
	// Front protective glass pane over display showcase
	izkyAddCenteredBox(&bs.glass, ox, dispBot, oz+d*0.5-0.015, dispW, dispTop-dispBot, 0.018)

	// Middle control panel: coin slot, bill acceptor, digital LED readout, return lever
	izkyAddCenteredBox(&bs.iron, ox+0.26, 0.62, oz+d*0.5-0.01, 0.34, 0.22, 0.04)
	izkyAddCenteredBox(&bs.neon, ox+0.22, 0.74, oz+d*0.5+0.015, 0.14, 0.055, 0.015)
	izkyAddCenteredBox(&bs.vendingSteel, ox+0.36, 0.70, oz+d*0.5+0.015, 0.06, 0.08, 0.018)
	// Decorative glowing brand stripe on left middle panel
	izkyAddCenteredBox(&bs.lacquer, ox-0.18, 0.64, oz+d*0.5-0.01, 0.44, 0.18, 0.025)

	// Lower recessed glowing dispensing bay
	bayBot := 0.16
	bayH := 0.36
	izkyAddCenteredBox(&bs.iron, ox, bayBot, oz+d*0.5-0.04, w-0.16, bayH, 0.10)
	// Glowing ceiling strip inside dispensing bay + translucent push flap
	izkyAddCenteredBox(&bs.neon, ox, bayBot+bayH-0.04, oz+d*0.5-0.03, w-0.24, 0.03, 0.06)
	izkyAddCenteredBox(&bs.glass, ox, bayBot+0.06, oz+d*0.5-0.01, w-0.22, bayH-0.12, 0.016)
}

// --- Preset 7: tatami-booth ---

func izkyBuildTatamiBooth(bs *izkyBuilderSet, rng *izkyRNG) {
	platW := 2.65
	platD := 2.25
	platH := 0.18

	// Raised cedar koagari platform resting on y = 0
	izkyAddCenteredBox(&bs.cedar, 0, 0, 0, platW, platH, platD)
	// Two woven tatami mats inset on top with dark cloth border hems
	matW := (platW - 0.22) * 0.5
	matD := platD - 0.22
	for _, sign := range []float64{-1, 1} {
		mx := sign * (matW*0.5 + 0.02)
		izkyAddCenteredBox(&bs.noren, mx, platH-0.005, 0, matW+0.03, 0.022, matD+0.03)
		izkyAddCenteredBox(&bs.tatami, mx, platH+0.004, 0, matW-0.04, 0.022, matD-0.04)
	}
	// Front wooden step block
	izkyAddCenteredBox(&bs.cedar, 0, 0, platD*0.5+0.14, 0.85, 0.09, 0.26)

	// Low lacquered chabudai dining table centered on tatami
	tabW := 1.18
	tabD := 0.78
	tabH := 0.36
	tabTopY := platH + 0.026 + tabH
	izkyAddCenteredBox(&bs.lacquer, 0, tabTopY-0.048, 0, tabW, 0.048, tabD)
	// Recessed apron frame under tabletop
	izkyAddCenteredBox(&bs.cedar, 0, tabTopY-0.095, 0, tabW-0.14, 0.05, tabD-0.14)
	// Four tapered lacquered legs resting on tatami
	for _, lx := range []float64{-tabW*0.5 + 0.10, tabW*0.5 - 0.10} {
		for _, lz := range []float64{-tabD*0.5 + 0.10, tabD*0.5 - 0.10} {
			izkyAddCylinder(&bs.lacquer, lx, lz, platH+0.025, tabTopY-0.045, 0.026, 0.036, 8, true, true)
		}
	}

	// Tabletop izakaya dishes & sake set
	izkyAddSakeSet(bs, -0.22, tabTopY, -0.06)
	izkyAddBowl(bs, 0.24, tabTopY, 0.08, 0.095, 0.072, true, 0.25)
	izkyAddBowl(bs, -0.26, tabTopY, 0.16, 0.088, 0.066, false, 0)
	izkyAddCenteredBox(&bs.ceramic, 0.12, tabTopY, -0.18, 0.22, 0.024, 0.14)

	// Four plump floor cushions (zabuton) around the chabudai
	cushions := [][3]float64{
		{-0.32, platH + 0.025, 0.66},
		{0.32, platH + 0.025, 0.66},
		{-0.32, platH + 0.025, -0.66},
		{0.32, platH + 0.025, -0.66},
	}
	for _, c := range cushions {
		yaw := rng.Signed(0.14)
		izkyAddRotBox(&bs.noren, c[0], c[1]+0.042, c[2], 0.48, 0.084, 0.48, yaw)
		izkyAddRotBox(&bs.lacquer, c[0], c[1]+0.086, c[2], 0.40, 0.016, 0.40, yaw)
	}

	// Rear & left-side translucent shoji privacy divider screen
	scrH := 1.65
	// Rear screen along -Z edge
	izkyAddCenteredBox(&bs.cedar, 0, platH, -platD*0.5+0.04, platW-0.06, 0.34, 0.055)
	izkyAddCenteredBox(&bs.lanternCrm, 0, platH+0.34, -platD*0.5+0.04, platW-0.14, scrH-0.38, 0.022)
	izkyAddCenteredBox(&bs.cedar, 0, platH+scrH-0.05, -platD*0.5+0.04, platW-0.04, 0.055, 0.065)
	for v := 0; v <= 6; v++ {
		vx := -(platW-0.08)*0.5 + (platW-0.08)*float64(v)/6.0
		izkyAddCenteredBox(&bs.cedar, vx, platH, -platD*0.5+0.04, 0.032, scrH, 0.055)
	}
	for h := 1; h <= 5; h++ {
		hy := platH + 0.34 + (scrH-0.38)*float64(h)/5.0
		izkyAddCenteredBox(&bs.cedar, 0, hy-0.012, -platD*0.5+0.04, platW-0.08, 0.024, 0.045)
	}

	// Left-side shoji divider wing along -X edge
	izkyAddCenteredBox(&bs.cedar, -platW*0.5+0.04, platH, -0.15, 0.055, 0.34, platD*0.78)
	izkyAddCenteredBox(&bs.lanternCrm, -platW*0.5+0.04, platH+0.34, -0.15, 0.022, scrH-0.38, platD*0.74)
	izkyAddCenteredBox(&bs.cedar, -platW*0.5+0.04, platH+scrH-0.05, -0.15, 0.065, 0.055, platD*0.80)
	for v := 0; v <= 4; v++ {
		vz := -0.15 - platD*0.38 + platD*0.76*float64(v)/4.0
		izkyAddCenteredBox(&bs.cedar, -platW*0.5+0.04, platH, vz, 0.055, scrH, 0.032)
	}
	for h := 1; h <= 5; h++ {
		hy := platH + 0.34 + (scrH-0.38)*float64(h)/5.0
		izkyAddCenteredBox(&bs.cedar, -platW*0.5+0.04, hy-0.012, -0.15, 0.045, 0.024, platD*0.76)
	}
}

// --- Preset 8: izakaya-alley (curated vignette) ---

func izkyBuildIzakayaAlley(bs *izkyBuilderSet, rng *izkyRNG) {
	alleyW := 9.40
	alleyD := 7.20

	// Wet stone/asphalt alley paving base resting on y = 0 + raised stone curbs
	izkyAddCenteredBox(&bs.paving, 0, 0, 0, alleyW, 0.06, alleyD)
	izkyAddCenteredBox(&bs.paving, 0, 0.06, -alleyD*0.5+0.42, alleyW, 0.08, 0.84)
	izkyAddCenteredBox(&bs.paving, 0, 0.06, alleyD*0.5-0.32, alleyW, 0.06, 0.64)
	// Drainage grate strip down center of alley
	for i := 0; i < 10; i++ {
		gx := -alleyW*0.42 + alleyW*0.84*float64(i)/9.0
		izkyAddCenteredBox(&bs.iron, gx, 0.055, 0.25, 0.52, 0.016, 0.22)
	}

	// 1. Noren izakaya entrance facade along rear-left
	izkyBuildNorenArch(bs, -1.65, -2.55, rng)

	// 2. Sake barrel display wall flanking the entrance on the far left
	izkyBuildSakeWall(bs, -3.55, -0.35, rng)

	// 3. Illuminated Japanese drink vending machine tucked beside the doorway
	izkyBuildVendingMachine(bs, 0.68, -2.35, rng)

	// 4. Ramen yatai cart parked on the right side of the alley
	izkyBuildRamenYatai(bs, 2.75, 0.55, rng)

	// 5. Overhead lantern cluster spanning across the alleyway
	izkyBuildLanternCluster(bs, -0.20, 0.65, 6.40, 3.65, rng)

	// Extra alley atmosphere: stacked wooden bottle crates & standing neon alley sign
	izkyAddCenteredBox(&bs.cedar, 1.55, 0.06, -2.15, 0.42, 0.34, 0.34)
	izkyAddCenteredBox(&bs.cedar, 1.57, 0.40, -2.14, 0.40, 0.34, 0.34)
	// Tall neon vertical blade sign mounted near doorway
	izkyAddCenteredBox(&bs.iron, 0.02, 2.35, -2.05, 0.08, 1.35, 0.08)
	izkyAddCenteredBox(&bs.cedar, 0.02, 2.45, -1.78, 0.14, 1.18, 0.42)
	izkyAddCenteredBox(&bs.neon, 0.02, 2.50, -1.78, 0.16, 1.06, 0.34)
}

func izkyScaleAndGround(bs *izkyBuilderSet, sx, sy, sz float64) {
	all := izkyAllBuilders(bs)
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	hasAny := false

	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz
	for _, b := range all {
		for i := range b.Pos {
			x := float64(b.Pos[i].X) * sx
			y := float64(b.Pos[i].Y) * sy
			z := float64(b.Pos[i].Z) * sz
			b.Pos[i] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}

			nx := float64(b.Nrm[i].X) * invSX
			ny := float64(b.Nrm[i].Y) * invSY
			nz := float64(b.Nrm[i].Z) * invSZ
			nn := izkyVecNorm([3]float64{nx, ny, nz})
			b.Nrm[i] = math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])}

			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if z < minZ {
				minZ = z
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
			if z > maxZ {
				maxZ = z
			}
			hasAny = true
		}
	}
	if !hasAny {
		return
	}

	shiftX := -0.5 * (minX + maxX)
	shiftY := -minY
	shiftZ := -0.5 * (minZ + maxZ)
	for _, b := range all {
		for i := range b.Pos {
			b.Pos[i].X = float32(float64(b.Pos[i].X) + shiftX)
			b.Pos[i].Y = float32(float64(b.Pos[i].Y) + shiftY)
			b.Pos[i].Z = float32(float64(b.Pos[i].Z) + shiftZ)
		}
	}
}

// BuildIzakaya builds a procedural Japanese izakaya, ramen yatai, or night alleyway prop
// resting flush on y = 0 with deterministic geometry, clean UVs, outward unit normals,
// tangents, and multi-material PBR slots.
func BuildIzakaya(opts IzakayaOptions) (*scenemodel.Built, IzakayaReport, error) {
	norm, err := izkyResolveOptions(opts)
	if err != nil {
		return nil, IzakayaReport{}, err
	}

	rng := izkyNewRNG(norm.seed)
	var bs izkyBuilderSet

	switch norm.preset {
	case IzakayaTypeRamenYatai:
		izkyBuildRamenYatai(&bs, 0, 0, rng)
	case IzakayaTypeSushiCounter:
		izkyBuildSushiCounter(&bs, rng)
	case IzakayaTypeNorenArch:
		izkyBuildNorenArch(&bs, 0, 0, rng)
	case IzakayaTypeLanternCluster:
		izkyBuildLanternCluster(&bs, 0, 0, 3.20, 3.45, rng)
	case IzakayaTypeSakeWall:
		izkyBuildSakeWall(&bs, 0, 0, rng)
	case IzakayaTypeVendingMachine:
		izkyBuildVendingMachine(&bs, 0, 0, rng)
	case IzakayaTypeTatamiBooth:
		izkyBuildTatamiBooth(&bs, rng)
	case IzakayaTypeIzakayaAlley:
		izkyBuildIzakayaAlley(&bs, rng)
	default:
		return nil, IzakayaReport{}, fmt.Errorf("scene: unsupported izakaya type %q", norm.preset)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth
	izkyScaleAndGround(&bs, sx, sy, sz)

	pal := norm.palette
	type izkySlot struct {
		name      string
		b         *izkyMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}
	slots := []izkySlot{
		{"hinoki_wood", &bs.hinoki, pal.hinoki, 0.54, 0.00, math3d.Vec3{}},
		{"cedar_timber", &bs.cedar, pal.cedar, 0.72, 0.00, math3d.Vec3{}},
		{"roof_shingle", &bs.shingle, pal.shingle, 0.56, 0.06, math3d.Vec3{}},
		{"noren_cloth", &bs.noren, pal.noren, 0.88, 0.00, math3d.Vec3{}},
		{"crimson_lacquer", &bs.lacquer, pal.lacquer, 0.22, 0.05, math3d.Vec3{}},
		{"straw_cask", &bs.straw, pal.straw, 0.90, 0.00, math3d.Vec3{}},
		{"dark_iron", &bs.iron, pal.iron, 0.38, 0.82, math3d.Vec3{}},
		{"vending_steel", &bs.vendingSteel, pal.vendingSteel, 0.30, 0.65, math3d.Vec3{}},
		{"display_glass", &bs.glass, pal.glass, 0.08, 0.15, math3d.Vec3{}},
		{"woven_tatami", &bs.tatami, pal.tatami, 0.86, 0.00, math3d.Vec3{}},
		{"ceramic_ware", &bs.ceramic, pal.ceramic, 0.24, 0.04, math3d.Vec3{}},
		{"lantern_red", &bs.lanternRed, pal.lanternRed, 0.42, 0.00, pal.lanternRedEm},
		{"lantern_cream", &bs.lanternCrm, pal.lanternCrm, 0.44, 0.00, pal.lanternCrmEm},
		{"neon_sign", &bs.neon, pal.neonBase, 0.20, 0.05, pal.neonEmit},
		{"alley_paving", &bs.paving, pal.paving, pal.pavingRough, 0.05, math3d.Vec3{}},
	}

	var (
		parts       []scenemodel.Part
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasUVs      = true
		hasTangents = true
		hasEmissive = false
		nextID      = uint32(1)
	)
	bounds := scenecore4.Box{
		Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
		Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
	}

	for _, sl := range slots {
		if len(sl.b.Pos) == 0 || len(sl.b.Idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.b.Pos,
			Normals:   sl.b.Nrm,
			UVs:       sl.b.Uv,
			Indices:   sl.b.Idx,
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, IzakayaReport{}, fmt.Errorf("scene: izakaya %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, IzakayaReport{}, fmt.Errorf("scene: izakaya %q produced no geometry", norm.preset)
	}

	nodeName := "izakaya_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, IzakayaReport{}, err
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

	report := IzakayaReport{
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

// BuildIzakayaSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated Japanese
// izakaya or night alleyway GLB asset under atmospheric night lighting with hero camera framing.
func BuildIzakayaSceneDoc(glbRelPath string, report IzakayaReport) *sceneformat.SceneDoc {
	_, pal, err := izkyResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = izkyResolveStyle(DefaultIzakayaStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.0, radius*2.55)

	az := 0.42
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.65, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := izkyLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(120.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.84)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "izakaya_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    izkyRoundF32(camX),
			Y:    izkyRoundF32(camY),
			PosZ: izkyRoundF32(camZ),
			RotX: izkyRoundF32(camPitch),
			RotY: izkyRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "alley_key",
			Name: "Alleyway Key Light",
			X:    izkyRoundF32(cx - dist*0.68),
			Y:    izkyRoundF32(cy + dist*1.05),
			PosZ: izkyRoundF32(cz + dist*0.62),
			RotX: -0.70,
			RotY: -0.58,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "neon_rim",
			Name: "Night Alley Rim",
			X:    izkyRoundF32(cx + dist*0.80),
			Y:    izkyRoundF32(cy + dist*0.48),
			PosZ: izkyRoundF32(cz - dist*0.80),
			RotX: -0.34,
			RotY: 2.38,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "chochin_glow",
			Name: "Chochin Lantern Warmth",
			X:    izkyRoundF32(cx + spanX*0.22),
			Y:    izkyRoundF32(max(0.85, spanY*0.62)),
			PosZ: izkyRoundF32(cz + spanZ*0.36),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     izkyRoundF32(max(5.5, radius*3.2)),
			},
		},
		{
			ID:    modelID,
			Name:  "Izakaya " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Japanese Izakaya - " + report.Type,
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
				HeightFalloff: 0.26,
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

// BuildIzakayaSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated Japanese izakaya or night alleyway asset.
func BuildIzakayaSceneYAML(glbRelPath string, report IzakayaReport) ([]byte, error) {
	doc := BuildIzakayaSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate izakaya scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode izakaya scene: %w", err)
	}
	return raw, nil
}

func izkyLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(izkyClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func izkyRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
