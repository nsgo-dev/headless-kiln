package scene

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// Supported procedural airport terminal, hangar, and airfield prop presets for BuildAirport.
const (
	AirportTypeControlTower      = "control-tower"
	AirportTypeBaggageCarousel   = "baggage-carousel"
	AirportTypeCheckInDesk       = "check-in-desk"
	AirportTypeBoardingGate      = "boarding-gate"
	AirportTypeRadarDish         = "radar-dish"
	AirportTypeRunwayLights      = "runway-lights"
	AirportTypeHangarBay         = "hangar-bay"
	AirportTypeTerminalConcourse = "terminal-concourse"
)

// Supported architectural and lighting styles for BuildAirport.
const (
	AirportStyleIntlModern      = "intl-modern"
	AirportStyleRegionalRetro   = "regional-retro"
	AirportStyleMilitaryAirbase = "military-airbase"
	AirportStyleNightTarmac     = "night-tarmac"
)

// Defaults for procedural airport asset generation.
const (
	DefaultAirportType  = AirportTypeControlTower
	DefaultAirportStyle = AirportStyleIntlModern
	DefaultAirportSeed  = int64(1)
)

// AirportTypes returns all 8 supported airport presets in canonical order.
func AirportTypes() []string {
	return []string{
		AirportTypeControlTower,
		AirportTypeBaggageCarousel,
		AirportTypeCheckInDesk,
		AirportTypeBoardingGate,
		AirportTypeRadarDish,
		AirportTypeRunwayLights,
		AirportTypeHangarBay,
		AirportTypeTerminalConcourse,
	}
}

// AirportStyles returns all 4 supported airport styles in canonical order.
func AirportStyles() []string {
	return []string{
		AirportStyleIntlModern,
		AirportStyleRegionalRetro,
		AirportStyleMilitaryAirbase,
		AirportStyleNightTarmac,
	}
}

// AirportOptions configures procedural airport terminal, hangar, and airfield prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, clean UVs, outward unit
// normals, tangents, and multi-material PBR slots.
type AirportOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// AirportReport summarizes a generated procedural airport asset.
type AirportReport struct {
	Type        string   `json:"type"`
	Style       string   `json:"style"`
	Width       float64  `json:"width"`
	Depth       float64  `json:"depth"`
	Height      float64  `json:"height"`
	Seed        int64    `json:"seed"`
	Vertices    int      `json:"vertices"`
	Triangles   int      `json:"triangles"`
	Materials   []string `json:"materials"`
	Bounds      Box      `json:"bounds"`
	HasUVs      bool     `json:"hasUVs"`
	HasTangents bool     `json:"hasTangents"`
}

type airpDefaults struct {
	width  float64
	depth  float64
	height float64
}

func airpDefaultDims(preset string) (airpDefaults, bool) {
	switch preset {
	case AirportTypeControlTower:
		return airpDefaults{width: 7.5, depth: 7.5, height: 18.0}, true
	case AirportTypeBaggageCarousel:
		return airpDefaults{width: 7.8, depth: 4.2, height: 2.6}, true
	case AirportTypeCheckInDesk:
		return airpDefaults{width: 5.8, depth: 2.8, height: 3.4}, true
	case AirportTypeBoardingGate:
		return airpDefaults{width: 5.4, depth: 2.6, height: 2.9}, true
	case AirportTypeRadarDish:
		return airpDefaults{width: 5.6, depth: 5.6, height: 11.5}, true
	case AirportTypeRunwayLights:
		return airpDefaults{width: 6.2, depth: 2.8, height: 4.8}, true
	case AirportTypeHangarBay:
		return airpDefaults{width: 16.0, depth: 14.0, height: 8.5}, true
	case AirportTypeTerminalConcourse:
		return airpDefaults{width: 16.0, depth: 12.0, height: 5.6}, true
	default:
		return airpDefaults{}, false
	}
}

type airpStyleSpec struct {
	concreteRGB     [3]float32
	aluminumRGB     [3]float32
	glassRGB        [3]float32
	corrugatedRGB   [3]float32
	rubberRGB       [3]float32
	safetyOrangeRGB [3]float32
	safetyYellowRGB [3]float32
	upholsteryRGB   [3]float32
	beaconRedRGB    [3]float32
	beaconRedGlow   float32
	lampAmberRGB    [3]float32
	lampAmberGlow   float32
	displayRGB      [3]float32
	displayGlow     float32

	skyZenith    string
	skyHorizon   string
	skyGround    string
	fogColor     string
	keyHex       string
	fillHex      string
	ambientHex   string
	keyIntensity float32
	fillInt      float32
	ambientInt   float32
	iblInt       float32
	fogDensity   float32
}

func airpResolveStyle(name string) (string, airpStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultAirportStyle
	}
	switch s {
	case AirportStyleIntlModern:
		return s, airpStyleSpec{
			concreteRGB:     [3]float32{0.68, 0.70, 0.72},
			aluminumRGB:     [3]float32{0.78, 0.81, 0.85},
			glassRGB:        [3]float32{0.14, 0.28, 0.36},
			corrugatedRGB:   [3]float32{0.58, 0.62, 0.67},
			rubberRGB:       [3]float32{0.10, 0.11, 0.12},
			safetyOrangeRGB: [3]float32{0.92, 0.34, 0.08},
			safetyYellowRGB: [3]float32{0.95, 0.78, 0.12},
			upholsteryRGB:   [3]float32{0.14, 0.30, 0.56},
			beaconRedRGB:    [3]float32{1.00, 0.14, 0.10},
			beaconRedGlow:   3.2,
			lampAmberRGB:    [3]float32{1.00, 0.84, 0.45},
			lampAmberGlow:   2.6,
			displayRGB:      [3]float32{0.24, 0.76, 1.00},
			displayGlow:     2.4,
			skyZenith:       "#2b66b0",
			skyHorizon:      "#b9d6ee",
			skyGround:       "#464c52",
			fogColor:        "#c8d9e8",
			keyHex:          "#fff7ea",
			fillHex:         "#a8c9f0",
			ambientHex:      "#7a8ea6",
			keyIntensity:    2.6,
			fillInt:         0.85,
			ambientInt:      0.42,
			iblInt:          0.65,
			fogDensity:      0.0022,
		}, nil
	case AirportStyleRegionalRetro:
		return s, airpStyleSpec{
			concreteRGB:     [3]float32{0.72, 0.66, 0.56},
			aluminumRGB:     [3]float32{0.70, 0.64, 0.54},
			glassRGB:        [3]float32{0.24, 0.22, 0.16},
			corrugatedRGB:   [3]float32{0.56, 0.52, 0.45},
			rubberRGB:       [3]float32{0.13, 0.12, 0.11},
			safetyOrangeRGB: [3]float32{0.86, 0.30, 0.10},
			safetyYellowRGB: [3]float32{0.90, 0.70, 0.16},
			upholsteryRGB:   [3]float32{0.62, 0.24, 0.16},
			beaconRedRGB:    [3]float32{0.98, 0.18, 0.10},
			beaconRedGlow:   3.0,
			lampAmberRGB:    [3]float32{1.00, 0.72, 0.28},
			lampAmberGlow:   2.8,
			displayRGB:      [3]float32{1.00, 0.74, 0.22},
			displayGlow:     2.3,
			skyZenith:       "#3f5d84",
			skyHorizon:      "#e5c095",
			skyGround:       "#5b5146",
			fogColor:        "#dec5a8",
			keyHex:          "#ffdba8",
			fillHex:         "#b8c2d4",
			ambientHex:      "#8b7d6c",
			keyIntensity:    2.5,
			fillInt:         0.78,
			ambientInt:      0.40,
			iblInt:          0.55,
			fogDensity:      0.0028,
		}, nil
	case AirportStyleMilitaryAirbase:
		return s, airpStyleSpec{
			concreteRGB:     [3]float32{0.46, 0.48, 0.44},
			aluminumRGB:     [3]float32{0.42, 0.45, 0.46},
			glassRGB:        [3]float32{0.12, 0.16, 0.15},
			corrugatedRGB:   [3]float32{0.34, 0.38, 0.30},
			rubberRGB:       [3]float32{0.09, 0.09, 0.09},
			safetyOrangeRGB: [3]float32{0.82, 0.32, 0.08},
			safetyYellowRGB: [3]float32{0.86, 0.68, 0.14},
			upholsteryRGB:   [3]float32{0.26, 0.30, 0.22},
			beaconRedRGB:    [3]float32{1.00, 0.12, 0.08},
			beaconRedGlow:   3.4,
			lampAmberRGB:    [3]float32{0.96, 0.76, 0.34},
			lampAmberGlow:   2.5,
			displayRGB:      [3]float32{0.28, 0.92, 0.42},
			displayGlow:     2.5,
			skyZenith:       "#3b4754",
			skyHorizon:      "#8b959e",
			skyGround:       "#3b3f39",
			fogColor:        "#899299",
			keyHex:          "#e8eef2",
			fillHex:         "#8ea0ae",
			ambientHex:      "#636c70",
			keyIntensity:    2.2,
			fillInt:         0.75,
			ambientInt:      0.44,
			iblInt:          0.50,
			fogDensity:      0.0036,
		}, nil
	case AirportStyleNightTarmac:
		return s, airpStyleSpec{
			concreteRGB:     [3]float32{0.26, 0.28, 0.32},
			aluminumRGB:     [3]float32{0.52, 0.56, 0.64},
			glassRGB:        [3]float32{0.08, 0.14, 0.24},
			corrugatedRGB:   [3]float32{0.28, 0.32, 0.38},
			rubberRGB:       [3]float32{0.06, 0.07, 0.08},
			safetyOrangeRGB: [3]float32{0.96, 0.36, 0.06},
			safetyYellowRGB: [3]float32{0.98, 0.80, 0.12},
			upholsteryRGB:   [3]float32{0.12, 0.22, 0.42},
			beaconRedRGB:    [3]float32{1.00, 0.10, 0.08},
			beaconRedGlow:   5.0,
			lampAmberRGB:    [3]float32{1.00, 0.78, 0.30},
			lampAmberGlow:   4.4,
			displayRGB:      [3]float32{0.20, 0.82, 1.00},
			displayGlow:     3.8,
			skyZenith:       "#070b18",
			skyHorizon:      "#1b2944",
			skyGround:       "#0f131d",
			fogColor:        "#152036",
			keyHex:          "#9cbef0",
			fillHex:         "#5c7eb2",
			ambientHex:      "#2e3e5c",
			keyIntensity:    1.35,
			fillInt:         0.68,
			ambientInt:      0.28,
			iblInt:          0.35,
			fogDensity:      0.0048,
		}, nil
	default:
		return "", airpStyleSpec{}, fmt.Errorf("scene: unsupported airport style %q (want one of: %s)", name, strings.Join(AirportStyles(), ", "))
	}
}

type airpResolvedOpts struct {
	preset  string
	style   string
	palette airpStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims airpDefaults
	seed    int64
}

func airpIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func airpResolveOptions(opts AirportOptions) (airpResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultAirportType
	}
	defs, ok := airpDefaultDims(preset)
	if !ok {
		return airpResolvedOpts{}, fmt.Errorf("scene: unsupported airport type %q (want one of: %s)", opts.Type, strings.Join(AirportTypes(), ", "))
	}

	styleName, pal, err := airpResolveStyle(opts.Style)
	if err != nil {
		return airpResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.width
	} else if !airpIsPosFinite(w) {
		return airpResolvedOpts{}, fmt.Errorf("scene: airport width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.depth
	} else if !airpIsPosFinite(d) {
		return airpResolvedOpts{}, fmt.Errorf("scene: airport depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.height
	} else if !airpIsPosFinite(h) {
		return airpResolvedOpts{}, fmt.Errorf("scene: airport height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultAirportSeed
	}

	return airpResolvedOpts{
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

// airpRNG is a deterministic xorshift64* PRNG for airport asset generation.
type airpRNG struct {
	state uint64
}

func airpNewRNG(seed int64) *airpRNG {
	s := uint64(seed) ^ 0x414952504f525431
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &airpRNG{state: s}
	r.nextU64()
	r.nextU64()
	return r
}

func (r *airpRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *airpRNG) unit() float64 {
	return float64(r.nextU64()>>11) / float64(uint64(1)<<53)
}

func (r *airpRNG) rangeF(lo, hi float64) float64 {
	return lo + r.unit()*(hi-lo)
}

func (r *airpRNG) intN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextU64() % uint64(n))
}

// airpMeshBuilder accumulates geometry for one PBR material slot.
type airpMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type airpBuilderSet struct {
	concrete     airpMeshBuilder
	aluminum     airpMeshBuilder
	glass        airpMeshBuilder
	corrugated   airpMeshBuilder
	rubber       airpMeshBuilder
	safetyOrange airpMeshBuilder
	safetyYellow airpMeshBuilder
	upholstery   airpMeshBuilder
	beaconRed    airpMeshBuilder
	lampAmber    airpMeshBuilder
	displayGlow  airpMeshBuilder
}

func (bs *airpBuilderSet) allBuilders() []*airpMeshBuilder {
	return []*airpMeshBuilder{
		&bs.concrete,
		&bs.aluminum,
		&bs.glass,
		&bs.corrugated,
		&bs.rubber,
		&bs.safetyOrange,
		&bs.safetyYellow,
		&bs.upholstery,
		&bs.beaconRed,
		&bs.lampAmber,
		&bs.displayGlow,
	}
}

func airpVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func airpVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func airpVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func airpVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func airpVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func airpVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func airpVecNorm(a [3]float64) [3]float64 {
	l := airpVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func airpToVec3(a [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
}

func airpClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func airpRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func airpOrthoBasis(axis [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(airpVecDot(axis, up)) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := airpVecNorm(airpVecCross(up, axis))
	v := airpVecNorm(airpVecCross(axis, u))
	return u, v
}

func (b *airpMeshBuilder) addQuad(a, bPt, c, d [3]float64, uvScale float64) {
	e1 := airpVecSub(bPt, a)
	e2 := airpVecSub(d, a)
	cr := airpVecCross(e1, e2)
	if airpVecLen(cr) < 1e-10 {
		return
	}
	n := airpVecNorm(cr)
	uLen := airpVecLen(e1) * uvScale
	vLen := airpVecLen(e2) * uvScale
	if uLen < 1e-4 {
		uLen = 1
	}
	if vLen < 1e-4 {
		vLen = 1
	}
	base := uint32(len(b.pos))
	nv := airpToVec3(n)
	b.pos = append(b.pos, airpToVec3(a), airpToVec3(bPt), airpToVec3(c), airpToVec3(d))
	b.nrm = append(b.nrm, nv, nv, nv, nv)
	b.uv = append(b.uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uLen), Y: 0},
		math3d.Vec2{X: float32(uLen), Y: float32(vLen)},
		math3d.Vec2{X: 0, Y: float32(vLen)},
	)
	b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *airpMeshBuilder) addTri(a, bPt, c [3]float64, uvScale float64) {
	e1 := airpVecSub(bPt, a)
	e2 := airpVecSub(c, a)
	cr := airpVecCross(e1, e2)
	if airpVecLen(cr) < 1e-10 {
		return
	}
	n := airpVecNorm(cr)
	uLen := airpVecLen(e1) * uvScale
	vLen := airpVecLen(e2) * uvScale
	if uLen < 1e-4 {
		uLen = 1
	}
	if vLen < 1e-4 {
		vLen = 1
	}
	base := uint32(len(b.pos))
	nv := airpToVec3(n)
	b.pos = append(b.pos, airpToVec3(a), airpToVec3(bPt), airpToVec3(c))
	b.nrm = append(b.nrm, nv, nv, nv)
	b.uv = append(b.uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uLen), Y: 0},
		math3d.Vec2{X: float32(uLen * 0.5), Y: float32(vLen)},
	)
	b.idx = append(b.idx, base, base+1, base+2)
}

func (b *airpMeshBuilder) addBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-5 || y1-y0 < 1e-5 || z1-z0 < 1e-5 {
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

	b.addQuad(p001, p101, p111, p011, 1.0)
	b.addQuad(p100, p000, p010, p110, 1.0)
	b.addQuad(p101, p100, p110, p111, 1.0)
	b.addQuad(p000, p001, p011, p010, 1.0)
	b.addQuad(p011, p111, p110, p010, 1.0)
	b.addQuad(p000, p100, p101, p001, 1.0)
}

func (b *airpMeshBuilder) addOrientedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	if sx < 1e-5 || sy < 1e-5 || sz < 1e-5 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(lx, ly, lz float64) [3]float64 {
		return airpVecAdd(center, airpRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
	}
	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	b.addQuad(p001, p101, p111, p011, 1.0)
	b.addQuad(p100, p000, p010, p110, 1.0)
	b.addQuad(p101, p100, p110, p111, 1.0)
	b.addQuad(p000, p001, p011, p010, 1.0)
	b.addQuad(p011, p111, p110, p010, 1.0)
	b.addQuad(p000, p100, p101, p001, 1.0)
}

func (b *airpMeshBuilder) addBeamBetween(p0, p1 [3]float64, width, depth float64) {
	diff := airpVecSub(p1, p0)
	length := airpVecLen(diff)
	if length < 1e-5 || width < 1e-5 || depth < 1e-5 {
		return
	}
	axis := airpVecScale(diff, 1.0/length)
	u, v := airpOrthoBasis(axis)
	hu := airpVecScale(u, width*0.5)
	hv := airpVecScale(v, depth*0.5)

	c0 := [4][3]float64{
		airpVecAdd(airpVecSub(p0, hu), airpVecScale(hv, -1)),
		airpVecAdd(airpVecAdd(p0, hu), airpVecScale(hv, -1)),
		airpVecAdd(airpVecAdd(p0, hu), hv),
		airpVecAdd(airpVecSub(p0, hu), hv),
	}
	c1 := [4][3]float64{
		airpVecAdd(airpVecSub(p1, hu), airpVecScale(hv, -1)),
		airpVecAdd(airpVecAdd(p1, hu), airpVecScale(hv, -1)),
		airpVecAdd(airpVecAdd(p1, hu), hv),
		airpVecAdd(airpVecSub(p1, hu), hv),
	}
	for i := range 4 {
		j := (i + 1) % 4
		b.addQuad(c0[i], c0[j], c1[j], c1[i], 1.0)
	}
	b.addQuad(c0[3], c0[2], c0[1], c0[0], 1.0)
	b.addQuad(c1[0], c1[1], c1[2], c1[3], 1.0)
}

func (b *airpMeshBuilder) addCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if height < 1e-5 || segs < 3 || (rBot < 1e-5 && rTop < 1e-5) {
		return
	}
	y1 := y0 + height
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p1 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p2 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p3 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}

		if rTop < 1e-5 {
			tip := [3]float64{cx, y1, cz}
			b.addTri(p1, p0, tip, 1.0)
		} else if rBot < 1e-5 {
			tip := [3]float64{cx, y0, cz}
			b.addTri(p2, p3, tip, 1.0)
		} else {
			b.addQuad(p1, p0, p3, p2, 1.0)
		}

		if capBot && rBot >= 1e-5 {
			center := [3]float64{cx, y0, cz}
			b.addTri(center, p0, p1, 1.0)
		}
		if capTop && rTop >= 1e-5 {
			center := [3]float64{cx, y1, cz}
			b.addTri(center, p2, p3, 1.0)
		}
	}
}

func (b *airpMeshBuilder) addCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int, capEnds bool) {
	diff := airpVecSub(p1, p0)
	length := airpVecLen(diff)
	if length < 1e-5 || segs < 3 || (r0 < 1e-5 && r1 < 1e-5) {
		return
	}
	axis := airpVecScale(diff, 1.0/length)
	u, v := airpOrthoBasis(axis)
	ringPt := func(center [3]float64, rad, ang float64) [3]float64 {
		c, s := math.Cos(ang), math.Sin(ang)
		return airpVecAdd(center, airpVecAdd(airpVecScale(u, rad*c), airpVecScale(v, rad*s)))
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		q0 := ringPt(p0, r0, a0)
		q1 := ringPt(p0, r0, a1)
		q2 := ringPt(p1, r1, a1)
		q3 := ringPt(p1, r1, a0)
		if r1 < 1e-5 {
			b.addTri(q0, q1, p1, 1.0)
		} else if r0 < 1e-5 {
			b.addTri(q3, q2, p0, 1.0)
		} else {
			b.addQuad(q0, q1, q2, q3, 1.0)
		}
		if capEnds && r0 >= 1e-5 {
			b.addTri(p0, q1, q0, 1.0)
		}
		if capEnds && r1 >= 1e-5 {
			b.addTri(p1, q3, q2, 1.0)
		}
	}
}

func (b *airpMeshBuilder) addSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
	if stacks < 3 || slices < 4 {
		return
	}
	pt := func(lat, lon float64) [3]float64 {
		cl := math.Cos(lat)
		return [3]float64{
			center[0] + rx*cl*math.Cos(lon),
			center[1] + ry*math.Sin(lat),
			center[2] + rz*cl*math.Sin(lon),
		}
	}
	for i := range stacks {
		lat0 := -math.Pi*0.5 + math.Pi*float64(i)/float64(stacks)
		lat1 := -math.Pi*0.5 + math.Pi*float64(i+1)/float64(stacks)
		for j := range slices {
			lon0 := 2.0 * math.Pi * float64(j) / float64(slices)
			lon1 := 2.0 * math.Pi * float64(j+1) / float64(slices)
			p00 := pt(lat0, lon0)
			p10 := pt(lat0, lon1)
			p11 := pt(lat1, lon1)
			p01 := pt(lat1, lon0)
			if i == 0 {
				b.addTri(p00, p01, p11, 1.0)
			} else if i == stacks-1 {
				b.addTri(p10, p00, p01, 1.0)
			} else {
				b.addQuad(p10, p00, p01, p11, 1.0)
			}
		}
	}
}

func (b *airpMeshBuilder) scaleShift(sx, sy, sz, dy float64) {
	for i := range b.pos {
		b.pos[i].X = float32(float64(b.pos[i].X) * sx)
		b.pos[i].Y = float32(float64(b.pos[i].Y)*sy + dy)
		b.pos[i].Z = float32(float64(b.pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.nrm {
			nx := float64(b.nrm[i].X) * invX
			ny := float64(b.nrm[i].Y) * invY
			nz := float64(b.nrm[i].Z) * invZ
			n := airpVecNorm([3]float64{nx, ny, nz})
			b.nrm[i] = airpToVec3(n)
		}
	}
}

func (b *airpMeshBuilder) appendFrom(src *airpMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.pos) == 0 || len(src.idx) == 0 {
		return
	}
	base := uint32(len(b.pos))
	for i := range src.pos {
		p := [3]float64{
			float64(src.pos[i].X) * scale,
			float64(src.pos[i].Y) * scale,
			float64(src.pos[i].Z) * scale,
		}
		pr := airpVecAdd(offset, airpRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.nrm[i].X),
			float64(src.nrm[i].Y),
			float64(src.nrm[i].Z),
		}
		nr := airpVecNorm(airpRotEuler(n, rx, ry, rz))
		b.pos = append(b.pos, airpToVec3(pr))
		b.nrm = append(b.nrm, airpToVec3(nr))
		b.uv = append(b.uv, src.uv[i])
	}
	for _, idx := range src.idx {
		b.idx = append(b.idx, base+idx)
	}
}

func airpAppendSet(dst, src *airpBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.allBuilders()
	srcAll := src.allBuilders()
	for i := range dstAll {
		dstAll[i].appendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func airpSetBoundsY(bs *airpBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range bs.allBuilders() {
		for _, p := range b.pos {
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

// BuildAirport generates a deterministic procedural airport terminal, hangar, or airfield
// prop asset aligned flush to y = 0 with clean UVs, outward unit normals, tangents, and
// multi-material PBR slots.
func BuildAirport(opts AirportOptions) (*scenemodel.Built, AirportReport, error) {
	norm, err := airpResolveOptions(opts)
	if err != nil {
		return nil, AirportReport{}, err
	}

	rng := airpNewRNG(norm.seed)
	var bs airpBuilderSet

	switch norm.preset {
	case AirportTypeControlTower:
		airpBuildControlTower(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case AirportTypeBaggageCarousel:
		airpBuildBaggageCarousel(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case AirportTypeCheckInDesk:
		airpBuildCheckInDesk(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case AirportTypeBoardingGate:
		airpBuildBoardingGate(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case AirportTypeRadarDish:
		airpBuildRadarDish(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case AirportTypeRunwayLights:
		airpBuildRunwayLights(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case AirportTypeHangarBay:
		airpBuildHangarBay(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	case AirportTypeTerminalConcourse:
		airpBuildTerminalConcourse(&bs, norm.defDims.width, norm.defDims.depth, norm.defDims.height, rng)
	}

	sx := norm.width / norm.defDims.width
	sy := norm.height / norm.defDims.height
	sz := norm.depth / norm.defDims.depth

	minY, _ := airpSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.allBuilders() {
		b.scaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type airpSlot struct {
		name      string
		builder   *airpMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []airpSlot{
		{
			name:      "concrete",
			builder:   &bs.concrete,
			color:     math3d.Vec4{X: pal.concreteRGB[0], Y: pal.concreteRGB[1], Z: pal.concreteRGB[2], W: 1.0},
			roughness: 0.88,
			metallic:  0.00,
		},
		{
			name:      "brushed_aluminum",
			builder:   &bs.aluminum,
			color:     math3d.Vec4{X: pal.aluminumRGB[0], Y: pal.aluminumRGB[1], Z: pal.aluminumRGB[2], W: 1.0},
			roughness: 0.30,
			metallic:  0.88,
		},
		{
			name:      "tinted_glass",
			builder:   &bs.glass,
			color:     math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 1.0},
			roughness: 0.08,
			metallic:  0.18,
		},
		{
			name:      "corrugated_steel",
			builder:   &bs.corrugated,
			color:     math3d.Vec4{X: pal.corrugatedRGB[0], Y: pal.corrugatedRGB[1], Z: pal.corrugatedRGB[2], W: 1.0},
			roughness: 0.46,
			metallic:  0.76,
		},
		{
			name:      "dark_rubber",
			builder:   &bs.rubber,
			color:     math3d.Vec4{X: pal.rubberRGB[0], Y: pal.rubberRGB[1], Z: pal.rubberRGB[2], W: 1.0},
			roughness: 0.84,
			metallic:  0.02,
		},
		{
			name:      "safety_orange",
			builder:   &bs.safetyOrange,
			color:     math3d.Vec4{X: pal.safetyOrangeRGB[0], Y: pal.safetyOrangeRGB[1], Z: pal.safetyOrangeRGB[2], W: 1.0},
			roughness: 0.42,
			metallic:  0.05,
		},
		{
			name:      "safety_yellow",
			builder:   &bs.safetyYellow,
			color:     math3d.Vec4{X: pal.safetyYellowRGB[0], Y: pal.safetyYellowRGB[1], Z: pal.safetyYellowRGB[2], W: 1.0},
			roughness: 0.45,
			metallic:  0.04,
		},
		{
			name:      "upholstery_accent",
			builder:   &bs.upholstery,
			color:     math3d.Vec4{X: pal.upholsteryRGB[0], Y: pal.upholsteryRGB[1], Z: pal.upholsteryRGB[2], W: 1.0},
			roughness: 0.72,
			metallic:  0.02,
		},
		{
			name:      "beacon_red",
			builder:   &bs.beaconRed,
			color:     math3d.Vec4{X: pal.beaconRedRGB[0], Y: pal.beaconRedRGB[1], Z: pal.beaconRedRGB[2], W: 1.0},
			roughness: 0.16,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.beaconRedRGB[0] * pal.beaconRedGlow,
				Y: pal.beaconRedRGB[1] * pal.beaconRedGlow,
				Z: pal.beaconRedRGB[2] * pal.beaconRedGlow,
			},
		},
		{
			name:      "lamp_amber",
			builder:   &bs.lampAmber,
			color:     math3d.Vec4{X: pal.lampAmberRGB[0], Y: pal.lampAmberRGB[1], Z: pal.lampAmberRGB[2], W: 1.0},
			roughness: 0.18,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.lampAmberRGB[0] * pal.lampAmberGlow,
				Y: pal.lampAmberRGB[1] * pal.lampAmberGlow,
				Z: pal.lampAmberRGB[2] * pal.lampAmberGlow,
			},
		},
		{
			name:      "display_glow",
			builder:   &bs.displayGlow,
			color:     math3d.Vec4{X: pal.displayRGB[0], Y: pal.displayRGB[1], Z: pal.displayRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.06,
			emissive: math3d.Vec3{
				X: pal.displayRGB[0] * pal.displayGlow,
				Y: pal.displayRGB[1] * pal.displayGlow,
				Z: pal.displayRGB[2] * pal.displayGlow,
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
		bounds      = Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.builder.pos) == 0 || len(sl.builder.idx) == 0 {
			continue
		}
		mesh := render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   sl.builder.idx,
		}
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := regeneratePartTangents(&mesh); err != nil {
			return nil, AirportReport{}, fmt.Errorf("scene: airport %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, AirportReport{}, fmt.Errorf("scene: airport %q produced no geometry", norm.preset)
	}

	nodeName := "airport_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, AirportReport{}, err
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

	report := AirportReport{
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
// Shared sub-component helpers
// -----------------------------------------------------------------------------

// airpAddParabolicDish builds a ribbed parabolic radar dish centered at origin
// facing +Z, then appends it rotated/translated into bs.
func airpAddParabolicDish(bs *airpBuilderSet, center [3]float64, radius, depth, rx, ry float64) {
	var local airpBuilderSet
	rings := 6
	segs := 16
	thickness := max(0.06, radius*0.045)

	dishPt := func(rFrac, ang, zOff float64) [3]float64 {
		r := radius * rFrac
		z := depth*(rFrac*rFrac) + zOff
		return [3]float64{r * math.Cos(ang), r * math.Sin(ang), z}
	}

	for ri := range rings {
		f0 := float64(ri) / float64(rings)
		f1 := float64(ri+1) / float64(rings)
		for si := range segs {
			a0 := 2.0 * math.Pi * float64(si) / float64(segs)
			a1 := 2.0 * math.Pi * float64(si+1) / float64(segs)

			// Front concave reflector surface (+Z facing).
			p00 := dishPt(f0, a0, 0)
			p10 := dishPt(f1, a0, 0)
			p11 := dishPt(f1, a1, 0)
			p01 := dishPt(f0, a1, 0)

			// Back convex structural shell (-Z facing).
			b00 := dishPt(f0, a0, -thickness)
			b10 := dishPt(f1, a0, -thickness)
			b11 := dishPt(f1, a1, -thickness)
			b01 := dishPt(f0, a1, -thickness)

			if ri == 0 {
				local.aluminum.addTri(p00, p10, p11, 1.0)
				local.corrugated.addTri(b00, b11, b10, 1.0)
			} else {
				local.aluminum.addQuad(p00, p10, p11, p01, 1.0)
				local.corrugated.addQuad(b00, b01, b11, b10, 1.0)
			}

			// Outer perimeter rim band.
			if ri == rings-1 {
				local.safetyOrange.addQuad(p10, b10, b11, p11, 1.0)
			}
		}
	}

	// Radial structural ribs on the back face.
	for si := 0; si < segs; si += 2 {
		ang := 2.0 * math.Pi * float64(si) / float64(segs)
		pIn := dishPt(0.15, ang, -thickness*1.5)
		pOut := dishPt(0.95, ang, -thickness*1.2)
		local.corrugated.addBeamBetween(pIn, pOut, thickness*0.8, thickness*1.1)
	}

	// Feed horn at focal point with 3 tripod struts.
	focalZ := depth + radius*0.58
	focal := [3]float64{0, 0, focalZ}
	local.aluminum.addCylinderBetween([3]float64{0, 0, focalZ - radius*0.14}, [3]float64{0, 0, focalZ + radius*0.08}, radius*0.09, radius*0.06, 10, true)
	local.safetyOrange.addCylinderBetween([3]float64{0, 0, focalZ + radius*0.08}, [3]float64{0, 0, focalZ + radius*0.13}, radius*0.06, radius*0.05, 10, true)
	for k := range 3 {
		ang := 2.0*math.Pi*float64(k)/3.0 + math.Pi/6.0
		anchor := dishPt(0.76, ang, 0.02)
		local.aluminum.addBeamBetween(anchor, focal, radius*0.032, radius*0.032)
	}

	// Rear counterweight / drive hub.
	local.corrugated.addCylinderBetween([3]float64{0, 0, -thickness}, [3]float64{0, 0, -thickness - radius*0.32}, radius*0.24, radius*0.18, 10, true)

	airpAppendSet(bs, &local, center, rx, ry, 0, 1.0)
}

func airpAddSuitcase(bs *airpBuilderSet, pos [3]float64, w, h, d, yaw float64, matIdx int) {
	var local airpBuilderSet
	var body *airpMeshBuilder
	switch matIdx % 3 {
	case 0:
		body = &local.upholstery
	case 1:
		body = &local.safetyOrange
	default:
		body = &local.corrugated
	}
	body.addBox(-w*0.5, 0.04, -d*0.5, w*0.5, h, d*0.5)
	// Corner protective bumpers & zipper seam.
	local.rubber.addBox(-w*0.51, h*0.48, -d*0.51, w*0.51, h*0.53, d*0.51)
	// Four small caster wheels.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			local.rubber.addCylinder(sx*(w*0.38), 0, sz*(d*0.34), 0.028, 0.028, 0.045, 6, true, true)
		}
	}
	// Telescoping aluminum handle on top.
	local.aluminum.addBox(-w*0.16, h, -0.025, -w*0.11, h+0.12, 0.025)
	local.aluminum.addBox(w*0.11, h, -0.025, w*0.16, h+0.12, 0.025)
	local.rubber.addBox(-w*0.18, h+0.11, -0.032, w*0.18, h+0.155, 0.032)

	airpAppendSet(bs, &local, pos, 0, yaw, 0, 1.0)
}

func airpAddMonitor(bs *airpBuilderSet, pos [3]float64, yaw float64, scale float64) {
	var local airpBuilderSet
	// Base stand & neck.
	local.aluminum.addBox(-0.12, 0, -0.09, 0.12, 0.025, 0.09)
	local.aluminum.addBox(-0.025, 0.025, -0.03, 0.025, 0.16, 0.02)
	// Display bezel.
	local.rubber.addOrientedBox([3]float64{0, 0.28, 0.0}, 0.48, 0.30, 0.035, -0.10, 0, 0)
	// Glowing screen face.
	local.displayGlow.addOrientedBox([3]float64{0, 0.28, 0.02}, 0.43, 0.25, 0.008, -0.10, 0, 0)
	airpAppendSet(bs, &local, pos, 0, yaw, 0, scale)
}

// -----------------------------------------------------------------------------
// 1. control-tower: octagonal concrete shaft, flared angled glass observation
//    cab, roof antenna spire & spinning radar dish, red aviation beacon.
// -----------------------------------------------------------------------------

func airpBuildControlTower(bs *airpBuilderSet, w, d, h float64, rng *airpRNG) {
	baseR := min(w, d) * 0.44
	shaftBotR := baseR * 0.64
	shaftTopR := baseR * 0.56
	plinthH := h * 0.11
	shaftH := h * 0.55
	cabBotY := plinthH + shaftH
	cabH := h * 0.16
	cabBotR := shaftTopR * 1.16
	cabTopR := baseR * 0.94

	// Ground apron concrete plinth + stepped octagonal base lobby.
	bs.concrete.addBox(-w*0.48, 0, -d*0.48, w*0.48, 0.24, d*0.48)
	bs.concrete.addCylinder(0, 0.24, 0, baseR, baseR*0.92, plinthH-0.24, 8, true, true)
	// Base lobby entrance canopy & glass doors on +Z face.
	bs.glass.addBox(-baseR*0.36, 0.24, baseR*0.78, baseR*0.36, plinthH*0.86, baseR*0.98)
	bs.aluminum.addBox(-baseR*0.46, plinthH*0.86, baseR*0.76, baseR*0.46, plinthH*0.96, baseR*1.26)
	bs.safetyYellow.addBox(-baseR*0.48, 0.24, baseR*0.98, baseR*0.48, 0.28, baseR*1.22)

	// Main octagonal concrete tower shaft with vertical structural ribs and slit windows.
	bs.concrete.addCylinder(0, plinthH, 0, shaftBotR, shaftTopR, shaftH, 8, true, true)
	for i := range 8 {
		ang := 2.0*math.Pi*float64(i)/8.0 + math.Pi/8.0
		p0 := [3]float64{math.Cos(ang) * (shaftBotR + 0.08), plinthH, math.Sin(ang) * (shaftBotR + 0.08)}
		p1 := [3]float64{math.Cos(ang) * (shaftTopR + 0.08), cabBotY, math.Sin(ang) * (shaftTopR + 0.08)}
		bs.concrete.addBeamBetween(p0, p1, 0.28, 0.24)
	}
	// Recessed stair-core observation windows up the +Z and -Z shaft faces.
	for level := range 4 {
		wy := plinthH + shaftH*(0.16+0.20*float64(level))
		frac := (wy - plinthH) / shaftH
		rad := shaftBotR*(1-frac) + shaftTopR*frac
		bs.glass.addBox(-0.42, wy, rad*0.92, 0.42, wy+0.88, rad*0.98)
		bs.aluminum.addBox(-0.46, wy-0.06, rad*0.91, 0.46, wy, rad*1.00)
	}

	// Collar & exterior catwalk gallery deck beneath the observation cab.
	deckY := cabBotY
	bs.concrete.addCylinder(0, deckY-0.55, 0, shaftTopR*1.02, cabBotR*1.12, 0.55, 8, true, true)
	bs.aluminum.addCylinder(0, deckY, 0, cabBotR*1.14, cabBotR*1.14, 0.14, 8, true, true)

	// Safety handrail around the catwalk perimeter.
	railR := cabBotR * 1.11
	railTopY := deckY + 1.05
	for i := range 8 {
		a0 := 2.0 * math.Pi * float64(i) / 8.0
		a1 := 2.0 * math.Pi * float64(i+1) / 8.0
		p0 := [3]float64{railR * math.Cos(a0), deckY + 0.12, railR * math.Sin(a0)}
		p1 := [3]float64{railR * math.Cos(a1), deckY + 0.12, railR * math.Sin(a1)}
		t0 := [3]float64{p0[0], railTopY, p0[2]}
		t1 := [3]float64{p1[0], railTopY, p1[2]}
		m0 := [3]float64{p0[0], deckY + 0.58, p0[2]}
		m1 := [3]float64{p1[0], deckY + 0.58, p1[2]}
		bs.aluminum.addBeamBetween(p0, t0, 0.06, 0.06)
		bs.aluminum.addBeamBetween(t0, t1, 0.06, 0.06)
		bs.aluminum.addBeamBetween(m0, m1, 0.04, 0.04)
	}

	// Flared angled glass observation cab (inverted octagonal frustum).
	cabBaseH := cabH * 0.26
	bs.concrete.addCylinder(0, deckY+0.14, 0, cabBotR*0.92, cabBotR*0.98, cabBaseH, 8, true, true)
	glassY0 := deckY + 0.14 + cabBaseH
	glassH := cabH * 0.74
	bs.glass.addCylinder(0, glassY0, 0, cabBotR*0.96, cabTopR*0.96, glassH, 8, false, false)

	// Angled aluminum window mullions around the 8 cab corners.
	for i := range 8 {
		ang := 2.0 * math.Pi * float64(i) / 8.0
		bPt := [3]float64{math.Cos(ang) * cabBotR * 0.98, glassY0, math.Sin(ang) * cabBotR * 0.98}
		tPt := [3]float64{math.Cos(ang) * cabTopR * 0.98, glassY0 + glassH, math.Sin(ang) * cabTopR * 0.98}
		bs.aluminum.addBeamBetween(bPt, tPt, 0.14, 0.14)
	}
	// Interior glowing air-traffic control console ring visible inside the cab.
	bs.displayGlow.addCylinder(0, glassY0+0.10, 0, cabBotR*0.64, cabBotR*0.68, 0.26, 8, false, true)

	// Overhanging cab roof & sun-shade visor eaves.
	roofY := glassY0 + glassH
	bs.concrete.addCylinder(0, roofY, 0, cabTopR*1.08, cabTopR*1.02, 0.38, 8, true, true)
	bs.aluminum.addCylinder(0, roofY+0.38, 0, cabTopR*0.86, cabTopR*0.78, 0.28, 8, true, true)
	roofTopY := roofY + 0.66

	// Roof communications shelter box & HVAC unit.
	bs.corrugated.addBox(-cabTopR*0.42, roofTopY, -cabTopR*0.46, cabTopR*0.08, roofTopY+0.78, -cabTopR*0.05)

	// Spinning airport surface radar dish mounted on roof pedestal.
	dishYaw := rng.rangeF(-math.Pi, math.Pi)
	pedX, pedZ := cabTopR*0.30, cabTopR*0.18
	bs.corrugated.addCylinder(pedX, roofTopY, pedZ, 0.28, 0.22, 0.92, 8, true, true)
	airpAddParabolicDish(bs, [3]float64{pedX, roofTopY + 1.32, pedZ}, 0.88, 0.26, -0.14, dishYaw)

	// Tall central antenna spire with cross-arms and glowing red aviation beacon at apex.
	spireH := h - roofTopY - 0.22
	if spireH < 2.0 {
		spireH = 2.0
	}
	spireX, spireZ := -cabTopR*0.12, -cabTopR*0.08
	bs.aluminum.addCylinder(spireX, roofTopY, spireZ, 0.16, 0.05, spireH, 8, true, true)
	// Safety orange/white aviation warning collar near upper mast.
	bs.safetyOrange.addCylinder(spireX, roofTopY+spireH*0.58, spireZ, 0.11, 0.09, spireH*0.16, 8, false, false)
	// Cross-arm dipole antennas.
	for _, frac := range []float64{0.42, 0.72} {
		ay := roofTopY + spireH*frac
		armLen := 0.95 - frac*0.38
		bs.aluminum.addBox(spireX-armLen, ay-0.03, spireZ-0.03, spireX+armLen, ay+0.03, spireZ+0.03)
		bs.aluminum.addBox(spireX-0.03, ay-0.03, spireZ-armLen, spireX+0.03, ay+0.03, spireZ+armLen)
	}
	// Glowing red aviation obstruction beacon dome at top of spire.
	bs.beaconRed.addSphere([3]float64{spireX, roofTopY + spireH + 0.14, spireZ}, 0.16, 0.20, 0.16, 8, 12)
}

// -----------------------------------------------------------------------------
// 2. baggage-carousel: oval rubber-slat conveyor loop with stainless guard
//    rails, center island, luggage suitcases.
// -----------------------------------------------------------------------------

func airpBuildBaggageCarousel(bs *airpBuilderSet, w, d, h float64, rng *airpRNG) {
	outerR := d * 0.44
	straightHalf := max(0.8, w*0.5-outerR)
	beltW := min(0.82, outerR*0.44)
	innerR := outerR - beltW
	deckH := 0.56

	// Concrete/rubber recessed base plinth under the oval loop.
	bs.concrete.addBox(-straightHalf, 0, -outerR*0.92, straightHalf, deckH-0.08, outerR*0.92)
	bs.concrete.addCylinder(-straightHalf, 0, 0, outerR*0.92, outerR*0.92, deckH-0.08, 18, true, true)
	bs.concrete.addCylinder(straightHalf, 0, 0, outerR*0.92, outerR*0.92, deckH-0.08, 18, true, true)

	// Stainless steel outer apron / bumper rail around the racetrack perimeter.
	bs.aluminum.addBox(-straightHalf, deckH-0.14, -outerR-0.08, straightHalf, deckH+0.06, -outerR+0.04)
	bs.aluminum.addBox(-straightHalf, deckH-0.14, outerR-0.04, straightHalf, deckH+0.06, outerR+0.08)

	// Curved end bumper rings and segmented rubber conveyor slats around the full oval loop.
	slatCountStraight := 10
	for i := range slatCountStraight {
		t0 := -straightHalf + 2.0*straightHalf*float64(i)/float64(slatCountStraight)
		t1 := -straightHalf + 2.0*straightHalf*float64(i+1)/float64(slatCountStraight)
		gap := 0.025
		// Front (+Z) and back (-Z) straight rubber slats.
		bs.rubber.addBox(t0+gap, deckH-0.04, innerR, t1-gap, deckH+0.03, outerR-0.03)
		bs.rubber.addBox(t0+gap, deckH-0.04, -outerR+0.03, t1-gap, deckH+0.03, -innerR)
		// Subtle raised steel slat rib edge.
		bs.aluminum.addBox(t0+gap, deckH+0.028, innerR+0.03, t0+gap+0.025, deckH+0.042, outerR-0.05)
		bs.aluminum.addBox(t0+gap, deckH+0.028, -outerR+0.05, t0+gap+0.025, deckH+0.042, -innerR-0.03)
	}

	// Semicircular curved rubber slats and stainless outer bumper on both ends.
	endSegs := 14
	for _, side := range []float64{-1, 1} {
		cx := side * straightHalf
		startAng := -math.Pi * 0.5
		if side < 0 {
			startAng = math.Pi * 0.5
		}
		for i := range endSegs {
			a0 := startAng + math.Pi*float64(i)/float64(endSegs)
			a1 := startAng + math.Pi*float64(i+1)/float64(endSegs)
			am := 0.5 * (a0 + a1)
			midR := 0.5 * (innerR + outerR)
			segLen := midR * (math.Pi / float64(endSegs)) * 0.88
			px := cx + midR*math.Cos(am)
			pz := midR * math.Sin(am)
			bs.rubber.addOrientedBox([3]float64{px, deckH - 0.005, pz}, beltW*0.94, 0.07, segLen, 0, -am, 0)

			// Outer stainless steel guard segment.
			gx := cx + (outerR+0.02)*math.Cos(am)
			gz := (outerR + 0.02) * math.Sin(am)
			gLen := (outerR + 0.04) * (math.Pi / float64(endSegs)) * 1.04
			bs.aluminum.addOrientedBox([3]float64{gx, deckH - 0.04, gz}, 0.10, 0.20, gLen, 0, -am, 0)
		}
	}

	// Raised brushed-aluminum & concrete center island with luggage-claim pylon sign.
	islandH := 0.96
	bs.aluminum.addBox(-straightHalf, deckH, -innerR+0.04, straightHalf, islandH, innerR-0.04)
	bs.aluminum.addCylinder(-straightHalf, deckH, 0, innerR-0.04, innerR-0.04, islandH-deckH, 14, true, true)
	bs.aluminum.addCylinder(straightHalf, deckH, 0, innerR-0.04, innerR-0.04, islandH-deckH, 14, true, true)
	// Safety yellow bumper strip along the island top rim.
	bs.safetyYellow.addBox(-straightHalf, islandH, -innerR+0.12, straightHalf, islandH+0.05, innerR-0.12)

	// Center illuminated carousel number totem pylon.
	pylonTop := h
	bs.aluminum.addBox(-0.46, islandH, -0.22, 0.46, pylonTop, 0.22)
	bs.displayGlow.addBox(-0.38, pylonTop-0.72, 0.22, 0.38, pylonTop-0.14, 0.25)
	bs.displayGlow.addBox(-0.38, pylonTop-0.72, -0.25, 0.38, pylonTop-0.14, -0.22)
	bs.lampAmber.addBox(-0.42, pylonTop-0.10, -0.24, 0.42, pylonTop-0.02, 0.24)

	// Rear stainless-steel baggage feed chute tunnel & dark rubber strip curtain.
	chuteZ0 := -outerR - 0.55
	chuteZ1 := -innerR + 0.12
	bs.corrugated.addBox(-0.78, 0, chuteZ0, 0.78, 1.48, -outerR+0.10)
	bs.aluminum.addOrientedBox([3]float64{0, 0.96, 0.5 * (chuteZ0 + chuteZ1)}, 1.32, 0.14, chuteZ1-chuteZ0, 0.24, 0, 0)
	// Rubber curtain strips at the chute opening.
	for k := range 6 {
		sx := -0.52 + float64(k)*0.21
		bs.rubber.addBox(sx-0.08, deckH+0.08, -outerR+0.04, sx+0.08, 1.38, -outerR+0.10)
	}

	// Luggage suitcases riding along the conveyor belt (seeded positions & rotations).
	suitCount := 6 + rng.intN(3)
	for i := range suitCount {
		t := (float64(i) + rng.rangeF(0.15, 0.85)) / float64(suitCount)
		ang := t * 2.0 * math.Pi
		midR := 0.5 * (innerR + outerR)
		var sx, sz, yaw float64
		if math.Cos(ang) >= 0 {
			sx = straightHalf*math.Sin(ang*0.5) + midR*math.Cos(ang)*0.35
		} else {
			sx = -straightHalf*math.Sin(ang*0.5) + midR*math.Cos(ang)*0.35
		}
		// Place cleanly along the oval centerline.
		switch i % 4 {
		case 0:
			sx = rng.rangeF(-straightHalf*0.85, straightHalf*0.85)
			sz = midR + rng.rangeF(-0.08, 0.08)
			yaw = rng.rangeF(-0.28, 0.28)
		case 1:
			sx = rng.rangeF(-straightHalf*0.85, straightHalf*0.85)
			sz = -midR + rng.rangeF(-0.08, 0.08)
			yaw = math.Pi + rng.rangeF(-0.28, 0.28)
		case 2:
			a := rng.rangeF(-math.Pi*0.38, math.Pi*0.38)
			sx = straightHalf + midR*math.Cos(a)
			sz = midR * math.Sin(a)
			yaw = -a + rng.rangeF(-0.2, 0.2)
		default:
			a := rng.rangeF(math.Pi*0.62, math.Pi*1.38)
			sx = -straightHalf + midR*math.Cos(a)
			sz = midR * math.Sin(a)
			yaw = -a + rng.rangeF(-0.2, 0.2)
		}
		sw := rng.rangeF(0.48, 0.68)
		sh := rng.rangeF(0.24, 0.36)
		sd := rng.rangeF(0.32, 0.44)
		airpAddSuitcase(bs, [3]float64{sx, deckH + 0.03, sz}, sw, sh, sd, yaw, i+rng.intN(3))
	}
}

// -----------------------------------------------------------------------------
// 3. check-in-desk: curved airline counter bank with scale belt, dual monitors,
//    overhead flight departure board.
// -----------------------------------------------------------------------------

func airpBuildCheckInDesk(bs *airpBuilderSet, w, d, h float64, rng *airpRNG) {
	hw := w * 0.5
	counterH := 1.06
	counterD := 0.86

	// Floor base runner pad.
	bs.concrete.addBox(-hw, 0, -d*0.48, hw, 0.06, d*0.48)

	// Gently curved 5-segment airline counter bank.
	segs := 5
	arcSpan := 0.42 // radians
	arcR := w / arcSpan
	for i := range segs {
		t0 := -0.5 + float64(i)/float64(segs)
		t1 := -0.5 + float64(i+1)/float64(segs)
		tm := 0.5 * (t0 + t1)
		ang := tm * arcSpan
		segW := (w / float64(segs)) * 1.03
		cx := arcR * math.Sin(ang)
		cz := -0.18 + arcR*(1.0-math.Cos(ang))

		// Recessed dark kickplate.
		bs.rubber.addOrientedBox([3]float64{cx, 0.11, cz}, segW*0.98, 0.10, counterD*0.86, 0, -ang, 0)
		// Main colored airline counter body.
		bs.upholstery.addOrientedBox([3]float64{cx, 0.58, cz}, segW, 0.84, counterD*0.92, 0, -ang, 0)
		// Brushed aluminum worktop & front transaction ledge.
		bs.aluminum.addOrientedBox([3]float64{cx, counterH - 0.03, cz}, segW*1.02, 0.06, counterD*1.04, 0, -ang, 0)
		bs.aluminum.addOrientedBox([3]float64{cx, counterH + 0.09, cz + counterD*0.36}, segW*0.96, 0.18, 0.24, 0, -ang, 0)
	}

	// Luggage scale conveyor belt bays tucked at left and right flanks.
	for _, side := range []float64{-1, 1} {
		bx := side * (hw - 0.62)
		bs.aluminum.addBox(bx-0.48, 0.06, -0.58, bx+0.48, 0.24, 0.46)
		bs.rubber.addBox(bx-0.42, 0.24, -0.54, bx+0.42, 0.29, 0.42)
		bs.safetyYellow.addBox(bx-0.46, 0.23, 0.42, bx+0.46, 0.27, 0.48)
		if rng.unit() > 0.25 {
			airpAddSuitcase(bs, [3]float64{bx, 0.29, -0.04}, 0.54, 0.34, 0.36, rng.rangeF(-0.18, 0.18), int(side+2))
		}
	}

	// Dual computer monitors per agent station (2 stations = 4 monitors).
	for _, stationX := range []float64{-hw * 0.34, hw * 0.34} {
		airpAddMonitor(bs, [3]float64{stationX - 0.28, counterH, -0.14}, 0.12+rng.rangeF(-0.04, 0.04), 0.92)
		airpAddMonitor(bs, [3]float64{stationX + 0.28, counterH, -0.14}, -0.12+rng.rangeF(-0.04, 0.04), 0.92)
		// Boarding pass printer / barcode scanner block.
		bs.rubber.addBox(stationX-0.08, counterH, 0.04, stationX+0.08, counterH+0.11, 0.22)
	}

	// Rear architectural backwall & brushed aluminum pylon columns supporting the overhead departure board.
	backZ := -d * 0.42
	bs.concrete.addBox(-hw*0.92, 0.06, backZ-0.14, hw*0.92, h*0.84, backZ)
	for _, px := range []float64{-hw * 0.72, hw * 0.72} {
		bs.aluminum.addCylinder(px, 0.06, backZ+0.10, 0.085, 0.085, h-0.06, 10, true, true)
		// Overhead cantilever support arm forward to departure board.
		bs.aluminum.addBox(px-0.05, h-0.14, backZ+0.06, px+0.05, h-0.04, 0.22)
	}

	// Overhead suspended flight departure board housing & glowing multi-row display.
	boardY0 := h - 0.96
	boardY1 := h - 0.12
	bs.rubber.addBox(-hw*0.82, boardY0, -0.02, hw*0.82, boardY1, 0.18)
	bs.aluminum.addBox(-hw*0.84, boardY0-0.04, -0.04, hw*0.84, boardY0, 0.20)
	bs.aluminum.addBox(-hw*0.84, boardY1, -0.04, hw*0.84, boardY1+0.04, 0.20)
	bs.displayGlow.addBox(-hw*0.77, boardY0+0.08, 0.18, hw*0.77, boardY1-0.08, 0.205)
	// Horizontal departure row dividers & glowing amber header strip.
	bs.lampAmber.addBox(-hw*0.77, boardY1-0.18, 0.20, hw*0.77, boardY1-0.10, 0.215)
	for row := range 3 {
		ry := boardY0 + 0.16 + float64(row)*0.18
		bs.rubber.addBox(-hw*0.76, ry, 0.20, hw*0.76, ry+0.02, 0.215)
	}

	// Front queue stanchion posts with retractable safety belt.
	stZ := d * 0.40
	for _, sx := range []float64{-hw * 0.75, 0, hw * 0.75} {
		bs.aluminum.addCylinder(sx, 0.06, stZ, 0.16, 0.14, 0.04, 12, true, true)
		bs.aluminum.addCylinder(sx, 0.10, stZ, 0.032, 0.032, 0.90, 10, true, true)
	}
	bs.upholstery.addBox(-hw*0.74, 0.88, stZ-0.015, hw*0.74, 0.94, stZ+0.015)
}

// -----------------------------------------------------------------------------
// 4. boarding-gate: row of tandem steel airport lounge seats, gate podium,
//    backlit gate number sign.
// -----------------------------------------------------------------------------

func airpBuildBoardingGate(bs *airpBuilderSet, w, d, h float64, rng *airpRNG) {
	hw := w * 0.5
	// Terminal terrazzo base slab.
	bs.concrete.addBox(-hw, 0, -d*0.48, hw, 0.06, d*0.48)

	// Row of 4 tandem steel airport lounge seats along the left/center span.
	seatSpan := w * 0.62
	seatStartX := -hw + 0.24
	seatCenterZ := 0.16
	beamY := 0.38

	// Horizontal steel spine beam & splayed chrome legs.
	bs.aluminum.addBox(seatStartX, beamY, seatCenterZ-0.045, seatStartX+seatSpan, beamY+0.075, seatCenterZ+0.045)
	for _, lx := range []float64{seatStartX + 0.22, seatStartX + seatSpan*0.5, seatStartX + seatSpan - 0.22} {
		bs.aluminum.addBeamBetween([3]float64{lx, 0.06, seatCenterZ - 0.30}, [3]float64{lx, beamY + 0.02, seatCenterZ}, 0.05, 0.05)
		bs.aluminum.addBeamBetween([3]float64{lx, 0.06, seatCenterZ + 0.30}, [3]float64{lx, beamY + 0.02, seatCenterZ}, 0.05, 0.05)
		bs.rubber.addCylinder(lx, 0.06, seatCenterZ-0.30, 0.04, 0.04, 0.025, 8, true, true)
		bs.rubber.addCylinder(lx, 0.06, seatCenterZ+0.30, 0.04, 0.04, 0.025, 8, true, true)
	}

	seatCount := 4
	pitch := seatSpan / float64(seatCount)
	for i := range seatCount {
		sx := seatStartX + (float64(i)+0.5)*pitch
		seatW := pitch * 0.84
		// Seat pan cushion + brushed steel shell.
		bs.aluminum.addOrientedBox([3]float64{sx, 0.45, seatCenterZ + 0.04}, seatW, 0.045, 0.46, -0.06, 0, 0)
		bs.upholstery.addOrientedBox([3]float64{sx, 0.49, seatCenterZ + 0.04}, seatW*0.92, 0.055, 0.42, -0.06, 0, 0)
		// Reclined backrest shell + pad.
		bs.aluminum.addOrientedBox([3]float64{sx, 0.76, seatCenterZ - 0.21}, seatW, 0.48, 0.045, -0.18, 0, 0)
		bs.upholstery.addOrientedBox([3]float64{sx, 0.76, seatCenterZ - 0.17}, seatW*0.90, 0.42, 0.05, -0.18, 0, 0)
	}
	// Curved chrome armrests between and flanking seats.
	for i := range seatCount + 1 {
		ax := seatStartX + float64(i)*pitch
		bs.aluminum.addBox(ax-0.022, 0.46, seatCenterZ-0.16, ax+0.022, 0.64, seatCenterZ-0.11)
		bs.aluminum.addBox(ax-0.025, 0.62, seatCenterZ-0.16, ax+0.025, 0.66, seatCenterZ+0.20)
	}

	// Gate agent podium on the right side.
	podX := hw - 0.84
	podZ := 0.10
	bs.upholstery.addBox(podX-0.52, 0.06, podZ-0.36, podX+0.52, 1.08, podZ+0.36)
	bs.aluminum.addBox(podX-0.56, 1.08, podZ-0.40, podX+0.56, 1.14, podZ+0.42)
	bs.rubber.addBox(podX-0.50, 0.06, podZ-0.34, podX+0.50, 0.16, podZ+0.38)
	// Gate monitor & boarding pass scanner on podium.
	airpAddMonitor(bs, [3]float64{podX - 0.12, 1.14, podZ - 0.06}, -0.18+rng.rangeF(-0.08, 0.08), 0.85)
	bs.aluminum.addBox(podX+0.20, 1.14, podZ+0.04, podX+0.42, 1.24, podZ+0.24)
	bs.displayGlow.addBox(podX+0.23, 1.24, podZ+0.07, podX+0.39, 1.26, podZ+0.21)

	// Backlit gate number sign & architectural portal totem behind the podium.
	signX := podX
	signZ := -d * 0.34
	bs.aluminum.addBox(signX-0.68, 0.06, signZ-0.12, signX-0.56, h, signZ+0.12)
	bs.aluminum.addBox(signX+0.56, 0.06, signZ-0.12, signX+0.68, h, signZ+0.12)
	// Overhead backlit gate box.
	bs.rubber.addBox(signX-0.72, h-0.78, signZ-0.14, signX+0.72, h, signZ+0.14)
	bs.displayGlow.addBox(signX-0.62, h-0.68, signZ+0.14, signX+0.62, h-0.10, signZ+0.165)
	bs.displayGlow.addBox(signX-0.62, h-0.68, signZ-0.165, signX+0.62, h-0.10, signZ-0.14)
	bs.lampAmber.addBox(signX-0.64, h-0.08, signZ-0.15, signX+0.64, h-0.01, signZ+0.15)
	// Boarding lane barrier stanchion next to podium.
	bs.aluminum.addCylinder(podX-0.74, 0.06, podZ+0.52, 0.14, 0.12, 0.04, 10, true, true)
	bs.aluminum.addCylinder(podX-0.74, 0.10, podZ+0.52, 0.028, 0.028, 0.86, 8, true, true)
	bs.safetyYellow.addBox(podX-0.74, 0.84, podZ+0.50, podX-0.52, 0.90, podZ+0.54)
}

// -----------------------------------------------------------------------------
// 5. radar-dish: lattice steel tower supporting a parabolic air-traffic radar
//    reflector and electronics shelter.
// -----------------------------------------------------------------------------

func airpBuildRadarDish(bs *airpBuilderSet, w, d, h float64, rng *airpRNG) {
	towerWBot := min(w, d) * 0.44
	towerWTop := towerWBot * 0.52
	towerH := h * 0.68
	platY := towerH

	// Concrete foundation slab & 4 reinforced anchor piers.
	bs.concrete.addBox(-w*0.48, 0, -d*0.48, w*0.48, 0.24, d*0.48)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * towerWBot * 0.5
			pz := sz * towerWBot * 0.5
			bs.concrete.addBox(px-0.32, 0.24, pz-0.32, px+0.32, 0.54, pz+0.32)
		}
	}

	// 4 tapered corner lattice steel legs + multi-bay X-bracing.
	bays := 4
	cornerPt := func(level int, sx, sz float64) [3]float64 {
		frac := float64(level) / float64(bays)
		halfW := 0.5 * (towerWBot*(1-frac) + towerWTop*frac)
		y := 0.50 + frac*(towerH-0.50)
		return [3]float64{sx * halfW, y, sz * halfW}
	}

	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			pBot := cornerPt(0, sx, sz)
			pTop := cornerPt(bays, sx, sz)
			bs.corrugated.addBeamBetween(pBot, pTop, 0.14, 0.14)
		}
	}

	for bay := range bays {
		c00 := cornerPt(bay, -1, -1)
		c10 := cornerPt(bay, 1, -1)
		c11 := cornerPt(bay, 1, 1)
		c01 := cornerPt(bay, -1, 1)

		t00 := cornerPt(bay+1, -1, -1)
		t10 := cornerPt(bay+1, 1, -1)
		t11 := cornerPt(bay+1, 1, 1)
		t01 := cornerPt(bay+1, -1, 1)

		// Horizontal girts & cross-bracing on all 4 faces.
		faces := [4][4][3]float64{
			{c00, c10, t10, t00},
			{c10, c11, t11, t10},
			{c11, c01, t01, t11},
			{c01, c00, t00, t01},
		}
		braceMat := &bs.corrugated
		if bay == bays-1 {
			braceMat = &bs.safetyOrange
		}
		for _, f := range faces {
			braceMat.addBeamBetween(f[2], f[3], 0.08, 0.08)
			braceMat.addBeamBetween(f[0], f[2], 0.065, 0.065)
			braceMat.addBeamBetween(f[1], f[3], 0.065, 0.065)
		}
	}

	// Top service platform deck & safety railing.
	platHalf := towerWTop*0.72 + 0.42
	bs.aluminum.addBox(-platHalf, platY, -platHalf, platHalf, platY+0.18, platHalf)
	railY := platY + 1.08
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.safetyYellow.addBox(sx*platHalf-0.04, platY+0.18, sz*platHalf-0.04, sx*platHalf+0.04, railY, sz*platHalf+0.04)
		}
	}
	bs.safetyYellow.addBox(-platHalf, railY-0.04, -platHalf, platHalf, railY+0.02, -platHalf+0.05)
	bs.safetyYellow.addBox(-platHalf, railY-0.04, platHalf-0.05, platHalf, railY+0.02, platHalf)
	bs.safetyYellow.addBox(-platHalf, railY-0.04, -platHalf, -platHalf+0.05, railY+0.02, platHalf)
	bs.safetyYellow.addBox(platHalf-0.05, railY-0.04, -platHalf, platHalf, railY+0.02, platHalf)

	// Rotating radar pedestal & large parabolic air-traffic reflector dish.
	pedTop := platY + 1.25
	bs.corrugated.addCylinder(0, platY+0.18, 0, 0.62, 0.48, 1.07, 12, true, true)
	dishR := min(w, d) * 0.34
	dishYaw := rng.rangeF(-0.9, 0.9)
	dishCenter := [3]float64{0, pedTop + dishR*0.92, 0}
	airpAddParabolicDish(bs, dishCenter, dishR, dishR*0.32, -0.18, dishYaw)

	// Secondary IFF bar antenna mounted above the main reflector + obstruction beacon.
	iffY := dishCenter[1] + dishR + 0.28
	bs.aluminum.addOrientedBox([3]float64{0, iffY, 0}, dishR*1.35, 0.16, 0.12, 0, dishYaw, 0)
	bs.beaconRed.addSphere([3]float64{0, iffY + 0.24, 0}, 0.11, 0.14, 0.11, 6, 10)

	// Ground-level electronics equipment shelter tucked beside/beneath the tower.
	shX0, shX1 := -w*0.44, -w*0.04
	shZ0, shZ1 := d*0.06, d*0.44
	bs.corrugated.addBox(shX0, 0.24, shZ0, shX1, 2.28, shZ1)
	bs.aluminum.addBox(shX0-0.05, 2.28, shZ0-0.05, shX1+0.05, 2.40, shZ1+0.05)
	// Steel access door & AC louver unit.
	bs.aluminum.addBox(shX0+0.28, 0.24, shZ1, shX0+1.06, 1.98, shZ1+0.05)
	bs.rubber.addBox(shX1, 0.85, shZ0+0.35, shX1+0.34, 1.55, shZ1-0.35)
	bs.lampAmber.addBox(shX0+0.55, 2.06, shZ1, shX0+0.78, 2.16, shZ1+0.06)
}

// -----------------------------------------------------------------------------
// 6. runway-lights: striped approach light stanchion with glowing amber/white/
//    red approach lamps and windsock mast.
// -----------------------------------------------------------------------------

func airpBuildRunwayLights(bs *airpBuilderSet, w, d, h float64, rng *airpRNG) {
	hw := w * 0.5
	// Tarmac apron strip base with yellow centerline stripe.
	bs.rubber.addBox(-hw, 0, -d*0.46, hw, 0.08, d*0.46)
	bs.safetyYellow.addBox(-hw*0.92, 0.08, -0.09, hw*0.92, 0.095, 0.09)

	// Approach light stanchion centered slightly left of origin.
	stX := -w * 0.12
	barW := w * 0.58
	barY := h * 0.54

	// Concrete anchor pads & striped frangible legs.
	for _, lx := range []float64{stX - barW*0.34, stX + barW*0.34} {
		bs.concrete.addBox(lx-0.28, 0.08, -0.32, lx+0.28, 0.34, 0.32)
		// Alternating safety-orange & aluminum striped mast segments.
		segs := 5
		segH := (barY - 0.34) / float64(segs)
		for k := range segs {
			y0 := 0.34 + float64(k)*segH
			y1 := y0 + segH
			if k%2 == 0 {
				bs.safetyOrange.addCylinder(lx, y0, 0, 0.075, 0.075, y1-y0, 10, true, true)
			} else {
				bs.aluminum.addCylinder(lx, y0, 0, 0.075, 0.075, y1-y0, 10, true, true)
			}
		}
	}
	// Cross-brace between the two stanchion masts.
	bs.aluminum.addBeamBetween([3]float64{stX - barW*0.34, 0.55, 0}, [3]float64{stX + barW*0.34, barY - 0.25, 0}, 0.055, 0.055)
	bs.aluminum.addBeamBetween([3]float64{stX + barW*0.34, 0.55, 0}, [3]float64{stX - barW*0.34, barY - 0.25, 0}, 0.055, 0.055)

	// Horizontal aluminum crossbar beam with 5 hooded approach lamps (red, amber, white/display, amber, red).
	bs.aluminum.addBox(stX-barW*0.5, barY-0.08, -0.10, stX+barW*0.5, barY+0.08, 0.10)
	lampCount := 5
	for i := range lampCount {
		lx := stX - barW*0.44 + (barW*0.88)*float64(i)/float64(lampCount-1)
		// Lamp pedestal & cylindrical hood housing.
		bs.aluminum.addCylinder(lx, barY+0.08, 0, 0.04, 0.04, 0.14, 8, true, true)
		bs.corrugated.addCylinderBetween([3]float64{lx, barY + 0.30, -0.16}, [3]float64{lx, barY + 0.30, 0.18}, 0.14, 0.15, 12, true)
		// Glowing lens disc facing +Z.
		lensP0 := [3]float64{lx, barY + 0.30, 0.16}
		lensP1 := [3]float64{lx, barY + 0.30, 0.21}
		switch i {
		case 0, lampCount - 1:
			bs.beaconRed.addCylinderBetween(lensP0, lensP1, 0.125, 0.125, 12, true)
		case 2:
			bs.displayGlow.addCylinderBetween(lensP0, lensP1, 0.13, 0.13, 12, true)
		default:
			bs.lampAmber.addCylinderBetween(lensP0, lensP1, 0.125, 0.125, 12, true)
		}
	}

	// Ground runway edge light fixture in the foreground.
	edgeX := stX - barW*0.42
	edgeZ := d * 0.30
	bs.safetyYellow.addCylinder(edgeX, 0.08, edgeZ, 0.14, 0.11, 0.24, 10, true, true)
	bs.lampAmber.addCylinder(edgeX, 0.32, edgeZ, 0.095, 0.085, 0.18, 10, true, true)

	// Tall windsock mast on the right side with striped orange/white fabric cone.
	mastX := hw - 0.86
	mastZ := -0.05
	bs.concrete.addCylinder(mastX, 0.08, mastZ, 0.30, 0.24, 0.28, 10, true, true)
	mastH := h - 0.36
	bs.aluminum.addCylinder(mastX, 0.36, mastZ, 0.075, 0.048, mastH, 10, true, true)
	// Red obstruction light atop windsock mast.
	bs.beaconRed.addSphere([3]float64{mastX, 0.36 + mastH + 0.10, mastZ}, 0.085, 0.10, 0.085, 6, 10)

	// Swivel hoop & tapered 5-band striped windsock extending downwind.
	windYaw := rng.rangeF(-0.35, 0.35)
	sockY := 0.36 + mastH - 0.42
	sockLen := 1.85
	dirX := math.Cos(windYaw)
	dirZ := math.Sin(windYaw)
	sockBands := 5
	for bIdx := range sockBands {
		f0 := float64(bIdx) / float64(sockBands)
		f1 := float64(bIdx+1) / float64(sockBands)
		r0 := 0.30*(1-f0) + 0.11*f0
		r1 := 0.30*(1-f1) + 0.11*f1
		// Slight gravity droop along the windsock length.
		droop0 := -0.22 * f0 * f0
		droop1 := -0.22 * f1 * f1
		p0 := [3]float64{mastX + dirX*(0.16+f0*sockLen), sockY + droop0, mastZ + dirZ*(0.16+f0*sockLen)}
		p1 := [3]float64{mastX + dirX*(0.16+f1*sockLen), sockY + droop1, mastZ + dirZ*(0.16+f1*sockLen)}
		if bIdx%2 == 0 {
			bs.safetyOrange.addCylinderBetween(p0, p1, r0, r1, 12, false)
		} else {
			bs.aluminum.addCylinderBetween(p0, p1, r0, r1, 12, false)
		}
	}
	// Swivel ring strut connecting mast to windsock mouth.
	bs.aluminum.addBeamBetween([3]float64{mastX, sockY + 0.26, mastZ}, [3]float64{mastX + dirX*0.18, sockY + 0.28, mastZ + dirZ*0.18}, 0.035, 0.035)
	bs.aluminum.addBeamBetween([3]float64{mastX, sockY - 0.26, mastZ}, [3]float64{mastX + dirX*0.18, sockY - 0.28, mastZ + dirZ*0.18}, 0.035, 0.035)
}

// -----------------------------------------------------------------------------
// 7. hangar-bay: arched corrugated steel aircraft hangar arch bay with sliding
//    doors and overhead truss lamps.
// -----------------------------------------------------------------------------

func airpBuildHangarBay(bs *airpBuilderSet, w, d, h float64, rng *airpRNG) {
	hw := w * 0.5
	hd := d * 0.5
	kneeH := h * 0.34
	archR := hw - 0.35
	archH := h - kneeH

	// Concrete hangar floor slab + yellow aircraft taxiway centerline & threshold stripe.
	bs.concrete.addBox(-hw, 0, -hd, hw, 0.18, hd)
	bs.safetyYellow.addBox(-0.18, 0.18, -hd*0.92, 0.18, 0.20, hd*0.92)
	bs.safetyYellow.addBox(-hw*0.90, 0.18, hd-0.55, hw*0.90, 0.20, hd-0.32)

	// Heavy concrete side knee-walls along left (-X) and right (+X).
	wallT := 0.45
	bs.concrete.addBox(-hw, 0.18, -hd, -hw+wallT, kneeH, hd)
	bs.concrete.addBox(hw-wallT, 0.18, -hd, hw, kneeH, hd)

	// Arched corrugated steel roof shell (segmented barrel vault with exterior standing ribs).
	archSegs := 18
	shellT := 0.22
	archPt := func(ang, radOff float64) (float64, float64) {
		x := (archR + radOff) * math.Cos(ang)
		y := kneeH + (archH+radOff)*math.Sin(ang)
		return x, y
	}

	for i := range archSegs {
		a0 := math.Pi * float64(i) / float64(archSegs)
		a1 := math.Pi * float64(i+1) / float64(archSegs)
		ox0, oy0 := archPt(a0, shellT)
		ox1, oy1 := archPt(a1, shellT)
		ix0, iy0 := archPt(a0, 0)
		ix1, iy1 := archPt(a1, 0)

		// Exterior corrugated roof vault face.
		bs.corrugated.addQuad(
			[3]float64{ox0, oy0, hd},
			[3]float64{ox0, oy0, -hd},
			[3]float64{ox1, oy1, -hd},
			[3]float64{ox1, oy1, hd},
			0.5,
		)
		// Interior roof underside face.
		bs.corrugated.addQuad(
			[3]float64{ix1, iy1, hd},
			[3]float64{ix1, iy1, -hd},
			[3]float64{ix0, iy0, -hd},
			[3]float64{ix0, iy0, hd},
			0.5,
		)
		// Front & rear arch fascia trim strips.
		bs.aluminum.addQuad(
			[3]float64{ox0, oy0, hd},
			[3]float64{ox1, oy1, hd},
			[3]float64{ix1, iy1, hd},
			[3]float64{ix0, iy0, hd},
			1.0,
		)
		bs.aluminum.addQuad(
			[3]float64{ix0, iy0, -hd},
			[3]float64{ix1, iy1, -hd},
			[3]float64{ox1, oy1, -hd},
			[3]float64{ox0, oy0, -hd},
			1.0,
		)
	}

	// Interior & exterior curved arch structural steel ribs + overhead truss lamps.
	ribCount := 5
	for r := range ribCount {
		rz := -hd*0.86 + (hd*1.72)*float64(r)/float64(ribCount-1)
		for i := range archSegs {
			a0 := math.Pi * float64(i) / float64(archSegs)
			a1 := math.Pi * float64(i+1) / float64(archSegs)
			x0, y0 := archPt(a0, -0.14)
			x1, y1 := archPt(a1, -0.14)
			bs.aluminum.addBeamBetween([3]float64{x0, y0, rz}, [3]float64{x1, y1, rz}, 0.16, 0.22)
		}
		// Horizontal tie-chord truss beam across upper arch & suspended high-bay lamps.
		tieY := kneeH + archH*0.72
		tieHalfX := archR * math.Sqrt(max(0.05, 1.0-0.72*0.72))
		bs.aluminum.addBox(-tieHalfX, tieY, rz-0.08, tieHalfX, tieY+0.16, rz+0.08)

		if r > 0 && r < ribCount-1 {
			for _, lx := range []float64{-tieHalfX * 0.55, 0, tieHalfX * 0.55} {
				bs.corrugated.addBox(lx-0.38, tieY-0.28, rz-0.22, lx+0.38, tieY-0.08, rz+0.22)
				bs.lampAmber.addBox(lx-0.32, tieY-0.31, rz-0.16, lx+0.32, tieY-0.27, rz+0.16)
			}
		}
	}

	// Solid rear corrugated bulkhead wall with high clerestory windows.
	bs.corrugated.addBox(-hw+wallT, 0.18, -hd, hw-wallT, kneeH+archH*0.58, -hd+0.32)
	bs.glass.addBox(-hw*0.55, kneeH+0.45, -hd+0.28, hw*0.55, kneeH+1.65, -hd+0.38)

	// Front top door-header beam & bottom guide track rail.
	doorH := kneeH + archH*0.42
	bs.aluminum.addBox(-hw+0.15, doorH, hd-0.28, hw-0.15, doorH+0.42, hd+0.24)
	bs.rubber.addBox(-hw+0.15, 0.16, hd-0.16, hw-0.15, 0.24, hd+0.12)

	// Partially open twin sliding hangar door leaves (seeded opening ratio).
	openFrac := rng.rangeF(0.42, 0.62)
	leafW := hw * (1.0 - openFrac*0.55)
	for _, side := range []float64{-1, 1} {
		var x0, x1 float64
		if side < 0 {
			x0 = -hw + 0.25
			x1 = x0 + leafW
		} else {
			x1 = hw - 0.25
			x0 = x1 - leafW
		}
		bs.corrugated.addBox(x0, 0.24, hd-0.14, x1, doorH, hd+0.14)
		// Door frame vertical mullions & safety-orange hazard bottom stripe.
		bs.aluminum.addBox(x0, 0.24, hd-0.17, x0+0.16, doorH, hd+0.17)
		bs.aluminum.addBox(x1-0.16, 0.24, hd-0.17, x1, doorH, hd+0.17)
		bs.safetyOrange.addBox(x0+0.16, 0.24, hd+0.13, x1-0.16, 0.72, hd+0.18)
	}

	// Roof apex aviation obstruction beacon at front gable.
	bs.beaconRed.addSphere([3]float64{0, h + 0.36, hd - 0.20}, 0.14, 0.18, 0.14, 6, 10)
	bs.aluminum.addCylinder(0, h+0.10, hd-0.20, 0.05, 0.04, 0.26, 8, true, true)
}

// -----------------------------------------------------------------------------
// 8. terminal-concourse: complete curated airport concourse vignette combining
//    check-in desk, boarding gate seats, baggage carousel, and glowing
//    departure boards.
// -----------------------------------------------------------------------------

func airpBuildTerminalConcourse(bs *airpBuilderSet, w, d, h float64, rng *airpRNG) {
	hw := w * 0.5
	hd := d * 0.5
	floorH := 0.24

	// Polished concourse concrete floor plinth with safety-yellow directional corridor strips.
	bs.concrete.addBox(-hw, 0, -hd, hw, floorH, hd)
	bs.safetyYellow.addBox(-hw*0.86, floorH, 0.45, hw*0.86, floorH+0.02, 0.62)

	// Rear floor-to-ceiling tinted curtain-wall glass facade with structural aluminum columns & roof canopy.
	backZ := -hd + 0.32
	bs.glass.addBox(-hw+0.25, floorH, backZ-0.08, hw-0.25, h-0.38, backZ+0.08)
	colCount := 5
	for i := range colCount {
		cx := -hw + 0.30 + (w-0.60)*float64(i)/float64(colCount-1)
		bs.aluminum.addBox(cx-0.16, floorH, backZ-0.24, cx+0.16, h-0.28, backZ+0.24)
		// Cantilevered steel roof truss rib extending over the concourse.
		bs.aluminum.addBox(cx-0.12, h-0.36, backZ-0.20, cx+0.12, h-0.12, hd*0.65)
	}
	// Horizontal curtain-wall transoms & concourse roof soffit fascia.
	bs.aluminum.addBox(-hw, h*0.52, backZ-0.12, hw, h*0.52+0.12, backZ+0.12)
	bs.corrugated.addBox(-hw, h-0.24, -hd, hw, h, hd*0.68)

	// Overhead concourse recessed ceiling light strips.
	for _, lz := range []float64{-hd * 0.42, 0.15} {
		bs.lampAmber.addBox(-hw*0.76, h-0.28, lz-0.16, hw*0.76, h-0.22, lz+0.16)
	}

	// 1. Check-in desk bank on the rear-left zone.
	var checkIn airpBuilderSet
	airpBuildCheckInDesk(&checkIn, 5.8, 2.8, 3.4, rng)
	airpAppendSet(bs, &checkIn, [3]float64{-hw * 0.46, floorH, -hd * 0.42}, 0, 0.08, 0, 0.92)

	// 2. Boarding gate lounge seating & gate podium on the rear-right zone.
	var gate airpBuilderSet
	airpBuildBoardingGate(&gate, 5.4, 2.6, 2.9, rng)
	airpAppendSet(bs, &gate, [3]float64{hw * 0.44, floorH, -hd * 0.34}, 0, -0.10, 0, 0.96)

	// 3. Baggage claim carousel with suitcases in the foreground-left/center zone.
	var carousel airpBuilderSet
	airpBuildBaggageCarousel(&carousel, 7.8, 4.2, 2.6, rng)
	airpAppendSet(bs, &carousel, [3]float64{-hw * 0.18, floorH, hd * 0.44}, 0, 0.04, 0, 0.78)

	// 4. Freestanding double-sided concourse flight departure totem in foreground-right.
	totemX := hw * 0.62
	totemZ := hd * 0.42
	bs.aluminum.addBox(totemX-0.95, floorH, totemZ-0.16, totemX+0.95, floorH+2.65, totemZ+0.16)
	bs.rubber.addBox(totemX-0.86, floorH+0.68, totemZ-0.18, totemX+0.86, floorH+2.45, totemZ+0.18)
	bs.displayGlow.addBox(totemX-0.78, floorH+0.76, totemZ+0.18, totemX+0.78, floorH+2.36, totemZ+0.205)
	bs.displayGlow.addBox(totemX-0.78, floorH+0.76, totemZ-0.205, totemX+0.78, floorH+2.36, totemZ-0.18)
	bs.lampAmber.addBox(totemX-0.82, floorH+2.48, totemZ-0.17, totemX+0.82, floorH+2.58, totemZ+0.17)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with airfield / terminal lighting
// -----------------------------------------------------------------------------

// BuildAirportSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// airport GLB asset under style-matched sky and airfield lighting with hero camera framing.
func BuildAirportSceneDoc(glbRelPath string, report AirportReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(4.0, radius*2.45)

	az := 0.52 // ~30 deg hero angle
	el := 0.25 // ~14 deg elevation
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.5, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := airpLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := airpResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = airpResolveStyle(DefaultAirportStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillInt
	expVal := float32(1.02)
	fogMaxOp := float32(0.48)

	modelID := "airport_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    airpRoundF32(camX),
			Y:    airpRoundF32(camY),
			PosZ: airpRoundF32(camZ),
			RotX: airpRoundF32(camPitch),
			RotY: airpRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "airfield_sun_key",
			Name: "Airfield Key Light",
			X:    airpRoundF32(cx - dist*0.75),
			Y:    airpRoundF32(cy + dist*1.15),
			PosZ: airpRoundF32(cz + dist*0.60),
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
			ID:   "terminal_fill",
			Name: "Terminal Fill Light",
			X:    airpRoundF32(cx + spanX*0.85),
			Y:    airpRoundF32(max(2.6, spanY*0.92)),
			PosZ: airpRoundF32(cz - spanZ*0.65),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     airpRoundF32(max(20.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Airport " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Airport - " + report.Type,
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

// BuildAirportSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated airport asset.
func BuildAirportSceneYAML(glbRelPath string, report AirportReport) ([]byte, error) {
	doc := BuildAirportSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate airport scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode airport scene: %w", err)
	}
	return raw, nil
}

func airpLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(airpClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func airpRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
