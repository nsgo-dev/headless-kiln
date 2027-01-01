package scenetemple

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural ceramic pottery studio, kick-wheel, drying shelves,
// ceramic kiln, and glaze station prop presets for BuildPottery.
const (
	PotteryTypePotterWheel    = "potter-wheel"
	PotteryTypeCeramicKiln    = "ceramic-kiln"
	PotteryTypeDryingRack     = "drying-rack"
	PotteryTypeWedgingTable   = "wedging-table"
	PotteryTypeGlazeBuckets   = "glaze-buckets"
	PotteryTypeAmphoraDisplay = "amphora-display"
	PotteryTypeSlabRoller     = "slab-roller"
	PotteryTypePotteryStudio  = "pottery-studio"
)

// Supported material and studio lighting styles for BuildPottery.
const (
	PotteryStyleTerracottaWarm  = "terracotta-warm"
	PotteryStyleKyotoCeladon    = "kyoto-celadon"
	PotteryStyleCobaltPorcelain = "cobalt-porcelain"
	PotteryStyleStonewareAsh    = "stoneware-ash"
)

// Defaults for procedural ceramic pottery studio prop generation.
const (
	DefaultPotteryType  = PotteryTypePotterWheel
	DefaultPotteryStyle = PotteryStyleTerracottaWarm
	DefaultPotterySeed  = int64(1)
)

// PotteryTypes returns all 8 supported pottery prop presets in canonical order.
func PotteryTypes() []string {
	return []string{
		PotteryTypePotterWheel,
		PotteryTypeCeramicKiln,
		PotteryTypeDryingRack,
		PotteryTypeWedgingTable,
		PotteryTypeGlazeBuckets,
		PotteryTypeAmphoraDisplay,
		PotteryTypeSlabRoller,
		PotteryTypePotteryStudio,
	}
}

// PotteryStyles returns all 4 supported pottery styles in canonical order.
func PotteryStyles() []string {
	return []string{
		PotteryStyleTerracottaWarm,
		PotteryStyleKyotoCeladon,
		PotteryStyleCobaltPorcelain,
		PotteryStyleStonewareAsh,
	}
}

// PotteryOptions configures procedural ceramic pottery studio, kick-wheel,
// drying rack, ceramic kiln, and glaze station prop generation. Generated
// assets rest flush on y = 0 with deterministic geometry, clean UVs, outward
// unit normals, tangents, and multi-material PBR slots.
type PotteryOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// PotteryReport summarizes a generated procedural pottery prop asset.
type PotteryReport struct {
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

type ptryDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func ptryDefaultDims(preset string) (ptryDefaults, bool) {
	switch preset {
	case PotteryTypePotterWheel:
		return ptryDefaults{Width: 1.45, Depth: 1.10, Height: 1.68}, true
	case PotteryTypeCeramicKiln:
		return ptryDefaults{Width: 1.40, Depth: 1.35, Height: 1.92}, true
	case PotteryTypeDryingRack:
		return ptryDefaults{Width: 1.85, Depth: 0.72, Height: 2.08}, true
	case PotteryTypeWedgingTable:
		return ptryDefaults{Width: 1.90, Depth: 0.96, Height: 1.62}, true
	case PotteryTypeGlazeBuckets:
		return ptryDefaults{Width: 1.75, Depth: 1.05, Height: 1.42}, true
	case PotteryTypeAmphoraDisplay:
		return ptryDefaults{Width: 1.80, Depth: 0.85, Height: 1.78}, true
	case PotteryTypeSlabRoller:
		return ptryDefaults{Width: 2.25, Depth: 1.05, Height: 1.56}, true
	case PotteryTypePotteryStudio:
		return ptryDefaults{Width: 9.20, Depth: 7.20, Height: 3.40}, true
	default:
		return ptryDefaults{}, false
	}
}

type ptryStyleSpec struct {
	terracottaRGB [3]float32
	terracottaRgh float32
	bisqueRGB     [3]float32
	bisqueRgh     float32
	celadonRGB    [3]float32
	celadonRgh    float32
	cobaltRGB     [3]float32
	cobaltRgh     float32
	ashGlazeRGB   [3]float32
	ashGlazeRgh   float32
	pineRGB       [3]float32
	pineRgh       float32
	steelRGB      [3]float32
	steelRgh      float32
	steelMet      float32
	firebrickRGB  [3]float32
	firebrickRgh  float32
	castIronRGB   [3]float32
	castIronRgh   float32
	castIronMet   float32
	pailRGB       [3]float32
	pailRgh       float32
	coilGlowRGB   [3]float32
	coilGlowGain  float32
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

func ptryResolveStyle(name string) (string, ptryStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultPotteryStyle
	}
	switch s {
	case PotteryStyleTerracottaWarm:
		return s, ptryStyleSpec{
			terracottaRGB: [3]float32{0.64, 0.30, 0.18},
			terracottaRgh: 0.44,
			bisqueRGB:     [3]float32{0.82, 0.67, 0.54},
			bisqueRgh:     0.86,
			celadonRGB:    [3]float32{0.46, 0.62, 0.52},
			celadonRgh:    0.12,
			cobaltRGB:     [3]float32{0.14, 0.28, 0.56},
			cobaltRgh:     0.11,
			ashGlazeRGB:   [3]float32{0.58, 0.52, 0.42},
			ashGlazeRgh:   0.26,
			pineRGB:       [3]float32{0.66, 0.52, 0.36},
			pineRgh:       0.78,
			steelRGB:      [3]float32{0.72, 0.73, 0.74},
			steelRgh:      0.26,
			steelMet:      0.92,
			firebrickRGB:  [3]float32{0.78, 0.72, 0.62},
			firebrickRgh:  0.92,
			castIronRGB:   [3]float32{0.15, 0.15, 0.16},
			castIronRgh:   0.48,
			castIronMet:   0.86,
			pailRGB:       [3]float32{0.86, 0.85, 0.80},
			pailRgh:       0.40,
			coilGlowRGB:   [3]float32{1.00, 0.44, 0.10},
			coilGlowGain:  5.4,
			skyZenith:     "#2a2622",
			skyHorizon:    "#9e7d5e",
			skyGround:     "#2e231a",
			fogColor:      "#7a624c",
			keyHex:        "#ffe0b8",
			fillHex:       "#9fb8d1",
			ambientHex:    "#6b5949",
			keyIntensity:  2.45,
			fillIntensity: 0.90,
			ambientInt:    0.46,
			iblInt:        0.56,
			fogDensity:    0.0020,
		}, nil
	case PotteryStyleKyotoCeladon:
		return s, ptryStyleSpec{
			terracottaRGB: [3]float32{0.50, 0.38, 0.31},
			terracottaRgh: 0.48,
			bisqueRGB:     [3]float32{0.86, 0.83, 0.76},
			bisqueRgh:     0.84,
			celadonRGB:    [3]float32{0.52, 0.72, 0.61},
			celadonRgh:    0.10,
			cobaltRGB:     [3]float32{0.18, 0.34, 0.50},
			cobaltRgh:     0.12,
			ashGlazeRGB:   [3]float32{0.66, 0.67, 0.59},
			ashGlazeRgh:   0.22,
			pineRGB:       [3]float32{0.48, 0.35, 0.24},
			pineRgh:       0.74,
			steelRGB:      [3]float32{0.68, 0.70, 0.71},
			steelRgh:      0.24,
			steelMet:      0.93,
			firebrickRGB:  [3]float32{0.74, 0.71, 0.65},
			firebrickRgh:  0.90,
			castIronRGB:   [3]float32{0.11, 0.12, 0.13},
			castIronRgh:   0.46,
			castIronMet:   0.85,
			pailRGB:       [3]float32{0.80, 0.82, 0.78},
			pailRgh:       0.38,
			coilGlowRGB:   [3]float32{1.00, 0.56, 0.18},
			coilGlowGain:  4.8,
			skyZenith:     "#202a29",
			skyHorizon:    "#7c8c82",
			skyGround:     "#202421",
			fogColor:      "#637068",
			keyHex:        "#fff0d4",
			fillHex:       "#9dc2bd",
			ambientHex:    "#58645e",
			keyIntensity:  2.35,
			fillIntensity: 0.94,
			ambientInt:    0.45,
			iblInt:        0.58,
			fogDensity:    0.0022,
		}, nil
	case PotteryStyleCobaltPorcelain:
		return s, ptryStyleSpec{
			terracottaRGB: [3]float32{0.72, 0.67, 0.60},
			terracottaRgh: 0.42,
			bisqueRGB:     [3]float32{0.93, 0.92, 0.88},
			bisqueRgh:     0.80,
			celadonRGB:    [3]float32{0.62, 0.78, 0.76},
			celadonRgh:    0.09,
			cobaltRGB:     [3]float32{0.09, 0.20, 0.58},
			cobaltRgh:     0.08,
			ashGlazeRGB:   [3]float32{0.76, 0.79, 0.82},
			ashGlazeRgh:   0.18,
			pineRGB:       [3]float32{0.74, 0.63, 0.48},
			pineRgh:       0.72,
			steelRGB:      [3]float32{0.78, 0.80, 0.82},
			steelRgh:      0.20,
			steelMet:      0.95,
			firebrickRGB:  [3]float32{0.82, 0.79, 0.73},
			firebrickRgh:  0.88,
			castIronRGB:   [3]float32{0.18, 0.20, 0.24},
			castIronRgh:   0.44,
			castIronMet:   0.88,
			pailRGB:       [3]float32{0.90, 0.91, 0.93},
			pailRgh:       0.36,
			coilGlowRGB:   [3]float32{1.00, 0.62, 0.24},
			coilGlowGain:  5.0,
			skyZenith:     "#24354a",
			skyHorizon:    "#b6c2cf",
			skyGround:     "#2b2f36",
			fogColor:      "#9ca8b5",
			keyHex:        "#fff5e6",
			fillHex:       "#99bce6",
			ambientHex:    "#677382",
			keyIntensity:  2.55,
			fillIntensity: 0.96,
			ambientInt:    0.48,
			iblInt:        0.60,
			fogDensity:    0.0016,
		}, nil
	case PotteryStyleStonewareAsh:
		return s, ptryStyleSpec{
			terracottaRGB: [3]float32{0.44, 0.30, 0.22},
			terracottaRgh: 0.52,
			bisqueRGB:     [3]float32{0.68, 0.60, 0.51},
			bisqueRgh:     0.88,
			celadonRGB:    [3]float32{0.36, 0.46, 0.38},
			celadonRgh:    0.16,
			cobaltRGB:     [3]float32{0.16, 0.22, 0.34},
			cobaltRgh:     0.15,
			ashGlazeRGB:   [3]float32{0.48, 0.44, 0.36},
			ashGlazeRgh:   0.28,
			pineRGB:       [3]float32{0.38, 0.28, 0.19},
			pineRgh:       0.84,
			steelRGB:      [3]float32{0.58, 0.59, 0.60},
			steelRgh:      0.32,
			steelMet:      0.90,
			firebrickRGB:  [3]float32{0.66, 0.58, 0.48},
			firebrickRgh:  0.94,
			castIronRGB:   [3]float32{0.10, 0.10, 0.11},
			castIronRgh:   0.54,
			castIronMet:   0.84,
			pailRGB:       [3]float32{0.72, 0.70, 0.64},
			pailRgh:       0.46,
			coilGlowRGB:   [3]float32{1.00, 0.38, 0.08},
			coilGlowGain:  5.8,
			skyZenith:     "#1b1817",
			skyHorizon:    "#5e5246",
			skyGround:     "#1e1814",
			fogColor:      "#4a4037",
			keyHex:        "#ffd4a3",
			fillHex:       "#8c9eb0",
			ambientHex:    "#544a40",
			keyIntensity:  2.25,
			fillIntensity: 0.85,
			ambientInt:    0.42,
			iblInt:        0.52,
			fogDensity:    0.0028,
		}, nil
	default:
		return "", ptryStyleSpec{}, fmt.Errorf("scene: unsupported pottery style %q (want one of: %s)", name, strings.Join(PotteryStyles(), ", "))
	}
}

type ptryResolvedOpts struct {
	preset  string
	style   string
	palette ptryStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims ptryDefaults
	seed    int64
}

func ptryIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func ptryResolveOptions(opts PotteryOptions) (ptryResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultPotteryType
	}
	defs, ok := ptryDefaultDims(preset)
	if !ok {
		return ptryResolvedOpts{}, fmt.Errorf("scene: unsupported pottery type %q (want one of: %s)", opts.Type, strings.Join(PotteryTypes(), ", "))
	}

	styleName, pal, err := ptryResolveStyle(opts.Style)
	if err != nil {
		return ptryResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !ptryIsPosFinite(w) {
		return ptryResolvedOpts{}, fmt.Errorf("scene: pottery width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !ptryIsPosFinite(d) {
		return ptryResolvedOpts{}, fmt.Errorf("scene: pottery depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !ptryIsPosFinite(h) {
		return ptryResolvedOpts{}, fmt.Errorf("scene: pottery height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultPotterySeed
	}

	return ptryResolvedOpts{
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

// ptryRNG is a deterministic xorshift64* PRNG for pottery studio prop generation.
type ptryRNG struct {
	state uint64
}

func ptryNewRNG(seed int64) *ptryRNG {
	s := uint64(seed) ^ 0x504f54544552594b
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &ptryRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *ptryRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *ptryRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *ptryRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

func (r *ptryRNG) IntN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// ptryMeshBuilder accumulates geometry for one PBR material slot.
type ptryMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type ptryBuilderSet struct {
	terracotta ptryMeshBuilder
	bisque     ptryMeshBuilder
	celadon    ptryMeshBuilder
	cobalt     ptryMeshBuilder
	ashGlaze   ptryMeshBuilder
	pine       ptryMeshBuilder
	steel      ptryMeshBuilder
	firebrick  ptryMeshBuilder
	castIron   ptryMeshBuilder
	pail       ptryMeshBuilder
	coilGlow   ptryMeshBuilder
}

func (bs *ptryBuilderSet) AllBuilders() []*ptryMeshBuilder {
	return []*ptryMeshBuilder{
		&bs.terracotta,
		&bs.bisque,
		&bs.celadon,
		&bs.cobalt,
		&bs.ashGlaze,
		&bs.pine,
		&bs.steel,
		&bs.firebrick,
		&bs.castIron,
		&bs.pail,
		&bs.coilGlow,
	}
}

func ptryClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func ptryVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func ptryVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func ptryVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func ptryVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func ptryVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func ptryVecNorm(a [3]float64) [3]float64 {
	l := ptryVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func ptryToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func ptryRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func ptryPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *ptryMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := ptryVecSub(c, a)
	ac := ptryVecSub(d, a)
	cr := ptryVecCross(ab, ac)
	if ptryVecLen(cr) < 1e-12 {
		return
	}
	n := ptryVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := ptryToVec3(n)
	b.Pos = append(b.Pos, ptryToVec3(a), ptryToVec3(c), ptryToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv, ptryPlanarUV(a, n, uvScale), ptryPlanarUV(c, n, uvScale), ptryPlanarUV(d, n, uvScale))
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *ptryMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := ptryVecSub(c, a)
	ad := ptryVecSub(e, a)
	cr := ptryVecCross(ab, ad)
	if ptryVecLen(cr) < 1e-12 {
		b.AddTri(a, c, d, uvScale)
		b.AddTri(a, d, e, uvScale)
		return
	}
	n := ptryVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := ptryToVec3(n)
	b.Pos = append(b.Pos, ptryToVec3(a), ptryToVec3(c), ptryToVec3(d), ptryToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		ptryPlanarUV(a, n, uvScale),
		ptryPlanarUV(c, n, uvScale),
		ptryPlanarUV(d, n, uvScale),
		ptryPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *ptryMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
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

	b.AddQuad(p001, p101, p111, p011, 1.0) // +Z
	b.AddQuad(p100, p000, p010, p110, 1.0) // -Z
	b.AddQuad(p101, p100, p110, p111, 1.0) // +X
	b.AddQuad(p000, p001, p011, p010, 1.0) // -X
	b.AddQuad(p011, p111, p110, p010, 1.0) // +Y
	b.AddQuad(p000, p100, p101, p001, 1.0) // -Y
}

func (b *ptryMeshBuilder) AddOrientedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	xform := func(x, y, z float64) [3]float64 {
		return ptryVecAdd(center, ptryRotEuler([3]float64{x, y, z}, rx, ry, rz))
	}
	p000 := xform(-hx, -hy, -hz)
	p100 := xform(hx, -hy, -hz)
	p110 := xform(hx, hy, -hz)
	p010 := xform(-hx, hy, -hz)
	p001 := xform(-hx, -hy, hz)
	p101 := xform(hx, -hy, hz)
	p111 := xform(hx, hy, hz)
	p011 := xform(-hx, hy, hz)

	b.AddQuad(p001, p101, p111, p011, 1.0)
	b.AddQuad(p100, p000, p010, p110, 1.0)
	b.AddQuad(p101, p100, p110, p111, 1.0)
	b.AddQuad(p000, p001, p011, p010, 1.0)
	b.AddQuad(p011, p111, p110, p010, 1.0)
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

func (b *ptryMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if segs < 3 || height < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	y1 := y0 + height
	dr := rBot - rTop
	slopeLen := math.Sqrt(height*height + dr*dr)
	ny := dr / slopeLen
	nr := height / slopeLen

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}

		n0 := ptryVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := ptryVecNorm([3]float64{c1 * nr, ny, s1 * nr})

		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, ptryToVec3(p00), ptryToVec3(p01), ptryToVec3(p11), ptryToVec3(p10))
			b.Nrm = append(b.Nrm, ptryToVec3(n0), ptryToVec3(n0), ptryToVec3(n1), ptryToVec3(n1))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: 0},
				math3d.Vec2{X: u0, Y: float32(height)},
				math3d.Vec2{X: u1, Y: float32(height)},
				math3d.Vec2{X: u1, Y: 0},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		} else if rBot > 1e-6 {
			b.AddTri(p00, [3]float64{cx, y1, cz}, p10, 1.0)
		} else if rTop > 1e-6 {
			b.AddTri([3]float64{cx, y0, cz}, p01, p11, 1.0)
		}

		if capTop && rTop > 1e-6 {
			b.AddTri([3]float64{cx, y1, cz}, p11, p01, 1.0)
		}
		if capBot && rBot > 1e-6 {
			b.AddTri([3]float64{cx, y0, cz}, p00, p10, 1.0)
		}
	}
}

func (b *ptryMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	axis := ptryVecSub(c, a)
	length := ptryVecLen(axis)
	if segs < 3 || length < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	dir := ptryVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := ptryVecNorm(ptryVecCross(ref, dir))
	vAxis := ptryVecNorm(ptryVecCross(dir, uAxis))

	dr := rBot - rTop
	slopeLen := math.Sqrt(length*length + dr*dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	pt := func(origin [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return ptryVecAdd(origin, ptryVecAdd(ptryVecScale(uAxis, r*ca), ptryVecScale(vAxis, r*sa)))
	}
	nrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := ptryVecAdd(ptryVecScale(uAxis, ca), ptryVecScale(vAxis, sa))
		return ptryVecNorm(ptryVecAdd(ptryVecScale(rad, nRadial), ptryVecScale(dir, nAxial)))
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)

		p00 := pt(a, rBot, a0)
		p10 := pt(a, rBot, a1)
		p11 := pt(c, rTop, a1)
		p01 := pt(c, rTop, a0)

		n0 := nrm(a0)
		n1 := nrm(a1)
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, ptryToVec3(p00), ptryToVec3(p10), ptryToVec3(p11), ptryToVec3(p01))
			b.Nrm = append(b.Nrm, ptryToVec3(n0), ptryToVec3(n1), ptryToVec3(n1), ptryToVec3(n0))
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

// addLathe revolves a 2D (radius, y) profile around the vertical axis at (cx, y0, cz)
// with outward smooth normals and cylindrical UVs. Profile points are given in
// ascending order from bottom to top, or as a closed outer+inner vessel wall.
func (b *ptryMeshBuilder) AddLathe(cx, y0, cz float64, profile [][2]float64, segs int, capBot, capTop bool) {
	nPts := len(profile)
	if nPts < 2 || segs < 6 {
		return
	}

	// Precompute cumulative arc length for clean V coordinates and smooth 2D profile normals.
	vCoords := make([]float64, nPts)
	for i := 1; i < nPts; i++ {
		dr := profile[i][0] - profile[i-1][0]
		dy := profile[i][1] - profile[i-1][1]
		vCoords[i] = vCoords[i-1] + math.Sqrt(dr*dr+dy*dy)
	}

	profNrm := make([][2]float64, nPts)
	for i := range nPts {
		var dr, dy float64
		switch {
		case i == 0:
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		case i == nPts-1:
			dr = profile[nPts-1][0] - profile[nPts-2][0]
			dy = profile[nPts-1][1] - profile[nPts-2][1]
		default:
			dr = profile[i+1][0] - profile[i-1][0]
			dy = profile[i+1][1] - profile[i-1][1]
		}
		l := math.Sqrt(dr*dr + dy*dy)
		if l < 1e-9 {
			profNrm[i] = [2]float64{1, 0}
		} else {
			profNrm[i] = [2]float64{dy / l, -dr / l}
		}
	}

	for k := 0; k < nPts-1; k++ {
		r0, py0 := profile[k][0], y0+profile[k][1]
		r1, py1 := profile[k+1][0], y0+profile[k+1][1]
		nr0, ny0 := profNrm[k][0], profNrm[k][1]
		nr1, ny1 := profNrm[k+1][0], profNrm[k+1][1]
		vv0, vv1 := float32(vCoords[k]), float32(vCoords[k+1])

		if r0 < 1e-6 && r1 < 1e-6 {
			continue
		}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p00 := [3]float64{cx + r0*c0, py0, cz + r0*s0}
			p10 := [3]float64{cx + r0*c1, py0, cz + r0*s1}
			p11 := [3]float64{cx + r1*c1, py1, cz + r1*s1}
			p01 := [3]float64{cx + r1*c0, py1, cz + r1*s0}

			n00 := ptryVecNorm([3]float64{c0 * nr0, ny0, s0 * nr0})
			n10 := ptryVecNorm([3]float64{c1 * nr0, ny0, s1 * nr0})
			n11 := ptryVecNorm([3]float64{c1 * nr1, ny1, s1 * nr1})
			n01 := ptryVecNorm([3]float64{c0 * nr1, ny1, s0 * nr1})

			u0 := float32(float64(i) / float64(segs))
			u1 := float32(float64(i+1) / float64(segs))

			if r0 > 1e-6 && r1 > 1e-6 {
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos, ptryToVec3(p00), ptryToVec3(p01), ptryToVec3(p11), ptryToVec3(p10))
				b.Nrm = append(b.Nrm, ptryToVec3(n00), ptryToVec3(n01), ptryToVec3(n11), ptryToVec3(n10))
				b.Uv = append(b.Uv,
					math3d.Vec2{X: u0, Y: vv0},
					math3d.Vec2{X: u0, Y: vv1},
					math3d.Vec2{X: u1, Y: vv1},
					math3d.Vec2{X: u1, Y: vv0},
				)
				b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
			} else if r0 > 1e-6 {
				b.AddTri(p00, [3]float64{cx, py1, cz}, p10, 1.0)
			} else if r1 > 1e-6 {
				b.AddTri([3]float64{cx, py0, cz}, p01, p11, 1.0)
			}
		}
	}

	if capBot && profile[0][0] > 1e-6 {
		rB, pyB := profile[0][0], y0+profile[0][1]
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + rB*math.Cos(a0), pyB, cz + rB*math.Sin(a0)}
			p1 := [3]float64{cx + rB*math.Cos(a1), pyB, cz + rB*math.Sin(a1)}
			b.AddTri([3]float64{cx, pyB, cz}, p0, p1, 1.0)
		}
	}
	if capTop && profile[nPts-1][0] > 1e-6 {
		rT, pyT := profile[nPts-1][0], y0+profile[nPts-1][1]
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + rT*math.Cos(a0), pyT, cz + rT*math.Sin(a0)}
			p1 := [3]float64{cx + rT*math.Cos(a1), pyT, cz + rT*math.Sin(a1)}
			b.AddTri([3]float64{cx, pyT, cz}, p1, p0, 1.0)
		}
	}
}

// AddFacets adds a lathed profile whose edges stay sharp, as of the thin inner side and rim of sheet metal.
func (b *ptryMeshBuilder) AddFacets(cx, y0, cz float64, profile [][2]float64, segs int) {
	for i := range len(profile) - 1 {
		b.AddLathe(cx, y0, cz, profile[i:i+2], segs, false, false)
	}
}

func (b *ptryMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
	if stacks < 3 || slices < 4 {
		return
	}
	pt := func(phi, theta float64) [3]float64 {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		return [3]float64{
			center[0] + rx*sp*ct,
			center[1] + ry*cp,
			center[2] + rz*sp*st,
		}
	}
	nrm := func(phi, theta float64) [3]float64 {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		return ptryVecNorm([3]float64{
			(sp * ct) / max(1e-6, rx),
			cp / max(1e-6, ry),
			(sp * st) / max(1e-6, rz),
		})
	}
	for i := range stacks {
		phi0 := math.Pi * float64(i) / float64(stacks)
		phi1 := math.Pi * float64(i+1) / float64(stacks)
		v0 := float32(float64(i) / float64(stacks))
		v1 := float32(float64(i+1) / float64(stacks))
		for j := range slices {
			th0 := 2.0 * math.Pi * float64(j) / float64(slices)
			th1 := 2.0 * math.Pi * float64(j+1) / float64(slices)
			u0 := float32(float64(j) / float64(slices))
			u1 := float32(float64(j+1) / float64(slices))

			p00 := pt(phi0, th0)
			p01 := pt(phi0, th1)
			p10 := pt(phi1, th0)
			p11 := pt(phi1, th1)

			if i == 0 {
				b.AddTri(p00, p11, p10, 1.0)
			} else if i == stacks-1 {
				b.AddTri(p00, p01, p10, 1.0)
			} else {
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos, ptryToVec3(p00), ptryToVec3(p01), ptryToVec3(p11), ptryToVec3(p10))
				b.Nrm = append(b.Nrm,
					ptryToVec3(nrm(phi0, th0)),
					ptryToVec3(nrm(phi0, th1)),
					ptryToVec3(nrm(phi1, th1)),
					ptryToVec3(nrm(phi1, th0)),
				)
				b.Uv = append(b.Uv,
					math3d.Vec2{X: u0, Y: v0},
					math3d.Vec2{X: u1, Y: v0},
					math3d.Vec2{X: u1, Y: v1},
					math3d.Vec2{X: u0, Y: v1},
				)
				b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
			}
		}
	}
}

func (b *ptryMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := ptryVecAdd(center, ptryRotEuler(lp, rx, ry, rz))
		n := ptryVecNorm(ptryRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, ptryToVec3(p00), ptryToVec3(p01), ptryToVec3(p11), ptryToVec3(p10))
			b.Nrm = append(b.Nrm, ptryToVec3(n00), ptryToVec3(n01), ptryToVec3(n11), ptryToVec3(n10))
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

func (b *ptryMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := ptryVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = ptryToVec3(n)
		}
	}
}

func (b *ptryMeshBuilder) InternalAppendFrom(src *ptryMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := ptryVecAdd(offset, ptryRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := ptryVecNorm(ptryRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, ptryToVec3(pr))
		b.Nrm = append(b.Nrm, ptryToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func ptryAppendSet(dst, src *ptryBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func ptrySetBoundsY(bs *ptryBuilderSet) (float64, float64) {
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

// BuildPottery generates a deterministic procedural ceramic pottery studio,
// kick-wheel, drying rack, ceramic kiln, or glaze station prop asset aligned
// flush to y = 0 with clean UVs, outward unit normals, tangents, and
// multi-material PBR slots.
func BuildPottery(opts PotteryOptions) (*scenemodel.Built, PotteryReport, error) {
	norm, err := ptryResolveOptions(opts)
	if err != nil {
		return nil, PotteryReport{}, err
	}

	rng := ptryNewRNG(norm.seed)
	var bs ptryBuilderSet

	switch norm.preset {
	case PotteryTypePotterWheel:
		ptryBuildPotterWheel(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PotteryTypeCeramicKiln:
		ptryBuildCeramicKiln(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PotteryTypeDryingRack:
		ptryBuildDryingRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PotteryTypeWedgingTable:
		ptryBuildWedgingTable(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PotteryTypeGlazeBuckets:
		ptryBuildGlazeBuckets(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PotteryTypeAmphoraDisplay:
		ptryBuildAmphoraDisplay(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PotteryTypeSlabRoller:
		ptryBuildSlabRoller(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PotteryTypePotteryStudio:
		ptryBuildPotteryStudio(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := ptrySetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type ptrySlot struct {
		name        string
		builder     *ptryMeshBuilder
		color       math3d.Vec4
		roughness   float32
		metallic    float32
		emissive    math3d.Vec3
		doubleSided bool
	}

	slots := []ptrySlot{
		{
			name:      "raw_terracotta",
			builder:   &bs.terracotta,
			color:     math3d.Vec4{X: pal.terracottaRGB[0], Y: pal.terracottaRGB[1], Z: pal.terracottaRGB[2], W: 1.0},
			roughness: pal.terracottaRgh,
			metallic:  0.02,
		},
		{
			name:      "bisque_stoneware",
			builder:   &bs.bisque,
			color:     math3d.Vec4{X: pal.bisqueRGB[0], Y: pal.bisqueRGB[1], Z: pal.bisqueRGB[2], W: 1.0},
			roughness: pal.bisqueRgh,
			metallic:  0.00,
		},
		{
			name:      "celadon_glaze",
			builder:   &bs.celadon,
			color:     math3d.Vec4{X: pal.celadonRGB[0], Y: pal.celadonRGB[1], Z: pal.celadonRGB[2], W: 1.0},
			roughness: pal.celadonRgh,
			metallic:  0.04,
		},
		{
			name:      "cobalt_glaze",
			builder:   &bs.cobalt,
			color:     math3d.Vec4{X: pal.cobaltRGB[0], Y: pal.cobaltRGB[1], Z: pal.cobaltRGB[2], W: 1.0},
			roughness: pal.cobaltRgh,
			metallic:  0.04,
		},
		{
			name:      "ash_glaze",
			builder:   &bs.ashGlaze,
			color:     math3d.Vec4{X: pal.ashGlazeRGB[0], Y: pal.ashGlazeRGB[1], Z: pal.ashGlazeRGB[2], W: 1.0},
			roughness: pal.ashGlazeRgh,
			metallic:  0.03,
		},
		{
			name:      "dusted_pine",
			builder:   &bs.pine,
			color:     math3d.Vec4{X: pal.pineRGB[0], Y: pal.pineRGB[1], Z: pal.pineRGB[2], W: 1.0},
			roughness: pal.pineRgh,
			metallic:  0.00,
		},
		{
			name:      "brushed_steel",
			builder:   &bs.steel,
			color:     math3d.Vec4{X: pal.steelRGB[0], Y: pal.steelRGB[1], Z: pal.steelRGB[2], W: 1.0},
			roughness: pal.steelRgh,
			metallic:  pal.steelMet,
		},
		{
			name:      "firebrick",
			builder:   &bs.firebrick,
			color:     math3d.Vec4{X: pal.firebrickRGB[0], Y: pal.firebrickRGB[1], Z: pal.firebrickRGB[2], W: 1.0},
			roughness: pal.firebrickRgh,
			metallic:  0.00,
		},
		{
			name:      "cast_iron",
			builder:   &bs.castIron,
			color:     math3d.Vec4{X: pal.castIronRGB[0], Y: pal.castIronRGB[1], Z: pal.castIronRGB[2], W: 1.0},
			roughness: pal.castIronRgh,
			metallic:  pal.castIronMet,
		},
		{
			name:        "glaze_pail",
			builder:     &bs.pail,
			color:       math3d.Vec4{X: pal.pailRGB[0], Y: pal.pailRGB[1], Z: pal.pailRGB[2], W: 1.0},
			roughness:   pal.pailRgh,
			metallic:    0.02,
			doubleSided: true,
		},
		{
			name:      "kiln_coil_glow",
			builder:   &bs.coilGlow,
			color:     math3d.Vec4{X: pal.coilGlowRGB[0], Y: pal.coilGlowRGB[1], Z: pal.coilGlowRGB[2], W: 1.0},
			roughness: 0.16,
			metallic:  0.05,
			emissive: math3d.Vec3{
				X: pal.coilGlowRGB[0] * pal.coilGlowGain,
				Y: pal.coilGlowRGB[1] * pal.coilGlowGain,
				Z: pal.coilGlowRGB[2] * pal.coilGlowGain,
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
			return nil, PotteryReport{}, fmt.Errorf("scene: pottery %s %s tangents: %w", norm.preset, sl.name, err)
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
			Name:        sl.name,
			BaseColor:   sl.color,
			Roughness:   sl.roughness,
			Metallic:    sl.metallic,
			Emissive:    sl.emissive,
			DoubleSided: sl.doubleSided,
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
		return nil, PotteryReport{}, fmt.Errorf("scene: pottery %q produced no geometry", norm.preset)
	}

	nodeName := "pottery_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, PotteryReport{}, err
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

	report := PotteryReport{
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
// Shared Ceramic Vessel & Studio Fixture Helpers
// -----------------------------------------------------------------------------

// ptryAddStudioLamp builds an articulated steel & cast-iron studio task lamp
// with a flared ceramic/steel shade and a warm emissive filament bulb.
func ptryAddStudioLamp(bs *ptryBuilderSet, mount, head [3]float64, shadeR float64) {
	bs.castIron.AddCylinder(mount[0], mount[1]-0.02, mount[2], 0.042, 0.036, 0.04, 12, true, true)
	mid := [3]float64{
		mount[0] + (head[0]-mount[0])*0.38,
		max(mount[1], head[1]) + 0.16,
		mount[2] + (head[2]-mount[2])*0.38,
	}
	bs.steel.AddCylinderBetween(mount, mid, 0.012, 0.011, 10, true, true)
	bs.castIron.AddSphere(mid, 0.022, 0.022, 0.022, 8, 10)
	bs.steel.AddCylinderBetween(mid, head, 0.010, 0.009, 10, true, true)

	// Socket & flared shade.
	bs.castIron.AddCylinder(head[0], head[1]-0.025, head[2], 0.024, 0.018, 0.045, 12, true, true)
	shadeProf := [][2]float64{
		{shadeR, -0.095},
		{shadeR * 0.86, -0.055},
		{shadeR * 0.42, -0.015},
		{0.022, 0.005},
	}
	bs.castIron.AddLathe(head[0], head[1], head[2], shadeProf, 16, false, true)
	bs.castIron.AddFacets(head[0], head[1], head[2], [][2]float64{{0, -0.012}, {shadeR * 0.36, -0.020}, {shadeR * 0.80, -0.058}, {shadeR * 0.94, -0.095}, {shadeR, -0.095}}, 16)
	// Warm emissive bulb recessed inside the shade.
	bs.coilGlow.AddSphere([3]float64{head[0], head[1] - 0.068, head[2]}, shadeR*0.32, shadeR*0.38, shadeR*0.32, 8, 12)
}

// ptryVesselBuilder returns one of the five ceramic surface builders by index.
func ptryVesselBuilder(bs *ptryBuilderSet, kind int) *ptryMeshBuilder {
	switch kind % 5 {
	case 0:
		return &bs.terracotta
	case 1:
		return &bs.bisque
	case 2:
		return &bs.celadon
	case 3:
		return &bs.cobalt
	default:
		return &bs.ashGlaze
	}
}

// ptryAddVase builds a lathe-turned ceramic vase with foot ring, full belly,
// slender neck, and rolled lip.
func ptryAddVase(b *ptryMeshBuilder, cx, y0, cz, scale float64, segs int) {
	prof := [][2]float64{
		{0.048 * scale, 0.000 * scale},
		{0.054 * scale, 0.012 * scale},
		{0.050 * scale, 0.024 * scale},
		{0.088 * scale, 0.085 * scale},
		{0.104 * scale, 0.155 * scale},
		{0.092 * scale, 0.220 * scale},
		{0.052 * scale, 0.275 * scale},
		{0.040 * scale, 0.325 * scale},
		{0.054 * scale, 0.360 * scale},
		{0.046 * scale, 0.365 * scale},
		{0.034 * scale, 0.325 * scale},
	}
	b.AddLathe(cx, y0, cz, prof, segs, true, true)
}

// ptryAddBowl builds a wide lathe-turned ceramic tea/mixing bowl with a recessed
// interior wall and defined foot ring.
func ptryAddBowl(b *ptryMeshBuilder, cx, y0, cz, radius, height float64, segs int) {
	prof := [][2]float64{
		{radius * 0.44, 0.000},
		{radius * 0.48, height * 0.12},
		{radius * 0.80, height * 0.42},
		{radius * 0.98, height * 0.78},
		{radius * 1.00, height * 0.96},
		{radius * 0.94, height * 1.00},
		{radius * 0.86, height * 0.82},
		{radius * 0.60, height * 0.32},
		{radius * 0.28, height * 0.14},
	}
	b.AddLathe(cx, y0, cz, prof, segs, true, true)
}

// ptryAddJar builds a lidded ginger/tea ceramic jar with broad shoulders.
func ptryAddJar(b *ptryMeshBuilder, cx, y0, cz, scale float64, withLid bool, segs int) {
	prof := [][2]float64{
		{0.058 * scale, 0.000 * scale},
		{0.064 * scale, 0.016 * scale},
		{0.102 * scale, 0.075 * scale},
		{0.116 * scale, 0.148 * scale},
		{0.104 * scale, 0.215 * scale},
		{0.066 * scale, 0.252 * scale},
		{0.068 * scale, 0.270 * scale},
		{0.056 * scale, 0.270 * scale},
	}
	b.AddLathe(cx, y0, cz, prof, segs, true, !withLid)
	if withLid {
		lidProf := [][2]float64{
			{0.074 * scale, 0.264 * scale},
			{0.078 * scale, 0.278 * scale},
			{0.058 * scale, 0.304 * scale},
			{0.024 * scale, 0.316 * scale},
			{0.014 * scale, 0.326 * scale},
			{0.022 * scale, 0.344 * scale},
			{0.008 * scale, 0.354 * scale},
		}
		b.AddLathe(cx, y0, cz, lidProf, segs, false, true)
	}
}

// ptryAddAmphora builds a classical twin-handled ceramic amphora.
func ptryAddAmphora(b *ptryMeshBuilder, cx, y0, cz, scale, yaw float64, segs int) {
	prof := [][2]float64{
		{0.068 * scale, 0.000 * scale},
		{0.074 * scale, 0.018 * scale},
		{0.052 * scale, 0.048 * scale},
		{0.095 * scale, 0.135 * scale},
		{0.142 * scale, 0.255 * scale},
		{0.146 * scale, 0.345 * scale},
		{0.118 * scale, 0.425 * scale},
		{0.064 * scale, 0.485 * scale},
		{0.054 * scale, 0.565 * scale},
		{0.078 * scale, 0.615 * scale},
		{0.066 * scale, 0.620 * scale},
		{0.046 * scale, 0.565 * scale},
	}
	b.AddLathe(cx, y0, cz, prof, segs, true, true)

	// Twin arched handles on opposite sides rotated by yaw.
	for _, side := range []float64{-1, 1} {
		pts := [][3]float64{
			{side * 0.118 * scale, 0.410 * scale, 0},
			{side * 0.174 * scale, 0.465 * scale, 0},
			{side * 0.168 * scale, 0.545 * scale, 0},
			{side * 0.058 * scale, 0.585 * scale, 0},
		}
		for i := range pts {
			rot := ptryRotEuler(pts[i], 0, yaw, 0)
			pts[i] = [3]float64{cx + rot[0], y0 + rot[1], cz + rot[2]}
		}
		propkit.Handle(pts, 4, 8, 0.0135*scale, 0.0135*scale, 0.4).AppendTo(&b.Pos, &b.Nrm, &b.Uv, &b.Idx)
	}
}

// ptryAddPitcher builds a ceramic pouring pitcher with handle and spout.
func ptryAddPitcher(b *ptryMeshBuilder, cx, y0, cz, scale, yaw float64, segs int) {
	prof := [][2]float64{
		{0.050 * scale, 0.000 * scale},
		{0.056 * scale, 0.015 * scale},
		{0.086 * scale, 0.085 * scale},
		{0.082 * scale, 0.165 * scale},
		{0.056 * scale, 0.225 * scale},
		{0.064 * scale, 0.275 * scale},
		{0.054 * scale, 0.275 * scale},
	}
	b.AddLathe(cx, y0, cz, prof, segs, true, false)
	b.AddFacets(cx, y0, cz, [][2]float64{{0.054 * scale, 0.275 * scale}, {0.046 * scale, 0.225 * scale}, {0, 0.225 * scale}}, segs)

	// Loop handle on +X side.
	hPts := [][3]float64{
		{0.080 * scale, 0.110 * scale, 0},
		{0.122 * scale, 0.155 * scale, 0},
		{0.116 * scale, 0.235 * scale, 0},
		{0.058 * scale, 0.255 * scale, 0},
	}
	for i := range hPts {
		rot := ptryRotEuler(hPts[i], 0, yaw, 0)
		hPts[i] = [3]float64{cx + rot[0], y0 + rot[1], cz + rot[2]}
	}
	propkit.Handle(hPts, 4, 8, 0.0105*scale, 0.0105*scale, 0.4).AppendTo(&b.Pos, &b.Nrm, &b.Uv, &b.Idx)
	// Pouring spout lip on -X side.
	s0 := ptryRotEuler([3]float64{-0.052 * scale, 0.255 * scale, 0}, 0, yaw, 0)
	s1 := ptryRotEuler([3]float64{-0.086 * scale, 0.280 * scale, 0}, 0, yaw, 0)
	b.AddCylinderBetween(
		[3]float64{cx + s0[0], y0 + s0[1], cz + s0[2]},
		[3]float64{cx + s1[0], y0 + s1[1], cz + s1[2]},
		0.018*scale, 0.009*scale, 8, true, true,
	)
}

// ptryAddPlateStack builds a neat stack of thrown ceramic plates.
func ptryAddPlateStack(b *ptryMeshBuilder, cx, y0, cz, radius float64, count int) {
	plateH := 0.024
	for i := range count {
		py := y0 + float64(i)*plateH*0.82
		prof := [][2]float64{
			{radius * 0.58, 0.000},
			{radius * 0.92, plateH * 0.55},
			{radius * 1.00, plateH},
			{radius * 0.90, plateH},
			{radius * 0.55, plateH * 0.38},
		}
		b.AddLathe(cx, py, cz, prof, 16, true, true)
	}
}

// -----------------------------------------------------------------------------
// 1. Potter Wheel ("potter-wheel")
// -----------------------------------------------------------------------------

func ptryBuildPotterWheel(bs *ptryBuilderSet, w, d, h float64, rng *ptryRNG) {
	// Traditional studio kick-wheel with heavy cast-iron flywheel, pine frame,
	// integrated potter's bench, splash pan, spinning clay vessel, water pail,
	// and articulated studio lamp.
	frameX0, frameX1 := -w*0.44, w*0.44
	frameZ0, frameZ1 := -d*0.36, d*0.36
	wheelCX, wheelCZ := -w*0.14, 0.0
	benchY := 0.56
	tableY := 0.78

	// Four main corner timber legs + two center wheel-head support legs.
	legW := 0.068
	legPos := [][2]float64{
		{frameX0 + legW*0.5, frameZ0 + legW*0.5},
		{frameX0 + legW*0.5, frameZ1 - legW*0.5},
		{frameX1 - legW*0.5, frameZ0 + legW*0.5},
		{frameX1 - legW*0.5, frameZ1 - legW*0.5},
	}
	for _, lp := range legPos {
		topY := tableY
		if lp[0] > 0 {
			topY = benchY
		}
		bs.pine.AddBox(lp[0]-legW*0.5, 0.02, lp[1]-legW*0.5, lp[0]+legW*0.5, topY, lp[1]+legW*0.5)
		bs.castIron.AddBox(lp[0]-legW*0.62, 0.0, lp[1]-legW*0.62, lp[0]+legW*0.62, 0.022, lp[1]+legW*0.62)
	}

	// Longitudinal & transverse pine rails.
	bs.pine.AddBox(frameX0+0.02, 0.14, frameZ0+0.02, frameX1-0.02, 0.21, frameZ0+0.075)
	bs.pine.AddBox(frameX0+0.02, 0.14, frameZ1-0.075, frameX1-0.02, 0.21, frameZ1-0.02)
	bs.pine.AddBox(frameX0+0.02, 0.14, frameZ0+0.05, frameX0+0.075, 0.21, frameZ1-0.05)
	bs.pine.AddBox(frameX1-0.075, 0.14, frameZ0+0.05, frameX1-0.02, 0.21, frameZ1-0.05)

	// Center cross-beam supporting flywheel thrust bearing.
	bs.pine.AddBox(wheelCX-0.05, 0.12, frameZ0+0.04, wheelCX+0.05, 0.19, frameZ1-0.04)
	bs.castIron.AddCylinder(wheelCX, 0.19, wheelCZ, 0.065, 0.058, 0.045, 16, true, true)

	// Upper work table deck around the wheelhead + clay tool shelf.
	bs.pine.AddBox(frameX0-0.03, tableY-0.045, frameZ0-0.04, wheelCX+0.26, tableY, frameZ1+0.04)
	// Side aprons under table deck.
	bs.pine.AddBox(frameX0+0.02, tableY-0.14, frameZ0+0.02, wheelCX+0.22, tableY-0.045, frameZ0+0.065)
	bs.pine.AddBox(frameX0+0.02, tableY-0.14, frameZ1-0.065, wheelCX+0.22, tableY-0.045, frameZ1-0.02)

	// Integrated potter's seat bench on the right side.
	bs.pine.AddBox(wheelCX+0.30, benchY-0.042, frameZ0+0.02, frameX1+0.04, benchY, frameZ1-0.02)
	bs.pine.AddBox(wheelCX+0.32, benchY-0.12, frameZ0+0.05, frameX1-0.02, benchY-0.042, frameZ0+0.095)
	bs.pine.AddBox(wheelCX+0.32, benchY-0.12, frameZ1-0.095, frameX1-0.02, benchY-0.042, frameZ1-0.05)
	// Footrest bar.
	bs.pine.AddBox(wheelCX+0.18, 0.24, frameZ0+0.06, wheelCX+0.25, 0.29, frameZ1-0.06)

	// Heavy cast-iron spoked kick-wheel flywheel.
	flyY := 0.28
	flyR := 0.34
	bs.castIron.AddTorus([3]float64{wheelCX, flyY, wheelCZ}, flyR, 0.042, 24, 10, 0, 0, 0)
	bs.castIron.AddCylinder(wheelCX, flyY-0.035, wheelCZ, 0.075, 0.075, 0.070, 16, true, true)
	for i := range 6 {
		ang := float64(i)*math.Pi/3.0 + rng.RangeF(0, 0.2)
		p0 := [3]float64{wheelCX, flyY, wheelCZ}
		p1 := [3]float64{wheelCX + (flyR-0.02)*math.Cos(ang), flyY, wheelCZ + (flyR-0.02)*math.Sin(ang)}
		bs.castIron.AddCylinderBetween(p0, p1, 0.020, 0.017, 8, true, true)
	}

	// Vertical brushed-steel drive shaft & upper bearing collar.
	bs.steel.AddCylinder(wheelCX, 0.21, wheelCZ, 0.022, 0.022, tableY-0.21+0.08, 16, true, true)
	bs.castIron.AddCylinder(wheelCX, tableY, wheelCZ, 0.052, 0.046, 0.035, 16, true, true)

	// Molded two-piece splash pan surrounding the wheelhead.
	panProf := [][2]float64{
		{0.18, 0.00},
		{0.25, 0.02},
		{0.27, 0.11},
		{0.255, 0.115},
		{0.235, 0.03},
		{0.17, 0.015},
	}
	bs.pail.AddLathe(wheelCX, tableY, wheelCZ, panProf, 24, true, false)

	// Machined aluminum/steel wheelhead + concentric bat pins.
	headY := tableY + 0.065
	bs.steel.AddCylinder(wheelCX, headY, wheelCZ, 0.175, 0.175, 0.024, 24, true, true)
	bs.steel.AddCylinder(wheelCX-0.11, headY+0.024, wheelCZ, 0.006, 0.006, 0.012, 8, false, true)
	bs.steel.AddCylinder(wheelCX+0.11, headY+0.024, wheelCZ, 0.006, 0.006, 0.012, 8, false, true)

	// Wet spinning raw terracotta vessel being thrown on the wheelhead!
	throwScale := rng.RangeF(0.82, 1.04)
	ptryAddVase(&bs.terracotta, wheelCX, headY+0.024, wheelCZ, throwScale*0.85, 22)
	// Clay slip puddle around base.
	bs.terracotta.AddCylinder(wheelCX, headY+0.024, wheelCZ, 0.095, 0.088, 0.008, 16, false, true)

	// Throwing water bucket on the front-left corner of the table.
	bucketX, bucketZ := frameX0+0.14, frameZ1-0.14
	bs.pail.AddCylinder(bucketX, tableY, bucketZ, 0.072, 0.088, 0.15, 16, true, false)
	bs.celadon.AddCylinder(bucketX, tableY+0.115, bucketZ, 0.082, 0.082, 0.006, 16, false, true)
	// Natural sponge & wooden ribs on tool deck.
	bs.bisque.AddSphere([3]float64{frameX0 + 0.13, tableY + 0.026, frameZ0 + 0.14}, 0.044, 0.026, 0.036, 8, 10)
	bs.pine.AddOrientedBox([3]float64{frameX0 + 0.24, tableY + 0.008, frameZ0 + 0.12}, 0.10, 0.010, 0.055, 0, rng.RangeF(-0.3, 0.4), 0)
	// Wire clay cutter toggles.
	bs.pine.AddCylinder(frameX0+0.09, tableY, frameZ0+0.26, 0.011, 0.011, 0.065, 8, true, true)
	bs.pine.AddCylinder(frameX0+0.16, tableY, frameZ0+0.28, 0.011, 0.011, 0.065, 8, true, true)

	// Tall articulated studio task lamp mounted on rear-left corner illuminating the wheelhead.
	ptryAddStudioLamp(
		bs,
		[3]float64{frameX0 + 0.06, tableY, frameZ0 + 0.06},
		[3]float64{wheelCX - 0.04, h - 0.14, wheelCZ - 0.04},
		0.115,
	)
}

// -----------------------------------------------------------------------------
// 2. Ceramic Kiln ("ceramic-kiln")
// -----------------------------------------------------------------------------

func ptryBuildCeramicKiln(bs *ptryBuilderSet, w, d, h float64, rng *ptryRNG) {
	// Top-loading octagonal/cylindrical electric ceramic kiln with brushed
	// stainless steel jacket, tension bands, thick firebrick chamber, glowing
	// heating coils, stacked kiln shelves with vessels, hinged propped lid,
	// side controller box, and overhead vent hood.
	standH := 0.24
	bodyR := min(w, d) * 0.34
	bodyH := 0.88
	chamberY0 := standH
	chamberY1 := chamberY0 + bodyH
	segs := 12 // Decagonal/dodecagonal classic electric kiln jacket.

	// Heavy cast-iron stand with 4 braced legs and base plate.
	bs.castIron.AddCylinder(0, standH-0.03, 0, bodyR*1.04, bodyR*1.04, 0.032, segs, true, true)
	for i := range 4 {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		lx := bodyR * 0.86 * math.Cos(ang)
		lz := bodyR * 0.86 * math.Sin(ang)
		bs.castIron.AddCylinder(lx, 0, lz, 0.032, 0.026, standH-0.02, 10, true, true)
		bs.castIron.AddCylinder(lx, 0, lz, 0.046, 0.044, 0.018, 10, true, true)
	}
	// Cross stretcher bars on stand.
	bs.castIron.AddBox(-bodyR*0.64, 0.08, -0.022, bodyR*0.64, 0.11, 0.022)
	bs.castIron.AddBox(-0.022, 0.08, -bodyR*0.64, 0.022, 0.11, bodyR*0.64)

	// Outer brushed stainless steel jacket shell.
	bs.steel.AddCylinder(0, chamberY0, 0, bodyR, bodyR, bodyH, segs, true, false)

	// Three horizontal stainless tension bands with buckle clasps.
	for _, frac := range []float64{0.14, 0.50, 0.86} {
		by := chamberY0 + bodyH*frac
		bs.steel.AddCylinder(0, by-0.022, 0, bodyR+0.010, bodyR+0.010, 0.044, segs, true, true)
		bs.castIron.AddBox(bodyR-0.01, by-0.028, -0.045, bodyR+0.048, by+0.028, 0.045)
	}

	// Thick refractory firebrick wall rim & floor slab.
	innerR := bodyR - 0.075
	bs.firebrick.AddCylinder(0, chamberY0+0.02, 0, innerR+0.005, innerR+0.005, 0.06, segs, true, true)
	// Top firebrick rim lip visible under propped lid.
	rimProf := [][2]float64{
		{bodyR - 0.004, 0.00},
		{bodyR - 0.004, 0.035},
		{innerR, 0.035},
		{innerR, -bodyH + 0.08},
	}
	bs.firebrick.AddLathe(0, chamberY1-0.035, 0, rimProf, segs, false, false)

	// Glowing orange-red emissive heating coils recessed around the inner firebrick wall!
	for _, coilFrac := range []float64{0.22, 0.44, 0.66, 0.84} {
		cy := chamberY0 + bodyH*coilFrac
		bs.coilGlow.AddTorus([3]float64{0, cy, 0}, innerR-0.014, 0.011, 20, 8, 0, 0, 0)
	}

	// Peephole ports on the front (+Z) with warm glowing interior sight glass.
	for _, peepFrac := range []float64{0.34, 0.68} {
		py := chamberY0 + bodyH*peepFrac
		bs.castIron.AddCylinderBetween(
			[3]float64{0, py, bodyR - 0.02},
			[3]float64{0, py, bodyR + 0.035},
			0.034, 0.030, 12, true, true,
		)
		bs.coilGlow.AddCylinderBetween(
			[3]float64{0, py, bodyR + 0.025},
			[3]float64{0, py, bodyR + 0.038},
			0.020, 0.020, 12, false, true,
		)
	}

	// Internal kiln shelf on refractory stilts + firing pottery inside.
	shelfY := chamberY0 + bodyH*0.54
	for i := range 3 {
		ang := float64(i) * 2.0 * math.Pi / 3.0
		sx := innerR * 0.56 * math.Cos(ang)
		sz := innerR * 0.56 * math.Sin(ang)
		bs.firebrick.AddCylinder(sx, chamberY0+0.08, sz, 0.024, 0.024, shelfY-(chamberY0+0.08), 8, true, true)
	}
	bs.firebrick.AddCylinder(0, shelfY, 0, innerR*0.82, innerR*0.82, 0.026, segs, true, true)
	// Vessels being bisque/glaze fired on the top kiln shelf.
	ptryAddVase(&bs.celadon, -0.09, shelfY+0.026, -0.05, 0.68, 16)
	ptryAddBowl(&bs.cobalt, 0.11, shelfY+0.026, 0.06, 0.095, 0.075, 16)
	ptryAddJar(&bs.bisque, 0.04, shelfY+0.026, -0.12, 0.55, true, 14)

	// Hinged insulated kiln lid propped slightly open (~26 deg) so the glowing coils & ware are visible.
	lidAngle := rng.RangeF(0.38, 0.48)
	var lidSet ptryBuilderSet
	lidSet.steel.AddCylinder(0, 0, 0, bodyR+0.008, bodyR+0.008, 0.075, segs, true, true)
	lidSet.firebrick.AddCylinder(0, -0.015, 0, innerR+0.03, innerR+0.03, 0.025, segs, true, false)
	// Lid handle at front edge.
	lidSet.castIron.AddBox(-0.11, 0.075, bodyR-0.06, 0.11, 0.115, bodyR-0.025)
	// Pivot around rear hinge at (0, chamberY1, -bodyR).
	hingeZ := -bodyR
	// Shift lid so its rear edge sits at origin, then rotate by -lidAngle around X, then place at hinge.
	var lidShifted ptryBuilderSet
	ptryAppendSet(&lidShifted, &lidSet, [3]float64{0, 0, bodyR}, 0, 0, 0, 1.0)
	ptryAppendSet(bs, &lidShifted, [3]float64{0, chamberY1, hingeZ}, -lidAngle, 0, 0, 1.0)

	// Rear heavy steel hinge & side lid-prop strut.
	bs.castIron.AddBox(-0.12, chamberY1-0.08, hingeZ-0.05, 0.12, chamberY1+0.06, hingeZ+0.01)
	bs.steel.AddCylinderBetween(
		[3]float64{-bodyR - 0.01, chamberY1 - 0.08, 0.08},
		[3]float64{-bodyR - 0.01, chamberY1 + 0.24, 0.04},
		0.010, 0.010, 8, true, true,
	)

	// Side-mounted digital pyrometer & switch control box (+X side).
	ctrlX0 := bodyR + 0.015
	ctrlX1 := ctrlX0 + 0.17
	bs.castIron.AddBox(ctrlX0, chamberY0+0.14, -0.14, ctrlX1, chamberY0+0.68, 0.14)
	bs.steel.AddBox(ctrlX1-0.005, chamberY0+0.18, -0.11, ctrlX1+0.008, chamberY0+0.64, 0.11)
	// Emissive digital temperature readout & firing pilot light.
	bs.coilGlow.AddBox(ctrlX1+0.005, chamberY0+0.50, -0.065, ctrlX1+0.015, chamberY0+0.57, 0.065)
	for i := range 3 {
		ky := chamberY0 + 0.24 + float64(i)*0.075
		bs.castIron.AddCylinderBetween(
			[3]float64{ctrlX1, ky, 0},
			[3]float64{ctrlX1 + 0.032, ky, 0},
			0.022, 0.019, 10, true, true,
		)
	}

	// Overhead brushed-steel kiln exhaust vent hood supported by twin rear steel uprights.
	hoodY := h - 0.28
	bs.steel.AddCylinder(0, hoodY, 0, bodyR*0.92, 0.14, 0.22, segs, false, true)
	bs.steel.AddFacets(0, hoodY, 0, [][2]float64{{0, 0.212}, {0.132, 0.212}, {bodyR*0.92 - 0.008, 0}, {bodyR * 0.92, 0}}, segs)
	bs.steel.AddCylinder(0, hoodY+0.22, 0, 0.14, 0.14, h-(hoodY+0.22), 14, false, true)
	bs.castIron.AddCylinder(-bodyR*0.78, 0, hingeZ-0.08, 0.024, 0.024, hoodY+0.04, 10, true, true)
	bs.castIron.AddCylinder(bodyR*0.78, 0, hingeZ-0.08, 0.024, 0.024, hoodY+0.04, 10, true, true)
	bs.castIron.AddCylinderBetween(
		[3]float64{-bodyR * 0.78, hoodY + 0.02, hingeZ - 0.08},
		[3]float64{-bodyR * 0.58, hoodY + 0.02, 0},
		0.018, 0.018, 8, true, true,
	)
	bs.castIron.AddCylinderBetween(
		[3]float64{bodyR * 0.78, hoodY + 0.02, hingeZ - 0.08},
		[3]float64{bodyR * 0.58, hoodY + 0.02, 0},
		0.018, 0.018, 8, true, true,
	)
}

// -----------------------------------------------------------------------------
// 3. Drying Rack ("drying-rack")
// -----------------------------------------------------------------------------

func ptryBuildDryingRack(bs *ptryBuilderSet, w, d, h float64, rng *ptryRNG) {
	// Tall clay-dusted pine ware drying rack with 5 slatted shelves, cross-bracing,
	// and a rich assortment of greenware, bisque, and glazed pottery.
	hw, hd := w*0.5, d*0.5
	postW := 0.062

	// 4 vertical corner posts + cast-iron leveling feet.
	corners := [][2]float64{
		{-hw + postW*0.5, -hd + postW*0.5},
		{hw - postW*0.5, -hd + postW*0.5},
		{-hw + postW*0.5, hd - postW*0.5},
		{hw - postW*0.5, hd - postW*0.5},
	}
	for _, c := range corners {
		bs.castIron.AddBox(c[0]-postW*0.60, 0, c[1]-postW*0.60, c[0]+postW*0.60, 0.025, c[1]+postW*0.60)
		bs.pine.AddBox(c[0]-postW*0.5, 0.025, c[1]-postW*0.5, c[0]+postW*0.5, h-0.06, c[1]+postW*0.5)
	}
	// Top cornice cap rail.
	bs.pine.AddBox(-hw-0.02, h-0.06, -hd-0.02, hw+0.02, h, hd+0.02)

	// Rear diagonal steel/pine cross-braces for structural rigidity.
	bs.steel.AddCylinderBetween(
		[3]float64{-hw + 0.05, 0.16, -hd + 0.03},
		[3]float64{hw - 0.05, h - 0.14, -hd + 0.03},
		0.010, 0.010, 8, true, true,
	)
	bs.steel.AddCylinderBetween(
		[3]float64{hw - 0.05, 0.16, -hd + 0.03},
		[3]float64{-hw + 0.05, h - 0.14, -hd + 0.03},
		0.010, 0.010, 8, true, true,
	)

	// 5 slatted pine shelves.
	shelfYs := []float64{0.18, 0.58, 0.98, 1.38, 1.74}
	for sIdx, sy := range shelfYs {
		// Front & rear support ledgers.
		bs.pine.AddBox(-hw+postW, sy-0.035, -hd+0.02, hw-postW, sy, -hd+0.06)
		bs.pine.AddBox(-hw+postW, sy-0.035, hd-0.06, hw-postW, sy, hd-0.02)
		// End cleats.
		bs.pine.AddBox(-hw+0.02, sy-0.035, -hd+postW, -hw+0.06, sy, hd-postW)
		bs.pine.AddBox(hw-0.06, sy-0.035, -hd+postW, hw-0.02, sy, hd-postW)
		// Slatted ware boards across depth.
		slats := 5
		slatDepth := (d - 0.10) / float64(slats)
		for k := range slats {
			z0 := -hd + 0.05 + float64(k)*slatDepth + 0.008
			z1 := z0 + slatDepth - 0.016
			bs.pine.AddBox(-hw+0.03, sy, z0, hw-0.03, sy+0.022, z1)
		}

		// Populate each shelf with varied ceramic vessels.
		topY := sy + 0.022
		cols := 5
		usableW := w - 0.30
		for col := range cols {
			vx := -usableW*0.5 + (float64(col)+0.5)*usableW/float64(cols) + rng.RangeF(-0.028, 0.028)
			vz := rng.RangeF(-hd*0.32, hd*0.32)
			matKind := (sIdx*3 + col + rng.IntN(5)) % 5
			vb := ptryVesselBuilder(bs, matKind)
			shape := (sIdx + col + rng.IntN(4)) % 4
			switch shape {
			case 0:
				ptryAddVase(vb, vx, topY, vz, rng.RangeF(0.62, 0.82), 14)
			case 1:
				ptryAddBowl(vb, vx, topY, vz, rng.RangeF(0.085, 0.115), rng.RangeF(0.075, 0.105), 14)
			case 2:
				ptryAddJar(vb, vx, topY, vz, rng.RangeF(0.64, 0.82), rng.Unit() > 0.4, 14)
			default:
				ptryAddPitcher(vb, vx, topY, vz, rng.RangeF(0.68, 0.86), rng.RangeF(0, 2*math.Pi), 14)
			}
		}
	}

	// Overhead clip-on studio inspection lamp on top cornice.
	ptryAddStudioLamp(
		bs,
		[3]float64{0, h, hd - 0.06},
		[3]float64{0, h - 0.02, hd + 0.22},
		0.10,
	)
}

// -----------------------------------------------------------------------------
// 4. Wedging Table ("wedging-table")
// -----------------------------------------------------------------------------

func ptryBuildWedgingTable(bs *ptryBuilderSet, w, d, h float64, rng *ptryRNG) {
	// Heavy clay-dusted pine wedging workbench with plaster wedging slab, taut
	// clay-cutting wire, wet terracotta clay loaves & wedged balls, wooden
	// rolling pin, bats, trimming tools, and studio task lamp.
	hw, hd := w*0.5, d*0.5
	benchY := 0.86
	legW := 0.088

	// Four sturdy mortise-and-tenon pine legs with cast-iron floor shoes.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * (hw - 0.10)
			lz := sz * (hd - 0.10)
			bs.castIron.AddBox(lx-legW*0.58, 0, lz-legW*0.58, lx+legW*0.58, 0.024, lz+legW*0.58)
			bs.pine.AddBox(lx-legW*0.5, 0.024, lz-legW*0.5, lx+legW*0.5, benchY-0.06, lz+legW*0.5)
		}
	}

	// Lower storage shelf + side aprons.
	shelfY := 0.24
	bs.pine.AddBox(-hw+0.07, shelfY, -hd+0.07, hw-0.07, shelfY+0.032, hd-0.07)
	bs.pine.AddBox(-hw+0.09, benchY-0.16, -hd+0.09, hw-0.09, benchY-0.06, -hd+0.13)
	bs.pine.AddBox(-hw+0.09, benchY-0.16, hd-0.13, hw-0.09, benchY-0.06, hd-0.09)
	bs.pine.AddBox(-hw+0.09, benchY-0.16, -hd+0.12, -hw+0.13, benchY-0.06, hd-0.12)
	bs.pine.AddBox(hw-0.13, benchY-0.16, -hd+0.12, hw-0.09, benchY-0.06, hd-0.12)

	// Thick butcher-block pine benchtop.
	bs.pine.AddBox(-hw, benchY-0.06, -hd, hw, benchY, hd)

	// Inset plaster/bisque wedging slab on the left half of the table.
	bs.firebrick.AddBox(-hw+0.08, benchY, -hd+0.08, 0.14, benchY+0.042, hd-0.08)

	// Upright clay-cutting wire post & taut diagonal cutting wire.
	postX, postZ := -hw+0.14, -hd+0.14
	bs.pine.AddBox(postX-0.028, benchY+0.042, postZ-0.028, postX+0.028, benchY+0.46, postZ+0.028)
	bs.castIron.AddBox(postX-0.038, benchY+0.42, postZ-0.038, postX+0.038, benchY+0.455, postZ+0.038)
	bs.steel.AddCylinderBetween(
		[3]float64{postX, benchY + 0.43, postZ + 0.02},
		[3]float64{postX, benchY + 0.045, hd - 0.12},
		0.004, 0.004, 6, true, true,
	)

	// Raw wet terracotta clay pug loaf (sliced) + spiral-wedged clay balls on the plaster slab.
	slabY := benchY + 0.042
	bs.terracotta.AddBox(-0.56, slabY, -0.14, -0.26, slabY+0.17, 0.12)
	bs.terracotta.AddOrientedBox([3]float64{-0.20, slabY + 0.08, 0.02}, 0.042, 0.16, 0.24, 0, rng.RangeF(-0.18, 0.22), 0.12)
	bs.terracotta.AddSphere([3]float64{-0.04, slabY + 0.078, 0.16}, 0.092, 0.078, 0.086, 10, 14)
	bs.terracotta.AddSphere([3]float64{-0.42, slabY + 0.062, 0.24}, 0.072, 0.062, 0.070, 10, 12)

	// Wooden rolling pin, slip bowl, bisque bowls & trimming tools on the right half.
	bs.pine.AddCylinderBetween(
		[3]float64{0.26, benchY + 0.030, 0.18},
		[3]float64{0.62, benchY + 0.030, 0.24},
		0.030, 0.030, 12, true, true,
	)
	bs.pine.AddCylinderBetween(
		[3]float64{0.18, benchY + 0.030, 0.167},
		[3]float64{0.70, benchY + 0.030, 0.253},
		0.014, 0.014, 10, true, true,
	)
	ptryAddBowl(&bs.bisque, 0.36, benchY, -0.14, 0.11, 0.085, 16)
	ptryAddJar(&bs.celadon, 0.64, benchY, -0.18, 0.72, false, 16)
	// Trimming ribs & fettling knife.
	bs.steel.AddOrientedBox([3]float64{0.52, benchY + 0.006, 0.04}, 0.16, 0.006, 0.022, 0, rng.RangeF(0.2, 0.7), 0)
	bs.pine.AddOrientedBox([3]float64{0.44, benchY + 0.010, 0.02}, 0.09, 0.016, 0.022, 0, rng.RangeF(0.2, 0.7), 0)

	// Lower shelf: stacked throwing bats, clay storage bags, and extra bisque bowls.
	for i := range 5 {
		bs.pine.AddCylinder(-0.46, shelfY+0.032+float64(i)*0.018, 0.0, 0.175, 0.175, 0.014, 18, true, true)
	}
	bs.pail.AddBox(0.02, shelfY+0.032, -0.22, 0.34, shelfY+0.25, 0.16)
	bs.pail.AddBox(0.38, shelfY+0.032, -0.20, 0.68, shelfY+0.24, 0.18)
	ptryAddPlateStack(&bs.bisque, -0.14, shelfY+0.032, 0.10, 0.13, 4)

	// Rear-right studio task lamp illuminating the wedging slab.
	ptryAddStudioLamp(
		bs,
		[3]float64{hw - 0.14, benchY, -hd + 0.12},
		[3]float64{0.08, h - 0.12, -0.02},
		0.12,
	)
}

// -----------------------------------------------------------------------------
// 5. Glaze Buckets ("glaze-buckets")
// -----------------------------------------------------------------------------

func ptryBuildGlazeBuckets(bs *ptryBuilderSet, w, d, h float64, rng *ptryRNG) {
	// Glaze mixing & dipping station: low pine duckboard pallet, 5 five-gallon
	// glaze pails filled with celadon/cobalt/ash glazes, wooden stir paddles,
	// mesh sieve, test-tile rack, dipping tongs, and work lamp.
	hw, hd := w*0.5, d*0.5
	deckY := 0.12

	// Low slatted pine duckboard pallet keeping glaze buckets off the wet studio floor.
	for _, rx := range []float64{-hw + 0.10, 0, hw - 0.10} {
		bs.pine.AddBox(rx-0.045, 0, -hd+0.06, rx+0.045, deckY-0.028, hd-0.06)
	}
	slats := 6
	slatD := (d - 0.08) / float64(slats)
	for i := range slats {
		z0 := -hd + 0.04 + float64(i)*slatD + 0.01
		z1 := z0 + slatD - 0.02
		bs.pine.AddBox(-hw+0.02, deckY-0.028, z0, hw-0.02, deckY, z1)
	}

	// Rear pine backsplash bench holding glaze test tiles and lamp.
	backZ0, backZ1 := -hd+0.04, -hd+0.34
	benchY := 0.72
	bs.pine.AddBox(-hw+0.06, deckY, backZ0+0.02, -hw+0.12, benchY, backZ1-0.02)
	bs.pine.AddBox(hw-0.12, deckY, backZ0+0.02, hw-0.06, benchY, backZ1-0.02)
	bs.pine.AddBox(-hw+0.04, benchY, backZ0, hw-0.04, benchY+0.036, backZ1)

	// Five 5-gallon studio glaze pails arranged across the pallet.
	pailSpecs := []struct {
		x, z     float64
		glaze    *ptryMeshBuilder
		lidded   bool
		hasSieve bool
	}{
		{-0.54, 0.16, &bs.celadon, false, false},
		{-0.14, 0.22, &bs.cobalt, false, true},
		{0.26, 0.18, &bs.ashGlaze, false, false},
		{0.62, 0.08, &bs.terracotta, true, false},
		{-0.36, -0.14, &bs.cobalt, true, false},
	}

	for idx, ps := range pailSpecs {
		px := ps.x + rng.RangeF(-0.02, 0.02)
		pz := ps.z + rng.RangeF(-0.02, 0.02)
		pailH := 0.38
		rBot, rTop := 0.145, 0.168

		// Tapered plastic pail body + reinforcement rings + steel wire bail handle.
		bs.pail.AddCylinder(px, deckY, pz, rBot, rTop, pailH, 18, true, false)
		bs.pail.AddTorus([3]float64{px, deckY + pailH - 0.018, pz}, rTop+0.005, 0.009, 18, 6, 0, 0, 0)
		bs.pail.AddTorus([3]float64{px, deckY + pailH - 0.055, pz}, rTop+0.002, 0.007, 18, 6, 0, 0, 0)
		// Wire handle resting along side.
		bs.steel.AddCylinderBetween(
			[3]float64{px - rTop, deckY + pailH - 0.03, pz},
			[3]float64{px - rTop - 0.01, deckY + pailH*0.42, pz + rTop*0.85},
			0.004, 0.004, 6, true, true,
		)
		bs.steel.AddCylinderBetween(
			[3]float64{px + rTop, deckY + pailH - 0.03, pz},
			[3]float64{px + rTop + 0.01, deckY + pailH*0.42, pz + rTop*0.85},
			0.004, 0.004, 6, true, true,
		)

		if ps.lidded {
			bs.pail.AddCylinder(px, deckY+pailH-0.005, pz, rTop+0.012, rTop+0.012, 0.026, 18, true, true)
			// Bisque sample bowl resting on top of closed lid.
			if idx == 3 {
				ptryAddBowl(&bs.bisque, px, deckY+pailH+0.021, pz, 0.088, 0.068, 14)
			}
		} else {
			// Liquid glaze surface inside open bucket.
			ps.glaze.AddCylinder(px, deckY+pailH*0.76, pz, rTop*0.92, rTop*0.92, 0.012, 18, false, true)
			// Wooden stir paddle leaning out of bucket.
			if !ps.hasSieve {
				bs.pine.AddOrientedBox(
					[3]float64{px + 0.03, deckY + pailH*0.92, pz - 0.02},
					0.042, 0.56, 0.014,
					0.16, rng.RangeF(-0.4, 0.4), -0.24,
				)
			}
		}

		if ps.hasSieve {
			// Brushed-steel glaze mesh sieve resting atop the cobalt bucket.
			bs.steel.AddCylinder(px, deckY+pailH, pz, rTop*0.78, rTop*0.86, 0.085, 18, false, false)
			bs.steel.AddFacets(px, deckY+pailH, pz, [][2]float64{{rTop * 0.86, 0.085}, {rTop*0.86 - 0.004, 0.085}, {rTop*0.78 - 0.004, 0}, {rTop * 0.78, 0}}, 18)
			bs.steel.AddCylinder(px, deckY+pailH+0.008, pz, rTop*0.76, rTop*0.76, 0.006, 16, true, true)
			bs.pine.AddBox(px-rTop*1.18, deckY+pailH-0.014, pz-0.022, px+rTop*1.18, deckY+pailH, pz+0.022)
		}
	}

	// Glaze test-tile display rack on the rear shelf showing celadon, cobalt, and ash glaze chips.
	tileBaseY := benchY + 0.036
	bs.pine.AddBox(-0.66, tileBaseY, backZ0+0.05, 0.14, tileBaseY+0.028, backZ1-0.05)
	for i := range 9 {
		tx := -0.58 + float64(i)*0.082
		tb := ptryVesselBuilder(bs, (i%3)+2) // celadon, cobalt, ash
		tb.AddOrientedBox([3]float64{tx, tileBaseY + 0.078, backZ0 + 0.14}, 0.054, 0.105, 0.014, -0.22, 0, 0)
	}
	// Glaze dipping tongs & ladle on rear shelf.
	bs.steel.AddCylinderBetween(
		[3]float64{0.26, tileBaseY + 0.012, backZ0 + 0.10},
		[3]float64{0.56, tileBaseY + 0.012, backZ0 + 0.22},
		0.006, 0.006, 8, true, true,
	)
	bs.steel.AddCylinderBetween(
		[3]float64{0.26, tileBaseY + 0.012, backZ0 + 0.14},
		[3]float64{0.56, tileBaseY + 0.012, backZ0 + 0.18},
		0.006, 0.006, 8, true, true,
	)
	ptryAddJar(&bs.celadon, 0.64, tileBaseY, backZ0+0.16, 0.65, true, 14)

	// Studio lamp mounted to the rear shelf lighting the glaze buckets.
	ptryAddStudioLamp(
		bs,
		[3]float64{0.02, tileBaseY, backZ0 + 0.06},
		[3]float64{0.02, h - 0.12, 0.12},
		0.115,
	)
}

// -----------------------------------------------------------------------------
// 6. Amphora Display ("amphora-display")
// -----------------------------------------------------------------------------

func ptryBuildAmphoraDisplay(bs *ptryBuilderSet, w, d, h float64, rng *ptryRNG) {
	// Stepped gallery-style ceramic showcase stand featuring hero twin-handled
	// amphorae, tall celadon bottle vases, cobalt porcelain lidded jars, wide
	// stoneware platter, and overhead gallery accent lamp.
	hw, hd := w*0.5, d*0.5

	// Heavy cast-iron plinth base trim & pine stepped gallery cabinet.
	bs.castIron.AddBox(-hw, 0, -hd, hw, 0.06, hd)
	// Center tall plinth (hero amphora pedestal).
	centerY := 0.88
	bs.pine.AddBox(-0.34, 0.06, -hd+0.04, 0.34, centerY, hd-0.04)
	bs.firebrick.AddBox(-0.36, centerY, -hd+0.02, 0.36, centerY+0.038, hd-0.02)

	// Left & right stepped side wings.
	leftY := 0.64
	rightY := 0.72
	bs.pine.AddBox(-hw+0.03, 0.06, -hd+0.06, -0.36, leftY, hd-0.06)
	bs.firebrick.AddBox(-hw+0.01, leftY, -hd+0.04, -0.35, leftY+0.032, hd-0.04)
	bs.pine.AddBox(0.36, 0.06, -hd+0.06, hw-0.03, rightY, hd-0.06)
	bs.firebrick.AddBox(0.35, rightY, -hd+0.04, hw-0.01, rightY+0.032, hd-0.04)

	// Decorative steel corner trim rails on the plinths.
	for _, x := range []float64{-hw + 0.03, -0.34, 0.34, hw - 0.03} {
		bs.steel.AddBox(x-0.012, 0.06, hd-0.055, x+0.012, leftY, hd-0.035)
	}

	// Center Hero: large twin-handled glazed/terracotta Amphora.
	ptryAddAmphora(&bs.terracotta, 0, centerY+0.038, 0, 1.15, rng.RangeF(-0.25, 0.25), 22)

	// Left Wing: tall celadon bottle vase + stacked stoneware tea bowls.
	ptryAddVase(&bs.celadon, -hw+0.26, leftY+0.032, -0.06, 1.18, 20)
	ptryAddBowl(&bs.ashGlaze, -hw+0.46, leftY+0.032, 0.14, 0.105, 0.085, 16)
	ptryAddBowl(&bs.bisque, -hw+0.20, leftY+0.032, 0.20, 0.085, 0.065, 16)

	// Right Wing: cobalt porcelain lidded jar + classical pitcher + tilted stoneware platter.
	ptryAddJar(&bs.cobalt, hw-0.28, rightY+0.032, -0.04, 1.15, true, 20)
	ptryAddPitcher(&bs.celadon, hw-0.46, rightY+0.032, 0.16, 0.92, rng.RangeF(-0.5, 0.5), 16)
	// Upright display plate resting on a small pine easel stand.
	bs.pine.AddOrientedBox([3]float64{hw - 0.16, rightY + 0.11, 0.18}, 0.08, 0.16, 0.02, -0.32, -0.4, 0)
	bs.ashGlaze.AddOrientedBox([3]float64{hw - 0.15, rightY + 0.14, 0.16}, 0.20, 0.20, 0.018, -0.25, -0.4, 0)

	// Rear gallery light arch with twin downward warm accent lamps.
	bs.castIron.AddCylinder(-hw+0.08, 0.06, -hd+0.08, 0.022, 0.020, h-0.14, 10, true, true)
	bs.castIron.AddCylinder(hw-0.08, 0.06, -hd+0.08, 0.022, 0.020, h-0.14, 10, true, true)
	bs.castIron.AddCylinderBetween(
		[3]float64{-hw + 0.08, h - 0.08, -hd + 0.08},
		[3]float64{hw - 0.08, h - 0.08, -hd + 0.08},
		0.020, 0.020, 10, true, true,
	)
	ptryAddStudioLamp(
		bs,
		[3]float64{-0.38, h - 0.08, -hd + 0.08},
		[3]float64{-0.32, h - 0.14, 0.08},
		0.095,
	)
	ptryAddStudioLamp(
		bs,
		[3]float64{0.38, h - 0.08, -hd + 0.08},
		[3]float64{0.32, h - 0.14, 0.08},
		0.095,
	)
}

// -----------------------------------------------------------------------------
// 7. Slab Roller ("slab-roller")
// -----------------------------------------------------------------------------

func ptryBuildSlabRoller(bs *ptryBuilderSet, w, d, h float64, rng *ptryRNG) {
	// Studio clay slab roller table: heavy cast-iron frame, twin brushed-steel
	// compression rollers, spoked hand crank wheel, thickness adjustment dials,
	// canvas-draped feed/delivery bed, freshly rolled terracotta clay slab,
	// thickness guide sticks, and work lamp.
	hw := w * 0.5
	bedY := 0.84
	bedD := d * 0.72
	hbd := bedD * 0.5

	// Heavy cast-iron A-frame legs at both ends and center under the roller carriage.
	for _, lx := range []float64{-hw + 0.14, 0.0, hw - 0.14} {
		bs.castIron.AddBox(lx-0.036, 0.0, -hbd-0.04, lx+0.036, bedY-0.02, -hbd+0.03)
		bs.castIron.AddBox(lx-0.036, 0.0, hbd-0.03, lx+0.036, bedY-0.02, hbd+0.04)
		bs.castIron.AddBox(lx-0.030, 0.22, -hbd, lx+0.030, 0.27, hbd)
		bs.castIron.AddBox(lx-0.030, bedY-0.08, -hbd, lx+0.030, bedY-0.02, hbd)
	}
	// Longitudinal cast-iron frame rails.
	bs.castIron.AddBox(-hw+0.10, bedY-0.065, -hbd-0.02, hw-0.10, bedY-0.015, -hbd+0.03)
	bs.castIron.AddBox(-hw+0.10, bedY-0.065, hbd-0.03, hw-0.10, bedY-0.015, hbd+0.02)
	bs.castIron.AddBox(-hw+0.14, 0.22, -0.025, hw-0.14, 0.265, 0.025)

	// Long pine table bed with canvas/bisque rolling cloth draped across it.
	bs.pine.AddBox(-hw+0.04, bedY-0.025, -hbd+0.01, hw-0.04, bedY, hbd-0.01)
	bs.bisque.AddBox(-hw+0.08, bedY, -hbd+0.05, hw-0.08, bedY+0.008, hbd-0.05)

	// Twin cast-iron roller carriage cheeks at X = 0.
	cheekH := 0.34
	bs.castIron.AddBox(-0.11, bedY-0.04, -hbd-0.055, 0.11, bedY+cheekH, -hbd+0.015)
	bs.castIron.AddBox(-0.11, bedY-0.04, hbd-0.015, 0.11, bedY+cheekH, hbd+0.055)
	// Top tie bar & twin thickness-adjustment screw dials.
	bs.steel.AddCylinderBetween(
		[3]float64{0, bedY + cheekH - 0.03, -hbd - 0.03},
		[3]float64{0, bedY + cheekH - 0.03, hbd + 0.03},
		0.016, 0.016, 12, true, true,
	)
	for _, sz := range []float64{-hbd - 0.02, hbd + 0.02} {
		bs.steel.AddCylinder(0, bedY+cheekH, sz, 0.014, 0.014, 0.075, 10, true, true)
		bs.castIron.AddCylinder(0, bedY+cheekH+0.065, sz, 0.046, 0.046, 0.020, 14, true, true)
	}

	// Twin brushed-steel compression rollers (upper & lower).
	upperRollerY := bedY + 0.105
	lowerRollerY := bedY - 0.085
	bs.steel.AddCylinderBetween(
		[3]float64{0, upperRollerY, -hbd - 0.02},
		[3]float64{0, upperRollerY, hbd + 0.02},
		0.068, 0.068, 20, true, true,
	)
	bs.steel.AddCylinderBetween(
		[3]float64{0, lowerRollerY, -hbd - 0.02},
		[3]float64{0, lowerRollerY, hbd + 0.02},
		0.052, 0.052, 18, true, true,
	)

	// Large spoked cast-iron hand-crank wheel on the front (+Z) side of the roller shaft.
	wheelZ := hbd + 0.12
	wheelR := 0.28
	bs.steel.AddCylinderBetween(
		[3]float64{0, upperRollerY, hbd + 0.02},
		[3]float64{0, upperRollerY, wheelZ + 0.02},
		0.024, 0.024, 12, true, true,
	)
	bs.castIron.AddTorus([3]float64{0, upperRollerY, wheelZ}, wheelR, 0.020, 24, 8, math.Pi*0.5, 0, 0)
	bs.castIron.AddCylinderBetween(
		[3]float64{0, upperRollerY, wheelZ - 0.025},
		[3]float64{0, upperRollerY, wheelZ + 0.025},
		0.048, 0.048, 14, true, true,
	)
	crankAngle := rng.RangeF(0.2, 1.4)
	for i := range 5 {
		ang := crankAngle + float64(i)*2.0*math.Pi/5.0
		bs.castIron.AddCylinderBetween(
			[3]float64{0, upperRollerY, wheelZ},
			[3]float64{wheelR * math.Cos(ang), upperRollerY + wheelR*math.Sin(ang), wheelZ},
			0.013, 0.011, 8, true, true,
		)
	}
	// Wooden crank grip handle protruding from rim.
	hx := wheelR * math.Cos(crankAngle)
	hy := upperRollerY + wheelR*math.Sin(crankAngle)
	bs.pine.AddCylinderBetween(
		[3]float64{hx, hy, wheelZ},
		[3]float64{hx, hy, wheelZ + 0.13},
		0.018, 0.021, 10, true, true,
	)

	// Freshly rolled wet terracotta clay slab emerging onto the delivery side (+X).
	bs.terracotta.AddBox(-0.42, bedY+0.008, -hbd+0.12, 0.68, bedY+0.028, hbd-0.12)
	// Unrolled raw clay lump on the feed side (-X).
	bs.terracotta.AddBox(-0.84, bedY+0.008, -0.18, -0.56, bedY+0.10, 0.18)
	// Wooden thickness guide sticks & fettling knife on the delivery edge.
	bs.pine.AddBox(0.76, bedY+0.008, -hbd+0.08, 0.80, bedY+0.024, hbd-0.08)
	bs.steel.AddOrientedBox([3]float64{0.88, bedY + 0.012, 0.08}, 0.15, 0.006, 0.020, 0, rng.RangeF(-0.3, 0.3), 0)

	// Mounted studio task lamp over the roller carriage.
	ptryAddStudioLamp(
		bs,
		[3]float64{-0.06, bedY + cheekH, -hbd - 0.02},
		[3]float64{0.08, h - 0.10, -0.02},
		0.115,
	)
}

// -----------------------------------------------------------------------------
// 8. Pottery Studio ("pottery-studio") — Assembled Multi-Prop Diorama
// -----------------------------------------------------------------------------

func ptryBuildPotteryStudio(bs *ptryBuilderSet, w, d, h float64, rng *ptryRNG) {
	// Complete ceramic pottery studio combining timber/firebrick floor, wainscot
	// workshop walls, and all 7 hero props in a coherent artisan layout.
	hw, hd := w*0.5, d*0.5
	floorH := 0.08

	// Studio plank floor pad with firebrick kiln hearth corner (rear-right).
	bs.pine.AddBox(-hw, 0, -hd, hw, floorH, hd)
	bs.firebrick.AddBox(hw-2.65, 0.002, -hd+0.04, hw-0.04, floorH+0.012, -hd+2.45)

	// Rear & left low wainscot workshop walls with exposed pine timber framing.
	wallT := 0.14
	bs.firebrick.AddBox(-hw, floorH, -hd, hw, h*0.68, -hd+wallT)
	bs.pine.AddBox(-hw, floorH, -hd+wallT, hw, floorH+0.96, -hd+wallT+0.035)
	bs.pine.AddBox(-hw, h*0.68, -hd-0.02, hw, h*0.68+0.09, -hd+wallT+0.04)

	bs.firebrick.AddBox(-hw, floorH, -hd+wallT, -hw+wallT, h*0.68, hd)
	bs.pine.AddBox(-hw+wallT, floorH, -hd+wallT, -hw+wallT+0.035, floorH+0.96, hd)
	bs.pine.AddBox(-hw-0.02, h*0.68, -hd+wallT, -hw+wallT+0.04, h*0.68+0.09, hd)

	// Exposed timber ceiling beam across the rear wall with 2 pendant studio lamps.
	bs.pine.AddBox(-hw, h-0.18, -hd+0.45, hw, h, -hd+0.68)
	for _, lx := range []float64{-2.1, 1.8} {
		bs.steel.AddCylinder(lx, h-0.74, -hd+0.56, 0.010, 0.010, 0.56, 8, true, true)
		shadeProf := [][2]float64{
			{0.20, -0.14},
			{0.16, -0.08},
			{0.06, -0.02},
			{0.025, 0.01},
		}
		bs.castIron.AddLathe(lx, h-0.74, -hd+0.56, shadeProf, 16, false, true)
		bs.castIron.AddFacets(lx, h-0.74, -hd+0.56, [][2]float64{{0, -0.022}, {0.052, -0.026}, {0.151, -0.084}, {0.19, -0.14}, {0.20, -0.14}}, 16)
		bs.coilGlow.AddSphere([3]float64{lx, h - 0.82, -hd + 0.56}, 0.065, 0.075, 0.065, 8, 12)
	}

	// 1. Rear-right hearth: Ceramic Kiln.
	var kiln ptryBuilderSet
	ptryBuildCeramicKiln(&kiln, 1.40, 1.35, 1.92, rng)
	ptryAppendSet(bs, &kiln, [3]float64{hw - 1.35, floorH + 0.012, -hd + 1.25}, 0, -0.35, 0, 1.0)

	// 2. Rear-center wall: Tall Drying Rack loaded with ceramic ware.
	var rack ptryBuilderSet
	ptryBuildDryingRack(&rack, 1.85, 0.72, 2.08, rng)
	ptryAppendSet(bs, &rack, [3]float64{-0.25, floorH, -hd + 0.72}, 0, 0, 0, 1.0)

	// 3. Rear-left corner: Amphora & Vessel Display plinth.
	var display ptryBuilderSet
	ptryBuildAmphoraDisplay(&display, 1.80, 0.85, 1.78, rng)
	ptryAppendSet(bs, &display, [3]float64{-hw + 1.45, floorH, -hd + 0.88}, 0, 0.14, 0, 1.0)

	// 4. Center-left workspace: Potter's Kick-Wheel angled toward center.
	var wheel ptryBuilderSet
	ptryBuildPotterWheel(&wheel, 1.45, 1.10, 1.68, rng)
	ptryAppendSet(bs, &wheel, [3]float64{-1.95, floorH, 1.15}, 0, 0.42, 0, 1.0)

	// 5. Center island: Heavy Wedging Table.
	var wedging ptryBuilderSet
	ptryBuildWedgingTable(&wedging, 1.90, 0.96, 1.62, rng)
	ptryAppendSet(bs, &wedging, [3]float64{0.35, floorH, 0.65}, 0, -0.06, 0, 1.0)

	// 6. Front-right station: Glaze Mixing & Dipping Buckets.
	var glaze ptryBuilderSet
	ptryBuildGlazeBuckets(&glaze, 1.75, 1.05, 1.42, rng)
	ptryAppendSet(bs, &glaze, [3]float64{2.75, floorH, 1.55}, 0, -0.48, 0, 1.0)

	// 7. Left-wall side station: Clay Slab Roller.
	var roller ptryBuilderSet
	ptryBuildSlabRoller(&roller, 2.25, 1.05, 1.56, rng)
	ptryAppendSet(bs, &roller, [3]float64{-hw + 0.95, floorH, 1.85}, 0, math.Pi*0.5, 0, 1.0)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with ceramic pottery studio lighting
// -----------------------------------------------------------------------------

// BuildPotterySceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// pottery prop GLB asset under style-matched studio lighting.
func BuildPotterySceneDoc(glbRelPath string, report PotteryReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.4, radius*2.35)

	az := 0.52
	el := 0.25
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.10, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := ptryLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := ptryResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = ptryResolveStyle(DefaultPotteryStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.06)
	fogMaxOp := float32(0.30)

	modelID := "pottery_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    ptryRoundF32(camX),
			Y:    ptryRoundF32(camY),
			PosZ: ptryRoundF32(camZ),
			RotX: ptryRoundF32(camPitch),
			RotY: ptryRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "pottery_key_light",
			Name: "Pottery Studio Key Light",
			X:    ptryRoundF32(cx - dist*0.56),
			Y:    ptryRoundF32(cy + dist*1.06),
			PosZ: ptryRoundF32(cz + dist*0.56),
			RotX: -0.62,
			RotY: -0.58,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "kiln_warm_fill",
			Name: "Kiln Warm Fill Light",
			X:    ptryRoundF32(cx + spanX*0.70),
			Y:    ptryRoundF32(max(1.8, spanY*0.85)),
			PosZ: ptryRoundF32(cz - spanZ*0.52),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     ptryRoundF32(max(14.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Pottery " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Pottery - " + report.Type,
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

// BuildPotterySceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated pottery prop asset.
func BuildPotterySceneYAML(glbRelPath string, report PotteryReport) ([]byte, error) {
	doc := BuildPotterySceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate pottery scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode pottery scene: %w", err)
	}
	return raw, nil
}

func ptryLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(ptryClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func ptryRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
