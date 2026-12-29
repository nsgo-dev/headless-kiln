package sceneoffice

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

// Supported procedural astronomical observatory, brass telescope dome, and star-chart study prop presets for BuildObservatory.
const (
	ObservatoryTypeRefractorScope    = "refractor-scope"
	ObservatoryTypeOrreryStand       = "orrery-stand"
	ObservatoryTypeDomeArch          = "dome-arch"
	ObservatoryTypeStarChartDesk     = "star-chart-desk"
	ObservatoryTypeCelestialGlobe    = "celestial-globe"
	ObservatoryTypeLensCabinet       = "lens-cabinet"
	ObservatoryTypeAstrolabePedestal = "astrolabe-pedestal"
	ObservatoryTypeRotunda           = "observatory-rotunda"
)

// Supported material and lighting styles for BuildObservatory.
const (
	ObservatoryStyleVictorianBrass = "victorian-brass"
	ObservatoryStyleRoyalGreenwich = "royal-greenwich"
	ObservatoryStyleModernTitanium = "modern-titanium"
	ObservatoryStyleArcaneAstral   = "arcane-astral"
)

// Defaults for procedural astronomical observatory asset generation.
const (
	DefaultObservatoryType  = ObservatoryTypeRefractorScope
	DefaultObservatoryStyle = ObservatoryStyleVictorianBrass
	DefaultObservatorySeed  = int64(1)
)

// ObservatoryTypes returns all 8 supported observatory prop presets in canonical order.
func ObservatoryTypes() []string {
	return []string{
		ObservatoryTypeRefractorScope,
		ObservatoryTypeOrreryStand,
		ObservatoryTypeDomeArch,
		ObservatoryTypeStarChartDesk,
		ObservatoryTypeCelestialGlobe,
		ObservatoryTypeLensCabinet,
		ObservatoryTypeAstrolabePedestal,
		ObservatoryTypeRotunda,
	}
}

// ObservatoryStyles returns all 4 supported observatory styles in canonical order.
func ObservatoryStyles() []string {
	return []string{
		ObservatoryStyleVictorianBrass,
		ObservatoryStyleRoyalGreenwich,
		ObservatoryStyleModernTitanium,
		ObservatoryStyleArcaneAstral,
	}
}

// ObservatoryOptions configures procedural astronomical observatory and star-chart
// study prop generation. Generated assets rest flush on y = 0 with deterministic
// geometry, clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type ObservatoryOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// ObservatoryReport summarizes a generated procedural observatory prop asset.
type ObservatoryReport struct {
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

type obsvDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func obsvDefaultDims(preset string) (obsvDefaults, bool) {
	switch preset {
	case ObservatoryTypeRefractorScope:
		return obsvDefaults{Width: 1.65, Depth: 2.85, Height: 2.65}, true
	case ObservatoryTypeOrreryStand:
		return obsvDefaults{Width: 1.45, Depth: 1.45, Height: 1.85}, true
	case ObservatoryTypeDomeArch:
		return obsvDefaults{Width: 6.40, Depth: 5.20, Height: 4.80}, true
	case ObservatoryTypeStarChartDesk:
		return obsvDefaults{Width: 2.10, Depth: 1.25, Height: 1.55}, true
	case ObservatoryTypeCelestialGlobe:
		return obsvDefaults{Width: 1.25, Depth: 1.25, Height: 1.72}, true
	case ObservatoryTypeLensCabinet:
		return obsvDefaults{Width: 1.60, Depth: 0.68, Height: 2.25}, true
	case ObservatoryTypeAstrolabePedestal:
		return obsvDefaults{Width: 1.20, Depth: 1.20, Height: 2.35}, true
	case ObservatoryTypeRotunda:
		return obsvDefaults{Width: 10.6, Depth: 10.6, Height: 5.40}, true
	default:
		return obsvDefaults{}, false
	}
}

type obsvStyleSpec struct {
	brassRGB      [3]float32
	brassRough    float32
	brassMetal    float32
	steelRGB      [3]float32
	steelRough    float32
	steelMetal    float32
	walnutRGB     [3]float32
	travertineRGB [3]float32
	glassRGB      [3]float32
	parchmentRGB  [3]float32
	enamelRGB     [3]float32
	velvetRGB     [3]float32
	copperRGB     [3]float32
	lampRGB       [3]float32
	lampGain      float32
	starRGB       [3]float32
	starGain      float32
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

func obsvResolveStyle(name string) (string, obsvStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultObservatoryStyle
	}
	switch s {
	case ObservatoryStyleVictorianBrass:
		return s, obsvStyleSpec{
			brassRGB:      [3]float32{0.84, 0.65, 0.28},
			brassRough:    0.22,
			brassMetal:    0.94,
			steelRGB:      [3]float32{0.15, 0.20, 0.28},
			steelRough:    0.34,
			steelMetal:    0.86,
			walnutRGB:     [3]float32{0.24, 0.14, 0.09},
			travertineRGB: [3]float32{0.76, 0.71, 0.62},
			glassRGB:      [3]float32{0.34, 0.62, 0.78},
			parchmentRGB:  [3]float32{0.86, 0.79, 0.64},
			enamelRGB:     [3]float32{0.07, 0.12, 0.26},
			velvetRGB:     [3]float32{0.34, 0.08, 0.10},
			copperRGB:     [3]float32{0.32, 0.46, 0.42},
			lampRGB:       [3]float32{1.00, 0.76, 0.36},
			lampGain:      4.2,
			starRGB:       [3]float32{1.00, 0.90, 0.58},
			starGain:      3.4,
			skyZenith:     "#060918",
			skyHorizon:    "#182442",
			skyGround:     "#0d1018",
			fogColor:      "#121a30",
			keyHex:        "#ffe4b8",
			fillHex:       "#5884c4",
			ambientHex:    "#28324a",
			keyIntensity:  2.05,
			fillIntensity: 0.85,
			ambientInt:    0.34,
			iblInt:        0.46,
			fogDensity:    0.0028,
		}, nil
	case ObservatoryStyleRoyalGreenwich:
		return s, obsvStyleSpec{
			brassRGB:      [3]float32{0.74, 0.52, 0.24},
			brassRough:    0.28,
			brassMetal:    0.92,
			steelRGB:      [3]float32{0.18, 0.22, 0.26},
			steelRough:    0.38,
			steelMetal:    0.82,
			walnutRGB:     [3]float32{0.32, 0.13, 0.08},
			travertineRGB: [3]float32{0.82, 0.79, 0.73},
			glassRGB:      [3]float32{0.42, 0.68, 0.76},
			parchmentRGB:  [3]float32{0.88, 0.84, 0.72},
			enamelRGB:     [3]float32{0.08, 0.16, 0.30},
			velvetRGB:     [3]float32{0.10, 0.24, 0.16},
			copperRGB:     [3]float32{0.26, 0.42, 0.38},
			lampRGB:       [3]float32{1.00, 0.82, 0.48},
			lampGain:      3.8,
			starRGB:       [3]float32{0.92, 0.94, 0.72},
			starGain:      3.0,
			skyZenith:     "#091020",
			skyHorizon:    "#243652",
			skyGround:     "#141820",
			fogColor:      "#1a263a",
			keyHex:        "#fff0d2",
			fillHex:       "#7898c0",
			ambientHex:    "#344052",
			keyIntensity:  2.20,
			fillIntensity: 0.90,
			ambientInt:    0.38,
			iblInt:        0.50,
			fogDensity:    0.0024,
		}, nil
	case ObservatoryStyleModernTitanium:
		return s, obsvStyleSpec{
			brassRGB:      [3]float32{0.72, 0.75, 0.79},
			brassRough:    0.24,
			brassMetal:    0.92,
			steelRGB:      [3]float32{0.14, 0.16, 0.20},
			steelRough:    0.42,
			steelMetal:    0.78,
			walnutRGB:     [3]float32{0.26, 0.24, 0.22},
			travertineRGB: [3]float32{0.34, 0.36, 0.40},
			glassRGB:      [3]float32{0.26, 0.56, 0.82},
			parchmentRGB:  [3]float32{0.82, 0.85, 0.88},
			enamelRGB:     [3]float32{0.06, 0.10, 0.18},
			velvetRGB:     [3]float32{0.14, 0.16, 0.22},
			copperRGB:     [3]float32{0.58, 0.62, 0.68},
			lampRGB:       [3]float32{0.82, 0.92, 1.00},
			lampGain:      3.8,
			starRGB:       [3]float32{0.34, 0.84, 1.00},
			starGain:      4.0,
			skyZenith:     "#050a14",
			skyHorizon:    "#182a44",
			skyGround:     "#0c1018",
			fogColor:      "#101c30",
			keyHex:        "#e4f2ff",
			fillHex:       "#52a4e8",
			ambientHex:    "#2a384c",
			keyIntensity:  2.15,
			fillIntensity: 0.95,
			ambientInt:    0.36,
			iblInt:        0.52,
			fogDensity:    0.0022,
		}, nil
	case ObservatoryStyleArcaneAstral:
		return s, obsvStyleSpec{
			brassRGB:      [3]float32{0.92, 0.72, 0.42},
			brassRough:    0.18,
			brassMetal:    0.96,
			steelRGB:      [3]float32{0.16, 0.12, 0.26},
			steelRough:    0.30,
			steelMetal:    0.88,
			walnutRGB:     [3]float32{0.14, 0.10, 0.16},
			travertineRGB: [3]float32{0.62, 0.60, 0.68},
			glassRGB:      [3]float32{0.44, 0.38, 0.86},
			parchmentRGB:  [3]float32{0.84, 0.78, 0.72},
			enamelRGB:     [3]float32{0.10, 0.08, 0.30},
			velvetRGB:     [3]float32{0.26, 0.08, 0.32},
			copperRGB:     [3]float32{0.24, 0.22, 0.44},
			lampRGB:       [3]float32{1.00, 0.68, 0.26},
			lampGain:      4.6,
			starRGB:       [3]float32{0.42, 0.86, 1.00},
			starGain:      5.0,
			skyZenith:     "#08041c",
			skyHorizon:    "#22184c",
			skyGround:     "#0e081a",
			fogColor:      "#181038",
			keyHex:        "#f8dcff",
			fillHex:       "#5c78ff",
			ambientHex:    "#322454",
			keyIntensity:  1.95,
			fillIntensity: 1.05,
			ambientInt:    0.34,
			iblInt:        0.44,
			fogDensity:    0.0034,
		}, nil
	default:
		return "", obsvStyleSpec{}, fmt.Errorf("scene: unsupported observatory style %q (want one of: %s)", name, strings.Join(ObservatoryStyles(), ", "))
	}
}

type obsvResolvedOpts struct {
	preset  string
	style   string
	palette obsvStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims obsvDefaults
	seed    int64
}

func obsvIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func obsvResolveOptions(opts ObservatoryOptions) (obsvResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultObservatoryType
	}
	defs, ok := obsvDefaultDims(preset)
	if !ok {
		return obsvResolvedOpts{}, fmt.Errorf("scene: unsupported observatory type %q (want one of: %s)", opts.Type, strings.Join(ObservatoryTypes(), ", "))
	}

	styleName, pal, err := obsvResolveStyle(opts.Style)
	if err != nil {
		return obsvResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !obsvIsPosFinite(w) {
		return obsvResolvedOpts{}, fmt.Errorf("scene: observatory width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !obsvIsPosFinite(d) {
		return obsvResolvedOpts{}, fmt.Errorf("scene: observatory depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !obsvIsPosFinite(h) {
		return obsvResolvedOpts{}, fmt.Errorf("scene: observatory height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultObservatorySeed
	}

	return obsvResolvedOpts{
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

// obsvRNG is a deterministic xorshift64* PRNG for observatory prop generation.
type obsvRNG struct {
	state uint64
}

func obsvNewRNG(seed int64) *obsvRNG {
	s := uint64(seed) ^ 0x4f42535641535452
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &obsvRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *obsvRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *obsvRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *obsvRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// obsvMeshBuilder accumulates geometry for one PBR material slot.
type obsvMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type obsvBuilderSet struct {
	brass         obsvMeshBuilder
	steel         obsvMeshBuilder
	walnut        obsvMeshBuilder
	travertine    obsvMeshBuilder
	opticalGlass  obsvMeshBuilder
	parchment     obsvMeshBuilder
	navyEnamel    obsvMeshBuilder
	velvet        obsvMeshBuilder
	copperPatina  obsvMeshBuilder
	warmLamp      obsvMeshBuilder
	starProjector obsvMeshBuilder
}

func (bs *obsvBuilderSet) AllBuilders() []*obsvMeshBuilder {
	return []*obsvMeshBuilder{
		&bs.brass,
		&bs.steel,
		&bs.walnut,
		&bs.travertine,
		&bs.opticalGlass,
		&bs.parchment,
		&bs.navyEnamel,
		&bs.velvet,
		&bs.copperPatina,
		&bs.warmLamp,
		&bs.starProjector,
	}
}

func obsvClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func obsvVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func obsvVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func obsvVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func obsvVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func obsvVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func obsvVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func obsvVecNorm(a [3]float64) [3]float64 {
	l := obsvVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func obsvToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func obsvRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func obsvPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *obsvMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := obsvVecSub(c, a)
	ac := obsvVecSub(d, a)
	cr := obsvVecCross(ab, ac)
	if obsvVecLen(cr) < 1e-12 {
		return
	}
	n := obsvVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := obsvToVec3(n)
	b.Pos = append(b.Pos, obsvToVec3(a), obsvToVec3(c), obsvToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		obsvPlanarUV(a, n, uvScale),
		obsvPlanarUV(c, n, uvScale),
		obsvPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *obsvMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := obsvVecSub(c, a)
	ad := obsvVecSub(e, a)
	cr := obsvVecCross(ab, ad)
	if obsvVecLen(cr) < 1e-12 {
		cr = obsvVecCross(obsvVecSub(d, c), obsvVecSub(e, c))
		if obsvVecLen(cr) < 1e-12 {
			return
		}
	}
	n := obsvVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := obsvToVec3(n)
	b.Pos = append(b.Pos, obsvToVec3(a), obsvToVec3(c), obsvToVec3(d), obsvToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		obsvPlanarUV(a, n, uvScale),
		obsvPlanarUV(c, n, uvScale),
		obsvPlanarUV(d, n, uvScale),
		obsvPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *obsvMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *obsvMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return obsvVecAdd(center, obsvRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *obsvMeshBuilder) AddBeamBetween(a, c [3]float64, w, h float64) {
	dir := obsvVecSub(c, a)
	length := obsvVecLen(dir)
	if length < 1e-6 {
		return
	}
	fwd := obsvVecScale(dir, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(obsvVecDot(fwd, up)) > 0.96 {
		up = [3]float64{1, 0, 0}
	}
	right := obsvVecNorm(obsvVecCross(fwd, up))
	orthoUp := obsvVecNorm(obsvVecCross(right, fwd))

	hw, hh := w*0.5, h*0.5
	pt := func(base [3]float64, sx, sy float64) [3]float64 {
		return obsvVecAdd(base, obsvVecAdd(obsvVecScale(right, sx), obsvVecScale(orthoUp, sy)))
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

func (b *obsvMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

		n0 := obsvVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := obsvVecNorm([3]float64{c1 * nr, ny, s1 * nr})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		v0 := float32(0)
		v1 := float32(height)

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, obsvToVec3(p00), obsvToVec3(p01), obsvToVec3(p11), obsvToVec3(p10))
			b.Nrm = append(b.Nrm, obsvToVec3(n0), obsvToVec3(n0), obsvToVec3(n1), obsvToVec3(n1))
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

func (b *obsvMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	dir := obsvVecSub(c, a)
	length := obsvVecLen(dir)
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := obsvVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(obsvVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := obsvVecNorm(obsvVecCross(ref, axis))
	vAxis := obsvVecNorm(obsvVecCross(axis, uAxis))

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
		return obsvVecAdd(base, obsvVecAdd(obsvVecScale(uAxis, r*ca), obsvVecScale(vAxis, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := obsvVecAdd(obsvVecScale(uAxis, ca*nr), obsvVecScale(vAxis, sa*nr))
		return obsvVecNorm(obsvVecAdd(radial, obsvVecScale(axis, na)))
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
			b.Pos = append(b.Pos, obsvToVec3(p00), obsvToVec3(p10), obsvToVec3(p11), obsvToVec3(p01))
			b.Nrm = append(b.Nrm, obsvToVec3(n0), obsvToVec3(n1), obsvToVec3(n1), obsvToVec3(n0))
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

func (b *obsvMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return obsvVecNorm([3]float64{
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
				b.Pos = append(b.Pos, obsvToVec3(p00), obsvToVec3(p01), obsvToVec3(p11), obsvToVec3(p10))
				b.Nrm = append(b.Nrm,
					obsvToVec3(nrm(phi0, th0)),
					obsvToVec3(nrm(phi0, th1)),
					obsvToVec3(nrm(phi1, th1)),
					obsvToVec3(nrm(phi1, th0)),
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

func (b *obsvMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := obsvVecAdd(center, obsvRotEuler(lp, rx, ry, rz))
		n := obsvVecNorm(obsvRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, obsvToVec3(p00), obsvToVec3(p01), obsvToVec3(p11), obsvToVec3(p10))
			b.Nrm = append(b.Nrm, obsvToVec3(n00), obsvToVec3(n01), obsvToVec3(n11), obsvToVec3(n10))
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

func (b *obsvMeshBuilder) AddFlatRing(center [3]float64, innerR, outerR, thickness float64, segs int, rx, ry, rz float64) {
	if segs < 6 || outerR <= innerR || thickness < 1e-6 {
		return
	}
	hh := thickness * 0.5
	pt := func(r, y, ang float64) [3]float64 {
		lp := [3]float64{r * math.Cos(ang), y, r * math.Sin(ang)}
		return obsvVecAdd(center, obsvRotEuler(lp, rx, ry, rz))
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

		// Top face, bottom face, outer rim, inner rim.
		b.AddQuad(inTop0, outTop0, outTop1, inTop1, 1.0)
		b.AddQuad(outBot0, inBot0, inBot1, outBot1, 1.0)
		b.AddQuad(outBot0, outBot1, outTop1, outTop0, 1.0)
		b.AddQuad(inBot1, inBot0, inTop0, inTop1, 1.0)
	}
}

func (b *obsvMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := obsvVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = obsvToVec3(n)
		}
	}
}

func (b *obsvMeshBuilder) InternalAppendFrom(src *obsvMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := obsvVecAdd(offset, obsvRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := obsvVecNorm(obsvRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, obsvToVec3(pr))
		b.Nrm = append(b.Nrm, obsvToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func obsvAppendSet(dst, src *obsvBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func obsvSetBoundsY(bs *obsvBuilderSet) (float64, float64) {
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

// BuildObservatory generates a deterministic procedural astronomical observatory,
// brass telescope dome, or star-chart study prop asset aligned flush to y = 0 with
// clean UVs, outward unit normals, tangents, and multi-material PBR slots.
func BuildObservatory(opts ObservatoryOptions) (*scenemodel.Built, ObservatoryReport, error) {
	norm, err := obsvResolveOptions(opts)
	if err != nil {
		return nil, ObservatoryReport{}, err
	}

	rng := obsvNewRNG(norm.seed)
	var bs obsvBuilderSet

	switch norm.preset {
	case ObservatoryTypeRefractorScope:
		obsvBuildRefractorScope(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ObservatoryTypeOrreryStand:
		obsvBuildOrreryStand(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ObservatoryTypeDomeArch:
		obsvBuildDomeArch(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ObservatoryTypeStarChartDesk:
		obsvBuildStarChartDesk(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ObservatoryTypeCelestialGlobe:
		obsvBuildCelestialGlobe(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ObservatoryTypeLensCabinet:
		obsvBuildLensCabinet(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ObservatoryTypeAstrolabePedestal:
		obsvBuildAstrolabePedestal(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ObservatoryTypeRotunda:
		obsvBuildObservatoryRotunda(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := obsvSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type obsvSlot struct {
		name         string
		builder      *obsvMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []obsvSlot{
		{
			name:      "antique_brass",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: pal.brassRough,
			metallic:  pal.brassMetal,
		},
		{
			name:      "blued_steel",
			builder:   &bs.steel,
			color:     math3d.Vec4{X: pal.steelRGB[0], Y: pal.steelRGB[1], Z: pal.steelRGB[2], W: 1.0},
			roughness: pal.steelRough,
			metallic:  pal.steelMetal,
		},
		{
			name:      "dark_walnut",
			builder:   &bs.walnut,
			color:     math3d.Vec4{X: pal.walnutRGB[0], Y: pal.walnutRGB[1], Z: pal.walnutRGB[2], W: 1.0},
			roughness: 0.54,
			metallic:  0.04,
		},
		{
			name:      "travertine_stone",
			builder:   &bs.travertine,
			color:     math3d.Vec4{X: pal.travertineRGB[0], Y: pal.travertineRGB[1], Z: pal.travertineRGB[2], W: 1.0},
			roughness: 0.78,
			metallic:  0.02,
		},
		{
			name:         "optical_glass",
			builder:      &bs.opticalGlass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.34},
			roughness:    0.05,
			metallic:     0.08,
			transmission: 0.78,
			ior:          1.54,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "parchment_map",
			builder:   &bs.parchment,
			color:     math3d.Vec4{X: pal.parchmentRGB[0], Y: pal.parchmentRGB[1], Z: pal.parchmentRGB[2], W: 1.0},
			roughness: 0.82,
			metallic:  0.00,
		},
		{
			name:      "navy_enamel",
			builder:   &bs.navyEnamel,
			color:     math3d.Vec4{X: pal.enamelRGB[0], Y: pal.enamelRGB[1], Z: pal.enamelRGB[2], W: 1.0},
			roughness: 0.24,
			metallic:  0.16,
		},
		{
			name:      "velvet_lining",
			builder:   &bs.velvet,
			color:     math3d.Vec4{X: pal.velvetRGB[0], Y: pal.velvetRGB[1], Z: pal.velvetRGB[2], W: 1.0},
			roughness: 0.88,
			metallic:  0.02,
		},
		{
			name:      "copper_patina",
			builder:   &bs.copperPatina,
			color:     math3d.Vec4{X: pal.copperRGB[0], Y: pal.copperRGB[1], Z: pal.copperRGB[2], W: 1.0},
			roughness: 0.44,
			metallic:  0.76,
		},
		{
			name:      "warm_lamp",
			builder:   &bs.warmLamp,
			color:     math3d.Vec4{X: pal.lampRGB[0], Y: pal.lampRGB[1], Z: pal.lampRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.lampRGB[0] * pal.lampGain,
				Y: pal.lampRGB[1] * pal.lampGain,
				Z: pal.lampRGB[2] * pal.lampGain,
			},
		},
		{
			name:        "star_projector",
			builder:     &bs.starProjector,
			color:       math3d.Vec4{X: pal.starRGB[0], Y: pal.starRGB[1], Z: pal.starRGB[2], W: 0.84},
			roughness:   0.10,
			metallic:    0.06,
			alphaMode:   render3d.AlphaBlend,
			doubleSided: true,
			emissive: math3d.Vec3{
				X: pal.starRGB[0] * pal.starGain,
				Y: pal.starRGB[1] * pal.starGain,
				Z: pal.starRGB[2] * pal.starGain,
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
			return nil, ObservatoryReport{}, fmt.Errorf("scene: observatory %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, ObservatoryReport{}, fmt.Errorf("scene: observatory %q produced no geometry", norm.preset)
	}

	nodeName := "observatory_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, ObservatoryReport{}, err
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

	report := ObservatoryReport{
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
// 1. refractor-scope: Equatorial brass & blued-steel refractor telescope on pier
// -----------------------------------------------------------------------------

func obsvBuildRefractorScope(bs *obsvBuilderSet, _, _, h float64, rng *obsvRNG) {
	elev := rng.RangeF(0.42, 0.64)
	azim := rng.RangeF(-0.22, 0.22)

	// Stepped travertine octagonal plinth base with brass leveling pads.
	bs.travertine.AddCylinder(0, 0, 0, 0.68, 0.64, 0.14, 8, true, true)
	bs.travertine.AddCylinder(0, 0.14, 0, 0.56, 0.50, 0.14, 8, true, true)
	bs.brass.AddTorus([3]float64{0, 0.28, 0}, 0.51, 0.022, 24, 6, 0, 0, 0)
	for i := range 4 {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		px, pz := 0.56*math.Cos(ang), 0.56*math.Sin(ang)
		bs.brass.AddCylinder(px, 0, pz, 0.055, 0.042, 0.09, 10, true, true)
	}

	// Heavy tapered cast blued-steel equatorial pier column with vertical flutes.
	pierTop := h * 0.54
	bs.steel.AddCylinder(0, 0.28, 0, 0.34, 0.22, pierTop-0.28, 16, true, true)
	bs.brass.AddTorus([3]float64{0, 0.58, 0}, 0.31, 0.018, 24, 6, 0, 0, 0)
	bs.brass.AddTorus([3]float64{0, pierTop - 0.12, 0}, 0.24, 0.020, 24, 6, 0, 0, 0)
	for i := range 6 {
		ang := 2.0 * math.Pi * float64(i) / 6.0
		a := [3]float64{0.34 * math.Cos(ang), 0.30, 0.34 * math.Sin(ang)}
		c := [3]float64{0.23 * math.Cos(ang), pierTop - 0.10, 0.23 * math.Sin(ang)}
		bs.brass.AddCylinderBetween(a, c, 0.016, 0.012, 6, true, true)
	}

	// Equatorial mount head, polar axis housing, and engraved RA/Dec setting circles.
	bs.brass.AddCylinder(0, pierTop, 0, 0.25, 0.25, 0.10, 20, true, true)
	pivot := [3]float64{0, pierTop + 0.34, 0}
	polarBot := obsvVecAdd(pivot, obsvRotEuler([3]float64{0, -0.22, -0.18}, 0, azim, 0))
	polarTop := obsvVecAdd(pivot, obsvRotEuler([3]float64{0, 0.22, 0.18}, 0, azim, 0))
	bs.steel.AddCylinderBetween(polarBot, polarTop, 0.11, 0.11, 16, true, true)
	// RA setting circle disc.
	bs.brass.AddFlatRing(obsvVecAdd(pivot, obsvRotEuler([3]float64{0, -0.10, -0.08}, 0, azim, 0)), 0.12, 0.26, 0.022, 24, 0.68, azim, 0)
	// Declination axis and counterweight shaft with stacked brass counterweights.
	decRight := obsvVecAdd(pivot, obsvRotEuler([3]float64{0.28, 0.06, 0}, 0, azim, 0))
	decLeft := obsvVecAdd(pivot, obsvRotEuler([3]float64{-0.68, -0.14, 0}, 0, azim, 0))
	bs.steel.AddCylinderBetween(decLeft, decRight, 0.032, 0.032, 12, true, true)
	bs.brass.AddFlatRing(obsvVecAdd(pivot, obsvRotEuler([3]float64{0.16, 0.03, 0}, 0, azim, 0)), 0.05, 0.20, 0.020, 24, 0, azim, math.Pi*0.44)
	for i := range 3 {
		t := 0.56 + float64(i)*0.15
		cwA := obsvVecAdd(pivot, obsvRotEuler([3]float64{-0.68 * t, -0.14 * t, 0}, 0, azim, 0))
		cwB := obsvVecAdd(pivot, obsvRotEuler([3]float64{-0.68 * (t + 0.09), -0.14 * (t + 0.09), 0}, 0, azim, 0))
		bs.brass.AddCylinderBetween(cwA, cwB, 0.135, 0.135, 16, true, true)
	}

	// Optical tube assembly (OTA): blued-steel main tube, brass dew shield, objective glass lens, cradle rings, finder scope, focuser.
	tubeCenter := obsvVecAdd(decRight, obsvRotEuler([3]float64{0.14, 0.12, 0}, 0, azim, 0))
	fwd := obsvRotEuler([3]float64{0, math.Sin(elev), math.Cos(elev)}, 0, azim, 0)
	upTube := obsvRotEuler([3]float64{0, math.Cos(elev), -math.Sin(elev)}, 0, azim, 0)

	pTail := obsvVecAdd(tubeCenter, obsvVecScale(fwd, -1.05))
	pMid := obsvVecAdd(tubeCenter, obsvVecScale(fwd, 0.92))
	pDewEnd := obsvVecAdd(tubeCenter, obsvVecScale(fwd, 1.38))
	pLens := obsvVecAdd(tubeCenter, obsvVecScale(fwd, 1.04))

	// Main blued-steel tapered optical tube.
	bs.steel.AddCylinderBetween(pTail, pMid, 0.105, 0.145, 22, true, true)
	// Brass dew shield & objective cell collar.
	from := len(bs.brass.Idx)
	bs.brass.AddCylinderBetween(pMid, pDewEnd, 0.156, 0.162, 22, true, false)
	authorwinding.Thicken(&bs.brass.Pos, &bs.brass.Nrm, &bs.brass.Uv, &bs.brass.Idx, from, 0.012)
	bs.brass.AddCylinderBetween(obsvVecAdd(pMid, obsvVecScale(fwd, -0.05)), obsvVecAdd(pMid, obsvVecScale(fwd, 0.06)), 0.166, 0.166, 22, true, true)
	// Coated optical objective doublet lens inside dew shield.
	bs.opticalGlass.AddCylinderBetween(pLens, obsvVecAdd(pLens, obsvVecScale(fwd, 0.045)), 0.140, 0.140, 20, true, true)

	// Twin brass tube mounting cradle rings & dovetail saddle.
	for _, off := range []float64{-0.24, 0.24} {
		rA := obsvVecAdd(tubeCenter, obsvVecScale(fwd, off-0.035))
		rB := obsvVecAdd(tubeCenter, obsvVecScale(fwd, off+0.035))
		bs.brass.AddCylinderBetween(rA, rB, 0.155, 0.155, 20, true, true)
	}
	bs.brass.AddBeamBetween(decRight, tubeCenter, 0.10, 0.10)

	// Rack-and-pinion brass focuser, star diagonal, eyepiece, and dual focus knobs.
	pFocusEnd := obsvVecAdd(pTail, obsvVecScale(fwd, -0.28))
	bs.brass.AddCylinderBetween(pTail, pFocusEnd, 0.072, 0.054, 16, true, true)
	pEyeTop := obsvVecAdd(pFocusEnd, obsvVecScale(upTube, 0.14))
	bs.brass.AddCylinderBetween(pFocusEnd, pEyeTop, 0.036, 0.030, 14, true, true)
	bs.opticalGlass.AddCylinderBetween(obsvVecAdd(pEyeTop, obsvVecScale(upTube, -0.01)), obsvVecAdd(pEyeTop, obsvVecScale(upTube, 0.015)), 0.022, 0.022, 12, true, true)
	rightTube := obsvVecNorm(obsvVecCross(fwd, upTube))
	knobL := obsvVecAdd(obsvVecAdd(pTail, obsvVecScale(fwd, -0.14)), obsvVecScale(rightTube, -0.10))
	knobR := obsvVecAdd(obsvVecAdd(pTail, obsvVecScale(fwd, -0.14)), obsvVecScale(rightTube, 0.10))
	bs.brass.AddCylinderBetween(knobL, knobR, 0.014, 0.014, 8, true, true)
	bs.brass.AddSphere(knobL, 0.028, 0.028, 0.028, 8, 10)
	bs.brass.AddSphere(knobR, 0.028, 0.028, 0.028, 8, 10)

	// Parallel brass finder scope mounted above the main tube on twin brackets.
	fOff := obsvVecScale(upTube, 0.22)
	fTail := obsvVecAdd(obsvVecAdd(tubeCenter, obsvVecScale(fwd, -0.66)), fOff)
	fHead := obsvVecAdd(obsvVecAdd(tubeCenter, obsvVecScale(fwd, 0.28)), fOff)
	bs.brass.AddCylinderBetween(fTail, fHead, 0.028, 0.036, 12, true, true)
	bs.opticalGlass.AddCylinderBetween(obsvVecAdd(fHead, obsvVecScale(fwd, -0.02)), obsvVecAdd(fHead, obsvVecScale(fwd, 0.01)), 0.030, 0.030, 12, true, true)
	for _, off := range []float64{-0.42, 0.06} {
		bBot := obsvVecAdd(tubeCenter, obsvVecScale(fwd, off))
		bTop := obsvVecAdd(bBot, fOff)
		bs.brass.AddCylinderBetween(bBot, bTop, 0.012, 0.012, 8, true, true)
	}

	// Illuminated reticle & setting-circle reading lantern mounted to pier collar.
	lampBase := [3]float64{0.26, pierTop + 0.05, 0.20}
	bs.brass.AddBeamBetween([3]float64{0.18, pierTop + 0.02, 0.12}, lampBase, 0.025, 0.025)
	bs.brass.AddCylinder(lampBase[0], lampBase[1]-0.02, lampBase[2], 0.048, 0.038, 0.04, 12, true, true)
	bs.warmLamp.AddSphere([3]float64{lampBase[0], lampBase[1] + 0.05, lampBase[2]}, 0.042, 0.052, 0.042, 10, 12)
	bs.brass.AddCylinder(lampBase[0], lampBase[1]+0.09, lampBase[2], 0.052, 0.018, 0.04, 12, true, true)
}

// -----------------------------------------------------------------------------
// 2. orrery-stand: Clockwork brass solar-system orrery on walnut pedestal
// -----------------------------------------------------------------------------

func obsvBuildOrreryStand(bs *obsvBuilderSet, _, _, h float64, rng *obsvRNG) {
	// Carved travertine circular plinth & walnut pedestal with brass bands.
	bs.travertine.AddCylinder(0, 0, 0, 0.52, 0.48, 0.12, 16, true, true)
	bs.walnut.AddCylinder(0, 0.12, 0, 0.42, 0.26, 0.18, 16, true, true)
	bs.walnut.AddCylinder(0, 0.30, 0, 0.17, 0.15, h*0.36, 16, true, true)
	bs.brass.AddTorus([3]float64{0, 0.30, 0}, 0.24, 0.018, 24, 6, 0, 0, 0)
	bs.brass.AddTorus([3]float64{0, 0.30 + h*0.36, 0}, 0.18, 0.020, 24, 6, 0, 0, 0)

	// Four scrolled walnut & brass support struts around the pedestal shaft.
	for i := range 4 {
		ang := float64(i) * math.Pi * 0.5
		c, s := math.Cos(ang), math.Sin(ang)
		bs.walnut.AddBeamBetween([3]float64{0.34 * c, 0.14, 0.34 * s}, [3]float64{0.16 * c, 0.54, 0.16 * s}, 0.05, 0.06)
		bs.brass.AddSphere([3]float64{0.36 * c, 0.15, 0.36 * s}, 0.032, 0.032, 0.032, 8, 10)
	}

	// Clockwork brass gear-train drum & enameled zodiac calendar tabletop.
	drumY := 0.30 + h*0.36
	drumH := 0.20
	bs.walnut.AddCylinder(0, drumY, 0, 0.48, 0.52, 0.07, 24, true, true)
	bs.navyEnamel.AddCylinder(0, drumY+0.07, 0, 0.50, 0.50, drumH, 24, true, true)
	bs.brass.AddTorus([3]float64{0, drumY + 0.07, 0}, 0.51, 0.020, 32, 8, 0, 0, 0)
	bs.brass.AddTorus([3]float64{0, drumY + 0.07 + drumH, 0}, 0.52, 0.024, 32, 8, 0, 0, 0)

	// Engraved brass ecliptic calendar ring supported on 6 turned brass pillars.
	ringY := drumY + 0.07 + drumH + 0.14
	bs.brass.AddFlatRing([3]float64{0, ringY, 0}, 0.54, 0.66, 0.026, 32, 0, 0, 0)
	for i := range 6 {
		ang := 2.0 * math.Pi * float64(i) / 6.0
		px, pz := 0.56*math.Cos(ang), 0.56*math.Sin(ang)
		bs.brass.AddCylinder(px, drumY+0.07+drumH, pz, 0.018, 0.014, 0.14, 8, true, true)
	}
	// Hand-crank winding handle on the side of the clockwork drum.
	bs.brass.AddCylinderBetween([3]float64{0.50, drumY + 0.17, 0}, [3]float64{0.62, drumY + 0.17, 0}, 0.016, 0.016, 8, true, true)
	bs.brass.AddBeamBetween([3]float64{0.62, drumY + 0.17, 0}, [3]float64{0.62, drumY + 0.06, 0.06}, 0.020, 0.014)
	bs.walnut.AddCylinderBetween([3]float64{0.62, drumY + 0.06, 0.06}, [3]float64{0.71, drumY + 0.06, 0.06}, 0.018, 0.016, 8, true, true)

	// Central concentric brass gear stack & glowing solar orb.
	deckY := drumY + 0.07 + drumH
	sunY := deckY + 0.36
	bs.brass.AddCylinder(0, deckY, 0, 0.09, 0.09, 0.05, 16, true, true)
	bs.brass.AddCylinder(0, deckY+0.05, 0, 0.07, 0.07, 0.06, 16, true, true)
	bs.brass.AddCylinder(0, deckY+0.11, 0, 0.036, 0.028, sunY-deckY-0.11, 14, true, true)
	bs.warmLamp.AddSphere([3]float64{0, sunY, 0}, 0.105, 0.105, 0.105, 14, 18)
	bs.starProjector.AddTorus([3]float64{0, sunY, 0}, 0.135, 0.008, 24, 6, 0.35, 0.20, 0)

	// Planetary brass arms, concentric orbital rings, and planets (Mercury..Saturn).
	type planetSpec struct {
		orbitR  float64
		armY    float64
		radius  float64
		hasRing bool
		matKind int // 0=steel, 1=navyEnamel, 2=copperPatina, 3=brass, 4=travertine
	}
	planets := []planetSpec{
		{0.19, deckY + 0.12, 0.022, false, 0},
		{0.26, deckY + 0.15, 0.030, false, 4},
		{0.34, deckY + 0.18, 0.034, false, 1},
		{0.42, deckY + 0.21, 0.028, false, 2},
		{0.51, deckY + 0.24, 0.056, false, 3},
		{0.60, deckY + 0.27, 0.046, true, 4},
	}
	for _, pl := range planets {
		ang := rng.RangeF(0, 2.0*math.Pi)
		px, pz := pl.orbitR*math.Cos(ang), pl.orbitR*math.Sin(ang)
		bs.brass.AddTorus([3]float64{0, pl.armY, 0}, pl.orbitR, 0.006, 28, 6, 0, 0, 0)
		bs.brass.AddCylinderBetween([3]float64{0, pl.armY, 0}, [3]float64{px, pl.armY, pz}, 0.009, 0.007, 6, true, true)
		bs.brass.AddCylinderBetween([3]float64{px, pl.armY, pz}, [3]float64{px, sunY, pz}, 0.007, 0.006, 6, true, true)
		var target *obsvMeshBuilder
		switch pl.matKind {
		case 0:
			target = &bs.steel
		case 1:
			target = &bs.navyEnamel
		case 2:
			target = &bs.copperPatina
		case 3:
			target = &bs.brass
		default:
			target = &bs.travertine
		}
		target.AddSphere([3]float64{px, sunY, pz}, pl.radius, pl.radius, pl.radius, 10, 12)
		if pl.hasRing {
			bs.brass.AddFlatRing([3]float64{px, sunY, pz}, pl.radius*1.32, pl.radius*1.95, 0.007, 20, 0.42, ang, 0.18)
		}
	}

	// Protective optical glass hemispherical cloche ring & crown finial.
	bs.opticalGlass.AddTorus([3]float64{0, ringY + 0.24, 0}, 0.56, 0.012, 28, 6, 0, 0, 0)
	bs.brass.AddTorus([3]float64{0, sunY, 0}, 0.64, 0.012, 32, 6, math.Pi*0.5, 0.35, 0)
	bs.brass.AddTorus([3]float64{0, sunY, 0}, 0.64, 0.012, 32, 6, math.Pi*0.5, -0.35, 0)
}

// -----------------------------------------------------------------------------
// 3. dome-arch: Observatory dome bay with meridian slit shutters & gear track
// -----------------------------------------------------------------------------

func obsvBuildDomeArch(bs *obsvBuilderSet, w, _, h float64, rng *obsvRNG) {
	radius := w * 0.46
	wallH := h * 0.40
	domeR := radius - 0.14
	slitHalf := 0.28 + rng.RangeF(-0.04, 0.05)

	// Curved travertine stone base wall (210-degree observatory bay arc, open toward front +Z).
	arcSegs := 18
	startAng := -math.Pi * 0.08
	endAng := math.Pi * 1.08
	for i := range arcSegs {
		a0 := startAng + (endAng-startAng)*float64(i)/float64(arcSegs)
		a1 := startAng + (endAng-startAng)*float64(i+1)/float64(arcSegs)
		c0, s0 := math.Cos(a0), -math.Sin(a0)
		c1, s1 := math.Cos(a1), -math.Sin(a1)
		rOut := radius
		rIn := radius - 0.36

		// Masonry plinth & main curved dado wall block.
		p00 := [3]float64{rOut * c0, 0, rOut * s0}
		p10 := [3]float64{rOut * c1, 0, rOut * s1}
		p11 := [3]float64{rOut * c1, wallH, rOut * s1}
		p01 := [3]float64{rOut * c0, wallH, rOut * s0}
		q00 := [3]float64{rIn * c0, 0, rIn * s0}
		q10 := [3]float64{rIn * c1, 0, rIn * s1}
		q11 := [3]float64{rIn * c1, wallH, rIn * s1}
		q01 := [3]float64{rIn * c0, wallH, rIn * s0}

		bs.travertine.AddQuad(p00, p10, p11, p01, 0.5)
		bs.travertine.AddQuad(q10, q00, q01, q11, 0.5)
		bs.travertine.AddQuad(p01, p11, q11, q01, 0.5)
		bs.travertine.AddQuad(q00, q10, p10, p00, 0.5)
	}

	// Engaged travertine pilasters & brass azimuth gear track crown ring.
	for i := range 7 {
		ang := startAng + (endAng-startAng)*float64(i)/6.0
		px, pz := (radius-0.18)*math.Cos(ang), -(radius-0.18)*math.Sin(ang)
		bs.travertine.AddOrientedBox([3]float64{px, wallH * 0.5, pz}, [3]float64{0.34, wallH + 0.08, 0.46}, 0, ang, 0)
		bs.brass.AddOrientedBox([3]float64{px, wallH + 0.06, pz}, [3]float64{0.38, 0.10, 0.50}, 0, ang, 0)
	}

	// Rotating brass azimuth gear ring & blued-steel structural dome base collar.
	bs.brass.AddFlatRing([3]float64{0, wallH + 0.10, 0}, radius-0.38, radius+0.04, 0.12, 32, 0, 0, 0)
	bs.steel.AddTorus([3]float64{0, wallH + 0.22, 0}, domeR, 0.08, 32, 8, 0, 0, 0)

	// Ribbed copper-patina hemispherical dome shell with open meridian viewing slit.
	latSteps := 10
	lonSteps := 18
	for i := range latSteps {
		phi0 := 0.5 * math.Pi * float64(i) / float64(latSteps)
		phi1 := 0.5 * math.Pi * float64(i+1) / float64(latSteps)
		y0 := wallH + 0.22 + domeR*math.Sin(phi0)
		y1 := wallH + 0.22 + domeR*math.Sin(phi1)
		r0 := domeR * math.Cos(phi0)
		r1 := domeR * math.Cos(phi1)
		for j := range lonSteps {
			a0 := startAng + (endAng-startAng)*float64(j)/float64(lonSteps)
			a1 := startAng + (endAng-startAng)*float64(j+1)/float64(lonSteps)
			midA := 0.5 * (a0 + a1)
			// Leave central meridian viewing slit open around angle pi/2 (-Z axis).
			if math.Abs(midA-math.Pi*0.5) < slitHalf {
				continue
			}
			c0, s0 := math.Cos(a0), -math.Sin(a0)
			c1, s1 := math.Cos(a1), -math.Sin(a1)
			p00 := [3]float64{r0 * c0, y0, r0 * s0}
			p10 := [3]float64{r0 * c1, y0, r0 * s1}
			p11 := [3]float64{r1 * c1, y1, r1 * s1}
			p01 := [3]float64{r1 * c0, y1, r1 * s0}
			bs.copperPatina.AddQuad(p00, p10, p11, p01, 0.5)
			bs.navyEnamel.AddQuad(p10, p00, p01, p11, 0.5)
		}
	}

	// Twin heavy blued-steel & brass meridian shutter arch ribs flanking the slit.
	for _, side := range []float64{-1, 1} {
		ang := math.Pi*0.5 + side*slitHalf
		ca, sa := math.Cos(ang), -math.Sin(ang)
		for i := range latSteps {
			phi0 := 0.5 * math.Pi * float64(i) / float64(latSteps)
			phi1 := 0.5 * math.Pi * float64(i+1) / float64(latSteps)
			a := [3]float64{(domeR + 0.04) * math.Cos(phi0) * ca, wallH + 0.22 + (domeR+0.04)*math.Sin(phi0), (domeR + 0.04) * math.Cos(phi0) * sa}
			c := [3]float64{(domeR + 0.04) * math.Cos(phi1) * ca, wallH + 0.22 + (domeR+0.04)*math.Sin(phi1), (domeR + 0.04) * math.Cos(phi1) * sa}
			bs.steel.AddBeamBetween(a, c, 0.14, 0.16)
			bs.brass.AddCylinderBetween(a, c, 0.036, 0.036, 8, true, true)
		}
	}

	// Brass crown zenith ring & warm interior perimeter cove sconces.
	bs.brass.AddTorus([3]float64{0, wallH + 0.22 + domeR, 0}, 0.24, 0.035, 20, 6, 0, 0, 0)
	for i := range 5 {
		ang := math.Pi*0.12 + math.Pi*0.76*float64(i)/4.0
		lx, lz := (radius-0.44)*math.Cos(ang), -(radius-0.44)*math.Sin(ang)
		bs.brass.AddOrientedBox([3]float64{lx, wallH - 0.34, lz}, [3]float64{0.12, 0.22, 0.10}, 0, ang, 0)
		bs.warmLamp.AddSphere([3]float64{lx, wallH - 0.22, lz}, 0.065, 0.085, 0.065, 8, 10)
	}
}

// -----------------------------------------------------------------------------
// 4. star-chart-desk: Walnut astronomer's drafting desk, star maps & brass lamp
// -----------------------------------------------------------------------------

func obsvBuildStarChartDesk(bs *obsvBuilderSet, w, d, _ float64, rng *obsvRNG) {
	hw, hd := w*0.5, d*0.5
	deskH := 0.80

	// Left & right dark-walnut chart-drawer pedestals with recessed brass handles.
	pedW := 0.44
	for _, side := range []float64{-1, 1} {
		x0 := side*(hw-pedW) - (1-side)*0.0
		var lx0, lx1 float64
		if side < 0 {
			lx0, lx1 = -hw+0.06, -hw+0.06+pedW
		} else {
			lx0, lx1 = hw-0.06-pedW, hw-0.06
		}
		_ = x0
		// Base plinth & cabinet box.
		bs.walnut.AddBox(lx0-0.02, 0, -hd+0.08, lx1+0.02, 0.07, hd-0.08)
		bs.walnut.AddBox(lx0, 0.07, -hd+0.10, lx1, deskH-0.05, hd-0.10)
		// 4 flat map-drawer fronts with brass cup pulls.
		for dr := range 4 {
			dy0 := 0.10 + float64(dr)*0.16
			dy1 := dy0 + 0.135
			bs.walnut.AddBox(lx0+0.02, dy0, hd-0.10, lx1-0.02, dy1, hd-0.075)
			cx := 0.5 * (lx0 + lx1)
			bs.brass.AddBox(cx-0.06, 0.5*(dy0+dy1)-0.014, hd-0.075, cx+0.06, 0.5*(dy0+dy1)+0.014, hd-0.052)
		}
		// Brass corner feet accents.
		bs.brass.AddBox(lx0-0.025, 0, hd-0.11, lx0+0.04, 0.06, hd-0.07)
		bs.brass.AddBox(lx1-0.04, 0, hd-0.11, lx1+0.025, 0.06, hd-0.07)
	}

	// Modesty back panel & center kneehole drawer.
	bs.walnut.AddBox(-hw+0.06+pedW, 0.14, -hd+0.12, hw-0.06-pedW, deskH-0.05, -hd+0.16)
	bs.walnut.AddBox(-hw+0.06+pedW, deskH-0.17, -hd+0.16, hw-0.06-pedW, deskH-0.05, hd-0.10)
	bs.brass.AddBox(-0.08, deskH-0.125, hd-0.10, 0.08, deskH-0.095, hd-0.075)

	// Thick beveled walnut tabletop with velvet/navy writing blotter inset & brass edge corners.
	bs.walnut.AddBox(-hw, deskH-0.05, -hd, hw, deskH, hd)
	bs.velvet.AddBox(-hw+0.14, deskH, -hd+0.12, hw-0.14, deskH+0.008, hd-0.12)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.brass.AddBox(sx*hw-0.06*sx, deskH-0.055, sz*hd-0.06*sz, sx*hw+0.006*sx, deskH+0.006, sz*hd+0.006*sz)
		}
	}

	// Rear raised pigeonhole chart gallery hutch with brass rail.
	hutchH := 0.26
	bs.walnut.AddBox(-hw+0.04, deskH, -hd+0.04, hw-0.04, deskH+hutchH, -hd+0.24)
	bs.brass.AddCylinderBetween([3]float64{-hw + 0.08, deskH + hutchH + 0.06, -hd + 0.14}, [3]float64{hw - 0.08, deskH + hutchH + 0.06, -hd + 0.14}, 0.010, 0.010, 8, true, true)
	for i := range 5 {
		px := -hw + 0.12 + (w-0.24)*float64(i)/4.0
		bs.brass.AddCylinder(px, deskH+hutchH, -hd+0.14, 0.010, 0.008, 0.06, 8, true, true)
	}

	// Unrolled parchment star chart pinned by 4 brass weights & celestial overlay markings.
	chartYaw := rng.RangeF(-0.08, 0.08)
	bs.parchment.AddOrientedBox([3]float64{-0.06, deskH + 0.014, 0.06}, [3]float64{0.92, 0.012, 0.62}, 0, chartYaw, 0)
	bs.navyEnamel.AddOrientedBox([3]float64{-0.06, deskH + 0.022, 0.06}, [3]float64{0.46, 0.004, 0.46}, 0, chartYaw, 0)
	bs.brass.AddTorus([3]float64{-0.06, deskH + 0.026, 0.06}, 0.21, 0.006, 24, 6, 0, chartYaw, 0)
	for _, cx := range []float64{-0.46, 0.34} {
		for _, cz := range []float64{-0.20, 0.32} {
			bs.brass.AddCylinder(cx, deskH+0.020, cz, 0.028, 0.022, 0.028, 12, true, true)
		}
	}

	// Rolled parchment star-chart scrolls on the right side & open leather logbook on left.
	for i := range 3 {
		rz := -0.14 + float64(i)*0.11 + rng.RangeF(-0.01, 0.01)
		bs.parchment.AddCylinderBetween([3]float64{0.52, deskH + 0.036, rz}, [3]float64{0.92, deskH + 0.036, rz + 0.05}, 0.032, 0.032, 12, true, true)
		bs.brass.AddCylinderBetween([3]float64{0.70, deskH + 0.036, rz + 0.022}, [3]float64{0.74, deskH + 0.036, rz + 0.028}, 0.035, 0.035, 12, true, true)
	}
	// Brass divider compass & optical magnifying glass on the map.
	bs.brass.AddCylinderBetween([3]float64{-0.68, deskH + 0.024, 0.14}, [3]float64{-0.56, deskH + 0.024, 0.24}, 0.012, 0.010, 8, true, true)
	bs.brass.AddTorus([3]float64{-0.50, deskH + 0.024, 0.29}, 0.068, 0.009, 20, 6, 0, 0, 0)
	bs.opticalGlass.AddCylinder(-0.50, deskH+0.020, 0.29, 0.060, 0.060, 0.010, 16, true, true)

	// Articulated brass astronomer's desk lamp with glowing warm emissive shade.
	lampX, lampZ := -0.74, -0.24
	bs.brass.AddCylinder(lampX, deskH+0.008, lampZ, 0.11, 0.09, 0.04, 16, true, true)
	joint1 := [3]float64{lampX, deskH + 0.34, lampZ - 0.04}
	joint2 := [3]float64{lampX + 0.18, deskH + 0.56, lampZ + 0.12}
	bs.brass.AddCylinderBetween([3]float64{lampX, deskH + 0.04, lampZ}, joint1, 0.016, 0.014, 10, true, true)
	bs.brass.AddSphere(joint1, 0.026, 0.026, 0.026, 8, 10)
	bs.brass.AddCylinderBetween(joint1, joint2, 0.014, 0.012, 10, true, true)
	bs.brass.AddCylinder(joint2[0], joint2[1]-0.09, joint2[2], 0.14, 0.055, 0.11, 16, false, true)
	bs.warmLamp.AddSphere([3]float64{joint2[0], joint2[1] - 0.06, joint2[2]}, 0.055, 0.065, 0.055, 10, 12)
}

// -----------------------------------------------------------------------------
// 5. celestial-globe: Floor-standing deep navy-enamel celestial globe in walnut cradle
// -----------------------------------------------------------------------------

func obsvBuildCelestialGlobe(bs *obsvBuilderSet, _, _, h float64, rng *obsvRNG) {
	// Four turned walnut legs with brass claw ferrules & lower compass stretcher shelf.
	legR := 0.44
	shelfY := 0.26
	ringY := h * 0.62
	for i := range 4 {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		c, s := math.Cos(ang), math.Sin(ang)
		bs.brass.AddCylinder(legR*c, 0, legR*s, 0.042, 0.036, 0.07, 10, true, true)
		bs.walnut.AddCylinderBetween([3]float64{legR * c, 0.07, legR * s}, [3]float64{0.48 * c, ringY, 0.48 * s}, 0.036, 0.032, 10, true, true)
		bs.walnut.AddBeamBetween([3]float64{0, shelfY, 0}, [3]float64{legR * c, shelfY, legR * s}, 0.045, 0.036)
	}

	// Lower compass rose platform with brass compass bezel & optical glass cover.
	bs.walnut.AddCylinder(0, shelfY-0.02, 0, 0.24, 0.24, 0.04, 20, true, true)
	bs.parchment.AddCylinder(0, shelfY+0.02, 0, 0.17, 0.17, 0.012, 20, true, true)
	bs.brass.AddTorus([3]float64{0, shelfY + 0.032, 0}, 0.175, 0.016, 24, 6, 0, 0, 0)
	bs.opticalGlass.AddCylinder(0, shelfY+0.034, 0, 0.165, 0.165, 0.008, 18, true, true)

	// Wide horizontal engraved horizon ring (walnut + parchment zodiac band + brass trim).
	bs.walnut.AddFlatRing([3]float64{0, ringY, 0}, 0.44, 0.58, 0.042, 32, 0, 0, 0)
	bs.parchment.AddFlatRing([3]float64{0, ringY + 0.022, 0}, 0.455, 0.565, 0.008, 32, 0, 0, 0)
	bs.brass.AddTorus([3]float64{0, ringY, 0}, 0.585, 0.014, 32, 6, 0, 0, 0)

	// Calibrated vertical brass meridian ring & polar axis.
	globeCenter := [3]float64{0, ringY, 0}
	globeR := 0.39
	tilt := 0.41 // 23.5 deg axial obliquity
	yaw := rng.RangeF(-0.35, 0.35)
	bs.brass.AddFlatRing(globeCenter, globeR+0.025, globeR+0.068, 0.024, 36, math.Pi*0.5, yaw, 0)
	bs.brass.AddCylinder(0, shelfY+0.04, 0, 0.024, 0.024, ringY-globeR-0.068-shelfY, 12, true, true)

	// Deep navy enamel celestial sphere with golden brass ecliptic & equator bands.
	bs.navyEnamel.AddSphere(globeCenter, globeR, globeR, globeR, 18, 28)
	bs.brass.AddTorus(globeCenter, globeR+0.006, 0.009, 32, 6, tilt, yaw, 0)
	bs.brass.AddTorus(globeCenter, globeR+0.006, 0.007, 32, 6, -tilt*0.5, yaw+0.6, 0)

	// Glowing constellation stars scattered across the celestial sphere surface.
	for range 28 {
		u := rng.RangeF(-0.92, 0.92)
		theta := rng.RangeF(0, 2.0*math.Pi)
		rHoriz := math.Sqrt(max(0, 1.0-u*u))
		sp := [3]float64{
			globeCenter[0] + (globeR+0.008)*rHoriz*math.Cos(theta),
			globeCenter[1] + (globeR+0.008)*u,
			globeCenter[2] + (globeR+0.008)*rHoriz*math.Sin(theta),
		}
		bs.starProjector.AddSphere(sp, 0.011, 0.011, 0.011, 6, 8)
	}

	// Polar brass finials & small warm horizon reading sconce.
	poleTop := obsvVecAdd(globeCenter, obsvRotEuler([3]float64{0, globeR + 0.09, 0}, tilt, yaw, 0))
	poleBot := obsvVecAdd(globeCenter, obsvRotEuler([3]float64{0, -globeR - 0.09, 0}, tilt, yaw, 0))
	bs.brass.AddCylinderBetween(poleBot, poleTop, 0.012, 0.012, 10, true, true)
	bs.brass.AddSphere(poleTop, 0.026, 0.026, 0.026, 8, 10)
	bs.warmLamp.AddSphere([3]float64{0, ringY + globeR + 0.095, 0}, 0.028, 0.028, 0.028, 8, 10)
}

// -----------------------------------------------------------------------------
// 6. lens-cabinet: Glazed dark-walnut optical lens & eyepiece vitrine cabinet
// -----------------------------------------------------------------------------

func obsvBuildLensCabinet(bs *obsvBuilderSet, w, d, h float64, rng *obsvRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := 0.12
	lowerH := h * 0.34
	corniceH := 0.14

	// Stepped walnut & brass base plinth.
	bs.walnut.AddBox(-hw-0.02, 0, -hd-0.02, hw+0.02, plinthH, hd+0.02)
	bs.brass.AddBox(-hw-0.025, plinthH-0.02, -hd-0.025, hw+0.025, plinthH, hd+0.025)

	// Lower paneled storage cupboard with double walnut doors & brass ring pulls.
	bs.walnut.AddBox(-hw, plinthH, -hd, hw, lowerH, hd)
	bs.walnut.AddBox(-hw+0.06, plinthH+0.05, hd, -0.02, lowerH-0.05, hd+0.028)
	bs.walnut.AddBox(0.02, plinthH+0.05, hd, hw-0.06, lowerH-0.05, hd+0.028)
	bs.brass.AddTorus([3]float64{-0.09, 0.5 * (plinthH + lowerH), hd + 0.04}, 0.028, 0.007, 14, 6, math.Pi*0.5, 0, 0)
	bs.brass.AddTorus([3]float64{0.09, 0.5 * (plinthH + lowerH), hd + 0.04}, 0.028, 0.007, 14, 6, math.Pi*0.5, 0, 0)
	// Counter ledge between lower cupboard and upper vitrine.
	bs.walnut.AddBox(-hw-0.03, lowerH, -hd-0.02, hw+0.03, lowerH+0.05, hd+0.04)

	// Upper glazed display vitrine shell: back, velvet lining, side stiles, cornice.
	vitBot := lowerH + 0.05
	vitTop := h - corniceH
	bs.walnut.AddBox(-hw, vitBot, -hd, hw, vitTop, -hd+0.05)
	bs.velvet.AddBox(-hw+0.06, vitBot+0.02, -hd+0.05, hw-0.06, vitTop-0.02, -hd+0.075)
	// Side walnut frames & glass panels.
	for _, side := range []float64{-1, 1} {
		x0 := side * (hw - 0.05)
		x1 := side * hw
		bs.walnut.AddBox(x0, vitBot, -hd, x1, vitTop, -hd+0.10)
		bs.walnut.AddBox(x0, vitBot, hd-0.10, x1, vitTop, hd)
		bs.opticalGlass.AddBox(0.5*(x0+x1)-0.008, vitBot+0.04, -hd+0.10, 0.5*(x0+x1)+0.008, vitTop-0.04, hd-0.10)
	}
	// Front glazed double doors with center mullion & brass lock escutcheon.
	bs.walnut.AddBox(-0.03, vitBot, hd-0.04, 0.03, vitTop, hd)
	bs.brass.AddBox(-0.022, 0.5*(vitBot+vitTop)-0.06, hd, 0.022, 0.5*(vitBot+vitTop)+0.06, hd+0.018)
	bs.opticalGlass.AddBox(-hw+0.06, vitBot+0.04, hd-0.022, -0.03, vitTop-0.04, hd-0.008)
	bs.opticalGlass.AddBox(0.03, vitBot+0.04, hd-0.022, hw-0.06, vitTop-0.04, hd-0.008)

	// Interior walnut shelves stocked with brass eyepiece tubes, objective lens cells, and optical prisms.
	shelves := 3
	shelfStep := (vitTop - vitBot) / float64(shelves+1)
	for s := range shelves {
		sy := vitBot + shelfStep*float64(s+1)
		bs.walnut.AddBox(-hw+0.05, sy-0.015, -hd+0.075, hw-0.05, sy+0.015, hd-0.05)
		// Populate each shelf with optical lenses & brass instrument tubes.
		items := 5
		for k := range items {
			ix := -hw + 0.22 + (w-0.44)*float64(k)/float64(items-1) + rng.RangeF(-0.015, 0.015)
			iz := rng.RangeF(-0.06, 0.06)
			switch (s + k) % 3 {
			case 0:
				// Brass-mounted spare objective lens standing upright in a cradle.
				bs.walnut.AddBox(ix-0.06, sy+0.015, iz-0.04, ix+0.06, sy+0.045, iz+0.04)
				bs.brass.AddTorus([3]float64{ix, sy + 0.125, iz}, 0.085, 0.014, 18, 6, math.Pi*0.5, 0, 0)
				bs.opticalGlass.AddCylinderBetween([3]float64{ix, sy + 0.125, iz - 0.012}, [3]float64{ix, sy + 0.125, iz + 0.012}, 0.074, 0.074, 16, true, true)
			case 1:
				// Upright brass ocular eyepiece & Barlow barrel.
				bs.brass.AddCylinder(ix, sy+0.015, iz, 0.036, 0.032, 0.12, 12, true, true)
				bs.steel.AddCylinder(ix, sy+0.135, iz, 0.028, 0.028, 0.06, 12, true, true)
				bs.opticalGlass.AddCylinder(ix, sy+0.195, iz, 0.022, 0.022, 0.012, 10, true, true)
			default:
				// Brass sextant / prism calibration block.
				bs.brass.AddCylinder(ix, sy+0.015, iz, 0.055, 0.045, 0.035, 12, true, true)
				bs.opticalGlass.AddOrientedBox([3]float64{ix, sy + 0.095, iz}, [3]float64{0.075, 0.085, 0.075}, 0, 0.55, 0)
			}
		}
	}

	// Crown walnut cornice molding & warm interior vitrine display strip light.
	bs.walnut.AddBox(-hw-0.04, vitTop, -hd-0.03, hw+0.04, h-0.05, hd+0.04)
	bs.walnut.AddBox(-hw-0.06, h-0.05, -hd-0.05, hw+0.06, h, hd+0.06)
	bs.brass.AddBox(-hw-0.03, vitTop-0.02, hd+0.01, hw+0.03, vitTop+0.01, hd+0.045)
	bs.warmLamp.AddBox(-hw+0.12, vitTop-0.035, -hd+0.14, hw-0.12, vitTop-0.008, -hd+0.20)
}

// -----------------------------------------------------------------------------
// 7. astrolabe-pedestal: Monumental brass armillary astrolabe on travertine column
// -----------------------------------------------------------------------------

func obsvBuildAstrolabePedestal(bs *obsvBuilderSet, _, _, h float64, rng *obsvRNG) {
	plinthH := h * 0.48
	yaw := rng.RangeF(-0.35, 0.35)
	alidadeAng := rng.RangeF(0.35, 1.15)

	// Stepped octagonal carved travertine plinth & fluted column shaft.
	bs.travertine.AddCylinder(0, 0, 0, 0.54, 0.50, 0.14, 8, true, true)
	bs.travertine.AddCylinder(0, 0.14, 0, 0.44, 0.40, 0.12, 8, true, true)
	bs.travertine.AddCylinder(0, 0.26, 0, 0.27, 0.24, plinthH-0.38, 16, true, true)
	// Vertical travertine flutes & brass astragal collar rings.
	for i := range 8 {
		ang := 2.0 * math.Pi * float64(i) / 8.0
		a := [3]float64{0.27 * math.Cos(ang), 0.28, 0.27 * math.Sin(ang)}
		c := [3]float64{0.24 * math.Cos(ang), plinthH - 0.14, 0.24 * math.Sin(ang)}
		bs.brass.AddCylinderBetween(a, c, 0.014, 0.012, 6, true, true)
	}
	bs.travertine.AddCylinder(0, plinthH-0.12, 0, 0.36, 0.42, 0.12, 8, true, true)
	// Brass dedication plaque on the front face of the plinth.
	bs.brass.AddBox(-0.18, 0.38, 0.26, 0.18, 0.58, 0.285)

	// Glowing warm astral uplight collar & brass cradle supporting the armillary sphere.
	bs.warmLamp.AddTorus([3]float64{0, plinthH + 0.015, 0}, 0.26, 0.018, 24, 6, 0, 0, 0)
	bs.brass.AddCylinder(0, plinthH, 0, 0.16, 0.10, 0.16, 16, true, true)

	// Nested engraved brass armillary astrolabe rings (meridian, horizon, equator, ecliptic, colures).
	sphereR := (h - plinthH - 0.26) * 0.50
	center := [3]float64{0, plinthH + 0.16 + sphereR, 0}

	bs.brass.AddFlatRing(center, sphereR-0.04, sphereR, 0.028, 36, math.Pi*0.5, yaw, 0)
	bs.brass.AddFlatRing(center, sphereR-0.04, sphereR, 0.024, 36, 0, yaw, 0)
	bs.brass.AddFlatRing(center, sphereR*0.86-0.03, sphereR*0.86, 0.024, 36, 0.41, yaw, 0)
	bs.brass.AddFlatRing(center, sphereR*0.76-0.026, sphereR*0.76, 0.022, 32, math.Pi*0.5, yaw+math.Pi*0.5, 0)
	// Wide oblique ecliptic zodiac band in navy enamel edged with brass.
	bs.navyEnamel.AddFlatRing(center, sphereR*0.92-0.018, sphereR*0.92, 0.075, 36, -0.41, yaw+0.4, 0)
	bs.brass.AddTorus(center, sphereR*0.92, 0.010, 36, 6, -0.41, yaw+0.4, 0)

	// Rotating alidade sighting rule with twin pinnule vanes & central polar axis arrow.
	aDir := obsvRotEuler([3]float64{math.Cos(alidadeAng), math.Sin(alidadeAng), 0}, 0, yaw, 0)
	pA := obsvVecAdd(center, obsvVecScale(aDir, -sphereR*0.92))
	pB := obsvVecAdd(center, obsvVecScale(aDir, sphereR*0.92))
	bs.brass.AddBeamBetween(pA, pB, 0.032, 0.016)
	bs.brass.AddCylinderBetween(
		obsvVecAdd(center, obsvRotEuler([3]float64{0, -sphereR * 1.12, 0}, 0.41, yaw, 0)),
		obsvVecAdd(center, obsvRotEuler([3]float64{0, sphereR * 1.12, 0}, 0.41, yaw, 0)),
		0.014, 0.014, 10, true, true,
	)

	// Central glowing astral focal lens & star projector core.
	bs.opticalGlass.AddSphere(center, 0.095, 0.095, 0.095, 12, 16)
	bs.starProjector.AddSphere(center, 0.056, 0.056, 0.056, 10, 12)
}

// -----------------------------------------------------------------------------
// 8. observatory-rotunda: Assembled observatory rotunda combining multiple props
// -----------------------------------------------------------------------------

func obsvBuildObservatoryRotunda(bs *obsvBuilderSet, w, d, h float64, rng *obsvRNG) {
	floorR := min(w, d) * 0.48
	floorH := 0.16

	// Circular inlaid travertine & dark-walnut observatory rotunda floor deck with brass meridian inlay.
	bs.travertine.AddCylinder(0, 0, 0, floorR, floorR, floorH, 32, true, true)
	bs.walnut.AddFlatRing([3]float64{0, floorH + 0.004, 0}, 1.45, floorR-0.45, 0.008, 32, 0, 0, 0)
	bs.brass.AddTorus([3]float64{0, floorH + 0.010, 0}, 1.45, 0.018, 32, 6, 0, 0, 0)
	bs.brass.AddTorus([3]float64{0, floorH + 0.010, 0}, floorR-0.45, 0.022, 32, 6, 0, 0, 0)
	// Brass meridian & cardinal compass lines inlaid across the rotunda floor.
	bs.brass.AddBox(-0.04, floorH+0.004, -floorR+0.25, 0.04, floorH+0.014, floorR-0.25)
	bs.brass.AddBox(-floorR+0.25, floorH+0.004, -0.04, floorR-0.25, floorH+0.014, 0.04)

	// 1. Overhead observatory dome-arch bay framing the rear hemisphere.
	var dome obsvBuilderSet
	obsvBuildDomeArch(&dome, 6.40, 5.20, 4.80, rng)
	obsvAppendSet(bs, &dome, [3]float64{0, floorH, -0.35}, 0, 0, 0, 1.08)

	// 2. Centerpiece equatorial refractor telescope on the meridian pier.
	var scope obsvBuilderSet
	obsvBuildRefractorScope(&scope, 1.65, 2.85, 2.65, rng)
	obsvAppendSet(bs, &scope, [3]float64{0, floorH, -0.25}, 0, 0.12, 0, 1.05)

	// 3. Astronomer's star-chart drafting desk in front-left study quadrant.
	var desk obsvBuilderSet
	obsvBuildStarChartDesk(&desk, 2.10, 1.25, 1.55, rng)
	obsvAppendSet(bs, &desk, [3]float64{-2.65, floorH, 1.95}, 0, 0.62, 0, 0.96)

	// 4. Clockwork brass orrery stand in front-right display quadrant.
	var orrery obsvBuilderSet
	obsvBuildOrreryStand(&orrery, 1.45, 1.45, 1.85, rng)
	obsvAppendSet(bs, &orrery, [3]float64{2.65, floorH, 1.75}, 0, -0.45, 0, 0.98)

	// 5. Floor-standing celestial globe flanking left-rear rotunda arc.
	var globe obsvBuilderSet
	obsvBuildCelestialGlobe(&globe, 1.25, 1.25, 1.72, rng)
	obsvAppendSet(bs, &globe, [3]float64{-2.85, floorH, -1.55}, 0, 0.42, 0, 0.96)

	// 6. Glazed walnut optical lens & eyepiece cabinet along right-rear wall.
	var cabinet obsvBuilderSet
	obsvBuildLensCabinet(&cabinet, 1.60, 0.68, 2.25, rng)
	obsvAppendSet(bs, &cabinet, [3]float64{2.95, floorH, -1.65}, 0, -0.78, 0, 0.96)

	// 7. Monumental armillary astrolabe pedestal near the front entrance meridian.
	var astrolabe obsvBuilderSet
	obsvBuildAstrolabePedestal(&astrolabe, 1.20, 1.20, 2.35, rng)
	obsvAppendSet(bs, &astrolabe, [3]float64{0.0, floorH, 3.25}, 0, 0, 0, 0.92)

	// Ensure nominal height reference is honored cleanly.
	_ = h
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with observatory night lighting
// -----------------------------------------------------------------------------

// BuildObservatorySceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated observatory prop GLB asset under style-matched night-study lighting.
func BuildObservatorySceneDoc(glbRelPath string, report ObservatoryReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(3.2, radius*2.45)

	az := 0.52
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.20, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := obsvLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := obsvResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = obsvResolveStyle(DefaultObservatoryStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.05)
	fogMaxOp := float32(0.38)

	modelID := "observatory_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    obsvRoundF32(camX),
			Y:    obsvRoundF32(camY),
			PosZ: obsvRoundF32(camZ),
			RotX: obsvRoundF32(camPitch),
			RotY: obsvRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "observatory_key",
			Name: "Observatory Key Light",
			X:    obsvRoundF32(cx - dist*0.65),
			Y:    obsvRoundF32(cy + dist*1.12),
			PosZ: obsvRoundF32(cz + dist*0.62),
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
			ID:   "starlight_fill",
			Name: "Starlight Dome Fill",
			X:    obsvRoundF32(cx + spanX*0.74),
			Y:    obsvRoundF32(max(2.0, spanY*0.88)),
			PosZ: obsvRoundF32(cz - spanZ*0.56),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     obsvRoundF32(max(16.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Observatory " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Observatory - " + report.Type,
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

// BuildObservatorySceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated observatory asset.
func BuildObservatorySceneYAML(glbRelPath string, report ObservatoryReport) ([]byte, error) {
	doc := BuildObservatorySceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate observatory scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode observatory scene: %w", err)
	}
	return raw, nil
}

func obsvLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(obsvClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func obsvRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
