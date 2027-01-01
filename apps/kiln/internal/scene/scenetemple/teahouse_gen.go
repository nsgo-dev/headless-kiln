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

// Supported procedural traditional Japanese teahouse, engawa veranda, stone lantern,
// and chashitsu prop presets for BuildTeahouse.
const (
	TeahouseTypeTeaTable       = "tea-table"
	TeahouseTypeStoneLantern   = "stone-lantern"
	TeahouseTypeBambooFountain = "bamboo-fountain"
	TeahouseTypeEngawaDeck     = "engawa-deck"
	TeahouseTypeTokonomaAlcove = "tokonoma-alcove"
	TeahouseTypeTeaHearth      = "tea-hearth"
	TeahouseTypeGardenBridge   = "garden-bridge"
	TeahouseTypeZenTeahouse    = "zen-teahouse"
)

// Supported material and lighting styles for BuildTeahouse.
const (
	TeahouseStyleKyotoCedar  = "kyoto-cedar"
	TeahouseStyleAutumnMaple = "autumn-maple"
	TeahouseStyleMossGranite = "moss-granite"
	TeahouseStyleSnowHinoki  = "snow-hinoki"
)

// Defaults for procedural traditional Japanese teahouse asset generation.
const (
	DefaultTeahouseType  = TeahouseTypeTeaTable
	DefaultTeahouseStyle = TeahouseStyleKyotoCedar
	DefaultTeahouseSeed  = int64(1)
)

// TeahouseTypes returns all 8 supported teahouse and zen garden presets in canonical order.
func TeahouseTypes() []string {
	return []string{
		TeahouseTypeTeaTable,
		TeahouseTypeStoneLantern,
		TeahouseTypeBambooFountain,
		TeahouseTypeEngawaDeck,
		TeahouseTypeTokonomaAlcove,
		TeahouseTypeTeaHearth,
		TeahouseTypeGardenBridge,
		TeahouseTypeZenTeahouse,
	}
}

// TeahouseStyles returns all 4 supported teahouse styles in canonical order.
func TeahouseStyles() []string {
	return []string{
		TeahouseStyleKyotoCedar,
		TeahouseStyleAutumnMaple,
		TeahouseStyleMossGranite,
		TeahouseStyleSnowHinoki,
	}
}

// TeahouseOptions configures procedural traditional Japanese teahouse, engawa veranda,
// stone lantern, and chashitsu prop generation. Generated assets rest flush on y = 0
// with deterministic geometry, clean UVs, outward unit normals, tangents, and
// multi-material PBR slots.
type TeahouseOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// TeahouseReport summarizes a generated procedural teahouse or zen garden asset.
type TeahouseReport struct {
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

type teahDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func teahDefaultDims(preset string) (teahDefaults, bool) {
	switch preset {
	case TeahouseTypeTeaTable:
		return teahDefaults{Width: 1.50, Depth: 1.25, Height: 0.68}, true
	case TeahouseTypeStoneLantern:
		return teahDefaults{Width: 0.85, Depth: 0.85, Height: 1.85}, true
	case TeahouseTypeBambooFountain:
		return teahDefaults{Width: 1.20, Depth: 1.10, Height: 0.95}, true
	case TeahouseTypeEngawaDeck:
		return teahDefaults{Width: 4.20, Depth: 2.10, Height: 2.75}, true
	case TeahouseTypeTokonomaAlcove:
		return teahDefaults{Width: 2.40, Depth: 1.05, Height: 2.45}, true
	case TeahouseTypeTeaHearth:
		return teahDefaults{Width: 1.65, Depth: 1.65, Height: 2.10}, true
	case TeahouseTypeGardenBridge:
		return teahDefaults{Width: 4.40, Depth: 1.75, Height: 1.65}, true
	case TeahouseTypeZenTeahouse:
		return teahDefaults{Width: 11.20, Depth: 9.80, Height: 4.50}, true
	default:
		return teahDefaults{}, false
	}
}

type teahStyleSpec struct {
	hinokiRGB     [3]float32
	cedarRGB      [3]float32
	graniteRGB    [3]float32
	mossRGB       [3]float32
	bambooRGB     [3]float32
	tatamiRGB     [3]float32
	washiRGB      [3]float32
	washiEmissive [3]float32
	ironRGB       [3]float32
	ceramicRGB    [3]float32
	silkRGB       [3]float32
	waterRGB      [3]float32
	emberRGB      [3]float32
	emberGain     float32
	skyZenith     string
	skyHorizon    string
	skyGround     string
	fogColor      string
	keyHex        string
	fillHex       string
	ambientHex    string
	keyIntensity  float32
	fillInt       float32
	ambientInt    float32
	iblInt        float32
	fogDensity    float32
}

func teahResolveStyle(name string) (string, teahStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultTeahouseStyle
	}
	switch s {
	case TeahouseStyleKyotoCedar:
		return s, teahStyleSpec{
			hinokiRGB:     [3]float32{0.76, 0.62, 0.44},
			cedarRGB:      [3]float32{0.28, 0.17, 0.11},
			graniteRGB:    [3]float32{0.46, 0.46, 0.43},
			mossRGB:       [3]float32{0.24, 0.42, 0.19},
			bambooRGB:     [3]float32{0.34, 0.54, 0.24},
			tatamiRGB:     [3]float32{0.68, 0.65, 0.44},
			washiRGB:      [3]float32{0.96, 0.93, 0.86},
			washiEmissive: [3]float32{0.22, 0.18, 0.12},
			ironRGB:       [3]float32{0.14, 0.14, 0.15},
			ceramicRGB:    [3]float32{0.18, 0.15, 0.13},
			silkRGB:       [3]float32{0.48, 0.34, 0.22},
			waterRGB:      [3]float32{0.14, 0.32, 0.30},
			emberRGB:      [3]float32{1.00, 0.64, 0.24},
			emberGain:     3.8,
			skyZenith:     "#3b5b7a",
			skyHorizon:    "#d8c6a8",
			skyGround:     "#4c4a3a",
			fogColor:      "#c2baa4",
			keyHex:        "#fff1d6",
			fillHex:       "#ffb468",
			ambientHex:    "#6e6656",
			keyIntensity:  2.25,
			fillInt:       0.92,
			ambientInt:    0.42,
			iblInt:        0.54,
			fogDensity:    0.0022,
		}, nil
	case TeahouseStyleAutumnMaple:
		return s, teahStyleSpec{
			hinokiRGB:     [3]float32{0.66, 0.46, 0.30},
			cedarRGB:      [3]float32{0.24, 0.12, 0.08},
			graniteRGB:    [3]float32{0.42, 0.39, 0.36},
			mossRGB:       [3]float32{0.64, 0.20, 0.12},
			bambooRGB:     [3]float32{0.46, 0.48, 0.22},
			tatamiRGB:     [3]float32{0.64, 0.56, 0.36},
			washiRGB:      [3]float32{0.97, 0.89, 0.78},
			washiEmissive: [3]float32{0.30, 0.19, 0.10},
			ironRGB:       [3]float32{0.16, 0.13, 0.13},
			ceramicRGB:    [3]float32{0.42, 0.16, 0.11},
			silkRGB:       [3]float32{0.68, 0.18, 0.14},
			waterRGB:      [3]float32{0.18, 0.24, 0.22},
			emberRGB:      [3]float32{1.00, 0.52, 0.18},
			emberGain:     4.2,
			skyZenith:     "#2b1e34",
			skyHorizon:    "#c46a44",
			skyGround:     "#3b241a",
			fogColor:      "#8a543c",
			keyHex:        "#ffd4a4",
			fillHex:       "#ff8240",
			ambientHex:    "#5c3a2c",
			keyIntensity:  2.05,
			fillInt:       1.05,
			ambientInt:    0.36,
			iblInt:        0.46,
			fogDensity:    0.0030,
		}, nil
	case TeahouseStyleMossGranite:
		return s, teahStyleSpec{
			hinokiRGB:     [3]float32{0.54, 0.48, 0.38},
			cedarRGB:      [3]float32{0.18, 0.16, 0.13},
			graniteRGB:    [3]float32{0.34, 0.38, 0.35},
			mossRGB:       [3]float32{0.16, 0.46, 0.22},
			bambooRGB:     [3]float32{0.22, 0.52, 0.26},
			tatamiRGB:     [3]float32{0.56, 0.58, 0.40},
			washiRGB:      [3]float32{0.90, 0.92, 0.86},
			washiEmissive: [3]float32{0.18, 0.20, 0.14},
			ironRGB:       [3]float32{0.12, 0.14, 0.15},
			ceramicRGB:    [3]float32{0.16, 0.26, 0.22},
			silkRGB:       [3]float32{0.20, 0.34, 0.28},
			waterRGB:      [3]float32{0.10, 0.36, 0.32},
			emberRGB:      [3]float32{0.98, 0.72, 0.32},
			emberGain:     3.6,
			skyZenith:     "#1e302e",
			skyHorizon:    "#6e867c",
			skyGround:     "#202c26",
			fogColor:      "#5a7268",
			keyHex:        "#d8ece0",
			fillHex:       "#f0b264",
			ambientHex:    "#3c524a",
			keyIntensity:  1.85,
			fillInt:       0.94,
			ambientInt:    0.40,
			iblInt:        0.50,
			fogDensity:    0.0044,
		}, nil
	case TeahouseStyleSnowHinoki:
		return s, teahStyleSpec{
			hinokiRGB:     [3]float32{0.84, 0.76, 0.64},
			cedarRGB:      [3]float32{0.22, 0.18, 0.16},
			graniteRGB:    [3]float32{0.68, 0.72, 0.76},
			mossRGB:       [3]float32{0.88, 0.92, 0.96},
			bambooRGB:     [3]float32{0.30, 0.44, 0.32},
			tatamiRGB:     [3]float32{0.72, 0.68, 0.54},
			washiRGB:      [3]float32{0.98, 0.95, 0.88},
			washiEmissive: [3]float32{0.34, 0.24, 0.14},
			ironRGB:       [3]float32{0.13, 0.14, 0.17},
			ceramicRGB:    [3]float32{0.22, 0.24, 0.28},
			silkRGB:       [3]float32{0.24, 0.32, 0.48},
			waterRGB:      [3]float32{0.16, 0.28, 0.38},
			emberRGB:      [3]float32{1.00, 0.62, 0.22},
			emberGain:     4.5,
			skyZenith:     "#101c30",
			skyHorizon:    "#58708e",
			skyGround:     "#2c3644",
			fogColor:      "#687c94",
			keyHex:        "#d4e4fa",
			fillHex:       "#ff9e48",
			ambientHex:    "#4a5c74",
			keyIntensity:  1.90,
			fillInt:       1.12,
			ambientInt:    0.38,
			iblInt:        0.48,
			fogDensity:    0.0036,
		}, nil
	default:
		return "", teahStyleSpec{}, fmt.Errorf("scene: unsupported teahouse style %q (want one of: %s)", name, strings.Join(TeahouseStyles(), ", "))
	}
}

type teahResolvedOpts struct {
	preset  string
	style   string
	palette teahStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims teahDefaults
	seed    int64
}

func teahIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func teahResolveOptions(opts TeahouseOptions) (teahResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultTeahouseType
	}
	defs, ok := teahDefaultDims(preset)
	if !ok {
		return teahResolvedOpts{}, fmt.Errorf("scene: unsupported teahouse type %q (want one of: %s)", opts.Type, strings.Join(TeahouseTypes(), ", "))
	}

	styleName, pal, err := teahResolveStyle(opts.Style)
	if err != nil {
		return teahResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !teahIsPosFinite(w) {
		return teahResolvedOpts{}, fmt.Errorf("scene: teahouse width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !teahIsPosFinite(d) {
		return teahResolvedOpts{}, fmt.Errorf("scene: teahouse depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !teahIsPosFinite(h) {
		return teahResolvedOpts{}, fmt.Errorf("scene: teahouse height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTeahouseSeed
	}

	return teahResolvedOpts{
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

// teahRNG is a deterministic xorshift64* PRNG for teahouse prop generation.
type teahRNG struct {
	state uint64
}

func teahNewRNG(seed int64) *teahRNG {
	s := uint64(seed) ^ 0x544541484f555345
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &teahRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *teahRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *teahRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *teahRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// teahMeshBuilder accumulates geometry for one PBR material slot.
type teahMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type teahBuilderSet struct {
	hinoki  teahMeshBuilder
	cedar   teahMeshBuilder
	granite teahMeshBuilder
	moss    teahMeshBuilder
	bamboo  teahMeshBuilder
	tatami  teahMeshBuilder
	washi   teahMeshBuilder
	iron    teahMeshBuilder
	ceramic teahMeshBuilder
	silk    teahMeshBuilder
	water   teahMeshBuilder
	ember   teahMeshBuilder
}

func (bs *teahBuilderSet) AllBuilders() []*teahMeshBuilder {
	return []*teahMeshBuilder{
		&bs.hinoki,
		&bs.cedar,
		&bs.granite,
		&bs.moss,
		&bs.bamboo,
		&bs.tatami,
		&bs.washi,
		&bs.iron,
		&bs.ceramic,
		&bs.silk,
		&bs.water,
		&bs.ember,
	}
}

func teahClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func teahVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func teahVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func teahVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func teahVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func teahVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func teahVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func teahVecNorm(a [3]float64) [3]float64 {
	l := teahVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func teahToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func teahRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func teahPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *teahMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := teahVecSub(c, a)
	ac := teahVecSub(d, a)
	cr := teahVecCross(ab, ac)
	if teahVecLen(cr) < 1e-12 {
		return
	}
	n := teahVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := teahToVec3(n)
	b.Pos = append(b.Pos, teahToVec3(a), teahToVec3(c), teahToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		teahPlanarUV(a, n, uvScale),
		teahPlanarUV(c, n, uvScale),
		teahPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *teahMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := teahVecSub(c, a)
	ad := teahVecSub(e, a)
	cr := teahVecCross(ab, ad)
	if teahVecLen(cr) < 1e-12 {
		cr = teahVecCross(teahVecSub(d, c), teahVecSub(e, c))
		if teahVecLen(cr) < 1e-12 {
			return
		}
	}
	n := teahVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := teahToVec3(n)
	b.Pos = append(b.Pos, teahToVec3(a), teahToVec3(c), teahToVec3(d), teahToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		teahPlanarUV(a, n, uvScale),
		teahPlanarUV(c, n, uvScale),
		teahPlanarUV(d, n, uvScale),
		teahPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *teahMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *teahMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return teahVecAdd(center, teahRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *teahMeshBuilder) AddFrustumBox(cx, y0, cz, wBot, dBot, wTop, dTop, height float64) {
	if height < 1e-6 {
		return
	}
	y1 := y0 + height
	hwb, hdb := wBot*0.5, dBot*0.5
	hwt, hdt := wTop*0.5, dTop*0.5
	p000 := [3]float64{cx - hwb, y0, cz - hdb}
	p100 := [3]float64{cx + hwb, y0, cz - hdb}
	p110 := [3]float64{cx + hwt, y1, cz - hdt}
	p010 := [3]float64{cx - hwt, y1, cz - hdt}
	p001 := [3]float64{cx - hwb, y0, cz + hdb}
	p101 := [3]float64{cx + hwb, y0, cz + hdb}
	p111 := [3]float64{cx + hwt, y1, cz + hdt}
	p011 := [3]float64{cx - hwt, y1, cz + hdt}

	b.AddQuad(p001, p101, p111, p011, 1.0)
	b.AddQuad(p100, p000, p010, p110, 1.0)
	b.AddQuad(p101, p100, p110, p111, 1.0)
	b.AddQuad(p000, p001, p011, p010, 1.0)
	b.AddQuad(p011, p111, p110, p010, 1.0)
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

func (b *teahMeshBuilder) AddBeamBetween(a, c [3]float64, w, h float64) {
	dir := teahVecSub(c, a)
	length := teahVecLen(dir)
	if length < 1e-6 {
		return
	}
	fwd := teahVecScale(dir, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(teahVecDot(fwd, up)) > 0.96 {
		up = [3]float64{1, 0, 0}
	}
	right := teahVecNorm(teahVecCross(fwd, up))
	orthoUp := teahVecNorm(teahVecCross(right, fwd))

	hw, hh := w*0.5, h*0.5
	pt := func(base [3]float64, sx, sy float64) [3]float64 {
		return teahVecAdd(base, teahVecAdd(teahVecScale(right, sx), teahVecScale(orthoUp, sy)))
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

func (b *teahMeshBuilder) AddCylinder(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	dir := teahVecSub(c, a)
	length := teahVecLen(dir)
	if length < 1e-6 || (rBot <= 1e-6 && rTop <= 1e-6) {
		return
	}
	axis := teahVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(teahVecDot(axis, ref)) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := teahVecNorm(teahVecCross(ref, axis))
	vAxis := teahVecNorm(teahVecCross(axis, uAxis))

	dr := rBot - rTop
	slopeLen := math.Hypot(length, dr)
	nr := length / slopeLen
	na := dr / slopeLen

	ringPt := func(center [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return teahVecAdd(center, teahVecAdd(teahVecScale(uAxis, ca*r), teahVecScale(vAxis, sa*r)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := teahVecAdd(teahVecScale(uAxis, ca*nr), teahVecScale(vAxis, sa*nr))
		return teahVecNorm(teahVecAdd(radial, teahVecScale(axis, na)))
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
			b.Pos = append(b.Pos, teahToVec3(p00), teahToVec3(p10), teahToVec3(p11), teahToVec3(p01))
			b.Nrm = append(b.Nrm, teahToVec3(n0), teahToVec3(n1), teahToVec3(n1), teahToVec3(n0))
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

func (b *teahMeshBuilder) AddLathe(center [3]float64, profile [][2]float64, segs int, capBot, capTop bool) {
	if len(profile) < 2 || segs < 4 {
		return
	}
	pt := func(r, y, ang float64) [3]float64 {
		return [3]float64{
			center[0] + r*math.Cos(ang),
			center[1] + y,
			center[2] - r*math.Sin(ang),
		}
	}
	for k := 0; k < len(profile)-1; k++ {
		r0, y0 := profile[k][0], profile[k][1]
		r1, y1 := profile[k+1][0], profile[k+1][1]
		dy := y1 - y0
		dr := r1 - r0
		sl := math.Hypot(dy, dr)
		if sl < 1e-6 {
			continue
		}
		nr := dy / sl
		ny := -dr / sl
		v0 := float32(float64(k) / float64(len(profile)-1))
		v1 := float32(float64(k+1) / float64(len(profile)-1))

		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			u0 := float32(float64(i) / float64(segs))
			u1 := float32(float64(i+1) / float64(segs))

			p00 := pt(r0, y0, a0)
			p10 := pt(r0, y0, a1)
			p11 := pt(r1, y1, a1)
			p01 := pt(r1, y1, a0)

			if r0 > 1e-6 && r1 > 1e-6 {
				n0 := teahVecNorm([3]float64{math.Cos(a0) * nr, ny, -math.Sin(a0) * nr})
				n1 := teahVecNorm([3]float64{math.Cos(a1) * nr, ny, -math.Sin(a1) * nr})
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos, teahToVec3(p00), teahToVec3(p10), teahToVec3(p11), teahToVec3(p01))
				b.Nrm = append(b.Nrm, teahToVec3(n0), teahToVec3(n1), teahToVec3(n1), teahToVec3(n0))
				b.Uv = append(b.Uv,
					math3d.Vec2{X: u0, Y: v0},
					math3d.Vec2{X: u1, Y: v0},
					math3d.Vec2{X: u1, Y: v1},
					math3d.Vec2{X: u0, Y: v1},
				)
				b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
			} else if r0 > 1e-6 {
				topC := [3]float64{center[0], center[1] + y1, center[2]}
				b.AddTri(p00, p10, topC, 1.0)
			} else if r1 > 1e-6 {
				botC := [3]float64{center[0], center[1] + y0, center[2]}
				b.AddTri(botC, p11, p01, 1.0)
			}
		}
	}
	if capBot && profile[0][0] > 1e-6 {
		r, y := profile[0][0], profile[0][1]
		c := [3]float64{center[0], center[1] + y, center[2]}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			b.AddTri(c, pt(r, y, a1), pt(r, y, a0), 1.0)
		}
	}
	if capTop && profile[len(profile)-1][0] > 1e-6 {
		last := profile[len(profile)-1]
		r, y := last[0], last[1]
		c := [3]float64{center[0], center[1] + y, center[2]}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			b.AddTri(c, pt(r, y, a0), pt(r, y, a1), 1.0)
		}
	}
}

func (b *teahMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return teahVecNorm([3]float64{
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
				b.Pos = append(b.Pos, teahToVec3(p00), teahToVec3(p01), teahToVec3(p11), teahToVec3(p10))
				b.Nrm = append(b.Nrm,
					teahToVec3(nrm(phi0, th0)),
					teahToVec3(nrm(phi0, th1)),
					teahToVec3(nrm(phi1, th1)),
					teahToVec3(nrm(phi1, th0)),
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

func (b *teahMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := teahVecAdd(center, teahRotEuler(lp, rx, ry, rz))
		n := teahVecNorm(teahRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, teahToVec3(p00), teahToVec3(p01), teahToVec3(p11), teahToVec3(p10))
			b.Nrm = append(b.Nrm, teahToVec3(n00), teahToVec3(n01), teahToVec3(n11), teahToVec3(n10))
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

// teahAddBambooStalk adds a segmented bamboo culm with protruding nodal rings.
func teahAddBambooStalk(bs *teahBuilderSet, a, c [3]float64, radius float64, nodes int) {
	bs.bamboo.AddCylinder(a, c, radius, radius*0.95, 10, true, true)
	if nodes < 1 {
		return
	}
	dir := teahVecSub(c, a)
	length := teahVecLen(dir)
	if length < 1e-4 {
		return
	}
	axis := teahVecScale(dir, 1.0/length)
	for i := 1; i <= nodes; i++ {
		t := float64(i) / float64(nodes+1)
		r := radius * (1.0 - 0.05*t)
		p0 := teahVecAdd(a, teahVecScale(axis, t*length-radius*0.22))
		p1 := teahVecAdd(a, teahVecScale(axis, t*length+radius*0.22))
		bs.bamboo.AddCylinder(p0, p1, r*1.16, r*1.16, 10, true, true)
	}
}

// teahAddTetsubin adds a traditional cast-iron Japanese tetsubin teapot/kettle with spout, lid, and arched handle.
func teahAddTetsubin(bs *teahBuilderSet, center [3]float64, scale float64) {
	r := 0.115 * scale
	h := 0.145 * scale
	profile := [][2]float64{
		{r * 0.58, 0.0},
		{r * 0.92, h * 0.18},
		{r * 1.02, h * 0.45},
		{r * 0.94, h * 0.76},
		{r * 0.62, h * 0.96},
		{r * 0.54, h * 1.02},
	}
	bs.iron.AddLathe(center, profile, 16, true, true)
	// Domed lid with finial knob.
	lidProfile := [][2]float64{
		{r * 0.54, h * 1.00},
		{r * 0.46, h * 1.12},
		{r * 0.12, h * 1.18},
		{r * 0.16, h * 1.28},
		{r * 0.01, h * 1.34},
	}
	bs.iron.AddLathe(center, lidProfile, 14, false, false)
	// Curved pouring spout along +X.
	spA := [3]float64{center[0] + r*0.86, center[1] + h*0.42, center[2]}
	spB := [3]float64{center[0] + r*1.48, center[1] + h*0.88, center[2]}
	spC := [3]float64{center[0] + r*1.66, center[1] + h*1.04, center[2]}
	bs.iron.AddCylinder(spA, spB, r*0.22, r*0.14, 10, true, true)
	bs.iron.AddCylinder(spB, spC, r*0.14, r*0.11, 10, true, true)
	// Overhead arched iron handle (tsuru) across X.
	handleSegs := 10
	handleR := r * 0.92
	handleY := center[1] + h*0.92
	// Both ends come down into the shoulder of the pot.
	handle := []propkit.Vec{{center[0] + r*0.88, center[1] + h*0.76, center[2]}}
	for i := 0; i <= handleSegs; i++ {
		ang := math.Pi * float64(i) / float64(handleSegs)
		handle = append(handle, propkit.Vec{
			center[0] + math.Cos(ang)*handleR,
			handleY + math.Sin(ang)*handleR*1.08,
			center[2],
		})
	}
	handle = append(handle, propkit.Vec{center[0] - r*0.88, center[1] + h*0.76, center[2]})
	propkit.Handle(handle, 1, 8, r*0.075, r*0.075, 0.4).AppendTo(&bs.iron.Pos, &bs.iron.Nrm, &bs.iron.Uv, &bs.iron.Idx)
}

// teahAddChawan adds a glazed raku ceramic tea bowl (chawan) resting at center.
func teahAddChawan(bs *teahBuilderSet, center [3]float64, scale float64) {
	r := 0.062 * scale
	h := 0.078 * scale
	profile := [][2]float64{
		{r * 0.56, 0.0},
		{r * 0.58, h * 0.14},
		{r * 0.94, h * 0.36},
		{r * 1.00, h * 0.78},
		{r * 0.96, h * 1.00},
		{r * 0.84, h * 1.00},
		{r * 0.78, h * 0.30},
		{r * 0.02, h * 0.22},
	}
	bs.ceramic.AddLathe(center, profile, 14, true, false)
	// Matcha tea surface inside the bowl.
	bs.moss.AddCylinder(
		[3]float64{center[0], center[1] + h*0.58, center[2]},
		[3]float64{center[0], center[1] + h*0.62, center[2]},
		r*0.80, r*0.80, 12, false, true,
	)
}

func (b *teahMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := teahVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = teahToVec3(n)
		}
	}
}

func (b *teahMeshBuilder) InternalAppendFrom(src *teahMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := teahVecAdd(offset, teahRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := teahVecNorm(teahRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, teahToVec3(pr))
		b.Nrm = append(b.Nrm, teahToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func teahAppendSet(dst, src *teahBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func teahSetBoundsY(bs *teahBuilderSet) (float64, float64) {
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

// BuildTeahouse generates a deterministic procedural traditional Japanese teahouse,
// engawa veranda, stone lantern, or chashitsu prop asset aligned flush to y = 0
// with clean UVs, outward unit normals, tangents, and multi-material PBR slots.
func BuildTeahouse(opts TeahouseOptions) (*scenemodel.Built, TeahouseReport, error) {
	norm, err := teahResolveOptions(opts)
	if err != nil {
		return nil, TeahouseReport{}, err
	}

	rng := teahNewRNG(norm.seed)
	var bs teahBuilderSet

	switch norm.preset {
	case TeahouseTypeTeaTable:
		teahBuildTeaTable(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TeahouseTypeStoneLantern:
		teahBuildStoneLantern(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TeahouseTypeBambooFountain:
		teahBuildBambooFountain(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TeahouseTypeEngawaDeck:
		teahBuildEngawaDeck(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TeahouseTypeTokonomaAlcove:
		teahBuildTokonomaAlcove(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TeahouseTypeTeaHearth:
		teahBuildTeaHearth(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TeahouseTypeGardenBridge:
		teahBuildGardenBridge(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TeahouseTypeZenTeahouse:
		teahBuildZenTeahouse(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := teahSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type teahSlot struct {
		name         string
		builder      *teahMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []teahSlot{
		{
			name:      "hinoki_timber",
			builder:   &bs.hinoki,
			color:     math3d.Vec4{X: pal.hinokiRGB[0], Y: pal.hinokiRGB[1], Z: pal.hinokiRGB[2], W: 1.0},
			roughness: 0.62,
			metallic:  0.02,
		},
		{
			name:      "cedar_dark",
			builder:   &bs.cedar,
			color:     math3d.Vec4{X: pal.cedarRGB[0], Y: pal.cedarRGB[1], Z: pal.cedarRGB[2], W: 1.0},
			roughness: 0.46,
			metallic:  0.04,
		},
		{
			name:      "moss_granite",
			builder:   &bs.granite,
			color:     math3d.Vec4{X: pal.graniteRGB[0], Y: pal.graniteRGB[1], Z: pal.graniteRGB[2], W: 1.0},
			roughness: 0.88,
			metallic:  0.02,
		},
		{
			name:      "garden_moss",
			builder:   &bs.moss,
			color:     math3d.Vec4{X: pal.mossRGB[0], Y: pal.mossRGB[1], Z: pal.mossRGB[2], W: 1.0},
			roughness: 0.92,
			metallic:  0.01,
		},
		{
			name:      "green_bamboo",
			builder:   &bs.bamboo,
			color:     math3d.Vec4{X: pal.bambooRGB[0], Y: pal.bambooRGB[1], Z: pal.bambooRGB[2], W: 1.0},
			roughness: 0.44,
			metallic:  0.02,
		},
		{
			name:      "tatami_straw",
			builder:   &bs.tatami,
			color:     math3d.Vec4{X: pal.tatamiRGB[0], Y: pal.tatamiRGB[1], Z: pal.tatamiRGB[2], W: 1.0},
			roughness: 0.86,
			metallic:  0.02,
		},
		{
			name:         "shoji_washi",
			builder:      &bs.washi,
			color:        math3d.Vec4{X: pal.washiRGB[0], Y: pal.washiRGB[1], Z: pal.washiRGB[2], W: 0.84},
			roughness:    0.72,
			metallic:     0.01,
			emissive:     math3d.Vec3{X: pal.washiEmissive[0], Y: pal.washiEmissive[1], Z: pal.washiEmissive[2]},
			transmission: 0.42,
			ior:          1.45,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "cast_iron",
			builder:   &bs.iron,
			color:     math3d.Vec4{X: pal.ironRGB[0], Y: pal.ironRGB[1], Z: pal.ironRGB[2], W: 1.0},
			roughness: 0.48,
			metallic:  0.85,
		},
		{
			name:      "raku_ceramic",
			builder:   &bs.ceramic,
			color:     math3d.Vec4{X: pal.ceramicRGB[0], Y: pal.ceramicRGB[1], Z: pal.ceramicRGB[2], W: 1.0},
			roughness: 0.26,
			metallic:  0.06,
		},
		{
			name:        "silk_scroll",
			builder:     &bs.silk,
			color:       math3d.Vec4{X: pal.silkRGB[0], Y: pal.silkRGB[1], Z: pal.silkRGB[2], W: 1.0},
			roughness:   0.78,
			metallic:    0.03,
			doubleSided: true,
		},
		{
			name:         "pond_water",
			builder:      &bs.water,
			color:        math3d.Vec4{X: pal.waterRGB[0], Y: pal.waterRGB[1], Z: pal.waterRGB[2], W: 0.72},
			roughness:    0.08,
			metallic:     0.05,
			transmission: 0.72,
			ior:          1.33,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "warm_ember",
			builder:   &bs.ember,
			color:     math3d.Vec4{X: pal.emberRGB[0], Y: pal.emberRGB[1], Z: pal.emberRGB[2], W: 1.0},
			roughness: 0.18,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.emberRGB[0] * pal.emberGain,
				Y: pal.emberRGB[1] * pal.emberGain,
				Z: pal.emberRGB[2] * pal.emberGain,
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
			return nil, TeahouseReport{}, fmt.Errorf("scene: teahouse %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, TeahouseReport{}, fmt.Errorf("scene: teahouse %q produced no geometry", norm.preset)
	}

	nodeName := "teahouse_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, TeahouseReport{}, err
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

	report := TeahouseReport{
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
// 1. tea-table: Low chabudai hinoki tea table with tetsubin, chawan & zabuton
// -----------------------------------------------------------------------------

func teahBuildTeaTable(bs *teahBuilderSet, w, d, h float64, rng *teahRNG) {
	// Woven tatami mat base pad beneath the tea setting.
	matH := 0.035
	bs.tatami.AddBox(-w*0.50, 0, -d*0.50, w*0.50, matH, d*0.50)
	// Brocade silk heri borders along the long edges.
	bs.silk.AddBox(-w*0.50, matH-0.004, -d*0.50, w*0.50, matH+0.004, -d*0.50+0.04)
	bs.silk.AddBox(-w*0.50, matH-0.004, d*0.50-0.04, w*0.50, matH+0.004, d*0.50)

	// Low chabudai table dimensions.
	tw := w * 0.62
	td := d * 0.54
	tableTopY := matH + 0.34
	topThick := 0.042

	// Beveled hinoki tabletop with recessed cedar apron frame.
	bs.hinoki.AddFrustumBox(0, tableTopY-topThick, 0, tw*0.97, td*0.97, tw, td, topThick*0.45)
	bs.hinoki.AddBox(-tw*0.5, tableTopY-topThick*0.55, -td*0.5, tw*0.5, tableTopY, td*0.5)
	bs.cedar.AddBox(-tw*0.44, tableTopY-topThick-0.055, -td*0.44, tw*0.44, tableTopY-topThick, td*0.44)

	// Four tapered mortised legs with lower cross stretchers.
	legX := tw*0.5 - 0.09
	legZ := td*0.5 - 0.09
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx, lz := sx*legX, sz*legZ
			bs.cedar.AddFrustumBox(lx, matH, lz, 0.048, 0.048, 0.068, 0.068, tableTopY-topThick-matH)
			bs.hinoki.AddBox(lx-0.036, matH, lz-0.036, lx+0.036, matH+0.022, lz+0.036)
		}
	}
	stretcherY := matH + 0.08
	bs.cedar.AddBox(-legX, stretcherY, -legZ-0.016, legX, stretcherY+0.028, -legZ+0.016)
	bs.cedar.AddBox(-legX, stretcherY, legZ-0.016, legX, stretcherY+0.028, legZ+0.016)
	bs.cedar.AddBox(-legX-0.016, stretcherY, -legZ, -legX+0.016, stretcherY+0.028, legZ)
	bs.cedar.AddBox(legX-0.016, stretcherY, -legZ, legX+0.016, stretcherY+0.028, legZ)

	// Dark cedar lacquer serving tray on the tabletop.
	trayX := -tw * 0.14
	trayZ := 0.0
	trayW, trayD := tw*0.46, td*0.58
	bs.cedar.AddBox(trayX-trayW*0.5, tableTopY, trayZ-trayD*0.5, trayX+trayW*0.5, tableTopY+0.014, trayZ+trayD*0.5)
	// Raised tray lip.
	bs.cedar.AddBox(trayX-trayW*0.5, tableTopY, trayZ-trayD*0.5, trayX+trayW*0.5, tableTopY+0.032, trayZ-trayD*0.5+0.014)
	bs.cedar.AddBox(trayX-trayW*0.5, tableTopY, trayZ+trayD*0.5-0.014, trayX+trayW*0.5, tableTopY+0.032, trayZ+trayD*0.5)
	bs.cedar.AddBox(trayX-trayW*0.5, tableTopY, trayZ-trayD*0.5, trayX-trayW*0.5+0.014, tableTopY+0.032, trayZ+trayD*0.5)
	bs.cedar.AddBox(trayX+trayW*0.5-0.014, tableTopY, trayZ-trayD*0.5, trayX+trayW*0.5, tableTopY+0.032, trayZ+trayD*0.5)

	// Cast-iron tetsubin kettle resting on a circular trivet.
	kettlePos := [3]float64{trayX - 0.04, tableTopY + 0.026, trayZ - 0.02}
	bs.iron.AddTorus([3]float64{kettlePos[0], tableTopY + 0.020, kettlePos[2]}, 0.085, 0.010, 14, 6, 0, 0, 0)
	teahAddTetsubin(bs, kettlePos, 0.92)

	// Two glazed raku ceramic tea bowls (chawan) on the tabletop.
	teahAddChawan(bs, [3]float64{tw * 0.22, tableTopY, -td * 0.16}, 1.0)
	teahAddChawan(bs, [3]float64{tw * 0.24, tableTopY, td * 0.16}, 0.96)

	// Bamboo tea whisk (chasen) and scoop (chashaku) beside the bowls.
	whiskPos := [3]float64{tw * 0.09, tableTopY, td * 0.20}
	bs.bamboo.AddCylinder(whiskPos, [3]float64{whiskPos[0], whiskPos[1] + 0.035, whiskPos[2]}, 0.015, 0.018, 10, true, true)
	bs.bamboo.AddCylinder(
		[3]float64{whiskPos[0], whiskPos[1] + 0.035, whiskPos[2]},
		[3]float64{whiskPos[0], whiskPos[1] + 0.095, whiskPos[2]},
		0.018, 0.028, 12, false, true,
	)
	bs.bamboo.AddBeamBetween(
		[3]float64{tw * 0.04, tableTopY + 0.008, -td * 0.22},
		[3]float64{tw * 0.18, tableTopY + 0.012, -td * 0.12},
		0.012, 0.005,
	)

	// Compact tabletop andon paper lantern at rear corner bringing total height to h.
	lanX, lanZ := tw*0.32, -td*0.28
	lanH := max(0.24, h-tableTopY)
	bs.cedar.AddBox(lanX-0.08, tableTopY, lanZ-0.08, lanX+0.08, tableTopY+0.018, lanZ+0.08)
	bs.cedar.AddBox(lanX-0.08, tableTopY+lanH-0.018, lanZ-0.08, lanX+0.08, tableTopY+lanH, lanZ+0.08)
	for _, cx := range []float64{-0.072, 0.072} {
		for _, cz := range []float64{-0.072, 0.072} {
			bs.cedar.AddBox(lanX+cx-0.008, tableTopY+0.018, lanZ+cz-0.008, lanX+cx+0.008, tableTopY+lanH-0.018, lanZ+cz+0.008)
		}
	}
	bs.washi.AddBox(lanX-0.068, tableTopY+0.02, lanZ-0.068, lanX+0.068, tableTopY+lanH-0.02, lanZ+0.068)
	bs.ember.AddSphere([3]float64{lanX, tableTopY + lanH*0.42, lanZ}, 0.024, 0.036, 0.024, 6, 8)

	// Two plump silk zabuton floor cushions flanking the tea table.
	for _, side := range []float64{-1, 1} {
		jitter := rng.RangeF(-0.02, 0.02)
		cz := side * (td*0.5 + 0.16)
		bs.silk.AddFrustumBox(jitter, matH, cz, 0.44, 0.40, 0.38, 0.34, 0.055)
		bs.silk.AddSphere([3]float64{jitter, matH + 0.035, cz}, 0.21, 0.035, 0.19, 6, 10)
	}
}

// -----------------------------------------------------------------------------
// 2. stone-lantern: Carved mossy granite Yukimi/Kasuga-doro garden lantern
// -----------------------------------------------------------------------------

func teahBuildStoneLantern(bs *teahBuilderSet, w, d, h float64, rng *teahRNG) {
	baseR := min(w, d) * 0.40
	// Hexagonal stepped granite foundation plinth (kiso) resting on y = 0.
	kisoH := h * 0.12
	bs.granite.AddCylinder([3]float64{0, 0, 0}, [3]float64{0, kisoH * 0.55, 0}, baseR, baseR*0.92, 6, true, true)
	bs.granite.AddCylinder([3]float64{0, kisoH * 0.55, 0}, [3]float64{0, kisoH, 0}, baseR*0.86, baseR*0.64, 6, false, true)

	// Tapered cylindrical shaft (sao) with carved waist ring.
	saoBot := kisoH
	saoTop := h * 0.48
	saoR := baseR * 0.34
	bs.granite.AddCylinder([3]float64{0, saoBot, 0}, [3]float64{0, saoTop, 0}, saoR*1.08, saoR*0.90, 12, false, false)
	midY := 0.5 * (saoBot + saoTop)
	bs.granite.AddTorus([3]float64{0, midY, 0}, saoR*1.02, saoR*0.18, 12, 6, 0, 0, 0)

	// Lotus-petal middle platform (chudai) flaring out below the firebox.
	chudaiTop := h * 0.58
	bs.granite.AddCylinder([3]float64{0, saoTop, 0}, [3]float64{0, chudaiTop - 0.04, 0}, saoR*0.95, baseR*0.84, 6, false, true)
	bs.granite.AddCylinder([3]float64{0, chudaiTop - 0.04, 0}, [3]float64{0, chudaiTop, 0}, baseR*0.84, baseR*0.86, 6, false, true)

	// Openwork hexagonal firebox chamber (hibukuro) with 6 corner pillars and glowing warm core.
	fireTop := h * 0.75
	fireR := baseR * 0.56
	for i := range 6 {
		ang := float64(i) * math.Pi / 3.0
		px := math.Cos(ang) * fireR
		pz := math.Sin(ang) * fireR
		bs.granite.AddCylinder(
			[3]float64{px, chudaiTop, pz},
			[3]float64{px, fireTop, pz},
			0.036, 0.032, 6, true, true,
		)
	}
	// Translucent shoji washi inner screen and warm glowing emissive candle flame.
	bs.washi.AddCylinder(
		[3]float64{0, chudaiTop + 0.015, 0},
		[3]float64{0, fireTop - 0.015, 0},
		fireR*0.76, fireR*0.76, 6, true, true,
	)
	bs.iron.AddCylinder(
		[3]float64{0, chudaiTop, 0},
		[3]float64{0, chudaiTop + 0.03, 0},
		fireR*0.32, fireR*0.26, 10, false, true,
	)
	bs.ember.AddSphere(
		[3]float64{0, chudaiTop + (fireTop-chudaiTop)*0.45, 0},
		fireR*0.22, (fireTop-chudaiTop)*0.26, fireR*0.22, 8, 10,
	)

	// Sweeping six-sided upturned eaves roof (kasa).
	kasaTop := h * 0.90
	kasaR := min(w, d) * 0.50
	bs.granite.AddCylinder([3]float64{0, fireTop - 0.01, 0}, [3]float64{0, fireTop + 0.05, 0}, kasaR*1.02, kasaR*0.92, 6, true, false)
	bs.granite.AddCylinder([3]float64{0, fireTop + 0.05, 0}, [3]float64{0, kasaTop, 0}, kasaR*0.92, baseR*0.32, 6, false, true)
	// Upturned corner scroll tips (warabite) on each of the 6 roof hips.
	for i := range 6 {
		ang := float64(i) * math.Pi / 3.0
		tipX := math.Cos(ang) * kasaR * 0.98
		tipZ := math.Sin(ang) * kasaR * 0.98
		bs.granite.AddSphere([3]float64{tipX, fireTop + 0.045, tipZ}, 0.046, 0.042, 0.046, 6, 8)
	}

	// Sacred lotus-bud jewel finial (hoju) crowning the roof.
	hojuH := h - kasaTop
	hojuProfile := [][2]float64{
		{baseR * 0.30, 0.0},
		{baseR * 0.24, hojuH * 0.24},
		{baseR * 0.28, hojuH * 0.52},
		{baseR * 0.14, hojuH * 0.80},
		{0.005, hojuH},
	}
	bs.granite.AddLathe([3]float64{0, kasaTop, 0}, hojuProfile, 12, false, false)

	// Organic garden moss patches draped on the roof, plinth, and shoulder.
	for i := range 5 {
		ang := float64(i)*1.25 + rng.RangeF(-0.2, 0.2)
		mr := kasaR * rng.RangeF(0.45, 0.78)
		mx := math.Cos(ang) * mr
		mz := math.Sin(ang) * mr
		my := fireTop + 0.06 + (1.0-mr/kasaR)*(kasaTop-fireTop-0.06)
		bs.moss.AddSphere([3]float64{mx, my, mz}, 0.085, 0.028, 0.075, 5, 8)
	}
	for i := range 4 {
		ang := float64(i)*1.57 + rng.RangeF(-0.2, 0.2)
		bs.moss.AddSphere(
			[3]float64{math.Cos(ang) * baseR * 0.82, kisoH * 0.52, math.Sin(ang) * baseR * 0.82},
			0.09, 0.032, 0.08, 5, 8,
		)
	}
}

// -----------------------------------------------------------------------------
// 3. bamboo-fountain: Shishi-odoshi deer-scarer & tsukubai stone water basin
// -----------------------------------------------------------------------------

func teahBuildBambooFountain(bs *teahBuilderSet, w, d, h float64, rng *teahRNG) {
	// Circular mossy granite pebble bed and surrounding border stones.
	bedR := min(w, d) * 0.48
	bs.granite.AddCylinder([3]float64{0, 0, 0}, [3]float64{0, 0.06, 0}, bedR, bedR*0.96, 16, true, true)

	// Carved tsukubai stone water basin at front center.
	basinC := [3]float64{0, 0.05, d * 0.10}
	basinR := min(w, d) * 0.26
	basinH := h * 0.44
	basinProfile := [][2]float64{
		{basinR * 0.82, 0.0},
		{basinR * 1.02, basinH * 0.45},
		{basinR * 0.96, basinH},
		{basinR * 0.72, basinH},
		{basinR * 0.64, basinH * 0.58},
		{0.02, basinH * 0.52},
	}
	bs.granite.AddLathe(basinC, basinProfile, 16, true, false)

	// Clear reflective water filling the basin.
	waterY := basinC[1] + basinH*0.86
	bs.water.AddCylinder(
		[3]float64{basinC[0], waterY - 0.015, basinC[2]},
		[3]float64{basinC[0], waterY, basinC[2]},
		basinR*0.72, basinR*0.72, 16, false, true,
	)

	// Upright segmented green bamboo water supply column (kakehi) behind basin.
	colZ := -d * 0.24
	teahAddBambooStalk(bs, [3]float64{0, 0.04, colZ}, [3]float64{0, h, colZ}, 0.046, 3)
	// Horizontal bamboo spout projecting over the basin.
	spoutY := h * 0.82
	teahAddBambooStalk(bs, [3]float64{0, spoutY, colZ - 0.04}, [3]float64{0, spoutY - 0.05, basinC[2] - 0.02}, 0.028, 2)
	// Dark cedar/iron lashings binding the spout joint.
	bs.cedar.AddTorus([3]float64{0, spoutY - 0.01, colZ}, 0.052, 0.012, 12, 6, 0, 0, 0)

	// Translucent falling water stream into the clapper / basin.
	bs.water.AddCylinder(
		[3]float64{0, waterY, basinC[2] - 0.02},
		[3]float64{0, spoutY - 0.06, basinC[2] - 0.02},
		0.012, 0.008, 8, false, false,
	)

	// Pivoted rocking shishi-odoshi bamboo clapper on forked side posts.
	pivX := w * 0.22
	pivY := h * 0.42
	pivZ := -d * 0.04
	teahAddBambooStalk(bs, [3]float64{pivX - 0.08, 0.04, pivZ}, [3]float64{pivX - 0.08, pivY + 0.05, pivZ}, 0.022, 2)
	teahAddBambooStalk(bs, [3]float64{pivX + 0.08, 0.04, pivZ}, [3]float64{pivX + 0.08, pivY + 0.05, pivZ}, 0.022, 2)
	bs.bamboo.AddCylinder(
		[3]float64{pivX - 0.11, pivY, pivZ},
		[3]float64{pivX + 0.11, pivY, pivZ},
		0.010, 0.010, 8, true, true,
	)
	// Tilted rocking tube resting against a granite striking stone.
	teahAddBambooStalk(
		bs,
		[3]float64{pivX, pivY - 0.12, pivZ - 0.22},
		[3]float64{pivX, pivY + 0.14, pivZ + 0.22},
		0.032, 2,
	)
	bs.granite.AddSphere([3]float64{pivX, 0.12, pivZ - 0.24}, 0.095, 0.085, 0.085, 6, 8)

	// Hinoki wooden water ladle (hishaku) resting across the basin rim.
	ladleY := basinC[1] + basinH + 0.02
	bs.hinoki.AddCylinder(
		[3]float64{-0.10, ladleY, basinC[2] + 0.08},
		[3]float64{-0.10, ladleY + 0.065, basinC[2] + 0.08},
		0.042, 0.046, 12, true, true,
	)
	bs.bamboo.AddBeamBetween(
		[3]float64{-0.10, ladleY + 0.035, basinC[2] + 0.08},
		[3]float64{0.24, ladleY + 0.025, basinC[2] + 0.20},
		0.014, 0.010,
	)

	// Surrounding mossy garden boulders and moss mounds.
	for i := range 7 {
		ang := float64(i)*0.88 + rng.RangeF(-0.15, 0.15)
		rr := bedR * rng.RangeF(0.68, 0.90)
		rx := rng.RangeF(0.08, 0.14)
		ry := rng.RangeF(0.06, 0.11)
		px, pz := math.Cos(ang)*rr, math.Sin(ang)*rr
		bs.granite.AddSphere([3]float64{px, ry * 0.7, pz}, rx, ry, rx*0.88, 6, 8)
		if i%2 == 0 {
			bs.moss.AddSphere([3]float64{px, ry*1.25 + 0.01, pz}, rx*0.78, 0.028, rx*0.72, 5, 8)
		}
	}
}

// -----------------------------------------------------------------------------
// 4. engawa-deck: Raised hinoki veranda with kumiko shoji screens & stepping stone
// -----------------------------------------------------------------------------

func teahBuildEngawaDeck(bs *teahBuilderSet, w, d, h float64, rng *teahRNG) {
	hw, hd := w*0.5, d*0.5
	deckY := 0.42
	deckThick := 0.065

	// Granite foundation plinth stones (tsuka-ishi) & cedar support posts beneath the deck.
	postXs := []float64{-hw + 0.22, -hw * 0.34, hw * 0.34, hw - 0.22}
	for _, px := range postXs {
		for _, pz := range []float64{-hd + 0.28, hd - 0.42} {
			bs.granite.AddFrustumBox(px, 0, pz, 0.24, 0.24, 0.18, 0.18, 0.12)
			bs.cedar.AddBox(px-0.06, 0.12, pz-0.06, px+0.06, deckY-deckThick, pz+0.06)
		}
	}
	// Under-deck longitudinal joist beams.
	bs.cedar.AddBox(-hw+0.12, deckY-deckThick-0.09, -hd+0.20, hw-0.12, deckY-deckThick, -hd+0.34)
	bs.cedar.AddBox(-hw+0.12, deckY-deckThick-0.09, hd-0.48, hw-0.12, deckY-deckThick, hd-0.34)

	// Hinoki cypress veranda floorboards running along X with plank seams.
	deckZ0, deckZ1 := -hd+0.10, hd-0.28
	numPlanks := 9
	plankD := (deckZ1 - deckZ0) / float64(numPlanks)
	for i := range numPlanks {
		z0 := deckZ0 + float64(i)*plankD + 0.004
		z1 := deckZ0 + float64(i+1)*plankD - 0.004
		bs.hinoki.AddBox(-hw, deckY-deckThick, z0, hw, deckY, z1)
	}
	// Front cedar fascia trim board.
	bs.cedar.AddBox(-hw, deckY-deckThick-0.03, deckZ1, hw, deckY+0.006, deckZ1+0.04)

	// Interior tatami strip behind the shoji rail.
	shojiZ := -hd + 0.56
	bs.tatami.AddBox(-hw+0.08, deckY, deckZ0, hw-0.08, deckY+0.032, shojiZ-0.04)
	bs.silk.AddBox(-hw+0.08, deckY+0.028, shojiZ-0.07, hw-0.08, deckY+0.036, shojiZ-0.04)

	// Corner hinoki structural pillars and overhead eaves lintel beam (kamoi).
	eaveY := h - 0.26
	for _, px := range []float64{-hw + 0.14, hw - 0.14} {
		bs.hinoki.AddBox(px-0.075, deckY, shojiZ-0.075, px+0.075, eaveY, shojiZ+0.075)
		bs.hinoki.AddBox(px-0.07, deckY, deckZ1-0.14, px+0.07, eaveY, deckZ1)
	}
	bs.cedar.AddBox(-hw-0.08, eaveY, shojiZ-0.12, hw+0.08, eaveY+0.14, shojiZ+0.12)
	bs.cedar.AddBox(-hw-0.10, eaveY, deckZ1-0.18, hw+0.10, eaveY+0.14, deckZ1+0.08)

	// Sloped overhanging veranda eaves rafters and roof boards.
	numRafters := 11
	for i := range numRafters {
		t := float64(i) / float64(numRafters-1)
		rx := -hw - 0.06 + t*(w+0.12)
		bs.hinoki.AddBeamBetween(
			[3]float64{rx, h - 0.06, -hd},
			[3]float64{rx, eaveY + 0.06, hd + 0.05},
			0.055, 0.075,
		)
	}
	bs.cedar.AddOrientedBox([3]float64{0, h - 0.06, 0.02}, [3]float64{w + 0.28, 0.055, d + 0.18}, 0.11, 0, 0)

	// Sliding kumiko-lattice shoji screen panels across the rear rail.
	bs.hinoki.AddBox(-hw+0.14, deckY, shojiZ-0.04, hw-0.14, deckY+0.03, shojiZ+0.04)
	panelCount := 4
	innerW := (w - 0.44) / float64(panelCount)
	panelH := eaveY - deckY - 0.03
	for p := range panelCount {
		px0 := -hw + 0.22 + float64(p)*innerW
		px1 := px0 + innerW - 0.015
		pz := shojiZ + float64(p%2)*0.024 - 0.012
		// Outer cedar stiles and rails.
		bs.cedar.AddBox(px0, deckY+0.03, pz-0.014, px0+0.038, eaveY, pz+0.014)
		bs.cedar.AddBox(px1-0.038, deckY+0.03, pz-0.014, px1, eaveY, pz+0.014)
		bs.cedar.AddBox(px0, deckY+0.03, pz-0.014, px1, deckY+0.32, pz+0.014)
		bs.cedar.AddBox(px0, eaveY-0.042, pz-0.014, px1, eaveY, pz+0.014)
		// Translucent washi paper sheet.
		bs.washi.AddBox(px0+0.036, deckY+0.32, pz-0.004, px1-0.036, eaveY-0.042, pz+0.004)
		// Kumiko grid muntins.
		for k := 1; k <= 3; k++ {
			kx := px0 + 0.038 + float64(k)*(innerW-0.091)/4.0
			bs.hinoki.AddBox(kx-0.007, deckY+0.32, pz-0.011, kx+0.007, eaveY-0.042, pz+0.011)
		}
		for r := 1; r <= 5; r++ {
			ky := deckY + 0.32 + float64(r)*(panelH-0.362)/6.0
			bs.hinoki.AddBox(px0+0.038, ky-0.007, pz-0.011, px1-0.038, ky+0.007, pz+0.011)
		}
	}

	// Low bamboo balustrade railing along the left & right veranda returns.
	railY := deckY + 0.56
	for _, sx := range []float64{-hw + 0.14, hw - 0.14} {
		teahAddBambooStalk(bs, [3]float64{sx, railY, shojiZ + 0.06}, [3]float64{sx, railY, deckZ1 - 0.08}, 0.022, 2)
		teahAddBambooStalk(bs, [3]float64{sx, deckY + 0.28, shojiZ + 0.06}, [3]float64{sx, deckY + 0.28, deckZ1 - 0.08}, 0.018, 2)
	}

	// Kutsunugi-ishi flat granite shoe-removing stepping stone in front of the veranda.
	stepZ := deckZ1 + 0.24
	stepJitter := rng.RangeF(-0.04, 0.04)
	bs.granite.AddFrustumBox(stepJitter, 0, stepZ, 0.86, 0.46, 0.78, 0.40, 0.20)
	bs.moss.AddSphere([3]float64{stepJitter - 0.36, 0.06, stepZ + 0.14}, 0.10, 0.035, 0.09, 5, 8)
	bs.moss.AddSphere([3]float64{stepJitter + 0.38, 0.05, stepZ - 0.10}, 0.09, 0.030, 0.08, 5, 8)
}

// -----------------------------------------------------------------------------
// 5. tokonoma-alcove: Chashitsu display alcove with kakejiku scroll & ikebana
// -----------------------------------------------------------------------------

func teahBuildTokonomaAlcove(bs *teahBuilderSet, w, d, h float64, rng *teahRNG) {
	hw, hd := w*0.5, d*0.5
	daisH := 0.18

	// Raised hinoki/cedar toko-ita alcove dais platform and front dark cedar trim (toko-kamachi).
	bs.hinoki.AddBox(-hw, 0, -hd, hw, daisH, hd-0.06)
	bs.cedar.AddBox(-hw, 0, hd-0.08, hw, daisH+0.012, hd)
	// Woven tatami inlay inside main display bay.
	bs.tatami.AddBox(-hw+0.12, daisH-0.005, -hd+0.12, hw*0.24, daisH+0.022, hd-0.12)
	bs.silk.AddBox(-hw+0.12, daisH+0.018, hd-0.15, hw*0.24, daisH+0.025, hd-0.12)

	// Rear enclosure wall and left/right wing walls in warm plaster-toned washi/hinoki framing.
	bs.hinoki.AddBox(-hw, daisH, -hd, hw, h, -hd+0.08)
	bs.hinoki.AddBox(-hw, daisH, -hd, -hw+0.08, h, hd)
	bs.hinoki.AddBox(hw-0.08, daisH, -hd, hw, h, hd)
	// Overhead recessed ceiling soffit and dark cedar drop beam (otoshigake).
	bs.cedar.AddBox(-hw, h-0.14, -hd, hw, h, hd)
	bs.cedar.AddBox(-hw, h-0.36, hd-0.08, hw, h-0.14, hd)

	// Natural slightly-curved tokobashira main pillar dividing display bay and staggered shelves.
	pilX := hw * 0.28
	pilZ := hd - 0.10
	segs := 8
	for i := range segs {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		y0 := daisH + t0*(h-0.14-daisH)
		y1 := daisH + t1*(h-0.14-daisH)
		ox0 := math.Sin(t0*math.Pi) * 0.032
		ox1 := math.Sin(t1*math.Pi) * 0.032
		bs.cedar.AddCylinder([3]float64{pilX + ox0, y0, pilZ}, [3]float64{pilX + ox1, y1, pilZ}, 0.056, 0.054, 10, false, false)
	}

	// Hanging kakejiku silk calligraphy scroll centered in the main display bay.
	scrollX := -hw * 0.34
	scrollZ := -hd + 0.105
	scrollW := w * 0.24
	scrollTop := h - 0.44
	scrollBot := daisH + 0.56
	// Outer brocade silk border.
	bs.silk.AddBox(scrollX-scrollW*0.5, scrollBot, scrollZ, scrollX+scrollW*0.5, scrollTop, scrollZ+0.012)
	// Inner washi calligraphy paper panel.
	bs.washi.AddBox(scrollX-scrollW*0.36, scrollBot+0.14, scrollZ+0.008, scrollX+scrollW*0.36, scrollTop-0.14, scrollZ+0.018)
	// Dark cedar roller rods (jiku) at top and bottom with hanging cord.
	bs.cedar.AddCylinder(
		[3]float64{scrollX - scrollW*0.56, scrollBot, scrollZ + 0.012},
		[3]float64{scrollX + scrollW*0.56, scrollBot, scrollZ + 0.012},
		0.016, 0.016, 10, true, true,
	)
	bs.cedar.AddCylinder(
		[3]float64{scrollX - scrollW*0.54, scrollTop, scrollZ + 0.012},
		[3]float64{scrollX + scrollW*0.54, scrollTop, scrollZ + 0.012},
		0.012, 0.012, 10, true, true,
	)
	bs.cedar.AddBeamBetween([3]float64{scrollX - scrollW*0.38, scrollTop, scrollZ + 0.012}, [3]float64{scrollX, scrollTop + 0.14, scrollZ + 0.012}, 0.006, 0.006)
	bs.cedar.AddBeamBetween([3]float64{scrollX + scrollW*0.38, scrollTop, scrollZ + 0.012}, [3]float64{scrollX, scrollTop + 0.14, scrollZ + 0.012}, 0.006, 0.006)

	// Glazed raku ceramic ikebana vase on a dark lacquer stand with stylized branch & foliage.
	vaseX := scrollX + w*0.18
	vaseZ := 0.04
	bs.cedar.AddBox(vaseX-0.13, daisH+0.02, vaseZ-0.13, vaseX+0.13, daisH+0.05, vaseZ+0.13)
	vaseProfile := [][2]float64{
		{0.055, 0.0},
		{0.095, 0.10},
		{0.088, 0.22},
		{0.042, 0.30},
		{0.052, 0.35},
	}
	bs.ceramic.AddLathe([3]float64{vaseX, daisH + 0.05, vaseZ}, vaseProfile, 14, true, false)
	// Twisting ikebana branch and foliage clusters.
	b0 := [3]float64{vaseX, daisH + 0.36, vaseZ}
	b1 := [3]float64{vaseX - 0.10, daisH + 0.58, vaseZ + 0.04}
	b2 := [3]float64{vaseX + 0.06, daisH + 0.78, vaseZ - 0.02}
	b3 := [3]float64{vaseX - 0.18, daisH + 0.72, vaseZ + 0.06}
	bs.cedar.AddCylinder(b0, b1, 0.011, 0.008, 6, true, true)
	bs.cedar.AddCylinder(b1, b2, 0.008, 0.005, 6, true, true)
	bs.cedar.AddCylinder(b1, b3, 0.007, 0.004, 6, true, true)
	for _, bp := range [][3]float64{b2, b3, {vaseX - 0.04, daisH + 0.68, vaseZ + 0.03}} {
		jitter := rng.RangeF(-0.015, 0.015)
		bs.moss.AddSphere([3]float64{bp[0] + jitter, bp[1], bp[2]}, 0.065, 0.042, 0.058, 6, 8)
	}

	// Chigaidana staggered display shelves in the right bay (pilX to hw-0.08).
	shelfX0 := pilX + 0.05
	shelfX1 := hw - 0.08
	midX := 0.5 * (shelfX0 + shelfX1)
	shelfY1 := daisH + 0.78
	shelfY2 := daisH + 1.12
	bs.cedar.AddBox(shelfX0, shelfY1, -hd+0.08, midX+0.12, shelfY1+0.032, hd-0.22)
	bs.cedar.AddBox(midX-0.08, shelfY2, -hd+0.08, shelfX1, shelfY2+0.032, hd-0.22)
	bs.cedar.AddBox(midX-0.02, shelfY1+0.032, -hd+0.24, midX+0.02, shelfY2, -hd+0.28)
	// Decorative raku tea bowl & cast-iron incense burner (koro) on the staggered shelves.
	teahAddChawan(bs, [3]float64{shelfX0 + (midX-shelfX0)*0.55, shelfY1 + 0.032, -0.06}, 1.08)
	bs.iron.AddSphere([3]float64{midX + (shelfX1-midX)*0.52, shelfY2 + 0.095, -0.06}, 0.062, 0.055, 0.062, 8, 10)
	bs.iron.AddCylinder(
		[3]float64{midX + (shelfX1-midX)*0.52, shelfY2 + 0.032, -0.06},
		[3]float64{midX + (shelfX1-midX)*0.52, shelfY2 + 0.062, -0.06},
		0.044, 0.052, 10, true, false,
	)
}

// -----------------------------------------------------------------------------
// 6. tea-hearth: Sunken irori/ro charcoal hearth with jizai-kagi pothook & tetsubin
// -----------------------------------------------------------------------------

func teahBuildTeaHearth(bs *teahBuilderSet, w, d, h float64, rng *teahRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.14
	pitW := w * 0.44
	pitD := d * 0.44
	hpw, hpd := pitW*0.5, pitD*0.5

	// Surrounding tatami floor frame around the sunken square hearth pit.
	bs.tatami.AddBox(-hw, 0, -hd, hw, floorH, -hpd-0.06)
	bs.tatami.AddBox(-hw, 0, hpd+0.06, hw, floorH, hd)
	bs.tatami.AddBox(-hw, 0, -hpd-0.06, -hpw-0.06, floorH, hpd+0.06)
	bs.tatami.AddBox(hpw+0.06, 0, -hpd-0.06, hw, floorH, hpd+0.06)

	// Dark aged cedar hearth collar frame (ro-buchi) lipping the pit.
	collarTop := floorH + 0.045
	bs.cedar.AddBox(-hpw-0.08, 0, -hpd-0.08, hpw+0.08, collarTop, -hpd)
	bs.cedar.AddBox(-hpw-0.08, 0, hpd, hpw+0.08, collarTop, hpd+0.08)
	bs.cedar.AddBox(-hpw-0.08, 0, -hpd, -hpw, collarTop, hpd)
	bs.cedar.AddBox(hpw, 0, -hpd, hpw+0.08, collarTop, hpd)

	// Sunken ash bed inside the hearth pit.
	ashY := 0.065
	bs.granite.AddBox(-hpw, 0, -hpd, hpw, ashY, hpd)

	// Glowing binchotan charcoal logs and warm embers arranged in the center.
	for i := range 6 {
		ang := float64(i)*math.Pi/3.0 + rng.RangeF(-0.12, 0.12)
		dist := 0.06 + rng.RangeF(0, 0.05)
		cx := math.Cos(ang) * dist
		cz := math.Sin(ang) * dist
		bs.iron.AddOrientedBox([3]float64{cx, ashY + 0.025, cz}, [3]float64{0.16, 0.042, 0.042}, 0.14, ang, 0.12)
	}
	for i := range 5 {
		ang := float64(i)*1.25 + 0.3
		r := 0.045 * float64(i%3)
		bs.ember.AddSphere([3]float64{math.Cos(ang) * r, ashY + 0.032, math.Sin(ang) * r}, 0.048, 0.026, 0.044, 6, 8)
	}

	// Cast-iron trivet ring (gotoku) standing on three legs over the embers.
	trivY := ashY + 0.13
	bs.iron.AddTorus([3]float64{0, trivY, 0}, 0.13, 0.012, 16, 6, 0, 0, 0)
	for i := range 3 {
		ang := float64(i) * 2.0 * math.Pi / 3.0
		lx, lz := math.Cos(ang)*0.13, math.Sin(ang)*0.13
		bs.iron.AddCylinder([3]float64{lx * 1.15, ashY, lz * 1.15}, [3]float64{lx, trivY + 0.02, lz}, 0.012, 0.010, 6, true, true)
	}

	// Overhead timber gantry frame holding the suspended bamboo jizai-kagi pothook.
	postX := hw - 0.16
	bs.hinoki.AddBox(-postX-0.055, floorH, -0.055, -postX+0.055, h-0.10, 0.055)
	bs.hinoki.AddBox(postX-0.055, floorH, -0.055, postX+0.055, h-0.10, 0.055)
	bs.cedar.AddBox(-postX-0.10, h-0.12, -0.075, postX+0.10, h, 0.075)

	// Adjustable bamboo pothook shaft (jizai-kagi), iron hook, and decorative wooden fish counterweight (yoko-gi).
	kettleY := trivY + 0.08
	teahAddBambooStalk(bs, [3]float64{0, kettleY + 0.44, 0}, [3]float64{0, h - 0.12, 0}, 0.028, 3)
	bs.iron.AddCylinder([3]float64{0, kettleY + 0.26, 0}, [3]float64{0, kettleY + 0.46, 0}, 0.011, 0.011, 8, true, true)
	// Carved cedar fish counterweight (yoko-gi) pierced by the bamboo shaft.
	fishY := kettleY + 0.62
	bs.cedar.AddSphere([3]float64{0.03, fishY, 0}, 0.16, 0.052, 0.034, 8, 12)
	bs.cedar.AddOrientedBox([3]float64{-0.14, fishY, 0}, [3]float64{0.09, 0.09, 0.022}, 0, 0, 0.78)

	// Cast-iron tetsubin kettle hanging over the glowing charcoal hearth.
	teahAddTetsubin(bs, [3]float64{0, kettleY, 0}, 1.18)

	// Ceramic tea bowls and bamboo ladle resting on the tatami edge.
	teahAddChawan(bs, [3]float64{-hpw - 0.24, floorH, hpd - 0.06}, 1.0)
	teahAddChawan(bs, [3]float64{hpw + 0.24, floorH, hpd - 0.10}, 0.96)
	bs.bamboo.AddBeamBetween(
		[3]float64{-hpw - 0.28, floorH + 0.02, -hpd + 0.10},
		[3]float64{-hpw - 0.12, floorH + 0.02, hpd - 0.26},
		0.014, 0.012,
	)
}

// -----------------------------------------------------------------------------
// 7. garden-bridge: Arched wooden taiko-bashi zen garden footbridge over pond
// -----------------------------------------------------------------------------

func teahBuildGardenBridge(bs *teahBuilderSet, w, d, h float64, rng *teahRNG) {
	hw, hd := w*0.5, d*0.5
	pondH := 0.07

	// Shallow granite koi pond basin with reflective clear water underneath the arch.
	bs.granite.AddBox(-hw*0.92, 0, -hd*0.98, hw*0.92, 0.028, hd*0.98)
	bs.water.AddBox(-hw*0.86, 0.028, -hd*0.90, hw*0.86, pondH, hd*0.90)

	// Granite abutment foundation stones at both ends of the bridge.
	abutW := 0.56
	bs.granite.AddFrustumBox(-hw+abutW*0.5, 0, 0, abutW, d*0.88, abutW*0.88, d*0.80, 0.26)
	bs.granite.AddFrustumBox(hw-abutW*0.5, 0, 0, abutW, d*0.88, abutW*0.88, d*0.80, 0.26)

	// Arch height profile function across span [-spanX, spanX].
	spanX := hw - 0.16
	archBaseY := 0.24
	archRise := h * 0.36
	archY := func(x float64) float64 {
		u := teahClamp(x/spanX, -1.0, 1.0)
		return archBaseY + archRise*math.Cos(u*math.Pi*0.5)
	}

	// Curved dark cedar stringer beams supporting the deck.
	segs := 14
	deckHalfD := d * 0.38
	for _, bz := range []float64{-deckHalfD + 0.08, 0, deckHalfD - 0.08} {
		for i := range segs {
			x0 := -spanX + float64(i)*(2.0*spanX)/float64(segs)
			x1 := -spanX + float64(i+1)*(2.0*spanX)/float64(segs)
			bs.cedar.AddBeamBetween(
				[3]float64{x0, archY(x0) - 0.07, bz},
				[3]float64{x1, archY(x1) - 0.07, bz},
				0.10, 0.12,
			)
		}
	}

	// Cambered hinoki timber deck planks following the arch slope.
	numPlanks := 22
	plankW := (2.0 * spanX) / float64(numPlanks)
	for i := range numPlanks {
		xc := -spanX + (float64(i)+0.5)*plankW
		yc := archY(xc)
		dy := archY(xc+0.05) - archY(xc-0.05)
		slope := math.Atan2(dy, 0.10)
		bs.hinoki.AddOrientedBox([3]float64{xc, yc, 0}, [3]float64{plankW * 0.88, 0.048, deckHalfD * 2.04}, 0, 0, slope)
	}

	// Vertical balustrade posts with cast-iron giboshi onion-finial caps & curved handrails.
	postCount := 5
	railH := h * 0.44
	for _, side := range []float64{-1, 1} {
		rz := side * (deckHalfD - 0.04)
		var prevTop, prevMid [3]float64
		for i := range postCount {
			t := float64(i) / float64(postCount-1)
			px := -spanX*0.92 + t*(2.0*spanX*0.92)
			py := archY(px)
			postTopY := py + railH
			bs.cedar.AddBox(px-0.048, py-0.02, rz-0.048, px+0.048, postTopY, rz+0.048)
			// Cast-iron giboshi finial cap on each post.
			giboshi := [][2]float64{
				{0.056, 0.0},
				{0.058, 0.04},
				{0.036, 0.07},
				{0.050, 0.11},
				{0.005, 0.16},
			}
			bs.iron.AddLathe([3]float64{px, postTopY, rz}, giboshi, 10, false, false)

			curTop := [3]float64{px, postTopY - 0.06, rz}
			curMid := [3]float64{px, py + railH*0.48, rz}
			if i > 0 {
				bs.hinoki.AddBeamBetween(prevTop, curTop, 0.072, 0.058)
				bs.hinoki.AddBeamBetween(prevMid, curMid, 0.052, 0.042)
			}
			prevTop = curTop
			prevMid = curMid
		}
	}

	// Mossy granite rocks & stepping boulders along the pond banks.
	for i := range 8 {
		side := 1.0
		if i%2 == 0 {
			side = -1.0
		}
		px := -hw*0.65 + float64(i)*hw*0.18 + rng.RangeF(-0.08, 0.08)
		pz := side * (deckHalfD + 0.18 + rng.RangeF(0.0, 0.14))
		rx := rng.RangeF(0.11, 0.18)
		ry := rng.RangeF(0.08, 0.14)
		bs.granite.AddSphere([3]float64{px, ry * 0.6, pz}, rx, ry, rx*0.85, 6, 8)
		bs.moss.AddSphere([3]float64{px, ry*1.12 + 0.01, pz}, rx*0.76, 0.032, rx*0.70, 5, 8)
	}
}

// -----------------------------------------------------------------------------
// 8. zen-teahouse: Full assembled chashitsu pavilion & zen garden courtyard
// -----------------------------------------------------------------------------

func teahBuildZenTeahouse(bs *teahBuilderSet, w, d, h float64, rng *teahRNG) {
	hw, hd := w*0.5, d*0.5

	// 1. Zen garden courtyard plinth, gravel/granite apron, and front koi pond.
	bs.granite.AddBox(-hw, 0, -hd, hw, 0.06, hd)
	pondZ0, pondZ1 := 0.85, hd-0.45
	bs.water.AddBox(-hw+0.55, 0.06, pondZ0, hw-0.55, 0.12, pondZ1)
	// Mossy garden banks framing the koi pond.
	for _, bx := range []float64{-hw + 0.65, -hw * 0.55, hw * 0.55, hw - 0.65} {
		bs.granite.AddSphere([3]float64{bx, 0.14, pondZ0 + 0.35}, 0.42, 0.16, 0.36, 6, 10)
		bs.moss.AddSphere([3]float64{bx, 0.24, pondZ0 + 0.35}, 0.36, 0.07, 0.30, 5, 10)
	}

	// 2. Main chashitsu teahouse pavilion platform situated in the rear half.
	pavW := w * 0.72
	pavD := d * 0.52
	pavZ := -hd + pavD*0.5 + 0.45
	floorY := 0.48
	hpw, hpd := pavW*0.5, pavD*0.5

	// Foundation granite stones & dark cedar under-frame.
	for _, sx := range []float64{-hpw + 0.25, 0, hpw - 0.25} {
		for _, sz := range []float64{pavZ - hpd + 0.25, pavZ + hpd - 0.25} {
			bs.granite.AddFrustumBox(sx, 0.06, sz, 0.36, 0.36, 0.28, 0.28, 0.16)
			bs.cedar.AddBox(sx-0.09, 0.22, sz-0.09, sx+0.09, floorY-0.06, sz+0.09)
		}
	}
	bs.hinoki.AddBox(-hpw, floorY-0.08, pavZ-hpd, hpw, floorY, pavZ+hpd)
	// Interior woven tatami room floor.
	bs.tatami.AddBox(-hpw+0.35, floorY, pavZ-hpd+0.35, hpw-0.35, floorY+0.035, pavZ+hpd-0.95)

	// Corner and intermediate hinoki timber pavilion posts.
	eaveY := h * 0.66
	for _, sx := range []float64{-hpw + 0.24, -hpw * 0.38, hpw * 0.38, hpw - 0.24} {
		bs.hinoki.AddBox(sx-0.085, floorY, pavZ-hpd+0.20, sx+0.085, eaveY, pavZ-hpd+0.37)
	}
	for _, sx := range []float64{-hpw + 0.24, hpw - 0.24} {
		bs.hinoki.AddBox(sx-0.085, floorY, pavZ+hpd-0.37, sx+0.085, eaveY, pavZ+hpd-0.20)
	}
	// Rear & side plaster/washi enclosure walls with cedar timber framing.
	bs.washi.AddBox(-hpw+0.32, floorY+0.04, pavZ-hpd+0.26, hpw-0.32, eaveY-0.08, pavZ-hpd+0.31)
	bs.washi.AddBox(-hpw+0.26, floorY+0.04, pavZ-hpd+0.32, -hpw+0.31, eaveY-0.08, pavZ+hpd-0.85)
	bs.washi.AddBox(hpw-0.31, floorY+0.04, pavZ-hpd+0.32, hpw-0.26, eaveY-0.08, pavZ+hpd-0.85)
	// Overhead perimeter eaves beams (nageshi / keta).
	bs.cedar.AddBox(-hpw-0.12, eaveY-0.06, pavZ-hpd+0.14, hpw+0.12, eaveY+0.12, pavZ-hpd+0.42)
	bs.cedar.AddBox(-hpw-0.12, eaveY-0.06, pavZ+hpd-0.42, hpw+0.12, eaveY+0.12, pavZ+hpd-0.14)
	bs.cedar.AddBox(-hpw+0.14, eaveY-0.06, pavZ-hpd+0.14, -hpw+0.42, eaveY+0.12, pavZ+hpd-0.14)
	bs.cedar.AddBox(hpw-0.42, eaveY-0.06, pavZ-hpd+0.14, hpw-0.14, eaveY+0.12, pavZ+hpd-0.14)

	// Sweeping hip-and-gable (irimoya) teahouse roof with wide overhanging eaves & ridge beam.
	roofW := pavW + 1.45
	roofD := pavD + 1.45
	ridgeY := h - 0.12
	roofBotY := eaveY + 0.04
	roofMidY := roofBotY + (ridgeY-roofBotY)*0.56
	// Lower flared eaves skirt.
	bs.cedar.AddFrustumBox(0, roofBotY, pavZ, roofW, roofD, roofW*0.74, roofD*0.64, roofMidY-roofBotY)
	// Upper gabled roof pitch.
	bs.cedar.AddFrustumBox(0, roofMidY, pavZ, roofW*0.74, roofD*0.64, roofW*0.52, 0.24, ridgeY-roofMidY)
	// Main ridge beam (mune) and end finial tiles (onigawara).
	bs.granite.AddBox(-roofW*0.28, ridgeY-0.04, pavZ-0.16, roofW*0.28, h, pavZ+0.16)
	bs.granite.AddBox(-roofW*0.30, ridgeY-0.02, pavZ-0.19, -roofW*0.24, h+0.04, pavZ+0.19)
	bs.granite.AddBox(roofW*0.24, ridgeY-0.02, pavZ-0.19, roofW*0.30, h+0.04, pavZ+0.19)
	// Exposed hinoki soffit rafters under the front eaves.
	for i := range 13 {
		t := float64(i) / 12.0
		rx := -roofW*0.46 + t*roofW*0.92
		bs.hinoki.AddBeamBetween(
			[3]float64{rx, roofMidY - 0.14, pavZ + hpd*0.4},
			[3]float64{rx, roofBotY - 0.02, pavZ + roofD*0.48},
			0.06, 0.075,
		)
	}

	// 3. Composed front engawa-deck veranda along the pavilion's south facade.
	var engawa teahBuilderSet
	teahBuildEngawaDeck(&engawa, 4.20, 2.10, 2.75, rng)
	teahAppendSet(bs, &engawa, [3]float64{0, 0.06, pavZ + hpd - 0.15}, 0, 0, 0, 0.96)

	// 4. Composed tokonoma-alcove set against the rear interior wall.
	var toko teahBuilderSet
	teahBuildTokonomaAlcove(&toko, 2.40, 1.05, 2.45, rng)
	teahAppendSet(bs, &toko, [3]float64{-hpw * 0.34, floorY + 0.03, pavZ - hpd + 0.88}, 0, 0, 0, 0.92)

	// 5. Composed sunken tea-hearth inside the right chashitsu bay.
	var hearth teahBuilderSet
	teahBuildTeaHearth(&hearth, 1.65, 1.65, 2.10, rng)
	teahAppendSet(bs, &hearth, [3]float64{hpw * 0.34, floorY + 0.02, pavZ - 0.15}, 0, 0, 0, 0.88)

	// 6. Composed low tea-table setting in the left interior bay.
	var table teahBuilderSet
	teahBuildTeaTable(&table, 1.50, 1.25, 0.68, rng)
	teahAppendSet(bs, &table, [3]float64{-hpw * 0.32, floorY + 0.03, pavZ + 0.25}, 0, 0.08, 0, 0.92)

	// 7. Twin carved mossy stone-lanterns flanking the garden courtyard.
	var lanternL teahBuilderSet
	teahBuildStoneLantern(&lanternL, 0.85, 0.85, 1.85, rng)
	teahAppendSet(bs, &lanternL, [3]float64{-hw * 0.68, 0.06, 0.45}, 0, 0.28, 0, 0.96)

	var lanternR teahBuilderSet
	teahBuildStoneLantern(&lanternR, 0.85, 0.85, 1.85, rng)
	teahAppendSet(bs, &lanternR, [3]float64{hw * 0.68, 0.06, 0.45}, 0, -0.28, 0, 0.96)

	// 8. Shishi-odoshi bamboo-fountain water basin near the left veranda corner.
	var fountain teahBuilderSet
	teahBuildBambooFountain(&fountain, 1.20, 1.10, 0.95, rng)
	teahAppendSet(bs, &fountain, [3]float64{-hw * 0.44, 0.06, 1.35}, 0, 0.45, 0, 0.95)

	// 9. Arched wooden garden-bridge spanning across the front koi pond toward the engawa.
	var bridge teahBuilderSet
	teahBuildGardenBridge(&bridge, 4.40, 1.75, 1.65, rng)
	teahAppendSet(bs, &bridge, [3]float64{0.35, 0.06, 2.75}, 0, math.Pi*0.5, 0, 0.86)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with zen garden lighting
// -----------------------------------------------------------------------------

// BuildTeahouseSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// teahouse or zen garden GLB asset under style-matched lighting.
func BuildTeahouseSceneDoc(glbRelPath string, report TeahouseReport) *sceneformat.SceneDoc {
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
	camY := max(1.05, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := teahLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := teahResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = teahResolveStyle(DefaultTeahouseStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillInt
	expVal := float32(1.05)
	fogMaxOp := float32(0.38)

	modelID := "teahouse_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    teahRoundF32(camX),
			Y:    teahRoundF32(camY),
			PosZ: teahRoundF32(camZ),
			RotX: teahRoundF32(camPitch),
			RotY: teahRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "garden_key",
			Name: "Garden Key Light",
			X:    teahRoundF32(cx - dist*0.64),
			Y:    teahRoundF32(cy + dist*1.10),
			PosZ: teahRoundF32(cz + dist*0.60),
			RotX: -0.58,
			RotY: -0.62,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "lantern_fill",
			Name: "Lantern Warm Fill",
			X:    teahRoundF32(cx + spanX*0.70),
			Y:    teahRoundF32(max(1.8, spanY*0.80)),
			PosZ: teahRoundF32(cz - spanZ*0.52),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     teahRoundF32(max(14.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Teahouse " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Teahouse - " + report.Type,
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

// BuildTeahouseSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated teahouse asset.
func BuildTeahouseSceneYAML(glbRelPath string, report TeahouseReport) ([]byte, error) {
	doc := BuildTeahouseSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate teahouse scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode teahouse scene: %w", err)
	}
	return raw, nil
}

func teahLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(teahClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func teahRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
