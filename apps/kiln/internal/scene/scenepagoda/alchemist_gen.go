package scenepagoda

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural fantasy alchemist workshop, apothecary, and potion-lab presets for BuildAlchemist.
const (
	AlchemistTypeAlembicTable    = "alembic-table"
	AlchemistTypePotionShelf     = "potion-shelf"
	AlchemistTypeHerbRack        = "herb-rack"
	AlchemistTypeMortarPedestal  = "mortar-pedestal"
	AlchemistTypeCrystalCrucible = "crystal-crucible"
	AlchemistTypeGrimoireDesk    = "grimoire-desk"
	AlchemistTypeElixirBarrel    = "elixir-barrel"
	AlchemistTypeAlchemistStudy  = "alchemist-study"
)

// Supported visual styles for procedural alchemist workshop and apothecary assets.
const (
	AlchemistStyleArcaneEmerald   = "arcane-emerald"
	AlchemistStyleCrimsonElixir   = "crimson-elixir"
	AlchemistStyleAmberApothecary = "amber-apothecary"
	AlchemistStyleShadowOccult    = "shadow-occult"
)

// Defaults for procedural alchemist workshop and apothecary generation.
const (
	DefaultAlchemistType  = AlchemistTypeAlembicTable
	DefaultAlchemistStyle = AlchemistStyleArcaneEmerald
	DefaultAlchemistSeed  = int64(1)
)

// AlchemistTypes returns all 8 supported alchemist workshop presets in canonical order.
func AlchemistTypes() []string {
	return []string{
		AlchemistTypeAlembicTable,
		AlchemistTypePotionShelf,
		AlchemistTypeHerbRack,
		AlchemistTypeMortarPedestal,
		AlchemistTypeCrystalCrucible,
		AlchemistTypeGrimoireDesk,
		AlchemistTypeElixirBarrel,
		AlchemistTypeAlchemistStudy,
	}
}

// AlchemistStyles returns all 4 supported alchemist workshop styles in canonical order.
func AlchemistStyles() []string {
	return []string{
		AlchemistStyleArcaneEmerald,
		AlchemistStyleCrimsonElixir,
		AlchemistStyleAmberApothecary,
		AlchemistStyleShadowOccult,
	}
}

// AlchemistOptions configures procedural fantasy alchemist workshop, apothecary,
// and potion-lab prop generation. Generated assets rest flush on y = 0 with
// deterministic geometry, UVs, outward unit normals, tangents, and distinct PBR material slots.
type AlchemistOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// AlchemistReport summarizes a generated procedural alchemist workshop asset.
type AlchemistReport struct {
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

type alchDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func alchDefaultDims(preset string) (alchDefaults, bool) {
	switch preset {
	case AlchemistTypeAlembicTable:
		return alchDefaults{Width: 2.20, Depth: 0.95, Height: 1.75}, true
	case AlchemistTypePotionShelf:
		return alchDefaults{Width: 1.65, Depth: 0.55, Height: 2.35}, true
	case AlchemistTypeHerbRack:
		return alchDefaults{Width: 1.75, Depth: 0.65, Height: 2.05}, true
	case AlchemistTypeMortarPedestal:
		return alchDefaults{Width: 0.95, Depth: 0.95, Height: 1.38}, true
	case AlchemistTypeCrystalCrucible:
		return alchDefaults{Width: 1.10, Depth: 1.10, Height: 1.85}, true
	case AlchemistTypeGrimoireDesk:
		return alchDefaults{Width: 1.15, Depth: 0.85, Height: 1.48}, true
	case AlchemistTypeElixirBarrel:
		return alchDefaults{Width: 1.15, Depth: 1.25, Height: 1.55}, true
	case AlchemistTypeAlchemistStudy:
		return alchDefaults{Width: 5.40, Depth: 4.40, Height: 2.55}, true
	default:
		return alchDefaults{}, false
	}
}

type alchPalette struct {
	agedOak         math3d.Vec4
	darkTimber      math3d.Vec4
	brass           math3d.Vec4
	copper          math3d.Vec4
	darkIron        math3d.Vec4
	carvedStone     math3d.Vec4
	flaskGlass      math3d.Vec4
	cork            math3d.Vec4
	leather         math3d.Vec4
	parchment       math3d.Vec4
	driedHerbs      math3d.Vec4
	potionPrimary   math3d.Vec4
	potionPrimEmit  math3d.Vec3
	potionSecondary math3d.Vec4
	potionSecEmit   math3d.Vec3
	crystalBase     math3d.Vec4
	crystalEmit     math3d.Vec3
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

func alchResolveStyle(style string) (string, alchPalette, error) {
	s := strings.ToLower(strings.TrimSpace(style))
	if s == "" {
		s = DefaultAlchemistStyle
	}
	switch s {
	case AlchemistStyleArcaneEmerald:
		return s, alchPalette{
			agedOak:         math3d.Vec4{X: 0.28, Y: 0.19, Z: 0.12, W: 1.0},
			darkTimber:      math3d.Vec4{X: 0.16, Y: 0.11, Z: 0.08, W: 1.0},
			brass:           math3d.Vec4{X: 0.84, Y: 0.67, Z: 0.28, W: 1.0},
			copper:          math3d.Vec4{X: 0.82, Y: 0.45, Z: 0.26, W: 1.0},
			darkIron:        math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.22, W: 1.0},
			carvedStone:     math3d.Vec4{X: 0.44, Y: 0.46, Z: 0.44, W: 1.0},
			flaskGlass:      math3d.Vec4{X: 0.72, Y: 0.88, Z: 0.84, W: 1.0},
			cork:            math3d.Vec4{X: 0.62, Y: 0.48, Z: 0.30, W: 1.0},
			leather:         math3d.Vec4{X: 0.26, Y: 0.14, Z: 0.10, W: 1.0},
			parchment:       math3d.Vec4{X: 0.89, Y: 0.83, Z: 0.68, W: 1.0},
			driedHerbs:      math3d.Vec4{X: 0.28, Y: 0.42, Z: 0.22, W: 1.0},
			potionPrimary:   math3d.Vec4{X: 0.14, Y: 0.90, Z: 0.52, W: 1.0},
			potionPrimEmit:  math3d.Vec3{X: 0.12, Y: 1.45, Z: 0.68},
			potionSecondary: math3d.Vec4{X: 0.20, Y: 0.66, Z: 0.96, W: 1.0},
			potionSecEmit:   math3d.Vec3{X: 0.18, Y: 0.82, Z: 1.38},
			crystalBase:     math3d.Vec4{X: 0.32, Y: 0.96, Z: 0.64, W: 1.0},
			crystalEmit:     math3d.Vec3{X: 0.25, Y: 1.85, Z: 0.95},
			skyZenith:       "#102428",
			skyHorizon:      "#20443c",
			skyGround:       "#121a18",
			ambientHex:      "#7fb8a8",
			fogHex:          "#19332d",
			keyHex:          "#ffe6be",
			rimHex:          "#46e09c",
			pointHex:        "#38f09c",
			ambInt:          0.34,
			iblInt:          0.42,
			keyInt:          1.95,
			rimInt:          0.88,
			pointInt:        2.25,
			fogDensity:      0.022,
			exposure:        1.06,
		}, nil
	case AlchemistStyleCrimsonElixir:
		return s, alchPalette{
			agedOak:         math3d.Vec4{X: 0.30, Y: 0.15, Z: 0.11, W: 1.0},
			darkTimber:      math3d.Vec4{X: 0.18, Y: 0.09, Z: 0.07, W: 1.0},
			brass:           math3d.Vec4{X: 0.88, Y: 0.66, Z: 0.24, W: 1.0},
			copper:          math3d.Vec4{X: 0.86, Y: 0.42, Z: 0.24, W: 1.0},
			darkIron:        math3d.Vec4{X: 0.20, Y: 0.17, Z: 0.18, W: 1.0},
			carvedStone:     math3d.Vec4{X: 0.48, Y: 0.43, Z: 0.42, W: 1.0},
			flaskGlass:      math3d.Vec4{X: 0.88, Y: 0.78, Z: 0.78, W: 1.0},
			cork:            math3d.Vec4{X: 0.60, Y: 0.44, Z: 0.28, W: 1.0},
			leather:         math3d.Vec4{X: 0.40, Y: 0.10, Z: 0.10, W: 1.0},
			parchment:       math3d.Vec4{X: 0.91, Y: 0.82, Z: 0.66, W: 1.0},
			driedHerbs:      math3d.Vec4{X: 0.38, Y: 0.36, Z: 0.19, W: 1.0},
			potionPrimary:   math3d.Vec4{X: 0.94, Y: 0.16, Z: 0.24, W: 1.0},
			potionPrimEmit:  math3d.Vec3{X: 1.65, Y: 0.18, Z: 0.28},
			potionSecondary: math3d.Vec4{X: 0.98, Y: 0.62, Z: 0.18, W: 1.0},
			potionSecEmit:   math3d.Vec3{X: 1.48, Y: 0.76, Z: 0.16},
			crystalBase:     math3d.Vec4{X: 0.98, Y: 0.24, Z: 0.30, W: 1.0},
			crystalEmit:     math3d.Vec3{X: 1.95, Y: 0.30, Z: 0.36},
			skyZenith:       "#241016",
			skyHorizon:      "#4c2026",
			skyGround:       "#1c1112",
			ambientHex:      "#c48d88",
			fogHex:          "#36181c",
			keyHex:          "#ffd7b0",
			rimHex:          "#ff4c5e",
			pointHex:        "#ff5a48",
			ambInt:          0.34,
			iblInt:          0.40,
			keyInt:          2.00,
			rimInt:          0.90,
			pointInt:        2.35,
			fogDensity:      0.020,
			exposure:        1.05,
		}, nil
	case AlchemistStyleAmberApothecary:
		return s, alchPalette{
			agedOak:         math3d.Vec4{X: 0.40, Y: 0.26, Z: 0.15, W: 1.0},
			darkTimber:      math3d.Vec4{X: 0.24, Y: 0.16, Z: 0.10, W: 1.0},
			brass:           math3d.Vec4{X: 0.86, Y: 0.70, Z: 0.32, W: 1.0},
			copper:          math3d.Vec4{X: 0.84, Y: 0.48, Z: 0.26, W: 1.0},
			darkIron:        math3d.Vec4{X: 0.22, Y: 0.20, Z: 0.19, W: 1.0},
			carvedStone:     math3d.Vec4{X: 0.58, Y: 0.54, Z: 0.46, W: 1.0},
			flaskGlass:      math3d.Vec4{X: 0.88, Y: 0.84, Z: 0.72, W: 1.0},
			cork:            math3d.Vec4{X: 0.66, Y: 0.50, Z: 0.32, W: 1.0},
			leather:         math3d.Vec4{X: 0.36, Y: 0.21, Z: 0.12, W: 1.0},
			parchment:       math3d.Vec4{X: 0.93, Y: 0.87, Z: 0.72, W: 1.0},
			driedHerbs:      math3d.Vec4{X: 0.36, Y: 0.46, Z: 0.20, W: 1.0},
			potionPrimary:   math3d.Vec4{X: 0.96, Y: 0.68, Z: 0.16, W: 1.0},
			potionPrimEmit:  math3d.Vec3{X: 1.55, Y: 0.96, Z: 0.18},
			potionSecondary: math3d.Vec4{X: 0.38, Y: 0.78, Z: 0.46, W: 1.0},
			potionSecEmit:   math3d.Vec3{X: 0.42, Y: 1.12, Z: 0.52},
			crystalBase:     math3d.Vec4{X: 0.99, Y: 0.78, Z: 0.28, W: 1.0},
			crystalEmit:     math3d.Vec3{X: 1.82, Y: 1.24, Z: 0.28},
			skyZenith:       "#2e2418",
			skyHorizon:      "#6e5134",
			skyGround:       "#2a2016",
			ambientHex:      "#d9be94",
			fogHex:          "#4e3a26",
			keyHex:          "#fff0cf",
			rimHex:          "#f6b454",
			pointHex:        "#ffb84d",
			ambInt:          0.42,
			iblInt:          0.48,
			keyInt:          2.20,
			rimInt:          0.78,
			pointInt:        1.95,
			fogDensity:      0.015,
			exposure:        1.04,
		}, nil
	case AlchemistStyleShadowOccult:
		return s, alchPalette{
			agedOak:         math3d.Vec4{X: 0.16, Y: 0.13, Z: 0.17, W: 1.0},
			darkTimber:      math3d.Vec4{X: 0.10, Y: 0.08, Z: 0.12, W: 1.0},
			brass:           math3d.Vec4{X: 0.68, Y: 0.56, Z: 0.34, W: 1.0},
			copper:          math3d.Vec4{X: 0.62, Y: 0.38, Z: 0.32, W: 1.0},
			darkIron:        math3d.Vec4{X: 0.13, Y: 0.13, Z: 0.18, W: 1.0},
			carvedStone:     math3d.Vec4{X: 0.30, Y: 0.29, Z: 0.36, W: 1.0},
			flaskGlass:      math3d.Vec4{X: 0.78, Y: 0.74, Z: 0.90, W: 1.0},
			cork:            math3d.Vec4{X: 0.46, Y: 0.36, Z: 0.28, W: 1.0},
			leather:         math3d.Vec4{X: 0.18, Y: 0.10, Z: 0.22, W: 1.0},
			parchment:       math3d.Vec4{X: 0.80, Y: 0.76, Z: 0.72, W: 1.0},
			driedHerbs:      math3d.Vec4{X: 0.22, Y: 0.28, Z: 0.24, W: 1.0},
			potionPrimary:   math3d.Vec4{X: 0.68, Y: 0.26, Z: 0.98, W: 1.0},
			potionPrimEmit:  math3d.Vec3{X: 1.18, Y: 0.34, Z: 1.88},
			potionSecondary: math3d.Vec4{X: 0.24, Y: 0.84, Z: 0.96, W: 1.0},
			potionSecEmit:   math3d.Vec3{X: 0.26, Y: 1.18, Z: 1.56},
			crystalBase:     math3d.Vec4{X: 0.78, Y: 0.38, Z: 1.00, W: 1.0},
			crystalEmit:     math3d.Vec3{X: 1.42, Y: 0.50, Z: 2.10},
			skyZenith:       "#0d0b1a",
			skyHorizon:      "#271b40",
			skyGround:       "#100d18",
			ambientHex:      "#8a7ab8",
			fogHex:          "#1c1430",
			keyHex:          "#d8ccff",
			rimHex:          "#b45cff",
			pointHex:        "#a84eff",
			ambInt:          0.30,
			iblInt:          0.38,
			keyInt:          1.80,
			rimInt:          0.95,
			pointInt:        2.45,
			fogDensity:      0.025,
			exposure:        1.08,
		}, nil
	default:
		return "", alchPalette{}, fmt.Errorf("scene: unsupported alchemist style %q (want one of: %s)", style, strings.Join(AlchemistStyles(), ", "))
	}
}

type alchResolvedOpts struct {
	preset  string
	style   string
	palette alchPalette
	width   float64
	depth   float64
	height  float64
	defDims alchDefaults
	seed    int64
}

func alchResolveOptions(opts AlchemistOptions) (alchResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultAlchemistType
	}
	defs, ok := alchDefaultDims(preset)
	if !ok {
		return alchResolvedOpts{}, fmt.Errorf("scene: unsupported alchemist type %q (want one of: %s)", opts.Type, strings.Join(AlchemistTypes(), ", "))
	}

	style, pal, err := alchResolveStyle(opts.Style)
	if err != nil {
		return alchResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	}
	if !alchIsPosFinite(w) {
		return alchResolvedOpts{}, fmt.Errorf("scene: alchemist width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	}
	if !alchIsPosFinite(d) {
		return alchResolvedOpts{}, fmt.Errorf("scene: alchemist depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defs.Height
	}
	if !alchIsPosFinite(h) {
		return alchResolvedOpts{}, fmt.Errorf("scene: alchemist height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultAlchemistSeed
	}

	return alchResolvedOpts{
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

func alchIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// alchRNG is a deterministic xorshift64* PRNG for alchemist asset generation.
type alchRNG struct {
	state uint64
}

func alchNewRNG(seed int64) *alchRNG {
	s := uint64(seed) ^ 0x414c4348454d5931
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &alchRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *alchRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *alchRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *alchRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

// alchMeshBuilder accumulates vertices, normals, UVs, and triangle indices for one material slot.
type alchMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type alchBuilderSet struct {
	agedOak         alchMeshBuilder
	darkTimber      alchMeshBuilder
	brass           alchMeshBuilder
	copper          alchMeshBuilder
	darkIron        alchMeshBuilder
	carvedStone     alchMeshBuilder
	flaskGlass      alchMeshBuilder
	cork            alchMeshBuilder
	leather         alchMeshBuilder
	parchment       alchMeshBuilder
	driedHerbs      alchMeshBuilder
	potionPrimary   alchMeshBuilder
	potionSecondary alchMeshBuilder
	crystalFlame    alchMeshBuilder
}

func alchAllBuilders(bs *alchBuilderSet) []*alchMeshBuilder {
	return []*alchMeshBuilder{
		&bs.agedOak,
		&bs.darkTimber,
		&bs.brass,
		&bs.copper,
		&bs.darkIron,
		&bs.carvedStone,
		&bs.flaskGlass,
		&bs.cork,
		&bs.leather,
		&bs.parchment,
		&bs.driedHerbs,
		&bs.potionPrimary,
		&bs.potionSecondary,
		&bs.crystalFlame,
	}
}

func alchVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func alchVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func alchVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func alchVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func alchVecNorm(a [3]float64) [3]float64 {
	l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func alchClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (b *alchMeshBuilder) AddVertex(p, n [3]float64, u, v float64) uint32 {
	nn := alchVecNorm(n)
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	b.Uv = append(b.Uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *alchMeshBuilder) AddTri(a, c, d uint32) {
	b.Idx = append(b.Idx, a, c, d)
}

func (b *alchMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64, u0, v0, u1, v1 float64) {
	i0 := b.AddVertex(p0, n, u0, v0)
	i1 := b.AddVertex(p1, n, u1, v0)
	i2 := b.AddVertex(p2, n, u1, v1)
	i3 := b.AddVertex(p3, n, u0, v1)
	b.AddTri(i0, i1, i2)
	b.AddTri(i0, i2, i3)
}

func alchAddBox(b *alchMeshBuilder, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1}, 0, 0, sx, sy)
	// -Z back
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1}, 0, 0, sx, sy)
	// +X right
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0}, 0, 0, sz, sy)
	// -X left
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0}, 0, 0, sz, sy)
	// +Y top
	b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0}, 0, 0, sx, sz)
	// -Y bottom
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0}, 0, 0, sx, sz)
}

// alchAddOrientedBox adds a box centered at center with local right/up/fwd orthonormal axes and extents sx/sy/sz.
func alchAddOrientedBox(b *alchMeshBuilder, center, right, up, fwd [3]float64, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	r := alchVecNorm(right)
	u := alchVecNorm(up)
	f := alchVecNorm(alchVecCross(r, u))
	u = alchVecNorm(alchVecCross(f, r))

	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(lx, ly, lz float64) [3]float64 {
		return alchVecAdd(center, alchVecAdd(alchVecScale(r, lx), alchVecAdd(alchVecScale(u, ly), alchVecScale(f, lz))))
	}
	// +f
	b.AddQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), f, 0, 0, sx, sy)
	// -f
	b.AddQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), alchVecScale(f, -1), 0, 0, sx, sy)
	// +r
	b.AddQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), r, 0, 0, sz, sy)
	// -r
	b.AddQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), alchVecScale(r, -1), 0, 0, sz, sy)
	// +u
	b.AddQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), u, 0, 0, sx, sz)
	// -u
	b.AddQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), alchVecScale(u, -1), 0, 0, sx, sz)
}

func alchAddYawBox(b *alchMeshBuilder, cx, cy, cz, sx, sy, sz, yaw float64) {
	c, s := math.Cos(yaw), math.Sin(yaw)
	right := [3]float64{c, 0, -s}
	up := [3]float64{0, 1, 0}
	fwd := [3]float64{s, 0, c}
	alchAddOrientedBox(b, [3]float64{cx, cy, cz}, right, up, fwd, sx, sy, sz)
}

func alchAddCylinder(b *alchMeshBuilder, cx, y0, y1, cz, r0, r1 float64, segs int, capBot, capTop bool) {
	if segs < 3 || y1 <= y0+1e-6 {
		return
	}
	h := y1 - y0
	slope := (r0 - r1) / h
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := t0 * 2 * math.Pi
		a1 := t1 * 2 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
		p10 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
		p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
		p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}

		n0 := alchVecNorm([3]float64{c0, slope, s0})
		n1 := alchVecNorm([3]float64{c1, slope, s1})

		i0 := b.AddVertex(p00, n0, t0, 0)
		i1 := b.AddVertex(p10, n1, t1, 0)
		i2 := b.AddVertex(p11, n1, t1, h)
		i3 := b.AddVertex(p01, n0, t0, h)
		// CCW from outside: p00 -> p01 -> p11 -> p10
		b.AddTri(i0, i3, i2)
		b.AddTri(i0, i2, i1)
	}
	if capTop && r1 > 1e-6 {
		cIdx := b.AddVertex([3]float64{cx, y1, cz}, [3]float64{0, 1, 0}, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = b.AddVertex([3]float64{cx + r1*c, y1, cz + r1*s}, [3]float64{0, 1, 0}, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			b.AddTri(cIdx, ring[(i+1)%segs], ring[i])
		}
	}
	if capBot && r0 > 1e-6 {
		cIdx := b.AddVertex([3]float64{cx, y0, cz}, [3]float64{0, -1, 0}, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = b.AddVertex([3]float64{cx + r0*c, y0, cz + r0*s}, [3]float64{0, -1, 0}, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			b.AddTri(cIdx, ring[i], ring[(i+1)%segs])
		}
	}
}

// alchAddTube adds a frustum/cylinder from point a to point b with radii ra and rb.
func alchAddTube(b *alchMeshBuilder, a, endPt [3]float64, ra, rb float64, segs int, capA, capB bool) {
	if segs < 3 {
		return
	}
	axis := alchVecSub(endPt, a)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < 1e-6 {
		return
	}
	dir := alchVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u := alchVecNorm(alchVecCross(ref, dir))
	v := alchVecNorm(alchVecCross(dir, u))
	slope := (ra - rb) / length

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		ang0 := t0 * 2 * math.Pi
		ang1 := t1 * 2 * math.Pi
		c0, s0 := math.Cos(ang0), math.Sin(ang0)
		c1, s1 := math.Cos(ang1), math.Sin(ang1)

		rad0 := alchVecAdd(alchVecScale(u, c0), alchVecScale(v, s0))
		rad1 := alchVecAdd(alchVecScale(u, c1), alchVecScale(v, s1))

		p00 := alchVecAdd(a, alchVecScale(rad0, ra))
		p10 := alchVecAdd(a, alchVecScale(rad1, ra))
		p11 := alchVecAdd(endPt, alchVecScale(rad1, rb))
		p01 := alchVecAdd(endPt, alchVecScale(rad0, rb))

		n0 := alchVecNorm(alchVecAdd(rad0, alchVecScale(dir, slope)))
		n1 := alchVecNorm(alchVecAdd(rad1, alchVecScale(dir, slope)))

		i0 := b.AddVertex(p00, n0, t0, 0)
		i1 := b.AddVertex(p10, n1, t1, 0)
		i2 := b.AddVertex(p11, n1, t1, length)
		i3 := b.AddVertex(p01, n0, t0, length)
		b.AddTri(i0, i1, i2)
		b.AddTri(i0, i2, i3)
	}
	if capA && ra > 1e-6 {
		nA := alchVecScale(dir, -1)
		cIdx := b.AddVertex(a, nA, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(ang), math.Sin(ang)
			rad := alchVecAdd(alchVecScale(u, c), alchVecScale(v, s))
			ring[i] = b.AddVertex(alchVecAdd(a, alchVecScale(rad, ra)), nA, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			b.AddTri(cIdx, ring[(i+1)%segs], ring[i])
		}
	}
	if capB && rb > 1e-6 {
		cIdx := b.AddVertex(endPt, dir, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(ang), math.Sin(ang)
			rad := alchVecAdd(alchVecScale(u, c), alchVecScale(v, s))
			ring[i] = b.AddVertex(alchVecAdd(endPt, alchVecScale(rad, rb)), dir, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			b.AddTri(cIdx, ring[i], ring[(i+1)%segs])
		}
	}
}

// alchLathePt is a (radius, y) profile control point for a surface of revolution.
type alchLathePt struct {
	r float64
	y float64
}

func alchAddLathe(b *alchMeshBuilder, cx, cz float64, profile []alchLathePt, segs int, capBot, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for k := 0; k < len(profile)-1; k++ {
		pA := profile[k]
		pB := profile[k+1]
		dy := pB.y - pA.y
		dr := pB.r - pA.r
		segLen := math.Sqrt(dy*dy + dr*dr)
		if segLen < 1e-7 {
			continue
		}
		// Outward normal in (r, y) plane for upward profile is (dy, -dr).
		nr := dy / segLen
		ny := -dr / segLen
		v0 := float64(k) / float64(len(profile)-1)
		v1 := float64(k+1) / float64(len(profile)-1)

		for i := 0; i < segs; i++ {
			t0 := float64(i) / float64(segs)
			t1 := float64(i+1) / float64(segs)
			a0 := t0 * 2 * math.Pi
			a1 := t1 * 2 * math.Pi
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			q00 := [3]float64{cx + pA.r*c0, pA.y, cz + pA.r*s0}
			q10 := [3]float64{cx + pA.r*c1, pA.y, cz + pA.r*s1}
			q11 := [3]float64{cx + pB.r*c1, pB.y, cz + pB.r*s1}
			q01 := [3]float64{cx + pB.r*c0, pB.y, cz + pB.r*s0}

			n0 := alchVecNorm([3]float64{nr * c0, ny, nr * s0})
			n1 := alchVecNorm([3]float64{nr * c1, ny, nr * s1})

			i0 := b.AddVertex(q00, n0, t0, v0)
			i1 := b.AddVertex(q10, n1, t1, v0)
			i2 := b.AddVertex(q11, n1, t1, v1)
			i3 := b.AddVertex(q01, n0, t0, v1)
			b.AddTri(i0, i3, i2)
			b.AddTri(i0, i2, i1)
		}
	}
	first := profile[0]
	last := profile[len(profile)-1]
	if capBot && first.r > 1e-6 {
		cIdx := b.AddVertex([3]float64{cx, first.y, cz}, [3]float64{0, -1, 0}, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = b.AddVertex([3]float64{cx + first.r*c, first.y, cz + first.r*s}, [3]float64{0, -1, 0}, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			b.AddTri(cIdx, ring[i], ring[(i+1)%segs])
		}
	}
	if capTop && last.r > 1e-6 {
		cIdx := b.AddVertex([3]float64{cx, last.y, cz}, [3]float64{0, 1, 0}, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = b.AddVertex([3]float64{cx + last.r*c, last.y, cz + last.r*s}, [3]float64{0, 1, 0}, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			b.AddTri(cIdx, ring[(i+1)%segs], ring[i])
		}
	}
}

func alchAddSphere(b *alchMeshBuilder, cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 3 || segs < 4 || rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 {
		return
	}
	for r := 0; r < rings; r++ {
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		phi0 := (v0 - 0.5) * math.Pi
		phi1 := (v1 - 0.5) * math.Pi
		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)

		for s := 0; s < segs; s++ {
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			th0 := u0 * 2 * math.Pi
			th1 := u1 * 2 * math.Pi
			ct0, st0 := math.Cos(th0), math.Sin(th0)
			ct1, st1 := math.Cos(th1), math.Sin(th1)

			pt := func(cp, sp, ct, st float64) ([3]float64, [3]float64) {
				p := [3]float64{cx + rx*cp*ct, cy + ry*sp, cz + rz*cp*st}
				n := alchVecNorm([3]float64{(cp * ct) / rx, sp / ry, (cp * st) / rz})
				return p, n
			}
			p00, n00 := pt(cp0, sp0, ct0, st0)
			p10, n10 := pt(cp0, sp0, ct1, st1)
			p11, n11 := pt(cp1, sp1, ct1, st1)
			p01, n01 := pt(cp1, sp1, ct0, st0)

			i0 := b.AddVertex(p00, n00, u0, v0)
			i1 := b.AddVertex(p10, n10, u1, v0)
			i2 := b.AddVertex(p11, n11, u1, v1)
			i3 := b.AddVertex(p01, n01, u0, v1)
			if r > 0 {
				b.AddTri(i0, i3, i1)
			}
			if r < rings-1 {
				b.AddTri(i1, i3, i2)
			}
		}
	}
}

// alchAddTorus adds a torus centered at center whose major circle lies in the plane spanned by uAxis and vAxis.
func alchAddTorus(b *alchMeshBuilder, center, uAxis, vAxis [3]float64, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 6 || minSegs < 4 || majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	u := alchVecNorm(uAxis)
	w := alchVecNorm(alchVecCross(u, vAxis))
	v := alchVecNorm(alchVecCross(w, u))

	for i := 0; i < majSegs; i++ {
		tu0 := float64(i) / float64(majSegs)
		tu1 := float64(i+1) / float64(majSegs)
		a0 := tu0 * 2 * math.Pi
		a1 := tu1 * 2 * math.Pi
		ca0, sa0 := math.Cos(a0), math.Sin(a0)
		ca1, sa1 := math.Cos(a1), math.Sin(a1)

		rad0 := alchVecAdd(alchVecScale(u, ca0), alchVecScale(v, sa0))
		rad1 := alchVecAdd(alchVecScale(u, ca1), alchVecScale(v, sa1))
		c0 := alchVecAdd(center, alchVecScale(rad0, majorR))
		c1 := alchVecAdd(center, alchVecScale(rad1, majorR))

		for j := 0; j < minSegs; j++ {
			tv0 := float64(j) / float64(minSegs)
			tv1 := float64(j+1) / float64(minSegs)
			b0 := tv0 * 2 * math.Pi
			b1 := tv1 * 2 * math.Pi
			cb0, sb0 := math.Cos(b0), math.Sin(b0)
			cb1, sb1 := math.Cos(b1), math.Sin(b1)

			n00 := alchVecNorm(alchVecAdd(alchVecScale(rad0, cb0), alchVecScale(w, sb0)))
			n10 := alchVecNorm(alchVecAdd(alchVecScale(rad1, cb0), alchVecScale(w, sb0)))
			n11 := alchVecNorm(alchVecAdd(alchVecScale(rad1, cb1), alchVecScale(w, sb1)))
			n01 := alchVecNorm(alchVecAdd(alchVecScale(rad0, cb1), alchVecScale(w, sb1)))

			p00 := alchVecAdd(c0, alchVecScale(n00, minorR))
			p10 := alchVecAdd(c1, alchVecScale(n10, minorR))
			p11 := alchVecAdd(c1, alchVecScale(n11, minorR))
			p01 := alchVecAdd(c0, alchVecScale(n01, minorR))

			i0 := b.AddVertex(p00, n00, tu0, tv0)
			i1 := b.AddVertex(p10, n10, tu1, tv0)
			i2 := b.AddVertex(p11, n11, tu1, tv1)
			i3 := b.AddVertex(p01, n01, tu0, tv1)
			b.AddTri(i0, i1, i2)
			b.AddTri(i0, i2, i3)
		}
	}
}

// alchAddHelixTube sweeps a circular coil around a vertical axis (cx, cz) from y0 to y1.
func alchAddHelixTube(b *alchMeshBuilder, cx, cz, y0, y1, coilR, tubeR, turns float64, steps, segs int) {
	if steps < 8 || segs < 4 {
		return
	}
	var prev [3]float64
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		ang := t * turns * 2 * math.Pi
		cur := [3]float64{
			cx + coilR*math.Cos(ang),
			y0 + t*(y1-y0),
			cz + coilR*math.Sin(ang),
		}
		if i > 0 {
			alchAddTube(b, prev, cur, tubeR, tubeR, segs, i == 1, i == steps)
		}
		prev = cur
	}
}

// alchAddCrystalShard adds a faceted hexagonal crystal shard from base along dir of given length and radius.
func alchAddCrystalShard(b *alchMeshBuilder, base, dir [3]float64, length, radius float64) {
	d := alchVecNorm(dir)
	shaftEnd := alchVecAdd(base, alchVecScale(d, length*0.72))
	tip := alchVecAdd(base, alchVecScale(d, length))
	alchAddTube(b, base, shaftEnd, radius*0.92, radius, 6, true, false)
	alchAddTube(b, shaftEnd, tip, radius, 0.002, 6, false, true)
}

// alchAddPotionBottle adds a detailed glass potion bottle with glowing liquid core and cork stopper.
func alchAddPotionBottle(bs *alchBuilderSet, cx, yBase, cz, radius, height float64, primaryLiquid bool) {
	bodyH := height * 0.62
	neckH := height * 0.24
	corkH := height * 0.14
	neckR := radius * 0.36

	// Outer glass silhouette.
	glassProf := []alchLathePt{
		{r: radius * 0.72, y: yBase},
		{r: radius, y: yBase + bodyH*0.25},
		{r: radius * 0.96, y: yBase + bodyH*0.76},
		{r: neckR, y: yBase + bodyH},
		{r: neckR, y: yBase + bodyH + neckH*0.85},
		{r: neckR * 1.28, y: yBase + bodyH + neckH},
	}
	alchAddLathe(&bs.flaskGlass, cx, cz, glassProf, 12, true, true)

	// Glowing potion fill slightly proud at mid-band so emissive reads clearly.
	liqBuilder := &bs.potionPrimary
	if !primaryLiquid {
		liqBuilder = &bs.potionSecondary
	}
	liqProf := []alchLathePt{
		{r: radius * 0.76, y: yBase + bodyH*0.08},
		{r: radius * 1.03, y: yBase + bodyH*0.26},
		{r: radius * 1.02, y: yBase + bodyH*0.66},
		{r: radius * 0.84, y: yBase + bodyH*0.74},
	}
	alchAddLathe(liqBuilder, cx, cz, liqProf, 12, true, true)

	// Cork stopper.
	alchAddCylinder(&bs.cork, cx, yBase+bodyH+neckH*0.88, yBase+bodyH+neckH+corkH, cz, neckR*0.85, neckR*1.05, 8, false, true)
}

// alchAddCandle adds a melting wax candle with a brass dish and glowing flame.
func alchAddCandle(bs *alchBuilderSet, cx, yBase, cz, radius, height float64) {
	// Brass saucer dish.
	alchAddCylinder(&bs.brass, cx, yBase, yBase+0.015, cz, radius*1.85, radius*2.10, 12, true, true)
	// Wax body.
	alchAddCylinder(&bs.parchment, cx, yBase+0.015, yBase+0.015+height, cz, radius*1.08, radius*0.92, 10, true, true)
	// Wax drip lobe.
	alchAddSphere(&bs.parchment, cx+radius*0.82, yBase+0.015+height*0.65, cz+radius*0.25, radius*0.32, height*0.18, radius*0.32, 6, 8)
	// Glowing teardrop flame.
	alchAddSphere(&bs.crystalFlame, cx, yBase+0.015+height+radius*1.45, cz, radius*0.58, radius*1.35, radius*0.58, 6, 8)
}

// --- Preset 1: alembic-table ---
func alchBuildAlembicTable(bs *alchBuilderSet, ox, oz, yaw float64, rng *alchRNG) {
	// Work in local coordinates then transform if needed; for study placement we apply a local sub-builder.
	var sub alchBuilderSet
	tW, tD, tH := 2.20, 0.95, 0.86
	topThick := 0.08
	legW := 0.10

	// Heavy oak tabletop with bevelled underside trim.
	alchAddBox(&sub.agedOak, 0, tH-topThick*0.5, 0, tW, topThick, tD)
	alchAddBox(&sub.darkTimber, 0, tH-topThick-0.035, 0, tW-0.12, 0.07, tD-0.12)

	// Four sturdy timber legs with iron corner brackets and lower stretcher shelf.
	legX := tW*0.5 - 0.14
	legZ := tD*0.5 - 0.13
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx, lz := sx*legX, sz*legZ
			alchAddBox(&sub.darkTimber, lx, (tH-topThick)*0.5, lz, legW, tH-topThick, legW)
			alchAddBox(&sub.darkIron, lx, 0.04, lz, legW+0.025, 0.08, legW+0.025)
			alchAddBox(&sub.brass, lx, tH-topThick-0.04, lz, legW+0.02, 0.06, legW+0.02)
		}
	}
	// Lower shelf & cross stretchers.
	shelfY := 0.24
	alchAddBox(&sub.agedOak, 0, shelfY, 0, tW-0.22, 0.045, tD-0.22)
	alchAddBox(&sub.darkTimber, 0, shelfY-0.03, -legZ, tW-0.20, 0.05, 0.06)
	alchAddBox(&sub.darkTimber, 0, shelfY-0.03, legZ, tW-0.20, 0.05, 0.06)

	// Under-table drawer with brass pull.
	alchAddBox(&sub.agedOak, 0, tH-topThick-0.09, tD*0.5-0.07, 0.72, 0.11, 0.04)
	alchAddTorus(&sub.brass, [3]float64{0, tH - topThick - 0.09, tD*0.5 - 0.03}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, 0.032, 0.008, 12, 6)

	// --- Left apparatus: Spirit burner + tripod + brass-framed alembic retort ---
	bx, bz := -0.58, 0.02
	// Copper spirit burner reservoir + wick collar + glowing flame.
	alchAddCylinder(&sub.copper, bx, tH, tH+0.09, bz, 0.11, 0.09, 14, true, true)
	alchAddCylinder(&sub.brass, bx, tH+0.09, tH+0.12, bz, 0.035, 0.03, 10, true, true)
	alchAddSphere(&sub.crystalFlame, bx, tH+0.17, bz, 0.038, 0.068, 0.038, 8, 10)

	// Iron tripod stand with brass ring cradling the retort bulb.
	ringY := tH + 0.28
	alchAddTorus(&sub.brass, [3]float64{bx, ringY, bz}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, 0.17, 0.015, 18, 8)
	for i := 0; i < 3; i++ {
		ang := float64(i)*2*math.Pi/3 + 0.35
		topP := [3]float64{bx + 0.16*math.Cos(ang), ringY, bz + 0.16*math.Sin(ang)}
		botP := [3]float64{bx + 0.22*math.Cos(ang), tH, bz + 0.22*math.Sin(ang)}
		alchAddTube(&sub.darkIron, botP, topP, 0.015, 0.013, 8, true, true)
	}

	// Boiling glass retort bulb + glowing primary potion inside + brass collar.
	bulbY := ringY + 0.12
	alchAddSphere(&sub.flaskGlass, bx, bulbY, bz, 0.19, 0.18, 0.19, 12, 16)
	alchAddSphere(&sub.potionPrimary, bx, bulbY-0.02, bz, 0.196, 0.11, 0.196, 8, 14)
	alchAddTorus(&sub.brass, [3]float64{bx, bulbY + 0.16, bz}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, 0.085, 0.016, 14, 8)

	// Brass-framed alembic dome and swan-neck condenser bridge leading right.
	alchAddLathe(&sub.copper, bx, bz, []alchLathePt{
		{r: 0.085, y: bulbY + 0.16},
		{r: 0.12, y: bulbY + 0.26},
		{r: 0.095, y: bulbY + 0.36},
		{r: 0.038, y: bulbY + 0.44},
	}, 14, false, true)
	// Swan-neck copper transfer pipe from dome to condenser column.
	p0 := [3]float64{bx + 0.02, bulbY + 0.43, bz}
	p1 := [3]float64{bx + 0.24, bulbY + 0.56, bz}
	p2 := [3]float64{0.08, bulbY + 0.48, bz}
	p3 := [3]float64{0.26, tH + 0.72, bz}
	alchAddTube(&sub.copper, p0, p1, 0.026, 0.024, 10, true, true)
	alchAddTube(&sub.copper, p1, p2, 0.024, 0.022, 10, true, true)
	alchAddTube(&sub.copper, p2, p3, 0.022, 0.020, 10, true, true)

	// --- Center apparatus: Brass-framed coiled copper condenser tower ---
	cx, cz := 0.26, 0.02
	// Base plinth & vertical brass support rods.
	alchAddCylinder(&sub.brass, cx, tH, tH+0.04, cz, 0.20, 0.18, 16, true, true)
	alchAddCylinder(&sub.brass, cx, tH+0.72, tH+0.76, cz, 0.18, 0.18, 16, true, true)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		rx, rz := cx+0.16*math.Cos(ang), cz+0.16*math.Sin(ang)
		alchAddCylinder(&sub.brass, rx, tH+0.04, tH+0.74, rz, 0.013, 0.013, 8, true, true)
	}
	// Glass jacket cylinder & helical copper condenser coil inside.
	alchAddCylinder(&sub.flaskGlass, cx, tH+0.04, tH+0.72, cz, 0.135, 0.135, 16, false, false)
	alchAddHelixTube(&sub.copper, cx, cz, tH+0.10, tH+0.68, 0.085, 0.016, 4.5, 44, 8)
	// Glowing distillate drip spout to receiving flask.
	alchAddTube(&sub.copper, [3]float64{cx + 0.08, tH + 0.12, cz}, [3]float64{cx + 0.36, tH + 0.28, cz}, 0.016, 0.014, 8, true, true)

	// --- Right apparatus: Bubbling receiving flasks & rack of reagent vials ---
	alchAddPotionBottle(&sub, cx+0.42, tH, cz, 0.13, 0.34, true)
	// Bubbling foam spheres rising from neck.
	alchAddSphere(&sub.potionPrimary, cx+0.42, tH+0.37, cz, 0.032, 0.032, 0.032, 6, 8)
	alchAddSphere(&sub.potionPrimary, cx+0.45, tH+0.43, cz+0.02, 0.022, 0.022, 0.022, 6, 8)

	// Secondary bubbling conical flasks & test-tube rack.
	alchAddPotionBottle(&sub, 0.84, tH, -0.20, 0.085, 0.26, false)
	alchAddPotionBottle(&sub, 0.72, tH, 0.24, 0.075, 0.22, true)
	// Wooden test-tube rack on back-left.
	alchAddBox(&sub.darkTimber, -0.05, tH+0.015, -0.28, 0.36, 0.03, 0.11)
	alchAddBox(&sub.darkTimber, -0.05, tH+0.13, -0.28, 0.36, 0.02, 0.10)
	alchAddBox(&sub.darkTimber, -0.21, tH+0.075, -0.28, 0.025, 0.13, 0.10)
	alchAddBox(&sub.darkTimber, 0.11, tH+0.075, -0.28, 0.025, 0.13, 0.10)
	for i := 0; i < 4; i++ {
		vx := -0.15 + float64(i)*0.095
		vh := 0.20 + rng.RangeF(-0.015, 0.02)
		alchAddPotionBottle(&sub, vx, tH+0.03, -0.28, 0.026, vh, i%2 == 0)
	}

	// Lower shelf storage flasks and parchment scroll.
	alchAddPotionBottle(&sub, -0.52, shelfY+0.022, 0.04, 0.11, 0.30, false)
	alchAddPotionBottle(&sub, -0.22, shelfY+0.022, -0.06, 0.095, 0.26, true)
	alchAddCylinder(&sub.parchment, 0.45, shelfY+0.05, shelfY+0.09, 0.05, 0.035, 0.035, 10, true, true)
	alchAddCandle(&sub, -0.92, tH, 0.26, 0.026, 0.13)

	alchMergeTransformed(bs, &sub, ox, 0, oz, yaw)
}

// --- Preset 2: potion-shelf ---
func alchBuildPotionShelf(bs *alchBuilderSet, ox, oz, yaw float64, rng *alchRNG) {
	var sub alchBuilderSet
	w, d, h := 1.65, 0.55, 2.35
	sideT := 0.065
	backT := 0.04

	// Base plinth & lower cabinet with labeled apothecary drawers.
	baseH := 0.68
	alchAddBox(&sub.darkTimber, 0, 0.05, 0, w, 0.10, d)
	alchAddBox(&sub.agedOak, 0, baseH*0.5+0.05, -0.02, w-0.06, baseH-0.10, d-0.06)
	alchAddBox(&sub.darkTimber, 0, baseH+0.025, 0, w+0.04, 0.05, d+0.04)

	// 2 rows x 3 cols of apothecary drawers with parchment labels and brass pulls.
	drawerW := (w - 0.20) / 3.0
	for row := 0; row < 2; row++ {
		dy := 0.24 + float64(row)*0.24
		for col := 0; col < 3; col++ {
			dx := -drawerW + float64(col)*drawerW
			alchAddBox(&sub.darkTimber, dx, dy, d*0.5-0.035, drawerW-0.04, 0.19, 0.04)
			alchAddBox(&sub.parchment, dx, dy+0.03, d*0.5-0.012, drawerW*0.42, 0.055, 0.008)
			alchAddBox(&sub.brass, dx, dy-0.04, d*0.5-0.008, 0.06, 0.022, 0.025)
		}
	}

	// Upper cabinet side panels, back panel, and stepped Gothic crown cornice.
	upperY0 := baseH + 0.05
	upperH := h - upperY0 - 0.14
	alchAddBox(&sub.agedOak, -w*0.5+sideT*0.5, upperY0+upperH*0.5, -0.02, sideT, upperH, d-0.08)
	alchAddBox(&sub.agedOak, w*0.5-sideT*0.5, upperY0+upperH*0.5, -0.02, sideT, upperH, d-0.08)
	alchAddBox(&sub.darkTimber, 0, upperY0+upperH*0.5, -d*0.5+backT*0.5+0.02, w-sideT, upperH, backT)
	// Crown molding & decorative brass corner finials.
	alchAddBox(&sub.darkTimber, 0, h-0.11, 0, w+0.08, 0.07, d+0.06)
	alchAddBox(&sub.agedOak, 0, h-0.045, 0, w+0.14, 0.06, d+0.10)
	for _, sx := range []float64{-1, 1} {
		alchAddCylinder(&sub.brass, sx*(w*0.5-0.04), h-0.015, h+0.05, d*0.5-0.04, 0.032, 0.008, 10, true, true)
	}

	// 4 upper shelves packed with rows of glowing glass elixir vials & corked flasks.
	shelfYs := []float64{upperY0 + 0.02, upperY0 + 0.40, upperY0 + 0.78, upperY0 + 1.14}
	for sIdx, sy := range shelfYs {
		if sIdx > 0 {
			alchAddBox(&sub.agedOak, 0, sy-0.018, -0.01, w-sideT*1.8, 0.036, d-0.12)
		}
		// Place 5 to 6 varied bottles per shelf.
		count := 5 + (sIdx % 2)
		span := w - 0.34
		for i := 0; i < count; i++ {
			t := float64(i) / float64(count-1)
			bx := -span*0.5 + t*span + rng.RangeF(-0.02, 0.02)
			bz := rng.RangeF(-0.07, 0.09)
			rad := 0.048 + rng.RangeF(0.0, 0.026)
			bh := 0.18 + rng.RangeF(0.0, 0.11)
			primary := (sIdx+i)%2 == 0
			alchAddPotionBottle(&sub, bx, sy, bz, rad, bh, primary)
		}
	}

	// Brass side hanging hooks & glowing accent lantern vial on the top cornice.
	alchAddBox(&sub.brass, 0, h-0.11, d*0.5+0.035, 0.24, 0.045, 0.02)
	alchAddCandle(&sub, -w*0.32, h-0.015, 0.02, 0.025, 0.12)
	alchAddCandle(&sub, w*0.32, h-0.015, 0.02, 0.025, 0.10)

	alchMergeTransformed(bs, &sub, ox, 0, oz, yaw)
}

// --- Preset 3: herb-rack ---
func alchBuildHerbRack(bs *alchBuilderSet, ox, oz, yaw float64, rng *alchRNG) {
	var sub alchBuilderSet
	w, d, h := 1.75, 0.65, 2.05

	// A-frame freestanding timber drying rack with sturdy base feet.
	postX := w*0.5 - 0.12
	for _, sx := range []float64{-1, 1} {
		px := sx * postX
		// Base runner foot.
		alchAddBox(&sub.darkTimber, px, 0.04, 0, 0.10, 0.08, d)
		// Twin angled A-frame legs meeting at top cap.
		alchAddTube(&sub.agedOak, [3]float64{px, 0.06, -d * 0.42}, [3]float64{px, h - 0.08, -0.04}, 0.042, 0.036, 8, true, true)
		alchAddTube(&sub.agedOak, [3]float64{px, 0.06, d * 0.42}, [3]float64{px, h - 0.08, 0.04}, 0.042, 0.036, 8, true, true)
		// Iron corner strap at apex.
		alchAddBox(&sub.darkIron, px, h-0.07, 0, 0.11, 0.09, 0.14)
	}

	// Lower slatted sorting platform and two horizontal hanging bars.
	platY := 0.34
	alchAddBox(&sub.agedOak, 0, platY, 0, w-0.22, 0.045, d-0.16)
	barYs := []float64{1.26, 1.88}
	for _, by := range barYs {
		alchAddTube(&sub.darkTimber, [3]float64{-postX - 0.06, by, 0}, [3]float64{postX + 0.06, by, 0}, 0.026, 0.026, 10, true, true)
		// Brass end-caps.
		alchAddCylinder(&sub.brass, -postX-0.06, by-0.03, by+0.03, 0, 0.034, 0.034, 8, true, true)
		alchAddCylinder(&sub.brass, postX+0.06, by-0.03, by+0.03, 0, 0.034, 0.034, 8, true, true)
	}

	// Hanging bundled dried herbs and garlic/flower sprigs along both bars.
	for rowIdx, by := range barYs {
		bundles := 6
		span := w - 0.46
		for i := 0; i < bundles; i++ {
			t := float64(i) / float64(bundles-1)
			hx := -span*0.5 + t*span + rng.RangeF(-0.02, 0.02)
			hz := rng.RangeF(-0.04, 0.04)
			bLen := 0.36 + rng.RangeF(0.0, 0.14)

			// Twine hanger & knot wrap.
			alchAddTube(&sub.cork, [3]float64{hx, by, hz}, [3]float64{hx, by - 0.09, hz}, 0.008, 0.008, 6, true, true)
			alchAddTorus(&sub.cork, [3]float64{hx, by - 0.10, hz}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, 0.024, 0.009, 10, 6)

			if (rowIdx+i)%3 == 0 {
				// Garlic / luminous flower sprig braid.
				for k := 0; k < 4; k++ {
					gy := by - 0.14 - float64(k)*0.075
					gx := hx + float64((k%2)*2-1)*0.025
					alchAddSphere(&sub.parchment, gx, gy, hz, 0.036, 0.042, 0.036, 6, 8)
				}
				// Glowing luminescent blossom accents at bottom of sprig.
				alchAddSphere(&sub.potionSecondary, hx, by-0.14-3.6*0.075, hz, 0.028, 0.034, 0.028, 6, 8)
			} else {
				// Tapered dried herb bundle (3 clustered leafy cones).
				for s := 0; s < 3; s++ {
					ang := float64(s) * 2 * math.Pi / 3
					dx := 0.025 * math.Cos(ang)
					dz := 0.025 * math.Sin(ang)
					alchAddTube(&sub.driedHerbs,
						[3]float64{hx, by - 0.09, hz},
						[3]float64{hx + dx*2.0, by - 0.09 - bLen, hz + dz*2.0},
						0.020, 0.058, 7, true, true)
				}
			}
		}
	}

	// Three woven sorting baskets resting on the lower timber platform.
	basketXs := []float64{-0.48, 0.0, 0.48}
	for bIdx, bx := range basketXs {
		bProf := []alchLathePt{
			{r: 0.15, y: platY + 0.022},
			{r: 0.20, y: platY + 0.14},
			{r: 0.22, y: platY + 0.24},
			{r: 0.19, y: platY + 0.24},
			{r: 0.16, y: platY + 0.08},
		}
		alchAddLathe(&sub.cork, bx, 0, bProf, 14, true, false)
		// Rim braid.
		alchAddTorus(&sub.darkTimber, [3]float64{bx, platY + 0.24, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, 0.205, 0.016, 14, 6)
		// Heaped sorted herbs and glowing dried spores inside.
		alchAddSphere(&sub.driedHerbs, bx, platY+0.21, 0, 0.17, 0.075, 0.17, 6, 10)
		if bIdx == 1 {
			alchAddSphere(&sub.potionPrimary, bx+0.03, platY+0.26, 0.02, 0.055, 0.04, 0.055, 6, 8)
		}
	}

	alchMergeTransformed(bs, &sub, ox, 0, oz, yaw)
}

// --- Preset 4: mortar-pedestal ---
func alchBuildMortarPedestal(bs *alchBuilderSet, ox, oz, yaw float64, rng *alchRNG) {
	var sub alchBuilderSet

	// Stepped octagonal carved stone alchemical plinth.
	alchAddCylinder(&sub.carvedStone, 0, 0.0, 0.10, 0, 0.46, 0.44, 8, true, true)
	alchAddCylinder(&sub.carvedStone, 0, 0.10, 0.18, 0, 0.39, 0.35, 8, true, true)
	alchAddCylinder(&sub.carvedStone, 0, 0.18, 0.78, 0, 0.30, 0.28, 8, true, true)
	alchAddCylinder(&sub.carvedStone, 0, 0.78, 0.90, 0, 0.36, 0.42, 8, true, true)

	// Brass arcane collar rings and glowing rune inlays around the shaft.
	alchAddTorus(&sub.brass, [3]float64{0, 0.20, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, 0.31, 0.018, 16, 8)
	alchAddTorus(&sub.brass, [3]float64{0, 0.77, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, 0.30, 0.018, 16, 8)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		rx, rz := 0.295*math.Cos(ang), 0.295*math.Sin(ang)
		alchAddYawBox(&sub.potionSecondary, rx, 0.48, rz, 0.08, 0.24, 0.025, -ang+math.Pi*0.5)
	}

	// Oversized granite mortar bowl centered on top of plinth.
	mBase := 0.90
	mortarProf := []alchLathePt{
		{r: 0.16, y: mBase},
		{r: 0.22, y: mBase + 0.06},
		{r: 0.27, y: mBase + 0.20},
		{r: 0.26, y: mBase + 0.31},
		{r: 0.21, y: mBase + 0.31},
		{r: 0.17, y: mBase + 0.12},
	}
	alchAddLathe(&sub.carvedStone, 0, 0, mortarProf, 16, true, false)
	// Brass rim band on mortar.
	alchAddTorus(&sub.brass, [3]float64{0, mBase + 0.29, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, 0.265, 0.012, 16, 6)
	// Glowing crushed alchemical paste inside mortar.
	alchAddSphere(&sub.potionPrimary, 0, mBase+0.16, 0, 0.165, 0.05, 0.165, 6, 12)

	// Angled heavy granite pestle resting inside mortar.
	pTilt := 0.38 + rng.RangeF(-0.05, 0.05)
	alchAddTube(&sub.carvedStone,
		[3]float64{-0.04, mBase + 0.15, -0.02},
		[3]float64{0.19 * math.Sin(pTilt), mBase + 0.48, 0.19 * math.Cos(pTilt)},
		0.055, 0.036, 12, true, true)

	// Three surrounding brass bowls of glowing rune dust on the plinth ledge.
	for i := 0; i < 3; i++ {
		ang := float64(i)*2*math.Pi/3 + 0.45
		bx, bz := 0.32*math.Cos(ang), 0.32*math.Sin(ang)
		alchAddLathe(&sub.brass, bx, bz, []alchLathePt{
			{r: 0.055, y: mBase},
			{r: 0.088, y: mBase + 0.055},
			{r: 0.078, y: mBase + 0.060},
		}, 12, true, false)
		dustBuilder := &sub.potionPrimary
		if i%2 == 1 {
			dustBuilder = &sub.potionSecondary
		}
		alchAddSphere(dustBuilder, bx, mBase+0.055, bz, 0.070, 0.034, 0.070, 6, 10)
	}

	alchMergeTransformed(bs, &sub, ox, 0, oz, yaw)
}

// --- Preset 5: crystal-crucible ---
func alchBuildCrystalCrucible(bs *alchBuilderSet, ox, oz, yaw float64, rng *alchRNG) {
	var sub alchBuilderSet

	// Heavy iron base ring and 4 curved dark-iron claw legs.
	alchAddTorus(&sub.darkIron, [3]float64{0, 0.05, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, 0.44, 0.045, 20, 8)
	alchAddCylinder(&sub.carvedStone, 0, 0.0, 0.07, 0, 0.40, 0.38, 12, true, true)

	bowlY := 0.72
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		c, s := math.Cos(ang), math.Sin(ang)
		foot := [3]float64{0.46 * c, 0.04, 0.46 * s}
		knee := [3]float64{0.34 * c, 0.42, 0.34 * s}
		rim := [3]float64{0.42 * c, bowlY + 0.14, 0.42 * s}
		claw := [3]float64{0.46 * c, bowlY + 0.30, 0.46 * s}
		alchAddTube(&sub.darkIron, foot, knee, 0.042, 0.034, 8, true, true)
		alchAddTube(&sub.darkIron, knee, rim, 0.034, 0.030, 8, true, true)
		alchAddTube(&sub.brass, rim, claw, 0.028, 0.012, 8, true, true)
	}

	// Bronze-and-iron transmutation brazier basin.
	brazierProf := []alchLathePt{
		{r: 0.12, y: bowlY - 0.12},
		{r: 0.32, y: bowlY - 0.02},
		{r: 0.44, y: bowlY + 0.16},
		{r: 0.38, y: bowlY + 0.18},
		{r: 0.24, y: bowlY + 0.04},
	}
	alchAddLathe(&sub.copper, 0, 0, brazierProf, 18, true, false)
	alchAddTorus(&sub.brass, [3]float64{0, bowlY + 0.16, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, 0.43, 0.028, 20, 8)
	// Glowing transmutation embers in basin.
	alchAddSphere(&sub.potionPrimary, 0, bowlY+0.09, 0, 0.28, 0.06, 0.28, 6, 12)

	// Orbiting tilted brass containment rings around the levitating crystal cluster.
	cCenter := [3]float64{0, 1.32, 0}
	alchAddTorus(&sub.brass, cCenter, [3]float64{1, 0.25, 0}, [3]float64{0, 0.20, 1}, 0.42, 0.016, 22, 8)
	alchAddTorus(&sub.brass, cCenter, [3]float64{0.85, -0.45, 0.20}, [3]float64{-0.20, 0.35, 0.90}, 0.34, 0.013, 20, 8)

	// Levitating philosopher's crystal cluster (central spire + 6 radiating shards).
	alchAddCrystalShard(&sub.crystalFlame, [3]float64{0, 1.04, 0}, [3]float64{0, 1, 0}, 0.78, 0.105)
	alchAddCrystalShard(&sub.crystalFlame, [3]float64{0, 1.24, 0}, [3]float64{0, -1, 0}, 0.30, 0.075)
	for i := 0; i < 6; i++ {
		ang := float64(i)*math.Pi/3 + rng.RangeF(-0.12, 0.12)
		tilt := 0.36 + rng.RangeF(-0.08, 0.12)
		dir := [3]float64{math.Sin(tilt) * math.Cos(ang), math.Cos(tilt), math.Sin(tilt) * math.Sin(ang)}
		base := [3]float64{0.07 * math.Cos(ang), 1.14 + rng.RangeF(-0.04, 0.06), 0.07 * math.Sin(ang)}
		shardLen := 0.36 + rng.RangeF(0.0, 0.16)
		shardRad := 0.045 + rng.RangeF(0.0, 0.022)
		if i%2 == 0 {
			alchAddCrystalShard(&sub.crystalFlame, base, dir, shardLen, shardRad)
		} else {
			alchAddCrystalShard(&sub.potionSecondary, base, dir, shardLen*0.85, shardRad*0.9)
		}
	}

	alchMergeTransformed(bs, &sub, ox, 0, oz, yaw)
}

// --- Preset 6: grimoire-desk ---
func alchBuildGrimoireDesk(bs *alchBuilderSet, ox, oz, yaw float64, rng *alchRNG) {
	var sub alchBuilderSet
	w, d := 1.15, 0.85

	// Carved oak pedestal lectern base with splayed feet.
	alchAddBox(&sub.darkTimber, 0, 0.05, 0, 0.82, 0.10, 0.68)
	alchAddBox(&sub.agedOak, 0, 0.14, 0, 0.68, 0.08, 0.56)
	// Twin fluted side cheeks + central book cubby.
	alchAddBox(&sub.agedOak, -0.34, 0.56, 0, 0.09, 0.78, 0.50)
	alchAddBox(&sub.agedOak, 0.34, 0.56, 0, 0.09, 0.78, 0.50)
	alchAddBox(&sub.darkTimber, 0, 0.48, 0, 0.62, 0.05, 0.44)
	alchAddBox(&sub.darkTimber, 0, 0.72, -0.18, 0.62, 0.46, 0.05)

	// Stacked spare leather tomes on the lower cubby shelf.
	alchAddBox(&sub.leather, -0.14, 0.535, 0.02, 0.24, 0.06, 0.30)
	alchAddBox(&sub.parchment, -0.14, 0.535, 0.03, 0.21, 0.046, 0.28)
	alchAddYawBox(&sub.leather, -0.12, 0.59, 0.01, 0.22, 0.05, 0.28, 0.18)

	// Slanted lectern desktop surface (tilted toward +Z viewer).
	slope := 0.24
	cs, sn := math.Cos(slope), math.Sin(slope)
	deskCenter := [3]float64{0, 1.02, 0.02}
	right := [3]float64{1, 0, 0}
	up := [3]float64{0, cs, sn}
	fwd := [3]float64{0, -sn, cs}
	alchAddOrientedBox(&sub.agedOak, deskCenter, right, up, fwd, w, 0.065, d)
	// Front book-stop ledge lip.
	lipPos := alchVecAdd(deskCenter, alchVecAdd(alchVecScale(fwd, d*0.5-0.025), alchVecScale(up, 0.05)))
	alchAddOrientedBox(&sub.darkTimber, lipPos, right, up, fwd, w, 0.045, 0.035)
	// Brass corner clasps on desktop.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cp := alchVecAdd(deskCenter, alchVecAdd(alchVecScale(right, sx*(w*0.5-0.04)), alchVecAdd(alchVecScale(fwd, sz*(d*0.5-0.04)), alchVecScale(up, 0.035))))
			alchAddOrientedBox(&sub.brass, cp, right, up, fwd, 0.08, 0.015, 0.08)
		}
	}

	// Open leather-bound alchemical grimoire centered on the slanted surface.
	bookOrigin := alchVecAdd(deskCenter, alchVecAdd(alchVecScale(up, 0.045), alchVecScale(right, -0.06)))
	// Left & right leather covers.
	alchAddOrientedBox(&sub.leather, alchVecAdd(bookOrigin, alchVecScale(right, -0.18)), right, up, fwd, 0.34, 0.022, 0.44)
	alchAddOrientedBox(&sub.leather, alchVecAdd(bookOrigin, alchVecScale(right, 0.18)), right, up, fwd, 0.34, 0.022, 0.44)
	// Open parchment page blocks + glowing arcane diagram seal on right page.
	alchAddOrientedBox(&sub.parchment, alchVecAdd(bookOrigin, alchVecAdd(alchVecScale(right, -0.17), alchVecScale(up, 0.024))), right, up, fwd, 0.30, 0.032, 0.40)
	alchAddOrientedBox(&sub.parchment, alchVecAdd(bookOrigin, alchVecAdd(alchVecScale(right, 0.17), alchVecScale(up, 0.024))), right, up, fwd, 0.30, 0.032, 0.40)
	alchAddOrientedBox(&sub.potionPrimary, alchVecAdd(bookOrigin, alchVecAdd(alchVecScale(right, 0.17), alchVecScale(up, 0.042))), right, up, fwd, 0.14, 0.006, 0.14)

	// Inkwell & feather quill on right side of desk.
	inkY := 1.06
	alchAddCylinder(&sub.flaskGlass, 0.38, inkY, inkY+0.075, 0.08, 0.042, 0.030, 10, true, true)
	alchAddCylinder(&sub.brass, 0.38, inkY+0.075, inkY+0.095, 0.08, 0.026, 0.026, 10, true, true)
	alchAddTube(&sub.parchment, [3]float64{0.38, inkY + 0.07, 0.08}, [3]float64{0.48 + rng.RangeF(-0.02, 0.02), inkY + 0.34, 0.02}, 0.006, 0.022, 6, true, true)

	// Brass astrolabe mounted on the back-right corner of the desk.
	astroX, astroY, astroZ := 0.38, 1.12, -0.22
	alchAddCylinder(&sub.brass, astroX, astroY, astroY+0.03, astroZ, 0.085, 0.065, 12, true, true)
	alchAddCylinder(&sub.brass, astroX, astroY+0.03, astroY+0.14, astroZ, 0.016, 0.014, 8, true, true)
	astroC := [3]float64{astroX, astroY + 0.27, astroZ}
	alchAddTorus(&sub.brass, astroC, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, 0.13, 0.012, 18, 6)
	alchAddTorus(&sub.brass, astroC, [3]float64{0.5, 0, 0.866}, [3]float64{0, 1, 0}, 0.11, 0.010, 16, 6)
	alchAddTorus(&sub.copper, astroC, [3]float64{1, 0.3, 0}, [3]float64{0, 0.3, 1}, 0.09, 0.008, 16, 6)
	alchAddSphere(&sub.crystalFlame, astroX, astroY+0.27, astroZ, 0.028, 0.028, 0.028, 6, 8)

	// Pair of melting candles on the back-left corner.
	alchAddCandle(&sub, -0.44, 1.11, -0.22, 0.026, 0.16)
	alchAddCandle(&sub, -0.35, 1.10, -0.14, 0.022, 0.10)

	alchMergeTransformed(bs, &sub, ox, 0, oz, yaw)
}

// --- Preset 7: elixir-barrel ---
func alchBuildElixirBarrel(bs *alchBuilderSet, ox, oz, yaw float64, rng *alchRNG) {
	var sub alchBuilderSet

	// Heavy timber cradle stand resting on y = 0.
	standH := 0.36
	alchAddBox(&sub.darkTimber, -0.36, standH*0.5, 0, 0.12, standH, 0.78)
	alchAddBox(&sub.darkTimber, 0.36, standH*0.5, 0, 0.12, standH, 0.78)
	alchAddBox(&sub.agedOak, 0, 0.14, 0, 0.82, 0.08, 0.20)

	// Upright brass-banded oak distillation vat (bulging stave profile).
	vatY0 := standH
	vatH := 1.02
	vatProf := []alchLathePt{
		{r: 0.38, y: vatY0},
		{r: 0.45, y: vatY0 + vatH*0.25},
		{r: 0.47, y: vatY0 + vatH*0.50},
		{r: 0.45, y: vatY0 + vatH*0.75},
		{r: 0.39, y: vatY0 + vatH},
	}
	alchAddLathe(&sub.agedOak, 0, 0, vatProf, 18, true, true)

	// Four hammered brass barrel hoops.
	hoopSpecs := [][2]float64{
		{vatY0 + 0.10, 0.42},
		{vatY0 + 0.34, 0.468},
		{vatY0 + 0.68, 0.468},
		{vatY0 + 0.92, 0.42},
	}
	for _, hs := range hoopSpecs {
		alchAddTorus(&sub.brass, [3]float64{0, hs[0], 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, hs[1], 0.018, 20, 8)
	}

	// Copper top fermentation dome, pressure gauge, and relief valve.
	domeY := vatY0 + vatH
	alchAddCylinder(&sub.copper, 0, domeY, domeY+0.09, 0, 0.24, 0.16, 14, true, true)
	alchAddTorus(&sub.brass, [3]float64{0, domeY + 0.09, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, 0.16, 0.018, 14, 6)
	alchAddCylinder(&sub.brass, 0, domeY+0.09, domeY+0.17, 0, 0.045, 0.045, 10, true, true)

	// Front glass sight-gauge column with glowing potion level inside.
	gx, gz := 0.24, 0.47
	alchAddCylinder(&sub.brass, gx, vatY0+0.12, vatY0+0.17, gz, 0.045, 0.045, 10, true, true)
	alchAddCylinder(&sub.brass, gx, vatY0+0.84, vatY0+0.89, gz, 0.045, 0.045, 10, true, true)
	alchAddTube(&sub.brass, [3]float64{gx, vatY0 + 0.14, gz - 0.10}, [3]float64{gx, vatY0 + 0.14, gz}, 0.022, 0.022, 8, true, true)
	alchAddTube(&sub.brass, [3]float64{gx, vatY0 + 0.86, gz - 0.10}, [3]float64{gx, vatY0 + 0.86, gz}, 0.022, 0.022, 8, true, true)
	alchAddCylinder(&sub.flaskGlass, gx, vatY0+0.17, vatY0+0.84, gz, 0.036, 0.036, 12, false, false)
	fillTop := vatY0 + 0.62 + rng.RangeF(-0.06, 0.08)
	alchAddCylinder(&sub.potionPrimary, gx, vatY0+0.18, fillTop, gz, 0.038, 0.038, 12, true, true)

	// Front brass tap valve with spoked handwheel.
	tz := 0.46
	ty := vatY0 + 0.16
	alchAddTube(&sub.brass, [3]float64{0, ty, tz - 0.08}, [3]float64{0, ty, tz + 0.14}, 0.032, 0.024, 10, true, true)
	alchAddTube(&sub.brass, [3]float64{0, ty, tz + 0.13}, [3]float64{0, ty - 0.09, tz + 0.15}, 0.022, 0.016, 8, true, true)
	alchAddCylinder(&sub.brass, 0, ty+0.02, ty+0.09, tz+0.08, 0.015, 0.015, 8, true, true)
	alchAddTorus(&sub.darkIron, [3]float64{0, ty + 0.095, tz + 0.08}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, 0.065, 0.012, 14, 6)

	// Glowing potion drip stream and catch puddle tray on the floor in front.
	alchAddTube(&sub.potionPrimary, [3]float64{0, ty - 0.09, tz + 0.15}, [3]float64{0, 0.05, tz + 0.15}, 0.012, 0.010, 8, true, true)
	alchAddLathe(&sub.darkIron, 0, tz+0.15, []alchLathePt{
		{r: 0.22, y: 0.0},
		{r: 0.26, y: 0.065},
		{r: 0.23, y: 0.068},
		{r: 0.20, y: 0.025},
	}, 16, true, false)
	alchAddCylinder(&sub.potionPrimary, 0, 0.025, 0.052, tz+0.15, 0.205, 0.205, 16, true, true)

	alchMergeTransformed(bs, &sub, ox, 0, oz, yaw)
}

// --- Preset 8: alchemist-study ---
func alchBuildAlchemistStudy(bs *alchBuilderSet, rng *alchRNG) {
	// Grounded stone workshop floor dais with brass inlaid arcane circle.
	alchAddBox(&bs.carvedStone, 0, 0.035, 0, 5.40, 0.07, 4.40)
	alchAddTorus(&bs.brass, [3]float64{0, 0.072, 0.15}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, 1.35, 0.016, 32, 6)
	alchAddTorus(&bs.potionSecondary, [3]float64{0, 0.074, 0.15}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, 1.24, 0.010, 32, 6)

	// Assemble curated workshop vignette on top of the stone dais (y = 0.07).
	var sub alchBuilderSet
	alchBuildAlembicTable(&sub, -1.25, -0.75, 0.18, rng)
	alchBuildPotionShelf(&sub, 0.25, -1.72, 0.0, rng)
	alchBuildHerbRack(&sub, 1.85, -1.05, -0.45, rng)
	alchBuildCrystalCrucible(&sub, 0.05, 0.18, 0.0, rng)
	alchBuildGrimoireDesk(&sub, 1.55, 0.95, -0.58, rng)
	alchBuildElixirBarrel(&sub, -1.85, 0.95, 0.42, rng)
	alchMergeTransformed(bs, &sub, 0, 0.07, 0, 0)
}

// alchMergeTransformed rotates all geometry in src around Y by yaw, translates by (tx, ty, tz), and appends into dst.
func alchMergeTransformed(dst, src *alchBuilderSet, tx, ty, tz, yaw float64) {
	dList := alchAllBuilders(dst)
	sList := alchAllBuilders(src)
	cy, sy := math.Cos(yaw), math.Sin(yaw)

	for i := range dList {
		d := dList[i]
		s := sList[i]
		if len(s.Pos) == 0 {
			continue
		}
		base := uint32(len(d.Pos))
		for j := range s.Pos {
			p := s.Pos[j]
			x := float64(p.X)*cy + float64(p.Z)*sy + tx
			y := float64(p.Y) + ty
			z := -float64(p.X)*sy + float64(p.Z)*cy + tz
			d.Pos = append(d.Pos, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})

			n := s.Nrm[j]
			nx := float64(n.X)*cy + float64(n.Z)*sy
			ny := float64(n.Y)
			nz := -float64(n.X)*sy + float64(n.Z)*cy
			nn := alchVecNorm([3]float64{nx, ny, nz})
			d.Nrm = append(d.Nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
			d.Uv = append(d.Uv, s.Uv[j])
		}
		for _, idx := range s.Idx {
			d.Idx = append(d.Idx, base+idx)
		}
	}
}

func alchScaleAndGround(bs *alchBuilderSet, sx, sy, sz float64) {
	builders := alchAllBuilders(bs)
	needScale := math.Abs(sx-1) > 1e-6 || math.Abs(sy-1) > 1e-6 || math.Abs(sz-1) > 1e-6

	minY := math.Inf(1)
	for _, b := range builders {
		for i := range b.Pos {
			if needScale {
				b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
				b.Pos[i].Y = float32(float64(b.Pos[i].Y) * sy)
				b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)

				n := alchVecNorm([3]float64{
					float64(b.Nrm[i].X) / sx,
					float64(b.Nrm[i].Y) / sy,
					float64(b.Nrm[i].Z) / sz,
				})
				b.Nrm[i] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
			}
			if float64(b.Pos[i].Y) < minY {
				minY = float64(b.Pos[i].Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return
	}
	if math.Abs(minY) > 1e-9 {
		shift := float32(minY)
		for _, b := range builders {
			for i := range b.Pos {
				b.Pos[i].Y -= shift
			}
		}
	}
}

// BuildAlchemist generates a procedural fantasy alchemist workshop, apothecary,
// or potion-lab prop asset grounded at y = 0 with outward unit normals, UVs,
// tangents, and multi-material PBR slots.
func BuildAlchemist(opts AlchemistOptions) (*scenemodel.Built, AlchemistReport, error) {
	norm, err := alchResolveOptions(opts)
	if err != nil {
		return nil, AlchemistReport{}, err
	}

	rng := alchNewRNG(norm.seed)
	var bs alchBuilderSet

	switch norm.preset {
	case AlchemistTypeAlembicTable:
		alchBuildAlembicTable(&bs, 0, 0, 0, rng)
	case AlchemistTypePotionShelf:
		alchBuildPotionShelf(&bs, 0, 0, 0, rng)
	case AlchemistTypeHerbRack:
		alchBuildHerbRack(&bs, 0, 0, 0, rng)
	case AlchemistTypeMortarPedestal:
		alchBuildMortarPedestal(&bs, 0, 0, 0, rng)
	case AlchemistTypeCrystalCrucible:
		alchBuildCrystalCrucible(&bs, 0, 0, 0, rng)
	case AlchemistTypeGrimoireDesk:
		alchBuildGrimoireDesk(&bs, 0, 0, 0, rng)
	case AlchemistTypeElixirBarrel:
		alchBuildElixirBarrel(&bs, 0, 0, 0, rng)
	case AlchemistTypeAlchemistStudy:
		alchBuildAlchemistStudy(&bs, rng)
	default:
		return nil, AlchemistReport{}, fmt.Errorf("scene: unsupported alchemist type %q", norm.preset)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth
	alchScaleAndGround(&bs, sx, sy, sz)

	pal := norm.palette
	type alchSlot struct {
		name      string
		builder   *alchMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}
	slots := []alchSlot{
		{
			name:      "aged_oak",
			builder:   &bs.agedOak,
			color:     pal.agedOak,
			roughness: 0.72,
			metallic:  0.0,
		},
		{
			name:      "dark_timber",
			builder:   &bs.darkTimber,
			color:     pal.darkTimber,
			roughness: 0.78,
			metallic:  0.0,
		},
		{
			name:      "hammered_brass",
			builder:   &bs.brass,
			color:     pal.brass,
			roughness: 0.24,
			metallic:  0.90,
		},
		{
			name:      "coiled_copper",
			builder:   &bs.copper,
			color:     pal.copper,
			roughness: 0.26,
			metallic:  0.92,
		},
		{
			name:      "dark_iron",
			builder:   &bs.darkIron,
			color:     pal.darkIron,
			roughness: 0.44,
			metallic:  0.86,
		},
		{
			name:      "carved_stone",
			builder:   &bs.carvedStone,
			color:     pal.carvedStone,
			roughness: 0.84,
			metallic:  0.0,
		},
		{
			name:      "flask_glass",
			builder:   &bs.flaskGlass,
			color:     pal.flaskGlass,
			roughness: 0.08,
			metallic:  0.06,
		},
		{
			name:      "cork_stopper",
			builder:   &bs.cork,
			color:     pal.cork,
			roughness: 0.88,
			metallic:  0.0,
		},
		{
			name:      "leather_binding",
			builder:   &bs.leather,
			color:     pal.leather,
			roughness: 0.64,
			metallic:  0.0,
		},
		{
			name:      "aged_parchment",
			builder:   &bs.parchment,
			color:     pal.parchment,
			roughness: 0.86,
			metallic:  0.0,
		},
		{
			name:      "dried_herbs",
			builder:   &bs.driedHerbs,
			color:     pal.driedHerbs,
			roughness: 0.74,
			metallic:  0.0,
		},
		{
			name:      "potion_primary",
			builder:   &bs.potionPrimary,
			color:     pal.potionPrimary,
			roughness: 0.16,
			metallic:  0.04,
			emissive:  pal.potionPrimEmit,
		},
		{
			name:      "potion_secondary",
			builder:   &bs.potionSecondary,
			color:     pal.potionSecondary,
			roughness: 0.18,
			metallic:  0.04,
			emissive:  pal.potionSecEmit,
		},
		{
			name:      "crystal_flame",
			builder:   &bs.crystalFlame,
			color:     pal.crystalBase,
			roughness: 0.14,
			metallic:  0.10,
			emissive:  pal.crystalEmit,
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
			Indices:   sl.builder.Idx,
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, AlchemistReport{}, fmt.Errorf("scene: alchemist %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, AlchemistReport{}, fmt.Errorf("scene: alchemist %q produced no geometry", norm.preset)
	}

	nodeName := "alchemist_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, AlchemistReport{}, err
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

	report := AlchemistReport{
		Type:        norm.preset,
		Style:       norm.style,
		Width:       alchRound6(bounds.Max[0] - bounds.Min[0]),
		Depth:       alchRound6(bounds.Max[2] - bounds.Min[2]),
		Height:      alchRound6(bounds.Max[1] - bounds.Min[1]),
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

// BuildAlchemistSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// alchemist workshop or apothecary GLB asset under atmospheric arcane lighting.
func BuildAlchemistSceneDoc(glbRelPath string, report AlchemistReport) *sceneformat.SceneDoc {
	_, pal, err := alchResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = alchResolveStyle(DefaultAlchemistStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.65)

	az := 0.44
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.65, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := alchLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(120.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.75)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "alchemist_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    alchRoundF32(camX),
			Y:    alchRoundF32(camY),
			PosZ: alchRoundF32(camZ),
			RotX: alchRoundF32(camPitch),
			RotY: alchRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "workshop_key",
			Name: "Alchemist Workshop Key Light",
			X:    alchRoundF32(cx - dist*0.65),
			Y:    alchRoundF32(cy + dist*1.05),
			PosZ: alchRoundF32(cz + dist*0.65),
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
			ID:   "arcane_rim",
			Name: "Arcane Rim Light",
			X:    alchRoundF32(cx + dist*0.80),
			Y:    alchRoundF32(cy + dist*0.55),
			PosZ: alchRoundF32(cz - dist*0.80),
			RotX: -0.34,
			RotY: 2.38,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "potion_glow",
			Name: "Potion & Crucible Glow",
			X:    alchRoundF32(cx + spanX*0.18),
			Y:    alchRoundF32(max(0.85, spanY*0.55)),
			PosZ: alchRoundF32(cz + spanZ*0.28),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     alchRoundF32(max(5.5, radius*3.2)),
			},
		},
		{
			ID:    modelID,
			Name:  "Alchemist " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Alchemist Workshop - " + report.Type,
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

// BuildAlchemistSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated alchemist workshop or apothecary asset.
func BuildAlchemistSceneYAML(glbRelPath string, report AlchemistReport) ([]byte, error) {
	doc := BuildAlchemistSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate alchemist scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode alchemist scene: %w", err)
	}
	return raw, nil
}

func alchLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(alchClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func alchRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

func alchRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
