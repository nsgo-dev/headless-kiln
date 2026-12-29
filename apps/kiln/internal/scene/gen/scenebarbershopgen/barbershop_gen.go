package scenebarbershopgen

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

// Supported procedural classic barbershop and grooming parlor prop presets for BuildBarbershop.
const (
	BarbershopTypeBarberChair       = "barber-chair"
	BarbershopTypeBarberPole        = "barber-pole"
	BarbershopTypeMirrorStation     = "mirror-station"
	BarbershopTypeTowelWarmer       = "towel-warmer"
	BarbershopTypeWaitingSofa       = "waiting-sofa"
	BarbershopTypeShampooBasin      = "shampoo-basin"
	BarbershopTypeCoatRack          = "coat-rack"
	BarbershopTypeClassicBarbershop = "classic-barbershop"
)

// Supported material and lighting styles for BuildBarbershop.
const (
	BarbershopStyleBrooklynCrimson = "brooklyn-crimson"
	BarbershopStyleVintageMint     = "vintage-mint"
	BarbershopStyleLondonWalnut    = "london-walnut"
	BarbershopStyleNoirChrome      = "noir-chrome"
)

// Defaults for procedural classic barbershop prop generation.
const (
	DefaultBarbershopType  = BarbershopTypeBarberChair
	DefaultBarbershopStyle = BarbershopStyleBrooklynCrimson
	DefaultBarbershopSeed  = int64(1)
)

// BarbershopTypes returns all 8 supported barbershop prop presets in canonical order.
func BarbershopTypes() []string {
	return []string{
		BarbershopTypeBarberChair,
		BarbershopTypeBarberPole,
		BarbershopTypeMirrorStation,
		BarbershopTypeTowelWarmer,
		BarbershopTypeWaitingSofa,
		BarbershopTypeShampooBasin,
		BarbershopTypeCoatRack,
		BarbershopTypeClassicBarbershop,
	}
}

// BarbershopStyles returns all 4 supported barbershop styles in canonical order.
func BarbershopStyles() []string {
	return []string{
		BarbershopStyleBrooklynCrimson,
		BarbershopStyleVintageMint,
		BarbershopStyleLondonWalnut,
		BarbershopStyleNoirChrome,
	}
}

// BarbershopOptions configures procedural classic barbershop and grooming parlor
// prop generation. Generated assets rest flush on y = 0 with deterministic
// geometry, clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type BarbershopOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// BarbershopReport summarizes a generated procedural barbershop prop asset.
type BarbershopReport struct {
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

type brbrDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func brbrDefaultDims(preset string) (brbrDefaults, bool) {
	switch preset {
	case BarbershopTypeBarberChair:
		return brbrDefaults{Width: 0.78, Depth: 1.08, Height: 1.18}, true
	case BarbershopTypeBarberPole:
		return brbrDefaults{Width: 0.34, Depth: 0.40, Height: 1.05}, true
	case BarbershopTypeMirrorStation:
		return brbrDefaults{Width: 1.48, Depth: 0.56, Height: 2.12}, true
	case BarbershopTypeTowelWarmer:
		return brbrDefaults{Width: 0.48, Depth: 0.40, Height: 0.62}, true
	case BarbershopTypeWaitingSofa:
		return brbrDefaults{Width: 2.15, Depth: 0.86, Height: 0.94}, true
	case BarbershopTypeShampooBasin:
		return brbrDefaults{Width: 0.78, Depth: 1.48, Height: 1.02}, true
	case BarbershopTypeCoatRack:
		return brbrDefaults{Width: 0.56, Depth: 0.56, Height: 1.84}, true
	case BarbershopTypeClassicBarbershop:
		return brbrDefaults{Width: 6.40, Depth: 5.20, Height: 2.95}, true
	default:
		return brbrDefaults{}, false
	}
}

type brbrStyleSpec struct {
	chromeRGB     [3]float32
	chromeRgh     float32
	chromeMet     float32
	vinylRGB      [3]float32
	vinylRgh      float32
	walnutRGB     [3]float32
	walnutRgh     float32
	ceramicRGB    [3]float32
	mirrorRGB     [3]float32
	glassRGB      [3]float32
	towelRGB      [3]float32
	redStripeRGB  [3]float32
	blueStripeRGB [3]float32
	bulbRGB       [3]float32
	bulbGain      float32
	tileRGB       [3]float32
	tileRgh       float32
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

func brbrResolveStyle(name string) (string, brbrStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultBarbershopStyle
	}
	switch s {
	case BarbershopStyleBrooklynCrimson:
		return s, brbrStyleSpec{
			chromeRGB:     [3]float32{0.88, 0.90, 0.92},
			chromeRgh:     0.10,
			chromeMet:     0.96,
			vinylRGB:      [3]float32{0.54, 0.08, 0.10},
			vinylRgh:      0.36,
			walnutRGB:     [3]float32{0.24, 0.13, 0.07},
			walnutRgh:     0.48,
			ceramicRGB:    [3]float32{0.94, 0.93, 0.90},
			mirrorRGB:     [3]float32{0.92, 0.95, 0.96},
			glassRGB:      [3]float32{0.86, 0.94, 0.96},
			towelRGB:      [3]float32{0.95, 0.94, 0.91},
			redStripeRGB:  [3]float32{0.78, 0.10, 0.12},
			blueStripeRGB: [3]float32{0.09, 0.22, 0.56},
			bulbRGB:       [3]float32{1.00, 0.86, 0.58},
			bulbGain:      4.2,
			tileRGB:       [3]float32{0.82, 0.79, 0.73},
			tileRgh:       0.34,
			skyZenith:     "#2b241d",
			skyHorizon:    "#6e5642",
			skyGround:     "#1e1814",
			fogColor:      "#4c3e33",
			keyHex:        "#ffe8c2",
			fillHex:       "#b6c8dc",
			ambientHex:    "#5c4a3c",
			keyIntensity:  2.35,
			fillIntensity: 0.95,
			ambientInt:    0.44,
			iblInt:        0.58,
			fogDensity:    0.0018,
		}, nil
	case BarbershopStyleVintageMint:
		return s, brbrStyleSpec{
			chromeRGB:     [3]float32{0.91, 0.93, 0.95},
			chromeRgh:     0.09,
			chromeMet:     0.97,
			vinylRGB:      [3]float32{0.34, 0.68, 0.60},
			vinylRgh:      0.34,
			walnutRGB:     [3]float32{0.46, 0.30, 0.17},
			walnutRgh:     0.46,
			ceramicRGB:    [3]float32{0.96, 0.96, 0.94},
			mirrorRGB:     [3]float32{0.93, 0.96, 0.97},
			glassRGB:      [3]float32{0.88, 0.96, 0.96},
			towelRGB:      [3]float32{0.96, 0.96, 0.93},
			redStripeRGB:  [3]float32{0.84, 0.16, 0.18},
			blueStripeRGB: [3]float32{0.12, 0.32, 0.64},
			bulbRGB:       [3]float32{1.00, 0.92, 0.72},
			bulbGain:      3.9,
			tileRGB:       [3]float32{0.84, 0.88, 0.85},
			tileRgh:       0.30,
			skyZenith:     "#3b5a62",
			skyHorizon:    "#b8d0cc",
			skyGround:     "#2e3a36",
			fogColor:      "#9ab4b0",
			keyHex:        "#fff4de",
			fillHex:       "#9cd4cc",
			ambientHex:    "#60706c",
			keyIntensity:  2.50,
			fillIntensity: 1.00,
			ambientInt:    0.48,
			iblInt:        0.62,
			fogDensity:    0.0015,
		}, nil
	case BarbershopStyleLondonWalnut:
		return s, brbrStyleSpec{
			chromeRGB:     [3]float32{0.86, 0.76, 0.52},
			chromeRgh:     0.14,
			chromeMet:     0.94,
			vinylRGB:      [3]float32{0.32, 0.14, 0.08},
			vinylRgh:      0.38,
			walnutRGB:     [3]float32{0.18, 0.09, 0.05},
			walnutRgh:     0.44,
			ceramicRGB:    [3]float32{0.92, 0.90, 0.84},
			mirrorRGB:     [3]float32{0.90, 0.92, 0.90},
			glassRGB:      [3]float32{0.86, 0.92, 0.90},
			towelRGB:      [3]float32{0.94, 0.91, 0.85},
			redStripeRGB:  [3]float32{0.64, 0.10, 0.12},
			blueStripeRGB: [3]float32{0.08, 0.16, 0.38},
			bulbRGB:       [3]float32{1.00, 0.80, 0.44},
			bulbGain:      4.6,
			tileRGB:       [3]float32{0.72, 0.67, 0.58},
			tileRgh:       0.38,
			skyZenith:     "#1e1812",
			skyHorizon:    "#58422c",
			skyGround:     "#18120c",
			fogColor:      "#3e3022",
			keyHex:        "#ffd89c",
			fillHex:       "#9ea8b8",
			ambientHex:    "#4e3d2c",
			keyIntensity:  2.20,
			fillIntensity: 0.86,
			ambientInt:    0.40,
			iblInt:        0.52,
			fogDensity:    0.0022,
		}, nil
	case BarbershopStyleNoirChrome:
		return s, brbrStyleSpec{
			chromeRGB:     [3]float32{0.92, 0.94, 0.96},
			chromeRgh:     0.08,
			chromeMet:     0.98,
			vinylRGB:      [3]float32{0.11, 0.12, 0.14},
			vinylRgh:      0.32,
			walnutRGB:     [3]float32{0.14, 0.14, 0.16},
			walnutRgh:     0.42,
			ceramicRGB:    [3]float32{0.95, 0.95, 0.96},
			mirrorRGB:     [3]float32{0.94, 0.96, 0.98},
			glassRGB:      [3]float32{0.84, 0.90, 0.96},
			towelRGB:      [3]float32{0.94, 0.95, 0.96},
			redStripeRGB:  [3]float32{0.82, 0.12, 0.14},
			blueStripeRGB: [3]float32{0.10, 0.24, 0.62},
			bulbRGB:       [3]float32{0.96, 0.94, 0.88},
			bulbGain:      4.8,
			tileRGB:       [3]float32{0.26, 0.27, 0.30},
			tileRgh:       0.28,
			skyZenith:     "#10141c",
			skyHorizon:    "#343c4c",
			skyGround:     "#0e1014",
			fogColor:      "#262c36",
			keyHex:        "#eef2fa",
			fillHex:       "#8298b8",
			ambientHex:    "#323844",
			keyIntensity:  2.30,
			fillIntensity: 1.05,
			ambientInt:    0.38,
			iblInt:        0.56,
			fogDensity:    0.0024,
		}, nil
	default:
		return "", brbrStyleSpec{}, fmt.Errorf("scene: unsupported barbershop style %q (want one of: %s)", name, strings.Join(BarbershopStyles(), ", "))
	}
}

type brbrResolvedOpts struct {
	preset  string
	style   string
	palette brbrStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims brbrDefaults
	seed    int64
}

func brbrIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func brbrResolveOptions(opts BarbershopOptions) (brbrResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultBarbershopType
	}
	defs, ok := brbrDefaultDims(preset)
	if !ok {
		return brbrResolvedOpts{}, fmt.Errorf("scene: unsupported barbershop type %q (want one of: %s)", opts.Type, strings.Join(BarbershopTypes(), ", "))
	}

	styleName, pal, err := brbrResolveStyle(opts.Style)
	if err != nil {
		return brbrResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !brbrIsPosFinite(w) {
		return brbrResolvedOpts{}, fmt.Errorf("scene: barbershop width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !brbrIsPosFinite(d) {
		return brbrResolvedOpts{}, fmt.Errorf("scene: barbershop depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !brbrIsPosFinite(h) {
		return brbrResolvedOpts{}, fmt.Errorf("scene: barbershop height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultBarbershopSeed
	}

	return brbrResolvedOpts{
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

// brbrRNG is a deterministic xorshift64* PRNG for barbershop prop generation.
type brbrRNG struct {
	state uint64
}

func brbrNewRNG(seed int64) *brbrRNG {
	s := uint64(seed) ^ 0x4252425253484f50
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &brbrRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *brbrRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *brbrRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *brbrRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// brbrMeshBuilder accumulates geometry for one PBR material slot.
type brbrMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type brbrBuilderSet struct {
	chrome     brbrMeshBuilder
	vinyl      brbrMeshBuilder
	walnut     brbrMeshBuilder
	ceramic    brbrMeshBuilder
	mirror     brbrMeshBuilder
	glass      brbrMeshBuilder
	towel      brbrMeshBuilder
	redStripe  brbrMeshBuilder
	blueStripe brbrMeshBuilder
	bulb       brbrMeshBuilder
	tile       brbrMeshBuilder
}

func (bs *brbrBuilderSet) AllBuilders() []*brbrMeshBuilder {
	return []*brbrMeshBuilder{
		&bs.chrome,
		&bs.vinyl,
		&bs.walnut,
		&bs.ceramic,
		&bs.mirror,
		&bs.glass,
		&bs.towel,
		&bs.redStripe,
		&bs.blueStripe,
		&bs.bulb,
		&bs.tile,
	}
}

func brbrClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func brbrVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func brbrVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func brbrVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func brbrVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func brbrVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func brbrVecNorm(a [3]float64) [3]float64 {
	l := brbrVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func brbrToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func brbrRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func brbrPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *brbrMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := brbrVecSub(c, a)
	ac := brbrVecSub(d, a)
	cr := brbrVecCross(ab, ac)
	if brbrVecLen(cr) < 1e-12 {
		return
	}
	n := brbrVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := brbrToVec3(n)
	b.Pos = append(b.Pos, brbrToVec3(a), brbrToVec3(c), brbrToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv, brbrPlanarUV(a, n, uvScale), brbrPlanarUV(c, n, uvScale), brbrPlanarUV(d, n, uvScale))
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *brbrMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := brbrVecSub(c, a)
	ad := brbrVecSub(e, a)
	cr := brbrVecCross(ab, ad)
	if brbrVecLen(cr) < 1e-12 {
		b.AddTri(a, c, d, uvScale)
		b.AddTri(a, d, e, uvScale)
		return
	}
	n := brbrVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := brbrToVec3(n)
	b.Pos = append(b.Pos, brbrToVec3(a), brbrToVec3(c), brbrToVec3(d), brbrToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		brbrPlanarUV(a, n, uvScale),
		brbrPlanarUV(c, n, uvScale),
		brbrPlanarUV(d, n, uvScale),
		brbrPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *brbrMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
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

	b.AddQuad(p001, p101, p111, p011, 1.0) // +Z
	b.AddQuad(p100, p000, p010, p110, 1.0) // -Z
	b.AddQuad(p101, p100, p110, p111, 1.0) // +X
	b.AddQuad(p000, p001, p011, p010, 1.0) // -X
	b.AddQuad(p011, p111, p110, p010, 1.0) // +Y
	b.AddQuad(p000, p100, p101, p001, 1.0) // -Y
}

func (b *brbrMeshBuilder) AddOrientedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	xform := func(x, y, z float64) [3]float64 {
		return brbrVecAdd(center, brbrRotEuler([3]float64{x, y, z}, rx, ry, rz))
	}
	p000 := xform(-hx, -hy, -hz)
	p100 := xform(hx, -hy, -hz)
	p110 := xform(hx, hy, -hz)
	p010 := xform(-hx, hy, -hz)
	p001 := xform(-hx, -hy, hz)
	p101 := xform(hx, -hy, hz)
	p111 := xform(hx, hy, hz)
	p011 := xform(-hx, hy, hz)

	b.AddQuad(p001, p101, p111, p011, 1.0)
	b.AddQuad(p100, p000, p010, p110, 1.0)
	b.AddQuad(p101, p100, p110, p111, 1.0)
	b.AddQuad(p000, p001, p011, p010, 1.0)
	b.AddQuad(p011, p111, p110, p010, 1.0)
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

func (b *brbrMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if segs < 3 || height < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	y1 := y0 + height
	dr := rBot - rTop
	slopeLen := math.Sqrt(height*height + dr*dr)
	ny := dr / slopeLen
	nr := height / slopeLen

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}

		n0 := brbrVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := brbrVecNorm([3]float64{c1 * nr, ny, s1 * nr})

		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, brbrToVec3(p00), brbrToVec3(p01), brbrToVec3(p11), brbrToVec3(p10))
			b.Nrm = append(b.Nrm, brbrToVec3(n0), brbrToVec3(n0), brbrToVec3(n1), brbrToVec3(n1))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: 0},
				math3d.Vec2{X: u0, Y: float32(height)},
				math3d.Vec2{X: u1, Y: float32(height)},
				math3d.Vec2{X: u1, Y: 0},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		} else if rBot > 1e-6 {
			b.AddTri(p00, [3]float64{cx, y1, cz}, p10, 1.0)
		} else if rTop > 1e-6 {
			b.AddTri([3]float64{cx, y0, cz}, p01, p11, 1.0)
		}

		if capTop && rTop > 1e-6 {
			b.AddTri([3]float64{cx, y1, cz}, p11, p01, 1.0)
		}
		if capBot && rBot > 1e-6 {
			b.AddTri([3]float64{cx, y0, cz}, p00, p10, 1.0)
		}
	}
}

// AddInside adds the inside of an open vessel or band from y0 up: its wall, which faces the axis, and with floor its bottom.
func (b *brbrMeshBuilder) AddInside(cx, y0, cz, rBot, rTop, height float64, segs int, floor bool) {
	firstVert, firstIdx := len(b.Nrm), len(b.Idx)
	b.AddCylinder(cx, y0, cz, rBot, rTop, height, segs, floor, false)
	for i := firstVert; i < len(b.Nrm); i++ {
		b.Nrm[i] = b.Nrm[i].Scale(-1)
	}
	for i := firstIdx; i+2 < len(b.Idx); i += 3 {
		b.Idx[i+1], b.Idx[i+2] = b.Idx[i+2], b.Idx[i+1]
	}
}

func (b *brbrMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	axis := brbrVecSub(c, a)
	length := brbrVecLen(axis)
	if segs < 3 || length < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	dir := brbrVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := brbrVecNorm(brbrVecCross(ref, dir))
	vAxis := brbrVecNorm(brbrVecCross(dir, uAxis))

	dr := rBot - rTop
	slopeLen := math.Sqrt(length*length + dr*dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	pt := func(origin [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return brbrVecAdd(origin, brbrVecAdd(brbrVecScale(uAxis, r*ca), brbrVecScale(vAxis, r*sa)))
	}
	nrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := brbrVecAdd(brbrVecScale(uAxis, ca), brbrVecScale(vAxis, sa))
		return brbrVecNorm(brbrVecAdd(brbrVecScale(rad, nRadial), brbrVecScale(dir, nAxial)))
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)

		p00 := pt(a, rBot, a0)
		p10 := pt(a, rBot, a1)
		p11 := pt(c, rTop, a1)
		p01 := pt(c, rTop, a0)

		n0 := nrm(a0)
		n1 := nrm(a1)
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, brbrToVec3(p00), brbrToVec3(p10), brbrToVec3(p11), brbrToVec3(p01))
			b.Nrm = append(b.Nrm, brbrToVec3(n0), brbrToVec3(n1), brbrToVec3(n1), brbrToVec3(n0))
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

func (b *brbrMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return brbrVecNorm([3]float64{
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
				b.Pos = append(b.Pos, brbrToVec3(p00), brbrToVec3(p01), brbrToVec3(p11), brbrToVec3(p10))
				b.Nrm = append(b.Nrm,
					brbrToVec3(nrm(phi0, th0)),
					brbrToVec3(nrm(phi0, th1)),
					brbrToVec3(nrm(phi1, th1)),
					brbrToVec3(nrm(phi1, th0)),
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

func (b *brbrMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := brbrVecAdd(center, brbrRotEuler(lp, rx, ry, rz))
		n := brbrVecNorm(brbrRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, brbrToVec3(p00), brbrToVec3(p01), brbrToVec3(p11), brbrToVec3(p10))
			b.Nrm = append(b.Nrm, brbrToVec3(n00), brbrToVec3(n01), brbrToVec3(n11), brbrToVec3(n10))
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

func (b *brbrMeshBuilder) AddFlatRing(center [3]float64, innerR, outerR, thickness float64, segs int, rx, ry, rz float64) {
	if segs < 6 || outerR <= innerR || thickness < 1e-6 {
		return
	}
	hh := thickness * 0.5
	pt := func(r, y, ang float64) [3]float64 {
		lp := [3]float64{r * math.Cos(ang), y, r * math.Sin(ang)}
		return brbrVecAdd(center, brbrRotEuler(lp, rx, ry, rz))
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

// addHelixBand adds a smooth helical band spiraling up a vertical cylinder from y0 to y1.
func (b *brbrMeshBuilder) addHelixBand(cx, cz, y0, y1, radius, startAngle, turns, bandHeight float64, steps int) {
	if steps < 8 || y1 <= y0 || radius < 1e-6 {
		return
	}
	hh := bandHeight * 0.5
	for i := range steps {
		t0 := float64(i) / float64(steps)
		t1 := float64(i+1) / float64(steps)
		a0 := startAngle + turns*2.0*math.Pi*t0
		a1 := startAngle + turns*2.0*math.Pi*t1
		ym0 := y0 + (y1-y0)*t0
		ym1 := y0 + (y1-y0)*t1

		yb0 := brbrClamp(ym0-hh, y0, y1)
		yt0 := brbrClamp(ym0+hh, y0, y1)
		yb1 := brbrClamp(ym1-hh, y0, y1)
		yt1 := brbrClamp(ym1+hh, y0, y1)
		if yt0-yb0 < 1e-5 && yt1-yb1 < 1e-5 {
			continue
		}

		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + radius*c0, yb0, cz + radius*s0}
		p01 := [3]float64{cx + radius*c0, yt0, cz + radius*s0}
		p11 := [3]float64{cx + radius*c1, yt1, cz + radius*s1}
		p10 := [3]float64{cx + radius*c1, yb1, cz + radius*s1}

		n0 := [3]float64{c0, 0, s0}
		n1 := [3]float64{c1, 0, s1}

		base := uint32(len(b.Pos))
		b.Pos = append(b.Pos, brbrToVec3(p00), brbrToVec3(p01), brbrToVec3(p11), brbrToVec3(p10))
		b.Nrm = append(b.Nrm, brbrToVec3(n0), brbrToVec3(n0), brbrToVec3(n1), brbrToVec3(n1))
		b.Uv = append(b.Uv,
			math3d.Vec2{X: float32(t0 * 4.0), Y: 0},
			math3d.Vec2{X: float32(t0 * 4.0), Y: 1},
			math3d.Vec2{X: float32(t1 * 4.0), Y: 1},
			math3d.Vec2{X: float32(t1 * 4.0), Y: 0},
		)
		b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
	}
}

func (b *brbrMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := brbrVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = brbrToVec3(n)
		}
	}
}

func (b *brbrMeshBuilder) InternalAppendFrom(src *brbrMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := brbrVecAdd(offset, brbrRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := brbrVecNorm(brbrRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, brbrToVec3(pr))
		b.Nrm = append(b.Nrm, brbrToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func brbrAppendSet(dst, src *brbrBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func brbrSetBoundsY(bs *brbrBuilderSet) (float64, float64) {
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

// BuildBarbershop generates a deterministic procedural classic barbershop or
// grooming parlor prop asset aligned flush to y = 0 with clean UVs, outward
// unit normals, tangents, and multi-material PBR slots.
func BuildBarbershop(opts BarbershopOptions) (*scenemodel.Built, BarbershopReport, error) {
	norm, err := brbrResolveOptions(opts)
	if err != nil {
		return nil, BarbershopReport{}, err
	}

	rng := brbrNewRNG(norm.seed)
	var bs brbrBuilderSet

	switch norm.preset {
	case BarbershopTypeBarberChair:
		brbrBuildBarberChair(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BarbershopTypeBarberPole:
		brbrBuildBarberPole(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BarbershopTypeMirrorStation:
		brbrBuildMirrorStation(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BarbershopTypeTowelWarmer:
		brbrBuildTowelWarmer(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BarbershopTypeWaitingSofa:
		brbrBuildWaitingSofa(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BarbershopTypeShampooBasin:
		brbrBuildShampooBasin(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BarbershopTypeCoatRack:
		brbrBuildCoatRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BarbershopTypeClassicBarbershop:
		brbrBuildClassicBarbershop(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := brbrSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type brbrSlot struct {
		name         string
		builder      *brbrMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []brbrSlot{
		{
			name:      "polished_chrome",
			builder:   &bs.chrome,
			color:     math3d.Vec4{X: pal.chromeRGB[0], Y: pal.chromeRGB[1], Z: pal.chromeRGB[2], W: 1.0},
			roughness: pal.chromeRgh,
			metallic:  pal.chromeMet,
		},
		{
			name:      "tufted_vinyl",
			builder:   &bs.vinyl,
			color:     math3d.Vec4{X: pal.vinylRGB[0], Y: pal.vinylRGB[1], Z: pal.vinylRGB[2], W: 1.0},
			roughness: pal.vinylRgh,
			metallic:  0.04,
		},
		{
			name:      "dark_walnut",
			builder:   &bs.walnut,
			color:     math3d.Vec4{X: pal.walnutRGB[0], Y: pal.walnutRGB[1], Z: pal.walnutRGB[2], W: 1.0},
			roughness: pal.walnutRgh,
			metallic:  0.02,
		},
		{
			name:      "white_ceramic",
			builder:   &bs.ceramic,
			color:     math3d.Vec4{X: pal.ceramicRGB[0], Y: pal.ceramicRGB[1], Z: pal.ceramicRGB[2], W: 1.0},
			roughness: 0.16,
			metallic:  0.02,
		},
		{
			name:      "mirror_glass",
			builder:   &bs.mirror,
			color:     math3d.Vec4{X: pal.mirrorRGB[0], Y: pal.mirrorRGB[1], Z: pal.mirrorRGB[2], W: 1.0},
			roughness: 0.03,
			metallic:  0.96,
		},
		{
			name:         "barber_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.30},
			roughness:    0.05,
			metallic:     0.04,
			transmission: 0.80,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "cotton_towel",
			builder:   &bs.towel,
			color:     math3d.Vec4{X: pal.towelRGB[0], Y: pal.towelRGB[1], Z: pal.towelRGB[2], W: 1.0},
			roughness: 0.88,
			metallic:  0.00,
		},
		{
			name:      "stripe_crimson",
			builder:   &bs.redStripe,
			color:     math3d.Vec4{X: pal.redStripeRGB[0], Y: pal.redStripeRGB[1], Z: pal.redStripeRGB[2], W: 1.0},
			roughness: 0.24,
			metallic:  0.06,
		},
		{
			name:      "stripe_navy",
			builder:   &bs.blueStripe,
			color:     math3d.Vec4{X: pal.blueStripeRGB[0], Y: pal.blueStripeRGB[1], Z: pal.blueStripeRGB[2], W: 1.0},
			roughness: 0.24,
			metallic:  0.06,
		},
		{
			name:      "vanity_bulb",
			builder:   &bs.bulb,
			color:     math3d.Vec4{X: pal.bulbRGB[0], Y: pal.bulbRGB[1], Z: pal.bulbRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.bulbRGB[0] * pal.bulbGain,
				Y: pal.bulbRGB[1] * pal.bulbGain,
				Z: pal.bulbRGB[2] * pal.bulbGain,
			},
		},
		{
			name:      "parlor_tile",
			builder:   &bs.tile,
			color:     math3d.Vec4{X: pal.tileRGB[0], Y: pal.tileRGB[1], Z: pal.tileRGB[2], W: 1.0},
			roughness: pal.tileRgh,
			metallic:  0.04,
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
			return nil, BarbershopReport{}, fmt.Errorf("scene: barbershop %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, BarbershopReport{}, fmt.Errorf("scene: barbershop %q produced no geometry", norm.preset)
	}

	nodeName := "barbershop_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, BarbershopReport{}, err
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

	report := BarbershopReport{
		Type:        norm.preset,
		Style:       norm.style,
		Width:       norm.width,
		Depth:       norm.depth,
		Height:      norm.height,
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
// Shared barbershop sub-assembly helpers
// -----------------------------------------------------------------------------

// brbrAddFoldedTowelStack adds a neat stack of folded white cotton barber towels.
func brbrAddFoldedTowelStack(bs *brbrBuilderSet, center [3]float64, count int, w, d, layerH float64, rng *brbrRNG) {
	y := center[1]
	for i := range count {
		yaw := rng.RangeF(-0.07, 0.07)
		ox := rng.RangeF(-0.008, 0.008)
		oz := rng.RangeF(-0.008, 0.008)
		bs.towel.AddOrientedBox([3]float64{center[0] + ox, y + layerH*0.5, center[2] + oz}, w, layerH*0.92, d, 0, yaw, 0)
		// Soft rounded folded edge roll along +Z.
		rollOff := brbrRotEuler([3]float64{0, 0, d * 0.48}, 0, yaw, 0)
		bs.towel.AddCylinderBetween(
			brbrVecAdd([3]float64{center[0] + ox, y + layerH*0.48, center[2] + oz}, brbrVecAdd(rollOff, brbrRotEuler([3]float64{-w * 0.48, 0, 0}, 0, yaw, 0))),
			brbrVecAdd([3]float64{center[0] + ox, y + layerH*0.48, center[2] + oz}, brbrVecAdd(rollOff, brbrRotEuler([3]float64{w * 0.48, 0, 0}, 0, yaw, 0))),
			layerH*0.42, layerH*0.42, 8, true, true,
		)
		y += layerH
		_ = i
	}
}

// brbrAddRolledTowel adds a horizontally rolled cotton towel (for towel warmers).
func brbrAddRolledTowel(bs *brbrBuilderSet, center [3]float64, radius, length, yaw float64) {
	half := brbrRotEuler([3]float64{0, 0, length * 0.5}, 0, yaw, 0)
	a := brbrVecSub(center, half)
	c := brbrVecAdd(center, half)
	bs.towel.AddCylinderBetween(a, c, radius, radius, 12, true, true)
}

// brbrAddTonicBottle adds a vintage barbershop tonic/pomade glass bottle with chrome cap.
func brbrAddTonicBottle(bs *brbrBuilderSet, base [3]float64, r, h float64, accentBlue bool) {
	bodyH := h * 0.66
	neckH := h * 0.20
	capH := h * 0.14
	if accentBlue {
		bs.blueStripe.AddCylinder(base[0], base[1], base[2], r, r*0.95, bodyH, 12, true, true)
		bs.blueStripe.AddCylinder(base[0], base[1]+bodyH, base[2], r*0.95, r*0.42, neckH*0.55, 12, false, true)
		bs.blueStripe.AddCylinder(base[0], base[1]+bodyH+neckH*0.55, base[2], r*0.42, r*0.42, neckH*0.45, 10, false, true)
	} else {
		bs.redStripe.AddCylinder(base[0], base[1], base[2], r, r*0.95, bodyH, 12, true, true)
		bs.redStripe.AddCylinder(base[0], base[1]+bodyH, base[2], r*0.95, r*0.42, neckH*0.55, 12, false, true)
		bs.redStripe.AddCylinder(base[0], base[1]+bodyH+neckH*0.55, base[2], r*0.42, r*0.42, neckH*0.45, 10, false, true)
	}
	// White paper label band around belly.
	bs.towel.AddCylinder(base[0], base[1]+bodyH*0.24, base[2], r*1.02, r*1.01, bodyH*0.44, 12, false, false)
	// Chrome screw cap.
	bs.chrome.AddCylinder(base[0], base[1]+bodyH+neckH, base[2], r*0.48, r*0.46, capH, 10, true, true)
}

// brbrAddVanityBulb adds a glowing spherical vanity globe bulb with a chrome socket collar.
func brbrAddVanityBulb(bs *brbrBuilderSet, socketPos, dir [3]float64, bulbR float64) {
	d := brbrVecNorm(dir)
	collarEnd := brbrVecAdd(socketPos, brbrVecScale(d, bulbR*0.65))
	bs.chrome.AddCylinderBetween(socketPos, collarEnd, bulbR*0.58, bulbR*0.46, 10, true, true)
	bulbCenter := brbrVecAdd(collarEnd, brbrVecScale(d, bulbR*0.85))
	bs.bulb.AddSphere(bulbCenter, bulbR, bulbR, bulbR, 8, 12)
}

// brbrAddGooseneckFaucet adds a chrome curved gooseneck faucet with hot/cold handles.
func brbrAddGooseneckFaucet(bs *brbrBuilderSet, base [3]float64, scale float64) {
	r := 0.011 * scale
	// Deck escutcheon plate.
	bs.chrome.AddBox(base[0]-0.09*scale, base[1], base[2]-0.03*scale, base[0]+0.09*scale, base[1]+0.014*scale, base[2]+0.03*scale)
	// Hot & cold cross-handle stems.
	for _, sx := range []float64{-1, 1} {
		hx := base[0] + sx*0.062*scale
		bs.chrome.AddCylinder(hx, base[1]+0.014*scale, base[2], 0.014*scale, 0.011*scale, 0.042*scale, 10, true, true)
		bs.chrome.AddCylinderBetween(
			[3]float64{hx - 0.026*scale, base[1] + 0.052*scale, base[2]},
			[3]float64{hx + 0.026*scale, base[1] + 0.052*scale, base[2]},
			0.007*scale, 0.007*scale, 8, true, true,
		)
	}
	// Curved gooseneck spout arching forward toward +Z.
	pts := [][3]float64{
		{base[0], base[1] + 0.014*scale, base[2]},
		{base[0], base[1] + 0.14*scale, base[2] + 0.005*scale},
		{base[0], base[1] + 0.21*scale, base[2] + 0.045*scale},
		{base[0], base[1] + 0.22*scale, base[2] + 0.115*scale},
		{base[0], base[1] + 0.16*scale, base[2] + 0.155*scale},
	}
	for i := 0; i < len(pts)-1; i++ {
		bs.chrome.AddCylinderBetween(pts[i], pts[i+1], r, r, 10, true, true)
	}
	// Aerator nozzle tip.
	bs.chrome.AddCylinder(pts[len(pts)-1][0], pts[len(pts)-1][1]-0.018*scale, pts[len(pts)-1][2], r*1.25, r*1.15, 0.018*scale, 10, true, true)
}

// -----------------------------------------------------------------------------
// Preset 1: barber-chair (Classic hydraulic chrome swivel barber chair)
// -----------------------------------------------------------------------------

func brbrBuildBarberChair(bs *brbrBuilderSet, w, d, h float64, rng *brbrRNG) {
	swivelYaw := rng.RangeF(-0.08, 0.08)
	_ = swivelYaw

	// 1. Heavy circular stepped chrome hydraulic base resting flush at y = 0.
	baseR := min(w*0.40, 0.31)
	bs.chrome.AddCylinder(0, 0, 0, baseR, baseR*0.97, 0.032, 24, true, true)
	bs.chrome.AddCylinder(0, 0.032, 0, baseR*0.90, baseR*0.76, 0.045, 24, false, true)
	// Decorative rubber/dark floor trim ring.
	bs.walnut.AddFlatRing([3]float64{0, 0.008, 0}, baseR*0.98, baseR*1.02, 0.016, 24, 0, 0, 0)

	// Hydraulic pump column & telescoping chrome piston.
	bs.chrome.AddCylinder(0, 0.077, 0, 0.092, 0.085, 0.24, 18, false, true)
	bs.chrome.AddCylinder(0, 0.317, 0, 0.056, 0.056, 0.14, 16, false, true)
	// Heavy under-seat spider casting.
	bs.chrome.AddCylinder(0, 0.44, 0, 0.16, 0.20, 0.055, 16, true, true)

	// Rear U-shaped chrome hydraulic foot-pump pedal bar.
	pedalY := 0.14
	bs.chrome.AddCylinderBetween([3]float64{-0.06, 0.16, -0.08}, [3]float64{-0.22, pedalY, -0.34}, 0.014, 0.014, 8, true, true)
	bs.chrome.AddCylinderBetween([3]float64{0.06, 0.16, -0.08}, [3]float64{0.22, pedalY, -0.34}, 0.014, 0.014, 8, true, true)
	bs.chrome.AddCylinderBetween([3]float64{-0.22, pedalY, -0.34}, [3]float64{0.22, pedalY, -0.34}, 0.016, 0.016, 10, true, true)

	// 2. Deep tufted vinyl seat cushion with polished chrome apron skirt.
	seatY := 0.495
	seatW := w * 0.72
	seatD := d * 0.48
	seatH := 0.145
	// Chrome seat frame trim skirt.
	bs.chrome.AddBox(-seatW*0.52, seatY-0.02, -seatD*0.50, seatW*0.52, seatY+0.035, seatD*0.52)
	// Main upholstered seat cushion.
	bs.vinyl.AddBox(-seatW*0.50, seatY+0.025, -seatD*0.48, seatW*0.50, seatY+seatH, seatD*0.48)
	// Rounded front waterfall bolster along +Z.
	bs.vinyl.AddCylinderBetween(
		[3]float64{-seatW * 0.50, seatY + seatH*0.62, seatD * 0.48},
		[3]float64{seatW * 0.50, seatY + seatH*0.62, seatD * 0.48},
		seatH*0.42, seatH*0.42, 12, true, true,
	)
	// Tufted button dimples / raised pillow puffs across the seat top.
	for ix := -1; ix <= 1; ix++ {
		for iz := -1; iz <= 1; iz++ {
			bx := float64(ix) * seatW * 0.24
			bz := float64(iz) * seatD * 0.24
			bs.vinyl.AddSphere([3]float64{bx, seatY + seatH - 0.005, bz}, seatW*0.14, 0.022, seatD*0.14, 6, 8)
		}
	}

	// 3. Reclining tufted backrest with chrome shell back and recline lever.
	backTilt := -0.18 // gentle classic recline backward (-Z)
	backW := seatW * 0.96
	backH := h * 0.40
	backCenter := [3]float64{0, seatY + seatH + backH*0.45, -seatD*0.46 - 0.04}
	// Chrome outer back shell.
	bs.chrome.AddOrientedBox([3]float64{backCenter[0], backCenter[1], backCenter[2] - 0.055}, backW+0.03, backH+0.02, 0.035, backTilt, 0, 0)
	// Upholstered backrest cushion.
	bs.vinyl.AddOrientedBox(backCenter, backW, backH, 0.11, backTilt, 0, 0)
	// Side lumbar bolsters & tufting puffs on backrest front.
	for _, sx := range []float64{-1, 1} {
		bolsterPos := [3]float64{sx * (backW * 0.46), backCenter[1], backCenter[2] + 0.045}
		bs.vinyl.AddOrientedBox(bolsterPos, 0.08, backH*0.92, 0.075, backTilt, 0, 0)
	}
	for iy := -1; iy <= 1; iy++ {
		for ix := -1; ix <= 1; ix++ {
			off := brbrRotEuler([3]float64{float64(ix) * backW * 0.22, float64(iy) * backH * 0.24, 0.052}, backTilt, 0, 0)
			bs.vinyl.AddSphere(brbrVecAdd(backCenter, off), 0.065, 0.065, 0.024, 6, 8)
		}
	}
	// Right-side chrome recline lever & wooden/chrome grip knob.
	bs.chrome.AddCylinderBetween([3]float64{seatW * 0.52, seatY + 0.04, -0.08}, [3]float64{seatW*0.52 + 0.09, seatY + 0.16, -0.18}, 0.011, 0.011, 8, true, true)
	bs.walnut.AddSphere([3]float64{seatW*0.52 + 0.095, seatY + 0.17, -0.19}, 0.022, 0.022, 0.022, 8, 10)

	// 4. Sculpted chrome armrests with curved side loops, towel bar & padded vinyl arm caps.
	armY := seatY + seatH + 0.17
	for _, sx := range []float64{-1, 1} {
		ax := sx * (seatW*0.50 + 0.055)
		// Front & rear vertical chrome stanchions.
		bs.chrome.AddCylinderBetween([3]float64{ax, seatY + 0.02, seatD * 0.34}, [3]float64{ax, armY - 0.02, seatD * 0.34}, 0.018, 0.018, 10, true, true)
		bs.chrome.AddCylinderBetween([3]float64{ax, seatY + 0.02, -seatD * 0.36}, [3]float64{ax, armY - 0.02, -seatD * 0.36}, 0.018, 0.018, 10, true, true)
		// Chrome armrest rail + inner side panel trim.
		bs.chrome.AddBox(ax-0.028, armY-0.028, -seatD*0.42, ax+0.028, armY, seatD*0.44)
		// Padded vinyl armrest cushion.
		bs.vinyl.AddBox(ax-0.036, armY, -seatD*0.36, ax+0.036, armY+0.042, seatD*0.40)
	}
	// Classic chrome towel bar on the right armrest outside with a draped white cotton barber towel.
	tbX := seatW*0.50 + 0.11
	bs.chrome.AddCylinderBetween([3]float64{tbX - 0.04, armY - 0.06, -0.12}, [3]float64{tbX, armY - 0.06, -0.12}, 0.008, 0.008, 6, true, true)
	bs.chrome.AddCylinderBetween([3]float64{tbX - 0.04, armY - 0.06, 0.14}, [3]float64{tbX, armY - 0.06, 0.14}, 0.008, 0.008, 6, true, true)
	bs.chrome.AddCylinderBetween([3]float64{tbX, armY - 0.06, -0.13}, [3]float64{tbX, armY - 0.06, 0.15}, 0.009, 0.009, 8, true, true)
	bs.towel.AddBox(tbX-0.010, armY-0.25, -0.09, tbX+0.016, armY-0.055, 0.11)

	// 5. Adjustable dual-post chrome headrest & contoured vinyl headrest pillow.
	headTopY := min(h-0.02, backCenter[1]+backH*0.50+0.20)
	for _, sx := range []float64{-0.065, 0.065} {
		pBot := [3]float64{sx, backCenter[1] + backH*0.42, backCenter[2] - 0.04}
		pTop := [3]float64{sx, headTopY - 0.06, backCenter[2] - 0.08}
		bs.chrome.AddCylinderBetween(pBot, pTop, 0.011, 0.011, 8, true, true)
	}
	headPos := [3]float64{0, headTopY - 0.055, backCenter[2] - 0.06}
	bs.vinyl.AddOrientedBox(headPos, 0.25, 0.12, 0.095, backTilt*0.8, 0, 0)
	bs.chrome.AddOrientedBox([3]float64{headPos[0], headPos[1], headPos[2] - 0.05}, 0.26, 0.125, 0.022, backTilt*0.8, 0, 0)

	// 6. Iconic articulated chrome footrest & padded calf rest extending toward +Z.
	footZ := seatD*0.50 + 0.24
	footY := 0.15
	for _, sx := range []float64{-1, 1} {
		fx := sx * (seatW * 0.40)
		// Diagonal support arms from under-seat to footrest.
		bs.chrome.AddCylinderBetween([3]float64{fx, seatY + 0.01, seatD * 0.42}, [3]float64{fx, footY + 0.02, footZ}, 0.015, 0.014, 8, true, true)
		// Front floor stabilizer peg feet.
		bs.chrome.AddCylinder(fx, 0, footZ-0.04, 0.022, 0.016, footY+0.02, 10, true, true)
	}
	// Perforated/ribbed chrome footplate + flip-up toe rest bar.
	bs.chrome.AddBox(-seatW*0.44, footY, footZ-0.12, seatW*0.44, footY+0.024, footZ+0.10)
	bs.chrome.AddCylinderBetween([3]float64{-seatW * 0.42, footY + 0.036, footZ + 0.09}, [3]float64{seatW * 0.42, footY + 0.036, footZ + 0.09}, 0.013, 0.013, 10, true, true)
	// Padded vinyl calf rest cushion mounted between the footrest arms.
	bs.vinyl.AddOrientedBox([3]float64{0, seatY - 0.12, seatD*0.50 + 0.08}, seatW*0.72, 0.17, 0.055, 0.45, 0, 0)
	bs.chrome.AddOrientedBox([3]float64{0, seatY - 0.13, seatD*0.50 + 0.05}, seatW*0.74, 0.18, 0.018, 0.45, 0, 0)
}

// -----------------------------------------------------------------------------
// Preset 2: barber-pole (Illuminated striped rotating classic barber pole)
// -----------------------------------------------------------------------------

func brbrBuildBarberPole(bs *brbrBuilderSet, w, d, h float64, rng *brbrRNG) {
	phase := rng.RangeF(0, math.Pi*2)
	poleR := min(w*0.26, 0.092)
	glassR := poleR * 1.18

	// 1. Cast chrome wall/pedestal mounting backplate & decorative twin cantilever brackets.
	backZ := -d * 0.38
	bs.chrome.AddBox(-w*0.28, 0.04, backZ-0.028, w*0.28, h*0.86, backZ)
	// Beveled walnut decorative wall plaque behind the chrome mount.
	bs.walnut.AddBox(-w*0.34, 0.0, backZ-0.055, w*0.34, h*0.90, backZ-0.028)

	// Upper & lower chrome cantilever arms reaching from wall plaque to pole center (z = 0.04).
	poleZ := 0.04
	botCapY := h * 0.16
	topCapY := h * 0.78
	bs.chrome.AddCylinderBetween([3]float64{0, botCapY - 0.02, backZ}, [3]float64{0, botCapY - 0.02, poleZ}, 0.022, 0.020, 10, true, true)
	bs.chrome.AddCylinderBetween([3]float64{0, topCapY + 0.02, backZ}, [3]float64{0, topCapY + 0.02, poleZ}, 0.022, 0.020, 10, true, true)
	// Decorative curved scroll struts supporting the arms.
	bs.chrome.AddCylinderBetween([3]float64{0, botCapY - 0.11, backZ}, [3]float64{0, botCapY - 0.03, poleZ - 0.04}, 0.011, 0.011, 8, true, true)
	bs.chrome.AddCylinderBetween([3]float64{0, topCapY + 0.10, backZ}, [3]float64{0, topCapY + 0.03, poleZ - 0.04}, 0.011, 0.011, 8, true, true)

	// 2. Ornate fluted chrome bottom finial dome & pendant drop.
	bs.chrome.AddCylinder(0, botCapY-0.045, poleZ, glassR*0.82, glassR*1.12, 0.045, 20, true, true)
	bs.chrome.AddCylinder(0, botCapY-0.095, poleZ, glassR*0.38, glassR*0.82, 0.050, 18, true, false)
	bs.chrome.AddSphere([3]float64{0, botCapY - 0.12, poleZ}, 0.032, 0.036, 0.032, 8, 12)

	// 3. Inner illuminated white core cylinder & red/white/blue 3D helical spiral stripes.
	cylY0 := botCapY
	cylY1 := topCapY
	cylH := cylY1 - cylY0
	// Inner glowing white core tube.
	bs.bulb.AddCylinder(0, cylY0, poleZ, poleR*0.92, poleR*0.92, cylH, 20, true, true)

	// Crisp red, white, and navy blue helical spiral stripes wrapping 2.6 turns around the core.
	turns := 2.6
	pitch := cylH / turns
	bandH := pitch * 0.30
	bs.redStripe.addHelixBand(0, poleZ, cylY0, cylY1, poleR*0.99, phase, turns, bandH, 72)
	bs.towel.addHelixBand(0, poleZ, cylY0, cylY1, poleR*0.985, phase+2.0*math.Pi/3.0, turns, bandH, 72)
	bs.blueStripe.addHelixBand(0, poleZ, cylY0, cylY1, poleR*0.99, phase+4.0*math.Pi/3.0, turns, bandH, 72)

	// 4. Outer clear translucent glass cylinder enclosing the spiral drum.
	bs.glass.AddCylinder(0, cylY0, poleZ, glassR, glassR, cylH, 24, false, false)

	// Four slim chrome vertical guard ribs around the glass cylinder.
	for i := range 4 {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		rx := (glassR + 0.008) * math.Cos(ang)
		rz := poleZ + (glassR+0.008)*math.Sin(ang)
		bs.chrome.AddCylinder(rx, cylY0, rz, 0.005, 0.005, cylH, 6, true, true)
	}

	// 5. Ornate chrome top crown cap & illuminated frosted glass globe finial.
	bs.chrome.AddCylinder(0, topCapY, poleZ, glassR*1.12, glassR*0.84, 0.048, 20, true, true)
	bs.chrome.AddCylinder(0, topCapY+0.048, poleZ, glassR*0.84, glassR*0.52, 0.042, 18, false, true)
	globeR := min(glassR*0.72, (h-topCapY-0.10)*0.48)
	globeY := topCapY + 0.09 + globeR*0.88
	bs.bulb.AddSphere([3]float64{0, globeY, poleZ}, globeR, globeR, globeR, 10, 14)
	bs.chrome.AddSphere([3]float64{0, globeY + globeR + 0.016, poleZ}, 0.018, 0.020, 0.018, 6, 10)
}

// -----------------------------------------------------------------------------
// Preset 3: mirror-station (Walnut vanity cabinet, sink, mirror & vanity bulbs)
// -----------------------------------------------------------------------------

func brbrBuildMirrorStation(bs *brbrBuilderSet, w, d, h float64, rng *brbrRNG) {
	halfW := w * 0.5
	cabD := d * 0.88
	counterY := h * 0.40

	// 1. Dark walnut lower vanity cabinet with toe-kick plinth & recessed paneled drawers.
	kickH := 0.08
	bs.walnut.AddBox(-halfW+0.03, 0, -cabD*0.5+0.04, halfW-0.03, kickH, cabD*0.5-0.04)
	bs.walnut.AddBox(-halfW, kickH, -cabD*0.5, halfW, counterY-0.035, cabD*0.5)

	// Left and right drawer banks with recessed walnut fronts and chrome pull bars.
	drawerW := w * 0.28
	for _, sx := range []float64{-1, 1} {
		dx := sx * (halfW - drawerW*0.5 - 0.04)
		for row := range 3 {
			dy0 := kickH + 0.04 + float64(row)*((counterY-kickH-0.12)/3.0)
			dy1 := dy0 + (counterY-kickH-0.12)/3.0 - 0.025
			bs.walnut.AddBox(dx-drawerW*0.48, dy0, cabD*0.5, dx+drawerW*0.48, dy1, cabD*0.5+0.018)
			// Chrome drawer handle pull.
			my := 0.5 * (dy0 + dy1)
			bs.chrome.AddCylinderBetween([3]float64{dx - 0.055, my, cabD*0.5 + 0.035}, [3]float64{dx + 0.055, my, cabD*0.5 + 0.035}, 0.007, 0.007, 8, true, true)
			bs.chrome.AddCylinderBetween([3]float64{dx - 0.048, my, cabD*0.5 + 0.018}, [3]float64{dx - 0.048, my, cabD*0.5 + 0.035}, 0.006, 0.006, 6, true, true)
			bs.chrome.AddCylinderBetween([3]float64{dx + 0.048, my, cabD*0.5 + 0.018}, [3]float64{dx + 0.048, my, cabD*0.5 + 0.035}, 0.006, 0.006, 6, true, true)
		}
	}
	// Center cabinet double doors under the sink.
	centerW := w - 2*drawerW - 0.12
	for _, sx := range []float64{-1, 1} {
		cx := sx * (centerW * 0.24)
		bs.walnut.AddBox(cx-centerW*0.22, kickH+0.04, cabD*0.5, cx+centerW*0.22, counterY-0.06, cabD*0.5+0.018)
		bs.chrome.AddSphere([3]float64{cx - sx*centerW*0.14, (kickH + counterY) * 0.52, cabD*0.5 + 0.032}, 0.012, 0.012, 0.012, 6, 8)
	}

	// 2. White ceramic/marble countertop slab, backsplash, inset sink basin & gooseneck faucet.
	bs.ceramic.AddBox(-halfW-0.02, counterY-0.035, -cabD*0.5-0.01, halfW+0.02, counterY, cabD*0.5+0.03)
	// Rear ceramic backsplash.
	bs.ceramic.AddBox(-halfW, counterY, -cabD*0.5-0.01, halfW, counterY+0.12, -cabD*0.5+0.025)

	// Inset oval ceramic washbasin rim & recessed bowl.
	sinkR := min(centerW*0.40, cabD*0.34)
	bs.ceramic.AddFlatRing([3]float64{0, counterY + 0.012, 0.02}, sinkR*0.80, sinkR, 0.024, 20, 0, 0, 0)
	bs.chrome.AddCylinder(0, counterY+0.001, 0.02, 0.022, 0.022, 0.005, 10, true, true) // drain strainer
	brbrAddGooseneckFaucet(bs, [3]float64{0, counterY, -sinkR - 0.03}, 0.85)

	// Chrome hair-dryer & clipper holster rings mounted on the right counter edge.
	bs.chrome.AddTorus([3]float64{halfW - 0.10, counterY + 0.01, cabD*0.5 + 0.05}, 0.038, 0.006, 14, 6, 0, 0, 0)
	bs.chrome.AddBox(halfW-0.13, counterY-0.025, cabD*0.5+0.01, halfW-0.07, counterY+0.015, cabD*0.5+0.035)

	// Countertop props: neatly folded white cotton towels (left) and tonic/pomade bottles (right).
	brbrAddFoldedTowelStack(bs, [3]float64{-halfW + 0.20, counterY, 0.02}, 3, 0.24, 0.18, 0.042, rng)
	brbrAddTonicBottle(bs, [3]float64{halfW - 0.26, counterY, -0.06}, 0.028, 0.16, true)
	brbrAddTonicBottle(bs, [3]float64{halfW - 0.18, counterY, -0.02}, 0.024, 0.13, false)
	brbrAddTonicBottle(bs, [3]float64{halfW - 0.34, counterY, -0.09}, 0.026, 0.145, false)

	// 3. Tall walnut-framed barbershop mirror with crown cornice & reflective silver mirror glass.
	mirrorY0 := counterY + 0.12
	mirrorY1 := h - 0.08
	mirrorW := w * 0.94
	frameT := 0.075
	backZ := -cabD*0.5 + 0.01
	// Walnut mirror backing & outer frame stiles/rails.
	bs.walnut.AddBox(-mirrorW*0.5, mirrorY0, backZ-0.035, mirrorW*0.5, mirrorY1, backZ)
	bs.walnut.AddBox(-mirrorW*0.5, mirrorY0, backZ, -mirrorW*0.5+frameT, mirrorY1, backZ+0.055)
	bs.walnut.AddBox(mirrorW*0.5-frameT, mirrorY0, backZ, mirrorW*0.5, mirrorY1, backZ+0.055)
	bs.walnut.AddBox(-mirrorW*0.5, mirrorY0, backZ, mirrorW*0.5, mirrorY0+frameT*0.8, backZ+0.055)
	bs.walnut.AddBox(-mirrorW*0.5, mirrorY1-frameT, backZ, mirrorW*0.5, mirrorY1, backZ+0.055)
	// Crown cornice molding at the top of the station.
	bs.walnut.AddBox(-halfW-0.04, mirrorY1, backZ-0.04, halfW+0.04, h, backZ+0.11)

	// Reflective silver mirror glass pane.
	bs.mirror.AddBox(-mirrorW*0.5+frameT, mirrorY0+frameT*0.8, backZ+0.005, mirrorW*0.5-frameT, mirrorY1-frameT, backZ+0.022)

	// Small walnut display shelf mounted along the bottom of the mirror with glass guard rail.
	bs.walnut.AddBox(-mirrorW*0.44, mirrorY0+0.03, backZ+0.02, mirrorW*0.44, mirrorY0+0.055, backZ+0.14)
	bs.chrome.AddCylinderBetween([3]float64{-mirrorW * 0.42, mirrorY0 + 0.085, backZ + 0.13}, [3]float64{mirrorW * 0.42, mirrorY0 + 0.085, backZ + 0.13}, 0.006, 0.006, 8, true, true)

	// 4. Warm glowing vanity globe bulbs along the left/right stiles and top header.
	bulbR := 0.030
	sideCount := 4
	for _, sx := range []float64{-1, 1} {
		bx := sx * (mirrorW*0.5 - frameT*0.5)
		for i := range sideCount {
			t := (float64(i) + 0.5) / float64(sideCount)
			by := mirrorY0 + frameT + t*(mirrorY1-mirrorY0-2.0*frameT)
			brbrAddVanityBulb(bs, [3]float64{bx, by, backZ + 0.055}, [3]float64{0, 0, 1}, bulbR)
		}
	}
	topCount := 4
	for i := range topCount {
		t := (float64(i) + 0.5) / float64(topCount)
		bx := -mirrorW*0.36 + t*(mirrorW*0.72)
		brbrAddVanityBulb(bs, [3]float64{bx, mirrorY1 - frameT*0.5, backZ + 0.055}, [3]float64{0, 0, 1}, bulbR)
	}
}

// -----------------------------------------------------------------------------
// Preset 4: towel-warmer (Chrome hot towel steamer cabinet with rolled towels)
// -----------------------------------------------------------------------------

func brbrBuildTowelWarmer(bs *brbrBuilderSet, w, d, h float64, rng *brbrRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	footH := 0.035

	// 1. Four non-slip chrome/walnut leveling feet.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.walnut.AddCylinder(sx*(halfW-0.045), 0, sz*(halfD-0.045), 0.022, 0.025, footH, 10, true, true)
		}
	}

	// 2. Brushed/polished chrome outer cabinet shell (bottom, top, back, left, right walls).
	wallT := 0.028
	bodyY0 := footH
	bodyY1 := h - 0.045
	// Bottom control plinth.
	ctrlH := 0.095
	bs.chrome.AddBox(-halfW, bodyY0, -halfD, halfW, bodyY0+ctrlH, halfD)
	// Back, left, right, and top cabinet walls.
	bs.chrome.AddBox(-halfW, bodyY0+ctrlH, -halfD, halfW, bodyY1, -halfD+wallT)
	bs.chrome.AddBox(-halfW, bodyY0+ctrlH, -halfD, -halfW+wallT, bodyY1, halfD-0.02)
	bs.chrome.AddBox(halfW-wallT, bodyY0+ctrlH, -halfD, halfW, bodyY1, halfD-0.02)
	bs.chrome.AddBox(-halfW, bodyY1-wallT, -halfD, halfW, bodyY1, halfD)
	// Decorative dark walnut side accent panels.
	bs.walnut.AddBox(-halfW-0.008, bodyY0+ctrlH+0.02, -halfD+0.03, -halfW, bodyY1-0.02, halfD-0.04)
	bs.walnut.AddBox(halfW, bodyY0+ctrlH+0.02, -halfD+0.03, halfW+0.008, bodyY1-0.02, halfD-0.04)

	// Top chrome steam vent hood & drip tray lip.
	bs.chrome.AddBox(-halfW*0.72, bodyY1, -halfD*0.58, halfW*0.72, h, halfD*0.58)
	bs.chrome.AddBox(-halfW*0.86, bodyY0+0.01, halfD, halfW*0.86, bodyY0+0.032, halfD+0.038)

	// 3. Front control strip: rotary temperature dial, chrome toggle switch & glowing amber heating lamp.
	ctrlMidY := bodyY0 + ctrlH*0.54
	bs.chrome.AddCylinderBetween([3]float64{-halfW * 0.45, ctrlMidY, halfD}, [3]float64{-halfW * 0.45, ctrlMidY, halfD + 0.028}, 0.022, 0.018, 12, true, true)
	bs.walnut.AddBox(-halfW*0.45-0.004, ctrlMidY-0.016, halfD+0.025, -halfW*0.45+0.004, ctrlMidY+0.016, halfD+0.034)
	// Glowing warm indicator lamp on the right side of the control strip.
	brbrAddVanityBulb(bs, [3]float64{halfW * 0.42, ctrlMidY, halfD}, [3]float64{0, 0, 1}, 0.014)
	// Warm UV/interior strip light tucked under the interior ceiling.
	bs.bulb.AddBox(-halfW+wallT+0.04, bodyY1-wallT-0.016, -halfD+0.08, halfW-wallT-0.04, bodyY1-wallT-0.002, -halfD+0.12)

	// 4. Two interior chrome wire racks packed with neatly rolled white cotton towels.
	intY0 := bodyY0 + ctrlH + 0.02
	intY1 := bodyY1 - wallT - 0.02
	shelfYs := []float64{intY0 + 0.01, intY0 + (intY1-intY0)*0.50}
	towelR := min((w-2*wallT-0.06)/10.0, 0.036)
	towelLen := d - wallT - 0.09
	for _, sy := range shelfYs {
		// Wire rack frame & slats.
		bs.chrome.AddBox(-halfW+wallT+0.01, sy, -halfD+wallT+0.02, halfW-wallT-0.01, sy+0.008, halfD-0.04)
		// Bottom row of 4 rolled towels + top pyramid row of 3 rolled towels.
		for i := range 4 {
			tx := -halfW + wallT + 0.045 + towelR + float64(i)*(2.06*towelR)
			if tx+towelR < halfW-wallT-0.02 {
				brbrAddRolledTowel(bs, [3]float64{tx, sy + 0.008 + towelR, -0.01}, towelR, towelLen, rng.RangeF(-0.03, 0.03))
			}
		}
		for i := range 3 {
			tx := -halfW + wallT + 0.045 + 2.0*towelR + float64(i)*(2.06*towelR)
			if tx+towelR < halfW-wallT-0.03 {
				brbrAddRolledTowel(bs, [3]float64{tx, sy + 0.008 + towelR*2.72, -0.01}, towelR*0.96, towelLen, rng.RangeF(-0.03, 0.03))
			}
		}
	}

	// 5. Chrome-framed clear glass front door with vertical chrome pull handle.
	doorZ := halfD - 0.01
	frameW := 0.028
	bs.chrome.AddBox(-halfW+0.005, bodyY0+ctrlH, doorZ-0.012, -halfW+frameW, bodyY1-0.005, doorZ+0.012)
	bs.chrome.AddBox(halfW-frameW, bodyY0+ctrlH, doorZ-0.012, halfW-0.005, bodyY1-0.005, doorZ+0.012)
	bs.chrome.AddBox(-halfW+0.005, bodyY0+ctrlH, doorZ-0.012, halfW-0.005, bodyY0+ctrlH+frameW, doorZ+0.012)
	bs.chrome.AddBox(-halfW+0.005, bodyY1-frameW, doorZ-0.012, halfW-0.005, bodyY1-0.005, doorZ+0.012)
	// Clear translucent glass viewing pane.
	bs.glass.AddBox(-halfW+frameW, bodyY0+ctrlH+frameW, doorZ-0.004, halfW-frameW, bodyY1-frameW, doorZ+0.004)
	// Vertical chrome door handle on right stile.
	hx := halfW - frameW*0.5
	bs.chrome.AddCylinderBetween([3]float64{hx, bodyY0 + ctrlH + 0.08, doorZ + 0.038}, [3]float64{hx, bodyY1 - 0.08, doorZ + 0.038}, 0.008, 0.008, 8, true, true)
	bs.chrome.AddCylinderBetween([3]float64{hx, bodyY0 + ctrlH + 0.09, doorZ + 0.012}, [3]float64{hx, bodyY0 + ctrlH + 0.09, doorZ + 0.038}, 0.006, 0.006, 6, true, true)
	bs.chrome.AddCylinderBetween([3]float64{hx, bodyY1 - 0.09, doorZ + 0.012}, [3]float64{hx, bodyY1 - 0.09, doorZ + 0.038}, 0.006, 0.006, 6, true, true)
}

// -----------------------------------------------------------------------------
// Preset 5: waiting-sofa (Tufted 3-seater barbershop waiting sofa & side table)
// -----------------------------------------------------------------------------

func brbrBuildWaitingSofa(bs *brbrBuilderSet, w, d, h float64, rng *brbrRNG) {
	sofaW := w * 0.80
	tableW := w * 0.18
	sofaCenterX := -w * 0.10
	legH := 0.16
	seatY := legH + 0.12

	// 1. Dark walnut plinth frame & tapered legs with polished chrome ferrules.
	bs.walnut.AddBox(sofaCenterX-sofaW*0.48, legH, -d*0.42, sofaCenterX+sofaW*0.48, seatY, d*0.42)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sofaCenterX + sx*(sofaW*0.44)
			lz := sz * (d * 0.36)
			bs.chrome.AddCylinder(lx, 0, lz, 0.018, 0.022, 0.045, 10, true, false)
			bs.walnut.AddCylinder(lx, 0.045, lz, 0.022, 0.030, legH-0.045, 10, false, true)
		}
	}

	// 2. Three plump tufted vinyl seat cushions.
	cushH := 0.16
	innerW := sofaW - 0.24
	cushW := innerW / 3.0
	for i := range 3 {
		cx := sofaCenterX - innerW*0.5 + (float64(i)+0.5)*cushW
		bs.vinyl.AddBox(cx-cushW*0.48, seatY, -d*0.36, cx+cushW*0.48, seatY+cushH, d*0.44)
		// Rounded front cushion lip.
		bs.vinyl.AddCylinderBetween(
			[3]float64{cx - cushW*0.47, seatY + cushH*0.52, d * 0.44},
			[3]float64{cx + cushW*0.47, seatY + cushH*0.52, d * 0.44},
			cushH*0.48, cushH*0.48, 10, true, true,
		)
	}

	// 3. Button-tufted high backrest with walnut top trim cap.
	backY0 := seatY + cushH*0.65
	backY1 := h - 0.03
	backZ := -d * 0.34
	bs.vinyl.AddBox(sofaCenterX-innerW*0.52, backY0, backZ-0.14, sofaCenterX+innerW*0.52, backY1, backZ+0.04)
	bs.walnut.AddBox(sofaCenterX-sofaW*0.49, backY0-0.06, backZ-0.165, sofaCenterX+sofaW*0.49, backY1+0.025, backZ-0.135)
	// Tufted diamond puffs across the backrest face.
	for col := range 6 {
		tx := sofaCenterX - innerW*0.42 + float64(col)*(innerW*0.84/5.0)
		for row := range 2 {
			ty := backY0 + 0.14 + float64(row)*(backY1-backY0-0.26)
			bs.vinyl.AddSphere([3]float64{tx, ty, backZ + 0.04}, 0.085, 0.085, 0.028, 6, 8)
		}
	}

	// 4. Rolled padded vinyl armrests with chrome side accent rails.
	armY := seatY + cushH + 0.19
	for _, sx := range []float64{-1, 1} {
		ax := sofaCenterX + sx*(sofaW*0.46)
		bs.vinyl.AddBox(ax-0.075, seatY-0.01, -d*0.42, ax+0.075, armY, d*0.42)
		bs.vinyl.AddCylinderBetween([3]float64{ax, armY, -d * 0.42}, [3]float64{ax, armY, d * 0.42}, 0.078, 0.078, 12, true, true)
		bs.chrome.AddCylinderBetween([3]float64{ax + sx*0.082, seatY + 0.10, -d * 0.34}, [3]float64{ax + sx*0.082, seatY + 0.10, d * 0.34}, 0.010, 0.010, 8, true, true)
	}

	// 5. Matching walnut side magazine table with chrome legs & stacked grooming magazines.
	tx := sofaCenterX + sofaW*0.50 + tableW*0.55
	tableH := seatY + cushH + 0.06
	bs.walnut.AddBox(tx-tableW*0.48, tableH-0.032, -d*0.32, tx+tableW*0.48, tableH, d*0.32)
	bs.walnut.AddBox(tx-tableW*0.42, legH+0.04, -d*0.26, tx+tableW*0.42, legH+0.065, d*0.26)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.chrome.AddCylinder(tx+sx*(tableW*0.40), 0, sz*(d*0.25), 0.012, 0.014, tableH-0.032, 8, true, true)
		}
	}
	// Magazine stack on tabletop.
	for i := range 3 {
		my := tableH + float64(i)*0.012 + 0.006
		yaw := rng.RangeF(-0.22, 0.22)
		if i%2 == 0 {
			bs.towel.AddOrientedBox([3]float64{tx - 0.02, my, 0.02}, tableW*0.58, 0.010, 0.24, 0, yaw, 0)
		} else {
			bs.redStripe.AddOrientedBox([3]float64{tx + 0.01, my, -0.01}, tableW*0.56, 0.010, 0.23, 0, yaw, 0)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 6: shampoo-basin (Backwash reclining chair & ceramic shampoo sink)
// -----------------------------------------------------------------------------

func brbrBuildShampooBasin(bs *brbrBuilderSet, w, d, h float64, rng *brbrRNG) {
	// 1. Sleek walnut & chrome backwash cabinet pedestal at the rear (-Z).
	cabW := w * 0.76
	cabZ0 := -d * 0.48
	cabZ1 := -d * 0.04
	cabH := h * 0.74
	bs.walnut.AddBox(-cabW*0.5, 0, cabZ0, cabW*0.5, cabH, cabZ1)
	bs.chrome.AddBox(-cabW*0.52, 0, cabZ0-0.01, cabW*0.52, 0.04, cabZ1+0.01)

	// 2. Deep tilting white ceramic shampoo sink basin perched on the rear pedestal.
	bowlY := cabH + 0.04
	bowlZ := (cabZ0 + cabZ1) * 0.5
	bowlR := min(w*0.36, 0.27)
	// Outer sculpted ceramic bowl shell (stepped tapered bowl + rim).
	bs.ceramic.AddCylinder(0, bowlY-0.08, bowlZ, bowlR*0.62, bowlR*0.95, 0.15, 22, true, false)
	bs.ceramic.AddInside(0, bowlY-0.03, bowlZ, bowlR*0.68, bowlR*0.83, 0.098, 22, false)
	bs.ceramic.AddFlatRing([3]float64{0, bowlY + 0.08, bowlZ}, bowlR*0.80, bowlR*1.02, 0.032, 22, 0, 0, 0)
	// Recessed bowl floor & chrome drain strainer.
	bs.ceramic.AddCylinder(0, bowlY-0.04, bowlZ, bowlR*0.78, bowlR*0.78, 0.02, 20, true, true)
	bs.chrome.AddCylinder(0, bowlY-0.02, bowlZ, 0.026, 0.026, 0.008, 12, true, true)
	// Contoured soft vinyl neck rest pad on the front (+Z) lip of the ceramic basin.
	bs.vinyl.AddOrientedBox([3]float64{0, bowlY + 0.095, bowlZ + bowlR*0.92}, 0.18, 0.042, 0.068, -0.15, 0, 0)

	// Chrome mixing valve, handheld sprayer nozzle & arched hose at the back of the basin.
	bs.chrome.AddCylinder(0.09, bowlY+0.07, bowlZ-bowlR*0.72, 0.018, 0.014, 0.065, 10, true, true)
	bs.chrome.AddCylinderBetween([3]float64{0.09, bowlY + 0.13, bowlZ - bowlR*0.72}, [3]float64{0.09, bowlY + 0.15, bowlZ - bowlR*0.52}, 0.008, 0.008, 8, true, true)
	bs.chrome.AddCylinder(-0.09, bowlY+0.07, bowlZ-bowlR*0.72, 0.020, 0.024, 0.055, 10, true, true)
	bs.chrome.AddCylinderBetween([3]float64{-0.09, bowlY + 0.125, bowlZ - bowlR*0.72}, [3]float64{-0.07, bowlY + 0.16, bowlZ - bowlR*0.48}, 0.013, 0.022, 10, true, true)

	// Rear shampoo & conditioner bottles tucked on a narrow chrome ledge behind the bowl.
	brbrAddTonicBottle(bs, [3]float64{-0.16, cabH, cabZ0 + 0.06}, 0.026, 0.17, true)
	brbrAddTonicBottle(bs, [3]float64{0.16, cabH, cabZ0 + 0.06}, 0.026, 0.155, false)

	// 3. Reclining upholstered shampoo lounge chair extending forward (+Z).
	seatW := w * 0.72
	chairZ := d * 0.16
	seatY := 0.44
	// Heavy chrome pedestal base under chair seat.
	bs.chrome.AddBox(-seatW*0.36, 0, chairZ-0.16, seatW*0.36, 0.035, chairZ+0.20)
	bs.chrome.AddCylinder(0, 0.035, chairZ+0.02, 0.08, 0.07, seatY-0.05, 16, false, true)

	// Reclined seat cushion, angled backrest meeting the basin neck rest, and extended calf/leg rest.
	bs.vinyl.AddOrientedBox([3]float64{0, seatY + 0.05, chairZ}, seatW, 0.13, 0.50, -0.10, 0, 0)
	bs.vinyl.AddOrientedBox([3]float64{0, seatY + 0.24, chairZ - 0.30}, seatW*0.96, 0.42, 0.11, -0.58, 0, 0)
	// Extended leg rest cushion sloping downward toward +Z.
	bs.vinyl.AddOrientedBox([3]float64{0, seatY - 0.06, chairZ + 0.34}, seatW*0.92, 0.10, 0.34, 0.52, 0, 0)

	// Curved chrome lounge armrests with padded vinyl tops.
	for _, sx := range []float64{-1, 1} {
		ax := sx * (seatW*0.50 + 0.045)
		bs.chrome.AddCylinderBetween([3]float64{ax, seatY + 0.02, chairZ + 0.18}, [3]float64{ax, seatY + 0.22, chairZ + 0.16}, 0.015, 0.015, 8, true, true)
		bs.chrome.AddCylinderBetween([3]float64{ax, seatY + 0.06, chairZ - 0.18}, [3]float64{ax, seatY + 0.22, chairZ - 0.16}, 0.015, 0.015, 8, true, true)
		bs.chrome.AddCylinderBetween([3]float64{ax, seatY + 0.22, chairZ - 0.20}, [3]float64{ax, seatY + 0.22, chairZ + 0.22}, 0.016, 0.016, 10, true, true)
		bs.vinyl.AddBox(ax-0.030, seatY+0.23, chairZ-0.16, ax+0.030, seatY+0.26, chairZ+0.18)
	}

	// Folded white cotton towels resting on the rear supply ledge.
	brbrAddFoldedTowelStack(bs, [3]float64{0, cabH, cabZ0 + 0.08}, 2, 0.22, 0.14, 0.036, rng)
}

// -----------------------------------------------------------------------------
// Preset 7: coat-rack (Freestanding vintage walnut & chrome barbershop coat rack)
// -----------------------------------------------------------------------------

func brbrBuildCoatRack(bs *brbrBuilderSet, w, d, h float64, rng *brbrRNG) {
	baseR := min(w, d) * 0.44
	phase := rng.RangeF(0, math.Pi*2)

	// 1. Weighted stepped chrome & dark walnut circular pedestal base with 4 scrolled feet.
	bs.chrome.AddCylinder(0, 0, 0, baseR*0.72, baseR*0.64, 0.032, 20, true, true)
	bs.walnut.AddCylinder(0, 0.032, 0, baseR*0.58, baseR*0.26, 0.068, 20, false, true)
	for i := range 4 {
		ang := phase + float64(i)*math.Pi*0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{ca * baseR * 0.24, 0.09, sa * baseR * 0.24}
		p1 := [3]float64{ca * baseR * 0.94, 0.025, sa * baseR * 0.94}
		bs.walnut.AddCylinderBetween(p0, p1, 0.022, 0.018, 10, true, true)
		bs.chrome.AddSphere([3]float64{ca * baseR * 0.96, 0.020, sa * baseR * 0.96}, 0.022, 0.020, 0.022, 6, 8)
	}

	// 2. Central turned dark walnut column with polished chrome collar rings.
	colR := 0.030
	bs.walnut.AddCylinder(0, 0.095, 0, colR*1.15, colR, h*0.42, 16, false, true)
	bs.chrome.AddCylinder(0, 0.095+h*0.42, 0, colR*1.28, colR*1.28, 0.038, 16, true, true)
	bs.walnut.AddCylinder(0, 0.133+h*0.42, 0, colR, colR*0.86, h*0.40, 16, false, true)
	bs.chrome.AddCylinder(0, 0.133+h*0.82, 0, colR*1.18, colR*0.95, 0.055, 16, true, true)

	// 3. Mid-height umbrella retainer ring & recessed chrome drip pan.
	umbY := h * 0.34
	umbR := baseR * 0.62
	bs.chrome.AddTorus([3]float64{0, umbY, 0}, umbR, 0.010, 20, 8, 0, 0, 0)
	for i := range 4 {
		ang := phase + float64(i)*math.Pi*0.5
		bs.chrome.AddCylinderBetween(
			[3]float64{0, umbY, 0},
			[3]float64{umbR * math.Cos(ang), umbY, umbR * math.Sin(ang)},
			0.008, 0.008, 6, true, true,
		)
	}
	// Lower chrome drip tray lip.
	bs.chrome.AddFlatRing([3]float64{0, 0.042, 0}, baseR*0.56, baseR*0.66, 0.026, 20, 0, 0, 0)

	// 4. Lower tier of 6 sweeping S-curved chrome coat hooks with walnut ball tips.
	lowerHookY := h * 0.78
	for i := range 6 {
		ang := phase + float64(i)*(2.0*math.Pi/6.0)
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{ca * colR, lowerHookY, sa * colR}
		p1 := [3]float64{ca * 0.12, lowerHookY + 0.03, sa * 0.12}
		p2 := [3]float64{ca * 0.17, lowerHookY + 0.11, sa * 0.17}
		bs.chrome.AddCylinderBetween(p0, p1, 0.009, 0.008, 8, true, true)
		bs.chrome.AddCylinderBetween(p1, p2, 0.008, 0.007, 8, true, true)
		bs.walnut.AddSphere(p2, 0.018, 0.018, 0.018, 6, 8)
	}

	// 5. Upper crown tier of 4 tall bentwood hat hooks & turned chrome spire finial.
	upperHookY := h * 0.88
	for i := range 4 {
		ang := phase + math.Pi*0.25 + float64(i)*math.Pi*0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{ca * colR * 0.9, upperHookY, sa * colR * 0.9}
		p1 := [3]float64{ca * 0.14, upperHookY + 0.06, sa * 0.14}
		p2 := [3]float64{ca * 0.19, min(h-0.03, upperHookY+0.17), sa * 0.19}
		bs.chrome.AddCylinderBetween(p0, p1, 0.010, 0.009, 8, true, true)
		bs.chrome.AddCylinderBetween(p1, p2, 0.009, 0.008, 8, true, true)
		bs.chrome.AddSphere(p2, 0.020, 0.020, 0.020, 8, 10)
	}
	// Top finial spire.
	bs.chrome.AddSphere([3]float64{0, h - 0.035, 0}, 0.030, 0.035, 0.030, 8, 12)

	// 6. Classic furled gentleman's umbrella leaning inside the umbrella ring & folded barber cape on one hook.
	umbAng := phase + 0.65
	uaX, uaZ := math.Cos(umbAng), math.Sin(umbAng)
	umbBot := [3]float64{uaX * baseR * 0.34, 0.045, uaZ * baseR * 0.34}
	umbTop := [3]float64{uaX * baseR * 0.56, umbY + 0.28, uaZ * baseR * 0.56}
	bs.chrome.AddCylinderBetween(umbBot, umbTop, 0.006, 0.006, 6, true, true)
	bs.vinyl.AddCylinderBetween(
		[3]float64{uaX * baseR * 0.38, 0.14, uaZ * baseR * 0.38},
		[3]float64{uaX * baseR * 0.52, umbY + 0.14, uaZ * baseR * 0.52},
		0.012, 0.024, 10, true, true,
	)
	bs.walnut.AddSphere(umbTop, 0.020, 0.016, 0.020, 6, 8)
	// Folded white barber cape/towel draped from the first lower coat hook.
	hookAng := phase
	bs.towel.AddOrientedBox([3]float64{math.Cos(hookAng) * 0.17, lowerHookY - 0.02, math.Sin(hookAng) * 0.17}, 0.045, 0.26, 0.14, 0, -hookAng, 0)
}

// -----------------------------------------------------------------------------
// Preset 8: classic-barbershop (Assembled parlor diorama combining all props)
// -----------------------------------------------------------------------------

func brbrBuildClassicBarbershop(bs *brbrBuilderSet, w, d, h float64, rng *brbrRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	floorH := 0.12

	// 1. Classic parlor checkered tile floor plinth (alternating parlor_tile & white_ceramic).
	bs.walnut.AddBox(-halfW, 0, -halfD, halfW, floorH-0.02, halfD)
	cols := 8
	rows := 6
	tileW := w / float64(cols)
	tileD := d / float64(rows)
	for ix := range cols {
		for iz := range rows {
			x0 := -halfW + float64(ix)*tileW
			z0 := -halfD + float64(iz)*tileD
			if (ix+iz)%2 == 0 {
				bs.ceramic.AddBox(x0, floorH-0.02, z0, x0+tileW, floorH, z0+tileD)
			} else {
				bs.tile.AddBox(x0, floorH-0.02, z0, x0+tileW, floorH, z0+tileD)
			}
		}
	}

	// 2. Back parlor wainscoting wall (dark walnut lower paneling + plaster upper wall + crown molding).
	wallT := 0.16
	wallZ := -halfD + wallT
	wainscotH := floorH + 1.08
	bs.walnut.AddBox(-halfW, floorH, -halfD, halfW, wainscotH, wallZ)
	bs.tile.AddBox(-halfW, wainscotH, -halfD, halfW, h-0.14, wallZ-0.02)
	// Chair rail & top crown molding.
	bs.walnut.AddBox(-halfW, wainscotH-0.02, -halfD, halfW, wainscotH+0.04, wallZ+0.03)
	bs.walnut.AddBox(-halfW, h-0.14, -halfD, halfW, h, wallZ+0.06)

	// Left return wall section framing the waiting area & entrance column for the barber pole.
	leftWallX := -halfW + wallT
	bs.walnut.AddBox(-halfW, floorH, -halfD, leftWallX, wainscotH, halfD-0.40)
	bs.tile.AddBox(-halfW, wainscotH, -halfD, leftWallX-0.02, h-0.14, halfD-0.40)
	bs.walnut.AddBox(-halfW, h-0.14, -halfD, leftWallX+0.06, h, halfD-0.36)

	// Entrance pilaster column at front-left (+Z, -X) hosting the glowing striped barber pole.
	bs.walnut.AddBox(-halfW, floorH, halfD-0.42, -halfW+0.34, h, halfD)

	// 3. Twin mirror-station units along the back wall.
	for _, mx := range []float64{-1.25, 0.85} {
		var station brbrBuilderSet
		brbrBuildMirrorStation(&station, 1.48, 0.56, 2.12, rng)
		brbrAppendSet(bs, &station, [3]float64{mx, floorH, wallZ + 0.28}, 0, 0, 0, 1.0)
	}

	// 4. Twin chrome swivel barber-chair units positioned in front of the mirror stations.
	for i, cx := range []float64{-1.25, 0.85} {
		var chair brbrBuilderSet
		brbrBuildBarberChair(&chair, 0.78, 1.08, 1.18, rng)
		yaw := 0.14
		if i == 1 {
			yaw = -0.18
		}
		brbrAppendSet(bs, &chair, [3]float64{cx, floorH, wallZ + 1.45}, 0, yaw, 0, 1.0)
	}

	// 5. Hot towel-warmer perched on a dark walnut side console between the two mirror stations.
	consoleX := -0.20
	consoleH := 0.84
	bs.walnut.AddBox(consoleX-0.28, floorH, wallZ, consoleX+0.28, floorH+consoleH, wallZ+0.46)
	bs.ceramic.AddBox(consoleX-0.30, floorH+consoleH, wallZ, consoleX+0.30, floorH+consoleH+0.03, wallZ+0.48)
	var warmer brbrBuilderSet
	brbrBuildTowelWarmer(&warmer, 0.48, 0.40, 0.62, rng)
	brbrAppendSet(bs, &warmer, [3]float64{consoleX, floorH + consoleH + 0.03, wallZ + 0.24}, 0, 0, 0, 1.0)

	// 6. Backwash shampoo-basin station on the right wing of the shop.
	var shampoo brbrBuilderSet
	brbrBuildShampooBasin(&shampoo, 0.78, 1.48, 1.02, rng)
	brbrAppendSet(bs, &shampoo, [3]float64{halfW - 0.68, floorH, wallZ + 0.86}, 0, 0, 0, 1.0)

	// 7. Tufted waiting-sofa positioned along the left return wall.
	var sofa brbrBuilderSet
	brbrBuildWaitingSofa(&sofa, 2.15, 0.86, 0.94, rng)
	brbrAppendSet(bs, &sofa, [3]float64{leftWallX + 0.48, floorH, 0.55}, 0, math.Pi*0.5, 0, 1.0)

	// 8. Vintage coat-rack standing beside the waiting sofa near the shop entrance.
	var rack brbrBuilderSet
	brbrBuildCoatRack(&rack, 0.56, 0.56, 1.84, rng)
	brbrAppendSet(bs, &rack, [3]float64{leftWallX + 0.52, floorH, halfD - 0.68}, 0, 0.35, 0, 1.0)

	// 9. Iconic illuminated barber-pole mounted on the front-left entrance pilaster.
	var pole brbrBuilderSet
	brbrBuildBarberPole(&pole, 0.34, 0.40, 1.05, rng)
	brbrAppendSet(bs, &pole, [3]float64{-halfW + 0.17, floorH + 1.18, halfD + 0.14}, 0, 0, 0, 1.0)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with warm parlor lighting
// -----------------------------------------------------------------------------

// BuildBarbershopSceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated barbershop prop GLB asset under style-matched parlor lighting.
func BuildBarbershopSceneDoc(glbRelPath string, report BarbershopReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.8, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.8, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.8, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(1.8, radius*2.45)

	az := 0.52
	el := 0.22
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.85, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := brbrLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := brbrResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = brbrResolveStyle(DefaultBarbershopStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(180.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.05)
	fogMaxOp := float32(0.32)

	modelID := "barbershop_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    brbrRoundF32(camX),
			Y:    brbrRoundF32(camY),
			PosZ: brbrRoundF32(camZ),
			RotX: brbrRoundF32(camPitch),
			RotY: brbrRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "parlor_key_light",
			Name: "Parlor Key Light",
			X:    brbrRoundF32(cx - dist*0.58),
			Y:    brbrRoundF32(cy + dist*1.05),
			PosZ: brbrRoundF32(cz + dist*0.64),
			RotX: -0.60,
			RotY: -0.58,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "vanity_fill_light",
			Name: "Vanity Fill Light",
			X:    brbrRoundF32(cx + spanX*0.72),
			Y:    brbrRoundF32(max(1.6, spanY*0.86)),
			PosZ: brbrRoundF32(cz + spanZ*0.54),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     brbrRoundF32(max(12.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Barbershop " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Barbershop - " + report.Type,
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

// BuildBarbershopSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated barbershop prop asset.
func BuildBarbershopSceneYAML(glbRelPath string, report BarbershopReport) ([]byte, error) {
	doc := BuildBarbershopSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate barbershop scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode barbershop scene: %w", err)
	}
	return raw, nil
}

func brbrLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(brbrClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func brbrRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
