package scenetemple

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

// Supported procedural fantasy magic shop, enchanting table, and relic bazaar prop presets for BuildMagicshop.
const (
	MagicshopTypeEnchantAltar    = "enchant-altar"
	MagicshopTypeWandDisplay     = "wand-display"
	MagicshopTypeCrystalOrbStand = "crystal-orb-stand"
	MagicshopTypeScrollCounter   = "scroll-counter"
	MagicshopTypeFloatingCandles = "floating-candles"
	MagicshopTypeRunePortal      = "rune-portal"
	MagicshopTypeSpellbookCase   = "spellbook-case"
	MagicshopTypeArcaneEmporium  = "arcane-emporium"
)

// Supported material and lighting styles for BuildMagicshop.
const (
	MagicshopStyleArcaneViolet    = "arcane-violet"
	MagicshopStyleGildedIvory     = "gilded-ivory"
	MagicshopStyleEldritchEmerald = "eldritch-emerald"
	MagicshopStyleCrimsonOccult   = "crimson-occult"
)

// Defaults for procedural magic shop and relic bazaar asset generation.
const (
	DefaultMagicshopType  = MagicshopTypeEnchantAltar
	DefaultMagicshopStyle = MagicshopStyleArcaneViolet
	DefaultMagicshopSeed  = int64(1)
)

// MagicshopTypes returns all 8 supported magic shop prop presets in canonical order.
func MagicshopTypes() []string {
	return []string{
		MagicshopTypeEnchantAltar,
		MagicshopTypeWandDisplay,
		MagicshopTypeCrystalOrbStand,
		MagicshopTypeScrollCounter,
		MagicshopTypeFloatingCandles,
		MagicshopTypeRunePortal,
		MagicshopTypeSpellbookCase,
		MagicshopTypeArcaneEmporium,
	}
}

// MagicshopStyles returns all 4 supported magic shop styles in canonical order.
func MagicshopStyles() []string {
	return []string{
		MagicshopStyleArcaneViolet,
		MagicshopStyleGildedIvory,
		MagicshopStyleEldritchEmerald,
		MagicshopStyleCrimsonOccult,
	}
}

// MagicshopOptions configures procedural fantasy magic shop, enchanting table, and
// relic bazaar prop generation. Generated assets rest flush on y = 0 with deterministic
// geometry, clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type MagicshopOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// MagicshopReport summarizes a generated procedural magic shop or relic bazaar asset.
type MagicshopReport struct {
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

type mgshDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func mgshDefaultDims(preset string) (mgshDefaults, bool) {
	switch preset {
	case MagicshopTypeEnchantAltar:
		return mgshDefaults{Width: 2.2, Depth: 2.2, Height: 1.95}, true
	case MagicshopTypeWandDisplay:
		return mgshDefaults{Width: 2.0, Depth: 0.95, Height: 1.75}, true
	case MagicshopTypeCrystalOrbStand:
		return mgshDefaults{Width: 1.25, Depth: 1.25, Height: 1.85}, true
	case MagicshopTypeScrollCounter:
		return mgshDefaults{Width: 2.8, Depth: 1.25, Height: 1.75}, true
	case MagicshopTypeFloatingCandles:
		return mgshDefaults{Width: 2.0, Depth: 2.0, Height: 2.8}, true
	case MagicshopTypeRunePortal:
		return mgshDefaults{Width: 3.4, Depth: 1.6, Height: 3.8}, true
	case MagicshopTypeSpellbookCase:
		return mgshDefaults{Width: 2.2, Depth: 0.72, Height: 2.95}, true
	case MagicshopTypeArcaneEmporium:
		return mgshDefaults{Width: 10.5, Depth: 9.0, Height: 4.2}, true
	default:
		return mgshDefaults{}, false
	}
}

type mgshStyleSpec struct {
	mahoganyRGB   [3]float32
	mahoganyRough float32
	stoneRGB      [3]float32
	brassRGB      [3]float32
	brassRough    float32
	velvetRGB     [3]float32
	parchmentRGB  [3]float32
	leatherRGB    [3]float32
	leatherAltRGB [3]float32
	waxRGB        [3]float32
	glassRGB      [3]float32
	arcaneRGB     [3]float32
	arcaneGain    float32
	runeRGB       [3]float32
	runeGain      float32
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
	fillInt       float32
	ambientInt    float32
	iblInt        float32
	fogDensity    float32
}

func mgshResolveStyle(name string) (string, mgshStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultMagicshopStyle
	}
	switch s {
	case MagicshopStyleArcaneViolet:
		return s, mgshStyleSpec{
			mahoganyRGB:   [3]float32{0.20, 0.10, 0.08},
			mahoganyRough: 0.54,
			stoneRGB:      [3]float32{0.24, 0.22, 0.28},
			brassRGB:      [3]float32{0.84, 0.66, 0.28},
			brassRough:    0.24,
			velvetRGB:     [3]float32{0.28, 0.10, 0.42},
			parchmentRGB:  [3]float32{0.84, 0.76, 0.58},
			leatherRGB:    [3]float32{0.34, 0.16, 0.14},
			leatherAltRGB: [3]float32{0.18, 0.22, 0.36},
			waxRGB:        [3]float32{0.92, 0.88, 0.76},
			glassRGB:      [3]float32{0.76, 0.64, 0.96},
			arcaneRGB:     [3]float32{0.68, 0.30, 1.00},
			arcaneGain:    4.4,
			runeRGB:       [3]float32{0.46, 0.72, 1.00},
			runeGain:      4.0,
			flameRGB:      [3]float32{1.00, 0.68, 0.24},
			flameGain:     5.2,
			skyZenith:     "#100820",
			skyHorizon:    "#2a1644",
			skyGround:     "#140c22",
			fogColor:      "#1c1030",
			keyHex:        "#ffe8c8",
			fillHex:       "#a464ff",
			ambientHex:    "#4a3468",
			keyIntensity:  1.95,
			fillInt:       1.05,
			ambientInt:    0.34,
			iblInt:        0.42,
			fogDensity:    0.0038,
		}, nil
	case MagicshopStyleGildedIvory:
		return s, mgshStyleSpec{
			mahoganyRGB:   [3]float32{0.42, 0.28, 0.18},
			mahoganyRough: 0.48,
			stoneRGB:      [3]float32{0.82, 0.78, 0.70},
			brassRGB:      [3]float32{0.92, 0.76, 0.36},
			brassRough:    0.19,
			velvetRGB:     [3]float32{0.56, 0.14, 0.20},
			parchmentRGB:  [3]float32{0.92, 0.86, 0.72},
			leatherRGB:    [3]float32{0.48, 0.22, 0.16},
			leatherAltRGB: [3]float32{0.20, 0.34, 0.46},
			waxRGB:        [3]float32{0.96, 0.94, 0.86},
			glassRGB:      [3]float32{0.78, 0.90, 1.00},
			arcaneRGB:     [3]float32{0.34, 0.74, 1.00},
			arcaneGain:    4.2,
			runeRGB:       [3]float32{1.00, 0.82, 0.34},
			runeGain:      4.4,
			flameRGB:      [3]float32{1.00, 0.76, 0.32},
			flameGain:     4.8,
			skyZenith:     "#24324c",
			skyHorizon:    "#6e5e54",
			skyGround:     "#3a3028",
			fogColor:      "#5a4e46",
			keyHex:        "#fff4dc",
			fillHex:       "#78b8ff",
			ambientHex:    "#7a6c5e",
			keyIntensity:  2.35,
			fillInt:       0.95,
			ambientInt:    0.46,
			iblInt:        0.58,
			fogDensity:    0.0020,
		}, nil
	case MagicshopStyleEldritchEmerald:
		return s, mgshStyleSpec{
			mahoganyRGB:   [3]float32{0.12, 0.14, 0.12},
			mahoganyRough: 0.60,
			stoneRGB:      [3]float32{0.18, 0.24, 0.22},
			brassRGB:      [3]float32{0.62, 0.66, 0.42},
			brassRough:    0.34,
			velvetRGB:     [3]float32{0.08, 0.28, 0.20},
			parchmentRGB:  [3]float32{0.74, 0.72, 0.56},
			leatherRGB:    [3]float32{0.16, 0.24, 0.18},
			leatherAltRGB: [3]float32{0.26, 0.20, 0.14},
			waxRGB:        [3]float32{0.82, 0.86, 0.74},
			glassRGB:      [3]float32{0.46, 0.92, 0.72},
			arcaneRGB:     [3]float32{0.16, 0.96, 0.52},
			arcaneGain:    4.6,
			runeRGB:       [3]float32{0.34, 1.00, 0.78},
			runeGain:      4.2,
			flameRGB:      [3]float32{0.58, 1.00, 0.46},
			flameGain:     5.0,
			skyZenith:     "#061410",
			skyHorizon:    "#12342a",
			skyGround:     "#081612",
			fogColor:      "#0e261e",
			keyHex:        "#d8ffe8",
			fillHex:       "#24e080",
			ambientHex:    "#24483a",
			keyIntensity:  1.80,
			fillInt:       1.10,
			ambientInt:    0.32,
			iblInt:        0.38,
			fogDensity:    0.0044,
		}, nil
	case MagicshopStyleCrimsonOccult:
		return s, mgshStyleSpec{
			mahoganyRGB:   [3]float32{0.14, 0.06, 0.06},
			mahoganyRough: 0.52,
			stoneRGB:      [3]float32{0.20, 0.16, 0.17},
			brassRGB:      [3]float32{0.78, 0.50, 0.24},
			brassRough:    0.28,
			velvetRGB:     [3]float32{0.48, 0.06, 0.10},
			parchmentRGB:  [3]float32{0.80, 0.68, 0.50},
			leatherRGB:    [3]float32{0.36, 0.08, 0.08},
			leatherAltRGB: [3]float32{0.18, 0.14, 0.14},
			waxRGB:        [3]float32{0.86, 0.78, 0.68},
			glassRGB:      [3]float32{0.88, 0.32, 0.36},
			arcaneRGB:     [3]float32{1.00, 0.18, 0.24},
			arcaneGain:    4.8,
			runeRGB:       [3]float32{1.00, 0.52, 0.16},
			runeGain:      4.4,
			flameRGB:      [3]float32{1.00, 0.56, 0.16},
			flameGain:     5.4,
			skyZenith:     "#160608",
			skyHorizon:    "#3a1216",
			skyGround:     "#18080a",
			fogColor:      "#2a0c10",
			keyHex:        "#ffd8c4",
			fillHex:       "#e8303c",
			ambientHex:    "#502024",
			keyIntensity:  1.75,
			fillInt:       1.12,
			ambientInt:    0.30,
			iblInt:        0.36,
			fogDensity:    0.0046,
		}, nil
	default:
		return "", mgshStyleSpec{}, fmt.Errorf("scene: unsupported magicshop style %q (want one of: %s)", name, strings.Join(MagicshopStyles(), ", "))
	}
}

type mgshResolvedOpts struct {
	preset  string
	style   string
	palette mgshStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims mgshDefaults
	seed    int64
}

func mgshIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func mgshResolveOptions(opts MagicshopOptions) (mgshResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultMagicshopType
	}
	defs, ok := mgshDefaultDims(preset)
	if !ok {
		return mgshResolvedOpts{}, fmt.Errorf("scene: unsupported magicshop type %q (want one of: %s)", opts.Type, strings.Join(MagicshopTypes(), ", "))
	}

	styleName, pal, err := mgshResolveStyle(opts.Style)
	if err != nil {
		return mgshResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !mgshIsPosFinite(w) {
		return mgshResolvedOpts{}, fmt.Errorf("scene: magicshop width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !mgshIsPosFinite(d) {
		return mgshResolvedOpts{}, fmt.Errorf("scene: magicshop depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !mgshIsPosFinite(h) {
		return mgshResolvedOpts{}, fmt.Errorf("scene: magicshop height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultMagicshopSeed
	}

	return mgshResolvedOpts{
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

// mgshRNG is a deterministic xorshift64* PRNG for magic shop prop generation.
type mgshRNG struct {
	state uint64
}

func mgshNewRNG(seed int64) *mgshRNG {
	s := uint64(seed) ^ 0x4d41474943534850
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &mgshRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *mgshRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mgshRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mgshRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// mgshMeshBuilder accumulates geometry for one PBR material slot.
type mgshMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type mgshBuilderSet struct {
	mahogany   mgshMeshBuilder
	stone      mgshMeshBuilder
	brass      mgshMeshBuilder
	velvet     mgshMeshBuilder
	parchment  mgshMeshBuilder
	leather    mgshMeshBuilder
	leatherAlt mgshMeshBuilder
	wax        mgshMeshBuilder
	glass      mgshMeshBuilder
	arcane     mgshMeshBuilder
	runeGlow   mgshMeshBuilder
	flame      mgshMeshBuilder
}

func (bs *mgshBuilderSet) AllBuilders() []*mgshMeshBuilder {
	return []*mgshMeshBuilder{
		&bs.mahogany,
		&bs.stone,
		&bs.brass,
		&bs.velvet,
		&bs.parchment,
		&bs.leather,
		&bs.leatherAlt,
		&bs.wax,
		&bs.glass,
		&bs.arcane,
		&bs.runeGlow,
		&bs.flame,
	}
}

func mgshClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mgshVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mgshVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mgshVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mgshVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mgshVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mgshVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mgshVecNorm(a [3]float64) [3]float64 {
	l := mgshVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mgshToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func mgshRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func mgshPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *mgshMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := mgshVecSub(c, a)
	ac := mgshVecSub(d, a)
	cr := mgshVecCross(ab, ac)
	if mgshVecLen(cr) < 1e-12 {
		return
	}
	n := mgshVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := mgshToVec3(n)
	b.Pos = append(b.Pos, mgshToVec3(a), mgshToVec3(c), mgshToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		mgshPlanarUV(a, n, uvScale),
		mgshPlanarUV(c, n, uvScale),
		mgshPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *mgshMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := mgshVecSub(c, a)
	ad := mgshVecSub(e, a)
	cr := mgshVecCross(ab, ad)
	if mgshVecLen(cr) < 1e-12 {
		cr = mgshVecCross(mgshVecSub(d, c), mgshVecSub(e, c))
		if mgshVecLen(cr) < 1e-12 {
			return
		}
	}
	n := mgshVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := mgshToVec3(n)
	b.Pos = append(b.Pos, mgshToVec3(a), mgshToVec3(c), mgshToVec3(d), mgshToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		mgshPlanarUV(a, n, uvScale),
		mgshPlanarUV(c, n, uvScale),
		mgshPlanarUV(d, n, uvScale),
		mgshPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *mgshMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *mgshMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return mgshVecAdd(center, mgshRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *mgshMeshBuilder) AddBeamBetween(a, c [3]float64, w, h float64) {
	dir := mgshVecSub(c, a)
	length := mgshVecLen(dir)
	if length < 1e-6 {
		return
	}
	fwd := mgshVecScale(dir, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(mgshVecDot(fwd, up)) > 0.96 {
		up = [3]float64{1, 0, 0}
	}
	right := mgshVecNorm(mgshVecCross(fwd, up))
	orthoUp := mgshVecNorm(mgshVecCross(right, fwd))

	hw, hh := w*0.5, h*0.5
	pt := func(base [3]float64, sx, sy float64) [3]float64 {
		return mgshVecAdd(base, mgshVecAdd(mgshVecScale(right, sx), mgshVecScale(orthoUp, sy)))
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

func (b *mgshMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

		n0 := mgshVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := mgshVecNorm([3]float64{c1 * nr, ny, s1 * nr})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		v0 := float32(0)
		v1 := float32(height)

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, mgshToVec3(p00), mgshToVec3(p01), mgshToVec3(p11), mgshToVec3(p10))
			b.Nrm = append(b.Nrm, mgshToVec3(n0), mgshToVec3(n0), mgshToVec3(n1), mgshToVec3(n1))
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

func (b *mgshMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	dir := mgshVecSub(c, a)
	length := mgshVecLen(dir)
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := mgshVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mgshVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mgshVecNorm(mgshVecCross(ref, axis))
	vAxis := mgshVecNorm(mgshVecCross(axis, uAxis))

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
		return mgshVecAdd(base, mgshVecAdd(mgshVecScale(uAxis, r*ca), mgshVecScale(vAxis, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mgshVecAdd(mgshVecScale(uAxis, ca*nr), mgshVecScale(vAxis, sa*nr))
		return mgshVecNorm(mgshVecAdd(radial, mgshVecScale(axis, na)))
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
			b.Pos = append(b.Pos, mgshToVec3(p00), mgshToVec3(p10), mgshToVec3(p11), mgshToVec3(p01))
			b.Nrm = append(b.Nrm, mgshToVec3(n0), mgshToVec3(n1), mgshToVec3(n1), mgshToVec3(n0))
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

func (b *mgshMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return mgshVecNorm([3]float64{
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
				b.Pos = append(b.Pos, mgshToVec3(p00), mgshToVec3(p01), mgshToVec3(p11), mgshToVec3(p10))
				b.Nrm = append(b.Nrm,
					mgshToVec3(nrm(phi0, th0)),
					mgshToVec3(nrm(phi0, th1)),
					mgshToVec3(nrm(phi1, th1)),
					mgshToVec3(nrm(phi1, th0)),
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

func (b *mgshMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := mgshVecAdd(center, mgshRotEuler(lp, rx, ry, rz))
		n := mgshVecNorm(mgshRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, mgshToVec3(p00), mgshToVec3(p01), mgshToVec3(p11), mgshToVec3(p10))
			b.Nrm = append(b.Nrm, mgshToVec3(n00), mgshToVec3(n01), mgshToVec3(n11), mgshToVec3(n10))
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

func (b *mgshMeshBuilder) addCrystal(center [3]float64, radius, halfH float64, sides int, rx, ry, rz float64) {
	if sides < 4 || radius <= 0 || halfH <= 0 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return mgshVecAdd(center, mgshRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
	}
	top := pt(0, halfH, 0)
	bot := pt(0, -halfH, 0)
	upperY := halfH * 0.42
	lowerY := -halfH * 0.48
	for i := range sides {
		a0 := 2.0 * math.Pi * float64(i) / float64(sides)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(sides)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		u0 := pt(radius*c0, upperY, radius*s0)
		u1 := pt(radius*c1, upperY, radius*s1)
		l0 := pt(radius*0.86*c0, lowerY, radius*0.86*s0)
		l1 := pt(radius*0.86*c1, lowerY, radius*0.86*s1)

		b.AddTri(top, u1, u0, 1.0)
		b.AddQuad(l0, u0, u1, l1, 1.0)
		b.AddTri(bot, l0, l1, 1.0)
	}
}

func (b *mgshMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := mgshVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = mgshToVec3(n)
		}
	}
}

func (b *mgshMeshBuilder) InternalAppendFrom(src *mgshMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := mgshVecAdd(offset, mgshRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := mgshVecNorm(mgshRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, mgshToVec3(pr))
		b.Nrm = append(b.Nrm, mgshToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func mgshAppendSet(dst, src *mgshBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func mgshSetBoundsY(bs *mgshBuilderSet) (float64, float64) {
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

// Reusable miniature prop helpers shared across magic shop presets.

func mgshAddCandle(bs *mgshBuilderSet, x, y, z, radius, height float64, withHolder bool) {
	baseY := y
	if withHolder {
		bs.brass.AddCylinder(x, baseY, z, radius*2.1, radius*1.7, 0.018, 10, true, true)
		bs.brass.AddCylinder(x, baseY+0.018, z, radius*1.35, radius*1.25, 0.024, 10, true, true)
		baseY += 0.036
	}
	// Beeswax body with slightly melted crown and drip beads.
	bs.wax.AddCylinder(x, baseY, z, radius, radius*0.92, height, 10, true, true)
	bs.wax.AddCylinder(x+radius*0.68, baseY+height*0.42, z+radius*0.18, radius*0.26, radius*0.16, height*0.50, 6, true, true)
	bs.wax.AddCylinder(x-radius*0.56, baseY+height*0.58, z-radius*0.32, radius*0.22, radius*0.14, height*0.36, 6, true, true)
	// Dark wick and glowing teardrop flame.
	wickY := baseY + height
	bs.mahogany.AddCylinder(x, wickY, z, radius*0.10, radius*0.08, 0.022, 6, true, true)
	bs.flame.AddSphere([3]float64{x, wickY + 0.044, z}, radius*0.55, 0.042, radius*0.55, 6, 8)
}

func mgshAddScroll(bs *mgshBuilderSet, center [3]float64, radius, length, rx, ry, rz float64) {
	half := [3]float64{length * 0.5, 0, 0}
	a := mgshVecAdd(center, mgshRotEuler(mgshVecScale(half, -1), rx, ry, rz))
	c := mgshVecAdd(center, mgshRotEuler(half, rx, ry, rz))
	bs.parchment.AddCylinderBetween(a, c, radius, radius, 10, true, true)
	// Wooden/brass roller finials at both ends.
	endA := mgshVecAdd(center, mgshRotEuler([3]float64{-length*0.5 - 0.028, 0, 0}, rx, ry, rz))
	endC := mgshVecAdd(center, mgshRotEuler([3]float64{length*0.5 + 0.028, 0, 0}, rx, ry, rz))
	bs.brass.AddCylinderBetween(endA, a, radius*0.52, radius*0.52, 8, true, true)
	bs.brass.AddCylinderBetween(c, endC, radius*0.52, radius*0.52, 8, true, true)
	// Velvet ribbon band & wax seal around middle.
	bandA := mgshVecAdd(center, mgshRotEuler([3]float64{-0.016, 0, 0}, rx, ry, rz))
	bandC := mgshVecAdd(center, mgshRotEuler([3]float64{0.016, 0, 0}, rx, ry, rz))
	bs.velvet.AddCylinderBetween(bandA, bandC, radius*1.12, radius*1.12, 10, true, true)
}

func mgshAddOpenGrimoire(bs *mgshBuilderSet, center [3]float64, w, d, tiltX, yaw float64) {
	// Leather spine & angled left/right covers.
	bs.leather.AddOrientedBox(center, [3]float64{0.045, 0.024, d}, tiltX, yaw, 0)
	leftOff := mgshRotEuler([3]float64{-w * 0.25, 0.024, 0}, tiltX, yaw, 0)
	rightOff := mgshRotEuler([3]float64{w * 0.25, 0.024, 0}, tiltX, yaw, 0)
	bs.leather.AddOrientedBox(mgshVecAdd(center, leftOff), [3]float64{w * 0.48, 0.018, d}, tiltX, yaw, -0.14)
	bs.leather.AddOrientedBox(mgshVecAdd(center, rightOff), [3]float64{w * 0.48, 0.018, d}, tiltX, yaw, 0.14)
	// Thick cream parchment page blocks.
	pageL := mgshRotEuler([3]float64{-w * 0.23, 0.044, 0}, tiltX, yaw, 0)
	pageR := mgshRotEuler([3]float64{w * 0.23, 0.044, 0}, tiltX, yaw, 0)
	bs.parchment.AddOrientedBox(mgshVecAdd(center, pageL), [3]float64{w * 0.44, 0.028, d * 0.90}, tiltX, yaw, -0.11)
	bs.parchment.AddOrientedBox(mgshVecAdd(center, pageR), [3]float64{w * 0.44, 0.028, d * 0.90}, tiltX, yaw, 0.11)
	// Glowing arcane sigil on right page & brass corner clasps.
	sigil := mgshRotEuler([3]float64{w * 0.22, 0.062, 0}, tiltX, yaw, 0)
	bs.arcane.AddOrientedBox(mgshVecAdd(center, sigil), [3]float64{w * 0.16, 0.008, d * 0.28}, tiltX, yaw, 0.11)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			corner := mgshRotEuler([3]float64{sx * w * 0.46, 0.050, sz * d * 0.46}, tiltX, yaw, 0)
			bs.brass.AddOrientedBox(mgshVecAdd(center, corner), [3]float64{0.036, 0.024, 0.036}, tiltX, yaw, sx*0.14)
		}
	}
}

func mgshAddPotionVial(bs *mgshBuilderSet, x, y, z, radius, height float64, glowing bool) {
	bodyR := radius
	bodyH := height * 0.56
	bs.glass.AddSphere([3]float64{x, y + bodyR, z}, bodyR, bodyH*0.62, bodyR, 8, 10)
	if glowing {
		bs.arcane.AddSphere([3]float64{x, y + bodyR*0.86, z}, bodyR*0.74, bodyH*0.44, bodyR*0.74, 6, 8)
	} else {
		bs.velvet.AddSphere([3]float64{x, y + bodyR*0.86, z}, bodyR*0.74, bodyH*0.44, bodyR*0.74, 6, 8)
	}
	neckY := y + bodyR + bodyH*0.50
	bs.glass.AddCylinder(x, neckY, z, radius*0.36, radius*0.32, height*0.32, 8, false, true)
	bs.brass.AddTorus([3]float64{x, neckY + height*0.30, z}, radius*0.38, radius*0.09, 10, 5, 0, 0, 0)
	bs.mahogany.AddCylinder(x, neckY+height*0.28, z, radius*0.26, radius*0.30, height*0.16, 8, true, true)
}

func mgshAddRuneRing(bs *mgshBuilderSet, cx, y, cz, radius float64, runeCount int, seedPhase float64) {
	bs.brass.AddTorus([3]float64{cx, y, cz}, radius, 0.016, 28, 6, 0, 0, 0)
	bs.arcane.AddTorus([3]float64{cx, y + 0.004, cz}, radius*0.86, 0.011, 28, 6, 0, 0, 0)
	for i := range runeCount {
		ang := seedPhase + 2.0*math.Pi*float64(i)/float64(runeCount)
		rx := cx + math.Cos(ang)*radius*0.93
		rz := cz + math.Sin(ang)*radius*0.93
		bs.arcane.AddOrientedBox([3]float64{rx, y + 0.006, rz}, [3]float64{0.055, 0.010, 0.022}, 0, -ang, 0)
	}
}

// BuildMagicshop generates a deterministic procedural fantasy magic shop, enchanting table,
// or relic bazaar prop asset aligned flush to y = 0 with clean UVs, outward unit normals,
// tangents, and multi-material PBR slots.
func BuildMagicshop(opts MagicshopOptions) (*scenemodel.Built, MagicshopReport, error) {
	norm, err := mgshResolveOptions(opts)
	if err != nil {
		return nil, MagicshopReport{}, err
	}

	rng := mgshNewRNG(norm.seed)
	var bs mgshBuilderSet

	switch norm.preset {
	case MagicshopTypeEnchantAltar:
		mgshBuildEnchantAltar(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case MagicshopTypeWandDisplay:
		mgshBuildWandDisplay(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case MagicshopTypeCrystalOrbStand:
		mgshBuildCrystalOrbStand(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case MagicshopTypeScrollCounter:
		mgshBuildScrollCounter(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case MagicshopTypeFloatingCandles:
		mgshBuildFloatingCandles(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case MagicshopTypeRunePortal:
		mgshBuildRunePortal(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case MagicshopTypeSpellbookCase:
		mgshBuildSpellbookCase(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case MagicshopTypeArcaneEmporium:
		mgshBuildArcaneEmporium(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := mgshSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type mgshSlot struct {
		name         string
		builder      *mgshMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []mgshSlot{
		{
			name:      "carved_mahogany",
			builder:   &bs.mahogany,
			color:     math3d.Vec4{X: pal.mahoganyRGB[0], Y: pal.mahoganyRGB[1], Z: pal.mahoganyRGB[2], W: 1.0},
			roughness: pal.mahoganyRough,
			metallic:  0.02,
		},
		{
			name:      "carved_stone",
			builder:   &bs.stone,
			color:     math3d.Vec4{X: pal.stoneRGB[0], Y: pal.stoneRGB[1], Z: pal.stoneRGB[2], W: 1.0},
			roughness: 0.82,
			metallic:  0.02,
		},
		{
			name:      "gilded_brass",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: pal.brassRough,
			metallic:  0.94,
		},
		{
			name:      "velvet_cloth",
			builder:   &bs.velvet,
			color:     math3d.Vec4{X: pal.velvetRGB[0], Y: pal.velvetRGB[1], Z: pal.velvetRGB[2], W: 1.0},
			roughness: 0.90,
			metallic:  0.0,
		},
		{
			name:      "aged_parchment",
			builder:   &bs.parchment,
			color:     math3d.Vec4{X: pal.parchmentRGB[0], Y: pal.parchmentRGB[1], Z: pal.parchmentRGB[2], W: 1.0},
			roughness: 0.84,
			metallic:  0.0,
		},
		{
			name:      "grimoire_leather",
			builder:   &bs.leather,
			color:     math3d.Vec4{X: pal.leatherRGB[0], Y: pal.leatherRGB[1], Z: pal.leatherRGB[2], W: 1.0},
			roughness: 0.68,
			metallic:  0.02,
		},
		{
			name:      "leather_accent",
			builder:   &bs.leatherAlt,
			color:     math3d.Vec4{X: pal.leatherAltRGB[0], Y: pal.leatherAltRGB[1], Z: pal.leatherAltRGB[2], W: 1.0},
			roughness: 0.64,
			metallic:  0.04,
		},
		{
			name:      "candle_wax",
			builder:   &bs.wax,
			color:     math3d.Vec4{X: pal.waxRGB[0], Y: pal.waxRGB[1], Z: pal.waxRGB[2], W: 1.0},
			roughness: 0.48,
			metallic:  0.0,
		},
		{
			name:         "crystal_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.36},
			roughness:    0.06,
			metallic:     0.05,
			transmission: 0.78,
			ior:          1.54,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "arcane_crystal",
			builder:   &bs.arcane,
			color:     math3d.Vec4{X: pal.arcaneRGB[0], Y: pal.arcaneRGB[1], Z: pal.arcaneRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.06,
			emissive: math3d.Vec3{
				X: pal.arcaneRGB[0] * pal.arcaneGain,
				Y: pal.arcaneRGB[1] * pal.arcaneGain,
				Z: pal.arcaneRGB[2] * pal.arcaneGain,
			},
		},
		{
			name:        "rune_glow",
			builder:     &bs.runeGlow,
			color:       math3d.Vec4{X: pal.runeRGB[0], Y: pal.runeRGB[1], Z: pal.runeRGB[2], W: 0.72},
			roughness:   0.10,
			metallic:    0.04,
			alphaMode:   render3d.AlphaBlend,
			doubleSided: true,
			emissive: math3d.Vec3{
				X: pal.runeRGB[0] * pal.runeGain,
				Y: pal.runeRGB[1] * pal.runeGain,
				Z: pal.runeRGB[2] * pal.runeGain,
			},
		},
		{
			name:      "candle_flame",
			builder:   &bs.flame,
			color:     math3d.Vec4{X: pal.flameRGB[0], Y: pal.flameRGB[1], Z: pal.flameRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.0,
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
			return nil, MagicshopReport{}, fmt.Errorf("scene: magicshop %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, MagicshopReport{}, fmt.Errorf("scene: magicshop %q produced no geometry", norm.preset)
	}

	nodeName := "magicshop_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MagicshopReport{}, err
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

	report := MagicshopReport{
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
// 1. enchant-altar: octagonal stepped enchanting table with inlaid brass runes,
//    velvet runner, hovering open grimoire, corner crystal pillars & candles
// -----------------------------------------------------------------------------

func mgshBuildEnchantAltar(bs *mgshBuilderSet, w, d, h float64, rng *mgshRNG) {
	baseR := min(w, d) * 0.48

	// Stepped octagonal stone dais with inlaid glowing rune circle.
	bs.stone.AddCylinder(0, 0, 0, baseR, baseR*0.98, 0.14, 8, true, true)
	bs.stone.AddCylinder(0, 0.14, 0, baseR*0.86, baseR*0.84, 0.12, 8, true, true)
	mgshAddRuneRing(bs, 0, 0.265, 0, baseR*0.80, 12, rng.RangeF(0, 0.5))

	// Carved mahogany central altar pedestal with fluted column and brass moldings.
	pedY0 := 0.26
	tableY := h * 0.54
	bs.mahogany.AddCylinder(0, pedY0, 0, baseR*0.44, baseR*0.36, 0.14, 8, true, true)
	bs.brass.AddTorus([3]float64{0, pedY0 + 0.14, 0}, baseR*0.37, 0.022, 16, 6, 0, 0, 0)
	bs.mahogany.AddCylinder(0, pedY0+0.14, 0, baseR*0.30, baseR*0.34, tableY-pedY0-0.28, 8, true, true)
	bs.brass.AddTorus([3]float64{0, tableY - 0.14, 0}, baseR*0.36, 0.022, 16, 6, 0, 0, 0)
	// Octagonal tabletop slab with brass rim and draped velvet cloth.
	bs.mahogany.AddCylinder(0, tableY-0.14, 0, baseR*0.56, baseR*0.64, 0.14, 8, true, true)
	bs.brass.AddTorus([3]float64{0, tableY - 0.01, 0}, baseR*0.64, 0.020, 24, 6, 0, 0, 0)
	bs.velvet.AddBox(-baseR*0.30, tableY, -baseR*0.58, baseR*0.30, tableY+0.022, baseR*0.58)
	// Draped front & back velvet runner tails with gold tassel trim.
	bs.velvet.AddBox(-baseR*0.28, tableY-0.38, baseR*0.56, baseR*0.28, tableY+0.01, baseR*0.61)
	bs.brass.AddBox(-baseR*0.29, tableY-0.41, baseR*0.555, baseR*0.29, tableY-0.38, baseR*0.615)
	bs.velvet.AddBox(-baseR*0.28, tableY-0.38, -baseR*0.61, baseR*0.28, tableY+0.01, -baseR*0.56)
	bs.brass.AddBox(-baseR*0.29, tableY-0.41, -baseR*0.615, baseR*0.29, tableY-0.38, -baseR*0.555)

	// Glowing enchanting matrix inlaid on tabletop.
	mgshAddRuneRing(bs, 0, tableY+0.026, 0, baseR*0.44, 8, rng.RangeF(0, 0.6))

	// Levitating open illuminated grimoire over brass lectern cradle & arcane halo.
	bookY := tableY + 0.28 + rng.RangeF(-0.02, 0.03)
	bs.brass.AddCylinder(0, tableY+0.02, 0, 0.10, 0.06, 0.12, 8, true, true)
	bs.runeGlow.AddTorus([3]float64{0, bookY - 0.07, 0}, 0.26, 0.012, 24, 6, 0, 0, 0)
	mgshAddOpenGrimoire(bs, [3]float64{0, bookY, 0}, 0.56, 0.40, 0.22, rng.RangeF(-0.12, 0.12))

	// 4 carved corner obelisk pillars supporting levitating arcane focusing crystals.
	pillarR := baseR * 0.72
	for i := range 4 {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		px := math.Cos(ang) * pillarR
		pz := math.Sin(ang) * pillarR
		pillarH := tableY + 0.16
		bs.stone.AddCylinder(px, 0.26, pz, 0.12, 0.10, 0.10, 6, true, true)
		bs.mahogany.AddCylinder(px, 0.36, pz, 0.075, 0.062, pillarH-0.48, 6, true, true)
		bs.brass.AddCylinder(px, pillarH-0.12, pz, 0.085, 0.11, 0.12, 6, true, true)
		// Floating arcane crystal above each corner pillar.
		crysY := pillarH + 0.24 + rng.RangeF(-0.03, 0.05)
		bs.arcane.addCrystal([3]float64{px, crysY, pz}, 0.075, 0.19, 6, rng.RangeF(-0.1, 0.1), ang, rng.RangeF(-0.1, 0.1))
		bs.brass.AddTorus([3]float64{px, crysY, pz}, 0.12, 0.008, 16, 5, 0.35, ang, 0.25)
		// Subtle arcane energy filament linking crystal to central grimoire.
		bs.runeGlow.AddCylinderBetween([3]float64{px, crysY, pz}, [3]float64{0, bookY + 0.12, 0}, 0.008, 0.006, 6, false, false)
	}

	// Perimeter beeswax candles and potion reagent vials on the altar rim.
	for i := range 4 {
		ang := float64(i) * math.Pi * 0.5
		cx := math.Cos(ang) * baseR * 0.52
		cz := math.Sin(ang) * baseR * 0.52
		mgshAddCandle(bs, cx, tableY+0.01, cz, 0.028, rng.RangeF(0.14, 0.24), true)
	}
	mgshAddPotionVial(bs, -baseR*0.42, tableY+0.01, baseR*0.20, 0.048, 0.18, true)
	mgshAddPotionVial(bs, baseR*0.42, tableY+0.01, -baseR*0.18, 0.044, 0.16, false)
}

// -----------------------------------------------------------------------------
// 2. wand-display: velvet-lined mahogany & gilded brass wand showcase cabinet
//    with glass vitrine canopy, scalloped racks, and distinct carved wands
// -----------------------------------------------------------------------------

func mgshBuildWandDisplay(bs *mgshBuilderSet, w, d, h float64, rng *mgshRNG) {
	hw, hd := w*0.5, d*0.5
	baseH := h * 0.46

	// Carved plinth base & lower mahogany drawer cabinet.
	bs.mahogany.AddBox(-hw, 0, -hd, hw, 0.10, hd)
	bs.brass.AddBox(-hw-0.01, 0.09, -hd-0.01, hw+0.01, 0.12, hd+0.01)
	bs.mahogany.AddBox(-hw+0.04, 0.12, -hd+0.04, hw-0.04, baseH, hd-0.04)

	// 2x3 bank of apothecary wand-storage drawers on the front face with brass pulls.
	cols := 3
	rows := 2
	innerW := (w - 0.18) / float64(cols)
	innerH := (baseH - 0.22) / float64(rows)
	for r := range rows {
		for c := range cols {
			dx0 := -hw + 0.09 + float64(c)*innerW + 0.02
			dx1 := dx0 + innerW - 0.04
			dy0 := 0.16 + float64(r)*innerH + 0.02
			dy1 := dy0 + innerH - 0.04
			bs.leatherAlt.AddBox(dx0, dy0, hd-0.045, dx1, dy1, hd-0.015)
			bs.brass.AddBox(dx0-0.008, dy0-0.008, hd-0.03, dx1+0.008, dy0+0.012, hd-0.01)
			cx := 0.5 * (dx0 + dx1)
			cy := 0.5 * (dy0 + dy1)
			bs.brass.AddTorus([3]float64{cx, cy, hd + 0.004}, 0.026, 0.007, 10, 5, math.Pi*0.5, 0, 0)
		}
	}

	// Sloped velvet display bed inside glass showcase.
	bs.mahogany.AddBox(-hw-0.02, baseH, -hd-0.02, hw+0.02, baseH+0.05, hd+0.02)
	bs.velvet.AddBox(-hw+0.06, baseH+0.05, -hd+0.08, hw-0.06, baseH+0.08, hd-0.08)

	// 3 stepped velvet display risers & brass wand cradles with 6 unique carved wands.
	tiers := 3
	for t := range tiers {
		tz := -hd*0.48 + float64(t)*hd*0.46
		ty := baseH + 0.08 + float64(tiers-1-t)*0.11
		bs.mahogany.AddBox(-hw+0.10, baseH+0.06, tz-0.11, hw-0.10, ty, tz+0.11)
		bs.velvet.AddBox(-hw+0.11, ty, tz-0.105, hw-0.11, ty+0.022, tz+0.105)

		for side := range 2 {
			wxCenter := -hw*0.46 + float64(side)*hw*0.92
			wandLen := rng.RangeF(0.56, 0.72)
			// Twin brass wand cradles.
			for _, cxOff := range []float64{-wandLen * 0.28, wandLen * 0.28} {
				bs.brass.AddBox(wxCenter+cxOff-0.012, ty+0.02, tz-0.02, wxCenter+cxOff+0.012, ty+0.07, tz+0.02)
			}
			// Tapered carved wand shaft.
			wy := ty + 0.075
			pHandle := [3]float64{wxCenter - wandLen*0.5, wy, tz}
			pTip := [3]float64{wxCenter + wandLen*0.5, wy, tz}
			if (t+side)%2 == 0 {
				bs.mahogany.AddCylinderBetween(pHandle, pTip, 0.018, 0.006, 8, true, true)
			} else {
				bs.leatherAlt.AddCylinderBetween(pHandle, pTip, 0.017, 0.006, 8, true, true)
			}
			// Gilded brass handle grip rings & pommel.
			pGripEnd := [3]float64{wxCenter - wandLen*0.26, wy, tz}
			bs.brass.AddCylinderBetween(pHandle, pGripEnd, 0.021, 0.016, 8, true, true)
			bs.brass.AddSphere(pHandle, 0.023, 0.023, 0.023, 6, 8)
			// Glowing arcane focus crystal embedded at wand tip or mid-collar.
			if (t+side)%3 == 0 {
				bs.arcane.addCrystal(pTip, 0.018, 0.042, 6, 0, 0, math.Pi*0.5)
			} else {
				bs.arcane.AddSphere(pTip, 0.014, 0.014, 0.014, 6, 8)
			}
		}
	}

	// Brass vitrine corner posts, curved top cornice, and translucent glass panes.
	caseTop := h - 0.14
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (hw - 0.04)
			pz := sz * (hd - 0.04)
			bs.brass.AddBox(px-0.022, baseH+0.05, pz-0.022, px+0.022, caseTop, pz+0.022)
		}
	}
	bs.brass.AddBox(-hw+0.02, caseTop-0.03, -hd+0.02, hw-0.02, caseTop+0.02, hd-0.02)
	bs.mahogany.AddBox(-hw-0.01, caseTop+0.02, -hd-0.01, hw+0.01, caseTop+0.08, hd+0.01)
	// Decorative glowing arcane crest finial on top of the vitrine.
	bs.brass.AddTorus([3]float64{0, caseTop + 0.12, 0}, 0.10, 0.014, 16, 6, math.Pi*0.5, 0, 0)
	bs.arcane.addCrystal([3]float64{0, caseTop + 0.12, 0}, 0.036, 0.085, 6, 0, 0, 0)

	// Glass showcase panes (front, back, sides, top).
	bs.glass.AddBox(-hw+0.06, baseH+0.07, hd-0.055, hw-0.06, caseTop-0.03, hd-0.042)
	bs.glass.AddBox(-hw+0.06, baseH+0.07, -hd+0.042, hw-0.06, caseTop-0.03, -hd+0.055)
	bs.glass.AddBox(-hw+0.042, baseH+0.07, -hd+0.06, -hw+0.055, caseTop-0.03, hd-0.06)
	bs.glass.AddBox(hw-0.055, baseH+0.07, -hd+0.06, hw-0.042, caseTop-0.03, hd-0.06)

	// Glowing rune classification plaque on front top rail.
	bs.runeGlow.AddBox(-0.26, caseTop-0.02, hd-0.018, 0.26, caseTop+0.012, hd-0.004)
}

// -----------------------------------------------------------------------------
// 3. crystal-orb-stand: ornate clawed brass & mahogany pedestal cradling a
//    translucent scrying crystal orb with orbiting armillary rings
// -----------------------------------------------------------------------------

func mgshBuildCrystalOrbStand(bs *mgshBuilderSet, w, d, h float64, rng *mgshRNG) {
	baseR := min(w, d) * 0.46

	// Stepped octagonal stone & mahogany plinth with brass rune ring.
	bs.stone.AddCylinder(0, 0, 0, baseR, baseR*0.92, 0.10, 8, true, true)
	bs.mahogany.AddCylinder(0, 0.10, 0, baseR*0.78, baseR*0.66, 0.10, 8, true, true)
	mgshAddRuneRing(bs, 0, 0.205, 0, baseR*0.62, 8, rng.RangeF(0, 0.8))

	// Turned baluster pedestal column with three carved tripod scroll legs.
	bowlY := h * 0.56
	bs.mahogany.AddCylinder(0, 0.20, 0, baseR*0.24, baseR*0.16, bowlY-0.36, 12, true, true)
	bs.brass.AddSphere([3]float64{0, 0.20 + (bowlY-0.36)*0.52, 0}, baseR*0.23, 0.11, baseR*0.23, 8, 12)
	bs.brass.AddTorus([3]float64{0, 0.36, 0}, baseR*0.21, 0.018, 16, 6, 0, 0, 0)
	bs.brass.AddTorus([3]float64{0, bowlY - 0.18, 0}, baseR*0.20, 0.018, 16, 6, 0, 0, 0)

	for i := range 3 {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
		c, s := math.Cos(ang), math.Sin(ang)
		foot := [3]float64{c * baseR * 0.62, 0.14, s * baseR * 0.62}
		knee := [3]float64{c * baseR * 0.36, 0.44, s * baseR * 0.36}
		hip := [3]float64{c * baseR * 0.16, bowlY - 0.24, s * baseR * 0.16}
		bs.mahogany.AddBeamBetween(foot, knee, 0.065, 0.085)
		bs.mahogany.AddBeamBetween(knee, hip, 0.055, 0.075)
		bs.brass.AddSphere(foot, 0.052, 0.042, 0.052, 6, 8)
		// Base candle beside each tripod foot.
		cAng := ang + math.Pi/3.0
		mgshAddCandle(bs, math.Cos(cAng)*baseR*0.58, 0.10, math.Sin(cAng)*baseR*0.58, 0.026, rng.RangeF(0.12, 0.20), true)
	}

	// Ornate velvet-cushioned brass cradle bowl and 4 dragon-claw prongs.
	bs.brass.AddCylinder(0, bowlY-0.14, 0, baseR*0.18, baseR*0.42, 0.14, 16, true, true)
	bs.velvet.AddCylinder(0, bowlY-0.02, 0, baseR*0.36, baseR*0.34, 0.05, 16, true, true)

	orbR := min(w, d) * 0.24
	orbY := bowlY + orbR + 0.06
	for i := range 4 {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		c, s := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{c * baseR * 0.36, bowlY, s * baseR * 0.36}
		p1 := [3]float64{c * (orbR + 0.055), orbY - orbR*0.15, s * (orbR + 0.055)}
		p2 := [3]float64{c * (orbR + 0.015), orbY + orbR*0.28, s * (orbR + 0.015)}
		bs.brass.AddCylinderBetween(p0, p1, 0.024, 0.018, 8, true, true)
		bs.brass.AddCylinderBetween(p1, p2, 0.018, 0.008, 8, true, true)
	}

	// Large translucent crystal scrying orb with luminous arcane nebula core.
	bs.glass.AddSphere([3]float64{0, orbY, 0}, orbR, orbR, orbR, 14, 20)
	bs.arcane.addCrystal([3]float64{0, orbY, 0}, orbR*0.34, orbR*0.46, 6, 0.24, rng.RangeF(0, 1.5), 0.18)
	bs.runeGlow.AddSphere([3]float64{0, orbY, 0}, orbR*0.58, orbR*0.58, orbR*0.58, 10, 14)

	// Orbiting gilded brass armillary rings with tiny crystal focus nodes.
	tiltA := rng.RangeF(0.32, 0.52)
	yawA := rng.RangeF(0, math.Pi)
	bs.brass.AddTorus([3]float64{0, orbY, 0}, orbR*1.36, 0.014, 28, 6, tiltA, yawA, 0.22)
	bs.brass.AddTorus([3]float64{0, orbY, 0}, orbR*1.58, 0.012, 30, 6, -tiltA*0.8, yawA+1.1, -0.35)
	for i := range 3 {
		a := yawA + float64(i)*2.0*math.Pi/3.0
		pLocal := [3]float64{math.Cos(a) * orbR * 1.58, 0, math.Sin(a) * orbR * 1.58}
		pWorld := mgshVecAdd([3]float64{0, orbY, 0}, mgshRotEuler(pLocal, -tiltA*0.8, yawA+1.1, -0.35))
		bs.arcane.AddSphere(pWorld, 0.028, 0.028, 0.028, 6, 8)
	}
}

// -----------------------------------------------------------------------------
// 4. scroll-counter: magic shop merchant counter with carved wainscoting,
//    pigeonhole scroll cubbies, rolled parchment scrolls, brass balance scale,
//    potion vials, and arcane counter lantern
// -----------------------------------------------------------------------------

func mgshBuildScrollCounter(bs *mgshBuilderSet, w, d, h float64, rng *mgshRNG) {
	hw, hd := w*0.5, d*0.5
	deskH := h * 0.58

	// Carved mahogany counter body with recessed front wainscoting panels & brass filigree.
	bs.mahogany.AddBox(-hw, 0, -hd, hw, 0.12, hd)
	bs.mahogany.AddBox(-hw+0.04, 0.12, -hd+0.06, hw-0.04, deskH-0.06, hd-0.06)
	// Front decorative recessed panels and brass pilasters.
	panels := 4
	panW := (w - 0.24) / float64(panels)
	for i := range panels {
		px0 := -hw + 0.12 + float64(i)*panW + 0.04
		px1 := px0 + panW - 0.08
		bs.leatherAlt.AddBox(px0, 0.20, hd-0.07, px1, deskH-0.14, hd-0.03)
		bs.brass.AddBox(px0-0.012, 0.19, hd-0.04, px1+0.012, 0.21, hd-0.018)
		bs.brass.AddBox(px0-0.012, deskH-0.15, hd-0.04, px1+0.012, deskH-0.13, hd-0.018)
		// Glowing arcane emblem diamond in center of each panel.
		cx := 0.5 * (px0 + px1)
		cy := 0.5 * (0.20 + deskH - 0.14)
		bs.arcane.AddOrientedBox([3]float64{cx, cy, hd - 0.018}, [3]float64{0.07, 0.07, 0.016}, 0, 0, math.Pi*0.25)
	}

	// Overhanging counter top with plush velvet merchant runner.
	bs.mahogany.AddBox(-hw-0.05, deskH-0.06, -hd-0.06, hw+0.05, deskH, hd+0.06)
	bs.brass.AddBox(-hw-0.055, deskH-0.02, hd+0.045, hw+0.055, deskH+0.008, hd+0.068)
	bs.velvet.AddBox(-hw*0.42, deskH, -hd*0.72, hw*0.42, deskH+0.016, hd*0.86)

	// Left-side tiered mahogany pigeonhole scroll rack stocked with rolled parchment scrolls.
	rackX0 := -hw + 0.08
	rackX1 := -hw * 0.18
	rackZ0 := -hd + 0.08
	rackZ1 := -hd + 0.44
	rackTop := deskH + 0.54
	bs.mahogany.AddBox(rackX0, deskH, rackZ0, rackX1, rackTop, rackZ0+0.03)
	bs.mahogany.AddBox(rackX0, deskH, rackZ0, rackX0+0.03, rackTop, rackZ1)
	bs.mahogany.AddBox(rackX1-0.03, deskH, rackZ0, rackX1, rackTop, rackZ1)
	bs.mahogany.AddBox(rackX0-0.02, rackTop, rackZ0-0.01, rackX1+0.02, rackTop+0.04, rackZ1+0.02)

	cubCols := 4
	cubRows := 3
	cw := (rackX1 - rackX0 - 0.06) / float64(cubCols)
	ch := (rackTop - deskH) / float64(cubRows)
	for r := range cubRows {
		sy := deskH + float64(r)*ch
		if r > 0 {
			bs.mahogany.AddBox(rackX0+0.03, sy-0.012, rackZ0+0.03, rackX1-0.03, sy+0.012, rackZ1)
		}
		for c := range cubCols {
			sx := rackX0 + 0.03 + float64(c)*cw
			if c > 0 && r == 0 {
				bs.mahogany.AddBox(sx-0.01, deskH, rackZ0+0.03, sx+0.01, rackTop, rackZ1)
			}
			// 2 rolled scrolls tucked inside each cubby, protruding slightly forward.
			for k := range 2 {
				scX := sx + cw*(0.32+0.36*float64(k)) + rng.RangeF(-0.012, 0.012)
				scY := sy + 0.048 + float64(k)*0.032
				scZ := rackZ0 + 0.24 + rng.RangeF(-0.02, 0.04)
				mgshAddScroll(bs, [3]float64{scX, scY, scZ}, 0.022, 0.34, 0, math.Pi*0.5+rng.RangeF(-0.08, 0.08), 0)
			}
		}
	}

	// Centerpiece unfurled parchment scroll & open ledger on velvet runner.
	bs.parchment.AddBox(-0.24, deskH+0.018, -0.08, 0.28, deskH+0.026, 0.32)
	bs.parchment.AddCylinderBetween([3]float64{-0.26, deskH + 0.040, -0.08}, [3]float64{-0.26, deskH + 0.040, 0.32}, 0.024, 0.024, 10, true, true)
	bs.parchment.AddCylinderBetween([3]float64{0.30, deskH + 0.040, -0.08}, [3]float64{0.30, deskH + 0.040, 0.32}, 0.024, 0.024, 10, true, true)
	bs.arcane.AddBox(-0.12, deskH+0.024, 0.04, 0.16, deskH+0.030, 0.20)

	// Right-side brass apothecary balance scale & reagent potion vials.
	scaleX, scaleZ := hw*0.44, 0.02
	bs.brass.AddCylinder(scaleX, deskH, scaleZ, 0.10, 0.07, 0.04, 10, true, true)
	bs.brass.AddCylinder(scaleX, deskH+0.04, scaleZ, 0.018, 0.012, 0.38, 8, true, true)
	bs.brass.AddCylinderBetween([3]float64{scaleX - 0.18, deskH + 0.40, scaleZ}, [3]float64{scaleX + 0.18, deskH + 0.40, scaleZ}, 0.010, 0.010, 8, true, true)
	for _, dir := range []float64{-1, 1} {
		px := scaleX + dir*0.17
		panY := deskH + 0.20 + dir*0.018
		bs.brass.AddCylinderBetween([3]float64{px, deskH + 0.40, scaleZ}, [3]float64{px, panY, scaleZ}, 0.005, 0.005, 6, false, false)
		bs.brass.AddCylinder(px, panY-0.014, scaleZ, 0.045, 0.072, 0.020, 10, true, true)
	}
	bs.arcane.addCrystal([3]float64{scaleX - 0.17, deskH + 0.24, scaleZ}, 0.024, 0.042, 6, 0.2, 0.4, 0.1)

	// Trio of potion vials & brass inkwell on counter.
	mgshAddPotionVial(bs, hw*0.72, deskH, -0.18, 0.046, 0.18, true)
	mgshAddPotionVial(bs, hw*0.80, deskH, -0.02, 0.040, 0.15, false)
	mgshAddPotionVial(bs, hw*0.68, deskH, 0.14, 0.042, 0.16, true)

	// Tall curved brass counter lantern on right corner casting warm arcane light.
	lampX, lampZ := hw-0.18, -hd+0.20
	lampTop := h - 0.10
	bs.brass.AddCylinder(lampX, deskH, lampZ, 0.08, 0.06, 0.05, 10, true, true)
	bs.brass.AddCylinder(lampX, deskH+0.05, lampZ, 0.020, 0.016, lampTop-deskH-0.14, 8, true, true)
	bs.brass.AddBeamBetween([3]float64{lampX, lampTop - 0.09, lampZ}, [3]float64{lampX - 0.22, lampTop, lampZ + 0.14}, 0.022, 0.022)
	lanPos := [3]float64{lampX - 0.22, lampTop - 0.16, lampZ + 0.14}
	bs.brass.AddCylinder(lanPos[0], lanPos[1]+0.09, lanPos[2], 0.085, 0.02, 0.07, 6, true, true)
	bs.brass.AddCylinder(lanPos[0], lanPos[1]-0.08, lanPos[2], 0.04, 0.08, 0.04, 6, true, true)
	bs.glass.AddCylinder(lanPos[0], lanPos[1]-0.04, lanPos[2], 0.068, 0.072, 0.13, 6, false, false)
	bs.flame.AddSphere([3]float64{lanPos[0], lanPos[1] + 0.025, lanPos[2]}, 0.034, 0.046, 0.034, 6, 8)
}

// -----------------------------------------------------------------------------
// 5. floating-candles: enchanted levitating wax candle cluster hovering above
//    a grounded carved stone & gilded brass summoning brazier medallion
// -----------------------------------------------------------------------------

func mgshBuildFloatingCandles(bs *mgshBuilderSet, w, d, h float64, rng *mgshRNG) {
	baseR := min(w, d) * 0.44

	// Grounded circular rune medallion dais & low brass brazier ring so the asset rests flush at y = 0.
	bs.stone.AddCylinder(0, 0, 0, baseR, baseR*0.95, 0.07, 16, true, true)
	bs.mahogany.AddCylinder(0, 0.07, 0, baseR*0.72, baseR*0.68, 0.04, 16, true, true)
	mgshAddRuneRing(bs, 0, 0.115, 0, baseR*0.82, 12, rng.RangeF(0, 0.6))
	// Central miniature brass floor brazier with glowing ember crystal.
	bs.brass.AddCylinder(0, 0.11, 0, 0.18, 0.24, 0.16, 12, true, true)
	bs.arcane.addCrystal([3]float64{0, 0.34, 0}, 0.075, 0.12, 6, 0, 0.3, 0)
	// Four low ground candles around the brazier.
	for i := range 4 {
		ang := float64(i)*math.Pi*0.5 + 0.4
		mgshAddCandle(bs, math.Cos(ang)*baseR*0.56, 0.11, math.Sin(ang)*baseR*0.56, 0.028, rng.RangeF(0.14, 0.22), true)
	}

	// Hovering gilded brass levitation halo rings at mid and upper elevation.
	midY := h * 0.56
	topY := h * 0.78
	bs.brass.AddTorus([3]float64{0, midY, 0}, baseR*0.68, 0.015, 28, 6, 0.06, 0, -0.05)
	bs.runeGlow.AddTorus([3]float64{0, midY, 0}, baseR*0.60, 0.009, 28, 6, 0.06, 0, -0.05)
	bs.brass.AddTorus([3]float64{0, topY, 0}, baseR*0.42, 0.013, 24, 6, -0.05, 0, 0.06)

	// 15 levitating beeswax candles distributed in staggered concentric rings with warm flames.
	candleCount := 15
	for i := range candleCount {
		ang := 2.0*math.Pi*float64(i)/float64(candleCount) + rng.RangeF(-0.12, 0.12)
		ringFactor := 0.26 + 0.62*float64(i%3)/2.0
		rad := baseR * ringFactor * rng.RangeF(0.88, 1.06)
		cx := math.Cos(ang) * rad
		cz := math.Sin(ang) * rad
		cy := h*0.36 + rng.RangeF(0, h*0.48)
		cRad := rng.RangeF(0.026, 0.042)
		cHeight := rng.RangeF(0.18, 0.38)
		mgshAddCandle(bs, cx, cy, cz, cRad, cHeight, i%3 == 0)
		// Subtle glowing levitation ring beneath alternating floating candles.
		if i%2 == 0 {
			bs.runeGlow.AddTorus([3]float64{cx, cy - 0.03, cz}, cRad*1.65, 0.006, 12, 4, 0, 0, 0)
		}
	}

	// Central hero levitating pillar candle at crown.
	mgshAddCandle(bs, 0, topY+0.06, 0, 0.052, 0.36, true)
}

// -----------------------------------------------------------------------------
// 6. rune-portal: monumental carved stone & mahogany arcane archway on a
//    stepped rune dais, flanked by crystal pylons with a glowing portal veil
// -----------------------------------------------------------------------------

func mgshBuildRunePortal(bs *mgshBuilderSet, w, d, h float64, rng *mgshRNG) {
	hw, hd := w*0.5, d*0.5

	// Stepped circular/elliptical stone dais & threshold stairs.
	bs.stone.AddBox(-hw, 0, -hd, hw, 0.16, hd)
	bs.stone.AddBox(-hw+0.18, 0.16, -hd+0.18, hw-0.18, 0.30, hd-0.18)
	mgshAddRuneRing(bs, 0, 0.308, 0.12, min(w, d)*0.40, 12, rng.RangeF(0, 0.5))

	// Twin carved stone & mahogany portal jambs with gilded brass rune inlays.
	archR := w * 0.31
	pillarX := archR + 0.24
	springY := h - archR - 0.36
	if springY < 1.4 {
		springY = 1.4
	}
	for _, sx := range []float64{-1, 1} {
		px := sx * pillarX
		// Stone base & shaft.
		bs.stone.AddBox(px-0.26, 0.30, -0.34, px+0.26, 0.62, 0.34)
		bs.stone.AddBox(px-0.21, 0.62, -0.28, px+0.21, springY, 0.28)
		// Carved mahogany inner trim & brass bands.
		bs.mahogany.AddBox(px-sx*0.22, 0.62, -0.22, px-sx*0.16, springY, 0.22)
		bs.brass.AddBox(px-0.24, 0.60, -0.30, px+0.24, 0.66, 0.30)
		bs.brass.AddBox(px-0.24, springY-0.06, -0.30, px+0.24, springY+0.04, 0.30)

		// Vertical stack of 5 glowing engraved rune tablets on each pillar face.
		for r := range 5 {
			ry := 0.86 + float64(r)*(springY-1.08)/4.0
			bs.arcane.AddBox(px-0.09, ry-0.06, 0.275, px+0.09, ry+0.06, 0.30)
			bs.arcane.AddBox(px-0.09, ry-0.06, -0.30, px+0.09, ry+0.06, -0.275)
		}

		// Flanking miniature crystal pylon brazier outside each jamb.
		pyX := sx * (pillarX + 0.42)
		bs.stone.AddCylinder(pyX, 0.30, 0.22, 0.16, 0.12, 0.78, 6, true, true)
		bs.brass.AddCylinder(pyX, 1.08, 0.22, 0.14, 0.18, 0.10, 6, true, true)
		bs.arcane.addCrystal([3]float64{pyX, 1.38 + rng.RangeF(-0.02, 0.04), 0.22}, 0.095, 0.24, 6, 0, sx*0.5, 0)
	}

	// Semicircular segmented stone arch voussoirs with brass keystone & glowing rune ring.
	segs := 14
	for i := range segs {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		cx := math.Cos(am) * (archR + 0.22)
		cy := springY + math.Sin(am)*(archR+0.22)
		segLen := (archR+0.24)*(a1-a0) + 0.04
		bs.stone.AddOrientedBox([3]float64{cx, cy, 0}, [3]float64{0.42, segLen, 0.54}, 0, 0, am)
		// Glowing rune glyph on alternating voussoirs.
		if i%2 == 1 {
			rx := math.Cos(am) * (archR + 0.22)
			ry := springY + math.Sin(am)*(archR+0.22)
			bs.arcane.AddOrientedBox([3]float64{rx, ry, 0.28}, [3]float64{0.14, 0.09, 0.03}, 0, 0, am)
		}
	}
	// Ornate gilded brass keystone & crown crystal at apex.
	apexY := springY + archR + 0.26
	bs.brass.AddBox(-0.22, apexY-0.18, -0.32, 0.22, apexY+0.20, 0.32)
	bs.arcane.addCrystal([3]float64{0, apexY + 0.28, 0}, 0.10, 0.22, 6, 0, 0, 0)

	// Translucent shimmering arcane portal veil filling the archway opening.
	veilY0 := 0.30
	bs.runeGlow.AddBox(-archR, veilY0, -0.02, archR, springY, 0.02)
	for i := range 10 {
		a0 := math.Pi * float64(i) / 10.0
		a1 := math.Pi * float64(i+1) / 10.0
		pCenter := [3]float64{0, springY, 0}
		p0 := [3]float64{math.Cos(a0) * archR, springY + math.Sin(a0)*archR, 0}
		p1 := [3]float64{math.Cos(a1) * archR, springY + math.Sin(a1)*archR, 0}
		bs.runeGlow.AddTri(pCenter, p0, p1, 1.0)
	}
	// Swirling concentric brass & arcane energy rings suspended in portal center.
	portalMidY := 0.5 * (veilY0 + springY + archR*0.4)
	bs.glass.AddTorus([3]float64{0, portalMidY, 0}, archR*0.62, 0.024, 24, 6, math.Pi*0.5, 0, 0)
	bs.arcane.AddTorus([3]float64{0, portalMidY, 0}, archR*0.42, 0.016, 20, 6, math.Pi*0.5, 0.18, 0)
}

// -----------------------------------------------------------------------------
// 7. spellbook-case: tall gothic-arched mahogany grimoire library bookcase
//    with 5 shelves of leather-bound tomes, rolled scrolls, potion vials & crest
// -----------------------------------------------------------------------------

func mgshBuildSpellbookCase(bs *mgshBuilderSet, w, d, h float64, rng *mgshRNG) {
	hw, hd := w*0.5, d*0.5
	baseH := 0.20
	crownH := 0.24
	caseTop := h - crownH

	// Molded base plinth, solid mahogany back panel, and side pilasters.
	bs.mahogany.AddBox(-hw, 0, -hd, hw, baseH, hd)
	bs.brass.AddBox(-hw-0.01, baseH-0.02, hd-0.02, hw+0.01, baseH+0.01, hd+0.01)
	bs.mahogany.AddBox(-hw+0.04, baseH, -hd, hw-0.04, caseTop, -hd+0.05)
	bs.mahogany.AddBox(-hw, baseH, -hd, -hw+0.10, caseTop, hd)
	bs.mahogany.AddBox(hw-0.10, baseH, -hd, hw, caseTop, hd)
	// Decorative brass corner brackets & gothic cornice crown.
	bs.mahogany.AddBox(-hw-0.05, caseTop, -hd-0.03, hw+0.05, caseTop+0.10, hd+0.06)
	bs.brass.AddBox(-hw-0.04, caseTop+0.09, hd+0.03, hw+0.04, caseTop+0.12, hd+0.065)
	// Central arched pediment with glowing arcane crystal finial.
	bs.mahogany.AddBox(-hw*0.44, caseTop+0.10, -hd*0.5, hw*0.44, h-0.04, hd*0.7)
	bs.brass.AddTorus([3]float64{0, caseTop + 0.15, hd*0.7 + 0.02}, 0.09, 0.014, 16, 5, math.Pi*0.5, 0, 0)
	bs.arcane.addCrystal([3]float64{0, caseTop + 0.15, hd*0.7 + 0.03}, 0.032, 0.070, 6, 0, 0, 0)

	// 5 shelves packed with leather-bound grimoires, scrolls, and glowing potion bottles.
	shelves := 5
	shelfSpan := (caseTop - baseH - 0.06) / float64(shelves)
	innerX0 := -hw + 0.12
	innerX1 := hw - 0.12

	for s := range shelves {
		sy := baseH + float64(s)*shelfSpan
		if s > 0 {
			bs.mahogany.AddBox(innerX0-0.02, sy-0.036, -hd+0.05, innerX1+0.02, sy, hd-0.02)
			bs.brass.AddBox(innerX0-0.02, sy-0.036, hd-0.03, innerX1+0.02, sy-0.012, hd-0.01)
		}

		// Populate shelf with varied grimoires, scrolls, or potion curiosities.
		cursorX := innerX0 + 0.02
		for cursorX < innerX1-0.12 {
			roll := rng.Unit()
			if roll < 0.14 && cursorX+0.24 < innerX1 {
				// Cluster of 2 potion vials & small candle on shelf.
				mgshAddPotionVial(bs, cursorX+0.06, sy, 0.02, 0.042, 0.16, true)
				mgshAddPotionVial(bs, cursorX+0.16, sy, -0.02, 0.038, 0.14, false)
				cursorX += 0.24
				continue
			}
			if roll < 0.26 && cursorX+0.28 < innerX1 {
				// Horizontal stacked scrolls.
				mgshAddScroll(bs, [3]float64{cursorX + 0.13, sy + 0.028, 0.02}, 0.022, 0.22, 0, 0.12, 0)
				mgshAddScroll(bs, [3]float64{cursorX + 0.13, sy + 0.072, 0.0}, 0.020, 0.21, 0, -0.08, 0)
				cursorX += 0.28
				continue
			}

			// Upright or gently leaning leather-bound grimoire.
			bookW := rng.RangeF(0.048, 0.088)
			bookH := shelfSpan * rng.RangeF(0.62, 0.84)
			bookD := (d - 0.18) * rng.RangeF(0.72, 0.94)
			if cursorX+bookW > innerX1-0.02 {
				break
			}
			lean := 0.0
			if rng.Unit() < 0.18 {
				lean = rng.RangeF(-0.14, 0.14)
			}
			bx := cursorX + bookW*0.5
			by := sy + bookH*0.5
			bz := -hd + 0.08 + bookD*0.5
			matChoice := rng.Unit()
			switch {
			case matChoice < 0.45:
				bs.leather.AddOrientedBox([3]float64{bx, by, bz}, [3]float64{bookW, bookH, bookD}, 0, 0, lean)
			case matChoice < 0.82:
				bs.leatherAlt.AddOrientedBox([3]float64{bx, by, bz}, [3]float64{bookW, bookH, bookD}, 0, 0, lean)
			default:
				bs.velvet.AddOrientedBox([3]float64{bx, by, bz}, [3]float64{bookW, bookH, bookD}, 0, 0, lean)
			}
			// Cream parchment page edge & gilded brass spine bands.
			bs.parchment.AddBox(bx-bookW*0.36, sy+0.01, bz-bookD*0.44, bx+bookW*0.36, sy+bookH-0.01, bz+bookD*0.40)
			bs.brass.AddBox(bx-bookW*0.48, sy+bookH*0.24, bz+bookD*0.48, bx+bookW*0.48, sy+bookH*0.29, bz+bookD*0.52)
			bs.brass.AddBox(bx-bookW*0.48, sy+bookH*0.72, bz+bookD*0.48, bx+bookW*0.48, sy+bookH*0.77, bz+bookD*0.52)
			// Occasional glowing rune clasp on grimoire spine.
			if rng.Unit() < 0.20 {
				bs.arcane.AddBox(bx-bookW*0.25, sy+bookH*0.46, bz+bookD*0.50, bx+bookW*0.25, sy+bookH*0.54, bz+bookD*0.53)
			}
			cursorX += bookW + rng.RangeF(0.008, 0.022)
		}
	}

	// Horizontal gilded brass rolling-ladder rail across top front cornice.
	railY := caseTop - 0.06
	bs.brass.AddCylinderBetween([3]float64{-hw + 0.06, railY, hd + 0.05}, [3]float64{hw - 0.06, railY, hd + 0.05}, 0.014, 0.014, 8, true, true)
	bs.brass.AddBox(-hw+0.12, railY-0.012, hd-0.01, -hw+0.15, railY+0.012, hd+0.055)
	bs.brass.AddBox(hw-0.15, railY-0.012, hd-0.01, hw-0.12, railY+0.012, hd+0.055)
}

// -----------------------------------------------------------------------------
// 8. arcane-emporium: assembled fantasy magic shop & relic bazaar vignette
//    combining enchant-altar, wand-display, crystal-orb-stand, scroll-counter,
//    floating-candles, rune-portal, and flanking spellbook-cases
// -----------------------------------------------------------------------------

func mgshBuildArcaneEmporium(bs *mgshBuilderSet, w, d, h float64, rng *mgshRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.16

	// Flagstone & carved mahogany trimmed emporium floor deck with central velvet rug & rune circle.
	bs.stone.AddBox(-hw, 0, -hd, hw, floorH, hd)
	bs.mahogany.AddBox(-hw-0.04, 0, -hd-0.04, hw+0.04, floorH+0.02, -hd+0.14)
	bs.mahogany.AddBox(-hw-0.04, 0, hd-0.14, hw+0.04, floorH+0.02, hd+0.04)
	bs.velvet.AddBox(-2.2, floorH, -1.6, 2.2, floorH+0.018, 2.4)
	bs.brass.AddBox(-2.24, floorH+0.004, -1.64, 2.24, floorH+0.016, 2.44)
	mgshAddRuneRing(bs, 0, floorH+0.024, 0.25, 1.55, 16, rng.RangeF(0, 0.5))

	// Rear stone & mahogany arched shop wall with vertical timber pilasters & overhead beam.
	backZ := -hd + 0.22
	bs.stone.AddBox(-hw+0.10, floorH, backZ-0.14, hw-0.10, h-0.16, backZ+0.10)
	bs.mahogany.AddBox(-hw+0.08, h-0.22, backZ-0.14, hw-0.08, h, backZ+0.70)
	for i := range 5 {
		px := -hw + 0.30 + (w-0.60)*float64(i)/4.0
		bs.mahogany.AddBox(px-0.10, floorH, backZ+0.04, px+0.10, h-0.20, backZ+0.24)
		bs.brass.AddBox(px-0.12, h-0.30, backZ+0.02, px+0.12, h-0.22, backZ+0.26)
	}

	// 1. Rear centerpiece: monumental rune-portal anchored along back wall.
	var portal mgshBuilderSet
	mgshBuildRunePortal(&portal, 3.4, 1.6, 3.6, rng)
	mgshAppendSet(bs, &portal, [3]float64{0, floorH, -hd * 0.62}, 0, 0, 0, 0.92)

	// 2. Flanking left and right tall spellbook-cases against the rear wall.
	var booksL mgshBuilderSet
	mgshBuildSpellbookCase(&booksL, 2.2, 0.72, 2.95, rng)
	mgshAppendSet(bs, &booksL, [3]float64{-hw * 0.62, floorH, -hd * 0.76}, 0, 0.14, 0, 0.95)

	var booksR mgshBuilderSet
	mgshBuildSpellbookCase(&booksR, 2.2, 0.72, 2.95, rng)
	mgshAppendSet(bs, &booksR, [3]float64{hw * 0.62, floorH, -hd * 0.76}, 0, -0.14, 0, 0.95)

	// 3. Centerpiece enchanting altar on the central rune circle.
	var altar mgshBuilderSet
	mgshBuildEnchantAltar(&altar, 2.2, 2.2, 1.95, rng)
	mgshAppendSet(bs, &altar, [3]float64{0, floorH, 0.25}, 0, 0, 0, 0.92)

	// 4. Left-wing wand display showcase angled toward customers.
	var wands mgshBuilderSet
	mgshBuildWandDisplay(&wands, 2.0, 0.95, 1.75, rng)
	mgshAppendSet(bs, &wands, [3]float64{-hw * 0.62, floorH, 0.60}, 0, 0.68, 0, 0.94)

	// 5. Right-wing scrying crystal orb pedestal stand.
	var orb mgshBuilderSet
	mgshBuildCrystalOrbStand(&orb, 1.25, 1.25, 1.85, rng)
	mgshAppendSet(bs, &orb, [3]float64{hw * 0.60, floorH, 0.45}, 0, -0.52, 0, 0.96)

	// 6. Front-right merchant scroll counter welcoming visitors.
	var counter mgshBuilderSet
	mgshBuildScrollCounter(&counter, 2.8, 1.25, 1.75, rng)
	mgshAppendSet(bs, &counter, [3]float64{hw * 0.34, floorH, hd * 0.56}, 0, -0.28, 0, 0.90)

	// 7. Front-left levitating floating-candles cluster illuminating the bazaar entrance.
	var candles mgshBuilderSet
	mgshBuildFloatingCandles(&candles, 2.0, 2.0, 2.8, rng)
	mgshAppendSet(bs, &candles, [3]float64{-hw * 0.44, floorH, hd * 0.52}, 0, 0.22, 0, 0.88)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with arcane emporium lighting
// -----------------------------------------------------------------------------

// BuildMagicshopSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// magic shop or relic bazaar GLB asset under style-matched arcane lighting.
func BuildMagicshopSceneDoc(glbRelPath string, report MagicshopReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(3.0, radius*2.40)

	az := 0.48
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.15, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := mgshLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := mgshResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = mgshResolveStyle(DefaultMagicshopStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillInt
	expVal := float32(1.05)
	fogMaxOp := float32(0.42)

	modelID := "magicshop_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    mgshRoundF32(camX),
			Y:    mgshRoundF32(camY),
			PosZ: mgshRoundF32(camZ),
			RotX: mgshRoundF32(camPitch),
			RotY: mgshRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "sanctum_key",
			Name: "Sanctum Key Light",
			X:    mgshRoundF32(cx - dist*0.65),
			Y:    mgshRoundF32(cy + dist*1.12),
			PosZ: mgshRoundF32(cz + dist*0.62),
			RotX: -0.62,
			RotY: -0.66,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "arcane_fill",
			Name: "Arcane Accent Fill",
			X:    mgshRoundF32(cx + spanX*0.75),
			Y:    mgshRoundF32(max(1.8, spanY*0.85)),
			PosZ: mgshRoundF32(cz - spanZ*0.55),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     mgshRoundF32(max(14.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Magicshop " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Magicshop - " + report.Type,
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

// BuildMagicshopSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated magic shop asset.
func BuildMagicshopSceneYAML(glbRelPath string, report MagicshopReport) ([]byte, error) {
	doc := BuildMagicshopSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate magicshop scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode magicshop scene: %w", err)
	}
	return raw, nil
}

func mgshLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(mgshClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func mgshRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
