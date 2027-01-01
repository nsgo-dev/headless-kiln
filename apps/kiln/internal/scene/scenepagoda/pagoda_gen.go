package scenepagoda

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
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

// Supported procedural East-Asian pagoda, zen garden, and tea house preset types for BuildPagoda.
const (
	PagodaTypeTieredPagoda   = "tiered-pagoda"
	PagodaTypeStoneLantern   = "stone-lantern"
	PagodaTypeBambooFountain = "bamboo-fountain"
	PagodaTypeTeaPavilion    = "tea-pavilion"
	PagodaTypeMoonBridge     = "moon-bridge"
	PagodaTypeZenGarden      = "zen-garden"
	PagodaTypeIncenseCenser  = "incense-censer"
	PagodaTypeZenCourtyard   = "zen-courtyard"
)

// Supported architectural and atmospheric styles for BuildPagoda.
const (
	PagodaStyleVermilionClassic = "vermilion-classic"
	PagodaStyleCedarZen         = "cedar-zen"
	PagodaStyleAutumnGold       = "autumn-gold"
	PagodaStyleMistJade         = "mist-jade"
)

// Defaults for procedural pagoda and zen garden generation.
const (
	DefaultPagodaType  = PagodaTypeTieredPagoda
	DefaultPagodaStyle = PagodaStyleVermilionClassic
	DefaultPagodaSeed  = int64(1)
)

// PagodaTypes returns all 8 supported pagoda and zen garden presets in canonical order.
func PagodaTypes() []string {
	return []string{
		PagodaTypeTieredPagoda,
		PagodaTypeStoneLantern,
		PagodaTypeBambooFountain,
		PagodaTypeTeaPavilion,
		PagodaTypeMoonBridge,
		PagodaTypeZenGarden,
		PagodaTypeIncenseCenser,
		PagodaTypeZenCourtyard,
	}
}

// PagodaStyles returns all 4 supported material and lighting styles in canonical order.
func PagodaStyles() []string {
	return []string{
		PagodaStyleVermilionClassic,
		PagodaStyleCedarZen,
		PagodaStyleAutumnGold,
		PagodaStyleMistJade,
	}
}

// PagodaOptions configures procedural East-Asian pagoda, zen garden, and tea house prop
// generation. Generated assets rest flush on y = 0 with deterministic geometry, clean UVs,
// outward unit normals, tangents, and multi-material PBR slots.
type PagodaOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// PagodaReport summarizes a generated procedural pagoda or zen garden asset.
type PagodaReport struct {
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

type pgdaDims struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func pgdaDefaultDims(preset string) (pgdaDims, bool) {
	switch preset {
	case PagodaTypeTieredPagoda:
		return pgdaDims{Width: 6.40, Depth: 6.40, Height: 11.20}, true
	case PagodaTypeStoneLantern:
		return pgdaDims{Width: 1.15, Depth: 1.15, Height: 2.30}, true
	case PagodaTypeBambooFountain:
		return pgdaDims{Width: 1.65, Depth: 1.45, Height: 1.25}, true
	case PagodaTypeTeaPavilion:
		return pgdaDims{Width: 5.40, Depth: 4.80, Height: 4.20}, true
	case PagodaTypeMoonBridge:
		return pgdaDims{Width: 2.40, Depth: 6.40, Height: 2.35}, true
	case PagodaTypeZenGarden:
		return pgdaDims{Width: 5.60, Depth: 4.20, Height: 1.10}, true
	case PagodaTypeIncenseCenser:
		return pgdaDims{Width: 1.35, Depth: 1.35, Height: 1.75}, true
	case PagodaTypeZenCourtyard:
		return pgdaDims{Width: 15.00, Depth: 14.00, Height: 11.40}, true
	default:
		return pgdaDims{}, false
	}
}

type pgdaPalette struct {
	vermilion   math3d.Vec4
	cedar       math3d.Vec4
	roofTile    math3d.Vec4
	granite     math3d.Vec4
	bamboo      math3d.Vec4
	gravel      math3d.Vec4
	moss        math3d.Vec4
	bronze      math3d.Vec4
	shojiBase   math3d.Vec4
	shojiEmit   math3d.Vec3
	tatami      math3d.Vec4
	lanternBase math3d.Vec4
	lanternEmit math3d.Vec3
	emberBase   math3d.Vec4
	emberEmit   math3d.Vec3
	water       math3d.Vec4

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

func pgdaResolveStyle(style string) (string, pgdaPalette, error) {
	s := strings.ToLower(strings.TrimSpace(style))
	if s == "" {
		s = DefaultPagodaStyle
	}
	switch s {
	case PagodaStyleVermilionClassic:
		return s, pgdaPalette{
			vermilion:   math3d.Vec4{X: 0.72, Y: 0.12, Z: 0.08, W: 1.0},
			cedar:       math3d.Vec4{X: 0.24, Y: 0.15, Z: 0.10, W: 1.0},
			roofTile:    math3d.Vec4{X: 0.17, Y: 0.19, Z: 0.22, W: 1.0},
			granite:     math3d.Vec4{X: 0.52, Y: 0.52, Z: 0.50, W: 1.0},
			bamboo:      math3d.Vec4{X: 0.34, Y: 0.50, Z: 0.21, W: 1.0},
			gravel:      math3d.Vec4{X: 0.80, Y: 0.78, Z: 0.74, W: 1.0},
			moss:        math3d.Vec4{X: 0.22, Y: 0.42, Z: 0.19, W: 1.0},
			bronze:      math3d.Vec4{X: 0.62, Y: 0.49, Z: 0.25, W: 1.0},
			shojiBase:   math3d.Vec4{X: 0.96, Y: 0.92, Z: 0.82, W: 1.0},
			shojiEmit:   math3d.Vec3{X: 0.58, Y: 0.44, Z: 0.22},
			tatami:      math3d.Vec4{X: 0.72, Y: 0.68, Z: 0.46, W: 1.0},
			lanternBase: math3d.Vec4{X: 1.00, Y: 0.88, Z: 0.62, W: 1.0},
			lanternEmit: math3d.Vec3{X: 2.10, Y: 1.42, Z: 0.55},
			emberBase:   math3d.Vec4{X: 0.96, Y: 0.36, Z: 0.12, W: 1.0},
			emberEmit:   math3d.Vec3{X: 2.40, Y: 0.85, Z: 0.22},
			water:       math3d.Vec4{X: 0.11, Y: 0.24, Z: 0.26, W: 1.0},
			skyZenith:   "#3d6ea8",
			skyHorizon:  "#ebd9cf",
			skyGround:   "#585d50",
			ambientHex:  "#c2c8d2",
			fogHex:      "#e5d8d0",
			keyHex:      "#fff0d6",
			rimHex:      "#e4c2b8",
			pointHex:    "#ffba66",
			ambInt:      0.46,
			iblInt:      0.52,
			keyInt:      2.30,
			rimInt:      0.66,
			pointInt:    1.45,
			fogDensity:  0.011,
			exposure:    1.02,
		}, nil
	case PagodaStyleCedarZen:
		return s, pgdaPalette{
			vermilion:   math3d.Vec4{X: 0.42, Y: 0.25, Z: 0.16, W: 1.0},
			cedar:       math3d.Vec4{X: 0.28, Y: 0.21, Z: 0.15, W: 1.0},
			roofTile:    math3d.Vec4{X: 0.24, Y: 0.26, Z: 0.25, W: 1.0},
			granite:     math3d.Vec4{X: 0.56, Y: 0.57, Z: 0.55, W: 1.0},
			bamboo:      math3d.Vec4{X: 0.42, Y: 0.49, Z: 0.27, W: 1.0},
			gravel:      math3d.Vec4{X: 0.84, Y: 0.83, Z: 0.80, W: 1.0},
			moss:        math3d.Vec4{X: 0.19, Y: 0.35, Z: 0.18, W: 1.0},
			bronze:      math3d.Vec4{X: 0.44, Y: 0.41, Z: 0.30, W: 1.0},
			shojiBase:   math3d.Vec4{X: 0.94, Y: 0.92, Z: 0.86, W: 1.0},
			shojiEmit:   math3d.Vec3{X: 0.42, Y: 0.36, Z: 0.24},
			tatami:      math3d.Vec4{X: 0.68, Y: 0.66, Z: 0.50, W: 1.0},
			lanternBase: math3d.Vec4{X: 0.98, Y: 0.89, Z: 0.70, W: 1.0},
			lanternEmit: math3d.Vec3{X: 1.65, Y: 1.24, Z: 0.62},
			emberBase:   math3d.Vec4{X: 0.92, Y: 0.34, Z: 0.14, W: 1.0},
			emberEmit:   math3d.Vec3{X: 1.95, Y: 0.72, Z: 0.24},
			water:       math3d.Vec4{X: 0.14, Y: 0.22, Z: 0.22, W: 1.0},
			skyZenith:   "#5b7285",
			skyHorizon:  "#dce0dc",
			skyGround:   "#5b6058",
			ambientHex:  "#c8cfc8",
			fogHex:      "#d9deda",
			keyHex:      "#f5efe4",
			rimHex:      "#c2cfc4",
			pointHex:    "#f2be7a",
			ambInt:      0.52,
			iblInt:      0.56,
			keyInt:      2.05,
			rimInt:      0.58,
			pointInt:    1.20,
			fogDensity:  0.015,
			exposure:    1.00,
		}, nil
	case PagodaStyleAutumnGold:
		return s, pgdaPalette{
			vermilion:   math3d.Vec4{X: 0.66, Y: 0.16, Z: 0.07, W: 1.0},
			cedar:       math3d.Vec4{X: 0.27, Y: 0.14, Z: 0.08, W: 1.0},
			roofTile:    math3d.Vec4{X: 0.27, Y: 0.20, Z: 0.15, W: 1.0},
			granite:     math3d.Vec4{X: 0.55, Y: 0.50, Z: 0.43, W: 1.0},
			bamboo:      math3d.Vec4{X: 0.56, Y: 0.50, Z: 0.20, W: 1.0},
			gravel:      math3d.Vec4{X: 0.79, Y: 0.73, Z: 0.63, W: 1.0},
			moss:        math3d.Vec4{X: 0.38, Y: 0.39, Z: 0.16, W: 1.0},
			bronze:      math3d.Vec4{X: 0.78, Y: 0.58, Z: 0.22, W: 1.0},
			shojiBase:   math3d.Vec4{X: 0.98, Y: 0.90, Z: 0.74, W: 1.0},
			shojiEmit:   math3d.Vec3{X: 0.88, Y: 0.56, Z: 0.20},
			tatami:      math3d.Vec4{X: 0.76, Y: 0.66, Z: 0.38, W: 1.0},
			lanternBase: math3d.Vec4{X: 1.00, Y: 0.84, Z: 0.52, W: 1.0},
			lanternEmit: math3d.Vec3{X: 2.55, Y: 1.54, Z: 0.46},
			emberBase:   math3d.Vec4{X: 1.00, Y: 0.40, Z: 0.10, W: 1.0},
			emberEmit:   math3d.Vec3{X: 2.80, Y: 1.02, Z: 0.22},
			water:       math3d.Vec4{X: 0.16, Y: 0.20, Z: 0.18, W: 1.0},
			skyZenith:   "#3c4e72",
			skyHorizon:  "#e6a265",
			skyGround:   "#523c2a",
			ambientHex:  "#cfa982",
			fogHex:      "#dfa978",
			keyHex:      "#ffc074",
			rimHex:      "#db6f42",
			pointHex:    "#ff9f40",
			ambInt:      0.42,
			iblInt:      0.48,
			keyInt:      2.40,
			rimInt:      0.74,
			pointInt:    1.80,
			fogDensity:  0.014,
			exposure:    1.04,
		}, nil
	case PagodaStyleMistJade:
		return s, pgdaPalette{
			vermilion:   math3d.Vec4{X: 0.56, Y: 0.19, Z: 0.17, W: 1.0},
			cedar:       math3d.Vec4{X: 0.18, Y: 0.17, Z: 0.16, W: 1.0},
			roofTile:    math3d.Vec4{X: 0.22, Y: 0.38, Z: 0.34, W: 1.0},
			granite:     math3d.Vec4{X: 0.54, Y: 0.58, Z: 0.59, W: 1.0},
			bamboo:      math3d.Vec4{X: 0.24, Y: 0.48, Z: 0.36, W: 1.0},
			gravel:      math3d.Vec4{X: 0.80, Y: 0.84, Z: 0.84, W: 1.0},
			moss:        math3d.Vec4{X: 0.16, Y: 0.40, Z: 0.30, W: 1.0},
			bronze:      math3d.Vec4{X: 0.38, Y: 0.54, Z: 0.46, W: 1.0},
			shojiBase:   math3d.Vec4{X: 0.94, Y: 0.94, Z: 0.88, W: 1.0},
			shojiEmit:   math3d.Vec3{X: 0.72, Y: 0.60, Z: 0.36},
			tatami:      math3d.Vec4{X: 0.64, Y: 0.68, Z: 0.54, W: 1.0},
			lanternBase: math3d.Vec4{X: 0.98, Y: 0.92, Z: 0.72, W: 1.0},
			lanternEmit: math3d.Vec3{X: 2.25, Y: 1.72, Z: 0.82},
			emberBase:   math3d.Vec4{X: 0.96, Y: 0.42, Z: 0.18, W: 1.0},
			emberEmit:   math3d.Vec3{X: 2.30, Y: 0.92, Z: 0.30},
			water:       math3d.Vec4{X: 0.10, Y: 0.28, Z: 0.29, W: 1.0},
			skyZenith:   "#345463",
			skyHorizon:  "#c4dbd6",
			skyGround:   "#425753",
			ambientHex:  "#b2ccc7",
			fogHex:      "#c7dcd7",
			keyHex:      "#e5f4f0",
			rimHex:      "#8ec4b8",
			pointHex:    "#ffc978",
			ambInt:      0.48,
			iblInt:      0.54,
			keyInt:      2.10,
			rimInt:      0.68,
			pointInt:    1.65,
			fogDensity:  0.020,
			exposure:    1.01,
		}, nil
	default:
		return "", pgdaPalette{}, fmt.Errorf("scene: unsupported pagoda style %q (want one of: %s)", style, strings.Join(PagodaStyles(), ", "))
	}
}

type pgdaResolvedOpts struct {
	preset  string
	style   string
	palette pgdaPalette
	width   float64
	depth   float64
	height  float64
	defDims pgdaDims
	seed    int64
}

func pgdaIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func pgdaResolveOptions(opts PagodaOptions) (pgdaResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultPagodaType
	}
	defs, ok := pgdaDefaultDims(preset)
	if !ok {
		return pgdaResolvedOpts{}, fmt.Errorf("scene: unsupported pagoda type %q (want one of: %s)", opts.Type, strings.Join(PagodaTypes(), ", "))
	}
	style, pal, err := pgdaResolveStyle(opts.Style)
	if err != nil {
		return pgdaResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	}
	if !pgdaIsPosFinite(w) {
		return pgdaResolvedOpts{}, fmt.Errorf("scene: pagoda width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	}
	if !pgdaIsPosFinite(d) {
		return pgdaResolvedOpts{}, fmt.Errorf("scene: pagoda depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defs.Height
	}
	if !pgdaIsPosFinite(h) {
		return pgdaResolvedOpts{}, fmt.Errorf("scene: pagoda height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultPagodaSeed
	}

	return pgdaResolvedOpts{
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

// pgdaRNG is a deterministic xorshift64* PRNG for pagoda asset generation.
type pgdaRNG struct {
	state uint64
}

func pgdaNewRNG(seed int64) *pgdaRNG {
	s := uint64(seed) ^ 0x5041474f44415a45
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &pgdaRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *pgdaRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *pgdaRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *pgdaRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

func (r *pgdaRNG) Signed(amp float64) float64 {
	return (r.Unit()*2.0 - 1.0) * amp
}

func (r *pgdaRNG) IntN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// pgdaMeshBuilder accumulates geometry for one PBR material slot.
type pgdaMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type pgdaBuilderSet struct {
	vermilion pgdaMeshBuilder
	cedar     pgdaMeshBuilder
	roofTile  pgdaMeshBuilder
	granite   pgdaMeshBuilder
	bamboo    pgdaMeshBuilder
	gravel    pgdaMeshBuilder
	moss      pgdaMeshBuilder
	bronze    pgdaMeshBuilder
	shoji     pgdaMeshBuilder
	tatami    pgdaMeshBuilder
	lantern   pgdaMeshBuilder
	ember     pgdaMeshBuilder
	water     pgdaMeshBuilder
}

func pgdaAllBuilders(bs *pgdaBuilderSet) []*pgdaMeshBuilder {
	return []*pgdaMeshBuilder{
		&bs.vermilion,
		&bs.cedar,
		&bs.roofTile,
		&bs.granite,
		&bs.bamboo,
		&bs.gravel,
		&bs.moss,
		&bs.bronze,
		&bs.shoji,
		&bs.tatami,
		&bs.lantern,
		&bs.ember,
		&bs.water,
	}
}

func pgdaVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func pgdaVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func pgdaVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func pgdaVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func pgdaVecNorm(a [3]float64) [3]float64 {
	l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func pgdaClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (b *pgdaMeshBuilder) AddVertex(p, n [3]float64, u, v float64) uint32 {
	n = pgdaVecNorm(n)
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *pgdaMeshBuilder) AddTriFlat(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	e1 := pgdaVecSub(p1, p0)
	e2 := pgdaVecSub(p2, p0)
	cr := pgdaVecCross(e1, e2)
	if math.Sqrt(cr[0]*cr[0]+cr[1]*cr[1]+cr[2]*cr[2]) < 1e-10 {
		return
	}
	n := pgdaVecNorm(cr)
	i0 := b.AddVertex(p0, n, uv0[0], uv0[1])
	i1 := b.AddVertex(p1, n, uv1[0], uv1[1])
	i2 := b.AddVertex(p2, n, uv2[0], uv2[1])
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *pgdaMeshBuilder) AddQuadFlat(p0, p1, p2, p3 [3]float64, uvScale float64) {
	if uvScale <= 0 {
		uvScale = 1
	}
	w := math.Sqrt((p1[0]-p0[0])*(p1[0]-p0[0]) + (p1[1]-p0[1])*(p1[1]-p0[1]) + (p1[2]-p0[2])*(p1[2]-p0[2]))
	h := math.Sqrt((p3[0]-p0[0])*(p3[0]-p0[0]) + (p3[1]-p0[1])*(p3[1]-p0[1]) + (p3[2]-p0[2])*(p3[2]-p0[2]))
	uMax := max(0.05, w*uvScale)
	vMax := max(0.05, h*uvScale)
	b.AddTriFlat(p0, p1, p2, [2]float64{0, 0}, [2]float64{uMax, 0}, [2]float64{uMax, vMax})
	b.AddTriFlat(p0, p2, p3, [2]float64{0, 0}, [2]float64{uMax, vMax}, [2]float64{0, vMax})
}

// pgdaAddBox adds an axis-aligned box with min corner (x0,y0,z0) and max corner (x1,y1,z1).
func pgdaAddBox(b *pgdaMeshBuilder, x0, y0, z0, x1, y1, z1 float64) {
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

// pgdaAddCenteredBox adds an axis-aligned box centered in X/Z with bottom at y0 and height h.
func pgdaAddCenteredBox(b *pgdaMeshBuilder, cx, y0, cz, w, h, d float64) {
	pgdaAddBox(b, cx-w*0.5, y0, cz-d*0.5, cx+w*0.5, y0+h, cz+d*0.5)
}

// pgdaAddRotBox adds a box centered at (cx, cy, cz) rotated around Y by yawRad.
func pgdaAddRotBox(b *pgdaMeshBuilder, cx, cy, cz, w, h, d, yawRad float64) {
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

// pgdaAddCylinder adds a vertical tapered prism/cylinder centered at (cx, cz) from y0 to y1.
func pgdaAddCylinder(b *pgdaMeshBuilder, cx, cz, y0, y1, rBot, rTop float64, segs int, capBot, capTop bool) {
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

		n0 := pgdaVecNorm([3]float64{c0, slope, s0})
		n1 := pgdaVecNorm([3]float64{c1, slope, s1})
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		if rBot > 1e-6 && rTop > 1e-6 {
			v00 := b.AddVertex(p00, n0, u0, 0)
			v10 := b.AddVertex(p10, n1, u1, 0)
			v11 := b.AddVertex(p11, n1, u1, h)
			v01 := b.AddVertex(p01, n0, u0, h)
			b.Idx = append(b.Idx, v00, v11, v10, v00, v01, v11)
		} else if rBot > 1e-6 {
			// Cone pointing up
			apex := [3]float64{cx, y1, cz}
			nm := pgdaVecNorm([3]float64{0.5 * (c0 + c1), slope, 0.5 * (s0 + s1)})
			v0 := b.AddVertex(p00, n0, u0, 0)
			v1 := b.AddVertex(p10, n1, u1, 0)
			va := b.AddVertex(apex, nm, 0.5*(u0+u1), h)
			b.Idx = append(b.Idx, v0, va, v1)
		} else if rTop > 1e-6 {
			// Inverted cone
			apex := [3]float64{cx, y0, cz}
			nm := pgdaVecNorm([3]float64{0.5 * (c0 + c1), slope, 0.5 * (s0 + s1)})
			v0 := b.AddVertex(p01, n0, u0, h)
			v1 := b.AddVertex(p11, n1, u1, h)
			va := b.AddVertex(apex, nm, 0.5*(u0+u1), 0)
			b.Idx = append(b.Idx, va, v0, v1)
		}

		if capTop && rTop > 1e-6 {
			ctr := [3]float64{cx, y1, cz}
			b.AddTriFlat(ctr, p11, p01, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0})
		}
		if capBot && rBot > 1e-6 {
			ctr := [3]float64{cx, y0, cz}
			b.AddTriFlat(ctr, p00, p10, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1})
		}
	}
}

// pgdaAddTube adds a cylinder/tube between arbitrary 3D endpoints a and b with radii ra, rb.
func pgdaAddTube(b *pgdaMeshBuilder, pA, pB [3]float64, rA, rB float64, segs int, capEnds bool) {
	axis := pgdaVecSub(pB, pA)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < 1e-6 || segs < 3 {
		return
	}
	dir := pgdaVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := pgdaVecNorm(pgdaVecCross(ref, dir))
	vAxis := pgdaVecNorm(pgdaVecCross(dir, uAxis))

	ringPt := func(center [3]float64, rad, ang float64) ([3]float64, [3]float64) {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := pgdaVecAdd(pgdaVecScale(uAxis, ca), pgdaVecScale(vAxis, sa))
		return pgdaVecAdd(center, pgdaVecScale(radial, rad)), radial
	}

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		q00, n0 := ringPt(pA, rA, a0)
		q10, n1 := ringPt(pA, rA, a1)
		q11, _ := ringPt(pB, rB, a1)
		q01, _ := ringPt(pB, rB, a0)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		v00 := b.AddVertex(q00, n0, u0, 0)
		v10 := b.AddVertex(q10, n1, u1, 0)
		v11 := b.AddVertex(q11, n1, u1, length)
		v01 := b.AddVertex(q01, n0, u0, length)
		b.Idx = append(b.Idx, v00, v10, v11, v00, v11, v01)

		if capEnds {
			if rA > 1e-6 {
				b.AddTriFlat(pA, q10, q00, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)}, [2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)})
			}
			if rB > 1e-6 {
				b.AddTriFlat(pB, q01, q11, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)}, [2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)})
			}
		}
	}
}

// pgdaAddLathe adds a surface of revolution around the vertical axis at (cx, cz).
// profile is a list of [2]float64{radius, y} ordered from bottom to top.
func pgdaAddLathe(b *pgdaMeshBuilder, cx, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for k := 0; k < len(profile)-1; k++ {
		r0, y0 := profile[k][0], profile[k][1]
		r1, y1 := profile[k+1][0], profile[k+1][1]
		dy := y1 - y0
		dr := r1 - r0
		if math.Abs(dy) < 1e-7 && math.Abs(dr) < 1e-7 {
			continue
		}
		v0 := float64(k) / float64(len(profile)-1)
		v1 := float64(k+1) / float64(len(profile)-1)
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p00 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
			p10 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
			p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
			p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}

			// Outward normal for (r(t), y(t)) as t increases: (dy*cos, -dr, dy*sin)
			n0 := pgdaVecNorm([3]float64{dy * c0, -dr, dy * s0})
			n1 := pgdaVecNorm([3]float64{dy * c1, -dr, dy * s1})
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)

			if r0 > 1e-6 && r1 > 1e-6 {
				i00 := b.AddVertex(p00, n0, u0, v0)
				i10 := b.AddVertex(p10, n1, u1, v0)
				i11 := b.AddVertex(p11, n1, u1, v1)
				i01 := b.AddVertex(p01, n0, u0, v1)
				b.Idx = append(b.Idx, i00, i11, i10, i00, i01, i11)
			} else if r0 > 1e-6 {
				i00 := b.AddVertex(p00, n0, u0, v0)
				i10 := b.AddVertex(p10, n1, u1, v0)
				ia := b.AddVertex([3]float64{cx, y1, cz}, pgdaVecNorm([3]float64{0, 1, 0}), 0.5*(u0+u1), v1)
				b.Idx = append(b.Idx, i00, ia, i10)
			} else if r1 > 1e-6 {
				ia := b.AddVertex([3]float64{cx, y0, cz}, pgdaVecNorm([3]float64{0, -1, 0}), 0.5*(u0+u1), v0)
				i11 := b.AddVertex(p11, n1, u1, v1)
				i01 := b.AddVertex(p01, n0, u0, v1)
				b.Idx = append(b.Idx, ia, i01, i11)
			}
		}
	}
}

// pgdaAddBoulder adds a sculpted organic stone boulder centered at (cx, baseY, cz).
func pgdaAddBoulder(b *pgdaMeshBuilder, cx, baseY, cz, rx, ry, rz float64, rng *pgdaRNG) {
	latSegs, lonSegs := 7, 10
	p0 := rng.RangeF(0, 6.28)
	p1 := rng.RangeF(0, 6.28)
	p2 := rng.RangeF(0, 6.28)
	evalPt := func(lat, lon float64) [3]float64 {
		cl, sl := math.Cos(lat), math.Sin(lat)
		ca, sa := math.Cos(lon), math.Sin(lon)
		nx, ny, nz := cl*ca, sl, cl*sa
		// Deterministic multi-frequency rock facet modulation
		n := 1.0 +
			0.14*math.Sin(3.0*lon+p0)*cl +
			0.11*math.Cos(2.0*lat+2.0*lon+p1) +
			0.08*math.Sin(4.0*lat-3.0*lon+p2)
		y := baseY + ry*(0.85+0.92*ny*n)
		if y < baseY {
			y = baseY
		}
		return [3]float64{cx + rx*nx*n, y, cz + rz*nz*n}
	}
	for i := 0; i < latSegs; i++ {
		lat0 := -math.Pi*0.48 + math.Pi*0.96*float64(i)/float64(latSegs)
		lat1 := -math.Pi*0.48 + math.Pi*0.96*float64(i+1)/float64(latSegs)
		for j := 0; j < lonSegs; j++ {
			lon0 := 2 * math.Pi * float64(j) / float64(lonSegs)
			lon1 := 2 * math.Pi * float64(j+1) / float64(lonSegs)
			q00 := evalPt(lat0, lon0)
			q10 := evalPt(lat0, lon1)
			q11 := evalPt(lat1, lon1)
			q01 := evalPt(lat1, lon0)
			b.AddQuadFlat(q00, q01, q11, q10, 1.5)
		}
	}
}

// pgdaAddCurvedSquareRoof adds an East-Asian upturned curved-eave square/rectangular pagoda roof
// with ceramic tile slopes, underside soffit, corner hip ridges, and a top collar/ridge.
func pgdaAddCurvedSquareRoof(
	roof, timber, bronze *pgdaMeshBuilder,
	cx, cz, eaveY, topY float64,
	eaveHalfX, eaveHalfZ, topHalfX, topHalfZ float64,
	cornerLift float64,
) {
	rings := 5
	segsPerSide := 6
	thick := 0.085

	// Evaluate a point on one of the 4 sides (side 0:+Z, 1:+X, 2:-Z, 3:-X).
	// s in [0,1] from left corner to right corner; t in [0,1] from eave (0) to top (1).
	evalRoof := func(side int, s, t float64, yOff float64) [3]float64 {
		// Concave East-Asian roof curve: steeper near top, gentle flair near eaves
		curveY := math.Pow(t, 1.48)
		hx := eaveHalfX + (topHalfX-eaveHalfX)*math.Pow(t, 0.88)
		hz := eaveHalfZ + (topHalfZ-eaveHalfZ)*math.Pow(t, 0.88)

		u := s*2.0 - 1.0 // -1..1 along edge
		// Corner upturned eaves: strongest near u=±1 and t=0
		cornerWeight := (u * u) * (1.0 - t) * (1.0 - t)
		y := eaveY + (topY-eaveY)*curveY + cornerLift*cornerWeight + yOff

		// Slight outward flare at the corners
		flare := 1.0 + 0.06*cornerWeight
		var lx, lz float64
		switch side {
		case 0: // +Z
			lx, lz = u*hx*flare, hz*flare
		case 1: // +X
			lx, lz = hx*flare, -u*hz*flare
		case 2: // -Z
			lx, lz = -u*hx*flare, -hz*flare
		default: // -X
			lx, lz = -hx*flare, u*hz*flare
		}
		return [3]float64{cx + lx, y, cz + lz}
	}

	for side := 0; side < 4; side++ {
		for r := 0; r < rings; r++ {
			t0 := float64(r) / float64(rings)
			t1 := float64(r+1) / float64(rings)
			for c := 0; c < segsPerSide; c++ {
				s0 := float64(c) / float64(segsPerSide)
				s1 := float64(c+1) / float64(segsPerSide)

				// Top tile surface
				p00 := evalRoof(side, s0, t0, 0)
				p10 := evalRoof(side, s1, t0, 0)
				p11 := evalRoof(side, s1, t1, 0)
				p01 := evalRoof(side, s0, t1, 0)
				roof.AddQuadFlat(p00, p10, p11, p01, 1.2)

				// Underside timber soffit
				b00 := evalRoof(side, s0, t0, -thick)
				b10 := evalRoof(side, s1, t0, -thick)
				b11 := evalRoof(side, s1, t1, -thick)
				b01 := evalRoof(side, s0, t1, -thick)
				timber.AddQuadFlat(b10, b00, b01, b11, 1.0)

				// Eave fascia lip on outermost ring
				if r == 0 {
					roof.AddQuadFlat(b00, b10, p10, p00, 1.5)
				}
			}
		}

		// Decorative curved hip ridge along the left corner of each side (s=0)
		for r := 0; r < rings; r++ {
			t0 := float64(r) / float64(rings)
			t1 := float64(r+1) / float64(rings)
			q0 := evalRoof(side, 0, t0, 0.045)
			q1 := evalRoof(side, 0, t1, 0.045)
			pgdaAddTube(roof, q0, q1, 0.055, 0.045, 6, true)
		}
		// Small bronze wind-bell / corner tip ornament at each upturned eave corner
		tip := evalRoof(side, 0, 0, -0.04)
		pgdaAddCylinder(bronze, tip[0], tip[2], tip[1]-0.16, tip[1], 0.045, 0.025, 6, true, true)
	}

	// Cap top of roof collar if open
	if topHalfX > 0.05 && topHalfZ > 0.05 {
		pgdaAddCenteredBox(roof, cx, topY-0.06, cz, topHalfX*2.04, 0.12, topHalfZ*2.04)
	}
}

// pgdaBuildTieredPagoda builds a 3-to-5-tier curved-eave wooden pagoda with stone foundation,
// vermilion pillars, bracketed roofs, recessed shoji windows, balcony railings, and bronze spire.
func pgdaBuildTieredPagoda(bs *pgdaBuilderSet, rng *pgdaRNG, tiers int) {
	if tiers < 3 {
		tiers = 3
	}
	if tiers > 5 {
		tiers = 5
	}

	// Stepped granite foundation plinth
	pgdaAddCenteredBox(&bs.granite, 0, 0.0, 0, 5.80, 0.42, 5.80)
	pgdaAddCenteredBox(&bs.granite, 0, 0.42, 0, 5.20, 0.48, 5.20)
	pgdaAddCenteredBox(&bs.granite, 0, 0.90, 0, 4.70, 0.14, 4.70)

	// Front stone stairs (+Z)
	for st := 0; st < 4; st++ {
		sy := float64(st) * 0.24
		sz := 2.95 + float64(3-st)*0.26
		pgdaAddCenteredBox(&bs.granite, 0, sy, sz, 1.85, 0.24, 0.30)
	}
	// Flanking low granite stair cheeks
	pgdaAddBox(&bs.granite, -1.10, 0, 2.70, -0.92, 0.96, 3.85)
	pgdaAddBox(&bs.granite, 0.92, 0, 2.70, 1.10, 0.96, 3.85)

	curY := 1.04
	baseCore := 3.60
	tierH := 6.80 / float64(tiers)

	for t := 0; t < tiers; t++ {
		frac := float64(t) / float64(tiers)
		coreW := baseCore * (1.0 - 0.50*frac)
		eaveHalf := coreW*0.5 + 0.92*(1.0-0.36*frac)
		bodyH := tierH * 0.62
		roofH := tierH * 0.46

		// Cedar floor deck & perimeter balcony railing
		deckW := coreW + 0.56
		pgdaAddCenteredBox(&bs.cedar, 0, curY, 0, deckW, 0.10, deckW)
		railY := curY + 0.10
		railH := 0.36
		rh := deckW * 0.48
		// Top & bottom balcony rails on 4 sides
		pgdaAddCenteredBox(&bs.vermilion, 0, railY+railH, rh, deckW*0.98, 0.055, 0.06)
		pgdaAddCenteredBox(&bs.vermilion, 0, railY+railH, -rh, deckW*0.98, 0.055, 0.06)
		pgdaAddCenteredBox(&bs.vermilion, rh, railY+railH, 0, 0.06, 0.055, deckW*0.98)
		pgdaAddCenteredBox(&bs.vermilion, -rh, railY+railH, 0, 0.06, 0.055, deckW*0.98)
		// Corner & intermediate balusters
		for _, sx := range []float64{-1, 0, 1} {
			for _, sz := range []float64{-1, 1} {
				if t == 0 && sz > 0 && sx == 0 {
					continue // leave front entrance open on ground tier
				}
				pgdaAddCenteredBox(&bs.vermilion, sx*rh, railY, sz*rh, 0.07, railH+0.08, 0.07)
			}
		}
		pgdaAddCenteredBox(&bs.vermilion, rh, railY, 0, 0.07, railH+0.08, 0.07)
		pgdaAddCenteredBox(&bs.vermilion, -rh, railY, 0, 0.07, railH+0.08, 0.07)

		// Recessed warm shoji core wall & cedar framing
		innerW := coreW * 0.84
		pgdaAddCenteredBox(&bs.shoji, 0, curY+0.10, 0, innerW, bodyH, innerW)
		// Horizontal cedar transom beams around the core
		pgdaAddCenteredBox(&bs.cedar, 0, curY+0.10+bodyH*0.48, 0, innerW+0.06, 0.06, innerW+0.06)
		pgdaAddCenteredBox(&bs.cedar, 0, curY+0.10+bodyH-0.06, 0, innerW+0.08, 0.08, innerW+0.08)

		// Vermilion corner & intermediate pillars
		pOff := coreW * 0.48
		pRad := 0.105 * (1.0 - 0.30*frac)
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				pgdaAddCylinder(&bs.vermilion, sx*pOff, sz*pOff, curY+0.08, curY+0.10+bodyH, pRad, pRad*0.94, 8, true, true)
				// Dougong bracket clusters under each corner eave
				pgdaAddCenteredBox(&bs.vermilion, sx*pOff*1.06, curY+bodyH-0.02, sz*pOff*1.06, 0.32, 0.12, 0.32)
				pgdaAddCenteredBox(&bs.cedar, sx*pOff*1.12, curY+bodyH+0.08, sz*pOff*1.12, 0.42, 0.10, 0.42)
			}
		}
		// Mid-bay pillars on lower tiers
		if t < 2 {
			for _, s := range []float64{-1, 1} {
				pgdaAddCylinder(&bs.vermilion, s*pOff, 0, curY+0.08, curY+0.10+bodyH, pRad*0.88, pRad*0.84, 8, true, true)
				pgdaAddCylinder(&bs.vermilion, 0, s*pOff, curY+0.08, curY+0.10+bodyH, pRad*0.88, pRad*0.84, 8, true, true)
			}
		}

		// Curved upturned ceramic tiled roof for this tier
		eaveY := curY + bodyH + 0.14
		topY := eaveY + roofH
		var nextHalf float64
		if t == tiers-1 {
			nextHalf = 0.22
		} else {
			nextHalf = baseCore * (1.0 - 0.50*float64(t+1)/float64(tiers)) * 0.46
		}
		lift := 0.32 * (1.0 - 0.32*frac)
		pgdaAddCurvedSquareRoof(&bs.roofTile, &bs.cedar, &bs.bronze, 0, 0, eaveY, topY, eaveHalf, eaveHalf, nextHalf, nextHalf, lift)

		curY = topY - 0.04
	}

	// Ornate bronze sorin spire finial at the apex
	spireBaseY := curY + 0.06
	pgdaAddCenteredBox(&bs.bronze, 0, curY-0.02, 0, 0.52, 0.16, 0.52)
	pgdaAddLathe(&bs.bronze, 0, 0, [][2]float64{
		{0.24, spireBaseY},
		{0.28, spireBaseY + 0.14},
		{0.16, spireBaseY + 0.32},
		{0.08, spireBaseY + 0.48},
		{0.055, spireBaseY + 2.15},
		{0.16, spireBaseY + 2.34},
		{0.05, spireBaseY + 2.52},
		{0.005, spireBaseY + 2.85},
	}, 12)

	// Nine sacred rings (kurin) along the bronze spire shaft
	ringCount := 7 + rng.IntN(3)
	for r := 0; r < ringCount; r++ {
		ry := spireBaseY + 0.62 + float64(r)*(1.32/float64(ringCount))
		rad := 0.20 - 0.05*float64(r)/float64(ringCount)
		pgdaAddCylinder(&bs.bronze, 0, 0, ry, ry+0.045, rad, rad*0.92, 10, true, true)
	}
}

// pgdaBuildStoneLantern builds a carved granite Toro garden lantern with hexagonal base,
// tapered shaft, glowing fire-box chamber, curved hexagonal cap, and lotus-bud finial.
func pgdaBuildStoneLantern(bs *pgdaBuilderSet, rng *pgdaRNG) {
	// Hexagonal stepped granite base (kiso)
	pgdaAddCylinder(&bs.granite, 0, 0, 0.00, 0.14, 0.56, 0.52, 6, true, true)
	pgdaAddCylinder(&bs.granite, 0, 0, 0.14, 0.28, 0.45, 0.36, 6, true, true)

	// Carved lotus lower pedestal collar
	pgdaAddLathe(&bs.granite, 0, 0, [][2]float64{
		{0.34, 0.28},
		{0.30, 0.36},
		{0.22, 0.44},
		{0, 0.44},
	}, 6)

	// Tapered stone shaft (sao) with central carved band
	pgdaAddCylinder(&bs.granite, 0, 0, 0.44, 1.18, 0.165, 0.145, 8, true, true)
	pgdaAddCylinder(&bs.granite, 0, 0, 0.78, 0.85, 0.185, 0.185, 8, true, true)

	// Flared hexagonal middle platform (chudai)
	pgdaAddLathe(&bs.granite, 0, 0, [][2]float64{
		{0.15, 1.18},
		{0.26, 1.24},
		{0.42, 1.34},
		{0.44, 1.44},
		{0.36, 1.46},
		{0, 1.46},
	}, 6)

	// Fire-box chamber (hibukuro): 6 carved corner stone mullions around a warm glowing core
	boxY0, boxY1 := 1.44, 1.80
	for i := 0; i < 6; i++ {
		ang := 2 * math.Pi * float64(i) / 6.0
		px := 0.28 * math.Cos(ang)
		pz := 0.28 * math.Sin(ang)
		pgdaAddCylinder(&bs.granite, px, pz, boxY0, boxY1, 0.042, 0.040, 6, true, true)
	}
	// Glowing warm paper/flame lantern core inside the chamber
	pgdaAddCylinder(&bs.lantern, 0, 0, boxY0+0.03, boxY1-0.03, 0.21, 0.21, 6, true, true)
	// Upper stone lintel ring above fire-box
	pgdaAddCylinder(&bs.granite, 0, 0, boxY1, boxY1+0.06, 0.36, 0.38, 6, true, true)

	// Sweeping flared hexagonal roof cap (kasa)
	capY := boxY1 + 0.06
	pgdaAddLathe(&bs.granite, 0, 0, [][2]float64{
		{0.36, capY},
		{0.58, capY + 0.05},
		{0.56, capY + 0.10},
		{0.38, capY + 0.18},
		{0.22, capY + 0.28},
		{0.11, capY + 0.34},
	}, 6)
	// Small upturned corner scrolls on the hexagonal roof
	for i := 0; i < 6; i++ {
		ang := 2 * math.Pi * float64(i) / 6.0
		tx := 0.56 * math.Cos(ang)
		tz := 0.56 * math.Sin(ang)
		pgdaAddCylinder(&bs.granite, tx, tz, capY+0.05, capY+0.13, 0.045, 0.025, 6, true, true)
	}

	// Lotus-bud jewel finial (hoju)
	finY := capY + 0.34
	pgdaAddLathe(&bs.granite, 0, 0, [][2]float64{
		{0.12, finY},
		{0.14, finY + 0.06},
		{0.09, finY + 0.14},
		{0.03, finY + 0.20},
		{0.005, finY + 0.25},
	}, 10)

	// Subtle moss tufts nestled around the granite base
	for i := 0; i < 3; i++ {
		ang := 0.6 + float64(i)*2.1 + rng.Signed(0.2)
		mx := 0.44 * math.Cos(ang)
		mz := 0.44 * math.Sin(ang)
		pgdaAddBoulder(&bs.moss, mx, 0.0, mz, 0.14, 0.06, 0.12, rng)
	}
}

// pgdaBuildBambooFountain builds a Shishi-odoshi bamboo rocker fountain over a carved stone
// basin with mossy garden boulders and a pebble bed.
func pgdaBuildBambooFountain(bs *pgdaBuilderSet, rng *pgdaRNG) {
	// Shallow stone pebble catchment bed
	pgdaAddCylinder(&bs.gravel, 0, 0, 0.0, 0.06, 0.80, 0.78, 14, true, true)

	// Carved hollowed granite water basin (tsukubai) offset slightly forward (+Z)
	bx, bz := 0.0, 0.16
	pgdaAddLathe(&bs.granite, bx, bz, [][2]float64{
		{0.42, 0.04},
		{0.48, 0.20},
		{0.50, 0.42},
		{0.46, 0.48},
		{0.34, 0.48},
		{0.32, 0.34},
	}, 12)
	// Water surface inside basin
	pgdaAddCylinder(&bs.water, bx, bz, 0.38, 0.42, 0.35, 0.35, 12, true, true)

	// Bamboo grate bars resting across the rear edge of the basin
	for i := -2; i <= 2; i++ {
		gx := float64(i) * 0.085
		pgdaAddTube(&bs.bamboo, [3]float64{gx, 0.48, -0.18}, [3]float64{gx, 0.48, 0.10}, 0.018, 0.018, 6, true)
	}

	// Upright bamboo water-feed standpipe & spout at the rear (-Z)
	pgdaAddCylinder(&bs.bamboo, 0, -0.46, 0.04, 1.06, 0.055, 0.050, 10, true, true)
	// Bamboo node rings on standpipe
	for _, ny := range []float64{0.32, 0.62, 0.90} {
		pgdaAddCylinder(&bs.bamboo, 0, -0.46, ny, ny+0.025, 0.062, 0.062, 10, true, true)
	}
	// Slanted water-feed spout extending forward from standpipe
	pgdaAddTube(&bs.bamboo, [3]float64{0, 0.94, -0.44}, [3]float64{0, 0.84, -0.02}, 0.034, 0.030, 8, true)

	// Twin forked bamboo rocker support posts flanking the striker tube
	for _, sx := range []float64{-0.18, 0.18} {
		pgdaAddCylinder(&bs.bamboo, sx, -0.14, 0.04, 0.68, 0.036, 0.032, 8, true, true)
		pgdaAddCylinder(&bs.cedar, sx, -0.14, 0.56, 0.60, 0.044, 0.044, 8, true, true) // dark lashing
	}
	// Horizontal bamboo pivot axle
	pgdaAddTube(&bs.bamboo, [3]float64{-0.22, 0.58, -0.14}, [3]float64{0.22, 0.58, -0.14}, 0.016, 0.016, 6, true)

	// Tilted Shishi-odoshi bamboo rocker tube balanced on the pivot
	pgdaAddTube(&bs.bamboo, [3]float64{0, 0.40, -0.40}, [3]float64{0, 0.72, 0.16}, 0.048, 0.044, 10, true)
	// Dark lashing band at pivot
	pgdaAddTube(&bs.cedar, [3]float64{0, 0.56, -0.17}, [3]float64{0, 0.60, -0.11}, 0.054, 0.054, 8, true)

	// Wet stone striker anvil beneath the tail of the rocker
	pgdaAddBoulder(&bs.granite, 0, 0.04, -0.38, 0.16, 0.14, 0.15, rng)

	// Accent mossy garden boulders flanking the basin
	pgdaAddBoulder(&bs.granite, -0.54, 0.02, -0.10, 0.24, 0.20, 0.22, rng)
	pgdaAddBoulder(&bs.moss, -0.52, 0.16, -0.08, 0.16, 0.08, 0.14, rng)
	pgdaAddBoulder(&bs.granite, 0.56, 0.02, 0.06, 0.22, 0.17, 0.20, rng)
	pgdaAddBoulder(&bs.moss, 0.54, 0.14, 0.08, 0.14, 0.06, 0.13, rng)
	pgdaAddBoulder(&bs.granite, -0.36, 0.02, 0.48, 0.18, 0.12, 0.16, rng)
}

// pgdaBuildTeaPavilion builds an open-sided timber tea house with stone piers, tatami deck,
// sliding shoji accent screen, curved tiled roof, low tea table, teapot, and tea cups.
func pgdaBuildTeaPavilion(bs *pgdaBuilderSet, rng *pgdaRNG) {
	deckW, deckD := 4.00, 3.40
	deckY := 0.36

	// Carved granite foundation piers under corners & mid-spans
	for _, px := range []float64{-1.85, 0, 1.85} {
		for _, pz := range []float64{-1.55, 1.55} {
			pgdaAddCylinder(&bs.granite, px, pz, 0.0, deckY, 0.19, 0.15, 8, true, true)
		}
	}
	// Front granite stepping stone
	pgdaAddCenteredBox(&bs.granite, 0, 0.0, 2.02, 1.10, 0.18, 0.52)

	// Cedar structural deck & engawa perimeter veranda
	pgdaAddCenteredBox(&bs.cedar, 0, deckY, 0, deckW, 0.14, deckD)
	// Woven tatami mat inset panels with dark cedar borders
	tatY := deckY + 0.14
	pgdaAddCenteredBox(&bs.tatami, -0.82, tatY, -0.45, 1.50, 0.04, 0.82)
	pgdaAddCenteredBox(&bs.tatami, 0.82, tatY, -0.45, 1.50, 0.04, 0.82)
	pgdaAddCenteredBox(&bs.tatami, -0.82, tatY, 0.45, 1.50, 0.04, 0.82)
	pgdaAddCenteredBox(&bs.tatami, 0.82, tatY, 0.45, 1.50, 0.04, 0.82)

	// Timber corner & rear posts
	postH := 2.25
	postTop := tatY + postH
	for _, px := range []float64{-1.82, 1.82} {
		for _, pz := range []float64{-1.52, 1.52} {
			pgdaAddCenteredBox(&bs.cedar, px, tatY, pz, 0.15, postH, 0.15)
		}
	}
	// Mid-rear post for shoji screen
	pgdaAddCenteredBox(&bs.cedar, 0, tatY, -1.52, 0.12, postH, 0.12)

	// Perimeter top tie-beams & vermilion fascia trim
	pgdaAddCenteredBox(&bs.cedar, 0, postTop, -1.52, 3.80, 0.14, 0.16)
	pgdaAddCenteredBox(&bs.cedar, 0, postTop, 1.52, 3.80, 0.14, 0.16)
	pgdaAddCenteredBox(&bs.cedar, -1.82, postTop, 0, 0.16, 0.14, 3.20)
	pgdaAddCenteredBox(&bs.cedar, 1.82, postTop, 0, 0.16, 0.14, 3.20)
	pgdaAddCenteredBox(&bs.vermilion, 0, postTop+0.12, 0, 3.92, 0.08, 3.32)

	// Rear sliding shoji accent screen panels (-Z wall) with kumiko lattice mullions
	for _, side := range []float64{-0.91, 0.91} {
		pgdaAddCenteredBox(&bs.shoji, side, tatY+0.06, -1.52, 1.64, postH-0.12, 0.04)
		// Vertical & horizontal lattice bars
		for i := -2; i <= 2; i++ {
			pgdaAddCenteredBox(&bs.cedar, side+float64(i)*0.32, tatY+0.06, -1.50, 0.03, postH-0.12, 0.05)
		}
		for j := 1; j <= 4; j++ {
			pgdaAddCenteredBox(&bs.cedar, side, tatY+float64(j)*0.42, -1.50, 1.66, 0.03, 0.05)
		}
	}

	// Low lacquered chabudai tea table at center
	tabY := tatY + 0.04
	pgdaAddCenteredBox(&bs.vermilion, 0, tabY+0.32, 0.08, 1.18, 0.055, 0.78)
	for _, lx := range []float64{-0.48, 0.48} {
		for _, lz := range []float64{-0.28, 0.28} {
			pgdaAddCenteredBox(&bs.vermilion, lx, tabY, 0.08+lz, 0.06, 0.32, 0.06)
		}
	}

	// Cast-bronze teapot (tetsubin) on the table
	potY := tabY + 0.375
	pgdaAddLathe(&bs.bronze, -0.06, 0.06, [][2]float64{
		{0.09, potY},
		{0.14, potY + 0.06},
		{0.13, potY + 0.14},
		{0.08, potY + 0.18},
		{0.09, potY + 0.20},
		{0.025, potY + 0.23},
		{0.005, potY + 0.25},
	}, 12)
	// Teapot spout & arched handle
	pgdaAddTube(&bs.bronze, [3]float64{0.04, potY + 0.10, 0.06}, [3]float64{0.16, potY + 0.17, 0.06}, 0.022, 0.012, 6, true)
	propkit.Handle([]propkit.Vec{{-0.18, potY + 0.12, 0.06}, {-0.06, potY + 0.28, 0.06}, {0.06, potY + 0.12, 0.06}}, 6, 8, 0.012, 0.012, 0.4).AppendTo(&bs.bronze.Pos, &bs.bronze.Nrm, &bs.bronze.Uv, &bs.bronze.Idx)

	// Two small ceramic tea cups
	for _, cx := range []float64{0.26, 0.38} {
		cz := 0.16 + rng.Signed(0.03)
		pgdaAddCylinder(&bs.granite, cx, cz, potY, potY+0.075, 0.034, 0.042, 8, true, true)
	}

	// Curved overhanging ceramic tiled pavilion roof
	eaveY := postTop + 0.18
	topY := eaveY + 1.18
	pgdaAddCurvedSquareRoof(&bs.roofTile, &bs.cedar, &bs.bronze, 0, 0, eaveY, topY, 2.72, 2.40, 0.65, 0.18, 0.30)
	// Main ridge beam with bronze end-caps
	pgdaAddCenteredBox(&bs.roofTile, 0, topY+0.02, 0, 1.56, 0.16, 0.22)
	pgdaAddCenteredBox(&bs.bronze, -0.78, topY+0.04, 0, 0.12, 0.22, 0.24)
	pgdaAddCenteredBox(&bs.bronze, 0.78, topY+0.04, 0, 0.12, 0.22, 0.24)
}

// pgdaBuildMoonBridge builds a high-arched lacquered timber footbridge (taikobashi) with
// stone abutments, ribbed curved deck planks, arched rails, balusters, and bronze finials.
func pgdaBuildMoonBridge(bs *pgdaBuilderSet, _ *pgdaRNG) {
	spanZ := 6.00
	halfZ := spanZ * 0.5
	deckW := 2.00
	archRise := 1.18
	segs := 18

	archY := func(z float64) float64 {
		u := z / halfZ // -1..1
		return 0.18 + archRise*(1.0-u*u)
	}

	// Carved granite abutments at both ends
	pgdaAddCenteredBox(&bs.granite, 0, 0.0, -halfZ-0.14, deckW+0.36, 0.28, 0.52)
	pgdaAddCenteredBox(&bs.granite, 0, 0.0, halfZ+0.14, deckW+0.36, 0.28, 0.52)

	// Arched timber deck planks and underside structural stringer beams
	for i := 0; i < segs; i++ {
		z0 := -halfZ + spanZ*float64(i)/float64(segs)
		z1 := -halfZ + spanZ*float64(i+1)/float64(segs)
		zm := 0.5 * (z0 + z1)
		y0 := archY(z0)
		y1 := archY(z1)
		ym := 0.5 * (y0 + y1)

		// Deck plank with slight gap between ribs
		plankD := (z1 - z0) * 0.88
		// Approximate slope with pitched quad box via top/bottom extruded segment
		pgdaAddCenteredBox(&bs.cedar, 0, ym-0.06, zm, deckW, 0.09, plankD)

		// Twin vermilion curved side stringer beams
		for _, sx := range []float64{-deckW * 0.48, deckW * 0.48} {
			pgdaAddTube(&bs.vermilion, [3]float64{sx, y0 - 0.12, z0}, [3]float64{sx, y1 - 0.12, z1}, 0.085, 0.085, 6, true)
			// Upper curved handrail
			pgdaAddTube(&bs.vermilion, [3]float64{sx, y0 + 0.86, z0}, [3]float64{sx, y1 + 0.86, z1}, 0.052, 0.052, 6, true)
			// Mid horizontal rail
			pgdaAddTube(&bs.vermilion, [3]float64{sx, y0 + 0.46, z0}, [3]float64{sx, y1 + 0.46, z1}, 0.032, 0.032, 6, true)
		}
	}

	// Vertical lacquered bridge posts & bronze giboshi onion-dome finials
	postCount := 6
	for i := 0; i <= postCount; i++ {
		z := -halfZ + spanZ*float64(i)/float64(postCount)
		y := archY(z)
		isMain := i == 0 || i == postCount || i == postCount/2
		postW := 0.08
		postH := 0.92
		if isMain {
			postW = 0.12
			postH = 1.02
		}
		for _, sx := range []float64{-deckW * 0.48, deckW * 0.48} {
			pgdaAddCenteredBox(&bs.vermilion, sx, y-0.12, z, postW, postH+0.12, postW)
			if isMain {
				fy := y + postH
				pgdaAddLathe(&bs.bronze, sx, z, [][2]float64{
					{0.068, fy},
					{0.075, fy + 0.04},
					{0.055, fy + 0.08},
					{0.078, fy + 0.15},
					{0.045, fy + 0.22},
					{0.008, fy + 0.27},
				}, 10)
			}
		}
	}
}

// pgdaBuildZenGarden builds a framed raked-gravel karesansui tray with sculpted wave ridges,
// mossy granite boulders, and stepping stones.
func pgdaBuildZenGarden(bs *pgdaBuilderSet, rng *pgdaRNG) {
	trayW, trayD := 5.20, 3.80
	frameH := 0.24
	frameT := 0.18

	// Low corner granite support feet
	for _, fx := range []float64{-trayW*0.5 + 0.25, trayW*0.5 - 0.25} {
		for _, fz := range []float64{-trayD*0.5 + 0.25, trayD*0.5 - 0.25} {
			pgdaAddCenteredBox(&bs.granite, fx, 0.0, fz, 0.34, 0.08, 0.34)
		}
	}

	// Mortised dark cedar timber perimeter frame
	pgdaAddCenteredBox(&bs.cedar, 0, 0.06, trayD*0.5-frameT*0.5, trayW, frameH, frameT)
	pgdaAddCenteredBox(&bs.cedar, 0, 0.06, -trayD*0.5+frameT*0.5, trayW, frameH, frameT)
	pgdaAddCenteredBox(&bs.cedar, -trayW*0.5+frameT*0.5, 0.06, 0, frameT, frameH, trayD-frameT*2)
	pgdaAddCenteredBox(&bs.cedar, trayW*0.5-frameT*0.5, 0.06, 0, frameT, frameH, trayD-frameT*2)

	// Sculpted raked-gravel karesansui surface with concentric ripples around boulders + parallel waves
	innerW := trayW - frameT*2
	innerD := trayD - frameT*2
	nx, nz := 36, 28
	boulderCenters := [][2]float64{
		{-1.05, -0.35},
		{0.95, 0.25},
		{-0.10, 0.65},
	}
	baseY := 0.20

	evalGravelY := func(x, z float64) float64 {
		// Parallel longitudinal zen wave grooves
		wave := 0.018 * math.Sin(z*18.0+0.6*math.Sin(x*1.8))
		// Blend into concentric ripple rings near each boulder
		for _, bc := range boulderCenters {
			dx, dz := x-bc[0], z-bc[1]
			dist := math.Sqrt(dx*dx + dz*dz)
			if dist < 1.15 {
				w := 1.0 - dist/1.15
				ripple := 0.024 * math.Sin(dist*24.0)
				wave = wave*(1.0-w) + ripple*w
			}
		}
		return baseY + wave
	}

	// Gravel bed underside slab + sculpted top grid
	pgdaAddCenteredBox(&bs.gravel, 0, 0.06, 0, innerW, baseY-0.08, innerD)
	for ix := 0; ix < nx; ix++ {
		x0 := -innerW*0.5 + innerW*float64(ix)/float64(nx)
		x1 := -innerW*0.5 + innerW*float64(ix+1)/float64(nx)
		for iz := 0; iz < nz; iz++ {
			z0 := -innerD*0.5 + innerD*float64(iz)/float64(nz)
			z1 := -innerD*0.5 + innerD*float64(iz+1)/float64(nz)
			p00 := [3]float64{x0, evalGravelY(x0, z0), z0}
			p10 := [3]float64{x1, evalGravelY(x1, z0), z0}
			p11 := [3]float64{x1, evalGravelY(x1, z1), z1}
			p01 := [3]float64{x0, evalGravelY(x0, z1), z1}
			bs.gravel.AddQuadFlat(p00, p01, p11, p10, 1.5)
		}
	}

	// Three sculpted granite triad boulders (Sanzon-seki) nestled in moss islands
	specs := []struct {
		cx, cz, rx, ry, rz float64
	}{
		{-1.05, -0.35, 0.46, 0.56, 0.38},
		{0.95, 0.25, 0.38, 0.38, 0.34},
		{-0.10, 0.65, 0.30, 0.26, 0.26},
	}
	for _, sp := range specs {
		pgdaAddCylinder(&bs.moss, sp.cx, sp.cz, baseY-0.02, baseY+0.06, sp.rx*1.32, sp.rx*1.12, 12, true, true)
		pgdaAddBoulder(&bs.granite, sp.cx, baseY+0.02, sp.cz, sp.rx, sp.ry, sp.rz, rng)
	}

	// Flat stepping stones along the front-right corner
	for i := 0; i < 3; i++ {
		sx := 0.85 + float64(i)*0.55
		sz := -1.15 + rng.Signed(0.08)
		pgdaAddCylinder(&bs.granite, sx, sz, baseY-0.02, baseY+0.07, 0.21, 0.19, 9, true, true)
	}
}

// pgdaBuildIncenseCenser builds an ornate tripod bronze temple burner (koro) on a stepped
// stone plinth with curved legs, lotus-petal bowl, twin ear handles, and glowing ember core.
func pgdaBuildIncenseCenser(bs *pgdaBuilderSet, rng *pgdaRNG) {
	// Stepped circular granite temple plinth
	pgdaAddCylinder(&bs.granite, 0, 0, 0.00, 0.14, 0.66, 0.62, 12, true, true)
	pgdaAddCylinder(&bs.granite, 0, 0, 0.14, 0.26, 0.52, 0.48, 12, true, true)

	// Three curved bronze tripod legs spaced 120 degrees apart
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		pFoot := [3]float64{0.34 * ca, 0.26, 0.34 * sa}
		pKnee := [3]float64{0.38 * ca, 0.54, 0.38 * sa}
		pJoin := [3]float64{0.26 * ca, 0.80, 0.26 * sa}
		pgdaAddCylinder(&bs.bronze, pFoot[0], pFoot[2], 0.24, 0.32, 0.075, 0.060, 8, true, true)
		pgdaAddTube(&bs.bronze, pFoot, pKnee, 0.055, 0.068, 8, true)
		pgdaAddTube(&bs.bronze, pKnee, pJoin, 0.068, 0.060, 8, true)
	}

	// Main bronze cauldron bowl with flared lip
	pgdaAddLathe(&bs.bronze, 0, 0, [][2]float64{
		{0.02, 0.68},
		{0.24, 0.72},
		{0.44, 0.86},
		{0.48, 1.04},
		{0.42, 1.22},
		{0.46, 1.30},
		{0.42, 1.34},
		{0.36, 1.30},
		{0.34, 1.16},
	}, 18)

	// Relief lotus petals encircling the lower belly of the cauldron
	petalCount := 12
	for i := 0; i < petalCount; i++ {
		ang := 2 * math.Pi * float64(i) / float64(petalCount)
		px := 0.46 * math.Cos(ang)
		pz := 0.46 * math.Sin(ang)
		pgdaAddRotBox(&bs.bronze, px, 0.96, pz, 0.14, 0.24, 0.05, -ang+math.Pi*0.5)
	}

	// Twin ornate arched ear handles on -X and +X
	for _, sx := range []float64{-1.0, 1.0} {
		pgdaAddTube(&bs.bronze, [3]float64{sx * 0.44, 1.12, 0}, [3]float64{sx * 0.62, 1.26, 0}, 0.036, 0.032, 8, true)
		pgdaAddTube(&bs.bronze, [3]float64{sx * 0.62, 1.26, 0}, [3]float64{sx * 0.56, 1.48, 0}, 0.032, 0.030, 8, true)
		pgdaAddTube(&bs.bronze, [3]float64{sx * 0.56, 1.48, 0}, [3]float64{sx * 0.42, 1.32, 0}, 0.030, 0.034, 8, true)
	}

	// Ash bed & glowing incense ember core inside the bowl
	pgdaAddCylinder(&bs.gravel, 0, 0, 1.16, 1.24, 0.34, 0.33, 14, true, true)
	pgdaAddCylinder(&bs.ember, 0, 0, 1.22, 1.29, 0.24, 0.18, 12, true, true)

	// Standing incense sticks with glowing tips
	for i := 0; i < 5; i++ {
		ang := float64(i)*1.25 + rng.Signed(0.2)
		rad := 0.06 + rng.Unit()*0.10
		ix := rad * math.Cos(ang)
		iz := rad * math.Sin(ang)
		tiltX := rng.Signed(0.04)
		tiltZ := rng.Signed(0.04)
		top := [3]float64{ix + tiltX, 1.62 + rng.Signed(0.06), iz + tiltZ}
		pgdaAddTube(&bs.bamboo, [3]float64{ix, 1.24, iz}, top, 0.008, 0.007, 5, true)
		pgdaAddCylinder(&bs.ember, top[0], top[2], top[1]-0.01, top[1]+0.025, 0.011, 0.007, 6, true, true)
	}
}

// pgdaTransformBuilder translates and optionally scales/rotates vertices added to sub-builders
// and merges them into dst.
func pgdaMergeSub(dst, src *pgdaBuilderSet, tx, ty, tz, scale, yawRad float64) {
	co, si := math.Cos(yawRad), math.Sin(yawRad)
	dstAll := pgdaAllBuilders(dst)
	srcAll := pgdaAllBuilders(src)
	for k := range srcAll {
		sb := srcAll[k]
		if len(sb.Pos) == 0 {
			continue
		}
		db := dstAll[k]
		baseIdx := uint32(len(db.Pos))
		for i := range sb.Pos {
			p := sb.Pos[i]
			x := float64(p.X) * scale
			y := float64(p.Y) * scale
			z := float64(p.Z) * scale
			rx := x*co + z*si + tx
			rz := -x*si + z*co + tz
			db.Pos = append(db.Pos, math3d.Vec3{X: float32(rx), Y: float32(y + ty), Z: float32(rz)})

			n := sb.Nrm[i]
			nx := float64(n.X)*co + float64(n.Z)*si
			nz := -float64(n.X)*si + float64(n.Z)*co
			nn := pgdaVecNorm([3]float64{nx, float64(n.Y), nz})
			db.Nrm = append(db.Nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
			db.Uv = append(db.Uv, sb.Uv[i])
		}
		for _, id := range sb.Idx {
			db.Idx = append(db.Idx, baseIdx+id)
		}
	}
}

// pgdaBuildZenCourtyard builds a complete curated zen courtyard vignette combining a tiered
// pagoda, moon bridge, pair of glowing stone lanterns, bamboo fountain, incense censer, and
// raked-gravel zen garden bed.
func pgdaBuildZenCourtyard(bs *pgdaBuilderSet, rng *pgdaRNG) {
	// Stone-bordered courtyard terrace base
	pgdaAddCenteredBox(&bs.granite, 0, 0.0, 0, 14.40, 0.22, 13.40)
	pgdaAddCenteredBox(&bs.gravel, 0, 0.22, 0, 13.80, 0.04, 12.80)

	// Tranquil reflecting pond channel crossing the front courtyard beneath the moon bridge
	pgdaAddCenteredBox(&bs.water, 0, 0.23, 2.55, 13.20, 0.05, 3.20)
	// Granite pond embankments
	pgdaAddCenteredBox(&bs.granite, 0, 0.22, 0.90, 13.40, 0.14, 0.26)
	pgdaAddCenteredBox(&bs.granite, 0, 0.22, 4.20, 13.40, 0.14, 0.26)

	// Centerpiece tiered pagoda in the rear courtyard
	var pagSub pgdaBuilderSet
	pgdaBuildTieredPagoda(&pagSub, rng, 3+rng.IntN(2))
	pgdaMergeSub(bs, &pagSub, 0, 0.26, -2.55, 0.95, 0)

	// Moon bridge arching across the reflecting pond channel
	var bridgeSub pgdaBuilderSet
	pgdaBuildMoonBridge(&bridgeSub, rng)
	pgdaMergeSub(bs, &bridgeSub, 0, 0.22, 2.55, 0.72, 0)

	// Flanking glowing stone lanterns beside the bridge approach
	for _, lx := range []float64{-2.45, 2.45} {
		var lanSub pgdaBuilderSet
		pgdaBuildStoneLantern(&lanSub, rng)
		pgdaMergeSub(bs, &lanSub, lx, 0.26, 4.95, 0.92, 0)
	}

	// Bamboo shishi-odoshi fountain on the west garden edge
	var fntSub pgdaBuilderSet
	pgdaBuildBambooFountain(&fntSub, rng)
	pgdaMergeSub(bs, &fntSub, -4.60, 0.26, -0.55, 1.05, 0.55)

	// Ornate bronze incense censer on the front-east plaza
	var cenSub pgdaBuilderSet
	pgdaBuildIncenseCenser(&cenSub, rng)
	pgdaMergeSub(bs, &cenSub, 3.80, 0.26, -0.40, 0.95, 0)

	// Raked-gravel zen garden bed on the east terrace
	var zenSub pgdaBuilderSet
	pgdaBuildZenGarden(&zenSub, rng)
	pgdaMergeSub(bs, &zenSub, 4.45, 0.26, -3.55, 0.72, -0.15)

	// Mossy accent boulders framing the western pond bank
	pgdaAddBoulder(&bs.granite, -4.40, 0.22, 1.05, 0.52, 0.42, 0.44, rng)
	pgdaAddBoulder(&bs.moss, -4.35, 0.52, 1.05, 0.34, 0.14, 0.28, rng)
	pgdaAddBoulder(&bs.granite, 4.65, 0.22, 4.30, 0.46, 0.35, 0.40, rng)
	pgdaAddBoulder(&bs.moss, 4.60, 0.46, 4.30, 0.28, 0.12, 0.24, rng)
}

// pgdaScaleAndGround scales all accumulated builders to honor explicit width/depth/height
// ratios relative to default dimensions, centers X/Z around 0, and shifts Y so minY == 0.
func pgdaScaleAndGround(bs *pgdaBuilderSet, sx, sy, sz float64) {
	all := pgdaAllBuilders(bs)
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxZ := math.Inf(-1), math.Inf(-1)
	hasAny := false

	for _, b := range all {
		for i := range b.Pos {
			hasAny = true
			x := float64(b.Pos[i].X) * sx
			y := float64(b.Pos[i].Y) * sy
			z := float64(b.Pos[i].Z) * sz
			b.Pos[i] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
			if x < minX {
				minX = x
			}
			if x > maxX {
				maxX = x
			}
			if y < minY {
				minY = y
			}
			if z < minZ {
				minZ = z
			}
			if z > maxZ {
				maxZ = z
			}
			// Inverse-transpose normal transform for non-uniform scale
			if sx != 1 || sy != 1 || sz != 1 {
				n := b.Nrm[i]
				nn := pgdaVecNorm([3]float64{float64(n.X) / sx, float64(n.Y) / sy, float64(n.Z) / sz})
				b.Nrm[i] = math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])}
			}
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

// BuildPagoda builds a procedural East-Asian pagoda, zen garden, or tea house prop asset
// resting flush on y = 0 with deterministic geometry, UVs, outward unit normals, tangents,
// and multi-material PBR slots.
func BuildPagoda(opts PagodaOptions) (*scenemodel.Built, PagodaReport, error) {
	norm, err := pgdaResolveOptions(opts)
	if err != nil {
		return nil, PagodaReport{}, err
	}

	rng := pgdaNewRNG(norm.seed)
	var bs pgdaBuilderSet

	switch norm.preset {
	case PagodaTypeTieredPagoda:
		tiers := 3 + rng.IntN(3) // 3 to 5 tiers
		pgdaBuildTieredPagoda(&bs, rng, tiers)
	case PagodaTypeStoneLantern:
		pgdaBuildStoneLantern(&bs, rng)
	case PagodaTypeBambooFountain:
		pgdaBuildBambooFountain(&bs, rng)
	case PagodaTypeTeaPavilion:
		pgdaBuildTeaPavilion(&bs, rng)
	case PagodaTypeMoonBridge:
		pgdaBuildMoonBridge(&bs, rng)
	case PagodaTypeZenGarden:
		pgdaBuildZenGarden(&bs, rng)
	case PagodaTypeIncenseCenser:
		pgdaBuildIncenseCenser(&bs, rng)
	case PagodaTypeZenCourtyard:
		pgdaBuildZenCourtyard(&bs, rng)
	default:
		return nil, PagodaReport{}, fmt.Errorf("scene: unsupported pagoda type %q", norm.preset)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth
	pgdaScaleAndGround(&bs, sx, sy, sz)

	pal := norm.palette
	type pgdaSlot struct {
		name      string
		b         *pgdaMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}
	slots := []pgdaSlot{
		{"vermilion_lacquer", &bs.vermilion, pal.vermilion, 0.26, 0.05, math3d.Vec3{}},
		{"dark_cedar", &bs.cedar, pal.cedar, 0.72, 0.00, math3d.Vec3{}},
		{"ceramic_roof_tile", &bs.roofTile, pal.roofTile, 0.38, 0.08, math3d.Vec3{}},
		{"carved_granite", &bs.granite, pal.granite, 0.86, 0.00, math3d.Vec3{}},
		{"bamboo_culm", &bs.bamboo, pal.bamboo, 0.46, 0.00, math3d.Vec3{}},
		{"raked_gravel", &bs.gravel, pal.gravel, 0.92, 0.00, math3d.Vec3{}},
		{"garden_moss", &bs.moss, pal.moss, 0.94, 0.00, math3d.Vec3{}},
		{"weathered_bronze", &bs.bronze, pal.bronze, 0.34, 0.88, math3d.Vec3{}},
		{"shoji_screen", &bs.shoji, pal.shojiBase, 0.82, 0.00, pal.shojiEmit},
		{"tatami_mat", &bs.tatami, pal.tatami, 0.84, 0.00, math3d.Vec3{}},
		{"lantern_glow", &bs.lantern, pal.lanternBase, 0.30, 0.00, pal.lanternEmit},
		{"ember_core", &bs.ember, pal.emberBase, 0.45, 0.00, pal.emberEmit},
		{"pond_water", &bs.water, pal.water, 0.10, 0.12, math3d.Vec3{}},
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
			Indices:   authorwinding.FaceOutward(sl.b.Pos, sl.b.Nrm, sl.b.Idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, PagodaReport{}, fmt.Errorf("scene: pagoda %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, PagodaReport{}, fmt.Errorf("scene: pagoda %q produced no geometry", norm.preset)
	}

	nodeName := "pagoda_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, PagodaReport{}, err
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

	report := PagodaReport{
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

// BuildPagodaSceneDoc builds an NSGo Game v4 SceneDoc showcasing a generated East-Asian
// pagoda or zen garden GLB asset under tranquil style-matched lighting and hero camera framing.
func BuildPagodaSceneDoc(glbRelPath string, report PagodaReport) *sceneformat.SceneDoc {
	_, pal, err := pgdaResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = pgdaResolveStyle(DefaultPagodaStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.65)

	az := 0.46
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.6, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := pgdaLookAtEuler(camX, camY, camZ, cx, cy, cz)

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

	modelID := "pagoda_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    pgdaRoundF32(camX),
			Y:    pgdaRoundF32(camY),
			PosZ: pgdaRoundF32(camZ),
			RotX: pgdaRoundF32(camPitch),
			RotY: pgdaRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "pagoda_key",
			Name: "Garden Key Light",
			X:    pgdaRoundF32(cx - dist*0.70),
			Y:    pgdaRoundF32(cy + dist*1.12),
			PosZ: pgdaRoundF32(cz + dist*0.62),
			RotX: -0.72,
			RotY: -0.60,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "pagoda_rim",
			Name: "Horizon Rim Light",
			X:    pgdaRoundF32(cx + dist*0.82),
			Y:    pgdaRoundF32(cy + dist*0.48),
			PosZ: pgdaRoundF32(cz - dist*0.82),
			RotX: -0.32,
			RotY: 2.35,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "lantern_accent",
			Name: "Lantern Glow Accent",
			X:    pgdaRoundF32(cx + spanX*0.22),
			Y:    pgdaRoundF32(max(0.75, spanY*0.36)),
			PosZ: pgdaRoundF32(cz + spanZ*0.34),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     pgdaRoundF32(max(5.5, radius*3.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Pagoda " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "East-Asian Pagoda - " + report.Type,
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

// BuildPagodaSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated East-Asian pagoda or zen garden asset.
func BuildPagodaSceneYAML(glbRelPath string, report PagodaReport) ([]byte, error) {
	doc := BuildPagodaSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate pagoda scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode pagoda scene: %w", err)
	}
	return raw, nil
}

func pgdaLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(pgdaClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func pgdaRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
