package scenevfx

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural industrial iron foundry and smelting works prop presets for BuildFoundry.
const (
	FoundryTypeBlastFurnace   = "blast-furnace"
	FoundryTypeMoltenCrucible = "molten-crucible"
	FoundryTypeDropHammer     = "drop-hammer"
	FoundryTypeIngotMoldTable = "ingot-mold-table"
	FoundryTypeSlagCart       = "slag-cart"
	FoundryTypeQuenchTank     = "quench-tank"
	FoundryTypeOverheadLadle  = "overhead-ladle"
	FoundryTypeIronFoundry    = "iron-foundry"
)

// Supported material and lighting styles for BuildFoundry.
const (
	FoundryStyleBessemerSoot  = "bessemer-soot"
	FoundryStyleRustMill      = "rust-mill"
	FoundryStyleDwarvenBronze = "dwarven-bronze"
	FoundryStyleModernArc     = "modern-arc"
)

// Defaults for procedural industrial iron foundry asset generation.
const (
	DefaultFoundryType  = FoundryTypeBlastFurnace
	DefaultFoundryStyle = FoundryStyleBessemerSoot
	DefaultFoundrySeed  = int64(1)
)

// FoundryTypes returns all 8 supported foundry prop presets in canonical order.
func FoundryTypes() []string {
	return []string{
		FoundryTypeBlastFurnace,
		FoundryTypeMoltenCrucible,
		FoundryTypeDropHammer,
		FoundryTypeIngotMoldTable,
		FoundryTypeSlagCart,
		FoundryTypeQuenchTank,
		FoundryTypeOverheadLadle,
		FoundryTypeIronFoundry,
	}
}

// FoundryStyles returns all 4 supported foundry styles in canonical order.
func FoundryStyles() []string {
	return []string{
		FoundryStyleBessemerSoot,
		FoundryStyleRustMill,
		FoundryStyleDwarvenBronze,
		FoundryStyleModernArc,
	}
}

// FoundryOptions configures procedural industrial iron foundry, molten crucible,
// drop-hammer press, and ingot mold prop generation. Generated assets rest flush
// on y = 0 with deterministic geometry, clean UVs, outward unit normals,
// tangents, and multi-material PBR slots.
type FoundryOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// FoundryReport summarizes a generated procedural foundry prop asset.
type FoundryReport struct {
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
}

type fndrDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func fndrDefaultDims(preset string) (fndrDefaults, bool) {
	switch preset {
	case FoundryTypeBlastFurnace:
		return fndrDefaults{Width: 3.80, Depth: 3.80, Height: 6.40}, true
	case FoundryTypeMoltenCrucible:
		return fndrDefaults{Width: 2.15, Depth: 1.85, Height: 2.10}, true
	case FoundryTypeDropHammer:
		return fndrDefaults{Width: 2.40, Depth: 1.90, Height: 4.35}, true
	case FoundryTypeIngotMoldTable:
		return fndrDefaults{Width: 2.80, Depth: 1.35, Height: 1.30}, true
	case FoundryTypeSlagCart:
		return fndrDefaults{Width: 2.60, Depth: 1.65, Height: 1.85}, true
	case FoundryTypeQuenchTank:
		return fndrDefaults{Width: 2.60, Depth: 1.75, Height: 2.65}, true
	case FoundryTypeOverheadLadle:
		return fndrDefaults{Width: 5.60, Depth: 3.10, Height: 5.20}, true
	case FoundryTypeIronFoundry:
		return fndrDefaults{Width: 13.4, Depth: 11.2, Height: 6.55}, true
	default:
		return fndrDefaults{}, false
	}
}

type fndrStyleSpec struct {
	castIronRGB   [3]float32
	castIronRough float32
	castIronMetal float32
	boilerRGB     [3]float32
	boilerRough   float32
	boilerMetal   float32
	firebrickRGB  [3]float32
	copperRGB     [3]float32
	copperRough   float32
	anvilRGB      [3]float32
	anvilRough    float32
	concreteRGB   [3]float32
	hazardRGB     [3]float32
	quenchOilRGB  [3]float32
	moltenRGB     [3]float32
	moltenGain    float32
	emberRGB      [3]float32
	emberGain     float32
	skyZenith     string
	skyHorizon    string
	skyGround     string
	fogColor      string
	keyHex        string
	fillHex       string
	ambientHex    string
	keyIntensity  float32
	fillIntensity float32
	ambientInt    float32
	iblInt        float32
	fogDensity    float32
}

func fndrResolveStyle(name string) (string, fndrStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultFoundryStyle
	}
	switch s {
	case FoundryStyleBessemerSoot:
		return s, fndrStyleSpec{
			castIronRGB:   [3]float32{0.11, 0.11, 0.12},
			castIronRough: 0.50,
			castIronMetal: 0.86,
			boilerRGB:     [3]float32{0.20, 0.22, 0.24},
			boilerRough:   0.38,
			boilerMetal:   0.88,
			firebrickRGB:  [3]float32{0.46, 0.19, 0.12},
			copperRGB:     [3]float32{0.42, 0.36, 0.26},
			copperRough:   0.44,
			anvilRGB:      [3]float32{0.44, 0.46, 0.49},
			anvilRough:    0.22,
			concreteRGB:   [3]float32{0.22, 0.22, 0.23},
			hazardRGB:     [3]float32{0.88, 0.66, 0.08},
			quenchOilRGB:  [3]float32{0.05, 0.07, 0.09},
			moltenRGB:     [3]float32{1.00, 0.56, 0.12},
			moltenGain:    5.4,
			emberRGB:      [3]float32{0.96, 0.24, 0.04},
			emberGain:     3.4,
			skyZenith:     "#100c0b",
			skyHorizon:    "#2b1e18",
			skyGround:     "#110e0d",
			fogColor:      "#231915",
			keyHex:        "#ffd2a0",
			fillHex:       "#ff6d24",
			ambientHex:    "#382924",
			keyIntensity:  1.95,
			fillIntensity: 1.45,
			ambientInt:    0.34,
			iblInt:        0.42,
			fogDensity:    0.0042,
		}, nil
	case FoundryStyleRustMill:
		return s, fndrStyleSpec{
			castIronRGB:   [3]float32{0.18, 0.13, 0.10},
			castIronRough: 0.62,
			castIronMetal: 0.76,
			boilerRGB:     [3]float32{0.34, 0.20, 0.14},
			boilerRough:   0.56,
			boilerMetal:   0.74,
			firebrickRGB:  [3]float32{0.52, 0.24, 0.14},
			copperRGB:     [3]float32{0.28, 0.42, 0.36},
			copperRough:   0.52,
			anvilRGB:      [3]float32{0.38, 0.36, 0.34},
			anvilRough:    0.30,
			concreteRGB:   [3]float32{0.28, 0.25, 0.22},
			hazardRGB:     [3]float32{0.74, 0.52, 0.12},
			quenchOilRGB:  [3]float32{0.08, 0.07, 0.06},
			moltenRGB:     [3]float32{1.00, 0.46, 0.09},
			moltenGain:    4.8,
			emberRGB:      [3]float32{0.88, 0.18, 0.03},
			emberGain:     3.0,
			skyZenith:     "#18110e",
			skyHorizon:    "#3a261c",
			skyGround:     "#1a130f",
			fogColor:      "#2d1e17",
			keyHex:        "#ffc48c",
			fillHex:       "#e85c1c",
			ambientHex:    "#443026",
			keyIntensity:  1.85,
			fillIntensity: 1.35,
			ambientInt:    0.36,
			iblInt:        0.40,
			fogDensity:    0.0048,
		}, nil
	case FoundryStyleDwarvenBronze:
		return s, fndrStyleSpec{
			castIronRGB:   [3]float32{0.14, 0.12, 0.11},
			castIronRough: 0.42,
			castIronMetal: 0.90,
			boilerRGB:     [3]float32{0.58, 0.40, 0.20},
			boilerRough:   0.30,
			boilerMetal:   0.92,
			firebrickRGB:  [3]float32{0.32, 0.13, 0.11},
			copperRGB:     [3]float32{0.76, 0.44, 0.24},
			copperRough:   0.26,
			anvilRGB:      [3]float32{0.50, 0.48, 0.44},
			anvilRough:    0.20,
			concreteRGB:   [3]float32{0.18, 0.17, 0.18},
			hazardRGB:     [3]float32{0.84, 0.64, 0.24},
			quenchOilRGB:  [3]float32{0.05, 0.09, 0.11},
			moltenRGB:     [3]float32{1.00, 0.68, 0.16},
			moltenGain:    5.8,
			emberRGB:      [3]float32{0.98, 0.30, 0.05},
			emberGain:     3.8,
			skyZenith:     "#120b09",
			skyHorizon:    "#341e12",
			skyGround:     "#140d0a",
			fogColor:      "#26160e",
			keyHex:        "#ffdc9e",
			fillHex:       "#ff7f24",
			ambientHex:    "#40281c",
			keyIntensity:  2.05,
			fillIntensity: 1.55,
			ambientInt:    0.34,
			iblInt:        0.46,
			fogDensity:    0.0038,
		}, nil
	case FoundryStyleModernArc:
		return s, fndrStyleSpec{
			castIronRGB:   [3]float32{0.15, 0.17, 0.20},
			castIronRough: 0.40,
			castIronMetal: 0.86,
			boilerRGB:     [3]float32{0.28, 0.33, 0.39},
			boilerRough:   0.32,
			boilerMetal:   0.90,
			firebrickRGB:  [3]float32{0.54, 0.48, 0.42},
			copperRGB:     [3]float32{0.80, 0.46, 0.26},
			copperRough:   0.24,
			anvilRGB:      [3]float32{0.62, 0.65, 0.69},
			anvilRough:    0.18,
			concreteRGB:   [3]float32{0.34, 0.35, 0.37},
			hazardRGB:     [3]float32{0.96, 0.76, 0.06},
			quenchOilRGB:  [3]float32{0.04, 0.08, 0.12},
			moltenRGB:     [3]float32{1.00, 0.80, 0.46},
			moltenGain:    6.0,
			emberRGB:      [3]float32{1.00, 0.42, 0.10},
			emberGain:     3.6,
			skyZenith:     "#0b1018",
			skyHorizon:    "#222c3a",
			skyGround:     "#12161c",
			fogColor:      "#1a222d",
			keyHex:        "#e8f0ff",
			fillHex:       "#ff8a34",
			ambientHex:    "#303a48",
			keyIntensity:  2.15,
			fillIntensity: 1.30,
			ambientInt:    0.38,
			iblInt:        0.52,
			fogDensity:    0.0028,
		}, nil
	default:
		return "", fndrStyleSpec{}, fmt.Errorf("scene: unsupported foundry style %q (want one of: %s)", name, strings.Join(FoundryStyles(), ", "))
	}
}

type fndrResolvedOpts struct {
	preset  string
	style   string
	palette fndrStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims fndrDefaults
	seed    int64
}

func fndrIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func fndrResolveOptions(opts FoundryOptions) (fndrResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultFoundryType
	}
	defs, ok := fndrDefaultDims(preset)
	if !ok {
		return fndrResolvedOpts{}, fmt.Errorf("scene: unsupported foundry type %q (want one of: %s)", opts.Type, strings.Join(FoundryTypes(), ", "))
	}

	styleName, pal, err := fndrResolveStyle(opts.Style)
	if err != nil {
		return fndrResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !fndrIsPosFinite(w) {
		return fndrResolvedOpts{}, fmt.Errorf("scene: foundry width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !fndrIsPosFinite(d) {
		return fndrResolvedOpts{}, fmt.Errorf("scene: foundry depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !fndrIsPosFinite(h) {
		return fndrResolvedOpts{}, fmt.Errorf("scene: foundry height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultFoundrySeed
	}

	return fndrResolvedOpts{
		preset:  preset,
		style:   styleName,
		palette: pal,
		width:   w,
		depth:   d,
		height:  h,
		defDims: defs,
		seed:    seed,
	}, nil
}

// fndrRNG is a deterministic xorshift64* PRNG for foundry prop generation.
type fndrRNG struct {
	state uint64
}

func fndrNewRNG(seed int64) *fndrRNG {
	s := uint64(seed) ^ 0x464e445249524f4e
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &fndrRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *fndrRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *fndrRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *fndrRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// fndrMeshBuilder accumulates geometry for one PBR material slot.
type fndrMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type fndrBuilderSet struct {
	castIron    fndrMeshBuilder
	boilerSteel fndrMeshBuilder
	firebrick   fndrMeshBuilder
	copperPipe  fndrMeshBuilder
	anvilSteel  fndrMeshBuilder
	concrete    fndrMeshBuilder
	hazard      fndrMeshBuilder
	quenchOil   fndrMeshBuilder
	moltenSteel fndrMeshBuilder
	ember       fndrMeshBuilder
}

func (bs *fndrBuilderSet) AllBuilders() []*fndrMeshBuilder {
	return []*fndrMeshBuilder{
		&bs.castIron,
		&bs.boilerSteel,
		&bs.firebrick,
		&bs.copperPipe,
		&bs.anvilSteel,
		&bs.concrete,
		&bs.hazard,
		&bs.quenchOil,
		&bs.moltenSteel,
		&bs.ember,
	}
}

func fndrClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func fndrVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func fndrVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func fndrVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func fndrVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func fndrVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func fndrVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func fndrVecNorm(a [3]float64) [3]float64 {
	l := fndrVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func fndrToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func fndrRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func fndrPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *fndrMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := fndrVecSub(c, a)
	ac := fndrVecSub(d, a)
	cr := fndrVecCross(ab, ac)
	if fndrVecLen(cr) < 1e-12 {
		return
	}
	n := fndrVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := fndrToVec3(n)
	b.Pos = append(b.Pos, fndrToVec3(a), fndrToVec3(c), fndrToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		fndrPlanarUV(a, n, uvScale),
		fndrPlanarUV(c, n, uvScale),
		fndrPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *fndrMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := fndrVecSub(c, a)
	ad := fndrVecSub(e, a)
	cr := fndrVecCross(ab, ad)
	if fndrVecLen(cr) < 1e-12 {
		cr = fndrVecCross(fndrVecSub(d, c), fndrVecSub(e, c))
		if fndrVecLen(cr) < 1e-12 {
			return
		}
	}
	n := fndrVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := fndrToVec3(n)
	b.Pos = append(b.Pos, fndrToVec3(a), fndrToVec3(c), fndrToVec3(d), fndrToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		fndrPlanarUV(a, n, uvScale),
		fndrPlanarUV(c, n, uvScale),
		fndrPlanarUV(d, n, uvScale),
		fndrPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *fndrMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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
	p000 := [3]float64{x0, y0, z0}
	p100 := [3]float64{x1, y0, z0}
	p110 := [3]float64{x1, y1, z0}
	p010 := [3]float64{x0, y1, z0}
	p001 := [3]float64{x0, y0, z1}
	p101 := [3]float64{x1, y0, z1}
	p111 := [3]float64{x1, y1, z1}
	p011 := [3]float64{x0, y1, z1}

	b.AddQuad(p001, p101, p111, p011, 1.0)
	b.AddQuad(p100, p000, p010, p110, 1.0)
	b.AddQuad(p101, p100, p110, p111, 1.0)
	b.AddQuad(p000, p001, p011, p010, 1.0)
	b.AddQuad(p011, p111, p110, p010, 1.0)
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

func (b *fndrMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return fndrVecAdd(center, fndrRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
	}
	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	b.AddQuad(p001, p101, p111, p011, 1.0)
	b.AddQuad(p100, p000, p010, p110, 1.0)
	b.AddQuad(p101, p100, p110, p111, 1.0)
	b.AddQuad(p000, p001, p011, p010, 1.0)
	b.AddQuad(p011, p111, p110, p010, 1.0)
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

// addFrustumBox builds a tapered rectangular frustum (useful for ingot molds, anvils, and hoppers).
func (b *fndrMeshBuilder) AddFrustumBox(cx, y0, cz, wBot, dBot, wTop, dTop, height float64) {
	if height < 1e-6 {
		return
	}
	y1 := y0 + height
	hbW, hbD := wBot*0.5, dBot*0.5
	htW, htD := wTop*0.5, dTop*0.5

	p000 := [3]float64{cx - hbW, y0, cz - hbD}
	p100 := [3]float64{cx + hbW, y0, cz - hbD}
	p101 := [3]float64{cx + hbW, y0, cz + hbD}
	p001 := [3]float64{cx - hbW, y0, cz + hbD}

	p010 := [3]float64{cx - htW, y1, cz - htD}
	p110 := [3]float64{cx + htW, y1, cz - htD}
	p111 := [3]float64{cx + htW, y1, cz + htD}
	p011 := [3]float64{cx - htW, y1, cz + htD}

	b.AddQuad(p001, p101, p111, p011, 1.0)
	b.AddQuad(p100, p000, p010, p110, 1.0)
	b.AddQuad(p101, p100, p110, p111, 1.0)
	b.AddQuad(p000, p001, p011, p010, 1.0)
	b.AddQuad(p011, p111, p110, p010, 1.0)
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

func (b *fndrMeshBuilder) AddBeamBetween(a, c [3]float64, w, h float64) {
	dir := fndrVecSub(c, a)
	length := fndrVecLen(dir)
	if length < 1e-6 {
		return
	}
	fwd := fndrVecScale(dir, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(fndrVecDot(fwd, up)) > 0.96 {
		up = [3]float64{1, 0, 0}
	}
	right := fndrVecNorm(fndrVecCross(fwd, up))
	orthoUp := fndrVecNorm(fndrVecCross(right, fwd))

	hw, hh := w*0.5, h*0.5
	pt := func(base [3]float64, sx, sy float64) [3]float64 {
		return fndrVecAdd(base, fndrVecAdd(fndrVecScale(right, sx), fndrVecScale(orthoUp, sy)))
	}
	a0 := pt(a, -hw, -hh)
	a1 := pt(a, hw, -hh)
	a2 := pt(a, hw, hh)
	a3 := pt(a, -hw, hh)
	b0 := pt(c, -hw, -hh)
	b1 := pt(c, hw, -hh)
	b2 := pt(c, hw, hh)
	b3 := pt(c, -hw, hh)

	b.AddQuad(a0, a1, b1, b0, 1.0)
	b.AddQuad(a1, a2, b2, b1, 1.0)
	b.AddQuad(a2, a3, b3, b2, 1.0)
	b.AddQuad(a3, a0, b0, b3, 1.0)
	b.AddQuad(a3, a2, a1, a0, 1.0)
	b.AddQuad(b0, b1, b2, b3, 1.0)
}

func (b *fndrMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if segs < 3 || height < 1e-6 {
		return
	}
	y1 := y0 + height
	dr := rBot - rTop
	slopeLen := math.Sqrt(height*height + dr*dr)
	ny := 0.0
	nr := 1.0
	if slopeLen > 1e-9 {
		ny = dr / slopeLen
		nr = height / slopeLen
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}

		n0 := fndrVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := fndrVecNorm([3]float64{c1 * nr, ny, s1 * nr})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		v0 := float32(0)
		v1 := float32(height)

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, fndrToVec3(p00), fndrToVec3(p01), fndrToVec3(p11), fndrToVec3(p10))
			b.Nrm = append(b.Nrm, fndrToVec3(n0), fndrToVec3(n0), fndrToVec3(n1), fndrToVec3(n1))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u0, Y: v1},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u1, Y: v0},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		} else if rBot > 1e-6 {
			b.AddTri(p00, p01, p10, 1.0)
		} else if rTop > 1e-6 {
			b.AddTri(p00, p01, p11, 1.0)
		}

		if capTop && rTop > 1e-6 {
			centerTop := [3]float64{cx, y1, cz}
			b.AddTri(centerTop, p11, p01, 1.0)
		}
		if capBot && rBot > 1e-6 {
			centerBot := [3]float64{cx, y0, cz}
			b.AddTri(centerBot, p00, p10, 1.0)
		}
	}
}

func (b *fndrMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	dir := fndrVecSub(c, a)
	length := fndrVecLen(dir)
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := fndrVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(fndrVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := fndrVecNorm(fndrVecCross(ref, axis))
	vAxis := fndrVecNorm(fndrVecCross(axis, uAxis))

	dr := rBot - rTop
	slopeLen := math.Sqrt(length*length + dr*dr)
	na := 0.0
	nr := 1.0
	if slopeLen > 1e-9 {
		na = dr / slopeLen
		nr = length / slopeLen
	}

	ringPt := func(base [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return fndrVecAdd(base, fndrVecAdd(fndrVecScale(uAxis, r*ca), fndrVecScale(vAxis, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := fndrVecAdd(fndrVecScale(uAxis, ca*nr), fndrVecScale(vAxis, sa*nr))
		return fndrVecNorm(fndrVecAdd(radial, fndrVecScale(axis, na)))
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		p00 := ringPt(a, rBot, a0)
		p10 := ringPt(a, rBot, a1)
		p11 := ringPt(c, rTop, a1)
		p01 := ringPt(c, rTop, a0)

		if rBot > 1e-6 && rTop > 1e-6 {
			n0 := ringNrm(a0)
			n1 := ringNrm(a1)
			u0 := float32(float64(i) / float64(segs))
			u1 := float32(float64(i+1) / float64(segs))
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, fndrToVec3(p00), fndrToVec3(p10), fndrToVec3(p11), fndrToVec3(p01))
			b.Nrm = append(b.Nrm, fndrToVec3(n0), fndrToVec3(n1), fndrToVec3(n1), fndrToVec3(n0))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: 0},
				math3d.Vec2{X: u1, Y: 0},
				math3d.Vec2{X: u1, Y: float32(length)},
				math3d.Vec2{X: u0, Y: float32(length)},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		} else if rBot > 1e-6 {
			b.AddTri(p00, p10, c, 1.0)
		} else if rTop > 1e-6 {
			b.AddTri(a, p11, p01, 1.0)
		}

		if capTop && rTop > 1e-6 {
			b.AddTri(c, p01, p11, 1.0)
		}
		if capBot && rBot > 1e-6 {
			b.AddTri(a, p10, p00, 1.0)
		}
	}
}

func (b *fndrMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
	if stacks < 3 || slices < 4 {
		return
	}
	pt := func(phi, theta float64) [3]float64 {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		return [3]float64{
			center[0] + rx*sp*ct,
			center[1] + ry*cp,
			center[2] + rz*sp*st,
		}
	}
	nrm := func(phi, theta float64) [3]float64 {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		return fndrVecNorm([3]float64{
			(sp * ct) / max(1e-6, rx),
			cp / max(1e-6, ry),
			(sp * st) / max(1e-6, rz),
		})
	}
	for i := range stacks {
		phi0 := math.Pi * float64(i) / float64(stacks)
		phi1 := math.Pi * float64(i+1) / float64(stacks)
		v0 := float32(float64(i) / float64(stacks))
		v1 := float32(float64(i+1) / float64(stacks))
		for j := range slices {
			th0 := 2.0 * math.Pi * float64(j) / float64(slices)
			th1 := 2.0 * math.Pi * float64(j+1) / float64(slices)
			u0 := float32(float64(j) / float64(slices))
			u1 := float32(float64(j+1) / float64(slices))

			p00 := pt(phi0, th0)
			p01 := pt(phi0, th1)
			p10 := pt(phi1, th0)
			p11 := pt(phi1, th1)

			if i == 0 {
				b.AddTri(p00, p11, p10, 1.0)
			} else if i == stacks-1 {
				b.AddTri(p00, p01, p10, 1.0)
			} else {
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos, fndrToVec3(p00), fndrToVec3(p01), fndrToVec3(p11), fndrToVec3(p10))
				b.Nrm = append(b.Nrm,
					fndrToVec3(nrm(phi0, th0)),
					fndrToVec3(nrm(phi0, th1)),
					fndrToVec3(nrm(phi1, th1)),
					fndrToVec3(nrm(phi1, th0)),
				)
				b.Uv = append(b.Uv,
					math3d.Vec2{X: u0, Y: v0},
					math3d.Vec2{X: u1, Y: v0},
					math3d.Vec2{X: u1, Y: v1},
					math3d.Vec2{X: u0, Y: v1},
				)
				b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
			}
		}
	}
}

func (b *fndrMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := fndrVecAdd(center, fndrRotEuler(lp, rx, ry, rz))
		n := fndrVecNorm(fndrRotEuler(ln, rx, ry, rz))
		return p, n
	}
	for i := range majorSegs {
		u0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		u1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		tu0 := float32(float64(i) / float64(majorSegs))
		tu1 := float32(float64(i+1) / float64(majorSegs))
		for j := range minorSegs {
			v0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			v1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			tv0 := float32(float64(j) / float64(minorSegs))
			tv1 := float32(float64(j+1) / float64(minorSegs))

			p00, n00 := ptAndNrm(u0, v0)
			p10, n10 := ptAndNrm(u1, v0)
			p11, n11 := ptAndNrm(u1, v1)
			p01, n01 := ptAndNrm(u0, v1)

			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, fndrToVec3(p00), fndrToVec3(p01), fndrToVec3(p11), fndrToVec3(p10))
			b.Nrm = append(b.Nrm, fndrToVec3(n00), fndrToVec3(n01), fndrToVec3(n11), fndrToVec3(n10))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: tu0, Y: tv0},
				math3d.Vec2{X: tu0, Y: tv1},
				math3d.Vec2{X: tu1, Y: tv1},
				math3d.Vec2{X: tu1, Y: tv0},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		}
	}
}

func (b *fndrMeshBuilder) AddFlatRing(center [3]float64, innerR, outerR, thickness float64, segs int, rx, ry, rz float64) {
	if segs < 6 || outerR <= innerR || thickness < 1e-6 {
		return
	}
	hh := thickness * 0.5
	pt := func(r, y, ang float64) [3]float64 {
		lp := [3]float64{r * math.Cos(ang), y, r * math.Sin(ang)}
		return fndrVecAdd(center, fndrRotEuler(lp, rx, ry, rz))
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)

		inBot0 := pt(innerR, -hh, a0)
		inBot1 := pt(innerR, -hh, a1)
		inTop0 := pt(innerR, hh, a0)
		inTop1 := pt(innerR, hh, a1)

		outBot0 := pt(outerR, -hh, a0)
		outBot1 := pt(outerR, -hh, a1)
		outTop0 := pt(outerR, hh, a0)
		outTop1 := pt(outerR, hh, a1)

		b.AddQuad(inTop0, outTop0, outTop1, inTop1, 1.0)
		b.AddQuad(outBot0, inBot0, inBot1, outBot1, 1.0)
		b.AddQuad(outBot0, outBot1, outTop1, outTop0, 1.0)
		b.AddQuad(inBot1, inBot0, inTop0, inTop1, 1.0)
	}
}

// addHollowVessel builds an open-top thick-walled cylindrical or conical vessel (crucible, slag pot, ladle).
func (b *fndrMeshBuilder) addHollowVessel(cx, y0, cz, rBotOut, rTopOut, wall, height float64, segs int) {
	if segs < 6 || height < 1e-6 || wall <= 0 {
		return
	}
	rBotIn := max(0.02, rBotOut-wall)
	rTopIn := max(0.02, rTopOut-wall)
	y1 := y0 + height
	yFloor := y0 + wall

	// Outer shell + bottom cap.
	b.AddCylinder(cx, y0, cz, rBotOut, rTopOut, height, segs, true, false)

	// Inner floor disk and inner wall (reversed winding so normals point inward).
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		// Top rim annulus.
		oTop0 := [3]float64{cx + rTopOut*c0, y1, cz + rTopOut*s0}
		oTop1 := [3]float64{cx + rTopOut*c1, y1, cz + rTopOut*s1}
		iTop0 := [3]float64{cx + rTopIn*c0, y1, cz + rTopIn*s0}
		iTop1 := [3]float64{cx + rTopIn*c1, y1, cz + rTopIn*s1}
		b.AddQuad(iTop0, oTop0, oTop1, iTop1, 1.0)

		// Inner wall.
		iBot0 := [3]float64{cx + rBotIn*c0, yFloor, cz + rBotIn*s0}
		iBot1 := [3]float64{cx + rBotIn*c1, yFloor, cz + rBotIn*s1}
		b.AddQuad(iBot1, iBot0, iTop0, iTop1, 1.0)

		// Inner floor.
		b.AddTri([3]float64{cx, yFloor, cz}, iBot1, iBot0, 1.0)
	}
}

func (b *fndrMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := fndrVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = fndrToVec3(n)
		}
	}
}

func (b *fndrMeshBuilder) InternalAppendFrom(src *fndrMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	base := uint32(len(b.Pos))
	for i := range src.Pos {
		p := [3]float64{
			float64(src.Pos[i].X) * scale,
			float64(src.Pos[i].Y) * scale,
			float64(src.Pos[i].Z) * scale,
		}
		pr := fndrVecAdd(offset, fndrRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := fndrVecNorm(fndrRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, fndrToVec3(pr))
		b.Nrm = append(b.Nrm, fndrToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func fndrAppendSet(dst, src *fndrBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func fndrSetBoundsY(bs *fndrBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range bs.AllBuilders() {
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

// fndrAddRivetsRing places small bolt/rivet studs around a vertical cylinder.
func fndrAddRivetsRing(b *fndrMeshBuilder, cx, y, cz, radius float64, count int) {
	for i := range count {
		ang := 2.0 * math.Pi * float64(i) / float64(count)
		rx := cx + radius*math.Cos(ang)
		rz := cz + radius*math.Sin(ang)
		b.AddSphere([3]float64{rx, y, rz}, 0.022, 0.022, 0.022, 4, 6)
	}
}

// fndrAddHandwheel adds a spoked industrial cast-iron handwheel centered at center, lying in the YZ plane (axis along X) when rx=0,ry=0,rz=math.Pi/2.
func fndrAddHandwheel(b *fndrMeshBuilder, center [3]float64, radius float64, rx, ry, rz float64) {
	b.AddTorus(center, radius, radius*0.09, 16, 8, rx, ry, rz)
	for i := range 5 {
		ang := 2.0 * math.Pi * float64(i) / 5.0
		spoke := fndrRotEuler([3]float64{radius * math.Cos(ang), 0, radius * math.Sin(ang)}, rx, ry, rz)
		b.AddCylinderBetween(center, fndrVecAdd(center, spoke), radius*0.055, radius*0.055, 6, true, true)
	}
	b.AddSphere(center, radius*0.14, radius*0.14, radius*0.14, 5, 8)
}

// BuildFoundry generates a deterministic procedural industrial iron foundry,
// molten crucible, drop-hammer press, or ingot mold prop asset aligned flush to
// y = 0 with clean UVs, outward unit normals, tangents, and multi-material PBR slots.
func BuildFoundry(opts FoundryOptions) (*scenemodel.Built, FoundryReport, error) {
	norm, err := fndrResolveOptions(opts)
	if err != nil {
		return nil, FoundryReport{}, err
	}

	rng := fndrNewRNG(norm.seed)
	var bs fndrBuilderSet

	switch norm.preset {
	case FoundryTypeBlastFurnace:
		fndrBuildBlastFurnace(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case FoundryTypeMoltenCrucible:
		fndrBuildMoltenCrucible(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case FoundryTypeDropHammer:
		fndrBuildDropHammer(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case FoundryTypeIngotMoldTable:
		fndrBuildIngotMoldTable(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case FoundryTypeSlagCart:
		fndrBuildSlagCart(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case FoundryTypeQuenchTank:
		fndrBuildQuenchTank(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case FoundryTypeOverheadLadle:
		fndrBuildOverheadLadle(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case FoundryTypeIronFoundry:
		fndrBuildIronFoundry(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := fndrSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type fndrSlot struct {
		name        string
		builder     *fndrMeshBuilder
		color       math3d.Vec4
		roughness   float32
		metallic    float32
		emissive    math3d.Vec3
		alphaMode   render3d.AlphaMode
		doubleSided bool
	}

	slots := []fndrSlot{
		{
			name:      "cast_iron",
			builder:   &bs.castIron,
			color:     math3d.Vec4{X: pal.castIronRGB[0], Y: pal.castIronRGB[1], Z: pal.castIronRGB[2], W: 1.0},
			roughness: pal.castIronRough,
			metallic:  pal.castIronMetal,
		},
		{
			name:      "boiler_steel",
			builder:   &bs.boilerSteel,
			color:     math3d.Vec4{X: pal.boilerRGB[0], Y: pal.boilerRGB[1], Z: pal.boilerRGB[2], W: 1.0},
			roughness: pal.boilerRough,
			metallic:  pal.boilerMetal,
		},
		{
			name:      "firebrick",
			builder:   &bs.firebrick,
			color:     math3d.Vec4{X: pal.firebrickRGB[0], Y: pal.firebrickRGB[1], Z: pal.firebrickRGB[2], W: 1.0},
			roughness: 0.86,
			metallic:  0.02,
		},
		{
			name:      "copper_pipe",
			builder:   &bs.copperPipe,
			color:     math3d.Vec4{X: pal.copperRGB[0], Y: pal.copperRGB[1], Z: pal.copperRGB[2], W: 1.0},
			roughness: pal.copperRough,
			metallic:  0.80,
		},
		{
			name:      "anvil_steel",
			builder:   &bs.anvilSteel,
			color:     math3d.Vec4{X: pal.anvilRGB[0], Y: pal.anvilRGB[1], Z: pal.anvilRGB[2], W: 1.0},
			roughness: pal.anvilRough,
			metallic:  0.94,
		},
		{
			name:      "industrial_concrete",
			builder:   &bs.concrete,
			color:     math3d.Vec4{X: pal.concreteRGB[0], Y: pal.concreteRGB[1], Z: pal.concreteRGB[2], W: 1.0},
			roughness: 0.88,
			metallic:  0.02,
		},
		{
			name:      "hazard_yellow",
			builder:   &bs.hazard,
			color:     math3d.Vec4{X: pal.hazardRGB[0], Y: pal.hazardRGB[1], Z: pal.hazardRGB[2], W: 1.0},
			roughness: 0.44,
			metallic:  0.18,
		},
		{
			name:        "quench_oil",
			builder:     &bs.quenchOil,
			color:       math3d.Vec4{X: pal.quenchOilRGB[0], Y: pal.quenchOilRGB[1], Z: pal.quenchOilRGB[2], W: 0.88},
			roughness:   0.08,
			metallic:    0.12,
			alphaMode:   render3d.AlphaBlend,
			doubleSided: true,
		},
		{
			name:      "molten_steel",
			builder:   &bs.moltenSteel,
			color:     math3d.Vec4{X: pal.moltenRGB[0], Y: pal.moltenRGB[1], Z: pal.moltenRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.10,
			emissive: math3d.Vec3{
				X: pal.moltenRGB[0] * pal.moltenGain,
				Y: pal.moltenRGB[1] * pal.moltenGain,
				Z: pal.moltenRGB[2] * pal.moltenGain,
			},
		},
		{
			name:      "furnace_ember",
			builder:   &bs.ember,
			color:     math3d.Vec4{X: pal.emberRGB[0], Y: pal.emberRGB[1], Z: pal.emberRGB[2], W: 1.0},
			roughness: 0.36,
			metallic:  0.06,
			emissive: math3d.Vec3{
				X: pal.emberRGB[0] * pal.emberGain,
				Y: pal.emberRGB[1] * pal.emberGain,
				Z: pal.emberRGB[2] * pal.emberGain,
			},
		},
	}

	var (
		parts       []scenemodel.Part
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasUVs      = true
		hasTangents = true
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
			return nil, FoundryReport{}, fmt.Errorf("scene: foundry %s %s tangents: %w", norm.preset, sl.name, err)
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

		mat := scenemodel.Material{
			Name:        sl.name,
			BaseColor:   sl.color,
			Roughness:   sl.roughness,
			Metallic:    sl.metallic,
			Emissive:    sl.emissive,
			AlphaMode:   sl.alphaMode,
			DoubleSided: sl.doubleSided,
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
		return nil, FoundryReport{}, fmt.Errorf("scene: foundry %q produced no geometry", norm.preset)
	}

	nodeName := "foundry_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, FoundryReport{}, err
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

	report := FoundryReport{
		Type:        norm.preset,
		Style:       norm.style,
		Width:       bounds.Max[0] - bounds.Min[0],
		Depth:       bounds.Max[2] - bounds.Min[2],
		Height:      bounds.Max[1] - bounds.Min[1],
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}
	return built, report, nil
}

// -----------------------------------------------------------------------------
// 1. blast-furnace: Cupola smelting stack with firebrick hearth, bustle pipes,
//    slag tapping spout, catwalk balcony, and top charging hopper
// -----------------------------------------------------------------------------

func fndrBuildBlastFurnace(bs *fndrBuilderSet, _, _, h float64, rng *fndrRNG) {
	// Reinforced octagonal concrete foundation plinth.
	bs.concrete.AddCylinder(0, 0, 0, 1.85, 1.78, 0.42, 8, true, true)
	bs.concrete.AddBox(-1.45, 0, 1.10, 1.45, 0.36, 1.88) // Front tapping apron.

	// Firebrick refractory hearth base and glowing furnace throat.
	bs.firebrick.AddCylinder(0, 0.42, 0, 1.38, 1.30, 1.15, 20, true, true)
	// Arched hearth firebox viewport on front (+Z).
	bs.castIron.AddBox(-0.46, 0.48, 1.18, 0.46, 1.24, 1.44)
	bs.firebrick.AddBox(-0.36, 0.56, 1.22, 0.36, 1.14, 1.46)
	bs.ember.AddBox(-0.28, 0.62, 1.26, 0.28, 1.06, 1.48)
	bs.moltenSteel.AddBox(-0.18, 0.68, 1.30, 0.18, 0.96, 1.49)

	// Cast-iron slag tapping runner trough with flowing molten stream.
	bs.castIron.AddBox(-0.24, 0.36, 1.38, 0.24, 0.58, 1.88)
	bs.castIron.AddBox(-0.24, 0.58, 1.38, -0.15, 0.72, 1.88)
	bs.castIron.AddBox(0.15, 0.58, 1.38, 0.24, 0.72, 1.88)
	bs.moltenSteel.AddBox(-0.14, 0.56, 1.40, 0.14, 0.65, 1.86)
	bs.ember.AddSphere([3]float64{0, 0.42, 1.82}, 0.16, 0.08, 0.14, 6, 8)

	// Riveted boiler-steel bosh & tapering main shaft.
	bs.boilerSteel.AddCylinder(0, 1.57, 0, 1.32, 1.46, 1.05, 24, true, true)
	bs.boilerSteel.AddCylinder(0, 2.62, 0, 1.46, 1.06, 2.35, 24, true, true)
	// Upper flue stack & crown hood.
	bs.boilerSteel.AddCylinder(0, 4.97, 0, 1.06, 0.86, 0.78, 20, true, true)
	bs.castIron.AddCylinder(0, 5.75, 0, 0.92, 0.54, 0.55, 20, true, true)
	bs.castIron.AddFlatRing([3]float64{0, 6.30, 0}, 0.46, 0.76, 0.10, 20, 0, 0, 0)
	// Top flue ember glow inside stack mouth.
	bs.ember.AddCylinder(0, 6.22, 0, 0.44, 0.44, 0.06, 16, false, true)

	// Circumferential riveted steel stiffening bands & bolts.
	bandYs := []float64{1.62, 2.58, 3.35, 4.12, 4.92}
	bandRs := []float64{1.34, 1.49, 1.36, 1.22, 1.09}
	for i, by := range bandYs {
		bs.castIron.AddFlatRing([3]float64{0, by, 0}, bandRs[i]-0.05, bandRs[i]+0.06, 0.11, 24, 0, 0, 0)
		fndrAddRivetsRing(&bs.anvilSteel, 0, by, 0, bandRs[i]+0.065, 16)
	}

	// Six cast-iron structural mantle columns supporting the bosh ring.
	for i := range 6 {
		ang := float64(i)*math.Pi/3.0 + math.Pi/6.0
		px := 1.56 * math.Cos(ang)
		pz := 1.56 * math.Sin(ang)
		bs.castIron.AddCylinder(px, 0.42, pz, 0.11, 0.09, 2.24, 10, true, true)
		bs.castIron.AddBox(px-0.15, 0.42, pz-0.15, px+0.15, 0.54, pz+0.15)
	}

	// Copper hot-blast bustle pipe ring & 6 tuyere downcomer nozzles.
	bustleY := 2.28
	bs.copperPipe.AddTorus([3]float64{0, bustleY, 0}, 1.62, 0.13, 28, 10, 0, 0, 0)
	for i := range 6 {
		ang := float64(i) * math.Pi / 3.0
		if math.Abs(math.Sin(ang)-1.0) < 0.25 {
			continue // Keep front hearth opening clear.
		}
		topPt := [3]float64{1.62 * math.Cos(ang), bustleY - 0.06, 1.62 * math.Sin(ang)}
		midPt := [3]float64{1.58 * math.Cos(ang), 1.34, 1.58 * math.Sin(ang)}
		inPt := [3]float64{1.22 * math.Cos(ang), 1.20, 1.22 * math.Sin(ang)}
		bs.copperPipe.AddCylinderBetween(topPt, midPt, 0.075, 0.075, 10, true, true)
		bs.copperPipe.AddCylinderBetween(midPt, inPt, 0.072, 0.060, 10, true, true)
		bs.castIron.AddSphere(midPt, 0.095, 0.095, 0.095, 6, 8)
		// Glowing tuyere sight-hole.
		bs.ember.AddSphere(inPt, 0.048, 0.048, 0.048, 5, 6)
	}

	// Side vertical hot-blast supply riser pipe (copper + iron flanges).
	riserX := -1.68
	bs.copperPipe.AddCylinder(riserX, 0.42, -0.35, 0.15, 0.15, 3.85, 12, true, true)
	bs.copperPipe.AddCylinderBetween([3]float64{riserX, 2.28, -0.35}, [3]float64{-1.46, 2.28, -0.35}, 0.14, 0.14, 10, true, true)
	for _, fy := range []float64{1.20, 2.28, 3.30, 4.10} {
		bs.castIron.AddFlatRing([3]float64{riserX, fy, -0.35}, 0.14, 0.21, 0.06, 12, 0, 0, 0)
	}

	// Elevated charging catwalk platform & hazard-yellow safety handrail.
	catY := 4.45
	bs.castIron.AddFlatRing([3]float64{0, catY, 0}, 1.12, 1.78, 0.09, 20, 0, 0, 0)
	for i := range 10 {
		ang := 2.0 * math.Pi * float64(i) / 10.0
		rx := 1.72 * math.Cos(ang)
		rz := 1.72 * math.Sin(ang)
		bs.hazard.AddCylinder(rx, catY+0.04, rz, 0.025, 0.025, 0.96, 6, true, true)
		// Diagonal support strut under deck.
		bs.castIron.AddBeamBetween([3]float64{1.22 * math.Cos(ang), catY - 0.55, 1.22 * math.Sin(ang)}, [3]float64{rx, catY - 0.02, rz}, 0.05, 0.05)
	}
	bs.hazard.AddTorus([3]float64{0, catY + 0.98, 0}, 1.72, 0.028, 24, 6, 0, 0, 0)
	bs.hazard.AddTorus([3]float64{0, catY + 0.54, 0}, 1.72, 0.020, 24, 6, 0, 0, 0)

	// Side access ladder with seed-varied azimuth offset on right side (+X).
	ladAng := rng.RangeF(-0.22, 0.22)
	lx := 1.78 * math.Cos(ladAng)
	lz := 1.78 * math.Sin(ladAng)
	tx, tz := -math.Sin(ladAng)*0.22, math.Cos(ladAng)*0.22
	bs.hazard.AddCylinder(lx-tx, 0.36, lz-tz, 0.024, 0.024, catY+0.65, 6, true, true)
	bs.hazard.AddCylinder(lx+tx, 0.36, lz+tz, 0.024, 0.024, catY+0.65, 6, true, true)
	for ry := 0.66; ry < catY+0.80; ry += 0.32 {
		bs.anvilSteel.AddCylinderBetween(
			[3]float64{lx - tx, ry, lz - tz},
			[3]float64{lx + tx, ry, lz + tz},
			0.015, 0.015, 6, true, true,
		)
	}

	// Side exhaust downcomer duct from upper shaft.
	_ = h
	bs.boilerSteel.AddCylinderBetween([3]float64{0.82, 5.25, -0.45}, [3]float64{1.52, 4.75, -0.82}, 0.22, 0.20, 12, true, true)
	bs.boilerSteel.AddCylinder(1.52, 0.42, -0.82, 0.22, 0.20, 4.35, 12, true, true)
}

// -----------------------------------------------------------------------------
// 2. molten-crucible: Tilting cast-iron trunnion cradle with firebrick-lined
//    steel crucible, geared handwheel, and glowing molten metal pool
// -----------------------------------------------------------------------------

func fndrBuildMoltenCrucible(bs *fndrBuilderSet, _, _, _ float64, rng *fndrRNG) {
	// Concrete floor spill catch pad with raised perimeter lip.
	bs.concrete.AddBox(-1.05, 0, -0.90, 1.05, 0.14, 0.90)
	bs.castIron.AddBox(-0.98, 0.14, -0.82, 0.98, 0.20, -0.74)
	bs.castIron.AddBox(-0.98, 0.14, 0.74, 0.98, 0.20, 0.82)
	bs.castIron.AddBox(-0.98, 0.14, -0.74, -0.90, 0.20, 0.74)
	bs.castIron.AddBox(0.90, 0.14, -0.74, 0.98, 0.20, 0.74)

	// Heavy cast-iron A-frame trunnion pedestals on -X and +X sides.
	pivY := 1.24
	for _, sx := range []float64{-0.76, 0.76} {
		bs.castIron.AddBox(sx-0.14, 0.14, -0.54, sx+0.14, 0.28, 0.54)
		bs.castIron.AddBeamBetween([3]float64{sx, 0.24, -0.44}, [3]float64{sx, pivY, -0.06}, 0.14, 0.16)
		bs.castIron.AddBeamBetween([3]float64{sx, 0.24, 0.44}, [3]float64{sx, pivY, 0.06}, 0.14, 0.16)
		// Cross tie beam and bearing journal block.
		bs.castIron.AddBox(sx-0.08, 0.62, -0.34, sx+0.08, 0.74, 0.34)
		bs.anvilSteel.AddCylinderBetween([3]float64{sx - 0.13, pivY, 0}, [3]float64{sx + 0.13, pivY, 0}, 0.14, 0.14, 14, true, true)
	}
	// Lower cross-frame tie bar between pedestals.
	bs.castIron.AddBox(-0.76, 0.22, -0.46, 0.76, 0.32, -0.34)
	bs.castIron.AddBox(-0.76, 0.22, 0.34, 0.76, 0.32, 0.46)

	// Geared tilt handwheel assembly on +X side.
	bs.boilerSteel.AddBox(0.84, pivY-0.20, -0.18, 1.00, pivY+0.20, 0.18)
	bs.anvilSteel.AddCylinderBetween([3]float64{0.96, pivY, 0}, [3]float64{1.06, pivY, 0}, 0.05, 0.05, 10, true, true)
	fndrAddHandwheel(&bs.hazard, [3]float64{1.07, pivY, 0}, 0.32, 0, 0, math.Pi/2)

	// Copper burner gas manifold feeding the base.
	bs.copperPipe.AddCylinderBetween([3]float64{-0.96, 0.34, -0.58}, [3]float64{-0.32, 0.34, -0.58}, 0.045, 0.045, 10, true, true)
	bs.copperPipe.AddCylinderBetween([3]float64{-0.32, 0.34, -0.58}, [3]float64{-0.32, 0.62, -0.42}, 0.042, 0.038, 10, true, true)
	bs.castIron.AddCylinder(-0.96, 0.14, -0.58, 0.08, 0.08, 0.34, 10, true, true)

	// Tilting crucible body built in local space and rotated around X axis by seed-varied tilt.
	tilt := rng.RangeF(0.06, 0.22)
	var pot fndrBuilderSet
	// Riveted steel outer jacket & belly bands.
	pot.boilerSteel.addHollowVessel(0, -0.68, 0, 0.48, 0.62, 0.09, 1.32, 24)
	pot.castIron.AddFlatRing([3]float64{0, -0.20, 0}, 0.51, 0.59, 0.09, 24, 0, 0, 0)
	pot.castIron.AddFlatRing([3]float64{0, 0.26, 0}, 0.56, 0.64, 0.09, 24, 0, 0, 0)
	pot.castIron.AddFlatRing([3]float64{0, 0.58, 0}, 0.60, 0.67, 0.08, 24, 0, 0, 0)
	fndrAddRivetsRing(&pot.anvilSteel, 0, 0.26, 0, 0.645, 16)
	// Trunnion pins on -X and +X.
	pot.anvilSteel.AddCylinderBetween([3]float64{-0.82, 0, 0}, [3]float64{-0.54, 0, 0}, 0.075, 0.075, 12, true, true)
	pot.anvilSteel.AddCylinderBetween([3]float64{0.54, 0, 0}, [3]float64{0.82, 0, 0}, 0.075, 0.075, 12, true, true)

	// Refractory firebrick inner lining collar.
	pot.firebrick.AddFlatRing([3]float64{0, 0.61, 0}, 0.49, 0.60, 0.11, 24, 0, 0, 0)

	// Pouring lip spout extending toward +Z.
	pot.castIron.AddBox(-0.16, 0.44, 0.54, 0.16, 0.54, 0.88)
	pot.castIron.AddBox(-0.16, 0.54, 0.54, -0.10, 0.68, 0.88)
	pot.castIron.AddBox(0.10, 0.54, 0.54, 0.16, 0.68, 0.88)
	pot.moltenSteel.AddBox(-0.09, 0.53, 0.50, 0.09, 0.58, 0.86)

	// Glowing molten metal pool inside crucible + darker floating slag crust chunks.
	pot.moltenSteel.AddCylinder(0, 0.46, 0, 0.50, 0.50, 0.07, 22, false, true)
	pot.ember.AddFlatRing([3]float64{0, 0.535, 0}, 0.34, 0.50, 0.025, 20, 0, 0, 0)
	for i := range 5 {
		ang := rng.RangeF(0, 2.0*math.Pi)
		rad := rng.RangeF(0.10, 0.38)
		pot.castIron.AddSphere([3]float64{rad * math.Cos(ang), 0.54, rad * math.Sin(ang)}, 0.065, 0.028, 0.055, 4, 6)
		_ = i
	}

	fndrAppendSet(bs, &pot, [3]float64{0, pivY, 0}, tilt, 0, 0, 1.0)
}

// -----------------------------------------------------------------------------
// 3. drop-hammer: Twin-column steam/pneumatic industrial forging press with
//    massive anvil die, glowing hot billet, ram head, and overhead cylinder
// -----------------------------------------------------------------------------

func fndrBuildDropHammer(bs *fndrBuilderSet, _, _, _ float64, rng *fndrRNG) {
	// Reinforced concrete vibration-isolation plinth.
	bs.concrete.AddBox(-1.18, 0, -0.92, 1.18, 0.32, 0.92)
	// Hazard-yellow safety floor trim on front edge.
	bs.hazard.AddBox(-1.18, 0.30, 0.84, 1.18, 0.34, 0.92)

	// Massive cast-iron anvil sow block + machined oiled-steel lower die.
	bs.castIron.AddFrustumBox(0, 0.32, 0, 1.24, 1.02, 0.94, 0.78, 0.68)
	bs.anvilSteel.AddBox(-0.38, 1.00, -0.32, 0.38, 1.24, 0.32)
	// Forging die dovetail keyways.
	bs.castIron.AddBox(-0.42, 1.00, -0.10, 0.42, 1.08, 0.10)

	// Glowing forged steel billet resting on the lower anvil die.
	billetYaw := rng.RangeF(-0.35, 0.35)
	bs.ember.AddOrientedBox([3]float64{0, 1.30, 0}, [3]float64{0.46, 0.12, 0.22}, 0, billetYaw, 0)
	bs.moltenSteel.AddOrientedBox([3]float64{0, 1.31, 0}, [3]float64{0.34, 0.11, 0.14}, 0, billetYaw, 0)

	// Twin ribbed cast-iron A-frame guide columns on -X and +X.
	for _, sx := range []float64{-0.86, 0.86} {
		// Foot flange.
		bs.castIron.AddBox(sx-0.28, 0.32, -0.58, sx+0.28, 0.48, 0.58)
		// Main tapered column body.
		bs.castIron.AddFrustumBox(sx, 0.48, 0, 0.44, 0.84, 0.34, 0.54, 2.52)
		// Exterior reinforcing web ribs.
		bs.boilerSteel.AddBox(sx-0.24, 0.52, -0.06, sx+0.24, 2.94, 0.06)
		// Machined steel vertical guideway rail facing inward.
		inX := sx - 0.19
		if sx < 0 {
			inX = sx + 0.19
		}
		bs.anvilSteel.AddBox(inX-0.04, 1.10, -0.14, inX+0.04, 2.96, 0.14)
	}

	// Heavy overhead arch entablature & crosshead beam.
	bs.castIron.AddBox(-1.12, 2.98, -0.44, 1.12, 3.42, 0.44)
	bs.boilerSteel.AddBox(-1.04, 3.06, -0.48, 1.04, 3.34, 0.48)
	// Tie-rod bolts across crown.
	for _, bz := range []float64{-0.32, 0.32} {
		bs.anvilSteel.AddCylinderBetween([3]float64{-1.18, 3.20, bz}, [3]float64{1.18, 3.20, bz}, 0.045, 0.045, 10, true, true)
	}

	// Overhead riveted steam/pneumatic power cylinder.
	bs.boilerSteel.AddCylinder(0, 3.42, 0, 0.42, 0.42, 0.88, 20, true, true)
	bs.castIron.AddFlatRing([3]float64{0, 3.46, 0}, 0.40, 0.52, 0.08, 20, 0, 0, 0)
	bs.castIron.AddFlatRing([3]float64{0, 4.28, 0}, 0.0, 0.50, 0.08, 20, 0, 0, 0)
	fndrAddRivetsRing(&bs.anvilSteel, 0, 3.86, 0, 0.428, 14)

	// Suspended sliding hammer ram + upper die (seed-varied stroke height).
	ramBotY := rng.RangeF(1.78, 2.28)
	// Piston rod connecting cylinder to ram.
	bs.anvilSteel.AddCylinder(0, ramBotY+0.54, 0, 0.095, 0.095, 3.44-(ramBotY+0.54), 14, true, true)
	// Heavy cast-iron ram head sliding between guideways.
	bs.castIron.AddBox(-0.64, ramBotY+0.14, -0.34, 0.64, ramBotY+0.58, 0.34)
	// Hazard-yellow warning stripe across ram front.
	bs.hazard.AddBox(-0.62, ramBotY+0.26, 0.33, 0.62, ramBotY+0.44, 0.36)
	// Oiled-steel upper hammer die block.
	bs.anvilSteel.AddBox(-0.36, ramBotY, -0.28, 0.36, ramBotY+0.16, 0.28)

	// Copper steam feed pipe, valve chest, and control lever on +X side.
	bs.boilerSteel.AddBox(0.42, 3.56, -0.18, 0.72, 4.10, 0.18)
	bs.copperPipe.AddCylinder(0.96, 0.48, -0.38, 0.065, 0.065, 3.42, 10, true, true)
	bs.copperPipe.AddCylinderBetween([3]float64{0.96, 3.84, -0.38}, [3]float64{0.68, 3.84, 0}, 0.06, 0.06, 10, true, true)
	bs.copperPipe.AddCylinderBetween([3]float64{0.96, 2.15, -0.38}, [3]float64{0.96, 2.15, 0.26}, 0.04, 0.04, 8, true, true)
	fndrAddHandwheel(&bs.hazard, [3]float64{0.96, 2.15, 0.28}, 0.18, math.Pi/2, 0, 0)

	// Foot-treadle control bar wrapping front base.
	bs.anvilSteel.AddCylinderBetween([3]float64{-0.74, 0.44, 0.72}, [3]float64{0.74, 0.44, 0.72}, 0.028, 0.028, 8, true, true)
	bs.castIron.AddBeamBetween([3]float64{-0.74, 0.44, 0.72}, [3]float64{-0.74, 0.44, 0.42}, 0.04, 0.05)
	bs.castIron.AddBeamBetween([3]float64{0.74, 0.44, 0.72}, [3]float64{0.74, 0.44, 0.42}, 0.04, 0.05)
}

// -----------------------------------------------------------------------------
// 4. ingot-mold-table: Heavy casting bench with rows of tapered iron ingot
//    molds, freshly poured glowing ingots, cooled steel bars, and tongs rack
// -----------------------------------------------------------------------------

func fndrBuildIngotMoldTable(bs *fndrBuilderSet, _, _, _ float64, rng *fndrRNG) {
	// Heavy riveted steel table legs with leveling footplates and cross braces.
	legXs := []float64{-1.24, 0.0, 1.24}
	legZs := []float64{-0.54, 0.54}
	tableTopY := 0.82
	for _, lx := range legXs {
		for _, lz := range legZs {
			bs.castIron.AddBox(lx-0.09, 0, lz-0.09, lx+0.09, 0.05, lz+0.09)
			bs.boilerSteel.AddBox(lx-0.055, 0.05, lz-0.055, lx+0.055, tableTopY-0.08, lz+0.055)
		}
		// Front-to-back lower tie bar.
		bs.boilerSteel.AddBox(lx-0.035, 0.24, -0.52, lx+0.035, 0.31, 0.52)
	}
	// Longitudinal stretcher rails & lower storage shelf for cooled ingots.
	bs.boilerSteel.AddBox(-1.26, 0.24, -0.54, 1.26, 0.31, -0.47)
	bs.boilerSteel.AddBox(-1.26, 0.24, 0.47, 1.26, 0.31, 0.54)
	bs.castIron.AddBox(-1.18, 0.31, -0.46, 1.18, 0.35, 0.46)

	// Stacked cooled steel ingots on the lower shelf.
	for row := range 2 {
		for col := range 5 {
			ix := -0.88 + float64(col)*0.44
			iz := -0.22 + float64(row)*0.44
			bs.anvilSteel.AddFrustumBox(ix, 0.35, iz, 0.34, 0.16, 0.28, 0.12, 0.09)
		}
	}

	// Thick cast-iron casting bedplate with recessed rim & refractory sand bed.
	bs.castIron.AddBox(-1.38, tableTopY-0.08, -0.66, 1.38, tableTopY, 0.66)
	bs.firebrick.AddBox(-1.30, tableTopY, -0.58, 1.30, tableTopY+0.04, 0.58)
	// Hazard-yellow corner bumper tabs.
	for _, sx := range []float64{-1.38, 1.30} {
		bs.hazard.AddBox(sx, tableTopY-0.08, 0.64, sx+0.08, tableTopY+0.02, 0.68)
	}

	// 2x5 grid of tapered cast-iron ingot molds on the casting bed.
	for row := range 2 {
		for col := range 5 {
			mx := -1.00 + float64(col)*0.50
			mz := -0.28 + float64(row)*0.56
			// Outer tapered mold housing with side ear lugs.
			bs.castIron.AddFrustumBox(mx, tableTopY+0.04, mz, 0.42, 0.24, 0.38, 0.20, 0.18)
			bs.castIron.AddBox(mx-0.24, tableTopY+0.12, mz-0.04, mx+0.24, tableTopY+0.18, mz+0.04)

			// Seed-driven pour state: molten bright, cooling ember, or solidified steel.
			roll := rng.Unit()
			switch {
			case roll < 0.42 || (row == 0 && col == 2):
				bs.moltenSteel.AddFrustumBox(mx, tableTopY+0.19, mz, 0.30, 0.13, 0.28, 0.11, 0.04)
				bs.ember.AddBox(mx-0.16, tableTopY+0.21, mz-0.075, mx+0.16, tableTopY+0.225, mz+0.075)
			case roll < 0.76:
				bs.ember.AddFrustumBox(mx, tableTopY+0.19, mz, 0.30, 0.13, 0.27, 0.11, 0.04)
			default:
				bs.anvilSteel.AddFrustumBox(mx, tableTopY+0.19, mz, 0.30, 0.13, 0.26, 0.10, 0.05)
			}
		}
	}

	// Side copper pouring launder trough + overhead guide rail bar.
	bs.boilerSteel.AddBox(-1.34, tableTopY, -0.62, -1.26, tableTopY+0.44, -0.54)
	bs.boilerSteel.AddBox(1.26, tableTopY, -0.62, 1.34, tableTopY+0.44, -0.54)
	bs.hazard.AddCylinderBetween([3]float64{-1.34, tableTopY + 0.40, -0.58}, [3]float64{1.34, tableTopY + 0.40, -0.58}, 0.032, 0.032, 10, true, true)
	// Hanging foundry tongs & slag skimmer hooks on the rear rail.
	for i := range 3 {
		tx := -0.70 + float64(i)*0.70
		bs.anvilSteel.AddCylinderBetween([3]float64{tx, tableTopY + 0.40, -0.58}, [3]float64{tx, tableTopY - 0.12, -0.62}, 0.016, 0.016, 6, true, true)
		bs.copperPipe.AddBox(tx-0.06, tableTopY-0.16, -0.64, tx+0.06, tableTopY-0.10, -0.60)
	}
}

// -----------------------------------------------------------------------------
// 5. slag-cart: Narrow-gauge foundry rail pot car with flanged iron wheels,
//    riveted chassis, tipping gear, and conical slag pot full of glowing embers
// -----------------------------------------------------------------------------

func fndrBuildSlagCart(bs *fndrBuilderSet, _, _, _ float64, rng *fndrRNG) {
	// Narrow-gauge steel rail track section with concrete sleepers resting on y = 0.
	railGauge := 1.04
	for i := range 7 {
		tx := -1.20 + float64(i)*0.40
		bs.concrete.AddBox(tx-0.08, 0, -0.78, tx+0.08, 0.08, 0.78)
	}
	for _, rz := range []float64{-railGauge * 0.5, railGauge * 0.5} {
		bs.anvilSteel.AddBox(-1.30, 0.08, rz-0.04, 1.30, 0.15, rz+0.04)
	}

	// Four flanged cast-iron rail wheels on two steel axles.
	wheelR := 0.24
	axleY := 0.15 + wheelR
	for _, ax := range []float64{-0.68, 0.68} {
		bs.anvilSteel.AddCylinderBetween([3]float64{ax, axleY, -0.66}, [3]float64{ax, axleY, 0.66}, 0.048, 0.048, 12, true, true)
		for _, wz := range []float64{-railGauge * 0.5, railGauge * 0.5} {
			// Wheel tread.
			bs.castIron.AddCylinderBetween([3]float64{ax, axleY, wz - 0.045}, [3]float64{ax, axleY, wz + 0.045}, wheelR, wheelR, 18, true, true)
			// Inner flange lip.
			flangeZ := wz - 0.055
			if wz < 0 {
				flangeZ = wz + 0.055
			}
			bs.anvilSteel.AddCylinderBetween([3]float64{ax, axleY, flangeZ - 0.015}, [3]float64{ax, axleY, flangeZ + 0.015}, wheelR+0.035, wheelR+0.035, 18, true, true)
			// Axle journal box.
			boxZ := wz + 0.11
			if wz < 0 {
				boxZ = wz - 0.11
			}
			bs.castIron.AddBox(ax-0.09, axleY-0.08, boxZ-0.06, ax+0.09, axleY+0.14, boxZ+0.06)
		}
	}

	// Heavy riveted steel undercarriage frame & end bumpers/couplers.
	deckY := axleY + 0.18
	bs.boilerSteel.AddBox(-1.08, deckY, -0.64, 1.08, deckY+0.14, -0.52)
	bs.boilerSteel.AddBox(-1.08, deckY, 0.52, 1.08, deckY+0.14, 0.64)
	bs.boilerSteel.AddBox(-1.08, deckY, -0.52, -0.94, deckY+0.14, 0.52)
	bs.boilerSteel.AddBox(0.94, deckY, -0.52, 1.08, deckY+0.14, 0.52)
	// Hazard-yellow end buffer beams.
	bs.hazard.AddBox(-1.14, deckY+0.01, -0.58, -1.08, deckY+0.13, 0.58)
	bs.hazard.AddBox(1.08, deckY+0.01, -0.58, 1.14, deckY+0.13, 0.58)
	// Spring buffers & coupling rings.
	for _, sx := range []float64{-1.18, 1.18} {
		for _, bz := range []float64{-0.34, 0.34} {
			bs.anvilSteel.AddCylinderBetween([3]float64{sx * 0.96, deckY + 0.07, bz}, [3]float64{sx * 1.08, deckY + 0.07, bz}, 0.065, 0.065, 10, true, true)
		}
		bs.castIron.AddTorus([3]float64{sx * 1.06, deckY + 0.07, 0}, 0.075, 0.022, 12, 6, 0, 0, 0)
	}

	// Trunnion A-brackets & tipping gear wheel on -X end.
	trunY := deckY + 0.62
	for _, sx := range []float64{-0.78, 0.78} {
		bs.castIron.AddBeamBetween([3]float64{sx, deckY + 0.12, -0.46}, [3]float64{sx, trunY, 0}, 0.10, 0.12)
		bs.castIron.AddBeamBetween([3]float64{sx, deckY + 0.12, 0.46}, [3]float64{sx, trunY, 0}, 0.10, 0.12)
		bs.anvilSteel.AddCylinderBetween([3]float64{sx - 0.10, trunY, 0}, [3]float64{sx + 0.10, trunY, 0}, 0.09, 0.09, 12, true, true)
	}
	fndrAddHandwheel(&bs.copperPipe, [3]float64{-0.94, trunY, 0}, 0.24, 0, 0, math.Pi/2)

	// Flared conical cast-iron slag pot with reinforcing vertical ribs & glowing slag.
	tilt := rng.RangeF(-0.10, 0.10)
	var pot fndrBuilderSet
	pot.castIron.addHollowVessel(0, -0.52, 0, 0.36, 0.66, 0.08, 1.04, 22)
	pot.boilerSteel.AddFlatRing([3]float64{0, 0.02, 0}, 0.50, 0.60, 0.09, 22, 0, 0, 0)
	pot.boilerSteel.AddFlatRing([3]float64{0, 0.46, 0}, 0.64, 0.72, 0.08, 22, 0, 0, 0)
	for i := range 8 {
		ang := 2.0 * math.Pi * float64(i) / 8.0
		pBot := [3]float64{0.39 * math.Cos(ang), -0.46, 0.39 * math.Sin(ang)}
		pTop := [3]float64{0.66 * math.Cos(ang), 0.44, 0.66 * math.Sin(ang)}
		pot.castIron.AddBeamBetween(pBot, pTop, 0.055, 0.055)
	}
	// Glowing molten slag surface & crusted clinker mound.
	pot.ember.AddCylinder(0, 0.36, 0, 0.56, 0.56, 0.08, 20, false, true)
	pot.moltenSteel.AddCylinder(0, 0.43, 0, 0.34, 0.34, 0.03, 18, false, true)
	for i := range 6 {
		ang := rng.RangeF(0, 2.0*math.Pi)
		rad := rng.RangeF(0.08, 0.42)
		pot.firebrick.AddSphere([3]float64{rad * math.Cos(ang), 0.45, rad * math.Sin(ang)}, 0.09, 0.055, 0.08, 5, 6)
		_ = i
	}
	fndrAppendSet(bs, &pot, [3]float64{0, trunY, 0}, tilt, 0, 0, 1.0)
}

// -----------------------------------------------------------------------------
// 6. quench-tank: Riveted boiler-steel oil/water heat-treatment vat with
//    overhead hoist frame, immersion basket, cooling pipes, and glowing billet
// -----------------------------------------------------------------------------

func fndrBuildQuenchTank(bs *fndrBuilderSet, _, _, _ float64, rng *fndrRNG) {
	// Dark concrete containment curb pad.
	bs.concrete.AddBox(-1.26, 0, -0.84, 1.26, 0.14, 0.84)

	// Riveted boiler-steel rectangular tank walls (open top).
	wIn, dIn := 1.04, 0.62
	wall := 0.10
	tankH := 1.12
	bs.boilerSteel.AddBox(-wIn-wall, 0.14, -dIn-wall, wIn+wall, 0.24, dIn+wall)   // Floor.
	bs.boilerSteel.AddBox(-wIn-wall, 0.24, -dIn-wall, wIn+wall, 0.14+tankH, -dIn) // Back wall.
	bs.boilerSteel.AddBox(-wIn-wall, 0.24, dIn, wIn+wall, 0.14+tankH, dIn+wall)   // Front wall.
	bs.boilerSteel.AddBox(-wIn-wall, 0.24, -dIn, -wIn, 0.14+tankH, dIn)           // Left wall.
	bs.boilerSteel.AddBox(wIn, 0.24, -dIn, wIn+wall, 0.14+tankH, dIn)             // Right wall.
	// Top lip flange.
	bs.castIron.AddBox(-wIn-wall-0.05, 0.14+tankH-0.05, -dIn-wall-0.05, wIn+wall+0.05, 0.14+tankH+0.03, -dIn+0.02)
	bs.castIron.AddBox(-wIn-wall-0.05, 0.14+tankH-0.05, dIn-0.02, wIn+wall+0.05, 0.14+tankH+0.03, dIn+wall+0.05)
	bs.castIron.AddBox(-wIn-wall-0.05, 0.14+tankH-0.05, -dIn, -wIn+0.02, 0.14+tankH+0.03, dIn)
	bs.castIron.AddBox(wIn-0.02, 0.14+tankH-0.05, -dIn, wIn+wall+0.05, 0.14+tankH+0.03, dIn)

	// Exterior vertical stiffener ribs around tank perimeter.
	for _, rx := range []float64{-0.76, 0.0, 0.76} {
		bs.castIron.AddBox(rx-0.045, 0.14, dIn+wall, rx+0.045, 0.14+tankH-0.04, dIn+wall+0.08)
		bs.castIron.AddBox(rx-0.045, 0.14, -dIn-wall-0.08, rx+0.045, 0.14+tankH-0.04, -dIn-wall)
	}

	// Dark reflective quench oil/water liquid surface inside tank.
	oilY := 0.14 + tankH - 0.18
	bs.quenchOil.AddBox(-wIn, oilY-0.02, -dIn, wIn, oilY, dIn)

	// Copper heat-exchanger cooling coil manifold & shutoff valve on -X side.
	bs.copperPipe.AddCylinder(-wIn-wall-0.14, 0.24, -0.34, 0.045, 0.045, 0.86, 10, true, true)
	bs.copperPipe.AddCylinder(-wIn-wall-0.14, 0.24, 0.34, 0.045, 0.045, 0.86, 10, true, true)
	for _, cy := range []float64{0.42, 0.66, 0.90} {
		bs.copperPipe.AddCylinderBetween(
			[3]float64{-wIn - wall - 0.14, cy, -0.34},
			[3]float64{-wIn - wall - 0.14, cy, 0.34},
			0.032, 0.032, 8, true, true,
		)
	}
	fndrAddHandwheel(&bs.hazard, [3]float64{-wIn - wall - 0.20, 0.96, 0.34}, 0.14, 0, 0, math.Pi/2)

	// Overhead steel hoist gantry frame with hazard-yellow crossbeam.
	gantryH := 2.58
	for _, gx := range []float64{-wIn - wall + 0.04, wIn + wall - 0.04} {
		bs.castIron.AddBox(gx-0.06, 0.14+tankH, -0.08, gx+0.06, gantryH, 0.08)
	}
	bs.hazard.AddBox(-wIn-wall-0.10, gantryH-0.14, -0.11, wIn+wall+0.10, gantryH+0.06, 0.11)
	// Hoist trolley & drum on top beam.
	bs.castIron.AddBox(-0.26, gantryH-0.28, -0.16, 0.26, gantryH-0.12, 0.16)
	bs.anvilSteel.AddCylinderBetween([3]float64{-0.22, gantryH - 0.20, 0}, [3]float64{0.22, gantryH - 0.20, 0}, 0.08, 0.08, 12, true, true)

	// Suspended steel immersion basket (seed-varied elevation above/into oil).
	basketY := rng.RangeF(oilY+0.08, oilY+0.42)
	bs.anvilSteel.AddCylinderBetween([3]float64{-0.18, gantryH - 0.26, 0}, [3]float64{-0.52, basketY + 0.26, 0}, 0.016, 0.016, 6, true, true)
	bs.anvilSteel.AddCylinderBetween([3]float64{0.18, gantryH - 0.26, 0}, [3]float64{0.52, basketY + 0.26, 0}, 0.016, 0.016, 6, true, true)
	// Basket frame & slatted bottom.
	bs.anvilSteel.AddBox(-0.56, basketY, -0.34, 0.56, basketY+0.04, 0.34)
	bs.anvilSteel.AddBox(-0.56, basketY+0.24, -0.34, 0.56, basketY+0.28, -0.30)
	bs.anvilSteel.AddBox(-0.56, basketY+0.24, 0.30, 0.56, basketY+0.28, 0.34)
	bs.anvilSteel.AddBox(-0.56, basketY+0.24, -0.30, -0.52, basketY+0.28, 0.30)
	bs.anvilSteel.AddBox(0.52, basketY+0.24, -0.30, 0.56, basketY+0.28, 0.30)
	for _, bx := range []float64{-0.54, 0.54} {
		for _, bz := range []float64{-0.32, 0.32} {
			bs.anvilSteel.AddBox(bx-0.02, basketY+0.04, bz-0.02, bx+0.02, basketY+0.24, bz+0.02)
		}
	}

	// Glowing freshly forged steel gear/ingot piece sitting inside the quench basket.
	bs.ember.AddCylinder(0, basketY+0.04, 0, 0.22, 0.22, 0.14, 14, true, true)
	bs.moltenSteel.AddCylinder(0, basketY+0.07, 0, 0.13, 0.13, 0.12, 12, true, true)
}

// -----------------------------------------------------------------------------
// 7. overhead-ladle: Bridge-crane gantry bay carrying a suspended molten-metal
//    pouring ladle with bail yoke, twin wire cables, and warning beacon
// -----------------------------------------------------------------------------

func fndrBuildOverheadLadle(bs *fndrBuilderSet, _, _, _ float64, rng *fndrRNG) {
	spanX := 2.60
	gantryH := 4.95
	// Four reinforced concrete piers & heavy H-beam upright gantry columns.
	for _, sx := range []float64{-spanX, spanX} {
		for _, sz := range []float64{-1.25, 1.25} {
			bs.concrete.AddBox(sx-0.28, 0, sz-0.28, sx+0.28, 0.36, sz+0.28)
			// H-beam column (two flanges + web).
			bs.boilerSteel.AddBox(sx-0.14, 0.36, sz-0.14, sx+0.14, gantryH-0.30, sz-0.09)
			bs.boilerSteel.AddBox(sx-0.14, 0.36, sz+0.09, sx+0.14, gantryH-0.30, sz+0.14)
			bs.boilerSteel.AddBox(sx-0.03, 0.36, sz-0.09, sx+0.03, gantryH-0.30, sz+0.09)
		}
		// Side X-bracing between front and rear columns.
		bs.castIron.AddBeamBetween([3]float64{sx, 0.50, -1.25}, [3]float64{sx, 2.60, 1.25}, 0.07, 0.07)
		bs.castIron.AddBeamBetween([3]float64{sx, 0.50, 1.25}, [3]float64{sx, 2.60, -1.25}, 0.07, 0.07)
		bs.castIron.AddBeamBetween([3]float64{sx, 2.60, -1.25}, [3]float64{sx, 4.55, 1.25}, 0.07, 0.07)
		bs.castIron.AddBeamBetween([3]float64{sx, 2.60, 1.25}, [3]float64{sx, 4.55, -1.25}, 0.07, 0.07)
		// Runway end-truck girder.
		bs.castIron.AddBox(sx-0.18, gantryH-0.32, -1.50, sx+0.18, gantryH-0.04, 1.50)
	}

	// Twin overhead hazard-yellow bridge crane girders spanning X.
	for _, gz := range []float64{-0.52, 0.52} {
		bs.hazard.AddBox(-spanX-0.18, gantryH-0.24, gz-0.14, spanX+0.18, gantryH+0.18, gz+0.14)
		// Top steel trolley rail.
		bs.anvilSteel.AddBox(-spanX, gantryH+0.18, gz-0.04, spanX, gantryH+0.24, gz+0.04)
	}
	// End cross ties & amber warning beacon on bridge.
	bs.castIron.AddBox(-spanX-0.18, gantryH-0.18, -0.64, -spanX+0.10, gantryH+0.12, 0.64)
	bs.castIron.AddBox(spanX-0.10, gantryH-0.18, -0.64, spanX+0.18, gantryH+0.12, 0.64)
	bs.ember.AddCylinder(-spanX+0.14, gantryH+0.18, 0.52, 0.08, 0.07, 0.18, 10, true, true)

	// Rolling hoist trolley carriage (seed-varied X position along bridge).
	trolleyX := rng.RangeF(-0.65, 0.65)
	bs.castIron.AddBox(trolleyX-0.68, gantryH-0.08, -0.64, trolleyX+0.68, gantryH+0.14, 0.64)
	bs.boilerSteel.AddCylinderBetween([3]float64{trolleyX - 0.44, gantryH + 0.24, 0}, [3]float64{trolleyX + 0.44, gantryH + 0.24, 0}, 0.20, 0.20, 14, true, true)
	// Copper motor busbars along girder.
	bs.copperPipe.AddCylinderBetween([3]float64{-spanX, gantryH - 0.16, -0.68}, [3]float64{spanX, gantryH - 0.16, -0.68}, 0.025, 0.025, 8, true, true)

	// Twin steel hoist cables & spreader hook block.
	ladleCenterY := 1.72
	spreaderY := 3.12
	for _, cx := range []float64{-0.42, 0.42} {
		bs.anvilSteel.AddCylinderBetween([3]float64{trolleyX + cx, gantryH + 0.14, -0.14}, [3]float64{trolleyX + cx, spreaderY, -0.10}, 0.022, 0.022, 8, true, true)
		bs.anvilSteel.AddCylinderBetween([3]float64{trolleyX + cx, gantryH + 0.14, 0.14}, [3]float64{trolleyX + cx, spreaderY, 0.10}, 0.022, 0.022, 8, true, true)
	}
	// Heavy yellow spreader beam & forged steel J-hooks.
	bs.hazard.AddBox(trolleyX-0.96, spreaderY-0.14, -0.18, trolleyX+0.96, spreaderY+0.12, 0.18)
	for _, hx := range []float64{-0.86, 0.86} {
		bs.anvilSteel.AddBox(trolleyX+hx-0.06, ladleCenterY-0.04, -0.09, trolleyX+hx+0.06, spreaderY-0.14, 0.09)
		bs.castIron.AddSphere([3]float64{trolleyX + hx, ladleCenterY, 0}, 0.12, 0.12, 0.12, 6, 8)
	}

	// Suspended riveted molten-metal pouring ladle.
	ladleTilt := rng.RangeF(0.04, 0.16)
	var ladle fndrBuilderSet
	ladle.boilerSteel.addHollowVessel(0, -0.78, 0, 0.56, 0.72, 0.10, 1.56, 24)
	ladle.castIron.AddFlatRing([3]float64{0, -0.32, 0}, 0.60, 0.69, 0.10, 24, 0, 0, 0)
	ladle.castIron.AddFlatRing([3]float64{0, 0.22, 0}, 0.66, 0.76, 0.10, 24, 0, 0, 0)
	ladle.castIron.AddFlatRing([3]float64{0, 0.68, 0}, 0.70, 0.80, 0.10, 24, 0, 0, 0)
	fndrAddRivetsRing(&ladle.anvilSteel, 0, 0.22, 0, 0.765, 18)
	// Trunnion pins engaging the crane hooks.
	ladle.anvilSteel.AddCylinderBetween([3]float64{-0.94, 0, 0}, [3]float64{-0.68, 0, 0}, 0.085, 0.085, 12, true, true)
	ladle.anvilSteel.AddCylinderBetween([3]float64{0.68, 0, 0}, [3]float64{0.94, 0, 0}, 0.085, 0.085, 12, true, true)
	// Firebrick refractory rim & lip pouring spout.
	ladle.firebrick.AddFlatRing([3]float64{0, 0.74, 0}, 0.58, 0.71, 0.12, 24, 0, 0, 0)
	ladle.castIron.AddBox(-0.18, 0.56, 0.62, 0.18, 0.66, 0.98)
	ladle.castIron.AddBox(-0.18, 0.66, 0.62, -0.11, 0.80, 0.98)
	ladle.castIron.AddBox(0.11, 0.66, 0.62, 0.18, 0.80, 0.98)
	// Glowing molten steel pool & lip stream.
	ladle.moltenSteel.AddCylinder(0, 0.58, 0, 0.60, 0.60, 0.08, 22, false, true)
	ladle.moltenSteel.AddBox(-0.10, 0.65, 0.58, 0.10, 0.71, 0.96)
	ladle.ember.AddFlatRing([3]float64{0, 0.665, 0}, 0.42, 0.60, 0.025, 20, 0, 0, 0)

	fndrAppendSet(bs, &ladle, [3]float64{trolleyX, ladleCenterY, 0}, ladleTilt, 0, 0, 1.0)
}

// -----------------------------------------------------------------------------
// 8. iron-foundry: Complete assembled industrial iron foundry floor combining
//    blast furnace, overhead ladle bay, molten crucible, drop-hammer, ingot
//    mold table, quench tank, and rail slag cart on a concrete casting floor
// -----------------------------------------------------------------------------

func fndrBuildIronFoundry(bs *fndrBuilderSet, _, _, _ float64, rng *fndrRNG) {
	// Heavy dark industrial concrete foundry floor slab with drainage channels & hazard borders.
	floorH := 0.18
	bs.concrete.AddBox(-6.60, 0, -5.50, 6.60, floorH, 5.50)
	// Perimeter hazard-yellow safety curb stripes.
	bs.hazard.AddBox(-6.50, floorH, 5.18, 6.50, floorH+0.025, 5.36)
	bs.hazard.AddBox(-6.50, floorH, -5.36, 6.50, floorH+0.025, -5.18)
	// Embedded pouring-bay steel grate floor plates in the center.
	bs.castIron.AddBox(-2.20, floorH, -1.60, 2.20, floorH+0.02, 2.40)

	// 1. Blast furnace at rear-left (-3.8, -2.8).
	var furnace fndrBuilderSet
	fndrBuildBlastFurnace(&furnace, 3.80, 3.80, 6.40, rng)
	fndrAppendSet(bs, &furnace, [3]float64{-3.85, floorH, -2.75}, 0, 0.25, 0, 0.96)

	// 2. Overhead bridge-crane ladle bay spanning the central pouring zone (0.2, -0.4).
	var ladle fndrBuilderSet
	fndrBuildOverheadLadle(&ladle, 5.60, 3.10, 5.20, rng)
	fndrAppendSet(bs, &ladle, [3]float64{0.35, floorH, -0.55}, 0, 0, 0, 0.96)

	// 3. Ingot mold casting table directly beneath/forward of the pouring ladle bay.
	var table fndrBuilderSet
	fndrBuildIngotMoldTable(&table, 2.80, 1.35, 1.30, rng)
	fndrAppendSet(bs, &table, [3]float64{0.35, floorH, 2.05}, 0, 0, 0, 1.0)

	// 4. Tilting molten crucible station on the left pouring apron (-4.2, 2.0).
	var crucible fndrBuilderSet
	fndrBuildMoltenCrucible(&crucible, 2.15, 1.85, 2.10, rng)
	fndrAppendSet(bs, &crucible, [3]float64{-4.10, floorH, 2.15}, 0, 0.52, 0, 1.0)

	// 5. Heavy steam drop-hammer press on the right forging side (4.4, -2.6).
	var hammer fndrBuilderSet
	fndrBuildDropHammer(&hammer, 2.40, 1.90, 4.35, rng)
	fndrAppendSet(bs, &hammer, [3]float64{4.35, floorH, -2.65}, 0, -0.35, 0, 0.96)

	// 6. Quench tank paired beside the drop-hammer (4.4, 1.6).
	var quench fndrBuilderSet
	fndrBuildQuenchTank(&quench, 2.60, 1.75, 2.65, rng)
	fndrAppendSet(bs, &quench, [3]float64{4.45, floorH, 1.75}, 0, -math.Pi/2, 0, 0.96)

	// 7. Narrow-gauge slag cart on front spur track (-0.9, 4.1).
	var cart fndrBuilderSet
	fndrBuildSlagCart(&cart, 2.60, 1.65, 1.85, rng)
	fndrAppendSet(bs, &cart, [3]float64{-1.25, floorH, 4.05}, 0, 0, 0, 0.95)

	// Extended narrow-gauge rail spur connecting cart to furnace side.
	for _, rz := range []float64{3.55, 4.55} {
		bs.anvilSteel.AddBox(-5.80, floorH+0.02, rz-0.035, 2.80, floorH+0.09, rz+0.035)
	}
}

// BuildFoundrySceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// industrial iron foundry prop GLB asset under style-matched forge lighting.
func BuildFoundrySceneDoc(glbRelPath string, report FoundryReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(3.4, radius*2.45)

	az := 0.54
	el := 0.26
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.25, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := fndrLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := fndrResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = fndrResolveStyle(DefaultFoundryStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.05)
	fogMaxOp := float32(0.42)

	modelID := "foundry_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    fndrRoundF32(camX),
			Y:    fndrRoundF32(camY),
			PosZ: fndrRoundF32(camZ),
			RotX: fndrRoundF32(camPitch),
			RotY: fndrRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "foundry_key",
			Name: "Foundry Overhead Key",
			X:    fndrRoundF32(cx - dist*0.62),
			Y:    fndrRoundF32(cy + dist*1.15),
			PosZ: fndrRoundF32(cz + dist*0.58),
			RotX: -0.66,
			RotY: -0.64,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "furnace_glow_fill",
			Name: "Molten Furnace Fill",
			X:    fndrRoundF32(cx + spanX*0.58),
			Y:    fndrRoundF32(max(1.4, spanY*0.48)),
			PosZ: fndrRoundF32(cz + spanZ*0.52),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     fndrRoundF32(max(14.0, radius*4.8)),
			},
		},
		{
			ID:    modelID,
			Name:  "Foundry " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Foundry - " + report.Type,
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
				Color:         pal.fogColor,
				Density:       pal.fogDensity,
				MaxOpacity:    &fogMaxOp,
				HeightEnabled: true,
				HeightBase:    0,
				HeightFalloff: 0.16,
				HeightDensity: pal.fogDensity,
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

// BuildFoundrySceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated industrial iron foundry asset.
func BuildFoundrySceneYAML(glbRelPath string, report FoundryReport) ([]byte, error) {
	doc := BuildFoundrySceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate foundry scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode foundry scene: %w", err)
	}
	return raw, nil
}

func fndrLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(fndrClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func fndrRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
