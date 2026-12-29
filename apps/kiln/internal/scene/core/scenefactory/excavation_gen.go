package scenefactory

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

// Supported procedural archaeological excavation and field camp prop presets for BuildExcavation.
const (
	ExcavationTypeGridTrench       = "grid-trench"
	ExcavationTypeSiftingScreen    = "sifting-screen"
	ExcavationTypeFieldTent        = "field-tent"
	ExcavationTypeArtifactTable    = "artifact-table"
	ExcavationTypeShadeCanopy      = "shade-canopy"
	ExcavationTypeCrateStack       = "crate-stack"
	ExcavationTypeFloodlightTripod = "floodlight-tripod"
	ExcavationTypeDigSite          = "dig-site"
)

// Supported material and lighting styles for BuildExcavation.
const (
	ExcavationStyleSaharaSand    = "sahara-sand"
	ExcavationStyleBadlandsOchre = "badlands-ochre"
	ExcavationStyleJungleClay    = "jungle-clay"
	ExcavationStyleTundraShale   = "tundra-shale"
)

// Defaults for procedural archaeological excavation asset generation.
const (
	DefaultExcavationType  = ExcavationTypeGridTrench
	DefaultExcavationStyle = ExcavationStyleSaharaSand
	DefaultExcavationSeed  = int64(1)
)

// ExcavationTypes returns all 8 supported excavation prop presets in canonical order.
func ExcavationTypes() []string {
	return []string{
		ExcavationTypeGridTrench,
		ExcavationTypeSiftingScreen,
		ExcavationTypeFieldTent,
		ExcavationTypeArtifactTable,
		ExcavationTypeShadeCanopy,
		ExcavationTypeCrateStack,
		ExcavationTypeFloodlightTripod,
		ExcavationTypeDigSite,
	}
}

// ExcavationStyles returns all 4 supported excavation styles in canonical order.
func ExcavationStyles() []string {
	return []string{
		ExcavationStyleSaharaSand,
		ExcavationStyleBadlandsOchre,
		ExcavationStyleJungleClay,
		ExcavationStyleTundraShale,
	}
}

// ExcavationOptions configures procedural archaeological dig site and field camp
// prop generation. Generated assets rest flush on y = 0 with deterministic geometry,
// clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type ExcavationOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// ExcavationReport summarizes a generated procedural excavation prop asset.
type ExcavationReport struct {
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

type excvDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func excvDefaultDims(preset string) (excvDefaults, bool) {
	switch preset {
	case ExcavationTypeGridTrench:
		return excvDefaults{Width: 3.40, Depth: 2.80, Height: 1.05}, true
	case ExcavationTypeSiftingScreen:
		return excvDefaults{Width: 1.45, Depth: 1.15, Height: 1.35}, true
	case ExcavationTypeFieldTent:
		return excvDefaults{Width: 3.20, Depth: 3.80, Height: 2.45}, true
	case ExcavationTypeArtifactTable:
		return excvDefaults{Width: 1.95, Depth: 0.95, Height: 1.45}, true
	case ExcavationTypeShadeCanopy:
		return excvDefaults{Width: 4.20, Depth: 3.60, Height: 2.75}, true
	case ExcavationTypeCrateStack:
		return excvDefaults{Width: 1.75, Depth: 1.35, Height: 1.45}, true
	case ExcavationTypeFloodlightTripod:
		return excvDefaults{Width: 1.10, Depth: 1.10, Height: 2.35}, true
	case ExcavationTypeDigSite:
		return excvDefaults{Width: 10.60, Depth: 8.80, Height: 3.20}, true
	default:
		return excvDefaults{}, false
	}
}

type excvStyleSpec struct {
	canvasRGB     [3]float32
	pineRGB       [3]float32
	meshRGB       [3]float32
	earthRGB      [3]float32
	boneRGB       [3]float32
	stoneRGB      [3]float32
	stencilRGB    [3]float32
	aluminumRGB   [3]float32
	twineRGB      [3]float32
	lightRGB      [3]float32
	lightGain     float32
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

func excvResolveStyle(name string) (string, excvStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultExcavationStyle
	}
	switch s {
	case ExcavationStyleSaharaSand:
		return s, excvStyleSpec{
			canvasRGB:     [3]float32{0.89, 0.83, 0.70},
			pineRGB:       [3]float32{0.64, 0.49, 0.31},
			meshRGB:       [3]float32{0.52, 0.50, 0.46},
			earthRGB:      [3]float32{0.76, 0.62, 0.41},
			boneRGB:       [3]float32{0.92, 0.87, 0.76},
			stoneRGB:      [3]float32{0.68, 0.58, 0.44},
			stencilRGB:    [3]float32{0.22, 0.18, 0.14},
			aluminumRGB:   [3]float32{0.72, 0.71, 0.67},
			twineRGB:      [3]float32{0.93, 0.89, 0.79},
			lightRGB:      [3]float32{0.98, 0.99, 1.00},
			lightGain:     4.6,
			skyZenith:     "#3b6fa3",
			skyHorizon:    "#e8cfa4",
			skyGround:     "#9e7f54",
			fogColor:      "#d9be92",
			keyHex:        "#fff3d6",
			fillHex:       "#ffcf91",
			ambientHex:    "#9e896c",
			keyIntensity:  2.75,
			fillIntensity: 1.15,
			ambientInt:    0.50,
			iblInt:        0.62,
			fogDensity:    0.0022,
		}, nil
	case ExcavationStyleBadlandsOchre:
		return s, excvStyleSpec{
			canvasRGB:     [3]float32{0.82, 0.72, 0.57},
			pineRGB:       [3]float32{0.54, 0.37, 0.24},
			meshRGB:       [3]float32{0.45, 0.41, 0.38},
			earthRGB:      [3]float32{0.64, 0.34, 0.21},
			boneRGB:       [3]float32{0.90, 0.84, 0.72},
			stoneRGB:      [3]float32{0.56, 0.38, 0.29},
			stencilRGB:    [3]float32{0.20, 0.14, 0.11},
			aluminumRGB:   [3]float32{0.68, 0.63, 0.56},
			twineRGB:      [3]float32{0.88, 0.80, 0.66},
			lightRGB:      [3]float32{1.00, 0.96, 0.88},
			lightGain:     4.8,
			skyZenith:     "#2e4566",
			skyHorizon:    "#d48a5c",
			skyGround:     "#75412b",
			fogColor:      "#b8734d",
			keyHex:        "#ffe1b8",
			fillHex:       "#f09e67",
			ambientHex:    "#805642",
			keyIntensity:  2.55,
			fillIntensity: 1.10,
			ambientInt:    0.46,
			iblInt:        0.56,
			fogDensity:    0.0026,
		}, nil
	case ExcavationStyleJungleClay:
		return s, excvStyleSpec{
			canvasRGB:     [3]float32{0.56, 0.58, 0.42},
			pineRGB:       [3]float32{0.40, 0.30, 0.20},
			meshRGB:       [3]float32{0.38, 0.40, 0.37},
			earthRGB:      [3]float32{0.38, 0.25, 0.16},
			boneRGB:       [3]float32{0.84, 0.80, 0.68},
			stoneRGB:      [3]float32{0.46, 0.48, 0.42},
			stencilRGB:    [3]float32{0.15, 0.16, 0.12},
			aluminumRGB:   [3]float32{0.58, 0.61, 0.56},
			twineRGB:      [3]float32{0.82, 0.78, 0.64},
			lightRGB:      [3]float32{0.94, 0.99, 0.96},
			lightGain:     5.0,
			skyZenith:     "#1e3b30",
			skyHorizon:    "#6e8a74",
			skyGround:     "#2b261c",
			fogColor:      "#5a7360",
			keyHex:        "#f2fae8",
			fillHex:       "#98c4a2",
			ambientHex:    "#4a5e4d",
			keyIntensity:  2.35,
			fillIntensity: 1.05,
			ambientInt:    0.44,
			iblInt:        0.54,
			fogDensity:    0.0034,
		}, nil
	case ExcavationStyleTundraShale:
		return s, excvStyleSpec{
			canvasRGB:     [3]float32{0.78, 0.80, 0.82},
			pineRGB:       [3]float32{0.52, 0.48, 0.44},
			meshRGB:       [3]float32{0.48, 0.51, 0.55},
			earthRGB:      [3]float32{0.34, 0.36, 0.39},
			boneRGB:       [3]float32{0.88, 0.87, 0.82},
			stoneRGB:      [3]float32{0.42, 0.45, 0.50},
			stencilRGB:    [3]float32{0.14, 0.17, 0.21},
			aluminumRGB:   [3]float32{0.76, 0.79, 0.83},
			twineRGB:      [3]float32{0.89, 0.91, 0.93},
			lightRGB:      [3]float32{0.92, 0.97, 1.00},
			lightGain:     5.2,
			skyZenith:     "#2c3b4c",
			skyHorizon:    "#98aab8",
			skyGround:     "#3b4047",
			fogColor:      "#8394a3",
			keyHex:        "#e8f2ff",
			fillHex:       "#a8c4db",
			ambientHex:    "#5c6a78",
			keyIntensity:  2.40,
			fillIntensity: 1.20,
			ambientInt:    0.48,
			iblInt:        0.58,
			fogDensity:    0.0028,
		}, nil
	default:
		return "", excvStyleSpec{}, fmt.Errorf("scene: unsupported excavation style %q (want one of: %s)", name, strings.Join(ExcavationStyles(), ", "))
	}
}

type excvResolvedOpts struct {
	preset  string
	style   string
	palette excvStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims excvDefaults
	seed    int64
}

func excvIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func excvResolveOptions(opts ExcavationOptions) (excvResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultExcavationType
	}
	defs, ok := excvDefaultDims(preset)
	if !ok {
		return excvResolvedOpts{}, fmt.Errorf("scene: unsupported excavation type %q (want one of: %s)", opts.Type, strings.Join(ExcavationTypes(), ", "))
	}

	styleName, pal, err := excvResolveStyle(opts.Style)
	if err != nil {
		return excvResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !excvIsPosFinite(w) {
		return excvResolvedOpts{}, fmt.Errorf("scene: excavation width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !excvIsPosFinite(d) {
		return excvResolvedOpts{}, fmt.Errorf("scene: excavation depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !excvIsPosFinite(h) {
		return excvResolvedOpts{}, fmt.Errorf("scene: excavation height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultExcavationSeed
	}

	return excvResolvedOpts{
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

// excvRNG is a deterministic xorshift64* PRNG for excavation prop generation.
type excvRNG struct {
	state uint64
}

func excvNewRNG(seed int64) *excvRNG {
	s := uint64(seed) ^ 0x4558435644494731
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &excvRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *excvRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *excvRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *excvRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// excvMeshBuilder accumulates geometry for one PBR material slot.
type excvMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type excvBuilderSet struct {
	canvas     excvMeshBuilder
	pine       excvMeshBuilder
	wireMesh   excvMeshBuilder
	earth      excvMeshBuilder
	bone       excvMeshBuilder
	stone      excvMeshBuilder
	stencil    excvMeshBuilder
	aluminum   excvMeshBuilder
	twine      excvMeshBuilder
	floodlight excvMeshBuilder
}

func (bs *excvBuilderSet) AllBuilders() []*excvMeshBuilder {
	return []*excvMeshBuilder{
		&bs.canvas,
		&bs.pine,
		&bs.wireMesh,
		&bs.earth,
		&bs.bone,
		&bs.stone,
		&bs.stencil,
		&bs.aluminum,
		&bs.twine,
		&bs.floodlight,
	}
}

func excvClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func excvVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func excvVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func excvVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func excvVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func excvVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func excvVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func excvVecNorm(a [3]float64) [3]float64 {
	l := excvVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func excvToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func excvRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func excvPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *excvMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := excvVecSub(c, a)
	ac := excvVecSub(d, a)
	cr := excvVecCross(ab, ac)
	if excvVecLen(cr) < 1e-12 {
		return
	}
	n := excvVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := excvToVec3(n)
	b.Pos = append(b.Pos, excvToVec3(a), excvToVec3(c), excvToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		excvPlanarUV(a, n, uvScale),
		excvPlanarUV(c, n, uvScale),
		excvPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *excvMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := excvVecSub(c, a)
	ad := excvVecSub(e, a)
	cr := excvVecCross(ab, ad)
	if excvVecLen(cr) < 1e-12 {
		cr = excvVecCross(excvVecSub(d, c), excvVecSub(e, c))
		if excvVecLen(cr) < 1e-12 {
			return
		}
	}
	n := excvVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := excvToVec3(n)
	b.Pos = append(b.Pos, excvToVec3(a), excvToVec3(c), excvToVec3(d), excvToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		excvPlanarUV(a, n, uvScale),
		excvPlanarUV(c, n, uvScale),
		excvPlanarUV(d, n, uvScale),
		excvPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *excvMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *excvMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return excvVecAdd(center, excvRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *excvMeshBuilder) AddBeamBetween(a, c [3]float64, w, h float64) {
	dir := excvVecSub(c, a)
	length := excvVecLen(dir)
	if length < 1e-6 {
		return
	}
	fwd := excvVecScale(dir, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(excvVecDot(fwd, up)) > 0.96 {
		up = [3]float64{1, 0, 0}
	}
	right := excvVecNorm(excvVecCross(fwd, up))
	orthoUp := excvVecNorm(excvVecCross(right, fwd))

	hw, hh := w*0.5, h*0.5
	pt := func(base [3]float64, sx, sy float64) [3]float64 {
		return excvVecAdd(base, excvVecAdd(excvVecScale(right, sx), excvVecScale(orthoUp, sy)))
	}
	a0 := pt(a, -hw, -hh)
	a1 := pt(a, hw, -hh)
	a2 := pt(a, hw, hh)
	a3 := pt(a, -hw, hh)
	b0 := pt(c, -hw, -hh)
	b1 := pt(c, hw, -hh)
	b2 := pt(c, hw, hh)
	b3 := pt(c, -hw, hh)

	b.AddQuad(a0, a1, b1, b0, 1.0)
	b.AddQuad(a1, a2, b2, b1, 1.0)
	b.AddQuad(a2, a3, b3, b2, 1.0)
	b.AddQuad(a3, a0, b0, b3, 1.0)
	b.AddQuad(a3, a2, a1, a0, 1.0)
	b.AddQuad(b0, b1, b2, b3, 1.0)
}

func (b *excvMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

		n0 := excvVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := excvVecNorm([3]float64{c1 * nr, ny, s1 * nr})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		v0 := float32(0)
		v1 := float32(height)

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, excvToVec3(p00), excvToVec3(p01), excvToVec3(p11), excvToVec3(p10))
			b.Nrm = append(b.Nrm, excvToVec3(n0), excvToVec3(n0), excvToVec3(n1), excvToVec3(n1))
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

func (b *excvMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	dir := excvVecSub(c, a)
	length := excvVecLen(dir)
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := excvVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(excvVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := excvVecNorm(excvVecCross(ref, axis))
	vAxis := excvVecNorm(excvVecCross(axis, uAxis))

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
		return excvVecAdd(base, excvVecAdd(excvVecScale(uAxis, r*ca), excvVecScale(vAxis, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := excvVecAdd(excvVecScale(uAxis, ca*nr), excvVecScale(vAxis, sa*nr))
		return excvVecNorm(excvVecAdd(radial, excvVecScale(axis, na)))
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
			b.Pos = append(b.Pos, excvToVec3(p00), excvToVec3(p10), excvToVec3(p11), excvToVec3(p01))
			b.Nrm = append(b.Nrm, excvToVec3(n0), excvToVec3(n1), excvToVec3(n1), excvToVec3(n0))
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

func (b *excvMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return excvVecNorm([3]float64{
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
				b.Pos = append(b.Pos, excvToVec3(p00), excvToVec3(p01), excvToVec3(p11), excvToVec3(p10))
				b.Nrm = append(b.Nrm,
					excvToVec3(nrm(phi0, th0)),
					excvToVec3(nrm(phi0, th1)),
					excvToVec3(nrm(phi1, th1)),
					excvToVec3(nrm(phi1, th0)),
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

func (b *excvMeshBuilder) addMound(cx, y0, cz, rx, ry, rz float64, rings, segs int, rng *excvRNG) {
	if rings < 2 || segs < 5 {
		return
	}
	grid := make([][][3]float64, rings+1)
	for r := 0; r <= rings; r++ {
		t := float64(r) / float64(rings)
		radScale := 1.0 - t
		y := y0 + ry*math.Sin(t*math.Pi*0.5)
		grid[r] = make([][3]float64, segs)
		for s := range segs {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			jitter := 1.0
			if r > 0 && r < rings {
				jitter = 0.90 + 0.20*rng.Unit()
			}
			px := cx + math.Cos(ang)*rx*radScale*jitter
			pz := cz + math.Sin(ang)*rz*radScale*jitter
			py := y
			if r == rings {
				px, pz = cx, cz
			}
			grid[r][s] = [3]float64{px, py, pz}
		}
	}
	for r := 0; r < rings; r++ {
		for s := range segs {
			ns := (s + 1) % segs
			p00 := grid[r][s]
			p10 := grid[r][ns]
			p11 := grid[r+1][ns]
			p01 := grid[r+1][s]
			if r == rings-1 {
				b.AddTri(p00, p01, p10, 1.0)
			} else {
				b.AddQuad(p00, p01, p11, p10, 1.0)
			}
		}
	}
}

func (b *excvMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := excvVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = excvToVec3(n)
		}
	}
}

func (b *excvMeshBuilder) InternalAppendFrom(src *excvMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := excvVecAdd(offset, excvRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := excvVecNorm(excvRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, excvToVec3(pr))
		b.Nrm = append(b.Nrm, excvToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func excvAppendSet(dst, src *excvBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func excvSetBoundsY(bs *excvBuilderSet) (float64, float64) {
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
// Shared excavation sub-prop helpers (stakes, fossil bones, crates, work lamps)
// -----------------------------------------------------------------------------

// excvAddSurveyStake adds a sharpened weathered pine stake driven into the ground.
func excvAddSurveyStake(bs *excvBuilderSet, x, y0, z, height, tiltX, tiltZ float64) {
	top := [3]float64{x + tiltX, y0 + height, z + tiltZ}
	bot := [3]float64{x, y0, z}
	bs.pine.AddCylinderBetween(bot, top, 0.022, 0.020, 6, true, true)
	// High-visibility painted stencil band near the top of the stake.
	bandBot := [3]float64{x + tiltX*0.76, y0 + height*0.76, z + tiltZ*0.76}
	bandTop := [3]float64{x + tiltX*0.92, y0 + height*0.92, z + tiltZ*0.92}
	bs.stencil.AddCylinderBetween(bandBot, bandTop, 0.023, 0.023, 6, false, false)
}

// excvAddFossilBone builds a stylized fossilized femur / rib / vertebra cluster.
func excvAddFossilBone(bs *excvBuilderSet, center [3]float64, length, radius, yaw float64) {
	half := length * 0.45
	dx := math.Cos(yaw) * half
	dz := math.Sin(yaw) * half
	a := [3]float64{center[0] - dx, center[1], center[2] - dz}
	c := [3]float64{center[0] + dx, center[1], center[2] + dz}
	bs.bone.AddCylinderBetween(a, c, radius*0.78, radius*0.82, 8, true, true)
	// Dual condyle epiphyses at each bone end.
	perpX := -math.Sin(yaw) * radius * 0.72
	perpZ := math.Cos(yaw) * radius * 0.72
	for _, end := range [][3]float64{a, c} {
		bs.bone.AddSphere([3]float64{end[0] + perpX, end[1], end[2] + perpZ}, radius*1.15, radius*0.95, radius*1.15, 5, 8)
		bs.bone.AddSphere([3]float64{end[0] - perpX, end[1], end[2] - perpZ}, radius*1.15, radius*0.95, radius*1.15, 5, 8)
	}
}

// excvAddStoneRelic builds a carved archaeological stone tablet or pottery vessel fragment.
func excvAddStoneRelic(bs *excvBuilderSet, center [3]float64, w, h, d, yaw float64) {
	bs.stone.AddOrientedBox(center, [3]float64{w, h, d}, 0, yaw, 0)
	// Recessed glyph band along the upper face.
	top := [3]float64{center[0], center[1] + h*0.52, center[2]}
	bs.stencil.AddOrientedBox(top, [3]float64{w * 0.68, h * 0.10, d * 0.68}, 0, yaw, 0)
}

// excvAddCompactWorkLamp builds a portable caged LED work floodlight with emissive lens.
func excvAddCompactWorkLamp(bs *excvBuilderSet, cx, y0, cz, yaw float64) {
	// Compact tubular aluminum sled stand.
	bs.aluminum.AddOrientedBox([3]float64{cx, y0 + 0.015, cz}, [3]float64{0.24, 0.025, 0.20}, 0, yaw, 0)
	bs.aluminum.AddCylinder(cx, y0+0.02, cz, 0.014, 0.014, 0.16, 8, true, true)
	// Pivoted die-cast floodlight housing.
	headY := y0 + 0.21
	bs.aluminum.AddOrientedBox([3]float64{cx, headY, cz}, [3]float64{0.20, 0.14, 0.09}, -0.18, yaw, 0)
	// Glowing bright-white floodlight face offset slightly forward along local +Z.
	fwd := excvRotEuler([3]float64{0, 0, 0.048}, -0.18, yaw, 0)
	bs.floodlight.AddOrientedBox(excvVecAdd([3]float64{cx, headY, cz}, fwd), [3]float64{0.16, 0.10, 0.016}, -0.18, yaw, 0)
	// Protective wire cage rim.
	cage := excvRotEuler([3]float64{0, 0, 0.056}, -0.18, yaw, 0)
	bs.wireMesh.AddOrientedBox(excvVecAdd([3]float64{cx, headY, cz}, cage), [3]float64{0.18, 0.12, 0.008}, -0.18, yaw, 0)
}

// excvAddCrate builds a single stenciled wooden artifact shipping crate with battens and clasps.
func excvAddCrate(bs *excvBuilderSet, cx, y0, cz, w, h, d, yaw float64, openLid bool) {
	pt := func(lx, ly, lz float64) [3]float64 {
		return excvVecAdd([3]float64{cx, y0, cz}, excvRotEuler([3]float64{lx, ly, lz}, 0, yaw, 0))
	}
	wallT := 0.032
	if openLid {
		// Hollow box sides + bottom so specimens can rest visibly inside.
		bs.pine.AddOrientedBox(pt(0, wallT*0.5, 0), [3]float64{w, wallT, d}, 0, yaw, 0)
		bs.pine.AddOrientedBox(pt(0, h*0.5, d*0.5-wallT*0.5), [3]float64{w, h, wallT}, 0, yaw, 0)
		bs.pine.AddOrientedBox(pt(0, h*0.5, -d*0.5+wallT*0.5), [3]float64{w, h, wallT}, 0, yaw, 0)
		bs.pine.AddOrientedBox(pt(-w*0.5+wallT*0.5, h*0.5, 0), [3]float64{wallT, h, d - wallT*2}, 0, yaw, 0)
		bs.pine.AddOrientedBox(pt(w*0.5-wallT*0.5, h*0.5, 0), [3]float64{wallT, h, d - wallT*2}, 0, yaw, 0)
		// Canvas packing cloth lining inside the open crate.
		bs.canvas.AddOrientedBox(pt(0, h*0.42, 0), [3]float64{w - wallT*2.4, h * 0.45, d - wallT*2.4}, 0, yaw, 0)
		// Propped lid leaning across the rear edge.
		bs.pine.AddOrientedBox(pt(0, h+0.05, -d*0.32), [3]float64{w * 0.96, 0.03, d * 0.72}, 0.55, yaw, 0)
	} else {
		bs.pine.AddOrientedBox(pt(0, h*0.5, 0), [3]float64{w, h, d}, 0, yaw, 0)
	}

	// Perimeter reinforcing battens (top & bottom rims + corner posts).
	batten := 0.038
	for _, sy := range []float64{batten * 0.5, h - batten*0.5} {
		bs.pine.AddOrientedBox(pt(0, sy, d*0.5+0.008), [3]float64{w + 0.02, batten, 0.022}, 0, yaw, 0)
		bs.pine.AddOrientedBox(pt(0, sy, -d*0.5-0.008), [3]float64{w + 0.02, batten, 0.022}, 0, yaw, 0)
		bs.pine.AddOrientedBox(pt(w*0.5+0.008, sy, 0), [3]float64{0.022, batten, d + 0.02}, 0, yaw, 0)
		bs.pine.AddOrientedBox(pt(-w*0.5-0.008, sy, 0), [3]float64{0.022, batten, d + 0.02}, 0, yaw, 0)
	}
	for _, sx := range []float64{-w*0.5 + batten*0.5, w*0.5 - batten*0.5} {
		for _, sz := range []float64{-d*0.5 - 0.008, d*0.5 + 0.008} {
			bs.pine.AddOrientedBox(pt(sx, h*0.5, sz), [3]float64{batten, h, 0.022}, 0, yaw, 0)
		}
	}

	// Stenciled catalog stripes & dark metal corner clasps.
	bs.stencil.AddOrientedBox(pt(0, h*0.52, d*0.5+0.012), [3]float64{w * 0.56, h * 0.22, 0.008}, 0, yaw, 0)
	bs.stencil.AddOrientedBox(pt(0, h*0.52, -d*0.5-0.012), [3]float64{w * 0.56, h * 0.22, 0.008}, 0, yaw, 0)
	for _, sx := range []float64{-w * 0.28, w * 0.28} {
		bs.aluminum.AddOrientedBox(pt(sx, h-0.04, d*0.5+0.018), [3]float64{0.042, 0.068, 0.014}, 0, yaw, 0)
	}
}

// -----------------------------------------------------------------------------
// BuildExcavation main entrypoint
// -----------------------------------------------------------------------------

// BuildExcavation generates a deterministic procedural archaeological dig site
// or field camp prop asset aligned flush to y = 0 with clean UVs, outward unit
// normals, tangents, and multi-material PBR slots.
func BuildExcavation(opts ExcavationOptions) (*scenemodel.Built, ExcavationReport, error) {
	norm, err := excvResolveOptions(opts)
	if err != nil {
		return nil, ExcavationReport{}, err
	}

	rng := excvNewRNG(norm.seed)
	var bs excvBuilderSet

	switch norm.preset {
	case ExcavationTypeGridTrench:
		excvBuildGridTrench(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ExcavationTypeSiftingScreen:
		excvBuildSiftingScreen(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ExcavationTypeFieldTent:
		excvBuildFieldTent(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ExcavationTypeArtifactTable:
		excvBuildArtifactTable(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ExcavationTypeShadeCanopy:
		excvBuildShadeCanopy(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ExcavationTypeCrateStack:
		excvBuildCrateStack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ExcavationTypeFloodlightTripod:
		excvBuildFloodlightTripod(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ExcavationTypeDigSite:
		excvBuildDigSite(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := excvSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type excvSlot struct {
		name        string
		builder     *excvMeshBuilder
		color       math3d.Vec4
		roughness   float32
		metallic    float32
		emissive    math3d.Vec3
		doubleSided bool
	}

	slots := []excvSlot{
		{
			name:        "canvas_tarp",
			builder:     &bs.canvas,
			color:       math3d.Vec4{X: pal.canvasRGB[0], Y: pal.canvasRGB[1], Z: pal.canvasRGB[2], W: 1.0},
			roughness:   0.86,
			metallic:    0.00,
			doubleSided: true,
		},
		{
			name:      "weathered_pine",
			builder:   &bs.pine,
			color:     math3d.Vec4{X: pal.pineRGB[0], Y: pal.pineRGB[1], Z: pal.pineRGB[2], W: 1.0},
			roughness: 0.78,
			metallic:  0.02,
		},
		{
			name:        "wire_mesh",
			builder:     &bs.wireMesh,
			color:       math3d.Vec4{X: pal.meshRGB[0], Y: pal.meshRGB[1], Z: pal.meshRGB[2], W: 1.0},
			roughness:   0.42,
			metallic:    0.72,
			doubleSided: true,
		},
		{
			name:      "excavation_earth",
			builder:   &bs.earth,
			color:     math3d.Vec4{X: pal.earthRGB[0], Y: pal.earthRGB[1], Z: pal.earthRGB[2], W: 1.0},
			roughness: 0.94,
			metallic:  0.00,
		},
		{
			name:      "fossil_bone",
			builder:   &bs.bone,
			color:     math3d.Vec4{X: pal.boneRGB[0], Y: pal.boneRGB[1], Z: pal.boneRGB[2], W: 1.0},
			roughness: 0.58,
			metallic:  0.02,
		},
		{
			name:      "stone_relic",
			builder:   &bs.stone,
			color:     math3d.Vec4{X: pal.stoneRGB[0], Y: pal.stoneRGB[1], Z: pal.stoneRGB[2], W: 1.0},
			roughness: 0.76,
			metallic:  0.04,
		},
		{
			name:      "crate_stencil",
			builder:   &bs.stencil,
			color:     math3d.Vec4{X: pal.stencilRGB[0], Y: pal.stencilRGB[1], Z: pal.stencilRGB[2], W: 1.0},
			roughness: 0.68,
			metallic:  0.16,
		},
		{
			name:      "aluminum_frame",
			builder:   &bs.aluminum,
			color:     math3d.Vec4{X: pal.aluminumRGB[0], Y: pal.aluminumRGB[1], Z: pal.aluminumRGB[2], W: 1.0},
			roughness: 0.34,
			metallic:  0.68,
		},
		{
			name:      "grid_twine",
			builder:   &bs.twine,
			color:     math3d.Vec4{X: pal.twineRGB[0], Y: pal.twineRGB[1], Z: pal.twineRGB[2], W: 1.0},
			roughness: 0.85,
			metallic:  0.00,
		},
		{
			name:      "work_floodlight",
			builder:   &bs.floodlight,
			color:     math3d.Vec4{X: pal.lightRGB[0], Y: pal.lightRGB[1], Z: pal.lightRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.lightRGB[0] * pal.lightGain,
				Y: pal.lightRGB[1] * pal.lightGain,
				Z: pal.lightRGB[2] * pal.lightGain,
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
			return nil, ExcavationReport{}, fmt.Errorf("scene: excavation %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, ExcavationReport{}, fmt.Errorf("scene: excavation %q produced no geometry", norm.preset)
	}

	nodeName := "excavation_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, ExcavationReport{}, err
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

	report := ExcavationReport{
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
// Preset 1: grid-trench (archaeological stepped trench with survey grid & fossils)
// -----------------------------------------------------------------------------

func excvBuildGridTrench(bs *excvBuilderSet, w, d, h float64, rng *excvRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.14
	bermH := 0.42
	rimW := 0.36

	// Excavated trench floor slab and surrounding raised earth berms forming a recessed pit.
	bs.earth.AddBox(-hw, 0, -hd, hw, floorH, hd)
	bs.earth.AddBox(-hw, floorH, -hd, hw, bermH, -hd+rimW)
	bs.earth.AddBox(-hw, floorH, hd-rimW, hw, bermH, hd)
	bs.earth.AddBox(-hw, floorH, -hd+rimW, -hw+rimW, bermH, hd-rimW)
	bs.earth.AddBox(hw-rimW, floorH, -hd+rimW, hw, bermH, hd-rimW)

	// Inner stepped excavation bench along the rear and left trench walls.
	stepH := floorH + (bermH-floorH)*0.48
	bs.earth.AddBox(-hw+rimW, floorH, -hd+rimW, hw-rimW, stepH, -hd+rimW+0.26)
	bs.earth.AddBox(-hw+rimW, floorH, -hd+rimW+0.26, -hw+rimW+0.24, stepH, hd-rimW)

	// Timber shoring planks bracing the inner trench walls.
	bs.pine.AddBox(-hw+rimW-0.02, floorH+0.02, -hd+rimW-0.02, hw-rimW+0.02, bermH-0.04, -hd+rimW+0.02)
	bs.pine.AddBox(-hw+rimW-0.02, floorH+0.02, hd-rimW-0.02, hw-rimW+0.02, bermH-0.04, hd-rimW+0.02)
	// Wooden duckboard plank laid along the front rim for kneeling excavators.
	bs.pine.AddBox(-hw*0.65, bermH, hd-rimW+0.06, hw*0.65, bermH+0.035, hd-0.06)

	// Spoil dirt piles along the outer corners.
	bs.earth.addMound(-hw+0.32, bermH-0.02, -hd+0.22, 0.34, 0.22+rng.RangeF(0, 0.08), 0.26, 4, 10, rng)
	bs.earth.addMound(hw-0.30, bermH-0.02, -hd+0.24, 0.30, 0.18+rng.RangeF(0, 0.08), 0.24, 4, 10, rng)

	// Perimeter weathered pine survey stakes and taut grid twine lines (3x2 grid).
	stakeH := max(0.55, h-bermH+0.08)
	cols := 4
	rows := 3
	gridX0, gridX1 := -hw+rimW*0.55, hw-rimW*0.55
	gridZ0, gridZ1 := -hd+rimW*0.55, hd-rimW*0.55
	lineY := bermH + stakeH*0.68

	for ix := range cols {
		tx := float64(ix) / float64(cols-1)
		x := gridX0 + tx*(gridX1-gridX0)
		excvAddSurveyStake(bs, x, bermH-0.06, gridZ0, stakeH, rng.RangeF(-0.02, 0.02), rng.RangeF(-0.02, 0.02))
		excvAddSurveyStake(bs, x, bermH-0.06, gridZ1, stakeH, rng.RangeF(-0.02, 0.02), rng.RangeF(-0.02, 0.02))
		bs.twine.AddCylinderBetween([3]float64{x, lineY, gridZ0}, [3]float64{x, lineY, gridZ1}, 0.005, 0.005, 5, false, false)
	}
	for iz := range rows {
		tz := float64(iz) / float64(rows-1)
		z := gridZ0 + tz*(gridZ1-gridZ0)
		if iz > 0 && iz < rows-1 {
			excvAddSurveyStake(bs, gridX0, bermH-0.06, z, stakeH, rng.RangeF(-0.02, 0.02), rng.RangeF(-0.02, 0.02))
			excvAddSurveyStake(bs, gridX1, bermH-0.06, z, stakeH, rng.RangeF(-0.02, 0.02), rng.RangeF(-0.02, 0.02))
		}
		bs.twine.AddCylinderBetween([3]float64{gridX0, lineY, z}, [3]float64{gridX1, lineY, z}, 0.005, 0.005, 5, false, false)
	}

	// Partially exposed fossil skeleton (ribs + femur + vertebrae) & carved stone relics on trench floor.
	excvAddFossilBone(bs, [3]float64{-0.22 + rng.RangeF(-0.08, 0.08), floorH + 0.035, 0.08 + rng.RangeF(-0.06, 0.06)}, 0.72, 0.042, 0.32+rng.RangeF(-0.15, 0.15))
	excvAddFossilBone(bs, [3]float64{0.35 + rng.RangeF(-0.06, 0.06), floorH + 0.030, -0.10 + rng.RangeF(-0.06, 0.06)}, 0.56, 0.034, -0.48+rng.RangeF(-0.15, 0.15))
	for i := range 5 {
		rx := -0.45 + float64(i)*0.16
		rz := 0.32 + math.Sin(float64(i)*0.7)*0.08
		bs.bone.AddOrientedBox([3]float64{rx, floorH + 0.028, rz}, [3]float64{0.055, 0.045, 0.24}, 0.12, 0.25+float64(i)*0.08, 0)
	}
	excvAddStoneRelic(bs, [3]float64{0.58, floorH + 0.06, 0.34}, 0.36, 0.12, 0.26, 0.42+rng.RangeF(-0.2, 0.2))
	excvAddStoneRelic(bs, [3]float64{-0.68, floorH + 0.05, -0.22}, 0.28, 0.10, 0.24, -0.35)

	// Hand trowel & field brush resting on the inner step.
	bs.aluminum.AddOrientedBox([3]float64{0.18, stepH + 0.015, -hd + rimW + 0.14}, [3]float64{0.16, 0.012, 0.075}, 0, 0.35, 0)
	bs.pine.AddCylinderBetween([3]float64{0.26, stepH + 0.022, -hd + rimW + 0.17}, [3]float64{0.38, stepH + 0.026, -hd + rimW + 0.22}, 0.014, 0.012, 6, true, true)

	// Compact portable work floodlight perched on the corner berm illuminating the fossils.
	excvAddCompactWorkLamp(bs, hw-0.22, bermH, hd-0.22, -math.Pi*0.75)
}

// -----------------------------------------------------------------------------
// Preset 2: sifting-screen (angled shaker sifter frame with wire mesh & spoil pile)
// -----------------------------------------------------------------------------

func excvBuildSiftingScreen(bs *excvBuilderSet, w, d, h float64, rng *excvRNG) {
	hw, hd := w*0.5, d*0.5
	legBaseY := 0.0
	boxY := h * 0.68
	tilt := -0.14 + rng.RangeF(-0.04, 0.04)

	// Sifted conical dirt mound directly beneath the shaker screen.
	bs.earth.addMound(0, 0, 0.04, hw*0.66, h*0.28+rng.RangeF(0, 0.06), hd*0.56, 5, 14, rng)

	// Four splayed A-frame pine support legs with cross-braces and stretcher rails.
	legX := hw * 0.68
	legZ := hd * 0.66
	topX := hw * 0.56
	topZ := hd * 0.44
	corners := [][4]float64{
		{-legX, -legZ, -topX, -topZ},
		{legX, -legZ, topX, -topZ},
		{-legX, legZ, -topX, topZ},
		{legX, legZ, topX, topZ},
	}
	for _, c := range corners {
		bs.pine.AddBeamBetween([3]float64{c[0], legBaseY, c[1]}, [3]float64{c[2], boxY, c[3]}, 0.055, 0.055)
	}
	// Side and rear cross-braces.
	braceY := boxY * 0.44
	bs.pine.AddBeamBetween([3]float64{-legX * 0.90, braceY, -legZ * 0.86}, [3]float64{-legX * 0.90, braceY, legZ * 0.86}, 0.04, 0.05)
	bs.pine.AddBeamBetween([3]float64{legX * 0.90, braceY, -legZ * 0.86}, [3]float64{legX * 0.90, braceY, legZ * 0.86}, 0.04, 0.05)
	bs.pine.AddBeamBetween([3]float64{-legX * 0.90, braceY, -legZ * 0.86}, [3]float64{legX * 0.90, braceY, -legZ * 0.86}, 0.04, 0.05)

	// Rectangular pine sifter box frame with extended carry handles.
	frameW := w * 0.82
	frameD := d * 0.72
	frameH := 0.16
	wallT := 0.036
	pt := func(lx, ly, lz float64) [3]float64 {
		return excvVecAdd([3]float64{0, boxY, 0}, excvRotEuler([3]float64{lx, ly, lz}, tilt, 0, 0))
	}
	bs.pine.AddOrientedBox(pt(0, frameH*0.5, frameD*0.5-wallT*0.5), [3]float64{frameW, frameH, wallT}, tilt, 0, 0)
	bs.pine.AddOrientedBox(pt(0, frameH*0.5, -frameD*0.5+wallT*0.5), [3]float64{frameW, frameH, wallT}, tilt, 0, 0)
	bs.pine.AddOrientedBox(pt(-frameW*0.5+wallT*0.5, frameH*0.5, 0), [3]float64{wallT, frameH, frameD - wallT*2}, tilt, 0, 0)
	bs.pine.AddOrientedBox(pt(frameW*0.5-wallT*0.5, frameH*0.5, 0), [3]float64{wallT, frameH, frameD - wallT*2}, tilt, 0, 0)

	// Extended side shaker handles (left & right).
	for _, sx := range []float64{-frameW*0.5 - 0.14, frameW*0.5 + 0.14} {
		for _, sz := range []float64{-frameD * 0.30, frameD * 0.30} {
			bs.pine.AddOrientedBox(pt(sx, frameH*0.55, sz), [3]float64{0.28, 0.038, 0.042}, tilt, 0, 0)
		}
	}

	// Woven wire mesh screen grid inside the frame.
	innerW := frameW - wallT*2.0
	innerD := frameD - wallT*2.0
	meshY := 0.032
	barsX := 11
	barsZ := 8
	for ix := range barsX {
		tx := -0.5 + float64(ix)/float64(barsX-1)
		x := tx * innerW
		bs.wireMesh.AddBeamBetween(pt(x, meshY, -innerD*0.5), pt(x, meshY, innerD*0.5), 0.008, 0.008)
	}
	for iz := range barsZ {
		tz := -0.5 + float64(iz)/float64(barsZ-1)
		z := tz * innerD
		bs.wireMesh.AddBeamBetween(pt(-innerW*0.5, meshY, z), pt(innerW*0.5, meshY, z), 0.008, 0.008)
	}

	// Caught fossil bone fragment and carved stone shard resting on the wire screen.
	excvAddFossilBone(bs, pt(-0.14+rng.RangeF(-0.05, 0.05), meshY+0.025, 0.04), 0.24, 0.020, 0.45)
	excvAddStoneRelic(bs, pt(0.18+rng.RangeF(-0.04, 0.04), meshY+0.028, -0.06), 0.16, 0.045, 0.14, -0.30)

	// Stenciled specimen bucket / tray beside the leg and clamp-on work light on the top rail.
	from := len(bs.aluminum.Idx)
	bs.aluminum.AddCylinder(hw*0.55, 0, hd*0.32, 0.13, 0.16, 0.28, 12, true, false)
	authorwinding.Thicken(&bs.aluminum.Pos, &bs.aluminum.Nrm, &bs.aluminum.Uv, &bs.aluminum.Idx, from, 0.008)
	bs.stencil.AddBox(-frameW*0.24, boxY+0.02, frameD*0.5+0.01, frameW*0.24, boxY+0.10, frameD*0.5+0.022)
	excvAddCompactWorkLamp(bs, -frameW*0.34, boxY+frameH-0.02, -frameD*0.42, 0.25)
}

// -----------------------------------------------------------------------------
// Preset 3: field-tent (canvas A-frame expedition tent with poles, guy-lines & lantern)
// -----------------------------------------------------------------------------

func excvBuildFieldTent(bs *excvBuilderSet, w, d, h float64, rng *excvRNG) {
	hw, hd := w*0.5, d*0.5
	eaveH := h * 0.46
	ridgeH := h * 0.94
	wallX := hw * 0.80
	tentZ0, tentZ1 := -hd*0.84, hd*0.84

	// Weathered pine groundsheet pallet floor inside the tent.
	floorH := 0.07
	bs.pine.AddBox(-wallX+0.08, 0, tentZ0+0.08, wallX-0.08, floorH, tentZ1-0.08)

	// Painted aluminum ridge pole & upright A-frame support masts.
	bs.aluminum.AddCylinder(0, floorH, tentZ0+0.06, 0.022, 0.022, ridgeH-floorH+0.08, 10, true, true)
	bs.aluminum.AddCylinder(0, floorH, tentZ1-0.06, 0.022, 0.022, ridgeH-floorH+0.08, 10, true, true)
	bs.aluminum.AddCylinderBetween([3]float64{0, ridgeH, tentZ0 - 0.12}, [3]float64{0, ridgeH, tentZ1 + 0.12}, 0.020, 0.020, 10, true, true)
	for _, sx := range []float64{-wallX, wallX} {
		for _, sz := range []float64{tentZ0 + 0.06, 0, tentZ1 - 0.06} {
			bs.aluminum.AddCylinder(sx, 0, sz, 0.016, 0.016, eaveH, 8, true, true)
		}
	}

	// Sun-bleached canvas roof slopes (slightly sagged via mid-slope vertices) and side walls.
	roofSag := 0.05 + rng.RangeF(0, 0.03)
	midX := wallX * 0.52
	midY := (ridgeH+eaveH)*0.5 - roofSag
	// Left roof slope (2 panels).
	bs.canvas.AddQuad([3]float64{0, ridgeH, tentZ1}, [3]float64{0, ridgeH, tentZ0}, [3]float64{-midX, midY, tentZ0}, [3]float64{-midX, midY, tentZ1}, 0.5)
	bs.canvas.AddQuad([3]float64{-midX, midY, tentZ1}, [3]float64{-midX, midY, tentZ0}, [3]float64{-wallX - 0.08, eaveH - 0.04, tentZ0}, [3]float64{-wallX - 0.08, eaveH - 0.04, tentZ1}, 0.5)
	// Right roof slope (2 panels).
	bs.canvas.AddQuad([3]float64{0, ridgeH, tentZ0}, [3]float64{0, ridgeH, tentZ1}, [3]float64{midX, midY, tentZ1}, [3]float64{midX, midY, tentZ0}, 0.5)
	bs.canvas.AddQuad([3]float64{midX, midY, tentZ0}, [3]float64{midX, midY, tentZ1}, [3]float64{wallX + 0.08, eaveH - 0.04, tentZ1}, [3]float64{wallX + 0.08, eaveH - 0.04, tentZ0}, 0.5)

	// Left & right vertical canvas side walls.
	bs.canvas.AddQuad([3]float64{-wallX, 0.01, tentZ1}, [3]float64{-wallX, 0.01, tentZ0}, [3]float64{-wallX, eaveH, tentZ0}, [3]float64{-wallX, eaveH, tentZ1}, 0.5)
	bs.canvas.AddQuad([3]float64{wallX, 0.01, tentZ0}, [3]float64{wallX, 0.01, tentZ1}, [3]float64{wallX, eaveH, tentZ1}, [3]float64{wallX, eaveH, tentZ0}, 0.5)

	// Closed rear canvas gable wall.
	bs.canvas.AddQuad([3]float64{-wallX, 0.01, tentZ0}, [3]float64{wallX, 0.01, tentZ0}, [3]float64{wallX, eaveH, tentZ0}, [3]float64{-wallX, eaveH, tentZ0}, 0.5)
	bs.canvas.AddTri([3]float64{-wallX, eaveH, tentZ0}, [3]float64{wallX, eaveH, tentZ0}, [3]float64{0, ridgeH, tentZ0}, 0.5)

	// Front rolled-back canvas entrance flaps revealing the interior.
	bs.canvas.AddCylinder(-wallX+0.14, 0.04, tentZ1, 0.09, 0.08, eaveH+0.12, 10, true, true)
	bs.canvas.AddCylinder(wallX-0.14, 0.04, tentZ1, 0.09, 0.08, eaveH+0.12, 10, true, true)
	bs.canvas.AddTri([3]float64{-wallX, eaveH, tentZ1}, [3]float64{-wallX + 0.24, eaveH, tentZ1}, [3]float64{0, ridgeH, tentZ1}, 0.5)
	bs.canvas.AddTri([3]float64{wallX - 0.24, eaveH, tentZ1}, [3]float64{wallX, eaveH, tentZ1}, [3]float64{0, ridgeH, tentZ1}, 0.5)

	// Guy-lines and pine tent stakes anchored around the perimeter.
	for _, sx := range []float64{-1.0, 1.0} {
		for _, sz := range []float64{tentZ0 + 0.20, 0, tentZ1 - 0.20} {
			stakeX := sx * (hw - 0.08)
			excvAddSurveyStake(bs, stakeX, 0, sz, 0.28, sx*0.04, 0)
			bs.twine.AddCylinderBetween([3]float64{sx * (wallX + 0.05), eaveH - 0.02, sz}, [3]float64{stakeX, 0.18, sz}, 0.006, 0.006, 5, false, false)
		}
	}

	// Interior expedition cot + shipping crate + hanging glowing field lantern.
	bs.aluminum.AddBox(-wallX+0.24, floorH, -0.85, -wallX+0.92, floorH+0.36, 0.85)
	bs.canvas.AddBox(-wallX+0.22, floorH+0.36, -0.88, -wallX+0.94, floorH+0.44, 0.88)
	excvAddCrate(bs, wallX-0.52, floorH, -0.45, 0.64, 0.44, 0.52, -0.12+rng.RangeF(-0.08, 0.08), false)

	// Glowing hanging expedition lantern under the ridge pole.
	lanternY := ridgeH - 0.34
	bs.aluminum.AddCylinder(0, lanternY+0.12, 0.35, 0.006, 0.006, 0.22, 6, false, false)
	bs.aluminum.AddCylinder(0, lanternY+0.09, 0.35, 0.10, 0.04, 0.05, 12, true, true)
	bs.floodlight.AddCylinder(0, lanternY-0.06, 0.35, 0.065, 0.065, 0.15, 12, true, true)
	bs.wireMesh.AddCylinder(0, lanternY-0.07, 0.35, 0.075, 0.075, 0.16, 8, false, false)
}

// -----------------------------------------------------------------------------
// Preset 4: artifact-table (folding cataloging table with relics, notebook & lamp)
// -----------------------------------------------------------------------------

func excvBuildArtifactTable(bs *excvBuilderSet, w, d, h float64, rng *excvRNG) {
	hw, hd := w*0.5, d*0.5
	tableY := h * 0.58
	topT := 0.048

	// Painted aluminum folding X-frame legs and under-table cross-struts.
	legX := hw * 0.84
	legZ := hd * 0.78
	for _, sx := range []float64{-legX, legX} {
		bs.aluminum.AddCylinderBetween([3]float64{sx, 0, -legZ}, [3]float64{sx, tableY - topT, legZ}, 0.018, 0.018, 8, true, true)
		bs.aluminum.AddCylinderBetween([3]float64{sx, 0, legZ}, [3]float64{sx, tableY - topT, -legZ}, 0.018, 0.018, 8, true, true)
	}
	bs.aluminum.AddCylinderBetween([3]float64{-legX, tableY * 0.48, 0}, [3]float64{legX, tableY * 0.48, 0}, 0.015, 0.015, 8, true, true)
	bs.aluminum.AddBox(-legX-0.03, tableY-topT-0.03, -legZ-0.02, legX+0.03, tableY-topT, legZ+0.02)

	// Weathered pine slatted tabletop planks.
	planks := 5
	plankD := (d - 0.04) / float64(planks)
	for i := range planks {
		z0 := -hd + 0.02 + float64(i)*plankD
		bs.pine.AddBox(-hw, tableY-topT, z0, hw, tableY, z0+plankD-0.008)
	}

	// Lower wire-mesh drying shelf between the folding legs.
	shelfY := tableY * 0.32
	bs.wireMesh.AddBox(-legX+0.04, shelfY, -legZ*0.65, legX-0.04, shelfY+0.016, legZ*0.65)
	excvAddCrate(bs, -0.35, shelfY+0.016, 0, 0.46, 0.24, 0.34, 0.08, false)

	// Specimen trays, cataloged fossil bones, carved stone relics, and field notebook on top.
	bs.pine.AddBox(-hw+0.12, tableY, -hd+0.12, -0.18, tableY+0.045, hd-0.14)
	bs.canvas.AddBox(-hw+0.16, tableY+0.045, -hd+0.16, -0.22, tableY+0.056, hd-0.18)
	excvAddFossilBone(bs, [3]float64{-hw*0.56 + rng.RangeF(-0.04, 0.04), tableY + 0.085, -0.05}, 0.44, 0.028, 0.24+rng.RangeF(-0.15, 0.15))
	excvAddFossilBone(bs, [3]float64{-hw*0.52 + rng.RangeF(-0.04, 0.04), tableY + 0.080, 0.18}, 0.32, 0.022, -0.35)

	// Carved stone relics & dust-brushed pottery vessel in center-right zone.
	excvAddStoneRelic(bs, [3]float64{0.18, tableY + 0.075, -0.08}, 0.30, 0.15, 0.24, 0.18+rng.RangeF(-0.15, 0.15))
	bs.stone.AddCylinder(0.46, tableY, 0.12, 0.07, 0.11, 0.22, 12, true, true)
	bs.earth.addMound(0.02, tableY, 0.22, 0.10, 0.035, 0.09, 3, 8, rng)

	// Open parchment field catalog notebook & stencil ruler.
	bs.twine.AddOrientedBox([3]float64{hw - 0.30, tableY + 0.012, 0.16}, [3]float64{0.34, 0.018, 0.26}, 0, -0.22, 0)
	bs.stencil.AddOrientedBox([3]float64{hw - 0.30, tableY + 0.024, 0.16}, [3]float64{0.26, 0.005, 0.18}, 0, -0.22, 0)

	// Clamp-on telescoping aluminum work lamp arching over the rear tabletop.
	lampX := hw - 0.22
	lampZ := -hd + 0.10
	bs.aluminum.AddCylinder(lampX, tableY, lampZ, 0.018, 0.015, h-tableY-0.14, 8, true, true)
	bs.aluminum.AddCylinderBetween([3]float64{lampX, h - 0.14, lampZ}, [3]float64{lampX - 0.22, h - 0.06, lampZ + 0.28}, 0.014, 0.012, 8, true, true)
	bs.aluminum.AddOrientedBox([3]float64{lampX - 0.24, h - 0.08, lampZ + 0.30}, [3]float64{0.26, 0.07, 0.12}, 0.55, -0.25, 0)
	bs.floodlight.AddOrientedBox([3]float64{lampX - 0.24, h - 0.11, lampZ + 0.32}, [3]float64{0.22, 0.02, 0.09}, 0.55, -0.25, 0)
}

// -----------------------------------------------------------------------------
// Preset 5: shade-canopy (open-sided sun-shade canopy over an excavation workspace)
// -----------------------------------------------------------------------------

func excvBuildShadeCanopy(bs *excvBuilderSet, w, d, h float64, rng *excvRNG) {
	hw, hd := w*0.5, d*0.5
	poleX := hw * 0.86
	poleZ := hd * 0.84
	eaveH := h * 0.78
	peakH := h * 0.98

	// Four telescopic aluminum corner poles anchored by earth-filled sandbags & baseplates.
	for _, sx := range []float64{-poleX, poleX} {
		for _, sz := range []float64{-poleZ, poleZ} {
			bs.aluminum.AddBox(sx-0.08, 0, sz-0.08, sx+0.08, 0.025, sz+0.08)
			bs.aluminum.AddCylinder(sx, 0.025, sz, 0.028, 0.026, eaveH*0.52, 10, true, true)
			bs.aluminum.AddCylinder(sx, eaveH*0.52, sz, 0.022, 0.022, eaveH*0.48, 10, true, true)
			// Canvas sandbag counterweight draped over each pole foot.
			bs.canvas.AddSphere([3]float64{sx + 0.06, 0.07, sz}, 0.18, 0.075, 0.13, 5, 10)
			// Diagonal guy-rope to corner pine stake.
			stakeX := sx * 1.14
			stakeZ := sz * 1.14
			excvAddSurveyStake(bs, stakeX, 0, stakeZ, 0.30, sx*0.02, sz*0.02)
			bs.twine.AddCylinderBetween([3]float64{sx, eaveH - 0.04, sz}, [3]float64{stakeX, 0.20, stakeZ}, 0.006, 0.006, 5, false, false)
		}
	}

	// Perimeter scissor-truss aluminum eave beams and central pyramidal roof ribs.
	eavePairs := [][2][3]float64{
		{{-poleX, eaveH, -poleZ}, {poleX, eaveH, -poleZ}},
		{{poleX, eaveH, -poleZ}, {poleX, eaveH, poleZ}},
		{{poleX, eaveH, poleZ}, {-poleX, eaveH, poleZ}},
		{{-poleX, eaveH, poleZ}, {-poleX, eaveH, -poleZ}},
	}
	for _, p := range eavePairs {
		bs.aluminum.AddBeamBetween(p[0], p[1], 0.032, 0.042)
		loA := [3]float64{p[0][0], eaveH - 0.16, p[0][2]}
		loB := [3]float64{p[1][0], eaveH - 0.16, p[1][2]}
		bs.aluminum.AddBeamBetween(loA, loB, 0.022, 0.022)
		midTop := excvVecScale(excvVecAdd(p[0], p[1]), 0.5)
		bs.aluminum.AddBeamBetween(loA, midTop, 0.018, 0.018)
		bs.aluminum.AddBeamBetween(loB, midTop, 0.018, 0.018)
	}

	apex := [3]float64{0, peakH, 0}
	corners := [][3]float64{
		{-poleX - 0.06, eaveH, -poleZ - 0.06},
		{poleX + 0.06, eaveH, -poleZ - 0.06},
		{poleX + 0.06, eaveH, poleZ + 0.06},
		{-poleX - 0.06, eaveH, poleZ + 0.06},
	}
	for _, c := range corners {
		bs.aluminum.AddBeamBetween(c, apex, 0.024, 0.024)
	}

	// Sun-bleached canvas canopy roof slopes with subtle natural sag + hanging valance skirt.
	sag := 0.04 + rng.RangeF(0, 0.03)
	for i := range 4 {
		c0 := corners[i]
		c1 := corners[(i+1)%4]
		mid := excvVecScale(excvVecAdd(excvVecAdd(c0, c1), apex), 1.0/3.0)
		mid[1] -= sag
		bs.canvas.AddTri(c0, c1, mid, 0.45)
		bs.canvas.AddTri(c1, apex, mid, 0.45)
		bs.canvas.AddTri(apex, c0, mid, 0.45)
		// Hanging valance skirt around eaves.
		v0 := [3]float64{c0[0], eaveH - 0.22, c0[2]}
		v1 := [3]float64{c1[0], eaveH - 0.22, c1[2]}
		bs.canvas.AddQuad(v0, v1, c1, c0, 0.5)
	}

	// Suspended overhead work floodlight bar hanging under the canopy center.
	barY := eaveH - 0.06
	bs.aluminum.AddBeamBetween([3]float64{-poleX * 0.45, barY, 0}, [3]float64{poleX * 0.45, barY, 0}, 0.025, 0.025)
	for _, lx := range []float64{-poleX * 0.26, poleX * 0.26} {
		bs.aluminum.AddBox(lx-0.16, barY-0.06, -0.07, lx+0.16, barY, 0.07)
		bs.floodlight.AddBox(lx-0.14, barY-0.072, -0.055, lx+0.14, barY-0.058, 0.055)
		bs.wireMesh.AddBox(lx-0.15, barY-0.078, -0.06, lx+0.15, barY-0.072, 0.06)
	}
}

// -----------------------------------------------------------------------------
// Preset 6: crate-stack (clustered stenciled artifact crates with open specimen box)
// -----------------------------------------------------------------------------

func excvBuildCrateStack(bs *excvBuilderSet, w, d, h float64, rng *excvRNG) {
	// Wooden shipping pallet base on y = 0.
	palH := 0.11
	bs.pine.AddBox(-w*0.48, 0, -d*0.46, w*0.48, palH*0.55, -d*0.32)
	bs.pine.AddBox(-w*0.48, 0, -0.07, w*0.48, palH*0.55, 0.07)
	bs.pine.AddBox(-w*0.48, 0, d*0.32, w*0.48, palH*0.55, d*0.46)
	for i := range 6 {
		tx := -0.46 + float64(i)*0.184
		bs.pine.AddBox(w*tx, palH*0.55, -d*0.48, w*(tx+0.14), palH, d*0.48)
	}

	// Bottom tier: large closed artifact crate + medium crate beside it.
	c1H := h * 0.44
	c2H := h * 0.38
	yaw1 := rng.RangeF(-0.08, 0.08)
	yaw2 := rng.RangeF(-0.14, 0.14)
	excvAddCrate(bs, -w*0.18, palH, -d*0.04, w*0.54, c1H, d*0.72, yaw1, false)
	excvAddCrate(bs, w*0.28, palH, d*0.06, w*0.34, c2H, d*0.64, yaw2, false)

	// Upper tier: half-open specimen crate revealing packed fossil bone & carved stone relic.
	topY := palH + c1H
	topH := h * 0.34
	topYaw := rng.RangeF(-0.22, 0.22)
	excvAddCrate(bs, -w*0.14, topY, -d*0.02, w*0.46, topH, d*0.56, topYaw, true)
	excvAddFossilBone(bs, [3]float64{-w * 0.18, topY + topH*0.72, 0.02}, 0.46, 0.032, topYaw+0.32)
	excvAddStoneRelic(bs, [3]float64{-w * 0.04, topY + topH*0.74, -0.06}, 0.22, 0.14, 0.18, topYaw-0.25)

	// Field manifest clipboard & compact work lamp resting on the medium crate.
	bs.twine.AddOrientedBox([3]float64{w * 0.28, palH + c2H + 0.012, d * 0.12}, [3]float64{0.24, 0.015, 0.32}, 0, yaw2+0.28, 0)
	bs.stencil.AddOrientedBox([3]float64{w * 0.28, palH + c2H + 0.022, d * 0.12}, [3]float64{0.18, 0.005, 0.22}, 0, yaw2+0.28, 0)
	excvAddCompactWorkLamp(bs, w*0.26, palH+c2H, -d*0.14, -0.35)
}

// -----------------------------------------------------------------------------
// Preset 7: floodlight-tripod (telescoping aluminum tripod with dual bright-white floodlights)
// -----------------------------------------------------------------------------

func excvBuildFloodlightTripod(bs *excvBuilderSet, w, d, h float64, rng *excvRNG) {
	legR := min(w, d) * 0.48
	collarY := h * 0.38
	mastTopY := h * 0.88

	// Three splayed painted-aluminum tripod legs with rubber feet & center spreader struts.
	for i := range 3 {
		ang := 2.0*math.Pi*float64(i)/3.0 + math.Pi*0.16
		fx := math.Cos(ang) * legR
		fz := math.Sin(ang) * legR
		bs.aluminum.AddCylinderBetween([3]float64{fx, 0.02, fz}, [3]float64{0, collarY, 0}, 0.022, 0.020, 8, true, true)
		bs.stencil.AddCylinder(fx, 0, fz, 0.036, 0.028, 0.035, 8, true, true)
		// Mid-leg spreader brace back to lower mast collar.
		mx := fx * 0.52
		mz := fz * 0.52
		my := collarY * 0.48
		bs.aluminum.AddCylinderBetween([3]float64{mx, my, mz}, [3]float64{0, collarY * 0.34, 0}, 0.012, 0.012, 6, true, true)
	}

	// Telescoping multi-stage vertical mast with locking collars.
	bs.aluminum.AddCylinder(0, collarY*0.30, 0, 0.032, 0.032, collarY*0.72, 12, true, true)
	bs.stencil.AddCylinder(0, collarY-0.04, 0, 0.044, 0.044, 0.09, 12, true, true)
	bs.aluminum.AddCylinder(0, collarY, 0, 0.024, 0.024, (mastTopY-collarY)*0.55, 10, true, true)
	bs.stencil.AddCylinder(0, collarY+(mastTopY-collarY)*0.52, 0, 0.034, 0.034, 0.07, 10, true, true)
	bs.aluminum.AddCylinder(0, collarY+(mastTopY-collarY)*0.55, 0, 0.018, 0.018, (mastTopY-collarY)*0.45, 10, true, true)

	// Horizontal T-bar crossbar supporting dual pivoting work floodlights.
	barW := min(w*0.64, 0.68)
	bs.aluminum.AddBox(-barW*0.5, mastTopY-0.025, -0.025, barW*0.5, mastTopY+0.025, 0.025)

	tiltL := -0.18 + rng.RangeF(-0.08, 0.08)
	tiltR := -0.22 + rng.RangeF(-0.08, 0.08)
	lamps := []struct {
		x    float64
		yaw  float64
		tilt float64
	}{
		{-barW * 0.34, -0.16, tiltL},
		{barW * 0.34, 0.16, tiltR},
	}
	for _, lp := range lamps {
		center := [3]float64{lp.x, mastTopY + 0.15, 0}
		// U-yoke bracket.
		bs.stencil.AddBox(lp.x-0.15, mastTopY+0.025, -0.018, lp.x-0.13, mastTopY+0.15, 0.018)
		bs.stencil.AddBox(lp.x+0.13, mastTopY+0.025, -0.018, lp.x+0.15, mastTopY+0.15, 0.018)
		// Die-cast floodlight housing with rear cooling fins.
		bs.aluminum.AddOrientedBox(center, [3]float64{0.26, 0.19, 0.11}, lp.tilt, lp.yaw, 0)
		for fi := -2; fi <= 2; fi++ {
			finOff := excvRotEuler([3]float64{float64(fi) * 0.048, 0, -0.068}, lp.tilt, lp.yaw, 0)
			bs.stencil.AddOrientedBox(excvVecAdd(center, finOff), [3]float64{0.014, 0.15, 0.032}, lp.tilt, lp.yaw, 0)
		}
		// Bright-white emissive LED floodlight face.
		lensOff := excvRotEuler([3]float64{0, 0, 0.058}, lp.tilt, lp.yaw, 0)
		bs.floodlight.AddOrientedBox(excvVecAdd(center, lensOff), [3]float64{0.22, 0.15, 0.018}, lp.tilt, lp.yaw, 0)
		// Protective wire mesh face guard.
		guardOff := excvRotEuler([3]float64{0, 0, 0.069}, lp.tilt, lp.yaw, 0)
		bs.wireMesh.AddOrientedBox(excvVecAdd(center, guardOff), [3]float64{0.24, 0.17, 0.008}, lp.tilt, lp.yaw, 0)
	}

	// Ground battery generator pack & coiled power cable tucked between tripod legs.
	bs.stencil.AddBox(-0.16, 0, -0.14, 0.16, 0.22, 0.14)
	bs.aluminum.AddBox(-0.14, 0.22, -0.04, 0.14, 0.27, 0.04)
	bs.pine.AddBox(-0.24, 0, 0.16, 0.24, 0.04, 0.28)
	bs.twine.AddCylinderBetween([3]float64{0.08, 0.22, 0}, [3]float64{0.02, mastTopY, -0.02}, 0.009, 0.009, 6, false, false)
}

// -----------------------------------------------------------------------------
// Preset 8: dig-site (full assembled archaeological dig site & field camp)
// -----------------------------------------------------------------------------

func excvBuildDigSite(bs *excvBuilderSet, w, d, h float64, rng *excvRNG) {
	hw, hd := w*0.5, d*0.5
	padH := 0.12

	// Dusty excavated earth site base pad with low terraced rock outcrops along perimeter.
	bs.earth.AddBox(-hw, 0, -hd, hw, padH, hd)
	bs.stone.AddOrientedBox([3]float64{-hw + 0.65, padH + 0.12, -hd + 0.55}, [3]float64{0.95, 0.28, 0.72}, 0.05, 0.28, -0.04)
	bs.stone.AddOrientedBox([3]float64{hw - 0.72, padH + 0.10, hd - 0.58}, [3]float64{0.84, 0.24, 0.66}, -0.04, -0.42, 0.05)

	// 1. Central archaeological grid trench.
	var trench excvBuilderSet
	excvBuildGridTrench(&trench, 3.40, 2.80, 1.05, rng)
	excvAppendSet(bs, &trench, [3]float64{-0.95, padH, 0.85}, 0, 0.04, 0, 1.0)

	// 2. Overhead sun-shade canopy sheltering the grid trench.
	var canopy excvBuilderSet
	excvBuildShadeCanopy(&canopy, 4.20, 3.60, 2.75, rng)
	excvAppendSet(bs, &canopy, [3]float64{-0.95, padH, 0.85}, 0, 0.04, 0, 1.02)

	// 3. Expedition canvas field tent at rear-left camp.
	var tent excvBuilderSet
	excvBuildFieldTent(&tent, 3.20, 3.80, 2.45, rng)
	excvAppendSet(bs, &tent, [3]float64{-2.95, padH, -2.15}, 0, 0.24, 0, 0.94)

	// 4. Sifting screen next to the trench spoil side.
	var sifter excvBuilderSet
	excvBuildSiftingScreen(&sifter, 1.45, 1.15, 1.35, rng)
	excvAppendSet(bs, &sifter, [3]float64{2.35, padH, 1.55}, 0, -0.42, 0, 1.0)

	// 5. Folding artifact cataloging table at rear-right camp.
	var table excvBuilderSet
	excvBuildArtifactTable(&table, 1.95, 0.95, 1.45, rng)
	excvAppendSet(bs, &table, [3]float64{1.65, padH, -1.75}, 0, -0.26, 0, 1.0)

	// 6. Clustered wooden artifact shipping crates beside the cataloging table.
	var crates excvBuilderSet
	excvBuildCrateStack(&crates, 1.75, 1.35, 1.45, rng)
	excvAppendSet(bs, &crates, [3]float64{3.55, padH, -1.15}, 0, -0.58, 0, 0.96)

	// 7. Twin telescoping floodlight tripods illuminating the dig trench from opposite corners.
	var lampA, lampB excvBuilderSet
	excvBuildFloodlightTripod(&lampA, 1.10, 1.10, 2.35, rng)
	excvAppendSet(bs, &lampA, [3]float64{1.95, padH, 2.85}, 0, -math.Pi*0.72, 0, 1.0)
	excvBuildFloodlightTripod(&lampB, 1.10, 1.10, 2.35, rng)
	excvAppendSet(bs, &lampB, [3]float64{-3.65, padH, 2.45}, 0, math.Pi*0.62, 0, 1.0)

	_ = h
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with style-matched outdoor dig lighting
// -----------------------------------------------------------------------------

// BuildExcavationSceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated excavation prop GLB asset under style-matched outdoor dig lighting.
func BuildExcavationSceneDoc(glbRelPath string, report ExcavationReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.6, radius*2.45)

	az := 0.54
	el := 0.28
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.95, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := excvLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := excvResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = excvResolveStyle(DefaultExcavationStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(220.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.02)
	fogMaxOp := float32(0.30)

	modelID := "excavation_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    excvRoundF32(camX),
			Y:    excvRoundF32(camY),
			PosZ: excvRoundF32(camZ),
			RotX: excvRoundF32(camPitch),
			RotY: excvRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "excavation_sun",
			Name: "Excavation Sun Light",
			X:    excvRoundF32(cx - dist*0.62),
			Y:    excvRoundF32(cy + dist*1.12),
			PosZ: excvRoundF32(cz + dist*0.58),
			RotX: -0.68,
			RotY: -0.54,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "work_lamp_fill",
			Name: "Work Floodlight Fill",
			X:    excvRoundF32(cx + spanX*0.68),
			Y:    excvRoundF32(max(1.8, spanY*0.90)),
			PosZ: excvRoundF32(cz + spanZ*0.56),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     excvRoundF32(max(16.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Excavation " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Excavation - " + report.Type,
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

// BuildExcavationSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated excavation asset.
func BuildExcavationSceneYAML(glbRelPath string, report ExcavationReport) ([]byte, error) {
	doc := BuildExcavationSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate excavation scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode excavation scene: %w", err)
	}
	return raw, nil
}

func excvLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(excvClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func excvRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
