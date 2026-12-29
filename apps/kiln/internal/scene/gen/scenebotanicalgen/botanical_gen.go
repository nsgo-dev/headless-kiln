package scenebotanicalgen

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

// Supported procedural Victorian botanical conservatory, palm planter, koi fountain,
// and glass gazebo prop presets for BuildBotanical.
const (
	BotanicalTypeGlassGazebo       = "glass-gazebo"
	BotanicalTypeKoiFountain       = "koi-fountain"
	BotanicalTypePalmPlanter       = "palm-planter"
	BotanicalTypeIronTrellis       = "iron-trellis"
	BotanicalTypeOrchidTerrarium   = "orchid-terrarium"
	BotanicalTypeWroughtBench      = "wrought-bench"
	BotanicalTypeWateringCart      = "watering-cart"
	BotanicalTypeBotanicalPavilion = "botanical-pavilion"
)

// Supported material and conservatory lighting styles for BuildBotanical.
const (
	BotanicalStyleKewWhite      = "kew-white"
	BotanicalStyleVerdigrisIron = "verdigris-iron"
	BotanicalStyleTerracottaSun = "terracotta-sun"
	BotanicalStyleTwilightGlass = "twilight-glass"
)

// Defaults for procedural Victorian botanical prop generation.
const (
	DefaultBotanicalType  = BotanicalTypeGlassGazebo
	DefaultBotanicalStyle = BotanicalStyleKewWhite
	DefaultBotanicalSeed  = int64(1)
)

// BotanicalTypes returns all 8 supported botanical prop presets in canonical order.
func BotanicalTypes() []string {
	return []string{
		BotanicalTypeGlassGazebo,
		BotanicalTypeKoiFountain,
		BotanicalTypePalmPlanter,
		BotanicalTypeIronTrellis,
		BotanicalTypeOrchidTerrarium,
		BotanicalTypeWroughtBench,
		BotanicalTypeWateringCart,
		BotanicalTypeBotanicalPavilion,
	}
}

// BotanicalStyles returns all 4 supported botanical conservatory styles in canonical order.
func BotanicalStyles() []string {
	return []string{
		BotanicalStyleKewWhite,
		BotanicalStyleVerdigrisIron,
		BotanicalStyleTerracottaSun,
		BotanicalStyleTwilightGlass,
	}
}

// BotanicalOptions configures procedural Victorian botanical conservatory and
// garden pavilion prop generation. Generated assets rest flush on y = 0 with
// deterministic geometry, clean UVs, outward unit normals, tangents, and
// multi-material PBR slots.
type BotanicalOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// BotanicalReport summarizes a generated procedural botanical prop asset.
type BotanicalReport struct {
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

type btnlDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func btnlDefaultDims(preset string) (btnlDefaults, bool) {
	switch preset {
	case BotanicalTypeGlassGazebo:
		return btnlDefaults{Width: 5.80, Depth: 5.80, Height: 6.40}, true
	case BotanicalTypeKoiFountain:
		return btnlDefaults{Width: 4.40, Depth: 4.40, Height: 2.35}, true
	case BotanicalTypePalmPlanter:
		return btnlDefaults{Width: 1.85, Depth: 1.85, Height: 2.85}, true
	case BotanicalTypeIronTrellis:
		return btnlDefaults{Width: 2.80, Depth: 1.10, Height: 3.30}, true
	case BotanicalTypeOrchidTerrarium:
		return btnlDefaults{Width: 1.55, Depth: 1.05, Height: 1.95}, true
	case BotanicalTypeWroughtBench:
		return btnlDefaults{Width: 2.20, Depth: 0.95, Height: 2.10}, true
	case BotanicalTypeWateringCart:
		return btnlDefaults{Width: 1.65, Depth: 0.95, Height: 1.35}, true
	case BotanicalTypeBotanicalPavilion:
		return btnlDefaults{Width: 15.50, Depth: 16.50, Height: 7.10}, true
	default:
		return btnlDefaults{}, false
	}
}

type btnlStyleSpec struct {
	ironRGB       [3]float32
	ironRgh       float32
	ironMet       float32
	copperRGB     [3]float32
	copperRgh     float32
	copperMet     float32
	limestoneRGB  [3]float32
	limestoneRgh  float32
	glassRGB      [3]float32
	waterRGB      [3]float32
	terracottaRGB [3]float32
	terracottaRgh float32
	soilRGB       [3]float32
	foliageRGB    [3]float32
	foliageRgh    float32
	orchidRGB     [3]float32
	koiRGB        [3]float32
	lanternRGB    [3]float32
	lanternGain   float32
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

func btnlResolveStyle(name string) (string, btnlStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultBotanicalStyle
	}
	switch s {
	case BotanicalStyleKewWhite:
		return s, btnlStyleSpec{
			ironRGB:       [3]float32{0.91, 0.90, 0.85},
			ironRgh:       0.38,
			ironMet:       0.68,
			copperRGB:     [3]float32{0.34, 0.62, 0.54},
			copperRgh:     0.40,
			copperMet:     0.76,
			limestoneRGB:  [3]float32{0.86, 0.82, 0.74},
			limestoneRgh:  0.80,
			glassRGB:      [3]float32{0.82, 0.94, 0.95},
			waterRGB:      [3]float32{0.16, 0.64, 0.68},
			terracottaRGB: [3]float32{0.72, 0.34, 0.20},
			terracottaRgh: 0.42,
			soilRGB:       [3]float32{0.16, 0.11, 0.08},
			foliageRGB:    [3]float32{0.16, 0.48, 0.22},
			foliageRgh:    0.58,
			orchidRGB:     [3]float32{0.84, 0.24, 0.56},
			koiRGB:        [3]float32{0.94, 0.42, 0.12},
			lanternRGB:    [3]float32{1.00, 0.84, 0.48},
			lanternGain:   3.8,
			skyZenith:     "#2b5d8c",
			skyHorizon:    "#b8d4dc",
			skyGround:     "#2a382c",
			fogColor:      "#a8c6cc",
			keyHex:        "#fff4dc",
			fillHex:       "#8ec4c8",
			ambientHex:    "#5c7066",
			keyIntensity:  2.45,
			fillIntensity: 0.92,
			ambientInt:    0.46,
			iblInt:        0.58,
			fogDensity:    0.0022,
		}, nil
	case BotanicalStyleVerdigrisIron:
		return s, btnlStyleSpec{
			ironRGB:       [3]float32{0.18, 0.34, 0.30},
			ironRgh:       0.46,
			ironMet:       0.78,
			copperRGB:     [3]float32{0.26, 0.54, 0.48},
			copperRgh:     0.44,
			copperMet:     0.74,
			limestoneRGB:  [3]float32{0.72, 0.72, 0.66},
			limestoneRgh:  0.84,
			glassRGB:      [3]float32{0.74, 0.88, 0.86},
			waterRGB:      [3]float32{0.12, 0.52, 0.54},
			terracottaRGB: [3]float32{0.58, 0.28, 0.18},
			terracottaRgh: 0.48,
			soilRGB:       [3]float32{0.13, 0.10, 0.07},
			foliageRGB:    [3]float32{0.12, 0.40, 0.20},
			foliageRgh:    0.62,
			orchidRGB:     [3]float32{0.62, 0.26, 0.78},
			koiRGB:        [3]float32{0.88, 0.52, 0.16},
			lanternRGB:    [3]float32{1.00, 0.78, 0.36},
			lanternGain:   4.4,
			skyZenith:     "#1e3d42",
			skyHorizon:    "#8baea8",
			skyGround:     "#1d2a24",
			fogColor:      "#7a9c96",
			keyHex:        "#f2ebd8",
			fillHex:       "#74a89e",
			ambientHex:    "#4a5e56",
			keyIntensity:  2.15,
			fillIntensity: 0.96,
			ambientInt:    0.42,
			iblInt:        0.52,
			fogDensity:    0.0034,
		}, nil
	case BotanicalStyleTerracottaSun:
		return s, btnlStyleSpec{
			ironRGB:       [3]float32{0.28, 0.20, 0.16},
			ironRgh:       0.42,
			ironMet:       0.80,
			copperRGB:     [3]float32{0.72, 0.44, 0.24},
			copperRgh:     0.34,
			copperMet:     0.86,
			limestoneRGB:  [3]float32{0.88, 0.78, 0.62},
			limestoneRgh:  0.78,
			glassRGB:      [3]float32{0.92, 0.90, 0.80},
			waterRGB:      [3]float32{0.18, 0.68, 0.74},
			terracottaRGB: [3]float32{0.82, 0.36, 0.18},
			terracottaRgh: 0.36,
			soilRGB:       [3]float32{0.20, 0.13, 0.08},
			foliageRGB:    [3]float32{0.24, 0.48, 0.18},
			foliageRgh:    0.56,
			orchidRGB:     [3]float32{0.94, 0.34, 0.28},
			koiRGB:        [3]float32{0.96, 0.56, 0.14},
			lanternRGB:    [3]float32{1.00, 0.80, 0.38},
			lanternGain:   4.0,
			skyZenith:     "#2e4e7c",
			skyHorizon:    "#e6bc8e",
			skyGround:     "#382c20",
			fogColor:      "#d4ae84",
			keyHex:        "#ffe0a8",
			fillHex:       "#8ab4cc",
			ambientHex:    "#6e5a46",
			keyIntensity:  2.60,
			fillIntensity: 0.88,
			ambientInt:    0.45,
			iblInt:        0.56,
			fogDensity:    0.0024,
		}, nil
	case BotanicalStyleTwilightGlass:
		return s, btnlStyleSpec{
			ironRGB:       [3]float32{0.14, 0.16, 0.22},
			ironRgh:       0.36,
			ironMet:       0.84,
			copperRGB:     [3]float32{0.20, 0.44, 0.46},
			copperRgh:     0.42,
			copperMet:     0.78,
			limestoneRGB:  [3]float32{0.58, 0.60, 0.66},
			limestoneRgh:  0.82,
			glassRGB:      [3]float32{0.68, 0.82, 0.96},
			waterRGB:      [3]float32{0.10, 0.42, 0.56},
			terracottaRGB: [3]float32{0.48, 0.22, 0.20},
			terracottaRgh: 0.44,
			soilRGB:       [3]float32{0.10, 0.08, 0.07},
			foliageRGB:    [3]float32{0.10, 0.34, 0.22},
			foliageRgh:    0.64,
			orchidRGB:     [3]float32{0.82, 0.64, 0.96},
			koiRGB:        [3]float32{0.96, 0.48, 0.18},
			lanternRGB:    [3]float32{1.00, 0.74, 0.30},
			lanternGain:   5.8,
			skyZenith:     "#0b1228",
			skyHorizon:    "#324264",
			skyGround:     "#101622",
			fogColor:      "#263450",
			keyHex:        "#c4d6f4",
			fillHex:       "#5272a4",
			ambientHex:    "#2a364c",
			keyIntensity:  1.65,
			fillIntensity: 1.05,
			ambientInt:    0.34,
			iblInt:        0.42,
			fogDensity:    0.0046,
		}, nil
	default:
		return "", btnlStyleSpec{}, fmt.Errorf("scene: unsupported botanical style %q (want one of: %s)", name, strings.Join(BotanicalStyles(), ", "))
	}
}

type btnlResolvedOpts struct {
	preset  string
	style   string
	palette btnlStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims btnlDefaults
	seed    int64
}

func btnlIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func btnlResolveOptions(opts BotanicalOptions) (btnlResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultBotanicalType
	}
	defs, ok := btnlDefaultDims(preset)
	if !ok {
		return btnlResolvedOpts{}, fmt.Errorf("scene: unsupported botanical type %q (want one of: %s)", opts.Type, strings.Join(BotanicalTypes(), ", "))
	}

	styleName, pal, err := btnlResolveStyle(opts.Style)
	if err != nil {
		return btnlResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !btnlIsPosFinite(w) {
		return btnlResolvedOpts{}, fmt.Errorf("scene: botanical width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !btnlIsPosFinite(d) {
		return btnlResolvedOpts{}, fmt.Errorf("scene: botanical depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !btnlIsPosFinite(h) {
		return btnlResolvedOpts{}, fmt.Errorf("scene: botanical height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultBotanicalSeed
	}

	return btnlResolvedOpts{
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

// btnlRNG is a deterministic xorshift64* PRNG for botanical prop generation.
type btnlRNG struct {
	state uint64
}

func btnlNewRNG(seed int64) *btnlRNG {
	s := uint64(seed) ^ 0x42544e4c47415244
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &btnlRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *btnlRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *btnlRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *btnlRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// btnlMeshBuilder accumulates geometry for one PBR material slot.
type btnlMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type btnlBuilderSet struct {
	iron       btnlMeshBuilder
	copper     btnlMeshBuilder
	limestone  btnlMeshBuilder
	glass      btnlMeshBuilder
	water      btnlMeshBuilder
	terracotta btnlMeshBuilder
	soil       btnlMeshBuilder
	foliage    btnlMeshBuilder
	orchid     btnlMeshBuilder
	lantern    btnlMeshBuilder
	koi        btnlMeshBuilder
}

func (bs *btnlBuilderSet) AllBuilders() []*btnlMeshBuilder {
	return []*btnlMeshBuilder{
		&bs.iron,
		&bs.copper,
		&bs.limestone,
		&bs.glass,
		&bs.water,
		&bs.terracotta,
		&bs.soil,
		&bs.foliage,
		&bs.orchid,
		&bs.lantern,
		&bs.koi,
	}
}

func btnlClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func btnlVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func btnlVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func btnlVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func btnlVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func btnlVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func btnlVecNorm(a [3]float64) [3]float64 {
	l := btnlVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func btnlToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func btnlRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func btnlPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *btnlMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := btnlVecSub(c, a)
	ac := btnlVecSub(d, a)
	cr := btnlVecCross(ab, ac)
	if btnlVecLen(cr) < 1e-12 {
		return
	}
	n := btnlVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := btnlToVec3(n)
	b.Pos = append(b.Pos, btnlToVec3(a), btnlToVec3(c), btnlToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv, btnlPlanarUV(a, n, uvScale), btnlPlanarUV(c, n, uvScale), btnlPlanarUV(d, n, uvScale))
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *btnlMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := btnlVecSub(c, a)
	ad := btnlVecSub(e, a)
	cr := btnlVecCross(ab, ad)
	if btnlVecLen(cr) < 1e-12 {
		b.AddTri(a, c, d, uvScale)
		b.AddTri(a, d, e, uvScale)
		return
	}
	n := btnlVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := btnlToVec3(n)
	b.Pos = append(b.Pos, btnlToVec3(a), btnlToVec3(c), btnlToVec3(d), btnlToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		btnlPlanarUV(a, n, uvScale),
		btnlPlanarUV(c, n, uvScale),
		btnlPlanarUV(d, n, uvScale),
		btnlPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *btnlMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *btnlMeshBuilder) AddOrientedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	xform := func(x, y, z float64) [3]float64 {
		return btnlVecAdd(center, btnlRotEuler([3]float64{x, y, z}, rx, ry, rz))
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

func (b *btnlMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

		n0 := btnlVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := btnlVecNorm([3]float64{c1 * nr, ny, s1 * nr})

		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, btnlToVec3(p00), btnlToVec3(p01), btnlToVec3(p11), btnlToVec3(p10))
			b.Nrm = append(b.Nrm, btnlToVec3(n0), btnlToVec3(n0), btnlToVec3(n1), btnlToVec3(n1))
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

func (b *btnlMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	axis := btnlVecSub(c, a)
	length := btnlVecLen(axis)
	if segs < 3 || length < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	dir := btnlVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := btnlVecNorm(btnlVecCross(ref, dir))
	vAxis := btnlVecNorm(btnlVecCross(dir, uAxis))

	dr := rBot - rTop
	slopeLen := math.Sqrt(length*length + dr*dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	pt := func(origin [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return btnlVecAdd(origin, btnlVecAdd(btnlVecScale(uAxis, r*ca), btnlVecScale(vAxis, r*sa)))
	}
	nrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := btnlVecAdd(btnlVecScale(uAxis, ca), btnlVecScale(vAxis, sa))
		return btnlVecNorm(btnlVecAdd(btnlVecScale(rad, nRadial), btnlVecScale(dir, nAxial)))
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
			b.Pos = append(b.Pos, btnlToVec3(p00), btnlToVec3(p10), btnlToVec3(p11), btnlToVec3(p01))
			b.Nrm = append(b.Nrm, btnlToVec3(n0), btnlToVec3(n1), btnlToVec3(n1), btnlToVec3(n0))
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

func (b *btnlMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return btnlVecNorm([3]float64{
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
				b.Pos = append(b.Pos, btnlToVec3(p00), btnlToVec3(p01), btnlToVec3(p11), btnlToVec3(p10))
				b.Nrm = append(b.Nrm,
					btnlToVec3(nrm(phi0, th0)),
					btnlToVec3(nrm(phi0, th1)),
					btnlToVec3(nrm(phi1, th1)),
					btnlToVec3(nrm(phi1, th0)),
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

func (b *btnlMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := btnlVecAdd(center, btnlRotEuler(lp, rx, ry, rz))
		n := btnlVecNorm(btnlRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, btnlToVec3(p00), btnlToVec3(p01), btnlToVec3(p11), btnlToVec3(p10))
			b.Nrm = append(b.Nrm, btnlToVec3(n00), btnlToVec3(n01), btnlToVec3(n11), btnlToVec3(n10))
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

func (b *btnlMeshBuilder) AddFlatRing(center [3]float64, innerR, outerR, thickness float64, segs int, rx, ry, rz float64) {
	if segs < 6 || outerR <= innerR || thickness < 1e-6 {
		return
	}
	hh := thickness * 0.5
	pt := func(r, y, ang float64) [3]float64 {
		lp := [3]float64{r * math.Cos(ang), y, r * math.Sin(ang)}
		return btnlVecAdd(center, btnlRotEuler(lp, rx, ry, rz))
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

func (b *btnlMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := btnlVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = btnlToVec3(n)
		}
	}
}

func (b *btnlMeshBuilder) InternalAppendFrom(src *btnlMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := btnlVecAdd(offset, btnlRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := btnlVecNorm(btnlRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, btnlToVec3(pr))
		b.Nrm = append(b.Nrm, btnlToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func btnlAppendSet(dst, src *btnlBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func btnlSetBoundsY(bs *btnlBuilderSet) (float64, float64) {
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

// BuildBotanical generates a deterministic procedural Victorian botanical
// conservatory, palm planter, koi fountain, or glass gazebo prop asset aligned
// flush to y = 0 with clean UVs, outward unit normals, tangents, and
// multi-material PBR slots.
func BuildBotanical(opts BotanicalOptions) (*scenemodel.Built, BotanicalReport, error) {
	norm, err := btnlResolveOptions(opts)
	if err != nil {
		return nil, BotanicalReport{}, err
	}

	rng := btnlNewRNG(norm.seed)
	var bs btnlBuilderSet

	switch norm.preset {
	case BotanicalTypeGlassGazebo:
		btnlBuildGlassGazebo(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BotanicalTypeKoiFountain:
		btnlBuildKoiFountain(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BotanicalTypePalmPlanter:
		btnlBuildPalmPlanter(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BotanicalTypeIronTrellis:
		btnlBuildIronTrellis(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BotanicalTypeOrchidTerrarium:
		btnlBuildOrchidTerrarium(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BotanicalTypeWroughtBench:
		btnlBuildWroughtBench(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BotanicalTypeWateringCart:
		btnlBuildWateringCart(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BotanicalTypeBotanicalPavilion:
		btnlBuildBotanicalPavilion(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := btnlSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type btnlSlot struct {
		name         string
		builder      *btnlMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []btnlSlot{
		{
			name:      "wrought_iron",
			builder:   &bs.iron,
			color:     math3d.Vec4{X: pal.ironRGB[0], Y: pal.ironRGB[1], Z: pal.ironRGB[2], W: 1.0},
			roughness: pal.ironRgh,
			metallic:  pal.ironMet,
		},
		{
			name:      "verdigris_copper",
			builder:   &bs.copper,
			color:     math3d.Vec4{X: pal.copperRGB[0], Y: pal.copperRGB[1], Z: pal.copperRGB[2], W: 1.0},
			roughness: pal.copperRgh,
			metallic:  pal.copperMet,
		},
		{
			name:      "carved_limestone",
			builder:   &bs.limestone,
			color:     math3d.Vec4{X: pal.limestoneRGB[0], Y: pal.limestoneRGB[1], Z: pal.limestoneRGB[2], W: 1.0},
			roughness: pal.limestoneRgh,
			metallic:  0.02,
		},
		{
			name:         "conservatory_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.34},
			roughness:    0.06,
			metallic:     0.05,
			transmission: 0.78,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:         "pond_water",
			builder:      &bs.water,
			color:        math3d.Vec4{X: pal.waterRGB[0], Y: pal.waterRGB[1], Z: pal.waterRGB[2], W: 0.56},
			roughness:    0.08,
			metallic:     0.04,
			transmission: 0.72,
			ior:          1.33,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "glazed_terracotta",
			builder:   &bs.terracotta,
			color:     math3d.Vec4{X: pal.terracottaRGB[0], Y: pal.terracottaRGB[1], Z: pal.terracottaRGB[2], W: 1.0},
			roughness: pal.terracottaRgh,
			metallic:  0.04,
		},
		{
			name:      "potting_soil",
			builder:   &bs.soil,
			color:     math3d.Vec4{X: pal.soilRGB[0], Y: pal.soilRGB[1], Z: pal.soilRGB[2], W: 1.0},
			roughness: 0.94,
			metallic:  0.00,
		},
		{
			name:        "emerald_foliage",
			builder:     &bs.foliage,
			color:       math3d.Vec4{X: pal.foliageRGB[0], Y: pal.foliageRGB[1], Z: pal.foliageRGB[2], W: 1.0},
			roughness:   pal.foliageRgh,
			metallic:    0.02,
			doubleSided: true,
		},
		{
			name:        "orchid_bloom",
			builder:     &bs.orchid,
			color:       math3d.Vec4{X: pal.orchidRGB[0], Y: pal.orchidRGB[1], Z: pal.orchidRGB[2], W: 1.0},
			roughness:   0.42,
			metallic:    0.02,
			doubleSided: true,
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
			name:      "koi_ceramic",
			builder:   &bs.koi,
			color:     math3d.Vec4{X: pal.koiRGB[0], Y: pal.koiRGB[1], Z: pal.koiRGB[2], W: 1.0},
			roughness: 0.28,
			metallic:  0.08,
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
			return nil, BotanicalReport{}, fmt.Errorf("scene: botanical %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, BotanicalReport{}, fmt.Errorf("scene: botanical %q produced no geometry", norm.preset)
	}

	nodeName := "botanical_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, BotanicalReport{}, err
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

	report := BotanicalReport{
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
// Shared botanical sub-assembly helpers
// -----------------------------------------------------------------------------

// btnlAddGardenLantern builds an octagonal Victorian hanging or post-mounted
// garden lantern with wrought iron ribs, verdigris copper cap, and emissive core.
func btnlAddGardenLantern(bs *btnlBuilderSet, center [3]float64, scale float64) {
	r := 0.14 * scale
	h := 0.28 * scale
	yBot := center[1] - h*0.5
	yTop := center[1] + h*0.5

	// Bottom copper finial and base cup.
	bs.copper.AddCylinder(center[0], yBot-0.06*scale, center[2], 0.008*scale, 0.04*scale, 0.06*scale, 6, true, true)
	bs.iron.AddCylinder(center[0], yBot, center[2], r*0.72, r*0.92, 0.04*scale, 6, true, true)

	// Glowing lantern glass chamber.
	bs.lantern.AddCylinder(center[0], yBot+0.03*scale, center[2], r*0.72, r*0.84, h-0.06*scale, 6, true, true)

	// Six slender wrought iron corner ribs.
	for i := range 6 {
		ang := 2.0 * math.Pi * float64(i) / 6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{center[0] + r*0.78*ca, yBot + 0.02*scale, center[2] + r*0.78*sa}
		p1 := [3]float64{center[0] + r*0.92*ca, yTop - 0.02*scale, center[2] + r*0.92*sa}
		bs.iron.AddCylinderBetween(p0, p1, 0.011*scale, 0.011*scale, 5, true, true)
	}

	// Tiered verdigris copper hood and top ring.
	bs.iron.AddCylinder(center[0], yTop-0.03*scale, center[2], r*1.02, r*0.96, 0.035*scale, 6, true, true)
	bs.copper.AddCylinder(center[0], yTop, center[2], r*1.08, r*0.24, 0.11*scale, 6, true, true)
	bs.copper.AddSphere([3]float64{center[0], yTop + 0.13*scale, center[2]}, 0.032*scale, 0.036*scale, 0.032*scale, 5, 6)
}

// btnlAddPalmFrond builds a graceful arching palm frond with central rachis
// stem and paired angled emerald leaflet blades.
func btnlAddPalmFrond(bs *btnlBuilderSet, origin [3]float64, yaw, pitch, length, spread float64) {
	segs := 6
	prev := origin
	dirH := [3]float64{math.Cos(yaw), 0, math.Sin(yaw)}
	side := [3]float64{-math.Sin(yaw), 0, math.Cos(yaw)}

	for i := 1; i <= segs; i++ {
		t := float64(i) / float64(segs)
		archR := length * t
		// Rise then droop gracefully at the tip.
		archY := length * (math.Sin(pitch)*t - 0.52*t*t)
		curr := [3]float64{
			origin[0] + dirH[0]*archR,
			origin[1] + archY,
			origin[2] + dirH[2]*archR,
		}
		rStem := 0.022 * (1.0 - 0.65*t)
		bs.foliage.AddCylinderBetween(prev, curr, rStem, rStem*0.82, 5, i == 1, i == segs)

		// Paired leaflet blades along the mid-to-tip sections.
		if i >= 2 {
			bladeLen := spread * math.Sin(math.Pi*t*0.88)
			bladeW := 0.055 * (1.0 - 0.35*t)
			for _, sgn := range []float64{-1, 1} {
				tip := [3]float64{
					curr[0] + side[0]*sgn*bladeLen + dirH[0]*bladeLen*0.32,
					curr[1] - bladeLen*0.22,
					curr[2] + side[2]*sgn*bladeLen + dirH[2]*bladeLen*0.32,
				}
				mid := [3]float64{
					0.5*(curr[0]+tip[0]) + dirH[0]*0.02,
					0.5*(curr[1]+tip[1]) + 0.025,
					0.5*(curr[2]+tip[2]) + dirH[2]*0.02,
				}
				left := btnlVecAdd(mid, btnlVecScale(dirH, -bladeW))
				right := btnlVecAdd(mid, btnlVecScale(dirH, bladeW))
				bs.foliage.AddTri(curr, left, tip, 2.0)
				bs.foliage.AddTri(curr, tip, right, 2.0)
			}
		}
		prev = curr
	}
}

// btnlAddFernTuft builds a radial cluster of small arching fern fronds.
func btnlAddFernTuft(bs *btnlBuilderSet, origin [3]float64, count int, radius, height, seedYaw float64) {
	for i := range count {
		ang := seedYaw + 2.0*math.Pi*float64(i)/float64(count)
		ca, sa := math.Cos(ang), math.Sin(ang)
		sx, sz := -sa, ca
		w := radius * 0.24
		pBase := origin
		pMid := [3]float64{origin[0] + ca*radius*0.55, origin[1] + height*0.82, origin[2] + sa*radius*0.55}
		pTip := [3]float64{origin[0] + ca*radius, origin[1] + height*0.42, origin[2] + sa*radius}
		pL := [3]float64{pMid[0] - sx*w, pMid[1], pMid[2] - sz*w}
		pR := [3]float64{pMid[0] + sx*w, pMid[1], pMid[2] + sz*w}
		bs.foliage.AddTri(pBase, pL, pTip, 2.0)
		bs.foliage.AddTri(pBase, pTip, pR, 2.0)
	}
}

// btnlAddOrchidSpike builds an arching flower stem carrying vibrant multi-petal orchid blooms.
func btnlAddOrchidSpike(bs *btnlBuilderSet, origin [3]float64, yaw, height, bloomScale float64) {
	ca, sa := math.Cos(yaw), math.Sin(yaw)
	segs := 5
	prev := origin
	for i := 1; i <= segs; i++ {
		t := float64(i) / float64(segs)
		reach := height * 0.42 * t * t
		y := height * (t - 0.14*t*t)
		curr := [3]float64{origin[0] + ca*reach, origin[1] + y, origin[2] + sa*reach}
		bs.foliage.AddCylinderBetween(prev, curr, 0.009, 0.007, 4, i == 1, i == segs)

		if i >= 3 {
			// 5-petal star blossom plus contrasting center labellum.
			bR := 0.055 * bloomScale * (1.15 - 0.15*t)
			for p := range 5 {
				pa := yaw + 2.0*math.Pi*float64(p)/5.0
				px := math.Cos(pa) * bR
				py := math.Sin(pa) * bR * 0.72
				pz := math.Sin(pa) * bR * 0.55
				tip := [3]float64{curr[0] + px, curr[1] + py, curr[2] + pz}
				side := [3]float64{-math.Sin(pa) * bR * 0.34, 0.012 * bloomScale, math.Cos(pa) * bR * 0.34}
				p1 := btnlVecAdd(curr, btnlVecScale(side, 1))
				p2 := btnlVecAdd(curr, btnlVecScale(side, -1))
				bs.orchid.AddTri(p1, tip, p2, 3.0)
			}
			bs.koi.AddSphere(curr, bR*0.24, bR*0.24, bR*0.24, 4, 5)
		}
		prev = curr
	}
}

// btnlAddPottedPlant adds a glazed terracotta pot with soil and lush fern/orchid foliage.
func btnlAddPottedPlant(bs *btnlBuilderSet, center [3]float64, potR, potH float64, withOrchid bool, yaw float64) {
	bs.terracotta.AddCylinder(center[0], center[1], center[2], potR*0.72, potR*0.95, potH*0.86, 12, true, false)
	bs.terracotta.AddCylinder(center[0], center[1]+potH*0.84, center[2], potR*1.04, potR*1.04, potH*0.16, 12, true, true)
	bs.soil.AddCylinder(center[0], center[1]+potH*0.80, center[2], potR*0.86, potR*0.86, potH*0.12, 10, false, true)
	top := [3]float64{center[0], center[1] + potH*0.90, center[2]}
	btnlAddFernTuft(bs, top, 7, potR*1.65, potH*0.95, yaw)
	if withOrchid {
		btnlAddOrchidSpike(bs, top, yaw+0.4, potH*1.35, potR*3.4)
		btnlAddOrchidSpike(bs, top, yaw+2.6, potH*1.15, potR*3.0)
	}
}

// -----------------------------------------------------------------------------
// Preset 1: glass-gazebo (Octagonal Victorian glass conservatory gazebo)
// -----------------------------------------------------------------------------

func btnlBuildGlassGazebo(bs *btnlBuilderSet, w, d, h float64, rng *btnlRNG) {
	rOuter := 0.5 * min(w, d)
	plinthH := 0.34
	wallH := h * 0.44
	eaveY := plinthH + wallH
	domeH := h * 0.30
	cupolaH := h * 0.16

	// 1. Stepped octagonal carved limestone plinth and floor tiles.
	bs.limestone.AddCylinder(0, 0, 0, rOuter, rOuter*0.99, plinthH*0.52, 8, true, true)
	bs.limestone.AddCylinder(0, plinthH*0.50, 0, rOuter*0.94, rOuter*0.93, plinthH*0.50, 8, true, true)
	// Decorative stone compass inlay on floor.
	bs.copper.AddFlatRing([3]float64{0, plinthH + 0.008, 0}, rOuter*0.42, rOuter*0.48, 0.015, 8, 0, 0, 0)

	// Entry steps on +Z and -Z sides.
	for _, sgn := range []float64{-1, 1} {
		zBase := sgn * (rOuter * 0.90)
		bs.limestone.AddBox(-0.85, 0, zBase, 0.85, plinthH*0.52, zBase+sgn*0.42)
		bs.limestone.AddBox(-0.78, plinthH*0.50, zBase-sgn*0.08, 0.78, plinthH, zBase+sgn*0.20)
	}

	colR := rOuter * 0.84
	// 2. Eight fluted painted wrought iron columns, dwarf limestone walls, and glass panes.
	for i := range 8 {
		a0 := 2.0*math.Pi*float64(i)/8.0 + math.Pi/8.0
		a1 := 2.0*math.Pi*float64(i+1)/8.0 + math.Pi/8.0
		x0, z0 := colR*math.Cos(a0), colR*math.Sin(a0)
		x1, z1 := colR*math.Cos(a1), colR*math.Sin(a1)

		// Column plinth, shaft, and decorative capital ring.
		bs.limestone.AddCylinder(x0, plinthH, z0, 0.14, 0.12, 0.22, 8, true, true)
		bs.iron.AddCylinder(x0, plinthH+0.22, z0, 0.075, 0.068, wallH-0.22, 10, true, true)
		bs.copper.AddTorus([3]float64{x0, eaveY - 0.12, z0}, 0.095, 0.025, 10, 6, 0, 0, 0)

		// Midpoint & bay orientation.
		mx, mz := 0.5*(x0+x1), 0.5*(z0+z1)
		bayVec := btnlVecSub([3]float64{x1, 0, z1}, [3]float64{x0, 0, z0})
		bayLen := btnlVecLen(bayVec)
		bayYaw := math.Atan2(-bayVec[2], bayVec[0])

		// Leave bays i==1 (+Z) and i==5 (-Z) open as arched entryways.
		isEntry := (i == 1 || i == 5)
		if isEntry {
			// Arched wrought iron entryway header and scrollwork brackets.
			bs.iron.AddOrientedBox([3]float64{mx, eaveY - 0.14, mz}, bayLen, 0.12, 0.10, 0, bayYaw, 0)
			for _, side := range []float64{-0.34, 0.34} {
				bx := mx + bayVec[0]*side
				bz := mz + bayVec[2]*side
				bs.copper.AddTorus([3]float64{bx, eaveY - 0.34, bz}, 0.14, 0.020, 10, 5, math.Pi/2, bayYaw, 0)
			}
		} else {
			// Dwarf carved limestone parapet wall with moulded sill.
			dwarfH := 0.72
			bs.limestone.AddOrientedBox([3]float64{mx, plinthH + dwarfH*0.5, mz}, bayLen*0.92, dwarfH, 0.18, 0, bayYaw, 0)
			bs.limestone.AddOrientedBox([3]float64{mx, plinthH + dwarfH + 0.04, mz}, bayLen*0.96, 0.08, 0.24, 0, bayYaw, 0)

			// Tall conservatory glass pane with slender iron mullions & transom bars.
			glassBot := plinthH + dwarfH + 0.08
			glassH := eaveY - glassBot - 0.10
			bs.glass.AddOrientedBox([3]float64{mx, glassBot + glassH*0.5, mz}, bayLen*0.86, glassH, 0.025, 0, bayYaw, 0)
			// Vertical center mullion + 2 horizontal transoms.
			bs.iron.AddOrientedBox([3]float64{mx, glassBot + glassH*0.5, mz}, 0.045, glassH, 0.055, 0, bayYaw, 0)
			bs.iron.AddOrientedBox([3]float64{mx, glassBot + glassH*0.38, mz}, bayLen*0.90, 0.045, 0.055, 0, bayYaw, 0)
			bs.iron.AddOrientedBox([3]float64{mx, glassBot + glassH*0.76, mz}, bayLen*0.90, 0.045, 0.055, 0, bayYaw, 0)
		}

		// Upper frieze rail and decorative verdigris copper cornice.
		bs.iron.AddOrientedBox([3]float64{mx, eaveY - 0.05, mz}, bayLen*1.04, 0.14, 0.16, 0, bayYaw, 0)
		bs.copper.AddOrientedBox([3]float64{mx, eaveY + 0.06, mz}, bayLen*1.08, 0.10, 0.22, 0, bayYaw, 0)
	}

	// 3. Ribbed Victorian ogee/domed conservatory glass roof (3 stacked curved tiers).
	tiers := 5
	cupolaR := colR * 0.28
	for t := range tiers {
		f0 := float64(t) / float64(tiers)
		f1 := float64(t+1) / float64(tiers)
		// Graceful convex conservatory dome profile.
		r0 := cupolaR + (colR-cupolaR)*math.Cos(f0*math.Pi*0.48)
		r1 := cupolaR + (colR-cupolaR)*math.Cos(f1*math.Pi*0.48)
		y0 := eaveY + 0.08 + domeH*math.Sin(f0*math.Pi*0.5)
		y1 := eaveY + 0.08 + domeH*math.Sin(f1*math.Pi*0.5)

		for i := range 8 {
			a0 := 2.0*math.Pi*float64(i)/8.0 + math.Pi/8.0
			a1 := 2.0*math.Pi*float64(i+1)/8.0 + math.Pi/8.0
			p00 := [3]float64{r0 * math.Cos(a0), y0, r0 * math.Sin(a0)}
			p10 := [3]float64{r0 * math.Cos(a1), y0, r0 * math.Sin(a1)}
			p11 := [3]float64{r1 * math.Cos(a1), y1, r1 * math.Sin(a1)}
			p01 := [3]float64{r1 * math.Cos(a0), y1, r1 * math.Sin(a0)}

			bs.glass.AddQuad(p00, p01, p11, p10, 1.0)
			// Curved wrought iron roof ribs along corners and horizontal purlin rings.
			bs.iron.AddCylinderBetween(p00, p01, 0.042, 0.036, 6, false, false)
			bs.iron.AddCylinderBetween(p01, p11, 0.026, 0.026, 5, false, false)
		}
	}

	// 4. Crown cupola with verdigris copper spire and finial.
	cupolaY := eaveY + 0.08 + domeH
	bs.iron.AddCylinder(0, cupolaY, 0, cupolaR*1.08, cupolaR*1.04, 0.14, 8, true, true)
	bs.glass.AddCylinder(0, cupolaY+0.14, 0, cupolaR*0.86, cupolaR*0.86, cupolaH*0.48, 8, false, false)
	for i := range 8 {
		ang := 2.0*math.Pi*float64(i)/8.0 + math.Pi/8.0
		px, pz := cupolaR*0.92*math.Cos(ang), cupolaR*0.92*math.Sin(ang)
		bs.iron.AddCylinder(px, cupolaY+0.14, pz, 0.028, 0.024, cupolaH*0.50, 6, true, true)
	}
	bs.copper.AddCylinder(0, cupolaY+0.14+cupolaH*0.48, 0, cupolaR*1.12, 0.04, cupolaH*0.54, 8, true, true)
	bs.copper.AddCylinder(0, cupolaY+cupolaH*1.12, 0, 0.028, 0.008, 0.42, 6, true, true)
	bs.copper.AddSphere([3]float64{0, cupolaY + cupolaH*1.12 + 0.16, 0}, 0.075, 0.075, 0.075, 6, 8)

	// 5. Suspended Victorian chandelier garden lantern inside the dome.
	lanternY := eaveY - 0.55
	bs.iron.AddCylinder(0, lanternY+0.26, 0, 0.016, 0.016, cupolaY-lanternY-0.12, 6, true, true)
	btnlAddGardenLantern(bs, [3]float64{0, lanternY, 0}, 1.45)

	// 6. Flanking interior terracotta fern & orchid urns near the entryways.
	yawSeed := rng.RangeF(0, math.Pi*2)
	for _, pos := range [][2]float64{{-1.25, 1.35}, {1.25, 1.35}, {-1.25, -1.35}, {1.25, -1.35}} {
		btnlAddPottedPlant(bs, [3]float64{pos[0], plinthH, pos[1]}, 0.24, 0.34, true, yawSeed+pos[0])
	}
}

// -----------------------------------------------------------------------------
// Preset 2: koi-fountain (Carved limestone multi-tier koi pond & fountain)
// -----------------------------------------------------------------------------

func btnlBuildKoiFountain(bs *btnlBuilderSet, w, d, h float64, rng *btnlRNG) {
	rBasin := 0.48 * min(w, d)
	basinH := 0.54
	waterY := basinH - 0.10

	// 1. Octagonal carved cream limestone outer basin wall & moulded coping rim.
	bs.limestone.AddCylinder(0, 0, 0, rBasin*1.04, rBasin*1.02, 0.12, 16, true, true)
	bs.limestone.AddFlatRing([3]float64{0, basinH * 0.52, 0}, rBasin*0.84, rBasin*0.98, basinH*0.84, 16, 0, 0, 0)
	bs.limestone.AddFlatRing([3]float64{0, basinH + 0.04, 0}, rBasin*0.80, rBasin*1.04, 0.09, 16, 0, 0, 0)
	// Basin floor.
	bs.limestone.AddCylinder(0, 0.08, 0, rBasin*0.88, rBasin*0.88, 0.10, 16, true, true)

	// 2. Translucent turquoise pond water surface & concentric ripple rings.
	bs.water.AddCylinder(0, waterY-0.03, 0, rBasin*0.85, rBasin*0.85, 0.03, 20, false, true)
	bs.water.AddTorus([3]float64{0, waterY + 0.005, 0}, rBasin*0.42, 0.012, 20, 5, 0, 0, 0)
	bs.water.AddTorus([3]float64{0, waterY + 0.005, 0}, rBasin*0.64, 0.010, 20, 5, 0, 0, 0)

	// 3. Central sculpted limestone pedestal, twin stacked fountain bowls, and copper finial spout.
	pedH := h * 0.46
	bs.limestone.AddCylinder(0, 0.16, 0, 0.42, 0.34, 0.32, 12, true, true)
	bs.limestone.AddCylinder(0, 0.48, 0, 0.26, 0.20, pedH-0.48, 12, true, true)

	// Lower wide scalloped bowl.
	bowl1Y := pedH
	bs.limestone.AddCylinder(0, bowl1Y-0.14, 0, 0.24, 0.78, 0.22, 16, true, true)
	bs.limestone.AddFlatRing([3]float64{0, bowl1Y + 0.10, 0}, 0.68, 0.82, 0.08, 16, 0, 0, 0)
	bs.water.AddCylinder(0, bowl1Y+0.06, 0, 0.72, 0.72, 0.03, 16, false, true)

	// Upper lotus bowl.
	bowl2Y := h * 0.74
	bs.limestone.AddCylinder(0, bowl1Y+0.08, 0, 0.18, 0.14, bowl2Y-bowl1Y-0.16, 10, true, true)
	bs.limestone.AddCylinder(0, bowl2Y-0.10, 0, 0.16, 0.44, 0.16, 14, true, true)
	bs.limestone.AddFlatRing([3]float64{0, bowl2Y + 0.07, 0}, 0.36, 0.47, 0.06, 14, 0, 0, 0)
	bs.water.AddCylinder(0, bowl2Y+0.05, 0, 0.39, 0.39, 0.025, 14, false, true)

	// Verdigris copper crown finial & spout nozzle.
	bs.copper.AddCylinder(0, bowl2Y+0.06, 0, 0.11, 0.04, h*0.18, 10, true, true)
	bs.copper.AddSphere([3]float64{0, bowl2Y + 0.06 + h*0.19, 0}, 0.075, 0.085, 0.075, 6, 8)
	// Cascading translucent water arcs from finial -> bowl2 -> bowl1 -> pond.
	for i := range 6 {
		ang := 2.0 * math.Pi * float64(i) / 6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		bs.water.AddCylinderBetween(
			[3]float64{ca * 0.05, bowl2Y + 0.06 + h*0.16, sa * 0.05},
			[3]float64{ca * 0.28, bowl2Y + 0.07, sa * 0.28},
			0.016, 0.024, 5, false, false,
		)
		bs.water.AddCylinderBetween(
			[3]float64{ca * 0.42, bowl2Y + 0.07, sa * 0.42},
			[3]float64{ca * 0.58, bowl1Y + 0.08, sa * 0.58},
			0.020, 0.032, 5, false, false,
		)
		bs.water.AddCylinderBetween(
			[3]float64{ca * 0.78, bowl1Y + 0.10, sa * 0.78},
			[3]float64{ca * 1.12, waterY, sa * 1.12},
			0.024, 0.038, 5, false, false,
		)
	}

	// 4. Stylized koi fish swimming in the turquoise basin + floating lily pads with lotus blooms.
	baseAng := rng.RangeF(0, math.Pi*2)
	for i := range 5 {
		ang := baseAng + 2.0*math.Pi*float64(i)/5.0 + rng.RangeF(-0.2, 0.2)
		dist := rBasin * rng.RangeF(0.42, 0.68)
		kx, kz := dist*math.Cos(ang), dist*math.Sin(ang)
		swimYaw := ang + math.Pi*0.5
		// Curved koi body + tail fin.
		bs.koi.AddSphere([3]float64{kx, waterY - 0.02, kz}, 0.14, 0.042, 0.052, 6, 8)
		tailX := kx - math.Cos(swimYaw)*0.15
		tailZ := kz - math.Sin(swimYaw)*0.15
		bs.koi.AddOrientedBox([3]float64{tailX, waterY - 0.015, tailZ}, 0.11, 0.014, 0.08, 0, -swimYaw, 0)
	}

	// Floating emerald lily pads & vibrant lotus blooms.
	for i := range 7 {
		ang := baseAng + 0.4 + 2.0*math.Pi*float64(i)/7.0
		dist := rBasin * (0.48 + 0.22*float64(i%2))
		lx, lz := dist*math.Cos(ang), dist*math.Sin(ang)
		padR := 0.16 + 0.04*float64(i%3)
		bs.foliage.AddCylinder(lx, waterY+0.004, lz, padR, padR, 0.012, 10, true, true)
		if i%2 == 0 {
			for p := range 6 {
				pa := ang + 2.0*math.Pi*float64(p)/6.0
				tip := [3]float64{lx + math.Cos(pa)*0.09, waterY + 0.065, lz + math.Sin(pa)*0.09}
				p1 := [3]float64{lx + math.Cos(pa-0.4)*0.03, waterY + 0.02, lz + math.Sin(pa-0.4)*0.03}
				p2 := [3]float64{lx + math.Cos(pa+0.4)*0.03, waterY + 0.02, lz + math.Sin(pa+0.4)*0.03}
				bs.orchid.AddTri(p1, tip, p2, 2.0)
			}
		}
	}

	// 5. Four wrought iron garden bollard lanterns mounted around the outer rim.
	for i := range 4 {
		ang := math.Pi*0.25 + 2.0*math.Pi*float64(i)/4.0
		px, pz := (rBasin*0.93)*math.Cos(ang), (rBasin*0.93)*math.Sin(ang)
		bs.iron.AddCylinder(px, basinH+0.06, pz, 0.045, 0.032, 0.34, 8, true, true)
		btnlAddGardenLantern(bs, [3]float64{px, basinH + 0.50, pz}, 0.72)
	}
}

// -----------------------------------------------------------------------------
// Preset 3: palm-planter (Victorian conservatory palm planter urn)
// -----------------------------------------------------------------------------

func btnlBuildPalmPlanter(bs *btnlBuilderSet, w, d, h float64, rng *btnlRNG) {
	potR := 0.28 * min(w, d)
	plinthH := 0.24
	potH := h * 0.30
	soilY := plinthH + potH - 0.04

	// 1. Moulded octagonal carved limestone pedestal base.
	bs.limestone.AddCylinder(0, 0, 0, potR*1.12, potR*1.06, plinthH*0.55, 8, true, true)
	bs.limestone.AddCylinder(0, plinthH*0.55, 0, potR*0.96, potR*0.90, plinthH*0.45, 8, true, true)

	// 2. Ribbed glazed terracotta urn with rolled rim & verdigris copper ring handles.
	bs.terracotta.AddCylinder(0, plinthH, 0, potR*0.66, potR*0.94, potH*0.82, 16, true, false)
	bs.terracotta.AddCylinder(0, plinthH+potH*0.80, 0, potR*1.04, potR*1.06, potH*0.18, 16, true, true)
	bs.copper.AddTorus([3]float64{0, plinthH + potH*0.54, 0}, potR*0.86, 0.024, 16, 6, 0, 0, 0)
	// Side ring handles.
	for _, sgn := range []float64{-1, 1} {
		bs.copper.AddTorus([3]float64{sgn * potR * 0.94, plinthH + potH*0.54, 0}, 0.075, 0.016, 10, 5, 0, math.Pi/2, 0)
	}

	// 3. Rich dark potting soil mound & small limestone river stones.
	bs.soil.AddCylinder(0, plinthH+potH*0.76, 0, potR*0.88, potR*0.88, potH*0.14, 14, false, true)
	bs.soil.AddSphere([3]float64{0, soilY - 0.02, 0}, potR*0.82, 0.12, potR*0.82, 6, 12)
	for i := range 6 {
		ang := 2.0 * math.Pi * float64(i) / 6.0
		bs.limestone.AddSphere([3]float64{math.Cos(ang) * potR * 0.56, soilY + 0.02, math.Sin(ang) * potR * 0.56}, 0.055, 0.032, 0.045, 5, 6)
	}

	// 4. Ringed palm trunk(s) erupting into tiered arching emerald palm fronds.
	trunkH := h * 0.34
	segs := 6
	for s := range segs {
		y0 := soilY + trunkH*float64(s)/float64(segs)
		sh := trunkH / float64(segs)
		r0 := 0.105 - 0.025*float64(s)/float64(segs)
		bs.soil.AddCylinder(0, y0, 0, r0*1.06, r0*0.92, sh*1.04, 10, true, true)
	}

	crownOrigin := [3]float64{0, soilY + trunkH, 0}
	yawBase := rng.RangeF(0, math.Pi*2)
	// Lower spreading ring of 7 fronds.
	for i := range 7 {
		yaw := yawBase + 2.0*math.Pi*float64(i)/7.0 + rng.RangeF(-0.12, 0.12)
		btnlAddPalmFrond(bs, crownOrigin, yaw, 0.62+rng.RangeF(-0.08, 0.08), 0.92*min(w, d)*0.58, 0.24)
	}
	// Upper upright ring of 5 fronds.
	for i := range 5 {
		yaw := yawBase + 0.35 + 2.0*math.Pi*float64(i)/5.0
		btnlAddPalmFrond(bs, [3]float64{0, crownOrigin[1] + 0.08, 0}, yaw, 0.98+rng.RangeF(-0.08, 0.08), 0.78*min(w, d)*0.54, 0.20)
	}

	// 5. Understory ferns, accent orchid cluster, and warm garden stake lantern.
	btnlAddFernTuft(bs, [3]float64{0, soilY + 0.04, 0}, 8, potR*1.15, 0.42, yawBase+0.5)
	btnlAddOrchidSpike(bs, [3]float64{potR * 0.36, soilY + 0.04, potR * 0.20}, yawBase+0.8, 0.56, 0.95)
	// Wrought iron botanical specimen stake light at rim.
	stakeX, stakeZ := -potR*0.62, potR*0.42
	bs.iron.AddCylinder(stakeX, soilY, stakeZ, 0.016, 0.012, 0.52, 6, true, true)
	btnlAddGardenLantern(bs, [3]float64{stakeX, soilY + 0.58, stakeZ}, 0.58)
}

// -----------------------------------------------------------------------------
// Preset 4: iron-trellis (Arched Victorian wrought iron vine trellis & arbor)
// -----------------------------------------------------------------------------

func btnlBuildIronTrellis(bs *btnlBuilderSet, w, d, h float64, rng *btnlRNG) {
	halfW := w * 0.46
	halfD := d * 0.40
	archR := halfW - 0.14
	springY := h - archR - 0.24
	if springY < h*0.46 {
		springY = h * 0.46
		archR = h - springY - 0.20
	}

	// 1. Paired carved limestone footing plinths & twin side lattice frames.
	for _, sx := range []float64{-1, 1} {
		cx := sx * halfW
		bs.limestone.AddBox(cx-0.18, 0, -halfD-0.10, cx+0.18, 0.20, halfD+0.10)

		// Front and rear vertical wrought iron posts.
		for _, sz := range []float64{-1, 1} {
			pz := sz * halfD
			bs.iron.AddCylinder(cx, 0.20, pz, 0.036, 0.032, springY-0.20, 8, true, true)
			bs.copper.AddTorus([3]float64{cx, springY - 0.04, pz}, 0.048, 0.016, 8, 5, 0, 0, 0)
		}

		// Horizontal lattice crossbars.
		bars := 6
		for b := range bars {
			by := 0.38 + (springY-0.52)*float64(b)/float64(bars-1)
			bs.iron.AddCylinderBetween([3]float64{cx, by, -halfD}, [3]float64{cx, by, halfD}, 0.016, 0.016, 5, true, true)
		}
		// Diagonal diamond lattice rods on each side panel.
		for b := range bars - 1 {
			y0 := 0.38 + (springY-0.52)*float64(b)/float64(bars-1)
			y1 := 0.38 + (springY-0.52)*float64(b+1)/float64(bars-1)
			bs.iron.AddCylinderBetween([3]float64{cx, y0, -halfD}, [3]float64{cx, y1, halfD}, 0.012, 0.012, 5, false, false)
			bs.iron.AddCylinderBetween([3]float64{cx, y0, halfD}, [3]float64{cx, y1, -halfD}, 0.012, 0.012, 5, false, false)
		}

		// Flanking glazed terracotta vine pots at the outer base.
		btnlAddPottedPlant(bs, [3]float64{cx + sx*0.24, 0, 0}, 0.20, 0.32, true, rng.RangeF(0, math.Pi*2))
	}

	// 2. Double-arch Victorian wrought iron roof ribs, radial spokes, and copper crest finial.
	archSegs := 14
	for _, sz := range []float64{-1, 1} {
		pz := sz * halfD
		var prevOut, prevIn [3]float64
		for i := 0; i <= archSegs; i++ {
			ang := math.Pi * float64(i) / float64(archSegs)
			pOut := [3]float64{halfW * math.Cos(ang), springY + (archR+0.12)*math.Sin(ang), pz}
			pIn := [3]float64{(halfW - 0.16) * math.Cos(ang), springY + (archR-0.04)*math.Sin(ang), pz}
			if i > 0 {
				bs.iron.AddCylinderBetween(prevOut, pOut, 0.030, 0.030, 6, false, false)
				bs.iron.AddCylinderBetween(prevIn, pIn, 0.018, 0.018, 5, false, false)
			}
			if i%2 == 0 {
				bs.iron.AddCylinderBetween(pIn, pOut, 0.013, 0.013, 5, false, false)
			}
			prevOut = pOut
			prevIn = pIn
		}
	}
	// Longitudinal tie rods connecting front and rear arches.
	for i := 0; i <= archSegs; i += 2 {
		ang := math.Pi * float64(i) / float64(archSegs)
		px := halfW * math.Cos(ang)
		py := springY + (archR+0.12)*math.Sin(ang)
		bs.iron.AddCylinderBetween([3]float64{px, py, -halfD}, [3]float64{px, py, halfD}, 0.015, 0.015, 5, true, true)
	}

	// Verdigris copper apex rosette & finial spire.
	apexY := springY + archR + 0.12
	bs.copper.AddCylinder(0, apexY, 0, 0.045, 0.012, 0.24, 8, true, true)
	bs.copper.AddSphere([3]float64{0, apexY + 0.10, 0}, 0.065, 0.065, 0.065, 6, 8)

	// 3. Climbing vines, lush emerald foliage clusters, and orchid/rose blossoms wrapping the arbor.
	vinePhase := rng.RangeF(0, math.Pi*2)
	for _, sx := range []float64{-1, 1} {
		var prevV [3]float64
		steps := 16
		for i := 0; i <= steps; i++ {
			t := float64(i) / float64(steps)
			var vx, vy, vz float64
			if t < 0.55 {
				u := t / 0.55
				vx = sx * (halfW + 0.05*math.Sin(u*math.Pi*4+vinePhase))
				vy = 0.26 + (springY-0.26)*u
				vz = halfD * 0.85 * math.Sin(u*math.Pi*3+vinePhase)
			} else {
				u := (t - 0.55) / 0.45
				ang := u * math.Pi * 0.48
				if sx < 0 {
					ang = math.Pi - ang
				}
				vx = (halfW + 0.03) * math.Cos(ang)
				vy = springY + (archR+0.15)*math.Sin(ang)
				vz = halfD * 0.72 * math.Cos(u*math.Pi*3+vinePhase)
			}
			curr := [3]float64{vx, vy, vz}
			if i > 0 {
				bs.foliage.AddCylinderBetween(prevV, curr, 0.016, 0.014, 5, false, false)
			}
			if i >= 2 && i%2 == 0 {
				btnlAddFernTuft(bs, curr, 5, 0.22, 0.14, vinePhase+float64(i))
				bs.orchid.AddSphere([3]float64{vx + 0.04*sx, vy + 0.04, vz}, 0.055, 0.045, 0.055, 5, 6)
			}
			prevV = curr
		}
	}

	// 4. Warm emissive Victorian hanging lantern suspended under the arch crown.
	bs.iron.AddCylinder(0, apexY-0.44, 0, 0.012, 0.012, 0.44, 5, true, true)
	btnlAddGardenLantern(bs, [3]float64{0, apexY - 0.56, 0}, 0.90)
}

// -----------------------------------------------------------------------------
// Preset 5: orchid-terrarium (Victorian Wardian glass orchid display case)
// -----------------------------------------------------------------------------

func btnlBuildOrchidTerrarium(bs *btnlBuilderSet, w, d, h float64, rng *btnlRNG) {
	halfW := w * 0.46
	halfD := d * 0.44
	tableY := h * 0.40
	trayH := 0.14
	glassBot := tableY + trayH
	eaveY := h * 0.76
	ridgeY := h * 0.94

	// 1. Wrought iron stand: 4 tapered legs, lower stretcher shelf, and scroll corner brackets.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx, lz := sx*(halfW-0.06), sz*(halfD-0.06)
			bs.limestone.AddCylinder(lx, 0, lz, 0.052, 0.042, 0.04, 8, true, true)
			bs.iron.AddCylinder(lx, 0.04, lz, 0.032, 0.026, tableY-0.04, 8, true, true)
			// Scroll bracket under table apron.
			bs.copper.AddTorus([3]float64{lx - sx*0.09, tableY - 0.10, lz}, 0.075, 0.014, 10, 5, 0, 0, 0)
		}
	}
	// Lower shelf frame & slats.
	shelfY := tableY * 0.34
	bs.iron.AddBox(-halfW+0.04, shelfY-0.02, -halfD+0.04, halfW-0.04, shelfY+0.02, halfD-0.04)
	bs.iron.AddBox(-halfW, tableY-0.05, -halfD, halfW, tableY+0.02, halfD)

	// 2. Glazed terracotta planting tray filled with dark potting soil & mossy stones.
	bs.terracotta.AddBox(-halfW+0.02, tableY+0.02, -halfD+0.02, halfW-0.02, glassBot, halfD-0.02)
	bs.soil.AddBox(-halfW+0.06, tableY+0.06, -halfD+0.06, halfW-0.06, glassBot+0.02, halfD-0.06)
	bs.limestone.AddSphere([3]float64{-halfW * 0.42, glassBot + 0.05, -halfD * 0.20}, 0.14, 0.09, 0.12, 6, 8)
	bs.limestone.AddSphere([3]float64{halfW * 0.38, glassBot + 0.04, halfD * 0.18}, 0.11, 0.07, 0.10, 6, 8)

	// 3. Exotic orchid specimens & miniature ferns inside the glass case.
	yawSeed := rng.RangeF(0, math.Pi*2)
	btnlAddFernTuft(bs, [3]float64{-halfW * 0.35, glassBot + 0.02, halfD * 0.16}, 7, 0.24, 0.20, yawSeed)
	btnlAddFernTuft(bs, [3]float64{halfW * 0.32, glassBot + 0.02, -halfD * 0.15}, 7, 0.22, 0.18, yawSeed+1.4)
	btnlAddFernTuft(bs, [3]float64{0, glassBot + 0.02, 0}, 6, 0.20, 0.16, yawSeed+2.8)
	btnlAddOrchidSpike(bs, [3]float64{-halfW * 0.16, glassBot + 0.02, 0.04}, yawSeed+0.5, (eaveY-glassBot)*0.96, 1.15)
	btnlAddOrchidSpike(bs, [3]float64{halfW * 0.18, glassBot + 0.02, -0.05}, yawSeed+2.4, (eaveY-glassBot)*0.88, 1.05)
	btnlAddOrchidSpike(bs, [3]float64{0.02, glassBot + 0.02, halfD * 0.10}, yawSeed+4.2, (eaveY-glassBot)*0.82, 0.95)

	// 4. Victorian Wardian glass walls, wrought iron mullions, and hipped glass roof.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.iron.AddCylinder(sx*halfW, glassBot, sz*halfD, 0.022, 0.022, eaveY-glassBot, 6, true, true)
		}
	}
	// Front & back glass panels + center mullions.
	for _, sz := range []float64{-1, 1} {
		bs.glass.AddBox(-halfW+0.02, glassBot, sz*halfD-0.01, halfW-0.02, eaveY, sz*halfD+0.01)
		bs.iron.AddBox(-0.016, glassBot, sz*halfD-0.02, 0.016, eaveY, sz*halfD+0.02)
		bs.iron.AddBox(-halfW, eaveY-0.02, sz*halfD-0.025, halfW, eaveY+0.02, sz*halfD+0.025)
	}
	// Left & right glass panels.
	for _, sx := range []float64{-1, 1} {
		bs.glass.AddBox(sx*halfW-0.01, glassBot, -halfD+0.02, sx*halfW+0.01, eaveY, halfD-0.02)
		bs.iron.AddBox(sx*halfW-0.025, eaveY-0.02, -halfD, sx*halfW+0.025, eaveY+0.02, halfD)
	}

	// Hipped glass roof slopes & iron hip rafters.
	ridgeHW := max(0.08, halfW-halfD*0.65)
	rL := [3]float64{-ridgeHW, ridgeY, 0}
	rR := [3]float64{ridgeHW, ridgeY, 0}
	cFL := [3]float64{-halfW, eaveY, halfD}
	cFR := [3]float64{halfW, eaveY, halfD}
	cBL := [3]float64{-halfW, eaveY, -halfD}
	cBR := [3]float64{halfW, eaveY, -halfD}

	bs.glass.AddQuad(cFL, cFR, rR, rL, 1.0)
	bs.glass.AddQuad(cBR, cBL, rL, rR, 1.0)
	bs.glass.AddTri(cBL, cFL, rL, 1.0)
	bs.glass.AddTri(cFR, cBR, rR, 1.0)

	bs.iron.AddCylinderBetween(cFL, rL, 0.020, 0.020, 6, false, false)
	bs.iron.AddCylinderBetween(cBL, rL, 0.020, 0.020, 6, false, false)
	bs.iron.AddCylinderBetween(cFR, rR, 0.020, 0.020, 6, false, false)
	bs.iron.AddCylinderBetween(cBR, rR, 0.020, 0.020, 6, false, false)
	bs.copper.AddCylinderBetween(rL, rR, 0.028, 0.028, 8, true, true)

	// Verdigris copper crest finials on the ridge ends.
	for _, rx := range []float64{-ridgeHW, ridgeHW} {
		bs.copper.AddCylinder(rx, ridgeY, 0, 0.026, 0.008, 0.14, 6, true, true)
		bs.copper.AddSphere([3]float64{rx, ridgeY + 0.06, 0}, 0.036, 0.036, 0.036, 5, 6)
	}

	// 5. Warm emissive brass/copper conservatory grow-lantern suspended under the roof ridge.
	btnlAddGardenLantern(bs, [3]float64{0, ridgeY - 0.14, 0}, 0.52)
}

// -----------------------------------------------------------------------------
// Preset 6: wrought-bench (Ornate Victorian wrought iron garden bench & lamp)
// -----------------------------------------------------------------------------

func btnlBuildWroughtBench(bs *btnlBuilderSet, w, d, h float64, rng *btnlRNG) {
	halfW := w * 0.44
	seatY := 0.46
	backTopY := 0.96
	seatD := min(0.56, d*0.64)

	// 1. Carved limestone paver base pad.
	bs.limestone.AddBox(-halfW-0.28, 0, -d*0.50, halfW+0.28, 0.06, d*0.50)

	// 2. Curved wrought iron side frames, splayed cabriole legs, and scrolled armrests.
	for _, sx := range []float64{-1, 1} {
		fx := sx * (halfW - 0.10)
		// Front & rear legs.
		bs.iron.AddCylinderBetween([3]float64{fx, 0.06, seatD * 0.52}, [3]float64{fx, seatY, seatD * 0.42}, 0.024, 0.024, 6, true, true)
		bs.iron.AddCylinderBetween([3]float64{fx, 0.06, -seatD * 0.52}, [3]float64{fx, seatY, -seatD * 0.36}, 0.024, 0.024, 6, true, true)
		// Seat side rail & backrest upright (gently reclined).
		bs.iron.AddCylinderBetween([3]float64{fx, seatY, seatD * 0.44}, [3]float64{fx, seatY, -seatD * 0.38}, 0.022, 0.022, 6, true, true)
		bs.iron.AddCylinderBetween([3]float64{fx, seatY, -seatD * 0.36}, [3]float64{fx, backTopY, -seatD * 0.54}, 0.022, 0.022, 6, true, true)
		// Scrolled armrest and side medallion ring.
		armY := seatY + 0.22
		bs.iron.AddCylinderBetween([3]float64{fx, armY, seatD * 0.42}, [3]float64{fx, armY, -seatD * 0.40}, 0.020, 0.020, 6, true, true)
		bs.iron.AddCylinderBetween([3]float64{fx, seatY, seatD * 0.40}, [3]float64{fx, armY, seatD * 0.40}, 0.018, 0.018, 6, true, true)
		bs.copper.AddTorus([3]float64{fx, seatY + 0.11, 0.04}, 0.085, 0.014, 10, 5, 0, math.Pi/2, 0)
	}
	// Under-seat iron cross-stretcher.
	bs.iron.AddCylinderBetween([3]float64{-halfW + 0.10, 0.24, 0}, [3]float64{halfW - 0.10, 0.24, 0}, 0.018, 0.018, 6, true, true)

	// 3. Contoured slatted seat and arched backrest with verdigris copper crest medallion.
	seatSlats := 5
	for i := range seatSlats {
		t := float64(i) / float64(seatSlats-1)
		sz := seatD*0.40 - t*seatD*0.74
		sy := seatY + 0.015*math.Sin(t*math.Pi)
		bs.iron.AddBox(-halfW+0.06, sy-0.014, sz-0.028, halfW-0.06, sy+0.014, sz+0.028)
	}
	backSlats := 4
	for i := range backSlats {
		t := float64(i) / float64(backSlats-1)
		by := seatY + 0.12 + t*(backTopY-seatY-0.16)
		bz := -seatD*0.38 - t*0.16
		bs.iron.AddBox(-halfW+0.06, by-0.016, bz-0.018, halfW-0.06, by+0.016, bz+0.018)
	}
	// Ornate scrollwork rings & verdigris copper crest medallion across backrest.
	for _, rx := range []float64{-halfW * 0.52, 0, halfW * 0.52} {
		bs.copper.AddTorus([3]float64{rx, seatY + 0.30, -seatD * 0.45}, 0.11, 0.016, 12, 5, math.Pi/2, 0, 0)
	}
	bs.copper.AddSphere([3]float64{0, backTopY + 0.04, -seatD * 0.54}, 0.06, 0.06, 0.03, 6, 8)

	// 4. Flanking glazed terracotta fern & orchid pots beside the bench.
	yawSeed := rng.RangeF(0, math.Pi*2)
	btnlAddPottedPlant(bs, [3]float64{-halfW - 0.12, 0.06, 0.04}, 0.16, 0.24, true, yawSeed)

	// 5. Victorian wrought iron garden lamp post on the right end with warm emissive lantern.
	postX, postZ := halfW+0.12, -seatD*0.30
	postH := max(1.68, h-0.36)
	bs.iron.AddCylinder(postX, 0.06, postZ, 0.065, 0.042, 0.28, 8, true, true)
	bs.iron.AddCylinder(postX, 0.34, postZ, 0.034, 0.024, postH-0.34, 8, true, true)
	bs.copper.AddTorus([3]float64{postX, postH - 0.06, postZ}, 0.052, 0.018, 10, 5, 0, 0, 0)
	btnlAddGardenLantern(bs, [3]float64{postX, postH + 0.14, postZ}, 0.92)
}

// -----------------------------------------------------------------------------
// Preset 7: watering-cart (Victorian gardener's rolling plant & watering cart)
// -----------------------------------------------------------------------------

func btnlBuildWateringCart(bs *btnlBuilderSet, w, d, h float64, rng *btnlRNG) {
	wheelR := 0.32
	bedY := 0.44
	bedL := w * 0.62
	bedW := d * 0.72
	halfL := bedL * 0.5
	halfW := bedW * 0.5

	// 1. Twin large spoked wrought iron wheels on central axle.
	axleX := -halfL * 0.25
	bs.iron.AddCylinderBetween([3]float64{axleX, wheelR, -halfW - 0.10}, [3]float64{axleX, wheelR, halfW + 0.10}, 0.024, 0.024, 8, true, true)
	for _, sz := range []float64{-1, 1} {
		wz := sz * (halfW + 0.08)
		bs.iron.AddTorus([3]float64{axleX, wheelR, wz}, wheelR, 0.022, 20, 6, math.Pi/2, 0, 0)
		bs.copper.AddCylinderBetween([3]float64{axleX, wheelR, wz - 0.03}, [3]float64{axleX, wheelR, wz + 0.03}, 0.052, 0.052, 10, true, true)
		for s := range 8 {
			ang := 2.0 * math.Pi * float64(s) / 8.0
			rimP := [3]float64{axleX + (wheelR-0.02)*math.Cos(ang), wheelR + (wheelR-0.02)*math.Sin(ang), wz}
			bs.iron.AddCylinderBetween([3]float64{axleX, wheelR, wz}, rimP, 0.012, 0.012, 5, false, false)
		}
	}

	// Front support legs resting flush on y = 0.
	legX := halfL * 0.68
	for _, sz := range []float64{-1, 1} {
		lz := sz * (halfW - 0.06)
		bs.iron.AddCylinderBetween([3]float64{legX, 0, lz}, [3]float64{legX, bedY, lz}, 0.020, 0.020, 6, true, true)
		bs.limestone.AddCylinder(legX, 0, lz, 0.035, 0.035, 0.025, 8, true, true)
	}

	// 2. Wrought iron flatbed tray with slatted base, side rails, and curved push handles.
	bs.iron.AddBox(-halfL, bedY-0.03, -halfW, halfL, bedY+0.02, halfW)
	// Raised perimeter tray rails.
	railH := 0.14
	for _, sz := range []float64{-1, 1} {
		bs.iron.AddBox(-halfL, bedY+0.02, sz*halfW-0.016, halfL, bedY+railH, sz*halfW+0.016)
	}
	bs.iron.AddBox(-halfL-0.016, bedY+0.02, -halfW, -halfL+0.016, bedY+railH, halfW)
	bs.iron.AddBox(halfL-0.016, bedY+0.02, -halfW, halfL+0.016, bedY+railH, halfW)

	// Curved push handles extending past +X with verdigris copper grips.
	handleEndX := halfL + w*0.26
	handleY := bedY + 0.34
	for _, sz := range []float64{-1, 1} {
		hz := sz * (halfW - 0.05)
		bs.iron.AddCylinderBetween([3]float64{halfL, bedY + 0.08, hz}, [3]float64{handleEndX, handleY, hz}, 0.018, 0.018, 6, true, true)
		bs.copper.AddCylinderBetween([3]float64{handleEndX - 0.14, handleY - 0.09, hz}, [3]float64{handleEndX + 0.02, handleY + 0.01, hz}, 0.026, 0.026, 8, true, true)
	}
	bs.iron.AddCylinderBetween([3]float64{handleEndX - 0.06, handleY - 0.04, -halfW + 0.05}, [3]float64{handleEndX - 0.06, handleY - 0.04, halfW - 0.05}, 0.016, 0.016, 6, true, true)

	// 3. Ornate verdigris copper watering can resting on the front-left of the flatbed.
	canX, canZ := -halfL*0.36, -halfW*0.18
	canR, canH := 0.13, 0.28
	bs.copper.AddCylinder(canX, bedY+0.02, canZ, canR, canR*0.92, canH, 14, true, true)
	// Long angled pouring spout & flared rose sprinkler head.
	spoutStart := [3]float64{canX - canR*0.8, bedY + 0.08, canZ}
	spoutEnd := [3]float64{canX - canR*2.55, bedY + 0.34, canZ}
	bs.copper.AddCylinderBetween(spoutStart, spoutEnd, 0.026, 0.016, 8, true, true)
	bs.copper.AddCylinderBetween(spoutEnd, [3]float64{spoutEnd[0] - 0.06, spoutEnd[1] + 0.04, canZ}, 0.018, 0.058, 10, true, true)
	// Top arched carry handle & rear loop handle.
	bs.copper.AddTorus([3]float64{canX, bedY + 0.02 + canH, canZ}, canR*0.78, 0.014, 12, 5, math.Pi/2, 0, 0)
	bs.copper.AddTorus([3]float64{canX + canR, bedY + 0.02 + canH*0.52, canZ}, 0.08, 0.014, 10, 5, math.Pi/2, 0, 0)

	// 4. Three glazed terracotta plant pots with dark soil, fern sprouts & orchid blooms.
	yawSeed := rng.RangeF(0, math.Pi*2)
	btnlAddPottedPlant(bs, [3]float64{halfL * 0.28, bedY + 0.02, -halfW * 0.32}, 0.13, 0.20, true, yawSeed)
	btnlAddPottedPlant(bs, [3]float64{halfL * 0.34, bedY + 0.02, halfW * 0.30}, 0.11, 0.17, false, yawSeed+1.8)
	btnlAddPottedPlant(bs, [3]float64{-halfL * 0.22, bedY + 0.02, halfW * 0.42}, 0.12, 0.18, true, yawSeed+3.6)

	// 5. Gardener's warm emissive work lantern hung from a curved iron hook on the handle post.
	hookTopY := min(h-0.06, handleY+0.42)
	bs.iron.AddCylinderBetween([3]float64{halfL, bedY + 0.08, halfW - 0.05}, [3]float64{halfL, hookTopY, halfW - 0.05}, 0.015, 0.013, 6, true, true)
	bs.iron.AddCylinderBetween([3]float64{halfL, hookTopY, halfW - 0.05}, [3]float64{halfL + 0.14, hookTopY - 0.04, halfW - 0.05}, 0.013, 0.012, 5, true, true)
	btnlAddGardenLantern(bs, [3]float64{halfL + 0.14, hookTopY - 0.18, halfW - 0.05}, 0.65)
}

// -----------------------------------------------------------------------------
// Preset 8: botanical-pavilion (Assembled Victorian conservatory garden scene)
// -----------------------------------------------------------------------------

func btnlBuildBotanicalPavilion(bs *btnlBuilderSet, w, d, h float64, rng *btnlRNG) {
	terraceH := 0.24
	halfW := w * 0.48
	halfD := d * 0.48

	// 1. Broad carved limestone courtyard terrace, low perimeter curbing, and stepped front stairs.
	bs.limestone.AddBox(-halfW, 0, -halfD, halfW, terraceH, halfD)
	// Front entry stairs along +Z.
	bs.limestone.AddBox(-2.40, 0, halfD, 2.40, terraceH*0.52, halfD+0.55)
	// Perimeter stone curbing with entry gap.
	curbH := 0.26
	bs.limestone.AddBox(-halfW, terraceH, -halfD, halfW, terraceH+curbH, -halfD+0.28)
	bs.limestone.AddBox(-halfW, terraceH, -halfD, -halfW+0.28, terraceH+curbH, halfD)
	bs.limestone.AddBox(halfW-0.28, terraceH, -halfD, halfW, terraceH+curbH, halfD)
	bs.limestone.AddBox(-halfW, terraceH, halfD-0.28, -2.40, terraceH+curbH, halfD)
	bs.limestone.AddBox(2.40, terraceH, halfD-0.28, halfW, terraceH+curbH, halfD)

	// Inlaid copper walkway border strips leading from stairs -> koi fountain -> glass gazebo.
	bs.copper.AddBox(-1.10, terraceH, -1.50, -1.00, terraceH+0.015, halfD-0.20)
	bs.copper.AddBox(1.00, terraceH, -1.50, 1.10, terraceH+0.015, halfD-0.20)

	// 2. Centerpiece Victorian glass gazebo at the rear-center of the terrace.
	var gazebo btnlBuilderSet
	btnlBuildGlassGazebo(&gazebo, 5.80, 5.80, 6.40, rng)
	btnlAppendSet(bs, &gazebo, [3]float64{0, terraceH, -3.60}, 0, 0, 0, 1.0)

	// 3. Multi-tiered koi fountain centered in the foreground courtyard plaza.
	var fountain btnlBuilderSet
	btnlBuildKoiFountain(&fountain, 4.40, 4.40, 2.35, rng)
	btnlAppendSet(bs, &fountain, [3]float64{0, terraceH, 3.10}, 0, 0, 0, 0.96)

	// 4. Twin arched iron trellises framing the east and west garden walkways.
	var trellisL btnlBuilderSet
	btnlBuildIronTrellis(&trellisL, 2.80, 1.10, 3.30, rng)
	btnlAppendSet(bs, &trellisL, [3]float64{-4.90, terraceH, 0.20}, 0, math.Pi*0.5, 0, 0.94)

	var trellisR btnlBuilderSet
	btnlBuildIronTrellis(&trellisR, 2.80, 1.10, 3.30, rng)
	btnlAppendSet(bs, &trellisR, [3]float64{4.90, terraceH, 0.20}, 0, -math.Pi*0.5, 0, 0.94)

	// 5. Four palm planter urns flanking the entry stairs and gazebo corners.
	for _, pos := range [][2]float64{{-2.95, 6.40}, {2.95, 6.40}, {-4.20, -4.40}, {4.20, -4.40}} {
		var palm btnlBuilderSet
		btnlBuildPalmPlanter(&palm, 1.85, 1.85, 2.85, rng)
		btnlAppendSet(bs, &palm, [3]float64{pos[0], terraceH, pos[1]}, 0, rng.RangeF(0, math.Pi*2), 0, 0.92)
	}

	// 6. Two wrought iron garden benches facing the koi fountain.
	var benchL btnlBuilderSet
	btnlBuildWroughtBench(&benchL, 2.20, 0.95, 2.10, rng)
	btnlAppendSet(bs, &benchL, [3]float64{-4.60, terraceH, 3.40}, 0, math.Pi*0.5, 0, 0.96)

	var benchR btnlBuilderSet
	btnlBuildWroughtBench(&benchR, 2.20, 0.95, 2.10, rng)
	btnlAppendSet(bs, &benchR, [3]float64{4.60, terraceH, 3.40}, 0, -math.Pi*0.5, 0, 0.96)

	// 7. Wardian orchid terrarium display case on the west conservatory deck.
	var terrarium btnlBuilderSet
	btnlBuildOrchidTerrarium(&terrarium, 1.55, 1.05, 1.95, rng)
	btnlAppendSet(bs, &terrarium, [3]float64{-4.75, terraceH, -2.35}, 0, 0.42, 0, 0.98)

	// 8. Gardener's rolling watering cart parked near the east trellis path.
	var cart btnlBuilderSet
	btnlBuildWateringCart(&cart, 1.65, 0.95, 1.35, rng)
	btnlAppendSet(bs, &cart, [3]float64{4.45, terraceH, -2.10}, 0, -0.58, 0, 0.98)

	_ = h
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with conservatory garden lighting
// -----------------------------------------------------------------------------

// BuildBotanicalSceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated botanical prop GLB asset under style-matched conservatory lighting.
func BuildBotanicalSceneDoc(glbRelPath string, report BotanicalReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.8, radius*2.40)

	az := 0.56
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.20, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := btnlLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := btnlResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = btnlResolveStyle(DefaultBotanicalStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(220.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.05)
	fogMaxOp := float32(0.38)

	modelID := "botanical_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    btnlRoundF32(camX),
			Y:    btnlRoundF32(camY),
			PosZ: btnlRoundF32(camZ),
			RotX: btnlRoundF32(camPitch),
			RotY: btnlRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "conservatory_sun_key",
			Name: "Conservatory Key Light",
			X:    btnlRoundF32(cx - dist*0.64),
			Y:    btnlRoundF32(cy + dist*1.12),
			PosZ: btnlRoundF32(cz + dist*0.60),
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
			ID:   "garden_sky_fill",
			Name: "Garden Fill Light",
			X:    btnlRoundF32(cx + spanX*0.74),
			Y:    btnlRoundF32(max(2.0, spanY*0.84)),
			PosZ: btnlRoundF32(cz - spanZ*0.56),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     btnlRoundF32(max(16.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Botanical " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Botanical - " + report.Type,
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

// BuildBotanicalSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated botanical asset.
func BuildBotanicalSceneYAML(glbRelPath string, report BotanicalReport) ([]byte, error) {
	doc := BuildBotanicalSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate botanical scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode botanical scene: %w", err)
	}
	return raw, nil
}

func btnlLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(btnlClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func btnlRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
