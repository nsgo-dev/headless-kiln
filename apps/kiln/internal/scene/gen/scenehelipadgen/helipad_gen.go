package scenehelipadgen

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

// Supported procedural rooftop and military helicopter landing pad prop presets for BuildHelipad.
const (
	HelipadTypeLandingDeck    = "landing-deck"
	HelipadTypeWindsockMast   = "windsock-mast"
	HelipadTypeFuelBowser     = "fuel-bowser"
	HelipadTypeFoamCannon     = "foam-cannon"
	HelipadTypeBeaconArray    = "beacon-array"
	HelipadTypeControlKiosk   = "control-kiosk"
	HelipadTypeSafetyNetRail  = "safety-net-rail"
	HelipadTypeRooftopHelipad = "rooftop-helipad"
)

// Supported material and lighting styles for BuildHelipad.
const (
	HelipadStyleRooftopCivil    = "rooftop-civil"
	HelipadStyleHospitalMedevac = "hospital-medevac"
	HelipadStyleMilitaryOlive   = "military-olive"
	HelipadStyleOffshoreDeck    = "offshore-deck"
)

// Defaults for procedural helipad prop generation.
const (
	DefaultHelipadType  = HelipadTypeLandingDeck
	DefaultHelipadStyle = HelipadStyleRooftopCivil
	DefaultHelipadSeed  = int64(1)
)

// HelipadTypes returns all 8 supported helipad prop presets in canonical order.
func HelipadTypes() []string {
	return []string{
		HelipadTypeLandingDeck,
		HelipadTypeWindsockMast,
		HelipadTypeFuelBowser,
		HelipadTypeFoamCannon,
		HelipadTypeBeaconArray,
		HelipadTypeControlKiosk,
		HelipadTypeSafetyNetRail,
		HelipadTypeRooftopHelipad,
	}
}

// HelipadStyles returns all 4 supported helipad material and lighting styles in canonical order.
func HelipadStyles() []string {
	return []string{
		HelipadStyleRooftopCivil,
		HelipadStyleHospitalMedevac,
		HelipadStyleMilitaryOlive,
		HelipadStyleOffshoreDeck,
	}
}

// HelipadOptions configures procedural rooftop and military helicopter landing pad
// prop generation. Generated assets rest flush on y = 0 with deterministic geometry,
// clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type HelipadOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// HelipadReport summarizes a generated procedural helipad prop asset.
type HelipadReport struct {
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

type hlpdDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func hlpdDefaultDims(preset string) (hlpdDefaults, bool) {
	switch preset {
	case HelipadTypeLandingDeck:
		return hlpdDefaults{Width: 14.00, Depth: 14.00, Height: 1.65}, true
	case HelipadTypeWindsockMast:
		return hlpdDefaults{Width: 2.20, Depth: 1.20, Height: 5.40}, true
	case HelipadTypeFuelBowser:
		return hlpdDefaults{Width: 2.60, Depth: 1.55, Height: 1.65}, true
	case HelipadTypeFoamCannon:
		return hlpdDefaults{Width: 1.50, Depth: 1.60, Height: 1.95}, true
	case HelipadTypeBeaconArray:
		return hlpdDefaults{Width: 3.60, Depth: 1.10, Height: 1.35}, true
	case HelipadTypeControlKiosk:
		return hlpdDefaults{Width: 2.80, Depth: 2.40, Height: 3.10}, true
	case HelipadTypeSafetyNetRail:
		return hlpdDefaults{Width: 4.20, Depth: 1.75, Height: 1.25}, true
	case HelipadTypeRooftopHelipad:
		return hlpdDefaults{Width: 18.00, Depth: 18.00, Height: 6.20}, true
	default:
		return hlpdDefaults{}, false
	}
}

type hlpdStyleSpec struct {
	deckRGB        [3]float32
	deckRough      float32
	deckMetal      float32
	yellowRGB      [3]float32
	whiteRGB       [3]float32
	galvSteelRGB   [3]float32
	galvSteelRough float32
	darkSteelRGB   [3]float32
	orangeRGB      [3]float32
	fireRedRGB     [3]float32
	aluminumRGB    [3]float32
	rubberRGB      [3]float32
	glassRGB       [3]float32
	ledGreenRGB    [3]float32
	beaconAmberRGB [3]float32
	beaconRedRGB   [3]float32
	ledGain        float32
	beaconGain     float32
	skyZenith      string
	skyHorizon     string
	skyGround      string
	fogColor       string
	keyHex         string
	fillHex        string
	ambientHex     string
	keyIntensity   float32
	fillIntensity  float32
	ambientInt     float32
	iblInt         float32
	fogDensity     float32
}

func hlpdResolveStyle(name string) (string, hlpdStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultHelipadStyle
	}
	switch s {
	case HelipadStyleRooftopCivil:
		return s, hlpdStyleSpec{
			deckRGB:        [3]float32{0.17, 0.18, 0.20},
			deckRough:      0.88,
			deckMetal:      0.06,
			yellowRGB:      [3]float32{0.94, 0.74, 0.08},
			whiteRGB:       [3]float32{0.94, 0.95, 0.96},
			galvSteelRGB:   [3]float32{0.64, 0.67, 0.70},
			galvSteelRough: 0.42,
			darkSteelRGB:   [3]float32{0.18, 0.20, 0.23},
			orangeRGB:      [3]float32{0.96, 0.36, 0.06},
			fireRedRGB:     [3]float32{0.82, 0.12, 0.10},
			aluminumRGB:    [3]float32{0.80, 0.82, 0.85},
			rubberRGB:      [3]float32{0.09, 0.09, 0.10},
			glassRGB:       [3]float32{0.72, 0.86, 0.94},
			ledGreenRGB:    [3]float32{0.12, 0.96, 0.38},
			beaconAmberRGB: [3]float32{1.00, 0.68, 0.10},
			beaconRedRGB:   [3]float32{1.00, 0.14, 0.12},
			ledGain:        2.7,
			beaconGain:     3.0,
			skyZenith:      "#21528c",
			skyHorizon:     "#9bbcd9",
			skyGround:      "#393f47",
			fogColor:       "#8ea8bf",
			keyHex:         "#fff4e2",
			fillHex:        "#8eb8e5",
			ambientHex:     "#79899c",
			keyIntensity:   2.6,
			fillIntensity:  1.4,
			ambientInt:     0.58,
			iblInt:         0.94,
			fogDensity:     0.007,
		}, nil
	case HelipadStyleHospitalMedevac:
		return s, hlpdStyleSpec{
			deckRGB:        [3]float32{0.22, 0.25, 0.30},
			deckRough:      0.82,
			deckMetal:      0.12,
			yellowRGB:      [3]float32{0.96, 0.78, 0.14},
			whiteRGB:       [3]float32{0.97, 0.98, 0.99},
			galvSteelRGB:   [3]float32{0.74, 0.77, 0.80},
			galvSteelRough: 0.34,
			darkSteelRGB:   [3]float32{0.20, 0.24, 0.30},
			orangeRGB:      [3]float32{0.98, 0.32, 0.10},
			fireRedRGB:     [3]float32{0.88, 0.10, 0.14},
			aluminumRGB:    [3]float32{0.85, 0.88, 0.90},
			rubberRGB:      [3]float32{0.10, 0.11, 0.12},
			glassRGB:       [3]float32{0.76, 0.90, 0.96},
			ledGreenRGB:    [3]float32{0.10, 0.98, 0.52},
			beaconAmberRGB: [3]float32{1.00, 0.76, 0.18},
			beaconRedRGB:   [3]float32{1.00, 0.12, 0.16},
			ledGain:        2.9,
			beaconGain:     3.2,
			skyZenith:      "#1d5d9c",
			skyHorizon:     "#b2d0ea",
			skyGround:      "#424a54",
			fogColor:       "#9dbad4",
			keyHex:         "#f7fbff",
			fillHex:        "#95c4ed",
			ambientHex:     "#8296ab",
			keyIntensity:   2.7,
			fillIntensity:  1.5,
			ambientInt:     0.62,
			iblInt:         0.96,
			fogDensity:     0.006,
		}, nil
	case HelipadStyleMilitaryOlive:
		return s, hlpdStyleSpec{
			deckRGB:        [3]float32{0.18, 0.20, 0.15},
			deckRough:      0.92,
			deckMetal:      0.08,
			yellowRGB:      [3]float32{0.84, 0.66, 0.14},
			whiteRGB:       [3]float32{0.86, 0.86, 0.80},
			galvSteelRGB:   [3]float32{0.34, 0.38, 0.30},
			galvSteelRough: 0.56,
			darkSteelRGB:   [3]float32{0.14, 0.16, 0.13},
			orangeRGB:      [3]float32{0.92, 0.38, 0.08},
			fireRedRGB:     [3]float32{0.74, 0.14, 0.10},
			aluminumRGB:    [3]float32{0.50, 0.53, 0.46},
			rubberRGB:      [3]float32{0.08, 0.08, 0.08},
			glassRGB:       [3]float32{0.60, 0.70, 0.64},
			ledGreenRGB:    [3]float32{0.18, 0.94, 0.28},
			beaconAmberRGB: [3]float32{0.98, 0.58, 0.08},
			beaconRedRGB:   [3]float32{0.98, 0.16, 0.10},
			ledGain:        2.5,
			beaconGain:     2.8,
			skyZenith:      "#313d4a",
			skyHorizon:     "#808d91",
			skyGround:      "#2e3329",
			fogColor:       "#6c7873",
			keyHex:         "#f2e6cf",
			fillHex:        "#8da39e",
			ambientHex:     "#636d65",
			keyIntensity:   2.3,
			fillIntensity:  1.3,
			ambientInt:     0.52,
			iblInt:         0.82,
			fogDensity:     0.011,
		}, nil
	case HelipadStyleOffshoreDeck:
		return s, hlpdStyleSpec{
			deckRGB:        [3]float32{0.13, 0.24, 0.22},
			deckRough:      0.78,
			deckMetal:      0.32,
			yellowRGB:      [3]float32{0.98, 0.70, 0.06},
			whiteRGB:       [3]float32{0.93, 0.95, 0.94},
			galvSteelRGB:   [3]float32{0.52, 0.58, 0.62},
			galvSteelRough: 0.46,
			darkSteelRGB:   [3]float32{0.14, 0.18, 0.22},
			orangeRGB:      [3]float32{0.98, 0.34, 0.05},
			fireRedRGB:     [3]float32{0.86, 0.13, 0.09},
			aluminumRGB:    [3]float32{0.72, 0.77, 0.80},
			rubberRGB:      [3]float32{0.08, 0.09, 0.10},
			glassRGB:       [3]float32{0.66, 0.84, 0.90},
			ledGreenRGB:    [3]float32{0.08, 1.00, 0.44},
			beaconAmberRGB: [3]float32{1.00, 0.62, 0.06},
			beaconRedRGB:   [3]float32{1.00, 0.12, 0.12},
			ledGain:        3.1,
			beaconGain:     3.3,
			skyZenith:      "#12355c",
			skyHorizon:     "#6996b8",
			skyGround:      "#152b3b",
			fogColor:       "#5e85a1",
			keyHex:         "#f0f5ff",
			fillHex:        "#6ca8cf",
			ambientHex:     "#577287",
			keyIntensity:   2.4,
			fillIntensity:  1.6,
			ambientInt:     0.54,
			iblInt:         0.88,
			fogDensity:     0.012,
		}, nil
	default:
		return "", hlpdStyleSpec{}, fmt.Errorf("scene: unsupported helipad style %q (want one of: %s)", name, strings.Join(HelipadStyles(), ", "))
	}
}

type hlpdResolvedOpts struct {
	preset  string
	style   string
	palette hlpdStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims hlpdDefaults
	seed    int64
}

func hlpdIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func hlpdResolveOptions(opts HelipadOptions) (hlpdResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultHelipadType
	}
	defs, ok := hlpdDefaultDims(preset)
	if !ok {
		return hlpdResolvedOpts{}, fmt.Errorf("scene: unsupported helipad type %q (want one of: %s)", opts.Type, strings.Join(HelipadTypes(), ", "))
	}

	styleName, pal, err := hlpdResolveStyle(opts.Style)
	if err != nil {
		return hlpdResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !hlpdIsPosFinite(w) {
		return hlpdResolvedOpts{}, fmt.Errorf("scene: helipad width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !hlpdIsPosFinite(d) {
		return hlpdResolvedOpts{}, fmt.Errorf("scene: helipad depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !hlpdIsPosFinite(h) {
		return hlpdResolvedOpts{}, fmt.Errorf("scene: helipad height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultHelipadSeed
	}

	return hlpdResolvedOpts{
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

// hlpdRNG is a deterministic xorshift64* PRNG for helipad prop generation.
type hlpdRNG struct {
	state uint64
}

func hlpdNewRNG(seed int64) *hlpdRNG {
	s := uint64(seed) ^ 0x484c504447454e31
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &hlpdRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *hlpdRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *hlpdRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *hlpdRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// hlpdMeshBuilder accumulates geometry for one PBR material slot.
type hlpdMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type hlpdBuilderSet struct {
	deck        hlpdMeshBuilder
	yellow      hlpdMeshBuilder
	white       hlpdMeshBuilder
	galvSteel   hlpdMeshBuilder
	darkSteel   hlpdMeshBuilder
	orange      hlpdMeshBuilder
	fireRed     hlpdMeshBuilder
	aluminum    hlpdMeshBuilder
	rubber      hlpdMeshBuilder
	glass       hlpdMeshBuilder
	ledGreen    hlpdMeshBuilder
	beaconAmber hlpdMeshBuilder
	beaconRed   hlpdMeshBuilder
}

func (bs *hlpdBuilderSet) AllBuilders() []*hlpdMeshBuilder {
	return []*hlpdMeshBuilder{
		&bs.deck,
		&bs.yellow,
		&bs.white,
		&bs.galvSteel,
		&bs.darkSteel,
		&bs.orange,
		&bs.fireRed,
		&bs.aluminum,
		&bs.rubber,
		&bs.glass,
		&bs.ledGreen,
		&bs.beaconAmber,
		&bs.beaconRed,
	}
}

func hlpdClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func hlpdVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func hlpdVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func hlpdVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func hlpdVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func hlpdVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func hlpdVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func hlpdVecNorm(a [3]float64) [3]float64 {
	l := hlpdVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func hlpdToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func hlpdRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func (b *hlpdMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64, uScale, vScale float64) {
	nn := hlpdVecNorm(n)
	base := uint32(len(b.Pos))
	nv := hlpdToVec3(nn)
	b.Pos = append(b.Pos, hlpdToVec3(p0), hlpdToVec3(p1), hlpdToVec3(p2), hlpdToVec3(p3))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uScale), Y: 0},
		math3d.Vec2{X: float32(uScale), Y: float32(vScale)},
		math3d.Vec2{X: 0, Y: float32(vScale)},
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *hlpdMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *hlpdMeshBuilder) AddRotatedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	xf := func(p [3]float64) [3]float64 {
		return hlpdVecAdd(center, hlpdRotEuler(p, rx, ry, rz))
	}
	xn := func(n [3]float64) [3]float64 {
		return hlpdVecNorm(hlpdRotEuler(n, rx, ry, rz))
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

func (b *hlpdMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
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
		n0 := hlpdVecNorm([3]float64{c0, slope, s0})
		n1 := hlpdVecNorm([3]float64{c1, slope, s1})
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		base := uint32(len(b.Pos))
		b.Pos = append(b.Pos, hlpdToVec3(p00), hlpdToVec3(p10), hlpdToVec3(p11), hlpdToVec3(p01))
		b.Nrm = append(b.Nrm, hlpdToVec3(n0), hlpdToVec3(n1), hlpdToVec3(n1), hlpdToVec3(n0))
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

// addPolygonPrism extrudes a regular N-sided prism rotated by angleOffset around Y.
func (b *hlpdMeshBuilder) addPolygonPrism(cx, y0, cz, radius, h float64, sides int, angleOffset float64) {
	if h < 1e-6 || radius < 1e-6 || sides < 3 {
		return
	}
	y1 := y0 + h
	pts := make([][2]float64, sides)
	for i := range sides {
		a := angleOffset + 2.0*math.Pi*float64(i)/float64(sides)
		pts[i] = [2]float64{cx + radius*math.Cos(a), cz + radius*math.Sin(a)}
	}
	// Side faces with flat outward normals.
	for i := range sides {
		j := (i + 1) % sides
		p00 := [3]float64{pts[i][0], y0, pts[i][1]}
		p10 := [3]float64{pts[j][0], y0, pts[j][1]}
		p11 := [3]float64{pts[j][0], y1, pts[j][1]}
		p01 := [3]float64{pts[i][0], y1, pts[i][1]}
		edge := hlpdVecSub(p10, p00)
		n := hlpdVecNorm(hlpdVecCross([3]float64{0, 1, 0}, edge))
		edgeLen := hlpdVecLen(edge)
		b.AddQuad(p10, p00, p01, p11, n, edgeLen, h)
	}
	// Top cap (+Y)
	topCenter := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: 0, Y: 1, Z: 0})
	b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
	topRing := uint32(len(b.Pos))
	for i := range sides {
		u := 0.5 + 0.5*(pts[i][0]-cx)/radius
		v := 0.5 + 0.5*(pts[i][1]-cz)/radius
		b.Pos = append(b.Pos, math3d.Vec3{X: float32(pts[i][0]), Y: float32(y1), Z: float32(pts[i][1])})
		b.Nrm = append(b.Nrm, math3d.Vec3{X: 0, Y: 1, Z: 0})
		b.Uv = append(b.Uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	}
	for i := range sides {
		next := (i + 1) % sides
		b.Idx = append(b.Idx, topCenter, topRing+uint32(next), topRing+uint32(i))
	}
	// Bottom cap (-Y)
	botCenter := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: 0, Y: -1, Z: 0})
	b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
	botRing := uint32(len(b.Pos))
	for i := range sides {
		u := 0.5 + 0.5*(pts[i][0]-cx)/radius
		v := 0.5 + 0.5*(pts[i][1]-cz)/radius
		b.Pos = append(b.Pos, math3d.Vec3{X: float32(pts[i][0]), Y: float32(y0), Z: float32(pts[i][1])})
		b.Nrm = append(b.Nrm, math3d.Vec3{X: 0, Y: -1, Z: 0})
		b.Uv = append(b.Uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	}
	for i := range sides {
		next := (i + 1) % sides
		b.Idx = append(b.Idx, botCenter, botRing+uint32(i), botRing+uint32(next))
	}
}

// addFlatRing adds a thin raised annular ring on the XZ plane at y0..y0+h.
func (b *hlpdMeshBuilder) AddFlatRing(cx, y0, cz, rInner, rOuter, h float64, segs int, angleOffset float64) {
	if h < 1e-6 || rOuter <= rInner+1e-6 || segs < 6 {
		return
	}
	y1 := y0 + h
	for i := range segs {
		a0 := angleOffset + 2.0*math.Pi*float64(i)/float64(segs)
		a1 := angleOffset + 2.0*math.Pi*float64(i+1)/float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		in0 := [3]float64{cx + rInner*c0, y1, cz + rInner*s0}
		in1 := [3]float64{cx + rInner*c1, y1, cz + rInner*s1}
		out1 := [3]float64{cx + rOuter*c1, y1, cz + rOuter*s1}
		out0 := [3]float64{cx + rOuter*c0, y1, cz + rOuter*s0}

		arc := (rOuter - rInner)
		// Top (+Y)
		b.AddQuad(out0, out1, in1, in0, [3]float64{0, 1, 0}, arc, arc)

		// Outer vertical rim
		out0b := [3]float64{cx + rOuter*c0, y0, cz + rOuter*s0}
		out1b := [3]float64{cx + rOuter*c1, y0, cz + rOuter*s1}
		nOut := hlpdVecNorm([3]float64{c0 + c1, 0, s0 + s1})
		b.AddQuad(out1b, out0b, out0, out1, nOut, arc, h)

		// Inner vertical rim
		in0b := [3]float64{cx + rInner*c0, y0, cz + rInner*s0}
		in1b := [3]float64{cx + rInner*c1, y0, cz + rInner*s1}
		nIn := hlpdVecScale(nOut, -1)
		b.AddQuad(in0b, in1b, in1, in0, nIn, arc, h)
	}
}

func (b *hlpdMeshBuilder) AddCylinderBetween(a, c [3]float64, rA, rC float64, segs int, capA, capC bool) {
	dir := hlpdVecSub(c, a)
	length := hlpdVecLen(dir)
	if length < 1e-6 || (rA < 1e-6 && rC < 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	axis := hlpdVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(hlpdVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	u := hlpdVecNorm(hlpdVecCross(axis, ref))
	v := hlpdVecNorm(hlpdVecCross(axis, u))
	slope := (rA - rC) / length

	ptAt := func(origin [3]float64, rad, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return hlpdVecAdd(origin, hlpdVecAdd(hlpdVecScale(u, rad*ca), hlpdVecScale(v, rad*sa)))
	}
	nrmAt := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := hlpdVecAdd(hlpdVecScale(u, ca), hlpdVecScale(v, sa))
		return hlpdVecNorm(hlpdVecAdd(radial, hlpdVecScale(axis, slope)))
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
		b.Pos = append(b.Pos, hlpdToVec3(p00), hlpdToVec3(p10), hlpdToVec3(p11), hlpdToVec3(p01))
		b.Nrm = append(b.Nrm, hlpdToVec3(n0), hlpdToVec3(n1), hlpdToVec3(n1), hlpdToVec3(n0))
		b.Uv = append(b.Uv,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: float32(length)},
			math3d.Vec2{X: u0, Y: float32(length)},
		)
		b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
	}

	if capA && rA > 1e-6 {
		nNeg := hlpdVecScale(axis, -1)
		centerIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, hlpdToVec3(a))
		b.Nrm = append(b.Nrm, hlpdToVec3(nNeg))
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			b.Pos = append(b.Pos, hlpdToVec3(ptAt(a, rA, ang)))
			b.Nrm = append(b.Nrm, hlpdToVec3(nNeg))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(next), ringStart+uint32(i))
		}
	}
	if capC && rC > 1e-6 {
		centerIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, hlpdToVec3(c))
		b.Nrm = append(b.Nrm, hlpdToVec3(axis))
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			b.Pos = append(b.Pos, hlpdToVec3(ptAt(c, rC, ang)))
			b.Nrm = append(b.Nrm, hlpdToVec3(axis))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(i), ringStart+uint32(next))
		}
	}
}

func (b *hlpdMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, rings, segs int) {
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
			n := hlpdVecNorm([3]float64{nx / max(rx, 1e-6), ny / max(ry, 1e-6), nz / max(rz, 1e-6)})
			b.Pos = append(b.Pos, hlpdToVec3(p))
			b.Nrm = append(b.Nrm, hlpdToVec3(n))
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

func (b *hlpdMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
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
			n := hlpdVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = hlpdToVec3(n)
		}
	}
}

func (b *hlpdMeshBuilder) InternalAppendFrom(src *hlpdMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := hlpdVecAdd(offset, hlpdRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := hlpdVecNorm(hlpdRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, hlpdToVec3(pr))
		b.Nrm = append(b.Nrm, hlpdToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func hlpdAppendSet(dst, src *hlpdBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func hlpdSetBoundsY(bs *hlpdBuilderSet) (float64, float64) {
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

// hlpdAddObstructionBeacon places a compact aviation obstruction beacon with
// a flanged collar, glowing dome, and protective wire guard cage.
func hlpdAddObstructionBeacon(bs *hlpdBuilderSet, cx, y0, cz, scale float64, amber bool) {
	bs.darkSteel.AddCylinder(cx, y0, cz, 0.085*scale, 0.075*scale, 0.055*scale, 12, true, true)
	dome := &bs.beaconRed
	if amber {
		dome = &bs.beaconAmber
	}
	dome.AddCylinder(cx, y0+0.055*scale, cz, 0.058*scale, 0.054*scale, 0.085*scale, 12, false, false)
	dome.AddSphere([3]float64{cx, y0 + 0.14*scale, cz}, 0.054*scale, 0.048*scale, 0.054*scale, 6, 12)
	// Protective steel guard ring and vertical ribs.
	for i := range 4 {
		a := float64(i) * math.Pi * 0.5
		rx := cx + math.Cos(a)*0.072*scale
		rz := cz + math.Sin(a)*0.072*scale
		bs.galvSteel.AddCylinderBetween(
			[3]float64{rx, y0 + 0.045*scale, rz},
			[3]float64{cx + math.Cos(a)*0.055*scale, y0 + 0.19*scale, cz + math.Sin(a)*0.055*scale},
			0.008*scale, 0.008*scale, 6, true, true,
		)
	}
	bs.darkSteel.AddCylinder(cx, y0+0.185*scale, cz, 0.058*scale, 0.058*scale, 0.014*scale, 12, true, true)
}

// hlpdAddPerimeterLight places a low-profile helideck perimeter LED light pod.
func hlpdAddPerimeterLight(bs *hlpdBuilderSet, cx, y0, cz float64, amber bool) {
	bs.darkSteel.AddCylinder(cx, y0, cz, 0.13, 0.11, 0.045, 12, true, true)
	bs.yellow.AddCylinder(cx, y0+0.045, cz, 0.105, 0.095, 0.025, 12, false, true)
	lens := &bs.ledGreen
	if amber {
		lens = &bs.beaconAmber
	}
	lens.AddCylinder(cx, y0+0.070, cz, 0.072, 0.068, 0.042, 12, false, true)
	lens.AddSphere([3]float64{cx, y0 + 0.112, cz}, 0.068, 0.032, 0.068, 5, 12)
}

// BuildHelipad generates a deterministic procedural rooftop or military helicopter
// landing pad prop asset aligned flush to y = 0 with clean UVs, outward unit normals,
// tangents, and multi-material PBR slots.
func BuildHelipad(opts HelipadOptions) (*scenemodel.Built, HelipadReport, error) {
	norm, err := hlpdResolveOptions(opts)
	if err != nil {
		return nil, HelipadReport{}, err
	}

	rng := hlpdNewRNG(norm.seed)
	var bs hlpdBuilderSet

	switch norm.preset {
	case HelipadTypeLandingDeck:
		hlpdBuildLandingDeck(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case HelipadTypeWindsockMast:
		hlpdBuildWindsockMast(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case HelipadTypeFuelBowser:
		hlpdBuildFuelBowser(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case HelipadTypeFoamCannon:
		hlpdBuildFoamCannon(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case HelipadTypeBeaconArray:
		hlpdBuildBeaconArray(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case HelipadTypeControlKiosk:
		hlpdBuildControlKiosk(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case HelipadTypeSafetyNetRail:
		hlpdBuildSafetyNetRail(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case HelipadTypeRooftopHelipad:
		hlpdBuildRooftopHelipad(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := hlpdSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type hlpdSlot struct {
		name         string
		builder      *hlpdMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []hlpdSlot{
		{
			name:      "non_skid_deck",
			builder:   &bs.deck,
			color:     math3d.Vec4{X: pal.deckRGB[0], Y: pal.deckRGB[1], Z: pal.deckRGB[2], W: 1.0},
			roughness: pal.deckRough,
			metallic:  pal.deckMetal,
		},
		{
			name:      "aviation_yellow",
			builder:   &bs.yellow,
			color:     math3d.Vec4{X: pal.yellowRGB[0], Y: pal.yellowRGB[1], Z: pal.yellowRGB[2], W: 1.0},
			roughness: 0.36,
			metallic:  0.14,
		},
		{
			name:      "emblem_white",
			builder:   &bs.white,
			color:     math3d.Vec4{X: pal.whiteRGB[0], Y: pal.whiteRGB[1], Z: pal.whiteRGB[2], W: 1.0},
			roughness: 0.34,
			metallic:  0.06,
		},
		{
			name:      "galvanized_steel",
			builder:   &bs.galvSteel,
			color:     math3d.Vec4{X: pal.galvSteelRGB[0], Y: pal.galvSteelRGB[1], Z: pal.galvSteelRGB[2], W: 1.0},
			roughness: pal.galvSteelRough,
			metallic:  0.82,
		},
		{
			name:      "dark_steel",
			builder:   &bs.darkSteel,
			color:     math3d.Vec4{X: pal.darkSteelRGB[0], Y: pal.darkSteelRGB[1], Z: pal.darkSteelRGB[2], W: 1.0},
			roughness: 0.48,
			metallic:  0.68,
		},
		{
			name:      "windsock_orange",
			builder:   &bs.orange,
			color:     math3d.Vec4{X: pal.orangeRGB[0], Y: pal.orangeRGB[1], Z: pal.orangeRGB[2], W: 1.0},
			roughness: 0.72,
			metallic:  0.02,
		},
		{
			name:      "fire_red",
			builder:   &bs.fireRed,
			color:     math3d.Vec4{X: pal.fireRedRGB[0], Y: pal.fireRedRGB[1], Z: pal.fireRedRGB[2], W: 1.0},
			roughness: 0.30,
			metallic:  0.22,
		},
		{
			name:      "brushed_aluminum",
			builder:   &bs.aluminum,
			color:     math3d.Vec4{X: pal.aluminumRGB[0], Y: pal.aluminumRGB[1], Z: pal.aluminumRGB[2], W: 1.0},
			roughness: 0.28,
			metallic:  0.88,
		},
		{
			name:      "rubber_tire",
			builder:   &bs.rubber,
			color:     math3d.Vec4{X: pal.rubberRGB[0], Y: pal.rubberRGB[1], Z: pal.rubberRGB[2], W: 1.0},
			roughness: 0.90,
			metallic:  0.02,
		},
		{
			name:         "kiosk_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.44},
			roughness:    0.12,
			metallic:     0.05,
			transmission: 0.68,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "led_green",
			builder:   &bs.ledGreen,
			color:     math3d.Vec4{X: pal.ledGreenRGB[0], Y: pal.ledGreenRGB[1], Z: pal.ledGreenRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.ledGreenRGB[0] * pal.ledGain,
				Y: pal.ledGreenRGB[1] * pal.ledGain,
				Z: pal.ledGreenRGB[2] * pal.ledGain,
			},
		},
		{
			name:      "beacon_amber",
			builder:   &bs.beaconAmber,
			color:     math3d.Vec4{X: pal.beaconAmberRGB[0], Y: pal.beaconAmberRGB[1], Z: pal.beaconAmberRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.beaconAmberRGB[0] * pal.beaconGain,
				Y: pal.beaconAmberRGB[1] * pal.beaconGain,
				Z: pal.beaconAmberRGB[2] * pal.beaconGain,
			},
		},
		{
			name:      "beacon_red",
			builder:   &bs.beaconRed,
			color:     math3d.Vec4{X: pal.beaconRedRGB[0], Y: pal.beaconRedRGB[1], Z: pal.beaconRedRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.beaconRedRGB[0] * pal.beaconGain,
				Y: pal.beaconRedRGB[1] * pal.beaconGain,
				Z: pal.beaconRedRGB[2] * pal.beaconGain,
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
			return nil, HelipadReport{}, fmt.Errorf("scene: helipad %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, HelipadReport{}, fmt.Errorf("scene: helipad %q produced no geometry", norm.preset)
	}

	nodeName := "helipad_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, HelipadReport{}, err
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

	report := HelipadReport{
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
// Preset 1: landing-deck — Elevated octagonal H-pad deck on steel truss legs
// -----------------------------------------------------------------------------

func hlpdBuildLandingDeck(bs *hlpdBuilderSet, w, d, h float64, rng *hlpdRNG) {
	outerR := min(w, d) * 0.5 / math.Cos(math.Pi/8.0)
	// Keep outer apothem equal to min(w,d)*0.5 so bounding box aligns tightly.
	apothem := min(w, d) * 0.5
	deckThick := 0.28
	deckTop := h - 0.145 // Leave headroom for perimeter LED light pods
	deckBot := deckTop - deckThick
	legR := apothem * 0.78
	octOff := math.Pi / 8.0

	// 1. Central steel support hub and 8 perimeter truss legs with footplates.
	bs.darkSteel.AddCylinder(0, 0, 0, 0.72, 0.72, 0.12, 8, true, true)
	bs.galvSteel.AddCylinder(0, 0.12, 0, 0.42, 0.48, deckBot-0.12, 8, true, true)

	legPts := make([][2]float64, 8)
	for i := range 8 {
		a := octOff + float64(i)*math.Pi/4.0
		lx := math.Cos(a) * legR
		lz := math.Sin(a) * legR
		legPts[i] = [2]float64{lx, lz}

		// Bolted steel footplate at y = 0.
		bs.darkSteel.AddBox(lx-0.34, 0, lz-0.34, lx+0.34, 0.08, lz+0.34)
		// Vertical steel column.
		bs.galvSteel.AddCylinder(lx, 0.08, lz, 0.16, 0.16, deckBot-0.08, 10, true, true)
		// Radial under-deck I-beam girder from center hub out past column to deck edge.
		ex := math.Cos(a) * (outerR * 0.96)
		ez := math.Sin(a) * (outerR * 0.96)
		bs.darkSteel.AddCylinderBetween(
			[3]float64{0, deckBot - 0.14, 0},
			[3]float64{ex, deckBot - 0.10, ez},
			0.11, 0.09, 8, true, true,
		)
		// Diagonal knee brace from column base to radial girder.
		bs.galvSteel.AddCylinderBetween(
			[3]float64{lx, 0.20, lz},
			[3]float64{lx * 0.55, deckBot - 0.12, lz * 0.55},
			0.055, 0.055, 8, true, true,
		)
	}

	// Perimeter ring beams and X-bracing struts between adjacent legs.
	for i := range 8 {
		j := (i + 1) % 8
		pA := legPts[i]
		pB := legPts[j]
		// Upper perimeter chord beam.
		bs.darkSteel.AddCylinderBetween(
			[3]float64{pA[0], deckBot - 0.14, pA[1]},
			[3]float64{pB[0], deckBot - 0.14, pB[1]},
			0.095, 0.095, 8, true, true,
		)
		// Lower tie strut and X-brace.
		bs.galvSteel.AddCylinderBetween(
			[3]float64{pA[0], 0.22, pA[1]},
			[3]float64{pB[0], deckBot - 0.18, pB[1]},
			0.048, 0.048, 6, true, true,
		)
		bs.galvSteel.AddCylinderBetween(
			[3]float64{pB[0], 0.22, pB[1]},
			[3]float64{pA[0], deckBot - 0.18, pA[1]},
			0.048, 0.048, 6, true, true,
		)
	}

	// 2. Main octagonal non-skid landing deck slab & galvanized coaming rim.
	bs.galvSteel.addPolygonPrism(0, deckBot, 0, outerR, deckThick*0.42, 8, octOff)
	bs.deck.addPolygonPrism(0, deckBot+deckThick*0.42, 0, outerR*0.992, deckThick*0.58, 8, octOff)

	// Drainage gutter curb around the octagonal perimeter.
	bs.galvSteel.AddFlatRing(0, deckTop-0.02, 0, outerR*0.945, outerR*0.995, 0.045, 8, octOff)

	// 3. Painted aviation markings on deck top (+Y).
	markY := deckTop + 0.002
	// Outer octagonal TLOF yellow border ring.
	bs.yellow.AddFlatRing(0, markY, 0, apothem*0.84, apothem*0.90, 0.012, 8, octOff)
	// Inner circular aiming / touchdown circle.
	bs.yellow.AddFlatRing(0, markY, 0, apothem*0.54, apothem*0.62, 0.012, 32, 0)

	// Large crisp white H-emblem at pad center.
	hScale := apothem * 0.36
	barW := hScale * 0.24
	crossH := hScale * 0.24
	// Left vertical bar
	bs.white.AddBox(-hScale*0.62-barW*0.5, markY, -hScale, -hScale*0.62+barW*0.5, markY+0.014, hScale)
	// Right vertical bar
	bs.white.AddBox(hScale*0.62-barW*0.5, markY, -hScale, hScale*0.62+barW*0.5, markY+0.014, hScale)
	// Center crossbar
	bs.white.AddBox(-hScale*0.62+barW*0.4, markY, -crossH*0.5, hScale*0.62-barW*0.4, markY+0.014, crossH*0.5)

	// 4. Perimeter green TLOF LED lights at the 8 octagonal vertices + 4 amber approach lights.
	lightR := outerR * 0.93
	for i := range 8 {
		a := octOff + float64(i)*math.Pi/4.0
		lx := math.Cos(a) * lightR
		lz := math.Sin(a) * lightR
		hlpdAddPerimeterLight(bs, lx, deckTop+0.005, lz, false)
	}
	// Four amber approach alignment lights along the +Z and -Z approach edges.
	for _, zSign := range []float64{-1, 1} {
		for _, xOff := range []float64{-apothem * 0.26, apothem * 0.26} {
			hlpdAddPerimeterLight(bs, xOff, deckTop+0.005, zSign*(apothem*0.92), true)
		}
	}

	// 5. Compact steel access stair / ladder stub on the -Z side with yellow handrails.
	stairZ := -apothem + 0.05
	stairW := 1.15
	jitter := rng.RangeF(-0.08, 0.08)
	steps := 5
	for i := range steps {
		t := float64(i+1) / float64(steps+1)
		sy := deckTop * t
		sz := stairZ - (1.0-t)*0.70
		bs.galvSteel.AddBox(jitter-stairW*0.5, sy-0.03, sz-0.14, jitter+stairW*0.5, sy, sz+0.14)
	}
	// Side stringers and yellow grab rails.
	for _, side := range []float64{-1, 1} {
		sx := jitter + side*stairW*0.5
		bs.darkSteel.AddCylinderBetween(
			[3]float64{sx, 0.04, stairZ - 0.72},
			[3]float64{sx, deckTop - 0.05, stairZ},
			0.038, 0.038, 6, true, true,
		)
		bs.yellow.AddCylinderBetween(
			[3]float64{sx, 0.92, stairZ - 0.72},
			[3]float64{sx, deckTop + 0.24, stairZ},
			0.026, 0.026, 6, true, true,
		)
		bs.yellow.AddCylinder(sx, 0.04, stairZ-0.72, 0.026, 0.026, 0.88, 6, true, true)
	}
}

// -----------------------------------------------------------------------------
// Preset 2: windsock-mast — Aviation windsock mast with striped fabric cone
// -----------------------------------------------------------------------------

func hlpdBuildWindsockMast(bs *hlpdBuilderSet, w, d, h float64, rng *hlpdRNG) {
	// Grounded octagonal concrete/steel anchor plinth at y = 0.
	bs.darkSteel.addPolygonPrism(0, 0, 0, 0.44, 0.14, 8, math.Pi/8.0)
	bs.galvSteel.AddCylinder(0, 0.14, 0, 0.34, 0.34, 0.045, 16, true, true)
	// Four anchor bolts and triangular gusset fins.
	for i := range 4 {
		a := math.Pi*0.25 + float64(i)*math.Pi*0.5
		bx, bz := math.Cos(a)*0.27, math.Sin(a)*0.27
		bs.aluminum.AddCylinder(bx, 0.185, bz, 0.024, 0.024, 0.035, 6, true, true)
		bs.galvSteel.AddCylinderBetween(
			[3]float64{math.Cos(a) * 0.24, 0.18, math.Sin(a) * 0.24},
			[3]float64{math.Cos(a) * 0.09, 0.56, math.Sin(a) * 0.09},
			0.022, 0.022, 6, true, true,
		)
	}

	// Main tapered galvanized steel mast pole.
	mastH := h - 0.32
	bs.galvSteel.AddCylinder(0, 0.185, 0, 0.095, 0.052, mastH-0.185, 16, true, true)

	// Frangible breakaway collar & mid-mast warning stripes.
	bs.yellow.AddCylinder(0, 0.52, 0, 0.102, 0.100, 0.24, 16, false, false)
	bs.orange.AddCylinder(0, 0.76, 0, 0.100, 0.098, 0.24, 16, false, false)

	// Weatherproof power junction box & green power indicator LED near base.
	bs.darkSteel.AddBox(-0.18, 1.05, 0.06, 0.18, 1.48, 0.24)
	bs.ledGreen.AddSphere([3]float64{0.10, 1.38, 0.245}, 0.018, 0.018, 0.014, 5, 8)

	// Climbing service rungs on the -X/+X sides.
	for i := range 6 {
		ry := 1.75 + float64(i)*0.45
		side := 1.0
		if i%2 == 1 {
			side = -1.0
		}
		bs.darkSteel.AddCylinderBetween(
			[3]float64{0, ry, 0},
			[3]float64{side * 0.22, ry, 0},
			0.014, 0.014, 6, true, true,
		)
	}

	// Top masthead cross-arm with twin windsock floodlights.
	armY := mastH - 0.12
	bs.darkSteel.AddCylinder(0, armY-0.06, 0, 0.072, 0.072, 0.12, 12, true, true)
	for _, zSide := range []float64{-1, 1} {
		lx := 0.22
		lz := zSide * 0.28
		bs.galvSteel.AddCylinderBetween([3]float64{0, armY, 0}, [3]float64{lx, armY + 0.06, lz}, 0.016, 0.016, 6, true, true)
		bs.darkSteel.AddRotatedBox([3]float64{lx + 0.05, armY + 0.04, lz}, [3]float64{0.14, 0.10, 0.12}, 0, 0, -0.35)
		bs.beaconAmber.AddRotatedBox([3]float64{lx + 0.11, armY + 0.01, lz}, [3]float64{0.03, 0.08, 0.10}, 0, 0, -0.35)
	}

	// Top red aviation obstruction beacon on mast tip.
	hlpdAddObstructionBeacon(bs, 0, mastH, 0, 1.15, false)

	// Swivel pivot arm & circular metal throat hoop holding the striped windsock cone.
	swivelY := mastH - 0.56
	windYaw := rng.RangeF(-0.22, 0.22)
	droop := rng.RangeF(0.10, 0.22)
	dirX := math.Cos(windYaw)
	dirZ := math.Sin(windYaw)

	hoopCenter := [3]float64{dirX * 0.34, swivelY, dirZ * 0.34}
	bs.galvSteel.AddCylinderBetween([3]float64{0, swivelY, 0}, hoopCenter, 0.022, 0.022, 8, true, true)
	// Four wire stays connecting swivel hub to windsock throat hoop.
	throatR := 0.27
	tailR := 0.105
	sockLen := max(1.45, w*0.72)
	for i := range 4 {
		a := float64(i) * math.Pi * 0.5
		hy := hoopCenter[1] + math.Cos(a)*throatR
		hzOff := math.Sin(a) * throatR
		hx := hoopCenter[0] - dirZ*hzOff
		hz := hoopCenter[2] + dirX*hzOff
		bs.galvSteel.AddCylinderBetween([3]float64{dirX * 0.08, swivelY, dirZ * 0.08}, [3]float64{hx, hy, hz}, 0.009, 0.009, 6, true, true)
	}
	// Metal throat hoop ring.
	from := len(bs.aluminum.Idx)
	bs.aluminum.AddCylinderBetween(
		[3]float64{hoopCenter[0] - dirX*0.02, hoopCenter[1], hoopCenter[2] - dirZ*0.02},
		[3]float64{hoopCenter[0] + dirX*0.02, hoopCenter[1], hoopCenter[2] + dirZ*0.02},
		throatR, throatR, 16, false, false,
	)
	authorwinding.Thicken(&bs.aluminum.Pos, &bs.aluminum.Nrm, &bs.aluminum.Uv, &bs.aluminum.Idx, from, 0.012)

	// Five alternating high-visibility orange and white fabric cone segments with gentle wind droop.
	const stripes = 5
	for i := range stripes {
		t0 := float64(i) / float64(stripes)
		t1 := float64(i+1) / float64(stripes)
		r0 := throatR + (tailR-throatR)*t0
		r1 := throatR + (tailR-throatR)*t1
		p0 := [3]float64{
			hoopCenter[0] + dirX*(sockLen*t0),
			hoopCenter[1] - droop*t0*t0*sockLen,
			hoopCenter[2] + dirZ*(sockLen*t0),
		}
		p1 := [3]float64{
			hoopCenter[0] + dirX*(sockLen*t1),
			hoopCenter[1] - droop*t1*t1*sockLen,
			hoopCenter[2] + dirZ*(sockLen*t1),
		}
		dst := &bs.orange
		if i%2 == 1 {
			dst = &bs.white
		}
		from := len(dst.Idx)
		dst.AddCylinderBetween(p0, p1, r0, r1, 16, false, false)
		authorwinding.Thicken(&dst.Pos, &dst.Nrm, &dst.Uv, &dst.Idx, from, 0.006)
	}
	_ = d
}

// -----------------------------------------------------------------------------
// Preset 3: fuel-bowser — Mobile aviation Jet-A1 refueling cart
// -----------------------------------------------------------------------------

func hlpdBuildFuelBowser(bs *hlpdBuilderSet, w, d, h float64, rng *hlpdRNG) {
	wheelR := 0.28
	wheelW := 0.14
	axleY := wheelR
	chassisY := wheelR + 0.14
	chassisH := 0.10
	bodyLen := w * 0.72
	bodyW := d * 0.78

	// 1. Heavy steel chassis frame & twin axles.
	bs.darkSteel.AddBox(-bodyLen*0.5, chassisY, -bodyW*0.44, bodyLen*0.5, chassisY+chassisH, bodyW*0.44)
	bs.yellow.AddBox(-bodyLen*0.5-0.04, chassisY, -bodyW*0.48, -bodyLen*0.5, chassisY+chassisH+0.02, bodyW*0.48)
	bs.yellow.AddBox(bodyLen*0.5, chassisY, -bodyW*0.48, bodyLen*0.5+0.04, chassisY+chassisH+0.02, bodyW*0.48)

	axleXs := []float64{-bodyLen * 0.32, bodyLen * 0.32}
	for _, ax := range axleXs {
		bs.darkSteel.AddCylinderBetween(
			[3]float64{ax, axleY, -bodyW*0.5 - wheelW*0.3},
			[3]float64{ax, axleY, bodyW*0.5 + wheelW*0.3},
			0.036, 0.036, 10, true, true,
		)
		// Pneumatic rubber tires and brushed-aluminum hubs.
		for _, zSide := range []float64{-1, 1} {
			zIn := zSide * (bodyW * 0.48)
			zOut := zSide * (bodyW*0.48 + wheelW)
			bs.rubber.AddCylinderBetween([3]float64{ax, axleY, zIn}, [3]float64{ax, axleY, zOut}, wheelR, wheelR, 18, true, true)
			bs.aluminum.AddCylinderBetween(
				[3]float64{ax, axleY, zIn - zSide*0.008},
				[3]float64{ax, axleY, zOut + zSide*0.008},
				wheelR*0.48, wheelR*0.48, 12, true, true,
			)
		}
	}

	// 2. Front triangular tow-bar hitch (+X side).
	towTipX := bodyLen*0.5 + 0.52
	bs.darkSteel.AddCylinderBetween([3]float64{bodyLen * 0.48, chassisY + 0.03, -0.26}, [3]float64{towTipX, chassisY + 0.02, 0}, 0.028, 0.028, 8, true, true)
	bs.darkSteel.AddCylinderBetween([3]float64{bodyLen * 0.48, chassisY + 0.03, 0.26}, [3]float64{towTipX, chassisY + 0.02, 0}, 0.028, 0.028, 8, true, true)
	bs.yellow.AddCylinder(towTipX+0.04, chassisY-0.01, 0, 0.065, 0.065, 0.045, 12, true, true)

	// 3. Horizontal cylindrical brushed-aluminum Jet-A1 tank with domed ends.
	tankR := min(bodyW*0.44, (h-chassisY-0.36)*0.52)
	tankCY := chassisY + chassisH + tankR + 0.06
	tankX0 := -bodyLen * 0.16
	tankX1 := bodyLen * 0.44
	// Twin steel saddle cradles.
	for _, sx := range []float64{tankX0 + 0.22, tankX1 - 0.22} {
		bs.darkSteel.AddBox(sx-0.08, chassisY+chassisH, -tankR*0.82, sx+0.08, tankCY-tankR*0.25, tankR*0.82)
	}
	bs.aluminum.AddCylinderBetween([3]float64{tankX0, tankCY, 0}, [3]float64{tankX1, tankCY, 0}, tankR, tankR, 20, true, true)
	bs.aluminum.AddSphere([3]float64{tankX0, tankCY, 0}, tankR*0.28, tankR*0.98, tankR*0.98, 8, 16)
	bs.aluminum.AddSphere([3]float64{tankX1, tankCY, 0}, tankR*0.28, tankR*0.98, tankR*0.98, 8, 16)

	// High-visibility aviation yellow Jet-A1 stripe band around tank center.
	midX := 0.5 * (tankX0 + tankX1)
	bs.yellow.AddCylinderBetween([3]float64{midX - 0.16, tankCY, 0}, [3]float64{midX + 0.16, tankCY, 0}, tankR*1.015, tankR*1.015, 20, false, false)

	// Top manway hatch & pressure relief vent.
	bs.darkSteel.AddCylinder(midX, tankCY+tankR-0.02, 0, 0.16, 0.15, 0.10, 14, true, true)
	bs.galvSteel.AddCylinder(midX+0.24, tankCY+tankR-0.02, 0, 0.04, 0.04, 0.14, 10, true, true)

	// 4. Rear pumping, filtration, and metering cabinet (-X side).
	cabX0 := -bodyLen * 0.48
	cabX1 := tankX0 - 0.14
	cabTop := tankCY + tankR*0.86
	bs.fireRed.AddBox(cabX0, chassisY+chassisH, -bodyW*0.42, cabX1, cabTop, bodyW*0.42)
	// Flow meter panel & LED status lights.
	bs.aluminum.AddBox(cabX0-0.02, cabTop-0.36, -0.24, cabX0+0.01, cabTop-0.08, 0.24)
	bs.ledGreen.AddSphere([3]float64{cabX0 - 0.025, cabTop - 0.14, -0.14}, 0.020, 0.020, 0.020, 5, 8)
	bs.beaconAmber.AddSphere([3]float64{cabX0 - 0.025, cabTop - 0.14, 0.14}, 0.020, 0.020, 0.020, 5, 8)

	// 5. Side-mounted hose reel wound with rubber fuel hose and aluminum refueling nozzle.
	reelZ := bodyW*0.42 + 0.12
	reelX := 0.5 * (cabX0 + cabX1)
	reelY := chassisY + chassisH + 0.40
	bs.galvSteel.AddCylinderBetween([3]float64{reelX, reelY, reelZ - 0.08}, [3]float64{reelX, reelY, reelZ - 0.05}, 0.24, 0.24, 16, true, true)
	bs.galvSteel.AddCylinderBetween([3]float64{reelX, reelY, reelZ + 0.05}, [3]float64{reelX, reelY, reelZ + 0.08}, 0.24, 0.24, 16, true, true)
	bs.rubber.AddCylinderBetween([3]float64{reelX, reelY, reelZ - 0.05}, [3]float64{reelX, reelY, reelZ + 0.05}, 0.20, 0.20, 16, true, true)
	// Refueling nozzle docked on bracket.
	bs.aluminum.AddCylinderBetween([3]float64{reelX + 0.20, reelY - 0.08, reelZ + 0.04}, [3]float64{reelX + 0.20, reelY + 0.16, reelZ + 0.04}, 0.028, 0.018, 8, true, true)

	// Opposite-side fire extinguisher canister.
	extZ := -bodyW*0.42 - 0.09
	bs.fireRed.AddCylinder(midX-0.10, chassisY+chassisH+0.08, extZ, 0.075, 0.075, 0.44, 12, true, true)
	bs.darkSteel.AddCylinder(midX-0.10, chassisY+chassisH+0.52, extZ, 0.030, 0.024, 0.08, 8, true, true)

	// 6. Top amber aviation warning beacon on rear cabinet.
	beaconOffset := rng.RangeF(-0.04, 0.04)
	bs.galvSteel.AddCylinder(cabX0+0.12, cabTop, beaconOffset, 0.024, 0.024, 0.18, 8, true, true)
	hlpdAddObstructionBeacon(bs, cabX0+0.12, cabTop+0.18, beaconOffset, 0.85, true)
}

// -----------------------------------------------------------------------------
// Preset 4: foam-cannon — Fixed helideck AFFF foam fire monitor turret
// -----------------------------------------------------------------------------

func hlpdBuildFoamCannon(bs *hlpdBuilderSet, w, d, h float64, rng *hlpdRNG) {
	// 1. Bolted octagonal steel plinth grounded at y = 0.
	baseR := min(w, d) * 0.34
	bs.darkSteel.addPolygonPrism(0, 0, 0, baseR, 0.12, 8, math.Pi/8.0)
	bs.galvSteel.AddCylinder(0, 0.12, 0, baseR*0.76, baseR*0.76, 0.04, 16, true, true)
	for i := range 6 {
		a := float64(i) * math.Pi / 3.0
		bs.aluminum.AddCylinder(math.Cos(a)*baseR*0.62, 0.16, math.Sin(a)*baseR*0.62, 0.022, 0.022, 0.032, 6, true, true)
	}

	// 2. Vertical flanged fire-red riser supply pipe & yellow gate-valve handwheel.
	riserH := h * 0.48
	bs.fireRed.AddCylinder(0, 0.16, 0, 0.115, 0.115, riserH, 16, true, true)
	// Mid-riser bolted flange.
	bs.darkSteel.AddCylinder(0, 0.16+riserH*0.48, 0, 0.165, 0.165, 0.055, 16, true, true)
	// Side gate-valve stem and yellow spoked handwheel (-X side).
	valveY := 0.16 + riserH*0.36
	bs.darkSteel.AddCylinderBetween([3]float64{0, valveY, 0}, [3]float64{-0.28, valveY, 0}, 0.036, 0.036, 10, true, true)
	bs.yellow.AddCylinderBetween([3]float64{-0.27, valveY, 0}, [3]float64{-0.31, valveY, 0}, 0.16, 0.16, 16, true, true)
	// Pressure gauge dial on +X side.
	bs.aluminum.AddCylinderBetween([3]float64{0.11, valveY + 0.14, 0}, [3]float64{0.20, valveY + 0.14, 0}, 0.055, 0.055, 12, true, true)

	// 3. Swivel turret manifold with twin gooseneck elbows and elevation gear quadrant.
	turretY := 0.16 + riserH
	bs.darkSteel.AddCylinder(0, turretY, 0, 0.145, 0.145, 0.10, 16, true, true)
	yaw := rng.RangeF(-0.28, 0.28)
	elev := rng.RangeF(0.24, 0.40)

	rotY := func(p [3]float64) [3]float64 {
		return hlpdRotEuler(p, 0, yaw, 0)
	}
	pivot := [3]float64{0, turretY + 0.32, 0}

	// Twin side gooseneck pipes feeding the swivel elevation trunnion.
	for _, side := range []float64{-1, 1} {
		p0 := rotY([3]float64{side * 0.06, turretY + 0.08, 0})
		p1 := rotY([3]float64{side * 0.22, turretY + 0.18, 0})
		p2 := rotY([3]float64{side * 0.22, turretY + 0.32, 0})
		p3 := rotY([3]float64{side * 0.08, turretY + 0.32, 0})
		bs.fireRed.AddCylinderBetween(p0, p1, 0.062, 0.058, 10, true, true)
		bs.fireRed.AddCylinderBetween(p1, p2, 0.058, 0.058, 10, true, true)
		bs.fireRed.AddCylinderBetween(p2, p3, 0.058, 0.062, 10, true, true)
		bs.fireRed.AddSphere(p1, 0.062, 0.062, 0.062, 6, 10)
		bs.fireRed.AddSphere(p2, 0.062, 0.062, 0.062, 6, 10)
	}
	// Central trunnion hub.
	bs.fireRed.AddSphere(pivot, 0.115, 0.115, 0.115, 8, 14)

	// 4. Long aspirating brushed-aluminum foam cannon barrel aimed upward & forward (+Z).
	aimDir := rotY([3]float64{0, math.Sin(elev), math.Cos(elev)})
	barrelLen := max(0.88, d*0.58)
	bStart := hlpdVecAdd(pivot, hlpdVecScale(aimDir, 0.06))
	bMid := hlpdVecAdd(pivot, hlpdVecScale(aimDir, barrelLen*0.72))
	bTip := hlpdVecAdd(pivot, hlpdVecScale(aimDir, barrelLen))

	bs.aluminum.AddCylinderBetween(bStart, bMid, 0.082, 0.068, 16, true, true)
	bs.aluminum.AddCylinderBetween(bMid, bTip, 0.068, 0.095, 16, false, true)
	// High-vis yellow collar band near nozzle tip.
	bBand0 := hlpdVecAdd(pivot, hlpdVecScale(aimDir, barrelLen*0.76))
	bBand1 := hlpdVecAdd(pivot, hlpdVecScale(aimDir, barrelLen*0.86))
	bs.yellow.AddCylinderBetween(bBand0, bBand1, 0.080, 0.086, 16, false, false)

	// Rear manual tiller handle & rubber grip.
	tillerEnd := hlpdVecAdd(pivot, hlpdVecScale(aimDir, -0.44))
	tillerGrip := hlpdVecAdd(tillerEnd, [3]float64{0, 0.14, 0})
	bs.galvSteel.AddCylinderBetween(pivot, tillerEnd, 0.022, 0.020, 8, true, true)
	bs.rubber.AddCylinderBetween(tillerEnd, tillerGrip, 0.026, 0.026, 8, true, true)

	// 5. Adjacent fire-station actuator pedestal with red alarm strobe & green ready LED.
	pedX, pedZ := 0.46, -0.30
	bs.darkSteel.AddBox(pedX-0.14, 0, pedZ-0.14, pedX+0.14, 0.06, pedZ+0.14)
	bs.galvSteel.AddCylinder(pedX, 0.06, pedZ, 0.042, 0.042, 0.96, 10, true, true)
	bs.fireRed.AddBox(pedX-0.14, 0.88, pedZ-0.12, pedX+0.14, 1.24, pedZ+0.12)
	bs.ledGreen.AddSphere([3]float64{pedX, 1.14, pedZ + 0.125}, 0.020, 0.020, 0.015, 5, 8)
	hlpdAddObstructionBeacon(bs, pedX, 1.24, pedZ, 0.85, false)
}

// -----------------------------------------------------------------------------
// Preset 5: beacon-array — Helipad approach & HAPI perimeter light array bar
// -----------------------------------------------------------------------------

func hlpdBuildBeaconArray(bs *hlpdBuilderSet, w, d, h float64, rng *hlpdRNG) {
	hw := w * 0.5
	hd := d * 0.5
	barY := h * 0.54

	// 1. Grounded steel mounting sled & 3 bolted anchor feet.
	footXs := []float64{-hw + 0.34, 0, hw - 0.34}
	for _, fx := range footXs {
		bs.darkSteel.AddBox(fx-0.22, 0, -hd*0.68, fx+0.22, 0.07, hd*0.68)
		bs.galvSteel.AddCylinder(fx, 0.07, -0.16, 0.036, 0.036, barY-0.07, 8, true, true)
		bs.galvSteel.AddCylinder(fx, 0.07, 0.16, 0.036, 0.036, barY-0.07, 8, true, true)
		// Diagonal stabilizer brace.
		bs.galvSteel.AddCylinderBetween([3]float64{fx, 0.07, -hd * 0.56}, [3]float64{fx, barY - 0.05, -0.16}, 0.022, 0.022, 6, true, true)
		bs.galvSteel.AddCylinderBetween([3]float64{fx, 0.07, hd * 0.56}, [3]float64{fx, barY - 0.05, 0.16}, 0.022, 0.022, 6, true, true)
	}

	// Longitudinal horizontal truss rails and yellow hazard bumper bar.
	bs.galvSteel.AddBox(-hw+0.12, barY-0.05, -0.20, hw-0.12, barY+0.05, -0.12)
	bs.galvSteel.AddBox(-hw+0.12, barY-0.05, 0.12, hw-0.12, barY+0.05, 0.20)
	bs.yellow.AddBox(-hw+0.06, 0.16, hd*0.56, hw-0.06, 0.28, hd*0.66)

	// 2. Four precision-angled optical projector housings along the truss bar.
	pitchTilt := rng.RangeF(-0.14, -0.06)
	unitXs := []float64{-hw * 0.66, -hw * 0.22, hw * 0.22, hw * 0.66}
	for i, ux := range unitXs {
		// Mounting yoke.
		bs.darkSteel.AddBox(ux-0.18, barY+0.05, -0.18, ux+0.18, barY+0.12, 0.18)
		// Main projector housing with sun-visor hood.
		cy := barY + 0.28
		bs.darkSteel.AddRotatedBox([3]float64{ux, cy, 0}, [3]float64{0.42, 0.30, 0.44}, pitchTilt, 0, 0)
		// Top sun-visor overhang (+Z face).
		bs.yellow.AddRotatedBox([3]float64{ux, cy + 0.16, 0.18}, [3]float64{0.44, 0.03, 0.24}, pitchTilt, 0, 0)
		// Rear aluminum heatsink fins.
		for f := -2; f <= 2; f++ {
			bs.aluminum.AddRotatedBox([3]float64{ux + float64(f)*0.07, cy, -0.24}, [3]float64{0.02, 0.24, 0.06}, pitchTilt, 0, 0)
		}
		// Emissive optical lens (+Z face): outer pair green, inner pair amber.
		lens := &bs.beaconAmber
		if i == 0 || i == 3 {
			lens = &bs.ledGreen
		}
		lens.AddRotatedBox([3]float64{ux, cy, 0.23}, [3]float64{0.32, 0.20, 0.035}, pitchTilt, 0, 0)
	}

	// 3. End-mounted red obstruction strobe on a short frangible mast (+X end).
	postX := hw - 0.18
	bs.galvSteel.AddCylinder(postX, barY+0.05, 0, 0.028, 0.026, h-barY-0.28, 8, true, true)
	hlpdAddObstructionBeacon(bs, postX, h-0.23, 0, 0.95, false)

	// 4. Weatherproof control junction box & armored cable conduit (-X end).
	bs.darkSteel.AddBox(-hw+0.10, 0.08, -0.26, -hw+0.44, 0.48, 0.18)
	bs.rubber.AddCylinderBetween([3]float64{-hw + 0.44, 0.28, 0}, [3]float64{hw - 0.18, barY, 0}, 0.022, 0.022, 8, true, true)
}

// -----------------------------------------------------------------------------
// Preset 6: control-kiosk — Rooftop helipad radio control & flight-ops shelter
// -----------------------------------------------------------------------------

func hlpdBuildControlKiosk(bs *hlpdBuilderSet, w, d, h float64, rng *hlpdRNG) {
	hw, hd := w*0.5, d*0.5
	skidH := 0.16
	cabinH := h * 0.74
	wallBot := skidH
	sillY := wallBot + cabinH*0.42
	lintelY := wallBot + cabinH*0.88
	roofY := wallBot + cabinH

	// 1. Heavy steel skid base with yellow corner lifting lugs grounded at y = 0.
	bs.darkSteel.AddBox(-hw, 0, -hd, hw, skidH, hd)
	for _, xs := range []float64{-1, 1} {
		for _, zs := range []float64{-1, 1} {
			bs.yellow.AddBox(xs*(hw-0.18), 0.02, zs*(hd-0.18), xs*(hw+0.04), skidH+0.04, zs*(hd+0.04))
		}
	}

	// 2. Insulated lower cabin walls & corner structural steel posts.
	inW := hw - 0.10
	inD := hd - 0.10
	bs.galvSteel.AddBox(-inW, wallBot, -inD, inW, sillY, inD)
	// Rear solid wall (-Z) full height up to roof.
	bs.galvSteel.AddBox(-inW, sillY, -inD, inW, roofY, -inD+0.14)

	// Corner vertical structural posts.
	for _, xs := range []float64{-1, 1} {
		for _, zs := range []float64{-1, 1} {
			bs.darkSteel.AddBox(xs*inW-0.08, wallBot, zs*inD-0.08, xs*inW+0.08, roofY, zs*inD+0.08)
		}
	}
	// Window sill & header fascia trim.
	bs.darkSteel.AddBox(-inW-0.03, sillY-0.04, -inD-0.03, inW+0.03, sillY+0.04, inD+0.03)
	bs.darkSteel.AddBox(-inW-0.03, lintelY, -inD-0.03, inW+0.03, roofY, inD+0.03)

	// 3. Translucent AlphaBlend wrap-around observation glass (front +Z and both sides ±X).
	// Front panoramic window (+Z) with center mullion.
	bs.glass.AddBox(-inW+0.10, sillY+0.04, inD-0.03, inW-0.10, lintelY, inD+0.01)
	bs.darkSteel.AddBox(-0.035, sillY+0.04, inD-0.04, 0.035, lintelY, inD+0.03)
	// Left (-X) window.
	bs.glass.AddBox(-inW-0.01, sillY+0.04, -inD+0.20, -inW+0.03, lintelY, inD-0.10)
	// Right (+X) side steel access door with porthole window and aluminum handle.
	bs.darkSteel.AddBox(inW-0.02, wallBot+0.02, -0.42, inW+0.05, lintelY+0.04, 0.42)
	bs.glass.AddBox(inW+0.01, sillY+0.12, -0.26, inW+0.06, lintelY-0.10, 0.26)
	bs.aluminum.AddBox(inW+0.05, wallBot+0.92, 0.24, inW+0.10, wallBot+1.06, 0.30)

	// 4. Interior radio operator desk & glowing radar/comms displays visible through glass.
	bs.darkSteel.AddBox(-inW+0.20, wallBot+0.02, inD-0.78, inW-0.20, wallBot+0.82, inD-0.16)
	bs.darkSteel.AddRotatedBox([3]float64{-0.42, wallBot + 1.02, inD - 0.34}, [3]float64{0.54, 0.32, 0.08}, -0.18, 0, 0)
	bs.ledGreen.AddRotatedBox([3]float64{-0.42, wallBot + 1.02, inD - 0.38}, [3]float64{0.44, 0.22, 0.02}, -0.18, 0, 0)
	bs.darkSteel.AddRotatedBox([3]float64{0.42, wallBot + 1.02, inD - 0.34}, [3]float64{0.46, 0.28, 0.08}, -0.18, 0, 0)
	bs.beaconAmber.AddRotatedBox([3]float64{0.42, wallBot + 1.02, inD - 0.38}, [3]float64{0.36, 0.18, 0.02}, -0.18, 0, 0)

	// Rear HVAC condenser unit (-Z wall).
	bs.aluminum.AddBox(-0.52, wallBot+0.36, -inD-0.34, 0.52, wallBot+1.04, -inD)
	bs.darkSteel.AddBox(-0.42, wallBot+0.46, -inD-0.36, 0.42, wallBot+0.94, -inD-0.33)

	// 5. Overhanging brushed-aluminum sun-visor roof with aviation yellow fascia trim.
	bs.aluminum.AddBox(-hw-0.18, roofY, -hd-0.14, hw+0.18, roofY+0.16, hd+0.28)
	bs.yellow.AddBox(-hw-0.20, roofY+0.02, hd+0.25, hw+0.20, roofY+0.14, hd+0.30)

	// 6. Rooftop comms equipment: white radar radome, VHF whip antenna, and red obstruction beacon.
	roofTop := roofY + 0.16
	domeX := rng.RangeF(-0.48, -0.24)
	bs.darkSteel.AddCylinder(domeX, roofTop, -0.15, 0.28, 0.26, 0.12, 14, true, true)
	bs.white.AddSphere([3]float64{domeX, roofTop + 0.28, -0.15}, 0.27, 0.22, 0.27, 8, 16)

	// VHF whip antenna.
	antX := 0.56
	bs.darkSteel.AddCylinder(antX, roofTop, -0.35, 0.05, 0.04, 0.08, 8, true, true)
	bs.galvSteel.AddCylinder(antX, roofTop+0.08, -0.35, 0.014, 0.006, h-roofTop-0.10, 8, true, true)

	// Red obstruction beacon on front-right roof corner.
	bs.galvSteel.AddCylinder(hw-0.28, roofTop, hd-0.28, 0.024, 0.024, 0.24, 8, true, true)
	hlpdAddObstructionBeacon(bs, hw-0.28, roofTop+0.24, hd-0.28, 0.90, false)
}

// -----------------------------------------------------------------------------
// Preset 7: safety-net-rail — Cantilevered helideck perimeter safety netting
// -----------------------------------------------------------------------------

func hlpdBuildSafetyNetRail(bs *hlpdBuilderSet, w, d, h float64, rng *hlpdRNG) {
	hw := w * 0.5
	// Inner edge at z = -d*0.42, cantilevered net extending outward to z = +d*0.58.
	zIn := -d * 0.42
	zOut := d * 0.58
	railY := h * 0.72
	netTopY := h * 0.94

	// 1. Inner vertical deck-edge mounting stanchions grounded at y = 0 & yellow toe-kick curb.
	posts := 4
	bs.yellow.AddBox(-hw, 0, zIn-0.06, hw, 0.16, zIn+0.06)
	bs.galvSteel.AddBox(-hw, railY-0.035, zIn-0.035, hw, railY+0.035, zIn+0.035)

	for i := range posts {
		t := float64(i) / float64(posts-1)
		px := -hw + 0.14 + t*(w-0.28)
		// Footplate at y = 0.
		bs.darkSteel.AddBox(px-0.10, 0, zIn-0.12, px+0.10, 0.05, zIn+0.12)
		// Vertical inner stanchion.
		bs.galvSteel.AddCylinder(px, 0.05, zIn, 0.036, 0.036, railY-0.03, 8, true, true)
		// Outward cantilevered outrigger arm tilted upward ~10 deg.
		bs.galvSteel.AddCylinderBetween(
			[3]float64{px, railY, zIn},
			[3]float64{px, netTopY, zOut},
			0.030, 0.026, 8, true, true,
		)
		// Underside diagonal knee brace back to lower stanchion.
		bs.darkSteel.AddCylinderBetween(
			[3]float64{px, 0.18, zIn + 0.02},
			[3]float64{px, railY + (netTopY-railY)*0.58, zIn + (zOut-zIn)*0.58},
			0.024, 0.024, 8, true, true,
		)
	}

	// Outer perimeter tension bar & yellow end caps.
	bs.galvSteel.AddCylinderBetween([3]float64{-hw, netTopY, zOut}, [3]float64{hw, netTopY, zOut}, 0.028, 0.028, 10, true, true)
	bs.yellow.AddSphere([3]float64{-hw, netTopY, zOut}, 0.042, 0.042, 0.042, 6, 10)
	bs.yellow.AddSphere([3]float64{hw, netTopY, zOut}, 0.042, 0.042, 0.042, 6, 10)

	// 2. Crisscross galvanized wire-rope safety mesh grid across the cantilevered frame.
	longStrands := 6
	for i := 1; i < longStrands; i++ {
		t := float64(i) / float64(longStrands)
		sy := railY + (netTopY-railY)*t
		sz := zIn + (zOut-zIn)*t
		bs.galvSteel.AddCylinderBetween([3]float64{-hw + 0.08, sy, sz}, [3]float64{hw - 0.08, sy, sz}, 0.009, 0.009, 6, false, false)
	}
	crossStrands := 12
	for i := 1; i < crossStrands; i++ {
		t := float64(i) / float64(crossStrands)
		sx := -hw + 0.14 + t*(w-0.28)
		bs.galvSteel.AddCylinderBetween([3]float64{sx, railY, zIn}, [3]float64{sx, netTopY, zOut}, 0.009, 0.009, 6, false, false)
	}

	// 3. Integrated green deck-edge perimeter LED lights along the inner rail.
	jitter := rng.RangeF(-0.04, 0.04)
	for _, lx := range []float64{-hw * 0.56, jitter, hw * 0.56} {
		hlpdAddPerimeterLight(bs, lx, railY+0.035, zIn, false)
	}
}

// -----------------------------------------------------------------------------
// Preset 8: rooftop-helipad — Complete composed rooftop helipad complex
// -----------------------------------------------------------------------------

func hlpdBuildRooftopHelipad(bs *hlpdBuilderSet, w, d, h float64, rng *hlpdRNG) {
	hw, hd := w*0.5, d*0.5
	apronH := 0.24

	// 1. Rooftop structural concrete/tarmac service apron & steel parapet coping grounded at y = 0.
	bs.deck.AddBox(-hw, 0, -hd, hw, apronH, hd)
	bs.darkSteel.AddBox(-hw, apronH, -hd, hw, apronH+0.14, -hd+0.26)
	bs.darkSteel.AddBox(-hw, apronH, hd-0.26, hw, apronH+0.14, hd)
	bs.darkSteel.AddBox(-hw, apronH, -hd, -hw+0.26, apronH+0.14, hd)
	bs.darkSteel.AddBox(hw-0.26, apronH, -hd, hw, apronH+0.14, hd)
	// Painted yellow safety walkway stripes around the apron perimeter.
	bs.yellow.AddBox(-hw+0.42, apronH, -hd+0.42, hw-0.42, apronH+0.012, -hd+0.58)
	bs.yellow.AddBox(-hw+0.42, apronH, hd-0.58, hw-0.42, apronH+0.012, hd-0.42)

	// 2. Central elevated octagonal H-pad landing deck.
	padDia := min(w, d) * 0.66
	padH := 1.55
	var deckSet hlpdBuilderSet
	hlpdBuildLandingDeck(&deckSet, padDia, padDia, padH, rng)
	hlpdAppendSet(bs, &deckSet, [3]float64{0, apronH, 0.20}, 0, 0, 0, 1.0)

	// 3. Perimeter cantilevered safety net rails mounted around 7 sides of the octagonal deck
	// (leaving the -Z stair access side open).
	padApothem := padDia * 0.5
	sideLen := 2.0 * padApothem * math.Tan(math.Pi/8.0) * 0.94
	netY := apronH + padH - 1.08
	for i := range 8 {
		// Face normal angle: side 6 points toward -Z (stair side), skip it.
		faceAngle := float64(i) * math.Pi / 4.0
		if i == 6 {
			continue
		}
		nx := math.Cos(faceAngle)
		nz := math.Sin(faceAngle)
		distFromCenter := padApothem + 0.56
		cx := nx * distFromCenter
		cz := 0.20 + nz*distFromCenter
		rotY := math.Atan2(nx, nz)
		var netSet hlpdBuilderSet
		hlpdBuildSafetyNetRail(&netSet, sideLen, 1.45, 1.05, rng)
		hlpdAppendSet(bs, &netSet, [3]float64{cx, netY, cz}, 0, rotY, 0, 1.0)
	}

	// 4. Windsock mast on the +X, -Z corner rising to full height.
	var sockSet hlpdBuilderSet
	hlpdBuildWindsockMast(&sockSet, 2.20, 1.20, h-apronH, rng)
	hlpdAppendSet(bs, &sockSet, [3]float64{hw - 1.85, apronH, -hd + 1.85}, 0, -0.35, 0, 1.0)

	// 5. Twin foam fire monitor cannons flanking the +Z approach corners aimed toward pad center.
	for _, xSign := range []float64{-1, 1} {
		var cannonSet hlpdBuilderSet
		hlpdBuildFoamCannon(&cannonSet, 1.45, 1.55, 1.90, rng)
		aimYaw := math.Atan2(-xSign*0.8, -0.9)
		hlpdAppendSet(bs, &cannonSet, [3]float64{xSign * (hw - 2.15), apronH, hd - 2.05}, 0, aimYaw, 0, 1.0)
	}

	// 6. Mobile aviation fuel bowser parked on the -X, -Z service apron.
	var bowserSet hlpdBuilderSet
	hlpdBuildFuelBowser(&bowserSet, 2.55, 1.50, 1.60, rng)
	hlpdAppendSet(bs, &bowserSet, [3]float64{-hw + 2.45, apronH, -hd + 2.15}, 0, 0.28, 0, 1.0)

	// 7. Radio control kiosk shelter positioned safely off the pad at -X, -Z/center edge facing the deck.
	var kioskSet hlpdBuilderSet
	hlpdBuildControlKiosk(&kioskSet, 2.65, 2.25, 3.00, rng)
	hlpdAppendSet(bs, &kioskSet, [3]float64{-hw + 2.05, apronH, -hd + 5.20}, 0, math.Pi*0.42, 0, 1.0)

	// 8. Approach beacon array bar at the front +Z edge.
	var beaconSet hlpdBuilderSet
	hlpdBuildBeaconArray(&beaconSet, 3.50, 1.05, 1.30, rng)
	hlpdAppendSet(bs, &beaconSet, [3]float64{0, apronH, hd - 1.15}, 0, 0, 0, 1.0)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with rooftop aviation lighting
// -----------------------------------------------------------------------------

// BuildHelipadSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// helipad prop GLB asset under style-matched atmospheric lighting.
func BuildHelipadSceneDoc(glbRelPath string, report HelipadReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(3.4, radius*2.45)

	az := 0.56
	el := 0.30
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.35, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := hlpdLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := hlpdResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = hlpdResolveStyle(DefaultHelipadStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(240.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.05)
	fogMaxOp := float32(0.26)

	modelID := "helipad_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    hlpdRoundF32(camX),
			Y:    hlpdRoundF32(camY),
			PosZ: hlpdRoundF32(camZ),
			RotX: hlpdRoundF32(camPitch),
			RotY: hlpdRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "helipad_key",
			Name: "Helipad Key Light",
			X:    hlpdRoundF32(cx - dist*0.58),
			Y:    hlpdRoundF32(cy + dist*1.15),
			PosZ: hlpdRoundF32(cz + dist*0.62),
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
			ID:   "helipad_fill",
			Name: "Helipad Fill Light",
			X:    hlpdRoundF32(cx + spanX*0.75),
			Y:    hlpdRoundF32(max(2.2, spanY*0.92)),
			PosZ: hlpdRoundF32(cz - spanZ*0.55),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     hlpdRoundF32(max(18.0, radius*5.2)),
			},
		},
		{
			ID:    modelID,
			Name:  "Helipad " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Helipad - " + report.Type,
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

// BuildHelipadSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated helipad asset.
func BuildHelipadSceneYAML(glbRelPath string, report HelipadReport) ([]byte, error) {
	doc := BuildHelipadSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate helipad scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode helipad scene: %w", err)
	}
	return raw, nil
}

func hlpdLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(hlpdClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func hlpdRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
