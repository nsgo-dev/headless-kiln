package scenewrinkle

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

// Supported procedural alpine mountain chalet and ski-lodge interior prop presets for BuildChalet.
const (
	ChaletTypeStoneHearth       = "stone-hearth"
	ChaletTypeTimberDiningTable = "timber-dining-table"
	ChaletTypeAntlerChandelier  = "antler-chandelier"
	ChaletTypeSkiBootBench      = "ski-boot-bench"
	ChaletTypeFirewoodRack      = "firewood-rack"
	ChaletTypeLodgeSofa         = "lodge-sofa"
	ChaletTypeCuckooClockWall   = "cuckoo-clock-wall"
	ChaletTypeAlpineChalet      = "alpine-chalet"
)

// Supported material and lighting styles for BuildChalet.
const (
	ChaletStyleSwissPine    = "swiss-pine"
	ChaletStyleTyrolOak     = "tyrol-oak"
	ChaletStyleNordicBirch  = "nordic-birch"
	ChaletStyleGlacierSlate = "glacier-slate"
)

// Defaults for procedural alpine mountain chalet prop generation.
const (
	DefaultChaletType  = ChaletTypeStoneHearth
	DefaultChaletStyle = ChaletStyleSwissPine
	DefaultChaletSeed  = int64(1)
)

// ChaletTypes returns all 8 supported chalet prop presets in canonical order.
func ChaletTypes() []string {
	return []string{
		ChaletTypeStoneHearth,
		ChaletTypeTimberDiningTable,
		ChaletTypeAntlerChandelier,
		ChaletTypeSkiBootBench,
		ChaletTypeFirewoodRack,
		ChaletTypeLodgeSofa,
		ChaletTypeCuckooClockWall,
		ChaletTypeAlpineChalet,
	}
}

// ChaletStyles returns all 4 supported chalet styles in canonical order.
func ChaletStyles() []string {
	return []string{
		ChaletStyleSwissPine,
		ChaletStyleTyrolOak,
		ChaletStyleNordicBirch,
		ChaletStyleGlacierSlate,
	}
}

// ChaletOptions configures procedural alpine mountain chalet and ski-lodge
// interior prop generation. Generated assets rest flush on y = 0 with
// deterministic geometry, clean UVs, outward unit normals, tangents, and
// multi-material PBR slots.
type ChaletOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// ChaletReport summarizes a generated procedural chalet prop asset.
type ChaletReport struct {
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

type chltDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func chltDefaultDims(preset string) (chltDefaults, bool) {
	switch preset {
	case ChaletTypeStoneHearth:
		return chltDefaults{Width: 2.10, Depth: 1.05, Height: 2.85}, true
	case ChaletTypeTimberDiningTable:
		return chltDefaults{Width: 2.30, Depth: 1.45, Height: 0.96}, true
	case ChaletTypeAntlerChandelier:
		return chltDefaults{Width: 1.24, Depth: 1.24, Height: 1.15}, true
	case ChaletTypeSkiBootBench:
		return chltDefaults{Width: 1.46, Depth: 0.56, Height: 1.92}, true
	case ChaletTypeFirewoodRack:
		return chltDefaults{Width: 1.05, Depth: 0.46, Height: 1.12}, true
	case ChaletTypeLodgeSofa:
		return chltDefaults{Width: 2.25, Depth: 0.98, Height: 0.92}, true
	case ChaletTypeCuckooClockWall:
		return chltDefaults{Width: 0.88, Depth: 0.36, Height: 1.65}, true
	case ChaletTypeAlpineChalet:
		return chltDefaults{Width: 6.80, Depth: 5.60, Height: 3.35}, true
	default:
		return chltDefaults{}, false
	}
}

type chltStyleSpec struct {
	timberRGB     [3]float32
	timberRgh     float32
	stoneRGB      [3]float32
	stoneRgh      float32
	ironRGB       [3]float32
	ironRgh       float32
	ironMet       float32
	antlerRGB     [3]float32
	antlerRgh     float32
	leatherRGB    [3]float32
	leatherRgh    float32
	woolRGB       [3]float32
	woolCreamRGB  [3]float32
	firewoodRGB   [3]float32
	sootRGB       [3]float32
	flameRGB      [3]float32
	flameGain     float32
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

func chltResolveStyle(name string) (string, chltStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultChaletStyle
	}
	switch s {
	case ChaletStyleSwissPine:
		return s, chltStyleSpec{
			timberRGB:     [3]float32{0.64, 0.42, 0.21},
			timberRgh:     0.64,
			stoneRGB:      [3]float32{0.46, 0.45, 0.42},
			stoneRgh:      0.86,
			ironRGB:       [3]float32{0.14, 0.14, 0.15},
			ironRgh:       0.42,
			ironMet:       0.88,
			antlerRGB:     [3]float32{0.84, 0.78, 0.66},
			antlerRgh:     0.58,
			leatherRGB:    [3]float32{0.46, 0.24, 0.12},
			leatherRgh:    0.44,
			woolRGB:       [3]float32{0.66, 0.14, 0.14},
			woolCreamRGB:  [3]float32{0.92, 0.89, 0.82},
			firewoodRGB:   [3]float32{0.76, 0.60, 0.40},
			sootRGB:       [3]float32{0.10, 0.09, 0.09},
			flameRGB:      [3]float32{1.00, 0.68, 0.22},
			flameGain:     4.6,
			skyZenith:     "#243248",
			skyHorizon:    "#98a8bc",
			skyGround:     "#261e18",
			fogColor:      "#685c52",
			keyHex:        "#ffe0b2",
			fillHex:       "#a8c4e4",
			ambientHex:    "#5c4c3e",
			keyIntensity:  2.35,
			fillIntensity: 0.92,
			ambientInt:    0.44,
			iblInt:        0.58,
			fogDensity:    0.0018,
		}, nil
	case ChaletStyleTyrolOak:
		return s, chltStyleSpec{
			timberRGB:     [3]float32{0.34, 0.21, 0.12},
			timberRgh:     0.60,
			stoneRGB:      [3]float32{0.44, 0.40, 0.35},
			stoneRgh:      0.88,
			ironRGB:       [3]float32{0.20, 0.17, 0.14},
			ironRgh:       0.38,
			ironMet:       0.90,
			antlerRGB:     [3]float32{0.78, 0.71, 0.56},
			antlerRgh:     0.56,
			leatherRGB:    [3]float32{0.28, 0.14, 0.08},
			leatherRgh:    0.40,
			woolRGB:       [3]float32{0.16, 0.34, 0.20},
			woolCreamRGB:  [3]float32{0.89, 0.85, 0.76},
			firewoodRGB:   [3]float32{0.68, 0.52, 0.34},
			sootRGB:       [3]float32{0.09, 0.08, 0.08},
			flameRGB:      [3]float32{1.00, 0.60, 0.18},
			flameGain:     5.0,
			skyZenith:     "#1c202c",
			skyHorizon:    "#6c5846",
			skyGround:     "#1a140e",
			fogColor:      "#4c3e32",
			keyHex:        "#ffd496",
			fillHex:       "#96aac4",
			ambientHex:    "#4c3c2e",
			keyIntensity:  2.20,
			fillIntensity: 0.86,
			ambientInt:    0.40,
			iblInt:        0.52,
			fogDensity:    0.0022,
		}, nil
	case ChaletStyleNordicBirch:
		return s, chltStyleSpec{
			timberRGB:     [3]float32{0.80, 0.71, 0.56},
			timberRgh:     0.66,
			stoneRGB:      [3]float32{0.58, 0.59, 0.58},
			stoneRgh:      0.84,
			ironRGB:       [3]float32{0.18, 0.19, 0.21},
			ironRgh:       0.46,
			ironMet:       0.84,
			antlerRGB:     [3]float32{0.90, 0.87, 0.80},
			antlerRgh:     0.54,
			leatherRGB:    [3]float32{0.58, 0.36, 0.20},
			leatherRgh:    0.46,
			woolRGB:       [3]float32{0.22, 0.34, 0.52},
			woolCreamRGB:  [3]float32{0.95, 0.94, 0.90},
			firewoodRGB:   [3]float32{0.84, 0.74, 0.56},
			sootRGB:       [3]float32{0.12, 0.12, 0.13},
			flameRGB:      [3]float32{1.00, 0.78, 0.36},
			flameGain:     4.2,
			skyZenith:     "#466482",
			skyHorizon:    "#d0dde8",
			skyGround:     "#3a3834",
			fogColor:      "#b2c0cc",
			keyHex:        "#fff4e0",
			fillHex:       "#b8d4ee",
			ambientHex:    "#6e747a",
			keyIntensity:  2.48,
			fillIntensity: 1.02,
			ambientInt:    0.48,
			iblInt:        0.64,
			fogDensity:    0.0014,
		}, nil
	case ChaletStyleGlacierSlate:
		return s, chltStyleSpec{
			timberRGB:     [3]float32{0.38, 0.36, 0.34},
			timberRgh:     0.72,
			stoneRGB:      [3]float32{0.26, 0.29, 0.34},
			stoneRgh:      0.82,
			ironRGB:       [3]float32{0.12, 0.13, 0.16},
			ironRgh:       0.36,
			ironMet:       0.92,
			antlerRGB:     [3]float32{0.82, 0.82, 0.78},
			antlerRgh:     0.52,
			leatherRGB:    [3]float32{0.24, 0.19, 0.16},
			leatherRgh:    0.42,
			woolRGB:       [3]float32{0.52, 0.12, 0.18},
			woolCreamRGB:  [3]float32{0.90, 0.92, 0.94},
			firewoodRGB:   [3]float32{0.72, 0.58, 0.42},
			sootRGB:       [3]float32{0.08, 0.08, 0.10},
			flameRGB:      [3]float32{1.00, 0.72, 0.28},
			flameGain:     5.2,
			skyZenith:     "#101a2c",
			skyHorizon:    "#4a5e78",
			skyGround:     "#141820",
			fogColor:      "#344052",
			keyHex:        "#ffe4bc",
			fillHex:       "#8ab0d8",
			ambientHex:    "#384456",
			keyIntensity:  2.30,
			fillIntensity: 1.08,
			ambientInt:    0.38,
			iblInt:        0.56,
			fogDensity:    0.0024,
		}, nil
	default:
		return "", chltStyleSpec{}, fmt.Errorf("scene: unsupported chalet style %q (want one of: %s)", name, strings.Join(ChaletStyles(), ", "))
	}
}

type chltResolvedOpts struct {
	preset  string
	style   string
	palette chltStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims chltDefaults
	seed    int64
}

func chltIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func chltResolveOptions(opts ChaletOptions) (chltResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultChaletType
	}
	defs, ok := chltDefaultDims(preset)
	if !ok {
		return chltResolvedOpts{}, fmt.Errorf("scene: unsupported chalet type %q (want one of: %s)", opts.Type, strings.Join(ChaletTypes(), ", "))
	}

	styleName, pal, err := chltResolveStyle(opts.Style)
	if err != nil {
		return chltResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !chltIsPosFinite(w) {
		return chltResolvedOpts{}, fmt.Errorf("scene: chalet width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !chltIsPosFinite(d) {
		return chltResolvedOpts{}, fmt.Errorf("scene: chalet depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !chltIsPosFinite(h) {
		return chltResolvedOpts{}, fmt.Errorf("scene: chalet height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultChaletSeed
	}

	return chltResolvedOpts{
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

// chltRNG is a deterministic xorshift64* PRNG for chalet prop generation.
type chltRNG struct {
	state uint64
}

func chltNewRNG(seed int64) *chltRNG {
	s := uint64(seed) ^ 0x4348414c45543438
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &chltRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *chltRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *chltRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *chltRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// chltMeshBuilder accumulates geometry for one PBR material slot.
type chltMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type chltBuilderSet struct {
	timber    chltMeshBuilder
	stone     chltMeshBuilder
	iron      chltMeshBuilder
	antler    chltMeshBuilder
	leather   chltMeshBuilder
	wool      chltMeshBuilder
	woolCream chltMeshBuilder
	firewood  chltMeshBuilder
	soot      chltMeshBuilder
	flame     chltMeshBuilder
}

func (bs *chltBuilderSet) AllBuilders() []*chltMeshBuilder {
	return []*chltMeshBuilder{
		&bs.timber,
		&bs.stone,
		&bs.iron,
		&bs.antler,
		&bs.leather,
		&bs.wool,
		&bs.woolCream,
		&bs.firewood,
		&bs.soot,
		&bs.flame,
	}
}

func chltClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func chltVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func chltVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func chltVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func chltVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func chltVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func chltVecNorm(a [3]float64) [3]float64 {
	l := chltVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func chltToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func chltRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func chltPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *chltMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := chltVecSub(c, a)
	ac := chltVecSub(d, a)
	cr := chltVecCross(ab, ac)
	if chltVecLen(cr) < 1e-12 {
		return
	}
	n := chltVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := chltToVec3(n)
	b.Pos = append(b.Pos, chltToVec3(a), chltToVec3(c), chltToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv, chltPlanarUV(a, n, uvScale), chltPlanarUV(c, n, uvScale), chltPlanarUV(d, n, uvScale))
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *chltMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := chltVecSub(c, a)
	ad := chltVecSub(e, a)
	cr := chltVecCross(ab, ad)
	if chltVecLen(cr) < 1e-12 {
		b.AddTri(a, c, d, uvScale)
		b.AddTri(a, d, e, uvScale)
		return
	}
	n := chltVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := chltToVec3(n)
	b.Pos = append(b.Pos, chltToVec3(a), chltToVec3(c), chltToVec3(d), chltToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		chltPlanarUV(a, n, uvScale),
		chltPlanarUV(c, n, uvScale),
		chltPlanarUV(d, n, uvScale),
		chltPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *chltMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *chltMeshBuilder) AddOrientedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	xform := func(x, y, z float64) [3]float64 {
		return chltVecAdd(center, chltRotEuler([3]float64{x, y, z}, rx, ry, rz))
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

func (b *chltMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

		n0 := chltVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := chltVecNorm([3]float64{c1 * nr, ny, s1 * nr})

		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, chltToVec3(p00), chltToVec3(p01), chltToVec3(p11), chltToVec3(p10))
			b.Nrm = append(b.Nrm, chltToVec3(n0), chltToVec3(n0), chltToVec3(n1), chltToVec3(n1))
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

func (b *chltMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	axis := chltVecSub(c, a)
	length := chltVecLen(axis)
	if segs < 3 || length < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	dir := chltVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := chltVecNorm(chltVecCross(ref, dir))
	vAxis := chltVecNorm(chltVecCross(dir, uAxis))

	dr := rBot - rTop
	slopeLen := math.Sqrt(length*length + dr*dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	pt := func(origin [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return chltVecAdd(origin, chltVecAdd(chltVecScale(uAxis, r*ca), chltVecScale(vAxis, r*sa)))
	}
	nrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := chltVecAdd(chltVecScale(uAxis, ca), chltVecScale(vAxis, sa))
		return chltVecNorm(chltVecAdd(chltVecScale(rad, nRadial), chltVecScale(dir, nAxial)))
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
			b.Pos = append(b.Pos, chltToVec3(p00), chltToVec3(p10), chltToVec3(p11), chltToVec3(p01))
			b.Nrm = append(b.Nrm, chltToVec3(n0), chltToVec3(n1), chltToVec3(n1), chltToVec3(n0))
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

func (b *chltMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return chltVecNorm([3]float64{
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
				b.Pos = append(b.Pos, chltToVec3(p00), chltToVec3(p01), chltToVec3(p11), chltToVec3(p10))
				b.Nrm = append(b.Nrm,
					chltToVec3(nrm(phi0, th0)),
					chltToVec3(nrm(phi0, th1)),
					chltToVec3(nrm(phi1, th1)),
					chltToVec3(nrm(phi1, th0)),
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

func (b *chltMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := chltVecAdd(center, chltRotEuler(lp, rx, ry, rz))
		n := chltVecNorm(chltRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, chltToVec3(p00), chltToVec3(p01), chltToVec3(p11), chltToVec3(p10))
			b.Nrm = append(b.Nrm, chltToVec3(n00), chltToVec3(n01), chltToVec3(n11), chltToVec3(n10))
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

func (b *chltMeshBuilder) AddFlatRing(center [3]float64, innerR, outerR, thickness float64, segs int, rx, ry, rz float64) {
	if segs < 6 || outerR <= innerR || thickness < 1e-6 {
		return
	}
	hh := thickness * 0.5
	pt := func(r, y, ang float64) [3]float64 {
		lp := [3]float64{r * math.Cos(ang), y, r * math.Sin(ang)}
		return chltVecAdd(center, chltRotEuler(lp, rx, ry, rz))
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)

		inBot0 := pt(innerR, -hh, a0)
		inBot1 := pt(innerR, -hh, a1)
		inTop0 := pt(innerR, hh, a0)
		inTop1 := pt(innerR, hh, a1)

		outBot0 := pt(outerR, -hh, a0)
		outBot1 := pt(outerR, -hh, a1)
		outTop0 := pt(outerR, hh, a0)
		outTop1 := pt(outerR, hh, a1)

		b.AddQuad(inTop0, outTop0, outTop1, inTop1, 1.0)
		b.AddQuad(outBot0, inBot0, inBot1, outBot1, 1.0)
		b.AddQuad(outBot0, outBot1, outTop1, outTop0, 1.0)
		b.AddQuad(inBot1, inBot0, inTop0, inTop1, 1.0)
	}
}

func (b *chltMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := chltVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = chltToVec3(n)
		}
	}
}

func (b *chltMeshBuilder) InternalAppendFrom(src *chltMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := chltVecAdd(offset, chltRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := chltVecNorm(chltRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, chltToVec3(pr))
		b.Nrm = append(b.Nrm, chltToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func chltAppendSet(dst, src *chltBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func chltSetBoundsY(bs *chltBuilderSet) (float64, float64) {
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

// BuildChalet generates a deterministic procedural alpine mountain chalet or
// ski-lodge interior prop asset aligned flush to y = 0 with clean UVs, outward
// unit normals, tangents, and multi-material PBR slots.
func BuildChalet(opts ChaletOptions) (*scenemodel.Built, ChaletReport, error) {
	norm, err := chltResolveOptions(opts)
	if err != nil {
		return nil, ChaletReport{}, err
	}

	rng := chltNewRNG(norm.seed)
	var bs chltBuilderSet

	switch norm.preset {
	case ChaletTypeStoneHearth:
		chltBuildStoneHearth(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ChaletTypeTimberDiningTable:
		chltBuildTimberDiningTable(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ChaletTypeAntlerChandelier:
		chltBuildAntlerChandelier(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ChaletTypeSkiBootBench:
		chltBuildSkiBootBench(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ChaletTypeFirewoodRack:
		chltBuildFirewoodRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ChaletTypeLodgeSofa:
		chltBuildLodgeSofa(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ChaletTypeCuckooClockWall:
		chltBuildCuckooClockWall(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ChaletTypeAlpineChalet:
		chltBuildAlpineChalet(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := chltSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type chltSlot struct {
		name      string
		builder   *chltMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []chltSlot{
		{
			name:      "alpine_timber",
			builder:   &bs.timber,
			color:     math3d.Vec4{X: pal.timberRGB[0], Y: pal.timberRGB[1], Z: pal.timberRGB[2], W: 1.0},
			roughness: pal.timberRgh,
			metallic:  0.02,
		},
		{
			name:      "river_stone",
			builder:   &bs.stone,
			color:     math3d.Vec4{X: pal.stoneRGB[0], Y: pal.stoneRGB[1], Z: pal.stoneRGB[2], W: 1.0},
			roughness: pal.stoneRgh,
			metallic:  0.02,
		},
		{
			name:      "wrought_iron",
			builder:   &bs.iron,
			color:     math3d.Vec4{X: pal.ironRGB[0], Y: pal.ironRGB[1], Z: pal.ironRGB[2], W: 1.0},
			roughness: pal.ironRgh,
			metallic:  pal.ironMet,
		},
		{
			name:      "ivory_antler",
			builder:   &bs.antler,
			color:     math3d.Vec4{X: pal.antlerRGB[0], Y: pal.antlerRGB[1], Z: pal.antlerRGB[2], W: 1.0},
			roughness: pal.antlerRgh,
			metallic:  0.02,
		},
		{
			name:      "lodge_leather",
			builder:   &bs.leather,
			color:     math3d.Vec4{X: pal.leatherRGB[0], Y: pal.leatherRGB[1], Z: pal.leatherRGB[2], W: 1.0},
			roughness: pal.leatherRgh,
			metallic:  0.04,
		},
		{
			name:      "nordic_wool",
			builder:   &bs.wool,
			color:     math3d.Vec4{X: pal.woolRGB[0], Y: pal.woolRGB[1], Z: pal.woolRGB[2], W: 1.0},
			roughness: 0.90,
			metallic:  0.00,
		},
		{
			name:      "wool_cream",
			builder:   &bs.woolCream,
			color:     math3d.Vec4{X: pal.woolCreamRGB[0], Y: pal.woolCreamRGB[1], Z: pal.woolCreamRGB[2], W: 1.0},
			roughness: 0.88,
			metallic:  0.00,
		},
		{
			name:      "birch_firewood",
			builder:   &bs.firewood,
			color:     math3d.Vec4{X: pal.firewoodRGB[0], Y: pal.firewoodRGB[1], Z: pal.firewoodRGB[2], W: 1.0},
			roughness: 0.78,
			metallic:  0.00,
		},
		{
			name:      "dark_soot",
			builder:   &bs.soot,
			color:     math3d.Vec4{X: pal.sootRGB[0], Y: pal.sootRGB[1], Z: pal.sootRGB[2], W: 1.0},
			roughness: 0.94,
			metallic:  0.02,
		},
		{
			name:      "hearth_flame",
			builder:   &bs.flame,
			color:     math3d.Vec4{X: pal.flameRGB[0], Y: pal.flameRGB[1], Z: pal.flameRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.00,
			emissive: math3d.Vec3{
				X: pal.flameRGB[0] * pal.flameGain,
				Y: pal.flameRGB[1] * pal.flameGain,
				Z: pal.flameRGB[2] * pal.flameGain,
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
			return nil, ChaletReport{}, fmt.Errorf("scene: chalet %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, ChaletReport{}, fmt.Errorf("scene: chalet %q produced no geometry", norm.preset)
	}

	nodeName := "chalet_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, ChaletReport{}, err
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

	report := ChaletReport{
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
// Shared chalet sub-assembly helpers
// -----------------------------------------------------------------------------

// chltAddBirchLog adds a split birch firewood log with pale bark sleeve and
// lighter split heartwood end caps along the Z axis (or arbitrary endpoints).
func chltAddBirchLog(bs *chltBuilderSet, a, c [3]float64, radius float64) {
	bs.firewood.AddCylinderBetween(a, c, radius*0.96, radius*0.92, 8, true, true)
	// Outer pale birch bark band along the middle 88% of the log.
	dir := chltVecSub(c, a)
	p0 := chltVecAdd(a, chltVecScale(dir, 0.06))
	p1 := chltVecAdd(a, chltVecScale(dir, 0.94))
	bs.woolCream.AddCylinderBetween(p0, p1, radius*1.01, radius*0.97, 8, false, false)
}

// chltAddCandle adds a wrought iron candle cup, ivory wax pillar, and glowing flame bulb.
func chltAddCandle(bs *chltBuilderSet, base [3]float64, candleH, radius float64) {
	bs.iron.AddCylinder(base[0], base[1], base[2], radius*1.75, radius*1.95, 0.018, 12, true, true)
	bs.iron.AddTorus([3]float64{base[0], base[1] + 0.018, base[2]}, radius*1.85, 0.006, 12, 6, 0, 0, 0)
	bs.antler.AddCylinder(base[0], base[1]+0.016, base[2], radius, radius*0.94, candleH, 10, true, true)
	bs.soot.AddCylinder(base[0], base[1]+0.016+candleH, base[2], 0.0025, 0.002, 0.012, 6, false, true)
	bs.flame.AddSphere([3]float64{base[0], base[1] + 0.036 + candleH, base[2]}, radius*0.58, radius*1.25, radius*0.58, 6, 8)
}

// chltAddAntlerBranch adds a curved, multi-tine stag antler branching outward from root.
func chltAddAntlerBranch(bs *chltBuilderSet, root [3]float64, azim, length, baseR float64, rng *chltRNG) {
	ca, sa := math.Cos(azim), math.Sin(azim)
	tx, tz := -sa, ca
	segs := 5
	prev := root
	prevR := baseR
	for i := 1; i <= segs; i++ {
		t := float64(i) / float64(segs)
		out := length * t
		rise := length * (0.20*t + 0.34*t*t)
		sweep := length * 0.16 * math.Sin(t*math.Pi) * (1.0 + rng.RangeF(-0.12, 0.12))
		next := [3]float64{
			root[0] + ca*out + tx*sweep,
			root[1] + rise,
			root[2] + sa*out + tz*sweep,
		}
		nextR := baseR * (1.0 - 0.68*t)
		bs.antler.AddCylinderBetween(prev, next, prevR, nextR, 7, i == 1, i == segs)

		// Upward tines along the beam.
		if i == 2 || i == 3 || i == 4 {
			tineLen := length * (0.34 - 0.05*float64(i-2))
			sideSign := 1.0
			if i%2 == 0 {
				sideSign = -1.0
			}
			tineTip := [3]float64{
				next[0] + ca*tineLen*0.32 + tx*sideSign*tineLen*0.38,
				next[1] + tineLen*0.88,
				next[2] + sa*tineLen*0.32 + tz*sideSign*tineLen*0.38,
			}
			bs.antler.AddCylinderBetween(next, tineTip, nextR*0.82, 0.004, 6, false, true)
		}
		prev = next
		prevR = nextR
	}
}

// -----------------------------------------------------------------------------
// Preset 1: stone-hearth (Dry-stacked alpine stone hearth fireplace)
// -----------------------------------------------------------------------------

func chltBuildStoneHearth(bs *chltBuilderSet, w, d, h float64, rng *chltRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	hearthH := 0.18

	// 1. Raised river-stone hearth plinth slab with beveled stone cap.
	bs.stone.AddBox(-halfW, 0, -halfD, halfW, hearthH-0.03, halfD)
	bs.stone.AddBox(-halfW-0.03, hearthH-0.03, -halfD, halfW+0.03, hearthH, halfD+0.04)

	// 2. Chimney breast & surround walls framing a deep recessed firebox.
	bodyW := w * 0.84
	halfBW := bodyW * 0.5
	backZ := -halfD
	frontZ := halfD * 0.36
	fireW := bodyW * 0.54
	fireH := 0.82
	mantelY := hearthH + fireH + 0.24

	// Left & right stone piers flanking the firebox.
	bs.stone.AddBox(-halfBW, hearthH, backZ, -fireW*0.5, mantelY, frontZ)
	bs.stone.AddBox(fireW*0.5, hearthH, backZ, halfBW, mantelY, frontZ)
	// Stone back wall & lintel above firebox.
	bs.stone.AddBox(-fireW*0.5, hearthH, backZ, fireW*0.5, mantelY, backZ+0.20)
	bs.stone.AddBox(-halfBW, hearthH+fireH, backZ, halfBW, mantelY, frontZ)

	// Tapering upper chimney stack above the mantel.
	chimneyW := bodyW * 0.72
	bs.stone.AddBox(-chimneyW*0.5, mantelY+0.12, backZ, chimneyW*0.5, h-0.10, frontZ-0.08)
	// Top stone crown cap.
	bs.stone.AddBox(-chimneyW*0.5-0.04, h-0.10, backZ-0.02, chimneyW*0.5+0.04, h, frontZ-0.04)

	// Dry-stacked river stone cobble relief courses across front face & sides.
	courses := 11
	for row := range courses {
		cy := hearthH + 0.08 + float64(row)*((h-hearthH-0.22)/float64(courses))
		rowW := bodyW
		faceZ := frontZ
		if cy > mantelY+0.12 {
			rowW = chimneyW
			faceZ = frontZ - 0.08
		}
		cols := 6
		stoneW := rowW / float64(cols)
		offset := 0.0
		if row%2 == 1 {
			offset = stoneW * 0.42
		}
		for col := range cols {
			sx := -rowW*0.5 + float64(col)*stoneW + offset
			if sx+stoneW*0.85 > rowW*0.5 {
				continue
			}
			// Skip the firebox opening.
			if cy < hearthH+fireH-0.02 && sx+stoneW*0.7 > -fireW*0.48 && sx < fireW*0.48 {
				continue
			}
			protrude := rng.RangeF(0.015, 0.042)
			sh := rng.RangeF(0.11, 0.16)
			bs.stone.AddBox(sx+0.01, cy-sh*0.45, faceZ-0.01, sx+stoneW*0.88, cy+sh*0.45, faceZ+protrude)
		}
	}

	// 3. Recessed dark-soot firebox lining & sloped smoke backplate.
	bs.soot.AddBox(-fireW*0.49, hearthH, backZ+0.20, fireW*0.49, hearthH+fireH-0.01, backZ+0.25)
	bs.soot.AddBox(-fireW*0.49, hearthH, backZ+0.20, -fireW*0.46, hearthH+fireH-0.01, frontZ-0.03)
	bs.soot.AddBox(fireW*0.46, hearthH, backZ+0.20, fireW*0.49, hearthH+fireH-0.01, frontZ-0.03)
	bs.soot.AddBox(-fireW*0.49, hearthH, backZ+0.20, fireW*0.49, hearthH+0.02, frontZ-0.03)

	// 4. Heavy alpine timber mantel beam with carved timber corbels & wrought iron strap brackets.
	mantelW := bodyW + 0.28
	bs.timber.AddBox(-mantelW*0.5, mantelY, backZ, mantelW*0.5, mantelY+0.13, frontZ+0.18)
	for _, side := range []float64{-1, 1} {
		cx := side * (halfBW - 0.18)
		bs.timber.AddBox(cx-0.06, mantelY-0.16, frontZ-0.02, cx+0.06, mantelY, frontZ+0.12)
		bs.timber.AddBox(cx-0.05, mantelY-0.24, frontZ-0.02, cx+0.05, mantelY-0.16, frontZ+0.06)
		// Forged iron strap & bolts around mantel beam.
		bs.iron.AddBox(cx-0.02, mantelY-0.01, frontZ+0.15, cx+0.02, mantelY+0.14, frontZ+0.19)
		bs.iron.AddSphere([3]float64{cx, mantelY + 0.065, frontZ + 0.192}, 0.012, 0.012, 0.008, 6, 8)
	}

	// 5. Blackened wrought iron firebox grate & paired andirons.
	grateY := hearthH + 0.09
	grateZ0 := backZ + 0.30
	grateZ1 := frontZ - 0.12
	for _, side := range []float64{-1, 1} {
		ax := side * fireW * 0.32
		bs.iron.AddBox(ax-0.02, hearthH, grateZ0, ax+0.02, grateY+0.02, grateZ1+0.06)
		// Front upright andiron post with ball finial.
		bs.iron.AddCylinder(ax, hearthH, grateZ1+0.05, 0.020, 0.015, 0.28, 8, true, true)
		bs.iron.AddSphere([3]float64{ax, hearthH + 0.295, grateZ1 + 0.05}, 0.028, 0.028, 0.028, 8, 10)
	}
	for i := range 6 {
		bx := -fireW*0.34 + float64(i)*(fireW*0.68/5.0)
		bs.iron.AddBox(bx-0.012, grateY, grateZ0, bx+0.012, grateY+0.022, grateZ1)
	}
	bs.iron.AddBox(-fireW*0.36, grateY-0.01, grateZ0+0.04, fireW*0.36, grateY+0.015, grateZ0+0.07)
	bs.iron.AddBox(-fireW*0.36, grateY-0.01, grateZ1-0.07, fireW*0.36, grateY+0.015, grateZ1-0.04)

	// 6. Split birch firewood logs & glowing warm emissive ember bed + multi-tongue flames.
	fireCZ := 0.5 * (grateZ0 + grateZ1)
	chltAddBirchLog(bs, [3]float64{-fireW * 0.30, grateY + 0.055, fireCZ - 0.06}, [3]float64{fireW * 0.28, grateY + 0.065, fireCZ - 0.04}, 0.052)
	chltAddBirchLog(bs, [3]float64{-fireW * 0.26, grateY + 0.06, fireCZ + 0.06}, [3]float64{fireW * 0.26, grateY + 0.055, fireCZ + 0.05}, 0.048)
	chltAddBirchLog(bs, [3]float64{-fireW * 0.18, grateY + 0.13, fireCZ + 0.02}, [3]float64{fireW * 0.20, grateY + 0.18, fireCZ - 0.05}, 0.044)

	// Glowing ember bed beneath the logs.
	for i := range 7 {
		ex := -fireW*0.24 + float64(i)*(fireW*0.48/6.0) + rng.RangeF(-0.02, 0.02)
		ez := fireCZ + rng.RangeF(-0.07, 0.07)
		bs.flame.AddSphere([3]float64{ex, hearthH + 0.035, ez}, 0.042, 0.024, 0.038, 6, 8)
	}
	// Layered warm fireplace flame tongues rising above the birch logs.
	flameSpecs := [][4]float64{
		{0.00, grateY + 0.24, fireCZ, 0.16},
		{-0.11, grateY + 0.20, fireCZ + 0.02, 0.12},
		{0.10, grateY + 0.21, fireCZ - 0.02, 0.13},
		{-0.04, grateY + 0.30, fireCZ - 0.01, 0.11},
		{0.05, grateY + 0.28, fireCZ + 0.02, 0.10},
	}
	for _, fl := range flameSpecs {
		bs.flame.AddSphere([3]float64{fl[0], fl[1], fl[2]}, fl[3]*0.42, fl[3]*1.15, fl[3]*0.38, 7, 9)
	}

	// 7. Wrought iron fireside tool stand (poker, shovel, tongs) on right hearth corner.
	toolX := halfW - 0.22
	toolZ := halfD - 0.18
	bs.iron.AddCylinder(toolX, hearthH, toolZ, 0.095, 0.085, 0.025, 12, true, true)
	bs.iron.AddCylinder(toolX, hearthH+0.02, toolZ, 0.012, 0.010, 0.66, 8, false, true)
	bs.iron.AddTorus([3]float64{toolX, hearthH + 0.69, toolZ}, 0.042, 0.008, 12, 6, math.Pi*0.5, 0, 0)
	for i, off := range [][2]float64{{-0.04, 0.03}, {0.04, 0.03}, {0, -0.04}} {
		tx, tz := toolX+off[0], toolZ+off[1]
		bs.iron.AddCylinder(tx, hearthH+0.06, tz, 0.006, 0.006, 0.58, 6, true, true)
		if i == 0 {
			bs.iron.AddBox(tx-0.032, hearthH+0.04, tz-0.006, tx+0.032, hearthH+0.13, tz+0.008)
		}
	}

	// 8. Mantel decor: paired wrought-iron candlesticks with glowing flames & mounted antler plaque.
	chltAddCandle(bs, [3]float64{-halfBW + 0.16, mantelY + 0.13, frontZ + 0.06}, 0.15, 0.020)
	chltAddCandle(bs, [3]float64{halfBW - 0.16, mantelY + 0.13, frontZ + 0.06}, 0.15, 0.020)
	// Timber shield plaque & twin ivory stag antlers above the mantel.
	plaqueY := mantelY + 0.56
	bs.timber.AddBox(-0.16, plaqueY-0.14, frontZ-0.08, 0.16, plaqueY+0.16, frontZ-0.02)
	bs.antler.AddSphere([3]float64{0, plaqueY, frontZ + 0.01}, 0.055, 0.065, 0.045, 7, 9)
	chltAddAntlerBranch(bs, [3]float64{-0.03, plaqueY + 0.03, frontZ + 0.02}, math.Pi*0.80, 0.44, 0.020, rng)
	chltAddAntlerBranch(bs, [3]float64{0.03, plaqueY + 0.03, frontZ + 0.02}, math.Pi*0.20, 0.44, 0.020, rng)
}

// -----------------------------------------------------------------------------
// Preset 2: timber-dining-table (Alpine trestle table, benches & Nordic runner)
// -----------------------------------------------------------------------------

func chltBuildTimberDiningTable(bs *chltBuilderSet, w, d, h float64, rng *chltRNG) {
	halfW := w * 0.5
	tableW := w
	tableD := d * 0.62
	halfTD := tableD * 0.5
	tableH := 0.76
	plankT := 0.065

	// 1. Thick planked alpine pine tabletop with breadboard end caps.
	planks := 5
	plankD := (tableD - 0.02) / float64(planks)
	for i := range planks {
		z0 := -halfTD + 0.01 + float64(i)*plankD
		z1 := z0 + plankD - 0.005
		bs.timber.AddBox(-halfW+0.12, tableH-plankT, z0, halfW-0.12, tableH, z1)
	}
	// Breadboard end cleats.
	bs.timber.AddBox(-halfW, tableH-plankT-0.006, -halfTD, -halfW+0.12, tableH, halfTD)
	bs.timber.AddBox(halfW-0.12, tableH-plankT-0.006, -halfTD, halfW, tableH, halfTD)
	// Under-apron side rails.
	bs.timber.AddBox(-halfW+0.26, tableH-plankT-0.09, -halfTD+0.10, halfW-0.26, tableH-plankT, -halfTD+0.16)
	bs.timber.AddBox(-halfW+0.26, tableH-plankT-0.09, halfTD-0.16, halfW-0.26, tableH-plankT, halfTD-0.10)

	// 2. Heavy trestle A-frame timber legs with pegged cross stretcher & iron brackets.
	for _, side := range []float64{-1, 1} {
		tx := side * (halfW - 0.34)
		// Floor runner foot.
		bs.timber.AddBox(tx-0.055, 0, -halfTD+0.06, tx+0.055, 0.08, halfTD-0.06)
		// Twin angled trestle posts.
		bs.timber.AddCylinderBetween(
			[3]float64{tx, 0.06, -halfTD + 0.14},
			[3]float64{tx, tableH - plankT, -0.10},
			0.052, 0.048, 8, true, true,
		)
		bs.timber.AddCylinderBetween(
			[3]float64{tx, 0.06, halfTD - 0.14},
			[3]float64{tx, tableH - plankT, 0.10},
			0.052, 0.048, 8, true, true,
		)
		// Upper cross bolster.
		bs.timber.AddBox(tx-0.055, tableH-plankT-0.08, -halfTD+0.08, tx+0.055, tableH-plankT, halfTD-0.08)
		// Forged wrought iron tie strap & bolt studs.
		bs.iron.AddBox(tx-0.062, 0.24, -0.075, tx+0.062, 0.34, 0.075)
		bs.iron.AddSphere([3]float64{tx + side*0.066, 0.29, 0}, 0.014, 0.014, 0.014, 6, 8)
	}
	// Heavy central mortise-and-tenon stretcher beam.
	bs.timber.AddBox(-halfW+0.20, 0.25, -0.055, halfW-0.20, 0.33, 0.055)

	// 3. Paired solid-timber alpine dining benches tucked on both long sides.
	benchW := tableW * 0.84
	benchH := 0.45
	benchD := 0.32
	for _, side := range []float64{-1, 1} {
		bz := side * (halfTD + 0.14)
		bs.timber.AddBox(-benchW*0.5, benchH-0.045, bz-benchD*0.5, benchW*0.5, benchH, bz+benchD*0.5)
		for _, lx := range []float64{-benchW*0.5 + 0.16, benchW*0.5 - 0.16} {
			bs.timber.AddBox(lx-0.035, 0, bz-benchD*0.42, lx+0.035, benchH-0.045, bz+benchD*0.42)
			bs.iron.AddBox(lx-0.040, 0.14, bz-0.03, lx+0.040, 0.19, bz+0.03)
		}
		bs.timber.AddBox(-benchW*0.5+0.14, 0.145, bz-0.025, benchW*0.5-0.14, 0.185, bz+0.025)
	}

	// 4. Woven red/cream Nordic wool table runner & candle centerpiece + stoneware mugs.
	bs.wool.AddBox(-halfW+0.16, tableH, -0.15, halfW-0.16, tableH+0.008, 0.15)
	bs.woolCream.AddBox(-halfW+0.20, tableH+0.007, -0.12, halfW-0.20, tableH+0.011, -0.085)
	bs.woolCream.AddBox(-halfW+0.20, tableH+0.007, 0.085, halfW-0.20, tableH+0.011, 0.12)

	// Wrought iron 3-candle tray centerpiece.
	bs.iron.AddBox(-0.24, tableH+0.010, -0.085, 0.24, tableH+0.024, 0.085)
	chltAddCandle(bs, [3]float64{0, tableH + 0.024, 0}, min(h-tableH-0.08, 0.15), 0.022)
	chltAddCandle(bs, [3]float64{-0.15, tableH + 0.024, 0}, min(h-tableH-0.12, 0.11), 0.019)
	chltAddCandle(bs, [3]float64{0.15, tableH + 0.024, 0}, min(h-tableH-0.12, 0.11), 0.019)

	// Stoneware alpine mugs placed around the table.
	for _, mp := range [][2]float64{{-0.62, -0.22}, {-0.58, 0.24}, {0.60, -0.20}, {0.56, 0.22}} {
		mx := mp[0] + rng.RangeF(-0.04, 0.04)
		mz := mp[1] + rng.RangeF(-0.03, 0.03)
		bs.antler.AddCylinder(mx, tableH, mz, 0.042, 0.044, 0.098, 10, true, true)
		bs.antler.AddTorus([3]float64{mx + 0.046, tableH + 0.052, mz}, 0.022, 0.006, 10, 6, math.Pi*0.5, 0, 0)
	}
}

// -----------------------------------------------------------------------------
// Preset 3: antler-chandelier (Wrought iron wheel & stag antler chandelier)
// -----------------------------------------------------------------------------

func chltBuildAntlerChandelier(bs *chltBuilderSet, w, d, h float64, rng *chltRNG) {
	ringR := min(w, d) * 0.34
	ringY := 0.22
	canopyY := h - 0.05

	// 1. Forged wrought iron main wheel hoop & riveted ornamental rim.
	bs.iron.AddFlatRing([3]float64{0, ringY, 0}, ringR-0.028, ringR, 0.058, 28, 0, 0, 0)
	bs.iron.AddTorus([3]float64{0, ringY + 0.030, 0}, ringR-0.014, 0.008, 28, 6, 0, 0, 0)
	bs.iron.AddTorus([3]float64{0, ringY - 0.030, 0}, ringR-0.014, 0.008, 28, 6, 0, 0, 0)

	// Central iron hub boss & radial forged spokes.
	bs.iron.AddCylinder(0, ringY-0.07, 0, 0.068, 0.058, 0.14, 14, true, true)
	bs.iron.AddSphere([3]float64{0, ringY - 0.085, 0}, 0.044, 0.052, 0.044, 8, 10)
	for i := range 6 {
		ang := float64(i) * math.Pi / 3.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		bs.iron.AddCylinderBetween(
			[3]float64{ca * 0.05, ringY, sa * 0.05},
			[3]float64{ca * (ringR - 0.01), ringY, sa * (ringR - 0.01)},
			0.011, 0.010, 6, true, true,
		)
		// Rivet stud on outer rim.
		bs.iron.AddSphere([3]float64{ca * (ringR + 0.005), ringY, sa * (ringR + 0.005)}, 0.012, 0.012, 0.012, 6, 8)
	}

	// 2. Suspension chains & upper ceiling canopy rose.
	bs.iron.AddCylinder(0, ringY+0.07, 0, 0.014, 0.014, canopyY-ringY-0.07, 10, false, false)
	for i := range 3 {
		ang := float64(i) * 2.0 * math.Pi / 3.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		bs.iron.AddCylinderBetween(
			[3]float64{ca * (ringR - 0.014), ringY + 0.03, sa * (ringR - 0.014)},
			[3]float64{ca * 0.04, canopyY - 0.08, sa * 0.04},
			0.008, 0.008, 6, true, true,
		)
	}
	// Timber ceiling medallion & iron canopy cup.
	bs.timber.AddCylinder(0, canopyY, 0, 0.16, 0.14, 0.05, 16, true, true)
	bs.iron.AddCylinder(0, canopyY-0.05, 0, 0.055, 0.095, 0.055, 14, true, true)

	// 3. Radially branching aged ivory stag antlers curving around and outside the wheel.
	antlerCount := 6
	for i := range antlerCount {
		ang := float64(i)*2.0*math.Pi/float64(antlerCount) + rng.RangeF(-0.08, 0.08)
		ca, sa := math.Cos(ang), math.Sin(ang)
		root := [3]float64{ca * (ringR * 0.55), ringY + 0.02, sa * (ringR * 0.55)}
		chltAddAntlerBranch(bs, root, ang, ringR*0.95, 0.024, rng)
		// Secondary inner lower antler curl.
		chltAddAntlerBranch(bs, [3]float64{ca * (ringR * 0.35), ringY - 0.02, sa * (ringR * 0.35)}, ang+0.42, ringR*0.62, 0.017, rng)
	}

	// 4. Six wrought iron candle cups with ivory wax sleeves & warm glowing candle bulbs.
	for i := range 6 {
		ang := float64(i)*math.Pi/3.0 + math.Pi/6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		cx := ca * (ringR + 0.02)
		cz := sa * (ringR + 0.02)
		bs.iron.AddCylinderBetween(
			[3]float64{ca * (ringR - 0.02), ringY, sa * (ringR - 0.02)},
			[3]float64{cx, ringY + 0.03, cz},
			0.010, 0.010, 6, true, true,
		)
		chltAddCandle(bs, [3]float64{cx, ringY + 0.03, cz}, 0.12, 0.018)
	}
}

// -----------------------------------------------------------------------------
// Preset 4: ski-boot-bench (Entryway timber bench, boot rack, hooks & skis)
// -----------------------------------------------------------------------------

func chltBuildSkiBootBench(bs *chltBuilderSet, w, d, h float64, rng *chltRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	seatH := 0.46
	backZ := -halfD + 0.04

	// 1. Solid alpine timber bench frame, slatted lower boot shelf & tall beadboard coat-rack back.
	// Side uprights extending from floor to top crown shelf.
	for _, side := range []float64{-1, 1} {
		x0 := side*(halfW-0.06) - 0.03
		x1 := side*(halfW-0.06) + 0.03
		bs.timber.AddBox(x0, 0, -halfD, x1, h-0.06, backZ+0.05)
		// Front bench legs.
		bs.timber.AddBox(x0, 0, halfD-0.08, x1, seatH-0.04, halfD-0.02)
		// Side stretcher bars.
		bs.timber.AddBox(x0, 0.12, -halfD+0.04, x1, 0.17, halfD-0.04)
	}
	// Thick chamfered bench seat plank.
	bs.timber.AddBox(-halfW, seatH-0.045, -halfD, halfW, seatH, halfD)
	// Slatted lower snow-boot drip shelf.
	for i := range 4 {
		sz := -halfD + 0.09 + float64(i)*((d-0.18)/3.0)
		bs.timber.AddBox(-halfW+0.06, 0.14, sz-0.025, halfW-0.06, 0.165, sz+0.025)
	}

	// Vertical slatted timber backboard & upper cubby shelf.
	slats := 10
	slatW := (w - 0.12) / float64(slats)
	for i := range slats {
		sx := -halfW + 0.06 + float64(i)*slatW
		bs.timber.AddBox(sx+0.004, seatH, -halfD, sx+slatW-0.004, h-0.06, backZ)
	}
	// Upper cubby shelf, dividers & crown cornice.
	cubbyY := h - 0.34
	bs.timber.AddBox(-halfW, cubbyY, -halfD, halfW, cubbyY+0.035, backZ+0.26)
	bs.timber.AddBox(-halfW-0.03, h-0.06, -halfD, halfW+0.03, h, backZ+0.30)
	for _, dx := range []float64{-halfW * 0.34, halfW * 0.34} {
		bs.timber.AddBox(dx-0.015, cubbyY+0.035, -halfD, dx+0.015, h-0.06, backZ+0.24)
	}

	// 2. Five forged wrought iron double coat hooks along the backrest rail.
	hookY := cubbyY - 0.18
	bs.timber.AddBox(-halfW+0.06, hookY-0.05, backZ, halfW-0.06, hookY+0.05, backZ+0.025)
	for i := range 5 {
		hx := -halfW + 0.22 + float64(i)*((w-0.44)/4.0)
		bs.iron.AddBox(hx-0.016, hookY-0.032, backZ+0.025, hx+0.016, hookY+0.032, backZ+0.038)
		bs.iron.AddCylinderBetween([3]float64{hx, hookY + 0.01, backZ + 0.035}, [3]float64{hx, hookY + 0.05, backZ + 0.11}, 0.007, 0.006, 6, true, true)
		bs.iron.AddSphere([3]float64{hx, hookY + 0.055, backZ + 0.115}, 0.012, 0.012, 0.012, 6, 8)
		bs.iron.AddCylinderBetween([3]float64{hx, hookY - 0.02, backZ + 0.035}, [3]float64{hx, hookY - 0.04, backZ + 0.085}, 0.006, 0.005, 6, true, true)
	}

	// 3. Two pairs of winter leather snow boots resting on the lower slatted shelf.
	for _, bx := range []float64{-0.36, -0.20, 0.18, 0.34} {
		yaw := rng.RangeF(-0.14, 0.14)
		bz := 0.02 + rng.RangeF(-0.02, 0.02)
		// Lugged dark rubber sole.
		bs.soot.AddOrientedBox([3]float64{bx, 0.182, bz + 0.02}, 0.105, 0.032, 0.25, 0, yaw, 0)
		// Leather foot vamp & tall ankle shaft.
		bs.leather.AddOrientedBox([3]float64{bx, 0.225, bz + 0.03}, 0.098, 0.068, 0.22, 0, yaw, 0)
		bs.leather.AddCylinder(bx, 0.24, bz-0.03, 0.046, 0.050, 0.16, 10, false, true)
		// Cream fleece shearling cuff at top of boot.
		bs.woolCream.AddCylinder(bx, 0.37, bz-0.03, 0.055, 0.055, 0.045, 10, true, true)
	}

	// 4. Folded Nordic wool blanket/scarf on the bench seat & knit winter hat in the upper cubby.
	bs.wool.AddBox(-halfW+0.16, seatH, -0.10, -halfW+0.52, seatH+0.075, 0.16)
	bs.woolCream.AddBox(-halfW+0.16, seatH+0.028, -0.105, -halfW+0.52, seatH+0.048, 0.165)
	// Knit beanie with cream pom-pom in middle upper cubby.
	bs.wool.AddSphere([3]float64{0, cubbyY + 0.095, backZ + 0.13}, 0.10, 0.075, 0.10, 7, 10)
	bs.woolCream.AddSphere([3]float64{0, cubbyY + 0.175, backZ + 0.13}, 0.030, 0.030, 0.030, 6, 8)

	// 5. Pair of wooden alpine skis & iron-tipped ski poles leaning against the right end of the bench.
	for _, sOff := range []float64{-0.045, 0.045} {
		bs.timber.AddOrientedBox([3]float64{halfW + 0.06, 0.84, sOff}, 0.018, 1.66, 0.078, 0, 0, -0.06)
		bs.wool.AddOrientedBox([3]float64{halfW + 0.055, 0.92, sOff}, 0.022, 0.34, 0.080, 0, 0, -0.06)
		bs.iron.AddOrientedBox([3]float64{halfW + 0.045, 0.72, sOff}, 0.032, 0.14, 0.058, 0, 0, -0.06)
	}
	// Ski pole leaning beside skis.
	bs.iron.AddCylinderBetween([3]float64{halfW + 0.12, 0.01, 0.12}, [3]float64{halfW + 0.02, 1.24, 0.10}, 0.007, 0.007, 6, true, true)
	bs.leather.AddTorus([3]float64{halfW + 0.11, 0.09, 0.118}, 0.038, 0.006, 10, 6, 0, 0, -0.08)
}

// -----------------------------------------------------------------------------
// Preset 5: firewood-rack (Forged wrought iron hoop rack & split birch logs)
// -----------------------------------------------------------------------------

func chltBuildFirewoodRack(bs *chltBuilderSet, w, d, h float64, rng *chltRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	baseY := 0.11

	// 1. Forged blackened wrought iron side uprights with scrolled feet & top handles.
	for _, side := range []float64{-1, 1} {
		x := side * (halfW - 0.03)
		// Twin vertical iron bars on each end.
		for _, fz := range []float64{-halfD + 0.04, halfD - 0.04} {
			bs.iron.AddBox(x-0.014, 0.02, fz-0.014, x+0.014, h-0.08, fz+0.014)
			// Scrolled foot pad on floor.
			bs.iron.AddBox(x-0.035, 0, fz-0.035, x+0.035, 0.024, fz+0.035)
		}
		// Top arched cross bar & forged iron finial.
		bs.iron.AddBox(x-0.016, h-0.08, -halfD+0.02, x+0.016, h-0.045, halfD-0.02)
		bs.iron.AddTorus([3]float64{x, h - 0.03, 0}, 0.042, 0.010, 12, 6, math.Pi*0.5, math.Pi*0.5, 0)
		// Horizontal side X-braces.
		bs.iron.AddCylinderBetween([3]float64{x, baseY, -halfD + 0.04}, [3]float64{x, h - 0.12, halfD - 0.04}, 0.009, 0.009, 6, true, true)
		bs.iron.AddCylinderBetween([3]float64{x, baseY, halfD - 0.04}, [3]float64{x, h - 0.12, -halfD + 0.04}, 0.009, 0.009, 6, true, true)
	}

	// Lower iron & timber cradle rails supporting the stacked logs.
	bs.iron.AddBox(-halfW+0.02, baseY-0.025, -halfD+0.03, halfW-0.02, baseY, -halfD+0.06)
	bs.iron.AddBox(-halfW+0.02, baseY-0.025, halfD-0.06, halfW-0.02, baseY, halfD-0.03)
	bs.timber.AddBox(-halfW+0.04, baseY, -halfD+0.06, halfW-0.04, baseY+0.032, -halfD+0.12)
	bs.timber.AddBox(-halfW+0.04, baseY, halfD-0.12, halfW-0.04, baseY+0.032, halfD-0.06)

	// 2. Densely stacked split birch firewood logs in staggered natural rows.
	rows := 7
	logLen := d - 0.04
	innerW := w - 0.12
	for row := range rows {
		ly := baseY + 0.078 + float64(row)*0.112
		if ly > h-0.14 {
			break
		}
		cols := 7
		if row%2 == 1 {
			cols = 6
		}
		step := innerW / float64(cols)
		for col := range cols {
			lx := -innerW*0.5 + (float64(col)+0.5)*step + rng.RangeF(-0.012, 0.012)
			r := rng.RangeF(0.048, 0.060)
			zShift := rng.RangeF(-0.022, 0.022)
			tiltX := rng.RangeF(-0.014, 0.014)
			chltAddBirchLog(
				bs,
				[3]float64{lx - tiltX, ly, -logLen*0.5 + zShift},
				[3]float64{lx + tiltX, ly + rng.RangeF(-0.006, 0.006), logLen*0.5 + zShift},
				r,
			)
		}
	}

	// 3. Kindling bundle bound with a leather strap on the top tier & small splitting hatchet leaning at side.
	bs.leather.AddTorus([3]float64{-0.18, h - 0.14, 0}, 0.082, 0.012, 14, 6, math.Pi*0.5, 0, 0)
	for i := range 5 {
		ang := float64(i) * 2.0 * math.Pi / 5.0
		kx := -0.18 + math.Cos(ang)*0.036
		ky := h - 0.14 + math.Sin(ang)*0.036
		bs.firewood.AddCylinderBetween([3]float64{kx, ky, -logLen * 0.45}, [3]float64{kx, ky, logLen * 0.45}, 0.018, 0.016, 6, true, true)
	}
	// Splitting hatchet resting against the right frame.
	bs.timber.AddCylinderBetween([3]float64{halfW + 0.07, 0.01, 0.06}, [3]float64{halfW + 0.02, 0.44, -0.02}, 0.014, 0.016, 8, true, true)
	bs.iron.AddOrientedBox([3]float64{halfW + 0.04, 0.40, -0.01}, 0.026, 0.095, 0.13, 0.15, 0, -0.12)
}

// -----------------------------------------------------------------------------
// Preset 6: lodge-sofa (Chunky timber frame, leather cushions & Nordic throw)
// -----------------------------------------------------------------------------

func chltBuildLodgeSofa(bs *chltBuilderSet, w, d, h float64, rng *chltRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	baseH := 0.24
	seatH := 0.44
	armH := 0.66

	// 1. Chunky exposed alpine timber frame: corner posts, base rails, side slats & iron corner straps.
	for _, sx := range []float64{-halfW + 0.055, halfW - 0.055} {
		for _, sz := range []float64{-halfD + 0.055, halfD - 0.055} {
			postH := armH + 0.04
			if sz < 0 {
				postH = h - 0.08
			}
			bs.timber.AddBox(sx-0.055, 0, sz-0.055, sx+0.055, postH, sz+0.055)
			// Forged iron corner collar on front posts.
			bs.iron.AddBox(sx-0.060, baseH-0.06, sz-0.060, sx+0.060, baseH+0.01, sz+0.060)
		}
		// Side arm cap plank & mid side rail.
		bs.timber.AddBox(sx-0.065, armH-0.04, -halfD+0.02, sx+0.065, armH+0.02, halfD-0.02)
		bs.timber.AddBox(sx-0.04, baseH, -halfD+0.08, sx+0.04, armH-0.04, halfD-0.08)
	}
	// Front & back lower timber rails and solid base deck.
	bs.timber.AddBox(-halfW+0.08, baseH-0.10, halfD-0.08, halfW-0.08, baseH, halfD-0.01)
	bs.timber.AddBox(-halfW+0.08, baseH-0.10, -halfD+0.01, halfW-0.08, h-0.12, -halfD+0.08)
	bs.timber.AddBox(-halfW+0.08, baseH-0.06, -halfD+0.08, halfW-0.08, baseH+0.02, halfD-0.08)

	// 2. Three deep saddle-tan leather seat cushions & three plush backrest cushions.
	innerW := w - 0.26
	cushW := innerW / 3.0
	for i := range 3 {
		cx := -innerW*0.5 + (float64(i)+0.5)*cushW
		// Seat cushion block + rounded front bolster lip.
		bs.leather.AddBox(cx-cushW*0.485, baseH+0.02, -halfD+0.20, cx+cushW*0.485, seatH, halfD-0.08)
		bs.leather.AddCylinderBetween(
			[3]float64{cx - cushW*0.47, baseH + 0.11, halfD - 0.08},
			[3]float64{cx + cushW*0.47, baseH + 0.11, halfD - 0.08},
			0.092, 0.092, 10, true, true,
		)
		// Backrest cushion tilted comfortably backward.
		bs.leather.AddOrientedBox([3]float64{cx, seatH + 0.22, -halfD + 0.21}, cushW*0.95, 0.44, 0.20, -0.16, 0, 0)
		// Subtle leather tufting buttons.
		for _, bx := range []float64{-cushW * 0.20, cushW * 0.20} {
			bs.iron.AddSphere([3]float64{cx + bx, seatH + 0.24, -halfD + 0.31}, 0.012, 0.012, 0.008, 6, 8)
		}
	}
	// Rolled leather side armrest bolsters.
	for _, side := range []float64{-1, 1} {
		ax := side * (halfW - 0.17)
		bs.leather.AddCylinderBetween(
			[3]float64{ax, seatH + 0.09, -halfD + 0.24},
			[3]float64{ax, seatH + 0.09, halfD - 0.12},
			0.085, 0.085, 10, true, true,
		)
	}

	// 3. Woven red/cream Nordic wool throw blanket draped over the right backrest & armrest.
	throwX := halfW - 0.36
	bs.wool.AddBox(throwX-0.22, seatH+0.005, -halfD+0.12, throwX+0.24, seatH+0.44, -halfD+0.34)
	bs.wool.AddBox(throwX-0.22, seatH+0.005, -halfD+0.30, throwX+0.24, seatH+0.032, halfD-0.02)
	bs.wool.AddBox(throwX-0.22, baseH+0.02, halfD-0.04, throwX+0.24, seatH+0.02, halfD+0.005)
	// Cream Nordic horizontal stripe bands & fringed bottom hem.
	bs.woolCream.AddBox(throwX-0.225, seatH+0.16, -halfD+0.335, throwX+0.245, seatH+0.21, -halfD+0.348)
	bs.woolCream.AddBox(throwX-0.225, baseH+0.02, halfD-0.045, throwX+0.245, baseH+0.065, halfD+0.010)

	// 4. Two Nordic accent throw pillows nestled into the sofa corners.
	for i, px := range []float64{-halfW + 0.36, halfW - 0.42} {
		yaw := 0.28 + rng.RangeF(-0.08, 0.08)
		if i == 1 {
			yaw = -0.32 + rng.RangeF(-0.08, 0.08)
		}
		bs.wool.AddOrientedBox([3]float64{px, seatH + 0.16, -halfD + 0.36}, 0.34, 0.32, 0.12, -0.22, yaw, 0.06)
		bs.woolCream.AddOrientedBox([3]float64{px, seatH + 0.16, -halfD + 0.365}, 0.345, 0.07, 0.126, -0.22, yaw, 0.06)
	}
}

// -----------------------------------------------------------------------------
// Preset 7: cuckoo-clock-wall (Carved alpine chalet cuckoo clock & timber panel)
// -----------------------------------------------------------------------------

func chltBuildCuckooClockWall(bs *chltBuilderSet, w, d, h float64, rng *chltRNG) {
	halfW := w * 0.5
	panelZ := -d * 0.35

	// 1. Timber wainscot display backplate resting flush at y = 0 so the prop is self-standing.
	bs.timber.AddBox(-halfW, 0, panelZ-0.04, halfW, h, panelZ)
	// Lower stone/timber baseboard trim & top cornice cap.
	bs.stone.AddBox(-halfW-0.02, 0, panelZ-0.05, halfW+0.02, 0.14, panelZ+0.04)
	bs.timber.AddBox(-halfW-0.02, h-0.06, panelZ-0.05, halfW+0.02, h, panelZ+0.05)

	// 2. Carved alpine chalet clock house mounted on the upper timber panel.
	clockCY := h * 0.68
	houseW := w * 0.52
	houseH := 0.42
	houseD := 0.20
	houseZ0 := panelZ
	houseZ1 := panelZ + houseD

	// Clock body box & decorative carved corner log joints.
	bs.timber.AddBox(-houseW*0.5, clockCY-houseH*0.5, houseZ0, houseW*0.5, clockCY+houseH*0.5, houseZ1)
	for _, side := range []float64{-1, 1} {
		for r := range 4 {
			ly := clockCY - houseH*0.36 + float64(r)*0.095
			bs.firewood.AddCylinderBetween(
				[3]float64{side * (houseW*0.5 - 0.02), ly, houseZ0 + 0.04},
				[3]float64{side * (houseW*0.5 + 0.03), ly, houseZ1 - 0.02},
				0.018, 0.018, 6, true, true,
			)
		}
	}

	// Steeply pitched gabled shingle roof with overhanging eaves.
	roofPeakY := clockCY + houseH*0.5 + 0.24
	roofW := houseW * 0.68
	bs.leather.AddOrientedBox([3]float64{-roofW * 0.48, clockCY + houseH*0.5 + 0.11, houseZ0 + houseD*0.55}, roofW, 0.032, houseD+0.12, 0, 0, 0.62)
	bs.leather.AddOrientedBox([3]float64{roofW * 0.48, clockCY + houseH*0.5 + 0.11, houseZ0 + houseD*0.55}, roofW, 0.032, houseD+0.12, 0, 0, -0.62)
	// Carved roof gable pediment & finial spire.
	bs.timber.AddBox(-houseW*0.30, clockCY+houseH*0.5, houseZ0+0.02, houseW*0.30, roofPeakY-0.06, houseZ1-0.01)
	bs.antler.AddCylinder(0, roofPeakY-0.02, houseZ1+0.02, 0.016, 0.005, 0.09, 8, true, true)

	// Carved cuckoo balcony & shuttered attic door above the clock dial.
	balcY := clockCY + houseH*0.26
	bs.firewood.AddBox(-houseW*0.34, balcY, houseZ1, houseW*0.34, balcY+0.024, houseZ1+0.065)
	bs.wool.AddBox(-0.045, balcY+0.024, houseZ1-0.005, 0.045, balcY+0.12, houseZ1+0.012)
	// Tiny ivory cuckoo bird peeking out of the door.
	bs.antler.AddSphere([3]float64{0, balcY + 0.065, houseZ1 + 0.035}, 0.022, 0.020, 0.028, 6, 8)

	// 3. Ivory clock dial with wrought iron chapter ring, hour ticks & ornate hands.
	dialY := clockCY - 0.03
	dialR := houseW * 0.30
	bs.iron.AddCylinderBetween([3]float64{0, dialY, houseZ1}, [3]float64{0, dialY, houseZ1 + 0.016}, dialR+0.014, dialR+0.014, 20, true, true)
	bs.antler.AddCylinderBetween([3]float64{0, dialY, houseZ1 + 0.014}, [3]float64{0, dialY, houseZ1 + 0.024}, dialR, dialR, 20, true, true)
	for i := range 12 {
		ang := float64(i) * math.Pi / 6.0
		tx := math.Cos(ang) * dialR * 0.78
		ty := dialY + math.Sin(ang)*dialR*0.78
		bs.iron.AddSphere([3]float64{tx, ty, houseZ1 + 0.026}, 0.007, 0.007, 0.005, 5, 6)
	}
	// Clock hands (hour & minute).
	hourAng := rng.RangeF(0.4, 2.2)
	minAng := hourAng + 1.85
	bs.iron.AddCylinderBetween([3]float64{0, dialY, houseZ1 + 0.030}, [3]float64{math.Cos(hourAng) * dialR * 0.52, dialY + math.Sin(hourAng)*dialR*0.52, houseZ1 + 0.030}, 0.006, 0.004, 6, true, true)
	bs.iron.AddCylinderBetween([3]float64{0, dialY, houseZ1 + 0.034}, [3]float64{math.Cos(minAng) * dialR * 0.76, dialY + math.Sin(minAng)*dialR*0.76, houseZ1 + 0.034}, 0.005, 0.003, 6, true, true)

	// 4. Hanging pine-cone wrought iron weights on dual chains & swinging maple-leaf pendulum.
	bottomY := clockCY - houseH*0.5
	for i, wx := range []float64{-0.085, 0.085} {
		dropLen := 0.50 + float64(i)*0.10 + rng.RangeF(-0.04, 0.04)
		wy := max(0.24, bottomY-dropLen)
		bs.iron.AddCylinder(wx, wy+0.09, houseZ0+houseD*0.52, 0.005, 0.005, bottomY-wy-0.09, 6, false, false)
		// Sculpted pine-cone weight.
		bs.iron.AddSphere([3]float64{wx, wy + 0.04, houseZ0 + houseD*0.52}, 0.030, 0.068, 0.030, 8, 10)
	}
	// Central swinging wooden pendulum rod & carved leaf bob.
	swing := rng.RangeF(-0.08, 0.08)
	pendTip := [3]float64{swing, max(0.30, bottomY-0.44), houseZ0 + houseD*0.64}
	bs.timber.AddCylinderBetween([3]float64{0, bottomY, houseZ0 + houseD*0.64}, pendTip, 0.006, 0.006, 6, true, true)
	bs.wool.AddSphere(pendTip, 0.044, 0.056, 0.014, 7, 10)
}

// -----------------------------------------------------------------------------
// Preset 8: alpine-chalet (Assembled ski-lodge interior diorama combining props)
// -----------------------------------------------------------------------------

func chltBuildAlpineChalet(bs *chltBuilderSet, w, d, h float64, rng *chltRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	floorH := 0.14

	// 1. Wide-plank honey alpine pine timber floor plinth with stone hearth apron.
	bs.timber.AddBox(-halfW, 0, -halfD, halfW, floorH, halfD)
	// Woven Nordic wool area rug centered in front of the fireplace.
	bs.wool.AddBox(-1.55, floorH, -0.95, 1.55, floorH+0.016, 1.45)
	bs.woolCream.AddBox(-1.42, floorH+0.014, -0.82, 1.42, floorH+0.020, -0.68)
	bs.woolCream.AddBox(-1.42, floorH+0.014, 1.18, 1.42, floorH+0.020, 1.32)

	// 2. Back timber log wall & left return wall with exposed timber loft rafters & ridge beam.
	wallT := 0.18
	wallZ := -halfD + wallT
	leftWallX := -halfW + wallT
	bs.timber.AddBox(-halfW, floorH, -halfD, halfW, h-0.18, wallZ)
	bs.timber.AddBox(-halfW, floorH, -halfD, leftWallX, h-0.18, halfD-0.30)

	// Horizontal round timber log courses accenting the back wall.
	for i := range 9 {
		ly := floorH + 0.18 + float64(i)*0.32
		if ly > h-0.28 {
			break
		}
		bs.firewood.AddCylinderBetween([3]float64{-halfW + 0.04, ly, wallZ + 0.01}, [3]float64{halfW - 0.04, ly, wallZ + 0.01}, 0.052, 0.052, 7, true, true)
	}
	// Heavy timber corner posts & overhead loft ceiling beams.
	for _, px := range []float64{-halfW + 0.12, halfW - 0.12} {
		bs.timber.AddBox(px-0.11, floorH, -halfD, px+0.11, h, wallZ+0.12)
	}
	// Overhead loft beams spanning the chalet ceiling.
	bs.timber.AddBox(-halfW, h-0.22, -halfD, halfW, h, -halfD+0.26)
	bs.timber.AddBox(-halfW, h-0.22, -0.14, halfW, h, 0.14)
	bs.timber.AddBox(-0.14, h-0.24, -halfD, 0.14, h, halfD-0.30)

	// 3. Stone hearth fireplace centered against the back timber wall.
	var hearth chltBuilderSet
	chltBuildStoneHearth(&hearth, 2.10, 1.05, 2.85, rng)
	chltAppendSet(bs, &hearth, [3]float64{0, floorH, wallZ + 0.52}, 0, 0, 0, 1.0)

	// 4. Stacked firewood rack beside the stone hearth on the right.
	var rack chltBuilderSet
	chltBuildFirewoodRack(&rack, 1.05, 0.46, 1.12, rng)
	chltAppendSet(bs, &rack, [3]float64{1.72, floorH, wallZ + 0.34}, 0, -0.08, 0, 1.0)

	// 5. Lodge leather sofa facing the stone hearth across the Nordic wool rug.
	var sofa chltBuilderSet
	chltBuildLodgeSofa(&sofa, 2.25, 0.98, 0.92, rng)
	chltAppendSet(bs, &sofa, [3]float64{-0.15, floorH + 0.016, 1.25}, 0, math.Pi, 0, 1.0)

	// 6. Alpine timber dining table & benches in the right wing.
	var table chltBuilderSet
	chltBuildTimberDiningTable(&table, 2.10, 1.35, 0.94, rng)
	chltAppendSet(bs, &table, [3]float64{halfW - 1.35, floorH, 0.85}, 0, math.Pi*0.5, 0, 0.88)

	// 7. Snow-boot entry bench & ski rack along the left timber wall.
	var bench chltBuilderSet
	chltBuildSkiBootBench(&bench, 1.46, 0.56, 1.92, rng)
	chltAppendSet(bs, &bench, [3]float64{leftWallX + 0.32, floorH, 0.72}, 0, math.Pi*0.5, 0, 1.0)

	// 8. Carved cuckoo clock mounted on the back timber wall to the left of the hearth.
	var clock chltBuilderSet
	chltBuildCuckooClockWall(&clock, 0.88, 0.36, 1.65, rng)
	chltAppendSet(bs, &clock, [3]float64{-1.85, floorH + 0.78, wallZ + 0.14}, 0, 0, 0, 0.85)

	// 9. Antler chandelier suspended from the central overhead timber ridge beam.
	var chand chltBuilderSet
	chltBuildAntlerChandelier(&chand, 1.24, 1.24, 1.15, rng)
	chltAppendSet(bs, &chand, [3]float64{0, h - 1.34, 0.0}, 0, 0.25, 0, 1.0)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with warm alpine lodge lighting
// -----------------------------------------------------------------------------

// BuildChaletSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// chalet prop GLB asset under style-matched alpine lodge lighting.
func BuildChaletSceneDoc(glbRelPath string, report ChaletReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.8, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.8, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.8, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(1.8, radius*2.45)

	az := 0.50
	el := 0.22
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.85, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := chltLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := chltResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = chltResolveStyle(DefaultChaletStyle)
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

	modelID := "chalet_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    chltRoundF32(camX),
			Y:    chltRoundF32(camY),
			PosZ: chltRoundF32(camZ),
			RotX: chltRoundF32(camPitch),
			RotY: chltRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "chalet_hearth_key",
			Name: "Chalet Hearth Key Light",
			X:    chltRoundF32(cx - dist*0.56),
			Y:    chltRoundF32(cy + dist*1.02),
			PosZ: chltRoundF32(cz + dist*0.62),
			RotX: -0.58,
			RotY: -0.54,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "alpine_window_fill",
			Name: "Alpine Window Fill Light",
			X:    chltRoundF32(cx + spanX*0.72),
			Y:    chltRoundF32(max(1.6, spanY*0.86)),
			PosZ: chltRoundF32(cz + spanZ*0.56),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     chltRoundF32(max(12.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Chalet " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Chalet - " + report.Type,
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

// BuildChaletSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated chalet prop asset.
func BuildChaletSceneYAML(glbRelPath string, report ChaletReport) ([]byte, error) {
	doc := BuildChaletSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate chalet scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode chalet scene: %w", err)
	}
	return raw, nil
}

func chltLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(chltClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func chltRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
