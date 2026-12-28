package scenestable

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural medieval horse stable, barn and ranch prop presets for BuildStable.
const (
	StableTypeHorseStall     = "horse-stall"
	StableTypeHayCart        = "hay-cart"
	StableTypeWaterTrough    = "water-trough"
	StableTypeSaddleRack     = "saddle-rack"
	StableTypeHitchingPost   = "hitching-post"
	StableTypeCorralFence    = "corral-fence"
	StableTypeFeedBarn       = "feed-barn"
	StableTypeRanchCourtyard = "ranch-courtyard"
)

// Supported visual styles for procedural stable and ranch assets.
const (
	StableStyleMedievalOak    = "medieval-oak"
	StableStyleFrontierRed    = "frontier-red"
	StableStyleRoyalStone     = "royal-stone"
	StableStyleWeatheredRanch = "weathered-ranch"
)

// Defaults for procedural stable generation.
const (
	DefaultStableType  = StableTypeHorseStall
	DefaultStableStyle = StableStyleMedievalOak
	DefaultStableSeed  = int64(1)
)

// StableTypes returns all 8 supported stable presets in canonical order.
func StableTypes() []string {
	return []string{
		StableTypeHorseStall,
		StableTypeHayCart,
		StableTypeWaterTrough,
		StableTypeSaddleRack,
		StableTypeHitchingPost,
		StableTypeCorralFence,
		StableTypeFeedBarn,
		StableTypeRanchCourtyard,
	}
}

// StableStyles returns all 4 supported stable visual styles in canonical order.
func StableStyles() []string {
	return []string{
		StableStyleMedievalOak,
		StableStyleFrontierRed,
		StableStyleRoyalStone,
		StableStyleWeatheredRanch,
	}
}

// StableOptions configures procedural medieval horse stable, barn and ranch prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, UVs, outward unit
// normals, tangents, and distinct PBR materials.
type StableOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// StableReport summarizes a generated procedural stable asset.
type StableReport struct {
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
	HasEmissive bool           `json:"hasEmissive"`
}

type stblDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func stblDefaultDims(preset string) (stblDefaults, bool) {
	switch preset {
	case StableTypeHorseStall:
		return stblDefaults{Width: 3.40, Depth: 3.20, Height: 2.85}, true
	case StableTypeHayCart:
		return stblDefaults{Width: 1.85, Depth: 3.60, Height: 1.95}, true
	case StableTypeWaterTrough:
		return stblDefaults{Width: 2.10, Depth: 1.15, Height: 1.45}, true
	case StableTypeSaddleRack:
		return stblDefaults{Width: 1.45, Depth: 1.05, Height: 1.38}, true
	case StableTypeHitchingPost:
		return stblDefaults{Width: 2.80, Depth: 0.72, Height: 1.24}, true
	case StableTypeCorralFence:
		return stblDefaults{Width: 4.40, Depth: 0.95, Height: 1.48}, true
	case StableTypeFeedBarn:
		return stblDefaults{Width: 7.40, Depth: 8.60, Height: 6.40}, true
	case StableTypeRanchCourtyard:
		return stblDefaults{Width: 12.20, Depth: 10.60, Height: 3.30}, true
	default:
		return stblDefaults{}, false
	}
}

type stblStylePalette struct {
	agedOak       math3d.Vec4
	barnTimber    math3d.Vec4
	wroughtIron   math3d.Vec4
	goldenHay     math3d.Vec4
	saddleLeather math3d.Vec4
	troughWater   math3d.Vec4
	roofShingle   math3d.Vec4
	cobbleStone   math3d.Vec4
	lanternBase   math3d.Vec4
	lanternEmit   math3d.Vec3
	skyZenith     string
	skyHorizon    string
	skyGround     string
	ambientHex    string
	fogHex        string
	keyHex        string
	rimHex        string
	pointHex      string
	ambInt        float32
	iblInt        float32
	keyInt        float32
	rimInt        float32
	pointInt      float32
	fogDensity    float32
	exposure      float32
}

func stblResolveStyle(style string) (string, stblStylePalette, error) {
	s := strings.ToLower(strings.TrimSpace(style))
	if s == "" {
		s = DefaultStableStyle
	}
	switch s {
	case StableStyleMedievalOak:
		return s, stblStylePalette{
			agedOak:       math3d.Vec4{X: 0.34, Y: 0.22, Z: 0.13, W: 1.0},
			barnTimber:    math3d.Vec4{X: 0.48, Y: 0.33, Z: 0.20, W: 1.0},
			wroughtIron:   math3d.Vec4{X: 0.14, Y: 0.14, Z: 0.15, W: 1.0},
			goldenHay:     math3d.Vec4{X: 0.80, Y: 0.64, Z: 0.28, W: 1.0},
			saddleLeather: math3d.Vec4{X: 0.38, Y: 0.18, Z: 0.10, W: 1.0},
			troughWater:   math3d.Vec4{X: 0.20, Y: 0.42, Z: 0.46, W: 0.68},
			roofShingle:   math3d.Vec4{X: 0.28, Y: 0.20, Z: 0.16, W: 1.0},
			cobbleStone:   math3d.Vec4{X: 0.46, Y: 0.44, Z: 0.40, W: 1.0},
			lanternBase:   math3d.Vec4{X: 1.00, Y: 0.88, Z: 0.58, W: 1.0},
			lanternEmit:   math3d.Vec3{X: 3.10, Y: 2.05, Z: 0.78},
			skyZenith:     "#355b8c",
			skyHorizon:    "#d9b88e",
			skyGround:     "#4b3b2a",
			ambientHex:    "#9c8c76",
			fogHex:        "#8c7a66",
			keyHex:        "#ffe5ba",
			rimHex:        "#9cb8d9",
			pointHex:      "#ffb654",
			ambInt:        0.44,
			iblInt:        0.48,
			keyInt:        2.25,
			rimInt:        0.65,
			pointInt:      2.40,
			fogDensity:    0.008,
			exposure:      1.02,
		}, nil
	case StableStyleFrontierRed:
		return s, stblStylePalette{
			agedOak:       math3d.Vec4{X: 0.38, Y: 0.25, Z: 0.15, W: 1.0},
			barnTimber:    math3d.Vec4{X: 0.56, Y: 0.14, Z: 0.11, W: 1.0},
			wroughtIron:   math3d.Vec4{X: 0.16, Y: 0.15, Z: 0.15, W: 1.0},
			goldenHay:     math3d.Vec4{X: 0.86, Y: 0.69, Z: 0.30, W: 1.0},
			saddleLeather: math3d.Vec4{X: 0.46, Y: 0.22, Z: 0.11, W: 1.0},
			troughWater:   math3d.Vec4{X: 0.22, Y: 0.46, Z: 0.50, W: 0.66},
			roofShingle:   math3d.Vec4{X: 0.34, Y: 0.24, Z: 0.18, W: 1.0},
			cobbleStone:   math3d.Vec4{X: 0.54, Y: 0.45, Z: 0.36, W: 1.0},
			lanternBase:   math3d.Vec4{X: 1.00, Y: 0.86, Z: 0.52, W: 1.0},
			lanternEmit:   math3d.Vec3{X: 3.40, Y: 2.10, Z: 0.72},
			skyZenith:     "#2b5280",
			skyHorizon:    "#e5a068",
			skyGround:     "#5c3e26",
			ambientHex:    "#aa8668",
			fogHex:        "#a87854",
			keyHex:        "#ffd59e",
			rimHex:        "#ff9f66",
			pointHex:      "#ffa944",
			ambInt:        0.42,
			iblInt:        0.46,
			keyInt:        2.45,
			rimInt:        0.78,
			pointInt:      2.55,
			fogDensity:    0.009,
			exposure:      1.04,
		}, nil
	case StableStyleRoyalStone:
		return s, stblStylePalette{
			agedOak:       math3d.Vec4{X: 0.24, Y: 0.17, Z: 0.12, W: 1.0},
			barnTimber:    math3d.Vec4{X: 0.24, Y: 0.30, Z: 0.38, W: 1.0},
			wroughtIron:   math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.22, W: 1.0},
			goldenHay:     math3d.Vec4{X: 0.82, Y: 0.70, Z: 0.38, W: 1.0},
			saddleLeather: math3d.Vec4{X: 0.30, Y: 0.12, Z: 0.10, W: 1.0},
			troughWater:   math3d.Vec4{X: 0.18, Y: 0.44, Z: 0.56, W: 0.65},
			roofShingle:   math3d.Vec4{X: 0.24, Y: 0.28, Z: 0.34, W: 1.0},
			cobbleStone:   math3d.Vec4{X: 0.62, Y: 0.60, Z: 0.56, W: 1.0},
			lanternBase:   math3d.Vec4{X: 1.00, Y: 0.94, Z: 0.74, W: 1.0},
			lanternEmit:   math3d.Vec3{X: 3.30, Y: 2.65, Z: 1.35},
			skyZenith:     "#284d82",
			skyHorizon:    "#c4d2e0",
			skyGround:     "#46484c",
			ambientHex:    "#98a4b4",
			fogHex:        "#8a98a8",
			keyHex:        "#fff0d6",
			rimHex:        "#a8c8f0",
			pointHex:      "#ffd88a",
			ambInt:        0.48,
			iblInt:        0.54,
			keyInt:        2.35,
			rimInt:        0.74,
			pointInt:      2.30,
			fogDensity:    0.007,
			exposure:      1.03,
		}, nil
	case StableStyleWeatheredRanch:
		return s, stblStylePalette{
			agedOak:       math3d.Vec4{X: 0.36, Y: 0.33, Z: 0.29, W: 1.0},
			barnTimber:    math3d.Vec4{X: 0.44, Y: 0.40, Z: 0.34, W: 1.0},
			wroughtIron:   math3d.Vec4{X: 0.22, Y: 0.17, Z: 0.14, W: 1.0},
			goldenHay:     math3d.Vec4{X: 0.68, Y: 0.58, Z: 0.36, W: 1.0},
			saddleLeather: math3d.Vec4{X: 0.42, Y: 0.28, Z: 0.18, W: 1.0},
			troughWater:   math3d.Vec4{X: 0.24, Y: 0.38, Z: 0.38, W: 0.70},
			roofShingle:   math3d.Vec4{X: 0.30, Y: 0.29, Z: 0.25, W: 1.0},
			cobbleStone:   math3d.Vec4{X: 0.44, Y: 0.42, Z: 0.38, W: 1.0},
			lanternBase:   math3d.Vec4{X: 0.98, Y: 0.84, Z: 0.56, W: 1.0},
			lanternEmit:   math3d.Vec3{X: 2.65, Y: 1.80, Z: 0.70},
			skyZenith:     "#3b4a58",
			skyHorizon:    "#9c9484",
			skyGround:     "#3a352c",
			ambientHex:    "#868278",
			fogHex:        "#78746a",
			keyHex:        "#e8d8be",
			rimHex:        "#9ca8b0",
			pointHex:      "#f5ae52",
			ambInt:        0.38,
			iblInt:        0.42,
			keyInt:        1.85,
			rimInt:        0.60,
			pointInt:      2.50,
			fogDensity:    0.012,
			exposure:      1.00,
		}, nil
	default:
		return "", stblStylePalette{}, fmt.Errorf("scene: unsupported stable style %q (want one of: %s)", style, strings.Join(StableStyles(), ", "))
	}
}

type stblResolvedOpts struct {
	preset  string
	style   string
	palette stblStylePalette
	width   float64
	depth   float64
	height  float64
	defDims stblDefaults
	seed    int64
}

func stblResolveOptions(opts StableOptions) (stblResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultStableType
	}
	defs, ok := stblDefaultDims(preset)
	if !ok {
		return stblResolvedOpts{}, fmt.Errorf("scene: unsupported stable type %q (want one of: %s)", opts.Type, strings.Join(StableTypes(), ", "))
	}

	style, pal, err := stblResolveStyle(opts.Style)
	if err != nil {
		return stblResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	}
	if !stblIsPosFinite(w) {
		return stblResolvedOpts{}, fmt.Errorf("scene: stable width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	}
	if !stblIsPosFinite(d) {
		return stblResolvedOpts{}, fmt.Errorf("scene: stable depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defs.Height
	}
	if !stblIsPosFinite(h) {
		return stblResolvedOpts{}, fmt.Errorf("scene: stable height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultStableSeed
	}

	return stblResolvedOpts{
		preset:  preset,
		style:   style,
		palette: pal,
		width:   w,
		depth:   d,
		height:  h,
		defDims: defs,
		seed:    seed,
	}, nil
}

func stblIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// stblRNG is a deterministic xorshift64* PRNG for stable prop variations.
type stblRNG struct {
	state uint64
}

func stblNewRNG(seed int64) *stblRNG {
	s := uint64(seed) ^ 0x535441424c453336
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &stblRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *stblRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *stblRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *stblRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

// stblMeshBuilder accumulates geometry for one PBR material slot.
type stblMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type stblBuilderSet struct {
	agedOak       stblMeshBuilder
	barnTimber    stblMeshBuilder
	wroughtIron   stblMeshBuilder
	goldenHay     stblMeshBuilder
	saddleLeather stblMeshBuilder
	troughWater   stblMeshBuilder
	roofShingle   stblMeshBuilder
	cobbleStone   stblMeshBuilder
	lanternGlow   stblMeshBuilder
}

func stblAllBuilders(bs *stblBuilderSet) []*stblMeshBuilder {
	return []*stblMeshBuilder{
		&bs.agedOak,
		&bs.barnTimber,
		&bs.wroughtIron,
		&bs.goldenHay,
		&bs.saddleLeather,
		&bs.troughWater,
		&bs.roofShingle,
		&bs.cobbleStone,
		&bs.lanternGlow,
	}
}

func stblVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func stblVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func stblVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func stblVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func stblVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func stblVecNorm(a [3]float64) [3]float64 {
	l := stblVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func stblRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func stblRotY(p [3]float64, yaw float64) [3]float64 {
	if yaw == 0 {
		return p
	}
	c, s := math.Cos(yaw), math.Sin(yaw)
	return [3]float64{p[0]*c + p[2]*s, p[1], -p[0]*s + p[2]*c}
}

func stblClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func stblToVec3(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func stblPerpBasis(dir [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := stblVecNorm(stblVecCross(up, dir))
	v := stblVecNorm(stblVecCross(dir, u))
	return u, v
}

func (b *stblMeshBuilder) AddTri(a, c, d [3]float64, uvA, uvC, uvD [2]float64) {
	cr := stblVecCross(stblVecSub(c, a), stblVecSub(d, a))
	if stblVecLen(cr) < 1e-12 {
		return
	}
	nv := stblToVec3(stblVecNorm(cr))
	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos, stblToVec3(a), stblToVec3(c), stblToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: float32(uvA[0]), Y: float32(uvA[1])},
		math3d.Vec2{X: float32(uvC[0]), Y: float32(uvC[1])},
		math3d.Vec2{X: float32(uvD[0]), Y: float32(uvD[1])},
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *stblMeshBuilder) AddQuad(a, c, d, e [3]float64, uvA, uvC, uvD, uvE [2]float64) {
	cr := stblVecCross(stblVecSub(c, a), stblVecSub(d, a))
	if stblVecLen(cr) < 1e-12 {
		cr = stblVecCross(stblVecSub(d, a), stblVecSub(e, a))
		if stblVecLen(cr) < 1e-12 {
			return
		}
	}
	nv := stblToVec3(stblVecNorm(cr))
	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos, stblToVec3(a), stblToVec3(c), stblToVec3(d), stblToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: float32(uvA[0]), Y: float32(uvA[1])},
		math3d.Vec2{X: float32(uvC[0]), Y: float32(uvC[1])},
		math3d.Vec2{X: float32(uvD[0]), Y: float32(uvD[1])},
		math3d.Vec2{X: float32(uvE[0]), Y: float32(uvE[1])},
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *stblMeshBuilder) AddBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}
	xf := func(lx, ly, lz float64) [3]float64 {
		p := stblRotEuler([3]float64{lx, ly, lz}, rx, ry, rz)
		return [3]float64{cx + p[0], cy + p[1], cz + p[2]}
	}
	// +X
	b.AddQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz),
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// -X
	b.AddQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz),
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// +Y
	b.AddQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// -Y
	b.AddQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// +Z
	b.AddQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// -Z
	b.AddQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
}

func (b *stblMeshBuilder) AddBeam(a, c [3]float64, thick, width float64) {
	dv := stblVecSub(c, a)
	l := stblVecLen(dv)
	if l < 1e-6 {
		return
	}
	dir := stblVecScale(dv, 1.0/l)
	u, v := stblPerpBasis(dir)
	hu := stblVecScale(u, thick*0.5)
	hv := stblVecScale(v, width*0.5)

	p0 := stblVecAdd(stblVecSub(a, hu), stblVecScale(hv, -1))
	p1 := stblVecAdd(stblVecAdd(a, hu), stblVecScale(hv, -1))
	p2 := stblVecAdd(stblVecAdd(a, hu), hv)
	p3 := stblVecAdd(stblVecSub(a, hu), hv)

	q0 := stblVecAdd(stblVecSub(c, hu), stblVecScale(hv, -1))
	q1 := stblVecAdd(stblVecAdd(c, hu), stblVecScale(hv, -1))
	q2 := stblVecAdd(stblVecAdd(c, hu), hv)
	q3 := stblVecAdd(stblVecSub(c, hu), hv)

	b.AddQuad(p0, p1, q1, q0, [2]float64{0, 0}, [2]float64{thick, 0}, [2]float64{thick, l}, [2]float64{0, l})
	b.AddQuad(p1, p2, q2, q1, [2]float64{0, 0}, [2]float64{width, 0}, [2]float64{width, l}, [2]float64{0, l})
	b.AddQuad(p2, p3, q3, q2, [2]float64{0, 0}, [2]float64{thick, 0}, [2]float64{thick, l}, [2]float64{0, l})
	b.AddQuad(p3, p0, q0, q3, [2]float64{0, 0}, [2]float64{width, 0}, [2]float64{width, l}, [2]float64{0, l})
	b.AddQuad(p3, p2, p1, p0, [2]float64{0, 0}, [2]float64{thick, 0}, [2]float64{thick, width}, [2]float64{0, width})
	b.AddQuad(q0, q1, q2, q3, [2]float64{0, 0}, [2]float64{thick, 0}, [2]float64{thick, width}, [2]float64{0, width})
}

func (b *stblMeshBuilder) AddCylinder(a, c [3]float64, rA, rC float64, segs int, capA, capC bool) {
	if segs < 3 {
		segs = 6
	}
	dv := stblVecSub(c, a)
	l := stblVecLen(dv)
	if l < 1e-6 {
		return
	}
	dir := stblVecScale(dv, 1.0/l)
	u, v := stblPerpBasis(dir)

	ringA := make([][3]float64, segs)
	ringC := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := stblVecAdd(stblVecScale(u, ca), stblVecScale(v, sa))
		ringA[i] = stblVecAdd(a, stblVecScale(radial, rA))
		ringC[i] = stblVecAdd(c, stblVecScale(radial, rC))
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		b.AddQuad(ringA[i], ringA[ni], ringC[ni], ringC[i],
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, l}, [2]float64{u0, l})
		if capA && rA > 1e-6 {
			b.AddTri(a, ringA[ni], ringA[i], [2]float64{0.5, 0.5}, [2]float64{u1, 1}, [2]float64{u0, 1})
		}
		if capC && rC > 1e-6 {
			b.AddTri(c, ringC[i], ringC[ni], [2]float64{0.5, 0.5}, [2]float64{u0, 1}, [2]float64{u1, 1})
		}
	}
}

func (b *stblMeshBuilder) AddTorus(center, axis [3]float64, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 6 {
		majSegs = 12
	}
	if minSegs < 4 {
		minSegs = 6
	}
	ax := stblVecNorm(axis)
	u, v := stblPerpBasis(ax)

	grid := make([][][3]float64, majSegs)
	for i := 0; i < majSegs; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(majSegs)
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := stblVecAdd(stblVecScale(u, ct), stblVecScale(v, st))
		ringCenter := stblVecAdd(center, stblVecScale(radDir, majorR))
		grid[i] = make([][3]float64, minSegs)
		for j := 0; j < minSegs; j++ {
			phi := 2.0 * math.Pi * float64(j) / float64(minSegs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			off := stblVecAdd(stblVecScale(radDir, cp*minorR), stblVecScale(ax, sp*minorR))
			grid[i][j] = stblVecAdd(ringCenter, off)
		}
	}
	for i := 0; i < majSegs; i++ {
		ni := (i + 1) % majSegs
		u0 := float64(i) / float64(majSegs)
		u1 := float64(i+1) / float64(majSegs)
		for j := 0; j < minSegs; j++ {
			nj := (j + 1) % minSegs
			v0 := float64(j) / float64(minSegs)
			v1 := float64(j+1) / float64(minSegs)
			b.AddQuad(grid[i][j], grid[ni][j], grid[ni][nj], grid[i][nj],
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
		}
	}
}

func (b *stblMeshBuilder) AddEllipsoid(cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int) {
	if latSegs < 4 {
		latSegs = 6
	}
	if lonSegs < 6 {
		lonSegs = 10
	}
	ring := func(lat, lon int) [3]float64 {
		phi := math.Pi * float64(lat) / float64(latSegs)
		theta := 2.0 * math.Pi * float64(lon) / float64(lonSegs)
		sp, cp := math.Sin(phi), math.Cos(phi)
		return [3]float64{
			cx + rx*sp*math.Cos(theta),
			cy + ry*cp,
			cz + rz*sp*math.Sin(theta),
		}
	}
	for lat := 0; lat < latSegs; lat++ {
		v0 := float64(lat) / float64(latSegs)
		v1 := float64(lat+1) / float64(latSegs)
		for lon := 0; lon < lonSegs; lon++ {
			u0 := float64(lon) / float64(lonSegs)
			u1 := float64(lon+1) / float64(lonSegs)
			p00 := ring(lat, lon)
			p10 := ring(lat+1, lon)
			p11 := ring(lat+1, lon+1)
			p01 := ring(lat, lon+1)
			if lat == 0 {
				b.AddTri(p00, p11, p10, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			} else if lat == latSegs-1 {
				b.AddTri(p00, p01, p10, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u0, v1})
			} else {
				b.AddQuad(p00, p01, p11, p10, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
}

func (b *stblMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		b.Pos[i] = math3d.Vec3{
			X: float32(float64(b.Pos[i].X) * sx),
			Y: float32(float64(b.Pos[i].Y)*sy + dy),
			Z: float32(float64(b.Pos[i].Z) * sz),
		}
		nx := float64(b.Nrm[i].X) * invX
		ny := float64(b.Nrm[i].Y) * invY
		nz := float64(b.Nrm[i].Z) * invZ
		nl := math.Sqrt(nx*nx + ny*ny + nz*nz)
		if nl < 1e-12 {
			b.Nrm[i] = math3d.Vec3{X: 0, Y: 1, Z: 0}
		} else {
			b.Nrm[i] = math3d.Vec3{X: float32(nx / nl), Y: float32(ny / nl), Z: float32(nz / nl)}
		}
	}
}

func stblSetBoundsY(bs *stblBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range stblAllBuilders(bs) {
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

// stblTransform places local points into a yaw-rotated, translated frame.
type stblFrame struct {
	ox, oy, oz float64
	yaw        float64
}

func (f stblFrame) pt(x, y, z float64) [3]float64 {
	r := stblRotY([3]float64{x, y, z}, f.yaw)
	return [3]float64{f.ox + r[0], f.oy + r[1], f.oz + r[2]}
}

func (f stblFrame) Dir(x, y, z float64) [3]float64 {
	return stblRotY([3]float64{x, y, z}, f.yaw)
}

func (f stblFrame) box(b *stblMeshBuilder, lx, ly, lz, sx, sy, sz, rx, ry, rz float64) {
	p := f.pt(lx, ly, lz)
	b.AddBox(p[0], p[1], p[2], sx, sy, sz, rx, ry+f.yaw, rz)
}

func (f stblFrame) beam(b *stblMeshBuilder, a, c [3]float64, thick, width float64) {
	b.AddBeam(f.pt(a[0], a[1], a[2]), f.pt(c[0], c[1], c[2]), thick, width)
}

func (f stblFrame) cyl(b *stblMeshBuilder, a, c [3]float64, rA, rC float64, segs int, capA, capC bool) {
	b.AddCylinder(f.pt(a[0], a[1], a[2]), f.pt(c[0], c[1], c[2]), rA, rC, segs, capA, capC)
}

func (f stblFrame) torus(b *stblMeshBuilder, center, axis [3]float64, majorR, minorR float64, majSegs, minSegs int) {
	b.AddTorus(f.pt(center[0], center[1], center[2]), f.Dir(axis[0], axis[1], axis[2]), majorR, minorR, majSegs, minSegs)
}

func (f stblFrame) ellipsoid(b *stblMeshBuilder, lx, ly, lz, rx, ry, rz float64, latSegs, lonSegs int) {
	p := f.pt(lx, ly, lz)
	// Swap/preserve axes by rotating local points if yaw != 0; approximate via box/ellipsoid for yawed hay mounds.
	if f.yaw == 0 {
		b.AddEllipsoid(p[0], p[1], p[2], rx, ry, rz, latSegs, lonSegs)
		return
	}
	if latSegs < 4 {
		latSegs = 6
	}
	if lonSegs < 6 {
		lonSegs = 10
	}
	ring := func(lat, lon int) [3]float64 {
		phi := math.Pi * float64(lat) / float64(latSegs)
		theta := 2.0 * math.Pi * float64(lon) / float64(lonSegs)
		sp, cp := math.Sin(phi), math.Cos(phi)
		return f.pt(lx+rx*sp*math.Cos(theta), ly+ry*cp, lz+rz*sp*math.Sin(theta))
	}
	for lat := 0; lat < latSegs; lat++ {
		v0 := float64(lat) / float64(latSegs)
		v1 := float64(lat+1) / float64(latSegs)
		for lon := 0; lon < lonSegs; lon++ {
			u0 := float64(lon) / float64(lonSegs)
			u1 := float64(lon+1) / float64(lonSegs)
			p00 := ring(lat, lon)
			p10 := ring(lat+1, lon)
			p11 := ring(lat+1, lon+1)
			p01 := ring(lat, lon+1)
			if lat == 0 {
				b.AddTri(p00, p11, p10, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			} else if lat == latSegs-1 {
				b.AddTri(p00, p01, p10, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u0, v1})
			} else {
				b.AddQuad(p00, p01, p11, p10, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
}

// stblAddHangingLantern places a wrought-iron bracket lantern with warm glowing core.
func stblAddHangingLantern(bs *stblBuilderSet, f stblFrame, x, y, z, outZ float64) {
	// Wall mounting plate and L-arm.
	f.box(&bs.wroughtIron, x, y, z, 0.07, 0.24, 0.03, 0, 0, 0)
	f.beam(&bs.wroughtIron, [3]float64{x, y + 0.07, z}, [3]float64{x, y + 0.07, z + outZ}, 0.025, 0.025)
	f.beam(&bs.wroughtIron, [3]float64{x, y - 0.07, z}, [3]float64{x, y + 0.07, z + outZ*0.68}, 0.02, 0.02)

	lz := z + outZ
	// Chain drop & ring.
	f.cyl(&bs.wroughtIron, [3]float64{x, y + 0.06, lz}, [3]float64{x, y - 0.06, lz}, 0.012, 0.012, 6, true, true)
	// Lantern cap and base.
	f.cyl(&bs.wroughtIron, [3]float64{x, y - 0.06, lz}, [3]float64{x, y - 0.13, lz}, 0.04, 0.11, 8, true, true)
	f.cyl(&bs.wroughtIron, [3]float64{x, y - 0.34, lz}, [3]float64{x, y - 0.38, lz}, 0.095, 0.065, 8, true, true)
	// 4 vertical cage bars.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		bx := x + math.Cos(ang)*0.088
		bz := lz + math.Sin(ang)*0.088
		f.cyl(&bs.wroughtIron, [3]float64{bx, y - 0.13, bz}, [3]float64{bx, y - 0.34, bz}, 0.008, 0.008, 5, false, false)
	}
	// Glowing glass lantern core.
	f.cyl(&bs.lanternGlow, [3]float64{x, y - 0.135, lz}, [3]float64{x, y - 0.335, lz}, 0.068, 0.064, 8, true, true)
}

// stblAddHayBale places a tied rectangular golden hay bale with twin leather/twine bands.
func stblAddHayBale(bs *stblBuilderSet, f stblFrame, x, y, z, w, h, d, yaw float64) {
	bf := stblFrame{ox: f.pt(x, y, z)[0], oy: f.pt(x, y, z)[1], oz: f.pt(x, y, z)[2], yaw: f.yaw + yaw}
	bf.box(&bs.goldenHay, 0, h*0.5, 0, w, h, d, 0, 0, 0)
	// Slightly protruding layered straw tufts on ends.
	bf.box(&bs.goldenHay, 0, h*0.52, 0, w*1.03, h*0.72, d*0.86, 0, 0, 0)
	// Twin twine/leather binding straps.
	for _, s := range []float64{-0.26, 0.26} {
		bx := s * w
		bf.box(&bs.saddleLeather, bx, h*0.5, 0, 0.025, h+0.015, d+0.015, 0, 0, 0)
	}
}

// -----------------------------------------------------------------------------
// Preset 1: horse-stall
// -----------------------------------------------------------------------------

func stblBuildHorseStall(bs *stblBuilderSet, ox, oy, oz, yaw, w, d, h float64, rng *stblRNG) {
	f := stblFrame{ox: ox, oy: oy, oz: oz, yaw: yaw}
	hw, hd := w*0.5, d*0.5
	postT := 0.16
	plinthH := 0.14
	lowerWallH := h * 0.48
	doorW := w * 0.42
	doorX := -hw + postT + doorW*0.5 + 0.06

	// Cobblestone floor curb & packed sill.
	f.box(&bs.cobbleStone, 0, plinthH*0.5, 0, w+0.12, plinthH, d+0.12, 0, 0, 0)

	// Four main corner posts plus door jamb post.
	postXs := []float64{-hw + postT*0.5, hw - postT*0.5}
	postZs := []float64{-hd + postT*0.5, hd - postT*0.5}
	for _, px := range postXs {
		for _, pz := range postZs {
			f.box(&bs.agedOak, px, plinthH+(h-plinthH)*0.5, pz, postT, h-plinthH, postT, 0, 0, 0)
		}
	}
	jambX := doorX + doorW*0.5 + 0.07
	f.box(&bs.agedOak, jambX, plinthH+(h-plinthH)*0.5, hd-postT*0.5, 0.12, h-plinthH, 0.13, 0, 0, 0)

	// Top perimeter tie-beams and rafters.
	beamY := h - 0.10
	f.box(&bs.agedOak, 0, beamY, -hd+postT*0.5, w, 0.18, postT, 0, 0, 0)
	f.box(&bs.agedOak, 0, beamY, hd-postT*0.5, w, 0.18, postT, 0, 0, 0)
	f.box(&bs.agedOak, -hw+postT*0.5, beamY, 0, postT, 0.18, d, 0, 0, 0)
	f.box(&bs.agedOak, hw-postT*0.5, beamY, 0, postT, 0.18, d, 0, 0, 0)

	// Knee braces under front header.
	f.beam(&bs.agedOak, [3]float64{-hw + postT, h - 0.62, hd - postT*0.5}, [3]float64{-hw + postT + 0.46, beamY - 0.05, hd - postT*0.5}, 0.08, 0.09)
	f.beam(&bs.agedOak, [3]float64{hw - postT, h - 0.62, hd - postT*0.5}, [3]float64{hw - postT - 0.46, beamY - 0.05, hd - postT*0.5}, 0.08, 0.09)

	// Sloped timber canopy overhang at front/top with wood shingles.
	eaveZ := hd + 0.34
	backZ := -hd - 0.10
	roofBackY := h + 0.28
	roofFrontY := h - 0.04
	roofCenterZ := 0.5 * (eaveZ + backZ)
	roofCenterY := 0.5 * (roofBackY + roofFrontY)
	roofLen := math.Hypot(eaveZ-backZ, roofBackY-roofFrontY)
	roofSlope := math.Atan2(roofBackY-roofFrontY, eaveZ-backZ)
	f.box(&bs.roofShingle, 0, roofCenterY+0.06, roofCenterZ, w+0.36, 0.10, roofLen, roofSlope, 0, 0)
	for i := 0; i < 4; i++ {
		rx := -hw + 0.20 + float64(i)*(w-0.40)/3.0
		f.beam(&bs.agedOak, [3]float64{rx, roofBackY - 0.04, backZ + 0.06}, [3]float64{rx, roofFrontY - 0.04, eaveZ - 0.06}, 0.08, 0.10)
	}

	// Solid plank back wall.
	plankN := 7
	plankH := (h - plinthH - 0.20) / float64(plankN)
	for i := 0; i < plankN; i++ {
		py := plinthH + (float64(i)+0.5)*plankH
		f.box(&bs.barnTimber, 0, py, -hd+0.08, w-postT*1.6, plankH-0.012, 0.06, 0, 0, 0)
	}

	// Side walls: lower plank wainscoting + upper iron grille bars.
	for _, side := range []float64{-1, 1} {
		sx := side * (hw - 0.08)
		lowerCount := 4
		lph := (lowerWallH - plinthH) / float64(lowerCount)
		for i := 0; i < lowerCount; i++ {
			py := plinthH + (float64(i)+0.5)*lph
			f.box(&bs.barnTimber, sx, py, 0, 0.06, lph-0.012, d-postT*1.6, 0, 0, 0)
		}
		// Mid rail capping lower wall.
		f.box(&bs.agedOak, sx, lowerWallH+0.04, 0, 0.11, 0.08, d-postT*1.2, 0, 0, 0)
		// Upper iron grille bars.
		barCount := 9
		for i := 0; i < barCount; i++ {
			t := (float64(i) + 0.5) / float64(barCount)
			bz := -hd + postT + t*(d-2*postT)
			f.cyl(&bs.wroughtIron, [3]float64{sx, lowerWallH + 0.08, bz}, [3]float64{sx, beamY - 0.08, bz}, 0.014, 0.014, 6, false, false)
		}
	}

	// Front right partition: lower plank wall + iron grille top.
	rightStart := jambX + 0.06
	rightEnd := hw - postT
	rightSpan := rightEnd - rightStart
	rightCX := 0.5 * (rightStart + rightEnd)
	for i := 0; i < 4; i++ {
		lph := (lowerWallH - plinthH) / 4.0
		py := plinthH + (float64(i)+0.5)*lph
		f.box(&bs.barnTimber, rightCX, py, hd-0.08, rightSpan-0.02, lph-0.012, 0.06, 0, 0, 0)
	}
	f.box(&bs.agedOak, rightCX, lowerWallH+0.04, hd-0.08, rightSpan+0.04, 0.08, 0.11, 0, 0, 0)
	frontBars := 7
	for i := 0; i < frontBars; i++ {
		t := (float64(i) + 0.5) / float64(frontBars)
		bx := rightStart + t*rightSpan
		f.cyl(&bs.wroughtIron, [3]float64{bx, lowerWallH + 0.08, hd - 0.08}, [3]float64{bx, beamY - 0.08, hd - 0.08}, 0.014, 0.014, 6, false, false)
	}

	// Half-height Dutch stall door (slightly ajar outward for visual interest).
	doorH := lowerWallH - plinthH + 0.04
	hingeX := -hw + postT + 0.04
	hingeZ := hd - 0.08
	doorYaw := 0.22 + rng.RangeF(-0.04, 0.06)
	df := stblFrame{
		ox:  f.pt(hingeX, plinthH, hingeZ)[0],
		oy:  f.pt(hingeX, plinthH, hingeZ)[1],
		oz:  f.pt(hingeX, plinthH, hingeZ)[2],
		yaw: f.yaw + doorYaw,
	}
	// Door vertical planks.
	dpCount := 5
	dpW := doorW / float64(dpCount)
	for i := 0; i < dpCount; i++ {
		dx := (float64(i) + 0.5) * dpW
		df.box(&bs.barnTimber, dx, doorH*0.5, 0, dpW-0.012, doorH, 0.055, 0, 0, 0)
	}
	// Z-brace timber rails on door face.
	df.box(&bs.agedOak, doorW*0.5, 0.14, 0.036, doorW, 0.10, 0.03, 0, 0, 0)
	df.box(&bs.agedOak, doorW*0.5, doorH-0.12, 0.036, doorW, 0.10, 0.03, 0, 0, 0)
	df.beam(&bs.agedOak, [3]float64{0.08, 0.18, 0.038}, [3]float64{doorW - 0.08, doorH - 0.16, 0.038}, 0.075, 0.032)
	// Iron strap hinges and slide latch.
	for _, hy := range []float64{0.24, doorH - 0.24} {
		df.box(&bs.wroughtIron, doorW*0.26, hy, 0.052, doorW*0.48, 0.05, 0.018, 0, 0, 0)
	}
	df.box(&bs.wroughtIron, doorW-0.12, doorH-0.22, 0.055, 0.16, 0.04, 0.025, 0, 0, 0)

	// Straw bedding mounds inside stall floor.
	for i := 0; i < 6; i++ {
		mx := rng.RangeF(-hw*0.58, hw*0.58)
		mz := rng.RangeF(-hd*0.54, hd*0.48)
		rx := rng.RangeF(0.45, 0.78)
		rz := rng.RangeF(0.42, 0.72)
		ry := rng.RangeF(0.08, 0.15)
		f.ellipsoid(&bs.goldenHay, mx, plinthH+ry*0.35, mz, rx, ry, rz, 5, 8)
	}
	f.box(&bs.goldenHay, 0, plinthH+0.035, -0.05, w-postT*2.4, 0.07, d-postT*2.4, 0, 0, 0)

	// Corner hay manger (back-right corner slatted wooden crib with heaped hay).
	mangerW := 0.88
	mangerD := 0.72
	mx := hw - postT - mangerW*0.5 - 0.06
	mz := -hd + postT + mangerD*0.5 + 0.06
	mangerBaseY := plinthH + 0.72
	// Supporting corner legs & front lip.
	f.box(&bs.agedOak, mx-mangerW*0.44, plinthH+0.36, mz+mangerD*0.44, 0.08, 0.72, 0.08, 0, 0, 0)
	f.box(&bs.agedOak, mx+mangerW*0.44, plinthH+0.36, mz+mangerD*0.44, 0.08, 0.72, 0.08, 0, 0, 0)
	f.box(&bs.agedOak, mx, mangerBaseY, mz, mangerW, 0.07, mangerD, 0, 0, 0)
	f.box(&bs.agedOak, mx, mangerBaseY+0.24, mz+mangerD*0.46, mangerW, 0.07, 0.07, 0, 0, 0)
	f.box(&bs.agedOak, mx-mangerW*0.46, mangerBaseY+0.24, mz, 0.07, 0.07, mangerD, 0, 0, 0)
	// Angled hay rack slats above manger.
	for i := 0; i < 6; i++ {
		t := (float64(i) + 0.5) / 6.0
		sx := mx - mangerW*0.42 + t*mangerW*0.84
		f.beam(&bs.agedOak, [3]float64{sx, mangerBaseY + 0.04, mz + mangerD*0.34}, [3]float64{sx, mangerBaseY + 0.58, mz + mangerD*0.52}, 0.032, 0.032)
	}
	f.ellipsoid(&bs.goldenHay, mx, mangerBaseY+0.26, mz-0.02, mangerW*0.44, 0.24, mangerD*0.40, 5, 8)

	// Hanging stable lantern on front-right corner post.
	stblAddHangingLantern(bs, f, hw-postT*0.5, h-0.55, hd-0.01, 0.26)
}

// -----------------------------------------------------------------------------
// Preset 2: hay-cart
// -----------------------------------------------------------------------------

func stblAddSpokedWheel(bs *stblBuilderSet, f stblFrame, x, y, z, radius, rimW, rimT float64, spokes int) {
	// Iron tire around rim.
	f.torus(&bs.wroughtIron, [3]float64{x, y, z}, [3]float64{1, 0, 0}, radius, rimT*0.48, 20, 6)
	// Wooden felloe ring slightly inside iron tire.
	f.torus(&bs.agedOak, [3]float64{x, y, z}, [3]float64{1, 0, 0}, radius-rimT*0.65, rimW*0.48, 20, 6)
	// Central hub with iron bands.
	f.cyl(&bs.agedOak, [3]float64{x - rimW*0.95, y, z}, [3]float64{x + rimW*0.95, y, z}, 0.095, 0.095, 10, true, true)
	f.cyl(&bs.wroughtIron, [3]float64{x - rimW*0.82, y, z}, [3]float64{x - rimW*0.62, y, z}, 0.102, 0.102, 10, false, false)
	f.cyl(&bs.wroughtIron, [3]float64{x + rimW*0.62, y, z}, [3]float64{x + rimW*0.82, y, z}, 0.102, 0.102, 10, false, false)
	// Wooden spokes.
	for i := 0; i < spokes; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(spokes)
		ey := y + math.Cos(ang)*(radius-rimT*0.65)
		ez := z + math.Sin(ang)*(radius-rimT*0.65)
		f.cyl(&bs.agedOak, [3]float64{x, y, z}, [3]float64{x, ey, ez}, 0.024, 0.018, 6, false, false)
	}
}

func stblBuildHayCart(bs *stblBuilderSet, ox, oy, oz, yaw, w, d, h float64, rng *stblRNG) {
	f := stblFrame{ox: ox, oy: oy, oz: oz, yaw: yaw}
	wheelR := math.Min(0.56, h*0.30)
	axleY := wheelR
	axleZ := -d * 0.08
	trackHalf := w*0.5 - 0.08

	// Two spoked iron-rimmed wheels.
	stblAddSpokedWheel(bs, f, -trackHalf, axleY, axleZ, wheelR, 0.08, 0.036, 10)
	stblAddSpokedWheel(bs, f, trackHalf, axleY, axleZ, wheelR, 0.08, 0.036, 10)

	// Heavy timber axle & bolster block.
	f.box(&bs.agedOak, 0, axleY, axleZ, trackHalf*2.0+0.12, 0.11, 0.11, 0, 0, 0)
	f.box(&bs.wroughtIron, 0, axleY, axleZ, trackHalf*2.18, 0.045, 0.045, 0, 0, 0)

	// Cart flatbed resting on axle bolster.
	bedY := axleY + 0.11
	bedW := w * 0.74
	bedL := d * 0.56
	bedZ := axleZ - 0.08
	// Chassis longitudinal stringers extending forward into twin horse shafts.
	shaftEndZ := d * 0.50
	for _, side := range []float64{-1, 1} {
		sx := side * (bedW * 0.38)
		f.beam(&bs.agedOak, [3]float64{sx, bedY - 0.04, bedZ - bedL*0.48}, [3]float64{sx, bedY - 0.02, bedZ + bedL*0.50}, 0.075, 0.085)
		// Slightly converging front pulling shafts.
		f.beam(&bs.agedOak, [3]float64{sx, bedY - 0.02, bedZ + bedL*0.48}, [3]float64{side * (bedW * 0.30), bedY - 0.06, shaftEndZ}, 0.065, 0.065)
		// Iron shaft tip ferrules & hitch rings.
		f.cyl(&bs.wroughtIron, [3]float64{side * (bedW * 0.30), bedY - 0.06, shaftEndZ - 0.12}, [3]float64{side * (bedW * 0.30), bedY - 0.06, shaftEndZ + 0.02}, 0.04, 0.038, 8, true, true)
	}
	// Front crossbar & wooden rest prop leg touching y=0.
	f.box(&bs.agedOak, 0, bedY-0.03, bedZ+bedL*0.54, bedW*0.86, 0.07, 0.07, 0, 0, 0)
	f.beam(&bs.agedOak, [3]float64{-bedW * 0.34, bedY - 0.04, bedZ + bedL*0.58}, [3]float64{-bedW * 0.34, 0.0, bedZ + bedL*0.64}, 0.055, 0.055)
	f.beam(&bs.agedOak, [3]float64{bedW * 0.34, bedY - 0.04, bedZ + bedL*0.58}, [3]float64{bedW * 0.34, 0.0, bedZ + bedL*0.64}, 0.055, 0.055)

	// Bed planks.
	plankN := 7
	pW := bedW / float64(plankN)
	for i := 0; i < plankN; i++ {
		px := -bedW*0.5 + (float64(i)+0.5)*pW
		f.box(&bs.barnTimber, px, bedY+0.02, bedZ, pW-0.01, 0.045, bedL, 0, 0, 0)
	}

	// Flared side ladder rails & headboard/tailboard.
	railH := 0.56
	flare := 0.14
	for _, side := range []float64{-1, 1} {
		bx := side * (bedW * 0.49)
		tx := side * (bedW*0.49 + flare)
		// 4 angled side stakes.
		for i := 0; i < 4; i++ {
			t := float64(i) / 3.0
			sz := bedZ - bedL*0.46 + t*bedL*0.92
			f.beam(&bs.agedOak, [3]float64{bx, bedY + 0.03, sz}, [3]float64{tx, bedY + railH, sz}, 0.05, 0.055)
		}
		// 2 horizontal side rails.
		for _, frac := range []float64{0.48, 0.94} {
			rx := bx + (tx-bx)*frac
			ry := bedY + 0.03 + (railH-0.03)*frac
			f.box(&bs.barnTimber, rx, ry, bedZ, 0.045, 0.085, bedL+0.08, 0, 0, -side*0.22)
		}
	}
	// Front & back slatted boards.
	for _, endS := range []float64{-1, 1} {
		ez := bedZ + endS*(bedL*0.48)
		f.box(&bs.barnTimber, 0, bedY+0.20, ez, bedW, 0.28, 0.045, 0, 0, 0)
		f.box(&bs.wroughtIron, 0, bedY+0.20, ez+endS*0.028, bedW*0.92, 0.035, 0.015, 0, 0, 0)
	}

	// Heaped golden hay bales stacked in the cart.
	baleW := bedW * 0.44
	baleH := 0.38
	baleD := bedL * 0.42
	baseHayY := bedY + 0.045
	// Bottom tier: 4 bales.
	stblAddHayBale(bs, f, -baleW*0.52, baseHayY, bedZ-baleD*0.52, baleW, baleH, baleD, rng.RangeF(-0.04, 0.04))
	stblAddHayBale(bs, f, baleW*0.52, baseHayY, bedZ-baleD*0.50, baleW, baleH, baleD, rng.RangeF(-0.04, 0.04))
	stblAddHayBale(bs, f, -baleW*0.50, baseHayY, bedZ+baleD*0.52, baleW, baleH, baleD, rng.RangeF(-0.04, 0.04))
	stblAddHayBale(bs, f, baleW*0.52, baseHayY, bedZ+baleD*0.50, baleW, baleH, baleD, rng.RangeF(-0.04, 0.04))
	// Second tier: 2 cross-stacked bales + top crown bale.
	stblAddHayBale(bs, f, 0.02, baseHayY+baleH, bedZ-baleD*0.44, baleW*1.45, baleH*0.94, baleD*0.86, rng.RangeF(-0.06, 0.06))
	stblAddHayBale(bs, f, -0.02, baseHayY+baleH, bedZ+baleD*0.42, baleW*1.42, baleH*0.94, baleD*0.86, rng.RangeF(-0.06, 0.06))
	stblAddHayBale(bs, f, 0.0, baseHayY+baleH*1.92, bedZ, baleW*1.12, baleH*0.86, baleD*0.92, rng.RangeF(-0.10, 0.10))
	// Loose golden hay mound draping over the rails.
	f.ellipsoid(&bs.goldenHay, 0, baseHayY+baleH*1.35, bedZ, bedW*0.54, 0.34, bedL*0.46, 6, 10)
}

// -----------------------------------------------------------------------------
// Preset 3: water-trough
// -----------------------------------------------------------------------------

func stblBuildWaterTrough(bs *stblBuilderSet, ox, oy, oz, yaw, w, d, h float64, rng *stblRNG) {
	f := stblFrame{ox: ox, oy: oy, oz: oz, yaw: yaw}
	_ = rng

	// Cobblestone splash pad beneath trough & pump.
	padH := 0.08
	f.box(&bs.cobbleStone, 0, padH*0.5, 0, w, padH, d, 0, 0, 0)

	// Trough occupies left/center; wooden hand-pump stand on right end.
	troughW := w * 0.68
	troughD := d * 0.68
	troughX := -w * 0.12
	legH := 0.24
	basinH := 0.56
	basinBaseY := padH + legH

	// Two notched timber cradle legs.
	for _, lx := range []float64{troughX - troughW*0.34, troughX + troughW*0.34} {
		f.box(&bs.agedOak, lx, padH+legH*0.5, 0, 0.14, legH, troughD*0.92, 0, 0, 0)
	}
	// Trough bottom planks.
	f.box(&bs.agedOak, troughX, basinBaseY+0.035, 0, troughW, 0.07, troughD*0.86, 0, 0, 0)

	// Tapered oak side walls (3 plank courses per side).
	wallT := 0.065
	courses := 3
	ch := basinH / float64(courses)
	for i := 0; i < courses; i++ {
		frac := (float64(i) + 0.5) / float64(courses)
		py := basinBaseY + 0.05 + frac*basinH
		spreadZ := troughD*0.42 + frac*0.08
		f.box(&bs.agedOak, troughX, py, spreadZ, troughW, ch-0.008, wallT, 0.14, 0, 0)
		f.box(&bs.agedOak, troughX, py, -spreadZ, troughW, ch-0.008, wallT, -0.14, 0, 0)
	}
	// End walls.
	for _, side := range []float64{-1, 1} {
		ex := troughX + side*(troughW*0.5-wallT*0.45)
		f.box(&bs.agedOak, ex, basinBaseY+0.05+basinH*0.5, 0, wallT, basinH, troughD*0.92, 0, 0, 0)
	}

	// Wrought-iron binding straps & corner brackets around trough.
	for _, bx := range []float64{troughX - troughW*0.44, troughX, troughX + troughW*0.44} {
		f.box(&bs.wroughtIron, bx, basinBaseY+0.05+basinH*0.5, troughD*0.50, 0.055, basinH+0.02, 0.02, 0.14, 0, 0)
		f.box(&bs.wroughtIron, bx, basinBaseY+0.05+basinH*0.5, -troughD*0.50, 0.055, basinH+0.02, 0.02, -0.14, 0, 0)
		f.box(&bs.wroughtIron, bx, basinBaseY+0.01, 0, 0.055, 0.025, troughD*0.92, 0, 0, 0)
	}
	// Top iron rim band.
	rimY := basinBaseY + 0.05 + basinH
	f.box(&bs.wroughtIron, troughX, rimY, troughD*0.50, troughW+0.04, 0.03, 0.03, 0, 0, 0)
	f.box(&bs.wroughtIron, troughX, rimY, -troughD*0.50, troughW+0.04, 0.03, 0.03, 0, 0, 0)

	// Translucent water volume inside the trough.
	waterY := basinBaseY + 0.05 + basinH*0.80
	f.box(&bs.troughWater, troughX, waterY-0.03, 0, troughW-wallT*2.2, 0.06, troughD*0.86, 0, 0, 0)

	// Wooden hand-pump stand on right side feeding into the trough.
	pumpX := troughX + troughW*0.5 + 0.24
	pumpH := math.Max(1.18, h-padH)
	// Octagonal/square timber pump stock.
	f.box(&bs.barnTimber, pumpX, padH+pumpH*0.46, 0, 0.22, pumpH*0.92, 0.22, 0, 0, 0)
	// Decorative beveled cap & iron bands around pump column.
	f.box(&bs.agedOak, pumpX, padH+pumpH*0.94, 0, 0.28, 0.08, 0.28, 0, 0, 0)
	for _, frac := range []float64{0.25, 0.55, 0.82} {
		f.box(&bs.wroughtIron, pumpX, padH+pumpH*frac, 0, 0.24, 0.035, 0.24, 0, 0, 0)
	}
	// Iron water spout overhanging trough.
	spoutY := rimY + 0.16
	f.cyl(&bs.wroughtIron, [3]float64{pumpX - 0.10, spoutY, 0}, [3]float64{pumpX - 0.34, spoutY - 0.05, 0}, 0.034, 0.026, 8, true, true)
	// Subtle water stream into trough.
	f.cyl(&bs.troughWater, [3]float64{pumpX - 0.33, spoutY - 0.06, 0}, [3]float64{pumpX - 0.34, waterY, 0}, 0.012, 0.015, 6, false, false)
	// Iron pump lever handle on right side of column.
	pivotY := padH + pumpH*0.72
	f.box(&bs.wroughtIron, pumpX+0.13, pivotY, 0, 0.08, 0.10, 0.06, 0, 0, 0)
	f.beam(&bs.wroughtIron, [3]float64{pumpX + 0.14, pivotY, 0}, [3]float64{pumpX + 0.44, pivotY - 0.26, 0}, 0.03, 0.03)
	f.cyl(&bs.agedOak, [3]float64{pumpX + 0.38, pivotY - 0.21, 0}, [3]float64{pumpX + 0.48, pivotY - 0.30, 0}, 0.024, 0.024, 8, true, true)
}

// -----------------------------------------------------------------------------
// Preset 4: saddle-rack
// -----------------------------------------------------------------------------

func stblAddHorseshoe(bs *stblBuilderSet, f stblFrame, x, y, z, r float64) {
	segs := 9
	var prev [3]float64
	for i := 0; i <= segs; i++ {
		ang := -math.Pi*0.78 + float64(i)*math.Pi*1.56/float64(segs)
		cur := [3]float64{x + math.Sin(ang)*r, y + math.Cos(ang)*r, z}
		if i > 0 {
			f.cyl(&bs.wroughtIron, prev, cur, 0.011, 0.011, 6, true, true)
		}
		prev = cur
	}
}

func stblBuildSaddleRack(bs *stblBuilderSet, ox, oy, oz, yaw, w, d, h float64, rng *stblRNG) {
	f := stblFrame{ox: ox, oy: oy, oz: oz, yaw: yaw}
	_ = rng

	rackX := -w * 0.14
	rackL := d * 0.84
	rackH := h * 0.72
	legSpread := 0.32

	// A-frame splayed timber legs at front and back.
	for _, endZ := range []float64{-rackL * 0.42, rackL * 0.42} {
		f.beam(&bs.agedOak, [3]float64{rackX - legSpread, 0, endZ}, [3]float64{rackX - 0.04, rackH, endZ}, 0.065, 0.065)
		f.beam(&bs.agedOak, [3]float64{rackX + legSpread, 0, endZ}, [3]float64{rackX + 0.04, rackH, endZ}, 0.065, 0.065)
		// Horizontal A-frame crossbar.
		f.box(&bs.agedOak, rackX, rackH*0.36, endZ, legSpread*1.36, 0.06, 0.06, 0, 0, 0)
	}
	// Longitudinal lower shelf slats & top rounded saddle tree beam.
	for _, sx := range []float64{-0.14, 0, 0.14} {
		f.box(&bs.barnTimber, rackX+sx, rackH*0.39, 0, 0.09, 0.03, rackL*0.88, 0, 0, 0)
	}
	f.cyl(&bs.agedOak, [3]float64{rackX, rackH + 0.03, -rackL * 0.52}, [3]float64{rackX, rackH + 0.03, rackL * 0.52}, 0.072, 0.072, 10, true, true)

	// Stitched leather saddle draped over the saddle tree.
	saddleY := rackH + 0.08
	// Saddle seat pad.
	f.box(&bs.saddleLeather, rackX, saddleY+0.02, 0, 0.26, 0.065, 0.44, 0, 0, 0)
	// Pommel (front horn/arch) & cantle (rear raised back).
	f.cyl(&bs.saddleLeather, [3]float64{rackX - 0.11, saddleY + 0.08, 0.20}, [3]float64{rackX + 0.11, saddleY + 0.08, 0.20}, 0.055, 0.055, 8, true, true)
	f.cyl(&bs.saddleLeather, [3]float64{rackX, saddleY + 0.09, 0.21}, [3]float64{rackX, saddleY + 0.17, 0.22}, 0.026, 0.038, 8, true, true)
	f.box(&bs.saddleLeather, rackX, saddleY+0.09, -0.21, 0.28, 0.11, 0.065, -0.35, 0, 0)
	// Side saddle skirts/flaps hanging down both sides.
	for _, side := range []float64{-1, 1} {
		f.box(&bs.saddleLeather, rackX+side*0.16, saddleY-0.14, -0.01, 0.04, 0.34, 0.40, 0, 0, side*0.24)
		// Stirrup leather strap.
		f.box(&bs.saddleLeather, rackX+side*0.21, saddleY-0.30, 0.03, 0.025, 0.34, 0.045, 0, 0, side*0.08)
		// Wrought-iron stirrup loop.
		f.torus(&bs.wroughtIron, [3]float64{rackX + side*0.23, saddleY - 0.49, 0.03}, [3]float64{0, 0, 1}, 0.055, 0.011, 10, 5)
	}

	// Coiled leather bridle hanging on front end of saddle tree.
	bridleZ := rackL*0.50 + 0.02
	f.torus(&bs.saddleLeather, [3]float64{rackX, rackH - 0.12, bridleZ}, [3]float64{0, 0, 1}, 0.13, 0.016, 14, 6)
	f.torus(&bs.saddleLeather, [3]float64{rackX, rackH - 0.16, bridleZ + 0.025}, [3]float64{0, 0, 1}, 0.11, 0.014, 14, 6)
	// Iron horse bit & rings at bottom of bridle.
	f.cyl(&bs.wroughtIron, [3]float64{rackX - 0.07, rackH - 0.27, bridleZ + 0.02}, [3]float64{rackX + 0.07, rackH - 0.27, bridleZ + 0.02}, 0.009, 0.009, 6, true, true)
	f.torus(&bs.wroughtIron, [3]float64{rackX - 0.08, rackH - 0.27, bridleZ + 0.02}, [3]float64{0, 0, 1}, 0.025, 0.007, 8, 5)
	f.torus(&bs.wroughtIron, [3]float64{rackX + 0.08, rackH - 0.27, bridleZ + 0.02}, [3]float64{0, 0, 1}, 0.025, 0.007, 8, 5)

	// Companion upright horseshoe pegboard stand on right side.
	boardX := w * 0.34
	boardW := 0.42
	boardH := h
	// Base foot & upright posts.
	f.box(&bs.agedOak, boardX, 0.04, 0, boardW+0.08, 0.08, 0.34, 0, 0, 0)
	f.box(&bs.agedOak, boardX-boardW*0.44, boardH*0.5, 0, 0.06, boardH, 0.07, 0, 0, 0)
	f.box(&bs.agedOak, boardX+boardW*0.44, boardH*0.5, 0, 0.06, boardH, 0.07, 0, 0, 0)
	// Planked pegboard panel.
	f.box(&bs.barnTimber, boardX, boardH*0.64, 0, boardW, boardH*0.62, 0.04, 0, 0, 0)
	// 4 pegs with hanging iron horseshoes.
	for row := 0; row < 2; row++ {
		for col := 0; col < 2; col++ {
			px := boardX + (float64(col)-0.5)*0.18
			py := boardH*0.54 + float64(row)*0.24
			f.cyl(&bs.agedOak, [3]float64{px, py + 0.04, 0.02}, [3]float64{px, py + 0.04, 0.09}, 0.012, 0.010, 6, false, true)
			stblAddHorseshoe(bs, f, px, py-0.01, 0.055, 0.052)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 5: hitching-post
// -----------------------------------------------------------------------------

func stblBuildHitchingPost(bs *stblBuilderSet, ox, oy, oz, yaw, w, d, h float64, rng *stblRNG) {
	f := stblFrame{ox: ox, oy: oy, oz: oz, yaw: yaw}
	_ = rng

	// Cobblestone curb base with chamfered stone blocks.
	curbH := 0.14
	stoneN := 7
	stoneW := w / float64(stoneN)
	for i := 0; i < stoneN; i++ {
		sx := -w*0.5 + (float64(i)+0.5)*stoneW
		sh := curbH + float64(i%2)*0.012
		f.box(&bs.cobbleStone, sx, sh*0.5, 0, stoneW-0.015, sh, d*0.86, 0, 0, 0)
	}

	// Two heavy weathered timber posts with pyramidal iron caps.
	postSpan := w * 0.72
	postW := 0.17
	postH := h - curbH
	for _, side := range []float64{-1, 1} {
		px := side * postSpan * 0.5
		f.box(&bs.agedOak, px, curbH+postH*0.5, 0, postW, postH, postW, 0, 0, 0)
		// Post collar & iron cap.
		f.box(&bs.wroughtIron, px, curbH+postH+0.02, 0, postW+0.03, 0.045, postW+0.03, 0, 0, 0)
		f.cyl(&bs.wroughtIron, [3]float64{px, curbH + postH + 0.04, 0}, [3]float64{px, curbH + postH + 0.10, 0}, 0.06, 0.015, 8, true, true)
		// Diagonal knee braces into top tie-rail.
		f.beam(&bs.agedOak, [3]float64{px - side*0.06, curbH + postH*0.52, 0}, [3]float64{px - side*0.38, curbH + postH*0.84, 0}, 0.08, 0.08)
	}

	// Heavy horizontal timber tie-rail overhanging both posts.
	railY := curbH + postH*0.86
	f.box(&bs.agedOak, 0, railY, 0, w*0.92, 0.13, 0.13, 0, 0, 0)
	// Iron reinforcement bands where rail meets posts.
	for _, side := range []float64{-1, 1} {
		px := side * postSpan * 0.5
		f.box(&bs.wroughtIron, px, railY, 0, postW+0.04, 0.15, 0.15, 0, 0, 0)
	}

	// Three iron mooring rings mounted on eye-bolts along front face of tie-rail.
	for _, rx := range []float64{-postSpan * 0.26, 0, postSpan * 0.26} {
		f.cyl(&bs.wroughtIron, [3]float64{rx, railY, 0.06}, [3]float64{rx, railY, 0.12}, 0.014, 0.014, 6, true, true)
		f.torus(&bs.wroughtIron, [3]float64{rx, railY - 0.075, 0.12}, [3]float64{0, 0, 1}, 0.062, 0.012, 12, 6)
	}
	// Coiled leather lead rope draped over the tie-rail.
	f.torus(&bs.saddleLeather, [3]float64{postSpan * 0.26, railY - 0.02, 0.0}, [3]float64{1, 0, 0}, 0.10, 0.016, 12, 6)
}

// -----------------------------------------------------------------------------
// Preset 6: corral-fence
// -----------------------------------------------------------------------------

func stblBuildCorralFence(bs *stblBuilderSet, ox, oy, oz, yaw, w, d, h float64, rng *stblRNG) {
	f := stblFrame{ox: ox, oy: oy, oz: oz, yaw: yaw}
	_ = d
	hw := w * 0.5
	postT := 0.16

	// Heavy corner post at left end, mid gate post, and right end post.
	leftX := -hw + postT*0.5
	midX := 0.10
	rightX := hw - postT*0.5

	for _, px := range []float64{leftX, midX, rightX} {
		ph := h
		if px == leftX {
			ph = h * 1.06
		}
		f.box(&bs.agedOak, px, ph*0.5, 0, postT, ph, postT, 0, 0, 0)
		// Post cap.
		f.box(&bs.agedOak, px, ph+0.02, 0, postT+0.04, 0.04, postT+0.04, 0, 0, 0)
	}
	// Corner return stub rail & brace on left corner post.
	f.box(&bs.agedOak, leftX, h*0.72, -0.34, 0.07, 0.10, 0.68, 0, 0, 0)
	f.box(&bs.agedOak, leftX, h*0.36, -0.34, 0.07, 0.10, 0.68, 0, 0, 0)
	f.beam(&bs.agedOak, [3]float64{leftX + 0.08, 0.16, 0}, [3]float64{leftX + 0.58, h * 0.72, 0}, 0.075, 0.075)

	// Three split horizontal fence rails between leftX and midX.
	railSpan := midX - leftX
	railCX := 0.5 * (leftX + midX)
	for i, frac := range []float64{0.26, 0.54, 0.82} {
		jitter := rng.RangeF(-0.015, 0.015)
		rz := float64(i%2)*0.016 - 0.008
		f.box(&bs.barnTimber, railCX, h*frac+jitter, rz, railSpan+0.06, 0.105, 0.055, 0, 0, rng.RangeF(-0.012, 0.012))
	}

	// Swinging wooden paddock gate hinged on midX, swung slightly ajar.
	gateW := (rightX - midX) - postT*1.05
	gateH := h * 0.86
	gateYaw := 0.30 + rng.RangeF(-0.05, 0.05)
	gf := stblFrame{
		ox:  f.pt(midX+postT*0.5, 0.14, 0)[0],
		oy:  f.pt(midX+postT*0.5, 0.14, 0)[1],
		oz:  f.pt(midX+postT*0.5, 0.14, 0)[2],
		yaw: f.yaw + gateYaw,
	}
	// Gate vertical stiles.
	gf.box(&bs.agedOak, 0.045, gateH*0.5, 0, 0.09, gateH, 0.07, 0, 0, 0)
	gf.box(&bs.agedOak, gateW-0.045, gateH*0.5, 0, 0.09, gateH, 0.07, 0, 0, 0)
	// Gate horizontal rails & diagonal cross-brace.
	for _, frac := range []float64{0.14, 0.50, 0.86} {
		gf.box(&bs.barnTimber, gateW*0.5, gateH*frac, 0, gateW-0.04, 0.10, 0.048, 0, 0, 0)
	}
	gf.beam(&bs.agedOak, [3]float64{0.08, gateH * 0.16, 0.032}, [3]float64{gateW - 0.08, gateH * 0.84, 0.032}, 0.075, 0.036)
	// Wrought-iron strap hinges & latch hook.
	for _, frac := range []float64{0.20, 0.80} {
		gf.box(&bs.wroughtIron, 0.24, gateH*frac, 0.044, 0.48, 0.045, 0.018, 0, 0, 0)
	}
	gf.box(&bs.wroughtIron, gateW-0.02, gateH*0.56, 0.042, 0.14, 0.035, 0.025, 0, 0, 0)
	// Catch staple on right end post.
	f.box(&bs.wroughtIron, rightX-postT*0.55, 0.14+gateH*0.56, 0, 0.05, 0.09, 0.05, 0, 0, 0)
}

// -----------------------------------------------------------------------------
// Preset 7: feed-barn
// -----------------------------------------------------------------------------

func stblBuildFeedBarn(bs *stblBuilderSet, ox, oy, oz, yaw, w, d, h float64, rng *stblRNG) {
	f := stblFrame{ox: ox, oy: oy, oz: oz, yaw: yaw}
	hw, hd := w*0.5, d*0.5
	plinthH := 0.34
	eaveH := h * 0.58
	ridgeH := h
	wallT := 0.20
	doorGapW := w * 0.38
	doorH := eaveH - plinthH - 0.24

	// Stone foundation plinth.
	f.box(&bs.cobbleStone, 0, plinthH*0.5, 0, w+0.24, plinthH, d+0.24, 0, 0, 0)

	// Heavy corner & bay timber posts.
	for _, sideX := range []float64{-1, 1} {
		px := sideX * (hw - 0.12)
		for i := 0; i < 4; i++ {
			t := float64(i) / 3.0
			pz := -hd + 0.12 + t*(d-0.24)
			f.box(&bs.agedOak, px, plinthH+(eaveH-plinthH)*0.5, pz, 0.24, eaveH-plinthH, 0.24, 0, 0, 0)
		}
		// Side walls between posts.
		f.box(&bs.barnTimber, sideX*(hw-wallT*0.5), plinthH+(eaveH-plinthH)*0.5, 0, wallT, eaveH-plinthH, d-0.24, 0, 0, 0)
		// Top wall plate beam.
		f.box(&bs.agedOak, sideX*(hw-0.12), eaveH-0.10, 0, 0.26, 0.22, d+0.30, 0, 0, 0)
	}

	// Back wall.
	f.box(&bs.barnTimber, 0, plinthH+(eaveH-plinthH)*0.5, -hd+wallT*0.5, w-0.24, eaveH-plinthH, wallT, 0, 0, 0)
	// Front wall flanking open double doorway.
	flankW := (w - doorGapW) * 0.5
	for _, sideX := range []float64{-1, 1} {
		fx := sideX * (doorGapW*0.5 + flankW*0.5)
		f.box(&bs.barnTimber, fx, plinthH+(eaveH-plinthH)*0.5, hd-wallT*0.5, flankW-0.06, eaveH-plinthH, wallT, 0, 0, 0)
		// Door jamb posts.
		f.box(&bs.agedOak, sideX*(doorGapW*0.5+0.10), plinthH+(eaveH-plinthH)*0.5, hd-0.12, 0.22, eaveH-plinthH, 0.24, 0, 0, 0)
	}
	// Front doorway lintel beam.
	f.box(&bs.agedOak, 0, plinthH+doorH+0.12, hd-0.12, w+0.08, 0.22, 0.26, 0, 0, 0)

	// Gable triangular walls (front and back) built from stepped horizontal timber courses.
	gableH := ridgeH - eaveH
	steps := 8
	sh := gableH / float64(steps)
	for i := 0; i < steps; i++ {
		frac := (float64(i) + 0.5) / float64(steps)
		gy := eaveH + frac*gableH
		gw := w * (1.0 - frac*0.96)
		if gw > 0.24 {
			f.box(&bs.barnTimber, 0, gy, -hd+wallT*0.5, gw, sh+0.02, wallT, 0, 0, 0)
			// Leave hayloft opening in middle of front gable.
			if i >= 1 && i <= 4 {
				loftW := w * 0.24
				sideW := (gw - loftW) * 0.5
				if sideW > 0.12 {
					f.box(&bs.barnTimber, -(loftW*0.5 + sideW*0.5), gy, hd-wallT*0.5, sideW, sh+0.02, wallT, 0, 0, 0)
					f.box(&bs.barnTimber, loftW*0.5+sideW*0.5, gy, hd-wallT*0.5, sideW, sh+0.02, wallT, 0, 0, 0)
				}
			} else {
				f.box(&bs.barnTimber, 0, gy, hd-wallT*0.5, gw, sh+0.02, wallT, 0, 0, 0)
			}
		}
	}

	// Hayloft framing, protruding golden hay bales, and pulley hoist beam.
	loftY := eaveH + sh*1.0
	loftW := w * 0.24
	loftH := sh * 4.0
	f.box(&bs.agedOak, 0, loftY-0.06, hd-0.04, loftW+0.26, 0.14, 0.34, 0, 0, 0)
	f.box(&bs.agedOak, -loftW*0.5-0.07, loftY+loftH*0.5, hd-0.08, 0.14, loftH+0.14, 0.24, 0, 0, 0)
	f.box(&bs.agedOak, loftW*0.5+0.07, loftY+loftH*0.5, hd-0.08, 0.14, loftH+0.14, 0.24, 0, 0, 0)
	// Loft interior floor and stacked hay bales peeking out.
	f.box(&bs.agedOak, 0, loftY-0.05, hd-1.10, w*0.86, 0.14, 2.20, 0, 0, 0)
	stblAddHayBale(bs, f, -0.22, loftY+0.02, hd-0.36, 0.68, 0.42, 0.88, 0.08)
	stblAddHayBale(bs, f, 0.30, loftY+0.02, hd-0.48, 0.64, 0.42, 0.84, -0.05)
	stblAddHayBale(bs, f, 0.04, loftY+0.44, hd-0.46, 0.66, 0.38, 0.80, 0.03)

	// Projecting hayloft pulley beam under front ridge, iron pulley wheel & hanging rope.
	pulleyY := ridgeH - 0.56
	pulleyOutZ := hd + 1.15
	f.box(&bs.agedOak, 0, pulleyY, hd+0.35, 0.18, 0.20, 1.75, 0, 0, 0)
	f.beam(&bs.agedOak, [3]float64{0, pulleyY - 0.65, hd - 0.04}, [3]float64{0, pulleyY - 0.04, hd + 0.78}, 0.11, 0.11)
	// Iron pulley bracket & wheel.
	f.box(&bs.wroughtIron, 0, pulleyY-0.16, pulleyOutZ-0.12, 0.10, 0.16, 0.06, 0, 0, 0)
	f.torus(&bs.wroughtIron, [3]float64{0, pulleyY - 0.26, pulleyOutZ - 0.12}, [3]float64{1, 0, 0}, 0.14, 0.028, 12, 6)
	// Hanging hoist rope & iron hook.
	f.cyl(&bs.saddleLeather, [3]float64{0, pulleyY - 0.38, pulleyOutZ - 0.12}, [3]float64{0, eaveH - 0.85, pulleyOutZ - 0.12}, 0.018, 0.018, 6, false, true)
	f.torus(&bs.wroughtIron, [3]float64{0, eaveH - 0.94, pulleyOutZ - 0.12}, [3]float64{0, 0, 1}, 0.055, 0.014, 10, 5)

	// Pitched shingle roof with overhanging eaves & ridge beam.
	overhangX := 0.55
	overhangZ := 0.52
	roofHalfW := hw + overhangX
	slopeLen := math.Hypot(roofHalfW, gableH+0.12)
	slopeAng := math.Atan2(gableH+0.12, roofHalfW)
	midY := 0.5 * (ridgeH + (eaveH - 0.12))
	for _, sideX := range []float64{-1, 1} {
		f.box(&bs.roofShingle, sideX*roofHalfW*0.5, midY+0.08, 0, slopeLen, 0.16, d+overhangZ*2.0, 0, 0, -sideX*slopeAng)
		// Exposed gable verge rafters at front and back.
		for _, gz := range []float64{-hd - overhangZ + 0.12, hd + overhangZ - 0.12} {
			f.box(&bs.agedOak, sideX*roofHalfW*0.5, midY-0.04, gz, slopeLen, 0.14, 0.14, 0, 0, -sideX*slopeAng)
		}
	}
	// Roof ridge cap.
	f.box(&bs.roofShingle, 0, ridgeH+0.14, 0, 0.34, 0.22, d+overhangZ*2.05, 0, 0, 0)

	// Open double barn doors swung outward with X-braces & iron strap hinges.
	leafW := doorGapW*0.5 - 0.04
	for _, side := range []float64{-1, 1} {
		hingeX := side * (doorGapW * 0.5)
		swingYaw := side * (1.18 + rng.RangeF(-0.08, 0.08))
		df := stblFrame{
			ox:  f.pt(hingeX, plinthH, hd)[0],
			oy:  f.pt(hingeX, plinthH, hd)[1],
			oz:  f.pt(hingeX, plinthH, hd)[2],
			yaw: f.yaw + swingYaw,
		}
		dir := -side
		df.box(&bs.barnTimber, dir*leafW*0.5, doorH*0.5, 0, leafW, doorH, 0.08, 0, 0, 0)
		// Perimeter & X-brace timbers on exterior face.
		df.box(&bs.agedOak, dir*leafW*0.5, 0.14, 0.05, leafW, 0.14, 0.04, 0, 0, 0)
		df.box(&bs.agedOak, dir*leafW*0.5, doorH-0.14, 0.05, leafW, 0.14, 0.04, 0, 0, 0)
		df.box(&bs.agedOak, dir*leafW*0.5, doorH*0.5, 0.05, leafW, 0.12, 0.04, 0, 0, 0)
		df.beam(&bs.agedOak, [3]float64{dir * 0.10, 0.18, 0.055}, [3]float64{dir * (leafW - 0.10), doorH - 0.18, 0.055}, 0.09, 0.04)
		df.beam(&bs.agedOak, [3]float64{dir * (leafW - 0.10), 0.18, 0.055}, [3]float64{dir * 0.10, doorH - 0.18, 0.055}, 0.09, 0.04)
		// Iron strap hinges.
		for _, hy := range []float64{0.34, doorH - 0.34} {
			df.box(&bs.wroughtIron, dir*leafW*0.28, hy, 0.072, leafW*0.52, 0.07, 0.022, 0, 0, 0)
		}
	}

	// Interior horse stall partitions along left & right aisles + straw bedding.
	stallH := 1.45
	for _, sideX := range []float64{-1, 1} {
		for _, sz := range []float64{-hd * 0.42, 0.0, hd * 0.42} {
			f.box(&bs.agedOak, sideX*(hw-1.05), plinthH+stallH*0.5, sz, 1.80, stallH, 0.10, 0, 0, 0)
		}
		f.box(&bs.goldenHay, sideX*(hw-1.10), plinthH+0.05, 0, 1.65, 0.10, d*0.72, 0, 0, 0)
	}

	// Hanging entrance lanterns flanking the barn doorway.
	stblAddHangingLantern(bs, f, -doorGapW*0.5-0.28, plinthH+doorH-0.18, hd+0.02, 0.28)
	stblAddHangingLantern(bs, f, doorGapW*0.5+0.28, plinthH+doorH-0.18, hd+0.02, 0.28)
}

// -----------------------------------------------------------------------------
// Preset 8: ranch-courtyard
// -----------------------------------------------------------------------------

func stblBuildRanchCourtyard(bs *stblBuilderSet, w, d, h float64, rng *stblRNG) {
	_ = h
	f := stblFrame{}

	// Cobblestone stableyard apron slab resting flush on y = 0.
	yardH := 0.08
	f.box(&bs.cobbleStone, 0, yardH*0.5, 0, w, yardH, d, 0, 0, 0)

	// Back-left: Hero open-front horse stall facing the courtyard.
	stblBuildHorseStall(bs, -w*0.25, yardH, -d*0.24, 0.0, 3.40, 3.20, 2.85, rng)

	// Back-right: Modular corral fence + open swinging gate framing the paddock corner.
	stblBuildCorralFence(bs, w*0.21, yardH, -d*0.30, -0.06, 4.40, 0.95, 1.48, rng)

	// Mid-right: Oak-and-iron water trough with hand-pump stand.
	stblBuildWaterTrough(bs, w*0.28, yardH, d*0.08, -0.45, 2.10, 1.15, 1.45, rng)

	// Front-left: Spoked wooden hay cart loaded with golden hay bales.
	stblBuildHayCart(bs, -w*0.26, yardH, d*0.20, 0.42, 1.85, 3.40, 1.90, rng)

	// Mid-center-left: Saddle rack with draped leather saddle & horseshoe pegboard.
	stblBuildSaddleRack(bs, -0.15, yardH, -0.30, 0.18, 1.45, 1.05, 1.38, rng)

	// Front-right: Hitching post tie-rail facing the courtyard entry.
	stblBuildHitchingPost(bs, w*0.20, yardH, d*0.36, 0.0, 2.80, 0.72, 1.24, rng)

	// Extra stacked hay bales beside the horse stall for lived-in ranch storytelling.
	stblAddHayBale(bs, f, -w*0.02, yardH, -d*0.34, 0.78, 0.40, 0.56, 0.12)
	stblAddHayBale(bs, f, 0.62, yardH, -d*0.36, 0.76, 0.40, 0.54, -0.08)
	stblAddHayBale(bs, f, 0.28, yardH+0.40, -d*0.35, 0.74, 0.38, 0.52, 0.05)
}

// -----------------------------------------------------------------------------
// Public BuildStable entry point
// -----------------------------------------------------------------------------

// BuildStable generates a procedural medieval horse stable, barn, or ranch prop
// aligned flush to y = 0 with clean UVs, outward unit normals, tangents, and distinct PBR materials.
func BuildStable(opts StableOptions) (*scenemodel.Built, StableReport, error) {
	norm, err := stblResolveOptions(opts)
	if err != nil {
		return nil, StableReport{}, err
	}

	rng := stblNewRNG(norm.seed)
	var bs stblBuilderSet

	switch norm.preset {
	case StableTypeHorseStall:
		stblBuildHorseStall(&bs, 0, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case StableTypeHayCart:
		stblBuildHayCart(&bs, 0, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case StableTypeWaterTrough:
		stblBuildWaterTrough(&bs, 0, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case StableTypeSaddleRack:
		stblBuildSaddleRack(&bs, 0, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case StableTypeHitchingPost:
		stblBuildHitchingPost(&bs, 0, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case StableTypeCorralFence:
		stblBuildCorralFence(&bs, 0, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case StableTypeFeedBarn:
		stblBuildFeedBarn(&bs, 0, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case StableTypeRanchCourtyard:
		stblBuildRanchCourtyard(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := stblSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range stblAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type stblSlot struct {
		name         string
		builder      *stblMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []stblSlot{
		{
			name:      "aged_oak",
			builder:   &bs.agedOak,
			color:     pal.agedOak,
			roughness: 0.78,
			metallic:  0.02,
		},
		{
			name:      "barn_timber",
			builder:   &bs.barnTimber,
			color:     pal.barnTimber,
			roughness: 0.72,
			metallic:  0.02,
		},
		{
			name:      "wrought_iron",
			builder:   &bs.wroughtIron,
			color:     pal.wroughtIron,
			roughness: 0.44,
			metallic:  0.86,
		},
		{
			name:      "golden_hay",
			builder:   &bs.goldenHay,
			color:     pal.goldenHay,
			roughness: 0.94,
			metallic:  0.0,
		},
		{
			name:      "saddle_leather",
			builder:   &bs.saddleLeather,
			color:     pal.saddleLeather,
			roughness: 0.54,
			metallic:  0.04,
		},
		{
			name:         "trough_water",
			builder:      &bs.troughWater,
			color:        pal.troughWater,
			roughness:    0.08,
			metallic:     0.0,
			transmission: 0.72,
			ior:          1.33,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "roof_shingle",
			builder:   &bs.roofShingle,
			color:     pal.roofShingle,
			roughness: 0.84,
			metallic:  0.02,
		},
		{
			name:      "cobble_stone",
			builder:   &bs.cobbleStone,
			color:     pal.cobbleStone,
			roughness: 0.88,
			metallic:  0.0,
		},
		{
			name:      "lantern_glow",
			builder:   &bs.lanternGlow,
			color:     pal.lanternBase,
			roughness: 0.16,
			metallic:  0.0,
			emissive:  pal.lanternEmit,
		},
	}

	var (
		parts       []scenemodel.Part
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasUVs      = true
		hasTangents = true
		hasEmissive = false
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
			return nil, StableReport{}, fmt.Errorf("scene: stable %s %s tangents: %w", norm.preset, sl.name, err)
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
		if sl.emissive.X > 0 || sl.emissive.Y > 0 || sl.emissive.Z > 0 {
			hasEmissive = true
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
		return nil, StableReport{}, fmt.Errorf("scene: stable %q produced no geometry", norm.preset)
	}

	nodeName := "stable_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, StableReport{}, err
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

	report := StableReport{
		Type:        norm.preset,
		Style:       norm.style,
		Width:       scenescatter.Round6(bounds.Max[0] - bounds.Min[0]),
		Depth:       scenescatter.Round6(bounds.Max[2] - bounds.Min[2]),
		Height:      scenescatter.Round6(bounds.Max[1] - bounds.Min[1]),
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
		HasEmissive: hasEmissive,
	}
	return built, report, nil
}

// BuildStableSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated stable
// GLB asset under warm pastoral ranch lighting with hero framing.
func BuildStableSceneDoc(glbRelPath string, report StableReport) *sceneformat.SceneDoc {
	_, pal, err := stblResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = stblResolveStyle(DefaultStableStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.60)

	az := 0.46
	el := 0.25
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.85, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := stblLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(160.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.72)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "stable_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    stblRoundF32(camX),
			Y:    stblRoundF32(camY),
			PosZ: stblRoundF32(camZ),
			RotX: stblRoundF32(camPitch),
			RotY: stblRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "sun_key",
			Name: "Pastoral Key Light",
			X:    stblRoundF32(cx - dist*0.58),
			Y:    stblRoundF32(cy + dist*1.08),
			PosZ: stblRoundF32(cz + dist*0.60),
			RotX: -0.72,
			RotY: -0.48,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "courtyard_rim",
			Name: "Courtyard Rim Light",
			X:    stblRoundF32(cx + dist*0.78),
			Y:    stblRoundF32(cy + dist*0.50),
			PosZ: stblRoundF32(cz - dist*0.74),
			RotX: -0.35,
			RotY: 2.36,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "lantern_accent",
			Name: "Stable Lantern Accent",
			X:    stblRoundF32(cx + spanX*0.18),
			Y:    stblRoundF32(max(1.10, spanY*0.64)),
			PosZ: stblRoundF32(cz + spanZ*0.32),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     stblRoundF32(max(6.5, radius*3.5)),
			},
		},
		{
			ID:    modelID,
			Name:  "Stable " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Medieval Stable & Ranch - " + report.Type,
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
				Color:         pal.fogHex,
				Density:       fogDensity,
				MaxOpacity:    &fogMaxOp,
				HeightEnabled: true,
				HeightBase:    0,
				HeightFalloff: 0.20,
				HeightDensity: fogDensity,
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

// BuildStableSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated stable asset.
func BuildStableSceneYAML(glbRelPath string, report StableReport) ([]byte, error) {
	doc := BuildStableSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate stable scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode stable scene: %w", err)
	}
	return raw, nil
}

func stblLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(stblClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func stblRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
