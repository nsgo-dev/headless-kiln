package sceneboids

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural stone quarry prop presets for BuildQuarry.
const (
	QuarryTypeDerrickCrane    = "derrick-crane"
	QuarryTypeStoneBlockStack = "stone-block-stack"
	QuarryTypeRailOreCart     = "rail-ore-cart"
	QuarryTypeRockCrusher     = "rock-crusher"
	QuarryTypeBlastingShed    = "blasting-shed"
	QuarryTypeQuarryLedge     = "quarry-ledge"
	QuarryTypeChiselBench     = "chisel-bench"
	QuarryTypeStoneQuarry     = "stone-quarry"
)

// Supported material and lighting styles for BuildQuarry.
const (
	QuarryStyleCarraraMarble = "carrara-marble"
	QuarryStyleGraniteGray   = "granite-gray"
	QuarryStyleSandstoneRed  = "sandstone-red"
	QuarryStyleBasaltDark    = "basalt-dark"
)

// Defaults for procedural stone quarry asset generation.
const (
	DefaultQuarryType  = QuarryTypeDerrickCrane
	DefaultQuarryStyle = QuarryStyleCarraraMarble
	DefaultQuarrySeed  = int64(1)
)

// QuarryTypes returns all 8 supported quarry prop presets in canonical order.
func QuarryTypes() []string {
	return []string{
		QuarryTypeDerrickCrane,
		QuarryTypeStoneBlockStack,
		QuarryTypeRailOreCart,
		QuarryTypeRockCrusher,
		QuarryTypeBlastingShed,
		QuarryTypeQuarryLedge,
		QuarryTypeChiselBench,
		QuarryTypeStoneQuarry,
	}
}

// QuarryStyles returns all 4 supported quarry styles in canonical order.
func QuarryStyles() []string {
	return []string{
		QuarryStyleCarraraMarble,
		QuarryStyleGraniteGray,
		QuarryStyleSandstoneRed,
		QuarryStyleBasaltDark,
	}
}

// QuarryOptions configures procedural stone quarry prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, clean UVs,
// outward unit normals, tangents, and multi-material PBR slots.
type QuarryOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// QuarryReport summarizes a generated procedural stone quarry prop asset.
type QuarryReport struct {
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

type qrryDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func qrryDefaultDims(preset string) (qrryDefaults, bool) {
	switch preset {
	case QuarryTypeDerrickCrane:
		return qrryDefaults{Width: 4.80, Depth: 4.60, Height: 6.20}, true
	case QuarryTypeStoneBlockStack:
		return qrryDefaults{Width: 2.80, Depth: 2.00, Height: 1.75}, true
	case QuarryTypeRailOreCart:
		return qrryDefaults{Width: 2.40, Depth: 1.30, Height: 1.35}, true
	case QuarryTypeRockCrusher:
		return qrryDefaults{Width: 3.20, Depth: 2.40, Height: 2.95}, true
	case QuarryTypeBlastingShed:
		return qrryDefaults{Width: 2.80, Depth: 2.40, Height: 2.60}, true
	case QuarryTypeQuarryLedge:
		return qrryDefaults{Width: 5.20, Depth: 3.40, Height: 3.80}, true
	case QuarryTypeChiselBench:
		return qrryDefaults{Width: 2.20, Depth: 1.15, Height: 1.45}, true
	case QuarryTypeStoneQuarry:
		return qrryDefaults{Width: 11.50, Depth: 9.50, Height: 6.40}, true
	default:
		return qrryDefaults{}, false
	}
}

type qrryStyleSpec struct {
	cutStoneRGB   [3]float32
	cutStoneRough float32
	cliffRockRGB  [3]float32
	cliffRough    float32
	timberRGB     [3]float32
	rustedRGB     [3]float32
	ironRGB       [3]float32
	railRGB       [3]float32
	warningRedRGB [3]float32
	gravelRGB     [3]float32
	ropeRGB       [3]float32
	beaconRGB     [3]float32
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

func qrryResolveStyle(name string) (string, qrryStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultQuarryStyle
	}
	switch s {
	case QuarryStyleCarraraMarble:
		return s, qrryStyleSpec{
			cutStoneRGB:   [3]float32{0.89, 0.88, 0.85},
			cutStoneRough: 0.62,
			cliffRockRGB:  [3]float32{0.73, 0.72, 0.69},
			cliffRough:    0.86,
			timberRGB:     [3]float32{0.46, 0.34, 0.23},
			rustedRGB:     [3]float32{0.48, 0.28, 0.18},
			ironRGB:       [3]float32{0.24, 0.25, 0.27},
			railRGB:       [3]float32{0.64, 0.66, 0.68},
			warningRedRGB: [3]float32{0.72, 0.18, 0.14},
			gravelRGB:     [3]float32{0.66, 0.64, 0.60},
			ropeRGB:       [3]float32{0.72, 0.62, 0.44},
			beaconRGB:     [3]float32{1.00, 0.64, 0.14},
			beaconGain:    4.4,
			skyZenith:     "#2b588c",
			skyHorizon:    "#9ab8d4",
			skyGround:     "#6b6862",
			fogColor:      "#a8b8c4",
			keyHex:        "#fff7e6",
			fillHex:       "#ffbe6b",
			ambientHex:    "#8ea4ba",
			keyIntensity:  2.75,
			fillIntensity: 1.05,
			ambientInt:    0.55,
			iblInt:        0.68,
			fogDensity:    0.0014,
		}, nil
	case QuarryStyleGraniteGray:
		return s, qrryStyleSpec{
			cutStoneRGB:   [3]float32{0.56, 0.58, 0.60},
			cutStoneRough: 0.74,
			cliffRockRGB:  [3]float32{0.40, 0.42, 0.45},
			cliffRough:    0.90,
			timberRGB:     [3]float32{0.38, 0.30, 0.22},
			rustedRGB:     [3]float32{0.44, 0.24, 0.15},
			ironRGB:       [3]float32{0.20, 0.22, 0.25},
			railRGB:       [3]float32{0.58, 0.61, 0.64},
			warningRedRGB: [3]float32{0.66, 0.16, 0.13},
			gravelRGB:     [3]float32{0.46, 0.47, 0.48},
			ropeRGB:       [3]float32{0.64, 0.56, 0.42},
			beaconRGB:     [3]float32{1.00, 0.58, 0.12},
			beaconGain:    4.8,
			skyZenith:     "#2c3846",
			skyHorizon:    "#6e7d8c",
			skyGround:     "#35393e",
			fogColor:      "#606d7a",
			keyHex:        "#e8f0f8",
			fillHex:       "#ff9e4a",
			ambientHex:    "#62707e",
			keyIntensity:  2.35,
			fillIntensity: 1.15,
			ambientInt:    0.48,
			iblInt:        0.58,
			fogDensity:    0.0022,
		}, nil
	case QuarryStyleSandstoneRed:
		return s, qrryStyleSpec{
			cutStoneRGB:   [3]float32{0.76, 0.45, 0.30},
			cutStoneRough: 0.78,
			cliffRockRGB:  [3]float32{0.58, 0.32, 0.21},
			cliffRough:    0.92,
			timberRGB:     [3]float32{0.50, 0.38, 0.26},
			rustedRGB:     [3]float32{0.54, 0.28, 0.16},
			ironRGB:       [3]float32{0.26, 0.23, 0.21},
			railRGB:       [3]float32{0.62, 0.58, 0.54},
			warningRedRGB: [3]float32{0.78, 0.20, 0.12},
			gravelRGB:     [3]float32{0.64, 0.42, 0.29},
			ropeRGB:       [3]float32{0.74, 0.62, 0.42},
			beaconRGB:     [3]float32{1.00, 0.70, 0.18},
			beaconGain:    4.2,
			skyZenith:     "#2e4f78",
			skyHorizon:    "#cfa47c",
			skyGround:     "#633f2a",
			fogColor:      "#b88d68",
			keyHex:        "#ffe8c2",
			fillHex:       "#ffab54",
			ambientHex:    "#9c7858",
			keyIntensity:  2.85,
			fillIntensity: 1.00,
			ambientInt:    0.50,
			iblInt:        0.62,
			fogDensity:    0.0018,
		}, nil
	case QuarryStyleBasaltDark:
		return s, qrryStyleSpec{
			cutStoneRGB:   [3]float32{0.24, 0.25, 0.27},
			cutStoneRough: 0.72,
			cliffRockRGB:  [3]float32{0.16, 0.17, 0.19},
			cliffRough:    0.88,
			timberRGB:     [3]float32{0.28, 0.22, 0.17},
			rustedRGB:     [3]float32{0.46, 0.22, 0.12},
			ironRGB:       [3]float32{0.15, 0.16, 0.18},
			railRGB:       [3]float32{0.52, 0.55, 0.58},
			warningRedRGB: [3]float32{0.70, 0.14, 0.11},
			gravelRGB:     [3]float32{0.22, 0.23, 0.25},
			ropeRGB:       [3]float32{0.56, 0.48, 0.36},
			beaconRGB:     [3]float32{1.00, 0.56, 0.10},
			beaconGain:    5.4,
			skyZenith:     "#101620",
			skyHorizon:    "#2c3846",
			skyGround:     "#121418",
			fogColor:      "#1e2630",
			keyHex:        "#c8d8ea",
			fillHex:       "#ff9238",
			ambientHex:    "#34404e",
			keyIntensity:  1.95,
			fillIntensity: 1.35,
			ambientInt:    0.36,
			iblInt:        0.48,
			fogDensity:    0.0028,
		}, nil
	default:
		return "", qrryStyleSpec{}, fmt.Errorf("scene: unsupported quarry style %q (want one of: %s)", name, strings.Join(QuarryStyles(), ", "))
	}
}

type qrryResolvedOpts struct {
	preset  string
	style   string
	palette qrryStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims qrryDefaults
	seed    int64
}

func qrryIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func qrryResolveOptions(opts QuarryOptions) (qrryResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultQuarryType
	}
	defs, ok := qrryDefaultDims(preset)
	if !ok {
		return qrryResolvedOpts{}, fmt.Errorf("scene: unsupported quarry type %q (want one of: %s)", opts.Type, strings.Join(QuarryTypes(), ", "))
	}

	styleName, pal, err := qrryResolveStyle(opts.Style)
	if err != nil {
		return qrryResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !qrryIsPosFinite(w) {
		return qrryResolvedOpts{}, fmt.Errorf("scene: quarry width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !qrryIsPosFinite(d) {
		return qrryResolvedOpts{}, fmt.Errorf("scene: quarry depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !qrryIsPosFinite(h) {
		return qrryResolvedOpts{}, fmt.Errorf("scene: quarry height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultQuarrySeed
	}

	return qrryResolvedOpts{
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

// qrryRNG is a deterministic xorshift64* PRNG for quarry prop generation.
type qrryRNG struct {
	state uint64
}

func qrryNewRNG(seed int64) *qrryRNG {
	s := uint64(seed) ^ 0x5152525953544f4e
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &qrryRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *qrryRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *qrryRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *qrryRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// qrryMeshBuilder accumulates geometry for one PBR material slot.
type qrryMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type qrryBuilderSet struct {
	cutStone   qrryMeshBuilder
	cliffRock  qrryMeshBuilder
	timber     qrryMeshBuilder
	rusted     qrryMeshBuilder
	iron       qrryMeshBuilder
	rail       qrryMeshBuilder
	warningRed qrryMeshBuilder
	gravel     qrryMeshBuilder
	rope       qrryMeshBuilder
	beacon     qrryMeshBuilder
}

func (bs *qrryBuilderSet) AllBuilders() []*qrryMeshBuilder {
	return []*qrryMeshBuilder{
		&bs.cutStone,
		&bs.cliffRock,
		&bs.timber,
		&bs.rusted,
		&bs.iron,
		&bs.rail,
		&bs.warningRed,
		&bs.gravel,
		&bs.rope,
		&bs.beacon,
	}
}

func qrryClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func qrryVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func qrryVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func qrryVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func qrryVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func qrryVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func qrryVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func qrryVecNorm(a [3]float64) [3]float64 {
	l := qrryVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func qrryToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func qrryRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func qrryPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *qrryMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := qrryVecSub(c, a)
	ac := qrryVecSub(d, a)
	cr := qrryVecCross(ab, ac)
	if qrryVecLen(cr) < 1e-12 {
		return
	}
	n := qrryVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := qrryToVec3(n)
	b.Pos = append(b.Pos, qrryToVec3(a), qrryToVec3(c), qrryToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		qrryPlanarUV(a, n, uvScale),
		qrryPlanarUV(c, n, uvScale),
		qrryPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *qrryMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := qrryVecSub(c, a)
	ad := qrryVecSub(e, a)
	cr := qrryVecCross(ab, ad)
	if qrryVecLen(cr) < 1e-12 {
		cr = qrryVecCross(qrryVecSub(d, c), qrryVecSub(e, c))
		if qrryVecLen(cr) < 1e-12 {
			return
		}
	}
	n := qrryVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := qrryToVec3(n)
	b.Pos = append(b.Pos, qrryToVec3(a), qrryToVec3(c), qrryToVec3(d), qrryToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		qrryPlanarUV(a, n, uvScale),
		qrryPlanarUV(c, n, uvScale),
		qrryPlanarUV(d, n, uvScale),
		qrryPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *qrryMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-6 || y1-y0 < 1e-6 || z1-z0 < 1e-6 {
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

func (b *qrryMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return qrryVecAdd(center, qrryRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
	}
	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	b.AddQuad(p001, p101, p111, p011, 1.0)
	b.AddQuad(p100, p000, p010, p110, 1.0)
	b.AddQuad(p101, p100, p110, p111, 1.0)
	b.AddQuad(p000, p001, p011, p010, 1.0)
	b.AddQuad(p011, p111, p110, p010, 1.0)
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

// addFrustumBox builds a tapered box (hopper/pedestal) between y0 and y1.
func (b *qrryMeshBuilder) AddFrustumBox(cx, y0, cz, bx0, bz0, y1, bx1, bz1 float64) {
	if y1 <= y0+1e-6 {
		return
	}
	hx0, hz0 := bx0*0.5, bz0*0.5
	hx1, hz1 := bx1*0.5, bz1*0.5

	p000 := [3]float64{cx - hx0, y0, cz - hz0}
	p100 := [3]float64{cx + hx0, y0, cz - hz0}
	p101 := [3]float64{cx + hx0, y0, cz + hz0}
	p001 := [3]float64{cx - hx0, y0, cz + hz0}

	p010 := [3]float64{cx - hx1, y1, cz - hz1}
	p110 := [3]float64{cx + hx1, y1, cz - hz1}
	p111 := [3]float64{cx + hx1, y1, cz + hz1}
	p011 := [3]float64{cx - hx1, y1, cz + hz1}

	b.AddQuad(p001, p101, p111, p011, 1.0)
	b.AddQuad(p100, p000, p010, p110, 1.0)
	b.AddQuad(p101, p100, p110, p111, 1.0)
	b.AddQuad(p000, p001, p011, p010, 1.0)
	b.AddQuad(p011, p111, p110, p010, 1.0)
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

func (b *qrryMeshBuilder) AddBeamBetween(a, c [3]float64, width, thickness float64) {
	dir := qrryVecSub(c, a)
	length := qrryVecLen(dir)
	if length < 1e-6 || width < 1e-6 || thickness < 1e-6 {
		return
	}
	axis := qrryVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(qrryVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := qrryVecNorm(qrryVecCross(ref, axis))
	vAxis := qrryVecNorm(qrryVecCross(axis, uAxis))

	hu, hv := width*0.5, thickness*0.5
	pt := func(base [3]float64, su, sv float64) [3]float64 {
		return qrryVecAdd(base, qrryVecAdd(qrryVecScale(uAxis, su*hu), qrryVecScale(vAxis, sv*hv)))
	}
	a00 := pt(a, -1, -1)
	a10 := pt(a, 1, -1)
	a11 := pt(a, 1, 1)
	a01 := pt(a, -1, 1)
	c00 := pt(c, -1, -1)
	c10 := pt(c, 1, -1)
	c11 := pt(c, 1, 1)
	c01 := pt(c, -1, 1)

	b.AddQuad(a00, a10, c10, c00, 1.0)
	b.AddQuad(a10, a11, c11, c10, 1.0)
	b.AddQuad(a11, a01, c01, c11, 1.0)
	b.AddQuad(a01, a00, c00, c01, 1.0)
	b.AddQuad(a00, a01, a11, a10, 1.0)
	b.AddQuad(c00, c10, c11, c01, 1.0)
}

func (b *qrryMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if height < 1e-6 || segs < 3 {
		return
	}
	y1 := y0 + height
	dr := rBot - rTop
	slopeLen := math.Sqrt(height*height + dr*dr)
	ny := 0.0
	nr := 1.0
	if slopeLen > 1e-9 {
		ny = dr / slopeLen
		nr = height / slopeLen
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}

		n0 := qrryVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := qrryVecNorm([3]float64{c1 * nr, ny, s1 * nr})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		v0 := float32(0)
		v1 := float32(height)

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, qrryToVec3(p00), qrryToVec3(p01), qrryToVec3(p11), qrryToVec3(p10))
			b.Nrm = append(b.Nrm, qrryToVec3(n0), qrryToVec3(n0), qrryToVec3(n1), qrryToVec3(n1))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u0, Y: v1},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u1, Y: v0},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		} else if rBot > 1e-6 {
			b.AddTri(p00, p01, p10, 1.0)
		} else if rTop > 1e-6 {
			b.AddTri(p00, p01, p11, 1.0)
		}

		if capTop && rTop > 1e-6 {
			centerTop := [3]float64{cx, y1, cz}
			b.AddTri(centerTop, p11, p01, 1.0)
		}
		if capBot && rBot > 1e-6 {
			centerBot := [3]float64{cx, y0, cz}
			b.AddTri(centerBot, p00, p10, 1.0)
		}
	}
}

func (b *qrryMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	dir := qrryVecSub(c, a)
	length := qrryVecLen(dir)
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := qrryVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(qrryVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := qrryVecNorm(qrryVecCross(ref, axis))
	vAxis := qrryVecNorm(qrryVecCross(axis, uAxis))

	dr := rBot - rTop
	slopeLen := math.Sqrt(length*length + dr*dr)
	na := 0.0
	nr := 1.0
	if slopeLen > 1e-9 {
		na = dr / slopeLen
		nr = length / slopeLen
	}

	ringPt := func(base [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return qrryVecAdd(base, qrryVecAdd(qrryVecScale(uAxis, r*ca), qrryVecScale(vAxis, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := qrryVecAdd(qrryVecScale(uAxis, ca*nr), qrryVecScale(vAxis, sa*nr))
		return qrryVecNorm(qrryVecAdd(radial, qrryVecScale(axis, na)))
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		p00 := ringPt(a, rBot, a0)
		p10 := ringPt(a, rBot, a1)
		p11 := ringPt(c, rTop, a1)
		p01 := ringPt(c, rTop, a0)

		if rBot > 1e-6 && rTop > 1e-6 {
			n0 := ringNrm(a0)
			n1 := ringNrm(a1)
			u0 := float32(float64(i) / float64(segs))
			u1 := float32(float64(i+1) / float64(segs))
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, qrryToVec3(p00), qrryToVec3(p10), qrryToVec3(p11), qrryToVec3(p01))
			b.Nrm = append(b.Nrm, qrryToVec3(n0), qrryToVec3(n1), qrryToVec3(n1), qrryToVec3(n0))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: 0},
				math3d.Vec2{X: u1, Y: 0},
				math3d.Vec2{X: u1, Y: float32(length)},
				math3d.Vec2{X: u0, Y: float32(length)},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		} else if rBot > 1e-6 {
			b.AddTri(p00, p10, c, 1.0)
		} else if rTop > 1e-6 {
			b.AddTri(a, p11, p01, 1.0)
		}

		if capTop && rTop > 1e-6 {
			b.AddTri(c, p01, p11, 1.0)
		}
		if capBot && rBot > 1e-6 {
			b.AddTri(a, p10, p00, 1.0)
		}
	}
}

func (b *qrryMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := qrryVecAdd(center, qrryRotEuler(lp, rx, ry, rz))
		n := qrryVecNorm(qrryRotEuler(ln, rx, ry, rz))
		return p, n
	}
	for i := range majorSegs {
		u0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		u1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		tu0 := float32(float64(i) / float64(majorSegs))
		tu1 := float32(float64(i+1) / float64(majorSegs))
		for j := range minorSegs {
			v0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			v1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			tv0 := float32(float64(j) / float64(minorSegs))
			tv1 := float32(float64(j+1) / float64(minorSegs))

			p00, n00 := ptAndNrm(u0, v0)
			p10, n10 := ptAndNrm(u1, v0)
			p11, n11 := ptAndNrm(u1, v1)
			p01, n01 := ptAndNrm(u0, v1)

			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, qrryToVec3(p00), qrryToVec3(p01), qrryToVec3(p11), qrryToVec3(p10))
			b.Nrm = append(b.Nrm, qrryToVec3(n00), qrryToVec3(n01), qrryToVec3(n11), qrryToVec3(n10))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: tu0, Y: tv0},
				math3d.Vec2{X: tu0, Y: tv1},
				math3d.Vec2{X: tu1, Y: tv1},
				math3d.Vec2{X: tu1, Y: tv0},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		}
	}
}

// addRockChunk builds an angular, faceted quarry boulder / split rock centered at center.
func (b *qrryMeshBuilder) AddRockChunk(center [3]float64, rx, ry, rz float64, rng *qrryRNG) {
	const stacks = 4
	const slices = 7
	// Perturb vertices deterministically per angular cell to create chiseled rock facets.
	var grid [stacks + 1][slices][3]float64
	for i := 0; i <= stacks; i++ {
		phi := math.Pi * float64(i) / float64(stacks)
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := range slices {
			th := 2.0 * math.Pi * float64(j) / float64(slices)
			jitter := 0.80 + 0.36*rng.Unit()
			if i == 0 || i == stacks {
				jitter = 0.90 + 0.14*rng.Unit()
			}
			grid[i][j] = [3]float64{
				center[0] + rx*jitter*sp*math.Cos(th),
				center[1] + ry*jitter*cp,
				center[2] + rz*jitter*sp*math.Sin(th),
			}
		}
	}
	// Collapse poles to single apex points so rock mesh stays watertight.
	topPole := [3]float64{center[0], center[1] + ry*rng.RangeF(0.84, 1.04), center[2]}
	botPole := [3]float64{center[0], center[1] - ry*rng.RangeF(0.84, 1.04), center[2]}
	for j := range slices {
		grid[0][j] = topPole
		grid[stacks][j] = botPole
	}
	for i := range stacks {
		for j := range slices {
			jn := (j + 1) % slices
			p00 := grid[i][j]
			p01 := grid[i][jn]
			p10 := grid[i+1][j]
			p11 := grid[i+1][jn]
			if i == 0 {
				b.AddTri(p00, p11, p10, 1.0)
			} else if i == stacks-1 {
				b.AddTri(p00, p01, p10, 1.0)
			} else {
				b.AddQuad(p00, p01, p11, p10, 1.0)
			}
		}
	}
}

func (b *qrryMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invSX := 1.0 / max(1e-9, sx)
	invSY := 1.0 / max(1e-9, sy)
	invSZ := 1.0 / max(1e-9, sz)
	for i := range b.Pos {
		p := b.Pos[i]
		b.Pos[i] = math3d.Vec3{
			X: float32(float64(p.X) * sx),
			Y: float32(float64(p.Y)*sy + dy),
			Z: float32(float64(p.Z) * sz),
		}
		n := b.Nrm[i]
		nn := qrryVecNorm([3]float64{
			float64(n.X) * invSX,
			float64(n.Y) * invSY,
			float64(n.Z) * invSZ,
		})
		b.Nrm[i] = qrryToVec3(nn)
	}
}

func qrrySetBoundsY(bs *qrryBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range bs.AllBuilders() {
		for _, p := range b.Pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
			if float64(p.Y) > maxY {
				maxY = float64(p.Y)
			}
		}
	}
	return minY, maxY
}

func qrryAppendBuilder(dst, src *qrryMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	base := uint32(len(dst.Pos))
	for i := range src.Pos {
		p := [3]float64{float64(src.Pos[i].X) * scale, float64(src.Pos[i].Y) * scale, float64(src.Pos[i].Z) * scale}
		rp := qrryVecAdd(offset, qrryRotEuler(p, rx, ry, rz))
		n := [3]float64{float64(src.Nrm[i].X), float64(src.Nrm[i].Y), float64(src.Nrm[i].Z)}
		rn := qrryVecNorm(qrryRotEuler(n, rx, ry, rz))
		dst.Pos = append(dst.Pos, qrryToVec3(rp))
		dst.Nrm = append(dst.Nrm, qrryToVec3(rn))
		dst.Uv = append(dst.Uv, src.Uv[i])
	}
	for _, ix := range src.Idx {
		dst.Idx = append(dst.Idx, base+ix)
	}
}

func qrryAppendSet(dst, src *qrryBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dAll := dst.AllBuilders()
	sAll := src.AllBuilders()
	for i := range dAll {
		qrryAppendBuilder(dAll[i], sAll[i], offset, rx, ry, rz, scale)
	}
}

// -----------------------------------------------------------------------------
// Reusable quarry sub-props (amber work beacon, cut stone block, pulley sheave)
// -----------------------------------------------------------------------------

// qrryAddWorkBeacon places a caged industrial amber warning beacon centered at
// (cx, y0, cz) with its mounting collar at y0.
func qrryAddWorkBeacon(bs *qrryBuilderSet, cx, y0, cz, scale float64) {
	r := 0.085 * scale
	h := 0.16 * scale
	// Iron mounting collar and base flange.
	bs.iron.AddCylinder(cx, y0, cz, r*1.15, r*1.02, 0.045*scale, 12, true, true)
	// Glowing amber glass dome.
	bs.beacon.AddCylinder(cx, y0+0.045*scale, cz, r*0.86, r*0.72, h*0.76, 14, true, true)
	bs.beacon.AddCylinder(cx, y0+0.045*scale+h*0.76, cz, r*0.72, r*0.24, h*0.24, 14, false, true)
	// Protective rusted wire cage ribs & top cap.
	capY := y0 + 0.045*scale + h + 0.015*scale
	bs.iron.AddCylinder(cx, capY, cz, r*0.92, r*0.76, 0.024*scale, 12, true, true)
	for i := range 4 {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		ox, oz := math.Cos(ang)*r*0.98, math.Sin(ang)*r*0.98
		bs.rusted.AddCylinderBetween(
			[3]float64{cx + ox, y0 + 0.03*scale, cz + oz},
			[3]float64{cx + ox*0.92, capY + 0.01*scale, cz + oz*0.92},
			0.008*scale, 0.008*scale, 6, true, true,
		)
	}
	bs.rusted.AddTorus([3]float64{cx, y0 + 0.045*scale + h*0.52, cz}, r*0.98, 0.007*scale, 14, 6, 0, 0, 0)
}

// qrryAddCutBlock places a quarried cut stone block with chamfered top lip and
// drill-hole/split-wedge flutes resting on y0.
func qrryAddCutBlock(bs *qrryBuilderSet, cx, y0, cz, bw, bh, bd, yaw float64, withStraps bool) {
	bs.cutStone.AddOrientedBox([3]float64{cx, y0 + bh*0.5, cz}, [3]float64{bw, bh, bd}, 0, yaw, 0)
	// Slight stepped dress-stone crown to break pure box silhouette.
	bs.cutStone.AddOrientedBox([3]float64{cx, y0 + bh + 0.012, cz}, [3]float64{bw * 0.94, 0.024, bd * 0.94}, 0, yaw, 0)
	// Vertical plug-and-feather drill flutes along the front & back faces.
	fluteCount := max(2, int(bw/0.34))
	for i := range fluteCount {
		t := (float64(i)+0.5)/float64(fluteCount) - 0.5
		lx := t * bw * 0.82
		for _, side := range []float64{-1, 1} {
			lp := qrryRotEuler([3]float64{lx, bh * 0.52, side * (bd*0.5 + 0.004)}, 0, yaw, 0)
			bs.cliffRock.AddOrientedBox(
				[3]float64{cx + lp[0], y0 + lp[1], cz + lp[2]},
				[3]float64{0.022, bh * 0.78, 0.010},
				0, yaw, 0,
			)
		}
	}
	if withStraps {
		for _, sx := range []float64{-bw * 0.28, bw * 0.28} {
			lp := qrryRotEuler([3]float64{sx, bh * 0.5, 0}, 0, yaw, 0)
			bs.rusted.AddOrientedBox(
				[3]float64{cx + lp[0], y0 + lp[1], cz + lp[2]},
				[3]float64{0.042, bh + 0.048, bd + 0.030},
				0, yaw, 0,
			)
		}
	}
}

// qrryAddPulleySheave builds a grooved iron pulley wheel with rusted steel cheek plates.
func qrryAddPulleySheave(bs *qrryBuilderSet, center [3]float64, radius float64, ry float64) {
	halfW := radius * 0.22
	a := qrryVecAdd(center, qrryRotEuler([3]float64{-halfW, 0, 0}, 0, ry, 0))
	c := qrryVecAdd(center, qrryRotEuler([3]float64{halfW, 0, 0}, 0, ry, 0))
	bs.iron.AddCylinderBetween(a, c, radius, radius, 16, true, true)
	bs.rusted.AddTorus(center, radius*0.92, radius*0.14, 16, 6, 0, ry, math.Pi*0.5)
	// Axle pin.
	aPin := qrryVecAdd(center, qrryRotEuler([3]float64{-halfW * 1.6, 0, 0}, 0, ry, 0))
	cPin := qrryVecAdd(center, qrryRotEuler([3]float64{halfW * 1.6, 0, 0}, 0, ry, 0))
	bs.rail.AddCylinderBetween(aPin, cPin, radius*0.24, radius*0.24, 10, true, true)
}

// qrryAddIronWheel builds a flanged cast-iron rail wheel with axle stub oriented along local Z.
func qrryAddIronWheel(bs *qrryBuilderSet, cx, cy, cz, radius, width float64) {
	// Outer wheel rim.
	bs.iron.AddCylinderBetween(
		[3]float64{cx, cy, cz - width*0.5},
		[3]float64{cx, cy, cz + width*0.5},
		radius, radius, 16, true, true,
	)
	// Inner rail flange (slightly wider radius on the inner face).
	bs.rusted.AddCylinderBetween(
		[3]float64{cx, cy, cz - width*0.58},
		[3]float64{cx, cy, cz - width*0.38},
		radius*1.16, radius*1.16, 16, true, true,
	)
	// Hub cap.
	bs.rail.AddCylinderBetween(
		[3]float64{cx, cy, cz - width*0.65},
		[3]float64{cx, cy, cz + width*0.72},
		radius*0.32, radius*0.32, 10, true, true,
	)
}

// -----------------------------------------------------------------------------
// BuildQuarry entry point
// -----------------------------------------------------------------------------

// BuildQuarry generates a deterministic procedural stone quarry prop asset
// aligned flush to y = 0 with clean UVs, outward unit normals, tangents, and
// multi-material PBR slots.
func BuildQuarry(opts QuarryOptions) (*scenemodel.Built, QuarryReport, error) {
	norm, err := qrryResolveOptions(opts)
	if err != nil {
		return nil, QuarryReport{}, err
	}

	rng := qrryNewRNG(norm.seed)
	var bs qrryBuilderSet

	switch norm.preset {
	case QuarryTypeDerrickCrane:
		qrryBuildDerrickCrane(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case QuarryTypeStoneBlockStack:
		qrryBuildStoneBlockStack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case QuarryTypeRailOreCart:
		qrryBuildRailOreCart(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case QuarryTypeRockCrusher:
		qrryBuildRockCrusher(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case QuarryTypeBlastingShed:
		qrryBuildBlastingShed(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case QuarryTypeQuarryLedge:
		qrryBuildQuarryLedge(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case QuarryTypeChiselBench:
		qrryBuildChiselBench(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case QuarryTypeStoneQuarry:
		qrryBuildStoneQuarry(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := qrrySetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type qrrySlot struct {
		name      string
		builder   *qrryMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []qrrySlot{
		{
			name:      "cut_stone",
			builder:   &bs.cutStone,
			color:     math3d.Vec4{X: pal.cutStoneRGB[0], Y: pal.cutStoneRGB[1], Z: pal.cutStoneRGB[2], W: 1.0},
			roughness: pal.cutStoneRough,
			metallic:  0.02,
		},
		{
			name:      "cliff_rock",
			builder:   &bs.cliffRock,
			color:     math3d.Vec4{X: pal.cliffRockRGB[0], Y: pal.cliffRockRGB[1], Z: pal.cliffRockRGB[2], W: 1.0},
			roughness: pal.cliffRough,
			metallic:  0.02,
		},
		{
			name:      "weathered_timber",
			builder:   &bs.timber,
			color:     math3d.Vec4{X: pal.timberRGB[0], Y: pal.timberRGB[1], Z: pal.timberRGB[2], W: 1.0},
			roughness: 0.82,
			metallic:  0.00,
		},
		{
			name:      "rusted_steel",
			builder:   &bs.rusted,
			color:     math3d.Vec4{X: pal.rustedRGB[0], Y: pal.rustedRGB[1], Z: pal.rustedRGB[2], W: 1.0},
			roughness: 0.58,
			metallic:  0.76,
		},
		{
			name:      "riveted_iron",
			builder:   &bs.iron,
			color:     math3d.Vec4{X: pal.ironRGB[0], Y: pal.ironRGB[1], Z: pal.ironRGB[2], W: 1.0},
			roughness: 0.46,
			metallic:  0.86,
		},
		{
			name:      "steel_rail",
			builder:   &bs.rail,
			color:     math3d.Vec4{X: pal.railRGB[0], Y: pal.railRGB[1], Z: pal.railRGB[2], W: 1.0},
			roughness: 0.30,
			metallic:  0.94,
		},
		{
			name:      "warning_red",
			builder:   &bs.warningRed,
			color:     math3d.Vec4{X: pal.warningRedRGB[0], Y: pal.warningRedRGB[1], Z: pal.warningRedRGB[2], W: 1.0},
			roughness: 0.62,
			metallic:  0.05,
		},
		{
			name:      "gravel_bed",
			builder:   &bs.gravel,
			color:     math3d.Vec4{X: pal.gravelRGB[0], Y: pal.gravelRGB[1], Z: pal.gravelRGB[2], W: 1.0},
			roughness: 0.92,
			metallic:  0.00,
		},
		{
			name:      "rope_hemp",
			builder:   &bs.rope,
			color:     math3d.Vec4{X: pal.ropeRGB[0], Y: pal.ropeRGB[1], Z: pal.ropeRGB[2], W: 1.0},
			roughness: 0.88,
			metallic:  0.00,
		},
		{
			name:      "amber_beacon",
			builder:   &bs.beacon,
			color:     math3d.Vec4{X: pal.beaconRGB[0], Y: pal.beaconRGB[1], Z: pal.beaconRGB[2], W: 1.0},
			roughness: 0.16,
			metallic:  0.02,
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
			Indices:   sl.builder.Idx,
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, QuarryReport{}, fmt.Errorf("scene: quarry %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, QuarryReport{}, fmt.Errorf("scene: quarry %q produced no geometry", norm.preset)
	}

	nodeName := "quarry_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, QuarryReport{}, err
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

	report := QuarryReport{
		Type:        norm.preset,
		Style:       norm.style,
		Width:       norm.width,
		Depth:       norm.depth,
		Height:      norm.height,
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
// 1. derrick-crane: Heavy timber stiff-leg quarry derrick crane with hoisted block
// -----------------------------------------------------------------------------

func qrryBuildDerrickCrane(bs *qrryBuilderSet, w, d, h float64, rng *qrryRNG) {
	mastX, mastZ := -w*0.16, -d*0.10
	mastBaseY := 0.42
	mastTopY := h * 0.94

	// Central stone pedestal & iron turntable pivot shoe.
	bs.gravel.AddBox(mastX-0.78, 0, mastZ-0.78, mastX+0.78, 0.08, mastZ+0.78)
	bs.cutStone.AddFrustumBox(mastX, 0.08, mastZ, 1.32, 1.32, mastBaseY, 1.06, 1.06)
	bs.iron.AddCylinder(mastX, mastBaseY, mastZ, 0.42, 0.36, 0.16, 16, true, true)
	bs.rusted.AddTorus([3]float64{mastX, mastBaseY + 0.08, mastZ}, 0.40, 0.04, 18, 6, 0, 0, 0)

	// Main vertical heavy timber mast with iron reinforcing collars.
	bs.timber.AddBox(mastX-0.18, mastBaseY+0.12, mastZ-0.18, mastX+0.18, mastTopY, mastZ+0.18)
	for _, frac := range []float64{0.18, 0.44, 0.70, 0.92} {
		cy := mastBaseY + (mastTopY-mastBaseY)*frac
		bs.iron.AddBox(mastX-0.21, cy-0.06, mastZ-0.21, mastX+0.21, cy+0.06, mastZ+0.21)
	}
	// Masthead iron cap & gooseneck pin.
	bs.iron.AddBox(mastX-0.24, mastTopY, mastZ-0.24, mastX+0.24, mastTopY+0.18, mastZ+0.24)
	bs.rusted.AddCylinder(mastX, mastTopY+0.18, mastZ, 0.07, 0.07, 0.22, 12, true, true)
	qrryAddWorkBeacon(bs, mastX, mastTopY+0.40, mastZ, 1.15)

	// Two heavy timber ground sills & diagonal stiff-legs anchored to stone ballast piers.
	legAnchors := [2][2]float64{
		{mastX - w*0.30, mastZ - d*0.34},
		{mastX - w*0.32, mastZ + d*0.38},
	}
	for _, anc := range legAnchors {
		ax, az := anc[0], anc[1]
		// Stone ballast counterweight pier.
		bs.gravel.AddBox(ax-0.55, 0, az-0.55, ax+0.55, 0.07, az+0.55)
		bs.cutStone.AddBox(ax-0.46, 0.07, az-0.46, ax+0.46, 0.62, az+0.46)
		bs.cutStone.AddBox(ax-0.38, 0.62, az-0.38, ax+0.38, 0.94, az+0.38)
		bs.iron.AddBox(ax-0.20, 0.94, az-0.20, ax+0.20, 1.06, az+0.20)
		// Ground sill beam connecting mast pedestal to anchor pier.
		bs.timber.AddBeamBetween([3]float64{mastX, 0.22, mastZ}, [3]float64{ax, 0.22, az}, 0.22, 0.24)
		// Diagonal stiff-leg timber strut from anchor pier up to masthead.
		bs.timber.AddBeamBetween([3]float64{ax, 0.98, az}, [3]float64{mastX, mastTopY - 0.14, mastZ}, 0.20, 0.20)
		// Iron tie-rod brace midway along stiff-leg.
		midLeg := [3]float64{(ax + mastX) * 0.5, (0.98 + mastTopY - 0.14) * 0.5, (az + mastZ) * 0.5}
		midSill := [3]float64{(ax + mastX) * 0.5, 0.28, (az + mastZ) * 0.5}
		bs.rusted.AddCylinderBetween(midLeg, midSill, 0.025, 0.025, 8, true, true)
	}

	// Angled lifting boom pivoting from lower mast toward +X/+Z.
	boomYaw := rng.RangeF(-0.22, 0.22)
	boomPivot := [3]float64{mastX + 0.22, mastBaseY + 0.55, mastZ}
	boomLen := w * 0.66
	boomElev := 0.56 + rng.RangeF(-0.06, 0.06)
	boomTip := [3]float64{
		boomPivot[0] + math.Cos(boomElev)*math.Cos(boomYaw)*boomLen,
		boomPivot[1] + math.Sin(boomElev)*boomLen,
		boomPivot[2] + math.Cos(boomElev)*math.Sin(boomYaw)*boomLen,
	}
	bs.timber.AddBeamBetween(boomPivot, boomTip, 0.22, 0.24)
	// Iron boom collars & pivot bracket.
	bs.iron.AddBox(mastX+0.10, mastBaseY+0.38, mastZ-0.24, mastX+0.34, mastBaseY+0.72, mastZ+0.24)
	for _, frac := range []float64{0.32, 0.66, 0.96} {
		pt := qrryVecAdd(boomPivot, qrryVecScale(qrryVecSub(boomTip, boomPivot), frac))
		bs.iron.AddOrientedBox(pt, [3]float64{0.28, 0.28, 0.28}, 0, boomYaw, boomElev)
	}

	// Pulley sheaves at masthead and boom tip, plus tensioned steel cables.
	mastSheave := [3]float64{mastX + 0.26, mastTopY - 0.12, mastZ}
	boomSheave := qrryVecAdd(boomTip, [3]float64{0, -0.22, 0})
	qrryAddPulleySheave(bs, mastSheave, 0.18, boomYaw+math.Pi*0.5)
	qrryAddPulleySheave(bs, boomSheave, 0.20, boomYaw+math.Pi*0.5)

	// Twin topping-lift cables between masthead and boom tip.
	for _, dz := range []float64{-0.06, 0.06} {
		a := [3]float64{mastSheave[0], mastSheave[1] + 0.08, mastSheave[2] + dz}
		c := [3]float64{boomTip[0], boomTip[1] + 0.10, boomTip[2] + dz}
		bs.rusted.AddCylinderBetween(a, c, 0.014, 0.014, 8, true, true)
	}

	// Winch drum assembly & crank wheel at mast base.
	wx, wz := mastX+0.54, mastZ-0.46
	bs.timber.AddBox(wx-0.42, 0.08, wz-0.36, wx+0.42, 0.28, wz+0.36)
	bs.iron.AddBox(wx-0.36, 0.28, wz-0.30, wx-0.24, 0.92, wz+0.30)
	bs.iron.AddBox(wx+0.24, 0.28, wz-0.30, wx+0.36, 0.92, wz+0.30)
	// Cable drum coiled with steel wire.
	bs.rusted.AddCylinderBetween([3]float64{wx - 0.24, 0.64, wz}, [3]float64{wx + 0.24, 0.64, wz}, 0.20, 0.20, 14, true, true)
	// Large hand-crank flywheel & gear rim.
	bs.iron.AddTorus([3]float64{wx + 0.42, 0.64, wz}, 0.30, 0.032, 18, 6, 0, 0, math.Pi*0.5)
	for i := range 6 {
		ang := float64(i) * math.Pi / 3.0
		bs.iron.AddCylinderBetween(
			[3]float64{wx + 0.42, 0.64, wz},
			[3]float64{wx + 0.42, 0.64 + math.Sin(ang)*0.29, wz + math.Cos(ang)*0.29},
			0.018, 0.018, 6, true, true,
		)
	}
	// Hoist line from winch drum up to masthead sheave.
	bs.rusted.AddCylinderBetween([3]float64{wx, 0.80, wz}, mastSheave, 0.013, 0.013, 8, true, true)
	bs.rusted.AddCylinderBetween(mastSheave, boomSheave, 0.013, 0.013, 8, true, true)

	// Suspended heavy iron hook block & strapped cut stone block hovering above ground.
	hookY := 2.05 + rng.RangeF(-0.18, 0.22)
	hookPos := [3]float64{boomSheave[0], hookY, boomSheave[2]}
	bs.rusted.AddCylinderBetween(boomSheave, [3]float64{hookPos[0], hookY + 0.24, hookPos[2]}, 0.014, 0.014, 8, true, true)
	bs.iron.AddBox(hookPos[0]-0.13, hookY, hookPos[2]-0.09, hookPos[0]+0.13, hookY+0.26, hookPos[2]+0.09)
	bs.warningRed.AddBox(hookPos[0]-0.14, hookY+0.07, hookPos[2]-0.095, hookPos[0]+0.14, hookY+0.19, hookPos[2]+0.095)
	// Hook shackle & sling cables down to suspended quarried stone block.
	blockW, blockH, blockD := 1.15, 0.72, 0.82
	blockY := hookY - 0.56 - blockH
	qrryAddCutBlock(bs, hookPos[0], blockY, hookPos[2], blockW, blockH, blockD, boomYaw, true)
	for _, sx := range []float64{-blockW * 0.34, blockW * 0.34} {
		for _, sz := range []float64{-blockD * 0.34, blockD * 0.34} {
			lp := qrryRotEuler([3]float64{sx, 0, sz}, 0, boomYaw, 0)
			bs.rope.AddCylinderBetween(
				[3]float64{hookPos[0], hookY - 0.04, hookPos[2]},
				[3]float64{hookPos[0] + lp[0], blockY + blockH, hookPos[2] + lp[2]},
				0.014, 0.014, 6, true, true,
			)
		}
	}
}

// -----------------------------------------------------------------------------
// 2. stone-block-stack: Stacked cut stone ashlar blocks on timber dunnage skids
// -----------------------------------------------------------------------------

func qrryBuildStoneBlockStack(bs *qrryBuilderSet, w, d, h float64, rng *qrryRNG) {
	// Gravel staging pad.
	bs.gravel.AddBox(-w*0.50, 0, -d*0.50, w*0.50, 0.06, d*0.50)

	// 4 heavy weathered timber sleeper skids on the pad.
	skidY := 0.06
	skidH := 0.14
	for _, sx := range []float64{-w * 0.36, -w * 0.12, w * 0.12, w * 0.36} {
		bs.timber.AddBox(sx-0.08, skidY, -d*0.42, sx+0.08, skidY+skidH, d*0.42)
	}

	// Tier 1: Three large freshly quarried cut stone blocks resting on the skids.
	tier1Y := skidY + skidH
	blockH1 := h * 0.31
	for i := range 3 {
		bx := -w*0.30 + float64(i)*w*0.30 + rng.RangeF(-0.02, 0.02)
		bz := rng.RangeF(-0.05, 0.05)
		bw := w*0.27 + rng.RangeF(-0.02, 0.02)
		bd := d*0.64 + rng.RangeF(-0.04, 0.04)
		qrryAddCutBlock(bs, bx, tier1Y, bz, bw, blockH1, bd, rng.RangeF(-0.04, 0.04), i == 1)
	}

	// Timber dunnage cribbing spacers between tier 1 and tier 2.
	crib1Y := tier1Y + blockH1 + 0.02
	cribH := 0.08
	for _, sz := range []float64{-d * 0.18, d * 0.18} {
		bs.timber.AddBox(-w*0.34, crib1Y, sz-0.05, w*0.34, crib1Y+cribH, sz+0.05)
	}

	// Tier 2: Two long ashlar lintel blocks.
	tier2Y := crib1Y + cribH
	blockH2 := h * 0.27
	for _, bx := range []float64{-w * 0.19, w * 0.19} {
		qrryAddCutBlock(bs, bx+rng.RangeF(-0.02, 0.02), tier2Y, rng.RangeF(-0.04, 0.04),
			w*0.34, blockH2, d*0.56, rng.RangeF(-0.05, 0.05), true)
	}

	// Timber cribbing spacers for tier 3.
	crib2Y := tier2Y + blockH2 + 0.02
	for _, sx := range []float64{-w * 0.14, w * 0.14} {
		bs.timber.AddBox(sx-0.045, crib2Y, -d*0.24, sx+0.045, crib2Y+0.07, d*0.24)
	}

	// Tier 3: Top keystone block with iron lewis lifting pin & chain eye.
	tier3Y := crib2Y + 0.07
	blockH3 := h * 0.24
	topYaw := rng.RangeF(-0.08, 0.08)
	qrryAddCutBlock(bs, 0, tier3Y, 0, w*0.42, blockH3, d*0.46, topYaw, true)
	// Iron lifting eye bolted into top block.
	bs.iron.AddBox(-0.10, tier3Y+blockH3+0.01, -0.10, 0.10, tier3Y+blockH3+0.06, 0.10)
	bs.rusted.AddTorus([3]float64{0, tier3Y + blockH3 + 0.14, 0}, 0.08, 0.022, 14, 6, math.Pi*0.5, topYaw, 0)

	// Loose quarry offcut wedges & boulders scattered around base corners.
	for i := range 6 {
		ang := float64(i)*math.Pi/3.0 + rng.RangeF(-0.2, 0.2)
		rx := math.Cos(ang) * w * 0.44
		rz := math.Sin(ang) * d * 0.42
		bs.cliffRock.AddRockChunk([3]float64{rx, 0.14, rz}, rng.RangeF(0.10, 0.18), rng.RangeF(0.08, 0.14), rng.RangeF(0.10, 0.16), rng)
	}

	// Corner timber marker post with warning-red band and glowing amber beacon.
	px, pz := w*0.43, d*0.38
	bs.timber.AddBox(px-0.05, 0.06, pz-0.05, px+0.05, 1.12, pz+0.05)
	bs.warningRed.AddBox(px-0.055, 0.84, pz-0.055, px+0.055, 1.04, pz+0.055)
	qrryAddWorkBeacon(bs, px, 1.12, pz, 0.85)
}

// -----------------------------------------------------------------------------
// 3. rail-ore-cart: Narrow-gauge quarry ore & cut-block cart on steel rails
// -----------------------------------------------------------------------------

func qrryBuildRailOreCart(bs *qrryBuilderSet, w, d, h float64, rng *qrryRNG) {
	// Gravel ballast bed.
	bs.gravel.AddFrustumBox(0, 0, 0, w*1.04, d*0.94, 0.09, w*0.98, d*0.78)

	// Timber railroad ties along X.
	tieY := 0.09
	tieH := 0.08
	tieCount := 7
	for i := range tieCount {
		tx := -w*0.44 + float64(i)*(w*0.88/float64(tieCount-1))
		bs.timber.AddBox(tx-0.075, tieY, -d*0.38, tx+0.075, tieY+tieH, d*0.38)
		// Iron rail tie plates.
		for _, rz := range []float64{-d * 0.25, d * 0.25} {
			bs.iron.AddBox(tx-0.06, tieY+tieH, rz-0.06, tx+0.06, tieY+tieH+0.015, rz+0.06)
		}
	}

	// Twin narrow-gauge steel I-rails along X.
	railBaseY := tieY + tieH + 0.015
	railH := 0.085
	for _, rz := range []float64{-d * 0.25, d * 0.25} {
		// Lower flange, web, and polished top rail head.
		bs.rusted.AddBox(-w*0.49, railBaseY, rz-0.042, w*0.49, railBaseY+0.018, rz+0.042)
		bs.iron.AddBox(-w*0.49, railBaseY+0.018, rz-0.014, w*0.49, railBaseY+railH-0.022, rz+0.014)
		bs.rail.AddBox(-w*0.49, railBaseY+railH-0.022, rz-0.026, w*0.49, railBaseY+railH, rz+0.026)
	}

	railTopY := railBaseY + railH
	wheelR := 0.19
	axleY := railTopY + wheelR
	axleXs := [2]float64{-w * 0.24, w * 0.24}

	// 4 flanged cast-iron wheels, axles, and journal bearing blocks.
	for _, ax := range axleXs {
		bs.iron.AddCylinderBetween([3]float64{ax, axleY, -d * 0.30}, [3]float64{ax, axleY, d * 0.30}, 0.036, 0.036, 10, true, true)
		qrryAddIronWheel(bs, ax, axleY, -d*0.25, wheelR, 0.065)
		qrryAddIronWheel(bs, ax, axleY, d*0.25, wheelR, 0.065)
		for _, jz := range []float64{-d * 0.31, d * 0.31} {
			bs.iron.AddBox(ax-0.06, axleY-0.05, jz-0.04, ax+0.06, axleY+0.12, jz+0.04)
		}
	}

	// Heavy timber & iron chassis frame resting on journal boxes.
	deckY := axleY + 0.12
	cartW := w * 0.72
	cartD := d * 0.68
	bs.timber.AddBox(-cartW*0.5, deckY, -cartD*0.5, cartW*0.5, deckY+0.11, cartD*0.5)
	// Front & rear iron bumper beams with coupling shackles.
	for _, sx := range []float64{-cartW*0.5 - 0.06, cartW*0.5 + 0.06} {
		bs.iron.AddBox(sx-0.04, deckY-0.02, -cartD*0.46, sx+0.04, deckY+0.12, cartD*0.46)
		bs.rusted.AddTorus([3]float64{sx + math.Copysign(0.08, sx), deckY + 0.05, 0}, 0.06, 0.018, 12, 6, 0, 0, 0)
	}

	// Flared riveted-iron tipping ore hopper body mounted on trunnion rockers.
	hopBotY := deckY + 0.15
	hopTopY := h * 0.84
	for _, sx := range []float64{-cartW * 0.34, cartW * 0.34} {
		bs.iron.AddBox(sx-0.06, deckY+0.11, -cartD*0.36, sx+0.06, hopBotY+0.06, cartD*0.36)
	}
	// Outer hopper walls (4 sloped plates) + heavy top rim lip.
	hw0, hd0 := cartW*0.42, cartD*0.34
	hw1, hd1 := cartW*0.50, cartD*0.48
	bs.iron.AddFrustumBox(0, hopBotY, 0, hw0*2, hd0*2, hopTopY-0.04, hw1*2, hd1*2)
	// Top reinforcement rim & warning-red side stripe.
	bs.rusted.AddBox(-hw1-0.03, hopTopY-0.05, -hd1-0.03, hw1+0.03, hopTopY, hd1+0.03)
	bs.warningRed.AddBox(-hw1*0.92, (hopBotY+hopTopY)*0.48, -hd1*0.96, hw1*0.92, (hopBotY+hopTopY)*0.56, hd1*0.96)

	// Side vertical rivet stiffener ribs.
	for _, rx := range []float64{-hw1 * 0.65, 0, hw1 * 0.65} {
		bs.rusted.AddBeamBetween([3]float64{rx, hopBotY, hd0}, [3]float64{rx, hopTopY, hd1}, 0.05, 0.04)
		bs.rusted.AddBeamBetween([3]float64{rx, hopBotY, -hd0}, [3]float64{rx, hopTopY, -hd1}, 0.05, 0.04)
	}

	// Load of quarried cut blocks & jagged split stone boulders heaped in the cart.
	qrryAddCutBlock(bs, -cartW*0.16, hopTopY-0.14, 0, cartW*0.32, 0.28, cartD*0.54, rng.RangeF(-0.14, 0.14), false)
	for range 7 {
		rx := rng.RangeF(-hw1*0.65, hw1*0.72)
		rz := rng.RangeF(-hd1*0.58, hd1*0.58)
		ry := hopTopY + rng.RangeF(0.02, 0.16)
		bs.cliffRock.AddRockChunk([3]float64{rx, ry, rz}, rng.RangeF(0.11, 0.20), rng.RangeF(0.09, 0.16), rng.RangeF(0.10, 0.18), rng)
	}

	// Rear hand-brake & tipping latch lever.
	bs.rusted.AddBeamBetween(
		[3]float64{-cartW * 0.48, deckY + 0.08, -cartD * 0.34},
		[3]float64{-cartW * 0.56, hopTopY + 0.18, -cartD * 0.34},
		0.032, 0.032,
	)
	bs.timber.AddCylinderBetween(
		[3]float64{-cartW * 0.56, hopTopY + 0.18, -cartD * 0.34},
		[3]float64{-cartW * 0.58, hopTopY + 0.28, -cartD * 0.34},
		0.022, 0.022, 8, true, true,
	)

	// Front-mounted glowing amber headlamp / warning beacon on iron bracket.
	bs.iron.AddBox(cartW*0.48, deckY+0.08, -0.05, cartW*0.58, hopBotY+0.26, 0.05)
	qrryAddWorkBeacon(bs, cartW*0.54, hopBotY+0.26, 0, 0.78)
}

// -----------------------------------------------------------------------------
// 4. rock-crusher: Industrial jaw rock crusher & stone-screening hopper tower
// -----------------------------------------------------------------------------

func qrryBuildRockCrusher(bs *qrryBuilderSet, w, d, h float64, rng *qrryRNG) {
	// Cut-stone foundation piers & compacted gravel apron.
	bs.gravel.AddBox(-w*0.50, 0, -d*0.50, w*0.50, 0.07, d*0.50)
	pierH := 0.34
	for _, px := range []float64{-w * 0.30, w * 0.30} {
		for _, pz := range []float64{-d * 0.30, d * 0.30} {
			bs.cutStone.AddBox(px-0.24, 0.07, pz-0.24, px+0.24, pierH, pz+0.24)
		}
	}

	// Heavy riveted-iron structural tower frame with diagonal cross-bracing.
	frameTopY := h * 0.68
	colXs := [2]float64{-w * 0.30, w * 0.30}
	colZs := [2]float64{-d * 0.30, d * 0.30}
	for _, cx := range colXs {
		for _, cz := range colZs {
			bs.iron.AddBox(cx-0.09, pierH, cz-0.09, cx+0.09, frameTopY, cz+0.09)
		}
	}
	// Horizontal frame beams & diagonal braces.
	for _, by := range []float64{pierH + 0.08, frameTopY * 0.56, frameTopY - 0.08} {
		bs.iron.AddBox(colXs[0]-0.09, by-0.06, colZs[0]-0.06, colXs[1]+0.09, by+0.06, colZs[0]+0.06)
		bs.iron.AddBox(colXs[0]-0.09, by-0.06, colZs[1]-0.06, colXs[1]+0.09, by+0.06, colZs[1]+0.06)
		bs.iron.AddBox(colXs[0]-0.06, by-0.06, colZs[0]-0.09, colXs[0]+0.06, by+0.06, colZs[1]+0.09)
		bs.iron.AddBox(colXs[1]-0.06, by-0.06, colZs[0]-0.09, colXs[1]+0.06, by+0.06, colZs[1]+0.09)
	}
	bs.rusted.AddBeamBetween([3]float64{colXs[0], pierH + 0.10, colZs[0]}, [3]float64{colXs[1], frameTopY - 0.10, colZs[0]}, 0.06, 0.05)
	bs.rusted.AddBeamBetween([3]float64{colXs[1], pierH + 0.10, colZs[0]}, [3]float64{colXs[0], frameTopY - 0.10, colZs[0]}, 0.06, 0.05)

	// Cast-iron jaw crusher chamber housed in the middle tier.
	jawY0 := frameTopY * 0.44
	jawY1 := frameTopY
	bs.iron.AddBox(-w*0.26, jawY0, -d*0.26, w*0.26, jawY1, d*0.26)
	bs.warningRed.AddBox(-w*0.27, jawY0+0.12, -d*0.27, w*0.27, jawY0+0.26, d*0.27)

	// Twin heavy spoked flywheels on left & right shafts of the jaw crusher.
	flyY := (jawY0 + jawY1) * 0.56
	flyR := 0.46
	bs.rail.AddCylinderBetween([3]float64{-w * 0.44, flyY, 0}, [3]float64{w * 0.44, flyY, 0}, 0.07, 0.07, 12, true, true)
	for _, fx := range []float64{-w * 0.39, w * 0.39} {
		bs.iron.AddTorus([3]float64{fx, flyY, 0}, flyR, 0.065, 22, 8, 0, 0, math.Pi*0.5)
		bs.rusted.AddCylinderBetween([3]float64{fx - 0.06, flyY, 0}, [3]float64{fx + 0.06, flyY, 0}, 0.12, 0.12, 12, true, true)
		for i := range 6 {
			ang := float64(i)*math.Pi/3.0 + rng.RangeF(-0.08, 0.08)
			bs.iron.AddCylinderBetween(
				[3]float64{fx, flyY, 0},
				[3]float64{fx, flyY + math.Sin(ang)*flyR, math.Cos(ang) * flyR},
				0.028, 0.028, 8, true, true,
			)
		}
	}

	// Flared riveted-iron feed hopper on top filled with rough-split rock boulders.
	hopTopY := h * 0.96
	bs.iron.AddFrustumBox(0, jawY1, 0, w*0.50, d*0.50, hopTopY-0.06, w*0.76, d*0.74)
	bs.rusted.AddBox(-w*0.40, hopTopY-0.06, -d*0.39, w*0.40, hopTopY, d*0.39)
	for range 8 {
		rx := rng.RangeF(-w*0.26, w*0.26)
		rz := rng.RangeF(-d*0.24, d*0.24)
		bs.cliffRock.AddRockChunk([3]float64{rx, hopTopY - 0.04 + rng.RangeF(0, 0.14), rz},
			rng.RangeF(0.14, 0.24), rng.RangeF(0.10, 0.18), rng.RangeF(0.13, 0.22), rng)
	}

	// Angled iron discharge chute pouring crushed stone onto a conical gravel heap in front (+Z).
	chuteStart := [3]float64{0, jawY0 + 0.05, d * 0.10}
	chuteEnd := [3]float64{0, 0.62, d * 0.44}
	bs.rusted.AddBeamBetween(chuteStart, chuteEnd, 0.56, 0.08)
	// Chute side walls.
	for _, sx := range []float64{-0.28, 0.28} {
		bs.iron.AddBeamBetween(
			[3]float64{sx, chuteStart[1] + 0.10, chuteStart[2]},
			[3]float64{sx, chuteEnd[1] + 0.10, chuteEnd[2]},
			0.04, 0.20,
		)
	}
	// Conical crushed-gravel discharge heap under the chute.
	bs.gravel.AddCylinder(0, 0.07, d*0.44, 0.66, 0.10, 0.48, 16, true, true)
	for i := range 5 {
		ang := float64(i)*1.25 + rng.RangeF(-0.2, 0.2)
		bs.cliffRock.AddRockChunk([3]float64{math.Cos(ang) * 0.42, 0.16, d*0.44 + math.Sin(ang)*0.34}, 0.10, 0.08, 0.10, rng)
	}

	// Side timber maintenance catwalk with iron handrail & control box with amber beacon.
	platX := -w * 0.44
	bs.timber.AddBox(platX-0.18, frameTopY*0.56, -d*0.34, colXs[0]-0.06, frameTopY*0.56+0.07, d*0.34)
	bs.rusted.AddCylinder(platX-0.14, frameTopY*0.56+0.07, -d*0.30, 0.02, 0.02, 0.85, 8, true, true)
	bs.rusted.AddCylinder(platX-0.14, frameTopY*0.56+0.07, d*0.30, 0.02, 0.02, 0.85, 8, true, true)
	bs.rusted.AddCylinderBetween([3]float64{platX - 0.14, frameTopY*0.56 + 0.90, -d * 0.30}, [3]float64{platX - 0.14, frameTopY*0.56 + 0.90, d * 0.30}, 0.02, 0.02, 8, true, true)

	// Control cabinet & glowing amber crusher status beacon on top corner.
	bs.iron.AddBox(w*0.26, frameTopY, d*0.18, w*0.42, frameTopY+0.44, d*0.36)
	qrryAddWorkBeacon(bs, w*0.34, frameTopY+0.44, d*0.27, 1.05)
}

// -----------------------------------------------------------------------------
// 5. blasting-shed: Painted warning-red quarry powder magazine & blasting shack
// -----------------------------------------------------------------------------

func qrryBuildBlastingShed(bs *qrryBuilderSet, w, d, h float64, rng *qrryRNG) {
	// Cut-stone plinth & gravel perimeter pad.
	bs.gravel.AddBox(-w*0.52, 0, -d*0.52, w*0.52, 0.06, d*0.52)
	baseY := 0.24
	bs.cutStone.AddBox(-w*0.44, 0.06, -d*0.40, w*0.44, baseY, d*0.40)

	// Main warning-red shack walls with corrugated vertical battens & iron corner brackets.
	wallW := w * 0.78
	wallD := d * 0.70
	eaveY := h * 0.76
	bs.warningRed.AddBox(-wallW*0.5, baseY, -wallD*0.5, wallW*0.5, eaveY, wallD*0.5)

	// Vertical plank / corrugated ribs on front, back, and sides.
	ribCountX := 9
	for i := range ribCountX {
		rx := -wallW*0.46 + float64(i)*(wallW*0.92/float64(ribCountX-1))
		bs.warningRed.AddBox(rx-0.022, baseY+0.02, wallD*0.5, rx+0.022, eaveY-0.02, wallD*0.5+0.022)
		bs.warningRed.AddBox(rx-0.022, baseY+0.02, -wallD*0.5-0.022, rx+0.022, eaveY-0.02, -wallD*0.5)
	}
	// Heavy riveted-iron corner angle irons & base sill trim.
	for _, sx := range []float64{-wallW * 0.5, wallW * 0.5} {
		for _, sz := range []float64{-wallD * 0.5, wallD * 0.5} {
			bs.iron.AddBox(sx-0.045, baseY, sz-0.045, sx+0.045, eaveY+0.02, sz+0.045)
		}
	}
	bs.timber.AddBox(-wallW*0.52, baseY, -wallD*0.52, wallW*0.52, baseY+0.10, wallD*0.52)

	// Pitched corrugated iron gable roof with timber eaves & roof vent stack.
	roofOverX := wallW*0.5 + 0.16
	roofOverZ := wallD*0.5 + 0.18
	ridgeY := h * 0.96
	slopeAngle := math.Atan2(ridgeY-eaveY, roofOverZ)
	slopeLen := math.Hypot(ridgeY-eaveY, roofOverZ)
	for _, side := range []float64{-1, 1} {
		center := [3]float64{0, (eaveY + ridgeY) * 0.5, side * roofOverZ * 0.5}
		bs.rusted.AddOrientedBox(center, [3]float64{roofOverX * 2, 0.06, slopeLen + 0.06}, side*slopeAngle, 0, 0)
	}
	// Ridge cap beam & gable infill triangles.
	bs.iron.AddBox(-roofOverX, ridgeY-0.03, -0.06, roofOverX, ridgeY+0.05, 0.06)
	bs.warningRed.AddTri([3]float64{-wallW * 0.5, eaveY, -wallD * 0.5}, [3]float64{-wallW * 0.5, eaveY, wallD * 0.5}, [3]float64{-wallW * 0.5, ridgeY - 0.02, 0}, 1.0)
	bs.warningRed.AddTri([3]float64{wallW * 0.5, eaveY, wallD * 0.5}, [3]float64{wallW * 0.5, eaveY, -wallD * 0.5}, [3]float64{wallW * 0.5, ridgeY - 0.02, 0}, 1.0)
	// Roof exhaust ventilator pipe with conical rain cap.
	bs.iron.AddCylinder(wallW*0.24, ridgeY-0.16, -wallD*0.12, 0.08, 0.08, 0.44, 12, true, true)
	bs.rusted.AddCylinder(wallW*0.24, ridgeY+0.28, -wallD*0.12, 0.16, 0.02, 0.12, 12, true, true)

	// Heavy iron-bound timber door on the +Z front wall with crossbar latch.
	doorW, doorH := 0.88, eaveY-baseY-0.28
	doorZ := wallD*0.5 + 0.02
	bs.timber.AddBox(-doorW*0.5, baseY+0.06, doorZ, doorW*0.5, baseY+0.06+doorH, doorZ+0.05)
	// Iron door frame & horizontal strap hinges.
	bs.iron.AddBox(-doorW*0.5-0.06, baseY+0.04, doorZ-0.01, -doorW*0.5, baseY+0.12+doorH, doorZ+0.06)
	bs.iron.AddBox(doorW*0.5, baseY+0.04, doorZ-0.01, doorW*0.5+0.06, baseY+0.12+doorH, doorZ+0.06)
	bs.iron.AddBox(-doorW*0.5-0.06, baseY+0.06+doorH, doorZ-0.01, doorW*0.5+0.06, baseY+0.14+doorH, doorZ+0.06)
	for _, hy := range []float64{baseY + 0.34, baseY + doorH*0.54, baseY + doorH - 0.22} {
		bs.iron.AddBox(-doorW*0.48, hy-0.03, doorZ+0.05, doorW*0.48, hy+0.03, doorZ+0.075)
	}
	// Warning diamond placard on door.
	bs.warningRed.AddOrientedBox([3]float64{0, baseY + doorH*0.66, doorZ + 0.085}, [3]float64{0.24, 0.24, 0.02}, 0, 0, math.Pi*0.25)

	// Caged glowing amber blasting warning beacon mounted above doorway.
	bs.iron.AddBox(-0.06, baseY+0.14+doorH, doorZ, 0.06, baseY+0.24+doorH, doorZ+0.18)
	qrryAddWorkBeacon(bs, 0, baseY+0.24+doorH, doorZ+0.12, 0.92)

	// Exterior wooden blasting crates, coiled fuse spool & plunger detonator box beside door.
	crateX := wallW*0.5 - 0.24
	crateZ := wallD*0.5 + 0.32
	bs.timber.AddOrientedBox([3]float64{crateX, 0.06 + 0.18, crateZ}, [3]float64{0.54, 0.36, 0.36}, 0, rng.RangeF(-0.12, 0.12), 0)
	bs.warningRed.AddOrientedBox([3]float64{crateX, 0.06 + 0.18, crateZ}, [3]float64{0.55, 0.08, 0.37}, 0, 0, 0)
	bs.timber.AddOrientedBox([3]float64{crateX - 0.04, 0.06 + 0.50, crateZ - 0.02}, [3]float64{0.44, 0.28, 0.32}, 0, rng.RangeF(-0.22, 0.22), 0)

	// Plunger detonator box on left side of doorway.
	detX := -wallW*0.5 + 0.24
	detZ := wallD*0.5 + 0.28
	bs.timber.AddBox(detX-0.14, 0.06, detZ-0.12, detX+0.14, 0.42, detZ+0.12)
	bs.iron.AddBox(detX-0.15, 0.06, detZ-0.13, detX+0.15, 0.12, detZ+0.13)
	bs.iron.AddBox(detX-0.15, 0.36, detZ-0.13, detX+0.15, 0.43, detZ+0.13)
	bs.rail.AddCylinder(detX, 0.43, detZ, 0.016, 0.016, 0.24, 8, true, true)
	bs.timber.AddCylinderBetween([3]float64{detX - 0.10, 0.67, detZ}, [3]float64{detX + 0.10, 0.67, detZ}, 0.020, 0.020, 8, true, true)
	// Coiled blasting fuse spool.
	bs.rope.AddTorus([3]float64{detX + 0.28, 0.12, detZ + 0.04}, 0.11, 0.036, 16, 6, 0, 0, 0)
}

// -----------------------------------------------------------------------------
// 6. quarry-ledge: Stepped open-pit quarry cliff face & extraction bench
// -----------------------------------------------------------------------------

func qrryBuildQuarryLedge(bs *qrryBuilderSet, w, d, h float64, rng *qrryRNG) {
	// Compacted quarry floor skirt extending forward (+Z).
	bs.gravel.AddBox(-w*0.50, 0, -d*0.48, w*0.50, 0.08, d*0.48)

	// Multi-tiered terraced rough-split cliff face stepping upward toward -Z.
	tiers := []struct {
		z0, z1 float64
		yTop   float64
		segs   int
	}{
		{-d * 0.46, -d * 0.12, h * 0.96, 6},
		{-d * 0.36, d * 0.08, h * 0.62, 5},
		{-d * 0.24, d * 0.24, h * 0.30, 5},
	}
	for ti, tr := range tiers {
		segW := (w * 0.94) / float64(tr.segs)
		for i := range tr.segs {
			sx0 := -w*0.47 + float64(i)*segW
			sx1 := sx0 + segW + 0.06
			jitH := tr.yTop * rng.RangeF(0.92, 1.04)
			jitZ := tr.z1 + rng.RangeF(-0.12, 0.12)
			// Leave a clean rectangular cut-stone extraction niche on the middle-left lower bench.
			if ti == 2 && i == 1 {
				bs.cutStone.AddBox(sx0, 0.08, tr.z0, sx1, jitH*0.92, jitZ-0.14)
				continue
			}
			bs.cliffRock.AddBox(sx0, 0.08, tr.z0, sx1, jitH, jitZ)
			// Vertical quarry drill-hole flute ridges along the cut face.
			if i%2 == 0 {
				bs.cutStone.AddBox(sx0+segW*0.20, 0.08, jitZ-0.02, sx0+segW*0.80, jitH*0.88, jitZ+0.04)
			}
		}
	}

	// Partially detached freshly cut block on the lower extraction shelf with iron plug-and-feather wedges.
	nicheX := -w * 0.18
	nicheY := h*0.28 + 0.04
	nicheZ := d * 0.10
	qrryAddCutBlock(bs, nicheX, nicheY, nicheZ, 1.08, 0.66, 0.74, 0.06, false)
	for i := range 4 {
		wx := nicheX - 0.36 + float64(i)*0.24
		bs.rusted.AddCylinder(wx, nicheY+0.64, nicheZ-0.32, 0.024, 0.012, 0.18, 6, true, true)
	}

	// Timber access ladder leaning against the lower cliff bench on the right side.
	ladX := w * 0.28
	ladBotZ := d * 0.42
	ladTopZ := d * 0.16
	ladTopY := h * 0.64
	for _, ox := range []float64{-0.22, 0.22} {
		bs.timber.AddBeamBetween([3]float64{ladX + ox, 0.08, ladBotZ}, [3]float64{ladX + ox, ladTopY, ladTopZ}, 0.06, 0.08)
	}
	rungs := 8
	for i := 1; i < rungs; i++ {
		t := float64(i) / float64(rungs)
		ry := 0.08 + t*(ladTopY-0.08)
		rz := ladBotZ + t*(ladTopZ-ladBotZ)
		bs.timber.AddCylinderBetween([3]float64{ladX - 0.22, ry, rz}, [3]float64{ladX + 0.22, ry, rz}, 0.022, 0.022, 8, true, true)
	}

	// Fallen talus boulders & fractured rubble skirt along the cliff base.
	for i := range 10 {
		bx := -w*0.42 + float64(i)*(w*0.84/9.0) + rng.RangeF(-0.10, 0.10)
		bz := d*0.26 + rng.RangeF(-0.08, 0.16)
		bs.cliffRock.AddRockChunk([3]float64{bx, 0.18, bz}, rng.RangeF(0.16, 0.32), rng.RangeF(0.12, 0.24), rng.RangeF(0.16, 0.28), rng)
	}

	// Portable iron tripod work floodlight / amber beacon illuminating the quarry face.
	tx, tz := -w*0.36, d*0.36
	topPt := [3]float64{tx, 1.38, tz}
	for i := range 3 {
		ang := float64(i) * 2.0 * math.Pi / 3.0
		bs.iron.AddCylinderBetween([3]float64{tx + math.Cos(ang)*0.34, 0.08, tz + math.Sin(ang)*0.34}, topPt, 0.020, 0.018, 8, true, true)
	}
	bs.warningRed.AddCylinder(tx, 1.32, tz, 0.05, 0.05, 0.10, 10, true, true)
	qrryAddWorkBeacon(bs, tx, 1.42, tz, 1.05)
}

// -----------------------------------------------------------------------------
// 7. chisel-bench: Mason's stone-dressing workbench, block & hand tools
// -----------------------------------------------------------------------------

func qrryBuildChiselBench(bs *qrryBuilderSet, w, d, h float64, rng *qrryRNG) {
	// Stone dust & gravel mat under workbench.
	bs.gravel.AddBox(-w*0.50, 0, -d*0.50, w*0.50, 0.04, d*0.50)

	// Heavy mortised timber trestle bench.
	topY := h * 0.56
	legW := 0.11
	legXs := [2]float64{-w * 0.40, w * 0.40}
	legZs := [2]float64{-d * 0.34, d * 0.34}
	for _, lx := range legXs {
		for _, lz := range legZs {
			bs.timber.AddBox(lx-legW*0.5, 0.04, lz-legW*0.5, lx+legW*0.5, topY-0.08, lz+legW*0.5)
			// Iron corner gusset brackets.
			bs.iron.AddBox(lx-legW*0.58, topY-0.22, lz-legW*0.58, lx+legW*0.58, topY-0.08, lz+legW*0.58)
		}
		// End trestle crossbars.
		bs.timber.AddBox(lx-0.05, 0.24, legZs[0], lx+0.05, 0.34, legZs[1])
	}
	// Lower plank tool shelf.
	shelfY := 0.34
	for i := range 3 {
		sz := -d*0.24 + float64(i)*d*0.24
		bs.timber.AddBox(legXs[0]-0.04, shelfY, sz-0.09, legXs[1]+0.04, shelfY+0.04, sz+0.09)
	}
	// Thick heavy butcher-block workbench top (3 timber planks).
	for i := range 3 {
		sz := -d*0.26 + float64(i)*d*0.26
		bs.timber.AddBox(-w*0.47, topY-0.08, sz-0.13, w*0.47, topY, sz+0.13)
	}
	// Iron edge banding & front vise clamp.
	bs.iron.AddBox(-w*0.48, topY-0.085, d*0.39, w*0.48, topY+0.005, d*0.415)
	bs.iron.AddBox(-w*0.34, topY-0.12, d*0.415, -w*0.18, topY-0.01, d*0.49)
	bs.rail.AddCylinderBetween([3]float64{-w * 0.26, topY - 0.06, d * 0.48}, [3]float64{-w * 0.26, topY - 0.06, d * 0.57}, 0.018, 0.018, 8, true, true)
	bs.rail.AddCylinderBetween([3]float64{-w*0.26 - 0.11, topY - 0.06, d * 0.56}, [3]float64{-w*0.26 + 0.11, topY - 0.06, d * 0.56}, 0.012, 0.012, 8, true, true)

	// Partially dressed cut stone block resting on timber banker pads on the bench.
	padY := topY + 0.03
	bs.timber.AddBox(-w*0.26, topY, -0.22, w*0.16, padY, -0.14)
	bs.timber.AddBox(-w*0.26, topY, 0.14, w*0.16, padY, 0.22)
	qrryAddCutBlock(bs, -w*0.05, padY, 0, w*0.40, 0.34, d*0.48, rng.RangeF(-0.06, 0.06), false)

	// Mason's hand tools on right side of bench top: chisels, wooden mallet, steel square.
	toolX := w * 0.30
	// Wooden mason's mallet.
	bs.timber.AddCylinder(toolX, topY, 0.04, 0.065, 0.052, 0.12, 12, true, true)
	bs.rope.AddCylinderBetween([3]float64{toolX, topY + 0.06, 0.04}, [3]float64{toolX + 0.12, topY + 0.04, 0.28}, 0.018, 0.016, 8, true, true)
	// Three iron point & flat chisels.
	for i := range 3 {
		cz := -0.22 + float64(i)*0.08
		yaw := rng.RangeF(-0.18, 0.18)
		bs.rusted.AddOrientedBox([3]float64{toolX, topY + 0.015, cz}, [3]float64{0.20, 0.022, 0.022}, 0, yaw, 0)
		bs.rail.AddOrientedBox([3]float64{toolX - 0.12, topY + 0.012, cz}, [3]float64{0.06, 0.016, 0.026}, 0, yaw, 0)
	}
	// Heavy sledgehammer & spare stone wedges resting on the lower shelf.
	bs.iron.AddOrientedBox([3]float64{-w * 0.20, shelfY + 0.09, 0.04}, [3]float64{0.18, 0.09, 0.09}, 0, 0.25, 0)
	bs.timber.AddCylinderBetween([3]float64{-w * 0.20, shelfY + 0.09, 0.04}, [3]float64{w * 0.22, shelfY + 0.06, -0.06}, 0.022, 0.020, 8, true, true)
	bs.cliffRock.AddRockChunk([3]float64{w * 0.24, shelfY + 0.12, 0.10}, 0.12, 0.09, 0.11, rng)

	// Rear timber lamp mast & arm holding an overhead glowing amber work beacon.
	mastX, mastZ := -w*0.40, -d*0.34
	bs.timber.AddBox(mastX-0.045, topY, mastZ-0.045, mastX+0.045, h-0.06, mastZ+0.045)
	bs.iron.AddBeamBetween([3]float64{mastX, h - 0.12, mastZ}, [3]float64{mastX + 0.56, h - 0.12, mastZ + 0.30}, 0.04, 0.04)
	bs.warningRed.AddBox(mastX-0.05, h-0.36, mastZ-0.05, mastX+0.05, h-0.22, mastZ+0.05)
	qrryAddWorkBeacon(bs, mastX+0.52, h-0.10, mastZ+0.28, 0.88)
}

// -----------------------------------------------------------------------------
// 8. stone-quarry: Assembled open-pit stone quarry compound
// -----------------------------------------------------------------------------

func qrryBuildStoneQuarry(bs *qrryBuilderSet, w, d, h float64, rng *qrryRNG) {
	// Broad compacted gravel & quarry floor yard.
	floorH := 0.10
	bs.gravel.AddBox(-w*0.50, 0, -d*0.50, w*0.50, floorH, d*0.50)

	// Narrow-gauge steel rail spur running across the yard from the ledge toward the crusher.
	railZ := 0.70
	for i := range 16 {
		tx := -w*0.42 + float64(i)*(w*0.84/15.0)
		bs.timber.AddBox(tx-0.07, floorH, railZ-0.46, tx+0.07, floorH+0.06, railZ+0.46)
	}
	for _, rz := range []float64{railZ - 0.32, railZ + 0.32} {
		bs.iron.AddBox(-w*0.45, floorH+0.06, rz-0.025, w*0.45, floorH+0.11, rz+0.025)
		bs.rail.AddBox(-w*0.45, floorH+0.11, rz-0.022, w*0.45, floorH+0.135, rz+0.022)
	}

	// 1. Rear-left stepped open-pit quarry cliff face (quarry-ledge).
	var ledge qrryBuilderSet
	qrryBuildQuarryLedge(&ledge, 5.20, 3.40, 3.80, rng)
	qrryAppendSet(bs, &ledge, [3]float64{-2.60, floorH, -2.80}, 0, 0.08, 0, 1.0)

	// 2. Central stiff-leg derrick crane positioned to hoist cut blocks from the ledge.
	var crane qrryBuilderSet
	qrryBuildDerrickCrane(&crane, 4.80, 4.60, min(6.20, h-floorH), rng)
	qrryAppendSet(bs, &crane, [3]float64{-0.20, floorH, -0.35}, 0, -0.25, 0, 0.96)

	// 3. Narrow-gauge ore & cut-block cart positioned along the rail spur.
	var cart qrryBuilderSet
	qrryBuildRailOreCart(&cart, 2.40, 1.30, 1.35, rng)
	qrryAppendSet(bs, &cart, [3]float64{-2.20, floorH, railZ}, 0, 0, 0, 0.96)

	// 4. Right-side industrial jaw rock crusher.
	var crusher qrryBuilderSet
	qrryBuildRockCrusher(&crusher, 3.20, 2.40, 2.95, rng)
	qrryAppendSet(bs, &crusher, [3]float64{3.35, floorH, 0.15}, 0, -math.Pi*0.44, 0, 0.96)

	// 5. Rear-right warning-red blasting shack & powder magazine.
	var shed qrryBuilderSet
	qrryBuildBlastingShed(&shed, 2.80, 2.40, 2.60, rng)
	qrryAppendSet(bs, &shed, [3]float64{3.65, floorH, -3.10}, 0, -0.32, 0, 0.96)

	// 6. Foreground-left stacked cut stone blocks staging yard.
	var stack qrryBuilderSet
	qrryBuildStoneBlockStack(&stack, 2.80, 2.00, 1.75, rng)
	qrryAppendSet(bs, &stack, [3]float64{-3.40, floorH, 2.90}, 0, 0.20, 0, 1.0)

	// 7. Foreground-right mason's chisel dressing bench.
	var bench qrryBuilderSet
	qrryBuildChiselBench(&bench, 2.20, 1.15, 1.45, rng)
	qrryAppendSet(bs, &bench, [3]float64{2.45, floorH, 3.10}, 0, -0.35, 0, 1.0)

	// Perimeter safety bollards & warning posts along the front yard edge.
	for _, bx := range []float64{-4.90, -1.60, 0.60, 4.90} {
		bs.timber.AddBox(bx-0.07, floorH, d*0.44-0.07, bx+0.07, floorH+0.96, d*0.44+0.07)
		bs.warningRed.AddBox(bx-0.075, floorH+0.68, d*0.44-0.075, bx+0.075, floorH+0.88, d*0.44+0.075)
	}
	qrryAddWorkBeacon(bs, 0.60, floorH+0.96, d*0.44, 0.92)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with quarry lighting
// -----------------------------------------------------------------------------

// BuildQuarrySceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated quarry prop GLB asset under style-matched outdoor quarry lighting.
func BuildQuarrySceneDoc(glbRelPath string, report QuarryReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.8, radius*2.45)

	az := 0.52
	el := 0.26
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.10, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := qrryLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := qrryResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = qrryResolveStyle(DefaultQuarryStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(240.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.02)
	fogMaxOp := float32(0.32)

	modelID := "quarry_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    qrryRoundF32(camX),
			Y:    qrryRoundF32(camY),
			PosZ: qrryRoundF32(camZ),
			RotX: qrryRoundF32(camPitch),
			RotY: qrryRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "quarry_sun_key",
			Name: "Quarry Sun Key Light",
			X:    qrryRoundF32(cx - dist*0.58),
			Y:    qrryRoundF32(cy + dist*1.18),
			PosZ: qrryRoundF32(cz + dist*0.62),
			RotX: -0.68,
			RotY: -0.58,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "quarry_beacon_fill",
			Name: "Warm Amber Beacon Fill",
			X:    qrryRoundF32(cx + spanX*0.64),
			Y:    qrryRoundF32(max(1.6, spanY*0.78)),
			PosZ: qrryRoundF32(cz + spanZ*0.58),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     qrryRoundF32(max(16.0, radius*5.2)),
			},
		},
		{
			ID:    modelID,
			Name:  "Quarry " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Quarry - " + report.Type,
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

// BuildQuarrySceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated quarry asset.
func BuildQuarrySceneYAML(glbRelPath string, report QuarryReport) ([]byte, error) {
	doc := BuildQuarrySceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate quarry scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode quarry scene: %w", err)
	}
	return raw, nil
}

func qrryLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(qrryClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func qrryRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
