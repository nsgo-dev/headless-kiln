package scenewaterbody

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

// Supported procedural horology and watchmaker workshop prop presets for BuildWatchmaker.
const (
	WatchmakerTypeHorologyBench    = "horology-bench"
	WatchmakerTypeGrandfatherClock = "grandfather-clock"
	WatchmakerTypeGearLathe        = "gear-lathe"
	WatchmakerTypePendulumWall     = "pendulum-wall"
	WatchmakerTypePartsCabinet     = "parts-cabinet"
	WatchmakerTypeWatchDisplayCase = "watch-display-case"
	WatchmakerTypeOrreryClock      = "orrery-clock"
	WatchmakerTypeWatchmakerShop   = "watchmaker-shop"
)

// Supported material and lighting styles for BuildWatchmaker.
const (
	WatchmakerStyleGenevaBrass       = "geneva-brass"
	WatchmakerStyleBlackforestWalnut = "blackforest-walnut"
	WatchmakerStyleSteampunkCopper   = "steampunk-copper"
	WatchmakerStyleModernSteel       = "modern-steel"
)

// Defaults for procedural horology and watchmaker workshop asset generation.
const (
	DefaultWatchmakerType  = WatchmakerTypeHorologyBench
	DefaultWatchmakerStyle = WatchmakerStyleGenevaBrass
	DefaultWatchmakerSeed  = int64(1)
)

// WatchmakerTypes returns all 8 supported watchmaker prop presets in canonical order.
func WatchmakerTypes() []string {
	return []string{
		WatchmakerTypeHorologyBench,
		WatchmakerTypeGrandfatherClock,
		WatchmakerTypeGearLathe,
		WatchmakerTypePendulumWall,
		WatchmakerTypePartsCabinet,
		WatchmakerTypeWatchDisplayCase,
		WatchmakerTypeOrreryClock,
		WatchmakerTypeWatchmakerShop,
	}
}

// WatchmakerStyles returns all 4 supported watchmaker styles in canonical order.
func WatchmakerStyles() []string {
	return []string{
		WatchmakerStyleGenevaBrass,
		WatchmakerStyleBlackforestWalnut,
		WatchmakerStyleSteampunkCopper,
		WatchmakerStyleModernSteel,
	}
}

// WatchmakerOptions configures procedural horology, clockwork, and watchmaker
// workshop prop generation. Generated assets rest flush on y = 0 with deterministic
// geometry, clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type WatchmakerOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// WatchmakerReport summarizes a generated procedural watchmaker prop asset.
type WatchmakerReport struct {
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

type wtchDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func wtchDefaultDims(preset string) (wtchDefaults, bool) {
	switch preset {
	case WatchmakerTypeHorologyBench:
		return wtchDefaults{Width: 1.68, Depth: 0.92, Height: 1.48}, true
	case WatchmakerTypeGrandfatherClock:
		return wtchDefaults{Width: 0.78, Depth: 0.46, Height: 2.38}, true
	case WatchmakerTypeGearLathe:
		return wtchDefaults{Width: 1.18, Depth: 0.62, Height: 0.96}, true
	case WatchmakerTypePendulumWall:
		return wtchDefaults{Width: 0.92, Depth: 0.42, Height: 2.05}, true
	case WatchmakerTypePartsCabinet:
		return wtchDefaults{Width: 1.48, Depth: 0.58, Height: 2.18}, true
	case WatchmakerTypeWatchDisplayCase:
		return wtchDefaults{Width: 1.56, Depth: 0.76, Height: 1.44}, true
	case WatchmakerTypeOrreryClock:
		return wtchDefaults{Width: 0.96, Depth: 0.96, Height: 1.52}, true
	case WatchmakerTypeWatchmakerShop:
		return wtchDefaults{Width: 8.60, Depth: 6.80, Height: 3.45}, true
	default:
		return wtchDefaults{}, false
	}
}

type wtchStyleSpec struct {
	brassRGB      [3]float32
	brassRough    float32
	brassMetal    float32
	walnutRGB     [3]float32
	walnutRough   float32
	steelRGB      [3]float32
	steelRough    float32
	steelMetal    float32
	copperRGB     [3]float32
	copperRough   float32
	enamelRGB     [3]float32
	glassRGB      [3]float32
	leatherRGB    [3]float32
	ironRGB       [3]float32
	velvetRGB     [3]float32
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

func wtchResolveStyle(name string) (string, wtchStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultWatchmakerStyle
	}
	switch s {
	case WatchmakerStyleGenevaBrass:
		return s, wtchStyleSpec{
			brassRGB:      [3]float32{0.86, 0.67, 0.27},
			brassRough:    0.19,
			brassMetal:    0.95,
			walnutRGB:     [3]float32{0.23, 0.13, 0.08},
			walnutRough:   0.48,
			steelRGB:      [3]float32{0.14, 0.22, 0.36},
			steelRough:    0.26,
			steelMetal:    0.90,
			copperRGB:     [3]float32{0.72, 0.39, 0.24},
			copperRough:   0.34,
			enamelRGB:     [3]float32{0.96, 0.94, 0.89},
			glassRGB:      [3]float32{0.76, 0.86, 0.92},
			leatherRGB:    [3]float32{0.09, 0.27, 0.16},
			ironRGB:       [3]float32{0.15, 0.16, 0.18},
			velvetRGB:     [3]float32{0.34, 0.09, 0.11},
			lampRGB:       [3]float32{1.00, 0.82, 0.46},
			lampGain:      4.2,
			skyZenith:     "#101624",
			skyHorizon:    "#2a3346",
			skyGround:     "#141210",
			fogColor:      "#1d2230",
			keyHex:        "#ffe7c2",
			fillHex:       "#7898c8",
			ambientHex:    "#38322c",
			keyIntensity:  2.10,
			fillIntensity: 0.82,
			ambientInt:    0.34,
			iblInt:        0.48,
			fogDensity:    0.0022,
		}, nil
	case WatchmakerStyleBlackforestWalnut:
		return s, wtchStyleSpec{
			brassRGB:      [3]float32{0.74, 0.54, 0.22},
			brassRough:    0.28,
			brassMetal:    0.91,
			walnutRGB:     [3]float32{0.16, 0.09, 0.05},
			walnutRough:   0.56,
			steelRGB:      [3]float32{0.20, 0.23, 0.26},
			steelRough:    0.34,
			steelMetal:    0.84,
			copperRGB:     [3]float32{0.62, 0.33, 0.20},
			copperRough:   0.40,
			enamelRGB:     [3]float32{0.92, 0.88, 0.78},
			glassRGB:      [3]float32{0.80, 0.83, 0.78},
			leatherRGB:    [3]float32{0.15, 0.24, 0.12},
			ironRGB:       [3]float32{0.12, 0.12, 0.12},
			velvetRGB:     [3]float32{0.28, 0.10, 0.08},
			lampRGB:       [3]float32{1.00, 0.70, 0.30},
			lampGain:      3.9,
			skyZenith:     "#0d100e",
			skyHorizon:    "#26211a",
			skyGround:     "#110d09",
			fogColor:      "#1e1914",
			keyHex:        "#ffd49b",
			fillHex:       "#907c64",
			ambientHex:    "#32271e",
			keyIntensity:  1.95,
			fillIntensity: 0.72,
			ambientInt:    0.32,
			iblInt:        0.42,
			fogDensity:    0.0028,
		}, nil
	case WatchmakerStyleSteampunkCopper:
		return s, wtchStyleSpec{
			brassRGB:      [3]float32{0.82, 0.52, 0.20},
			brassRough:    0.24,
			brassMetal:    0.94,
			walnutRGB:     [3]float32{0.28, 0.11, 0.07},
			walnutRough:   0.46,
			steelRGB:      [3]float32{0.24, 0.20, 0.18},
			steelRough:    0.36,
			steelMetal:    0.86,
			copperRGB:     [3]float32{0.84, 0.43, 0.24},
			copperRough:   0.26,
			enamelRGB:     [3]float32{0.91, 0.84, 0.68},
			glassRGB:      [3]float32{0.86, 0.76, 0.56},
			leatherRGB:    [3]float32{0.11, 0.30, 0.22},
			ironRGB:       [3]float32{0.18, 0.14, 0.13},
			velvetRGB:     [3]float32{0.42, 0.11, 0.12},
			lampRGB:       [3]float32{1.00, 0.58, 0.18},
			lampGain:      4.8,
			skyZenith:     "#140d0a",
			skyHorizon:    "#382316",
			skyGround:     "#160e0a",
			fogColor:      "#2c1c13",
			keyHex:        "#ffbf78",
			fillHex:       "#c87842",
			ambientHex:    "#3c2618",
			keyIntensity:  2.05,
			fillIntensity: 0.90,
			ambientInt:    0.30,
			iblInt:        0.44,
			fogDensity:    0.0032,
		}, nil
	case WatchmakerStyleModernSteel:
		return s, wtchStyleSpec{
			brassRGB:      [3]float32{0.78, 0.72, 0.56},
			brassRough:    0.22,
			brassMetal:    0.92,
			walnutRGB:     [3]float32{0.34, 0.29, 0.24},
			walnutRough:   0.52,
			steelRGB:      [3]float32{0.58, 0.64, 0.72},
			steelRough:    0.20,
			steelMetal:    0.94,
			copperRGB:     [3]float32{0.78, 0.54, 0.44},
			copperRough:   0.28,
			enamelRGB:     [3]float32{0.98, 0.99, 1.00},
			glassRGB:      [3]float32{0.84, 0.92, 0.98},
			leatherRGB:    [3]float32{0.12, 0.26, 0.28},
			ironRGB:       [3]float32{0.22, 0.24, 0.28},
			velvetRGB:     [3]float32{0.14, 0.18, 0.26},
			lampRGB:       [3]float32{0.92, 0.96, 1.00},
			lampGain:      4.4,
			skyZenith:     "#18202c",
			skyHorizon:    "#3c4a5e",
			skyGround:     "#1a1d22",
			fogColor:      "#262f3c",
			keyHex:        "#f2f7ff",
			fillHex:       "#90b6e4",
			ambientHex:    "#36404e",
			keyIntensity:  2.20,
			fillIntensity: 0.94,
			ambientInt:    0.38,
			iblInt:        0.54,
			fogDensity:    0.0018,
		}, nil
	default:
		return "", wtchStyleSpec{}, fmt.Errorf("scene: unsupported watchmaker style %q (want one of: %s)", name, strings.Join(WatchmakerStyles(), ", "))
	}
}

type wtchResolvedOpts struct {
	preset  string
	style   string
	palette wtchStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims wtchDefaults
	seed    int64
}

func wtchIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func wtchResolveOptions(opts WatchmakerOptions) (wtchResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultWatchmakerType
	}
	defs, ok := wtchDefaultDims(preset)
	if !ok {
		return wtchResolvedOpts{}, fmt.Errorf("scene: unsupported watchmaker type %q (want one of: %s)", opts.Type, strings.Join(WatchmakerTypes(), ", "))
	}

	styleName, pal, err := wtchResolveStyle(opts.Style)
	if err != nil {
		return wtchResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !wtchIsPosFinite(w) {
		return wtchResolvedOpts{}, fmt.Errorf("scene: watchmaker width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !wtchIsPosFinite(d) {
		return wtchResolvedOpts{}, fmt.Errorf("scene: watchmaker depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !wtchIsPosFinite(h) {
		return wtchResolvedOpts{}, fmt.Errorf("scene: watchmaker height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultWatchmakerSeed
	}

	return wtchResolvedOpts{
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

// wtchRNG is a deterministic xorshift64* PRNG for watchmaker prop generation.
type wtchRNG struct {
	state uint64
}

func wtchNewRNG(seed int64) *wtchRNG {
	s := uint64(seed) ^ 0x57544348484f524f
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &wtchRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *wtchRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *wtchRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *wtchRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// wtchMeshBuilder accumulates geometry for one PBR material slot.
type wtchMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type wtchBuilderSet struct {
	brass       wtchMeshBuilder
	walnut      wtchMeshBuilder
	bluedSteel  wtchMeshBuilder
	agedCopper  wtchMeshBuilder
	whiteEnamel wtchMeshBuilder
	domeGlass   wtchMeshBuilder
	leatherMat  wtchMeshBuilder
	castIron    wtchMeshBuilder
	velvet      wtchMeshBuilder
	warmLamp    wtchMeshBuilder
}

func (bs *wtchBuilderSet) AllBuilders() []*wtchMeshBuilder {
	return []*wtchMeshBuilder{
		&bs.brass,
		&bs.walnut,
		&bs.bluedSteel,
		&bs.agedCopper,
		&bs.whiteEnamel,
		&bs.domeGlass,
		&bs.leatherMat,
		&bs.castIron,
		&bs.velvet,
		&bs.warmLamp,
	}
}

func wtchClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func wtchVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func wtchVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func wtchVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func wtchVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func wtchVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func wtchVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func wtchVecNorm(a [3]float64) [3]float64 {
	l := wtchVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func wtchToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func wtchRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func wtchPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *wtchMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := wtchVecSub(c, a)
	ac := wtchVecSub(d, a)
	cr := wtchVecCross(ab, ac)
	if wtchVecLen(cr) < 1e-12 {
		return
	}
	n := wtchVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := wtchToVec3(n)
	b.Pos = append(b.Pos, wtchToVec3(a), wtchToVec3(c), wtchToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		wtchPlanarUV(a, n, uvScale),
		wtchPlanarUV(c, n, uvScale),
		wtchPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *wtchMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := wtchVecSub(c, a)
	ad := wtchVecSub(e, a)
	cr := wtchVecCross(ab, ad)
	if wtchVecLen(cr) < 1e-12 {
		cr = wtchVecCross(wtchVecSub(d, c), wtchVecSub(e, c))
		if wtchVecLen(cr) < 1e-12 {
			return
		}
	}
	n := wtchVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := wtchToVec3(n)
	b.Pos = append(b.Pos, wtchToVec3(a), wtchToVec3(c), wtchToVec3(d), wtchToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		wtchPlanarUV(a, n, uvScale),
		wtchPlanarUV(c, n, uvScale),
		wtchPlanarUV(d, n, uvScale),
		wtchPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *wtchMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *wtchMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return wtchVecAdd(center, wtchRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *wtchMeshBuilder) AddBeamBetween(a, c [3]float64, w, h float64) {
	dir := wtchVecSub(c, a)
	length := wtchVecLen(dir)
	if length < 1e-6 {
		return
	}
	fwd := wtchVecScale(dir, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(wtchVecDot(fwd, up)) > 0.96 {
		up = [3]float64{1, 0, 0}
	}
	right := wtchVecNorm(wtchVecCross(fwd, up))
	orthoUp := wtchVecNorm(wtchVecCross(right, fwd))

	hw, hh := w*0.5, h*0.5
	pt := func(base [3]float64, sx, sy float64) [3]float64 {
		return wtchVecAdd(base, wtchVecAdd(wtchVecScale(right, sx), wtchVecScale(orthoUp, sy)))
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

func (b *wtchMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

		n0 := wtchVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := wtchVecNorm([3]float64{c1 * nr, ny, s1 * nr})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		v0 := float32(0)
		v1 := float32(height)

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, wtchToVec3(p00), wtchToVec3(p01), wtchToVec3(p11), wtchToVec3(p10))
			b.Nrm = append(b.Nrm, wtchToVec3(n0), wtchToVec3(n0), wtchToVec3(n1), wtchToVec3(n1))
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

func (b *wtchMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	dir := wtchVecSub(c, a)
	length := wtchVecLen(dir)
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := wtchVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(wtchVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := wtchVecNorm(wtchVecCross(ref, axis))
	vAxis := wtchVecNorm(wtchVecCross(axis, uAxis))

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
		return wtchVecAdd(base, wtchVecAdd(wtchVecScale(uAxis, r*ca), wtchVecScale(vAxis, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := wtchVecAdd(wtchVecScale(uAxis, ca*nr), wtchVecScale(vAxis, sa*nr))
		return wtchVecNorm(wtchVecAdd(radial, wtchVecScale(axis, na)))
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
			b.Pos = append(b.Pos, wtchToVec3(p00), wtchToVec3(p10), wtchToVec3(p11), wtchToVec3(p01))
			b.Nrm = append(b.Nrm, wtchToVec3(n0), wtchToVec3(n1), wtchToVec3(n1), wtchToVec3(n0))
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

func (b *wtchMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return wtchVecNorm([3]float64{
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
				b.Pos = append(b.Pos, wtchToVec3(p00), wtchToVec3(p01), wtchToVec3(p11), wtchToVec3(p10))
				b.Nrm = append(b.Nrm,
					wtchToVec3(nrm(phi0, th0)),
					wtchToVec3(nrm(phi0, th1)),
					wtchToVec3(nrm(phi1, th1)),
					wtchToVec3(nrm(phi1, th0)),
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

// addHemisphere builds an open-bottom dome/cloche cap centered at center.
func (b *wtchMeshBuilder) addHemisphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return wtchVecNorm([3]float64{
			(sp * ct) / max(1e-6, rx),
			cp / max(1e-6, ry),
			(sp * st) / max(1e-6, rz),
		})
	}
	for i := range stacks {
		phi0 := (math.Pi * 0.5) * float64(i) / float64(stacks)
		phi1 := (math.Pi * 0.5) * float64(i+1) / float64(stacks)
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
				b.Pos = append(b.Pos, wtchToVec3(p00), wtchToVec3(p01), wtchToVec3(p11), wtchToVec3(p10))
				b.Nrm = append(b.Nrm,
					wtchToVec3(nrm(phi0, th0)),
					wtchToVec3(nrm(phi0, th1)),
					wtchToVec3(nrm(phi1, th1)),
					wtchToVec3(nrm(phi1, th0)),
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

func (b *wtchMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := wtchVecAdd(center, wtchRotEuler(lp, rx, ry, rz))
		n := wtchVecNorm(wtchRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, wtchToVec3(p00), wtchToVec3(p01), wtchToVec3(p11), wtchToVec3(p10))
			b.Nrm = append(b.Nrm, wtchToVec3(n00), wtchToVec3(n01), wtchToVec3(n11), wtchToVec3(n10))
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

func (b *wtchMeshBuilder) AddFlatRing(center [3]float64, innerR, outerR, thickness float64, segs int, rx, ry, rz float64) {
	if segs < 6 || outerR <= innerR || thickness < 1e-6 {
		return
	}
	hh := thickness * 0.5
	pt := func(r, y, ang float64) [3]float64 {
		lp := [3]float64{r * math.Cos(ang), y, r * math.Sin(ang)}
		return wtchVecAdd(center, wtchRotEuler(lp, rx, ry, rz))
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

// addGear builds a spoked horology cogwheel with radiating teeth around its rim.
func (b *wtchMeshBuilder) addGear(center [3]float64, radius, thickness float64, teeth, spokes int, rx, ry, rz float64) {
	if radius < 1e-4 || thickness < 1e-5 || teeth < 6 {
		return
	}
	rimInner := radius * 0.72
	rimOuter := radius * 0.88
	hubR := radius * 0.24
	b.AddFlatRing(center, rimInner, rimOuter, thickness, max(16, teeth), rx, ry, rz)

	// Central hub boss along local Y axis.
	aBot := wtchVecAdd(center, wtchRotEuler([3]float64{0, -thickness * 0.72, 0}, rx, ry, rz))
	aTop := wtchVecAdd(center, wtchRotEuler([3]float64{0, thickness * 0.72, 0}, rx, ry, rz))
	b.AddCylinderBetween(aBot, aTop, hubR, hubR, 12, true, true)

	// Radial spokes connecting hub to rim.
	if spokes < 3 {
		spokes = 4
	}
	spokeW := max(0.004, radius*0.09)
	spokeH := thickness * 0.65
	for i := range spokes {
		ang := 2.0 * math.Pi * float64(i) / float64(spokes)
		p0 := wtchVecAdd(center, wtchRotEuler([3]float64{hubR * 0.8 * math.Cos(ang), 0, hubR * 0.8 * math.Sin(ang)}, rx, ry, rz))
		p1 := wtchVecAdd(center, wtchRotEuler([3]float64{rimInner * 1.05 * math.Cos(ang), 0, rimInner * 1.05 * math.Sin(ang)}, rx, ry, rz))
		b.AddBeamBetween(p0, p1, spokeW, spokeH)
	}

	// Radiating gear teeth around outer rim.
	toothLen := radius - rimOuter
	toothW := max(0.003, (2.0*math.Pi*rimOuter/float64(teeth))*0.42)
	for i := range teeth {
		ang := 2.0 * math.Pi * float64(i) / float64(teeth)
		p0 := wtchVecAdd(center, wtchRotEuler([3]float64{(rimOuter - 0.002) * math.Cos(ang), 0, (rimOuter - 0.002) * math.Sin(ang)}, rx, ry, rz))
		p1 := wtchVecAdd(center, wtchRotEuler([3]float64{(rimOuter + toothLen) * math.Cos(ang), 0, (rimOuter + toothLen) * math.Sin(ang)}, rx, ry, rz))
		b.AddBeamBetween(p0, p1, toothW, thickness*0.92)
	}
}

func (b *wtchMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := wtchVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = wtchToVec3(n)
		}
	}
}

func (b *wtchMeshBuilder) InternalAppendFrom(src *wtchMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := wtchVecAdd(offset, wtchRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := wtchVecNorm(wtchRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, wtchToVec3(pr))
		b.Nrm = append(b.Nrm, wtchToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func wtchAppendSet(dst, src *wtchBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func wtchSetBoundsY(bs *wtchBuilderSet) (float64, float64) {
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

// wtchAddClockDial builds a white enamel dial facing +Z with brass bezel, 12 hour markers,
// and blued-steel hour and minute hands.
func wtchAddClockDial(bs *wtchBuilderSet, center [3]float64, radius, hourAng, minAng float64) {
	// Enamel dial plate.
	bs.whiteEnamel.AddCylinderBetween(
		[3]float64{center[0], center[1], center[2] - 0.008},
		[3]float64{center[0], center[1], center[2] + 0.006},
		radius, radius, 28, true, true,
	)
	// Polished brass bezel ring around the dial.
	bs.brass.AddTorus([3]float64{center[0], center[1], center[2] + 0.008}, radius, max(0.006, radius*0.06), 28, 8, math.Pi*0.5, 0, 0)

	// 12 radial blued-steel hour indices.
	for i := range 12 {
		ang := 2.0 * math.Pi * float64(i) / 12.0
		isCard := i%3 == 0
		rIn := radius * 0.76
		if isCard {
			rIn = radius * 0.70
		}
		rOut := radius * 0.90
		w := max(0.003, radius*0.032)
		if isCard {
			w *= 1.45
		}
		p0 := [3]float64{center[0] + rIn*math.Sin(ang), center[1] + rIn*math.Cos(ang), center[2] + 0.009}
		p1 := [3]float64{center[0] + rOut*math.Sin(ang), center[1] + rOut*math.Cos(ang), center[2] + 0.009}
		bs.bluedSteel.AddBeamBetween(p0, p1, w, max(0.003, radius*0.02))
	}

	// Blued-steel hour hand & minute hand + central brass pinion cap.
	hTip := [3]float64{center[0] + radius*0.52*math.Sin(hourAng), center[1] + radius*0.52*math.Cos(hourAng), center[2] + 0.015}
	mTip := [3]float64{center[0] + radius*0.76*math.Sin(minAng), center[1] + radius*0.76*math.Cos(minAng), center[2] + 0.020}
	bs.bluedSteel.AddBeamBetween([3]float64{center[0], center[1], center[2] + 0.015}, hTip, max(0.005, radius*0.06), max(0.003, radius*0.02))
	bs.bluedSteel.AddBeamBetween([3]float64{center[0], center[1], center[2] + 0.020}, mTip, max(0.004, radius*0.045), max(0.003, radius*0.02))
	bs.brass.AddCylinderBetween(
		[3]float64{center[0], center[1], center[2] + 0.006},
		[3]float64{center[0], center[1], center[2] + 0.028},
		max(0.007, radius*0.075), max(0.005, radius*0.055), 12, true, true,
	)
}

// BuildWatchmaker generates a deterministic procedural horology and watchmaker
// workshop prop asset aligned flush to y = 0 with clean UVs, outward unit normals,
// tangents, and multi-material PBR slots.
func BuildWatchmaker(opts WatchmakerOptions) (*scenemodel.Built, WatchmakerReport, error) {
	norm, err := wtchResolveOptions(opts)
	if err != nil {
		return nil, WatchmakerReport{}, err
	}

	rng := wtchNewRNG(norm.seed)
	var bs wtchBuilderSet

	switch norm.preset {
	case WatchmakerTypeHorologyBench:
		wtchBuildHorologyBench(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case WatchmakerTypeGrandfatherClock:
		wtchBuildGrandfatherClock(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case WatchmakerTypeGearLathe:
		wtchBuildGearLathe(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case WatchmakerTypePendulumWall:
		wtchBuildPendulumWall(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case WatchmakerTypePartsCabinet:
		wtchBuildPartsCabinet(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case WatchmakerTypeWatchDisplayCase:
		wtchBuildWatchDisplayCase(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case WatchmakerTypeOrreryClock:
		wtchBuildOrreryClock(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case WatchmakerTypeWatchmakerShop:
		wtchBuildWatchmakerShop(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := wtchSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type wtchSlot struct {
		name         string
		builder      *wtchMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []wtchSlot{
		{
			name:      "horology_brass",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: pal.brassRough,
			metallic:  pal.brassMetal,
		},
		{
			name:      "dark_walnut",
			builder:   &bs.walnut,
			color:     math3d.Vec4{X: pal.walnutRGB[0], Y: pal.walnutRGB[1], Z: pal.walnutRGB[2], W: 1.0},
			roughness: pal.walnutRough,
			metallic:  0.04,
		},
		{
			name:      "blued_steel",
			builder:   &bs.bluedSteel,
			color:     math3d.Vec4{X: pal.steelRGB[0], Y: pal.steelRGB[1], Z: pal.steelRGB[2], W: 1.0},
			roughness: pal.steelRough,
			metallic:  pal.steelMetal,
		},
		{
			name:      "aged_copper",
			builder:   &bs.agedCopper,
			color:     math3d.Vec4{X: pal.copperRGB[0], Y: pal.copperRGB[1], Z: pal.copperRGB[2], W: 1.0},
			roughness: pal.copperRough,
			metallic:  0.86,
		},
		{
			name:      "white_enamel",
			builder:   &bs.whiteEnamel,
			color:     math3d.Vec4{X: pal.enamelRGB[0], Y: pal.enamelRGB[1], Z: pal.enamelRGB[2], W: 1.0},
			roughness: 0.16,
			metallic:  0.06,
		},
		{
			name:         "dome_glass",
			builder:      &bs.domeGlass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.30},
			roughness:    0.04,
			metallic:     0.06,
			transmission: 0.80,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "green_leather",
			builder:   &bs.leatherMat,
			color:     math3d.Vec4{X: pal.leatherRGB[0], Y: pal.leatherRGB[1], Z: pal.leatherRGB[2], W: 1.0},
			roughness: 0.76,
			metallic:  0.02,
		},
		{
			name:      "cast_iron",
			builder:   &bs.castIron,
			color:     math3d.Vec4{X: pal.ironRGB[0], Y: pal.ironRGB[1], Z: pal.ironRGB[2], W: 1.0},
			roughness: 0.46,
			metallic:  0.78,
		},
		{
			name:      "velvet_lining",
			builder:   &bs.velvet,
			color:     math3d.Vec4{X: pal.velvetRGB[0], Y: pal.velvetRGB[1], Z: pal.velvetRGB[2], W: 1.0},
			roughness: 0.88,
			metallic:  0.02,
		},
		{
			name:      "warm_lamp",
			builder:   &bs.warmLamp,
			color:     math3d.Vec4{X: pal.lampRGB[0], Y: pal.lampRGB[1], Z: pal.lampRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.04,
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
			Indices:   authorwinding.FaceOutward(sl.builder.Pos, sl.builder.Nrm, sl.builder.Idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, WatchmakerReport{}, fmt.Errorf("scene: watchmaker %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, WatchmakerReport{}, fmt.Errorf("scene: watchmaker %q produced no geometry", norm.preset)
	}

	nodeName := "watchmaker_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, WatchmakerReport{}, err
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

	report := WatchmakerReport{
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
// 1. horology-bench: Watchmaker's loupe workbench with raised gallery, drawers,
//    green leather desk mat, articulated magnifying lamp, and exposed movement
// -----------------------------------------------------------------------------

func wtchBuildHorologyBench(bs *wtchBuilderSet, w, d, h float64, rng *wtchRNG) {
	hw, hd := w*0.5, d*0.5
	benchY := 0.90
	topThick := 0.055
	pedW := 0.42

	// Left & right dark-walnut drawer pedestals resting flush on y = 0.
	for _, side := range []float64{-1, 1} {
		x0 := side * (hw - 0.04 - pedW)
		x1 := side * (hw - 0.04)
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		// Base plinth & cabinet body.
		bs.walnut.AddBox(x0-0.012, 0, -hd+0.05, x1+0.012, 0.07, hd-0.05)
		bs.walnut.AddBox(x0, 0.07, -hd+0.06, x1, benchY-topThick, hd-0.06)

		// 5 graduated horology tool drawers with brass cup pulls and white enamel index cards.
		drawers := 5
		availH := benchY - topThick - 0.11
		step := availH / float64(drawers)
		cx := 0.5 * (x0 + x1)
		for i := range drawers {
			dy0 := 0.09 + float64(i)*step
			dy1 := dy0 + step - 0.014
			bs.walnut.AddBox(x0+0.025, dy0, hd-0.06, x1-0.025, dy1, hd-0.036)
			ym := 0.5 * (dy0 + dy1)
			bs.brass.AddBox(cx-0.048, ym-0.012, hd-0.036, cx+0.048, ym+0.012, hd-0.014)
			bs.whiteEnamel.AddBox(cx-0.032, ym+0.018, hd-0.036, cx+0.032, min(dy1-0.008, ym+0.036), hd-0.030)
		}
	}

	// Rear modesty panel & brass-sleeved footrest stretcher between pedestals.
	bs.walnut.AddBox(-hw+pedW+0.03, 0.14, -hd+0.08, hw-pedW-0.03, benchY-topThick-0.04, -hd+0.12)
	bs.walnut.AddBox(-hw+pedW+0.03, 0.15, -0.02, hw-pedW-0.03, 0.20, 0.04)
	bs.brass.AddCylinderBetween([3]float64{-hw + pedW + 0.04, 0.21, 0.01}, [3]float64{hw - pedW - 0.04, 0.21, 0.01}, 0.014, 0.014, 10, true, true)

	// Center pull-out catch tray under the knee well (catches dropped balance screws).
	bs.walnut.AddBox(-0.34, benchY-topThick-0.07, -0.18, 0.34, benchY-topThick-0.02, hd-0.02)
	bs.leatherMat.AddBox(-0.31, benchY-topThick-0.02, -0.15, 0.31, benchY-topThick-0.012, hd-0.04)
	bs.brass.AddBox(-0.06, benchY-topThick-0.055, hd-0.02, 0.06, benchY-topThick-0.035, hd+0.002)

	// Thick oiled dark walnut workbench slab with curved ergonomic forearm cutouts & 3-sided catch rim.
	bs.walnut.AddBox(-hw, benchY-topThick, -hd, hw, benchY, hd)
	rimH := 0.085
	bs.walnut.AddBox(-hw, benchY, -hd, hw, benchY+rimH, -hd+0.032)
	bs.walnut.AddBox(-hw, benchY, -hd, -hw+0.032, benchY+rimH, hd-0.08)
	bs.walnut.AddBox(hw-0.032, benchY, -hd, hw, benchY+rimH, hd-0.08)
	// Brass corner brackets along the raised gallery rim.
	bs.brass.AddBox(-hw-0.004, benchY+0.01, -hd-0.004, -hw+0.045, benchY+rimH+0.004, -hd+0.045)
	bs.brass.AddBox(hw-0.045, benchY+0.01, -hd-0.004, hw+0.004, benchY+rimH+0.004, -hd+0.045)

	// Inlaid watchmaker's green leather bench mat with brass corner tacks.
	bs.leatherMat.AddBox(-0.46, benchY, -0.24, 0.46, benchY+0.008, hd-0.06)
	for _, sx := range []float64{-0.44, 0.44} {
		for _, sz := range []float64{-0.22, hd - 0.08} {
			bs.brass.AddCylinder(sx, benchY+0.008, sz, 0.009, 0.007, 0.005, 8, true, true)
		}
	}

	// Exposed pocket-watch movement on a brass movement holder in the center of the mat.
	mvX := rng.RangeF(-0.04, 0.04)
	mvZ := 0.08
	bs.bluedSteel.AddBox(mvX-0.075, benchY+0.008, mvZ-0.055, mvX+0.075, benchY+0.038, mvZ+0.055)
	bs.brass.AddCylinder(mvX, benchY+0.038, mvZ, 0.052, 0.052, 0.014, 18, true, true)
	bs.brass.addGear([3]float64{mvX - 0.018, benchY + 0.056, mvZ - 0.012}, 0.026, 0.006, 12, 4, 0, rng.RangeF(0, 1.2), 0)
	bs.brass.addGear([3]float64{mvX + 0.022, benchY + 0.058, mvZ + 0.014}, 0.020, 0.006, 10, 4, 0, rng.RangeF(0, 1.2), 0)
	bs.agedCopper.addGear([3]float64{mvX + 0.004, benchY + 0.064, mvZ - 0.018}, 0.015, 0.005, 8, 3, 0, rng.RangeF(0, 1.2), 0)
	// Protective glass dust bell resting next to the movement.
	bs.brass.AddTorus([3]float64{mvX - 0.24, benchY + 0.014, mvZ - 0.04}, 0.072, 0.008, 18, 6, 0, 0, 0)
	bs.domeGlass.AddCylinder(mvX-0.24, benchY+0.014, mvZ-0.04, 0.070, 0.070, 0.075, 18, false, false)
	bs.domeGlass.addHemisphere([3]float64{mvX - 0.24, benchY + 0.089, mvZ - 0.04}, 0.070, 0.055, 0.070, 8, 18)

	// Watchmaker's brass eye loupe & precision blued-steel screwdriver carousel on the right.
	lx := 0.28 + rng.RangeF(-0.02, 0.02)
	lz := 0.14
	bs.brass.AddCylinder(lx, benchY+0.008, lz, 0.026, 0.018, 0.036, 14, true, true)
	bs.domeGlass.AddCylinder(lx, benchY+0.042, lz, 0.016, 0.016, 0.006, 12, true, true)
	// Rotating screwdriver stand with 6 blued-steel drivers.
	cxStand, czStand := 0.58, -0.10
	bs.brass.AddCylinder(cxStand, benchY, czStand, 0.068, 0.052, 0.022, 16, true, true)
	bs.brass.AddCylinder(cxStand, benchY+0.022, czStand, 0.014, 0.014, 0.105, 10, true, true)
	bs.brass.AddCylinder(cxStand, benchY+0.095, czStand, 0.056, 0.056, 0.014, 16, true, true)
	for i := range 6 {
		ang := 2.0 * math.Pi * float64(i) / 6.0
		sx := cxStand + 0.038*math.Cos(ang)
		sz := czStand + 0.038*math.Sin(ang)
		bs.bluedSteel.AddCylinder(sx, benchY+0.022, sz, 0.004, 0.004, 0.125, 8, true, true)
		bs.agedCopper.AddCylinder(sx, benchY+0.142, sz, 0.007, 0.006, 0.014, 8, true, true)
	}

	// Miniature benchtop brass staking press & oil cup set on the left.
	bs.castIron.AddBox(-0.66, benchY, -0.22, -0.50, benchY+0.03, -0.06)
	bs.castIron.AddBox(-0.64, benchY+0.03, -0.22, -0.56, benchY+0.21, -0.16)
	bs.castIron.AddBox(-0.64, benchY+0.17, -0.22, -0.56, benchY+0.21, -0.09)
	bs.bluedSteel.AddCylinder(-0.58, benchY+0.05, -0.12, 0.010, 0.010, 0.22, 10, true, true)
	bs.brass.AddCylinder(-0.58, benchY+0.26, -0.12, 0.024, 0.024, 0.016, 12, true, true)

	// Articulated brass magnifying bench lamp clamped to the rear-left gallery.
	lampBase := [3]float64{-0.42, benchY + 0.01, -hd + 0.06}
	bs.castIron.AddCylinder(lampBase[0], benchY, lampBase[2], 0.058, 0.048, 0.045, 14, true, true)
	elbow := [3]float64{-0.36, benchY + 0.34, -hd + 0.04}
	headPos := [3]float64{-0.06, min(h-0.06, benchY+0.48), 0.02}
	bs.brass.AddCylinderBetween(lampBase, elbow, 0.012, 0.011, 10, true, true)
	bs.brass.AddSphere(elbow, 0.022, 0.022, 0.022, 8, 10)
	bs.brass.AddCylinderBetween(elbow, headPos, 0.011, 0.010, 10, true, true)
	// Magnifying ring-lamp hood with central optical lens & warm emissive diffuser ring.
	bs.agedCopper.AddTorus(headPos, 0.115, 0.022, 24, 8, 0.24, 0, 0)
	bs.warmLamp.AddTorus([3]float64{headPos[0], headPos[1] - 0.016, headPos[2] + 0.004}, 0.098, 0.014, 24, 8, 0.24, 0, 0)
	bs.domeGlass.AddCylinder(headPos[0], headPos[1]-0.006, headPos[2], 0.082, 0.082, 0.012, 18, true, true)
}

// -----------------------------------------------------------------------------
// 2. grandfather-clock: Heirloom tall longcase clock with moonphase hood,
//    enamel dial, swinging brass pendulum, and triple suspended weights
// -----------------------------------------------------------------------------

func wtchBuildGrandfatherClock(bs *wtchBuilderSet, w, d, h float64, rng *wtchRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := 0.44
	trunkTop := 1.66
	hoodTop := h - 0.18

	// Stepped molded dark-walnut plinth base with brass corner feet.
	bs.brass.AddBox(-hw+0.02, 0, -hd+0.02, -hw+0.12, 0.04, -hd+0.12)
	bs.brass.AddBox(hw-0.12, 0, -hd+0.02, hw-0.02, 0.04, -hd+0.12)
	bs.brass.AddBox(-hw+0.02, 0, hd-0.12, -hw+0.12, 0.04, hd-0.02)
	bs.brass.AddBox(hw-0.12, 0, hd-0.12, hw-0.02, 0.04, hd-0.02)
	bs.walnut.AddBox(-hw, 0.03, -hd, hw, 0.14, hd)
	bs.walnut.AddBox(-hw+0.03, 0.14, -hd+0.025, hw-0.03, plinthH-0.05, hd-0.025)
	// Raised beveled front panel & brass inlay trim on plinth.
	bs.walnut.AddBox(-hw+0.09, 0.19, hd-0.025, hw-0.09, plinthH-0.10, hd-0.006)
	bs.brass.AddBox(-hw+0.08, 0.18, hd-0.012, hw-0.08, 0.195, hd)
	bs.walnut.AddBox(-hw+0.01, plinthH-0.05, -hd+0.01, hw-0.01, plinthH, hd-0.01)

	// Waist trunk cabinet with recessed glazed pendulum chamber.
	tw, td := hw*0.78, hd*0.82
	bs.walnut.AddBox(-tw, plinthH, -td, tw, trunkTop, -td+0.045)
	bs.velvet.AddBox(-tw+0.05, plinthH+0.02, -td+0.045, tw-0.05, trunkTop-0.02, -td+0.062)
	bs.walnut.AddBox(-tw, plinthH, -td, -tw+0.05, trunkTop, td)
	bs.walnut.AddBox(tw-0.05, plinthH, -td, tw, trunkTop, td)
	// Front glazed waist door stiles, rails, and glass pane.
	bs.walnut.AddBox(-tw+0.05, plinthH, td-0.035, tw-0.05, plinthH+0.07, td)
	bs.walnut.AddBox(-tw+0.05, trunkTop-0.07, td-0.035, tw-0.05, trunkTop, td)
	bs.domeGlass.AddBox(-tw+0.05, plinthH+0.07, td-0.020, tw-0.05, trunkTop-0.07, td-0.008)
	// Brass keyhole escutcheon & vertical quarter-columns on trunk corners.
	bs.brass.AddBox(tw-0.042, 0.5*(plinthH+trunkTop)-0.04, td, tw-0.014, 0.5*(plinthH+trunkTop)+0.04, td+0.014)
	for _, sx := range []float64{-tw + 0.02, tw - 0.02} {
		bs.brass.AddCylinder(sx, plinthH+0.04, td-0.01, 0.024, 0.024, 0.04, 12, true, true)
		bs.walnut.AddCylinder(sx, plinthH+0.08, td-0.01, 0.020, 0.018, trunkTop-plinthH-0.16, 12, true, true)
		bs.brass.AddCylinder(sx, trunkTop-0.08, td-0.01, 0.024, 0.024, 0.04, 12, true, true)
	}

	// Swinging gridiron brass pendulum & 3 cylindrical chain weights inside the trunk.
	swingAng := rng.RangeF(-0.10, 0.10)
	piv := [3]float64{0, trunkTop - 0.06, -0.02}
	rodLen := 0.94
	bobCenter := [3]float64{piv[0] + rodLen*math.Sin(swingAng), piv[1] - rodLen*math.Cos(swingAng), piv[2]}
	bs.brass.AddCylinderBetween(piv, bobCenter, 0.007, 0.007, 8, true, true)
	bs.bluedSteel.AddCylinderBetween(
		[3]float64{piv[0] - 0.018, piv[1], piv[2]},
		[3]float64{bobCenter[0] - 0.018, bobCenter[1] + 0.05, bobCenter[2]},
		0.004, 0.004, 8, true, true,
	)
	bs.bluedSteel.AddCylinderBetween(
		[3]float64{piv[0] + 0.018, piv[1], piv[2]},
		[3]float64{bobCenter[0] + 0.018, bobCenter[1] + 0.05, bobCenter[2]},
		0.004, 0.004, 8, true, true,
	)
	// Lenticular polished brass pendulum bob.
	bs.brass.AddSphere(bobCenter, 0.095, 0.095, 0.032, 12, 18)

	// Three suspended chime/time weights at staggered heights.
	weightHeights := [3]float64{1.12, 0.96, 1.24}
	weightXs := [3]float64{-0.13, 0.0, 0.13}
	for i := range 3 {
		wy := weightHeights[i] + rng.RangeF(-0.04, 0.04)
		wx := weightXs[i]
		wz := 0.05
		bs.bluedSteel.AddCylinder(wx, wy+0.22, wz, 0.004, 0.004, trunkTop-wy-0.22, 6, true, true)
		if i == 1 {
			bs.agedCopper.AddCylinder(wx, wy, wz, 0.034, 0.034, 0.22, 14, true, true)
		} else {
			bs.brass.AddCylinder(wx, wy, wz, 0.034, 0.034, 0.22, 14, true, true)
		}
		bs.brass.AddCylinder(wx, wy+0.215, wz, 0.037, 0.020, 0.018, 12, true, true)
	}

	// Upper clock hood with molding collar, fluted columns, enamel dial, and swan-neck pediment.
	bs.walnut.AddBox(-hw+0.01, trunkTop, -hd+0.01, hw-0.01, trunkTop+0.06, hd-0.01)
	bs.walnut.AddBox(-hw+0.02, trunkTop+0.06, -hd+0.02, hw-0.02, hoodTop, hd-0.06)
	// Hood front pillars.
	for _, sx := range []float64{-hw + 0.055, hw - 0.055} {
		bs.brass.AddCylinder(sx, trunkTop+0.06, hd-0.035, 0.032, 0.028, 0.04, 12, true, true)
		bs.walnut.AddCylinder(sx, trunkTop+0.10, hd-0.035, 0.026, 0.024, hoodTop-trunkTop-0.18, 12, true, true)
		bs.brass.AddCylinder(sx, hoodTop-0.08, hd-0.035, 0.028, 0.034, 0.04, 12, true, true)
	}

	// White enamel dial with brass spandrels, blued steel hands, and warm dial rim illumination.
	dialY := 0.5*(trunkTop+0.06+hoodTop) - 0.02
	dialZ := hd - 0.055
	hourAng := rng.RangeF(0.4, 5.8)
	minAng := rng.RangeF(0.2, 6.0)
	wtchAddClockDial(bs, [3]float64{0, dialY, dialZ}, 0.20, hourAng, minAng)
	// Brass moonphase arch above the dial.
	bs.brass.AddTorus([3]float64{0, dialY + 0.14, dialZ + 0.004}, 0.10, 0.010, 20, 6, math.Pi*0.5, 0, 0)
	bs.bluedSteel.AddCylinderBetween([3]float64{0, dialY + 0.14, dialZ - 0.004}, [3]float64{0, dialY + 0.14, dialZ + 0.006}, 0.095, 0.095, 18, true, true)
	bs.warmLamp.AddSphere([3]float64{0.025, dialY + 0.16, dialZ + 0.010}, 0.032, 0.032, 0.014, 10, 12)
	// Protective front hood glass.
	bs.domeGlass.AddBox(-hw+0.09, trunkTop+0.10, hd-0.016, hw-0.09, hoodTop-0.06, hd-0.006)

	// Molded cornice & swan-neck pediment crowned with 3 turned brass finials.
	bs.walnut.AddBox(-hw-0.02, hoodTop, -hd-0.01, hw+0.02, hoodTop+0.06, hd+0.02)
	for _, side := range []float64{-1, 1} {
		bs.walnut.AddBeamBetween(
			[3]float64{side * (hw - 0.02), hoodTop + 0.05, 0},
			[3]float64{side * 0.09, h - 0.07, 0},
			0.14, 0.07,
		)
		bs.brass.AddSphere([3]float64{side * 0.09, h - 0.06, hd - 0.02}, 0.026, 0.026, 0.026, 8, 10)
		// Outer corner brass urn finials.
		bs.brass.AddCylinder(side*(hw-0.04), hoodTop+0.06, 0, 0.022, 0.012, 0.05, 10, true, true)
		bs.brass.AddSphere([3]float64{side * (hw - 0.04), hoodTop + 0.13, 0}, 0.024, 0.034, 0.024, 10, 12)
	}
	// Central turned brass spire finial.
	bs.brass.AddCylinder(0, hoodTop+0.06, 0, 0.034, 0.018, 0.08, 12, true, true)
	bs.brass.AddSphere([3]float64{0, hoodTop + 0.16, 0}, 0.032, 0.046, 0.032, 10, 12)
	bs.brass.AddCylinder(0, hoodTop+0.20, 0, 0.012, 0.002, 0.06, 10, true, true)
}

// -----------------------------------------------------------------------------
// 3. gear-lathe: Precision horologist's benchtop watchmaker lathe on walnut stand
// -----------------------------------------------------------------------------

func wtchBuildGearLathe(bs *wtchBuilderSet, w, d, h float64, rng *wtchRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := 0.24

	// Heavy dark-walnut benchtop plinth with collet tray drawer & brass leveling feet.
	for _, sx := range []float64{-hw + 0.08, hw - 0.08} {
		for _, sz := range []float64{-hd + 0.08, hd - 0.08} {
			bs.brass.AddCylinder(sx, 0, sz, 0.032, 0.024, 0.035, 12, true, true)
		}
	}
	bs.walnut.AddBox(-hw, 0.03, -hd, hw, plinthH, hd)
	bs.brass.AddBox(-hw+0.04, 0.06, hd, hw-0.04, 0.08, hd+0.008)
	// Front collet storage drawer.
	bs.walnut.AddBox(-0.34, 0.09, hd-0.01, 0.34, plinthH-0.04, hd+0.015)
	bs.brass.AddBox(-0.07, 0.135, hd+0.015, 0.07, 0.165, hd+0.036)
	bs.leatherMat.AddBox(-hw+0.04, plinthH, -hd+0.04, hw-0.04, plinthH+0.008, hd-0.04)

	// Cast-iron lathe pedestal feet & horizontal blued-steel lathe bed bar (D-bed).
	bedY := plinthH + 0.17
	bs.castIron.AddBox(-0.42, plinthH+0.008, -0.10, -0.28, bedY, 0.10)
	bs.castIron.AddBox(0.32, plinthH+0.008, -0.10, 0.44, bedY, 0.10)
	bs.bluedSteel.AddCylinderBetween([3]float64{-0.46, bedY, 0}, [3]float64{0.46, bedY, 0}, 0.032, 0.032, 16, true, true)

	// Headstock casting on the left with multi-step brass drive pulley & 3-jaw blued-steel chuck.
	spindleY := bedY + 0.19
	bs.castIron.AddBox(-0.41, bedY-0.02, -0.075, -0.22, spindleY+0.04, 0.075)
	bs.bluedSteel.AddCylinderBetween([3]float64{-0.48, spindleY, 0}, [3]float64{-0.14, spindleY, 0}, 0.022, 0.022, 14, true, true)
	// Stepped brass belt pulley on the headstock spindle.
	bs.brass.AddCylinderBetween([3]float64{-0.39, spindleY, 0}, [3]float64{-0.35, spindleY, 0}, 0.078, 0.078, 20, true, true)
	bs.brass.AddCylinderBetween([3]float64{-0.35, spindleY, 0}, [3]float64{-0.31, spindleY, 0}, 0.064, 0.064, 20, true, true)
	bs.brass.AddCylinderBetween([3]float64{-0.31, spindleY, 0}, [3]float64{-0.27, spindleY, 0}, 0.050, 0.050, 20, true, true)
	// Indexing brass dividing gear mounted on rear of headstock.
	bs.brass.addGear([3]float64{-0.45, spindleY, 0}, 0.095, 0.016, 20, 5, 0, 0, math.Pi*0.5)

	// 3-jaw blued-steel chuck clamping a brass horology gear blank.
	bs.bluedSteel.AddCylinderBetween([3]float64{-0.18, spindleY, 0}, [3]float64{-0.11, spindleY, 0}, 0.068, 0.068, 18, true, true)
	for i := range 3 {
		ang := 2.0*math.Pi*float64(i)/3.0 + rng.RangeF(0, 0.4)
		jy := spindleY + 0.048*math.Cos(ang)
		jz := 0.048 * math.Sin(ang)
		bs.bluedSteel.AddOrientedBox([3]float64{-0.095, jy, jz}, [3]float64{0.036, 0.022, 0.022}, ang, 0, 0)
	}
	bs.brass.addGear([3]float64{-0.065, spindleY, 0}, 0.042, 0.014, 14, 4, 0, 0, math.Pi*0.5)

	// Compound cross-slide tool rest in the center with twin brass micrometer handwheels.
	bs.castIron.AddBox(-0.04, bedY-0.02, -0.06, 0.14, bedY+0.07, 0.16)
	bs.bluedSteel.AddBox(-0.02, bedY+0.07, -0.02, 0.12, bedY+0.13, 0.14)
	// Cutting graver bit aimed at the brass gear blank.
	bs.bluedSteel.AddBeamBetween([3]float64{0.04, spindleY - 0.01, 0.10}, [3]float64{-0.04, spindleY - 0.005, 0.035}, 0.016, 0.016)
	// Brass micrometer dials on cross-slide.
	bs.brass.AddCylinderBetween([3]float64{0.05, bedY + 0.10, 0.14}, [3]float64{0.05, bedY + 0.10, 0.21}, 0.028, 0.028, 14, true, true)
	bs.whiteEnamel.AddCylinderBetween([3]float64{0.05, bedY + 0.10, 0.155}, [3]float64{0.05, bedY + 0.10, 0.175}, 0.030, 0.030, 14, true, true)
	bs.brass.AddTorus([3]float64{0.05, bedY + 0.10, 0.21}, 0.042, 0.008, 16, 6, math.Pi*0.5, 0, 0)

	// Tailstock on the right with brass quill handwheel & dead center point.
	bs.castIron.AddBox(0.24, bedY-0.02, -0.065, 0.40, spindleY+0.035, 0.065)
	bs.bluedSteel.AddCylinderBetween([3]float64{0.14, spindleY, 0}, [3]float64{0.44, spindleY, 0}, 0.016, 0.016, 12, true, true)
	bs.bluedSteel.AddCylinderBetween([3]float64{0.10, spindleY, 0}, [3]float64{0.14, spindleY, 0}, 0.002, 0.016, 12, true, true)
	bs.brass.AddTorus([3]float64{0.46, spindleY, 0}, 0.058, 0.009, 18, 6, 0, 0, math.Pi*0.5)
	bs.brass.AddBeamBetween([3]float64{0.46, spindleY - 0.055, 0}, [3]float64{0.46, spindleY + 0.055, 0}, 0.010, 0.010)
	bs.brass.AddBeamBetween([3]float64{0.46, spindleY, -0.055}, [3]float64{0.46, spindleY, 0.055}, 0.010, 0.010)

	// Aged-copper watchmaker's oiler can & row of brass collets on the rear plinth.
	bs.agedCopper.AddCylinder(-0.46, plinthH+0.008, -0.20, 0.042, 0.026, 0.075, 14, true, true)
	bs.brass.AddCylinder(-0.46, plinthH+0.083, -0.20, 0.009, 0.003, 0.07, 10, true, true)
	for i := range 6 {
		cx := -0.18 + float64(i)*0.055
		bs.brass.AddCylinder(cx, plinthH+0.008, -0.21, 0.014, 0.011, 0.046, 10, true, true)
	}

	// Gooseneck brass machine lamp mounted behind the headstock illuminating the chuck.
	lBase := [3]float64{-0.22, plinthH + 0.008, -0.22}
	lMid := [3]float64{-0.18, min(h-0.06, spindleY+0.26), -0.20}
	lHead := [3]float64{-0.06, min(h-0.08, spindleY+0.20), -0.06}
	bs.brass.AddCylinderBetween(lBase, lMid, 0.011, 0.010, 10, true, true)
	bs.brass.AddCylinderBetween(lMid, lHead, 0.010, 0.009, 10, true, true)
	bs.agedCopper.AddCylinderBetween([3]float64{lHead[0], lHead[1] + 0.05, lHead[2]}, lHead, 0.022, 0.062, 14, true, false)
	bs.warmLamp.AddSphere([3]float64{lHead[0], lHead[1] - 0.005, lHead[2]}, 0.036, 0.024, 0.036, 10, 12)
}

// -----------------------------------------------------------------------------
// 4. pendulum-wall: Regulator wall clock & chime gallery mounted on a walnut
//    workshop display panel with exposed escapement & gridiron pendulum
// -----------------------------------------------------------------------------

func wtchBuildPendulumWall(bs *wtchBuilderSet, w, d, h float64, rng *wtchRNG) {
	hw, hd := w*0.5, d*0.5

	// Freestanding dark-walnut workshop wall panel & foot plinth so the regulator stands flush on y = 0.
	bs.walnut.AddBox(-hw, 0, -hd, hw, 0.10, hd)
	bs.brass.AddBox(-hw+0.03, 0.10, -hd+0.03, hw-0.03, 0.125, hd-0.03)
	bs.walnut.AddBox(-hw+0.04, 0.12, -hd+0.04, hw-0.04, h-0.06, -hd+0.12)
	// Crown molding along top of the display backboard.
	bs.walnut.AddBox(-hw-0.02, h-0.08, -hd+0.02, hw+0.02, h, -hd+0.16)

	// Molded regulator clock case mounted on the upper two-thirds of the backboard.
	caseBot := 0.48
	caseTop := h - 0.24
	cw := hw * 0.68
	czBack := -hd + 0.12
	czFront := czBack + 0.22
	bs.walnut.AddBox(-cw, caseBot, czBack, cw, caseTop, czBack+0.035)
	bs.velvet.AddBox(-cw+0.04, caseBot+0.04, czBack+0.035, cw-0.04, caseTop-0.04, czBack+0.050)
	bs.walnut.AddBox(-cw, caseBot, czBack, -cw+0.045, caseTop, czFront)
	bs.walnut.AddBox(cw-0.045, caseBot, czBack, cw, caseTop, czFront)
	bs.walnut.AddBox(-cw-0.03, caseBot-0.05, czBack, cw+0.03, caseBot+0.04, czFront+0.03)
	bs.walnut.AddBox(-cw-0.04, caseTop-0.04, czBack, cw+0.04, caseTop+0.05, czFront+0.04)
	// Turned walnut & brass drop finial under the clock case.
	bs.walnut.AddCylinder(0, caseBot-0.16, 0.5*(czBack+czFront), 0.012, 0.034, 0.11, 12, true, true)
	bs.brass.AddSphere([3]float64{0, caseBot - 0.17, 0.5 * (czBack + czFront)}, 0.022, 0.026, 0.022, 8, 10)

	// Regulator white enamel dial, subsidiary seconds ring, and visible brass escapement gears.
	dialY := caseTop - 0.30
	dialZ := czFront - 0.065
	wtchAddClockDial(bs, [3]float64{0, dialY, dialZ}, 0.18, rng.RangeF(0.5, 5.5), rng.RangeF(0.2, 5.9))
	// Exposed brass escape wheel & train gears visible just below the dial.
	bs.brass.addGear([3]float64{-0.075, dialY - 0.23, dialZ - 0.02}, 0.068, 0.012, 16, 5, math.Pi*0.5, 0, 0)
	bs.agedCopper.addGear([3]float64{0.055, dialY - 0.26, dialZ - 0.02}, 0.054, 0.012, 12, 4, math.Pi*0.5, 0, 0)
	bs.bluedSteel.AddCylinderBetween([3]float64{-0.075, dialY - 0.23, czBack + 0.04}, [3]float64{-0.075, dialY - 0.23, dialZ}, 0.008, 0.008, 8, true, true)
	bs.bluedSteel.AddCylinderBetween([3]float64{0.055, dialY - 0.26, czBack + 0.04}, [3]float64{0.055, dialY - 0.26, dialZ}, 0.008, 0.008, 8, true, true)

	// Gridiron temperature-compensated pendulum (alternating brass & blued-steel rods) + brass beat scale.
	swing := rng.RangeF(-0.08, 0.08)
	pTop := [3]float64{0, dialY - 0.20, czBack + 0.11}
	pLen := 0.72
	pBob := [3]float64{pTop[0] + pLen*math.Sin(swing), pTop[1] - pLen*math.Cos(swing), pTop[2]}
	for _, off := range []float64{-0.024, 0, 0.024} {
		a := [3]float64{pTop[0] + off, pTop[1], pTop[2]}
		c := [3]float64{pBob[0] + off, pBob[1] + 0.06, pBob[2]}
		if off == 0 {
			bs.brass.AddCylinderBetween(a, c, 0.006, 0.006, 8, true, true)
		} else {
			bs.bluedSteel.AddCylinderBetween(a, c, 0.004, 0.004, 8, true, true)
		}
	}
	bs.brass.AddSphere(pBob, 0.082, 0.082, 0.026, 12, 16)
	// Ivory enamel beat calibration arc at the base of the pendulum chamber.
	bs.whiteEnamel.AddBox(-0.14, caseBot+0.06, czBack+0.055, 0.14, caseBot+0.11, czBack+0.072)

	// Front glazed glass door & warm brass gallery picture sconce illuminating the dial from above.
	bs.domeGlass.AddBox(-cw+0.045, caseBot+0.04, czFront-0.016, cw-0.045, caseTop-0.04, czFront-0.006)
	bs.brass.AddBox(-0.09, caseTop+0.05, czBack+0.08, 0.09, caseTop+0.08, czFront+0.12)
	bs.brass.AddCylinderBetween([3]float64{-0.18, caseTop + 0.08, czFront + 0.12}, [3]float64{0.18, caseTop + 0.08, czFront + 0.12}, 0.026, 0.026, 14, true, true)
	bs.warmLamp.AddCylinderBetween([3]float64{-0.16, caseTop + 0.065, czFront + 0.12}, [3]float64{0.16, caseTop + 0.065, czFront + 0.12}, 0.016, 0.016, 12, true, true)
}

// -----------------------------------------------------------------------------
// 5. parts-cabinet: Tall apothecary-style horology parts & mainspring cabinet
// -----------------------------------------------------------------------------

func wtchBuildPartsCabinet(bs *wtchBuilderSet, w, d, h float64, rng *wtchRNG) {
	hw, hd := w*0.5, d*0.5
	lowerTop := 1.18
	corniceY := h - 0.12

	// Lower walnut chest of 20 shallow watch-parts drawers (4 columns x 5 rows).
	bs.walnut.AddBox(-hw-0.02, 0, -hd-0.01, hw+0.02, 0.09, hd+0.01)
	bs.walnut.AddBox(-hw, 0.09, -hd, hw, lowerTop-0.04, hd)
	bs.walnut.AddBox(-hw-0.025, lowerTop-0.04, -hd-0.02, hw+0.025, lowerTop, hd+0.03)

	cols, rows := 4, 5
	colW := (w - 0.14) / float64(cols)
	rowH := (lowerTop - 0.17) / float64(rows)
	for r := range rows {
		for c := range cols {
			x0 := -hw + 0.07 + float64(c)*colW + 0.012
			x1 := x0 + colW - 0.024
			y0 := 0.12 + float64(r)*rowH + 0.010
			y1 := y0 + rowH - 0.020
			pullOut := 0.0
			if (r*cols+c)%7 == int(rng.NextU64()%7) {
				pullOut = 0.035
			}
			bs.walnut.AddBox(x0, y0, hd-0.02, x1, y1, hd+0.018+pullOut)
			cx, cy := 0.5*(x0+x1), 0.5*(y0+y1)
			bs.brass.AddBox(cx-0.038, cy-0.014, hd+0.018+pullOut, cx+0.038, cy+0.014, hd+0.034+pullOut)
			bs.whiteEnamel.AddBox(cx-0.046, cy+0.020, hd+0.018+pullOut, cx+0.046, min(y1-0.008, cy+0.044), hd+0.024+pullOut)
		}
	}

	// Upper glazed vitrine cabinet stocked with brass mainspring trays, gear stacks & glass bell jars.
	uw, ud := hw-0.03, hd-0.04
	bs.walnut.AddBox(-uw, lowerTop, -ud, uw, corniceY, -ud+0.04)
	bs.velvet.AddBox(-uw+0.04, lowerTop+0.02, -ud+0.04, uw-0.04, corniceY-0.02, -ud+0.058)
	bs.walnut.AddBox(-uw, lowerTop, -ud, -uw+0.05, corniceY, ud)
	bs.walnut.AddBox(uw-0.05, lowerTop, -ud, uw, corniceY, ud)
	// Center mullion & double glass doors.
	bs.walnut.AddBox(-0.025, lowerTop, ud-0.035, 0.025, corniceY, ud)
	bs.brass.AddBox(-0.018, 0.5*(lowerTop+corniceY)-0.05, ud, 0.018, 0.5*(lowerTop+corniceY)+0.05, ud+0.016)
	bs.domeGlass.AddBox(-uw+0.05, lowerTop+0.03, ud-0.018, -0.025, corniceY-0.03, ud-0.008)
	bs.domeGlass.AddBox(0.025, lowerTop+0.03, ud-0.018, uw-0.05, corniceY-0.03, ud-0.008)

	// 3 interior walnut shelves holding horological spare parts, gears, and escapement domes.
	shelves := 3
	shelfStep := (corniceY - lowerTop) / float64(shelves+1)
	for s := range shelves {
		sy := lowerTop + shelfStep*float64(s+1)
		bs.walnut.AddBox(-uw+0.05, sy-0.014, -ud+0.058, uw-0.05, sy+0.014, ud-0.04)
		for k := range 5 {
			ix := -uw + 0.18 + (2*uw-0.36)*float64(k)/4.0 + rng.RangeF(-0.015, 0.015)
			iz := rng.RangeF(-0.04, 0.04)
			switch (s + k) % 3 {
			case 0:
				// Stacked brass mainspring barrels & gears.
				bs.brass.AddCylinder(ix, sy+0.014, iz, 0.055, 0.055, 0.028, 14, true, true)
				bs.brass.addGear([3]float64{ix, sy + 0.052, iz}, 0.062, 0.012, 14, 4, 0, rng.RangeF(0, 1.5), 0)
				bs.bluedSteel.AddCylinder(ix, sy+0.014, iz, 0.010, 0.010, 0.075, 8, true, true)
			case 1:
				// Glass cloche jar protecting a copper balance assembly.
				bs.walnut.AddCylinder(ix, sy+0.014, iz, 0.058, 0.054, 0.018, 14, true, true)
				bs.agedCopper.AddTorus([3]float64{ix, sy + 0.065, iz}, 0.032, 0.006, 14, 6, 0.4, 0, 0)
				bs.domeGlass.AddCylinder(ix, sy+0.032, iz, 0.048, 0.048, 0.072, 14, false, false)
				bs.domeGlass.addHemisphere([3]float64{ix, sy + 0.104, iz}, 0.048, 0.036, 0.048, 6, 14)
			default:
				// Porcelain dial blank & blued-steel hand tray.
				bs.walnut.AddBox(ix-0.065, sy+0.014, iz-0.055, ix+0.065, sy+0.036, iz+0.055)
				bs.whiteEnamel.AddCylinder(ix, sy+0.036, iz, 0.044, 0.044, 0.008, 16, true, true)
				bs.bluedSteel.AddBox(ix-0.03, sy+0.044, iz-0.005, ix+0.03, sy+0.048, iz+0.005)
			}
		}
	}

	// Crown cornice molding & warm interior cabinet display strip light.
	bs.walnut.AddBox(-hw-0.03, corniceY, -hd-0.02, hw+0.03, h-0.04, hd+0.02)
	bs.walnut.AddBox(-hw-0.05, h-0.04, -hd-0.04, hw+0.05, h, hd+0.04)
	bs.brass.AddBox(-hw-0.02, corniceY-0.015, hd-0.01, hw+0.02, corniceY+0.01, hd+0.03)
	bs.warmLamp.AddBox(-uw+0.10, corniceY-0.032, -ud+0.12, uw-0.10, corniceY-0.006, -ud+0.18)
}

// -----------------------------------------------------------------------------
// 6. watch-display-case: Boutique curved-glass watch vitrine counter with
//    velvet cushions, pocket watches, enamel dials, and recessed showcase lights
// -----------------------------------------------------------------------------

func wtchBuildWatchDisplayCase(bs *wtchBuilderSet, w, d, h float64, rng *wtchRNG) {
	hw, hd := w*0.5, d*0.5
	counterY := 0.94

	// Molded dark-walnut boutique showcase counter base with fluted brass corner pilasters.
	bs.walnut.AddBox(-hw-0.02, 0, -hd-0.02, hw+0.02, 0.09, hd+0.02)
	bs.brass.AddBox(-hw-0.01, 0.085, -hd-0.01, hw+0.01, 0.105, hd+0.01)
	bs.walnut.AddBox(-hw, 0.10, -hd, hw, counterY-0.04, hd)
	// Decorative front recessed walnut panels framed with brass beading.
	for _, side := range []float64{-1, 1} {
		px0 := side*0.06 + (side-1)*0.30
		px1 := px0 + 0.60
		bs.walnut.AddBox(px0, 0.18, hd, px1, counterY-0.14, hd+0.018)
		bs.brass.AddBox(px0-0.012, 0.17, hd, px1+0.012, 0.185, hd+0.022)
		bs.brass.AddBox(px0-0.012, counterY-0.145, hd, px1+0.012, counterY-0.13, hd+0.022)
	}
	bs.walnut.AddBox(-hw-0.03, counterY-0.04, -hd-0.03, hw+0.03, counterY, hd+0.03)

	// Green leather & crimson velvet stepped watch presentation deck inside the vitrine.
	bs.leatherMat.AddBox(-hw+0.05, counterY, -hd+0.05, hw-0.05, counterY+0.018, hd-0.05)
	bs.velvet.AddBox(-hw+0.10, counterY+0.018, -hd+0.08, hw-0.10, counterY+0.065, -0.02)
	bs.velvet.AddBox(-hw+0.10, counterY+0.018, 0.02, hw-0.10, counterY+0.040, hd-0.10)

	// Display 5 angled pocket watches & chronometers on brass easels across two tiers.
	for i := range 5 {
		wx := -hw + 0.24 + (w-0.48)*float64(i)/4.0
		rowBack := i%2 == 0
		wz := 0.15
		wy := counterY + 0.095
		if rowBack {
			wz = -0.14
			wy = counterY + 0.135
		}
		// Brass display easel stand & velvet cushion.
		bs.velvet.AddBox(wx-0.055, wy-0.055, wz-0.045, wx+0.055, wy-0.025, wz+0.045)
		bs.brass.AddCylinder(wx, wy-0.025, wz-0.01, 0.014, 0.010, 0.04, 10, true, true)
		// Watch case, crown bow, enamel dial, and blued-steel hands.
		rWatch := 0.058
		bs.brass.AddCylinderBetween([3]float64{wx, wy, wz - 0.014}, [3]float64{wx, wy, wz + 0.008}, rWatch*1.08, rWatch*1.08, 18, true, true)
		bs.brass.AddTorus([3]float64{wx, wy + rWatch*1.18, wz}, 0.016, 0.004, 12, 6, math.Pi*0.5, 0, 0)
		wtchAddClockDial(bs, [3]float64{wx, wy, wz + 0.008}, rWatch*0.92, rng.RangeF(0.3, 5.7), rng.RangeF(0.1, 6.0))
	}

	// Translucent curved glass showcase hood with brass structural ribs & recessed corner uplights.
	vitTop := h - 0.04
	glassH := vitTop - counterY
	// Brass corner frame posts & top gallery rail.
	for _, sx := range []float64{-hw + 0.04, hw - 0.04} {
		for _, sz := range []float64{-hd + 0.04, hd - 0.04} {
			bs.brass.AddCylinder(sx, counterY, sz, 0.016, 0.016, glassH*0.62, 10, true, true)
		}
		// Curved brass arch rib over each end.
		bs.brass.AddTorus([3]float64{sx, counterY + glassH*0.62, 0}, hd-0.04, 0.014, 24, 6, 0, 0, math.Pi*0.5)
	}
	bs.brass.AddCylinderBetween([3]float64{-hw + 0.04, vitTop, 0}, [3]float64{hw - 0.04, vitTop, 0}, 0.015, 0.015, 10, true, true)
	// Translucent curved glass walls and domed barrel-vault canopy.
	bs.domeGlass.AddBox(-hw+0.04, counterY+0.01, hd-0.045, hw-0.04, counterY+glassH*0.62, hd-0.032)
	bs.domeGlass.AddBox(-hw+0.04, counterY+0.01, -hd+0.032, hw-0.04, counterY+glassH*0.62, -hd+0.045)
	bs.domeGlass.AddBox(-hw+0.032, counterY+0.01, -hd+0.04, -hw+0.045, counterY+glassH*0.62, hd-0.04)
	bs.domeGlass.AddBox(hw-0.045, counterY+0.01, -hd+0.04, hw-0.032, counterY+glassH*0.62, hd-0.04)
	bs.domeGlass.addHemisphere([3]float64{0, counterY + glassH*0.62, 0}, hw-0.04, glassH*0.38, hd-0.04, 8, 22)

	// Warm recessed brass showcase spotlights on left & right interior corners.
	for _, sx := range []float64{-hw + 0.12, hw - 0.12} {
		bs.brass.AddCylinder(sx, counterY+0.015, -hd+0.12, 0.018, 0.014, 0.24, 10, true, true)
		bs.warmLamp.AddSphere([3]float64{sx, counterY + 0.26, -hd + 0.12}, 0.026, 0.026, 0.026, 8, 10)
	}
}

// -----------------------------------------------------------------------------
// 7. orrery-clock: Exposed brass clockwork planetary orrery under a tall glass
//    cloche dome on an octagonal dark-walnut & enamel chapter-ring plinth
// -----------------------------------------------------------------------------

func wtchBuildOrreryClock(bs *wtchBuilderSet, _, _, h float64, rng *wtchRNG) {
	baseTop := 0.44
	drumTop := 0.70

	// Stepped octagonal dark-walnut plinth with brass foot trim & front enamel dial plaque.
	bs.walnut.AddCylinder(0, 0, 0, 0.46, 0.44, 0.09, 8, true, true)
	bs.brass.AddCylinder(0, 0.09, 0, 0.42, 0.40, 0.025, 8, true, true)
	bs.walnut.AddCylinder(0, 0.115, 0, 0.36, 0.34, baseTop-0.16, 8, true, true)
	bs.walnut.AddCylinder(0, baseTop-0.045, 0, 0.42, 0.44, 0.045, 8, true, true)
	// Front clockwork time dial recessed into the plinth front face.
	wtchAddClockDial(bs, [3]float64{0, 0.26, 0.345}, 0.105, rng.RangeF(0.4, 5.6), rng.RangeF(0.2, 6.0))

	// Open-frame brass movement drum with 6 turned pillars, stepped gear train & enamel zodiac chapter ring.
	bs.brass.AddCylinder(0, baseTop, 0, 0.36, 0.36, 0.022, 24, true, true)
	bs.brass.AddCylinder(0, drumTop-0.022, 0, 0.36, 0.36, 0.022, 24, true, true)
	for i := range 6 {
		ang := 2.0 * math.Pi * float64(i) / 6.0
		px, pz := 0.31*math.Cos(ang), 0.31*math.Sin(ang)
		bs.brass.AddCylinder(px, baseTop+0.022, pz, 0.016, 0.016, drumTop-baseTop-0.044, 10, true, true)
	}
	// White enamel equatorial chapter ring around top of the drum.
	bs.whiteEnamel.AddFlatRing([3]float64{0, drumTop + 0.008, 0}, 0.25, 0.35, 0.014, 28, 0, 0, 0)
	bs.brass.AddTorus([3]float64{0, drumTop + 0.012, 0}, 0.35, 0.012, 28, 6, 0, 0, 0)

	// Exposed horology gear train stacked inside the open brass drum.
	bs.bluedSteel.AddCylinder(0, baseTop+0.02, 0, 0.018, 0.018, 0.56, 12, true, true)
	bs.brass.addGear([3]float64{0, baseTop + 0.08, 0}, 0.22, 0.018, 24, 6, 0, rng.RangeF(0, 1.5), 0)
	bs.agedCopper.addGear([3]float64{0.14, baseTop + 0.14, 0.08}, 0.12, 0.016, 16, 4, 0, rng.RangeF(0, 1.5), 0)
	bs.brass.addGear([3]float64{-0.13, baseTop + 0.19, -0.09}, 0.14, 0.016, 18, 5, 0, rng.RangeF(0, 1.5), 0)
	bs.brass.addGear([3]float64{0, baseTop + 0.22, 0}, 0.16, 0.016, 20, 5, 0, rng.RangeF(0, 1.5), 0)

	// Central glowing gilded sun sphere & 4 articulated planetary arms carrying copper/steel/brass orbs.
	sunPos := [3]float64{0, drumTop + 0.28, 0}
	bs.warmLamp.AddSphere(sunPos, 0.068, 0.068, 0.068, 12, 16)
	bs.brass.AddTorus(sunPos, 0.084, 0.007, 20, 6, 0.35, 0.2, 0)

	orbits := []struct {
		r      float64
		dy     float64
		orbR   float64
		matIdx int
	}{
		{0.14, -0.05, 0.022, 0},
		{0.21, 0.02, 0.032, 1},
		{0.28, -0.02, 0.040, 2},
		{0.33, 0.06, 0.028, 1},
	}
	for i, orb := range orbits {
		ang := rng.RangeF(0, 2.0*math.Pi) + float64(i)*1.45
		collarY := drumTop + 0.05 + float64(i)*0.042
		bs.brass.AddCylinder(0, collarY, 0, 0.034-float64(i)*0.004, 0.034-float64(i)*0.004, 0.024, 12, true, true)
		elbow := [3]float64{orb.r * math.Cos(ang), collarY + 0.012, orb.r * math.Sin(ang)}
		planet := [3]float64{orb.r * math.Cos(ang), sunPos[1] + orb.dy, orb.r * math.Sin(ang)}
		bs.brass.AddCylinderBetween([3]float64{0, collarY + 0.012, 0}, elbow, 0.007, 0.006, 8, true, true)
		bs.brass.AddCylinderBetween(elbow, planet, 0.006, 0.005, 8, true, true)
		switch orb.matIdx {
		case 0:
			bs.agedCopper.AddSphere(planet, orb.orbR, orb.orbR, orb.orbR, 10, 12)
		case 1:
			bs.bluedSteel.AddSphere(planet, orb.orbR, orb.orbR, orb.orbR, 10, 12)
		default:
			bs.brass.AddSphere(planet, orb.orbR, orb.orbR, orb.orbR, 10, 12)
			bs.agedCopper.AddTorus(planet, orb.orbR*1.65, 0.006, 18, 6, 0.42, ang, 0)
		}
	}

	// Tall protective translucent glass cloche dome seated on the walnut plinth rim.
	domeR := 0.39
	domeCylH := max(0.42, h-baseTop-domeR)
	bs.domeGlass.AddCylinder(0, baseTop, 0, domeR, domeR, domeCylH, 24, false, false)
	bs.domeGlass.addHemisphere([3]float64{0, baseTop + domeCylH, 0}, domeR, domeR*0.88, domeR, 10, 24)
}

// -----------------------------------------------------------------------------
// 8. watchmaker-shop: Assembled horology workshop scene combining multiple props
// -----------------------------------------------------------------------------

func wtchBuildWatchmakerShop(bs *wtchBuilderSet, w, d, h float64, rng *wtchRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.14

	// Dark-walnut parquet workshop floor deck with brass border inlay & rear wainscot wall.
	bs.walnut.AddBox(-hw, 0, -hd, hw, floorH, hd)
	bs.brass.AddBox(-hw+0.25, floorH, -hd+0.25, hw-0.25, floorH+0.010, -hd+0.30)
	bs.brass.AddBox(-hw+0.25, floorH, hd-0.30, hw-0.25, floorH+0.010, hd-0.25)
	bs.brass.AddBox(-hw+0.25, floorH, -hd+0.25, -hw+0.30, floorH+0.010, hd-0.25)
	bs.brass.AddBox(hw-0.30, floorH, -hd+0.25, hw-0.25, floorH+0.010, hd-0.25)

	// Rear dark-walnut paneled workshop wall with arched transom mullion window & overhead brass lamp.
	wallZ := -hd + 0.24
	bs.walnut.AddBox(-hw, floorH, -hd, hw, h, wallZ)
	bs.walnut.AddBox(-hw, h-0.14, -hd, hw, h, wallZ+0.12)
	// Arched workshop window frame centered on the rear wall.
	bs.castIron.AddBox(-1.10, 1.25, wallZ, 1.10, 2.75, wallZ+0.08)
	bs.domeGlass.AddBox(-1.02, 1.32, wallZ+0.02, 1.02, 2.68, wallZ+0.05)
	bs.castIron.AddBox(-0.03, 1.25, wallZ, 0.03, 2.75, wallZ+0.09)
	bs.castIron.AddBox(-1.10, 1.98, wallZ, 1.10, 2.04, wallZ+0.09)
	// Brass hanging workshop pendant lantern above the main bench.
	bs.brass.AddCylinder(0, h-0.72, -0.35, 0.014, 0.014, 0.72, 10, true, true)
	bs.agedCopper.AddCylinder(0, h-0.84, -0.35, 0.26, 0.09, 0.14, 18, false, true)
	bs.warmLamp.AddSphere([3]float64{0, h - 0.84, -0.35}, 0.085, 0.075, 0.085, 10, 12)

	// 1. Master watchmaker's horology bench centered in front of the window.
	var bench wtchBuilderSet
	wtchBuildHorologyBench(&bench, 1.68, 0.92, 1.48, rng)
	wtchAppendSet(bs, &bench, [3]float64{-0.25, floorH, -0.45}, 0, 0.06, 0, 1.0)

	// 2. Heirloom grandfather clock flanking left-rear corner.
	var gclock wtchBuilderSet
	wtchBuildGrandfatherClock(&gclock, 0.78, 0.46, 2.38, rng)
	wtchAppendSet(bs, &gclock, [3]float64{-3.25, floorH, -2.55}, 0, 0.18, 0, 1.0)

	// 3. Tall apothecary watch-parts & mainspring cabinet along right-rear wall.
	var cabinet wtchBuilderSet
	wtchBuildPartsCabinet(&cabinet, 1.48, 0.58, 2.18, rng)
	wtchAppendSet(bs, &cabinet, [3]float64{2.45, floorH, -2.55}, 0, -0.08, 0, 1.0)

	// 4. Regulator pendulum wall clock gallery on left-mid wall.
	var pwall wtchBuilderSet
	wtchBuildPendulumWall(&pwall, 0.92, 0.42, 2.05, rng)
	wtchAppendSet(bs, &pwall, [3]float64{-3.45, floorH, 0.25}, 0, math.Pi*0.42, 0, 0.98)

	// 5. Precision horologist's gear lathe mounted on a walnut side table to the right.
	sideTableH := 0.76
	bs.walnut.AddBox(1.95, floorH, -0.45, 3.35, floorH+sideTableH, 0.45)
	var lathe wtchBuilderSet
	wtchBuildGearLathe(&lathe, 1.18, 0.62, 0.96, rng)
	wtchAppendSet(bs, &lathe, [3]float64{2.65, floorH + sideTableH, 0.0}, 0, -0.35, 0, 0.96)

	// 6. Curved-glass boutique watch display case in the front-left showroom zone.
	var dcase wtchBuilderSet
	wtchBuildWatchDisplayCase(&dcase, 1.56, 0.76, 1.44, rng)
	wtchAppendSet(bs, &dcase, [3]float64{-1.85, floorH, 1.85}, 0, 0.24, 0, 1.0)

	// 7. Exposed brass astronomical orrery clock centerpiece in front-right zone.
	var orrery wtchBuilderSet
	wtchBuildOrreryClock(&orrery, 0.96, 0.96, 1.52, rng)
	wtchAppendSet(bs, &orrery, [3]float64{1.65, floorH, 1.85}, 0, -0.30, 0, 1.0)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with watchmaker atelier lighting
// -----------------------------------------------------------------------------

// BuildWatchmakerSceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated watchmaker prop GLB asset under style-matched atelier lighting.
func BuildWatchmakerSceneDoc(glbRelPath string, report WatchmakerReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.8, radius*2.40)

	az := 0.48
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.05, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := wtchLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := wtchResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = wtchResolveStyle(DefaultWatchmakerStyle)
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

	modelID := "watchmaker_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    wtchRoundF32(camX),
			Y:    wtchRoundF32(camY),
			PosZ: wtchRoundF32(camZ),
			RotX: wtchRoundF32(camPitch),
			RotY: wtchRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "atelier_key",
			Name: "Atelier Key Light",
			X:    wtchRoundF32(cx - dist*0.62),
			Y:    wtchRoundF32(cy + dist*1.10),
			PosZ: wtchRoundF32(cz + dist*0.65),
			RotX: -0.64,
			RotY: -0.62,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "bench_fill",
			Name: "Workshop Fill Light",
			X:    wtchRoundF32(cx + spanX*0.72),
			Y:    wtchRoundF32(max(1.8, spanY*0.86)),
			PosZ: wtchRoundF32(cz - spanZ*0.54),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     wtchRoundF32(max(14.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Watchmaker " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Watchmaker - " + report.Type,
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

// BuildWatchmakerSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated watchmaker asset.
func BuildWatchmakerSceneYAML(glbRelPath string, report WatchmakerReport) ([]byte, error) {
	doc := BuildWatchmakerSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate watchmaker scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode watchmaker scene: %w", err)
	}
	return raw, nil
}

func wtchLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(wtchClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func wtchRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
