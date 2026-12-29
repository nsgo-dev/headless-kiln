package sceneprop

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

// Supported procedural aviation hangar, maintenance bay, tow tractor, and runway-support prop presets for BuildHangar.
const (
	HangarTypeTrussBay       = "truss-bay"
	HangarTypeBoardingStairs = "boarding-stairs"
	HangarTypeTowTug         = "tow-tug"
	HangarTypeEngineStand    = "engine-stand"
	HangarTypeGPUCart        = "gpu-cart"
	HangarTypeToolChest      = "tool-chest"
	HangarTypeFuelBowser     = "fuel-bowser"
	HangarTypeHangarBay      = "hangar-bay"
)

// Supported material and lighting styles for BuildHangar.
const (
	HangarStyleAirbaseOlive = "airbase-olive"
	HangarStyleCivilWhite   = "civil-white"
	HangarStyleCarrierGray  = "carrier-gray"
	HangarStyleScifiAlloy   = "scifi-alloy"
)

// Defaults for procedural aviation hangar prop generation.
const (
	DefaultHangarType  = HangarTypeTrussBay
	DefaultHangarStyle = HangarStyleAirbaseOlive
	DefaultHangarSeed  = int64(1)
)

// HangarTypes returns all 8 supported hangar prop presets in canonical order.
func HangarTypes() []string {
	return []string{
		HangarTypeTrussBay,
		HangarTypeBoardingStairs,
		HangarTypeTowTug,
		HangarTypeEngineStand,
		HangarTypeGPUCart,
		HangarTypeToolChest,
		HangarTypeFuelBowser,
		HangarTypeHangarBay,
	}
}

// HangarStyles returns all 4 supported hangar material and lighting styles in canonical order.
func HangarStyles() []string {
	return []string{
		HangarStyleAirbaseOlive,
		HangarStyleCivilWhite,
		HangarStyleCarrierGray,
		HangarStyleScifiAlloy,
	}
}

// HangarOptions configures procedural aviation hangar and flight-line maintenance
// prop generation. Generated assets rest flush on y = 0 with deterministic
// geometry, clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type HangarOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// HangarReport summarizes a generated procedural hangar prop asset.
type HangarReport struct {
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

type hngrDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func hngrDefaultDims(preset string) (hngrDefaults, bool) {
	switch preset {
	case HangarTypeTrussBay:
		return hngrDefaults{Width: 12.0, Depth: 8.40, Height: 6.40}, true
	case HangarTypeBoardingStairs:
		return hngrDefaults{Width: 2.10, Depth: 4.80, Height: 3.45}, true
	case HangarTypeTowTug:
		return hngrDefaults{Width: 2.25, Depth: 4.60, Height: 1.95}, true
	case HangarTypeEngineStand:
		return hngrDefaults{Width: 2.40, Depth: 3.20, Height: 2.35}, true
	case HangarTypeGPUCart:
		return hngrDefaults{Width: 1.55, Depth: 2.75, Height: 1.65}, true
	case HangarTypeToolChest:
		return hngrDefaults{Width: 1.65, Depth: 0.78, Height: 1.85}, true
	case HangarTypeFuelBowser:
		return hngrDefaults{Width: 2.05, Depth: 4.20, Height: 2.05}, true
	case HangarTypeHangarBay:
		return hngrDefaults{Width: 14.4, Depth: 12.6, Height: 6.60}, true
	default:
		return hngrDefaults{}, false
	}
}

type hngrStyleSpec struct {
	steelRGB      [3]float32
	steelRough    float32
	steelMetal    float32
	yellowRGB     [3]float32
	aluminumRGB   [3]float32
	aluminumRough float32
	aluminumMetal float32
	rubberRGB     [3]float32
	claddingRGB   [3]float32
	claddingRough float32
	claddingMetal float32
	crimsonRGB    [3]float32
	concreteRGB   [3]float32
	darkSteelRGB  [3]float32
	glassRGB      [3]float32
	bayLightRGB   [3]float32
	bayLightGain  float32
	beaconRGB     [3]float32
	beaconGain    float32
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

func hngrResolveStyle(name string) (string, hngrStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultHangarStyle
	}
	switch s {
	case HangarStyleAirbaseOlive:
		return s, hngrStyleSpec{
			steelRGB:      [3]float32{0.58, 0.60, 0.59},
			steelRough:    0.36,
			steelMetal:    0.85,
			yellowRGB:     [3]float32{0.92, 0.70, 0.12},
			aluminumRGB:   [3]float32{0.78, 0.80, 0.82},
			aluminumRough: 0.25,
			aluminumMetal: 0.92,
			rubberRGB:     [3]float32{0.10, 0.10, 0.11},
			claddingRGB:   [3]float32{0.31, 0.35, 0.26},
			claddingRough: 0.52,
			claddingMetal: 0.42,
			crimsonRGB:    [3]float32{0.68, 0.11, 0.12},
			concreteRGB:   [3]float32{0.46, 0.45, 0.43},
			darkSteelRGB:  [3]float32{0.19, 0.21, 0.22},
			glassRGB:      [3]float32{0.36, 0.50, 0.56},
			bayLightRGB:   [3]float32{1.00, 0.88, 0.64},
			bayLightGain:  4.2,
			beaconRGB:     [3]float32{1.00, 0.54, 0.08},
			beaconGain:    5.0,
			skyZenith:     "#2b3e56",
			skyHorizon:    "#7a8896",
			skyGround:     "#2a2c29",
			fogColor:      "#68727c",
			keyHex:        "#ffe9c8",
			fillHex:       "#82a2c4",
			ambientHex:    "#4a504c",
			keyIntensity:  2.35,
			fillIntensity: 0.90,
			ambientInt:    0.38,
			iblInt:        0.54,
			fogDensity:    0.0018,
		}, nil
	case HangarStyleCivilWhite:
		return s, hngrStyleSpec{
			steelRGB:      [3]float32{0.72, 0.75, 0.78},
			steelRough:    0.30,
			steelMetal:    0.88,
			yellowRGB:     [3]float32{0.96, 0.74, 0.10},
			aluminumRGB:   [3]float32{0.85, 0.87, 0.89},
			aluminumRough: 0.20,
			aluminumMetal: 0.94,
			rubberRGB:     [3]float32{0.11, 0.11, 0.12},
			claddingRGB:   [3]float32{0.84, 0.86, 0.88},
			claddingRough: 0.38,
			claddingMetal: 0.36,
			crimsonRGB:    [3]float32{0.78, 0.12, 0.14},
			concreteRGB:   [3]float32{0.58, 0.58, 0.57},
			darkSteelRGB:  [3]float32{0.22, 0.25, 0.29},
			glassRGB:      [3]float32{0.42, 0.62, 0.74},
			bayLightRGB:   [3]float32{0.96, 0.98, 1.00},
			bayLightGain:  4.4,
			beaconRGB:     [3]float32{1.00, 0.58, 0.10},
			beaconGain:    4.8,
			skyZenith:     "#2e62a4",
			skyHorizon:    "#adc6df",
			skyGround:     "#52565c",
			fogColor:      "#9eb4ca",
			keyHex:        "#fff7eb",
			fillHex:       "#9ec4eb",
			ambientHex:    "#606a78",
			keyIntensity:  2.55,
			fillIntensity: 1.05,
			ambientInt:    0.44,
			iblInt:        0.64,
			fogDensity:    0.0012,
		}, nil
	case HangarStyleCarrierGray:
		return s, hngrStyleSpec{
			steelRGB:      [3]float32{0.46, 0.50, 0.54},
			steelRough:    0.40,
			steelMetal:    0.84,
			yellowRGB:     [3]float32{0.94, 0.72, 0.08},
			aluminumRGB:   [3]float32{0.72, 0.75, 0.78},
			aluminumRough: 0.28,
			aluminumMetal: 0.90,
			rubberRGB:     [3]float32{0.09, 0.09, 0.10},
			claddingRGB:   [3]float32{0.39, 0.43, 0.47},
			claddingRough: 0.48,
			claddingMetal: 0.52,
			crimsonRGB:    [3]float32{0.66, 0.10, 0.11},
			concreteRGB:   [3]float32{0.34, 0.36, 0.39},
			darkSteelRGB:  [3]float32{0.16, 0.18, 0.21},
			glassRGB:      [3]float32{0.32, 0.48, 0.58},
			bayLightRGB:   [3]float32{0.88, 0.94, 1.00},
			bayLightGain:  4.5,
			beaconRGB:     [3]float32{1.00, 0.46, 0.06},
			beaconGain:    5.2,
			skyZenith:     "#1c2c3e",
			skyHorizon:    "#586a7c",
			skyGround:     "#20252b",
			fogColor:      "#4c5c6c",
			keyHex:        "#e4eef8",
			fillHex:       "#6c8fb0",
			ambientHex:    "#384452",
			keyIntensity:  2.20,
			fillIntensity: 0.95,
			ambientInt:    0.36,
			iblInt:        0.50,
			fogDensity:    0.0024,
		}, nil
	case HangarStyleScifiAlloy:
		return s, hngrStyleSpec{
			steelRGB:      [3]float32{0.34, 0.39, 0.46},
			steelRough:    0.26,
			steelMetal:    0.92,
			yellowRGB:     [3]float32{0.96, 0.62, 0.10},
			aluminumRGB:   [3]float32{0.80, 0.86, 0.92},
			aluminumRough: 0.18,
			aluminumMetal: 0.96,
			rubberRGB:     [3]float32{0.08, 0.09, 0.11},
			claddingRGB:   [3]float32{0.20, 0.25, 0.33},
			claddingRough: 0.34,
			claddingMetal: 0.68,
			crimsonRGB:    [3]float32{0.76, 0.14, 0.18},
			concreteRGB:   [3]float32{0.24, 0.27, 0.31},
			darkSteelRGB:  [3]float32{0.12, 0.14, 0.18},
			glassRGB:      [3]float32{0.26, 0.66, 0.84},
			bayLightRGB:   [3]float32{0.54, 0.90, 1.00},
			bayLightGain:  5.0,
			beaconRGB:     [3]float32{1.00, 0.56, 0.12},
			beaconGain:    5.4,
			skyZenith:     "#0a101e",
			skyHorizon:    "#1e304c",
			skyGround:     "#10141c",
			fogColor:      "#18263c",
			keyHex:        "#d8ecff",
			fillHex:       "#4ea4e8",
			ambientHex:    "#243248",
			keyIntensity:  2.15,
			fillIntensity: 1.10,
			ambientInt:    0.34,
			iblInt:        0.52,
			fogDensity:    0.0028,
		}, nil
	default:
		return "", hngrStyleSpec{}, fmt.Errorf("scene: unsupported hangar style %q (want one of: %s)", name, strings.Join(HangarStyles(), ", "))
	}
}

type hngrResolvedOpts struct {
	preset  string
	style   string
	palette hngrStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims hngrDefaults
	seed    int64
}

func hngrIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func hngrResolveOptions(opts HangarOptions) (hngrResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultHangarType
	}
	defs, ok := hngrDefaultDims(preset)
	if !ok {
		return hngrResolvedOpts{}, fmt.Errorf("scene: unsupported hangar type %q (want one of: %s)", opts.Type, strings.Join(HangarTypes(), ", "))
	}

	styleName, pal, err := hngrResolveStyle(opts.Style)
	if err != nil {
		return hngrResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !hngrIsPosFinite(w) {
		return hngrResolvedOpts{}, fmt.Errorf("scene: hangar width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !hngrIsPosFinite(d) {
		return hngrResolvedOpts{}, fmt.Errorf("scene: hangar depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !hngrIsPosFinite(h) {
		return hngrResolvedOpts{}, fmt.Errorf("scene: hangar height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultHangarSeed
	}

	return hngrResolvedOpts{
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

// hngrRNG is a deterministic xorshift64* PRNG for hangar prop generation.
type hngrRNG struct {
	state uint64
}

func hngrNewRNG(seed int64) *hngrRNG {
	s := uint64(seed) ^ 0x484e475241564941
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &hngrRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *hngrRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *hngrRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *hngrRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// hngrMeshBuilder accumulates geometry for one PBR material slot.
type hngrMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type hngrBuilderSet struct {
	steel      hngrMeshBuilder
	yellow     hngrMeshBuilder
	aluminum   hngrMeshBuilder
	rubber     hngrMeshBuilder
	cladding   hngrMeshBuilder
	crimson    hngrMeshBuilder
	concrete   hngrMeshBuilder
	darkSteel  hngrMeshBuilder
	glass      hngrMeshBuilder
	bayLight   hngrMeshBuilder
	beaconGlow hngrMeshBuilder
}

func (bs *hngrBuilderSet) AllBuilders() []*hngrMeshBuilder {
	return []*hngrMeshBuilder{
		&bs.steel,
		&bs.yellow,
		&bs.aluminum,
		&bs.rubber,
		&bs.cladding,
		&bs.crimson,
		&bs.concrete,
		&bs.darkSteel,
		&bs.glass,
		&bs.bayLight,
		&bs.beaconGlow,
	}
}

func hngrClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func hngrVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func hngrVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func hngrVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func hngrVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func hngrVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func hngrVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func hngrVecNorm(a [3]float64) [3]float64 {
	l := hngrVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func hngrToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func hngrRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func hngrPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *hngrMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := hngrVecSub(c, a)
	ac := hngrVecSub(d, a)
	cr := hngrVecCross(ab, ac)
	if hngrVecLen(cr) < 1e-12 {
		return
	}
	n := hngrVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := hngrToVec3(n)
	b.Pos = append(b.Pos, hngrToVec3(a), hngrToVec3(c), hngrToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		hngrPlanarUV(a, n, uvScale),
		hngrPlanarUV(c, n, uvScale),
		hngrPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *hngrMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := hngrVecSub(c, a)
	ad := hngrVecSub(e, a)
	cr := hngrVecCross(ab, ad)
	if hngrVecLen(cr) < 1e-12 {
		cr = hngrVecCross(hngrVecSub(d, c), hngrVecSub(e, c))
		if hngrVecLen(cr) < 1e-12 {
			return
		}
	}
	n := hngrVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := hngrToVec3(n)
	b.Pos = append(b.Pos, hngrToVec3(a), hngrToVec3(c), hngrToVec3(d), hngrToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		hngrPlanarUV(a, n, uvScale),
		hngrPlanarUV(c, n, uvScale),
		hngrPlanarUV(d, n, uvScale),
		hngrPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *hngrMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *hngrMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return hngrVecAdd(center, hngrRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *hngrMeshBuilder) AddBeamBetween(a, c [3]float64, w, h float64) {
	dir := hngrVecSub(c, a)
	length := hngrVecLen(dir)
	if length < 1e-6 {
		return
	}
	fwd := hngrVecScale(dir, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(hngrVecDot(fwd, up)) > 0.96 {
		up = [3]float64{1, 0, 0}
	}
	right := hngrVecNorm(hngrVecCross(fwd, up))
	orthoUp := hngrVecNorm(hngrVecCross(right, fwd))

	hw, hh := w*0.5, h*0.5
	pt := func(base [3]float64, sx, sy float64) [3]float64 {
		return hngrVecAdd(base, hngrVecAdd(hngrVecScale(right, sx), hngrVecScale(orthoUp, sy)))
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

func (b *hngrMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

		n0 := hngrVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := hngrVecNorm([3]float64{c1 * nr, ny, s1 * nr})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		v0 := float32(0)
		v1 := float32(height)

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, hngrToVec3(p00), hngrToVec3(p01), hngrToVec3(p11), hngrToVec3(p10))
			b.Nrm = append(b.Nrm, hngrToVec3(n0), hngrToVec3(n0), hngrToVec3(n1), hngrToVec3(n1))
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

func (b *hngrMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	dir := hngrVecSub(c, a)
	length := hngrVecLen(dir)
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := hngrVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(hngrVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := hngrVecNorm(hngrVecCross(ref, axis))
	vAxis := hngrVecNorm(hngrVecCross(axis, uAxis))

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
		return hngrVecAdd(base, hngrVecAdd(hngrVecScale(uAxis, r*ca), hngrVecScale(vAxis, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := hngrVecAdd(hngrVecScale(uAxis, ca*nr), hngrVecScale(vAxis, sa*nr))
		return hngrVecNorm(hngrVecAdd(radial, hngrVecScale(axis, na)))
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
			b.Pos = append(b.Pos, hngrToVec3(p00), hngrToVec3(p10), hngrToVec3(p11), hngrToVec3(p01))
			b.Nrm = append(b.Nrm, hngrToVec3(n0), hngrToVec3(n1), hngrToVec3(n1), hngrToVec3(n0))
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

func (b *hngrMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return hngrVecNorm([3]float64{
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
				b.Pos = append(b.Pos, hngrToVec3(p00), hngrToVec3(p01), hngrToVec3(p11), hngrToVec3(p10))
				b.Nrm = append(b.Nrm,
					hngrToVec3(nrm(phi0, th0)),
					hngrToVec3(nrm(phi0, th1)),
					hngrToVec3(nrm(phi1, th1)),
					hngrToVec3(nrm(phi1, th0)),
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

func (b *hngrMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := hngrVecAdd(center, hngrRotEuler(lp, rx, ry, rz))
		n := hngrVecNorm(hngrRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, hngrToVec3(p00), hngrToVec3(p01), hngrToVec3(p11), hngrToVec3(p10))
			b.Nrm = append(b.Nrm, hngrToVec3(n00), hngrToVec3(n01), hngrToVec3(n11), hngrToVec3(n10))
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

// hngrAddWheel adds a rubber tire with a recessed steel wheel rim and center hub along the X axis.
func hngrAddWheel(bs *hngrBuilderSet, cx, cy, cz, radius, width float64) {
	hw := width * 0.5
	a := [3]float64{cx - hw, cy, cz}
	c := [3]float64{cx + hw, cy, cz}
	bs.rubber.AddCylinderBetween(a, c, radius, radius, 16, true, true)
	rimR := radius * 0.56
	bs.steel.AddCylinderBetween(
		[3]float64{cx - hw - 0.012, cy, cz},
		[3]float64{cx + hw + 0.012, cy, cz},
		rimR, rimR, 12, true, true,
	)
	hubR := radius * 0.22
	bs.darkSteel.AddCylinderBetween(
		[3]float64{cx - hw - 0.025, cy, cz},
		[3]float64{cx + hw + 0.025, cy, cz},
		hubR, hubR, 10, true, true,
	)
}

// hngrAddBeacon adds a glowing amber warning beacon on a dark steel pedestal base.
func hngrAddBeacon(bs *hngrBuilderSet, x, y, z, scale float64) {
	bs.darkSteel.AddCylinder(x, y, z, 0.075*scale, 0.068*scale, 0.055*scale, 12, true, true)
	bs.beaconGlow.AddCylinder(x, y+0.055*scale, z, 0.062*scale, 0.052*scale, 0.11*scale, 12, true, true)
	bs.beaconGlow.AddSphere([3]float64{x, y + 0.165*scale, z}, 0.052*scale, 0.036*scale, 0.052*scale, 6, 12)
}

func (b *hngrMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := hngrVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = hngrToVec3(n)
		}
	}
}

func (b *hngrMeshBuilder) InternalAppendFrom(src *hngrMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := hngrVecAdd(offset, hngrRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := hngrVecNorm(hngrRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, hngrToVec3(pr))
		b.Nrm = append(b.Nrm, hngrToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func hngrAppendSet(dst, src *hngrBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func hngrSetBoundsY(bs *hngrBuilderSet) (float64, float64) {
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

// BuildHangar generates a deterministic procedural aviation hangar, maintenance bay,
// tow tractor, or runway-support prop asset aligned flush to y = 0 with clean UVs,
// outward unit normals, tangents, and multi-material PBR slots.
func BuildHangar(opts HangarOptions) (*scenemodel.Built, HangarReport, error) {
	norm, err := hngrResolveOptions(opts)
	if err != nil {
		return nil, HangarReport{}, err
	}

	rng := hngrNewRNG(norm.seed)
	var bs hngrBuilderSet

	switch norm.preset {
	case HangarTypeTrussBay:
		hngrBuildTrussBay(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case HangarTypeBoardingStairs:
		hngrBuildBoardingStairs(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case HangarTypeTowTug:
		hngrBuildTowTug(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case HangarTypeEngineStand:
		hngrBuildEngineStand(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case HangarTypeGPUCart:
		hngrBuildGPUCart(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case HangarTypeToolChest:
		hngrBuildToolChest(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case HangarTypeFuelBowser:
		hngrBuildFuelBowser(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case HangarTypeHangarBay:
		hngrBuildHangarBay(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := hngrSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type hngrSlot struct {
		name         string
		builder      *hngrMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []hngrSlot{
		{
			name:      "galvanized_steel",
			builder:   &bs.steel,
			color:     math3d.Vec4{X: pal.steelRGB[0], Y: pal.steelRGB[1], Z: pal.steelRGB[2], W: 1.0},
			roughness: pal.steelRough,
			metallic:  pal.steelMetal,
		},
		{
			name:      "safety_yellow",
			builder:   &bs.yellow,
			color:     math3d.Vec4{X: pal.yellowRGB[0], Y: pal.yellowRGB[1], Z: pal.yellowRGB[2], W: 1.0},
			roughness: 0.34,
			metallic:  0.18,
		},
		{
			name:      "aircraft_aluminum",
			builder:   &bs.aluminum,
			color:     math3d.Vec4{X: pal.aluminumRGB[0], Y: pal.aluminumRGB[1], Z: pal.aluminumRGB[2], W: 1.0},
			roughness: pal.aluminumRough,
			metallic:  pal.aluminumMetal,
		},
		{
			name:      "tire_rubber",
			builder:   &bs.rubber,
			color:     math3d.Vec4{X: pal.rubberRGB[0], Y: pal.rubberRGB[1], Z: pal.rubberRGB[2], W: 1.0},
			roughness: 0.86,
			metallic:  0.02,
		},
		{
			name:      "corrugated_cladding",
			builder:   &bs.cladding,
			color:     math3d.Vec4{X: pal.claddingRGB[0], Y: pal.claddingRGB[1], Z: pal.claddingRGB[2], W: 1.0},
			roughness: pal.claddingRough,
			metallic:  pal.claddingMetal,
		},
		{
			name:      "crimson_enamel",
			builder:   &bs.crimson,
			color:     math3d.Vec4{X: pal.crimsonRGB[0], Y: pal.crimsonRGB[1], Z: pal.crimsonRGB[2], W: 1.0},
			roughness: 0.20,
			metallic:  0.22,
		},
		{
			name:      "apron_concrete",
			builder:   &bs.concrete,
			color:     math3d.Vec4{X: pal.concreteRGB[0], Y: pal.concreteRGB[1], Z: pal.concreteRGB[2], W: 1.0},
			roughness: 0.88,
			metallic:  0.02,
		},
		{
			name:      "dark_steel",
			builder:   &bs.darkSteel,
			color:     math3d.Vec4{X: pal.darkSteelRGB[0], Y: pal.darkSteelRGB[1], Z: pal.darkSteelRGB[2], W: 1.0},
			roughness: 0.42,
			metallic:  0.80,
		},
		{
			name:         "cab_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.36},
			roughness:    0.06,
			metallic:     0.08,
			transmission: 0.72,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "bay_light",
			builder:   &bs.bayLight,
			color:     math3d.Vec4{X: pal.bayLightRGB[0], Y: pal.bayLightRGB[1], Z: pal.bayLightRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.bayLightRGB[0] * pal.bayLightGain,
				Y: pal.bayLightRGB[1] * pal.bayLightGain,
				Z: pal.bayLightRGB[2] * pal.bayLightGain,
			},
		},
		{
			name:      "amber_beacon",
			builder:   &bs.beaconGlow,
			color:     math3d.Vec4{X: pal.beaconRGB[0], Y: pal.beaconRGB[1], Z: pal.beaconRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.beaconRGB[0] * pal.beaconGain,
				Y: pal.beaconRGB[1] * pal.beaconGain,
				Z: pal.beaconRGB[2] * pal.beaconGain,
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
			return nil, HangarReport{}, fmt.Errorf("scene: hangar %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, HangarReport{}, fmt.Errorf("scene: hangar %q produced no geometry", norm.preset)
	}

	nodeName := "hangar_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, HangarReport{}, err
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

	report := HangarReport{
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
// 1. truss-bay: Structural aviation hangar bay frame with Warren roof truss
// -----------------------------------------------------------------------------

func hngrBuildTrussBay(bs *hngrBuilderSet, w, d, h float64, rng *hngrRNG) {
	hw := w * 0.5
	hd := d * 0.5
	slabH := 0.16

	// Concrete hangar apron slab with painted yellow centerline and bay boundary stripes.
	bs.concrete.AddBox(-hw, 0, -hd, hw, slabH, hd)
	bs.yellow.AddBox(-0.14, slabH, -hd+0.20, 0.14, slabH+0.008, hd-0.20)
	for _, sx := range []float64{-hw + 0.95, hw - 0.95} {
		bs.yellow.AddBox(sx-0.08, slabH, -hd+0.20, sx+0.08, slabH+0.008, hd-0.20)
	}
	// Threshold hazard dashes along front apron edge.
	for i := -4; i <= 4; i++ {
		cx := float64(i) * (w * 0.095)
		bs.yellow.AddBox(cx-0.28, slabH, hd-0.42, cx+0.28, slabH+0.008, hd-0.22)
	}

	// Three structural portal frames along Z.
	eaveY := h * 0.72
	ridgeY := h
	trussDepth := 0.68
	colX := hw - 0.34
	zFrames := []float64{-hd + 0.45, 0, hd - 0.45}

	for _, zf := range zFrames {
		for _, side := range []float64{-1, 1} {
			cx := side * colX
			// Concrete pedestal and bolted steel base plate.
			bs.darkSteel.AddBox(cx-0.30, slabH, zf-0.28, cx+0.30, slabH+0.08, zf+0.28)
			// Safety-yellow column bumper guard at base.
			bs.yellow.AddBox(cx-0.26, slabH+0.08, zf-0.24, cx+0.26, slabH+1.15, zf+0.24)
			// Galvanized I-beam column (web + outer/inner flanges).
			bs.steel.AddBox(cx-0.06, slabH+0.08, zf-0.16, cx+0.06, eaveY, zf+0.16)
			bs.steel.AddBox(cx-0.20, slabH+0.08, zf-0.18, cx-0.13, eaveY, zf+0.18)
			bs.steel.AddBox(cx+0.13, slabH+0.08, zf-0.18, cx+0.20, eaveY, zf+0.18)
			// Knee brace from column to lower truss chord.
			bs.steel.AddBeamBetween(
				[3]float64{cx, eaveY - 1.15, zf},
				[3]float64{cx - side*1.35, eaveY, zf},
				0.10, 0.10,
			)
		}

		// Pitched Warren roof truss: bottom horizontal chord + two sloped top chords + diagonal web.
		leftBot := [3]float64{-colX, eaveY, zf}
		rightBot := [3]float64{colX, eaveY, zf}
		bs.steel.AddBeamBetween(leftBot, rightBot, 0.14, 0.14)

		leftTop := [3]float64{-colX, eaveY + trussDepth, zf}
		midTop := [3]float64{0, ridgeY, zf}
		rightTop := [3]float64{colX, eaveY + trussDepth, zf}
		bs.steel.AddBeamBetween(leftTop, midTop, 0.16, 0.16)
		bs.steel.AddBeamBetween(midTop, rightTop, 0.16, 0.16)

		// Diagonal Warren truss members and verticals.
		nSegs := 8
		topYAt := func(x float64) float64 {
			t := 1.0 - math.Abs(x)/colX
			return eaveY + trussDepth + t*(ridgeY-(eaveY+trussDepth))
		}
		for i := range nSegs {
			x0 := -colX + (2.0*colX)*float64(i)/float64(nSegs)
			x1 := -colX + (2.0*colX)*float64(i+1)/float64(nSegs)
			xm := 0.5 * (x0 + x1)
			bs.steel.AddBeamBetween([3]float64{x0, eaveY, zf}, [3]float64{xm, topYAt(xm), zf}, 0.08, 0.08)
			bs.steel.AddBeamBetween([3]float64{xm, topYAt(xm), zf}, [3]float64{x1, eaveY, zf}, 0.08, 0.08)
			if i > 0 {
				bs.steel.AddBeamBetween([3]float64{x0, eaveY, zf}, [3]float64{x0, topYAt(x0), zf}, 0.07, 0.07)
			}
		}
	}

	// Longitudinal roof purlins and corrugated roof panels.
	nPurlins := 5
	for side := range 2 {
		s := -1.0
		if side == 1 {
			s = 1.0
		}
		for p := range nPurlins {
			t := float64(p) / float64(nPurlins-1)
			x := s * colX * (1.0 - t)
			y := eaveY + trussDepth + t*(ridgeY-(eaveY+trussDepth)) + 0.08
			bs.steel.AddBox(x-0.06, y-0.05, -hd, x+0.06, y+0.05, hd)
		}
		// Sloped corrugated roof deck strip with ribs.
		p0 := [3]float64{s * (colX + 0.18), eaveY + trussDepth + 0.06, 0}
		p1 := [3]float64{0, ridgeY + 0.12, 0}
		mid := hngrVecScale(hngrVecAdd(p0, p1), 0.5)
		span := hngrVecLen(hngrVecSub(p1, p0))
		slopeAng := math.Atan2(p1[1]-p0[1], p1[0]-p0[0])
		if s < 0 {
			bs.cladding.AddOrientedBox(mid, [3]float64{span, 0.07, d + 0.16}, 0, 0, slopeAng)
		} else {
			bs.cladding.AddOrientedBox(mid, [3]float64{span, 0.07, d + 0.16}, 0, 0, slopeAng-math.Pi)
		}
	}

	// Corrugated side wall cladding with vertical ribs and upper daylight clerestory glazing.
	for _, side := range []float64{-1, 1} {
		wx := side * (hw - 0.08)
		bs.cladding.AddBox(wx-0.05, slabH, -hd, wx+0.05, eaveY-0.95, hd)
		// Corrugation ribs along side wall.
		nRibs := 14
		for r := range nRibs {
			rz := -hd + 0.25 + (d-0.50)*float64(r)/float64(nRibs-1)
			bs.cladding.AddBox(wx-0.08, slabH+0.05, rz-0.05, wx+0.08, eaveY-0.98, rz+0.05)
		}
		// Translucent clerestory window strip under the eaves.
		bs.glass.AddBox(wx-0.03, eaveY-0.92, -hd+0.15, wx+0.03, eaveY-0.12, hd-0.15)
		// Steel eave girt and crane rail.
		bs.steel.AddBox(wx-0.14, eaveY-0.12, -hd, wx+0.14, eaveY+0.06, hd)
		railX := side * (colX - 0.34)
		bs.yellow.AddBox(railX-0.08, eaveY-1.35, -hd+0.20, railX+0.08, eaveY-1.15, hd-0.20)
	}

	// Overhead traveling gantry crane bridge beam.
	craneZ := rng.RangeF(-1.1, 1.1)
	bs.yellow.AddBox(-colX+0.22, eaveY-1.14, craneZ-0.18, colX-0.22, eaveY-0.78, craneZ+0.18)
	// Hoist trolley box + hook cable.
	hoistX := rng.RangeF(-1.6, 1.6)
	bs.darkSteel.AddBox(hoistX-0.36, eaveY-1.32, craneZ-0.26, hoistX+0.36, eaveY-1.02, craneZ+0.26)
	bs.steel.AddCylinder(hoistX, eaveY-2.25, craneZ, 0.018, 0.018, 0.94, 8, true, true)
	bs.yellow.AddBox(hoistX-0.12, eaveY-2.42, craneZ-0.08, hoistX+0.12, eaveY-2.24, craneZ+0.08)

	// Glowing overhead high-bay light fixtures suspended from the trusses.
	for _, lz := range []float64{-hd * 0.45, hd * 0.45} {
		for _, lx := range []float64{-w * 0.24, 0, w * 0.24} {
			bs.darkSteel.AddBox(lx-0.38, eaveY-0.22, lz-0.22, lx+0.38, eaveY-0.06, lz+0.22)
			bs.bayLight.AddBox(lx-0.34, eaveY-0.26, lz-0.18, lx+0.34, eaveY-0.20, lz+0.18)
		}
	}

	// Red fire-extinguisher / alarm cabinets mounted on front columns + amber entrance beacons.
	for _, side := range []float64{-1, 1} {
		cx := side * (colX - 0.24)
		bs.crimson.AddBox(cx-0.14, slabH+1.22, hd-0.64, cx+0.14, slabH+1.82, hd-0.28)
		hngrAddBeacon(bs, side*(colX+0.02), eaveY+0.06, hd-0.45, 1.35)
	}
}

// -----------------------------------------------------------------------------
// 2. boarding-stairs: Mobile aircraft passenger/crew boarding stairs
// -----------------------------------------------------------------------------

func hngrBuildBoardingStairs(bs *hngrBuilderSet, w, d, h float64, rng *hngrRNG) {
	hw := w * 0.5
	hd := d * 0.5
	wheelR := 0.24
	chassisY := wheelR + 0.06

	// Heavy steel wheeled base chassis frame.
	bs.darkSteel.AddBox(-hw+0.12, chassisY, -hd+0.25, hw-0.12, chassisY+0.18, hd-0.35)
	bs.yellow.AddBox(-hw+0.08, chassisY+0.02, -hd+0.20, hw-0.08, chassisY+0.16, -hd+0.32)
	bs.yellow.AddBox(-hw+0.08, chassisY+0.02, hd-0.42, hw-0.08, chassisY+0.16, hd-0.28)

	// Four rubber tires + axles.
	for _, wz := range []float64{-hd + 0.85, hd - 0.95} {
		bs.darkSteel.AddCylinderBetween([3]float64{-hw + 0.08, wheelR, wz}, [3]float64{hw - 0.08, wheelR, wz}, 0.045, 0.045, 10, true, true)
		hngrAddWheel(bs, -hw+0.14, wheelR, wz, wheelR, 0.16)
		hngrAddWheel(bs, hw-0.14, wheelR, wz, wheelR, 0.16)
	}

	// Four hydraulic stabilizer outrigger jacks at corners.
	for _, sx := range []float64{-hw + 0.10, hw - 0.10} {
		for _, sz := range []float64{-hd + 0.42, hd - 0.52} {
			bs.steel.AddCylinder(sx, 0.04, sz, 0.04, 0.04, chassisY+0.08, 10, true, true)
			bs.darkSteel.AddBox(sx-0.10, 0.0, sz-0.10, sx+0.10, 0.04, sz+0.10)
		}
	}

	// Front towbar tongue.
	towAng := rng.RangeF(-0.08, 0.08)
	bs.yellow.AddBeamBetween([3]float64{-0.22, chassisY + 0.06, hd - 0.35}, [3]float64{towAng, 0.24, hd + 0.42}, 0.05, 0.05)
	bs.yellow.AddBeamBetween([3]float64{0.22, chassisY + 0.06, hd - 0.35}, [3]float64{towAng, 0.24, hd + 0.42}, 0.05, 0.05)
	bs.darkSteel.AddTorus([3]float64{towAng, 0.24, hd + 0.48}, 0.07, 0.02, 14, 6, 0, 0, 0)

	// Top landing platform at rear (-Z) with rubber fuselage bumper.
	platY := h - 1.02
	platZ0 := -hd + 0.10
	platZ1 := -hd + 1.25
	stairW := w * 0.72
	hsw := stairW * 0.5
	bs.steel.AddBox(-hsw, platY-0.12, platZ0, hsw, platY, platZ1)
	// Non-skid rubber bumper strip along the aircraft-contact nose edge.
	bs.rubber.AddBox(-hsw-0.04, platY-0.14, platZ0-0.10, hsw+0.04, platY+0.06, platZ0+0.02)

	// Vertical rear support columns & cross-bracing under the landing platform.
	for _, sx := range []float64{-hsw + 0.06, hsw - 0.06} {
		bs.steel.AddBox(sx-0.06, chassisY+0.16, platZ0+0.10, sx+0.06, platY-0.12, platZ0+0.22)
		bs.steel.AddBox(sx-0.06, chassisY+0.16, platZ1-0.18, sx+0.06, platY-0.12, platZ1-0.06)
		bs.steel.AddBeamBetween([3]float64{sx, chassisY + 0.20, platZ0 + 0.16}, [3]float64{sx, platY - 0.16, platZ1 - 0.12}, 0.06, 0.06)
	}
	bs.steel.AddBeamBetween([3]float64{-hsw + 0.06, chassisY + 0.24, platZ0 + 0.16}, [3]float64{hsw - 0.06, platY - 0.20, platZ0 + 0.16}, 0.06, 0.06)
	bs.steel.AddBeamBetween([3]float64{hsw - 0.06, chassisY + 0.24, platZ0 + 0.16}, [3]float64{-hsw + 0.06, platY - 0.20, platZ0 + 0.16}, 0.06, 0.06)

	// Inclined twin stair stringers & steps from front (+Z) up to landing platform (-Z).
	stairStartZ := hd - 0.45
	stairEndZ := platZ1
	stairStartY := chassisY + 0.18
	stairEndY := platY

	for _, sx := range []float64{-hsw, hsw} {
		bs.cladding.AddBeamBetween(
			[3]float64{sx, stairStartY, stairStartZ},
			[3]float64{sx, stairEndY, stairEndZ},
			0.08, 0.28,
		)
		// Safety yellow side skirt stripe.
		bs.yellow.AddBeamBetween(
			[3]float64{sx + math.Copysign(0.045, sx), stairStartY + 0.02, stairStartZ},
			[3]float64{sx + math.Copysign(0.045, sx), stairEndY + 0.02, stairEndZ},
			0.02, 0.09,
		)
	}

	nSteps := 11
	for i := range nSteps {
		t := (float64(i) + 0.5) / float64(nSteps)
		sy := stairStartY + t*(stairEndY-stairStartY)
		sz := stairStartZ + t*(stairEndZ-stairStartZ)
		bs.aluminum.AddBox(-hsw+0.04, sy-0.03, sz-0.13, hsw-0.04, sy+0.02, sz+0.13)
		// Glowing step-edge LED guide strip on alternating steps.
		if i%3 == 0 {
			bs.bayLight.AddBox(-hsw+0.14, sy+0.015, sz+0.10, hsw-0.14, sy+0.03, sz+0.13)
		}
	}

	// Tubular safety handrails along both inclined sides and landing platform.
	railH := 0.96
	for _, sx := range []float64{-hsw, hsw} {
		// Inclined top and mid rails.
		bs.aluminum.AddCylinderBetween([3]float64{sx, stairStartY + railH, stairStartZ}, [3]float64{sx, stairEndY + railH, stairEndZ}, 0.026, 0.026, 10, true, true)
		bs.aluminum.AddCylinderBetween([3]float64{sx, stairStartY + railH*0.52, stairStartZ}, [3]float64{sx, stairEndY + railH*0.52, stairEndZ}, 0.020, 0.020, 8, true, true)
		// Horizontal platform rails.
		bs.aluminum.AddCylinderBetween([3]float64{sx, platY + railH, platZ1}, [3]float64{sx, platY + railH, platZ0 + 0.04}, 0.026, 0.026, 10, true, true)
		bs.aluminum.AddCylinderBetween([3]float64{sx, platY + railH*0.52, platZ1}, [3]float64{sx, platY + railH*0.52, platZ0 + 0.04}, 0.020, 0.020, 8, true, true)
		// Stanchion posts.
		for p := range 5 {
			t := float64(p) / 4.0
			py := stairStartY + t*(stairEndY-stairStartY)
			pz := stairStartZ + t*(stairEndZ-stairStartZ)
			bs.steel.AddCylinder(sx, py, pz, 0.024, 0.024, railH, 8, true, true)
		}
		bs.steel.AddCylinder(sx, platY, platZ0+0.06, 0.024, 0.024, railH, 8, true, true)
	}

	// Amber clearance beacon on top corner post.
	hngrAddBeacon(bs, hsw, platY+railH, platZ0+0.06, 1.0)
}

// -----------------------------------------------------------------------------
// 3. tow-tug: Flight-line aircraft pushback & tow tractor
// -----------------------------------------------------------------------------

func hngrBuildTowTug(bs *hngrBuilderSet, w, d, h float64, rng *hngrRNG) {
	hw := w * 0.5
	hd := d * 0.5
	wheelR := 0.38
	chassisY := 0.24

	// Low-slung heavy ballast steel lower chassis & wheel arches.
	bs.darkSteel.AddBox(-hw+0.08, chassisY, -hd+0.42, hw-0.08, chassisY+0.26, hd-0.42)
	// Safety-yellow armored main tractor body.
	bodyTop := chassisY + 0.72
	bs.yellow.AddBox(-hw+0.05, chassisY+0.22, -hd+0.55, hw-0.05, bodyTop, hd-0.55)
	// Sloped rear engine deck / counterweight hood.
	bs.yellow.AddBox(-hw+0.12, bodyTop, -hd+0.62, hw-0.12, bodyTop+0.26, -0.05)

	// Heavy dark-steel front & rear push bumpers with crimson warning plates.
	bs.darkSteel.AddBox(-hw+0.02, chassisY+0.08, hd-0.58, hw-0.02, chassisY+0.52, hd-0.36)
	bs.darkSteel.AddBox(-hw+0.02, chassisY+0.08, -hd+0.36, hw-0.02, chassisY+0.52, -hd+0.58)
	bs.crimson.AddBox(-hw+0.24, chassisY+0.22, hd-0.37, hw-0.24, chassisY+0.38, hd-0.33)
	bs.crimson.AddBox(-hw+0.24, chassisY+0.22, -hd+0.33, hw-0.24, chassisY+0.38, -hd+0.37)

	// Four wide vulcanized rubber tires with recessed hubs.
	for _, wz := range []float64{-hd + 1.15, hd - 1.15} {
		bs.darkSteel.AddCylinderBetween([3]float64{-hw + 0.06, wheelR, wz}, [3]float64{hw - 0.06, wheelR, wz}, 0.06, 0.06, 10, true, true)
		hngrAddWheel(bs, -hw+0.14, wheelR, wz, wheelR, 0.28)
		hngrAddWheel(bs, hw-0.14, wheelR, wz, wheelR, 0.28)
	}

	// Louvered engine cooling grilles on both sides of the rear hood.
	for _, side := range []float64{-1, 1} {
		gx := side * (hw - 0.11)
		for l := range 5 {
			ly := bodyTop + 0.05 + float64(l)*0.038
			bs.darkSteel.AddBox(gx-0.02, ly, -hd+0.82, gx+0.02, ly+0.02, -0.24)
		}
	}
	// Vertical chrome/aluminum exhaust stack.
	bs.aluminum.AddCylinder(hw-0.28, bodyTop+0.24, -hd+0.92, 0.052, 0.052, 0.56, 12, true, true)
	bs.darkSteel.AddCylinder(hw-0.28, bodyTop+0.78, -hd+0.92, 0.064, 0.056, 0.10, 12, true, true)

	// Forward operator cab (glazed windshield, steel ROPS pillars, roof canopy).
	cabZ0 := 0.05
	cabZ1 := hd - 0.92
	cabTop := h - 0.14
	cabW := hw - 0.18
	for _, sx := range []float64{-cabW, cabW} {
		bs.darkSteel.AddBox(sx-0.045, bodyTop, cabZ0, sx+0.045, cabTop, cabZ0+0.09)
		bs.darkSteel.AddBox(sx-0.045, bodyTop, cabZ1-0.09, sx+0.045, cabTop, cabZ1)
	}
	// Cab roof panel.
	bs.yellow.AddBox(-cabW-0.06, cabTop, cabZ0-0.06, cabW+0.06, cabTop+0.09, cabZ1+0.06)
	// Glazed front windshield and side windows.
	bs.glass.AddBox(-cabW+0.04, bodyTop+0.06, cabZ1-0.05, cabW-0.04, cabTop-0.04, cabZ1-0.01)
	bs.glass.AddBox(-cabW+0.04, bodyTop+0.06, cabZ0+0.01, cabW-0.04, cabTop-0.04, cabZ0+0.05)
	// Operator seat and steering column inside cab.
	bs.rubber.AddBox(-0.26, bodyTop-0.04, cabZ0+0.22, 0.26, bodyTop+0.12, cabZ0+0.64)
	bs.rubber.AddBox(-0.24, bodyTop+0.12, cabZ0+0.20, 0.24, bodyTop+0.52, cabZ0+0.30)
	bs.darkSteel.AddCylinderBetween([3]float64{0, bodyTop, cabZ1 - 0.26}, [3]float64{0, bodyTop + 0.42, cabZ1 - 0.44}, 0.032, 0.032, 10, true, true)
	bs.rubber.AddTorus([3]float64{0, bodyTop + 0.44, cabZ1 - 0.46}, 0.16, 0.022, 16, 6, 0.65, 0, 0)

	// Front towbar hitch assembly extending forward.
	barYaw := rng.RangeF(-0.06, 0.06)
	bs.steel.AddBox(-0.14, chassisY+0.16, hd-0.38, 0.14, chassisY+0.34, hd-0.22)
	bs.yellow.AddCylinderBetween([3]float64{0, chassisY + 0.25, hd - 0.26}, [3]float64{barYaw, chassisY + 0.25, hd + 0.42}, 0.055, 0.048, 12, true, true)
	bs.darkSteel.AddBox(barYaw-0.14, chassisY+0.18, hd+0.36, barYaw+0.14, chassisY+0.32, hd+0.54)

	// Glowing twin LED headlights and roof amber rotating beacon.
	for _, sx := range []float64{-hw + 0.34, hw - 0.34} {
		bs.darkSteel.AddBox(sx-0.12, bodyTop-0.24, hd-0.58, sx+0.12, bodyTop-0.08, hd-0.48)
		bs.bayLight.AddBox(sx-0.09, bodyTop-0.21, hd-0.49, sx+0.09, bodyTop-0.11, hd-0.45)
	}
	hngrAddBeacon(bs, 0, cabTop+0.09, 0.5*(cabZ0+cabZ1), 1.15)
}

// -----------------------------------------------------------------------------
// 4. engine-stand: Jet turbofan engine maintenance cradle & rolling stand
// -----------------------------------------------------------------------------

func hngrBuildEngineStand(bs *hngrBuilderSet, w, d, h float64, rng *hngrRNG) {
	hw := w * 0.5
	hd := d * 0.5
	wheelR := 0.16
	frameY := wheelR*2.0 + 0.04

	// Heavy rectangular rolling steel base frame.
	bs.yellow.AddBox(-hw+0.12, frameY, -hd+0.18, -hw+0.28, frameY+0.16, hd-0.18)
	bs.yellow.AddBox(hw-0.28, frameY, -hd+0.18, hw-0.12, frameY+0.16, hd-0.18)
	bs.yellow.AddBox(-hw+0.12, frameY, -hd+0.18, hw-0.12, frameY+0.16, -hd+0.34)
	bs.yellow.AddBox(-hw+0.12, frameY, hd-0.34, hw-0.12, frameY+0.16, hd-0.18)
	// Cross brace and center drip tray.
	bs.darkSteel.AddBox(-hw+0.28, frameY+0.02, -hd+0.48, hw-0.28, frameY+0.07, hd-0.48)

	// Four swivel caster wheels + corner screw leveling jacks.
	for _, sx := range []float64{-hw + 0.22, hw - 0.22} {
		for _, sz := range []float64{-hd + 0.32, hd - 0.32} {
			bs.darkSteel.AddBox(sx-0.07, wheelR, sz-0.07, sx+0.07, frameY, sz+0.07)
			hngrAddWheel(bs, sx, wheelR, sz, wheelR, 0.12)
		}
		for _, sz := range []float64{-hd + 0.72, hd - 0.72} {
			bs.steel.AddCylinder(sx, 0.03, sz, 0.03, 0.03, frameY+0.18, 10, true, true)
			bs.darkSteel.AddBox(sx-0.08, 0.0, sz-0.08, sx+0.08, 0.03, sz+0.08)
		}
	}

	// Twin A-frame cradle uprights supporting the turbofan engine.
	engY := h * 0.56
	engR := min(w*0.33, h*0.34)
	for _, sz := range []float64{-hd * 0.44, hd * 0.44} {
		for _, side := range []float64{-1, 1} {
			bs.yellow.AddBeamBetween(
				[3]float64{side * (hw - 0.20), frameY + 0.14, sz},
				[3]float64{side * (engR + 0.04), engY - 0.10, sz},
				0.10, 0.12,
			)
		}
		// Curved lower cradle yoke.
		bs.darkSteel.AddTorus([3]float64{0, engY, sz}, engR+0.05, 0.045, 24, 8, math.Pi*0.5, 0, 0)
	}

	// Detailed jet turbofan engine resting in the cradle along the Z axis.
	engZ0 := -hd * 0.72 // exhaust end
	engZ1 := hd * 0.76  // intake end
	engLen := engZ1 - engZ0

	// Outer intake nacelle ring (brushed aircraft aluminum).
	from := len(bs.aluminum.Idx)
	bs.aluminum.AddCylinderBetween([3]float64{0, engY, engZ1 - engLen*0.36}, [3]float64{0, engY, engZ1}, engR, engR*0.97, 28, false, false)
	authorwinding.Thicken(&bs.aluminum.Pos, &bs.aluminum.Nrm, &bs.aluminum.Uv, &bs.aluminum.Idx, from, 0.02)
	bs.aluminum.AddTorus([3]float64{0, engY, engZ1}, engR*0.94, 0.055, 28, 10, math.Pi*0.5, 0, 0)
	// Bypass fan casing & dark steel core compressor/combustor section.
	bs.cladding.AddCylinderBetween([3]float64{0, engY, engZ0 + engLen*0.32}, [3]float64{0, engY, engZ1 - engLen*0.34}, engR*0.74, engR*0.92, 24, true, true)
	bs.darkSteel.AddCylinderBetween([3]float64{0, engY, engZ0 + engLen*0.08}, [3]float64{0, engY, engZ0 + engLen*0.34}, engR*0.56, engR*0.72, 24, true, true)
	// Exhaust nozzle cone & turbine plug.
	bs.steel.AddCylinderBetween([3]float64{0, engY, engZ0 - 0.16}, [3]float64{0, engY, engZ0 + engLen*0.10}, engR*0.34, engR*0.54, 20, true, true)
	bs.darkSteel.AddCylinderBetween([3]float64{0, engY, engZ0 - 0.34}, [3]float64{0, engY, engZ0 - 0.14}, 0.04, engR*0.24, 16, true, true)

	// Intake spinner cone & 14 radial turbofan blades.
	fanZ := engZ1 - 0.22
	bs.darkSteel.AddCylinderBetween([3]float64{0, engY, fanZ}, [3]float64{0, engY, engZ1 + 0.08}, engR*0.24, 0.02, 16, true, true)
	nBlades := 14
	bladePhase := rng.RangeF(0, math.Pi*2.0/float64(nBlades))
	for i := range nBlades {
		ang := bladePhase + 2.0*math.Pi*float64(i)/float64(nBlades)
		ca, sa := math.Cos(ang), math.Sin(ang)
		midR := engR * 0.58
		center := [3]float64{ca * midR, engY + sa*midR, fanZ}
		bs.aluminum.AddOrientedBox(center, [3]float64{engR * 0.64, 0.024, 0.14}, 0.35, 0, ang)
	}

	// Accessory gearbox & hydraulic manifolds underneath the engine core.
	bs.crimson.AddBox(-0.24, engY-engR*0.94, -0.35, 0.24, engY-engR*0.64, 0.25)
	bs.steel.AddCylinderBetween([3]float64{-0.26, engY - engR*0.78, -0.55}, [3]float64{-0.26, engY - engR*0.78, 0.45}, 0.024, 0.024, 8, true, true)
	bs.steel.AddCylinderBetween([3]float64{0.26, engY - engR*0.78, -0.55}, [3]float64{0.26, engY - engR*0.78, 0.45}, 0.024, 0.024, 8, true, true)

	// Articulated work inspection lamp mounted on the front-right corner of the stand.
	bs.darkSteel.AddCylinder(hw-0.20, frameY+0.16, hd-0.28, 0.028, 0.028, h-frameY-0.30, 10, true, true)
	bs.darkSteel.AddBox(hw-0.44, h-0.22, hd-0.40, hw-0.12, h-0.08, hd-0.16)
	bs.bayLight.AddBox(hw-0.42, h-0.25, hd-0.38, hw-0.14, h-0.20, hd-0.18)
}

// -----------------------------------------------------------------------------
// 5. gpu-cart: Ground Power Unit (GPU) mobile aviation generator cart
// -----------------------------------------------------------------------------

func hngrBuildGPUCart(bs *hngrBuilderSet, w, d, h float64, rng *hngrRNG) {
	hw := w * 0.5
	hd := d * 0.5
	wheelR := 0.26
	chassisY := wheelR + 0.08

	// Steel trailer chassis + perimeter rub-rail.
	bs.darkSteel.AddBox(-hw+0.06, chassisY, -hd+0.26, hw-0.06, chassisY+0.14, hd-0.36)
	for _, wz := range []float64{-hd + 0.72, hd - 0.84} {
		bs.darkSteel.AddCylinderBetween([3]float64{-hw + 0.05, wheelR, wz}, [3]float64{hw - 0.05, wheelR, wz}, 0.042, 0.042, 10, true, true)
		hngrAddWheel(bs, -hw+0.10, wheelR, wz, wheelR, 0.16)
		hngrAddWheel(bs, hw-0.10, wheelR, wz, wheelR, 0.16)
	}

	// Front steerable towbar.
	bs.yellow.AddBeamBetween([3]float64{-0.24, chassisY + 0.06, hd - 0.36}, [3]float64{0, 0.32, hd + 0.36}, 0.045, 0.045)
	bs.yellow.AddBeamBetween([3]float64{0.24, chassisY + 0.06, hd - 0.36}, [3]float64{0, 0.32, hd + 0.36}, 0.045, 0.045)
	bs.darkSteel.AddTorus([3]float64{0, 0.32, hd + 0.42}, 0.06, 0.018, 12, 6, 0, 0, 0)

	// Main acoustic-baffled generator enclosure (safety yellow + cladding roof).
	bodyY0 := chassisY + 0.14
	bodyY1 := h - 0.22
	bs.yellow.AddBox(-hw+0.10, bodyY0, -hd+0.34, hw-0.10, bodyY1, hd-0.44)
	bs.cladding.AddBox(-hw+0.07, bodyY1, -hd+0.30, hw-0.07, bodyY1+0.07, hd-0.40)

	// Side louvered air intake grilles and recessed access latches.
	for _, side := range []float64{-1, 1} {
		gx := side * (hw - 0.09)
		for l := range 6 {
			ly := bodyY0 + 0.20 + float64(l)*0.11
			bs.darkSteel.AddBox(gx-0.02, ly, -0.45, gx+0.02, ly+0.045, 0.55)
		}
		// Brushed aluminum cable storage cradle + coiled heavy rubber power umbilical.
		bs.aluminum.AddBox(gx-0.05, bodyY0+0.10, -hd+0.44, gx+0.05, bodyY0+0.55, -0.55)
		coilX := side * (hw - 0.02)
		bs.rubber.AddTorus([3]float64{coilX, bodyY0 + 0.34, -hd + 0.72}, 0.22, 0.036, 18, 8, 0, 0, math.Pi*0.5)
	}

	// Rear control panel with glazed meter cover, illuminated status bar, and red emergency stop.
	panelZ := -hd + 0.32
	bs.darkSteel.AddBox(-hw+0.20, bodyY0+0.18, panelZ-0.04, hw-0.20, bodyY1-0.14, panelZ+0.02)
	bs.bayLight.AddBox(-hw+0.26, bodyY1-0.34, panelZ-0.05, hw-0.26, bodyY1-0.20, panelZ-0.02)
	bs.glass.AddBox(-hw+0.24, bodyY1-0.36, panelZ-0.06, hw-0.24, bodyY1-0.18, panelZ-0.05)
	bs.crimson.AddCylinder(hw-0.32, bodyY0+0.28, panelZ-0.05, 0.045, 0.045, 0.05, 12, true, true)

	// Vertical exhaust stack with rain flapper + top amber warning beacon.
	exX := -hw + 0.28 + rng.RangeF(-0.04, 0.04)
	bs.steel.AddCylinder(exX, bodyY1+0.06, hd-0.72, 0.05, 0.05, 0.36, 12, true, true)
	bs.darkSteel.AddCylinder(exX, bodyY1+0.40, hd-0.72, 0.06, 0.06, 0.04, 12, true, true)
	hngrAddBeacon(bs, hw-0.28, bodyY1+0.07, -hd+0.62, 1.0)
}

// -----------------------------------------------------------------------------
// 6. tool-chest: Aviation mechanic rolling tool cabinet & lighted hutch
// -----------------------------------------------------------------------------

func hngrBuildToolChest(bs *hngrBuilderSet, w, d, h float64, rng *hngrRNG) {
	hw := w * 0.5
	hd := d * 0.5
	wheelR := 0.075
	baseY := wheelR*2.0 + 0.03

	// Four swivel casters under dark steel caster channels.
	bs.darkSteel.AddBox(-hw+0.04, baseY-0.03, -hd+0.04, hw-0.04, baseY+0.02, hd-0.04)
	for _, sx := range []float64{-hw + 0.14, hw - 0.14} {
		for _, sz := range []float64{-hd + 0.14, hd - 0.14} {
			bs.steel.AddBox(sx-0.04, wheelR, sz-0.04, sx+0.04, baseY-0.02, sz+0.04)
			hngrAddWheel(bs, sx, wheelR, sz, wheelR, 0.055)
		}
	}

	// Lower glossy crimson rolling cabinet body.
	benchY := h * 0.54
	bs.crimson.AddBox(-hw+0.02, baseY+0.02, -hd+0.02, hw-0.02, benchY, hd-0.02)

	// Rubberized top work mat with raised perimeter lip.
	bs.rubber.AddBox(-hw+0.01, benchY, -hd+0.01, hw-0.01, benchY+0.035, hd-0.01)

	// Tubular aluminum side push handle.
	bs.aluminum.AddCylinderBetween([3]float64{hw + 0.08, benchY - 0.08, -hd + 0.12}, [3]float64{hw + 0.08, benchY - 0.08, hd - 0.12}, 0.020, 0.020, 10, true, true)
	bs.darkSteel.AddBox(hw-0.02, benchY-0.11, -hd+0.10, hw+0.09, benchY-0.05, -hd+0.16)
	bs.darkSteel.AddBox(hw-0.02, benchY-0.11, hd-0.16, hw+0.09, benchY-0.05, hd-0.10)

	// Seven full-width / split drawers with brushed aluminum pull bars (one slightly ajar).
	drawerAreaH := benchY - (baseY + 0.08)
	nRows := 6
	openIdx := int(rng.NextU64() % uint64(nRows))
	for i := range nRows {
		y0 := baseY + 0.06 + drawerAreaH*float64(i)/float64(nRows)
		y1 := baseY + 0.06 + drawerAreaH*float64(i+1)/float64(nRows) - 0.016
		pullOut := 0.0
		if i == openIdx {
			pullOut = 0.12
		}
		bs.crimson.AddBox(-hw+0.06, y0, hd-0.02, hw-0.06, y1, hd+0.015+pullOut)
		// Brushed aluminum full-width drawer handle trim.
		bs.aluminum.AddBox(-hw+0.10, y1-0.032, hd+0.012+pullOut, hw-0.10, y1-0.008, hd+0.038+pullOut)
	}

	// Upper mechanic work hutch with back pegboard, side walls, top hood, and LED task bar.
	hutchTop := h
	bs.crimson.AddBox(-hw+0.02, benchY+0.03, -hd+0.02, hw-0.02, hutchTop, -hd+0.08)
	bs.crimson.AddBox(-hw+0.02, benchY+0.03, -hd+0.02, -hw+0.08, hutchTop, hd-0.06)
	bs.crimson.AddBox(hw-0.08, benchY+0.03, -hd+0.02, hw-0.02, hutchTop, hd-0.06)
	bs.crimson.AddBox(-hw+0.02, hutchTop-0.08, -hd+0.02, hw-0.02, hutchTop, hd-0.04)
	// Dark steel perforated pegboard back panel + hanging steel wrenches.
	bs.darkSteel.AddBox(-hw+0.10, benchY+0.10, -hd+0.08, hw-0.10, hutchTop-0.14, -hd+0.11)
	for i := range 6 {
		wx := -hw + 0.24 + (w-0.48)*float64(i)/5.0
		wLen := 0.22 + 0.03*float64(i%3)
		bs.steel.AddBox(wx-0.016, benchY+0.34, -hd+0.11, wx+0.016, benchY+0.34+wLen, -hd+0.13)
	}
	// Safety-yellow small parts organizer bins on hutch shelf.
	for i := range 4 {
		bx := -hw + 0.20 + (w-0.40)*float64(i)/3.0
		bs.yellow.AddBox(bx-0.11, benchY+0.035, -hd+0.14, bx+0.11, benchY+0.16, -hd+0.34)
	}
	// Overhead glowing LED task light bar under the hutch hood.
	bs.aluminum.AddBox(-hw+0.18, hutchTop-0.12, 0.04, hw-0.18, hutchTop-0.08, 0.16)
	bs.bayLight.AddBox(-hw+0.20, hutchTop-0.14, 0.06, hw-0.20, hutchTop-0.11, 0.14)
}

// -----------------------------------------------------------------------------
// 7. fuel-bowser: Flight-line aviation Jet-A1 fuel bowser trailer
// -----------------------------------------------------------------------------

func hngrBuildFuelBowser(bs *hngrBuilderSet, w, d, h float64, rng *hngrRNG) {
	hw := w * 0.5
	hd := d * 0.5
	wheelR := 0.34
	chassisY := wheelR + 0.08

	// Heavy steel tandem-axle trailer chassis.
	bs.darkSteel.AddBox(-hw+0.12, chassisY, -hd+0.32, hw-0.12, chassisY+0.18, hd-0.48)
	// Tandem rear wheels + steerable front wheels.
	for _, wz := range []float64{-hd + 0.85, -hd + 1.62, hd - 1.05} {
		bs.darkSteel.AddCylinderBetween([3]float64{-hw + 0.08, wheelR, wz}, [3]float64{hw - 0.08, wheelR, wz}, 0.05, 0.05, 10, true, true)
		hngrAddWheel(bs, -hw+0.12, wheelR, wz, wheelR, 0.22)
		hngrAddWheel(bs, hw-0.12, wheelR, wz, wheelR, 0.22)
	}

	// Front towbar tongue.
	bs.yellow.AddBeamBetween([3]float64{-0.28, chassisY + 0.08, hd - 0.48}, [3]float64{0, 0.34, hd + 0.36}, 0.055, 0.055)
	bs.yellow.AddBeamBetween([3]float64{0.28, chassisY + 0.08, hd - 0.48}, [3]float64{0, 0.34, hd + 0.36}, 0.055, 0.055)
	bs.darkSteel.AddTorus([3]float64{0, 0.34, hd + 0.44}, 0.07, 0.02, 14, 6, 0, 0, 0)

	// Horizontal cylindrical brushed-aluminum Jet-A1 fuel tank with domed end-caps.
	tankR := min(w*0.38, (h-chassisY-0.42)*0.50)
	tankY := chassisY + 0.26 + tankR
	tankZ0 := -hd + 0.88
	tankZ1 := hd - 0.72

	bs.aluminum.AddCylinderBetween([3]float64{0, tankY, tankZ0}, [3]float64{0, tankY, tankZ1}, tankR, tankR, 24, true, true)
	bs.aluminum.AddSphere([3]float64{0, tankY, tankZ0}, tankR, tankR, tankR*0.34, 8, 24)
	bs.aluminum.AddSphere([3]float64{0, tankY, tankZ1}, tankR, tankR, tankR*0.34, 8, 24)

	// Crimson flammable hazard band & three saddle cradles + tension straps.
	bs.crimson.AddCylinderBetween([3]float64{0, tankY, -0.28}, [3]float64{0, tankY, 0.28}, tankR+0.012, tankR+0.012, 24, true, true)
	for _, sz := range []float64{tankZ0 + 0.36, 0.0, tankZ1 - 0.36} {
		bs.darkSteel.AddBox(-tankR*0.86, chassisY+0.16, sz-0.10, tankR*0.86, tankY-tankR*0.55, sz+0.10)
		bs.steel.AddTorus([3]float64{0, tankY, sz}, tankR+0.018, 0.022, 24, 6, math.Pi*0.5, 0, 0)
	}

	// Top catwalk, rollover coaming, and dual manway hatches.
	topY := tankY + tankR
	bs.steel.AddBox(-0.34, topY-0.02, tankZ0+0.18, 0.34, topY+0.12, tankZ1-0.18)
	for _, hz := range []float64{tankZ0 + 0.68, tankZ1 - 0.68} {
		bs.darkSteel.AddCylinder(0, topY+0.06, hz, 0.20, 0.20, 0.12, 16, true, true)
		bs.yellow.AddCylinder(0, topY+0.18, hz, 0.22, 0.22, 0.03, 16, true, true)
	}

	// Rear metering pump cabinet, pressure gauges, and coiled refueling hose reel.
	cabZ0 := -hd + 0.26
	cabZ1 := tankZ0 - 0.14
	bs.yellow.AddBox(-hw+0.16, chassisY+0.18, cabZ0, hw-0.16, tankY+0.34, cabZ1)
	bs.darkSteel.AddBox(-hw+0.24, chassisY+0.32, cabZ0-0.04, hw-0.24, tankY+0.20, cabZ0+0.02)
	// Illuminated digital flowmeter readout + glazed cover.
	bs.bayLight.AddBox(-0.24, tankY-0.04, cabZ0-0.05, 0.24, tankY+0.12, cabZ0-0.02)
	bs.glass.AddBox(-0.26, tankY-0.06, cabZ0-0.06, 0.26, tankY+0.14, cabZ0-0.05)
	// Coiled black rubber fueling hose reel mounted on side of pump cabinet.
	hoseSide := 1.0
	if rng.NextU64()%2 == 0 {
		hoseSide = -1.0
	}
	bs.steel.AddCylinderBetween([3]float64{hoseSide * (hw - 0.18), tankY - 0.10, 0.5 * (cabZ0 + cabZ1)}, [3]float64{hoseSide * (hw + 0.04), tankY - 0.10, 0.5 * (cabZ0 + cabZ1)}, 0.22, 0.22, 14, true, true)
	bs.rubber.AddTorus([3]float64{hoseSide * (hw - 0.04), tankY - 0.10, 0.5 * (cabZ0 + cabZ1)}, 0.24, 0.048, 18, 8, 0, 0, math.Pi*0.5)

	// Amber warning beacon on top of pump cabinet.
	hngrAddBeacon(bs, 0, tankY+0.34, 0.5*(cabZ0+cabZ1), 1.05)
}

// -----------------------------------------------------------------------------
// 8. hangar-bay: Assembled aviation maintenance hangar scene
// -----------------------------------------------------------------------------

func hngrBuildHangarBay(bs *hngrBuilderSet, w, d, h float64, rng *hngrRNG) {
	hw := w * 0.5
	hd := d * 0.5
	slabH := 0.18

	// Extended concrete apron floor with painted taxiway centerline and maintenance bay box.
	bs.concrete.AddBox(-hw, 0, -hd, hw, slabH, hd)
	bs.yellow.AddBox(-0.16, slabH, -hd+0.25, 0.16, slabH+0.01, hd-0.25)
	bs.yellow.AddBox(-hw+1.20, slabH, -hd+0.40, -hw+1.36, slabH+0.01, hd-0.40)
	bs.yellow.AddBox(hw-1.36, slabH, -hd+0.40, hw-1.20, slabH+0.01, hd-0.40)
	bs.yellow.AddBox(-hw+1.20, slabH, hd-0.56, hw-1.20, slabH+0.01, hd-0.40)

	// 1. Structural hangar truss-bay spanning the main maintenance area.
	var truss hngrBuilderSet
	hngrBuildTrussBay(&truss, 12.0, 8.40, 6.40, rng)
	hngrAppendSet(bs, &truss, [3]float64{0, slabH - 0.16, -1.20}, 0, 0, 0, 1.0)

	// 2. Jet turbofan engine stand centered inside the bay.
	var eng hngrBuilderSet
	hngrBuildEngineStand(&eng, 2.40, 3.20, 2.35, rng)
	hngrAppendSet(bs, &eng, [3]float64{0.0, slabH, -1.60}, 0, 0.18, 0, 1.0)

	// 3. Mechanic rolling tool chest beside the engine work station.
	var chest hngrBuilderSet
	hngrBuildToolChest(&chest, 1.65, 0.78, 1.85, rng)
	hngrAppendSet(bs, &chest, [3]float64{2.65, slabH, -2.55}, 0, -0.52, 0, 1.0)

	// 4. Mobile boarding stairs staged on the left bay flank.
	var stairs hngrBuilderSet
	hngrBuildBoardingStairs(&stairs, 2.10, 4.80, 3.45, rng)
	hngrAppendSet(bs, &stairs, [3]float64{-3.85, slabH, -0.45}, 0, 0.34, 0, 0.96)

	// 5. Ground Power Unit (GPU) cart positioned on the right work flank.
	var gpu hngrBuilderSet
	hngrBuildGPUCart(&gpu, 1.55, 2.75, 1.65, rng)
	hngrAppendSet(bs, &gpu, [3]float64{3.65, slabH, 0.75}, 0, -0.42, 0, 1.0)

	// 6. Aircraft tow tractor staged at the front-left apron entrance.
	var tug hngrBuilderSet
	hngrBuildTowTug(&tug, 2.25, 4.60, 1.95, rng)
	hngrAppendSet(bs, &tug, [3]float64{-2.20, slabH, 3.45}, 0, 0.24, 0, 0.98)

	// 7. Aviation fuel bowser staged in the outer right service lane.
	var bowser hngrBuilderSet
	hngrBuildFuelBowser(&bowser, 2.05, 4.20, 2.05, rng)
	hngrAppendSet(bs, &bowser, [3]float64{3.85, slabH, 3.55}, 0, -0.18, 0, 0.96)

	_ = h
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with hangar lighting
// -----------------------------------------------------------------------------

// BuildHangarSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// hangar prop GLB asset under style-matched aviation hangar lighting.
func BuildHangarSceneDoc(glbRelPath string, report HangarReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(3.6, radius*2.35)

	az := 0.56
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.30, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := hngrLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := hngrResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = hngrResolveStyle(DefaultHangarStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(240.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.02)
	fogMaxOp := float32(0.32)

	modelID := "hangar_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    hngrRoundF32(camX),
			Y:    hngrRoundF32(camY),
			PosZ: hngrRoundF32(camZ),
			RotX: hngrRoundF32(camPitch),
			RotY: hngrRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "hangar_key",
			Name: "Hangar Apron Sun Key",
			X:    hngrRoundF32(cx - dist*0.62),
			Y:    hngrRoundF32(cy + dist*1.10),
			PosZ: hngrRoundF32(cz + dist*0.68),
			RotX: -0.66,
			RotY: -0.62,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "bay_overhead_fill",
			Name: "Hangar Bay Overhead Fill",
			X:    hngrRoundF32(cx + spanX*0.60),
			Y:    hngrRoundF32(max(2.4, spanY*0.92)),
			PosZ: hngrRoundF32(cz - spanZ*0.48),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     hngrRoundF32(max(18.0, radius*5.2)),
			},
		},
		{
			ID:    modelID,
			Name:  "Hangar " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Hangar - " + report.Type,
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
				HeightFalloff: 0.12,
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

// BuildHangarSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated hangar asset.
func BuildHangarSceneYAML(glbRelPath string, report HangarReport) ([]byte, error) {
	doc := BuildHangarSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate hangar scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode hangar scene: %w", err)
	}
	return raw, nil
}

func hngrLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(hngrClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func hngrRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
