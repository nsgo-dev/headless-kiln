package sceneoffice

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

// Supported procedural mid-century newspaper newsroom and editorial bullpen prop presets for BuildNewsroom.
const (
	NewsroomTypeReporterDesk      = "reporter-desk"
	NewsroomTypeLayoutLightTable  = "layout-light-table"
	NewsroomTypeTeletypeUnit      = "teletype-unit"
	NewsroomTypeArchiveFileBank   = "archive-file-bank"
	NewsroomTypeStoryCorkboard    = "story-corkboard"
	NewsroomTypeEditorPodium      = "editor-podium"
	NewsroomTypeCoffeeCart        = "coffee-cart"
	NewsroomTypeEditorialNewsroom = "editorial-newsroom"
)

// Supported material and lighting styles for BuildNewsroom.
const (
	NewsroomStyleManhattanOak   = "manhattan-oak"
	NewsroomStyleNoirSteel      = "noir-steel"
	NewsroomStyleFleetBrass     = "fleet-brass"
	NewsroomStyleMidcenturyTeal = "midcentury-teal"
)

// Defaults for procedural newsroom asset generation.
const (
	DefaultNewsroomType  = NewsroomTypeReporterDesk
	DefaultNewsroomStyle = NewsroomStyleManhattanOak
	DefaultNewsroomSeed  = int64(1)
)

// NewsroomTypes returns all 8 supported newsroom prop presets in canonical order.
func NewsroomTypes() []string {
	return []string{
		NewsroomTypeReporterDesk,
		NewsroomTypeLayoutLightTable,
		NewsroomTypeTeletypeUnit,
		NewsroomTypeArchiveFileBank,
		NewsroomTypeStoryCorkboard,
		NewsroomTypeEditorPodium,
		NewsroomTypeCoffeeCart,
		NewsroomTypeEditorialNewsroom,
	}
}

// NewsroomStyles returns all 4 supported newsroom styles in canonical order.
func NewsroomStyles() []string {
	return []string{
		NewsroomStyleManhattanOak,
		NewsroomStyleNoirSteel,
		NewsroomStyleFleetBrass,
		NewsroomStyleMidcenturyTeal,
	}
}

// NewsroomOptions configures procedural mid-century newspaper newsroom and editorial
// bullpen prop generation. Generated assets rest flush on y = 0 with deterministic
// geometry, clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type NewsroomOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// NewsroomReport summarizes a generated procedural newsroom prop asset.
type NewsroomReport struct {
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

type nwsrDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func nwsrDefaultDims(preset string) (nwsrDefaults, bool) {
	switch preset {
	case NewsroomTypeReporterDesk:
		return nwsrDefaults{Width: 1.52, Depth: 0.86, Height: 1.18}, true
	case NewsroomTypeLayoutLightTable:
		return nwsrDefaults{Width: 1.68, Depth: 0.98, Height: 1.16}, true
	case NewsroomTypeTeletypeUnit:
		return nwsrDefaults{Width: 0.78, Depth: 0.72, Height: 1.34}, true
	case NewsroomTypeArchiveFileBank:
		return nwsrDefaults{Width: 1.44, Depth: 0.64, Height: 1.64}, true
	case NewsroomTypeStoryCorkboard:
		return nwsrDefaults{Width: 1.84, Depth: 0.56, Height: 1.98}, true
	case NewsroomTypeEditorPodium:
		return nwsrDefaults{Width: 0.92, Depth: 0.68, Height: 1.48}, true
	case NewsroomTypeCoffeeCart:
		return nwsrDefaults{Width: 0.94, Depth: 0.58, Height: 1.26}, true
	case NewsroomTypeEditorialNewsroom:
		return nwsrDefaults{Width: 9.40, Depth: 7.40, Height: 3.55}, true
	default:
		return nwsrDefaults{}, false
	}
}

type nwsrStyleSpec struct {
	steelRGB      [3]float32
	steelRough    float32
	oakRGB        [3]float32
	oakRough      float32
	enamelRGB     [3]float32
	corkRGB       [3]float32
	newsprintRGB  [3]float32
	clippingRGB   [3]float32
	chromeRGB     [3]float32
	chromeRough   float32
	brassRGB      [3]float32
	brassRough    float32
	rubberRGB     [3]float32
	glassRGB      [3]float32
	lampRGB       [3]float32
	lampGain      float32
	tableGlowRGB  [3]float32
	tableGlowGain float32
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

func nwsrResolveStyle(name string) (string, nwsrStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultNewsroomStyle
	}
	switch s {
	case NewsroomStyleManhattanOak:
		return s, nwsrStyleSpec{
			steelRGB:      [3]float32{0.31, 0.34, 0.30},
			steelRough:    0.44,
			oakRGB:        [3]float32{0.48, 0.31, 0.17},
			oakRough:      0.46,
			enamelRGB:     [3]float32{0.05, 0.05, 0.06},
			corkRGB:       [3]float32{0.62, 0.44, 0.28},
			newsprintRGB:  [3]float32{0.84, 0.80, 0.71},
			clippingRGB:   [3]float32{0.72, 0.22, 0.16},
			chromeRGB:     [3]float32{0.82, 0.84, 0.86},
			chromeRough:   0.20,
			brassRGB:      [3]float32{0.78, 0.62, 0.26},
			brassRough:    0.26,
			rubberRGB:     [3]float32{0.10, 0.10, 0.11},
			glassRGB:      [3]float32{0.10, 0.56, 0.28},
			lampRGB:       [3]float32{1.00, 0.78, 0.42},
			lampGain:      4.2,
			tableGlowRGB:  [3]float32{0.96, 0.94, 0.86},
			tableGlowGain: 3.4,
			skyZenith:     "#1a1714",
			skyHorizon:    "#3d3328",
			skyGround:     "#1c1712",
			fogColor:      "#2c251e",
			keyHex:        "#ffe4b8",
			fillHex:       "#a8b8c4",
			ambientHex:    "#3d352c",
			keyIntensity:  2.15,
			fillIntensity: 0.72,
			ambientInt:    0.38,
			iblInt:        0.48,
			fogDensity:    0.0020,
		}, nil
	case NewsroomStyleNoirSteel:
		return s, nwsrStyleSpec{
			steelRGB:      [3]float32{0.20, 0.24, 0.28},
			steelRough:    0.48,
			oakRGB:        [3]float32{0.24, 0.16, 0.11},
			oakRough:      0.50,
			enamelRGB:     [3]float32{0.04, 0.04, 0.05},
			corkRGB:       [3]float32{0.46, 0.34, 0.23},
			newsprintRGB:  [3]float32{0.76, 0.73, 0.66},
			clippingRGB:   [3]float32{0.64, 0.18, 0.18},
			chromeRGB:     [3]float32{0.70, 0.74, 0.78},
			chromeRough:   0.26,
			brassRGB:      [3]float32{0.64, 0.52, 0.28},
			brassRough:    0.32,
			rubberRGB:     [3]float32{0.07, 0.07, 0.08},
			glassRGB:      [3]float32{0.08, 0.42, 0.30},
			lampRGB:       [3]float32{1.00, 0.64, 0.26},
			lampGain:      4.6,
			tableGlowRGB:  [3]float32{0.80, 0.90, 0.96},
			tableGlowGain: 3.8,
			skyZenith:     "#0a0d12",
			skyHorizon:    "#1b222c",
			skyGround:     "#0d1014",
			fogColor:      "#151b22",
			keyHex:        "#ffd094",
			fillHex:       "#6c86a4",
			ambientHex:    "#202730",
			keyIntensity:  1.95,
			fillIntensity: 0.68,
			ambientInt:    0.28,
			iblInt:        0.38,
			fogDensity:    0.0032,
		}, nil
	case NewsroomStyleFleetBrass:
		return s, nwsrStyleSpec{
			steelRGB:      [3]float32{0.22, 0.28, 0.23},
			steelRough:    0.42,
			oakRGB:        [3]float32{0.34, 0.17, 0.10},
			oakRough:      0.40,
			enamelRGB:     [3]float32{0.09, 0.04, 0.05},
			corkRGB:       [3]float32{0.56, 0.37, 0.22},
			newsprintRGB:  [3]float32{0.86, 0.81, 0.69},
			clippingRGB:   [3]float32{0.78, 0.26, 0.14},
			chromeRGB:     [3]float32{0.84, 0.80, 0.72},
			chromeRough:   0.22,
			brassRGB:      [3]float32{0.86, 0.68, 0.24},
			brassRough:    0.20,
			rubberRGB:     [3]float32{0.11, 0.09, 0.08},
			glassRGB:      [3]float32{0.07, 0.46, 0.22},
			lampRGB:       [3]float32{1.00, 0.72, 0.30},
			lampGain:      4.4,
			tableGlowRGB:  [3]float32{1.00, 0.92, 0.76},
			tableGlowGain: 3.3,
			skyZenith:     "#14100c",
			skyHorizon:    "#322519",
			skyGround:     "#16100b",
			fogColor:      "#261d14",
			keyHex:        "#ffdba0",
			fillHex:       "#a48d70",
			ambientHex:    "#34281e",
			keyIntensity:  2.05,
			fillIntensity: 0.74,
			ambientInt:    0.34,
			iblInt:        0.44,
			fogDensity:    0.0025,
		}, nil
	case NewsroomStyleMidcenturyTeal:
		return s, nwsrStyleSpec{
			steelRGB:      [3]float32{0.26, 0.44, 0.43},
			steelRough:    0.38,
			oakRGB:        [3]float32{0.62, 0.45, 0.26},
			oakRough:      0.42,
			enamelRGB:     [3]float32{0.11, 0.13, 0.14},
			corkRGB:       [3]float32{0.68, 0.52, 0.34},
			newsprintRGB:  [3]float32{0.88, 0.86, 0.80},
			clippingRGB:   [3]float32{0.82, 0.34, 0.18},
			chromeRGB:     [3]float32{0.88, 0.90, 0.91},
			chromeRough:   0.16,
			brassRGB:      [3]float32{0.82, 0.68, 0.32},
			brassRough:    0.24,
			rubberRGB:     [3]float32{0.12, 0.13, 0.14},
			glassRGB:      [3]float32{0.14, 0.64, 0.52},
			lampRGB:       [3]float32{1.00, 0.86, 0.58},
			lampGain:      4.0,
			tableGlowRGB:  [3]float32{0.92, 0.98, 0.96},
			tableGlowGain: 3.6,
			skyZenith:     "#162224",
			skyHorizon:    "#34484b",
			skyGround:     "#192425",
			fogColor:      "#263638",
			keyHex:        "#fff0d2",
			fillHex:       "#9ad0cc",
			ambientHex:    "#324244",
			keyIntensity:  2.25,
			fillIntensity: 0.84,
			ambientInt:    0.42,
			iblInt:        0.54,
			fogDensity:    0.0018,
		}, nil
	default:
		return "", nwsrStyleSpec{}, fmt.Errorf("scene: unsupported newsroom style %q (want one of: %s)", name, strings.Join(NewsroomStyles(), ", "))
	}
}

type nwsrResolvedOpts struct {
	preset  string
	style   string
	palette nwsrStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims nwsrDefaults
	seed    int64
}

func nwsrIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func nwsrResolveOptions(opts NewsroomOptions) (nwsrResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultNewsroomType
	}
	defs, ok := nwsrDefaultDims(preset)
	if !ok {
		return nwsrResolvedOpts{}, fmt.Errorf("scene: unsupported newsroom type %q (want one of: %s)", opts.Type, strings.Join(NewsroomTypes(), ", "))
	}

	styleName, pal, err := nwsrResolveStyle(opts.Style)
	if err != nil {
		return nwsrResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !nwsrIsPosFinite(w) {
		return nwsrResolvedOpts{}, fmt.Errorf("scene: newsroom width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !nwsrIsPosFinite(d) {
		return nwsrResolvedOpts{}, fmt.Errorf("scene: newsroom depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !nwsrIsPosFinite(h) {
		return nwsrResolvedOpts{}, fmt.Errorf("scene: newsroom height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultNewsroomSeed
	}

	return nwsrResolvedOpts{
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

// nwsrRNG is a deterministic xorshift64* PRNG for newsroom prop generation.
type nwsrRNG struct {
	state uint64
}

func nwsrNewRNG(seed int64) *nwsrRNG {
	s := uint64(seed) ^ 0x4e57535250524553
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &nwsrRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *nwsrRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *nwsrRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *nwsrRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

func (r *nwsrRNG) IntN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// nwsrMeshBuilder accumulates geometry for one PBR material slot.
type nwsrMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type nwsrBuilderSet struct {
	steel     nwsrMeshBuilder
	oak       nwsrMeshBuilder
	enamel    nwsrMeshBuilder
	cork      nwsrMeshBuilder
	newsprint nwsrMeshBuilder
	clipping  nwsrMeshBuilder
	chrome    nwsrMeshBuilder
	brass     nwsrMeshBuilder
	rubber    nwsrMeshBuilder
	glass     nwsrMeshBuilder
	lampGlow  nwsrMeshBuilder
	tableGlow nwsrMeshBuilder
}

func (bs *nwsrBuilderSet) AllBuilders() []*nwsrMeshBuilder {
	return []*nwsrMeshBuilder{
		&bs.steel,
		&bs.oak,
		&bs.enamel,
		&bs.cork,
		&bs.newsprint,
		&bs.clipping,
		&bs.chrome,
		&bs.brass,
		&bs.rubber,
		&bs.glass,
		&bs.lampGlow,
		&bs.tableGlow,
	}
}

func nwsrClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func nwsrVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func nwsrVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func nwsrVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func nwsrVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func nwsrVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func nwsrVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func nwsrVecNorm(a [3]float64) [3]float64 {
	l := nwsrVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func nwsrToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func nwsrRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func nwsrPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *nwsrMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := nwsrVecSub(c, a)
	ac := nwsrVecSub(d, a)
	cr := nwsrVecCross(ab, ac)
	if nwsrVecLen(cr) < 1e-12 {
		return
	}
	n := nwsrVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := nwsrToVec3(n)
	b.Pos = append(b.Pos, nwsrToVec3(a), nwsrToVec3(c), nwsrToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		nwsrPlanarUV(a, n, uvScale),
		nwsrPlanarUV(c, n, uvScale),
		nwsrPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *nwsrMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := nwsrVecSub(c, a)
	ad := nwsrVecSub(e, a)
	cr := nwsrVecCross(ab, ad)
	if nwsrVecLen(cr) < 1e-12 {
		cr = nwsrVecCross(nwsrVecSub(d, c), nwsrVecSub(e, c))
		if nwsrVecLen(cr) < 1e-12 {
			return
		}
	}
	n := nwsrVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := nwsrToVec3(n)
	b.Pos = append(b.Pos, nwsrToVec3(a), nwsrToVec3(c), nwsrToVec3(d), nwsrToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		nwsrPlanarUV(a, n, uvScale),
		nwsrPlanarUV(c, n, uvScale),
		nwsrPlanarUV(d, n, uvScale),
		nwsrPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *nwsrMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *nwsrMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return nwsrVecAdd(center, nwsrRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *nwsrMeshBuilder) AddBeamBetween(a, c [3]float64, w, h float64) {
	dir := nwsrVecSub(c, a)
	length := nwsrVecLen(dir)
	if length < 1e-6 {
		return
	}
	fwd := nwsrVecScale(dir, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(nwsrVecDot(fwd, up)) > 0.96 {
		up = [3]float64{1, 0, 0}
	}
	right := nwsrVecNorm(nwsrVecCross(fwd, up))
	orthoUp := nwsrVecNorm(nwsrVecCross(right, fwd))
	rw := nwsrVecScale(right, w*0.5)
	uh := nwsrVecScale(orthoUp, h*0.5)

	a0 := nwsrVecSub(nwsrVecSub(a, rw), uh)
	a1 := nwsrVecSub(nwsrVecAdd(a, rw), uh)
	a2 := nwsrVecAdd(nwsrVecAdd(a, rw), uh)
	a3 := nwsrVecAdd(nwsrVecSub(a, rw), uh)

	c0 := nwsrVecSub(nwsrVecSub(c, rw), uh)
	c1 := nwsrVecSub(nwsrVecAdd(c, rw), uh)
	c2 := nwsrVecAdd(nwsrVecAdd(c, rw), uh)
	c3 := nwsrVecAdd(nwsrVecSub(c, rw), uh)

	b.AddQuad(a0, a1, c1, c0, 1.0)
	b.AddQuad(a1, a2, c2, c1, 1.0)
	b.AddQuad(a2, a3, c3, c2, 1.0)
	b.AddQuad(a3, a0, c0, c3, 1.0)
	b.AddQuad(a3, a2, a1, a0, 1.0)
	b.AddQuad(c0, c1, c2, c3, 1.0)
}

func (b *nwsrMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	if segs < 5 {
		segs = 5
	}
	axis := nwsrVecSub(c, a)
	length := nwsrVecLen(axis)
	if length < 1e-6 || (rBot <= 0 && rTop <= 0) {
		return
	}
	fwd := nwsrVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(nwsrVecDot(fwd, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := nwsrVecNorm(nwsrVecCross(fwd, ref))
	vAxis := nwsrVecNorm(nwsrVecCross(fwd, uAxis))

	ringPt := func(center [3]float64, r, ang float64) ([3]float64, [3]float64) {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := nwsrVecAdd(nwsrVecScale(uAxis, ca), nwsrVecScale(vAxis, sa))
		pt := nwsrVecAdd(center, nwsrVecScale(radial, r))
		return pt, radial
	}

	slope := (rBot - rTop) / length
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		p00, rad0 := ringPt(a, rBot, a0)
		p10, rad1 := ringPt(a, rBot, a1)
		p01, _ := ringPt(c, rTop, a0)
		p11, _ := ringPt(c, rTop, a1)

		if rBot > 1e-6 && rTop > 1e-6 {
			n0 := nwsrVecNorm(nwsrVecAdd(rad0, nwsrVecScale(fwd, slope)))
			n1 := nwsrVecNorm(nwsrVecAdd(rad1, nwsrVecScale(fwd, slope)))
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, nwsrToVec3(p00), nwsrToVec3(p10), nwsrToVec3(p11), nwsrToVec3(p01))
			b.Nrm = append(b.Nrm, nwsrToVec3(n0), nwsrToVec3(n1), nwsrToVec3(n1), nwsrToVec3(n0))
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

func (b *nwsrMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := nwsrVecAdd(center, nwsrRotEuler(lp, rx, ry, rz))
		n := nwsrVecNorm(nwsrRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, nwsrToVec3(p00), nwsrToVec3(p01), nwsrToVec3(p11), nwsrToVec3(p10))
			b.Nrm = append(b.Nrm, nwsrToVec3(n00), nwsrToVec3(n01), nwsrToVec3(n11), nwsrToVec3(n10))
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

// addCoiledCord builds a helical rotary telephone or handset cord between a and c.
func (b *nwsrMeshBuilder) addCoiledCord(a, c [3]float64, coilR, wireR float64, turns, segsPerTurn int) {
	if turns < 2 || segsPerTurn < 4 {
		return
	}
	dir := nwsrVecSub(c, a)
	length := nwsrVecLen(dir)
	if length < 1e-5 {
		return
	}
	fwd := nwsrVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(nwsrVecDot(fwd, ref)) > 0.94 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := nwsrVecNorm(nwsrVecCross(fwd, ref))
	vAxis := nwsrVecNorm(nwsrVecCross(fwd, uAxis))

	total := turns * segsPerTurn
	ptAt := func(i int) [3]float64 {
		t := float64(i) / float64(total)
		ang := t * float64(turns) * 2.0 * math.Pi
		env := math.Sin(math.Pi * nwsrClamp(t*4.0, 0, 1) * 0.5)
		if t > 0.75 {
			env = math.Sin(math.Pi * nwsrClamp((1.0-t)*4.0, 0, 1) * 0.5)
		}
		base := nwsrVecAdd(a, nwsrVecScale(dir, t))
		off := nwsrVecAdd(
			nwsrVecScale(uAxis, math.Cos(ang)*coilR*env),
			nwsrVecScale(vAxis, math.Sin(ang)*coilR*env),
		)
		return nwsrVecAdd(base, off)
	}

	prev := ptAt(0)
	for i := 1; i <= total; i++ {
		cur := ptAt(i)
		b.AddCylinderBetween(prev, cur, wireR, wireR, 6, false, false)
		prev = cur
	}
}

func (b *nwsrMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := nwsrVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = nwsrToVec3(n)
		}
	}
}

func (b *nwsrMeshBuilder) InternalAppendFrom(src *nwsrMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := nwsrVecAdd(offset, nwsrRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := nwsrVecNorm(nwsrRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, nwsrToVec3(pr))
		b.Nrm = append(b.Nrm, nwsrToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func nwsrAppendSet(dst, src *nwsrBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func nwsrSetBoundsY(bs *nwsrBuilderSet) (float64, float64) {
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

// -----------------------------------------------------------------------------
// Shared sub-component builders (typewriter, banker lamp, rotary phone, copy stack)
// -----------------------------------------------------------------------------

// nwsrAddTypewriter places a vintage mid-century mechanical typewriter centered
// at (cx, baseY, cz), facing +Z, with glossy black enamel chassis, tiered keys,
// rubber platen roller, chrome carriage return lever, and a sheet of newsprint paper.
func nwsrAddTypewriter(bs *nwsrBuilderSet, cx, baseY, cz, yaw float64) {
	var tw nwsrBuilderSet

	// 4 rubber feet.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			tw.rubber.AddCylinderBetween(
				[3]float64{sx * 0.14, 0, sz * 0.13},
				[3]float64{sx * 0.14, 0.012, sz * 0.13},
				0.016, 0.014, 10, true, true,
			)
		}
	}

	// Lower chassis skirt + sloped side cheeks + ribbon-spool top hood.
	tw.enamel.AddBox(-0.17, 0.012, -0.15, 0.17, 0.068, 0.15)
	tw.enamel.AddBox(-0.165, 0.068, -0.14, 0.165, 0.145, 0.03)
	// Angled ribbon cover hood over the typebars.
	tw.enamel.AddOrientedBox([3]float64{0, 0.142, 0.04}, [3]float64{0.31, 0.022, 0.12}, 0.32, 0, 0)
	// Side spool housing bulges.
	for _, sx := range []float64{-1, 1} {
		tw.enamel.AddCylinderBetween(
			[3]float64{sx * 0.11, 0.125, -0.04},
			[3]float64{sx * 0.11, 0.156, -0.04},
			0.042, 0.038, 16, true, true,
		)
	}
	// Chrome nameplate trim strip across front hood.
	tw.chrome.AddBox(-0.075, 0.122, 0.088, 0.075, 0.136, 0.098)

	// Tiered mechanical keybank (4 rows of round keys + spacebar).
	for row := range 4 {
		ry := 0.056 + float64(3-row)*0.016
		rz := 0.058 + float64(row)*0.024
		cols := 10
		if row == 3 {
			cols = 8
		}
		for col := range cols {
			kx := -float64(cols-1)*0.0135 + float64(col)*0.027
			tw.chrome.AddCylinderBetween([3]float64{kx, ry - 0.012, rz}, [3]float64{kx, ry, rz}, 0.0025, 0.0025, 6, false, false)
			tw.chrome.AddCylinderBetween([3]float64{kx, ry, rz}, [3]float64{kx, ry + 0.005, rz}, 0.0095, 0.0095, 10, true, true)
			tw.newsprint.AddCylinderBetween([3]float64{kx, ry + 0.005, rz}, [3]float64{kx, ry + 0.007, rz}, 0.0075, 0.0075, 10, true, true)
		}
	}
	// Black Bakelite spacebar.
	tw.enamel.AddBox(-0.078, 0.042, 0.146, 0.078, 0.056, 0.164)

	// Sliding carriage frame, matte rubber platen roller, and platen knobs.
	platenY := 0.172
	platenZ := -0.098
	tw.chrome.AddBox(-0.205, platenY-0.026, platenZ-0.026, 0.205, platenY-0.012, platenZ+0.026)
	tw.rubber.AddCylinderBetween(
		[3]float64{-0.185, platenY, platenZ},
		[3]float64{0.185, platenY, platenZ},
		0.022, 0.022, 16, true, true,
	)
	for _, sx := range []float64{-1, 1} {
		tw.chrome.AddCylinderBetween(
			[3]float64{sx * 0.185, platenY, platenZ},
			[3]float64{sx * 0.222, platenY, platenZ},
			0.007, 0.007, 10, true, true,
		)
		tw.enamel.AddCylinderBetween(
			[3]float64{sx * 0.222, platenY, platenZ},
			[3]float64{sx * 0.244, platenY, platenZ},
			0.018, 0.018, 12, true, true,
		)
	}
	// Chrome paper bail bar & left carriage return lever.
	tw.chrome.AddCylinderBetween(
		[3]float64{-0.175, platenY + 0.024, platenZ + 0.014},
		[3]float64{0.175, platenY + 0.024, platenZ + 0.014},
		0.003, 0.003, 8, true, true,
	)
	tw.chrome.AddBeamBetween(
		[3]float64{-0.195, platenY + 0.018, platenZ},
		[3]float64{-0.210, platenY + 0.032, platenZ + 0.115},
		0.008, 0.006,
	)
	tw.chrome.AddOrientedBox([3]float64{-0.212, platenY + 0.034, platenZ + 0.128}, [3]float64{0.014, 0.024, 0.032}, 0, 0.2, 0)

	// Angled newsprint copy sheet fed up through the platen roller.
	tw.newsprint.AddOrientedBox([3]float64{0, platenY + 0.108, platenZ - 0.032}, [3]float64{0.21, 0.21, 0.003}, -0.22, 0, 0)
	// Faint typed headline bar on the paper.
	tw.enamel.AddOrientedBox([3]float64{-0.01, platenY + 0.126, platenZ - 0.034}, [3]float64{0.14, 0.008, 0.004}, -0.22, 0, 0)

	nwsrAppendSet(bs, &tw, [3]float64{cx, baseY, cz}, 0, yaw, 0, 1.0)
}

// nwsrAddBankerLamp places a classic mid-century brass banker's desk lamp with
// weighted base, curved brass arm, translucent green glass shade, and glowing warm bulb.
func nwsrAddBankerLamp(bs *nwsrBuilderSet, cx, baseY, cz, yaw float64) {
	var lp nwsrBuilderSet

	// Weighted stepped brass base.
	lp.brass.AddCylinderBetween([3]float64{0, 0, 0}, [3]float64{0, 0.018, 0}, 0.088, 0.078, 18, true, true)
	lp.brass.AddCylinderBetween([3]float64{0, 0.018, 0}, [3]float64{0, 0.036, 0}, 0.068, 0.032, 16, true, true)
	// Vertical stem with slight forward gooseneck bend.
	lp.brass.AddCylinderBetween([3]float64{0, 0.036, 0}, [3]float64{0, 0.27, -0.02}, 0.011, 0.010, 12, true, true)
	lp.brass.AddCylinderBetween([3]float64{0, 0.27, -0.02}, [3]float64{0, 0.36, 0.03}, 0.010, 0.009, 12, true, true)
	// Horizontal brass yoke & end caps holding the glass shade.
	lp.brass.AddCylinderBetween([3]float64{-0.115, 0.355, 0.045}, [3]float64{0.115, 0.355, 0.045}, 0.006, 0.006, 10, true, true)
	for _, sx := range []float64{-1, 1} {
		lp.brass.AddCylinderBetween(
			[3]float64{sx * 0.112, 0.355, 0.045},
			[3]float64{sx * 0.124, 0.355, 0.045},
			0.014, 0.010, 12, true, true,
		)
	}
	// Brass pull-chain hanging down from socket.
	lp.brass.AddCylinderBetween([3]float64{0.055, 0.34, 0.035}, [3]float64{0.055, 0.24, 0.035}, 0.0025, 0.0025, 6, true, true)
	lp.brass.AddCylinderBetween([3]float64{0.055, 0.24, 0.035}, [3]float64{0.055, 0.222, 0.035}, 0.006, 0.005, 8, true, true)

	// Curved translucent green banker glass hood (half-cylinder arch along X).
	segs := 10
	shadeR := 0.068
	for i := range segs {
		a0 := -0.15 + (math.Pi+0.30)*float64(i)/float64(segs)
		a1 := -0.15 + (math.Pi+0.30)*float64(i+1)/float64(segs)
		y0, z0 := 0.345+shadeR*math.Sin(a0), 0.052+shadeR*math.Cos(a0)
		y1, z1 := 0.345+shadeR*math.Sin(a1), 0.052+shadeR*math.Cos(a1)
		midY, midZ := 0.5*(y0+y1), 0.5*(z0+z1)
		ang := math.Atan2(y1-y0, z1-z0)
		segLen := math.Hypot(y1-y0, z1-z0)
		lp.glass.AddOrientedBox([3]float64{0, midY, midZ}, [3]float64{0.22, 0.007, segLen + 0.003}, -ang, 0, 0)
	}

	// Glowing warm tungsten bulb tucked beneath the emerald glass shade.
	lp.lampGlow.AddCylinderBetween([3]float64{-0.058, 0.348, 0.048}, [3]float64{0.058, 0.348, 0.048}, 0.022, 0.022, 12, true, true)

	nwsrAppendSet(bs, &lp, [3]float64{cx, baseY, cz}, 0, yaw, 0, 1.0)
}

// nwsrAddRotaryPhone places a glossy black Bakelite rotary desk telephone with
// finger wheel, cradle prongs, handset, and coiled rubber cord.
func nwsrAddRotaryPhone(bs *nwsrBuilderSet, cx, baseY, cz, yaw float64) {
	var ph nwsrBuilderSet

	// Tapered black enamel housing.
	ph.enamel.AddBox(-0.088, 0, -0.095, 0.088, 0.045, 0.095)
	ph.enamel.AddBox(-0.074, 0.045, -0.080, 0.074, 0.092, 0.068)
	// Angled rotary dial plate + chrome finger wheel ring.
	dialCenter := [3]float64{0, 0.074, 0.072}
	ph.newsprint.AddCylinderBetween(
		[3]float64{dialCenter[0], dialCenter[1] - 0.004, dialCenter[2] - 0.004},
		[3]float64{dialCenter[0], dialCenter[1] + 0.006, dialCenter[2] + 0.010},
		0.042, 0.040, 18, true, true,
	)
	ph.chrome.AddTorus([3]float64{dialCenter[0], dialCenter[1] + 0.007, dialCenter[2] + 0.011}, 0.036, 0.004, 18, 6, 0.78, 0, 0)

	// Cradle prongs & resting handset across the top.
	for _, sx := range []float64{-1, 1} {
		ph.enamel.AddBox(sx*0.048-0.012, 0.092, -0.028, sx*0.048+0.012, 0.118, 0.012)
	}
	ph.enamel.AddCylinderBetween([3]float64{-0.092, 0.124, -0.008}, [3]float64{0.092, 0.124, -0.008}, 0.016, 0.016, 12, true, true)
	for _, sx := range []float64{-1, 1} {
		ph.enamel.AddCylinderBetween(
			[3]float64{sx * 0.096, 0.104, -0.008},
			[3]float64{sx * 0.096, 0.132, -0.008},
			0.030, 0.022, 14, true, true,
		)
	}
	// Coiled rubber handset cord.
	ph.rubber.addCoiledCord([3]float64{-0.096, 0.106, -0.008}, [3]float64{-0.088, 0.022, 0.032}, 0.011, 0.0032, 7, 7)

	nwsrAppendSet(bs, &ph, [3]float64{cx, baseY, cz}, 0, yaw, 0, 1.0)
}

// nwsrAddCopyStack places a slightly staggered stack of newsprint sheets or broadsheets.
func nwsrAddCopyStack(bs *nwsrBuilderSet, cx, baseY, cz, sw, sd, totalH float64, layers int, rng *nwsrRNG) {
	if layers < 2 {
		layers = 2
	}
	lh := totalH / float64(layers)
	for i := range layers {
		y := baseY + (float64(i)+0.5)*lh
		jx := rng.RangeF(-0.008, 0.008)
		jz := rng.RangeF(-0.008, 0.008)
		jy := rng.RangeF(-0.06, 0.06)
		slot := &bs.newsprint
		if i == layers-1 && rng.IntN(3) == 0 {
			slot = &bs.clipping
		}
		slot.AddOrientedBox([3]float64{cx + jx, y, cz + jz}, [3]float64{sw, lh * 0.92, sd}, 0, jy, 0)
	}
}

// -----------------------------------------------------------------------------
// BuildNewsroom entry point
// -----------------------------------------------------------------------------

// BuildNewsroom generates a deterministic procedural mid-century newspaper newsroom
// and editorial bullpen prop asset aligned flush to y = 0 with clean UVs, outward
// unit normals, tangents, and multi-material PBR slots.
func BuildNewsroom(opts NewsroomOptions) (*scenemodel.Built, NewsroomReport, error) {
	norm, err := nwsrResolveOptions(opts)
	if err != nil {
		return nil, NewsroomReport{}, err
	}

	rng := nwsrNewRNG(norm.seed)
	var bs nwsrBuilderSet

	switch norm.preset {
	case NewsroomTypeReporterDesk:
		nwsrBuildReporterDesk(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case NewsroomTypeLayoutLightTable:
		nwsrBuildLayoutLightTable(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case NewsroomTypeTeletypeUnit:
		nwsrBuildTeletypeUnit(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case NewsroomTypeArchiveFileBank:
		nwsrBuildArchiveFileBank(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case NewsroomTypeStoryCorkboard:
		nwsrBuildStoryCorkboard(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case NewsroomTypeEditorPodium:
		nwsrBuildEditorPodium(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case NewsroomTypeCoffeeCart:
		nwsrBuildCoffeeCart(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case NewsroomTypeEditorialNewsroom:
		nwsrBuildEditorialNewsroom(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := nwsrSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type nwsrSlot struct {
		name         string
		builder      *nwsrMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []nwsrSlot{
		{
			name:      "desk_steel",
			builder:   &bs.steel,
			color:     math3d.Vec4{X: pal.steelRGB[0], Y: pal.steelRGB[1], Z: pal.steelRGB[2], W: 1.0},
			roughness: pal.steelRough,
			metallic:  0.58,
		},
		{
			name:      "editor_oak",
			builder:   &bs.oak,
			color:     math3d.Vec4{X: pal.oakRGB[0], Y: pal.oakRGB[1], Z: pal.oakRGB[2], W: 1.0},
			roughness: pal.oakRough,
			metallic:  0.04,
		},
		{
			name:      "typewriter_enamel",
			builder:   &bs.enamel,
			color:     math3d.Vec4{X: pal.enamelRGB[0], Y: pal.enamelRGB[1], Z: pal.enamelRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.18,
		},
		{
			name:      "cork_board",
			builder:   &bs.cork,
			color:     math3d.Vec4{X: pal.corkRGB[0], Y: pal.corkRGB[1], Z: pal.corkRGB[2], W: 1.0},
			roughness: 0.90,
			metallic:  0.02,
		},
		{
			name:      "newsprint_paper",
			builder:   &bs.newsprint,
			color:     math3d.Vec4{X: pal.newsprintRGB[0], Y: pal.newsprintRGB[1], Z: pal.newsprintRGB[2], W: 1.0},
			roughness: 0.84,
			metallic:  0.01,
		},
		{
			name:      "clipping_accent",
			builder:   &bs.clipping,
			color:     math3d.Vec4{X: pal.clippingRGB[0], Y: pal.clippingRGB[1], Z: pal.clippingRGB[2], W: 1.0},
			roughness: 0.72,
			metallic:  0.02,
		},
		{
			name:      "brushed_chrome",
			builder:   &bs.chrome,
			color:     math3d.Vec4{X: pal.chromeRGB[0], Y: pal.chromeRGB[1], Z: pal.chromeRGB[2], W: 1.0},
			roughness: pal.chromeRough,
			metallic:  0.94,
		},
		{
			name:      "brass_hardware",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: pal.brassRough,
			metallic:  0.90,
		},
		{
			name:      "rubber_matte",
			builder:   &bs.rubber,
			color:     math3d.Vec4{X: pal.rubberRGB[0], Y: pal.rubberRGB[1], Z: pal.rubberRGB[2], W: 1.0},
			roughness: 0.76,
			metallic:  0.04,
		},
		{
			name:         "banker_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.42},
			roughness:    0.08,
			metallic:     0.04,
			transmission: 0.70,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "lamp_glow",
			builder:   &bs.lampGlow,
			color:     math3d.Vec4{X: pal.lampRGB[0], Y: pal.lampRGB[1], Z: pal.lampRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.lampRGB[0] * pal.lampGain,
				Y: pal.lampRGB[1] * pal.lampGain,
				Z: pal.lampRGB[2] * pal.lampGain,
			},
		},
		{
			name:      "lighttable_glow",
			builder:   &bs.tableGlow,
			color:     math3d.Vec4{X: pal.tableGlowRGB[0], Y: pal.tableGlowRGB[1], Z: pal.tableGlowRGB[2], W: 1.0},
			roughness: 0.18,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.tableGlowRGB[0] * pal.tableGlowGain,
				Y: pal.tableGlowRGB[1] * pal.tableGlowGain,
				Z: pal.tableGlowRGB[2] * pal.tableGlowGain,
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
			return nil, NewsroomReport{}, fmt.Errorf("scene: newsroom %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, NewsroomReport{}, fmt.Errorf("scene: newsroom %q produced no geometry", norm.preset)
	}

	nodeName := "newsroom_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, NewsroomReport{}, err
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

	report := NewsroomReport{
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
// 1. reporter-desk: Mid-century double-pedestal steel reporter's desk with
//    mechanical typewriter, green-shaded banker's lamp, rotary phone, wire
//    copy trays, newsprint stacks, and rolling swivel chair
// -----------------------------------------------------------------------------

func nwsrBuildReporterDesk(bs *nwsrBuilderSet, w, d, h float64, rng *nwsrRNG) {
	hw, hd := w*0.5, d*0.5
	deskTopY := 0.76
	topT := 0.042
	pedW := 0.42
	legH := 0.14

	// Double-pedestal steel drawer cabinets on tapered steel legs with rubber glides.
	for _, sx := range []float64{-1, 1} {
		px0 := sx*(hw-pedW) - (1-sx)*0.5*0.02
		px1 := sx*hw - sx*0.02
		if px0 > px1 {
			px0, px1 = px1, px0
		}
		// 4 steel pedestal legs + rubber floor glides resting on y = 0.
		for _, lx := range []float64{px0 + 0.04, px1 - 0.04} {
			for _, lz := range []float64{-hd + 0.07, hd - 0.09} {
				bs.rubber.AddBox(lx-0.022, 0, lz-0.022, lx+0.022, 0.016, lz+0.022)
				bs.steel.AddBox(lx-0.020, 0.016, lz-0.020, lx+0.020, legH, lz+0.020)
			}
		}
		// Pedestal body.
		bs.steel.AddBox(px0, legH, -hd+0.04, px1, deskTopY-topT, hd-0.05)

		// 3 front drawers per pedestal with recessed seams & brushed chrome pulls.
		drawH := (deskTopY - topT - legH - 0.04) / 3.0
		for di := range 3 {
			dy0 := legH + 0.02 + float64(di)*drawH
			dy1 := dy0 + drawH - 0.012
			bs.steel.AddBox(px0+0.018, dy0, hd-0.05, px1-0.018, dy1, hd-0.036)
			// Chrome handle bar & brass index card frame.
			cx := 0.5 * (px0 + px1)
			cy := 0.5 * (dy0 + dy1)
			bs.chrome.AddBox(cx-0.058, cy-0.008, hd-0.036, cx+0.058, cy+0.008, hd-0.020)
			bs.brass.AddBox(cx-0.032, cy+0.022, hd-0.036, cx+0.032, cy+0.044, hd-0.030)
		}
	}

	// Rear modesty panel & center pencil drawer beneath desktop.
	bs.steel.AddBox(-hw+pedW, legH+0.10, -hd+0.05, hw-pedW, deskTopY-topT, -hd+0.08)
	bs.steel.AddBox(-hw+pedW+0.02, deskTopY-topT-0.085, -0.14, hw-pedW-0.02, deskTopY-topT, hd-0.045)
	bs.chrome.AddBox(-0.055, deskTopY-topT-0.052, hd-0.045, 0.055, deskTopY-topT-0.036, hd-0.030)

	// Linoleum/oak desktop slab with brushed chrome perimeter bumper molding.
	bs.oak.AddBox(-hw, deskTopY-topT, -hd, hw, deskTopY, hd)
	bs.chrome.AddBox(-hw-0.006, deskTopY-topT+0.004, hd-0.004, hw+0.006, deskTopY-0.004, hd+0.006)
	bs.chrome.AddBox(-hw-0.006, deskTopY-topT+0.004, -hd-0.006, hw+0.006, deskTopY-0.004, -hd+0.004)
	bs.chrome.AddBox(-hw-0.006, deskTopY-topT+0.004, -hd, -hw+0.004, deskTopY-0.004, hd)
	bs.chrome.AddBox(hw-0.004, deskTopY-topT+0.004, -hd, hw+0.006, deskTopY-0.004, hd)

	// Matte dark rubber desk blotter pad in the center work zone.
	bs.rubber.AddBox(-0.34, deskTopY, -0.18, 0.34, deskTopY+0.004, 0.30)

	// Mechanical typewriter centered on the blotter.
	nwsrAddTypewriter(bs, -0.02, deskTopY+0.004, 0.06, rng.RangeF(-0.06, 0.06))

	// Green-shaded brass banker's lamp on back-left corner.
	nwsrAddBankerLamp(bs, -hw+0.24, deskTopY, -hd+0.20, 0.36+rng.RangeF(-0.10, 0.10))

	// Glossy black rotary telephone on right rear quadrant.
	nwsrAddRotaryPhone(bs, hw-0.24, deskTopY, -hd+0.24, -0.32+rng.RangeF(-0.08, 0.08))

	// Two-tier chrome wire inbox/outbox copy tray on front-right with newsprint stacks.
	trayX, trayZ := hw-0.22, hd-0.22
	bs.chrome.AddBox(trayX-0.14, deskTopY, trayZ-0.17, trayX+0.14, deskTopY+0.008, trayZ+0.17)
	bs.chrome.AddBox(trayX-0.14, deskTopY+0.11, trayZ-0.17, trayX+0.14, deskTopY+0.118, trayZ+0.17)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.chrome.AddCylinderBetween(
				[3]float64{trayX + sx*0.13, deskTopY, trayZ + sz*0.155},
				[3]float64{trayX + sx*0.13, deskTopY + 0.155, trayZ + sz*0.155},
				0.004, 0.004, 8, true, true,
			)
		}
	}
	nwsrAddCopyStack(bs, trayX, deskTopY+0.008, trayZ, 0.22, 0.29, 0.055, 5, rng)
	nwsrAddCopyStack(bs, trayX, deskTopY+0.118, trayZ, 0.22, 0.29, 0.040, 4, rng)

	// Left-front reporter's notebook stack & ceramic coffee mug.
	nwsrAddCopyStack(bs, -hw+0.22, deskTopY, hd-0.24, 0.20, 0.26, 0.032, 3, rng)
	mugX, mugZ := -hw+0.36, hd-0.14
	bs.newsprint.AddCylinderBetween([3]float64{mugX, deskTopY, mugZ}, [3]float64{mugX, deskTopY + 0.092, mugZ}, 0.038, 0.041, 14, true, true)
	bs.clipping.AddCylinderBetween([3]float64{mugX, deskTopY + 0.088, mugZ}, [3]float64{mugX, deskTopY + 0.093, mugZ}, 0.034, 0.034, 12, true, true)
	bs.newsprint.AddTorus([3]float64{mugX + 0.042, deskTopY + 0.048, mugZ}, 0.022, 0.006, 12, 6, math.Pi*0.5, 0, 0)

	// Mid-century swivel chair tucked slightly into the knee well (front +Z).
	chairZ := hd + 0.08
	seatY := 0.46
	// 4-star caster base on y = 0.
	for i := range 4 {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		fx := math.Cos(ang) * 0.26
		fz := chairZ + math.Sin(ang)*0.26
		bs.rubber.AddCylinderBetween([3]float64{fx, 0, fz}, [3]float64{fx, 0.036, fz}, 0.022, 0.022, 10, true, true)
		bs.steel.AddBeamBetween([3]float64{0, 0.09, chairZ}, [3]float64{fx, 0.042, fz}, 0.026, 0.022)
	}
	bs.chrome.AddCylinderBetween([3]float64{0, 0.08, chairZ}, [3]float64{0, seatY - 0.03, chairZ}, 0.022, 0.020, 12, true, true)
	// Padded seat & curved steel backrest.
	bs.oak.AddBox(-0.22, seatY-0.03, chairZ-0.20, 0.22, seatY+0.02, chairZ+0.20)
	bs.steel.AddBeamBetween([3]float64{0, seatY - 0.02, chairZ + 0.18}, [3]float64{0, seatY + 0.28, chairZ + 0.24}, 0.036, 0.016)
	bs.oak.AddOrientedBox([3]float64{0, seatY + 0.29, chairZ + 0.23}, [3]float64{0.38, 0.20, 0.042}, -0.10, 0, 0)
	_ = h
}

// -----------------------------------------------------------------------------
// 2. layout-light-table: Newspaper paste-up / galley layout light-table with
//    backlit frosted glass surface, column proofs, brass T-square, loupe,
//    broadsheet storage shelf, and clip-on task lamp
// -----------------------------------------------------------------------------

func nwsrBuildLayoutLightTable(bs *nwsrBuilderSet, w, d, h float64, rng *nwsrRNG) {
	hw, hd := w*0.5, d*0.5
	tableH := 0.88
	tilt := 0.14 // gentle ergonomic drafting tilt facing +Z

	// Heavy oak & steel A-frame trestle legs with rubber leveling feet on y = 0.
	legX := hw - 0.14
	for _, sx := range []float64{-1, 1} {
		x := sx * legX
		for _, sz := range []float64{-1, 1} {
			z := sz * (hd - 0.10)
			bs.rubber.AddCylinderBetween([3]float64{x, 0, z}, [3]float64{x, 0.022, z}, 0.030, 0.028, 12, true, true)
			topZ := sz * (hd - 0.16)
			bs.oak.AddBeamBetween([3]float64{x, 0.022, z}, [3]float64{x, tableH - 0.06, topZ}, 0.062, 0.062)
		}
		// Horizontal side stretcher bars.
		bs.steel.AddBeamBetween([3]float64{x, 0.26, -hd + 0.12}, [3]float64{x, 0.26, hd - 0.12}, 0.036, 0.036)
		bs.steel.AddBeamBetween([3]float64{x, tableH - 0.12, -hd + 0.15}, [3]float64{x, tableH - 0.12, hd - 0.15}, 0.040, 0.040)
	}
	// Longitudinal lower stretcher + broadsheet galley storage shelf.
	bs.steel.AddBeamBetween([3]float64{-legX, 0.26, 0}, [3]float64{legX, 0.26, 0}, 0.042, 0.038)
	bs.oak.AddBox(-legX+0.03, 0.275, -hd+0.18, legX-0.03, 0.305, hd-0.18)

	// Stacks of broadsheet paste-up boards on lower shelf.
	nwsrAddCopyStack(bs, -0.36, 0.305, 0.0, 0.56, 0.44, 0.11, 6, rng)
	nwsrAddCopyStack(bs, 0.34, 0.305, 0.02, 0.52, 0.42, 0.085, 5, rng)

	// Tilted steel light-box housing & oak perimeter frame.
	boxCenter := [3]float64{0, tableH + 0.02, 0}
	bs.steel.AddOrientedBox(boxCenter, [3]float64{w - 0.06, 0.11, d - 0.06}, tilt, 0, 0)
	// Raised oak perimeter bezel around the backlit glass bed.
	frameLocal := func(lx, ly, lz, sx, sy, sz float64, dst *nwsrMeshBuilder) {
		p := nwsrVecAdd(boxCenter, nwsrRotEuler([3]float64{lx, ly, lz}, tilt, 0, 0))
		dst.AddOrientedBox(p, [3]float64{sx, sy, sz}, tilt, 0, 0)
	}
	frameLocal(0, 0.065, -hd+0.06, w, 0.034, 0.065, &bs.oak)
	frameLocal(0, 0.065, hd-0.06, w, 0.034, 0.065, &bs.oak)
	frameLocal(-hw+0.045, 0.065, 0, 0.065, 0.034, d-0.12, &bs.oak)
	frameLocal(hw-0.045, 0.065, 0, 0.065, 0.034, d-0.12, &bs.oak)
	// Front brass pencil/ruler catch rail.
	frameLocal(0, 0.088, hd-0.036, w-0.04, 0.020, 0.018, &bs.brass)

	// Glowing backlit frosted glass layout bed.
	frameLocal(0, 0.062, 0, w-0.15, 0.014, d-0.18, &bs.tableGlow)

	// Translucent galley column proof sheets & red grease-pencil crop marks on the glowing bed.
	frameLocal(-0.34, 0.072, -0.02, 0.44, 0.004, 0.58, &bs.newsprint)
	frameLocal(0.24, 0.072, 0.02, 0.44, 0.004, 0.58, &bs.newsprint)
	// Column text strips & red headline paste-up strips.
	for col := range 3 {
		cx := -0.46 + float64(col)*0.12
		frameLocal(cx, 0.076, 0.04, 0.095, 0.003, 0.36, &bs.enamel)
	}
	frameLocal(-0.34, 0.076, -0.22, 0.38, 0.004, 0.065, &bs.clipping)
	frameLocal(0.24, 0.076, -0.20, 0.36, 0.004, 0.055, &bs.clipping)

	// Brass T-square resting across the right side of the light bed.
	frameLocal(0.02, 0.082, 0.14, w-0.28, 0.006, 0.034, &bs.brass)
	frameLocal(-hw+0.085, 0.082, 0.14, 0.030, 0.018, 0.24, &bs.oak)

	// Brass & glass linen-tester loupe magnifier resting near front-right.
	loupeP := nwsrVecAdd(boxCenter, nwsrRotEuler([3]float64{0.54, 0.092, 0.24}, tilt, 0, 0))
	bs.brass.AddCylinderBetween(
		[3]float64{loupeP[0], loupeP[1] - 0.016, loupeP[2]},
		[3]float64{loupeP[0], loupeP[1] + 0.026, loupeP[2]},
		0.032, 0.028, 16, true, true,
	)
	bs.glass.AddCylinderBetween(
		[3]float64{loupeP[0], loupeP[1] + 0.024, loupeP[2]},
		[3]float64{loupeP[0], loupeP[1] + 0.030, loupeP[2]},
		0.026, 0.026, 14, true, true,
	)

	// Side articulated chrome & green-glass drafting task lamp clamped to back-right corner.
	clampP := nwsrVecAdd(boxCenter, nwsrRotEuler([3]float64{hw - 0.08, 0.075, -hd + 0.08}, tilt, 0, 0))
	jointP := [3]float64{clampP[0] + 0.06, clampP[1] + 0.20, clampP[2] - 0.04}
	headP := [3]float64{clampP[0] - 0.18, clampP[1] + 0.24, clampP[2] + 0.12}
	bs.chrome.AddBox(clampP[0]-0.028, clampP[1]-0.02, clampP[2]-0.028, clampP[0]+0.028, clampP[1]+0.03, clampP[2]+0.028)
	bs.chrome.AddCylinderBetween(clampP, jointP, 0.008, 0.008, 10, true, true)
	bs.chrome.AddCylinderBetween(jointP, headP, 0.008, 0.008, 10, true, true)
	bs.glass.AddCylinderBetween(
		[3]float64{headP[0], headP[1] - 0.055, headP[2]},
		[3]float64{headP[0], headP[1] + 0.018, headP[2]},
		0.078, 0.030, 16, false, true,
	)
	bs.lampGlow.AddCylinderBetween(
		[3]float64{headP[0], headP[1] - 0.048, headP[2]},
		[3]float64{headP[0], headP[1] - 0.012, headP[2]},
		0.022, 0.018, 12, true, true,
	)
	_ = h
}

// -----------------------------------------------------------------------------
// 3. teletype-unit: Wire-service AP/UPI teletype machine on steel pedestal with
//    acoustic hood, continuous newsprint roll, punched tape reader, and pilot lamps
// -----------------------------------------------------------------------------

func nwsrBuildTeletypeUnit(bs *nwsrBuilderSet, w, d, h float64, rng *nwsrRNG) {
	hw, hd := w*0.5, d*0.5
	pedH := 0.74

	// Four tubular steel pedestal legs with vibration-damping rubber feet on y = 0.
	legX, legZ := hw-0.08, hd-0.08
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx, lz := sx*legX, sz*legZ
			bs.rubber.AddCylinderBetween([3]float64{lx, 0, lz}, [3]float64{lx, 0.028, lz}, 0.032, 0.026, 12, true, true)
			bs.steel.AddCylinderBetween([3]float64{lx, 0.028, lz}, [3]float64{lx, pedH, lz}, 0.022, 0.020, 12, true, true)
		}
	}
	// Cross-bracing & enclosed steel wire-supply cabinet between legs.
	bs.steel.AddBox(-legX+0.01, 0.18, -legZ+0.01, legX-0.01, 0.62, legZ-0.01)
	// Front louvered vent slots & chrome access handle.
	for i := range 5 {
		vy := 0.26 + float64(i)*0.045
		bs.enamel.AddBox(-0.18, vy, legZ-0.01, 0.18, vy+0.016, legZ+0.004)
	}
	bs.chrome.AddBox(-0.06, 0.53, legZ-0.01, 0.06, 0.55, legZ+0.016)

	// Pedestal top mounting tray with rubber isolation mat.
	bs.steel.AddBox(-hw+0.02, pedH, -hd+0.02, hw-0.02, pedH+0.032, hd-0.02)
	bs.rubber.AddBox(-hw+0.04, pedH+0.032, -hd+0.04, hw-0.04, pedH+0.044, hd-0.04)

	// Main teletype chassis & sloped acoustic hood (glossy enamel + painted steel).
	bodyY := pedH + 0.044
	bs.enamel.AddBox(-hw+0.05, bodyY, -hd+0.07, hw-0.05, bodyY+0.14, hd-0.06)
	bs.steel.AddBox(-hw+0.06, bodyY+0.14, -hd+0.08, hw-0.06, bodyY+0.36, 0.12)
	// Sloped front viewing hood with translucent acoustic window.
	bs.steel.AddOrientedBox([3]float64{0, bodyY + 0.28, 0.15}, [3]float64{w - 0.14, 0.18, 0.03}, -0.45, 0, 0)
	bs.glass.AddOrientedBox([3]float64{0, bodyY + 0.285, 0.165}, [3]float64{w - 0.24, 0.11, 0.012}, -0.45, 0, 0)

	// Sloped teletype keyboard deck on front apron.
	for row := range 3 {
		ry := bodyY + 0.115 + float64(2-row)*0.016
		rz := 0.185 + float64(row)*0.030
		for col := range 9 {
			kx := -0.18 + float64(col)*0.045
			bs.chrome.AddCylinderBetween([3]float64{kx, ry, rz}, [3]float64{kx, ry + 0.014, rz}, 0.010, 0.010, 10, true, true)
			bs.newsprint.AddCylinderBetween([3]float64{kx, ry + 0.014, rz}, [3]float64{kx, ry + 0.017, rz}, 0.008, 0.008, 10, true, true)
		}
	}
	bs.enamel.AddBox(-0.11, bodyY+0.095, 0.275, 0.11, bodyY+0.112, 0.295)

	// Continuous newsprint wire-copy paper roll mounted behind top slot & cascading forward.
	rollY := bodyY + 0.42
	bs.chrome.AddCylinderBetween([3]float64{-0.22, rollY, -0.14}, [3]float64{0.22, rollY, -0.14}, 0.010, 0.010, 10, true, true)
	bs.newsprint.AddCylinderBetween([3]float64{-0.18, rollY, -0.14}, [3]float64{0.18, rollY, -0.14}, 0.078, 0.078, 18, true, true)
	// Paper web rising out of the printer slot and draping over the rear guide bar.
	bs.newsprint.AddOrientedBox([3]float64{0, bodyY + 0.46, -0.02}, [3]float64{0.34, 0.24, 0.004}, 0.24, 0, 0)
	bs.newsprint.AddOrientedBox([3]float64{0, bodyY + 0.36, -0.24}, [3]float64{0.34, 0.34, 0.004}, -0.12, 0, 0)

	// Left-side punched paper-tape reader & yellow/red spool wheel.
	spoolX := -hw + 0.02
	bs.enamel.AddBox(spoolX-0.06, bodyY+0.08, -0.08, spoolX+0.04, bodyY+0.26, 0.14)
	bs.brass.AddCylinderBetween([3]float64{spoolX - 0.075, bodyY + 0.22, 0.02}, [3]float64{spoolX - 0.055, bodyY + 0.22, 0.02}, 0.072, 0.072, 18, true, true)
	bs.clipping.AddCylinderBetween([3]float64{spoolX - 0.082, bodyY + 0.22, 0.02}, [3]float64{spoolX - 0.075, bodyY + 0.22, 0.02}, 0.024, 0.024, 12, true, true)

	// Right-front control panel: brass toggle switch + glowing amber wire-active indicator lamp.
	bs.brass.AddCylinderBetween([3]float64{hw - 0.12, bodyY + 0.14, 0.22}, [3]float64{hw - 0.12, bodyY + 0.172, 0.22}, 0.006, 0.004, 8, true, true)
	bs.chrome.AddCylinderBetween([3]float64{hw - 0.18, bodyY + 0.14, 0.22}, [3]float64{hw - 0.18, bodyY + 0.156, 0.22}, 0.015, 0.014, 12, true, true)
	bs.lampGlow.AddCylinderBetween([3]float64{hw - 0.18, bodyY + 0.156, 0.22}, [3]float64{hw - 0.18, bodyY + 0.178, 0.22}, 0.012, 0.009, 12, true, true)
	// Second urgent-bulletin pilot lamp on upper bezel.
	bs.lampGlow.AddCylinderBetween([3]float64{hw - 0.13, bodyY + 0.34, 0.13}, [3]float64{hw - 0.13, bodyY + 0.34, 0.155}, 0.011, 0.008, 12, true, true)

	_ = h
	_ = rng
}

// -----------------------------------------------------------------------------
// 4. archive-file-bank: Twin-column 4-drawer steel "morgue" clipping filing
//    cabinets with one open drawer of folders, bound archive ledgers, index box,
//    and warm brass library lamp on top
// -----------------------------------------------------------------------------

func nwsrBuildArchiveFileBank(bs *nwsrBuilderSet, w, d, h float64, rng *nwsrRNG) {
	hw, hd := w*0.5, d*0.5
	cabH := 1.34
	cols := 3
	gap := 0.016
	colW := (w - gap*float64(cols-1)) / float64(cols)

	// Recessed black rubber toe-kick plinth resting flush on y = 0.
	bs.rubber.AddBox(-hw+0.02, 0, -hd+0.02, hw-0.02, 0.045, hd-0.04)

	openCol := 1
	openRow := 2
	for c := range cols {
		x0 := -hw + float64(c)*(colW+gap)
		x1 := x0 + colW
		cx := 0.5 * (x0 + x1)

		// Steel cabinet carcass.
		bs.steel.AddBox(x0, 0.045, -hd, x1, cabH, hd-0.02)

		// 4 vertical drawers per cabinet column.
		drawArea := cabH - 0.075
		dh := drawArea / 4.0
		for r := range 4 {
			y0 := 0.060 + float64(r)*dh
			y1 := y0 + dh - 0.014
			pullZ := 0.0
			if c == openCol && r == openRow {
				pullZ = 0.28 // partially pulled open to reveal clipping folders
				// Open steel drawer box sides.
				bs.steel.AddBox(x0+0.022, y0+0.010, hd-0.30, x0+0.036, y1-0.025, hd-0.02+pullZ)
				bs.steel.AddBox(x1-0.036, y0+0.010, hd-0.30, x1-0.022, y1-0.025, hd-0.02+pullZ)
				bs.steel.AddBox(x0+0.022, y0+0.008, hd-0.30, x1-0.022, y0+0.022, hd-0.02+pullZ)
				// Hanging newsprint & manila clipping folders inside the open drawer.
				for fi := range 7 {
					fz := hd - 0.04 + float64(fi)*0.036
					slot := &bs.newsprint
					if fi%3 == 1 {
						slot = &bs.clipping
					}
					slot.AddOrientedBox([3]float64{cx, y0 + 0.135, fz}, [3]float64{colW - 0.09, 0.22, 0.010}, -0.06, 0, 0)
				}
			}
			// Drawer faceplate.
			zFace := hd - 0.02 + pullZ
			bs.steel.AddBox(x0+0.014, y0, zFace, x1-0.014, y1, zFace+0.018)
			// Brass label holder frame + white index card.
			cy := 0.5 * (y0 + y1)
			bs.brass.AddBox(cx-0.052, cy+0.038, zFace+0.018, cx+0.052, cy+0.088, zFace+0.026)
			bs.newsprint.AddBox(cx-0.042, cy+0.046, zFace+0.024, cx+0.042, cy+0.080, zFace+0.028)
			// Chrome D-pull handle & thumb latch.
			bs.chrome.AddBox(cx-0.062, cy-0.024, zFace+0.018, cx+0.062, cy-0.004, zFace+0.044)
			bs.brass.AddCylinderBetween([3]float64{cx + 0.088, cy - 0.014, zFace + 0.018}, [3]float64{cx + 0.088, cy - 0.014, zFace + 0.032}, 0.010, 0.010, 10, true, true)
		}
	}

	// Top oak counter cap spanning the filing bank.
	bs.oak.AddBox(-hw-0.012, cabH, -hd-0.01, hw+0.012, cabH+0.028, hd+0.01)
	topY := cabH + 0.028

	// Standing row of bound newspaper archive ledgers on the left half.
	for i := range 6 {
		bx := -hw + 0.09 + float64(i)*0.072
		bh := 0.26 + rng.RangeF(-0.02, 0.03)
		slot := &bs.oak
		if i%2 == 1 {
			slot = &bs.clipping
		}
		slot.AddBox(bx-0.028, topY, -0.14, bx+0.028, topY+bh, 0.16)
		bs.brass.AddBox(bx-0.022, topY+bh*0.62, 0.158, bx+0.022, topY+bh*0.72, 0.166)
		bs.newsprint.AddBox(bx-0.022, topY+0.006, -0.13, bx+0.022, topY+bh-0.006, 0.14)
	}

	// Small wooden card-catalog index box in center-right.
	bs.oak.AddBox(0.06, topY, -0.12, 0.36, topY+0.15, 0.14)
	bs.brass.AddBox(0.16, topY+0.05, 0.14, 0.26, topY+0.09, 0.154)

	// Warm brass archive reading lamp on right corner.
	nwsrAddBankerLamp(bs, hw-0.20, topY, -0.04, -0.35)
	_ = h
}

// -----------------------------------------------------------------------------
// 5. story-corkboard: Freestanding editorial assignment & investigative lead
//    corkboard with oak frame, pinned newsprint clippings, photos, red yarn
//    clue lines, pushpins, and brass overhead gallery lamp
// -----------------------------------------------------------------------------

func nwsrBuildStoryCorkboard(bs *nwsrBuilderSet, w, d, h float64, rng *nwsrRNG) {
	hw, hd := w*0.5, d*0.5
	boardBot := 0.72
	boardTop := h - 0.18
	boardZ := -0.02
	frameT := 0.065

	// Heavy oak trestle feet & vertical stanchions resting on rubber pads at y = 0.
	postX := hw - 0.09
	for _, sx := range []float64{-1, 1} {
		x := sx * postX
		// Sled foot bar with rubber pads.
		bs.rubber.AddBox(x-0.035, 0, -hd+0.02, x+0.035, 0.018, -hd+0.09)
		bs.rubber.AddBox(x-0.035, 0, hd-0.09, x+0.035, 0.018, hd-0.02)
		bs.oak.AddBox(x-0.032, 0.018, -hd+0.02, x+0.032, 0.072, hd-0.02)
		// Upright post + angled side gussets.
		bs.oak.AddBox(x-0.030, 0.072, boardZ-0.030, x+0.030, boardTop+0.04, boardZ+0.030)
		bs.steel.AddBeamBetween([3]float64{x, 0.072, -hd + 0.08}, [3]float64{x, 0.56, boardZ}, 0.024, 0.024)
		bs.steel.AddBeamBetween([3]float64{x, 0.072, hd - 0.08}, [3]float64{x, 0.56, boardZ}, 0.024, 0.024)
	}
	// Lower horizontal steel cross-brace.
	bs.steel.AddBeamBetween([3]float64{-postX, 0.30, boardZ}, [3]float64{postX, 0.30, boardZ}, 0.028, 0.028)

	// Main oak outer frame & natural cork backing panel.
	bs.oak.AddBox(-hw, boardBot, boardZ-0.032, hw, boardBot+frameT, boardZ+0.038)
	bs.oak.AddBox(-hw, boardTop-frameT, boardZ-0.032, hw, boardTop, boardZ+0.038)
	bs.oak.AddBox(-hw, boardBot, boardZ-0.032, -hw+frameT, boardTop, boardZ+0.038)
	bs.oak.AddBox(hw-frameT, boardBot, boardZ-0.032, hw, boardTop, boardZ+0.038)
	// Front pin & chalk tray ledge.
	bs.oak.AddBox(-hw+0.04, boardBot-0.01, boardZ+0.038, hw-0.04, boardBot+0.025, boardZ+0.11)
	// Cork board face.
	bs.cork.AddBox(-hw+frameT, boardBot+frameT, boardZ-0.018, hw-frameT, boardTop-frameT, boardZ+0.018)

	// Pinned newsprint clippings, headline proofs, and press photos arranged across cork face.
	type pinPt struct{ x, y float64 }
	var pins []pinPt
	innerW := w - 2*frameT - 0.16
	innerH := (boardTop - boardBot) - 2*frameT - 0.14
	cols, rows := 5, 3
	for r := range rows {
		for c := range cols {
			u := (float64(c) + 0.5) / float64(cols)
			v := (float64(r) + 0.5) / float64(rows)
			px := (-innerW*0.5 + u*innerW) + rng.RangeF(-0.04, 0.04)
			py := (boardBot + frameT + 0.07 + v*innerH) + rng.RangeF(-0.03, 0.03)
			pw := rng.RangeF(0.16, 0.26)
			ph := rng.RangeF(0.18, 0.27)
			rotZ := rng.RangeF(-0.11, 0.11)

			slot := &bs.newsprint
			if (r+c)%4 == 1 {
				slot = &bs.clipping
			}
			slot.AddOrientedBox([3]float64{px, py, boardZ + 0.024}, [3]float64{pw, ph, 0.005}, 0, 0, rotZ)

			// Brass/red pushpin at top center of each clipping.
			pinY := py + ph*0.42
			bs.brass.AddCylinderBetween([3]float64{px, pinY, boardZ + 0.018}, [3]float64{px, pinY, boardZ + 0.038}, 0.004, 0.004, 8, true, true)
			bs.clipping.AddCylinderBetween([3]float64{px, pinY, boardZ + 0.036}, [3]float64{px, pinY, boardZ + 0.046}, 0.011, 0.009, 10, true, true)
			pins = append(pins, pinPt{x: px, y: pinY})
		}
	}

	// Taut red yarn lead lines connecting related clippings across the board.
	links := [][2]int{{0, 6}, {6, 12}, {2, 7}, {7, 8}, {8, 13}, {4, 9}, {9, 14}, {1, 5}}
	for _, lk := range links {
		if lk[0] < len(pins) && lk[1] < len(pins) {
			a := [3]float64{pins[lk[0]].x, pins[lk[0]].y, boardZ + 0.038}
			b := [3]float64{pins[lk[1]].x, pins[lk[1]].y, boardZ + 0.038}
			bs.clipping.AddCylinderBetween(a, b, 0.0035, 0.0035, 6, true, true)
		}
	}

	// Twin brass overhead gallery picture-rail lights illuminating the corkboard.
	for _, sx := range []float64{-0.46, 0.46} {
		bs.brass.AddCylinderBetween([3]float64{sx, boardTop - 0.01, boardZ + 0.02}, [3]float64{sx, boardTop + 0.12, boardZ + 0.02}, 0.009, 0.009, 10, true, true)
		bs.brass.AddCylinderBetween([3]float64{sx, boardTop + 0.12, boardZ + 0.02}, [3]float64{sx, boardTop + 0.12, boardZ + 0.24}, 0.009, 0.009, 10, true, true)
		bs.brass.AddCylinderBetween([3]float64{sx - 0.18, boardTop + 0.11, boardZ + 0.24}, [3]float64{sx + 0.18, boardTop + 0.11, boardZ + 0.24}, 0.024, 0.024, 14, true, true)
		bs.lampGlow.AddCylinderBetween([3]float64{sx - 0.15, boardTop + 0.095, boardZ + 0.23}, [3]float64{sx + 0.15, boardTop + 0.095, boardZ + 0.23}, 0.014, 0.014, 10, true, true)
	}
}

// -----------------------------------------------------------------------------
// 6. editor-podium: Managing editor's paneled oak standing copy-desk podium
//    with sloped lectern, broadsheet dummy pages, brass deadline clock, call
//    bell, and gooseneck copy lamp
// -----------------------------------------------------------------------------

func nwsrBuildEditorPodium(bs *nwsrBuilderSet, w, d, h float64, rng *nwsrRNG) {
	hw, hd := w*0.5, d*0.5
	bodyH := 1.08

	// Stepped oak plinth base resting flush on y = 0.
	bs.oak.AddBox(-hw, 0, -hd, hw, 0.06, hd)
	bs.brass.AddBox(-hw+0.02, 0.06, -hd+0.02, hw-0.02, 0.08, hd-0.02)

	// Main paneled oak cabinet pedestal (open on back -Z for editor's reference shelf).
	pedW := w - 0.12
	pedD := d - 0.12
	bs.oak.AddBox(-pedW*0.5, 0.08, pedD*0.5-0.06, pedW*0.5, bodyH, pedD*0.5)   // front panel
	bs.oak.AddBox(-pedW*0.5, 0.08, -pedD*0.5, -pedW*0.5+0.06, bodyH, pedD*0.5) // left panel
	bs.oak.AddBox(pedW*0.5-0.06, 0.08, -pedD*0.5, pedW*0.5, bodyH, pedD*0.5)   // right panel
	// Internal oak reference shelf + bound city directory & stylebook.
	bs.oak.AddBox(-pedW*0.5+0.06, 0.56, -pedD*0.5+0.02, pedW*0.5-0.06, 0.59, pedD*0.5-0.06)
	nwsrAddCopyStack(bs, -0.10, 0.59, -0.02, 0.26, 0.30, 0.09, 4, rng)
	bs.clipping.AddBox(0.10, 0.59, -0.12, 0.28, 0.65, 0.12)

	// Decorative recessed front brass molding & inlaid oak panel.
	bs.brass.AddBox(-pedW*0.38, 0.24, pedD*0.5, pedW*0.38, 0.92, pedD*0.5+0.016)
	bs.oak.AddBox(-pedW*0.34, 0.28, pedD*0.5+0.008, pedW*0.34, 0.88, pedD*0.5+0.022)

	// Sloped proofreading lectern top facing -Z (or +Z for showcase; tilt gently toward +Z).
	tilt := 0.20
	topCenter := [3]float64{0, bodyH + 0.05, 0}
	bs.oak.AddOrientedBox(topCenter, [3]float64{w, 0.048, d}, tilt, 0, 0)
	// Brass paper-stop lip rail along front edge of lectern.
	lipP := nwsrVecAdd(topCenter, nwsrRotEuler([3]float64{0, 0.036, hd - 0.03}, tilt, 0, 0))
	bs.brass.AddOrientedBox(lipP, [3]float64{w - 0.04, 0.026, 0.022}, tilt, 0, 0)

	// Spread-open broadsheet dummy proof & red editor's grease pencil on lectern.
	sheetP := nwsrVecAdd(topCenter, nwsrRotEuler([3]float64{-0.04, 0.028, 0.02}, tilt, 0, 0))
	bs.newsprint.AddOrientedBox(sheetP, [3]float64{0.56, 0.008, 0.42}, tilt, 0.03, 0)
	markP := nwsrVecAdd(topCenter, nwsrRotEuler([3]float64{-0.06, 0.035, -0.08}, tilt, 0, 0))
	bs.clipping.AddOrientedBox(markP, [3]float64{0.42, 0.004, 0.045}, tilt, 0.03, 0)
	penP := nwsrVecAdd(topCenter, nwsrRotEuler([3]float64{0.22, 0.032, 0.14}, tilt, 0, 0))
	bs.clipping.AddCylinderBetween(
		[3]float64{penP[0] - 0.07, penP[1], penP[2]},
		[3]float64{penP[0] + 0.07, penP[1], penP[2] - 0.03},
		0.005, 0.004, 8, true, true,
	)

	// Brass desk call bell on right rear corner of lectern.
	bellP := nwsrVecAdd(topCenter, nwsrRotEuler([3]float64{hw - 0.12, 0.026, -hd + 0.14}, tilt, 0, 0))
	bs.enamel.AddCylinderBetween(bellP, [3]float64{bellP[0], bellP[1] + 0.012, bellP[2]}, 0.048, 0.046, 14, true, true)
	bs.brass.AddCylinderBetween([3]float64{bellP[0], bellP[1] + 0.012, bellP[2]}, [3]float64{bellP[0], bellP[1] + 0.048, bellP[2]}, 0.044, 0.020, 14, true, true)
	bs.chrome.AddCylinderBetween([3]float64{bellP[0], bellP[1] + 0.048, bellP[2]}, [3]float64{bellP[0], bellP[1] + 0.062, bellP[2]}, 0.010, 0.008, 10, true, true)

	// Mounted brass analog deadline clock rising from center-back of podium.
	clockBase := nwsrVecAdd(topCenter, nwsrRotEuler([3]float64{0, 0.025, -hd + 0.08}, tilt, 0, 0))
	clockC := [3]float64{clockBase[0], h - 0.12, clockBase[2]}
	bs.brass.AddCylinderBetween(clockBase, [3]float64{clockC[0], clockC[1] - 0.09, clockC[2]}, 0.016, 0.014, 12, true, true)
	bs.brass.AddCylinderBetween([3]float64{clockC[0], clockC[1], clockC[2] - 0.028}, [3]float64{clockC[0], clockC[1], clockC[2] + 0.028}, 0.105, 0.105, 22, true, true)
	bs.newsprint.AddCylinderBetween([3]float64{clockC[0], clockC[1], clockC[2] + 0.026}, [3]float64{clockC[0], clockC[1], clockC[2] + 0.032}, 0.092, 0.092, 20, true, true)
	// Clock hands set near 11:55 deadline!
	bs.enamel.AddBeamBetween([3]float64{clockC[0], clockC[1], clockC[2] + 0.035}, [3]float64{clockC[0] - 0.018, clockC[1] + 0.056, clockC[2] + 0.035}, 0.008, 0.004)
	bs.clipping.AddBeamBetween([3]float64{clockC[0], clockC[1], clockC[2] + 0.036}, [3]float64{clockC[0] - 0.038, clockC[1] + 0.068, clockC[2] + 0.036}, 0.005, 0.004)
	bs.glass.AddCylinderBetween([3]float64{clockC[0], clockC[1], clockC[2] + 0.037}, [3]float64{clockC[0], clockC[1], clockC[2] + 0.041}, 0.094, 0.094, 20, true, true)

	// Brass gooseneck copy lamp on left-rear corner with glowing warm bulb.
	lampBase := nwsrVecAdd(topCenter, nwsrRotEuler([3]float64{-hw + 0.12, 0.024, -hd + 0.10}, tilt, 0, 0))
	lampTop := [3]float64{lampBase[0] + 0.06, lampBase[1] + 0.24, lampBase[2] + 0.06}
	bs.brass.AddCylinderBetween(lampBase, [3]float64{lampBase[0], lampBase[1] + 0.18, lampBase[2] - 0.02}, 0.009, 0.008, 10, true, true)
	bs.brass.AddCylinderBetween([3]float64{lampBase[0], lampBase[1] + 0.18, lampBase[2] - 0.02}, lampTop, 0.008, 0.008, 10, true, true)
	bs.brass.AddCylinderBetween([3]float64{lampTop[0] - 0.08, lampTop[1], lampTop[2]}, [3]float64{lampTop[0] + 0.08, lampTop[1], lampTop[2]}, 0.026, 0.026, 14, true, true)
	bs.lampGlow.AddCylinderBetween([3]float64{lampTop[0] - 0.065, lampTop[1] - 0.012, lampTop[2]}, [3]float64{lampTop[0] + 0.065, lampTop[1] - 0.012, lampTop[2]}, 0.015, 0.015, 10, true, true)
}

// -----------------------------------------------------------------------------
// 7. coffee-cart: Mid-century rolling newsroom refreshment cart with brushed
//    chrome coffee percolator urn, glowing pilot light, stacked diner mugs,
//    sugar/creamer canisters, and fresh morning broadsheets
// -----------------------------------------------------------------------------

func nwsrBuildCoffeeCart(bs *nwsrBuilderSet, w, d, h float64, rng *nwsrRNG) {
	hw, hd := w*0.5, d*0.5
	lowY := 0.22
	topY := 0.80
	handleH := 0.94

	// Four rubber caster wheels & brushed chrome tubular uprights resting on y = 0.
	postX, postZ := hw-0.06, hd-0.06
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px, pz := sx*postX, sz*postZ
			// Caster wheel & chrome fork.
			bs.rubber.AddCylinderBetween([3]float64{px - 0.014, 0.036, pz}, [3]float64{px + 0.014, 0.036, pz}, 0.036, 0.036, 14, true, true)
			bs.chrome.AddBox(px-0.018, 0.048, pz-0.018, px+0.018, 0.085, pz+0.018)
			// Vertical chrome frame post.
			topPost := topY + 0.05
			if sx > 0 {
				topPost = handleH // raised push-handle side
			}
			bs.chrome.AddCylinderBetween([3]float64{px, 0.085, pz}, [3]float64{px, topPost, pz}, 0.014, 0.014, 12, true, true)
		}
	}
	// Raised push-handle crossbar & black rubber grip on right end.
	bs.chrome.AddCylinderBetween([3]float64{postX, handleH, -postZ}, [3]float64{postX, handleH, postZ}, 0.014, 0.014, 12, true, true)
	bs.rubber.AddCylinderBetween([3]float64{postX, handleH, -postZ + 0.06}, [3]float64{postX, handleH, postZ - 0.06}, 0.019, 0.019, 12, true, true)

	// Two oak laminate cart shelves with chrome perimeter gallery rails.
	for _, sy := range []float64{lowY, topY} {
		bs.oak.AddBox(-hw+0.03, sy-0.024, -hd+0.03, hw-0.03, sy, hd-0.03)
		// Chrome safety rail bars around shelf perimeter.
		railY := sy + 0.045
		bs.chrome.AddCylinderBetween([3]float64{-postX, railY, -postZ}, [3]float64{postX, railY, -postZ}, 0.006, 0.006, 8, true, true)
		bs.chrome.AddCylinderBetween([3]float64{-postX, railY, postZ}, [3]float64{postX, railY, postZ}, 0.006, 0.006, 8, true, true)
		bs.chrome.AddCylinderBetween([3]float64{-postX, railY, -postZ}, [3]float64{-postX, railY, postZ}, 0.006, 0.006, 8, true, true)
	}

	// Large brushed chrome commercial coffee percolator urn on left-center of top tier.
	urnX, urnZ := -0.18, -0.02
	// Black Bakelite base ring & feet.
	bs.enamel.AddCylinderBetween([3]float64{urnX, topY, urnZ}, [3]float64{urnX, topY + 0.062, urnZ}, 0.138, 0.128, 22, true, true)
	// Brushed chrome cylindrical urn body.
	bs.chrome.AddCylinderBetween([3]float64{urnX, topY + 0.062, urnZ}, [3]float64{urnX, topY + 0.38, urnZ}, 0.132, 0.132, 24, true, true)
	// Domed lid + black Bakelite finial knob.
	bs.chrome.AddCylinderBetween([3]float64{urnX, topY + 0.38, urnZ}, [3]float64{urnX, topY + 0.425, urnZ}, 0.134, 0.072, 20, true, true)
	bs.enamel.AddCylinderBetween([3]float64{urnX, topY + 0.425, urnZ}, [3]float64{urnX, topY + 0.46, urnZ}, 0.024, 0.030, 14, true, true)
	// Side Bakelite carry handles.
	for _, sx := range []float64{-1, 1} {
		bs.enamel.AddTorus([3]float64{urnX + sx*0.135, topY + 0.28, urnZ}, 0.042, 0.011, 14, 8, math.Pi*0.5, 0, 0)
	}
	// Front dispensing spigot, glass sight-gauge tube, and glowing amber brew pilot light.
	bs.chrome.AddCylinderBetween([3]float64{urnX, topY + 0.105, urnZ + 0.12}, [3]float64{urnX, topY + 0.105, urnZ + 0.185}, 0.014, 0.012, 10, true, true)
	bs.enamel.AddBox(urnX-0.024, topY+0.125, urnZ+0.16, urnX+0.024, topY+0.152, urnZ+0.184)
	bs.glass.AddCylinderBetween([3]float64{urnX + 0.045, topY + 0.10, urnZ + 0.135}, [3]float64{urnX + 0.045, topY + 0.34, urnZ + 0.135}, 0.011, 0.011, 10, true, true)
	bs.lampGlow.AddCylinderBetween([3]float64{urnX - 0.055, topY + 0.032, urnZ + 0.128}, [3]float64{urnX - 0.055, topY + 0.032, urnZ + 0.148}, 0.014, 0.011, 12, true, true)

	// Stacked ceramic diner mugs & brass sugar/creamer canisters on right side of top tier.
	mugPositions := [][3]float64{
		{0.16, topY, -0.10},
		{0.26, topY, -0.08},
		{0.21, topY + 0.088, -0.09},
		{0.14, topY, 0.10},
	}
	for _, mp := range mugPositions {
		bs.newsprint.AddCylinderBetween([3]float64{mp[0], mp[1], mp[2]}, [3]float64{mp[0], mp[1] + 0.088, mp[2]}, 0.036, 0.040, 14, true, true)
		bs.newsprint.AddTorus([3]float64{mp[0] + 0.040, mp[1] + 0.044, mp[2]}, 0.020, 0.0055, 12, 6, math.Pi*0.5, 0, 0)
	}
	// Sugar & creamer canisters with chrome lids.
	bs.brass.AddCylinderBetween([3]float64{0.28, topY, 0.11}, [3]float64{0.28, topY + 0.11, 0.11}, 0.042, 0.042, 14, true, true)
	bs.chrome.AddCylinderBetween([3]float64{0.28, topY + 0.11, 0.11}, [3]float64{0.28, topY + 0.125, 0.11}, 0.044, 0.032, 14, true, true)

	// Lower shelf: bundled fresh morning edition stacks & spare ceramic carafe.
	nwsrAddCopyStack(bs, -0.16, lowY, 0.0, 0.34, 0.30, 0.14, 6, rng)
	bs.clipping.AddBox(-0.34, lowY+0.06, -0.02, 0.02, lowY+0.075, 0.02) // twine band
	bs.chrome.AddCylinderBetween([3]float64{0.22, lowY, 0.0}, [3]float64{0.22, lowY + 0.22, 0.0}, 0.068, 0.052, 16, true, true)
	bs.enamel.AddTorus([3]float64{0.29, lowY + 0.13, 0.0}, 0.042, 0.010, 12, 6, math.Pi*0.5, 0, 0)
	_ = h
}

// -----------------------------------------------------------------------------
// 8. editorial-newsroom: Full assembled mid-century newspaper newsroom &
//    editorial bullpen diorama with oak-wainscoted walls, backlit "CITY DESK"
//    transom sign, hanging green-shaded bullpen pendant lamps, and all 7 props
// -----------------------------------------------------------------------------

func nwsrBuildEditorialNewsroom(bs *nwsrBuilderSet, w, d, h float64, rng *nwsrRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.06
	wallT := 0.14

	// Planked timber newsroom floor resting flush on y = 0.
	bs.oak.AddBox(-hw, 0, -hd, hw, floorH, hd)
	// Subtle dark rubber aisle runner leading to the editor's podium.
	bs.rubber.AddBox(-0.78, floorH, -0.20, 0.78, floorH+0.010, hd-0.25)

	// Back wall & left/right walls (open +Z front for diorama camera framing).
	bs.steel.AddBox(-hw, floorH, -hd, hw, h, -hd+wallT)
	bs.steel.AddBox(-hw, floorH, -hd, -hw+wallT, h, hd)
	bs.steel.AddBox(hw-wallT, floorH, -hd, hw, h, hd)

	// Warm oak wainscoting & brass chair-rail trim around all three interior walls.
	wainH := floorH + 1.18
	bs.oak.AddBox(-hw+wallT, floorH, -hd+wallT, hw-wallT, wainH, -hd+wallT+0.03)
	bs.brass.AddBox(-hw+wallT, wainH, -hd+wallT, hw-wallT, wainH+0.035, -hd+wallT+0.045)
	bs.oak.AddBox(-hw+wallT, floorH, -hd+wallT, -hw+wallT+0.03, wainH, hd)
	bs.brass.AddBox(-hw+wallT, wainH, -hd+wallT, -hw+wallT+0.045, wainH+0.035, hd)
	bs.oak.AddBox(hw-wallT-0.03, floorH, -hd+wallT, hw-wallT, wainH, hd)
	bs.brass.AddBox(hw-wallT-0.045, wainH, -hd+wallT, hw-wallT, wainH+0.035, hd)

	// Backlit frosted glass "CITY DESK" transom light-box centered on upper back wall.
	signY := h - 0.56
	signZ := -hd + wallT + 0.04
	bs.oak.AddBox(-1.42, signY-0.24, signZ-0.02, 1.42, signY+0.24, signZ+0.08)
	bs.brass.AddBox(-1.38, signY-0.20, signZ+0.06, 1.38, signY+0.20, signZ+0.10)
	bs.tableGlow.AddBox(-1.32, signY-0.16, signZ+0.08, 1.32, signY+0.16, signZ+0.115)

	// Overhead steel ceiling beams & 4 hanging green-shaded industrial bullpen pendant lamps.
	for _, bz := range []float64{-1.6, 1.4} {
		bs.steel.AddBox(-hw+wallT, h-0.14, bz-0.08, hw-wallT, h, bz+0.08)
		for _, bx := range []float64{-2.1, 2.1} {
			bs.brass.AddCylinderBetween([3]float64{bx, h - 0.14, bz}, [3]float64{bx, h - 0.78, bz}, 0.010, 0.010, 10, true, true)
			bs.glass.AddCylinderBetween([3]float64{bx, h - 0.94, bz}, [3]float64{bx, h - 0.78, bz}, 0.24, 0.065, 18, false, true)
			bs.lampGlow.AddCylinderBetween([3]float64{bx, h - 0.96, bz}, [3]float64{bx, h - 0.85, bz}, 0.055, 0.045, 14, true, true)
		}
	}

	// 1. Managing editor's podium commanding the back center of the bullpen.
	var podium nwsrBuilderSet
	nwsrBuildEditorPodium(&podium, 0.92, 0.68, 1.48, rng)
	nwsrAppendSet(bs, &podium, [3]float64{0, floorH, -hd + 1.35}, 0, 0, 0, 1.0)

	// 2. Story lead corkboard mounted against the back-left wall behind the bullpen.
	var board nwsrBuilderSet
	nwsrBuildStoryCorkboard(&board, 1.84, 0.56, 1.98, rng)
	nwsrAppendSet(bs, &board, [3]float64{-2.35, floorH, -hd + 0.55}, 0, 0, 0, 1.0)

	// 3. Wire-service teletype unit in the back-right wire corner.
	var tty nwsrBuilderSet
	nwsrBuildTeletypeUnit(&tty, 0.78, 0.72, 1.34, rng)
	nwsrAppendSet(bs, &tty, [3]float64{2.75, floorH, -hd + 0.92}, 0, -0.35, 0, 1.0)

	// 4. Three reporter desks arranged in a lively editorial bullpen cluster.
	deskPlacements := []struct {
		x, z, yaw float64
	}{
		{-2.15, 0.35, 0.12},
		{-2.15, 2.15, -0.08},
		{2.10, 1.85, -0.22},
	}
	for _, dp := range deskPlacements {
		var desk nwsrBuilderSet
		nwsrBuildReporterDesk(&desk, 1.52, 0.86, 1.18, rng)
		nwsrAppendSet(bs, &desk, [3]float64{dp.x, floorH, dp.z}, 0, dp.yaw, 0, 1.0)
	}

	// 5. Galley layout light-table positioned in the right-center paste-up bay.
	var lt nwsrBuilderSet
	nwsrBuildLayoutLightTable(&lt, 1.68, 0.98, 1.16, rng)
	nwsrAppendSet(bs, &lt, [3]float64{2.35, floorH, 0.05}, 0, -math.Pi*0.5, 0, 1.0)

	// 6. Morgue archive filing cabinet bank lined along the left wall.
	var files nwsrBuilderSet
	nwsrBuildArchiveFileBank(&files, 1.44, 0.64, 1.64, rng)
	nwsrAppendSet(bs, &files, [3]float64{-hw + wallT + 0.42, floorH, 0.95}, 0, math.Pi*0.5, 0, 1.0)

	// 7. Rolling newsroom coffee cart parked in the front-right deadline aisle.
	var cart nwsrBuilderSet
	nwsrBuildCoffeeCart(&cart, 0.94, 0.58, 1.26, rng)
	nwsrAppendSet(bs, &cart, [3]float64{hw - wallT - 0.78, floorH, 2.65}, 0, -0.45, 0, 1.0)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with newsroom lighting
// -----------------------------------------------------------------------------

// BuildNewsroomSceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated newsroom prop GLB asset under style-matched lighting.
func BuildNewsroomSceneDoc(glbRelPath string, report NewsroomReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.8, radius*2.40)

	az := 0.46
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.05, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := nwsrLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := nwsrResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = nwsrResolveStyle(DefaultNewsroomStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(180.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.05)
	fogMaxOp := float32(0.32)

	modelID := "newsroom_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    nwsrRoundF32(camX),
			Y:    nwsrRoundF32(camY),
			PosZ: nwsrRoundF32(camZ),
			RotX: nwsrRoundF32(camPitch),
			RotY: nwsrRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "newsroom_key",
			Name: "Newsroom Key Light",
			X:    nwsrRoundF32(cx - dist*0.58),
			Y:    nwsrRoundF32(cy + dist*1.14),
			PosZ: nwsrRoundF32(cz + dist*0.64),
			RotX: -0.64,
			RotY: -0.58,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "bullpen_fill",
			Name: "Bullpen Desk Fill Light",
			X:    nwsrRoundF32(cx + spanX*0.70),
			Y:    nwsrRoundF32(max(1.8, spanY*0.88)),
			PosZ: nwsrRoundF32(cz - spanZ*0.52),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     nwsrRoundF32(max(14.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Newsroom " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Newsroom - " + report.Type,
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

// BuildNewsroomSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated newsroom asset.
func BuildNewsroomSceneYAML(glbRelPath string, report NewsroomReport) ([]byte, error) {
	doc := BuildNewsroomSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate newsroom scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode newsroom scene: %w", err)
	}
	return raw, nil
}

func nwsrLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(nwsrClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func nwsrRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
