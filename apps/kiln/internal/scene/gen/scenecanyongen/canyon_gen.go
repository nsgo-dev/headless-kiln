package scenecanyongen

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural red-rock canyon, mesa, hoodoo, and frontier prop presets for BuildCanyon.
const (
	CanyonTypeMesaButte     = "mesa-butte"
	CanyonTypeHoodooSpire   = "hoodoo-spire"
	CanyonTypeCanyonArch    = "canyon-arch"
	CanyonTypeSlotWall      = "slot-wall"
	CanyonTypeDryGulch      = "dry-gulch"
	CanyonTypeWaterTower    = "water-tower"
	CanyonTypeMineTrestle   = "mine-trestle"
	CanyonTypeCanyonDiorama = "canyon-diorama"
)

// Supported desert canyon rock and lighting styles for BuildCanyon.
const (
	CanyonStyleSedonaRed    = "sedona-red"
	CanyonStyleUtahOchre    = "utah-ochre"
	CanyonStyleMarsRust     = "mars-rust"
	CanyonStyleMoonlitSlate = "moonlit-slate"
)

// Defaults for procedural red-rock canyon generation.
const (
	DefaultCanyonType  = CanyonTypeMesaButte
	DefaultCanyonStyle = CanyonStyleSedonaRed
	DefaultCanyonSeed  = int64(1)
)

// CanyonTypes returns all 8 supported canyon and frontier prop presets in canonical order.
func CanyonTypes() []string {
	return []string{
		CanyonTypeMesaButte,
		CanyonTypeHoodooSpire,
		CanyonTypeCanyonArch,
		CanyonTypeSlotWall,
		CanyonTypeDryGulch,
		CanyonTypeWaterTower,
		CanyonTypeMineTrestle,
		CanyonTypeCanyonDiorama,
	}
}

// CanyonStyles returns all 4 supported canyon color and lighting styles in canonical order.
func CanyonStyles() []string {
	return []string{
		CanyonStyleSedonaRed,
		CanyonStyleUtahOchre,
		CanyonStyleMarsRust,
		CanyonStyleMoonlitSlate,
	}
}

// CanyonOptions configures procedural red-rock canyon, mesa, hoodoo spire, and
// western frontier prop generation. Generated assets rest flush on y = 0 with
// deterministic geometry, clean UVs, outward unit normals, tangents, and
// stratified multi-material PBR slots.
type CanyonOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// CanyonReport summarizes a generated procedural canyon asset.
type CanyonReport struct {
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

type cnynDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func cnynDefaultDims(preset string) (cnynDefaults, bool) {
	switch preset {
	case CanyonTypeMesaButte:
		return cnynDefaults{Width: 12.0, Depth: 10.0, Height: 6.4}, true
	case CanyonTypeHoodooSpire:
		return cnynDefaults{Width: 3.4, Depth: 3.4, Height: 6.8}, true
	case CanyonTypeCanyonArch:
		return cnynDefaults{Width: 11.5, Depth: 4.6, Height: 6.6}, true
	case CanyonTypeSlotWall:
		return cnynDefaults{Width: 10.0, Depth: 3.8, Height: 7.5}, true
	case CanyonTypeDryGulch:
		return cnynDefaults{Width: 9.0, Depth: 7.5, Height: 3.6}, true
	case CanyonTypeWaterTower:
		return cnynDefaults{Width: 4.4, Depth: 4.4, Height: 8.2}, true
	case CanyonTypeMineTrestle:
		return cnynDefaults{Width: 11.0, Depth: 3.6, Height: 4.6}, true
	case CanyonTypeCanyonDiorama:
		return cnynDefaults{Width: 18.0, Depth: 15.0, Height: 8.8}, true
	default:
		return cnynDefaults{}, false
	}
}

type cnynStyleSpec struct {
	rockDeepRGB    [3]float32
	rockMidRGB     [3]float32
	rockLightRGB   [3]float32
	caprockRGB     [3]float32
	talusDustRGB   [3]float32
	dryClayRGB     [3]float32
	cactusRGB      [3]float32
	sageRGB        [3]float32
	timberLightRGB [3]float32
	timberDarkRGB  [3]float32
	rustedIronRGB  [3]float32
	lanternRGB     [3]float32
	lanternGlow    float32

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

func cnynResolveStyle(name string) (string, cnynStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultCanyonStyle
	}
	switch s {
	case CanyonStyleSedonaRed:
		return s, cnynStyleSpec{
			rockDeepRGB:    [3]float32{0.56, 0.20, 0.13},
			rockMidRGB:     [3]float32{0.73, 0.31, 0.19},
			rockLightRGB:   [3]float32{0.85, 0.51, 0.34},
			caprockRGB:     [3]float32{0.36, 0.14, 0.10},
			talusDustRGB:   [3]float32{0.77, 0.47, 0.32},
			dryClayRGB:     [3]float32{0.64, 0.39, 0.26},
			cactusRGB:      [3]float32{0.23, 0.40, 0.21},
			sageRGB:        [3]float32{0.44, 0.48, 0.34},
			timberLightRGB: [3]float32{0.54, 0.42, 0.31},
			timberDarkRGB:  [3]float32{0.30, 0.21, 0.15},
			rustedIronRGB:  [3]float32{0.42, 0.23, 0.16},
			lanternRGB:     [3]float32{1.00, 0.72, 0.28},
			lanternGlow:    1.45,
			skyZenith:      "#2e64ad",
			skyHorizon:     "#f0b884",
			skyGround:      "#6e3722",
			fogColor:       "#e3a97e",
			keyHex:         "#ffe4bc",
			fillHex:        "#d99b72",
			ambientHex:     "#c48d6c",
			keyIntensity:   2.65,
			fillInt:        0.95,
			ambientInt:     0.50,
			iblInt:         0.62,
			fogDensity:     0.0045,
		}, nil
	case CanyonStyleUtahOchre:
		return s, cnynStyleSpec{
			rockDeepRGB:    [3]float32{0.55, 0.29, 0.14},
			rockMidRGB:     [3]float32{0.79, 0.49, 0.22},
			rockLightRGB:   [3]float32{0.89, 0.72, 0.47},
			caprockRGB:     [3]float32{0.37, 0.22, 0.12},
			talusDustRGB:   [3]float32{0.83, 0.64, 0.41},
			dryClayRGB:     [3]float32{0.69, 0.52, 0.33},
			cactusRGB:      [3]float32{0.25, 0.41, 0.20},
			sageRGB:        [3]float32{0.48, 0.50, 0.33},
			timberLightRGB: [3]float32{0.58, 0.47, 0.34},
			timberDarkRGB:  [3]float32{0.33, 0.24, 0.16},
			rustedIronRGB:  [3]float32{0.45, 0.27, 0.17},
			lanternRGB:     [3]float32{1.00, 0.76, 0.34},
			lanternGlow:    1.30,
			skyZenith:      "#3676bf",
			skyHorizon:     "#f2d7a4",
			skyGround:      "#78532f",
			fogColor:       "#e6cfa3",
			keyHex:         "#fff0cc",
			fillHex:        "#e0bd89",
			ambientHex:     "#ccae82",
			keyIntensity:   2.75,
			fillInt:        1.00,
			ambientInt:     0.54,
			iblInt:         0.65,
			fogDensity:     0.0038,
		}, nil
	case CanyonStyleMarsRust:
		return s, cnynStyleSpec{
			rockDeepRGB:    [3]float32{0.39, 0.14, 0.09},
			rockMidRGB:     [3]float32{0.62, 0.25, 0.16},
			rockLightRGB:   [3]float32{0.78, 0.46, 0.32},
			caprockRGB:     [3]float32{0.24, 0.12, 0.11},
			talusDustRGB:   [3]float32{0.69, 0.35, 0.24},
			dryClayRGB:     [3]float32{0.53, 0.26, 0.18},
			cactusRGB:      [3]float32{0.32, 0.34, 0.24},
			sageRGB:        [3]float32{0.48, 0.36, 0.28},
			timberLightRGB: [3]float32{0.46, 0.33, 0.27},
			timberDarkRGB:  [3]float32{0.25, 0.17, 0.14},
			rustedIronRGB:  [3]float32{0.48, 0.20, 0.13},
			lanternRGB:     [3]float32{1.00, 0.56, 0.24},
			lanternGlow:    1.65,
			skyZenith:      "#6b3324",
			skyHorizon:     "#d98762",
			skyGround:      "#4d2217",
			fogColor:       "#cc7c58",
			keyHex:         "#ffd2b0",
			fillHex:        "#c97250",
			ambientHex:     "#a86248",
			keyIntensity:   2.35,
			fillInt:        0.85,
			ambientInt:     0.44,
			iblInt:         0.52,
			fogDensity:     0.0072,
		}, nil
	case CanyonStyleMoonlitSlate:
		return s, cnynStyleSpec{
			rockDeepRGB:    [3]float32{0.18, 0.20, 0.26},
			rockMidRGB:     [3]float32{0.29, 0.32, 0.41},
			rockLightRGB:   [3]float32{0.46, 0.50, 0.60},
			caprockRGB:     [3]float32{0.12, 0.14, 0.19},
			talusDustRGB:   [3]float32{0.34, 0.37, 0.45},
			dryClayRGB:     [3]float32{0.24, 0.27, 0.34},
			cactusRGB:      [3]float32{0.15, 0.25, 0.22},
			sageRGB:        [3]float32{0.27, 0.33, 0.36},
			timberLightRGB: [3]float32{0.32, 0.33, 0.38},
			timberDarkRGB:  [3]float32{0.17, 0.18, 0.22},
			rustedIronRGB:  [3]float32{0.27, 0.24, 0.26},
			lanternRGB:     [3]float32{1.00, 0.74, 0.30},
			lanternGlow:    2.55,
			skyZenith:      "#090e1f",
			skyHorizon:     "#233354",
			skyGround:      "#121724",
			fogColor:       "#1b2640",
			keyHex:         "#c4dcff",
			fillHex:        "#6f8fbf",
			ambientHex:     "#3b4b70",
			keyIntensity:   1.55,
			fillInt:        0.72,
			ambientInt:     0.32,
			iblInt:         0.40,
			fogDensity:     0.0055,
		}, nil
	default:
		return "", cnynStyleSpec{}, fmt.Errorf("scene: unsupported canyon style %q (want one of: %s)", name, strings.Join(CanyonStyles(), ", "))
	}
}

type cnynResolvedOpts struct {
	preset  string
	style   string
	palette cnynStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims cnynDefaults
	seed    int64
}

func cnynIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func cnynResolveOptions(opts CanyonOptions) (cnynResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultCanyonType
	}
	defs, ok := cnynDefaultDims(preset)
	if !ok {
		return cnynResolvedOpts{}, fmt.Errorf("scene: unsupported canyon type %q (want one of: %s)", opts.Type, strings.Join(CanyonTypes(), ", "))
	}

	styleName, pal, err := cnynResolveStyle(opts.Style)
	if err != nil {
		return cnynResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !cnynIsPosFinite(w) {
		return cnynResolvedOpts{}, fmt.Errorf("scene: canyon width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !cnynIsPosFinite(d) {
		return cnynResolvedOpts{}, fmt.Errorf("scene: canyon depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !cnynIsPosFinite(h) {
		return cnynResolvedOpts{}, fmt.Errorf("scene: canyon height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultCanyonSeed
	}

	return cnynResolvedOpts{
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

// cnynRNG is a deterministic xorshift64* PRNG for canyon asset generation.
type cnynRNG struct {
	state uint64
}

func cnynNewRNG(seed int64) *cnynRNG {
	s := uint64(seed) ^ 0x43414e594f4e3238
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &cnynRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *cnynRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *cnynRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *cnynRNG) Signed(amp float64) float64 {
	return (r.Unit()*2.0 - 1.0) * amp
}

func (r *cnynRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// cnynMeshBuilder accumulates positions, normals, UVs, and triangle indices for one PBR material slot.
type cnynMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type cnynBuilderSet struct {
	rockDeep    cnynMeshBuilder
	rockMid     cnynMeshBuilder
	rockLight   cnynMeshBuilder
	caprock     cnynMeshBuilder
	talusDust   cnynMeshBuilder
	dryClay     cnynMeshBuilder
	cactus      cnynMeshBuilder
	sage        cnynMeshBuilder
	timberLight cnynMeshBuilder
	timberDark  cnynMeshBuilder
	rustedIron  cnynMeshBuilder
	lanternGlow cnynMeshBuilder
}

func (bs *cnynBuilderSet) AllBuilders() []*cnynMeshBuilder {
	return []*cnynMeshBuilder{
		&bs.rockDeep, &bs.rockMid, &bs.rockLight, &bs.caprock,
		&bs.talusDust, &bs.dryClay, &bs.cactus, &bs.sage,
		&bs.timberLight, &bs.timberDark, &bs.rustedIron, &bs.lanternGlow,
	}
}

func (bs *cnynBuilderSet) strataBuilder(layer int) *cnynMeshBuilder {
	switch layer % 4 {
	case 0:
		return &bs.rockDeep
	case 1:
		return &bs.rockMid
	case 2:
		return &bs.rockLight
	default:
		return &bs.rockMid
	}
}

func cnynVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func cnynVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func cnynVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func cnynVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func cnynVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func cnynVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func cnynVecNorm(a [3]float64) [3]float64 {
	l := cnynVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func cnynToVec3(a [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
}

func cnynClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func cnynRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func cnynOrthoBasis(axis [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(cnynVecDot(axis, up)) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := cnynVecNorm(cnynVecCross(up, axis))
	v := cnynVecNorm(cnynVecCross(axis, u))
	return u, v
}

func (b *cnynMeshBuilder) AddQuad(a, bPt, c, d [3]float64, uvScale float64) {
	e1 := cnynVecSub(bPt, a)
	e2 := cnynVecSub(d, a)
	cr := cnynVecCross(e1, e2)
	if cnynVecLen(cr) < 1e-10 {
		return
	}
	n := cnynVecNorm(cr)
	uLen := cnynVecLen(e1) * uvScale
	vLen := cnynVecLen(e2) * uvScale
	if uLen < 1e-4 {
		uLen = 1
	}
	if vLen < 1e-4 {
		vLen = 1
	}
	base := uint32(len(b.Pos))
	nv := cnynToVec3(n)
	b.Pos = append(b.Pos, cnynToVec3(a), cnynToVec3(bPt), cnynToVec3(c), cnynToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uLen), Y: 0},
		math3d.Vec2{X: float32(uLen), Y: float32(vLen)},
		math3d.Vec2{X: 0, Y: float32(vLen)},
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *cnynMeshBuilder) AddTri(a, bPt, c [3]float64, uvScale float64) {
	e1 := cnynVecSub(bPt, a)
	e2 := cnynVecSub(c, a)
	cr := cnynVecCross(e1, e2)
	if cnynVecLen(cr) < 1e-10 {
		return
	}
	n := cnynVecNorm(cr)
	uLen := cnynVecLen(e1) * uvScale
	vLen := cnynVecLen(e2) * uvScale
	if uLen < 1e-4 {
		uLen = 1
	}
	if vLen < 1e-4 {
		vLen = 1
	}
	base := uint32(len(b.Pos))
	nv := cnynToVec3(n)
	b.Pos = append(b.Pos, cnynToVec3(a), cnynToVec3(bPt), cnynToVec3(c))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uLen), Y: 0},
		math3d.Vec2{X: float32(uLen * 0.5), Y: float32(vLen)},
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *cnynMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

	b.AddQuad(p001, p101, p111, p011, 1.0)
	b.AddQuad(p100, p000, p010, p110, 1.0)
	b.AddQuad(p101, p100, p110, p111, 1.0)
	b.AddQuad(p000, p001, p011, p010, 1.0)
	b.AddQuad(p011, p111, p110, p010, 1.0)
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

func (b *cnynMeshBuilder) AddOrientedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	if sx < 1e-5 || sy < 1e-5 || sz < 1e-5 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(lx, ly, lz float64) [3]float64 {
		return cnynVecAdd(center, cnynRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
	}
	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	b.AddQuad(p001, p101, p111, p011, 1.0)
	b.AddQuad(p100, p000, p010, p110, 1.0)
	b.AddQuad(p101, p100, p110, p111, 1.0)
	b.AddQuad(p000, p001, p011, p010, 1.0)
	b.AddQuad(p011, p111, p110, p010, 1.0)
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

func (b *cnynMeshBuilder) AddBeamBetween(p0, p1 [3]float64, width, depth float64) {
	diff := cnynVecSub(p1, p0)
	length := cnynVecLen(diff)
	if length < 1e-5 || width < 1e-5 || depth < 1e-5 {
		return
	}
	axis := cnynVecScale(diff, 1.0/length)
	u, v := cnynOrthoBasis(axis)
	hw, hd := width*0.5, depth*0.5
	corner := func(p [3]float64, su, sv float64) [3]float64 {
		return cnynVecAdd(p, cnynVecAdd(cnynVecScale(u, su*hw), cnynVecScale(v, sv*hd)))
	}
	a0 := corner(p0, -1, -1)
	b0 := corner(p0, 1, -1)
	c0 := corner(p0, 1, 1)
	d0 := corner(p0, -1, 1)
	a1 := corner(p1, -1, -1)
	b1 := corner(p1, 1, -1)
	c1 := corner(p1, 1, 1)
	d1 := corner(p1, -1, 1)

	// Side faces (outward since u x v = axis).
	b.AddQuad(a0, b0, b1, a1, 0.8)
	b.AddQuad(b0, c0, c1, b1, 0.8)
	b.AddQuad(c0, d0, d1, c1, 0.8)
	b.AddQuad(d0, a0, a1, d1, 0.8)
	// End caps.
	b.AddQuad(a0, d0, c0, b0, 0.8)
	b.AddQuad(a1, b1, c1, d1, 0.8)
}

func (b *cnynMeshBuilder) AddCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int) {
	if segs < 5 {
		segs = 5
	}
	diff := cnynVecSub(p1, p0)
	length := cnynVecLen(diff)
	if length < 1e-5 || (r0 < 1e-5 && r1 < 1e-5) {
		return
	}
	axis := cnynVecScale(diff, 1.0/length)
	u, v := cnynOrthoBasis(axis)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := range segs {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := cnynVecAdd(cnynVecScale(u, ca), cnynVecScale(v, sa))
		ring0[i] = cnynVecAdd(p0, cnynVecScale(dir, r0))
		ring1[i] = cnynVecAdd(p1, cnynVecScale(dir, r1))
	}

	for i := range segs {
		j := (i + 1) % segs
		b.AddQuad(ring0[i], ring0[j], ring1[j], ring1[i], 0.8)
	}
	if r0 > 1e-5 {
		for i := 1; i < segs-1; i++ {
			b.AddTri(ring0[0], ring0[i+1], ring0[i], 0.8)
		}
	}
	if r1 > 1e-5 {
		for i := 1; i < segs-1; i++ {
			b.AddTri(ring1[0], ring1[i], ring1[i+1], 0.8)
		}
	}
}

// addRingBand connects two horizontal rings (ring0 lower, ring1 upper) whose vertices
// are ordered counter-clockwise when viewed from +Y (x = r*cos(t), z = -r*sin(t)).
// Outward normals point radially away from the center axis.
func (b *cnynMeshBuilder) addRingBand(ring0, ring1 [][3]float64, capBottom, capTop bool, uvScale float64) {
	n := len(ring0)
	if n < 3 || len(ring1) != n {
		return
	}
	for i := range n {
		j := (i + 1) % n
		b.AddQuad(ring0[i], ring0[j], ring1[j], ring1[i], uvScale)
	}
	if capBottom {
		var center [3]float64
		for _, p := range ring0 {
			center = cnynVecAdd(center, p)
		}
		center = cnynVecScale(center, 1.0/float64(n))
		for i := range n {
			j := (i + 1) % n
			b.AddTri(center, ring0[j], ring0[i], uvScale)
		}
	}
	if capTop {
		var center [3]float64
		for _, p := range ring1 {
			center = cnynVecAdd(center, p)
		}
		center = cnynVecScale(center, 1.0/float64(n))
		for i := range n {
			j := (i + 1) % n
			b.AddTri(center, ring1[i], ring1[j], uvScale)
		}
	}
}

// addBoulder creates an angular, faceted desert boulder centered at center with
// semi-axes (rx, ry, rz) and deterministic surface displacement.
func (b *cnynMeshBuilder) AddBoulder(center [3]float64, rx, ry, rz float64, rng *cnynRNG) {
	const (
		segs  = 10
		rings = 6
	)
	phaseA := rng.RangeF(0, 2*math.Pi)
	phaseB := rng.RangeF(0, 2*math.Pi)
	phaseC := rng.RangeF(0, 2*math.Pi)

	ringPts := make([][][3]float64, rings+1)
	for r := 0; r <= rings; r++ {
		phi := -0.5*math.Pi + math.Pi*float64(r)/float64(rings)
		cp := math.Cos(phi)
		sp := math.Sin(phi)
		ring := make([][3]float64, segs)
		for s := range segs {
			th := 2.0 * math.Pi * float64(s) / float64(segs)
			nx := cp * math.Cos(th)
			ny := sp
			nz := -cp * math.Sin(th)
			// Flatten underside slightly so boulders seat firmly on ground.
			if ny < -0.25 {
				ny = -0.25 + (ny+0.25)*0.45
			}
			disp := 1.0 +
				0.14*math.Sin(3.0*th+phaseA)*cp +
				0.10*math.Cos(2.0*th-2.0*phi+phaseB) +
				0.07*math.Sin(5.0*th+3.0*phi+phaseC)
			ring[s] = [3]float64{
				center[0] + nx*rx*disp,
				center[1] + ny*ry*disp,
				center[2] + nz*rz*disp,
			}
		}
		ringPts[r] = ring
	}

	// Emit bands between rings; cap poles as triangles.
	south := [3]float64{center[0], center[1] - ry*0.62, center[2]}
	north := [3]float64{center[0], center[1] + ry*0.96, center[2]}
	for s := range segs {
		j := (s + 1) % segs
		b.AddTri(south, ringPts[1][j], ringPts[1][s], 0.7)
		b.AddTri(north, ringPts[rings-1][s], ringPts[rings-1][j], 0.7)
	}
	for r := 1; r < rings-1; r++ {
		b.addRingBand(ringPts[r], ringPts[r+1], false, false, 0.7)
	}
}

func (b *cnynMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		p := b.Pos[i]
		b.Pos[i] = math3d.Vec3{
			X: float32(float64(p.X) * sx),
			Y: float32(float64(p.Y)*sy + dy),
			Z: float32(float64(p.Z) * sz),
		}
		n := b.Nrm[i]
		nn := cnynVecNorm([3]float64{
			float64(n.X) * invX,
			float64(n.Y) * invY,
			float64(n.Z) * invZ,
		})
		b.Nrm[i] = cnynToVec3(nn)
	}
}

func (b *cnynMeshBuilder) InternalAppendFrom(src *cnynMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := cnynVecAdd(offset, cnynRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := cnynVecNorm(cnynRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, cnynToVec3(pr))
		b.Nrm = append(b.Nrm, cnynToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func cnynAppendSet(dst, src *cnynBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func cnynSetBoundsY(bs *cnynBuilderSet) (float64, float64) {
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

// BuildCanyon generates a deterministic procedural red-rock canyon, mesa,
// hoodoo spire, or western frontier prop asset aligned flush to y = 0 with
// clean UVs, outward unit normals, tangents, and stratified PBR materials.
func BuildCanyon(opts CanyonOptions) (*sceneclothedit1.Scene, CanyonReport, error) {
	norm, err := cnynResolveOptions(opts)
	if err != nil {
		return nil, CanyonReport{}, err
	}

	rng := cnynNewRNG(norm.seed)
	var bs cnynBuilderSet

	switch norm.preset {
	case CanyonTypeMesaButte:
		cnynBuildMesaButte(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CanyonTypeHoodooSpire:
		cnynBuildHoodooSpire(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CanyonTypeCanyonArch:
		cnynBuildCanyonArch(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CanyonTypeSlotWall:
		cnynBuildSlotWall(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CanyonTypeDryGulch:
		cnynBuildDryGulch(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CanyonTypeWaterTower:
		cnynBuildWaterTower(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CanyonTypeMineTrestle:
		cnynBuildMineTrestle(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CanyonTypeCanyonDiorama:
		cnynBuildCanyonDiorama(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := cnynSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type cnynSlot struct {
		name      string
		builder   *cnynMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []cnynSlot{
		{
			name:      "sandstone_deep",
			builder:   &bs.rockDeep,
			color:     math3d.Vec4{X: pal.rockDeepRGB[0], Y: pal.rockDeepRGB[1], Z: pal.rockDeepRGB[2], W: 1.0},
			roughness: 0.90,
			metallic:  0.00,
		},
		{
			name:      "sandstone_mid",
			builder:   &bs.rockMid,
			color:     math3d.Vec4{X: pal.rockMidRGB[0], Y: pal.rockMidRGB[1], Z: pal.rockMidRGB[2], W: 1.0},
			roughness: 0.86,
			metallic:  0.00,
		},
		{
			name:      "sandstone_light",
			builder:   &bs.rockLight,
			color:     math3d.Vec4{X: pal.rockLightRGB[0], Y: pal.rockLightRGB[1], Z: pal.rockLightRGB[2], W: 1.0},
			roughness: 0.84,
			metallic:  0.00,
		},
		{
			name:      "caprock_dark",
			builder:   &bs.caprock,
			color:     math3d.Vec4{X: pal.caprockRGB[0], Y: pal.caprockRGB[1], Z: pal.caprockRGB[2], W: 1.0},
			roughness: 0.78,
			metallic:  0.04,
		},
		{
			name:      "talus_dust",
			builder:   &bs.talusDust,
			color:     math3d.Vec4{X: pal.talusDustRGB[0], Y: pal.talusDustRGB[1], Z: pal.talusDustRGB[2], W: 1.0},
			roughness: 0.94,
			metallic:  0.00,
		},
		{
			name:      "dry_clay",
			builder:   &bs.dryClay,
			color:     math3d.Vec4{X: pal.dryClayRGB[0], Y: pal.dryClayRGB[1], Z: pal.dryClayRGB[2], W: 1.0},
			roughness: 0.92,
			metallic:  0.00,
		},
		{
			name:      "cactus_green",
			builder:   &bs.cactus,
			color:     math3d.Vec4{X: pal.cactusRGB[0], Y: pal.cactusRGB[1], Z: pal.cactusRGB[2], W: 1.0},
			roughness: 0.76,
			metallic:  0.00,
		},
		{
			name:      "sage_scrub",
			builder:   &bs.sage,
			color:     math3d.Vec4{X: pal.sageRGB[0], Y: pal.sageRGB[1], Z: pal.sageRGB[2], W: 1.0},
			roughness: 0.88,
			metallic:  0.00,
		},
		{
			name:      "weathered_timber",
			builder:   &bs.timberLight,
			color:     math3d.Vec4{X: pal.timberLightRGB[0], Y: pal.timberLightRGB[1], Z: pal.timberLightRGB[2], W: 1.0},
			roughness: 0.85,
			metallic:  0.02,
		},
		{
			name:      "dark_timber",
			builder:   &bs.timberDark,
			color:     math3d.Vec4{X: pal.timberDarkRGB[0], Y: pal.timberDarkRGB[1], Z: pal.timberDarkRGB[2], W: 1.0},
			roughness: 0.82,
			metallic:  0.02,
		},
		{
			name:      "rusted_iron",
			builder:   &bs.rustedIron,
			color:     math3d.Vec4{X: pal.rustedIronRGB[0], Y: pal.rustedIronRGB[1], Z: pal.rustedIronRGB[2], W: 1.0},
			roughness: 0.58,
			metallic:  0.78,
		},
		{
			name:      "lantern_glow",
			builder:   &bs.lanternGlow,
			color:     math3d.Vec4{X: pal.lanternRGB[0], Y: pal.lanternRGB[1], Z: pal.lanternRGB[2], W: 1.0},
			roughness: 0.18,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.lanternRGB[0] * pal.lanternGlow,
				Y: pal.lanternRGB[1] * pal.lanternGlow,
				Z: pal.lanternRGB[2] * pal.lanternGlow,
			},
		},
	}

	var (
		parts       []scenemodel.Part
		matNames    = make(map[uint32]string)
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
			return nil, CanyonReport{}, fmt.Errorf("scene: canyon %s %s tangents: %w", norm.preset, sl.name, err)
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
		matNames[nextID] = sl.name
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, CanyonReport{}, fmt.Errorf("scene: canyon %q produced no geometry", norm.preset)
	}

	nodeName := "canyon_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, CanyonReport{}, err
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
	sc := &sceneclothedit1.Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}

	report := CanyonReport{
		Type:        norm.preset,
		Style:       norm.style,
		Width:       scenescatter.Round6(norm.width),
		Depth:       scenescatter.Round6(norm.depth),
		Height:      scenescatter.Round6(norm.height),
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}
	return sc, report, nil
}

// -----------------------------------------------------------------------------
// Shared desert flora and geological helpers
// -----------------------------------------------------------------------------

func cnynAddSageCluster(bs *cnynBuilderSet, base [3]float64, scale float64, rng *cnynRNG) {
	branches := 5 + int(rng.NextU64()%4)
	for i := range branches {
		ang := 2.0*math.Pi*float64(i)/float64(branches) + rng.Signed(0.28)
		tilt := rng.RangeF(0.28, 0.72)
		blen := scale * rng.RangeF(0.32, 0.54)
		top := [3]float64{
			base[0] + math.Cos(ang)*math.Sin(tilt)*blen,
			base[1] + math.Cos(tilt)*blen,
			base[2] - math.Sin(ang)*math.Sin(tilt)*blen,
		}
		bs.timberDark.AddCylinderBetween(base, top, 0.025*scale, 0.012*scale, 5)
		bs.sage.AddBoulder(top, 0.16*scale, 0.11*scale, 0.15*scale, rng)
	}
}

func cnynAddSaguaro(bs *cnynBuilderSet, base [3]float64, height float64, rng *cnynRNG) {
	trunkR := cnynClamp(height*0.072, 0.11, 0.24)
	segs := 10
	levels := 6
	rings := make([][][3]float64, levels+1)
	for l := 0; l <= levels; l++ {
		t := float64(l) / float64(levels)
		y := base[1] + t*height
		// Slight barrel bulge mid-trunk, rounded crown.
		rad := trunkR * (0.88 + 0.18*math.Sin(t*math.Pi))
		if l == levels {
			rad = trunkR * 0.45
		}
		ring := make([][3]float64, segs)
		for s := range segs {
			th := 2.0 * math.Pi * float64(s) / float64(segs)
			flute := 1.0 + 0.08*math.Cos(float64(s)*2.0)
			ring[s] = [3]float64{
				base[0] + math.Cos(th)*rad*flute,
				y,
				base[2] - math.Sin(th)*rad*flute,
			}
		}
		rings[l] = ring
	}
	for l := range levels {
		bs.cactus.addRingBand(rings[l], rings[l+1], l == 0, l == levels-1, 0.8)
	}

	// Two curved upward arms at staggered heights.
	armAngles := []float64{rng.RangeF(0, 2*math.Pi), 0}
	armAngles[1] = armAngles[0] + math.Pi + rng.Signed(0.55)
	for idx, ang := range armAngles {
		startY := base[1] + height*(0.38+0.14*float64(idx)+rng.Signed(0.04))
		armR := trunkR * 0.72
		outDist := trunkR * rng.RangeF(2.2, 3.0)
		armUp := height * rng.RangeF(0.28, 0.38)
		dx, dz := math.Cos(ang), -math.Sin(ang)

		p0 := [3]float64{base[0] + dx*trunkR*0.65, startY, base[2] + dz*trunkR*0.65}
		p1 := [3]float64{base[0] + dx*outDist, startY + armR*0.55, base[2] + dz*outDist}
		p2 := [3]float64{base[0] + dx*outDist*1.04, startY + armUp*0.55, base[2] + dz*outDist*1.04}
		p3 := [3]float64{base[0] + dx*outDist*1.02, startY + armUp, base[2] + dz*outDist*1.02}

		bs.cactus.AddCylinderBetween(p0, p1, armR*0.92, armR*0.86, 8)
		bs.cactus.AddCylinderBetween(p1, p2, armR*0.86, armR*0.82, 8)
		bs.cactus.AddCylinderBetween(p2, p3, armR*0.82, armR*0.62, 8)
	}
}

func cnynAddPricklyPear(bs *cnynBuilderSet, base [3]float64, scale float64, rng *cnynRNG) {
	pads := 4 + int(rng.NextU64()%3)
	for i := range pads {
		ang := 2.0*math.Pi*float64(i)/float64(pads) + rng.Signed(0.3)
		r := scale * rng.RangeF(0.18, 0.36)
		cx := base[0] + math.Cos(ang)*r
		cz := base[2] - math.Sin(ang)*r
		cy := base[1] + scale*0.24
		bs.cactus.AddOrientedBox([3]float64{cx, cy, cz}, 0.30*scale, 0.38*scale, 0.08*scale, rng.Signed(0.22), ang, rng.Signed(0.25))
		// Secondary upper ear pad.
		top := [3]float64{cx + math.Cos(ang)*0.12*scale, cy + 0.30*scale, cz - math.Sin(ang)*0.12*scale}
		bs.cactus.AddOrientedBox(top, 0.22*scale, 0.26*scale, 0.065*scale, rng.Signed(0.25), ang+0.4, rng.Signed(0.3))
	}
}

func cnynAddLantern(bs *cnynBuilderSet, pos [3]float64, scale float64) {
	bs.rustedIron.AddCylinderBetween(
		[3]float64{pos[0], pos[1] + 0.24*scale, pos[2]},
		[3]float64{pos[0], pos[1] + 0.34*scale, pos[2]},
		0.11*scale, 0.04*scale, 8,
	)
	bs.lanternGlow.AddCylinderBetween(
		[3]float64{pos[0], pos[1] + 0.05*scale, pos[2]},
		[3]float64{pos[0], pos[1] + 0.24*scale, pos[2]},
		0.075*scale, 0.085*scale, 8,
	)
	bs.rustedIron.AddCylinderBetween(
		pos,
		[3]float64{pos[0], pos[1] + 0.05*scale, pos[2]},
		0.10*scale, 0.11*scale, 8,
	)
}

// -----------------------------------------------------------------------------
// 1. mesa-butte: stratified flat-topped sandstone mesa with talus scree apron
//    and stepped sedimentary ledges.
// -----------------------------------------------------------------------------

func cnynBuildMesaButte(bs *cnynBuilderSet, w, d, h float64, rng *cnynRNG) {
	rxBase := w * 0.50
	rzBase := d * 0.50
	segs := 28

	// Deterministic harmonic phases for fluted erosion gullies around the mesa rim.
	p2 := rng.RangeF(0, 2*math.Pi)
	p3 := rng.RangeF(0, 2*math.Pi)
	p5 := rng.RangeF(0, 2*math.Pi)
	p7 := rng.RangeF(0, 2*math.Pi)

	type mesaLevel struct {
		yFrac   float64
		rScale  float64
		flute   float64
		matKind int // 0=talus, 1=deep, 2=mid, 3=light, 4=caprock
	}
	levels := []mesaLevel{
		{0.00, 1.00, 0.10, 0}, // outer talus toe
		{0.18, 0.80, 0.12, 0}, // sloped scree apron
		{0.26, 0.72, 0.13, 1}, // lower bench
		{0.40, 0.69, 0.14, 1}, // deep red lower cliff
		{0.44, 0.62, 0.14, 2}, // stepped sedimentary ledge 1
		{0.58, 0.60, 0.15, 2}, // mid sandstone cliff
		{0.62, 0.54, 0.15, 3}, // pale siltstone bench
		{0.76, 0.52, 0.14, 3}, // light sandstone band
		{0.82, 0.49, 0.12, 1}, // recessed undercut beneath caprock
		{0.91, 0.53, 0.11, 4}, // overhanging hard caprock rim
		{1.00, 0.50, 0.10, 4}, // flat-topped mesa plateau
	}

	rings := make([][][3]float64, len(levels))
	for li, lv := range levels {
		ring := make([][3]float64, segs)
		y := lv.yFrac * h
		for s := range segs {
			th := 2.0 * math.Pi * float64(s) / float64(segs)
			mod := 1.0 +
				lv.flute*0.48*math.Sin(2.0*th+p2) +
				lv.flute*0.36*math.Cos(3.0*th+p3) +
				lv.flute*0.24*math.Sin(5.0*th+p5+lv.yFrac*1.2) +
				lv.flute*0.14*math.Cos(7.0*th+p7)
			rX := rxBase * lv.rScale * mod
			rZ := rzBase * lv.rScale * mod
			ring[s] = [3]float64{rX * math.Cos(th), y, -rZ * math.Sin(th)}
		}
		rings[li] = ring
	}

	for li := 0; li < len(levels)-1; li++ {
		var dst *cnynMeshBuilder
		switch levels[li+1].matKind {
		case 0:
			dst = &bs.talusDust
		case 1:
			dst = &bs.rockDeep
		case 2:
			dst = &bs.rockMid
		case 3:
			dst = &bs.rockLight
		default:
			dst = &bs.caprock
		}
		dst.addRingBand(rings[li], rings[li+1], li == 0, li == len(levels)-2, 0.35)
	}

	// Scattered talus scree boulders and desert scrub around the lower apron.
	boulderCount := 14
	for i := range boulderCount {
		ang := 2.0*math.Pi*float64(i)/float64(boulderCount) + rng.Signed(0.22)
		radFrac := rng.RangeF(0.76, 0.96)
		bx := rxBase * radFrac * math.Cos(ang)
		bz := -rzBase * radFrac * math.Sin(ang)
		by := h * (1.0 - radFrac) * 0.55
		br := rng.RangeF(0.32, 0.72)
		dst := &bs.rockDeep
		if i%3 == 1 {
			dst = &bs.rockMid
		} else if i%3 == 2 {
			dst = &bs.caprock
		}
		dst.AddBoulder([3]float64{bx, by + br*0.35, bz}, br*1.25, br*0.78, br*1.05, rng)
		if i%4 == 0 {
			cnynAddSageCluster(bs, [3]float64{bx * 1.04, by * 0.6, bz * 1.04}, rng.RangeF(0.9, 1.3), rng)
		}
	}
}

// -----------------------------------------------------------------------------
// 2. hoodoo-spire: eroded stacked rock pillar with wide caprock and narrow neck.
// -----------------------------------------------------------------------------

func cnynBuildHoodooSpire(bs *cnynBuilderSet, w, d, h float64, rng *cnynRNG) {
	cnynAddSingleHoodoo(bs, [3]float64{0, 0, 0}, w*0.44, d*0.44, h, rng)

	// Secondary smaller satellite hoodoo spirelet beside the main pillar.
	ang := rng.RangeF(0.35, 1.05)
	offX := w * 0.32 * math.Cos(ang)
	offZ := -d * 0.32 * math.Sin(ang)
	cnynAddSingleHoodoo(bs, [3]float64{offX, 0, offZ}, w*0.21, d*0.21, h*0.54, rng)

	// Base scree boulders and scrub.
	for i := range 8 {
		a := 2.0*math.Pi*float64(i)/8.0 + rng.Signed(0.25)
		r := w * rng.RangeF(0.30, 0.46)
		bx, bz := r*math.Cos(a), -r*math.Sin(a)
		br := rng.RangeF(0.18, 0.36)
		bs.rockMid.AddBoulder([3]float64{bx, br * 0.45, bz}, br*1.2, br*0.75, br, rng)
	}
	cnynAddSageCluster(bs, [3]float64{-w * 0.34, 0.02, d * 0.24}, 0.85, rng)
}

func cnynAddSingleHoodoo(bs *cnynBuilderSet, base [3]float64, rx, rz, h float64, rng *cnynRNG) {
	segs := 20
	p2 := rng.RangeF(0, 2*math.Pi)
	p3 := rng.RangeF(0, 2*math.Pi)
	p5 := rng.RangeF(0, 2*math.Pi)

	type hoodooRing struct {
		yFrac   float64
		rScale  float64
		offX    float64
		offZ    float64
		matKind int // 0=talus, 1=deep, 2=mid, 3=light, 4=caprock
	}
	profile := []hoodooRing{
		{0.00, 1.00, 0.00, 0.00, 0},
		{0.15, 0.72, 0.01, -0.01, 0},
		{0.25, 0.56, 0.02, 0.01, 1},
		{0.34, 0.64, 0.02, 0.02, 2}, // bulbous harder stratum
		{0.44, 0.48, -0.01, 0.02, 3},
		{0.55, 0.54, -0.02, 0.00, 2},
		{0.65, 0.34, 0.00, -0.01, 3}, // narrow eroded neck
		{0.73, 0.28, 0.01, -0.01, 1}, // pinched throat
		{0.78, 0.58, 0.02, 0.00, 4},  // underside of overhanging caprock
		{0.89, 0.74, 0.01, 0.01, 4},  // wide caprock slab rim
		{1.00, 0.56, 0.00, 0.00, 4},  // weathered caprock crown
	}

	rings := make([][][3]float64, len(profile))
	for li, lv := range profile {
		ring := make([][3]float64, segs)
		y := base[1] + lv.yFrac*h
		cx := base[0] + lv.offX*rx
		cz := base[2] + lv.offZ*rz
		for s := range segs {
			th := 2.0 * math.Pi * float64(s) / float64(segs)
			mod := 1.0 +
				0.10*math.Sin(2.0*th+p2) +
				0.08*math.Cos(3.0*th+p3+lv.yFrac*2.0) +
				0.05*math.Sin(5.0*th+p5)
			ring[s] = [3]float64{
				cx + rx*lv.rScale*mod*math.Cos(th),
				y,
				cz - rz*lv.rScale*mod*math.Sin(th),
			}
		}
		rings[li] = ring
	}

	for li := 0; li < len(profile)-1; li++ {
		var dst *cnynMeshBuilder
		switch profile[li+1].matKind {
		case 0:
			dst = &bs.talusDust
		case 1:
			dst = &bs.rockDeep
		case 2:
			dst = &bs.rockMid
		case 3:
			dst = &bs.rockLight
		default:
			dst = &bs.caprock
		}
		dst.addRingBand(rings[li], rings[li+1], li == 0, li == len(profile)-2, 0.5)
	}
}

// -----------------------------------------------------------------------------
// 3. canyon-arch: natural freestanding sandstone arch spanning two eroded buttresses.
// -----------------------------------------------------------------------------

func cnynBuildCanyonArch(bs *cnynBuilderSet, w, d, h float64, rng *cnynRNG) {
	halfSpan := w * 0.38
	archSegs := 28
	crossSegs := 14
	pA := rng.RangeF(0, 2*math.Pi)
	pB := rng.RangeF(0, 2*math.Pi)

	// Two eroded stratified buttress pedestals anchoring the arch feet.
	for _, side := range []float64{-1, 1} {
		bx := side * halfSpan * 1.06
		bz := side * d * 0.04
		buttH := h * (0.44 + 0.04*side)
		buttRX := w * 0.21
		buttRZ := d * 0.44
		cnynAddArchButtress(bs, [3]float64{bx, 0, bz}, buttRX, buttRZ, buttH, rng)
	}

	// Sweep a natural sandstone arch ribbon from left buttress up over the crown to right buttress.
	archRings := make([][][3]float64, archSegs+1)
	for i := 0; i <= archSegs; i++ {
		u := float64(i) / float64(archSegs) // 0..1
		s := u*2.0 - 1.0                    // -1..1
		// Catenary-like arch centerline.
		cx := s * halfSpan * 1.02
		cy := h*0.18 + h*0.72*(1.0-s*s*0.92) + 0.14*math.Sin(u*math.Pi*3.0+pA)
		cz := 0.18 * d * math.Sin(s*1.2)

		// Tangent vector along the arch curve.
		ds := 0.01
		sNext := cnynClamp(s+ds, -1, 1)
		sPrev := cnynClamp(s-ds, -1, 1)
		tx := (sNext - sPrev) * halfSpan * 1.02
		ty := h * 0.72 * ((1.0 - sNext*sNext*0.92) - (1.0 - sPrev*sPrev*0.92))
		tz := 0.18 * d * (math.Sin(sNext*1.2) - math.Sin(sPrev*1.2))
		tan := cnynVecNorm([3]float64{tx, ty, tz})

		// Local cross-section basis: side ~ Z, up ~ perpendicular in XY.
		side := cnynVecNorm(cnynVecCross([3]float64{0, 1, 0}, tan))
		if cnynVecLen(side) < 0.2 {
			side = [3]float64{0, 0, 1}
		}
		up := cnynVecNorm(cnynVecCross(tan, side))
		if up[1] < 0 {
			up = cnynVecScale(up, -1)
			side = cnynVecScale(side, -1)
		}

		// Thicker at the haunches, gracefully eroded & slender at the keystone.
		haunch := 1.0 + 0.65*s*s
		rThick := h * 0.095 * haunch
		rDepth := d * 0.24 * (0.85 + 0.35*s*s)

		ring := make([][3]float64, crossSegs)
		for k := range crossSegs {
			ang := 2.0 * math.Pi * float64(k) / float64(crossSegs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			// Flatten the top ridge slightly for natural sandstone bedding planes.
			if sa > 0.55 {
				sa = 0.55 + (sa-0.55)*0.45
			}
			rough := 1.0 + 0.10*math.Sin(3.0*ang+u*8.0+pB) + 0.06*math.Cos(5.0*ang-u*5.0)
			off := cnynVecAdd(
				cnynVecScale(side, ca*rDepth*rough),
				cnynVecScale(up, sa*rThick*rough),
			)
			ring[k] = cnynVecAdd([3]float64{cx, cy, cz}, off)
		}
		archRings[i] = ring
	}

	for i := range archSegs {
		u := (float64(i) + 0.5) / float64(archSegs)
		distMid := math.Abs(u - 0.5)
		var dst *cnynMeshBuilder
		switch {
		case distMid < 0.14:
			dst = &bs.caprock
		case distMid < 0.28:
			dst = &bs.rockLight
		case distMid < 0.40:
			dst = &bs.rockMid
		default:
			dst = &bs.rockDeep
		}
		for k := range crossSegs {
			kn := (k + 1) % crossSegs
			dst.AddQuad(archRings[i+1][k], archRings[i][k], archRings[i][kn], archRings[i+1][kn], 0.45)
		}
	}
	// Close both feet of the ribbon, which stand in the buttresses.
	for _, foot := range []struct {
		ring [][3]float64
		step int
	}{{archRings[0], 1}, {archRings[archSegs], crossSegs - 1}} {
		var center [3]float64
		for _, p := range foot.ring {
			center = cnynVecAdd(center, cnynVecScale(p, 1.0/float64(crossSegs)))
		}
		for k := range crossSegs {
			bs.rockDeep.AddTri(center, foot.ring[(k+foot.step)%crossSegs], foot.ring[k], 0.45)
		}
	}

	// Ground talus pad, fallen keystone boulders, and sagebrush under the arch.
	bs.talusDust.AddBox(-w*0.48, 0, -d*0.42, w*0.48, 0.14, d*0.42)
	for range 10 {
		bx := rng.RangeF(-w*0.40, w*0.40)
		bz := rng.RangeF(-d*0.34, d*0.34)
		br := rng.RangeF(0.24, 0.52)
		bs.rockMid.AddBoulder([3]float64{bx, 0.10 + br*0.35, bz}, br*1.2, br*0.72, br, rng)
	}
	cnynAddSageCluster(bs, [3]float64{-halfSpan * 0.45, 0.12, d * 0.24}, 1.0, rng)
	cnynAddSageCluster(bs, [3]float64{halfSpan * 0.35, 0.12, -d * 0.20}, 0.9, rng)
}

func cnynAddArchButtress(bs *cnynBuilderSet, base [3]float64, rx, rz, h float64, rng *cnynRNG) {
	segs := 18
	p1 := rng.RangeF(0, 2*math.Pi)
	p2 := rng.RangeF(0, 2*math.Pi)
	steps := []struct {
		yf float64
		rs float64
		m  int
	}{
		{0.00, 1.00, 0},
		{0.25, 0.84, 0},
		{0.48, 0.72, 1},
		{0.72, 0.64, 2},
		{1.00, 0.54, 3},
	}
	rings := make([][][3]float64, len(steps))
	for li, st := range steps {
		ring := make([][3]float64, segs)
		y := base[1] + st.yf*h
		for s := range segs {
			th := 2.0 * math.Pi * float64(s) / float64(segs)
			mod := 1.0 + 0.12*math.Sin(2.0*th+p1) + 0.08*math.Cos(4.0*th+p2)
			ring[s] = [3]float64{
				base[0] + rx*st.rs*mod*math.Cos(th),
				y,
				base[2] - rz*st.rs*mod*math.Sin(th),
			}
		}
		rings[li] = ring
	}
	for li := 0; li < len(steps)-1; li++ {
		var dst *cnynMeshBuilder
		switch steps[li+1].m {
		case 0:
			dst = &bs.talusDust
		case 1:
			dst = &bs.rockDeep
		case 2:
			dst = &bs.rockMid
		default:
			dst = &bs.rockLight
		}
		dst.addRingBand(rings[li], rings[li+1], li == 0, li == len(steps)-2, 0.4)
	}
}

// -----------------------------------------------------------------------------
// 4. slot-wall: undulating layered canyon cliff wall segment for modular gorge walls.
// -----------------------------------------------------------------------------

func cnynBuildSlotWall(bs *cnynBuilderSet, w, d, h float64, rng *cnynRNG) {
	cols := 22
	rows := 14
	hw := w * 0.5
	hd := d * 0.5
	pA := rng.RangeF(0, 2*math.Pi)
	pB := rng.RangeF(0, 2*math.Pi)

	// Build front sculpted Navajo-sandstone undulating wall grid (+Z face)
	// and back stepped cliff mass (-Z face), then stitch top, bottom, and side caps.
	front := make([][][3]float64, rows+1)
	back := make([][][3]float64, rows+1)
	for r := 0; r <= rows; r++ {
		v := float64(r) / float64(rows)
		y := v * h
		front[r] = make([][3]float64, cols+1)
		back[r] = make([][3]float64, cols+1)

		// Slot canyon overhang wave: bulges out near bottom and upper-middle, pinches mid-height.
		ledge := 0.28*math.Sin(v*math.Pi*3.0+0.4) - 0.14*math.Sin(v*math.Pi*6.0)
		taper := 1.0 - 0.16*v
		if v < 0.15 {
			taper += (0.15 - v) * 1.4 // talus foot flares forward
		}

		for c := 0; c <= cols; c++ {
			u := float64(c) / float64(cols)
			x := -hw + u*w
			// Sinuous water-carved horizontal ripples that shift phase smoothly with elevation.
			wave := 0.34*math.Sin(u*math.Pi*2.5+v*3.2+pA) +
				0.18*math.Cos(u*math.Pi*5.0-v*2.4+pB)
			fz := hd*0.52*taper + hd*0.36*(ledge+wave)
			bz := -hd*0.85 + 0.12*hd*math.Sin(u*math.Pi*2.0+pB)
			if fz < bz+0.55 {
				fz = bz + 0.55
			}
			front[r][c] = [3]float64{x, y, fz}
			back[r][c] = [3]float64{x, y, bz}
		}
	}

	rowBuilder := func(r int) *cnynMeshBuilder {
		v := (float64(r) + 0.5) / float64(rows)
		switch {
		case v < 0.16:
			return &bs.talusDust
		case v > 0.88:
			return &bs.caprock
		default:
			return bs.strataBuilder(r)
		}
	}

	for r := range rows {
		dst := rowBuilder(r)
		for c := range cols {
			// Front (+Z) face: left->right->up-right->up-left gives +Z normal.
			dst.AddQuad(front[r][c], front[r][c+1], front[r+1][c+1], front[r+1][c], 0.4)
			// Back (-Z) face: right->left->up-left->up-right gives -Z normal.
			dst.AddQuad(back[r][c+1], back[r][c], back[r+1][c], back[r+1][c+1], 0.4)
		}
		// Left (-X) end cap.
		dst.AddQuad(back[r][0], front[r][0], front[r+1][0], back[r+1][0], 0.4)
		// Right (+X) end cap.
		dst.AddQuad(front[r][cols], back[r][cols], back[r+1][cols], front[r+1][cols], 0.4)
	}

	// Top (+Y) caprock rim and bottom (-Y) base closure.
	for c := range cols {
		bs.caprock.AddQuad(front[rows][c], front[rows][c+1], back[rows][c+1], back[rows][c], 0.4)
		bs.talusDust.AddQuad(back[0][c], back[0][c+1], front[0][c+1], front[0][c], 0.4)
	}

	// Fallen sandstone boulders along the talus foot.
	for range 6 {
		bx := rng.RangeF(-hw*0.82, hw*0.82)
		br := rng.RangeF(0.26, 0.54)
		bs.rockDeep.AddBoulder([3]float64{bx, br * 0.42, hd * 0.72}, br*1.2, br*0.75, br*0.95, rng)
	}
}

// -----------------------------------------------------------------------------
// 5. dry-gulch: cracked arroyo bed with boulders, dry scrub, and saguaro/prickly-pear cactus.
// -----------------------------------------------------------------------------

func cnynBuildDryGulch(bs *cnynBuilderSet, w, d, h float64, rng *cnynRNG) {
	cols := 20
	rows := 16
	hw := w * 0.5
	hd := d * 0.5
	pA := rng.RangeF(0, 2*math.Pi)

	// Sculpted arroyo terrain grid: low meandering dry creek bed down the center Z axis,
	// rising to eroded sandstone/talus banks on left and right.
	grid := make([][][3]float64, rows+1)
	for r := 0; r <= rows; r++ {
		v := float64(r) / float64(rows)
		z := -hd + v*d
		washCenterX := w * 0.14 * math.Sin(v*math.Pi*2.0+pA)
		grid[r] = make([][3]float64, cols+1)
		for c := 0; c <= cols; c++ {
			u := float64(c) / float64(cols)
			x := -hw + u*w
			dist := math.Abs(x - washCenterX)
			washHalfW := w * 0.19
			y := 0.16
			if dist > washHalfW {
				bankT := cnynClamp((dist-washHalfW)/(w*0.26), 0, 1)
				// Smooth stepped arroyo bank.
				y = 0.16 + 0.58*(bankT*bankT*(3.0-2.0*bankT)) + 0.08*math.Sin(u*9.0+v*6.0+pA)
			} else {
				// Subtle rippled dry wash floor.
				y = 0.12 + 0.04*(dist/washHalfW)
			}
			grid[r][c] = [3]float64{x, y, z}
		}
	}

	// Emit top surface + thick skirt down to y=0 so terrain is solid and grounded.
	for r := range rows {
		for c := range cols {
			p00 := grid[r][c]
			p10 := grid[r][c+1]
			p11 := grid[r+1][c+1]
			p01 := grid[r+1][c]
			avgY := 0.25 * (p00[1] + p10[1] + p11[1] + p01[1])
			dst := &bs.talusDust
			if avgY < 0.22 {
				dst = &bs.dryClay
			} else if avgY > 0.56 {
				dst = &bs.rockMid
			}
			// CCW from +Y: p00 -> p01 -> p11 -> p10 gives +Y normal.
			dst.AddQuad(p00, p01, p11, p10, 0.4)
		}
	}

	// Perimeter vertical skirts down to y=0 and flat bottom cap.
	for c := range cols {
		a0, a1 := grid[0][c], grid[0][c+1]
		bs.rockDeep.AddQuad([3]float64{a1[0], 0, a1[2]}, [3]float64{a0[0], 0, a0[2]}, a0, a1, 0.4)
		b0, b1 := grid[rows][c], grid[rows][c+1]
		bs.rockDeep.AddQuad([3]float64{b0[0], 0, b0[2]}, [3]float64{b1[0], 0, b1[2]}, b1, b0, 0.4)
	}
	for r := range rows {
		l0, l1 := grid[r][0], grid[r+1][0]
		bs.rockDeep.AddQuad([3]float64{l0[0], 0, l0[2]}, [3]float64{l1[0], 0, l1[2]}, l1, l0, 0.4)
		r0, r1 := grid[r][cols], grid[r+1][cols]
		bs.rockDeep.AddQuad([3]float64{r1[0], 0, r1[2]}, [3]float64{r0[0], 0, r0[2]}, r0, r1, 0.4)
	}
	bs.rockDeep.AddQuad(
		[3]float64{-hw, 0, -hd}, [3]float64{hw, 0, -hd},
		[3]float64{hw, 0, hd}, [3]float64{-hw, 0, hd}, 0.2,
	)

	// Sun-baked cracked mud plates along the dry creek bed.
	for i := range 14 {
		v := (float64(i) + 0.5) / 14.0
		z := -hd*0.82 + v*d*0.82*2.0
		cx := w*0.14*math.Sin(v*math.Pi*2.0+pA) + rng.Signed(w*0.09)
		pw := rng.RangeF(0.42, 0.78)
		pd := rng.RangeF(0.38, 0.68)
		bs.dryClay.AddOrientedBox([3]float64{cx, 0.16, z}, pw, 0.04, pd, 0, rng.RangeF(0, math.Pi), 0)
	}

	// Boulders perched along the gulch banks.
	for i := range 12 {
		side := -1.0
		if i%2 == 1 {
			side = 1.0
		}
		bx := side * rng.RangeF(w*0.22, w*0.42)
		bz := rng.RangeF(-hd*0.80, hd*0.80)
		br := rng.RangeF(0.28, 0.62)
		dst := &bs.rockDeep
		if i%3 == 0 {
			dst = &bs.rockLight
		} else if i%3 == 1 {
			dst = &bs.rockMid
		}
		dst.AddBoulder([3]float64{bx, 0.52 + br*0.30, bz}, br*1.25, br*0.76, br*1.05, rng)
	}

	// Saguaro cacti, prickly-pear pads, and dry sagebrush on the upper banks.
	cnynAddSaguaro(bs, [3]float64{-w * 0.34, 0.58, -d * 0.22}, h*0.82, rng)
	cnynAddSaguaro(bs, [3]float64{w * 0.36, 0.56, d * 0.18}, h*0.70, rng)
	cnynAddPricklyPear(bs, [3]float64{w * 0.30, 0.56, -d * 0.26}, 1.15, rng)
	cnynAddPricklyPear(bs, [3]float64{-w * 0.28, 0.54, d * 0.28}, 1.05, rng)
	for i := range 7 {
		side := -1.0
		if i%2 == 1 {
			side = 1.0
		}
		sx := side * rng.RangeF(w*0.24, w*0.43)
		sz := rng.RangeF(-hd*0.78, hd*0.78)
		cnynAddSageCluster(bs, [3]float64{sx, 0.56, sz}, rng.RangeF(0.85, 1.25), rng)
	}
}

// -----------------------------------------------------------------------------
// 6. water-tower: weathered timber frontier railroad water tower with
//    cylindrical stave tank, conical roof, spout, and iron hoops.
// -----------------------------------------------------------------------------

func cnynBuildWaterTower(bs *cnynBuilderSet, w, d, h float64, rng *cnynRNG) {
	baseR := min(w, d) * 0.46
	deckY := h * 0.44
	tankH := h * 0.36
	tankR := baseR * 0.78
	roofH := h - deckY - tankH

	// Compact desert dust pad + stone pier footings.
	bs.talusDust.AddBox(-baseR*1.02, 0, -baseR*1.02, baseR*1.02, 0.10, baseR*1.02)

	// 4x4 grid of heavy battered timber legs (outer 4 corners + inner 4 posts).
	postOffset := baseR * 0.66
	topOffset := postOffset * 0.84
	postThick := 0.20
	corners := [][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	for _, c := range corners {
		p0 := [3]float64{c[0] * postOffset, 0.10, c[1] * postOffset}
		p1 := [3]float64{c[0] * topOffset, deckY, c[1] * topOffset}
		// Stone footing block.
		bs.caprock.AddBox(p0[0]-0.24, 0.08, p0[2]-0.24, p0[0]+0.24, 0.36, p0[2]+0.24)
		// Main battered timber leg.
		bs.darkTimber().AddBeamBetween(p0, p1, postThick, postThick)
	}
	// Central frost-box vertical water pipe enclosure.
	bs.timberLight.AddBox(-0.34, 0.10, -0.34, 0.34, deckY, 0.34)
	bs.rustedIron.AddBox(-0.37, deckY*0.35, -0.37, 0.37, deckY*0.40, 0.37)
	bs.rustedIron.AddBox(-0.37, deckY*0.72, -0.37, 0.37, deckY*0.77, 0.37)

	// Horizontal girts and diagonal X-bracing between corner legs on all 4 sides.
	midY := 0.10 + (deckY-0.10)*0.52
	midOff := postOffset + (topOffset-postOffset)*0.52
	for i := range 4 {
		cA := corners[i]
		cB := corners[(i+1)%4]
		botA := [3]float64{cA[0] * postOffset, 0.28, cA[1] * postOffset}
		botB := [3]float64{cB[0] * postOffset, 0.28, cB[1] * postOffset}
		midA := [3]float64{cA[0] * midOff, midY, cA[1] * midOff}
		midB := [3]float64{cB[0] * midOff, midY, cB[1] * midOff}
		topA := [3]float64{cA[0] * topOffset, deckY - 0.18, cA[1] * topOffset}
		topB := [3]float64{cB[0] * topOffset, deckY - 0.18, cB[1] * topOffset}

		// Horizontal girt beams.
		bs.timberDark.AddBeamBetween(midA, midB, 0.14, 0.14)
		bs.timberDark.AddBeamBetween(topA, topB, 0.18, 0.18)
		// Lower X-braces.
		bs.timberLight.AddBeamBetween(botA, midB, 0.10, 0.10)
		bs.timberLight.AddBeamBetween(botB, midA, 0.10, 0.10)
		// Upper X-braces.
		bs.timberLight.AddBeamBetween(midA, topB, 0.10, 0.10)
		bs.timberLight.AddBeamBetween(midB, topA, 0.10, 0.10)
	}

	// Heavy timber deck joists and circular plank platform under the tank.
	deckR := tankR * 1.18
	for i := -2; i <= 2; i++ {
		z := float64(i) * (topOffset * 0.48)
		bs.timberDark.AddBox(-deckR, deckY-0.18, z-0.08, deckR, deckY, z+0.08)
	}
	bs.timberLight.AddCylinderBetween(
		[3]float64{0, deckY, 0},
		[3]float64{0, deckY + 0.14, 0},
		deckR, deckR, 20,
	)

	// Cylindrical wooden stave tank with distinct vertical stave ribs.
	tankBaseY := deckY + 0.14
	tankTopY := tankBaseY + tankH
	staves := 24
	bs.timberLight.AddCylinderBetween(
		[3]float64{0, tankBaseY, 0},
		[3]float64{0, tankTopY, 0},
		tankR, tankR*0.97, staves,
	)
	for i := range staves {
		ang := 2.0 * math.Pi * float64(i) / float64(staves)
		if i%3 == 0 {
			sx := (tankR + 0.015) * math.Cos(ang)
			sz := -(tankR + 0.015) * math.Sin(ang)
			tx := (tankR*0.97 + 0.015) * math.Cos(ang)
			tz := -(tankR*0.97 + 0.015) * math.Sin(ang)
			bs.timberDark.AddBeamBetween(
				[3]float64{sx, tankBaseY + 0.02, sz},
				[3]float64{tx, tankTopY - 0.02, tz},
				0.04, 0.04,
			)
		}
	}

	// Rusted iron tension hoops (closer together near the bottom for hydrostatic pressure).
	hoopFracs := []float64{0.08, 0.18, 0.30, 0.45, 0.62, 0.80, 0.94}
	for _, hf := range hoopFracs {
		hy := tankBaseY + hf*tankH
		hr := tankR*(1.0-0.03*hf) + 0.045
		bs.rustedIron.AddCylinderBetween(
			[3]float64{0, hy - 0.032, 0},
			[3]float64{0, hy + 0.032, 0},
			hr, hr, 24,
		)
	}

	// Conical shingled timber roof with overhanging eaves and iron finial.
	bs.timberDark.AddCylinderBetween(
		[3]float64{0, tankTopY - 0.04, 0},
		[3]float64{0, tankTopY + roofH*0.86, 0},
		tankR*1.16, 0.10, 20,
	)
	bs.rustedIron.AddCylinderBetween(
		[3]float64{0, tankTopY + roofH*0.82, 0},
		[3]float64{0, tankTopY + roofH, 0},
		0.14, 0.02, 10,
	)

	// Hinged iron railroad delivery spout on the +Z front face with counterweight pulley.
	spoutBase := [3]float64{0, tankBaseY + 0.36, tankR * 0.96}
	spoutTip := [3]float64{0, tankBaseY + 1.48, tankR + 1.15}
	bs.rustedIron.AddCylinderBetween(spoutBase, spoutTip, 0.15, 0.11, 10)
	// Pulley post and chains.
	pulleyTop := [3]float64{0, tankTopY + 0.22, tankR * 1.06}
	bs.timberDark.AddBeamBetween([3]float64{0, tankBaseY, tankR * 1.04}, pulleyTop, 0.11, 0.11)
	bs.rustedIron.AddCylinderBetween(pulleyTop, spoutTip, 0.02, 0.02, 6)
	bs.rustedIron.AddCylinderBetween(
		[3]float64{0.28, tankBaseY + 0.30, tankR * 1.04},
		[3]float64{0.28, tankTopY + 0.12, tankR * 1.04},
		0.018, 0.018, 6,
	)
	bs.rustedIron.AddBox(0.18, tankBaseY+0.05, tankR*0.94, 0.38, tankBaseY+0.42, tankR*1.14)

	// Side timber maintenance ladder along +X face.
	ladX := deckR + 0.06
	bs.timberLight.AddBeamBetween([3]float64{ladX, 0.10, -0.22}, [3]float64{ladX, tankTopY + 0.15, -0.22}, 0.06, 0.06)
	bs.timberLight.AddBeamBetween([3]float64{ladX, 0.10, 0.22}, [3]float64{ladX, tankTopY + 0.15, 0.22}, 0.06, 0.06)
	rungs := int((tankTopY - 0.30) / 0.38)
	for i := range rungs {
		ry := 0.36 + float64(i)*0.38
		bs.rustedIron.AddCylinderBetween([3]float64{ladX, ry, -0.22}, [3]float64{ladX, ry, 0.22}, 0.02, 0.02, 6)
	}

	// Hanging frontier oil lantern under the front deck edge + a few desert rocks at base.
	cnynAddLantern(bs, [3]float64{0, deckY - 0.56, topOffset * 0.92}, 0.95)
	for range 5 {
		ang := rng.RangeF(0, 2*math.Pi)
		r := baseR * rng.RangeF(0.82, 1.05)
		br := rng.RangeF(0.16, 0.30)
		bs.rockMid.AddBoulder([3]float64{r * math.Cos(ang), 0.08 + br*0.35, -r * math.Sin(ang)}, br*1.2, br*0.7, br, rng)
	}
}

func (bs *cnynBuilderSet) darkTimber() *cnynMeshBuilder {
	return &bs.timberDark
}

// -----------------------------------------------------------------------------
// 7. mine-trestle: timber bridge trestle with cross-bracing and iron rail ties.
// -----------------------------------------------------------------------------

func cnynBuildMineTrestle(bs *cnynBuilderSet, w, d, h float64, rng *cnynRNG) {
	hw := w * 0.5
	deckY := h - 0.55
	trackHalfW := d * 0.24
	bentCount := 5

	// Rock abutment embankments at both ends (-X and +X).
	for _, side := range []float64{-1, 1} {
		ax := side * (hw - 0.72)
		bs.talusDust.AddBox(ax-0.72, 0, -d*0.48, ax+0.72, 0.35, d*0.48)
		bs.rockDeep.AddBox(ax-0.62, 0.28, -d*0.42, ax+0.62, deckY*0.65, d*0.42)
		bs.caprock.AddBox(ax-0.56, deckY*0.62, -d*0.38, ax+0.56, deckY-0.18, d*0.38)
	}

	// Timber trestle bents spanning the gorge.
	bentXs := make([]float64, bentCount)
	for i := range bentCount {
		t := float64(i) / float64(bentCount-1)
		bx := -hw + 1.25 + t*(w-2.50)
		bentXs[i] = bx

		// 4 posts per bent: 2 vertical inner posts + 2 battered outer posts.
		innerZ := d * 0.18
		outerTopZ := d * 0.34
		outerBotZ := d * 0.46
		for _, sz := range []float64{-1, 1} {
			// Stone footing pad.
			bs.caprock.AddBox(bx-0.22, 0, sz*outerBotZ-0.22, bx+0.22, 0.22, sz*outerBotZ+0.22)
			bs.caprock.AddBox(bx-0.20, 0, sz*innerZ-0.20, bx+0.20, 0.20, sz*innerZ+0.20)
			// Inner plumb post.
			bs.timberDark.AddBeamBetween(
				[3]float64{bx, 0.16, sz * innerZ},
				[3]float64{bx, deckY - 0.18, sz * innerZ},
				0.18, 0.18,
			)
			// Outer battered post.
			bs.timberDark.AddBeamBetween(
				[3]float64{bx, 0.18, sz * outerBotZ},
				[3]float64{bx, deckY - 0.18, sz * outerTopZ},
				0.18, 0.18,
			)
		}

		// Cap beam at top of bent + mid horizontal sash girt.
		midY := deckY * 0.48
		midZ := outerBotZ + (outerTopZ-outerBotZ)*0.48
		bs.timberDark.AddBox(bx-0.14, deckY-0.22, -d*0.42, bx+0.14, deckY, d*0.42)
		bs.timberLight.AddBeamBetween(
			[3]float64{bx, midY, -midZ},
			[3]float64{bx, midY, midZ},
			0.12, 0.12,
		)
		// Transverse X-bracing across the bent.
		bs.timberLight.AddBeamBetween(
			[3]float64{bx + 0.08, 0.25, -outerBotZ * 0.96},
			[3]float64{bx + 0.08, midY, midZ * 0.96},
			0.09, 0.09,
		)
		bs.timberLight.AddBeamBetween(
			[3]float64{bx - 0.08, 0.25, outerBotZ * 0.96},
			[3]float64{bx - 0.08, midY, -midZ * 0.96},
			0.09, 0.09,
		)
		bs.timberLight.AddBeamBetween(
			[3]float64{bx + 0.08, midY, -midZ * 0.96},
			[3]float64{bx + 0.08, deckY - 0.20, outerTopZ * 0.96},
			0.09, 0.09,
		)
		bs.timberLight.AddBeamBetween(
			[3]float64{bx - 0.08, midY, midZ * 0.96},
			[3]float64{bx - 0.08, deckY - 0.20, -outerTopZ * 0.96},
			0.09, 0.09,
		)
	}

	// Longitudinal girt struts and diagonal sway bracing between adjacent bents.
	midY := deckY * 0.48
	midZ := d * 0.40
	for i := range bentCount - 1 {
		x0, x1 := bentXs[i], bentXs[i+1]
		for _, sz := range []float64{-1, 1} {
			bs.timberLight.AddBeamBetween([3]float64{x0, midY, sz * midZ}, [3]float64{x1, midY, sz * midZ}, 0.11, 0.11)
			bs.timberLight.AddBeamBetween([3]float64{x0, 0.35, sz * d * 0.44}, [3]float64{x1, midY, sz * midZ}, 0.08, 0.08)
			bs.timberLight.AddBeamBetween([3]float64{x0, midY, sz * midZ}, [3]float64{x1, deckY - 0.24, sz * d * 0.34}, 0.08, 0.08)
		}
	}

	// Twin longitudinal stringer girders supporting the rail deck.
	for _, sz := range []float64{-1, 1} {
		bs.timberDark.AddBox(-hw, deckY, sz*trackHalfW-0.14, hw, deckY+0.26, sz*trackHalfW+0.14)
	}

	// Creosote wooden railroad ties with iron tie plates and twin narrow-gauge iron rails.
	tieY0 := deckY + 0.26
	tieY1 := tieY0 + 0.13
	tieCount := int(w / 0.46)
	if tieCount < 8 {
		tieCount = 8
	}
	for i := range tieCount {
		tx := -hw + 0.22 + float64(i)*(w-0.44)/float64(tieCount-1)
		jitter := rng.Signed(0.012)
		bs.timberDark.AddBox(tx-0.10, tieY0, -d*0.36+jitter, tx+0.10, tieY1, d*0.36+jitter)
		// Iron tie plates under each rail.
		for _, sz := range []float64{-1, 1} {
			bs.rustedIron.AddBox(tx-0.08, tieY1, sz*trackHalfW-0.09, tx+0.08, tieY1+0.02, sz*trackHalfW+0.09)
		}
	}

	// Twin parallel rusted iron rails (base flange + web + railhead).
	railBaseY := tieY1 + 0.02
	for _, sz := range []float64{-1, 1} {
		rz := sz * trackHalfW
		bs.rustedIron.AddBox(-hw, railBaseY, rz-0.055, hw, railBaseY+0.025, rz+0.055)
		bs.rustedIron.AddBox(-hw, railBaseY+0.025, rz-0.020, hw, railBaseY+0.095, rz+0.020)
		bs.rustedIron.AddBox(-hw, railBaseY+0.095, rz-0.042, hw, railBaseY+0.135, rz+0.042)
	}

	// Side timber guard beams and narrow inspection catwalk planks along +Z edge.
	bs.timberLight.AddBox(-hw, tieY1, d*0.32, hw, tieY1+0.10, d*0.42)
	bs.timberLight.AddBox(-hw, tieY1, -d*0.40, hw, tieY1+0.10, -d*0.33)
	// Safety handrail posts and lantern at one abutment.
	for i := range bentCount {
		bx := bentXs[i]
		bs.timberLight.AddBox(bx-0.04, tieY1+0.08, d*0.38, bx+0.04, tieY1+0.92, d*0.44)
	}
	bs.timberLight.AddBox(bentXs[0], tieY1+0.84, d*0.39, bentXs[bentCount-1], tieY1+0.91, d*0.43)
	bs.timberLight.AddBox(bentXs[0], tieY1+0.48, d*0.39, bentXs[bentCount-1], tieY1+0.54, d*0.43)
	cnynAddLantern(bs, [3]float64{bentXs[0], tieY1 + 0.92, d * 0.41}, 0.72)

	// Dry creek boulders scattered beneath the trestle.
	for range 6 {
		bx := rng.RangeF(-hw*0.62, hw*0.62)
		bz := rng.RangeF(-d*0.38, d*0.38)
		br := rng.RangeF(0.22, 0.44)
		bs.rockMid.AddBoulder([3]float64{bx, br * 0.38, bz}, br*1.2, br*0.7, br, rng)
	}
}

// -----------------------------------------------------------------------------
// 8. canyon-diorama: complete curated red-rock canyon vignette combining mesa,
//    arch, hoodoos, dry gulch, and frontier water tower.
// -----------------------------------------------------------------------------

func cnynBuildCanyonDiorama(bs *cnynBuilderSet, w, d, h float64, rng *cnynRNG) {
	hw := w * 0.5
	hd := d * 0.5
	plinthH := 0.36

	// Stratified desert diorama base plinth with subtle red-rock stepped rim.
	bs.rockDeep.AddBox(-hw, 0, -hd, hw, plinthH*0.55, hd)
	bs.talusDust.AddBox(-hw*0.99, plinthH*0.55, -hd*0.99, hw*0.99, plinthH, hd*0.99)

	// 1. Towering stratified mesa-butte anchored in the rear-left quadrant.
	var mesa cnynBuilderSet
	cnynBuildMesaButte(&mesa, 12.0, 10.0, 6.4, rng)
	cnynAppendSet(bs, &mesa, [3]float64{-hw * 0.34, plinthH - 0.04, -hd * 0.30}, 0, 0.24, 0, 0.66)

	// 2. Freestanding sandstone arch framing the rear-right midground.
	var arch cnynBuilderSet
	cnynBuildCanyonArch(&arch, 11.5, 4.6, 6.6, rng)
	cnynAppendSet(bs, &arch, [3]float64{hw * 0.30, plinthH - 0.02, -hd * 0.14}, 0, -0.36, 0, 0.58)

	// 3. Pair of eroded hoodoo spires flanking the canyon mouth.
	var hoodooA, hoodooB cnynBuilderSet
	cnynBuildHoodooSpire(&hoodooA, 3.4, 3.4, 6.8, rng)
	cnynBuildHoodooSpire(&hoodooB, 3.4, 3.4, 6.8, rng)
	cnynAppendSet(bs, &hoodooA, [3]float64{-hw * 0.58, plinthH - 0.02, hd * 0.32}, 0, 0.55, 0, 0.62)
	cnynAppendSet(bs, &hoodooB, [3]float64{hw * 0.64, plinthH - 0.02, hd * 0.28}, 0, -0.82, 0, 0.52)

	// 4. Dry gulch wash with boulders, saguaro cacti, and sagebrush cutting through foreground.
	var gulch cnynBuilderSet
	cnynBuildDryGulch(&gulch, 9.0, 7.5, 3.6, rng)
	cnynAppendSet(bs, &gulch, [3]float64{-hw * 0.02, plinthH - 0.02, hd * 0.34}, 0, 0.12, 0, 0.68)

	// 5. Frontier railroad water tower standing beside the gulch trail.
	var tower cnynBuilderSet
	cnynBuildWaterTower(&tower, 4.4, 4.4, 8.2, rng)
	cnynAppendSet(bs, &tower, [3]float64{hw * 0.34, plinthH - 0.02, hd * 0.42}, 0, -0.45, 0, 0.56)

	// Extra foreground desert scrub & boulders tying the composition together.
	cnynAddSaguaro(bs, [3]float64{-hw * 0.32, plinthH, hd * 0.54}, h*0.30, rng)
	cnynAddPricklyPear(bs, [3]float64{hw * 0.12, plinthH, hd * 0.66}, 0.95, rng)
	cnynAddSageCluster(bs, [3]float64{-hw * 0.46, plinthH, hd * 0.62}, 1.05, rng)
	cnynAddSageCluster(bs, [3]float64{hw * 0.52, plinthH, hd * 0.58}, 0.95, rng)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with desert canyon sun lighting
// -----------------------------------------------------------------------------

// BuildCanyonSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// red-rock canyon GLB asset under golden desert sun or moonlit canyon lighting
// with hero camera framing.
func BuildCanyonSceneDoc(glbRelPath string, report CanyonReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(4.2, radius*2.45)

	az := 0.54 // ~31 deg hero angle
	el := 0.27 // ~15 deg elevation
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.4, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := cnynLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := cnynResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = cnynResolveStyle(DefaultCanyonStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(180.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillInt
	expVal := float32(1.04)
	fogMaxOp := float32(0.55)

	modelID := "canyon_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    cnynRoundF32(camX),
			Y:    cnynRoundF32(camY),
			PosZ: cnynRoundF32(camZ),
			RotX: cnynRoundF32(camPitch),
			RotY: cnynRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "canyon_sun_key",
			Name: "Canyon Sun Key",
			X:    cnynRoundF32(cx - dist*0.80),
			Y:    cnynRoundF32(cy + dist*1.10),
			PosZ: cnynRoundF32(cz + dist*0.55),
			RotX: -0.62,
			RotY: -0.74,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "canyon_bounce_fill",
			Name: "Canyon Bounce Fill",
			X:    cnynRoundF32(cx + spanX*0.85),
			Y:    cnynRoundF32(max(2.5, spanY*0.90)),
			PosZ: cnynRoundF32(cz - spanZ*0.65),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     cnynRoundF32(max(20.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Canyon " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Red-Rock Canyon - " + report.Type,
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

// BuildCanyonSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated red-rock canyon asset.
func BuildCanyonSceneYAML(glbRelPath string, report CanyonReport) ([]byte, error) {
	doc := BuildCanyonSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate canyon scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode canyon scene: %w", err)
	}
	return raw, nil
}

func cnynLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(cnynClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func cnynRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
