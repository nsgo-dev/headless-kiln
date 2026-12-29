package scenesculptgrid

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

// Supported procedural ancient jungle ruin sanctuary prop presets for BuildSanctuary.
const (
	SanctuaryTypeIdolAltar       = "idol-altar"
	SanctuaryTypeMossyStele      = "mossy-stele"
	SanctuaryTypeRuinedArchway   = "ruined-archway"
	SanctuaryTypeBrazierPlinth   = "brazier-plinth"
	SanctuaryTypeOfferingBasin   = "offering-basin"
	SanctuaryTypeTotemPillar     = "totem-pillar"
	SanctuaryTypeSteppedDais     = "stepped-dais"
	SanctuaryTypeJungleSanctuary = "jungle-sanctuary"
)

// Supported material and lighting styles for BuildSanctuary.
const (
	SanctuaryStyleMayanJade   = "mayan-jade"
	SanctuaryStyleAngkorMoss  = "angkor-moss"
	SanctuaryStyleObsidianSun = "obsidian-sun"
	SanctuaryStyleSunkenCoral = "sunken-coral"
)

// Defaults for procedural ancient jungle ruin sanctuary asset generation.
const (
	DefaultSanctuaryType  = SanctuaryTypeIdolAltar
	DefaultSanctuaryStyle = SanctuaryStyleMayanJade
	DefaultSanctuarySeed  = int64(1)
)

// SanctuaryTypes returns all 8 supported sanctuary prop presets in canonical order.
func SanctuaryTypes() []string {
	return []string{
		SanctuaryTypeIdolAltar,
		SanctuaryTypeMossyStele,
		SanctuaryTypeRuinedArchway,
		SanctuaryTypeBrazierPlinth,
		SanctuaryTypeOfferingBasin,
		SanctuaryTypeTotemPillar,
		SanctuaryTypeSteppedDais,
		SanctuaryTypeJungleSanctuary,
	}
}

// SanctuaryStyles returns all 4 supported sanctuary styles in canonical order.
func SanctuaryStyles() []string {
	return []string{
		SanctuaryStyleMayanJade,
		SanctuaryStyleAngkorMoss,
		SanctuaryStyleObsidianSun,
		SanctuaryStyleSunkenCoral,
	}
}

// SanctuaryOptions configures procedural ancient jungle ruin sanctuary prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, clean UVs,
// outward unit normals, tangents, and multi-material PBR slots.
type SanctuaryOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// SanctuaryReport summarizes a generated procedural ancient jungle ruin sanctuary asset.
type SanctuaryReport struct {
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

type snctDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func snctDefaultDims(preset string) (snctDefaults, bool) {
	switch preset {
	case SanctuaryTypeIdolAltar:
		return snctDefaults{Width: 2.8, Depth: 2.2, Height: 2.9}, true
	case SanctuaryTypeMossyStele:
		return snctDefaults{Width: 1.8, Depth: 1.1, Height: 3.4}, true
	case SanctuaryTypeRuinedArchway:
		return snctDefaults{Width: 4.2, Depth: 1.6, Height: 3.8}, true
	case SanctuaryTypeBrazierPlinth:
		return snctDefaults{Width: 1.3, Depth: 1.3, Height: 2.1}, true
	case SanctuaryTypeOfferingBasin:
		return snctDefaults{Width: 2.4, Depth: 2.4, Height: 1.45}, true
	case SanctuaryTypeTotemPillar:
		return snctDefaults{Width: 1.4, Depth: 1.4, Height: 4.2}, true
	case SanctuaryTypeSteppedDais:
		return snctDefaults{Width: 5.6, Depth: 5.6, Height: 1.8}, true
	case SanctuaryTypeJungleSanctuary:
		return snctDefaults{Width: 12.0, Depth: 12.0, Height: 4.8}, true
	default:
		return snctDefaults{}, false
	}
}

type snctStyleSpec struct {
	limestoneRGB   [3]float32
	limestoneRough float32
	basaltRGB      [3]float32
	basaltRough    float32
	mossRGB        [3]float32
	jadeRGB        [3]float32
	jadeRough      float32
	goldRGB        [3]float32
	goldRough      float32
	vineRGB        [3]float32
	waterRGB       [3]float32
	charcoalRGB    [3]float32
	runeRGB        [3]float32
	runeGain       float32
	emberRGB       [3]float32
	emberGain      float32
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

func snctResolveStyle(name string) (string, snctStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultSanctuaryStyle
	}
	switch s {
	case SanctuaryStyleMayanJade:
		return s, snctStyleSpec{
			limestoneRGB:   [3]float32{0.62, 0.58, 0.48},
			limestoneRough: 0.84,
			basaltRGB:      [3]float32{0.20, 0.21, 0.22},
			basaltRough:    0.72,
			mossRGB:        [3]float32{0.18, 0.36, 0.14},
			jadeRGB:        [3]float32{0.10, 0.58, 0.42},
			jadeRough:      0.24,
			goldRGB:        [3]float32{0.78, 0.60, 0.22},
			goldRough:      0.34,
			vineRGB:        [3]float32{0.14, 0.30, 0.11},
			waterRGB:       [3]float32{0.10, 0.48, 0.46},
			charcoalRGB:    [3]float32{0.09, 0.08, 0.08},
			runeRGB:        [3]float32{0.16, 0.96, 0.78},
			runeGain:       3.8,
			emberRGB:       [3]float32{1.00, 0.46, 0.10},
			emberGain:      4.6,
			skyZenith:      "#1a3c34",
			skyHorizon:     "#5e8a72",
			skyGround:      "#1d2c1e",
			fogColor:       "#446b57",
			keyHex:         "#fff0cc",
			fillHex:        "#2cb898",
			ambientHex:     "#3b5446",
			keyIntensity:   2.35,
			fillInt:        0.95,
			ambientInt:     0.38,
			iblInt:         0.52,
			fogDensity:     0.0042,
		}, nil
	case SanctuaryStyleAngkorMoss:
		return s, snctStyleSpec{
			limestoneRGB:   [3]float32{0.46, 0.44, 0.39},
			limestoneRough: 0.88,
			basaltRGB:      [3]float32{0.17, 0.19, 0.18},
			basaltRough:    0.76,
			mossRGB:        [3]float32{0.15, 0.32, 0.11},
			jadeRGB:        [3]float32{0.26, 0.50, 0.38},
			jadeRough:      0.30,
			goldRGB:        [3]float32{0.64, 0.48, 0.20},
			goldRough:      0.42,
			vineRGB:        [3]float32{0.11, 0.24, 0.09},
			waterRGB:       [3]float32{0.12, 0.34, 0.26},
			charcoalRGB:    [3]float32{0.08, 0.08, 0.07},
			runeRGB:        [3]float32{0.96, 0.74, 0.24},
			runeGain:       3.4,
			emberRGB:       [3]float32{0.98, 0.54, 0.14},
			emberGain:      4.2,
			skyZenith:      "#182622",
			skyHorizon:     "#4b6254",
			skyGround:      "#18211a",
			fogColor:       "#3c5245",
			keyHex:         "#e8dfc4",
			fillHex:        "#d89c38",
			ambientHex:     "#344438",
			keyIntensity:   1.95,
			fillInt:        0.88,
			ambientInt:     0.36,
			iblInt:         0.45,
			fogDensity:     0.0054,
		}, nil
	case SanctuaryStyleObsidianSun:
		return s, snctStyleSpec{
			limestoneRGB:   [3]float32{0.28, 0.26, 0.25},
			limestoneRough: 0.80,
			basaltRGB:      [3]float32{0.08, 0.08, 0.10},
			basaltRough:    0.42,
			mossRGB:        [3]float32{0.22, 0.26, 0.10},
			jadeRGB:        [3]float32{0.68, 0.20, 0.12},
			jadeRough:      0.22,
			goldRGB:        [3]float32{0.92, 0.68, 0.18},
			goldRough:      0.26,
			vineRGB:        [3]float32{0.18, 0.21, 0.09},
			waterRGB:       [3]float32{0.14, 0.22, 0.24},
			charcoalRGB:    [3]float32{0.05, 0.04, 0.04},
			runeRGB:        [3]float32{1.00, 0.68, 0.14},
			runeGain:       4.6,
			emberRGB:       [3]float32{1.00, 0.24, 0.08},
			emberGain:      5.2,
			skyZenith:      "#180c0a",
			skyHorizon:     "#5e2c1c",
			skyGround:      "#140b09",
			fogColor:       "#3b1d14",
			keyHex:         "#ffd29c",
			fillHex:        "#f05a1e",
			ambientHex:     "#42241c",
			keyIntensity:   2.20,
			fillInt:        1.15,
			ambientInt:     0.30,
			iblInt:         0.40,
			fogDensity:     0.0046,
		}, nil
	case SanctuaryStyleSunkenCoral:
		return s, snctStyleSpec{
			limestoneRGB:   [3]float32{0.64, 0.66, 0.62},
			limestoneRough: 0.82,
			basaltRGB:      [3]float32{0.16, 0.24, 0.28},
			basaltRough:    0.66,
			mossRGB:        [3]float32{0.14, 0.42, 0.34},
			jadeRGB:        [3]float32{0.16, 0.64, 0.62},
			jadeRough:      0.24,
			goldRGB:        [3]float32{0.56, 0.62, 0.42},
			goldRough:      0.40,
			vineRGB:        [3]float32{0.12, 0.36, 0.30},
			waterRGB:       [3]float32{0.10, 0.56, 0.68},
			charcoalRGB:    [3]float32{0.08, 0.12, 0.14},
			runeRGB:        [3]float32{0.18, 0.88, 1.00},
			runeGain:       4.2,
			emberRGB:       [3]float32{0.34, 0.96, 0.72},
			emberGain:      4.0,
			skyZenith:      "#0c2230",
			skyHorizon:     "#387484",
			skyGround:      "#0e242c",
			fogColor:       "#22505e",
			keyHex:         "#ccf2ff",
			fillHex:        "#22c8d8",
			ambientHex:     "#244854",
			keyIntensity:   2.05,
			fillInt:        1.05,
			ambientInt:     0.36,
			iblInt:         0.48,
			fogDensity:     0.0050,
		}, nil
	default:
		return "", snctStyleSpec{}, fmt.Errorf("scene: unsupported sanctuary style %q (want one of: %s)", name, strings.Join(SanctuaryStyles(), ", "))
	}
}

type snctResolvedOpts struct {
	preset  string
	style   string
	palette snctStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims snctDefaults
	seed    int64
}

func snctIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func snctResolveOptions(opts SanctuaryOptions) (snctResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultSanctuaryType
	}
	defs, ok := snctDefaultDims(preset)
	if !ok {
		return snctResolvedOpts{}, fmt.Errorf("scene: unsupported sanctuary type %q (want one of: %s)", opts.Type, strings.Join(SanctuaryTypes(), ", "))
	}

	styleName, pal, err := snctResolveStyle(opts.Style)
	if err != nil {
		return snctResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !snctIsPosFinite(w) {
		return snctResolvedOpts{}, fmt.Errorf("scene: sanctuary width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !snctIsPosFinite(d) {
		return snctResolvedOpts{}, fmt.Errorf("scene: sanctuary depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !snctIsPosFinite(h) {
		return snctResolvedOpts{}, fmt.Errorf("scene: sanctuary height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultSanctuarySeed
	}

	return snctResolvedOpts{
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

// snctRNG is a deterministic xorshift64* PRNG for sanctuary prop generation.
type snctRNG struct {
	state uint64
}

func snctNewRNG(seed int64) *snctRNG {
	s := uint64(seed) ^ 0x53414e4354554152
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &snctRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *snctRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *snctRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *snctRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// snctMeshBuilder accumulates geometry for one PBR material slot.
type snctMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type snctBuilderSet struct {
	limestone snctMeshBuilder
	basalt    snctMeshBuilder
	moss      snctMeshBuilder
	jade      snctMeshBuilder
	gold      snctMeshBuilder
	vine      snctMeshBuilder
	water     snctMeshBuilder
	charcoal  snctMeshBuilder
	runeGlow  snctMeshBuilder
	emberGlow snctMeshBuilder
}

func (bs *snctBuilderSet) AllBuilders() []*snctMeshBuilder {
	return []*snctMeshBuilder{
		&bs.limestone,
		&bs.basalt,
		&bs.moss,
		&bs.jade,
		&bs.gold,
		&bs.vine,
		&bs.water,
		&bs.charcoal,
		&bs.runeGlow,
		&bs.emberGlow,
	}
}

func snctClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func snctVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func snctVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func snctVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func snctVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func snctVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func snctVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func snctVecNorm(a [3]float64) [3]float64 {
	l := snctVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func snctToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func snctRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func snctPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *snctMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := snctVecSub(c, a)
	ac := snctVecSub(d, a)
	cr := snctVecCross(ab, ac)
	if snctVecLen(cr) < 1e-12 {
		return
	}
	n := snctVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := snctToVec3(n)
	b.Pos = append(b.Pos, snctToVec3(a), snctToVec3(c), snctToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		snctPlanarUV(a, n, uvScale),
		snctPlanarUV(c, n, uvScale),
		snctPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *snctMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := snctVecSub(c, a)
	ad := snctVecSub(e, a)
	cr := snctVecCross(ab, ad)
	if snctVecLen(cr) < 1e-12 {
		cr = snctVecCross(snctVecSub(d, c), snctVecSub(e, c))
		if snctVecLen(cr) < 1e-12 {
			return
		}
	}
	n := snctVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := snctToVec3(n)
	b.Pos = append(b.Pos, snctToVec3(a), snctToVec3(c), snctToVec3(d), snctToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		snctPlanarUV(a, n, uvScale),
		snctPlanarUV(c, n, uvScale),
		snctPlanarUV(d, n, uvScale),
		snctPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *snctMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *snctMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return snctVecAdd(center, snctRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

// addFrustumBox adds a tapered rectangular frustum centered at (cx, cz) from y0 to y1.
func (b *snctMeshBuilder) AddFrustumBox(cx, cz, y0, y1, bw, bd, tw, td float64) {
	if y1-y0 < 1e-6 || bw < 1e-6 || bd < 1e-6 || tw < 1e-6 || td < 1e-6 {
		return
	}
	hbw, hbd := bw*0.5, bd*0.5
	htw, htd := tw*0.5, td*0.5

	b00 := [3]float64{cx - hbw, y0, cz - hbd}
	b10 := [3]float64{cx + hbw, y0, cz - hbd}
	b11 := [3]float64{cx + hbw, y0, cz + hbd}
	b01 := [3]float64{cx - hbw, y0, cz + hbd}

	t00 := [3]float64{cx - htw, y1, cz - htd}
	t10 := [3]float64{cx + htw, y1, cz - htd}
	t11 := [3]float64{cx + htw, y1, cz + htd}
	t01 := [3]float64{cx - htw, y1, cz + htd}

	b.AddQuad(b01, b11, t11, t01, 1.0)
	b.AddQuad(b10, b00, t00, t10, 1.0)
	b.AddQuad(b11, b10, t10, t11, 1.0)
	b.AddQuad(b00, b01, t01, t00, 1.0)
	b.AddQuad(t01, t11, t10, t00, 1.0)
	b.AddQuad(b00, b10, b11, b01, 1.0)
}

// addCylinder adds a vertical cylinder or polygonal prism (e.g. segs=8 for octagonal)
// with outward normals and optional end caps.
func (b *snctMeshBuilder) AddCylinder(cx, y0, y1, cz, rBot, rTop float64, segs int, capBot, capTop bool) {
	if segs < 3 || y1-y0 < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	cBot := [3]float64{cx, y0, cz}
	cTop := [3]float64{cx, y1, cz}
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		b0 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		b1 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		t0 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}
		t1 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}

		if rBot > 1e-6 && rTop > 1e-6 {
			b.AddQuad(b1, b0, t0, t1, 1.0)
		} else if rTop <= 1e-6 {
			b.AddTri(b1, b0, cTop, 1.0)
		} else {
			b.AddTri(cBot, t0, t1, 1.0)
		}
		if capTop && rTop > 1e-6 {
			b.AddTri(cTop, t1, t0, 1.0)
		}
		if capBot && rBot > 1e-6 {
			b.AddTri(cBot, b0, b1, 1.0)
		}
	}
}

// addBowl adds a vertical flaring bowl that is open at the top, with walls and a floor as thick as wall.
func (b *snctMeshBuilder) addBowl(cx, y0, y1, cz, rBot, rTop, wall float64, segs int) {
	b.AddCylinder(cx, y0, y1, cz, rBot, rTop, segs, true, false)
	floorY := y0 + wall
	rFloor := rBot + (rTop-rBot)*wall/(y1-y0) - wall
	rLip := rTop - wall
	center := [3]float64{cx, floorY, cz}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64((i+1)%segs) / float64(segs)
		at := func(r, y, a float64) [3]float64 {
			return [3]float64{cx + r*math.Cos(a), y, cz + r*math.Sin(a)}
		}
		f0, f1 := at(rFloor, floorY, a0), at(rFloor, floorY, a1)
		l0, l1 := at(rLip, y1, a0), at(rLip, y1, a1)
		b.AddTri(center, f1, f0, 1.0)
		b.AddQuad(f0, f1, l1, l0, 1.0)
		b.AddQuad(l0, l1, at(rTop, y1, a1), at(rTop, y1, a0), 1.0)
	}
}

// addCylinderBetween adds a cylinder segment connecting points a and c.
func (b *snctMeshBuilder) AddCylinderBetween(a, c [3]float64, rA, rC float64, segs int, capA, capC bool) {
	axis := snctVecSub(c, a)
	length := snctVecLen(axis)
	if length < 1e-6 || segs < 3 || (rA < 1e-6 && rC < 1e-6) {
		return
	}
	dir := snctVecScale(axis, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(snctVecDot(dir, up)) > 0.96 {
		up = [3]float64{1, 0, 0}
	}
	u := snctVecNorm(snctVecCross(up, dir))
	v := snctVecCross(dir, u)

	ringPt := func(center [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return snctVecAdd(center, snctVecAdd(snctVecScale(u, r*ca), snctVecScale(v, r*sa)))
	}

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		pA0 := ringPt(a, rA, a0)
		pA1 := ringPt(a, rA, a1)
		pC0 := ringPt(c, rC, a0)
		pC1 := ringPt(c, rC, a1)

		if rA > 1e-6 && rC > 1e-6 {
			b.AddQuad(pA0, pA1, pC1, pC0, 1.0)
		} else if rC <= 1e-6 {
			b.AddTri(pA0, pA1, c, 1.0)
		} else {
			b.AddTri(a, pC1, pC0, 1.0)
		}
		if capA && rA > 1e-6 {
			b.AddTri(a, pA1, pA0, 1.0)
		}
		if capC && rC > 1e-6 {
			b.AddTri(c, pC0, pC1, 1.0)
		}
	}
}

// addRing adds a hollow cylindrical stone/gold/rune ring from y0 to y1.
func (b *snctMeshBuilder) AddRing(cx, y0, y1, cz, rIn, rOut float64, segs int) {
	if segs < 4 || y1-y0 < 1e-6 || rOut <= rIn+1e-6 {
		return
	}
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		ob0 := [3]float64{cx + rOut*c0, y0, cz + rOut*s0}
		ob1 := [3]float64{cx + rOut*c1, y0, cz + rOut*s1}
		ot0 := [3]float64{cx + rOut*c0, y1, cz + rOut*s0}
		ot1 := [3]float64{cx + rOut*c1, y1, cz + rOut*s1}

		ib0 := [3]float64{cx + rIn*c0, y0, cz + rIn*s0}
		ib1 := [3]float64{cx + rIn*c1, y0, cz + rIn*s1}
		it0 := [3]float64{cx + rIn*c0, y1, cz + rIn*s0}
		it1 := [3]float64{cx + rIn*c1, y1, cz + rIn*s1}

		// Outer wall, inner wall, top rim, bottom rim.
		b.AddQuad(ob1, ob0, ot0, ot1, 1.0)
		b.AddQuad(ib0, ib1, it1, it0, 1.0)
		b.AddQuad(ot1, ot0, it0, it1, 1.0)
		b.AddQuad(ob0, ob1, ib1, ib0, 1.0)
	}
}

// addSphere adds a low-poly faceted stone orb/flame/moss mound.
func (b *snctMeshBuilder) AddSphere(cx, cy, cz, rx, ry, rz float64, stacks, slices int) {
	if stacks < 2 || slices < 3 {
		return
	}
	pt := func(st, sl int) [3]float64 {
		phi := math.Pi * float64(st) / float64(stacks)
		theta := 2.0 * math.Pi * float64(sl) / float64(slices)
		sp := math.Sin(phi)
		return [3]float64{
			cx + rx*sp*math.Cos(theta),
			cy + ry*math.Cos(phi),
			cz + rz*sp*math.Sin(theta),
		}
	}
	for st := 0; st < stacks; st++ {
		for sl := 0; sl < slices; sl++ {
			p00 := pt(st, sl)
			p01 := pt(st, sl+1)
			p10 := pt(st+1, sl)
			p11 := pt(st+1, sl+1)
			if st == 0 {
				b.AddTri(p00, p11, p10, 1.0)
			} else if st == stacks-1 {
				b.AddTri(p00, p01, p10, 1.0)
			} else {
				b.AddQuad(p00, p01, p11, p10, 1.0)
			}
		}
	}
}

// addMossCluster places organic overlapping damp moss cushions on a surface.
func (b *snctMeshBuilder) addMossCluster(cx, y, cz, spreadX, spreadZ, maxH float64, count int, rng *snctRNG) {
	for i := 0; i < count; i++ {
		ox := cx + rng.RangeF(-spreadX, spreadX)
		oz := cz + rng.RangeF(-spreadZ, spreadZ)
		rx := rng.RangeF(0.08, 0.22)
		rz := rng.RangeF(0.08, 0.22)
		ry := rng.RangeF(maxH*0.45, maxH)
		b.AddSphere(ox, y+ry*0.35, oz, rx, ry, rz, 4, 6)
	}
}

// addHangingVine drapes a multi-segment vine stem with small leaf paddles downward from top.
func (b *snctMeshBuilder) addHangingVine(top [3]float64, drop, swayX, swayZ float64, segs int, rng *snctRNG) {
	if segs < 2 || drop < 0.05 {
		return
	}
	prev := top
	for i := 1; i <= segs; i++ {
		t := float64(i) / float64(segs)
		cur := [3]float64{
			top[0] + swayX*math.Sin(t*math.Pi*1.4) + rng.RangeF(-0.025, 0.025),
			top[1] - drop*t,
			top[2] + swayZ*math.Cos(t*math.Pi*1.1) + rng.RangeF(-0.025, 0.025),
		}
		rA := 0.022 * (1.0 - 0.55*float64(i-1)/float64(segs))
		rC := 0.022 * (1.0 - 0.55*t)
		b.AddCylinderBetween(prev, cur, rA, rC, 5, i == 1, i == segs)

		// Alternating small leaf blades along the hanging vine.
		if i%2 == 1 {
			leafDir := 1.0
			if (i/2)%2 == 1 {
				leafDir = -1.0
			}
			mid := snctVecScale(snctVecAdd(prev, cur), 0.5)
			b.AddOrientedBox(
				[3]float64{mid[0] + leafDir*0.055, mid[1] - 0.015, mid[2] + 0.03},
				[3]float64{0.10, 0.014, 0.055},
				0.28, rng.RangeF(-0.5, 0.5), leafDir*0.42,
			)
		}
		prev = cur
	}
}

func (b *snctMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := snctVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = snctToVec3(n)
		}
	}
}

func (b *snctMeshBuilder) InternalAppendFrom(src *snctMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := snctVecAdd(offset, snctRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := snctVecNorm(snctRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, snctToVec3(pr))
		b.Nrm = append(b.Nrm, snctToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func snctAppendSet(dst, src *snctBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func snctSetBoundsY(bs *snctBuilderSet) (float64, float64) {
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

// BuildSanctuary generates a deterministic procedural ancient jungle ruin sanctuary
// prop asset aligned flush to y = 0 with clean UVs, outward unit normals, tangents,
// and multi-material PBR slots.
func BuildSanctuary(opts SanctuaryOptions) (*scenemodel.Built, SanctuaryReport, error) {
	norm, err := snctResolveOptions(opts)
	if err != nil {
		return nil, SanctuaryReport{}, err
	}

	rng := snctNewRNG(norm.seed)
	var bs snctBuilderSet

	switch norm.preset {
	case SanctuaryTypeIdolAltar:
		snctBuildIdolAltar(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SanctuaryTypeMossyStele:
		snctBuildMossyStele(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SanctuaryTypeRuinedArchway:
		snctBuildRuinedArchway(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SanctuaryTypeBrazierPlinth:
		snctBuildBrazierPlinth(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SanctuaryTypeOfferingBasin:
		snctBuildOfferingBasin(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SanctuaryTypeTotemPillar:
		snctBuildTotemPillar(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SanctuaryTypeSteppedDais:
		snctBuildSteppedDais(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SanctuaryTypeJungleSanctuary:
		snctBuildJungleSanctuary(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := snctSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type snctSlot struct {
		name         string
		builder      *snctMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []snctSlot{
		{
			name:      "carved_limestone",
			builder:   &bs.limestone,
			color:     math3d.Vec4{X: pal.limestoneRGB[0], Y: pal.limestoneRGB[1], Z: pal.limestoneRGB[2], W: 1.0},
			roughness: pal.limestoneRough,
			metallic:  0.02,
		},
		{
			name:      "volcanic_basalt",
			builder:   &bs.basalt,
			color:     math3d.Vec4{X: pal.basaltRGB[0], Y: pal.basaltRGB[1], Z: pal.basaltRGB[2], W: 1.0},
			roughness: pal.basaltRough,
			metallic:  0.08,
		},
		{
			name:      "jungle_moss",
			builder:   &bs.moss,
			color:     math3d.Vec4{X: pal.mossRGB[0], Y: pal.mossRGB[1], Z: pal.mossRGB[2], W: 1.0},
			roughness: 0.92,
			metallic:  0.01,
		},
		{
			name:      "carved_jade",
			builder:   &bs.jade,
			color:     math3d.Vec4{X: pal.jadeRGB[0], Y: pal.jadeRGB[1], Z: pal.jadeRGB[2], W: 1.0},
			roughness: pal.jadeRough,
			metallic:  0.06,
		},
		{
			name:      "oxidized_gold",
			builder:   &bs.gold,
			color:     math3d.Vec4{X: pal.goldRGB[0], Y: pal.goldRGB[1], Z: pal.goldRGB[2], W: 1.0},
			roughness: pal.goldRough,
			metallic:  0.88,
		},
		{
			name:        "hanging_vines",
			builder:     &bs.vine,
			color:       math3d.Vec4{X: pal.vineRGB[0], Y: pal.vineRGB[1], Z: pal.vineRGB[2], W: 1.0},
			roughness:   0.76,
			metallic:    0.02,
			doubleSided: true,
		},
		{
			name:         "ritual_water",
			builder:      &bs.water,
			color:        math3d.Vec4{X: pal.waterRGB[0], Y: pal.waterRGB[1], Z: pal.waterRGB[2], W: 0.56},
			roughness:    0.05,
			metallic:     0.04,
			transmission: 0.78,
			ior:          1.333,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "charred_coals",
			builder:   &bs.charcoal,
			color:     math3d.Vec4{X: pal.charcoalRGB[0], Y: pal.charcoalRGB[1], Z: pal.charcoalRGB[2], W: 1.0},
			roughness: 0.94,
			metallic:  0.02,
		},
		{
			name:      "altar_runes",
			builder:   &bs.runeGlow,
			color:     math3d.Vec4{X: pal.runeRGB[0], Y: pal.runeRGB[1], Z: pal.runeRGB[2], W: 1.0},
			roughness: 0.16,
			metallic:  0.05,
			emissive: math3d.Vec3{
				X: pal.runeRGB[0] * pal.runeGain,
				Y: pal.runeRGB[1] * pal.runeGain,
				Z: pal.runeRGB[2] * pal.runeGain,
			},
		},
		{
			name:      "brazier_embers",
			builder:   &bs.emberGlow,
			color:     math3d.Vec4{X: pal.emberRGB[0], Y: pal.emberRGB[1], Z: pal.emberRGB[2], W: 1.0},
			roughness: 0.18,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.emberRGB[0] * pal.emberGain,
				Y: pal.emberRGB[1] * pal.emberGain,
				Z: pal.emberRGB[2] * pal.emberGain,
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
			return nil, SanctuaryReport{}, fmt.Errorf("scene: sanctuary %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, SanctuaryReport{}, fmt.Errorf("scene: sanctuary %q produced no geometry", norm.preset)
	}

	nodeName := "sanctuary_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, SanctuaryReport{}, err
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

	report := SanctuaryReport{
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
// 1. Idol Altar (idol-altar)
// -----------------------------------------------------------------------------

func snctBuildIdolAltar(bs *snctBuilderSet, w, d, h float64, rng *snctRNG) {
	hw, hd := w*0.5, d*0.5

	// Two-tiered stepped stone altar base with basalt trim.
	bs.limestone.AddFrustumBox(0, 0, 0, 0.24, w, d, w*0.95, d*0.95)
	bs.basalt.AddBox(-hw*0.92, 0.24, -hd*0.92, hw*0.92, 0.34, hd*0.92)
	bs.limestone.AddFrustumBox(0, 0, 0.34, 0.54, w*0.86, d*0.84, w*0.82, d*0.80)

	// Corner stepped buttresses on the lower plinth.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := sx * (hw*0.86 - 0.14)
			bz := sz * (hd*0.84 - 0.14)
			bs.basalt.AddBox(bx-0.14, 0.0, bz-0.14, bx+0.14, 0.58, bz+0.14)
			bs.gold.AddBox(bx-0.11, 0.58, bz-0.11, bx+0.11, 0.63, bz+0.11)
		}
	}

	// Front offering table slab with carved edge molding, jade inlay border, and glowing rune channel.
	tableY0 := 0.54
	tableY1 := 1.06
	bs.limestone.AddBox(-hw*0.66, tableY0, -hd*0.18, hw*0.66, tableY1-0.12, hd*0.68)
	bs.basalt.AddBox(-hw*0.72, tableY1-0.12, -hd*0.22, hw*0.72, tableY1, hd*0.74)
	bs.gold.AddBox(-hw*0.68, tableY1, -hd*0.18, hw*0.68, tableY1+0.035, hd*0.70)
	bs.jade.AddBox(-hw*0.58, tableY1+0.025, -hd*0.08, hw*0.58, tableY1+0.055, hd*0.60)
	bs.limestone.AddBox(-hw*0.48, tableY1+0.045, 0.02, hw*0.48, tableY1+0.075, hd*0.50)

	// Glowing rune glyphs inset along the front altar fascia.
	for i := -2; i <= 2; i++ {
		rx := float64(i) * (hw * 0.22)
		bs.runeGlow.AddBox(rx-0.055, tableY0+0.14, hd*0.67, rx+0.055, tableY0+0.34, hd*0.71)
		bs.jade.AddBox(rx-0.085, tableY0+0.11, hd*0.66, rx+0.085, tableY0+0.37, hd*0.69)
	}

	// Ritual chalice / offering bowl resting on the altar slab with glowing rune pool.
	bs.gold.AddCylinder(0, tableY1+0.075, tableY1+0.18, hd*0.28, 0.14, 0.09, 10, true, true)
	bs.basalt.addBowl(0, tableY1+0.18, tableY1+0.32, hd*0.28, 0.12, 0.24, 0.02, 12)
	bs.gold.AddRing(0, tableY1+0.30, tableY1+0.34, hd*0.28, 0.20, 0.26, 12)
	bs.water.AddCylinder(0, tableY1+0.27, tableY1+0.31, hd*0.28, 0.20, 0.21, 12, false, true)
	bs.runeGlow.AddCylinder(0, tableY1+0.24, tableY1+0.27, hd*0.28, 0.11, 0.11, 10, false, true)

	// Flanking miniature incense braziers on the front altar corners.
	for _, sx := range []float64{-1, 1} {
		ix := sx * hw * 0.56
		iz := hd * 0.44
		bs.basalt.AddCylinder(ix, tableY1+0.035, tableY1+0.18, iz, 0.09, 0.15, 8, true, true)
		bs.gold.AddRing(ix, tableY1+0.17, tableY1+0.20, iz, 0.11, 0.16, 8)
		bs.charcoal.AddSphere(ix, tableY1+0.18, iz, 0.10, 0.05, 0.10, 4, 8)
		bs.emberGlow.AddSphere(ix, tableY1+0.21, iz, 0.065, 0.055, 0.065, 4, 6)
	}

	// Rear tiered throne / idol reredos backdrop.
	idolZ := -hd * 0.36
	bs.limestone.AddBox(-hw*0.62, 0.54, idolZ-0.34, hw*0.62, 1.32, idolZ+0.24)
	bs.basalt.AddBox(-hw*0.54, 1.32, idolZ-0.30, hw*0.54, 1.44, idolZ+0.22)

	// Ancient guardian idol statue (seated monolith with broad shoulders, mask face, terraced headdress).
	// Torso & folded arms.
	bs.limestone.AddFrustumBox(0, idolZ, 1.10, 1.88, 0.92, 0.54, 1.06, 0.58)
	bs.jade.AddBox(-0.22, 1.36, idolZ+0.24, 0.22, 1.66, idolZ+0.32)
	bs.gold.AddBox(-0.26, 1.32, idolZ+0.22, 0.26, 1.70, idolZ+0.28)
	bs.runeGlow.AddBox(-0.11, 1.44, idolZ+0.30, 0.11, 1.58, idolZ+0.35)

	// Shoulder pauldrons and folded forearms.
	for _, sx := range []float64{-1, 1} {
		bs.basalt.AddBox(sx*0.44-0.16, 1.54, idolZ-0.22, sx*0.44+0.16, 1.90, idolZ+0.26)
		bs.gold.AddBox(sx*0.44-0.12, 1.88, idolZ-0.16, sx*0.44+0.12, 1.94, idolZ+0.18)
		bs.limestone.AddBox(sx*0.30-0.14, 1.24, idolZ+0.10, sx*0.30+0.14, 1.56, idolZ+0.36)
	}

	// Carved mask head with brow ridge, cheek flanges, and glowing rune eyes.
	headY0 := 1.90
	headY1 := 2.42
	bs.limestone.AddFrustumBox(0, idolZ+0.02, headY0, headY1, 0.58, 0.48, 0.64, 0.52)
	// Brow ridge & nose bridge.
	bs.basalt.AddBox(-0.34, headY1-0.14, idolZ+0.20, 0.34, headY1-0.04, idolZ+0.34)
	bs.limestone.AddBox(-0.07, headY0+0.14, idolZ+0.24, 0.07, headY1-0.10, idolZ+0.35)
	// Jaw / mouth grill.
	bs.basalt.AddBox(-0.20, headY0+0.05, idolZ+0.24, 0.20, headY0+0.14, idolZ+0.32)
	// Glowing eyes & forehead sigil.
	for _, sx := range []float64{-1, 1} {
		bs.runeGlow.AddBox(sx*0.14-0.06, headY1-0.24, idolZ+0.26, sx*0.14+0.06, headY1-0.15, idolZ+0.33)
		// Jade ear-spools.
		bs.jade.AddCylinder(sx*0.36, headY0+0.16, headY0+0.32, idolZ+0.04, 0.08, 0.08, 8, true, true)
		bs.gold.AddRing(sx*0.36, headY0+0.15, headY0+0.33, idolZ+0.04, 0.05, 0.095, 8)
	}
	bs.runeGlow.AddBox(-0.045, headY1-0.06, idolZ+0.28, 0.045, headY1+0.04, idolZ+0.34)

	// Terraced Mayan/Angkor headdress crown reaching full height.
	bs.gold.AddBox(-0.46, headY1, idolZ-0.22, 0.46, headY1+0.10, idolZ+0.28)
	bs.limestone.AddFrustumBox(0, idolZ-0.02, headY1+0.10, headY1+0.30, 0.88, 0.46, 0.62, 0.36)
	bs.jade.AddBox(-0.24, headY1+0.14, idolZ+0.16, 0.24, headY1+0.28, idolZ+0.24)
	bs.gold.AddFrustumBox(0, idolZ-0.02, headY1+0.30, h, 0.42, 0.28, 0.16, 0.14)
	// Flanking feathered crown plumes.
	for _, sx := range []float64{-1, 1} {
		bs.jade.AddOrientedBox([3]float64{sx * 0.56, headY1 + 0.20, idolZ + 0.02}, [3]float64{0.26, 0.34, 0.09}, 0, 0, -sx*0.34)
		bs.gold.AddOrientedBox([3]float64{sx * 0.64, headY1 + 0.10, idolZ + 0.04}, [3]float64{0.18, 0.24, 0.07}, 0, 0, -sx*0.52)
	}

	// Damp jungle moss blankets and hanging vines draping over the altar flanks.
	bs.moss.addMossCluster(-hw*0.62, 0.54, hd*0.36, 0.26, 0.24, 0.11, 5, rng)
	bs.moss.addMossCluster(hw*0.58, 0.54, -hd*0.32, 0.24, 0.24, 0.12, 5, rng)
	bs.moss.addMossCluster(0, headY1+0.28, idolZ-0.14, 0.32, 0.12, 0.09, 4, rng)
	for i := 0; i < 4; i++ {
		sx := -1.0
		if i%2 == 1 {
			sx = 1.0
		}
		vx := sx * rng.RangeF(hw*0.52, hw*0.74)
		vz := rng.RangeF(-hd*0.44, hd*0.36)
		bs.vine.addHangingVine([3]float64{vx, tableY1 + 0.02, vz}, rng.RangeF(0.42, 0.78), sx*0.08, 0.06, 5, rng)
	}
}

// -----------------------------------------------------------------------------
// 2. Mossy Stele (mossy-stele)
// -----------------------------------------------------------------------------

func snctBuildMossyStele(bs *snctBuilderSet, w, d, h float64, rng *snctRNG) {
	hw, hd := w*0.5, d*0.5

	// Weathered stepped limestone & basalt base pedestal.
	bs.limestone.AddFrustumBox(0, 0, 0, 0.26, w, d, w*0.92, d*0.90)
	bs.basalt.AddBox(-hw*0.86, 0.26, -hd*0.82, hw*0.86, 0.42, hd*0.82)
	bs.limestone.AddFrustumBox(0, 0, 0.42, 0.62, w*0.76, d*0.74, w*0.68, d*0.66)

	// Main monolithic carved stone slab tapering gently upward.
	slabW := w * 0.58
	slabD := d * 0.44
	slabTopY := h - 0.52
	bs.limestone.AddFrustumBox(0, 0, 0.62, slabTopY, slabW, slabD, slabW*0.86, slabD*0.84)

	// Raised side framing pilasters and carved border ribs.
	for _, sx := range []float64{-1, 1} {
		px := sx * (slabW * 0.46)
		bs.basalt.AddBox(px-0.07, 0.62, -slabD*0.48, px+0.07, slabTopY-0.08, slabD*0.48)
		bs.gold.AddBox(px-0.085, 1.38, -slabD*0.50, px+0.085, 1.46, slabD*0.50)
		bs.gold.AddBox(px-0.085, 2.26, -slabD*0.50, px+0.085, 2.34, slabD*0.50)
	}

	// Stepped Mayan arched crest crown at the top of the stele.
	bs.basalt.AddFrustumBox(0, 0, slabTopY, slabTopY+0.14, slabW*0.92, slabD*0.90, slabW*0.80, slabD*0.80)
	bs.limestone.AddFrustumBox(0, 0, slabTopY+0.14, h-0.14, slabW*0.74, slabD*0.76, slabW*0.44, slabD*0.54)
	bs.gold.AddFrustumBox(0, 0, h-0.14, h, slabW*0.36, slabD*0.44, slabW*0.18, slabD*0.26)

	// Carved glyph registers on both front (+Z) and back (-Z) faces.
	for _, sz := range []float64{-1, 1} {
		faceZ := sz * (slabD * 0.46)
		// Upper oxidized gold sun-disc medallion.
		medY := slabTopY - 0.34
		bs.gold.AddOrientedBox([3]float64{0, medY, faceZ}, [3]float64{0.34, 0.34, 0.07}, 0, 0, math.Pi*0.25)
		bs.jade.AddOrientedBox([3]float64{0, medY, faceZ + sz*0.025}, [3]float64{0.20, 0.20, 0.06}, 0, 0, math.Pi*0.25)
		bs.runeGlow.AddBox(-0.06, medY-0.06, faceZ-0.04, 0.06, medY+0.06, faceZ+0.04+sz*0.03)

		// Four horizontal carved glyph rows with jade tablets and glowing runes.
		for row := 0; row < 4; row++ {
			ry := 0.88 + float64(row)*0.38
			bs.basalt.AddBox(-slabW*0.34, ry-0.03, faceZ-0.03, slabW*0.34, ry+0.01, faceZ+0.03)
			for col := -1; col <= 1; col++ {
				gx := float64(col) * (slabW * 0.22)
				bs.jade.AddBox(gx-0.065, ry+0.04, faceZ-0.035, gx+0.065, ry+0.22, faceZ+0.035)
				if (row+col+4)%2 == 0 {
					bs.runeGlow.AddBox(gx-0.035, ry+0.08, faceZ-0.048, gx+0.035, ry+0.18, faceZ+0.048)
				}
			}
		}
	}

	// Fallen weathered stone fragments near the base.
	for i := 0; i < 3; i++ {
		fx := rng.RangeF(-hw*0.78, hw*0.78)
		fz := rng.RangeF(hd*0.38, hd*0.72)
		bs.limestone.AddOrientedBox(
			[3]float64{fx, 0.09, fz},
			[3]float64{rng.RangeF(0.18, 0.30), 0.16, rng.RangeF(0.16, 0.26)},
			rng.RangeF(-0.1, 0.1), rng.RangeF(0, math.Pi), rng.RangeF(-0.1, 0.1),
		)
	}

	// Heavy damp moss capping the crest and pooling at the base, plus clinging vines.
	bs.moss.addMossCluster(0, slabTopY+0.14, 0, slabW*0.36, slabD*0.28, 0.12, 6, rng)
	bs.moss.addMossCluster(-hw*0.48, 0.42, hd*0.32, 0.22, 0.18, 0.12, 5, rng)
	bs.moss.addMossCluster(hw*0.44, 0.26, -hd*0.28, 0.22, 0.20, 0.11, 5, rng)
	for i := 0; i < 4; i++ {
		sx := -1.0
		if i%2 == 1 {
			sx = 1.0
		}
		vx := sx * rng.RangeF(slabW*0.26, slabW*0.48)
		vz := rng.RangeF(-slabD*0.45, slabD*0.45)
		bs.vine.addHangingVine([3]float64{vx, slabTopY + 0.10, vz}, rng.RangeF(0.85, 1.75), sx*0.09, 0.07, 7, rng)
	}
}

// -----------------------------------------------------------------------------
// 3. Ruined Archway (ruined-archway)
// -----------------------------------------------------------------------------

func snctBuildRuinedArchway(bs *snctBuilderSet, w, d, h float64, rng *snctRNG) {
	hw, hd := w*0.5, d*0.5
	pierW := w * 0.22
	pierX := hw - pierW*0.58
	lintelY := h * 0.68

	// Pair of massive stepped limestone & basalt gate piers.
	for _, sx := range []float64{-1, 1} {
		cx := sx * pierX
		// Flared plinth.
		bs.limestone.AddFrustumBox(cx, 0, 0, 0.36, pierW*1.36, d, pierW*1.18, d*0.88)
		bs.basalt.AddBox(cx-pierW*0.58, 0.36, -hd*0.44, cx+pierW*0.58, 0.50, hd*0.44)
		// Main pier shaft with banded stone courses.
		bs.limestone.AddFrustumBox(cx, 0, 0.50, lintelY, pierW*1.04, d*0.76, pierW*0.92, d*0.68)
		for _, bandY := range []float64{1.15, 1.85} {
			bs.basalt.AddBox(cx-pierW*0.52, bandY, -hd*0.38, cx+pierW*0.52, bandY+0.10, hd*0.38)
			bs.jade.AddBox(cx-pierW*0.36, bandY+0.12, -hd*0.40, cx+pierW*0.36, bandY+0.30, hd*0.40)
		}
		// Gold corner plaques and glowing vertical rune strip on inner face.
		bs.gold.AddBox(cx-pierW*0.50, lintelY-0.18, -hd*0.39, cx+pierW*0.50, lintelY-0.06, hd*0.39)
		innerX := cx - sx*(pierW*0.48)
		bs.runeGlow.AddBox(innerX-0.04, 0.85, -0.08, innerX+0.04, lintelY-0.25, 0.08)

		// Corbelled Maya-style stepped arch brackets curving inward.
		for step := 0; step < 3; step++ {
			t := float64(step)
			sy0 := lintelY - 0.52 + t*0.18
			sy1 := sy0 + 0.18
			overhang := (t + 1.0) * 0.16
			xA := cx - sx*(pierW*0.48+overhang)
			xB := cx + sx*(pierW*0.48)
			bs.limestone.AddBox(xA, sy0, -hd*0.34, xB, sy1, hd*0.34)
		}
	}

	// Massive spanning stone lintel beam.
	bs.basalt.AddBox(-hw*0.98, lintelY, -hd*0.44, hw*0.98, lintelY+0.26, hd*0.44)
	bs.limestone.AddBox(-hw*0.94, lintelY+0.26, -hd*0.38, hw*0.94, lintelY+0.58, hd*0.38)
	bs.gold.AddBox(-hw*0.86, lintelY+0.24, -hd*0.42, hw*0.86, lintelY+0.31, hd*0.42)

	// Central carved keystone medallion with glowing rune core on both front and back.
	bs.basalt.AddBox(-0.34, lintelY-0.08, -hd*0.48, 0.34, lintelY+0.64, hd*0.48)
	bs.gold.AddBox(-0.26, lintelY+0.02, -hd*0.50, 0.26, lintelY+0.54, hd*0.50)
	bs.jade.AddBox(-0.18, lintelY+0.10, -hd*0.52, 0.18, lintelY+0.46, hd*0.52)
	bs.runeGlow.AddBox(-0.09, lintelY+0.18, -hd*0.54, 0.09, lintelY+0.38, hd*0.54)

	// Fractured/ruined asymmetric upper pediment courses.
	bs.limestone.AddFrustumBox(-hw*0.32, 0, lintelY+0.58, h-0.22, w*0.42, d*0.64, w*0.28, d*0.50)
	bs.limestone.AddFrustumBox(hw*0.36, 0, lintelY+0.58, h-0.46, w*0.34, d*0.60, w*0.22, d*0.48)
	bs.basalt.AddBox(-hw*0.18, lintelY+0.58, -hd*0.28, hw*0.14, h, hd*0.28)
	bs.gold.AddBox(-hw*0.14, h-0.10, -hd*0.30, hw*0.10, h, hd*0.30)

	// Fallen rubble blocks around the base of the ruined right flank.
	for i := 0; i < 4; i++ {
		rx := hw*0.46 + rng.RangeF(-0.42, 0.42)
		rz := rng.RangeF(-hd*0.60, hd*0.60)
		sz := rng.RangeF(0.22, 0.38)
		bs.limestone.AddOrientedBox(
			[3]float64{rx, sz * 0.42, rz},
			[3]float64{sz, sz * 0.80, sz * 0.90},
			rng.RangeF(-0.18, 0.18), rng.RangeF(0, math.Pi), rng.RangeF(-0.18, 0.18),
		)
	}

	// Lush moss blankets along the lintel and hanging curtain vines draping down from the arch soffit.
	bs.moss.addMossCluster(-hw*0.42, lintelY+0.58, 0, 0.65, 0.28, 0.14, 8, rng)
	bs.moss.addMossCluster(hw*0.42, lintelY+0.58, 0, 0.55, 0.26, 0.14, 7, rng)
	bs.moss.addMossCluster(-pierX, 0.36, hd*0.32, 0.36, 0.22, 0.12, 5, rng)
	bs.moss.addMossCluster(pierX, 0.36, -hd*0.28, 0.34, 0.22, 0.12, 5, rng)

	for i := 0; i < 7; i++ {
		t := float64(i)/6.0*2.0 - 1.0
		vx := t * (hw * 0.72)
		vz := rng.RangeF(-hd*0.36, hd*0.36)
		drop := rng.RangeF(0.65, 1.45)
		if math.Abs(t) < 0.35 {
			drop = rng.RangeF(0.45, 0.95)
		}
		bs.vine.addHangingVine([3]float64{vx, lintelY + 0.04, vz}, drop, rng.RangeF(-0.08, 0.08), rng.RangeF(-0.06, 0.06), 6, rng)
	}
}

// -----------------------------------------------------------------------------
// 4. Brazier Plinth (brazier-plinth)
// -----------------------------------------------------------------------------

func snctBuildBrazierPlinth(bs *snctBuilderSet, w, d, h float64, rng *snctRNG) {
	rBase := min(w, d) * 0.48
	bowlY0 := h * 0.60
	bowlY1 := h * 0.84

	// Stepped octagonal limestone and basalt pedestal.
	bs.limestone.AddCylinder(0, 0, 0.20, 0, rBase, rBase*0.92, 8, true, true)
	bs.basalt.AddCylinder(0, 0.20, 0.34, 0, rBase*0.86, rBase*0.80, 8, true, true)
	bs.limestone.AddCylinder(0, 0.34, bowlY0-0.12, 0, rBase*0.64, rBase*0.52, 8, true, true)

	// Four carved cardinal buttress ribs with glowing vertical rune strips and jade medallions.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ca * rBase * 0.62
		rz := sa * rBase * 0.62
		bs.basalt.AddOrientedBox([3]float64{rx, 0.72, rz}, [3]float64{0.18, 0.88, 0.16}, 0, -ang, 0)
		bs.runeGlow.AddOrientedBox([3]float64{ca * rBase * 0.70, 0.74, sa * rBase * 0.70}, [3]float64{0.05, 0.56, 0.07}, 0, -ang, 0)
		bs.jade.AddOrientedBox([3]float64{ca * rBase * 0.64, bowlY0 - 0.18, sa * rBase * 0.64}, [3]float64{0.10, 0.14, 0.16}, 0, -ang, 0)
	}

	// Oxidized gold collar neck supporting the fire bowl.
	bs.gold.AddCylinder(0, bowlY0-0.12, bowlY0, 0, rBase*0.58, rBase*0.46, 12, true, true)

	// Flared volcanic basalt & oxidized gold fire-bowl cradle.
	bs.basalt.AddCylinder(0, bowlY0, bowlY1, 0, rBase*0.44, rBase*0.90, 12, true, false)
	bs.gold.AddRing(0, bowlY1-0.06, bowlY1+0.03, 0, rBase*0.74, rBase*0.94, 12)
	// Scalloped gold rim prongs around the brazier bowl.
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		px := math.Cos(ang) * rBase * 0.86
		pz := math.Sin(ang) * rBase * 0.86
		bs.gold.AddOrientedBox([3]float64{px, bowlY1 + 0.05, pz}, [3]float64{0.11, 0.16, 0.08}, 0, -ang, -0.28)
	}

	// Bed of dark charred volcanic coals topped with glowing ember core and stylized flame tongues.
	bs.charcoal.AddSphere(0, bowlY1-0.04, 0, rBase*0.72, 0.16, rBase*0.72, 5, 10)
	bs.emberGlow.AddSphere(0, bowlY1+0.04, 0, rBase*0.52, 0.14, rBase*0.52, 5, 10)
	// Central and flanking stylized glowing flame cones.
	bs.emberGlow.AddCylinder(0, bowlY1+0.06, h, 0, rBase*0.28, 0.01, 7, false, false)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + 0.4
		fx := math.Cos(ang) * rBase * 0.24
		fz := math.Sin(ang) * rBase * 0.24
		fh := bowlY1 + rng.RangeF(0.20, 0.34)
		bs.emberGlow.AddCylinder(fx, bowlY1+0.04, fh, fz, rBase*0.14, 0.01, 6, false, false)
	}

	// Damp moss tufts clinging to the base steps.
	bs.moss.addMossCluster(0, 0.20, 0, rBase*0.74, rBase*0.74, 0.10, 6, rng)
	bs.vine.addHangingVine([3]float64{rBase * 0.68, bowlY0 - 0.02, 0.14}, 0.52, 0.05, 0.04, 4, rng)
}

// -----------------------------------------------------------------------------
// 5. Offering Basin (offering-basin)
// -----------------------------------------------------------------------------

func snctBuildOfferingBasin(bs *snctBuilderSet, w, d, h float64, rng *snctRNG) {
	rOuter := min(w, d) * 0.48
	rimY0 := 0.42
	rimY1 := h * 0.86

	// Octagonal stepped limestone & basalt platform.
	bs.limestone.AddCylinder(0, 0, 0.20, 0, rOuter, rOuter*0.95, 8, true, true)
	bs.basalt.AddCylinder(0, 0.20, 0.32, 0, rOuter*0.88, rOuter*0.84, 8, true, true)
	// Basin pedestal stem.
	bs.limestone.AddCylinder(0, 0.32, rimY0+0.14, 0, rOuter*0.56, rOuter*0.64, 8, true, true)

	// Carved wide octagonal basin walls (hollow ring + floor).
	bs.limestone.AddCylinder(0, rimY0+0.10, rimY0+0.26, 0, rOuter*0.64, rOuter*0.86, 12, true, true)
	bs.limestone.AddRing(0, rimY0+0.24, rimY1, 0, rOuter*0.72, rOuter*0.90, 12)
	bs.basalt.AddRing(0, rimY1-0.06, rimY1+0.04, 0, rOuter*0.70, rOuter*0.93, 12)
	bs.gold.AddRing(0, rimY1+0.02, rimY1+0.07, 0, rOuter*0.75, rOuter*0.89, 12)

	// Four cardinal serpent-head/gargoyle spout lugs and jade inlay tablets.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Exterior spout lug.
		bs.basalt.AddOrientedBox([3]float64{ca * rOuter * 0.92, rimY1 - 0.04, sa * rOuter * 0.92}, [3]float64{0.26, 0.22, 0.24}, 0, -ang, 0)
		bs.gold.AddOrientedBox([3]float64{ca * rOuter * 0.96, rimY1 + 0.04, sa * rOuter * 0.96}, [3]float64{0.18, 0.08, 0.16}, 0, -ang, 0)
		bs.jade.AddOrientedBox([3]float64{ca * rOuter * 0.89, rimY0 + 0.44, sa * rOuter * 0.89}, [3]float64{0.08, 0.18, 0.22}, 0, -ang, 0)

		// Diagonal corner basalt bollards on the platform.
		dAng := ang + math.Pi*0.25
		bx := math.Cos(dAng) * rOuter * 0.84
		bz := math.Sin(dAng) * rOuter * 0.84
		bs.basalt.AddCylinder(bx, 0.20, 0.54, bz, 0.11, 0.09, 6, true, true)
		bs.gold.AddCylinder(bx, 0.54, 0.58, bz, 0.095, 0.07, 6, true, true)
	}

	// Submerged glowing rune sigil ring and central lotus pedestal under the water.
	poolFloorY := rimY0 + 0.26
	bs.basalt.AddCylinder(0, poolFloorY, poolFloorY+0.04, 0, rOuter*0.72, rOuter*0.72, 12, false, true)
	bs.runeGlow.AddRing(0, poolFloorY+0.04, poolFloorY+0.07, 0, rOuter*0.36, rOuter*0.44, 12)
	bs.jade.AddCylinder(0, poolFloorY+0.04, rimY1-0.06, 0, 0.20, 0.14, 8, true, true)
	bs.gold.AddCylinder(0, rimY1-0.06, h, 0, 0.16, 0.04, 8, true, true)
	bs.runeGlow.AddSphere(0, h-0.04, 0, 0.08, 0.08, 0.08, 4, 8)

	// Translucent ritual water pool filling the basin.
	waterY := rimY1 - 0.08
	bs.water.AddCylinder(0, waterY-0.04, waterY, 0, rOuter*0.72, rOuter*0.73, 16, false, true)

	// Floating mossy lily pads / stone lotus petals on the water surface.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + 0.55
		lx := math.Cos(ang) * rOuter * 0.46
		lz := math.Sin(ang) * rOuter * 0.46
		bs.moss.AddCylinder(lx, waterY-0.005, waterY+0.015, lz, 0.13, 0.12, 7, false, true)
	}

	// Moss creeping up the damp exterior rim and trailing vines.
	bs.moss.addMossCluster(0, 0.20, rOuter*0.76, 0.36, 0.18, 0.10, 5, rng)
	bs.moss.addMossCluster(-rOuter*0.74, rimY1+0.02, 0, 0.18, 0.26, 0.09, 4, rng)
	for i := 0; i < 3; i++ {
		ang := rng.RangeF(0, 2.0*math.Pi)
		bs.vine.addHangingVine(
			[3]float64{math.Cos(ang) * rOuter * 0.88, rimY1, math.Sin(ang) * rOuter * 0.88},
			rng.RangeF(0.42, 0.72), 0.05, 0.05, 4, rng,
		)
	}
}

// -----------------------------------------------------------------------------
// 6. Totem Pillar (totem-pillar)
// -----------------------------------------------------------------------------

func snctBuildTotemPillar(bs *snctBuilderSet, w, d, h float64, rng *snctRNG) {
	hw, hd := w*0.5, d*0.5

	// Square stepped stone & basalt plinth.
	bs.limestone.AddFrustumBox(0, 0, 0, 0.28, w, d, w*0.90, d*0.90)
	bs.basalt.AddBox(-hw*0.82, 0.28, -hd*0.82, hw*0.82, 0.46, hd*0.82)
	bs.limestone.AddFrustumBox(0, 0, 0.46, 0.64, w*0.74, d*0.74, w*0.66, d*0.66)

	// Three stacked carved guardian face tiers rising up the totem shaft.
	shaftBase := 0.64
	tierH := (h - 1.24) / 3.0
	for tier := 0; tier < 3; tier++ {
		y0 := shaftBase + float64(tier)*tierH
		y1 := y0 + tierH
		tScale := 1.0 - float64(tier)*0.07
		tw := w * 0.56 * tScale
		td := d * 0.56 * tScale

		// Tier core block and separating basalt/gold band.
		bs.limestone.AddFrustumBox(0, 0, y0, y1-0.08, tw, td, tw*0.95, td*0.95)
		bs.basalt.AddBox(-tw*0.54, y1-0.08, -td*0.54, tw*0.54, y1, td*0.54)
		bs.gold.AddBox(-tw*0.56, y1-0.05, -td*0.56, tw*0.56, y1-0.01, td*0.56)

		// Protruding guardian face features on front (+Z) and back (-Z).
		for _, sz := range []float64{-1, 1} {
			fz := sz * (td * 0.50)
			// Brow ridge.
			bs.basalt.AddBox(-tw*0.46, y0+tierH*0.62, fz-0.06, tw*0.46, y0+tierH*0.76, fz+0.06+sz*0.06)
			// Nose ridge.
			bs.limestone.AddBox(-0.06, y0+tierH*0.30, fz-0.04, 0.06, y0+tierH*0.64, fz+0.04+sz*0.08)
			// Jaw / fangs bar.
			bs.basalt.AddBox(-tw*0.34, y0+tierH*0.12, fz-0.05, tw*0.34, y0+tierH*0.24, fz+0.05+sz*0.05)
			// Glowing rune eyes.
			for _, sx := range []float64{-1, 1} {
				bs.runeGlow.AddBox(sx*tw*0.22-0.055, y0+tierH*0.48, fz-0.04, sx*tw*0.22+0.055, y0+tierH*0.59, fz+0.04+sz*0.04)
			}
		}

		// Side cheek flanges & jade ear ornaments.
		for _, sx := range []float64{-1, 1} {
			fx := sx * (tw*0.50 + 0.08)
			bs.jade.AddOrientedBox([3]float64{fx, y0 + tierH*0.46, 0}, [3]float64{0.12, tierH * 0.42, td * 0.52}, 0, 0, sx*0.14)
			bs.gold.AddBox(fx-0.05, y0+tierH*0.66, -td*0.22, fx+0.05, y0+tierH*0.74, td*0.22)
		}
	}

	// Stepped capital and radiant sun-crest crown at top.
	topY := shaftBase + 3.0*tierH
	bs.basalt.AddFrustumBox(0, 0, topY, topY+0.18, w*0.54, d*0.54, w*0.68, d*0.68)
	bs.limestone.AddFrustumBox(0, 0, topY+0.18, h-0.18, w*0.62, d*0.54, w*0.34, d*0.34)
	bs.gold.AddFrustumBox(0, 0, h-0.18, h, w*0.30, d*0.30, 0.12, 0.12)
	// Radiant gold crest fins.
	for _, sx := range []float64{-1, 1} {
		bs.gold.AddOrientedBox([3]float64{sx * 0.40, topY + 0.30, 0}, [3]float64{0.26, 0.34, 0.08}, 0, 0, -sx*0.44)
	}

	// Moss ledges and hanging vines draping down the totem.
	bs.moss.addMossCluster(0, topY+0.18, 0, w*0.28, d*0.26, 0.11, 5, rng)
	bs.moss.addMossCluster(-hw*0.52, 0.28, hd*0.48, 0.20, 0.20, 0.10, 4, rng)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + 0.35
		vx := math.Cos(ang) * w * 0.30
		vz := math.Sin(ang) * d * 0.30
		bs.vine.addHangingVine([3]float64{vx, topY + 0.12, vz}, rng.RangeF(0.9, 1.9), math.Cos(ang)*0.07, math.Sin(ang)*0.07, 7, rng)
	}
}

// -----------------------------------------------------------------------------
// 7. Stepped Dais (stepped-dais)
// -----------------------------------------------------------------------------

func snctBuildSteppedDais(bs *snctBuilderSet, w, d, h float64, rng *snctRNG) {
	// Three-tier truncated pyramid/dais in weathered limestone with basalt cornice trims.
	tiers := 3
	tierH := h / float64(tiers)
	for t := 0; t < tiers; t++ {
		y0 := float64(t) * tierH
		y1 := y0 + tierH
		f0 := 1.0 - float64(t)*0.16
		f1 := f0 - 0.06
		bs.limestone.AddFrustumBox(0, 0, y0, y1-0.08, w*f0, d*f0, w*f1, d*f1)
		bs.basalt.AddBox(-w*f1*0.505, y1-0.08, -d*f1*0.505, w*f1*0.505, y1, d*f1*0.505)
	}

	// Four cardinal ceremonial staircases with stepped balustrades (alfardas).
	stairW := min(w, d) * 0.26
	steps := 7
	stepH := h / float64(steps)
	for side := 0; side < 4; side++ {
		ang := float64(side) * math.Pi * 0.5
		// Each staircase rises along local +Z from outer edge toward center.
		outerR := w * 0.52
		if side%2 == 0 {
			outerR = d * 0.52
		}
		innerR := outerR * 0.62
		run := outerR - innerR

		var stair snctBuilderSet
		for s := 0; s < steps; s++ {
			t0 := float64(s) / float64(steps)
			zFront := outerR - t0*run
			zBack := innerR
			sy := float64(s+1) * stepH
			stair.limestone.AddBox(-stairW*0.5, float64(s)*stepH, zBack, stairW*0.5, sy, zFront)
		}
		// Flanking balustrades terminating in carved gold-capped serpent blocks.
		for _, bx := range []float64{-1, 1} {
			cx := bx * (stairW*0.5 + 0.14)
			stair.basalt.AddOrientedBox(
				[3]float64{cx, h * 0.52, 0.5 * (outerR + innerR)},
				[3]float64{0.26, 0.34, math.Hypot(run, h)},
				math.Atan2(h, run), 0, 0,
			)
			// Terminal block at bottom of balustrade.
			stair.limestone.AddBox(cx-0.16, 0, outerR-0.14, cx+0.16, 0.44, outerR+0.18)
			stair.gold.AddBox(cx-0.12, 0.44, outerR-0.10, cx+0.12, 0.52, outerR+0.14)
			stair.jade.AddBox(cx-0.08, 0.16, outerR+0.16, cx+0.08, 0.34, outerR+0.22)
		}
		snctAppendSet(bs, &stair, [3]float64{0, 0, 0}, 0, ang, 0, 1.0)
	}

	// Upper ritual platform with recessed basalt paving, circular inlaid jade & glowing rune sanctuary circle.
	topW := w * 0.60
	topD := d * 0.60
	circleR := min(topW, topD) * 0.36
	bs.basalt.AddBox(-topW*0.48, h-0.02, -topD*0.48, topW*0.48, h+0.02, topD*0.48)
	bs.jade.AddRing(0, h+0.01, h+0.045, 0, circleR*0.76, circleR, 16)
	bs.gold.AddRing(0, h+0.02, h+0.055, 0, circleR*0.64, circleR*0.74, 16)
	bs.runeGlow.AddRing(0, h+0.025, h+0.06, 0, circleR*0.48, circleR*0.58, 16)
	bs.runeGlow.AddCylinder(0, h+0.02, h+0.055, 0, circleR*0.18, circleR*0.18, 12, false, true)

	// Four corner mini-braziers on the upper platform corners.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := sx * topW * 0.42
			bz := sz * topD * 0.42
			bs.basalt.AddCylinder(bx, h, h+0.28, bz, 0.18, 0.24, 8, true, true)
			bs.gold.AddRing(bx, h+0.26, h+0.31, bz, 0.18, 0.26, 8)
			bs.charcoal.AddSphere(bx, h+0.28, bz, 0.17, 0.07, 0.17, 4, 8)
			bs.emberGlow.AddSphere(bx, h+0.33, bz, 0.11, 0.09, 0.11, 4, 6)
		}
	}

	// Scattered moss tufts & short trailing vines along the stepped risers.
	for i := 0; i < 8; i++ {
		ang := float64(i)*math.Pi*0.25 + 0.2
		tier := i % 2
		r := min(w, d) * (0.44 - float64(tier)*0.08)
		my := float64(tier+1) * tierH
		bs.moss.addMossCluster(math.Cos(ang)*r, my, math.Sin(ang)*r, 0.28, 0.28, 0.10, 4, rng)
	}
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + 0.78
		r := min(w, d) * 0.36
		bs.vine.addHangingVine([3]float64{math.Cos(ang) * r, h, math.Sin(ang) * r}, 0.56, 0.06, 0.06, 4, rng)
	}
}

// -----------------------------------------------------------------------------
// 8. Jungle Sanctuary (jungle-sanctuary) — assembled diorama scene
// -----------------------------------------------------------------------------

func snctBuildJungleSanctuary(bs *snctBuilderSet, w, d, h float64, rng *snctRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.22

	// Mossy weathered flagstone sanctuary courtyard slab.
	bs.limestone.AddBox(-hw, 0, -hd, hw, floorH, hd)
	bs.basalt.AddBox(-hw*0.94, floorH, -hd*0.94, hw*0.94, floorH+0.03, hd*0.94)

	// Shallow flooded ritual water channels flanking the central ceremonial approach.
	for _, sx := range []float64{-1, 1} {
		cx := sx * hw * 0.44
		bs.basalt.AddBox(cx-0.46, floorH, -hd*0.72, cx+0.46, floorH+0.06, hd*0.72)
		bs.water.AddBox(cx-0.38, floorH+0.03, -hd*0.68, cx+0.38, floorH+0.075, hd*0.68)
		bs.runeGlow.AddBox(cx-0.06, floorH+0.025, -hd*0.64, cx+0.06, floorH+0.04, hd*0.64)
	}

	// Broken peripheral ancient sanctuary walls along the rear and sides.
	bs.limestone.AddBox(-hw*0.92, floorH, -hd*0.92, hw*0.92, floorH+1.25, -hd*0.80)
	bs.basalt.AddBox(-hw*0.94, floorH+1.25, -hd*0.93, hw*0.94, floorH+1.38, -hd*0.79)
	for _, sx := range []float64{-1, 1} {
		wx0 := sx*hw*0.92 - 0.34
		wx1 := sx*hw*0.92 + 0.34
		if sx < 0 {
			wx0, wx1 = -hw*0.92, -hw*0.80
		} else {
			wx0, wx1 = hw*0.80, hw*0.92
		}
		bs.limestone.AddBox(wx0, floorH, -hd*0.82, wx1, floorH+1.10, -hd*0.10)
		bs.limestone.AddBox(wx0, floorH, hd*0.24, wx1, floorH+0.78, hd*0.78)
		bs.moss.addMossCluster(0.5*(wx0+wx1), floorH+1.10, -hd*0.46, 0.24, 0.90, 0.14, 7, rng)
	}
	bs.moss.addMossCluster(0, floorH+1.38, -hd*0.86, hw*0.72, 0.24, 0.16, 10, rng)

	// 1. Central stepped dais anchor.
	var dais snctBuilderSet
	daisH := 1.45
	snctBuildSteppedDais(&dais, 4.8, 4.8, daisH, rng)
	snctAppendSet(bs, &dais, [3]float64{0, floorH, -0.85}, 0, 0, 0, 1.0)

	// 2. Hero idol altar perched atop the stepped dais.
	var altar snctBuilderSet
	snctBuildIdolAltar(&altar, 2.5, 2.0, 2.75, rng)
	snctAppendSet(bs, &altar, [3]float64{0, floorH + daisH, -1.05}, 0, 0, 0, 0.96)

	// 3. Front ruined ceremonial archway framing the southern entrance (+Z).
	var arch snctBuilderSet
	snctBuildRuinedArchway(&arch, 4.2, 1.5, 3.8, rng)
	snctAppendSet(bs, &arch, [3]float64{0, floorH, hd * 0.72}, 0, 0, 0, 1.0)

	// 4. Offering basin in the forecourt between archway and dais.
	var basin snctBuilderSet
	snctBuildOfferingBasin(&basin, 2.1, 2.1, 1.30, rng)
	snctAppendSet(bs, &basin, [3]float64{0, floorH, hd * 0.34}, 0, 0, 0, 0.92)

	// 5. Flanking pair of mossy stelae along the west and east sides.
	for _, sx := range []float64{-1, 1} {
		var stele snctBuilderSet
		snctBuildMossyStele(&stele, 1.6, 1.0, 3.1, rng)
		rotY := math.Pi * 0.5
		if sx > 0 {
			rotY = -math.Pi * 0.5
		}
		snctAppendSet(bs, &stele, [3]float64{sx * hw * 0.66, floorH, 0.40}, 0, rotY, 0, 0.94)
	}

	// 6. Pair of tall totem pillars framing the rear sanctuary apse.
	for _, sx := range []float64{-1, 1} {
		var totem snctBuilderSet
		snctBuildTotemPillar(&totem, 1.35, 1.35, min(h-floorH, 4.35), rng)
		snctAppendSet(bs, &totem, [3]float64{sx * hw * 0.58, floorH, -hd * 0.58}, 0, 0, 0, 0.98)
	}

	// 7. Four brazier plinths illuminating the courtyard corners.
	brazierCoords := [][2]float64{
		{-hw * 0.56, hd * 0.54},
		{hw * 0.56, hd * 0.54},
		{-hw * 0.66, -hd * 0.24},
		{hw * 0.66, -hd * 0.24},
	}
	for _, c := range brazierCoords {
		var brazier snctBuilderSet
		snctBuildBrazierPlinth(&brazier, 1.2, 1.2, 1.95, rng)
		snctAppendSet(bs, &brazier, [3]float64{c[0], floorH, c[1]}, 0, 0, 0, 0.94)
	}

	// Scattered courtyard moss mounds and fallen weathered ruin blocks.
	for i := 0; i < 10; i++ {
		fx := rng.RangeF(-hw*0.82, hw*0.82)
		fz := rng.RangeF(-hd*0.82, hd*0.82)
		if math.Abs(fx) < 2.2 && math.Abs(fz) < 2.6 {
			continue
		}
		bs.moss.addMossCluster(fx, floorH+0.02, fz, 0.34, 0.34, 0.12, 3, rng)
	}
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with jungle ruin sanctuary lighting
// -----------------------------------------------------------------------------

// BuildSanctuarySceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// ancient jungle ruin sanctuary prop GLB asset under style-matched atmospheric lighting.
func BuildSanctuarySceneDoc(glbRelPath string, report SanctuaryReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(3.6, radius*2.45)

	az := 0.54
	el := 0.26
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.35, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := snctLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := snctResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = snctResolveStyle(DefaultSanctuaryStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(220.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillInt
	expVal := float32(1.05)
	fogMaxOp := float32(0.46)

	modelID := "sanctuary_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    snctRoundF32(camX),
			Y:    snctRoundF32(camY),
			PosZ: snctRoundF32(camZ),
			RotX: snctRoundF32(camPitch),
			RotY: snctRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "canopy_sun",
			Name: "Canopy Sun Key",
			X:    snctRoundF32(cx - dist*0.68),
			Y:    snctRoundF32(cy + dist*1.18),
			PosZ: snctRoundF32(cz + dist*0.56),
			RotX: -0.66,
			RotY: -0.64,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "sanctuary_fill",
			Name: "Sanctuary Ritual Fill",
			X:    snctRoundF32(cx + spanX*0.70),
			Y:    snctRoundF32(max(2.0, spanY*0.88)),
			PosZ: snctRoundF32(cz - spanZ*0.54),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     snctRoundF32(max(18.0, radius*5.2)),
			},
		},
		{
			ID:    modelID,
			Name:  "Sanctuary " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Sanctuary - " + report.Type,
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

// BuildSanctuarySceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated sanctuary asset.
func BuildSanctuarySceneYAML(glbRelPath string, report SanctuaryReport) ([]byte, error) {
	doc := BuildSanctuarySceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate sanctuary scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode sanctuary scene: %w", err)
	}
	return raw, nil
}

func snctLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(snctClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func snctRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
