package scenecarpentergen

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

// Supported procedural master carpenter & luthier woodshop prop presets for BuildCarpenter.
const (
	CarpenterTypeJoinerWorkbench = "joiner-workbench"
	CarpenterTypeBandSaw         = "band-saw"
	CarpenterTypeLumberRack      = "lumber-rack"
	CarpenterTypeToolPegboard    = "tool-pegboard"
	CarpenterTypeWoodLathe       = "wood-lathe"
	CarpenterTypeSawhorsePair    = "sawhorse-pair"
	CarpenterTypeDustCollector   = "dust-collector"
	CarpenterTypeCarpenterShop   = "carpenter-shop"
)

// Supported material and lighting styles for BuildCarpenter.
const (
	CarpenterStyleHeritageMaple  = "heritage-maple"
	CarpenterStyleWalnutLuthier  = "walnut-luthier"
	CarpenterStyleIndustrialTeal = "industrial-teal"
	CarpenterStyleNordicSpruce   = "nordic-spruce"
)

// Defaults for procedural carpenter asset generation.
const (
	DefaultCarpenterType  = CarpenterTypeJoinerWorkbench
	DefaultCarpenterStyle = CarpenterStyleHeritageMaple
	DefaultCarpenterSeed  = int64(1)
)

// CarpenterTypes returns all 8 supported carpenter prop presets in canonical order.
func CarpenterTypes() []string {
	return []string{
		CarpenterTypeJoinerWorkbench,
		CarpenterTypeBandSaw,
		CarpenterTypeLumberRack,
		CarpenterTypeToolPegboard,
		CarpenterTypeWoodLathe,
		CarpenterTypeSawhorsePair,
		CarpenterTypeDustCollector,
		CarpenterTypeCarpenterShop,
	}
}

// CarpenterStyles returns all 4 supported carpenter styles in canonical order.
func CarpenterStyles() []string {
	return []string{
		CarpenterStyleHeritageMaple,
		CarpenterStyleWalnutLuthier,
		CarpenterStyleIndustrialTeal,
		CarpenterStyleNordicSpruce,
	}
}

// CarpenterOptions configures procedural master carpenter & woodshop prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, clean UVs,
// outward unit normals, tangents, and multi-material PBR slots.
type CarpenterOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// CarpenterReport summarizes a generated procedural carpenter prop asset.
type CarpenterReport struct {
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

type crpnDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func crpnDefaultDims(preset string) (crpnDefaults, bool) {
	switch preset {
	case CarpenterTypeJoinerWorkbench:
		return crpnDefaults{Width: 2.10, Depth: 0.88, Height: 1.56}, true
	case CarpenterTypeBandSaw:
		return crpnDefaults{Width: 0.96, Depth: 0.82, Height: 1.98}, true
	case CarpenterTypeLumberRack:
		return crpnDefaults{Width: 2.40, Depth: 0.76, Height: 2.15}, true
	case CarpenterTypeToolPegboard:
		return crpnDefaults{Width: 1.80, Depth: 0.44, Height: 1.78}, true
	case CarpenterTypeWoodLathe:
		return crpnDefaults{Width: 1.72, Depth: 0.62, Height: 1.32}, true
	case CarpenterTypeSawhorsePair:
		return crpnDefaults{Width: 1.85, Depth: 1.10, Height: 1.18}, true
	case CarpenterTypeDustCollector:
		return crpnDefaults{Width: 1.24, Depth: 0.72, Height: 2.16}, true
	case CarpenterTypeCarpenterShop:
		return crpnDefaults{Width: 7.80, Depth: 6.40, Height: 3.30}, true
	default:
		return crpnDefaults{}, false
	}
}

type crpnStyleSpec struct {
	benchRGB      [3]float32
	benchRough    float32
	lumberRGB     [3]float32
	lumberRough   float32
	walnutRGB     [3]float32
	walnutRough   float32
	castIronRGB   [3]float32
	castIronRough float32
	steelRGB      [3]float32
	steelRough    float32
	brassRGB      [3]float32
	brassRough    float32
	canvasRGB     [3]float32
	hoseRGB       [3]float32
	sawdustRGB    [3]float32
	pegboardRGB   [3]float32
	floorRGB      [3]float32
	lampRGB       [3]float32
	lampGain      float32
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

func crpnResolveStyle(name string) (string, crpnStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultCarpenterStyle
	}
	switch s {
	case CarpenterStyleHeritageMaple:
		return s, crpnStyleSpec{
			benchRGB:      [3]float32{0.78, 0.59, 0.36},
			benchRough:    0.44,
			lumberRGB:     [3]float32{0.66, 0.43, 0.25},
			lumberRough:   0.78,
			walnutRGB:     [3]float32{0.31, 0.19, 0.12},
			walnutRough:   0.48,
			castIronRGB:   [3]float32{0.18, 0.31, 0.24},
			castIronRough: 0.46,
			steelRGB:      [3]float32{0.72, 0.74, 0.76},
			steelRough:    0.26,
			brassRGB:      [3]float32{0.84, 0.67, 0.30},
			brassRough:    0.24,
			canvasRGB:     [3]float32{0.77, 0.69, 0.54},
			hoseRGB:       [3]float32{0.12, 0.13, 0.14},
			sawdustRGB:    [3]float32{0.83, 0.68, 0.44},
			pegboardRGB:   [3]float32{0.58, 0.45, 0.32},
			floorRGB:      [3]float32{0.44, 0.34, 0.24},
			lampRGB:       [3]float32{1.00, 0.86, 0.58},
			lampGain:      4.2,
			skyZenith:     "#6a87a6",
			skyHorizon:    "#e6d5be",
			skyGround:     "#8c745c",
			fogColor:      "#d9cab5",
			keyHex:        "#ffe8c4",
			fillHex:       "#ffbe78",
			ambientHex:    "#9e8974",
			keyIntensity:  2.45,
			fillIntensity: 1.10,
			ambientInt:    0.52,
			iblInt:        0.68,
			fogDensity:    0.0016,
		}, nil
	case CarpenterStyleWalnutLuthier:
		return s, crpnStyleSpec{
			benchRGB:      [3]float32{0.38, 0.24, 0.15},
			benchRough:    0.36,
			lumberRGB:     [3]float32{0.76, 0.60, 0.40},
			lumberRough:   0.68,
			walnutRGB:     [3]float32{0.20, 0.11, 0.07},
			walnutRough:   0.38,
			castIronRGB:   [3]float32{0.36, 0.14, 0.15},
			castIronRough: 0.42,
			steelRGB:      [3]float32{0.68, 0.70, 0.73},
			steelRough:    0.22,
			brassRGB:      [3]float32{0.90, 0.72, 0.34},
			brassRough:    0.19,
			canvasRGB:     [3]float32{0.70, 0.62, 0.48},
			hoseRGB:       [3]float32{0.10, 0.10, 0.12},
			sawdustRGB:    [3]float32{0.76, 0.58, 0.36},
			pegboardRGB:   [3]float32{0.42, 0.30, 0.22},
			floorRGB:      [3]float32{0.30, 0.21, 0.15},
			lampRGB:       [3]float32{1.00, 0.78, 0.44},
			lampGain:      4.6,
			skyZenith:     "#2b3446",
			skyHorizon:    "#7a5a44",
			skyGround:     "#3a291f",
			fogColor:      "#5a4436",
			keyHex:        "#ffdcb0",
			fillHex:       "#ff9e58",
			ambientHex:    "#6e5849",
			keyIntensity:  2.30,
			fillIntensity: 1.25,
			ambientInt:    0.44,
			iblInt:        0.58,
			fogDensity:    0.0020,
		}, nil
	case CarpenterStyleIndustrialTeal:
		return s, crpnStyleSpec{
			benchRGB:      [3]float32{0.72, 0.56, 0.38},
			benchRough:    0.50,
			lumberRGB:     [3]float32{0.69, 0.50, 0.31},
			lumberRough:   0.76,
			walnutRGB:     [3]float32{0.35, 0.23, 0.16},
			walnutRough:   0.52,
			castIronRGB:   [3]float32{0.16, 0.41, 0.44},
			castIronRough: 0.40,
			steelRGB:      [3]float32{0.75, 0.78, 0.80},
			steelRough:    0.24,
			brassRGB:      [3]float32{0.80, 0.64, 0.30},
			brassRough:    0.28,
			canvasRGB:     [3]float32{0.74, 0.70, 0.60},
			hoseRGB:       [3]float32{0.14, 0.15, 0.17},
			sawdustRGB:    [3]float32{0.81, 0.69, 0.47},
			pegboardRGB:   [3]float32{0.46, 0.50, 0.52},
			floorRGB:      [3]float32{0.38, 0.40, 0.41},
			lampRGB:       [3]float32{1.00, 0.93, 0.76},
			lampGain:      3.9,
			skyZenith:     "#5d7f99",
			skyHorizon:    "#d6dfe2",
			skyGround:     "#6f787a",
			fogColor:      "#cad3d6",
			keyHex:        "#fff4e2",
			fillHex:       "#b8dce0",
			ambientHex:    "#8b999e",
			keyIntensity:  2.55,
			fillIntensity: 1.00,
			ambientInt:    0.56,
			iblInt:        0.72,
			fogDensity:    0.0015,
		}, nil
	case CarpenterStyleNordicSpruce:
		return s, crpnStyleSpec{
			benchRGB:      [3]float32{0.86, 0.77, 0.62},
			benchRough:    0.54,
			lumberRGB:     [3]float32{0.80, 0.66, 0.46},
			lumberRough:   0.74,
			walnutRGB:     [3]float32{0.42, 0.31, 0.22},
			walnutRough:   0.50,
			castIronRGB:   [3]float32{0.23, 0.25, 0.28},
			castIronRough: 0.48,
			steelRGB:      [3]float32{0.77, 0.79, 0.81},
			steelRough:    0.25,
			brassRGB:      [3]float32{0.82, 0.70, 0.42},
			brassRough:    0.26,
			canvasRGB:     [3]float32{0.84, 0.80, 0.72},
			hoseRGB:       [3]float32{0.16, 0.17, 0.19},
			sawdustRGB:    [3]float32{0.89, 0.80, 0.62},
			pegboardRGB:   [3]float32{0.76, 0.72, 0.64},
			floorRGB:      [3]float32{0.62, 0.56, 0.48},
			lampRGB:       [3]float32{1.00, 0.95, 0.84},
			lampGain:      3.7,
			skyZenith:     "#82a5c4",
			skyHorizon:    "#edf0ed",
			skyGround:     "#b8b5aa",
			fogColor:      "#e4e7e4",
			keyHex:        "#fffaf0",
			fillHex:       "#dce8f2",
			ambientHex:    "#b6bec2",
			keyIntensity:  2.60,
			fillIntensity: 0.95,
			ambientInt:    0.60,
			iblInt:        0.76,
			fogDensity:    0.0013,
		}, nil
	default:
		return "", crpnStyleSpec{}, fmt.Errorf("scene: unsupported carpenter style %q (want one of: %s)", name, strings.Join(CarpenterStyles(), ", "))
	}
}

type crpnResolvedOpts struct {
	preset  string
	style   string
	palette crpnStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims crpnDefaults
	seed    int64
}

func crpnIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func crpnResolveOptions(opts CarpenterOptions) (crpnResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultCarpenterType
	}
	defs, ok := crpnDefaultDims(preset)
	if !ok {
		return crpnResolvedOpts{}, fmt.Errorf("scene: unsupported carpenter type %q (want one of: %s)", opts.Type, strings.Join(CarpenterTypes(), ", "))
	}

	styleName, pal, err := crpnResolveStyle(opts.Style)
	if err != nil {
		return crpnResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !crpnIsPosFinite(w) {
		return crpnResolvedOpts{}, fmt.Errorf("scene: carpenter width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !crpnIsPosFinite(d) {
		return crpnResolvedOpts{}, fmt.Errorf("scene: carpenter depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !crpnIsPosFinite(h) {
		return crpnResolvedOpts{}, fmt.Errorf("scene: carpenter height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultCarpenterSeed
	}

	return crpnResolvedOpts{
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

// crpnRNG is a deterministic xorshift64* PRNG for carpenter prop generation.
type crpnRNG struct {
	state uint64
}

func crpnNewRNG(seed int64) *crpnRNG {
	s := uint64(seed) ^ 0x4352504e574f4f44
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &crpnRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *crpnRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *crpnRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *crpnRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

func (r *crpnRNG) IntN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// crpnMeshBuilder accumulates geometry for one PBR material slot.
type crpnMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type crpnBuilderSet struct {
	benchWood  crpnMeshBuilder
	lumberWood crpnMeshBuilder
	walnutWood crpnMeshBuilder
	castIron   crpnMeshBuilder
	steel      crpnMeshBuilder
	brass      crpnMeshBuilder
	canvas     crpnMeshBuilder
	hose       crpnMeshBuilder
	sawdust    crpnMeshBuilder
	pegboard   crpnMeshBuilder
	floor      crpnMeshBuilder
	warmLamp   crpnMeshBuilder
}

func (bs *crpnBuilderSet) AllBuilders() []*crpnMeshBuilder {
	return []*crpnMeshBuilder{
		&bs.benchWood,
		&bs.lumberWood,
		&bs.walnutWood,
		&bs.castIron,
		&bs.steel,
		&bs.brass,
		&bs.canvas,
		&bs.hose,
		&bs.sawdust,
		&bs.pegboard,
		&bs.floor,
		&bs.warmLamp,
	}
}

func crpnClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func crpnVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func crpnVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func crpnVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func crpnVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func crpnVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func crpnVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func crpnVecNorm(a [3]float64) [3]float64 {
	l := crpnVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func crpnToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func crpnRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func crpnPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *crpnMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := crpnVecSub(c, a)
	ac := crpnVecSub(d, a)
	cr := crpnVecCross(ab, ac)
	if crpnVecLen(cr) < 1e-12 {
		return
	}
	n := crpnVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := crpnToVec3(n)
	b.Pos = append(b.Pos, crpnToVec3(a), crpnToVec3(c), crpnToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		crpnPlanarUV(a, n, uvScale),
		crpnPlanarUV(c, n, uvScale),
		crpnPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *crpnMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := crpnVecSub(c, a)
	ad := crpnVecSub(e, a)
	cr := crpnVecCross(ab, ad)
	if crpnVecLen(cr) < 1e-12 {
		cr = crpnVecCross(crpnVecSub(d, c), crpnVecSub(e, c))
		if crpnVecLen(cr) < 1e-12 {
			return
		}
	}
	n := crpnVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := crpnToVec3(n)
	b.Pos = append(b.Pos, crpnToVec3(a), crpnToVec3(c), crpnToVec3(d), crpnToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		crpnPlanarUV(a, n, uvScale),
		crpnPlanarUV(c, n, uvScale),
		crpnPlanarUV(d, n, uvScale),
		crpnPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *crpnMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *crpnMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return crpnVecAdd(center, crpnRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *crpnMeshBuilder) AddBeamBetween(a, c [3]float64, width, thickness float64) {
	dir := crpnVecSub(c, a)
	length := crpnVecLen(dir)
	if length < 1e-6 || width < 1e-6 || thickness < 1e-6 {
		return
	}
	axis := crpnVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(crpnVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := crpnVecNorm(crpnVecCross(ref, axis))
	vAxis := crpnVecNorm(crpnVecCross(axis, uAxis))

	hu, hv := width*0.5, thickness*0.5
	pt := func(base [3]float64, su, sv float64) [3]float64 {
		return crpnVecAdd(base, crpnVecAdd(crpnVecScale(uAxis, su*hu), crpnVecScale(vAxis, sv*hv)))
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

func (b *crpnMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

		n0 := crpnVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := crpnVecNorm([3]float64{c1 * nr, ny, s1 * nr})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		v0 := float32(0)
		v1 := float32(height)

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, crpnToVec3(p00), crpnToVec3(p01), crpnToVec3(p11), crpnToVec3(p10))
			b.Nrm = append(b.Nrm, crpnToVec3(n0), crpnToVec3(n0), crpnToVec3(n1), crpnToVec3(n1))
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

func (b *crpnMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	dir := crpnVecSub(c, a)
	length := crpnVecLen(dir)
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := crpnVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(crpnVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := crpnVecNorm(crpnVecCross(ref, axis))
	vAxis := crpnVecNorm(crpnVecCross(axis, uAxis))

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
		return crpnVecAdd(base, crpnVecAdd(crpnVecScale(uAxis, r*ca), crpnVecScale(vAxis, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := crpnVecAdd(crpnVecScale(uAxis, ca*nr), crpnVecScale(vAxis, sa*nr))
		return crpnVecNorm(crpnVecAdd(radial, crpnVecScale(axis, na)))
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
			b.Pos = append(b.Pos, crpnToVec3(p00), crpnToVec3(p10), crpnToVec3(p11), crpnToVec3(p01))
			b.Nrm = append(b.Nrm, crpnToVec3(n0), crpnToVec3(n1), crpnToVec3(n1), crpnToVec3(n0))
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

func (b *crpnMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return crpnVecNorm([3]float64{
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
				b.Pos = append(b.Pos, crpnToVec3(p00), crpnToVec3(p01), crpnToVec3(p11), crpnToVec3(p10))
				b.Nrm = append(b.Nrm,
					crpnToVec3(nrm(phi0, th0)),
					crpnToVec3(nrm(phi0, th1)),
					crpnToVec3(nrm(phi1, th1)),
					crpnToVec3(nrm(phi1, th0)),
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

func (b *crpnMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := crpnVecAdd(center, crpnRotEuler(lp, rx, ry, rz))
		n := crpnVecNorm(crpnRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, crpnToVec3(p00), crpnToVec3(p01), crpnToVec3(p11), crpnToVec3(p10))
			b.Nrm = append(b.Nrm, crpnToVec3(n00), crpnToVec3(n01), crpnToVec3(n11), crpnToVec3(n10))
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

func (b *crpnMeshBuilder) AddLathe(cx, y0, cz float64, profile [][2]float64, segs int, capBot, capTop bool) {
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

			n0 := crpnVecNorm([3]float64{c0 * nr, ny, s0 * nr})
			n1 := crpnVecNorm([3]float64{c1 * nr, ny, s1 * nr})
			u0 := float32(float64(i) / float64(segs))
			u1 := float32(float64(i+1) / float64(segs))
			v0 := float32(h0)
			v1 := float32(h1)

			if r0 > 1e-6 && r1 > 1e-6 {
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos, crpnToVec3(p00), crpnToVec3(p01), crpnToVec3(p11), crpnToVec3(p10))
				b.Nrm = append(b.Nrm, crpnToVec3(n0), crpnToVec3(n0), crpnToVec3(n1), crpnToVec3(n1))
				b.Uv = append(b.Uv,
					math3d.Vec2{X: u0, Y: v0},
					math3d.Vec2{X: u0, Y: v1},
					math3d.Vec2{X: u1, Y: v1},
					math3d.Vec2{X: u1, Y: v0},
				)
				b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
			} else if r0 > 1e-6 {
				b.AddTri(p00, p01, p10, 1.0)
			} else if r1 > 1e-6 {
				b.AddTri(p00, p01, p11, 1.0)
			}
		}
	}
	first := profile[0]
	if capBot && first[0] > 1e-6 {
		r0, h0 := first[0], first[1]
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

// addLatheX revolves a (radius, xOffset) profile around the horizontal X axis.
func (b *crpnMeshBuilder) addLatheX(x0, cy, cz float64, profile [][2]float64, segs int, capStart, capEnd bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for k := 0; k < len(profile)-1; k++ {
		r0, dx0 := profile[k][0], profile[k][1]
		r1, dx1 := profile[k+1][0], profile[k+1][1]
		ddx := dx1 - dx0
		dr := r0 - r1
		slopeLen := math.Sqrt(ddx*ddx + dr*dr)
		if slopeLen < 1e-7 {
			continue
		}
		nx := dr / slopeLen
		nr := ddx / slopeLen
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p00 := [3]float64{x0 + dx0, cy + r0*c0, cz + r0*s0}
			p10 := [3]float64{x0 + dx0, cy + r0*c1, cz + r0*s1}
			p11 := [3]float64{x0 + dx1, cy + r1*c1, cz + r1*s1}
			p01 := [3]float64{x0 + dx1, cy + r1*c0, cz + r1*s0}

			n0 := crpnVecNorm([3]float64{nx, c0 * nr, s0 * nr})
			n1 := crpnVecNorm([3]float64{nx, c1 * nr, s1 * nr})
			u0 := float32(float64(i) / float64(segs))
			u1 := float32(float64(i+1) / float64(segs))

			if r0 > 1e-6 && r1 > 1e-6 {
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos, crpnToVec3(p00), crpnToVec3(p10), crpnToVec3(p11), crpnToVec3(p01))
				b.Nrm = append(b.Nrm, crpnToVec3(n0), crpnToVec3(n1), crpnToVec3(n1), crpnToVec3(n0))
				b.Uv = append(b.Uv,
					math3d.Vec2{X: u0, Y: float32(dx0)},
					math3d.Vec2{X: u1, Y: float32(dx0)},
					math3d.Vec2{X: u1, Y: float32(dx1)},
					math3d.Vec2{X: u0, Y: float32(dx1)},
				)
				b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
			} else if r0 > 1e-6 {
				b.AddTri(p00, p10, p01, 1.0)
			} else if r1 > 1e-6 {
				b.AddTri(p00, p11, p01, 1.0)
			}
		}
	}
	first := profile[0]
	if capStart && first[0] > 1e-6 {
		r0, dx0 := first[0], first[1]
		center := [3]float64{x0 + dx0, cy, cz}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{x0 + dx0, cy + r0*math.Cos(a0), cz + r0*math.Sin(a0)}
			p1 := [3]float64{x0 + dx0, cy + r0*math.Cos(a1), cz + r0*math.Sin(a1)}
			b.AddTri(center, p1, p0, 1.0)
		}
	}
	last := profile[len(profile)-1]
	if capEnd && last[0] > 1e-6 {
		r1, dx1 := last[0], last[1]
		center := [3]float64{x0 + dx1, cy, cz}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{x0 + dx1, cy + r1*math.Cos(a0), cz + r1*math.Sin(a0)}
			p1 := [3]float64{x0 + dx1, cy + r1*math.Cos(a1), cz + r1*math.Sin(a1)}
			b.AddTri(center, p0, p1, 1.0)
		}
	}
}

func (b *crpnMeshBuilder) AddTubePath(pts [][3]float64, radius float64, segs int) {
	if len(pts) < 2 || radius <= 0 || segs < 3 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		b.AddCylinderBetween(pts[i], pts[i+1], radius, radius, segs, i == 0, i == len(pts)-2)
		if i > 0 {
			b.AddSphere(pts[i], radius*1.02, radius*1.02, radius*1.02, 4, max(6, segs))
		}
	}
}

func (b *crpnMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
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
		nn := crpnVecNorm([3]float64{
			float64(n.X) * invSX,
			float64(n.Y) * invSY,
			float64(n.Z) * invSZ,
		})
		b.Nrm[i] = crpnToVec3(nn)
	}
}

func crpnSetBoundsY(bs *crpnBuilderSet) (float64, float64) {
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

func crpnAppendBuilder(dst, src *crpnMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	base := uint32(len(dst.Pos))
	for i := range src.Pos {
		p := [3]float64{float64(src.Pos[i].X) * scale, float64(src.Pos[i].Y) * scale, float64(src.Pos[i].Z) * scale}
		rp := crpnVecAdd(offset, crpnRotEuler(p, rx, ry, rz))
		n := [3]float64{float64(src.Nrm[i].X), float64(src.Nrm[i].Y), float64(src.Nrm[i].Z)}
		rn := crpnVecNorm(crpnRotEuler(n, rx, ry, rz))
		dst.Pos = append(dst.Pos, crpnToVec3(rp))
		dst.Nrm = append(dst.Nrm, crpnToVec3(rn))
		dst.Uv = append(dst.Uv, src.Uv[i])
	}
	for _, ix := range src.Idx {
		dst.Idx = append(dst.Idx, base+ix)
	}
}

func crpnAppendSet(dst, src *crpnBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dAll := dst.AllBuilders()
	sAll := src.AllBuilders()
	for i := range dAll {
		crpnAppendBuilder(dAll[i], sAll[i], offset, rx, ry, rz, scale)
	}
}

// -----------------------------------------------------------------------------
// Reusable woodshop sub-props (hand planes, chisels, mallets, F-clamps,
// hand saws, try squares, sawdust mounds, gooseneck task lamps, pendant lamps)
// -----------------------------------------------------------------------------

// crpnAddHandPlane builds a classic Bailey-style cast-iron bench plane with
// ground steel iron, brass adjustment knob, and turned walnut tote & front knob.
func crpnAddHandPlane(bs *crpnBuilderSet, origin [3]float64, length, ry float64) {
	var local crpnBuilderSet
	w := length * 0.24
	h := length * 0.14

	// Cast-iron sole and cheeks.
	local.castIron.AddBox(-length*0.5, 0, -w*0.5, length*0.5, h*0.42, w*0.5)
	local.castIron.AddBox(-length*0.44, h*0.42, -w*0.5, length*0.44, h*1.05, -w*0.38)
	local.castIron.AddBox(-length*0.44, h*0.42, w*0.38, length*0.44, h*1.05, w*0.5)
	// Frog and lever cap.
	local.castIron.AddOrientedBox([3]float64{-length * 0.04, h * 1.15, 0}, [3]float64{length * 0.34, h * 0.36, w * 0.72}, 0, 0, -0.58)
	// Steel cutting iron & chipbreaker.
	local.steel.AddOrientedBox([3]float64{length * 0.02, h * 1.45, 0}, [3]float64{length * 0.44, h * 0.14, w * 0.70}, 0, 0, -0.68)
	// Brass depth adjustment wheel and lever cap cam.
	local.brass.AddCylinderBetween([3]float64{-length * 0.15, h * 0.85, 0}, [3]float64{-length * 0.19, h * 0.85, 0}, h*0.34, h*0.34, 10, true, true)
	local.brass.AddBox(-length*0.02, h*1.38, -w*0.26, length*0.06, h*1.58, w*0.26)
	// Turned walnut front knob.
	local.walnutWood.AddLathe(length*0.31, h*0.42, 0, [][2]float64{
		{w * 0.24, 0},
		{w * 0.20, h * 0.35},
		{w * 0.34, h * 0.95},
		{w * 0.28, h * 1.32},
		{0.002, h * 1.44},
	}, 10, true, true)
	local.brass.AddCylinder(length*0.31, h*0.42, 0, w*0.26, w*0.26, h*0.14, 10, true, true)
	// Angled rear walnut tote handle.
	local.walnutWood.AddCylinderBetween([3]float64{-length * 0.34, h * 0.45, 0}, [3]float64{-length * 0.44, h * 1.95, 0}, w*0.20, w*0.24, 8, true, true)
	local.walnutWood.AddSphere([3]float64{-length * 0.45, h * 2.02, 0}, w*0.26, w*0.22, w*0.22, 5, 8)

	crpnAppendSet(bs, &local, origin, 0, ry, 0, 1.0)
}

// crpnAddChisel builds a bevel-edge carpenter's chisel lying horizontally along +X.
func crpnAddChisel(bs *crpnBuilderSet, origin [3]float64, length, bladeW, ry float64) {
	var local crpnBuilderSet
	handleL := length * 0.46
	bladeL := length * 0.54
	r := max(0.011, bladeW*0.62)

	// Turned walnut handle.
	local.walnutWood.addLatheX(-handleL, r, 0, [][2]float64{
		{r * 0.55, 0},
		{r * 0.95, handleL * 0.22},
		{r * 0.85, handleL * 0.65},
		{r * 0.68, handleL * 0.88},
		{r * 0.72, handleL},
	}, 8, true, true)
	// Brass ferrule & hoop.
	local.brass.AddCylinderBetween([3]float64{-0.002, r, 0}, [3]float64{0.016, r, 0}, r*0.74, r*0.68, 8, true, true)
	local.brass.AddCylinderBetween([3]float64{-handleL, r, 0}, [3]float64{-handleL + 0.010, r, 0}, r*0.64, r*0.66, 8, true, true)
	// Ground steel tang and beveled blade.
	local.steel.AddBox(0.016, r-0.003, -bladeW*0.5, bladeL, r+0.003, bladeW*0.5)
	local.steel.AddBox(bladeL, r-0.002, -bladeW*0.5, bladeL+0.014, r+0.001, bladeW*0.5)

	crpnAppendSet(bs, &local, origin, 0, ry, 0, 1.0)
}

// crpnAddMallet builds a joiner's wooden mallet resting on its cheek at y = 0.
func crpnAddMallet(bs *crpnBuilderSet, origin [3]float64, ry float64) {
	var local crpnBuilderSet
	// Angled walnut head.
	local.walnutWood.AddOrientedBox([3]float64{0.11, 0.038, 0}, [3]float64{0.078, 0.072, 0.132}, 0, 0, 0)
	// Maple mortised handle.
	local.benchWood.AddBox(-0.18, 0.024, -0.014, 0.12, 0.052, 0.014)
	crpnAppendSet(bs, &local, origin, 0, ry, 0, 1.0)
}

// crpnAddTrySquare builds a rosewood/walnut stock with brass wear strip and steel blade.
func crpnAddTrySquare(bs *crpnBuilderSet, origin [3]float64, ry float64) {
	var local crpnBuilderSet
	local.walnutWood.AddBox(0, 0, 0, 0.032, 0.016, 0.16)
	local.brass.AddBox(0.030, 0.001, 0, 0.035, 0.015, 0.16)
	local.steel.AddBox(0.032, 0.006, 0, 0.25, 0.010, 0.036)
	crpnAppendSet(bs, &local, origin, 0, ry, 0, 1.0)
}

// crpnAddFClamp builds a steel bar F-clamp with cast-iron jaws and walnut screw handle.
func crpnAddFClamp(bs *crpnBuilderSet, origin [3]float64, barLen, jawDepth, rx, ry, rz float64) {
	var local crpnBuilderSet
	// Flat steel bar.
	local.steel.AddBox(-0.008, 0, -0.004, 0.008, barLen, 0.004)
	// Fixed upper jaw.
	local.castIron.AddBox(-0.014, barLen-0.026, -0.012, jawDepth, barLen, 0.012)
	// Sliding lower jaw.
	slideY := barLen * 0.42
	local.castIron.AddBox(-0.014, slideY-0.024, -0.012, jawDepth, slideY, 0.012)
	// Brass/steel screw spindle & walnut handle.
	local.brass.AddCylinder(jawDepth-0.016, slideY-0.06, 0, 0.006, 0.006, 0.11, 8, true, true)
	local.walnutWood.AddCylinder(jawDepth-0.016, slideY-0.14, 0, 0.014, 0.012, 0.085, 8, true, true)

	crpnAppendSet(bs, &local, origin, rx, ry, rz, 1.0)
}

// crpnAddHandSaw builds a crosscut or backsaw centered in XY, thickness along Z.
func crpnAddHandSaw(bs *crpnBuilderSet, origin [3]float64, bladeLen, bladeW, rx, ry, rz float64, brassBack bool) {
	var local crpnBuilderSet
	// Tapered steel blade.
	local.steel.AddBox(0, -bladeW*0.42, -0.0018, bladeLen, bladeW*0.42, 0.0018)
	if brassBack {
		local.brass.AddBox(-0.01, bladeW*0.36, -0.005, bladeLen, bladeW*0.48, 0.005)
	}
	// Carved walnut handle frame with grip cutout.
	local.walnutWood.AddBox(-0.11, -bladeW*0.48, -0.011, 0.03, bladeW*0.48, 0.011)
	local.walnutWood.AddBox(-0.14, -bladeW*0.36, -0.010, -0.10, bladeW*0.36, 0.010)
	// Brass split-nut rivets.
	local.brass.AddCylinderBetween([3]float64{-0.015, bladeW * 0.22, -0.013}, [3]float64{-0.015, bladeW * 0.22, 0.013}, 0.007, 0.007, 8, true, true)
	local.brass.AddCylinderBetween([3]float64{-0.015, -bladeW * 0.22, -0.013}, [3]float64{-0.015, -bladeW * 0.22, 0.013}, 0.007, 0.007, 8, true, true)

	crpnAppendSet(bs, &local, origin, rx, ry, rz, 1.0)
}

// crpnAddSawdustPile adds an organic multi-lobe wood shavings / sawdust mound.
func crpnAddSawdustPile(bs *crpnBuilderSet, center [3]float64, radius, height float64, rng *crpnRNG) {
	bs.sawdust.AddCylinder(center[0], center[1], center[2], radius, radius*0.24, height, 10, true, true)
	for i := range 4 {
		ang := float64(i)*math.Pi*0.5 + rng.RangeF(-0.35, 0.35)
		dist := radius * rng.RangeF(0.32, 0.62)
		r := radius * rng.RangeF(0.30, 0.50)
		h := height * rng.RangeF(0.42, 0.72)
		bs.sawdust.AddCylinder(center[0]+math.Cos(ang)*dist, center[1], center[2]+math.Sin(ang)*dist, r, r*0.2, h, 8, true, true)
	}
}

// crpnAddGooseneckLamp adds an articulated workshop task lamp with cast-iron
// shade and glowing warm bulb, mounted at base and reaching toward target.
func crpnAddGooseneckLamp(bs *crpnBuilderSet, base, elbow, head [3]float64, shadeR float64) {
	bs.castIron.AddCylinder(base[0], base[1], base[2], 0.042, 0.032, 0.028, 10, true, true)
	bs.hose.AddTubePath([][3]float64{
		{base[0], base[1] + 0.025, base[2]},
		elbow,
		{head[0], head[1] + 0.06, head[2]},
	}, 0.011, 8)
	bs.brass.AddSphere(elbow, 0.018, 0.018, 0.018, 5, 8)
	// Conical enamel shade.
	bs.castIron.AddCylinder(head[0], head[1]-0.05, head[2], shadeR, shadeR*0.32, 0.11, 12, false, true)
	bs.brass.AddCylinder(head[0], head[1]+0.055, head[2], shadeR*0.34, shadeR*0.28, 0.025, 10, true, true)
	// Glowing warm filament bulb inside shade.
	bs.warmLamp.AddSphere([3]float64{head[0], head[1] - 0.025, head[2]}, shadeR*0.42, shadeR*0.48, shadeR*0.42, 6, 10)
}

// crpnAddPendantLamp adds a suspended workshop industrial enamel pendant lamp.
func crpnAddPendantLamp(bs *crpnBuilderSet, topY, lampY, cx, cz, shadeR float64) {
	bs.hose.AddCylinder(cx, lampY+0.12, cz, 0.008, 0.008, max(0.05, topY-(lampY+0.12)), 8, true, true)
	bs.brass.AddCylinder(cx, lampY+0.09, cz, 0.032, 0.026, 0.05, 10, true, true)
	bs.castIron.AddCylinder(cx, lampY, cz, shadeR, shadeR*0.28, 0.11, 14, false, true)
	bs.warmLamp.AddSphere([3]float64{cx, lampY + 0.01, cz}, shadeR*0.34, shadeR*0.38, shadeR*0.34, 6, 10)
}

// -----------------------------------------------------------------------------
// Top-level builder
// -----------------------------------------------------------------------------

// BuildCarpenter generates a deterministic procedural master carpenter & woodshop
// prop asset aligned flush to y = 0 with clean UVs, outward unit normals,
// tangents, and multi-material PBR slots.
func BuildCarpenter(opts CarpenterOptions) (*scenemodel.Built, CarpenterReport, error) {
	norm, err := crpnResolveOptions(opts)
	if err != nil {
		return nil, CarpenterReport{}, err
	}

	rng := crpnNewRNG(norm.seed)
	var bs crpnBuilderSet

	switch norm.preset {
	case CarpenterTypeJoinerWorkbench:
		crpnBuildJoinerWorkbench(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CarpenterTypeBandSaw:
		crpnBuildBandSaw(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CarpenterTypeLumberRack:
		crpnBuildLumberRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CarpenterTypeToolPegboard:
		crpnBuildToolPegboard(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CarpenterTypeWoodLathe:
		crpnBuildWoodLathe(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CarpenterTypeSawhorsePair:
		crpnBuildSawhorsePair(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CarpenterTypeDustCollector:
		crpnBuildDustCollector(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CarpenterTypeCarpenterShop:
		crpnBuildCarpenterShop(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := crpnSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type crpnSlot struct {
		name      string
		builder   *crpnMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []crpnSlot{
		{
			name:      "laminated_maple",
			builder:   &bs.benchWood,
			color:     math3d.Vec4{X: pal.benchRGB[0], Y: pal.benchRGB[1], Z: pal.benchRGB[2], W: 1.0},
			roughness: pal.benchRough,
			metallic:  0.02,
		},
		{
			name:      "rough_lumber",
			builder:   &bs.lumberWood,
			color:     math3d.Vec4{X: pal.lumberRGB[0], Y: pal.lumberRGB[1], Z: pal.lumberRGB[2], W: 1.0},
			roughness: pal.lumberRough,
			metallic:  0.01,
		},
		{
			name:      "dark_walnut",
			builder:   &bs.walnutWood,
			color:     math3d.Vec4{X: pal.walnutRGB[0], Y: pal.walnutRGB[1], Z: pal.walnutRGB[2], W: 1.0},
			roughness: pal.walnutRough,
			metallic:  0.02,
		},
		{
			name:      "cast_iron_paint",
			builder:   &bs.castIron,
			color:     math3d.Vec4{X: pal.castIronRGB[0], Y: pal.castIronRGB[1], Z: pal.castIronRGB[2], W: 1.0},
			roughness: pal.castIronRough,
			metallic:  0.62,
		},
		{
			name:      "ground_steel",
			builder:   &bs.steel,
			color:     math3d.Vec4{X: pal.steelRGB[0], Y: pal.steelRGB[1], Z: pal.steelRGB[2], W: 1.0},
			roughness: pal.steelRough,
			metallic:  0.90,
		},
		{
			name:      "brushed_brass",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: pal.brassRough,
			metallic:  0.93,
		},
		{
			name:      "canvas_filter",
			builder:   &bs.canvas,
			color:     math3d.Vec4{X: pal.canvasRGB[0], Y: pal.canvasRGB[1], Z: pal.canvasRGB[2], W: 1.0},
			roughness: 0.88,
			metallic:  0.00,
		},
		{
			name:      "rubber_hose",
			builder:   &bs.hose,
			color:     math3d.Vec4{X: pal.hoseRGB[0], Y: pal.hoseRGB[1], Z: pal.hoseRGB[2], W: 1.0},
			roughness: 0.72,
			metallic:  0.04,
		},
		{
			name:      "sawdust_shavings",
			builder:   &bs.sawdust,
			color:     math3d.Vec4{X: pal.sawdustRGB[0], Y: pal.sawdustRGB[1], Z: pal.sawdustRGB[2], W: 1.0},
			roughness: 0.90,
			metallic:  0.00,
		},
		{
			name:      "pegboard_panel",
			builder:   &bs.pegboard,
			color:     math3d.Vec4{X: pal.pegboardRGB[0], Y: pal.pegboardRGB[1], Z: pal.pegboardRGB[2], W: 1.0},
			roughness: 0.74,
			metallic:  0.02,
		},
		{
			name:      "shop_floor",
			builder:   &bs.floor,
			color:     math3d.Vec4{X: pal.floorRGB[0], Y: pal.floorRGB[1], Z: pal.floorRGB[2], W: 1.0},
			roughness: 0.66,
			metallic:  0.02,
		},
		{
			name:      "shop_lamp_warm",
			builder:   &bs.warmLamp,
			color:     math3d.Vec4{X: pal.lampRGB[0], Y: pal.lampRGB[1], Z: pal.lampRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.lampRGB[0] * pal.lampGain,
				Y: pal.lampRGB[1] * pal.lampGain,
				Z: pal.lampRGB[2] * pal.lampGain,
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
			return nil, CarpenterReport{}, fmt.Errorf("scene: carpenter %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, CarpenterReport{}, fmt.Errorf("scene: carpenter %q produced no geometry", norm.preset)
	}

	nodeName := "carpenter_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, CarpenterReport{}, err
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

	report := CarpenterReport{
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
// 1. Joiner's Workbench
// -----------------------------------------------------------------------------

func crpnBuildJoinerWorkbench(bs *crpnBuilderSet, w, d, h float64, rng *crpnRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	benchTopY := 0.88
	slabT := 0.095
	legW := 0.105

	// Heavy mortise-and-tenon trestle legs.
	legX := halfW - 0.22
	legZ := halfD - 0.12
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * legX
			lz := sz * legZ
			bs.benchWood.AddBox(lx-legW*0.5, 0, lz-legW*0.5, lx+legW*0.5, benchTopY-slabT, lz+legW*0.5)
		}
		// End trestle rails (bottom & top).
		lx := sx * legX
		bs.benchWood.AddBox(lx-0.042, 0.18, -legZ, lx+0.042, 0.27, legZ)
		bs.benchWood.AddBox(lx-0.042, benchTopY-slabT-0.11, -legZ, lx+0.042, benchTopY-slabT, legZ)
		// Walnut wedged tenon keys on outer leg faces.
		bs.walnutWood.AddBox(lx+sx*0.052, 0.20, -legZ+0.08, lx+sx*0.072, 0.25, -legZ+0.12)
		bs.walnutWood.AddBox(lx+sx*0.052, 0.20, legZ-0.12, lx+sx*0.072, 0.25, legZ-0.08)
	}

	// Longitudinal lower stretchers & slatted storage shelf.
	bs.benchWood.AddBox(-legX, 0.20, -legZ+0.05, legX, 0.27, -legZ+0.11)
	bs.benchWood.AddBox(-legX, 0.20, legZ-0.11, legX, 0.27, legZ-0.05)
	for i := range 6 {
		frac := (float64(i) + 0.5) / 6.0
		z := -legZ + 0.09 + frac*(2*legZ-0.18)
		bs.lumberWood.AddBox(-legX+0.04, 0.27, z-0.038, legX-0.04, 0.295, z+0.038)
	}

	// Laminated maple workbench top slab + recessed rear tool well.
	wellZ := -halfD + 0.15
	bs.benchWood.AddBox(-halfW+0.05, benchTopY-slabT, wellZ, halfW-0.05, benchTopY, halfD)
	// Rear tool well floor and back lip.
	bs.benchWood.AddBox(-halfW+0.05, benchTopY-slabT, -halfD, halfW-0.05, benchTopY-0.045, wellZ)
	bs.benchWood.AddBox(-halfW+0.05, benchTopY-0.045, -halfD, halfW-0.05, benchTopY+0.018, -halfD+0.032)
	// Contrasting dark walnut breadboard end caps.
	bs.walnutWood.AddBox(-halfW, benchTopY-slabT-0.004, -halfD, -halfW+0.05, benchTopY+0.002, halfD)
	bs.walnutWood.AddBox(halfW-0.05, benchTopY-slabT-0.004, -halfD, halfW, benchTopY+0.002, halfD)

	// Row of bench dog holes & raised brushed-brass bench dogs.
	for i := range 6 {
		dx := -halfW + 0.26 + float64(i)*0.30
		dz := halfD - 0.11
		bs.walnutWood.AddBox(dx-0.015, benchTopY-0.004, dz-0.015, dx+0.015, benchTopY+0.003, dz+0.015)
		if i == 1 || i == 4 {
			bs.brass.AddBox(dx-0.013, benchTopY, dz-0.013, dx+0.013, benchTopY+0.028, dz+0.013)
		}
	}

	// Front face vise (left front): maple chop, cast-iron backing, steel guide rods, brass lead screw & handle.
	viseX := -halfW + 0.44
	viseZ := halfD + 0.065
	bs.benchWood.AddBox(viseX-0.21, benchTopY-0.16, viseZ, viseX+0.21, benchTopY-0.006, viseZ+0.048)
	bs.castIron.AddBox(viseX-0.19, benchTopY-0.145, viseZ+0.048, viseX+0.19, benchTopY-0.035, viseZ+0.072)
	for _, side := range []float64{-0.12, 0.12} {
		bs.steel.AddCylinderBetween([3]float64{viseX + side, benchTopY - 0.09, halfD - 0.04}, [3]float64{viseX + side, benchTopY - 0.09, viseZ + 0.075}, 0.011, 0.011, 8, true, true)
	}
	bs.brass.AddCylinderBetween([3]float64{viseX, benchTopY - 0.09, halfD - 0.04}, [3]float64{viseX, benchTopY - 0.09, viseZ + 0.125}, 0.016, 0.016, 10, true, true)
	bs.brass.AddCylinderBetween([3]float64{viseX, benchTopY - 0.09, viseZ + 0.105}, [3]float64{viseX, benchTopY - 0.09, viseZ + 0.135}, 0.026, 0.026, 10, true, true)
	// Sliding vise handle bar with brass end knobs.
	handleAng := rng.RangeF(-0.35, 0.35)
	hDir := [3]float64{math.Cos(handleAng) * 0.16, math.Sin(handleAng) * 0.16, 0}
	hCenter := [3]float64{viseX, benchTopY - 0.09, viseZ + 0.12}
	bs.walnutWood.AddCylinderBetween(crpnVecSub(hCenter, hDir), crpnVecAdd(hCenter, hDir), 0.011, 0.011, 8, true, true)
	bs.brass.AddSphere(crpnVecSub(hCenter, hDir), 0.017, 0.017, 0.017, 5, 8)
	bs.brass.AddSphere(crpnVecAdd(hCenter, hDir), 0.017, 0.017, 0.017, 5, 8)

	// Right-end tail vise.
	bs.benchWood.AddBox(halfW+0.03, benchTopY-0.12, halfD-0.28, halfW+0.085, benchTopY-0.004, halfD-0.02)
	bs.brass.AddCylinderBetween([3]float64{halfW, benchTopY - 0.065, halfD - 0.15}, [3]float64{halfW + 0.135, benchTopY - 0.065, halfD - 0.15}, 0.015, 0.015, 10, true, true)
	bs.walnutWood.AddCylinderBetween([3]float64{halfW + 0.12, benchTopY - 0.18, halfD - 0.15}, [3]float64{halfW + 0.12, benchTopY + 0.05, halfD - 0.15}, 0.010, 0.010, 8, true, true)

	// Workpiece board clamped on the benchtop with F-clamps.
	boardOff := rng.RangeF(-0.08, 0.08)
	bs.lumberWood.AddBox(-0.42+boardOff, benchTopY, -0.02, 0.48+boardOff, benchTopY+0.036, 0.24)
	crpnAddFClamp(bs, [3]float64{-0.26 + boardOff, benchTopY - 0.14, 0.24}, 0.24, 0.09, 0, math.Pi, 0)
	crpnAddFClamp(bs, [3]float64{0.34 + boardOff, benchTopY - 0.14, 0.24}, 0.24, 0.09, 0, math.Pi, 0)

	// Hand plane, mallet, chisels, try square, and sawdust shavings on benchtop.
	crpnAddHandPlane(bs, [3]float64{0.62, benchTopY, 0.10}, 0.30, -0.35+rng.RangeF(-0.12, 0.12))
	crpnAddMallet(bs, [3]float64{-0.66, benchTopY, 0.14}, 0.42+rng.RangeF(-0.15, 0.15))
	crpnAddTrySquare(bs, [3]float64{0.18, benchTopY, -0.18}, 0.12+rng.RangeF(-0.08, 0.08))
	for i := range 3 {
		crpnAddChisel(bs, [3]float64{-0.52 + float64(i)*0.16, benchTopY - 0.044, -halfD + 0.085}, 0.24-float64(i)*0.015, 0.022-float64(i)*0.004, 0.04*float64(i-1))
	}
	crpnAddSawdustPile(bs, [3]float64{0.08, benchTopY, 0.12}, 0.12, 0.022, rng)
	crpnAddSawdustPile(bs, [3]float64{-0.35, 0.0, 0.18}, 0.16, 0.032, rng)

	// Lower shelf props: spare walnut billets & rolled tan canvas tool roll.
	bs.walnutWood.AddBox(-0.62, 0.295, -0.16, -0.04, 0.345, 0.06)
	bs.walnutWood.AddBox(-0.58, 0.345, -0.12, -0.10, 0.385, 0.03)
	bs.canvas.AddCylinderBetween([3]float64{0.18, 0.355, -0.10}, [3]float64{0.64, 0.355, -0.06}, 0.060, 0.060, 12, true, true)
	bs.hose.AddTorus([3]float64{0.30, 0.355, -0.09}, 0.062, 0.006, 12, 6, 0, 0, math.Pi*0.5)
	bs.hose.AddTorus([3]float64{0.52, 0.355, -0.07}, 0.062, 0.006, 12, 6, 0, 0, math.Pi*0.5)

	// Articulated gooseneck overhead task lamp mounted on rear-left corner.
	lampTop := min(h, benchTopY+0.68)
	crpnAddGooseneckLamp(bs,
		[3]float64{-halfW + 0.16, benchTopY, -halfD + 0.06},
		[3]float64{-halfW + 0.26, benchTopY + (lampTop-benchTopY)*0.68, -halfD + 0.08},
		[3]float64{-halfW + 0.56, lampTop - 0.12, -0.04},
		0.115,
	)
}

// -----------------------------------------------------------------------------
// 2. Vertical Cast-Iron Band Saw
// -----------------------------------------------------------------------------

func crpnBuildBandSaw(bs *crpnBuilderSet, w, d, h float64, rng *crpnRNG) {
	// Heavy flared cast-iron base pedestal & rubber leveling pads.
	for _, sx := range []float64{-0.26, 0.26} {
		for _, sz := range []float64{-0.24, 0.24} {
			bs.hose.AddCylinder(sx, 0, sz, 0.036, 0.032, 0.024, 10, true, true)
		}
	}
	bs.castIron.AddBox(-0.30, 0.024, -0.28, 0.30, 0.10, 0.28)
	bs.castIron.AddBox(-0.26, 0.10, -0.24, 0.26, 0.50, 0.24)

	// Lower wheel housing cabinet with recessed front door & brass latch.
	bs.castIron.AddBox(-0.34, 0.48, -0.15, 0.32, 0.94, 0.15)
	bs.castIron.AddBox(-0.30, 0.52, 0.15, 0.28, 0.90, 0.175)
	bs.brass.AddCylinderBetween([3]float64{0.23, 0.71, 0.175}, [3]float64{0.23, 0.71, 0.21}, 0.016, 0.012, 8, true, true)

	// Curved C-frame cast-iron neck column on the left side.
	bs.castIron.AddBox(-0.34, 0.94, -0.12, -0.14, 1.48, 0.12)
	bs.castIron.AddBox(-0.31, 0.94, -0.09, -0.12, 1.48, 0.09)

	// Upper wheel housing & top tension handwheel.
	bs.castIron.AddBox(-0.34, 1.46, -0.15, 0.32, 1.88, 0.15)
	bs.castIron.AddBox(-0.30, 1.50, 0.15, 0.28, 1.84, 0.175)
	bs.brass.AddCylinderBetween([3]float64{0.23, 1.67, 0.175}, [3]float64{0.23, 1.67, 0.21}, 0.016, 0.012, 8, true, true)
	// Tension screw & spoked brass/cast-iron star wheel.
	bs.steel.AddCylinder(-0.02, 1.88, 0, 0.014, 0.014, 0.08, 10, true, true)
	bs.brass.AddTorus([3]float64{-0.02, 1.95, 0}, 0.068, 0.012, 14, 6, 0, 0, 0)
	bs.brass.AddCylinderBetween([3]float64{-0.085, 1.95, 0}, [3]float64{0.045, 1.95, 0}, 0.008, 0.008, 8, true, true)
	bs.brass.AddCylinderBetween([3]float64{-0.02, 1.95, -0.065}, [3]float64{-0.02, 1.95, 0.065}, 0.008, 0.008, 8, true, true)

	// Ground steel saw table on trunnion cradle.
	tableY := 1.02
	bs.castIron.AddBox(0.02, 0.92, -0.12, 0.26, tableY-0.036, 0.12)
	bs.steel.AddBox(-0.08, tableY-0.036, -0.26, 0.44, tableY, 0.26)
	// Front rip-fence rail & tall steel rip fence with brass lock lever.
	bs.steel.AddBox(-0.10, tableY-0.042, 0.26, 0.46, tableY-0.008, 0.295)
	fenceX := 0.24 + rng.RangeF(-0.04, 0.04)
	bs.steel.AddBox(fenceX, tableY, -0.25, fenceX+0.026, tableY+0.11, 0.28)
	bs.castIron.AddBox(fenceX-0.01, tableY-0.03, 0.25, fenceX+0.036, tableY+0.05, 0.31)
	bs.brass.AddCylinderBetween([3]float64{fenceX + 0.013, tableY + 0.01, 0.31}, [3]float64{fenceX + 0.013, tableY + 0.01, 0.36}, 0.012, 0.010, 8, true, true)

	// Blade guide post, upper/lower steel guide blocks, and vertical band blade.
	bladeX := 0.14
	bs.steel.AddBox(bladeX-0.05, 1.18, -0.035, bladeX-0.018, 1.48, 0.035)
	bs.castIron.AddBox(bladeX-0.055, 1.16, -0.045, bladeX+0.025, 1.24, 0.045)
	bs.brass.AddCylinderBetween([3]float64{bladeX + 0.025, 1.20, 0}, [3]float64{bladeX + 0.06, 1.20, 0}, 0.011, 0.011, 8, true, true)
	// Band saw steel blade running through table throat.
	bs.steel.AddBox(bladeX-0.002, 0.90, -0.008, bladeX+0.002, 1.48, 0.008)

	// Rear electric motor & belt guard.
	bs.castIron.AddCylinderBetween([3]float64{-0.20, 0.34, -0.24}, [3]float64{-0.20, 0.34, -0.44}, 0.11, 0.105, 14, true, true)
	for i := range 5 {
		z := -0.26 - float64(i)*0.036
		bs.castIron.AddTorus([3]float64{-0.20, 0.34, z}, 0.112, 0.007, 14, 5, math.Pi*0.5, 0, 0)
	}
	// Dust chute & flexible black hose stub.
	bs.steel.AddCylinderBetween([3]float64{-0.28, 0.56, -0.14}, [3]float64{-0.42, 0.52, -0.24}, 0.048, 0.048, 10, true, true)
	bs.hose.AddTubePath([][3]float64{
		{-0.42, 0.52, -0.24},
		{-0.46, 0.32, -0.30},
		{-0.40, 0.08, -0.34},
	}, 0.046, 10)

	// Partially cut lumber board on the table + sawdust pile on floor.
	bs.lumberWood.AddBox(bladeX+0.006, tableY, -0.14, fenceX-0.004, tableY+0.044, 0.22)
	crpnAddSawdustPile(bs, [3]float64{0.12, 0.0, 0.24}, 0.18, 0.036, rng)

	// Flexible gooseneck work lamp illuminating the blade cut line.
	crpnAddGooseneckLamp(bs,
		[3]float64{-0.18, 1.46, 0.12},
		[3]float64{-0.06, 1.56, 0.24},
		[3]float64{0.10, 1.42, 0.18},
		0.078,
	)
	_ = w
	_ = d
	_ = h
}

// -----------------------------------------------------------------------------
// 3. Cantilever Lumber Storage Rack
// -----------------------------------------------------------------------------

func crpnBuildLumberRack(bs *crpnBuilderSet, w, d, h float64, rng *crpnRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	numPosts := 3
	postX := []float64{-halfW + 0.34, 0, halfW - 0.34}
	backZ := -halfD + 0.10

	// Floor skids, upright laminated timber columns, rear cross-braces, and top canopy beam.
	for i := range numPosts {
		px := postX[i]
		// Heavy floor skid foot.
		bs.benchWood.AddBox(px-0.055, 0, -halfD, px+0.055, 0.08, halfD)
		// Upright column.
		bs.benchWood.AddBox(px-0.05, 0.08, backZ-0.05, px+0.05, h-0.06, backZ+0.05)
		// Rear diagonal gusset from foot to column.
		bs.castIron.AddBeamBetween([3]float64{px, 0.08, halfD - 0.10}, [3]float64{px, 0.52, backZ + 0.04}, 0.042, 0.036)
		// Brass species/capacity tag on upper upright.
		bs.brass.AddBox(px-0.038, h-0.24, backZ+0.05, px+0.038, h-0.18, backZ+0.058)
	}
	// Longitudinal rear tie rails and X-bracing.
	bs.benchWood.AddBox(postX[0], 0.16, backZ-0.04, postX[2], 0.24, backZ+0.04)
	bs.benchWood.AddBox(postX[0], h-0.12, backZ-0.05, postX[2], h-0.04, backZ+0.05)
	bs.steel.AddBeamBetween([3]float64{postX[0], 0.24, backZ - 0.04}, [3]float64{postX[1], h - 0.12, backZ - 0.04}, 0.022, 0.012)
	bs.steel.AddBeamBetween([3]float64{postX[1], 0.24, backZ - 0.04}, [3]float64{postX[2], h - 0.12, backZ - 0.04}, 0.022, 0.012)

	// 4 cantilevered steel arm tiers loaded with rough-sawn lumber & dark walnut planks.
	tierYs := []float64{0.46, 0.90, 1.34, 1.76}
	for ti, ty := range tierYs {
		armLen := d - 0.18 - float64(ti)*0.03
		for _, px := range postX {
			bs.castIron.AddBox(px-0.032, ty-0.032, backZ+0.04, px+0.032, ty+0.016, backZ+0.04+armLen)
			// Angled steel stop lip at tip of arm.
			bs.castIron.AddBox(px-0.032, ty, backZ+armLen+0.02, px+0.032, ty+0.065, backZ+armLen+0.048)
			bs.brass.AddCylinderBetween([3]float64{px - 0.04, ty - 0.01, backZ + 0.02}, [3]float64{px + 0.04, ty - 0.01, backZ + 0.02}, 0.009, 0.009, 6, true, true)
		}

		// Stack 3–5 planks per tier with seed-varied overhang & stickers.
		layers := 3 + rng.IntN(3)
		curY := ty + 0.016
		for li := range layers {
			plankT := 0.034 + rng.RangeF(0, 0.012)
			plankD := min(armLen-0.08, 0.18+rng.RangeF(0, 0.14))
			overL := rng.RangeF(-0.14, 0.16)
			overR := rng.RangeF(-0.14, 0.16)
			z0 := backZ + 0.08 + rng.RangeF(0, max(0.01, armLen-plankD-0.10))
			useWalnut := (ti+li)%3 == 1
			if useWalnut {
				bs.walnutWood.AddBox(-halfW+0.10+overL, curY, z0, halfW-0.10+overR, curY+plankT, z0+plankD)
			} else {
				bs.lumberWood.AddBox(-halfW+0.10+overL, curY, z0, halfW-0.10+overR, curY+plankT, z0+plankD)
			}
			curY += plankT
			// Small drying stickers between layers.
			if li < layers-1 {
				for _, sx := range []float64{-0.65, 0.0, 0.65} {
					bs.benchWood.AddBox(sx-0.014, curY, z0+0.02, sx+0.014, curY+0.012, z0+plankD-0.02)
				}
				curY += 0.012
			}
		}
	}

	// Vertical dowel & offcut bin on right end.
	binX := halfW - 0.16
	bs.benchWood.AddBox(binX-0.12, 0.08, backZ+0.06, binX+0.12, 0.56, backZ+0.34)
	for i := range 5 {
		dx := binX - 0.07 + float64(i)*0.034
		dz := backZ + 0.14 + rng.RangeF(0, 0.12)
		dh := 1.15 + rng.RangeF(0, 0.45)
		bs.lumberWood.AddCylinder(dx, 0.10, dz, 0.012, 0.012, dh, 8, true, true)
	}

	// Hanging crosscut saw on left upright.
	crpnAddHandSaw(bs, [3]float64{-halfW + 0.22, 1.18, backZ + 0.12}, 0.56, 0.13, 0, math.Pi*0.5, -math.Pi*0.5, false)

	// Overhead canopy bar with two warm workshop tube lights.
	for _, px := range []float64{postX[0], postX[2]} {
		bs.castIron.AddBox(px-0.026, h-0.06, backZ, px+0.026, h, halfD-0.04)
	}
	bs.castIron.AddBox(postX[0]-0.04, h-0.055, halfD-0.12, postX[2]+0.04, h, halfD-0.02)
	bs.warmLamp.AddCylinderBetween([3]float64{postX[0] + 0.08, h - 0.062, halfD - 0.07}, [3]float64{-0.08, h - 0.062, halfD - 0.07}, 0.018, 0.018, 10, true, true)
	bs.warmLamp.AddCylinderBetween([3]float64{0.08, h - 0.062, halfD - 0.07}, [3]float64{postX[2] - 0.08, h - 0.062, halfD - 0.07}, 0.018, 0.018, 10, true, true)
}

// -----------------------------------------------------------------------------
// 4. Hand-Plane & Chisel Tool Pegboard Wall
// -----------------------------------------------------------------------------

func crpnBuildToolPegboard(bs *crpnBuilderSet, w, d, h float64, rng *crpnRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	boardZ := -0.04

	// Freestanding maple trestle feet & outer cabinet frame.
	for _, sx := range []float64{-1, 1} {
		fx := sx * (halfW - 0.08)
		bs.benchWood.AddBox(fx-0.042, 0, -halfD, fx+0.042, 0.065, halfD)
		bs.benchWood.AddBox(fx-0.036, 0.065, boardZ-0.036, fx+0.036, h-0.04, boardZ+0.036)
		bs.benchWood.AddBeamBetween([3]float64{fx, 0.065, halfD - 0.04}, [3]float64{fx, 0.42, boardZ + 0.03}, 0.034, 0.034)
	}
	// Top valance hood & bottom tool tray shelf.
	bs.benchWood.AddBox(-halfW, h-0.08, boardZ-0.04, halfW, h, halfD-0.02)
	bs.benchWood.AddBox(-halfW, 0.42, boardZ-0.04, halfW, 0.46, halfD-0.04)
	bs.benchWood.AddBox(-halfW, 0.46, halfD-0.07, halfW, 0.51, halfD-0.04)

	// Pegboard backing panel & French-cleat horizontal strips.
	bs.pegboard.AddBox(-halfW+0.04, 0.46, boardZ-0.02, halfW-0.04, h-0.08, boardZ+0.01)
	for _, cy := range []float64{0.76, 1.08, 1.38} {
		bs.benchWood.AddBox(-halfW+0.06, cy, boardZ+0.01, halfW-0.06, cy+0.038, boardZ+0.028)
	}

	// Row of 3 hand planes resting on angled maple tills (top-left).
	for i := range 3 {
		px := -halfW + 0.24 + float64(i)*0.22
		bs.benchWood.AddBox(px-0.08, 1.34, boardZ+0.028, px+0.08, 1.365, boardZ+0.14)
		planeLen := 0.22 + float64(i)*0.05
		crpnAddHandPlane(bs, [3]float64{px, 1.365, boardZ + 0.085}, planeLen, math.Pi*0.5+rng.RangeF(-0.06, 0.06))
	}

	// Rack of 5 graduated chisels (center-right).
	rackX0 := 0.04
	bs.benchWood.AddBox(rackX0, 1.34, boardZ+0.028, rackX0+0.44, 1.375, boardZ+0.095)
	for i := range 5 {
		cx := rackX0 + 0.05 + float64(i)*0.085
		chiselL := 0.24 - float64(i)*0.016
		bs.walnutWood.AddCylinder(cx, 1.375, boardZ+0.062, 0.014, 0.011, chiselL*0.46, 8, true, true)
		bs.brass.AddCylinder(cx, 1.355, boardZ+0.062, 0.012, 0.011, 0.022, 8, true, true)
		bs.steel.AddBox(cx-0.012+float64(i)*0.0014, 1.355-chiselL*0.52, boardZ+0.059, cx+0.012-float64(i)*0.0014, 1.355, boardZ+0.065)
	}

	// Two hanging hand saws (left-middle).
	crpnAddHandSaw(bs, [3]float64{-halfW + 0.26, 1.04, boardZ + 0.048}, 0.52, 0.12, 0, 0, -math.Pi*0.5, false)
	crpnAddHandSaw(bs, [3]float64{-halfW + 0.50, 1.02, boardZ + 0.048}, 0.36, 0.09, 0, 0, -math.Pi*0.5, true)

	// Hanging try square, wooden mallet, and 4 F-clamps on steel rack bar.
	crpnAddTrySquare(bs, [3]float64{-0.10, 0.96, boardZ + 0.035}, 0)
	crpnAddMallet(bs, [3]float64{-0.26, 0.46, boardZ + 0.11}, 0.24+rng.RangeF(-0.12, 0.12))
	bs.steel.AddCylinderBetween([3]float64{0.08, 0.98, boardZ + 0.055}, [3]float64{halfW - 0.14, 0.98, boardZ + 0.055}, 0.009, 0.009, 8, true, true)
	for i := range 4 {
		cx := 0.16 + float64(i)*0.15
		crpnAddFClamp(bs, [3]float64{cx, 0.62 + rng.RangeF(-0.02, 0.02), boardZ + 0.065}, 0.36, 0.09, 0, -math.Pi*0.5, 0)
	}

	// Hanging tan canvas shop apron on right side peg.
	apronX := halfW - 0.02
	bs.brass.AddCylinderBetween([3]float64{apronX - 0.02, 1.24, boardZ}, [3]float64{apronX + 0.06, 1.24, boardZ}, 0.008, 0.008, 8, true, true)
	bs.canvas.AddBox(apronX+0.02, 0.68, boardZ-0.08, apronX+0.05, 1.22, boardZ+0.08)

	// Recessed warm shop downlights under the top valance.
	for _, lx := range []float64{-halfW * 0.48, 0, halfW * 0.48} {
		bs.castIron.AddCylinder(lx, h-0.095, halfD-0.11, 0.044, 0.036, 0.022, 10, true, true)
		bs.warmLamp.AddSphere([3]float64{lx, h - 0.098, halfD - 0.11}, 0.030, 0.016, 0.030, 5, 10)
	}
}

// -----------------------------------------------------------------------------
// 5. Cast-Iron Woodturning Lathe
// -----------------------------------------------------------------------------

func crpnBuildWoodLathe(bs *crpnBuilderSet, w, d, h float64, rng *crpnRNG) {
	halfW := w * 0.5
	bedY := 0.88
	spindleY := bedY + 0.21

	// Two flared cast-iron A-frame leg pedestals with rubber leveling feet.
	for _, sx := range []float64{-1, 1} {
		lx := sx * (halfW - 0.22)
		for _, sz := range []float64{-0.22, 0.22} {
			bs.hose.AddCylinder(lx, 0, sz, 0.032, 0.028, 0.022, 8, true, true)
			bs.castIron.AddBeamBetween([3]float64{lx, 0.022, sz}, [3]float64{lx, bedY - 0.06, sz * 0.42}, 0.065, 0.055)
		}
		bs.castIron.AddBox(lx-0.045, 0.28, -0.18, lx+0.045, 0.35, 0.18)
		bs.castIron.AddBox(lx-0.06, bedY-0.08, -0.13, lx+0.06, bedY-0.02, 0.13)
	}
	// Lower maple tool shelf holding spare blanks and turning gouges.
	bs.benchWood.AddBox(-halfW+0.20, 0.35, -0.16, halfW-0.20, 0.385, 0.16)
	bs.lumberWood.AddCylinderBetween([3]float64{-0.48, 0.42, -0.06}, [3]float64{-0.06, 0.42, -0.04}, 0.034, 0.034, 10, true, true)
	crpnAddChisel(bs, [3]float64{0.18, 0.385, 0.04}, 0.42, 0.020, 0.06)
	crpnAddChisel(bs, [3]float64{0.16, 0.385, -0.05}, 0.38, 0.016, -0.08)

	// Twin ground-steel lathe bed ways & cast-iron bed apron.
	bs.castIron.AddBox(-halfW+0.08, bedY-0.045, -0.11, halfW-0.08, bedY-0.008, 0.11)
	bs.steel.AddBox(-halfW+0.06, bedY-0.008, -0.105, halfW-0.06, bedY+0.012, -0.042)
	bs.steel.AddBox(-halfW+0.06, bedY-0.008, 0.042, halfW-0.06, bedY+0.012, 0.105)

	// Left headstock housing, outboard handwheel, belt guard, and 4-jaw steel chuck.
	headX0 := -halfW + 0.08
	headX1 := headX0 + 0.32
	bs.castIron.AddBox(headX0, bedY+0.012, -0.115, headX1, spindleY+0.13, 0.115)
	// Outboard handwheel.
	bs.castIron.AddTorus([3]float64{headX0 - 0.045, spindleY, 0}, 0.095, 0.014, 14, 6, 0, 0, math.Pi*0.5)
	bs.steel.AddCylinderBetween([3]float64{headX0 - 0.05, spindleY, 0}, [3]float64{headX1 + 0.08, spindleY, 0}, 0.022, 0.022, 10, true, true)
	// Brass speed dial & control switch box with glowing power pilot.
	bs.brass.AddBox(headX0+0.08, bedY+0.08, 0.115, headX0+0.22, bedY+0.18, 0.128)
	bs.castIron.AddBox(headX0+0.02, bedY-0.14, 0.115, headX0+0.16, bedY-0.02, 0.175)
	bs.warmLamp.AddSphere([3]float64{headX0 + 0.12, bedY - 0.06, 0.180}, 0.014, 0.014, 0.010, 5, 8)
	// 4-jaw ground steel chuck.
	bs.steel.AddCylinderBetween([3]float64{headX1, spindleY, 0}, [3]float64{headX1 + 0.085, spindleY, 0}, 0.062, 0.058, 12, true, true)

	// Right sliding tailstock with quill, live center, brass cam lock, and handwheel.
	tailX0 := halfW - 0.36
	tailX1 := tailX0 + 0.24
	bs.castIron.AddBox(tailX0, bedY+0.012, -0.095, tailX1, spindleY+0.085, 0.095)
	bs.steel.AddCylinderBetween([3]float64{tailX0 - 0.09, spindleY, 0}, [3]float64{tailX1 + 0.05, spindleY, 0}, 0.018, 0.018, 10, true, true)
	bs.steel.AddCylinderBetween([3]float64{tailX0 - 0.13, spindleY, 0}, [3]float64{tailX0 - 0.09, spindleY, 0}, 0.004, 0.022, 10, true, true)
	bs.castIron.AddTorus([3]float64{tailX1 + 0.055, spindleY, 0}, 0.075, 0.012, 14, 6, 0, 0, math.Pi*0.5)
	bs.brass.AddCylinderBetween([3]float64{tailX0 + 0.12, bedY + 0.06, 0.095}, [3]float64{tailX0 + 0.16, bedY + 0.06, 0.18}, 0.010, 0.012, 8, true, true)

	// Turned wooden baluster / goblet workpiece mounted between centers.
	workX0 := headX1 + 0.085
	workLen := (tailX0 - 0.125) - workX0
	bulge := 0.056 + rng.RangeF(-0.010, 0.014)
	bs.walnutWood.addLatheX(workX0, spindleY, 0, [][2]float64{
		{0.028, 0},
		{0.042, workLen * 0.08},
		{0.024, workLen * 0.18},
		{bulge, workLen * 0.36},
		{bulge * 0.86, workLen * 0.50},
		{0.022, workLen * 0.64},
		{bulge * 0.72, workLen * 0.80},
		{0.036, workLen * 0.92},
		{0.022, workLen},
	}, 14, true, true)

	// Banjo & curved ground-steel tool rest in front of workpiece.
	banjoX := workX0 + workLen*0.48 + rng.RangeF(-0.06, 0.06)
	bs.castIron.AddBox(banjoX-0.06, bedY+0.012, -0.05, banjoX+0.06, bedY+0.055, 0.16)
	bs.steel.AddCylinder(banjoX, bedY+0.055, 0.12, 0.014, 0.014, spindleY-bedY-0.06, 8, true, true)
	bs.steel.AddBox(banjoX-0.16, spindleY-0.025, 0.105, banjoX+0.16, spindleY+0.008, 0.132)
	bs.brass.AddCylinderBetween([3]float64{banjoX + 0.06, bedY + 0.035, 0.12}, [3]float64{banjoX + 0.13, bedY + 0.035, 0.15}, 0.009, 0.011, 8, true, true)

	// Sawdust shavings piled under the turned workpiece on shelf and floor.
	crpnAddSawdustPile(bs, [3]float64{banjoX, 0.385, 0.02}, 0.16, 0.032, rng)
	crpnAddSawdustPile(bs, [3]float64{banjoX - 0.08, 0.0, 0.10}, 0.22, 0.042, rng)

	// Gooseneck task lamp mounted on headstock reaching over the turned piece.
	crpnAddGooseneckLamp(bs,
		[3]float64{headX0 + 0.16, spindleY + 0.13, -0.05},
		[3]float64{headX1 + 0.06, min(h, spindleY+0.34), -0.08},
		[3]float64{workX0 + workLen*0.35, min(h-0.04, spindleY+0.26), 0.02},
		0.075,
	)
	_ = d
}

// -----------------------------------------------------------------------------
// 6. Sawhorse Pair with Timber Slab & Work Light
// -----------------------------------------------------------------------------

func crpnBuildSawhorsePair(bs *crpnBuilderSet, w, d, h float64, rng *crpnRNG) {
	horseH := 0.78
	horseSpan := 0.96
	spreadX := 0.56 + rng.RangeF(-0.06, 0.06)

	addOneSawhorse := func(cx, yaw float64) {
		var sh crpnBuilderSet
		halfSpan := horseSpan * 0.5
		// Laminated maple top beam.
		sh.benchWood.AddBox(-0.055, horseH-0.095, -halfSpan, 0.055, horseH, halfSpan)
		// Four splayed legs.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				topPt := [3]float64{sx * 0.036, horseH - 0.075, sz * (halfSpan - 0.12)}
				botPt := [3]float64{sx * 0.24, 0, sz * (halfSpan - 0.04)}
				sh.benchWood.AddBeamBetween(botPt, topPt, 0.055, 0.042)
			}
		}
		// Side gusset stretchers & brass folding brace hardware.
		for _, sz := range []float64{-1, 1} {
			z := sz * (halfSpan - 0.07)
			sh.benchWood.AddBox(-0.18, 0.28, z-0.018, 0.18, 0.34, z+0.018)
			sh.brass.AddBox(-0.14, 0.295, z+sz*0.018, 0.14, 0.325, z+sz*0.028)
		}
		// Steel top-corner brackets.
		sh.castIron.AddBox(-0.062, horseH-0.10, -halfSpan+0.08, 0.062, horseH-0.05, -halfSpan+0.16)
		sh.castIron.AddBox(-0.062, horseH-0.10, halfSpan-0.16, 0.062, horseH-0.05, halfSpan-0.08)

		crpnAppendSet(bs, &sh, [3]float64{cx, 0, 0}, 0, yaw, 0, 1.0)
	}

	addOneSawhorse(-spreadX, rng.RangeF(-0.05, 0.05))
	addOneSawhorse(spreadX, rng.RangeF(-0.05, 0.05))

	// Wide rough-sawn lumber plank & walnut board spanning the sawhorse pair.
	plankW := w * 0.94
	bs.lumberWood.AddBox(-plankW*0.5, horseH, -0.22, plankW*0.5, horseH+0.055, 0.18)
	bs.walnutWood.AddBox(-plankW*0.36, horseH+0.055, -0.14, plankW*0.32, horseH+0.088, 0.06)

	// Layout tools on the plank: try square, C/F-clamp, and leaning hand saw.
	crpnAddTrySquare(bs, [3]float64{0.18, horseH + 0.055, -0.06}, 0.25+rng.RangeF(-0.12, 0.12))
	crpnAddFClamp(bs, [3]float64{-0.22, horseH - 0.09, 0.18}, 0.22, 0.09, 0, math.Pi, 0)
	crpnAddHandSaw(bs, [3]float64{spreadX + 0.18, 0.42, 0.26}, 0.56, 0.12, 0.15, 0.30, -1.22, false)

	// Coiled black extension cord on the floor + sawdust mound.
	for i := range 3 {
		bs.hose.AddTorus([3]float64{-0.18, 0.018 + float64(i)*0.022, 0.22}, 0.14-float64(i)*0.012, 0.011, 14, 6, 0, 0, 0)
	}
	crpnAddSawdustPile(bs, [3]float64{0.20, 0.0, -0.14}, 0.22, 0.044, rng)

	// Portable tripod/stand workshop cage lamp beside the sawhorses.
	lampX := -spreadX - 0.24
	lampZ := -0.30
	bs.castIron.AddBox(lampX-0.14, 0, lampZ-0.12, lampX+0.14, 0.03, lampZ+0.12)
	bs.steel.AddCylinder(lampX, 0.03, lampZ, 0.014, 0.014, min(h-0.22, 0.92), 8, true, true)
	lampHeadY := min(h-0.12, 1.02)
	bs.castIron.AddOrientedBox([3]float64{lampX, lampHeadY, lampZ}, [3]float64{0.18, 0.14, 0.12}, -0.25, 0.55, 0)
	bs.warmLamp.AddOrientedBox([3]float64{lampX + 0.04, lampHeadY - 0.01, lampZ + 0.03}, [3]float64{0.14, 0.10, 0.03}, -0.25, 0.55, 0)
	_ = d
}

// -----------------------------------------------------------------------------
// 7. Cyclone Dust Collector
// -----------------------------------------------------------------------------

func crpnBuildDustCollector(bs *crpnBuilderSet, w, d, h float64, rng *crpnRNG) {
	baseY := 0.095
	halfW := w * 0.44
	halfD := d * 0.44

	// Four rubber swivel casters under heavy steel base plate.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (halfW - 0.08)
			cz := sz * (halfD - 0.07)
			bs.hose.AddCylinderBetween([3]float64{cx, 0.042, cz - 0.018}, [3]float64{cx, 0.042, cz + 0.018}, 0.042, 0.042, 10, true, true)
			bs.steel.AddBox(cx-0.025, 0.042, cz-0.025, cx+0.025, baseY, cz+0.025)
		}
	}
	bs.castIron.AddBox(-halfW, baseY, -halfD, halfW, baseY+0.038, halfD)

	// Left side: electric motor + spiral cast-iron blower impeller housing.
	impX := -halfW + 0.24
	bs.castIron.AddCylinder(impX, baseY+0.038, 0, 0.135, 0.135, 0.26, 14, true, true)
	for i := range 4 {
		bs.castIron.AddTorus([3]float64{impX, baseY + 0.08 + float64(i)*0.055, 0}, 0.138, 0.008, 14, 5, 0, 0, 0)
	}
	// Volute blower casing above motor.
	bs.castIron.AddCylinderBetween([3]float64{impX, baseY + 0.44, -0.11}, [3]float64{impX, baseY + 0.44, 0.11}, 0.185, 0.185, 16, true, true)
	// Dual Y-splitter steel intake port with brass blast-gate slides.
	bs.steel.AddCylinderBetween([3]float64{impX, baseY + 0.44, 0.11}, [3]float64{impX, baseY + 0.44, 0.22}, 0.072, 0.068, 12, true, true)
	bs.steel.AddCylinderBetween([3]float64{impX, baseY + 0.44, 0.20}, [3]float64{impX - 0.09, baseY + 0.40, 0.30}, 0.052, 0.050, 10, true, true)
	bs.steel.AddCylinderBetween([3]float64{impX, baseY + 0.44, 0.20}, [3]float64{impX + 0.09, baseY + 0.40, 0.30}, 0.052, 0.050, 10, true, true)
	bs.brass.AddBox(impX-0.13, baseY+0.36, 0.25, impX-0.05, baseY+0.46, 0.265)
	bs.brass.AddBox(impX+0.05, baseY+0.36, 0.25, impX+0.13, baseY+0.46, 0.265)

	// Right side: collector manifold drum, lower sawdust drum, and tall inflated tan canvas filter bag.
	bagX := halfW - 0.26
	manifoldY := 0.86
	// Steel chute connecting blower volute to collector manifold.
	bs.steel.AddCylinderBetween([3]float64{impX + 0.10, baseY + 0.56, 0}, [3]float64{bagX - 0.16, manifoldY + 0.08, 0}, 0.078, 0.078, 12, true, true)
	// Collector drum ring.
	bs.castIron.AddCylinder(bagX, manifoldY-0.08, 0, 0.24, 0.24, 0.24, 16, true, true)
	// Brass clamping straps above & below manifold.
	bs.brass.AddTorus([3]float64{bagX, manifoldY + 0.15, 0}, 0.244, 0.012, 16, 6, 0, 0, 0)
	bs.brass.AddTorus([3]float64{bagX, manifoldY - 0.07, 0}, 0.244, 0.012, 16, 6, 0, 0, 0)

	// Lower collection drum / bag filled with sawdust.
	bs.canvas.AddCylinder(bagX, baseY+0.038, 0, 0.22, 0.235, manifoldY-0.08-(baseY+0.038), 16, true, true)
	bs.sawdust.AddCylinder(bagX, baseY+0.06, 0, 0.226, 0.226, 0.32+rng.RangeF(-0.04, 0.06), 14, true, true)

	// Tall upper tan canvas sawdust filter bag with gently inflated profile.
	bagBot := manifoldY + 0.16
	bagH := max(0.75, h-bagBot-0.08)
	bs.canvas.AddLathe(bagX, bagBot, 0, [][2]float64{
		{0.235, 0},
		{0.265, bagH * 0.22},
		{0.275, bagH * 0.55},
		{0.260, bagH * 0.84},
		{0.215, bagH * 0.96},
		{0.020, bagH},
	}, 16, true, true)

	// Steel support posts & upper bag suspension hoop.
	for _, sz := range []float64{-0.26, 0.26} {
		bs.steel.AddCylinder(bagX, baseY+0.038, sz, 0.014, 0.014, h-baseY-0.08, 8, true, true)
	}
	bs.steel.AddCylinderBetween([3]float64{bagX, h - 0.04, -0.26}, [3]float64{bagX, h - 0.04, 0.26}, 0.014, 0.014, 8, true, true)
	bs.brass.AddCylinder(bagX, bagBot+bagH-0.01, 0, 0.018, 0.018, 0.05, 8, true, true)

	// Coiled black flexible dust-collection hose snaking from intake port to floor nozzle.
	hoseSwing := rng.RangeF(-0.06, 0.06)
	bs.hose.AddTubePath([][3]float64{
		{impX - 0.09, baseY + 0.40, 0.30},
		{impX - 0.22, baseY + 0.28, 0.40 + hoseSwing},
		{impX - 0.26, 0.06, 0.28 + hoseSwing},
		{impX - 0.12, 0.05, 0.46},
		{0.08, 0.05, 0.42},
	}, 0.044, 10)
	// Floor-sweep intake nozzle.
	bs.castIron.AddBox(0.06, 0.01, 0.36, 0.22, 0.08, 0.48)

	// Switch box on upright post with glowing warm status/work indicator light.
	bs.castIron.AddBox(bagX-0.08, 1.12, 0.26, bagX+0.08, 1.28, 0.34)
	bs.warmLamp.AddSphere([3]float64{bagX, 1.22, 0.35}, 0.022, 0.022, 0.016, 6, 10)
	bs.warmLamp.AddSphere([3]float64{bagX, h - 0.02, 0}, 0.032, 0.032, 0.032, 6, 10)
}

// -----------------------------------------------------------------------------
// 8. Assembled Master Carpenter & Luthier Woodshop Scene
// -----------------------------------------------------------------------------

func crpnBuildCarpenterShop(bs *crpnBuilderSet, w, d, h float64, rng *crpnRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	floorH := 0.08
	wallZ := -halfD + 0.12
	leftX := -halfW + 0.12

	// Oiled timber plank workshop floor platform.
	bs.floor.AddBox(-halfW, 0, -halfD, halfW, floorH, halfD)
	// Subtle floor plank joints / trim border.
	bs.walnutWood.AddBox(-halfW, floorH, -halfD, halfW, floorH+0.015, -halfD+0.08)
	bs.walnutWood.AddBox(-halfW, floorH, -halfD, -halfW+0.08, floorH+0.015, halfD)

	// Rear & left shop walls with timber framing posts, wainscoting, and top beam.
	bs.pegboard.AddBox(-halfW, floorH, -halfD, halfW, h, wallZ)
	bs.pegboard.AddBox(-halfW, floorH, -halfD, leftX, h, halfD)
	// Timber corner & intermediate wall posts.
	for _, px := range []float64{-halfW + 0.12, -halfW * 0.34, halfW * 0.34, halfW - 0.12} {
		bs.benchWood.AddBox(px-0.08, floorH, wallZ, px+0.08, h, wallZ+0.12)
	}
	for _, pz := range []float64{-halfD * 0.34, halfD * 0.34, halfD - 0.12} {
		bs.benchWood.AddBox(leftX, floorH, pz-0.08, leftX+0.12, h, pz+0.08)
	}
	// Overhead rafters & three suspended industrial enamel pendant shop lamps.
	for _, rz := range []float64{-halfD * 0.45, 0.10, halfD * 0.50} {
		bs.benchWood.AddBox(-halfW, h-0.14, rz-0.06, halfW, h, rz+0.06)
	}
	crpnAddPendantLamp(bs, h-0.14, h-0.78, -0.75, -1.10, 0.24)
	crpnAddPendantLamp(bs, h-0.14, h-0.78, 1.45, -1.10, 0.24)
	crpnAddPendantLamp(bs, h-0.14, h-0.84, 0.25, 1.15, 0.26)

	// 1. Rear wall: hand-plane & chisel tool pegboard.
	var peg crpnBuilderSet
	crpnBuildToolPegboard(&peg, 1.80, 0.44, 1.78, rng)
	crpnAppendSet(bs, &peg, [3]float64{-0.75, floorH, wallZ + 0.26}, 0, 0, 0, 1.0)

	// 2. Center-rear-left: master joiner's workbench in front of the tool board.
	var bench crpnBuilderSet
	crpnBuildJoinerWorkbench(&bench, 2.10, 0.88, 1.56, rng)
	crpnAppendSet(bs, &bench, [3]float64{-0.75, floorH, -1.10}, 0, 0.04, 0, 1.0)

	// 3. Left wall: cantilever lumber storage rack loaded with cedar & walnut planks.
	var rack crpnBuilderSet
	crpnBuildLumberRack(&rack, 2.40, 0.76, 2.15, rng)
	crpnAppendSet(bs, &rack, [3]float64{leftX + 0.46, floorH, 0.45}, 0, math.Pi*0.5, 0, 1.0)

	// 4. Rear-right: vertical cast-iron band saw.
	var saw crpnBuilderSet
	crpnBuildBandSaw(&saw, 0.96, 0.82, 1.98, rng)
	crpnAppendSet(bs, &saw, [3]float64{1.45, floorH, -1.35}, 0, -0.28, 0, 1.0)

	// 5. Back-right corner: mobile cyclone dust collector with canvas filter bag.
	var dust crpnBuilderSet
	crpnBuildDustCollector(&dust, 1.24, 0.72, 2.16, rng)
	crpnAppendSet(bs, &dust, [3]float64{2.75, floorH, -2.05}, 0, -0.45, 0, 1.0)

	// 6. Front-right: cast-iron woodturning lathe.
	var lathe crpnBuilderSet
	crpnBuildWoodLathe(&lathe, 1.72, 0.62, 1.32, rng)
	crpnAppendSet(bs, &lathe, [3]float64{2.10, floorH, 1.15}, 0, -0.35, 0, 1.0)

	// 7. Front-left staging zone: sawhorse pair with timber slab and portable work lamp.
	var horses crpnBuilderSet
	crpnBuildSawhorsePair(&horses, 1.85, 1.10, 1.18, rng)
	crpnAppendSet(bs, &horses, [3]float64{-0.95, floorH, 1.55}, 0, 0.16+rng.RangeF(-0.05, 0.05), 0, 1.0)

	// Extra shop floor sawdust piles & walnut offcut stack.
	crpnAddSawdustPile(bs, [3]float64{0.85, floorH, -0.45}, 0.28, 0.045, rng)
	bs.walnutWood.AddBox(-2.45, floorH, 2.15, -1.85, floorH+0.07, 2.45)
	bs.lumberWood.AddBox(-2.40, floorH+0.07, 2.18, -1.92, floorH+0.13, 2.42)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with woodshop lighting
// -----------------------------------------------------------------------------

// BuildCarpenterSceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated carpenter prop GLB asset under style-matched woodshop lighting.
func BuildCarpenterSceneDoc(glbRelPath string, report CarpenterReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.45)

	az := 0.46
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.85, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := crpnLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := crpnResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = crpnResolveStyle(DefaultCarpenterStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.04)
	fogMaxOp := float32(0.24)

	modelID := "carpenter_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    crpnRoundF32(camX),
			Y:    crpnRoundF32(camY),
			PosZ: crpnRoundF32(camZ),
			RotX: crpnRoundF32(camPitch),
			RotY: crpnRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "carpenter_sun_key",
			Name: "Woodshop Clerestory Key Light",
			X:    crpnRoundF32(cx - dist*0.46),
			Y:    crpnRoundF32(cy + dist*1.12),
			PosZ: crpnRoundF32(cz + dist*0.60),
			RotX: -0.66,
			RotY: -0.50,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "carpenter_warm_fill",
			Name: "Woodshop Bench Lamp Fill Light",
			X:    crpnRoundF32(cx + spanX*0.58),
			Y:    crpnRoundF32(max(1.4, spanY*0.88)),
			PosZ: crpnRoundF32(cz + spanZ*0.54),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     crpnRoundF32(max(12.0, radius*4.8)),
			},
		},
		{
			ID:    modelID,
			Name:  "Carpenter " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Carpenter - " + report.Type,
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

// BuildCarpenterSceneYAML builds, validates, and encodes the companion NSGo Game
// v4 `.scene.yaml` for a generated carpenter asset.
func BuildCarpenterSceneYAML(glbRelPath string, report CarpenterReport) ([]byte, error) {
	doc := BuildCarpenterSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate carpenter scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode carpenter scene: %w", err)
	}
	return raw, nil
}

func crpnLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(crpnClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func crpnRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
