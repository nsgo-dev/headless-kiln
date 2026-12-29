package scenepagoda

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

// Supported procedural sci-fi planetary outpost, habitat dome, and Mars rover prop presets for BuildOutpost.
const (
	OutpostTypeHabDome       = "hab-dome"
	OutpostTypeAirlockModule = "airlock-module"
	OutpostTypeMarsRover     = "mars-rover"
	OutpostTypeHydroPod      = "hydro-pod"
	OutpostTypeCommsArray    = "comms-array"
	OutpostTypeSolarWing     = "solar-wing"
	OutpostTypeCargoPod      = "cargo-pod"
	OutpostTypePlanetaryBase = "planetary-base"
)

// Supported material and lighting styles for BuildOutpost.
const (
	OutpostStyleNASAWhite     = "nasa-white"
	OutpostStyleMarsOchre     = "mars-ochre"
	OutpostStyleLunarTitanium = "lunar-titanium"
	OutpostStyleCyberFrontier = "cyber-frontier"
)

// Defaults for procedural planetary outpost asset generation.
const (
	DefaultOutpostType  = OutpostTypeHabDome
	DefaultOutpostStyle = OutpostStyleNASAWhite
	DefaultOutpostSeed  = int64(1)
)

// OutpostTypes returns all 8 supported planetary outpost presets in canonical order.
func OutpostTypes() []string {
	return []string{
		OutpostTypeHabDome,
		OutpostTypeAirlockModule,
		OutpostTypeMarsRover,
		OutpostTypeHydroPod,
		OutpostTypeCommsArray,
		OutpostTypeSolarWing,
		OutpostTypeCargoPod,
		OutpostTypePlanetaryBase,
	}
}

// OutpostStyles returns all 4 supported planetary outpost styles in canonical order.
func OutpostStyles() []string {
	return []string{
		OutpostStyleNASAWhite,
		OutpostStyleMarsOchre,
		OutpostStyleLunarTitanium,
		OutpostStyleCyberFrontier,
	}
}

// OutpostOptions configures procedural sci-fi planetary outpost, habitat dome, and
// Mars rover prop generation. Generated assets rest flush on y = 0 with deterministic
// geometry, clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type OutpostOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// OutpostReport summarizes a generated procedural planetary outpost asset.
type OutpostReport struct {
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

type outpDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func outpDefaultDims(preset string) (outpDefaults, bool) {
	switch preset {
	case OutpostTypeHabDome:
		return outpDefaults{Width: 7.4, Depth: 7.4, Height: 4.6}, true
	case OutpostTypeAirlockModule:
		return outpDefaults{Width: 3.4, Depth: 5.2, Height: 3.2}, true
	case OutpostTypeMarsRover:
		return outpDefaults{Width: 2.8, Depth: 4.6, Height: 2.35}, true
	case OutpostTypeHydroPod:
		return outpDefaults{Width: 4.4, Depth: 6.0, Height: 3.3}, true
	case OutpostTypeCommsArray:
		return outpDefaults{Width: 4.2, Depth: 4.2, Height: 9.2}, true
	case OutpostTypeSolarWing:
		return outpDefaults{Width: 8.6, Depth: 3.2, Height: 3.4}, true
	case OutpostTypeCargoPod:
		return outpDefaults{Width: 3.4, Depth: 3.4, Height: 3.2}, true
	case OutpostTypePlanetaryBase:
		return outpDefaults{Width: 18.0, Depth: 15.0, Height: 9.2}, true
	default:
		return outpDefaults{}, false
	}
}

type outpStyleSpec struct {
	ceramicRGB     [3]float32
	titaniumRGB    [3]float32
	titaniumRough  float32
	titaniumMetal  float32
	goldFoilRGB    [3]float32
	solarRGB       [3]float32
	rubberRGB      [3]float32
	concreteRGB    [3]float32
	hazardRGB      [3]float32
	foliageRGB     [3]float32
	glassRGB       [3]float32
	glassAlpha     float32
	cockpitEmitRGB [3]float32
	cockpitGain    float32
	growEmitRGB    [3]float32
	growGain       float32
	beaconEmitRGB  [3]float32
	beaconGain     float32
	skyZenith      string
	skyHorizon     string
	skyGround      string
	fogColor       string
	keyHex         string
	fillHex        string
	ambientHex     string
	keyIntensity   float32
	fillInt        float32
	ambientInt     float32
	iblInt         float32
	fogDensity     float32
}

func outpResolveStyle(name string) (string, outpStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultOutpostStyle
	}
	switch s {
	case OutpostStyleNASAWhite:
		return s, outpStyleSpec{
			ceramicRGB:     [3]float32{0.93, 0.94, 0.95},
			titaniumRGB:    [3]float32{0.68, 0.71, 0.75},
			titaniumRough:  0.28,
			titaniumMetal:  0.88,
			goldFoilRGB:    [3]float32{0.94, 0.74, 0.20},
			solarRGB:       [3]float32{0.08, 0.16, 0.38},
			rubberRGB:      [3]float32{0.14, 0.15, 0.16},
			concreteRGB:    [3]float32{0.56, 0.55, 0.53},
			hazardRGB:      [3]float32{0.92, 0.34, 0.08},
			foliageRGB:     [3]float32{0.18, 0.56, 0.22},
			glassRGB:       [3]float32{0.24, 0.42, 0.54},
			glassAlpha:     0.42,
			cockpitEmitRGB: [3]float32{0.72, 0.92, 1.00},
			cockpitGain:    3.4,
			growEmitRGB:    [3]float32{0.98, 0.36, 0.88},
			growGain:       3.8,
			beaconEmitRGB:  [3]float32{1.00, 0.16, 0.10},
			beaconGain:     4.6,
			skyZenith:      "#122038",
			skyHorizon:     "#5e7694",
			skyGround:      "#36383e",
			fogColor:       "#4d6078",
			keyHex:         "#fff8ec",
			fillHex:        "#8cb4e4",
			ambientHex:     "#58687c",
			keyIntensity:   2.5,
			fillInt:        0.92,
			ambientInt:     0.44,
			iblInt:         0.56,
			fogDensity:     0.0018,
		}, nil
	case OutpostStyleMarsOchre:
		return s, outpStyleSpec{
			ceramicRGB:     [3]float32{0.86, 0.78, 0.68},
			titaniumRGB:    [3]float32{0.58, 0.52, 0.46},
			titaniumRough:  0.34,
			titaniumMetal:  0.84,
			goldFoilRGB:    [3]float32{0.88, 0.64, 0.18},
			solarRGB:       [3]float32{0.10, 0.18, 0.34},
			rubberRGB:      [3]float32{0.22, 0.16, 0.13},
			concreteRGB:    [3]float32{0.58, 0.34, 0.22},
			hazardRGB:      [3]float32{0.88, 0.42, 0.10},
			foliageRGB:     [3]float32{0.20, 0.54, 0.20},
			glassRGB:       [3]float32{0.34, 0.38, 0.42},
			glassAlpha:     0.44,
			cockpitEmitRGB: [3]float32{1.00, 0.82, 0.52},
			cockpitGain:    3.6,
			growEmitRGB:    [3]float32{0.98, 0.42, 0.82},
			growGain:       4.0,
			beaconEmitRGB:  [3]float32{1.00, 0.22, 0.08},
			beaconGain:     4.8,
			skyZenith:      "#5a2c1c",
			skyHorizon:     "#c47448",
			skyGround:      "#6e341e",
			fogColor:       "#b2653c",
			keyHex:         "#ffd6b0",
			fillHex:        "#d48254",
			ambientHex:     "#7a4834",
			keyIntensity:   2.35,
			fillInt:        0.86,
			ambientInt:     0.42,
			iblInt:         0.48,
			fogDensity:     0.0034,
		}, nil
	case OutpostStyleLunarTitanium:
		return s, outpStyleSpec{
			ceramicRGB:     [3]float32{0.78, 0.80, 0.82},
			titaniumRGB:    [3]float32{0.56, 0.59, 0.63},
			titaniumRough:  0.24,
			titaniumMetal:  0.92,
			goldFoilRGB:    [3]float32{0.92, 0.78, 0.34},
			solarRGB:       [3]float32{0.06, 0.12, 0.28},
			rubberRGB:      [3]float32{0.16, 0.17, 0.18},
			concreteRGB:    [3]float32{0.44, 0.45, 0.47},
			hazardRGB:      [3]float32{0.94, 0.74, 0.12},
			foliageRGB:     [3]float32{0.16, 0.52, 0.24},
			glassRGB:       [3]float32{0.18, 0.28, 0.38},
			glassAlpha:     0.40,
			cockpitEmitRGB: [3]float32{0.84, 0.94, 1.00},
			cockpitGain:    3.8,
			growEmitRGB:    [3]float32{0.92, 0.48, 0.98},
			growGain:       4.0,
			beaconEmitRGB:  [3]float32{1.00, 0.18, 0.14},
			beaconGain:     5.0,
			skyZenith:      "#020308",
			skyHorizon:     "#0e131e",
			skyGround:      "#1c1e24",
			fogColor:       "#121620",
			keyHex:         "#f4f8ff",
			fillHex:        "#7e90a8",
			ambientHex:     "#363c48",
			keyIntensity:   2.65,
			fillInt:        0.62,
			ambientInt:     0.24,
			iblInt:         0.34,
			fogDensity:     0.0010,
		}, nil
	case OutpostStyleCyberFrontier:
		return s, outpStyleSpec{
			ceramicRGB:     [3]float32{0.24, 0.27, 0.33},
			titaniumRGB:    [3]float32{0.34, 0.38, 0.48},
			titaniumRough:  0.22,
			titaniumMetal:  0.90,
			goldFoilRGB:    [3]float32{0.90, 0.58, 0.22},
			solarRGB:       [3]float32{0.05, 0.22, 0.36},
			rubberRGB:      [3]float32{0.10, 0.11, 0.14},
			concreteRGB:    [3]float32{0.20, 0.22, 0.28},
			hazardRGB:      [3]float32{0.98, 0.36, 0.14},
			foliageRGB:     [3]float32{0.14, 0.62, 0.34},
			glassRGB:       [3]float32{0.12, 0.36, 0.52},
			glassAlpha:     0.44,
			cockpitEmitRGB: [3]float32{0.18, 0.92, 1.00},
			cockpitGain:    4.4,
			growEmitRGB:    [3]float32{1.00, 0.22, 0.86},
			growGain:       4.6,
			beaconEmitRGB:  [3]float32{1.00, 0.20, 0.28},
			beaconGain:     5.2,
			skyZenith:      "#050816",
			skyHorizon:     "#1c2648",
			skyGround:      "#0a0e1c",
			fogColor:       "#161f3a",
			keyHex:         "#c6deff",
			fillHex:        "#6444b8",
			ambientHex:     "#2e385c",
			keyIntensity:   1.95,
			fillInt:        0.98,
			ambientInt:     0.32,
			iblInt:         0.42,
			fogDensity:     0.0038,
		}, nil
	default:
		return "", outpStyleSpec{}, fmt.Errorf("scene: unsupported outpost style %q (want one of: %s)", name, strings.Join(OutpostStyles(), ", "))
	}
}

type outpResolvedOpts struct {
	preset  string
	style   string
	palette outpStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims outpDefaults
	seed    int64
}

func outpIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func outpResolveOptions(opts OutpostOptions) (outpResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultOutpostType
	}
	defs, ok := outpDefaultDims(preset)
	if !ok {
		return outpResolvedOpts{}, fmt.Errorf("scene: unsupported outpost type %q (want one of: %s)", opts.Type, strings.Join(OutpostTypes(), ", "))
	}

	styleName, pal, err := outpResolveStyle(opts.Style)
	if err != nil {
		return outpResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !outpIsPosFinite(w) {
		return outpResolvedOpts{}, fmt.Errorf("scene: outpost width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !outpIsPosFinite(d) {
		return outpResolvedOpts{}, fmt.Errorf("scene: outpost depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !outpIsPosFinite(h) {
		return outpResolvedOpts{}, fmt.Errorf("scene: outpost height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultOutpostSeed
	}

	return outpResolvedOpts{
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

// outpRNG is a deterministic xorshift64* PRNG for outpost prop generation.
type outpRNG struct {
	state uint64
}

func outpNewRNG(seed int64) *outpRNG {
	s := uint64(seed) ^ 0x4f5554504f535431
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &outpRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *outpRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *outpRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *outpRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// outpMeshBuilder accumulates geometry for one PBR material slot.
type outpMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type outpBuilderSet struct {
	ceramic     outpMeshBuilder
	titanium    outpMeshBuilder
	goldFoil    outpMeshBuilder
	solar       outpMeshBuilder
	rubber      outpMeshBuilder
	concrete    outpMeshBuilder
	hazard      outpMeshBuilder
	foliage     outpMeshBuilder
	glass       outpMeshBuilder
	cockpitEmit outpMeshBuilder
	growEmit    outpMeshBuilder
	beaconEmit  outpMeshBuilder
}

func (bs *outpBuilderSet) AllBuilders() []*outpMeshBuilder {
	return []*outpMeshBuilder{
		&bs.ceramic,
		&bs.titanium,
		&bs.goldFoil,
		&bs.solar,
		&bs.rubber,
		&bs.concrete,
		&bs.hazard,
		&bs.foliage,
		&bs.glass,
		&bs.cockpitEmit,
		&bs.growEmit,
		&bs.beaconEmit,
	}
}

func outpClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func outpVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func outpVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func outpVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func outpVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func outpVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func outpVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func outpVecNorm(a [3]float64) [3]float64 {
	l := outpVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func outpToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func outpRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func outpPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *outpMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := outpVecSub(c, a)
	ac := outpVecSub(d, a)
	cr := outpVecCross(ab, ac)
	if outpVecLen(cr) < 1e-12 {
		return
	}
	n := outpVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := outpToVec3(n)
	b.Pos = append(b.Pos, outpToVec3(a), outpToVec3(c), outpToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		outpPlanarUV(a, n, uvScale),
		outpPlanarUV(c, n, uvScale),
		outpPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *outpMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := outpVecSub(c, a)
	ad := outpVecSub(e, a)
	cr := outpVecCross(ab, ad)
	if outpVecLen(cr) < 1e-12 {
		cr = outpVecCross(outpVecSub(d, c), outpVecSub(e, c))
		if outpVecLen(cr) < 1e-12 {
			return
		}
	}
	n := outpVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := outpToVec3(n)
	b.Pos = append(b.Pos, outpToVec3(a), outpToVec3(c), outpToVec3(d), outpToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		outpPlanarUV(a, n, uvScale),
		outpPlanarUV(c, n, uvScale),
		outpPlanarUV(d, n, uvScale),
		outpPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *outpMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *outpMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return outpVecAdd(center, outpRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *outpMeshBuilder) AddBeamBetween(a, c [3]float64, w, h float64) {
	dir := outpVecSub(c, a)
	length := outpVecLen(dir)
	if length < 1e-6 {
		return
	}
	fwd := outpVecScale(dir, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(outpVecDot(fwd, up)) > 0.96 {
		up = [3]float64{1, 0, 0}
	}
	right := outpVecNorm(outpVecCross(fwd, up))
	orthoUp := outpVecNorm(outpVecCross(right, fwd))

	hw, hh := w*0.5, h*0.5
	pt := func(base [3]float64, sx, sy float64) [3]float64 {
		return outpVecAdd(base, outpVecAdd(outpVecScale(right, sx), outpVecScale(orthoUp, sy)))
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

func (b *outpMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if segs < 3 || height <= 1e-6 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	y1 := y0 + height
	slope := (rBot - rTop) / height
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}

		n0 := outpVecNorm([3]float64{c0, slope, s0})
		n1 := outpVecNorm([3]float64{c1, slope, s1})

		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		base := uint32(len(b.Pos))
		b.Pos = append(b.Pos, outpToVec3(p00), outpToVec3(p01), outpToVec3(p11), outpToVec3(p10))
		b.Nrm = append(b.Nrm, outpToVec3(n0), outpToVec3(n0), outpToVec3(n1), outpToVec3(n1))
		b.Uv = append(b.Uv,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u0, Y: float32(height)},
			math3d.Vec2{X: u1, Y: float32(height)},
			math3d.Vec2{X: u1, Y: 0},
		)
		b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)

		if capTop && rTop > 1e-6 {
			b.AddTri([3]float64{cx, y1, cz}, p11, p01, 1.0)
		}
		if capBot && rBot > 1e-6 {
			b.AddTri([3]float64{cx, y0, cz}, p00, p10, 1.0)
		}
	}
}

func (b *outpMeshBuilder) AddTubeBetween(a, c [3]float64, rA, rC float64, segs int, capEnds bool) {
	dir := outpVecSub(c, a)
	length := outpVecLen(dir)
	if length < 1e-6 || segs < 3 || (rA <= 1e-6 && rC <= 1e-6) {
		return
	}
	fwd := outpVecScale(dir, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(outpVecDot(fwd, up)) > 0.96 {
		up = [3]float64{1, 0, 0}
	}
	right := outpVecNorm(outpVecCross(fwd, up))
	orthoUp := outpVecNorm(outpVecCross(right, fwd))
	slope := (rA - rC) / length

	ringPt := func(base [3]float64, r, ang float64) ([3]float64, [3]float64) {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := outpVecAdd(outpVecScale(right, ca), outpVecScale(orthoUp, sa))
		pt := outpVecAdd(base, outpVecScale(radial, r))
		n := outpVecNorm(outpVecAdd(radial, outpVecScale(fwd, slope)))
		return pt, n
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		p00, n0 := ringPt(a, rA, a0)
		p10, n1 := ringPt(a, rA, a1)
		p11, _ := ringPt(c, rC, a1)
		p01, _ := ringPt(c, rC, a0)

		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		base := uint32(len(b.Pos))
		b.Pos = append(b.Pos, outpToVec3(p00), outpToVec3(p10), outpToVec3(p11), outpToVec3(p01))
		b.Nrm = append(b.Nrm, outpToVec3(n0), outpToVec3(n1), outpToVec3(n1), outpToVec3(n0))
		b.Uv = append(b.Uv,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: float32(length)},
			math3d.Vec2{X: u0, Y: float32(length)},
		)
		b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)

		if capEnds {
			if rA > 1e-6 {
				b.AddTri(a, p10, p00, 1.0)
			}
			if rC > 1e-6 {
				b.AddTri(c, p01, p11, 1.0)
			}
		}
	}
}

func (b *outpMeshBuilder) AddEllipsoid(center [3]float64, rx, ry, rz float64, stacks, slices int) {
	if stacks < 3 || slices < 4 || rx <= 0 || ry <= 0 || rz <= 0 {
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
		return outpVecNorm([3]float64{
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
				b.Pos = append(b.Pos, outpToVec3(p00), outpToVec3(p01), outpToVec3(p11), outpToVec3(p10))
				b.Nrm = append(b.Nrm,
					outpToVec3(nrm(phi0, th0)),
					outpToVec3(nrm(phi0, th1)),
					outpToVec3(nrm(phi1, th1)),
					outpToVec3(nrm(phi1, th0)),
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

// addDomeShell builds an upper hemisphere (or partial dome up to maxPhi) centered at center.
func (b *outpMeshBuilder) addDomeShell(center [3]float64, rx, ry, rz, maxPhi float64, stacks, slices int) {
	if stacks < 2 || slices < 6 || rx <= 0 || ry <= 0 || rz <= 0 {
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
		return outpVecNorm([3]float64{
			(sp * ct) / max(1e-6, rx),
			cp / max(1e-6, ry),
			(sp * st) / max(1e-6, rz),
		})
	}
	for i := range stacks {
		phi0 := maxPhi * float64(i) / float64(stacks)
		phi1 := maxPhi * float64(i+1) / float64(stacks)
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
			} else {
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos, outpToVec3(p00), outpToVec3(p01), outpToVec3(p11), outpToVec3(p10))
				b.Nrm = append(b.Nrm,
					outpToVec3(nrm(phi0, th0)),
					outpToVec3(nrm(phi0, th1)),
					outpToVec3(nrm(phi1, th1)),
					outpToVec3(nrm(phi1, th0)),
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

func (b *outpMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := outpVecAdd(center, outpRotEuler(lp, rx, ry, rz))
		n := outpVecNorm(outpRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, outpToVec3(p00), outpToVec3(p01), outpToVec3(p11), outpToVec3(p10))
			b.Nrm = append(b.Nrm, outpToVec3(n00), outpToVec3(n01), outpToVec3(n11), outpToVec3(n10))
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

// addParabolicDish builds a solid double-walled parabolic reflector dish oriented along +Z in local space, then rotated by (rx, ry, rz).
func (b *outpMeshBuilder) AddParabolicDish(center [3]float64, radius, depth, thickness float64, rings, segs int, rx, ry, rz float64) {
	if rings < 2 || segs < 8 || radius <= 0 || depth <= 0 {
		return
	}
	xf := func(lp [3]float64) [3]float64 {
		return outpVecAdd(center, outpRotEuler(lp, rx, ry, rz))
	}
	for i := range rings {
		r0 := radius * float64(i) / float64(rings)
		r1 := radius * float64(i+1) / float64(rings)
		z0 := depth * (r0 / radius) * (r0 / radius)
		z1 := depth * (r1 / radius) * (r1 / radius)
		zb0 := z0 - thickness
		zb1 := z1 - thickness
		for j := range segs {
			a0 := 2.0 * math.Pi * float64(j) / float64(segs)
			a1 := 2.0 * math.Pi * float64(j+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			// Front concave face (+Z facing)
			f00 := xf([3]float64{r0 * c0, r0 * s0, z0})
			f10 := xf([3]float64{r1 * c0, r1 * s0, z1})
			f11 := xf([3]float64{r1 * c1, r1 * s1, z1})
			f01 := xf([3]float64{r0 * c1, r0 * s1, z0})
			if i == 0 {
				b.AddTri(f00, f10, f11, 1.0)
			} else {
				b.AddQuad(f00, f10, f11, f01, 1.0)
			}

			// Back convex face (-Z facing)
			b00 := xf([3]float64{r0 * c0, r0 * s0, zb0})
			b10 := xf([3]float64{r1 * c0, r1 * s0, zb1})
			b11 := xf([3]float64{r1 * c1, r1 * s1, zb1})
			b01 := xf([3]float64{r0 * c1, r0 * s1, zb0})
			if i == 0 {
				b.AddTri(b00, b11, b10, 1.0)
			} else {
				b.AddQuad(b00, b01, b11, b10, 1.0)
			}

			// Outer rim wall
			if i == rings-1 {
				b.AddQuad(b10, b11, f11, f10, 1.0)
			}
		}
	}
}

func (b *outpMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := outpVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = outpToVec3(n)
		}
	}
}

func (b *outpMeshBuilder) InternalAppendFrom(src *outpMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := outpVecAdd(offset, outpRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := outpVecNorm(outpRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, outpToVec3(pr))
		b.Nrm = append(b.Nrm, outpToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func outpAppendSet(dst, src *outpBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func outpSetBoundsY(bs *outpBuilderSet) (float64, float64) {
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

// BuildOutpost generates a deterministic procedural sci-fi planetary outpost, habitat dome,
// or Mars rover prop asset aligned flush to y = 0 with clean UVs, outward unit normals,
// tangents, and multi-material PBR slots.
func BuildOutpost(opts OutpostOptions) (*scenemodel.Built, OutpostReport, error) {
	norm, err := outpResolveOptions(opts)
	if err != nil {
		return nil, OutpostReport{}, err
	}

	rng := outpNewRNG(norm.seed)
	var bs outpBuilderSet

	switch norm.preset {
	case OutpostTypeHabDome:
		outpBuildHabDome(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case OutpostTypeAirlockModule:
		outpBuildAirlockModule(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case OutpostTypeMarsRover:
		outpBuildMarsRover(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case OutpostTypeHydroPod:
		outpBuildHydroPod(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case OutpostTypeCommsArray:
		outpBuildCommsArray(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case OutpostTypeSolarWing:
		outpBuildSolarWing(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case OutpostTypeCargoPod:
		outpBuildCargoPod(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case OutpostTypePlanetaryBase:
		outpBuildPlanetaryBase(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := outpSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type outpSlot struct {
		name         string
		builder      *outpMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []outpSlot{
		{
			name:      "ceramic_hull",
			builder:   &bs.ceramic,
			color:     math3d.Vec4{X: pal.ceramicRGB[0], Y: pal.ceramicRGB[1], Z: pal.ceramicRGB[2], W: 1.0},
			roughness: 0.34,
			metallic:  0.08,
		},
		{
			name:      "anodized_titanium",
			builder:   &bs.titanium,
			color:     math3d.Vec4{X: pal.titaniumRGB[0], Y: pal.titaniumRGB[1], Z: pal.titaniumRGB[2], W: 1.0},
			roughness: pal.titaniumRough,
			metallic:  pal.titaniumMetal,
		},
		{
			name:      "gold_mylar_foil",
			builder:   &bs.goldFoil,
			color:     math3d.Vec4{X: pal.goldFoilRGB[0], Y: pal.goldFoilRGB[1], Z: pal.goldFoilRGB[2], W: 1.0},
			roughness: 0.22,
			metallic:  0.94,
		},
		{
			name:      "photovoltaic_silicon",
			builder:   &bs.solar,
			color:     math3d.Vec4{X: pal.solarRGB[0], Y: pal.solarRGB[1], Z: pal.solarRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.76,
		},
		{
			name:      "rover_rubber",
			builder:   &bs.rubber,
			color:     math3d.Vec4{X: pal.rubberRGB[0], Y: pal.rubberRGB[1], Z: pal.rubberRGB[2], W: 1.0},
			roughness: 0.88,
			metallic:  0.02,
		},
		{
			name:      "concrete_pad",
			builder:   &bs.concrete,
			color:     math3d.Vec4{X: pal.concreteRGB[0], Y: pal.concreteRGB[1], Z: pal.concreteRGB[2], W: 1.0},
			roughness: 0.86,
			metallic:  0.00,
		},
		{
			name:      "hazard_accent",
			builder:   &bs.hazard,
			color:     math3d.Vec4{X: pal.hazardRGB[0], Y: pal.hazardRGB[1], Z: pal.hazardRGB[2], W: 1.0},
			roughness: 0.40,
			metallic:  0.12,
		},
		{
			name:      "hydro_foliage",
			builder:   &bs.foliage,
			color:     math3d.Vec4{X: pal.foliageRGB[0], Y: pal.foliageRGB[1], Z: pal.foliageRGB[2], W: 1.0},
			roughness: 0.78,
			metallic:  0.00,
		},
		{
			name:         "canopy_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: pal.glassAlpha},
			roughness:    0.08,
			metallic:     0.12,
			transmission: 0.55,
			ior:          1.49,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "cockpit_emissive",
			builder:   &bs.cockpitEmit,
			color:     math3d.Vec4{X: pal.cockpitEmitRGB[0], Y: pal.cockpitEmitRGB[1], Z: pal.cockpitEmitRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.cockpitEmitRGB[0] * pal.cockpitGain,
				Y: pal.cockpitEmitRGB[1] * pal.cockpitGain,
				Z: pal.cockpitEmitRGB[2] * pal.cockpitGain,
			},
		},
		{
			name:      "grow_light_emissive",
			builder:   &bs.growEmit,
			color:     math3d.Vec4{X: pal.growEmitRGB[0], Y: pal.growEmitRGB[1], Z: pal.growEmitRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.growEmitRGB[0] * pal.growGain,
				Y: pal.growEmitRGB[1] * pal.growGain,
				Z: pal.growEmitRGB[2] * pal.growGain,
			},
		},
		{
			name:      "beacon_emissive",
			builder:   &bs.beaconEmit,
			color:     math3d.Vec4{X: pal.beaconEmitRGB[0], Y: pal.beaconEmitRGB[1], Z: pal.beaconEmitRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.beaconEmitRGB[0] * pal.beaconGain,
				Y: pal.beaconEmitRGB[1] * pal.beaconGain,
				Z: pal.beaconEmitRGB[2] * pal.beaconGain,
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
			return nil, OutpostReport{}, fmt.Errorf("scene: outpost %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, OutpostReport{}, fmt.Errorf("scene: outpost %q produced no geometry", norm.preset)
	}

	nodeName := "outpost_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, OutpostReport{}, err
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

	report := OutpostReport{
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
// Preset 1: hab-dome — Geodesic-ribbed pressurized planetary habitat dome
// -----------------------------------------------------------------------------

func outpBuildHabDome(bs *outpBuilderSet, w, d, h float64, rng *outpRNG) {
	padR := min(w, d) * 0.46
	padH := 0.34
	domeR := padR * 0.84
	domeH := h * 0.62

	// Octagonal reinforced concrete foundation pad with beveled upper deck.
	bs.concrete.AddCylinder(0, 0, 0, padR*1.04, padR, padH, 8, true, true)
	bs.titanium.AddCylinder(0, padH, 0, domeR*1.06, domeR*1.03, 0.22, 16, true, true)
	bs.rubber.AddTorus([3]float64{0, padH + 0.22, 0}, domeR*1.01, 0.05, 24, 8, 0, 0, 0)

	// Perimeter foundation anchor piers and safety bollards around the pad.
	for i := range 8 {
		ang := 2.0*math.Pi*float64(i)/8.0 + math.Pi/8.0
		px := math.Cos(ang) * padR * 0.94
		pz := math.Sin(ang) * padR * 0.94
		bs.titanium.AddCylinder(px, 0, pz, 0.22, 0.18, padH+0.12, 6, true, true)
		bs.hazard.AddCylinder(px, padH+0.12, pz, 0.14, 0.14, 0.08, 6, true, true)
	}

	baseY := padH + 0.22
	// Pressurized ceramic habitat dome shell.
	bs.ceramic.addDomeShell([3]float64{0, baseY, 0}, domeR, domeH, domeR, math.Pi*0.49, 10, 20)

	// Geodesic structural titanium ribs: 12 meridian arcs + 3 latitude rings + hub nodes.
	ribs := 12
	latCount := 3
	for i := range ribs {
		th := 2.0 * math.Pi * float64(i) / float64(ribs)
		ct, st := math.Cos(th), math.Sin(th)
		segs := 7
		for s := range segs {
			phi0 := math.Pi * 0.49 * float64(s) / float64(segs)
			phi1 := math.Pi * 0.49 * float64(s+1) / float64(segs)
			p0 := [3]float64{domeR * 1.015 * math.Sin(phi0) * ct, baseY + domeH*1.015*math.Cos(phi0), domeR * 1.015 * math.Sin(phi0) * st}
			p1 := [3]float64{domeR * 1.015 * math.Sin(phi1) * ct, baseY + domeH*1.015*math.Cos(phi1), domeR * 1.015 * math.Sin(phi1) * st}
			bs.titanium.AddBeamBetween(p0, p1, 0.09, 0.09)
		}
	}
	for l := 1; l <= latCount; l++ {
		phi := math.Pi * 0.49 * float64(l) / float64(latCount+1)
		ringR := domeR * 1.018 * math.Sin(phi)
		ringY := baseY + domeH*1.018*math.Cos(phi)
		bs.titanium.AddTorus([3]float64{0, ringY, 0}, ringR, 0.055, 24, 6, 0, 0, 0)
		// Diagonal geodesic bracing struts between rings.
		if l < latCount {
			phiNext := math.Pi * 0.49 * float64(l+1) / float64(latCount+1)
			rNext := domeR * 1.015 * math.Sin(phiNext)
			yNext := baseY + domeH*1.015*math.Cos(phiNext)
			for i := range ribs {
				th0 := 2.0 * math.Pi * float64(i) / float64(ribs)
				th1 := 2.0 * math.Pi * float64(i+1) / float64(ribs)
				pA := [3]float64{ringR * math.Cos(th0), ringY, ringR * math.Sin(th0)}
				pB := [3]float64{rNext * math.Cos(th1), yNext, rNext * math.Sin(th1)}
				bs.titanium.AddBeamBetween(pA, pB, 0.055, 0.055)
			}
		}
	}

	// Translucent observation viewport bays around the dome (skipping the +Z docking collar).
	for i := range 6 {
		th := 2.0*math.Pi*float64(i)/6.0 + math.Pi/6.0
		if math.Sin(th) > 0.78 {
			continue
		}
		phi := 0.96
		vpR := domeR * 1.02 * math.Sin(phi)
		vpY := baseY + domeH*1.02*math.Cos(phi)
		cx, cz := vpR*math.Cos(th), vpR*math.Sin(th)
		yaw := math.Atan2(cx, cz)
		// Outer titanium bezel frame
		bs.titanium.AddOrientedBox([3]float64{cx, vpY, cz}, [3]float64{1.05, 0.78, 0.16}, -0.44, yaw, 0)
		// Translucent glass viewport pane
		bs.glass.AddOrientedBox([3]float64{cx * 1.015, vpY + 0.02, cz * 1.015}, [3]float64{0.88, 0.60, 0.06}, -0.44, yaw, 0)
		// Warm interior cabin illumination visible behind the viewport
		bs.cockpitEmit.AddOrientedBox([3]float64{cx * 0.97, vpY - 0.01, cz * 0.97}, [3]float64{0.76, 0.48, 0.04}, -0.44, yaw, 0)
	}

	// Pressurized docking collar vestibule on +Z.
	collarZ0 := domeR * 0.74
	collarZ1 := padR * 1.08
	collarY := baseY + 1.02
	bs.ceramic.AddTubeBetween([3]float64{0, collarY, collarZ0}, [3]float64{0, collarY, collarZ1}, 0.98, 0.94, 16, true)
	bs.titanium.AddTorus([3]float64{0, collarY, collarZ1 - 0.06}, 0.96, 0.09, 20, 8, math.Pi*0.5, 0, 0)
	bs.rubber.AddTorus([3]float64{0, collarY, collarZ1 + 0.01}, 0.92, 0.05, 20, 8, math.Pi*0.5, 0, 0)
	// Docking bulkhead hatch door & porthole
	bs.titanium.AddBox(-0.56, baseY+0.12, collarZ1-0.02, 0.56, baseY+1.84, collarZ1+0.08)
	bs.glass.AddBox(-0.24, baseY+1.16, collarZ1+0.07, 0.24, baseY+1.56, collarZ1+0.11)
	bs.cockpitEmit.AddBox(-0.20, baseY+1.20, collarZ1+0.04, 0.20, baseY+1.52, collarZ1+0.07)
	bs.hazard.AddBox(-0.62, baseY+0.02, collarZ1-0.04, 0.62, baseY+0.14, collarZ1+0.10)
	// Entry ramp steps from pad to ground
	bs.concrete.AddBox(-0.88, 0, collarZ1-0.20, 0.88, padH*0.55, collarZ1+0.55)
	bs.titanium.AddBox(-0.82, padH*0.55, collarZ1-0.25, 0.82, padH, collarZ1+0.20)

	// Exterior life-support O2/H2O utility tanks on -X side of pad.
	for _, dz := range []float64{-0.75, 0.0, 0.75} {
		tx := -domeR * 0.96
		bs.titanium.AddBox(tx-0.36, padH, dz-0.28, tx+0.24, padH+0.16, dz+0.28)
		bs.goldFoil.AddCylinder(tx-0.08, padH+0.16, dz, 0.24, 0.24, 1.18, 12, true, true)
		bs.titanium.AddEllipsoid([3]float64{tx - 0.08, padH + 1.34, dz}, 0.24, 0.16, 0.24, 6, 12)
	}

	// Roof apex environmental cap, comms antenna mast, and red warning beacon.
	apexY := baseY + domeH
	bs.titanium.AddCylinder(0, apexY-0.08, 0, 0.72, 0.56, 0.28, 12, true, true)
	bs.goldFoil.AddCylinder(0, apexY+0.20, 0, 0.42, 0.36, 0.18, 12, true, true)
	mastH := max(0.85, h-(apexY+0.38))
	mastTilt := rng.RangeF(-0.08, 0.08)
	mastTop := [3]float64{mastTilt * 0.5, apexY + 0.38 + mastH, mastTilt * 0.3}
	bs.titanium.AddTubeBetween([3]float64{0, apexY + 0.34, 0}, mastTop, 0.06, 0.03, 10, true)
	// Cross dipole bars
	bs.titanium.AddBeamBetween(
		[3]float64{-0.46, apexY + 0.38 + mastH*0.62, 0},
		[3]float64{0.46, apexY + 0.38 + mastH*0.62, 0},
		0.03, 0.03,
	)
	bs.titanium.AddBeamBetween(
		[3]float64{0, apexY + 0.38 + mastH*0.78, -0.34},
		[3]float64{0, apexY + 0.38 + mastH*0.78, 0.34},
		0.03, 0.03,
	)
	bs.beaconEmit.AddEllipsoid(mastTop, 0.09, 0.11, 0.09, 6, 10)
}

// -----------------------------------------------------------------------------
// Preset 2: airlock-module — Cylindrical ribbed habitat connector & bulkhead
// -----------------------------------------------------------------------------

func outpBuildAirlockModule(bs *outpBuilderSet, w, d, h float64, rng *outpRNG) {
	tubeR := min(w*0.36, h*0.36)
	tubeLen := d * 0.86
	hz := tubeLen * 0.5
	centerY := tubeR + 0.62

	// Twin concrete footpads + titanium structural cradle saddles.
	for _, sz := range []float64{-hz * 0.58, hz * 0.58} {
		bs.concrete.AddBox(-tubeR*1.12, 0, sz-0.42, tubeR*1.12, 0.24, sz+0.42)
		bs.titanium.AddBox(-tubeR*0.92, 0.24, sz-0.28, tubeR*0.92, centerY-tubeR*0.42, sz+0.28)
		// Diagonal cradle buttresses
		for _, side := range []float64{-1, 1} {
			bs.titanium.AddBeamBetween(
				[3]float64{side * tubeR * 0.96, 0.24, sz},
				[3]float64{side * tubeR * 1.02, centerY - tubeR*0.12, sz},
				0.14, 0.24,
			)
		}
	}
	// Longitudinal keel rail connecting cradles
	bs.titanium.AddBox(-0.22, 0.24, -hz*0.72, 0.22, centerY-tubeR*0.86, hz*0.72)

	// Pressurized cylindrical ceramic hull tube along Z.
	bs.ceramic.AddTubeBetween([3]float64{0, centerY, -hz}, [3]float64{0, centerY, hz}, tubeR, tubeR, 20, true)

	// External circumferential stiffening ribs along the tunnel.
	ribCount := 5
	for i := range ribCount {
		t := float64(i)/float64(ribCount-1) - 0.5
		rz := t * tubeLen * 0.82
		bs.titanium.AddTorus([3]float64{0, centerY, rz}, tubeR*1.03, 0.065, 22, 8, math.Pi*0.5, 0, 0)
	}
	// Upper dorsal cable conduit spine
	bs.titanium.AddBox(-0.18, centerY+tubeR*0.94, -hz*0.92, 0.18, centerY+tubeR*1.10, hz*0.92)

	// Front (+Z) heavy pressure bulkhead door, hazard stripes, and observation porthole.
	frontZ := hz
	bs.titanium.AddTorus([3]float64{0, centerY, frontZ}, tubeR*1.02, 0.10, 22, 8, math.Pi*0.5, 0, 0)
	bs.rubber.AddTorus([3]float64{0, centerY, frontZ + 0.07}, tubeR*0.95, 0.045, 22, 8, math.Pi*0.5, 0, 0)
	// Recessed rectangular pressure door frame
	doorW := tubeR * 0.96
	doorH := tubeR * 1.44
	bs.titanium.AddBox(-doorW*0.56, centerY-doorH*0.52, frontZ-0.02, doorW*0.56, centerY+doorH*0.52, frontZ+0.12)
	bs.ceramic.AddBox(-doorW*0.46, centerY-doorH*0.44, frontZ+0.08, doorW*0.46, centerY+doorH*0.44, frontZ+0.16)
	// Locking wheel & central actuator bar
	bs.titanium.AddTorus([3]float64{0, centerY - 0.14, frontZ + 0.22}, 0.24, 0.032, 16, 6, math.Pi*0.5, 0, 0)
	bs.titanium.AddBeamBetween([3]float64{-0.22, centerY - 0.14, frontZ + 0.22}, [3]float64{0.22, centerY - 0.14, frontZ + 0.22}, 0.035, 0.035)
	bs.titanium.AddBeamBetween([3]float64{0, centerY - 0.36, frontZ + 0.22}, [3]float64{0, centerY + 0.08, frontZ + 0.22}, 0.035, 0.035)
	// Translucent circular/rectangular porthole with interior glow
	bs.glass.AddBox(-0.24, centerY+0.20, frontZ+0.16, 0.24, centerY+0.52, frontZ+0.20)
	bs.cockpitEmit.AddBox(-0.20, centerY+0.24, frontZ+0.13, 0.20, centerY+0.48, frontZ+0.16)

	// Alternating hazard stripes flanking the bulkhead threshold.
	for i := range 5 {
		sx0 := -doorW*0.55 + float64(i)*doorW*0.22
		sx1 := sx0 + doorW*0.12
		bs.hazard.AddBox(sx0, centerY-doorH*0.56, frontZ+0.04, sx1, centerY-doorH*0.46, frontZ+0.15)
	}
	// Overhead EVA floodlight & red depressurization warning beacon.
	bs.titanium.AddBox(-0.42, centerY+doorH*0.54, frontZ+0.02, 0.42, centerY+doorH*0.64, frontZ+0.18)
	bs.cockpitEmit.AddBox(-0.34, centerY+doorH*0.55, frontZ+0.14, 0.34, centerY+doorH*0.61, frontZ+0.20)
	bs.beaconEmit.AddEllipsoid([3]float64{0, centerY + tubeR*1.16, frontZ - 0.12}, 0.09, 0.10, 0.09, 6, 10)

	// Rear (-Z) docking collar with alignment guide petals.
	rearZ := -hz
	bs.titanium.AddTorus([3]float64{0, centerY, rearZ}, tubeR*1.04, 0.10, 22, 8, math.Pi*0.5, 0, 0)
	bs.rubber.AddTorus([3]float64{0, centerY, rearZ - 0.08}, tubeR*0.96, 0.05, 22, 8, math.Pi*0.5, 0, 0)
	for i := range 4 {
		ang := 2.0*math.Pi*float64(i)/4.0 + math.Pi/4.0
		gx := math.Cos(ang) * tubeR * 0.92
		gy := centerY + math.Sin(ang)*tubeR*0.92
		bs.hazard.AddTubeBetween([3]float64{gx, gy, rearZ}, [3]float64{gx * 0.94, gy, rearZ - 0.26}, 0.05, 0.025, 8, true)
	}

	// Exterior pressurized O2/N2 life-support tanks mounted along both flanks.
	tankOffset := rng.RangeF(-0.08, 0.08)
	for _, side := range []float64{-1, 1} {
		tx := side * (tubeR + 0.30)
		for _, ty := range []float64{centerY - 0.24, centerY + 0.26} {
			bs.goldFoil.AddTubeBetween([3]float64{tx, ty, -hz*0.55 + tankOffset}, [3]float64{tx, ty, hz*0.48 + tankOffset}, 0.19, 0.19, 12, true)
			bs.titanium.AddEllipsoid([3]float64{tx, ty, -hz*0.55 + tankOffset}, 0.19, 0.19, 0.14, 6, 10)
			bs.titanium.AddEllipsoid([3]float64{tx, ty, hz*0.48 + tankOffset}, 0.19, 0.19, 0.14, 6, 10)
			// Retention brackets to hull
			for _, bz := range []float64{-hz * 0.32, hz * 0.26} {
				bs.titanium.AddBeamBetween([3]float64{side * tubeR * 0.92, ty, bz}, [3]float64{tx, ty, bz}, 0.06, 0.08)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 3: mars-rover — 6-wheeled rocker-bogie pressurized planetary rover
// -----------------------------------------------------------------------------

func outpBuildMarsRover(bs *outpBuilderSet, w, d, h float64, rng *outpRNG) {
	wheelR := 0.44
	wheelW := 0.32
	trackHalfX := w*0.5 - wheelW*0.5
	axleZ := [3]float64{d * 0.34, 0.0, -d * 0.34}

	// 6 chunky ribbed rover wheels with metallic hubs and chevron tread blocks.
	for _, side := range []float64{-1, 1} {
		wx := side * trackHalfX
		for _, wz := range axleZ {
			pIn := [3]float64{wx - side*wheelW*0.5, wheelR, wz}
			pOut := [3]float64{wx + side*wheelW*0.5, wheelR, wz}
			bs.rubber.AddTubeBetween(pIn, pOut, wheelR, wheelR, 16, true)
			// Metallic hubcap & inner rim
			bs.titanium.AddTubeBetween(
				[3]float64{wx - side*wheelW*0.54, wheelR, wz},
				[3]float64{wx + side*wheelW*0.54, wheelR, wz},
				wheelR*0.56, wheelR*0.56, 12, true,
			)
			bs.goldFoil.AddTubeBetween(
				[3]float64{wx + side*wheelW*0.52, wheelR, wz},
				[3]float64{wx + side*wheelW*0.60, wheelR, wz},
				wheelR*0.24, wheelR*0.18, 10, true,
			)
			// Radial tread cleats
			for k := range 10 {
				ang := 2.0 * math.Pi * float64(k) / 10.0
				ty := wheelR + math.Sin(ang)*(wheelR+0.015)
				tz := wz + math.Cos(ang)*(wheelR+0.015)
				bs.rubber.AddOrientedBox([3]float64{wx, ty, tz}, [3]float64{wheelW * 0.92, 0.05, 0.07}, ang, 0, 0)
			}
		}

		// Rocker-bogie articulated suspension struts connecting the 3 wheels on each side.
		hubF := [3]float64{wx - side*0.18, wheelR, axleZ[0]}
		hubM := [3]float64{wx - side*0.18, wheelR, axleZ[1]}
		hubR := [3]float64{wx - side*0.18, wheelR, axleZ[2]}
		bogiePivot := [3]float64{wx - side*0.24, wheelR + 0.36, (axleZ[0] + axleZ[1]) * 0.5}
		rockerPivot := [3]float64{wx - side*0.30, wheelR + 0.44, -d * 0.08}
		bs.titanium.AddBeamBetween(hubF, bogiePivot, 0.09, 0.09)
		bs.titanium.AddBeamBetween(hubM, bogiePivot, 0.09, 0.09)
		bs.titanium.AddBeamBetween(bogiePivot, rockerPivot, 0.10, 0.10)
		bs.titanium.AddBeamBetween(hubR, rockerPivot, 0.10, 0.10)
		bs.titanium.AddTubeBetween(rockerPivot, [3]float64{side * (trackHalfX - 0.58), wheelR + 0.44, -d * 0.08}, 0.08, 0.08, 10, true)
	}

	// Lower armored battery/drivetrain chassis pan with gold thermal wrap.
	chassisY0 := wheelR + 0.24
	chassisY1 := chassisY0 + 0.34
	bodyHW := trackHalfX - 0.30
	bs.titanium.AddBox(-bodyHW, chassisY0, -d*0.42, bodyHW, chassisY1, d*0.40)
	bs.goldFoil.AddBox(-bodyHW*0.86, chassisY0-0.06, -d*0.34, bodyHW*0.86, chassisY0+0.02, d*0.32)
	// Front and rear hazard bumpers
	bs.hazard.AddBox(-bodyHW*1.04, chassisY0+0.04, d*0.38, bodyHW*1.04, chassisY0+0.20, d*0.46)
	bs.hazard.AddBox(-bodyHW*1.02, chassisY0+0.04, -d*0.46, bodyHW*1.02, chassisY0+0.20, -d*0.40)

	// Pressurized crew cabin hull.
	cabinY0 := chassisY1
	cabinY1 := min(h*0.78, cabinY0+0.92)
	bs.ceramic.AddBox(-bodyHW*0.96, cabinY0, -d*0.18, bodyHW*0.96, cabinY1, d*0.24)
	// Chamfered forward nose fairing
	bs.ceramic.AddOrientedBox([3]float64{0, cabinY0 + 0.26, d * 0.32}, [3]float64{bodyHW * 1.78, 0.46, 0.44}, 0.28, 0, 0)
	// Roof equipment rack rails
	for _, side := range []float64{-1, 1} {
		bs.titanium.AddBox(side*bodyHW*0.80-0.04, cabinY1, -d*0.16, side*bodyHW*0.80+0.04, cabinY1+0.12, d*0.20)
	}
	// Side EVA hatch panel & grab rails
	for _, side := range []float64{-1, 1} {
		hx := side * (bodyHW*0.96 + 0.02)
		bs.titanium.AddBox(hx-0.02, cabinY0+0.10, -0.34, hx+0.02, cabinY1-0.10, 0.34)
		bs.glass.AddBox(hx-0.03, cabinY0+0.44, -0.22, hx+0.03, cabinY1-0.18, 0.22)
		bs.cockpitEmit.AddBox(hx-side*0.02, cabinY0+0.47, -0.18, hx-side*0.04, cabinY1-0.21, 0.18)
	}

	// Panoramic forward cockpit canopy (translucent glass) + glowing console + headlights.
	canopyY := cabinY0 + (cabinY1-cabinY0)*0.60
	bs.glass.AddOrientedBox([3]float64{0, canopyY + 0.06, d * 0.28}, [3]float64{bodyHW * 1.66, 0.56, 0.42}, -0.42, 0, 0)
	// Mullion pillars framing the cockpit canopy
	for _, side := range []float64{-1, 1} {
		bs.titanium.AddBeamBetween(
			[3]float64{side * bodyHW * 0.84, cabinY0 + 0.34, d * 0.40},
			[3]float64{side * bodyHW * 0.84, cabinY1, d * 0.22},
			0.07, 0.07,
		)
	}
	// Glowing cockpit dashboard console behind the glass
	bs.cockpitEmit.AddBox(-bodyHW*0.64, cabinY0+0.34, d*0.18, bodyHW*0.64, cabinY0+0.52, d*0.28)
	// Twin front LED headlights
	for _, side := range []float64{-1, 1} {
		bs.titanium.AddBox(side*bodyHW*0.68-0.14, chassisY0+0.20, d*0.38, side*bodyHW*0.68+0.14, chassisY0+0.36, d*0.45)
		bs.cockpitEmit.AddBox(side*bodyHW*0.68-0.10, chassisY0+0.23, d*0.44, side*bodyHW*0.68+0.10, chassisY0+0.33, d*0.47)
	}

	// Articulated panoramic mast camera / LiDAR head on forward-left roof.
	mastX := -bodyHW * 0.54
	mastZ := d * 0.12
	mastH := max(0.45, h-cabinY1-0.14)
	bs.titanium.AddCylinder(mastX, cabinY1, mastZ, 0.09, 0.06, mastH, 10, true, true)
	headYaw := rng.RangeF(-0.35, 0.35)
	headCenter := [3]float64{mastX, cabinY1 + mastH + 0.06, mastZ}
	bs.ceramic.AddOrientedBox(headCenter, [3]float64{0.34, 0.16, 0.20}, 0, headYaw, 0)
	// Twin optical lenses on mast head
	for _, side := range []float64{-0.09, 0.09} {
		lp := outpVecAdd(headCenter, outpRotEuler([3]float64{side, 0, 0.11}, 0, headYaw, 0))
		bs.glass.AddEllipsoid(lp, 0.045, 0.045, 0.03, 6, 10)
	}
	bs.beaconEmit.AddEllipsoid([3]float64{mastX, cabinY1 + mastH + 0.18, mastZ}, 0.045, 0.05, 0.045, 6, 8)

	// Rear cargo rack with strapped canisters, RTG finned generator, and comm dish.
	rackZ0 := -d * 0.42
	rackZ1 := -d * 0.18
	bs.titanium.AddBox(-bodyHW*0.92, chassisY1, rackZ0, bodyHW*0.92, chassisY1+0.10, rackZ1)
	// Cargo canisters strapped on the rear deck
	bs.goldFoil.AddBox(-bodyHW*0.78, chassisY1+0.10, rackZ0+0.08, -0.08, chassisY1+0.56, rackZ1-0.08)
	bs.hazard.AddBox(0.08, chassisY1+0.10, rackZ0+0.10, bodyHW*0.76, chassisY1+0.48, rackZ1-0.10)
	// Finned RTG power unit angled off the stern
	rtgBase := [3]float64{0, chassisY1 + 0.22, rackZ0 + 0.06}
	rtgTip := [3]float64{0, chassisY1 + 0.56, rackZ0 - 0.34}
	bs.titanium.AddTubeBetween(rtgBase, rtgTip, 0.16, 0.14, 10, true)
	bs.goldFoil.AddTubeBetween(
		[3]float64{0, chassisY1 + 0.30, rackZ0 - 0.04},
		[3]float64{0, chassisY1 + 0.48, rackZ0 - 0.24},
		0.18, 0.17, 10, false,
	)
	// Compact roof high-gain comm dish
	dishC := [3]float64{bodyHW * 0.46, cabinY1 + 0.28, -d * 0.06}
	bs.titanium.AddCylinder(dishC[0], cabinY1, dishC[2], 0.05, 0.04, 0.24, 8, true, true)
	bs.ceramic.AddParabolicDish(dishC, 0.34, 0.12, 0.03, 4, 14, -0.68, 0.35, 0)
}

// -----------------------------------------------------------------------------
// Preset 4: hydro-pod — Translucent acrylic hydroponic bio-dome pod
// -----------------------------------------------------------------------------

func outpBuildHydroPod(bs *outpBuilderSet, w, d, h float64, rng *outpRNG) {
	baseH := 0.48
	hw := w * 0.48
	hd := d * 0.48

	// Grounded concrete-and-steel rectangular utility plinth.
	bs.concrete.AddBox(-hw, 0, -hd, hw, baseH*0.65, hd)
	bs.titanium.AddBox(-hw*0.96, baseH*0.65, -hd*0.96, hw*0.96, baseH, hd*0.96)

	// Vaulted translucent acrylic bio-dome shell along Z.
	archR := hw * 0.88
	archH := h - baseH - 0.24
	vaultZ0 := -hd * 0.84
	vaultZ1 := hd * 0.84
	archSegs := 14
	for i := range archSegs {
		a0 := math.Pi * float64(i) / float64(archSegs)
		a1 := math.Pi * float64(i+1) / float64(archSegs)
		x0, y0 := math.Cos(a0)*archR, baseH+math.Sin(a0)*archH
		x1, y1 := math.Cos(a1)*archR, baseH+math.Sin(a1)*archH
		// Translucent curved canopy panels
		bs.glass.AddQuad(
			[3]float64{x0, y0, vaultZ1},
			[3]float64{x1, y1, vaultZ1},
			[3]float64{x1, y1, vaultZ0},
			[3]float64{x0, y0, vaultZ0},
			1.0,
		)
	}

	// External curved titanium structural rib arches + dorsal ridge spine.
	ribCount := 6
	for r := range ribCount {
		rz := vaultZ0 + (vaultZ1-vaultZ0)*float64(r)/float64(ribCount-1)
		for i := range archSegs {
			a0 := math.Pi * float64(i) / float64(archSegs)
			a1 := math.Pi * float64(i+1) / float64(archSegs)
			p0 := [3]float64{math.Cos(a0) * (archR + 0.05), baseH + math.Sin(a0)*(archH+0.05), rz}
			p1 := [3]float64{math.Cos(a1) * (archR + 0.05), baseH + math.Sin(a1)*(archH+0.05), rz}
			bs.titanium.AddBeamBetween(p0, p1, 0.09, 0.11)
		}
	}
	bs.titanium.AddBox(-0.10, baseH+archH-0.02, vaultZ0-0.06, 0.10, baseH+archH+0.12, vaultZ1+0.06)

	// Front (+Z) and rear (-Z) solid bulkhead end-walls with maintenance airlock door and HVAC.
	for _, endZ := range []float64{vaultZ0, vaultZ1} {
		from := len(bs.ceramic.Idx)
		for i := range archSegs {
			a0 := math.Pi * float64(i) / float64(archSegs)
			a1 := math.Pi * float64(i+1) / float64(archSegs)
			x0, y0 := math.Cos(a0)*archR, baseH+math.Sin(a0)*archH
			x1, y1 := math.Cos(a1)*archR, baseH+math.Sin(a1)*archH
			c := [3]float64{0, baseH, endZ}
			if endZ > 0 {
				bs.ceramic.AddTri(c, [3]float64{x0, y0, endZ}, [3]float64{x1, y1, endZ}, 1.0)
			} else {
				bs.ceramic.AddTri(c, [3]float64{x1, y1, endZ}, [3]float64{x0, y0, endZ}, 1.0)
			}
		}
		authorwinding.Thicken(&bs.ceramic.Pos, &bs.ceramic.Nrm, &bs.ceramic.Uv, &bs.ceramic.Idx, from, 0.05)
	}
	// Front maintenance hatch + status indicator
	bs.titanium.AddBox(-0.56, baseH+0.02, vaultZ1-0.04, 0.56, baseH+1.66, vaultZ1+0.12)
	bs.hazard.AddBox(-0.60, baseH, vaultZ1+0.02, 0.60, baseH+0.12, vaultZ1+0.14)
	bs.cockpitEmit.AddBox(-0.22, baseH+1.24, vaultZ1+0.10, 0.22, baseH+1.44, vaultZ1+0.15)
	// Rear exterior HVAC compressor & gold-foil coolant tank
	bs.titanium.AddBox(-0.88, baseH, vaultZ0-0.52, 0.88, baseH+1.16, vaultZ0-0.02)
	bs.goldFoil.AddCylinder(-0.56, baseH+1.16, vaultZ0-0.28, 0.22, 0.22, 0.62, 10, true, true)
	bs.beaconEmit.AddEllipsoid([3]float64{0, baseH + archH + 0.18, vaultZ1 - 0.16}, 0.08, 0.09, 0.08, 6, 10)

	// Interior dual-aisle vertical hydroponic plant tray racks + leafy crops + glowing magenta grow lights.
	for _, side := range []float64{-1, 1} {
		rx := side * archR * 0.50
		trayW := archR * 0.44
		trayZ0 := vaultZ0 + 0.34
		trayZ1 := vaultZ1 - 0.34
		// Vertical rack uprights
		for _, uz := range []float64{trayZ0, 0, trayZ1} {
			bs.titanium.AddBox(rx-trayW*0.5, baseH, uz-0.04, rx-trayW*0.5+0.06, baseH+archH*0.68, uz+0.04)
			bs.titanium.AddBox(rx+trayW*0.5-0.06, baseH, uz-0.04, rx+trayW*0.5, baseH+archH*0.68, uz+0.04)
		}
		// 3 vertical plant tray tiers with lush greenery and under-shelf grow-light strips
		for tier := range 3 {
			ty := baseH + 0.24 + float64(tier)*0.56
			bs.ceramic.AddBox(rx-trayW*0.5, ty, trayZ0, rx+trayW*0.5, ty+0.10, trayZ1)
			// Organic plant clusters along the tray
			podCount := 7
			for p := range podCount {
				pz := trayZ0 + 0.26 + (trayZ1-trayZ0-0.52)*float64(p)/float64(podCount-1)
				jitter := rng.RangeF(-0.04, 0.04)
				bs.foliage.AddEllipsoid(
					[3]float64{rx + jitter, ty + 0.20, pz},
					trayW*0.36, 0.14+rng.RangeF(0, 0.05), 0.22, 5, 8,
				)
			}
			// Glowing magenta/white grow-light strip above each tray tier
			bs.growEmit.AddBox(rx-trayW*0.26, ty+0.44, trayZ0+0.10, rx+trayW*0.26, ty+0.50, trayZ1-0.10)
		}
	}
	// Overhead central ridge grow-light bar
	bs.growEmit.AddBox(-0.14, baseH+archH-0.22, vaultZ0+0.20, 0.14, baseH+archH-0.12, vaultZ1-0.20)
}

// -----------------------------------------------------------------------------
// Preset 5: comms-array — Tri-leg planetary relay tower with dual high-gain dishes
// -----------------------------------------------------------------------------

func outpBuildCommsArray(bs *outpBuilderSet, w, d, h float64, rng *outpRNG) {
	baseR := min(w, d) * 0.42
	topR := baseR * 0.26
	towerH := h * 0.82
	pierH := 0.36

	// Three triangular concrete foundation piers + gusset plates.
	var basePts, topPts [3][3]float64
	for i := range 3 {
		ang := 2.0*math.Pi*float64(i)/3.0 - math.Pi/2.0
		bx, bz := math.Cos(ang)*baseR, math.Sin(ang)*baseR
		tx, tz := math.Cos(ang)*topR, math.Sin(ang)*topR
		basePts[i] = [3]float64{bx, pierH, bz}
		topPts[i] = [3]float64{tx, towerH, tz}

		bs.concrete.AddCylinder(bx, 0, bz, 0.56, 0.46, pierH, 6, true, true)
		bs.titanium.AddCylinder(bx, pierH, bz, 0.26, 0.20, 0.18, 6, true, true)
		bs.hazard.AddBox(bx-0.28, pierH-0.06, bz-0.28, bx+0.28, pierH+0.02, bz+0.28)
		// Main inclined titanium leg
		bs.titanium.AddTubeBetween(basePts[i], topPts[i], 0.11, 0.075, 10, true)
	}

	// Lattice cross-bracing tiers between the 3 legs.
	tiers := 6
	legPt := func(leg int, t float64) [3]float64 {
		return outpVecAdd(outpVecScale(basePts[leg], 1.0-t), outpVecScale(topPts[leg], t))
	}
	for s := range tiers {
		t0 := float64(s) / float64(tiers)
		t1 := float64(s+1) / float64(tiers)
		for i := range 3 {
			j := (i + 1) % 3
			p0i := legPt(i, t0)
			p0j := legPt(j, t0)
			p1i := legPt(i, t1)
			p1j := legPt(j, t1)
			bs.titanium.AddBeamBetween(p1i, p1j, 0.06, 0.06)
			bs.titanium.AddBeamBetween(p0i, p1j, 0.045, 0.045)
			bs.titanium.AddBeamBetween(p0j, p1i, 0.045, 0.045)
		}
	}

	// Mid-tower service deck & gold-foil telemetry equipment pod.
	podY := towerH * 0.42
	podR := baseR*0.58 + topR*0.42
	bs.titanium.AddCylinder(0, podY, 0, podR*0.86, podR*0.86, 0.12, 6, true, true)
	bs.ceramic.AddBox(-0.58, podY+0.12, -0.46, 0.58, podY+1.16, 0.46)
	bs.goldFoil.AddBox(-0.62, podY+0.22, -0.34, 0.62, podY+0.58, 0.34)
	bs.cockpitEmit.AddBox(-0.34, podY+0.72, 0.45, 0.34, podY+1.00, 0.49)

	// Upper antenna service platform.
	bs.titanium.AddCylinder(0, towerH, 0, topR*1.45, topR*1.45, 0.14, 6, true, true)

	// Primary large high-gain parabolic dish on +Z side of upper tower.
	az1 := rng.RangeF(-0.28, 0.28)
	dish1C := [3]float64{0, towerH * 0.86, topR * 1.18}
	bs.titanium.AddBeamBetween([3]float64{0, towerH * 0.86, 0}, dish1C, 0.14, 0.14)
	bs.ceramic.AddParabolicDish(dish1C, 1.32, 0.46, 0.07, 6, 20, -0.36, az1, 0)
	// Tripod feed-horn struts & gold-foil receiver cone
	feed1 := outpVecAdd(dish1C, outpRotEuler([3]float64{0, 0, 1.02}, -0.36, az1, 0))
	for i := range 3 {
		ang := 2.0 * math.Pi * float64(i) / 3.0
		rimPt := outpVecAdd(dish1C, outpRotEuler([3]float64{math.Cos(ang) * 1.08, math.Sin(ang) * 1.08, 0.32}, -0.36, az1, 0))
		bs.titanium.AddBeamBetween(rimPt, feed1, 0.04, 0.04)
	}
	bs.goldFoil.AddEllipsoid(feed1, 0.14, 0.14, 0.22, 6, 10)

	// Secondary offset relay dish on -X/+Z flank.
	az2 := -1.15 + rng.RangeF(-0.22, 0.22)
	dish2C := [3]float64{-topR * 1.30, towerH * 0.68, -topR * 0.35}
	bs.titanium.AddBeamBetween([3]float64{0, towerH * 0.68, 0}, dish2C, 0.10, 0.10)
	bs.ceramic.AddParabolicDish(dish2C, 0.76, 0.28, 0.05, 5, 16, -0.24, az2, 0)
	feed2 := outpVecAdd(dish2C, outpRotEuler([3]float64{0, 0, 0.60}, -0.24, az2, 0))
	bs.goldFoil.AddEllipsoid(feed2, 0.09, 0.09, 0.14, 5, 8)

	// Top lightning spire & blinking red colony beacon.
	spireTopY := h
	bs.titanium.AddTubeBetween([3]float64{0, towerH + 0.14, 0}, [3]float64{0, spireTopY - 0.14, 0}, 0.07, 0.03, 10, true)
	bs.titanium.AddBeamBetween([3]float64{-0.55, towerH + (spireTopY-towerH)*0.55, 0}, [3]float64{0.55, towerH + (spireTopY-towerH)*0.55, 0}, 0.035, 0.035)
	bs.beaconEmit.AddEllipsoid([3]float64{0, spireTopY - 0.10, 0}, 0.12, 0.14, 0.12, 6, 12)
}

// -----------------------------------------------------------------------------
// Preset 6: solar-wing — Deployable dual-wing gold-and-blue photovoltaic station
// -----------------------------------------------------------------------------

func outpBuildSolarWing(bs *outpBuilderSet, w, d, h float64, rng *outpRNG) {
	padR := min(d*0.44, 1.35)
	padH := 0.34

	// Heavy octagonal concrete ballast base + titanium flange.
	bs.concrete.AddCylinder(0, 0, 0, padR*1.06, padR, padH, 8, true, true)
	bs.titanium.AddCylinder(0, padH, 0, padR*0.68, padR*0.56, 0.20, 8, true, true)

	// Power-conditioning inverter cabinet mounted on base flank.
	bs.ceramic.AddBox(-0.52, padH, 0.42, 0.52, padH+0.78, 0.92)
	bs.goldFoil.AddBox(-0.42, padH+0.12, 0.90, 0.42, padH+0.42, 0.95)
	bs.cockpitEmit.AddBox(-0.28, padH+0.52, 0.91, 0.28, padH+0.68, 0.96)

	// Central telescoping tracker mast + dual-axis gimbal yoke.
	hubY := h * 0.62
	bs.titanium.AddCylinder(0, padH+0.20, 0, 0.22, 0.17, hubY-(padH+0.20), 12, true, true)
	bs.goldFoil.AddCylinder(0, hubY-0.18, 0, 0.26, 0.26, 0.36, 12, true, true)
	// Gimbal yoke forks
	bs.titanium.AddBox(-0.34, hubY+0.14, -0.22, 0.34, hubY+0.26, 0.22)
	bs.titanium.AddBox(-0.34, hubY+0.26, -0.18, -0.22, hubY+0.62, 0.18)
	bs.titanium.AddBox(0.22, hubY+0.26, -0.18, 0.34, hubY+0.62, 0.18)
	// Top obstruction beacon
	bs.titanium.AddCylinder(0, hubY+0.62, 0, 0.04, 0.03, 0.32, 8, true, true)
	bs.beaconEmit.AddEllipsoid([3]float64{0, hubY + 0.98, 0}, 0.07, 0.08, 0.07, 6, 10)

	// Deployable dual-wing photovoltaic arrays extending along -X and +X.
	pivotY := hubY + 0.44
	tiltX := -0.44 + rng.RangeF(-0.14, 0.14)
	wingSpan := w*0.5 - 0.38
	panelChord := d * 0.72
	segCount := 4
	segW := wingSpan / float64(segCount)

	xfWing := func(lx, ly, lz float64) [3]float64 {
		return outpVecAdd([3]float64{0, pivotY, 0}, outpRotEuler([3]float64{lx, ly, lz}, tiltX, 0, 0))
	}

	// Main transverse torque tube
	bs.titanium.AddTubeBetween(xfWing(-wingSpan-0.36, 0, 0), xfWing(wingSpan+0.36, 0, 0), 0.07, 0.07, 10, true)

	for _, side := range []float64{-1, 1} {
		// Upper & lower longitudinal truss rails
		for _, rz := range []float64{-panelChord * 0.46, panelChord * 0.46} {
			bs.titanium.AddBeamBetween(
				xfWing(side*0.36, -0.04, rz),
				xfWing(side*(0.36+wingSpan), -0.04, rz),
				0.05, 0.05,
			)
		}
		// Individual photovoltaic panel segments with gold busbar dividers
		for s := range segCount {
			x0 := side * (0.36 + float64(s)*segW + 0.03)
			x1 := side * (0.36 + float64(s+1)*segW - 0.03)
			xc := 0.5 * (x0 + x1)
			pw := math.Abs(x1 - x0)

			// Structural backing plate
			bs.titanium.AddOrientedBox(xfWing(xc, -0.03, 0), [3]float64{pw, 0.04, panelChord}, tiltX, 0, 0)
			// Deep-blue photovoltaic silicon cell face
			bs.solar.AddOrientedBox(xfWing(xc, 0.015, 0), [3]float64{pw * 0.94, 0.025, panelChord * 0.92}, tiltX, 0, 0)
			// Gold Mylar foil busbar strips across the cells
			bs.goldFoil.AddOrientedBox(xfWing(xc, 0.032, 0), [3]float64{pw * 0.96, 0.014, 0.05}, tiltX, 0, 0)
			bs.goldFoil.AddOrientedBox(xfWing(x0, 0.02, 0), [3]float64{0.03, 0.03, panelChord * 0.94}, tiltX, 0, 0)
		}
		// Wingtip hazard bumper cap
		bs.hazard.AddOrientedBox(xfWing(side*(0.36+wingSpan+0.05), 0, 0), [3]float64{0.08, 0.07, panelChord * 0.96}, tiltX, 0, 0)
	}
}

// -----------------------------------------------------------------------------
// Preset 7: cargo-pod — Hexagonal orbital drop-crate lander with retro-thrusters
// -----------------------------------------------------------------------------

func outpBuildCargoPod(bs *outpBuilderSet, w, d, h float64, rng *outpRNG) {
	bodyR := min(w, d) * 0.34
	legFootR := min(w, d) * 0.48
	bellyY := h * 0.28
	bodyH := h * 0.54
	topY := bellyY + bodyH

	// Gold Mylar thermal lower heatshield skirt.
	bs.goldFoil.AddCylinder(0, bellyY, 0, bodyR*0.92, bodyR*1.04, bodyH*0.28, 6, true, true)
	// Hexagonal armored ceramic drop-crate body.
	bs.ceramic.AddCylinder(0, bellyY+bodyH*0.28, 0, bodyR*1.04, bodyR*0.94, bodyH*0.72, 6, true, true)
	// Upper parachute/drogue canister cap.
	bs.titanium.AddCylinder(0, topY, 0, bodyR*0.76, bodyR*0.58, h*0.12, 6, true, true)
	bs.hazard.AddTorus([3]float64{0, topY + h*0.12, 0}, bodyR*0.44, 0.045, 16, 6, 0, 0, 0)

	// 6 vertical titanium corner ribs and retention bands.
	for i := range 6 {
		ang := 2.0 * math.Pi * float64(i) / 6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{ca * bodyR * 1.04, bellyY + bodyH*0.26, sa * bodyR * 1.04}
		p1 := [3]float64{ca * bodyR * 0.95, topY, sa * bodyR * 0.95}
		bs.titanium.AddBeamBetween(p0, p1, 0.11, 0.11)
	}

	// Four splayed telescopic shock-absorbing landing legs with circular footpads flush on y = 0.
	for i := range 4 {
		ang := 2.0*math.Pi*float64(i)/4.0 + math.Pi/4.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		fx, fz := ca*legFootR, sa*legFootR
		hipHi := [3]float64{ca * bodyR * 0.94, bellyY + bodyH*0.42, sa * bodyR * 0.94}
		hipLo := [3]float64{ca * bodyR * 0.88, bellyY + 0.08, sa * bodyR * 0.88}
		ankle := [3]float64{fx, 0.12, fz}

		bs.titanium.AddTubeBetween(hipHi, ankle, 0.085, 0.065, 10, true)
		bs.titanium.AddTubeBetween(hipLo, [3]float64{fx * 0.78, bellyY * 0.56, fz * 0.78}, 0.06, 0.055, 8, true)
		// Footpad disk flush on y = 0
		bs.rubber.AddCylinder(fx, 0, fz, 0.28, 0.24, 0.06, 12, true, true)
		bs.titanium.AddCylinder(fx, 0.06, fz, 0.22, 0.14, 0.08, 12, true, true)
	}

	// Underbelly cluster of 4 retro-thruster bell nozzles.
	for i := range 4 {
		ang := 2.0 * math.Pi * float64(i) / 4.0
		nx := math.Cos(ang) * bodyR * 0.42
		nz := math.Sin(ang) * bodyR * 0.42
		bs.titanium.AddCylinder(nx, bellyY-0.28, nz, 0.18, 0.09, 0.28, 12, true, true)
		bs.rubber.AddCylinder(nx, bellyY-0.29, nz, 0.14, 0.07, 0.06, 12, true, true)
	}

	// Exterior strapped supply canisters on alternating hex faces.
	canJitter := rng.RangeF(-0.04, 0.04)
	for i := range 3 {
		ang := 2.0*math.Pi*float64(i)/3.0 + math.Pi/6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		cx := ca * (bodyR + 0.16)
		cz := sa * (bodyR + 0.16)
		if i%2 == 0 {
			bs.hazard.AddCylinder(cx, bellyY+0.44+canJitter, cz, 0.16, 0.16, 0.88, 10, true, true)
		} else {
			bs.goldFoil.AddCylinder(cx, bellyY+0.44+canJitter, cz, 0.16, 0.16, 0.88, 10, true, true)
		}
		bs.titanium.AddTorus([3]float64{cx, bellyY + 0.68 + canJitter, cz}, 0.17, 0.025, 12, 6, 0, 0, 0)
		bs.titanium.AddTorus([3]float64{cx, bellyY + 1.08 + canJitter, cz}, 0.17, 0.025, 12, 6, 0, 0, 0)
	}

	// Telemetry status panel and top recovery locator beacon.
	bs.cockpitEmit.AddBox(-0.24, bellyY+bodyH*0.56, bodyR*0.98, 0.24, bellyY+bodyH*0.72, bodyR*1.02)
	bs.titanium.AddCylinder(0, topY+h*0.12, 0, 0.04, 0.03, 0.22, 8, true, true)
	bs.beaconEmit.AddEllipsoid([3]float64{0, topY + h*0.12 + 0.26, 0}, 0.08, 0.09, 0.08, 6, 10)
}

// -----------------------------------------------------------------------------
// Preset 8: planetary-base — Complete curated Mars/lunar colony vignette
// -----------------------------------------------------------------------------

func outpBuildPlanetaryBase(bs *outpBuilderSet, w, d, h float64, rng *outpRNG) {
	hw := w * 0.5
	hd := d * 0.5
	padH := 0.22

	// Graded colony compound concrete/regolith pad with beveled curb & rover apron markings.
	bs.concrete.AddBox(-hw, 0, -hd, hw, padH, hd)
	bs.titanium.AddBox(-hw*0.98, padH, -hd*0.98, hw*0.98, padH+0.05, hd*0.98)
	// Landing apron perimeter hazard strips
	for i := range 6 {
		x0 := -hw*0.80 + float64(i)*hw*0.28
		bs.hazard.AddBox(x0, padH+0.04, hd*0.78, x0+hw*0.16, padH+0.07, hd*0.86)
	}

	// Perimeter corner colony beacon pylons.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px, pz := sx*(hw-0.55), sz*(hd-0.55)
			bs.titanium.AddCylinder(px, padH, pz, 0.14, 0.10, 1.10, 8, true, true)
			bs.beaconEmit.AddEllipsoid([3]float64{px, padH + 1.16, pz}, 0.09, 0.10, 0.09, 6, 10)
		}
	}

	// 1. Primary habitat dome (rear-left).
	var hab outpBuilderSet
	outpBuildHabDome(&hab, 7.4, 7.4, 4.6, rng)
	outpAppendSet(bs, &hab, [3]float64{-hw * 0.36, padH, -hd * 0.16}, 0, 0.18, 0, 0.82)

	// 2. Airlock module docked alongside the hab dome.
	var airlock outpBuilderSet
	outpBuildAirlockModule(&airlock, 3.4, 5.2, 3.2, rng)
	outpAppendSet(bs, &airlock, [3]float64{-hw * 0.26, padH, hd * 0.36}, 0, 0.18, 0, 0.76)

	// 3. Hydroponic bio-dome pod (center-right).
	var hydro outpBuilderSet
	outpBuildHydroPod(&hydro, 4.4, 6.0, 3.3, rng)
	outpAppendSet(bs, &hydro, [3]float64{hw * 0.36, padH, -hd * 0.04}, 0, -0.22, 0, 0.78)

	// 4. 6-wheeled Mars rover parked on the foreground-right apron.
	var rover outpBuilderSet
	outpBuildMarsRover(&rover, 2.8, 4.6, 2.35, rng)
	roverYaw := -0.46 + rng.RangeF(-0.12, 0.12)
	outpAppendSet(bs, &rover, [3]float64{hw * 0.42, padH, hd * 0.54}, 0, roverYaw, 0, 0.88)

	// 5. Deployable solar wing station (rear-right).
	var solar outpBuilderSet
	outpBuildSolarWing(&solar, 8.6, 3.2, 3.4, rng)
	outpAppendSet(bs, &solar, [3]float64{hw * 0.34, padH, -hd * 0.66}, 0, 0.14, 0, 0.72)

	// 6. Tri-leg comms relay tower rising in the rear-center skyline.
	var comms outpBuilderSet
	outpBuildCommsArray(&comms, 4.2, 4.2, h-padH, rng)
	outpAppendSet(bs, &comms, [3]float64{-hw * 0.04, padH, -hd * 0.64}, 0, 0.24, 0, 0.88)

	// 7. Hexagonal orbital cargo drop-pod on the foreground-left supply apron.
	var cargo outpBuilderSet
	outpBuildCargoPod(&cargo, 3.4, 3.4, 3.2, rng)
	outpAppendSet(bs, &cargo, [3]float64{-hw * 0.66, padH, hd * 0.52}, 0, 0.52, 0, 0.80)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with planetary atmosphere lighting
// -----------------------------------------------------------------------------

// BuildOutpostSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// planetary outpost GLB asset under style-matched off-world lighting.
func BuildOutpostSceneDoc(glbRelPath string, report OutpostReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(3.8, radius*2.40)

	az := 0.56
	el := 0.28
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.4, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := outpLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := outpResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = outpResolveStyle(DefaultOutpostStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(220.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillInt
	expVal := float32(1.04)
	fogMaxOp := float32(0.42)

	modelID := "outpost_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    outpRoundF32(camX),
			Y:    outpRoundF32(camY),
			PosZ: outpRoundF32(camZ),
			RotX: outpRoundF32(camPitch),
			RotY: outpRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "planetary_sun",
			Name: "Planetary Sun Key",
			X:    outpRoundF32(cx - dist*0.74),
			Y:    outpRoundF32(cy + dist*1.15),
			PosZ: outpRoundF32(cz + dist*0.64),
			RotX: -0.60,
			RotY: -0.72,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "outpost_fill",
			Name: "Outpost Bounce Fill",
			X:    outpRoundF32(cx + spanX*0.82),
			Y:    outpRoundF32(max(2.4, spanY*0.86)),
			PosZ: outpRoundF32(cz - spanZ*0.62),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     outpRoundF32(max(18.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Outpost " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Outpost - " + report.Type,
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

// BuildOutpostSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated planetary outpost asset.
func BuildOutpostSceneYAML(glbRelPath string, report OutpostReport) ([]byte, error) {
	doc := BuildOutpostSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate outpost scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode outpost scene: %w", err)
	}
	return raw, nil
}

func outpLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(outpClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func outpRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
