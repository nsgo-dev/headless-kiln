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

// Supported procedural renewable-energy windfarm and substation prop presets for BuildWindfarm.
const (
	WindfarmTypeWindTurbine     = "wind-turbine"
	WindfarmTypeTransformerPad  = "transformer-pad"
	WindfarmTypeMetMast         = "met-mast"
	WindfarmTypeBladeCradle     = "blade-cradle"
	WindfarmTypeSwitchgearBox   = "switchgear-box"
	WindfarmTypeTurbineBase     = "turbine-base"
	WindfarmTypeWarningSignpost = "warning-signpost"
	WindfarmTypeWindfarmBay     = "windfarm-bay"
)

// Supported material and lighting styles for BuildWindfarm.
const (
	WindfarmStyleNordicWhite     = "nordic-white"
	WindfarmStyleOffshoreYellow  = "offshore-yellow"
	WindfarmStyleDesertSand      = "desert-sand"
	WindfarmStyleIndustrialSlate = "industrial-slate"
)

// Defaults for procedural windfarm prop generation.
const (
	DefaultWindfarmType  = WindfarmTypeWindTurbine
	DefaultWindfarmStyle = WindfarmStyleNordicWhite
	DefaultWindfarmSeed  = int64(1)
)

// WindfarmTypes returns all 8 supported windfarm prop presets in canonical order.
func WindfarmTypes() []string {
	return []string{
		WindfarmTypeWindTurbine,
		WindfarmTypeTransformerPad,
		WindfarmTypeMetMast,
		WindfarmTypeBladeCradle,
		WindfarmTypeSwitchgearBox,
		WindfarmTypeTurbineBase,
		WindfarmTypeWarningSignpost,
		WindfarmTypeWindfarmBay,
	}
}

// WindfarmStyles returns all 4 supported windfarm material and lighting styles in canonical order.
func WindfarmStyles() []string {
	return []string{
		WindfarmStyleNordicWhite,
		WindfarmStyleOffshoreYellow,
		WindfarmStyleDesertSand,
		WindfarmStyleIndustrialSlate,
	}
}

// WindfarmOptions configures procedural renewable-energy windfarm and substation
// prop generation. Generated assets rest flush on y = 0 with deterministic geometry,
// clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type WindfarmOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// WindfarmReport summarizes a generated procedural windfarm prop asset.
type WindfarmReport struct {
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

type wdfmDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func wdfmDefaultDims(preset string) (wdfmDefaults, bool) {
	switch preset {
	case WindfarmTypeWindTurbine:
		return wdfmDefaults{Width: 14.0, Depth: 4.8, Height: 22.0}, true
	case WindfarmTypeTransformerPad:
		return wdfmDefaults{Width: 4.4, Depth: 3.6, Height: 3.2}, true
	case WindfarmTypeMetMast:
		return wdfmDefaults{Width: 2.8, Depth: 2.8, Height: 14.0}, true
	case WindfarmTypeBladeCradle:
		return wdfmDefaults{Width: 8.6, Depth: 2.6, Height: 2.4}, true
	case WindfarmTypeSwitchgearBox:
		return wdfmDefaults{Width: 2.4, Depth: 1.4, Height: 2.3}, true
	case WindfarmTypeTurbineBase:
		return wdfmDefaults{Width: 6.4, Depth: 6.4, Height: 4.6}, true
	case WindfarmTypeWarningSignpost:
		return wdfmDefaults{Width: 1.5, Depth: 0.7, Height: 2.5}, true
	case WindfarmTypeWindfarmBay:
		return wdfmDefaults{Width: 18.0, Depth: 18.0, Height: 22.4}, true
	default:
		return wdfmDefaults{}, false
	}
}

type wdfmStyleSpec struct {
	fiberglassRGB [3]float32
	fiberglassRgh float32
	crimsonRGB    [3]float32
	steelRGB      [3]float32
	steelRough    float32
	concreteRGB   [3]float32
	concreteRough float32
	slateRGB      [3]float32
	copperRGB     [3]float32
	yellowRGB     [3]float32
	gravelRGB     [3]float32
	beaconRGB     [3]float32
	ledRGB        [3]float32
	beaconGain    float32
	ledGain       float32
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

func wdfmResolveStyle(name string) (string, wdfmStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultWindfarmStyle
	}
	switch s {
	case WindfarmStyleNordicWhite:
		return s, wdfmStyleSpec{
			fiberglassRGB: [3]float32{0.92, 0.93, 0.94},
			fiberglassRgh: 0.24,
			crimsonRGB:    [3]float32{0.84, 0.12, 0.14},
			steelRGB:      [3]float32{0.68, 0.71, 0.74},
			steelRough:    0.34,
			concreteRGB:   [3]float32{0.62, 0.63, 0.62},
			concreteRough: 0.88,
			slateRGB:      [3]float32{0.20, 0.23, 0.26},
			copperRGB:     [3]float32{0.76, 0.42, 0.24},
			yellowRGB:     [3]float32{0.92, 0.72, 0.08},
			gravelRGB:     [3]float32{0.46, 0.47, 0.46},
			beaconRGB:     [3]float32{1.00, 0.14, 0.12},
			ledRGB:        [3]float32{0.14, 0.96, 0.40},
			beaconGain:    3.2,
			ledGain:       2.4,
			skyZenith:     "#24568f",
			skyHorizon:    "#9fc2e0",
			skyGround:     "#3b443e",
			fogColor:      "#a4bed4",
			keyHex:        "#fff8eb",
			fillHex:       "#99c4eb",
			ambientHex:    "#7c8fa3",
			keyIntensity:  2.7,
			fillIntensity: 1.4,
			ambientInt:    0.58,
			iblInt:        0.94,
			fogDensity:    0.006,
		}, nil
	case WindfarmStyleOffshoreYellow:
		return s, wdfmStyleSpec{
			fiberglassRGB: [3]float32{0.84, 0.86, 0.88},
			fiberglassRgh: 0.28,
			crimsonRGB:    [3]float32{0.88, 0.16, 0.10},
			steelRGB:      [3]float32{0.56, 0.61, 0.66},
			steelRough:    0.38,
			concreteRGB:   [3]float32{0.54, 0.56, 0.58},
			concreteRough: 0.86,
			slateRGB:      [3]float32{0.16, 0.21, 0.27},
			copperRGB:     [3]float32{0.72, 0.40, 0.22},
			yellowRGB:     [3]float32{0.96, 0.74, 0.04},
			gravelRGB:     [3]float32{0.36, 0.40, 0.44},
			beaconRGB:     [3]float32{1.00, 0.16, 0.10},
			ledRGB:        [3]float32{0.10, 0.98, 0.52},
			beaconGain:    3.6,
			ledGain:       2.6,
			skyZenith:     "#2c4863",
			skyHorizon:    "#8ba5b8",
			skyGround:     "#21384a",
			fogColor:      "#7d96a8",
			keyHex:        "#eef5ff",
			fillHex:       "#7da5c4",
			ambientHex:    "#677c8f",
			keyIntensity:  2.3,
			fillIntensity: 1.5,
			ambientInt:    0.56,
			iblInt:        0.90,
			fogDensity:    0.011,
		}, nil
	case WindfarmStyleDesertSand:
		return s, wdfmStyleSpec{
			fiberglassRGB: [3]float32{0.91, 0.88, 0.80},
			fiberglassRgh: 0.30,
			crimsonRGB:    [3]float32{0.80, 0.18, 0.14},
			steelRGB:      [3]float32{0.66, 0.62, 0.54},
			steelRough:    0.42,
			concreteRGB:   [3]float32{0.72, 0.65, 0.54},
			concreteRough: 0.90,
			slateRGB:      [3]float32{0.28, 0.25, 0.22},
			copperRGB:     [3]float32{0.80, 0.46, 0.24},
			yellowRGB:     [3]float32{0.90, 0.66, 0.12},
			gravelRGB:     [3]float32{0.66, 0.56, 0.42},
			beaconRGB:     [3]float32{1.00, 0.22, 0.12},
			ledRGB:        [3]float32{0.24, 0.94, 0.38},
			beaconGain:    3.0,
			ledGain:       2.3,
			skyZenith:     "#285b94",
			skyHorizon:    "#dfc096",
			skyGround:     "#6b543b",
			fogColor:      "#c9ae89",
			keyHex:        "#ffe8c2",
			fillHex:       "#b3997d",
			ambientHex:    "#998268",
			keyIntensity:  2.9,
			fillIntensity: 1.3,
			ambientInt:    0.54,
			iblInt:        0.88,
			fogDensity:    0.008,
		}, nil
	case WindfarmStyleIndustrialSlate:
		return s, wdfmStyleSpec{
			fiberglassRGB: [3]float32{0.70, 0.73, 0.76},
			fiberglassRgh: 0.32,
			crimsonRGB:    [3]float32{0.86, 0.10, 0.12},
			steelRGB:      [3]float32{0.46, 0.49, 0.53},
			steelRough:    0.40,
			concreteRGB:   [3]float32{0.44, 0.45, 0.46},
			concreteRough: 0.90,
			slateRGB:      [3]float32{0.13, 0.15, 0.18},
			copperRGB:     [3]float32{0.70, 0.38, 0.20},
			yellowRGB:     [3]float32{0.88, 0.68, 0.06},
			gravelRGB:     [3]float32{0.32, 0.33, 0.35},
			beaconRGB:     [3]float32{1.00, 0.12, 0.10},
			ledRGB:        [3]float32{0.12, 1.00, 0.44},
			beaconGain:    3.8,
			ledGain:       2.8,
			skyZenith:     "#162230",
			skyHorizon:    "#4a5969",
			skyGround:     "#1c2024",
			fogColor:      "#3c4752",
			keyHex:        "#d4e2f5",
			fillHex:       "#889eb5",
			ambientHex:    "#4f5d6b",
			keyIntensity:  2.1,
			fillIntensity: 1.6,
			ambientInt:    0.46,
			iblInt:        0.78,
			fogDensity:    0.012,
		}, nil
	default:
		return "", wdfmStyleSpec{}, fmt.Errorf("scene: unsupported windfarm style %q (want one of: %s)", name, strings.Join(WindfarmStyles(), ", "))
	}
}

type wdfmResolvedOpts struct {
	preset  string
	style   string
	palette wdfmStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims wdfmDefaults
	seed    int64
}

func wdfmIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func wdfmResolveOptions(opts WindfarmOptions) (wdfmResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultWindfarmType
	}
	defs, ok := wdfmDefaultDims(preset)
	if !ok {
		return wdfmResolvedOpts{}, fmt.Errorf("scene: unsupported windfarm type %q (want one of: %s)", opts.Type, strings.Join(WindfarmTypes(), ", "))
	}

	styleName, pal, err := wdfmResolveStyle(opts.Style)
	if err != nil {
		return wdfmResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !wdfmIsPosFinite(w) {
		return wdfmResolvedOpts{}, fmt.Errorf("scene: windfarm width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !wdfmIsPosFinite(d) {
		return wdfmResolvedOpts{}, fmt.Errorf("scene: windfarm depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !wdfmIsPosFinite(h) {
		return wdfmResolvedOpts{}, fmt.Errorf("scene: windfarm height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultWindfarmSeed
	}

	return wdfmResolvedOpts{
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

// wdfmRNG is a deterministic xorshift64* PRNG for windfarm prop generation.
type wdfmRNG struct {
	state uint64
}

func wdfmNewRNG(seed int64) *wdfmRNG {
	s := uint64(seed) ^ 0x5744464d47454e31
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &wdfmRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *wdfmRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *wdfmRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *wdfmRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// wdfmMeshBuilder accumulates geometry for one PBR material slot.
type wdfmMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type wdfmBuilderSet struct {
	fiberglass wdfmMeshBuilder
	crimson    wdfmMeshBuilder
	steel      wdfmMeshBuilder
	concrete   wdfmMeshBuilder
	slate      wdfmMeshBuilder
	copper     wdfmMeshBuilder
	yellow     wdfmMeshBuilder
	gravel     wdfmMeshBuilder
	beacon     wdfmMeshBuilder
	led        wdfmMeshBuilder
}

func (bs *wdfmBuilderSet) AllBuilders() []*wdfmMeshBuilder {
	return []*wdfmMeshBuilder{
		&bs.fiberglass,
		&bs.crimson,
		&bs.steel,
		&bs.concrete,
		&bs.slate,
		&bs.copper,
		&bs.yellow,
		&bs.gravel,
		&bs.beacon,
		&bs.led,
	}
}

func wdfmClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func wdfmVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func wdfmVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func wdfmVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func wdfmVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func wdfmVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func wdfmVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func wdfmVecNorm(a [3]float64) [3]float64 {
	l := wdfmVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func wdfmToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func wdfmRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func (b *wdfmMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64, uScale, vScale float64) {
	nn := wdfmVecNorm(n)
	base := uint32(len(b.Pos))
	nv := wdfmToVec3(nn)
	b.Pos = append(b.Pos, wdfmToVec3(p0), wdfmToVec3(p1), wdfmToVec3(p2), wdfmToVec3(p3))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uScale), Y: 0},
		math3d.Vec2{X: float32(uScale), Y: float32(vScale)},
		math3d.Vec2{X: 0, Y: float32(vScale)},
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *wdfmMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *wdfmMeshBuilder) AddRotatedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	xf := func(p [3]float64) [3]float64 {
		return wdfmVecAdd(center, wdfmRotEuler(p, rx, ry, rz))
	}
	xn := func(n [3]float64) [3]float64 {
		return wdfmVecNorm(wdfmRotEuler(n, rx, ry, rz))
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

func (b *wdfmMeshBuilder) AddTaperedBox(y0, y1, x0b, x1b, z0b, z1b, x0t, x1t, z0t, z1t float64) {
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
		return wdfmVecNorm(wdfmVecCross(wdfmVecSub(c, a), wdfmVecSub(d, a)))
	}

	dy := y1 - y0
	b.AddQuad(b01, b11, t11, t01, faceNormal(b01, b11, t11), max(x1b-x0b, 0.1), dy)
	b.AddQuad(b10, b00, t00, t10, faceNormal(b10, b00, t00), max(x1b-x0b, 0.1), dy)
	b.AddQuad(b11, b10, t10, t11, faceNormal(b11, b10, t10), max(z1b-z0b, 0.1), dy)
	b.AddQuad(b00, b01, t01, t00, faceNormal(b00, b01, t01), max(z1b-z0b, 0.1), dy)
	if x1t > x0t+1e-6 && z1t > z0t+1e-6 {
		b.AddQuad(t01, t11, t10, t00, [3]float64{0, 1, 0}, x1t-x0t, z1t-z0t)
	}
	if x1b > x0b+1e-6 && z1b > z0b+1e-6 {
		b.AddQuad(b00, b10, b11, b01, [3]float64{0, -1, 0}, x1b-x0b, z1b-z0b)
	}
}

func (b *wdfmMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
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
		n0 := wdfmVecNorm([3]float64{c0, slope, s0})
		n1 := wdfmVecNorm([3]float64{c1, slope, s1})
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		base := uint32(len(b.Pos))
		b.Pos = append(b.Pos, wdfmToVec3(p00), wdfmToVec3(p10), wdfmToVec3(p11), wdfmToVec3(p01))
		b.Nrm = append(b.Nrm, wdfmToVec3(n0), wdfmToVec3(n1), wdfmToVec3(n1), wdfmToVec3(n0))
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

func (b *wdfmMeshBuilder) AddCylinderBetween(a, c [3]float64, rA, rC float64, segs int, capA, capC bool) {
	dir := wdfmVecSub(c, a)
	length := wdfmVecLen(dir)
	if length < 1e-6 || (rA < 1e-6 && rC < 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	axis := wdfmVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(wdfmVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	u := wdfmVecNorm(wdfmVecCross(axis, ref))
	v := wdfmVecNorm(wdfmVecCross(axis, u))
	slope := (rA - rC) / length

	ptAt := func(origin [3]float64, rad, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return wdfmVecAdd(origin, wdfmVecAdd(wdfmVecScale(u, rad*ca), wdfmVecScale(v, rad*sa)))
	}
	nrmAt := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := wdfmVecAdd(wdfmVecScale(u, ca), wdfmVecScale(v, sa))
		return wdfmVecNorm(wdfmVecAdd(radial, wdfmVecScale(axis, slope)))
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
		b.Pos = append(b.Pos, wdfmToVec3(p00), wdfmToVec3(p10), wdfmToVec3(p11), wdfmToVec3(p01))
		b.Nrm = append(b.Nrm, wdfmToVec3(n0), wdfmToVec3(n1), wdfmToVec3(n1), wdfmToVec3(n0))
		b.Uv = append(b.Uv,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: float32(length)},
			math3d.Vec2{X: u0, Y: float32(length)},
		)
		b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
	}

	if capA && rA > 1e-6 {
		nNeg := wdfmVecScale(axis, -1)
		centerIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, wdfmToVec3(a))
		b.Nrm = append(b.Nrm, wdfmToVec3(nNeg))
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			b.Pos = append(b.Pos, wdfmToVec3(ptAt(a, rA, ang)))
			b.Nrm = append(b.Nrm, wdfmToVec3(nNeg))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(next), ringStart+uint32(i))
		}
	}
	if capC && rC > 1e-6 {
		centerIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, wdfmToVec3(c))
		b.Nrm = append(b.Nrm, wdfmToVec3(axis))
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			b.Pos = append(b.Pos, wdfmToVec3(ptAt(c, rC, ang)))
			b.Nrm = append(b.Nrm, wdfmToVec3(axis))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(i), ringStart+uint32(next))
		}
	}
}

func (b *wdfmMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, rings, segs int) {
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
			n := wdfmVecNorm([3]float64{nx / max(rx, 1e-6), ny / max(ry, 1e-6), nz / max(rz, 1e-6)})
			b.Pos = append(b.Pos, wdfmToVec3(p))
			b.Nrm = append(b.Nrm, wdfmToVec3(n))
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

func (b *wdfmMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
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
			n := wdfmVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = wdfmToVec3(n)
		}
	}
}

func (b *wdfmMeshBuilder) InternalAppendFrom(src *wdfmMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := wdfmVecAdd(offset, wdfmRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := wdfmVecNorm(wdfmRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, wdfmToVec3(pr))
		b.Nrm = append(b.Nrm, wdfmToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func wdfmAppendSet(dst, src *wdfmBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func wdfmSetBoundsY(bs *wdfmBuilderSet) (float64, float64) {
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

// wdfmAddAviationBeacon adds an industrial aviation obstruction beacon with steel guard cage and green status ring.
func wdfmAddAviationBeacon(bs *wdfmBuilderSet, cx, y0, cz, scale float64) {
	r := 0.08 * scale
	h := 0.16 * scale
	bs.slate.AddCylinder(cx, y0, cz, r*1.25, r*1.10, 0.04*scale, 12, true, true)
	bs.led.AddCylinder(cx, y0+0.04*scale, cz, r*1.06, r*1.06, 0.02*scale, 12, true, true)
	bs.beacon.AddCylinder(cx, y0+0.06*scale, cz, r*0.86, r*0.78, h, 12, true, true)
	bs.beacon.AddSphere([3]float64{cx, y0 + 0.06*scale + h, cz}, r*0.78, r*0.64, r*0.78, 6, 12)
	for i := range 4 {
		a := float64(i)*math.Pi*0.5 + math.Pi*0.25
		bx := cx + math.Cos(a)*r*0.98
		bz := cz + math.Sin(a)*r*0.98
		bs.steel.AddCylinder(bx, y0+0.035*scale, bz, 0.009*scale, 0.009*scale, h+0.05*scale, 6, true, true)
	}
}

// wdfmAddAccessLadder adds a vertical galvanized steel service ladder with side rails, rungs, and optional safety cage hoops.
func wdfmAddAccessLadder(bs *wdfmBuilderSet, cx, y0, y1, zFace, dirZ, width float64, withCage bool) {
	if y1 <= y0+0.25 {
		return
	}
	hw := width * 0.5
	railZ := zFace + dirZ*0.10
	bs.steel.AddCylinder(cx-hw, y0, railZ, 0.022, 0.022, y1-y0, 8, true, true)
	bs.steel.AddCylinder(cx+hw, y0, railZ, 0.022, 0.022, y1-y0, 8, true, true)

	// Standoff brackets into tower/wall.
	nBrk := max(2, int((y1-y0)/1.1)+1)
	for i := range nBrk {
		by := y0 + 0.18 + (y1-y0-0.36)*float64(i)/float64(max(1, nBrk-1))
		bs.steel.AddBox(cx-hw-0.02, by-0.02, min(zFace, railZ), cx-hw+0.02, by+0.02, max(zFace, railZ))
		bs.steel.AddBox(cx+hw-0.02, by-0.02, min(zFace, railZ), cx+hw+0.02, by+0.02, max(zFace, railZ))
	}

	// Rungs every ~0.30 m.
	nRungs := max(3, int((y1-y0)/0.30))
	for i := range nRungs {
		ry := y0 + 0.16 + (y1-y0-0.32)*float64(i)/float64(max(1, nRungs-1))
		bs.steel.AddCylinderBetween([3]float64{cx - hw, ry, railZ}, [3]float64{cx + hw, ry, railZ}, 0.014, 0.014, 6, false, false)
	}

	if withCage && y1-y0 > 2.2 {
		cageBot := y0 + 1.85
		cageR := hw + 0.24
		nHoops := max(2, int((y1-cageBot)/0.85)+1)
		hoopSegs := 8
		for i := range nHoops {
			hy := cageBot + (y1-cageBot-0.15)*float64(i)/float64(max(1, nHoops-1))
			for s := range hoopSegs {
				a0 := math.Pi * float64(s) / float64(hoopSegs)
				a1 := math.Pi * float64(s+1) / float64(hoopSegs)
				p0 := [3]float64{cx + math.Cos(a0)*cageR, hy, railZ + dirZ*math.Sin(a0)*cageR}
				p1 := [3]float64{cx + math.Cos(a1)*cageR, hy, railZ + dirZ*math.Sin(a1)*cageR}
				bs.steel.AddCylinderBetween(p0, p1, 0.013, 0.013, 6, true, true)
			}
		}
		// Vertical cage straps.
		for _, a := range []float64{math.Pi * 0.25, math.Pi * 0.5, math.Pi * 0.75} {
			sx := cx + math.Cos(a)*cageR
			sz := railZ + dirZ*math.Sin(a)*cageR
			bs.steel.AddCylinder(sx, cageBot, sz, 0.012, 0.012, y1-cageBot-0.15, 6, true, true)
		}
	}
}

// wdfmAddAirfoilBlade lofts a sculpted pitched wind-turbine airfoil blade along +Y
// from root (y=0) to tip (y=length), with circular root collar, tapered cambered
// NACA-style airfoil sections, smooth aerodynamic pitch twist, and red aviation
// warning tip over the outer 22% of the span. The caller transforms the blade
// around the hub center via a local builder set.
func wdfmAddAirfoilBlade(bs *wdfmBuilderSet, length, maxChord, rootRadius float64) {
	const (
		spanSteps = 14
		profSegs  = 16
		tipStart  = 11 // outer ~21% painted aviation crimson
	)

	// Compute one cross-section ring in blade-local coords:
	// span along +Y, chord along X, thickness along Z.
	ringPts := func(step int) [profSegs][3]float64 {
		t := float64(step) / float64(spanSteps)
		y := t * length

		// Chord distribution: circular root -> widest at t=0.22 -> tapered tip.
		var chord, thick float64
		if t < 0.14 {
			u := t / 0.14
			chord = rootRadius*2.0*(1.0-u) + maxChord*u
			thick = rootRadius*2.0*(1.0-u) + (maxChord*0.24)*u
		} else {
			u := (t - 0.14) / 0.86
			chord = maxChord * (1.0 - 0.78*math.Pow(u, 1.15))
			thick = max(0.035, chord*(0.24-0.12*u))
		}

		// Aerodynamic pitch twist: ~24 deg near root down to ~4 deg at tip.
		twist := (0.42*(1.0-t) + 0.07*t)
		ct, st := math.Cos(twist), math.Sin(twist)

		// Slight pre-bend forward (+Z) and sweep along X for realism.
		preBendZ := 0.045 * length * t * t
		blendAirfoil := wdfmClamp((t-0.06)/0.14, 0.0, 1.0)

		var ring [profSegs][3]float64
		for i := range profSegs {
			ang := 2.0 * math.Pi * float64(i) / float64(profSegs)
			// Circular root profile.
			cx := math.Cos(ang) * (chord * 0.5)
			cz := math.Sin(ang) * (thick * 0.5)

			// Cambered teardrop airfoil profile: rounded leading edge at +X, tapered trailing edge at -X.
			u := 0.5 * (1.0 + math.Cos(ang)) // 1 at LE (+X), 0 at TE (-X)
			ax := (u - 0.35) * chord
			// NACA-inspired thickness envelope.
			yt := 0.5 * thick * (1.48*math.Sqrt(max(1e-4, u)) - 0.63*u - 0.52*u*u - 0.33*u*u*u)
			if math.Sin(ang) < 0 {
				yt = -yt
			}
			camber := 0.045 * chord * 4.0 * u * (1.0 - u)
			az := yt + camber

			lx := cx*(1.0-blendAirfoil) + ax*blendAirfoil
			lz := cz*(1.0-blendAirfoil) + az*blendAirfoil

			// Apply pitch twist around Y axis.
			rx := lx*ct - lz*st
			rz := lx*st + lz*ct + preBendZ
			ring[i] = [3]float64{rx, y, rz}
		}
		return ring
	}

	rings := make([][profSegs][3]float64, spanSteps+1)
	for s := 0; s <= spanSteps; s++ {
		rings[s] = ringPts(s)
	}

	// Emit lofted quads between adjacent rings.
	for s := 0; s < spanSteps; s++ {
		dst := &bs.fiberglass
		if s >= tipStart {
			dst = &bs.crimson
		}
		v0 := float32(s) / float32(spanSteps)
		v1 := float32(s+1) / float32(spanSteps)
		for i := range profSegs {
			next := (i + 1) % profSegs
			p00 := rings[s][i]
			p10 := rings[s][next]
			p11 := rings[s+1][next]
			p01 := rings[s+1][i]

			// Outward normal from cross product of ring edge and span edge.
			eU := wdfmVecSub(p10, p00)
			eV := wdfmVecSub(p01, p00)
			n := wdfmVecNorm(wdfmVecCross(eV, eU))

			u0 := float32(i) / float32(profSegs)
			u1 := float32(i+1) / float32(profSegs)

			base := uint32(len(dst.Pos))
			nv := wdfmToVec3(n)
			dst.Pos = append(dst.Pos, wdfmToVec3(p00), wdfmToVec3(p10), wdfmToVec3(p11), wdfmToVec3(p01))
			dst.Nrm = append(dst.Nrm, nv, nv, nv, nv)
			dst.Uv = append(dst.Uv,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u1, Y: v0},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u0, Y: v1},
			)
			dst.Idx = append(dst.Idx, base, base+2, base+1, base, base+3, base+2)
		}
	}

	// Close blade tip cap in crimson.
	tipRing := rings[spanSteps]
	var tipCenter [3]float64
	for i := range profSegs {
		tipCenter = wdfmVecAdd(tipCenter, tipRing[i])
	}
	tipCenter = wdfmVecScale(tipCenter, 1.0/float64(profSegs))
	tipCenter[1] += 0.03
	cIdx := uint32(len(bs.crimson.Pos))
	bs.crimson.Pos = append(bs.crimson.Pos, wdfmToVec3(tipCenter))
	bs.crimson.Nrm = append(bs.crimson.Nrm, math3d.Vec3{X: 0, Y: 1, Z: 0})
	bs.crimson.Uv = append(bs.crimson.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
	ringStart := uint32(len(bs.crimson.Pos))
	for i := range profSegs {
		ang := 2.0 * math.Pi * float64(i) / float64(profSegs)
		bs.crimson.Pos = append(bs.crimson.Pos, wdfmToVec3(tipRing[i]))
		bs.crimson.Nrm = append(bs.crimson.Nrm, math3d.Vec3{X: 0, Y: 1, Z: 0})
		bs.crimson.Uv = append(bs.crimson.Uv, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
	}
	for i := range profSegs {
		next := (i + 1) % profSegs
		bs.crimson.Idx = append(bs.crimson.Idx, cIdx, ringStart+uint32(next), ringStart+uint32(i))
	}
}

// BuildWindfarm generates a deterministic procedural renewable-energy windfarm or
// substation prop asset aligned flush to y = 0 with clean UVs, outward unit normals,
// tangents, and multi-material PBR slots.
func BuildWindfarm(opts WindfarmOptions) (*scenemodel.Built, WindfarmReport, error) {
	norm, err := wdfmResolveOptions(opts)
	if err != nil {
		return nil, WindfarmReport{}, err
	}

	rng := wdfmNewRNG(norm.seed)
	var bs wdfmBuilderSet

	switch norm.preset {
	case WindfarmTypeWindTurbine:
		wdfmBuildWindTurbine(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case WindfarmTypeTransformerPad:
		wdfmBuildTransformerPad(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case WindfarmTypeMetMast:
		wdfmBuildMetMast(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case WindfarmTypeBladeCradle:
		wdfmBuildBladeCradle(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case WindfarmTypeSwitchgearBox:
		wdfmBuildSwitchgearBox(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case WindfarmTypeTurbineBase:
		wdfmBuildTurbineBase(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case WindfarmTypeWarningSignpost:
		wdfmBuildWarningSignpost(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case WindfarmTypeWindfarmBay:
		wdfmBuildWindfarmBay(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := wdfmSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type wdfmSlot struct {
		name      string
		builder   *wdfmMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []wdfmSlot{
		{
			name:      "fiberglass_composite",
			builder:   &bs.fiberglass,
			color:     math3d.Vec4{X: pal.fiberglassRGB[0], Y: pal.fiberglassRGB[1], Z: pal.fiberglassRGB[2], W: 1.0},
			roughness: pal.fiberglassRgh,
			metallic:  0.04,
		},
		{
			name:      "aviation_crimson",
			builder:   &bs.crimson,
			color:     math3d.Vec4{X: pal.crimsonRGB[0], Y: pal.crimsonRGB[1], Z: pal.crimsonRGB[2], W: 1.0},
			roughness: 0.30,
			metallic:  0.08,
		},
		{
			name:      "galvanized_steel",
			builder:   &bs.steel,
			color:     math3d.Vec4{X: pal.steelRGB[0], Y: pal.steelRGB[1], Z: pal.steelRGB[2], W: 1.0},
			roughness: pal.steelRough,
			metallic:  0.84,
		},
		{
			name:      "poured_concrete",
			builder:   &bs.concrete,
			color:     math3d.Vec4{X: pal.concreteRGB[0], Y: pal.concreteRGB[1], Z: pal.concreteRGB[2], W: 1.0},
			roughness: pal.concreteRough,
			metallic:  0.02,
		},
		{
			name:      "slate_fins",
			builder:   &bs.slate,
			color:     math3d.Vec4{X: pal.slateRGB[0], Y: pal.slateRGB[1], Z: pal.slateRGB[2], W: 1.0},
			roughness: 0.44,
			metallic:  0.62,
		},
		{
			name:      "copper_busbar",
			builder:   &bs.copper,
			color:     math3d.Vec4{X: pal.copperRGB[0], Y: pal.copperRGB[1], Z: pal.copperRGB[2], W: 1.0},
			roughness: 0.28,
			metallic:  0.88,
		},
		{
			name:      "hazard_yellow",
			builder:   &bs.yellow,
			color:     math3d.Vec4{X: pal.yellowRGB[0], Y: pal.yellowRGB[1], Z: pal.yellowRGB[2], W: 1.0},
			roughness: 0.34,
			metallic:  0.22,
		},
		{
			name:      "gravel_pad",
			builder:   &bs.gravel,
			color:     math3d.Vec4{X: pal.gravelRGB[0], Y: pal.gravelRGB[1], Z: pal.gravelRGB[2], W: 1.0},
			roughness: 0.94,
			metallic:  0.01,
		},
		{
			name:      "aviation_beacon",
			builder:   &bs.beacon,
			color:     math3d.Vec4{X: pal.beaconRGB[0], Y: pal.beaconRGB[1], Z: pal.beaconRGB[2], W: 1.0},
			roughness: 0.16,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.beaconRGB[0] * pal.beaconGain,
				Y: pal.beaconRGB[1] * pal.beaconGain,
				Z: pal.beaconRGB[2] * pal.beaconGain,
			},
		},
		{
			name:      "status_led",
			builder:   &bs.led,
			color:     math3d.Vec4{X: pal.ledRGB[0], Y: pal.ledRGB[1], Z: pal.ledRGB[2], W: 1.0},
			roughness: 0.16,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.ledRGB[0] * pal.ledGain,
				Y: pal.ledRGB[1] * pal.ledGain,
				Z: pal.ledRGB[2] * pal.ledGain,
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
			return nil, WindfarmReport{}, fmt.Errorf("scene: windfarm %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, WindfarmReport{}, fmt.Errorf("scene: windfarm %q produced no geometry", norm.preset)
	}

	nodeName := "windfarm_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, WindfarmReport{}, err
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

	report := WindfarmReport{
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
// Preset 1: wind-turbine — 3-blade utility wind turbine
// -----------------------------------------------------------------------------

func wdfmBuildWindTurbine(bs *wdfmBuilderSet, w, d, h float64, rng *wdfmRNG) {
	bladeLen := min(w*0.50, h*0.33)
	hubY := h - bladeLen
	if hubY < h*0.58 {
		hubY = h * 0.58
		bladeLen = h - hubY
	}

	// Octagonal poured concrete foundation pad & chamfered pedestal.
	bs.concrete.AddCylinder(0, 0, 0, 2.35, 2.20, 0.42, 8, true, true)
	bs.concrete.AddCylinder(0, 0.42, 0, 1.65, 1.38, 0.36, 12, true, true)

	// Anchor bolt flange ring.
	bs.steel.AddCylinder(0, 0.78, 0, 1.18, 1.18, 0.12, 20, true, true)
	for i := range 16 {
		a := 2.0 * math.Pi * float64(i) / 16.0
		bs.slate.AddCylinder(math.Cos(a)*1.08, 0.90, math.Sin(a)*1.08, 0.035, 0.035, 0.07, 6, true, true)
	}

	// Hazard yellow transition collar (lower tower section).
	collarH := 1.85
	bs.yellow.AddCylinder(0, 0.90, 0, 0.98, 0.92, collarH, 24, true, true)

	// Service entry door & small access platform at base.
	bs.steel.AddBox(-0.78, 0.78, 0.92, 0.78, 0.88, 1.62)
	// Platform guardrails.
	for _, px := range []float64{-0.74, 0.74} {
		bs.yellow.AddCylinder(px, 0.88, 1.56, 0.024, 0.024, 0.92, 8, true, true)
		bs.yellow.AddCylinderBetween([3]float64{px, 1.76, 0.96}, [3]float64{px, 1.76, 1.56}, 0.022, 0.022, 6, true, true)
		bs.yellow.AddCylinderBetween([3]float64{px, 1.34, 0.96}, [3]float64{px, 1.34, 1.56}, 0.018, 0.018, 6, true, true)
	}
	bs.yellow.AddCylinderBetween([3]float64{-0.74, 1.76, 1.56}, [3]float64{0.74, 1.76, 1.56}, 0.022, 0.022, 6, true, true)
	// Entry steps up to platform.
	for i := range 3 {
		sy := 0.22 + float64(i)*0.22
		sz := 1.98 - float64(i)*0.16
		bs.steel.AddBox(-0.42, sy-0.04, sz-0.12, 0.42, sy, sz+0.12)
	}
	// Recessed steel door frame + status LED.
	bs.slate.AddBox(-0.42, 0.96, 0.88, 0.42, 2.48, 1.02)
	bs.steel.AddBox(-0.34, 1.02, 0.94, 0.34, 2.40, 1.04)
	bs.led.AddBox(0.24, 2.22, 1.02, 0.32, 2.30, 1.06)

	// Exterior service access ladder on the -Z side of the lower transition collar.
	wdfmAddAccessLadder(bs, 0, 0.78, 2.75, -0.96, -1.0, 0.42, false)

	// Tapered tubular fiberglass/painted steel tower in 3 flanged sections.
	towerBot := 0.90 + collarH
	towerTop := hubY - 0.65
	towerH := towerTop - towerBot
	r0, r1 := 0.92, 0.48
	for s := range 3 {
		t0 := float64(s) / 3.0
		t1 := float64(s+1) / 3.0
		yA := towerBot + t0*towerH
		yB := towerBot + t1*towerH
		rA := r0*(1.0-t0) + r1*t0
		rB := r0*(1.0-t1) + r1*t1
		bs.fiberglass.AddCylinder(0, yA, 0, rA, rB, yB-yA, 24, false, false)
		if s < 2 {
			// Section seam flange ring.
			bs.steel.AddCylinder(0, yB-0.04, 0, rB+0.035, rB+0.035, 0.08, 24, true, true)
		}
	}

	// Yaw bearing collar at tower top.
	bs.slate.AddCylinder(0, towerTop, 0, 0.56, 0.56, 0.24, 20, true, true)

	// Fiberglass nacelle housing (slightly overhanging rear for generator & cooling).
	nacY0 := towerTop + 0.18
	nacH := 1.48
	nacW := 1.42
	nacZ0 := -d * 0.44
	nacZ1 := d * 0.24
	bs.fiberglass.AddBox(-nacW*0.5, nacY0, nacZ0, nacW*0.5, nacY0+nacH, nacZ1)
	// Chamfered aerodynamic roof fairing.
	bs.fiberglass.AddTaperedBox(
		nacY0+nacH, nacY0+nacH+0.26,
		-nacW*0.5, nacW*0.5, nacZ0, nacZ1,
		-nacW*0.38, nacW*0.38, nacZ0+0.18, nacZ1-0.12,
	)
	// Side louvers & rear cooling radiator block.
	bs.slate.AddBox(-nacW*0.5-0.04, nacY0+0.32, nacZ0+0.35, -nacW*0.5, nacY0+nacH-0.25, nacZ0+1.15)
	bs.slate.AddBox(nacW*0.5, nacY0+0.32, nacZ0+0.35, nacW*0.5+0.04, nacY0+nacH-0.25, nacZ0+1.15)
	bs.slate.AddBox(-nacW*0.42, nacY0+0.22, nacZ0-0.16, nacW*0.42, nacY0+nacH-0.18, nacZ0)

	// Nacelle roof meteorological sensor mast & twin aviation warning beacons.
	roofY := nacY0 + nacH + 0.26
	bs.steel.AddCylinder(0, roofY, nacZ0+0.45, 0.03, 0.025, 0.72, 8, true, true)
	bs.steel.AddBox(-0.28, roofY+0.64, nacZ0+0.42, 0.28, roofY+0.68, nacZ0+0.48)
	bs.crimson.AddSphere([3]float64{-0.28, roofY + 0.70, nacZ0 + 0.45}, 0.05, 0.05, 0.05, 6, 8)
	bs.steel.AddBox(0.20, roofY+0.68, nacZ0+0.44, 0.36, roofY+0.78, nacZ0+0.46)
	wdfmAddAviationBeacon(bs, -0.34, roofY, nacZ0+0.82, 1.35)
	wdfmAddAviationBeacon(bs, 0.34, roofY, nacZ0+0.82, 1.35)

	// Rotor shaft & conical aerodynamic spinner hub facing +Z.
	hubZ := nacZ1 + 0.52
	bs.slate.AddCylinderBetween([3]float64{0, hubY, nacZ1 - 0.12}, [3]float64{0, hubY, hubZ - 0.10}, 0.34, 0.34, 16, true, true)
	// Conical spinner nose cone pointing along +Z.
	bs.fiberglass.AddCylinderBetween([3]float64{0, hubY, hubZ - 0.36}, [3]float64{0, hubY, hubZ + 0.48}, 0.68, 0.56, 20, true, false)
	bs.fiberglass.AddCylinderBetween([3]float64{0, hubY, hubZ + 0.48}, [3]float64{0, hubY, hubZ + 1.05}, 0.56, 0.18, 20, false, true)
	bs.fiberglass.AddSphere([3]float64{0, hubY, hubZ + 1.04}, 0.18, 0.18, 0.16, 6, 12)
	// Crimson nose stripe band.
	bs.crimson.AddCylinderBetween([3]float64{0, hubY, hubZ + 0.44}, [3]float64{0, hubY, hubZ + 0.58}, 0.58, 0.53, 20, false, false)

	// 3 sculpted pitched airfoil blades with deterministic initial rotor phase.
	rotorPhase := rng.RangeF(-0.18, 0.18)
	var bladeTemplate wdfmBuilderSet
	wdfmAddAirfoilBlade(&bladeTemplate, bladeLen, 0.62, 0.24)
	for i := range 3 {
		ang := rotorPhase + float64(i)*2.0*math.Pi/3.0
		// Blade root flange collar.
		rx := -math.Sin(ang) * 0.48
		ry := math.Cos(ang) * 0.48
		bs.steel.AddCylinderBetween(
			[3]float64{0, hubY, hubZ},
			[3]float64{rx, hubY + ry, hubZ},
			0.27, 0.25, 12, true, true,
		)
		wdfmAppendSet(bs, &bladeTemplate, [3]float64{0, hubY, hubZ}, 0, 0, ang, 1.0)
	}
}

// -----------------------------------------------------------------------------
// Preset 2: transformer-pad — step-up substation transformer on concrete pad
// -----------------------------------------------------------------------------

func wdfmBuildTransformerPad(bs *wdfmBuilderSet, w, d, h float64, rng *wdfmRNG) {
	hw, hd := w*0.5, d*0.5
	padH := 0.28

	// Poured concrete containment pad with raised oil-bund lip.
	bs.concrete.AddBox(-hw, 0, -hd, hw, padH, hd)
	lip := 0.14
	bs.concrete.AddBox(-hw, padH, -hd, hw, padH+0.10, -hd+lip)
	bs.concrete.AddBox(-hw, padH, hd-lip, hw, padH+0.10, hd)
	bs.concrete.AddBox(-hw, padH, -hd+lip, -hw+lip, padH+0.10, hd-lip)
	bs.concrete.AddBox(hw-lip, padH, -hd+lip, hw, padH+0.10, hd-lip)

	// Steel I-beam skids supporting the transformer tank.
	skidY1 := padH + 0.16
	bs.steel.AddBox(-1.15, padH, -0.78, 1.15, skidY1, -0.62)
	bs.steel.AddBox(-1.15, padH, 0.62, 1.15, skidY1, 0.78)

	// Main step-up transformer tank.
	tankW, tankD, tankH := 1.92, 1.32, 1.48
	tankY1 := skidY1 + tankH
	bs.slate.AddBox(-tankW*0.5, skidY1, -tankD*0.5, tankW*0.5, tankY1, tankD*0.5)
	// Bolted top cover flange.
	bs.steel.AddBox(-tankW*0.5-0.06, tankY1, -tankD*0.5-0.06, tankW*0.5+0.06, tankY1+0.08, tankD*0.5+0.06)

	// Cooling radiator fin banks along +X and -X sides.
	finCount := 8
	for _, side := range []float64{-1, 1} {
		fx0 := side * (tankW*0.5 + 0.06)
		fx1 := side * (tankW*0.5 + 0.42)
		if fx0 > fx1 {
			fx0, fx1 = fx1, fx0
		}
		// Upper & lower header manifolds.
		bs.slate.AddBox(min(side*tankW*0.5, fx0), skidY1+0.18, -tankD*0.42, max(side*tankW*0.5, fx1), skidY1+0.28, tankD*0.42)
		bs.slate.AddBox(min(side*tankW*0.5, fx0), tankY1-0.28, -tankD*0.42, max(side*tankW*0.5, fx1), tankY1-0.18, tankD*0.42)
		for i := range finCount {
			fz := -tankD*0.40 + tankD*0.80*float64(i)/float64(finCount-1)
			bs.slate.AddBox(fx0, skidY1+0.16, fz-0.018, fx1, tankY1-0.14, fz+0.018)
		}
	}

	// Cylindrical oil conservator expansion tank mounted above the main tank.
	consY := tankY1 + 0.48
	bs.steel.AddCylinder(-0.55, tankY1+0.08, -0.35, 0.04, 0.04, 0.36, 8, true, true)
	bs.steel.AddCylinder(0.55, tankY1+0.08, -0.35, 0.04, 0.04, 0.36, 8, true, true)
	bs.fiberglass.AddCylinderBetween([3]float64{-0.78, consY, -0.35}, [3]float64{0.78, consY, -0.35}, 0.24, 0.24, 16, true, true)

	// 3 High-Voltage ceramic-ribbed bushings & copper busbar terminals on top.
	bushingTop := min(h-0.06, tankY1+1.06)
	bushingH := bushingTop - (tankY1 + 0.08)
	for i := range 3 {
		bx := -0.56 + float64(i)*0.56
		bz := 0.26
		bs.steel.AddCylinder(bx, tankY1+0.08, bz, 0.10, 0.09, 0.12, 12, true, true)
		// Ribbed insulator sheds.
		bs.fiberglass.AddCylinder(bx, tankY1+0.20, bz, 0.065, 0.052, bushingH-0.22, 12, true, true)
		for r := range 5 {
			ry := tankY1 + 0.26 + (bushingH-0.34)*float64(r)/4.0
			bs.copper.AddCylinder(bx, ry, bz, 0.115, 0.095, 0.036, 12, true, true)
		}
		// Top copper busbar lug & horizontal tie bar.
		bs.copper.AddCylinder(bx, bushingTop-0.10, bz, 0.032, 0.032, 0.12, 8, true, true)
		bs.copper.AddBox(bx-0.03, bushingTop-0.02, bz-0.04, bx+0.03, bushingTop+0.04, bz+0.04)
	}
	// Copper grounding busbar running down to the concrete pad.
	bs.copper.AddBox(tankW*0.5-0.12, padH, tankD*0.5, tankW*0.5-0.04, skidY1+0.70, tankD*0.5+0.04)

	// Front marshalling / telemetry control box with status LED and warning beacon.
	jitterX := rng.RangeF(-0.08, 0.08)
	bs.steel.AddBox(-0.46+jitterX, skidY1+0.35, tankD*0.5, 0.46+jitterX, skidY1+1.15, tankD*0.5+0.32)
	bs.led.AddBox(-0.34+jitterX, skidY1+0.96, tankD*0.5+0.31, -0.24+jitterX, skidY1+1.04, tankD*0.5+0.34)
	bs.crimson.AddBox(0.18+jitterX, skidY1+0.96, tankD*0.5+0.31, 0.34+jitterX, skidY1+1.04, tankD*0.5+0.34)
	wdfmAddAviationBeacon(bs, 0.88, tankY1+0.08, -0.52, 0.95)

	// Hazard yellow corner crash bollards guarding the pad.
	for _, sx := range []float64{-hw + 0.28, hw - 0.28} {
		for _, sz := range []float64{-hd + 0.28, hd - 0.28} {
			bs.yellow.AddCylinder(sx, padH, sz, 0.075, 0.075, 0.88, 12, true, true)
			bs.crimson.AddCylinder(sx, padH+0.68, sz, 0.078, 0.078, 0.12, 12, false, false)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 3: met-mast — anemometer meteorological lattice mast
// -----------------------------------------------------------------------------

func wdfmBuildMetMast(bs *wdfmBuilderSet, w, d, h float64, rng *wdfmRNG) {
	hw, hd := w*0.5, d*0.5
	baseH := 0.36

	// Concrete anchor plinth & 4 corner guy-anchor blocks.
	bs.concrete.AddBox(-0.72, 0, -0.72, 0.72, baseH, 0.72)
	for _, ax := range []float64{-hw + 0.22, hw - 0.22} {
		for _, az := range []float64{-hd + 0.22, hd - 0.22} {
			bs.concrete.AddBox(ax-0.22, 0, az-0.22, ax+0.22, 0.24, az+0.22)
			bs.steel.AddCylinder(ax, 0.24, az, 0.04, 0.04, 0.18, 8, true, true)
		}
	}

	// Triangular lattice mast of galvanized steel rising from baseH to h-0.35.
	mastTop := h - 0.35
	mastR := 0.34
	levels := 12
	var legPts [3][2]float64
	for k := range 3 {
		a := float64(k)*2.0*math.Pi/3.0 + math.Pi/6.0
		legPts[k] = [2]float64{math.Cos(a) * mastR, math.Sin(a) * mastR}
		bs.steel.AddCylinder(legPts[k][0], baseH, legPts[k][1], 0.036, 0.032, mastTop-baseH, 8, true, true)
	}

	// Horizontal rings and zig-zag diagonal bracing, alternating crimson/fiberglass aviation bands near top.
	for lv := range levels {
		y0 := baseH + (mastTop-baseH)*float64(lv)/float64(levels)
		y1 := baseH + (mastTop-baseH)*float64(lv+1)/float64(levels)
		braceDst := &bs.steel
		if lv >= levels-3 {
			if lv%2 == 0 {
				braceDst = &bs.crimson
			} else {
				braceDst = &bs.fiberglass
			}
		}
		for k := range 3 {
			nk := (k + 1) % 3
			p0 := [3]float64{legPts[k][0], y0, legPts[k][1]}
			p1 := [3]float64{legPts[nk][0], y0, legPts[nk][1]}
			q0 := [3]float64{legPts[k][0], y1, legPts[k][1]}
			q1 := [3]float64{legPts[nk][0], y1, legPts[nk][1]}
			braceDst.AddCylinderBetween(p0, p1, 0.018, 0.018, 6, false, false)
			if lv%2 == 0 {
				braceDst.AddCylinderBetween(p0, q1, 0.015, 0.015, 6, false, false)
			} else {
				braceDst.AddCylinderBetween(p1, q0, 0.015, 0.015, 6, false, false)
			}
		}
	}

	// Guy wires from mid & upper mast down to the 4 anchor blocks.
	for _, tieY := range []float64{h * 0.44, h * 0.78} {
		for _, ax := range []float64{-hw + 0.22, hw - 0.22} {
			for _, az := range []float64{-hd + 0.22, hd - 0.22} {
				bs.steel.AddCylinderBetween([3]float64{0, tieY, 0}, [3]float64{ax, 0.38, az}, 0.008, 0.008, 6, false, false)
			}
		}
	}

	// Instrument booms at 3 elevations with 3-cup anemometers and wind vanes.
	boomSpan := min(hw-0.12, 1.25)
	vaneYaw := rng.RangeF(-0.35, 0.35)
	for _, frac := range []float64{0.48, 0.74, 0.94} {
		by := baseH + (mastTop-baseH)*frac
		bs.steel.AddCylinderBetween([3]float64{-boomSpan, by, 0}, [3]float64{boomSpan, by, 0}, 0.022, 0.022, 8, true, true)
		// 3-cup anemometer on +X tip.
		bs.slate.AddCylinder(boomSpan, by, 0, 0.032, 0.028, 0.24, 8, true, true)
		for c := range 3 {
			ca := vaneYaw + float64(c)*2.0*math.Pi/3.0
			cx := boomSpan + math.Cos(ca)*0.16
			cz := math.Sin(ca) * 0.16
			bs.steel.AddCylinderBetween([3]float64{boomSpan, by + 0.22, 0}, [3]float64{cx, by + 0.22, cz}, 0.008, 0.008, 6, false, false)
			bs.crimson.AddSphere([3]float64{cx, by + 0.22, cz}, 0.042, 0.042, 0.042, 6, 8)
		}
		// Directional wind vane on -X tip.
		bs.slate.AddCylinder(-boomSpan, by, 0, 0.026, 0.024, 0.22, 8, true, true)
		bs.yellow.AddRotatedBox([3]float64{-boomSpan, by + 0.22, 0}, [3]float64{0.34, 0.022, 0.022}, 0, vaneYaw, 0)
		bs.crimson.AddRotatedBox([3]float64{-boomSpan - math.Cos(vaneYaw)*0.15, by + 0.25, math.Sin(vaneYaw) * 0.15}, [3]float64{0.10, 0.11, 0.016}, 0, vaneYaw, 0)
	}

	// Base data-logger enclosure & angled solar panel.
	bs.fiberglass.AddBox(-0.30, baseH+0.75, 0.34, 0.30, baseH+1.45, 0.66)
	bs.led.AddBox(0.14, baseH+1.30, 0.65, 0.22, baseH+1.37, 0.68)
	bs.slate.AddRotatedBox([3]float64{0, baseH + 1.88, 0.56}, [3]float64{0.72, 0.04, 0.52}, 0.52, 0, 0)
	bs.steel.AddBox(-0.38, baseH+1.84, 0.32, 0.38, baseH+1.90, 0.42)

	// Top lightning finial & aviation obstruction beacon.
	bs.steel.AddCylinder(0, mastTop, 0, 0.18, 0.18, 0.06, 12, true, true)
	wdfmAddAviationBeacon(bs, 0, mastTop+0.06, 0, 1.15)
}

// -----------------------------------------------------------------------------
// Preset 4: blade-cradle — structural steel blade transport cradle with blade section
// -----------------------------------------------------------------------------

func wdfmBuildBladeCradle(bs *wdfmBuilderSet, w, d, h float64, rng *wdfmRNG) {
	hw, hd := w*0.5, d*0.5

	// Concrete sleeper blocks resting flush on y = 0.
	sleeperH := 0.22
	for _, sx := range []float64{-hw + 0.95, 0, hw - 0.95} {
		bs.concrete.AddBox(sx-0.36, 0, -hd+0.10, sx+0.36, sleeperH, hd-0.10)
	}

	// Longitudinal galvanized steel skid beams & crossbars.
	beamY1 := sleeperH + 0.20
	bs.steel.AddBox(-hw+0.40, sleeperH, -hd+0.26, hw-0.40, beamY1, -hd+0.44)
	bs.steel.AddBox(-hw+0.40, sleeperH, hd-0.44, hw-0.40, beamY1, hd-0.26)
	for _, sx := range []float64{-hw + 0.95, 0, hw - 0.95} {
		bs.steel.AddBox(sx-0.10, sleeperH, -hd+0.26, sx+0.10, beamY1, hd-0.26)
	}

	// Twin A-frame support trestles with hazard yellow padded saddles.
	saddleY := h * 0.54
	trestleXs := []float64{-hw * 0.56, hw * 0.46}
	for _, tx := range trestleXs {
		// Left & right angled legs.
		bs.steel.AddCylinderBetween([3]float64{tx, beamY1, -hd + 0.35}, [3]float64{tx, saddleY, -0.42}, 0.065, 0.065, 8, true, true)
		bs.steel.AddCylinderBetween([3]float64{tx, beamY1, hd - 0.35}, [3]float64{tx, saddleY, 0.42}, 0.065, 0.065, 8, true, true)
		// Horizontal cross-beam & diagonal brace.
		bs.steel.AddBox(tx-0.12, saddleY-0.14, -0.58, tx+0.12, saddleY, 0.58)
		bs.steel.AddCylinderBetween([3]float64{tx, beamY1 + 0.08, -hd + 0.40}, [3]float64{tx, saddleY - 0.10, 0.35}, 0.036, 0.036, 6, false, false)

		// Hazard yellow U-shaped padded saddle cradle.
		bs.yellow.AddBox(tx-0.16, saddleY, -0.56, tx+0.16, saddleY+0.14, 0.56)
		bs.yellow.AddBox(tx-0.16, saddleY+0.14, -0.58, tx+0.16, saddleY+0.54, -0.44)
		bs.yellow.AddBox(tx-0.16, saddleY+0.14, 0.44, tx+0.16, saddleY+0.54, 0.58)

		// Ratchet tie-down strap over blade.
		bs.slate.AddBox(tx-0.06, saddleY+0.54, -0.50, tx+0.06, saddleY+0.88, -0.44)
		bs.slate.AddBox(tx-0.06, saddleY+0.54, 0.44, tx+0.06, saddleY+0.88, 0.50)
		bs.slate.AddBox(tx-0.06, saddleY+0.82, -0.48, tx+0.06, saddleY+0.88, 0.48)
	}

	// Resting sculpted wind turbine blade oriented horizontally along +X.
	var blade wdfmBuilderSet
	bladeSpan := w * 0.96
	wdfmAddAirfoilBlade(&blade, bladeSpan, 0.78, 0.34)
	pitchJitter := rng.RangeF(-0.08, 0.08)
	// Rotate blade from +Y to +X via rz = -pi/2.
	wdfmAppendSet(bs, &blade, [3]float64{-bladeSpan * 0.50, saddleY + 0.48, 0}, pitchJitter, 0, -math.Pi*0.5, 1.0)

	// Root flange shipping cover & steel lifting eyes.
	bs.slate.AddCylinderBetween([3]float64{-bladeSpan*0.50 - 0.08, saddleY + 0.48, 0}, [3]float64{-bladeSpan*0.50 + 0.04, saddleY + 0.48, 0}, 0.38, 0.38, 16, true, true)
	bs.yellow.AddBox(-hw+0.42, beamY1, -hd+0.26, -hw+0.78, beamY1+0.14, -hd+0.44)
	bs.yellow.AddBox(hw-0.78, beamY1, hd-0.44, hw-0.42, beamY1+0.14, hd-0.26)

	// Transport clearance beacon & green lock indicator on front corner.
	wdfmAddAviationBeacon(bs, hw-0.55, beamY1+0.14, hd-0.35, 0.90)
	bs.led.AddBox(-hw+0.55, beamY1+0.02, hd-0.27, -hw+0.67, beamY1+0.10, hd-0.24)
}

// -----------------------------------------------------------------------------
// Preset 5: switchgear-box — medium-voltage SCADA & switchgear control cabinet
// -----------------------------------------------------------------------------

func wdfmBuildSwitchgearBox(bs *wdfmBuilderSet, w, d, h float64, rng *wdfmRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := 0.24

	// Poured concrete plinth.
	bs.concrete.AddBox(-hw, 0, -hd, hw, plinthH, hd)

	// Galvanized steel base frame with cable entry conduits.
	frameH := 0.14
	cabW := w - 0.36
	cabD := d - 0.36
	bs.slate.AddBox(-cabW*0.5, plinthH, -cabD*0.5, cabW*0.5, plinthH+frameH, cabD*0.5)
	for i := range 3 {
		cx := -cabW*0.28 + cabW*0.28*float64(i)
		bs.copper.AddCylinder(cx, plinthH, 0, 0.042, 0.042, frameH+0.06, 10, true, true)
	}

	// Main weatherproof cabinet body.
	cabY0 := plinthH + frameH
	cabY1 := h - 0.26
	bs.fiberglass.AddBox(-cabW*0.5, cabY0, -cabD*0.5, cabW*0.5, cabY1, cabD*0.5)

	// Sloped steel rain hood overhanging front & sides.
	bs.steel.AddTaperedBox(
		cabY1, cabY1+0.12,
		-cabW*0.5-0.08, cabW*0.5+0.08, -cabD*0.5-0.06, cabD*0.5+0.12,
		-cabW*0.5-0.04, cabW*0.5+0.04, -cabD*0.5-0.04, cabD*0.5+0.04,
	)

	// Double cabinet doors on +Z face with vertical seam, handles, louvers, and high-voltage stripe.
	doorZ := cabD * 0.5
	bs.slate.AddBox(-0.015, cabY0+0.08, doorZ, 0.015, cabY1-0.08, doorZ+0.025)
	for _, side := range []float64{-1, 1} {
		dx0 := side * 0.05
		dx1 := side * (cabW*0.5 - 0.08)
		if dx0 > dx1 {
			dx0, dx1 = dx1, dx0
		}
		// Door panel relief.
		bs.steel.AddBox(dx0, cabY0+0.10, doorZ, dx1, cabY1-0.10, doorZ+0.022)
		// Door handle bar.
		hx := side * 0.14
		bs.slate.AddBox(hx-0.025, cabY0+0.78, doorZ+0.022, hx+0.025, cabY0+1.04, doorZ+0.075)
		// Lower cooling louvers.
		for lv := range 4 {
			ly := cabY0 + 0.20 + float64(lv)*0.075
			bs.slate.AddBox(dx0+0.06, ly, doorZ+0.022, dx1-0.06, ly+0.03, doorZ+0.045)
		}
	}

	// Hazard yellow high-voltage warning plaque & crimson danger border.
	bs.yellow.AddBox(-0.28, cabY1-0.52, doorZ+0.024, 0.28, cabY1-0.22, doorZ+0.040)
	bs.crimson.AddBox(-0.24, cabY1-0.40, doorZ+0.040, 0.24, cabY1-0.34, doorZ+0.050)

	// Status LED array (green energized + red fault test) & SCADA antenna mast.
	ledShift := rng.RangeF(-0.04, 0.04)
	bs.led.AddBox(-cabW*0.36+ledShift, cabY1-0.26, doorZ+0.024, -cabW*0.28+ledShift, cabY1-0.18, doorZ+0.055)
	bs.beacon.AddBox(-cabW*0.24+ledShift, cabY1-0.26, doorZ+0.024, -cabW*0.16+ledShift, cabY1-0.18, doorZ+0.055)

	// Side junction conduit & top aviation/status strobe.
	bs.steel.AddBox(cabW*0.5, cabY0+0.42, -0.18, cabW*0.5+0.16, cabY0+0.92, 0.18)
	bs.copper.AddCylinder(cabW*0.5+0.08, plinthH, 0, 0.032, 0.032, 0.45, 8, true, true)
	wdfmAddAviationBeacon(bs, cabW*0.34, cabY1+0.12, 0, 0.85)

	// Protective yellow corner bollards.
	for _, sx := range []float64{-hw + 0.12, hw - 0.12} {
		bs.yellow.AddCylinder(sx, plinthH, hd-0.12, 0.055, 0.055, 0.78, 10, true, true)
	}
}

// -----------------------------------------------------------------------------
// Preset 6: turbine-base — concrete gravity foundation, transition piece & service platform
// -----------------------------------------------------------------------------

func wdfmBuildTurbineBase(bs *wdfmBuilderSet, w, d, h float64, rng *wdfmRNG) {
	rad := min(w, d) * 0.50

	// Wide octagonal poured concrete gravity foundation pad.
	bs.concrete.AddCylinder(0, 0, 0, rad, rad*0.95, 0.62, 8, true, true)
	// Chamfered concrete pedestal collar.
	bs.concrete.AddCylinder(0, 0.62, 0, rad*0.72, rad*0.56, 0.54, 16, true, true)

	// Heavy steel anchor-bolt flange ring with 20 hex bolts.
	flangeY := 1.16
	bs.steel.AddCylinder(0, flangeY, 0, rad*0.48, rad*0.48, 0.16, 24, true, true)
	for i := range 20 {
		a := 2.0 * math.Pi * float64(i) / 20.0
		bs.slate.AddCylinder(math.Cos(a)*rad*0.44, flangeY+0.16, math.Sin(a)*rad*0.44, 0.045, 0.045, 0.09, 6, true, true)
	}

	// Hazard yellow offshore/onshore transition piece cylinder.
	transY0 := flangeY + 0.16
	transH := h - transY0 - 0.24
	bs.yellow.AddCylinder(0, transY0, 0, rad*0.39, rad*0.36, transH, 24, true, true)
	// Top tower-mating flange ring.
	bs.steel.AddCylinder(0, transY0+transH, 0, rad*0.40, rad*0.40, 0.16, 24, true, true)
	bs.crimson.AddCylinder(0, transY0+transH-0.32, 0, rad*0.375, rad*0.370, 0.22, 24, false, false)

	// Circular galvanized steel service walkway platform with safety railings.
	platY := transY0 + 0.55
	platOuter := rad * 0.68
	platInner := rad * 0.39
	segs := 16
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		xm := 0.5 * (math.Cos(a0) + math.Cos(a1)) * (platOuter + platInner) * 0.5
		zm := 0.5 * (math.Sin(a0) + math.Sin(a1)) * (platOuter + platInner) * 0.5
		ang := 0.5 * (a0 + a1)
		segLen := 2.0 * math.Pi * ((platOuter + platInner) * 0.5) / float64(segs)
		bs.steel.AddRotatedBox([3]float64{xm, platY, zm}, [3]float64{platOuter - platInner, 0.09, segLen * 1.04}, 0, -ang, 0)

		// Support strut down to concrete pedestal.
		bs.steel.AddCylinderBetween(
			[3]float64{math.Cos(a0) * (platInner + 0.02), transY0 + 0.05, math.Sin(a0) * (platInner + 0.02)},
			[3]float64{math.Cos(a0) * (platOuter - 0.08), platY - 0.04, math.Sin(a0) * (platOuter - 0.08)},
			0.032, 0.032, 6, false, false,
		)

		// Perimeter railing posts and rails (leave ladder gap at i==0).
		if i != 0 {
			p0 := [3]float64{math.Cos(a0) * (platOuter - 0.05), platY + 0.04, math.Sin(a0) * (platOuter - 0.05)}
			p1 := [3]float64{math.Cos(a1) * (platOuter - 0.05), platY + 0.04, math.Sin(a1) * (platOuter - 0.05)}
			bs.yellow.AddCylinder(p0[0], p0[1], p0[2], 0.024, 0.024, 1.02, 8, true, true)
			bs.yellow.AddCylinderBetween(
				[3]float64{p0[0], p0[1] + 0.98, p0[2]},
				[3]float64{p1[0], p1[1] + 0.98, p1[2]},
				0.020, 0.020, 6, true, true,
			)
			bs.yellow.AddCylinderBetween(
				[3]float64{p0[0], p0[1] + 0.50, p0[2]},
				[3]float64{p1[0], p1[1] + 0.50, p1[2]},
				0.016, 0.016, 6, true, true,
			)
		}
	}

	// Steel access ladder with safety cage rising up to the walkway platform.
	wdfmAddAccessLadder(bs, 0, 0.62, platY+1.02, platOuter, 1.0, 0.46, false)

	// Recessed tower entry door on -Z side of transition piece with status LED & beacon.
	doorOffset := rng.RangeF(-0.04, 0.04)
	bs.slate.AddBox(-0.46+doorOffset, platY+0.06, -rad*0.42, 0.46+doorOffset, platY+1.96, -rad*0.32)
	bs.steel.AddBox(-0.38+doorOffset, platY+0.12, -rad*0.44, 0.38+doorOffset, platY+1.88, -rad*0.36)
	bs.led.AddBox(0.28+doorOffset, platY+1.66, -rad*0.46, 0.36+doorOffset, platY+1.74, -rad*0.42)
	wdfmAddAviationBeacon(bs, 0, transY0+transH+0.16, rad*0.32, 0.95)
}

// -----------------------------------------------------------------------------
// Preset 7: warning-signpost — high-voltage & ice-throw safety warning signpost
// -----------------------------------------------------------------------------

func wdfmBuildWarningSignpost(bs *wdfmBuilderSet, w, d, h float64, rng *wdfmRNG) {
	hw := w * 0.5
	postX := hw * 0.52

	// Concrete footing pad.
	bs.concrete.AddBox(-hw*0.86, 0, -d*0.46, hw*0.86, 0.24, d*0.46)

	// Twin galvanized steel posts with base plates.
	postH := h - 0.34
	for _, px := range []float64{-postX, postX} {
		bs.steel.AddBox(px-0.10, 0.24, -0.10, px+0.10, 0.28, 0.10)
		bs.steel.AddCylinder(px, 0.28, 0, 0.042, 0.042, postH, 10, true, true)
	}

	// Primary hazard yellow warning board with crimson danger header & slate backing.
	boardY0 := h * 0.46
	boardY1 := h * 0.84
	bs.slate.AddBox(-hw*0.88, boardY0, -0.04, hw*0.88, boardY1, 0.04)
	bs.yellow.AddBox(-hw*0.84, boardY0+0.04, 0.04, hw*0.84, boardY1-0.04, 0.068)
	// Crimson top header bar & diagonal hazard chevrons.
	bs.crimson.AddBox(-hw*0.84, boardY1-0.24, 0.068, hw*0.84, boardY1-0.04, 0.086)
	bs.slate.AddRotatedBox([3]float64{0, boardY0 + 0.34, 0.078}, [3]float64{0.34, 0.06, 0.02}, 0, 0, math.Pi*0.33)
	bs.slate.AddRotatedBox([3]float64{0, boardY0 + 0.34, 0.078}, [3]float64{0.34, 0.06, 0.02}, 0, 0, -math.Pi*0.33)

	// Compact solar charger & telemetry junction box mounted below sign.
	boxShift := rng.RangeF(-0.04, 0.04)
	bs.steel.AddBox(-0.24+boxShift, 0.62, -0.10, 0.24+boxShift, 1.02, 0.12)
	bs.led.AddBox(0.12+boxShift, 0.88, 0.11, 0.19+boxShift, 0.95, 0.14)

	// Solar-powered top warning beacon & cross-bar.
	bs.steel.AddBox(-postX-0.06, 0.28+postH-0.06, -0.05, postX+0.06, 0.28+postH, 0.05)
	wdfmAddAviationBeacon(bs, 0, 0.28+postH, 0, 0.95)
}

// -----------------------------------------------------------------------------
// Preset 8: windfarm-bay — complete composed windfarm site pad
// -----------------------------------------------------------------------------

func wdfmBuildWindfarmBay(bs *wdfmBuilderSet, w, d, h float64, rng *wdfmRNG) {
	hw, hd := w*0.5, d*0.5
	padH := 0.18

	// Compacted crushed gravel site pad with poured concrete perimeter curbing.
	bs.gravel.AddBox(-hw, 0, -hd, hw, padH, hd)
	curbW := 0.28
	bs.concrete.AddBox(-hw, padH, -hd, hw, padH+0.12, -hd+curbW)
	bs.concrete.AddBox(-hw, padH, hd-curbW, hw, padH+0.12, hd)
	bs.concrete.AddBox(-hw, padH, -hd+curbW, -hw+curbW, padH+0.12, hd-curbW)
	bs.concrete.AddBox(hw-curbW, padH, -hd+curbW, hw, padH+0.12, hd-curbW)

	// Concrete cable trench connecting turbine foundation to transformer & switchgear.
	bs.concrete.AddBox(-0.45, padH, -2.0, 5.2, padH+0.06, -1.2)
	bs.steel.AddBox(-0.40, padH+0.06, -1.92, 5.15, padH+0.08, -1.28)
	bs.concrete.AddBox(-5.2, padH, -2.0, -0.45, padH+0.06, -1.2)
	bs.steel.AddBox(-5.15, padH+0.06, -1.92, -0.50, padH+0.08, -1.28)

	// 1. Utility 3-blade wind turbine centered slightly rear (-Z).
	var turbine wdfmBuilderSet
	wdfmBuildWindTurbine(&turbine, 14.0, 4.8, h-padH, rng)
	wdfmAppendSet(bs, &turbine, [3]float64{0, padH, -2.4}, 0, 0, 0, 1.0)

	// 2. Step-up substation transformer pad on the +X, +Z quadrant.
	var xfmr wdfmBuilderSet
	wdfmBuildTransformerPad(&xfmr, 4.2, 3.4, 3.1, rng)
	wdfmAppendSet(bs, &xfmr, [3]float64{5.2, padH, 3.6}, 0, -math.Pi*0.12, 0, 1.0)

	// 3. Medium-voltage switchgear & SCADA control cabinet on the -X, +Z quadrant.
	var swgear wdfmBuilderSet
	wdfmBuildSwitchgearBox(&swgear, 2.4, 1.4, 2.3, rng)
	wdfmAppendSet(bs, &swgear, [3]float64{-5.2, padH, 3.2}, 0, math.Pi*0.18, 0, 1.0)

	// 4. Anemometer meteorological mast on the -X, -Z flank.
	var mast wdfmBuilderSet
	wdfmBuildMetMast(&mast, 2.6, 2.6, 12.5, rng)
	wdfmAppendSet(bs, &mast, [3]float64{-6.2, padH, -5.2}, 0, 0, 0, 1.0)

	// 5. High-voltage & ice-throw warning signpost at the +Z entrance corner.
	var sign wdfmBuilderSet
	wdfmBuildWarningSignpost(&sign, 1.5, 0.7, 2.5, rng)
	wdfmAppendSet(bs, &sign, [3]float64{-2.2, padH, hd - 1.35}, 0, 0, 0, 1.0)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with windfarm atmospheric lighting
// -----------------------------------------------------------------------------

// BuildWindfarmSceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated windfarm prop GLB asset under style-matched atmospheric lighting.
func BuildWindfarmSceneDoc(glbRelPath string, report WindfarmReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(3.6, radius*2.45)

	az := 0.54
	el := 0.22
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.4, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := wdfmLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := wdfmResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = wdfmResolveStyle(DefaultWindfarmStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(250.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.04)
	fogMaxOp := float32(0.26)

	modelID := "windfarm_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    wdfmRoundF32(camX),
			Y:    wdfmRoundF32(camY),
			PosZ: wdfmRoundF32(camZ),
			RotX: wdfmRoundF32(camPitch),
			RotY: wdfmRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "windfarm_key",
			Name: "Windfarm Key Light",
			X:    wdfmRoundF32(cx - dist*0.56),
			Y:    wdfmRoundF32(cy + dist*1.15),
			PosZ: wdfmRoundF32(cz + dist*0.62),
			RotX: -0.64,
			RotY: -0.52,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "windfarm_fill",
			Name: "Windfarm Fill Light",
			X:    wdfmRoundF32(cx + spanX*0.72),
			Y:    wdfmRoundF32(max(2.2, spanY*0.84)),
			PosZ: wdfmRoundF32(cz - spanZ*0.52),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     wdfmRoundF32(max(20.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Windfarm " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Windfarm - " + report.Type,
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
				HeightFalloff: 0.08,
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

// BuildWindfarmSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated windfarm asset.
func BuildWindfarmSceneYAML(glbRelPath string, report WindfarmReport) ([]byte, error) {
	doc := BuildWindfarmSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate windfarm scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode windfarm scene: %w", err)
	}
	return raw, nil
}

func wdfmLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(wdfmClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func wdfmRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
