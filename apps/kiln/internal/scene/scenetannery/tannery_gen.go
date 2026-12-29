package scenetannery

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

// Supported procedural medieval leatherworking & hide tannery prop presets for BuildTannery.
const (
	TanneryTypeHideFrame      = "hide-frame"
	TanneryTypeSoakingVat     = "soaking-vat"
	TanneryTypeFleshingBeam   = "fleshing-beam"
	TanneryTypeLeatherRack    = "leather-rack"
	TanneryTypeStitchingHorse = "stitching-horse"
	TanneryTypeBarkBarrel     = "bark-barrel"
	TanneryTypeDryingLine     = "drying-line"
	TanneryTypeTanneryYard    = "tannery-yard"
)

// Supported material and lighting styles for BuildTannery.
const (
	TanneryStyleMedievalOak  = "medieval-oak"
	TanneryStyleNordicBirch  = "nordic-birch"
	TanneryStyleFrontierPine = "frontier-pine"
	TanneryStyleGuildWalnut  = "guild-walnut"
)

// Defaults for procedural tannery prop generation.
const (
	DefaultTanneryType  = TanneryTypeHideFrame
	DefaultTanneryStyle = TanneryStyleMedievalOak
	DefaultTannerySeed  = int64(1)
)

// TanneryTypes returns all 8 supported tannery prop presets in canonical order.
func TanneryTypes() []string {
	return []string{
		TanneryTypeHideFrame,
		TanneryTypeSoakingVat,
		TanneryTypeFleshingBeam,
		TanneryTypeLeatherRack,
		TanneryTypeStitchingHorse,
		TanneryTypeBarkBarrel,
		TanneryTypeDryingLine,
		TanneryTypeTanneryYard,
	}
}

// TanneryStyles returns all 4 supported tannery material and lighting styles in canonical order.
func TanneryStyles() []string {
	return []string{
		TanneryStyleMedievalOak,
		TanneryStyleNordicBirch,
		TanneryStyleFrontierPine,
		TanneryStyleGuildWalnut,
	}
}

// TanneryOptions configures procedural medieval leatherworking & hide tannery prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, clean UVs, outward
// unit normals, tangents, and multi-material PBR slots.
type TanneryOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// TanneryReport summarizes a generated procedural tannery prop asset.
type TanneryReport struct {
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

type tnryDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func tnryDefaultDims(preset string) (tnryDefaults, bool) {
	switch preset {
	case TanneryTypeHideFrame:
		return tnryDefaults{Width: 1.65, Depth: 0.72, Height: 1.88}, true
	case TanneryTypeSoakingVat:
		return tnryDefaults{Width: 1.48, Depth: 1.48, Height: 1.04}, true
	case TanneryTypeFleshingBeam:
		return tnryDefaults{Width: 0.76, Depth: 1.56, Height: 1.08}, true
	case TanneryTypeLeatherRack:
		return tnryDefaults{Width: 1.68, Depth: 0.78, Height: 1.72}, true
	case TanneryTypeStitchingHorse:
		return tnryDefaults{Width: 0.56, Depth: 1.18, Height: 1.06}, true
	case TanneryTypeBarkBarrel:
		return tnryDefaults{Width: 0.86, Depth: 0.86, Height: 1.02}, true
	case TanneryTypeDryingLine:
		return tnryDefaults{Width: 3.10, Depth: 0.82, Height: 2.28}, true
	case TanneryTypeTanneryYard:
		return tnryDefaults{Width: 6.80, Depth: 5.60, Height: 2.85}, true
	default:
		return tnryDefaults{}, false
	}
}

type tnryStyleSpec struct {
	oakRGB        [3]float32
	oakRough      float32
	rawhideRGB    [3]float32
	rawhideRough  float32
	leatherRGB    [3]float32
	leatherRough  float32
	ironRGB       [3]float32
	ironRough     float32
	steelRGB      [3]float32
	steelRough    float32
	twineRGB      [3]float32
	waterRGB      [3]float32
	barkRGB       [3]float32
	stoneRGB      [3]float32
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

func tnryResolveStyle(name string) (string, tnryStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultTanneryStyle
	}
	switch s {
	case TanneryStyleMedievalOak:
		return s, tnryStyleSpec{
			oakRGB:        [3]float32{0.34, 0.23, 0.14},
			oakRough:      0.72,
			rawhideRGB:    [3]float32{0.78, 0.67, 0.49},
			rawhideRough:  0.66,
			leatherRGB:    [3]float32{0.44, 0.16, 0.11},
			leatherRough:  0.46,
			ironRGB:       [3]float32{0.18, 0.18, 0.20},
			ironRough:     0.44,
			steelRGB:      [3]float32{0.70, 0.72, 0.74},
			steelRough:    0.26,
			twineRGB:      [3]float32{0.66, 0.56, 0.39},
			waterRGB:      [3]float32{0.20, 0.13, 0.08},
			barkRGB:       [3]float32{0.30, 0.19, 0.11},
			stoneRGB:      [3]float32{0.44, 0.43, 0.40},
			glowRGB:       [3]float32{1.00, 0.72, 0.32},
			glowGain:      2.8,
			skyZenith:     "#202833",
			skyHorizon:    "#6e6254",
			skyGround:     "#2b231c",
			fogColor:      "#4d4339",
			keyHex:        "#ffd9a3",
			fillHex:       "#8ea8c2",
			ambientHex:    "#6b6054",
			keyIntensity:  2.2,
			fillIntensity: 1.3,
			ambientInt:    0.56,
			iblInt:        0.84,
			fogDensity:    0.011,
		}, nil
	case TanneryStyleNordicBirch:
		return s, tnryStyleSpec{
			oakRGB:        [3]float32{0.64, 0.55, 0.42},
			oakRough:      0.66,
			rawhideRGB:    [3]float32{0.84, 0.78, 0.65},
			rawhideRough:  0.62,
			leatherRGB:    [3]float32{0.56, 0.29, 0.15},
			leatherRough:  0.48,
			ironRGB:       [3]float32{0.26, 0.28, 0.31},
			ironRough:     0.40,
			steelRGB:      [3]float32{0.76, 0.79, 0.82},
			steelRough:    0.22,
			twineRGB:      [3]float32{0.74, 0.68, 0.54},
			waterRGB:      [3]float32{0.16, 0.17, 0.15},
			barkRGB:       [3]float32{0.38, 0.28, 0.19},
			stoneRGB:      [3]float32{0.52, 0.54, 0.56},
			glowRGB:       [3]float32{1.00, 0.82, 0.48},
			glowGain:      2.5,
			skyZenith:     "#1d2a3a",
			skyHorizon:    "#7c8e9e",
			skyGround:     "#2c3238",
			fogColor:      "#5a6875",
			keyHex:        "#e8f0fa",
			fillHex:       "#9dbad4",
			ambientHex:    "#6e7a85",
			keyIntensity:  2.3,
			fillIntensity: 1.5,
			ambientInt:    0.60,
			iblInt:        0.90,
			fogDensity:    0.009,
		}, nil
	case TanneryStyleFrontierPine:
		return s, tnryStyleSpec{
			oakRGB:        [3]float32{0.56, 0.38, 0.20},
			oakRough:      0.68,
			rawhideRGB:    [3]float32{0.82, 0.66, 0.42},
			rawhideRough:  0.64,
			leatherRGB:    [3]float32{0.52, 0.26, 0.12},
			leatherRough:  0.44,
			ironRGB:       [3]float32{0.15, 0.14, 0.13},
			ironRough:     0.48,
			steelRGB:      [3]float32{0.66, 0.64, 0.61},
			steelRough:    0.30,
			twineRGB:      [3]float32{0.71, 0.58, 0.36},
			waterRGB:      [3]float32{0.25, 0.15, 0.08},
			barkRGB:       [3]float32{0.36, 0.21, 0.11},
			stoneRGB:      [3]float32{0.54, 0.46, 0.38},
			glowRGB:       [3]float32{1.00, 0.64, 0.24},
			glowGain:      3.0,
			skyZenith:     "#2b211a",
			skyHorizon:    "#9e6d47",
			skyGround:     "#332318",
			fogColor:      "#694b35",
			keyHex:        "#ffc67d",
			fillHex:       "#a89480",
			ambientHex:    "#7a5e46",
			keyIntensity:  2.4,
			fillIntensity: 1.4,
			ambientInt:    0.58,
			iblInt:        0.86,
			fogDensity:    0.010,
		}, nil
	case TanneryStyleGuildWalnut:
		return s, tnryStyleSpec{
			oakRGB:        [3]float32{0.24, 0.15, 0.10},
			oakRough:      0.54,
			rawhideRGB:    [3]float32{0.86, 0.78, 0.62},
			rawhideRough:  0.58,
			leatherRGB:    [3]float32{0.36, 0.10, 0.12},
			leatherRough:  0.36,
			ironRGB:       [3]float32{0.22, 0.21, 0.24},
			ironRough:     0.34,
			steelRGB:      [3]float32{0.78, 0.77, 0.75},
			steelRough:    0.20,
			twineRGB:      [3]float32{0.68, 0.60, 0.46},
			waterRGB:      [3]float32{0.18, 0.10, 0.07},
			barkRGB:       [3]float32{0.25, 0.15, 0.09},
			stoneRGB:      [3]float32{0.39, 0.37, 0.36},
			glowRGB:       [3]float32{1.00, 0.80, 0.40},
			glowGain:      2.7,
			skyZenith:     "#1b1926",
			skyHorizon:    "#6c584e",
			skyGround:     "#241d1a",
			fogColor:      "#453833",
			keyHex:        "#ffe0a8",
			fillHex:       "#9daec4",
			ambientHex:    "#63554d",
			keyIntensity:  2.3,
			fillIntensity: 1.4,
			ambientInt:    0.55,
			iblInt:        0.88,
			fogDensity:    0.008,
		}, nil
	default:
		return "", tnryStyleSpec{}, fmt.Errorf("scene: unsupported tannery style %q (want one of: %s)", name, strings.Join(TanneryStyles(), ", "))
	}
}

type tnryResolvedOpts struct {
	preset  string
	style   string
	palette tnryStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims tnryDefaults
	seed    int64
}

func tnryIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func tnryResolveOptions(opts TanneryOptions) (tnryResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultTanneryType
	}
	defs, ok := tnryDefaultDims(preset)
	if !ok {
		return tnryResolvedOpts{}, fmt.Errorf("scene: unsupported tannery type %q (want one of: %s)", opts.Type, strings.Join(TanneryTypes(), ", "))
	}

	styleName, pal, err := tnryResolveStyle(opts.Style)
	if err != nil {
		return tnryResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !tnryIsPosFinite(w) {
		return tnryResolvedOpts{}, fmt.Errorf("scene: tannery width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !tnryIsPosFinite(d) {
		return tnryResolvedOpts{}, fmt.Errorf("scene: tannery depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !tnryIsPosFinite(h) {
		return tnryResolvedOpts{}, fmt.Errorf("scene: tannery height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTannerySeed
	}

	return tnryResolvedOpts{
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

// tnryRNG is a deterministic xorshift64* PRNG for tannery prop generation.
type tnryRNG struct {
	state uint64
}

func tnryNewRNG(seed int64) *tnryRNG {
	s := uint64(seed) ^ 0x54414e4e45525931
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &tnryRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *tnryRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *tnryRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *tnryRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// tnryMeshBuilder accumulates geometry for one PBR material slot.
type tnryMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type tnryBuilderSet struct {
	oak     tnryMeshBuilder
	rawhide tnryMeshBuilder
	leather tnryMeshBuilder
	iron    tnryMeshBuilder
	steel   tnryMeshBuilder
	twine   tnryMeshBuilder
	water   tnryMeshBuilder
	bark    tnryMeshBuilder
	stone   tnryMeshBuilder
	glow    tnryMeshBuilder
}

func (bs *tnryBuilderSet) AllBuilders() []*tnryMeshBuilder {
	return []*tnryMeshBuilder{
		&bs.oak,
		&bs.rawhide,
		&bs.leather,
		&bs.iron,
		&bs.steel,
		&bs.twine,
		&bs.water,
		&bs.bark,
		&bs.stone,
		&bs.glow,
	}
}

func tnryClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tnryVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func tnryVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func tnryVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func tnryVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func tnryVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func tnryVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func tnryVecNorm(a [3]float64) [3]float64 {
	l := tnryVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func tnryToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func tnryRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func (b *tnryMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64, uScale, vScale float64) {
	nn := tnryVecNorm(n)
	base := uint32(len(b.Pos))
	nv := tnryToVec3(nn)
	b.Pos = append(b.Pos, tnryToVec3(p0), tnryToVec3(p1), tnryToVec3(p2), tnryToVec3(p3))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uScale), Y: 0},
		math3d.Vec2{X: float32(uScale), Y: float32(vScale)},
		math3d.Vec2{X: 0, Y: float32(vScale)},
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *tnryMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *tnryMeshBuilder) AddRotatedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	xf := func(p [3]float64) [3]float64 {
		return tnryVecAdd(center, tnryRotEuler(p, rx, ry, rz))
	}
	xn := func(n [3]float64) [3]float64 {
		return tnryVecNorm(tnryRotEuler(n, rx, ry, rz))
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

func (b *tnryMeshBuilder) AddBeamBetween(a, c [3]float64, thickU, thickV float64) {
	dir := tnryVecSub(c, a)
	length := tnryVecLen(dir)
	if length < 1e-6 || thickU < 1e-6 || thickV < 1e-6 {
		return
	}
	axis := tnryVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(tnryVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	u := tnryVecNorm(tnryVecCross(axis, ref))
	v := tnryVecNorm(tnryVecCross(axis, u))
	hu, hv := thickU*0.5, thickV*0.5

	pt := func(base [3]float64, su, sv float64) [3]float64 {
		return tnryVecAdd(base, tnryVecAdd(tnryVecScale(u, su), tnryVecScale(v, sv)))
	}
	a00, a10, a11, a01 := pt(a, -hu, -hv), pt(a, hu, -hv), pt(a, hu, hv), pt(a, -hu, hv)
	c00, c10, c11, c01 := pt(c, -hu, -hv), pt(c, hu, -hv), pt(c, hu, hv), pt(c, -hu, hv)

	negU := tnryVecScale(u, -1)
	negV := tnryVecScale(v, -1)
	negA := tnryVecScale(axis, -1)

	b.AddQuad(a00, a10, c10, c00, negV, thickU, length)
	b.AddQuad(a10, a11, c11, c10, u, thickV, length)
	b.AddQuad(a11, a01, c01, c11, v, thickU, length)
	b.AddQuad(a01, a00, c00, c01, negU, thickV, length)
	b.AddQuad(a01, a11, a10, a00, negA, thickU, thickV)
	b.AddQuad(c00, c10, c11, c01, axis, thickU, thickV)
}

func (b *tnryMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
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
		n0 := tnryVecNorm([3]float64{c0, slope, s0})
		n1 := tnryVecNorm([3]float64{c1, slope, s1})
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		base := uint32(len(b.Pos))
		b.Pos = append(b.Pos, tnryToVec3(p00), tnryToVec3(p10), tnryToVec3(p11), tnryToVec3(p01))
		b.Nrm = append(b.Nrm, tnryToVec3(n0), tnryToVec3(n1), tnryToVec3(n1), tnryToVec3(n0))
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

func (b *tnryMeshBuilder) AddCylinderBetween(a, c [3]float64, rA, rC float64, segs int, capA, capC bool) {
	dir := tnryVecSub(c, a)
	length := tnryVecLen(dir)
	if length < 1e-6 || (rA < 1e-6 && rC < 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	axis := tnryVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(tnryVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	u := tnryVecNorm(tnryVecCross(axis, ref))
	v := tnryVecNorm(tnryVecCross(axis, u))
	slope := (rA - rC) / length

	ptAt := func(origin [3]float64, rad, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return tnryVecAdd(origin, tnryVecAdd(tnryVecScale(u, rad*ca), tnryVecScale(v, rad*sa)))
	}
	nrmAt := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := tnryVecAdd(tnryVecScale(u, ca), tnryVecScale(v, sa))
		return tnryVecNorm(tnryVecAdd(radial, tnryVecScale(axis, slope)))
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
		b.Pos = append(b.Pos, tnryToVec3(p00), tnryToVec3(p10), tnryToVec3(p11), tnryToVec3(p01))
		b.Nrm = append(b.Nrm, tnryToVec3(n0), tnryToVec3(n1), tnryToVec3(n1), tnryToVec3(n0))
		b.Uv = append(b.Uv,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: float32(length)},
			math3d.Vec2{X: u0, Y: float32(length)},
		)
		b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
	}
	if capA && rA > 1e-6 {
		negAxis := tnryVecScale(axis, -1)
		centerIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, tnryToVec3(a))
		b.Nrm = append(b.Nrm, tnryToVec3(negAxis))
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			b.Pos = append(b.Pos, tnryToVec3(ptAt(a, rA, ang)))
			b.Nrm = append(b.Nrm, tnryToVec3(negAxis))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(next), ringStart+uint32(i))
		}
	}
	if capC && rC > 1e-6 {
		centerIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, tnryToVec3(c))
		b.Nrm = append(b.Nrm, tnryToVec3(axis))
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			b.Pos = append(b.Pos, tnryToVec3(ptAt(c, rC, ang)))
			b.Nrm = append(b.Nrm, tnryToVec3(axis))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(i), ringStart+uint32(next))
		}
	}
}

func (b *tnryMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, rings, segs int) {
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
			n := tnryVecNorm([3]float64{nx / rx, ny / ry, nz / rz})
			b.Pos = append(b.Pos, tnryToVec3(p))
			b.Nrm = append(b.Nrm, tnryToVec3(n))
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

func (b *tnryMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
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
			p := tnryVecAdd(center, tnryRotEuler(lp, rx, ry, rz))
			n := tnryVecNorm(tnryRotEuler(ln, rx, ry, rz))
			b.Pos = append(b.Pos, tnryToVec3(p))
			b.Nrm = append(b.Nrm, tnryToVec3(n))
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

func (b *tnryMeshBuilder) AddLathe(cx, y0, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 {
		return
	}
	if segs < 8 {
		segs = 8
	}
	for k := 0; k < len(profile)-1; k++ {
		r0, py0 := profile[k][0], y0+profile[k][1]
		r1, py1 := profile[k+1][0], y0+profile[k+1][1]
		dr := r1 - r0
		dy := py1 - py0
		segLen := math.Hypot(dr, dy)
		if segLen < 1e-6 || (r0 < 1e-6 && r1 < 1e-6) {
			continue
		}
		nr := dy / segLen
		ny := -dr / segLen
		v0 := float32(k) / float32(len(profile)-1)
		v1 := float32(k+1) / float32(len(profile)-1)
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			p00 := [3]float64{cx + r0*c0, py0, cz + r0*s0}
			p10 := [3]float64{cx + r0*c1, py0, cz + r0*s1}
			p11 := [3]float64{cx + r1*c1, py1, cz + r1*s1}
			p01 := [3]float64{cx + r1*c0, py1, cz + r1*s0}
			n0 := tnryVecNorm([3]float64{nr * c0, ny, nr * s0})
			n1 := tnryVecNorm([3]float64{nr * c1, ny, nr * s1})
			u0 := float32(i) / float32(segs)
			u1 := float32(i+1) / float32(segs)

			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, tnryToVec3(p00), tnryToVec3(p10), tnryToVec3(p11), tnryToVec3(p01))
			b.Nrm = append(b.Nrm, tnryToVec3(n0), tnryToVec3(n1), tnryToVec3(n1), tnryToVec3(n0))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u1, Y: v0},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u0, Y: v1},
			)
			b.Idx = append(b.Idx, base, base+2, base+1, base, base+3, base+2)
		}
	}
}

// addStretchedHide adds a contoured organic rawhide/pelt panel in the XY plane
// centered at (cx, cy, cz) with gentle surface tension undulation.
func (b *tnryMeshBuilder) addStretchedHide(cx, cy, cz, w, h, thick float64, cols, rows int, rng *tnryRNG) {
	if cols < 4 {
		cols = 4
	}
	if rows < 4 {
		rows = 4
	}
	phase := rng.RangeF(0, 2*math.Pi)
	hw, hh := w*0.5, h*0.5
	hz := thick * 0.5

	evalPt := func(u, v float64) (float64, float64, float64) {
		// Organic pelt silhouette: slightly wider at shoulders/haunches, pinched at waist.
		sx := 2*u - 1
		sy := 2*v - 1
		waist := 0.84 + 0.16*math.Cos(sy*math.Pi)
		cornerFlare := 0.08 * math.Abs(sx*sy)
		px := cx + sx*hw*(waist+cornerFlare)
		py := cy + sy*hh*(0.92+0.08*math.Cos(sx*math.Pi))
		pz := cz + 0.014*math.Sin(u*math.Pi)*math.Sin(v*math.Pi)*math.Cos(phase+sx*1.5)
		return px, py, pz
	}

	for r := range rows {
		v0 := float64(r) / float64(rows)
		v1 := float64(r+1) / float64(rows)
		for c := range cols {
			u0 := float64(c) / float64(cols)
			u1 := float64(c+1) / float64(cols)

			x00, y00, z00 := evalPt(u0, v0)
			x10, y10, z10 := evalPt(u1, v0)
			x11, y11, z11 := evalPt(u1, v1)
			x01, y01, z01 := evalPt(u0, v1)

			// Front face (+Z)
			p0 := [3]float64{x00, y00, z00 + hz}
			p1 := [3]float64{x10, y10, z10 + hz}
			p2 := [3]float64{x11, y11, z11 + hz}
			p3 := [3]float64{x01, y01, z01 + hz}
			nf := tnryVecNorm(tnryVecCross(tnryVecSub(p1, p0), tnryVecSub(p3, p0)))
			b.AddQuad(p0, p1, p2, p3, nf, 1.0/float64(cols), 1.0/float64(rows))

			// Back face (-Z)
			q0 := [3]float64{x10, y10, z10 - hz}
			q1 := [3]float64{x00, y00, z00 - hz}
			q2 := [3]float64{x01, y01, z01 - hz}
			q3 := [3]float64{x11, y11, z11 - hz}
			nb := tnryVecScale(nf, -1)
			b.AddQuad(q0, q1, q2, q3, nb, 1.0/float64(cols), 1.0/float64(rows))
		}
	}
}

func (b *tnryMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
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
			n := tnryVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = tnryToVec3(n)
		}
	}
}

func (b *tnryMeshBuilder) InternalAppendFrom(src *tnryMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := tnryVecAdd(offset, tnryRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := tnryVecNorm(tnryRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, tnryToVec3(pr))
		b.Nrm = append(b.Nrm, tnryToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func tnryAppendSet(dst, src *tnryBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func tnrySetBoundsY(bs *tnryBuilderSet) (float64, float64) {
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

// tnryAddLantern adds a hanging wrought-iron tallow lantern with warm emissive core.
func tnryAddLantern(bs *tnryBuilderSet, hookPos [3]float64, scale float64) {
	var local tnryBuilderSet
	// Top hanging ring & chain stem.
	local.iron.AddTorus([3]float64{0, -0.02 * scale, 0}, 0.022*scale, 0.005*scale, 10, 5, math.Pi*0.5, 0, 0)
	local.iron.AddCylinder(0, -0.07*scale, 0, 0.006*scale, 0.006*scale, 0.05*scale, 6, true, true)
	// Conical hood cap.
	local.iron.AddCylinder(0, -0.14*scale, 0, 0.095*scale, 0.024*scale, 0.07*scale, 8, true, true)
	// Base saucer.
	local.iron.AddCylinder(0, -0.34*scale, 0, 0.088*scale, 0.076*scale, 0.032*scale, 8, true, true)
	// 4 vertical cage bars.
	for i := range 4 {
		a := float64(i)*math.Pi*0.5 + math.Pi*0.25
		bx := 0.074 * scale * math.Cos(a)
		bz := 0.074 * scale * math.Sin(a)
		local.iron.AddCylinder(bx, -0.31*scale, bz, 0.007*scale, 0.007*scale, 0.175*scale, 6, true, true)
	}
	// Glowing tallow flame / glass cylinder.
	local.glow.AddCylinder(0, -0.305*scale, 0, 0.052*scale, 0.052*scale, 0.16*scale, 10, true, true)
	tnryAppendSet(bs, &local, hookPos, 0, 0, 0, 1.0)
}

// tnryAddLeatherRoll adds a rolled dyed-leather hide tied with two hemp twine bands.
func tnryAddLeatherRoll(bs *tnryBuilderSet, center [3]float64, length, radius, rx, ry, rz float64) {
	var local tnryBuilderSet
	hl := length * 0.5
	// Outer leather roll cylinder oriented along X.
	local.leather.AddCylinderBetween([3]float64{-hl, 0, 0}, [3]float64{hl, 0, 0}, radius, radius, 14, true, true)
	// Inner parchment rawhide core peeking at the ends.
	local.rawhide.AddCylinderBetween([3]float64{-hl - 0.006, 0, 0}, [3]float64{hl + 0.006, 0, 0}, radius*0.42, radius*0.42, 10, true, true)
	// Two hemp twine tie bands.
	for _, tx := range []float64{-hl * 0.52, hl * 0.52} {
		local.twine.AddTorus([3]float64{tx, 0, 0}, radius*1.02, 0.007, 14, 6, 0, 0, math.Pi*0.5)
	}
	tnryAppendSet(bs, &local, center, rx, ry, rz, 1.0)
}

// tnryAddDrawknife adds a two-handled curved steel fleshing drawknife.
func tnryAddDrawknife(bs *tnryBuilderSet, center [3]float64, scale, rx, ry, rz float64) {
	var local tnryBuilderSet
	// Honed steel curved blade segments.
	local.steel.AddBox(-0.14*scale, -0.018*scale, -0.003*scale, 0.14*scale, 0.018*scale, 0.003*scale)
	local.iron.AddBox(-0.145*scale, 0.012*scale, -0.005*scale, 0.145*scale, 0.022*scale, 0.005*scale)
	// Forged curved tangs leading to twin handles.
	for _, side := range []float64{-1, 1} {
		local.iron.AddCylinderBetween(
			[3]float64{side * 0.14 * scale, 0.005 * scale, 0},
			[3]float64{side * 0.18 * scale, 0.005 * scale, 0.07 * scale},
			0.006*scale, 0.006*scale, 6, true, true,
		)
		// Turned wooden grip handles.
		local.oak.AddCylinderBetween(
			[3]float64{side * 0.18 * scale, 0.005 * scale, 0.065 * scale},
			[3]float64{side * 0.19 * scale, 0.005 * scale, 0.175 * scale},
			0.014*scale, 0.017*scale, 8, true, true,
		)
		local.iron.AddCylinderBetween(
			[3]float64{side * 0.18 * scale, 0.005 * scale, 0.060 * scale},
			[3]float64{side * 0.182 * scale, 0.005 * scale, 0.078 * scale},
			0.016*scale, 0.016*scale, 8, true, true,
		)
	}
	tnryAppendSet(bs, &local, center, rx, ry, rz, 1.0)
}

// BuildTannery generates a deterministic procedural medieval leatherworking & hide
// tannery prop asset aligned flush to y = 0 with clean UVs, outward unit normals,
// tangents, and multi-material PBR slots.
func BuildTannery(opts TanneryOptions) (*scenemodel.Built, TanneryReport, error) {
	norm, err := tnryResolveOptions(opts)
	if err != nil {
		return nil, TanneryReport{}, err
	}

	rng := tnryNewRNG(norm.seed)
	var bs tnryBuilderSet

	switch norm.preset {
	case TanneryTypeHideFrame:
		tnryBuildHideFrame(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TanneryTypeSoakingVat:
		tnryBuildSoakingVat(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TanneryTypeFleshingBeam:
		tnryBuildFleshingBeam(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TanneryTypeLeatherRack:
		tnryBuildLeatherRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TanneryTypeStitchingHorse:
		tnryBuildStitchingHorse(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TanneryTypeBarkBarrel:
		tnryBuildBarkBarrel(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TanneryTypeDryingLine:
		tnryBuildDryingLine(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TanneryTypeTanneryYard:
		tnryBuildTanneryYard(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := tnrySetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type tnrySlot struct {
		name         string
		builder      *tnryMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []tnrySlot{
		{
			name:      "aged_oak",
			builder:   &bs.oak,
			color:     math3d.Vec4{X: pal.oakRGB[0], Y: pal.oakRGB[1], Z: pal.oakRGB[2], W: 1.0},
			roughness: pal.oakRough,
			metallic:  0.02,
		},
		{
			name:        "rawhide_parchment",
			builder:     &bs.rawhide,
			color:       math3d.Vec4{X: pal.rawhideRGB[0], Y: pal.rawhideRGB[1], Z: pal.rawhideRGB[2], W: 1.0},
			roughness:   pal.rawhideRough,
			metallic:    0.01,
			doubleSided: true,
		},
		{
			name:        "dyed_leather",
			builder:     &bs.leather,
			color:       math3d.Vec4{X: pal.leatherRGB[0], Y: pal.leatherRGB[1], Z: pal.leatherRGB[2], W: 1.0},
			roughness:   pal.leatherRough,
			metallic:    0.03,
			doubleSided: true,
		},
		{
			name:      "forged_iron",
			builder:   &bs.iron,
			color:     math3d.Vec4{X: pal.ironRGB[0], Y: pal.ironRGB[1], Z: pal.ironRGB[2], W: 1.0},
			roughness: pal.ironRough,
			metallic:  0.86,
		},
		{
			name:      "drawknife_steel",
			builder:   &bs.steel,
			color:     math3d.Vec4{X: pal.steelRGB[0], Y: pal.steelRGB[1], Z: pal.steelRGB[2], W: 1.0},
			roughness: pal.steelRough,
			metallic:  0.92,
		},
		{
			name:      "hemp_twine",
			builder:   &bs.twine,
			color:     math3d.Vec4{X: pal.twineRGB[0], Y: pal.twineRGB[1], Z: pal.twineRGB[2], W: 1.0},
			roughness: 0.84,
			metallic:  0.01,
		},
		{
			name:         "tannin_water",
			builder:      &bs.water,
			color:        math3d.Vec4{X: pal.waterRGB[0], Y: pal.waterRGB[1], Z: pal.waterRGB[2], W: 0.72},
			roughness:    0.09,
			metallic:     0.02,
			transmission: 0.58,
			ior:          1.33,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "crushed_oak_bark",
			builder:   &bs.bark,
			color:     math3d.Vec4{X: pal.barkRGB[0], Y: pal.barkRGB[1], Z: pal.barkRGB[2], W: 1.0},
			roughness: 0.88,
			metallic:  0.01,
		},
		{
			name:      "cobble_stone",
			builder:   &bs.stone,
			color:     math3d.Vec4{X: pal.stoneRGB[0], Y: pal.stoneRGB[1], Z: pal.stoneRGB[2], W: 1.0},
			roughness: 0.82,
			metallic:  0.02,
		},
		{
			name:      "tallow_glow",
			builder:   &bs.glow,
			color:     math3d.Vec4{X: pal.glowRGB[0], Y: pal.glowRGB[1], Z: pal.glowRGB[2], W: 1.0},
			roughness: 0.16,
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
			return nil, TanneryReport{}, fmt.Errorf("scene: tannery %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, TanneryReport{}, fmt.Errorf("scene: tannery %q produced no geometry", norm.preset)
	}

	nodeName := "tannery_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, TanneryReport{}, err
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

	report := TanneryReport{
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
// 1. Hide Stretching Frame (pegged timber A-frame with taut laced rawhide)
// -----------------------------------------------------------------------------

func tnryBuildHideFrame(bs *tnryBuilderSet, w, d, h float64, rng *tnryRNG) {
	hw := w * 0.5
	hd := d * 0.5
	postX := hw - 0.12
	footH := 0.065

	// Heavy stone cobble stabilizer blocks under each foot runner.
	for _, side := range []float64{-1, 1} {
		fx := side * postX
		bs.stone.AddBox(fx-0.08, 0, -hd+0.02, fx+0.08, footH*0.65, -hd+0.18)
		bs.stone.AddBox(fx-0.08, 0, hd-0.18, fx+0.08, footH*0.65, hd-0.02)
		// Splayed timber skid foot.
		bs.oak.AddBox(fx-0.055, 0, -hd, fx+0.055, footH, hd)
		// Front & rear A-frame legs converging slightly toward top rail.
		bs.oak.AddBeamBetween([3]float64{fx, footH, hd * 0.72}, [3]float64{fx, h - 0.06, 0.02}, 0.075, 0.075)
		bs.oak.AddBeamBetween([3]float64{fx, footH, -hd * 0.72}, [3]float64{fx, h - 0.06, -0.02}, 0.075, 0.075)
		// Mid tie brace between front and rear A-legs.
		bs.oak.AddBox(fx-0.032, h*0.34, -hd*0.46, fx+0.032, h*0.40, hd*0.46)
		// Forged iron apex bracket & bolt.
		bs.iron.AddBox(fx-0.048, h-0.14, -0.055, fx+0.048, h-0.03, 0.055)
		bs.iron.AddCylinderBetween([3]float64{fx - 0.06, h - 0.085, 0}, [3]float64{fx + 0.06, h - 0.085, 0}, 0.012, 0.012, 8, true, true)
	}

	// Upper & lower horizontal stretching crossbeams extending past uprights with wooden pegs.
	topY := h - 0.16
	botY := 0.34
	bs.oak.AddBox(-hw, topY-0.045, -0.042, hw, topY+0.045, 0.042)
	bs.oak.AddBox(-hw, botY-0.045, -0.042, hw, botY+0.045, 0.042)

	// Corner timber pegs & iron corner L-straps.
	for _, side := range []float64{-1, 1} {
		px := side * postX
		for _, py := range []float64{topY, botY} {
			bs.oak.AddCylinderBetween([3]float64{px, py, -0.075}, [3]float64{px, py, 0.075}, 0.014, 0.012, 8, true, true)
			bs.iron.AddBox(px-0.045, py-0.052, -0.048, px+0.045, py+0.052, 0.048)
		}
	}

	// Taut stretched rawhide parchment pelt suspended inside the frame.
	hideW := (postX - 0.16) * 2.0
	hideH := (topY - botY) - 0.28
	hideCY := 0.5 * (topY + botY)
	bs.rawhide.addStretchedHide(0, hideCY, 0, hideW, hideH, 0.012, 6, 6, rng)

	// Hemp lacing cords tying hide edges to top, bottom, and side beams.
	hwHide := hideW * 0.46
	hhHide := hideH * 0.46
	for i := range 5 {
		t := -0.82 + 1.64*float64(i)/4.0
		lx := t * hwHide
		// Top & bottom lacing.
		bs.twine.AddCylinderBetween([3]float64{lx, hideCY + hhHide, 0.004}, [3]float64{lx, topY, 0}, 0.006, 0.006, 6, true, true)
		bs.twine.AddCylinderBetween([3]float64{lx, hideCY - hhHide, 0.004}, [3]float64{lx, botY, 0}, 0.006, 0.006, 6, true, true)
		// Wrap rings around timber rail.
		bs.twine.AddTorus([3]float64{lx, topY, 0}, 0.048, 0.007, 10, 5, 0, 0, math.Pi*0.5)
		bs.twine.AddTorus([3]float64{lx, botY, 0}, 0.048, 0.007, 10, 5, 0, 0, math.Pi*0.5)
	}
	for i := range 4 {
		t := -0.75 + 1.50*float64(i)/3.0
		ly := hideCY + t*hhHide
		for _, side := range []float64{-1, 1} {
			bs.twine.AddCylinderBetween([3]float64{side * hwHide, ly, 0.004}, [3]float64{side * postX, ly, 0}, 0.006, 0.006, 6, true, true)
		}
	}
}

// -----------------------------------------------------------------------------
// 2. Lime & Tannin Soaking Vat (staved oak tub, iron hoops, tannin water, draped hide)
// -----------------------------------------------------------------------------

func tnryBuildSoakingVat(bs *tnryBuilderSet, w, d, h float64, rng *tnryRNG) {
	rOuter := min(w, d) * 0.46
	rInner := rOuter - 0.065
	plinthH := 0.075
	vatY0 := plinthH
	vatH := h - plinthH

	// Octagonal cobble-stone drainage plinth beneath the vat.
	bs.stone.AddCylinder(0, 0, 0, rOuter*1.08, rOuter*1.05, plinthH, 12, true, true)

	// Vat interior wooden floor.
	bs.oak.AddCylinder(0, vatY0, 0, rInner+0.02, rInner+0.02, 0.06, 16, true, true)

	// 20 individual tapered oak staves around the circumference.
	staves := 20
	staveW := (2.0 * math.Pi * rOuter / float64(staves)) * 0.94
	staveT := 0.065
	for i := range staves {
		a := 2.0 * math.Pi * float64(i) / float64(staves)
		jitter := rng.RangeF(-0.008, 0.008)
		cx := (rOuter - staveT*0.5) * math.Cos(a)
		cz := (rOuter - staveT*0.5) * math.Sin(a)
		bs.oak.AddRotatedBox(
			[3]float64{cx, vatY0 + (vatH+jitter)*0.5, cz},
			[3]float64{staveT, vatH + jitter, staveW},
			0, -a, 0,
		)
	}

	// 3 forged iron binding hoops with lap-joint rivets.
	for _, frac := range []float64{0.16, 0.50, 0.84} {
		hy := vatY0 + vatH*frac
		bs.iron.AddCylinder(0, hy-0.024, 0, rOuter+0.012, rOuter+0.012, 0.048, 20, false, false)
		bs.iron.AddTorus([3]float64{0, hy, 0}, rOuter+0.010, 0.012, 20, 6, 0, 0, 0)
		// Rivet lug plate.
		bs.iron.AddBox(rOuter-0.01, hy-0.032, -0.045, rOuter+0.030, hy+0.032, 0.045)
	}

	// Wooden drain bung / spigot protruding near the base.
	bs.oak.AddCylinderBetween([3]float64{rOuter - 0.02, vatY0 + 0.14, 0}, [3]float64{rOuter + 0.13, vatY0 + 0.14, 0}, 0.030, 0.022, 8, true, true)
	bs.iron.AddTorus([3]float64{rOuter + 0.05, vatY0 + 0.14, 0}, 0.028, 0.006, 10, 5, 0, 0, math.Pi*0.5)

	// Dark translucent tannin-stained water surface inside the vat.
	waterY := vatY0 + vatH*0.80
	bs.water.AddCylinder(0, vatY0+0.07, 0, rInner-0.005, rInner-0.005, waterY-(vatY0+0.07), 18, false, true)

	// Crushed oak bark chips floating along one edge of the tannin liquor.
	for i := range 7 {
		ang := rng.RangeF(0.6, 2.5)
		rad := rng.RangeF(0.12, rInner*0.72)
		bx := rad * math.Cos(ang)
		bz := rad * math.Sin(ang)
		bs.bark.AddRotatedBox([3]float64{bx, waterY + 0.005, bz}, [3]float64{0.08 + 0.01*float64(i%3), 0.018, 0.05}, 0, ang, 0)
	}

	// Half-soaked rawhide pelt draped over the -X rim of the vat.
	rimY := vatY0 + vatH
	bs.rawhide.AddRotatedBox([3]float64{-rOuter - 0.025, rimY - 0.19, 0.02}, [3]float64{0.018, 0.42, 0.44}, 0, 0, -0.08)
	bs.rawhide.AddRotatedBox([3]float64{-rOuter + 0.03, rimY + 0.012, 0.02}, [3]float64{0.14, 0.018, 0.42}, 0, 0, 0)
	bs.rawhide.AddRotatedBox([3]float64{-rInner + 0.02, rimY - 0.14, 0.02}, [3]float64{0.018, 0.30, 0.40}, 0, 0, 0.12)

	// Long oak stirring paddle resting diagonally across the vat rim.
	pA := [3]float64{-rOuter * 0.45, waterY - 0.25, -rOuter * 0.35}
	pB := [3]float64{rOuter * 0.78, rimY + 0.16, rOuter * 0.55}
	bs.oak.AddCylinderBetween(pA, pB, 0.018, 0.020, 8, true, true)
	bs.oak.AddRotatedBox([3]float64{pA[0] + 0.05, pA[1] + 0.06, pA[2] + 0.04}, [3]float64{0.12, 0.24, 0.022}, 0.4, 0.7, 0.3)
}

// -----------------------------------------------------------------------------
// 3. Fleshing Beam (sloped half-round oak beam, draped hide, steel drawknife)
// -----------------------------------------------------------------------------

func tnryBuildFleshingBeam(bs *tnryBuilderSet, w, d, h float64, rng *tnryRNG) {
	hd := d * 0.5
	beamTop := [3]float64{0, h - 0.08, -hd + 0.24}
	beamBot := [3]float64{0, 0.07, hd - 0.06}

	// Main sloped rounded fleshing beam (flattened cylinder / thick oak trunk).
	bs.oak.AddCylinderBetween(beamBot, beamTop, 0.125, 0.115, 14, true, true)
	// Rear iron ground shoe preventing slip.
	bs.iron.AddBox(-0.11, 0, hd-0.14, 0.11, 0.05, hd)

	// Sturdy splayed front A-legs supporting the elevated head of the beam.
	legTopY := h - 0.18
	legZ := -hd + 0.34
	for _, side := range []float64{-1, 1} {
		bs.oak.AddBeamBetween([3]float64{side * (w*0.44 - 0.04), 0, legZ - 0.16}, [3]float64{side * 0.08, legTopY, legZ}, 0.072, 0.072)
		// Wooden tenon peg through leg collar.
		bs.oak.AddCylinderBetween([3]float64{side * 0.14, legTopY - 0.04, legZ}, [3]float64{side * 0.02, legTopY - 0.04, legZ}, 0.014, 0.014, 8, true, true)
	}
	// Horizontal leg cross-stretcher.
	bs.oak.AddBox(-w*0.36, 0.34, legZ-0.14, w*0.36, 0.40, legZ-0.06)
	// Forged iron collar strap around beam head.
	bs.iron.AddCylinderBetween(
		[3]float64{0, h - 0.16, -hd + 0.36},
		[3]float64{0, h - 0.13, -hd + 0.32},
		0.122, 0.122, 14, false, false,
	)

	// Rawhide pelt draped smoothly over the sloped fleshing beam.
	midBeam := tnryVecScale(tnryVecAdd(beamBot, beamTop), 0.5)
	slopeAngle := math.Atan2(beamTop[1]-beamBot[1], beamBot[2]-beamTop[2])
	bs.rawhide.AddRotatedBox(
		[3]float64{0, midBeam[1] + 0.125, midBeam[2]},
		[3]float64{0.34, 0.016, 0.78},
		slopeAngle, 0, 0,
	)
	// Hanging hide skirts on left & right flanks of the beam.
	for _, side := range []float64{-1, 1} {
		bs.rawhide.AddRotatedBox(
			[3]float64{side * 0.175, midBeam[1] - 0.02, midBeam[2] + rng.RangeF(-0.02, 0.02)},
			[3]float64{0.015, 0.28, 0.68},
			slopeAngle, 0, side*0.18,
		)
	}

	// Curved two-handled steel fleshing drawknife resting across the beam.
	tnryAddDrawknife(bs, [3]float64{0, midBeam[1] + 0.165, midBeam[2] - 0.08}, 1.05, slopeAngle-0.25, 0.12, 0)

	// Small coopered wooden scrap bucket sitting beside the beam base.
	bx, bz := w*0.30, 0.18
	bs.oak.AddCylinder(bx, 0, bz, 0.11, 0.135, 0.24, 12, true, true)
	bs.iron.AddTorus([3]float64{bx, 0.07, bz}, 0.118, 0.008, 12, 5, 0, 0, 0)
	bs.iron.AddTorus([3]float64{bx, 0.19, bz}, 0.132, 0.008, 12, 5, 0, 0, 0)
	// Hemp bail rope handle.
	bs.twine.AddTorus([3]float64{bx, 0.24, bz}, 0.125, 0.007, 12, 5, 0.6, 0, 0)
}

// -----------------------------------------------------------------------------
// 4. Leather Roll Rack (pegged timber shelves with tied leather rolls & hide stacks)
// -----------------------------------------------------------------------------

func tnryBuildLeatherRack(bs *tnryBuilderSet, w, d, h float64, rng *tnryRNG) {
	hw := w * 0.5
	hd := d * 0.5
	postX := hw - 0.09
	postZ := hd - 0.09

	// 4 vertical corner timber posts with top mortise finials.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px, pz := sx*postX, sz*postZ
			bs.oak.AddBox(px-0.042, 0, pz-0.042, px+0.042, h, pz+0.042)
			bs.iron.AddBox(px-0.048, 0, pz-0.048, px+0.048, 0.055, pz+0.048)
		}
		// Side cross-rails & diagonal bracing.
		for _, sy := range []float64{0.22, 0.78, 1.32, h - 0.08} {
			bs.oak.AddBox(sx*postX-0.032, sy-0.03, -postZ, sx*postX+0.032, sy+0.03, postZ)
		}
		bs.oak.AddBeamBetween([3]float64{sx * postX, 0.22, -postZ}, [3]float64{sx * postX, 1.32, postZ}, 0.04, 0.04)
	}

	// 3 slatted shelf tiers.
	shelfYs := []float64{0.22, 0.78, 1.32}
	for _, sy := range shelfYs {
		for k := range 4 {
			t := -0.78 + 1.56*float64(k)/3.0
			sz := t * postZ
			bs.oak.AddBox(-postX-0.04, sy+0.01, sz-0.045, postX+0.04, sy+0.042, sz+0.045)
		}
		// Iron tie rods under front and back edges.
		bs.iron.AddCylinderBetween([3]float64{-postX, sy - 0.02, postZ}, [3]float64{postX, sy - 0.02, postZ}, 0.009, 0.009, 6, true, true)
		bs.iron.AddCylinderBetween([3]float64{-postX, sy - 0.02, -postZ}, [3]float64{postX, sy - 0.02, -postZ}, 0.009, 0.009, 6, true, true)
	}
	// Top tie beam.
	bs.oak.AddBox(-postX-0.05, h-0.09, -0.04, postX+0.05, h-0.02, 0.04)

	// Bottom shelf: neat stacks of folded parchment rawhide sheets.
	for _, sx := range []float64{-0.42, 0.36} {
		for layer := range 5 {
			ly := shelfYs[0] + 0.044 + float64(layer)*0.028
			bs.rawhide.AddRotatedBox(
				[3]float64{sx + rng.RangeF(-0.02, 0.02), ly + 0.012, rng.RangeF(-0.03, 0.03)},
				[3]float64{0.58, 0.024, 0.44},
				0, rng.RangeF(-0.06, 0.06), 0,
			)
		}
	}

	// Middle & upper shelves: rolled dyed chestnut/oxblood leather hides tied with twine.
	rollSpecs := []struct {
		shelf int
		x, z  float64
		r     float64
		yaw   float64
	}{
		{1, -0.44, -0.08, 0.092, math.Pi*0.5 + 0.05},
		{1, -0.14, 0.04, 0.086, math.Pi*0.5 - 0.04},
		{1, 0.18, -0.04, 0.095, math.Pi*0.5 + 0.03},
		{1, 0.48, 0.06, 0.082, math.Pi*0.5 - 0.06},
		{2, -0.36, 0.0, 0.088, math.Pi*0.5 - 0.03},
		{2, 0.02, -0.03, 0.096, math.Pi*0.5 + 0.04},
		{2, 0.38, 0.04, 0.084, math.Pi*0.5 - 0.05},
	}
	for _, rs := range rollSpecs {
		ry := shelfYs[rs.shelf] + 0.042 + rs.r
		tnryAddLeatherRoll(bs, [3]float64{rs.x, ry, rs.z}, d*0.82, rs.r, 0, rs.yaw, 0)
	}

	// Side leatherworking shears / knife hanging from an iron peg on the +X upright.
	bs.iron.AddCylinderBetween([3]float64{postX + 0.03, 1.15, 0.14}, [3]float64{postX + 0.11, 1.17, 0.14}, 0.010, 0.008, 6, true, true)
	bs.steel.AddBox(postX+0.075, 0.88, 0.125, postX+0.095, 1.12, 0.155)
	bs.oak.AddBox(postX+0.072, 1.10, 0.122, postX+0.098, 1.18, 0.158)
}

// -----------------------------------------------------------------------------
// 5. Saddler Stitching Horse (straddle bench, hinged jaws, pedal, clamped leather)
// -----------------------------------------------------------------------------

func tnryBuildStitchingHorse(bs *tnryBuilderSet, w, d, h float64, rng *tnryRNG) {
	seatY := 0.50
	hw := w * 0.5
	hd := d * 0.5

	// Heavy plank straddle bench seat.
	bs.oak.AddBox(-0.14, seatY-0.055, -hd, 0.14, seatY, hd)
	// Narrowed waist cutout reinforcement under seat.
	bs.oak.AddBox(-0.11, seatY-0.095, -hd*0.72, 0.11, seatY-0.055, hd*0.72)

	// 4 splayed pegged legs.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.oak.AddBeamBetween(
				[3]float64{sx * (hw - 0.04), 0, sz * (hd - 0.05)},
				[3]float64{sx * 0.09, seatY - 0.04, sz * (hd - 0.16)},
				0.052, 0.052,
			)
		}
	}
	// Longitudinal lower stretcher rail.
	bs.oak.AddBox(-0.035, 0.16, -hd+0.12, 0.035, 0.21, hd-0.12)

	// Vertical twin clamping jaws at the front (-Z) end of the bench.
	jawZ := -hd + 0.30
	jawTopY := h - 0.04
	// Fixed inner jaw.
	bs.oak.AddBox(-0.095, seatY, jawZ-0.05, 0.095, jawTopY, jawZ-0.005)
	// Hinged movable jaw tilted slightly open at bottom, meeting at top.
	bs.oak.AddRotatedBox([3]float64{0, 0.5 * (seatY + jawTopY), jawZ + 0.045}, [3]float64{0.19, jawTopY - seatY, 0.042}, -0.05, 0, 0)

	// Forged iron hinge bolt & tension spring bracket.
	bs.iron.AddCylinderBetween([3]float64{-0.12, seatY + 0.10, jawZ + 0.02}, [3]float64{0.12, seatY + 0.10, jawZ + 0.02}, 0.012, 0.012, 8, true, true)
	bs.iron.AddBox(-0.105, seatY+0.07, jawZ-0.055, 0.105, seatY+0.13, jawZ+0.065)

	// Dyed leather jaw pads and clamped saddle strap rising out of the jaws.
	bs.leather.AddBox(-0.09, jawTopY-0.12, jawZ-0.006, 0.09, jawTopY, jawZ+0.018)
	bs.leather.AddRotatedBox([3]float64{rng.RangeF(-0.01, 0.01), jawTopY + 0.04, jawZ + 0.005}, [3]float64{0.14, 0.14, 0.012}, 0.08, 0, 0)

	// Foot-operated tension treadle pedal & hemp strap linkage.
	bs.oak.AddRotatedBox([3]float64{0, 0.14, jawZ + 0.22}, [3]float64{0.24, 0.032, 0.12}, -0.22, 0, 0)
	bs.twine.AddCylinderBetween([3]float64{0, 0.15, jawZ + 0.19}, [3]float64{0, seatY + 0.22, jawZ + 0.06}, 0.009, 0.009, 6, true, true)

	// Small side tool tray mounted on the bench carrying steel saddler's awls.
	bs.oak.AddBox(0.14, seatY-0.06, 0.05, 0.25, seatY+0.02, 0.34)
	for i := range 3 {
		az := 0.10 + float64(i)*0.08
		bs.oak.AddCylinderBetween([3]float64{0.19, seatY + 0.02, az}, [3]float64{0.19, seatY + 0.08, az}, 0.012, 0.010, 6, true, true)
		bs.steel.AddCylinderBetween([3]float64{0.19, seatY + 0.08, az}, [3]float64{0.19, seatY + 0.16, az}, 0.004, 0.001, 6, true, true)
	}
}

// -----------------------------------------------------------------------------
// 6. Oak-Bark Tannin Barrel (bilged coopered barrel, crushed oak bark, scoop)
// -----------------------------------------------------------------------------

func tnryBuildBarkBarrel(bs *tnryBuilderSet, w, d, h float64, rng *tnryRNG) {
	rMid := min(w, d) * 0.44
	rEnd := rMid * 0.84
	plinthH := 0.05
	barH := h - plinthH - 0.08

	// Stone flagstone base pad.
	bs.stone.AddCylinder(0, 0, 0, rEnd*1.12, rEnd*1.08, plinthH, 10, true, true)

	// Bilged oak barrel body using lathe profile.
	prof := [][2]float64{
		{rEnd, 0},
		{rEnd * 1.07, barH * 0.20},
		{rMid, barH * 0.50},
		{rEnd * 1.07, barH * 0.80},
		{rEnd, barH},
		{rEnd - 0.036, barH},
		{rEnd - 0.036, barH * 0.72},
	}
	bs.oak.AddLathe(0, plinthH, 0, prof, 18)

	// 4 forged iron cooper hoops fitted to the bilge contour.
	hoopSpecs := [][2]float64{
		{0.12, rEnd * 1.045},
		{0.36, rMid * 0.992},
		{0.64, rMid * 0.992},
		{0.88, rEnd * 1.045},
	}
	for _, hs := range hoopSpecs {
		hy := plinthH + barH*hs[0]
		bs.iron.AddTorus([3]float64{0, hy, 0}, hs[1]+0.006, 0.011, 18, 6, 0, 0, 0)
	}
	// Side iron carrying rings.
	for _, side := range []float64{-1, 1} {
		bs.iron.AddTorus([3]float64{side * (rMid + 0.025), plinthH + barH*0.58, 0}, 0.048, 0.009, 10, 5, 0, math.Pi*0.5, 0)
	}

	// Heaped mound of crushed oak tanbark filling the open barrel top.
	barkY := plinthH + barH - 0.04
	bs.bark.AddSphere([3]float64{0, barkY, 0}, rEnd-0.035, 0.13, rEnd-0.035, 6, 14)
	for range 10 {
		ang := rng.RangeF(0, 2*math.Pi)
		rad := rng.RangeF(0.04, rEnd*0.65)
		bs.bark.AddRotatedBox(
			[3]float64{rad * math.Cos(ang), barkY + rng.RangeF(0.03, 0.11), rad * math.Sin(ang)},
			[3]float64{0.07, 0.035, 0.05},
			rng.RangeF(-0.4, 0.4), ang, rng.RangeF(-0.4, 0.4),
		)
	}

	// Wooden tanbark scoop thrust into the mound.
	bs.oak.AddCylinderBetween([3]float64{0.04, barkY + 0.04, 0.02}, [3]float64{0.18, barkY + 0.24, 0.08}, 0.015, 0.017, 8, true, true)
	bs.oak.AddRotatedBox([3]float64{0.02, barkY + 0.05, 0.01}, [3]float64{0.11, 0.05, 0.13}, 0.45, 0.35, -0.35)

	// Tied rawhide bark pouch leaning at the base of the barrel.
	bs.rawhide.AddSphere([3]float64{rEnd + 0.09, plinthH + 0.11, 0.12}, 0.10, 0.12, 0.09, 6, 10)
	bs.twine.AddTorus([3]float64{rEnd + 0.09, plinthH + 0.20, 0.12}, 0.055, 0.008, 10, 5, 0, 0, 0)
}

// -----------------------------------------------------------------------------
// 7. Hanging Pelt Drying Line (twin timber posts, catenary rope, draped pelts, lantern)
// -----------------------------------------------------------------------------

func tnryBuildDryingLine(bs *tnryBuilderSet, w, d, h float64, rng *tnryRNG) {
	hw := w * 0.5
	postX := hw - 0.16
	lineY := h - 0.26

	// Twin upright timber posts with cobble bases, angled foot braces, and iron line hooks.
	for _, side := range []float64{-1, 1} {
		px := side * postX
		bs.stone.AddBox(px-0.14, 0, -0.16, px+0.14, 0.11, 0.16)
		bs.oak.AddBox(px-0.06, 0.08, -0.06, px+0.06, h, 0.06)
		// Splayed transverse timber feet.
		bs.oak.AddBeamBetween([3]float64{px, 0.02, -d * 0.45}, [3]float64{px, 0.58, 0}, 0.06, 0.06)
		bs.oak.AddBeamBetween([3]float64{px, 0.02, d * 0.45}, [3]float64{px, 0.58, 0}, 0.06, 0.06)
		// Top iron bracket & rope hook.
		bs.iron.AddBox(px-0.068, lineY-0.04, -0.068, px+0.068, lineY+0.04, 0.068)
		bs.iron.AddTorus([3]float64{px - side*0.075, lineY, 0}, 0.026, 0.007, 10, 5, 0, 0, 0)
	}

	// Overhead lantern bracket arm on the -X post with warm emissive tallow lantern.
	bs.oak.AddBox(-postX-0.04, h-0.14, -0.04, -postX+0.34, h-0.06, 0.04)
	bs.oak.AddBeamBetween([3]float64{-postX, h - 0.36, 0}, [3]float64{-postX + 0.24, h - 0.10, 0}, 0.045, 0.045)
	tnryAddLantern(bs, [3]float64{-postX + 0.30, h - 0.14, 0}, 1.0)

	// Segmented catenary hemp drying rope stretched between posts.
	segs := 14
	sag := 0.14
	ropePt := func(t float64) [3]float64 {
		x := -postX + 0.08 + t*(2.0*(postX-0.08))
		y := lineY - sag*4.0*t*(1.0-t)
		return [3]float64{x, y, 0}
	}
	for i := range segs {
		p0 := ropePt(float64(i) / float64(segs))
		p1 := ropePt(float64(i+1) / float64(segs))
		bs.twine.AddCylinderBetween(p0, p1, 0.011, 0.011, 6, false, false)
	}

	// 5 hanging pelts alternating rawhide parchment and dyed chestnut leather.
	pelts := 5
	for i := range pelts {
		t := 0.14 + 0.72*float64(i)/float64(pelts-1)
		anchor := ropePt(t)
		peltW := 0.36 + rng.RangeF(-0.03, 0.04)
		peltH := 0.68 + rng.RangeF(-0.06, 0.08)
		tiltX := rng.RangeF(-0.07, 0.07)
		tiltZ := rng.RangeF(-0.04, 0.04)

		target := &bs.rawhide
		if i%2 == 1 {
			target = &bs.leather
		}
		// Draped front & back flaps over the rope.
		target.AddRotatedBox([3]float64{anchor[0], anchor[1] - peltH*0.48, 0.026}, [3]float64{peltW, peltH, 0.012}, tiltX, 0, tiltZ)
		target.AddRotatedBox([3]float64{anchor[0], anchor[1] - peltH*0.44, -0.026}, [3]float64{peltW * 0.96, peltH * 0.90, 0.012}, -tiltX, 0, tiltZ)
		// Rounded shoulder fold over rope.
		target.AddCylinderBetween(
			[3]float64{anchor[0] - peltW*0.48, anchor[1] + 0.006, 0},
			[3]float64{anchor[0] + peltW*0.48, anchor[1] + 0.006, 0},
			0.026, 0.026, 8, true, true,
		)
		// Wooden clothespins / pegs gripping the top edge.
		for _, off := range []float64{-peltW * 0.32, peltW * 0.32} {
			bs.oak.AddBox(anchor[0]+off-0.012, anchor[1]-0.02, -0.032, anchor[0]+off+0.012, anchor[1]+0.055, 0.032)
		}
	}
}

// -----------------------------------------------------------------------------
// 8. Complete Medieval Tannery Craft Yard (composed courtyard diorama)
// -----------------------------------------------------------------------------

func tnryBuildTanneryYard(bs *tnryBuilderSet, w, d, h float64, rng *tnryRNG) {
	hw := w * 0.5
	hd := d * 0.5
	floorH := 0.12

	// Weathered cobble-stone tannery yard plinth with raised perimeter kerb.
	bs.stone.AddBox(-hw, 0, -hd, hw, floorH, hd)
	// Subtle cobble paving slabs across the courtyard.
	rows, cols := 7, 8
	tileW := (w - 0.24) / float64(cols)
	tileD := (d - 0.24) / float64(rows)
	for r := range rows {
		for c := range cols {
			if (r+c)%2 == 0 {
				x0 := -hw + 0.12 + float64(c)*tileW + 0.02
				z0 := -hd + 0.12 + float64(r)*tileD + 0.02
				bs.stone.AddBox(x0, floorH, z0, x0+tileW-0.04, floorH+0.012, z0+tileD-0.04)
			}
		}
	}

	// Low stone & timber yard boundary wall along the rear (-Z) edge.
	wallH := 0.88
	bs.stone.AddBox(-hw, floorH, -hd, hw, floorH+wallH, -hd+0.24)
	bs.oak.AddBox(-hw, floorH+wallH, -hd-0.02, hw, floorH+wallH+0.08, -hd+0.26)
	// Corner timber lantern posts at rear corners.
	for _, sx := range []float64{-1, 1} {
		px := sx * (hw - 0.22)
		pz := -hd + 0.22
		bs.oak.AddBox(px-0.075, floorH, pz-0.075, px+0.075, h, pz+0.075)
		bs.oak.AddBox(px-0.05, h-0.14, pz, px+0.05, h-0.06, pz+0.42)
		tnryAddLantern(bs, [3]float64{px, h - 0.14, pz + 0.36}, 1.05)
	}

	// 1. Twin lime & tannin soaking vats in the rear-left wet-work bay.
	var vat1 tnryBuilderSet
	tnryBuildSoakingVat(&vat1, 1.44, 1.44, 1.02, rng)
	tnryAppendSet(bs, &vat1, [3]float64{-2.15, floorH, -1.45}, 0, 0.25, 0, 1.0)

	var vat2 tnryBuilderSet
	tnryBuildSoakingVat(&vat2, 1.32, 1.32, 0.94, rng)
	tnryAppendSet(bs, &vat2, [3]float64{-0.65, floorH, -1.55}, 0, -0.40, 0, 1.0)

	// 2. Oak-bark tannin barrels beside the soaking vats.
	var barrel1 tnryBuilderSet
	tnryBuildBarkBarrel(&barrel1, 0.84, 0.84, 1.00, rng)
	tnryAppendSet(bs, &barrel1, [3]float64{-2.55, floorH, 0.15}, 0, 0.5, 0, 1.0)

	var barrel2 tnryBuilderSet
	tnryBuildBarkBarrel(&barrel2, 0.78, 0.78, 0.92, rng)
	tnryAppendSet(bs, &barrel2, [3]float64{-1.65, floorH, 0.35}, 0, -0.8, 0, 1.0)

	// 3. Fleshing beam angled in the center craft area.
	var beam tnryBuilderSet
	tnryBuildFleshingBeam(&beam, 0.76, 1.56, 1.08, rng)
	tnryAppendSet(bs, &beam, [3]float64{-0.35, floorH, 0.85}, 0, 0.38, 0, 1.0)

	// 4. Two pegged hide stretching frames angled along the right drying apron.
	var frame1 tnryBuilderSet
	tnryBuildHideFrame(&frame1, 1.62, 0.70, 1.84, rng)
	tnryAppendSet(bs, &frame1, [3]float64{1.95, floorH, -1.20}, 0, -0.35, 0, 1.0)

	var frame2 tnryBuilderSet
	tnryBuildHideFrame(&frame2, 1.56, 0.70, 1.78, rng)
	tnryAppendSet(bs, &frame2, [3]float64{2.15, floorH, 0.65}, 0, -0.78, 0, 1.0)

	// 5. Leather roll rack near the rear-center wall.
	var rack tnryBuilderSet
	tnryBuildLeatherRack(&rack, 1.66, 0.76, 1.70, rng)
	tnryAppendSet(bs, &rack, [3]float64{0.85, floorH, -1.92}, 0, 0, 0, 1.0)

	// 6. Saddler stitching horse in the foreground finishing corner.
	var horse tnryBuilderSet
	tnryBuildStitchingHorse(&horse, 0.56, 1.18, 1.06, rng)
	tnryAppendSet(bs, &horse, [3]float64{1.25, floorH, 1.78}, 0, -0.52, 0, 1.0)

	// 7. Hanging pelt drying line spanning the front-left apron.
	var line tnryBuilderSet
	tnryBuildDryingLine(&line, 2.80, 0.78, 2.22, rng)
	tnryAppendSet(bs, &line, [3]float64{-1.45, floorH, 1.95}, 0, 0.10, 0, 1.0)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with tannery yard lighting
// -----------------------------------------------------------------------------

// BuildTannerySceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// tannery prop GLB asset under style-matched lighting.
func BuildTannerySceneDoc(glbRelPath string, report TanneryReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.8, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.8, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.8, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.45)

	az := 0.52
	el := 0.26
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.95, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := tnryLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := tnryResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = tnryResolveStyle(DefaultTanneryStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(160.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.04)
	fogMaxOp := float32(0.24)

	modelID := "tannery_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    tnryRoundF32(camX),
			Y:    tnryRoundF32(camY),
			PosZ: tnryRoundF32(camZ),
			RotX: tnryRoundF32(camPitch),
			RotY: tnryRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "yard_key",
			Name: "Yard Key Light",
			X:    tnryRoundF32(cx - dist*0.55),
			Y:    tnryRoundF32(cy + dist*1.15),
			PosZ: tnryRoundF32(cz + dist*0.65),
			RotX: -0.66,
			RotY: -0.54,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "yard_fill",
			Name: "Yard Fill Light",
			X:    tnryRoundF32(cx + spanX*0.72),
			Y:    tnryRoundF32(max(1.8, spanY*0.92)),
			PosZ: tnryRoundF32(cz - spanZ*0.48),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     tnryRoundF32(max(14.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Tannery " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Tannery - " + report.Type,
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

// BuildTannerySceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated tannery prop asset.
func BuildTannerySceneYAML(glbRelPath string, report TanneryReport) ([]byte, error) {
	doc := BuildTannerySceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate tannery scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode tannery scene: %w", err)
	}
	return raw, nil
}

func tnryLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(tnryClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func tnryRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
