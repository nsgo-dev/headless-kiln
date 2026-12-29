package sceneproject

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

// Supported procedural gym, fitness studio, and boxing ring preset types for BuildGym.
const (
	GymTypeBoxingRing    = "boxing-ring"
	GymTypeSquatRack     = "squat-rack"
	GymTypeTreadmill     = "treadmill"
	GymTypeDumbbellRack  = "dumbbell-rack"
	GymTypePunchingBag   = "punching-bag"
	GymTypeBenchPress    = "bench-press"
	GymTypeLockerBank    = "locker-bank"
	GymTypeFitnessStudio = "fitness-studio"
)

// Supported visual styles for procedural gym, fitness studio, and boxing ring assets.
const (
	GymStyleOldschoolBoxing = "oldschool-boxing"
	GymStyleModernChrome    = "modern-chrome"
	GymStyleNeonCrossfit    = "neon-crossfit"
	GymStyleUndergroundIron = "underground-iron"
)

// Defaults for procedural gym prop generation.
const (
	DefaultGymType  = GymTypeBoxingRing
	DefaultGymStyle = GymStyleOldschoolBoxing
	DefaultGymSeed  = int64(1)
)

// GymTypes returns all 8 supported gym and boxing presets in canonical order.
func GymTypes() []string {
	return []string{
		GymTypeBoxingRing,
		GymTypeSquatRack,
		GymTypeTreadmill,
		GymTypeDumbbellRack,
		GymTypePunchingBag,
		GymTypeBenchPress,
		GymTypeLockerBank,
		GymTypeFitnessStudio,
	}
}

// GymStyles returns all 4 supported gym visual styles in canonical order.
func GymStyles() []string {
	return []string{
		GymStyleOldschoolBoxing,
		GymStyleModernChrome,
		GymStyleNeonCrossfit,
		GymStyleUndergroundIron,
	}
}

// GymOptions configures procedural gym, fitness studio, and boxing ring prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, UVs, outward unit
// normals, tangents, and distinct PBR material slots.
type GymOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// GymReport summarizes a generated procedural gym or boxing prop asset.
type GymReport struct {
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
	HasEmissive bool           `json:"hasEmissive"`
}

type gymkDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func gymkDefaultDims(preset string) (gymkDefaults, bool) {
	switch preset {
	case GymTypeBoxingRing:
		return gymkDefaults{Width: 6.40, Depth: 6.40, Height: 2.35}, true
	case GymTypeSquatRack:
		return gymkDefaults{Width: 1.65, Depth: 1.55, Height: 2.28}, true
	case GymTypeTreadmill:
		return gymkDefaults{Width: 0.95, Depth: 2.05, Height: 1.48}, true
	case GymTypeDumbbellRack:
		return gymkDefaults{Width: 1.85, Depth: 0.72, Height: 0.92}, true
	case GymTypePunchingBag:
		return gymkDefaults{Width: 1.35, Depth: 1.35, Height: 2.25}, true
	case GymTypeBenchPress:
		return gymkDefaults{Width: 1.35, Depth: 1.75, Height: 1.32}, true
	case GymTypeLockerBank:
		return gymkDefaults{Width: 1.68, Depth: 0.88, Height: 1.98}, true
	case GymTypeFitnessStudio:
		return gymkDefaults{Width: 11.40, Depth: 9.60, Height: 3.15}, true
	default:
		return gymkDefaults{}, false
	}
}

type gymkPalette struct {
	ringCanvas    math3d.Vec4
	leather       math3d.Vec4
	accentLeather math3d.Vec4
	matteIron     math3d.Vec4
	chromeSteel   math3d.Vec4
	rubberFloor   math3d.Vec4
	paintedSteel  math3d.Vec4
	ringRope      math3d.Vec4
	woodBench     math3d.Vec4
	consoleBase   math3d.Vec4
	consoleEmit   math3d.Vec3

	skyZenith  string
	skyHorizon string
	skyGround  string
	ambientHex string
	fogHex     string
	keyHex     string
	rimHex     string
	pointHex   string
	ambInt     float32
	iblInt     float32
	keyInt     float32
	rimInt     float32
	pointInt   float32
	fogDensity float32
	exposure   float32
}

func gymkResolveStyle(style string) (string, gymkPalette, error) {
	s := strings.ToLower(strings.TrimSpace(style))
	if s == "" {
		s = DefaultGymStyle
	}
	switch s {
	case GymStyleOldschoolBoxing:
		return s, gymkPalette{
			ringCanvas:    math3d.Vec4{X: 0.84, Y: 0.80, Z: 0.72, W: 1.0},
			leather:       math3d.Vec4{X: 0.56, Y: 0.11, Z: 0.10, W: 1.0},
			accentLeather: math3d.Vec4{X: 0.14, Y: 0.24, Z: 0.52, W: 1.0},
			matteIron:     math3d.Vec4{X: 0.20, Y: 0.21, Z: 0.23, W: 1.0},
			chromeSteel:   math3d.Vec4{X: 0.84, Y: 0.85, Z: 0.87, W: 1.0},
			rubberFloor:   math3d.Vec4{X: 0.12, Y: 0.12, Z: 0.13, W: 1.0},
			paintedSteel:  math3d.Vec4{X: 0.22, Y: 0.26, Z: 0.30, W: 1.0},
			ringRope:      math3d.Vec4{X: 0.86, Y: 0.82, Z: 0.74, W: 1.0},
			woodBench:     math3d.Vec4{X: 0.54, Y: 0.34, Z: 0.18, W: 1.0},
			consoleBase:   math3d.Vec4{X: 0.96, Y: 0.42, Z: 0.16, W: 1.0},
			consoleEmit:   math3d.Vec3{X: 1.65, Y: 0.62, Z: 0.18},
			skyZenith:     "#1e1816",
			skyHorizon:    "#3d2e26",
			skyGround:     "#181412",
			ambientHex:    "#9c8876",
			fogHex:        "#2d2420",
			keyHex:        "#ffe4bd",
			rimHex:        "#d97852",
			pointHex:      "#ffb86c",
			ambInt:        0.34,
			iblInt:        0.42,
			keyInt:        2.55,
			rimInt:        0.85,
			pointInt:      1.60,
			fogDensity:    0.015,
			exposure:      1.04,
		}, nil
	case GymStyleModernChrome:
		return s, gymkPalette{
			ringCanvas:    math3d.Vec4{X: 0.86, Y: 0.88, Z: 0.91, W: 1.0},
			leather:       math3d.Vec4{X: 0.14, Y: 0.17, Z: 0.22, W: 1.0},
			accentLeather: math3d.Vec4{X: 0.12, Y: 0.46, Z: 0.82, W: 1.0},
			matteIron:     math3d.Vec4{X: 0.24, Y: 0.26, Z: 0.29, W: 1.0},
			chromeSteel:   math3d.Vec4{X: 0.91, Y: 0.93, Z: 0.96, W: 1.0},
			rubberFloor:   math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1.0},
			paintedSteel:  math3d.Vec4{X: 0.66, Y: 0.70, Z: 0.75, W: 1.0},
			ringRope:      math3d.Vec4{X: 0.90, Y: 0.92, Z: 0.95, W: 1.0},
			woodBench:     math3d.Vec4{X: 0.74, Y: 0.60, Z: 0.42, W: 1.0},
			consoleBase:   math3d.Vec4{X: 0.22, Y: 0.82, Z: 0.98, W: 1.0},
			consoleEmit:   math3d.Vec3{X: 0.35, Y: 1.45, Z: 1.85},
			skyZenith:     "#5b728a",
			skyHorizon:    "#cdd8e4",
			skyGround:     "#3b424a",
			ambientHex:    "#c2d0de",
			fogHex:        "#bcc9d6",
			keyHex:        "#ffffff",
			rimHex:        "#9ec8f2",
			pointHex:      "#7ce0ff",
			ambInt:        0.50,
			iblInt:        0.58,
			keyInt:        2.40,
			rimInt:        0.78,
			pointInt:      1.25,
			fogDensity:    0.008,
			exposure:      1.02,
		}, nil
	case GymStyleNeonCrossfit:
		return s, gymkPalette{
			ringCanvas:    math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.24, W: 1.0},
			leather:       math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.15, W: 1.0},
			accentLeather: math3d.Vec4{X: 0.88, Y: 0.14, Z: 0.56, W: 1.0},
			matteIron:     math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.17, W: 1.0},
			chromeSteel:   math3d.Vec4{X: 0.80, Y: 0.84, Z: 0.90, W: 1.0},
			rubberFloor:   math3d.Vec4{X: 0.08, Y: 0.09, Z: 0.11, W: 1.0},
			paintedSteel:  math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.23, W: 1.0},
			ringRope:      math3d.Vec4{X: 0.12, Y: 0.82, Z: 0.88, W: 1.0},
			woodBench:     math3d.Vec4{X: 0.34, Y: 0.26, Z: 0.22, W: 1.0},
			consoleBase:   math3d.Vec4{X: 0.18, Y: 0.96, Z: 0.82, W: 1.0},
			consoleEmit:   math3d.Vec3{X: 0.28, Y: 2.15, Z: 1.85},
			skyZenith:     "#0c0f1a",
			skyHorizon:    "#221432",
			skyGround:     "#0a0b10",
			ambientHex:    "#6e78a4",
			fogHex:        "#181428",
			keyHex:        "#d8e4ff",
			rimHex:        "#ff3ea5",
			pointHex:      "#26f0d8",
			ambInt:        0.26,
			iblInt:        0.34,
			keyInt:        2.15,
			rimInt:        1.15,
			pointInt:      2.10,
			fogDensity:    0.018,
			exposure:      1.08,
		}, nil
	case GymStyleUndergroundIron:
		return s, gymkPalette{
			ringCanvas:    math3d.Vec4{X: 0.58, Y: 0.54, Z: 0.46, W: 1.0},
			leather:       math3d.Vec4{X: 0.32, Y: 0.19, Z: 0.12, W: 1.0},
			accentLeather: math3d.Vec4{X: 0.52, Y: 0.20, Z: 0.10, W: 1.0},
			matteIron:     math3d.Vec4{X: 0.17, Y: 0.16, Z: 0.15, W: 1.0},
			chromeSteel:   math3d.Vec4{X: 0.68, Y: 0.67, Z: 0.64, W: 1.0},
			rubberFloor:   math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.10, W: 1.0},
			paintedSteel:  math3d.Vec4{X: 0.25, Y: 0.27, Z: 0.22, W: 1.0},
			ringRope:      math3d.Vec4{X: 0.64, Y: 0.56, Z: 0.42, W: 1.0},
			woodBench:     math3d.Vec4{X: 0.36, Y: 0.22, Z: 0.12, W: 1.0},
			consoleBase:   math3d.Vec4{X: 0.92, Y: 0.58, Z: 0.16, W: 1.0},
			consoleEmit:   math3d.Vec3{X: 1.55, Y: 0.84, Z: 0.16},
			skyZenith:     "#161714",
			skyHorizon:    "#2f2c24",
			skyGround:     "#141310",
			ambientHex:    "#867c6a",
			fogHex:        "#24221c",
			keyHex:        "#ffd89e",
			rimHex:        "#b07442",
			pointHex:      "#ffa640",
			ambInt:        0.30,
			iblInt:        0.36,
			keyInt:        2.45,
			rimInt:        0.80,
			pointInt:      1.75,
			fogDensity:    0.017,
			exposure:      1.05,
		}, nil
	default:
		return "", gymkPalette{}, fmt.Errorf("unknown gym style %q (want %s)", style, strings.Join(GymStyles(), ", "))
	}
}

type gymkResolvedOpts struct {
	preset  string
	style   string
	palette gymkPalette
	width   float64
	depth   float64
	height  float64
	defDims gymkDefaults
	seed    int64
}

func gymkResolveOpts(opts GymOptions) (gymkResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultGymType
	}
	defs, ok := gymkDefaultDims(preset)
	if !ok {
		return gymkResolvedOpts{}, fmt.Errorf("unknown gym preset %q (want %s)", opts.Type, strings.Join(GymTypes(), ", "))
	}
	style, pal, err := gymkResolveStyle(opts.Style)
	if err != nil {
		return gymkResolvedOpts{}, err
	}

	w := defs.Width
	if opts.Width != 0 {
		if !gymkIsPosFinite(opts.Width) {
			return gymkResolvedOpts{}, fmt.Errorf("gym width must be positive and finite, got %v", opts.Width)
		}
		w = opts.Width
	}
	d := defs.Depth
	if opts.Depth != 0 {
		if !gymkIsPosFinite(opts.Depth) {
			return gymkResolvedOpts{}, fmt.Errorf("gym depth must be positive and finite, got %v", opts.Depth)
		}
		d = opts.Depth
	}
	h := defs.Height
	if opts.Height != 0 {
		if !gymkIsPosFinite(opts.Height) {
			return gymkResolvedOpts{}, fmt.Errorf("gym height must be positive and finite, got %v", opts.Height)
		}
		h = opts.Height
	}
	seed := opts.Seed
	if seed == 0 {
		seed = DefaultGymSeed
	}
	return gymkResolvedOpts{
		preset:  preset,
		style:   style,
		palette: pal,
		width:   w,
		depth:   d,
		height:  h,
		defDims: defs,
		seed:    seed,
	}, nil
}

func gymkIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// gymkRNG is a deterministic xorshift64* PRNG for gym prop variations.
type gymkRNG struct {
	state uint64
}

func gymkNewRNG(seed int64) *gymkRNG {
	s := uint64(seed) ^ 0x47594d52494e4731
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &gymkRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *gymkRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *gymkRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *gymkRNG) Signed(amp float64) float64 {
	return (r.Unit()*2.0 - 1.0) * amp
}

// gymkMeshBuilder accumulates triangle mesh data for one PBR material slot.
type gymkMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type gymkBuilderSet struct {
	ringCanvas    gymkMeshBuilder
	leather       gymkMeshBuilder
	accentLeather gymkMeshBuilder
	matteIron     gymkMeshBuilder
	chromeSteel   gymkMeshBuilder
	rubberFloor   gymkMeshBuilder
	paintedSteel  gymkMeshBuilder
	ringRope      gymkMeshBuilder
	woodBench     gymkMeshBuilder
	console       gymkMeshBuilder
}

func gymkAllBuilders(bs *gymkBuilderSet) []*gymkMeshBuilder {
	return []*gymkMeshBuilder{
		&bs.ringCanvas,
		&bs.leather,
		&bs.accentLeather,
		&bs.matteIron,
		&bs.chromeSteel,
		&bs.rubberFloor,
		&bs.paintedSteel,
		&bs.ringRope,
		&bs.woodBench,
		&bs.console,
	}
}

func gymkVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func gymkVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func gymkVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func gymkVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func gymkVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func gymkVecNorm(a [3]float64) [3]float64 {
	l := gymkVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func gymkRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func gymkClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func gymkToVec3(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func gymkPerpBasis(dir [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := gymkVecNorm(gymkVecCross(up, dir))
	v := gymkVecNorm(gymkVecCross(dir, u))
	return u, v
}

func (b *gymkMeshBuilder) AddTri(a, c, d [3]float64, uvA, uvC, uvD [2]float64) {
	cr := gymkVecCross(gymkVecSub(c, a), gymkVecSub(d, a))
	if gymkVecLen(cr) < 1e-12 {
		return
	}
	nv := gymkToVec3(gymkVecNorm(cr))
	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos, gymkToVec3(a), gymkToVec3(c), gymkToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: float32(uvA[0]), Y: float32(uvA[1])},
		math3d.Vec2{X: float32(uvC[0]), Y: float32(uvC[1])},
		math3d.Vec2{X: float32(uvD[0]), Y: float32(uvD[1])},
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *gymkMeshBuilder) AddQuad(a, c, d, e [3]float64, uScale, vScale float64) {
	uvA := [2]float64{0, 0}
	uvC := [2]float64{uScale, 0}
	uvD := [2]float64{uScale, vScale}
	uvE := [2]float64{0, vScale}
	b.AddTri(a, c, d, uvA, uvC, uvD)
	b.AddTri(a, d, e, uvA, uvD, uvE)
}

func (b *gymkMeshBuilder) AddBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	corners := [8][3]float64{
		{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {-hx, hy, -hz},
		{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz},
	}
	for i := range corners {
		corners[i] = gymkVecAdd(gymkRotEuler(corners[i], rx, ry, rz), center)
	}
	// Front (+Z), Back (-Z), Right (+X), Left (-X), Top (+Y), Bottom (-Y)
	b.AddQuad(corners[4], corners[5], corners[6], corners[7], size[0], size[1])
	b.AddQuad(corners[1], corners[0], corners[3], corners[2], size[0], size[1])
	b.AddQuad(corners[5], corners[1], corners[2], corners[6], size[2], size[1])
	b.AddQuad(corners[0], corners[4], corners[7], corners[3], size[2], size[1])
	b.AddQuad(corners[7], corners[6], corners[2], corners[3], size[0], size[2])
	b.AddQuad(corners[0], corners[1], corners[5], corners[4], size[0], size[2])
}

func (b *gymkMeshBuilder) AddCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := gymkVecSub(p1, p0)
	length := gymkVecLen(axis)
	if length < 1e-6 {
		return
	}
	dir := gymkVecScale(axis, 1.0/length)
	u, v := gymkPerpBasis(dir)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := gymkVecAdd(gymkVecScale(u, ca), gymkVecScale(v, sa))
		ring0[i] = gymkVecAdd(p0, gymkVecScale(radial, r0))
		ring1[i] = gymkVecAdd(p1, gymkVecScale(radial, r1))
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		b.AddTri(ring0[i], ring0[j], ring1[j], [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length})
		b.AddTri(ring0[i], ring1[j], ring1[i], [2]float64{u0, 0}, [2]float64{u1, length}, [2]float64{u0, length})
	}
	if cap0 && r0 > 1e-6 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.AddTri(p0, ring0[j], ring0[i], [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		}
	}
	if cap1 && r1 > 1e-6 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.AddTri(p1, ring1[i], ring1[j], [2]float64{0.5, 0.5}, [2]float64{0, 1}, [2]float64{1, 1})
		}
	}
}

func (b *gymkMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, rings, segs int) {
	if rings < 3 {
		rings = 3
	}
	if segs < 6 {
		segs = 6
	}
	pts := make([][][3]float64, rings+1)
	for r := 0; r <= rings; r++ {
		phi := math.Pi * float64(r) / float64(rings)
		sp, cp := math.Sin(phi), math.Cos(phi)
		pts[r] = make([][3]float64, segs)
		for s := 0; s < segs; s++ {
			th := 2.0 * math.Pi * float64(s) / float64(segs)
			pts[r][s] = [3]float64{
				center[0] + rx*sp*math.Cos(th),
				center[1] + ry*cp,
				center[2] + rz*sp*math.Sin(th),
			}
		}
	}
	for r := 0; r < rings; r++ {
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			if r < rings-1 {
				b.AddTri(pts[r][s], pts[r+1][s], pts[r+1][sn], [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1})
			}
			if r > 0 {
				b.AddTri(pts[r][s], pts[r+1][sn], pts[r][sn], [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u1, v0})
			}
		}
	}
}

func (b *gymkMeshBuilder) InternalAppendTransformed(src *gymkMeshBuilder, ox, oy, oz, scale, rotY float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	base := uint32(len(b.Pos))
	cy, sy := math.Cos(rotY), math.Sin(rotY)
	for i := range src.Pos {
		px := float64(src.Pos[i].X) * scale
		py := float64(src.Pos[i].Y) * scale
		pz := float64(src.Pos[i].Z) * scale
		rx := px*cy + pz*sy + ox
		ry := py + oy
		rz := -px*sy + pz*cy + oz
		b.Pos = append(b.Pos, math3d.Vec3{X: float32(rx), Y: float32(ry), Z: float32(rz)})

		nx := float64(src.Nrm[i].X)
		ny := float64(src.Nrm[i].Y)
		nz := float64(src.Nrm[i].Z)
		rnx := nx*cy + nz*sy
		rnz := -nx*sy + nz*cy
		nl := math.Sqrt(rnx*rnx + ny*ny + rnz*rnz)
		if nl > 1e-9 {
			b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(rnx / nl), Y: float32(ny / nl), Z: float32(rnz / nl)})
		} else {
			b.Nrm = append(b.Nrm, math3d.Vec3{X: 0, Y: 1, Z: 0})
		}
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func gymkMergeSet(dst, src *gymkBuilderSet, ox, oy, oz, scale, rotY float64) {
	dstBuilders := gymkAllBuilders(dst)
	srcBuilders := gymkAllBuilders(src)
	for i := range dstBuilders {
		dstBuilders[i].InternalAppendTransformed(srcBuilders[i], ox, oy, oz, scale, rotY)
	}
}

func (b *gymkMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)

		nx := float64(b.Nrm[i].X) * invX
		ny := float64(b.Nrm[i].Y) * invY
		nz := float64(b.Nrm[i].Z) * invZ
		nl := math.Sqrt(nx*nx + ny*ny + nz*nz)
		if nl > 1e-9 {
			b.Nrm[i] = math3d.Vec3{X: float32(nx / nl), Y: float32(ny / nl), Z: float32(nz / nl)}
		}
	}
}

func gymkSetBoundsY(bs *gymkBuilderSet) (float64, float64) {
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, b := range gymkAllBuilders(bs) {
		for _, p := range b.Pos {
			py := float64(p.Y)
			if py < minY {
				minY = py
			}
			if py > maxY {
				maxY = py
			}
		}
	}
	return minY, maxY
}

// gymkAddBarbell builds a loaded Olympic barbell centered at (cx, cy, cz) along the X axis.
func gymkAddBarbell(bs *gymkBuilderSet, cx, cy, cz, barLen float64, platePairs int) {
	halfLen := barLen * 0.5
	shaftR := 0.015
	sleeveR := 0.025
	sleeveLen := 0.34
	collarX := halfLen - sleeveLen

	// Main knurled chrome shaft + rotating sleeves.
	bs.chromeSteel.AddCylinderBetween([3]float64{cx - collarX, cy, cz}, [3]float64{cx + collarX, cy, cz}, shaftR, shaftR, 12, true, true)
	for _, side := range []float64{-1, 1} {
		x0 := cx + side*collarX
		x1 := cx + side*halfLen
		bs.chromeSteel.AddCylinderBetween([3]float64{x0, cy, cz}, [3]float64{x1, cy, cz}, sleeveR, sleeveR, 12, true, true)
		// Inner flange collar.
		bs.chromeSteel.AddCylinderBetween([3]float64{x0, cy, cz}, [3]float64{x0 + side*0.032, cy, cz}, 0.038, 0.038, 12, true, true)

		// Graduated weight plates with rubber bumper outer trim.
		plateRadii := []float64{0.225, 0.195, 0.160}
		plateThick := []float64{0.044, 0.038, 0.030}
		if platePairs > len(plateRadii) {
			platePairs = len(plateRadii)
		}
		cursor := x0 + side*0.042
		for p := 0; p < platePairs; p++ {
			r := plateRadii[p]
			th := plateThick[p]
			next := cursor + side*th
			// Cast iron core disk.
			bs.matteIron.AddCylinderBetween([3]float64{cursor, cy, cz}, [3]float64{next, cy, cz}, r*0.86, r*0.86, 16, true, true)
			// Outer rubber bumper ring.
			bs.rubberFloor.AddCylinderBetween([3]float64{cursor + side*0.004, cy, cz}, [3]float64{next - side*0.004, cy, cz}, r, r, 16, true, true)
			cursor = next + side*0.008
		}
		// Spring lock collar.
		bs.chromeSteel.AddCylinderBetween([3]float64{cursor, cy, cz}, [3]float64{cursor + side*0.032, cy, cz}, 0.036, 0.036, 10, true, true)
	}
}

// gymkAddDumbbell adds one hexagonal cast-iron dumbbell centered at (cx, cy, cz) aligned along Z.
func gymkAddDumbbell(bs *gymkBuilderSet, cx, cy, cz, handleLen, headRadius, headThick, rotY float64) {
	halfH := handleLen * 0.5
	dir := gymkRotEuler([3]float64{0, 0, 1}, 0, rotY, 0)
	p0 := gymkVecAdd([3]float64{cx, cy, cz}, gymkVecScale(dir, -halfH))
	p1 := gymkVecAdd([3]float64{cx, cy, cz}, gymkVecScale(dir, halfH))
	bs.chromeSteel.AddCylinderBetween(p0, p1, 0.016, 0.016, 10, true, true)

	for _, side := range []float64{-1, 1} {
		h0 := gymkVecAdd([3]float64{cx, cy, cz}, gymkVecScale(dir, side*halfH))
		h1 := gymkVecAdd(h0, gymkVecScale(dir, side*headThick))
		hCap := gymkVecAdd(h1, gymkVecScale(dir, side*headThick*0.18))
		// Hexagonal head (6 sides) + beveled end cap.
		bs.matteIron.AddCylinderBetween(h0, h1, headRadius, headRadius, 6, true, false)
		bs.matteIron.AddCylinderBetween(h1, hCap, headRadius, headRadius*0.76, 6, false, true)
	}
}

// gymkBuildBoxingRing generates an elevated canvas-topped square boxing ring with apron,
// 4 padded corner posts, 3 tensioned rope tiers, rope spacers, and corner ring steps.
func gymkBuildBoxingRing(bs *gymkBuilderSet, w, d, h float64, rng *gymkRNG) {
	deckY := h * 0.42 // ~0.99m
	deckThick := 0.12
	skirtH := deckY - deckThick
	ringW := w * 0.88
	ringD := d * 0.88
	halfW := ringW * 0.5
	halfD := ringD * 0.5

	// Heavy under-frame rubber floor pads and steel legs.
	footInsetX := halfW - 0.32
	footInsetZ := halfD - 0.32
	legCoords := [][2]float64{
		{-footInsetX, -footInsetZ}, {0, -footInsetZ}, {footInsetX, -footInsetZ},
		{-footInsetX, 0}, {0, 0}, {footInsetX, 0},
		{-footInsetX, footInsetZ}, {0, footInsetZ}, {footInsetX, footInsetZ},
	}
	for _, lc := range legCoords {
		bs.rubberFloor.AddBox([3]float64{lc[0], 0.025, lc[1]}, [3]float64{0.24, 0.05, 0.24}, 0, 0, 0)
		bs.paintedSteel.AddBox([3]float64{lc[0], 0.05 + (skirtH-0.05)*0.5, lc[1]}, [3]float64{0.12, skirtH - 0.05, 0.12}, 0, 0, 0)
	}

	// Recessed ring apron skirt with accent valance band.
	skirtW := ringW - 0.14
	skirtD := ringD - 0.14
	bs.paintedSteel.AddBox([3]float64{0, 0.05 + (skirtH-0.05)*0.5, 0}, [3]float64{skirtW, skirtH - 0.05, skirtD}, 0, 0, 0)
	// Decorative apron wrap panels on all four sides.
	valanceH := skirtH * 0.44
	valanceY := skirtH - valanceH*0.5
	bs.accentLeather.AddBox([3]float64{0, valanceY, skirtD*0.5 + 0.012}, [3]float64{skirtW + 0.04, valanceH, 0.024}, 0, 0, 0)
	bs.accentLeather.AddBox([3]float64{0, valanceY, -skirtD*0.5 - 0.012}, [3]float64{skirtW + 0.04, valanceH, 0.024}, 0, 0, 0)
	bs.accentLeather.AddBox([3]float64{skirtW*0.5 + 0.012, valanceY, 0}, [3]float64{0.024, valanceH, skirtD + 0.04}, 0, 0, 0)
	bs.accentLeather.AddBox([3]float64{-skirtW*0.5 - 0.012, valanceY, 0}, [3]float64{0.024, valanceH, skirtD + 0.04}, 0, 0, 0)

	// Elevated padded canvas deck and apron trim.
	bs.ringCanvas.AddBox([3]float64{0, deckY - deckThick*0.5, 0}, [3]float64{ringW, deckThick, ringD}, 0, 0, 0)
	// Raised canvas seam trim around the fighting perimeter.
	postInset := 0.36
	px := halfW - postInset
	pz := halfD - postInset
	trimW := 0.04
	bs.accentLeather.AddBox([3]float64{0, deckY + 0.006, pz}, [3]float64{px * 2, 0.012, trimW}, 0, 0, 0)
	bs.accentLeather.AddBox([3]float64{0, deckY + 0.006, -pz}, [3]float64{px * 2, 0.012, trimW}, 0, 0, 0)
	bs.accentLeather.AddBox([3]float64{px, deckY + 0.006, 0}, [3]float64{trimW, 0.012, pz * 2}, 0, 0, 0)
	bs.accentLeather.AddBox([3]float64{-px, deckY + 0.006, 0}, [3]float64{trimW, 0.012, pz * 2}, 0, 0, 0)

	// 4 heavy corner steel posts, padded corner cushions, and chrome turnbuckles.
	postH := h
	ropeYs := []float64{
		deckY + (postH-deckY)*0.27,
		deckY + (postH-deckY)*0.55,
		deckY + (postH-deckY)*0.83,
	}
	corners := [4][2]float64{
		{-px, -pz},
		{px, -pz},
		{px, pz},
		{-px, pz},
	}
	for i, c := range corners {
		// Corner steel post from floor to top finial.
		bs.paintedSteel.AddCylinderBetween([3]float64{c[0], 0.05, c[1]}, [3]float64{c[0], postH - 0.04, c[1]}, 0.068, 0.068, 12, true, true)
		bs.chromeSteel.AddSphere([3]float64{c[0], postH - 0.02, c[1]}, 0.078, 0.055, 0.078, 6, 12)
		bs.rubberFloor.AddCylinderBetween([3]float64{c[0], 0, c[1]}, [3]float64{c[0], 0.05, c[1]}, 0.095, 0.095, 12, true, true)

		// Inward-facing padded corner cushion (alternating primary & accent leather).
		inX := -math.Copysign(0.18, c[0])
		inZ := -math.Copysign(0.18, c[1])
		padCenter := [3]float64{c[0] + inX, deckY + (postH-deckY)*0.54, c[1] + inZ}
		padH := (postH - deckY) * 0.72
		padBuilder := &bs.leather
		if i%2 == 1 {
			padBuilder = &bs.accentLeather
		}
		padBuilder.AddCylinderBetween(
			[3]float64{padCenter[0], padCenter[1] - padH*0.5, padCenter[2]},
			[3]float64{padCenter[0], padCenter[1] + padH*0.5, padCenter[2]},
			0.115, 0.105, 12, true, true,
		)

		// Turnbuckle tension rods connecting post to rope anchor ring.
		for _, ry := range ropeYs {
			bs.chromeSteel.AddCylinderBetween(
				[3]float64{c[0], ry, c[1]},
				[3]float64{c[0] + inX*1.05, ry, c[1] + inZ*1.05},
				0.016, 0.016, 8, true, true,
			)
		}
	}

	// 3 tensioned rope tiers spanning all 4 sides + vertical mid-span rope spacers.
	ropeR := 0.024
	for tierIdx, ry := range ropeYs {
		// Subtle deterministic tension sag variation by seed.
		sag := 0.008 + rng.Unit()*0.008
		for side := 0; side < 4; side++ {
			c0 := corners[side]
			c1 := corners[(side+1)%4]
			p0 := [3]float64{c0[0] - math.Copysign(0.14, c0[0]), ry, c0[1] - math.Copysign(0.14, c0[1])}
			p1 := [3]float64{c1[0] - math.Copysign(0.14, c1[0]), ry, c1[1] - math.Copysign(0.14, c1[1])}
			mid := [3]float64{(p0[0] + p1[0]) * 0.5, ry - sag, (p0[2] + p1[2]) * 0.5}
			ropeBuilder := &bs.ringRope
			if tierIdx == 1 {
				ropeBuilder = &bs.accentLeather
			}
			ropeBuilder.AddCylinderBetween(p0, mid, ropeR, ropeR, 8, true, true)
			ropeBuilder.AddCylinderBetween(mid, p1, ropeR, ropeR, 8, true, true)
		}
	}
	// Mid-span vertical rope spacer straps on each side.
	spacerHeight := ropeYs[2] - ropeYs[0] + 0.06
	spacerMidY := 0.5 * (ropeYs[0] + ropeYs[2])
	bs.ringCanvas.AddBox([3]float64{0, spacerMidY, pz - 0.14}, [3]float64{0.05, spacerHeight, 0.032}, 0, 0, 0)
	bs.ringCanvas.AddBox([3]float64{0, spacerMidY, -(pz - 0.14)}, [3]float64{0.05, spacerHeight, 0.032}, 0, 0, 0)
	bs.ringCanvas.AddBox([3]float64{px - 0.14, spacerMidY, 0}, [3]float64{0.032, spacerHeight, 0.05}, 0, 0, 0)
	bs.ringCanvas.AddBox([3]float64{-(px - 0.14), spacerMidY, 0}, [3]float64{0.032, spacerHeight, 0.05}, 0, 0, 0)

	// Corner ring steps ascending from y=0 to the apron on the front-right corner (+X/+Z).
	stepsCount := 3
	stepW := 0.78
	stepRun := 0.28
	stepBaseX := halfW + 0.16
	stepBaseZ := halfD - 0.64
	for s := 0; s < stepsCount; s++ {
		frac := float64(s+1) / float64(stepsCount+1)
		topY := deckY * frac
		sx := stepBaseX + float64(stepsCount-1-s)*stepRun
		// Steel riser legs.
		bs.paintedSteel.AddBox([3]float64{sx, topY * 0.5, stepBaseZ - stepW*0.42}, [3]float64{0.05, topY, 0.05}, 0, 0, 0)
		bs.paintedSteel.AddBox([3]float64{sx, topY * 0.5, stepBaseZ + stepW*0.42}, [3]float64{0.05, topY, 0.05}, 0, 0, 0)
		// Step steel tread + rubber non-slip pad.
		bs.paintedSteel.AddBox([3]float64{sx, topY - 0.02, stepBaseZ}, [3]float64{stepRun + 0.02, 0.04, stepW}, 0, 0, 0)
		bs.rubberFloor.AddBox([3]float64{sx, topY + 0.008, stepBaseZ}, [3]float64{stepRun - 0.02, 0.016, stepW - 0.04}, 0, 0, 0)
	}
	// Corner fighter stool resting on the deck inside the front-left corner.
	stoolX := -(px - 0.48)
	stoolZ := pz - 0.48
	bs.woodBench.AddCylinderBetween([3]float64{stoolX, deckY + 0.40, stoolZ}, [3]float64{stoolX, deckY + 0.45, stoolZ}, 0.17, 0.17, 12, true, true)
	for a := 0; a < 3; a++ {
		ang := float64(a)*2.0*math.Pi/3.0 + rng.Signed(0.2)
		lx := stoolX + math.Cos(ang)*0.12
		lz := stoolZ + math.Sin(ang)*0.12
		bs.chromeSteel.AddCylinderBetween([3]float64{lx, deckY, lz}, [3]float64{stoolX + math.Cos(ang)*0.08, deckY + 0.41, stoolZ + math.Sin(ang)*0.08}, 0.016, 0.016, 8, true, true)
	}
}

// gymkBuildSquatRack generates a heavy welded power cage with safety bars, J-hooks,
// loaded Olympic barbell, weight storage pegs, and overhead pull-up bar.
func gymkBuildSquatRack(bs *gymkBuilderSet, w, d, h float64, rng *gymkRNG) {
	cageW := w * 0.72
	cageD := d * 0.86
	halfW := cageW * 0.5
	halfD := cageD * 0.5
	postSz := 0.075

	// Rubber floor mat pads & welded H-base side runners.
	for _, sx := range []float64{-halfW, halfW} {
		bs.rubberFloor.AddBox([3]float64{sx, 0.015, 0}, [3]float64{0.18, 0.03, cageD + 0.16}, 0, 0, 0)
		bs.paintedSteel.AddBox([3]float64{sx, 0.03 + postSz*0.5, 0}, [3]float64{postSz, postSz, cageD + 0.08}, 0, 0, 0)
	}
	// Rear lower crossmember.
	bs.paintedSteel.AddBox([3]float64{0, 0.03 + postSz*0.5, -halfD}, [3]float64{cageW, postSz, postSz}, 0, 0, 0)

	// 4 heavy vertical steel uprights + upper perimeter beams.
	for _, sx := range []float64{-halfW, halfW} {
		for _, sz := range []float64{-halfD, halfD} {
			bs.paintedSteel.AddBox([3]float64{sx, 0.03 + (h-0.03)*0.5, sz}, [3]float64{postSz, h - 0.03, postSz}, 0, 0, 0)
			// Gusset collar at base.
			bs.matteIron.AddBox([3]float64{sx, 0.09, sz}, [3]float64{postSz + 0.03, 0.10, postSz + 0.03}, 0, 0, 0)
		}
		// Upper side rails.
		bs.paintedSteel.AddBox([3]float64{sx, h - postSz*0.5, 0}, [3]float64{postSz, postSz, cageD}, 0, 0, 0)
	}
	// Rear top crossbeam.
	bs.paintedSteel.AddBox([3]float64{0, h - postSz*0.5, -halfD}, [3]float64{cageW, postSz, postSz}, 0, 0, 0)
	// Front knurled chrome pull-up bar + angled neutral-grip handles.
	pullY := h - 0.06
	bs.chromeSteel.AddCylinderBetween([3]float64{-halfW, pullY, halfD}, [3]float64{halfW, pullY, halfD}, 0.020, 0.020, 12, true, true)
	for _, gx := range []float64{-0.26, 0.26} {
		bs.chromeSteel.AddCylinderBetween([3]float64{gx, pullY, halfD}, [3]float64{gx, pullY - 0.04, halfD + 0.18}, 0.017, 0.017, 10, true, true)
	}

	// Horizontal safety spotter bars with rubber top strips.
	safetyY := h * 0.36
	for _, sx := range []float64{-halfW, halfW} {
		bs.chromeSteel.AddCylinderBetween([3]float64{sx, safetyY, -halfD}, [3]float64{sx, safetyY, halfD}, 0.024, 0.024, 12, true, true)
		bs.rubberFloor.AddBox([3]float64{sx, safetyY + 0.024, 0}, [3]float64{0.045, 0.014, cageD - 0.12}, 0, 0, 0)
	}

	// J-hooks mounted on front uprights holding a loaded Olympic barbell.
	barY := h*0.60 + rng.Signed(0.04)
	barZ := halfD + 0.07
	for _, sx := range []float64{-halfW, halfW} {
		bs.matteIron.AddBox([3]float64{sx, barY - 0.03, halfD + 0.04}, [3]float64{0.088, 0.14, 0.12}, 0, 0, 0)
		bs.matteIron.AddBox([3]float64{sx, barY - 0.06, barZ + 0.02}, [3]float64{0.088, 0.04, 0.11}, 0, 0, 0)
		bs.matteIron.AddBox([3]float64{sx, barY - 0.01, barZ + 0.06}, [3]float64{0.088, 0.08, 0.028}, 0, 0, 0)
	}
	gymkAddBarbell(bs, 0, barY, barZ, max(2.15, w*1.28), 3)

	// Rear plate storage horns stocked with extra cast-iron plates.
	for _, sx := range []float64{-halfW, halfW} {
		outDir := math.Copysign(1, sx)
		for idx, py := range []float64{0.42, 0.88} {
			p0 := [3]float64{sx, py, -halfD}
			p1 := [3]float64{sx + outDir*0.24, py, -halfD}
			bs.chromeSteel.AddCylinderBetween(p0, p1, 0.022, 0.022, 10, true, true)
			pr := 0.18 - float64(idx)*0.035
			bs.matteIron.AddCylinderBetween(
				[3]float64{sx + outDir*0.05, py, -halfD},
				[3]float64{sx + outDir*0.14, py, -halfD},
				pr, pr, 14, true, true,
			)
		}
	}
}

// gymkBuildTreadmill generates a motorized running deck with belt, angled console mast,
// side handrails, and a glowing LED display panel.
func gymkBuildTreadmill(bs *gymkBuilderSet, w, d, h float64, rng *gymkRNG) {
	deckW := w * 0.88
	deckL := d * 0.94
	halfW := deckW * 0.5
	halfL := deckL * 0.5
	deckH := 0.14

	// Rubber leveling feet.
	for _, fx := range []float64{-halfW + 0.08, halfW - 0.08} {
		for _, fz := range []float64{-halfL + 0.14, halfL - 0.14} {
			bs.rubberFloor.AddCylinderBetween([3]float64{fx, 0, fz}, [3]float64{fx, 0.035, fz}, 0.055, 0.055, 10, true, true)
		}
	}

	// Main running deck frame & rubber belt.
	deckCenterY := 0.035 + deckH*0.5
	bs.paintedSteel.AddBox([3]float64{0, deckCenterY, 0.06}, [3]float64{deckW, deckH, deckL - 0.14}, 0, 0, 0)
	// Side foot-rest step strips.
	for _, sx := range []float64{-halfW + 0.065, halfW - 0.065} {
		bs.matteIron.AddBox([3]float64{sx, deckCenterY + deckH*0.5 + 0.008, 0.14}, [3]float64{0.10, 0.016, deckL - 0.42}, 0, 0, 0)
	}
	// Textured dark running belt + front/rear chrome rollers.
	beltW := deckW - 0.24
	beltL := deckL - 0.44
	beltY := deckCenterY + deckH*0.5 + 0.014
	bs.rubberFloor.AddBox([3]float64{0, beltY, 0.14}, [3]float64{beltW, 0.022, beltL}, 0, 0, 0)
	// Center alignment stripe on running belt.
	bs.accentLeather.AddBox([3]float64{0, beltY + 0.012, 0.14}, [3]float64{0.03, 0.004, beltL - 0.08}, 0, 0, 0)
	bs.chromeSteel.AddCylinderBetween([3]float64{-beltW * 0.5, deckCenterY + 0.02, halfL - 0.06}, [3]float64{beltW * 0.5, deckCenterY + 0.02, halfL - 0.06}, 0.042, 0.042, 12, true, true)

	// Front motor housing hood with cooling louvers.
	hoodZ := -halfL + 0.22
	hoodH := 0.24
	bs.paintedSteel.AddBox([3]float64{0, 0.035 + hoodH*0.5, hoodZ}, [3]float64{deckW + 0.04, hoodH, 0.44}, 0, 0, 0)
	for v := -2; v <= 2; v++ {
		bs.matteIron.AddBox([3]float64{float64(v) * 0.12, 0.035 + hoodH + 0.006, hoodZ}, [3]float64{0.05, 0.012, 0.30}, 0, 0, 0)
	}

	// Dual angled console masts rising from front motor housing.
	mastTopY := h * 0.84
	mastTopZ := -halfL + 0.34
	for _, sx := range []float64{-halfW + 0.05, halfW - 0.05} {
		bs.paintedSteel.AddCylinderBetween(
			[3]float64{sx, 0.18, -halfL + 0.14},
			[3]float64{sx, mastTopY, mastTopZ},
			0.038, 0.034, 10, true, true,
		)
		// Ergonomic chrome handrails extending back along deck.
		railY := h * 0.66
		railFront := [3]float64{sx, railY + 0.06, mastTopZ + 0.04}
		railBack := [3]float64{sx, railY - 0.04, mastTopZ + 0.58}
		bs.chromeSteel.AddCylinderBetween(railFront, railBack, 0.024, 0.024, 10, true, true)
		bs.rubberFloor.AddCylinderBetween(
			[3]float64{sx, railY + 0.02, mastTopZ + 0.24},
			[3]float64{sx, railY - 0.02, mastTopZ + 0.50},
			0.029, 0.029, 10, true, true,
		)
	}
	// Horizontal crossbar under console.
	bs.chromeSteel.AddCylinderBetween([3]float64{-halfW + 0.05, mastTopY - 0.12, mastTopZ + 0.06}, [3]float64{halfW - 0.05, mastTopY - 0.12, mastTopZ + 0.06}, 0.020, 0.020, 10, true, true)

	// Angled console head with accessory tray and glowing LED display.
	consoleCenter := [3]float64{0, h * 0.90, mastTopZ + 0.06}
	tiltX := -0.46 + rng.Signed(0.03)
	bs.paintedSteel.AddBox(consoleCenter, [3]float64{deckW + 0.06, 0.28, 0.12}, tiltX, 0, 0)
	// Dark bezel frame around screen.
	bezelOff := gymkRotEuler([3]float64{0, 0.01, 0.064}, tiltX, 0, 0)
	bs.rubberFloor.AddBox(gymkVecAdd(consoleCenter, bezelOff), [3]float64{deckW - 0.10, 0.20, 0.016}, tiltX, 0, 0)
	// Glowing LED main readout panel.
	screenOff := gymkRotEuler([3]float64{0, 0.02, 0.075}, tiltX, 0, 0)
	bs.console.AddBox(gymkVecAdd(consoleCenter, screenOff), [3]float64{deckW - 0.20, 0.13, 0.010}, tiltX, 0, 0)
	// Lower emissive quick-speed indicator bar.
	barOff := gymkRotEuler([3]float64{0, -0.065, 0.075}, tiltX, 0, 0)
	bs.console.AddBox(gymkVecAdd(consoleCenter, barOff), [3]float64{deckW - 0.34, 0.022, 0.010}, tiltX, 0, 0)
	// Emergency red magnetic stop clip.
	stopOff := gymkRotEuler([3]float64{0, -0.115, 0.075}, tiltX, 0, 0)
	bs.accentLeather.AddBox(gymkVecAdd(consoleCenter, stopOff), [3]float64{0.055, 0.036, 0.018}, tiltX, 0, 0)
}

// gymkBuildDumbbellRack generates a two-tier steel rack stocked with graduated hex dumbbells.
func gymkBuildDumbbellRack(bs *gymkBuilderSet, w, d, h float64, rng *gymkRNG) {
	halfW := w * 0.46
	halfD := d * 0.45

	// A-frame welded end stanchions + center support + rubber feet.
	xLegs := []float64{-halfW, 0, halfW}
	for _, lx := range xLegs {
		bs.rubberFloor.AddBox([3]float64{lx, 0.018, 0}, [3]float64{0.10, 0.036, d}, 0, 0, 0)
		bs.paintedSteel.AddBox([3]float64{lx, 0.065, 0}, [3]float64{0.06, 0.06, d - 0.06}, 0, 0, 0)
		// Rear vertical post & angled front post.
		bs.paintedSteel.AddCylinderBetween([3]float64{lx, 0.06, -halfD + 0.08}, [3]float64{lx, h * 0.90, -halfD + 0.14}, 0.032, 0.032, 8, true, true)
		bs.paintedSteel.AddCylinderBetween([3]float64{lx, 0.06, halfD - 0.06}, [3]float64{lx, h * 0.86, halfD - 0.22}, 0.030, 0.030, 8, true, true)
	}
	// Rear horizontal tie beam.
	bs.paintedSteel.AddBox([3]float64{0, 0.20, -halfD + 0.10}, [3]float64{halfW * 2, 0.05, 0.05}, 0, 0, 0)

	// Two angled steel trays with rubber anti-rattle front lips.
	tiers := []struct {
		y       float64
		z       float64
		minRad  float64
		maxRad  float64
		headThk float64
		count   int
	}{
		{y: h * 0.40, z: 0.06, minRad: 0.072, maxRad: 0.095, headThk: 0.072, count: 5},
		{y: h * 0.78, z: -0.05, minRad: 0.050, maxRad: 0.068, headThk: 0.055, count: 5},
	}

	trayLen := halfW*2 + 0.06
	for _, tier := range tiers {
		// Twin cradle rails + front lip.
		bs.paintedSteel.AddBox([3]float64{0, tier.y - 0.02, tier.z - 0.09}, [3]float64{trayLen, 0.036, 0.06}, 0.16, 0, 0)
		bs.paintedSteel.AddBox([3]float64{0, tier.y - 0.04, tier.z + 0.09}, [3]float64{trayLen, 0.036, 0.06}, 0.16, 0, 0)
		bs.rubberFloor.AddBox([3]float64{0, tier.y - 0.01, tier.z + 0.125}, [3]float64{trayLen, 0.045, 0.022}, 0.16, 0, 0)

		// Stock graduated hex dumbbells across the tray.
		span := trayLen - 0.24
		for i := 0; i < tier.count; i++ {
			t := float64(i) / float64(tier.count-1)
			dx := -span*0.5 + t*span
			rad := tier.minRad + (tier.maxRad-tier.minRad)*t
			dy := tier.y + rad*0.86
			jitterYaw := rng.Signed(0.05)
			gymkAddDumbbell(bs, dx, dy, tier.z, 0.135, rad, tier.headThk, jitterYaw)
		}
	}
}

// gymkBuildPunchingBag generates a heavy steel-frame floor stand suspending a chained
// leather heavy punching bag with stabilizing weight pegs.
func gymkBuildPunchingBag(bs *gymkBuilderSet, w, d, h float64, rng *gymkRNG) {
	halfW := w * 0.48
	halfD := d * 0.48
	tubeSz := 0.072

	// Heavy Y/H steel base frame resting on rubber floor pads.
	rearZ := -halfD + 0.12
	frontZ := halfD - 0.12
	// Rear crossbeam & twin forward stabilizer legs.
	bs.paintedSteel.AddBox([3]float64{0, 0.025 + tubeSz*0.5, rearZ}, [3]float64{w * 0.88, tubeSz, tubeSz}, 0, 0, 0)
	for _, sx := range []float64{-halfW + 0.12, halfW - 0.12} {
		bs.paintedSteel.AddCylinderBetween([3]float64{sx, 0.025 + tubeSz*0.5, rearZ}, [3]float64{sx, 0.025 + tubeSz*0.5, frontZ}, 0.036, 0.036, 8, true, true)
		bs.rubberFloor.AddBox([3]float64{sx, 0.015, frontZ}, [3]float64{0.15, 0.03, 0.15}, 0, 0, 0)
		bs.rubberFloor.AddBox([3]float64{sx, 0.015, rearZ}, [3]float64{0.15, 0.03, 0.15}, 0, 0, 0)
		// Stabilizing weight-plate anchor pegs with iron plates.
		bs.chromeSteel.AddCylinderBetween([3]float64{sx, 0.06, frontZ - 0.08}, [3]float64{sx, 0.30, frontZ - 0.08}, 0.018, 0.018, 10, true, true)
		bs.matteIron.AddCylinderBetween([3]float64{sx, 0.07, frontZ - 0.08}, [3]float64{sx, 0.14, frontZ - 0.08}, 0.15, 0.15, 14, true, true)
		bs.matteIron.AddCylinderBetween([3]float64{sx, 0.15, frontZ - 0.08}, [3]float64{sx, 0.21, frontZ - 0.08}, 0.12, 0.12, 14, true, true)
	}
	// Center spine beam.
	bs.paintedSteel.AddBox([3]float64{0, 0.025 + tubeSz*0.5, 0}, [3]float64{tubeSz, tubeSz, halfD * 1.45}, 0, 0, 0)
	bs.rubberFloor.AddBox([3]float64{0, 0.015, 0.10}, [3]float64{0.16, 0.03, 0.16}, 0, 0, 0)

	// Tall upright steel mast + diagonal bracing + cantilever top arm.
	mastTop := [3]float64{0, h - 0.06, rearZ + 0.06}
	bs.paintedSteel.AddBox([3]float64{0, (h - 0.06) * 0.5, rearZ + 0.06}, [3]float64{tubeSz, h - 0.10, tubeSz}, 0, 0, 0)
	// Lateral base braces.
	for _, sx := range []float64{-halfW + 0.16, halfW - 0.16} {
		bs.paintedSteel.AddCylinderBetween([3]float64{sx, 0.06, rearZ}, [3]float64{0, h * 0.36, rearZ + 0.06}, 0.028, 0.028, 8, true, true)
	}
	// Top cantilever arm extending forward over the center.
	hookPos := [3]float64{0, h - 0.06, 0.12}
	bs.paintedSteel.AddBox([3]float64{0, h - 0.06, (rearZ + 0.06 + hookPos[2]) * 0.5}, [3]float64{tubeSz, tubeSz, math.Abs(hookPos[2] - (rearZ + 0.06))}, 0, 0, 0)
	// Diagonal gusset under cantilever arm.
	bs.paintedSteel.AddCylinderBetween([3]float64{0, h - 0.44, rearZ + 0.06}, [3]float64{0, h - 0.08, -0.10}, 0.028, 0.028, 8, true, true)

	// Chrome swivel mount & 4-strand suspension chains.
	swivelY := h - 0.14
	bs.chromeSteel.AddCylinderBetween([3]float64{hookPos[0], h - 0.06, hookPos[2]}, [3]float64{hookPos[0], swivelY, hookPos[2]}, 0.020, 0.020, 10, true, true)
	bs.chromeSteel.AddSphere([3]float64{hookPos[0], swivelY, hookPos[2]}, 0.032, 0.032, 0.032, 6, 10)

	bagTopY := h * 0.72
	bagBotY := h * 0.24
	bagR := 0.195
	bagX := rng.Signed(0.015)
	bagZ := hookPos[2] + rng.Signed(0.015)
	for c := 0; c < 4; c++ {
		ang := float64(c)*math.Pi*0.5 + math.Pi*0.25
		ax := bagX + math.Cos(ang)*(bagR*0.78)
		az := bagZ + math.Sin(ang)*(bagR*0.78)
		bs.chromeSteel.AddCylinderBetween([3]float64{hookPos[0], swivelY, hookPos[2]}, [3]float64{ax, bagTopY + 0.02, az}, 0.010, 0.010, 6, true, true)
		// D-ring tab on bag rim.
		bs.chromeSteel.AddBox([3]float64{ax, bagTopY, az}, [3]float64{0.032, 0.045, 0.032}, 0, ang, 0)
	}

	// Heavy cylindrical stitched leather punching bag with rounded dome caps & contrast bands.
	bs.leather.AddCylinderBetween([3]float64{bagX, bagBotY, bagZ}, [3]float64{bagX, bagTopY, bagZ}, bagR, bagR*0.97, 16, true, true)
	bs.leather.AddSphere([3]float64{bagX, bagTopY, bagZ}, bagR*0.97, 0.08, bagR*0.97, 6, 14)
	bs.leather.AddSphere([3]float64{bagX, bagBotY, bagZ}, bagR, 0.09, bagR, 6, 14)
	// Contrasting leather reinforcement bands + center target band.
	for _, bandY := range []float64{bagTopY - 0.08, 0.5*(bagTopY+bagBotY) + 0.06, bagBotY + 0.08} {
		bs.accentLeather.AddCylinderBetween([3]float64{bagX, bandY - 0.035, bagZ}, [3]float64{bagX, bandY + 0.035, bagZ}, bagR+0.006, bagR+0.006, 16, true, true)
	}
	// Bottom tie-down bungee cord to base anchor.
	bs.ringRope.AddCylinderBetween([3]float64{bagX, bagBotY - 0.08, bagZ}, [3]float64{0, 0.08, 0.10}, 0.012, 0.012, 8, true, true)
	_ = mastTop
}

// gymkBuildBenchPress generates a padded leather flat bench with upright barbell stanchions
// and a loaded Olympic barbell.
func gymkBuildBenchPress(bs *gymkBuilderSet, w, d, h float64, rng *gymkRNG) {
	padY := 0.44
	padW := 0.32
	padL := 1.24
	padH := 0.085
	padCenterZ := 0.16

	// Wide front & rear floor stabilizer feet with rubber end caps.
	frontFootZ := padCenterZ + padL*0.44
	rearFootZ := -d * 0.36
	bs.paintedSteel.AddBox([3]float64{0, 0.055, frontFootZ}, [3]float64{0.58, 0.06, 0.07}, 0, 0, 0)
	bs.paintedSteel.AddBox([3]float64{0, 0.055, rearFootZ}, [3]float64{w * 0.86, 0.06, 0.07}, 0, 0, 0)
	for _, fx := range []float64{-0.29, 0.29} {
		bs.rubberFloor.AddBox([3]float64{fx, 0.025, frontFootZ}, [3]float64{0.09, 0.05, 0.11}, 0, 0, 0)
	}
	for _, fx := range []float64{-w * 0.43, w * 0.43} {
		bs.rubberFloor.AddBox([3]float64{fx, 0.025, rearFootZ}, [3]float64{0.10, 0.05, 0.12}, 0, 0, 0)
	}

	// Central steel spine & front support leg.
	bs.paintedSteel.AddBox([3]float64{0, 0.08, (frontFootZ + rearFootZ) * 0.5}, [3]float64{0.075, 0.075, frontFootZ - rearFootZ}, 0, 0, 0)
	bs.paintedSteel.AddBox([3]float64{0, padY * 0.5, frontFootZ}, [3]float64{0.07, padY - 0.06, 0.07}, 0, 0, 0)
	bs.paintedSteel.AddBox([3]float64{0, padY * 0.5, rearFootZ + 0.18}, [3]float64{0.07, padY - 0.06, 0.07}, 0, 0, 0)
	// Under-bench steel rails supporting cushion.
	bs.paintedSteel.AddBox([3]float64{0, padY - 0.06, padCenterZ}, [3]float64{0.20, 0.05, padL - 0.08}, 0, 0, 0)

	// Padded leather flat bench cushion + contrast side piping.
	bs.leather.AddBox([3]float64{0, padY, padCenterZ}, [3]float64{padW, padH, padL}, 0, 0, 0)
	bs.accentLeather.AddBox([3]float64{0, padY + padH*0.5 + 0.004, padCenterZ - padL*0.36}, [3]float64{padW - 0.04, 0.008, 0.22}, 0, 0, 0)

	// Twin rear upright barbell stanchions with gussets and stepped J-hook catches.
	stanchionX := w * 0.38
	barY := h*0.80 + rng.Signed(0.02)
	for _, sx := range []float64{-stanchionX, stanchionX} {
		bs.paintedSteel.AddBox([3]float64{sx, h * 0.48, rearFootZ}, [3]float64{0.072, h * 0.90, 0.072}, 0, 0, 0)
		// Diagonal support brace.
		bs.paintedSteel.AddCylinderBetween([3]float64{sx, 0.12, rearFootZ + 0.34}, [3]float64{sx, h * 0.52, rearFootZ}, 0.026, 0.026, 8, true, true)
		// Stepped barbell catches.
		bs.matteIron.AddBox([3]float64{sx, barY - 0.04, rearFootZ + 0.06}, [3]float64{0.082, 0.05, 0.13}, 0, 0, 0)
		bs.matteIron.AddBox([3]float64{sx, barY + 0.01, rearFootZ + 0.11}, [3]float64{0.082, 0.07, 0.025}, 0, 0, 0)
		// Secondary lower safety catch.
		bs.matteIron.AddBox([3]float64{sx, barY - 0.22, rearFootZ + 0.05}, [3]float64{0.080, 0.04, 0.10}, 0, 0, 0)
	}
	// Cross brace between stanchions.
	bs.paintedSteel.AddBox([3]float64{0, 0.32, rearFootZ}, [3]float64{stanchionX * 2, 0.055, 0.055}, 0, 0, 0)

	// Loaded Olympic barbell resting on the stanchion catches.
	gymkAddBarbell(bs, 0, barY+0.01, rearFootZ+0.06, max(2.10, w*1.58), 3)
}

// gymkBuildLockerBank generates a row of 4 louvered steel gym lockers on a plinth with
// number plates, chrome handles, and a wooden changing bench in front.
func gymkBuildLockerBank(bs *gymkBuilderSet, w, d, h float64, rng *gymkRNG) {
	lockerD := d * 0.56
	lockerZ := -d*0.5 + lockerD*0.5
	plinthH := 0.10
	bodyH := h - plinthH
	numLockers := 4
	bayW := w / float64(numLockers)

	// Recessed dark plinth base flush on y=0.
	bs.matteIron.AddBox([3]float64{0, plinthH * 0.5, lockerZ}, [3]float64{w - 0.04, plinthH, lockerD - 0.04}, 0, 0, 0)

	// Main steel locker carcass.
	bs.paintedSteel.AddBox([3]float64{0, plinthH + bodyH*0.5, lockerZ}, [3]float64{w, bodyH, lockerD}, 0, 0, 0)
	// Top cornice cap.
	bs.matteIron.AddBox([3]float64{0, h - 0.018, lockerZ}, [3]float64{w + 0.02, 0.036, lockerD + 0.02}, 0, 0, 0)

	// 4 individual louvered doors, number plates, and chrome latches.
	doorFrontZ := lockerZ + lockerD*0.5
	for i := 0; i < numLockers; i++ {
		cx := -w*0.5 + (float64(i)+0.5)*bayW
		doorW := bayW - 0.026
		doorH := bodyH - 0.06
		doorY := plinthH + bodyH*0.5

		// Slightly proud door leaf.
		bs.paintedSteel.AddBox([3]float64{cx, doorY, doorFrontZ + 0.010}, [3]float64{doorW, doorH, 0.020}, 0, 0, 0)

		// Top and bottom ventilation louver slats.
		for _, baseY := range []float64{plinthH + bodyH - 0.24, plinthH + 0.22} {
			for s := 0; s < 4; s++ {
				sy := baseY - float64(s)*0.032
				bs.matteIron.AddBox([3]float64{cx, sy, doorFrontZ + 0.022}, [3]float64{doorW * 0.68, 0.012, 0.014}, 0.35, 0, 0)
			}
		}

		// Number plate badge near top of door.
		bs.accentLeather.AddBox([3]float64{cx, plinthH + bodyH - 0.11, doorFrontZ + 0.022}, [3]float64{0.085, 0.042, 0.008}, 0, 0, 0)

		// Recessed chrome handle & padlock hasp on right edge of each door.
		hx := cx + doorW*0.36
		hy := plinthH + bodyH*0.52 + rng.Signed(0.005)
		bs.chromeSteel.AddBox([3]float64{hx, hy, doorFrontZ + 0.026}, [3]float64{0.028, 0.11, 0.022}, 0, 0, 0)
		bs.chromeSteel.AddCylinderBetween([3]float64{hx, hy - 0.02, doorFrontZ + 0.036}, [3]float64{hx, hy + 0.02, doorFrontZ + 0.052}, 0.009, 0.009, 8, true, true)
	}

	// Front wooden changing bench with steel legs and rubber feet.
	benchZ := d*0.5 - 0.19
	benchH := 0.44
	benchW := w * 0.94
	benchD := 0.36
	for _, lx := range []float64{-benchW * 0.42, 0, benchW * 0.42} {
		bs.rubberFloor.AddBox([3]float64{lx, 0.015, benchZ}, [3]float64{0.08, 0.03, benchD}, 0, 0, 0)
		bs.paintedSteel.AddBox([3]float64{lx, 0.03 + (benchH-0.07)*0.5, benchZ - benchD*0.38}, [3]float64{0.045, benchH - 0.07, 0.045}, 0, 0, 0)
		bs.paintedSteel.AddBox([3]float64{lx, 0.03 + (benchH-0.07)*0.5, benchZ + benchD*0.38}, [3]float64{0.045, benchH - 0.07, 0.045}, 0, 0, 0)
		bs.paintedSteel.AddBox([3]float64{lx, benchH - 0.06, benchZ}, [3]float64{0.045, 0.04, benchD}, 0, 0, 0)
	}
	// 3 varnished wooden seat slats.
	slatD := (benchD - 0.04) / 3.0
	for s := -1; s <= 1; s++ {
		sz := benchZ + float64(s)*(slatD+0.012)
		bs.woodBench.AddBox([3]float64{0, benchH - 0.02, sz}, [3]float64{benchW, 0.038, slatD}, 0, 0, 0)
	}
}

// gymkBuildFitnessStudio composes a complete curated gym vignette combining a boxing ring,
// squat rack, treadmill, dumbbell rack, punching bag, bench press, and locker bank on a
// vulcanized rubber studio floor with overhead lighting truss.
func gymkBuildFitnessStudio(bs *gymkBuilderSet, w, d, h float64, rng *gymkRNG) {
	floorH := 0.06
	// Vulcanized rubber gym floor platform with perimeter steel trim.
	bs.rubberFloor.AddBox([3]float64{0, floorH * 0.5, 0}, [3]float64{w, floorH, d}, 0, 0, 0)
	bs.paintedSteel.AddBox([3]float64{0, floorH * 0.45, d*0.5 + 0.03}, [3]float64{w + 0.08, floorH * 0.9, 0.06}, 0, 0, 0)
	bs.paintedSteel.AddBox([3]float64{0, floorH * 0.45, -(d*0.5 + 0.03)}, [3]float64{w + 0.08, floorH * 0.9, 0.06}, 0, 0, 0)
	bs.paintedSteel.AddBox([3]float64{w*0.5 + 0.03, floorH * 0.45, 0}, [3]float64{0.06, floorH * 0.9, d + 0.08}, 0, 0, 0)
	bs.paintedSteel.AddBox([3]float64{-(w*0.5 + 0.03), floorH * 0.45, 0}, [3]float64{0.06, floorH * 0.9, d + 0.08}, 0, 0, 0)

	// Overhead steel light gantry & glowing LED studio light strips framing the ring.
	gantryX := -w * 0.18
	gantryZ := -d * 0.04
	gantryW := 5.40
	gantryD := 5.40
	gantryY := h - 0.14
	for _, sx := range []float64{-gantryW * 0.5, gantryW * 0.5} {
		for _, sz := range []float64{-gantryD * 0.5, gantryD * 0.5} {
			bs.paintedSteel.AddBox([3]float64{gantryX + sx, floorH + (gantryY-floorH)*0.5, gantryZ + sz}, [3]float64{0.10, gantryY - floorH, 0.10}, 0, 0, 0)
		}
		bs.paintedSteel.AddBox([3]float64{gantryX + sx, gantryY, gantryZ}, [3]float64{0.10, 0.12, gantryD}, 0, 0, 0)
		bs.console.AddBox([3]float64{gantryX + sx, gantryY - 0.075, gantryZ}, [3]float64{0.05, 0.03, gantryD - 0.40}, 0, 0, 0)
	}
	for _, sz := range []float64{-gantryD * 0.5, gantryD * 0.5} {
		bs.paintedSteel.AddBox([3]float64{gantryX, gantryY, gantryZ + sz}, [3]float64{gantryW, 0.12, 0.10}, 0, 0, 0)
		bs.console.AddBox([3]float64{gantryX, gantryY - 0.075, gantryZ + sz}, [3]float64{gantryW - 0.40, 0.03, 0.05}, 0, 0, 0)
	}

	// 1. Hero boxing ring in the left/center-left zone.
	var ringSet gymkBuilderSet
	gymkBuildBoxingRing(&ringSet, 5.20, 5.20, 2.25, rng)
	gymkMergeSet(bs, &ringSet, gantryX, floorH, gantryZ, 1.0, 0)

	// 2. Squat rack in the back-right strength zone.
	var rackSet gymkBuilderSet
	gymkBuildSquatRack(&rackSet, 1.65, 1.55, 2.28, rng)
	gymkMergeSet(bs, &rackSet, w*0.28, floorH, -d*0.30, 1.0, -0.20)

	// 3. Bench press in the mid-right strength zone.
	var benchSet gymkBuilderSet
	gymkBuildBenchPress(&benchSet, 1.35, 1.75, 1.32, rng)
	gymkMergeSet(bs, &benchSet, w*0.28, floorH, 0.40, 1.0, -math.Pi*0.5)

	// 4. Dumbbell rack along the far-right wall.
	var dbSet gymkBuilderSet
	gymkBuildDumbbellRack(&dbSet, 1.85, 0.72, 0.92, rng)
	gymkMergeSet(bs, &dbSet, w*0.42, floorH, 0.40, 1.0, -math.Pi*0.5)

	// 5. Treadmill in the front-right cardio zone.
	var tmSet gymkBuilderSet
	gymkBuildTreadmill(&tmSet, 0.95, 2.05, 1.48, rng)
	gymkMergeSet(bs, &tmSet, w*0.28, floorH, d*0.30, 1.0, math.Pi)

	// 6. Punching bag in the front-left corner.
	var bagSet gymkBuilderSet
	gymkBuildPunchingBag(&bagSet, 1.35, 1.35, 2.25, rng)
	gymkMergeSet(bs, &bagSet, -w*0.36, floorH, d*0.34, 1.0, 0.45)

	// 7. Locker bank along the back-center wall.
	var lockerSet gymkBuilderSet
	gymkBuildLockerBank(&lockerSet, 1.68, 0.88, 1.98, rng)
	gymkMergeSet(bs, &lockerSet, 0.40, floorH, -d*0.40, 1.0, 0)
}

// BuildGym generates a deterministic procedural gym, fitness studio, or boxing ring
// prop aligned flush to y = 0 with clean UVs, outward unit normals, tangents, and
// multi-material PBR slots.
func BuildGym(opts GymOptions) (*scenemodel.Built, GymReport, error) {
	norm, err := gymkResolveOpts(opts)
	if err != nil {
		return nil, GymReport{}, err
	}

	rng := gymkNewRNG(norm.seed)
	var bs gymkBuilderSet

	switch norm.preset {
	case GymTypeBoxingRing:
		gymkBuildBoxingRing(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case GymTypeSquatRack:
		gymkBuildSquatRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case GymTypeTreadmill:
		gymkBuildTreadmill(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case GymTypeDumbbellRack:
		gymkBuildDumbbellRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case GymTypePunchingBag:
		gymkBuildPunchingBag(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case GymTypeBenchPress:
		gymkBuildBenchPress(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case GymTypeLockerBank:
		gymkBuildLockerBank(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case GymTypeFitnessStudio:
		gymkBuildFitnessStudio(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := gymkSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range gymkAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type gymkSlot struct {
		name      string
		builder   *gymkMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []gymkSlot{
		{
			name:      "ring_canvas",
			builder:   &bs.ringCanvas,
			color:     pal.ringCanvas,
			roughness: 0.88,
			metallic:  0.0,
		},
		{
			name:      "stitched_leather",
			builder:   &bs.leather,
			color:     pal.leather,
			roughness: 0.48,
			metallic:  0.02,
		},
		{
			name:      "accent_leather",
			builder:   &bs.accentLeather,
			color:     pal.accentLeather,
			roughness: 0.44,
			metallic:  0.04,
		},
		{
			name:      "matte_iron",
			builder:   &bs.matteIron,
			color:     pal.matteIron,
			roughness: 0.68,
			metallic:  0.78,
		},
		{
			name:      "chrome_steel",
			builder:   &bs.chromeSteel,
			color:     pal.chromeSteel,
			roughness: 0.16,
			metallic:  0.96,
		},
		{
			name:      "rubber_floor",
			builder:   &bs.rubberFloor,
			color:     pal.rubberFloor,
			roughness: 0.86,
			metallic:  0.02,
		},
		{
			name:      "painted_steel",
			builder:   &bs.paintedSteel,
			color:     pal.paintedSteel,
			roughness: 0.38,
			metallic:  0.55,
		},
		{
			name:      "ring_rope",
			builder:   &bs.ringRope,
			color:     pal.ringRope,
			roughness: 0.76,
			metallic:  0.0,
		},
		{
			name:      "wood_bench",
			builder:   &bs.woodBench,
			color:     pal.woodBench,
			roughness: 0.56,
			metallic:  0.0,
		},
		{
			name:      "console_emissive",
			builder:   &bs.console,
			color:     pal.consoleBase,
			roughness: 0.20,
			metallic:  0.05,
			emissive:  pal.consoleEmit,
		},
	}

	var (
		parts       []scenemodel.Part
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasUVs      = true
		hasTangents = true
		hasEmissive = false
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
			return nil, GymReport{}, fmt.Errorf("scene: gym %s %s tangents: %w", norm.preset, sl.name, err)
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
		if sl.emissive.X > 0 || sl.emissive.Y > 0 || sl.emissive.Z > 0 {
			hasEmissive = true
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
		return nil, GymReport{}, fmt.Errorf("scene: gym %q produced no geometry", norm.preset)
	}

	nodeName := "gym_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, GymReport{}, err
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

	report := GymReport{
		Type:        norm.preset,
		Style:       norm.style,
		Width:       gymkRound6(bounds.Max[0] - bounds.Min[0]),
		Depth:       gymkRound6(bounds.Max[2] - bounds.Min[2]),
		Height:      gymkRound6(bounds.Max[1] - bounds.Min[1]),
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
		HasEmissive: hasEmissive,
	}
	return built, report, nil
}

// BuildGymSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated gym or
// boxing prop GLB asset under style-matched arena lighting with hero camera framing.
func BuildGymSceneDoc(glbRelPath string, report GymReport) *sceneformat.SceneDoc {
	_, pal, err := gymkResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = gymkResolveStyle(DefaultGymStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.55)

	az := 0.52
	el := 0.28
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.6, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := gymkLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(120.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.78)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "gym_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    gymkRoundF32(camX),
			Y:    gymkRoundF32(camY),
			PosZ: gymkRoundF32(camZ),
			RotX: gymkRoundF32(camPitch),
			RotY: gymkRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "gym_key",
			Name: "Arena Key Light",
			X:    gymkRoundF32(cx - dist*0.55),
			Y:    gymkRoundF32(cy + dist*1.20),
			PosZ: gymkRoundF32(cz + dist*0.55),
			RotX: -0.82,
			RotY: -0.58,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "gym_rim",
			Name: "Studio Rim Light",
			X:    gymkRoundF32(cx + dist*0.80),
			Y:    gymkRoundF32(cy + dist*0.52),
			PosZ: gymkRoundF32(cz - dist*0.80),
			RotX: -0.34,
			RotY: 2.38,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "ring_accent",
			Name: "Overhead Accent Light",
			X:    gymkRoundF32(cx),
			Y:    gymkRoundF32(max(1.8, spanY*1.35)),
			PosZ: gymkRoundF32(cz + spanZ*0.18),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     gymkRoundF32(max(6.0, radius*3.2)),
			},
		},
		{
			ID:    modelID,
			Name:  "Gym " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Gym Props - " + report.Type,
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
				Color:         pal.fogHex,
				Density:       fogDensity,
				MaxOpacity:    &fogMaxOp,
				HeightEnabled: true,
				HeightBase:    0,
				HeightFalloff: 0.25,
				HeightDensity: fogDensity,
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

// BuildGymSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated gym or boxing prop asset.
func BuildGymSceneYAML(glbRelPath string, report GymReport) ([]byte, error) {
	doc := BuildGymSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate gym scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode gym scene: %w", err)
	}
	return raw, nil
}

func gymkLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(gymkClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func gymkRound6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}

func gymkRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
