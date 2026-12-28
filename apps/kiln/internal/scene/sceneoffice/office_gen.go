package sceneoffice

import (
	"fmt"
	"math"
	"strings"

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

// Supported procedural modern office & workplace interior prop presets for BuildOffice.
const (
	OfficeTypeWorkstation     = "workstation"
	OfficeTypeCubiclePod      = "cubicle-pod"
	OfficeTypeConferenceTable = "conference-table"
	OfficeTypeFilingCabinet   = "filing-cabinet"
	OfficeTypeWaterCooler     = "water-cooler"
	OfficeTypeWhiteboard      = "whiteboard"
	OfficeTypeServerCabinet   = "server-cabinet"
	OfficeTypeOfficeFloor     = "office-floor"
)

// Supported visual material styles for BuildOffice.
const (
	OfficeStyleCorporateGray = "corporate-gray"
	OfficeStyleStartupWood   = "startup-wood"
	OfficeStyleMinimalWhite  = "minimal-white"
	OfficeStyleNightOps      = "night-ops"
)

// Defaults for procedural modern office asset generation.
const (
	DefaultOfficeType  = OfficeTypeWorkstation
	DefaultOfficeStyle = OfficeStyleCorporateGray
	DefaultOfficeSeed  = int64(1)
)

// OfficeTypes returns all 8 supported modern office prop presets in canonical order.
func OfficeTypes() []string {
	return []string{
		OfficeTypeWorkstation,
		OfficeTypeCubiclePod,
		OfficeTypeConferenceTable,
		OfficeTypeFilingCabinet,
		OfficeTypeWaterCooler,
		OfficeTypeWhiteboard,
		OfficeTypeServerCabinet,
		OfficeTypeOfficeFloor,
	}
}

// OfficeStyles returns all 4 supported modern office material styles in canonical order.
func OfficeStyles() []string {
	return []string{
		OfficeStyleCorporateGray,
		OfficeStyleStartupWood,
		OfficeStyleMinimalWhite,
		OfficeStyleNightOps,
	}
}

// OfficeOptions configures procedural modern office & workplace interior prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, UVs,
// outward unit normals, tangents, and distinct PBR materials.
type OfficeOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// OfficeReport summarizes a generated procedural modern office asset.
type OfficeReport struct {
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

type offcDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func offcDefaultDims(preset string) (offcDefaults, bool) {
	switch preset {
	case OfficeTypeWorkstation:
		return offcDefaults{Width: 1.60, Depth: 1.35, Height: 1.32}, true
	case OfficeTypeCubiclePod:
		return offcDefaults{Width: 2.20, Depth: 2.00, Height: 1.68}, true
	case OfficeTypeConferenceTable:
		return offcDefaults{Width: 3.60, Depth: 2.40, Height: 2.25}, true
	case OfficeTypeFilingCabinet:
		return offcDefaults{Width: 0.56, Depth: 0.68, Height: 1.48}, true
	case OfficeTypeWaterCooler:
		return offcDefaults{Width: 0.44, Depth: 0.46, Height: 1.42}, true
	case OfficeTypeWhiteboard:
		return offcDefaults{Width: 1.85, Depth: 0.62, Height: 1.92}, true
	case OfficeTypeServerCabinet:
		return offcDefaults{Width: 0.80, Depth: 1.00, Height: 2.15}, true
	case OfficeTypeOfficeFloor:
		return offcDefaults{Width: 6.40, Depth: 5.40, Height: 2.75}, true
	default:
		return offcDefaults{}, false
	}
}

type offcPalette struct {
	laminateRGB    [3]float32
	laminateRough  float32
	aluminumRGB    [3]float32
	darkMetalRGB   [3]float32
	fabricRGB      [3]float32
	leatherRGB     [3]float32
	plasticRGB     [3]float32
	screenRGB      [3]float32
	screenEmissive float32
	ledGreenRGB    [3]float32
	ledAmberRGB    [3]float32
	accentBlueRGB  [3]float32
	keyHex         string
	fillHex        string
	ambientHex     string
	skyZenith      string
	skyHorizon     string
	skyGround      string
	ambientInt     float32
	keyInt         float32
	fillInt        float32
	exposure       float32
}

func offcResolveStyle(style string) (string, offcPalette, error) {
	s := strings.ToLower(strings.TrimSpace(style))
	if s == "" {
		s = DefaultOfficeStyle
	}
	switch s {
	case OfficeStyleCorporateGray:
		return s, offcPalette{
			laminateRGB:    [3]float32{0.68, 0.70, 0.72},
			laminateRough:  0.34,
			aluminumRGB:    [3]float32{0.76, 0.78, 0.81},
			darkMetalRGB:   [3]float32{0.20, 0.22, 0.25},
			fabricRGB:      [3]float32{0.34, 0.40, 0.48},
			leatherRGB:     [3]float32{0.14, 0.15, 0.17},
			plasticRGB:     [3]float32{0.88, 0.89, 0.90},
			screenRGB:      [3]float32{0.26, 0.64, 0.96},
			screenEmissive: 1.15,
			ledGreenRGB:    [3]float32{0.16, 0.92, 0.44},
			ledAmberRGB:    [3]float32{1.00, 0.66, 0.16},
			accentBlueRGB:  [3]float32{0.18, 0.48, 0.84},
			keyHex:         "#f4f7ff",
			fillHex:        "#c8d8f0",
			ambientHex:     "#9aa8bd",
			skyZenith:      "#273142",
			skyHorizon:     "#58667a",
			skyGround:      "#1d222b",
			ambientInt:     0.42,
			keyInt:         1.65,
			fillInt:        0.75,
			exposure:       1.05,
		}, nil
	case OfficeStyleStartupWood:
		return s, offcPalette{
			laminateRGB:    [3]float32{0.66, 0.47, 0.29},
			laminateRough:  0.42,
			aluminumRGB:    [3]float32{0.78, 0.78, 0.76},
			darkMetalRGB:   [3]float32{0.16, 0.17, 0.19},
			fabricRGB:      [3]float32{0.26, 0.48, 0.44},
			leatherRGB:     [3]float32{0.42, 0.24, 0.15},
			plasticRGB:     [3]float32{0.93, 0.92, 0.88},
			screenRGB:      [3]float32{0.32, 0.76, 0.88},
			screenEmissive: 1.10,
			ledGreenRGB:    [3]float32{0.20, 0.88, 0.46},
			ledAmberRGB:    [3]float32{1.00, 0.72, 0.24},
			accentBlueRGB:  [3]float32{0.20, 0.56, 0.78},
			keyHex:         "#fff5e6",
			fillHex:        "#ffe0bd",
			ambientHex:     "#bfa893",
			skyZenith:      "#352c26",
			skyHorizon:     "#75614e",
			skyGround:      "#261f1a",
			ambientInt:     0.46,
			keyInt:         1.75,
			fillInt:        0.85,
			exposure:       1.08,
		}, nil
	case OfficeStyleMinimalWhite:
		return s, offcPalette{
			laminateRGB:    [3]float32{0.92, 0.93, 0.94},
			laminateRough:  0.24,
			aluminumRGB:    [3]float32{0.84, 0.86, 0.88},
			darkMetalRGB:   [3]float32{0.32, 0.34, 0.37},
			fabricRGB:      [3]float32{0.72, 0.75, 0.78},
			leatherRGB:     [3]float32{0.82, 0.83, 0.84},
			plasticRGB:     [3]float32{0.96, 0.96, 0.97},
			screenRGB:      [3]float32{0.36, 0.72, 1.00},
			screenEmissive: 1.05,
			ledGreenRGB:    [3]float32{0.18, 0.90, 0.52},
			ledAmberRGB:    [3]float32{1.00, 0.68, 0.22},
			accentBlueRGB:  [3]float32{0.24, 0.58, 0.92},
			keyHex:         "#ffffff",
			fillHex:        "#e4eefc",
			ambientHex:     "#cdd6e3",
			skyZenith:      "#5a687d",
			skyHorizon:     "#a5b3c4",
			skyGround:      "#414a57",
			ambientInt:     0.55,
			keyInt:         1.80,
			fillInt:        0.90,
			exposure:       1.02,
		}, nil
	case OfficeStyleNightOps:
		return s, offcPalette{
			laminateRGB:    [3]float32{0.17, 0.19, 0.23},
			laminateRough:  0.28,
			aluminumRGB:    [3]float32{0.44, 0.48, 0.54},
			darkMetalRGB:   [3]float32{0.09, 0.10, 0.13},
			fabricRGB:      [3]float32{0.14, 0.18, 0.24},
			leatherRGB:     [3]float32{0.08, 0.09, 0.11},
			plasticRGB:     [3]float32{0.62, 0.66, 0.72},
			screenRGB:      [3]float32{0.14, 0.86, 0.96},
			screenEmissive: 1.85,
			ledGreenRGB:    [3]float32{0.12, 1.00, 0.48},
			ledAmberRGB:    [3]float32{1.00, 0.52, 0.10},
			accentBlueRGB:  [3]float32{0.10, 0.62, 0.98},
			keyHex:         "#88b4ff",
			fillHex:        "#36d1e8",
			ambientHex:     "#26334a",
			skyZenith:      "#080c16",
			skyHorizon:     "#162238",
			skyGround:      "#05080f",
			ambientInt:     0.22,
			keyInt:         1.10,
			fillInt:        0.95,
			exposure:       1.15,
		}, nil
	default:
		return "", offcPalette{}, fmt.Errorf("scene: unsupported office style %q (want one of: %s)", style, strings.Join(OfficeStyles(), ", "))
	}
}

type offcResolvedOpts struct {
	preset  string
	style   string
	palette offcPalette
	width   float64
	depth   float64
	height  float64
	defDims offcDefaults
	seed    int64
}

func offcIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func offcResolveOpts(opts OfficeOptions) (offcResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultOfficeType
	}
	defs, ok := offcDefaultDims(preset)
	if !ok {
		return offcResolvedOpts{}, fmt.Errorf("scene: unsupported office type %q (want one of: %s)", opts.Type, strings.Join(OfficeTypes(), ", "))
	}

	style, palette, err := offcResolveStyle(opts.Style)
	if err != nil {
		return offcResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !offcIsPosFinite(w) {
		return offcResolvedOpts{}, fmt.Errorf("scene: office width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !offcIsPosFinite(d) {
		return offcResolvedOpts{}, fmt.Errorf("scene: office depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !offcIsPosFinite(h) {
		return offcResolvedOpts{}, fmt.Errorf("scene: office height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultOfficeSeed
	}

	return offcResolvedOpts{
		preset:  preset,
		style:   style,
		palette: palette,
		width:   w,
		depth:   d,
		height:  h,
		defDims: defs,
		seed:    seed,
	}, nil
}

// offcRNG is a deterministic xorshift64* PRNG for repeatable geometry variations.
type offcRNG struct {
	state uint64
}

func offcNewRNG(seed int64) *offcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x5f3759df12345678
	}
	return &offcRNG{state: s}
}

func (r *offcRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *offcRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *offcRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

func (r *offcRNG) Signed(amp float64) float64 {
	return (r.Unit()*2.0 - 1.0) * amp
}

func (r *offcRNG) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// offcMeshBuilder accumulates positions, normals, UVs, and triangle indices for one PBR material slot.
type offcMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type offcBuilderSet struct {
	laminate   offcMeshBuilder
	aluminum   offcMeshBuilder
	darkMetal  offcMeshBuilder
	fabric     offcMeshBuilder
	leather    offcMeshBuilder
	plastic    offcMeshBuilder
	glass      offcMeshBuilder
	waterJug   offcMeshBuilder
	screen     offcMeshBuilder
	ledGreen   offcMeshBuilder
	ledAmber   offcMeshBuilder
	accentBlue offcMeshBuilder
}

func (bs *offcBuilderSet) All() []*offcMeshBuilder {
	return []*offcMeshBuilder{
		&bs.laminate, &bs.aluminum, &bs.darkMetal, &bs.fabric,
		&bs.leather, &bs.plastic, &bs.glass, &bs.waterJug,
		&bs.screen, &bs.ledGreen, &bs.ledAmber, &bs.accentBlue,
	}
}

func offcVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func offcVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func offcVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func offcVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func offcVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func offcVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func offcVecNorm(a [3]float64) [3]float64 {
	l := offcVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func offcToVec3(a [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
}

func offcClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func offcRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func offcOrthoBasis(axis [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(offcVecDot(axis, up)) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := offcVecNorm(offcVecCross(up, axis))
	v := offcVecNorm(offcVecCross(axis, u))
	return u, v
}

func (b *offcMeshBuilder) AddQuad(a, bPt, c, d [3]float64, uvScale float64) {
	e1 := offcVecSub(bPt, a)
	e2 := offcVecSub(d, a)
	n := offcVecNorm(offcVecCross(e1, e2))
	uLen := offcVecLen(e1) * uvScale
	vLen := offcVecLen(e2) * uvScale
	if uLen < 1e-4 {
		uLen = 1
	}
	if vLen < 1e-4 {
		vLen = 1
	}

	base := uint32(len(b.Pos))
	nv := offcToVec3(n)
	b.Pos = append(b.Pos, offcToVec3(a), offcToVec3(bPt), offcToVec3(c), offcToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uLen), Y: 0},
		math3d.Vec2{X: float32(uLen), Y: float32(vLen)},
		math3d.Vec2{X: 0, Y: float32(vLen)},
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *offcMeshBuilder) AddTri(a, bPt, c [3]float64, uvScale float64) {
	e1 := offcVecSub(bPt, a)
	e2 := offcVecSub(c, a)
	n := offcVecNorm(offcVecCross(e1, e2))
	uLen := offcVecLen(e1) * uvScale
	vLen := offcVecLen(e2) * uvScale
	if uLen < 1e-4 {
		uLen = 1
	}
	if vLen < 1e-4 {
		vLen = 1
	}
	base := uint32(len(b.Pos))
	nv := offcToVec3(n)
	b.Pos = append(b.Pos, offcToVec3(a), offcToVec3(bPt), offcToVec3(c))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uLen), Y: 0},
		math3d.Vec2{X: float32(uLen * 0.5), Y: float32(vLen)},
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *offcMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *offcMeshBuilder) AddOrientedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	if sx < 1e-5 || sy < 1e-5 || sz < 1e-5 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(lx, ly, lz float64) [3]float64 {
		return offcVecAdd(center, offcRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *offcMeshBuilder) AddCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int) {
	if segs < 5 {
		segs = 5
	}
	diff := offcVecSub(p1, p0)
	length := offcVecLen(diff)
	if length < 1e-5 || (r0 < 1e-5 && r1 < 1e-5) {
		return
	}
	axis := offcVecScale(diff, 1.0/length)
	u, v := offcOrthoBasis(axis)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := range segs {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := offcVecAdd(offcVecScale(u, ca), offcVecScale(v, sa))
		ring0[i] = offcVecAdd(p0, offcVecScale(dir, r0))
		ring1[i] = offcVecAdd(p1, offcVecScale(dir, r1))
	}

	for i := range segs {
		j := (i + 1) % segs
		b.AddQuad(ring0[i], ring0[j], ring1[j], ring1[i], 1.0)
	}
	if r0 > 1e-5 {
		for i := 1; i < segs-1; i++ {
			b.AddTri(ring0[0], ring0[i+1], ring0[i], 1.0)
		}
	}
	if r1 > 1e-5 {
		for i := 1; i < segs-1; i++ {
			b.AddTri(ring1[0], ring1[i], ring1[i+1], 1.0)
		}
	}
}

func (b *offcMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		p := b.Pos[i]
		b.Pos[i] = math3d.Vec3{
			X: float32(float64(p.X) * sx),
			Y: float32(float64(p.Y)*sy + dy),
			Z: float32(float64(p.Z) * sz),
		}
		n := b.Nrm[i]
		nn := offcVecNorm([3]float64{float64(n.X) * invX, float64(n.Y) * invY, float64(n.Z) * invZ})
		b.Nrm[i] = offcToVec3(nn)
	}
}

func offcAppendBuilder(dst, src *offcMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	base := uint32(len(dst.Pos))
	for i := range src.Pos {
		p := [3]float64{float64(src.Pos[i].X) * scale, float64(src.Pos[i].Y) * scale, float64(src.Pos[i].Z) * scale}
		pr := offcVecAdd(offset, offcRotEuler(p, rx, ry, rz))
		n := [3]float64{float64(src.Nrm[i].X), float64(src.Nrm[i].Y), float64(src.Nrm[i].Z)}
		nr := offcVecNorm(offcRotEuler(n, rx, ry, rz))
		dst.Pos = append(dst.Pos, offcToVec3(pr))
		dst.Nrm = append(dst.Nrm, offcToVec3(nr))
		dst.Uv = append(dst.Uv, src.Uv[i])
	}
	for _, id := range src.Idx {
		dst.Idx = append(dst.Idx, base+id)
	}
}

func offcAppendSet(dst, src *offcBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dAll := dst.All()
	sAll := src.All()
	for i := range dAll {
		offcAppendBuilder(dAll[i], sAll[i], offset, rx, ry, rz, scale)
	}
}

func offcSetBoundsY(bs *offcBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range bs.All() {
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
// BuildOffice entry point
// -----------------------------------------------------------------------------

// BuildOffice generates a deterministic procedural modern office or workplace
// interior prop/vignette aligned flush to y = 0 with clean UVs, outward unit
// normals, tangents, and distinct PBR materials.
func BuildOffice(opts OfficeOptions) (*scenemodel.Built, OfficeReport, error) {
	norm, err := offcResolveOpts(opts)
	if err != nil {
		return nil, OfficeReport{}, err
	}

	rng := offcNewRNG(norm.seed)
	var bs offcBuilderSet

	switch norm.preset {
	case OfficeTypeWorkstation:
		offcBuildWorkstation(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case OfficeTypeCubiclePod:
		offcBuildCubiclePod(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case OfficeTypeConferenceTable:
		offcBuildConferenceTable(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case OfficeTypeFilingCabinet:
		offcBuildFilingCabinet(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case OfficeTypeWaterCooler:
		offcBuildWaterCooler(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case OfficeTypeWhiteboard:
		offcBuildWhiteboard(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case OfficeTypeServerCabinet:
		offcBuildServerCabinet(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case OfficeTypeOfficeFloor:
		offcBuildOfficeFloor(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := offcSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}

	for _, b := range bs.All() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	emMul := pal.screenEmissive

	type offcSlot struct {
		name         string
		builder      *offcMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
	}

	slots := []offcSlot{
		{
			name:      "desk_laminate",
			builder:   &bs.laminate,
			color:     math3d.Vec4{X: pal.laminateRGB[0], Y: pal.laminateRGB[1], Z: pal.laminateRGB[2], W: 1.0},
			roughness: pal.laminateRough,
			metallic:  0.04,
		},
		{
			name:      "brushed_aluminum",
			builder:   &bs.aluminum,
			color:     math3d.Vec4{X: pal.aluminumRGB[0], Y: pal.aluminumRGB[1], Z: pal.aluminumRGB[2], W: 1.0},
			roughness: 0.24,
			metallic:  0.90,
		},
		{
			name:      "dark_steel",
			builder:   &bs.darkMetal,
			color:     math3d.Vec4{X: pal.darkMetalRGB[0], Y: pal.darkMetalRGB[1], Z: pal.darkMetalRGB[2], W: 1.0},
			roughness: 0.42,
			metallic:  0.65,
		},
		{
			name:      "acoustic_fabric",
			builder:   &bs.fabric,
			color:     math3d.Vec4{X: pal.fabricRGB[0], Y: pal.fabricRGB[1], Z: pal.fabricRGB[2], W: 1.0},
			roughness: 0.88,
			metallic:  0.0,
		},
		{
			name:      "office_leatherette",
			builder:   &bs.leather,
			color:     math3d.Vec4{X: pal.leatherRGB[0], Y: pal.leatherRGB[1], Z: pal.leatherRGB[2], W: 1.0},
			roughness: 0.48,
			metallic:  0.04,
		},
		{
			name:      "matte_plastic",
			builder:   &bs.plastic,
			color:     math3d.Vec4{X: pal.plasticRGB[0], Y: pal.plasticRGB[1], Z: pal.plasticRGB[2], W: 1.0},
			roughness: 0.36,
			metallic:  0.02,
		},
		{
			name:         "clear_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: 0.82, Y: 0.90, Z: 0.96, W: 0.32},
			roughness:    0.06,
			metallic:     0.05,
			transmission: 0.72,
			ior:          1.50,
		},
		{
			name:         "water_jug_blue",
			builder:      &bs.waterJug,
			color:        math3d.Vec4{X: 0.36, Y: 0.72, Z: 0.96, W: 0.46},
			roughness:    0.08,
			metallic:     0.02,
			transmission: 0.65,
			ior:          1.34,
		},
		{
			name:      "screen_emissive",
			builder:   &bs.screen,
			color:     math3d.Vec4{X: pal.screenRGB[0], Y: pal.screenRGB[1], Z: pal.screenRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.screenRGB[0] * emMul,
				Y: pal.screenRGB[1] * emMul,
				Z: pal.screenRGB[2] * emMul,
			},
		},
		{
			name:      "led_green",
			builder:   &bs.ledGreen,
			color:     math3d.Vec4{X: pal.ledGreenRGB[0], Y: pal.ledGreenRGB[1], Z: pal.ledGreenRGB[2], W: 1.0},
			roughness: 0.16,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.ledGreenRGB[0] * emMul * 1.15,
				Y: pal.ledGreenRGB[1] * emMul * 1.15,
				Z: pal.ledGreenRGB[2] * emMul * 1.15,
			},
		},
		{
			name:      "led_amber",
			builder:   &bs.ledAmber,
			color:     math3d.Vec4{X: pal.ledAmberRGB[0], Y: pal.ledAmberRGB[1], Z: pal.ledAmberRGB[2], W: 1.0},
			roughness: 0.18,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.ledAmberRGB[0] * emMul * 1.05,
				Y: pal.ledAmberRGB[1] * emMul * 1.05,
				Z: pal.ledAmberRGB[2] * emMul * 1.05,
			},
		},
		{
			name:      "accent_blue",
			builder:   &bs.accentBlue,
			color:     math3d.Vec4{X: pal.accentBlueRGB[0], Y: pal.accentBlueRGB[1], Z: pal.accentBlueRGB[2], W: 1.0},
			roughness: 0.34,
			metallic:  0.05,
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
			Indices:   sl.builder.Idx,
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, OfficeReport{}, fmt.Errorf("scene: office %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, OfficeReport{}, fmt.Errorf("scene: office %q produced no geometry", norm.preset)
	}

	nodeName := "office_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, OfficeReport{}, err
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

	report := OfficeReport{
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
	return built, report, nil
}

// -----------------------------------------------------------------------------
// Shared furniture sub-components
// -----------------------------------------------------------------------------

func offcAddSwivelChair(bs *offcBuilderSet, cx, cz, yaw float64) {
	var ch offcBuilderSet
	// 5-star caster base and wheels.
	hubY := 0.09
	ch.darkMetal.AddCylinderBetween([3]float64{0, 0.05, 0}, [3]float64{0, 0.13, 0}, 0.042, 0.036, 10)
	for i := range 5 {
		ang := float64(i) * 2.0 * math.Pi / 5.0
		ex := math.Cos(ang) * 0.28
		ez := math.Sin(ang) * 0.28
		ch.aluminum.AddCylinderBetween([3]float64{0, hubY, 0}, [3]float64{ex, 0.06, ez}, 0.018, 0.014, 6)
		ch.darkMetal.AddCylinderBetween([3]float64{ex, 0.055, ez}, [3]float64{ex, 0.0, ez}, 0.024, 0.024, 8)
	}
	// Pneumatic gas lift cylinder.
	ch.darkMetal.AddCylinderBetween([3]float64{0, 0.13, 0}, [3]float64{0, 0.44, 0}, 0.026, 0.022, 10)
	// Seat under-plate + contoured leatherette seat cushion.
	ch.darkMetal.AddBox(-0.14, 0.43, -0.14, 0.14, 0.46, 0.14)
	ch.leather.AddBox(-0.24, 0.46, -0.23, 0.24, 0.52, 0.22)
	// Curved spine + ergonomic backrest (fabric upper + leatherette frame).
	ch.aluminum.AddBox(-0.045, 0.45, -0.26, 0.045, 0.72, -0.22)
	ch.leather.AddOrientedBox([3]float64{0, 0.78, -0.22}, 0.44, 0.48, 0.055, -0.10, 0, 0)
	ch.fabric.AddOrientedBox([3]float64{0, 0.79, -0.195}, 0.38, 0.40, 0.025, -0.10, 0, 0)
	// Left & right T-armrests.
	for _, side := range []float64{-1, 1} {
		ax := side * 0.26
		ch.darkMetal.AddBox(ax-0.018, 0.46, -0.05, ax+0.018, 0.65, 0.05)
		ch.leather.AddBox(ax-0.032, 0.65, -0.14, ax+0.032, 0.68, 0.12)
	}
	offcAppendSet(bs, &ch, [3]float64{cx, 0, cz}, 0, yaw, 0, 1.0)
}

func offcAddMonitor(bs *offcBuilderSet, cx, deskY, cz, width, height, yaw float64) {
	var mon offcBuilderSet
	// Stand foot + vertical neck + VESA hinge.
	mon.aluminum.AddBox(-0.11, 0, -0.09, 0.11, 0.012, 0.08)
	mon.aluminum.AddBox(-0.024, 0.012, -0.06, 0.024, 0.19, -0.03)
	mon.darkMetal.AddBox(-0.05, 0.15, -0.04, 0.05, 0.22, -0.01)
	// Bezel housing.
	hw := width * 0.5
	y0 := 0.12
	y1 := y0 + height
	mon.darkMetal.AddBox(-hw, y0, -0.02, hw, y1, 0.012)
	// Emissive display surface on +Z face.
	inset := 0.016
	mon.screen.AddBox(-hw+inset, y0+inset+0.008, 0.012, hw-inset, y1-inset, 0.018)
	// Subtle status LED on bottom right bezel.
	mon.ledGreen.AddBox(hw-0.036, y0+0.005, 0.012, hw-0.022, y0+0.011, 0.017)

	offcAppendSet(bs, &mon, [3]float64{cx, deskY, cz}, 0, yaw, 0, 1.0)
}

func offcAddKeyboardMouse(bs *offcBuilderSet, cx, deskY, cz, yaw float64) {
	var km offcBuilderSet
	// Desk mat.
	km.fabric.AddBox(-0.32, 0, -0.12, 0.34, 0.004, 0.12)
	// Keyboard base + keycap deck.
	km.darkMetal.AddBox(-0.26, 0.004, -0.07, 0.14, 0.018, 0.07)
	km.plastic.AddBox(-0.245, 0.018, -0.055, 0.125, 0.025, 0.055)
	// Mouse body + scroll wheel.
	km.darkMetal.AddBox(0.20, 0.004, -0.045, 0.265, 0.028, 0.055)
	km.aluminum.AddBox(0.228, 0.026, -0.032, 0.237, 0.033, -0.010)
	offcAppendSet(bs, &km, [3]float64{cx, deskY, cz}, 0, yaw, 0, 1.0)
}

func offcAddDeskLamp(bs *offcBuilderSet, cx, deskY, cz, yaw float64) {
	var lp offcBuilderSet
	// Circular weighted base.
	lp.darkMetal.AddCylinderBetween([3]float64{0, 0, 0}, [3]float64{0, 0.022, 0}, 0.075, 0.07, 12)
	// Articulated twin aluminum arms.
	lp.aluminum.AddCylinderBetween([3]float64{0, 0.02, 0}, [3]float64{-0.05, 0.24, -0.04}, 0.011, 0.010, 8)
	lp.darkMetal.AddCylinderBetween([3]float64{-0.05, 0.23, -0.04}, [3]float64{-0.05, 0.255, -0.04}, 0.018, 0.018, 8)
	lp.aluminum.AddCylinderBetween([3]float64{-0.05, 0.24, -0.04}, [3]float64{0.10, 0.39, 0.06}, 0.010, 0.009, 8)
	// Lamp shade + warm emissive diffuser.
	lp.darkMetal.AddOrientedBox([3]float64{0.13, 0.37, 0.08}, 0.14, 0.032, 0.075, 0.20, 0, -0.25)
	lp.ledAmber.AddOrientedBox([3]float64{0.13, 0.354, 0.08}, 0.11, 0.012, 0.055, 0.20, 0, -0.25)
	offcAppendSet(bs, &lp, [3]float64{cx, deskY, cz}, 0, yaw, 0, 1.0)
}

// -----------------------------------------------------------------------------
// 1. workstation: desk with dual monitors, keyboard, mouse, swivel chair, lamp
// -----------------------------------------------------------------------------

func offcBuildWorkstation(bs *offcBuilderSet, w, d, _ float64, rng *offcRNG) {
	deskW := w
	deskD := 0.78
	deskY := 0.74
	deskZ := -d*0.5 + deskD*0.5

	// Laminate desktop + front chamfered edge.
	bs.laminate.AddBox(-deskW*0.5, deskY-0.032, deskZ-deskD*0.5, deskW*0.5, deskY, deskZ+deskD*0.5)
	// Brushed aluminum T-legs + horizontal stretcher + dark modesty panel.
	for _, side := range []float64{-1, 1} {
		lx := side * (deskW*0.5 - 0.09)
		bs.aluminum.AddBox(lx-0.028, 0, deskZ-deskD*0.42, lx+0.028, 0.038, deskZ+deskD*0.42)
		bs.aluminum.AddBox(lx-0.025, 0.038, deskZ-0.04, lx+0.025, deskY-0.032, deskZ+0.04)
	}
	bs.darkMetal.AddBox(-deskW*0.5+0.11, deskY-0.14, deskZ-0.03, deskW*0.5-0.11, deskY-0.08, deskZ+0.03)
	bs.fabric.AddBox(-deskW*0.5+0.14, deskY-0.36, deskZ-deskD*0.44, deskW*0.5-0.14, deskY-0.04, deskZ-deskD*0.41)

	// Dual 27-inch monitors angled slightly inward.
	monSpread := 0.295
	ang := 0.14 + rng.Signed(0.03)
	offcAddMonitor(bs, -monSpread, deskY, deskZ-0.18, 0.56, 0.34, ang)
	offcAddMonitor(bs, monSpread, deskY, deskZ-0.18, 0.56, 0.34, -ang)

	// Keyboard and mouse centered in front of monitors.
	offcAddKeyboardMouse(bs, rng.Signed(0.02), deskY, deskZ+0.14, rng.Signed(0.03))

	// Articulated desk lamp on left side.
	offcAddDeskLamp(bs, -deskW*0.5+0.16, deskY, deskZ-0.12, 0.35+rng.Signed(0.15))

	// Coffee mug + document folder stack on right side.
	mugX := deskW*0.5 - 0.18 + rng.Signed(0.03)
	mugZ := deskZ + 0.12 + rng.Signed(0.03)
	bs.plastic.AddCylinderBetween([3]float64{mugX, deskY, mugZ}, [3]float64{mugX, deskY + 0.095, mugZ}, 0.038, 0.041, 10)
	bs.accentBlue.AddBox(deskW*0.5-0.34, deskY, deskZ-0.22, deskW*0.5-0.10, deskY+0.016, deskZ-0.01)
	bs.plastic.AddBox(deskW*0.5-0.33, deskY+0.016, deskZ-0.21, deskW*0.5-0.11, deskY+0.026, deskZ-0.02)

	// Swivel chair pulled slightly back in front of the desk.
	chairYaw := math.Pi + rng.Signed(0.22)
	offcAddSwivelChair(bs, rng.Signed(0.06), deskZ+deskD*0.5+0.26, chairYaw)
}

// -----------------------------------------------------------------------------
// 2. cubicle-pod: acoustic fabric partition walls, corner desk, overhead shelf,
//    monitor, and chair
// -----------------------------------------------------------------------------

func offcBuildCubiclePod(bs *offcBuilderSet, w, d, h float64, rng *offcRNG) {
	hw := w * 0.5
	hd := d * 0.5
	wallT := 0.075
	fabricH := h * 0.78

	// Back partition wall: dark kickplate + acoustic fabric + clear glass transom + aluminum frame.
	bs.darkMetal.AddBox(-hw, 0, -hd, hw, 0.10, -hd+wallT)
	bs.fabric.AddBox(-hw+0.03, 0.10, -hd+0.008, hw-0.03, fabricH, -hd+wallT-0.008)
	bs.glass.AddBox(-hw+0.04, fabricH+0.03, -hd+0.025, hw-0.04, h-0.035, -hd+wallT-0.025)
	// Vertical aluminum stiles and horizontal rails on back wall.
	bs.aluminum.AddBox(-hw, 0, -hd, -hw+0.035, h, -hd+wallT)
	bs.aluminum.AddBox(hw-0.035, 0, -hd, hw, h, -hd+wallT)
	bs.aluminum.AddBox(-hw, fabricH, -hd, hw, fabricH+0.032, -hd+wallT)
	bs.aluminum.AddBox(-hw, h-0.035, -hd, hw, h, -hd+wallT)

	// Left and right side partition wings (right wing shorter for entry opening).
	bs.darkMetal.AddBox(-hw, 0, -hd+wallT, -hw+wallT, 0.10, hd)
	bs.fabric.AddBox(-hw+0.008, 0.10, -hd+wallT, -hw+wallT-0.008, fabricH, hd-0.03)
	bs.aluminum.AddBox(-hw, 0, hd-0.035, -hw+wallT, fabricH+0.032, hd)
	bs.aluminum.AddBox(-hw, fabricH, -hd+wallT, -hw+wallT, fabricH+0.032, hd)

	rightDepth := d * 0.62
	bs.darkMetal.AddBox(hw-wallT, 0, -hd+wallT, hw, 0.10, -hd+rightDepth)
	bs.fabric.AddBox(hw-wallT+0.008, 0.10, -hd+wallT, hw-0.008, fabricH, -hd+rightDepth-0.03)
	bs.aluminum.AddBox(hw-wallT, 0, -hd+rightDepth-0.035, hw, fabricH+0.032, -hd+rightDepth)
	bs.aluminum.AddBox(hw-wallT, fabricH, -hd+wallT, hw, fabricH+0.032, -hd+rightDepth)

	// L-shaped corner desk.
	deskY := 0.74
	bs.laminate.AddBox(-hw+wallT, deskY-0.032, -hd+wallT, hw-wallT, deskY, -hd+wallT+0.72)
	bs.laminate.AddBox(-hw+wallT, deskY-0.032, -hd+wallT+0.72, -hw+wallT+0.68, deskY, hd-0.12)
	// Support legs.
	bs.aluminum.AddBox(hw-wallT-0.08, 0, -hd+wallT+0.62, hw-wallT-0.04, deskY-0.032, -hd+wallT+0.66)
	bs.aluminum.AddBox(-hw+wallT+0.58, 0, hd-0.20, -hw+wallT+0.62, deskY-0.032, hd-0.16)

	// Under-desk 3-drawer rolling pedestal on right side.
	pedX0 := hw - wallT - 0.44
	pedX1 := hw - wallT - 0.04
	bs.darkMetal.AddBox(pedX0, 0.03, -hd+wallT+0.06, pedX1, deskY-0.06, -hd+wallT+0.62)
	for di := range 3 {
		dy0 := 0.07 + float64(di)*0.195
		bs.aluminum.AddBox(pedX0+0.12, dy0+0.13, -hd+wallT+0.62, pedX1-0.12, dy0+0.15, -hd+wallT+0.64)
	}

	// Overhead binder shelf on back wall with binders.
	shelfY := fabricH - 0.24
	bs.aluminum.AddBox(-hw+0.16, shelfY, -hd+wallT, hw-0.16, shelfY+0.025, -hd+wallT+0.28)
	bs.aluminum.AddBox(-hw+0.16, shelfY-0.08, -hd+wallT, -hw+0.19, shelfY, -hd+wallT+0.24)
	bs.aluminum.AddBox(hw-0.19, shelfY-0.08, -hd+wallT, hw-0.16, shelfY, -hd+wallT+0.24)
	for bi := range 5 {
		bx := -hw + 0.24 + float64(bi)*0.075
		bh := 0.24 + rng.RangeF(-0.02, 0.03)
		if bi%2 == 0 {
			bs.accentBlue.AddBox(bx, shelfY+0.025, -hd+wallT+0.03, bx+0.055, shelfY+0.025+bh, -hd+wallT+0.24)
		} else {
			bs.plastic.AddBox(bx, shelfY+0.025, -hd+wallT+0.03, bx+0.055, shelfY+0.025+bh, -hd+wallT+0.24)
		}
	}

	// Ultrawide monitor, keyboard/mouse, and desk lamp.
	offcAddMonitor(bs, -0.10, deskY, -hd+wallT+0.24, 0.72, 0.34, rng.Signed(0.05))
	offcAddKeyboardMouse(bs, -0.10, deskY, -hd+wallT+0.54, rng.Signed(0.04))
	offcAddDeskLamp(bs, -hw+wallT+0.22, deskY, -hd+wallT+0.96, -0.45+rng.Signed(0.15))

	// Swivel chair tucked into the L-corner.
	offcAddSwivelChair(bs, 0.14+rng.Signed(0.06), 0.18+rng.Signed(0.06), math.Pi+0.28+rng.Signed(0.18))
}

// -----------------------------------------------------------------------------
// 3. conference-table: long boardroom table, surrounding chairs, center
//    speakerphone/power strip, and wall presentation screen
// -----------------------------------------------------------------------------

func offcBuildConferenceTable(bs *offcBuilderSet, w, d, h float64, rng *offcRNG) {
	tblW := w * 0.78
	tblD := d * 0.48
	tblY := 0.75

	// Beveled laminate boardroom tabletop.
	bs.laminate.AddBox(-tblW*0.5, tblY-0.042, -tblD*0.5, tblW*0.5, tblY, tblD*0.5)
	// Twin architectural aluminum pedestal legs + central cable spine.
	for _, sx := range []float64{-tblW * 0.30, tblW * 0.30} {
		bs.aluminum.AddBox(sx-0.06, 0, -tblD*0.36, sx+0.06, 0.04, tblD*0.36)
		bs.darkMetal.AddBox(sx-0.045, 0.04, -tblD*0.26, sx+0.045, tblY-0.042, tblD*0.26)
	}
	bs.darkMetal.AddBox(-tblW*0.30, tblY-0.14, -0.08, tblW*0.30, tblY-0.042, 0.08)

	// Recessed aluminum power/data strip along table centerline.
	bs.aluminum.AddBox(-tblW*0.28, tblY, -0.065, tblW*0.28, tblY+0.008, 0.065)
	for _, px := range []float64{-tblW * 0.18, tblW * 0.18} {
		bs.darkMetal.AddBox(px-0.06, tblY+0.008, -0.04, px+0.06, tblY+0.014, 0.04)
	}

	// Center conference speakerphone with green active-call LED ring.
	bs.darkMetal.AddCylinderBetween([3]float64{0, tblY + 0.008, 0}, [3]float64{0, tblY + 0.042, 0}, 0.11, 0.085, 12)
	bs.ledGreen.AddCylinderBetween([3]float64{0, tblY + 0.042, 0}, [3]float64{0, tblY + 0.048, 0}, 0.036, 0.036, 10)

	// 6 executive chairs around the table (3 on -Z side, 3 on +Z side).
	for i := range 3 {
		cx := -tblW*0.34 + float64(i)*tblW*0.34
		offcAddSwivelChair(bs, cx+rng.Signed(0.03), tblD*0.5+0.24+rng.Signed(0.04), math.Pi+rng.Signed(0.14))
		offcAddSwivelChair(bs, cx+rng.Signed(0.03), -tblD*0.5-0.24+rng.Signed(0.04), rng.Signed(0.14))
	}

	// Presentation wall display stand at the -X head of the boardroom.
	wallX := -w*0.5 + 0.12
	bs.darkMetal.AddBox(wallX-0.06, 0, -0.82, wallX+0.04, h, 0.82)
	bs.fabric.AddBox(wallX+0.04, 0.10, -0.76, wallX+0.07, h-0.10, 0.76)
	// Large widescreen presentation monitor.
	bs.darkMetal.AddBox(wallX+0.07, 1.02, -0.68, wallX+0.12, 1.84, 0.68)
	bs.screen.AddBox(wallX+0.12, 1.06, -0.64, wallX+0.135, 1.80, 0.64)
	// Video-conferencing camera bar on top of screen.
	bs.aluminum.AddBox(wallX+0.09, 1.84, -0.18, wallX+0.14, 1.89, 0.18)
	bs.ledGreen.AddBox(wallX+0.14, 1.86, -0.02, wallX+0.148, 1.875, 0.02)
}

// -----------------------------------------------------------------------------
// 4. filing-cabinet: tall 4-drawer steel cabinet with pulls, label holders, and
//    top inbox tray
// -----------------------------------------------------------------------------

func offcBuildFilingCabinet(bs *offcBuilderSet, w, d, h float64, rng *offcRNG) {
	hw := w * 0.5
	hd := d * 0.5
	bodyH := h - 0.14

	// Recessed base plinth + main steel cabinet shell.
	bs.darkMetal.AddBox(-hw+0.02, 0, -hd+0.02, hw-0.02, 0.05, hd-0.02)
	bs.darkMetal.AddBox(-hw, 0.05, -hd, hw, bodyH, hd-0.02)

	// 4 vertical drawers with pulls and label holders (one drawer slightly ajar).
	ajarIdx := rng.Intn(4)
	drawerArea := bodyH - 0.10
	drawerH := drawerArea / 4.0
	for i := range 4 {
		y0 := 0.07 + float64(i)*drawerH + 0.008
		y1 := 0.07 + float64(i+1)*drawerH - 0.008
		pullOut := 0.0
		if i == ajarIdx {
			pullOut = 0.03 + rng.RangeF(0.01, 0.05)
		}
		zFront := hd + pullOut
		// Drawer side box when ajar.
		if pullOut > 0.005 {
			bs.aluminum.AddBox(-hw+0.03, y0+0.01, hd-0.02, hw-0.03, y1-0.04, zFront-0.015)
		}
		// Drawer faceplate.
		bs.darkMetal.AddBox(-hw+0.018, y0, zFront-0.022, hw-0.018, y1, zFront)
		// Brushed aluminum pull bar.
		ym := 0.5 * (y0 + y1)
		bs.aluminum.AddBox(-0.085, ym+0.035, zFront, 0.085, ym+0.055, zFront+0.024)
		// Label holder frame + white card.
		bs.aluminum.AddBox(-0.062, ym-0.035, zFront, 0.062, ym+0.015, zFront+0.008)
		bs.plastic.AddBox(-0.050, ym-0.026, zFront+0.006, 0.050, ym+0.006, zFront+0.011)
	}

	// Top-right cylinder key lock.
	bs.aluminum.AddCylinderBetween([3]float64{hw - 0.065, bodyH - 0.045, hd - 0.02}, [3]float64{hw - 0.065, bodyH - 0.045, hd + 0.006}, 0.014, 0.014, 10)

	// Top stacked document inbox/outbox trays + paper & folders.
	trayY := bodyH
	bs.darkMetal.AddBox(-hw+0.06, trayY, -hd+0.08, hw-0.06, trayY+0.016, hd-0.08)
	bs.darkMetal.AddBox(-hw+0.06, trayY+0.016, -hd+0.08, -hw+0.078, trayY+0.065, hd-0.08)
	bs.darkMetal.AddBox(hw-0.078, trayY+0.016, -hd+0.08, hw-0.06, trayY+0.065, hd-0.08)
	bs.darkMetal.AddBox(-hw+0.06, trayY+0.016, -hd+0.08, hw-0.06, trayY+0.065, -hd+0.098)
	// Paper stack + colored folder inside lower tray.
	bs.plastic.AddBox(-hw+0.09, trayY+0.016, -hd+0.11, hw-0.09, trayY+0.044, hd-0.11)
	bs.accentBlue.AddBox(-hw+0.095, trayY+0.044, -hd+0.12, hw-0.095, trayY+0.054, hd-0.12)
	// Upper tier tray on aluminum risers.
	for _, rx := range []float64{-hw + 0.08, hw - 0.08} {
		for _, rz := range []float64{-hd + 0.12, hd - 0.14} {
			bs.aluminum.AddCylinderBetween([3]float64{rx, trayY + 0.06, rz}, [3]float64{rx, trayY + 0.11, rz}, 0.008, 0.008, 6)
		}
	}
	bs.darkMetal.AddBox(-hw+0.06, trayY+0.11, -hd+0.08, hw-0.06, trayY+0.125, hd-0.08)
	bs.plastic.AddBox(-hw+0.095, trayY+0.125, -hd+0.12, hw-0.095, trayY+0.14, hd-0.12)
}

// -----------------------------------------------------------------------------
// 5. water-cooler: dispenser stand, translucent blue water jug, hot/cold taps,
//    and side cup stack
// -----------------------------------------------------------------------------

func offcBuildWaterCooler(bs *offcBuilderSet, w, d, h float64, rng *offcRNG) {
	hw := w * 0.5
	hd := d * 0.5
	standH := h * 0.66

	// Dispenser cabinet body + dark base feet.
	bs.darkMetal.AddBox(-hw+0.02, 0, -hd+0.02, hw-0.02, 0.03, hd-0.02)
	bs.plastic.AddBox(-hw, 0.03, -hd, hw, standH, hd-0.05)
	// Front panel below and above the recessed tap alcove.
	bs.plastic.AddBox(-hw, 0.03, hd-0.05, hw, standH*0.58, hd)
	bs.plastic.AddBox(-hw, standH*0.86, hd-0.05, hw, standH, hd)
	// Recessed alcove backing + drip tray grate.
	bs.darkMetal.AddBox(-hw+0.04, standH*0.58, hd-0.06, hw-0.04, standH*0.61, hd+0.015)
	bs.aluminum.AddBox(-hw+0.05, standH*0.61, hd-0.05, hw-0.05, standH*0.618, hd+0.01)

	// Hot (amber/red) and cold (blue) push taps.
	tapY := standH * 0.81
	bs.ledAmber.AddBox(-0.075, tapY, hd-0.045, -0.035, tapY+0.045, hd+0.018)
	bs.accentBlue.AddBox(0.035, tapY, hd-0.045, 0.075, tapY+0.045, hd+0.018)
	// Power / chill status LEDs on top front bezel.
	bs.ledGreen.AddBox(-0.05, standH-0.05, hd, -0.03, standH-0.035, hd+0.008)
	bs.ledAmber.AddBox(0.03, standH-0.05, hd, 0.05, standH-0.035, hd+0.008)

	// Top collar ring.
	bs.plastic.AddCylinderBetween([3]float64{0, standH, 0}, [3]float64{0, standH + 0.045, 0}, 0.145, 0.135, 16)

	// Translucent blue 5-gallon water jug (neck + shoulder + cylindrical body + dome).
	jugR := min(hw, hd) * 0.72
	yNeck := standH + 0.04
	yShoulder := standH + 0.11
	yTop := h - 0.04
	bs.waterJug.AddCylinderBetween([3]float64{0, yNeck, 0}, [3]float64{0, yShoulder, 0}, 0.065, jugR, 16)
	bs.waterJug.AddCylinderBetween([3]float64{0, yShoulder, 0}, [3]float64{0, yTop, 0}, jugR, jugR, 16)
	bs.waterJug.AddCylinderBetween([3]float64{0, yTop, 0}, [3]float64{0, h, 0}, jugR, jugR*0.78, 16)

	// Side-mounted cup dispenser tube + stacked paper cups.
	cupX := hw + 0.048
	bs.aluminum.AddBox(hw, standH*0.55, -0.025, cupX, standH*0.60, 0.025)
	bs.glass.AddCylinderBetween([3]float64{cupX, standH * 0.44, 0}, [3]float64{cupX, standH * 0.88, 0}, 0.042, 0.042, 12)
	cupFill := standH * (0.64 + rng.RangeF(0.05, 0.18))
	bs.plastic.AddCylinderBetween([3]float64{cupX, standH * 0.45, 0}, [3]float64{cupX, cupFill, 0}, 0.034, 0.036, 12)
}

// -----------------------------------------------------------------------------
// 6. whiteboard: rolling aluminum-frame whiteboard with marker tray, colorful
//    diagram strips, and eraser
// -----------------------------------------------------------------------------

func offcBuildWhiteboard(bs *offcBuilderSet, w, d, h float64, rng *offcRNG) {
	hw := w * 0.5
	hd := d * 0.5

	// Dual inverted-T brushed aluminum base legs with 4 caster wheels.
	for _, side := range []float64{-1, 1} {
		lx := side * (hw - 0.06)
		bs.aluminum.AddBox(lx-0.025, 0.05, -hd, lx+0.025, 0.095, hd)
		bs.aluminum.AddBox(lx-0.025, 0.095, -0.025, lx+0.025, h-0.08, 0.025)
		for _, cz := range []float64{-hd + 0.04, hd - 0.04} {
			bs.darkMetal.AddCylinderBetween([3]float64{lx, 0.05, cz}, [3]float64{lx, 0.0, cz}, 0.025, 0.025, 8)
		}
	}
	// Lower horizontal stabilizer bar.
	bs.aluminum.AddBox(-hw+0.06, 0.24, -0.02, hw-0.06, 0.28, 0.02)

	// Main dry-erase board panel framed in brushed aluminum.
	boardY0 := h * 0.42
	boardY1 := h - 0.04
	bw := hw - 0.09
	bs.aluminum.AddBox(-bw-0.03, boardY0-0.03, -0.028, bw+0.03, boardY1+0.03, 0.028)
	bs.plastic.AddBox(-bw, boardY0, -0.018, bw, boardY1, 0.030)

	// Full-width marker tray on +Z face.
	bs.aluminum.AddBox(-bw*0.85, boardY0-0.04, 0.028, bw*0.85, boardY0-0.015, 0.11)
	bs.aluminum.AddBox(-bw*0.85, boardY0-0.015, 0.10, bw*0.85, boardY0+0.005, 0.11)

	// Felt eraser + 3 dry-erase markers resting on tray.
	bs.darkMetal.AddBox(-bw*0.62, boardY0-0.015, 0.042, -bw*0.44, boardY0+0.022, 0.088)
	bs.accentBlue.AddCylinderBetween([3]float64{-0.18, boardY0 - 0.004, 0.065}, [3]float64{-0.04, boardY0 - 0.004, 0.065}, 0.009, 0.009, 8)
	bs.ledGreen.AddCylinderBetween([3]float64{0.02, boardY0 - 0.004, 0.065}, [3]float64{0.16, boardY0 - 0.004, 0.065}, 0.009, 0.009, 8)
	bs.ledAmber.AddCylinderBetween([3]float64{0.22, boardY0 - 0.004, 0.065}, [3]float64{0.36, boardY0 - 0.004, 0.065}, 0.009, 0.009, 8)

	// Colorful diagram strips / flowchart boxes & sticky notes on board face.
	zFace := 0.030
	midY := 0.5 * (boardY0 + boardY1)
	shift := rng.Signed(0.06)
	// 3 flowchart boxes connected by horizontal bar.
	bs.accentBlue.AddBox(-0.58+shift, midY+0.06, zFace, -0.26+shift, midY+0.24, zFace+0.006)
	bs.ledGreen.AddBox(-0.14+shift, midY+0.06, zFace, 0.18+shift, midY+0.24, zFace+0.006)
	bs.ledAmber.AddBox(0.30+shift, midY+0.06, zFace, 0.60+shift, midY+0.24, zFace+0.006)
	bs.darkMetal.AddBox(-0.26+shift, midY+0.14, zFace, -0.14+shift, midY+0.16, zFace+0.005)
	bs.darkMetal.AddBox(0.18+shift, midY+0.14, zFace, 0.30+shift, midY+0.16, zFace+0.005)
	// Lower horizontal timeline bars.
	for row := range 3 {
		ry := boardY0 + 0.10 + float64(row)*0.11
		barLen := 0.45 + rng.RangeF(0.10, 0.55)
		bs.accentBlue.AddBox(-0.56, ry, zFace, -0.56+barLen, ry+0.028, zFace+0.005)
	}
}

// -----------------------------------------------------------------------------
// 7. server-cabinet: 19-inch glass-door rack with blinking status LEDs,
//    ventilation louvers, and patch shelves
// -----------------------------------------------------------------------------

func offcBuildServerCabinet(bs *offcBuilderSet, w, d, h float64, rng *offcRNG) {
	hw := w * 0.5
	hd := d * 0.5

	// 4 leveling feet.
	for _, sx := range []float64{-hw + 0.06, hw - 0.06} {
		for _, sz := range []float64{-hd + 0.06, hd - 0.06} {
			bs.darkMetal.AddCylinderBetween([3]float64{sx, 0, sz}, [3]float64{sx, 0.04, sz}, 0.028, 0.024, 8)
		}
	}

	// Main steel enclosure: bottom, top, back, and left/right side panels.
	y0 := 0.04
	bs.darkMetal.AddBox(-hw, y0, -hd, hw, y0+0.05, hd)
	bs.darkMetal.AddBox(-hw, h-0.06, -hd, hw, h, hd)
	bs.darkMetal.AddBox(-hw, y0+0.05, -hd, hw, h-0.06, -hd+0.04)
	bs.darkMetal.AddBox(-hw, y0+0.05, -hd+0.04, -hw+0.035, h-0.06, hd-0.05)
	bs.darkMetal.AddBox(hw-0.035, y0+0.05, -hd+0.04, hw, h-0.06, hd-0.05)

	// Side ventilation louver slats.
	for i := range 8 {
		ly := y0 + 0.30 + float64(i)*0.20
		bs.aluminum.AddBox(-hw-0.008, ly, -hd+0.20, -hw+0.004, ly+0.022, hd-0.20)
		bs.aluminum.AddBox(hw-0.004, ly, -hd+0.20, hw+0.008, ly+0.022, hd-0.20)
	}

	// Interior 19-inch vertical mounting rails.
	railX := hw - 0.08
	bs.aluminum.AddBox(-railX-0.02, y0+0.05, hd-0.16, -railX, h-0.06, hd-0.12)
	bs.aluminum.AddBox(railX, y0+0.05, hd-0.16, railX+0.02, h-0.06, hd-0.12)

	// Rackmount server blades, patch shelves, and blinking LED status arrays.
	unitCount := 10
	usableH := (h - 0.14) - (y0 + 0.08)
	unitStep := usableH / float64(unitCount)
	for u := range unitCount {
		uy0 := y0 + 0.08 + float64(u)*unitStep + 0.01
		uy1 := uy0 + unitStep - 0.028
		// Server blade chassis.
		bs.darkMetal.AddBox(-railX, uy0, -hd+0.10, railX, uy1, hd-0.13)
		// Front aluminum faceplate bezel / patch bar.
		bs.aluminum.AddBox(-railX+0.01, uy0+0.012, hd-0.13, railX-0.01, uy0+0.034, hd-0.115)
		// Deterministic status LEDs across each unit.
		for li := range 5 {
			lx := -railX + 0.06 + float64(li)*0.075
			ly := uy1 - 0.032
			rVal := rng.Intn(10)
			if rVal < 6 {
				bs.ledGreen.AddBox(lx, ly, hd-0.13, lx+0.016, ly+0.014, hd-0.112)
			} else if rVal < 9 {
				bs.ledAmber.AddBox(lx, ly, hd-0.13, lx+0.016, ly+0.014, hd-0.112)
			}
		}
	}

	// Front brushed-aluminum door frame + clear smoked glass window + door handle.
	bs.aluminum.AddBox(-hw, y0+0.05, hd-0.045, -hw+0.055, h-0.06, hd)
	bs.aluminum.AddBox(hw-0.055, y0+0.05, hd-0.045, hw, h-0.06, hd)
	bs.aluminum.AddBox(-hw+0.055, y0+0.05, hd-0.045, hw-0.055, y0+0.12, hd)
	bs.aluminum.AddBox(-hw+0.055, h-0.12, hd-0.045, hw-0.055, h-0.06, hd)
	bs.glass.AddBox(-hw+0.055, y0+0.12, hd-0.032, hw-0.055, h-0.12, hd-0.012)
	bs.aluminum.AddBox(hw-0.042, h*0.44, hd, hw-0.018, h*0.58, hd+0.032)
}

// -----------------------------------------------------------------------------
// 8. office-floor: complete curated modern office room vignette combining
//    cubicles, conference corner, whiteboard, water cooler, filing cabinets,
//    and server cabinet
// -----------------------------------------------------------------------------

func offcBuildOfficeFloor(bs *offcBuilderSet, w, d, h float64, rng *offcRNG) {
	hw := w * 0.5
	hd := d * 0.5
	floorH := 0.10
	wallT := 0.14

	// Raised office floor slab + carpet/laminate inset tiles.
	bs.darkMetal.AddBox(-hw, 0, -hd, hw, floorH, hd)
	bs.laminate.AddBox(-hw+0.04, floorH, -hd+0.04, hw-0.04, floorH+0.012, hd-0.04)

	// L-shaped architectural walls (back -Z and left -X) with baseboards & acoustic panels.
	bs.plastic.AddBox(-hw, floorH, -hd, hw, h, -hd+wallT)
	bs.plastic.AddBox(-hw, floorH, -hd+wallT, -hw+wallT, h, hd)
	bs.darkMetal.AddBox(-hw+wallT, floorH+0.012, -hd+wallT, hw, floorH+0.11, -hd+wallT+0.025)
	bs.darkMetal.AddBox(-hw+wallT, floorH+0.012, -hd+wallT, -hw+wallT+0.025, floorH+0.11, hd)

	// Acoustic wall panels along the upper back wall.
	for i := range 4 {
		px0 := -hw + 0.55 + float64(i)*1.38
		bs.fabric.AddBox(px0, h*0.52, -hd+wallT, px0+1.10, h*0.84, -hd+wallT+0.04)
	}
	// Overhead linear LED ceiling bar along back edge.
	bs.aluminum.AddBox(-hw+0.60, h-0.08, -hd+wallT+0.35, hw-0.60, h-0.02, -hd+wallT+0.47)
	bs.screen.AddBox(-hw+0.64, h-0.09, -hd+wallT+0.37, hw-0.64, h-0.075, -hd+wallT+0.45)

	fy := floorH + 0.012

	// 1. Cubicle pod in back-left corner.
	var cub offcBuilderSet
	offcBuildCubiclePod(&cub, 2.20, 2.00, 1.68, rng)
	offcAppendSet(bs, &cub, [3]float64{-hw + wallT + 1.18, fy, -hd + wallT + 1.08}, 0, 0, 0, 0.92)

	// 2. Standalone workstation in front-left zone.
	var ws offcBuilderSet
	offcBuildWorkstation(&ws, 1.60, 1.35, 1.32, rng)
	offcAppendSet(bs, &ws, [3]float64{-hw + wallT + 1.05, fy, hd - 1.02}, 0, math.Pi*0.5+rng.Signed(0.03), 0, 0.92)

	// 3. Conference table vignette in front-right zone.
	var conf offcBuilderSet
	offcBuildConferenceTable(&conf, 3.60, 2.40, 2.25, rng)
	offcAppendSet(bs, &conf, [3]float64{hw - 1.75, fy, hd - 1.45}, 0, rng.Signed(0.03), 0, 0.72)

	// 4. Rolling whiteboard angled near conference corner.
	var wb offcBuilderSet
	offcBuildWhiteboard(&wb, 1.85, 0.62, 1.92, rng)
	offcAppendSet(bs, &wb, [3]float64{0.35, fy, -hd + wallT + 0.62}, 0, -0.22+rng.Signed(0.05), 0, 0.88)

	// 5. Filing cabinet + water cooler + server cabinet along back-right wall.
	var fc offcBuilderSet
	offcBuildFilingCabinet(&fc, 0.56, 0.68, 1.48, rng)
	offcAppendSet(bs, &fc, [3]float64{hw - 1.85, fy, -hd + wallT + 0.42}, 0, 0, 0, 0.95)

	var wc offcBuilderSet
	offcBuildWaterCooler(&wc, 0.44, 0.46, 1.42, rng)
	offcAppendSet(bs, &wc, [3]float64{hw - 1.22, fy, -hd + wallT + 0.36}, 0, rng.Signed(0.08), 0, 0.96)

	var srv offcBuilderSet
	offcBuildServerCabinet(&srv, 0.80, 1.00, 2.15, rng)
	offcAppendSet(bs, &srv, [3]float64{hw - 0.52, fy, -hd + wallT + 0.58}, 0, 0, 0, 0.92)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder
// -----------------------------------------------------------------------------

// BuildOfficeSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// modern office GLB asset with style-appropriate lighting and hero framing.
func BuildOfficeSceneDoc(glbRelPath string, report OfficeReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.75)

	az := 0.46 // front-right hero angle
	el := 0.24 // slight downward elevation
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.75, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := offcLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := offcResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = offcResolveStyle(DefaultOfficeStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(100.0, dist*12.0))

	ambInt := pal.ambientInt
	iblInt := float32(0.45)
	expVal := pal.exposure
	keyInt := pal.keyInt
	fillInt := pal.fillInt

	modelID := "office_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    offcRoundF32(camX),
			Y:    offcRoundF32(camY),
			PosZ: offcRoundF32(camZ),
			RotX: offcRoundF32(camPitch),
			RotY: offcRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "office_ceiling_key",
			Name: "Office Overhead Key",
			X:    offcRoundF32(cx - dist*0.50),
			Y:    offcRoundF32(cy + dist*1.30),
			PosZ: offcRoundF32(cz + dist*0.55),
			RotX: -0.84,
			RotY: -0.52,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "office_fill_light",
			Name: "Office Practical Fill",
			X:    offcRoundF32(cx + spanX*0.65),
			Y:    offcRoundF32(max(1.4, spanY*0.85)),
			PosZ: offcRoundF32(cz + spanZ*0.65),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     offcRoundF32(max(7.0, radius*4.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Office " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Modern Office - " + report.Type,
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
			Tonemapping:      "aces",
			Exposure:         &expVal,
		},
		Layers: []sceneformat.LayerDoc{
			{
				Name:    "main",
				Objects: objects,
			},
		},
	}
}

// BuildOfficeSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated modern office asset.
func BuildOfficeSceneYAML(glbRelPath string, report OfficeReport) ([]byte, error) {
	doc := BuildOfficeSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate office scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode office scene: %w", err)
	}
	return raw, nil
}

func offcLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(offcClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func offcRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
