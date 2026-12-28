package scenetemple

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

// Supported procedural retro coin laundromat prop presets for BuildLaundromat.
const (
	LaundromatTypeWasherBank       = "washer-bank"
	LaundromatTypeDryerStack       = "dryer-stack"
	LaundromatTypeFoldingTable     = "folding-table"
	LaundromatTypeLaundryCart      = "laundry-cart"
	LaundromatTypeDetergentVending = "detergent-vending"
	LaundromatTypeChangeMachine    = "change-machine"
	LaundromatTypeWaitingBench     = "waiting-bench"
	LaundromatTypeCoinLaundromat   = "coin-laundromat"
)

// Supported material and lighting styles for BuildLaundromat.
const (
	LaundromatStyleRetroMint      = "retro-mint"
	LaundromatStyleBrooklynChrome = "brooklyn-chrome"
	LaundromatStylePastelPeach    = "pastel-peach"
	LaundromatStyleMidnightNeon   = "midnight-neon"
)

// Defaults for procedural retro coin laundromat asset generation.
const (
	DefaultLaundromatType  = LaundromatTypeWasherBank
	DefaultLaundromatStyle = LaundromatStyleRetroMint
	DefaultLaundromatSeed  = int64(1)
)

// LaundromatTypes returns all 8 supported laundromat prop presets in canonical order.
func LaundromatTypes() []string {
	return []string{
		LaundromatTypeWasherBank,
		LaundromatTypeDryerStack,
		LaundromatTypeFoldingTable,
		LaundromatTypeLaundryCart,
		LaundromatTypeDetergentVending,
		LaundromatTypeChangeMachine,
		LaundromatTypeWaitingBench,
		LaundromatTypeCoinLaundromat,
	}
}

// LaundromatStyles returns all 4 supported laundromat styles in canonical order.
func LaundromatStyles() []string {
	return []string{
		LaundromatStyleRetroMint,
		LaundromatStyleBrooklynChrome,
		LaundromatStylePastelPeach,
		LaundromatStyleMidnightNeon,
	}
}

// LaundromatOptions configures procedural retro coin laundromat prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, clean UVs,
// outward unit normals, tangents, and multi-material PBR slots.
type LaundromatOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// LaundromatReport summarizes a generated procedural laundromat prop asset.
type LaundromatReport struct {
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

type lndmDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func lndmDefaultDims(preset string) (lndmDefaults, bool) {
	switch preset {
	case LaundromatTypeWasherBank:
		return lndmDefaults{Width: 2.25, Depth: 0.84, Height: 1.18}, true
	case LaundromatTypeDryerStack:
		return lndmDefaults{Width: 1.80, Depth: 0.96, Height: 2.15}, true
	case LaundromatTypeFoldingTable:
		return lndmDefaults{Width: 2.10, Depth: 0.92, Height: 0.90}, true
	case LaundromatTypeLaundryCart:
		return lndmDefaults{Width: 0.78, Depth: 0.56, Height: 1.72}, true
	case LaundromatTypeDetergentVending:
		return lndmDefaults{Width: 0.92, Depth: 0.44, Height: 1.76}, true
	case LaundromatTypeChangeMachine:
		return lndmDefaults{Width: 0.64, Depth: 0.48, Height: 1.56}, true
	case LaundromatTypeWaitingBench:
		return lndmDefaults{Width: 1.88, Depth: 0.64, Height: 0.84}, true
	case LaundromatTypeCoinLaundromat:
		return lndmDefaults{Width: 7.80, Depth: 6.00, Height: 3.25}, true
	default:
		return lndmDefaults{}, false
	}
}

type lndmStyleSpec struct {
	enamelRGB     [3]float32
	enamelRough   float32
	steelRGB      [3]float32
	steelRough    float32
	chromeRGB     [3]float32
	glassRGB      [3]float32
	terrazzoRGB   [3]float32
	fiberglassRGB [3]float32
	detPrimRGB    [3]float32
	detSecRGB     [3]float32
	rubberRGB     [3]float32
	drumRGB       [3]float32
	fluorRGB      [3]float32
	fluorGain     float32
	neonRGB       [3]float32
	neonGain      float32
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

func lndmResolveStyle(name string) (string, lndmStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultLaundromatStyle
	}
	switch s {
	case LaundromatStyleRetroMint:
		return s, lndmStyleSpec{
			enamelRGB:     [3]float32{0.62, 0.85, 0.78},
			enamelRough:   0.20,
			steelRGB:      [3]float32{0.78, 0.81, 0.83},
			steelRough:    0.26,
			chromeRGB:     [3]float32{0.92, 0.94, 0.96},
			glassRGB:      [3]float32{0.82, 0.93, 0.95},
			terrazzoRGB:   [3]float32{0.88, 0.86, 0.81},
			fiberglassRGB: [3]float32{0.91, 0.44, 0.34},
			detPrimRGB:    [3]float32{0.94, 0.42, 0.16},
			detSecRGB:     [3]float32{0.20, 0.56, 0.84},
			rubberRGB:     [3]float32{0.14, 0.15, 0.16},
			drumRGB:       [3]float32{0.34, 0.37, 0.40},
			fluorRGB:      [3]float32{0.90, 0.97, 1.00},
			fluorGain:     3.8,
			neonRGB:       [3]float32{1.00, 0.36, 0.22},
			neonGain:      4.8,
			skyZenith:     "#19282c",
			skyHorizon:    "#395458",
			skyGround:     "#172022",
			fogColor:      "#293d40",
			keyHex:        "#eefaff",
			fillHex:       "#ff9b78",
			ambientHex:    "#4a6366",
			keyIntensity:  2.35,
			fillIntensity: 1.05,
			ambientInt:    0.48,
			iblInt:        0.58,
			fogDensity:    0.0020,
		}, nil
	case LaundromatStyleBrooklynChrome:
		return s, lndmStyleSpec{
			enamelRGB:     [3]float32{0.28, 0.42, 0.58},
			enamelRough:   0.24,
			steelRGB:      [3]float32{0.80, 0.82, 0.85},
			steelRough:    0.22,
			chromeRGB:     [3]float32{0.95, 0.96, 0.98},
			glassRGB:      [3]float32{0.84, 0.90, 0.94},
			terrazzoRGB:   [3]float32{0.72, 0.73, 0.74},
			fiberglassRGB: [3]float32{0.86, 0.66, 0.18},
			detPrimRGB:    [3]float32{0.84, 0.22, 0.20},
			detSecRGB:     [3]float32{0.92, 0.76, 0.22},
			rubberRGB:     [3]float32{0.11, 0.12, 0.13},
			drumRGB:       [3]float32{0.30, 0.33, 0.37},
			fluorRGB:      [3]float32{0.92, 0.96, 1.00},
			fluorGain:     4.0,
			neonRGB:       [3]float32{1.00, 0.24, 0.18},
			neonGain:      5.0,
			skyZenith:     "#161c24",
			skyHorizon:    "#323d4a",
			skyGround:     "#13171d",
			fogColor:      "#232b34",
			keyHex:        "#f2f7ff",
			fillHex:       "#ff8068",
			ambientHex:    "#44505e",
			keyIntensity:  2.40,
			fillIntensity: 1.00,
			ambientInt:    0.45,
			iblInt:        0.64,
			fogDensity:    0.0022,
		}, nil
	case LaundromatStylePastelPeach:
		return s, lndmStyleSpec{
			enamelRGB:     [3]float32{0.95, 0.76, 0.66},
			enamelRough:   0.18,
			steelRGB:      [3]float32{0.83, 0.82, 0.80},
			steelRough:    0.25,
			chromeRGB:     [3]float32{0.94, 0.93, 0.91},
			glassRGB:      [3]float32{0.92, 0.95, 0.94},
			terrazzoRGB:   [3]float32{0.94, 0.91, 0.86},
			fiberglassRGB: [3]float32{0.26, 0.72, 0.74},
			detPrimRGB:    [3]float32{0.24, 0.70, 0.66},
			detSecRGB:     [3]float32{0.95, 0.54, 0.64},
			rubberRGB:     [3]float32{0.20, 0.18, 0.18},
			drumRGB:       [3]float32{0.40, 0.39, 0.40},
			fluorRGB:      [3]float32{1.00, 0.98, 0.94},
			fluorGain:     3.6,
			neonRGB:       [3]float32{1.00, 0.42, 0.68},
			neonGain:      4.6,
			skyZenith:     "#2e2324",
			skyHorizon:    "#5e4744",
			skyGround:     "#261d1c",
			fogColor:      "#453432",
			keyHex:        "#fff7ee",
			fillHex:       "#ff9ec4",
			ambientHex:    "#6e5854",
			keyIntensity:  2.30,
			fillIntensity: 1.10,
			ambientInt:    0.52,
			iblInt:        0.60,
			fogDensity:    0.0018,
		}, nil
	case LaundromatStyleMidnightNeon:
		return s, lndmStyleSpec{
			enamelRGB:     [3]float32{0.14, 0.30, 0.38},
			enamelRough:   0.22,
			steelRGB:      [3]float32{0.68, 0.74, 0.79},
			steelRough:    0.24,
			chromeRGB:     [3]float32{0.88, 0.92, 0.96},
			glassRGB:      [3]float32{0.72, 0.88, 0.96},
			terrazzoRGB:   [3]float32{0.34, 0.36, 0.40},
			fiberglassRGB: [3]float32{0.88, 0.24, 0.56},
			detPrimRGB:    [3]float32{0.96, 0.34, 0.46},
			detSecRGB:     [3]float32{0.18, 0.78, 0.86},
			rubberRGB:     [3]float32{0.08, 0.09, 0.11},
			drumRGB:       [3]float32{0.22, 0.26, 0.31},
			fluorRGB:      [3]float32{0.72, 0.96, 1.00},
			fluorGain:     4.4,
			neonRGB:       [3]float32{1.00, 0.28, 0.64},
			neonGain:      5.6,
			skyZenith:     "#090d16",
			skyHorizon:    "#172438",
			skyGround:     "#070a10",
			fogColor:      "#111b2a",
			keyHex:        "#c8f2ff",
			fillHex:       "#ff5aa8",
			ambientHex:    "#223348",
			keyIntensity:  1.95,
			fillIntensity: 1.35,
			ambientInt:    0.34,
			iblInt:        0.46,
			fogDensity:    0.0028,
		}, nil
	default:
		return "", lndmStyleSpec{}, fmt.Errorf("scene: unsupported laundromat style %q (want one of: %s)", name, strings.Join(LaundromatStyles(), ", "))
	}
}

type lndmResolvedOpts struct {
	preset  string
	style   string
	palette lndmStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims lndmDefaults
	seed    int64
}

func lndmIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func lndmResolveOptions(opts LaundromatOptions) (lndmResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultLaundromatType
	}
	defs, ok := lndmDefaultDims(preset)
	if !ok {
		return lndmResolvedOpts{}, fmt.Errorf("scene: unsupported laundromat type %q (want one of: %s)", opts.Type, strings.Join(LaundromatTypes(), ", "))
	}

	styleName, pal, err := lndmResolveStyle(opts.Style)
	if err != nil {
		return lndmResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !lndmIsPosFinite(w) {
		return lndmResolvedOpts{}, fmt.Errorf("scene: laundromat width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !lndmIsPosFinite(d) {
		return lndmResolvedOpts{}, fmt.Errorf("scene: laundromat depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !lndmIsPosFinite(h) {
		return lndmResolvedOpts{}, fmt.Errorf("scene: laundromat height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultLaundromatSeed
	}

	return lndmResolvedOpts{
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

// lndmRNG is a deterministic xorshift64* PRNG for laundromat prop generation.
type lndmRNG struct {
	state uint64
}

func lndmNewRNG(seed int64) *lndmRNG {
	s := uint64(seed) ^ 0x4c4e444d57415348
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &lndmRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *lndmRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *lndmRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *lndmRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

func (r *lndmRNG) IntN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// lndmMeshBuilder accumulates geometry for one PBR material slot.
type lndmMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type lndmBuilderSet struct {
	enamel      lndmMeshBuilder
	steel       lndmMeshBuilder
	chrome      lndmMeshBuilder
	glass       lndmMeshBuilder
	terrazzo    lndmMeshBuilder
	fiberglass  lndmMeshBuilder
	detPrimary  lndmMeshBuilder
	detSecond   lndmMeshBuilder
	rubber      lndmMeshBuilder
	drumInner   lndmMeshBuilder
	fluorescent lndmMeshBuilder
	neon        lndmMeshBuilder
}

func (bs *lndmBuilderSet) AllBuilders() []*lndmMeshBuilder {
	return []*lndmMeshBuilder{
		&bs.enamel,
		&bs.steel,
		&bs.chrome,
		&bs.glass,
		&bs.terrazzo,
		&bs.fiberglass,
		&bs.detPrimary,
		&bs.detSecond,
		&bs.rubber,
		&bs.drumInner,
		&bs.fluorescent,
		&bs.neon,
	}
}

func (bs *lndmBuilderSet) accentSlot(kind int) *lndmMeshBuilder {
	switch kind % 3 {
	case 0:
		return &bs.detPrimary
	case 1:
		return &bs.detSecond
	default:
		return &bs.fiberglass
	}
}

func lndmClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func lndmVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func lndmVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func lndmVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func lndmVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func lndmVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func lndmVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func lndmVecNorm(a [3]float64) [3]float64 {
	l := lndmVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func lndmToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func lndmRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func lndmPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *lndmMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := lndmVecSub(c, a)
	ac := lndmVecSub(d, a)
	cr := lndmVecCross(ab, ac)
	if lndmVecLen(cr) < 1e-12 {
		return
	}
	n := lndmVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := lndmToVec3(n)
	b.Pos = append(b.Pos, lndmToVec3(a), lndmToVec3(c), lndmToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		lndmPlanarUV(a, n, uvScale),
		lndmPlanarUV(c, n, uvScale),
		lndmPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *lndmMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := lndmVecSub(c, a)
	ad := lndmVecSub(e, a)
	cr := lndmVecCross(ab, ad)
	if lndmVecLen(cr) < 1e-12 {
		cr = lndmVecCross(lndmVecSub(d, c), lndmVecSub(e, c))
		if lndmVecLen(cr) < 1e-12 {
			return
		}
	}
	n := lndmVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := lndmToVec3(n)
	b.Pos = append(b.Pos, lndmToVec3(a), lndmToVec3(c), lndmToVec3(d), lndmToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		lndmPlanarUV(a, n, uvScale),
		lndmPlanarUV(c, n, uvScale),
		lndmPlanarUV(d, n, uvScale),
		lndmPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *lndmMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *lndmMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return lndmVecAdd(center, lndmRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *lndmMeshBuilder) AddBeamBetween(a, c [3]float64, width, thickness float64) {
	dir := lndmVecSub(c, a)
	length := lndmVecLen(dir)
	if length < 1e-6 || width < 1e-6 || thickness < 1e-6 {
		return
	}
	axis := lndmVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(lndmVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := lndmVecNorm(lndmVecCross(ref, axis))
	vAxis := lndmVecNorm(lndmVecCross(axis, uAxis))

	hu, hv := width*0.5, thickness*0.5
	pt := func(base [3]float64, su, sv float64) [3]float64 {
		return lndmVecAdd(base, lndmVecAdd(lndmVecScale(uAxis, su*hu), lndmVecScale(vAxis, sv*hv)))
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

func (b *lndmMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

		n0 := lndmVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := lndmVecNorm([3]float64{c1 * nr, ny, s1 * nr})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		v0 := float32(0)
		v1 := float32(height)

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, lndmToVec3(p00), lndmToVec3(p01), lndmToVec3(p11), lndmToVec3(p10))
			b.Nrm = append(b.Nrm, lndmToVec3(n0), lndmToVec3(n0), lndmToVec3(n1), lndmToVec3(n1))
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

func (b *lndmMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	dir := lndmVecSub(c, a)
	length := lndmVecLen(dir)
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := lndmVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(lndmVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := lndmVecNorm(lndmVecCross(ref, axis))
	vAxis := lndmVecNorm(lndmVecCross(axis, uAxis))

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
		return lndmVecAdd(base, lndmVecAdd(lndmVecScale(uAxis, r*ca), lndmVecScale(vAxis, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := lndmVecAdd(lndmVecScale(uAxis, ca*nr), lndmVecScale(vAxis, sa*nr))
		return lndmVecNorm(lndmVecAdd(radial, lndmVecScale(axis, na)))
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
			b.Pos = append(b.Pos, lndmToVec3(p00), lndmToVec3(p10), lndmToVec3(p11), lndmToVec3(p01))
			b.Nrm = append(b.Nrm, lndmToVec3(n0), lndmToVec3(n1), lndmToVec3(n1), lndmToVec3(n0))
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

func (b *lndmMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return lndmVecNorm([3]float64{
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
				b.Pos = append(b.Pos, lndmToVec3(p00), lndmToVec3(p01), lndmToVec3(p11), lndmToVec3(p10))
				b.Nrm = append(b.Nrm,
					lndmToVec3(nrm(phi0, th0)),
					lndmToVec3(nrm(phi0, th1)),
					lndmToVec3(nrm(phi1, th1)),
					lndmToVec3(nrm(phi1, th0)),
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

func (b *lndmMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := lndmVecAdd(center, lndmRotEuler(lp, rx, ry, rz))
		n := lndmVecNorm(lndmRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, lndmToVec3(p00), lndmToVec3(p01), lndmToVec3(p11), lndmToVec3(p10))
			b.Nrm = append(b.Nrm, lndmToVec3(n00), lndmToVec3(n01), lndmToVec3(n11), lndmToVec3(n10))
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

// addPortholeDome builds a curved translucent lens dome centered at (cx, cy, cz)
// bulging along +Z by depth.
func (b *lndmMeshBuilder) addPortholeDome(cx, cy, cz, radius, depth float64, rings, slices int) {
	if rings < 2 || slices < 6 || radius <= 1e-6 || depth <= 1e-6 {
		return
	}
	pt := func(phi, th float64) [3]float64 {
		sp, cp := math.Sin(phi), math.Cos(phi)
		return [3]float64{
			cx + radius*sp*math.Cos(th),
			cy + radius*sp*math.Sin(th),
			cz + depth*cp,
		}
	}
	nrm := func(phi, th float64) [3]float64 {
		sp, cp := math.Sin(phi), math.Cos(phi)
		return lndmVecNorm([3]float64{
			(sp * math.Cos(th)) / max(1e-6, radius),
			(sp * math.Sin(th)) / max(1e-6, radius),
			cp / max(1e-6, depth),
		})
	}
	for i := range rings {
		phi0 := (math.Pi * 0.5) * float64(i) / float64(rings)
		phi1 := (math.Pi * 0.5) * float64(i+1) / float64(rings)
		v0 := float32(float64(i) / float64(rings))
		v1 := float32(float64(i+1) / float64(rings))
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
				b.AddTri(p00, p10, p11, 1.0)
			} else {
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos, lndmToVec3(p00), lndmToVec3(p10), lndmToVec3(p11), lndmToVec3(p01))
				b.Nrm = append(b.Nrm,
					lndmToVec3(nrm(phi0, th0)),
					lndmToVec3(nrm(phi1, th0)),
					lndmToVec3(nrm(phi1, th1)),
					lndmToVec3(nrm(phi0, th1)),
				)
				b.Uv = append(b.Uv,
					math3d.Vec2{X: u0, Y: v0},
					math3d.Vec2{X: u0, Y: v1},
					math3d.Vec2{X: u1, Y: v1},
					math3d.Vec2{X: u1, Y: v0},
				)
				b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
			}
		}
	}
}

func (b *lndmMeshBuilder) AddLathe(cx, y0, cz float64, profile [][2]float64, segs int, capBot, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for k := 0; k < len(profile)-1; k++ {
		r0, h0 := profile[k][0], profile[k][1]
		r1, h1 := profile[k+1][0], profile[k+1][1]
		dh := h1 - h0
		dr := r0 - r1
		slopeLen := math.Sqrt(dh*dh + dr*dr)
		if slopeLen < 1e-7 {
			continue
		}
		ny := dr / slopeLen
		nr := dh / slopeLen
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p00 := [3]float64{cx + r0*c0, y0 + h0, cz + r0*s0}
			p10 := [3]float64{cx + r0*c1, y0 + h0, cz + r0*s1}
			p11 := [3]float64{cx + r1*c1, y0 + h1, cz + r1*s1}
			p01 := [3]float64{cx + r1*c0, y0 + h1, cz + r1*s0}

			n0 := lndmVecNorm([3]float64{c0 * nr, ny, s0 * nr})
			n1 := lndmVecNorm([3]float64{c1 * nr, ny, s1 * nr})
			u0 := float32(float64(i) / float64(segs))
			u1 := float32(float64(i+1) / float64(segs))

			if r0 > 1e-6 && r1 > 1e-6 {
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos, lndmToVec3(p00), lndmToVec3(p01), lndmToVec3(p11), lndmToVec3(p10))
				b.Nrm = append(b.Nrm, lndmToVec3(n0), lndmToVec3(n0), lndmToVec3(n1), lndmToVec3(n1))
				b.Uv = append(b.Uv,
					math3d.Vec2{X: u0, Y: float32(h0)},
					math3d.Vec2{X: u0, Y: float32(h1)},
					math3d.Vec2{X: u1, Y: float32(h1)},
					math3d.Vec2{X: u1, Y: float32(h0)},
				)
				b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
			} else if r0 > 1e-6 {
				b.AddTri(p00, p01, p10, 1.0)
			} else if r1 > 1e-6 {
				b.AddTri(p00, p01, p11, 1.0)
			}
		}
	}
	if capBot && profile[0][0] > 1e-6 {
		r0, h0 := profile[0][0], profile[0][1]
		center := [3]float64{cx, y0 + h0, cz}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + r0*math.Cos(a0), y0 + h0, cz + r0*math.Sin(a0)}
			p1 := [3]float64{cx + r0*math.Cos(a1), y0 + h0, cz + r0*math.Sin(a1)}
			b.AddTri(center, p0, p1, 1.0)
		}
	}
	last := profile[len(profile)-1]
	if capTop && last[0] > 1e-6 {
		r1, h1 := last[0], last[1]
		center := [3]float64{cx, y0 + h1, cz}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + r1*math.Cos(a0), y0 + h1, cz + r1*math.Sin(a0)}
			p1 := [3]float64{cx + r1*math.Cos(a1), y0 + h1, cz + r1*math.Sin(a1)}
			b.AddTri(center, p1, p0, 1.0)
		}
	}
}

func (b *lndmMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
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
		nn := lndmVecNorm([3]float64{
			float64(n.X) * invSX,
			float64(n.Y) * invSY,
			float64(n.Z) * invSZ,
		})
		b.Nrm[i] = lndmToVec3(nn)
	}
}

func lndmSetBoundsY(bs *lndmBuilderSet) (float64, float64) {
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

func lndmAppendBuilder(dst, src *lndmMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	base := uint32(len(dst.Pos))
	for i := range src.Pos {
		p := [3]float64{float64(src.Pos[i].X) * scale, float64(src.Pos[i].Y) * scale, float64(src.Pos[i].Z) * scale}
		rp := lndmVecAdd(offset, lndmRotEuler(p, rx, ry, rz))
		n := [3]float64{float64(src.Nrm[i].X), float64(src.Nrm[i].Y), float64(src.Nrm[i].Z)}
		rn := lndmVecNorm(lndmRotEuler(n, rx, ry, rz))
		dst.Pos = append(dst.Pos, lndmToVec3(rp))
		dst.Nrm = append(dst.Nrm, lndmToVec3(rn))
		dst.Uv = append(dst.Uv, src.Uv[i])
	}
	for _, ix := range src.Idx {
		dst.Idx = append(dst.Idx, base+ix)
	}
}

func lndmAppendSet(dst, src *lndmBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dAll := dst.AllBuilders()
	sAll := src.AllBuilders()
	for i := range dAll {
		lndmAppendBuilder(dAll[i], sAll[i], offset, rx, ry, rz, scale)
	}
}

// -----------------------------------------------------------------------------
// Reusable laundromat sub-props (porthole doors, detergent boxes, folded towels)
// -----------------------------------------------------------------------------

// lndmAddPortholeDoor builds a commercial front-load circular porthole door
// centered at (cx, cy, faceZ) facing +Z: recessed dark drum cavity, tumbling
// paddles, brushed stainless outer bezel, dark rubber gasket, heavy hinge &
// latch handle, and curved translucent porthole glass dome.
func lndmAddPortholeDoor(bs *lndmBuilderSet, cx, cy, faceZ, outerR float64, paddleAngle float64) {
	innerR := outerR * 0.72
	// Recessed drum interior cavity & perforated backplate.
	bs.drumInner.AddCylinderBetween(
		[3]float64{cx, cy, faceZ - 0.14},
		[3]float64{cx, cy, faceZ + 0.005},
		innerR*0.98, innerR*0.98, 20, true, false,
	)
	// 3 stainless steel lifter paddles visible inside the drum.
	for i := range 3 {
		ang := paddleAngle + 2.0*math.Pi*float64(i)/3.0
		px := cx + math.Cos(ang)*(innerR*0.72)
		py := cy + math.Sin(ang)*(innerR*0.72)
		bs.steel.AddOrientedBox([3]float64{px, py, faceZ - 0.06}, [3]float64{0.032, 0.022, 0.11}, 0, 0, ang)
	}
	// Dark rubber door gasket ring.
	bs.rubber.AddTorus([3]float64{cx, cy, faceZ + 0.008}, innerR*1.04, outerR*0.06, 22, 8, math.Pi*0.5, 0, 0)
	// Brushed stainless outer porthole bezel ring.
	bs.steel.AddTorus([3]float64{cx, cy, faceZ + 0.022}, outerR*0.88, outerR*0.13, 24, 10, math.Pi*0.5, 0, 0)
	// Polished chrome outer trim ring.
	bs.chrome.AddTorus([3]float64{cx, cy, faceZ + 0.032}, outerR*0.96, outerR*0.032, 24, 8, math.Pi*0.5, 0, 0)
	// Curved translucent porthole glass dome bulging gently forward.
	bs.glass.addPortholeDome(cx, cy, faceZ+0.014, innerR*1.02, outerR*0.24, 6, 20)
	// Heavy left-side stainless hinge block.
	bs.chrome.AddBox(cx-outerR-0.026, cy-0.055, faceZ, cx-outerR+0.022, cy+0.055, faceZ+0.044)
	bs.rubber.AddBox(cx-outerR-0.018, cy-0.042, faceZ+0.040, cx-outerR+0.012, cy+0.042, faceZ+0.052)
	// Right-side chrome latch handle & grip bar.
	hx := cx + outerR*0.95
	bs.chrome.AddBox(hx-0.018, cy-0.065, faceZ+0.020, hx+0.024, cy+0.065, faceZ+0.048)
	bs.chrome.AddCylinderBetween(
		[3]float64{hx + 0.016, cy - 0.052, faceZ + 0.062},
		[3]float64{hx + 0.016, cy + 0.052, faceZ + 0.062},
		0.011, 0.011, 10, true, true,
	)
	bs.chrome.AddBox(hx-0.004, cy-0.056, faceZ+0.044, hx+0.022, cy-0.040, faceZ+0.064)
	bs.chrome.AddBox(hx-0.004, cy+0.040, faceZ+0.044, hx+0.022, cy+0.056, faceZ+0.064)
}

// lndmAddCoinSlide builds a classic commercial quarter coin-slide mechanism on
// a front-facing (+Z) control deck.
func lndmAddCoinSlide(bs *lndmBuilderSet, cx, cy, faceZ float64) {
	bs.steel.AddBox(cx-0.045, cy-0.052, faceZ, cx+0.045, cy+0.052, faceZ+0.022)
	// Coin slide push handle & quarter slots.
	bs.chrome.AddBox(cx-0.028, cy-0.016, faceZ+0.022, cx+0.028, cy+0.024, faceZ+0.062)
	bs.rubber.AddBox(cx-0.022, cy+0.024, faceZ+0.030, cx+0.022, cy+0.034, faceZ+0.056)
	// Coin return bezel below.
	bs.drumInner.AddBox(cx-0.018, cy-0.044, faceZ+0.016, cx+0.018, cy-0.024, faceZ+0.026)
}

// lndmAddDetergentBox places a retro painted cardboard detergent box resting on y0.
func lndmAddDetergentBox(bs *lndmBuilderSet, cx, y0, cz, bw, bh, bd, yaw float64, primary bool) {
	slot := &bs.detPrimary
	stripe := &bs.detSecond
	if !primary {
		slot = &bs.detSecond
		stripe = &bs.detPrimary
	}
	slot.AddOrientedBox([3]float64{cx, y0 + bh*0.5, cz}, [3]float64{bw, bh, bd}, 0, yaw, 0)
	// Contrasting retro label band across the middle of the box.
	stripe.AddOrientedBox([3]float64{cx, y0 + bh*0.54, cz}, [3]float64{bw * 1.02, bh * 0.24, bd * 1.03}, 0, yaw, 0)
	// White/terrazzo cardboard top flap seal.
	bs.terrazzo.AddOrientedBox([3]float64{cx, y0 + bh + 0.003, cz}, [3]float64{bw * 0.94, 0.006, bd * 0.92}, 0, yaw, 0)
}

// lndmAddSoftenerBottle places a molded plastic liquid fabric softener bottle resting on y0.
func lndmAddSoftenerBottle(bs *lndmBuilderSet, cx, y0, cz, r, h float64, kind int) {
	slot := bs.accentSlot(kind)
	slot.AddLathe(cx, y0, cz, [][2]float64{
		{r * 0.84, 0},
		{r * 1.00, h * 0.14},
		{r * 0.98, h * 0.64},
		{r * 0.56, h * 0.80},
		{r * 0.36, h * 0.86},
	}, 14, true, true)
	// Measuring cap.
	bs.terrazzo.AddCylinder(cx, y0+h*0.84, cz, r*0.42, r*0.38, h*0.16, 12, true, true)
	// Side handle loop.
	slot.AddBox(cx+r*0.72, y0+h*0.30, cz-r*0.18, cx+r*1.12, y0+h*0.68, cz+r*0.18)
}

// lndmAddFoldedTowelStack builds a neat stack of folded cotton towels resting on y0.
func lndmAddFoldedTowelStack(bs *lndmBuilderSet, cx, y0, cz, tw, td float64, count int, yaw float64, rng *lndmRNG) {
	layerH := 0.038
	curY := y0
	for i := range count {
		slot := bs.accentSlot(i)
		if i%3 == 2 {
			slot = &bs.enamel
		}
		jitYaw := yaw + rng.RangeF(-0.06, 0.06)
		jitX := cx + rng.RangeF(-0.008, 0.008)
		jitZ := cz + rng.RangeF(-0.008, 0.008)
		slot.AddOrientedBox(
			[3]float64{jitX, curY + layerH*0.5, jitZ},
			[3]float64{tw * rng.RangeF(0.95, 1.02), layerH * 0.92, td * rng.RangeF(0.95, 1.02)},
			0, jitYaw, 0,
		)
		curY += layerH
	}
}

// lndmAddCasterWheel builds a swivel rubber caster wheel with chrome fork resting on y = 0.
func lndmAddCasterWheel(bs *lndmBuilderSet, cx, cz, wheelR, forkTopY float64, swivelYaw float64) {
	axleY := wheelR
	// Rubber wheel cylinder oriented horizontally along local X.
	wHalf := wheelR * 0.34
	a := lndmVecAdd([3]float64{cx, axleY, cz}, lndmRotEuler([3]float64{-wHalf, 0, 0}, 0, swivelYaw, 0))
	c := lndmVecAdd([3]float64{cx, axleY, cz}, lndmRotEuler([3]float64{wHalf, 0, 0}, 0, swivelYaw, 0))
	bs.rubber.AddCylinderBetween(a, c, wheelR, wheelR, 14, true, true)
	// Chrome axle hub cap.
	aHub := lndmVecAdd([3]float64{cx, axleY, cz}, lndmRotEuler([3]float64{-wHalf - 0.006, 0, 0}, 0, swivelYaw, 0))
	cHub := lndmVecAdd([3]float64{cx, axleY, cz}, lndmRotEuler([3]float64{wHalf + 0.006, 0, 0}, 0, swivelYaw, 0))
	bs.chrome.AddCylinderBetween(aHub, cHub, wheelR*0.36, wheelR*0.36, 10, true, true)
	// Twin chrome caster fork arms & swivel stem.
	for _, s := range []float64{-1, 1} {
		armBot := lndmVecAdd([3]float64{cx, axleY, cz}, lndmRotEuler([3]float64{s * (wHalf + 0.008), 0, 0}, 0, swivelYaw, 0))
		armTop := lndmVecAdd([3]float64{cx, forkTopY - 0.018, cz}, lndmRotEuler([3]float64{s * (wHalf + 0.008), 0, 0}, 0, swivelYaw, 0))
		bs.chrome.AddBeamBetween(armBot, armTop, 0.012, 0.016)
	}
	bs.chrome.AddCylinder(cx, forkTopY-0.024, cz, 0.022, 0.022, 0.024, 10, true, true)
}

// -----------------------------------------------------------------------------
// BuildLaundromat: Public entry point
// -----------------------------------------------------------------------------

// BuildLaundromat generates a deterministic procedural retro coin laundromat
// prop asset aligned flush to y = 0 with clean UVs, outward unit normals,
// tangents, and multi-material PBR slots.
func BuildLaundromat(opts LaundromatOptions) (*scenemodel.Built, LaundromatReport, error) {
	norm, err := lndmResolveOptions(opts)
	if err != nil {
		return nil, LaundromatReport{}, err
	}

	rng := lndmNewRNG(norm.seed)
	var bs lndmBuilderSet

	switch norm.preset {
	case LaundromatTypeWasherBank:
		lndmBuildWasherBank(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case LaundromatTypeDryerStack:
		lndmBuildDryerStack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case LaundromatTypeFoldingTable:
		lndmBuildFoldingTable(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case LaundromatTypeLaundryCart:
		lndmBuildLaundryCart(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case LaundromatTypeDetergentVending:
		lndmBuildDetergentVending(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case LaundromatTypeChangeMachine:
		lndmBuildChangeMachine(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case LaundromatTypeWaitingBench:
		lndmBuildWaitingBench(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case LaundromatTypeCoinLaundromat:
		lndmBuildCoinLaundromat(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := lndmSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type lndmSlot struct {
		name         string
		builder      *lndmMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []lndmSlot{
		{
			name:      "enamel_cabinet",
			builder:   &bs.enamel,
			color:     math3d.Vec4{X: pal.enamelRGB[0], Y: pal.enamelRGB[1], Z: pal.enamelRGB[2], W: 1.0},
			roughness: pal.enamelRough,
			metallic:  0.08,
		},
		{
			name:      "brushed_stainless",
			builder:   &bs.steel,
			color:     math3d.Vec4{X: pal.steelRGB[0], Y: pal.steelRGB[1], Z: pal.steelRGB[2], W: 1.0},
			roughness: pal.steelRough,
			metallic:  0.92,
		},
		{
			name:      "polished_chrome",
			builder:   &bs.chrome,
			color:     math3d.Vec4{X: pal.chromeRGB[0], Y: pal.chromeRGB[1], Z: pal.chromeRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.98,
		},
		{
			name:         "porthole_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.34},
			roughness:    0.05,
			metallic:     0.06,
			transmission: 0.84,
			ior:          1.50,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "terrazzo_stone",
			builder:   &bs.terrazzo,
			color:     math3d.Vec4{X: pal.terrazzoRGB[0], Y: pal.terrazzoRGB[1], Z: pal.terrazzoRGB[2], W: 1.0},
			roughness: 0.28,
			metallic:  0.02,
		},
		{
			name:      "molded_fiberglass",
			builder:   &bs.fiberglass,
			color:     math3d.Vec4{X: pal.fiberglassRGB[0], Y: pal.fiberglassRGB[1], Z: pal.fiberglassRGB[2], W: 1.0},
			roughness: 0.26,
			metallic:  0.03,
		},
		{
			name:      "detergent_primary",
			builder:   &bs.detPrimary,
			color:     math3d.Vec4{X: pal.detPrimRGB[0], Y: pal.detPrimRGB[1], Z: pal.detPrimRGB[2], W: 1.0},
			roughness: 0.62,
			metallic:  0.00,
		},
		{
			name:      "detergent_secondary",
			builder:   &bs.detSecond,
			color:     math3d.Vec4{X: pal.detSecRGB[0], Y: pal.detSecRGB[1], Z: pal.detSecRGB[2], W: 1.0},
			roughness: 0.68,
			metallic:  0.00,
		},
		{
			name:      "dark_rubber",
			builder:   &bs.rubber,
			color:     math3d.Vec4{X: pal.rubberRGB[0], Y: pal.rubberRGB[1], Z: pal.rubberRGB[2], W: 1.0},
			roughness: 0.82,
			metallic:  0.02,
		},
		{
			name:      "drum_interior",
			builder:   &bs.drumInner,
			color:     math3d.Vec4{X: pal.drumRGB[0], Y: pal.drumRGB[1], Z: pal.drumRGB[2], W: 1.0},
			roughness: 0.42,
			metallic:  0.78,
		},
		{
			name:      "fluorescent_tube",
			builder:   &bs.fluorescent,
			color:     math3d.Vec4{X: pal.fluorRGB[0], Y: pal.fluorRGB[1], Z: pal.fluorRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.fluorRGB[0] * pal.fluorGain,
				Y: pal.fluorRGB[1] * pal.fluorGain,
				Z: pal.fluorRGB[2] * pal.fluorGain,
			},
		},
		{
			name:      "neon_sign",
			builder:   &bs.neon,
			color:     math3d.Vec4{X: pal.neonRGB[0], Y: pal.neonRGB[1], Z: pal.neonRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.neonRGB[0] * pal.neonGain,
				Y: pal.neonRGB[1] * pal.neonGain,
				Z: pal.neonRGB[2] * pal.neonGain,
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
			return nil, LaundromatReport{}, fmt.Errorf("scene: laundromat %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, LaundromatReport{}, fmt.Errorf("scene: laundromat %q produced no geometry", norm.preset)
	}

	nodeName := "laundromat_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, LaundromatReport{}, err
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

	report := LaundromatReport{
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
// 1. washer-bank: Row of 3 commercial front-load coin washers on terrazzo plinth
// -----------------------------------------------------------------------------

func lndmBuildWasherBank(bs *lndmBuilderSet, w, d, h float64, rng *lndmRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := 0.14
	bodyTop := h - 0.18
	count := 3
	gap := 0.03
	unitW := (w - 0.08 - float64(count-1)*gap) / float64(count)

	// Terrazzo & rubber-trimmed machine plinth with recessed kickplate.
	bs.terrazzo.AddBox(-hw, 0, -hd+0.02, hw, plinthH, hd-0.02)
	bs.rubber.AddBox(-hw+0.02, 0, hd-0.05, hw-0.02, plinthH-0.02, hd-0.01)
	bs.steel.AddBox(-hw, plinthH-0.018, hd-0.025, hw, plinthH+0.004, hd-0.012)

	// Rear stainless utility chase & supply manifold.
	bs.steel.AddBox(-hw, plinthH, -hd, hw, h-0.02, -hd+0.12)
	// Overhead cool-white fluorescent strip illuminating the washer controls.
	bs.steel.AddBox(-hw+0.04, h-0.05, -hd+0.06, hw-0.04, h, -hd+0.20)
	bs.fluorescent.AddCylinderBetween(
		[3]float64{-hw + 0.12, h - 0.058, -hd + 0.14},
		[3]float64{hw - 0.12, h - 0.058, -hd + 0.14},
		0.016, 0.016, 10, true, true,
	)

	for i := range count {
		ux0 := -hw + 0.04 + float64(i)*(unitW+gap)
		ux1 := ux0 + unitW
		ucx := 0.5 * (ux0 + ux1)
		faceZ := hd - 0.04

		// Main glossy enamel washer cabinet.
		bs.enamel.AddBox(ux0, plinthH, -hd+0.12, ux1, bodyTop, faceZ)
		// Top brushed stainless work deck & chrome edge rail.
		bs.steel.AddBox(ux0-0.004, bodyTop, -hd+0.11, ux1+0.004, bodyTop+0.024, faceZ+0.008)
		// Angled upper stainless control console backsplash.
		bs.enamel.AddBox(ux0, bodyTop+0.024, -hd+0.12, ux1, h-0.05, -hd+0.26)
		bs.steel.AddOrientedBox(
			[3]float64{ucx, bodyTop + 0.085, -hd + 0.27},
			[3]float64{unitW - 0.02, 0.12, 0.024},
			-0.22, 0, 0,
		)

		// Top-left recessed soap/bleach hopper drawer.
		bs.steel.AddBox(ux0+0.04, bodyTop-0.13, faceZ-0.004, ux0+0.23, bodyTop-0.03, faceZ+0.016)
		bs.chrome.AddBox(ux0+0.08, bodyTop-0.095, faceZ+0.016, ux0+0.19, bodyTop-0.072, faceZ+0.032)

		// Coin slide mechanism & cycle selector dial on upper-right fascia.
		lndmAddCoinSlide(bs, ux1-0.12, bodyTop-0.08, faceZ)
		bs.rubber.AddCylinderBetween(
			[3]float64{ucx - 0.03, bodyTop - 0.08, faceZ},
			[3]float64{ucx - 0.03, bodyTop - 0.08, faceZ + 0.028},
			0.034, 0.028, 14, true, true,
		)
		bs.chrome.AddBox(ucx-0.036, bodyTop-0.086, faceZ+0.026, ucx-0.024, bodyTop-0.058, faceZ+0.038)

		// Glowing cycle status LEDs (running washer glows neon, idle glows fluorescent).
		ledY := bodyTop - 0.06
		for k := range 3 {
			lx := ucx + 0.055 + float64(k)*0.028
			if (i+k)%2 == 0 {
				bs.neon.AddSphere([3]float64{lx, ledY, faceZ + 0.008}, 0.008, 0.008, 0.008, 5, 8)
			} else {
				bs.fluorescent.AddSphere([3]float64{lx, ledY, faceZ + 0.008}, 0.008, 0.008, 0.008, 5, 8)
			}
		}

		// Circular front-load porthole door with curved glass & drum interior.
		portholeY := plinthH + (bodyTop-plinthH)*0.44
		portholeR := min(unitW*0.37, (bodyTop-plinthH)*0.33)
		lndmAddPortholeDoor(bs, ucx, portholeY, faceZ, portholeR, rng.RangeF(0, 2*math.Pi))

		// Lower stainless service kick panel with recessed ventilation slots.
		bs.steel.AddBox(ux0+0.03, plinthH+0.02, faceZ-0.004, ux1-0.03, plinthH+0.11, faceZ+0.010)
		for v := range 4 {
			vx := ux0 + 0.09 + float64(v)*(unitW-0.18)/3.0
			bs.drumInner.AddBox(vx-0.03, plinthH+0.05, faceZ+0.008, vx+0.03, plinthH+0.072, faceZ+0.014)
		}
	}

	// Place a retro detergent box & fabric softener bottle on top of the washer bank.
	lndmAddDetergentBox(bs, -hw+0.34, bodyTop+0.024, 0.05, 0.19, 0.24, 0.09, rng.RangeF(-0.14, 0.14), true)
	lndmAddSoftenerBottle(bs, hw-0.36, bodyTop+0.024, 0.08, 0.055, 0.25, rng.IntN(3))
}

// -----------------------------------------------------------------------------
// 2. dryer-stack: Double-stacked commercial tumbler dryers (2x2 stack)
// -----------------------------------------------------------------------------

func lndmBuildDryerStack(bs *lndmBuilderSet, w, d, h float64, rng *lndmRNG) {
	hw, hd := w*0.5, d*0.5
	cols := 2
	colGap := 0.03
	colW := (w - 0.04 - float64(cols-1)*colGap) / float64(cols)
	baseH := 0.12
	topDeckY := h - 0.16
	faceZ := hd - 0.03

	// Heavy steel floor base frame.
	bs.drumInner.AddBox(-hw, 0, -hd+0.04, hw, baseH, faceZ-0.02)
	bs.steel.AddBox(-hw, 0, faceZ-0.02, hw, baseH, faceZ+0.005)

	// Overhead exhaust manifold plenum & cool-white fluorescent valence.
	bs.steel.AddBox(-hw, topDeckY, -hd+0.04, hw, topDeckY+0.08, faceZ-0.02)
	bs.fluorescent.AddCylinderBetween(
		[3]float64{-hw + 0.14, topDeckY + 0.02, faceZ + 0.018},
		[3]float64{hw - 0.14, topDeckY + 0.02, faceZ + 0.018},
		0.015, 0.015, 10, true, true,
	)

	midConsoleY := baseH + (topDeckY-baseH)*0.50
	consoleH := 0.18

	for c := range cols {
		cx0 := -hw + 0.02 + float64(c)*(colW+colGap)
		cx1 := cx0 + colW
		ccx := 0.5 * (cx0 + cx1)

		// Full-height enameled side/main cabinet housing.
		bs.enamel.AddBox(cx0, baseH, -hd+0.04, cx1, topDeckY, faceZ)
		// Brushed stainless front fascia trim frames around upper & lower drums.
		bs.steel.AddBox(cx0+0.02, baseH+0.02, faceZ-0.002, cx1-0.02, midConsoleY-consoleH*0.5-0.01, faceZ+0.010)
		bs.steel.AddBox(cx0+0.02, midConsoleY+consoleH*0.5+0.01, faceZ-0.002, cx1-0.02, topDeckY-0.02, faceZ+0.010)

		// Central horizontal coin & temperature control console between tiers.
		bs.enamel.AddBox(cx0+0.01, midConsoleY-consoleH*0.5, faceZ-0.002, cx1-0.01, midConsoleY+consoleH*0.5, faceZ+0.024)
		lndmAddCoinSlide(bs, ccx-colW*0.24, midConsoleY, faceZ+0.024)
		lndmAddCoinSlide(bs, ccx+colW*0.24, midConsoleY, faceZ+0.024)

		// Temperature selector buttons & glowing neon heat indicator lights.
		for k, dy := range []float64{-0.036, 0.0, 0.036} {
			bs.rubber.AddBox(ccx-0.042, midConsoleY+dy-0.011, faceZ+0.022, ccx-0.008, midConsoleY+dy+0.011, faceZ+0.036)
			if k == 0 {
				bs.neon.AddSphere([3]float64{ccx + 0.024, midConsoleY + dy, faceZ + 0.028}, 0.009, 0.009, 0.009, 5, 8)
			} else {
				bs.fluorescent.AddSphere([3]float64{ccx + 0.024, midConsoleY + dy, faceZ + 0.028}, 0.009, 0.009, 0.009, 5, 8)
			}
		}

		// Lower tumbler porthole door + lower lint trap drawer.
		lintH := 0.14
		bs.enamel.AddBox(cx0+0.04, baseH+0.03, faceZ+0.008, cx1-0.04, baseH+lintH, faceZ+0.024)
		bs.chrome.AddBox(ccx-0.12, baseH+lintH-0.045, faceZ+0.024, ccx+0.12, baseH+lintH-0.025, faceZ+0.042)

		lowerDoorY := baseH + lintH + (midConsoleY-consoleH*0.5-baseH-lintH)*0.52
		upperDoorY := midConsoleY + consoleH*0.5 + (topDeckY-midConsoleY-consoleH*0.5)*0.50
		doorR := min(colW*0.36, 0.30)

		lndmAddPortholeDoor(bs, ccx, lowerDoorY, faceZ+0.010, doorR, rng.RangeF(0, 2*math.Pi))
		lndmAddPortholeDoor(bs, ccx, upperDoorY, faceZ+0.010, doorR, rng.RangeF(0, 2*math.Pi))

		// Top round stainless exhaust flue duct & elbow.
		bs.steel.AddCylinder(ccx, topDeckY+0.08, -hd+0.26, 0.095, 0.095, 0.08, 16, false, true)
		bs.chrome.AddTorus([3]float64{ccx, topDeckY + 0.085, -hd + 0.26}, 0.102, 0.012, 16, 6, 0, 0, 0)
	}
}

// -----------------------------------------------------------------------------
// 3. folding-table: Commercial terrazzo-top laundromat folding island table
// -----------------------------------------------------------------------------

func lndmBuildFoldingTable(bs *lndmBuilderSet, w, d, h float64, rng *lndmRNG) {
	hw, hd := w*0.5, d*0.5
	topThick := 0.055
	topY := h - topThick
	shelfY := 0.26

	// 4 brushed stainless / chrome tubular legs with rubber floor glides.
	insetX, insetZ := hw-0.10, hd-0.10
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx, lz := sx*insetX, sz*insetZ
			bs.rubber.AddCylinder(lx, 0, lz, 0.026, 0.024, 0.028, 12, true, true)
			bs.chrome.AddCylinder(lx, 0.028, lz, 0.022, 0.022, topY-0.028, 14, true, true)
		}
	}

	// Under-apron perimeter steel frame & cross stretchers.
	bs.steel.AddBox(-insetX, topY-0.055, -insetZ-0.018, insetX, topY, -insetZ+0.018)
	bs.steel.AddBox(-insetX, topY-0.055, insetZ-0.018, insetX, topY, insetZ+0.018)
	bs.steel.AddBox(-insetX-0.018, topY-0.055, -insetZ, -insetX+0.018, topY, insetZ)
	bs.steel.AddBox(insetX-0.018, topY-0.055, -insetZ, insetX+0.018, topY, insetZ)

	// Lower slatted chrome basket-storage shelf.
	bs.chrome.AddBox(-insetX, shelfY-0.018, -insetZ-0.016, insetX, shelfY, -insetZ+0.016)
	bs.chrome.AddBox(-insetX, shelfY-0.018, insetZ-0.016, insetX, shelfY, insetZ+0.016)
	slats := 9
	for i := range slats {
		frac := float64(i) / float64(slats-1)
		sx := -insetX + 0.04 + frac*(2*insetX-0.08)
		bs.steel.AddBox(sx-0.014, shelfY-0.010, -insetZ+0.01, sx+0.014, shelfY, insetZ-0.01)
	}

	// Thick speckled terrazzo tabletop with bullnose brushed stainless perimeter edge.
	bs.terrazzo.AddBox(-hw+0.018, topY, -hd+0.018, hw-0.018, h, hd-0.018)
	bs.steel.AddBox(-hw, topY+0.004, hd-0.018, hw, h-0.004, hd)
	bs.steel.AddBox(-hw, topY+0.004, -hd, hw, h-0.004, -hd+0.018)
	bs.steel.AddBox(-hw, topY+0.004, -hd, -hw+0.018, h-0.004, hd)
	bs.steel.AddBox(hw-0.018, topY+0.004, -hd, hw, h-0.004, hd)

	// Molded fiberglass laundry basket resting on the lower shelf.
	bx, bz := -hw*0.42, 0.0
	bs.fiberglass.AddBox(bx-0.26, shelfY, bz-0.19, bx+0.26, shelfY+0.018, bz+0.19)
	bs.fiberglass.AddBox(bx-0.28, shelfY+0.018, bz-0.21, bx+0.28, shelfY+0.25, bz-0.19)
	bs.fiberglass.AddBox(bx-0.28, shelfY+0.018, bz+0.19, bx+0.28, shelfY+0.25, bz+0.21)
	bs.fiberglass.AddBox(bx-0.28, shelfY+0.018, bz-0.20, bx-0.26, shelfY+0.25, bz+0.20)
	bs.fiberglass.AddBox(bx+0.26, shelfY+0.018, bz-0.20, bx+0.28, shelfY+0.25, bz+0.20)
	lndmAddFoldedTowelStack(bs, bx, shelfY+0.02, bz, 0.36, 0.26, 4, 0.08, rng)

	// Neatly folded towel stacks & laundry supplies on top of the terrazzo folding table.
	lndmAddFoldedTowelStack(bs, -hw*0.52, h, -0.06, 0.38, 0.28, 4+rng.IntN(2), rng.RangeF(-0.10, 0.10), rng)
	lndmAddFoldedTowelStack(bs, -0.05, h, 0.08, 0.34, 0.26, 3+rng.IntN(2), rng.RangeF(-0.12, 0.12), rng)
	lndmAddDetergentBox(bs, hw*0.52, h, -0.14, 0.20, 0.26, 0.095, rng.RangeF(-0.22, 0.22), true)
	lndmAddSoftenerBottle(bs, hw*0.72, h, 0.06, 0.058, 0.26, 1)

	// Small countertop chrome-framed backlit "FOLDING" fluorescent table sign.
	bs.chrome.AddBox(hw*0.36, h, 0.18, hw*0.64, h+0.018, 0.28)
	bs.enamel.AddBox(hw*0.38, h+0.018, 0.20, hw*0.62, h+0.13, 0.26)
	bs.fluorescent.AddBox(hw*0.40, h+0.036, 0.256, hw*0.60, h+0.112, 0.268)
}

// -----------------------------------------------------------------------------
// 4. laundry-cart: Classic rolling chrome wire basket cart with overhead hanger bar
// -----------------------------------------------------------------------------

func lndmBuildLaundryCart(bs *lndmBuilderSet, w, d, h float64, rng *lndmRNG) {
	hw, hd := w*0.5, d*0.5
	wheelR := 0.058
	chassisY := wheelR*2 + 0.045
	basketBotY := chassisY + 0.28
	basketTopY := 0.86

	// 4 swivel rubber casters resting flush on y = 0.
	cxOff, czOff := hw-0.08, hd-0.08
	for idx, pt := range [][2]float64{{-cxOff, -czOff}, {cxOff, -czOff}, {-cxOff, czOff}, {cxOff, czOff}} {
		lndmAddCasterWheel(bs, pt[0], pt[1], wheelR, chassisY, rng.RangeF(-0.5, 0.5)+float64(idx)*0.25)
	}

	// Lower tubular chrome U-frame chassis & dark rubber corner bumpers.
	bs.chrome.AddCylinderBetween([3]float64{-cxOff, chassisY, -czOff}, [3]float64{cxOff, chassisY, -czOff}, 0.015, 0.015, 10, true, true)
	bs.chrome.AddCylinderBetween([3]float64{-cxOff, chassisY, czOff}, [3]float64{cxOff, chassisY, czOff}, 0.015, 0.015, 10, true, true)
	bs.chrome.AddCylinderBetween([3]float64{-cxOff, chassisY, -czOff}, [3]float64{-cxOff, chassisY, czOff}, 0.015, 0.015, 10, true, true)
	bs.chrome.AddCylinderBetween([3]float64{cxOff, chassisY, -czOff}, [3]float64{cxOff, chassisY, czOff}, 0.015, 0.015, 10, true, true)

	// Curved chrome support legs rising from lower chassis to basket frame.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.chrome.AddCylinderBetween(
				[3]float64{sx * cxOff, chassisY, sz * czOff},
				[3]float64{sx * (hw - 0.06), basketBotY, sz * (hd - 0.06)},
				0.014, 0.014, 10, true, true,
			)
			// Protective dark rubber corner bumper at basket top corners.
			bs.rubber.AddSphere([3]float64{sx * hw, basketTopY, sz * hd}, 0.028, 0.022, 0.028, 6, 10)
		}
	}

	// Flared chrome wire basket: bottom rim, top rim, mid rings & wire grid ribs.
	bwBot, bdBot := hw-0.06, hd-0.06
	bwTop, bdTop := hw, hd
	for k := range 4 {
		t := float64(k) / 3.0
		ry := basketBotY + t*(basketTopY-basketBotY)
		rx := bwBot + t*(bwTop-bwBot)
		rz := bdBot + t*(bdTop-bdBot)
		rad := 0.006
		if k == 0 || k == 3 {
			rad = 0.010
		}
		bs.chrome.AddCylinderBetween([3]float64{-rx, ry, -rz}, [3]float64{rx, ry, -rz}, rad, rad, 8, true, true)
		bs.chrome.AddCylinderBetween([3]float64{-rx, ry, rz}, [3]float64{rx, ry, rz}, rad, rad, 8, true, true)
		bs.chrome.AddCylinderBetween([3]float64{-rx, ry, -rz}, [3]float64{-rx, ry, rz}, rad, rad, 8, true, true)
		bs.chrome.AddCylinderBetween([3]float64{rx, ry, -rz}, [3]float64{rx, ry, rz}, rad, rad, 8, true, true)
	}

	// Vertical chrome wire ribs along front/back & left/right walls + wire floor.
	xRibs := 8
	for i := range xRibs {
		frac := float64(i) / float64(xRibs-1)
		bx := -bwBot + frac*(2*bwBot)
		tx := -bwTop + frac*(2*bwTop)
		bs.chrome.AddCylinderBetween([3]float64{bx, basketBotY, -bdBot}, [3]float64{tx, basketTopY, -bdTop}, 0.005, 0.005, 6, true, true)
		bs.chrome.AddCylinderBetween([3]float64{bx, basketBotY, bdBot}, [3]float64{tx, basketTopY, bdTop}, 0.005, 0.005, 6, true, true)
		bs.chrome.AddCylinderBetween([3]float64{bx, basketBotY, -bdBot}, [3]float64{bx, basketBotY, bdBot}, 0.005, 0.005, 6, true, true)
	}
	zRibs := 6
	for i := range zRibs {
		frac := float64(i) / float64(zRibs-1)
		bz := -bdBot + frac*(2*bdBot)
		tz := -bdTop + frac*(2*bdTop)
		bs.chrome.AddCylinderBetween([3]float64{-bwBot, basketBotY, bz}, [3]float64{-bwTop, basketTopY, tz}, 0.005, 0.005, 6, true, true)
		bs.chrome.AddCylinderBetween([3]float64{bwBot, basketBotY, bz}, [3]float64{bwTop, basketTopY, tz}, 0.005, 0.005, 6, true, true)
		bs.chrome.AddCylinderBetween([3]float64{-bwBot, basketBotY, bz}, [3]float64{bwBot, basketBotY, bz}, 0.005, 0.005, 6, true, true)
	}

	// Overhead chrome garment-hanging arch pole rising from the side rails.
	poleTopY := h - 0.02
	for _, sx := range []float64{-1, 1} {
		bs.chrome.AddCylinderBetween(
			[3]float64{sx * (bwTop - 0.02), basketTopY, 0},
			[3]float64{sx * (bwTop - 0.02), poleTopY, 0},
			0.014, 0.014, 12, true, true,
		)
	}
	bs.chrome.AddCylinderBetween(
		[3]float64{-(bwTop - 0.02), poleTopY, 0},
		[3]float64{bwTop - 0.02, poleTopY, 0},
		0.015, 0.015, 12, true, true,
	)

	// 3 wire coat hangers suspended from the overhead garment bar.
	for i := range 3 {
		hx := -0.18 + float64(i)*0.18 + rng.RangeF(-0.02, 0.02)
		bs.chrome.AddCylinderBetween([3]float64{hx, poleTopY, 0}, [3]float64{hx, poleTopY - 0.08, 0}, 0.004, 0.004, 6, true, true)
		bs.chrome.AddCylinderBetween([3]float64{hx, poleTopY - 0.08, 0}, [3]float64{hx, poleTopY - 0.16, -0.15}, 0.004, 0.004, 6, true, true)
		bs.chrome.AddCylinderBetween([3]float64{hx, poleTopY - 0.08, 0}, [3]float64{hx, poleTopY - 0.16, 0.15}, 0.004, 0.004, 6, true, true)
		bs.chrome.AddCylinderBetween([3]float64{hx, poleTopY - 0.16, -0.15}, [3]float64{hx, poleTopY - 0.16, 0.15}, 0.004, 0.004, 6, true, true)
	}

	// Folded towels and detergent box inside the wire basket.
	lndmAddFoldedTowelStack(bs, -0.10, basketBotY+0.01, 0.0, 0.34, 0.28, 4, rng.RangeF(-0.12, 0.12), rng)
	lndmAddDetergentBox(bs, 0.18, basketBotY+0.01, 0.02, 0.16, 0.21, 0.085, rng.RangeF(-0.2, 0.2), false)

	// Small enameled cart ID tag & neon reflector tab on the front rim.
	bs.enamel.AddBox(-0.08, basketTopY-0.09, bdTop-0.004, 0.08, basketTopY-0.01, bdTop+0.012)
	bs.neon.AddBox(-0.055, basketTopY-0.07, bdTop+0.010, 0.055, basketTopY-0.03, bdTop+0.016)
}

// -----------------------------------------------------------------------------
// 5. detergent-vending: Retro 6-column coin-operated soap & bleach vending machine
// -----------------------------------------------------------------------------

func lndmBuildDetergentVending(bs *lndmBuilderSet, w, d, h float64, rng *lndmRNG) {
	hw, hd := w*0.5, d*0.5
	pedestalH := 0.42
	cabTop := h - 0.18
	faceZ := hd - 0.02

	// Heavy steel floor pedestal base with splayed corner feet.
	bs.drumInner.AddBox(-hw+0.05, 0.02, -hd+0.05, hw-0.05, pedestalH, hd-0.05)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.rubber.AddCylinder(sx*(hw-0.09), 0, sz*(hd-0.09), 0.028, 0.026, 0.022, 10, true, true)
		}
	}

	// Main glossy enamel vending cabinet & brushed stainless side trim rails.
	bs.enamel.AddBox(-hw, pedestalH, -hd, hw, cabTop, faceZ)
	bs.chrome.AddBox(-hw-0.008, pedestalH, faceZ-0.02, -hw+0.018, cabTop, faceZ+0.012)
	bs.chrome.AddBox(hw-0.018, pedestalH, faceZ-0.02, hw+0.008, cabTop, faceZ+0.012)

	// Backlit cool-white fluorescent header marquee ("SOAP • BLEACH • SOFTENER").
	bs.enamel.AddBox(-hw-0.01, cabTop, -hd-0.01, hw+0.01, h, faceZ+0.02)
	bs.fluorescent.AddBox(-hw+0.05, cabTop+0.028, faceZ+0.012, hw-0.05, h-0.028, faceZ+0.028)
	// Neon accent bar beneath marquee.
	bs.neon.AddCylinderBetween(
		[3]float64{-hw + 0.06, cabTop + 0.008, faceZ + 0.026},
		[3]float64{hw - 0.06, cabTop + 0.008, faceZ + 0.026},
		0.009, 0.009, 8, true, true,
	)

	// Upper glass display showcase showing colorful painted detergent boxes.
	winBot := pedestalH + (cabTop-pedestalH)*0.56
	winTop := cabTop - 0.06
	bs.drumInner.AddBox(-hw+0.06, winBot, faceZ-0.14, hw-0.06, winTop, faceZ-0.01)
	cols := 6
	colW := (w - 0.16) / float64(cols)
	for i := range cols {
		cx := -hw + 0.08 + (float64(i)+0.5)*colW
		// Painted detergent/bleach box displayed inside each column.
		lndmAddDetergentBox(bs, cx, winBot+0.02, faceZ-0.075, colW*0.76, (winTop-winBot)*0.76, 0.075, rng.RangeF(-0.04, 0.04), i%2 == 0)
		// Chrome divider rail.
		if i > 0 {
			dx := -hw + 0.08 + float64(i)*colW
			bs.steel.AddBox(dx-0.004, winBot, faceZ-0.12, dx+0.004, winTop, faceZ-0.01)
		}

		// Pull-knob coin slide mechanism below each display column.
		knobY := pedestalH + (cabTop-pedestalH)*0.38
		bs.steel.AddBox(cx-colW*0.36, knobY-0.06, faceZ, cx+colW*0.36, knobY+0.06, faceZ+0.014)
		bs.chrome.AddCylinderBetween(
			[3]float64{cx, knobY, faceZ + 0.014},
			[3]float64{cx, knobY, faceZ + 0.056},
			0.012, 0.012, 10, true, true,
		)
		bs.chrome.AddSphere([3]float64{cx, knobY, faceZ + 0.062}, 0.020, 0.020, 0.016, 6, 10)
		// Quarter coin slot above knob.
		bs.drumInner.AddBox(cx-0.005, knobY+0.028, faceZ+0.012, cx+0.005, knobY+0.050, faceZ+0.018)
	}
	// Translucent display window glass pane over the product showcase.
	bs.glass.AddBox(-hw+0.06, winBot, faceZ-0.008, hw-0.06, winTop, faceZ+0.006)

	// Lower brushed stainless steel product dispensing hopper flap.
	hopBot := pedestalH + 0.08
	hopTop := pedestalH + 0.28
	bs.drumInner.AddBox(-hw+0.08, hopBot, faceZ-0.10, hw-0.08, hopTop, faceZ+0.004)
	bs.steel.AddOrientedBox(
		[3]float64{0, 0.5*(hopBot+hopTop) + 0.01, faceZ - 0.01},
		[3]float64{w - 0.18, hopTop - hopBot - 0.02, 0.016},
		0.14, 0, 0,
	)
	bs.chrome.AddBox(-hw+0.07, hopBot-0.014, faceZ, hw-0.07, hopBot+0.006, faceZ+0.024)
}

// -----------------------------------------------------------------------------
// 6. change-machine: Heavy-duty bill-to-quarter coin changer console
// -----------------------------------------------------------------------------

func lndmBuildChangeMachine(bs *lndmBuilderSet, w, d, h float64, rng *lndmRNG) {
	hw, hd := w*0.5, d*0.5
	pedH := 0.56
	cabTop := h - 0.22
	faceZ := hd - 0.02

	// Bolted steel floor base flange & recessed pedestal column.
	bs.rubber.AddBox(-hw+0.02, 0, -hd+0.02, hw-0.02, 0.02, hd-0.02)
	bs.drumInner.AddBox(-hw+0.06, 0.02, -hd+0.06, hw-0.06, pedH, hd-0.06)
	bs.steel.AddBox(-hw+0.02, 0.02, -hd+0.02, hw-0.02, 0.06, hd-0.02)

	// Armored glossy enamel changer cabinet with brushed stainless security faceplate.
	bs.enamel.AddBox(-hw, pedH, -hd, hw, cabTop, faceZ)
	bs.steel.AddBox(-hw+0.04, pedH+0.05, faceZ-0.004, hw-0.04, cabTop-0.05, faceZ+0.018)

	// Top backlit "CHANGE" fluorescent marquee box with warm neon perimeter trim.
	bs.enamel.AddBox(-hw-0.01, cabTop, -hd-0.01, hw+0.01, h, faceZ+0.024)
	bs.fluorescent.AddBox(-hw+0.05, cabTop+0.032, faceZ+0.016, hw-0.05, h-0.032, faceZ+0.032)
	bs.neon.AddCylinderBetween([3]float64{-hw + 0.03, h - 0.018, faceZ + 0.030}, [3]float64{hw - 0.03, h - 0.018, faceZ + 0.030}, 0.009, 0.009, 8, true, true)
	bs.neon.AddCylinderBetween([3]float64{-hw + 0.03, cabTop + 0.014, faceZ + 0.030}, [3]float64{hw - 0.03, cabTop + 0.014, faceZ + 0.030}, 0.009, 0.009, 8, true, true)

	// Dual dollar-bill validator intake bezels with glowing status arrows.
	valY := pedH + (cabTop-pedH)*0.68
	for _, sx := range []float64{-0.12, 0.12} {
		bs.rubber.AddBox(sx-0.065, valY-0.045, faceZ+0.016, sx+0.065, valY+0.045, faceZ+0.042)
		bs.drumInner.AddBox(sx-0.048, valY-0.008, faceZ+0.038, sx+0.048, valY+0.008, faceZ+0.048)
		bs.fluorescent.AddBox(sx-0.032, valY+0.020, faceZ+0.040, sx+0.032, valY+0.032, faceZ+0.046)
	}

	// Center brushed chrome T-handle security vault lock.
	lockY := pedH + (cabTop-pedH)*0.44
	bs.chrome.AddCylinderBetween([3]float64{0, lockY, faceZ + 0.016}, [3]float64{0, lockY, faceZ + 0.054}, 0.020, 0.018, 12, true, true)
	bs.chrome.AddBox(-0.046, lockY-0.012, faceZ+0.044, 0.046, lockY+0.012, faceZ+0.062)

	// Status indicator lamps ("READY" / "USE EXACT CHANGE").
	bs.neon.AddSphere([3]float64{-0.16, lockY, faceZ + 0.022}, 0.012, 0.012, 0.012, 6, 8)
	bs.fluorescent.AddSphere([3]float64{0.16, lockY, faceZ + 0.022}, 0.012, 0.012, 0.012, 6, 8)

	// Lower stainless quarter-dispensing hopper cup with hinged flap & coin tray.
	cupY := pedH + 0.16
	bs.drumInner.AddBox(-0.14, cupY-0.08, faceZ-0.06, 0.14, cupY+0.08, faceZ+0.020)
	bs.steel.AddBox(-0.16, cupY-0.095, faceZ+0.014, 0.16, cupY-0.072, faceZ+0.058)
	bs.chrome.AddOrientedBox([3]float64{0, cupY + 0.01, faceZ + 0.012}, [3]float64{0.25, 0.12, 0.012}, 0.18+rng.RangeF(-0.04, 0.04), 0, 0)
}

// -----------------------------------------------------------------------------
// 7. waiting-bench: Retro 3-seat tandem molded fiberglass laundromat waiting bench
// -----------------------------------------------------------------------------

func lndmBuildWaitingBench(bs *lndmBuilderSet, w, d, h float64, rng *lndmRNG) {
	hw, hd := w*0.5, d*0.5
	beamY := 0.38
	seatY := 0.43

	// Heavy chrome tubular tandem beam & twin splayed A-frame legs with rubber glides.
	bs.chrome.AddBox(-hw+0.12, beamY-0.028, -0.028, hw-0.12, beamY+0.028, 0.028)
	for _, sx := range []float64{-hw + 0.24, hw - 0.24} {
		// Splayed front & rear chrome leg struts.
		bs.chrome.AddCylinderBetween([3]float64{sx, 0.024, hd - 0.08}, [3]float64{sx, beamY, 0}, 0.018, 0.020, 12, true, true)
		bs.chrome.AddCylinderBetween([3]float64{sx, 0.024, -hd + 0.08}, [3]float64{sx, beamY, 0}, 0.018, 0.020, 12, true, true)
		bs.chrome.AddCylinderBetween([3]float64{sx, 0.14, -hd + 0.14}, [3]float64{sx, 0.14, hd - 0.14}, 0.012, 0.012, 10, true, true)
		bs.rubber.AddCylinder(sx, 0, hd-0.08, 0.024, 0.022, 0.024, 10, true, true)
		bs.rubber.AddCylinder(sx, 0, -hd+0.08, 0.024, 0.022, 0.024, 10, true, true)
	}

	// 3 contoured mid-century molded fiberglass bucket seats.
	seats := 3
	seatW := (w - 0.46) / float64(seats)
	for i := range seats {
		sx := -hw + 0.14 + (float64(i)+0.5)*seatW
		// Chrome mounting bracket under each fiberglass shell.
		bs.steel.AddBox(sx-0.08, beamY+0.028, -0.08, sx+0.08, seatY, 0.08)

		shell := &bs.fiberglass
		if i == 1 {
			shell = &bs.enamel
		}
		// Sculpted seat pan with gently curved waterfall front lip.
		shell.AddBox(sx-seatW*0.44, seatY, -0.16, sx+seatW*0.44, seatY+0.032, 0.18)
		shell.AddOrientedBox([3]float64{sx, seatY + 0.008, 0.205}, [3]float64{seatW * 0.88, 0.028, 0.065}, 0.42, 0, 0)
		// Reclined contoured backrest shell & subtle side bolsters.
		backH := h - seatY
		shell.AddOrientedBox(
			[3]float64{sx, seatY + backH*0.50, -0.19},
			[3]float64{seatW * 0.86, backH * 0.96, 0.032},
			-0.18, 0, 0,
		)
		for _, side := range []float64{-1, 1} {
			shell.AddOrientedBox(
				[3]float64{sx + side*seatW*0.42, seatY + 0.075, -0.06},
				[3]float64{0.026, 0.11, 0.28},
				-0.10, 0, side*0.18,
			)
		}
	}

	// Side speckled terrazzo magazine end-table wing mounted on the right end of the tandem beam.
	tx := hw - 0.16
	bs.steel.AddBox(tx-0.14, beamY+0.028, -0.18, tx+0.14, seatY, 0.18)
	bs.terrazzo.AddBox(tx-0.18, seatY, -0.24, tx+0.18, seatY+0.034, 0.24)
	bs.chrome.AddBox(tx-0.185, seatY+0.004, 0.232, tx+0.185, seatY+0.030, 0.244)

	// Retro magazines & a small countertop neon accent lamp on the end-table.
	bs.detPrimary.AddOrientedBox([3]float64{tx - 0.04, seatY + 0.042, 0.04}, [3]float64{0.20, 0.014, 0.26}, 0, rng.RangeF(-0.18, 0.18), 0)
	bs.detSecond.AddOrientedBox([3]float64{tx - 0.03, seatY + 0.056, 0.03}, [3]float64{0.19, 0.012, 0.25}, 0, rng.RangeF(-0.24, 0.24), 0)
	bs.chrome.AddCylinder(tx+0.09, seatY+0.034, -0.12, 0.042, 0.032, 0.04, 12, true, true)
	bs.neon.AddCylinder(tx+0.09, seatY+0.074, -0.12, 0.022, 0.022, 0.14, 12, true, true)
}

// -----------------------------------------------------------------------------
// 8. coin-laundromat: Full assembled retro coin laundromat interior diorama
// -----------------------------------------------------------------------------

func lndmBuildCoinLaundromat(bs *lndmBuilderSet, w, d, h float64, rng *lndmRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.12

	// Speckled terrazzo floor deck with stainless expansion strips.
	bs.drumInner.AddBox(-hw, 0, -hd, hw, floorH-0.016, hd)
	tilesX, tilesZ := 8, 6
	tileW := (w - 0.16) / float64(tilesX)
	tileD := (d - 0.16) / float64(tilesZ)
	for ix := range tilesX {
		for iz := range tilesZ {
			x0 := -hw + 0.08 + float64(ix)*tileW
			z0 := -hd + 0.08 + float64(iz)*tileD
			bs.terrazzo.AddBox(x0, floorH-0.016, z0, x0+tileW-0.008, floorH, z0+tileD-0.008)
		}
	}
	bs.steel.AddBox(-hw+0.06, floorH-0.010, -hd+0.06, hw-0.06, floorH+0.003, -hd+0.09)
	bs.steel.AddBox(-hw+0.06, floorH-0.010, hd-0.09, hw-0.06, floorH+0.003, hd-0.06)

	// Rear wainscot enameled & tiled backdrop wall with chrome chair rail and soffit.
	wallZ := -hd + 0.16
	bs.enamel.AddBox(-hw, floorH, -hd, hw, floorH+1.25, wallZ)
	bs.terrazzo.AddBox(-hw, floorH+1.25, -hd, hw, h-0.22, wallZ)
	bs.chrome.AddBox(-hw, floorH+1.23, wallZ-0.005, hw, floorH+1.28, wallZ+0.025)
	// Upper soffit valance beam.
	bs.enamel.AddBox(-hw-0.02, h-0.22, -hd-0.02, hw+0.02, h, wallZ+0.24)

	// 1. Rear-left bank of 3 front-load coin washers.
	var washers lndmBuilderSet
	lndmBuildWasherBank(&washers, 2.25, 0.84, 1.18, rng)
	lndmAppendSet(bs, &washers, [3]float64{-1.45, floorH, wallZ + 0.46}, 0, 0, 0, 1.0)

	// 2. Rear-right double-stacked commercial tumbler dryers.
	var dryers lndmBuilderSet
	lndmBuildDryerStack(&dryers, 1.80, 0.96, 2.15, rng)
	lndmAppendSet(bs, &dryers, [3]float64{1.65, floorH, wallZ + 0.52}, 0, 0, 0, 1.0)

	// 3. Far-left detergent vending machine.
	var vending lndmBuilderSet
	lndmBuildDetergentVending(&vending, 0.92, 0.44, 1.76, rng)
	lndmAppendSet(bs, &vending, [3]float64{-3.25, floorH, wallZ + 0.95}, 0, math.Pi*0.44, 0, 1.0)

	// 4. Far-left foreground bill-to-quarter change machine.
	var changer lndmBuilderSet
	lndmBuildChangeMachine(&changer, 0.64, 0.48, 1.56, rng)
	lndmAppendSet(bs, &changer, [3]float64{-3.25, floorH, 0.35}, 0, math.Pi*0.46, 0, 1.0)

	// 5. Center foreground terrazzo folding island table.
	var table lndmBuilderSet
	lndmBuildFoldingTable(&table, 2.10, 0.92, 0.90, rng)
	lndmAppendSet(bs, &table, [3]float64{-0.35, floorH, 0.95}, 0, 0, 0, 1.0)

	// 6. Rolling chrome wire laundry cart parked beside the folding table.
	var cart lndmBuilderSet
	lndmBuildLaundryCart(&cart, 0.78, 0.56, 1.72, rng)
	lndmAppendSet(bs, &cart, [3]float64{1.35, floorH, 0.75}, 0, -0.34+rng.RangeF(-0.08, 0.08), 0, 1.0)

	// 7. Foreground-right 3-seat fiberglass waiting bench.
	var bench lndmBuilderSet
	lndmBuildWaitingBench(&bench, 1.88, 0.64, 0.84, rng)
	lndmAppendSet(bs, &bench, [3]float64{2.35, floorH, 1.85}, 0, -math.Pi*0.24, 0, 1.0)

	// Twin overhead suspended cool-white fluorescent ceiling fixtures.
	for _, fx := range []float64{-1.60, 1.45} {
		fy := h - 0.34
		bs.chrome.AddCylinder(fx-0.65, fy+0.04, 0.40, 0.008, 0.008, 0.30, 8, true, true)
		bs.chrome.AddCylinder(fx+0.65, fy+0.04, 0.40, 0.008, 0.008, 0.30, 8, true, true)
		bs.steel.AddBox(fx-0.85, fy, 0.28, fx+0.85, fy+0.05, 0.52)
		bs.fluorescent.AddCylinderBetween([3]float64{fx - 0.78, fy - 0.015, 0.35}, [3]float64{fx + 0.78, fy - 0.015, 0.35}, 0.018, 0.018, 10, true, true)
		bs.fluorescent.AddCylinderBetween([3]float64{fx - 0.78, fy - 0.015, 0.45}, [3]float64{fx + 0.78, fy - 0.015, 0.45}, 0.018, 0.018, 10, true, true)
	}

	// Iconic glowing warm neon "24 HR WASH" window sign mounted on the rear wall above the washers.
	signX, signY, signZ := -1.35, h-0.78, wallZ+0.05
	bs.drumInner.AddBox(signX-0.92, signY-0.30, wallZ, signX+0.92, signY+0.30, signZ)
	// Outer neon border tubes.
	bs.neon.AddCylinderBetween([3]float64{signX - 0.86, signY + 0.24, signZ + 0.018}, [3]float64{signX + 0.86, signY + 0.24, signZ + 0.018}, 0.014, 0.014, 10, true, true)
	bs.neon.AddCylinderBetween([3]float64{signX - 0.86, signY - 0.24, signZ + 0.018}, [3]float64{signX + 0.86, signY - 0.24, signZ + 0.018}, 0.014, 0.014, 10, true, true)
	bs.neon.AddCylinderBetween([3]float64{signX - 0.86, signY - 0.24, signZ + 0.018}, [3]float64{signX - 0.86, signY + 0.24, signZ + 0.018}, 0.014, 0.014, 10, true, true)
	bs.neon.AddCylinderBetween([3]float64{signX + 0.86, signY - 0.24, signZ + 0.018}, [3]float64{signX + 0.86, signY + 0.24, signZ + 0.018}, 0.014, 0.014, 10, true, true)
	// Stylized glowing neon "WASH" / circular bubble motif inside sign frame.
	bs.neon.AddTorus([3]float64{signX - 0.50, signY, signZ + 0.022}, 0.13, 0.014, 18, 8, math.Pi*0.5, 0, 0)
	bs.fluorescent.AddTorus([3]float64{signX - 0.50, signY, signZ + 0.022}, 0.06, 0.010, 14, 6, math.Pi*0.5, 0, 0)
	// Horizontal glowing neon text bars.
	bs.neon.AddCylinderBetween([3]float64{signX - 0.24, signY + 0.08, signZ + 0.022}, [3]float64{signX + 0.72, signY + 0.08, signZ + 0.022}, 0.018, 0.018, 10, true, true)
	bs.fluorescent.AddCylinderBetween([3]float64{signX - 0.24, signY - 0.08, signZ + 0.022}, [3]float64{signX + 0.56, signY - 0.08, signZ + 0.022}, 0.014, 0.014, 10, true, true)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with laundromat lighting
// -----------------------------------------------------------------------------

// BuildLaundromatSceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated laundromat prop GLB asset under style-matched fluorescent and neon lighting.
func BuildLaundromatSceneDoc(glbRelPath string, report LaundromatReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.4, radius*2.45)

	az := 0.44
	el := 0.22
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.85, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := lndmLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := lndmResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = lndmResolveStyle(DefaultLaundromatStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.04)
	fogMaxOp := float32(0.30)

	modelID := "laundromat_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    lndmRoundF32(camX),
			Y:    lndmRoundF32(camY),
			PosZ: lndmRoundF32(camZ),
			RotX: lndmRoundF32(camPitch),
			RotY: lndmRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "laundromat_fluorescent_key",
			Name: "Fluorescent Overhead Key Light",
			X:    lndmRoundF32(cx - dist*0.52),
			Y:    lndmRoundF32(cy + dist*1.12),
			PosZ: lndmRoundF32(cz + dist*0.64),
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
			ID:   "laundromat_neon_fill",
			Name: "Warm Neon Sign Fill",
			X:    lndmRoundF32(cx + spanX*0.68),
			Y:    lndmRoundF32(max(1.5, spanY*0.84)),
			PosZ: lndmRoundF32(cz + spanZ*0.56),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     lndmRoundF32(max(14.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Laundromat " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Laundromat - " + report.Type,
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
				HeightFalloff: 0.16,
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

// BuildLaundromatSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated laundromat asset.
func BuildLaundromatSceneYAML(glbRelPath string, report LaundromatReport) ([]byte, error) {
	doc := BuildLaundromatSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate laundromat scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode laundromat scene: %w", err)
	}
	return raw, nil
}

func lndmLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(lndmClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func lndmRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
