package scenetoyshop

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

// Supported procedural highway toll plaza and border checkpoint prop presets for BuildTollbooth.
const (
	TollboothTypeBoothCabin     = "booth-cabin"
	TollboothTypeBoomBarrier    = "boom-barrier"
	TollboothTypeTollCanopy     = "toll-canopy"
	TollboothTypePaymentKiosk   = "payment-kiosk"
	TollboothTypeJerseyIsland   = "jersey-island"
	TollboothTypeSpeedGantry    = "speed-gantry"
	TollboothTypeWarningBollard = "warning-bollard"
	TollboothTypeTollPlaza      = "toll-plaza"
)

// Supported material and lighting styles for BuildTollbooth.
const (
	TollboothStyleInterstateConcrete = "interstate-concrete"
	TollboothStyleEuropeanAutoroute  = "european-autoroute"
	TollboothStyleRetroTurnpike      = "retro-turnpike"
	TollboothStyleBorderSecurity     = "border-security"
)

// Defaults for procedural highway tollbooth prop generation.
const (
	DefaultTollboothType  = TollboothTypeBoothCabin
	DefaultTollboothStyle = TollboothStyleInterstateConcrete
	DefaultTollboothSeed  = int64(1)
)

// TollboothTypes returns all 8 supported tollbooth prop presets in canonical order.
func TollboothTypes() []string {
	return []string{
		TollboothTypeBoothCabin,
		TollboothTypeBoomBarrier,
		TollboothTypeTollCanopy,
		TollboothTypePaymentKiosk,
		TollboothTypeJerseyIsland,
		TollboothTypeSpeedGantry,
		TollboothTypeWarningBollard,
		TollboothTypeTollPlaza,
	}
}

// TollboothStyles returns all 4 supported tollbooth material and lighting styles in canonical order.
func TollboothStyles() []string {
	return []string{
		TollboothStyleInterstateConcrete,
		TollboothStyleEuropeanAutoroute,
		TollboothStyleRetroTurnpike,
		TollboothStyleBorderSecurity,
	}
}

// TollboothOptions configures procedural highway toll plaza and border checkpoint
// prop generation. Generated assets rest flush on y = 0 with deterministic geometry,
// clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type TollboothOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// TollboothReport summarizes a generated procedural tollbooth prop asset.
type TollboothReport struct {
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

type tlbtDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func tlbtDefaultDims(preset string) (tlbtDefaults, bool) {
	switch preset {
	case TollboothTypeBoothCabin:
		return tlbtDefaults{Width: 2.60, Depth: 3.60, Height: 3.10}, true
	case TollboothTypeBoomBarrier:
		return tlbtDefaults{Width: 4.40, Depth: 0.90, Height: 1.35}, true
	case TollboothTypeTollCanopy:
		return tlbtDefaults{Width: 9.20, Depth: 6.40, Height: 5.60}, true
	case TollboothTypePaymentKiosk:
		return tlbtDefaults{Width: 1.25, Depth: 1.15, Height: 1.85}, true
	case TollboothTypeJerseyIsland:
		return tlbtDefaults{Width: 1.85, Depth: 8.40, Height: 1.15}, true
	case TollboothTypeSpeedGantry:
		return tlbtDefaults{Width: 7.60, Depth: 1.20, Height: 5.80}, true
	case TollboothTypeWarningBollard:
		return tlbtDefaults{Width: 0.70, Depth: 0.70, Height: 1.25}, true
	case TollboothTypeTollPlaza:
		return tlbtDefaults{Width: 11.40, Depth: 12.60, Height: 6.20}, true
	default:
		return tlbtDefaults{}, false
	}
}

type tlbtStyleSpec struct {
	concreteRGB   [3]float32
	concreteRough float32
	yellowRGB     [3]float32
	blackSteelRGB [3]float32
	aluminumRGB   [3]float32
	aluminumRough float32
	barrierRedRGB [3]float32
	barrierWhtRGB [3]float32
	asphaltRGB    [3]float32
	glassRGB      [3]float32
	rubberRGB     [3]float32
	ledGreenRGB   [3]float32
	ledRedRGB     [3]float32
	floodRGB      [3]float32
	ledGain       float32
	floodGain     float32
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

func tlbtResolveStyle(name string) (string, tlbtStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultTollboothStyle
	}
	switch s {
	case TollboothStyleInterstateConcrete:
		return s, tlbtStyleSpec{
			concreteRGB:   [3]float32{0.62, 0.62, 0.60},
			concreteRough: 0.86,
			yellowRGB:     [3]float32{0.92, 0.72, 0.08},
			blackSteelRGB: [3]float32{0.14, 0.15, 0.17},
			aluminumRGB:   [3]float32{0.76, 0.78, 0.80},
			aluminumRough: 0.28,
			barrierRedRGB: [3]float32{0.82, 0.14, 0.12},
			barrierWhtRGB: [3]float32{0.93, 0.94, 0.95},
			asphaltRGB:    [3]float32{0.16, 0.17, 0.19},
			glassRGB:      [3]float32{0.76, 0.88, 0.92},
			rubberRGB:     [3]float32{0.09, 0.09, 0.10},
			ledGreenRGB:   [3]float32{0.14, 0.96, 0.36},
			ledRedRGB:     [3]float32{0.98, 0.16, 0.14},
			floodRGB:      [3]float32{0.96, 0.98, 1.00},
			ledGain:       2.6,
			floodGain:     2.4,
			skyZenith:     "#2b588c",
			skyHorizon:    "#9ab8d4",
			skyGround:     "#3a3d42",
			fogColor:      "#8aa0b5",
			keyHex:        "#fff5e4",
			fillHex:       "#99bde0",
			ambientHex:    "#7a8899",
			keyIntensity:  2.6,
			fillIntensity: 1.4,
			ambientInt:    0.58,
			iblInt:        0.92,
			fogDensity:    0.008,
		}, nil
	case TollboothStyleEuropeanAutoroute:
		return s, tlbtStyleSpec{
			concreteRGB:   [3]float32{0.72, 0.73, 0.71},
			concreteRough: 0.82,
			yellowRGB:     [3]float32{0.96, 0.64, 0.06},
			blackSteelRGB: [3]float32{0.16, 0.20, 0.26},
			aluminumRGB:   [3]float32{0.24, 0.44, 0.68},
			aluminumRough: 0.26,
			barrierRedRGB: [3]float32{0.88, 0.12, 0.16},
			barrierWhtRGB: [3]float32{0.96, 0.96, 0.97},
			asphaltRGB:    [3]float32{0.19, 0.20, 0.22},
			glassRGB:      [3]float32{0.74, 0.86, 0.95},
			rubberRGB:     [3]float32{0.11, 0.11, 0.12},
			ledGreenRGB:   [3]float32{0.10, 0.98, 0.48},
			ledRedRGB:     [3]float32{1.00, 0.18, 0.16},
			floodRGB:      [3]float32{0.92, 0.96, 1.00},
			ledGain:       2.8,
			floodGain:     2.5,
			skyZenith:     "#1d4c85",
			skyHorizon:    "#8cb5db",
			skyGround:     "#363c44",
			fogColor:      "#7d9bb8",
			keyHex:        "#f5f8ff",
			fillHex:       "#7eb0e6",
			ambientHex:    "#6d8299",
			keyIntensity:  2.5,
			fillIntensity: 1.5,
			ambientInt:    0.56,
			iblInt:        0.94,
			fogDensity:    0.007,
		}, nil
	case TollboothStyleRetroTurnpike:
		return s, tlbtStyleSpec{
			concreteRGB:   [3]float32{0.68, 0.63, 0.54},
			concreteRough: 0.88,
			yellowRGB:     [3]float32{0.86, 0.64, 0.18},
			blackSteelRGB: [3]float32{0.20, 0.19, 0.17},
			aluminumRGB:   [3]float32{0.58, 0.70, 0.66},
			aluminumRough: 0.34,
			barrierRedRGB: [3]float32{0.76, 0.20, 0.16},
			barrierWhtRGB: [3]float32{0.92, 0.89, 0.82},
			asphaltRGB:    [3]float32{0.20, 0.19, 0.18},
			glassRGB:      [3]float32{0.82, 0.90, 0.84},
			rubberRGB:     [3]float32{0.12, 0.11, 0.10},
			ledGreenRGB:   [3]float32{0.28, 0.94, 0.42},
			ledRedRGB:     [3]float32{0.98, 0.28, 0.14},
			floodRGB:      [3]float32{1.00, 0.84, 0.54},
			ledGain:       2.4,
			floodGain:     2.7,
			skyZenith:     "#2e3854",
			skyHorizon:    "#c48c62",
			skyGround:     "#383028",
			fogColor:      "#8c725e",
			keyHex:        "#ffd499",
			fillHex:       "#829cb8",
			ambientHex:    "#806e5c",
			keyIntensity:  2.4,
			fillIntensity: 1.4,
			ambientInt:    0.54,
			iblInt:        0.86,
			fogDensity:    0.011,
		}, nil
	case TollboothStyleBorderSecurity:
		return s, tlbtStyleSpec{
			concreteRGB:   [3]float32{0.44, 0.45, 0.44},
			concreteRough: 0.90,
			yellowRGB:     [3]float32{0.88, 0.68, 0.06},
			blackSteelRGB: [3]float32{0.10, 0.11, 0.12},
			aluminumRGB:   [3]float32{0.40, 0.44, 0.42},
			aluminumRough: 0.38,
			barrierRedRGB: [3]float32{0.86, 0.10, 0.10},
			barrierWhtRGB: [3]float32{0.88, 0.89, 0.90},
			asphaltRGB:    [3]float32{0.12, 0.13, 0.14},
			glassRGB:      [3]float32{0.64, 0.74, 0.78},
			rubberRGB:     [3]float32{0.07, 0.07, 0.08},
			ledGreenRGB:   [3]float32{0.12, 1.00, 0.38},
			ledRedRGB:     [3]float32{1.00, 0.12, 0.12},
			floodRGB:      [3]float32{0.86, 0.94, 1.00},
			ledGain:       3.0,
			floodGain:     2.9,
			skyZenith:     "#0c1420",
			skyHorizon:    "#283546",
			skyGround:     "#141618",
			fogColor:      "#1e2630",
			keyHex:        "#c8dcff",
			fillHex:       "#ffb066",
			ambientHex:    "#44505e",
			keyIntensity:  2.0,
			fillIntensity: 1.7,
			ambientInt:    0.44,
			iblInt:        0.72,
			fogDensity:    0.015,
		}, nil
	default:
		return "", tlbtStyleSpec{}, fmt.Errorf("scene: unsupported tollbooth style %q (want one of: %s)", name, strings.Join(TollboothStyles(), ", "))
	}
}

type tlbtResolvedOpts struct {
	preset  string
	style   string
	palette tlbtStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims tlbtDefaults
	seed    int64
}

func tlbtIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func tlbtResolveOptions(opts TollboothOptions) (tlbtResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultTollboothType
	}
	defs, ok := tlbtDefaultDims(preset)
	if !ok {
		return tlbtResolvedOpts{}, fmt.Errorf("scene: unsupported tollbooth type %q (want one of: %s)", opts.Type, strings.Join(TollboothTypes(), ", "))
	}

	styleName, pal, err := tlbtResolveStyle(opts.Style)
	if err != nil {
		return tlbtResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !tlbtIsPosFinite(w) {
		return tlbtResolvedOpts{}, fmt.Errorf("scene: tollbooth width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !tlbtIsPosFinite(d) {
		return tlbtResolvedOpts{}, fmt.Errorf("scene: tollbooth depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !tlbtIsPosFinite(h) {
		return tlbtResolvedOpts{}, fmt.Errorf("scene: tollbooth height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTollboothSeed
	}

	return tlbtResolvedOpts{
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

// tlbtRNG is a deterministic xorshift64* PRNG for tollbooth prop generation.
type tlbtRNG struct {
	state uint64
}

func tlbtNewRNG(seed int64) *tlbtRNG {
	s := uint64(seed) ^ 0x544c425447454e31
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &tlbtRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *tlbtRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *tlbtRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *tlbtRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// tlbtMeshBuilder accumulates geometry for one PBR material slot.
type tlbtMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type tlbtBuilderSet struct {
	concrete   tlbtMeshBuilder
	yellow     tlbtMeshBuilder
	blackSteel tlbtMeshBuilder
	aluminum   tlbtMeshBuilder
	barrierRed tlbtMeshBuilder
	barrierWht tlbtMeshBuilder
	asphalt    tlbtMeshBuilder
	glass      tlbtMeshBuilder
	rubber     tlbtMeshBuilder
	ledGreen   tlbtMeshBuilder
	ledRed     tlbtMeshBuilder
	floodlight tlbtMeshBuilder
}

func (bs *tlbtBuilderSet) AllBuilders() []*tlbtMeshBuilder {
	return []*tlbtMeshBuilder{
		&bs.concrete,
		&bs.yellow,
		&bs.blackSteel,
		&bs.aluminum,
		&bs.barrierRed,
		&bs.barrierWht,
		&bs.asphalt,
		&bs.glass,
		&bs.rubber,
		&bs.ledGreen,
		&bs.ledRed,
		&bs.floodlight,
	}
}

func tlbtClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tlbtVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func tlbtVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func tlbtVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func tlbtVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func tlbtVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func tlbtVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func tlbtVecNorm(a [3]float64) [3]float64 {
	l := tlbtVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func tlbtToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func tlbtRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func (b *tlbtMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64, uScale, vScale float64) {
	nn := tlbtVecNorm(n)
	base := uint32(len(b.Pos))
	nv := tlbtToVec3(nn)
	b.Pos = append(b.Pos, tlbtToVec3(p0), tlbtToVec3(p1), tlbtToVec3(p2), tlbtToVec3(p3))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uScale), Y: 0},
		math3d.Vec2{X: float32(uScale), Y: float32(vScale)},
		math3d.Vec2{X: 0, Y: float32(vScale)},
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *tlbtMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *tlbtMeshBuilder) AddRotatedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	xf := func(p [3]float64) [3]float64 {
		return tlbtVecAdd(center, tlbtRotEuler(p, rx, ry, rz))
	}
	xn := func(n [3]float64) [3]float64 {
		return tlbtVecNorm(tlbtRotEuler(n, rx, ry, rz))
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

// addTaperedBox creates an axis-aligned frustum / tapered prism from bottom [x0b..x1b, z0b..z1b] at y0
// to top [x0t..x1t, z0t..z1t] at y1, ideal for Jersey barrier profiles and chamfered concrete plinths.
func (b *tlbtMeshBuilder) AddTaperedBox(y0, y1, x0b, x1b, z0b, z1b, x0t, x1t, z0t, z1t float64) {
	if y1 <= y0+1e-6 {
		return
	}
	b00 := [3]float64{x0b, y0, z0b}
	b10 := [3]float64{x1b, y0, z0b}
	b11 := [3]float64{x1b, y0, z1b}
	b01 := [3]float64{x0b, y0, z1b}

	t00 := [3]float64{x0t, y1, z0t}
	t10 := [3]float64{x1t, y1, z0t}
	t11 := [3]float64{x1t, y1, z1t}
	t01 := [3]float64{x0t, y1, z1t}

	faceNormal := func(a, c, d [3]float64) [3]float64 {
		return tlbtVecNorm(tlbtVecCross(tlbtVecSub(c, a), tlbtVecSub(d, a)))
	}

	dy := y1 - y0
	// +Z face
	b.AddQuad(b01, b11, t11, t01, faceNormal(b01, b11, t11), max(x1b-x0b, 0.1), dy)
	// -Z face
	b.AddQuad(b10, b00, t00, t10, faceNormal(b10, b00, t00), max(x1b-x0b, 0.1), dy)
	// +X face
	b.AddQuad(b11, b10, t10, t11, faceNormal(b11, b10, t10), max(z1b-z0b, 0.1), dy)
	// -X face
	b.AddQuad(b00, b01, t01, t00, faceNormal(b00, b01, t01), max(z1b-z0b, 0.1), dy)
	// +Y top
	if x1t > x0t+1e-6 && z1t > z0t+1e-6 {
		b.AddQuad(t01, t11, t10, t00, [3]float64{0, 1, 0}, x1t-x0t, z1t-z0t)
	}
	// -Y bottom
	if x1b > x0b+1e-6 && z1b > z0b+1e-6 {
		b.AddQuad(b00, b10, b11, b01, [3]float64{0, -1, 0}, x1b-x0b, z1b-z0b)
	}
}

func (b *tlbtMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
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
		n0 := tlbtVecNorm([3]float64{c0, slope, s0})
		n1 := tlbtVecNorm([3]float64{c1, slope, s1})
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		base := uint32(len(b.Pos))
		b.Pos = append(b.Pos, tlbtToVec3(p00), tlbtToVec3(p10), tlbtToVec3(p11), tlbtToVec3(p01))
		b.Nrm = append(b.Nrm, tlbtToVec3(n0), tlbtToVec3(n1), tlbtToVec3(n1), tlbtToVec3(n0))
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

func (b *tlbtMeshBuilder) AddCylinderBetween(a, c [3]float64, rA, rC float64, segs int, capA, capC bool) {
	dir := tlbtVecSub(c, a)
	length := tlbtVecLen(dir)
	if length < 1e-6 || (rA < 1e-6 && rC < 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	axis := tlbtVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(tlbtVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	u := tlbtVecNorm(tlbtVecCross(axis, ref))
	v := tlbtVecNorm(tlbtVecCross(axis, u))
	slope := (rA - rC) / length

	ptAt := func(origin [3]float64, rad, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return tlbtVecAdd(origin, tlbtVecAdd(tlbtVecScale(u, rad*ca), tlbtVecScale(v, rad*sa)))
	}
	nrmAt := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := tlbtVecAdd(tlbtVecScale(u, ca), tlbtVecScale(v, sa))
		return tlbtVecNorm(tlbtVecAdd(radial, tlbtVecScale(axis, slope)))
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
		b.Pos = append(b.Pos, tlbtToVec3(p00), tlbtToVec3(p10), tlbtToVec3(p11), tlbtToVec3(p01))
		b.Nrm = append(b.Nrm, tlbtToVec3(n0), tlbtToVec3(n1), tlbtToVec3(n1), tlbtToVec3(n0))
		b.Uv = append(b.Uv,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: float32(length)},
			math3d.Vec2{X: u0, Y: float32(length)},
		)
		b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
	}

	if capA && rA > 1e-6 {
		nNeg := tlbtVecScale(axis, -1)
		centerIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, tlbtToVec3(a))
		b.Nrm = append(b.Nrm, tlbtToVec3(nNeg))
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			b.Pos = append(b.Pos, tlbtToVec3(ptAt(a, rA, ang)))
			b.Nrm = append(b.Nrm, tlbtToVec3(nNeg))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(next), ringStart+uint32(i))
		}
	}
	if capC && rC > 1e-6 {
		centerIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, tlbtToVec3(c))
		b.Nrm = append(b.Nrm, tlbtToVec3(axis))
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			b.Pos = append(b.Pos, tlbtToVec3(ptAt(c, rC, ang)))
			b.Nrm = append(b.Nrm, tlbtToVec3(axis))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(i), ringStart+uint32(next))
		}
	}
}

func (b *tlbtMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, rings, segs int) {
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	base := uint32(len(b.Pos))
	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		phi := math.Pi * v
		sp, cp := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			theta := 2.0 * math.Pi * u
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			p := [3]float64{
				center[0] + rx*nx,
				center[1] + ry*ny,
				center[2] + rz*nz,
			}
			n := tlbtVecNorm([3]float64{nx / max(rx, 1e-6), ny / max(ry, 1e-6), nz / max(rz, 1e-6)})
			b.Pos = append(b.Pos, tlbtToVec3(p))
			b.Nrm = append(b.Nrm, tlbtToVec3(n))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segs + 1)
	for j := 0; j < rings; j++ {
		for i := 0; i < segs; i++ {
			a := base + uint32(j)*stride + uint32(i)
			bIdx := a + stride
			c := bIdx + 1
			d := a + 1
			b.Idx = append(b.Idx, a, bIdx, d, d, bIdx, c)
		}
	}
}

func (b *tlbtMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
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
			n := tlbtVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = tlbtToVec3(n)
		}
	}
}

func (b *tlbtMeshBuilder) InternalAppendFrom(src *tlbtMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := tlbtVecAdd(offset, tlbtRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := tlbtVecNorm(tlbtRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, tlbtToVec3(pr))
		b.Nrm = append(b.Nrm, tlbtToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func tlbtAppendSet(dst, src *tlbtBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func tlbtSetBoundsY(bs *tlbtBuilderSet) (float64, float64) {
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

// tlbtAddLaneSignalBox adds a dual-indicator highway lane signal box with a green open-lane
// arrow and a red closed-lane cross facing +Z or -Z (dirZ = +1 or -1).
func tlbtAddLaneSignalBox(bs *tlbtBuilderSet, cx, cy, cz, w, h, d, dirZ float64, openLane bool) {
	hw, hh, hd := w*0.5, h*0.5, d*0.5
	bs.blackSteel.AddBox(cx-hw, cy-hh, cz-hd, cx+hw, cy+hh, cz+hd)
	// Protective visor hood around top and sides.
	visorZ0 := cz + dirZ*hd
	visorZ1 := cz + dirZ*(hd+0.16)
	bs.blackSteel.AddBox(cx-hw, cy+hh-0.03, visorZ0, cx+hw, cy+hh+0.02, visorZ1)
	bs.blackSteel.AddBox(cx-hw, cy-hh*0.2, visorZ0, cx-hw+0.03, cy+hh, visorZ1)
	bs.blackSteel.AddBox(cx+hw-0.03, cy-hh*0.2, visorZ0, cx+hw, cy+hh, visorZ1)

	faceZ0 := cz + dirZ*(hd-0.005)
	faceZ1 := cz + dirZ*(hd+0.018)

	// Left cell: green downward arrow (open); Right cell: red X (closed).
	leftX := cx - hw*0.46
	rightX := cx + hw*0.46
	symH := hh * 0.62

	// Green arrow on left cell.
	gDst := &bs.ledGreen
	rDst := &bs.ledRed
	if !openLane {
		// Still emit both LEDs with accent proportions so both indicators read clearly.
		symH *= 0.92
	}
	gDst.AddBox(leftX-0.035, cy-symH*0.20, faceZ0, leftX+0.035, cy+symH*0.85, faceZ1)
	gDst.AddRotatedBox([3]float64{leftX - 0.06, cy - symH*0.25, 0.5 * (faceZ0 + faceZ1)}, [3]float64{0.18, 0.055, 0.024}, 0, 0, -math.Pi*0.25)
	gDst.AddRotatedBox([3]float64{leftX + 0.06, cy - symH*0.25, 0.5 * (faceZ0 + faceZ1)}, [3]float64{0.18, 0.055, 0.024}, 0, 0, math.Pi*0.25)

	// Red X on right cell.
	rDst.AddRotatedBox([3]float64{rightX, cy, 0.5 * (faceZ0 + faceZ1)}, [3]float64{symH * 1.45, 0.055, 0.024}, 0, 0, math.Pi*0.25)
	rDst.AddRotatedBox([3]float64{rightX, cy, 0.5 * (faceZ0 + faceZ1)}, [3]float64{symH * 1.45, 0.055, 0.024}, 0, 0, -math.Pi*0.25)
}

// tlbtAddBeacon adds a compact industrial warning strobe dome with steel cage and status ring.
func tlbtAddBeacon(bs *tlbtBuilderSet, cx, y0, cz, scale float64) {
	r := 0.075 * scale
	h := 0.14 * scale
	bs.blackSteel.AddCylinder(cx, y0, cz, r*1.22, r*1.08, 0.035*scale, 12, true, true)
	bs.ledGreen.AddCylinder(cx, y0+0.035*scale, cz, r*1.04, r*1.04, 0.018*scale, 12, true, true)
	bs.ledRed.AddCylinder(cx, y0+0.053*scale, cz, r*0.84, r*0.76, h, 12, true, true)
	bs.ledRed.AddSphere([3]float64{cx, y0 + 0.053*scale + h, cz}, r*0.76, r*0.62, r*0.76, 6, 12)
	// Protective steel cage ribs.
	for i := range 4 {
		a := float64(i)*math.Pi*0.5 + math.Pi*0.25
		bx := cx + math.Cos(a)*r*0.95
		bz := cz + math.Sin(a)*r*0.95
		bs.blackSteel.AddCylinder(bx, y0+0.03*scale, bz, 0.008*scale, 0.008*scale, h+0.04*scale, 6, true, true)
	}
}

// tlbtAddHazardStripeBand adds alternating yellow and black vertical hazard stripes along a box span on X or Z.
func tlbtAddHazardStripeBand(bs *tlbtBuilderSet, x0, y0, z0, x1, y1, z1 float64, stripes int, alongZ bool) {
	if stripes < 2 {
		stripes = 2
	}
	for i := range stripes {
		t0 := float64(i) / float64(stripes)
		t1 := float64(i+1) / float64(stripes)
		dst := &bs.yellow
		if i%2 == 1 {
			dst = &bs.blackSteel
		}
		if alongZ {
			za := z0 + (z1-z0)*t0
			zb := z0 + (z1-z0)*t1
			dst.AddBox(x0, y0, za, x1, y1, zb)
		} else {
			xa := x0 + (x1-x0)*t0
			xb := x0 + (x1-x0)*t1
			dst.AddBox(xa, y0, z0, xb, y1, z1)
		}
	}
}

// BuildTollbooth generates a deterministic procedural highway toll plaza or border
// checkpoint prop asset aligned flush to y = 0 with clean UVs, outward unit normals,
// tangents, and multi-material PBR slots.
func BuildTollbooth(opts TollboothOptions) (*scenemodel.Built, TollboothReport, error) {
	norm, err := tlbtResolveOptions(opts)
	if err != nil {
		return nil, TollboothReport{}, err
	}

	rng := tlbtNewRNG(norm.seed)
	var bs tlbtBuilderSet

	switch norm.preset {
	case TollboothTypeBoothCabin:
		tlbtBuildBoothCabin(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TollboothTypeBoomBarrier:
		tlbtBuildBoomBarrier(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TollboothTypeTollCanopy:
		tlbtBuildTollCanopy(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TollboothTypePaymentKiosk:
		tlbtBuildPaymentKiosk(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TollboothTypeJerseyIsland:
		tlbtBuildJerseyIsland(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TollboothTypeSpeedGantry:
		tlbtBuildSpeedGantry(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TollboothTypeWarningBollard:
		tlbtBuildWarningBollard(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TollboothTypeTollPlaza:
		tlbtBuildTollPlaza(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := tlbtSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type tlbtSlot struct {
		name         string
		builder      *tlbtMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []tlbtSlot{
		{
			name:      "poured_concrete",
			builder:   &bs.concrete,
			color:     math3d.Vec4{X: pal.concreteRGB[0], Y: pal.concreteRGB[1], Z: pal.concreteRGB[2], W: 1.0},
			roughness: pal.concreteRough,
			metallic:  0.02,
		},
		{
			name:      "hazard_yellow",
			builder:   &bs.yellow,
			color:     math3d.Vec4{X: pal.yellowRGB[0], Y: pal.yellowRGB[1], Z: pal.yellowRGB[2], W: 1.0},
			roughness: 0.34,
			metallic:  0.24,
		},
		{
			name:      "hazard_black",
			builder:   &bs.blackSteel,
			color:     math3d.Vec4{X: pal.blackSteelRGB[0], Y: pal.blackSteelRGB[1], Z: pal.blackSteelRGB[2], W: 1.0},
			roughness: 0.46,
			metallic:  0.58,
		},
		{
			name:      "aluminum_cladding",
			builder:   &bs.aluminum,
			color:     math3d.Vec4{X: pal.aluminumRGB[0], Y: pal.aluminumRGB[1], Z: pal.aluminumRGB[2], W: 1.0},
			roughness: pal.aluminumRough,
			metallic:  0.86,
		},
		{
			name:      "barrier_red",
			builder:   &bs.barrierRed,
			color:     math3d.Vec4{X: pal.barrierRedRGB[0], Y: pal.barrierRedRGB[1], Z: pal.barrierRedRGB[2], W: 1.0},
			roughness: 0.32,
			metallic:  0.14,
		},
		{
			name:      "barrier_white",
			builder:   &bs.barrierWht,
			color:     math3d.Vec4{X: pal.barrierWhtRGB[0], Y: pal.barrierWhtRGB[1], Z: pal.barrierWhtRGB[2], W: 1.0},
			roughness: 0.30,
			metallic:  0.08,
		},
		{
			name:      "dark_asphalt",
			builder:   &bs.asphalt,
			color:     math3d.Vec4{X: pal.asphaltRGB[0], Y: pal.asphaltRGB[1], Z: pal.asphaltRGB[2], W: 1.0},
			roughness: 0.92,
			metallic:  0.01,
		},
		{
			name:         "safety_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.46},
			roughness:    0.14,
			metallic:     0.05,
			transmission: 0.68,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "rubber_bumper",
			builder:   &bs.rubber,
			color:     math3d.Vec4{X: pal.rubberRGB[0], Y: pal.rubberRGB[1], Z: pal.rubberRGB[2], W: 1.0},
			roughness: 0.88,
			metallic:  0.02,
		},
		{
			name:      "led_green",
			builder:   &bs.ledGreen,
			color:     math3d.Vec4{X: pal.ledGreenRGB[0], Y: pal.ledGreenRGB[1], Z: pal.ledGreenRGB[2], W: 1.0},
			roughness: 0.16,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.ledGreenRGB[0] * pal.ledGain,
				Y: pal.ledGreenRGB[1] * pal.ledGain,
				Z: pal.ledGreenRGB[2] * pal.ledGain,
			},
		},
		{
			name:      "led_red",
			builder:   &bs.ledRed,
			color:     math3d.Vec4{X: pal.ledRedRGB[0], Y: pal.ledRedRGB[1], Z: pal.ledRedRGB[2], W: 1.0},
			roughness: 0.16,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.ledRedRGB[0] * pal.ledGain,
				Y: pal.ledRedRGB[1] * pal.ledGain,
				Z: pal.ledRedRGB[2] * pal.ledGain,
			},
		},
		{
			name:      "canopy_floodlight",
			builder:   &bs.floodlight,
			color:     math3d.Vec4{X: pal.floodRGB[0], Y: pal.floodRGB[1], Z: pal.floodRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.floodRGB[0] * pal.floodGain,
				Y: pal.floodRGB[1] * pal.floodGain,
				Z: pal.floodRGB[2] * pal.floodGain,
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
			return nil, TollboothReport{}, fmt.Errorf("scene: tollbooth %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, TollboothReport{}, fmt.Errorf("scene: tollbooth %q produced no geometry", norm.preset)
	}

	nodeName := "tollbooth_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, TollboothReport{}, err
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

	report := TollboothReport{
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
// Preset 1: booth-cabin — Concrete & aluminum highway toll collector cabin
// -----------------------------------------------------------------------------

func tlbtBuildBoothCabin(bs *tlbtBuilderSet, w, d, h float64, rng *tlbtRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := 0.24
	sillY := plinthH + 0.96
	eaveY := h - 0.42
	cabinHW := hw - 0.26
	cabinHD := hd - 0.34

	// Poured concrete curb plinth with chamfered upper lip and rubber bumper strips.
	bs.concrete.AddTaperedBox(0, plinthH, -hw, hw, -hd, hd, -hw+0.06, hw-0.06, -hd+0.06, hd-0.06)
	bs.rubber.AddBox(-hw-0.02, 0.06, -hd+0.20, -hw+0.05, 0.18, hd-0.20)
	bs.rubber.AddBox(hw-0.05, 0.06, -hd+0.20, hw+0.02, 0.18, hd-0.20)
	tlbtAddHazardStripeBand(bs, -hw+0.08, 0.04, hd-0.05, hw-0.08, 0.19, hd+0.02, 6, false)
	tlbtAddHazardStripeBand(bs, -hw+0.08, 0.04, -hd-0.02, hw-0.08, 0.19, -hd+0.05, 6, false)

	// Lower concrete/aluminum bulkhead body.
	bs.concrete.AddBox(-cabinHW, plinthH, -cabinHD, cabinHW, sillY-0.08, cabinHD)
	// Brushed aluminum exterior cladding panels around the lower bulkhead.
	panelT := 0.04
	bs.aluminum.AddBox(-cabinHW-panelT, plinthH+0.06, -cabinHD+0.10, -cabinHW, sillY-0.06, cabinHD-0.10)
	bs.aluminum.AddBox(cabinHW, plinthH+0.06, -cabinHD+0.10, cabinHW+panelT, sillY-0.06, cabinHD-0.10)
	bs.aluminum.AddBox(-cabinHW+0.10, plinthH+0.06, cabinHD, cabinHW-0.10, sillY-0.06, cabinHD+panelT)
	bs.aluminum.AddBox(-cabinHW+0.10, plinthH+0.06, -cabinHD-panelT, cabinHW-0.10, sillY-0.06, -cabinHD)

	// Window sill ledge all around.
	bs.blackSteel.AddBox(-cabinHW-0.07, sillY-0.06, -cabinHD-0.07, cabinHW+0.07, sillY+0.02, cabinHD+0.07)

	// Four structural corner steel mullions + intermediate window frames.
	colW := 0.09
	corners := [][2]float64{
		{-cabinHW, -cabinHD},
		{cabinHW, -cabinHD},
		{-cabinHW, cabinHD},
		{cabinHW, cabinHD},
	}
	for _, c := range corners {
		bs.blackSteel.AddBox(c[0]-colW*0.5, plinthH, c[1]-colW*0.5, c[0]+colW*0.5, eaveY, c[1]+colW*0.5)
	}
	// Side sliding window mullions.
	bs.blackSteel.AddBox(-cabinHW-0.04, sillY, -0.35, -cabinHW+0.04, eaveY, -0.29)
	bs.blackSteel.AddBox(-cabinHW-0.04, sillY, 0.35, -cabinHW+0.04, eaveY, 0.41)
	bs.blackSteel.AddBox(cabinHW-0.04, sillY, -0.35, cabinHW+0.04, eaveY, -0.29)
	bs.blackSteel.AddBox(cabinHW-0.04, sillY, 0.35, cabinHW+0.04, eaveY, 0.41)

	// Translucent wrap-around safety glass windows.
	glassY0 := sillY + 0.02
	glassY1 := eaveY - 0.05
	bs.glass.AddBox(-cabinHW-0.01, glassY0, -cabinHD+0.06, -cabinHW+0.02, glassY1, cabinHD-0.06)
	bs.glass.AddBox(cabinHW-0.02, glassY0, -cabinHD+0.06, cabinHW+0.01, glassY1, cabinHD-0.06)
	bs.glass.AddBox(-cabinHW+0.06, glassY0, cabinHD-0.02, cabinHW-0.06, glassY1, cabinHD+0.01)
	bs.glass.AddBox(-cabinHW+0.06, glassY0, -cabinHD-0.01, cabinHW-0.06, glassY1, -cabinHD+0.02)

	// Exterior cashier cash-tray shelf & intercom box on the +X lane side.
	bs.aluminum.AddBox(cabinHW+0.02, sillY-0.04, -0.34, cabinHW+0.22, sillY+0.03, 0.34)
	bs.rubber.AddBox(cabinHW+0.19, sillY-0.04, -0.34, cabinHW+0.24, sillY+0.03, 0.34)
	bs.blackSteel.AddBox(cabinHW+0.02, sillY+0.10, 0.46, cabinHW+0.12, sillY+0.34, 0.66)
	bs.ledGreen.AddBox(cabinHW+0.11, sillY+0.25, 0.52, cabinHW+0.13, sillY+0.29, 0.60)

	// Interior desk, POS terminal monitor, and ceiling fluorescent panel visible through glass.
	bs.aluminum.AddBox(-cabinHW+0.12, sillY-0.14, -cabinHD+0.20, cabinHW-0.12, sillY-0.08, cabinHD-0.20)
	bs.blackSteel.AddBox(-0.22, sillY-0.08, -0.18, 0.16, sillY+0.24, 0.18)
	bs.floodlight.AddBox(-0.26, eaveY-0.12, -0.55, 0.26, eaveY-0.06, 0.55)

	// Rear access door frame and stainless handle on -Z end.
	bs.blackSteel.AddBox(-0.42, plinthH+0.02, -cabinHD-0.06, 0.42, eaveY-0.10, -cabinHD-0.01)
	bs.aluminum.AddBox(-0.36, plinthH+0.06, -cabinHD-0.07, 0.36, sillY-0.04, -cabinHD-0.02)
	bs.blackSteel.AddBox(0.24, sillY-0.12, -cabinHD-0.12, 0.30, sillY+0.06, -cabinHD-0.06)

	// Overhanging cantilevered aluminum roof fascia with rain gutter and dark trim.
	roofHW := hw + 0.04
	roofHD := hd + 0.04
	bs.blackSteel.AddBox(-cabinHW-0.08, eaveY-0.04, -cabinHD-0.08, cabinHW+0.08, eaveY+0.05, cabinHD+0.08)
	bs.aluminum.AddBox(-roofHW, eaveY+0.05, -roofHD, roofHW, h-0.12, roofHD)
	bs.barrierRed.AddBox(-roofHW-0.01, eaveY+0.12, -roofHD-0.01, roofHW+0.01, eaveY+0.20, roofHD+0.01)
	bs.blackSteel.AddBox(-roofHW+0.06, h-0.12, -roofHD+0.06, roofHW-0.06, h-0.04, roofHD-0.06)

	// Rooftop HVAC condenser unit with subtle seeded offset.
	acZ := -0.45 + rng.RangeF(-0.18, 0.18)
	bs.aluminum.AddBox(-0.46, h-0.04, acZ-0.38, 0.46, h+0.22, acZ+0.38)
	bs.blackSteel.AddCylinder(0, h+0.22, acZ, 0.26, 0.26, 0.05, 16, true, true)

	// Front approach lane status signal box mounted on +Z roof fascia.
	tlbtAddLaneSignalBox(bs, 0, eaveY+0.18, roofHD+0.06, 0.84, 0.34, 0.12, 1.0, rng.Unit() > 0.35)
}

// -----------------------------------------------------------------------------
// Preset 2: boom-barrier — Articulated red/white striped highway boom gate
// -----------------------------------------------------------------------------

func tlbtBuildBoomBarrier(bs *tlbtBuilderSet, w, d, h float64, rng *tlbtRNG) {
	hw := w * 0.5
	padH := 0.14
	cabX := -hw + 0.42
	cabW := 0.56
	cabD := min(0.56, d*0.64)
	cabH := h - padH - 0.18

	// Heavy poured concrete mounting plinth + anchor bolts.
	bs.concrete.AddTaperedBox(0, padH, cabX-0.44, cabX+0.44, -d*0.48, d*0.48, cabX-0.38, cabX+0.38, -d*0.42, d*0.42)
	for _, sx := range []float64{-0.30, 0.30} {
		for _, sz := range []float64{-0.28, 0.28} {
			bs.blackSteel.AddCylinder(cabX+sx, padH, sz, 0.025, 0.025, 0.04, 8, true, true)
		}
	}

	// Hazard yellow steel motor cabinet housing with dark trim & service access door.
	bs.yellow.AddBox(cabX-cabW*0.5, padH, -cabD*0.5, cabX+cabW*0.5, padH+cabH, cabD*0.5)
	bs.blackSteel.AddBox(cabX-cabW*0.5-0.02, padH+cabH-0.06, -cabD*0.5-0.02, cabX+cabW*0.5+0.02, padH+cabH+0.04, cabD*0.5+0.02)
	bs.aluminum.AddBox(cabX-cabW*0.36, padH+0.12, cabD*0.5, cabX+cabW*0.36, padH+cabH-0.14, cabD*0.5+0.02)
	// Ventilation louvers on the rear panel.
	for i := range 4 {
		ly := padH + 0.18 + float64(i)*0.11
		bs.blackSteel.AddBox(cabX-cabW*0.30, ly, -cabD*0.5-0.02, cabX+cabW*0.30, ly+0.04, -cabD*0.5)
	}
	// Rubber edge bumper guards along cabinet corners.
	bs.rubber.AddBox(cabX-cabW*0.5-0.03, padH+0.04, -cabD*0.5-0.03, cabX-cabW*0.5+0.03, padH+cabH-0.08, -cabD*0.5+0.03)
	bs.rubber.AddBox(cabX-cabW*0.5-0.03, padH+0.04, cabD*0.5-0.03, cabX-cabW*0.5+0.03, padH+cabH-0.08, cabD*0.5+0.03)

	// Top warning strobe beacon on the motor housing.
	tlbtAddBeacon(bs, cabX, padH+cabH+0.04, 0, 1.0)

	// Pivot axle and arm clamp bracket protruding from +Z face of cabinet.
	pivotY := padH + cabH*0.72
	pivotZ := cabD*0.5 + 0.10
	bs.blackSteel.AddCylinderBetween(
		[3]float64{cabX, pivotY, cabD * 0.45},
		[3]float64{cabX, pivotY, pivotZ + 0.08},
		0.075, 0.065, 14, true, true,
	)
	bs.aluminum.AddBox(cabX-0.16, pivotY-0.09, pivotZ-0.05, cabX+0.26, pivotY+0.09, pivotZ+0.05)

	// Articulated striped boom barrier arm with small seeded pitch angle (0..6 deg).
	armPitch := rng.RangeF(0.0, 0.10)
	armLen := w - 0.96
	armSegs := 10
	segLen := armLen / float64(armSegs)
	armStartX := cabX + 0.14
	for i := range armSegs {
		dist := (float64(i) + 0.5) * segLen
		cx := armStartX + dist*math.Cos(armPitch)
		cy := pivotY + dist*math.Sin(armPitch)
		dst := &bs.barrierRed
		if i%2 == 1 {
			dst = &bs.barrierWht
		}
		dst.AddRotatedBox([3]float64{cx, cy, pivotZ}, [3]float64{segLen + 0.004, 0.095, 0.055}, 0, 0, armPitch)
		// Under-arm aluminum skirt fence bars on the middle span.
		if i >= 1 && i <= armSegs-2 {
			skX := armStartX + dist*math.Cos(armPitch)
			skY := pivotY + dist*math.Sin(armPitch) - 0.30
			bs.aluminum.AddBox(skX-0.015, skY, pivotZ-0.015, skX+0.015, pivotY+dist*math.Sin(armPitch)-0.04, pivotZ+0.015)
		}
	}
	// Bottom skirt rail linking the hanging vertical bars.
	railDist0 := 1.0 * segLen
	railDist1 := float64(armSegs-1) * segLen
	bs.aluminum.AddCylinderBetween(
		[3]float64{armStartX + railDist0*math.Cos(armPitch), pivotY + railDist0*math.Sin(armPitch) - 0.28, pivotZ},
		[3]float64{armStartX + railDist1*math.Cos(armPitch), pivotY + railDist1*math.Sin(armPitch) - 0.28, pivotZ},
		0.014, 0.014, 8, true, true,
	)

	// Counterweight tail extending behind the pivot (-X).
	tailX := cabX - 0.34
	bs.blackSteel.AddRotatedBox([3]float64{tailX, pivotY - 0.34*math.Sin(armPitch), pivotZ}, [3]float64{0.34, 0.07, 0.05}, 0, 0, armPitch)
	bs.blackSteel.AddCylinderBetween(
		[3]float64{tailX - 0.14, pivotY - 0.42*math.Sin(armPitch), pivotZ - 0.08},
		[3]float64{tailX - 0.14, pivotY - 0.42*math.Sin(armPitch), pivotZ + 0.08},
		0.11, 0.11, 14, true, true,
	)

	// Far-end forked rest support post with rubber U-saddle and green ready LED.
	restX := hw - 0.28
	bs.concrete.AddBox(restX-0.18, 0, pivotZ-0.18, restX+0.18, 0.10, pivotZ+0.18)
	bs.yellow.AddCylinder(restX, 0.10, pivotZ, 0.055, 0.055, pivotY-0.16, 12, true, true)
	bs.blackSteel.AddBox(restX-0.07, pivotY-0.08, pivotZ-0.08, restX+0.07, pivotY-0.03, pivotZ+0.08)
	bs.rubber.AddBox(restX-0.07, pivotY-0.03, pivotZ-0.08, restX+0.07, pivotY+0.07, pivotZ-0.04)
	bs.rubber.AddBox(restX-0.07, pivotY-0.03, pivotZ+0.04, restX+0.07, pivotY+0.07, pivotZ+0.08)
	bs.ledGreen.AddBox(restX-0.03, pivotY-0.28, pivotZ+0.05, restX+0.03, pivotY-0.20, pivotZ+0.07)
}

// -----------------------------------------------------------------------------
// Preset 3: toll-canopy — Cantilevered overhead highway toll plaza canopy
// -----------------------------------------------------------------------------

func tlbtBuildTollCanopy(bs *tlbtBuilderSet, w, d, h float64, rng *tlbtRNG) {
	hw, hd := w*0.5, d*0.5
	deckBotY := h - 0.92
	deckTopY := h
	colX := hw - 1.05
	colZ := 0.0

	// Dual heavy concrete pier bases with rubber bumpers and hazard-yellow fenders.
	for _, side := range []float64{-1, 1} {
		px := side * colX
		bs.concrete.AddTaperedBox(0, 0.78, px-0.54, px+0.54, -1.25, 1.25, px-0.44, px+0.44, -1.10, 1.10)
		bs.rubber.AddBox(px-0.56, 0.18, -0.92, px+0.56, 0.34, 0.92)
		tlbtAddHazardStripeBand(bs, px-0.48, 0.12, 1.12, px+0.48, 0.44, 1.22, 4, false)
		tlbtAddHazardStripeBand(bs, px-0.48, 0.12, -1.22, px+0.48, 0.44, -1.12, 4, false)

		// Twin vertical steel H-columns rising to the canopy deck.
		for _, cz := range []float64{-0.68, 0.68} {
			bs.blackSteel.AddBox(px-0.18, 0.78, cz-0.18, px+0.18, deckBotY+0.12, cz+0.18)
			bs.aluminum.AddBox(px-0.22, 0.95, cz-0.14, px+0.22, deckBotY-0.10, cz+0.14)
		}
		// Cross-bracing strut between each pier's twin columns.
		bs.blackSteel.AddBox(px-0.10, 2.35, -0.68, px+0.10, 2.55, 0.68)
		bs.blackSteel.AddBox(px-0.10, deckBotY-0.55, -0.68, px+0.10, deckBotY-0.35, 0.68)

		// Angled truss gussets supporting the cantilevered roof deck.
		bs.blackSteel.AddCylinderBetween(
			[3]float64{px, deckBotY - 0.85, colZ - 0.68},
			[3]float64{px, deckBotY + 0.04, -hd + 0.70},
			0.07, 0.07, 10, true, true,
		)
		bs.blackSteel.AddCylinderBetween(
			[3]float64{px, deckBotY - 0.85, colZ + 0.68},
			[3]float64{px, deckBotY + 0.04, hd - 0.70},
			0.07, 0.07, 10, true, true,
		)
	}

	// Main overhead canopy deck with aluminum fascia cladding, accent stripe, and dark steel roof cap.
	bs.aluminum.AddBox(-hw, deckBotY, -hd, hw, deckTopY-0.12, hd)
	bs.barrierRed.AddBox(-hw-0.02, deckBotY+0.18, -hd-0.02, hw+0.02, deckBotY+0.34, hd+0.02)
	bs.barrierWht.AddBox(-hw-0.02, deckBotY+0.36, -hd-0.02, hw+0.02, deckBotY+0.44, hd+0.02)
	bs.blackSteel.AddBox(-hw+0.12, deckTopY-0.12, -hd+0.12, hw-0.12, deckTopY, hd-0.12)

	// Structural steel soffit beams underneath the deck.
	for i := -2; i <= 2; i++ {
		bx := float64(i) * (w * 0.21)
		bs.blackSteel.AddBox(bx-0.07, deckBotY-0.14, -hd+0.20, bx+0.07, deckBotY, hd-0.20)
	}

	// Recessed underside canopy floodlight bays illuminating the toll lanes.
	for _, lx := range []float64{-hw * 0.44, 0.0, hw * 0.44} {
		for _, lz := range []float64{-hd * 0.46, hd * 0.46} {
			bs.blackSteel.AddBox(lx-0.52, deckBotY-0.10, lz-0.24, lx+0.52, deckBotY, lz+0.24)
			bs.floodlight.AddBox(lx-0.46, deckBotY-0.12, lz-0.18, lx+0.46, deckBotY-0.08, lz+0.18)
		}
	}

	// Front (+Z) and rear (-Z) overhead lane status signal boxes (two lanes).
	for i, sx := range []float64{-hw * 0.36, hw * 0.36} {
		openLane := (i == 0) != (rng.Unit() > 0.65)
		tlbtAddLaneSignalBox(bs, sx, deckBotY+0.48, hd+0.08, 1.15, 0.46, 0.14, 1.0, openLane)
		tlbtAddLaneSignalBox(bs, sx, deckBotY+0.48, -hd-0.08, 1.15, 0.46, 0.14, -1.0, openLane)
	}
}

// -----------------------------------------------------------------------------
// Preset 4: payment-kiosk — Automated toll coin basket & card payment kiosk
// -----------------------------------------------------------------------------

func tlbtBuildPaymentKiosk(bs *tlbtBuilderSet, w, d, h float64, rng *tlbtRNG) {
	hw, hd := w*0.5, d*0.5
	baseH := 0.18
	cabW := w * 0.68
	cabD := d * 0.64
	cabH := h - baseH - 0.12

	// Poured concrete curb pad + rubber skirt.
	bs.concrete.AddTaperedBox(0, baseH, -hw, hw, -hd, hd, -hw+0.05, hw-0.05, -hd+0.05, hd-0.05)
	bs.rubber.AddBox(-hw-0.01, 0.04, -hd+0.06, hw+0.01, 0.12, hd-0.06)

	// Dual hazard-yellow steel crash guard hoops flanking the kiosk.
	for _, side := range []float64{-1, 1} {
		gx := side * (hw - 0.10)
		bs.yellow.AddCylinder(gx, baseH, -hd+0.14, 0.038, 0.038, 0.72, 10, true, true)
		bs.yellow.AddCylinder(gx, baseH, hd-0.14, 0.038, 0.038, 0.72, 10, true, true)
		bs.yellow.AddCylinderBetween(
			[3]float64{gx, baseH + 0.72, -hd + 0.14},
			[3]float64{gx, baseH + 0.72, hd - 0.14},
			0.038, 0.038, 10, true, true,
		)
	}

	// Main aluminum & dark steel kiosk cabinet body.
	bs.aluminum.AddBox(-cabW*0.5, baseH, -cabD*0.5, cabW*0.5, baseH+cabH, cabD*0.5)
	bs.blackSteel.AddBox(-cabW*0.5-0.02, baseH+cabH*0.42, -cabD*0.5-0.01, cabW*0.5+0.02, baseH+cabH-0.04, cabD*0.5+0.02)

	// Angled protective weather hood at top.
	bs.yellow.AddRotatedBox([3]float64{0, baseH + cabH + 0.05, 0.08}, [3]float64{cabW + 0.14, 0.08, cabD + 0.28}, 0.14, 0, 0)

	// Backlit payment display screen + contactless NFC reader + emergency call button on +Z face.
	faceZ := cabD*0.5 + 0.02
	bs.floodlight.AddBox(-cabW*0.32, baseH+cabH*0.58, faceZ, cabW*0.32, baseH+cabH*0.84, faceZ+0.02)
	// Contactless card reader pad with green ready LED.
	bs.blackSteel.AddBox(cabW*0.08, baseH+cabH*0.38, faceZ, cabW*0.34, baseH+cabH*0.52, faceZ+0.04)
	bs.ledGreen.AddBox(cabW*0.14, baseH+cabH*0.48, faceZ+0.03, cabW*0.28, baseH+cabH*0.51, faceZ+0.05)
	// Ticket slot & red help intercom button.
	bs.aluminum.AddBox(-cabW*0.34, baseH+cabH*0.42, faceZ, -cabW*0.04, baseH+cabH*0.50, faceZ+0.04)
	bs.ledRed.AddCylinder(-cabW*0.20, baseH+cabH*0.30, faceZ+0.03, 0.035, 0.035, 0.025, 10, true, true)

	// Protruding highway coin-catch basket hopper on the driver side (+Z lower front).
	basketY := baseH + cabH*0.18 + rng.RangeF(-0.02, 0.02)
	fromYellow, fromBlack := len(bs.yellow.Idx), len(bs.blackSteel.Idx)
	bs.yellow.AddCylinder(0, basketY, faceZ+0.18, 0.12, 0.24, 0.24, 14, true, false)
	bs.blackSteel.AddCylinder(0, basketY+0.02, faceZ+0.18, 0.10, 0.21, 0.21, 14, true, false)
	// The yellow wall reaches the black lining, so no gap shows between them at the rim.
	authorwinding.Thicken(&bs.yellow.Pos, &bs.yellow.Nrm, &bs.yellow.Uv, &bs.yellow.Idx, fromYellow, 0.027)
	authorwinding.Thicken(&bs.blackSteel.Pos, &bs.blackSteel.Nrm, &bs.blackSteel.Uv, &bs.blackSteel.Idx, fromBlack, 0.014)
	bs.blackSteel.AddBox(-0.10, basketY-0.06, faceZ-0.02, 0.10, basketY+0.06, faceZ+0.20)
}

// -----------------------------------------------------------------------------
// Preset 5: jersey-island — Concrete Jersey-profile toll island with crash nose
// -----------------------------------------------------------------------------

func tlbtBuildJerseyIsland(bs *tlbtBuilderSet, w, d, h float64, rng *tlbtRNG) {
	hw, hd := w*0.5, d*0.5
	apronH := 0.04
	curbH := 0.26

	// Dark asphalt apron bed.
	bs.asphalt.AddBox(-hw-0.18, 0, -hd-0.25, hw+0.18, apronH, hd+0.25)

	// Central raised concrete toll island platform.
	deckHD := hd - 1.35
	bs.concrete.AddTaperedBox(apronH, apronH+curbH, -hw, hw, -deckHD, deckHD, -hw+0.07, hw-0.07, -deckHD+0.07, deckHD-0.07)

	// Sloped New Jersey-profile concrete crash barrier noses at +Z and -Z ends.
	for _, dir := range []float64{-1, 1} {
		zInner := dir * deckHD
		zMid := dir * (deckHD + 0.65)
		zTip := dir * hd
		z0, z1 := min(zInner, zMid), max(zInner, zMid)
		// Lower flared kick of Jersey barrier.
		bs.concrete.AddTaperedBox(apronH, apronH+0.36, -hw, hw, z0, z1, -hw*0.76, hw*0.76, z0, z1)
		// Upper steeper wall of Jersey barrier.
		bs.concrete.AddTaperedBox(apronH+0.36, h*0.86, -hw*0.76, hw*0.76, z0, z1, -hw*0.36, hw*0.36, z0, z1)

		// Impact attenuator sand barrels at the approach nose.
		zB0, zB1 := min(zMid, zTip), max(zMid, zTip)
		barrelZ := 0.5 * (zB0 + zB1)
		for _, bx := range []float64{-hw * 0.42, hw * 0.42} {
			bs.yellow.AddCylinder(bx, apronH, barrelZ, 0.24, 0.22, 0.68, 12, true, true)
			bs.rubber.AddCylinder(bx, apronH+0.68, barrelZ, 0.23, 0.21, 0.06, 12, true, true)
			bs.blackSteel.AddCylinder(bx, apronH+0.32, barrelZ, 0.245, 0.245, 0.12, 12, false, false)
		}
		// Lead nose attenuator barrel.
		leadZ := dir * (hd - 0.14)
		bs.yellow.AddCylinder(0, apronH, leadZ, 0.22, 0.20, 0.62, 12, true, true)
		bs.rubber.AddCylinder(0, apronH+0.62, leadZ, 0.21, 0.19, 0.06, 12, true, true)

		// Reflective chevron marker band on barrier face.
		tlbtAddHazardStripeBand(bs, -hw*0.38, apronH+0.42, zMid-0.04, hw*0.38, apronH+0.64, zMid+0.04, 4, false)
	}

	// Side rubber curb rub-rails along the central island deck.
	bs.rubber.AddBox(-hw-0.02, apronH+0.08, -deckHD+0.25, -hw+0.04, apronH+0.20, deckHD-0.25)
	bs.rubber.AddBox(hw-0.04, apronH+0.08, -deckHD+0.25, hw+0.02, apronH+0.20, deckHD-0.25)

	// Approach warning beacon & reflective keep-right sign post on the +Z nose.
	postZ := deckHD + 0.22 + rng.RangeF(-0.04, 0.04)
	bs.blackSteel.AddCylinder(0, h*0.84, postZ, 0.035, 0.035, h-h*0.84+0.05, 10, true, true)
	tlbtAddBeacon(bs, 0, h*0.88, postZ, 0.92)
}

// -----------------------------------------------------------------------------
// Preset 6: speed-gantry — Overhead highway speed limit & ANPR toll gantry
// -----------------------------------------------------------------------------

func tlbtBuildSpeedGantry(bs *tlbtBuilderSet, w, d, h float64, rng *tlbtRNG) {
	hw := w * 0.5
	towerX := hw - 0.48
	beamY := h - 1.15
	footH := 0.56

	// Twin concrete footing pedestals, rubber collars, and vertical lattice steel towers.
	for _, side := range []float64{-1, 1} {
		tx := side * towerX
		bs.concrete.AddTaperedBox(0, footH, tx-0.46, tx+0.46, -0.52, 0.52, tx-0.36, tx+0.36, -0.44, 0.44)
		bs.rubber.AddBox(tx-0.48, 0.14, -0.46, tx+0.48, 0.28, 0.46)
		bs.blackSteel.AddBox(tx-0.30, footH, -0.34, tx+0.30, footH+0.06, 0.34)

		// Front and rear vertical tower legs.
		for _, lz := range []float64{-0.24, 0.24} {
			bs.aluminum.AddCylinder(tx, footH+0.06, lz, 0.075, 0.068, h-footH-0.14, 12, true, true)
		}
		// Horizontal & diagonal lattice bracing up the tower.
		rungs := 6
		stepY := (beamY - footH - 0.20) / float64(rungs)
		for i := range rungs {
			y0 := footH + 0.16 + float64(i)*stepY
			y1 := y0 + stepY
			bs.blackSteel.AddCylinderBetween([3]float64{tx, y0, -0.24}, [3]float64{tx, y0, 0.24}, 0.028, 0.028, 8, true, true)
			if i%2 == 0 {
				bs.blackSteel.AddCylinderBetween([3]float64{tx, y0, -0.24}, [3]float64{tx, y1, 0.24}, 0.024, 0.024, 8, true, true)
			} else {
				bs.blackSteel.AddCylinderBetween([3]float64{tx, y0, 0.24}, [3]float64{tx, y1, -0.24}, 0.024, 0.024, 8, true, true)
			}
		}
	}

	// Overhead aluminum horizontal truss bridge spanning between the towers.
	trussTopY := beamY + 0.72
	for _, y := range []float64{beamY, trussTopY} {
		for _, z := range []float64{-0.24, 0.24} {
			bs.aluminum.AddCylinderBetween([3]float64{-towerX, y, z}, [3]float64{towerX, y, z}, 0.062, 0.062, 10, true, true)
		}
	}
	bays := 10
	bayW := (2.0 * towerX) / float64(bays)
	for i := range bays {
		x0 := -towerX + float64(i)*bayW
		x1 := x0 + bayW
		for _, z := range []float64{-0.24, 0.24} {
			bs.blackSteel.AddCylinderBetween([3]float64{x0, beamY, z}, [3]float64{x0, trussTopY, z}, 0.026, 0.026, 8, true, true)
			if i%2 == 0 {
				bs.blackSteel.AddCylinderBetween([3]float64{x0, beamY, z}, [3]float64{x1, trussTopY, z}, 0.022, 0.022, 8, true, true)
			} else {
				bs.blackSteel.AddCylinderBetween([3]float64{x0, trussTopY, z}, [3]float64{x1, beamY, z}, 0.022, 0.022, 8, true, true)
			}
		}
	}

	// Large highway speed limit & toll notice sign board mounted on the +Z face.
	signW := min(3.10, w*0.42)
	signH := 1.24
	signCY := beamY + 0.42
	signZ := 0.30
	bs.blackSteel.AddBox(-signW*0.5-0.05, signCY-signH*0.5-0.05, signZ-0.05, signW*0.5+0.05, signCY+signH*0.5+0.05, signZ+0.02)
	bs.barrierWht.AddBox(-signW*0.5, signCY-signH*0.5, signZ+0.02, signW*0.5, signCY+signH*0.5, signZ+0.05)

	// Red circular speed-limit ring on left half of sign board (segmented polygon ring).
	ringCX := -signW * 0.24
	ringR := 0.38
	ringSegs := 16
	for i := range ringSegs {
		a0 := 2.0 * math.Pi * float64(i) / float64(ringSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(ringSegs)
		p0 := [3]float64{ringCX + math.Cos(a0)*ringR, signCY + math.Sin(a0)*ringR, signZ + 0.065}
		p1 := [3]float64{ringCX + math.Cos(a1)*ringR, signCY + math.Sin(a1)*ringR, signZ + 0.065}
		bs.barrierRed.AddCylinderBetween(p0, p1, 0.042, 0.042, 6, true, true)
	}
	// Bold black horizontal legend bars on right half of sign board.
	bs.blackSteel.AddBox(0.05, signCY+0.14, signZ+0.05, signW*0.40, signCY+0.26, signZ+0.07)
	bs.blackSteel.AddBox(0.05, signCY-0.06, signZ+0.05, signW*0.32, signCY+0.04, signZ+0.07)
	bs.yellow.AddBox(0.05, signCY-0.28, signZ+0.05, signW*0.38, signCY-0.16, signZ+0.07)

	// Overhead sign floodlights projecting out from top of sign.
	for _, fx := range []float64{-signW * 0.30, signW * 0.30} {
		bs.blackSteel.AddBox(fx-0.03, signCY+signH*0.5+0.02, signZ, fx+0.03, signCY+signH*0.5+0.08, signZ+0.42)
		bs.blackSteel.AddBox(fx-0.18, signCY+signH*0.5-0.02, signZ+0.34, fx+0.18, signCY+signH*0.5+0.10, signZ+0.48)
		bs.floodlight.AddBox(fx-0.14, signCY+signH*0.5-0.04, signZ+0.36, fx+0.14, signCY+signH*0.5-0.01, signZ+0.46)
	}

	// Flanking lane-control signal boxes and ANPR transponder camera pods.
	openLeft := rng.Unit() > 0.30
	tlbtAddLaneSignalBox(bs, -hw*0.56, signCY, signZ+0.02, 0.92, 0.42, 0.14, 1.0, openLeft)
	tlbtAddLaneSignalBox(bs, hw*0.56, signCY, signZ+0.02, 0.92, 0.42, 0.14, 1.0, !openLeft)

	for _, cx := range []float64{-1.45, 1.45} {
		bs.aluminum.AddBox(cx-0.12, beamY-0.26, 0.12, cx+0.12, beamY-0.06, 0.42)
		bs.blackSteel.AddCylinderBetween([3]float64{cx, beamY - 0.16, 0.42}, [3]float64{cx, beamY - 0.22, 0.52}, 0.045, 0.055, 10, true, true)
		bs.ledRed.AddSphere([3]float64{cx + 0.06, beamY - 0.12, 0.43}, 0.018, 0.018, 0.018, 6, 8)
	}
}

// -----------------------------------------------------------------------------
// Preset 7: warning-bollard — Heavy steel safety bollard with strobe beacon
// -----------------------------------------------------------------------------

func tlbtBuildWarningBollard(bs *tlbtBuilderSet, w, d, h float64, rng *tlbtRNG) {
	hw, hd := w*0.5, d*0.5
	baseH := 0.10
	postR := min(hw, hd) * 0.36
	shaftH := h - baseH - 0.22

	// Asphalt collar and poured concrete footing pad with anchor bolts.
	bs.asphalt.AddBox(-hw, 0, -hd, hw, 0.03, hd)
	bs.concrete.AddTaperedBox(0.03, baseH, -hw*0.86, hw*0.86, -hd*0.86, hd*0.86, -hw*0.76, hw*0.76, -hd*0.76, hd*0.76)
	bs.blackSteel.AddCylinder(0, baseH, 0, postR*1.48, postR*1.42, 0.035, 16, true, true)
	for i := range 4 {
		a := math.Pi*0.25 + float64(i)*math.Pi*0.5
		bx := math.Cos(a) * postR * 1.24
		bz := math.Sin(a) * postR * 1.24
		bs.aluminum.AddCylinder(bx, baseH+0.035, bz, 0.016, 0.016, 0.025, 6, true, true)
	}

	// Main hazard-yellow steel bollard shaft with alternating reflective & rubber rings.
	yCur := baseH + 0.035
	bs.yellow.AddCylinder(0, yCur, 0, postR, postR, shaftH, 18, true, true)

	// Dual heavy rubber impact bumper collars.
	bs.rubber.AddCylinder(0, yCur+shaftH*0.22, 0, postR*1.12, postR*1.12, 0.09, 18, true, true)
	bs.rubber.AddCylinder(0, yCur+shaftH*0.52, 0, postR*1.12, postR*1.12, 0.09, 18, true, true)

	// High-visibility white & red reflective bands near the top.
	bs.barrierWht.AddCylinder(0, yCur+shaftH*0.70, 0, postR*1.03, postR*1.03, 0.09, 18, false, false)
	bs.barrierRed.AddCylinder(0, yCur+shaftH*0.81, 0, postR*1.03, postR*1.03, 0.09, 18, false, false)

	// Top warning strobe beacon with protective cage.
	beaconScale := 1.0 + rng.RangeF(-0.04, 0.04)
	tlbtAddBeacon(bs, 0, yCur+shaftH, 0, beaconScale)
}

// -----------------------------------------------------------------------------
// Preset 8: toll-plaza — Complete composed highway toll lane & checkpoint
// -----------------------------------------------------------------------------

func tlbtBuildTollPlaza(bs *tlbtBuilderSet, w, d, h float64, rng *tlbtRNG) {
	hw, hd := w*0.5, d*0.5
	roadH := 0.08

	// Full-width dark asphalt highway roadbed with concrete outer curbs.
	bs.asphalt.AddBox(-hw, 0, -hd, hw, roadH, hd)
	bs.concrete.AddBox(-hw, roadH, -hd, -hw+0.42, roadH+0.20, hd)
	bs.concrete.AddBox(hw-0.42, roadH, -hd, hw, roadH+0.20, hd)

	// Painted white highway lane edge lines and stop bar across the traffic lane (+X side).
	bs.barrierWht.AddBox(-0.55, roadH, -hd+0.30, -0.41, roadH+0.012, hd-0.30)
	bs.barrierWht.AddBox(hw-0.78, roadH, -hd+0.30, hw-0.64, roadH+0.012, hd-0.30)
	// Stop bar before the boom barrier.
	bs.barrierWht.AddBox(-0.35, roadH, 1.85, hw-0.85, roadH+0.012, 2.25)
	// Dashed center guide markings along the lane.
	for i := -4; i <= 4; i++ {
		if i == 1 || i == 2 {
			continue
		}
		zc := float64(i) * 1.25
		bs.barrierWht.AddBox(1.85, roadH, zc-0.34, 2.02, roadH+0.012, zc+0.34)
	}

	// 1. Concrete Jersey island flanking the left (-X) side of the traffic lane.
	islandX := -2.35
	var island tlbtBuilderSet
	tlbtBuildJerseyIsland(&island, 2.15, 9.20, 1.15, rng)
	tlbtAppendSet(bs, &island, [3]float64{islandX, roadH, 0.0}, 0, 0, 0, 1.0)

	// 2. Concrete & glass toll collector booth cabin seated on the Jersey island deck.
	var cabin tlbtBuilderSet
	tlbtBuildBoothCabin(&cabin, 2.30, 3.30, 3.05, rng)
	tlbtAppendSet(bs, &cabin, [3]float64{islandX, roadH + 0.28, -0.20}, 0, 0, 0, 1.0)

	// 3. Automated payment kiosk positioned ahead of the cabin facing the driver lane (+X).
	var kiosk tlbtBuilderSet
	tlbtBuildPaymentKiosk(&kiosk, 1.10, 1.00, 1.75, rng)
	tlbtAppendSet(bs, &kiosk, [3]float64{islandX + 0.45, roadH + 0.28, 2.25}, 0, math.Pi*0.5, 0, 0.92)

	// 4. Articulated boom barrier gate spanning the traffic lane exit.
	var barrier tlbtBuilderSet
	tlbtBuildBoomBarrier(&barrier, 4.70, 0.88, 1.32, rng)
	tlbtAppendSet(bs, &barrier, [3]float64{2.05, roadH, 2.65}, 0, 0, 0, 1.0)

	// 5. Full-span overhead toll plaza canopy sheltering island, cabin, and traffic lane.
	var canopy tlbtBuilderSet
	tlbtBuildTollCanopy(&canopy, w-0.60, 6.20, h, rng)
	tlbtAppendSet(bs, &canopy, [3]float64{0.0, roadH, 0.0}, 0, 0, 0, 1.0)

	// 6. Approach speed limit & ANPR gantry near the entry end (+Z).
	var gantry tlbtBuilderSet
	tlbtBuildSpeedGantry(&gantry, w-1.40, 1.15, h-0.35, rng)
	tlbtAppendSet(bs, &gantry, [3]float64{0.0, roadH, hd - 1.15}, 0, 0, 0, 1.0)

	// 7. Protective warning bollards guarding the exit curb and island corners.
	bollardPts := [][3]float64{
		{hw - 0.85, roadH, 3.65},
		{hw - 0.85, roadH, -3.65},
		{-hw + 0.85, roadH, 3.65},
		{-hw + 0.85, roadH, -3.65},
	}
	for _, bp := range bollardPts {
		var bol tlbtBuilderSet
		tlbtBuildWarningBollard(&bol, 0.58, 0.58, 1.15, rng)
		tlbtAppendSet(bs, &bol, bp, 0, 0, 0, 1.0)
	}
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with highway toll plaza lighting
// -----------------------------------------------------------------------------

// BuildTollboothSceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated tollbooth prop GLB asset under style-matched atmospheric lighting.
func BuildTollboothSceneDoc(glbRelPath string, report TollboothReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(3.2, radius*2.45)

	az := 0.52
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.25, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := tlbtLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := tlbtResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = tlbtResolveStyle(DefaultTollboothStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.05)
	fogMaxOp := float32(0.28)

	modelID := "tollbooth_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    tlbtRoundF32(camX),
			Y:    tlbtRoundF32(camY),
			PosZ: tlbtRoundF32(camZ),
			RotX: tlbtRoundF32(camPitch),
			RotY: tlbtRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "plaza_key",
			Name: "Plaza Key Light",
			X:    tlbtRoundF32(cx - dist*0.58),
			Y:    tlbtRoundF32(cy + dist*1.12),
			PosZ: tlbtRoundF32(cz + dist*0.64),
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
			ID:   "plaza_fill",
			Name: "Plaza Fill Light",
			X:    tlbtRoundF32(cx + spanX*0.72),
			Y:    tlbtRoundF32(max(2.0, spanY*0.86)),
			PosZ: tlbtRoundF32(cz - spanZ*0.52),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     tlbtRoundF32(max(16.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Tollbooth " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Tollbooth - " + report.Type,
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
				HeightFalloff: 0.10,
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

// BuildTollboothSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated tollbooth asset.
func BuildTollboothSceneYAML(glbRelPath string, report TollboothReport) ([]byte, error) {
	doc := BuildTollboothSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate tollbooth scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode tollbooth scene: %w", err)
	}
	return raw, nil
}

func tlbtLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(tlbtClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func tlbtRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
