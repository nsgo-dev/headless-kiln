package scenebrewerygen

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

// Supported procedural craft brewery and taproom prop presets for BuildBrewery.
const (
	BreweryTypeMashTun       = "mash-tun"
	BreweryTypeFermenterTank = "fermenter-tank"
	BreweryTypeTaproomBar    = "taproom-bar"
	BreweryTypeOakBarrelRack = "oak-barrel-rack"
	BreweryTypeKegPallet     = "keg-pallet"
	BreweryTypeBottlingTable = "bottling-table"
	BreweryTypeGrainHopper   = "grain-hopper"
	BreweryTypeCraftBrewery  = "craft-brewery"
)

// Supported material and lighting styles for BuildBrewery.
const (
	BreweryStyleCopperHeritage = "copper-heritage"
	BreweryStyleSteelMicrobrew = "steel-microbrew"
	BreweryStyleBavarianOak    = "bavarian-oak"
	BreweryStyleIndustrialLoft = "industrial-loft"
)

// Defaults for procedural craft brewery and taproom asset generation.
const (
	DefaultBreweryType  = BreweryTypeMashTun
	DefaultBreweryStyle = BreweryStyleCopperHeritage
	DefaultBrewerySeed  = int64(1)
)

// BreweryTypes returns all 8 supported brewery prop presets in canonical order.
func BreweryTypes() []string {
	return []string{
		BreweryTypeMashTun,
		BreweryTypeFermenterTank,
		BreweryTypeTaproomBar,
		BreweryTypeOakBarrelRack,
		BreweryTypeKegPallet,
		BreweryTypeBottlingTable,
		BreweryTypeGrainHopper,
		BreweryTypeCraftBrewery,
	}
}

// BreweryStyles returns all 4 supported brewery styles in canonical order.
func BreweryStyles() []string {
	return []string{
		BreweryStyleCopperHeritage,
		BreweryStyleSteelMicrobrew,
		BreweryStyleBavarianOak,
		BreweryStyleIndustrialLoft,
	}
}

// BreweryOptions configures procedural craft brewery and taproom prop
// generation. Generated assets rest flush on y = 0 with deterministic geometry,
// clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type BreweryOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// BreweryReport summarizes a generated procedural brewery prop asset.
type BreweryReport struct {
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

type brwyDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func brwyDefaultDims(preset string) (brwyDefaults, bool) {
	switch preset {
	case BreweryTypeMashTun:
		return brwyDefaults{Width: 2.10, Depth: 2.10, Height: 3.15}, true
	case BreweryTypeFermenterTank:
		return brwyDefaults{Width: 1.85, Depth: 1.85, Height: 3.45}, true
	case BreweryTypeTaproomBar:
		return brwyDefaults{Width: 3.20, Depth: 1.25, Height: 2.45}, true
	case BreweryTypeOakBarrelRack:
		return brwyDefaults{Width: 2.60, Depth: 1.05, Height: 2.15}, true
	case BreweryTypeKegPallet:
		return brwyDefaults{Width: 1.45, Depth: 1.25, Height: 1.55}, true
	case BreweryTypeBottlingTable:
		return brwyDefaults{Width: 2.15, Depth: 0.95, Height: 1.75}, true
	case BreweryTypeGrainHopper:
		return brwyDefaults{Width: 1.65, Depth: 1.45, Height: 2.55}, true
	case BreweryTypeCraftBrewery:
		return brwyDefaults{Width: 8.60, Depth: 6.80, Height: 3.80}, true
	default:
		return brwyDefaults{}, false
	}
}

type brwyStyleSpec struct {
	copperRGB     [3]float32
	copperRough   float32
	steelRGB      [3]float32
	steelRough    float32
	oakRGB        [3]float32
	oakRough      float32
	ironRGB       [3]float32
	brickRGB      [3]float32
	slateRGB      [3]float32
	brassRGB      [3]float32
	amberRGB      [3]float32
	foamRGB       [3]float32
	burlapRGB     [3]float32
	glassRGB      [3]float32
	bulbRGB       [3]float32
	bulbGain      float32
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

func brwyResolveStyle(name string) (string, brwyStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultBreweryStyle
	}
	switch s {
	case BreweryStyleCopperHeritage:
		return s, brwyStyleSpec{
			copperRGB:     [3]float32{0.84, 0.44, 0.24},
			copperRough:   0.24,
			steelRGB:      [3]float32{0.76, 0.78, 0.80},
			steelRough:    0.30,
			oakRGB:        [3]float32{0.34, 0.20, 0.11},
			oakRough:      0.58,
			ironRGB:       [3]float32{0.14, 0.14, 0.15},
			brickRGB:      [3]float32{0.52, 0.21, 0.15},
			slateRGB:      [3]float32{0.18, 0.19, 0.21},
			brassRGB:      [3]float32{0.82, 0.64, 0.24},
			amberRGB:      [3]float32{0.72, 0.34, 0.06},
			foamRGB:       [3]float32{0.94, 0.90, 0.80},
			burlapRGB:     [3]float32{0.64, 0.52, 0.34},
			glassRGB:      [3]float32{0.88, 0.93, 0.94},
			bulbRGB:       [3]float32{1.00, 0.74, 0.34},
			bulbGain:      4.2,
			skyZenith:     "#1c1410",
			skyHorizon:    "#3f2c20",
			skyGround:     "#16100c",
			fogColor:      "#2c1f17",
			keyHex:        "#ffe4bc",
			fillHex:       "#ffb464",
			ambientHex:    "#4a3628",
			keyIntensity:  2.35,
			fillIntensity: 1.15,
			ambientInt:    0.42,
			iblInt:        0.56,
			fogDensity:    0.0026,
		}, nil
	case BreweryStyleSteelMicrobrew:
		return s, brwyStyleSpec{
			copperRGB:     [3]float32{0.74, 0.48, 0.34},
			copperRough:   0.28,
			steelRGB:      [3]float32{0.84, 0.86, 0.88},
			steelRough:    0.24,
			oakRGB:        [3]float32{0.58, 0.42, 0.26},
			oakRough:      0.52,
			ironRGB:       [3]float32{0.20, 0.22, 0.24},
			brickRGB:      [3]float32{0.48, 0.46, 0.44},
			slateRGB:      [3]float32{0.22, 0.25, 0.29},
			brassRGB:      [3]float32{0.78, 0.72, 0.50},
			amberRGB:      [3]float32{0.76, 0.40, 0.09},
			foamRGB:       [3]float32{0.96, 0.94, 0.88},
			burlapRGB:     [3]float32{0.70, 0.60, 0.44},
			glassRGB:      [3]float32{0.90, 0.95, 0.97},
			bulbRGB:       [3]float32{1.00, 0.88, 0.66},
			bulbGain:      3.5,
			skyZenith:     "#1e262e",
			skyHorizon:    "#4c5864",
			skyGround:     "#1b2026",
			fogColor:      "#353f48",
			keyHex:        "#f8fbff",
			fillHex:       "#cfe0f2",
			ambientHex:    "#54606c",
			keyIntensity:  2.55,
			fillIntensity: 1.20,
			ambientInt:    0.48,
			iblInt:        0.64,
			fogDensity:    0.0018,
		}, nil
	case BreweryStyleBavarianOak:
		return s, brwyStyleSpec{
			copperRGB:     [3]float32{0.78, 0.38, 0.18},
			copperRough:   0.26,
			steelRGB:      [3]float32{0.72, 0.72, 0.70},
			steelRough:    0.34,
			oakRGB:        [3]float32{0.46, 0.28, 0.14},
			oakRough:      0.54,
			ironRGB:       [3]float32{0.16, 0.14, 0.13},
			brickRGB:      [3]float32{0.62, 0.32, 0.20},
			slateRGB:      [3]float32{0.24, 0.21, 0.18},
			brassRGB:      [3]float32{0.88, 0.68, 0.22},
			amberRGB:      [3]float32{0.66, 0.28, 0.05},
			foamRGB:       [3]float32{0.95, 0.91, 0.81},
			burlapRGB:     [3]float32{0.68, 0.56, 0.36},
			glassRGB:      [3]float32{0.88, 0.91, 0.88},
			bulbRGB:       [3]float32{1.00, 0.78, 0.38},
			bulbGain:      4.0,
			skyZenith:     "#201810",
			skyHorizon:    "#4e3824",
			skyGround:     "#1a120c",
			fogColor:      "#362618",
			keyHex:        "#ffebc4",
			fillHex:       "#f5b868",
			ambientHex:    "#56402a",
			keyIntensity:  2.30,
			fillIntensity: 1.10,
			ambientInt:    0.44,
			iblInt:        0.54,
			fogDensity:    0.0024,
		}, nil
	case BreweryStyleIndustrialLoft:
		return s, brwyStyleSpec{
			copperRGB:     [3]float32{0.68, 0.34, 0.20},
			copperRough:   0.32,
			steelRGB:      [3]float32{0.58, 0.60, 0.64},
			steelRough:    0.36,
			oakRGB:        [3]float32{0.22, 0.14, 0.09},
			oakRough:      0.62,
			ironRGB:       [3]float32{0.10, 0.10, 0.11},
			brickRGB:      [3]float32{0.38, 0.16, 0.13},
			slateRGB:      [3]float32{0.12, 0.13, 0.15},
			brassRGB:      [3]float32{0.72, 0.54, 0.26},
			amberRGB:      [3]float32{0.62, 0.26, 0.05},
			foamRGB:       [3]float32{0.90, 0.85, 0.74},
			burlapRGB:     [3]float32{0.54, 0.44, 0.30},
			glassRGB:      [3]float32{0.82, 0.86, 0.88},
			bulbRGB:       [3]float32{1.00, 0.62, 0.24},
			bulbGain:      4.6,
			skyZenith:     "#101014",
			skyHorizon:    "#282220",
			skyGround:     "#0c0c0e",
			fogColor:      "#1d1918",
			keyHex:        "#ffd2a0",
			fillHex:       "#ff9848",
			ambientHex:    "#322826",
			keyIntensity:  2.10,
			fillIntensity: 1.05,
			ambientInt:    0.36,
			iblInt:        0.46,
			fogDensity:    0.0032,
		}, nil
	default:
		return "", brwyStyleSpec{}, fmt.Errorf("scene: unsupported brewery style %q (want one of: %s)", name, strings.Join(BreweryStyles(), ", "))
	}
}

type brwyResolvedOpts struct {
	preset  string
	style   string
	palette brwyStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims brwyDefaults
	seed    int64
}

func brwyIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func brwyResolveOptions(opts BreweryOptions) (brwyResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultBreweryType
	}
	defs, ok := brwyDefaultDims(preset)
	if !ok {
		return brwyResolvedOpts{}, fmt.Errorf("scene: unsupported brewery type %q (want one of: %s)", opts.Type, strings.Join(BreweryTypes(), ", "))
	}

	styleName, pal, err := brwyResolveStyle(opts.Style)
	if err != nil {
		return brwyResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !brwyIsPosFinite(w) {
		return brwyResolvedOpts{}, fmt.Errorf("scene: brewery width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !brwyIsPosFinite(d) {
		return brwyResolvedOpts{}, fmt.Errorf("scene: brewery depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !brwyIsPosFinite(h) {
		return brwyResolvedOpts{}, fmt.Errorf("scene: brewery height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultBrewerySeed
	}

	return brwyResolvedOpts{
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

// brwyRNG is a deterministic xorshift64* PRNG for brewery prop generation.
type brwyRNG struct {
	state uint64
}

func brwyNewRNG(seed int64) *brwyRNG {
	s := uint64(seed) ^ 0x425257594d415348
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &brwyRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *brwyRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *brwyRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *brwyRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// brwyMeshBuilder accumulates geometry for one PBR material slot.
type brwyMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type brwyBuilderSet struct {
	copper brwyMeshBuilder
	steel  brwyMeshBuilder
	oak    brwyMeshBuilder
	iron   brwyMeshBuilder
	brick  brwyMeshBuilder
	slate  brwyMeshBuilder
	brass  brwyMeshBuilder
	amber  brwyMeshBuilder
	foam   brwyMeshBuilder
	burlap brwyMeshBuilder
	glass  brwyMeshBuilder
	bulb   brwyMeshBuilder
}

func (bs *brwyBuilderSet) AllBuilders() []*brwyMeshBuilder {
	return []*brwyMeshBuilder{
		&bs.copper,
		&bs.steel,
		&bs.oak,
		&bs.iron,
		&bs.brick,
		&bs.slate,
		&bs.brass,
		&bs.amber,
		&bs.foam,
		&bs.burlap,
		&bs.glass,
		&bs.bulb,
	}
}

func brwyClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func brwyVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func brwyVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func brwyVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func brwyVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func brwyVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func brwyVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func brwyVecNorm(a [3]float64) [3]float64 {
	l := brwyVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func brwyToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func brwyRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func brwyPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *brwyMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := brwyVecSub(c, a)
	ac := brwyVecSub(d, a)
	cr := brwyVecCross(ab, ac)
	if brwyVecLen(cr) < 1e-12 {
		return
	}
	n := brwyVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := brwyToVec3(n)
	b.Pos = append(b.Pos, brwyToVec3(a), brwyToVec3(c), brwyToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		brwyPlanarUV(a, n, uvScale),
		brwyPlanarUV(c, n, uvScale),
		brwyPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *brwyMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := brwyVecSub(c, a)
	ad := brwyVecSub(e, a)
	cr := brwyVecCross(ab, ad)
	if brwyVecLen(cr) < 1e-12 {
		cr = brwyVecCross(brwyVecSub(d, c), brwyVecSub(e, c))
		if brwyVecLen(cr) < 1e-12 {
			return
		}
	}
	n := brwyVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := brwyToVec3(n)
	b.Pos = append(b.Pos, brwyToVec3(a), brwyToVec3(c), brwyToVec3(d), brwyToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		brwyPlanarUV(a, n, uvScale),
		brwyPlanarUV(c, n, uvScale),
		brwyPlanarUV(d, n, uvScale),
		brwyPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *brwyMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *brwyMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return brwyVecAdd(center, brwyRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *brwyMeshBuilder) AddBeamBetween(a, c [3]float64, w, h float64) {
	dir := brwyVecSub(c, a)
	length := brwyVecLen(dir)
	if length < 1e-6 {
		return
	}
	fwd := brwyVecScale(dir, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(brwyVecDot(fwd, up)) > 0.96 {
		up = [3]float64{1, 0, 0}
	}
	right := brwyVecNorm(brwyVecCross(fwd, up))
	orthoUp := brwyVecNorm(brwyVecCross(right, fwd))

	hw, hh := w*0.5, h*0.5
	pt := func(base [3]float64, sx, sy float64) [3]float64 {
		return brwyVecAdd(base, brwyVecAdd(brwyVecScale(right, sx), brwyVecScale(orthoUp, sy)))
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

func (b *brwyMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

		n0 := brwyVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := brwyVecNorm([3]float64{c1 * nr, ny, s1 * nr})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		v0 := float32(0)
		v1 := float32(height)

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, brwyToVec3(p00), brwyToVec3(p01), brwyToVec3(p11), brwyToVec3(p10))
			b.Nrm = append(b.Nrm, brwyToVec3(n0), brwyToVec3(n0), brwyToVec3(n1), brwyToVec3(n1))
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

func (b *brwyMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	dir := brwyVecSub(c, a)
	length := brwyVecLen(dir)
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := brwyVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(brwyVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := brwyVecNorm(brwyVecCross(ref, axis))
	vAxis := brwyVecNorm(brwyVecCross(axis, uAxis))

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
		return brwyVecAdd(base, brwyVecAdd(brwyVecScale(uAxis, r*ca), brwyVecScale(vAxis, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := brwyVecAdd(brwyVecScale(uAxis, ca*nr), brwyVecScale(vAxis, sa*nr))
		return brwyVecNorm(brwyVecAdd(radial, brwyVecScale(axis, na)))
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
			b.Pos = append(b.Pos, brwyToVec3(p00), brwyToVec3(p10), brwyToVec3(p11), brwyToVec3(p01))
			b.Nrm = append(b.Nrm, brwyToVec3(n0), brwyToVec3(n1), brwyToVec3(n1), brwyToVec3(n0))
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

func (b *brwyMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return brwyVecNorm([3]float64{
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
				b.Pos = append(b.Pos, brwyToVec3(p00), brwyToVec3(p01), brwyToVec3(p11), brwyToVec3(p10))
				b.Nrm = append(b.Nrm,
					brwyToVec3(nrm(phi0, th0)),
					brwyToVec3(nrm(phi0, th1)),
					brwyToVec3(nrm(phi1, th1)),
					brwyToVec3(nrm(phi1, th0)),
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

func (b *brwyMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := brwyVecAdd(center, brwyRotEuler(lp, rx, ry, rz))
		n := brwyVecNorm(brwyRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, brwyToVec3(p00), brwyToVec3(p01), brwyToVec3(p11), brwyToVec3(p10))
			b.Nrm = append(b.Nrm, brwyToVec3(n00), brwyToVec3(n01), brwyToVec3(n11), brwyToVec3(n10))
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

// addLathe sweeps a 2D (radius, y) profile around the Y axis at (cx, yBase, cz).
func (b *brwyMeshBuilder) AddLathe(cx, yBase, cz float64, profile [][2]float64, segs int, capBot, capTop bool) {
	if len(profile) < 2 || segs < 4 {
		return
	}
	for s := 0; s < len(profile)-1; s++ {
		r0, y0 := profile[s][0], yBase+profile[s][1]
		r1, y1 := profile[s+1][0], yBase+profile[s+1][1]
		dy := y1 - y0
		dr := r0 - r1
		segLen := math.Sqrt(dy*dy + dr*dr)
		if segLen < 1e-7 {
			continue
		}
		ny := dr / segLen
		nr := dy / segLen
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p00 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
			p10 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
			p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
			p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}

			n0 := brwyVecNorm([3]float64{c0 * nr, ny, s0 * nr})
			n1 := brwyVecNorm([3]float64{c1 * nr, ny, s1 * nr})
			u0 := float32(float64(i) / float64(segs))
			u1 := float32(float64(i+1) / float64(segs))
			v0 := float32(profile[s][1])
			v1 := float32(profile[s+1][1])

			if r0 > 1e-6 && r1 > 1e-6 {
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos, brwyToVec3(p00), brwyToVec3(p01), brwyToVec3(p11), brwyToVec3(p10))
				b.Nrm = append(b.Nrm, brwyToVec3(n0), brwyToVec3(n0), brwyToVec3(n1), brwyToVec3(n1))
				b.Uv = append(b.Uv,
					math3d.Vec2{X: u0, Y: v0},
					math3d.Vec2{X: u0, Y: v1},
					math3d.Vec2{X: u1, Y: v1},
					math3d.Vec2{X: u1, Y: v0},
				)
				b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
			} else if r0 > 1e-6 {
				b.AddTri(p00, p01, p10, 1.0)
			} else if r1 > 1e-6 {
				b.AddTri(p00, p01, p11, 1.0)
			}
		}
	}
	if capBot && profile[0][0] > 1e-6 {
		r0, y0 := profile[0][0], yBase+profile[0][1]
		center := [3]float64{cx, y0, cz}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + r0*math.Cos(a0), y0, cz + r0*math.Sin(a0)}
			p1 := [3]float64{cx + r0*math.Cos(a1), y0, cz + r0*math.Sin(a1)}
			b.AddTri(center, p0, p1, 1.0)
		}
	}
	last := profile[len(profile)-1]
	if capTop && last[0] > 1e-6 {
		r1, y1 := last[0], yBase+last[1]
		center := [3]float64{cx, y1, cz}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + r1*math.Cos(a0), y1, cz + r1*math.Sin(a0)}
			p1 := [3]float64{cx + r1*math.Cos(a1), y1, cz + r1*math.Sin(a1)}
			b.AddTri(center, p1, p0, 1.0)
		}
	}
}

// AddHoop adds a closed band around the Y axis, such as a barrel hoop or a bottle label.
func (b *brwyMeshBuilder) AddHoop(cx, y0, cz, rIn, rOut, height float64, segs int) {
	b.AddLathe(cx, y0, cz, [][2]float64{{rIn, 0}, {rOut, 0}, {rOut, height}, {rIn, height}, {rIn, 0}}, segs, false, false)
}

func (b *brwyMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := brwyVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = brwyToVec3(n)
		}
	}
}

func (b *brwyMeshBuilder) InternalAppendFrom(src *brwyMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := brwyVecAdd(offset, brwyRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := brwyVecNorm(brwyRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, brwyToVec3(pr))
		b.Nrm = append(b.Nrm, brwyToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func brwyAppendSet(dst, src *brwyBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func brwySetBoundsY(bs *brwyBuilderSet) (float64, float64) {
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

// -----------------------------------------------------------------------------
// Shared craft brewery sub-prop helpers (Edison bulb, bottles, glasses, barrels,
// kegs, valves, pressure gauges, burlap sacks)
// -----------------------------------------------------------------------------

// brwyAddEdisonPendant builds a caged warm emissive Edison filament pendant bulb
// hanging down from (x, yTop, z) by cordLen.
func brwyAddEdisonPendant(bs *brwyBuilderSet, x, yTop, z, cordLen float64) {
	bs.iron.AddCylinder(x, yTop-0.02, z, 0.048, 0.048, 0.02, 12, true, true)
	bs.iron.AddCylinderBetween([3]float64{x, yTop - 0.02, z}, [3]float64{x, yTop - cordLen, z}, 0.006, 0.006, 8, true, true)
	sockY := yTop - cordLen
	// Brass socket collar and iron wire guard dome.
	bs.brass.AddCylinder(x, sockY-0.055, z, 0.026, 0.022, 0.055, 12, true, true)
	bs.iron.AddCylinder(x, sockY-0.075, z, 0.095, 0.032, 0.042, 14, false, true)
	bs.iron.AddLathe(x, sockY-0.075, z, [][2]float64{{0.020, 0.038}, {0.090, 0}, {0.095, 0}}, 14, false, false)
	// Translucent clear glass teardrop bulb & glowing emissive inner filament.
	bs.glass.AddSphere([3]float64{x, sockY - 0.115, z}, 0.046, 0.062, 0.046, 8, 12)
	bs.bulb.AddCylinder(x, sockY-0.145, z, 0.014, 0.010, 0.068, 10, true, true)
	bs.bulb.AddSphere([3]float64{x, sockY - 0.115, z}, 0.022, 0.030, 0.022, 6, 10)
	// Industrial wire cage ring around bulb.
	bs.iron.AddTorus([3]float64{x, sockY - 0.125, z}, 0.062, 0.004, 14, 5, 0, 0, 0)
}

// brwyAddBeerBottle builds a translucent amber craft beer bottle with paper
// front label and brass crown cap resting on y.
func brwyAddBeerBottle(bs *brwyBuilderSet, x, y, z, r, h float64) {
	bs.amber.AddLathe(x, y, z, [][2]float64{
		{r * 0.94, 0},
		{r, h * 0.04},
		{r, h * 0.56},
		{r * 0.42, h * 0.74},
		{r * 0.36, h * 0.94},
		{r * 0.44, h * 0.98},
	}, 12, true, true)
	// Brass crown cap.
	bs.brass.AddCylinder(x, y+h*0.97, z, r*0.44, r*0.42, h*0.045, 12, true, true)
	// Cream paper craft label band.
	bs.foam.AddHoop(x, y+h*0.18, z, r*0.98, r*1.02, h*0.30, 12)
}

// brwyAddPintGlass builds a tapered pint glass filled with amber craft ale and
// a creamy foam head resting on y.
func brwyAddPintGlass(bs *brwyBuilderSet, x, y, z, r, h float64) {
	// Outer clear glass rim & base.
	bs.glass.AddCylinder(x, y, z, r*0.74, r, h, 14, true, false)
	// Inner translucent amber beer liquid.
	bs.amber.AddCylinder(x, y+0.012, z, r*0.68, r*0.88, h*0.76, 14, true, true)
	// Thick creamy beer foam collar on top.
	bs.foam.AddCylinder(x, y+0.012+h*0.75, z, r*0.88, r*0.94, h*0.21, 14, true, true)
	bs.foam.AddSphere([3]float64{x, y + 0.012 + h*0.96, z}, r*0.92, h*0.07, r*0.92, 6, 12)
}

// brwyAddOakBarrel builds a horizontal or vertical toasted oak aging barrel with
// bulged staves, riveted black-iron hoops, and a brass bung/spigot.
// If horizontal is true, the barrel axis aligns with Z centered at (cx, cy, cz).
func brwyAddOakBarrel(bs *brwyBuilderSet, cx, cy, cz, radius, length float64, horizontal bool) {
	var tmp brwyBuilderSet
	halfL := length * 0.5
	// Bulged stave lathe profile centered along Y from -halfL to +halfL.
	profile := [][2]float64{
		{radius * 0.80, -halfL},
		{radius * 0.93, -halfL * 0.56},
		{radius * 1.00, 0},
		{radius * 0.93, halfL * 0.56},
		{radius * 0.80, halfL},
	}
	tmp.oak.AddLathe(0, 0, 0, profile, 18, true, true)
	// Recessed barrel head chimes.
	tmp.oak.AddTorus([3]float64{0, -halfL + 0.018, 0}, radius*0.78, 0.016, 18, 6, 0, 0, 0)
	tmp.oak.AddTorus([3]float64{0, halfL - 0.018, 0}, radius*0.78, 0.016, 18, 6, 0, 0, 0)

	// 6 riveted black-iron hoops wrapping the oak staves.
	hoops := [][2]float64{
		{-halfL * 0.88, radius * 0.84},
		{-halfL * 0.52, radius * 0.94},
		{-halfL * 0.16, radius * 0.995},
		{halfL * 0.16, radius * 0.995},
		{halfL * 0.52, radius * 0.94},
		{halfL * 0.88, radius * 0.84},
	}
	for _, hp := range hoops {
		tmp.iron.AddHoop(0, hp[0]-0.016, 0, hp[1]-0.012, hp[1]+0.008, 0.032, 18)
	}
	// Brass tasting spigot on front head and cork bung on bilge.
	tmp.brass.AddCylinder(0, halfL, 0, 0.018, 0.014, 0.075, 10, true, true)
	tmp.brass.AddCylinderBetween([3]float64{0, halfL + 0.055, 0}, [3]float64{0, halfL + 0.055, -0.045}, 0.010, 0.008, 8, true, true)
	tmp.burlap.AddCylinderBetween([3]float64{0, 0, radius * 0.97}, [3]float64{0, 0, radius * 1.03}, 0.022, 0.020, 10, true, true)

	if horizontal {
		brwyAppendSet(bs, &tmp, [3]float64{cx, cy, cz}, math.Pi*0.5, 0, 0, 1.0)
	} else {
		brwyAppendSet(bs, &tmp, [3]float64{cx, cy + halfL, cz}, 0, 0, 0, 1.0)
	}
}

// brwyAddSteelKeg builds a brushed stainless steel half-barrel beer keg resting
// on y with top/bottom chimes, rolling ribs, and recessed Sankey valve spear.
func brwyAddSteelKeg(bs *brwyBuilderSet, cx, y, cz, r, h float64) {
	bs.steel.AddLathe(cx, y, cz, [][2]float64{
		{r * 0.96, 0},
		{r * 0.98, h * 0.08},
		{r, h * 0.14},
		{r, h * 0.86},
		{r * 0.98, h * 0.92},
		{r * 0.96, h},
	}, 18, true, true)
	// Rolling hoops & top/bottom protective chime rings.
	for _, frac := range []float64{0.03, 0.34, 0.66, 0.97} {
		bs.steel.AddTorus([3]float64{cx, y + h*frac, cz}, r*0.99, 0.016, 18, 6, 0, 0, 0)
	}
	// Recessed Sankey brass coupling spear on top head.
	bs.iron.AddCylinder(cx, y+h-0.02, cz, r*0.24, r*0.24, 0.025, 12, true, true)
	bs.brass.AddCylinder(cx, y+h, cz, r*0.14, r*0.12, 0.035, 12, true, true)
	// Side brewery batch sticker.
	bs.foam.AddBox(cx-r*0.36, y+h*0.42, cz+r*0.98, cx+r*0.36, y+h*0.58, cz+r*1.015)
}

// brwyAddGauge builds a brass-bezel dial pressure/temperature gauge facing +Z.
func brwyAddGauge(bs *brwyBuilderSet, center [3]float64, radius float64) {
	bs.brass.AddCylinderBetween(
		[3]float64{center[0], center[1], center[2] - 0.024},
		[3]float64{center[0], center[1], center[2] + 0.018},
		radius, radius, 14, true, true,
	)
	bs.foam.AddCylinderBetween(
		[3]float64{center[0], center[1], center[2] + 0.016},
		[3]float64{center[0], center[1], center[2] + 0.022},
		radius*0.84, radius*0.84, 14, false, true,
	)
	bs.iron.AddBeamBetween(
		[3]float64{center[0], center[1], center[2] + 0.025},
		[3]float64{center[0] + radius*0.55, center[1] + radius*0.45, center[2] + 0.025},
		0.008, 0.005,
	)
	bs.glass.AddCylinderBetween(
		[3]float64{center[0], center[1], center[2] + 0.023},
		[3]float64{center[0], center[1], center[2] + 0.028},
		radius*0.88, radius*0.88, 14, false, true,
	)
}

// brwyAddBurlapSack builds a plump tied burlap malt sack resting on y.
func brwyAddBurlapSack(bs *brwyBuilderSet, cx, y, cz, rx, h, rz, yaw float64) {
	var tmp brwyBuilderSet
	tmp.burlap.AddSphere([3]float64{0, h * 0.44, 0}, rx, h*0.46, rz, 8, 14)
	// Flared tied top ears & twine collar.
	tmp.burlap.AddCylinder(0, h*0.82, 0, rx*0.30, rx*0.48, h*0.18, 12, false, true)
	tmp.iron.AddTorus([3]float64{0, h * 0.83, 0}, rx*0.32, 0.012, 12, 5, 0, 0, 0)
	// Stenciled malt batch patch on front face.
	tmp.foam.AddBox(-rx*0.44, h*0.32, rz*0.92, rx*0.44, h*0.58, rz*0.99)
	brwyAppendSet(bs, &tmp, [3]float64{cx, y, cz}, 0, yaw, 0, 1.0)
}

// -----------------------------------------------------------------------------
// 1. mash-tun: Hammered copper brewhouse mash/lauter kettle with steam hood
// -----------------------------------------------------------------------------

func brwyBuildMashTun(bs *brwyBuilderSet, w, d, h float64, rng *brwyRNG) {
	r := min(w, d) * 0.42
	legH := h * 0.16
	bodyH := h * 0.38
	domeH := h * 0.22
	stackH := h - legH - bodyH - domeH

	// Flanged brick & slate plinth pad under kettle.
	bs.slate.AddCylinder(0, 0, 0, r*1.12, r*1.10, 0.06, 24, true, true)

	// 4 heavy steel flanged support legs with cross-braces.
	for i := range 4 {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		lx := math.Cos(ang) * r * 0.72
		lz := math.Sin(ang) * r * 0.72
		bs.iron.AddCylinder(lx, 0.06, lz, 0.10, 0.09, 0.04, 12, true, true)
		bs.steel.AddCylinder(lx, 0.10, lz, 0.062, 0.068, legH-0.02, 12, true, true)
		bs.brass.AddTorus([3]float64{lx, 0.10 + (legH-0.04)*0.5, lz}, 0.072, 0.012, 12, 5, 0, 0, 0)
	}
	// Lower bottom drain pipe & butterfly discharge valve.
	bs.steel.AddCylinder(0, 0.16, 0, 0.075, 0.11, legH-0.10, 14, true, true)
	bs.steel.AddCylinderBetween([3]float64{0, 0.24, 0}, [3]float64{0, 0.24, r * 1.02}, 0.055, 0.055, 12, true, true)
	bs.brass.AddTorus([3]float64{0, 0.24, r * 0.84}, 0.082, 0.016, 12, 5, math.Pi*0.5, 0, 0)

	// Main hammered copper cylindrical vessel body with riveted brass belly bands.
	bs.copper.AddLathe(0, legH, 0, [][2]float64{
		{r * 0.76, 0},
		{r * 0.96, 0.08},
		{r, 0.16},
		{r, bodyH},
		{r * 0.96, bodyH + domeH*0.24},
		{r * 0.78, bodyH + domeH*0.58},
		{r * 0.44, bodyH + domeH*0.86},
		{r * 0.26, bodyH + domeH},
	}, 28, true, false)

	// Ornamental brass seam hoops around kettle waist & dome base.
	for _, yBand := range []float64{legH + 0.18, legH + bodyH*0.52, legH + bodyH} {
		bs.brass.AddTorus([3]float64{0, yBand, 0}, r*1.01, 0.022, 28, 6, 0, 0, 0)
	}

	// Tall copper vapor chimney stack with flared cap flange.
	stackBase := legH + bodyH + domeH
	bs.copper.AddCylinder(0, stackBase, 0, r*0.26, r*0.22, stackH-0.08, 20, false, true)
	bs.brass.AddTorus([3]float64{0, stackBase + 0.02, 0}, r*0.27, 0.020, 20, 6, 0, 0, 0)
	bs.copper.AddCylinder(0, h-0.08, 0, r*0.30, r*0.26, 0.08, 20, true, true)

	// Hinged copper & brass arched manway hatch on front upper shoulder.
	hatchY := legH + bodyH + domeH*0.22
	hatchZ := r * 0.92
	bs.brass.AddOrientedBox([3]float64{0, hatchY, hatchZ}, [3]float64{0.50, 0.38, 0.08}, -0.34, 0, 0)
	bs.copper.AddOrientedBox([3]float64{0, hatchY + 0.01, hatchZ + 0.03}, [3]float64{0.42, 0.30, 0.05}, -0.34, 0, 0)
	bs.brass.AddTorus([3]float64{0, hatchY + 0.02, hatchZ + 0.09}, 0.075, 0.014, 14, 5, math.Pi*0.5-0.34, 0, 0)

	// External translucent amber wort sight glass tube on right flank.
	sgX := r * 1.07
	bs.brass.AddCylinderBetween([3]float64{r * 0.94, legH + 0.24, 0}, [3]float64{sgX, legH + 0.24, 0}, 0.028, 0.028, 10, true, true)
	bs.brass.AddCylinderBetween([3]float64{r * 0.94, legH + bodyH - 0.14, 0}, [3]float64{sgX, legH + bodyH - 0.14, 0}, 0.028, 0.028, 10, true, true)
	bs.glass.AddCylinder(sgX, legH+0.24, 0, 0.034, 0.034, bodyH-0.38, 12, true, true)
	wortFill := rng.RangeF(0.55, 0.78)
	bs.amber.AddCylinder(sgX, legH+0.25, 0, 0.024, 0.024, (bodyH-0.40)*wortFill, 12, true, true)

	// Stainless steel sparge supply pipe manifold on left flank with pressure gauge.
	spX := -r * 1.08
	bs.steel.AddCylinder(spX, 0.06, 0.10, 0.042, 0.042, legH+bodyH+0.12, 12, true, true)
	bs.steel.AddCylinderBetween([3]float64{spX, legH + bodyH + 0.12, 0.10}, [3]float64{-r * 0.80, legH + bodyH + 0.12, 0.10}, 0.042, 0.042, 12, true, true)
	bs.brass.AddTorus([3]float64{spX, legH + bodyH*0.48, 0.10}, 0.088, 0.016, 12, 5, 0, 0, math.Pi*0.5)
	brwyAddGauge(bs, [3]float64{spX, legH + bodyH*0.76, 0.15}, 0.095)

	// Side conduit arm holding a warm glowing Edison brewhouse inspection lamp.
	armY := legH + bodyH + 0.36
	bs.iron.AddCylinderBetween([3]float64{r * 0.78, armY, 0.20}, [3]float64{r * 1.18, armY, 0.20}, 0.016, 0.016, 8, true, true)
	brwyAddEdisonPendant(bs, r*1.16, armY, 0.20, 0.16)
}

// -----------------------------------------------------------------------------
// 2. fermenter-tank: Tall conical stainless steel unitank fermenter
// -----------------------------------------------------------------------------

func brwyBuildFermenterTank(bs *brwyBuilderSet, w, d, h float64, rng *brwyRNG) {
	r := min(w, d) * 0.40
	coneBase := h * 0.12
	coneTop := h * 0.34
	cylTop := h * 0.84
	domeTop := h * 0.94

	// 4 braced tubular stainless steel legs with foot pads & perimeter tie rods.
	legR := r * 0.88
	for i := range 4 {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		lx := math.Cos(ang) * legR
		lz := math.Sin(ang) * legR
		bs.iron.AddCylinder(lx, 0, lz, 0.095, 0.088, 0.035, 12, true, true)
		bs.steel.AddCylinder(lx, 0.035, lz, 0.052, 0.052, coneTop+0.12, 12, true, true)
		// Horizontal tie brace to next leg.
		ang2 := ang + math.Pi*0.5
		lx2, lz2 := math.Cos(ang2)*legR, math.Sin(ang2)*legR
		bs.steel.AddCylinderBetween([3]float64{lx, 0.36, lz}, [3]float64{lx2, 0.36, lz2}, 0.024, 0.024, 10, true, true)
	}

	// Main conical-bottom unitank vessel with dished top head.
	bs.steel.AddLathe(0, 0, 0, [][2]float64{
		{0.055, coneBase},
		{r * 0.48, coneBase + (coneTop-coneBase)*0.45},
		{r, coneTop},
		{r, cylTop},
		{r * 0.90, cylTop + (domeTop-cylTop)*0.42},
		{r * 0.56, cylTop + (domeTop-cylTop)*0.82},
		{0.11, domeTop},
	}, 28, true, true)

	// Dimpled glycol cooling jacket seam bands around the cylindrical body.
	for _, frac := range []float64{0.42, 0.58, 0.74} {
		bs.copper.AddTorus([3]float64{0, h * frac, 0}, r*1.008, 0.016, 28, 6, 0, 0, 0)
	}

	// Bottom yeast dump elbow & rotating racking arm valve.
	bs.steel.AddCylinder(0, 0.14, 0, 0.042, 0.048, coneBase-0.12, 12, true, true)
	bs.steel.AddCylinderBetween([3]float64{0, 0.18, 0}, [3]float64{0, 0.18, r * 0.96}, 0.038, 0.038, 10, true, true)
	bs.brass.AddCylinder(0, 0.18, r*0.92, 0.048, 0.048, 0.09, 10, true, true)
	bs.steel.AddCylinderBetween([3]float64{0.18, coneBase + 0.32, 0.24}, [3]float64{0.18, coneBase + 0.32, r * 0.92}, 0.030, 0.030, 10, true, true)
	bs.brass.AddTorus([3]float64{0.18, coneBase + 0.32, r * 0.92}, 0.058, 0.012, 12, 5, math.Pi*0.5, 0, 0)

	// Front elliptical shadowless manway hatch with swing-bolt handwheel.
	mwY := coneTop + (cylTop-coneTop)*0.30
	bs.steel.AddCylinderBetween([3]float64{0, mwY, r * 0.92}, [3]float64{0, mwY, r * 1.08}, 0.22, 0.20, 16, true, true)
	bs.iron.AddTorus([3]float64{0, mwY, r * 1.07}, 0.21, 0.016, 16, 6, math.Pi*0.5, 0, 0)
	bs.brass.AddTorus([3]float64{0, mwY, r * 1.14}, 0.080, 0.014, 14, 5, math.Pi*0.5, 0, 0)

	// Side CIP / CO2 blow-off pipe running from top dome down to pressure gauge.
	cipX := r * 1.14
	bs.steel.AddCylinder(0, domeTop, 0, 0.085, 0.085, h-domeTop-0.08, 14, true, true)
	bs.steel.AddCylinderBetween([3]float64{0, h - 0.12, 0}, [3]float64{cipX, h - 0.12, 0}, 0.036, 0.036, 10, true, true)
	bs.steel.AddCylinder(cipX, 0.56, 0, 0.034, 0.034, h-0.68, 10, true, true)
	brwyAddGauge(bs, [3]float64{cipX, coneTop + 0.44, 0.06}, 0.088)

	// Amber fermentation sample sight glass & digital/warm status beacon on left side.
	bs.glass.AddCylinder(-r*1.04, coneTop+0.28, 0.08, 0.026, 0.026, 0.46, 10, true, true)
	fill := rng.RangeF(0.60, 0.85)
	bs.amber.AddCylinder(-r*1.04, coneTop+0.30, 0.08, 0.018, 0.018, 0.42*fill, 10, true, true)
	// Warm caged work lamp bracket near top shoulder.
	bs.iron.AddCylinderBetween([3]float64{-r * 0.88, cylTop - 0.05, 0.12}, [3]float64{-r * 1.24, cylTop - 0.05, 0.12}, 0.016, 0.016, 8, true, true)
	brwyAddEdisonPendant(bs, -r*1.22, cylTop-0.05, 0.12, 0.18)
}

// -----------------------------------------------------------------------------
// 3. taproom-bar: Brick & oak taproom bar with dark slate top & 6-tap draft tower
// -----------------------------------------------------------------------------

func brwyBuildTaproomBar(bs *brwyBuilderSet, w, d, h float64, rng *brwyRNG) {
	hw, hd := w*0.5, d*0.5
	barH := 1.06
	slabThick := 0.065

	// Heavy oak plinth & recessed brass foot rail along customer front (+Z).
	bs.oak.AddBox(-hw+0.04, 0, -hd+0.08, hw-0.04, 0.10, hd-0.14)
	footY := 0.17
	footZ := hd - 0.04
	bs.brass.AddCylinderBetween([3]float64{-hw + 0.10, footY, footZ}, [3]float64{hw - 0.10, footY, footZ}, 0.024, 0.024, 12, true, true)
	for i := range 5 {
		bx := -hw + 0.22 + float64(i)*((w-0.44)/4.0)
		bs.brass.AddCylinderBetween([3]float64{bx, 0, footZ}, [3]float64{bx, footY, footZ}, 0.016, 0.016, 8, true, true)
		bs.brass.AddCylinderBetween([3]float64{bx, footY, hd - 0.18}, [3]float64{bx, footY, footZ}, 0.016, 0.016, 8, true, true)
	}

	// Masonry red brick bar front facade framed by toasted oak pilasters.
	bs.brick.AddBox(-hw+0.08, 0.10, -hd+0.12, hw-0.08, barH-slabThick, hd-0.18)
	for i := range 4 {
		px := -hw + 0.12 + float64(i)*((w-0.24)/3.0)
		bs.oak.AddBox(px-0.06, 0.08, hd-0.20, px+0.06, barH-slabThick, hd-0.14)
	}
	// Recessed bartender work shelves on back (-Z).
	bs.oak.AddBox(-hw+0.12, 0.46, -hd+0.04, hw-0.12, 0.50, -hd+0.24)

	// Thick overhanging dark slate taproom counter slab.
	bs.slate.AddBox(-hw, barH-slabThick, -hd, hw, barH, hd-0.04)

	// Central hammered copper & brass 6-tap T-bridge draft tower with stainless drip tray.
	bs.steel.AddBox(-0.62, barH, -0.02, 0.62, barH+0.025, 0.24)
	for _, px := range []float64{-0.42, 0.42} {
		bs.copper.AddCylinder(px, barH, -0.14, 0.065, 0.058, 0.44, 14, true, true)
		bs.brass.AddTorus([3]float64{px, barH + 0.02, -0.14}, 0.072, 0.014, 14, 5, 0, 0, 0)
	}
	bs.copper.AddCylinderBetween([3]float64{-0.54, barH + 0.42, -0.14}, [3]float64{0.54, barH + 0.42, -0.14}, 0.064, 0.064, 16, true, true)
	bs.brass.AddSphere([3]float64{-0.54, barH + 0.42, -0.14}, 0.066, 0.066, 0.066, 8, 12)
	bs.brass.AddSphere([3]float64{0.54, barH + 0.42, -0.14}, 0.066, 0.066, 0.066, 8, 12)

	// 6 brass draft faucets with turned toasted oak tap handles.
	for i := range 6 {
		tx := -0.40 + float64(i)*0.16
		bs.brass.AddCylinderBetween([3]float64{tx, barH + 0.42, -0.08}, [3]float64{tx, barH + 0.42, 0.05}, 0.018, 0.015, 10, true, true)
		bs.brass.AddCylinder(tx, barH+0.34, 0.04, 0.011, 0.014, 0.08, 10, true, true)
		// Turned oak handle rising above faucet.
		handleH := 0.19 + rng.RangeF(-0.015, 0.025)
		bs.oak.AddCylinder(tx, barH+0.44, 0.02, 0.012, 0.024, handleH, 10, true, true)
		bs.brass.AddSphere([3]float64{tx, barH + 0.44 + handleH, 0.02}, 0.020, 0.020, 0.020, 6, 10)
	}

	// Craft beer tasting flight paddle & freshly poured amber pints on counter.
	bs.oak.AddBox(-1.26, barH, 0.08, -0.78, barH+0.022, 0.24)
	for i := range 4 {
		brwyAddPintGlass(bs, -1.20+float64(i)*0.12, barH+0.022, 0.16, 0.032, 0.12)
	}
	brwyAddPintGlass(bs, 0.92, barH, 0.14, 0.045, 0.17)
	brwyAddPintGlass(bs, 1.12, barH, 0.18, 0.045, 0.17)
	brwyAddBeerBottle(bs, 1.32, barH, -0.16, 0.036, 0.24)
	brwyAddBeerBottle(bs, 1.42, barH, -0.22, 0.036, 0.24)

	// Overhead black-iron pipe gantry frame with 3 hanging warm emissive Edison pendants.
	gantryY := h - 0.08
	for _, sx := range []float64{-hw + 0.14, hw - 0.14} {
		bs.iron.AddCylinder(sx, barH, -0.20, 0.026, 0.026, gantryY-barH, 10, true, true)
		bs.brass.AddTorus([3]float64{sx, barH + 0.02, -0.20}, 0.036, 0.010, 10, 5, 0, 0, 0)
	}
	bs.iron.AddBox(-hw+0.10, gantryY-0.04, -0.32, hw-0.10, gantryY+0.02, 0.14)
	bs.oak.AddBox(-hw+0.14, gantryY+0.02, -0.28, hw-0.14, gantryY+0.06, 0.10)
	for _, lx := range []float64{-hw * 0.56, 0, hw * 0.56} {
		brwyAddEdisonPendant(bs, lx, gantryY-0.04, 0.02, 0.34+rng.RangeF(-0.02, 0.02))
	}
}

// -----------------------------------------------------------------------------
// 4. oak-barrel-rack: Heavy timber & iron cradle rack holding 6 toasted oak barrels
// -----------------------------------------------------------------------------

func brwyBuildOakBarrelRack(bs *brwyBuilderSet, w, d, h float64, rng *brwyRNG) {
	hw, hd := w*0.5, d*0.5
	topBeamY := h - 0.10

	// 4 vertical black-iron I-posts & heavy oak crossbars.
	for _, px := range []float64{-hw + 0.06, -hw * 0.33, hw * 0.33, hw - 0.06} {
		for _, pz := range []float64{-hd + 0.10, hd - 0.10} {
			bs.iron.AddBox(px-0.038, 0, pz-0.038, px+0.038, topBeamY, pz+0.038)
		}
		// Side tie struts at floor, mid-tier, and top.
		for _, ty := range []float64{0.10, 0.94, topBeamY - 0.06} {
			bs.iron.AddBox(px-0.032, ty-0.03, -hd+0.10, px+0.032, ty+0.03, hd-0.10)
		}
	}
	// Longitudinal steel cradle rails for 2 tiers of horizontal barrels.
	tierYs := []float64{0.12, 0.96}
	for _, ty := range tierYs {
		bs.iron.AddBox(-hw+0.04, ty, -hd+0.20, hw-0.04, ty+0.055, -hd+0.28)
		bs.iron.AddBox(-hw+0.04, ty, hd-0.28, hw-0.04, ty+0.055, hd-0.20)
	}
	// Top toasted oak canopy beam.
	bs.oak.AddBox(-hw, topBeamY, -hd+0.06, hw, h, hd-0.06)

	// 6 horizontal toasted oak aging barrels (3 columns x 2 tiers) with chalk batch plaques.
	barrelR := 0.31
	barrelL := d * 0.86
	colXs := []float64{-hw * 0.64, 0, hw * 0.64}
	for row, ty := range tierYs {
		for col, cx := range colXs {
			jitter := rng.RangeF(-0.015, 0.015)
			cy := ty + 0.055 + barrelR*0.92
			// Timber chock wedges under each barrel.
			bs.oak.AddBox(cx-0.24, ty+0.055, -0.22, cx-0.16, ty+0.12, 0.22)
			bs.oak.AddBox(cx+0.16, ty+0.055, -0.22, cx+0.24, ty+0.12, 0.22)
			brwyAddOakBarrel(bs, cx+jitter, cy, 0, barrelR, barrelL, true)
			// Chalk batch-number plaque hung on the front cradle rail.
			bs.slate.AddBox(cx-0.11, ty-0.06, hd-0.19, cx+0.11, ty+0.05, hd-0.175)
			bs.foam.AddBox(cx-0.07, ty-0.02, hd-0.175, cx+0.07, ty+0.01, hd-0.168)
			_ = row
			_ = col
		}
	}

	// Twin warm emissive Edison cellar lamps suspended from the top timber canopy.
	for _, lx := range []float64{-hw * 0.45, hw * 0.45} {
		brwyAddEdisonPendant(bs, lx, topBeamY, hd-0.18, 0.14)
	}
}

// -----------------------------------------------------------------------------
// 5. keg-pallet: Timber pallet loaded with 4 steel kegs, bottle crate & CO2 tank
// -----------------------------------------------------------------------------

func brwyBuildKegPallet(bs *brwyBuilderSet, w, d, h float64, rng *brwyRNG) {
	hw, hd := w*0.5, d*0.5
	palletH := 0.15

	// Heavy Euro-style slatted toasted oak shipping pallet.
	for _, sz := range []float64{-hd + 0.06, 0, hd - 0.06} {
		bs.oak.AddBox(-hw, 0, sz-0.05, hw, palletH-0.03, sz+0.05)
	}
	slats := 7
	slatW := (w - 0.10) / float64(slats)
	for i := range slats {
		x0 := -hw + 0.05 + float64(i)*slatW
		bs.oak.AddBox(x0+0.01, palletH-0.03, -hd, x0+slatW-0.01, palletH, hd)
	}

	// 4 brushed stainless steel half-barrel kegs arranged on the pallet.
	kegR := 0.21
	kegH := 0.62
	kegCoords := [][2]float64{
		{-0.30, -0.26},
		{0.18, -0.26},
		{-0.30, 0.24},
		{0.18, 0.24},
	}
	for _, kc := range kegCoords {
		brwyAddSteelKeg(bs, kc[0]+rng.RangeF(-0.01, 0.01), palletH, kc[1]+rng.RangeF(-0.01, 0.01), kegR, kegH)
	}

	// Slatted oak craft beer crate stacked atop the front kegs with 6 amber bottles.
	crateY := palletH + kegH
	crateX := -0.06
	crateZ := 0.22
	bs.oak.AddBox(crateX-0.22, crateY, crateZ-0.15, crateX+0.22, crateY+0.02, crateZ+0.15)
	bs.oak.AddBox(crateX-0.22, crateY+0.02, crateZ-0.15, crateX+0.22, crateY+0.16, crateZ-0.13)
	bs.oak.AddBox(crateX-0.22, crateY+0.02, crateZ+0.13, crateX+0.22, crateY+0.16, crateZ+0.15)
	bs.oak.AddBox(crateX-0.22, crateY+0.02, crateZ-0.13, crateX-0.20, crateY+0.16, crateZ+0.13)
	bs.oak.AddBox(crateX+0.20, crateY+0.02, crateZ-0.13, crateX+0.22, crateY+0.16, crateZ+0.13)
	for ix := range 3 {
		for iz := range 2 {
			bx := crateX - 0.12 + float64(ix)*0.12
			bz := crateZ - 0.06 + float64(iz)*0.12
			brwyAddBeerBottle(bs, bx, crateY+0.02, bz, 0.032, 0.22)
		}
	}

	// Pressurized steel CO2 cylinder with brass twin-gauge regulator on right side.
	co2X, co2Z := hw-0.18, 0.04
	bs.iron.AddLathe(co2X, palletH, co2Z, [][2]float64{
		{0.10, 0},
		{0.105, 0.05},
		{0.105, 0.68},
		{0.075, 0.80},
		{0.034, 0.88},
		{0.034, 0.94},
	}, 16, true, true)
	bs.brass.AddCylinder(co2X, palletH+0.94, co2Z, 0.024, 0.024, 0.08, 10, true, true)
	bs.brass.AddTorus([3]float64{co2X, palletH + 1.03, co2Z}, 0.045, 0.010, 12, 5, 0, 0, 0)
	brwyAddGauge(bs, [3]float64{co2X - 0.05, palletH + 0.98, co2Z + 0.05}, 0.042)
	brwyAddGauge(bs, [3]float64{co2X + 0.05, palletH + 0.98, co2Z + 0.05}, 0.042)

	// Corner loading-bay inspection post with warm glowing Edison work lamp.
	postX, postZ := -hw+0.08, -hd+0.08
	bs.iron.AddCylinder(postX, palletH, postZ, 0.022, 0.022, h-palletH-0.06, 10, true, true)
	bs.iron.AddCylinderBetween([3]float64{postX, h - 0.08, postZ}, [3]float64{postX + 0.28, h - 0.08, postZ + 0.14}, 0.016, 0.016, 8, true, true)
	brwyAddEdisonPendant(bs, postX+0.26, h-0.08, postZ+0.14, 0.12)
}

// -----------------------------------------------------------------------------
// 6. bottling-table: Craft stainless & oak bottling line workbench with filler
// -----------------------------------------------------------------------------

func brwyBuildBottlingTable(bs *brwyBuilderSet, w, d, h float64, rng *brwyRNG) {
	hw, hd := w*0.5, d*0.5
	tableH := 0.88
	shelfY := 0.26

	// 4 brushed stainless tubular legs with lower oak crate shelf.
	for _, sx := range []float64{-hw + 0.07, hw - 0.07} {
		for _, sz := range []float64{-hd + 0.07, hd - 0.07} {
			bs.iron.AddCylinder(sx, 0, sz, 0.040, 0.036, 0.025, 10, true, true)
			bs.steel.AddCylinder(sx, 0.025, sz, 0.028, 0.028, tableH-0.06, 10, true, true)
		}
	}
	bs.oak.AddBox(-hw+0.06, shelfY, -hd+0.06, hw-0.06, shelfY+0.035, hd-0.06)
	// Lower shelf storage: 2 wooden 6-pack carriers & extra amber bottles.
	for _, cx := range []float64{-0.52, 0.48} {
		bs.oak.AddBox(cx-0.22, shelfY+0.035, -0.18, cx+0.22, shelfY+0.20, 0.18)
		for i := range 3 {
			brwyAddBeerBottle(bs, cx-0.12+float64(i)*0.12, shelfY+0.055, 0, 0.030, 0.23)
		}
	}

	// Dark slate & stainless-rimmed worktop deck.
	bs.steel.AddBox(-hw, tableH-0.045, -hd, hw, tableH-0.015, hd)
	bs.slate.AddBox(-hw+0.02, tableH-0.015, -hd+0.02, hw-0.02, tableH, hd-0.02)

	// Bottle conveyor guide rails along front half of table.
	for _, rz := range []float64{-0.08, 0.12} {
		bs.steel.AddCylinderBetween([3]float64{-hw + 0.08, tableH + 0.08, rz}, [3]float64{hw - 0.08, tableH + 0.08, rz}, 0.010, 0.010, 8, true, true)
		for _, px := range []float64{-hw + 0.14, 0, hw - 0.14} {
			bs.steel.AddCylinder(px, tableH, rz, 0.009, 0.009, 0.08, 8, true, true)
		}
	}

	// Central 4-head copper & brass counter-pressure bottle filler gantry.
	gantryH := tableH + 0.56
	for _, gx := range []float64{-0.42, 0.42} {
		bs.steel.AddCylinder(gx, tableH, -0.18, 0.026, 0.026, 0.56, 10, true, true)
	}
	bs.copper.AddCylinderBetween([3]float64{-0.48, gantryH, -0.18}, [3]float64{0.48, gantryH, -0.18}, 0.048, 0.048, 14, true, true)
	brwyAddGauge(bs, [3]float64{0, gantryH + 0.09, -0.13}, 0.058)
	// 4 descending brass filler nozzles positioned over bottles.
	for i := range 4 {
		nx := -0.27 + float64(i)*0.18
		bs.brass.AddCylinderBetween([3]float64{nx, gantryH, -0.18}, [3]float64{nx, gantryH, 0.02}, 0.014, 0.014, 8, true, true)
		bs.brass.AddCylinder(nx, tableH+0.24, 0.02, 0.012, 0.016, gantryH-tableH-0.24, 10, true, true)
	}

	// Row of 8 translucent amber craft beer bottles advancing down the conveyor rails.
	for i := range 8 {
		bx := -hw + 0.24 + float64(i)*((w-0.48)/7.0) + rng.RangeF(-0.008, 0.008)
		brwyAddBeerBottle(bs, bx, tableH, 0.02, 0.034, 0.23)
	}

	// Bench-mounted cast-iron crown capper press on right end.
	capX := hw - 0.24
	bs.iron.AddBox(capX-0.09, tableH, -0.26, capX+0.09, tableH+0.03, -0.06)
	bs.steel.AddCylinder(capX, tableH+0.03, -0.22, 0.018, 0.018, 0.42, 10, true, true)
	bs.brass.AddCylinder(capX, tableH+0.24, -0.16, 0.036, 0.028, 0.07, 10, true, true)
	bs.oak.AddBeamBetween([3]float64{capX, tableH + 0.36, -0.20}, [3]float64{capX + 0.14, tableH + 0.50, 0.04}, 0.024, 0.024)

	// Overhead black-iron gooseneck inspection arm with warm glowing Edison lamp.
	bs.iron.AddCylinder(-hw+0.12, tableH, -hd+0.08, 0.020, 0.020, h-tableH-0.06, 10, true, true)
	bs.iron.AddCylinderBetween([3]float64{-hw + 0.12, h - 0.06, -hd + 0.08}, [3]float64{0, h - 0.06, 0.02}, 0.016, 0.016, 8, true, true)
	brwyAddEdisonPendant(bs, 0, h-0.06, 0.02, 0.16)
}

// -----------------------------------------------------------------------------
// 7. grain-hopper: Elevated stainless malt grist hopper, roller mill & burlap sacks
// -----------------------------------------------------------------------------

func brwyBuildGrainHopper(bs *brwyBuilderSet, w, d, h float64, rng *brwyRNG) {
	hw, hd := w*0.5, d*0.5
	frameW := w * 0.62
	frameD := d * 0.62
	hfW, hfD := frameW*0.5, frameD*0.5
	hopperMidY := h * 0.48
	hopperTopY := h * 0.88

	// Heavy black-iron structural angle-iron frame on 4 legs with X-bracing.
	for _, sx := range []float64{-hfW, hfW} {
		for _, sz := range []float64{-hfD, hfD} {
			bs.iron.AddBox(sx-0.038, 0, sz-0.038, sx+0.038, hopperTopY, sz+0.038)
		}
	}
	for _, ty := range []float64{0.24, hopperMidY, hopperTopY - 0.04} {
		bs.iron.AddBox(-hfW, ty-0.025, -hfD, hfW, ty+0.025, -hfD+0.045)
		bs.iron.AddBox(-hfW, ty-0.025, hfD-0.045, hfW, ty+0.025, hfD)
		bs.iron.AddBox(-hfW, ty-0.025, -hfD, -hfW+0.045, ty+0.025, hfD)
		bs.iron.AddBox(hfW-0.045, ty-0.025, -hfD, hfW, ty+0.025, hfD)
	}

	// Conical brushed stainless steel malt grist hopper bin.
	hopR := min(frameW, frameD) * 0.46
	bs.steel.AddLathe(0, 0, 0, [][2]float64{
		{0.12, hopperMidY - 0.10},
		{hopR * 0.68, hopperMidY + 0.16},
		{hopR, hopperMidY + 0.44},
		{hopR, hopperTopY - 0.04},
		{hopR * 1.06, hopperTopY},
		{hopR * 1.02, hopperTopY},
		{hopR * 0.96, hopperTopY - 0.04},
		{hopR * 0.96, hopperMidY + 0.44},
		{hopR * 0.64, hopperMidY + 0.17},
		{0, hopperMidY + 0.17},
	}, 24, true, false)
	// Mounded toasted barley grain bed visible inside top of hopper.
	bs.burlap.AddSphere([3]float64{0, hopperTopY - 0.12, 0}, hopR*0.92, 0.14, hopR*0.92, 6, 16)
	bs.copper.AddTorus([3]float64{0, hopperTopY, 0}, hopR*1.04, 0.020, 24, 6, 0, 0, 0)

	// Roller malt mill housing below the conical outlet with brass flywheel crank.
	millY := hopperMidY - 0.34
	bs.iron.AddBox(-0.22, millY, -0.18, 0.22, hopperMidY-0.08, 0.18)
	bs.brass.AddTorus([3]float64{0.26, millY + 0.12, 0}, 0.14, 0.018, 16, 6, 0, 0, math.Pi*0.5)
	bs.oak.AddCylinderBetween([3]float64{0.26, millY + 0.24, 0}, [3]float64{0.38, millY + 0.24, 0}, 0.016, 0.014, 8, true, true)
	// Angled discharge chute into toasted oak grist catch bin.
	bs.steel.AddOrientedBox([3]float64{0, millY - 0.12, 0.10}, [3]float64{0.22, 0.26, 0.18}, 0.36, 0, 0)
	bs.oak.AddBox(-0.34, 0, -0.16, 0.34, 0.46, 0.38)
	bs.burlap.AddBox(-0.30, 0.38, -0.12, 0.30, 0.47, 0.34)

	// 3 plump burlap malt sacks leaning beside the hopper base.
	brwyAddBurlapSack(bs, -hw+0.26, 0, hd-0.28, 0.20, 0.64, 0.16, rng.RangeF(-0.3, 0.3))
	brwyAddBurlapSack(bs, hw-0.26, 0, hd-0.26, 0.21, 0.68, 0.17, rng.RangeF(-0.3, 0.3))
	brwyAddBurlapSack(bs, hw-0.24, 0, -hd+0.30, 0.19, 0.60, 0.16, rng.RangeF(-0.4, 0.4))

	// Overhead iron light mast with warm emissive Edison mill lamp.
	bs.iron.AddCylinder(-hfW, hopperTopY, hfD, 0.020, 0.020, h-hopperTopY, 8, true, true)
	bs.iron.AddCylinderBetween([3]float64{-hfW, h - 0.02, hfD}, [3]float64{-hfW + 0.36, h - 0.02, hfD + 0.18}, 0.015, 0.015, 8, true, true)
	brwyAddEdisonPendant(bs, -hfW+0.34, h-0.02, hfD+0.18, 0.14)
}

// -----------------------------------------------------------------------------
// 8. craft-brewery: Full assembled craft brewery & taproom diorama
// -----------------------------------------------------------------------------

func brwyBuildCraftBrewery(bs *brwyBuilderSet, w, d, h float64, rng *brwyRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.14

	// Dark slate & red masonry brick brewhouse floor deck with brass drainage grate.
	bs.slate.AddBox(-hw, 0, -hd, hw, floorH, hd)
	bs.steel.AddBox(-hw+0.40, floorH-0.005, -0.18, hw-0.40, floorH+0.008, 0.18)

	// Rear exposed red masonry brick wall with iron industrial cornice beam.
	wallZ := -hd + 0.22
	bs.brick.AddBox(-hw, floorH, -hd, hw, h-0.16, wallZ)
	bs.iron.AddBox(-hw-0.04, h-0.16, -hd-0.02, hw+0.04, h, wallZ+0.14)
	// Industrial iron vertical pilasters along back brick wall.
	for i := range 5 {
		px := -hw + 0.20 + float64(i)*((w-0.40)/4.0)
		bs.iron.AddBox(px-0.07, floorH, wallZ-0.02, px+0.07, h-0.16, wallZ+0.10)
	}

	// 1. Rear-left hero hammered copper mash-tun kettle.
	var mash brwyBuilderSet
	brwyBuildMashTun(&mash, 2.10, 2.10, 3.15, rng)
	brwyAppendSet(bs, &mash, [3]float64{-2.35, floorH, -1.65}, 0, 0.16, 0, 0.96)

	// 2. Rear-center twin tall conical stainless steel fermenter tanks.
	var ferm1 brwyBuilderSet
	brwyBuildFermenterTank(&ferm1, 1.85, 1.85, 3.45, rng)
	brwyAppendSet(bs, &ferm1, [3]float64{0.10, floorH, -1.75}, 0, -0.08, 0, 0.94)

	var ferm2 brwyBuilderSet
	brwyBuildFermenterTank(&ferm2, 1.85, 1.85, 3.45, rng)
	brwyAppendSet(bs, &ferm2, [3]float64{2.10, floorH, -1.75}, 0, -0.22, 0, 0.94)

	// Overhead copper & stainless wort transfer bridge pipe linking mash-tun to fermenters.
	pipeY := floorH + 2.88
	bs.copper.AddCylinderBetween([3]float64{-2.35, pipeY, -1.65}, [3]float64{2.10, pipeY, -1.75}, 0.055, 0.055, 12, true, true)
	bs.steel.AddCylinderBetween([3]float64{0.10, pipeY, -1.75}, [3]float64{0.10, floorH + 3.18, -1.75}, 0.045, 0.045, 10, true, true)
	bs.steel.AddCylinderBetween([3]float64{2.10, pipeY, -1.75}, [3]float64{2.10, floorH + 3.18, -1.75}, 0.045, 0.045, 10, true, true)

	// 3. Left-mid grain milling hopper with burlap malt sacks.
	var hopper brwyBuilderSet
	brwyBuildGrainHopper(&hopper, 1.65, 1.45, 2.55, rng)
	brwyAppendSet(bs, &hopper, [3]float64{-3.25, floorH, 0.85}, 0, math.Pi*0.42, 0, 0.88)

	// 4. Right-mid toasted oak barrel aging rack.
	var barrels brwyBuilderSet
	brwyBuildOakBarrelRack(&barrels, 2.60, 1.05, 2.15, rng)
	brwyAppendSet(bs, &barrels, [3]float64{3.25, floorH, 0.55}, 0, -math.Pi*0.46, 0, 0.90)

	// 5. Center-left craft bottling workbench.
	var bottling brwyBuilderSet
	brwyBuildBottlingTable(&bottling, 2.15, 0.95, 1.75, rng)
	brwyAppendSet(bs, &bottling, [3]float64{-1.45, floorH, 0.95}, 0, 0.14, 0, 0.88)

	// 6. Right-front stainless keg shipping pallet.
	var kegs brwyBuilderSet
	brwyBuildKegPallet(&kegs, 1.45, 1.25, 1.55, rng)
	brwyAppendSet(bs, &kegs, [3]float64{2.75, floorH, 2.15}, 0, -0.32, 0, 0.92)

	// 7. Foreground hero craft taproom bar counter with brass 6-tap draft tower.
	var bar brwyBuilderSet
	brwyBuildTaproomBar(&bar, 3.20, 1.25, 2.45, rng)
	brwyAppendSet(bs, &bar, [3]float64{-0.25, floorH, 2.10}, 0, 0, 0, 0.96)

	// Row of warm glowing overhead Edison pendants suspended across the brewhouse ceiling beam.
	bs.iron.AddBox(-hw+0.40, h-0.14, 0.25, hw-0.40, h-0.06, 0.35)
	for _, lx := range []float64{-2.60, -0.85, 0.95, 2.65} {
		brwyAddEdisonPendant(bs, lx, h-0.14, 0.30, 0.52)
	}
}

// BuildBrewery generates a deterministic procedural craft brewery and taproom
// prop asset aligned flush to y = 0 with clean UVs, outward unit normals,
// tangents, and multi-material PBR slots.
func BuildBrewery(opts BreweryOptions) (*scenemodel.Built, BreweryReport, error) {
	norm, err := brwyResolveOptions(opts)
	if err != nil {
		return nil, BreweryReport{}, err
	}

	rng := brwyNewRNG(norm.seed)
	var bs brwyBuilderSet

	switch norm.preset {
	case BreweryTypeMashTun:
		brwyBuildMashTun(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BreweryTypeFermenterTank:
		brwyBuildFermenterTank(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BreweryTypeTaproomBar:
		brwyBuildTaproomBar(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BreweryTypeOakBarrelRack:
		brwyBuildOakBarrelRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BreweryTypeKegPallet:
		brwyBuildKegPallet(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BreweryTypeBottlingTable:
		brwyBuildBottlingTable(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BreweryTypeGrainHopper:
		brwyBuildGrainHopper(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BreweryTypeCraftBrewery:
		brwyBuildCraftBrewery(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := brwySetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type brwySlot struct {
		name         string
		builder      *brwyMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []brwySlot{
		{
			name:      "hammered_copper",
			builder:   &bs.copper,
			color:     math3d.Vec4{X: pal.copperRGB[0], Y: pal.copperRGB[1], Z: pal.copperRGB[2], W: 1.0},
			roughness: pal.copperRough,
			metallic:  0.94,
		},
		{
			name:      "brushed_steel",
			builder:   &bs.steel,
			color:     math3d.Vec4{X: pal.steelRGB[0], Y: pal.steelRGB[1], Z: pal.steelRGB[2], W: 1.0},
			roughness: pal.steelRough,
			metallic:  0.92,
		},
		{
			name:      "toasted_oak",
			builder:   &bs.oak,
			color:     math3d.Vec4{X: pal.oakRGB[0], Y: pal.oakRGB[1], Z: pal.oakRGB[2], W: 1.0},
			roughness: pal.oakRough,
			metallic:  0.04,
		},
		{
			name:      "black_iron",
			builder:   &bs.iron,
			color:     math3d.Vec4{X: pal.ironRGB[0], Y: pal.ironRGB[1], Z: pal.ironRGB[2], W: 1.0},
			roughness: 0.50,
			metallic:  0.84,
		},
		{
			name:      "masonry_brick",
			builder:   &bs.brick,
			color:     math3d.Vec4{X: pal.brickRGB[0], Y: pal.brickRGB[1], Z: pal.brickRGB[2], W: 1.0},
			roughness: 0.84,
			metallic:  0.02,
		},
		{
			name:      "dark_slate",
			builder:   &bs.slate,
			color:     math3d.Vec4{X: pal.slateRGB[0], Y: pal.slateRGB[1], Z: pal.slateRGB[2], W: 1.0},
			roughness: 0.32,
			metallic:  0.04,
		},
		{
			name:      "draft_brass",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: 0.24,
			metallic:  0.94,
		},
		{
			name:         "amber_glass",
			builder:      &bs.amber,
			color:        math3d.Vec4{X: pal.amberRGB[0], Y: pal.amberRGB[1], Z: pal.amberRGB[2], W: 0.64},
			roughness:    0.06,
			metallic:     0.05,
			transmission: 0.76,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "beer_foam",
			builder:   &bs.foam,
			color:     math3d.Vec4{X: pal.foamRGB[0], Y: pal.foamRGB[1], Z: pal.foamRGB[2], W: 1.0},
			roughness: 0.78,
			metallic:  0.00,
		},
		{
			name:      "burlap_sack",
			builder:   &bs.burlap,
			color:     math3d.Vec4{X: pal.burlapRGB[0], Y: pal.burlapRGB[1], Z: pal.burlapRGB[2], W: 1.0},
			roughness: 0.90,
			metallic:  0.00,
		},
		{
			name:         "clear_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.28},
			roughness:    0.04,
			metallic:     0.06,
			transmission: 0.86,
			ior:          1.50,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "edison_filament",
			builder:   &bs.bulb,
			color:     math3d.Vec4{X: pal.bulbRGB[0], Y: pal.bulbRGB[1], Z: pal.bulbRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.bulbRGB[0] * pal.bulbGain,
				Y: pal.bulbRGB[1] * pal.bulbGain,
				Z: pal.bulbRGB[2] * pal.bulbGain,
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
			return nil, BreweryReport{}, fmt.Errorf("scene: brewery %s %s tangents: %w", norm.preset, sl.name, err)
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
			Name:         sl.name,
			BaseColor:    sl.color,
			Roughness:    sl.roughness,
			Metallic:     sl.metallic,
			Emissive:     sl.emissive,
			Transmission: sl.transmission,
			IOR:          sl.ior,
			AlphaMode:    sl.alphaMode,
			DoubleSided:  sl.doubleSided,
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
		return nil, BreweryReport{}, fmt.Errorf("scene: brewery %q produced no geometry", norm.preset)
	}

	nodeName := "brewery_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, BreweryReport{}, err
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

	report := BreweryReport{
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
// Companion NSGo Game v4 .scene.yaml builder with warm brewhouse lighting
// -----------------------------------------------------------------------------

// BuildBrewerySceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// brewery prop GLB asset under style-matched brewhouse and taproom lighting.
func BuildBrewerySceneDoc(glbRelPath string, report BreweryReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.6, radius*2.45)

	az := 0.48
	el := 0.22
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.95, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := brwyLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := brwyResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = brwyResolveStyle(DefaultBreweryStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.04)
	fogMaxOp := float32(0.32)

	modelID := "brewery_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    brwyRoundF32(camX),
			Y:    brwyRoundF32(camY),
			PosZ: brwyRoundF32(camZ),
			RotX: brwyRoundF32(camPitch),
			RotY: brwyRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "brewhouse_key",
			Name: "Brewhouse Key Light",
			X:    brwyRoundF32(cx - dist*0.58),
			Y:    brwyRoundF32(cy + dist*1.08),
			PosZ: brwyRoundF32(cz + dist*0.66),
			RotX: -0.62,
			RotY: -0.58,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "taproom_fill",
			Name: "Taproom Edison Fill",
			X:    brwyRoundF32(cx + spanX*0.72),
			Y:    brwyRoundF32(max(1.6, spanY*0.86)),
			PosZ: brwyRoundF32(cz + spanZ*0.54),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     brwyRoundF32(max(14.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Brewery " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Brewery - " + report.Type,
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

// BuildBrewerySceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated brewery asset.
func BuildBrewerySceneYAML(glbRelPath string, report BreweryReport) ([]byte, error) {
	doc := BuildBrewerySceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate brewery scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode brewery scene: %w", err)
	}
	return raw, nil
}

func brwyLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(brwyClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func brwyRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
