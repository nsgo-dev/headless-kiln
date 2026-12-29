package scenetemple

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

// Supported procedural solar farm and battery-storage microgrid prop presets for BuildSolarfarm.
const (
	SolarfarmTypeSolarTracker    = "solar-tracker"
	SolarfarmTypeBatteryBank     = "battery-bank"
	SolarfarmTypeInverterSkid    = "inverter-skid"
	SolarfarmTypeHeliostatMirror = "heliostat-mirror"
	SolarfarmTypeCombinerBox     = "combiner-box"
	SolarfarmTypeSolarCarport    = "solar-carport"
	SolarfarmTypePyranometerPost = "pyranometer-post"
	SolarfarmTypeSolarfarmBay    = "solarfarm-bay"
)

// Supported material and lighting styles for BuildSolarfarm.
const (
	SolarfarmStyleDesertUtility  = "desert-utility"
	SolarfarmStyleAlpineBifacial = "alpine-bifacial"
	SolarfarmStyleCyberGrid      = "cyber-grid"
	SolarfarmStyleOrbitalGold    = "orbital-gold"
)

// Defaults for procedural solar farm prop generation.
const (
	DefaultSolarfarmType  = SolarfarmTypeSolarTracker
	DefaultSolarfarmStyle = SolarfarmStyleDesertUtility
	DefaultSolarfarmSeed  = int64(1)
)

// SolarfarmTypes returns all 8 supported solar farm prop presets in canonical order.
func SolarfarmTypes() []string {
	return []string{
		SolarfarmTypeSolarTracker,
		SolarfarmTypeBatteryBank,
		SolarfarmTypeInverterSkid,
		SolarfarmTypeHeliostatMirror,
		SolarfarmTypeCombinerBox,
		SolarfarmTypeSolarCarport,
		SolarfarmTypePyranometerPost,
		SolarfarmTypeSolarfarmBay,
	}
}

// SolarfarmStyles returns all 4 supported solar farm material and lighting styles in canonical order.
func SolarfarmStyles() []string {
	return []string{
		SolarfarmStyleDesertUtility,
		SolarfarmStyleAlpineBifacial,
		SolarfarmStyleCyberGrid,
		SolarfarmStyleOrbitalGold,
	}
}

// SolarfarmOptions configures procedural photovoltaic solar-array and battery-storage
// microgrid prop generation. Generated assets rest flush on y = 0 with deterministic
// geometry, clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type SolarfarmOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// SolarfarmReport summarizes a generated procedural solar farm prop asset.
type SolarfarmReport struct {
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

type slrfDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func slrfDefaultDims(preset string) (slrfDefaults, bool) {
	switch preset {
	case SolarfarmTypeSolarTracker:
		return slrfDefaults{Width: 5.60, Depth: 2.60, Height: 2.45}, true
	case SolarfarmTypeBatteryBank:
		return slrfDefaults{Width: 6.20, Depth: 2.55, Height: 2.95}, true
	case SolarfarmTypeInverterSkid:
		return slrfDefaults{Width: 4.40, Depth: 2.40, Height: 2.50}, true
	case SolarfarmTypeHeliostatMirror:
		return slrfDefaults{Width: 4.80, Depth: 3.20, Height: 4.60}, true
	case SolarfarmTypeCombinerBox:
		return slrfDefaults{Width: 1.20, Depth: 0.90, Height: 1.85}, true
	case SolarfarmTypeSolarCarport:
		return slrfDefaults{Width: 6.40, Depth: 5.60, Height: 3.40}, true
	case SolarfarmTypePyranometerPost:
		return slrfDefaults{Width: 1.30, Depth: 1.30, Height: 3.60}, true
	case SolarfarmTypeSolarfarmBay:
		return slrfDefaults{Width: 12.60, Depth: 11.40, Height: 3.80}, true
	default:
		return slrfDefaults{}, false
	}
}

type slrfStyleSpec struct {
	pvRGB         [3]float32
	pvRough       float32
	pvMetal       float32
	aluminumRGB   [3]float32
	aluminumRough float32
	steelRGB      [3]float32
	steelRough    float32
	concreteRGB   [3]float32
	concreteRough float32
	enclosureRGB  [3]float32
	darkRGB       [3]float32
	conduitRGB    [3]float32
	stainlessRGB  [3]float32
	glassRGB      [3]float32
	statusRGB     [3]float32
	beaconRGB     [3]float32
	statusGain    float32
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

func slrfResolveStyle(name string) (string, slrfStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultSolarfarmStyle
	}
	switch s {
	case SolarfarmStyleDesertUtility:
		return s, slrfStyleSpec{
			pvRGB:         [3]float32{0.07, 0.12, 0.28},
			pvRough:       0.14,
			pvMetal:       0.38,
			aluminumRGB:   [3]float32{0.78, 0.80, 0.82},
			aluminumRough: 0.26,
			steelRGB:      [3]float32{0.58, 0.60, 0.62},
			steelRough:    0.40,
			concreteRGB:   [3]float32{0.72, 0.69, 0.63},
			concreteRough: 0.88,
			enclosureRGB:  [3]float32{0.88, 0.89, 0.88},
			darkRGB:       [3]float32{0.16, 0.17, 0.19},
			conduitRGB:    [3]float32{0.94, 0.36, 0.06},
			stainlessRGB:  [3]float32{0.84, 0.85, 0.87},
			glassRGB:      [3]float32{0.78, 0.90, 0.96},
			statusRGB:     [3]float32{0.12, 0.92, 0.68},
			beaconRGB:     [3]float32{0.98, 0.16, 0.12},
			statusGain:    2.6,
			beaconGain:    2.8,
			skyZenith:     "#1e5896",
			skyHorizon:    "#d8c6a8",
			skyGround:     "#6b5a45",
			fogColor:      "#cbb89c",
			keyHex:        "#fff4de",
			fillHex:       "#8ec2eb",
			ambientHex:    "#9a8e7a",
			keyIntensity:  2.9,
			fillIntensity: 1.3,
			ambientInt:    0.58,
			iblInt:        0.95,
			fogDensity:    0.006,
		}, nil
	case SolarfarmStyleAlpineBifacial:
		return s, slrfStyleSpec{
			pvRGB:         [3]float32{0.08, 0.16, 0.34},
			pvRough:       0.12,
			pvMetal:       0.42,
			aluminumRGB:   [3]float32{0.82, 0.85, 0.88},
			aluminumRough: 0.24,
			steelRGB:      [3]float32{0.46, 0.50, 0.55},
			steelRough:    0.36,
			concreteRGB:   [3]float32{0.62, 0.64, 0.67},
			concreteRough: 0.84,
			enclosureRGB:  [3]float32{0.84, 0.88, 0.92},
			darkRGB:       [3]float32{0.14, 0.16, 0.20},
			conduitRGB:    [3]float32{0.96, 0.42, 0.10},
			stainlessRGB:  [3]float32{0.86, 0.89, 0.92},
			glassRGB:      [3]float32{0.80, 0.92, 0.98},
			statusRGB:     [3]float32{0.16, 0.88, 0.98},
			beaconRGB:     [3]float32{1.00, 0.20, 0.14},
			statusGain:    2.7,
			beaconGain:    2.9,
			skyZenith:     "#154682",
			skyHorizon:    "#b4d2eb",
			skyGround:     "#5e6872",
			fogColor:      "#a4c0d8",
			keyHex:        "#f5f9ff",
			fillHex:       "#7eb6ee",
			ambientHex:    "#7a8da0",
			keyIntensity:  2.7,
			fillIntensity: 1.5,
			ambientInt:    0.60,
			iblInt:        0.96,
			fogDensity:    0.005,
		}, nil
	case SolarfarmStyleCyberGrid:
		return s, slrfStyleSpec{
			pvRGB:         [3]float32{0.04, 0.08, 0.22},
			pvRough:       0.10,
			pvMetal:       0.48,
			aluminumRGB:   [3]float32{0.34, 0.38, 0.44},
			aluminumRough: 0.28,
			steelRGB:      [3]float32{0.20, 0.22, 0.26},
			steelRough:    0.42,
			concreteRGB:   [3]float32{0.32, 0.34, 0.38},
			concreteRough: 0.88,
			enclosureRGB:  [3]float32{0.24, 0.28, 0.34},
			darkRGB:       [3]float32{0.09, 0.10, 0.12},
			conduitRGB:    [3]float32{1.00, 0.44, 0.04},
			stainlessRGB:  [3]float32{0.68, 0.72, 0.76},
			glassRGB:      [3]float32{0.58, 0.86, 0.96},
			statusRGB:     [3]float32{0.08, 0.98, 0.88},
			beaconRGB:     [3]float32{1.00, 0.12, 0.20},
			statusGain:    3.4,
			beaconGain:    3.2,
			skyZenith:     "#0a1020",
			skyHorizon:    "#1e304a",
			skyGround:     "#10141c",
			fogColor:      "#162234",
			keyHex:        "#bdd6ff",
			fillHex:       "#26d8c4",
			ambientHex:    "#38485c",
			keyIntensity:  2.1,
			fillIntensity: 1.8,
			ambientInt:    0.46,
			iblInt:        0.74,
			fogDensity:    0.012,
		}, nil
	case SolarfarmStyleOrbitalGold:
		return s, slrfStyleSpec{
			pvRGB:         [3]float32{0.10, 0.09, 0.28},
			pvRough:       0.11,
			pvMetal:       0.46,
			aluminumRGB:   [3]float32{0.86, 0.70, 0.30},
			aluminumRough: 0.22,
			steelRGB:      [3]float32{0.70, 0.68, 0.62},
			steelRough:    0.34,
			concreteRGB:   [3]float32{0.56, 0.55, 0.54},
			concreteRough: 0.90,
			enclosureRGB:  [3]float32{0.92, 0.90, 0.86},
			darkRGB:       [3]float32{0.15, 0.14, 0.16},
			conduitRGB:    [3]float32{0.88, 0.46, 0.14},
			stainlessRGB:  [3]float32{0.90, 0.86, 0.78},
			glassRGB:      [3]float32{0.92, 0.88, 0.74},
			statusRGB:     [3]float32{0.18, 0.96, 0.54},
			beaconRGB:     [3]float32{1.00, 0.24, 0.10},
			statusGain:    2.8,
			beaconGain:    3.0,
			skyZenith:     "#12182e",
			skyHorizon:    "#b88a54",
			skyGround:     "#3a3632",
			fogColor:      "#7a6652",
			keyHex:        "#ffe0a6",
			fillHex:       "#7ea2cc",
			ambientHex:    "#706458",
			keyIntensity:  2.8,
			fillIntensity: 1.4,
			ambientInt:    0.50,
			iblInt:        0.88,
			fogDensity:    0.008,
		}, nil
	default:
		return "", slrfStyleSpec{}, fmt.Errorf("scene: unsupported solarfarm style %q (want one of: %s)", name, strings.Join(SolarfarmStyles(), ", "))
	}
}

type slrfResolvedOpts struct {
	preset  string
	style   string
	palette slrfStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims slrfDefaults
	seed    int64
}

func slrfIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func slrfResolveOptions(opts SolarfarmOptions) (slrfResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultSolarfarmType
	}
	defs, ok := slrfDefaultDims(preset)
	if !ok {
		return slrfResolvedOpts{}, fmt.Errorf("scene: unsupported solarfarm type %q (want one of: %s)", opts.Type, strings.Join(SolarfarmTypes(), ", "))
	}

	styleName, pal, err := slrfResolveStyle(opts.Style)
	if err != nil {
		return slrfResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !slrfIsPosFinite(w) {
		return slrfResolvedOpts{}, fmt.Errorf("scene: solarfarm width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !slrfIsPosFinite(d) {
		return slrfResolvedOpts{}, fmt.Errorf("scene: solarfarm depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !slrfIsPosFinite(h) {
		return slrfResolvedOpts{}, fmt.Errorf("scene: solarfarm height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultSolarfarmSeed
	}

	return slrfResolvedOpts{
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

// slrfRNG is a deterministic xorshift64* PRNG for solar farm prop generation.
type slrfRNG struct {
	state uint64
}

func slrfNewRNG(seed int64) *slrfRNG {
	s := uint64(seed) ^ 0x534c524647454e31
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &slrfRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *slrfRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *slrfRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *slrfRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// slrfMeshBuilder accumulates geometry for one PBR material slot.
type slrfMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type slrfBuilderSet struct {
	pv        slrfMeshBuilder
	aluminum  slrfMeshBuilder
	steel     slrfMeshBuilder
	concrete  slrfMeshBuilder
	enclosure slrfMeshBuilder
	dark      slrfMeshBuilder
	conduit   slrfMeshBuilder
	stainless slrfMeshBuilder
	glass     slrfMeshBuilder
	status    slrfMeshBuilder
	beacon    slrfMeshBuilder
}

func (bs *slrfBuilderSet) AllBuilders() []*slrfMeshBuilder {
	return []*slrfMeshBuilder{
		&bs.pv,
		&bs.aluminum,
		&bs.steel,
		&bs.concrete,
		&bs.enclosure,
		&bs.dark,
		&bs.conduit,
		&bs.stainless,
		&bs.glass,
		&bs.status,
		&bs.beacon,
	}
}

func slrfClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func slrfVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func slrfVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func slrfVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func slrfVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func slrfVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func slrfVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func slrfVecNorm(a [3]float64) [3]float64 {
	l := slrfVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func slrfToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func slrfRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func (b *slrfMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64, uScale, vScale float64) {
	nn := slrfVecNorm(n)
	base := uint32(len(b.Pos))
	nv := slrfToVec3(nn)
	b.Pos = append(b.Pos, slrfToVec3(p0), slrfToVec3(p1), slrfToVec3(p2), slrfToVec3(p3))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uScale), Y: 0},
		math3d.Vec2{X: float32(uScale), Y: float32(vScale)},
		math3d.Vec2{X: 0, Y: float32(vScale)},
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *slrfMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *slrfMeshBuilder) AddRotatedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	xf := func(p [3]float64) [3]float64 {
		return slrfVecAdd(center, slrfRotEuler(p, rx, ry, rz))
	}
	xn := func(n [3]float64) [3]float64 {
		return slrfVecNorm(slrfRotEuler(n, rx, ry, rz))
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

func (b *slrfMeshBuilder) AddTaperedBox(y0, y1, x0b, x1b, z0b, z1b, x0t, x1t, z0t, z1t float64) {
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
		return slrfVecNorm(slrfVecCross(slrfVecSub(c, a), slrfVecSub(d, a)))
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

func (b *slrfMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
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
		n0 := slrfVecNorm([3]float64{c0, slope, s0})
		n1 := slrfVecNorm([3]float64{c1, slope, s1})
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		base := uint32(len(b.Pos))
		b.Pos = append(b.Pos, slrfToVec3(p00), slrfToVec3(p10), slrfToVec3(p11), slrfToVec3(p01))
		b.Nrm = append(b.Nrm, slrfToVec3(n0), slrfToVec3(n1), slrfToVec3(n1), slrfToVec3(n0))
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

func (b *slrfMeshBuilder) AddCylinderBetween(a, c [3]float64, rA, rC float64, segs int, capA, capC bool) {
	dir := slrfVecSub(c, a)
	length := slrfVecLen(dir)
	if length < 1e-6 || (rA < 1e-6 && rC < 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	axis := slrfVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(slrfVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	u := slrfVecNorm(slrfVecCross(axis, ref))
	v := slrfVecNorm(slrfVecCross(axis, u))
	slope := (rA - rC) / length

	ptAt := func(origin [3]float64, rad, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return slrfVecAdd(origin, slrfVecAdd(slrfVecScale(u, rad*ca), slrfVecScale(v, rad*sa)))
	}
	nrmAt := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := slrfVecAdd(slrfVecScale(u, ca), slrfVecScale(v, sa))
		return slrfVecNorm(slrfVecAdd(radial, slrfVecScale(axis, slope)))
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
		b.Pos = append(b.Pos, slrfToVec3(p00), slrfToVec3(p10), slrfToVec3(p11), slrfToVec3(p01))
		b.Nrm = append(b.Nrm, slrfToVec3(n0), slrfToVec3(n1), slrfToVec3(n1), slrfToVec3(n0))
		b.Uv = append(b.Uv,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: float32(length)},
			math3d.Vec2{X: u0, Y: float32(length)},
		)
		b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
	}

	if capA && rA > 1e-6 {
		nNeg := slrfVecScale(axis, -1)
		centerIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, slrfToVec3(a))
		b.Nrm = append(b.Nrm, slrfToVec3(nNeg))
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			b.Pos = append(b.Pos, slrfToVec3(ptAt(a, rA, ang)))
			b.Nrm = append(b.Nrm, slrfToVec3(nNeg))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(next), ringStart+uint32(i))
		}
	}
	if capC && rC > 1e-6 {
		centerIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, slrfToVec3(c))
		b.Nrm = append(b.Nrm, slrfToVec3(axis))
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			b.Pos = append(b.Pos, slrfToVec3(ptAt(c, rC, ang)))
			b.Nrm = append(b.Nrm, slrfToVec3(axis))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(i), ringStart+uint32(next))
		}
	}
}

func (b *slrfMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, rings, segs int) {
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
			n := slrfVecNorm([3]float64{nx / max(rx, 1e-6), ny / max(ry, 1e-6), nz / max(rz, 1e-6)})
			b.Pos = append(b.Pos, slrfToVec3(p))
			b.Nrm = append(b.Nrm, slrfToVec3(n))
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

func (b *slrfMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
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
			n := slrfVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = slrfToVec3(n)
		}
	}
}

func (b *slrfMeshBuilder) InternalAppendFrom(src *slrfMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := slrfVecAdd(offset, slrfRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := slrfVecNorm(slrfRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, slrfToVec3(pr))
		b.Nrm = append(b.Nrm, slrfToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func slrfAppendSet(dst, src *slrfBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func slrfSetBoundsY(bs *slrfBuilderSet) (float64, float64) {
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

// slrfAddBeacon adds an industrial warning strobe dome with dark cage and status ring.
func slrfAddBeacon(bs *slrfBuilderSet, cx, y0, cz, scale float64) {
	r := 0.072 * scale
	h := 0.13 * scale
	bs.dark.AddCylinder(cx, y0, cz, r*1.24, r*1.08, 0.036*scale, 12, true, true)
	bs.status.AddCylinder(cx, y0+0.036*scale, cz, r*1.02, r*1.02, 0.018*scale, 12, true, true)
	bs.beacon.AddCylinder(cx, y0+0.054*scale, cz, r*0.82, r*0.74, h, 12, true, true)
	bs.beacon.AddSphere([3]float64{cx, y0 + 0.054*scale + h, cz}, r*0.74, r*0.60, r*0.74, 6, 12)
	for i := range 4 {
		a := float64(i)*math.Pi*0.5 + math.Pi*0.25
		bx := cx + math.Cos(a)*r*0.95
		bz := cz + math.Sin(a)*r*0.95
		bs.stainless.AddCylinder(bx, y0+0.03*scale, bz, 0.008*scale, 0.008*scale, h+0.04*scale, 6, true, true)
	}
}

// slrfAddPVPanel builds a framed monocrystalline photovoltaic panel centered at local (0,0,0)
// lying flat in XZ with thickness along Y, then appends it tilted by rx around center.
func slrfAddPVPanel(bs *slrfBuilderSet, center [3]float64, panelW, panelD, thickness, tiltX float64, cols, rows int) {
	var local slrfBuilderSet
	hw := panelW * 0.5
	hd := panelD * 0.5
	ht := thickness * 0.5
	rim := 0.036

	// Anodized aluminum outer perimeter frame.
	local.aluminum.AddBox(-hw, -ht, -hd, hw, ht, -hd+rim)
	local.aluminum.AddBox(-hw, -ht, hd-rim, hw, ht, hd)
	local.aluminum.AddBox(-hw, -ht, -hd+rim, -hw+rim, ht, hd-rim)
	local.aluminum.AddBox(hw-rim, -ht, -hd+rim, hw, ht, hd-rim)

	// Rear backsheet and junction box.
	local.enclosure.AddBox(-hw+rim, -ht, -hd+rim, hw-rim, -ht+0.008, hd-rim)
	local.dark.AddBox(-0.09, -ht-0.035, -0.07, 0.09, -ht, 0.07)

	// Monocrystalline photovoltaic silicon surface recessed slightly inside the frame.
	local.pv.AddBox(-hw+rim, -ht+0.008, -hd+rim, hw-rim, ht-0.005, hd-rim)

	// Fine silver aluminum busbar grid lines dividing the panel into cell strings.
	barW := 0.010
	barH := 0.004
	if cols < 2 {
		cols = 2
	}
	if rows < 2 {
		rows = 2
	}
	innerW := panelW - 2*rim
	innerD := panelD - 2*rim
	for c := 1; c < cols; c++ {
		x := -hw + rim + innerW*float64(c)/float64(cols)
		local.aluminum.AddBox(x-barW*0.5, ht-0.005, -hd+rim, x+barW*0.5, ht-0.005+barH, hd-rim)
	}
	for r := 1; r < rows; r++ {
		z := -hd + rim + innerD*float64(r)/float64(rows)
		local.aluminum.AddBox(-hw+rim, ht-0.005, z-barW*0.5, hw-rim, ht-0.005+barH, z+barW*0.5)
	}

	// Corner stainless mounting clips.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (hw - rim*0.5)
			cz := sz * (hd - rim*0.5)
			local.stainless.AddBox(cx-0.024, -ht-0.006, cz-0.024, cx+0.024, ht+0.006, cz+0.024)
		}
	}

	slrfAppendSet(bs, &local, center, tiltX, 0, 0, 1.0)
}

// BuildSolarfarm generates a deterministic procedural photovoltaic solar-array and
// battery-storage microgrid prop asset aligned flush to y = 0 with clean UVs, outward
// unit normals, tangents, and multi-material PBR slots.
func BuildSolarfarm(opts SolarfarmOptions) (*scenemodel.Built, SolarfarmReport, error) {
	norm, err := slrfResolveOptions(opts)
	if err != nil {
		return nil, SolarfarmReport{}, err
	}

	rng := slrfNewRNG(norm.seed)
	var bs slrfBuilderSet

	switch norm.preset {
	case SolarfarmTypeSolarTracker:
		slrfBuildSolarTracker(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SolarfarmTypeBatteryBank:
		slrfBuildBatteryBank(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SolarfarmTypeInverterSkid:
		slrfBuildInverterSkid(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SolarfarmTypeHeliostatMirror:
		slrfBuildHeliostatMirror(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SolarfarmTypeCombinerBox:
		slrfBuildCombinerBox(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SolarfarmTypeSolarCarport:
		slrfBuildSolarCarport(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SolarfarmTypePyranometerPost:
		slrfBuildPyranometerPost(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SolarfarmTypeSolarfarmBay:
		slrfBuildSolarfarmBay(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := slrfSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type slrfSlot struct {
		name         string
		builder      *slrfMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []slrfSlot{
		{
			name:      "pv_monocrystalline",
			builder:   &bs.pv,
			color:     math3d.Vec4{X: pal.pvRGB[0], Y: pal.pvRGB[1], Z: pal.pvRGB[2], W: 1.0},
			roughness: pal.pvRough,
			metallic:  pal.pvMetal,
		},
		{
			name:      "anodized_aluminum",
			builder:   &bs.aluminum,
			color:     math3d.Vec4{X: pal.aluminumRGB[0], Y: pal.aluminumRGB[1], Z: pal.aluminumRGB[2], W: 1.0},
			roughness: pal.aluminumRough,
			metallic:  0.88,
		},
		{
			name:      "galvanized_steel",
			builder:   &bs.steel,
			color:     math3d.Vec4{X: pal.steelRGB[0], Y: pal.steelRGB[1], Z: pal.steelRGB[2], W: 1.0},
			roughness: pal.steelRough,
			metallic:  0.78,
		},
		{
			name:      "concrete_plinth",
			builder:   &bs.concrete,
			color:     math3d.Vec4{X: pal.concreteRGB[0], Y: pal.concreteRGB[1], Z: pal.concreteRGB[2], W: 1.0},
			roughness: pal.concreteRough,
			metallic:  0.02,
		},
		{
			name:      "battery_enclosure",
			builder:   &bs.enclosure,
			color:     math3d.Vec4{X: pal.enclosureRGB[0], Y: pal.enclosureRGB[1], Z: pal.enclosureRGB[2], W: 1.0},
			roughness: 0.42,
			metallic:  0.22,
		},
		{
			name:      "dark_structural",
			builder:   &bs.dark,
			color:     math3d.Vec4{X: pal.darkRGB[0], Y: pal.darkRGB[1], Z: pal.darkRGB[2], W: 1.0},
			roughness: 0.54,
			metallic:  0.48,
		},
		{
			name:      "hv_orange_conduit",
			builder:   &bs.conduit,
			color:     math3d.Vec4{X: pal.conduitRGB[0], Y: pal.conduitRGB[1], Z: pal.conduitRGB[2], W: 1.0},
			roughness: 0.34,
			metallic:  0.14,
		},
		{
			name:      "brushed_stainless",
			builder:   &bs.stainless,
			color:     math3d.Vec4{X: pal.stainlessRGB[0], Y: pal.stainlessRGB[1], Z: pal.stainlessRGB[2], W: 1.0},
			roughness: 0.22,
			metallic:  0.92,
		},
		{
			name:         "sensor_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.44},
			roughness:    0.12,
			metallic:     0.05,
			transmission: 0.70,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "status_display",
			builder:   &bs.status,
			color:     math3d.Vec4{X: pal.statusRGB[0], Y: pal.statusRGB[1], Z: pal.statusRGB[2], W: 1.0},
			roughness: 0.16,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.statusRGB[0] * pal.statusGain,
				Y: pal.statusRGB[1] * pal.statusGain,
				Z: pal.statusRGB[2] * pal.statusGain,
			},
		},
		{
			name:      "warning_beacon",
			builder:   &bs.beacon,
			color:     math3d.Vec4{X: pal.beaconRGB[0], Y: pal.beaconRGB[1], Z: pal.beaconRGB[2], W: 1.0},
			roughness: 0.14,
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
			return nil, SolarfarmReport{}, fmt.Errorf("scene: solarfarm %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, SolarfarmReport{}, fmt.Errorf("scene: solarfarm %q produced no geometry", norm.preset)
	}

	nodeName := "solarfarm_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, SolarfarmReport{}, err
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

	report := SolarfarmReport{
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
// Preset 1: solar-tracker (single-axis motorized PV tracker rack)
// -----------------------------------------------------------------------------

func slrfBuildSolarTracker(bs *slrfBuilderSet, w, d, h float64, rng *slrfRNG) {
	hw := w * 0.5
	tilt := rng.RangeF(0.38, 0.54) // ~22-31 degrees sun tracking tilt
	pivotY := h * 0.62

	// Three concrete foundation piers and galvanized H-pile stanchions along X.
	postXs := []float64{-hw * 0.72, 0.0, hw * 0.72}
	for idx, px := range postXs {
		// Chamfered concrete pier footing.
		bs.concrete.AddTaperedBox(0, 0.24, px-0.22, px+0.22, -0.22, 0.22, px-0.18, px+0.18, -0.18, 0.18)
		// Base plate & stainless anchor bolts.
		bs.steel.AddBox(px-0.15, 0.24, -0.15, px+0.15, 0.27, 0.15)
		for _, bx := range []float64{-0.11, 0.11} {
			for _, bz := range []float64{-0.11, 0.11} {
				bs.stainless.AddCylinder(px+bx, 0.27, bz, 0.014, 0.014, 0.032, 6, true, true)
			}
		}
		// Galvanized H-beam stanchion post.
		bs.steel.AddBox(px-0.06, 0.27, -0.02, px+0.06, pivotY-0.08, 0.02)
		bs.steel.AddBox(px-0.06, 0.27, -0.07, px-0.04, pivotY-0.08, 0.07)
		bs.steel.AddBox(px+0.04, 0.27, -0.07, px+0.06, pivotY-0.08, 0.07)

		// Bearing saddle at top of outer posts; motorized slew-drive gearbox on center post.
		if idx == 1 {
			bs.dark.AddBox(px-0.14, pivotY-0.14, -0.13, px+0.14, pivotY+0.12, 0.13)
			bs.steel.AddCylinderBetween([3]float64{px - 0.24, pivotY - 0.04, 0.09}, [3]float64{px - 0.10, pivotY - 0.04, 0.09}, 0.055, 0.055, 10, true, true)
			// Tracker controller box & status indicator on center pier.
			bs.enclosure.AddBox(px-0.15, 0.58, 0.07, px+0.15, 1.02, 0.21)
			bs.status.AddBox(px-0.08, 0.84, 0.208, px+0.04, 0.92, 0.222)
			bs.beacon.AddBox(px+0.06, 0.86, 0.208, px+0.10, 0.90, 0.222)
			// High-voltage orange conduit dropping from controller to footing.
			bs.conduit.AddCylinder(px+0.09, 0.24, 0.14, 0.022, 0.022, 0.36, 8, true, true)
			bs.conduit.AddCylinder(px-0.09, 0.24, 0.14, 0.018, 0.018, 0.36, 8, true, true)
		} else {
			bs.dark.AddBox(px-0.09, pivotY-0.10, -0.10, px+0.09, pivotY+0.09, 0.10)
			// Diagonal wind-brace struts on outer posts.
			bs.steel.AddCylinderBetween([3]float64{px, 0.55, 0.0}, [3]float64{px * 0.78, pivotY - 0.12, 0.0}, 0.024, 0.024, 8, true, true)
		}
	}

	// Horizontal galvanized torque tube running full span along X.
	bs.steel.AddCylinderBetween([3]float64{-hw + 0.14, pivotY, 0.0}, [3]float64{hw - 0.14, pivotY, 0.0}, 0.062, 0.062, 12, true, true)

	// Tilted purlin rails and 4 monocrystalline PV modules across the width.
	nPanels := 4
	gap := 0.05
	panelW := (w - 0.16 - gap*float64(nPanels-1)) / float64(nPanels)
	panelD := d * 0.92
	panelT := 0.055

	// Purlin cross-bars perpendicular to the torque tube, tilted with the array.
	var rails slrfBuilderSet
	for _, pz := range []float64{-panelD * 0.34, panelD * 0.34} {
		rails.steel.AddBox(-hw+0.12, 0.065, pz-0.026, hw-0.12, 0.115, pz+0.026)
	}
	for i := range nPanels {
		px := -hw + 0.08 + panelW*0.5 + float64(i)*(panelW+gap)
		rails.steel.AddBox(px-0.024, 0.04, -panelD*0.42, px+0.024, 0.085, panelD*0.42)
	}
	slrfAppendSet(bs, &rails, [3]float64{0, pivotY, 0}, tilt, 0, 0, 1.0)

	// Offset PV panels slightly above the tilted rails along the rotated +Y normal.
	panelOff := slrfRotEuler([3]float64{0, 0.145, 0}, tilt, 0, 0)
	for i := range nPanels {
		px := -hw + 0.08 + panelW*0.5 + float64(i)*(panelW+gap)
		center := slrfVecAdd([3]float64{px, pivotY, 0}, panelOff)
		slrfAddPVPanel(bs, center, panelW, panelD, panelT, tilt, 3, 6)
	}
}

// -----------------------------------------------------------------------------
// Preset 2: battery-bank (utility-scale containerized BESS unit)
// -----------------------------------------------------------------------------

func slrfBuildBatteryBank(bs *slrfBuilderSet, w, d, h float64, rng *slrfRNG) {
	hw := w * 0.5
	hd := d * 0.5
	padH := 0.24
	bodyY0 := padH
	bodyH := h - padH - 0.24
	bodyY1 := bodyY0 + bodyH

	// Concrete foundation plinth with beveled edge.
	bs.concrete.AddTaperedBox(0, padH, -hw-0.08, hw+0.08, -hd-0.08, hd+0.08, -hw-0.02, hw+0.02, -hd-0.02, hd+0.02)

	// Steel corner castings & container base rails.
	bs.dark.AddBox(-hw, bodyY0, -hd, hw, bodyY0+0.12, hd)
	bs.dark.AddBox(-hw, bodyY1-0.10, -hd, hw, bodyY1, hd)

	// Main insulated battery enclosure shell.
	bs.enclosure.AddBox(-hw+0.04, bodyY0+0.12, -hd+0.04, hw-0.04, bodyY1-0.10, hd-0.04)

	// Vertical container structural corner posts & corrugated side ribs.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (hw - 0.07)
			cz := sz * (hd - 0.07)
			bs.steel.AddBox(cx-0.07, bodyY0, cz-0.07, cx+0.07, bodyY1, cz+0.07)
		}
	}

	// Front (+Z) access bays: 3 double-door battery rack modules with stainless latches.
	nBays := 3
	baySpan := (w - 1.35) / float64(nBays)
	startX := -hw + 0.24
	for i := range nBays {
		bx0 := startX + float64(i)*baySpan
		bx1 := bx0 + baySpan - 0.10
		bmid := 0.5 * (bx0 + bx1)
		// Door frame trim.
		bs.dark.AddBox(bx0, bodyY0+0.20, hd-0.04, bx1, bodyY1-0.20, hd+0.015)
		// Twin door panels.
		bs.enclosure.AddBox(bx0+0.04, bodyY0+0.24, hd-0.01, bmid-0.015, bodyY1-0.24, hd+0.03)
		bs.enclosure.AddBox(bmid+0.015, bodyY0+0.24, hd-0.01, bx1-0.04, bodyY1-0.24, hd+0.03)
		// Stainless vertical locking bars & handles.
		bs.stainless.AddCylinder(bmid-0.07, bodyY0+0.34, hd+0.045, 0.014, 0.014, bodyH-0.68, 8, true, true)
		bs.stainless.AddCylinder(bmid+0.07, bodyY0+0.34, hd+0.045, 0.014, 0.014, bodyH-0.68, 8, true, true)
		bs.dark.AddBox(bmid-0.11, bodyY0+1.05, hd+0.035, bmid-0.03, bodyY0+1.26, hd+0.075)
		bs.dark.AddBox(bmid+0.03, bodyY0+1.05, hd+0.035, bmid+0.11, bodyY0+1.26, hd+0.075)
		// Lower intake louver slats on each door.
		for l := range 4 {
			ly := bodyY0 + 0.34 + float64(l)*0.075
			bs.dark.AddBox(bx0+0.12, ly, hd+0.025, bx1-0.12, ly+0.028, hd+0.048)
		}
	}

	// Rear (-Z) corrugated wall ribs.
	nRibs := 14
	for i := range nRibs {
		rx := -hw + 0.25 + (w-0.50)*float64(i)/float64(nRibs-1)
		bs.enclosure.AddBox(rx-0.04, bodyY0+0.16, -hd-0.035, rx+0.04, bodyY1-0.14, -hd+0.02)
	}

	// Right (+X) HVAC thermal-management chiller module with twin fan grilles.
	hvacX0 := hw - 1.02
	bs.steel.AddBox(hvacX0, bodyY0+0.18, hd-0.02, hw-0.14, bodyY1-0.18, hd+0.10)
	for _, fy := range []float64{bodyY0 + 0.78, bodyY0 + 1.66} {
		bs.dark.AddCylinderBetween([3]float64{hvacX0 + 0.44, fy, hd + 0.02}, [3]float64{hvacX0 + 0.44, fy, hd + 0.13}, 0.32, 0.32, 16, true, true)
		bs.aluminum.AddCylinderBetween([3]float64{hvacX0 + 0.44, fy, hd + 0.11}, [3]float64{hvacX0 + 0.44, fy, hd + 0.145}, 0.10, 0.08, 10, true, true)
	}

	// Control & BMS charge-status display panel on right-front corner.
	scrX := hw - 0.58
	scrY := bodyY1 - 0.56
	bs.dark.AddBox(scrX-0.28, scrY-0.16, hd+0.09, scrX+0.28, scrY+0.16, hd+0.14)
	bs.status.AddBox(scrX-0.22, scrY-0.10, hd+0.135, scrX+0.22, scrY+0.10, hd+0.155)
	// Charge level segmented indicator bars above screen.
	bars := 4 + int(rng.Unit()*2.0)
	for b := range bars {
		bx := scrX - 0.20 + float64(b)*0.09
		bs.status.AddBox(bx, scrY+0.18, hd+0.10, bx+0.06, scrY+0.23, hd+0.125)
	}

	// High-voltage orange safety stripe band & DC bus conduit along left (-X) side.
	bs.conduit.AddBox(-hw-0.02, bodyY0+0.14, -hd-0.01, hw+0.02, bodyY0+0.22, hd+0.01)
	for _, cz := range []float64{-0.38, 0.0, 0.38} {
		bs.conduit.AddCylinder(-hw-0.10, 0.12, cz, 0.042, 0.042, 1.35, 10, true, true)
		bs.conduit.AddBox(-hw-0.14, 1.38, cz-0.045, -hw+0.02, 1.48, cz+0.045)
	}

	// Roof exhaust cowls, lifting lugs, and warning strobe beacon.
	for _, vx := range []float64{-hw * 0.48, 0.0, hw * 0.48} {
		bs.aluminum.AddTaperedBox(bodyY1, bodyY1+0.18, vx-0.36, vx+0.36, -0.42, 0.42, vx-0.28, vx+0.28, -0.32, 0.32)
		bs.dark.AddBox(vx-0.24, bodyY1+0.18, -0.28, vx+0.24, bodyY1+0.21, 0.28)
	}
	slrfAddBeacon(bs, hw-0.28, bodyY1, hd-0.24, 1.05)
}

// -----------------------------------------------------------------------------
// Preset 3: inverter-skid (central utility inverter & transformer skid)
// -----------------------------------------------------------------------------

func slrfBuildInverterSkid(bs *slrfBuilderSet, w, d, h float64, rng *slrfRNG) {
	hw := w * 0.5
	hd := d * 0.5
	plinthH := 0.22
	skidH := 0.16
	deckY := plinthH + skidH

	// Concrete foundation plinth.
	bs.concrete.AddTaperedBox(0, plinthH, -hw-0.06, hw+0.06, -hd-0.06, hd+0.06, -hw, hw, -hd, hd)

	// Galvanized steel I-beam skid frame with forklift pockets.
	bs.steel.AddBox(-hw+0.04, plinthH, -hd+0.06, hw-0.04, deckY, -hd+0.24)
	bs.steel.AddBox(-hw+0.04, plinthH, hd-0.24, hw-0.04, deckY, hd-0.06)
	for _, bx := range []float64{-hw + 0.14, -hw * 0.34, hw * 0.34, hw - 0.14} {
		bs.steel.AddBox(bx-0.08, plinthH, -hd+0.08, bx+0.08, deckY, hd-0.08)
	}
	// Anti-slip deck plate.
	bs.dark.AddBox(-hw+0.06, deckY-0.03, -hd+0.08, hw-0.06, deckY+0.01, hd-0.08)

	// Left half (-X): Central DC/AC inverter cabinet with cooling louvers and telemetry HMI.
	invX0 := -hw + 0.16
	invX1 := 0.18
	invTop := h - 0.28
	bs.enclosure.AddBox(invX0, deckY, -hd+0.20, invX1, invTop, hd-0.24)
	// Rain overhang hood.
	bs.aluminum.AddBox(invX0-0.05, invTop, -hd+0.16, invX1+0.05, invTop+0.08, hd-0.14)

	// Front inverter doors, stainless handles, and intake louvers.
	midInv := 0.5 * (invX0 + invX1)
	bs.dark.AddBox(invX0+0.08, deckY+0.12, hd-0.25, midInv-0.04, invTop-0.12, hd-0.21)
	bs.dark.AddBox(midInv+0.04, deckY+0.12, hd-0.25, invX1-0.08, invTop-0.12, hd-0.21)
	bs.enclosure.AddBox(invX0+0.11, deckY+0.15, hd-0.23, midInv-0.07, invTop-0.15, hd-0.19)
	bs.enclosure.AddBox(midInv+0.07, deckY+0.15, hd-0.23, invX1-0.11, invTop-0.15, hd-0.19)
	bs.stainless.AddBox(midInv-0.13, deckY+0.88, hd-0.19, midInv-0.10, deckY+1.10, hd-0.15)
	bs.stainless.AddBox(midInv+0.10, deckY+0.88, hd-0.19, midInv+0.13, deckY+1.10, hd-0.15)

	// Cooling louvers on lower left door.
	for i := range 6 {
		ly := deckY + 0.24 + float64(i)*0.08
		bs.dark.AddBox(invX0+0.18, ly, hd-0.195, midInv-0.14, ly+0.032, hd-0.17)
	}

	// Emissive cyan/green HMI telemetry display on right inverter door.
	hmiCX := 0.5 * (midInv + invX1)
	hmiCY := deckY + 1.24
	bs.dark.AddBox(hmiCX-0.26, hmiCY-0.18, hd-0.20, hmiCX+0.26, hmiCY+0.18, hd-0.16)
	bs.status.AddBox(hmiCX-0.20, hmiCY-0.12, hd-0.165, hmiCX+0.20, hmiCY+0.12, hd-0.145)
	// Emergency stop button below HMI.
	bs.conduit.AddBox(hmiCX-0.08, hmiCY-0.36, hd-0.20, hmiCX+0.08, hmiCY-0.24, hd-0.16)
	bs.beacon.AddCylinderBetween([3]float64{hmiCX, hmiCY - 0.30, hd - 0.16}, [3]float64{hmiCX, hmiCY - 0.30, hd - 0.12}, 0.036, 0.032, 10, true, true)

	// Right half (+X): Step-up oil-cooled transformer with radiator fin bank and HV bushings.
	xfX0 := 0.44
	xfX1 := hw - 0.20
	xfTop := deckY + (invTop-deckY)*0.82
	bs.steel.AddBox(xfX0+0.18, deckY, -hd+0.36, xfX1-0.18, xfTop, hd-0.36)
	// Radiator cooling fins along front and back of transformer tank.
	nFins := 7
	for i := range nFins {
		fx := xfX0 + 0.22 + (xfX1-xfX0-0.44)*float64(i)/float64(nFins-1)
		bs.dark.AddBox(fx-0.022, deckY+0.18, hd-0.36, fx+0.022, xfTop-0.16, hd-0.14)
		bs.dark.AddBox(fx-0.022, deckY+0.18, -hd+0.14, fx+0.022, xfTop-0.16, -hd+0.36)
	}
	// Three ribbed HV insulator bushings on top of transformer.
	for i := range 3 {
		bx := xfX0 + 0.36 + float64(i)*((xfX1-xfX0-0.72)/2.0)
		bs.conduit.AddCylinder(bx, xfTop, 0.0, 0.075, 0.055, 0.42, 10, true, true)
		for r := range 3 {
			bs.aluminum.AddCylinder(bx, xfTop+0.10+float64(r)*0.10, 0.0, 0.105, 0.105, 0.024, 10, true, true)
		}
		bs.stainless.AddCylinder(bx, xfTop+0.42, 0.0, 0.022, 0.022, 0.09, 8, true, true)
	}

	// Overhead HV orange busbar conduit bridge connecting inverter to transformer.
	bridgeY := invTop - 0.28 + rng.RangeF(-0.04, 0.04)
	for _, bz := range []float64{-0.22, 0.0, 0.22} {
		bs.conduit.AddCylinderBetween([3]float64{invX1, bridgeY, bz}, [3]float64{xfX0 + 0.20, bridgeY, bz}, 0.036, 0.036, 8, true, true)
	}
	// Protective steel cage guardrail around transformer perimeter.
	bs.steel.AddCylinder(xfX1-0.06, deckY, hd-0.14, 0.026, 0.026, 1.05, 8, true, true)
	bs.steel.AddCylinder(xfX1-0.06, deckY, -hd+0.14, 0.026, 0.026, 1.05, 8, true, true)
	bs.steel.AddCylinderBetween([3]float64{xfX1 - 0.06, deckY + 1.02, -hd + 0.14}, [3]float64{xfX1 - 0.06, deckY + 1.02, hd - 0.14}, 0.024, 0.024, 8, true, true)

	// Warning beacon on inverter roof.
	slrfAddBeacon(bs, invX0+0.24, invTop+0.08, hd-0.28, 1.0)
}

// -----------------------------------------------------------------------------
// Preset 4: heliostat-mirror (dual-axis CSP heliostat mirror tower)
// -----------------------------------------------------------------------------

func slrfBuildHeliostatMirror(bs *slrfBuilderSet, w, d, h float64, rng *slrfRNG) {
	tilt := rng.RangeF(0.46, 0.64) // angled mirror elevation
	pivotY := h * 0.56

	// Heavy concrete pedestal base.
	bs.concrete.AddTaperedBox(0, 0.36, -0.68, 0.68, -0.68, 0.68, -0.52, 0.52, -0.52, 0.52)
	// Steel flange collar & 8 stainless anchor bolts.
	bs.steel.AddCylinder(0, 0.36, 0, 0.44, 0.42, 0.07, 12, true, true)
	for i := range 8 {
		a := 2.0 * math.Pi * float64(i) / 8.0
		bs.stainless.AddCylinder(0.36*math.Cos(a), 0.43, 0.36*math.Sin(a), 0.018, 0.018, 0.045, 6, true, true)
	}

	// Tapered galvanized steel main pylon.
	bs.steel.AddCylinder(0, 0.43, 0, 0.28, 0.20, pivotY-0.68, 14, true, true)

	// Azimuth slew-drive housing and twin elevation gimbal yoke arms.
	bs.dark.AddCylinder(0, pivotY-0.25, 0, 0.26, 0.26, 0.22, 14, true, true)
	bs.steel.AddBox(-0.42, pivotY-0.06, -0.14, 0.42, pivotY+0.08, 0.14)
	bs.steel.AddBox(-0.42, pivotY+0.02, -0.14, -0.28, pivotY+0.44, 0.14)
	bs.steel.AddBox(0.28, pivotY+0.02, -0.14, 0.42, pivotY+0.44, 0.14)
	// Horizontal elevation axle shaft.
	bs.stainless.AddCylinderBetween([3]float64{-0.52, pivotY + 0.34, 0}, [3]float64{0.52, pivotY + 0.34, 0}, 0.055, 0.055, 10, true, true)

	// Hydraulic elevation actuator piston from pylon collar to rear truss.
	bs.dark.AddCylinderBetween([3]float64{0, pivotY - 0.52, -0.26}, [3]float64{0, pivotY - 0.04, -0.52}, 0.055, 0.055, 10, true, true)
	bs.stainless.AddCylinderBetween([3]float64{0, pivotY - 0.04, -0.52}, [3]float64{0, pivotY + 0.32, -0.70}, 0.032, 0.032, 10, true, true)

	// High-voltage / actuator orange conduit up the side of the pylon.
	bs.conduit.AddCylinder(0.24, 0.36, -0.06, 0.026, 0.026, pivotY-0.58, 8, true, true)
	// Local tracking controller box on pylon.
	bs.enclosure.AddBox(-0.34, 0.95, 0.18, 0.34, 1.48, 0.38)
	bs.status.AddBox(-0.18, 1.24, 0.378, 0.10, 1.36, 0.394)
	bs.beacon.AddBox(0.16, 1.26, 0.378, 0.22, 1.34, 0.394)

	// Tilted mirror assembly: rear space-frame truss + 2x2 faceted mirror panels.
	mirrorW := w * 0.94
	mirrorD := d * 0.96
	var head slrfBuilderSet
	// Main steel torque beam & cross truss behind mirrors.
	head.steel.AddBox(-mirrorW*0.46, -0.14, -0.07, mirrorW*0.46, -0.02, 0.07)
	for _, tx := range []float64{-mirrorW * 0.34, 0.0, mirrorW * 0.34} {
		head.steel.AddBox(tx-0.04, -0.10, -mirrorD*0.42, tx+0.04, -0.02, mirrorD*0.42)
	}
	// 2x2 mirror facets with anodized aluminum frames and reflective glass/PV faces.
	gap := 0.07
	fw := (mirrorW - gap) * 0.5
	fd := (mirrorD - gap) * 0.5
	for ix := range 2 {
		for iz := range 2 {
			cx := (float64(ix) - 0.5) * (fw + gap)
			cz := (float64(iz) - 0.5) * (fd + gap)
			hwf, hdf := fw*0.5, fd*0.5
			rim := 0.045
			// Aluminum backing & frame.
			head.aluminum.AddBox(cx-hwf, -0.02, cz-hdf, cx+hwf, 0.035, cz+hdf)
			// Reflective PV/mirror face.
			head.pv.AddBox(cx-hwf+rim, 0.035, cz-hdf+rim, cx+hwf-rim, 0.050, cz+hdf-rim)
			// Translucent protective mirror glass glaze layer.
			head.glass.AddBox(cx-hwf+rim, 0.052, cz-hdf+rim, cx+hwf-rim, 0.062, cz+hdf-rim)
		}
	}
	// Top alignment target beacon on upper mirror rim.
	head.dark.AddBox(-0.08, 0.035, -mirrorD*0.5-0.04, 0.08, 0.14, -mirrorD*0.5+0.06)
	head.beacon.AddSphere([3]float64{0, 0.17, -mirrorD*0.5 + 0.01}, 0.045, 0.045, 0.045, 6, 10)

	slrfAppendSet(bs, &head, [3]float64{0, pivotY + 0.34, 0}, tilt, 0, 0, 1.0)
}

// -----------------------------------------------------------------------------
// Preset 5: combiner-box (pedestal DC string combiner & disconnect junction box)
// -----------------------------------------------------------------------------

func slrfBuildCombinerBox(bs *slrfBuilderSet, w, d, h float64, rng *slrfRNG) {
	padW := w * 0.88
	padD := d * 0.88
	padH := 0.14

	// Concrete anchor pad.
	bs.concrete.AddTaperedBox(0, padH, -padW*0.5, padW*0.5, -padD*0.5, padD*0.5, -padW*0.46, padW*0.46, -padD*0.46, padD*0.46)

	// Twin galvanized Unistrut mounting posts with cross-channels.
	postSpan := w * 0.30
	postH := h - padH - 0.16
	for _, sx := range []float64{-1, 1} {
		px := sx * postSpan
		bs.steel.AddBox(px-0.035, padH, -0.035, px+0.035, padH+postH, 0.035)
		bs.steel.AddBox(px-0.09, padH, -0.09, px+0.09, padH+0.025, 0.09)
		for _, bx := range []float64{-0.06, 0.06} {
			for _, bz := range []float64{-0.06, 0.06} {
				bs.stainless.AddCylinder(px+bx, padH+0.025, bz, 0.010, 0.010, 0.022, 6, true, true)
			}
		}
	}
	bs.steel.AddBox(-postSpan-0.04, padH+0.78, -0.04, postSpan+0.04, padH+0.84, 0.04)
	bs.steel.AddBox(-postSpan-0.04, padH+1.34, -0.04, postSpan+0.04, padH+1.40, 0.04)

	// Weatherproof NEMA enclosure body.
	boxW := w * 0.68
	boxD := d * 0.44
	boxY0 := padH + 0.68
	boxY1 := padH + postH - 0.04
	bs.enclosure.AddBox(-boxW*0.5, boxY0, -boxD*0.4, boxW*0.5, boxY1, boxD*0.6)
	// Hinged front door with dark perimeter gasket.
	bs.dark.AddBox(-boxW*0.48, boxY0+0.03, boxD*0.58, boxW*0.48, boxY1-0.03, boxD*0.62)
	bs.enclosure.AddBox(-boxW*0.46, boxY0+0.05, boxD*0.61, boxW*0.46, boxY1-0.05, boxD*0.65)
	// Stainless latches & hinges.
	for _, hy := range []float64{boxY0 + 0.18, boxY1 - 0.18} {
		bs.stainless.AddBox(-boxW*0.51, hy-0.04, boxD*0.54, -boxW*0.45, hy+0.04, boxD*0.65)
		bs.stainless.AddBox(boxW*0.45, hy-0.035, boxD*0.58, boxW*0.50, hy+0.035, boxD*0.68)
	}

	// Rotary DC disconnect switch & HV warning placard on front door.
	bs.conduit.AddBox(-0.14, boxY0+0.20, boxD*0.645, 0.14, boxY0+0.44, boxD*0.67)
	bs.dark.AddRotatedBox([3]float64{0, boxY0 + 0.32, boxD * 0.685}, [3]float64{0.16, 0.045, 0.04}, 0, 0, rng.RangeF(-0.3, 0.3))

	// Emissive string-monitoring status display & fault LED.
	bs.dark.AddBox(-0.18, boxY1-0.30, boxD*0.645, 0.10, boxY1-0.14, boxD*0.675)
	bs.status.AddBox(-0.14, boxY1-0.26, boxD*0.67, 0.06, boxY1-0.18, boxD*0.685)
	bs.beacon.AddCylinderBetween([3]float64{0.18, boxY1 - 0.22, boxD * 0.65}, [3]float64{0.18, boxY1 - 0.22, boxD * 0.69}, 0.026, 0.022, 8, true, true)

	// Sloped aluminum sun-shield canopy hood over the enclosure.
	bs.aluminum.AddRotatedBox([3]float64{0, boxY1 + 0.08, boxD * 0.18}, [3]float64{boxW + 0.16, 0.035, boxD + 0.26}, 0.12, 0, 0)

	// Bottom cable glands and high-voltage orange conduit risers descending into concrete pad.
	for i := range 4 {
		cx := -boxW*0.32 + float64(i)*(boxW*0.64/3.0)
		bs.dark.AddCylinder(cx, boxY0-0.06, boxD*0.10, 0.028, 0.028, 0.06, 8, true, true)
		bs.conduit.AddCylinder(cx, padH, boxD*0.10, 0.022, 0.022, boxY0-padH-0.05, 8, true, true)
	}
}

// -----------------------------------------------------------------------------
// Preset 6: solar-carport (cantilevered PV parking canopy with EV charger)
// -----------------------------------------------------------------------------

func slrfBuildSolarCarport(bs *slrfBuilderSet, w, d, h float64, rng *slrfRNG) {
	hw := w * 0.5
	hd := d * 0.5
	roofTilt := rng.RangeF(0.14, 0.20)
	colX := []float64{-hw * 0.58, hw * 0.58}
	colZ := -hd * 0.26
	beamY := h - 0.58

	// Concrete pier pedestals and twin heavy cantilevered steel columns.
	for _, cx := range colX {
		bs.concrete.AddTaperedBox(0, 0.42, cx-0.34, cx+0.34, colZ-0.34, colZ+0.34, cx-0.28, cx+0.28, colZ-0.28, colZ+0.28)
		bs.steel.AddBox(cx-0.22, 0.42, colZ-0.22, cx+0.22, 0.46, colZ+0.22)
		// Main vertical steel column.
		bs.steel.AddBox(cx-0.13, 0.46, colZ-0.13, cx+0.13, beamY, colZ+0.13)
		// Angled cantilever knee braces toward front (+Z) and rear (-Z).
		bs.steel.AddCylinderBetween([3]float64{cx, beamY - 0.85, colZ + 0.10}, [3]float64{cx, beamY - 0.05, colZ + 1.15}, 0.055, 0.055, 8, true, true)
		bs.steel.AddCylinderBetween([3]float64{cx, beamY - 0.65, colZ - 0.10}, [3]float64{cx, beamY - 0.05, colZ - 0.72}, 0.048, 0.048, 8, true, true)
		// HV orange conduit running down the column into the concrete pier.
		bs.conduit.AddCylinder(cx+0.15, 0.42, colZ, 0.026, 0.026, beamY-0.44, 8, true, true)
	}

	// Horizontal longitudinal steel girder linking the columns.
	bs.steel.AddBox(-hw*0.72, beamY-0.14, colZ-0.12, hw*0.72, beamY+0.08, colZ+0.12)

	// EV charging station mounted on the right column.
	evX := colX[1]
	evZ := colZ + 0.24
	bs.enclosure.AddBox(evX-0.16, 0.72, evZ-0.10, evX+0.16, 1.54, evZ+0.12)
	bs.dark.AddBox(evX-0.12, 1.14, evZ+0.11, evX+0.12, 1.42, evZ+0.14)
	bs.status.AddBox(evX-0.09, 1.18, evZ+0.135, evX+0.09, 1.38, evZ+0.152)
	bs.conduit.AddCylinder(evX-0.12, 0.42, evZ, 0.020, 0.020, 0.34, 8, true, true)

	// Tilted roof rafter frame, underside LED light bars, and 4x2 PV panel canopy.
	var roof slrfBuilderSet
	// Four steel rafters spanning Z.
	for i := range 4 {
		rx := -hw*0.82 + (w*0.82)*float64(i)/3.0
		roof.steel.AddBox(rx-0.055, 0.0, -hd*0.92, rx+0.055, 0.14, hd*0.92)
	}
	// Three aluminum purlins spanning X.
	for _, pz := range []float64{-hd * 0.68, 0.0, hd * 0.68} {
		roof.aluminum.AddBox(-hw*0.96, 0.14, pz-0.035, hw*0.96, 0.20, pz+0.035)
	}
	// Underside emissive status/canopy LED strip lights.
	for _, lx := range []float64{-hw * 0.45, hw * 0.45} {
		roof.dark.AddBox(lx-0.06, -0.05, -0.85, lx+0.06, 0.0, 0.85)
		roof.status.AddBox(lx-0.04, -0.065, -0.80, lx+0.04, -0.045, 0.80)
	}
	// 4x2 grid of monocrystalline PV panels forming the carport roof.
	nCols, nRows := 4, 2
	gap := 0.06
	pW := (w - 0.14 - gap*float64(nCols-1)) / float64(nCols)
	pD := (d - 0.14 - gap*float64(nRows-1)) / float64(nRows)
	for ix := range nCols {
		for iz := range nRows {
			px := -hw + 0.07 + pW*0.5 + float64(ix)*(pW+gap)
			pz := -hd + 0.07 + pD*0.5 + float64(iz)*(pD+gap)
			slrfAddPVPanel(&roof, [3]float64{px, 0.23, pz}, pW, pD, 0.052, 0, 3, 4)
		}
	}

	slrfAppendSet(bs, &roof, [3]float64{0, beamY + 0.08, 0}, roofTilt, 0, 0, 1.0)
}

// -----------------------------------------------------------------------------
// Preset 7: pyranometer-post (meteorological irradiance & perimeter sensor post)
// -----------------------------------------------------------------------------

func slrfBuildPyranometerPost(bs *slrfBuilderSet, w, d, h float64, rng *slrfRNG) {
	padR := min(w, d) * 0.34
	padH := 0.22
	mastH := h - padH - 0.28

	// Concrete anchor plinth & steel flange.
	bs.concrete.AddTaperedBox(0, padH, -padR, padR, -padR, padR, -padR*0.86, padR*0.86, -padR*0.86, padR*0.86)
	bs.steel.AddCylinder(0, padH, 0, 0.16, 0.15, 0.035, 12, true, true)
	for i := range 4 {
		a := float64(i)*math.Pi*0.5 + math.Pi*0.25
		bs.stainless.AddCylinder(0.11*math.Cos(a), padH+0.035, 0.11*math.Sin(a), 0.012, 0.012, 0.028, 6, true, true)
	}

	// Tapered galvanized sensor mast.
	bs.steel.AddCylinder(0, padH+0.035, 0, 0.055, 0.038, mastH, 12, true, true)

	// Off-grid mini PV power panel mounted midway on the mast.
	miniY := padH + mastH*0.52
	bs.steel.AddCylinderBetween([3]float64{0, miniY, 0.03}, [3]float64{0, miniY, 0.22}, 0.020, 0.020, 8, true, true)
	slrfAddPVPanel(bs, [3]float64{0, miniY + 0.04, 0.26}, 0.56, 0.42, 0.032, 0.56, 2, 3)

	// Weatherproof telemetry data-logger enclosure & HV orange conduit.
	logY0 := padH + 0.72
	bs.enclosure.AddBox(-0.18, logY0, -0.24, 0.18, logY0+0.46, -0.05)
	bs.dark.AddBox(-0.12, logY0+0.24, -0.255, 0.10, logY0+0.38, -0.235)
	bs.status.AddBox(-0.09, logY0+0.27, -0.265, 0.07, logY0+0.35, -0.25)
	bs.conduit.AddCylinder(0.08, padH, -0.14, 0.018, 0.018, logY0-padH+0.02, 8, true, true)

	// Upper cross-arm carrying pyranometer glass dome (left) and 3-cup anemometer (right).
	armY := padH + mastH*0.86
	armSpan := w * 0.44
	bs.aluminum.AddCylinderBetween([3]float64{-armSpan, armY, 0}, [3]float64{armSpan, armY, 0}, 0.020, 0.020, 8, true, true)

	// Pyranometer irradiance sensor with white sun-shield disk and translucent glass dome.
	pyrX := -armSpan + 0.06
	bs.enclosure.AddCylinder(pyrX, armY+0.01, 0, 0.11, 0.11, 0.024, 14, true, true)
	bs.dark.AddCylinder(pyrX, armY+0.034, 0, 0.065, 0.065, 0.020, 12, true, true)
	bs.glass.AddSphere([3]float64{pyrX, armY + 0.054, 0}, 0.056, 0.054, 0.056, 8, 12)

	// Three-cup stainless anemometer on right end of cross-arm.
	anemX := armSpan - 0.06
	bs.stainless.AddCylinder(anemX, armY+0.01, 0, 0.016, 0.016, 0.22, 8, true, true)
	cupY := armY + 0.22
	phase := rng.RangeF(0, 2.0*math.Pi)
	for i := range 3 {
		a := phase + float64(i)*2.0*math.Pi/3.0
		cx := anemX + math.Cos(a)*0.14
		cz := math.Sin(a) * 0.14
		bs.stainless.AddCylinderBetween([3]float64{anemX, cupY, 0}, [3]float64{cx, cupY, cz}, 0.008, 0.008, 6, true, true)
		bs.stainless.AddSphere([3]float64{cx, cupY, cz}, 0.032, 0.032, 0.032, 6, 8)
	}

	// Perimeter warning beacon at the mast apex.
	slrfAddBeacon(bs, 0, padH+mastH+0.035, 0, 0.92)
}

// -----------------------------------------------------------------------------
// Preset 8: solarfarm-bay (composed solar microgrid bay)
// -----------------------------------------------------------------------------

func slrfBuildSolarfarmBay(bs *slrfBuilderSet, w, d, h float64, rng *slrfRNG) {
	hw := w * 0.5
	hd := d * 0.5
	padH := 0.12

	// Graveled concrete microgrid bay foundation pad with perimeter curb.
	bs.concrete.AddBox(-hw, 0, -hd, hw, padH, hd)
	bs.dark.AddBox(-hw+0.18, padH, -hd+0.18, hw-0.18, padH+0.025, hd-0.18)

	// 1. Two parallel rows of tilted single-axis solar tracker arrays on the +Z half.
	for _, tz := range []float64{1.25, 3.95} {
		for _, tx := range []float64{-3.05, 3.05} {
			var tracker slrfBuilderSet
			slrfBuildSolarTracker(&tracker, 5.10, 2.25, 2.20, rng)
			slrfAppendSet(bs, &tracker, [3]float64{tx, padH, tz}, 0, 0, 0, 1.0)
		}
	}

	// 2. Utility battery-storage container on the rear-left (-X, -Z) quadrant.
	var bess slrfBuilderSet
	slrfBuildBatteryBank(&bess, 5.60, 2.35, 2.85, rng)
	slrfAppendSet(bs, &bess, [3]float64{-2.95, padH, -3.55}, 0, 0, 0, 1.0)

	// 3. Central inverter & transformer skid on the rear-right (+X, -Z) quadrant.
	var inv slrfBuilderSet
	slrfBuildInverterSkid(&inv, 4.10, 2.25, 2.45, rng)
	slrfAppendSet(bs, &inv, [3]float64{3.15, padH, -3.55}, 0, 0, 0, 1.0)

	// 4. DC string combiner box positioned between tracker rows and inverter skid.
	var comb slrfBuilderSet
	slrfBuildCombinerBox(&comb, 1.15, 0.85, 1.75, rng)
	slrfAppendSet(bs, &comb, [3]float64{0.30, padH, -1.35}, 0, 0, 0, 1.0)

	// 5. Meteorological pyranometer & warning beacon post at the perimeter corner.
	var post slrfBuilderSet
	slrfBuildPyranometerPost(&post, 1.20, 1.20, h-padH, rng)
	slrfAppendSet(bs, &post, [3]float64{hw - 0.95, padH, -hd + 0.95}, 0, 0, 0, 1.0)

	// 6. Interconnecting above-ground HV orange conduit cable trays linking array, combiner, inverter, and BESS.
	bs.conduit.AddBox(-3.05, padH+0.025, -1.42, 3.15, padH+0.095, -1.28)
	bs.conduit.AddBox(0.24, padH+0.025, -1.35, 0.38, padH+0.095, 3.95)
	bs.conduit.AddBox(-0.15, padH+0.025, -3.62, 1.15, padH+0.095, -3.48)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with solar farm lighting
// -----------------------------------------------------------------------------

// BuildSolarfarmSceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated solar farm prop GLB asset under style-matched atmospheric lighting.
func BuildSolarfarmSceneDoc(glbRelPath string, report SolarfarmReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(3.2, radius*2.45)

	az := 0.54
	el := 0.26
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.25, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := slrfLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := slrfResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = slrfResolveStyle(DefaultSolarfarmStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.05)
	fogMaxOp := float32(0.24)

	modelID := "solarfarm_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    slrfRoundF32(camX),
			Y:    slrfRoundF32(camY),
			PosZ: slrfRoundF32(camZ),
			RotX: slrfRoundF32(camPitch),
			RotY: slrfRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "solar_sun",
			Name: "Solar Key Light",
			X:    slrfRoundF32(cx - dist*0.56),
			Y:    slrfRoundF32(cy + dist*1.18),
			PosZ: slrfRoundF32(cz + dist*0.62),
			RotX: -0.68,
			RotY: -0.52,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "solar_fill",
			Name: "Sky Fill Light",
			X:    slrfRoundF32(cx + spanX*0.74),
			Y:    slrfRoundF32(max(2.0, spanY*0.88)),
			PosZ: slrfRoundF32(cz - spanZ*0.50),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     slrfRoundF32(max(16.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Solarfarm " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Solarfarm - " + report.Type,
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

// BuildSolarfarmSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated solar farm asset.
func BuildSolarfarmSceneYAML(glbRelPath string, report SolarfarmReport) ([]byte, error) {
	doc := BuildSolarfarmSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate solarfarm scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode solarfarm scene: %w", err)
	}
	return raw, nil
}

func slrfLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(slrfClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func slrfRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
