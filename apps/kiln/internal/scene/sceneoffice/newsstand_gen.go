package sceneoffice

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

// Supported procedural city street newsstand, magazine kiosk, phone booth, and
// metro entrance prop presets for BuildNewsstand.
const (
	NewsstandTypeCornerNewsstand  = "corner-newsstand"
	NewsstandTypeMagazineRack     = "magazine-rack"
	NewsstandTypePhoneBooth       = "phone-booth"
	NewsstandTypeNewspaperBox     = "newspaper-box"
	NewsstandTypeMetroKioskSign   = "metro-kiosk-sign"
	NewsstandTypeSidewalkBench    = "sidewalk-bench"
	NewsstandTypePosterColumn     = "poster-column"
	NewsstandTypeCityStreetCorner = "city-street-corner"
)

// Supported material and lighting styles for BuildNewsstand.
const (
	NewsstandStyleManhattanGreen = "manhattan-green"
	NewsstandStyleParisMorris    = "paris-morris"
	NewsstandStyleLondonRed      = "london-red"
	NewsstandStyleTokyoNeon      = "tokyo-neon"
)

// Defaults for procedural city street newsstand prop generation.
const (
	DefaultNewsstandType  = NewsstandTypeCornerNewsstand
	DefaultNewsstandStyle = NewsstandStyleManhattanGreen
	DefaultNewsstandSeed  = int64(1)
)

// NewsstandTypes returns all 8 supported newsstand prop presets in canonical order.
func NewsstandTypes() []string {
	return []string{
		NewsstandTypeCornerNewsstand,
		NewsstandTypeMagazineRack,
		NewsstandTypePhoneBooth,
		NewsstandTypeNewspaperBox,
		NewsstandTypeMetroKioskSign,
		NewsstandTypeSidewalkBench,
		NewsstandTypePosterColumn,
		NewsstandTypeCityStreetCorner,
	}
}

// NewsstandStyles returns all 4 supported newsstand styles in canonical order.
func NewsstandStyles() []string {
	return []string{
		NewsstandStyleManhattanGreen,
		NewsstandStyleParisMorris,
		NewsstandStyleLondonRed,
		NewsstandStyleTokyoNeon,
	}
}

// NewsstandOptions configures procedural city street newsstand, magazine kiosk,
// phone booth, and metro entrance prop generation. Generated assets rest flush
// on y = 0 with deterministic geometry, clean UVs, outward unit normals,
// tangents, and multi-material PBR slots.
type NewsstandOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// NewsstandReport summarizes a generated procedural newsstand prop asset.
type NewsstandReport struct {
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

type nwstDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func nwstDefaultDims(preset string) (nwstDefaults, bool) {
	switch preset {
	case NewsstandTypeCornerNewsstand:
		return nwstDefaults{Width: 2.80, Depth: 1.85, Height: 2.85}, true
	case NewsstandTypeMagazineRack:
		return nwstDefaults{Width: 1.45, Depth: 0.62, Height: 1.62}, true
	case NewsstandTypePhoneBooth:
		return nwstDefaults{Width: 1.04, Depth: 1.04, Height: 2.52}, true
	case NewsstandTypeNewspaperBox:
		return nwstDefaults{Width: 1.40, Depth: 0.52, Height: 1.24}, true
	case NewsstandTypeMetroKioskSign:
		return nwstDefaults{Width: 2.40, Depth: 0.72, Height: 3.15}, true
	case NewsstandTypeSidewalkBench:
		return nwstDefaults{Width: 1.88, Depth: 0.68, Height: 0.88}, true
	case NewsstandTypePosterColumn:
		return nwstDefaults{Width: 1.18, Depth: 1.18, Height: 3.45}, true
	case NewsstandTypeCityStreetCorner:
		return nwstDefaults{Width: 7.40, Depth: 5.80, Height: 3.55}, true
	default:
		return nwstDefaults{}, false
	}
}

type nwstStyleSpec struct {
	castIronRGB   [3]float32
	castIronRgh   float32
	castIronMet   float32
	bronzeRGB     [3]float32
	bronzeRgh     float32
	bronzeMet     float32
	awningARGB    [3]float32
	awningBRGB    [3]float32
	glassRGB      [3]float32
	glassAlpha    float32
	magRedRGB     [3]float32
	magBlueRGB    [3]float32
	magGoldRGB    [3]float32
	newsprintRGB  [3]float32
	concreteRGB   [3]float32
	concreteRgh   float32
	chromeRGB     [3]float32
	lightboxRGB   [3]float32
	lightboxGain  float32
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

func nwstResolveStyle(name string) (string, nwstStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultNewsstandStyle
	}
	switch s {
	case NewsstandStyleManhattanGreen:
		return s, nwstStyleSpec{
			castIronRGB:   [3]float32{0.11, 0.24, 0.17},
			castIronRgh:   0.38,
			castIronMet:   0.72,
			bronzeRGB:     [3]float32{0.26, 0.21, 0.14},
			bronzeRgh:     0.34,
			bronzeMet:     0.86,
			awningARGB:    [3]float32{0.12, 0.30, 0.20},
			awningBRGB:    [3]float32{0.91, 0.88, 0.80},
			glassRGB:      [3]float32{0.76, 0.86, 0.88},
			glassAlpha:    0.34,
			magRedRGB:     [3]float32{0.78, 0.16, 0.15},
			magBlueRGB:    [3]float32{0.16, 0.38, 0.72},
			magGoldRGB:    [3]float32{0.88, 0.66, 0.16},
			newsprintRGB:  [3]float32{0.84, 0.82, 0.76},
			concreteRGB:   [3]float32{0.52, 0.51, 0.49},
			concreteRgh:   0.86,
			chromeRGB:     [3]float32{0.86, 0.88, 0.90},
			lightboxRGB:   [3]float32{1.00, 0.88, 0.64},
			lightboxGain:  3.6,
			skyZenith:     "#2b4566",
			skyHorizon:    "#b7c4d0",
			skyGround:     "#2a2c2e",
			fogColor:      "#7a8690",
			keyHex:        "#ffe4bc",
			fillHex:       "#9fc0e4",
			ambientHex:    "#58626e",
			keyIntensity:  2.40,
			fillIntensity: 0.95,
			ambientInt:    0.45,
			iblInt:        0.62,
			fogDensity:    0.0016,
		}, nil
	case NewsstandStyleParisMorris:
		return s, nwstStyleSpec{
			castIronRGB:   [3]float32{0.12, 0.27, 0.22},
			castIronRgh:   0.40,
			castIronMet:   0.68,
			bronzeRGB:     [3]float32{0.44, 0.35, 0.20},
			bronzeRgh:     0.32,
			bronzeMet:     0.88,
			awningARGB:    [3]float32{0.54, 0.13, 0.17},
			awningBRGB:    [3]float32{0.93, 0.89, 0.80},
			glassRGB:      [3]float32{0.82, 0.88, 0.84},
			glassAlpha:    0.36,
			magRedRGB:     [3]float32{0.72, 0.18, 0.24},
			magBlueRGB:    [3]float32{0.20, 0.36, 0.58},
			magGoldRGB:    [3]float32{0.86, 0.68, 0.26},
			newsprintRGB:  [3]float32{0.87, 0.84, 0.77},
			concreteRGB:   [3]float32{0.58, 0.56, 0.52},
			concreteRgh:   0.84,
			chromeRGB:     [3]float32{0.84, 0.82, 0.78},
			lightboxRGB:   [3]float32{1.00, 0.82, 0.50},
			lightboxGain:  3.8,
			skyZenith:     "#384d6c",
			skyHorizon:    "#d8c6b4",
			skyGround:     "#36302a",
			fogColor:      "#9e9082",
			keyHex:        "#ffdcb0",
			fillHex:       "#b2c4da",
			ambientHex:    "#6a5f54",
			keyIntensity:  2.35,
			fillIntensity: 0.90,
			ambientInt:    0.46,
			iblInt:        0.60,
			fogDensity:    0.0018,
		}, nil
	case NewsstandStyleLondonRed:
		return s, nwstStyleSpec{
			castIronRGB:   [3]float32{0.62, 0.10, 0.10},
			castIronRgh:   0.32,
			castIronMet:   0.64,
			bronzeRGB:     [3]float32{0.18, 0.17, 0.16},
			bronzeRgh:     0.36,
			bronzeMet:     0.84,
			awningARGB:    [3]float32{0.13, 0.20, 0.36},
			awningBRGB:    [3]float32{0.92, 0.90, 0.86},
			glassRGB:      [3]float32{0.78, 0.84, 0.88},
			glassAlpha:    0.34,
			magRedRGB:     [3]float32{0.82, 0.22, 0.16},
			magBlueRGB:    [3]float32{0.14, 0.34, 0.64},
			magGoldRGB:    [3]float32{0.90, 0.72, 0.20},
			newsprintRGB:  [3]float32{0.85, 0.84, 0.80},
			concreteRGB:   [3]float32{0.46, 0.46, 0.47},
			concreteRgh:   0.88,
			chromeRGB:     [3]float32{0.88, 0.89, 0.91},
			lightboxRGB:   [3]float32{1.00, 0.92, 0.74},
			lightboxGain:  3.4,
			skyZenith:     "#3a4858",
			skyHorizon:    "#adb8c2",
			skyGround:     "#2b2e32",
			fogColor:      "#848e96",
			keyHex:        "#ffe8ca",
			fillHex:       "#a4bad0",
			ambientHex:    "#5c646e",
			keyIntensity:  2.20,
			fillIntensity: 1.05,
			ambientInt:    0.48,
			iblInt:        0.58,
			fogDensity:    0.0022,
		}, nil
	case NewsstandStyleTokyoNeon:
		return s, nwstStyleSpec{
			castIronRGB:   [3]float32{0.16, 0.20, 0.26},
			castIronRgh:   0.30,
			castIronMet:   0.78,
			bronzeRGB:     [3]float32{0.24, 0.25, 0.28},
			bronzeRgh:     0.28,
			bronzeMet:     0.90,
			awningARGB:    [3]float32{0.74, 0.16, 0.20},
			awningBRGB:    [3]float32{0.94, 0.94, 0.96},
			glassRGB:      [3]float32{0.70, 0.88, 0.94},
			glassAlpha:    0.32,
			magRedRGB:     [3]float32{0.90, 0.20, 0.34},
			magBlueRGB:    [3]float32{0.14, 0.56, 0.86},
			magGoldRGB:    [3]float32{0.96, 0.76, 0.18},
			newsprintRGB:  [3]float32{0.88, 0.88, 0.86},
			concreteRGB:   [3]float32{0.42, 0.43, 0.46},
			concreteRgh:   0.82,
			chromeRGB:     [3]float32{0.90, 0.92, 0.95},
			lightboxRGB:   [3]float32{0.76, 0.95, 1.00},
			lightboxGain:  4.4,
			skyZenith:     "#141c30",
			skyHorizon:    "#4a5878",
			skyGround:     "#181c24",
			fogColor:      "#2e384e",
			keyHex:        "#dbeaff",
			fillHex:       "#ff9e74",
			ambientHex:    "#36425c",
			keyIntensity:  2.15,
			fillIntensity: 1.12,
			ambientInt:    0.40,
			iblInt:        0.56,
			fogDensity:    0.0020,
		}, nil
	default:
		return "", nwstStyleSpec{}, fmt.Errorf("scene: unsupported newsstand style %q (want one of: %s)", name, strings.Join(NewsstandStyles(), ", "))
	}
}

type nwstResolvedOpts struct {
	preset  string
	style   string
	palette nwstStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims nwstDefaults
	seed    int64
}

func nwstIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func nwstResolveOptions(opts NewsstandOptions) (nwstResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultNewsstandType
	}
	defs, ok := nwstDefaultDims(preset)
	if !ok {
		return nwstResolvedOpts{}, fmt.Errorf("scene: unsupported newsstand type %q (want one of: %s)", opts.Type, strings.Join(NewsstandTypes(), ", "))
	}

	styleName, pal, err := nwstResolveStyle(opts.Style)
	if err != nil {
		return nwstResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !nwstIsPosFinite(w) {
		return nwstResolvedOpts{}, fmt.Errorf("scene: newsstand width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !nwstIsPosFinite(d) {
		return nwstResolvedOpts{}, fmt.Errorf("scene: newsstand depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !nwstIsPosFinite(h) {
		return nwstResolvedOpts{}, fmt.Errorf("scene: newsstand height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultNewsstandSeed
	}

	return nwstResolvedOpts{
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

// nwstRNG is a deterministic xorshift64* PRNG for newsstand prop generation.
type nwstRNG struct {
	state uint64
}

func nwstNewRNG(seed int64) *nwstRNG {
	s := uint64(seed) ^ 0x4e5753544b494f53
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &nwstRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *nwstRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *nwstRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *nwstRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

func (r *nwstRNG) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// nwstMeshBuilder accumulates geometry for one PBR material slot.
type nwstMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type nwstBuilderSet struct {
	castIron  nwstMeshBuilder
	bronze    nwstMeshBuilder
	awningA   nwstMeshBuilder
	awningB   nwstMeshBuilder
	glass     nwstMeshBuilder
	magRed    nwstMeshBuilder
	magBlue   nwstMeshBuilder
	magGold   nwstMeshBuilder
	newsprint nwstMeshBuilder
	concrete  nwstMeshBuilder
	chrome    nwstMeshBuilder
	lightbox  nwstMeshBuilder
}

func (bs *nwstBuilderSet) AllBuilders() []*nwstMeshBuilder {
	return []*nwstMeshBuilder{
		&bs.castIron,
		&bs.bronze,
		&bs.awningA,
		&bs.awningB,
		&bs.glass,
		&bs.magRed,
		&bs.magBlue,
		&bs.magGold,
		&bs.newsprint,
		&bs.concrete,
		&bs.chrome,
		&bs.lightbox,
	}
}

func (bs *nwstBuilderSet) magByIndex(i int) *nwstMeshBuilder {
	switch i % 3 {
	case 0:
		return &bs.magRed
	case 1:
		return &bs.magBlue
	default:
		return &bs.magGold
	}
}

func nwstClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func nwstVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func nwstVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func nwstVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func nwstVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func nwstVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func nwstVecNorm(a [3]float64) [3]float64 {
	l := nwstVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func nwstToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func nwstRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func nwstPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *nwstMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := nwstVecSub(c, a)
	ac := nwstVecSub(d, a)
	cr := nwstVecCross(ab, ac)
	if nwstVecLen(cr) < 1e-12 {
		return
	}
	n := nwstVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := nwstToVec3(n)
	b.Pos = append(b.Pos, nwstToVec3(a), nwstToVec3(c), nwstToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv, nwstPlanarUV(a, n, uvScale), nwstPlanarUV(c, n, uvScale), nwstPlanarUV(d, n, uvScale))
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *nwstMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := nwstVecSub(c, a)
	ad := nwstVecSub(e, a)
	cr := nwstVecCross(ab, ad)
	if nwstVecLen(cr) < 1e-12 {
		b.AddTri(a, c, d, uvScale)
		b.AddTri(a, d, e, uvScale)
		return
	}
	n := nwstVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := nwstToVec3(n)
	b.Pos = append(b.Pos, nwstToVec3(a), nwstToVec3(c), nwstToVec3(d), nwstToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		nwstPlanarUV(a, n, uvScale),
		nwstPlanarUV(c, n, uvScale),
		nwstPlanarUV(d, n, uvScale),
		nwstPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *nwstMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *nwstMeshBuilder) AddOrientedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	xform := func(x, y, z float64) [3]float64 {
		return nwstVecAdd(center, nwstRotEuler([3]float64{x, y, z}, rx, ry, rz))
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

func (b *nwstMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

		n0 := nwstVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := nwstVecNorm([3]float64{c1 * nr, ny, s1 * nr})

		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, nwstToVec3(p00), nwstToVec3(p01), nwstToVec3(p11), nwstToVec3(p10))
			b.Nrm = append(b.Nrm, nwstToVec3(n0), nwstToVec3(n0), nwstToVec3(n1), nwstToVec3(n1))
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

func (b *nwstMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	axis := nwstVecSub(c, a)
	length := nwstVecLen(axis)
	if segs < 3 || length < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	dir := nwstVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := nwstVecNorm(nwstVecCross(ref, dir))
	vAxis := nwstVecNorm(nwstVecCross(dir, uAxis))

	dr := rBot - rTop
	slopeLen := math.Sqrt(length*length + dr*dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	pt := func(origin [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return nwstVecAdd(origin, nwstVecAdd(nwstVecScale(uAxis, r*ca), nwstVecScale(vAxis, r*sa)))
	}
	nrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := nwstVecAdd(nwstVecScale(uAxis, ca), nwstVecScale(vAxis, sa))
		return nwstVecNorm(nwstVecAdd(nwstVecScale(rad, nRadial), nwstVecScale(dir, nAxial)))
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
			b.Pos = append(b.Pos, nwstToVec3(p00), nwstToVec3(p10), nwstToVec3(p11), nwstToVec3(p01))
			b.Nrm = append(b.Nrm, nwstToVec3(n0), nwstToVec3(n1), nwstToVec3(n1), nwstToVec3(n0))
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

func (b *nwstMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return nwstVecNorm([3]float64{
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
				b.Pos = append(b.Pos, nwstToVec3(p00), nwstToVec3(p01), nwstToVec3(p11), nwstToVec3(p10))
				b.Nrm = append(b.Nrm,
					nwstToVec3(nrm(phi0, th0)),
					nwstToVec3(nrm(phi0, th1)),
					nwstToVec3(nrm(phi1, th1)),
					nwstToVec3(nrm(phi1, th0)),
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

func (b *nwstMeshBuilder) AddDome(center [3]float64, rx, ry, rz float64, stacks, slices int) {
	if stacks < 2 || slices < 4 {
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
		return nwstVecNorm([3]float64{
			(sp * ct) / max(1e-6, rx),
			cp / max(1e-6, ry),
			(sp * st) / max(1e-6, rz),
		})
	}
	for i := range stacks {
		phi0 := 0.5 * math.Pi * float64(i) / float64(stacks)
		phi1 := 0.5 * math.Pi * float64(i+1) / float64(stacks)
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
			} else {
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos, nwstToVec3(p00), nwstToVec3(p01), nwstToVec3(p11), nwstToVec3(p10))
				b.Nrm = append(b.Nrm,
					nwstToVec3(nrm(phi0, th0)),
					nwstToVec3(nrm(phi0, th1)),
					nwstToVec3(nrm(phi1, th1)),
					nwstToVec3(nrm(phi1, th0)),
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

func (b *nwstMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := nwstVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = nwstToVec3(n)
		}
	}
}

func (b *nwstMeshBuilder) InternalAppendFrom(src *nwstMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := nwstVecAdd(offset, nwstRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := nwstVecNorm(nwstRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, nwstToVec3(pr))
		b.Nrm = append(b.Nrm, nwstToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func nwstAppendSet(dst, src *nwstBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func nwstSetBoundsY(bs *nwstBuilderSet) (float64, float64) {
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

// BuildNewsstand generates a deterministic procedural city street newsstand,
// magazine kiosk, phone booth, or metro entrance prop asset aligned flush to
// y = 0 with clean UVs, outward unit normals, tangents, and multi-material PBR
// slots.
func BuildNewsstand(opts NewsstandOptions) (*scenemodel.Built, NewsstandReport, error) {
	norm, err := nwstResolveOptions(opts)
	if err != nil {
		return nil, NewsstandReport{}, err
	}

	rng := nwstNewRNG(norm.seed)
	var bs nwstBuilderSet

	switch norm.preset {
	case NewsstandTypeCornerNewsstand:
		nwstBuildCornerNewsstand(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case NewsstandTypeMagazineRack:
		nwstBuildMagazineRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case NewsstandTypePhoneBooth:
		nwstBuildPhoneBooth(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case NewsstandTypeNewspaperBox:
		nwstBuildNewspaperBox(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case NewsstandTypeMetroKioskSign:
		nwstBuildMetroKioskSign(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case NewsstandTypeSidewalkBench:
		nwstBuildSidewalkBench(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case NewsstandTypePosterColumn:
		nwstBuildPosterColumn(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case NewsstandTypeCityStreetCorner:
		nwstBuildCityStreetCorner(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := nwstSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type nwstSlot struct {
		name         string
		builder      *nwstMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []nwstSlot{
		{
			name:      "cast_iron_panel",
			builder:   &bs.castIron,
			color:     math3d.Vec4{X: pal.castIronRGB[0], Y: pal.castIronRGB[1], Z: pal.castIronRGB[2], W: 1.0},
			roughness: pal.castIronRgh,
			metallic:  pal.castIronMet,
		},
		{
			name:      "weathered_bronze",
			builder:   &bs.bronze,
			color:     math3d.Vec4{X: pal.bronzeRGB[0], Y: pal.bronzeRGB[1], Z: pal.bronzeRGB[2], W: 1.0},
			roughness: pal.bronzeRgh,
			metallic:  pal.bronzeMet,
		},
		{
			name:        "awning_canvas_primary",
			builder:     &bs.awningA,
			color:       math3d.Vec4{X: pal.awningARGB[0], Y: pal.awningARGB[1], Z: pal.awningARGB[2], W: 1.0},
			roughness:   0.86,
			metallic:    0.00,
			doubleSided: true,
		},
		{
			name:        "awning_canvas_stripe",
			builder:     &bs.awningB,
			color:       math3d.Vec4{X: pal.awningBRGB[0], Y: pal.awningBRGB[1], Z: pal.awningBRGB[2], W: 1.0},
			roughness:   0.86,
			metallic:    0.00,
			doubleSided: true,
		},
		{
			name:         "booth_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: pal.glassAlpha},
			roughness:    0.06,
			metallic:     0.05,
			transmission: 0.72,
			ior:          1.50,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "magazine_cover_red",
			builder:   &bs.magRed,
			color:     math3d.Vec4{X: pal.magRedRGB[0], Y: pal.magRedRGB[1], Z: pal.magRedRGB[2], W: 1.0},
			roughness: 0.18,
			metallic:  0.02,
		},
		{
			name:      "magazine_cover_blue",
			builder:   &bs.magBlue,
			color:     math3d.Vec4{X: pal.magBlueRGB[0], Y: pal.magBlueRGB[1], Z: pal.magBlueRGB[2], W: 1.0},
			roughness: 0.18,
			metallic:  0.02,
		},
		{
			name:      "magazine_cover_gold",
			builder:   &bs.magGold,
			color:     math3d.Vec4{X: pal.magGoldRGB[0], Y: pal.magGoldRGB[1], Z: pal.magGoldRGB[2], W: 1.0},
			roughness: 0.18,
			metallic:  0.02,
		},
		{
			name:      "newsprint_paper",
			builder:   &bs.newsprint,
			color:     math3d.Vec4{X: pal.newsprintRGB[0], Y: pal.newsprintRGB[1], Z: pal.newsprintRGB[2], W: 1.0},
			roughness: 0.88,
			metallic:  0.00,
		},
		{
			name:      "sidewalk_concrete",
			builder:   &bs.concrete,
			color:     math3d.Vec4{X: pal.concreteRGB[0], Y: pal.concreteRGB[1], Z: pal.concreteRGB[2], W: 1.0},
			roughness: pal.concreteRgh,
			metallic:  0.02,
		},
		{
			name:      "chrome_hardware",
			builder:   &bs.chrome,
			color:     math3d.Vec4{X: pal.chromeRGB[0], Y: pal.chromeRGB[1], Z: pal.chromeRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.94,
		},
		{
			name:      "kiosk_lightbox",
			builder:   &bs.lightbox,
			color:     math3d.Vec4{X: pal.lightboxRGB[0], Y: pal.lightboxRGB[1], Z: pal.lightboxRGB[2], W: 1.0},
			roughness: 0.16,
			metallic:  0.00,
			emissive: math3d.Vec3{
				X: pal.lightboxRGB[0] * pal.lightboxGain,
				Y: pal.lightboxRGB[1] * pal.lightboxGain,
				Z: pal.lightboxRGB[2] * pal.lightboxGain,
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
			return nil, NewsstandReport{}, fmt.Errorf("scene: newsstand %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, NewsstandReport{}, fmt.Errorf("scene: newsstand %q produced no geometry", norm.preset)
	}

	nodeName := "newsstand_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, NewsstandReport{}, err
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

	report := NewsstandReport{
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
// Shared street-print prop helpers
// -----------------------------------------------------------------------------

func nwstAddNewspaperStack(bs *nwstBuilderSet, cx, y0, cz, sw, sd, sh float64, layers int, rng *nwstRNG) {
	if layers < 1 {
		layers = 1
	}
	layerH := sh / float64(layers)
	for i := range layers {
		ly := y0 + (float64(i)+0.5)*layerH
		jx := rng.RangeF(-0.008, 0.008)
		jz := rng.RangeF(-0.008, 0.008)
		yaw := rng.RangeF(-0.05, 0.05)
		bs.newsprint.AddOrientedBox([3]float64{cx + jx, ly, cz + jz}, sw, layerH*0.92, sd, 0, yaw, 0)
	}
	// Twine binding strip across the bundle.
	bs.bronze.AddBox(cx-0.012, y0, cz-sd*0.51, cx+0.012, y0+sh+0.006, cz+sd*0.51)
}

func nwstAddMagazineRow(bs *nwstBuilderSet, x0, x1, yBase, zFront, tiltX, magH float64, count int, rng *nwstRNG) {
	if count < 1 {
		return
	}
	span := x1 - x0
	slotW := span / float64(count)
	magW := slotW * 0.84
	magT := 0.018
	for i := range count {
		cx := x0 + (float64(i)+0.5)*slotW
		hVar := magH * rng.RangeF(0.92, 1.06)
		jitterY := rng.RangeF(-0.004, 0.004)
		colorIdx := i + rng.Intn(3)
		magBuilder := bs.magByIndex(colorIdx)
		// Backing pages in newsprint, glossy front cover slightly proud.
		magBuilder.AddOrientedBox([3]float64{cx, yBase + hVar*0.5 + jitterY, zFront}, magW, hVar, magT, tiltX, rng.RangeF(-0.02, 0.02), 0)
		bs.newsprint.AddOrientedBox([3]float64{cx, yBase + hVar*0.48 + jitterY, zFront - 0.012}, magW*0.96, hVar*0.96, 0.012, tiltX, 0, 0)
	}
}

func nwstAddStripedAwning(bs *nwstBuilderSet, x0, x1, yTop, yFront, zBack, zFront float64, stripes int) {
	if stripes < 2 {
		stripes = 2
	}
	totalW := x1 - x0
	stripeW := totalW / float64(stripes)
	dx := zFront - zBack
	dy := yTop - yFront
	slopeLen := math.Sqrt(dx*dx + dy*dy)
	tilt := math.Atan2(dy, dx)
	midY := 0.5 * (yTop + yFront)
	midZ := 0.5 * (zBack + zFront)
	valanceH := 0.14

	for i := range stripes {
		sx0 := x0 + float64(i)*stripeW
		sx1 := sx0 + stripeW
		cx := 0.5 * (sx0 + sx1)
		target := &bs.awningA
		if i%2 == 1 {
			target = &bs.awningB
		}
		target.AddOrientedBox([3]float64{cx, midY, midZ}, stripeW-0.002, 0.022, slopeLen, tilt, 0, 0)
		// Hanging front valance flap.
		target.AddBox(sx0+0.002, yFront-valanceH, zFront-0.014, sx1-0.002, yFront+0.01, zFront+0.014)
	}

	// Side triangular canvas cheeks & bronze framing bars.
	for _, sx := range []float64{x0, x1} {
		bs.awningA.AddTri(
			[3]float64{sx, yTop, zBack},
			[3]float64{sx, yFront, zFront},
			[3]float64{sx, yFront, zBack},
			1.0,
		)
		bs.bronze.AddCylinderBetween([3]float64{sx, yFront - 0.24, zBack}, [3]float64{sx, yFront, zFront - 0.02}, 0.014, 0.014, 8, true, true)
	}
	bs.bronze.AddCylinderBetween([3]float64{x0, yFront, zFront - 0.01}, [3]float64{x1, yFront, zFront - 0.01}, 0.016, 0.016, 8, true, true)
}

// -----------------------------------------------------------------------------
// Preset 1: corner-newsstand (Full sidewalk cast-iron kiosk with awning & sign)
// -----------------------------------------------------------------------------

func nwstBuildCornerNewsstand(bs *nwstBuilderSet, w, d, h float64, rng *nwstRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	baseH := 0.10

	// 1. Poured concrete sidewalk base slab with front beveled curb apron.
	bs.concrete.AddBox(-halfW, 0, -halfD, halfW, baseH, halfD)
	bs.concrete.AddBox(-halfW-0.06, 0, halfD-0.12, halfW+0.06, baseH*0.65, halfD+0.08)

	// 2. Main cast-iron kiosk body footprint.
	bodyW := w * 0.86
	bodyD := d * 0.66
	bHalfW := bodyW * 0.5
	bodyZ0 := -halfD + 0.10
	bodyZ1 := bodyZ0 + bodyD
	counterY := baseH + 0.92
	roofY := h - 0.44

	// Cast-iron plinth & molded bronze kickplate.
	bs.bronze.AddBox(-bHalfW-0.03, baseH, bodyZ0-0.03, bHalfW+0.03, baseH+0.08, bodyZ1+0.03)
	// Lower solid cast-iron enclosure walls.
	bs.castIron.AddBox(-bHalfW, baseH+0.08, bodyZ0, bHalfW, counterY, bodyZ1)
	// Raised decorative wainscot panels on front & sides.
	for i := range 4 {
		px0 := -bHalfW + 0.10 + float64(i)*(bodyW-0.20)/4.0 + 0.03
		px1 := -bHalfW + 0.10 + float64(i+1)*(bodyW-0.20)/4.0 - 0.03
		bs.bronze.AddBox(px0, baseH+0.18, bodyZ1, px1, counterY-0.12, bodyZ1+0.028)
		bs.castIron.AddBox(px0+0.025, baseH+0.21, bodyZ1+0.02, px1-0.025, counterY-0.15, bodyZ1+0.042)
	}
	for _, side := range []float64{-1, 1} {
		sx := side * bHalfW
		bs.bronze.AddBox(sx-0.024, baseH+0.18, bodyZ0+0.14, sx+0.024, counterY-0.12, bodyZ1-0.14)
	}

	// 3. Corner pilasters, back wall, and upper glazed service enclosure.
	postW := 0.11
	for _, sx := range []float64{-bHalfW + postW*0.5, bHalfW - postW*0.5} {
		for _, sz := range []float64{bodyZ0 + postW*0.5, bodyZ1 - postW*0.5} {
			bs.castIron.AddBox(sx-postW*0.5, baseH+0.08, sz-postW*0.5, sx+postW*0.5, roofY, sz+postW*0.5)
			bs.bronze.AddBox(sx-postW*0.62, counterY-0.04, sz-postW*0.62, sx+postW*0.62, counterY+0.04, sz+postW*0.62)
			bs.bronze.AddBox(sx-postW*0.62, roofY-0.08, sz-postW*0.62, sx+postW*0.62, roofY, sz+postW*0.62)
		}
	}
	// Back & partial side walls above counter.
	bs.castIron.AddBox(-bHalfW, counterY, bodyZ0, bHalfW, roofY, bodyZ0+0.09)
	for _, side := range []float64{-1, 1} {
		xA := side * (bHalfW - 0.08)
		xB := side * bHalfW
		bs.castIron.AddBox(xA, counterY, bodyZ0, xB, roofY, bodyZ0+bodyD*0.42)
		// Side display window with translucent glass and bronze frame.
		bs.bronze.AddBox(xA-0.01, counterY, bodyZ0+bodyD*0.42, xB+0.01, roofY, bodyZ1-postW)
		bs.glass.AddBox(side*(bHalfW-0.045), counterY+0.05, bodyZ0+bodyD*0.46, side*(bHalfW-0.025), roofY-0.06, bodyZ1-postW-0.04)
	}

	// Front glazed service window shutters (left & right glass leaves with central open pass-through).
	winH := roofY - counterY
	bs.bronze.AddBox(-bHalfW+postW, roofY-0.07, bodyZ1-0.06, bHalfW-postW, roofY, bodyZ1)
	for _, side := range []float64{-1, 1} {
		gx0 := side * (bHalfW - postW - 0.54)
		gx1 := side * (bHalfW - postW)
		bs.bronze.AddBox(gx0, counterY+0.02, bodyZ1-0.05, gx1, counterY+0.06, bodyZ1)
		bs.bronze.AddBox(gx0, counterY+0.06, bodyZ1-0.05, gx0+side*0.035, roofY-0.07, bodyZ1)
		bs.glass.AddBox(gx0, counterY+0.06, bodyZ1-0.035, gx1, roofY-0.07, bodyZ1-0.015)
	}
	// Interior warm ceiling lightbox illuminating the vendor counter.
	bs.lightbox.AddBox(-bHalfW+0.18, roofY-0.11, bodyZ0+0.18, bHalfW-0.18, roofY-0.06, bodyZ1-0.14)
	// Interior back magazine display wall visible through the window.
	bs.bronze.AddBox(-bHalfW+0.16, counterY+0.12, bodyZ0+0.10, bHalfW-0.16, counterY+0.15, bodyZ0+0.22)
	nwstAddMagazineRow(bs, -bHalfW+0.20, bHalfW-0.20, counterY+0.15, bodyZ0+0.17, -0.14, 0.28, 7, rng)

	// 4. Projecting front service counter, cash register, newspaper bundles & stepped magazine racks.
	bs.bronze.AddBox(-bHalfW-0.04, counterY-0.04, bodyZ1-0.08, bHalfW+0.04, counterY+0.04, bodyZ1+0.28)
	// Compact vintage chrome cash register on the right side of the counter.
	bs.chrome.AddBox(0.42, counterY+0.04, bodyZ1-0.02, 0.78, counterY+0.22, bodyZ1+0.20)
	bs.bronze.AddBox(0.44, counterY+0.22, bodyZ1-0.01, 0.76, counterY+0.34, bodyZ1+0.14)
	bs.lightbox.AddBox(0.48, counterY+0.25, bodyZ1+0.13, 0.72, counterY+0.31, bodyZ1+0.16)

	// Stacked bundles of folded newspapers on the counter and lower curb apron.
	nwstAddNewspaperStack(bs, -0.76, counterY+0.04, bodyZ1+0.10, 0.32, 0.24, 0.14, 5, rng)
	nwstAddNewspaperStack(bs, -0.34, counterY+0.04, bodyZ1+0.11, 0.30, 0.23, 0.11, 4, rng)

	// Front terraced magazine rack mounted below the counter.
	for tier := range 2 {
		ty := baseH + 0.22 + float64(tier)*0.32
		tz := bodyZ1 + 0.24 - float64(tier)*0.07
		bs.bronze.AddBox(-bHalfW+0.12, ty-0.02, tz-0.09, bHalfW-0.12, ty, tz+0.05)
		bs.chrome.AddCylinderBetween([3]float64{-bHalfW + 0.14, ty + 0.08, tz + 0.05}, [3]float64{bHalfW - 0.14, ty + 0.08, tz + 0.05}, 0.008, 0.008, 6, true, true)
		nwstAddMagazineRow(bs, -bHalfW+0.16, bHalfW-0.16, ty, tz, -0.22, 0.25, 8, rng)
	}

	// 5. Striped canvas awning projecting over the front counter.
	nwstAddStripedAwning(bs, -bHalfW-0.06, bHalfW+0.06, roofY-0.02, roofY-0.36, bodyZ1, halfD-0.04, 10)

	// 6. Molded roof cornice, hipped cast-iron cap, and illuminated crown lightbox sign.
	bs.castIron.AddBox(-bHalfW-0.08, roofY, bodyZ0-0.08, bHalfW+0.08, roofY+0.14, bodyZ1+0.08)
	bs.bronze.AddBox(-bHalfW-0.12, roofY+0.12, bodyZ0-0.12, bHalfW+0.12, roofY+0.18, bodyZ1+0.12)
	// Crown illuminated "NEWS" header lightbox.
	signY0 := roofY + 0.18
	signY1 := h - 0.02
	if signY1-signY0 < 0.18 {
		signY1 = signY0 + 0.22
	}
	bs.bronze.AddBox(-bHalfW+0.14, signY0, bodyZ1-0.22, bHalfW-0.14, signY1, bodyZ1+0.02)
	bs.lightbox.AddBox(-bHalfW+0.20, signY0+0.03, bodyZ1+0.01, bHalfW-0.20, signY1-0.03, bodyZ1+0.04)
	bs.lightbox.AddBox(-bHalfW+0.20, signY0+0.03, bodyZ1-0.24, bHalfW-0.20, signY1-0.03, bodyZ1-0.21)
	// Decorative bronze finials flanking the sign.
	for _, fx := range []float64{-bHalfW + 0.06, bHalfW - 0.06} {
		bs.bronze.AddCylinder(fx, signY0, bodyZ1-0.08, 0.032, 0.016, 0.18, 8, true, true)
		bs.bronze.AddSphere([3]float64{fx, signY0 + 0.20, bodyZ1 - 0.08}, 0.030, 0.030, 0.030, 6, 8)
	}
	_ = winH
}

// -----------------------------------------------------------------------------
// Preset 2: magazine-rack (Stepped multi-tier sidewalk magazine & press stand)
// -----------------------------------------------------------------------------

func nwstBuildMagazineRack(bs *nwstBuilderSet, w, d, h float64, rng *nwstRNG) {
	halfW := w * 0.5
	halfD := d * 0.5

	// 1. Cast-iron flared foot runners and cross-braced base frame.
	for _, sx := range []float64{-halfW + 0.05, halfW - 0.05} {
		bs.castIron.AddBox(sx-0.032, 0, -halfD, sx+0.032, 0.055, halfD)
		// Rear vertical upright & angled front stepped side cheek.
		bs.castIron.AddBox(sx-0.024, 0.055, -halfD+0.03, sx+0.024, h-0.20, -halfD+0.10)
		bs.bronze.AddCylinderBetween(
			[3]float64{sx, 0.055, halfD - 0.04},
			[3]float64{sx, h - 0.24, -halfD + 0.08},
			0.020, 0.020, 8, true, true,
		)
	}
	// Back panel & lower newspaper storage bin.
	bs.castIron.AddBox(-halfW+0.05, 0.12, -halfD+0.04, halfW-0.05, h-0.22, -halfD+0.08)
	bs.castIron.AddBox(-halfW+0.05, 0.10, -halfD+0.08, halfW-0.05, 0.15, halfD-0.04)
	bs.bronze.AddBox(-halfW+0.05, 0.15, halfD-0.07, halfW-0.05, 0.26, halfD-0.04)

	// Bottom bin stacked broadsheet newspapers.
	nwstAddNewspaperStack(bs, -halfW*0.44, 0.15, 0.04, 0.36, 0.28, 0.16, 6, rng)
	nwstAddNewspaperStack(bs, 0.02, 0.15, 0.04, 0.34, 0.28, 0.14, 5, rng)
	nwstAddNewspaperStack(bs, halfW*0.46, 0.15, 0.04, 0.34, 0.28, 0.18, 6, rng)

	// 2. Four terraced angled magazine shelves with chrome wire retainers.
	tiers := 4
	yStart := 0.42
	yEnd := h - 0.34
	for t := range tiers {
		frac := float64(t) / float64(tiers-1)
		ty := yStart + frac*(yEnd-yStart)
		tz := (halfD - 0.10) - frac*(d-0.26)
		// Shelf ledge and backing plate.
		bs.castIron.AddBox(-halfW+0.05, ty-0.018, tz-0.07, halfW-0.05, ty, tz+0.06)
		bs.bronze.AddBox(-halfW+0.05, ty, tz+0.05, halfW-0.05, ty+0.032, tz+0.068)
		// Chrome front retaining rod & vertical divider wires.
		bs.chrome.AddCylinderBetween(
			[3]float64{-halfW + 0.06, ty + 0.095, tz + 0.062},
			[3]float64{halfW - 0.06, ty + 0.095, tz + 0.062},
			0.006, 0.006, 6, true, true,
		)
		for dIdx := 1; dIdx < 5; dIdx++ {
			dx := -halfW + 0.06 + float64(dIdx)*(w-0.12)/5.0
			bs.chrome.AddCylinderBetween(
				[3]float64{dx, ty, tz + 0.06},
				[3]float64{dx, ty + 0.10, tz + 0.06},
				0.005, 0.005, 6, true, true,
			)
		}
		nwstAddMagazineRow(bs, -halfW+0.08, halfW-0.08, ty, tz+0.01, -0.24, 0.25, 5, rng)
	}

	// 3. Top decorative bronze header marquee plaque.
	bs.bronze.AddBox(-halfW+0.03, h-0.22, -halfD+0.02, halfW-0.03, h, -halfD+0.11)
	bs.castIron.AddBox(-halfW+0.07, h-0.19, -halfD+0.09, halfW-0.07, h-0.03, -halfD+0.125)
	bs.chrome.AddBox(-halfW+0.14, h-0.14, -halfD+0.12, halfW-0.14, h-0.08, -halfD+0.135)
}

// -----------------------------------------------------------------------------
// Preset 3: phone-booth (Classic cast-iron & glass street telephone kiosk)
// -----------------------------------------------------------------------------

func nwstBuildPhoneBooth(bs *nwstBuilderSet, w, d, h float64, rng *nwstRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	padH := 0.08

	// 1. Concrete sidewalk mounting pad.
	bs.concrete.AddBox(-halfW, 0, -halfD, halfW, padH, halfD)

	bw := w * 0.88
	bd := d * 0.88
	bhw := bw * 0.5
	bhd := bd * 0.5
	corniceY := h - 0.34
	transomY := corniceY - 0.22
	kickY := padH + 0.56
	post := 0.075

	// 2. Corner cast-iron piers & base plinth.
	bs.bronze.AddBox(-bhw-0.02, padH, -bhd-0.02, bhw+0.02, padH+0.07, bhd+0.02)
	for _, sx := range []float64{-bhw + post*0.5, bhw - post*0.5} {
		for _, sz := range []float64{-bhd + post*0.5, bhd - post*0.5} {
			bs.castIron.AddBox(sx-post*0.5, padH+0.07, sz-post*0.5, sx+post*0.5, corniceY, sz+post*0.5)
		}
	}

	// Lower kick panels on all 4 sides.
	bs.castIron.AddBox(-bhw+post, padH+0.07, -bhd, bhw-post, kickY, -bhd+0.055)
	bs.castIron.AddBox(-bhw+post, padH+0.07, bhd-0.055, bhw-post, kickY, bhd)
	bs.castIron.AddBox(-bhw, padH+0.07, -bhd+post, -bhw+0.055, kickY, bhd-post)
	bs.castIron.AddBox(bhw-0.055, padH+0.07, -bhd+post, bhw, kickY, bhd-post)

	// 3. Multi-pane glazed walls (left, right, back, and front hinged door).
	winY0 := kickY
	winY1 := transomY
	// Horizontal glazing bars (3 rows of panes) & vertical center mullion.
	for _, frac := range []float64{0.33, 0.66} {
		my := winY0 + frac*(winY1-winY0)
		bs.bronze.AddBox(-bhw+post, my-0.012, -bhd+0.01, bhw-post, my+0.012, -bhd+0.04)
		bs.bronze.AddBox(-bhw+post, my-0.012, bhd-0.04, bhw-post, my+0.012, bhd-0.01)
		bs.bronze.AddBox(-bhw+0.01, my-0.012, -bhd+post, -bhw+0.04, my+0.012, bhd-post)
		bs.bronze.AddBox(bhw-0.04, my-0.012, -bhd+post, bhw-0.01, my+0.012, bhd-post)
	}
	// Vertical mullions.
	bs.bronze.AddBox(-0.014, winY0, -bhd+0.01, 0.014, winY1, -bhd+0.04)
	bs.bronze.AddBox(-0.014, winY0, bhd-0.04, 0.014, winY1, bhd-0.01)
	bs.bronze.AddBox(-bhw+0.01, winY0, -0.014, -bhw+0.04, winY1, 0.014)
	bs.bronze.AddBox(bhw-0.04, winY0, -0.014, bhw-0.01, winY1, 0.014)

	// Translucent glass panes on all 4 sides.
	bs.glass.AddBox(-bhw+post, winY0, -bhd+0.02, bhw-post, winY1, -bhd+0.032)
	bs.glass.AddBox(-bhw+post, winY0, bhd-0.032, bhw-post, winY1, bhd-0.02)
	bs.glass.AddBox(-bhw+0.02, winY0, -bhd+post, -bhw+0.032, winY1, bhd-post)
	bs.glass.AddBox(bhw-0.032, winY0, -bhd+post, bhw-0.02, winY1, bhd-post)

	// Chrome front door pull handle.
	bs.chrome.AddCylinderBetween([3]float64{bhw - post - 0.06, kickY + 0.36, bhd + 0.035}, [3]float64{bhw - post - 0.06, kickY + 0.62, bhd + 0.035}, 0.012, 0.012, 8, true, true)
	bs.chrome.AddBox(bhw-post-0.075, kickY+0.36, bhd-0.01, bhw-post-0.045, kickY+0.39, bhd+0.038)
	bs.chrome.AddBox(bhw-post-0.075, kickY+0.59, bhd-0.01, bhw-post-0.045, kickY+0.62, bhd+0.038)

	// 4. Illuminated "TELEPHONE" transom band on all 4 sides.
	bs.bronze.AddBox(-bhw, transomY, -bhd, bhw, transomY+0.035, bhd)
	bs.lightbox.AddBox(-bhw+post, transomY+0.035, bhd-0.04, bhw-post, corniceY-0.02, bhd-0.005)
	bs.lightbox.AddBox(-bhw+post, transomY+0.035, -bhd+0.005, bhw-post, corniceY-0.02, -bhd+0.04)
	bs.lightbox.AddBox(-bhw+0.005, transomY+0.035, -bhd+post, -bhw+0.04, corniceY-0.02, bhd-post)
	bs.lightbox.AddBox(bhw-0.04, transomY+0.035, -bhd+post, bhw-0.005, corniceY-0.02, bhd-post)

	// 5. Molded cornice and vaulted cast-iron dome roof with bronze crown finial.
	bs.castIron.AddBox(-bhw-0.05, corniceY, -bhd-0.05, bhw+0.05, corniceY+0.08, bhd+0.05)
	bs.bronze.AddBox(-bhw-0.07, corniceY+0.06, -bhd-0.07, bhw+0.07, corniceY+0.11, bhd+0.07)
	bs.castIron.AddDome([3]float64{0, corniceY + 0.10, 0}, bhw*0.98, 0.19, bhd*0.98, 6, 16)
	bs.bronze.AddSphere([3]float64{0, corniceY + 0.30, 0}, 0.042, 0.042, 0.042, 6, 10)
	// Interior warm dome ceiling lamp.
	bs.lightbox.AddSphere([3]float64{0, corniceY - 0.06, 0}, 0.085, 0.055, 0.085, 6, 10)

	// 6. Interior shelf, phone book, and wall-mounted chrome payphone with handset & cord.
	shelfY := padH + 0.96
	backZ := -bhd + 0.06
	bs.bronze.AddBox(-bhw+0.08, shelfY-0.03, backZ, bhw-0.08, shelfY, backZ+0.26)
	// Thick yellow/gold telephone directory resting on the shelf.
	bs.magGold.AddOrientedBox([3]float64{0.14, shelfY + 0.028, backZ + 0.13}, 0.22, 0.050, 0.18, 0, rng.RangeF(-0.08, 0.08), 0)
	bs.newsprint.AddOrientedBox([3]float64{0.14, shelfY + 0.026, backZ + 0.13}, 0.21, 0.044, 0.17, 0, 0, 0)

	// Payphone unit mounted above the shelf on the back wall.
	phY0 := shelfY + 0.14
	phY1 := phY0 + 0.48
	bs.castIron.AddBox(-0.14, phY0, backZ, 0.14, phY1, backZ+0.13)
	bs.chrome.AddBox(-0.11, phY0+0.24, backZ+0.125, 0.11, phY1-0.04, backZ+0.145)
	// Coin return cup & push-button dial pad.
	bs.bronze.AddBox(-0.08, phY0+0.05, backZ+0.12, 0.02, phY0+0.16, backZ+0.15)
	for r := range 4 {
		for c := range 3 {
			bx := -0.05 + float64(c)*0.045
			by := phY0 + 0.28 + float64(r)*0.036
			bs.bronze.AddBox(bx-0.012, by-0.010, backZ+0.142, bx+0.012, by+0.010, backZ+0.156)
		}
	}
	// Cradled chrome handset on the left side of the payphone.
	bs.chrome.AddCylinderBetween([3]float64{-0.17, phY0 + 0.16, backZ + 0.09}, [3]float64{-0.17, phY0 + 0.42, backZ + 0.09}, 0.018, 0.018, 8, true, true)
	bs.chrome.AddSphere([3]float64{-0.17, phY0 + 0.15, backZ + 0.11}, 0.032, 0.032, 0.026, 6, 8)
	bs.chrome.AddSphere([3]float64{-0.17, phY0 + 0.43, backZ + 0.11}, 0.032, 0.032, 0.026, 6, 8)
	// Armored chrome handset cord hanging in a catenary loop.
	cordPts := [][3]float64{
		{-0.17, phY0 + 0.15, backZ + 0.09},
		{-0.16, phY0 + 0.02, backZ + 0.11},
		{-0.09, phY0 - 0.05, backZ + 0.12},
		{-0.03, phY0 + 0.02, backZ + 0.11},
	}
	for i := 0; i < len(cordPts)-1; i++ {
		bs.chrome.AddCylinderBetween(cordPts[i], cordPts[i+1], 0.007, 0.007, 6, true, true)
	}
}

// -----------------------------------------------------------------------------
// Preset 4: newspaper-box (Row of 3 coin-operated street newspaper dispensers)
// -----------------------------------------------------------------------------

func nwstBuildNewspaperBox(bs *nwstBuilderSet, w, d, h float64, rng *nwstRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	padH := 0.06

	// 1. Concrete sidewalk anchor strip.
	bs.concrete.AddBox(-halfW, 0, -halfD, halfW, padH, halfD)

	// 2. Three coin-operated newspaper boxes side-by-side.
	count := 3
	gap := 0.05
	boxW := (w - 0.12 - float64(count-1)*gap) / float64(count)
	boxD := d * 0.80

	for i := range count {
		cx := -halfW + 0.06 + boxW*0.5 + float64(i)*(boxW+gap)
		hVar := h * rng.RangeF(0.95, 1.02)
		pedH := 0.34
		cabY0 := padH + pedH
		cabY1 := hVar - 0.14

		// Pedestal post & bolted concrete flange.
		bs.bronze.AddBox(cx-boxW*0.36, padH, -boxD*0.36, cx+boxW*0.36, padH+0.04, boxD*0.36)
		bs.bronze.AddBox(cx-0.06, padH+0.04, -0.06, cx+0.06, cabY0, 0.06)

		// Main enameled steel dispenser cabinet (varied accent colors across the row).
		bodyBuilder := &bs.castIron
		if i == 1 {
			bodyBuilder = &bs.magRed
		} else if i == 2 {
			bodyBuilder = &bs.magBlue
		}
		bodyBuilder.AddBox(cx-boxW*0.5, cabY0, -boxD*0.5, cx+boxW*0.5, cabY1, boxD*0.5)
		// Slightly pitched top rain hood.
		bodyBuilder.AddBox(cx-boxW*0.52, cabY1, -boxD*0.52, cx+boxW*0.52, hVar, boxD*0.52)

		// Front window bezel, translucent glass pane, and visible folded newspaper stack inside.
		winW := boxW * 0.74
		winY0 := cabY0 + 0.16
		winY1 := cabY1 - 0.06
		bs.bronze.AddBox(cx-winW*0.5-0.02, winY0-0.02, boxD*0.48, cx+winW*0.5+0.02, winY1+0.02, boxD*0.52)
		bs.newsprint.AddBox(cx-winW*0.44, winY0+0.01, boxD*0.44, cx+winW*0.44, winY1-0.02, boxD*0.49)
		bs.glass.AddBox(cx-winW*0.48, winY0, boxD*0.50, cx+winW*0.48, winY1, boxD*0.525)

		// Chrome pull-bar handle below the window & coin mechanism on top hood.
		bs.chrome.AddCylinderBetween(
			[3]float64{cx - winW*0.36, winY0 - 0.06, boxD*0.5 + 0.038},
			[3]float64{cx + winW*0.36, winY0 - 0.06, boxD*0.5 + 0.038},
			0.010, 0.010, 8, true, true,
		)
		bs.chrome.AddBox(cx-winW*0.36, winY0-0.072, boxD*0.49, cx-winW*0.32, winY0-0.048, boxD*0.5+0.04)
		bs.chrome.AddBox(cx+winW*0.32, winY0-0.072, boxD*0.49, cx+winW*0.36, winY0-0.048, boxD*0.5+0.04)

		// Coin box housing on the upper right of the hood.
		bs.chrome.AddBox(cx+boxW*0.14, cabY1+0.02, boxD*0.48, cx+boxW*0.42, hVar-0.02, boxD*0.56)
		bs.bronze.AddBox(cx-boxW*0.42, cabY1+0.02, boxD*0.50, cx+boxW*0.08, hVar-0.02, boxD*0.53)
	}
}

// -----------------------------------------------------------------------------
// Preset 5: metro-kiosk-sign (Subway entrance arch, globes & transit map case)
// -----------------------------------------------------------------------------

func nwstBuildMetroKioskSign(bs *nwstBuilderSet, w, d, h float64, rng *nwstRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	curbH := 0.12

	// 1. Concrete sidewalk entry curb plinth.
	bs.concrete.AddBox(-halfW, 0, -halfD, halfW, curbH, halfD)

	colX := halfW - 0.24
	beamY0 := h - 0.66
	beamY1 := h - 0.26

	// 2. Twin fluted cast-iron entrance columns with bronze plinths and capitals.
	for _, sx := range []float64{-colX, colX} {
		bs.bronze.AddBox(sx-0.14, curbH, -0.14, sx+0.14, curbH+0.16, 0.14)
		bs.castIron.AddCylinder(sx, curbH+0.16, 0, 0.085, 0.072, beamY0-(curbH+0.16), 12, true, true)
		// Decorative bronze collar rings.
		bs.bronze.AddCylinder(sx, curbH+0.55, 0, 0.095, 0.095, 0.05, 12, true, true)
		bs.bronze.AddCylinder(sx, beamY0-0.10, 0, 0.11, 0.09, 0.10, 12, true, true)

		// Ornate bronze gooseneck lamp arm & glowing spherical metro globe lamp.
		armX := sx + math.Copysign(0.18, sx)
		bs.bronze.AddCylinderBetween([3]float64{sx, beamY1 - 0.06, 0}, [3]float64{armX, h - 0.18, 0}, 0.018, 0.016, 8, true, true)
		bs.bronze.AddCylinder(armX, h-0.22, 0, 0.045, 0.060, 0.06, 10, true, true)
		bs.lightbox.AddSphere([3]float64{armX, h - 0.08, 0}, 0.11, 0.11, 0.11, 8, 12)
	}

	// 3. Overhead bronze-framed illuminated "METRO" transom lightbox beam.
	bs.bronze.AddBox(-colX-0.12, beamY0, -0.14, colX+0.12, beamY1, 0.14)
	bs.castIron.AddBox(-colX-0.16, beamY1, -0.17, colX+0.16, beamY1+0.08, 0.17)
	// Front & back glowing sign panels.
	bs.lightbox.AddBox(-colX+0.06, beamY0+0.05, 0.13, colX-0.06, beamY1-0.05, 0.16)
	bs.lightbox.AddBox(-colX+0.06, beamY0+0.05, -0.16, colX-0.06, beamY1-0.05, -0.13)
	// Subtle dark bronze emblem bars framing the sign center.
	bs.bronze.AddBox(-0.22, beamY0+0.09, 0.155, 0.22, beamY0+0.12, 0.172)
	bs.bronze.AddBox(-0.22, beamY1-0.12, 0.155, 0.22, beamY1-0.09, 0.172)

	// 4. Side guardrail balustrades and glazed transit route-map display case.
	railY := curbH + 0.96
	for _, side := range []float64{-1, 1} {
		sx := side * colX
		bs.chrome.AddCylinderBetween([3]float64{sx, railY, -halfD + 0.08}, [3]float64{sx, railY, halfD - 0.08}, 0.020, 0.020, 8, true, true)
		bs.castIron.AddCylinder(sx, curbH, halfD-0.10, 0.028, 0.024, railY-curbH, 8, true, true)
		bs.castIron.AddCylinder(sx, curbH, -halfD+0.10, 0.028, 0.024, railY-curbH, 8, true, true)
	}

	// Glazed transit map & schedule kiosk case mounted beside the left column.
	mapX0 := -colX + 0.14
	mapX1 := -colX + 0.86
	mapY0 := curbH + 0.88
	mapY1 := curbH + 1.82
	bs.bronze.AddBox(mapX0, mapY0, -0.07, mapX1, mapY1, 0.07)
	bs.newsprint.AddBox(mapX0+0.04, mapY0+0.04, 0.04, mapX1-0.04, mapY1-0.04, 0.065)
	// Color-coded subway route strips on the map board.
	bs.magRed.AddBox(mapX0+0.08, mapY0+0.26, 0.064, mapX1-0.10, mapY0+0.30, 0.070)
	bs.magBlue.AddBox(mapX0+0.12, mapY0+0.46, 0.064, mapX1-0.08, mapY0+0.50, 0.070)
	bs.magGold.AddBox(mapX0+0.22, mapY0+0.12, 0.064, mapX0+0.26, mapY1-0.14, 0.070)
	bs.glass.AddBox(mapX0+0.03, mapY0+0.03, 0.070, mapX1-0.03, mapY1-0.03, 0.084)
	_ = rng
}

// -----------------------------------------------------------------------------
// Preset 6: sidewalk-bench (Cast-iron & slatted public city sidewalk bench)
// -----------------------------------------------------------------------------

func nwstBuildSidewalkBench(bs *nwstBuilderSet, w, d, h float64, rng *nwstRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	seatY := h * 0.50

	// 1. Concrete paver pads under the cast-iron feet.
	for _, fx := range []float64{-halfW + 0.18, 0, halfW - 0.18} {
		bs.concrete.AddBox(fx-0.10, 0, -halfD, fx+0.10, 0.035, halfD)
	}

	// 2. Three contoured cast-iron leg frames with scrolled armrests on the ends.
	frameXs := []float64{-halfW + 0.18, 0, halfW - 0.18}
	for i, fx := range frameXs {
		// Front & rear legs.
		bs.castIron.AddBox(fx-0.026, 0.035, halfD-0.11, fx+0.026, seatY, halfD-0.05)
		bs.castIron.AddBox(fx-0.026, 0.035, -halfD+0.06, fx+0.026, seatY, -halfD+0.12)
		// Seat support rail & arched lower stretcher.
		bs.castIron.AddBox(fx-0.024, seatY-0.04, -halfD+0.06, fx+0.024, seatY+0.01, halfD-0.04)
		bs.castIron.AddBox(fx-0.018, 0.18, -halfD+0.10, fx+0.018, 0.22, halfD-0.09)
		// Reclined backrest upright.
		bs.castIron.AddOrientedBox([3]float64{fx, seatY + (h-seatY)*0.5, -halfD + 0.06}, 0.046, h-seatY, 0.042, -0.18, 0, 0)
		// Scrolled armrests on outer frames.
		if i == 0 || i == len(frameXs)-1 {
			armY := seatY + 0.21
			bs.castIron.AddBox(fx-0.028, armY-0.022, -halfD+0.06, fx+0.028, armY+0.022, halfD-0.07)
			bs.castIron.AddBox(fx-0.022, seatY, halfD-0.11, fx+0.022, armY, halfD-0.07)
			bs.bronze.AddSphere([3]float64{fx, armY, halfD - 0.06}, 0.028, 0.028, 0.028, 6, 8)
		}
	}
	// Longitudinal tie rod beneath the seat.
	bs.castIron.AddCylinderBetween([3]float64{-halfW + 0.18, 0.20, 0}, [3]float64{halfW - 0.18, 0.20, 0}, 0.016, 0.016, 8, true, true)

	// 3. Contoured bronze-finished bench seat & backrest slats with chrome carriage bolts.
	seatSlats := 5
	for s := range seatSlats {
		frac := float64(s) / float64(seatSlats-1)
		sz := (-halfD + 0.12) + frac*(d-0.18)
		sy := seatY + 0.02 + math.Sin(frac*math.Pi)*0.014
		bs.bronze.AddBox(-halfW+0.04, sy-0.016, sz-0.036, halfW-0.04, sy+0.016, sz+0.036)
		for _, fx := range frameXs {
			bs.chrome.AddSphere([3]float64{fx, sy + 0.018, sz}, 0.009, 0.006, 0.009, 4, 6)
		}
	}
	backSlats := 4
	for s := range backSlats {
		frac := float64(s) / float64(backSlats-1)
		by := seatY + 0.12 + frac*(h-seatY-0.16)
		bz := -halfD + 0.09 - frac*0.07
		bs.bronze.AddOrientedBox([3]float64{0, by, bz}, w-0.08, 0.064, 0.026, -0.18, 0, 0)
		for _, fx := range frameXs {
			bs.chrome.AddSphere([3]float64{fx, by, bz + 0.016}, 0.009, 0.009, 0.006, 4, 6)
		}
	}

	// 4. Storytelling street prop: folded newspaper & glossy magazine resting on the seat.
	nwstAddNewspaperStack(bs, halfW*0.42, seatY+0.034, 0.04, 0.30, 0.22, 0.032, 2, rng)
	bs.magRed.AddOrientedBox([3]float64{halfW*0.42 - 0.26, seatY + 0.044, 0.06}, 0.21, 0.014, 0.27, 0, rng.RangeF(-0.24, 0.24), 0)
}

// -----------------------------------------------------------------------------
// Preset 7: poster-column (Parisian Morris-style cylindrical advertising column)
// -----------------------------------------------------------------------------

func nwstBuildPosterColumn(bs *nwstBuilderSet, w, d, h float64, rng *nwstRNG) {
	rad := 0.5 * min(w, d)
	plinthH := 0.14
	baseH := 0.44
	drumY0 := plinthH + baseH
	eavesY := h - 0.86
	domeY := eavesY + 0.22

	// 1. Circular concrete sidewalk plinth & fluted cast-iron base pedestal.
	bs.concrete.AddCylinder(0, 0, 0, rad, rad*0.96, plinthH, 16, true, true)
	bs.castIron.AddCylinder(0, plinthH, 0, rad*0.86, rad*0.76, baseH, 16, true, true)
	bs.bronze.AddCylinder(0, drumY0-0.05, 0, rad*0.82, rad*0.82, 0.06, 16, true, true)

	// 2. Cylindrical poster drum with 6 framed glazed poster bays.
	drumR := rad * 0.72
	drumH := eavesY - drumY0
	bs.castIron.AddCylinder(0, drumY0, 0, drumR, drumR, drumH, 18, true, true)

	bays := 6
	for i := range bays {
		ang := 2.0 * math.Pi * float64(i) / float64(bays)
		nextAng := 2.0 * math.Pi * float64(i+1) / float64(bays)
		midAng := 0.5 * (ang + nextAng)

		// Vertical bronze pilaster rib between poster bays.
		px := (drumR + 0.025) * math.Cos(ang)
		pz := (drumR + 0.025) * math.Sin(ang)
		bs.bronze.AddCylinder(px, drumY0, pz, 0.024, 0.022, drumH, 8, true, true)

		// Poster panel & translucent glass cover facing radially outward.
		panelR := drumR + 0.018
		cx := panelR * math.Cos(midAng)
		cz := panelR * math.Sin(midAng)
		yaw := math.Atan2(cx, cz)
		panelW := 2.0 * drumR * math.Sin(math.Pi/float64(bays)) * 0.78
		panelH := drumH * 0.82
		panelMidY := drumY0 + drumH*0.50

		posterBuilder := bs.magByIndex(i + rng.Intn(2))
		posterBuilder.AddOrientedBox([3]float64{cx, panelMidY, cz}, panelW, panelH, 0.016, 0, yaw, 0)
		// Poster headline paper band.
		bs.newsprint.AddOrientedBox([3]float64{cx * 1.015, panelMidY + panelH*0.26, cz * 1.015}, panelW*0.82, panelH*0.16, 0.012, 0, yaw, 0)
		// Translucent glass protection cover.
		bs.glass.AddOrientedBox([3]float64{cx * 1.03, panelMidY, cz * 1.03}, panelW*0.96, panelH*0.96, 0.008, 0, yaw, 0)
	}

	// 3. Illuminated upper frieze ring, projecting canopy eaves, and ribbed cupola dome.
	bs.bronze.AddCylinder(0, eavesY-0.04, 0, drumR*1.08, drumR*1.08, 0.06, 16, true, true)
	bs.lightbox.AddCylinder(0, eavesY+0.02, 0, drumR*1.02, drumR*1.02, 0.16, 16, false, false)
	// Projecting hexagonal/circular canopy overhang.
	bs.castIron.AddCylinder(0, domeY-0.04, 0, rad*1.02, rad*0.84, 0.12, 16, true, true)
	bs.bronze.AddCylinder(0, domeY-0.08, 0, rad*1.04, rad*1.02, 0.04, 16, true, true)

	// Domed cupola with bronze meridian ribs & spire finial.
	domeH := max(0.32, h-domeY-0.28)
	bs.castIron.AddDome([3]float64{0, domeY + 0.06, 0}, rad*0.82, domeH, rad*0.82, 7, 16)
	for i := range 8 {
		ang := 2.0 * math.Pi * float64(i) / 8.0
		bs.bronze.AddCylinderBetween(
			[3]float64{rad * 0.82 * math.Cos(ang), domeY + 0.06, rad * 0.82 * math.Sin(ang)},
			[3]float64{0, domeY + 0.06 + domeH, 0},
			0.014, 0.010, 6, true, true,
		)
	}
	spireBase := domeY + 0.06 + domeH
	bs.bronze.AddCylinder(0, spireBase, 0, 0.042, 0.012, max(0.18, h-spireBase), 10, true, true)
	bs.bronze.AddSphere([3]float64{0, spireBase + 0.06, 0}, 0.055, 0.055, 0.055, 6, 10)
}

// -----------------------------------------------------------------------------
// Preset 8: city-street-corner (Assembled urban sidewalk diorama combining props)
// -----------------------------------------------------------------------------

func nwstBuildCityStreetCorner(bs *nwstBuilderSet, w, d, h float64, rng *nwstRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	curbH := 0.16

	// 1. Poured concrete corner sidewalk deck & lowered asphalt/street apron.
	bs.concrete.AddBox(-halfW, 0, -halfD, halfW-0.55, curbH, halfD-0.55)
	// Chamfered curb apron strips along the street edges (+X and +Z).
	bs.bronze.AddBox(-halfW, 0, halfD-0.55, halfW, 0.05, halfD)
	bs.bronze.AddBox(halfW-0.55, 0, -halfD, halfW, 0.05, halfD-0.55)
	// Decorative concrete paving joint curbs.
	bs.concrete.AddBox(-halfW, curbH-0.02, halfD-0.64, halfW-0.55, curbH+0.01, halfD-0.55)
	bs.concrete.AddBox(halfW-0.64, curbH-0.02, -halfD, halfW-0.55, curbH+0.01, halfD-0.55)

	// 2. Hero corner newsstand at back-left.
	var stand nwstBuilderSet
	nwstBuildCornerNewsstand(&stand, 2.80, 1.85, 2.85, rng)
	nwstAppendSet(bs, &stand, [3]float64{-halfW + 1.65, curbH, -halfD + 1.15}, 0, 0.08, 0, 1.0)

	// 3. Magazine rack angled beside the newsstand front-right.
	var rack nwstBuilderSet
	nwstBuildMagazineRack(&rack, 1.45, 0.62, 1.62, rng)
	nwstAppendSet(bs, &rack, [3]float64{-halfW + 3.45, curbH, -halfD + 1.85}, 0, -0.32, 0, 0.94)

	// 4. Metro kiosk entrance sign anchoring the back-right sidewalk.
	var metro nwstBuilderSet
	nwstBuildMetroKioskSign(&metro, 2.40, 0.72, 3.15, rng)
	nwstAppendSet(bs, &metro, [3]float64{halfW - 2.05, curbH, -halfD + 0.95}, 0, -0.10, 0, 1.0)

	// 5. Classic street phone booth on the right sidewalk.
	var booth nwstBuilderSet
	nwstBuildPhoneBooth(&booth, 1.04, 1.04, 2.52, rng)
	nwstAppendSet(bs, &booth, [3]float64{halfW - 1.35, curbH, 0.65}, 0, -math.Pi*0.5, 0, 1.0)

	// 6. Morris poster column anchoring the front-left corner.
	var column nwstBuilderSet
	nwstBuildPosterColumn(&column, 1.18, 1.18, 3.35, rng)
	nwstAppendSet(bs, &column, [3]float64{-halfW + 0.92, curbH, halfD - 1.35}, 0, 0.35, 0, 1.0)

	// 7. Row of coin-operated newspaper boxes along the front-center curb.
	var boxes nwstBuilderSet
	nwstBuildNewspaperBox(&boxes, 1.40, 0.52, 1.24, rng)
	nwstAppendSet(bs, &boxes, [3]float64{-0.55, curbH, halfD - 1.12}, 0, 0, 0, 1.0)

	// 8. Public cast-iron sidewalk bench on the front-right sidewalk.
	var bench nwstBuilderSet
	nwstBuildSidewalkBench(&bench, 1.88, 0.68, 0.88, rng)
	nwstAppendSet(bs, &bench, [3]float64{1.45, curbH, halfD - 1.22}, 0, math.Pi, 0, 1.0)

	// 9. Cast-iron corner bollards along the curb edge.
	for _, bp := range [][2]float64{
		{halfW - 0.78, halfD - 0.78},
		{halfW - 0.78, halfD - 2.10},
		{halfW - 2.15, halfD - 0.78},
	} {
		bs.castIron.AddCylinder(bp[0], curbH, bp[1], 0.068, 0.056, 0.82, 10, true, true)
		bs.bronze.AddSphere([3]float64{bp[0], curbH + 0.84, bp[1]}, 0.062, 0.058, 0.062, 6, 10)
	}
	_ = h
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with urban street-corner lighting
// -----------------------------------------------------------------------------

// BuildNewsstandSceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated newsstand prop GLB asset under style-matched city street lighting.
func BuildNewsstandSceneDoc(glbRelPath string, report NewsstandReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.8, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.8, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.8, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(1.8, radius*2.45)

	az := 0.52
	el := 0.22
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.90, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := nwstLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := nwstResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = nwstResolveStyle(DefaultNewsstandStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(180.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.05)
	fogMaxOp := float32(0.30)

	modelID := "newsstand_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    nwstRoundF32(camX),
			Y:    nwstRoundF32(camY),
			PosZ: nwstRoundF32(camZ),
			RotX: nwstRoundF32(camPitch),
			RotY: nwstRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "street_sun_key",
			Name: "Street Sun Key Light",
			X:    nwstRoundF32(cx - dist*0.58),
			Y:    nwstRoundF32(cy + dist*1.05),
			PosZ: nwstRoundF32(cz + dist*0.64),
			RotX: -0.60,
			RotY: -0.52,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "kiosk_lamp_fill",
			Name: "Kiosk Lamp Fill Light",
			X:    nwstRoundF32(cx + spanX*0.68),
			Y:    nwstRoundF32(max(1.8, spanY*0.88)),
			PosZ: nwstRoundF32(cz + spanZ*0.58),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     nwstRoundF32(max(12.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Newsstand " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Newsstand - " + report.Type,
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

// BuildNewsstandSceneYAML builds, validates, and encodes the companion NSGo
// Game v4 `.scene.yaml` for a generated newsstand prop asset.
func BuildNewsstandSceneYAML(glbRelPath string, report NewsstandReport) ([]byte, error) {
	doc := BuildNewsstandSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate newsstand scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode newsstand scene: %w", err)
	}
	return raw, nil
}

func nwstLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(nwstClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func nwstRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
