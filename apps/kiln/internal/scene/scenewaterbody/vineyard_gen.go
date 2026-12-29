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

// Supported procedural Mediterranean vineyard, grape trellis, wine-press courtyard,
// and stone terrace prop presets for BuildVineyard.
const (
	VineyardTypeGrapeTrellis   = "grape-trellis"
	VineyardTypeWinePress      = "wine-press"
	VineyardTypeTerracePergola = "terrace-pergola"
	VineyardTypeHarvestCart    = "harvest-cart"
	VineyardTypeStoneWallGate  = "stone-wall-gate"
	VineyardTypeAmphoraRack    = "amphora-rack"
	VineyardTypeTastingTable   = "tasting-table"
	VineyardTypeTuscanVineyard = "tuscan-vineyard"
)

// Supported material and estate lighting styles for BuildVineyard.
const (
	VineyardStyleTuscanSun     = "tuscan-sun"
	VineyardStyleBordeauxStone = "bordeaux-stone"
	VineyardStyleNapaCedar     = "napa-cedar"
	VineyardStyleAutumnHarvest = "autumn-harvest"
)

// Defaults for procedural Mediterranean vineyard prop generation.
const (
	DefaultVineyardType  = VineyardTypeGrapeTrellis
	DefaultVineyardStyle = VineyardStyleTuscanSun
	DefaultVineyardSeed  = int64(1)
)

// VineyardTypes returns all 8 supported vineyard prop presets in canonical order.
func VineyardTypes() []string {
	return []string{
		VineyardTypeGrapeTrellis,
		VineyardTypeWinePress,
		VineyardTypeTerracePergola,
		VineyardTypeHarvestCart,
		VineyardTypeStoneWallGate,
		VineyardTypeAmphoraRack,
		VineyardTypeTastingTable,
		VineyardTypeTuscanVineyard,
	}
}

// VineyardStyles returns all 4 supported vineyard styles in canonical order.
func VineyardStyles() []string {
	return []string{
		VineyardStyleTuscanSun,
		VineyardStyleBordeauxStone,
		VineyardStyleNapaCedar,
		VineyardStyleAutumnHarvest,
	}
}

// VineyardOptions configures procedural Mediterranean vineyard, grape trellis,
// wine-press courtyard, and stone terrace prop generation. Generated assets rest
// flush on y = 0 with deterministic geometry, clean UVs, outward unit normals,
// tangents, and multi-material PBR slots.
type VineyardOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// VineyardReport summarizes a generated procedural vineyard prop asset.
type VineyardReport struct {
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

type vnydDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func vnydDefaultDims(preset string) (vnydDefaults, bool) {
	switch preset {
	case VineyardTypeGrapeTrellis:
		return vnydDefaults{Width: 4.80, Depth: 1.35, Height: 2.25}, true
	case VineyardTypeWinePress:
		return vnydDefaults{Width: 2.30, Depth: 2.30, Height: 2.55}, true
	case VineyardTypeTerracePergola:
		return vnydDefaults{Width: 5.40, Depth: 3.80, Height: 3.15}, true
	case VineyardTypeHarvestCart:
		return vnydDefaults{Width: 2.65, Depth: 1.45, Height: 1.55}, true
	case VineyardTypeStoneWallGate:
		return vnydDefaults{Width: 4.80, Depth: 1.15, Height: 3.10}, true
	case VineyardTypeAmphoraRack:
		return vnydDefaults{Width: 2.50, Depth: 1.05, Height: 2.15}, true
	case VineyardTypeTastingTable:
		return vnydDefaults{Width: 2.45, Depth: 1.65, Height: 1.45}, true
	case VineyardTypeTuscanVineyard:
		return vnydDefaults{Width: 16.50, Depth: 16.50, Height: 4.20}, true
	default:
		return vnydDefaults{}, false
	}
}

type vnydStyleSpec struct {
	limestoneRGB  [3]float32
	limestoneRgh  float32
	woodRGB       [3]float32
	woodRgh       float32
	foliageRGB    [3]float32
	foliageRgh    float32
	grapeRGB      [3]float32
	grapeRgh      float32
	terracottaRGB [3]float32
	terracottaRgh float32
	ironRGB       [3]float32
	ironRgh       float32
	ironMet       float32
	glassRGB      [3]float32
	lanternRGB    [3]float32
	lanternGain   float32
	linenRGB      [3]float32
	soilRGB       [3]float32
	brassRGB      [3]float32
	brassRgh      float32
	brassMet      float32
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

func vnydResolveStyle(name string) (string, vnydStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultVineyardStyle
	}
	switch s {
	case VineyardStyleTuscanSun:
		return s, vnydStyleSpec{
			limestoneRGB:  [3]float32{0.84, 0.76, 0.62},
			limestoneRgh:  0.82,
			woodRGB:       [3]float32{0.44, 0.29, 0.17},
			woodRgh:       0.74,
			foliageRGB:    [3]float32{0.20, 0.44, 0.16},
			foliageRgh:    0.58,
			grapeRGB:      [3]float32{0.22, 0.08, 0.28},
			grapeRgh:      0.32,
			terracottaRGB: [3]float32{0.76, 0.36, 0.20},
			terracottaRgh: 0.64,
			ironRGB:       [3]float32{0.15, 0.14, 0.14},
			ironRgh:       0.46,
			ironMet:       0.84,
			glassRGB:      [3]float32{0.18, 0.44, 0.22},
			lanternRGB:    [3]float32{1.00, 0.80, 0.42},
			lanternGain:   4.2,
			linenRGB:      [3]float32{0.86, 0.80, 0.68},
			soilRGB:       [3]float32{0.26, 0.17, 0.11},
			brassRGB:      [3]float32{0.78, 0.58, 0.24},
			brassRgh:      0.34,
			brassMet:      0.88,
			skyZenith:     "#2b5c8f",
			skyHorizon:    "#ebd2a8",
			skyGround:     "#3b3123",
			fogColor:      "#dfcaa4",
			keyHex:        "#ffe6b8",
			fillHex:       "#8fb8d6",
			ambientHex:    "#6e5e4a",
			keyIntensity:  2.65,
			fillIntensity: 0.90,
			ambientInt:    0.46,
			iblInt:        0.56,
			fogDensity:    0.0020,
		}, nil
	case VineyardStyleBordeauxStone:
		return s, vnydStyleSpec{
			limestoneRGB:  [3]float32{0.72, 0.70, 0.65},
			limestoneRgh:  0.86,
			woodRGB:       [3]float32{0.34, 0.24, 0.18},
			woodRgh:       0.78,
			foliageRGB:    [3]float32{0.15, 0.36, 0.18},
			foliageRgh:    0.60,
			grapeRGB:      [3]float32{0.16, 0.06, 0.22},
			grapeRgh:      0.30,
			terracottaRGB: [3]float32{0.58, 0.32, 0.22},
			terracottaRgh: 0.70,
			ironRGB:       [3]float32{0.12, 0.13, 0.15},
			ironRgh:       0.42,
			ironMet:       0.86,
			glassRGB:      [3]float32{0.14, 0.34, 0.18},
			lanternRGB:    [3]float32{1.00, 0.76, 0.36},
			lanternGain:   4.6,
			linenRGB:      [3]float32{0.80, 0.78, 0.73},
			soilRGB:       [3]float32{0.20, 0.15, 0.12},
			brassRGB:      [3]float32{0.68, 0.54, 0.28},
			brassRgh:      0.38,
			brassMet:      0.84,
			skyZenith:     "#2e4a66",
			skyHorizon:    "#b6c4cf",
			skyGround:     "#282b27",
			fogColor:      "#a8b5bf",
			keyHex:        "#f5ebd8",
			fillHex:       "#8ea6bc",
			ambientHex:    "#586168",
			keyIntensity:  2.20,
			fillIntensity: 0.96,
			ambientInt:    0.44,
			iblInt:        0.54,
			fogDensity:    0.0030,
		}, nil
	case VineyardStyleNapaCedar:
		return s, vnydStyleSpec{
			limestoneRGB:  [3]float32{0.76, 0.68, 0.58},
			limestoneRgh:  0.80,
			woodRGB:       [3]float32{0.54, 0.28, 0.15},
			woodRgh:       0.70,
			foliageRGB:    [3]float32{0.24, 0.46, 0.18},
			foliageRgh:    0.54,
			grapeRGB:      [3]float32{0.34, 0.09, 0.24},
			grapeRgh:      0.28,
			terracottaRGB: [3]float32{0.68, 0.34, 0.20},
			terracottaRgh: 0.60,
			ironRGB:       [3]float32{0.18, 0.16, 0.15},
			ironRgh:       0.44,
			ironMet:       0.82,
			glassRGB:      [3]float32{0.22, 0.46, 0.20},
			lanternRGB:    [3]float32{1.00, 0.84, 0.48},
			lanternGain:   4.0,
			linenRGB:      [3]float32{0.90, 0.85, 0.74},
			soilRGB:       [3]float32{0.28, 0.18, 0.11},
			brassRGB:      [3]float32{0.82, 0.62, 0.26},
			brassRgh:      0.30,
			brassMet:      0.90,
			skyZenith:     "#24568a",
			skyHorizon:    "#d9cfbc",
			skyGround:     "#3a2d20",
			fogColor:      "#cfc4b0",
			keyHex:        "#fff0cc",
			fillHex:       "#96bcd8",
			ambientHex:    "#6c6050",
			keyIntensity:  2.55,
			fillIntensity: 0.92,
			ambientInt:    0.45,
			iblInt:        0.58,
			fogDensity:    0.0022,
		}, nil
	case VineyardStyleAutumnHarvest:
		return s, vnydStyleSpec{
			limestoneRGB:  [3]float32{0.78, 0.66, 0.52},
			limestoneRgh:  0.84,
			woodRGB:       [3]float32{0.38, 0.22, 0.13},
			woodRgh:       0.76,
			foliageRGB:    [3]float32{0.64, 0.36, 0.12},
			foliageRgh:    0.62,
			grapeRGB:      [3]float32{0.72, 0.52, 0.14},
			grapeRgh:      0.26,
			terracottaRGB: [3]float32{0.72, 0.30, 0.16},
			terracottaRgh: 0.66,
			ironRGB:       [3]float32{0.14, 0.12, 0.12},
			ironRgh:       0.48,
			ironMet:       0.84,
			glassRGB:      [3]float32{0.28, 0.42, 0.16},
			lanternRGB:    [3]float32{1.00, 0.72, 0.28},
			lanternGain:   5.2,
			linenRGB:      [3]float32{0.84, 0.74, 0.58},
			soilRGB:       [3]float32{0.22, 0.14, 0.09},
			brassRGB:      [3]float32{0.76, 0.52, 0.20},
			brassRgh:      0.36,
			brassMet:      0.86,
			skyZenith:     "#3a3a5e",
			skyHorizon:    "#e6a468",
			skyGround:     "#332318",
			fogColor:      "#d49866",
			keyHex:        "#ffc882",
			fillHex:       "#8a8cb4",
			ambientHex:    "#664a38",
			keyIntensity:  2.40,
			fillIntensity: 0.86,
			ambientInt:    0.40,
			iblInt:        0.50,
			fogDensity:    0.0032,
		}, nil
	default:
		return "", vnydStyleSpec{}, fmt.Errorf("scene: unsupported vineyard style %q (want one of: %s)", name, strings.Join(VineyardStyles(), ", "))
	}
}

type vnydResolvedOpts struct {
	preset  string
	style   string
	palette vnydStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims vnydDefaults
	seed    int64
}

func vnydIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func vnydResolveOptions(opts VineyardOptions) (vnydResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultVineyardType
	}
	defs, ok := vnydDefaultDims(preset)
	if !ok {
		return vnydResolvedOpts{}, fmt.Errorf("scene: unsupported vineyard type %q (want one of: %s)", opts.Type, strings.Join(VineyardTypes(), ", "))
	}

	styleName, pal, err := vnydResolveStyle(opts.Style)
	if err != nil {
		return vnydResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !vnydIsPosFinite(w) {
		return vnydResolvedOpts{}, fmt.Errorf("scene: vineyard width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !vnydIsPosFinite(d) {
		return vnydResolvedOpts{}, fmt.Errorf("scene: vineyard depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !vnydIsPosFinite(h) {
		return vnydResolvedOpts{}, fmt.Errorf("scene: vineyard height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultVineyardSeed
	}

	return vnydResolvedOpts{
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

// vnydRNG is a deterministic xorshift64* PRNG for vineyard prop generation.
type vnydRNG struct {
	state uint64
}

func vnydNewRNG(seed int64) *vnydRNG {
	s := uint64(seed) ^ 0x564e594454555343
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &vnydRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *vnydRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *vnydRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *vnydRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// vnydMeshBuilder accumulates geometry for one PBR material slot.
type vnydMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type vnydBuilderSet struct {
	limestone  vnydMeshBuilder
	wood       vnydMeshBuilder
	foliage    vnydMeshBuilder
	grape      vnydMeshBuilder
	terracotta vnydMeshBuilder
	iron       vnydMeshBuilder
	glass      vnydMeshBuilder
	lantern    vnydMeshBuilder
	linen      vnydMeshBuilder
	soil       vnydMeshBuilder
	brass      vnydMeshBuilder
}

func (bs *vnydBuilderSet) AllBuilders() []*vnydMeshBuilder {
	return []*vnydMeshBuilder{
		&bs.limestone,
		&bs.wood,
		&bs.foliage,
		&bs.grape,
		&bs.terracotta,
		&bs.iron,
		&bs.glass,
		&bs.lantern,
		&bs.linen,
		&bs.soil,
		&bs.brass,
	}
}

func vnydClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func vnydVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func vnydVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func vnydVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func vnydVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func vnydVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func vnydVecNorm(a [3]float64) [3]float64 {
	l := vnydVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func vnydToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func vnydRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func vnydPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *vnydMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := vnydVecSub(c, a)
	ac := vnydVecSub(d, a)
	cr := vnydVecCross(ab, ac)
	if vnydVecLen(cr) < 1e-12 {
		return
	}
	n := vnydVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := vnydToVec3(n)
	b.Pos = append(b.Pos, vnydToVec3(a), vnydToVec3(c), vnydToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv, vnydPlanarUV(a, n, uvScale), vnydPlanarUV(c, n, uvScale), vnydPlanarUV(d, n, uvScale))
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *vnydMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := vnydVecSub(c, a)
	ad := vnydVecSub(e, a)
	cr := vnydVecCross(ab, ad)
	if vnydVecLen(cr) < 1e-12 {
		b.AddTri(a, c, d, uvScale)
		b.AddTri(a, d, e, uvScale)
		return
	}
	n := vnydVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := vnydToVec3(n)
	b.Pos = append(b.Pos, vnydToVec3(a), vnydToVec3(c), vnydToVec3(d), vnydToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		vnydPlanarUV(a, n, uvScale),
		vnydPlanarUV(c, n, uvScale),
		vnydPlanarUV(d, n, uvScale),
		vnydPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *vnydMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *vnydMeshBuilder) AddOrientedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	xform := func(x, y, z float64) [3]float64 {
		return vnydVecAdd(center, vnydRotEuler([3]float64{x, y, z}, rx, ry, rz))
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

func (b *vnydMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

		n0 := vnydVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := vnydVecNorm([3]float64{c1 * nr, ny, s1 * nr})

		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, vnydToVec3(p00), vnydToVec3(p01), vnydToVec3(p11), vnydToVec3(p10))
			b.Nrm = append(b.Nrm, vnydToVec3(n0), vnydToVec3(n0), vnydToVec3(n1), vnydToVec3(n1))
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

func (b *vnydMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	axis := vnydVecSub(c, a)
	length := vnydVecLen(axis)
	if segs < 3 || length < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	dir := vnydVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := vnydVecNorm(vnydVecCross(ref, dir))
	vAxis := vnydVecNorm(vnydVecCross(dir, uAxis))

	dr := rBot - rTop
	slopeLen := math.Sqrt(length*length + dr*dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	pt := func(origin [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return vnydVecAdd(origin, vnydVecAdd(vnydVecScale(uAxis, r*ca), vnydVecScale(vAxis, r*sa)))
	}
	nrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := vnydVecAdd(vnydVecScale(uAxis, ca), vnydVecScale(vAxis, sa))
		return vnydVecNorm(vnydVecAdd(vnydVecScale(rad, nRadial), vnydVecScale(dir, nAxial)))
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
			b.Pos = append(b.Pos, vnydToVec3(p00), vnydToVec3(p10), vnydToVec3(p11), vnydToVec3(p01))
			b.Nrm = append(b.Nrm, vnydToVec3(n0), vnydToVec3(n1), vnydToVec3(n1), vnydToVec3(n0))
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

func (b *vnydMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return vnydVecNorm([3]float64{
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
				b.Pos = append(b.Pos, vnydToVec3(p00), vnydToVec3(p01), vnydToVec3(p11), vnydToVec3(p10))
				b.Nrm = append(b.Nrm,
					vnydToVec3(nrm(phi0, th0)),
					vnydToVec3(nrm(phi0, th1)),
					vnydToVec3(nrm(phi1, th1)),
					vnydToVec3(nrm(phi1, th0)),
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

func (b *vnydMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := vnydVecAdd(center, vnydRotEuler(lp, rx, ry, rz))
		n := vnydVecNorm(vnydRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, vnydToVec3(p00), vnydToVec3(p01), vnydToVec3(p11), vnydToVec3(p10))
			b.Nrm = append(b.Nrm, vnydToVec3(n00), vnydToVec3(n01), vnydToVec3(n11), vnydToVec3(n10))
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

func (b *vnydMeshBuilder) AddFlatRing(center [3]float64, innerR, outerR, thickness float64, segs int, rx, ry, rz float64) {
	if segs < 6 || outerR <= innerR || thickness < 1e-6 {
		return
	}
	hh := thickness * 0.5
	pt := func(r, y, ang float64) [3]float64 {
		lp := [3]float64{r * math.Cos(ang), y, r * math.Sin(ang)}
		return vnydVecAdd(center, vnydRotEuler(lp, rx, ry, rz))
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

func (b *vnydMeshBuilder) AddLathe(cx, y0, cz float64, profile [][2]float64, segs int, capBot, capTop bool) {
	if len(profile) < 2 || segs < 4 {
		return
	}
	for k := range len(profile) - 1 {
		r0, h0 := profile[k][0], profile[k][1]
		r1, h1 := profile[k+1][0], profile[k+1][1]
		dh := h1 - h0
		if math.Abs(dh) < 1e-6 && math.Abs(r1-r0) < 1e-6 {
			continue
		}
		if math.Abs(dh) < 1e-6 {
			// Flat annular ring between r0 and r1 at y0+h0.
			y := y0 + h0
			for i := range segs {
				a0 := 2.0 * math.Pi * float64(i) / float64(segs)
				a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
				c0, s0 := math.Cos(a0), math.Sin(a0)
				c1, s1 := math.Cos(a1), math.Sin(a1)
				p00 := [3]float64{cx + r0*c0, y, cz + r0*s0}
				p10 := [3]float64{cx + r0*c1, y, cz + r0*s1}
				p11 := [3]float64{cx + r1*c1, y, cz + r1*s1}
				p01 := [3]float64{cx + r1*c0, y, cz + r1*s0}
				if r1 > r0 {
					b.AddQuad(p00, p01, p11, p10, 1.0)
				} else {
					b.AddQuad(p00, p10, p11, p01, 1.0)
				}
			}
			continue
		}
		if dh < 0 {
			// A step down is the inside of a wall, so it faces the axis.
			firstVert, firstIdx := len(b.Nrm), len(b.Idx)
			b.AddCylinder(cx, y0+h1, cz, r1, r0, -dh, segs, false, false)
			for i := firstVert; i < len(b.Nrm); i++ {
				b.Nrm[i] = b.Nrm[i].Scale(-1)
			}
			for i := firstIdx; i+2 < len(b.Idx); i += 3 {
				b.Idx[i+1], b.Idx[i+2] = b.Idx[i+2], b.Idx[i+1]
			}
			continue
		}
		b.AddCylinder(cx, y0+h0, cz, r0, r1, dh, segs, false, false)
	}
	if capBot && profile[0][0] > 1e-6 {
		r := profile[0][0]
		y := y0 + profile[0][1]
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + r*math.Cos(a0), y, cz + r*math.Sin(a0)}
			p1 := [3]float64{cx + r*math.Cos(a1), y, cz + r*math.Sin(a1)}
			b.AddTri([3]float64{cx, y, cz}, p0, p1, 1.0)
		}
	}
	if capTop && profile[len(profile)-1][0] > 1e-6 {
		r := profile[len(profile)-1][0]
		y := y0 + profile[len(profile)-1][1]
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + r*math.Cos(a0), y, cz + r*math.Sin(a0)}
			p1 := [3]float64{cx + r*math.Cos(a1), y, cz + r*math.Sin(a1)}
			b.AddTri([3]float64{cx, y, cz}, p1, p0, 1.0)
		}
	}
}

func (b *vnydMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := vnydVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = vnydToVec3(n)
		}
	}
}

func (b *vnydMeshBuilder) InternalAppendFrom(src *vnydMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := vnydVecAdd(offset, vnydRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := vnydVecNorm(vnydRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, vnydToVec3(pr))
		b.Nrm = append(b.Nrm, vnydToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func vnydAppendSet(dst, src *vnydBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func vnydSetBoundsY(bs *vnydBuilderSet) (float64, float64) {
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

// BuildVineyard generates a deterministic procedural Mediterranean vineyard,
// grape trellis, wine-press courtyard, or stone terrace prop asset aligned flush
// to y = 0 with clean UVs, outward unit normals, tangents, and multi-material
// PBR slots.
func BuildVineyard(opts VineyardOptions) (*scenemodel.Built, VineyardReport, error) {
	norm, err := vnydResolveOptions(opts)
	if err != nil {
		return nil, VineyardReport{}, err
	}

	rng := vnydNewRNG(norm.seed)
	var bs vnydBuilderSet

	switch norm.preset {
	case VineyardTypeGrapeTrellis:
		vnydBuildGrapeTrellis(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case VineyardTypeWinePress:
		vnydBuildWinePress(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case VineyardTypeTerracePergola:
		vnydBuildTerracePergola(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case VineyardTypeHarvestCart:
		vnydBuildHarvestCart(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case VineyardTypeStoneWallGate:
		vnydBuildStoneWallGate(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case VineyardTypeAmphoraRack:
		vnydBuildAmphoraRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case VineyardTypeTastingTable:
		vnydBuildTastingTable(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case VineyardTypeTuscanVineyard:
		vnydBuildTuscanVineyard(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := vnydSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type vnydSlot struct {
		name         string
		builder      *vnydMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []vnydSlot{
		{
			name:      "limestone_masonry",
			builder:   &bs.limestone,
			color:     math3d.Vec4{X: pal.limestoneRGB[0], Y: pal.limestoneRGB[1], Z: pal.limestoneRGB[2], W: 1.0},
			roughness: pal.limestoneRgh,
			metallic:  0.02,
		},
		{
			name:      "vineyard_wood",
			builder:   &bs.wood,
			color:     math3d.Vec4{X: pal.woodRGB[0], Y: pal.woodRGB[1], Z: pal.woodRGB[2], W: 1.0},
			roughness: pal.woodRgh,
			metallic:  0.02,
		},
		{
			name:        "grapevine_foliage",
			builder:     &bs.foliage,
			color:       math3d.Vec4{X: pal.foliageRGB[0], Y: pal.foliageRGB[1], Z: pal.foliageRGB[2], W: 1.0},
			roughness:   pal.foliageRgh,
			metallic:    0.02,
			doubleSided: true,
		},
		{
			name:      "grape_cluster",
			builder:   &bs.grape,
			color:     math3d.Vec4{X: pal.grapeRGB[0], Y: pal.grapeRGB[1], Z: pal.grapeRGB[2], W: 1.0},
			roughness: pal.grapeRgh,
			metallic:  0.04,
		},
		{
			name:      "terracotta",
			builder:   &bs.terracotta,
			color:     math3d.Vec4{X: pal.terracottaRGB[0], Y: pal.terracottaRGB[1], Z: pal.terracottaRGB[2], W: 1.0},
			roughness: pal.terracottaRgh,
			metallic:  0.03,
		},
		{
			name:      "wrought_iron",
			builder:   &bs.iron,
			color:     math3d.Vec4{X: pal.ironRGB[0], Y: pal.ironRGB[1], Z: pal.ironRGB[2], W: 1.0},
			roughness: pal.ironRgh,
			metallic:  pal.ironMet,
		},
		{
			name:         "wine_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.44},
			roughness:    0.08,
			metallic:     0.04,
			transmission: 0.78,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "lantern_glow",
			builder:   &bs.lantern,
			color:     math3d.Vec4{X: pal.lanternRGB[0], Y: pal.lanternRGB[1], Z: pal.lanternRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.lanternRGB[0] * pal.lanternGain,
				Y: pal.lanternRGB[1] * pal.lanternGain,
				Z: pal.lanternRGB[2] * pal.lanternGain,
			},
		},
		{
			name:      "cork_linen",
			builder:   &bs.linen,
			color:     math3d.Vec4{X: pal.linenRGB[0], Y: pal.linenRGB[1], Z: pal.linenRGB[2], W: 1.0},
			roughness: 0.86,
			metallic:  0.00,
		},
		{
			name:      "vineyard_soil",
			builder:   &bs.soil,
			color:     math3d.Vec4{X: pal.soilRGB[0], Y: pal.soilRGB[1], Z: pal.soilRGB[2], W: 1.0},
			roughness: 0.94,
			metallic:  0.00,
		},
		{
			name:      "aged_brass",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: pal.brassRgh,
			metallic:  pal.brassMet,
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
			return nil, VineyardReport{}, fmt.Errorf("scene: vineyard %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, VineyardReport{}, fmt.Errorf("scene: vineyard %q produced no geometry", norm.preset)
	}

	nodeName := "vineyard_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, VineyardReport{}, err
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

	report := VineyardReport{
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
// Shared Vineyard Architectural & Botanical Detail Helpers
// -----------------------------------------------------------------------------

// vnydAddLantern builds a wrought-iron courtyard lantern with brass cap and warm
// emissive core centered at center.
func vnydAddLantern(bs *vnydBuilderSet, center [3]float64, scale float64) {
	cx, cy, cz := center[0], center[1], center[2]
	r := 0.085 * scale
	h := 0.22 * scale
	// Warm emissive glass globe.
	bs.lantern.AddCylinder(cx, cy-h*0.42, cz, r*0.72, r*0.86, h*0.84, 8, true, true)
	// Iron base dish and peaked cap.
	bs.iron.AddCylinder(cx, cy-h*0.54, cz, r*0.62, r*0.98, h*0.14, 8, true, true)
	bs.iron.AddCylinder(cx, cy+h*0.42, cz, r*1.12, r*0.36, h*0.24, 8, true, true)
	bs.brass.AddCylinder(cx, cy+h*0.66, cz, r*0.26, r*0.14, h*0.12, 8, true, true)
	// Four corner cage mullions.
	for i := range 4 {
		ang := math.Pi*0.25 + 0.5*math.Pi*float64(i)
		mx := cx + r*0.92*math.Cos(ang)
		mz := cz + r*0.92*math.Sin(ang)
		bs.iron.AddCylinderBetween(
			[3]float64{mx, cy - h*0.42, mz},
			[3]float64{mx, cy + h*0.44, mz},
			0.008*scale, 0.008*scale, 4, false, false,
		)
	}
	// Top hanging ring.
	bs.iron.AddTorus([3]float64{cx, cy + h*0.82, cz}, 0.026*scale, 0.007*scale, 8, 4, math.Pi/2, 0, 0)
}

// vnydAddGrapeCluster builds a hanging pyramidal cluster of plump grapes beneath
// topPos, hanging downward along -Y.
func vnydAddGrapeCluster(bs *vnydBuilderSet, topPos [3]float64, scale float64, rng *vnydRNG) {
	// Short woody peduncle stem.
	bs.wood.AddCylinderBetween(
		[3]float64{topPos[0], topPos[1] + 0.04*scale, topPos[2]},
		[3]float64{topPos[0], topPos[1] - 0.02*scale, topPos[2]},
		0.006*scale, 0.005*scale, 4, false, false,
	)
	type vnydTier struct {
		dy    float64
		ringR float64
		count int
		berry float64
	}
	tiers := []vnydTier{
		{dy: -0.025, ringR: 0.038, count: 5, berry: 0.024},
		{dy: -0.065, ringR: 0.032, count: 5, berry: 0.023},
		{dy: -0.105, ringR: 0.022, count: 4, berry: 0.021},
		{dy: -0.140, ringR: 0.010, count: 2, berry: 0.019},
	}
	yawOff := rng.RangeF(0, math.Pi*2)
	for ti, tr := range tiers {
		for i := range tr.count {
			ang := yawOff + float64(ti)*0.55 + 2.0*math.Pi*float64(i)/float64(tr.count)
			r := tr.ringR * scale
			bx := topPos[0] + r*math.Cos(ang)
			by := topPos[1] + tr.dy*scale
			bz := topPos[2] + r*math.Sin(ang)
			br := tr.berry * scale
			bs.grape.AddSphere([3]float64{bx, by, bz}, br, br*1.12, br, 4, 6)
		}
	}
	// Terminal tip berry.
	br := 0.018 * scale
	bs.grape.AddSphere([3]float64{topPos[0], topPos[1] - 0.168*scale, topPos[2]}, br, br*1.15, br, 4, 6)
}

// vnydAddVineLeafCluster adds a small lush spray of angled grapevine leaves
// around center.
func vnydAddVineLeafCluster(bs *vnydBuilderSet, center [3]float64, scale float64, count int, rng *vnydRNG) {
	for i := range count {
		ang := rng.RangeF(0, math.Pi*2) + float64(i)*1.1
		dist := rng.RangeF(0.02, 0.14) * scale
		lx := center[0] + dist*math.Cos(ang)
		ly := center[1] + rng.RangeF(-0.08, 0.10)*scale
		lz := center[2] + dist*math.Sin(ang)
		rx := rng.RangeF(-0.65, 0.65)
		ry := rng.RangeF(0, math.Pi*2)
		rz := rng.RangeF(-0.55, 0.55)
		sz := rng.RangeF(0.14, 0.22) * scale
		bs.foliage.AddOrientedBox([3]float64{lx, ly, lz}, sz, 0.014*scale, sz*0.86, rx, ry, rz)
	}
}

// vnydAddAmphora builds a Mediterranean terracotta amphora with tapered foot,
// bulbous body, narrow neck, flared rim, twin loop handles, and cork stopper.
func vnydAddAmphora(bs *vnydBuilderSet, baseCenter [3]float64, radius, height, yaw float64, withCork bool) {
	cx, y0, cz := baseCenter[0], baseCenter[1], baseCenter[2]
	profile := [][2]float64{
		{radius * 0.36, 0.0},
		{radius * 0.44, height * 0.08},
		{radius * 0.92, height * 0.34},
		{radius * 1.00, height * 0.54},
		{radius * 0.72, height * 0.72},
		{radius * 0.34, height * 0.84},
		{radius * 0.36, height * 0.94},
		{radius * 0.48, height * 1.00},
	}
	bs.terracotta.AddLathe(cx, y0, cz, profile, 12, true, true)
	// Decorative neck collar ring.
	bs.terracotta.AddTorus([3]float64{cx, y0 + height*0.84, cz}, radius*0.36, radius*0.045, 12, 5, 0, yaw, 0)
	// Twin curved ear handles on opposite sides.
	for _, side := range []float64{-1, 1} {
		dirX := side * math.Cos(yaw)
		dirZ := side * math.Sin(yaw)
		p0 := [3]float64{cx + dirX*radius*0.35, y0 + height*0.90, cz + dirZ*radius*0.35}
		p1 := [3]float64{cx + dirX*radius*0.96, y0 + height*0.84, cz + dirZ*radius*0.96}
		p2 := [3]float64{cx + dirX*radius*0.98, y0 + height*0.68, cz + dirZ*radius*0.98}
		p3 := [3]float64{cx + dirX*radius*0.78, y0 + height*0.62, cz + dirZ*radius*0.78}
		hr := radius * 0.075
		bs.terracotta.AddCylinderBetween(p0, p1, hr, hr, 6, true, true)
		bs.terracotta.AddCylinderBetween(p1, p2, hr, hr, 6, true, true)
		bs.terracotta.AddCylinderBetween(p2, p3, hr, hr, 6, true, true)
	}
	if withCork {
		bs.linen.AddCylinder(cx, y0+height*0.98, cz, radius*0.24, radius*0.28, height*0.08, 8, true, true)
	}
}

// vnydAddWineBottle builds a translucent green Bordeaux/Tuscan wine bottle with
// cork stopper resting on baseCenter.
func vnydAddWineBottle(bs *vnydBuilderSet, baseCenter [3]float64, scale float64) {
	cx, y0, cz := baseCenter[0], baseCenter[1], baseCenter[2]
	r := 0.042 * scale
	h := 0.31 * scale
	profile := [][2]float64{
		{r, 0.0},
		{r, h * 0.56},
		{r * 0.42, h * 0.72},
		{r * 0.34, h * 0.94},
		{r * 0.40, h * 1.00},
	}
	bs.glass.AddLathe(cx, y0, cz, profile, 10, true, true)
	// Cork stopper & cream paper estate label band.
	bs.linen.AddCylinder(cx, y0+h*0.98, cz, r*0.26, r*0.29, h*0.07, 8, true, true)
	bs.linen.AddLathe(cx, y0+h*0.20, cz, [][2]float64{{r * 0.98, 0}, {r * 1.03, 0}, {r * 1.03, h * 0.24}, {r * 0.98, h * 0.24}, {r * 0.98, 0}}, 10, false, false)
}

// vnydAddWineBarrel builds a banded oak wine cask resting horizontally along
// the X axis (centered at center).
func vnydAddWineBarrel(bs *vnydBuilderSet, center [3]float64, length, bellyR float64) {
	cx, cy, cz := center[0], center[1], center[2]
	halfL := length * 0.5
	endR := bellyR * 0.80
	segs := 14
	// Four longitudinal barrel bands forming the curved bilge profile.
	xs := [5]float64{cx - halfL, cx - halfL*0.55, cx, cx + halfL*0.55, cx + halfL}
	rs := [5]float64{endR, bellyR * 0.96, bellyR, bellyR * 0.96, endR}
	for i := range 4 {
		a := [3]float64{xs[i], cy, cz}
		b := [3]float64{xs[i+1], cy, cz}
		bs.wood.AddCylinderBetween(a, b, rs[i], rs[i+1], segs, i == 0, i == 3)
	}
	// Four blackened wrought-iron barrel hoops.
	for _, t := range []float64{-0.44, -0.22, 0.22, 0.44} {
		hx := cx + t*length
		hr := bellyR - (bellyR-endR)*math.Abs(t)*1.85 + 0.008
		bs.iron.AddTorus([3]float64{hx, cy, cz}, hr, 0.010, segs, 4, 0, 0, math.Pi/2)
	}
	// Aged brass bung & pouring spigot on the +X head.
	bs.brass.AddCylinder(cx, cy+bellyR-0.01, cz, 0.024, 0.028, 0.035, 8, true, true)
	bs.brass.AddCylinderBetween(
		[3]float64{cx + halfL, cy - endR*0.42, cz},
		[3]float64{cx + halfL + 0.09, cy - endR*0.42, cz},
		0.018, 0.014, 8, true, true,
	)
	bs.brass.AddCylinderBetween(
		[3]float64{cx + halfL + 0.075, cy - endR*0.42, cz},
		[3]float64{cx + halfL + 0.075, cy - endR*0.42 - 0.055, cz},
		0.011, 0.009, 6, true, true,
	)
}

// vnydAddTileRoofStrip adds terracotta barrel tiles along an inclined roof span
// running from x0..x1 along X and z0..z1 along Z, sloping from y0 to y1.
func vnydAddTileRoofStrip(bs *vnydBuilderSet, x0, x1, z0, z1, y0, y1 float64, rows int) {
	if rows < 2 {
		rows = 2
	}
	dx := (x1 - x0) / float64(rows)
	tileR := max(0.035, dx*0.44)
	for i := range rows {
		tx := x0 + (float64(i)+0.5)*dx
		a := [3]float64{tx, y0, z0}
		c := [3]float64{tx, y1, z1}
		bs.terracotta.AddCylinderBetween(a, c, tileR, tileR, 6, true, true)
	}
}

// -----------------------------------------------------------------------------
// Preset 1: grape-trellis (Mediterranean terraced grapevine row)
// -----------------------------------------------------------------------------

func vnydBuildGrapeTrellis(bs *vnydBuilderSet, w, d, h float64, rng *vnydRNG) {
	halfW := w * 0.48
	halfD := d * 0.44
	curbH := 0.24

	// 1. Sun-baked limestone terraced planting curb & rich furrowed vineyard soil bed.
	bs.limestone.AddBox(-halfW, 0, -halfD, halfW, curbH, -halfD+0.14)
	bs.limestone.AddBox(-halfW, 0, halfD-0.14, halfW, curbH, halfD)
	bs.limestone.AddBox(-halfW, 0, -halfD, -halfW+0.16, curbH, halfD)
	bs.limestone.AddBox(halfW-0.16, 0, -halfD, halfW, curbH, halfD)
	// Coping stones along top of curb.
	bs.limestone.AddBox(-halfW-0.02, curbH, -halfD-0.02, halfW+0.02, curbH+0.05, -halfD+0.16)
	bs.limestone.AddBox(-halfW-0.02, curbH, halfD-0.16, halfW+0.02, curbH+0.05, halfD+0.02)
	// Soil fill inside bed.
	bs.soil.AddBox(-halfW+0.14, 0, -halfD+0.14, halfW-0.14, curbH-0.02, halfD-0.14)

	// 2. Three weathered oak/chestnut trellis posts + diagonal end-post anchor struts.
	postXs := [3]float64{-halfW + 0.42, 0, halfW - 0.42}
	postTopY := h - 0.08
	for i, px := range postXs {
		rBot := 0.068
		rTop := 0.058
		if i == 1 {
			rBot, rTop = 0.056, 0.048
		}
		bs.wood.AddCylinder(px, curbH-0.04, 0, rBot, rTop, postTopY-(curbH-0.04), 8, true, true)
		// Chamfered wooden cap & iron collar band.
		bs.wood.AddCylinder(px, postTopY, 0, rTop*1.12, rTop*0.35, 0.06, 8, true, true)
		bs.iron.AddTorus([3]float64{px, postTopY - 0.14, 0}, rTop+0.008, 0.010, 8, 4, 0, 0, 0)
	}
	// Diagonal timber end struts bracing the outer posts against wire tension.
	bs.wood.AddCylinderBetween(
		[3]float64{postXs[0], postTopY - 0.42, 0},
		[3]float64{postXs[0] + 0.56, curbH - 0.02, 0},
		0.036, 0.040, 6, true, true,
	)
	bs.wood.AddCylinderBetween(
		[3]float64{postXs[2], postTopY - 0.42, 0},
		[3]float64{postXs[2] - 0.56, curbH - 0.02, 0},
		0.036, 0.040, 6, true, true,
	)

	// 3. Three tiers of wrought-iron training wires + tension turnbuckles on end posts.
	wireYs := [3]float64{curbH + 0.54, curbH + 1.04, curbH + 1.54}
	for _, wy := range wireYs {
		bs.iron.AddCylinderBetween(
			[3]float64{postXs[0], wy, 0},
			[3]float64{postXs[2], wy, 0},
			0.008, 0.008, 6, false, false,
		)
		// Brass wire tensioner spools on both end posts.
		bs.brass.AddCylinderBetween(
			[3]float64{postXs[0] - 0.08, wy, 0},
			[3]float64{postXs[0] + 0.08, wy, 0},
			0.018, 0.018, 6, true, true,
		)
		bs.brass.AddCylinderBetween(
			[3]float64{postXs[2] - 0.08, wy, 0},
			[3]float64{postXs[2] + 0.08, wy, 0},
			0.018, 0.018, 6, true, true,
		)
	}

	// 4. Four gnarled grapevine trunks climbing to the cordon wires with dense foliage & grape clusters.
	vineXs := [4]float64{-halfW + 1.05, -0.45, 0.45, halfW - 1.05}
	for _, vx := range vineXs {
		jitterX := rng.RangeF(-0.08, 0.08)
		jitterZ := rng.RangeF(-0.06, 0.06)
		p0 := [3]float64{vx, curbH - 0.02, jitterZ}
		p1 := [3]float64{vx + jitterX*0.8, curbH + 0.30, -jitterZ * 0.6}
		p2 := [3]float64{vx - jitterX*0.5, wireYs[0] + 0.02, jitterZ * 0.4}
		bs.wood.AddCylinderBetween(p0, p1, 0.044, 0.036, 7, true, true)
		bs.wood.AddCylinderBetween(p1, p2, 0.036, 0.028, 7, true, true)
		// Left and right horizontal cordon arms along the lowest training wire.
		for _, dir := range []float64{-1, 1} {
			armEnd := [3]float64{vx + dir*0.44, wireYs[0] + rng.RangeF(-0.03, 0.05), rng.RangeF(-0.04, 0.04)}
			bs.wood.AddCylinderBetween(p2, armEnd, 0.024, 0.014, 6, true, true)
			// Vertical fruiting shoots climbing to the top wire.
			for s := range 2 {
				t := 0.45 + float64(s)*0.45
				sx := vx + dir*0.44*t
				shootTop := [3]float64{sx + rng.RangeF(-0.05, 0.05), wireYs[2] + rng.RangeF(0.02, 0.14), rng.RangeF(-0.08, 0.08)}
				bs.wood.AddCylinderBetween([3]float64{sx, wireYs[0], 0}, shootTop, 0.012, 0.008, 5, false, false)
				// Lush vine leaf clusters along mid and upper wires.
				vnydAddVineLeafCluster(bs, [3]float64{sx, wireYs[1] + rng.RangeF(-0.08, 0.12), rng.RangeF(-0.10, 0.10)}, 1.05, 5, rng)
				vnydAddVineLeafCluster(bs, [3]float64{sx, wireYs[2] + rng.RangeF(-0.06, 0.10), rng.RangeF(-0.10, 0.10)}, 0.95, 4, rng)
			}
			// Hanging grape clusters tucked beneath the lower foliage canopy.
			gx := vx + dir*rng.RangeF(0.16, 0.38)
			gz := rng.RangeF(-0.14, 0.14)
			vnydAddGrapeCluster(bs, [3]float64{gx, wireYs[0] + 0.02, gz}, rng.RangeF(0.92, 1.16), rng)
		}
	}

	// 5. Row-end wrought-iron lantern bracket + estate brass varietal marker plaque.
	hookY := postTopY - 0.12
	bs.iron.AddCylinderBetween(
		[3]float64{postXs[2], hookY, 0},
		[3]float64{postXs[2] + 0.24, hookY + 0.06, 0},
		0.012, 0.010, 6, true, true,
	)
	vnydAddLantern(bs, [3]float64{postXs[2] + 0.24, hookY - 0.11, 0}, 0.72)
	// Brass varietal marker plaque on the left end post.
	bs.brass.AddBox(postXs[0]-0.09, wireYs[1]-0.07, -0.09, postXs[0]-0.05, wireYs[1]+0.07, 0.09)
}

// -----------------------------------------------------------------------------
// Preset 2: wine-press (Traditional Mediterranean screw basket wine press)
// -----------------------------------------------------------------------------

func vnydBuildWinePress(bs *vnydBuilderSet, w, d, h float64, rng *vnydRNG) {
	baseR := min(w, d) * 0.42
	plinthH := 0.56

	// 1. Heavy octagonal carved limestone press basin & stepped plinth.
	bs.limestone.AddCylinder(0, 0, 0, baseR*1.08, baseR*1.04, 0.18, 8, true, true)
	bs.limestone.AddCylinder(0, 0.18, 0, baseR*0.96, baseR*0.96, plinthH-0.18, 8, true, true)
	// Raised stone perimeter lip forming the juice trough.
	bs.limestone.AddFlatRing([3]float64{0, plinthH + 0.06, 0}, baseR*0.76, baseR*0.98, 0.12, 8, 0, 0, 0)

	// Aged brass juice run-off spout on +Z side pouring into a terracotta vat.
	bs.brass.AddBox(-0.07, plinthH-0.04, baseR*0.74, 0.07, plinthH+0.04, baseR*1.16)
	vatZ := baseR * 1.18
	vnydAddAmphora(bs, [3]float64{0, 0, vatZ}, 0.24, 0.48, math.Pi*0.5, false)

	// 2. Cylindrical slatted oak basket bound by 3 riveted wrought-iron hoops.
	basketR := baseR * 0.62
	basketY0 := plinthH + 0.02
	basketH := 0.94
	staveCount := 20
	for i := range staveCount {
		ang := 2.0 * math.Pi * float64(i) / float64(staveCount)
		sx := basketR * math.Cos(ang)
		sz := basketR * math.Sin(ang)
		bs.wood.AddOrientedBox(
			[3]float64{sx, basketY0 + basketH*0.5, sz},
			0.042, basketH, 0.076,
			0, -ang, 0,
		)
	}
	// Three iron hoops clamping the basket staves.
	for _, hy := range []float64{basketY0 + 0.14, basketY0 + basketH*0.50, basketY0 + basketH - 0.14} {
		bs.iron.AddTorus([3]float64{0, hy, 0}, basketR+0.026, 0.015, 20, 5, 0, 0, 0)
	}
	// Pressed dark grape must mound peeking above the slatted basket.
	bs.grape.AddCylinder(0, basketY0+0.10, 0, basketR*0.92, basketR*0.90, basketH-0.18, 14, false, true)
	for i := range 6 {
		ang := rng.RangeF(0, math.Pi*2) + float64(i)*1.05
		rr := rng.RangeF(0.10, basketR*0.65)
		bs.grape.AddSphere([3]float64{rr * math.Cos(ang), basketY0 + basketH - 0.08, rr * math.Sin(ang)}, 0.07, 0.045, 0.07, 4, 6)
	}

	// 3. Heavy oak platen disk & twin upright timber press frame columns + crosshead beam.
	platenY := basketY0 + basketH - 0.04
	bs.wood.AddCylinder(0, platenY, 0, basketR*0.86, basketR*0.86, 0.09, 14, true, true)
	bs.wood.AddBox(-basketR*0.72, platenY+0.09, -0.14, basketR*0.72, platenY+0.21, 0.14)

	colX := baseR * 0.80
	frameTopY := h - 0.34
	for _, side := range []float64{-1, 1} {
		cx := side * colX
		bs.wood.AddBox(cx-0.11, 0.16, -0.11, cx+0.11, frameTopY, 0.11)
		// Iron base anchor shoes & upper crosshead tie plates.
		bs.iron.AddBox(cx-0.125, 0.16, -0.125, cx+0.125, 0.34, 0.125)
		bs.iron.AddBox(cx-0.125, frameTopY-0.28, -0.125, cx+0.125, frameTopY+0.04, 0.125)
	}
	// Massive overhead crosshead timber beam.
	bs.wood.AddBox(-colX-0.24, frameTopY-0.22, -0.15, colX+0.24, frameTopY+0.04, 0.15)
	// Aged brass threaded nut collar bolted under and over the crosshead.
	bs.brass.AddCylinder(0, frameTopY-0.27, 0, 0.14, 0.14, 0.36, 10, true, true)

	// 4. Central blackened wrought-iron press screw with helical thread rings & capstan lever wheel.
	screwBotY := platenY + 0.18
	screwTopY := h - 0.04
	bs.iron.AddCylinder(0, screwBotY, 0, 0.055, 0.055, screwTopY-screwBotY, 12, true, true)
	for y := screwBotY + 0.08; y < screwTopY-0.06; y += 0.065 {
		bs.iron.AddTorus([3]float64{0, y, 0}, 0.060, 0.011, 12, 4, 0.08, 0, 0)
	}
	// Ratchet capstan wheel & dual turned wooden lever handles above the platen.
	wheelY := platenY + 0.34
	bs.iron.AddTorus([3]float64{0, wheelY, 0}, 0.34, 0.022, 16, 6, 0, 0, 0)
	bs.brass.AddCylinder(0, wheelY-0.06, 0, 0.11, 0.11, 0.12, 10, true, true)
	for s := range 4 {
		ang := 0.5 * math.Pi * float64(s)
		bs.iron.AddCylinderBetween(
			[3]float64{0, wheelY, 0},
			[3]float64{0.34 * math.Cos(ang), wheelY, 0.34 * math.Sin(ang)},
			0.018, 0.016, 6, false, false,
		)
	}
	// Extended turned oak turning bar.
	bs.wood.AddCylinderBetween(
		[3]float64{-0.78, wheelY, 0.08},
		[3]float64{0.78, wheelY, -0.08},
		0.028, 0.028, 8, true, true,
	)

	// 5. Warm emissive work lantern hung from the right upright column.
	bs.iron.AddCylinderBetween(
		[3]float64{colX + 0.11, frameTopY - 0.34, 0},
		[3]float64{colX + 0.36, frameTopY - 0.28, 0},
		0.014, 0.012, 6, true, true,
	)
	vnydAddLantern(bs, [3]float64{colX + 0.36, frameTopY - 0.45, 0}, 0.78)
}

// -----------------------------------------------------------------------------
// Preset 3: terrace-pergola (Stone-column Mediterranean grapevine arbor)
// -----------------------------------------------------------------------------

func vnydBuildTerracePergola(bs *vnydBuilderSet, w, d, h float64, rng *vnydRNG) {
	halfW := w * 0.48
	halfD := d * 0.46
	plinthH := 0.16

	// 1. Sun-baked limestone patio slab with chamfered edge border.
	bs.limestone.AddBox(-halfW, 0, -halfD, halfW, plinthH, halfD)
	bs.limestone.AddBox(-halfW-0.08, 0, -halfD-0.08, halfW+0.08, plinthH*0.52, halfD+0.08)

	// 2. Four corner limestone pedestals + weathered oak pergola columns & angled knee braces.
	colX := halfW - 0.42
	colZ := halfD - 0.38
	pedH := 0.72
	beamY := h - 0.42
	corners := [4][2]float64{{-colX, -colZ}, {colX, -colZ}, {-colX, colZ}, {colX, colZ}}
	for _, c := range corners {
		cx, cz := c[0], c[1]
		// Carved limestone pedestal base & cap.
		bs.limestone.AddBox(cx-0.26, plinthH, cz-0.26, cx+0.26, plinthH+0.12, cz+0.26)
		bs.limestone.AddBox(cx-0.21, plinthH+0.12, cz-0.21, cx+0.21, plinthH+pedH, cz+0.21)
		bs.limestone.AddBox(cx-0.25, plinthH+pedH, cz-0.25, cx+0.25, plinthH+pedH+0.08, cz+0.25)
		// Weathered timber pillar.
		bs.wood.AddBox(cx-0.11, plinthH+pedH+0.08, cz-0.11, cx+0.11, beamY, cz+0.11)
		// Iron collar bracket at column top.
		bs.iron.AddBox(cx-0.125, beamY-0.16, cz-0.125, cx+0.125, beamY+0.02, cz+0.125)
		// Diagonal knee braces along X and Z toward center.
		sx := -1.0
		if cx < 0 {
			sx = 1.0
		}
		sz := -1.0
		if cz < 0 {
			sz = 1.0
		}
		bs.wood.AddCylinderBetween(
			[3]float64{cx, beamY - 0.52, cz},
			[3]float64{cx + sx*0.50, beamY - 0.04, cz},
			0.052, 0.052, 6, true, true,
		)
		bs.wood.AddCylinderBetween(
			[3]float64{cx, beamY - 0.52, cz},
			[3]float64{cx, beamY - 0.04, cz + sz*0.48},
			0.052, 0.052, 6, true, true,
		)
	}

	// 3. Overhead longitudinal main girders, overhanging cross rafters, and shade purlins.
	for _, sz := range []float64{-1, 1} {
		bs.wood.AddBox(-colX-0.44, beamY, sz*colZ-0.10, colX+0.44, beamY+0.18, sz*colZ+0.10)
	}
	rafterCount := 7
	for i := range rafterCount {
		t := float64(i) / float64(rafterCount-1)
		rx := -colX - 0.20 + t*(2*colX+0.40)
		bs.wood.AddBox(rx-0.055, beamY+0.16, -colZ-0.42, rx+0.055, beamY+0.30, colZ+0.42)
	}
	// Longitudinal shade purlins atop the rafters.
	for i := range 5 {
		t := float64(i) / 4.0
		pz := -colZ - 0.20 + t*(2*colZ+0.40)
		bs.wood.AddBox(-colX-0.36, beamY+0.30, pz-0.032, colX+0.36, beamY+0.36, pz+0.032)
	}

	// 4. Climbing gnarled grapevines wrapping the rear columns & blanketing the roof arbor.
	for _, side := range []float64{-1, 1} {
		cx, cz := side*colX, -colZ
		// Terracotta planter urn at column base.
		vnydAddAmphora(bs, [3]float64{cx - side*0.38, plinthH, cz + 0.36}, 0.22, 0.46, rng.RangeF(0, math.Pi), false)
		// Spiraling vine stem up the column.
		steps := 10
		prev := [3]float64{cx - side*0.34, plinthH + 0.40, cz + 0.32}
		for s := 1; s <= steps; s++ {
			ft := float64(s) / float64(steps)
			ang := ft * math.Pi * 2.5 * side
			rad := 0.16
			cur := [3]float64{
				cx + rad*math.Cos(ang),
				plinthH + 0.45 + ft*(beamY+0.25-(plinthH+0.45)),
				cz + rad*math.Sin(ang),
			}
			bs.wood.AddCylinderBetween(prev, cur, 0.032*(1.0-0.45*ft), 0.028*(1.0-0.45*ft), 6, true, true)
			prev = cur
		}
	}
	// Lush overhead vine foliage clusters & hanging grape bunches.
	for i := range 14 {
		fx := rng.RangeF(-colX-0.10, colX+0.10)
		fz := rng.RangeF(-colZ-0.10, colZ+0.10)
		vnydAddVineLeafCluster(bs, [3]float64{fx, beamY + 0.34 + rng.RangeF(-0.04, 0.08), fz}, 1.35, 6, rng)
		if i%2 == 0 {
			vnydAddGrapeCluster(bs, [3]float64{fx, beamY + 0.14, fz}, rng.RangeF(0.95, 1.20), rng)
		}
	}

	// 5. Draped courtyard string-lantern wires with 6 warm emissive lanterns.
	for _, zOff := range []float64{-colZ * 0.42, colZ * 0.42} {
		segs := 12
		sag := 0.34
		for i := range segs {
			t0 := float64(i) / float64(segs)
			t1 := float64(i+1) / float64(segs)
			x0 := -colX + t0*(2*colX)
			x1 := -colX + t1*(2*colX)
			y0 := beamY - 0.04 - sag*math.Sin(t0*math.Pi)
			y1 := beamY - 0.04 - sag*math.Sin(t1*math.Pi)
			bs.iron.AddCylinderBetween([3]float64{x0, y0, zOff}, [3]float64{x1, y1, zOff}, 0.007, 0.007, 4, false, false)
		}
		for _, lt := range []float64{0.22, 0.50, 0.78} {
			lx := -colX + lt*(2*colX)
			ly := beamY - 0.04 - sag*math.Sin(lt*math.Pi) - 0.14
			vnydAddLantern(bs, [3]float64{lx, ly, zOff}, 0.72)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 4: harvest-cart (Wooden grape-harvest wagon with baskets & wine cask)
// -----------------------------------------------------------------------------

func vnydBuildHarvestCart(bs *vnydBuilderSet, w, d, h float64, rng *vnydRNG) {
	wheelR := 0.46
	bedY := wheelR + 0.10
	bedL := w * 0.58
	bedW := d * 0.68
	halfL := bedL * 0.5
	halfW := bedW * 0.5

	// 1. Twin 10-spoke wooden wheels with blackened wrought-iron rims & brass hub caps.
	axleX := -halfL * 0.12
	bs.iron.AddCylinderBetween([3]float64{axleX, wheelR, -halfW - 0.14}, [3]float64{axleX, wheelR, halfW + 0.14}, 0.032, 0.032, 8, true, true)
	for _, sz := range []float64{-1, 1} {
		wz := sz * (halfW + 0.10)
		// Wooden felloe rim + outer iron tire band.
		bs.wood.AddTorus([3]float64{axleX, wheelR, wz}, wheelR-0.025, 0.030, 20, 6, math.Pi/2, 0, 0)
		bs.iron.AddTorus([3]float64{axleX, wheelR, wz}, wheelR, 0.014, 20, 5, math.Pi/2, 0, 0)
		// Wooden hub + brass end cap.
		bs.wood.AddCylinderBetween([3]float64{axleX, wheelR, wz - 0.06}, [3]float64{axleX, wheelR, wz + 0.06}, 0.075, 0.075, 10, true, true)
		bs.brass.AddCylinderBetween([3]float64{axleX, wheelR, wz + sz*0.055}, [3]float64{axleX, wheelR, wz + sz*0.09}, 0.048, 0.036, 10, true, true)
		for s := range 10 {
			ang := 2.0 * math.Pi * float64(s) / 10.0
			rimP := [3]float64{axleX + (wheelR-0.03)*math.Cos(ang), wheelR + (wheelR-0.03)*math.Sin(ang), wz}
			bs.wood.AddCylinderBetween([3]float64{axleX, wheelR, wz}, rimP, 0.017, 0.014, 6, false, false)
		}
	}

	// Front wooden resting legs flush on y = 0.
	legX := halfL * 0.72
	for _, sz := range []float64{-1, 1} {
		lz := sz * (halfW - 0.07)
		bs.wood.AddBox(legX-0.035, 0, lz-0.035, legX+0.035, bedY, lz+0.035)
		bs.iron.AddBox(legX-0.04, 0, lz-0.04, legX+0.04, 0.06, lz+0.04)
	}

	// 2. Weathered oak flatbed, slatted harvest side cribs, iron corner straps & pulling shafts.
	bs.wood.AddBox(-halfL, bedY-0.04, -halfW, halfL, bedY+0.03, halfW)
	// Four corner posts and twin horizontal slatted crib rails.
	cribH := 0.36
	for _, sx := range []float64{-halfL + 0.04, 0, halfL - 0.04} {
		for _, sz := range []float64{-halfW + 0.04, halfW - 0.04} {
			bs.wood.AddBox(sx-0.032, bedY+0.02, sz-0.032, sx+0.032, bedY+cribH, sz+0.032)
		}
	}
	for _, ry := range []float64{bedY + 0.14, bedY + 0.28} {
		for _, sz := range []float64{-1, 1} {
			bs.wood.AddBox(-halfL, ry-0.035, sz*halfW-0.018, halfL, ry+0.035, sz*halfW+0.018)
		}
		bs.wood.AddBox(-halfL-0.018, ry-0.035, -halfW, -halfL+0.018, ry+0.035, halfW)
		bs.wood.AddBox(halfL-0.018, ry-0.035, -halfW, halfL+0.018, ry+0.035, halfW)
	}
	// Blackened iron corner reinforcement L-brackets.
	for _, sx := range []float64{-halfL, halfL} {
		for _, sz := range []float64{-halfW, halfW} {
			bs.iron.AddBox(sx-0.025, bedY-0.04, sz-0.025, sx+0.025, bedY+cribH+0.01, sz+0.025)
		}
	}
	// Pulling shafts extending past +X with transverse yoke crossbar.
	shaftEndX := halfL + w*0.36
	shaftY := bedY + 0.16
	for _, sz := range []float64{-1, 1} {
		hz := sz * (halfW * 0.62)
		bs.wood.AddCylinderBetween([3]float64{halfL - 0.05, bedY, hz}, [3]float64{shaftEndX, shaftY, hz * 0.84}, 0.028, 0.022, 8, true, true)
	}
	bs.wood.AddCylinderBetween([3]float64{shaftEndX - 0.12, shaftY - 0.01, -halfW * 0.56}, [3]float64{shaftEndX - 0.12, shaftY - 0.01, halfW * 0.56}, 0.022, 0.022, 6, true, true)

	// 3. Cargo: banded oak wine cask on wooden chocks + overflowing wicker grape baskets + bottle crate.
	vnydAddWineBarrel(bs, [3]float64{-halfL * 0.42, bedY + 0.30, 0}, 0.68, 0.25)
	// Two overflowing woven harvest baskets filled with grape clusters & vine leaves.
	for bi, pos := range [][2]float64{{halfL * 0.26, -halfW * 0.34}, {halfL * 0.32, halfW * 0.34}} {
		bx, bz := pos[0], pos[1]
		bs.linen.AddCylinder(bx, bedY+0.03, bz, 0.18, 0.23, 0.30, 12, true, true)
		bs.linen.AddTorus([3]float64{bx, bedY + 0.33, bz}, 0.23, 0.018, 12, 4, 0, 0, 0)
		// Mound of freshly harvested grapes.
		for g := range 6 {
			ang := rng.RangeF(0, math.Pi*2) + float64(g)*1.05
			rr := rng.RangeF(0.03, 0.13)
			bs.grape.AddSphere([3]float64{bx + rr*math.Cos(ang), bedY + 0.34 + rng.RangeF(-0.01, 0.05), bz + rr*math.Sin(ang)}, 0.058, 0.052, 0.058, 4, 6)
		}
		vnydAddVineLeafCluster(bs, [3]float64{bx, bedY + 0.36, bz}, 0.72+float64(bi)*0.08, 3, rng)
	}
	// Small wooden bottle crate with 4 translucent green wine bottles.
	crateX, crateZ := halfL*0.66, 0.0
	bs.wood.AddBox(crateX-0.14, bedY+0.03, crateZ-0.16, crateX+0.14, bedY+0.20, crateZ+0.16)
	for _, ox := range []float64{-0.06, 0.06} {
		for _, oz := range []float64{-0.07, 0.07} {
			vnydAddWineBottle(bs, [3]float64{crateX + ox, bedY + 0.05, crateZ + oz}, 0.92)
		}
	}

	// 4. Curved iron lantern pole on front right post holding warm emissive lantern.
	hookTopY := min(h-0.06, bedY+cribH+0.48)
	bs.iron.AddCylinderBetween([3]float64{halfL - 0.04, bedY + cribH, halfW - 0.04}, [3]float64{halfL - 0.04, hookTopY, halfW - 0.04}, 0.016, 0.014, 6, true, true)
	bs.iron.AddCylinderBetween([3]float64{halfL - 0.04, hookTopY, halfW - 0.04}, [3]float64{halfL + 0.14, hookTopY - 0.03, halfW - 0.04}, 0.014, 0.012, 5, true, true)
	vnydAddLantern(bs, [3]float64{halfL + 0.14, hookTopY - 0.18, halfW - 0.04}, 0.70)
}

// -----------------------------------------------------------------------------
// Preset 5: stone-wall-gate (Mediterranean limestone estate piers & iron gates)
// -----------------------------------------------------------------------------

func vnydBuildStoneWallGate(bs *vnydBuilderSet, w, d, h float64, rng *vnydRNG) {
	halfW := w * 0.48
	gateHalfW := w * 0.21
	pierW := 0.56
	pierD := d * 0.56
	pierH := h - 0.54
	wallH := pierH * 0.72
	wallD := pierD * 0.64

	// 1. Twin flanking sun-baked limestone garden walls with terracotta barrel-tile coping.
	for _, side := range []float64{-1, 1} {
		xInner := side * (gateHalfW + pierW)
		xOuter := side * halfW
		x0, x1 := min(xInner, xOuter), max(xInner, xOuter)
		// Base plinth + main stone wall + coping cornice.
		bs.limestone.AddBox(x0, 0, -wallD*0.56, x1, 0.24, wallD*0.56)
		bs.limestone.AddBox(x0, 0.24, -wallD*0.50, x1, wallH, wallD*0.50)
		bs.limestone.AddBox(x0-0.02, wallH, -wallD*0.56, x1+0.02, wallH+0.08, wallD*0.56)
		// Sloped terracotta roof tiles crowning the stone wall.
		vnydAddTileRoofStrip(bs, x0+0.04, x1-0.04, -wallD*0.58, 0, wallH+0.09, wallH+0.20, 6)
		vnydAddTileRoofStrip(bs, x0+0.04, x1-0.04, wallD*0.58, 0, wallH+0.09, wallH+0.20, 6)

		// Tall ashlar limestone gate pier with moulded base, capital, and terracotta finial amphora.
		px0 := side * gateHalfW
		px1 := side * (gateHalfW + pierW)
		pMin, pMax := min(px0, px1), max(px0, px1)
		pMid := 0.5 * (pMin + pMax)
		bs.limestone.AddBox(pMin-0.05, 0, -pierD*0.56, pMax+0.05, 0.28, pierD*0.56)
		bs.limestone.AddBox(pMin, 0.28, -pierD*0.50, pMax, pierH, pierD*0.50)
		bs.limestone.AddBox(pMin-0.07, pierH, -pierD*0.58, pMax+0.07, pierH+0.12, pierD*0.58)
		vnydAddAmphora(bs, [3]float64{pMid, pierH + 0.12, 0}, 0.16, 0.38, 0, false)

		// Pier-mounted wrought-iron wall lantern on the front (+Z) face.
		bs.iron.AddCylinderBetween(
			[3]float64{pMid, pierH * 0.72, pierD * 0.50},
			[3]float64{pMid, pierH * 0.74, pierD*0.50 + 0.24},
			0.015, 0.013, 6, true, true,
		)
		vnydAddLantern(bs, [3]float64{pMid, pierH*0.74 - 0.15, pierD*0.50 + 0.24}, 0.76)
	}

	// Stone threshold paving slab across the gateway opening.
	bs.limestone.AddBox(-gateHalfW-0.04, 0, -pierD*0.48, gateHalfW+0.04, 0.06, pierD*0.48)

	// 2. Slightly ajar double-leaf blackened wrought-iron estate gates with arched crest & brass latches.
	leafW := gateHalfW - 0.03
	gateY0 := 0.10
	gateH := pierH * 0.78
	for li, side := range []float64{-1, 1} {
		hingeX := side * gateHalfW
		openAng := side * (-0.20 + float64(li)*0.06) // slightly ajar inward
		pt := func(u, y, z float64) [3]float64 {
			// u runs from 0 at hinge to leafW toward center.
			lx := -side * u
			rp := vnydRotEuler([3]float64{lx, y, z}, 0, openAng, 0)
			return [3]float64{hingeX + rp[0], rp[1], rp[2]}
		}
		// Outer hinge stile, inner meeting stile, and 3 horizontal rails.
		bs.iron.AddCylinderBetween(pt(0.02, gateY0, 0), pt(0.02, gateY0+gateH, 0), 0.022, 0.022, 6, true, true)
		bs.iron.AddCylinderBetween(pt(leafW, gateY0, 0), pt(leafW, gateY0+gateH+0.18, 0), 0.022, 0.022, 6, true, true)
		for _, ry := range []float64{gateY0 + 0.10, gateY0 + gateH*0.48, gateY0 + gateH} {
			bs.iron.AddCylinderBetween(pt(0.02, ry, 0), pt(leafW, ry, 0), 0.018, 0.018, 6, true, true)
		}
		// Heavy iron strap hinges anchored into the limestone pier.
		for _, hy := range []float64{gateY0 + 0.26, gateY0 + gateH - 0.22} {
			bs.iron.AddCylinderBetween([3]float64{hingeX, hy, 0}, pt(0.18, hy, 0), 0.020, 0.016, 6, true, true)
		}
		// Vertical spear pickets rising toward the central arch crest.
		pickets := 6
		for p := 1; p < pickets; p++ {
			ft := float64(p) / float64(pickets)
			u := ft * leafW
			archRise := 0.18 * math.Sin(ft*math.Pi*0.5)
			topY := gateY0 + gateH + archRise
			bs.iron.AddCylinderBetween(pt(u, gateY0+0.10, 0), pt(u, topY, 0), 0.012, 0.012, 5, true, true)
			// Spear finial tip.
			bs.iron.AddCylinderBetween(pt(u, topY, 0), pt(u, topY+0.09, 0), 0.018, 0.002, 5, true, false)
		}
		// Ornamental wrought-iron scroll ring & aged-brass latch handle.
		bs.iron.AddTorus(pt(leafW*0.50, gateY0+gateH*0.74, 0), 0.11, 0.012, 12, 4, math.Pi/2, openAng, 0)
		bs.brass.AddSphere(pt(leafW-0.06, gateY0+gateH*0.48, 0.04), 0.032, 0.032, 0.032, 5, 8)
		bs.brass.AddSphere(pt(leafW-0.06, gateY0+gateH*0.48, -0.04), 0.032, 0.032, 0.032, 5, 8)
	}

	// 3. Draping Mediterranean grapevine over the left stone wall and pier.
	for i := range 6 {
		vx := -gateHalfW - pierW - rng.RangeF(0.05, halfW-gateHalfW-pierW-0.10)
		vy := wallH + rng.RangeF(-0.22, 0.16)
		vz := rng.RangeF(-wallD*0.55, wallD*0.55)
		vnydAddVineLeafCluster(bs, [3]float64{vx, vy, vz}, 1.05, 4, rng)
		if i%2 == 0 {
			vnydAddGrapeCluster(bs, [3]float64{vx, vy - 0.04, wallD*0.52 + 0.04}, 0.90, rng)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 6: amphora-rack (Terracotta amphora & wine bottle courtyard storage rack)
// -----------------------------------------------------------------------------

func vnydBuildAmphoraRack(bs *vnydBuilderSet, w, d, h float64, rng *vnydRNG) {
	halfW := w * 0.46
	halfD := d * 0.42
	plinthH := 0.14

	// 1. Sun-baked limestone base plinth.
	bs.limestone.AddBox(-halfW, 0, -halfD, halfW, plinthH, halfD)

	// 2. Heavy weathered oak 3-tier storage rack with rear pitched terracotta tile canopy.
	postX := halfW - 0.14
	postZ := halfD - 0.12
	frontTopY := h - 0.34
	rearTopY := h - 0.14
	for _, sx := range []float64{-postX, postX} {
		bs.wood.AddBox(sx-0.06, plinthH, -postZ-0.06, sx+0.06, rearTopY, -postZ+0.06)
		bs.wood.AddBox(sx-0.06, plinthH, postZ-0.06, sx+0.06, frontTopY, postZ+0.06)
		// Side cross-ties and iron reinforcement straps.
		for _, sy := range []float64{plinthH + 0.56, plinthH + 1.14} {
			bs.wood.AddBox(sx-0.04, sy-0.04, -postZ, sx+0.04, sy+0.04, postZ)
			bs.iron.AddBox(sx-0.068, sy-0.055, postZ-0.068, sx+0.068, sy+0.055, postZ+0.068)
		}
	}
	// Three horizontal oak shelf/cradle decks.
	tierYs := [3]float64{plinthH + 0.04, plinthH + 0.60, plinthH + 1.18}
	for ti, ty := range tierYs {
		if ti < 2 {
			// Twin longitudinal cradle rails for seated amphorae.
			bs.wood.AddBox(-postX, ty, -postZ+0.08, postX, ty+0.06, -postZ+0.18)
			bs.wood.AddBox(-postX, ty, postZ-0.18, postX, ty+0.06, postZ-0.08)
		} else {
			// Solid top tasting shelf for wine bottles & small aging cask.
			bs.wood.AddBox(-postX-0.04, ty, -postZ, postX+0.04, ty+0.05, postZ)
		}
	}
	// Sloped rafters & terracotta barrel-tile shed roof.
	for _, rx := range []float64{-postX, 0, postX} {
		bs.wood.AddCylinderBetween([3]float64{rx, rearTopY, -postZ - 0.16}, [3]float64{rx, frontTopY, postZ + 0.18}, 0.044, 0.044, 6, true, true)
	}
	vnydAddTileRoofStrip(bs, -halfW-0.08, halfW+0.08, -postZ-0.18, postZ+0.20, rearTopY+0.05, frontTopY+0.05, 11)

	// 3. Six sculpted terracotta amphorae seated on the lower & middle rack tiers.
	ampXs := [3]float64{-postX * 0.62, 0, postX * 0.62}
	for ti := range 2 {
		for _, ax := range ampXs {
			yaw := rng.RangeF(-0.35, 0.35)
			vnydAddAmphora(bs, [3]float64{ax, tierYs[ti] + 0.05, 0}, 0.15, 0.44, yaw, true)
		}
	}

	// 4. Top shelf: small banded oak aging cask + 5 translucent green wine bottles + grape cluster.
	topY := tierYs[2] + 0.05
	vnydAddWineBarrel(bs, [3]float64{-postX * 0.52, topY + 0.16, 0}, 0.44, 0.16)
	for i := range 5 {
		bx := 0.02 + float64(i)*0.16
		bz := rng.RangeF(-0.10, 0.10)
		vnydAddWineBottle(bs, [3]float64{bx, topY, bz}, rng.RangeF(0.92, 1.06))
	}
	vnydAddGrapeCluster(bs, [3]float64{-postX + 0.06, frontTopY - 0.06, postZ + 0.04}, 0.85, rng)
	vnydAddVineLeafCluster(bs, [3]float64{-postX + 0.06, frontTopY - 0.02, postZ + 0.04}, 0.85, 3, rng)

	// 5. Warm emissive hanging cellar lantern beneath the front right eaves.
	vnydAddLantern(bs, [3]float64{postX - 0.14, frontTopY - 0.22, postZ + 0.06}, 0.68)
}

// -----------------------------------------------------------------------------
// Preset 7: tasting-table (Rustic Mediterranean wine-tasting table & benches)
// -----------------------------------------------------------------------------

func vnydBuildTastingTable(bs *vnydBuilderSet, w, d, h float64, rng *vnydRNG) {
	tableL := w * 0.90
	tableW := d * 0.48
	tableH := 0.78
	halfL := tableL * 0.5
	halfW := tableW * 0.5

	// 1. Thick weathered oak plank tabletop with trestle legs, stretcher & iron tie rods.
	for i := range 4 {
		z0 := -halfW + float64(i)*(tableW/4.0) + 0.004
		z1 := -halfW + float64(i+1)*(tableW/4.0) - 0.004
		bs.wood.AddBox(-halfL, tableH-0.055, z0, halfL, tableH, z1)
	}
	trestleX := halfL * 0.72
	for _, sx := range []float64{-trestleX, trestleX} {
		// Floor runner foot flush on y = 0.
		bs.wood.AddBox(sx-0.06, 0, -halfW*0.86, sx+0.06, 0.08, halfW*0.86)
		// Twin angled trestle legs.
		bs.wood.AddCylinderBetween([3]float64{sx, 0.06, -halfW * 0.62}, [3]float64{sx, tableH - 0.05, -halfW * 0.34}, 0.052, 0.046, 6, true, true)
		bs.wood.AddCylinderBetween([3]float64{sx, 0.06, halfW * 0.62}, [3]float64{sx, tableH - 0.05, halfW * 0.34}, 0.052, 0.046, 6, true, true)
		// Top cleat beam.
		bs.wood.AddBox(sx-0.05, tableH-0.12, -halfW*0.80, sx+0.05, tableH-0.05, halfW*0.80)
	}
	// Longitudinal stretcher timber & wrought-iron brace rods.
	bs.wood.AddBox(-trestleX-0.10, 0.24, -0.045, trestleX+0.10, 0.32, 0.045)
	bs.iron.AddCylinderBetween([3]float64{-trestleX, 0.28, 0}, [3]float64{0, tableH - 0.06, 0}, 0.012, 0.012, 5, false, false)
	bs.iron.AddCylinderBetween([3]float64{trestleX, 0.28, 0}, [3]float64{0, tableH - 0.06, 0}, 0.012, 0.012, 5, false, false)

	// Draped cream linen table runner with hanging end flaps.
	bs.linen.AddBox(-halfL-0.02, tableH, -tableW*0.24, halfL+0.02, tableH+0.012, tableW*0.24)
	bs.linen.AddBox(-halfL-0.02, tableH-0.22, -tableW*0.24, -halfL-0.005, tableH+0.012, tableW*0.24)
	bs.linen.AddBox(halfL+0.005, tableH-0.22, -tableW*0.24, halfL+0.02, tableH+0.012, tableW*0.24)

	// 2. Twin slatted oak benches flanking the long sides of the table.
	benchH := 0.45
	benchW := 0.30
	benchL := tableL * 0.86
	benchZ := halfW + benchW*0.5 + 0.16
	for _, side := range []float64{-1, 1} {
		bz := side * benchZ
		bs.wood.AddBox(-benchL*0.5, benchH-0.04, bz-benchW*0.5, benchL*0.5, benchH, bz+benchW*0.5)
		for _, lx := range []float64{-benchL * 0.38, benchL * 0.38} {
			bs.wood.AddBox(lx-0.045, 0, bz-benchW*0.44, lx+0.045, benchH-0.04, bz+benchW*0.44)
		}
		bs.wood.AddBox(-benchL*0.40, 0.14, bz-0.025, benchL*0.40, 0.19, bz+0.025)
	}

	// 3. Tabletop tasting spread: 3 wine bottles, 4 stemmed glasses, terracotta grape bowl & hurricane lantern.
	topY := tableH + 0.012
	vnydAddWineBottle(bs, [3]float64{-0.42, topY, -0.06}, 1.02)
	vnydAddWineBottle(bs, [3]float64{-0.28, topY, 0.08}, 0.96)
	vnydAddWineBottle(bs, [3]float64{0.44, topY, -0.05}, 1.00)

	// Four stemmed wine glasses with brass base rings.
	glassCoords := [4][2]float64{{-0.54, 0.18}, {-0.14, -0.20}, {0.26, 0.19}, {0.58, -0.18}}
	for _, gc := range glassCoords {
		gx, gz := gc[0]+rng.RangeF(-0.02, 0.02), gc[1]+rng.RangeF(-0.02, 0.02)
		bs.brass.AddCylinder(gx, topY, gz, 0.036, 0.032, 0.008, 8, true, true)
		bs.glass.AddCylinder(gx, topY+0.008, gz, 0.007, 0.006, 0.082, 6, true, true)
		bs.glass.AddCylinder(gx, topY+0.090, gz, 0.018, 0.038, 0.075, 10, true, true)
	}

	// Terracotta bowl mounded with grape clusters & vine leaves.
	bowlX, bowlZ := 0.24, -0.04
	bs.terracotta.AddCylinder(bowlX, topY, bowlZ, 0.09, 0.17, 0.08, 12, true, true)
	for g := range 7 {
		ang := rng.RangeF(0, math.Pi*2) + float64(g)*0.9
		rr := rng.RangeF(0.02, 0.10)
		bs.grape.AddSphere([3]float64{bowlX + rr*math.Cos(ang), topY + 0.08 + rng.RangeF(0.0, 0.04), bowlZ + rr*math.Sin(ang)}, 0.032, 0.030, 0.032, 4, 6)
	}
	vnydAddVineLeafCluster(bs, [3]float64{bowlX, topY + 0.09, bowlZ}, 0.58, 3, rng)

	// Central wrought-iron tabletop hurricane lantern with warm emissive glow.
	lanternH := min(h-topY-0.12, 0.44)
	bs.iron.AddCylinder(0, topY, 0, 0.075, 0.065, 0.025, 10, true, true)
	bs.iron.AddCylinder(0, topY+0.025, 0, 0.014, 0.012, lanternH*0.42, 6, true, true)
	vnydAddLantern(bs, [3]float64{0, topY + lanternH*0.58, 0}, 0.82)
}

// -----------------------------------------------------------------------------
// Preset 8: tuscan-vineyard (Assembled Mediterranean vineyard estate terrace)
// -----------------------------------------------------------------------------

func vnydBuildTuscanVineyard(bs *vnydBuilderSet, w, d, h float64, rng *vnydRNG) {
	terraceH := 0.28
	halfW := w * 0.48
	halfD := d * 0.48

	// 1. Broad sun-baked limestone courtyard terrace, entry steps, retaining curb & soil vineyard strip.
	bs.limestone.AddBox(-halfW, 0, -halfD, halfW, terraceH, halfD)
	// Front entry steps along +Z leading up to the stone-wall gate.
	bs.limestone.AddBox(-2.20, 0, halfD, 2.20, terraceH*0.52, halfD+0.55)
	// Low stone perimeter retaining walls (rear, west, east).
	wallH := 0.42
	bs.limestone.AddBox(-halfW, terraceH, -halfD, halfW, terraceH+wallH, -halfD+0.30)
	bs.limestone.AddBox(-halfW, terraceH, -halfD, -halfW+0.30, terraceH+wallH, halfD)
	bs.limestone.AddBox(halfW-0.30, terraceH, -halfD, halfW, terraceH+wallH, halfD)
	// Terracotta tile courtyard walkway runner from front gate toward the rear pergola.
	bs.terracotta.AddBox(-1.25, terraceH, -2.40, 1.25, terraceH+0.018, halfD-0.30)

	// 2. Rear-center Mediterranean terrace pergola shading a tasting table.
	var pergola vnydBuilderSet
	vnydBuildTerracePergola(&pergola, 5.40, 3.80, 3.15, rng)
	vnydAppendSet(bs, &pergola, [3]float64{0, terraceH, -4.10}, 0, 0, 0, 1.0)

	var table vnydBuilderSet
	vnydBuildTastingTable(&table, 2.45, 1.65, 1.45, rng)
	vnydAppendSet(bs, &table, [3]float64{0, terraceH + 0.16, -4.10}, 0, 0, 0, 1.0)

	// 3. Front-center limestone wall & wrought-iron estate gate framing the courtyard entrance.
	var gate vnydBuilderSet
	vnydBuildStoneWallGate(&gate, 4.80, 1.15, 3.10, rng)
	vnydAppendSet(bs, &gate, [3]float64{0, terraceH, 5.85}, 0, 0, 0, 1.0)

	// 4. Two parallel grape-trellis rows along the west vineyard terrace.
	for _, tx := range []float64{-5.60, -3.55} {
		var trellis vnydBuilderSet
		vnydBuildGrapeTrellis(&trellis, 4.80, 1.35, 2.25, rng)
		vnydAppendSet(bs, &trellis, [3]float64{tx, terraceH, 0.85}, 0, math.Pi*0.5, 0, 0.96)
	}

	// 5. East courtyard work apron: wine press, amphora storage rack, and loaded harvest cart.
	var press vnydBuilderSet
	vnydBuildWinePress(&press, 2.30, 2.30, 2.55, rng)
	vnydAppendSet(bs, &press, [3]float64{4.70, terraceH, -0.45}, 0, -0.35, 0, 0.98)

	var rack vnydBuilderSet
	vnydBuildAmphoraRack(&rack, 2.50, 1.05, 2.15, rng)
	vnydAppendSet(bs, &rack, [3]float64{5.20, terraceH, -4.40}, 0, -0.45, 0, 0.98)

	var cart vnydBuilderSet
	vnydBuildHarvestCart(&cart, 2.65, 1.45, 1.55, rng)
	vnydAppendSet(bs, &cart, [3]float64{4.25, terraceH, 3.20}, 0, -0.62, 0, 0.98)

	_ = h
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with Mediterranean estate lighting
// -----------------------------------------------------------------------------

// BuildVineyardSceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated vineyard prop GLB asset under style-matched Mediterranean lighting.
func BuildVineyardSceneDoc(glbRelPath string, report VineyardReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.8, radius*2.40)

	az := 0.58
	el := 0.25
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.20, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := vnydLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := vnydResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = vnydResolveStyle(DefaultVineyardStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(220.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.04)
	fogMaxOp := float32(0.36)

	modelID := "vineyard_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    vnydRoundF32(camX),
			Y:    vnydRoundF32(camY),
			PosZ: vnydRoundF32(camZ),
			RotX: vnydRoundF32(camPitch),
			RotY: vnydRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "vineyard_sun_key",
			Name: "Vineyard Sun Key Light",
			X:    vnydRoundF32(cx - dist*0.64),
			Y:    vnydRoundF32(cy + dist*1.12),
			PosZ: vnydRoundF32(cz + dist*0.60),
			RotX: -0.60,
			RotY: -0.64,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "terrace_sky_fill",
			Name: "Terrace Sky Fill Light",
			X:    vnydRoundF32(cx + spanX*0.74),
			Y:    vnydRoundF32(max(2.0, spanY*0.84)),
			PosZ: vnydRoundF32(cz - spanZ*0.56),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     vnydRoundF32(max(16.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Vineyard " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Vineyard - " + report.Type,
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

// BuildVineyardSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated vineyard asset.
func BuildVineyardSceneYAML(glbRelPath string, report VineyardReport) ([]byte, error) {
	doc := BuildVineyardSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate vineyard scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode vineyard scene: %w", err)
	}
	return raw, nil
}

func vnydLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(vnydClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func vnydRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
