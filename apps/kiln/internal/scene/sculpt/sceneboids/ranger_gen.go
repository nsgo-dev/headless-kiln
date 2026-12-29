package sceneboids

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

// Supported procedural national-park fire-lookout tower and wilderness ranger prop presets for BuildRanger.
const (
	RangerTypeLookoutTower   = "lookout-tower"
	RangerTypeRangerCabin    = "ranger-cabin"
	RangerTypeTrailheadKiosk = "trailhead-kiosk"
	RangerTypeFireRing       = "fire-ring"
	RangerTypeCanoeRack      = "canoe-rack"
	RangerTypeBearLocker     = "bear-locker"
	RangerTypePicnicShelter  = "picnic-shelter"
	RangerTypeRangerOutpost  = "ranger-outpost"
)

// Supported material and lighting styles for BuildRanger.
const (
	RangerStyleCascadeCedar = "cascade-cedar"
	RangerStyleSierraPine   = "sierra-pine"
	RangerStyleAutumnRidge  = "autumn-ridge"
	RangerStyleSnowyTimber  = "snowy-timber"
)

// Defaults for procedural wilderness ranger and fire-lookout asset generation.
const (
	DefaultRangerType  = RangerTypeLookoutTower
	DefaultRangerStyle = RangerStyleCascadeCedar
	DefaultRangerSeed  = int64(1)
)

// RangerTypes returns all 8 supported ranger prop presets in canonical order.
func RangerTypes() []string {
	return []string{
		RangerTypeLookoutTower,
		RangerTypeRangerCabin,
		RangerTypeTrailheadKiosk,
		RangerTypeFireRing,
		RangerTypeCanoeRack,
		RangerTypeBearLocker,
		RangerTypePicnicShelter,
		RangerTypeRangerOutpost,
	}
}

// RangerStyles returns all 4 supported ranger styles in canonical order.
func RangerStyles() []string {
	return []string{
		RangerStyleCascadeCedar,
		RangerStyleSierraPine,
		RangerStyleAutumnRidge,
		RangerStyleSnowyTimber,
	}
}

// RangerOptions configures procedural national-park fire-lookout tower and wilderness
// ranger prop generation. Generated assets rest flush on y = 0 with deterministic
// geometry, clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type RangerOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// RangerReport summarizes a generated procedural wilderness ranger or fire-lookout asset.
type RangerReport struct {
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

type rngrDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func rngrDefaultDims(preset string) (rngrDefaults, bool) {
	switch preset {
	case RangerTypeLookoutTower:
		return rngrDefaults{Width: 5.4, Depth: 5.4, Height: 11.5}, true
	case RangerTypeRangerCabin:
		return rngrDefaults{Width: 6.2, Depth: 5.0, Height: 3.9}, true
	case RangerTypeTrailheadKiosk:
		return rngrDefaults{Width: 2.8, Depth: 1.5, Height: 2.8}, true
	case RangerTypeFireRing:
		return rngrDefaults{Width: 3.2, Depth: 3.0, Height: 1.05}, true
	case RangerTypeCanoeRack:
		return rngrDefaults{Width: 4.8, Depth: 2.0, Height: 2.3}, true
	case RangerTypeBearLocker:
		return rngrDefaults{Width: 1.6, Depth: 1.0, Height: 1.35}, true
	case RangerTypePicnicShelter:
		return rngrDefaults{Width: 5.0, Depth: 3.8, Height: 3.2}, true
	case RangerTypeRangerOutpost:
		return rngrDefaults{Width: 18.0, Depth: 16.0, Height: 11.5}, true
	default:
		return rngrDefaults{}, false
	}
}

type rngrStyleSpec struct {
	cedarLogRGB    [3]float32
	cedarLogRough  float32
	plankWoodRGB   [3]float32
	forestMetalRGB [3]float32
	galvRoofRGB    [3]float32
	galvRoofRough  float32
	galvRoofMetal  float32
	riverStoneRGB  [3]float32
	darkIronRGB    [3]float32
	trailMapRGB    [3]float32
	birchHullRGB   [3]float32
	earthPadRGB    [3]float32
	glassRGB       [3]float32
	emberRGB       [3]float32
	emberGain      float32
	lanternRGB     [3]float32
	lanternGain    float32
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

func rngrResolveStyle(name string) (string, rngrStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultRangerStyle
	}
	switch s {
	case RangerStyleCascadeCedar:
		return s, rngrStyleSpec{
			cedarLogRGB:    [3]float32{0.34, 0.20, 0.12},
			cedarLogRough:  0.80,
			plankWoodRGB:   [3]float32{0.48, 0.32, 0.19},
			forestMetalRGB: [3]float32{0.11, 0.27, 0.16},
			galvRoofRGB:    [3]float32{0.62, 0.66, 0.68},
			galvRoofRough:  0.34,
			galvRoofMetal:  0.84,
			riverStoneRGB:  [3]float32{0.40, 0.42, 0.39},
			darkIronRGB:    [3]float32{0.14, 0.15, 0.16},
			trailMapRGB:    [3]float32{0.76, 0.72, 0.56},
			birchHullRGB:   [3]float32{0.82, 0.75, 0.60},
			earthPadRGB:    [3]float32{0.28, 0.24, 0.18},
			glassRGB:       [3]float32{0.62, 0.78, 0.84},
			emberRGB:       [3]float32{1.00, 0.36, 0.08},
			emberGain:      4.6,
			lanternRGB:     [3]float32{1.00, 0.78, 0.38},
			lanternGain:    3.8,
			skyZenith:      "#355c7d",
			skyHorizon:     "#a8c0ce",
			skyGround:      "#3b4a3e",
			fogColor:       "#9ab0bc",
			keyHex:         "#fff2dc",
			fillHex:        "#7ca6c4",
			ambientHex:     "#586e68",
			keyIntensity:   2.15,
			fillInt:        0.82,
			ambientInt:     0.42,
			iblInt:         0.52,
			fogDensity:     0.0028,
		}, nil
	case RangerStyleSierraPine:
		return s, rngrStyleSpec{
			cedarLogRGB:    [3]float32{0.52, 0.34, 0.18},
			cedarLogRough:  0.74,
			plankWoodRGB:   [3]float32{0.66, 0.48, 0.28},
			forestMetalRGB: [3]float32{0.18, 0.31, 0.17},
			galvRoofRGB:    [3]float32{0.72, 0.74, 0.75},
			galvRoofRough:  0.30,
			galvRoofMetal:  0.86,
			riverStoneRGB:  [3]float32{0.56, 0.54, 0.50},
			darkIronRGB:    [3]float32{0.18, 0.17, 0.16},
			trailMapRGB:    [3]float32{0.84, 0.77, 0.58},
			birchHullRGB:   [3]float32{0.78, 0.44, 0.22},
			earthPadRGB:    [3]float32{0.44, 0.36, 0.25},
			glassRGB:       [3]float32{0.68, 0.84, 0.90},
			emberRGB:       [3]float32{1.00, 0.44, 0.10},
			emberGain:      4.8,
			lanternRGB:     [3]float32{1.00, 0.84, 0.46},
			lanternGain:    3.6,
			skyZenith:      "#2764a6",
			skyHorizon:     "#d8e4ec",
			skyGround:      "#6e5d46",
			fogColor:       "#cfd9de",
			keyHex:         "#fff6e2",
			fillHex:        "#8cb8e0",
			ambientHex:     "#706c60",
			keyIntensity:   2.45,
			fillInt:        0.90,
			ambientInt:     0.46,
			iblInt:         0.56,
			fogDensity:     0.0018,
		}, nil
	case RangerStyleAutumnRidge:
		return s, rngrStyleSpec{
			cedarLogRGB:    [3]float32{0.30, 0.16, 0.10},
			cedarLogRough:  0.82,
			plankWoodRGB:   [3]float32{0.46, 0.26, 0.14},
			forestMetalRGB: [3]float32{0.16, 0.24, 0.14},
			galvRoofRGB:    [3]float32{0.52, 0.50, 0.48},
			galvRoofRough:  0.42,
			galvRoofMetal:  0.76,
			riverStoneRGB:  [3]float32{0.44, 0.38, 0.32},
			darkIronRGB:    [3]float32{0.15, 0.13, 0.12},
			trailMapRGB:    [3]float32{0.80, 0.68, 0.48},
			birchHullRGB:   [3]float32{0.68, 0.24, 0.14},
			earthPadRGB:    [3]float32{0.34, 0.22, 0.14},
			glassRGB:       [3]float32{0.72, 0.74, 0.66},
			emberRGB:       [3]float32{1.00, 0.32, 0.06},
			emberGain:      5.2,
			lanternRGB:     [3]float32{1.00, 0.72, 0.30},
			lanternGain:    4.4,
			skyZenith:      "#3d4d72",
			skyHorizon:     "#e2a872",
			skyGround:      "#4e3826",
			fogColor:       "#cc9c74",
			keyHex:         "#ffd6a4",
			fillHex:        "#d48854",
			ambientHex:     "#685444",
			keyIntensity:   2.20,
			fillInt:        0.92,
			ambientInt:     0.38,
			iblInt:         0.48,
			fogDensity:     0.0026,
		}, nil
	case RangerStyleSnowyTimber:
		return s, rngrStyleSpec{
			cedarLogRGB:    [3]float32{0.38, 0.35, 0.33},
			cedarLogRough:  0.84,
			plankWoodRGB:   [3]float32{0.54, 0.50, 0.46},
			forestMetalRGB: [3]float32{0.10, 0.22, 0.18},
			galvRoofRGB:    [3]float32{0.84, 0.87, 0.90},
			galvRoofRough:  0.46,
			galvRoofMetal:  0.54,
			riverStoneRGB:  [3]float32{0.32, 0.35, 0.38},
			darkIronRGB:    [3]float32{0.12, 0.14, 0.16},
			trailMapRGB:    [3]float32{0.78, 0.80, 0.82},
			birchHullRGB:   [3]float32{0.86, 0.84, 0.78},
			earthPadRGB:    [3]float32{0.78, 0.82, 0.86},
			glassRGB:       [3]float32{0.58, 0.74, 0.86},
			emberRGB:       [3]float32{1.00, 0.38, 0.08},
			emberGain:      5.4,
			lanternRGB:     [3]float32{1.00, 0.80, 0.42},
			lanternGain:    4.6,
			skyZenith:      "#5a7694",
			skyHorizon:     "#d8e4ee",
			skyGround:      "#b8c6d4",
			fogColor:       "#ccd8e4",
			keyHex:         "#e8f2ff",
			fillHex:        "#90b2d4",
			ambientHex:     "#76889c",
			keyIntensity:   2.05,
			fillInt:        0.96,
			ambientInt:     0.50,
			iblInt:         0.60,
			fogDensity:     0.0034,
		}, nil
	default:
		return "", rngrStyleSpec{}, fmt.Errorf("scene: unsupported ranger style %q (want one of: %s)", name, strings.Join(RangerStyles(), ", "))
	}
}

type rngrResolvedOpts struct {
	preset  string
	style   string
	palette rngrStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims rngrDefaults
	seed    int64
}

func rngrIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func rngrResolveOptions(opts RangerOptions) (rngrResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultRangerType
	}
	defs, ok := rngrDefaultDims(preset)
	if !ok {
		return rngrResolvedOpts{}, fmt.Errorf("scene: unsupported ranger type %q (want one of: %s)", opts.Type, strings.Join(RangerTypes(), ", "))
	}

	styleName, pal, err := rngrResolveStyle(opts.Style)
	if err != nil {
		return rngrResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !rngrIsPosFinite(w) {
		return rngrResolvedOpts{}, fmt.Errorf("scene: ranger width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !rngrIsPosFinite(d) {
		return rngrResolvedOpts{}, fmt.Errorf("scene: ranger depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !rngrIsPosFinite(h) {
		return rngrResolvedOpts{}, fmt.Errorf("scene: ranger height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultRangerSeed
	}

	return rngrResolvedOpts{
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

// rngrRNG is a deterministic xorshift64* PRNG for wilderness ranger prop generation.
type rngrRNG struct {
	state uint64
}

func rngrNewRNG(seed int64) *rngrRNG {
	s := uint64(seed) ^ 0x52414e4745524b54
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &rngrRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *rngrRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *rngrRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *rngrRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// rngrMeshBuilder accumulates geometry for one PBR material slot.
type rngrMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type rngrBuilderSet struct {
	cedarLog    rngrMeshBuilder
	plankWood   rngrMeshBuilder
	forestMetal rngrMeshBuilder
	galvRoof    rngrMeshBuilder
	riverStone  rngrMeshBuilder
	darkIron    rngrMeshBuilder
	trailMap    rngrMeshBuilder
	birchHull   rngrMeshBuilder
	earthPad    rngrMeshBuilder
	cabinGlass  rngrMeshBuilder
	emberGlow   rngrMeshBuilder
	lanternGlow rngrMeshBuilder
}

func (bs *rngrBuilderSet) AllBuilders() []*rngrMeshBuilder {
	return []*rngrMeshBuilder{
		&bs.cedarLog,
		&bs.plankWood,
		&bs.forestMetal,
		&bs.galvRoof,
		&bs.riverStone,
		&bs.darkIron,
		&bs.trailMap,
		&bs.birchHull,
		&bs.earthPad,
		&bs.cabinGlass,
		&bs.emberGlow,
		&bs.lanternGlow,
	}
}

func rngrClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func rngrVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func rngrVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func rngrVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func rngrVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func rngrVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func rngrVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func rngrVecNorm(a [3]float64) [3]float64 {
	l := rngrVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func rngrToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func rngrRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func rngrPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *rngrMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := rngrVecSub(c, a)
	ac := rngrVecSub(d, a)
	cr := rngrVecCross(ab, ac)
	if rngrVecLen(cr) < 1e-12 {
		return
	}
	n := rngrVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := rngrToVec3(n)
	b.Pos = append(b.Pos, rngrToVec3(a), rngrToVec3(c), rngrToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		rngrPlanarUV(a, n, uvScale),
		rngrPlanarUV(c, n, uvScale),
		rngrPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *rngrMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := rngrVecSub(c, a)
	ad := rngrVecSub(e, a)
	cr := rngrVecCross(ab, ad)
	if rngrVecLen(cr) < 1e-12 {
		cr = rngrVecCross(rngrVecSub(d, c), rngrVecSub(e, c))
		if rngrVecLen(cr) < 1e-12 {
			return
		}
	}
	n := rngrVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := rngrToVec3(n)
	b.Pos = append(b.Pos, rngrToVec3(a), rngrToVec3(c), rngrToVec3(d), rngrToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		rngrPlanarUV(a, n, uvScale),
		rngrPlanarUV(c, n, uvScale),
		rngrPlanarUV(d, n, uvScale),
		rngrPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *rngrMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *rngrMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return rngrVecAdd(center, rngrRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *rngrMeshBuilder) AddBeamBetween(a, c [3]float64, w, h float64) {
	dir := rngrVecSub(c, a)
	length := rngrVecLen(dir)
	if length < 1e-6 {
		return
	}
	axis := rngrVecScale(dir, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(rngrVecDot(axis, up)) > 0.96 {
		up = [3]float64{1, 0, 0}
	}
	side := rngrVecNorm(rngrVecCross(axis, up))
	perp := rngrVecNorm(rngrVecCross(side, axis))

	hw, hh := w*0.5, h*0.5
	off := func(p [3]float64, sx, sy float64) [3]float64 {
		return rngrVecAdd(p, rngrVecAdd(rngrVecScale(side, sx), rngrVecScale(perp, sy)))
	}
	a0 := off(a, -hw, -hh)
	a1 := off(a, hw, -hh)
	a2 := off(a, hw, hh)
	a3 := off(a, -hw, hh)

	c0 := off(c, -hw, -hh)
	c1 := off(c, hw, -hh)
	c2 := off(c, hw, hh)
	c3 := off(c, -hw, hh)

	// Outward faces along axis from a to c.
	b.AddQuad(a0, a1, c1, c0, 1.0)
	b.AddQuad(a1, a2, c2, c1, 1.0)
	b.AddQuad(a2, a3, c3, c2, 1.0)
	b.AddQuad(a3, a0, c0, c3, 1.0)
	b.AddQuad(a3, a2, a1, a0, 1.0)
	b.AddQuad(c0, c1, c2, c3, 1.0)
}

func (b *rngrMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	b.AddCylinderBetween([3]float64{cx, y0, cz}, [3]float64{cx, y0 + height, cz}, rBot, rTop, segs, capBot, capTop)
}

func (b *rngrMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	if segs < 3 {
		segs = 6
	}
	dir := rngrVecSub(c, a)
	length := rngrVecLen(dir)
	if length < 1e-6 || (rBot <= 0 && rTop <= 0) {
		return
	}
	axis := rngrVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(rngrVecDot(axis, ref)) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := rngrVecNorm(rngrVecCross(ref, axis))
	vAxis := rngrVecNorm(rngrVecCross(axis, uAxis))

	ringPt := func(center [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return rngrVecAdd(center, rngrVecAdd(rngrVecScale(uAxis, r*ca), rngrVecScale(vAxis, r*sa)))
	}
	slope := (rBot - rTop) / length
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := rngrVecAdd(rngrVecScale(uAxis, ca), rngrVecScale(vAxis, sa))
		return rngrVecNorm(rngrVecAdd(radial, rngrVecScale(axis, slope)))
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
			b.Pos = append(b.Pos, rngrToVec3(p00), rngrToVec3(p10), rngrToVec3(p11), rngrToVec3(p01))
			b.Nrm = append(b.Nrm, rngrToVec3(n0), rngrToVec3(n1), rngrToVec3(n1), rngrToVec3(n0))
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

func (b *rngrMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return rngrVecNorm([3]float64{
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
				b.Pos = append(b.Pos, rngrToVec3(p00), rngrToVec3(p01), rngrToVec3(p11), rngrToVec3(p10))
				b.Nrm = append(b.Nrm,
					rngrToVec3(nrm(phi0, th0)),
					rngrToVec3(nrm(phi0, th1)),
					rngrToVec3(nrm(phi1, th1)),
					rngrToVec3(nrm(phi1, th0)),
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

func (b *rngrMeshBuilder) addGableRoofSlab(cx, eaveY, cz, spanX, spanZ, ridgeH, thick float64, ridgeAlongZ bool) {
	// Builds two pitched roof slopes meeting at a central ridge with clean thickness.
	if ridgeAlongZ {
		halfX := spanX * 0.5
		slopeLen := math.Sqrt(halfX*halfX + ridgeH*ridgeH)
		pitch := math.Atan2(ridgeH, halfX)
		midY := eaveY + ridgeH*0.5
		// Left slope (-X)
		b.AddOrientedBox(
			[3]float64{cx - halfX*0.5, midY, cz},
			[3]float64{slopeLen + thick*0.5, thick, spanZ},
			0, 0, pitch,
		)
		// Right slope (+X)
		b.AddOrientedBox(
			[3]float64{cx + halfX*0.5, midY, cz},
			[3]float64{slopeLen + thick*0.5, thick, spanZ},
			0, 0, -pitch,
		)
		// Ridge cap
		b.AddBox(cx-0.08, eaveY+ridgeH-0.02, cz-spanZ*0.5, cx+0.08, eaveY+ridgeH+thick*0.85, cz+spanZ*0.5)
	} else {
		halfZ := spanZ * 0.5
		slopeLen := math.Sqrt(halfZ*halfZ + ridgeH*ridgeH)
		pitch := math.Atan2(ridgeH, halfZ)
		midY := eaveY + ridgeH*0.5
		// Back slope (-Z)
		b.AddOrientedBox(
			[3]float64{cx, midY, cz - halfZ*0.5},
			[3]float64{spanX, thick, slopeLen + thick*0.5},
			-pitch, 0, 0,
		)
		// Front slope (+Z)
		b.AddOrientedBox(
			[3]float64{cx, midY, cz + halfZ*0.5},
			[3]float64{spanX, thick, slopeLen + thick*0.5},
			pitch, 0, 0,
		)
		// Ridge cap
		b.AddBox(cx-spanX*0.5, eaveY+ridgeH-0.02, cz-0.08, cx+spanX*0.5, eaveY+ridgeH+thick*0.85, cz+0.08)
	}
}

func (b *rngrMeshBuilder) addPyramidRoof(cx, eaveY, cz, spanX, spanZ, peakH, thick float64) {
	hx, hz := spanX*0.5, spanZ*0.5
	top := [3]float64{cx, eaveY + peakH, cz}
	topIn := [3]float64{cx, eaveY + peakH - thick, cz}

	c0 := [3]float64{cx - hx, eaveY, cz + hz}
	c1 := [3]float64{cx + hx, eaveY, cz + hz}
	c2 := [3]float64{cx + hx, eaveY, cz - hz}
	c3 := [3]float64{cx - hx, eaveY, cz - hz}

	d0 := [3]float64{cx - hx, eaveY - thick, cz + hz}
	d1 := [3]float64{cx + hx, eaveY - thick, cz + hz}
	d2 := [3]float64{cx + hx, eaveY - thick, cz - hz}
	d3 := [3]float64{cx - hx, eaveY - thick, cz - hz}

	// Outer roof faces.
	b.AddTri(c0, c1, top, 1.0)
	b.AddTri(c1, c2, top, 1.0)
	b.AddTri(c2, c3, top, 1.0)
	b.AddTri(c3, c0, top, 1.0)

	// Underside soffit faces.
	b.AddTri(d1, d0, topIn, 1.0)
	b.AddTri(d2, d1, topIn, 1.0)
	b.AddTri(d3, d2, topIn, 1.0)
	b.AddTri(d0, d3, topIn, 1.0)

	// Eave fascia rim.
	b.AddQuad(d0, d1, c1, c0, 1.0)
	b.AddQuad(d1, d2, c2, c1, 1.0)
	b.AddQuad(d2, d3, c3, c2, 1.0)
	b.AddQuad(d3, d0, c0, c3, 1.0)
}

func (b *rngrMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := rngrVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = rngrToVec3(n)
		}
	}
}

func (b *rngrMeshBuilder) InternalAppendFrom(src *rngrMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := rngrVecAdd(offset, rngrRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := rngrVecNorm(rngrRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, rngrToVec3(pr))
		b.Nrm = append(b.Nrm, rngrToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func rngrAppendSet(dst, src *rngrBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func rngrSetBoundsY(bs *rngrBuilderSet) (float64, float64) {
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

// BuildRanger generates a deterministic procedural national-park fire-lookout tower
// or wilderness ranger prop asset aligned flush to y = 0 with clean UVs, outward
// unit normals, tangents, and multi-material PBR slots.
func BuildRanger(opts RangerOptions) (*scenemodel.Built, RangerReport, error) {
	norm, err := rngrResolveOptions(opts)
	if err != nil {
		return nil, RangerReport{}, err
	}

	rng := rngrNewRNG(norm.seed)
	var bs rngrBuilderSet

	switch norm.preset {
	case RangerTypeLookoutTower:
		rngrBuildLookoutTower(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case RangerTypeRangerCabin:
		rngrBuildRangerCabin(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case RangerTypeTrailheadKiosk:
		rngrBuildTrailheadKiosk(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case RangerTypeFireRing:
		rngrBuildFireRing(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case RangerTypeCanoeRack:
		rngrBuildCanoeRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case RangerTypeBearLocker:
		rngrBuildBearLocker(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case RangerTypePicnicShelter:
		rngrBuildPicnicShelter(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case RangerTypeRangerOutpost:
		rngrBuildRangerOutpost(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := rngrSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type rngrSlot struct {
		name         string
		builder      *rngrMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []rngrSlot{
		{
			name:      "cedar_log",
			builder:   &bs.cedarLog,
			color:     math3d.Vec4{X: pal.cedarLogRGB[0], Y: pal.cedarLogRGB[1], Z: pal.cedarLogRGB[2], W: 1.0},
			roughness: pal.cedarLogRough,
			metallic:  0.02,
		},
		{
			name:      "plank_wood",
			builder:   &bs.plankWood,
			color:     math3d.Vec4{X: pal.plankWoodRGB[0], Y: pal.plankWoodRGB[1], Z: pal.plankWoodRGB[2], W: 1.0},
			roughness: 0.70,
			metallic:  0.02,
		},
		{
			name:      "forest_metal",
			builder:   &bs.forestMetal,
			color:     math3d.Vec4{X: pal.forestMetalRGB[0], Y: pal.forestMetalRGB[1], Z: pal.forestMetalRGB[2], W: 1.0},
			roughness: 0.42,
			metallic:  0.56,
		},
		{
			name:      "galvanized_roof",
			builder:   &bs.galvRoof,
			color:     math3d.Vec4{X: pal.galvRoofRGB[0], Y: pal.galvRoofRGB[1], Z: pal.galvRoofRGB[2], W: 1.0},
			roughness: pal.galvRoofRough,
			metallic:  pal.galvRoofMetal,
		},
		{
			name:      "river_stone",
			builder:   &bs.riverStone,
			color:     math3d.Vec4{X: pal.riverStoneRGB[0], Y: pal.riverStoneRGB[1], Z: pal.riverStoneRGB[2], W: 1.0},
			roughness: 0.88,
			metallic:  0.02,
		},
		{
			name:      "dark_iron",
			builder:   &bs.darkIron,
			color:     math3d.Vec4{X: pal.darkIronRGB[0], Y: pal.darkIronRGB[1], Z: pal.darkIronRGB[2], W: 1.0},
			roughness: 0.48,
			metallic:  0.82,
		},
		{
			name:      "trail_map",
			builder:   &bs.trailMap,
			color:     math3d.Vec4{X: pal.trailMapRGB[0], Y: pal.trailMapRGB[1], Z: pal.trailMapRGB[2], W: 1.0},
			roughness: 0.52,
			metallic:  0.02,
		},
		{
			name:      "birch_hull",
			builder:   &bs.birchHull,
			color:     math3d.Vec4{X: pal.birchHullRGB[0], Y: pal.birchHullRGB[1], Z: pal.birchHullRGB[2], W: 1.0},
			roughness: 0.34,
			metallic:  0.04,
		},
		{
			name:      "earth_pad",
			builder:   &bs.earthPad,
			color:     math3d.Vec4{X: pal.earthPadRGB[0], Y: pal.earthPadRGB[1], Z: pal.earthPadRGB[2], W: 1.0},
			roughness: 0.94,
			metallic:  0.0,
		},
		{
			name:         "cabin_glass",
			builder:      &bs.cabinGlass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.36},
			roughness:    0.06,
			metallic:     0.08,
			transmission: 0.78,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "ember_glow",
			builder:   &bs.emberGlow,
			color:     math3d.Vec4{X: pal.emberRGB[0], Y: pal.emberRGB[1], Z: pal.emberRGB[2], W: 1.0},
			roughness: 0.22,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.emberRGB[0] * pal.emberGain,
				Y: pal.emberRGB[1] * pal.emberGain,
				Z: pal.emberRGB[2] * pal.emberGain,
			},
		},
		{
			name:      "lantern_glow",
			builder:   &bs.lanternGlow,
			color:     math3d.Vec4{X: pal.lanternRGB[0], Y: pal.lanternRGB[1], Z: pal.lanternRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.lanternRGB[0] * pal.lanternGain,
				Y: pal.lanternRGB[1] * pal.lanternGain,
				Z: pal.lanternRGB[2] * pal.lanternGain,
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
			return nil, RangerReport{}, fmt.Errorf("scene: ranger %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, RangerReport{}, fmt.Errorf("scene: ranger %q produced no geometry", norm.preset)
	}

	nodeName := "ranger_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, RangerReport{}, err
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

	report := RangerReport{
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
// 1. lookout-tower: elevated USFS-style timber fire-lookout tower with battered
//    legs, X-bracing, zigzag staircase, cantilevered catwalk, 360-deg glazed
//    observation cab, Osborne firefinder stand, hip roof, and weather mast
// -----------------------------------------------------------------------------

func rngrBuildLookoutTower(bs *rngrBuilderSet, w, d, h float64, rng *rngrRNG) {
	deckY := h * 0.64
	baseSpan := min(w, d) * 0.72
	topSpan := min(w, d) * 0.46
	hb := baseSpan * 0.5
	ht := topSpan * 0.5

	// Four river-stone concrete footing piers at base corners.
	corners := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	for _, c := range corners {
		bx, bz := c[0]*hb, c[1]*hb
		bs.riverStone.AddBox(bx-0.34, 0, bz-0.34, bx+0.34, 0.36, bz+0.34)
		bs.darkIron.AddBox(bx-0.18, 0.36, bz-0.18, bx+0.18, 0.44, bz+0.18)
	}

	// Four battered heavy cedar corner legs rising from piers to the observation deck.
	legPos := func(cornerIdx int, frac float64) [3]float64 {
		c := corners[cornerIdx]
		s := hb + (ht-hb)*frac
		return [3]float64{c[0] * s, 0.36 + (deckY-0.36)*frac, c[1] * s}
	}
	for i := range 4 {
		pBot := legPos(i, 0)
		pTop := legPos(i, 1)
		bs.cedarLog.AddBeamBetween(pBot, pTop, 0.22, 0.22)
	}

	// Horizontal girts and diagonal X-bracing across 3 structural bays.
	bays := 3
	for bIdx := range bays {
		f0 := float64(bIdx) / float64(bays)
		f1 := float64(bIdx+1) / float64(bays)
		for side := range 4 {
			next := (side + 1) % 4
			a0 := legPos(side, f0)
			b0 := legPos(next, f0)
			a1 := legPos(side, f1)
			b1 := legPos(next, f1)

			// Horizontal girt at top of bay.
			bs.cedarLog.AddBeamBetween(a1, b1, 0.14, 0.16)
			// Crossed X-braces.
			bs.cedarLog.AddBeamBetween(a0, b1, 0.09, 0.10)
			bs.cedarLog.AddBeamBetween(b0, a1, 0.09, 0.10)
			// Iron gusset plate at brace intersection.
			mid := rngrVecScale(rngrVecAdd(rngrVecAdd(a0, b0), rngrVecAdd(a1, b1)), 0.25)
			bs.darkIron.AddBox(mid[0]-0.10, mid[1]-0.10, mid[2]-0.10, mid[0]+0.10, mid[1]+0.10, mid[2]+0.10)
		}
	}

	// Multi-flight zigzag interior staircase climbing from ground pad up to the deck.
	bs.earthPad.AddBox(-hb-0.45, 0, -hb-0.45, hb+0.45, 0.06, hb+0.45)
	flights := 4
	flightH := deckY / float64(flights)
	for fl := range flights {
		y0 := 0.06 + float64(fl)*flightH
		y1 := y0 + flightH
		frac0 := float64(fl) / float64(flights)
		span := (hb + (ht-hb)*frac0) * 0.56
		zOff := -span * 0.45
		if fl%2 == 1 {
			zOff = span * 0.45
		}
		xStart, xEnd := -span*0.65, span*0.65
		if fl%2 == 1 {
			xStart, xEnd = xEnd, xStart
		}
		// Landing platform at top of each flight.
		if fl < flights-1 {
			lx0, lx1 := xEnd-0.38, xEnd+0.38
			bs.plankWood.AddBox(lx0, y1-0.06, -span*0.75, lx1, y1, span*0.75)
			// Landing posts.
			bs.cedarLog.AddBox(lx0, y1, -span*0.72, lx0+0.08, y1+0.92, -span*0.64)
			bs.cedarLog.AddBox(lx0, y1, span*0.64, lx0+0.08, y1+0.92, span*0.72)
		}
		// Stringers and treads.
		bs.cedarLog.AddBeamBetween([3]float64{xStart, y0, zOff - 0.30}, [3]float64{xEnd, y1, zOff - 0.30}, 0.07, 0.14)
		bs.cedarLog.AddBeamBetween([3]float64{xStart, y0, zOff + 0.30}, [3]float64{xEnd, y1, zOff + 0.30}, 0.07, 0.14)
		// Handrails.
		bs.cedarLog.AddBeamBetween([3]float64{xStart, y0 + 0.85, zOff - 0.30}, [3]float64{xEnd, y1 + 0.85, zOff - 0.30}, 0.05, 0.05)
		bs.cedarLog.AddBeamBetween([3]float64{xStart, y0 + 0.85, zOff + 0.30}, [3]float64{xEnd, y1 + 0.85, zOff + 0.30}, 0.05, 0.05)

		steps := 7
		for st := range steps {
			t := (float64(st) + 0.5) / float64(steps)
			sx := xStart + (xEnd-xStart)*t
			sy := y0 + (y1-y0)*t
			bs.plankWood.AddBox(sx-0.12, sy-0.03, zOff-0.32, sx+0.12, sy+0.02, zOff+0.32)
		}
	}

	// Cantilevered observation catwalk platform with diagonal knee brackets.
	catHalf := min(w, d) * 0.46
	bs.cedarLog.AddBox(-catHalf, deckY-0.16, -catHalf, catHalf, deckY, catHalf)
	bs.plankWood.AddBox(-catHalf-0.04, deckY, -catHalf-0.04, catHalf+0.04, deckY+0.07, catHalf+0.04)
	for _, c := range corners {
		bs.cedarLog.AddBeamBetween(
			[3]float64{c[0] * ht, deckY - 0.95, c[1] * ht},
			[3]float64{c[0] * (catHalf - 0.12), deckY - 0.08, c[1] * (catHalf - 0.12)},
			0.11, 0.11,
		)
	}

	// Perimeter catwalk safety railing with corner/intermediate posts and dual rails.
	railH := 1.02
	railY := deckY + 0.07
	postCount := 5
	for i := range postCount {
		t := -catHalf + 0.08 + (2*catHalf-0.16)*float64(i)/float64(postCount-1)
		// Front & back posts
		bs.cedarLog.AddBox(t-0.04, railY, catHalf-0.08, t+0.04, railY+railH, catHalf)
		bs.cedarLog.AddBox(t-0.04, railY, -catHalf, t+0.04, railY+railH, -catHalf+0.08)
		// Left & right posts
		if i > 0 && i < postCount-1 {
			bs.cedarLog.AddBox(-catHalf, railY, t-0.04, -catHalf+0.08, railY+railH, t+0.04)
			bs.cedarLog.AddBox(catHalf-0.08, railY, t-0.04, catHalf, railY+railH, t+0.04)
		}
	}
	for _, ry := range []float64{railY + railH - 0.04, railY + railH*0.52} {
		bs.plankWood.AddBox(-catHalf, ry, catHalf-0.08, catHalf, ry+0.06, catHalf+0.02)
		bs.plankWood.AddBox(-catHalf, ry, -catHalf-0.02, catHalf, ry+0.06, -catHalf+0.08)
		bs.plankWood.AddBox(-catHalf-0.02, ry, -catHalf, -catHalf+0.08, ry+0.06, catHalf)
		bs.plankWood.AddBox(catHalf-0.08, ry, -catHalf, catHalf+0.02, ry+0.06, catHalf)
	}

	// Glazed 360-degree observation cab sitting centered on the deck.
	cabHalf := catHalf * 0.64
	cabY0 := deckY + 0.07
	cabH := h * 0.22
	cabY1 := cabY0 + cabH
	waistY := cabY0 + cabH*0.38

	// Lower wood wainscoting & painted forest-green corner trim.
	bs.plankWood.AddBox(-cabHalf, cabY0, -cabHalf, cabHalf, waistY, cabHalf)
	bs.forestMetal.AddBox(-cabHalf-0.03, waistY-0.06, -cabHalf-0.03, cabHalf+0.03, waistY+0.04, cabHalf+0.03)
	// Upper frieze fascia below eaves.
	bs.forestMetal.AddBox(-cabHalf-0.03, cabY1-0.14, -cabHalf-0.03, cabHalf+0.03, cabY1, cabHalf+0.03)

	// Corner mullions, intermediate window dividers, and clear 360-degree glass panes.
	for _, c := range corners {
		bs.cedarLog.AddBox(c[0]*cabHalf-0.06, waistY, c[1]*cabHalf-0.06, c[0]*cabHalf+0.06, cabY1, c[1]*cabHalf+0.06)
	}
	// Front, back, left, right window glass + mullions.
	winY0, winY1 := waistY+0.04, cabY1-0.14
	bs.cabinGlass.AddBox(-cabHalf+0.08, winY0, cabHalf-0.03, cabHalf-0.08, winY1, cabHalf+0.01)
	bs.cabinGlass.AddBox(-cabHalf+0.08, winY0, -cabHalf-0.01, cabHalf-0.08, winY1, -cabHalf+0.03)
	bs.cabinGlass.AddBox(-cabHalf-0.01, winY0, -cabHalf+0.08, -cabHalf+0.03, winY1, cabHalf-0.08)
	bs.cabinGlass.AddBox(cabHalf-0.03, winY0, -cabHalf+0.08, cabHalf+0.01, winY1, cabHalf-0.08)

	for _, off := range []float64{-cabHalf * 0.34, cabHalf * 0.34} {
		bs.cedarLog.AddBox(off-0.03, winY0, cabHalf-0.05, off+0.03, winY1, cabHalf+0.04)
		bs.cedarLog.AddBox(off-0.03, winY0, -cabHalf-0.04, off+0.03, winY1, -cabHalf+0.05)
		bs.cedarLog.AddBox(-cabHalf-0.04, winY0, off-0.03, -cabHalf+0.05, winY1, off+0.03)
		bs.cedarLog.AddBox(cabHalf-0.05, winY0, off-0.03, cabHalf+0.04, winY1, off+0.03)
	}

	// Interior Osborne firefinder azimuth table on central pedestal + warm hanging cab lantern.
	bs.cedarLog.AddBox(-0.28, cabY0+0.02, -0.28, 0.28, cabY0+0.96, 0.28)
	bs.trailMap.AddCylinder(0, cabY0+0.96, 0, 0.42, 0.42, 0.06, 12, true, true)
	bs.darkIron.AddCylinder(0, cabY0+1.02, 0, 0.38, 0.38, 0.04, 12, false, true)
	// Warm cab ceiling lantern visible through windows.
	bs.darkIron.AddCylinder(0, cabY1-0.46, 0, 0.02, 0.02, 0.32, 6, true, true)
	bs.lanternGlow.AddSphere([3]float64{0, cabY1 - 0.52, 0}, 0.14, 0.16, 0.14, 6, 8)

	// Wide overhanging pyramidal hip roof with galvanized metal roofing.
	roofSpan := catHalf * 1.92
	roofPeakH := h - cabY1 - 0.85
	if roofPeakH < 0.85 {
		roofPeakH = 0.85
	}
	bs.galvRoof.addPyramidRoof(0, cabY1+0.04, 0, roofSpan, roofSpan, roofPeakH, 0.12)
	// Roof ridge finial & lightning rod + weather anemometer mast.
	peakY := cabY1 + 0.04 + roofPeakH
	bs.darkIron.AddCylinder(0, peakY-0.05, 0, 0.045, 0.018, 0.90, 8, true, true)
	// Crossed anemometer arms & cups at mast top.
	anemY := peakY + 0.62
	angOff := rng.RangeF(0, math.Pi*0.5)
	for i := range 3 {
		a := angOff + float64(i)*2.0*math.Pi/3.0
		tip := [3]float64{math.Cos(a) * 0.28, anemY, math.Sin(a) * 0.28}
		bs.darkIron.AddCylinderBetween([3]float64{0, anemY, 0}, tip, 0.012, 0.012, 6, true, true)
		bs.galvRoof.AddSphere(tip, 0.045, 0.045, 0.045, 4, 6)
	}
	// Exterior solar panel & radio whip antenna on south-east eave.
	bs.darkIron.AddOrientedBox([3]float64{cabHalf + 0.45, cabY1 + 0.18, 0}, [3]float64{0.62, 0.04, 0.90}, 0, 0, -0.52)
	bs.forestMetal.AddOrientedBox([3]float64{cabHalf + 0.47, cabY1 + 0.21, 0}, [3]float64{0.56, 0.02, 0.82}, 0, 0, -0.52)
}

// -----------------------------------------------------------------------------
// 2. ranger-cabin: saddle-notched log ranger station cabin with river-stone
//    foundation & chimney, covered front porch, plank door, porch lantern,
//    multipane windows with shutters, and standing-seam galvanized gable roof
// -----------------------------------------------------------------------------

func rngrBuildRangerCabin(bs *rngrBuilderSet, w, d, h float64, rng *rngrRNG) {
	hw, hd := w*0.5, d*0.5
	foundH := 0.36
	porchDepth := d * 0.26
	bodyZ0 := -hd + 0.35
	bodyZ1 := hd - porchDepth
	bodyX0 := -hw + 0.45
	bodyX1 := hw - 0.45
	wallTopY := h * 0.62

	// River-stone foundation plinth beneath cabin and porch.
	bs.riverStone.AddBox(bodyX0-0.12, 0, bodyZ0-0.12, bodyX1+0.12, foundH, hd-0.12)
	// Front wooden porch deck & two broad entry steps.
	bs.plankWood.AddBox(bodyX0-0.08, foundH, bodyZ1, bodyX1+0.08, foundH+0.08, hd-0.06)
	bs.plankWood.AddBox(-0.85, foundH*0.52, hd-0.06, 0.85, foundH*0.52+0.08, hd+0.26)
	bs.plankWood.AddBox(-0.85, 0, hd+0.26, 0.85, 0.14, hd+0.56)

	// Stacked horizontal saddle-notched cedar logs for the 4 cabin walls.
	logR := 0.115
	courseStep := logR * 1.82
	courses := int((wallTopY - foundH) / courseStep)
	if courses < 8 {
		courses = 8
	}
	overhang := 0.24
	for c := range courses {
		ly := foundH + logR + float64(c)*courseStep
		// Front and back walls (extending past corners for saddle-notch joints).
		bs.cedarLog.AddCylinderBetween([3]float64{bodyX0 - overhang, ly, bodyZ0}, [3]float64{bodyX1 + overhang, ly, bodyZ0}, logR, logR, 8, true, true)
		bs.cedarLog.AddCylinderBetween([3]float64{bodyX0 - overhang, ly, bodyZ1}, [3]float64{bodyX1 + overhang, ly, bodyZ1}, logR, logR, 8, true, true)
		// Left and right walls (offset vertically by half a log course).
		lySide := ly + courseStep*0.5
		if lySide < wallTopY {
			bs.cedarLog.AddCylinderBetween([3]float64{bodyX0, lySide, bodyZ0 - overhang}, [3]float64{bodyX0, lySide, bodyZ1 + overhang}, logR, logR, 8, true, true)
			bs.cedarLog.AddCylinderBetween([3]float64{bodyX1, lySide, bodyZ0 - overhang}, [3]float64{bodyX1, lySide, bodyZ1 + overhang}, logR, logR, 8, true, true)
		}
	}

	// Front gable and rear gable log infill triangles.
	ridgeH := h - wallTopY - 0.14
	gableCourses := 5
	for g := range gableCourses {
		t := (float64(g) + 0.5) / float64(gableCourses)
		gy := wallTopY + t*ridgeH*0.88
		halfSpan := (bodyX1 - bodyX0) * 0.5 * (1.0 - t)
		if halfSpan > 0.25 {
			bs.cedarLog.AddCylinderBetween([3]float64{-halfSpan, gy, bodyZ0}, [3]float64{halfSpan, gy, bodyZ0}, logR*0.85, logR*0.85, 8, true, true)
			bs.cedarLog.AddCylinderBetween([3]float64{-halfSpan, gy, bodyZ1}, [3]float64{halfSpan, gy, bodyZ1}, logR*0.85, logR*0.85, 8, true, true)
		}
	}

	// Front plank door with timber frame, iron hinges, handle, and ranger shield sign.
	doorW, doorH := 0.96, 1.98
	doorY0 := foundH + 0.08
	bs.cedarLog.AddBox(-doorW*0.5-0.08, doorY0, bodyZ1-0.06, doorW*0.5+0.08, doorY0+doorH+0.08, bodyZ1+0.12)
	bs.plankWood.AddBox(-doorW*0.5, doorY0, bodyZ1-0.02, doorW*0.5, doorY0+doorH, bodyZ1+0.09)
	bs.darkIron.AddBox(doorW*0.32, doorY0+0.92, bodyZ1+0.09, doorW*0.38, doorY0+1.10, bodyZ1+0.15)
	// Ranger station sign above door.
	bs.forestMetal.AddBox(-0.72, doorY0+doorH+0.14, bodyZ1+0.06, 0.72, doorY0+doorH+0.42, bodyZ1+0.13)
	bs.trailMap.AddBox(-0.64, doorY0+doorH+0.20, bodyZ1+0.13, 0.64, doorY0+doorH+0.36, bodyZ1+0.15)

	// Warm glowing porch lantern mounted beside the front door.
	lanX := doorW*0.5 + 0.28
	lanY := doorY0 + 1.66
	bs.darkIron.AddBox(lanX-0.04, lanY, bodyZ1+0.06, lanX+0.04, lanY+0.06, bodyZ1+0.24)
	bs.darkIron.AddCylinder(lanX, lanY-0.22, bodyZ1+0.22, 0.09, 0.06, 0.05, 8, true, true)
	bs.lanternGlow.AddCylinder(lanX, lanY-0.17, bodyZ1+0.22, 0.065, 0.065, 0.16, 8, true, true)
	bs.darkIron.AddCylinder(lanX, lanY-0.01, bodyZ1+0.22, 0.10, 0.04, 0.06, 8, true, true)

	// Multipane windows on front and side walls with forest-green shutters.
	addWindow := func(wx, wy, wz, ww, wh float64, onXWall bool) {
		if !onXWall {
			bs.cedarLog.AddBox(wx-ww*0.5-0.06, wy-wh*0.5-0.06, wz-0.06, wx+ww*0.5+0.06, wy+wh*0.5+0.06, wz+0.12)
			bs.cabinGlass.AddBox(wx-ww*0.5, wy-wh*0.5, wz+0.02, wx+ww*0.5, wy+wh*0.5, wz+0.07)
			// Cross mullions.
			bs.cedarLog.AddBox(wx-0.025, wy-wh*0.5, wz+0.04, wx+0.025, wy+wh*0.5, wz+0.10)
			bs.cedarLog.AddBox(wx-ww*0.5, wy-0.025, wz+0.04, wx+ww*0.5, wy+0.025, wz+0.10)
			// Shutters.
			bs.forestMetal.AddBox(wx-ww*0.5-0.32, wy-wh*0.5, wz+0.07, wx-ww*0.5-0.07, wy+wh*0.5, wz+0.12)
			bs.forestMetal.AddBox(wx+ww*0.5+0.07, wy-wh*0.5, wz+0.07, wx+ww*0.5+0.32, wy+wh*0.5, wz+0.12)
		} else {
			bs.cedarLog.AddBox(wx-0.06, wy-wh*0.5-0.06, wz-ww*0.5-0.06, wx+0.12, wy+wh*0.5+0.06, wz+ww*0.5+0.06)
			bs.cabinGlass.AddBox(wx+0.02, wy-wh*0.5, wz-ww*0.5, wx+0.07, wy+wh*0.5, wz+ww*0.5)
			bs.cedarLog.AddBox(wx+0.04, wy-wh*0.5, wz-0.025, wx+0.10, wy+wh*0.5, wz+0.025)
			bs.cedarLog.AddBox(wx+0.04, wy-0.025, wz-ww*0.5, wx+0.10, wy+0.025, wz+ww*0.5)
		}
	}
	winY := foundH + 1.38
	addWindow(bodyX0+1.05, winY, bodyZ1, 0.86, 0.92, false)
	addWindow(bodyX1-1.05, winY, bodyZ1, 0.86, 0.92, false)
	addWindow(bodyX0-0.04, winY, 0.5*(bodyZ0+bodyZ1), 1.05, 0.92, true)

	// Covered front porch posts, header beam, railing, and rustic wooden bench.
	porchZ := hd - 0.16
	for _, px := range []float64{bodyX0 + 0.08, -0.92, 0.92, bodyX1 - 0.08} {
		bs.cedarLog.AddCylinder(px, foundH+0.08, porchZ, 0.09, 0.085, wallTopY-foundH-0.08, 8, true, true)
	}
	bs.cedarLog.AddBox(bodyX0-0.05, wallTopY-0.14, porchZ-0.10, bodyX1+0.05, wallTopY+0.04, porchZ+0.10)
	// Porch railings on left and right of entry steps.
	for _, seg := range [][2]float64{{bodyX0 + 0.08, -0.92}, {0.92, bodyX1 - 0.08}} {
		bs.plankWood.AddBox(seg[0], foundH+0.92, porchZ-0.04, seg[1], foundH+0.98, porchZ+0.04)
		bs.plankWood.AddBox(seg[0], foundH+0.22, porchZ-0.03, seg[1], foundH+0.27, porchZ+0.03)
		balusters := 5
		for i := 1; i < balusters; i++ {
			bx := seg[0] + (seg[1]-seg[0])*float64(i)/float64(balusters)
			bs.cedarLog.AddBox(bx-0.025, foundH+0.27, porchZ-0.025, bx+0.025, foundH+0.92, porchZ+0.025)
		}
	}

	// River-stone chimney rising along the right exterior wall with cap.
	chimX := bodyX1 + 0.14
	chimZ := 0.5*(bodyZ0+bodyZ1) + rng.RangeF(-0.18, 0.18)
	bs.riverStone.AddBox(chimX-0.22, 0, chimZ-0.56, chimX+0.42, wallTopY+0.10, chimZ+0.56)
	bs.riverStone.AddBox(chimX-0.16, wallTopY+0.10, chimZ-0.38, chimX+0.34, h+0.18, chimZ+0.38)
	bs.darkIron.AddBox(chimX-0.20, h+0.18, chimZ-0.42, chimX+0.38, h+0.26, chimZ+0.42)

	// Gabled standing-seam galvanized metal roof extending over the front porch.
	roofSpanX := (bodyX1 - bodyX0) + 1.05
	roofSpanZ := (hd - bodyZ0) + 0.85
	roofCenterZ := 0.5 * (bodyZ0 + hd)
	bs.galvRoof.addGableRoofSlab(0, wallTopY-0.04, roofCenterZ, roofSpanX, roofSpanZ, ridgeH, 0.11, true)
	// Exposed cedar ridge beam projecting past front and back gables.
	bs.cedarLog.AddCylinderBetween([3]float64{0, wallTopY + ridgeH - 0.14, bodyZ0 - 0.52}, [3]float64{0, wallTopY + ridgeH - 0.14, hd + 0.45}, 0.09, 0.09, 8, true, true)
}

// -----------------------------------------------------------------------------
// 3. trailhead-kiosk: covered national-park trailhead information board with
//    stone footings, notched cedar posts, knee braces, gabled metal roof,
//    painted topographic trail map behind glass, and park header sign
// -----------------------------------------------------------------------------

func rngrBuildTrailheadKiosk(bs *rngrBuilderSet, w, d, h float64, rng *rngrRNG) {
	hw := w * 0.5
	postX := hw * 0.72
	eaveY := h * 0.74
	ridgeH := h - eaveY

	// Twin river-stone footing plinths supporting heavy cedar timber posts.
	for _, s := range []float64{-1, 1} {
		px := s * postX
		bs.riverStone.AddBox(px-0.24, 0, -0.26, px+0.24, 0.34, 0.26)
		bs.cedarLog.AddCylinder(px, 0.34, 0, 0.11, 0.105, eaveY-0.34, 10, true, true)
		// Diagonal knee braces up to the top header beam.
		bs.cedarLog.AddBeamBetween([3]float64{px, eaveY - 0.62, 0}, [3]float64{px - s*0.48, eaveY - 0.08, 0}, 0.08, 0.09)
		bs.cedarLog.AddBeamBetween([3]float64{px, eaveY - 0.52, 0}, [3]float64{px, eaveY - 0.06, 0.42}, 0.07, 0.08)
		bs.cedarLog.AddBeamBetween([3]float64{px, eaveY - 0.52, 0}, [3]float64{px, eaveY - 0.06, -0.42}, 0.07, 0.08)
	}

	// Horizontal timber tie beams & roof rafters.
	bs.cedarLog.AddBox(-postX-0.25, eaveY-0.14, -0.10, postX+0.25, eaveY+0.02, 0.10)
	bs.cedarLog.AddBox(-postX-0.22, eaveY-0.08, -d*0.44, postX+0.22, eaveY+0.02, -d*0.36)
	bs.cedarLog.AddBox(-postX-0.22, eaveY-0.08, d*0.36, postX+0.22, eaveY+0.02, d*0.44)

	// Gabled galvanized shelter roof.
	bs.galvRoof.addGableRoofSlab(0, eaveY-0.02, 0, w, d, ridgeH, 0.08, false)
	// Timber fascia trim on front & back eaves.
	bs.plankWood.AddBox(-hw, eaveY-0.08, d*0.5-0.04, hw, eaveY+0.02, d*0.5+0.03)
	bs.plankWood.AddBox(-hw, eaveY-0.08, -d*0.5-0.03, hw, eaveY+0.02, -d*0.5+0.04)

	// Central double-sided cedar display case with painted wood topographic trail map.
	caseX := postX - 0.12
	caseY0, caseY1 := 0.86, eaveY-0.36
	bs.cedarLog.AddBox(-caseX, caseY0, -0.11, caseX, caseY1, 0.11)
	// Painted trail map backing boards (front & back).
	bs.trailMap.AddBox(-caseX+0.09, caseY0+0.09, 0.10, caseX-0.09, caseY1-0.09, 0.13)
	bs.trailMap.AddBox(-caseX+0.09, caseY0+0.09, -0.13, caseX-0.09, caseY1-0.09, -0.10)
	// Raised stylized contour / trail ridge bands on the front map.
	for i := range 3 {
		ry := caseY0 + 0.24 + float64(i)*0.22 + rng.RangeF(-0.02, 0.02)
		rx0 := -caseX + 0.22 + float64(i)*0.12
		rx1 := caseX - 0.22 - float64(2-i)*0.10
		bs.forestMetal.AddBox(rx0, ry, 0.13, rx1, ry+0.035, 0.145)
	}
	// Clear protective glass front panel.
	bs.cabinGlass.AddBox(-caseX+0.07, caseY0+0.07, 0.148, caseX-0.07, caseY1-0.07, 0.162)

	// Forest-green painted metal park header sign above the map case.
	bs.forestMetal.AddBox(-caseX, caseY1+0.04, -0.06, caseX, caseY1+0.28, 0.06)
	bs.trailMap.AddBox(-caseX+0.12, caseY1+0.11, 0.06, caseX-0.12, caseY1+0.21, 0.075)

	// Weatherproof metal brochure dispenser box mounted on the right post.
	bs.forestMetal.AddBox(postX+0.09, 1.04, -0.09, postX+0.24, 1.38, 0.09)
	bs.galvRoof.AddOrientedBox([3]float64{postX + 0.165, 1.40, 0}, [3]float64{0.19, 0.025, 0.22}, 0, 0, -0.25)

	// Warm downlight under the ridge illuminating the map board.
	bs.darkIron.AddCylinder(0, eaveY+ridgeH*0.58, 0.22, 0.07, 0.04, 0.08, 8, true, true)
	bs.lanternGlow.AddSphere([3]float64{0, eaveY + ridgeH*0.54, 0.22}, 0.055, 0.045, 0.055, 5, 8)
}

// -----------------------------------------------------------------------------
// 4. fire-ring: circular river-stone campfire ring with glowing ember bed,
//    charred crossed logs, swing-away iron cooking grate, split-log benches,
//    and stacked firewood pile
// -----------------------------------------------------------------------------

func rngrBuildFireRing(bs *rngrBuilderSet, w, d, h float64, rng *rngrRNG) {
	ringR := min(w, d) * 0.24
	if ringR < 0.52 {
		ringR = 0.52
	}

	// Compacted gravel/earth hearth clearing pad.
	bs.earthPad.AddCylinder(0, 0, 0, min(w, d)*0.48, min(w, d)*0.46, 0.05, 20, true, true)

	// Two courses of irregular river stones forming the circular fire ring.
	stonesPerCourse := 14
	for course := range 2 {
		cy := 0.13 + float64(course)*0.17
		angOffset := float64(course) * (math.Pi / float64(stonesPerCourse))
		for i := range stonesPerCourse {
			a := angOffset + 2.0*math.Pi*float64(i)/float64(stonesPerCourse)
			rJit := ringR + rng.RangeF(-0.03, 0.03)
			sx := math.Cos(a) * rJit
			sz := math.Sin(a) * rJit
			sw := rng.RangeF(0.14, 0.19)
			sh := rng.RangeF(0.09, 0.13)
			sd := rng.RangeF(0.12, 0.16)
			bs.riverStone.AddSphere([3]float64{sx, cy, sz}, sw, sh, sd, 5, 7)
		}
	}

	// Ash mound & glowing campfire ember bed inside the ring.
	bs.earthPad.AddCylinder(0, 0.05, 0, ringR*0.76, ringR*0.54, 0.12, 14, false, true)
	emberCount := 12
	for i := range emberCount {
		a := 2.0*math.Pi*float64(i)/float64(emberCount) + rng.RangeF(-0.2, 0.2)
		er := rng.RangeF(0.04, ringR*0.52)
		ex, ez := math.Cos(a)*er, math.Sin(a)*er
		bs.emberGlow.AddSphere([3]float64{ex, 0.17 + rng.RangeF(0, 0.05), ez}, rng.RangeF(0.06, 0.11), rng.RangeF(0.04, 0.07), rng.RangeF(0.06, 0.10), 4, 6)
	}
	// Central glowing ember core.
	bs.emberGlow.AddSphere([3]float64{0, 0.20, 0}, ringR*0.32, 0.10, ringR*0.32, 5, 8)

	// Crossed charred cedar firewood logs arranged in a teepee/star lay.
	for i := range 5 {
		a := float64(i)*2.0*math.Pi/5.0 + rng.RangeF(-0.15, 0.15)
		p0 := [3]float64{math.Cos(a) * ringR * 0.62, 0.15, math.Sin(a) * ringR * 0.62}
		p1 := [3]float64{-math.Cos(a) * 0.10, 0.42 + rng.RangeF(0, 0.08), -math.Sin(a) * 0.10}
		bs.cedarLog.AddCylinderBetween(p0, p1, 0.055, 0.045, 7, true, true)
	}

	// Forged dark-iron swing-away cooking grate mounted on a vertical anchor post.
	postX := ringR + 0.16
	bs.darkIron.AddCylinder(postX, 0.04, 0, 0.028, 0.028, min(h, 0.96), 8, true, true)
	grateY := 0.54
	bs.darkIron.AddBox(0.06, grateY-0.02, -0.26, postX+0.02, grateY+0.02, -0.22)
	bs.darkIron.AddBox(0.06, grateY-0.02, 0.22, postX+0.02, grateY+0.02, 0.26)
	bs.darkIron.AddBox(0.06, grateY-0.02, -0.26, 0.10, grateY+0.02, 0.26)
	bs.darkIron.AddBox(postX-0.04, grateY-0.02, -0.26, postX, grateY+0.02, 0.26)
	for g := range 6 {
		gz := -0.20 + float64(g)*0.08
		bs.darkIron.AddCylinderBetween([3]float64{0.08, grateY, gz}, [3]float64{postX - 0.02, grateY, gz}, 0.010, 0.010, 6, true, true)
	}

	// Two split-log camp benches positioned around the fire ring.
	benchDist := ringR + 0.72
	for _, bSpec := range [][2]float64{{-0.45, benchDist}, {2.65, benchDist}} {
		ang := bSpec[0]
		bx := math.Cos(ang) * bSpec[1]
		bz := math.Sin(ang) * bSpec[1]
		rotY := -ang + math.Pi*0.5
		// Seat plank & notched log feet.
		bs.plankWood.AddOrientedBox([3]float64{bx, 0.42, bz}, [3]float64{1.28, 0.11, 0.34}, 0, rotY, 0)
		for _, lx := range []float64{-0.44, 0.44} {
			footOff := rngrRotEuler([3]float64{lx, 0, 0}, 0, rotY, 0)
			bs.cedarLog.AddCylinder(bx+footOff[0], 0.04, bz+footOff[2], 0.11, 0.10, 0.34, 8, true, true)
		}
	}

	// Small neat firewood stack opposite the grate.
	stackX, stackZ := -ringR-0.68, -0.22
	for row := range 3 {
		nLogs := 4 - row
		for j := range nLogs {
			lz := stackZ + (float64(j)-float64(nLogs-1)*0.5)*0.14
			ly := 0.11 + float64(row)*0.11
			bs.cedarLog.AddCylinderBetween([3]float64{stackX - 0.28, ly, lz}, [3]float64{stackX + 0.28, ly, lz}, 0.06, 0.055, 7, true, true)
		}
	}
}

// -----------------------------------------------------------------------------
// 5. canoe-rack: heavy timber A-frame lakeside canoe storage rack holding two
//    sculpted birch/cedar canoes with curved hulls, gunwales, thwarts, and
//    leaning wooden paddles
// -----------------------------------------------------------------------------

func rngrBuildCanoeRack(bs *rngrBuilderSet, w, d, h float64, rng *rngrRNG) {
	postX := w * 0.30
	hd := d * 0.5

	// Twin cedar timber A-frame uprights on stone footing pads with horizontal arms.
	for _, s := range []float64{-1, 1} {
		px := s * postX
		bs.riverStone.AddBox(px-0.22, 0, -hd*0.62, px+0.22, 0.16, hd*0.62)
		// Main vertical upright post.
		bs.cedarLog.AddBox(px-0.09, 0.16, -0.09, px+0.09, h-0.12, 0.09)
		// Front & rear angled A-frame stabilizer legs.
		bs.cedarLog.AddBeamBetween([3]float64{px, 0.16, -hd * 0.54}, [3]float64{px, h * 0.84, -0.06}, 0.09, 0.09)
		bs.cedarLog.AddBeamBetween([3]float64{px, 0.16, hd * 0.54}, [3]float64{px, h * 0.84, 0.06}, 0.09, 0.09)
		// Two tiers of cantilevered canoe cradle arms.
		for _, ay := range []float64{h * 0.36, h * 0.72} {
			bs.cedarLog.AddBox(px-0.07, ay-0.06, -hd*0.72, px+0.07, ay+0.06, hd*0.72)
			// Knee braces under cradle arms.
			bs.cedarLog.AddBeamBetween([3]float64{px, ay - 0.36, 0}, [3]float64{px, ay - 0.04, hd * 0.50}, 0.06, 0.06)
			bs.cedarLog.AddBeamBetween([3]float64{px, ay - 0.36, 0}, [3]float64{px, ay - 0.04, -hd * 0.50}, 0.06, 0.06)
			// Iron tie strap.
			bs.darkIron.AddBox(px-0.10, ay-0.07, -0.10, px+0.10, ay+0.07, 0.10)
		}
	}
	// Longitudinal spine & diagonal sway braces tying the two uprights together.
	bs.cedarLog.AddBox(-postX, h*0.18, -0.07, postX, h*0.30, 0.07)
	bs.cedarLog.AddBox(-postX, h*0.82, -0.07, postX, h*0.92, 0.07)
	bs.cedarLog.AddBeamBetween([3]float64{-postX, h * 0.24, 0}, [3]float64{0, h * 0.86, 0}, 0.07, 0.07)
	bs.cedarLog.AddBeamBetween([3]float64{postX, h * 0.24, 0}, [3]float64{0, h * 0.86, 0}, 0.07, 0.07)

	// Sculpted overturned birch-bark canoes resting on the two cradle tiers.
	canoeLen := w * 0.94
	addCanoe := func(cy, cz float64) {
		segs := 14
		halfL := canoeLen * 0.5
		maxBeam := 0.40
		maxDepth := 0.36
		for i := range segs {
			u0 := float64(i)/float64(segs)*2.0 - 1.0
			u1 := float64(i+1)/float64(segs)*2.0 - 1.0
			x0, x1 := u0*halfL, u1*halfL
			// Tapered beam & rocker profile from bow (-1) to stern (+1).
			beam0 := maxBeam * math.Pow(max(0, 1.0-u0*u0), 0.62)
			beam1 := maxBeam * math.Pow(max(0, 1.0-u1*u1), 0.62)
			dep0 := maxDepth * (0.68 + 0.32*math.Cos(u0*math.Pi*0.5))
			dep1 := maxDepth * (0.68 + 0.32*math.Cos(u1*math.Pi*0.5))

			// Cross-section ribs around overturned U-hull (gunwale at cy, keel at cy+dep).
			ringSegs := 6
			for r := range ringSegs {
				a0 := math.Pi * float64(r) / float64(ringSegs)
				a1 := math.Pi * float64(r+1) / float64(ringSegs)
				p00 := [3]float64{x0, cy + math.Sin(a0)*dep0, cz + math.Cos(a0)*beam0}
				p10 := [3]float64{x1, cy + math.Sin(a0)*dep1, cz + math.Cos(a0)*beam1}
				p11 := [3]float64{x1, cy + math.Sin(a1)*dep1, cz + math.Cos(a1)*beam1}
				p01 := [3]float64{x0, cy + math.Sin(a1)*dep0, cz + math.Cos(a1)*beam0}
				// Outer hull surface.
				bs.birchHull.AddQuad(p00, p10, p11, p01, 1.0)
				// Inner hull planking (slightly inset).
				in00 := [3]float64{x0, cy + math.Sin(a0)*dep0*0.92, cz + math.Cos(a0)*beam0*0.92}
				in10 := [3]float64{x1, cy + math.Sin(a0)*dep1*0.92, cz + math.Cos(a0)*beam1*0.92}
				in11 := [3]float64{x1, cy + math.Sin(a1)*dep1*0.92, cz + math.Cos(a1)*beam1*0.92}
				in01 := [3]float64{x0, cy + math.Sin(a1)*dep0*0.92, cz + math.Cos(a1)*beam0*0.92}
				bs.plankWood.AddQuad(in01, in11, in10, in00, 1.0)
			}
			// Cedar gunwale trim rails along both edges.
			bs.cedarLog.AddBeamBetween([3]float64{x0, cy, cz + beam0}, [3]float64{x1, cy, cz + beam1}, 0.035, 0.035)
			bs.cedarLog.AddBeamBetween([3]float64{x0, cy, cz - beam0}, [3]float64{x1, cy, cz - beam1}, 0.035, 0.035)
		}
		// Interior thwarts spanning gunwale to gunwale.
		for _, tx := range []float64{-halfL * 0.42, 0, halfL * 0.42} {
			u := tx / halfL
			bm := maxBeam * math.Pow(max(0, 1.0-u*u), 0.62)
			bs.cedarLog.AddBox(tx-0.03, cy+0.02, cz-bm*0.92, tx+0.03, cy+0.06, cz+bm*0.92)
		}
	}

	addCanoe(h*0.36+0.07, hd*0.36)
	addCanoe(h*0.72+0.07, -hd*0.34+rng.RangeF(-0.04, 0.04))

	// Pair of wooden canoe paddles leaning against the right upright.
	for i := range 2 {
		px := postX + 0.24 + float64(i)*0.16
		bot := [3]float64{px, 0.02, 0.34 - float64(i)*0.12}
		top := [3]float64{px - 0.14, 1.48, 0.08}
		bs.plankWood.AddCylinderBetween(bot, top, 0.018, 0.018, 6, true, true)
		// Paddle blade & T-grip.
		bs.plankWood.AddOrientedBox([3]float64{px - 0.02, 0.26, 0.29 - float64(i)*0.10}, [3]float64{0.15, 0.46, 0.022}, -0.18, 0.12, 0.09)
		bs.cedarLog.AddBox(top[0]-0.06, top[1]-0.02, top[2]-0.02, top[0]+0.06, top[1]+0.02, top[2]+0.02)
	}

	// Forest-green life-vest & gear locker box tucked at base center.
	bs.forestMetal.AddBox(-0.56, 0, -0.34, 0.56, 0.48, 0.34)
	bs.galvRoof.AddBox(-0.58, 0.48, -0.36, 0.58, 0.53, 0.36)
}

// -----------------------------------------------------------------------------
// 6. bear-locker: national-park bear-proof heavy-gauge steel food storage
//    locker on stone mounting pad with sloped rain roof, dual recessed doors,
//    tamper-proof latch pockets, anchor bolts, and instructional plaque
// -----------------------------------------------------------------------------

func rngrBuildBearLocker(bs *rngrBuilderSet, w, d, h float64, rng *rngrRNG) {
	hw, hd := w*0.5, d*0.5
	padH := 0.12
	legH := 0.10
	bodyY0 := padH + legH
	bodyY1 := h - 0.10

	// Concrete/river-stone anchor pad with perimeter bevel.
	bs.riverStone.AddBox(-hw-0.10, 0, -hd-0.10, hw+0.10, padH, hd+0.10)

	// Four heavy bolted steel mounting feet & galvanized anchor bolts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx, fz := sx*(hw-0.12), sz*(hd-0.12)
			bs.darkIron.AddBox(fx-0.08, padH, fz-0.08, fx+0.08, bodyY0, fz+0.08)
			bs.galvRoof.AddCylinder(fx, padH, fz+sz*0.04, 0.018, 0.018, 0.04, 6, true, true)
		}
	}

	// Heavy-gauge forest-green painted steel cabinet enclosure.
	bs.forestMetal.AddBox(-hw, bodyY0, -hd, hw, bodyY1, hd)

	// Sloped rain-shedding steel roof overhang (higher at front, shedding water to rear).
	bs.forestMetal.AddOrientedBox([3]float64{0, bodyY1 + 0.04, 0}, [3]float64{w + 0.08, 0.07, d + 0.10}, -0.07, 0, 0)

	// Dual recessed reinforced steel doors on the front face (+Z).
	doorGap := 0.025
	doorW := (w - 0.14 - doorGap) * 0.5
	doorY0, doorY1 := bodyY0+0.06, bodyY1-0.08
	for _, s := range []float64{-1, 1} {
		cx := s * (doorW*0.5 + doorGap*0.5)
		bs.forestMetal.AddBox(cx-doorW*0.5, doorY0, hd, cx+doorW*0.5, doorY1, hd+0.035)
		// Stiffening horizontal emboss ribs on each door.
		for _, ry := range []float64{doorY0 + 0.22, doorY1 - 0.22} {
			bs.forestMetal.AddBox(cx-doorW*0.42, ry-0.02, hd+0.035, cx+doorW*0.42, ry+0.02, hd+0.052)
		}
		// Heavy external cylindrical hinges on outer door edge.
		hx := s * (doorW + doorGap*0.5 + 0.015)
		for _, hy := range []float64{doorY0 + 0.16, doorY1 - 0.16} {
			bs.darkIron.AddCylinder(hx, hy-0.06, hd+0.03, 0.022, 0.022, 0.12, 8, true, true)
		}
		// Bear-proof recessed latch pocket & galvanized stainless grab bar near center seam.
		lx := s * (doorGap*0.5 + 0.11)
		ly := 0.5 * (doorY0 + doorY1)
		bs.darkIron.AddBox(lx-0.055, ly-0.11, hd+0.032, lx+0.055, ly+0.11, hd+0.058)
		bs.galvRoof.AddCylinder(lx, ly-0.06, hd+0.068, 0.014, 0.014, 0.12, 8, true, true)
	}

	// Side ventilation louver slots & drainage slots.
	for _, s := range []float64{-1, 1} {
		sx := s * hw
		for i := range 4 {
			ly := bodyY1 - 0.18 - float64(i)*0.055
			bs.darkIron.AddBox(sx-0.012, ly, -hd*0.45, sx+0.012, ly+0.022, hd*0.45)
		}
	}

	// Instructional wildlife-safety plaque on the top front fascia.
	plaqueShift := rng.RangeF(-0.04, 0.04)
	bs.trailMap.AddBox(-0.26+plaqueShift, bodyY1-0.06, hd+0.005, 0.26+plaqueShift, bodyY1+0.01, hd+0.022)
}

// -----------------------------------------------------------------------------
// 7. picnic-shelter: timber-frame national-park picnic pavilion with river-stone
//    plinths, 4 heavy cedar columns, knee braces, exposed roof trusses, gabled
//    galvanized roof, heavy plank picnic table, and pedestal charcoal grill
// -----------------------------------------------------------------------------

func rngrBuildPicnicShelter(bs *rngrBuilderSet, w, d, h float64, rng *rngrRNG) {
	hw, hd := w*0.5, d*0.5
	postX := hw - 0.42
	postZ := hd - 0.42
	eaveY := h * 0.68
	ridgeH := h - eaveY

	// Gravel/stone pavilion floor pad.
	bs.earthPad.AddBox(-hw+0.12, 0, -hd+0.12, hw-0.12, 0.08, hd-0.12)
	bs.riverStone.AddBox(-hw+0.06, 0, -hd+0.06, hw-0.06, 0.05, hd-0.06)

	// Four river-stone corner plinths, heavy cedar columns, and diagonal knee braces.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px, pz := sx*postX, sz*postZ
			bs.riverStone.AddBox(px-0.24, 0.05, pz-0.24, px+0.24, 0.42, pz+0.24)
			bs.cedarLog.AddBox(px-0.11, 0.42, pz-0.11, px+0.11, eaveY, pz+0.11)
			// Knee braces along X and Z eaves.
			bs.cedarLog.AddBeamBetween([3]float64{px, eaveY - 0.66, pz}, [3]float64{px - sx*0.58, eaveY - 0.06, pz}, 0.08, 0.09)
			bs.cedarLog.AddBeamBetween([3]float64{px, eaveY - 0.66, pz}, [3]float64{px, eaveY - 0.06, pz - sz*0.58}, 0.08, 0.09)
		}
	}

	// Perimeter header beams & king-post gable trusses.
	bs.cedarLog.AddBox(-postX-0.16, eaveY-0.14, -postZ-0.10, postX+0.16, eaveY+0.02, -postZ+0.10)
	bs.cedarLog.AddBox(-postX-0.16, eaveY-0.14, postZ-0.10, postX+0.16, eaveY+0.02, postZ+0.10)
	for _, sx := range []float64{-postX, 0, postX} {
		bs.cedarLog.AddBox(sx-0.08, eaveY-0.12, -postZ, sx+0.08, eaveY+0.02, postZ)
		bs.cedarLog.AddBox(sx-0.07, eaveY, -0.07, sx+0.07, eaveY+ridgeH-0.08, 0.07)
	}
	// Longitudinal ridge beam.
	bs.cedarLog.AddBox(-hw+0.10, eaveY+ridgeH-0.18, -0.08, hw-0.10, eaveY+ridgeH-0.04, 0.08)

	// Gabled galvanized metal pavilion roof.
	bs.galvRoof.addGableRoofSlab(0, eaveY-0.02, 0, w, d, ridgeH, 0.09, false)

	// Classic heavy plank national-park picnic table centered inside the pavilion.
	tblX := -0.25 + rng.RangeF(-0.08, 0.08)
	tblLen := min(w*0.50, 2.35)
	tblH := 0.76
	// Tabletop planks (4 boards).
	for i := range 4 {
		pz := -0.34 + float64(i)*0.226
		bs.plankWood.AddBox(tblX-tblLen*0.5, tblH-0.05, pz-0.09, tblX+tblLen*0.5, tblH, pz+0.09)
	}
	// Attached left & right benches.
	for _, sz := range []float64{-0.76, 0.76} {
		bs.plankWood.AddBox(tblX-tblLen*0.5, 0.43, sz-0.14, tblX+tblLen*0.5, 0.48, sz+0.14)
	}
	// A-frame cedar legs & bench support crossbars.
	for _, lx := range []float64{tblX - tblLen*0.36, tblX + tblLen*0.36} {
		bs.cedarLog.AddBox(lx-0.05, 0.36, -0.84, lx+0.05, 0.43, 0.84)
		bs.cedarLog.AddBeamBetween([3]float64{lx, 0.08, -0.62}, [3]float64{lx, tblH - 0.04, -0.26}, 0.07, 0.09)
		bs.cedarLog.AddBeamBetween([3]float64{lx, 0.08, 0.62}, [3]float64{lx, tblH - 0.04, 0.26}, 0.07, 0.09)
	}

	// Pedestal park charcoal grill on the right edge of the pavilion pad.
	gx, gz := hw-0.78, 0.0
	bs.darkIron.AddCylinder(gx, 0.08, gz, 0.045, 0.045, 0.78, 8, true, true)
	bs.darkIron.AddBox(gx-0.24, 0.86, gz-0.28, gx+0.24, 1.06, gz+0.28)
	bs.emberGlow.AddBox(gx-0.18, 0.96, gz-0.22, gx+0.18, 1.01, gz+0.22)
	// Warm overhead pavilion lantern hanging from center truss.
	bs.darkIron.AddCylinder(0, eaveY-0.36, 0, 0.02, 0.02, 0.28, 6, true, true)
	bs.lanternGlow.AddSphere([3]float64{0, eaveY - 0.42, 0}, 0.09, 0.11, 0.09, 5, 8)
}

// -----------------------------------------------------------------------------
// 8. ranger-outpost: complete assembled national-park ranger station vignette
//    combining lookout tower, ranger cabin, trailhead kiosk, glowing fire ring,
//    picnic shelter, canoe rack, and bear locker on a forest clearing pad
// -----------------------------------------------------------------------------

func rngrBuildRangerOutpost(bs *rngrBuilderSet, w, d, h float64, rng *rngrRNG) {
	hw, hd := w*0.5, d*0.5
	padH := 0.12

	// Compacted wilderness gravel clearing pad & perimeter river-stone border.
	bs.earthPad.AddBox(-hw, 0, -hd, hw, padH, hd)
	// Stepping-stone trail path from front kiosk to fire ring and cabin porch.
	for i := range 9 {
		t := float64(i) / 8.0
		sx := -1.8 + t*4.2
		sz := hd*0.64 - t*hd*0.86
		bs.riverStone.AddCylinder(sx, padH-0.02, sz, 0.34, 0.32, 0.06, 8, false, true)
	}
	// Rustic split-rail cedar entry fence segments flanking the front clearing.
	for _, side := range []float64{-1, 1} {
		x0 := side * (hw - 0.8)
		x1 := side * 2.8
		fz := hd - 0.65
		for i := range 3 {
			fx := x0 + (x1-x0)*float64(i)/2.0
			bs.cedarLog.AddCylinder(fx, padH, fz, 0.08, 0.075, 1.02, 8, true, true)
		}
		bs.cedarLog.AddBeamBetween([3]float64{x0, padH + 0.82, fz}, [3]float64{x1, padH + 0.82, fz}, 0.07, 0.07)
		bs.cedarLog.AddBeamBetween([3]float64{x0, padH + 0.44, fz}, [3]float64{x1, padH + 0.44, fz}, 0.07, 0.07)
	}

	// 1. Fire-lookout tower anchoring the rear-left ridge corner.
	var tower rngrBuilderSet
	rngrBuildLookoutTower(&tower, 5.4, 5.4, h-padH, rng)
	rngrAppendSet(bs, &tower, [3]float64{-hw * 0.52, padH, -hd * 0.42}, 0, 0.24, 0, 0.96)

	// 2. Wilderness ranger cabin anchoring the rear-right clearing.
	var cabin rngrBuilderSet
	rngrBuildRangerCabin(&cabin, 6.2, 5.0, 3.9, rng)
	rngrAppendSet(bs, &cabin, [3]float64{hw * 0.44, padH, -hd * 0.44}, 0, -0.18, 0, 0.95)

	// 3. Glowing river-stone fire ring in the central gathering clearing.
	var fire rngrBuilderSet
	rngrBuildFireRing(&fire, 3.2, 3.0, 1.05, rng)
	rngrAppendSet(bs, &fire, [3]float64{-0.2, padH, hd * 0.14}, 0, 0.30, 0, 1.0)

	// 4. Trailhead information kiosk greeting visitors near front-left entrance.
	var kiosk rngrBuilderSet
	rngrBuildTrailheadKiosk(&kiosk, 2.8, 1.5, 2.8, rng)
	rngrAppendSet(bs, &kiosk, [3]float64{-hw * 0.36, padH, hd * 0.64}, 0, 0.22, 0, 1.0)

	// 5. Timber picnic shelter on the front-right lawn.
	var picnic rngrBuilderSet
	rngrBuildPicnicShelter(&picnic, 5.0, 3.8, 3.2, rng)
	rngrAppendSet(bs, &picnic, [3]float64{hw * 0.46, padH, hd * 0.40}, 0, -0.25, 0, 0.92)

	// 6. Lakeside canoe rack along the left flank.
	var canoe rngrBuilderSet
	rngrBuildCanoeRack(&canoe, 4.8, 2.0, 2.3, rng)
	rngrAppendSet(bs, &canoe, [3]float64{-hw * 0.66, padH, hd * 0.20}, 0, math.Pi*0.48, 0, 0.92)

	// 7. Bear-proof food locker positioned near the picnic shelter and cabin.
	var locker rngrBuilderSet
	rngrBuildBearLocker(&locker, 1.6, 1.0, 1.35, rng)
	rngrAppendSet(bs, &locker, [3]float64{hw * 0.16, padH, -hd * 0.04}, 0, -0.35, 0, 1.0)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with wilderness lighting
// -----------------------------------------------------------------------------

// BuildRangerSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// wilderness ranger or fire-lookout GLB asset under style-matched outdoor lighting.
func BuildRangerSceneDoc(glbRelPath string, report RangerReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(3.4, radius*2.45)

	az := 0.52
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.35, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := rngrLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := rngrResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = rngrResolveStyle(DefaultRangerStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(220.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillInt
	expVal := float32(1.04)
	fogMaxOp := float32(0.46)

	modelID := "ranger_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    rngrRoundF32(camX),
			Y:    rngrRoundF32(camY),
			PosZ: rngrRoundF32(camZ),
			RotX: rngrRoundF32(camPitch),
			RotY: rngrRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "alpine_sun",
			Name: "Alpine Sun Key Light",
			X:    rngrRoundF32(cx - dist*0.65),
			Y:    rngrRoundF32(cy + dist*1.15),
			PosZ: rngrRoundF32(cz + dist*0.58),
			RotX: -0.64,
			RotY: -0.66,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "forest_fill",
			Name: "Forest Bounce Fill",
			X:    rngrRoundF32(cx + spanX*0.78),
			Y:    rngrRoundF32(max(2.2, spanY*0.84)),
			PosZ: rngrRoundF32(cz - spanZ*0.56),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     rngrRoundF32(max(18.0, radius*5.2)),
			},
		},
		{
			ID:    modelID,
			Name:  "Ranger " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Ranger - " + report.Type,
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
				HeightFalloff: 0.12,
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

// BuildRangerSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated wilderness ranger asset.
func BuildRangerSceneYAML(glbRelPath string, report RangerReport) ([]byte, error) {
	doc := BuildRangerSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate ranger scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode ranger scene: %w", err)
	}
	return raw, nil
}

func rngrLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(rngrClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func rngrRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
