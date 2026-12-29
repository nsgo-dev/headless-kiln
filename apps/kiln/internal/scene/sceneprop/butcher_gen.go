package sceneprop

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

// Supported procedural old-world butcher & delicatessen prop presets for BuildButcher.
const (
	ButcherTypeChoppingBlock = "chopping-block"
	ButcherTypeDeliCounter   = "deli-counter"
	ButcherTypeCleaverRack   = "cleaver-rack"
	ButcherTypeBrassScale    = "brass-scale"
	ButcherTypeSausageRail   = "sausage-rail"
	ButcherTypeColdLocker    = "cold-locker"
	ButcherTypeTileSink      = "tile-sink"
	ButcherTypeButcherShop   = "butcher-shop"
)

// Supported material and lighting styles for BuildButcher.
const (
	ButcherStyleVictorianTile  = "victorian-tile"
	ButcherStyleParisianMarble = "parisian-marble"
	ButcherStyleRusticTimber   = "rustic-timber"
	ButcherStyleModernSteel    = "modern-steel"
)

// Defaults for procedural butcher & delicatessen prop generation.
const (
	DefaultButcherType  = ButcherTypeChoppingBlock
	DefaultButcherStyle = ButcherStyleVictorianTile
	DefaultButcherSeed  = int64(1)
)

// ButcherTypes returns all 8 supported butcher prop presets in canonical order.
func ButcherTypes() []string {
	return []string{
		ButcherTypeChoppingBlock,
		ButcherTypeDeliCounter,
		ButcherTypeCleaverRack,
		ButcherTypeBrassScale,
		ButcherTypeSausageRail,
		ButcherTypeColdLocker,
		ButcherTypeTileSink,
		ButcherTypeButcherShop,
	}
}

// ButcherStyles returns all 4 supported butcher material and lighting styles in canonical order.
func ButcherStyles() []string {
	return []string{
		ButcherStyleVictorianTile,
		ButcherStyleParisianMarble,
		ButcherStyleRusticTimber,
		ButcherStyleModernSteel,
	}
}

// ButcherOptions configures procedural old-world butcher & delicatessen prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, clean UVs, outward
// unit normals, tangents, and multi-material PBR slots.
type ButcherOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// ButcherReport summarizes a generated procedural butcher prop asset.
type ButcherReport struct {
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

type btchDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func btchDefaultDims(preset string) (btchDefaults, bool) {
	switch preset {
	case ButcherTypeChoppingBlock:
		return btchDefaults{Width: 1.05, Depth: 0.85, Height: 0.92}, true
	case ButcherTypeDeliCounter:
		return btchDefaults{Width: 2.40, Depth: 1.08, Height: 1.32}, true
	case ButcherTypeCleaverRack:
		return btchDefaults{Width: 1.35, Depth: 0.42, Height: 1.55}, true
	case ButcherTypeBrassScale:
		return btchDefaults{Width: 0.58, Depth: 0.44, Height: 0.68}, true
	case ButcherTypeSausageRail:
		return btchDefaults{Width: 2.20, Depth: 0.72, Height: 2.35}, true
	case ButcherTypeColdLocker:
		return btchDefaults{Width: 1.65, Depth: 1.15, Height: 2.28}, true
	case ButcherTypeTileSink:
		return btchDefaults{Width: 1.35, Depth: 0.76, Height: 1.52}, true
	case ButcherTypeButcherShop:
		return btchDefaults{Width: 6.40, Depth: 5.20, Height: 3.45}, true
	default:
		return btchDefaults{}, false
	}
}

type btchStyleSpec struct {
	mapleRGB      [3]float32
	mapleRough    float32
	tileRGB       [3]float32
	tileRough     float32
	marbleRGB     [3]float32
	marbleRough   float32
	steelRGB      [3]float32
	steelRough    float32
	forgedRGB     [3]float32
	forgedRough   float32
	brassRGB      [3]float32
	brassRough    float32
	glassRGB      [3]float32
	meatRGB       [3]float32
	paperRGB      [3]float32
	glowRGB       [3]float32
	glowGain      float32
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

func btchResolveStyle(name string) (string, btchStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultButcherStyle
	}
	switch s {
	case ButcherStyleVictorianTile:
		return s, btchStyleSpec{
			mapleRGB:      [3]float32{0.72, 0.53, 0.34},
			mapleRough:    0.50,
			tileRGB:       [3]float32{0.93, 0.92, 0.88},
			tileRough:     0.16,
			marbleRGB:     [3]float32{0.86, 0.85, 0.82},
			marbleRough:   0.22,
			steelRGB:      [3]float32{0.74, 0.76, 0.78},
			steelRough:    0.28,
			forgedRGB:     [3]float32{0.20, 0.21, 0.23},
			forgedRough:   0.38,
			brassRGB:      [3]float32{0.84, 0.66, 0.26},
			brassRough:    0.20,
			glassRGB:      [3]float32{0.88, 0.95, 0.96},
			meatRGB:       [3]float32{0.62, 0.17, 0.14},
			paperRGB:      [3]float32{0.90, 0.84, 0.72},
			glowRGB:       [3]float32{1.00, 0.86, 0.56},
			glowGain:      2.4,
			skyZenith:     "#232c38",
			skyHorizon:    "#7a6c5d",
			skyGround:     "#2c2722",
			fogColor:      "#4e463d",
			keyHex:        "#ffe4b8",
			fillHex:       "#b3cce6",
			ambientHex:    "#7c7468",
			keyIntensity:  2.3,
			fillIntensity: 1.5,
			ambientInt:    0.58,
			iblInt:        0.88,
			fogDensity:    0.008,
		}, nil
	case ButcherStyleParisianMarble:
		return s, btchStyleSpec{
			mapleRGB:      [3]float32{0.58, 0.39, 0.24},
			mapleRough:    0.46,
			tileRGB:       [3]float32{0.95, 0.91, 0.84},
			tileRough:     0.18,
			marbleRGB:     [3]float32{0.90, 0.84, 0.80},
			marbleRough:   0.18,
			steelRGB:      [3]float32{0.76, 0.74, 0.72},
			steelRough:    0.26,
			forgedRGB:     [3]float32{0.18, 0.17, 0.19},
			forgedRough:   0.36,
			brassRGB:      [3]float32{0.89, 0.74, 0.36},
			brassRough:    0.18,
			glassRGB:      [3]float32{0.94, 0.94, 0.90},
			meatRGB:       [3]float32{0.68, 0.20, 0.16},
			paperRGB:      [3]float32{0.94, 0.88, 0.78},
			glowRGB:       [3]float32{1.00, 0.80, 0.46},
			glowGain:      2.6,
			skyZenith:     "#2a222c",
			skyHorizon:    "#8f7462",
			skyGround:     "#332722",
			fogColor:      "#5a483e",
			keyHex:        "#ffd89e",
			fillHex:       "#d6c4b8",
			ambientHex:    "#857265",
			keyIntensity:  2.4,
			fillIntensity: 1.6,
			ambientInt:    0.60,
			iblInt:        0.92,
			fogDensity:    0.009,
		}, nil
	case ButcherStyleRusticTimber:
		return s, btchStyleSpec{
			mapleRGB:      [3]float32{0.46, 0.30, 0.18},
			mapleRough:    0.62,
			tileRGB:       [3]float32{0.82, 0.74, 0.64},
			tileRough:     0.28,
			marbleRGB:     [3]float32{0.74, 0.69, 0.61},
			marbleRough:   0.32,
			steelRGB:      [3]float32{0.58, 0.56, 0.54},
			steelRough:    0.38,
			forgedRGB:     [3]float32{0.14, 0.13, 0.12},
			forgedRough:   0.48,
			brassRGB:      [3]float32{0.68, 0.49, 0.24},
			brassRough:    0.34,
			glassRGB:      [3]float32{0.90, 0.88, 0.80},
			meatRGB:       [3]float32{0.56, 0.16, 0.12},
			paperRGB:      [3]float32{0.82, 0.72, 0.56},
			glowRGB:       [3]float32{1.00, 0.70, 0.34},
			glowGain:      2.5,
			skyZenith:     "#241c16",
			skyHorizon:    "#6e513a",
			skyGround:     "#291e16",
			fogColor:      "#4a382a",
			keyHex:        "#ffc882",
			fillHex:       "#8fa3b0",
			ambientHex:    "#6e5a46",
			keyIntensity:  2.2,
			fillIntensity: 1.3,
			ambientInt:    0.54,
			iblInt:        0.82,
			fogDensity:    0.011,
		}, nil
	case ButcherStyleModernSteel:
		return s, btchStyleSpec{
			mapleRGB:      [3]float32{0.82, 0.69, 0.50},
			mapleRough:    0.44,
			tileRGB:       [3]float32{0.84, 0.87, 0.89},
			tileRough:     0.14,
			marbleRGB:     [3]float32{0.78, 0.80, 0.83},
			marbleRough:   0.20,
			steelRGB:      [3]float32{0.82, 0.84, 0.87},
			steelRough:    0.20,
			forgedRGB:     [3]float32{0.26, 0.28, 0.31},
			forgedRough:   0.30,
			brassRGB:      [3]float32{0.76, 0.70, 0.46},
			brassRough:    0.22,
			glassRGB:      [3]float32{0.86, 0.95, 0.99},
			meatRGB:       [3]float32{0.66, 0.18, 0.16},
			paperRGB:      [3]float32{0.93, 0.92, 0.89},
			glowRGB:       [3]float32{0.94, 0.97, 1.00},
			glowGain:      2.3,
			skyZenith:     "#1a2330",
			skyHorizon:    "#627285",
			skyGround:     "#22272e",
			fogColor:      "#3c4552",
			keyHex:        "#edf5ff",
			fillHex:       "#b8d4f0",
			ambientHex:    "#6c7888",
			keyIntensity:  2.5,
			fillIntensity: 1.7,
			ambientInt:    0.62,
			iblInt:        0.95,
			fogDensity:    0.006,
		}, nil
	default:
		return "", btchStyleSpec{}, fmt.Errorf("scene: unsupported butcher style %q (want one of: %s)", name, strings.Join(ButcherStyles(), ", "))
	}
}

type btchResolvedOpts struct {
	preset  string
	style   string
	palette btchStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims btchDefaults
	seed    int64
}

func btchIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func btchResolveOptions(opts ButcherOptions) (btchResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultButcherType
	}
	defs, ok := btchDefaultDims(preset)
	if !ok {
		return btchResolvedOpts{}, fmt.Errorf("scene: unsupported butcher type %q (want one of: %s)", opts.Type, strings.Join(ButcherTypes(), ", "))
	}

	styleName, pal, err := btchResolveStyle(opts.Style)
	if err != nil {
		return btchResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !btchIsPosFinite(w) {
		return btchResolvedOpts{}, fmt.Errorf("scene: butcher width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !btchIsPosFinite(d) {
		return btchResolvedOpts{}, fmt.Errorf("scene: butcher depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !btchIsPosFinite(h) {
		return btchResolvedOpts{}, fmt.Errorf("scene: butcher height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultButcherSeed
	}

	return btchResolvedOpts{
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

// btchRNG is a deterministic xorshift64* PRNG for butcher prop generation.
type btchRNG struct {
	state uint64
}

func btchNewRNG(seed int64) *btchRNG {
	s := uint64(seed) ^ 0x4254434853484f50
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &btchRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *btchRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *btchRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *btchRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// btchMeshBuilder accumulates geometry for one PBR material slot.
type btchMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type btchBuilderSet struct {
	maple  btchMeshBuilder
	tile   btchMeshBuilder
	marble btchMeshBuilder
	steel  btchMeshBuilder
	forged btchMeshBuilder
	brass  btchMeshBuilder
	glass  btchMeshBuilder
	meat   btchMeshBuilder
	paper  btchMeshBuilder
	glow   btchMeshBuilder
}

func (bs *btchBuilderSet) AllBuilders() []*btchMeshBuilder {
	return []*btchMeshBuilder{
		&bs.maple,
		&bs.tile,
		&bs.marble,
		&bs.steel,
		&bs.forged,
		&bs.brass,
		&bs.glass,
		&bs.meat,
		&bs.paper,
		&bs.glow,
	}
}

func btchClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func btchVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func btchVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func btchVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func btchVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func btchVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func btchVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func btchVecNorm(a [3]float64) [3]float64 {
	l := btchVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func btchToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func btchRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func (b *btchMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64, uScale, vScale float64) {
	nn := btchVecNorm(n)
	base := uint32(len(b.Pos))
	nv := btchToVec3(nn)
	b.Pos = append(b.Pos, btchToVec3(p0), btchToVec3(p1), btchToVec3(p2), btchToVec3(p3))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uScale), Y: 0},
		math3d.Vec2{X: float32(uScale), Y: float32(vScale)},
		math3d.Vec2{X: 0, Y: float32(vScale)},
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *btchMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	if dx < 1e-6 || dy < 1e-6 || dz < 1e-6 {
		return
	}
	// +Z
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1}, dx, dy)
	// -Z
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1}, dx, dy)
	// +X
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0}, dz, dy)
	// -X
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0}, dz, dy)
	// +Y
	b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0}, dx, dz)
	// -Y
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0}, dx, dz)
}

func (b *btchMeshBuilder) AddRotatedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	xf := func(p [3]float64) [3]float64 {
		return btchVecAdd(center, btchRotEuler(p, rx, ry, rz))
	}
	xn := func(n [3]float64) [3]float64 {
		return btchVecNorm(btchRotEuler(n, rx, ry, rz))
	}
	dx, dy, dz := size[0], size[1], size[2]
	// +Z
	b.AddQuad(xf([3]float64{-hx, -hy, hz}), xf([3]float64{hx, -hy, hz}), xf([3]float64{hx, hy, hz}), xf([3]float64{-hx, hy, hz}), xn([3]float64{0, 0, 1}), dx, dy)
	// -Z
	b.AddQuad(xf([3]float64{hx, -hy, -hz}), xf([3]float64{-hx, -hy, -hz}), xf([3]float64{-hx, hy, -hz}), xf([3]float64{hx, hy, -hz}), xn([3]float64{0, 0, -1}), dx, dy)
	// +X
	b.AddQuad(xf([3]float64{hx, -hy, hz}), xf([3]float64{hx, -hy, -hz}), xf([3]float64{hx, hy, -hz}), xf([3]float64{hx, hy, hz}), xn([3]float64{1, 0, 0}), dz, dy)
	// -X
	b.AddQuad(xf([3]float64{-hx, -hy, -hz}), xf([3]float64{-hx, -hy, hz}), xf([3]float64{-hx, hy, hz}), xf([3]float64{-hx, hy, -hz}), xn([3]float64{-1, 0, 0}), dz, dy)
	// +Y
	b.AddQuad(xf([3]float64{-hx, hy, hz}), xf([3]float64{hx, hy, hz}), xf([3]float64{hx, hy, -hz}), xf([3]float64{-hx, hy, -hz}), xn([3]float64{0, 1, 0}), dx, dz)
	// -Y
	b.AddQuad(xf([3]float64{-hx, -hy, -hz}), xf([3]float64{hx, -hy, -hz}), xf([3]float64{hx, -hy, hz}), xf([3]float64{-hx, -hy, hz}), xn([3]float64{0, -1, 0}), dx, dz)
}

func (b *btchMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	if h < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	y1 := y0 + h
	slope := (rBot - rTop) / h
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}
		n0 := btchVecNorm([3]float64{c0, slope, s0})
		n1 := btchVecNorm([3]float64{c1, slope, s1})
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		base := uint32(len(b.Pos))
		b.Pos = append(b.Pos, btchToVec3(p00), btchToVec3(p10), btchToVec3(p11), btchToVec3(p01))
		b.Nrm = append(b.Nrm, btchToVec3(n0), btchToVec3(n1), btchToVec3(n1), btchToVec3(n0))
		b.Uv = append(b.Uv,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: float32(h)},
			math3d.Vec2{X: u0, Y: float32(h)},
		)
		b.Idx = append(b.Idx, base, base+2, base+1, base, base+3, base+2)
	}
	if capTop && rTop > 1e-6 {
		centerIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)})
		b.Nrm = append(b.Nrm, math3d.Vec3{X: 0, Y: 1, Z: 0})
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx + rTop*c), Y: float32(y1), Z: float32(cz + rTop*s)})
			b.Nrm = append(b.Nrm, math3d.Vec3{X: 0, Y: 1, Z: 0})
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(next), ringStart+uint32(i))
		}
	}
	if capBot && rBot > 1e-6 {
		centerIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)})
		b.Nrm = append(b.Nrm, math3d.Vec3{X: 0, Y: -1, Z: 0})
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx + rBot*c), Y: float32(y0), Z: float32(cz + rBot*s)})
			b.Nrm = append(b.Nrm, math3d.Vec3{X: 0, Y: -1, Z: 0})
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(i), ringStart+uint32(next))
		}
	}
}

func (b *btchMeshBuilder) AddCylinderBetween(a, c [3]float64, rA, rC float64, segs int, capA, capC bool) {
	dir := btchVecSub(c, a)
	length := btchVecLen(dir)
	if length < 1e-6 || (rA < 1e-6 && rC < 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	axis := btchVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(btchVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	u := btchVecNorm(btchVecCross(axis, ref))
	v := btchVecNorm(btchVecCross(axis, u))
	slope := (rA - rC) / length

	ptAt := func(origin [3]float64, rad, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return btchVecAdd(origin, btchVecAdd(btchVecScale(u, rad*ca), btchVecScale(v, rad*sa)))
	}
	nrmAt := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := btchVecAdd(btchVecScale(u, ca), btchVecScale(v, sa))
		return btchVecNorm(btchVecAdd(radial, btchVecScale(axis, slope)))
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		p00 := ptAt(a, rA, a0)
		p10 := ptAt(a, rA, a1)
		p11 := ptAt(c, rC, a1)
		p01 := ptAt(c, rC, a0)
		n0 := nrmAt(a0)
		n1 := nrmAt(a1)
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		base := uint32(len(b.Pos))
		b.Pos = append(b.Pos, btchToVec3(p00), btchToVec3(p10), btchToVec3(p11), btchToVec3(p01))
		b.Nrm = append(b.Nrm, btchToVec3(n0), btchToVec3(n1), btchToVec3(n1), btchToVec3(n0))
		b.Uv = append(b.Uv,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: float32(length)},
			math3d.Vec2{X: u0, Y: float32(length)},
		)
		b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
	}
	if capA && rA > 1e-6 {
		negAxis := btchVecScale(axis, -1)
		centerIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, btchToVec3(a))
		b.Nrm = append(b.Nrm, btchToVec3(negAxis))
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			b.Pos = append(b.Pos, btchToVec3(ptAt(a, rA, ang)))
			b.Nrm = append(b.Nrm, btchToVec3(negAxis))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(next), ringStart+uint32(i))
		}
	}
	if capC && rC > 1e-6 {
		centerIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, btchToVec3(c))
		b.Nrm = append(b.Nrm, btchToVec3(axis))
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			b.Pos = append(b.Pos, btchToVec3(ptAt(c, rC, ang)))
			b.Nrm = append(b.Nrm, btchToVec3(axis))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(i), ringStart+uint32(next))
		}
	}
}

func (b *btchMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, rings, segs int) {
	if rx < 1e-6 || ry < 1e-6 || rz < 1e-6 {
		return
	}
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	base := uint32(len(b.Pos))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := math.Pi * v
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := 2.0 * math.Pi * u
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			p := [3]float64{center[0] + rx*nx, center[1] + ry*ny, center[2] + rz*nz}
			n := btchVecNorm([3]float64{nx / rx, ny / ry, nz / rz})
			b.Pos = append(b.Pos, btchToVec3(p))
			b.Nrm = append(b.Nrm, btchToVec3(n))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			i0 := base + uint32(r)*stride + uint32(s)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			if r > 0 {
				b.Idx = append(b.Idx, i0, i1, i2)
			}
			if r < rings-1 {
				b.Idx = append(b.Idx, i1, i3, i2)
			}
		}
	}
}

func (b *btchMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorR < 1e-6 || minorR < 1e-6 {
		return
	}
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 5 {
		minorSegs = 5
	}
	base := uint32(len(b.Pos))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := 2.0 * math.Pi * u
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := 2.0 * math.Pi * v
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			lp := [3]float64{r * ct, minorR * sp, r * st}
			ln := [3]float64{cp * ct, sp, cp * st}
			p := btchVecAdd(center, btchRotEuler(lp, rx, ry, rz))
			n := btchVecNorm(btchRotEuler(ln, rx, ry, rz))
			b.Pos = append(b.Pos, btchToVec3(p))
			b.Nrm = append(b.Nrm, btchToVec3(n))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(u * 2.0), Y: float32(v)})
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			b.Idx = append(b.Idx, i0, i2, i1, i1, i2, i3)
		}
	}
}

func (b *btchMeshBuilder) AddLathe(cx, y0, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 {
		return
	}
	if segs < 8 {
		segs = 8
	}
	for k := 0; k < len(profile)-1; k++ {
		r0, py0 := profile[k][0], y0+profile[k][1]
		r1, py1 := profile[k+1][0], y0+profile[k+1][1]
		dr := r1 - r0
		dy := py1 - py0
		segLen := math.Hypot(dr, dy)
		if segLen < 1e-6 || (r0 < 1e-6 && r1 < 1e-6) {
			continue
		}
		nr := dy / segLen
		ny := -dr / segLen
		v0 := float32(k) / float32(len(profile)-1)
		v1 := float32(k+1) / float32(len(profile)-1)
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			p00 := [3]float64{cx + r0*c0, py0, cz + r0*s0}
			p10 := [3]float64{cx + r0*c1, py0, cz + r0*s1}
			p11 := [3]float64{cx + r1*c1, py1, cz + r1*s1}
			p01 := [3]float64{cx + r1*c0, py1, cz + r1*s0}
			n0 := btchVecNorm([3]float64{nr * c0, ny, nr * s0})
			n1 := btchVecNorm([3]float64{nr * c1, ny, nr * s1})
			u0 := float32(i) / float32(segs)
			u1 := float32(i+1) / float32(segs)

			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, btchToVec3(p00), btchToVec3(p10), btchToVec3(p11), btchToVec3(p01))
			b.Nrm = append(b.Nrm, btchToVec3(n0), btchToVec3(n1), btchToVec3(n1), btchToVec3(n0))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u1, Y: v0},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u0, Y: v1},
			)
			b.Idx = append(b.Idx, base, base+2, base+1, base, base+3, base+2)
		}
	}
}

func (b *btchMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	if len(b.Pos) == 0 {
		return
	}
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	needNorm := math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
		if needNorm {
			n := btchVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = btchToVec3(n)
		}
	}
}

func (b *btchMeshBuilder) InternalAppendFrom(src *btchMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := btchVecAdd(offset, btchRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := btchVecNorm(btchRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, btchToVec3(pr))
		b.Nrm = append(b.Nrm, btchToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func btchAppendSet(dst, src *btchBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func btchSetBoundsY(bs *btchBuilderSet) (float64, float64) {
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

// btchAddPendantLamp builds a vintage enamel-hooded overhead butcher shop pendant lamp
// with brass socket, brushed steel drop rod, and warm emissive filament bulb.
func btchAddPendantLamp(bs *btchBuilderSet, topAnchor [3]float64, dropLen, shadeR float64) {
	x, yTop, z := topAnchor[0], topAnchor[1], topAnchor[2]
	if dropLen < 0.08 {
		dropLen = 0.08
	}
	if shadeR < 0.06 {
		shadeR = 0.06
	}
	yShade := yTop - dropLen
	// Ceiling canopy & drop rod.
	bs.brass.AddCylinder(x, yTop-0.025, z, 0.042, 0.032, 0.025, 12, true, true)
	bs.forged.AddCylinder(x, yShade+0.08, z, 0.010, 0.010, max(0.02, dropLen-0.10), 8, true, true)
	// Brass socket collar.
	bs.brass.AddCylinder(x, yShade+0.045, z, 0.028, 0.024, 0.045, 12, true, true)
	// Flared vintage enamel shade.
	shadeProf := [][2]float64{
		{shadeR, 0.0},
		{shadeR * 0.94, 0.015},
		{shadeR * 0.56, 0.068},
		{0.030, 0.092},
	}
	bs.forged.AddLathe(x, yShade, z, shadeProf, 16)
	bs.forged.AddLathe(x, yShade, z, [][2]float64{{0.022, 0.086}, {shadeR * 0.54, 0.063}, {shadeR * 0.90, 0.012}, {shadeR * 0.95, 0}, {shadeR, 0}}, 16)
	bs.brass.AddTorus([3]float64{x, yShade + 0.006, z}, shadeR*0.99, 0.007, 18, 6, 0, 0, 0)
	// Warm glowing bulb.
	bs.glow.AddSphere([3]float64{x, yShade + 0.012, z}, shadeR*0.24, shadeR*0.30, shadeR*0.24, 6, 10)
}

// btchAddCleaver builds a forged butcher's cleaver oriented vertically (blade down) or rotated.
func btchAddCleaver(bs *btchBuilderSet, center [3]float64, scale, rx, ry, rz float64) {
	var local btchBuilderSet
	// Heavy rectangular forged steel blade.
	local.forged.AddBox(-0.046*scale, -0.10*scale, -0.004*scale, 0.046*scale, 0.085*scale, 0.004*scale)
	// Honed steel cutting edge bevel along -X side.
	local.steel.AddBox(-0.052*scale, -0.10*scale, -0.0025*scale, -0.044*scale, 0.085*scale, 0.0025*scale)
	// Hanging hole boss ring near blade corner.
	local.brass.AddTorus([3]float64{0.024 * scale, -0.074 * scale, 0}, 0.010*scale, 0.003*scale, 10, 5, math.Pi*0.5, 0, 0)
	// Tang & wooden grip handle.
	local.maple.AddBox(-0.016*scale, 0.085*scale, -0.011*scale, 0.018*scale, 0.215*scale, 0.011*scale)
	// Brass bolster & 3 handle rivets.
	local.brass.AddBox(-0.020*scale, 0.080*scale, -0.013*scale, 0.022*scale, 0.095*scale, 0.013*scale)
	for i := range 3 {
		ryPos := (0.115 + float64(i)*0.036) * scale
		local.brass.AddCylinderBetween(
			[3]float64{0.001 * scale, ryPos, -0.013 * scale},
			[3]float64{0.001 * scale, ryPos, 0.013 * scale},
			0.0045*scale, 0.0045*scale, 8, true, true,
		)
	}
	btchAppendSet(bs, &local, center, rx, ry, rz, 1.0)
}

// btchAddSausageLink builds a cured hanging charcuterie sausage or salami chub with twine ties.
func btchAddSausageLink(bs *btchBuilderSet, hookPos [3]float64, length, radius float64, links int, tiltZ float64) {
	if links < 1 {
		links = 1
	}
	var local btchBuilderSet
	// Forged S-hook at top.
	local.forged.AddTorus([3]float64{0, -0.018, 0}, 0.016, 0.0038, 10, 5, math.Pi*0.5, 0, 0)
	local.forged.AddCylinder(0, -0.055, 0, 0.0036, 0.0036, 0.036, 6, true, true)
	// Twine loop.
	local.paper.AddCylinder(0, -0.095, 0, 0.003, 0.003, 0.042, 6, true, true)

	segH := length / float64(links)
	yCur := -0.095
	for range links {
		cy := yCur - segH*0.5
		local.meat.AddSphere([3]float64{0, cy, 0}, radius, segH*0.52, radius, 6, 10)
		// Twine band between links.
		local.paper.AddTorus([3]float64{0, yCur - segH, 0}, radius*0.62, 0.004, 10, 5, 0, 0, 0)
		yCur -= segH
	}
	btchAppendSet(bs, &local, hookPos, 0, 0, tiltZ, 1.0)
}

// btchAddTileWall adds a glazed subway-tile wall backing with recessed grout joints and brass trim.
func btchAddTileWall(bs *btchBuilderSet, x0, y0, z0, w, h, thick float64, rows, cols int) {
	// Main backing slab.
	bs.tile.AddBox(x0, y0, z0, x0+w, y0+h, z0+thick)
	// Subtle relief tile courses on the front (+Z) face.
	if rows > 0 && cols > 0 {
		tileH := h / float64(rows)
		tileW := w / float64(cols)
		gap := 0.006
		for r := range rows {
			stagger := 0.0
			if r%2 == 1 {
				stagger = tileW * 0.5
			}
			ty0 := y0 + float64(r)*tileH + gap
			ty1 := y0 + float64(r+1)*tileH - gap
			if ty1 <= ty0 {
				continue
			}
			for c := -1; c <= cols; c++ {
				tx0 := max(x0+gap, x0+float64(c)*tileW+stagger+gap)
				tx1 := min(x0+w-gap, x0+float64(c+1)*tileW+stagger-gap)
				if tx1-tx0 < 0.025 {
					continue
				}
				bs.tile.AddBox(tx0, ty0, z0+thick, tx1, ty1, z0+thick+0.006)
			}
		}
	}
}

// BuildButcher generates a deterministic procedural old-world butcher & delicatessen
// prop asset aligned flush to y = 0 with clean UVs, outward unit normals, tangents,
// and multi-material PBR slots.
func BuildButcher(opts ButcherOptions) (*scenemodel.Built, ButcherReport, error) {
	norm, err := btchResolveOptions(opts)
	if err != nil {
		return nil, ButcherReport{}, err
	}

	rng := btchNewRNG(norm.seed)
	var bs btchBuilderSet

	switch norm.preset {
	case ButcherTypeChoppingBlock:
		btchBuildChoppingBlock(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ButcherTypeDeliCounter:
		btchBuildDeliCounter(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ButcherTypeCleaverRack:
		btchBuildCleaverRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ButcherTypeBrassScale:
		btchBuildBrassScale(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ButcherTypeSausageRail:
		btchBuildSausageRail(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ButcherTypeColdLocker:
		btchBuildColdLocker(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ButcherTypeTileSink:
		btchBuildTileSink(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ButcherTypeButcherShop:
		btchBuildButcherShop(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := btchSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type btchSlot struct {
		name         string
		builder      *btchMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []btchSlot{
		{
			name:      "butcher_maple",
			builder:   &bs.maple,
			color:     math3d.Vec4{X: pal.mapleRGB[0], Y: pal.mapleRGB[1], Z: pal.mapleRGB[2], W: 1.0},
			roughness: pal.mapleRough,
			metallic:  0.02,
		},
		{
			name:      "subway_tile",
			builder:   &bs.tile,
			color:     math3d.Vec4{X: pal.tileRGB[0], Y: pal.tileRGB[1], Z: pal.tileRGB[2], W: 1.0},
			roughness: pal.tileRough,
			metallic:  0.04,
		},
		{
			name:      "carrara_marble",
			builder:   &bs.marble,
			color:     math3d.Vec4{X: pal.marbleRGB[0], Y: pal.marbleRGB[1], Z: pal.marbleRGB[2], W: 1.0},
			roughness: pal.marbleRough,
			metallic:  0.03,
		},
		{
			name:      "brushed_steel",
			builder:   &bs.steel,
			color:     math3d.Vec4{X: pal.steelRGB[0], Y: pal.steelRGB[1], Z: pal.steelRGB[2], W: 1.0},
			roughness: pal.steelRough,
			metallic:  0.90,
		},
		{
			name:      "forged_steel",
			builder:   &bs.forged,
			color:     math3d.Vec4{X: pal.forgedRGB[0], Y: pal.forgedRGB[1], Z: pal.forgedRGB[2], W: 1.0},
			roughness: pal.forgedRough,
			metallic:  0.86,
		},
		{
			name:      "polished_brass",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: pal.brassRough,
			metallic:  0.92,
		},
		{
			name:         "display_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.42},
			roughness:    0.08,
			metallic:     0.04,
			transmission: 0.72,
			ior:          1.50,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "cured_charcuterie",
			builder:   &bs.meat,
			color:     math3d.Vec4{X: pal.meatRGB[0], Y: pal.meatRGB[1], Z: pal.meatRGB[2], W: 1.0},
			roughness: 0.46,
			metallic:  0.02,
		},
		{
			name:      "butcher_paper",
			builder:   &bs.paper,
			color:     math3d.Vec4{X: pal.paperRGB[0], Y: pal.paperRGB[1], Z: pal.paperRGB[2], W: 1.0},
			roughness: 0.78,
			metallic:  0.01,
		},
		{
			name:      "pendant_glow",
			builder:   &bs.glow,
			color:     math3d.Vec4{X: pal.glowRGB[0], Y: pal.glowRGB[1], Z: pal.glowRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.glowRGB[0] * pal.glowGain,
				Y: pal.glowRGB[1] * pal.glowGain,
				Z: pal.glowRGB[2] * pal.glowGain,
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
			return nil, ButcherReport{}, fmt.Errorf("scene: butcher %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, ButcherReport{}, fmt.Errorf("scene: butcher %q produced no geometry", norm.preset)
	}

	nodeName := "butcher_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, ButcherReport{}, err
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

	report := ButcherReport{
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
// 1. chopping-block: Heavy end-grain maple butcher block with tie-rods, slatted
//    undershelf, side knife rack, brass towel rail, and resting forged cleaver.
// -----------------------------------------------------------------------------

func btchBuildChoppingBlock(bs *btchBuilderSet, w, d, h float64, rng *btchRNG) {
	hw, hd := w*0.5, d*0.5
	slabH := 0.24
	slabBot := h - slabH
	legW := 0.095

	// Heavy laminated end-grain maple block top.
	bs.maple.AddBox(-hw, slabBot, -hd, hw, h, hd)
	// Subtle end-grain checker cap tiles on top surface.
	cols, rows := 6, 5
	cellW := (w - 0.06) / float64(cols)
	cellD := (d - 0.06) / float64(rows)
	for r := range rows {
		for c := range cols {
			if (r+c)%2 == 0 {
				x0 := -hw + 0.03 + float64(c)*cellW + 0.004
				z0 := -hd + 0.03 + float64(r)*cellD + 0.004
				bs.maple.AddBox(x0, h, z0, x0+cellW-0.008, h+0.004, z0+cellD-0.008)
			}
		}
	}

	// Forged iron tension bands & brass tie-rod bolt heads around slab perimeter.
	for _, bandY := range []float64{slabBot + 0.055, h - 0.055} {
		bs.forged.AddBox(-hw-0.008, bandY-0.012, -hd-0.008, hw+0.008, bandY+0.012, -hd+0.004)
		bs.forged.AddBox(-hw-0.008, bandY-0.012, hd-0.004, hw+0.008, bandY+0.012, hd+0.008)
		bs.forged.AddBox(-hw-0.008, bandY-0.012, -hd, -hw+0.004, bandY+0.012, hd)
		bs.forged.AddBox(hw-0.004, bandY-0.012, -hd, hw+0.008, bandY+0.012, hd)
		for i := range 3 {
			tz := -hd*0.65 + float64(i)*hd*0.65
			bs.brass.AddSphere([3]float64{-hw - 0.012, bandY, tz}, 0.014, 0.014, 0.014, 5, 8)
			bs.brass.AddSphere([3]float64{hw + 0.012, bandY, tz}, 0.014, 0.014, 0.014, 5, 8)
		}
	}

	// Four stout legs with brass floor ferrules.
	legX := hw - legW*0.72
	legZ := hd - legW*0.72
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx, lz := sx*legX, sz*legZ
			bs.maple.AddBox(lx-legW*0.5, 0.05, lz-legW*0.5, lx+legW*0.5, slabBot, lz+legW*0.5)
			bs.brass.AddBox(lx-legW*0.54, 0, lz-legW*0.54, lx+legW*0.54, 0.055, lz+legW*0.54)
		}
	}

	// Lower stretcher frame & slatted undershelf.
	shelfY := 0.22
	bs.maple.AddBox(-legX, shelfY, -legZ-0.025, legX, shelfY+0.04, -legZ+0.025)
	bs.maple.AddBox(-legX, shelfY, legZ-0.025, legX, shelfY+0.04, legZ+0.025)
	bs.maple.AddBox(-legX-0.025, shelfY, -legZ, -legX+0.025, shelfY+0.04, legZ)
	bs.maple.AddBox(legX-0.025, shelfY, -legZ, legX+0.025, shelfY+0.04, legZ)
	slats := 6
	for i := range slats {
		t := float64(i) / float64(slats-1)
		sz := -legZ*0.82 + t*(legZ*1.64)
		bs.maple.AddBox(-legX+0.03, shelfY+0.035, sz-0.032, legX-0.03, shelfY+0.055, sz+0.032)
	}

	// Wrapped butcher-paper parcel & salt crock on the lower shelf.
	bs.paper.AddBox(-0.26, shelfY+0.055, -0.14, 0.08, shelfY+0.175, 0.14)
	bs.forged.AddBox(-0.10, shelfY+0.052, -0.145, -0.08, shelfY+0.178, 0.145)
	bs.tile.AddCylinder(0.24, shelfY+0.055, 0.04, 0.085, 0.080, 0.16, 14, true, true)
	bs.maple.AddCylinder(0.24, shelfY+0.215, 0.04, 0.088, 0.088, 0.022, 14, true, true)

	// Side brushed-steel knife holder bar on +X face & brass towel rail on -X face.
	bs.steel.AddBox(hw+0.008, slabBot+0.09, -hd*0.58, hw+0.038, slabBot+0.15, hd*0.58)
	btchAddCleaver(bs, [3]float64{hw + 0.048, slabBot + 0.04, -0.12}, 0.85, 0, math.Pi*0.5, 0)
	// Brass towel bar on -X face.
	bs.brass.AddCylinderBetween([3]float64{-hw, slabBot + 0.12, -hd * 0.52}, [3]float64{-hw - 0.075, slabBot + 0.12, -hd * 0.52}, 0.012, 0.012, 8, true, true)
	bs.brass.AddCylinderBetween([3]float64{-hw, slabBot + 0.12, hd * 0.52}, [3]float64{-hw - 0.075, slabBot + 0.12, hd * 0.52}, 0.012, 0.012, 8, true, true)
	bs.brass.AddCylinderBetween([3]float64{-hw - 0.075, slabBot + 0.12, -hd * 0.56}, [3]float64{-hw - 0.075, slabBot + 0.12, hd * 0.56}, 0.010, 0.010, 10, true, true)

	// Hero cleaver embedded at a slight deterministic angle on top of the block + cured cut.
	cleaverTilt := rng.RangeF(-0.18, 0.18)
	btchAddCleaver(bs, [3]float64{-0.16, h + 0.075, -0.08}, 1.05, 0.08, 0.35+cleaverTilt, -0.42)
	// Cured roast / salami log & marble resting tray on right half of block.
	bs.marble.AddBox(0.06, h+0.004, -0.22, 0.40, h+0.026, 0.24)
	bs.meat.AddSphere([3]float64{0.23, h + 0.082, 0.01}, 0.11, 0.058, 0.17, 8, 12)
	bs.paper.AddTorus([3]float64{0.23, h + 0.082, -0.06}, 0.064, 0.005, 12, 5, math.Pi*0.5, 0, 0)
	bs.paper.AddTorus([3]float64{0.23, h + 0.082, 0.06}, 0.064, 0.005, 12, 5, math.Pi*0.5, 0, 0)
}

// -----------------------------------------------------------------------------
// 2. deli-counter: Refrigerated glass-front meat & delicatessen display counter
//    with glazed tile front, Carrara marble worktop, AlphaBlend display glass,
//    chilled stainless trays of cured meats, and warm interior light bar.
// -----------------------------------------------------------------------------

func btchBuildDeliCounter(bs *btchBuilderSet, w, d, h float64, rng *btchRNG) {
	hw, hd := w*0.5, d*0.5
	baseH := h * 0.62
	kickH := 0.09

	// Brass floor kickplate & main refrigerated body.
	bs.brass.AddBox(-hw+0.02, 0, -hd+0.04, hw-0.02, kickH, hd-0.02)
	bs.steel.AddBox(-hw, kickH, -hd, hw, baseH, hd-0.05)

	// Glazed subway-tile customer-facing front panel (+Z).
	btchAddTileWall(bs, -hw+0.04, kickH+0.02, hd-0.05, w-0.08, baseH-kickH-0.05, 0.04, 5, 10)
	// Brass perimeter molding around front tile bay.
	bs.brass.AddBox(-hw, kickH, hd-0.01, hw, kickH+0.028, hd+0.012)
	bs.brass.AddBox(-hw, baseH-0.032, hd-0.01, hw, baseH, hd+0.012)
	bs.brass.AddBox(-hw, kickH, hd-0.01, -hw+0.032, baseH, hd+0.012)
	bs.brass.AddBox(hw-0.032, kickH, hd-0.01, hw, baseH, hd+0.012)

	// Thick Carrara marble top slab & rear service ledge.
	bs.marble.AddBox(-hw-0.02, baseH, -hd-0.04, hw+0.02, baseH+0.045, hd+0.03)
	// Rear butcher's maple cutting ledge overhanging -Z.
	bs.maple.AddBox(-hw+0.06, baseH+0.01, -hd-0.12, hw-0.06, baseH+0.055, -hd+0.14)

	// Interior chilled stainless steel display deck & tiered trays.
	deckY := baseH + 0.045
	bs.steel.AddBox(-hw+0.05, deckY, -hd+0.20, hw-0.05, deckY+0.025, hd-0.06)

	trayCount := 4
	traySpan := (w - 0.24) / float64(trayCount)
	for i := range trayCount {
		tx0 := -hw + 0.12 + float64(i)*traySpan + 0.02
		tx1 := tx0 + traySpan - 0.04
		tcx := 0.5 * (tx0 + tx1)
		// Angled stainless platter.
		bs.steel.AddBox(tx0, deckY+0.025, -hd+0.24, tx1, deckY+0.055, hd-0.12)
		// Butcher paper liner.
		bs.paper.AddBox(tx0+0.018, deckY+0.055, -hd+0.26, tx1-0.018, deckY+0.062, hd-0.14)
		// Assorted charcuterie / meat cuts inside each tray.
		for k := range 3 {
			cz := -hd + 0.36 + float64(k)*0.18 + rng.RangeF(-0.015, 0.015)
			rx := (tx1 - tx0) * rng.RangeF(0.26, 0.36)
			ry := rng.RangeF(0.036, 0.058)
			rz := rng.RangeF(0.055, 0.078)
			bs.meat.AddSphere([3]float64{tcx + rng.RangeF(-0.04, 0.04), deckY + 0.062 + ry*0.8, cz}, rx, ry, rz, 6, 10)
		}
		// Small brass price-tag stand.
		bs.brass.AddCylinder(tcx, deckY+0.055, hd-0.17, 0.016, 0.012, 0.008, 8, true, true)
		bs.brass.AddCylinder(tcx, deckY+0.063, hd-0.17, 0.003, 0.003, 0.055, 6, true, true)
		bs.paper.AddRotatedBox([3]float64{tcx, deckY + 0.125, hd - 0.17}, [3]float64{0.075, 0.045, 0.006}, -0.35, 0, 0)
	}

	// Translucent AlphaBlend glass showcase hood & brass/steel stanchions.
	glassTopY := h
	glassFrontZ := hd - 0.03
	glassTopFrontZ := hd - 0.24
	// Vertical end glass panels (-X and +X).
	bs.glass.AddBox(-hw+0.025, deckY+0.02, -hd+0.18, -hw+0.040, glassTopY-0.02, glassTopFrontZ)
	bs.glass.AddBox(hw-0.040, deckY+0.02, -hd+0.18, hw-0.025, glassTopY-0.02, glassTopFrontZ)
	// Angled front display glass pane.
	frontMidY := 0.5 * (deckY + glassTopY)
	frontMidZ := 0.5 * (glassFrontZ + glassTopFrontZ)
	frontH := math.Hypot(glassTopY-deckY, glassFrontZ-glassTopFrontZ)
	frontTilt := math.Atan2(glassFrontZ-glassTopFrontZ, glassTopY-deckY)
	bs.glass.AddRotatedBox([3]float64{0, frontMidY, frontMidZ}, [3]float64{w - 0.06, frontH, 0.014}, -frontTilt, 0, 0)
	// Flat top serving glass shelf.
	bs.glass.AddBox(-hw+0.02, glassTopY-0.016, -hd+0.18, hw-0.02, glassTopY, glassTopFrontZ)

	// Brushed brass & steel glass frame rails and vertical mullions.
	bs.brass.AddBox(-hw+0.01, glassTopY-0.022, glassTopFrontZ-0.02, hw-0.01, glassTopY+0.006, glassTopFrontZ+0.01)
	bs.brass.AddBox(-hw+0.01, glassTopY-0.022, -hd+0.16, hw-0.01, glassTopY+0.006, -hd+0.19)
	for _, mx := range []float64{-hw + 0.03, 0, hw - 0.03} {
		bs.steel.AddCylinderBetween(
			[3]float64{mx, deckY + 0.01, glassFrontZ},
			[3]float64{mx, glassTopY - 0.01, glassTopFrontZ},
			0.014, 0.014, 8, true, true,
		)
		bs.steel.AddCylinder(mx, deckY+0.01, -hd+0.175, 0.014, 0.014, glassTopY-deckY-0.02, 8, true, true)
	}

	// Warm emissive under-hood display lamp bar.
	bs.steel.AddBox(-hw+0.14, glassTopY-0.048, glassTopFrontZ-0.09, hw-0.14, glassTopY-0.022, glassTopFrontZ-0.03)
	bs.glow.AddBox(-hw+0.18, glassTopY-0.056, glassTopFrontZ-0.078, hw-0.18, glassTopY-0.044, glassTopFrontZ-0.042)
}

// -----------------------------------------------------------------------------
// 3. cleaver-rack: Glazed subway-tile & maple wall-standing butcher's tool rack
//    with forged cleavers, breaking knives, sharpening steel & brass work lamp.
// -----------------------------------------------------------------------------

func btchBuildCleaverRack(bs *btchBuilderSet, w, d, h float64, rng *btchRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := 0.14
	ledgeY := 0.72

	// Floor-standing tiled & steel frame base so the rack rests solidly at y = 0.
	bs.forged.AddBox(-hw, 0, -hd, hw, plinthH, hd)
	bs.marble.AddBox(-hw+0.02, plinthH, -hd+0.02, hw-0.02, ledgeY, hd-0.06)

	// Glazed subway-tile upper backboard.
	btchAddTileWall(bs, -hw+0.03, ledgeY, -hd+0.04, w-0.06, h-ledgeY-0.06, 0.07, 6, 8)
	// Forged steel outer surround frame & brass cornice rail.
	bs.forged.AddBox(-hw, ledgeY, -hd+0.02, -hw+0.04, h, -hd+0.13)
	bs.forged.AddBox(hw-0.04, ledgeY, -hd+0.02, hw, h, -hd+0.13)
	bs.brass.AddBox(-hw-0.02, h-0.06, -hd+0.01, hw+0.02, h, -hd+0.16)

	// Marble tool drip ledge with maple knife-block rail.
	bs.marble.AddBox(-hw-0.02, ledgeY, -hd+0.02, hw+0.02, ledgeY+0.045, hd)
	bs.maple.AddBox(-hw+0.08, ledgeY+0.045, -hd+0.12, hw-0.08, ledgeY+0.085, -hd+0.24)

	// Dual horizontal brushed-steel magnetic knife bars.
	bar1Y := ledgeY + (h-ledgeY)*0.68
	bar2Y := ledgeY + (h-ledgeY)*0.34
	barZ := -hd + 0.145
	bs.steel.AddBox(-hw+0.08, bar1Y-0.028, barZ-0.015, hw-0.08, bar1Y+0.028, barZ+0.018)
	bs.brass.AddBox(-hw+0.08, bar1Y+0.024, barZ-0.015, hw-0.08, bar1Y+0.034, barZ+0.022)
	bs.steel.AddBox(-hw+0.08, bar2Y-0.024, barZ-0.015, hw-0.08, bar2Y+0.024, barZ+0.018)

	// Upper row: 3 heavy forged cleavers of graduated size.
	for i := range 3 {
		cx := -hw*0.58 + float64(i)*hw*0.58
		sc := 1.08 - float64(i)*0.12
		btchAddCleaver(bs, [3]float64{cx, bar1Y - 0.04, barZ + 0.028}, sc, 0, 0, rng.RangeF(-0.04, 0.04))
	}

	// Lower row: breaking knives & honing steel.
	knifeCount := 4
	for i := range knifeCount {
		kx := -hw*0.64 + float64(i)*(hw*1.28/float64(knifeCount-1))
		bladeLen := 0.22 - float64(i)*0.025
		// Narrow steel blade.
		bs.steel.AddBox(kx-0.014, bar2Y-bladeLen, barZ+0.020, kx+0.014, bar2Y+0.02, barZ+0.026)
		// Brass bolster & maple handle.
		bs.brass.AddBox(kx-0.018, bar2Y+0.018, barZ+0.014, kx+0.018, bar2Y+0.032, barZ+0.032)
		bs.maple.AddBox(kx-0.013, bar2Y+0.032, barZ+0.015, kx+0.013, bar2Y+0.135, barZ+0.031)
	}

	// Honing steel resting horizontally on brass cradle hooks on the marble ledge.
	bs.steel.AddCylinderBetween([3]float64{-0.22, ledgeY + 0.075, hd - 0.08}, [3]float64{0.18, ledgeY + 0.075, hd - 0.08}, 0.008, 0.006, 8, true, true)
	bs.maple.AddCylinderBetween([3]float64{0.18, ledgeY + 0.075, hd - 0.08}, [3]float64{0.31, ledgeY + 0.075, hd - 0.08}, 0.015, 0.013, 10, true, true)
	bs.brass.AddTorus([3]float64{0.32, ledgeY + 0.075, hd - 0.08}, 0.014, 0.0035, 10, 5, 0, math.Pi*0.5, 0)

	// Overhead brass gooseneck lamp illuminating the rack.
	bs.brass.AddCylinderBetween([3]float64{0, h - 0.03, -hd + 0.14}, [3]float64{0, h - 0.03, 0.04}, 0.010, 0.010, 8, true, true)
	btchAddPendantLamp(bs, [3]float64{0, h - 0.02, 0.04}, 0.12, 0.095)
}

// -----------------------------------------------------------------------------
// 4. brass-scale: Old-world butcher's brass hanging-pan balance scale on a
//    Carrara marble plinth with brass weight set and graduated balance dial.
// -----------------------------------------------------------------------------

func btchBuildBrassScale(bs *btchBuilderSet, w, d, h float64, rng *btchRNG) {
	hw, hd := w*0.5, d*0.5
	baseH := 0.075

	// Four turned brass bun feet.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.brass.AddSphere([3]float64{sx * (hw - 0.055), 0.018, sz * (hd - 0.055)}, 0.026, 0.018, 0.026, 6, 10)
		}
	}

	// Stepped Carrara marble plinth base.
	bs.marble.AddBox(-hw, 0.022, -hd, hw, baseH, hd)
	bs.marble.AddBox(-hw+0.022, baseH, -hd+0.022, hw-0.022, baseH+0.024, hd-0.022)
	topBaseY := baseH + 0.024

	// Turned central fluted brass column.
	colTopY := h * 0.84
	colProf := [][2]float64{
		{0.075, 0.0},
		{0.068, 0.025},
		{0.042, 0.055},
		{0.032, 0.14},
		{0.038, 0.18},
		{0.024, colTopY - topBaseY - 0.08},
		{0.036, colTopY - topBaseY - 0.04},
		{0.018, colTopY - topBaseY},
	}
	bs.brass.AddLathe(0, topBaseY, 0, colProf, 16)
	// Decorative finial spire.
	bs.brass.AddSphere([3]float64{0, colTopY + 0.035, 0}, 0.024, 0.032, 0.024, 6, 10)
	bs.brass.AddCylinder(0, colTopY+0.062, 0, 0.010, 0.002, 0.045, 8, true, true)

	// Balance pivot fulcrum & slightly tilted horizontal beam.
	tilt := rng.RangeF(-0.07, 0.07)
	beamLen := w * 0.82
	bs.brass.AddRotatedBox([3]float64{0, colTopY - 0.02, 0}, [3]float64{beamLen, 0.022, 0.018}, 0, 0, tilt)
	// Central fulcrum collar & downward balance pointer needle.
	bs.forged.AddCylinderBetween([3]float64{0, colTopY - 0.02, -0.022}, [3]float64{0, colTopY - 0.02, 0.022}, 0.016, 0.016, 10, true, true)
	bs.forged.AddRotatedBox([3]float64{0, colTopY - 0.08, 0.018}, [3]float64{0.008, 0.11, 0.006}, 0, 0, tilt)
	// White enamel/tile graduated dial plate behind pointer.
	bs.tile.AddBox(-0.055, colTopY-0.14, 0.008, 0.055, colTopY-0.09, 0.015)
	bs.brass.AddTorus([3]float64{0, colTopY - 0.115, 0.012}, 0.046, 0.005, 16, 5, math.Pi*0.5, 0, 0)

	// Twin suspended polished brass weighing pans hung from 3 rods each.
	panR := min(w*0.21, d*0.36)
	hangDrop := h * 0.42
	for _, side := range []float64{-1, 1} {
		endX := side * (beamLen * 0.48)
		endY := (colTopY - 0.02) + math.Sin(tilt)*endX
		panY := endY - hangDrop
		// Top suspension hook ring.
		bs.brass.AddTorus([3]float64{endX, endY - 0.014, 0}, 0.014, 0.0035, 10, 5, math.Pi*0.5, 0, 0)
		// Three suspension chains/rods.
		for k := range 3 {
			ang := 2.0 * math.Pi * float64(k) / 3.0
			px := endX + math.Cos(ang)*panR*0.92
			pz := math.Sin(ang) * panR * 0.92
			bs.brass.AddCylinderBetween([3]float64{endX, endY - 0.024, 0}, [3]float64{px, panY + 0.012, pz}, 0.0035, 0.0035, 6, true, true)
		}
		// Concave brass weighing dish pan.
		panProf := [][2]float64{
			{0, -0.016},
			{panR * 0.65, -0.012},
			{panR, 0.014},
			{panR * 1.04, 0.018},
		}
		bs.brass.AddLathe(endX, panY, 0, panProf, 18)
		// Its upper side, a sheet thickness above.
		bs.brass.AddLathe(endX, panY, 0, [][2]float64{{panR * 1.04, 0.018}, {panR * 0.99, 0.0165}, {panR * 0.64, -0.009}, {0, -0.013}}, 18)
		bs.brass.AddTorus([3]float64{endX, panY + 0.016, 0}, panR*1.02, 0.005, 18, 6, 0, 0, 0)

		if side < 0 {
			// Wrapped meat parcel resting on the left pan.
			bs.paper.AddBox(endX-panR*0.55, panY-0.004, -panR*0.42, endX+panR*0.55, panY+0.056, panR*0.42)
			bs.meat.AddSphere([3]float64{endX, panY + 0.072, 0}, panR*0.42, 0.028, panR*0.32, 6, 10)
		} else {
			// Counterweight brass cylinder on the right pan.
			bs.brass.AddCylinder(endX, panY-0.004, 0, 0.032, 0.030, 0.052, 12, true, true)
			bs.brass.AddSphere([3]float64{endX, panY + 0.056, 0}, 0.012, 0.010, 0.012, 5, 8)
		}
	}

	// Graduated brass weight set arrayed along the front marble base ledge.
	for i := range 4 {
		wx := -0.11 + float64(i)*0.072
		wr := 0.022 - float64(i)*0.0032
		wh := 0.042 - float64(i)*0.006
		bs.brass.AddCylinder(wx, topBaseY, hd-0.075, wr, wr*0.92, wh, 10, true, true)
		bs.brass.AddSphere([3]float64{wx, topBaseY + wh + wr*0.35, hd - 0.075}, wr*0.42, wr*0.36, wr*0.42, 5, 8)
	}
}

// -----------------------------------------------------------------------------
// 5. sausage-rail: Standing forged-iron & stainless charcuterie hanging portal
//    with dual hanging bars, S-hooks, cured sausages, dry-aged hams & lamps.
// -----------------------------------------------------------------------------

func btchBuildSausageRail(bs *btchBuilderSet, w, d, h float64, rng *btchRNG) {
	hw, hd := w*0.5, d*0.5
	postX := hw - 0.14
	bar1Y := h - 0.24
	bar2Y := h - 0.56

	// Tiled floor curb plinth with steel drip tray underneath the hanging meats.
	bs.tile.AddBox(-hw, 0, -hd, hw, 0.08, hd)
	bs.steel.AddBox(-hw+0.16, 0.08, -hd+0.12, hw-0.16, 0.12, hd-0.12)

	// Two forged-iron A-frame portal uprights with bolted floor plates.
	for _, sx := range []float64{-1, 1} {
		px := sx * postX
		bs.forged.AddBox(px-0.09, 0.08, -hd+0.06, px+0.09, 0.12, hd-0.06)
		// Front & rear angled legs meeting at top capital.
		bs.forged.AddCylinderBetween([3]float64{px, 0.11, -hd + 0.12}, [3]float64{px, h - 0.12, -0.06}, 0.026, 0.022, 10, true, true)
		bs.forged.AddCylinderBetween([3]float64{px, 0.11, hd - 0.12}, [3]float64{px, h - 0.12, 0.06}, 0.026, 0.022, 10, true, true)
		// Cross-ties and decorative brass collars.
		bs.forged.AddCylinderBetween([3]float64{px, h * 0.45, -hd + 0.20}, [3]float64{px, h * 0.45, hd - 0.20}, 0.016, 0.016, 8, true, true)
		bs.brass.AddSphere([3]float64{px, h - 0.08, 0}, 0.044, 0.044, 0.044, 6, 10)
	}

	// Overhead forged beam & brushed stainless hanging rails.
	bs.forged.AddBox(-postX-0.06, h-0.16, -0.08, postX+0.06, h-0.08, 0.08)
	bs.steel.AddCylinderBetween([3]float64{-postX, bar1Y, 0.07}, [3]float64{postX, bar1Y, 0.07}, 0.020, 0.020, 12, true, true)
	bs.steel.AddCylinderBetween([3]float64{-postX, bar2Y, -0.08}, [3]float64{postX, bar2Y, -0.08}, 0.018, 0.018, 12, true, true)

	// Upper front rail: cured salami chubs & linked chorizo strings.
	frontItems := 7
	for i := range frontItems {
		t := float64(i) / float64(frontItems-1)
		hx := -postX*0.78 + t*(postX*1.56)
		links := 2 + i%3
		length := rng.RangeF(0.36, 0.56)
		rad := rng.RangeF(0.032, 0.052)
		btchAddSausageLink(bs, [3]float64{hx, bar1Y, 0.07}, length, rad, links, rng.RangeF(-0.08, 0.08))
	}

	// Lower rear rail: heavier dry-aged hams / prosciutto legs.
	hamCount := 4
	for i := range hamCount {
		t := float64(i) / float64(hamCount-1)
		hx := -postX*0.66 + t*(postX*1.32)
		bs.forged.AddTorus([3]float64{hx, bar2Y - 0.018, -0.08}, 0.018, 0.004, 10, 5, math.Pi*0.5, 0, 0)
		bs.paper.AddCylinder(hx, bar2Y-0.14, -0.08, 0.004, 0.004, 0.12, 6, true, true)
		// Tapered dry-aged ham silhouette.
		bs.meat.AddCylinder(hx, bar2Y-0.36, -0.08, 0.068, 0.028, 0.22, 12, true, true)
		bs.meat.AddSphere([3]float64{hx, bar2Y - 0.44, -0.08}, 0.095, 0.125, 0.078, 8, 12)
	}

	// Twin overhead warm pendant lamps flanking the top crossbar.
	btchAddPendantLamp(bs, [3]float64{-postX * 0.46, h - 0.15, 0.20}, 0.16, 0.11)
	btchAddPendantLamp(bs, [3]float64{postX * 0.46, h - 0.15, 0.20}, 0.16, 0.11)
}

// -----------------------------------------------------------------------------
// 6. cold-locker: Vintage insulated refrigerated meat cold-locker cabinet with
//    heavy paneled double doors, cam-latch brass handles, glass viewing port,
//    dial thermometer, condenser unit, and caged bulkhead lamp.
// -----------------------------------------------------------------------------

func btchBuildColdLocker(bs *btchBuilderSet, w, d, h float64, rng *btchRNG) {
	hw, hd := w*0.5, d*0.5
	bodyH := h * 0.84
	plinthH := 0.10

	// Recessed floor plinth & main insulated stainless/tile cabinet shell.
	bs.forged.AddBox(-hw+0.03, 0, -hd+0.03, hw-0.03, plinthH, hd-0.03)
	bs.steel.AddBox(-hw, plinthH, -hd, hw, bodyH, hd-0.06)
	// Side subway-tile cladding panels.
	bs.tile.AddBox(-hw-0.012, plinthH+0.08, -hd+0.08, -hw+0.006, bodyH-0.08, hd-0.12)
	bs.tile.AddBox(hw-0.006, plinthH+0.08, -hd+0.08, hw+0.012, bodyH-0.08, hd-0.12)
	// Heavy cornice cap.
	bs.brass.AddBox(-hw-0.02, bodyH-0.03, -hd-0.02, hw+0.02, bodyH+0.025, hd+0.02)

	// Double heavy insulated front doors (+Z).
	doorGap := 0.016
	doorW := (w - 0.08 - doorGap) * 0.5
	for _, side := range []float64{-1, 1} {
		var x0, x1 float64
		if side < 0 {
			x0 = -hw + 0.04
			x1 = x0 + doorW
		} else {
			x1 = hw - 0.04
			x0 = x1 - doorW
		}
		dcx := 0.5 * (x0 + x1)
		// Door slab (lower solid section + stiles around upper viewing window).
		winY0 := bodyH * 0.56
		winY1 := bodyH - 0.16
		bs.steel.AddBox(x0, plinthH+0.03, hd-0.06, x1, winY0, hd)
		bs.steel.AddBox(x0, winY1, hd-0.06, x1, bodyH-0.04, hd)
		bs.steel.AddBox(x0, winY0, hd-0.06, x0+0.11, winY1, hd)
		bs.steel.AddBox(x1-0.11, winY0, hd-0.06, x1, winY1, hd)

		// Recessed lower door panel molding.
		bs.tile.AddBox(x0+0.07, plinthH+0.14, hd-0.005, x1-0.07, winY0-0.10, hd+0.008)

		// Upper translucent AlphaBlend viewing glass pane.
		bs.glass.AddBox(x0+0.11, winY0, hd-0.035, x1-0.11, winY1, hd-0.015)
		// Visible hanging cured sausage behind glass.
		btchAddSausageLink(bs, [3]float64{dcx, winY1 - 0.02, hd - 0.24}, 0.34, 0.044, 2, rng.RangeF(-0.05, 0.05))

		// Heavy forged strap hinges on outer edges.
		hingeX := x0 + 0.02
		if side > 0 {
			hingeX = x1 - 0.02
		}
		for _, hy := range []float64{plinthH + 0.26, bodyH * 0.52, bodyH - 0.22} {
			bs.forged.AddBox(hingeX-0.055, hy-0.026, hd-0.01, hingeX+0.055, hy+0.026, hd+0.024)
			bs.brass.AddCylinder(hingeX, hy-0.035, hd+0.024, 0.012, 0.012, 0.07, 8, true, true)
		}

		// Heavy brass cam-latch lever handle near center seam.
		handleX := x1 - 0.065
		if side > 0 {
			handleX = x0 + 0.065
		}
		hy := bodyH * 0.46
		bs.brass.AddBox(handleX-0.024, hy-0.09, hd, handleX+0.024, hy+0.09, hd+0.026)
		bs.brass.AddCylinderBetween([3]float64{handleX, hy + 0.05, hd + 0.024}, [3]float64{handleX, hy + 0.05, hd + 0.078}, 0.011, 0.011, 8, true, true)
		bs.brass.AddCylinderBetween([3]float64{handleX, hy - 0.05, hd + 0.024}, [3]float64{handleX, hy - 0.05, hd + 0.078}, 0.011, 0.011, 8, true, true)
		bs.brass.AddCylinderBetween([3]float64{handleX, hy - 0.075, hd + 0.078}, [3]float64{handleX, hy + 0.075, hd + 0.078}, 0.013, 0.013, 10, true, true)
	}

	// Circular brass dial thermometer above center seam.
	bs.brass.AddCylinderBetween([3]float64{0, bodyH - 0.08, hd - 0.01}, [3]float64{0, bodyH - 0.08, hd + 0.032}, 0.068, 0.068, 16, true, true)
	bs.tile.AddCylinderBetween([3]float64{0, bodyH - 0.08, hd + 0.030}, [3]float64{0, bodyH - 0.08, hd + 0.036}, 0.056, 0.056, 16, true, true)
	bs.forged.AddRotatedBox([3]float64{0.012, bodyH - 0.072, hd + 0.040}, [3]float64{0.042, 0.006, 0.004}, 0, 0, 0.55)

	// Top-mounted finned refrigeration condenser housing & warm bulkhead lamp.
	condH := h - bodyH - 0.025
	bs.forged.AddBox(-hw*0.62, bodyH+0.025, -hd*0.58, hw*0.62, h, hd*0.42)
	for i := range 6 {
		fx := -hw*0.52 + float64(i)*(hw*1.04/5.0)
		bs.steel.AddBox(fx-0.012, bodyH+0.05, hd*0.42, fx+0.012, h-0.04, hd*0.46)
	}
	// Caged warm emissive bulkhead lamp on front face of condenser cornice.
	bs.brass.AddCylinderBetween([3]float64{0, bodyH + condH*0.5, hd * 0.44}, [3]float64{0, bodyH + condH*0.5, hd * 0.52}, 0.055, 0.050, 12, true, true)
	bs.glow.AddSphere([3]float64{0, bodyH + condH*0.5, hd * 0.54}, 0.042, 0.042, 0.036, 6, 10)
}

// -----------------------------------------------------------------------------
// 7. tile-sink: Butcher's glazed subway-tile backsplash wash-up sink with deep
//    basin, gooseneck brass faucet, maple drainboard, plumbing & wall lamp.
// -----------------------------------------------------------------------------

func btchBuildTileSink(bs *btchBuilderSet, w, d, h float64, rng *btchRNG) {
	hw, hd := w*0.5, d*0.5
	basinTopY := h * 0.58
	basinBotY := basinTopY - 0.28

	// Four brushed stainless tubular legs & lower slatted storage shelf.
	legX := hw - 0.08
	legZ := hd - 0.08
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.steel.AddCylinder(sx*legX, 0.02, sz*legZ, 0.022, 0.022, basinBotY-0.02, 10, true, true)
			bs.brass.AddCylinder(sx*legX, 0, sz*legZ, 0.032, 0.026, 0.028, 10, true, true)
		}
	}
	bs.steel.AddBox(-legX, 0.22, -legZ, legX, 0.25, legZ)

	// Deep rectangular glazed ceramic/tile basin (4 walls + recessed floor).
	wallT := 0.055
	bs.tile.AddBox(-hw, basinBotY, -hd, hw, basinBotY+0.05, hd)
	bs.tile.AddBox(-hw, basinBotY, hd-wallT, hw, basinTopY, hd)
	bs.tile.AddBox(-hw, basinBotY, -hd, hw, basinTopY, -hd+wallT)
	bs.tile.AddBox(-hw, basinBotY, -hd, -hw+wallT, basinTopY, hd)
	bs.tile.AddBox(hw-wallT, basinBotY, -hd, hw, basinTopY, hd)
	// Stainless drain grate & under-sink P-trap plumbing pipe.
	bs.steel.AddCylinder(-0.14, basinBotY+0.05, 0.02, 0.046, 0.046, 0.008, 12, true, true)
	bs.brass.AddCylinder(-0.14, 0.25, 0.02, 0.024, 0.024, basinBotY-0.25, 10, true, true)
	bs.brass.AddTorus([3]float64{-0.14, 0.34, -0.04}, 0.052, 0.020, 12, 6, 0, math.Pi*0.5, 0)

	// Right-side slatted maple drainboard resting over the basin rim.
	bs.maple.AddBox(0.10, basinTopY, -hd+0.05, hw-0.03, basinTopY+0.028, hd-0.05)
	// Butcher scrub brush & paper towel roll on drainboard.
	bs.maple.AddBox(0.24, basinTopY+0.028, -0.06, 0.38, basinTopY+0.062, 0.04)
	bs.paper.AddCylinder(0.46, basinTopY+0.028, -0.08, 0.055, 0.055, 0.22, 12, true, true)

	// High glazed subway-tile backsplash wall with brass cap molding.
	btchAddTileWall(bs, -hw, basinTopY, -hd, w, h-basinTopY-0.04, 0.075, 5, 8)
	bs.brass.AddBox(-hw-0.015, h-0.045, -hd-0.01, hw+0.015, h, -hd+0.095)

	// Wall-mounted gooseneck brass faucet with dual cross-handles.
	faucetX := -0.14 + rng.RangeF(-0.02, 0.02)
	faucetY := basinTopY + 0.18
	bs.brass.AddBox(faucetX-0.11, faucetY-0.032, -hd+0.075, faucetX+0.11, faucetY+0.032, -hd+0.115)
	bs.brass.AddCylinderBetween([3]float64{faucetX, faucetY, -hd + 0.11}, [3]float64{faucetX, faucetY + 0.14, -hd + 0.18}, 0.014, 0.013, 10, true, true)
	bs.brass.AddCylinderBetween([3]float64{faucetX, faucetY + 0.14, -hd + 0.18}, [3]float64{faucetX, faucetY + 0.06, -hd + 0.30}, 0.013, 0.011, 10, true, true)
	for _, hx := range []float64{faucetX - 0.085, faucetX + 0.085} {
		bs.brass.AddCylinderBetween([3]float64{hx, faucetY, -hd + 0.11}, [3]float64{hx, faucetY, -hd + 0.165}, 0.010, 0.010, 8, true, true)
		bs.brass.AddBox(hx-0.032, faucetY-0.008, -hd+0.155, hx+0.032, faucetY+0.008, -hd+0.175)
		bs.brass.AddBox(hx-0.008, faucetY-0.032, -hd+0.155, hx+0.008, faucetY+0.032, -hd+0.175)
	}

	// Overhead wall-mounted brass sconce lamp.
	bs.brass.AddCylinderBetween([3]float64{0, h - 0.09, -hd + 0.08}, [3]float64{0, h - 0.09, -hd + 0.28}, 0.010, 0.010, 8, true, true)
	btchAddPendantLamp(bs, [3]float64{0, h - 0.08, -hd + 0.28}, 0.10, 0.09)
}

// -----------------------------------------------------------------------------
// 8. butcher-shop: Complete composed old-world butcher & delicatessen interior
//    diorama combining tiled floor & walls, deli counter, chopping block,
//    sausage rail, cleaver rack, brass scale, cold locker, sink & pendant lamps.
// -----------------------------------------------------------------------------

func btchBuildButcherShop(bs *btchBuilderSet, w, d, h float64, rng *btchRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.12

	// Checkered marble & glazed tile shop floor plinth.
	bs.marble.AddBox(-hw, 0, -hd, hw, floorH, hd)
	tileCols, tileRows := 8, 6
	tw := w / float64(tileCols)
	td := d / float64(tileRows)
	for r := range tileRows {
		for c := range tileCols {
			if (r+c)%2 == 0 {
				x0 := -hw + float64(c)*tw + 0.01
				z0 := -hd + float64(r)*td + 0.01
				bs.tile.AddBox(x0, floorH, z0, x0+tw-0.02, floorH+0.008, z0+td-0.02)
			}
		}
	}

	// Rear (-Z) and Left (-X) glazed subway-tile shop walls with marble dado rail.
	wallT := 0.18
	btchAddTileWall(bs, -hw, floorH, -hd, w, h-floorH, wallT, 10, 16)
	bs.marble.AddBox(-hw, floorH+1.25, -hd+wallT, hw, floorH+1.34, -hd+wallT+0.04)
	bs.brass.AddBox(-hw, h-0.12, -hd+wallT, hw, h, -hd+wallT+0.05)

	// Left wall (-X) tiled backing.
	bs.tile.AddBox(-hw, floorH, -hd+wallT, -hw+wallT, h, hd)
	bs.marble.AddBox(-hw+wallT, floorH+1.25, -hd+wallT, -hw+wallT+0.04, floorH+1.34, hd)
	bs.brass.AddBox(-hw+wallT, h-0.12, -hd+wallT, -hw+wallT+0.05, h, hd)

	// Overhead timber/iron ceiling beams carrying pendant shop lamps.
	bs.maple.AddBox(-hw+wallT, h-0.18, -0.35, hw-0.10, h, -0.15)
	bs.maple.AddBox(-hw+wallT, h-0.18, 0.95, hw-0.10, h, 1.15)
	for _, lx := range []float64{-1.65, 0.0, 1.65} {
		btchAddPendantLamp(bs, [3]float64{lx, h - 0.16, 1.05}, 0.56, 0.17)
	}

	// 1. Refrigerated glass-front deli counter across the front serving bay.
	var counter btchBuilderSet
	btchBuildDeliCounter(&counter, 2.40, 1.08, 1.32, rng)
	btchAppendSet(bs, &counter, [3]float64{0.25, floorH, 1.25}, 0, 0, 0, 1.0)

	// 2. Old-world brass hanging-pan scale atop a marble pedestal beside the counter.
	bs.marble.AddBox(1.56, floorH, 0.85, 2.34, floorH+0.86, 1.65)
	bs.brass.AddBox(1.54, floorH+0.84, 0.83, 2.36, floorH+0.88, 1.67)
	var scale btchBuilderSet
	btchBuildBrassScale(&scale, 0.58, 0.44, 0.68, rng)
	btchAppendSet(bs, &scale, [3]float64{1.95, floorH + 0.88, 1.25}, 0, -0.22, 0, 0.95)

	// 3. Heavy end-grain maple chopping block in the center prep zone behind counter.
	var block btchBuilderSet
	btchBuildChoppingBlock(&block, 1.05, 0.85, 0.92, rng)
	btchAppendSet(bs, &block, [3]float64{0.65, floorH, -0.35}, 0, 0.14, 0, 1.0)

	// 4. Overhead/standing sausage & charcuterie hanging rail behind the chopping block.
	var rail btchBuilderSet
	btchBuildSausageRail(&rail, 2.20, 0.72, 2.35, rng)
	btchAppendSet(bs, &rail, [3]float64{0.15, floorH, -1.75}, 0, 0, 0, 0.96)

	// 5. Walk-in refrigerated meat cold-locker anchored in the rear-left corner.
	var locker btchBuilderSet
	btchBuildColdLocker(&locker, 1.65, 1.15, 2.28, rng)
	btchAppendSet(bs, &locker, [3]float64{-2.05, floorH, -1.70}, 0, 0, 0, 0.98)

	// 6. Forged cleaver & tool rack along the left glazed-tile wall.
	var rack btchBuilderSet
	btchBuildCleaverRack(&rack, 1.35, 0.42, 1.55, rng)
	btchAppendSet(bs, &rack, [3]float64{-hw + wallT + 0.24, floorH, 0.25}, 0, math.Pi*0.5, 0, 1.0)

	// 7. Butcher's glazed-tile wash-up sink against the rear-right wall.
	var sink btchBuilderSet
	btchBuildTileSink(&sink, 1.35, 0.76, 1.52, rng)
	btchAppendSet(bs, &sink, [3]float64{2.18, floorH, -1.88}, 0, 0, 0, 0.98)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with butcher shop lighting
// -----------------------------------------------------------------------------

// BuildButcherSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// butcher & delicatessen prop GLB asset under style-matched lighting.
func BuildButcherSceneDoc(glbRelPath string, report ButcherReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.8, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.8, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.8, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.45)

	az := 0.48
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.95, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := btchLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := btchResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = btchResolveStyle(DefaultButcherStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(160.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.04)
	fogMaxOp := float32(0.24)

	modelID := "butcher_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    btchRoundF32(camX),
			Y:    btchRoundF32(camY),
			PosZ: btchRoundF32(camZ),
			RotX: btchRoundF32(camPitch),
			RotY: btchRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "shop_key",
			Name: "Shop Key Light",
			X:    btchRoundF32(cx - dist*0.55),
			Y:    btchRoundF32(cy + dist*1.15),
			PosZ: btchRoundF32(cz + dist*0.65),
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
			ID:   "shop_fill",
			Name: "Shop Fill Light",
			X:    btchRoundF32(cx + spanX*0.72),
			Y:    btchRoundF32(max(1.8, spanY*0.92)),
			PosZ: btchRoundF32(cz - spanZ*0.48),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     btchRoundF32(max(14.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Butcher " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Butcher - " + report.Type,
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

// BuildButcherSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated butcher prop asset.
func BuildButcherSceneYAML(glbRelPath string, report ButcherReport) ([]byte, error) {
	doc := BuildButcherSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate butcher scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode butcher scene: %w", err)
	}
	return raw, nil
}

func btchLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(btchClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func btchRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
