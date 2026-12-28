package sceneprop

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

// Supported procedural classic courtroom and judicial hall prop presets for BuildCourtroom.
const (
	CourtroomTypeJudgeBench    = "judge-bench"
	CourtroomTypeWitnessStand  = "witness-stand"
	CourtroomTypeJuryBox       = "jury-box"
	CourtroomTypeCounselTable  = "counsel-table"
	CourtroomTypeGalleryPew    = "gallery-pew"
	CourtroomTypeGavelLectern  = "gavel-lectern"
	CourtroomTypeScalesSeal    = "scales-seal"
	CourtroomTypeCourtroomHall = "courtroom-hall"
)

// Supported architectural material and lighting styles for BuildCourtroom.
const (
	CourtroomStyleFederalMahogany = "federal-mahogany"
	CourtroomStyleBaileyOak       = "bailey-oak"
	CourtroomStyleModernWalnut    = "modern-walnut"
	CourtroomStyleMarbleSenate    = "marble-senate"
)

// Defaults for procedural courtroom and judicial hall asset generation.
const (
	DefaultCourtroomType  = CourtroomTypeJudgeBench
	DefaultCourtroomStyle = CourtroomStyleFederalMahogany
	DefaultCourtroomSeed  = int64(1)
)

// CourtroomTypes returns all 8 supported courtroom prop presets in canonical order.
func CourtroomTypes() []string {
	return []string{
		CourtroomTypeJudgeBench,
		CourtroomTypeWitnessStand,
		CourtroomTypeJuryBox,
		CourtroomTypeCounselTable,
		CourtroomTypeGalleryPew,
		CourtroomTypeGavelLectern,
		CourtroomTypeScalesSeal,
		CourtroomTypeCourtroomHall,
	}
}

// CourtroomStyles returns all 4 supported courtroom styles in canonical order.
func CourtroomStyles() []string {
	return []string{
		CourtroomStyleFederalMahogany,
		CourtroomStyleBaileyOak,
		CourtroomStyleModernWalnut,
		CourtroomStyleMarbleSenate,
	}
}

// CourtroomOptions configures procedural classic courtroom and judicial hall
// prop generation. Generated assets rest flush on y = 0 with deterministic geometry,
// clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type CourtroomOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// CourtroomReport summarizes a generated procedural courtroom asset.
type CourtroomReport struct {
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

type crtrDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func crtrDefaultDims(preset string) (crtrDefaults, bool) {
	switch preset {
	case CourtroomTypeJudgeBench:
		return crtrDefaults{Width: 3.6, Depth: 2.1, Height: 1.75}, true
	case CourtroomTypeWitnessStand:
		return crtrDefaults{Width: 1.65, Depth: 1.50, Height: 1.45}, true
	case CourtroomTypeJuryBox:
		return crtrDefaults{Width: 3.8, Depth: 2.0, Height: 1.55}, true
	case CourtroomTypeCounselTable:
		return crtrDefaults{Width: 2.3, Depth: 1.65, Height: 1.15}, true
	case CourtroomTypeGalleryPew:
		return crtrDefaults{Width: 2.8, Depth: 0.78, Height: 1.02}, true
	case CourtroomTypeGavelLectern:
		return crtrDefaults{Width: 0.92, Depth: 0.78, Height: 1.38}, true
	case CourtroomTypeScalesSeal:
		return crtrDefaults{Width: 2.1, Depth: 0.56, Height: 2.25}, true
	case CourtroomTypeCourtroomHall:
		return crtrDefaults{Width: 12.6, Depth: 11.4, Height: 4.6}, true
	default:
		return crtrDefaults{}, false
	}
}

type crtrStyleSpec struct {
	woodPanelRGB   [3]float32
	woodPanelRough float32
	woodTrimRGB    [3]float32
	woodTrimRough  float32
	leatherRGB     [3]float32
	leatherRough   float32
	brassRGB       [3]float32
	brassRough     float32
	glassRGB       [3]float32
	bulbRGB        [3]float32
	bulbGain       float32
	marbleRGB      [3]float32
	paperRGB       [3]float32
	carpetRGB      [3]float32
	bookRGB        [3]float32
	skyZenith      string
	skyHorizon     string
	skyGround      string
	fogColor       string
	keyHex         string
	fillHex        string
	ambientHex     string
	keyIntensity   float32
	fillInt        float32
	ambientInt     float32
	iblInt         float32
	fogDensity     float32
}

func crtrResolveStyle(name string) (string, crtrStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultCourtroomStyle
	}
	switch s {
	case CourtroomStyleFederalMahogany:
		return s, crtrStyleSpec{
			woodPanelRGB:   [3]float32{0.28, 0.11, 0.07},
			woodPanelRough: 0.42,
			woodTrimRGB:    [3]float32{0.17, 0.06, 0.04},
			woodTrimRough:  0.34,
			leatherRGB:     [3]float32{0.34, 0.06, 0.09},
			leatherRough:   0.40,
			brassRGB:       [3]float32{0.85, 0.68, 0.28},
			brassRough:     0.22,
			glassRGB:       [3]float32{0.07, 0.44, 0.20},
			bulbRGB:        [3]float32{1.00, 0.84, 0.50},
			bulbGain:       4.2,
			marbleRGB:      [3]float32{0.91, 0.88, 0.80},
			paperRGB:       [3]float32{0.94, 0.91, 0.84},
			carpetRGB:      [3]float32{0.12, 0.14, 0.20},
			bookRGB:        [3]float32{0.22, 0.10, 0.08},
			skyZenith:      "#15100d",
			skyHorizon:     "#38291f",
			skyGround:      "#1a1410",
			fogColor:       "#2a2018",
			keyHex:         "#fff0d4",
			fillHex:        "#ffbe78",
			ambientHex:     "#4a382c",
			keyIntensity:   1.85,
			fillInt:        0.90,
			ambientInt:     0.34,
			iblInt:         0.42,
			fogDensity:     0.0028,
		}, nil
	case CourtroomStyleBaileyOak:
		return s, crtrStyleSpec{
			woodPanelRGB:   [3]float32{0.46, 0.31, 0.16},
			woodPanelRough: 0.48,
			woodTrimRGB:    [3]float32{0.30, 0.19, 0.10},
			woodTrimRough:  0.38,
			leatherRGB:     [3]float32{0.30, 0.12, 0.08},
			leatherRough:   0.44,
			brassRGB:       [3]float32{0.76, 0.60, 0.26},
			brassRough:     0.28,
			glassRGB:       [3]float32{0.06, 0.34, 0.18},
			bulbRGB:        [3]float32{1.00, 0.80, 0.46},
			bulbGain:       3.8,
			marbleRGB:      [3]float32{0.86, 0.83, 0.75},
			paperRGB:       [3]float32{0.92, 0.88, 0.78},
			carpetRGB:      [3]float32{0.10, 0.20, 0.14},
			bookRGB:        [3]float32{0.14, 0.20, 0.12},
			skyZenith:      "#181a1c",
			skyHorizon:     "#464a4c",
			skyGround:      "#1e1c18",
			fogColor:       "#343430",
			keyHex:         "#f4ecd8",
			fillHex:        "#e8b874",
			ambientHex:     "#4c4840",
			keyIntensity:   1.75,
			fillInt:        0.85,
			ambientInt:     0.36,
			iblInt:         0.46,
			fogDensity:     0.0032,
		}, nil
	case CourtroomStyleModernWalnut:
		return s, crtrStyleSpec{
			woodPanelRGB:   [3]float32{0.34, 0.22, 0.14},
			woodPanelRough: 0.40,
			woodTrimRGB:    [3]float32{0.18, 0.12, 0.08},
			woodTrimRough:  0.32,
			leatherRGB:     [3]float32{0.16, 0.18, 0.21},
			leatherRough:   0.38,
			brassRGB:       [3]float32{0.82, 0.72, 0.44},
			brassRough:     0.24,
			glassRGB:       [3]float32{0.12, 0.42, 0.36},
			bulbRGB:        [3]float32{1.00, 0.93, 0.78},
			bulbGain:       3.6,
			marbleRGB:      [3]float32{0.84, 0.82, 0.78},
			paperRGB:       [3]float32{0.96, 0.96, 0.94},
			carpetRGB:      [3]float32{0.20, 0.21, 0.23},
			bookRGB:        [3]float32{0.14, 0.18, 0.26},
			skyZenith:      "#161c24",
			skyHorizon:     "#4c5866",
			skyGround:      "#1e2226",
			fogColor:       "#323840",
			keyHex:         "#f6f6fa",
			fillHex:        "#d8c8a8",
			ambientHex:     "#48505a",
			keyIntensity:   1.90,
			fillInt:        0.80,
			ambientInt:     0.38,
			iblInt:         0.50,
			fogDensity:     0.0024,
		}, nil
	case CourtroomStyleMarbleSenate:
		return s, crtrStyleSpec{
			woodPanelRGB:   [3]float32{0.76, 0.71, 0.63},
			woodPanelRough: 0.36,
			woodTrimRGB:    [3]float32{0.32, 0.21, 0.14},
			woodTrimRough:  0.30,
			leatherRGB:     [3]float32{0.46, 0.08, 0.11},
			leatherRough:   0.38,
			brassRGB:       [3]float32{0.92, 0.76, 0.32},
			brassRough:     0.18,
			glassRGB:       [3]float32{0.08, 0.48, 0.24},
			bulbRGB:        [3]float32{1.00, 0.88, 0.58},
			bulbGain:       4.0,
			marbleRGB:      [3]float32{0.95, 0.93, 0.88},
			paperRGB:       [3]float32{0.96, 0.94, 0.88},
			carpetRGB:      [3]float32{0.32, 0.08, 0.10},
			bookRGB:        [3]float32{0.34, 0.10, 0.10},
			skyZenith:      "#263042",
			skyHorizon:     "#7e848e",
			skyGround:      "#36302a",
			fogColor:       "#54524c",
			keyHex:         "#fff7e6",
			fillHex:        "#ffd298",
			ambientHex:     "#686056",
			keyIntensity:   2.05,
			fillInt:        0.95,
			ambientInt:     0.42,
			iblInt:         0.54,
			fogDensity:     0.0020,
		}, nil
	default:
		return "", crtrStyleSpec{}, fmt.Errorf("scene: unsupported courtroom style %q (want one of: %s)", name, strings.Join(CourtroomStyles(), ", "))
	}
}

type crtrResolvedOpts struct {
	preset  string
	style   string
	palette crtrStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims crtrDefaults
	seed    int64
}

func crtrIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func crtrResolveOptions(opts CourtroomOptions) (crtrResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultCourtroomType
	}
	defs, ok := crtrDefaultDims(preset)
	if !ok {
		return crtrResolvedOpts{}, fmt.Errorf("scene: unsupported courtroom type %q (want one of: %s)", opts.Type, strings.Join(CourtroomTypes(), ", "))
	}

	styleName, pal, err := crtrResolveStyle(opts.Style)
	if err != nil {
		return crtrResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !crtrIsPosFinite(w) {
		return crtrResolvedOpts{}, fmt.Errorf("scene: courtroom width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !crtrIsPosFinite(d) {
		return crtrResolvedOpts{}, fmt.Errorf("scene: courtroom depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !crtrIsPosFinite(h) {
		return crtrResolvedOpts{}, fmt.Errorf("scene: courtroom height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultCourtroomSeed
	}

	return crtrResolvedOpts{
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

// crtrRNG is a deterministic xorshift64* PRNG for courtroom prop generation.
type crtrRNG struct {
	state uint64
}

func crtrNewRNG(seed int64) *crtrRNG {
	s := uint64(seed) ^ 0x434f555254524f4d
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &crtrRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *crtrRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *crtrRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *crtrRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// crtrMeshBuilder accumulates geometry for one PBR material slot.
type crtrMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type crtrBuilderSet struct {
	woodPanel crtrMeshBuilder
	woodTrim  crtrMeshBuilder
	leather   crtrMeshBuilder
	brass     crtrMeshBuilder
	glass     crtrMeshBuilder
	lampBulb  crtrMeshBuilder
	marble    crtrMeshBuilder
	paper     crtrMeshBuilder
	carpet    crtrMeshBuilder
	books     crtrMeshBuilder
}

func (bs *crtrBuilderSet) AllBuilders() []*crtrMeshBuilder {
	return []*crtrMeshBuilder{
		&bs.woodPanel,
		&bs.woodTrim,
		&bs.leather,
		&bs.brass,
		&bs.glass,
		&bs.lampBulb,
		&bs.marble,
		&bs.paper,
		&bs.carpet,
		&bs.books,
	}
}

func crtrClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func crtrVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func crtrVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func crtrVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func crtrVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func crtrVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func crtrVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func crtrVecNorm(a [3]float64) [3]float64 {
	l := crtrVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func crtrToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func crtrRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func crtrPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *crtrMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := crtrVecSub(c, a)
	ac := crtrVecSub(d, a)
	cr := crtrVecCross(ab, ac)
	if crtrVecLen(cr) < 1e-12 {
		return
	}
	n := crtrVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := crtrToVec3(n)
	b.Pos = append(b.Pos, crtrToVec3(a), crtrToVec3(c), crtrToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		crtrPlanarUV(a, n, uvScale),
		crtrPlanarUV(c, n, uvScale),
		crtrPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *crtrMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := crtrVecSub(c, a)
	ad := crtrVecSub(e, a)
	cr := crtrVecCross(ab, ad)
	if crtrVecLen(cr) < 1e-12 {
		cr = crtrVecCross(crtrVecSub(d, c), crtrVecSub(e, c))
		if crtrVecLen(cr) < 1e-12 {
			return
		}
	}
	n := crtrVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := crtrToVec3(n)
	b.Pos = append(b.Pos, crtrToVec3(a), crtrToVec3(c), crtrToVec3(d), crtrToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		crtrPlanarUV(a, n, uvScale),
		crtrPlanarUV(c, n, uvScale),
		crtrPlanarUV(d, n, uvScale),
		crtrPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *crtrMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *crtrMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return crtrVecAdd(center, crtrRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *crtrMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if segs < 3 || height < 1e-6 {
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

		n0 := crtrVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := crtrVecNorm([3]float64{c1 * nr, ny, s1 * nr})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		v0 := float32(0)
		v1 := float32(height)

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, crtrToVec3(p00), crtrToVec3(p01), crtrToVec3(p11), crtrToVec3(p10))
			b.Nrm = append(b.Nrm, crtrToVec3(n0), crtrToVec3(n0), crtrToVec3(n1), crtrToVec3(n1))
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

func (b *crtrMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	dir := crtrVecSub(c, a)
	length := crtrVecLen(dir)
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := crtrVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(crtrVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := crtrVecNorm(crtrVecCross(ref, axis))
	vAxis := crtrVecNorm(crtrVecCross(axis, uAxis))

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
		return crtrVecAdd(base, crtrVecAdd(crtrVecScale(uAxis, r*ca), crtrVecScale(vAxis, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := crtrVecAdd(crtrVecScale(uAxis, ca*nr), crtrVecScale(vAxis, sa*nr))
		return crtrVecNorm(crtrVecAdd(radial, crtrVecScale(axis, na)))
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
			b.Pos = append(b.Pos, crtrToVec3(p00), crtrToVec3(p10), crtrToVec3(p11), crtrToVec3(p01))
			b.Nrm = append(b.Nrm, crtrToVec3(n0), crtrToVec3(n1), crtrToVec3(n1), crtrToVec3(n0))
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

func (b *crtrMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return crtrVecNorm([3]float64{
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
				continue
			}
			if i == stacks-1 {
				b.AddTri(p00, p01, p10, 1.0)
				continue
			}
			n00 := nrm(phi0, th0)
			n01 := nrm(phi0, th1)
			n10 := nrm(phi1, th0)
			n11 := nrm(phi1, th1)
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, crtrToVec3(p00), crtrToVec3(p01), crtrToVec3(p11), crtrToVec3(p10))
			b.Nrm = append(b.Nrm, crtrToVec3(n00), crtrToVec3(n01), crtrToVec3(n11), crtrToVec3(n10))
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

func (b *crtrMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majSegs, minSegs int, rx, ry, rz float64) {
	if majSegs < 6 || minSegs < 4 || majorR < 1e-6 || minorR < 1e-6 {
		return
	}
	ptNrm := func(uAng, vAng float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(uAng), math.Sin(uAng)
		cv, sv := math.Cos(vAng), math.Sin(vAng)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		wp := crtrVecAdd(center, crtrRotEuler(lp, rx, ry, rz))
		wn := crtrVecNorm(crtrRotEuler(ln, rx, ry, rz))
		return wp, wn
	}
	for i := range majSegs {
		u0 := 2.0 * math.Pi * float64(i) / float64(majSegs)
		u1 := 2.0 * math.Pi * float64(i+1) / float64(majSegs)
		fu0 := float32(float64(i) / float64(majSegs))
		fu1 := float32(float64(i+1) / float64(majSegs))
		for j := range minSegs {
			v0 := 2.0 * math.Pi * float64(j) / float64(minSegs)
			v1 := 2.0 * math.Pi * float64(j+1) / float64(minSegs)
			fv0 := float32(float64(j) / float64(minSegs))
			fv1 := float32(float64(j+1) / float64(minSegs))

			p00, n00 := ptNrm(u0, v0)
			p10, n10 := ptNrm(u1, v0)
			p11, n11 := ptNrm(u1, v1)
			p01, n01 := ptNrm(u0, v1)

			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, crtrToVec3(p00), crtrToVec3(p01), crtrToVec3(p11), crtrToVec3(p10))
			b.Nrm = append(b.Nrm, crtrToVec3(n00), crtrToVec3(n01), crtrToVec3(n11), crtrToVec3(n10))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: fu0, Y: fv0},
				math3d.Vec2{X: fu0, Y: fv1},
				math3d.Vec2{X: fu1, Y: fv1},
				math3d.Vec2{X: fu1, Y: fv0},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		}
	}
}

func (b *crtrMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := crtrVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = crtrToVec3(n)
		}
	}
}

func (b *crtrMeshBuilder) InternalAppendFrom(src *crtrMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := crtrVecAdd(offset, crtrRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := crtrVecNorm(crtrRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, crtrToVec3(pr))
		b.Nrm = append(b.Nrm, crtrToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func crtrAppendSet(dst, src *crtrBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func crtrSetBoundsY(bs *crtrBuilderSet) (float64, float64) {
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

// BuildCourtroom generates a deterministic procedural classic courtroom or judicial
// hall prop asset aligned flush to y = 0 with clean UVs, outward unit normals,
// tangents, and multi-material PBR slots.
func BuildCourtroom(opts CourtroomOptions) (*scenemodel.Built, CourtroomReport, error) {
	norm, err := crtrResolveOptions(opts)
	if err != nil {
		return nil, CourtroomReport{}, err
	}

	rng := crtrNewRNG(norm.seed)
	var bs crtrBuilderSet

	switch norm.preset {
	case CourtroomTypeJudgeBench:
		crtrBuildJudgeBench(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CourtroomTypeWitnessStand:
		crtrBuildWitnessStand(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CourtroomTypeJuryBox:
		crtrBuildJuryBox(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CourtroomTypeCounselTable:
		crtrBuildCounselTable(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CourtroomTypeGalleryPew:
		crtrBuildGalleryPew(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CourtroomTypeGavelLectern:
		crtrBuildGavelLectern(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CourtroomTypeScalesSeal:
		crtrBuildScalesSeal(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CourtroomTypeCourtroomHall:
		crtrBuildCourtroomHall(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := crtrSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type crtrSlot struct {
		name         string
		builder      *crtrMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []crtrSlot{
		{
			name:      "wood_panel",
			builder:   &bs.woodPanel,
			color:     math3d.Vec4{X: pal.woodPanelRGB[0], Y: pal.woodPanelRGB[1], Z: pal.woodPanelRGB[2], W: 1.0},
			roughness: pal.woodPanelRough,
			metallic:  0.02,
		},
		{
			name:      "wood_trim",
			builder:   &bs.woodTrim,
			color:     math3d.Vec4{X: pal.woodTrimRGB[0], Y: pal.woodTrimRGB[1], Z: pal.woodTrimRGB[2], W: 1.0},
			roughness: pal.woodTrimRough,
			metallic:  0.04,
		},
		{
			name:      "leather_tufted",
			builder:   &bs.leather,
			color:     math3d.Vec4{X: pal.leatherRGB[0], Y: pal.leatherRGB[1], Z: pal.leatherRGB[2], W: 1.0},
			roughness: pal.leatherRough,
			metallic:  0.04,
		},
		{
			name:      "brushed_brass",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: pal.brassRough,
			metallic:  0.94,
		},
		{
			name:         "banker_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.78},
			roughness:    0.10,
			metallic:     0.06,
			transmission: 0.48,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "lamp_bulb",
			builder:   &bs.lampBulb,
			color:     math3d.Vec4{X: pal.bulbRGB[0], Y: pal.bulbRGB[1], Z: pal.bulbRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.bulbRGB[0] * pal.bulbGain,
				Y: pal.bulbRGB[1] * pal.bulbGain,
				Z: pal.bulbRGB[2] * pal.bulbGain,
			},
		},
		{
			name:      "marble_seal",
			builder:   &bs.marble,
			color:     math3d.Vec4{X: pal.marbleRGB[0], Y: pal.marbleRGB[1], Z: pal.marbleRGB[2], W: 1.0},
			roughness: 0.24,
			metallic:  0.04,
		},
		{
			name:      "legal_paper",
			builder:   &bs.paper,
			color:     math3d.Vec4{X: pal.paperRGB[0], Y: pal.paperRGB[1], Z: pal.paperRGB[2], W: 1.0},
			roughness: 0.84,
			metallic:  0.0,
		},
		{
			name:      "woven_carpet",
			builder:   &bs.carpet,
			color:     math3d.Vec4{X: pal.carpetRGB[0], Y: pal.carpetRGB[1], Z: pal.carpetRGB[2], W: 1.0},
			roughness: 0.92,
			metallic:  0.0,
		},
		{
			name:      "book_binding",
			builder:   &bs.books,
			color:     math3d.Vec4{X: pal.bookRGB[0], Y: pal.bookRGB[1], Z: pal.bookRGB[2], W: 1.0},
			roughness: 0.56,
			metallic:  0.04,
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
			return nil, CourtroomReport{}, fmt.Errorf("scene: courtroom %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, CourtroomReport{}, fmt.Errorf("scene: courtroom %q produced no geometry", norm.preset)
	}

	nodeName := "courtroom_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, CourtroomReport{}, err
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

	report := CourtroomReport{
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
// Reusable courtroom architectural and prop sub-components
// -----------------------------------------------------------------------------

// crtrAddBankerLamp builds a classic green-shaded brass banker's lamp with warm emissive bulb.
func crtrAddBankerLamp(bs *crtrBuilderSet, cx, y0, cz, yaw float64) {
	var sub crtrBuilderSet
	// Stepped brass base and stem.
	sub.brass.AddCylinder(0, 0, 0, 0.088, 0.076, 0.024, 14, true, true)
	sub.brass.AddCylinder(0, 0.024, 0, 0.056, 0.040, 0.026, 12, true, true)
	sub.brass.AddCylinder(0, 0.050, 0, 0.015, 0.013, 0.23, 10, true, true)
	// Twin curved-look yoke arms holding the green glass shade.
	sub.brass.AddCylinderBetween([3]float64{0, 0.27, 0}, [3]float64{-0.115, 0.30, 0.02}, 0.008, 0.008, 8, true, true)
	sub.brass.AddCylinderBetween([3]float64{0, 0.27, 0}, [3]float64{0.115, 0.30, 0.02}, 0.008, 0.008, 8, true, true)
	sub.brass.AddSphere([3]float64{-0.115, 0.30, 0.02}, 0.014, 0.014, 0.014, 6, 8)
	sub.brass.AddSphere([3]float64{0.115, 0.30, 0.02}, 0.014, 0.014, 0.014, 6, 8)
	// Pull-chain and acorn bead.
	sub.brass.AddCylinder(0.032, 0.21, 0.018, 0.003, 0.003, 0.065, 6, true, true)
	sub.brass.AddSphere([3]float64{0.032, 0.205, 0.018}, 0.009, 0.012, 0.009, 6, 8)

	// Curved green glass banker shade (faceted trough shell).
	shadeW := 0.22
	shadeR := 0.068
	segs := 7
	for i := range segs {
		a0 := -0.15 + math.Pi*0.85*float64(i)/float64(segs)
		a1 := -0.15 + math.Pi*0.85*float64(i+1)/float64(segs)
		yA := 0.295 + math.Sin(a0)*shadeR
		zA := 0.02 + math.Cos(a0)*shadeR
		yB := 0.295 + math.Sin(a1)*shadeR
		zB := 0.02 + math.Cos(a1)*shadeR
		sub.glass.AddQuad(
			[3]float64{-shadeW * 0.5, yA, zA},
			[3]float64{shadeW * 0.5, yA, zA},
			[3]float64{shadeW * 0.5, yB, zB},
			[3]float64{-shadeW * 0.5, yB, zB},
			1.0,
		)
	}
	// Brass end caps on shade.
	sub.brass.AddOrientedBox([3]float64{-shadeW * 0.505, 0.325, 0.025}, [3]float64{0.010, 0.088, 0.120}, 0.16, 0, 0)
	sub.brass.AddOrientedBox([3]float64{shadeW * 0.505, 0.325, 0.025}, [3]float64{0.010, 0.088, 0.120}, 0.16, 0, 0)

	// Warm emissive incandescent bulb inside shade.
	sub.lampBulb.AddSphere([3]float64{0, 0.295, 0.022}, 0.052, 0.026, 0.026, 6, 10)

	crtrAppendSet(bs, &sub, [3]float64{cx, y0, cz}, 0, yaw, 0, 1.0)
}

// crtrAddGavelAndBlock adds a turned hardwood gavel with brushed brass head band and sounding block.
func crtrAddGavelAndBlock(bs *crtrBuilderSet, cx, y0, cz, yaw float64) {
	var sub crtrBuilderSet
	// Circular turned sounding block with stepped rim.
	sub.woodTrim.AddCylinder(0, 0, 0, 0.072, 0.068, 0.014, 16, true, true)
	sub.woodPanel.AddCylinder(0, 0.014, 0, 0.060, 0.058, 0.016, 16, true, true)
	sub.brass.AddTorus([3]float64{0, 0.015, 0}, 0.064, 0.004, 16, 6, 0, 0, 0)

	// Gavel resting diagonally across the sounding block.
	headY := 0.056
	// Turned gavel head (horizontal cylinder along X).
	sub.woodTrim.AddCylinderBetween([3]float64{-0.052, headY, -0.010}, [3]float64{0.052, headY, -0.010}, 0.024, 0.024, 12, true, true)
	// Decorative brushed brass band around the center of the gavel head.
	sub.brass.AddCylinderBetween([3]float64{-0.018, headY, -0.010}, [3]float64{0.018, headY, -0.010}, 0.0265, 0.0265, 12, true, true)
	// Gavel striking rings at both faces.
	sub.brass.AddCylinderBetween([3]float64{-0.048, headY, -0.010}, [3]float64{-0.041, headY, -0.010}, 0.0255, 0.0255, 12, true, true)
	sub.brass.AddCylinderBetween([3]float64{0.041, headY, -0.010}, [3]float64{0.048, headY, -0.010}, 0.0255, 0.0255, 12, true, true)
	// Tapered wooden handle extending forward-downward to rest on desk.
	sub.woodPanel.AddCylinderBetween([3]float64{0, headY, 0.012}, [3]float64{0.018, 0.012, 0.22}, 0.010, 0.013, 10, true, true)
	sub.brass.AddSphere([3]float64{0.018, 0.012, 0.224}, 0.014, 0.014, 0.014, 6, 8)

	crtrAppendSet(bs, &sub, [3]float64{cx, y0, cz}, 0, yaw, 0, 1.0)
}

// crtrAddMicrophone adds a courtroom brass gooseneck desk microphone with dark mesh windscreen.
func crtrAddMicrophone(bs *crtrBuilderSet, cx, y0, cz, yaw float64) {
	var sub crtrBuilderSet
	// Weighted octagonal/round desk base.
	sub.woodTrim.AddCylinder(0, 0, 0, 0.058, 0.048, 0.022, 12, true, true)
	sub.brass.AddCylinder(0, 0.022, 0, 0.018, 0.014, 0.020, 10, true, true)
	// Multi-segment curving brass gooseneck stem.
	p0 := [3]float64{0, 0.040, 0}
	p1 := [3]float64{0, 0.16, -0.02}
	p2 := [3]float64{0, 0.27, -0.06}
	p3 := [3]float64{0, 0.31, -0.12}
	sub.brass.AddCylinderBetween(p0, p1, 0.007, 0.006, 8, true, true)
	sub.brass.AddCylinderBetween(p1, p2, 0.006, 0.006, 8, true, true)
	sub.brass.AddCylinderBetween(p2, p3, 0.006, 0.007, 8, true, true)
	// Microphone capsule windscreen.
	sub.leather.AddSphere([3]float64{0, 0.314, -0.140}, 0.018, 0.018, 0.026, 8, 10)
	sub.brass.AddTorus([3]float64{0, 0.312, -0.126}, 0.016, 0.003, 10, 5, math.Pi*0.5, 0, 0)

	crtrAppendSet(bs, &sub, [3]float64{cx, y0, cz}, 0, yaw, 0, 1.0)
}

// crtrAddLegalPaperStack adds a neat stack of legal briefs, folded sheets, and optional law books.
func crtrAddLegalPaperStack(bs *crtrBuilderSet, cx, y0, cz, yaw float64, withBooks bool, rng *crtrRNG) {
	var sub crtrBuilderSet
	// Bottom legal folder & stacked briefs.
	sub.books.AddBox(-0.135, 0, -0.17, 0.135, 0.008, 0.17)
	for i := range 3 {
		py0 := 0.008 + float64(i)*0.007
		rot := rng.RangeF(-0.08, 0.08)
		sub.paper.AddOrientedBox([3]float64{0, py0 + 0.003, 0}, [3]float64{0.23, 0.006, 0.30}, 0, rot, 0)
	}
	if withBooks {
		// Twin thick leather-bound law reporters stacked beside the brief.
		sub.books.AddBox(0.18, 0, -0.13, 0.36, 0.044, 0.13)
		sub.paper.AddBox(0.19, 0.005, -0.12, 0.355, 0.039, 0.12)
		sub.brass.AddBox(0.178, 0.012, -0.11, 0.183, 0.032, 0.11)

		sub.books.AddOrientedBox([3]float64{0.27, 0.064, -0.01}, [3]float64{0.17, 0.038, 0.24}, 0, 0.12, 0)
		sub.paper.AddOrientedBox([3]float64{0.275, 0.064, -0.01}, [3]float64{0.155, 0.030, 0.225}, 0, 0.12, 0)
	}
	crtrAppendSet(bs, &sub, [3]float64{cx, y0, cz}, 0, yaw, 0, 1.0)
}

// crtrAddCourtChair builds a tufted leather courtroom chair (judge executive or standard counsel/juror).
func crtrAddCourtChair(bs *crtrBuilderSet, cx, y0, cz, yaw float64, highBack bool) {
	var sub crtrBuilderSet
	seatY := 0.46
	seatW := 0.52
	seatD := 0.48
	backH := 0.50
	if highBack {
		seatW = 0.60
		seatD = 0.54
		backH = 0.78
	}

	if highBack {
		// 5-star swivel wooden & brass pedestal base.
		sub.woodTrim.AddCylinder(0, 0.08, 0, 0.042, 0.034, seatY-0.12, 10, true, true)
		sub.brass.AddCylinder(0, 0.07, 0, 0.054, 0.048, 0.035, 10, true, true)
		for i := range 5 {
			ang := 2.0 * math.Pi * float64(i) / 5.0
			ex := math.Cos(ang) * 0.30
			ez := math.Sin(ang) * 0.30
			sub.woodTrim.AddCylinderBetween([3]float64{0, 0.11, 0}, [3]float64{ex, 0.045, ez}, 0.022, 0.016, 8, true, true)
			sub.brass.AddCylinder(ex, 0, ez, 0.022, 0.022, 0.045, 8, true, true)
		}
	} else {
		// Four tapered hardwood legs with brass foot ferrules and cross-stretchers.
		lx, lz := seatW*0.42, seatD*0.42
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				sub.brass.AddCylinder(sx*lx, 0, sz*lz, 0.018, 0.020, 0.055, 8, true, true)
				sub.woodTrim.AddCylinder(sx*lx, 0.055, sz*lz, 0.020, 0.026, seatY-0.075, 8, true, true)
			}
		}
		sub.woodTrim.AddBox(-lx, 0.16, -lz+0.02, lx, 0.19, -lz+0.05)
		sub.woodTrim.AddBox(-lx, 0.16, lz-0.05, lx, 0.19, lz-0.02)
		sub.woodTrim.AddBox(-lx+0.02, 0.16, -lz, -lx+0.05, 0.19, lz)
		sub.woodTrim.AddBox(lx-0.05, 0.16, -lz, lx-0.02, 0.19, lz)
	}

	// Seat frame & tufted burgundy leather seat cushion.
	sub.woodTrim.AddBox(-seatW*0.50, seatY-0.045, -seatD*0.50, seatW*0.50, seatY, seatD*0.50)
	sub.leather.AddBox(-seatW*0.47, seatY, -seatD*0.46, seatW*0.47, seatY+0.085, seatD*0.46)
	// Tufting cushion bolsters and brass nailhead trim along seat edge.
	for _, bx := range []float64{-seatW * 0.24, seatW * 0.24} {
		sub.brass.AddSphere([3]float64{bx, seatY + 0.082, 0}, 0.008, 0.006, 0.008, 5, 6)
	}

	// Curved wooden armrests on turned uprights.
	armY := seatY + 0.24
	for _, sx := range []float64{-1, 1} {
		ax := sx * (seatW*0.50 + 0.01)
		sub.woodTrim.AddCylinder(ax, seatY, seatD*0.30, 0.018, 0.020, armY-seatY, 8, true, true)
		sub.woodTrim.AddCylinder(ax, seatY, -seatD*0.36, 0.018, 0.020, armY-seatY, 8, true, true)
		sub.woodTrim.AddBox(ax-0.032, armY, -seatD*0.44, ax+0.032, armY+0.034, seatD*0.40)
		sub.leather.AddBox(ax-0.024, armY+0.034, -seatD*0.24, ax+0.024, armY+0.052, seatD*0.24)
	}

	// Padded tufted leather backrest with wooden frame surround.
	backZ := -seatD*0.46 - 0.02
	sub.woodTrim.AddOrientedBox([3]float64{0, seatY + backH*0.52, backZ - 0.025}, [3]float64{seatW + 0.02, backH, 0.055}, -0.09, 0, 0)
	sub.leather.AddOrientedBox([3]float64{0, seatY + backH*0.52, backZ + 0.018}, [3]float64{seatW - 0.06, backH - 0.07, 0.062}, -0.09, 0, 0)
	// Brass crest stud / button accents on backrest.
	rows := 2
	if highBack {
		rows = 3
	}
	for r := range rows {
		by := seatY + 0.18 + float64(r)*(backH-0.30)/float64(max(1, rows-1))
		for _, bx := range []float64{-seatW * 0.22, 0, seatW * 0.22} {
			sub.brass.AddSphere([3]float64{bx, by, backZ + 0.048 - (by-seatY)*0.09}, 0.009, 0.009, 0.007, 5, 6)
		}
	}

	crtrAppendSet(bs, &sub, [3]float64{cx, y0, cz}, 0, yaw, 0, 1.0)
}

// crtrAddCofferFacade builds a paneled wood facade along X facing +Z (or -Z when flipZ is true) with recessed coffers and pilasters.
func crtrAddCofferFacade(bs *crtrBuilderSet, x0, x1, y0, y1, zFace float64, panels int, flipZ bool) {
	if panels < 1 {
		panels = 1
	}
	dir := 1.0
	if flipZ {
		dir = -1.0
	}
	spanX := x1 - x0
	bayW := spanX / float64(panels)
	// Baseboard plinth and upper frieze trim.
	bs.woodTrim.AddBox(x0, y0, zFace, x1, y0+0.11, zFace+dir*0.045)
	bs.woodTrim.AddBox(x0, y1-0.09, zFace, x1, y1, zFace+dir*0.055)

	for i := range panels + 1 {
		px := x0 + float64(i)*bayW
		// Vertical fluted pilaster divider.
		bs.woodTrim.AddBox(px-0.045, y0+0.11, zFace, px+0.045, y1-0.09, zFace+dir*0.048)
		if i < panels {
			cx0 := px + 0.085
			cx1 := px + bayW - 0.085
			cy0 := y0 + 0.18
			cy1 := y1 - 0.16
			if cx1 > cx0+0.06 && cy1 > cy0+0.06 {
				// Outer molding frame around coffer.
				bs.woodTrim.AddBox(cx0-0.025, cy0-0.025, zFace, cx1+0.025, cy0, zFace+dir*0.032)
				bs.woodTrim.AddBox(cx0-0.025, cy1, zFace, cx1+0.025, cy1+0.025, zFace+dir*0.032)
				bs.woodTrim.AddBox(cx0-0.025, cy0, zFace, cx0, cy1, zFace+dir*0.032)
				bs.woodTrim.AddBox(cx1, cy0, zFace, cx1+0.025, cy1, zFace+dir*0.032)
				// Raised bevel inner wood coffer panel.
				bs.woodPanel.AddBox(cx0+0.02, cy0+0.02, zFace, cx1-0.02, cy1-0.02, zFace+dir*0.026)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// 1. judge-bench: elevated paneled judicial bench on stepped carpeted dais
//    with dual banker lamps, gavel, law books, and tufted leather judge chair
// -----------------------------------------------------------------------------

func crtrBuildJudgeBench(bs *crtrBuilderSet, w, d, h float64, rng *crtrRNG) {
	hw, hd := w*0.5, d*0.5
	step1H := 0.15
	daisH := 0.30

	// Stepped carpeted judicial dais with hardwood riser trim and brass step nosing.
	bs.carpet.AddBox(-hw, 0, -hd, hw, step1H, hd)
	bs.woodTrim.AddBox(-hw, 0, hd-0.03, hw, step1H, hd+0.01)
	bs.brass.AddBox(-hw+0.04, step1H-0.015, hd-0.01, hw-0.04, step1H+0.008, hd+0.022)

	bs.carpet.AddBox(-hw+0.18, step1H, -hd+0.06, hw-0.18, daisH, hd-0.28)
	bs.woodTrim.AddBox(-hw+0.18, step1H, hd-0.31, hw-0.18, daisH, hd-0.27)
	bs.brass.AddBox(-hw+0.22, daisH-0.015, hd-0.29, hw-0.22, daisH+0.008, hd-0.258)

	// Main U-shaped paneled judicial bench breastwork.
	benchW := w - 0.54
	bHW := benchW * 0.5
	frontZ := hd - 0.44
	backZ := -hd + 0.24
	deskY := daisH + 0.86
	topRailY := daisH + 1.06

	// Solid paneled front wall and flanking wing walls.
	bs.woodPanel.AddBox(-bHW, daisH, frontZ-0.14, bHW, topRailY-0.06, frontZ)
	bs.woodPanel.AddBox(-bHW, daisH, backZ, -bHW+0.16, topRailY-0.06, frontZ)
	bs.woodPanel.AddBox(bHW-0.16, daisH, backZ, bHW, topRailY-0.06, frontZ)

	// Coffered front facade with 4 classical bays and pilasters.
	crtrAddCofferFacade(bs, -bHW+0.04, bHW-0.04, daisH, topRailY-0.06, frontZ, 4, false)

	// Deep molded desktop surface (inside work desk) + elevated front modesty cornice.
	bs.woodTrim.AddBox(-bHW+0.06, deskY-0.06, frontZ-0.78, bHW-0.06, deskY, frontZ-0.10)
	bs.woodTrim.AddBox(-bHW-0.08, topRailY-0.07, frontZ-0.22, bHW+0.08, topRailY, frontZ+0.09)
	bs.woodTrim.AddBox(-bHW-0.08, topRailY-0.07, backZ-0.04, -bHW+0.20, topRailY, frontZ+0.09)
	bs.woodTrim.AddBox(bHW-0.20, topRailY-0.07, backZ-0.04, bHW+0.08, topRailY, frontZ+0.09)

	// Brushed brass gallery rail along front bench cornice.
	railY := topRailY + 0.075
	bs.brass.AddCylinderBetween([3]float64{-bHW + 0.14, railY, frontZ - 0.02}, [3]float64{bHW - 0.14, railY, frontZ - 0.02}, 0.013, 0.013, 10, true, true)
	for i := range 5 {
		px := -bHW + 0.14 + float64(i)*(benchW-0.28)/4.0
		bs.brass.AddCylinder(px, topRailY, frontZ-0.02, 0.014, 0.012, 0.078, 8, true, true)
		bs.brass.AddSphere([3]float64{px, railY + 0.010, frontZ - 0.02}, 0.018, 0.018, 0.018, 6, 8)
	}

	// Central marble judicial medallion inset on the front bench breastwork.
	bs.marble.AddCylinderBetween([3]float64{0, daisH + 0.52, frontZ + 0.01}, [3]float64{0, daisH + 0.52, frontZ + 0.065}, 0.17, 0.16, 18, true, true)
	bs.brass.AddTorus([3]float64{0, daisH + 0.52, frontZ + 0.064}, 0.168, 0.014, 20, 6, math.Pi*0.5, 0, 0)

	// Dual green banker's lamps flanking the judge's workspace.
	crtrAddBankerLamp(bs, -bHW+0.44, topRailY, frontZ-0.06, -0.22)
	crtrAddBankerLamp(bs, bHW-0.44, topRailY, frontZ-0.06, 0.22)

	// Ceremonial gavel & sounding block, desk microphone, and legal briefs on the judge's desk.
	crtrAddGavelAndBlock(bs, 0.42, deskY, frontZ-0.44, rng.RangeF(-0.18, 0.18))
	crtrAddMicrophone(bs, -0.28, deskY, frontZ-0.36, 0.08)
	crtrAddLegalPaperStack(bs, -0.02, deskY, frontZ-0.48, rng.RangeF(-0.06, 0.06), true, rng)

	// Executive high-back tufted burgundy leather judge's chair behind the bench.
	crtrAddCourtChair(bs, 0, daisH, backZ+0.34, rng.RangeF(-0.08, 0.08), true)
}

// -----------------------------------------------------------------------------
// 2. witness-stand: raised paneled witness enclosure with side entry steps,
//    tufted leather chair, gooseneck microphone, oath binder, and reading lamp
// -----------------------------------------------------------------------------

func crtrBuildWitnessStand(bs *crtrBuilderSet, w, d, h float64, rng *crtrRNG) {
	hw, hd := w*0.5, d*0.5
	platH := 0.22
	encX0 := -hw + 0.34
	encX1 := hw - 0.06
	encZ0 := -hd + 0.08
	encZ1 := hd - 0.08

	// Raised carpeted witness platform with side access steps on -X side.
	bs.carpet.AddBox(encX0, 0, encZ0, encX1, platH, encZ1)
	bs.woodTrim.AddBox(encX0, 0, encZ1-0.02, encX1, platH, encZ1+0.01)
	bs.brass.AddBox(encX0+0.04, platH-0.015, encZ1-0.01, encX1-0.04, platH+0.008, encZ1+0.02)

	// Side entry step on left (-X) into the witness box.
	bs.carpet.AddBox(-hw, 0, encZ0+0.14, encX0, platH*0.52, encZ0+0.72)
	bs.brass.AddBox(-hw, platH*0.52-0.012, encZ0+0.16, -hw+0.022, platH*0.52+0.008, encZ0+0.70)

	// Three-sided paneled enclosure (front, right, and rear return).
	railY := platH + 0.88
	bs.woodPanel.AddBox(encX0, platH, encZ1-0.10, encX1, railY, encZ1)
	bs.woodPanel.AddBox(encX1-0.10, platH, encZ0, encX1, railY, encZ1)
	bs.woodPanel.AddBox(encX0, platH, encZ0, encX1, platH+0.42, encZ0+0.09)

	// Coffered front panel facing courtroom.
	crtrAddCofferFacade(bs, encX0+0.02, encX1-0.02, platH, railY, encZ1, 2, false)

	// Molded front writing shelf and cap rail.
	bs.woodTrim.AddBox(encX0-0.05, railY-0.05, encZ1-0.34, encX1+0.05, railY+0.02, encZ1+0.06)
	bs.woodTrim.AddBox(encX1-0.13, railY-0.05, encZ0-0.03, encX1+0.05, railY+0.02, encZ1+0.06)

	// Entry newel post with turned balusters and brass handrail on -X side.
	bs.woodTrim.AddBox(encX0-0.05, platH, encZ1-0.14, encX0+0.07, railY+0.06, encZ1+0.02)
	bs.brass.AddSphere([3]float64{encX0 + 0.01, railY + 0.10, encZ1 - 0.06}, 0.042, 0.046, 0.042, 8, 10)

	// Upper brushed brass modesty bar across front ledge.
	bs.brass.AddCylinderBetween([3]float64{encX0 + 0.06, railY + 0.09, encZ1 - 0.02}, [3]float64{encX1 - 0.06, railY + 0.09, encZ1 - 0.02}, 0.012, 0.012, 8, true, true)
	for _, bx := range []float64{encX0 + 0.06, 0.5 * (encX0 + encX1), encX1 - 0.06} {
		bs.brass.AddCylinder(bx, railY+0.02, encZ1-0.02, 0.012, 0.010, 0.07, 8, true, true)
	}

	// Tufted leather witness chair inside the enclosure.
	crtrAddCourtChair(bs, 0.5*(encX0+encX1)-0.04, platH, 0.5*(encZ0+encZ1)-0.12, rng.RangeF(-0.06, 0.06), false)

	// Witness gooseneck microphone, oath binder / legal paper, and warm corner reading lamp.
	crtrAddMicrophone(bs, 0.5*(encX0+encX1)-0.16, railY+0.02, encZ1-0.16, 0.15)
	crtrAddLegalPaperStack(bs, 0.5*(encX0+encX1)+0.16, railY+0.02, encZ1-0.18, rng.RangeF(-0.08, 0.08), false, rng)
	crtrAddBankerLamp(bs, encX1-0.16, railY+0.02, encZ1-0.16, -0.45)
}

// -----------------------------------------------------------------------------
// 3. jury-box: two-tier paneled jury enclosure with stepped risers, brass rail,
//    6 tufted leather juror chairs, entry newel post, and warm reading sconces
// -----------------------------------------------------------------------------

func crtrBuildJuryBox(bs *crtrBuilderSet, w, d, h float64, rng *crtrRNG) {
	hw, hd := w*0.5, d*0.5
	tier1H := 0.16
	tier2H := 0.38

	// Two-tier carpeted jury risers with hardwood trim and brass step edging.
	bs.carpet.AddBox(-hw, 0, -hd, hw, tier1H, hd)
	bs.carpet.AddBox(-hw+0.08, tier1H, -hd, hw-0.08, tier2H, -0.06)
	bs.woodTrim.AddBox(-hw+0.08, tier1H, -0.08, hw-0.08, tier2H, -0.04)
	bs.brass.AddBox(-hw+0.12, tier2H-0.015, -0.06, hw-0.12, tier2H+0.008, -0.03)
	bs.brass.AddBox(-hw+0.04, tier1H-0.015, hd-0.01, hw-0.04, tier1H+0.008, hd+0.02)

	// Front paneled breastwork wall and flanking side enclosures.
	frontZ := hd - 0.08
	frontRailY := tier1H + 0.88
	backWallY := tier2H + 0.96
	bs.woodPanel.AddBox(-hw+0.06, tier1H, frontZ-0.10, hw-0.06, frontRailY, frontZ)
	// Rear wainscot back panel behind second row.
	bs.woodPanel.AddBox(-hw+0.06, tier2H, -hd, hw-0.06, backWallY, -hd+0.10)
	// Right closed side wall; left side has entry opening with newel post.
	bs.woodPanel.AddBox(hw-0.14, tier1H, -hd, hw-0.04, frontRailY+0.06, frontZ)
	bs.woodPanel.AddBox(-hw+0.04, tier2H, -hd, -hw+0.14, backWallY, -0.10)

	// Coffered front paneling across 4 bays.
	crtrAddCofferFacade(bs, -hw+0.08, hw-0.08, tier1H, frontRailY, frontZ, 4, false)

	// Molded front writing rail & brass modesty rail.
	bs.woodTrim.AddBox(-hw+0.02, frontRailY-0.05, frontZ-0.26, hw-0.02, frontRailY+0.02, frontZ+0.06)
	bs.woodTrim.AddBox(-hw+0.02, backWallY-0.05, -hd-0.03, hw-0.02, backWallY+0.03, -hd+0.13)
	bs.brass.AddCylinderBetween([3]float64{-hw + 0.16, frontRailY + 0.10, frontZ - 0.02}, [3]float64{hw - 0.16, frontRailY + 0.10, frontZ - 0.02}, 0.014, 0.014, 10, true, true)
	for i := range 5 {
		px := -hw + 0.16 + float64(i)*(w-0.32)/4.0
		bs.brass.AddCylinder(px, frontRailY+0.02, frontZ-0.02, 0.013, 0.011, 0.082, 8, true, true)
	}

	// Entry gate newel post on front-left corner with turned brass finial.
	bs.woodTrim.AddBox(-hw+0.02, tier1H, frontZ-0.14, -hw+0.16, frontRailY+0.08, frontZ+0.04)
	bs.brass.AddSphere([3]float64{-hw + 0.09, frontRailY + 0.13, frontZ - 0.05}, 0.048, 0.054, 0.048, 8, 10)

	// Twin compact brass & green-glass reading sconces on the front corner posts.
	for _, sx := range []float64{-hw + 0.36, hw - 0.36} {
		crtrAddBankerLamp(bs, sx, frontRailY+0.02, frontZ-0.12, 0)
	}

	// Two rows of 3 tufted leather juror chairs (6 seats total).
	cols := 3
	for c := range cols {
		jx := -hw + 0.72 + float64(c)*(w-1.44)/float64(cols-1)
		// Front row on tier 1.
		crtrAddCourtChair(bs, jx, tier1H, 0.34, rng.RangeF(-0.07, 0.07), false)
		// Back row on tier 2.
		crtrAddCourtChair(bs, jx, tier2H, -0.52, rng.RangeF(-0.07, 0.07), false)
	}

	// Juror legal pad on front rail.
	crtrAddLegalPaperStack(bs, 0.10, frontRailY+0.02, frontZ-0.14, rng.RangeF(-0.10, 0.10), false, rng)
}

// -----------------------------------------------------------------------------
// 4. counsel-table: heavy paneled judicial counsel table with twin leather
//    chairs, banker lamp, legal brief stacks, law books, and brass microphone
// -----------------------------------------------------------------------------

func crtrBuildCounselTable(bs *crtrBuilderSet, w, d, h float64, rng *crtrRNG) {
	hw := w * 0.5
	tableD := min(d*0.58, 0.96)
	tableZ := d*0.5 - tableD*0.5 - 0.04
	topY := 0.76
	apronY0 := 0.18

	// Beveled overhanging wooden tabletop with leather writing blotter inset.
	bs.woodTrim.AddBox(-hw, topY-0.055, tableZ-tableD*0.5, hw, topY, tableZ+tableD*0.5)
	bs.woodPanel.AddBox(-hw+0.04, topY-0.085, tableZ-tableD*0.46, hw-0.04, topY-0.055, tableZ+tableD*0.46)
	bs.leather.AddBox(-hw+0.26, topY, tableZ-tableD*0.30, hw-0.26, topY+0.008, tableZ+tableD*0.26)

	// Recessed paneled modesty apron along front and sides.
	bs.woodPanel.AddBox(-hw+0.08, apronY0, tableZ+tableD*0.5-0.10, hw-0.08, topY-0.085, tableZ+tableD*0.5-0.04)
	crtrAddCofferFacade(bs, -hw+0.10, hw-0.10, apronY0, topY-0.085, tableZ+tableD*0.5-0.04, 3, false)
	bs.woodPanel.AddBox(-hw+0.06, apronY0+0.16, tableZ-tableD*0.42, -hw+0.12, topY-0.085, tableZ+tableD*0.42)
	bs.woodPanel.AddBox(hw-0.12, apronY0+0.16, tableZ-tableD*0.42, hw-0.06, topY-0.085, tableZ+tableD*0.42)

	// Four fluted corner legs with brass foot ferrules and brass corner brackets.
	lx := hw - 0.12
	lz0 := tableZ - tableD*0.5 + 0.10
	lz1 := tableZ + tableD*0.5 - 0.10
	for _, sx := range []float64{-lx, lx} {
		for _, sz := range []float64{lz0, lz1} {
			bs.brass.AddBox(sx-0.042, 0, sz-0.042, sx+0.042, 0.065, sz+0.042)
			bs.woodTrim.AddBox(sx-0.040, 0.065, sz-0.040, sx+0.040, topY-0.055, sz+0.040)
			bs.brass.AddBox(sx-0.046, topY-0.11, sz-0.046, sx+0.046, topY-0.06, sz+0.046)
		}
	}

	// Desktop props: green banker's lamp, brass microphone, legal briefs & law books.
	crtrAddBankerLamp(bs, -hw+0.28, topY, tableZ+0.18, -0.35)
	crtrAddMicrophone(bs, 0.0, topY, tableZ+0.20, 0.0)
	crtrAddLegalPaperStack(bs, -0.34, topY+0.008, tableZ-0.06, rng.RangeF(-0.10, 0.10), false, rng)
	crtrAddLegalPaperStack(bs, 0.44, topY+0.008, tableZ-0.04, rng.RangeF(-0.10, 0.10), true, rng)

	// Pair of tufted leather counsel chairs tucked behind the table.
	chairZ := tableZ - tableD*0.5 - 0.24
	crtrAddCourtChair(bs, -hw*0.46, 0, chairZ, rng.RangeF(-0.14, 0.08), false)
	crtrAddCourtChair(bs, hw*0.46, 0, chairZ, rng.RangeF(-0.08, 0.14), false)
}

// -----------------------------------------------------------------------------
// 5. gallery-pew: classic courtroom spectator bench with scrolled end-standards,
//    tufted seat cushion runner, angled backrest, brass placard, and aisle light
// -----------------------------------------------------------------------------

func crtrBuildGalleryPew(bs *crtrBuilderSet, w, d, h float64, rng *crtrRNG) {
	hw, hd := w*0.5, d*0.5
	seatY := 0.46
	backTopY := h

	// Heavy scrolled & stepped wooden end-standards at -X and +X.
	for _, sx := range []float64{-1, 1} {
		ex := sx * (hw - 0.055)
		// Molded plinth foot resting flush on y = 0.
		bs.woodTrim.AddBox(ex-0.055, 0, -hd, ex+0.055, 0.065, hd)
		// Lower side standard panel.
		bs.woodPanel.AddBox(ex-0.042, 0.065, -hd+0.04, ex+0.042, seatY+0.16, hd-0.05)
		// Swept upper backrest standard.
		bs.woodPanel.AddBox(ex-0.042, seatY+0.16, -hd+0.02, ex+0.042, backTopY-0.05, -0.02)
		// Carved armrest scroll cap.
		bs.woodTrim.AddBox(ex-0.052, seatY+0.15, -0.06, ex+0.052, seatY+0.21, hd-0.02)
		bs.woodTrim.AddCylinderBetween([3]float64{ex - 0.048, seatY + 0.16, hd - 0.04}, [3]float64{ex + 0.048, seatY + 0.16, hd - 0.04}, 0.042, 0.042, 10, true, true)
		// Brass row-number placard on outer face of end-standard.
		outX := ex + sx*0.044
		bs.brass.AddBox(outX-0.006, seatY+0.24, -0.18, outX+0.006, seatY+0.34, -0.06)
	}

	// Subtle warm brass aisle step-light on the right outer standard.
	ax := hw - 0.005
	bs.brass.AddBox(ax-0.01, 0.14, hd-0.22, ax+0.032, 0.24, hd-0.08)
	bs.lampBulb.AddBox(ax+0.015, 0.155, hd-0.20, ax+0.036, 0.225, hd-0.10)

	// Center intermediate leg support for wide pews.
	bs.woodTrim.AddBox(-0.04, 0, -hd+0.10, 0.04, seatY-0.02, hd-0.12)

	// Contoured wooden seat plank and tufted burgundy leather cushion runner.
	bs.woodPanel.AddBox(-hw+0.08, seatY-0.045, -0.14, hw-0.08, seatY, hd-0.06)
	bs.woodTrim.AddBox(-hw+0.08, seatY-0.055, hd-0.08, hw-0.08, seatY+0.005, hd-0.03)
	bs.leather.AddBox(-hw+0.11, seatY, -0.10, hw-0.11, seatY+0.055, hd-0.09)

	// Tufting seam ribs & brass tack accents along cushion runner.
	tufts := 5
	for i := range tufts {
		tx := -hw + 0.34 + float64(i)*(w-0.68)/float64(tufts-1)
		bs.brass.AddSphere([3]float64{tx, seatY + 0.054, 0.10}, 0.008, 0.005, 0.008, 5, 6)
	}

	// Angled paneled wooden backrest with molded crest rail and brass accent trim.
	bs.woodPanel.AddOrientedBox([3]float64{0, 0.5*(seatY+backTopY) + 0.02, -0.22}, [3]float64{w - 0.16, backTopY - seatY - 0.06, 0.048}, -0.14, 0, 0)
	bs.woodTrim.AddBox(-hw+0.04, backTopY-0.065, -hd+0.02, hw-0.04, backTopY, -0.19)
	bs.brass.AddBox(-hw+0.14, backTopY-0.022, -0.20, hw-0.14, backTopY+0.008, -0.18)

	// Under-seat stretcher beam and folded court program / paper on seat.
	bs.woodTrim.AddBox(-hw+0.08, 0.16, -0.12, hw-0.08, 0.21, -0.06)
	if rng.Unit() > 0.25 {
		crtrAddLegalPaperStack(bs, rng.RangeF(-hw*0.45, hw*0.45), seatY+0.055, 0.10, rng.RangeF(-0.22, 0.22), false, rng)
	}
}

// -----------------------------------------------------------------------------
// 6. gavel-lectern: orator's attorney podium with fluted paneled column,
//    slanted reading desk, brass microphones, gavel & block, and reading light
// -----------------------------------------------------------------------------

func crtrBuildGavelLectern(bs *crtrBuilderSet, w, d, h float64, rng *crtrRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := 0.12

	// Stepped mahogany plinth base with brushed brass kickplate.
	bs.woodTrim.AddBox(-hw, 0, -hd, hw, plinthH*0.55, hd)
	bs.brass.AddBox(-hw+0.03, 0.008, hd-0.005, hw-0.03, plinthH*0.50, hd+0.008)
	bs.woodPanel.AddBox(-hw+0.07, plinthH*0.55, -hd+0.07, hw-0.07, plinthH, hd-0.07)

	// Fluted paneled pedestal body.
	colW := w * 0.68
	colD := d * 0.60
	deskY := h - 0.28
	bs.woodPanel.AddBox(-colW*0.5, plinthH, -colD*0.5, colW*0.5, deskY, colD*0.5)
	crtrAddCofferFacade(bs, -colW*0.48, colW*0.48, plinthH, deskY, colD*0.5, 1, false)

	// Front brass & marble judicial emblem medallion on pedestal.
	bs.marble.AddCylinderBetween([3]float64{0, plinthH + (deskY-plinthH)*0.58, colD*0.5 + 0.01}, [3]float64{0, plinthH + (deskY-plinthH)*0.58, colD*0.5 + 0.045}, 0.11, 0.10, 16, true, true)
	bs.brass.AddTorus([3]float64{0, plinthH + (deskY-plinthH)*0.58, colD*0.5 + 0.044}, 0.108, 0.010, 16, 6, math.Pi*0.5, 0, 0)

	// Molded upper capital and angled reading desk surface.
	bs.woodTrim.AddBox(-hw+0.03, deskY-0.04, -hd+0.04, hw-0.03, deskY+0.02, hd-0.04)
	bs.woodPanel.AddOrientedBox([3]float64{0, deskY + 0.08, 0.0}, [3]float64{w - 0.04, 0.045, d - 0.06}, 0.22, 0, 0)
	// Side cheeks and brass book-stop lip along lower reading edge.
	bs.woodTrim.AddBox(-hw+0.02, deskY+0.02, -hd+0.05, -hw+0.07, deskY+0.15, hd-0.06)
	bs.woodTrim.AddBox(hw-0.07, deskY+0.02, -hd+0.05, hw-0.02, deskY+0.15, hd-0.06)
	bs.brass.AddBox(-hw+0.07, deskY+0.03, -hd+0.05, hw-0.07, deskY+0.075, -hd+0.085)

	// Folded legal brief resting on the slanted reading desk.
	bs.paper.AddOrientedBox([3]float64{-0.06, deskY + 0.11, -0.02}, [3]float64{0.28, 0.012, 0.34}, 0.22, rng.RangeF(-0.05, 0.05), 0)
	bs.paper.AddOrientedBox([3]float64{0.12, deskY + 0.115, 0.02}, [3]float64{0.24, 0.010, 0.30}, 0.22, rng.RangeF(-0.07, 0.07), 0)

	// Ceremonial gavel & sounding block on the lectern's upper-right flat ledge.
	bs.woodTrim.AddBox(0.14, deskY+0.12, hd-0.24, hw-0.06, deskY+0.15, hd-0.06)
	crtrAddGavelAndBlock(bs, 0.25, deskY+0.15, hd-0.15, -0.35)

	// Twin brass gooseneck microphones rising from the top crest.
	crtrAddMicrophone(bs, -0.22, deskY+0.14, hd-0.14, 0.18)
	crtrAddMicrophone(bs, 0.05, deskY+0.14, hd-0.14, -0.14)

	// Compact brass-and-green-glass reading lamp bar with glowing warm bulb.
	bs.brass.AddCylinderBetween([3]float64{-0.18, deskY + 0.14, hd - 0.10}, [3]float64{-0.18, deskY + 0.25, hd - 0.12}, 0.008, 0.008, 8, true, true)
	bs.brass.AddCylinderBetween([3]float64{0.10, deskY + 0.14, hd - 0.10}, [3]float64{0.10, deskY + 0.25, hd - 0.12}, 0.008, 0.008, 8, true, true)
	bs.glass.AddOrientedBox([3]float64{-0.04, deskY + 0.265, hd - 0.14}, [3]float64{0.32, 0.036, 0.064}, 0.30, 0, 0)
	bs.lampBulb.AddOrientedBox([3]float64{-0.04, deskY + 0.248, hd - 0.145}, [3]float64{0.26, 0.018, 0.028}, 0.30, 0, 0)
}

// -----------------------------------------------------------------------------
// 7. scales-seal: ceremonial marble court seal medallion & 3D brass scales of
//    justice mounted on a pedimented mahogany plaque with flanking sconces
// -----------------------------------------------------------------------------

func crtrBuildScalesSeal(bs *crtrBuilderSet, w, d, h float64, rng *crtrRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := 0.24

	// Stepped marble & mahogany display pedestal resting flush on y = 0.
	bs.woodTrim.AddBox(-hw*0.78, 0, -hd, hw*0.78, 0.10, hd)
	bs.marble.AddBox(-hw*0.70, 0.10, -hd+0.06, hw*0.70, plinthH, hd-0.06)
	bs.brass.AddBox(-hw*0.72, 0.095, hd-0.06, hw*0.72, 0.115, hd-0.03)

	// Tall paneled mahogany backing plaque with flanking fluted columns and pediment.
	plaqueW := w * 0.82
	plaqueHW := plaqueW * 0.5
	plaqueY1 := h - 0.24
	plaqueZ0 := -hd + 0.10
	plaqueZ1 := 0.02
	bs.woodPanel.AddBox(-plaqueHW, plinthH, plaqueZ0, plaqueHW, plaqueY1, plaqueZ1)

	// Flanking fluted columns with brass capitals and bases.
	for _, sx := range []float64{-1, 1} {
		cx := sx * (plaqueHW - 0.10)
		bs.brass.AddBox(cx-0.08, plinthH, plaqueZ0+0.04, cx+0.08, plinthH+0.08, plaqueZ1+0.09)
		bs.woodTrim.AddCylinder(cx, plinthH+0.08, plaqueZ1+0.01, 0.056, 0.050, plaqueY1-plinthH-0.16, 12, true, true)
		bs.brass.AddBox(cx-0.08, plaqueY1-0.08, plaqueZ0+0.04, cx+0.08, plaqueY1, plaqueZ1+0.09)
	}

	// Molded entablature cornice and classical triangular pediment.
	bs.woodTrim.AddBox(-plaqueHW-0.08, plaqueY1, plaqueZ0-0.02, plaqueHW+0.08, plaqueY1+0.09, plaqueZ1+0.12)
	pedBaseY := plaqueY1 + 0.09
	pedPeakY := h
	bs.woodTrim.AddOrientedBox([3]float64{-plaqueHW * 0.50, 0.5 * (pedBaseY + pedPeakY), 0.5 * (plaqueZ0 + plaqueZ1 + 0.08)}, [3]float64{plaqueHW * 1.06, 0.06, 0.18}, 0, 0, 0.20)
	bs.woodTrim.AddOrientedBox([3]float64{plaqueHW * 0.50, 0.5 * (pedBaseY + pedPeakY), 0.5 * (plaqueZ0 + plaqueZ1 + 0.08)}, [3]float64{plaqueHW * 1.06, 0.06, 0.18}, 0, 0, -0.20)
	bs.brass.AddSphere([3]float64{0, pedPeakY - 0.01, plaqueZ1 + 0.04}, 0.045, 0.055, 0.045, 8, 10)

	// Large circular cream-marble court seal medallion with ornate brass laurel ring.
	sealY := plinthH + (plaqueY1-plinthH)*0.52
	sealR := min(plaqueW*0.33, (plaqueY1-plinthH)*0.36)
	bs.marble.AddCylinderBetween([3]float64{0, sealY, plaqueZ1}, [3]float64{0, sealY, plaqueZ1 + 0.075}, sealR, sealR*0.97, 28, true, true)
	bs.brass.AddTorus([3]float64{0, sealY, plaqueZ1 + 0.072}, sealR*0.98, 0.026, 28, 8, math.Pi*0.5, 0, 0)
	bs.brass.AddTorus([3]float64{0, sealY, plaqueZ1 + 0.078}, sealR*0.80, 0.010, 24, 6, math.Pi*0.5, 0, 0)

	// Twelve radial brass star studs around the seal perimeter.
	for i := range 12 {
		ang := 2.0 * math.Pi * float64(i) / 12.0
		sx := math.Cos(ang) * sealR * 0.89
		sy := sealY + math.Sin(ang)*sealR*0.89
		bs.brass.AddSphere([3]float64{sx, sy, plaqueZ1 + 0.082}, 0.014, 0.014, 0.010, 5, 6)
	}

	// Sculpted 3D brass Scales of Justice mounted proud of the marble seal.
	sz := plaqueZ1 + 0.13
	scaleH := sealR * 1.12
	pillarY0 := sealY - scaleH*0.48
	pillarY1 := sealY + scaleH*0.42
	// Pedestal & central balance column.
	bs.brass.AddCylinder(0, pillarY0, sz, 0.085, 0.055, 0.045, 12, true, true)
	bs.brass.AddCylinder(0, pillarY0+0.045, sz, 0.022, 0.018, pillarY1-pillarY0-0.045, 10, true, true)
	bs.brass.AddSphere([3]float64{0, pillarY1 + 0.02, sz}, 0.032, 0.036, 0.032, 8, 10)

	// Balanced cross-beam with slight seed-based micro-tilt.
	tilt := rng.RangeF(-0.04, 0.04)
	beamHalf := sealR * 0.54
	leftTip := [3]float64{-beamHalf * math.Cos(tilt), pillarY1 - 0.02 - beamHalf*math.Sin(tilt), sz}
	rightTip := [3]float64{beamHalf * math.Cos(tilt), pillarY1 - 0.02 + beamHalf*math.Sin(tilt), sz}
	bs.brass.AddCylinderBetween(leftTip, rightTip, 0.014, 0.014, 10, true, true)
	bs.brass.AddSphere(leftTip, 0.020, 0.020, 0.020, 6, 8)
	bs.brass.AddSphere(rightTip, 0.020, 0.020, 0.020, 6, 8)

	// Twin suspended brass weighing pans with 3 suspension chains each.
	for _, tip := range [][3]float64{leftTip, rightTip} {
		panY := tip[1] - sealR*0.48
		panR := sealR * 0.22
		for c := range 3 {
			ang := 2.0*math.Pi*float64(c)/3.0 + math.Pi*0.16
			px := tip[0] + math.Cos(ang)*panR*0.88
			pz := tip[2] + math.Sin(ang)*panR*0.88
			bs.brass.AddCylinderBetween(tip, [3]float64{px, panY + 0.012, pz}, 0.004, 0.004, 6, true, true)
		}
		bs.brass.AddCylinder(tip[0], panY-0.016, tip[2], panR*0.65, panR, 0.028, 14, true, true)
	}

	// Flanking twin brass-and-green-glass wall sconces with warm emissive bulbs.
	for _, sx := range []float64{-1, 1} {
		wx := sx * (plaqueHW + 0.08)
		wy := sealY + 0.06
		bs.brass.AddBox(wx-0.035, wy-0.10, plaqueZ1-0.02, wx+0.035, wy+0.10, plaqueZ1+0.025)
		bs.brass.AddCylinderBetween([3]float64{wx, wy, plaqueZ1 + 0.02}, [3]float64{wx, wy + 0.04, plaqueZ1 + 0.14}, 0.012, 0.010, 8, true, true)
		bs.glass.AddCylinder(wx, wy+0.04, plaqueZ1+0.14, 0.042, 0.068, 0.12, 12, false, false)
		bs.lampBulb.AddSphere([3]float64{wx, wy + 0.09, plaqueZ1 + 0.14}, 0.026, 0.036, 0.026, 6, 8)
	}
}

// -----------------------------------------------------------------------------
// 8. courtroom-hall: complete assembled classic courtroom vignette combining
//    judge bench, scales seal, witness stand, jury box, counsel tables, gavel
//    lectern, bar rail gate, and spectator gallery pews
// -----------------------------------------------------------------------------

func crtrBuildCourtroomHall(bs *crtrBuilderSet, w, d, h float64, rng *crtrRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.16

	// Woven-carpeted courtroom floor deck with cream marble border inlay.
	bs.carpet.AddBox(-hw, 0, -hd, hw, floorH, hd)
	bs.marble.AddBox(-hw, floorH-0.005, -hd, hw, floorH+0.008, -hd+0.52)
	bs.marble.AddBox(-hw, floorH-0.005, hd-0.52, hw, floorH+0.008, hd)
	bs.marble.AddBox(-hw, floorH-0.005, -hd, -hw+0.52, floorH+0.008, hd)
	bs.marble.AddBox(hw-0.52, floorH-0.005, -hd, hw, floorH+0.008, hd)
	// Center aisle marble runner stripes leading from gallery to well.
	bs.marble.AddBox(-0.88, floorH-0.004, 1.45, -0.78, floorH+0.008, hd-0.45)
	bs.marble.AddBox(0.78, floorH-0.004, 1.45, 0.88, floorH+0.008, hd-0.45)

	// Grand paneled rear architectural wainscot wall with tall fluted pilasters & cornice.
	backZ := -hd + 0.24
	bs.woodPanel.AddBox(-hw+0.10, floorH, backZ-0.14, hw-0.10, h-0.22, backZ+0.08)
	crtrAddCofferFacade(bs, -hw+0.24, hw-0.24, floorH, floorH+1.65, backZ+0.08, 6, false)
	pilasters := 7
	for i := range pilasters {
		px := -hw + 0.34 + (w-0.68)*float64(i)/float64(pilasters-1)
		bs.woodTrim.AddBox(px-0.09, floorH, backZ+0.06, px+0.09, h-0.24, backZ+0.24)
		bs.brass.AddBox(px-0.11, h-0.36, backZ+0.06, px+0.11, h-0.24, backZ+0.27)
	}
	// Entablature cornice hood and warm recessed ceiling cove light.
	bs.woodTrim.AddBox(-hw+0.06, h-0.24, backZ-0.14, hw-0.06, h, backZ+0.78)
	bs.lampBulb.AddBox(-hw+0.80, h-0.27, backZ+0.44, hw-0.80, h-0.22, backZ+0.56)

	// 1. Ceremonial marble court seal & scales of justice mounted high on the rear focal wall.
	var seal crtrBuilderSet
	crtrBuildScalesSeal(&seal, 2.1, 0.56, 2.25, rng)
	crtrAppendSet(bs, &seal, [3]float64{0, floorH + 1.68, backZ + 0.24}, 0, 0, 0, 0.96)

	// 2. Elevated judge's bench centered in front of the rear focal wall.
	var bench crtrBuilderSet
	crtrBuildJudgeBench(&bench, 3.6, 2.1, 1.75, rng)
	crtrAppendSet(bs, &bench, [3]float64{0, floorH, -hd + 1.85}, 0, 0, 0, 1.0)

	// 3. Witness stand positioned to the right (+X) of the judge's bench.
	var witness crtrBuilderSet
	crtrBuildWitnessStand(&witness, 1.65, 1.50, 1.45, rng)
	crtrAppendSet(bs, &witness, [3]float64{2.95, floorH, -hd + 2.35}, 0, -0.18, 0, 0.96)

	// 4. Two-tier jury box along the left (-X) flank facing inward toward the well.
	var jury crtrBuilderSet
	crtrBuildJuryBox(&jury, 3.8, 2.0, 1.55, rng)
	crtrAppendSet(bs, &jury, [3]float64{-hw + 1.55, floorH, -0.45}, 0, math.Pi*0.5, 0, 0.95)

	// 5. Twin prosecution & defense counsel tables facing the bench.
	var tableL crtrBuilderSet
	crtrBuildCounselTable(&tableL, 2.3, 1.65, 1.15, rng)
	crtrAppendSet(bs, &tableL, [3]float64{-1.65, floorH, 0.45}, 0, math.Pi, 0, 0.95)

	var tableR crtrBuilderSet
	crtrBuildCounselTable(&tableR, 2.3, 1.65, 1.15, rng)
	crtrAppendSet(bs, &tableR, [3]float64{2.05, floorH, 0.45}, 0, math.Pi, 0, 0.95)

	// 6. Attorney gavel lectern centered between the counsel tables facing the judge.
	var lectern crtrBuilderSet
	crtrBuildGavelLectern(&lectern, 0.92, 0.78, 1.38, rng)
	crtrAppendSet(bs, &lectern, [3]float64{0.20, floorH, -0.55}, 0, math.Pi, 0, 0.96)

	// 7. Classic turned-baluster courtroom bar railing dividing well from gallery.
	barZ := 2.05
	barY := floorH + 0.92
	for _, seg := range [][2]float64{{-hw + 0.55, -0.82}, {0.82, hw - 0.55}} {
		x0, x1 := seg[0], seg[1]
		bs.woodTrim.AddBox(x0, floorH, barZ-0.06, x1, floorH+0.12, barZ+0.06)
		bs.woodTrim.AddBox(x0, barY-0.06, barZ-0.07, x1, barY, barZ+0.07)
		bs.brass.AddCylinderBetween([3]float64{x0 + 0.08, barY + 0.065, barZ}, [3]float64{x1 - 0.08, barY + 0.065, barZ}, 0.015, 0.015, 10, true, true)
		// End newel posts with brass ball finials.
		for _, nx := range []float64{x0 + 0.05, x1 - 0.05} {
			bs.woodTrim.AddBox(nx-0.07, floorH, barZ-0.08, nx+0.07, barY+0.08, barZ+0.08)
			bs.brass.AddSphere([3]float64{nx, barY + 0.13, barZ}, 0.048, 0.052, 0.048, 8, 10)
		}
		// Turned wooden balusters.
		balusters := 10
		for bIdx := 1; bIdx < balusters; bIdx++ {
			bx := x0 + 0.16 + (x1-x0-0.32)*float64(bIdx)/float64(balusters)
			bs.woodPanel.AddCylinder(bx, floorH+0.12, barZ, 0.022, 0.018, barY-floorH-0.18, 8, true, true)
		}
	}

	// 8. Four spectator gallery pews (2 rows x 2 sides) behind the bar railing.
	for _, rowZ := range []float64{3.25, 4.45} {
		for _, sideX := range []float64{-2.65, 2.65} {
			var pew crtrBuilderSet
			crtrBuildGalleryPew(&pew, 2.8, 0.78, 1.02, rng)
			crtrAppendSet(bs, &pew, [3]float64{sideX, floorH, rowZ}, 0, math.Pi, 0, 0.96)
		}
	}
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with courtroom architectural lighting
// -----------------------------------------------------------------------------

// BuildCourtroomSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// courtroom GLB asset under style-matched judicial hall lighting.
func BuildCourtroomSceneDoc(glbRelPath string, report CourtroomReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(3.2, radius*2.45)

	az := 0.48
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.25, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := crtrLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := crtrResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = crtrResolveStyle(DefaultCourtroomStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillInt
	expVal := float32(1.05)
	fogMaxOp := float32(0.35)

	modelID := "courtroom_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    crtrRoundF32(camX),
			Y:    crtrRoundF32(camY),
			PosZ: crtrRoundF32(camZ),
			RotX: crtrRoundF32(camPitch),
			RotY: crtrRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "hall_key",
			Name: "Courtroom Skylight Key",
			X:    crtrRoundF32(cx - dist*0.65),
			Y:    crtrRoundF32(cy + dist*1.12),
			PosZ: crtrRoundF32(cz + dist*0.58),
			RotX: -0.62,
			RotY: -0.64,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "lamp_fill",
			Name: "Banker Lamp Warm Fill",
			X:    crtrRoundF32(cx + spanX*0.72),
			Y:    crtrRoundF32(max(2.0, spanY*0.85)),
			PosZ: crtrRoundF32(cz + spanZ*0.55),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     crtrRoundF32(max(16.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Courtroom " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Courtroom - " + report.Type,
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

// BuildCourtroomSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated courtroom asset.
func BuildCourtroomSceneYAML(glbRelPath string, report CourtroomReport) ([]byte, error) {
	doc := BuildCourtroomSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate courtroom scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode courtroom scene: %w", err)
	}
	return raw, nil
}

func crtrLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(crtrClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func crtrRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
