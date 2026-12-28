package scenetemple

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

// Supported procedural Japanese Edo/Omakase sushi bar and izakaya prop presets
// for BuildSushi.
const (
	SushiTypeHinokiCounter = "hinoki-counter"
	SushiTypeNetaShowcase  = "neta-showcase"
	SushiTypeConveyorBelt  = "conveyor-belt"
	SushiTypeSakeBarShelf  = "sake-bar-shelf"
	SushiTypeNorenEntry    = "noren-entry"
	SushiTypeTatamiBooth   = "tatami-booth"
	SushiTypeLanternRack   = "lantern-rack"
	SushiTypeSushiIzakaya  = "sushi-izakaya"
)

// Supported material and lighting styles for BuildSushi.
const (
	SushiStyleEdomaeHinoki = "edomae-hinoki"
	SushiStyleKyotoLacquer = "kyoto-lacquer"
	SushiStyleNeonShinjuku = "neon-shinjuku"
	SushiStyleModernSlate  = "modern-slate"
)

// Defaults for procedural Japanese sushi bar and izakaya prop generation.
const (
	DefaultSushiType  = SushiTypeHinokiCounter
	DefaultSushiStyle = SushiStyleEdomaeHinoki
	DefaultSushiSeed  = int64(1)
)

// SushiTypes returns all 8 supported sushi bar prop presets in canonical order.
func SushiTypes() []string {
	return []string{
		SushiTypeHinokiCounter,
		SushiTypeNetaShowcase,
		SushiTypeConveyorBelt,
		SushiTypeSakeBarShelf,
		SushiTypeNorenEntry,
		SushiTypeTatamiBooth,
		SushiTypeLanternRack,
		SushiTypeSushiIzakaya,
	}
}

// SushiStyles returns all 4 supported sushi bar styles in canonical order.
func SushiStyles() []string {
	return []string{
		SushiStyleEdomaeHinoki,
		SushiStyleKyotoLacquer,
		SushiStyleNeonShinjuku,
		SushiStyleModernSlate,
	}
}

// SushiOptions configures procedural Japanese Edo/Omakase sushi bar and izakaya
// counter prop generation. Generated assets rest flush on y = 0 with
// deterministic geometry, clean UVs, outward unit normals, tangents, and
// multi-material PBR slots.
type SushiOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// SushiReport summarizes a generated procedural sushi bar prop asset.
type SushiReport struct {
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

type sushDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func sushDefaultDims(preset string) (sushDefaults, bool) {
	switch preset {
	case SushiTypeHinokiCounter:
		return sushDefaults{Width: 2.80, Depth: 1.18, Height: 1.28}, true
	case SushiTypeNetaShowcase:
		return sushDefaults{Width: 1.72, Depth: 0.74, Height: 1.32}, true
	case SushiTypeConveyorBelt:
		return sushDefaults{Width: 3.30, Depth: 1.52, Height: 1.14}, true
	case SushiTypeSakeBarShelf:
		return sushDefaults{Width: 1.98, Depth: 0.60, Height: 2.22}, true
	case SushiTypeNorenEntry:
		return sushDefaults{Width: 2.15, Depth: 0.68, Height: 2.42}, true
	case SushiTypeTatamiBooth:
		return sushDefaults{Width: 2.35, Depth: 1.78, Height: 1.68}, true
	case SushiTypeLanternRack:
		return sushDefaults{Width: 1.78, Depth: 0.64, Height: 2.28}, true
	case SushiTypeSushiIzakaya:
		return sushDefaults{Width: 9.40, Depth: 7.40, Height: 3.45}, true
	default:
		return sushDefaults{}, false
	}
}

type sushStyleSpec struct {
	hinokiRGB     [3]float32
	hinokiRgh     float32
	urushiBlkRGB  [3]float32
	urushiBlkRgh  float32
	urushiVermRGB [3]float32
	urushiVermRgh float32
	glassRGB      [3]float32
	glassAlpha    float32
	ceramicRGB    [3]float32
	ceramicRgh    float32
	tatamiRGB     [3]float32
	tatamiRgh     float32
	norenRGB      [3]float32
	norenRgh      float32
	steelRGB      [3]float32
	steelRgh      float32
	steelMet      float32
	cedarRGB      [3]float32
	cedarRgh      float32
	chochinRGB    [3]float32
	chochinGain   float32
	ledRGB        [3]float32
	ledGain       float32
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

func sushResolveStyle(name string) (string, sushStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultSushiStyle
	}
	switch s {
	case SushiStyleEdomaeHinoki:
		return s, sushStyleSpec{
			hinokiRGB:     [3]float32{0.84, 0.71, 0.50},
			hinokiRgh:     0.58,
			urushiBlkRGB:  [3]float32{0.07, 0.06, 0.06},
			urushiBlkRgh:  0.14,
			urushiVermRGB: [3]float32{0.72, 0.14, 0.10},
			urushiVermRgh: 0.16,
			glassRGB:      [3]float32{0.86, 0.94, 0.96},
			glassAlpha:    0.26,
			ceramicRGB:    [3]float32{0.86, 0.83, 0.76},
			ceramicRgh:    0.24,
			tatamiRGB:     [3]float32{0.68, 0.67, 0.44},
			tatamiRgh:     0.86,
			norenRGB:      [3]float32{0.12, 0.18, 0.34},
			norenRgh:      0.88,
			steelRGB:      [3]float32{0.76, 0.77, 0.79},
			steelRgh:      0.24,
			steelMet:      0.92,
			cedarRGB:      [3]float32{0.24, 0.17, 0.12},
			cedarRgh:      0.78,
			chochinRGB:    [3]float32{1.00, 0.72, 0.38},
			chochinGain:   3.6,
			ledRGB:        [3]float32{1.00, 0.82, 0.54},
			ledGain:       4.2,
			skyZenith:     "#241d17",
			skyHorizon:    "#8f704e",
			skyGround:     "#211811",
			fogColor:      "#6e563c",
			keyHex:        "#ffe4be",
			fillHex:       "#ffbe78",
			ambientHex:    "#695745",
			keyIntensity:  2.40,
			fillIntensity: 0.92,
			ambientInt:    0.46,
			iblInt:        0.56,
			fogDensity:    0.0020,
		}, nil
	case SushiStyleKyotoLacquer:
		return s, sushStyleSpec{
			hinokiRGB:     [3]float32{0.68, 0.53, 0.36},
			hinokiRgh:     0.50,
			urushiBlkRGB:  [3]float32{0.05, 0.04, 0.04},
			urushiBlkRgh:  0.10,
			urushiVermRGB: [3]float32{0.62, 0.09, 0.07},
			urushiVermRgh: 0.12,
			glassRGB:      [3]float32{0.90, 0.92, 0.88},
			glassAlpha:    0.28,
			ceramicRGB:    [3]float32{0.78, 0.74, 0.65},
			ceramicRgh:    0.20,
			tatamiRGB:     [3]float32{0.58, 0.58, 0.37},
			tatamiRgh:     0.84,
			norenRGB:      [3]float32{0.34, 0.11, 0.13},
			norenRgh:      0.86,
			steelRGB:      [3]float32{0.78, 0.72, 0.56},
			steelRgh:      0.26,
			steelMet:      0.90,
			cedarRGB:      [3]float32{0.16, 0.11, 0.08},
			cedarRgh:      0.72,
			chochinRGB:    [3]float32{1.00, 0.54, 0.24},
			chochinGain:   4.0,
			ledRGB:        [3]float32{1.00, 0.68, 0.32},
			ledGain:       4.4,
			skyZenith:     "#1c1311",
			skyHorizon:    "#6e4736",
			skyGround:     "#18100d",
			fogColor:      "#543629",
			keyHex:        "#ffd4a3",
			fillHex:       "#e88a58",
			ambientHex:    "#5c4236",
			keyIntensity:  2.25,
			fillIntensity: 0.96,
			ambientInt:    0.42,
			iblInt:        0.52,
			fogDensity:    0.0024,
		}, nil
	case SushiStyleNeonShinjuku:
		return s, sushStyleSpec{
			hinokiRGB:     [3]float32{0.58, 0.44, 0.30},
			hinokiRgh:     0.64,
			urushiBlkRGB:  [3]float32{0.08, 0.08, 0.11},
			urushiBlkRgh:  0.16,
			urushiVermRGB: [3]float32{0.88, 0.16, 0.26},
			urushiVermRgh: 0.18,
			glassRGB:      [3]float32{0.78, 0.92, 1.00},
			glassAlpha:    0.24,
			ceramicRGB:    [3]float32{0.82, 0.84, 0.86},
			ceramicRgh:    0.22,
			tatamiRGB:     [3]float32{0.54, 0.52, 0.34},
			tatamiRgh:     0.88,
			norenRGB:      [3]float32{0.09, 0.14, 0.32},
			norenRgh:      0.86,
			steelRGB:      [3]float32{0.72, 0.76, 0.82},
			steelRgh:      0.20,
			steelMet:      0.94,
			cedarRGB:      [3]float32{0.14, 0.12, 0.15},
			cedarRgh:      0.76,
			chochinRGB:    [3]float32{1.00, 0.36, 0.24},
			chochinGain:   4.8,
			ledRGB:        [3]float32{0.34, 0.86, 1.00},
			ledGain:       5.2,
			skyZenith:     "#0e1120",
			skyHorizon:    "#3b2345",
			skyGround:     "#100d17",
			fogColor:      "#2c1e38",
			keyHex:        "#ffd2e0",
			fillHex:       "#66d2ff",
			ambientHex:    "#473d59",
			keyIntensity:  2.10,
			fillIntensity: 1.15,
			ambientInt:    0.38,
			iblInt:        0.50,
			fogDensity:    0.0030,
		}, nil
	case SushiStyleModernSlate:
		return s, sushStyleSpec{
			hinokiRGB:     [3]float32{0.74, 0.66, 0.54},
			hinokiRgh:     0.46,
			urushiBlkRGB:  [3]float32{0.13, 0.14, 0.16},
			urushiBlkRgh:  0.22,
			urushiVermRGB: [3]float32{0.54, 0.22, 0.16},
			urushiVermRgh: 0.24,
			glassRGB:      [3]float32{0.84, 0.90, 0.94},
			glassAlpha:    0.22,
			ceramicRGB:    [3]float32{0.32, 0.34, 0.36},
			ceramicRgh:    0.34,
			tatamiRGB:     [3]float32{0.62, 0.61, 0.52},
			tatamiRgh:     0.82,
			norenRGB:      [3]float32{0.18, 0.21, 0.24},
			norenRgh:      0.84,
			steelRGB:      [3]float32{0.80, 0.82, 0.84},
			steelRgh:      0.18,
			steelMet:      0.95,
			cedarRGB:      [3]float32{0.19, 0.20, 0.22},
			cedarRgh:      0.66,
			chochinRGB:    [3]float32{0.98, 0.90, 0.74},
			chochinGain:   3.2,
			ledRGB:        [3]float32{0.96, 0.94, 0.86},
			ledGain:       4.0,
			skyZenith:     "#191d24",
			skyHorizon:    "#6e7782",
			skyGround:     "#1c1f24",
			fogColor:      "#525963",
			keyHex:        "#fff3e0",
			fillHex:       "#a8c0d9",
			ambientHex:    "#545c66",
			keyIntensity:  2.50,
			fillIntensity: 0.90,
			ambientInt:    0.45,
			iblInt:        0.58,
			fogDensity:    0.0018,
		}, nil
	default:
		return "", sushStyleSpec{}, fmt.Errorf("scene: unsupported sushi style %q (want one of: %s)", name, strings.Join(SushiStyles(), ", "))
	}
}

type sushResolvedOpts struct {
	preset  string
	style   string
	palette sushStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims sushDefaults
	seed    int64
}

func sushIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func sushResolveOptions(opts SushiOptions) (sushResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultSushiType
	}
	defs, ok := sushDefaultDims(preset)
	if !ok {
		return sushResolvedOpts{}, fmt.Errorf("scene: unsupported sushi type %q (want one of: %s)", opts.Type, strings.Join(SushiTypes(), ", "))
	}

	styleName, pal, err := sushResolveStyle(opts.Style)
	if err != nil {
		return sushResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !sushIsPosFinite(w) {
		return sushResolvedOpts{}, fmt.Errorf("scene: sushi width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !sushIsPosFinite(d) {
		return sushResolvedOpts{}, fmt.Errorf("scene: sushi depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !sushIsPosFinite(h) {
		return sushResolvedOpts{}, fmt.Errorf("scene: sushi height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultSushiSeed
	}

	return sushResolvedOpts{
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

// sushRNG is a deterministic xorshift64* PRNG for sushi bar prop generation.
type sushRNG struct {
	state uint64
}

func sushNewRNG(seed int64) *sushRNG {
	s := uint64(seed) ^ 0x5355534849424152
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &sushRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *sushRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *sushRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *sushRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

func (r *sushRNG) IntN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// sushMeshBuilder accumulates geometry for one PBR material slot.
type sushMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type sushBuilderSet struct {
	hinoki     sushMeshBuilder
	urushiBlk  sushMeshBuilder
	urushiVerm sushMeshBuilder
	glass      sushMeshBuilder
	ceramic    sushMeshBuilder
	tatami     sushMeshBuilder
	noren      sushMeshBuilder
	steel      sushMeshBuilder
	cedar      sushMeshBuilder
	chochin    sushMeshBuilder
	led        sushMeshBuilder
}

func (bs *sushBuilderSet) AllBuilders() []*sushMeshBuilder {
	return []*sushMeshBuilder{
		&bs.hinoki,
		&bs.urushiBlk,
		&bs.urushiVerm,
		&bs.glass,
		&bs.ceramic,
		&bs.tatami,
		&bs.noren,
		&bs.steel,
		&bs.cedar,
		&bs.chochin,
		&bs.led,
	}
}

func sushClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func sushVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func sushVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func sushVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func sushVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func sushVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func sushVecNorm(a [3]float64) [3]float64 {
	l := sushVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func sushToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func sushRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func sushPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *sushMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := sushVecSub(c, a)
	ac := sushVecSub(d, a)
	cr := sushVecCross(ab, ac)
	if sushVecLen(cr) < 1e-12 {
		return
	}
	n := sushVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := sushToVec3(n)
	b.Pos = append(b.Pos, sushToVec3(a), sushToVec3(c), sushToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv, sushPlanarUV(a, n, uvScale), sushPlanarUV(c, n, uvScale), sushPlanarUV(d, n, uvScale))
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *sushMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := sushVecSub(c, a)
	ad := sushVecSub(e, a)
	cr := sushVecCross(ab, ad)
	if sushVecLen(cr) < 1e-12 {
		b.AddTri(a, c, d, uvScale)
		b.AddTri(a, d, e, uvScale)
		return
	}
	n := sushVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := sushToVec3(n)
	b.Pos = append(b.Pos, sushToVec3(a), sushToVec3(c), sushToVec3(d), sushToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		sushPlanarUV(a, n, uvScale),
		sushPlanarUV(c, n, uvScale),
		sushPlanarUV(d, n, uvScale),
		sushPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *sushMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *sushMeshBuilder) AddOrientedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	xform := func(x, y, z float64) [3]float64 {
		return sushVecAdd(center, sushRotEuler([3]float64{x, y, z}, rx, ry, rz))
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

func (b *sushMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

		n0 := sushVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := sushVecNorm([3]float64{c1 * nr, ny, s1 * nr})

		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, sushToVec3(p00), sushToVec3(p01), sushToVec3(p11), sushToVec3(p10))
			b.Nrm = append(b.Nrm, sushToVec3(n0), sushToVec3(n0), sushToVec3(n1), sushToVec3(n1))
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

func (b *sushMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	axis := sushVecSub(c, a)
	length := sushVecLen(axis)
	if segs < 3 || length < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	dir := sushVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := sushVecNorm(sushVecCross(ref, dir))
	vAxis := sushVecNorm(sushVecCross(dir, uAxis))

	dr := rBot - rTop
	slopeLen := math.Sqrt(length*length + dr*dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	pt := func(origin [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return sushVecAdd(origin, sushVecAdd(sushVecScale(uAxis, r*ca), sushVecScale(vAxis, r*sa)))
	}
	nrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := sushVecAdd(sushVecScale(uAxis, ca), sushVecScale(vAxis, sa))
		return sushVecNorm(sushVecAdd(sushVecScale(rad, nRadial), sushVecScale(dir, nAxial)))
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
			b.Pos = append(b.Pos, sushToVec3(p00), sushToVec3(p10), sushToVec3(p11), sushToVec3(p01))
			b.Nrm = append(b.Nrm, sushToVec3(n0), sushToVec3(n1), sushToVec3(n1), sushToVec3(n0))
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

func (b *sushMeshBuilder) AddLathe(cx, y0, cz float64, profile [][2]float64, segs int, capBot, capTop bool) {
	nPts := len(profile)
	if nPts < 2 || segs < 6 {
		return
	}

	vCoords := make([]float64, nPts)
	for i := 1; i < nPts; i++ {
		dr := profile[i][0] - profile[i-1][0]
		dy := profile[i][1] - profile[i-1][1]
		vCoords[i] = vCoords[i-1] + math.Sqrt(dr*dr+dy*dy)
	}

	profNrm := make([][2]float64, nPts)
	for i := range nPts {
		var dr, dy float64
		switch {
		case i == 0:
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		case i == nPts-1:
			dr = profile[nPts-1][0] - profile[nPts-2][0]
			dy = profile[nPts-1][1] - profile[nPts-2][1]
		default:
			dr = profile[i+1][0] - profile[i-1][0]
			dy = profile[i+1][1] - profile[i-1][1]
		}
		l := math.Sqrt(dr*dr + dy*dy)
		if l < 1e-9 {
			profNrm[i] = [2]float64{1, 0}
		} else {
			profNrm[i] = [2]float64{dy / l, -dr / l}
		}
	}

	for k := 0; k < nPts-1; k++ {
		r0, py0 := profile[k][0], y0+profile[k][1]
		r1, py1 := profile[k+1][0], y0+profile[k+1][1]
		nr0, ny0 := profNrm[k][0], profNrm[k][1]
		nr1, ny1 := profNrm[k+1][0], profNrm[k+1][1]
		vv0, vv1 := float32(vCoords[k]), float32(vCoords[k+1])

		if r0 < 1e-6 && r1 < 1e-6 {
			continue
		}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p00 := [3]float64{cx + r0*c0, py0, cz + r0*s0}
			p10 := [3]float64{cx + r0*c1, py0, cz + r0*s1}
			p11 := [3]float64{cx + r1*c1, py1, cz + r1*s1}
			p01 := [3]float64{cx + r1*c0, py1, cz + r1*s0}

			n00 := sushVecNorm([3]float64{c0 * nr0, ny0, s0 * nr0})
			n10 := sushVecNorm([3]float64{c1 * nr0, ny0, s1 * nr0})
			n11 := sushVecNorm([3]float64{c1 * nr1, ny1, s1 * nr1})
			n01 := sushVecNorm([3]float64{c0 * nr1, ny1, s0 * nr1})

			u0 := float32(float64(i) / float64(segs))
			u1 := float32(float64(i+1) / float64(segs))

			if r0 > 1e-6 && r1 > 1e-6 {
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos, sushToVec3(p00), sushToVec3(p01), sushToVec3(p11), sushToVec3(p10))
				b.Nrm = append(b.Nrm, sushToVec3(n00), sushToVec3(n01), sushToVec3(n11), sushToVec3(n10))
				b.Uv = append(b.Uv,
					math3d.Vec2{X: u0, Y: vv0},
					math3d.Vec2{X: u0, Y: vv1},
					math3d.Vec2{X: u1, Y: vv1},
					math3d.Vec2{X: u1, Y: vv0},
				)
				b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
			} else if r0 > 1e-6 {
				b.AddTri(p00, [3]float64{cx, py1, cz}, p10, 1.0)
			} else if r1 > 1e-6 {
				b.AddTri([3]float64{cx, py0, cz}, p01, p11, 1.0)
			}
		}
	}

	if capBot && profile[0][0] > 1e-6 {
		rB, pyB := profile[0][0], y0+profile[0][1]
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + rB*math.Cos(a0), pyB, cz + rB*math.Sin(a0)}
			p1 := [3]float64{cx + rB*math.Cos(a1), pyB, cz + rB*math.Sin(a1)}
			b.AddTri([3]float64{cx, pyB, cz}, p0, p1, 1.0)
		}
	}
	if capTop && profile[nPts-1][0] > 1e-6 {
		rT, pyT := profile[nPts-1][0], y0+profile[nPts-1][1]
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + rT*math.Cos(a0), pyT, cz + rT*math.Sin(a0)}
			p1 := [3]float64{cx + rT*math.Cos(a1), pyT, cz + rT*math.Sin(a1)}
			b.AddTri([3]float64{cx, pyT, cz}, p1, p0, 1.0)
		}
	}
}

func (b *sushMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return sushVecNorm([3]float64{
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
				b.Pos = append(b.Pos, sushToVec3(p00), sushToVec3(p01), sushToVec3(p11), sushToVec3(p10))
				b.Nrm = append(b.Nrm,
					sushToVec3(nrm(phi0, th0)),
					sushToVec3(nrm(phi0, th1)),
					sushToVec3(nrm(phi1, th1)),
					sushToVec3(nrm(phi1, th0)),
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

func (b *sushMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := sushVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = sushToVec3(n)
		}
	}
}

func (b *sushMeshBuilder) InternalAppendFrom(src *sushMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := sushVecAdd(offset, sushRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := sushVecNorm(sushRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, sushToVec3(pr))
		b.Nrm = append(b.Nrm, sushToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func sushAppendSet(dst, src *sushBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func sushSetBoundsY(bs *sushBuilderSet) (float64, float64) {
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

// BuildSushi generates a deterministic procedural Japanese Edo/Omakase sushi
// bar or izakaya prop asset aligned flush to y = 0 with clean UVs, outward
// unit normals, tangents, and multi-material PBR slots.
func BuildSushi(opts SushiOptions) (*scenemodel.Built, SushiReport, error) {
	norm, err := sushResolveOptions(opts)
	if err != nil {
		return nil, SushiReport{}, err
	}

	rng := sushNewRNG(norm.seed)
	var bs sushBuilderSet

	switch norm.preset {
	case SushiTypeHinokiCounter:
		sushBuildHinokiCounter(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SushiTypeNetaShowcase:
		sushBuildNetaShowcase(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SushiTypeConveyorBelt:
		sushBuildConveyorBelt(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SushiTypeSakeBarShelf:
		sushBuildSakeBarShelf(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SushiTypeNorenEntry:
		sushBuildNorenEntry(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SushiTypeTatamiBooth:
		sushBuildTatamiBooth(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SushiTypeLanternRack:
		sushBuildLanternRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SushiTypeSushiIzakaya:
		sushBuildSushiIzakaya(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := sushSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type sushSlot struct {
		name         string
		builder      *sushMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []sushSlot{
		{
			name:      "hinoki_cypress",
			builder:   &bs.hinoki,
			color:     math3d.Vec4{X: pal.hinokiRGB[0], Y: pal.hinokiRGB[1], Z: pal.hinokiRGB[2], W: 1.0},
			roughness: pal.hinokiRgh,
			metallic:  0.00,
		},
		{
			name:      "urushi_black",
			builder:   &bs.urushiBlk,
			color:     math3d.Vec4{X: pal.urushiBlkRGB[0], Y: pal.urushiBlkRGB[1], Z: pal.urushiBlkRGB[2], W: 1.0},
			roughness: pal.urushiBlkRgh,
			metallic:  0.06,
		},
		{
			name:      "urushi_vermilion",
			builder:   &bs.urushiVerm,
			color:     math3d.Vec4{X: pal.urushiVermRGB[0], Y: pal.urushiVermRGB[1], Z: pal.urushiVermRGB[2], W: 1.0},
			roughness: pal.urushiVermRgh,
			metallic:  0.05,
		},
		{
			name:         "showcase_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: pal.glassAlpha},
			roughness:    0.06,
			metallic:     0.02,
			transmission: 0.78,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "ceramic_stoneware",
			builder:   &bs.ceramic,
			color:     math3d.Vec4{X: pal.ceramicRGB[0], Y: pal.ceramicRGB[1], Z: pal.ceramicRGB[2], W: 1.0},
			roughness: pal.ceramicRgh,
			metallic:  0.03,
		},
		{
			name:      "tatami_straw",
			builder:   &bs.tatami,
			color:     math3d.Vec4{X: pal.tatamiRGB[0], Y: pal.tatamiRGB[1], Z: pal.tatamiRGB[2], W: 1.0},
			roughness: pal.tatamiRgh,
			metallic:  0.00,
		},
		{
			name:        "noren_indigo",
			builder:     &bs.noren,
			color:       math3d.Vec4{X: pal.norenRGB[0], Y: pal.norenRGB[1], Z: pal.norenRGB[2], W: 1.0},
			roughness:   pal.norenRgh,
			metallic:    0.00,
			doubleSided: true,
		},
		{
			name:      "brushed_steel",
			builder:   &bs.steel,
			color:     math3d.Vec4{X: pal.steelRGB[0], Y: pal.steelRGB[1], Z: pal.steelRGB[2], W: 1.0},
			roughness: pal.steelRgh,
			metallic:  pal.steelMet,
		},
		{
			name:      "dark_cedar",
			builder:   &bs.cedar,
			color:     math3d.Vec4{X: pal.cedarRGB[0], Y: pal.cedarRGB[1], Z: pal.cedarRGB[2], W: 1.0},
			roughness: pal.cedarRgh,
			metallic:  0.00,
		},
		{
			name:      "chochin_glow",
			builder:   &bs.chochin,
			color:     math3d.Vec4{X: pal.chochinRGB[0], Y: pal.chochinRGB[1], Z: pal.chochinRGB[2], W: 1.0},
			roughness: 0.36,
			metallic:  0.00,
			emissive: math3d.Vec3{
				X: pal.chochinRGB[0] * pal.chochinGain,
				Y: pal.chochinRGB[1] * pal.chochinGain,
				Z: pal.chochinRGB[2] * pal.chochinGain,
			},
		},
		{
			name:      "led_strip_glow",
			builder:   &bs.led,
			color:     math3d.Vec4{X: pal.ledRGB[0], Y: pal.ledRGB[1], Z: pal.ledRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.ledRGB[0] * pal.ledGain,
				Y: pal.ledRGB[1] * pal.ledGain,
				Z: pal.ledRGB[2] * pal.ledGain,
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
			return nil, SushiReport{}, fmt.Errorf("scene: sushi %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, SushiReport{}, fmt.Errorf("scene: sushi %q produced no geometry", norm.preset)
	}

	nodeName := "sushi_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, SushiReport{}, err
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

	report := SushiReport{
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
// Reusable Sushi Bar & Izakaya Sub-Prop Helpers
// -----------------------------------------------------------------------------

// sushAddChochinLantern builds a ribbed paper chochin lantern with lacquer
// end-caps and a steel hanging bail suspended from topY downward.
func sushAddChochinLantern(bs *sushBuilderSet, cx, topY, cz, radius, bodyH, tiltX, tiltZ float64) {
	var local sushBuilderSet
	capH := bodyH * 0.11
	capR := radius * 0.56
	// Steel hook and cord at the top.
	local.steel.AddCylinder(0, -0.06, 0, 0.004, 0.004, 0.06, 6, false, true)
	local.steel.AddCylinder(0, -0.075, 0, capR*0.45, capR*0.45, 0.012, 10, true, true)
	// Upper black lacquer collar.
	local.urushiBlk.AddCylinder(0, -0.075-capH, 0, capR*1.06, capR, capH, 14, true, true)
	// Ribbed glowing paper body.
	bodyTop := -0.075 - capH
	prof := [][2]float64{
		{capR * 0.98, 0},
		{radius * 0.88, -bodyH * 0.14},
		{radius * 1.00, -bodyH * 0.34},
		{radius * 1.03, -bodyH * 0.50},
		{radius * 1.00, -bodyH * 0.66},
		{radius * 0.88, -bodyH * 0.86},
		{capR * 0.96, -bodyH},
	}
	// Reverse order so lathe goes bottom-to-top for outward normals.
	rev := make([][2]float64, len(prof))
	for i := range prof {
		rev[i] = prof[len(prof)-1-i]
	}
	local.chochin.AddLathe(0, bodyTop, 0, rev, 16, false, false)

	// Thin vermilion decorative bands around the lantern belly.
	for _, frac := range []float64{0.28, 0.72} {
		by := bodyTop - bodyH*frac
		local.urushiVerm.AddCylinder(0, by-0.008, 0, radius*1.02, radius*1.02, 0.016, 16, false, false)
	}
	// Lower lacquer cap and tassel stub.
	botY := bodyTop - bodyH
	local.urushiBlk.AddCylinder(0, botY-capH, 0, capR*0.92, capR*1.04, capH, 14, true, true)
	local.urushiVerm.AddCylinder(0, botY-capH-0.045, 0, 0.010, 0.004, 0.045, 8, true, true)

	sushAppendSet(bs, &local, [3]float64{cx, topY, cz}, tiltX, 0, tiltZ, 1.0)
}

// sushAddSakeTokkuri builds a lathe-turned ceramic sake flask resting on y0.
func sushAddSakeTokkuri(bs *sushBuilderSet, cx, y0, cz, scale float64) {
	prof := [][2]float64{
		{0.026 * scale, 0.000},
		{0.036 * scale, 0.025 * scale},
		{0.040 * scale, 0.068 * scale},
		{0.032 * scale, 0.105 * scale},
		{0.015 * scale, 0.132 * scale},
		{0.014 * scale, 0.155 * scale},
		{0.020 * scale, 0.168 * scale},
	}
	bs.ceramic.AddLathe(cx, y0, cz, prof, 14, true, true)
}

// sushAddOchokoCup builds a small ceramic sake cup resting on y0.
func sushAddOchokoCup(bs *sushBuilderSet, cx, y0, cz, scale float64) {
	prof := [][2]float64{
		{0.014 * scale, 0.000},
		{0.017 * scale, 0.012 * scale},
		{0.023 * scale, 0.032 * scale},
		{0.025 * scale, 0.044 * scale},
	}
	bs.ceramic.AddLathe(cx, y0, cz, prof, 12, true, true)
}

// sushAddIsshobinBottle builds a tall 1.8L Japanese sake bottle resting on y0.
func sushAddIsshobinBottle(bs *sushBuilderSet, cx, y0, cz, scale float64, lacquerBody bool) {
	prof := [][2]float64{
		{0.048 * scale, 0.000},
		{0.052 * scale, 0.012 * scale},
		{0.052 * scale, 0.215 * scale},
		{0.044 * scale, 0.258 * scale},
		{0.019 * scale, 0.305 * scale},
		{0.018 * scale, 0.365 * scale},
		{0.021 * scale, 0.382 * scale},
	}
	if lacquerBody {
		bs.urushiBlk.AddLathe(cx, y0, cz, prof, 14, true, true)
	} else {
		bs.cedar.AddLathe(cx, y0, cz, prof, 14, true, true)
	}
	// Label band and vermilion cap seal.
	bs.ceramic.AddCylinder(cx, y0+0.070*scale, cz, 0.0535*scale, 0.0535*scale, 0.105*scale, 14, false, false)
	bs.urushiVerm.AddCylinder(cx, y0+0.365*scale, cz, 0.020*scale, 0.020*scale, 0.024*scale, 10, true, true)
}

// sushAddSushiGeta builds a wooden sushi serving board with two feet, nigiri
// pieces, ceramic soy dish, and a pair of lacquer chopsticks.
func sushAddSushiGeta(bs *sushBuilderSet, cx, y0, cz, rotY float64, rng *sushRNG) {
	var local sushBuilderSet
	bw, bd, bh := 0.24, 0.14, 0.018
	footH := 0.022
	// Two cross feet under the board.
	local.hinoki.AddBox(-bw*0.36, 0, -bd*0.44, -bw*0.26, footH, bd*0.44)
	local.hinoki.AddBox(bw*0.26, 0, -bd*0.44, bw*0.36, footH, bd*0.44)
	// Main hinoki geta plank.
	local.hinoki.AddBox(-bw*0.5, footH, -bd*0.5, bw*0.5, footH+bh, bd*0.5)

	topY := footH + bh
	// Three nigiri sushi pieces (shari rice base + vermilion maguro/salmon topping).
	for i := -1; i <= 1; i++ {
		nx := float64(i) * 0.068
		nz := rng.RangeF(-0.008, 0.008)
		local.ceramic.AddOrientedBox([3]float64{nx, topY + 0.011, nz}, 0.044, 0.020, 0.024, 0, rng.RangeF(-0.08, 0.08), 0)
		local.urushiVerm.AddOrientedBox([3]float64{nx, topY + 0.024, nz}, 0.052, 0.010, 0.028, 0, rng.RangeF(-0.06, 0.06), 0)
		// Thin nori band on the center piece.
		if i == 0 {
			local.urushiBlk.AddBox(nx-0.006, topY+0.001, nz-0.015, nx+0.006, topY+0.030, nz+0.015)
		}
	}
	// Small soy sauce dish beside the board.
	local.urushiBlk.AddCylinder(bw*0.68, 0, 0.02, 0.026, 0.034, 0.016, 12, true, true)
	// Chopstick rest and lacquer chopsticks.
	local.ceramic.AddBox(-bw*0.44, 0, bd*0.72, -bw*0.32, 0.012, bd*0.86)
	local.urushiVerm.AddCylinderBetween([3]float64{-bw * 0.48, 0.015, bd * 0.76}, [3]float64{bw * 0.44, 0.006, bd * 0.75}, 0.004, 0.0025, 6, true, true)
	local.urushiVerm.AddCylinderBetween([3]float64{-bw * 0.48, 0.015, bd * 0.82}, [3]float64{bw * 0.44, 0.006, bd * 0.83}, 0.004, 0.0025, 6, true, true)

	sushAppendSet(bs, &local, [3]float64{cx, y0, cz}, 0, rotY, 0, 1.0)
}

// sushAddCounterStool builds a Japanese wooden counter stool with slatted
// footrests and an indigo seat cushion resting on y = 0.
func sushAddCounterStool(bs *sushBuilderSet, cx, y0, cz, seatH, rotY float64) {
	var local sushBuilderSet
	legSpread := 0.175
	topSpread := 0.145
	legR := 0.020
	corners := [][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	for _, c := range corners {
		bot := [3]float64{c[0] * legSpread, 0, c[1] * legSpread}
		top := [3]float64{c[0] * topSpread, seatH - 0.035, c[1] * topSpread}
		local.cedar.AddCylinderBetween(bot, top, legR, legR*0.88, 8, true, true)
	}
	// Stretcher rails.
	railY := seatH * 0.30
	local.cedar.AddBox(-legSpread*0.86, railY-0.012, -legSpread*0.86, legSpread*0.86, railY+0.012, -legSpread*0.74)
	local.cedar.AddBox(-legSpread*0.86, railY-0.012, legSpread*0.74, legSpread*0.86, railY+0.012, legSpread*0.86)
	local.cedar.AddBox(-legSpread*0.86, railY-0.012, -legSpread*0.80, -legSpread*0.74, railY+0.012, legSpread*0.80)
	local.cedar.AddBox(legSpread*0.74, railY-0.012, -legSpread*0.80, legSpread*0.86, railY+0.012, legSpread*0.80)
	// Seat frame in hinoki wood.
	local.hinoki.AddBox(-0.19, seatH-0.042, -0.19, 0.19, seatH, 0.19)
	// Indigo cushion pad.
	local.noren.AddBox(-0.175, seatH, -0.175, 0.175, seatH+0.036, 0.175)
	// Low curved backrest rail.
	local.cedar.AddBox(-0.18, seatH, 0.155, -0.15, seatH+0.20, 0.185)
	local.cedar.AddBox(0.15, seatH, 0.155, 0.18, seatH+0.20, 0.185)
	local.hinoki.AddBox(-0.185, seatH+0.13, 0.150, 0.185, seatH+0.21, 0.188)

	sushAppendSet(bs, &local, [3]float64{cx, y0, cz}, 0, rotY, 0, 1.0)
}

// sushAddTableAndon builds a compact wooden frame tabletop paper lamp.
func sushAddTableAndon(bs *sushBuilderSet, cx, y0, cz, scale float64) {
	w := 0.14 * scale
	h := 0.24 * scale
	hw := w * 0.5
	bs.cedar.AddBox(cx-hw-0.01, y0, cz-hw-0.01, cx+hw+0.01, y0+0.018*scale, cz+hw+0.01)
	bs.cedar.AddBox(cx-hw-0.01, y0+h-0.016*scale, cz-hw-0.01, cx+hw+0.01, y0+h, cz+hw+0.01)
	// Four corner posts.
	p := 0.012 * scale
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := cx + sx*hw
			pz := cz + sz*hw
			bs.cedar.AddBox(px-p, y0+0.018*scale, pz-p, px+p, y0+h-0.016*scale, pz+p)
		}
	}
	// Glowing washi lantern core.
	bs.chochin.AddBox(cx-hw*0.86, y0+0.020*scale, cz-hw*0.86, cx+hw*0.86, y0+h-0.018*scale, cz+hw*0.86)
}

// -----------------------------------------------------------------------------
// Preset 1: Hinoki Omakase Counter (`hinoki-counter`)
// -----------------------------------------------------------------------------

func sushBuildHinokiCounter(bs *sushBuilderSet, w, d, h float64, rng *sushRNG) {
	hw := w * 0.5
	counterH := h * 0.72
	slabT := 0.072
	slabFrontZ := 0.18
	slabBackZ := -0.44
	bodyFrontZ := 0.02
	bodyBackZ := -0.36

	// Recessed dark cedar kickplate & lower structural body.
	bs.cedar.AddBox(-hw+0.06, 0, bodyBackZ+0.04, hw-0.06, 0.08, bodyFrontZ-0.06)
	bs.cedar.AddBox(-hw+0.04, 0.08, bodyBackZ, hw-0.04, counterH-slabT, bodyFrontZ)

	// Vertical hinoki slats across the guest-facing front apron.
	slatStep := 0.065
	for x := -hw + 0.07; x <= hw-0.07; x += slatStep {
		bs.hinoki.AddBox(x-0.016, 0.09, bodyFrontZ, x+0.016, counterH-slabT-0.02, bodyFrontZ+0.022)
	}
	// Under-counter recessed LED strip casting warm glow onto the front apron.
	bs.led.AddBox(-hw+0.06, counterH-slabT-0.022, bodyFrontZ+0.018, hw-0.06, counterH-slabT-0.004, bodyFrontZ+0.042)

	// Brushed steel guest footrest bar and brackets along the front.
	bs.steel.AddCylinderBetween([3]float64{-hw + 0.14, 0.21, bodyFrontZ + 0.13}, [3]float64{hw - 0.14, 0.21, bodyFrontZ + 0.13}, 0.018, 0.018, 12, true, true)
	for _, bx := range []float64{-hw + 0.24, 0, hw - 0.24} {
		bs.steel.AddCylinderBetween([3]float64{bx, 0.21, bodyFrontZ}, [3]float64{bx, 0.21, bodyFrontZ + 0.13}, 0.012, 0.012, 8, true, true)
		bs.steel.AddCylinder(bx, 0, bodyFrontZ+0.13, 0.013, 0.013, 0.21, 8, true, true)
	}

	// Thick solid-slab hinoki cypress countertop.
	bs.hinoki.AddBox(-hw, counterH-slabT, slabBackZ, hw, counterH, slabFrontZ)
	// Raised inner service lip (tsukedai ledge) separating guest dining zone and chef prep zone.
	ledgeY := counterH + 0.065
	bs.hinoki.AddBox(-hw+0.04, counterH, slabBackZ+0.02, hw-0.04, ledgeY, slabBackZ+0.18)
	bs.urushiBlk.AddBox(-hw+0.05, ledgeY, slabBackZ+0.03, hw-0.05, ledgeY+0.012, slabBackZ+0.17)

	// Chef's heavy hinoki cutting board (manaita) and yanagiba knife on the chef side.
	bs.hinoki.AddBox(-0.42, counterH, slabBackZ+0.20, 0.34, counterH+0.044, -0.02)
	// Brushed steel yanagiba blade and wooden handle resting on the cutting board.
	bs.steel.AddOrientedBox([3]float64{0.10, counterH + 0.048, -0.10}, 0.28, 0.004, 0.032, 0, -0.08, 0)
	bs.hinoki.AddOrientedBox([3]float64{-0.10, counterH + 0.052, -0.08}, 0.13, 0.018, 0.022, 0, -0.08, 0)

	// Small countertop glass sneeze-guard / mini neta hood on the left end.
	caseX0, caseX1 := -hw+0.12, -hw+0.96
	bs.cedar.AddBox(caseX0, ledgeY+0.012, slabBackZ+0.03, caseX1, ledgeY+0.036, slabBackZ+0.18)
	bs.glass.AddBox(caseX0+0.02, ledgeY+0.036, slabBackZ+0.03, caseX1-0.02, ledgeY+0.24, slabBackZ+0.042)
	bs.glass.AddBox(caseX0+0.02, ledgeY+0.036, slabBackZ+0.168, caseX1-0.02, ledgeY+0.24, slabBackZ+0.18)
	bs.glass.AddBox(caseX0+0.02, ledgeY+0.23, slabBackZ+0.03, caseX1-0.02, ledgeY+0.242, slabBackZ+0.18)
	bs.steel.AddBox(caseX0, ledgeY+0.036, slabBackZ+0.03, caseX0+0.022, ledgeY+0.245, slabBackZ+0.18)
	bs.steel.AddBox(caseX1-0.022, ledgeY+0.036, slabBackZ+0.03, caseX1, ledgeY+0.245, slabBackZ+0.18)

	// Guest place settings: 3 sushi geta boards, sake flasks, and ochoko cups.
	seatXs := []float64{-0.76, 0.02, 0.78}
	for i, sx := range seatXs {
		jitterX := rng.RangeF(-0.04, 0.04)
		sushAddSushiGeta(bs, sx+jitterX, counterH, 0.02, rng.RangeF(-0.06, 0.06), rng)
		sushAddOchokoCup(bs, sx+0.20, counterH, -0.02, 1.0)
		if i != 1 {
			sushAddSakeTokkuri(bs, sx+0.26, counterH, -0.07, 1.0)
		}
		// Guest counter stools tucked along the front (+Z).
		sushAddCounterStool(bs, sx+rng.RangeF(-0.03, 0.03), 0, slabFrontZ+0.24, counterH*0.66, rng.RangeF(-0.18, 0.18))
	}

	// Tabletop andon lamp at the right end of the counter.
	sushAddTableAndon(bs, hw-0.18, ledgeY+0.012, slabBackZ+0.10, 1.05)

	// Woven bamboo sushi rolling mat (makisu) and soy pitcher on chef prep edge.
	bs.tatami.AddBox(0.54, counterH, slabBackZ+0.21, 0.80, counterH+0.010, slabBackZ+0.39)
	sushAddSakeTokkuri(bs, 0.94, counterH, slabBackZ+0.28, 0.85)
}

// -----------------------------------------------------------------------------
// Preset 2: Refrigerated Neta Glass Showcase (`neta-showcase`)
// -----------------------------------------------------------------------------

func sushBuildNetaShowcase(bs *sushBuilderSet, w, d, h float64, rng *sushRNG) {
	hw := w * 0.5
	hd := d * 0.5
	deckY := h * 0.64

	// Base chilled counter cabinet in dark cedar with slatted front and steel kickplate.
	bs.steel.AddBox(-hw+0.05, 0, -hd+0.05, hw-0.05, 0.06, hd-0.05)
	bs.cedar.AddBox(-hw+0.03, 0.06, -hd+0.03, hw-0.03, deckY-0.05, hd-0.03)
	for x := -hw + 0.08; x <= hw-0.08; x += 0.068 {
		bs.hinoki.AddBox(x-0.016, 0.08, hd-0.03, x+0.016, deckY-0.06, hd-0.008)
	}
	// Solid hinoki counter deck.
	bs.hinoki.AddBox(-hw, deckY-0.05, -hd, hw, deckY, hd)

	// Neta refrigerated glass case sitting atop the deck.
	caseX0, caseX1 := -hw+0.08, hw-0.08
	caseZ0, caseZ1 := -hd+0.10, hd-0.10
	caseBaseY := deckY + 0.065
	caseTopY := h

	// Stainless steel refrigeration tray & right-side compressor housing.
	compX0 := caseX1 - 0.24
	bs.steel.AddBox(caseX0, deckY, caseZ0, caseX1, caseBaseY, caseZ1)
	bs.steel.AddBox(compX0, caseBaseY, caseZ0, caseX1, caseTopY-0.02, caseZ1)
	// Ventilation louvers on compressor side.
	for ly := caseBaseY + 0.05; ly < caseTopY-0.08; ly += 0.032 {
		bs.urushiBlk.AddBox(caseX1-0.004, ly, caseZ0+0.05, caseX1+0.006, ly+0.012, caseZ1-0.05)
	}
	// Digital temperature readout glow strip on compressor front.
	bs.led.AddBox(compX0+0.04, caseTopY-0.12, caseZ1-0.005, caseX1-0.04, caseTopY-0.075, caseZ1+0.008)

	// Internal chilled display deck with hinoki slats and ceramic neta trays.
	dispX0, dispX1 := caseX0+0.02, compX0-0.02
	bs.hinoki.AddBox(dispX0, caseBaseY, caseZ0+0.03, dispX1, caseBaseY+0.018, caseZ1-0.03)

	// 5 chilled sushi neta trays (maguro, salmon, tai, uni, tamago blocks).
	trayCount := 5
	traySpan := (dispX1 - dispX0 - 0.08) / float64(trayCount)
	for i := range trayCount {
		tx := dispX0 + 0.04 + (float64(i)+0.5)*traySpan
		// Ceramic tray base.
		bs.ceramic.AddBox(tx-traySpan*0.42, caseBaseY+0.018, caseZ0+0.07, tx+traySpan*0.42, caseBaseY+0.034, caseZ1-0.07)
		// Bamboo leaf (baran) / tatami liner.
		bs.tatami.AddBox(tx-traySpan*0.36, caseBaseY+0.034, caseZ0+0.09, tx+traySpan*0.36, caseBaseY+0.040, caseZ1-0.09)
		// Fish neta fillet blocks with slight seeded variation.
		filletH := rng.RangeF(0.026, 0.044)
		if i%2 == 0 {
			bs.urushiVerm.AddOrientedBox([3]float64{tx, caseBaseY + 0.040 + filletH*0.5, 0}, traySpan*0.66, filletH, (caseZ1-caseZ0)*0.56, 0, rng.RangeF(-0.07, 0.07), 0)
		} else {
			bs.hinoki.AddOrientedBox([3]float64{tx, caseBaseY + 0.040 + filletH*0.5, 0}, traySpan*0.66, filletH, (caseZ1-caseZ0)*0.56, 0, rng.RangeF(-0.07, 0.07), 0)
		}
	}

	// Internal overhead LED light bar illuminating the neta display.
	bs.led.AddBox(dispX0+0.03, caseTopY-0.038, -0.025, dispX1-0.03, caseTopY-0.020, 0.025)
	// Steel cooling coil pipe along the upper rear.
	bs.steel.AddCylinderBetween([3]float64{dispX0 + 0.02, caseTopY - 0.055, caseZ0 + 0.05}, [3]float64{dispX1 - 0.02, caseTopY - 0.055, caseZ0 + 0.05}, 0.012, 0.012, 10, true, true)

	// Tempered showcase glass panes (sloped front, flat top, left side, rear sliding doors).
	topZ1 := caseZ1 - 0.11
	// Top glass pane.
	bs.glass.AddBox(dispX0, caseTopY-0.012, caseZ0, compX0, caseTopY, topZ1)
	// Sloped front glass pane.
	fBot := [3]float64{dispX0, caseBaseY, caseZ1}
	fBotR := [3]float64{compX0, caseBaseY, caseZ1}
	fTopR := [3]float64{compX0, caseTopY - 0.008, topZ1}
	fTop := [3]float64{dispX0, caseTopY - 0.008, topZ1}
	bs.glass.AddQuad(fBot, fBotR, fTopR, fTop, 1.0)
	// Left end glass wall.
	bs.glass.AddBox(dispX0, caseBaseY, caseZ0, dispX0+0.010, caseTopY-0.012, topZ1)
	// Rear sliding glass doors (offset slightly in Z).
	midX := 0.5 * (dispX0 + compX0)
	bs.glass.AddBox(dispX0+0.01, caseBaseY, caseZ0+0.010, midX+0.02, caseTopY-0.012, caseZ0+0.018)
	bs.glass.AddBox(midX-0.02, caseBaseY, caseZ0+0.022, compX0-0.01, caseTopY-0.012, caseZ0+0.030)

	// Black lacquer frame rails around the glass edges.
	bs.urushiBlk.AddBox(dispX0-0.012, caseTopY-0.018, caseZ0-0.008, compX0+0.008, caseTopY+0.004, caseZ0+0.014)
	bs.urushiBlk.AddBox(dispX0-0.012, caseTopY-0.018, topZ1-0.010, compX0+0.008, caseTopY+0.004, topZ1+0.010)
	bs.urushiBlk.AddBox(dispX0-0.012, caseBaseY, caseZ0-0.008, dispX0+0.012, caseTopY, caseZ0+0.014)
}

// -----------------------------------------------------------------------------
// Preset 3: Kaiten-Zushi Conveyor Belt Counter (`conveyor-belt`)
// -----------------------------------------------------------------------------

func sushBuildConveyorBelt(bs *sushBuilderSet, w, d, h float64, rng *sushRNG) {
	hw := w * 0.5
	hd := d * 0.5
	counterH := h * 0.74
	slabT := 0.055

	// Dark cedar central island base with slatted perimeter apron.
	baseW := hw - 0.14
	baseD := hd - 0.18
	bs.cedar.AddBox(-baseW+0.06, 0, -baseD+0.06, baseW-0.06, 0.08, baseD-0.06)
	bs.cedar.AddBox(-baseW, 0.08, -baseD, baseW, counterH-slabT, baseD)
	for x := -baseW + 0.06; x <= baseW-0.06; x += 0.075 {
		bs.hinoki.AddBox(x-0.016, 0.10, baseD, x+0.016, counterH-slabT-0.02, baseD+0.018)
		bs.hinoki.AddBox(x-0.016, 0.10, -baseD-0.018, x+0.016, counterH-slabT-0.02, -baseD)
	}
	// Under-counter LED strip around front and back perimeter.
	bs.led.AddBox(-baseW+0.04, counterH-slabT-0.022, baseD+0.014, baseW-0.04, counterH-slabT-0.004, baseD+0.036)
	bs.led.AddBox(-baseW+0.04, counterH-slabT-0.022, -baseD-0.036, baseW-0.04, counterH-slabT-0.004, -baseD-0.014)

	// Hinoki dining ledge surrounding the conveyor track.
	bs.hinoki.AddBox(-hw+0.04, counterH-slabT, -hd+0.04, hw-0.04, counterH, hd-0.04)

	// Raised brushed-steel conveyor deck & stadium-shaped track loop.
	trackY := counterH + 0.032
	straightHalf := max(0.35, hw-hd*0.72)
	loopR := max(0.26, hd*0.42)
	beltW := 0.18

	// Steel deck plate inside the oval.
	bs.steel.AddBox(-straightHalf, counterH, -loopR-beltW*0.65, straightHalf, trackY, loopR+beltW*0.65)
	bs.steel.AddCylinder(-straightHalf, counterH, 0, loopR+beltW*0.65, loopR+beltW*0.65, trackY-counterH, 18, true, true)
	bs.steel.AddCylinder(straightHalf, counterH, 0, loopR+beltW*0.65, loopR+beltW*0.65, trackY-counterH, 18, true, true)

	// Central island raised bridge with tea-tap spigots and condiment holders.
	bs.cedar.AddBox(-straightHalf*0.82, trackY, -loopR*0.45, straightHalf*0.82, trackY+0.12, loopR*0.45)
	bs.hinoki.AddBox(-straightHalf*0.85, trackY+0.12, -loopR*0.48, straightHalf*0.85, trackY+0.145, loopR*0.48)
	for _, tx := range []float64{-straightHalf * 0.55, 0, straightHalf * 0.55} {
		// Hot water tea tap spigot.
		bs.steel.AddCylinder(tx, trackY+0.145, 0.04, 0.012, 0.012, 0.11, 8, true, true)
		bs.steel.AddCylinderBetween([3]float64{tx, trackY + 0.24, 0.04}, [3]float64{tx, trackY + 0.21, 0.11}, 0.009, 0.008, 8, true, true)
		// Stacked ceramic tea cups.
		sushAddOchokoCup(bs, tx+0.12, trackY+0.145, -0.02, 1.15)
		sushAddOchokoCup(bs, tx+0.12, trackY+0.185, -0.02, 1.15)
	}

	// Sample stadium path for segmented black lacquer conveyor links and sushi plates.
	straightLen := 2.0 * straightHalf
	arcLen := math.Pi * loopR
	perim := 2.0*straightLen + 2.0*arcLen

	sampleStadium := func(s float64) (px, pz, yaw float64) {
		s = math.Mod(s, perim)
		if s < 0 {
			s += perim
		}
		switch {
		case s < straightLen:
			return -straightHalf + s, loopR, 0
		case s < straightLen+arcLen:
			ang := -math.Pi*0.5 + math.Pi*(s-straightLen)/arcLen
			return straightHalf + loopR*math.Cos(ang), -loopR * math.Sin(ang), ang + math.Pi*0.5
		case s < 2*straightLen+arcLen:
			u := s - (straightLen + arcLen)
			return straightHalf - u, -loopR, math.Pi
		default:
			ang := math.Pi*0.5 + math.Pi*(s-(2*straightLen+arcLen))/arcLen
			return -straightHalf + loopR*math.Cos(ang), -loopR * math.Sin(ang), ang + math.Pi*0.5
		}
	}

	// 42 black lacquer conveyor links around the stadium loop.
	linkCount := 42
	for i := range linkCount {
		s := (float64(i) / float64(linkCount)) * perim
		px, pz, yaw := sampleStadium(s)
		bs.urushiBlk.AddOrientedBox([3]float64{px, trackY + 0.010, pz}, 0.11, 0.016, beltW, 0, yaw, 0)
	}

	// 12 sushi plates with nigiri/maki pieces riding the conveyor belt.
	plateCount := 12
	phase := rng.RangeF(0, perim/float64(plateCount))
	for i := range plateCount {
		s := phase + (float64(i)/float64(plateCount))*perim
		px, pz, yaw := sampleStadium(s)
		plateY := trackY + 0.018
		// Alternate ceramic stoneware and vermilion lacquer plates.
		if i%3 == 0 {
			bs.urushiVerm.AddCylinder(px, plateY, pz, 0.056, 0.072, 0.016, 14, true, true)
		} else {
			bs.ceramic.AddCylinder(px, plateY, pz, 0.056, 0.072, 0.016, 14, true, true)
		}
		// Pair of nigiri or maki pieces on each plate.
		for _, off := range []float64{-0.022, 0.022} {
			ox := px + off*math.Cos(yaw)
			oz := pz - off*math.Sin(yaw)
			bs.ceramic.AddOrientedBox([3]float64{ox, plateY + 0.025, oz}, 0.036, 0.018, 0.022, 0, yaw, 0)
			if i%2 == 0 {
				bs.urushiVerm.AddOrientedBox([3]float64{ox, plateY + 0.037, oz}, 0.042, 0.009, 0.025, 0, yaw, 0)
			} else {
				bs.urushiBlk.AddCylinder(ox, plateY+0.016, oz, 0.016, 0.016, 0.024, 10, true, true)
			}
		}
		// Transparent hygiene dome on every 4th plate.
		if i%4 == 0 {
			bs.glass.AddCylinder(px, plateY+0.016, pz, 0.068, 0.054, 0.052, 12, false, true)
		}
	}

	// 4 guest counter stools along the front (+Z) dining edge.
	for i := range 4 {
		sx := -hw*0.66 + float64(i)*(w*0.66/3.0)
		sushAddCounterStool(bs, sx+rng.RangeF(-0.02, 0.02), 0, hd+0.14, counterH*0.68, rng.RangeF(-0.15, 0.15))
	}
}

// -----------------------------------------------------------------------------
// Preset 4: Back-Bar Sake & Shochu Display Shelf (`sake-bar-shelf`)
// -----------------------------------------------------------------------------

func sushBuildSakeBarShelf(bs *sushBuilderSet, w, d, h float64, rng *sushRNG) {
	hw := w * 0.5
	hd := d * 0.5
	cabH := h * 0.34
	postT := 0.065

	// Lower lacquer cabinet with recessed kickplate and twin sliding doors.
	bs.cedar.AddBox(-hw+0.04, 0, -hd+0.04, hw-0.04, 0.06, hd-0.06)
	bs.cedar.AddBox(-hw, 0.06, -hd, hw, cabH, hd)
	// Sliding lacquer door panels with hinoki pulls.
	bs.urushiBlk.AddBox(-hw+0.06, 0.10, hd-0.015, -0.01, cabH-0.05, hd+0.012)
	bs.urushiBlk.AddBox(0.01, 0.10, hd-0.005, hw-0.06, cabH-0.05, hd+0.020)
	bs.hinoki.AddBox(-0.10, cabH*0.44, hd+0.012, -0.05, cabH*0.60, hd+0.026)
	bs.hinoki.AddBox(0.05, cabH*0.44, hd+0.020, 0.10, cabH*0.60, hd+0.034)
	// Counter ledge atop lower cabinet.
	bs.hinoki.AddBox(-hw-0.02, cabH, -hd-0.01, hw+0.02, cabH+0.042, hd+0.04)

	// Upper shelving frame: 4 dark cedar vertical posts, back slatted screen, top cornice.
	topY := h - 0.08
	for _, sx := range []float64{-hw + postT*0.5, hw - postT*0.5} {
		bs.cedar.AddBox(sx-postT*0.5, cabH+0.042, -hd, sx+postT*0.5, topY, -hd+postT)
		bs.cedar.AddBox(sx-postT*0.5, cabH+0.042, hd-postT, sx+postT*0.5, topY, hd)
	}
	// Back slatted lattice wall.
	bs.cedar.AddBox(-hw+postT, cabH+0.042, -hd, hw-postT, topY, -hd+0.022)
	for x := -hw + 0.12; x <= hw-0.12; x += 0.09 {
		bs.hinoki.AddBox(x-0.012, cabH+0.06, -hd+0.022, x+0.012, topY-0.02, -hd+0.036)
	}
	// Top cornice beam.
	bs.cedar.AddBox(-hw-0.04, topY, -hd-0.02, hw+0.04, h, hd+0.06)

	// 3 tiered hinoki display shelves with recessed LED backlight strips.
	shelfFrac := []float64{0.51, 0.67, 0.83}
	for si, frac := range shelfFrac {
		sy := h * frac
		bs.hinoki.AddBox(-hw+postT, sy-0.030, -hd+0.04, hw-postT, sy, hd-0.03)
		// Warm LED backlight bar tucked behind each shelf.
		bs.led.AddBox(-hw+postT+0.04, sy+0.008, -hd+0.040, hw-postT-0.04, sy+0.026, -hd+0.056)

		// Populate shelf with seeded sake bottles, tokkuri flasks, ochoko cups, and wooden masu boxes.
		itemCount := 7
		span := (w - 2*postT - 0.16) / float64(itemCount)
		for i := range itemCount {
			ix := -hw + postT + 0.08 + (float64(i)+0.5)*span + rng.RangeF(-0.025, 0.025)
			iz := rng.RangeF(-0.05, 0.07)
			choice := (si*3 + i + rng.IntN(3)) % 4
			switch choice {
			case 0:
				sushAddIsshobinBottle(bs, ix, sy, iz, rng.RangeF(0.72, 0.84), true)
			case 1:
				sushAddIsshobinBottle(bs, ix, sy, iz, rng.RangeF(0.70, 0.82), false)
			case 2:
				sushAddSakeTokkuri(bs, ix, sy, iz, rng.RangeF(0.95, 1.15))
				sushAddOchokoCup(bs, ix+0.065, sy, iz+0.04, 1.0)
			default:
				// Wooden hinoki masu sake cup box.
				bs.hinoki.AddBox(ix-0.040, sy, iz-0.040, ix+0.040, sy+0.052, iz+0.040)
				bs.urushiVerm.AddBox(ix-0.032, sy+0.044, iz-0.032, ix+0.032, sy+0.054, iz+0.032)
			}
		}
	}

	// Decorative glass sake carafe & ceramic tea set on the lower counter ledge.
	bs.glass.AddCylinder(-0.38, cabH+0.042, 0.04, 0.048, 0.022, 0.18, 12, true, true)
	sushAddSakeTokkuri(bs, 0.34, cabH+0.042, 0.02, 1.1)
	sushAddOchokoCup(bs, 0.44, cabH+0.042, 0.06, 1.05)

	// Pair of small glowing chochin lanterns suspended from the front cornice corners.
	sushAddChochinLantern(bs, -hw+0.20, topY, hd+0.02, 0.095, 0.22, 0, rng.RangeF(-0.04, 0.04))
	sushAddChochinLantern(bs, hw-0.20, topY, hd+0.02, 0.095, 0.22, 0, rng.RangeF(-0.04, 0.04))
}

// -----------------------------------------------------------------------------
// Preset 5: Traditional Noren Entry Portal (`noren-entry`)
// -----------------------------------------------------------------------------

func sushBuildNorenEntry(bs *sushBuilderSet, w, d, h float64, rng *sushRNG) {
	hw := w * 0.5
	hd := d * 0.5
	postW := 0.13
	postX := hw - 0.22
	lintelY := h - 0.44

	// Stone/ceramic plinth bases for both main posts.
	for _, sx := range []float64{-postX, postX} {
		bs.ceramic.AddBox(sx-postW*0.72, 0, -postW*0.72, sx+postW*0.72, 0.10, postW*0.72)
		bs.cedar.AddBox(sx-postW*0.5, 0.10, -postW*0.5, sx+postW*0.5, lintelY+0.12, postW*0.5)
	}

	// Upper header lintel beam and decorative transoms.
	bs.cedar.AddBox(-hw+0.06, lintelY, -postW*0.58, hw-0.06, lintelY+0.13, postW*0.58)
	// Slatted hinoki transom lattice above the lintel.
	for x := -postX + 0.10; x <= postX-0.10; x += 0.085 {
		bs.hinoki.AddBox(x-0.015, lintelY+0.13, -0.02, x+0.015, h-0.18, 0.02)
	}

	// Sloped pent awning roof (hisashi) with dark cedar rafters and shingled canopy.
	eaveY := h - 0.22
	ridgeY := h
	bs.cedar.AddOrientedBox([3]float64{0, 0.5 * (eaveY + ridgeY), 0.04}, w+0.06, 0.055, d+0.14, 0.24, 0, 0)
	// Exposed hinoki rafters underneath the awning.
	for x := -hw + 0.12; x <= hw-0.12; x += 0.22 {
		bs.hinoki.AddOrientedBox([3]float64{x, 0.5*(eaveY+ridgeY) - 0.045, 0.04}, 0.036, 0.042, d+0.08, 0.24, 0, 0)
	}
	// Vermilion ridge trim cap.
	bs.urushiVerm.AddBox(-hw-0.03, ridgeY-0.04, -hd*0.55, hw+0.03, ridgeY+0.01, -hd*0.35)

	// Horizontal brushed-steel noren curtain rod and brackets.
	rodY := lintelY - 0.06
	rodZ := postW*0.5 + 0.05
	bs.steel.AddCylinderBetween([3]float64{-postX + 0.06, rodY, rodZ}, [3]float64{postX - 0.06, rodY, rodZ}, 0.014, 0.014, 10, true, true)
	for _, sx := range []float64{-postX + 0.08, postX - 0.08} {
		bs.steel.AddCylinderBetween([3]float64{sx, rodY, 0}, [3]float64{sx, rodY, rodZ}, 0.010, 0.010, 8, true, true)
	}

	// 4 split indigo linen noren curtain panels with subtle seeded drape and vermilion crest medallions.
	panelCount := 4
	totalSpan := (postX - 0.12) * 2.0
	gap := 0.028
	panelW := (totalSpan - gap*float64(panelCount-1)) / float64(panelCount)
	panelH := 0.66
	for i := range panelCount {
		px0 := -totalSpan*0.5 + float64(i)*(panelW+gap)
		px1 := px0 + panelW
		pmx := 0.5 * (px0 + px1)
		sway := rng.RangeF(-0.04, 0.05)
		// Subtle multi-segment curtain drape so it reads as hanging linen.
		segs := 4
		for s := range segs {
			t0 := float64(s) / float64(segs)
			t1 := float64(s+1) / float64(segs)
			yA := rodY - t0*panelH
			yB := rodY - t1*panelH
			zA := rodZ + sway*t0*t0
			zB := rodZ + sway*t1*t1
			bs.noren.AddQuad(
				[3]float64{px0, yB, zB},
				[3]float64{px1, yB, zB},
				[3]float64{px1, yA, zA},
				[3]float64{px0, yA, zA},
				1.0,
			)
		}
		// Vermilion kamon crest medallion on each panel front.
		cy := rodY - panelH*0.48
		cz := rodZ + sway*0.23 + 0.008
		bs.urushiVerm.AddOrientedBox([3]float64{pmx, cy, cz}, 0.095, 0.095, 0.008, 0, 0, math.Pi*0.25)
	}

	// Wooden vertical menu plaque (oshinagaki) mounted on the right post.
	bs.hinoki.AddBox(postX+postW*0.5, 0.96, -0.02, postX+postW*0.5+0.028, 1.56, 0.22)
	bs.urushiBlk.AddBox(postX+postW*0.5+0.028, 1.02, 0.02, postX+postW*0.5+0.034, 1.50, 0.18)

	// Pair of warm glowing chochin lanterns hanging beneath the front eaves.
	sushAddChochinLantern(bs, -postX, eaveY-0.02, hd*0.52, 0.135, 0.34, rng.RangeF(-0.04, 0.04), rng.RangeF(-0.04, 0.04))
	sushAddChochinLantern(bs, postX, eaveY-0.02, hd*0.52, 0.135, 0.34, rng.RangeF(-0.04, 0.04), rng.RangeF(-0.04, 0.04))
}

// -----------------------------------------------------------------------------
// Preset 6: Tatami Horigotatsu Dining Booth (`tatami-booth`)
// -----------------------------------------------------------------------------

func sushBuildTatamiBooth(bs *sushBuilderSet, w, d, h float64, rng *sushRNG) {
	hw := w * 0.5
	hd := d * 0.5
	platH := 0.22

	// Raised dark cedar platform deck with front step.
	bs.cedar.AddBox(-hw, 0, -hd, hw, platH, hd)
	bs.hinoki.AddBox(-hw*0.42, 0, hd, hw*0.42, platH*0.5, hd+0.20)

	// Two woven tatami straw mats inlaid on top of the platform with indigo fabric borders (heri).
	matInset := 0.08
	matH := 0.032
	bs.tatami.AddBox(-hw+matInset, platH, -hd+matInset, -0.015, platH+matH, hd-matInset)
	bs.tatami.AddBox(0.015, platH, -hd+matInset, hw-matInset, platH+matH, hd-matInset)
	// Indigo heri edge bindings around the tatami mats.
	bs.noren.AddBox(-0.018, platH, -hd+matInset, 0.018, platH+matH+0.002, hd-matInset)
	bs.noren.AddBox(-hw+matInset, platH, -hd+matInset-0.024, hw-matInset, platH+matH+0.002, -hd+matInset)
	bs.noren.AddBox(-hw+matInset, platH, hd-matInset, hw-matInset, platH+matH+0.002, hd-matInset+0.024)

	floorY := platH + matH

	// Slatted hinoki privacy partitions along back (-Z) and both sides (-X, +X).
	bs.cedar.AddBox(-hw, platH, -hd, -hw+0.07, h, -hd+0.07)
	bs.cedar.AddBox(hw-0.07, platH, -hd, hw, h, -hd+0.07)
	bs.cedar.AddBox(-hw, platH, hd-0.07, -hw+0.07, h*0.86, hd)
	bs.cedar.AddBox(hw-0.07, platH, hd-0.07, hw, h*0.86, hd)
	// Horizontal rails.
	bs.cedar.AddBox(-hw+0.07, h-0.06, -hd, hw-0.07, h, -hd+0.06)
	bs.cedar.AddBox(-hw+0.07, platH+0.42, -hd, hw-0.07, platH+0.47, -hd+0.05)
	// Vertical hinoki privacy slats along the back wall.
	for x := -hw + 0.14; x <= hw-0.14; x += 0.085 {
		bs.hinoki.AddBox(x-0.016, platH+0.04, -hd+0.015, x+0.016, h-0.06, -hd+0.042)
	}
	// Side privacy slats.
	for z := -hd + 0.14; z <= hd-0.14; z += 0.095 {
		bs.hinoki.AddBox(-hw+0.015, platH+0.04, z-0.015, -hw+0.042, h*0.84, z+0.015)
		bs.hinoki.AddBox(hw-0.042, platH+0.04, z-0.015, hw-0.015, h*0.84, z+0.015)
	}

	// Glowing shoji / washi wall sconce mounted on the rear partition.
	bs.cedar.AddBox(-0.26, h*0.62, -hd+0.042, 0.26, h*0.86, -hd+0.11)
	bs.chochin.AddBox(-0.22, h*0.65, -hd+0.055, 0.22, h*0.83, -hd+0.118)
	// Horizontal kumiko bar across the sconce.
	bs.cedar.AddBox(-0.24, h*0.735, -hd+0.112, 0.24, h*0.750, -hd+0.124)

	// Central low glossy black lacquer chabudai dining table with vermilion trim.
	tabW, tabD, tabH := 1.18, 0.78, 0.36
	for _, sx := range []float64{-tabW * 0.42, tabW * 0.42} {
		for _, sz := range []float64{-tabD * 0.38, tabD * 0.38} {
			bs.urushiBlk.AddBox(sx-0.032, floorY, sz-0.032, sx+0.032, floorY+tabH-0.04, sz+0.032)
		}
	}
	bs.urushiBlk.AddBox(-tabW*0.5, floorY+tabH-0.042, -tabD*0.5, tabW*0.5, floorY+tabH, tabD*0.5)
	bs.urushiVerm.AddBox(-tabW*0.46, floorY+tabH-0.002, -tabD*0.46, tabW*0.46, floorY+tabH+0.004, tabD*0.46)

	tabTopY := floorY + tabH + 0.004
	// Dining props on table: two sushi geta platters, sake tokkuri, cups, and tabletop andon lamp.
	sushAddSushiGeta(bs, -0.26, tabTopY, 0.06, rng.RangeF(-0.08, 0.08), rng)
	sushAddSushiGeta(bs, 0.26, tabTopY, -0.06, math.Pi+rng.RangeF(-0.08, 0.08), rng)
	sushAddSakeTokkuri(bs, 0.0, tabTopY, -0.14, 1.05)
	sushAddOchokoCup(bs, -0.09, tabTopY, -0.18, 1.0)
	sushAddOchokoCup(bs, 0.09, tabTopY, -0.18, 1.0)
	sushAddTableAndon(bs, 0.0, tabTopY, 0.20, 0.90)

	// 4 indigo zabuton floor cushions (2 on left/back, 2 on front/right).
	cushionPos := [][2]float64{{-0.34, -0.58}, {0.34, -0.58}, {-0.34, 0.58}, {0.34, 0.58}}
	for _, cp := range cushionPos {
		cx := cp[0] + rng.RangeF(-0.025, 0.025)
		cz := cp[1] + rng.RangeF(-0.020, 0.020)
		bs.noren.AddOrientedBox([3]float64{cx, floorY + 0.036, cz}, 0.44, 0.072, 0.42, 0, rng.RangeF(-0.10, 0.10), 0)
	}
}

// -----------------------------------------------------------------------------
// Preset 7: Izakaya Chochin Lantern Rack (`lantern-rack`)
// -----------------------------------------------------------------------------

func sushBuildLanternRack(bs *sushBuilderSet, w, d, h float64, rng *sushRNG) {
	hw := w * 0.5
	hd := d * 0.5
	postX := hw - 0.18
	topBeamY := h - 0.26

	// Heavy dark cedar trestle feet and twin vertical posts.
	for _, sx := range []float64{-postX, postX} {
		bs.cedar.AddBox(sx-0.065, 0, -hd, sx+0.065, 0.08, hd)
		bs.cedar.AddBox(sx-0.055, 0.08, -0.055, sx+0.055, topBeamY, 0.055)
		// Diagonal knee braces for stability.
		bs.cedar.AddCylinderBetween([3]float64{sx, 0.08, -hd + 0.08}, [3]float64{sx, 0.46, -0.03}, 0.028, 0.028, 8, true, true)
		bs.cedar.AddCylinderBetween([3]float64{sx, 0.08, hd - 0.08}, [3]float64{sx, 0.46, 0.03}, 0.028, 0.028, 8, true, true)
	}

	// Gabled shingle rain cap across the top of the rack.
	bs.cedar.AddBox(-hw+0.04, topBeamY, -0.07, hw-0.04, topBeamY+0.09, 0.07)
	bs.cedar.AddOrientedBox([3]float64{0, h - 0.08, -0.14}, w+0.06, 0.040, 0.34, -0.32, 0, 0)
	bs.cedar.AddOrientedBox([3]float64{0, h - 0.08, 0.14}, w+0.06, 0.040, 0.34, 0.32, 0, 0)
	bs.urushiVerm.AddBox(-hw-0.04, h-0.03, -0.032, hw+0.04, h+0.01, 0.032)

	// Two horizontal brushed-steel suspension rods for two tiers of chochin lanterns.
	tierYs := []float64{topBeamY - 0.06, topBeamY - 0.68}
	for ti, ty := range tierYs {
		bs.steel.AddCylinderBetween([3]float64{-postX, ty, 0}, [3]float64{postX, ty, 0}, 0.014, 0.014, 10, true, true)
		count := 4
		if ti == 1 {
			count = 3
		}
		span := (postX * 2.0) - 0.28
		for i := range count {
			lx := -span*0.5 + (float64(i)+0.5)*span/float64(count)
			r := rng.RangeF(0.11, 0.135)
			bh := rng.RangeF(0.30, 0.36)
			sushAddChochinLantern(bs, lx, ty, 0, r, bh, rng.RangeF(-0.06, 0.06), rng.RangeF(-0.06, 0.06))
		}
	}

	// Lower wooden menu slat rail (fuda) hanging between the posts.
	railY := 0.72
	bs.cedar.AddBox(-postX+0.05, railY, -0.032, postX-0.05, railY+0.055, 0.032)
	slatCount := 7
	slatSpan := (postX*2.0 - 0.24) / float64(slatCount)
	for i := range slatCount {
		fx := -postX + 0.12 + (float64(i)+0.5)*slatSpan
		fh := rng.RangeF(0.28, 0.34)
		bs.hinoki.AddBox(fx-slatSpan*0.36, railY-fh, -0.012, fx+slatSpan*0.36, railY-0.02, 0.012)
		bs.urushiBlk.AddBox(fx-slatSpan*0.24, railY-fh+0.04, 0.012, fx+slatSpan*0.24, railY-0.06, 0.018)
	}
	// Decorative lower cross-brace.
	bs.hinoki.AddBox(-postX+0.05, 0.24, -0.028, postX-0.05, 0.30, 0.028)
}

// -----------------------------------------------------------------------------
// Preset 8: Complete Composed Sushi Bar & Izakaya Scene (`sushi-izakaya`)
// -----------------------------------------------------------------------------

func sushBuildSushiIzakaya(bs *sushBuilderSet, w, d, h float64, rng *sushRNG) {
	hw := w * 0.5
	hd := d * 0.5
	floorH := 0.10

	// Timber izakaya floorboards & recessed tatami dining edge.
	bs.cedar.AddBox(-hw, 0, -hd, hw, floorH, hd)
	// Rear and left architectural walls with vertical hinoki slat cladding.
	wallT := 0.14
	bs.cedar.AddBox(-hw, floorH, -hd, hw, h, -hd+wallT)
	bs.cedar.AddBox(-hw, floorH, -hd, -hw+wallT, h, hd)
	for x := -hw + 0.24; x <= hw-0.24; x += 0.20 {
		bs.hinoki.AddBox(x-0.032, floorH+0.12, -hd+wallT, x+0.032, h-0.24, -hd+wallT+0.036)
	}
	// Exposed ceiling timber beams and warm pendant lanterns.
	for bz := -hd + 1.1; bz <= hd-1.1; bz += 1.65 {
		bs.cedar.AddBox(-hw+wallT, h-0.18, bz-0.075, hw, h, bz+0.075)
	}
	for _, lx := range []float64{-2.2, 0.0, 2.2} {
		sushAddChochinLantern(bs, lx, h-0.18, -0.6, 0.15, 0.38, 0, rng.RangeF(-0.04, 0.04))
	}

	// 1. Rear-center wall: Tall Sake Bar Display Shelf.
	var sake sushBuilderSet
	sushBuildSakeBarShelf(&sake, 1.98, 0.60, 2.22, rng)
	sushAppendSet(bs, &sake, [3]float64{-1.20, floorH, -hd + 0.56}, 0, 0, 0, 1.0)

	// 2. Center-left hero: Hinoki Omakase Counter facing guests (+Z).
	var counter sushBuilderSet
	sushBuildHinokiCounter(&counter, 2.80, 1.18, 1.28, rng)
	sushAppendSet(bs, &counter, [3]float64{-1.20, floorH, -hd + 2.05}, 0, 0, 0, 1.0)

	// 3. Beside counter: Refrigerated Neta Glass Showcase angled toward center.
	var showcase sushBuilderSet
	sushBuildNetaShowcase(&showcase, 1.72, 0.74, 1.32, rng)
	sushAppendSet(bs, &showcase, [3]float64{1.40, floorH, -hd + 1.65}, 0, -0.22, 0, 1.0)

	// 4. Center-front island: Kaiten-Zushi Conveyor Belt Counter.
	var belt sushBuilderSet
	sushBuildConveyorBelt(&belt, 3.30, 1.52, 1.14, rng)
	sushAppendSet(bs, &belt, [3]float64{-0.95, floorH, 1.15}, 0, 0, 0, 1.0)

	// 5. Right dining zone: Tatami Horigotatsu Booth facing left (-X).
	var booth sushBuilderSet
	sushBuildTatamiBooth(&booth, 2.35, 1.78, 1.68, rng)
	sushAppendSet(bs, &booth, [3]float64{hw - 1.20, floorH, 0.85}, 0, -math.Pi*0.5, 0, 1.0)

	// 6. Front-left entrance: Traditional Noren Entry Portal.
	var noren sushBuilderSet
	sushBuildNorenEntry(&noren, 2.15, 0.68, 2.42, rng)
	sushAppendSet(bs, &noren, [3]float64{-hw + 1.45, floorH, hd - 0.55}, 0, 0, 0, 1.0)

	// 7. Front-right accent: Chochin Lantern & Menu Rack.
	var lanterns sushBuilderSet
	sushBuildLanternRack(&lanterns, 1.78, 0.64, 2.28, rng)
	sushAppendSet(bs, &lanterns, [3]float64{hw - 1.30, floorH, hd - 0.72}, 0, -0.30, 0, 1.0)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with sushi bar lighting
// -----------------------------------------------------------------------------

// BuildSushiSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// sushi bar prop GLB asset under style-matched izakaya lighting.
func BuildSushiSceneDoc(glbRelPath string, report SushiReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.4, radius*2.35)

	az := 0.50
	el := 0.25
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.10, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := sushLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := sushResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = sushResolveStyle(DefaultSushiStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.06)
	fogMaxOp := float32(0.30)

	modelID := "sushi_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    sushRoundF32(camX),
			Y:    sushRoundF32(camY),
			PosZ: sushRoundF32(camZ),
			RotX: sushRoundF32(camPitch),
			RotY: sushRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "sushi_key_light",
			Name: "Sushi Bar Key Light",
			X:    sushRoundF32(cx - dist*0.54),
			Y:    sushRoundF32(cy + dist*1.04),
			PosZ: sushRoundF32(cz + dist*0.56),
			RotX: -0.60,
			RotY: -0.56,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "chochin_warm_fill",
			Name: "Chochin Warm Fill Light",
			X:    sushRoundF32(cx + spanX*0.68),
			Y:    sushRoundF32(max(1.8, spanY*0.86)),
			PosZ: sushRoundF32(cz - spanZ*0.50),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     sushRoundF32(max(14.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Sushi " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Sushi - " + report.Type,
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

// BuildSushiSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated sushi bar prop asset.
func BuildSushiSceneYAML(glbRelPath string, report SushiReport) ([]byte, error) {
	doc := BuildSushiSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate sushi scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode sushi scene: %w", err)
	}
	return raw, nil
}

func sushLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(sushClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func sushRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
