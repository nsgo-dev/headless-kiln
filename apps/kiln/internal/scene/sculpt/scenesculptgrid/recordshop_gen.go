package scenesculptgrid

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

// Supported procedural vinyl record shop and hi-fi listening lounge prop presets for BuildRecordshop.
const (
	RecordshopTypeVinylBin         = "vinyl-bin"
	RecordshopTypeListeningStation = "listening-station"
	RecordshopTypeDJCounter        = "dj-counter"
	RecordshopTypeSpeakerStack     = "speaker-stack"
	RecordshopTypeCassetteWall     = "cassette-wall"
	RecordshopTypeTurntableStand   = "turntable-stand"
	RecordshopTypePosterRack       = "poster-rack"
	RecordshopTypeRecordShop       = "record-shop"
)

// Supported material and lighting styles for BuildRecordshop.
const (
	RecordshopStyleIndieBirch   = "indie-birch"
	RecordshopStyleShibuyaVinyl = "shibuya-vinyl"
	RecordshopStylePunkBrick    = "punk-brick"
	RecordshopStyleHiFiWalnut   = "hifi-walnut"
)

// Defaults for procedural vinyl record shop asset generation.
const (
	DefaultRecordshopType  = RecordshopTypeVinylBin
	DefaultRecordshopStyle = RecordshopStyleIndieBirch
	DefaultRecordshopSeed  = int64(1)
)

// RecordshopTypes returns all 8 supported record shop prop presets in canonical order.
func RecordshopTypes() []string {
	return []string{
		RecordshopTypeVinylBin,
		RecordshopTypeListeningStation,
		RecordshopTypeDJCounter,
		RecordshopTypeSpeakerStack,
		RecordshopTypeCassetteWall,
		RecordshopTypeTurntableStand,
		RecordshopTypePosterRack,
		RecordshopTypeRecordShop,
	}
}

// RecordshopStyles returns all 4 supported record shop styles in canonical order.
func RecordshopStyles() []string {
	return []string{
		RecordshopStyleIndieBirch,
		RecordshopStyleShibuyaVinyl,
		RecordshopStylePunkBrick,
		RecordshopStyleHiFiWalnut,
	}
}

// RecordshopOptions configures procedural vinyl record shop and hi-fi listening
// lounge prop generation. Generated assets rest flush on y = 0 with deterministic
// geometry, clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type RecordshopOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// RecordshopReport summarizes a generated procedural record shop prop asset.
type RecordshopReport struct {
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

type rcrdDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func rcrdDefaultDims(preset string) (rcrdDefaults, bool) {
	switch preset {
	case RecordshopTypeVinylBin:
		return rcrdDefaults{Width: 1.32, Depth: 0.78, Height: 1.24}, true
	case RecordshopTypeListeningStation:
		return rcrdDefaults{Width: 0.96, Depth: 0.68, Height: 1.72}, true
	case RecordshopTypeDJCounter:
		return rcrdDefaults{Width: 2.30, Depth: 0.92, Height: 1.28}, true
	case RecordshopTypeSpeakerStack:
		return rcrdDefaults{Width: 0.72, Depth: 0.58, Height: 1.88}, true
	case RecordshopTypeCassetteWall:
		return rcrdDefaults{Width: 1.64, Depth: 0.44, Height: 2.18}, true
	case RecordshopTypeTurntableStand:
		return rcrdDefaults{Width: 1.48, Depth: 0.56, Height: 1.16}, true
	case RecordshopTypePosterRack:
		return rcrdDefaults{Width: 1.12, Depth: 0.72, Height: 1.82}, true
	case RecordshopTypeRecordShop:
		return rcrdDefaults{Width: 9.20, Depth: 7.20, Height: 3.55}, true
	default:
		return rcrdDefaults{}, false
	}
}

type rcrdStyleSpec struct {
	woodRGB       [3]float32
	woodRough     float32
	vinylRGB      [3]float32
	sleeveWarmRGB [3]float32
	sleeveCoolRGB [3]float32
	sleeveAccRGB  [3]float32
	alumRGB       [3]float32
	alumRough     float32
	grilleRGB     [3]float32
	rubberRGB     [3]float32
	acrylicRGB    [3]float32
	vuRGB         [3]float32
	vuGain        float32
	neonMagRGB    [3]float32
	neonCynRGB    [3]float32
	neonGain      float32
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

func rcrdResolveStyle(name string) (string, rcrdStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultRecordshopStyle
	}
	switch s {
	case RecordshopStyleIndieBirch:
		return s, rcrdStyleSpec{
			woodRGB:       [3]float32{0.68, 0.52, 0.34},
			woodRough:     0.54,
			vinylRGB:      [3]float32{0.05, 0.05, 0.06},
			sleeveWarmRGB: [3]float32{0.82, 0.24, 0.20},
			sleeveCoolRGB: [3]float32{0.16, 0.50, 0.58},
			sleeveAccRGB:  [3]float32{0.88, 0.68, 0.20},
			alumRGB:       [3]float32{0.78, 0.80, 0.83},
			alumRough:     0.23,
			grilleRGB:     [3]float32{0.18, 0.17, 0.16},
			rubberRGB:     [3]float32{0.09, 0.09, 0.10},
			acrylicRGB:    [3]float32{0.82, 0.88, 0.92},
			vuRGB:         [3]float32{1.00, 0.68, 0.18},
			vuGain:        3.8,
			neonMagRGB:    [3]float32{1.00, 0.18, 0.62},
			neonCynRGB:    [3]float32{0.14, 0.90, 1.00},
			neonGain:      4.6,
			skyZenith:     "#141622",
			skyHorizon:    "#322c3c",
			skyGround:     "#191512",
			fogColor:      "#231f2a",
			keyHex:        "#ffe4be",
			fillHex:       "#8ab4e0",
			ambientHex:    "#3a322e",
			keyIntensity:  2.05,
			fillIntensity: 0.86,
			ambientInt:    0.36,
			iblInt:        0.50,
			fogDensity:    0.0020,
		}, nil
	case RecordshopStyleShibuyaVinyl:
		return s, rcrdStyleSpec{
			woodRGB:       [3]float32{0.52, 0.34, 0.18},
			woodRough:     0.46,
			vinylRGB:      [3]float32{0.04, 0.04, 0.05},
			sleeveWarmRGB: [3]float32{0.90, 0.28, 0.36},
			sleeveCoolRGB: [3]float32{0.18, 0.42, 0.84},
			sleeveAccRGB:  [3]float32{0.94, 0.78, 0.30},
			alumRGB:       [3]float32{0.82, 0.79, 0.73},
			alumRough:     0.20,
			grilleRGB:     [3]float32{0.14, 0.14, 0.17},
			rubberRGB:     [3]float32{0.07, 0.07, 0.09},
			acrylicRGB:    [3]float32{0.76, 0.88, 0.96},
			vuRGB:         [3]float32{1.00, 0.74, 0.24},
			vuGain:        4.4,
			neonMagRGB:    [3]float32{1.00, 0.14, 0.74},
			neonCynRGB:    [3]float32{0.08, 0.96, 0.94},
			neonGain:      5.4,
			skyZenith:     "#0c1024",
			skyHorizon:    "#281c40",
			skyGround:     "#100d18",
			fogColor:      "#1a1430",
			keyHex:        "#ffd7b0",
			fillHex:       "#58c8f0",
			ambientHex:    "#2e243e",
			keyIntensity:  1.90,
			fillIntensity: 1.05,
			ambientInt:    0.32,
			iblInt:        0.46,
			fogDensity:    0.0026,
		}, nil
	case RecordshopStylePunkBrick:
		return s, rcrdStyleSpec{
			woodRGB:       [3]float32{0.26, 0.16, 0.13},
			woodRough:     0.64,
			vinylRGB:      [3]float32{0.05, 0.05, 0.05},
			sleeveWarmRGB: [3]float32{0.86, 0.12, 0.18},
			sleeveCoolRGB: [3]float32{0.20, 0.26, 0.68},
			sleeveAccRGB:  [3]float32{0.90, 0.84, 0.14},
			alumRGB:       [3]float32{0.48, 0.50, 0.54},
			alumRough:     0.32,
			grilleRGB:     [3]float32{0.12, 0.11, 0.11},
			rubberRGB:     [3]float32{0.08, 0.08, 0.08},
			acrylicRGB:    [3]float32{0.78, 0.80, 0.82},
			vuRGB:         [3]float32{1.00, 0.46, 0.12},
			vuGain:        4.2,
			neonMagRGB:    [3]float32{1.00, 0.10, 0.42},
			neonCynRGB:    [3]float32{0.24, 0.86, 0.92},
			neonGain:      5.0,
			skyZenith:     "#120b0d",
			skyHorizon:    "#321820",
			skyGround:     "#120c0b",
			fogColor:      "#221218",
			keyHex:        "#ffc89c",
			fillHex:       "#e05278",
			ambientHex:    "#321f22",
			keyIntensity:  1.88,
			fillIntensity: 0.96,
			ambientInt:    0.30,
			iblInt:        0.40,
			fogDensity:    0.0030,
		}, nil
	case RecordshopStyleHiFiWalnut:
		return s, rcrdStyleSpec{
			woodRGB:       [3]float32{0.24, 0.13, 0.07},
			woodRough:     0.42,
			vinylRGB:      [3]float32{0.04, 0.04, 0.05},
			sleeveWarmRGB: [3]float32{0.62, 0.18, 0.16},
			sleeveCoolRGB: [3]float32{0.18, 0.34, 0.40},
			sleeveAccRGB:  [3]float32{0.84, 0.74, 0.52},
			alumRGB:       [3]float32{0.84, 0.81, 0.74},
			alumRough:     0.18,
			grilleRGB:     [3]float32{0.22, 0.19, 0.16},
			rubberRGB:     [3]float32{0.07, 0.07, 0.07},
			acrylicRGB:    [3]float32{0.86, 0.89, 0.90},
			vuRGB:         [3]float32{1.00, 0.62, 0.16},
			vuGain:        4.0,
			neonMagRGB:    [3]float32{0.96, 0.36, 0.56},
			neonCynRGB:    [3]float32{0.22, 0.78, 0.96},
			neonGain:      3.8,
			skyZenith:     "#0e0c0b",
			skyHorizon:    "#2a2119",
			skyGround:     "#120d09",
			fogColor:      "#1e1813",
			keyHex:        "#ffdfb4",
			fillHex:       "#9c8872",
			ambientHex:    "#342a22",
			keyIntensity:  2.00,
			fillIntensity: 0.78,
			ambientInt:    0.34,
			iblInt:        0.48,
			fogDensity:    0.0022,
		}, nil
	default:
		return "", rcrdStyleSpec{}, fmt.Errorf("scene: unsupported recordshop style %q (want one of: %s)", name, strings.Join(RecordshopStyles(), ", "))
	}
}

type rcrdResolvedOpts struct {
	preset  string
	style   string
	palette rcrdStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims rcrdDefaults
	seed    int64
}

func rcrdIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func rcrdResolveOptions(opts RecordshopOptions) (rcrdResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultRecordshopType
	}
	defs, ok := rcrdDefaultDims(preset)
	if !ok {
		return rcrdResolvedOpts{}, fmt.Errorf("scene: unsupported recordshop type %q (want one of: %s)", opts.Type, strings.Join(RecordshopTypes(), ", "))
	}

	styleName, pal, err := rcrdResolveStyle(opts.Style)
	if err != nil {
		return rcrdResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !rcrdIsPosFinite(w) {
		return rcrdResolvedOpts{}, fmt.Errorf("scene: recordshop width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !rcrdIsPosFinite(d) {
		return rcrdResolvedOpts{}, fmt.Errorf("scene: recordshop depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !rcrdIsPosFinite(h) {
		return rcrdResolvedOpts{}, fmt.Errorf("scene: recordshop height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultRecordshopSeed
	}

	return rcrdResolvedOpts{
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

// rcrdRNG is a deterministic xorshift64* PRNG for record shop prop generation.
type rcrdRNG struct {
	state uint64
}

func rcrdNewRNG(seed int64) *rcrdRNG {
	s := uint64(seed) ^ 0x5243524456494e59
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &rcrdRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *rcrdRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *rcrdRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *rcrdRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

func (r *rcrdRNG) IntN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// rcrdMeshBuilder accumulates geometry for one PBR material slot.
type rcrdMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type rcrdBuilderSet struct {
	wood         rcrdMeshBuilder
	vinyl        rcrdMeshBuilder
	sleeveWarm   rcrdMeshBuilder
	sleeveCool   rcrdMeshBuilder
	sleeveAccent rcrdMeshBuilder
	aluminum     rcrdMeshBuilder
	grille       rcrdMeshBuilder
	rubber       rcrdMeshBuilder
	acrylic      rcrdMeshBuilder
	vuAmber      rcrdMeshBuilder
	neonMagenta  rcrdMeshBuilder
	neonCyan     rcrdMeshBuilder
}

func (bs *rcrdBuilderSet) AllBuilders() []*rcrdMeshBuilder {
	return []*rcrdMeshBuilder{
		&bs.wood,
		&bs.vinyl,
		&bs.sleeveWarm,
		&bs.sleeveCool,
		&bs.sleeveAccent,
		&bs.aluminum,
		&bs.grille,
		&bs.rubber,
		&bs.acrylic,
		&bs.vuAmber,
		&bs.neonMagenta,
		&bs.neonCyan,
	}
}

func (bs *rcrdBuilderSet) sleeveSlot(idx int) *rcrdMeshBuilder {
	switch ((idx % 3) + 3) % 3 {
	case 0:
		return &bs.sleeveWarm
	case 1:
		return &bs.sleeveCool
	default:
		return &bs.sleeveAccent
	}
}

func rcrdClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func rcrdVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func rcrdVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func rcrdVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func rcrdVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func rcrdVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func rcrdVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func rcrdVecNorm(a [3]float64) [3]float64 {
	l := rcrdVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func rcrdToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func rcrdRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func rcrdPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *rcrdMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := rcrdVecSub(c, a)
	ac := rcrdVecSub(d, a)
	cr := rcrdVecCross(ab, ac)
	if rcrdVecLen(cr) < 1e-12 {
		return
	}
	n := rcrdVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := rcrdToVec3(n)
	b.Pos = append(b.Pos, rcrdToVec3(a), rcrdToVec3(c), rcrdToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		rcrdPlanarUV(a, n, uvScale),
		rcrdPlanarUV(c, n, uvScale),
		rcrdPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *rcrdMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := rcrdVecSub(c, a)
	ad := rcrdVecSub(e, a)
	cr := rcrdVecCross(ab, ad)
	if rcrdVecLen(cr) < 1e-12 {
		cr = rcrdVecCross(rcrdVecSub(d, c), rcrdVecSub(e, c))
		if rcrdVecLen(cr) < 1e-12 {
			return
		}
	}
	n := rcrdVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := rcrdToVec3(n)
	b.Pos = append(b.Pos, rcrdToVec3(a), rcrdToVec3(c), rcrdToVec3(d), rcrdToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		rcrdPlanarUV(a, n, uvScale),
		rcrdPlanarUV(c, n, uvScale),
		rcrdPlanarUV(d, n, uvScale),
		rcrdPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *rcrdMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *rcrdMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return rcrdVecAdd(center, rcrdRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *rcrdMeshBuilder) AddBeamBetween(a, c [3]float64, w, h float64) {
	dir := rcrdVecSub(c, a)
	length := rcrdVecLen(dir)
	if length < 1e-6 {
		return
	}
	fwd := rcrdVecScale(dir, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(rcrdVecDot(fwd, up)) > 0.96 {
		up = [3]float64{1, 0, 0}
	}
	right := rcrdVecNorm(rcrdVecCross(fwd, up))
	orthoUp := rcrdVecNorm(rcrdVecCross(right, fwd))
	rw := rcrdVecScale(right, w*0.5)
	uh := rcrdVecScale(orthoUp, h*0.5)

	a0 := rcrdVecSub(rcrdVecSub(a, rw), uh)
	a1 := rcrdVecSub(rcrdVecAdd(a, rw), uh)
	a2 := rcrdVecAdd(rcrdVecAdd(a, rw), uh)
	a3 := rcrdVecAdd(rcrdVecSub(a, rw), uh)

	c0 := rcrdVecSub(rcrdVecSub(c, rw), uh)
	c1 := rcrdVecSub(rcrdVecAdd(c, rw), uh)
	c2 := rcrdVecAdd(rcrdVecAdd(c, rw), uh)
	c3 := rcrdVecAdd(rcrdVecSub(c, rw), uh)

	b.AddQuad(a0, a1, c1, c0, 1.0)
	b.AddQuad(a1, a2, c2, c1, 1.0)
	b.AddQuad(a2, a3, c3, c2, 1.0)
	b.AddQuad(a3, a0, c0, c3, 1.0)
	b.AddQuad(a3, a2, a1, a0, 1.0)
	b.AddQuad(c0, c1, c2, c3, 1.0)
}

func (b *rcrdMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	if segs < 5 {
		segs = 5
	}
	axis := rcrdVecSub(c, a)
	length := rcrdVecLen(axis)
	if length < 1e-6 || (rBot <= 0 && rTop <= 0) {
		return
	}
	fwd := rcrdVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(rcrdVecDot(fwd, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := rcrdVecNorm(rcrdVecCross(fwd, ref))
	vAxis := rcrdVecNorm(rcrdVecCross(fwd, uAxis))

	ringPt := func(center [3]float64, r, ang float64) ([3]float64, [3]float64) {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := rcrdVecAdd(rcrdVecScale(uAxis, ca), rcrdVecScale(vAxis, sa))
		pt := rcrdVecAdd(center, rcrdVecScale(radial, r))
		return pt, radial
	}

	slope := (rBot - rTop) / length
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		p00, rad0 := ringPt(a, rBot, a0)
		p10, rad1 := ringPt(a, rBot, a1)
		p01, _ := ringPt(c, rTop, a0)
		p11, _ := ringPt(c, rTop, a1)

		if rBot > 1e-6 && rTop > 1e-6 {
			n0 := rcrdVecNorm(rcrdVecAdd(rad0, rcrdVecScale(fwd, slope)))
			n1 := rcrdVecNorm(rcrdVecAdd(rad1, rcrdVecScale(fwd, slope)))
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, rcrdToVec3(p00), rcrdToVec3(p10), rcrdToVec3(p11), rcrdToVec3(p01))
			b.Nrm = append(b.Nrm, rcrdToVec3(n0), rcrdToVec3(n1), rcrdToVec3(n1), rcrdToVec3(n0))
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

func (b *rcrdMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := rcrdVecAdd(center, rcrdRotEuler(lp, rx, ry, rz))
		n := rcrdVecNorm(rcrdRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, rcrdToVec3(p00), rcrdToVec3(p01), rcrdToVec3(p11), rcrdToVec3(p10))
			b.Nrm = append(b.Nrm, rcrdToVec3(n00), rcrdToVec3(n01), rcrdToVec3(n11), rcrdToVec3(n10))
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

// addCoiledCable builds a helical studio headphone cable descending between a and c.
func (b *rcrdMeshBuilder) addCoiledCable(a, c [3]float64, coilR, wireR float64, turns, segsPerTurn int) {
	if turns < 2 || segsPerTurn < 4 {
		return
	}
	dir := rcrdVecSub(c, a)
	length := rcrdVecLen(dir)
	if length < 1e-5 {
		return
	}
	fwd := rcrdVecScale(dir, 1.0/length)
	ref := [3]float64{0, 0, 1}
	if math.Abs(rcrdVecDot(fwd, ref)) > 0.94 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := rcrdVecNorm(rcrdVecCross(fwd, ref))
	vAxis := rcrdVecNorm(rcrdVecCross(fwd, uAxis))

	total := turns * segsPerTurn
	ptAt := func(i int) [3]float64 {
		t := float64(i) / float64(total)
		ang := t * float64(turns) * 2.0 * math.Pi
		// Taper coil radius smoothly at endpoints.
		env := math.Sin(math.Pi * rcrdClamp(t*4.0, 0, 1) * 0.5)
		if t > 0.75 {
			env = math.Sin(math.Pi * rcrdClamp((1.0-t)*4.0, 0, 1) * 0.5)
		}
		sag := math.Sin(math.Pi*t) * coilR * 1.4
		base := rcrdVecAdd(a, rcrdVecScale(dir, t))
		off := rcrdVecAdd(
			rcrdVecScale(uAxis, math.Cos(ang)*coilR*env),
			rcrdVecScale(vAxis, math.Sin(ang)*coilR*env+sag),
		)
		return rcrdVecAdd(base, off)
	}

	prev := ptAt(0)
	for i := 1; i <= total; i++ {
		cur := ptAt(i)
		b.AddCylinderBetween(prev, cur, wireR, wireR, 6, false, false)
		prev = cur
	}
}

func (b *rcrdMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := rcrdVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = rcrdToVec3(n)
		}
	}
}

func (b *rcrdMeshBuilder) InternalAppendFrom(src *rcrdMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := rcrdVecAdd(offset, rcrdRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := rcrdVecNorm(rcrdRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, rcrdToVec3(pr))
		b.Nrm = append(b.Nrm, rcrdToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func rcrdAppendSet(dst, src *rcrdBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func rcrdSetBoundsY(bs *rcrdBuilderSet) (float64, float64) {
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
// Shared sub-component builders (turntable, vinyl sleeves, headphones, VU meter)
// -----------------------------------------------------------------------------

// rcrdAddTurntable places a direct-drive hi-fi turntable centered at (cx, baseY, cz),
// resting on rubber isolation feet, with brushed aluminum platter, vinyl record,
// S-shaped tonearm, pitch fader, strobe light, and optional propped acrylic dust cover.
func rcrdAddTurntable(bs *rcrdBuilderSet, cx, baseY, cz, deckW, deckD float64, withCover bool, rng *rcrdRNG) {
	footH := 0.014
	plinthH := 0.058
	topY := baseY + footH + plinthH

	// 4 rubber isolation feet.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := cx + sx*(deckW*0.42)
			fz := cz + sz*(deckD*0.40)
			bs.rubber.AddCylinderBetween(
				[3]float64{fx, baseY, fz},
				[3]float64{fx, baseY + footH, fz},
				0.022, 0.018, 10, true, true,
			)
		}
	}

	// Main plinth chassis + brushed aluminum top deck plate.
	bs.rubber.AddBox(cx-deckW*0.5, baseY+footH, cz-deckD*0.5, cx+deckW*0.5, topY-0.012, cz+deckD*0.5)
	bs.aluminum.AddBox(cx-deckW*0.485, topY-0.012, cz-deckD*0.485, cx+deckW*0.485, topY, cz+deckD*0.485)

	// Brushed aluminum turntable platter + stroboscope bevel rim.
	platterX := cx - deckW*0.09
	platterZ := cz + deckD*0.02
	platterR := min(deckW*0.33, deckD*0.41)
	bs.aluminum.AddCylinderBetween(
		[3]float64{platterX, topY, platterZ},
		[3]float64{platterX, topY + 0.018, platterZ},
		platterR*1.03, platterR*0.99, 28, true, true,
	)

	// Matte rubber slipmat + glossy 12" black pressed vinyl disc + colored center label.
	bs.grille.AddCylinderBetween(
		[3]float64{platterX, topY + 0.018, platterZ},
		[3]float64{platterX, topY + 0.021, platterZ},
		platterR*0.96, platterR*0.96, 24, true, true,
	)
	bs.vinyl.AddCylinderBetween(
		[3]float64{platterX, topY + 0.021, platterZ},
		[3]float64{platterX, topY + 0.025, platterZ},
		platterR*0.95, platterR*0.95, 28, true, true,
	)
	bs.sleeveSlot(rng.IntN(3)).AddCylinderBetween(
		[3]float64{platterX, topY + 0.025, platterZ},
		[3]float64{platterX, topY + 0.027, platterZ},
		platterR*0.32, platterR*0.32, 18, true, true,
	)
	// Center chrome spindle.
	bs.aluminum.AddCylinderBetween(
		[3]float64{platterX, topY + 0.025, platterZ},
		[3]float64{platterX, topY + 0.044, platterZ},
		0.004, 0.003, 8, true, true,
	)

	// Gimbal tonearm base, counterweight, S-arm wand, and cartridge headshell.
	armBaseX := cx + deckW*0.32
	armBaseZ := cz - deckD*0.24
	bs.aluminum.AddCylinderBetween(
		[3]float64{armBaseX, topY, armBaseZ},
		[3]float64{armBaseX, topY + 0.028, armBaseZ},
		0.036, 0.032, 14, true, true,
	)
	bs.rubber.AddCylinderBetween(
		[3]float64{armBaseX, topY + 0.028, armBaseZ},
		[3]float64{armBaseX, topY + 0.046, armBaseZ},
		0.018, 0.018, 12, true, true,
	)
	// Counterweight behind gimbal.
	cwStart := [3]float64{armBaseX + 0.012, topY + 0.042, armBaseZ - 0.050}
	cwEnd := [3]float64{armBaseX + 0.004, topY + 0.042, armBaseZ - 0.018}
	bs.aluminum.AddCylinderBetween(cwStart, cwEnd, 0.015, 0.015, 12, true, true)

	// Curved S-shaped tonearm from gimbal out over vinyl groove.
	armP0 := [3]float64{armBaseX, topY + 0.042, armBaseZ}
	armP1 := [3]float64{armBaseX - 0.016, topY + 0.041, armBaseZ + deckD*0.24}
	armP2 := [3]float64{platterX + platterR*0.72, topY + 0.038, platterZ + platterR*0.42}
	bs.aluminum.AddCylinderBetween(armP0, armP1, 0.005, 0.0045, 8, true, true)
	bs.aluminum.AddCylinderBetween(armP1, armP2, 0.0045, 0.004, 8, true, true)
	bs.rubber.AddOrientedBox(
		[3]float64{armP2[0] - 0.012, armP2[1] - 0.005, armP2[2] + 0.012},
		[3]float64{0.020, 0.014, 0.034}, 0, -0.58, 0,
	)

	// Pitch fader slider & start/stop button + glowing amber strobe indicator.
	faderX := cx + deckW*0.40
	bs.rubber.AddBox(faderX-0.012, topY, cz-0.02, faderX+0.012, topY+0.005, cz+deckD*0.36)
	bs.aluminum.AddBox(faderX-0.014, topY+0.005, cz+0.06, faderX+0.014, topY+0.018, cz+0.088)
	// Start/stop tactile switch (front-left) + amber strobe lamp.
	bs.aluminum.AddBox(cx-deckW*0.44, topY, cz+deckD*0.26, cx-deckW*0.35, topY+0.010, cz+deckD*0.40)
	bs.vuAmber.AddCylinderBetween(
		[3]float64{cx - deckW*0.36, topY, cz + deckD*0.18},
		[3]float64{cx - deckW*0.36, topY + 0.022, cz + deckD*0.18},
		0.009, 0.007, 10, true, true,
	)

	// Optional hinged translucent acrylic dust cover propped open at 36 degrees.
	if withCover {
		hingeY := topY + 0.004
		hingeZ := cz - deckD*0.48
		for _, hx := range []float64{cx - deckW*0.32, cx + deckW*0.32} {
			bs.aluminum.AddBox(hx-0.018, hingeY-0.014, hingeZ-0.012, hx+0.018, hingeY+0.014, hingeZ+0.012)
		}
		tilt := -0.62 // propped upward toward the rear
		coverH := 0.068
		thick := 0.005
		addCoverPart := func(lx, ly, lz, sx, sy, sz float64) {
			rel := rcrdRotEuler([3]float64{lx, ly, lz}, tilt, 0, 0)
			bs.acrylic.AddOrientedBox(
				[3]float64{cx + rel[0], hingeY + rel[1], hingeZ + rel[2]},
				[3]float64{sx, sy, sz},
				tilt, 0, 0,
			)
		}
		// Top sheet, front skirt, rear skirt, and two side skirts.
		addCoverPart(0, coverH, deckD*0.48, deckW*0.97, thick, deckD*0.96)
		addCoverPart(0, coverH*0.5, deckD*0.96, deckW*0.97, coverH, thick)
		addCoverPart(0, coverH*0.5, 0.004, deckW*0.97, coverH, thick)
		addCoverPart(-deckW*0.485, coverH*0.5, deckD*0.48, thick, coverH, deckD*0.96)
		addCoverPart(deckW*0.485, coverH*0.5, deckD*0.48, thick, coverH, deckD*0.96)
	}
}

// rcrdAddHeadphones builds over-ear studio monitor headphones hanging at hookPos,
// with a coiled black cable trailing down to jackPos.
func rcrdAddHeadphones(bs *rcrdBuilderSet, hookPos, jackPos [3]float64) {
	// Brushed aluminum hanger hook.
	bs.aluminum.AddCylinderBetween(
		[3]float64{hookPos[0], hookPos[1], hookPos[2] - 0.05},
		[3]float64{hookPos[0], hookPos[1], hookPos[2] + 0.03},
		0.007, 0.007, 8, true, true,
	)

	// Arched headband (upper half of torus).
	bandCenter := [3]float64{hookPos[0], hookPos[1] - 0.095, hookPos[2]}
	bandR := 0.095
	segs := 14
	for i := range segs {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		p0 := [3]float64{bandCenter[0] + bandR*math.Cos(a0), bandCenter[1] + bandR*math.Sin(a0), bandCenter[2]}
		p1 := [3]float64{bandCenter[0] + bandR*math.Cos(a1), bandCenter[1] + bandR*math.Sin(a1), bandCenter[2]}
		bs.rubber.AddCylinderBetween(p0, p1, 0.011, 0.011, 8, false, false)
	}

	// Left & right ear cups with aluminum yokes and matte foam ear pads.
	for _, sx := range []float64{-1, 1} {
		cupX := bandCenter[0] + sx*bandR
		cupY := bandCenter[1] - 0.028
		bs.aluminum.AddCylinderBetween(
			[3]float64{cupX, bandCenter[1], bandCenter[2]},
			[3]float64{cupX, cupY, bandCenter[2]},
			0.006, 0.006, 8, true, true,
		)
		// Outer earcup shell.
		bs.rubber.AddCylinderBetween(
			[3]float64{cupX + sx*0.020, cupY, bandCenter[2]},
			[3]float64{cupX - sx*0.008, cupY, bandCenter[2]},
			0.044, 0.048, 16, true, true,
		)
		// Brushed aluminum cap plate.
		bs.aluminum.AddCylinderBetween(
			[3]float64{cupX + sx*0.026, cupY, bandCenter[2]},
			[3]float64{cupX + sx*0.019, cupY, bandCenter[2]},
			0.032, 0.036, 14, true, true,
		)
		// Matte fabric/foam cushion ring.
		bs.grille.AddTorus(
			[3]float64{cupX - sx*0.014, cupY, bandCenter[2]},
			0.034, 0.013, 16, 8, 0, 0, math.Pi*0.5,
		)
	}

	// Coiled black headphone cable from left earcup down to jack.
	cableStart := [3]float64{bandCenter[0] - bandR, bandCenter[1] - 0.072, bandCenter[2]}
	bs.rubber.addCoiledCable(cableStart, jackPos, 0.016, 0.0038, 10, 8)
}

// rcrdAddVinylFlipRow populates a flip-through crate bay with 12" LP sleeves,
// occasional partially pulled-out glossy vinyl discs, and genre divider tabs.
func rcrdAddVinylFlipRow(bs *rcrdBuilderSet, x0, x1, baseY, zBack, zFront float64, count int, rng *rcrdRNG) {
	if count < 2 {
		count = 2
	}
	bayW := x1 - x0
	sleeveW := min(0.315, bayW*0.88)
	sleeveH := 0.315
	sleeveT := 0.009
	cx := 0.5 * (x0 + x1)

	for i := range count {
		t := float64(i) / float64(count-1)
		z := zBack + 0.03 + t*(zFront-zBack-0.06)
		// Front records lean gently forward; back records lean backward.
		lean := -0.14 + t*0.26 + rng.RangeF(-0.04, 0.04)
		xJit := rng.RangeF(-0.012, 0.012)
		slot := bs.sleeveSlot(i + rng.IntN(3))
		center := [3]float64{cx + xJit, baseY + sleeveH*0.5, z}
		slot.AddOrientedBox(center, [3]float64{sleeveW, sleeveH, sleeveT}, lean, 0, 0)

		// Every few records, peek a glossy black pressed vinyl disc out of the top-right edge.
		if i%4 == 1 {
			discCenter := [3]float64{cx + xJit + sleeveW*0.22, baseY + sleeveH*0.64, z + 0.008}
			discR := sleeveH * 0.44
			nAxis := rcrdRotEuler([3]float64{0, 0, 1}, lean, 0, 0)
			a := rcrdVecSub(discCenter, rcrdVecScale(nAxis, 0.0022))
			c := rcrdVecAdd(discCenter, rcrdVecScale(nAxis, 0.0022))
			bs.vinyl.AddCylinderBetween(a, c, discR, discR, 22, true, true)
			bs.sleeveSlot(i+2).AddCylinderBetween(
				rcrdVecSub(discCenter, rcrdVecScale(nAxis, 0.0028)),
				rcrdVecAdd(discCenter, rcrdVecScale(nAxis, 0.0028)),
				discR*0.33, discR*0.33, 14, true, true,
			)
		}
	}

	// Raised wooden/acrylic genre divider tab mid-row.
	midZ := 0.5 * (zBack + zFront)
	bs.acrylic.AddBox(cx-sleeveW*0.48, baseY, midZ-0.004, cx+sleeveW*0.48, baseY+sleeveH+0.055, midZ+0.004)
	bs.sleeveAccent.AddBox(cx-sleeveW*0.22, baseY+sleeveH+0.015, midZ-0.006, cx+sleeveW*0.22, baseY+sleeveH+0.052, midZ+0.006)
}

// rcrdAddVUMeter adds a recessed glowing amber analog VU meter window facing +Z.
func rcrdAddVUMeter(bs *rcrdBuilderSet, cx, cy, zFace, mw, mh float64) {
	bs.rubber.AddBox(cx-mw*0.5-0.006, cy-mh*0.5-0.006, zFace-0.004, cx+mw*0.5+0.006, cy+mh*0.5+0.006, zFace+0.004)
	bs.vuAmber.AddBox(cx-mw*0.5, cy-mh*0.5, zFace+0.001, cx+mw*0.5, cy+mh*0.5, zFace+0.006)
	// Analog needle sweep inside the meter.
	bs.rubber.AddBeamBetween(
		[3]float64{cx, cy - mh*0.42, zFace + 0.008},
		[3]float64{cx + mw*0.22, cy + mh*0.30, zFace + 0.008},
		0.003, 0.002,
	)
}

// rcrdAddSpeakerDriver adds a recessed woofer/midrange cone facing +Z.
func rcrdAddSpeakerDriver(bs *rcrdBuilderSet, cx, cy, zFace, radius float64) {
	// Brushed aluminum mounting flange ring.
	bs.aluminum.AddTorus([3]float64{cx, cy, zFace + 0.005}, radius, max(0.007, radius*0.09), 24, 8, math.Pi*0.5, 0, 0)
	// Rubber roll surround.
	bs.rubber.AddTorus([3]float64{cx, cy, zFace + 0.003}, radius*0.86, max(0.008, radius*0.10), 22, 8, math.Pi*0.5, 0, 0)
	// Matte paper/kevlar cone tapering inward.
	bs.grille.AddCylinderBetween(
		[3]float64{cx, cy, zFace - 0.026},
		[3]float64{cx, cy, zFace + 0.001},
		radius*0.28, radius*0.82, 22, true, false,
	)
	// Center dust cap dome.
	bs.vinyl.AddCylinderBetween(
		[3]float64{cx, cy, zFace - 0.026},
		[3]float64{cx, cy, zFace - 0.006},
		radius*0.28, radius*0.14, 16, true, true,
	)
}

// -----------------------------------------------------------------------------
// BuildRecordshop entry point
// -----------------------------------------------------------------------------

// BuildRecordshop generates a deterministic procedural vinyl record shop and
// hi-fi listening lounge prop asset aligned flush to y = 0 with clean UVs,
// outward unit normals, tangents, and multi-material PBR slots.
func BuildRecordshop(opts RecordshopOptions) (*scenemodel.Built, RecordshopReport, error) {
	norm, err := rcrdResolveOptions(opts)
	if err != nil {
		return nil, RecordshopReport{}, err
	}

	rng := rcrdNewRNG(norm.seed)
	var bs rcrdBuilderSet

	switch norm.preset {
	case RecordshopTypeVinylBin:
		rcrdBuildVinylBin(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case RecordshopTypeListeningStation:
		rcrdBuildListeningStation(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case RecordshopTypeDJCounter:
		rcrdBuildDJCounter(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case RecordshopTypeSpeakerStack:
		rcrdBuildSpeakerStack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case RecordshopTypeCassetteWall:
		rcrdBuildCassetteWall(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case RecordshopTypeTurntableStand:
		rcrdBuildTurntableStand(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case RecordshopTypePosterRack:
		rcrdBuildPosterRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case RecordshopTypeRecordShop:
		rcrdBuildRecordShop(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := rcrdSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type rcrdSlot struct {
		name         string
		builder      *rcrdMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []rcrdSlot{
		{
			name:      "crate_wood",
			builder:   &bs.wood,
			color:     math3d.Vec4{X: pal.woodRGB[0], Y: pal.woodRGB[1], Z: pal.woodRGB[2], W: 1.0},
			roughness: pal.woodRough,
			metallic:  0.04,
		},
		{
			name:      "vinyl_black",
			builder:   &bs.vinyl,
			color:     math3d.Vec4{X: pal.vinylRGB[0], Y: pal.vinylRGB[1], Z: pal.vinylRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.08,
		},
		{
			name:      "sleeve_warm",
			builder:   &bs.sleeveWarm,
			color:     math3d.Vec4{X: pal.sleeveWarmRGB[0], Y: pal.sleeveWarmRGB[1], Z: pal.sleeveWarmRGB[2], W: 1.0},
			roughness: 0.68,
			metallic:  0.02,
		},
		{
			name:      "sleeve_cool",
			builder:   &bs.sleeveCool,
			color:     math3d.Vec4{X: pal.sleeveCoolRGB[0], Y: pal.sleeveCoolRGB[1], Z: pal.sleeveCoolRGB[2], W: 1.0},
			roughness: 0.68,
			metallic:  0.02,
		},
		{
			name:      "sleeve_accent",
			builder:   &bs.sleeveAccent,
			color:     math3d.Vec4{X: pal.sleeveAccRGB[0], Y: pal.sleeveAccRGB[1], Z: pal.sleeveAccRGB[2], W: 1.0},
			roughness: 0.66,
			metallic:  0.02,
		},
		{
			name:      "brushed_aluminum",
			builder:   &bs.aluminum,
			color:     math3d.Vec4{X: pal.alumRGB[0], Y: pal.alumRGB[1], Z: pal.alumRGB[2], W: 1.0},
			roughness: pal.alumRough,
			metallic:  0.92,
		},
		{
			name:      "grille_fabric",
			builder:   &bs.grille,
			color:     math3d.Vec4{X: pal.grilleRGB[0], Y: pal.grilleRGB[1], Z: pal.grilleRGB[2], W: 1.0},
			roughness: 0.90,
			metallic:  0.02,
		},
		{
			name:      "cable_rubber",
			builder:   &bs.rubber,
			color:     math3d.Vec4{X: pal.rubberRGB[0], Y: pal.rubberRGB[1], Z: pal.rubberRGB[2], W: 1.0},
			roughness: 0.56,
			metallic:  0.05,
		},
		{
			name:         "acrylic_cover",
			builder:      &bs.acrylic,
			color:        math3d.Vec4{X: pal.acrylicRGB[0], Y: pal.acrylicRGB[1], Z: pal.acrylicRGB[2], W: 0.30},
			roughness:    0.05,
			metallic:     0.04,
			transmission: 0.78,
			ior:          1.49,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "vu_amber",
			builder:   &bs.vuAmber,
			color:     math3d.Vec4{X: pal.vuRGB[0], Y: pal.vuRGB[1], Z: pal.vuRGB[2], W: 1.0},
			roughness: 0.16,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.vuRGB[0] * pal.vuGain,
				Y: pal.vuRGB[1] * pal.vuGain,
				Z: pal.vuRGB[2] * pal.vuGain,
			},
		},
		{
			name:      "neon_magenta",
			builder:   &bs.neonMagenta,
			color:     math3d.Vec4{X: pal.neonMagRGB[0], Y: pal.neonMagRGB[1], Z: pal.neonMagRGB[2], W: 1.0},
			roughness: 0.10,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.neonMagRGB[0] * pal.neonGain,
				Y: pal.neonMagRGB[1] * pal.neonGain,
				Z: pal.neonMagRGB[2] * pal.neonGain,
			},
		},
		{
			name:      "neon_cyan",
			builder:   &bs.neonCyan,
			color:     math3d.Vec4{X: pal.neonCynRGB[0], Y: pal.neonCynRGB[1], Z: pal.neonCynRGB[2], W: 1.0},
			roughness: 0.10,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.neonCynRGB[0] * pal.neonGain,
				Y: pal.neonCynRGB[1] * pal.neonGain,
				Z: pal.neonCynRGB[2] * pal.neonGain,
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
			return nil, RecordshopReport{}, fmt.Errorf("scene: recordshop %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, RecordshopReport{}, fmt.Errorf("scene: recordshop %q produced no geometry", norm.preset)
	}

	nodeName := "recordshop_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, RecordshopReport{}, err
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

	report := RecordshopReport{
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
// 1. vinyl-bin: Timber record store flip-through crate bin with 3 bays,
//    fanned LP album sleeves, peeking vinyl discs, lower reserve shelf, and header
// -----------------------------------------------------------------------------

func rcrdBuildVinylBin(bs *rcrdBuilderSet, w, d, h float64, rng *rcrdRNG) {
	hw, hd := w*0.5, d*0.5
	legH := 0.24
	lowerShelfY := legH
	binFloorY := 0.72
	binRimY := 0.94
	thick := 0.026

	// Tapered wooden legs with rubber floor glides.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * (hw - 0.07)
			lz := sz * (hd - 0.07)
			bs.rubber.AddCylinderBetween(
				[3]float64{lx, 0, lz},
				[3]float64{lx, 0.018, lz},
				0.022, 0.022, 10, true, true,
			)
			bs.wood.AddCylinderBetween(
				[3]float64{lx, 0.018, lz},
				[3]float64{lx * 0.94, lowerShelfY + 0.02, lz * 0.94},
				0.020, 0.028, 10, true, true,
			)
		}
	}

	// Lower reserve LP shelf box.
	bs.wood.AddBox(-hw, lowerShelfY, -hd, hw, lowerShelfY+thick, hd)
	bs.wood.AddBox(-hw, lowerShelfY, -hd, -hw+thick, binRimY, hd)
	bs.wood.AddBox(hw-thick, lowerShelfY, -hd, hw, binRimY, hd)
	bs.wood.AddBox(-hw, lowerShelfY, -hd, hw, h-0.06, -hd+thick)
	bs.wood.AddBox(-hw, binFloorY, -hd, hw, binFloorY+thick, hd)
	bs.wood.AddBox(-hw, binFloorY, hd-thick, hw, binRimY, hd)

	// Two internal vertical dividers creating 3 LP flip bays.
	bays := 3
	innerW := w - 2*thick
	bayW := innerW / float64(bays)
	for i := 1; i < bays; i++ {
		dx := -hw + thick + float64(i)*bayW
		bs.wood.AddBox(dx-0.010, lowerShelfY+thick, -hd+thick, dx+0.010, binRimY, hd-thick)
	}

	// Lower reserve vertical LP spines packed tightly across all 3 lower cubbies.
	spineH := 0.315
	for i := range bays {
		bx0 := -hw + thick + float64(i)*bayW + 0.015
		bx1 := -hw + thick + float64(i+1)*bayW - 0.015
		spines := 14
		step := (bx1 - bx0) / float64(spines)
		for j := range spines {
			sx := bx0 + (float64(j)+0.5)*step
			sw := step * 0.72
			zOff := rng.RangeF(-0.012, 0.012)
			bs.sleeveSlot(i*3+j+rng.IntN(2)).AddBox(
				sx-sw*0.5, lowerShelfY+thick, -hd+0.08+zOff,
				sx+sw*0.5, lowerShelfY+thick+spineH, hd-0.05+zOff,
			)
		}
	}

	// Upper flip-through LP bays with fanned cardboard sleeves and peeking black vinyl.
	for i := range bays {
		bx0 := -hw + thick + float64(i)*bayW + 0.014
		bx1 := -hw + thick + float64(i+1)*bayW - 0.014
		rcrdAddVinylFlipRow(bs, bx0, bx1, binFloorY+thick, -hd+thick, hd-thick, 9, rng)
	}

	// Brushed aluminum corner trim rails & raised glowing genre header bar.
	bs.aluminum.AddBox(-hw-0.004, binRimY-0.016, hd-0.032, hw+0.004, binRimY+0.008, hd+0.006)
	bs.wood.AddBox(-hw, h-0.12, -hd, hw, h, -hd+0.06)
	bs.neonCyan.AddCylinderBetween(
		[3]float64{-hw + 0.08, h - 0.06, -hd + 0.068},
		[3]float64{hw - 0.08, h - 0.06, -hd + 0.068},
		0.011, 0.011, 10, true, true,
	)
}

// -----------------------------------------------------------------------------
// 2. listening-station: Hi-fi vinyl listening booth with turntable, acrylic cover,
//    headphone amp with amber VU meters, studio headphones + coiled cable
// -----------------------------------------------------------------------------

func rcrdBuildListeningStation(bs *rcrdBuilderSet, w, d, h float64, rng *rcrdRNG) {
	hw, hd := w*0.5, d*0.5
	counterY := 0.94
	thick := 0.028

	// Pedestal cabinet base resting flush on y = 0 with acoustic slat backboard.
	bs.rubber.AddBox(-hw+0.03, 0, -hd+0.03, hw-0.03, 0.035, hd-0.03)
	bs.wood.AddBox(-hw, 0.035, -hd, hw, counterY, hd)
	// Recessed vinyl cubby in lower pedestal.
	bs.rubber.AddBox(-hw+0.07, 0.14, hd-0.02, hw-0.07, 0.56, hd+0.005)
	for i := range 12 {
		sx := -hw + 0.10 + float64(i)*((w-0.20)/12.0)
		bs.sleeveSlot(i+rng.IntN(2)).AddBox(sx, 0.16, hd-0.02, sx+0.022, 0.48, hd+0.012)
	}

	// Cantilevered counter top slab.
	bs.wood.AddBox(-hw-0.02, counterY-thick, -hd, hw+0.02, counterY, hd+0.04)

	// Tall acoustic slat backing panel rising to h.
	bs.rubber.AddBox(-hw, counterY, -hd, hw, h, -hd+0.032)
	slats := 11
	for i := range slats {
		sx := -hw + 0.04 + float64(i)*((w-0.08)/float64(slats-1))
		bs.wood.AddBox(sx-0.018, counterY+0.01, -hd+0.032, sx+0.018, h-0.02, -hd+0.056)
	}

	// Direct-drive turntable with propped translucent acrylic dust cover on left/center.
	rcrdAddTurntable(bs, -0.09, counterY, 0.04, 0.46, 0.38, true, rng)

	// Compact hi-fi headphone amplifier with glowing amber VU meters on right.
	ampX := hw - 0.16
	ampZ := -0.04
	ampW, ampD, ampH := 0.24, 0.28, 0.13
	bs.rubber.AddBox(ampX-ampW*0.5, counterY, ampZ-ampD*0.5, ampX+ampW*0.5, counterY+ampH, ampZ+ampD*0.5)
	bs.aluminum.AddBox(ampX-ampW*0.5+0.006, counterY+0.008, ampZ+ampD*0.5-0.004, ampX+ampW*0.5-0.006, counterY+ampH-0.008, ampZ+ampD*0.5+0.006)
	rcrdAddVUMeter(bs, ampX-0.052, counterY+0.082, ampZ+ampD*0.5+0.006, 0.082, 0.044)
	rcrdAddVUMeter(bs, ampX+0.052, counterY+0.082, ampZ+ampD*0.5+0.006, 0.082, 0.044)
	// Volume & tone knobs.
	for _, kx := range []float64{-0.06, 0.0, 0.06} {
		bs.aluminum.AddCylinderBetween(
			[3]float64{ampX + kx, counterY + 0.032, ampZ + ampD*0.5 + 0.004},
			[3]float64{ampX + kx, counterY + 0.032, ampZ + ampD*0.5 + 0.024},
			0.013, 0.012, 12, true, true,
		)
	}

	// Studio over-ear headphones hanging on right side of backboard with coiled black cable to amp.
	rcrdAddHeadphones(
		bs,
		[3]float64{hw - 0.14, h - 0.30, -hd + 0.10},
		[3]float64{ampX + 0.08, counterY + 0.032, ampZ + ampD*0.5 + 0.014},
	)

	// "NOW PLAYING" album display ledge on upper left of backboard.
	ledgeY := h - 0.44
	bs.aluminum.AddBox(-hw+0.08, ledgeY, -hd+0.056, 0.06, ledgeY+0.018, -hd+0.12)
	bs.sleeveWarm.AddOrientedBox(
		[3]float64{-hw + 0.25, ledgeY + 0.165, -hd + 0.095},
		[3]float64{0.315, 0.315, 0.010}, -0.10, 0, 0,
	)

	// Top neon accent tube along listening booth header.
	bs.neonMagenta.AddCylinderBetween(
		[3]float64{-hw + 0.08, h - 0.06, -hd + 0.072},
		[3]float64{hw - 0.08, h - 0.06, -hd + 0.072},
		0.010, 0.010, 10, true, true,
	)
}

// -----------------------------------------------------------------------------
// 3. dj-counter: Record shop checkout & dual-turntable DJ booth counter with
//    central mixer, VU meters, front album display niches, and arrival crate
// -----------------------------------------------------------------------------

func rcrdBuildDJCounter(bs *rcrdBuilderSet, w, d, h float64, rng *rcrdRNG) {
	hw, hd := w*0.5, d*0.5
	deckY := 0.96
	kickH := 0.08

	// Recessed dark rubber kickplate resting flush on y = 0.
	bs.rubber.AddBox(-hw+0.04, 0, -hd+0.04, hw-0.04, kickH, hd-0.04)

	// Main timber counter carcass with slatted acoustic front apron.
	bs.wood.AddBox(-hw, kickH, -hd+0.04, hw, deckY-0.04, hd-0.04)
	frontSlats := 18
	for i := range frontSlats {
		sx := -hw + 0.05 + float64(i)*((w-0.10)/float64(frontSlats-1))
		bs.wood.AddBox(sx-0.016, kickH+0.02, hd-0.04, sx+0.016, deckY-0.05, hd-0.012)
	}

	// Front-facing vinyl album showcase rails (4 hero records displayed to shoppers).
	for i := range 4 {
		ax := -hw + 0.34 + float64(i)*((w-0.68)/3.0)
		bs.aluminum.AddBox(ax-0.17, 0.42, hd-0.012, ax+0.17, 0.44, hd+0.036)
		bs.sleeveSlot(i+rng.IntN(2)).AddOrientedBox(
			[3]float64{ax, 0.59, hd + 0.016},
			[3]float64{0.31, 0.31, 0.010}, -0.08, 0, 0,
		)
	}

	// Thick overhanging worktop + brushed aluminum front edge bumper.
	bs.wood.AddBox(-hw-0.03, deckY-0.04, -hd, hw+0.03, deckY, hd+0.04)
	bs.aluminum.AddBox(-hw-0.032, deckY-0.035, hd+0.032, hw+0.032, deckY-0.005, hd+0.046)

	// Dual direct-drive turntables flanking a central 2-channel DJ mixer.
	rcrdAddTurntable(bs, -0.58, deckY, 0.02, 0.46, 0.38, false, rng)
	rcrdAddTurntable(bs, 0.58, deckY, 0.02, 0.46, 0.38, false, rng)

	// Central DJ battle mixer.
	mixW, mixD, mixH := 0.34, 0.38, 0.082
	bs.rubber.AddBox(-mixW*0.5, deckY, -mixD*0.5+0.02, mixW*0.5, deckY+mixH, mixD*0.5+0.02)
	bs.aluminum.AddBox(-mixW*0.47, deckY+mixH-0.008, -mixD*0.47+0.02, mixW*0.47, deckY+mixH+0.003, mixD*0.47+0.02)
	// EQ rotary knobs (2 columns x 3 rows).
	for _, kx := range []float64{-0.085, 0.085} {
		for r := range 3 {
			kz := -0.10 + float64(r)*0.052
			bs.rubber.AddCylinderBetween(
				[3]float64{kx, deckY + mixH, kz},
				[3]float64{kx, deckY + mixH + 0.018, kz},
				0.012, 0.010, 10, true, true,
			)
		}
		// Vertical channel fader cap.
		bs.aluminum.AddBox(kx-0.014, deckY+mixH, 0.07, kx+0.014, deckY+mixH+0.018, 0.095)
	}
	// Horizontal crossfader.
	bs.aluminum.AddBox(-0.016, deckY+mixH, 0.145, 0.016, deckY+mixH+0.018, 0.168)
	// Center stereo amber LED VU meter bars.
	for _, vx := range []float64{-0.016, 0.016} {
		for seg := range 5 {
			vz := -0.09 + float64(seg)*0.026
			bs.vuAmber.AddBox(vx-0.008, deckY+mixH+0.002, vz-0.008, vx+0.008, deckY+mixH+0.008, vz+0.008)
		}
	}

	// Translucent acrylic front riser guard along front edge (protects DJ decks).
	guardH := h - deckY
	bs.acrylic.AddBox(-0.88, deckY, hd-0.01, 0.88, deckY+guardH*0.85, hd+0.004)
	for _, px := range []float64{-0.88, 0.0, 0.88} {
		bs.aluminum.AddCylinderBetween(
			[3]float64{px, deckY, hd - 0.003},
			[3]float64{px, deckY + guardH*0.88, hd - 0.003},
			0.010, 0.010, 8, true, true,
		)
	}

	// Small "NEW ARRIVALS" tabletop crate on right wing of counter.
	crateX := hw - 0.24
	bs.wood.AddBox(crateX-0.18, deckY, -0.18, crateX+0.18, deckY+0.16, 0.18)
	rcrdAddVinylFlipRow(bs, crateX-0.16, crateX+0.16, deckY+0.02, -0.15, 0.15, 5, rng)

	// Glowing neon under-lip strip across front counter overhang.
	bs.neonCyan.AddCylinderBetween(
		[3]float64{-hw + 0.06, deckY - 0.055, hd + 0.018},
		[3]float64{hw - 0.06, deckY - 0.055, hd + 0.018},
		0.009, 0.009, 10, true, true,
	)
}

// -----------------------------------------------------------------------------
// 4. speaker-stack: Vintage hi-fi floor-standing speaker stack (subwoofer +
//    2-way monitor, matte acoustic grille, recessed woofer/tweeter, amber VU)
// -----------------------------------------------------------------------------

func rcrdBuildSpeakerStack(bs *rcrdBuilderSet, w, d, h float64, rng *rcrdRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := 0.09
	subTopY := h * 0.56
	monBotY := subTopY + 0.03
	monTopY := h

	// Angled isolation plinth + 4 brushed aluminum spikes resting on y = 0.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.aluminum.AddCylinderBetween(
				[3]float64{sx * (hw - 0.06), 0, sz * (hd - 0.06)},
				[3]float64{sx * (hw - 0.06), 0.035, sz * (hd - 0.06)},
				0.006, 0.018, 10, true, true,
			)
		}
	}
	bs.rubber.AddBox(-hw+0.02, 0.035, -hd+0.02, hw-0.02, plinthH, hd-0.02)

	// Lower subwoofer wooden enclosure.
	bs.wood.AddBox(-hw, plinthH, -hd, hw, subTopY, hd)
	// Front baffle recessed matte acoustic grille panel.
	bs.grille.AddBox(-hw+0.045, plinthH+0.045, hd-0.012, hw-0.045, subTopY-0.045, hd+0.010)
	// Large 15" subwoofer driver + twin lower bass reflex ports.
	rcrdAddSpeakerDriver(bs, 0, plinthH+(subTopY-plinthH)*0.56, hd+0.010, min(w*0.33, (subTopY-plinthH)*0.30))
	for _, px := range []float64{-w * 0.22, w * 0.22} {
		bs.rubber.AddCylinderBetween(
			[3]float64{px, plinthH + 0.14, hd - 0.04},
			[3]float64{px, plinthH + 0.14, hd + 0.014},
			0.044, 0.044, 14, true, true,
		)
	}

	// Isolation pucks between subwoofer and upper monitor cabinet.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.rubber.AddCylinderBetween(
				[3]float64{sx * (hw - 0.10), subTopY, sz * (hd - 0.10)},
				[3]float64{sx * (hw - 0.10), monBotY, sz * (hd - 0.10)},
				0.028, 0.028, 10, true, true,
			)
		}
	}

	// Upper hi-fi monitor cabinet (slightly narrower/shallower for classic stepped silhouette).
	mw, md := w*0.86, d*0.84
	hmw, hmd := mw*0.5, md*0.5
	bs.wood.AddBox(-hmw, monBotY, -hmd, hmw, monTopY, hmd)
	bs.grille.AddBox(-hmw+0.04, monBotY+0.04, hmd-0.010, hmw-0.04, monTopY-0.04, hmd+0.010)

	// Midrange woofer + brushed aluminum horn tweeter.
	midY := monBotY + (monTopY-monBotY)*0.36
	rcrdAddSpeakerDriver(bs, 0, midY, hmd+0.010, mw*0.27)

	twY := monBotY + (monTopY-monBotY)*0.76
	bs.aluminum.AddBox(-mw*0.26, twY-0.065, hmd+0.002, mw*0.26, twY+0.065, hmd+0.018)
	bs.rubber.AddBox(-mw*0.21, twY-0.042, hmd+0.012, mw*0.21, twY+0.042, hmd+0.022)
	// Acoustic horn waveguide fins.
	for i := -1; i <= 1; i++ {
		bs.aluminum.AddBox(-mw*0.18, twY+float64(i)*0.022-0.003, hmd+0.014, mw*0.18, twY+float64(i)*0.022+0.003, hmd+0.026)
	}

	// Glowing amber VU power meter badge & brushed trim strip at bottom of upper monitor.
	rcrdAddVUMeter(bs, 0, monBotY+0.072, hmd+0.012, mw*0.32, 0.046)
	// Rear brushed aluminum binding-post terminal plate.
	bs.aluminum.AddBox(-0.08, plinthH+0.12, -hd-0.008, 0.08, plinthH+0.26, -hd+0.004)
	_ = rng
}

// -----------------------------------------------------------------------------
// 5. cassette-wall: Tall cassette & 7" single display grid with colorful tapes,
//    acrylic showcase shelf, lower stock drawers, and neon top valance
// -----------------------------------------------------------------------------

func rcrdBuildCassetteWall(bs *rcrdBuilderSet, w, d, h float64, rng *rcrdRNG) {
	hw, hd := w*0.5, d*0.5
	baseH := 0.56
	thick := 0.026

	// Lower stock cabinet with 3 pull-out drawers resting flush on y = 0.
	bs.rubber.AddBox(-hw+0.02, 0, -hd+0.02, hw-0.02, 0.04, hd-0.02)
	bs.wood.AddBox(-hw, 0.04, -hd, hw, baseH, hd)
	for i := range 3 {
		dy0 := 0.07 + float64(i)*0.155
		dy1 := dy0 + 0.135
		bs.wood.AddBox(-hw+0.04, dy0, hd-0.004, hw-0.04, dy1, hd+0.014)
		bs.aluminum.AddBox(-0.14, (dy0+dy1)*0.5-0.008, hd+0.014, 0.14, (dy0+dy1)*0.5+0.008, hd+0.032)
	}

	// Upper cassette display case carcass.
	caseD := d * 0.62
	zBack := -hd
	zFront := -hd + caseD
	bs.wood.AddBox(-hw, baseH, zBack, -hw+thick, h, zFront)
	bs.wood.AddBox(hw-thick, baseH, zBack, hw, h, zFront)
	bs.wood.AddBox(-hw, baseH, zBack, hw, h, zBack+thick)
	bs.wood.AddBox(-hw, h-0.08, zBack, hw, h, zFront+0.05)

	// 6 horizontal cassette shelves + 3 vertical dividers.
	rows := 6
	cols := 4
	innerW := w - 2*thick
	innerH := (h - 0.10) - (baseH + 0.04)
	rowH := innerH / float64(rows)
	colW := innerW / float64(cols)

	for r := range rows {
		sy := baseH + 0.04 + float64(r)*rowH
		bs.wood.AddBox(-hw+thick, sy, zBack+thick, hw-thick, sy+0.018, zFront)
		// Acrylic front lip holding cassettes in place.
		bs.acrylic.AddBox(-hw+thick, sy+0.018, zFront-0.006, hw-thick, sy+0.052, zFront+0.002)

		// Fill each cubby with colorful cassette jewel cases.
		for c := range cols {
			cx0 := -hw + thick + float64(c)*colW + 0.016
			cx1 := -hw + thick + float64(c+1)*colW - 0.016
			tapes := 10
			step := (cx1 - cx0) / float64(tapes)
			for t := range tapes {
				if rng.Unit() < 0.10 {
					continue // natural shop browsing gap
				}
				tx := cx0 + (float64(t)+0.5)*step
				tw := step * 0.72
				th := min(0.112, rowH*0.66)
				td := 0.072
				tilt := rng.RangeF(-0.06, 0.06)
				bs.sleeveSlot(r*3+c+t).AddOrientedBox(
					[3]float64{tx, sy + 0.018 + th*0.5, zFront - 0.055},
					[3]float64{tw, th, td}, 0, 0, tilt,
				)
			}
		}
	}
	for c := 1; c < cols; c++ {
		dx := -hw + thick + float64(c)*colW
		bs.wood.AddBox(dx-0.009, baseH+0.04, zBack+thick, dx+0.009, h-0.08, zFront-0.008)
	}

	// Glowing neon valance strip illuminating the cassette grid from above.
	bs.neonMagenta.AddCylinderBetween(
		[3]float64{-hw + 0.08, h - 0.095, zFront + 0.015},
		[3]float64{hw - 0.08, h - 0.095, zFront + 0.015},
		0.011, 0.011, 10, true, true,
	)
	bs.neonCyan.AddCylinderBetween(
		[3]float64{-hw + 0.08, h - 0.04, zFront + 0.055},
		[3]float64{hw - 0.08, h - 0.04, zFront + 0.055},
		0.010, 0.010, 10, true, true,
	)
}

// -----------------------------------------------------------------------------
// 6. turntable-stand: Mid-century hi-fi credenza with vertical vinyl cubbies,
//    vintage stereo receiver (twin amber VU meters), turntable & bookshelf speakers
// -----------------------------------------------------------------------------

func rcrdBuildTurntableStand(bs *rcrdBuilderSet, w, d, h float64, rng *rcrdRNG) {
	hw, hd := w*0.5, d*0.5
	legH := 0.22
	cabTopY := 0.78
	thick := 0.026

	// 4 splayed mid-century tapered legs with brushed aluminum ferrules on y = 0.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			foot := [3]float64{sx * (hw - 0.06), 0, sz * (hd - 0.06)}
			top := [3]float64{sx * (hw - 0.12), legH, sz * (hd - 0.10)}
			mid := [3]float64{foot[0] + (top[0]-foot[0])*0.22, legH * 0.22, foot[2] + (top[2]-foot[2])*0.22}
			bs.aluminum.AddCylinderBetween(foot, mid, 0.014, 0.018, 10, true, true)
			bs.wood.AddCylinderBetween(mid, top, 0.018, 0.026, 10, true, true)
		}
	}

	// Credenza cabinet shell.
	bs.wood.AddBox(-hw, legH, -hd, hw, legH+thick, hd)
	bs.wood.AddBox(-hw, cabTopY-thick, -hd, hw, cabTopY, hd)
	bs.wood.AddBox(-hw, legH, -hd, -hw+thick, cabTopY, hd)
	bs.wood.AddBox(hw-thick, legH, -hd, hw, cabTopY, hd)
	bs.wood.AddBox(-hw, legH, -hd, hw, cabTopY, -hd+thick)

	// Center divider bay for vintage stereo receiver; left & right bays for vinyl LPs.
	ampBayHalfW := 0.28
	bs.wood.AddBox(-ampBayHalfW-0.012, legH+thick, -hd+thick, -ampBayHalfW+0.012, cabTopY-thick, hd-0.01)
	bs.wood.AddBox(ampBayHalfW-0.012, legH+thick, -hd+thick, ampBayHalfW+0.012, cabTopY-thick, hd-0.01)
	midShelfY := legH + (cabTopY-legH)*0.48
	bs.wood.AddBox(-ampBayHalfW, midShelfY-0.010, -hd+thick, ampBayHalfW, midShelfY+0.010, hd-0.01)

	// Vintage brushed-aluminum hi-fi receiver in upper center cubby.
	recH := 0.155
	recW := ampBayHalfW*2 - 0.05
	bs.rubber.AddBox(-recW*0.5, midShelfY+0.010, -hd+0.06, recW*0.5, midShelfY+0.010+recH, hd-0.02)
	bs.aluminum.AddBox(-recW*0.5, midShelfY+0.010, hd-0.024, recW*0.5, midShelfY+0.010+recH, hd-0.008)
	// Illuminated amber tuning scale + twin VU meters + brushed rotary dials.
	bs.vuAmber.AddBox(-recW*0.42, midShelfY+0.105, hd-0.008, recW*0.42, midShelfY+0.145, hd-0.002)
	rcrdAddVUMeter(bs, -0.09, midShelfY+0.062, hd-0.006, 0.085, 0.036)
	rcrdAddVUMeter(bs, 0.09, midShelfY+0.062, hd-0.006, 0.085, 0.036)
	for _, kx := range []float64{-0.18, -0.14, 0.14, 0.18} {
		bs.aluminum.AddCylinderBetween(
			[3]float64{kx, midShelfY + 0.056, hd - 0.008},
			[3]float64{kx, midShelfY + 0.056, hd + 0.018},
			0.015, 0.014, 12, true, true,
		)
	}

	// Vertical vinyl LP spines packed into left & right credenza bays.
	fillBay := func(x0, x1 float64) {
		n := 16
		step := (x1 - x0) / float64(n)
		for i := range n {
			sx := x0 + (float64(i)+0.5)*step
			sw := step * 0.70
			bs.sleeveSlot(i+rng.IntN(3)).AddBox(
				sx-sw*0.5, legH+thick, -hd+0.08,
				sx+sw*0.5, legH+thick+0.32, hd-0.04,
			)
		}
	}
	fillBay(-hw+thick+0.015, -ampBayHalfW-0.02)
	fillBay(ampBayHalfW+0.02, hw-thick-0.015)

	// Centerpiece direct-drive turntable with propped acrylic cover on top surface.
	rcrdAddTurntable(bs, 0, cabTopY, 0.0, 0.48, 0.40, true, rng)

	// Flanking pair of bookshelf studio monitors on left and right ends of credenza.
	spkW, spkD, spkH := 0.24, 0.26, min(0.36, h-cabTopY)
	for _, sx := range []float64{-1, 1} {
		cx := sx * (hw - spkW*0.5 - 0.06)
		bs.wood.AddBox(cx-spkW*0.5, cabTopY, -spkD*0.5, cx+spkW*0.5, cabTopY+spkH, spkD*0.5)
		bs.grille.AddBox(cx-spkW*0.42, cabTopY+0.025, spkD*0.5-0.006, cx+spkW*0.42, cabTopY+spkH-0.025, spkD*0.5+0.008)
		rcrdAddSpeakerDriver(bs, cx, cabTopY+spkH*0.36, spkD*0.5+0.008, spkW*0.28)
		rcrdAddSpeakerDriver(bs, cx, cabTopY+spkH*0.76, spkD*0.5+0.008, spkW*0.14)
	}
}

// -----------------------------------------------------------------------------
// 7. poster-rack: Indie band poster & gig flyer flip-rack with tubular frame,
//    fanned hanging poster sleeves, side zine basket, and overhead neon bar
// -----------------------------------------------------------------------------

func rcrdBuildPosterRack(bs *rcrdBuilderSet, w, d, h float64, rng *rcrdRNG) {
	hd := d * 0.5
	railY := h - 0.14
	rackW := w * 0.78

	// Tubular metal sled base with rubber floor caps resting flush on y = 0.
	for _, sx := range []float64{-1, 1} {
		x := sx * (rackW * 0.5)
		bs.rubber.AddCylinderBetween([3]float64{x, 0, -hd + 0.06}, [3]float64{x, 0.022, -hd + 0.06}, 0.022, 0.022, 10, true, true)
		bs.rubber.AddCylinderBetween([3]float64{x, 0, hd - 0.06}, [3]float64{x, 0.022, hd - 0.06}, 0.022, 0.022, 10, true, true)
		bs.aluminum.AddCylinderBetween([3]float64{x, 0.032, -hd + 0.06}, [3]float64{x, 0.032, hd - 0.06}, 0.018, 0.018, 12, true, true)
		// Main vertical upright stanchion.
		bs.aluminum.AddCylinderBetween([3]float64{x, 0.032, -0.02}, [3]float64{x, railY, -0.02}, 0.018, 0.018, 12, true, true)
		// Angled rear & front gusset struts.
		bs.aluminum.AddCylinderBetween([3]float64{x, 0.032, -hd + 0.10}, [3]float64{x, 0.56, -0.02}, 0.012, 0.012, 10, true, true)
		bs.aluminum.AddCylinderBetween([3]float64{x, 0.032, hd - 0.10}, [3]float64{x, 0.56, -0.02}, 0.012, 0.012, 10, true, true)
	}

	// Lower wooden shelf & top brushed aluminum hanging crossbar.
	bs.wood.AddBox(-rackW*0.5, 0.14, -hd+0.12, rackW*0.5, 0.175, hd-0.12)
	bs.aluminum.AddCylinderBetween(
		[3]float64{-rackW * 0.52, railY, -0.02},
		[3]float64{rackW * 0.52, railY, -0.02},
		0.016, 0.016, 12, true, true,
	)

	// 11 fanned hanging band poster sleeves suspended from the top crossbar.
	posterW := rackW * 0.74
	posterH := 0.96
	for i := range 11 {
		t := float64(i)/10.0 - 0.5
		tilt := t * 0.44
		pivotY := railY - 0.02
		// Top aluminum clamp bar + hanging poster board + protective acrylic sheet.
		rel := rcrdRotEuler([3]float64{0, -posterH * 0.5, 0}, tilt, 0, 0)
		center := [3]float64{0, pivotY + rel[1], -0.02 + rel[2]}
		bs.sleeveSlot(i+rng.IntN(2)).AddOrientedBox(center, [3]float64{posterW, posterH, 0.008}, tilt, 0, 0)
		if i == 0 || i == 10 {
			// Translucent acrylic outer protective sleeves on front & back leaves.
			offZ := 0.007
			if i == 0 {
				offZ = -0.007
			}
			aRel := rcrdRotEuler([3]float64{0, -posterH * 0.5, offZ}, tilt, 0, 0)
			bs.acrylic.AddOrientedBox([3]float64{0, pivotY + aRel[1], -0.02 + aRel[2]}, [3]float64{posterW + 0.01, posterH + 0.01, 0.003}, tilt, 0, 0)
		}
		// Hanger rings.
		for _, hx := range []float64{-posterW * 0.34, posterW * 0.34} {
			bs.aluminum.AddTorus([3]float64{hx, railY, -0.02}, 0.024, 0.004, 12, 6, 0, math.Pi*0.5, 0)
		}
	}

	// Side gig-flyer & 7" single tray attached to right stanchion.
	trayX := rackW*0.5 + 0.09
	bs.wood.AddBox(rackW*0.5+0.01, 0.78, -0.14, trayX+0.08, 0.81, 0.14)
	bs.aluminum.AddBox(rackW*0.5+0.01, 0.81, 0.13, trayX+0.08, 0.94, 0.145)
	for i := range 5 {
		fz := -0.10 + float64(i)*0.05
		bs.sleeveSlot(i+1).AddOrientedBox([3]float64{trayX, 0.90, fz}, [3]float64{0.14, 0.18, 0.006}, 0.10, 0, 0)
	}

	// Header sign board + glowing magenta/cyan neon accent tube across the top.
	bs.wood.AddBox(-rackW*0.52, railY+0.03, -0.045, rackW*0.52, h, 0.005)
	bs.neonMagenta.AddCylinderBetween(
		[3]float64{-rackW * 0.44, h - 0.055, 0.018},
		[3]float64{rackW * 0.44, h - 0.055, 0.018},
		0.011, 0.011, 10, true, true,
	)
}

// -----------------------------------------------------------------------------
// 8. record-shop: Full assembled indie vinyl record shop & hi-fi listening lounge
//    with timber floor, acoustic walls, neon "VINYL" wall sign, and all props
// -----------------------------------------------------------------------------

func rcrdBuildRecordShop(bs *rcrdBuilderSet, w, d, h float64, rng *rcrdRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.06
	wallT := 0.14

	// Planked timber shop floor resting flush on y = 0.
	bs.wood.AddBox(-hw, 0, -hd, hw, floorH, hd)
	// Subtle dark rubber entrance runner mat.
	bs.grille.AddBox(-1.10, floorH, hd-1.15, 1.10, floorH+0.012, hd-0.15)

	// Back wall & left/right side walls (open front +Z for diorama camera visibility).
	bs.rubber.AddBox(-hw, floorH, -hd, hw, h, -hd+wallT)
	bs.rubber.AddBox(-hw, floorH, -hd, -hw+wallT, h, hd)
	bs.rubber.AddBox(hw-wallT, floorH, -hd, hw, h, hd)

	// Timber wainscoting panels & vertical acoustic wall slats along back wall.
	bs.wood.AddBox(-hw+wallT, floorH, -hd+wallT, hw-wallT, floorH+1.10, -hd+wallT+0.03)
	for i := range 22 {
		sx := -hw + 0.35 + float64(i)*((w-0.70)/21.0)
		bs.wood.AddBox(sx-0.025, floorH+1.10, -hd+wallT, sx+0.025, h-0.12, -hd+wallT+0.04)
	}

	// Wall-mounted "NOW SPINNING" vinyl showcase shelf along upper back wall.
	shelfY := floorH + 1.56
	bs.aluminum.AddBox(-2.80, shelfY, -hd+wallT+0.04, 2.80, shelfY+0.028, -hd+wallT+0.12)
	for i := range 10 {
		ax := -2.45 + float64(i)*0.54
		bs.sleeveSlot(i+rng.IntN(2)).AddOrientedBox(
			[3]float64{ax, shelfY + 0.19, -hd + wallT + 0.085},
			[3]float64{0.34, 0.34, 0.012}, -0.06, 0, 0,
		)
	}

	// Glowing magenta & cyan geometric neon sign ("VINYL" emblem + vinyl disc halo) on back wall.
	signY := h - 0.62
	signZ := -hd + wallT + 0.08
	// Neon vinyl disc emblem on left of sign.
	bs.neonCyan.AddTorus([3]float64{-1.55, signY, signZ}, 0.28, 0.016, 24, 8, math.Pi*0.5, 0, 0)
	bs.neonMagenta.AddTorus([3]float64{-1.55, signY, signZ}, 0.10, 0.014, 16, 8, math.Pi*0.5, 0, 0)
	// Geometric neon bars & zigzag waveform motif across center-right of back wall.
	bs.neonMagenta.AddCylinderBetween([3]float64{-1.05, signY + 0.18, signZ}, [3]float64{1.65, signY + 0.18, signZ}, 0.016, 0.016, 10, true, true)
	bs.neonCyan.AddCylinderBetween([3]float64{-1.05, signY - 0.18, signZ}, [3]float64{1.65, signY - 0.18, signZ}, 0.016, 0.016, 10, true, true)
	wavePts := [][2]float64{
		{-0.90, 0.0}, {-0.60, 0.14}, {-0.30, -0.14}, {0.0, 0.16},
		{0.30, -0.15}, {0.60, 0.15}, {0.90, -0.12}, {1.20, 0.12}, {1.50, 0.0},
	}
	for i := 0; i < len(wavePts)-1; i++ {
		p0 := [3]float64{wavePts[i][0], signY + wavePts[i][1], signZ + 0.01}
		p1 := [3]float64{wavePts[i+1][0], signY + wavePts[i+1][1], signZ + 0.01}
		bs.neonMagenta.AddCylinderBetween(p0, p1, 0.014, 0.014, 8, true, true)
	}

	// 1. Central DJ & checkout counter near back center.
	var dj rcrdBuilderSet
	rcrdBuildDJCounter(&dj, 2.30, 0.92, 1.28, rng)
	rcrdAppendSet(bs, &dj, [3]float64{0, floorH, -hd + 1.48}, 0, 0, 0, 1.0)

	// 2. Twin floor-standing hi-fi speaker stacks flanking the DJ counter.
	var spkL, spkR rcrdBuilderSet
	rcrdBuildSpeakerStack(&spkL, 0.72, 0.58, 1.88, rng)
	rcrdBuildSpeakerStack(&spkR, 0.72, 0.58, 1.88, rng)
	rcrdAppendSet(bs, &spkL, [3]float64{-2.25, floorH, -hd + 0.95}, 0, 0.24, 0, 1.0)
	rcrdAppendSet(bs, &spkR, [3]float64{2.25, floorH, -hd + 0.95}, 0, -0.24, 0, 1.0)

	// 3. Three vinyl flip-through crate bins arranged across the browsing floor.
	binPositions := [][2]float64{
		{-1.75, 0.45},
		{0.05, 0.55},
		{-1.75, 2.05},
	}
	for _, bp := range binPositions {
		var bin rcrdBuilderSet
		rcrdBuildVinylBin(&bin, 1.32, 0.78, 1.24, rng)
		rcrdAppendSet(bs, &bin, [3]float64{bp[0], floorH, bp[1]}, 0, 0, 0, 1.0)
	}

	// 4. Hi-fi listening station along right wall.
	var listen rcrdBuilderSet
	rcrdBuildListeningStation(&listen, 0.96, 0.68, 1.72, rng)
	rcrdAppendSet(bs, &listen, [3]float64{hw - wallT - 0.52, floorH, 0.20}, 0, -math.Pi*0.5, 0, 1.0)

	// 5. Cassette & 7" single display wall along left wall.
	var cass rcrdBuilderSet
	rcrdBuildCassetteWall(&cass, 1.64, 0.44, 2.18, rng)
	rcrdAppendSet(bs, &cass, [3]float64{-hw + wallT + 0.34, floorH, -0.40}, 0, math.Pi*0.5, 0, 1.0)

	// 6. Mid-century turntable credenza in front-right lounge corner.
	var stand rcrdBuilderSet
	rcrdBuildTurntableStand(&stand, 1.48, 0.56, 1.16, rng)
	rcrdAppendSet(bs, &stand, [3]float64{hw - wallT - 0.46, floorH, 2.05}, 0, -math.Pi*0.5, 0, 1.0)

	// 7. Band poster flip-rack near front-left entrance.
	var rack rcrdBuilderSet
	rcrdBuildPosterRack(&rack, 1.12, 0.72, 1.82, rng)
	rcrdAppendSet(bs, &rack, [3]float64{-hw + wallT + 0.92, floorH, 2.55}, 0, 0.42, 0, 1.0)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with record shop lounge lighting
// -----------------------------------------------------------------------------

// BuildRecordshopSceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated record shop prop GLB asset under style-matched lighting.
func BuildRecordshopSceneDoc(glbRelPath string, report RecordshopReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.8, radius*2.40)

	az := 0.46
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.05, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := rcrdLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := rcrdResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = rcrdResolveStyle(DefaultRecordshopStyle)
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

	modelID := "recordshop_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    rcrdRoundF32(camX),
			Y:    rcrdRoundF32(camY),
			PosZ: rcrdRoundF32(camZ),
			RotX: rcrdRoundF32(camPitch),
			RotY: rcrdRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "shop_key",
			Name: "Record Shop Key Light",
			X:    rcrdRoundF32(cx - dist*0.60),
			Y:    rcrdRoundF32(cy + dist*1.12),
			PosZ: rcrdRoundF32(cz + dist*0.66),
			RotX: -0.64,
			RotY: -0.60,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "neon_fill",
			Name: "Lounge Neon Fill Light",
			X:    rcrdRoundF32(cx + spanX*0.72),
			Y:    rcrdRoundF32(max(1.8, spanY*0.86)),
			PosZ: rcrdRoundF32(cz - spanZ*0.54),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     rcrdRoundF32(max(14.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Recordshop " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Recordshop - " + report.Type,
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

// BuildRecordshopSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated record shop asset.
func BuildRecordshopSceneYAML(glbRelPath string, report RecordshopReport) ([]byte, error) {
	doc := BuildRecordshopSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate recordshop scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode recordshop scene: %w", err)
	}
	return raw, nil
}

func rcrdLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(rcrdClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func rcrdRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
