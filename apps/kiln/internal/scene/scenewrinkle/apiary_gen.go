package scenewrinkle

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

// Supported procedural pastoral beekeeping & honey-farm prop presets for BuildApiary.
const (
	ApiaryTypeLangstrothHive = "langstroth-hive"
	ApiaryTypeStrawSkep      = "straw-skep"
	ApiaryTypeHoneyExtractor = "honey-extractor"
	ApiaryTypeCombFrameRack  = "comb-frame-rack"
	ApiaryTypeSmokerBench    = "smoker-bench"
	ApiaryTypePollinatorBed  = "pollinator-bed"
	ApiaryTypeHoneyStall     = "honey-stall"
	ApiaryTypeMeadowApiary   = "meadow-apiary"
)

// Supported material and lighting styles for BuildApiary.
const (
	ApiaryStyleMeadowPastel = "meadow-pastel"
	ApiaryStyleNaturalCedar = "natural-cedar"
	ApiaryStyleCottageWhite = "cottage-white"
	ApiaryStyleAlpineLarch  = "alpine-larch"
)

// Defaults for procedural apiary & honey-farm prop generation.
const (
	DefaultApiaryType  = ApiaryTypeLangstrothHive
	DefaultApiaryStyle = ApiaryStyleMeadowPastel
	DefaultApiarySeed  = int64(1)
)

// ApiaryTypes returns all 8 supported apiary prop presets in canonical order.
func ApiaryTypes() []string {
	return []string{
		ApiaryTypeLangstrothHive,
		ApiaryTypeStrawSkep,
		ApiaryTypeHoneyExtractor,
		ApiaryTypeCombFrameRack,
		ApiaryTypeSmokerBench,
		ApiaryTypePollinatorBed,
		ApiaryTypeHoneyStall,
		ApiaryTypeMeadowApiary,
	}
}

// ApiaryStyles returns all 4 supported apiary material and lighting styles in canonical order.
func ApiaryStyles() []string {
	return []string{
		ApiaryStyleMeadowPastel,
		ApiaryStyleNaturalCedar,
		ApiaryStyleCottageWhite,
		ApiaryStyleAlpineLarch,
	}
}

// ApiaryOptions configures procedural pastoral beekeeping & honey-farm prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, clean UVs, outward
// unit normals, tangents, and multi-material PBR slots.
type ApiaryOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// ApiaryReport summarizes a generated procedural apiary prop asset.
type ApiaryReport struct {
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

type apryDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func apryDefaultDims(preset string) (apryDefaults, bool) {
	switch preset {
	case ApiaryTypeLangstrothHive:
		return apryDefaults{Width: 0.62, Depth: 0.68, Height: 1.28}, true
	case ApiaryTypeStrawSkep:
		return apryDefaults{Width: 0.72, Depth: 0.72, Height: 1.05}, true
	case ApiaryTypeHoneyExtractor:
		return apryDefaults{Width: 0.82, Depth: 0.82, Height: 1.35}, true
	case ApiaryTypeCombFrameRack:
		return apryDefaults{Width: 1.38, Depth: 0.56, Height: 1.48}, true
	case ApiaryTypeSmokerBench:
		return apryDefaults{Width: 1.55, Depth: 0.72, Height: 1.26}, true
	case ApiaryTypePollinatorBed:
		return apryDefaults{Width: 1.90, Depth: 0.88, Height: 0.96}, true
	case ApiaryTypeHoneyStall:
		return apryDefaults{Width: 2.35, Depth: 1.15, Height: 2.38}, true
	case ApiaryTypeMeadowApiary:
		return apryDefaults{Width: 6.60, Depth: 5.40, Height: 2.65}, true
	default:
		return apryDefaults{}, false
	}
}

type apryStyleSpec struct {
	hiveWoodRGB   [3]float32
	hiveWoodRough float32
	cedarRGB      [3]float32
	cedarRough    float32
	strawRGB      [3]float32
	strawRough    float32
	galvRGB       [3]float32
	galvRough     float32
	steelRGB      [3]float32
	steelRough    float32
	waxRGB        [3]float32
	waxRough      float32
	honeyRGB      [3]float32
	foliageRGB    [3]float32
	petalRGB      [3]float32
	glowRGB       [3]float32
	glowGain      float32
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

func apryResolveStyle(name string) (string, apryStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultApiaryStyle
	}
	switch s {
	case ApiaryStyleMeadowPastel:
		return s, apryStyleSpec{
			hiveWoodRGB:   [3]float32{0.68, 0.79, 0.67},
			hiveWoodRough: 0.54,
			cedarRGB:      [3]float32{0.62, 0.41, 0.24},
			cedarRough:    0.66,
			strawRGB:      [3]float32{0.84, 0.71, 0.38},
			strawRough:    0.84,
			galvRGB:       [3]float32{0.68, 0.71, 0.74},
			galvRough:     0.36,
			steelRGB:      [3]float32{0.80, 0.82, 0.84},
			steelRough:    0.22,
			waxRGB:        [3]float32{0.92, 0.74, 0.24},
			waxRough:      0.38,
			honeyRGB:      [3]float32{0.92, 0.56, 0.10},
			foliageRGB:    [3]float32{0.26, 0.48, 0.22},
			petalRGB:      [3]float32{0.58, 0.42, 0.82},
			glowRGB:       [3]float32{1.00, 0.82, 0.44},
			glowGain:      2.5,
			skyZenith:     "#3d6ea8",
			skyHorizon:    "#d9cfab",
			skyGround:     "#3d4d2c",
			fogColor:      "#c6c9b4",
			keyHex:        "#ffe4a8",
			fillHex:       "#b2d4f0",
			ambientHex:    "#8e997e",
			keyIntensity:  2.6,
			fillIntensity: 1.4,
			ambientInt:    0.62,
			iblInt:        0.95,
			fogDensity:    0.005,
		}, nil
	case ApiaryStyleNaturalCedar:
		return s, apryStyleSpec{
			hiveWoodRGB:   [3]float32{0.71, 0.46, 0.26},
			hiveWoodRough: 0.64,
			cedarRGB:      [3]float32{0.52, 0.31, 0.17},
			cedarRough:    0.72,
			strawRGB:      [3]float32{0.78, 0.63, 0.30},
			strawRough:    0.86,
			galvRGB:       [3]float32{0.60, 0.61, 0.62},
			galvRough:     0.42,
			steelRGB:      [3]float32{0.74, 0.75, 0.76},
			steelRough:    0.26,
			waxRGB:        [3]float32{0.89, 0.68, 0.19},
			waxRough:      0.36,
			honeyRGB:      [3]float32{0.85, 0.44, 0.08},
			foliageRGB:    [3]float32{0.23, 0.42, 0.19},
			petalRGB:      [3]float32{0.94, 0.72, 0.16},
			glowRGB:       [3]float32{1.00, 0.74, 0.34},
			glowGain:      2.6,
			skyZenith:     "#2e527d",
			skyHorizon:    "#cfa97c",
			skyGround:     "#383220",
			fogColor:      "#a88e6d",
			keyHex:        "#ffd088",
			fillHex:       "#a4c0db",
			ambientHex:    "#87765c",
			keyIntensity:  2.5,
			fillIntensity: 1.3,
			ambientInt:    0.58,
			iblInt:        0.90,
			fogDensity:    0.006,
		}, nil
	case ApiaryStyleCottageWhite:
		return s, apryStyleSpec{
			hiveWoodRGB:   [3]float32{0.93, 0.92, 0.87},
			hiveWoodRough: 0.48,
			cedarRGB:      [3]float32{0.68, 0.52, 0.35},
			cedarRough:    0.60,
			strawRGB:      [3]float32{0.88, 0.78, 0.48},
			strawRough:    0.82,
			galvRGB:       [3]float32{0.75, 0.78, 0.80},
			galvRough:     0.30,
			steelRGB:      [3]float32{0.84, 0.86, 0.88},
			steelRough:    0.19,
			waxRGB:        [3]float32{0.95, 0.80, 0.30},
			waxRough:      0.35,
			honeyRGB:      [3]float32{0.96, 0.66, 0.16},
			foliageRGB:    [3]float32{0.30, 0.54, 0.27},
			petalRGB:      [3]float32{0.74, 0.54, 0.88},
			glowRGB:       [3]float32{1.00, 0.88, 0.58},
			glowGain:      2.3,
			skyZenith:     "#4e86c4",
			skyHorizon:    "#e6e2cc",
			skyGround:     "#4c5e3a",
			fogColor:      "#d4d8cc",
			keyHex:        "#fff0cc",
			fillHex:       "#c4dff7",
			ambientHex:    "#9ea896",
			keyIntensity:  2.7,
			fillIntensity: 1.6,
			ambientInt:    0.66,
			iblInt:        0.98,
			fogDensity:    0.004,
		}, nil
	case ApiaryStyleAlpineLarch:
		return s, apryStyleSpec{
			hiveWoodRGB:   [3]float32{0.46, 0.56, 0.64},
			hiveWoodRough: 0.58,
			cedarRGB:      [3]float32{0.58, 0.42, 0.25},
			cedarRough:    0.68,
			strawRGB:      [3]float32{0.76, 0.66, 0.39},
			strawRough:    0.85,
			galvRGB:       [3]float32{0.56, 0.59, 0.63},
			galvRough:     0.38,
			steelRGB:      [3]float32{0.78, 0.81, 0.85},
			steelRough:    0.24,
			waxRGB:        [3]float32{0.86, 0.66, 0.21},
			waxRough:      0.40,
			honeyRGB:      [3]float32{0.78, 0.39, 0.09},
			foliageRGB:    [3]float32{0.20, 0.40, 0.24},
			petalRGB:      [3]float32{0.42, 0.52, 0.86},
			glowRGB:       [3]float32{1.00, 0.78, 0.42},
			glowGain:      2.4,
			skyZenith:     "#244978",
			skyHorizon:    "#b7cde0",
			skyGround:     "#2c3b2c",
			fogColor:      "#9fb3c4",
			keyHex:        "#fff2d6",
			fillHex:       "#9ec2e8",
			ambientHex:    "#7c8c99",
			keyIntensity:  2.6,
			fillIntensity: 1.5,
			ambientInt:    0.60,
			iblInt:        0.94,
			fogDensity:    0.006,
		}, nil
	default:
		return "", apryStyleSpec{}, fmt.Errorf("scene: unsupported apiary style %q (want one of: %s)", name, strings.Join(ApiaryStyles(), ", "))
	}
}

type apryResolvedOpts struct {
	preset  string
	style   string
	palette apryStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims apryDefaults
	seed    int64
}

func apryIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func apryResolveOptions(opts ApiaryOptions) (apryResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultApiaryType
	}
	defs, ok := apryDefaultDims(preset)
	if !ok {
		return apryResolvedOpts{}, fmt.Errorf("scene: unsupported apiary type %q (want one of: %s)", opts.Type, strings.Join(ApiaryTypes(), ", "))
	}

	styleName, pal, err := apryResolveStyle(opts.Style)
	if err != nil {
		return apryResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !apryIsPosFinite(w) {
		return apryResolvedOpts{}, fmt.Errorf("scene: apiary width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !apryIsPosFinite(d) {
		return apryResolvedOpts{}, fmt.Errorf("scene: apiary depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !apryIsPosFinite(h) {
		return apryResolvedOpts{}, fmt.Errorf("scene: apiary height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultApiarySeed
	}

	return apryResolvedOpts{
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

// apryRNG is a deterministic xorshift64* PRNG for apiary prop generation.
type apryRNG struct {
	state uint64
}

func apryNewRNG(seed int64) *apryRNG {
	s := uint64(seed) ^ 0x4150525948495645
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &apryRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *apryRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *apryRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *apryRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// apryMeshBuilder accumulates geometry for one PBR material slot.
type apryMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type apryBuilderSet struct {
	hiveWood apryMeshBuilder
	cedar    apryMeshBuilder
	straw    apryMeshBuilder
	galv     apryMeshBuilder
	steel    apryMeshBuilder
	wax      apryMeshBuilder
	honey    apryMeshBuilder
	foliage  apryMeshBuilder
	petal    apryMeshBuilder
	glow     apryMeshBuilder
}

func (bs *apryBuilderSet) AllBuilders() []*apryMeshBuilder {
	return []*apryMeshBuilder{
		&bs.hiveWood,
		&bs.cedar,
		&bs.straw,
		&bs.galv,
		&bs.steel,
		&bs.wax,
		&bs.honey,
		&bs.foliage,
		&bs.petal,
		&bs.glow,
	}
}

func apryClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func apryVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func apryVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func apryVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func apryVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func apryVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func apryVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func apryVecNorm(a [3]float64) [3]float64 {
	l := apryVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func apryToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func apryRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func (b *apryMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64, uScale, vScale float64) {
	nn := apryVecNorm(n)
	base := uint32(len(b.Pos))
	nv := apryToVec3(nn)
	b.Pos = append(b.Pos, apryToVec3(p0), apryToVec3(p1), apryToVec3(p2), apryToVec3(p3))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uScale), Y: 0},
		math3d.Vec2{X: float32(uScale), Y: float32(vScale)},
		math3d.Vec2{X: 0, Y: float32(vScale)},
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *apryMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	if dx < 1e-6 || dy < 1e-6 || dz < 1e-6 {
		return
	}
	// +Z
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1}, dx, dy)
	// -Z
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1}, dx, dy)
	// +X
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0}, dz, dy)
	// -X
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0}, dz, dy)
	// +Y
	b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0}, dx, dz)
	// -Y
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0}, dx, dz)
}

func (b *apryMeshBuilder) AddRotatedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	xf := func(p [3]float64) [3]float64 {
		return apryVecAdd(center, apryRotEuler(p, rx, ry, rz))
	}
	xn := func(n [3]float64) [3]float64 {
		return apryVecNorm(apryRotEuler(n, rx, ry, rz))
	}
	dx, dy, dz := size[0], size[1], size[2]
	// +Z
	b.AddQuad(xf([3]float64{-hx, -hy, hz}), xf([3]float64{hx, -hy, hz}), xf([3]float64{hx, hy, hz}), xf([3]float64{-hx, hy, hz}), xn([3]float64{0, 0, 1}), dx, dy)
	// -Z
	b.AddQuad(xf([3]float64{hx, -hy, -hz}), xf([3]float64{-hx, -hy, -hz}), xf([3]float64{-hx, hy, -hz}), xf([3]float64{hx, hy, -hz}), xn([3]float64{0, 0, -1}), dx, dy)
	// +X
	b.AddQuad(xf([3]float64{hx, -hy, hz}), xf([3]float64{hx, -hy, -hz}), xf([3]float64{hx, hy, -hz}), xf([3]float64{hx, hy, hz}), xn([3]float64{1, 0, 0}), dz, dy)
	// -X
	b.AddQuad(xf([3]float64{-hx, -hy, -hz}), xf([3]float64{-hx, -hy, hz}), xf([3]float64{-hx, hy, hz}), xf([3]float64{-hx, hy, -hz}), xn([3]float64{-1, 0, 0}), dz, dy)
	// +Y
	b.AddQuad(xf([3]float64{-hx, hy, hz}), xf([3]float64{hx, hy, hz}), xf([3]float64{hx, hy, -hz}), xf([3]float64{-hx, hy, -hz}), xn([3]float64{0, 1, 0}), dx, dz)
	// -Y
	b.AddQuad(xf([3]float64{-hx, -hy, -hz}), xf([3]float64{hx, -hy, -hz}), xf([3]float64{hx, -hy, hz}), xf([3]float64{-hx, -hy, hz}), xn([3]float64{0, -1, 0}), dx, dz)
}

func (b *apryMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	if h < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	y1 := y0 + h
	slope := (rBot - rTop) / h
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}
		n0 := apryVecNorm([3]float64{c0, slope, s0})
		n1 := apryVecNorm([3]float64{c1, slope, s1})
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		base := uint32(len(b.Pos))
		b.Pos = append(b.Pos, apryToVec3(p00), apryToVec3(p10), apryToVec3(p11), apryToVec3(p01))
		b.Nrm = append(b.Nrm, apryToVec3(n0), apryToVec3(n1), apryToVec3(n1), apryToVec3(n0))
		b.Uv = append(b.Uv,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: float32(h)},
			math3d.Vec2{X: u0, Y: float32(h)},
		)
		b.Idx = append(b.Idx, base, base+2, base+1, base, base+3, base+2)
	}
	if capTop && rTop > 1e-6 {
		centerIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)})
		b.Nrm = append(b.Nrm, math3d.Vec3{X: 0, Y: 1, Z: 0})
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx + rTop*c), Y: float32(y1), Z: float32(cz + rTop*s)})
			b.Nrm = append(b.Nrm, math3d.Vec3{X: 0, Y: 1, Z: 0})
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(next), ringStart+uint32(i))
		}
	}
	if capBot && rBot > 1e-6 {
		centerIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)})
		b.Nrm = append(b.Nrm, math3d.Vec3{X: 0, Y: -1, Z: 0})
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx + rBot*c), Y: float32(y0), Z: float32(cz + rBot*s)})
			b.Nrm = append(b.Nrm, math3d.Vec3{X: 0, Y: -1, Z: 0})
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(i), ringStart+uint32(next))
		}
	}
}

// AddInside adds the inside of an open vessel or band from y0 up: its wall, which faces the axis, and with floor its bottom.
func (b *apryMeshBuilder) AddInside(cx, y0, cz, rBot, rTop, height float64, segs int, floor bool) {
	firstVert, firstIdx := len(b.Nrm), len(b.Idx)
	b.AddCylinder(cx, y0, cz, rBot, rTop, height, segs, floor, false)
	for i := firstVert; i < len(b.Nrm); i++ {
		b.Nrm[i] = b.Nrm[i].Scale(-1)
	}
	for i := firstIdx; i+2 < len(b.Idx); i += 3 {
		b.Idx[i+1], b.Idx[i+2] = b.Idx[i+2], b.Idx[i+1]
	}
}

func (b *apryMeshBuilder) AddCylinderBetween(a, c [3]float64, rA, rC float64, segs int, capA, capC bool) {
	dir := apryVecSub(c, a)
	length := apryVecLen(dir)
	if length < 1e-6 || (rA < 1e-6 && rC < 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	axis := apryVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(apryVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	u := apryVecNorm(apryVecCross(axis, ref))
	v := apryVecNorm(apryVecCross(axis, u))
	slope := (rA - rC) / length

	ptAt := func(origin [3]float64, rad, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return apryVecAdd(origin, apryVecAdd(apryVecScale(u, rad*ca), apryVecScale(v, rad*sa)))
	}
	nrmAt := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := apryVecAdd(apryVecScale(u, ca), apryVecScale(v, sa))
		return apryVecNorm(apryVecAdd(radial, apryVecScale(axis, slope)))
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		p00 := ptAt(a, rA, a0)
		p10 := ptAt(a, rA, a1)
		p11 := ptAt(c, rC, a1)
		p01 := ptAt(c, rC, a0)
		n0 := nrmAt(a0)
		n1 := nrmAt(a1)
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		base := uint32(len(b.Pos))
		b.Pos = append(b.Pos, apryToVec3(p00), apryToVec3(p10), apryToVec3(p11), apryToVec3(p01))
		b.Nrm = append(b.Nrm, apryToVec3(n0), apryToVec3(n1), apryToVec3(n1), apryToVec3(n0))
		b.Uv = append(b.Uv,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: float32(length)},
			math3d.Vec2{X: u0, Y: float32(length)},
		)
		b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
	}
	if capA && rA > 1e-6 {
		negAxis := apryVecScale(axis, -1)
		centerIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, apryToVec3(a))
		b.Nrm = append(b.Nrm, apryToVec3(negAxis))
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			b.Pos = append(b.Pos, apryToVec3(ptAt(a, rA, ang)))
			b.Nrm = append(b.Nrm, apryToVec3(negAxis))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(next), ringStart+uint32(i))
		}
	}
	if capC && rC > 1e-6 {
		centerIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, apryToVec3(c))
		b.Nrm = append(b.Nrm, apryToVec3(axis))
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			b.Pos = append(b.Pos, apryToVec3(ptAt(c, rC, ang)))
			b.Nrm = append(b.Nrm, apryToVec3(axis))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(i), ringStart+uint32(next))
		}
	}
}

func (b *apryMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, rings, segs int) {
	if rx < 1e-6 || ry < 1e-6 || rz < 1e-6 {
		return
	}
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	base := uint32(len(b.Pos))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := math.Pi * v
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := 2.0 * math.Pi * u
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			p := [3]float64{center[0] + rx*nx, center[1] + ry*ny, center[2] + rz*nz}
			n := apryVecNorm([3]float64{nx / rx, ny / ry, nz / rz})
			b.Pos = append(b.Pos, apryToVec3(p))
			b.Nrm = append(b.Nrm, apryToVec3(n))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			i0 := base + uint32(r)*stride + uint32(s)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			if r > 0 {
				b.Idx = append(b.Idx, i0, i1, i2)
			}
			if r < rings-1 {
				b.Idx = append(b.Idx, i1, i3, i2)
			}
		}
	}
}

func (b *apryMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorR < 1e-6 || minorR < 1e-6 {
		return
	}
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 5 {
		minorSegs = 5
	}
	base := uint32(len(b.Pos))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := 2.0 * math.Pi * u
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := 2.0 * math.Pi * v
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			lp := [3]float64{r * ct, minorR * sp, r * st}
			ln := [3]float64{cp * ct, sp, cp * st}
			p := apryVecAdd(center, apryRotEuler(lp, rx, ry, rz))
			n := apryVecNorm(apryRotEuler(ln, rx, ry, rz))
			b.Pos = append(b.Pos, apryToVec3(p))
			b.Nrm = append(b.Nrm, apryToVec3(n))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(u * 2.0), Y: float32(v)})
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			b.Idx = append(b.Idx, i0, i2, i1, i1, i2, i3)
		}
	}
}

func (b *apryMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	if len(b.Pos) == 0 {
		return
	}
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	needNorm := math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
		if needNorm {
			n := apryVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = apryToVec3(n)
		}
	}
}

func (b *apryMeshBuilder) InternalAppendFrom(src *apryMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := apryVecAdd(offset, apryRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := apryVecNorm(apryRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, apryToVec3(pr))
		b.Nrm = append(b.Nrm, apryToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func apryAppendSet(dst, src *apryBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func aprySetBoundsY(bs *apryBuilderSet) (float64, float64) {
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
// Reusable pastoral apiary sub-props
// -----------------------------------------------------------------------------

// apryAddGardenLantern builds a rustic metal-framed garden lantern with a warm emissive core.
func apryAddGardenLantern(bs *apryBuilderSet, topAnchor [3]float64, bodyH, bodyW float64) {
	x, yTop, z := topAnchor[0], topAnchor[1], topAnchor[2]
	if bodyH < 0.12 {
		bodyH = 0.12
	}
	if bodyW < 0.08 {
		bodyW = 0.08
	}
	hw := bodyW * 0.5
	// Hanging bail ring & vented galvanized cap.
	bs.galv.AddTorus([3]float64{x, yTop - 0.018, z}, 0.020, 0.004, 10, 5, math.Pi*0.5, 0, 0)
	bs.galv.AddCylinder(x, yTop-0.065, z, hw*1.25, hw*0.35, 0.042, 8, true, true)
	yBot := yTop - 0.065 - bodyH
	// Base tray.
	bs.galv.AddBox(x-hw*1.12, yBot-0.022, z-hw*1.12, x+hw*1.12, yBot, z+hw*1.12)
	// Four corner guard struts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.galv.AddBox(x+sx*hw-0.007, yBot, z+sz*hw-0.007, x+sx*hw+0.007, yTop-0.065, z+sz*hw+0.007)
		}
	}
	// Warm glowing lantern core.
	bs.glow.AddCylinder(x, yBot+0.012, z, hw*0.66, hw*0.60, bodyH-0.024, 10, true, true)
}

// apryAddHoneyJar builds a translucent amber glass honey jar with a galvanized lid and wax seal.
func apryAddHoneyJar(bs *apryBuilderSet, baseCenter [3]float64, r, h float64) {
	x, y0, z := baseCenter[0], baseCenter[1], baseCenter[2]
	bodyH := h * 0.72
	neckH := h * 0.14
	lidH := h * 0.14
	// Inner golden honey core & outer translucent amber jar shell.
	bs.wax.AddCylinder(x, y0+0.008, z, r*0.76, r*0.74, bodyH*0.84, 12, true, true)
	bs.honey.AddCylinder(x, y0, z, r, r*0.96, bodyH, 14, true, true)
	bs.honey.AddCylinder(x, y0+bodyH, z, r*0.96, r*0.74, neckH, 12, false, false)
	// Galvanized/metal twist-off lid.
	bs.galv.AddCylinder(x, y0+bodyH+neckH, z, r*0.80, r*0.78, lidH, 12, true, true)
	// Cream/wood label wrap band around mid-jar.
	bs.hiveWood.AddCylinder(x, y0+bodyH*0.28, z, r*1.015, r*1.01, bodyH*0.36, 12, false, false)
	bs.hiveWood.AddInside(x, y0+bodyH*0.28, z, r*0.985, r*0.985, bodyH*0.36, 12, false)
}

// apryAddCombFrame builds a removable Langstroth wooden honeycomb frame filled with beeswax comb.
func apryAddCombFrame(bs *apryBuilderSet, center [3]float64, frameW, frameH, frameT float64, rx, ry, rz float64) {
	var local apryBuilderSet
	hw := frameW * 0.5
	hh := frameH * 0.5
	ht := frameT * 0.5
	barT := max(0.014, frameH*0.075)
	lugExt := max(0.024, frameW*0.065)

	// Top bar with overhanging frame lugs.
	local.cedar.AddBox(-hw-lugExt, hh-barT, -ht, hw+lugExt, hh, ht)
	// Bottom bar.
	local.cedar.AddBox(-hw, -hh, -ht*0.85, hw, -hh+barT*0.8, ht*0.85)
	// Left & right vertical end bars.
	local.cedar.AddBox(-hw, -hh, -ht, -hw+barT*0.85, hh-barT, ht)
	local.cedar.AddBox(hw-barT*0.85, -hh, -ht, hw, hh-barT, ht)
	// Golden beeswax honeycomb foundation slab.
	combInset := barT * 0.9
	local.wax.AddBox(-hw+combInset, -hh+combInset, -ht*0.58, hw-combInset, hh-barT-0.004, ht*0.58)
	// Raised honey-comb cell ribs across both faces.
	cols := 5
	rows := 3
	cw := (frameW - 2*combInset) / float64(cols)
	ch := (frameH - barT - combInset) / float64(rows)
	for c := range cols {
		cx := -hw + combInset + (float64(c)+0.5)*cw
		for r := range rows {
			cy := -hh + combInset + (float64(r)+0.5)*ch
			local.wax.AddBox(cx-cw*0.32, cy-ch*0.32, -ht*0.72, cx+cw*0.32, cy+ch*0.32, ht*0.72)
		}
	}
	apryAppendSet(bs, &local, center, rx, ry, rz, 1.0)
}

// apryAddFlowerCluster adds a cluster of pollinator lavender spikes or golden sunflowers.
func apryAddFlowerCluster(bs *apryBuilderSet, base [3]float64, scale float64, sunflower bool, rng *apryRNG) {
	x, y0, z := base[0], base[1], base[2]
	// Basal foliage tuft.
	bs.foliage.AddSphere([3]float64{x, y0 + 0.05*scale, z}, 0.11*scale, 0.065*scale, 0.11*scale, 5, 8)
	if sunflower {
		stemH := rng.RangeF(0.32, 0.48) * scale
		leanX := rng.RangeF(-0.04, 0.04) * scale
		leanZ := rng.RangeF(-0.04, 0.04) * scale
		top := [3]float64{x + leanX, y0 + stemH, z + leanZ}
		bs.foliage.AddCylinderBetween([3]float64{x, y0, z}, top, 0.014*scale, 0.010*scale, 7, true, true)
		// Two broad leaves along stem.
		bs.foliage.AddRotatedBox([3]float64{x + 0.04*scale, y0 + stemH*0.45, z}, [3]float64{0.09 * scale, 0.012 * scale, 0.055 * scale}, 0.2, 0.3, 0.35)
		bs.foliage.AddRotatedBox([3]float64{x - 0.04*scale, y0 + stemH*0.62, z + 0.02*scale}, [3]float64{0.08 * scale, 0.012 * scale, 0.050 * scale}, -0.15, -0.4, -0.35)
		// Seed center disk (cedar/dark) and ring of wax-gold petals.
		bs.cedar.AddSphere(top, 0.042*scale, 0.042*scale, 0.020*scale, 5, 8)
		petals := 8
		for i := range petals {
			ang := 2.0 * math.Pi * float64(i) / float64(petals)
			px := top[0] + math.Cos(ang)*0.062*scale
			py := top[1] + math.Sin(ang)*0.062*scale
			bs.wax.AddRotatedBox([3]float64{px, py, top[2] + 0.008*scale}, [3]float64{0.048 * scale, 0.022 * scale, 0.010 * scale}, 0, 0, ang)
		}
		return
	}
	// Lavender pollinator spikes.
	stems := 5
	for i := range stems {
		ang := 2.0*math.Pi*float64(i)/float64(stems) + rng.RangeF(-0.3, 0.3)
		rad := rng.RangeF(0.02, 0.08) * scale
		stemH := rng.RangeF(0.22, 0.36) * scale
		p0 := [3]float64{x + math.Cos(ang)*rad*0.4, y0, z + math.Sin(ang)*rad*0.4}
		p1 := [3]float64{x + math.Cos(ang)*rad, y0 + stemH, z + math.Sin(ang)*rad}
		bs.foliage.AddCylinderBetween(p0, p1, 0.007*scale, 0.005*scale, 6, true, true)
		// Stacked blossom buds along upper third of spike.
		for k := range 3 {
			t := 0.68 + float64(k)*0.15
			bp := [3]float64{
				p0[0] + (p1[0]-p0[0])*t,
				p0[1] + (p1[1]-p0[1])*t,
				p0[2] + (p1[2]-p0[2])*t,
			}
			bs.petal.AddSphere(bp, 0.022*scale, 0.032*scale, 0.022*scale, 4, 6)
		}
	}
}

// -----------------------------------------------------------------------------
// BuildApiary main entry point
// -----------------------------------------------------------------------------

// BuildApiary generates a deterministic procedural pastoral beekeeping & honey-farm
// prop asset aligned flush to y = 0 with clean UVs, outward unit normals, tangents,
// and multi-material PBR slots.
func BuildApiary(opts ApiaryOptions) (*scenemodel.Built, ApiaryReport, error) {
	norm, err := apryResolveOptions(opts)
	if err != nil {
		return nil, ApiaryReport{}, err
	}

	rng := apryNewRNG(norm.seed)
	var bs apryBuilderSet

	switch norm.preset {
	case ApiaryTypeLangstrothHive:
		apryBuildLangstrothHive(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ApiaryTypeStrawSkep:
		apryBuildStrawSkep(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ApiaryTypeHoneyExtractor:
		apryBuildHoneyExtractor(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ApiaryTypeCombFrameRack:
		apryBuildCombFrameRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ApiaryTypeSmokerBench:
		apryBuildSmokerBench(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ApiaryTypePollinatorBed:
		apryBuildPollinatorBed(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ApiaryTypeHoneyStall:
		apryBuildHoneyStall(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ApiaryTypeMeadowApiary:
		apryBuildMeadowApiary(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := aprySetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type aprySlot struct {
		name         string
		builder      *apryMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []aprySlot{
		{
			name:      "hive_wood",
			builder:   &bs.hiveWood,
			color:     math3d.Vec4{X: pal.hiveWoodRGB[0], Y: pal.hiveWoodRGB[1], Z: pal.hiveWoodRGB[2], W: 1.0},
			roughness: pal.hiveWoodRough,
			metallic:  0.02,
		},
		{
			name:      "raw_cedar",
			builder:   &bs.cedar,
			color:     math3d.Vec4{X: pal.cedarRGB[0], Y: pal.cedarRGB[1], Z: pal.cedarRGB[2], W: 1.0},
			roughness: pal.cedarRough,
			metallic:  0.02,
		},
		{
			name:      "woven_straw",
			builder:   &bs.straw,
			color:     math3d.Vec4{X: pal.strawRGB[0], Y: pal.strawRGB[1], Z: pal.strawRGB[2], W: 1.0},
			roughness: pal.strawRough,
			metallic:  0.01,
		},
		{
			name:      "galvanized_metal",
			builder:   &bs.galv,
			color:     math3d.Vec4{X: pal.galvRGB[0], Y: pal.galvRGB[1], Z: pal.galvRGB[2], W: 1.0},
			roughness: pal.galvRough,
			metallic:  0.84,
		},
		{
			name:      "stainless_steel",
			builder:   &bs.steel,
			color:     math3d.Vec4{X: pal.steelRGB[0], Y: pal.steelRGB[1], Z: pal.steelRGB[2], W: 1.0},
			roughness: pal.steelRough,
			metallic:  0.92,
		},
		{
			name:      "beeswax_comb",
			builder:   &bs.wax,
			color:     math3d.Vec4{X: pal.waxRGB[0], Y: pal.waxRGB[1], Z: pal.waxRGB[2], W: 1.0},
			roughness: pal.waxRough,
			metallic:  0.02,
		},
		{
			name:         "amber_honey",
			builder:      &bs.honey,
			color:        math3d.Vec4{X: pal.honeyRGB[0], Y: pal.honeyRGB[1], Z: pal.honeyRGB[2], W: 0.56},
			roughness:    0.09,
			metallic:     0.02,
			transmission: 0.74,
			ior:          1.49,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "meadow_foliage",
			builder:   &bs.foliage,
			color:     math3d.Vec4{X: pal.foliageRGB[0], Y: pal.foliageRGB[1], Z: pal.foliageRGB[2], W: 1.0},
			roughness: 0.78,
			metallic:  0.01,
		},
		{
			name:      "flower_petals",
			builder:   &bs.petal,
			color:     math3d.Vec4{X: pal.petalRGB[0], Y: pal.petalRGB[1], Z: pal.petalRGB[2], W: 1.0},
			roughness: 0.68,
			metallic:  0.01,
		},
		{
			name:      "lantern_glow",
			builder:   &bs.glow,
			color:     math3d.Vec4{X: pal.glowRGB[0], Y: pal.glowRGB[1], Z: pal.glowRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.glowRGB[0] * pal.glowGain,
				Y: pal.glowRGB[1] * pal.glowGain,
				Z: pal.glowRGB[2] * pal.glowGain,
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
			return nil, ApiaryReport{}, fmt.Errorf("scene: apiary %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, ApiaryReport{}, fmt.Errorf("scene: apiary %q produced no geometry", norm.preset)
	}

	nodeName := "apiary_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, ApiaryReport{}, err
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

	report := ApiaryReport{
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
// 1. langstroth-hive: Tiered painted/cedar brood boxes & honey supers on a
//    timber stand with protruding landing board and pitched galvanized roof.
// -----------------------------------------------------------------------------

func apryBuildLangstrothHive(bs *apryBuilderSet, w, d, h float64, rng *apryRNG) {
	boxW := w * 0.78
	boxD := d * 0.76
	hbw, hbd := boxW*0.5, boxD*0.5
	standH := h * 0.23

	// Timber hive stand: 4 cedar legs + cross rails + bottom board.
	legT := 0.055
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * (hbw - legT*0.65)
			lz := sz * (hbd - legT*0.65)
			bs.cedar.AddBox(lx-legT*0.5, 0, lz-legT*0.5, lx+legT*0.5, standH, lz+legT*0.5)
		}
	}
	bs.cedar.AddBox(-hbw, standH-0.06, -hbd+0.02, hbw, standH, -hbd+0.07)
	bs.cedar.AddBox(-hbw, standH-0.06, hbd-0.07, hbw, standH, hbd-0.02)
	bs.cedar.AddBox(-hbw+0.02, standH-0.06, -hbd, -hbw+0.07, standH, hbd)
	bs.cedar.AddBox(hbw-0.07, standH-0.06, -hbd, hbw-0.02, standH, hbd)

	// Bottom board & angled front landing board (+Z).
	yCur := standH
	bs.cedar.AddBox(-hbw-0.015, yCur, -hbd-0.015, hbw+0.015, yCur+0.032, hbd+0.02)
	bs.cedar.AddRotatedBox([3]float64{0, yCur + 0.008, hbd + 0.065}, [3]float64{boxW + 0.02, 0.022, 0.11}, 0.18, 0, 0)
	// Entrance reducer strip & brass mouse-guard plate.
	bs.galv.AddBox(-hbw*0.58, yCur+0.032, hbd-0.01, hbw*0.58, yCur+0.052, hbd+0.018)
	yCur += 0.042

	// Stacked brood boxes (2 deep) & honey super (1 medium).
	tiers := []struct {
		height  float64
		painted bool
	}{
		{h * 0.22, true},
		{h * 0.20, false},
		{h * 0.16, true},
	}
	for idx, tier := range tiers {
		jitterX := rng.RangeF(-0.004, 0.004)
		jitterZ := rng.RangeF(-0.004, 0.004)
		yTop := yCur + tier.height
		target := &bs.hiveWood
		trim := &bs.cedar
		if !tier.painted {
			target = &bs.cedar
			trim = &bs.hiveWood
		}
		target.AddBox(-hbw+jitterX, yCur, -hbd+jitterZ, hbw+jitterX, yTop, hbd+jitterZ)
		// Corner finger-joint trim battens & side hand-hold cleats.
		trim.AddBox(-hbw-0.012+jitterX, yTop-0.048, -0.09+jitterZ, -hbw+0.004+jitterX, yTop-0.020, 0.09+jitterZ)
		trim.AddBox(hbw-0.004+jitterX, yTop-0.048, -0.09+jitterZ, hbw+0.012+jitterX, yTop-0.020, 0.09+jitterZ)
		// Front & rear cleat handles.
		trim.AddBox(-0.10+jitterX, yTop-0.046, hbd-0.002+jitterZ, 0.10+jitterX, yTop-0.022, hbd+0.012+jitterZ)
		trim.AddBox(-0.10+jitterX, yTop-0.046, -hbd-0.012+jitterZ, 0.10+jitterX, yTop-0.022, -hbd+0.002+jitterZ)
		// Thin wax-gold seam accent between stacked boxes.
		if idx < len(tiers)-1 {
			bs.wax.AddBox(-hbw+0.005+jitterX, yTop, -hbd+0.005+jitterZ, hbw-0.005+jitterX, yTop+0.008, hbd-0.005+jitterZ)
		}
		yCur = yTop + 0.008
	}

	// Inner cover rim with small beeswax vent notch.
	bs.cedar.AddBox(-hbw-0.012, yCur, -hbd-0.012, hbw+0.012, yCur+0.026, hbd+0.012)
	bs.wax.AddBox(-0.045, yCur+0.006, hbd+0.008, 0.045, yCur+0.020, hbd+0.018)
	yCur += 0.026

	// Telescoping pitched galvanized roof lid with cedar gable trim.
	roofW := w
	roofD := d
	roofBaseY := yCur
	roofH := max(0.11, h-roofBaseY)
	bs.cedar.AddBox(-hbw-0.026, roofBaseY-0.018, -hbd-0.026, hbw+0.026, roofBaseY+0.024, hbd+0.026)

	slopeLen := math.Hypot(roofW*0.52, roofH)
	pitch := math.Atan2(roofH, roofW*0.52)
	// Left & right pitched galvanized roof panels.
	bs.galv.AddRotatedBox([3]float64{-roofW * 0.25, roofBaseY + roofH*0.50, 0}, [3]float64{slopeLen, 0.018, roofD}, 0, 0, pitch)
	bs.galv.AddRotatedBox([3]float64{roofW * 0.25, roofBaseY + roofH*0.50, 0}, [3]float64{slopeLen, 0.018, roofD}, 0, 0, -pitch)
	// Ridge cap along top peak.
	bs.galv.AddBox(-0.028, roofBaseY+roofH-0.015, -roofD*0.505, 0.028, roofBaseY+roofH+0.018, roofD*0.505)
	// Gable infill triangles approximated with stepped cedar frieze blocks.
	bs.cedar.AddBox(-hbw*0.72, roofBaseY+0.015, -hbd-0.012, hbw*0.72, roofBaseY+roofH*0.48, hbd+0.012)
	bs.cedar.AddBox(-hbw*0.36, roofBaseY+roofH*0.45, -hbd-0.012, hbw*0.36, roofBaseY+roofH*0.82, hbd+0.012)

	// Small meadow flower tuft at the stand base for pastoral grounding.
	apryAddFlowerCluster(bs, [3]float64{-hbw - 0.05, 0, hbd - 0.04}, 0.55, false, rng)
}

// -----------------------------------------------------------------------------
// 2. straw-skep: Traditional woven coiled straw beehive dome on a cedar stand
//    with arched bee entrance, top straw knot, and meadow flowers.
// -----------------------------------------------------------------------------

func apryBuildStrawSkep(bs *apryBuilderSet, w, d, h float64, rng *apryRNG) {
	standH := h * 0.34
	baseR := min(w, d) * 0.44

	// Four-legged cedar stool stand with circular top board.
	legR := baseR * 0.74
	for i := range 4 {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		pBot := [3]float64{math.Cos(ang) * (legR + 0.04), 0, math.Sin(ang) * (legR + 0.04)}
		pTop := [3]float64{math.Cos(ang) * legR, standH - 0.02, math.Sin(ang) * legR}
		bs.cedar.AddCylinderBetween(pBot, pTop, 0.026, 0.024, 8, true, true)
	}
	// Cross stretcher braces.
	bs.cedar.AddCylinderBetween([3]float64{-legR, standH * 0.42, 0}, [3]float64{legR, standH * 0.42, 0}, 0.016, 0.016, 8, true, true)
	bs.cedar.AddCylinderBetween([3]float64{0, standH * 0.42, -legR}, [3]float64{0, standH * 0.42, legR}, 0.016, 0.016, 8, true, true)
	// Circular slatted cedar base deck & protruding landing tongue.
	bs.cedar.AddCylinder(0, standH-0.032, 0, baseR*1.06, baseR*1.08, 0.036, 18, true, true)
	bs.cedar.AddBox(-0.085, standH-0.028, baseR*0.85, 0.085, standH+0.004, baseR*1.22)

	// Woven coiled straw skep dome built from 11 graduated toroidal straw coils.
	skepH := h - standH - 0.06
	coils := 11
	coilMinor := skepH / float64(coils) * 0.56
	for i := range coils {
		t := float64(i) / float64(coils-1)
		// Classic beehive dome profile: slight swell near base, curving smoothly into a crown.
		profile := math.Cos(t * math.Pi * 0.47)
		if t < 0.25 {
			profile = 0.94 + 0.06*math.Sin(t/0.25*math.Pi*0.5)
		}
		majorR := max(0.042, baseR*0.86*profile+rng.RangeF(-0.004, 0.004))
		yCoil := standH + coilMinor + float64(i)*(skepH-coilMinor)/float64(coils)
		bs.straw.AddTorus([3]float64{0, yCoil, 0}, majorR, coilMinor, 20, 8, 0, 0, 0)
	}
	// Solid inner straw core so no gaps show between coils.
	bs.straw.AddCylinder(0, standH+0.01, 0, baseR*0.82, baseR*0.32, skepH*0.86, 16, true, true)
	// Twisted straw top knot finial.
	bs.straw.AddCylinder(0, standH+skepH-0.02, 0, 0.052, 0.024, 0.085, 10, true, true)
	bs.galv.AddTorus([3]float64{0, standH + skepH + 0.005, 0}, 0.048, 0.007, 12, 6, 0, 0, 0)

	// Arched entrance portal at +Z base of skep with wax rim & cedar arch frame.
	bs.cedar.AddBox(-0.062, standH+0.004, baseR*0.78, 0.062, standH+0.092, baseR*0.92)
	bs.wax.AddBox(-0.042, standH+0.010, baseR*0.86, 0.042, standH+0.068, baseR*0.935)

	// Small pastoral wildflowers beside the stool legs.
	apryAddFlowerCluster(bs, [3]float64{baseR * 0.82, 0, baseR * 0.55}, 0.62, true, rng)
	apryAddFlowerCluster(bs, [3]float64{-baseR * 0.78, 0, baseR * 0.48}, 0.58, false, rng)
}

// -----------------------------------------------------------------------------
// 3. honey-extractor: Cylindrical stainless-steel radial honey extractor drum
//    on splayed legs with top gear bridge, hand crank, inner frames & honey gate.
// -----------------------------------------------------------------------------

func apryBuildHoneyExtractor(bs *apryBuilderSet, w, d, h float64, rng *apryRNG) {
	drumR := min(w, d) * 0.37
	legH := h * 0.34
	drumH := h * 0.48
	drumTopY := legH + drumH

	// Three splayed stainless tubular legs with cedar foot pads & cross ring.
	for i := range 3 {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi*0.16
		pBot := [3]float64{math.Cos(ang) * (drumR + 0.09), 0.02, math.Sin(ang) * (drumR + 0.09)}
		pTop := [3]float64{math.Cos(ang) * (drumR * 0.96), legH + 0.16, math.Sin(ang) * (drumR * 0.96)}
		bs.steel.AddCylinderBetween(pBot, pTop, 0.018, 0.018, 10, true, true)
		bs.cedar.AddCylinder(pBot[0], 0, pBot[2], 0.028, 0.024, 0.024, 10, true, true)
	}
	bs.galv.AddTorus([3]float64{0, legH * 0.45, 0}, drumR*1.06, 0.010, 18, 6, 0, 0, 0)

	// Stainless steel extractor drum + rolled upper/lower reinforcement beads + conical sump.
	bs.steel.AddCylinder(0, legH-0.06, 0, drumR*0.26, drumR, 0.065, 20, true, false)
	bs.steel.AddCylinder(0, legH, 0, drumR, drumR, drumH, 24, true, false)
	bs.steel.AddInside(0, legH+0.005, 0, drumR-0.010, drumR-0.010, drumH-0.005, 24, true)
	bs.steel.AddTorus([3]float64{0, drumTopY, 0}, drumR, 0.014, 24, 6, 0, 0, 0)
	bs.galv.AddTorus([3]float64{0, legH + drumH*0.50, 0}, drumR+0.004, 0.008, 24, 6, 0, 0, 0)
	// Side carry handles.
	for _, sx := range []float64{-1, 1} {
		bs.galv.AddTorus([3]float64{sx * (drumR + 0.022), legH + drumH*0.72, 0}, 0.036, 0.008, 12, 6, 0, math.Pi*0.5, 0)
	}

	// Internal spinning frame basket (4 golden beeswax frames visible inside open drum top).
	bs.steel.AddCylinder(0, legH+0.04, 0, 0.016, 0.016, drumH+0.12, 10, true, true)
	for i := range 4 {
		ang := float64(i)*math.Pi*0.5 + rng.RangeF(-0.08, 0.08)
		fx := math.Cos(ang) * drumR * 0.48
		fz := math.Sin(ang) * drumR * 0.48
		apryAddCombFrame(bs, [3]float64{fx, legH + drumH*0.54, fz}, drumR*0.78, drumH*0.66, 0.026, 0, ang+math.Pi*0.5, 0)
	}

	// Translucent amber honey pool inside the lower sump & honey-gate valve spout at +Z.
	bs.honey.AddCylinder(0, legH+0.01, 0, drumR*0.92, drumR*0.92, 0.06, 18, true, true)
	gateY := legH + 0.045
	bs.galv.AddCylinderBetween([3]float64{0, gateY, drumR - 0.01}, [3]float64{0, gateY, drumR + 0.075}, 0.026, 0.022, 10, true, true)
	bs.galv.AddBox(-0.022, gateY-0.015, drumR+0.055, 0.022, gateY+0.052, drumR+0.082)
	// Amber honey stream dripping into a catching jar seated below the honey gate.
	bs.honey.AddCylinder(0, 0.16, drumR+0.068, 0.009, 0.007, gateY-0.16, 8, true, true)
	apryAddHoneyJar(bs, [3]float64{0, 0, drumR + 0.068}, 0.082, 0.21)

	// Top crossbar gear bridge & bevel gear housing.
	bridgeY := drumTopY + 0.025
	bs.galv.AddBox(-drumR-0.03, bridgeY, -0.045, drumR+0.03, bridgeY+0.048, 0.045)
	bs.galv.AddCylinder(0, bridgeY+0.045, 0, 0.068, 0.056, 0.082, 14, true, true)
	// Side crank shaft & turned cedar crank handle.
	crankY := bridgeY + 0.082
	bs.steel.AddCylinderBetween([3]float64{0.05, crankY, 0}, [3]float64{drumR + 0.08, crankY, 0}, 0.012, 0.012, 8, true, true)
	bs.steel.AddCylinderBetween([3]float64{drumR + 0.08, crankY, 0}, [3]float64{drumR + 0.08, crankY + 0.12, 0.02}, 0.011, 0.011, 8, true, true)
	bs.cedar.AddCylinderBetween([3]float64{drumR + 0.08, crankY + 0.12, 0.02}, [3]float64{drumR + 0.17, crankY + 0.12, 0.02}, 0.018, 0.016, 10, true, true)
}

// -----------------------------------------------------------------------------
// 4. comb-frame-rack: Two-tier cedar drying & uncapping honeycomb frame rack
//    with galvanized drip tray, 10 filled beeswax frames, and hanging lantern.
// -----------------------------------------------------------------------------

func apryBuildCombFrameRack(bs *apryBuilderSet, w, d, h float64, rng *apryRNG) {
	hw, hd := w*0.5, d*0.5
	postT := 0.056

	// Four vertical cedar corner posts with upper cross-tie & overhanging lantern arm.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (hw - postT*0.5)
			pz := sz * (hd - postT*0.5)
			bs.cedar.AddBox(px-postT*0.5, 0, pz-postT*0.5, px+postT*0.5, h-0.06, pz+postT*0.5)
		}
	}
	// Side rungs & top painted-wood header rail.
	for _, sx := range []float64{-1, 1} {
		px := sx * (hw - postT*0.5)
		bs.cedar.AddBox(px-0.024, 0.18, -hd+0.02, px+0.024, 0.23, hd-0.02)
		bs.cedar.AddBox(px-0.024, h*0.50, -hd+0.02, px+0.024, h*0.50+0.045, hd-0.02)
		bs.cedar.AddBox(px-0.024, h*0.86, -hd+0.02, px+0.024, h*0.86+0.045, hd-0.02)
	}
	bs.hiveWood.AddBox(-hw, h-0.08, -hd+0.02, hw, h-0.02, -hd+0.07)

	// Lower galvanized honey drip pan resting on the bottom rails.
	bs.galv.AddBox(-hw+0.06, 0.22, -hd+0.04, hw-0.06, 0.26, hd-0.04)
	bs.galv.AddBox(-hw+0.05, 0.26, -hd+0.03, hw-0.05, 0.295, -hd+0.055)
	bs.galv.AddBox(-hw+0.05, 0.26, hd-0.055, hw-0.05, 0.295, hd-0.03)

	// Two tiers of horizontal frame-rest rails & 5 removable honeycomb frames per tier.
	tierYs := []float64{h * 0.50, h * 0.86}
	frameW := d * 0.72
	frameH := h * 0.27
	for _, ty := range tierYs {
		bs.cedar.AddBox(-hw+0.02, ty, -hd+0.06, hw-0.02, ty+0.036, -hd+0.10)
		bs.cedar.AddBox(-hw+0.02, ty, hd-0.10, hw-0.02, ty+0.036, hd-0.06)
		cols := 5
		usableW := w - 0.24
		for i := range cols {
			fx := -usableW*0.5 + (float64(i)+0.5)*usableW/float64(cols)
			tilt := rng.RangeF(-0.04, 0.04)
			apryAddCombFrame(bs, [3]float64{fx, ty - frameH*0.44, 0}, frameW, frameH, 0.032, 0, math.Pi*0.5+tilt, 0)
		}
	}

	// Stainless uncapping knife hanging on the right post.
	bs.steel.AddBox(hw-0.02, h*0.55, -0.015, hw+0.01, h*0.74, 0.015)
	bs.cedar.AddCylinder(hw-0.005, h*0.74, 0, 0.015, 0.014, 0.10, 8, true, true)

	// Warm hanging garden lantern suspended from a left-corner bracket.
	bs.galv.AddCylinderBetween([3]float64{-hw + 0.03, h - 0.05, hd - 0.03}, [3]float64{-hw + 0.03, h - 0.05, hd + 0.14}, 0.009, 0.009, 8, true, true)
	apryAddGardenLantern(bs, [3]float64{-hw + 0.03, h - 0.05, hd + 0.14}, 0.17, 0.10)
}

// -----------------------------------------------------------------------------
// 5. smoker-bench: Beekeeper's cedar workbench with stainless bee smoker,
//    spare honey super, uncapping tools, amber honey jars, and post lantern.
// -----------------------------------------------------------------------------

func apryBuildSmokerBench(bs *apryBuilderSet, w, d, h float64, rng *apryRNG) {
	hw, hd := w*0.5, d*0.5
	tableH := h * 0.68
	legT := 0.064

	// Four cedar workbench legs (rear-left leg extends upward as a lantern post).
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * (hw - 0.07)
			lz := sz * (hd - 0.07)
			topY := tableH - 0.04
			if sx < 0 && sz < 0 {
				topY = h
			}
			bs.cedar.AddBox(lx-legT*0.5, 0, lz-legT*0.5, lx+legT*0.5, topY, lz+legT*0.5)
		}
	}
	// Apron frame & lower slatted storage shelf.
	bs.cedar.AddBox(-hw+0.05, tableH-0.11, -hd+0.05, hw-0.05, tableH-0.04, -hd+0.09)
	bs.cedar.AddBox(-hw+0.05, tableH-0.11, hd-0.09, hw-0.05, tableH-0.04, hd-0.05)
	bs.cedar.AddBox(-hw+0.05, 0.22, -hd+0.06, hw-0.05, 0.255, hd-0.06)
	// Planked workbench top (4 cedar planks).
	planks := 4
	pw := d / float64(planks)
	for i := range planks {
		z0 := -hd + float64(i)*pw + 0.004
		z1 := -hd + float64(i+1)*pw - 0.004
		bs.cedar.AddBox(-hw, tableH-0.04, z0, hw, tableH, z1)
	}

	// Classic stainless-steel bee smoker with conical nozzle & cedar bellows (left-center).
	smX := -hw * 0.42
	smZ := 0.04 + rng.RangeF(-0.03, 0.03)
	bs.steel.AddCylinder(smX, tableH, smZ, 0.056, 0.056, 0.16, 16, true, true)
	bs.steel.AddCylinder(smX, tableH+0.16, smZ, 0.058, 0.018, 0.095, 16, true, true)
	bs.galv.AddTorus([3]float64{smX, tableH + 0.08, smZ}, 0.066, 0.006, 14, 5, 0, 0, 0)
	// Accordion bellows behind smoker chamber.
	bs.cedar.AddRotatedBox([3]float64{smX - 0.085, tableH + 0.075, smZ}, [3]float64{0.018, 0.145, 0.095}, 0, 0, 0.14)
	bs.cedar.AddRotatedBox([3]float64{smX - 0.145, tableH + 0.075, smZ}, [3]float64{0.018, 0.145, 0.095}, 0, 0, -0.18)
	bs.hiveWood.AddBox(smX-0.138, tableH+0.018, smZ-0.038, smX-0.088, tableH+0.132, smZ+0.038)

	// Spare painted honey super box & two leaning honeycomb frames on right side.
	bs.hiveWood.AddBox(hw*0.16, tableH, -0.22, hw*0.86, tableH+0.21, 0.22)
	bs.wax.AddBox(hw*0.21, tableH+0.19, -0.17, hw*0.81, tableH+0.225, 0.17)
	apryAddCombFrame(bs, [3]float64{hw * 0.02, tableH + 0.13, -0.10}, 0.34, 0.24, 0.028, -0.22, 0.18, 0)

	// Two translucent amber honey jars & stainless hive tool on front tabletop.
	apryAddHoneyJar(bs, [3]float64{-0.08, tableH, 0.16}, 0.052, 0.145)
	apryAddHoneyJar(bs, [3]float64{0.06, tableH, 0.18}, 0.046, 0.128)
	bs.steel.AddRotatedBox([3]float64{-0.22, tableH + 0.008, 0.20}, [3]float64{0.21, 0.006, 0.032}, 0, 0.28, 0)

	// Stacked spare hive super on lower shelf.
	bs.hiveWood.AddBox(-0.34, 0.255, -0.22, 0.24, 0.46, 0.22)

	// Post-mounted garden lantern arm on rear-left upright.
	armX := -hw + 0.07
	armZ := -hd + 0.07
	bs.galv.AddCylinderBetween([3]float64{armX, h - 0.04, armZ}, [3]float64{armX + 0.26, h - 0.04, armZ + 0.16}, 0.010, 0.010, 8, true, true)
	apryAddGardenLantern(bs, [3]float64{armX + 0.26, h - 0.04, armZ + 0.16}, 0.18, 0.11)
}

// -----------------------------------------------------------------------------
// 6. pollinator-bed: Raised cedar flower planter trough filled with lavender
//    spikes, sunflowers, foliage, and a mounted mason-bee hotel with lantern.
// -----------------------------------------------------------------------------

func apryBuildPollinatorBed(bs *apryBuilderSet, w, d, h float64, rng *apryRNG) {
	hw, hd := w*0.5, d*0.5
	boxH := h * 0.48
	postT := 0.068

	// Four cedar corner posts + horizontal plank trough walls + galvanized corner straps.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (hw - postT*0.5)
			pz := sz * (hd - postT*0.5)
			topY := boxH + 0.04
			if sx > 0 && sz < 0 {
				topY = h * 0.96
			}
			bs.cedar.AddBox(px-postT*0.5, 0, pz-postT*0.5, px+postT*0.5, topY, pz+postT*0.5)
			bs.galv.AddBox(px-postT*0.56, boxH*0.66, pz-postT*0.56, px+postT*0.56, boxH*0.74, pz+postT*0.56)
		}
	}
	wallT := 0.042
	// Front, back, left, right horizontal timber planks.
	bs.cedar.AddBox(-hw+0.02, 0.04, hd-wallT, hw-0.02, boxH, hd)
	bs.cedar.AddBox(-hw+0.02, 0.04, -hd, hw-0.02, boxH, -hd+wallT)
	bs.cedar.AddBox(-hw, 0.04, -hd+0.02, -hw+wallT, boxH, hd-0.02)
	bs.cedar.AddBox(hw-wallT, 0.04, -hd+0.02, hw, boxH, hd-0.02)
	// Beveled top rim cap.
	bs.cedar.AddBox(-hw-0.025, boxH, -hd-0.025, hw+0.025, boxH+0.036, -hd+wallT+0.018)
	bs.cedar.AddBox(-hw-0.025, boxH, hd-wallT-0.018, hw+0.025, boxH+0.036, hd+0.025)
	bs.cedar.AddBox(-hw-0.025, boxH, -hd, -hw+wallT+0.018, boxH+0.036, hd)
	bs.cedar.AddBox(hw-wallT-0.018, boxH, -hd, hw+0.025, boxH+0.036, hd)

	// Soil & low meadow moss bed inside trough.
	soilY := boxH - 0.04
	bs.foliage.AddBox(-hw+wallT, 0.06, -hd+wallT, hw-wallT, soilY, hd-wallT)

	// Lush rows of lavender spikes and golden sunflowers.
	cols := 6
	for c := range cols {
		fx := -hw + 0.22 + float64(c)*(w-0.44)/float64(cols-1) + rng.RangeF(-0.04, 0.04)
		fz1 := -hd*0.36 + rng.RangeF(-0.06, 0.06)
		fz2 := hd*0.34 + rng.RangeF(-0.06, 0.06)
		apryAddFlowerCluster(bs, [3]float64{fx, soilY, fz1}, rng.RangeF(0.85, 1.05), c%2 == 0, rng)
		apryAddFlowerCluster(bs, [3]float64{fx, soilY, fz2}, rng.RangeF(0.80, 1.00), c%2 == 1, rng)
	}

	// Mason-bee hotel shelter box mounted on the tall rear-right corner post.
	hx := hw - postT*0.5
	hz := -hd + postT*0.5
	bs.cedar.AddBox(hx-0.13, h*0.58, hz-0.09, hx+0.13, h*0.84, hz+0.09)
	// Straw reed nesting tubes packed inside the bee hotel.
	for row := range 3 {
		for col := range 4 {
			tx := hx - 0.075 + float64(col)*0.05
			ty := h*0.63 + float64(row)*0.065
			bs.straw.AddCylinderBetween([3]float64{tx, ty, hz - 0.07}, [3]float64{tx, ty, hz + 0.10}, 0.016, 0.016, 8, true, true)
		}
	}
	// Pitched galvanized mini-roof on the bee hotel + warm garden lantern cap.
	bs.galv.AddRotatedBox([3]float64{hx - 0.08, h * 0.87, hz}, [3]float64{0.19, 0.014, 0.24}, 0, 0, 0.42)
	bs.galv.AddRotatedBox([3]float64{hx + 0.08, h * 0.87, hz}, [3]float64{0.19, 0.014, 0.24}, 0, 0, -0.42)
	bs.glow.AddSphere([3]float64{hx, h * 0.94, hz}, 0.042, 0.048, 0.042, 6, 10)
}

// -----------------------------------------------------------------------------
// 7. honey-stall: Roadside pastoral honey farm market stand with timber canopy,
//    painted counter, tiered translucent amber honey jars, signage & lanterns.
// -----------------------------------------------------------------------------

func apryBuildHoneyStall(bs *apryBuilderSet, w, d, h float64, rng *apryRNG) {
	hw, hd := w*0.5, d*0.5
	counterH := 0.90
	postT := 0.088
	eaveH := h * 0.80

	// Four sturdy cedar canopy corner posts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (hw - 0.10)
			pz := sz * (hd - 0.10)
			bs.cedar.AddBox(px-postT*0.5, 0, pz-postT*0.5, px+postT*0.5, eaveH, pz+postT*0.5)
		}
	}

	// Painted counter body & cedar serving ledge.
	bs.hiveWood.AddBox(-hw+0.12, 0.04, -hd+0.12, hw-0.12, counterH-0.04, hd-0.16)
	bs.cedar.AddBox(-hw+0.06, counterH-0.05, -hd+0.08, hw-0.06, counterH, hd-0.04)
	// Decorative front timber wainscot pilasters.
	for i := range 5 {
		px := -hw + 0.22 + float64(i)*(w-0.44)/4.0
		bs.cedar.AddBox(px-0.025, 0.06, hd-0.17, px+0.025, counterH-0.05, hd-0.13)
	}

	// Stepped two-tier cedar display riser & rows of translucent amber honey jars.
	bs.cedar.AddBox(-hw+0.26, counterH, -0.22, hw-0.26, counterH+0.11, 0.04)
	bs.cedar.AddBox(-hw+0.34, counterH+0.11, -0.24, hw-0.34, counterH+0.22, -0.06)

	// Upper tier: 5 large amber honey jars.
	for i := range 5 {
		jx := -hw + 0.50 + float64(i)*(w-1.00)/4.0 + rng.RangeF(-0.015, 0.015)
		apryAddHoneyJar(bs, [3]float64{jx, counterH + 0.22, -0.15}, 0.058, 0.165)
	}
	// Middle tier: 6 medium amber honey jars.
	for i := range 6 {
		jx := -hw + 0.40 + float64(i)*(w-0.80)/5.0 + rng.RangeF(-0.015, 0.015)
		apryAddHoneyJar(bs, [3]float64{jx, counterH + 0.11, -0.04}, 0.048, 0.138)
	}
	// Front ledge: golden beeswax comb slabs & small honey tasting jars.
	bs.wax.AddBox(-0.62, counterH, 0.16, -0.34, counterH+0.065, 0.34)
	bs.wax.AddBox(0.36, counterH, 0.16, 0.64, counterH+0.065, 0.34)
	apryAddHoneyJar(bs, [3]float64{-0.08, counterH, 0.24}, 0.042, 0.115)
	apryAddHoneyJar(bs, [3]float64{0.08, counterH, 0.24}, 0.042, 0.115)

	// Overhead painted signboard with beeswax honeycomb emblem.
	bs.cedar.AddBox(-hw+0.08, eaveH-0.06, hd-0.14, hw-0.08, eaveH, hd-0.06)
	bs.hiveWood.AddBox(-0.68, eaveH-0.30, hd-0.12, 0.68, eaveH-0.05, hd-0.07)
	bs.wax.AddCylinderBetween([3]float64{0, eaveH - 0.175, hd - 0.07}, [3]float64{0, eaveH - 0.175, hd - 0.05}, 0.085, 0.085, 6, true, true)

	// Pitched galvanized canopy roof with ridge beam & cedar eaves.
	roofH := h - eaveH
	slopeLen := math.Hypot(d*0.56, roofH)
	pitch := math.Atan2(roofH, d*0.56)
	bs.galv.AddRotatedBox([3]float64{0, eaveH + roofH*0.50, -d * 0.26}, [3]float64{w + 0.14, 0.024, slopeLen}, -pitch, 0, 0)
	bs.galv.AddRotatedBox([3]float64{0, eaveH + roofH*0.50, d * 0.26}, [3]float64{w + 0.14, 0.024, slopeLen}, pitch, 0, 0)
	bs.cedar.AddBox(-hw-0.07, h-0.04, -0.04, hw+0.07, h+0.01, 0.04)

	// Two warm glowing garden lanterns hanging beneath the front eaves.
	apryAddGardenLantern(bs, [3]float64{-hw + 0.24, eaveH - 0.04, hd - 0.08}, 0.19, 0.11)
	apryAddGardenLantern(bs, [3]float64{hw - 0.24, eaveH - 0.04, hd - 0.08}, 0.19, 0.11)

	// Fresh meadow flowers in a small crate beside the right post.
	bs.cedar.AddBox(hw-0.36, 0, hd-0.02, hw-0.04, 0.24, hd+0.26)
	apryAddFlowerCluster(bs, [3]float64{hw - 0.20, 0.22, hd + 0.12}, 0.72, false, rng)
}

// -----------------------------------------------------------------------------
// 8. meadow-apiary: Complete composed pastoral bee yard diorama with 3 stacked
//    Langstroth hives, woven straw skep, pollinator flower bed, smoker bench,
//    honey stall, and split-rail cedar timber fence.
// -----------------------------------------------------------------------------

func apryBuildMeadowApiary(bs *apryBuilderSet, w, d, h float64, rng *apryRNG) {
	hw, hd := w*0.5, d*0.5
	groundH := 0.12

	// Layered pastoral meadow grass plinth with stepped gravel work apron.
	bs.foliage.AddBox(-hw, 0, -hd, hw, groundH, hd)
	bs.cedar.AddBox(-hw, 0, -hd, hw, groundH*0.55, -hd+0.08)
	bs.cedar.AddBox(-hw, 0, hd-0.08, hw, groundH*0.55, hd)
	// Flagstone/timber stepping pads leading from front gate to hives & stall.
	for i := range 5 {
		pz := hd - 0.55 - float64(i)*0.78
		px := -0.35 + math.Sin(float64(i)*0.8)*0.22
		bs.galv.AddBox(px-0.28, groundH, pz-0.22, px+0.28, groundH+0.022, pz+0.22)
	}

	// Split-rail cedar timber fence wrapping rear (-Z) and left (-X) perimeter.
	fenceH := 1.02
	rearPosts := 7
	for i := range rearPosts {
		px := -hw + 0.22 + float64(i)*(w-0.44)/float64(rearPosts-1)
		bs.cedar.AddBox(px-0.05, groundH, -hd+0.14, px+0.05, groundH+fenceH, -hd+0.24)
	}
	bs.cedar.AddBox(-hw+0.20, groundH+0.36, -hd+0.16, hw-0.20, groundH+0.44, -hd+0.22)
	bs.cedar.AddBox(-hw+0.20, groundH+0.78, -hd+0.16, hw-0.20, groundH+0.86, -hd+0.22)

	leftPosts := 5
	for i := range leftPosts {
		pz := -hd + 0.22 + float64(i)*(d-0.44)/float64(leftPosts-1)
		bs.cedar.AddBox(-hw+0.14, groundH, pz-0.05, -hw+0.24, groundH+fenceH, pz+0.05)
	}
	bs.cedar.AddBox(-hw+0.16, groundH+0.36, -hd+0.20, -hw+0.22, groundH+0.44, hd-0.20)
	bs.cedar.AddBox(-hw+0.16, groundH+0.78, -hd+0.20, -hw+0.22, groundH+0.86, hd-0.20)

	// Tall entrance lantern post at front-left fence corner.
	bs.cedar.AddBox(-hw+0.12, groundH, hd-0.26, -hw+0.26, groundH+1.82, hd-0.12)
	bs.galv.AddCylinderBetween([3]float64{-hw + 0.19, groundH + 1.76, hd - 0.19}, [3]float64{-hw + 0.44, groundH + 1.76, hd - 0.19}, 0.011, 0.011, 8, true, true)
	apryAddGardenLantern(bs, [3]float64{-hw + 0.44, groundH + 1.76, hd - 0.19}, 0.20, 0.12)

	// 1. Three Langstroth stacked beehives aligned along the sunlit rear meadow row.
	hiveXs := []float64{-1.85, -0.82, 0.22}
	for i, hx := range hiveXs {
		var hive apryBuilderSet
		hh := 1.24 + float64(i%2)*0.12
		apryBuildLangstrothHive(&hive, 0.62, 0.68, hh, rng)
		yaw := rng.RangeF(-0.08, 0.08)
		apryAppendSet(bs, &hive, [3]float64{hx, groundH, -hd + 1.10}, 0, yaw, 0, 1.0)
	}

	// 2. Traditional woven straw skep tucked into the rear-left corner.
	var skep apryBuilderSet
	apryBuildStrawSkep(&skep, 0.72, 0.72, 1.05, rng)
	apryAppendSet(bs, &skep, [3]float64{-hw + 0.88, groundH, -hd + 2.25}, 0, 0.35, 0, 1.0)

	// 3. Lush pollinator flower planter trough bordering the front-left meadow.
	var bed apryBuilderSet
	apryBuildPollinatorBed(&bed, 1.90, 0.88, 0.96, rng)
	apryAppendSet(bs, &bed, [3]float64{-1.65, groundH, hd - 1.05}, 0, 0.04, 0, 1.0)

	// 4. Beekeeper's smoker workbench in the center-right prep zone.
	var bench apryBuilderSet
	apryBuildSmokerBench(&bench, 1.55, 0.72, 1.26, rng)
	apryAppendSet(bs, &bench, [3]float64{1.95, groundH, -hd + 1.35}, 0, -0.18, 0, 1.0)

	// 5. Roadside honey jar market stall on the front-right yard edge.
	var stall apryBuilderSet
	apryBuildHoneyStall(&stall, 2.35, 1.15, min(2.38, h-groundH), rng)
	apryAppendSet(bs, &stall, [3]float64{1.65, groundH, hd - 1.20}, 0, -0.12, 0, 1.0)

	// 6. Stainless honey extractor parked beside the workbench.
	var ext apryBuilderSet
	apryBuildHoneyExtractor(&ext, 0.82, 0.82, 1.35, rng)
	apryAppendSet(bs, &ext, [3]float64{0.95, groundH, -0.15}, 0, 0.25, 0, 0.94)

	// Scattered wild meadow flower clusters along the fence line.
	for i := range 5 {
		fx := -hw + 0.55 + float64(i)*1.30
		apryAddFlowerCluster(bs, [3]float64{fx, groundH, -hd + 0.42}, 0.85, i%2 == 0, rng)
	}
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with pastoral apiary lighting
// -----------------------------------------------------------------------------

// BuildApiarySceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// pastoral beekeeping & honey-farm prop GLB asset under style-matched lighting.
func BuildApiarySceneDoc(glbRelPath string, report ApiaryReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.8, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.8, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.8, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.45)

	az := 0.48
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.95, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := apryLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := apryResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = apryResolveStyle(DefaultApiaryStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(160.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.04)
	fogMaxOp := float32(0.22)

	modelID := "apiary_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    apryRoundF32(camX),
			Y:    apryRoundF32(camY),
			PosZ: apryRoundF32(camZ),
			RotX: apryRoundF32(camPitch),
			RotY: apryRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "meadow_sun",
			Name: "Meadow Sun Light",
			X:    apryRoundF32(cx - dist*0.55),
			Y:    apryRoundF32(cy + dist*1.15),
			PosZ: apryRoundF32(cz + dist*0.65),
			RotX: -0.62,
			RotY: -0.50,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "meadow_fill",
			Name: "Meadow Sky Fill",
			X:    apryRoundF32(cx + spanX*0.72),
			Y:    apryRoundF32(max(1.8, spanY*0.92)),
			PosZ: apryRoundF32(cz - spanZ*0.48),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     apryRoundF32(max(14.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Apiary " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Apiary - " + report.Type,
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
				HeightFalloff: 0.14,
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

// BuildApiarySceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated apiary prop asset.
func BuildApiarySceneYAML(glbRelPath string, report ApiaryReport) ([]byte, error) {
	doc := BuildApiarySceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate apiary scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode apiary scene: %w", err)
	}
	return raw, nil
}

func apryLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(apryClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func apryRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
