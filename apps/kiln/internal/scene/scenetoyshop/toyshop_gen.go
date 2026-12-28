package scenetoyshop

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

// Supported procedural vintage wooden toyshop prop presets for BuildToyshop.
const (
	ToyshopTypeRockingHorse      = "rocking-horse"
	ToyshopTypeTrainDisplayTable = "train-display-table"
	ToyshopTypeDollhouseCabinet  = "dollhouse-cabinet"
	ToyshopTypeToySoldierShelf   = "toy-soldier-shelf"
	ToyshopTypeToymakerBench     = "toymaker-bench"
	ToyshopTypeBlockTowerBin     = "block-tower-bin"
	ToyshopTypeCarouselMusicbox  = "carousel-musicbox"
	ToyshopTypeVintageToyshop    = "vintage-toyshop"
)

// Supported material and lighting styles for BuildToyshop.
const (
	ToyshopStyleNurembergOak   = "nuremberg-oak"
	ToyshopStylePastelNursery  = "pastel-nursery"
	ToyshopStyleCrimsonHoliday = "crimson-holiday"
	ToyshopStyleNordicBirch    = "nordic-birch"
)

// Defaults for procedural vintage wooden toyshop asset generation.
const (
	DefaultToyshopType  = ToyshopTypeRockingHorse
	DefaultToyshopStyle = ToyshopStyleNurembergOak
	DefaultToyshopSeed  = int64(1)
)

// ToyshopTypes returns all 8 supported toyshop prop presets in canonical order.
func ToyshopTypes() []string {
	return []string{
		ToyshopTypeRockingHorse,
		ToyshopTypeTrainDisplayTable,
		ToyshopTypeDollhouseCabinet,
		ToyshopTypeToySoldierShelf,
		ToyshopTypeToymakerBench,
		ToyshopTypeBlockTowerBin,
		ToyshopTypeCarouselMusicbox,
		ToyshopTypeVintageToyshop,
	}
}

// ToyshopStyles returns all 4 supported toyshop styles in canonical order.
func ToyshopStyles() []string {
	return []string{
		ToyshopStyleNurembergOak,
		ToyshopStylePastelNursery,
		ToyshopStyleCrimsonHoliday,
		ToyshopStyleNordicBirch,
	}
}

// ToyshopOptions configures procedural vintage wooden toyshop prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, clean UVs,
// outward unit normals, tangents, and multi-material PBR slots.
type ToyshopOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// ToyshopReport summarizes a generated procedural toyshop prop asset.
type ToyshopReport struct {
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

type tyshDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func tyshDefaultDims(preset string) (tyshDefaults, bool) {
	switch preset {
	case ToyshopTypeRockingHorse:
		return tyshDefaults{Width: 1.24, Depth: 0.48, Height: 0.96}, true
	case ToyshopTypeTrainDisplayTable:
		return tyshDefaults{Width: 2.10, Depth: 1.32, Height: 1.18}, true
	case ToyshopTypeDollhouseCabinet:
		return tyshDefaults{Width: 1.36, Depth: 0.56, Height: 1.98}, true
	case ToyshopTypeToySoldierShelf:
		return tyshDefaults{Width: 1.48, Depth: 0.44, Height: 1.92}, true
	case ToyshopTypeToymakerBench:
		return tyshDefaults{Width: 1.88, Depth: 0.84, Height: 1.48}, true
	case ToyshopTypeBlockTowerBin:
		return tyshDefaults{Width: 0.96, Depth: 0.72, Height: 1.16}, true
	case ToyshopTypeCarouselMusicbox:
		return tyshDefaults{Width: 0.68, Depth: 0.68, Height: 0.92}, true
	case ToyshopTypeVintageToyshop:
		return tyshDefaults{Width: 7.40, Depth: 5.80, Height: 3.30}, true
	default:
		return tyshDefaults{}, false
	}
}

type tyshStyleSpec struct {
	oakRGB        [3]float32
	oakRough      float32
	beechRGB      [3]float32
	beechRough    float32
	crimsonRGB    [3]float32
	cobaltRGB     [3]float32
	yellowRGB     [3]float32
	brassRGB      [3]float32
	brassRough    float32
	ironRGB       [3]float32
	feltRGB       [3]float32
	glassRGB      [3]float32
	ivoryRGB      [3]float32
	leatherRGB    [3]float32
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

func tyshResolveStyle(name string) (string, tyshStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultToyshopStyle
	}
	switch s {
	case ToyshopStyleNurembergOak:
		return s, tyshStyleSpec{
			oakRGB:        [3]float32{0.34, 0.21, 0.11},
			oakRough:      0.44,
			beechRGB:      [3]float32{0.76, 0.59, 0.38},
			beechRough:    0.38,
			crimsonRGB:    [3]float32{0.68, 0.11, 0.12},
			cobaltRGB:     [3]float32{0.12, 0.26, 0.56},
			yellowRGB:     [3]float32{0.92, 0.74, 0.22},
			brassRGB:      [3]float32{0.86, 0.69, 0.32},
			brassRough:    0.22,
			ironRGB:       [3]float32{0.10, 0.11, 0.13},
			feltRGB:       [3]float32{0.15, 0.38, 0.18},
			glassRGB:      [3]float32{0.82, 0.90, 0.94},
			ivoryRGB:      [3]float32{0.92, 0.88, 0.78},
			leatherRGB:    [3]float32{0.36, 0.18, 0.09},
			lampRGB:       [3]float32{1.00, 0.84, 0.52},
			lampGain:      4.2,
			skyZenith:     "#201812",
			skyHorizon:    "#4a3626",
			skyGround:     "#17110d",
			fogColor:      "#35271c",
			keyHex:        "#ffe8c2",
			fillHex:       "#ffbd6e",
			ambientHex:    "#604a36",
			keyIntensity:  2.30,
			fillIntensity: 1.15,
			ambientInt:    0.48,
			iblInt:        0.58,
			fogDensity:    0.0018,
		}, nil
	case ToyshopStylePastelNursery:
		return s, tyshStyleSpec{
			oakRGB:        [3]float32{0.72, 0.60, 0.46},
			oakRough:      0.40,
			beechRGB:      [3]float32{0.88, 0.79, 0.66},
			beechRough:    0.36,
			crimsonRGB:    [3]float32{0.86, 0.44, 0.50},
			cobaltRGB:     [3]float32{0.44, 0.66, 0.84},
			yellowRGB:     [3]float32{0.96, 0.86, 0.52},
			brassRGB:      [3]float32{0.90, 0.79, 0.52},
			brassRough:    0.20,
			ironRGB:       [3]float32{0.22, 0.24, 0.28},
			feltRGB:       [3]float32{0.46, 0.68, 0.50},
			glassRGB:      [3]float32{0.88, 0.94, 0.98},
			ivoryRGB:      [3]float32{0.96, 0.94, 0.90},
			leatherRGB:    [3]float32{0.62, 0.44, 0.30},
			lampRGB:       [3]float32{1.00, 0.92, 0.74},
			lampGain:      3.8,
			skyZenith:     "#2c2a30",
			skyHorizon:    "#5e5860",
			skyGround:     "#222024",
			fogColor:      "#48444a",
			keyHex:        "#fff6e8",
			fillHex:       "#ffd8c4",
			ambientHex:    "#766e74",
			keyIntensity:  2.40,
			fillIntensity: 1.05,
			ambientInt:    0.55,
			iblInt:        0.65,
			fogDensity:    0.0015,
		}, nil
	case ToyshopStyleCrimsonHoliday:
		return s, tyshStyleSpec{
			oakRGB:        [3]float32{0.22, 0.12, 0.07},
			oakRough:      0.38,
			beechRGB:      [3]float32{0.64, 0.45, 0.26},
			beechRough:    0.34,
			crimsonRGB:    [3]float32{0.74, 0.07, 0.10},
			cobaltRGB:     [3]float32{0.08, 0.32, 0.22},
			yellowRGB:     [3]float32{0.94, 0.72, 0.18},
			brassRGB:      [3]float32{0.92, 0.74, 0.28},
			brassRough:    0.18,
			ironRGB:       [3]float32{0.07, 0.07, 0.09},
			feltRGB:       [3]float32{0.09, 0.30, 0.15},
			glassRGB:      [3]float32{0.84, 0.90, 0.96},
			ivoryRGB:      [3]float32{0.95, 0.91, 0.82},
			leatherRGB:    [3]float32{0.28, 0.11, 0.06},
			lampRGB:       [3]float32{1.00, 0.78, 0.42},
			lampGain:      4.6,
			skyZenith:     "#140e12",
			skyHorizon:    "#38221e",
			skyGround:     "#100b0c",
			fogColor:      "#261816",
			keyHex:        "#ffdfb0",
			fillHex:       "#ff9e4a",
			ambientHex:    "#50362a",
			keyIntensity:  2.20,
			fillIntensity: 1.25,
			ambientInt:    0.42,
			iblInt:        0.54,
			fogDensity:    0.0021,
		}, nil
	case ToyshopStyleNordicBirch:
		return s, tyshStyleSpec{
			oakRGB:        [3]float32{0.62, 0.50, 0.34},
			oakRough:      0.48,
			beechRGB:      [3]float32{0.86, 0.78, 0.62},
			beechRough:    0.42,
			crimsonRGB:    [3]float32{0.66, 0.24, 0.18},
			cobaltRGB:     [3]float32{0.22, 0.36, 0.48},
			yellowRGB:     [3]float32{0.84, 0.66, 0.28},
			brassRGB:      [3]float32{0.78, 0.66, 0.38},
			brassRough:    0.28,
			ironRGB:       [3]float32{0.16, 0.18, 0.20},
			feltRGB:       [3]float32{0.28, 0.44, 0.32},
			glassRGB:      [3]float32{0.86, 0.92, 0.95},
			ivoryRGB:      [3]float32{0.93, 0.91, 0.86},
			leatherRGB:    [3]float32{0.46, 0.30, 0.18},
			lampRGB:       [3]float32{1.00, 0.89, 0.66},
			lampGain:      3.9,
			skyZenith:     "#1e242c",
			skyHorizon:    "#4a545e",
			skyGround:     "#181c20",
			fogColor:      "#363e46",
			keyHex:        "#fff4e0",
			fillHex:       "#f4c88c",
			ambientHex:    "#5e6670",
			keyIntensity:  2.35,
			fillIntensity: 1.00,
			ambientInt:    0.50,
			iblInt:        0.62,
			fogDensity:    0.0016,
		}, nil
	default:
		return "", tyshStyleSpec{}, fmt.Errorf("scene: unsupported toyshop style %q (want one of: %s)", name, strings.Join(ToyshopStyles(), ", "))
	}
}

type tyshResolvedOpts struct {
	preset  string
	style   string
	palette tyshStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims tyshDefaults
	seed    int64
}

func tyshIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func tyshResolveOptions(opts ToyshopOptions) (tyshResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultToyshopType
	}
	defs, ok := tyshDefaultDims(preset)
	if !ok {
		return tyshResolvedOpts{}, fmt.Errorf("scene: unsupported toyshop type %q (want one of: %s)", opts.Type, strings.Join(ToyshopTypes(), ", "))
	}

	styleName, pal, err := tyshResolveStyle(opts.Style)
	if err != nil {
		return tyshResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !tyshIsPosFinite(w) {
		return tyshResolvedOpts{}, fmt.Errorf("scene: toyshop width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !tyshIsPosFinite(d) {
		return tyshResolvedOpts{}, fmt.Errorf("scene: toyshop depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !tyshIsPosFinite(h) {
		return tyshResolvedOpts{}, fmt.Errorf("scene: toyshop height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultToyshopSeed
	}

	return tyshResolvedOpts{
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

// tyshRNG is a deterministic xorshift64* PRNG for toyshop prop generation.
type tyshRNG struct {
	state uint64
}

func tyshNewRNG(seed int64) *tyshRNG {
	s := uint64(seed) ^ 0x54595348544f5953
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &tyshRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *tyshRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *tyshRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *tyshRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// tyshMeshBuilder accumulates geometry for one PBR material slot.
type tyshMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type tyshBuilderSet struct {
	oak      tyshMeshBuilder
	beech    tyshMeshBuilder
	crimson  tyshMeshBuilder
	cobalt   tyshMeshBuilder
	yellow   tyshMeshBuilder
	brass    tyshMeshBuilder
	castIron tyshMeshBuilder
	feltTurf tyshMeshBuilder
	glass    tyshMeshBuilder
	ivory    tyshMeshBuilder
	leather  tyshMeshBuilder
	lampGlow tyshMeshBuilder
}

func (bs *tyshBuilderSet) AllBuilders() []*tyshMeshBuilder {
	return []*tyshMeshBuilder{
		&bs.oak,
		&bs.beech,
		&bs.crimson,
		&bs.cobalt,
		&bs.yellow,
		&bs.brass,
		&bs.castIron,
		&bs.feltTurf,
		&bs.glass,
		&bs.ivory,
		&bs.leather,
		&bs.lampGlow,
	}
}

func (bs *tyshBuilderSet) lacquerSlot(kind int) *tyshMeshBuilder {
	switch ((kind % 4) + 4) % 4 {
	case 0:
		return &bs.crimson
	case 1:
		return &bs.cobalt
	case 2:
		return &bs.yellow
	default:
		return &bs.feltTurf
	}
}

func tyshClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tyshVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func tyshVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func tyshVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func tyshVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func tyshVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func tyshVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func tyshVecNorm(a [3]float64) [3]float64 {
	l := tyshVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func tyshToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func tyshRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func tyshPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *tyshMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := tyshVecSub(c, a)
	ac := tyshVecSub(d, a)
	cr := tyshVecCross(ab, ac)
	if tyshVecLen(cr) < 1e-12 {
		return
	}
	n := tyshVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := tyshToVec3(n)
	b.Pos = append(b.Pos, tyshToVec3(a), tyshToVec3(c), tyshToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		tyshPlanarUV(a, n, uvScale),
		tyshPlanarUV(c, n, uvScale),
		tyshPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *tyshMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := tyshVecSub(c, a)
	ad := tyshVecSub(e, a)
	cr := tyshVecCross(ab, ad)
	if tyshVecLen(cr) < 1e-12 {
		cr = tyshVecCross(tyshVecSub(d, c), tyshVecSub(e, c))
		if tyshVecLen(cr) < 1e-12 {
			return
		}
	}
	n := tyshVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := tyshToVec3(n)
	b.Pos = append(b.Pos, tyshToVec3(a), tyshToVec3(c), tyshToVec3(d), tyshToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		tyshPlanarUV(a, n, uvScale),
		tyshPlanarUV(c, n, uvScale),
		tyshPlanarUV(d, n, uvScale),
		tyshPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *tyshMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *tyshMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return tyshVecAdd(center, tyshRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *tyshMeshBuilder) AddBeamBetween(a, c [3]float64, width, thickness float64) {
	dir := tyshVecSub(c, a)
	length := tyshVecLen(dir)
	if length < 1e-6 || width < 1e-6 || thickness < 1e-6 {
		return
	}
	axis := tyshVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(tyshVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := tyshVecNorm(tyshVecCross(ref, axis))
	vAxis := tyshVecNorm(tyshVecCross(axis, uAxis))

	hu, hv := width*0.5, thickness*0.5
	pt := func(base [3]float64, su, sv float64) [3]float64 {
		return tyshVecAdd(base, tyshVecAdd(tyshVecScale(uAxis, su*hu), tyshVecScale(vAxis, sv*hv)))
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

func (b *tyshMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

		n0 := tyshVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := tyshVecNorm([3]float64{c1 * nr, ny, s1 * nr})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		v0 := float32(0)
		v1 := float32(height)

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, tyshToVec3(p00), tyshToVec3(p01), tyshToVec3(p11), tyshToVec3(p10))
			b.Nrm = append(b.Nrm, tyshToVec3(n0), tyshToVec3(n0), tyshToVec3(n1), tyshToVec3(n1))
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

func (b *tyshMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	dir := tyshVecSub(c, a)
	length := tyshVecLen(dir)
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := tyshVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(tyshVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := tyshVecNorm(tyshVecCross(ref, axis))
	vAxis := tyshVecNorm(tyshVecCross(axis, uAxis))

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
		return tyshVecAdd(base, tyshVecAdd(tyshVecScale(uAxis, r*ca), tyshVecScale(vAxis, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := tyshVecAdd(tyshVecScale(uAxis, ca*nr), tyshVecScale(vAxis, sa*nr))
		return tyshVecNorm(tyshVecAdd(radial, tyshVecScale(axis, na)))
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
			b.Pos = append(b.Pos, tyshToVec3(p00), tyshToVec3(p10), tyshToVec3(p11), tyshToVec3(p01))
			b.Nrm = append(b.Nrm, tyshToVec3(n0), tyshToVec3(n1), tyshToVec3(n1), tyshToVec3(n0))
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

func (b *tyshMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return tyshVecNorm([3]float64{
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
				b.Pos = append(b.Pos, tyshToVec3(p00), tyshToVec3(p01), tyshToVec3(p11), tyshToVec3(p10))
				b.Nrm = append(b.Nrm,
					tyshToVec3(nrm(phi0, th0)),
					tyshToVec3(nrm(phi0, th1)),
					tyshToVec3(nrm(phi1, th1)),
					tyshToVec3(nrm(phi1, th0)),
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

func (b *tyshMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := tyshVecAdd(center, tyshRotEuler(lp, rx, ry, rz))
		n := tyshVecNorm(tyshRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, tyshToVec3(p00), tyshToVec3(p01), tyshToVec3(p11), tyshToVec3(p10))
			b.Nrm = append(b.Nrm, tyshToVec3(n00), tyshToVec3(n01), tyshToVec3(n11), tyshToVec3(n10))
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

func (b *tyshMeshBuilder) addGableRoof(cx, y0, cz, width, depth, ridgeH float64) {
	hw, hd := width*0.5, depth*0.5
	bl := [3]float64{cx - hw, y0, cz - hd}
	br := [3]float64{cx + hw, y0, cz - hd}
	fr := [3]float64{cx + hw, y0, cz + hd}
	fl := [3]float64{cx - hw, y0, cz + hd}
	rb := [3]float64{cx, y0 + ridgeH, cz - hd}
	rf := [3]float64{cx, y0 + ridgeH, cz + hd}

	// Left slope, right slope, front gable, back gable, bottom soffit.
	b.AddQuad(fl, rf, rb, bl, 1.0)
	b.AddQuad(br, rb, rf, fr, 1.0)
	b.AddTri(fl, fr, rf, 1.0)
	b.AddTri(br, bl, rb, 1.0)
	b.AddQuad(bl, br, fr, fl, 1.0)
}

func (b *tyshMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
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
		nn := tyshVecNorm([3]float64{
			float64(n.X) * invSX,
			float64(n.Y) * invSY,
			float64(n.Z) * invSZ,
		})
		b.Nrm[i] = tyshToVec3(nn)
	}
}

func tyshSetBoundsY(bs *tyshBuilderSet) (float64, float64) {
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

func tyshAppendBuilder(dst, src *tyshMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	base := uint32(len(dst.Pos))
	for i := range src.Pos {
		p := [3]float64{float64(src.Pos[i].X) * scale, float64(src.Pos[i].Y) * scale, float64(src.Pos[i].Z) * scale}
		rp := tyshVecAdd(offset, tyshRotEuler(p, rx, ry, rz))
		n := [3]float64{float64(src.Nrm[i].X), float64(src.Nrm[i].Y), float64(src.Nrm[i].Z)}
		rn := tyshVecNorm(tyshRotEuler(n, rx, ry, rz))
		dst.Pos = append(dst.Pos, tyshToVec3(rp))
		dst.Nrm = append(dst.Nrm, tyshToVec3(rn))
		dst.Uv = append(dst.Uv, src.Uv[i])
	}
	for _, ix := range src.Idx {
		dst.Idx = append(dst.Idx, base+ix)
	}
}

func tyshAppendSet(dst, src *tyshBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dAll := dst.AllBuilders()
	sAll := src.AllBuilders()
	for i := range dAll {
		tyshAppendBuilder(dAll[i], sAll[i], offset, rx, ry, rz, scale)
	}
}

// -----------------------------------------------------------------------------
// Reusable vintage toyshop sub-props (wind-up key, brass lamp, toy soldier,
// spinning top, wooden block, miniature carousel pony)
// -----------------------------------------------------------------------------

// tyshAddWindupKey builds a polished brass clockwork T-handle wind-up key
// pointing along direction dir (unit vector) starting from anchor.
func tyshAddWindupKey(bs *tyshBuilderSet, anchor, dir [3]float64, stemLen, bowR float64) {
	u := tyshVecNorm(dir)
	tip := tyshVecAdd(anchor, tyshVecScale(u, stemLen))
	bs.brass.AddCylinderBetween(anchor, tip, bowR*0.24, bowR*0.22, 10, true, true)
	bs.brass.AddSphere(tip, bowR*0.28, bowR*0.28, bowR*0.28, 6, 10)

	ref := [3]float64{0, 1, 0}
	if math.Abs(tyshVecDot(u, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	side := tyshVecNorm(tyshVecCross(ref, u))
	earL := tyshVecAdd(tip, tyshVecAdd(tyshVecScale(u, bowR*0.55), tyshVecScale(side, -bowR*0.92)))
	earR := tyshVecAdd(tip, tyshVecAdd(tyshVecScale(u, bowR*0.55), tyshVecScale(side, bowR*0.92)))
	bs.brass.AddCylinderBetween(tip, earL, bowR*0.18, bowR*0.28, 10, true, true)
	bs.brass.AddCylinderBetween(tip, earR, bowR*0.18, bowR*0.28, 10, true, true)
	bs.brass.AddSphere(earL, bowR*0.42, bowR*0.42, bowR*0.42, 8, 10)
	bs.brass.AddSphere(earR, bowR*0.42, bowR*0.42, bowR*0.42, 8, 10)
}

// tyshAddGooseneckLamp builds a brass toyshop task/display lamp with a curved
// stem, flared shade, and warm emissive tungsten bulb.
func tyshAddGooseneckLamp(bs *tyshBuilderSet, baseX, baseY, baseZ, aimDirX, aimDirZ, reach, height float64) {
	bs.brass.AddCylinder(baseX, baseY, baseZ, 0.056, 0.048, 0.016, 14, true, true)
	bs.brass.AddCylinder(baseX, baseY+0.016, baseZ, 0.018, 0.014, 0.022, 10, true, true)

	pts := [][3]float64{
		{baseX, baseY + 0.036, baseZ},
		{baseX - aimDirX*0.015, baseY + height*0.44, baseZ - aimDirZ*0.015},
		{baseX + aimDirX*reach*0.32, baseY + height*0.88, baseZ + aimDirZ*reach*0.32},
		{baseX + aimDirX*reach*0.78, baseY + height*0.98, baseZ + aimDirZ*reach*0.78},
		{baseX + aimDirX*reach, baseY + height*0.80, baseZ + aimDirZ*reach},
	}
	for i := 0; i < len(pts)-1; i++ {
		bs.brass.AddCylinderBetween(pts[i], pts[i+1], 0.0075, 0.0070, 10, true, true)
	}

	top := pts[len(pts)-1]
	bot := [3]float64{top[0] + aimDirX*0.030, top[1] - 0.095, top[2] + aimDirZ*0.030}
	bs.crimson.AddCylinderBetween(top, bot, 0.022, 0.064, 16, true, false)
	bs.brass.AddCylinderBetween(
		[3]float64{bot[0] - aimDirX*0.003, bot[1] + 0.008, bot[2] - aimDirZ*0.003},
		bot, 0.062, 0.066, 16, false, false,
	)
	bulb := [3]float64{
		0.45*top[0] + 0.55*bot[0],
		0.45*top[1] + 0.55*bot[1] - 0.010,
		0.45*top[2] + 0.55*bot[2],
	}
	bs.lampGlow.AddSphere(bulb, 0.026, 0.032, 0.026, 8, 12)
}

// tyshAddToySoldier builds a hand-painted wooden nutcracker / guard toy soldier
// standing flush on y0.
func tyshAddToySoldier(bs *tyshBuilderSet, cx, y0, cz, height, yaw float64, coatKind int) {
	s := height / 0.24
	rot := func(lx, ly, lz float64) [3]float64 {
		return tyshVecAdd([3]float64{cx, y0, cz}, tyshRotEuler([3]float64{lx * s, ly * s, lz * s}, 0, yaw, 0))
	}
	// Turned wooden base disc.
	bs.beech.AddCylinder(cx, y0, cz, 0.032*s, 0.028*s, 0.012*s, 12, true, true)
	// Cast-iron boots & trousers.
	for _, side := range []float64{-1, 1} {
		bs.castIron.AddCylinderBetween(rot(side*0.011, 0.012, 0), rot(side*0.011, 0.056, 0), 0.009*s, 0.008*s, 8, true, true)
		bs.ivory.AddCylinderBetween(rot(side*0.011, 0.056, 0), rot(side*0.011, 0.095, 0), 0.0085*s, 0.009*s, 8, true, true)
	}
	// Lacquered guard tunic with brass belt & gold shoulder epaulettes.
	coat := bs.crimson
	if coatKind%2 == 1 {
		coat = bs.cobalt
	}
	coat.AddCylinder(cx, y0+0.092*s, cz, 0.022*s, 0.024*s, 0.068*s, 12, true, true)
	bs.castIron.AddCylinder(cx, y0+0.112*s, cz, 0.0235*s, 0.0235*s, 0.010*s, 12, false, false)
	bs.brass.AddOrientedBox(rot(0, 0.117, 0.024), [3]float64{0.012 * s, 0.011 * s, 0.005 * s}, 0, yaw, 0)
	// Arms & brass epaulettes.
	for _, side := range []float64{-1, 1} {
		coat.AddCylinderBetween(rot(side*0.027, 0.154, 0), rot(side*0.029, 0.104, 0.006), 0.007*s, 0.006*s, 8, true, true)
		bs.brass.AddSphere(rot(side*0.026, 0.158, 0), 0.009*s, 0.006*s, 0.009*s, 6, 8)
		bs.ivory.AddSphere(rot(side*0.029, 0.100, 0.008), 0.006*s, 0.006*s, 0.006*s, 6, 8)
	}
	// Painted ivory head & tall black shako busby hat with brass chinstrap & plume.
	bs.ivory.AddSphere(rot(0, 0.178, 0), 0.018*s, 0.020*s, 0.018*s, 8, 12)
	bs.castIron.AddCylinder(cx, y0+0.192*s, cz, 0.019*s, 0.022*s, 0.048*s, 12, true, true)
	bs.brass.AddCylinder(cx, y0+0.194*s, cz, 0.020*s, 0.020*s, 0.005*s, 12, false, false)
	bs.yellow.AddSphere(rot(0, 0.240, 0.012), 0.006*s, 0.010*s, 0.006*s, 6, 8)
}

// tyshAddSpinningTop builds a turned wooden toy spinning top resting on y0.
func tyshAddSpinningTop(bs *tyshBuilderSet, cx, y0, cz, radius float64, colorKind int) {
	// Brass spinning tip.
	bs.brass.AddCylinder(cx, y0, cz, 0.002, radius*0.24, radius*0.34, 10, true, false)
	// Lower tapered body.
	bs.beech.AddCylinder(cx, y0+radius*0.34, cz, radius*0.24, radius, radius*0.62, 14, false, false)
	// Painted lacquer stripe & upper shoulder.
	bs.lacquerSlot(colorKind).AddCylinder(cx, y0+radius*0.96, cz, radius, radius*0.86, radius*0.26, 14, false, true)
	// Turned spindle handle.
	bs.beech.AddCylinder(cx, y0+radius*1.22, cz, radius*0.18, radius*0.15, radius*0.52, 10, false, true)
	bs.brass.AddSphere([3]float64{cx, y0 + radius*1.76, cz}, radius*0.17, radius*0.17, radius*0.17, 6, 8)
}

// tyshAddToyBlock builds a chamfered-style wooden alphabet/building block with
// a raised painted lacquer face panel.
func tyshAddToyBlock(bs *tyshBuilderSet, center [3]float64, size float64, rx, ry, rz float64, colorKind int) {
	bs.beech.AddOrientedBox(center, [3]float64{size, size, size}, rx, ry, rz)
	bs.lacquerSlot(colorKind).AddOrientedBox(center, [3]float64{size * 0.72, size * 1.03, size * 0.72}, rx, ry, rz)
	bs.ivory.AddOrientedBox(center, [3]float64{size * 1.03, size * 0.68, size * 0.68}, rx, ry, rz)
}

// -----------------------------------------------------------------------------
// BuildToyshop main entry point
// -----------------------------------------------------------------------------

// BuildToyshop generates a deterministic procedural vintage wooden toyshop prop
// asset aligned flush to y = 0 with clean UVs, outward unit normals, tangents,
// and multi-material PBR slots.
func BuildToyshop(opts ToyshopOptions) (*scenemodel.Built, ToyshopReport, error) {
	norm, err := tyshResolveOptions(opts)
	if err != nil {
		return nil, ToyshopReport{}, err
	}

	rng := tyshNewRNG(norm.seed)
	var bs tyshBuilderSet

	switch norm.preset {
	case ToyshopTypeRockingHorse:
		tyshBuildRockingHorse(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ToyshopTypeTrainDisplayTable:
		tyshBuildTrainDisplayTable(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ToyshopTypeDollhouseCabinet:
		tyshBuildDollhouseCabinet(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ToyshopTypeToySoldierShelf:
		tyshBuildToySoldierShelf(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ToyshopTypeToymakerBench:
		tyshBuildToymakerBench(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ToyshopTypeBlockTowerBin:
		tyshBuildBlockTowerBin(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ToyshopTypeCarouselMusicbox:
		tyshBuildCarouselMusicbox(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ToyshopTypeVintageToyshop:
		tyshBuildVintageToyshop(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := tyshSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type tyshSlot struct {
		name        string
		builder     *tyshMeshBuilder
		color       math3d.Vec4
		roughness   float32
		metallic    float32
		emissive    math3d.Vec3
		alphaMode   render3d.AlphaMode
		doubleSided bool
	}

	slots := []tyshSlot{
		{
			name:      "warm_oak",
			builder:   &bs.oak,
			color:     math3d.Vec4{X: pal.oakRGB[0], Y: pal.oakRGB[1], Z: pal.oakRGB[2], W: 1.0},
			roughness: pal.oakRough,
			metallic:  0.02,
		},
		{
			name:      "turned_beechwood",
			builder:   &bs.beech,
			color:     math3d.Vec4{X: pal.beechRGB[0], Y: pal.beechRGB[1], Z: pal.beechRGB[2], W: 1.0},
			roughness: pal.beechRough,
			metallic:  0.01,
		},
		{
			name:      "crimson_lacquer",
			builder:   &bs.crimson,
			color:     math3d.Vec4{X: pal.crimsonRGB[0], Y: pal.crimsonRGB[1], Z: pal.crimsonRGB[2], W: 1.0},
			roughness: 0.18,
			metallic:  0.04,
		},
		{
			name:      "cobalt_lacquer",
			builder:   &bs.cobalt,
			color:     math3d.Vec4{X: pal.cobaltRGB[0], Y: pal.cobaltRGB[1], Z: pal.cobaltRGB[2], W: 1.0},
			roughness: 0.18,
			metallic:  0.04,
		},
		{
			name:      "butter_yellow_lacquer",
			builder:   &bs.yellow,
			color:     math3d.Vec4{X: pal.yellowRGB[0], Y: pal.yellowRGB[1], Z: pal.yellowRGB[2], W: 1.0},
			roughness: 0.20,
			metallic:  0.04,
		},
		{
			name:      "polished_brass",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: pal.brassRough,
			metallic:  0.94,
		},
		{
			name:      "painted_cast_iron",
			builder:   &bs.castIron,
			color:     math3d.Vec4{X: pal.ironRGB[0], Y: pal.ironRGB[1], Z: pal.ironRGB[2], W: 1.0},
			roughness: 0.34,
			metallic:  0.84,
		},
		{
			name:      "felt_green_turf",
			builder:   &bs.feltTurf,
			color:     math3d.Vec4{X: pal.feltRGB[0], Y: pal.feltRGB[1], Z: pal.feltRGB[2], W: 1.0},
			roughness: 0.88,
			metallic:  0.00,
		},
		{
			name:        "display_glass",
			builder:     &bs.glass,
			color:       math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.28},
			roughness:   0.06,
			metallic:    0.04,
			alphaMode:   render3d.AlphaBlend,
			doubleSided: true,
		},
		{
			name:      "porcelain_ivory",
			builder:   &bs.ivory,
			color:     math3d.Vec4{X: pal.ivoryRGB[0], Y: pal.ivoryRGB[1], Z: pal.ivoryRGB[2], W: 1.0},
			roughness: 0.32,
			metallic:  0.02,
		},
		{
			name:      "saddle_leather",
			builder:   &bs.leather,
			color:     math3d.Vec4{X: pal.leatherRGB[0], Y: pal.leatherRGB[1], Z: pal.leatherRGB[2], W: 1.0},
			roughness: 0.62,
			metallic:  0.02,
		},
		{
			name:      "warm_shop_lamp",
			builder:   &bs.lampGlow,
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
			return nil, ToyshopReport{}, fmt.Errorf("scene: toyshop %s %s tangents: %w", norm.preset, sl.name, err)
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
			AlphaMode:   sl.alphaMode,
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
		return nil, ToyshopReport{}, fmt.Errorf("scene: toyshop %q produced no geometry", norm.preset)
	}

	nodeName := "toyshop_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, ToyshopReport{}, err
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

	report := ToyshopReport{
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
// 1. Rocking Horse (rocking-horse)
// -----------------------------------------------------------------------------

func tyshBuildRockingHorse(bs *tyshBuilderSet, w, d, h float64, rng *tyshRNG) {
	hw := w * 0.5
	rockerZ := d * 0.34
	rockerSegs := 14
	rockerY := func(x float64) float64 {
		t := x / hw
		return 0.032 + 0.145*t*t
	}

	// Twin laminated warm oak bow rockers with crimson pinstripe accent & brass tip caps.
	for _, side := range []float64{-1, 1} {
		rz := side * rockerZ
		for i := range rockerSegs {
			x0 := -hw + float64(i)*w/float64(rockerSegs)
			x1 := -hw + float64(i+1)*w/float64(rockerSegs)
			p0 := [3]float64{x0, rockerY(x0), rz}
			p1 := [3]float64{x1, rockerY(x1), rz}
			bs.oak.AddBeamBetween(p0, p1, 0.036, 0.056)
			if i%2 == 1 {
				bs.crimson.AddBeamBetween(
					[3]float64{x0, rockerY(x0) + 0.008, rz + side*0.019},
					[3]float64{x1, rockerY(x1) + 0.008, rz + side*0.019},
					0.006, 0.014,
				)
			}
		}
		// Brass tip ferrules on front & rear rocker tips.
		for _, sx := range []float64{-1, 1} {
			bs.brass.AddSphere([3]float64{sx * hw, rockerY(sx * hw), rz}, 0.022, 0.026, 0.024, 6, 10)
		}
	}

	// Front, mid, and rear turned beechwood cross stretchers joining the rockers.
	for _, sx := range []float64{-hw * 0.68, 0, hw * 0.68} {
		y := rockerY(sx) + 0.010
		bs.beech.AddCylinderBetween([3]float64{sx, y, -rockerZ}, [3]float64{sx, y, rockerZ}, 0.018, 0.018, 12, true, true)
		bs.brass.AddSphere([3]float64{sx, y, -rockerZ - 0.020}, 0.014, 0.014, 0.010, 6, 8)
		bs.brass.AddSphere([3]float64{sx, y, rockerZ + 0.020}, 0.014, 0.014, 0.010, 6, 8)
	}

	// Sculpted dappled beechwood horse torso (barrel, chest, and rump).
	bodyY := h * 0.56
	bs.beech.AddSphere([3]float64{0, bodyY, 0}, 0.28, 0.135, 0.125, 10, 16)
	bs.beech.AddSphere([3]float64{0.18, bodyY + 0.025, 0}, 0.14, 0.125, 0.115, 8, 12)
	bs.beech.AddSphere([3]float64{-0.20, bodyY + 0.015, 0}, 0.145, 0.130, 0.120, 8, 12)

	// Four splayed turned wooden legs with dark painted hooves bolted to the rockers.
	legDefs := [][2][3]float64{
		{{0.18, bodyY - 0.04, 0.085}, {0.36, rockerY(0.36) + 0.02, rockerZ * 0.88}},
		{{0.18, bodyY - 0.04, -0.085}, {0.36, rockerY(0.36) + 0.02, -rockerZ * 0.88}},
		{{-0.20, bodyY - 0.04, 0.085}, {-0.38, rockerY(-0.38) + 0.02, rockerZ * 0.88}},
		{{-0.20, bodyY - 0.04, -0.085}, {-0.38, rockerY(-0.38) + 0.02, -rockerZ * 0.88}},
	}
	for _, ld := range legDefs {
		knee := [3]float64{
			0.55*ld[0][0] + 0.45*ld[1][0],
			0.55*ld[0][1] + 0.45*ld[1][1] + 0.015,
			0.55*ld[0][2] + 0.45*ld[1][2],
		}
		bs.beech.AddCylinderBetween(ld[0], knee, 0.042, 0.030, 12, true, true)
		bs.beech.AddCylinderBetween(knee, ld[1], 0.029, 0.024, 12, true, true)
		// Hoof cap & brass rocker bolt.
		hoofTop := [3]float64{
			0.18*knee[0] + 0.82*ld[1][0],
			0.18*knee[1] + 0.82*ld[1][1],
			0.18*knee[2] + 0.82*ld[1][2],
		}
		bs.castIron.AddCylinderBetween(hoofTop, ld[1], 0.026, 0.032, 12, true, true)
	}

	// Arched neck, sculpted head, tapered muzzle, ears, and porcelain eyes.
	neckBase := [3]float64{0.22, bodyY + 0.05, 0}
	neckTop := [3]float64{0.35, h - 0.14, 0}
	bs.beech.AddCylinderBetween(neckBase, neckTop, 0.088, 0.062, 14, true, true)
	bs.beech.AddSphere(neckTop, 0.082, 0.072, 0.062, 8, 12)
	muzzleTip := [3]float64{0.51, h - 0.24, 0}
	bs.beech.AddCylinderBetween(neckTop, muzzleTip, 0.062, 0.038, 12, true, true)
	bs.beech.AddSphere(muzzleTip, 0.040, 0.036, 0.036, 6, 10)
	// Pointed ears & ivory/iron eyes.
	for _, side := range []float64{-1, 1} {
		bs.beech.AddCylinderBetween(
			[3]float64{0.33, h - 0.09, side * 0.042},
			[3]float64{0.31, h - 0.01, side * 0.054},
			0.020, 0.004, 8, true, true,
		)
		bs.ivory.AddSphere([3]float64{0.39, h - 0.135, side * 0.056}, 0.013, 0.013, 0.008, 6, 8)
		bs.castIron.AddSphere([3]float64{0.394, h - 0.135, side * 0.062}, 0.007, 0.007, 0.005, 6, 8)
	}

	// Carved flowing crest mane & tail in warm oak.
	for i := range 5 {
		t := float64(i) / 4.0
		mx := 0.19 + t*0.13
		my := bodyY + 0.11 + t*(h-0.21-bodyY)
		bs.oak.AddOrientedBox([3]float64{mx - 0.03, my, 0}, [3]float64{0.075, 0.042, 0.032}, 0, 0, -0.55+rng.RangeF(-0.06, 0.06))
	}
	bs.oak.AddCylinderBetween([3]float64{-0.32, bodyY + 0.04, 0}, [3]float64{-0.46, bodyY - 0.12, 0}, 0.034, 0.048, 10, true, true)
	bs.oak.AddCylinderBetween([3]float64{-0.46, bodyY - 0.12, 0}, [3]float64{-0.49, bodyY - 0.25, 0}, 0.046, 0.018, 10, true, true)

	// Turned beechwood handlebar grip protruding from both sides of the neck.
	bs.beech.AddCylinderBetween([3]float64{0.31, h - 0.22, -0.17}, [3]float64{0.31, h - 0.22, 0.17}, 0.014, 0.014, 12, true, true)
	bs.brass.AddSphere([3]float64{0.31, h - 0.22, -0.175}, 0.018, 0.018, 0.018, 6, 8)
	bs.brass.AddSphere([3]float64{0.31, h - 0.22, 0.175}, 0.018, 0.018, 0.018, 6, 8)

	// Crimson saddlecloth blanket, stitched leather saddle, brass stirrups & leather bridle.
	bs.crimson.AddOrientedBox([3]float64{-0.01, bodyY + 0.115, 0}, [3]float64{0.25, 0.030, 0.26}, 0, 0, 0)
	bs.yellow.AddOrientedBox([3]float64{-0.01, bodyY + 0.112, 0}, [3]float64{0.26, 0.012, 0.27}, 0, 0, 0)
	bs.leather.AddSphere([3]float64{-0.01, bodyY + 0.135, 0}, 0.105, 0.038, 0.115, 8, 12)
	bs.leather.AddSphere([3]float64{-0.10, bodyY + 0.160, 0}, 0.036, 0.032, 0.092, 6, 10)
	bs.leather.AddSphere([3]float64{0.08, bodyY + 0.155, 0}, 0.034, 0.028, 0.082, 6, 10)
	// Stirrup straps & brass stirrup rings.
	for _, side := range []float64{-1, 1} {
		bs.leather.AddBeamBetween([3]float64{0.0, bodyY + 0.11, side * 0.13}, [3]float64{0.0, bodyY - 0.11, side * 0.14}, 0.018, 0.008)
		bs.brass.AddTorus([3]float64{0.0, bodyY - 0.135, side * 0.14}, 0.026, 0.005, 12, 6, 0, math.Pi*0.5, 0)
		// Leather reins from muzzle bit to saddle pommel.
		bs.brass.AddSphere([3]float64{0.48, h - 0.23, side * 0.044}, 0.012, 0.012, 0.012, 6, 8)
		bs.leather.AddBeamBetween([3]float64{0.48, h - 0.23, side * 0.046}, [3]float64{0.12, bodyY + 0.16, side * 0.075}, 0.010, 0.006)
	}

	// Small brass shop display lantern clipped to the front rocker stretcher.
	lX := hw * 0.68
	lY := rockerY(lX) + 0.024
	bs.brass.AddCylinder(lX, lY, 0, 0.026, 0.022, 0.014, 12, true, true)
	bs.brass.AddCylinder(lX, lY+0.014, 0, 0.020, 0.026, 0.052, 12, false, true)
	bs.lampGlow.AddSphere([3]float64{lX, lY + 0.040, 0}, 0.018, 0.020, 0.018, 8, 10)
}

// -----------------------------------------------------------------------------
// 2. Train Display Table (train-display-table)
// -----------------------------------------------------------------------------

func tyshBuildTrainDisplayTable(bs *tyshBuilderSet, w, d, h float64, rng *tyshRNG) {
	hw, hd := w*0.5, d*0.5
	tableY := 0.78
	railTopY := tableY + 0.065

	// Heavy warm oak perimeter apron & 4 turned beechwood/oak legs.
	bs.oak.AddBox(-hw, tableY-0.08, -hd, hw, tableY, hd)
	legInsetX, legInsetZ := hw-0.11, hd-0.11
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx, lz := sx*legInsetX, sz*legInsetZ
			bs.oak.AddCylinder(lx, 0, lz, 0.036, 0.048, tableY-0.08, 12, true, true)
			bs.brass.AddCylinder(lx, 0, lz, 0.040, 0.038, 0.045, 12, true, true)
		}
	}

	// Lower oak storage shelf with stacked wooden track boxes.
	shelfY := 0.22
	bs.oak.AddBox(-legInsetX+0.02, shelfY-0.026, -legInsetZ+0.02, legInsetX-0.02, shelfY, legInsetZ-0.02)
	bs.beech.AddBox(-0.62, shelfY, -0.26, -0.14, shelfY+0.16, 0.22)
	bs.crimson.AddBox(-0.64, shelfY+0.15, -0.28, -0.12, shelfY+0.19, 0.24)
	bs.beech.AddBox(0.18, shelfY, -0.24, 0.64, shelfY+0.14, 0.24)
	bs.cobalt.AddBox(0.16, shelfY+0.13, -0.26, 0.66, shelfY+0.17, 0.26)

	// Raised oak edge-guard rail framing the felt-green turf playfield.
	railT := 0.045
	bs.oak.AddBox(-hw, tableY, -hd, hw, railTopY, -hd+railT)
	bs.oak.AddBox(-hw, tableY, hd-railT, hw, railTopY, hd)
	bs.oak.AddBox(-hw, tableY, -hd+railT, -hw+railT, railTopY, hd-railT)
	bs.oak.AddBox(hw-railT, tableY, -hd+railT, hw, railTopY, hd-railT)
	// Brass corner reinforcement brackets.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.brass.AddBox(sx*(hw-0.055)-0.01, railTopY-0.012, sz*(hd-0.055)-0.01, sx*(hw-0.055)+0.06, railTopY+0.006, sz*(hd-0.055)+0.06)
		}
	}

	// Felt green train-table turf surface.
	turfY := tableY + 0.012
	bs.feltTurf.AddBox(-hw+railT, tableY, -hd+railT, hw-railT, turfY, hd-railT)

	// Oval cast-iron model railway track loop with beechwood sleeper ties.
	rxTrack := hw - 0.24
	rzTrack := hd - 0.22
	trackSegs := 44
	gauge := 0.056
	trackPt := func(ang, rOff float64) [3]float64 {
		return [3]float64{
			math.Cos(ang) * (rxTrack + rOff),
			turfY + 0.010,
			math.Sin(ang) * (rzTrack + rOff),
		}
	}
	for i := range trackSegs {
		a0 := 2.0 * math.Pi * float64(i) / float64(trackSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(trackSegs)
		bs.castIron.AddBeamBetween(trackPt(a0, -gauge*0.5), trackPt(a1, -gauge*0.5), 0.008, 0.010)
		bs.castIron.AddBeamBetween(trackPt(a0, gauge*0.5), trackPt(a1, gauge*0.5), 0.008, 0.010)
		// Wooden sleeper tie across both rails.
		tIn := trackPt(a0, -gauge*0.85)
		tOut := trackPt(a0, gauge*0.85)
		tIn[1] = turfY + 0.004
		tOut[1] = turfY + 0.004
		bs.beech.AddBeamBetween(tIn, tOut, 0.018, 0.008)
	}

	// Scenic felt-green miniature tunnel hill & alpine station inside the track oval.
	bs.feltTurf.AddSphere([3]float64{-0.36, turfY, -0.14}, 0.34, 0.20, 0.26, 8, 14)
	bs.ivory.AddBox(-0.46, turfY, -0.38, -0.26, turfY+0.13, -0.34)
	// Miniature alpine wooden station house with crimson gable roof.
	bs.ivory.AddBox(0.18, turfY, -0.18, 0.48, turfY+0.14, 0.04)
	bs.crimson.addGableRoof(0.33, turfY+0.14, -0.07, 0.34, 0.26, 0.09)
	bs.lampGlow.AddBox(0.24, turfY+0.04, 0.04, 0.30, turfY+0.10, 0.046)
	bs.lampGlow.AddBox(0.36, turfY+0.04, 0.04, 0.42, turfY+0.10, 0.046)
	// Turned wooden miniature pine trees.
	treeCoords := [][2]float64{{-0.12, 0.14}, {0.04, -0.20}, {0.52, 0.12}, {-0.54, 0.16}, {0.12, 0.22}}
	for _, tc := range treeCoords {
		th := 0.13 + rng.RangeF(0, 0.05)
		bs.oak.AddCylinder(tc[0], turfY, tc[1], 0.012, 0.010, 0.036, 8, true, true)
		bs.feltTurf.AddCylinder(tc[0], turfY+0.032, tc[1], 0.052, 0.006, th, 10, true, false)
	}

	// Cast-iron vintage steam locomotive + cobalt tender + yellow passenger coach along front track.
	trainAngles := []float64{math.Pi * 0.46, math.Pi * 0.60, math.Pi * 0.74}
	for idx, ang := range trainAngles {
		cx := math.Cos(ang) * rxTrack
		cz := math.Sin(ang) * rzTrack
		tx := -math.Sin(ang) * rxTrack
		tz := math.Cos(ang) * rzTrack
		yaw := math.Atan2(tx, tz)
		carY := turfY + 0.022

		if idx == 0 {
			// Dark painted cast-iron locomotive boiler, cab, smokestack, brass dome & headlamp.
			bs.castIron.AddOrientedBox([3]float64{cx, carY + 0.020, cz}, [3]float64{0.076, 0.024, 0.21}, 0, yaw, 0)
			fwd := [3]float64{math.Sin(yaw), 0, math.Cos(yaw)}
			bA := tyshVecAdd([3]float64{cx, carY + 0.064, cz}, tyshVecScale(fwd, -0.02))
			bB := tyshVecAdd([3]float64{cx, carY + 0.064, cz}, tyshVecScale(fwd, 0.09))
			bs.castIron.AddCylinderBetween(bA, bB, 0.036, 0.036, 14, true, true)
			// Smokestack & polished brass steam dome.
			stackP := tyshVecAdd([3]float64{cx, carY + 0.095, cz}, tyshVecScale(fwd, 0.065))
			bs.castIron.AddCylinder(stackP[0], stackP[1], stackP[2], 0.012, 0.018, 0.052, 10, true, true)
			domeP := tyshVecAdd([3]float64{cx, carY + 0.095, cz}, tyshVecScale(fwd, 0.015))
			bs.brass.AddSphere(domeP, 0.020, 0.022, 0.020, 8, 10)
			// Locomotive cab with crimson roof.
			cabP := tyshVecAdd([3]float64{cx, carY + 0.072, cz}, tyshVecScale(fwd, -0.062))
			bs.castIron.AddOrientedBox(cabP, [3]float64{0.078, 0.088, 0.072}, 0, yaw, 0)
			roofP := tyshVecAdd([3]float64{cx, carY + 0.120, cz}, tyshVecScale(fwd, -0.062))
			bs.crimson.AddOrientedBox(roofP, [3]float64{0.086, 0.014, 0.082}, 0, yaw, 0)
			// Warm glowing brass locomotive headlamp.
			lampP := tyshVecAdd([3]float64{cx, carY + 0.082, cz}, tyshVecScale(fwd, 0.096))
			bs.brass.AddSphere(lampP, 0.014, 0.014, 0.014, 6, 8)
			bs.lampGlow.AddSphere(tyshVecAdd(lampP, tyshVecScale(fwd, 0.008)), 0.011, 0.011, 0.011, 6, 8)
		} else if idx == 1 {
			// Cobalt coal tender car.
			bs.castIron.AddOrientedBox([3]float64{cx, carY + 0.016, cz}, [3]float64{0.072, 0.018, 0.14}, 0, yaw, 0)
			bs.cobalt.AddOrientedBox([3]float64{cx, carY + 0.050, cz}, [3]float64{0.070, 0.056, 0.125}, 0, yaw, 0)
			bs.castIron.AddSphere([3]float64{cx, carY + 0.076, cz}, 0.028, 0.016, 0.048, 6, 8)
		} else {
			// Butter-yellow vintage passenger coach with crimson roof & ivory windows.
			bs.castIron.AddOrientedBox([3]float64{cx, carY + 0.016, cz}, [3]float64{0.074, 0.018, 0.165}, 0, yaw, 0)
			bs.yellow.AddOrientedBox([3]float64{cx, carY + 0.058, cz}, [3]float64{0.072, 0.068, 0.155}, 0, yaw, 0)
			bs.crimson.AddOrientedBox([3]float64{cx, carY + 0.098, cz}, [3]float64{0.080, 0.014, 0.168}, 0, yaw, 0)
		}
		// Flanged brass/iron wheels under each car.
		for _, wOff := range []float64{-0.042, 0.042} {
			fwd := [3]float64{math.Sin(yaw), 0, math.Cos(yaw)}
			side := [3]float64{math.Cos(yaw), 0, -math.Sin(yaw)}
			wc := tyshVecAdd([3]float64{cx, carY + 0.008, cz}, tyshVecScale(fwd, wOff))
			wL := tyshVecAdd(wc, tyshVecScale(side, -0.036))
			wR := tyshVecAdd(wc, tyshVecScale(side, 0.036))
			bs.brass.AddCylinderBetween(wL, wR, 0.014, 0.014, 10, true, true)
		}
	}

	// Overhead brass gallery lamp arch spanning the rear edge of the train table.
	archY := h - 0.04
	for _, sx := range []float64{-1, 1} {
		bs.brass.AddCylinder(sx*(hw-0.08), railTopY, -hd+0.06, 0.012, 0.012, archY-railTopY, 10, true, true)
	}
	bs.brass.AddCylinderBetween([3]float64{-hw + 0.08, archY, -hd + 0.06}, [3]float64{hw - 0.08, archY, -hd + 0.06}, 0.012, 0.012, 10, true, true)
	for _, lx := range []float64{-0.48, 0.48} {
		bs.brass.AddCylinderBetween([3]float64{lx, archY, -hd + 0.06}, [3]float64{lx, archY - 0.03, -hd + 0.24}, 0.009, 0.009, 8, true, true)
		bs.crimson.AddCylinder(lx, archY-0.085, -hd+0.24, 0.064, 0.022, 0.056, 14, false, true)
		bs.lampGlow.AddSphere([3]float64{lx, archY - 0.082, -hd + 0.24}, 0.026, 0.026, 0.026, 8, 10)
	}
}

// -----------------------------------------------------------------------------
// 3. Dollhouse Cabinet (dollhouse-cabinet)
// -----------------------------------------------------------------------------

func tyshBuildDollhouseCabinet(bs *tyshBuilderSet, w, d, h float64, rng *tyshRNG) {
	hw, hd := w*0.5, d*0.5
	footH := 0.08
	baseH := 0.56
	crownY := h - 0.12

	// Turned oak bun feet flush on y = 0.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.oak.AddSphere([3]float64{sx * (hw - 0.08), footH * 0.5, sz * (hd - 0.08)}, 0.046, footH*0.5, 0.046, 8, 12)
		}
	}

	// Lower oak drawer base chest with two recessed paneled drawers & brass pulls.
	bs.oak.AddBox(-hw, footH, -hd, hw, baseH, hd)
	bs.oak.AddBox(-hw-0.025, baseH-0.035, -hd-0.02, hw+0.025, baseH+0.015, hd+0.025)
	for _, sx := range []float64{-1, 1} {
		dx0 := sx*0.02 + min(0.0, sx*(hw-0.08))
		dx1 := sx*0.02 + max(0.0, sx*(hw-0.08))
		bs.beech.AddBox(dx0, footH+0.08, hd-0.005, dx1, baseH-0.08, hd+0.016)
		bs.brass.AddSphere([3]float64{0.5 * (dx0 + dx1), 0.5 * (footH + baseH), hd + 0.030}, 0.016, 0.016, 0.014, 6, 10)
	}

	// Upper glazed showcase frame (back wall, side mullions, crown cornice).
	postW := 0.055
	bs.oak.AddBox(-hw, baseH, -hd, hw, crownY, -hd+0.032)
	// Four vertical corner posts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (hw - postW*0.5)
			pz := sz * (hd - postW*0.5)
			bs.oak.AddBox(px-postW*0.5, baseH, pz-postW*0.5, px+postW*0.5, crownY, pz+postW*0.5)
		}
	}
	// Stepped oak crown cornice & brass finials.
	bs.oak.AddBox(-hw-0.03, crownY, -hd-0.02, hw+0.03, h-0.04, hd+0.03)
	bs.oak.AddBox(-hw-0.05, h-0.04, -hd-0.04, hw+0.05, h, hd+0.05)
	for _, sx := range []float64{-1, 1} {
		bs.brass.AddCylinder(sx*(hw-0.06), h, hd-0.04, 0.018, 0.006, 0.048, 10, true, true)
	}

	// Translucent glass side panes & double front display cabinet doors.
	bs.glass.AddBox(-hw+0.022, baseH+0.03, -hd+0.04, -hw+0.030, crownY-0.03, hd-0.04)
	bs.glass.AddBox(hw-0.030, baseH+0.03, -hd+0.04, hw-0.022, crownY-0.03, hd-0.04)
	// Left closed glazed door & right slightly ajar glazed door.
	bs.oak.AddBox(-hw+postW, baseH+0.01, hd-0.032, -0.008, baseH+0.048, hd-0.006)
	bs.oak.AddBox(-hw+postW, crownY-0.048, hd-0.032, -0.008, crownY-0.01, hd-0.006)
	bs.oak.AddBox(-0.042, baseH+0.01, hd-0.032, -0.008, crownY-0.01, hd-0.006)
	bs.glass.AddBox(-hw+postW, baseH+0.048, hd-0.022, -0.042, crownY-0.048, hd-0.014)
	bs.brass.AddSphere([3]float64{-0.025, baseH + 0.52, hd + 0.012}, 0.012, 0.012, 0.012, 6, 8)
	// Right door slightly ajar for inviting display depth.
	bs.oak.AddOrientedBox([3]float64{hw*0.48 + 0.03, 0.5 * (baseH + crownY), hd + 0.04}, [3]float64{hw - postW, 0.038, 0.022}, 0, -0.22, 0)
	bs.glass.AddOrientedBox([3]float64{hw*0.48 + 0.03, 0.5 * (baseH + crownY), hd + 0.04}, [3]float64{hw - postW - 0.06, crownY - baseH - 0.12, 0.008}, 0, -0.22, 0)
	bs.brass.AddSphere([3]float64{0.08, baseH + 0.52, hd + 0.11}, 0.012, 0.012, 0.012, 6, 8)

	// 3-story Victorian miniature dollhouse standing inside the glazed cabinet!
	dhY := baseH + 0.025
	dhW := w - 0.34
	dhD := d - 0.16
	dhH := 0.82
	// Felt-green miniature lawn plinth.
	bs.feltTurf.AddBox(-dhW*0.58, baseH+0.015, -dhD*0.58, dhW*0.58, dhY, dhD*0.58)
	// Ivory dollhouse main facade & side walls.
	bs.ivory.AddBox(-dhW*0.5, dhY, -dhD*0.5, dhW*0.5, dhY+dhH, dhD*0.5)
	// Horizontal wooden floor bands dividing the 3 stories.
	for _, fFrac := range []float64{0.34, 0.68} {
		fy := dhY + dhH*fFrac
		bs.beech.AddBox(-dhW*0.51, fy-0.012, -dhD*0.51, dhW*0.51, fy+0.012, dhD*0.51)
	}
	// Crimson gabled Victorian roof with brick chimney & center dormer.
	bs.crimson.addGableRoof(0, dhY+dhH, 0, dhW+0.08, dhD+0.08, 0.28)
	bs.oak.AddBox(dhW*0.24, dhY+dhH+0.10, -0.06, dhW*0.36, dhY+dhH+0.34, 0.06)
	bs.ivory.AddBox(-0.10, dhY+dhH+0.04, dhD*0.18, 0.10, dhY+dhH+0.18, dhD*0.48)
	bs.crimson.addGableRoof(0, dhY+dhH+0.18, dhD*0.33, 0.24, 0.32, 0.08)

	// Front portico door, warm glowing miniature windows & cobalt shutters.
	bs.cobalt.AddBox(-0.07, dhY, dhD*0.5, 0.07, dhY+0.20, dhD*0.5+0.014)
	bs.brass.AddSphere([3]float64{0.042, dhY + 0.095, dhD*0.5 + 0.018}, 0.008, 0.008, 0.008, 6, 8)
	winRows := []float64{dhY + 0.12, dhY + 0.40, dhY + 0.66}
	winCols := []float64{-dhW * 0.30, 0, dhW * 0.30}
	for rIdx, wy := range winRows {
		for cIdx, wx := range winCols {
			if rIdx == 0 && cIdx == 1 {
				continue
			}
			bs.lampGlow.AddBox(wx-0.048, wy-0.055, dhD*0.5, wx+0.048, wy+0.055, dhD*0.5+0.010)
			bs.cobalt.AddBox(wx-0.082, wy-0.058, dhD*0.5, wx-0.050, wy+0.058, dhD*0.5+0.012)
			bs.cobalt.AddBox(wx+0.050, wy-0.058, dhD*0.5, wx+0.082, wy+0.058, dhD*0.5+0.012)
		}
	}

	// Recessed warm emissive interior showcase lights under the cabinet ceiling.
	for _, lx := range []float64{-hw * 0.42, hw * 0.42} {
		bs.brass.AddCylinder(lx, crownY-0.024, 0.06, 0.028, 0.024, 0.024, 12, true, true)
		bs.lampGlow.AddSphere([3]float64{lx + rng.RangeF(-0.005, 0.005), crownY - 0.032, 0.06}, 0.020, 0.016, 0.020, 8, 10)
	}
}

// -----------------------------------------------------------------------------
// 4. Toy Soldier Shelf (toy-soldier-shelf)
// -----------------------------------------------------------------------------

func tyshBuildToySoldierShelf(bs *tyshBuilderSet, w, d, h float64, rng *tyshRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := 0.10
	cupboardH := 0.54
	crownY := h - 0.14

	// Warm oak bookcase carcass: plinth, wainscot base cupboard, side pilasters, back panel.
	bs.oak.AddBox(-hw, 0, -hd, hw, plinthH, hd)
	bs.oak.AddBox(-hw, plinthH, -hd, hw, cupboardH, hd)
	bs.oak.AddBox(-hw, cupboardH, -hd, hw, crownY, -hd+0.028)
	bs.oak.AddBox(-hw, cupboardH, -hd, -hw+0.048, crownY, hd)
	bs.oak.AddBox(hw-0.048, cupboardH, -hd, hw, crownY, hd)

	// Wainscot cupboard doors with brass knobs.
	for _, sx := range []float64{-1, 1} {
		dx0 := sx*0.02 + min(0.0, sx*(hw-0.08))
		dx1 := sx*0.02 + max(0.0, sx*(hw-0.08))
		bs.beech.AddBox(dx0, plinthH+0.05, hd-0.004, dx1, cupboardH-0.05, hd+0.014)
		bs.brass.AddSphere([3]float64{sx * 0.07, 0.5 * (plinthH + cupboardH), hd + 0.026}, 0.015, 0.015, 0.013, 6, 8)
	}

	// Ornate crown valance header with painted crimson & butter-yellow accent frieze.
	bs.oak.AddBox(-hw-0.03, crownY, -hd-0.01, hw+0.03, h, hd+0.04)
	bs.crimson.AddBox(-hw+0.08, crownY+0.025, hd+0.038, hw-0.08, h-0.035, hd+0.050)
	bs.yellow.AddBox(-hw+0.12, crownY+0.045, hd+0.050, hw-0.12, h-0.055, hd+0.056)

	// 4 tiered display shelves populated with nutcracker toy soldiers, tops & pull-toys.
	shelfYs := []float64{cupboardH + 0.02, cupboardH + 0.34, cupboardH + 0.66, cupboardH + 0.98}
	for sIdx, sy := range shelfYs {
		if sIdx > 0 {
			bs.oak.AddBox(-hw+0.045, sy-0.024, -hd+0.028, hw-0.045, sy, hd-0.015)
		}
		if sIdx == 0 || sIdx == 2 {
			// Ranks of hand-painted wooden toy soldiers at attention.
			count := 7
			span := w - 0.28
			for i := range count {
				sx := -span*0.5 + float64(i)*span/float64(count-1)
				sh := 0.22 + rng.RangeF(-0.01, 0.02)
				tyshAddToySoldier(bs, sx, sy, 0.02+rng.RangeF(-0.02, 0.02), sh, rng.RangeF(-0.08, 0.08), i+sIdx)
			}
		} else if sIdx == 1 {
			// Row of turned spinning tops & colorful wooden toy blocks.
			for i := range 5 {
				sx := -0.46 + float64(i)*0.23
				tyshAddSpinningTop(bs, sx, sy, 0.02, 0.052+rng.RangeF(-0.005, 0.006), i)
			}
		} else {
			// Top shelf: miniature painted wooden pull-engine, clockwork drum, and 3 tall guard captains.
			tyshAddToySoldier(bs, -0.48, sy, 0.02, 0.25, 0.05, 0)
			tyshAddToySoldier(bs, 0.48, sy, 0.02, 0.25, -0.05, 1)
			// Painted parade drum in center.
			bs.crimson.AddCylinder(0, sy, 0.02, 0.095, 0.095, 0.11, 16, true, true)
			bs.ivory.AddCylinder(0, sy+0.105, 0.02, 0.098, 0.098, 0.012, 16, true, true)
			bs.brass.AddCylinder(0, sy, 0.02, 0.098, 0.098, 0.014, 16, false, false)
			bs.yellow.AddCylinder(0, sy+0.048, 0.02, 0.097, 0.097, 0.014, 16, false, false)
			// Stacked blocks flanking the drum.
			tyshAddToyBlock(bs, [3]float64{-0.24, sy + 0.045, 0.02}, 0.09, 0, 0.12, 0, 1)
			tyshAddToyBlock(bs, [3]float64{0.24, sy + 0.045, 0.02}, 0.09, 0, -0.15, 0, 2)
		}
	}

	// Twin brass picture-light sconces mounted on the top valance with warm display lamps.
	for _, lx := range []float64{-0.42, 0.42} {
		bs.brass.AddCylinderBetween([3]float64{lx, h - 0.06, hd + 0.04}, [3]float64{lx, h - 0.02, hd + 0.20}, 0.009, 0.009, 8, true, true)
		bs.brass.AddCylinderBetween([3]float64{lx - 0.10, h - 0.03, hd + 0.20}, [3]float64{lx + 0.10, h - 0.03, hd + 0.20}, 0.018, 0.018, 12, true, true)
		bs.lampGlow.AddCylinderBetween([3]float64{lx - 0.08, h - 0.046, hd + 0.20}, [3]float64{lx + 0.08, h - 0.046, hd + 0.20}, 0.011, 0.011, 10, true, true)
	}
}

// -----------------------------------------------------------------------------
// 5. Toymaker Bench (toymaker-bench)
// -----------------------------------------------------------------------------

func tyshBuildToymakerBench(bs *tyshBuilderSet, w, d, h float64, rng *tyshRNG) {
	hw, hd := w*0.5, d*0.5
	benchY := 0.86

	// Heavy oak trestle legs, lower stretcher, and thick butcher-block beechwood benchtop.
	bs.beech.AddBox(-hw, benchY-0.065, -hd, hw, benchY, hd)
	bs.oak.AddBox(-hw-0.01, benchY-0.072, -hd-0.01, hw+0.01, benchY-0.055, hd+0.01)
	for _, sx := range []float64{-1, 1} {
		lx := sx * (hw - 0.14)
		for _, sz := range []float64{-1, 1} {
			lz := sz * (hd - 0.12)
			bs.oak.AddBox(lx-0.045, 0, lz-0.045, lx+0.045, benchY-0.065, lz+0.045)
		}
		bs.oak.AddBox(lx-0.035, 0.18, -hd+0.12, lx+0.035, 0.26, hd-0.12)
	}
	bs.oak.AddBox(-hw+0.14, 0.20, -0.04, hw-0.14, 0.27, 0.04)

	// Under-bench hanging tool drawer bank with brass cup pulls.
	bs.oak.AddBox(-0.42, benchY-0.28, -hd+0.14, 0.42, benchY-0.065, hd-0.06)
	for _, sx := range []float64{-0.20, 0.20} {
		bs.beech.AddBox(sx-0.18, benchY-0.25, hd-0.06, sx+0.18, benchY-0.09, hd-0.042)
		bs.brass.AddCylinderBetween([3]float64{sx - 0.04, benchY - 0.17, hd - 0.032}, [3]float64{sx + 0.04, benchY - 0.17, hd - 0.032}, 0.008, 0.008, 8, true, true)
	}

	// Front-left cast-iron & beechwood woodworking vise with turned handle bar.
	vx := -hw + 0.34
	bs.castIron.AddBox(vx-0.14, benchY-0.14, hd, vx+0.14, benchY-0.02, hd+0.045)
	bs.beech.AddBox(vx-0.16, benchY-0.13, hd+0.045, vx+0.16, benchY-0.005, hd+0.085)
	bs.castIron.AddCylinderBetween([3]float64{vx, benchY - 0.075, hd + 0.085}, [3]float64{vx, benchY - 0.075, hd + 0.145}, 0.018, 0.018, 10, true, true)
	bs.beech.AddCylinderBetween([3]float64{vx - 0.14, benchY - 0.075, hd + 0.132}, [3]float64{vx + 0.14, benchY - 0.075, hd + 0.132}, 0.011, 0.011, 10, true, true)

	// Rear raised oak tool pegboard & upper paint-jar shelf.
	boardZ := -hd + 0.035
	bs.oak.AddBox(-hw+0.04, benchY, -hd, hw-0.04, h-0.04, boardZ)
	bs.oak.AddBox(-hw+0.06, h-0.22, boardZ, hw-0.06, h-0.19, boardZ+0.16)
	// Row of lacquer paint pots (crimson, cobalt, yellow, felt green) with wooden brushes on upper shelf.
	for i := range 4 {
		px := -0.58 + float64(i)*0.22
		bs.glass.AddCylinder(px, h-0.19, boardZ+0.08, 0.036, 0.034, 0.082, 12, true, true)
		bs.lacquerSlot(i).AddCylinder(px, h-0.185, boardZ+0.08, 0.032, 0.032, 0.062, 12, true, true)
		bs.beech.AddCylinderBetween([3]float64{px, h - 0.13, boardZ + 0.08}, [3]float64{px + 0.02, h - 0.02, boardZ + 0.10}, 0.005, 0.004, 8, true, true)
	}
	// Hanging woodworker's chisels & mallet on the pegboard.
	for i := range 5 {
		cx := 0.18 + float64(i)*0.11
		bs.beech.AddCylinder(cx, benchY+0.26, boardZ+0.025, 0.013, 0.011, 0.11, 10, true, true)
		bs.castIron.AddBox(cx-0.008, benchY+0.14, boardZ+0.018, cx+0.008, benchY+0.26, boardZ+0.028)
	}

	// In-progress wooden toy train engine, spare turned wheels, mallet & brass wind-up keys on benchtop.
	bs.beech.AddBox(-0.32, benchY, -0.08, 0.02, benchY+0.09, 0.10)
	bs.beech.AddCylinderBetween([3]float64{-0.12, benchY + 0.12, 0.01}, [3]float64{0.05, benchY + 0.12, 0.01}, 0.052, 0.052, 14, true, true)
	bs.crimson.AddBox(-0.34, benchY+0.09, -0.10, -0.14, benchY+0.19, 0.12)
	// Spare painted wooden wheels scattered on bench.
	for i := range 4 {
		wx := 0.22 + float64(i%2)*0.11 + rng.RangeF(-0.01, 0.01)
		wz := 0.08 + float64(i/2)*0.11 + rng.RangeF(-0.01, 0.01)
		bs.lacquerSlot(i).AddCylinder(wx, benchY, wz, 0.038, 0.038, 0.018, 14, true, true)
		bs.brass.AddCylinder(wx, benchY, wz, 0.010, 0.010, 0.022, 8, true, true)
	}
	// Wooden joiner's mallet resting on benchtop.
	bs.beech.AddCylinderBetween([3]float64{0.48, benchY + 0.02, 0.16}, [3]float64{0.68, benchY + 0.02, 0.04}, 0.014, 0.012, 10, true, true)
	bs.oak.AddOrientedBox([3]float64{0.68, benchY + 0.045, 0.04}, [3]float64{0.12, 0.075, 0.075}, 0, -0.52, 0)
	// Pair of polished brass clockwork wind-up keys on the work surface.
	tyshAddWindupKey(bs, [3]float64{-0.52, benchY + 0.016, 0.16}, [3]float64{0.8, 0, 0.6}, 0.055, 0.024)
	tyshAddWindupKey(bs, [3]float64{-0.42, benchY + 0.016, 0.22}, [3]float64{-0.6, 0, 0.8}, 0.048, 0.022)

	// Articulated brass gooseneck toymaker's task lamp clamped to rear-right corner.
	tyshAddGooseneckLamp(bs, hw-0.16, benchY, -hd+0.14, -0.62, 0.78, 0.34, 0.56)
}

// -----------------------------------------------------------------------------
// 6. Block Tower Bin (block-tower-bin)
// -----------------------------------------------------------------------------

func tyshBuildBlockTowerBin(bs *tyshBuilderSet, w, d, h float64, rng *tyshRNG) {
	hw, hd := w*0.5, d*0.5
	casterH := 0.052
	binFrontH := 0.50
	binBackH := 0.72

	// Four cast-iron rolling casters flush on y = 0.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx, cz := sx*(hw-0.08), sz*(hd-0.08)
			bs.brass.AddCylinder(cx, 0.028, cz, 0.014, 0.014, casterH-0.024, 10, true, true)
			bs.castIron.AddTorus([3]float64{cx, 0.022, cz}, 0.014, 0.008, 12, 6, 0, 0, math.Pi*0.5)
		}
	}

	// Slanted-front warm oak toyshop floor bin with slatted side walls & brass corner brackets.
	bs.oak.AddBox(-hw, casterH, -hd, hw, casterH+0.036, hd)
	bs.oak.AddBox(-hw, casterH, -hd, hw, binBackH, -hd+0.036)
	bs.oak.AddBox(-hw, casterH, hd-0.036, hw, binFrontH, hd)
	// Side walls built from stepped planks following the slanted top rim.
	for _, side := range []float64{-1, 1} {
		x0 := side*(hw-0.018) - 0.018
		x1 := side*(hw-0.018) + 0.018
		bs.oak.AddBox(x0, casterH, -hd, x1, binFrontH, hd)
		bs.oak.AddBox(x0, binFrontH, -hd, x1, binBackH, -0.02)
		bs.oak.AddBeamBetween([3]float64{side * (hw - 0.018), binBackH, -hd + 0.02}, [3]float64{side * (hw - 0.018), binFrontH, hd - 0.02}, 0.042, 0.038)
	}
	// Brass reinforcing corner straps & front ivory price placard.
	for _, sx := range []float64{-1, 1} {
		bs.brass.AddBox(sx*(hw-0.022)-0.024, casterH+0.04, hd-0.004, sx*(hw-0.022)+0.024, binFrontH-0.02, hd+0.008)
	}
	bs.ivory.AddBox(-0.22, casterH+0.14, hd, 0.22, casterH+0.34, hd+0.012)
	bs.crimson.AddBox(-0.18, casterH+0.21, hd+0.012, 0.18, casterH+0.27, hd+0.018)

	// Tumbling colorful wooden alphabet & building blocks filling the bin.
	baseFillY := casterH + 0.34
	bs.beech.AddBox(-hw+0.04, casterH+0.036, -hd+0.04, hw-0.04, baseFillY, hd-0.04)
	for i := range 16 {
		bx := rng.RangeF(-hw+0.12, hw-0.12)
		bz := rng.RangeF(-hd+0.12, hd-0.12)
		by := baseFillY + 0.045 + float64(i%3)*0.055 + rng.RangeF(-0.01, 0.015)
		tyshAddToyBlock(bs, [3]float64{bx, by, bz}, 0.095, rng.RangeF(-0.25, 0.25), rng.RangeF(0, math.Pi), rng.RangeF(-0.25, 0.25), i)
	}

	// Stacked fairy-tale wooden block castle tower built atop the rear display ledge.
	ledgeY := binBackH
	bs.oak.AddBox(-hw, ledgeY-0.025, -hd, hw, ledgeY, -hd+0.24)
	// Main castle keep & twin flanking turrets with conical crimson & cobalt spires.
	bs.beech.AddBox(-0.14, ledgeY, -hd+0.04, 0.14, ledgeY+0.22, -hd+0.20)
	bs.cobalt.AddBox(-0.045, ledgeY, -hd+0.195, 0.045, ledgeY+0.11, -hd+0.21)
	bs.yellow.addGableRoof(0, ledgeY+0.22, -hd+0.12, 0.30, 0.18, 0.12)
	for i, sx := range []float64{-0.26, 0.26} {
		bs.beech.AddCylinder(sx, ledgeY, -hd+0.12, 0.064, 0.064, 0.26, 14, true, true)
		bs.lacquerSlot(i).AddCylinder(sx, ledgeY+0.26, -hd+0.12, 0.074, 0.004, 0.16, 14, true, false)
		bs.brass.AddSphere([3]float64{sx, ledgeY + 0.425, -hd + 0.12}, 0.012, 0.012, 0.012, 6, 8)
	}

	// Clip-on brass shop display light arm on rear-right corner with warm emissive bulb.
	bs.brass.AddCylinder(hw-0.06, ledgeY, -hd+0.06, 0.010, 0.010, h-ledgeY-0.06, 10, true, true)
	bs.brass.AddCylinderBetween([3]float64{hw - 0.06, h - 0.06, -hd + 0.06}, [3]float64{hw - 0.14, h - 0.04, -hd + 0.22}, 0.008, 0.008, 8, true, true)
	bs.crimson.AddCylinder(hw-0.14, h-0.10, -hd+0.22, 0.048, 0.018, 0.056, 14, false, true)
	bs.lampGlow.AddSphere([3]float64{hw - 0.14, h - 0.098, -hd + 0.22}, 0.022, 0.022, 0.022, 8, 10)
}

// -----------------------------------------------------------------------------
// 7. Carousel Music Box (carousel-musicbox)
// -----------------------------------------------------------------------------

func tyshBuildCarouselMusicbox(bs *tyshBuilderSet, w, d, h float64, rng *tyshRNG) {
	rad := min(w, d) * 0.46
	pedestalH := 0.22
	deckY := pedestalH + 0.025
	canopyY := h - 0.26

	// Tiered octagonal/circular warm oak & beechwood music box pedestal base.
	bs.oak.AddCylinder(0, 0, 0, rad*1.04, rad*0.98, 0.055, 16, true, true)
	bs.brass.AddCylinder(0, 0.055, 0, rad*0.99, rad*0.99, 0.014, 16, false, false)
	bs.oak.AddCylinder(0, 0.069, 0, rad*0.94, rad*0.94, pedestalH-0.095, 16, true, true)
	bs.beech.AddCylinder(0, pedestalH-0.026, 0, rad*1.00, rad*0.96, 0.026, 16, true, true)
	bs.brass.AddCylinder(0, pedestalH, 0, rad*0.97, rad*0.97, 0.012, 16, false, false)

	// Rotating felt-green & beechwood carousel platform deck.
	bs.feltTurf.AddCylinder(0, pedestalH+0.012, 0, rad*0.92, rad*0.92, 0.014, 20, true, true)

	// Glass inspection window & brass clockwork gear visible on the front pedestal face.
	bs.brass.AddBox(-0.075, 0.095, rad*0.91, 0.075, 0.175, rad*0.95)
	bs.glass.AddBox(-0.062, 0.106, rad*0.945, 0.062, 0.164, rad*0.958)
	bs.brass.AddCylinder(0, 0.135, rad*0.91, 0.026, 0.026, 0.016, 12, true, true)

	// Prominent polished brass wind-up key protruding from the right side of the music box.
	tyshAddWindupKey(bs, [3]float64{rad * 0.92, 0.135, 0}, [3]float64{1, 0, 0}, 0.068, 0.036)

	// Central fluted ivory & brass carousel column.
	bs.ivory.AddCylinder(0, deckY, 0, rad*0.26, rad*0.24, canopyY-deckY, 12, true, true)
	bs.brass.AddCylinder(0, deckY, 0, rad*0.30, rad*0.28, 0.035, 12, true, true)
	bs.brass.AddCylinder(0, canopyY-0.035, 0, rad*0.28, rad*0.32, 0.035, 12, true, true)

	// 6 polished brass carousel poles carrying painted wooden carousel ponies at staggered heights.
	ponyCount := 6
	ringR := rad * 0.66
	for i := range ponyCount {
		ang := 2.0 * math.Pi * float64(i) / float64(ponyCount)
		px := math.Cos(ang) * ringR
		pz := math.Sin(ang) * ringR
		bs.brass.AddCylinder(px, deckY, pz, 0.008, 0.008, canopyY-deckY, 10, true, true)

		// Sculpted miniature carousel horse facing tangent to the carousel ring.
		py := deckY + 0.14 + float64(i%2)*0.075 + rng.RangeF(-0.012, 0.012)
		yaw := -ang
		horseSlot := bs.ivory
		if i%3 == 1 {
			horseSlot = bs.beech
		} else if i%3 == 2 {
			horseSlot = bs.yellow
		}
		horseSlot.AddOrientedBox([3]float64{px, py, pz}, [3]float64{0.044, 0.046, 0.115}, 0, yaw, 0)
		// Saddle blanket in alternating crimson / cobalt lacquer.
		bs.lacquerSlot(i).AddOrientedBox([3]float64{px, py + 0.018, pz}, [3]float64{0.050, 0.022, 0.052}, 0, yaw, 0)
		// Arched neck & head at front of pony.
		fwd := [3]float64{math.Sin(yaw), 0, math.Cos(yaw)}
		neckP := tyshVecAdd([3]float64{px, py + 0.042, pz}, tyshVecScale(fwd, 0.052))
		headP := tyshVecAdd([3]float64{px, py + 0.058, pz}, tyshVecScale(fwd, 0.074))
		horseSlot.AddSphere(neckP, 0.020, 0.032, 0.020, 6, 8)
		horseSlot.AddSphere(headP, 0.016, 0.018, 0.028, 6, 8)
		// Fore & hind prancing legs.
		for _, lOff := range []float64{-0.042, 0.042} {
			lp := tyshVecAdd([3]float64{px, py - 0.042, pz}, tyshVecScale(fwd, lOff))
			horseSlot.AddCylinder(lp[0], lp[1]-0.015, lp[2], 0.009, 0.011, 0.050, 8, true, true)
		}
	}

	// Striped scalloped carnival canopy tent roof (crimson & ivory alternating wedges) + brass spire finial.
	canopyR := rad * 1.02
	canopyH := h - canopyY - 0.08
	canopySegs := 12
	apex := [3]float64{0, canopyY + canopyH, 0}
	for i := range canopySegs {
		a0 := 2.0 * math.Pi * float64(i) / float64(canopySegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(canopySegs)
		p0 := [3]float64{math.Cos(a0) * canopyR, canopyY, math.Sin(a0) * canopyR}
		p1 := [3]float64{math.Cos(a1) * canopyR, canopyY, math.Sin(a1) * canopyR}
		slot := &bs.crimson
		if i%2 == 1 {
			slot = &bs.ivory
		}
		slot.AddTri(p1, p0, apex, 1.0)
		// Scalloped valance skirt drop.
		q0 := [3]float64{p0[0], canopyY - 0.045, p0[2]}
		q1 := [3]float64{p1[0], canopyY - 0.045, p1[2]}
		slot.AddQuad(q1, q0, p0, p1, 1.0)
	}
	bs.brass.AddTorus([3]float64{0, canopyY, 0}, canopyR, 0.010, 20, 8, 0, 0, 0)
	bs.brass.AddCylinder(0, canopyY+canopyH-0.01, 0, 0.024, 0.005, 0.085, 12, true, true)
	bs.brass.AddSphere([3]float64{0, h - 0.012, 0}, 0.016, 0.016, 0.016, 8, 10)

	// Ring of 8 warm emissive miniature carnival bulbs glowing under the scalloped canopy rim.
	for i := range 8 {
		ang := 2.0 * math.Pi * float64(i) / 8.0
		bx := math.Cos(ang) * (canopyR * 0.88)
		bz := math.Sin(ang) * (canopyR * 0.88)
		bs.brass.AddCylinder(bx, canopyY-0.022, bz, 0.010, 0.010, 0.018, 8, true, true)
		bs.lampGlow.AddSphere([3]float64{bx, canopyY - 0.034, bz}, 0.014, 0.014, 0.014, 6, 8)
	}
}

// -----------------------------------------------------------------------------
// 8. Vintage Toyshop (vintage-toyshop) — assembled toymaker shop diorama
// -----------------------------------------------------------------------------

func tyshBuildVintageToyshop(bs *tyshBuilderSet, w, d, h float64, rng *tyshRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.08
	wallT := 0.16
	wallZ := -hd + wallT

	// Warm oak plank shop floor deck with brass threshold strip.
	bs.oak.AddBox(-hw, 0, -hd, hw, floorH, hd)
	bs.brass.AddBox(-hw+0.06, floorH-0.004, hd-0.06, hw-0.06, floorH+0.004, hd-0.02)

	// Wainscoted rear & left toyshop walls (warm oak dado below, ivory plaster above).
	dadoH := 1.08
	bs.oak.AddBox(-hw, floorH, -hd, hw, floorH+dadoH, wallZ)
	bs.ivory.AddBox(-hw, floorH+dadoH, -hd, hw, h, wallZ)
	bs.oak.AddBox(-hw, floorH+dadoH-0.03, wallZ, hw, floorH+dadoH+0.03, wallZ+0.035)
	bs.oak.AddBox(-hw, h-0.12, wallZ, hw, h, wallZ+0.06)

	// Left return wall with glazed shopfront bow-window bay.
	bs.oak.AddBox(-hw, floorH, -hd, -hw+wallT, floorH+dadoH, hd*0.58)
	bs.ivory.AddBox(-hw, floorH+dadoH, -hd, -hw+wallT, h, -hd+1.15)
	bs.ivory.AddBox(-hw, floorH+dadoH, hd*0.26, -hw+wallT, h, hd*0.58)
	bs.ivory.AddBox(-hw, h-0.46, -hd+1.15, -hw+wallT, h, hd*0.26)
	// Translucent shopfront window glass & oak mullions.
	bs.glass.AddBox(-hw+wallT*0.45, floorH+dadoH, -hd+1.15, -hw+wallT*0.55, h-0.46, hd*0.26)
	bs.oak.AddBox(-hw+0.04, floorH+dadoH, -hd+1.15, -hw+wallT, floorH+dadoH+0.05, hd*0.26)
	bs.oak.AddBox(-hw+0.04, floorH+dadoH+0.78, -hd+1.15, -hw+wallT, floorH+dadoH+0.82, hd*0.26)

	// 1. Rear-left tall glazed dollhouse curio cabinet against the rear wall.
	var dollhouse tyshBuilderSet
	tyshBuildDollhouseCabinet(&dollhouse, 1.36, 0.56, 1.98, rng)
	tyshAppendSet(bs, &dollhouse, [3]float64{-2.32, floorH, wallZ + 0.34}, 0, 0, 0, 1.0)

	// 2. Rear-center tiered toy soldier & spinning top display shelf.
	var soldiers tyshBuilderSet
	tyshBuildToySoldierShelf(&soldiers, 1.48, 0.44, 1.92, rng)
	tyshAppendSet(bs, &soldiers, [3]float64{-0.22, floorH, wallZ + 0.28}, 0, 0, 0, 1.0)

	// 3. Rear-right toymaker's joiner workbench in the workshop corner.
	var bench tyshBuilderSet
	tyshBuildToymakerBench(&bench, 1.88, 0.84, 1.48, rng)
	tyshAppendSet(bs, &bench, [3]float64{2.18, floorH, wallZ + 0.62}, 0, -0.22, 0, 1.0)

	// 4. Center-foreground model train display table.
	var trainTable tyshBuilderSet
	tyshBuildTrainDisplayTable(&trainTable, 2.10, 1.32, 1.18, rng)
	tyshAppendSet(bs, &trainTable, [3]float64{-0.18, floorH, 0.86}, 0, 0, 0, 1.0)

	// 5. Left-foreground vintage carved wooden rocking horse angled near the window.
	var horse tyshBuilderSet
	tyshBuildRockingHorse(&horse, 1.24, 0.48, 0.96, rng)
	tyshAppendSet(bs, &horse, [3]float64{-2.38, floorH, 1.02}, 0, 0.54+rng.RangeF(-0.06, 0.06), 0, 1.0)

	// 6. Right-foreground slanted wooden alphabet block tower bin.
	var blockBin tyshBuilderSet
	tyshBuildBlockTowerBin(&blockBin, 0.96, 0.72, 1.16, rng)
	tyshAppendSet(bs, &blockBin, [3]float64{2.15, floorH, 1.24}, 0, -0.38, 0, 1.0)

	// 7. Front-right turned oak showcase pedestal crowned with the carousel music box.
	pedX, pedZ := 2.68, 0.12
	pedH := 0.78
	bs.oak.AddCylinder(pedX, floorH, pedZ, 0.34, 0.30, 0.08, 16, true, true)
	bs.oak.AddCylinder(pedX, floorH+0.08, pedZ, 0.14, 0.12, pedH-0.16, 14, true, true)
	bs.beech.AddCylinder(pedX, floorH+pedH-0.08, pedZ, 0.36, 0.38, 0.08, 16, true, true)
	var carousel tyshBuilderSet
	tyshBuildCarouselMusicbox(&carousel, 0.68, 0.68, 0.92, rng)
	tyshAppendSet(bs, &carousel, [3]float64{pedX, floorH + pedH, pedZ}, 0, -0.42, 0, 1.0)

	// Twin suspended brass toyshop pendant lamps with crimson enamel shades & warm tungsten globes.
	for _, px := range []float64{-1.35, 1.35} {
		py := h - 0.58
		bs.brass.AddCylinder(px, py+0.12, 0.35, 0.010, 0.010, 0.46, 10, true, true)
		bs.brass.AddCylinder(px, h-0.04, 0.35, 0.075, 0.060, 0.04, 14, true, true)
		bs.crimson.AddCylinder(px, py, 0.35, 0.24, 0.06, 0.14, 18, false, true)
		bs.brass.AddTorus([3]float64{px, py, 0.35}, 0.24, 0.008, 18, 6, 0, 0, 0)
		bs.lampGlow.AddSphere([3]float64{px, py - 0.01, 0.35}, 0.072, 0.072, 0.072, 10, 14)
	}

	// Ornate painted "TOYMAKER" wooden shop signboard mounted above the toy soldier shelf.
	bs.oak.AddBox(-1.12, h-0.68, wallZ, 0.68, h-0.28, wallZ+0.045)
	bs.crimson.AddBox(-1.06, h-0.63, wallZ+0.042, 0.62, h-0.33, wallZ+0.056)
	bs.yellow.AddBox(-0.88, h-0.52, wallZ+0.056, 0.44, h-0.44, wallZ+0.064)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with warm vintage toyshop lighting
// -----------------------------------------------------------------------------

// BuildToyshopSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// toyshop prop GLB asset under style-matched warm vintage workshop lighting.
func BuildToyshopSceneDoc(glbRelPath string, report ToyshopReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.0, radius*2.45)

	az := 0.48
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.80, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := tyshLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := tyshResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = tyshResolveStyle(DefaultToyshopStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.04)
	fogMaxOp := float32(0.28)

	modelID := "toyshop_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    tyshRoundF32(camX),
			Y:    tyshRoundF32(camY),
			PosZ: tyshRoundF32(camZ),
			RotX: tyshRoundF32(camPitch),
			RotY: tyshRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "toyshop_key_light",
			Name: "Toyshop Overhead Key Light",
			X:    tyshRoundF32(cx - dist*0.50),
			Y:    tyshRoundF32(cy + dist*1.12),
			PosZ: tyshRoundF32(cz + dist*0.64),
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
			ID:   "toyshop_lamp_fill",
			Name: "Warm Shop Display Fill",
			X:    tyshRoundF32(cx + spanX*0.65),
			Y:    tyshRoundF32(max(1.35, spanY*0.82)),
			PosZ: tyshRoundF32(cz + spanZ*0.56),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     tyshRoundF32(max(12.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Toyshop " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Toyshop - " + report.Type,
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

// BuildToyshopSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated toyshop asset.
func BuildToyshopSceneYAML(glbRelPath string, report ToyshopReport) ([]byte, error) {
	doc := BuildToyshopSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate toyshop scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode toyshop scene: %w", err)
	}
	return raw, nil
}

func tyshLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(tyshClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func tyshRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
