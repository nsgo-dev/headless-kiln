package sceneboxinggen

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

// Supported procedural retro boxing gym, championship ring, heavy bag rack,
// speed-bag platform, and locker bench prop presets for BuildBoxing.
const (
	BoxingTypeBoxingRing    = "boxing-ring"
	BoxingTypeHeavyBagRack  = "heavy-bag-rack"
	BoxingTypeSpeedBagStand = "speed-bag-stand"
	BoxingTypeRoundBellDesk = "round-bell-desk"
	BoxingTypeCornerStool   = "corner-stool"
	BoxingTypeGloveShelf    = "glove-shelf"
	BoxingTypeRingLightsRig = "ring-lights-rig"
	BoxingTypeBoxingGym     = "boxing-gym"
)

// Supported material and arena lighting styles for BuildBoxing.
const (
	BoxingStyleBrooklynGrit     = "brooklyn-grit"
	BoxingStyleChampionshipGold = "championship-gold"
	BoxingStyleCrimsonClub      = "crimson-club"
	BoxingStyleNeonFight        = "neon-fight"
)

// Defaults for procedural retro boxing gym prop generation.
const (
	DefaultBoxingType  = BoxingTypeBoxingRing
	DefaultBoxingStyle = BoxingStyleBrooklynGrit
	DefaultBoxingSeed  = int64(1)
)

// BoxingTypes returns all 8 supported boxing gym prop presets in canonical order.
func BoxingTypes() []string {
	return []string{
		BoxingTypeBoxingRing,
		BoxingTypeHeavyBagRack,
		BoxingTypeSpeedBagStand,
		BoxingTypeRoundBellDesk,
		BoxingTypeCornerStool,
		BoxingTypeGloveShelf,
		BoxingTypeRingLightsRig,
		BoxingTypeBoxingGym,
	}
}

// BoxingStyles returns all 4 supported boxing gym styles in canonical order.
func BoxingStyles() []string {
	return []string{
		BoxingStyleBrooklynGrit,
		BoxingStyleChampionshipGold,
		BoxingStyleCrimsonClub,
		BoxingStyleNeonFight,
	}
}

// BoxingOptions configures procedural retro boxing gym, canvas ring, heavy bag
// rack, speed-bag stand, and locker bench prop generation. Generated assets rest
// flush on y = 0 with deterministic geometry, clean UVs, outward unit normals,
// tangents, and multi-material PBR slots.
type BoxingOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// BoxingReport summarizes a generated procedural boxing gym prop asset.
type BoxingReport struct {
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

type bxngDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func bxngDefaultDims(preset string) (bxngDefaults, bool) {
	switch preset {
	case BoxingTypeBoxingRing:
		return bxngDefaults{Width: 6.40, Depth: 6.40, Height: 2.55}, true
	case BoxingTypeHeavyBagRack:
		return bxngDefaults{Width: 3.20, Depth: 1.55, Height: 2.48}, true
	case BoxingTypeSpeedBagStand:
		return bxngDefaults{Width: 1.25, Depth: 1.35, Height: 2.28}, true
	case BoxingTypeRoundBellDesk:
		return bxngDefaults{Width: 1.85, Depth: 0.92, Height: 1.38}, true
	case BoxingTypeCornerStool:
		return bxngDefaults{Width: 0.95, Depth: 0.95, Height: 0.88}, true
	case BoxingTypeGloveShelf:
		return bxngDefaults{Width: 1.75, Depth: 0.72, Height: 2.05}, true
	case BoxingTypeRingLightsRig:
		return bxngDefaults{Width: 5.80, Depth: 5.80, Height: 4.55}, true
	case BoxingTypeBoxingGym:
		return bxngDefaults{Width: 11.40, Depth: 9.60, Height: 4.70}, true
	default:
		return bxngDefaults{}, false
	}
}

type bxngStyleSpec struct {
	canvasRGB     [3]float32
	canvasRgh     float32
	steelRGB      [3]float32
	steelRgh      float32
	steelMet      float32
	chromeRGB     [3]float32
	chromeRgh     float32
	chromeMet     float32
	crimsonRGB    [3]float32
	crimsonRgh    float32
	cobaltRGB     [3]float32
	cobaltRgh     float32
	ropeRGB       [3]float32
	ropeRgh       float32
	leatherRGB    [3]float32
	leatherRgh    float32
	oakRGB        [3]float32
	oakRgh        float32
	brassRGB      [3]float32
	brassRgh      float32
	brassMet      float32
	floodRGB      [3]float32
	floodGain     float32
	timerRGB      [3]float32
	timerGain     float32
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

func bxngResolveStyle(name string) (string, bxngStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultBoxingStyle
	}
	switch s {
	case BoxingStyleBrooklynGrit:
		return s, bxngStyleSpec{
			canvasRGB:     [3]float32{0.82, 0.78, 0.70},
			canvasRgh:     0.86,
			steelRGB:      [3]float32{0.16, 0.17, 0.19},
			steelRgh:      0.44,
			steelMet:      0.86,
			chromeRGB:     [3]float32{0.76, 0.78, 0.80},
			chromeRgh:     0.20,
			chromeMet:     0.95,
			crimsonRGB:    [3]float32{0.62, 0.10, 0.10},
			crimsonRgh:    0.46,
			cobaltRGB:     [3]float32{0.11, 0.24, 0.56},
			cobaltRgh:     0.46,
			ropeRGB:       [3]float32{0.78, 0.72, 0.60},
			ropeRgh:       0.88,
			leatherRGB:    [3]float32{0.22, 0.11, 0.07},
			leatherRgh:    0.48,
			oakRGB:        [3]float32{0.46, 0.30, 0.16},
			oakRgh:        0.64,
			brassRGB:      [3]float32{0.82, 0.62, 0.24},
			brassRgh:      0.24,
			brassMet:      0.92,
			floodRGB:      [3]float32{1.00, 0.96, 0.88},
			floodGain:     5.4,
			timerRGB:      [3]float32{1.00, 0.28, 0.14},
			timerGain:     4.6,
			skyZenith:     "#16181c",
			skyHorizon:    "#4a3f34",
			skyGround:     "#1d1915",
			fogColor:      "#3a322b",
			keyHex:        "#fff0d8",
			fillHex:       "#8ea8c7",
			ambientHex:    "#584e44",
			keyIntensity:  2.45,
			fillIntensity: 0.90,
			ambientInt:    0.44,
			iblInt:        0.54,
			fogDensity:    0.0022,
		}, nil
	case BoxingStyleChampionshipGold:
		return s, bxngStyleSpec{
			canvasRGB:     [3]float32{0.91, 0.89, 0.84},
			canvasRgh:     0.82,
			steelRGB:      [3]float32{0.12, 0.13, 0.15},
			steelRgh:      0.36,
			steelMet:      0.90,
			chromeRGB:     [3]float32{0.82, 0.83, 0.85},
			chromeRgh:     0.16,
			chromeMet:     0.96,
			crimsonRGB:    [3]float32{0.72, 0.08, 0.12},
			crimsonRgh:    0.40,
			cobaltRGB:     [3]float32{0.09, 0.28, 0.68},
			cobaltRgh:     0.40,
			ropeRGB:       [3]float32{0.88, 0.86, 0.82},
			ropeRgh:       0.84,
			leatherRGB:    [3]float32{0.32, 0.10, 0.08},
			leatherRgh:    0.42,
			oakRGB:        [3]float32{0.56, 0.37, 0.19},
			oakRgh:        0.56,
			brassRGB:      [3]float32{0.92, 0.74, 0.26},
			brassRgh:      0.18,
			brassMet:      0.95,
			floodRGB:      [3]float32{0.98, 0.99, 1.00},
			floodGain:     6.2,
			timerRGB:      [3]float32{1.00, 0.72, 0.16},
			timerGain:     5.0,
			skyZenith:     "#10131a",
			skyHorizon:    "#3d4454",
			skyGround:     "#16171c",
			fogColor:      "#2e3440",
			keyHex:        "#fff7ea",
			fillHex:       "#99b8e0",
			ambientHex:    "#5c5852",
			keyIntensity:  2.70,
			fillIntensity: 0.96,
			ambientInt:    0.46,
			iblInt:        0.60,
			fogDensity:    0.0019,
		}, nil
	case BoxingStyleCrimsonClub:
		return s, bxngStyleSpec{
			canvasRGB:     [3]float32{0.73, 0.67, 0.58},
			canvasRgh:     0.89,
			steelRGB:      [3]float32{0.19, 0.15, 0.14},
			steelRgh:      0.50,
			steelMet:      0.82,
			chromeRGB:     [3]float32{0.68, 0.66, 0.64},
			chromeRgh:     0.26,
			chromeMet:     0.92,
			crimsonRGB:    [3]float32{0.52, 0.06, 0.08},
			crimsonRgh:    0.50,
			cobaltRGB:     [3]float32{0.14, 0.18, 0.36},
			cobaltRgh:     0.50,
			ropeRGB:       [3]float32{0.70, 0.61, 0.48},
			ropeRgh:       0.90,
			leatherRGB:    [3]float32{0.17, 0.08, 0.06},
			leatherRgh:    0.52,
			oakRGB:        [3]float32{0.31, 0.18, 0.11},
			oakRgh:        0.68,
			brassRGB:      [3]float32{0.72, 0.50, 0.21},
			brassRgh:      0.32,
			brassMet:      0.88,
			floodRGB:      [3]float32{1.00, 0.84, 0.58},
			floodGain:     4.8,
			timerRGB:      [3]float32{0.98, 0.14, 0.18},
			timerGain:     4.8,
			skyZenith:     "#191214",
			skyHorizon:    "#522c28",
			skyGround:     "#1c1312",
			fogColor:      "#3c2422",
			keyHex:        "#ffd4a3",
			fillHex:       "#b37872",
			ambientHex:    "#593d38",
			keyIntensity:  2.25,
			fillIntensity: 0.84,
			ambientInt:    0.40,
			iblInt:        0.48,
			fogDensity:    0.0028,
		}, nil
	case BoxingStyleNeonFight:
		return s, bxngStyleSpec{
			canvasRGB:     [3]float32{0.26, 0.29, 0.34},
			canvasRgh:     0.80,
			steelRGB:      [3]float32{0.10, 0.12, 0.18},
			steelRgh:      0.34,
			steelMet:      0.92,
			chromeRGB:     [3]float32{0.78, 0.84, 0.90},
			chromeRgh:     0.15,
			chromeMet:     0.96,
			crimsonRGB:    [3]float32{0.84, 0.10, 0.34},
			crimsonRgh:    0.38,
			cobaltRGB:     [3]float32{0.08, 0.54, 0.82},
			cobaltRgh:     0.38,
			ropeRGB:       [3]float32{0.68, 0.74, 0.82},
			ropeRgh:       0.80,
			leatherRGB:    [3]float32{0.11, 0.11, 0.14},
			leatherRgh:    0.42,
			oakRGB:        [3]float32{0.42, 0.36, 0.29},
			oakRgh:        0.60,
			brassRGB:      [3]float32{0.86, 0.76, 0.44},
			brassRgh:      0.22,
			brassMet:      0.92,
			floodRGB:      [3]float32{0.88, 0.96, 1.00},
			floodGain:     6.0,
			timerRGB:      [3]float32{0.14, 0.96, 0.82},
			timerGain:     5.4,
			skyZenith:     "#0b0e1a",
			skyHorizon:    "#22304d",
			skyGround:     "#0e1118",
			fogColor:      "#1a253b",
			keyHex:        "#dceeff",
			fillHex:       "#ff5e99",
			ambientHex:    "#394863",
			keyIntensity:  2.35,
			fillIntensity: 1.05,
			ambientInt:    0.42,
			iblInt:        0.58,
			fogDensity:    0.0025,
		}, nil
	default:
		return "", bxngStyleSpec{}, fmt.Errorf("scene: unsupported boxing style %q (want one of: %s)", name, strings.Join(BoxingStyles(), ", "))
	}
}

type bxngResolvedOpts struct {
	preset  string
	style   string
	palette bxngStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims bxngDefaults
	seed    int64
}

func bxngIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func bxngResolveOptions(opts BoxingOptions) (bxngResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultBoxingType
	}
	defs, ok := bxngDefaultDims(preset)
	if !ok {
		return bxngResolvedOpts{}, fmt.Errorf("scene: unsupported boxing type %q (want one of: %s)", opts.Type, strings.Join(BoxingTypes(), ", "))
	}

	styleName, pal, err := bxngResolveStyle(opts.Style)
	if err != nil {
		return bxngResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !bxngIsPosFinite(w) {
		return bxngResolvedOpts{}, fmt.Errorf("scene: boxing width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !bxngIsPosFinite(d) {
		return bxngResolvedOpts{}, fmt.Errorf("scene: boxing depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !bxngIsPosFinite(h) {
		return bxngResolvedOpts{}, fmt.Errorf("scene: boxing height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultBoxingSeed
	}

	return bxngResolvedOpts{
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

// bxngRNG is a deterministic xorshift64* PRNG for boxing gym prop generation.
type bxngRNG struct {
	state uint64
}

func bxngNewRNG(seed int64) *bxngRNG {
	s := uint64(seed) ^ 0x424f58494e474759
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &bxngRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *bxngRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *bxngRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *bxngRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// bxngMeshBuilder accumulates geometry for one PBR material slot.
type bxngMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type bxngBuilderSet struct {
	canvas    bxngMeshBuilder
	steel     bxngMeshBuilder
	chrome    bxngMeshBuilder
	crimson   bxngMeshBuilder
	cobalt    bxngMeshBuilder
	rope      bxngMeshBuilder
	leather   bxngMeshBuilder
	oak       bxngMeshBuilder
	brass     bxngMeshBuilder
	floodGlow bxngMeshBuilder
	timerGlow bxngMeshBuilder
}

func (bs *bxngBuilderSet) AllBuilders() []*bxngMeshBuilder {
	return []*bxngMeshBuilder{
		&bs.canvas,
		&bs.steel,
		&bs.chrome,
		&bs.crimson,
		&bs.cobalt,
		&bs.rope,
		&bs.leather,
		&bs.oak,
		&bs.brass,
		&bs.floodGlow,
		&bs.timerGlow,
	}
}

func bxngClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func bxngVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func bxngVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func bxngVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func bxngVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func bxngVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func bxngVecNorm(a [3]float64) [3]float64 {
	l := bxngVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func bxngToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func bxngRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func bxngPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *bxngMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := bxngVecSub(c, a)
	ac := bxngVecSub(d, a)
	cr := bxngVecCross(ab, ac)
	if bxngVecLen(cr) < 1e-12 {
		return
	}
	n := bxngVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := bxngToVec3(n)
	b.Pos = append(b.Pos, bxngToVec3(a), bxngToVec3(c), bxngToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv, bxngPlanarUV(a, n, uvScale), bxngPlanarUV(c, n, uvScale), bxngPlanarUV(d, n, uvScale))
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *bxngMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := bxngVecSub(c, a)
	ad := bxngVecSub(e, a)
	cr := bxngVecCross(ab, ad)
	if bxngVecLen(cr) < 1e-12 {
		b.AddTri(a, c, d, uvScale)
		b.AddTri(a, d, e, uvScale)
		return
	}
	n := bxngVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := bxngToVec3(n)
	b.Pos = append(b.Pos, bxngToVec3(a), bxngToVec3(c), bxngToVec3(d), bxngToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		bxngPlanarUV(a, n, uvScale),
		bxngPlanarUV(c, n, uvScale),
		bxngPlanarUV(d, n, uvScale),
		bxngPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *bxngMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *bxngMeshBuilder) AddOrientedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	xform := func(x, y, z float64) [3]float64 {
		return bxngVecAdd(center, bxngRotEuler([3]float64{x, y, z}, rx, ry, rz))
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

func (b *bxngMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

		n0 := bxngVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := bxngVecNorm([3]float64{c1 * nr, ny, s1 * nr})

		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, bxngToVec3(p00), bxngToVec3(p01), bxngToVec3(p11), bxngToVec3(p10))
			b.Nrm = append(b.Nrm, bxngToVec3(n0), bxngToVec3(n0), bxngToVec3(n1), bxngToVec3(n1))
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

// addBucketInside adds the inner wall and the floor of a round bucket that is open at the top.
func (b *bxngMeshBuilder) addBucketInside(cx, y0, cz, rBot, rTop, height float64, segs int) {
	firstVertex, firstIndex := len(b.Nrm), len(b.Idx)
	b.AddCylinder(cx, y0, cz, rBot, rTop, height, segs, true, false)
	for i := firstVertex; i < len(b.Nrm); i++ {
		b.Nrm[i] = b.Nrm[i].Scale(-1)
	}
	for i := firstIndex; i+2 < len(b.Idx); i += 3 {
		b.Idx[i+1], b.Idx[i+2] = b.Idx[i+2], b.Idx[i+1]
	}
}

func (b *bxngMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	axis := bxngVecSub(c, a)
	length := bxngVecLen(axis)
	if segs < 3 || length < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	dir := bxngVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := bxngVecNorm(bxngVecCross(ref, dir))
	vAxis := bxngVecNorm(bxngVecCross(dir, uAxis))

	dr := rBot - rTop
	slopeLen := math.Sqrt(length*length + dr*dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	pt := func(origin [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return bxngVecAdd(origin, bxngVecAdd(bxngVecScale(uAxis, r*ca), bxngVecScale(vAxis, r*sa)))
	}
	nrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := bxngVecAdd(bxngVecScale(uAxis, ca), bxngVecScale(vAxis, sa))
		return bxngVecNorm(bxngVecAdd(bxngVecScale(rad, nRadial), bxngVecScale(dir, nAxial)))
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
			b.Pos = append(b.Pos, bxngToVec3(p00), bxngToVec3(p10), bxngToVec3(p11), bxngToVec3(p01))
			b.Nrm = append(b.Nrm, bxngToVec3(n0), bxngToVec3(n1), bxngToVec3(n1), bxngToVec3(n0))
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

func (b *bxngMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return bxngVecNorm([3]float64{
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
				b.Pos = append(b.Pos, bxngToVec3(p00), bxngToVec3(p01), bxngToVec3(p11), bxngToVec3(p10))
				b.Nrm = append(b.Nrm,
					bxngToVec3(nrm(phi0, th0)),
					bxngToVec3(nrm(phi0, th1)),
					bxngToVec3(nrm(phi1, th1)),
					bxngToVec3(nrm(phi1, th0)),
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

func (b *bxngMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := bxngVecAdd(center, bxngRotEuler(lp, rx, ry, rz))
		n := bxngVecNorm(bxngRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, bxngToVec3(p00), bxngToVec3(p01), bxngToVec3(p11), bxngToVec3(p10))
			b.Nrm = append(b.Nrm, bxngToVec3(n00), bxngToVec3(n01), bxngToVec3(n11), bxngToVec3(n10))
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

func (b *bxngMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := bxngVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = bxngToVec3(n)
		}
	}
}

func (b *bxngMeshBuilder) InternalAppendFrom(src *bxngMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := bxngVecAdd(offset, bxngRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := bxngVecNorm(bxngRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, bxngToVec3(pr))
		b.Nrm = append(b.Nrm, bxngToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func bxngAppendSet(dst, src *bxngBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func bxngSetBoundsY(bs *bxngBuilderSet) (float64, float64) {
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

// BuildBoxing generates a deterministic procedural retro boxing gym, canvas
// ring, heavy bag rack, speed-bag stand, or locker bench prop asset aligned
// flush to y = 0 with clean UVs, outward unit normals, tangents, and
// multi-material PBR slots.
func BuildBoxing(opts BoxingOptions) (*scenemodel.Built, BoxingReport, error) {
	norm, err := bxngResolveOptions(opts)
	if err != nil {
		return nil, BoxingReport{}, err
	}

	rng := bxngNewRNG(norm.seed)
	var bs bxngBuilderSet

	switch norm.preset {
	case BoxingTypeBoxingRing:
		bxngBuildBoxingRing(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BoxingTypeHeavyBagRack:
		bxngBuildHeavyBagRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BoxingTypeSpeedBagStand:
		bxngBuildSpeedBagStand(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BoxingTypeRoundBellDesk:
		bxngBuildRoundBellDesk(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BoxingTypeCornerStool:
		bxngBuildCornerStool(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BoxingTypeGloveShelf:
		bxngBuildGloveShelf(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BoxingTypeRingLightsRig:
		bxngBuildRingLightsRig(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BoxingTypeBoxingGym:
		bxngBuildBoxingGym(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := bxngSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type bxngSlot struct {
		name        string
		builder     *bxngMeshBuilder
		color       math3d.Vec4
		roughness   float32
		metallic    float32
		emissive    math3d.Vec3
		doubleSided bool
	}

	slots := []bxngSlot{
		{
			name:      "ring_canvas",
			builder:   &bs.canvas,
			color:     math3d.Vec4{X: pal.canvasRGB[0], Y: pal.canvasRGB[1], Z: pal.canvasRGB[2], W: 1.0},
			roughness: pal.canvasRgh,
			metallic:  0.00,
		},
		{
			name:      "steel_frame",
			builder:   &bs.steel,
			color:     math3d.Vec4{X: pal.steelRGB[0], Y: pal.steelRGB[1], Z: pal.steelRGB[2], W: 1.0},
			roughness: pal.steelRgh,
			metallic:  pal.steelMet,
		},
		{
			name:      "chrome_hardware",
			builder:   &bs.chrome,
			color:     math3d.Vec4{X: pal.chromeRGB[0], Y: pal.chromeRGB[1], Z: pal.chromeRGB[2], W: 1.0},
			roughness: pal.chromeRgh,
			metallic:  pal.chromeMet,
		},
		{
			name:      "crimson_pad",
			builder:   &bs.crimson,
			color:     math3d.Vec4{X: pal.crimsonRGB[0], Y: pal.crimsonRGB[1], Z: pal.crimsonRGB[2], W: 1.0},
			roughness: pal.crimsonRgh,
			metallic:  0.02,
		},
		{
			name:      "cobalt_pad",
			builder:   &bs.cobalt,
			color:     math3d.Vec4{X: pal.cobaltRGB[0], Y: pal.cobaltRGB[1], Z: pal.cobaltRGB[2], W: 1.0},
			roughness: pal.cobaltRgh,
			metallic:  0.02,
		},
		{
			name:      "rope_weave",
			builder:   &bs.rope,
			color:     math3d.Vec4{X: pal.ropeRGB[0], Y: pal.ropeRGB[1], Z: pal.ropeRGB[2], W: 1.0},
			roughness: pal.ropeRgh,
			metallic:  0.00,
		},
		{
			name:      "dark_leather",
			builder:   &bs.leather,
			color:     math3d.Vec4{X: pal.leatherRGB[0], Y: pal.leatherRGB[1], Z: pal.leatherRGB[2], W: 1.0},
			roughness: pal.leatherRgh,
			metallic:  0.02,
		},
		{
			name:      "oiled_oak",
			builder:   &bs.oak,
			color:     math3d.Vec4{X: pal.oakRGB[0], Y: pal.oakRGB[1], Z: pal.oakRGB[2], W: 1.0},
			roughness: pal.oakRgh,
			metallic:  0.02,
		},
		{
			name:      "polished_brass",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: pal.brassRgh,
			metallic:  pal.brassMet,
		},
		{
			name:      "arena_flood_glow",
			builder:   &bs.floodGlow,
			color:     math3d.Vec4{X: pal.floodRGB[0], Y: pal.floodRGB[1], Z: pal.floodRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.floodRGB[0] * pal.floodGain,
				Y: pal.floodRGB[1] * pal.floodGain,
				Z: pal.floodRGB[2] * pal.floodGain,
			},
		},
		{
			name:      "timer_led_glow",
			builder:   &bs.timerGlow,
			color:     math3d.Vec4{X: pal.timerRGB[0], Y: pal.timerRGB[1], Z: pal.timerRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.timerRGB[0] * pal.timerGain,
				Y: pal.timerRGB[1] * pal.timerGain,
				Z: pal.timerRGB[2] * pal.timerGain,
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
			return nil, BoxingReport{}, fmt.Errorf("scene: boxing %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, BoxingReport{}, fmt.Errorf("scene: boxing %q produced no geometry", norm.preset)
	}

	nodeName := "boxing_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, BoxingReport{}, err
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

	report := BoxingReport{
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
// Shared Retro Boxing Gym Prop Helpers
// -----------------------------------------------------------------------------

// bxngAddGlove builds a sculpted laced boxing glove resting on a flat surface
// or peg. colorSlot picks crimson, cobalt, or dark leather.
func bxngAddGlove(bs *bxngBuilderSet, pos [3]float64, yaw float64, colorSlot int, scale float64) {
	var body *bxngMeshBuilder
	switch colorSlot % 3 {
	case 0:
		body = &bs.crimson
	case 1:
		body = &bs.cobalt
	default:
		body = &bs.leather
	}

	xf := func(lx, ly, lz float64) [3]float64 {
		return bxngVecAdd(pos, bxngRotEuler([3]float64{lx * scale, ly * scale, lz * scale}, 0, yaw, 0))
	}

	// Main padded fist dome.
	body.AddSphere(xf(0.0, 0.085, 0.045), 0.082*scale, 0.072*scale, 0.095*scale, 8, 12)
	// Knuckle ridge.
	body.AddSphere(xf(0.0, 0.072, 0.115), 0.070*scale, 0.056*scale, 0.052*scale, 6, 10)
	// Attached curved thumb guard.
	body.AddSphere(xf(0.068, 0.068, 0.048), 0.036*scale, 0.036*scale, 0.062*scale, 6, 10)
	// Tapered wrist cuff.
	body.AddCylinderBetween(xf(0.0, 0.075, -0.02), xf(0.0, 0.072, -0.145), 0.064*scale, 0.054*scale, 10, true, true)
	// Canvas wrist laces and cuff trim band.
	bs.rope.AddOrientedBox(xf(0.0, 0.022, -0.085), 0.045*scale, 0.014*scale, 0.085*scale, 0, yaw, 0)
	bs.canvas.AddCylinderBetween(xf(0.0, 0.072, -0.132), xf(0.0, 0.072, -0.150), 0.057*scale, 0.057*scale, 10, true, true)
}

// bxngAddChain builds a straight chain of alternating chrome links between a and b.
func bxngAddChain(bs *bxngBuilderSet, a, b [3]float64, links int, linkR float64) {
	if links < 2 {
		links = 2
	}
	bs.chrome.AddCylinderBetween(a, b, linkR*0.35, linkR*0.35, 6, true, true)
	for i := range links {
		t := (float64(i) + 0.5) / float64(links)
		p := [3]float64{
			a[0] + (b[0]-a[0])*t,
			a[1] + (b[1]-a[1])*t,
			a[2] + (b[2]-a[2])*t,
		}
		rotY := 0.0
		if i%2 == 1 {
			rotY = math.Pi * 0.5
		}
		bs.chrome.AddTorus(p, linkR, linkR*0.34, 8, 6, math.Pi*0.5, rotY, 0)
	}
}

// bxngAddFloodLamp builds a vintage industrial caged/shaded overhead arena lamp
// with a steel bell reflector, chrome collar, and bright-white emissive bulb/diffuser.
func bxngAddFloodLamp(bs *bxngBuilderSet, top [3]float64, shadeR, shadeH float64) {
	// Mounting yoke & chrome socket neck.
	bs.steel.AddCylinder(top[0], top[1]-0.06, top[2], 0.042, 0.042, 0.06, 10, true, true)
	bs.chrome.AddCylinder(top[0], top[1]-0.10, top[2], 0.032, 0.036, 0.05, 10, true, true)
	// Flared steel reflector shade.
	bs.steel.AddCylinder(top[0], top[1]-0.10-shadeH, top[2], shadeR, 0.055, shadeH, 16, false, true)
	// Rim bead around the shade lip.
	bs.chrome.AddTorus([3]float64{top[0], top[1] - 0.10 - shadeH, top[2]}, shadeR, 0.012, 16, 6, 0, 0, 0)
	// Glowing bright-white emissive diffuser/flood bulb.
	bs.floodGlow.AddSphere([3]float64{top[0], top[1] - 0.10 - shadeH*0.72, top[2]}, shadeR*0.64, shadeH*0.44, shadeR*0.64, 8, 12)
}

// bxngAddRoundTimerBox builds a retro fight-clock / round timer housing with
// glowing LED digit bars and round indicator pips facing +Z (rotated by yaw).
func bxngAddRoundTimerBox(bs *bxngBuilderSet, center [3]float64, w, h, d, yaw float64, doubleSided bool) {
	xf := func(lx, ly, lz float64) [3]float64 {
		return bxngVecAdd(center, bxngRotEuler([3]float64{lx, ly, lz}, 0, yaw, 0))
	}
	// Steel outer enclosure and brass bezel trim.
	bs.steel.AddOrientedBox(center, w, h, d, 0, yaw, 0)
	bs.brass.AddOrientedBox(xf(0, h*0.5+0.012, 0), w+0.025, 0.024, d+0.025, 0, yaw, 0)
	bs.brass.AddOrientedBox(xf(0, -h*0.5-0.012, 0), w+0.025, 0.024, d+0.025, 0, yaw, 0)

	sides := []float64{1.0}
	if doubleSided {
		sides = []float64{1.0, -1.0}
	}
	for _, sgn := range sides {
		zFace := sgn * (d*0.5 + 0.008)
		// Recessed dark bezel border.
		bs.leather.AddOrientedBox(xf(0, 0, zFace), w*0.86, h*0.72, 0.012, 0, yaw, 0)
		// Four 7-segment-inspired glowing LED bars (e.g., "02:45") + center colon.
		ledZ := sgn * (d*0.5 + 0.016)
		digitXs := []float64{-w * 0.28, -w * 0.11, w * 0.11, w * 0.28}
		for _, dx := range digitXs {
			bs.timerGlow.AddOrientedBox(xf(dx, h*0.14, ledZ), w*0.10, 0.018, 0.010, 0, yaw, 0)
			bs.timerGlow.AddOrientedBox(xf(dx, 0.0, ledZ), w*0.10, 0.018, 0.010, 0, yaw, 0)
			bs.timerGlow.AddOrientedBox(xf(dx, -h*0.14, ledZ), w*0.10, 0.018, 0.010, 0, yaw, 0)
			bs.timerGlow.AddOrientedBox(xf(dx-w*0.045, h*0.07, ledZ), 0.016, h*0.14, 0.010, 0, yaw, 0)
			bs.timerGlow.AddOrientedBox(xf(dx+w*0.045, -h*0.07, ledZ), 0.016, h*0.14, 0.010, 0, yaw, 0)
		}
		// Colon dots.
		bs.timerGlow.AddOrientedBox(xf(0, h*0.07, ledZ), 0.018, 0.018, 0.010, 0, yaw, 0)
		bs.timerGlow.AddOrientedBox(xf(0, -h*0.07, ledZ), 0.018, 0.018, 0.010, 0, yaw, 0)
		// Top round-status indicator pips.
		for p := -2; p <= 2; p++ {
			bs.floodGlow.AddOrientedBox(xf(float64(p)*w*0.12, h*0.28, ledZ), 0.022, 0.016, 0.010, 0, yaw, 0)
		}
	}
}

// bxngAddRingSteps builds a 3-step wooden/steel boxing ring entry stair set
// grounded at y = 0 and ascending to topY along -Z -> +Z.
func bxngAddRingSteps(bs *bxngBuilderSet, baseCenter [3]float64, topY, yaw float64) {
	xf := func(lx, ly, lz float64) [3]float64 {
		return bxngVecAdd(baseCenter, bxngRotEuler([3]float64{lx, ly, lz}, 0, yaw, 0))
	}
	stepW := 0.78
	steps := 3
	for i := range steps {
		h := topY * float64(i+1) / float64(steps)
		z := -0.32 + float64(i)*0.28
		// Steel riser frame.
		bs.steel.AddOrientedBox(xf(-stepW*0.46, h*0.5, z), 0.045, h, 0.28, 0, yaw, 0)
		bs.steel.AddOrientedBox(xf(stepW*0.46, h*0.5, z), 0.045, h, 0.28, 0, yaw, 0)
		// Oiled oak tread plank with dark rubber grip strip.
		bs.oak.AddOrientedBox(xf(0, h-0.02, z), stepW, 0.042, 0.29, 0, yaw, 0)
		bs.leather.AddOrientedBox(xf(0, h+0.004, z-0.06), stepW*0.86, 0.008, 0.07, 0, yaw, 0)
	}
	// Side handrails.
	for _, sx := range []float64{-stepW * 0.46, stepW * 0.46} {
		bs.chrome.AddCylinderBetween(xf(sx, 0.26, -0.44), xf(sx, 0.92, -0.44), 0.018, 0.018, 8, true, true)
		bs.chrome.AddCylinderBetween(xf(sx, topY, 0.34), xf(sx, topY+0.68, 0.34), 0.018, 0.018, 8, true, true)
		bs.chrome.AddCylinderBetween(xf(sx, 0.92, -0.44), xf(sx, topY+0.68, 0.34), 0.020, 0.020, 8, true, true)
	}
}

// -----------------------------------------------------------------------------
// Preset 1: Championship Boxing Ring (boxing-ring)
// -----------------------------------------------------------------------------

func bxngBuildBoxingRing(bs *bxngBuilderSet, w, d, h float64, rng *bxngRNG) {
	halfX := w * 0.5
	halfZ := d * 0.5
	apronH := h * 0.38 // ~0.97m
	postH := h * 0.96  // ~2.45m
	postInset := 0.44
	px := halfX - postInset
	pz := halfZ - postInset

	// Recessed steel under-frame legs and perimeter skirt beams grounded at y = 0.
	legOffsets := []float64{-halfX * 0.86, 0, halfX * 0.86}
	for _, lx := range legOffsets {
		for _, lz := range []float64{-halfZ * 0.86, 0, halfZ * 0.86} {
			bs.steel.AddBox(lx-0.08, 0, lz-0.08, lx+0.08, apronH-0.08, lz+0.08)
			bs.steel.AddBox(lx-0.14, 0, lz-0.14, lx+0.14, 0.03, lz+0.14)
		}
	}
	// Cross girders under the deck.
	bs.steel.AddBox(-halfX*0.88, apronH-0.22, -halfZ*0.88, halfX*0.88, apronH-0.08, -halfZ*0.88+0.12)
	bs.steel.AddBox(-halfX*0.88, apronH-0.22, halfZ*0.88-0.12, halfX*0.88, apronH-0.08, halfZ*0.88)
	bs.steel.AddBox(-halfX*0.88, apronH-0.22, -halfZ*0.88, -halfX*0.88+0.12, apronH-0.08, halfZ*0.88)
	bs.steel.AddBox(halfX*0.88-0.12, apronH-0.22, -halfZ*0.88, halfX*0.88, apronH-0.08, halfZ*0.88)

	// Draped ring apron canvas skirt panels around all four sides.
	bs.canvas.AddBox(-halfX+0.04, 0.08, -halfZ+0.04, halfX-0.04, apronH-0.06, halfZ-0.04)
	// Crimson & cobalt apron championship trim stripes on front/back and left/right.
	bs.crimson.AddBox(-halfX+0.02, apronH*0.42, -halfZ+0.02, halfX-0.02, apronH*0.56, halfZ-0.02)
	bs.steel.AddBox(-halfX, apronH-0.08, -halfZ, halfX, apronH-0.02, halfZ)

	// Oiled-oak sub-deck rim and taut scuffed ring canvas mat top.
	bs.oak.AddBox(-halfX+0.01, apronH-0.03, -halfZ+0.01, halfX-0.01, apronH+0.01, halfZ-0.01)
	bs.canvas.AddBox(-halfX+0.05, apronH, -halfZ+0.05, halfX-0.05, apronH+0.055, halfZ-0.05)

	// Subtle center canvas emblem rings (crimson outer ring + cobalt inner ring).
	bs.crimson.AddTorus([3]float64{0, apronH + 0.058, 0}, 0.88, 0.018, 28, 6, 0, 0, 0)
	bs.cobalt.AddTorus([3]float64{0, apronH + 0.058, 0}, 0.62, 0.014, 24, 6, 0, 0, 0)

	// 4 heavy steel corner posts with brass finials, turnbuckle corner pads, and LED corner beacons.
	type bxngCorner struct {
		x, z  float64
		color int // 0=crimson, 1=cobalt, 2=neutral canvas
	}
	corners := []bxngCorner{
		{-px, -pz, 0},
		{px, -pz, 2},
		{px, pz, 1},
		{-px, pz, 2},
	}

	ropeYs := []float64{apronH + 0.42, apronH + 0.78, apronH + 1.14}
	padInset := 0.24

	for _, c := range corners {
		// Floor baseplate and main vertical corner post.
		bs.steel.AddCylinder(c.x, 0, c.z, 0.14, 0.12, 0.05, 12, true, true)
		bs.steel.AddCylinder(c.x, 0.05, c.z, 0.072, 0.068, postH-0.05, 14, true, true)
		// Brass collar & finial sphere at post crown.
		bs.brass.AddCylinder(c.x, postH, c.z, 0.084, 0.074, 0.06, 14, true, true)
		bs.brass.AddSphere([3]float64{c.x, postH + 0.10, c.z}, 0.068, 0.068, 0.068, 8, 12)
		// Illuminated round-status beacon collar near post top.
		bs.floodGlow.AddCylinder(c.x, postH-0.14, c.z, 0.080, 0.080, 0.048, 14, true, true)
		bs.timerGlow.AddCylinder(c.x, postH-0.19, c.z, 0.078, 0.078, 0.028, 14, true, true)

		// Inward direction toward ring center.
		ix := -1.0
		if c.x < 0 {
			ix = 1.0
		}
		iz := -1.0
		if c.z < 0 {
			iz = 1.0
		}
		padX := c.x + ix*padInset
		padZ := c.z + iz*padInset
		padYaw := math.Atan2(ix, iz)

		var padBuilder *bxngMeshBuilder
		switch c.color {
		case 0:
			padBuilder = &bs.crimson
		case 1:
			padBuilder = &bs.cobalt
		default:
			padBuilder = &bs.canvas
		}
		// Cushioned turnbuckle corner pad.
		padBuilder.AddOrientedBox([3]float64{padX, apronH + 0.78, padZ}, 0.22, 1.12, 0.14, 0, padYaw, 0)
		// Leather lashing straps securing pad to corner post.
		for _, ry := range ropeYs {
			bs.chrome.AddCylinderBetween([3]float64{c.x, ry, c.z}, [3]float64{padX, ry, padZ}, 0.018, 0.018, 8, true, true)
			bs.brass.AddSphere([3]float64{(c.x + padX) * 0.5, ry, (c.z + padZ) * 0.5}, 0.026, 0.026, 0.026, 6, 8)
		}
	}

	// 3 tiers of taut woven ring ropes around all 4 sides with slight seeded tension sag.
	ropeSag := rng.RangeF(0.012, 0.028)
	segs := 10
	for rIdx, ry := range ropeYs {
		var ropeMat *bxngMeshBuilder
		switch rIdx {
		case 0:
			ropeMat = &bs.cobalt
		case 1:
			ropeMat = &bs.rope
		default:
			ropeMat = &bs.crimson
		}
		for s := range 4 {
			cA := corners[s]
			cB := corners[(s+1)%4]
			// Pull endpoints inward to the turnbuckle pad anchor.
			ixA, izA := 1.0, 1.0
			if cA.x > 0 {
				ixA = -1.0
			}
			if cA.z > 0 {
				izA = -1.0
			}
			ixB, izB := 1.0, 1.0
			if cB.x > 0 {
				ixB = -1.0
			}
			if cB.z > 0 {
				izB = -1.0
			}
			pStart := [3]float64{cA.x + ixA*padInset, ry, cA.z + izA*padInset}
			pEnd := [3]float64{cB.x + ixB*padInset, ry, cB.z + izB*padInset}

			prev := pStart
			for k := 1; k <= segs; k++ {
				t := float64(k) / float64(segs)
				sag := math.Sin(t*math.Pi) * ropeSag
				cur := [3]float64{
					pStart[0] + (pEnd[0]-pStart[0])*t,
					ry - sag,
					pStart[2] + (pEnd[2]-pStart[2])*t,
				}
				ropeMat.AddCylinderBetween(prev, cur, 0.021, 0.021, 8, false, false)
				prev = cur
			}
		}
	}

	// Vertical canvas rope-spacer straps at the center and quarter points of each side.
	for _, frac := range []float64{-0.45, 0.0, 0.45} {
		// North & South sides.
		bs.canvas.AddBox(frac*(px-padInset)-0.028, ropeYs[0]-0.03, -(pz-padInset)-0.028, frac*(px-padInset)+0.028, ropeYs[2]+0.03, -(pz-padInset)+0.028)
		bs.canvas.AddBox(frac*(px-padInset)-0.028, ropeYs[0]-0.03, (pz-padInset)-0.028, frac*(px-padInset)+0.028, ropeYs[2]+0.03, (pz-padInset)+0.028)
		// East & West sides.
		bs.canvas.AddBox(-(px-padInset)-0.028, ropeYs[0]-0.03, frac*(pz-padInset)-0.028, -(px-padInset)+0.028, ropeYs[2]+0.03, frac*(pz-padInset)+0.028)
		bs.canvas.AddBox((px-padInset)-0.028, ropeYs[0]-0.03, frac*(pz-padInset)-0.028, (px-padInset)+0.028, ropeYs[2]+0.03, frac*(pz-padInset)+0.028)
	}

	// Ring entry steps at the front-right and rear-left corners.
	bxngAddRingSteps(bs, [3]float64{halfX - 0.85, 0, halfZ + 0.44}, apronH, math.Pi)
	bxngAddRingSteps(bs, [3]float64{-halfX + 0.85, 0, -halfZ - 0.44}, apronH, 0)

	// Pair of spare gloves resting on the red corner apron.
	gYaw := rng.RangeF(-0.35, 0.35)
	bxngAddGlove(bs, [3]float64{-halfX + 0.22, apronH + 0.055, -halfZ + 0.82}, 0.5+gYaw, 0, 1.0)
	bxngAddGlove(bs, [3]float64{-halfX + 0.24, apronH + 0.055, -halfZ + 1.08}, 0.9-gYaw, 0, 1.0)
}

// -----------------------------------------------------------------------------
// Preset 2: Heavy Bag Steel Girder Rack (heavy-bag-rack)
// -----------------------------------------------------------------------------

func bxngBuildHeavyBagRack(bs *bxngBuilderSet, w, d, h float64, rng *bxngRNG) {
	halfX := w * 0.5
	halfZ := d * 0.5
	beamY := h - 0.16

	// Heavy weathered-steel floor skids with bolted end anchor plates.
	for _, sx := range []float64{-halfX + 0.14, halfX - 0.14} {
		bs.steel.AddBox(sx-0.075, 0, -halfZ+0.06, sx+0.075, 0.09, halfZ-0.06)
		// Floor bolt plates.
		for _, sz := range []float64{-halfZ + 0.16, halfZ - 0.16} {
			bs.steel.AddBox(sx-0.13, 0, sz-0.12, sx+0.13, 0.025, sz+0.12)
			bs.chrome.AddCylinder(sx-0.08, 0.025, sz, 0.014, 0.014, 0.02, 8, false, true)
			bs.chrome.AddCylinder(sx+0.08, 0.025, sz, 0.014, 0.014, 0.02, 8, false, true)
		}
		// Vertical steel H-columns.
		bs.steel.AddBox(sx-0.065, 0.09, -0.065, sx+0.065, beamY+0.12, 0.065)
		// Angled front & rear stabilizing gusset struts.
		bs.steel.AddCylinderBetween([3]float64{sx, 0.09, -halfZ + 0.22}, [3]float64{sx, 0.92, -0.04}, 0.036, 0.036, 8, true, true)
		bs.steel.AddCylinderBetween([3]float64{sx, 0.09, halfZ - 0.22}, [3]float64{sx, 0.92, 0.04}, 0.036, 0.036, 8, true, true)
	}

	// Rear floor cross-tie bar & low oak medicine-ball tray.
	bs.steel.AddBox(-halfX+0.14, 0.02, -halfZ+0.18, halfX-0.14, 0.085, -halfZ+0.30)
	bs.oak.AddBox(-0.55, 0.085, -halfZ+0.12, 0.55, 0.135, -halfZ+0.52)
	// Stitched leather medicine ball resting on the tray.
	medX := rng.RangeF(-0.22, 0.22)
	bs.leather.AddSphere([3]float64{medX, 0.305, -halfZ + 0.32}, 0.17, 0.17, 0.17, 10, 14)
	bs.rope.AddTorus([3]float64{medX, 0.305, -halfZ + 0.32}, 0.171, 0.008, 16, 6, 0, 0.4, 0)

	// Overhead steel I-beam girder (top flange, web, bottom flange) + corner gussets.
	bs.steel.AddBox(-halfX+0.04, beamY+0.09, -0.11, halfX-0.04, beamY+0.13, 0.11)
	bs.steel.AddBox(-halfX+0.06, beamY-0.05, -0.032, halfX-0.06, beamY+0.09, 0.032)
	bs.steel.AddBox(-halfX+0.04, beamY-0.09, -0.11, halfX-0.04, beamY-0.05, 0.11)
	// Diagonal top knee braces.
	bs.steel.AddCylinderBetween([3]float64{-halfX + 0.16, beamY - 0.54, 0}, [3]float64{-halfX + 0.62, beamY - 0.06, 0}, 0.032, 0.032, 8, true, true)
	bs.steel.AddCylinderBetween([3]float64{halfX - 0.16, beamY - 0.54, 0}, [3]float64{halfX - 0.62, beamY - 0.06, 0}, 0.032, 0.032, 8, true, true)

	// Side weight-plate storage pegs with cast-steel plates on left upright.
	for i, py := range []float64{0.34, 0.66} {
		bs.chrome.AddCylinderBetween([3]float64{-halfX + 0.08, py, 0}, [3]float64{-halfX - 0.16, py, 0}, 0.020, 0.020, 8, true, true)
		plateR := 0.18 - float64(i)*0.03
		bs.steel.AddCylinderBetween([3]float64{-halfX + 0.02, py, 0}, [3]float64{-halfX - 0.09, py, 0}, plateR, plateR, 14, true, true)
		bs.brass.AddTorus([3]float64{-halfX - 0.04, py, 0}, plateR*0.65, 0.012, 14, 6, 0, 0, math.Pi*0.5)
	}

	// 3 hanging stitched-leather heavy punching bags with 4-strand chrome chains.
	bagXs := []float64{-w * 0.27, 0.0, w * 0.27}
	for i, bx := range bagXs {
		swingX := rng.RangeF(-0.04, 0.04)
		swingZ := rng.RangeF(-0.035, 0.035)
		bagR := 0.175
		if i == 1 {
			bagR = 0.195
		}
		bagTopY := beamY - 0.54
		bagH := 1.12
		bagBotY := bagTopY - bagH

		// Swivel ring at girder underside.
		swivelPos := [3]float64{bx, beamY - 0.12, 0}
		bs.chrome.AddCylinder(bx, beamY-0.14, 0, 0.028, 0.028, 0.05, 10, true, true)
		bs.chrome.AddTorus(swivelPos, 0.038, 0.010, 10, 6, math.Pi*0.5, 0, 0)

		// 4 suspension chains from swivel to leather D-ring tabs on bag crown.
		for k := range 4 {
			ang := float64(k)*math.Pi*0.5 + math.Pi*0.25
			tab := [3]float64{
				bx + swingX + math.Cos(ang)*(bagR*0.82),
				bagTopY + 0.03,
				swingZ + math.Sin(ang)*(bagR*0.82),
			}
			bxngAddChain(bs, swivelPos, tab, 5, 0.016)
			bs.brass.AddSphere(tab, 0.020, 0.020, 0.020, 6, 8)
		}

		// Heavy bag leather body with rounded top/bottom caps.
		bcx := bx + swingX
		bcz := swingZ
		bs.leather.AddCylinder(bcx, bagBotY, bcz, bagR, bagR*0.98, bagH, 16, true, true)
		bs.leather.AddSphere([3]float64{bcx, bagTopY, bcz}, bagR*0.98, 0.075, bagR*0.98, 8, 16)
		bs.leather.AddSphere([3]float64{bcx, bagBotY, bcz}, bagR, 0.085, bagR, 8, 16)

		// Crimson or cobalt target strike band & woven top lace collar.
		bandMat := &bs.crimson
		if i == 1 {
			bandMat = &bs.cobalt
		}
		bandMat.AddCylinder(bcx, bagBotY+bagH*0.56, bcz, bagR+0.006, bagR+0.006, 0.18, 16, false, false)
		bs.rope.AddTorus([3]float64{bcx, bagTopY - 0.04, bcz}, bagR+0.005, 0.012, 16, 6, 0, 0, 0)
		// Floor bungee tether down to base ring.
		bs.rope.AddCylinderBetween([3]float64{bcx, bagBotY - 0.08, bcz}, [3]float64{bx, 0.02, 0}, 0.010, 0.010, 6, true, true)
		bs.chrome.AddTorus([3]float64{bx, 0.015, 0}, 0.045, 0.010, 10, 6, 0, 0, 0)
	}

	// Overhead caged arena floodlight mounted on a cantilevered arm from top girder.
	bs.steel.AddCylinderBetween([3]float64{0, beamY + 0.13, 0}, [3]float64{0, beamY + 0.24, 0.36}, 0.018, 0.018, 8, true, true)
	bxngAddFloodLamp(bs, [3]float64{0, beamY + 0.24, 0.36}, 0.19, 0.14)
	// Compact wall-style round timer box on right column.
	bxngAddRoundTimerBox(bs, [3]float64{halfX - 0.14, 1.58, 0.14}, 0.34, 0.18, 0.09, 0, false)
}

// -----------------------------------------------------------------------------
// Preset 3: Speed-Bag Platform & Stand (speed-bag-stand)
// -----------------------------------------------------------------------------

func bxngBuildSpeedBagStand(bs *bxngBuilderSet, w, d, h float64, rng *bxngRNG) {
	halfX := w * 0.5
	halfZ := d * 0.5
	drumY := h * 0.82 // ~1.87m

	// Weighted steel H-base frame grounded at y = 0.
	bs.steel.AddBox(-halfX+0.05, 0, -halfZ+0.06, -halfX+0.14, 0.08, halfZ-0.06)
	bs.steel.AddBox(halfX-0.14, 0, -halfZ+0.06, halfX-0.05, 0.08, halfZ-0.06)
	bs.steel.AddBox(-halfX+0.05, 0, -halfZ+0.08, halfX-0.05, 0.08, -halfZ+0.20)
	bs.steel.AddBox(-halfX+0.05, 0, -0.06, halfX-0.05, 0.075, 0.06)

	// Cast-steel ballast plates stacked on the rear weight pegs.
	for _, px := range []float64{-halfX * 0.52, halfX * 0.52} {
		bs.chrome.AddCylinder(px, 0.08, -halfZ+0.14, 0.022, 0.022, 0.26, 8, false, true)
		bs.steel.AddCylinder(px, 0.08, -halfZ+0.14, 0.16, 0.16, 0.06, 14, true, true)
		bs.steel.AddCylinder(px, 0.145, -halfZ+0.14, 0.13, 0.13, 0.05, 14, true, true)
	}

	// Twin vertical steel mast columns with chrome height-adjustment rails.
	colZ := -halfZ + 0.22
	for _, cx := range []float64{-0.26, 0.26} {
		bs.steel.AddBox(cx-0.042, 0.08, colZ-0.042, cx+0.042, h-0.08, colZ+0.042)
		bs.chrome.AddCylinder(cx, 0.36, colZ+0.046, 0.014, 0.014, h-0.52, 8, true, true)
		// Angled side stabilizing struts to front base feet.
		bs.steel.AddCylinderBetween([3]float64{cx, 0.08, halfZ - 0.18}, [3]float64{cx, 1.05, colZ}, 0.028, 0.028, 8, true, true)
	}
	// Cross brace connecting the twin columns.
	bs.steel.AddBox(-0.30, 0.96, colZ-0.03, 0.30, 1.04, colZ+0.03)
	bs.steel.AddBox(-0.32, drumY+0.06, colZ-0.05, 0.32, drumY+0.15, colZ+0.05)

	// Cantilevered steel support arms holding the circular oiled-oak rebound drum.
	drumCenter := [3]float64{0, drumY, 0.18}
	drumR := min(w*0.36, 0.36)
	for _, sx := range []float64{-0.24, 0.24} {
		bs.steel.AddCylinderBetween([3]float64{sx, drumY + 0.08, colZ + 0.03}, [3]float64{sx * 0.72, drumY + 0.05, drumCenter[2] + 0.14}, 0.026, 0.024, 8, true, true)
		bs.steel.AddCylinderBetween([3]float64{sx, drumY - 0.34, colZ + 0.03}, [3]float64{sx * 0.72, drumY + 0.02, drumCenter[2] + 0.02}, 0.022, 0.022, 8, true, true)
		// Chrome lock-knob handles on adjustment carriage.
		bs.chrome.AddCylinderBetween([3]float64{sx, drumY + 0.10, colZ - 0.05}, [3]float64{sx, drumY + 0.10, colZ - 0.14}, 0.014, 0.014, 8, true, true)
		bs.brass.AddSphere([3]float64{sx, drumY + 0.10, colZ - 0.15}, 0.026, 0.026, 0.026, 6, 8)
	}

	// Thick circular oiled-oak speed-bag rebound drum + steel perimeter hoop.
	bs.oak.AddCylinder(drumCenter[0], drumY-0.045, drumCenter[2], drumR, drumR, 0.075, 24, true, true)
	bs.steel.AddTorus([3]float64{drumCenter[0], drumY - 0.008, drumCenter[2]}, drumR+0.008, 0.016, 24, 8, 0, 0, 0)

	// Chrome ball-bearing swivel flange centered beneath the oak drum.
	bs.chrome.AddCylinder(drumCenter[0], drumY-0.072, drumCenter[2], 0.055, 0.055, 0.028, 12, true, true)
	bs.brass.AddCylinder(drumCenter[0], drumY-0.115, drumCenter[2], 0.016, 0.022, 0.045, 10, true, true)

	// Pear-shaped stitched leather speed bag with subtle seeded rebound tilt.
	tiltX := rng.RangeF(-0.18, 0.18)
	tiltZ := rng.RangeF(-0.14, 0.14)
	bagCenter := [3]float64{drumCenter[0] + tiltX*0.18, drumY - 0.29, drumCenter[2] + tiltZ*0.18}
	// Leather loop neck.
	bs.leather.AddCylinderBetween([3]float64{drumCenter[0], drumY - 0.11, drumCenter[2]}, [3]float64{bagCenter[0], bagCenter[1] + 0.10, bagCenter[2]}, 0.018, 0.042, 10, true, true)
	// Main teardrop pear belly.
	bs.leather.AddSphere(bagCenter, 0.105, 0.135, 0.105, 10, 14)
	// Crimson & cobalt accent stitch ribs.
	bs.crimson.AddTorus(bagCenter, 0.104, 0.010, 14, 6, 0, 0.3, math.Pi*0.5)
	bs.cobalt.AddTorus(bagCenter, 0.104, 0.010, 14, 6, 0, 1.87, math.Pi*0.5)

	// Digital interval timer mounted on the column + overhead gooseneck task lamp.
	bxngAddRoundTimerBox(bs, [3]float64{0, 1.32, colZ + 0.09}, 0.36, 0.19, 0.09, 0, false)
	bs.chrome.AddCylinderBetween([3]float64{0, h - 0.10, colZ}, [3]float64{0, h + 0.04, drumCenter[2]}, 0.014, 0.014, 8, true, true)
	bxngAddFloodLamp(bs, [3]float64{0, h + 0.04, drumCenter[2]}, 0.15, 0.10)
}

// -----------------------------------------------------------------------------
// Preset 4: Ringside Timekeeper's Round-Bell Desk (round-bell-desk)
// -----------------------------------------------------------------------------

func bxngBuildRoundBellDesk(bs *bxngBuilderSet, w, d, h float64, rng *bxngRNG) {
	halfX := w * 0.5
	halfZ := d * 0.5
	deskH := h * 0.58 // ~0.80m

	// Sturdy oiled-oak legs with steel floor ferrules.
	for _, lx := range []float64{-halfX + 0.08, halfX - 0.08} {
		for _, lz := range []float64{-halfZ + 0.08, halfZ - 0.08} {
			bs.steel.AddBox(lx-0.042, 0, lz-0.042, lx+0.042, 0.08, lz+0.042)
			bs.oak.AddBox(lx-0.038, 0.08, lz-0.038, lx+0.038, deskH-0.04, lz+0.038)
		}
	}

	// Lower storage shelf, side oak panels, and recessed front modesty apron.
	bs.oak.AddBox(-halfX+0.08, 0.22, -halfZ+0.08, halfX-0.08, 0.26, halfZ-0.08)
	bs.oak.AddBox(-halfX+0.06, 0.26, -halfZ+0.06, -halfX+0.10, deskH-0.04, halfZ-0.06)
	bs.oak.AddBox(halfX-0.10, 0.26, -halfZ+0.06, halfX-0.06, deskH-0.04, halfZ-0.06)
	bs.oak.AddBox(-halfX+0.10, 0.26, halfZ-0.11, halfX-0.10, deskH-0.04, halfZ-0.06)
	// Decorative crimson front championship banner panel with brass studs.
	bs.crimson.AddBox(-halfX+0.24, 0.36, halfZ-0.06, halfX-0.24, deskH-0.12, halfZ-0.042)
	bs.brass.AddBox(-halfX+0.22, 0.34, halfZ-0.055, halfX-0.22, 0.36, halfZ-0.038)
	bs.brass.AddBox(-halfX+0.22, deskH-0.12, halfZ-0.055, halfX-0.22, deskH-0.10, halfZ-0.038)

	// Thick beveled oiled-oak tabletop.
	bs.oak.AddBox(-halfX, deskH-0.045, -halfZ, halfX, deskH, halfZ)
	bs.steel.AddBox(-halfX-0.008, deskH-0.048, -halfZ-0.008, halfX+0.008, deskH-0.030, halfZ+0.008)

	// Iconic polished brass championship ring bell on the left side of the desk.
	bellX := -halfX * 0.46
	bellZ := 0.04
	bs.oak.AddBox(bellX-0.19, deskH, bellZ-0.19, bellX+0.19, deskH+0.045, bellZ+0.19)
	bs.steel.AddCylinder(bellX, deskH+0.045, bellZ, 0.04, 0.04, 0.06, 10, true, true)
	// Brass bell dome (flared cylinder + dome cap + top acorn nut).
	bs.brass.AddCylinder(bellX, deskH+0.075, bellZ, 0.145, 0.115, 0.07, 20, true, true)
	bs.brass.AddSphere([3]float64{bellX, deskH + 0.145, bellZ}, 0.115, 0.055, 0.115, 8, 20)
	bs.chrome.AddCylinder(bellX, deskH+0.195, bellZ, 0.020, 0.016, 0.032, 10, true, true)
	// Pivoted brass bell-striker hammer & oak handle.
	bs.steel.AddBox(bellX+0.14, deskH+0.045, bellZ-0.025, bellX+0.18, deskH+0.12, bellZ+0.025)
	bs.chrome.AddCylinderBetween([3]float64{bellX + 0.16, deskH + 0.11, bellZ}, [3]float64{bellX + 0.29, deskH + 0.17, bellZ + 0.04}, 0.010, 0.010, 8, true, true)
	bs.brass.AddCylinderBetween([3]float64{bellX + 0.16, deskH + 0.11, bellZ}, [3]float64{bellX + 0.09, deskH + 0.18, bellZ}, 0.010, 0.012, 8, true, true)
	bs.brass.AddSphere([3]float64{bellX + 0.08, deskH + 0.19, bellZ}, 0.026, 0.022, 0.022, 6, 10)
	bs.oak.AddCylinderBetween([3]float64{bellX + 0.27, deskH + 0.16, bellZ + 0.035}, [3]float64{bellX + 0.36, deskH + 0.20, bellZ + 0.06}, 0.018, 0.016, 8, true, true)

	// Center dual-sided digital round timer & fight clock on a steel pedestal.
	bs.steel.AddBox(-0.22, deskH, -0.14, 0.22, deskH+0.06, 0.12)
	bxngAddRoundTimerBox(bs, [3]float64{0.02, deskH + 0.24, -0.02}, 0.54, 0.30, 0.14, rng.RangeF(-0.08, 0.08), true)

	// Right-side scorecard clipboard, brass stopwatch, and ringside banker/timekeeper lamp.
	clipX := halfX * 0.44
	bs.oak.AddOrientedBox([3]float64{clipX, deskH + 0.012, 0.12}, 0.26, 0.016, 0.34, 0, rng.RangeF(-0.22, 0.22), 0)
	bs.canvas.AddOrientedBox([3]float64{clipX, deskH + 0.024, 0.12}, 0.22, 0.008, 0.29, 0, rng.RangeF(-0.18, 0.18), 0)
	// Brass gooseneck ringside lamp.
	lampBase := [3]float64{halfX - 0.18, deskH, -halfZ + 0.18}
	bs.brass.AddCylinder(lampBase[0], lampBase[1], lampBase[2], 0.085, 0.065, 0.04, 14, true, true)
	bs.brass.AddCylinderBetween([3]float64{lampBase[0], lampBase[1] + 0.04, lampBase[2]}, [3]float64{lampBase[0] - 0.04, h - 0.04, lampBase[2] + 0.10}, 0.014, 0.012, 8, true, true)
	bxngAddFloodLamp(bs, [3]float64{lampBase[0] - 0.04, h - 0.04, lampBase[2] + 0.10}, 0.13, 0.09)

	// Spare gloves & folded towel on the lower shelf.
	bxngAddGlove(bs, [3]float64{-0.32, 0.26, 0.0}, 0.4, 0, 0.95)
	bxngAddGlove(bs, [3]float64{0.26, 0.26, 0.05}, -0.5, 1, 0.95)
	bs.canvas.AddBox(-0.12, 0.26, -0.22, 0.14, 0.34, 0.04)
}

// -----------------------------------------------------------------------------
// Preset 5: Ringside Corner Stool & Cutman Bucket (corner-stool)
// -----------------------------------------------------------------------------

func bxngBuildCornerStool(bs *bxngBuilderSet, w, d, h float64, rng *bxngRNG) {
	stoolH := h * 0.72 // ~0.63m
	stoolX := -0.14
	stoolZ := -0.06
	seatR := 0.21

	// 4 splayed oiled-oak legs with steel floor tips and circular steel footrest ring.
	for i := range 4 {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25 + rng.RangeF(-0.04, 0.04)
		bot := [3]float64{stoolX + math.Cos(ang)*0.24, 0.0, stoolZ + math.Sin(ang)*0.24}
		top := [3]float64{stoolX + math.Cos(ang)*0.14, stoolH - 0.04, stoolZ + math.Sin(ang)*0.14}
		bs.oak.AddCylinderBetween(bot, top, 0.022, 0.024, 10, true, true)
		bs.steel.AddCylinder(bot[0], 0.0, bot[2], 0.028, 0.025, 0.04, 10, true, true)
	}
	bs.steel.AddTorus([3]float64{stoolX, stoolH * 0.38, stoolZ}, 0.20, 0.012, 20, 6, 0, 0, 0)

	// Wooden seat base & stitched dark-leather padded cushion with brass studs.
	bs.oak.AddCylinder(stoolX, stoolH-0.055, stoolZ, seatR, seatR, 0.04, 20, true, true)
	bs.leather.AddCylinder(stoolX, stoolH-0.015, stoolZ, seatR+0.01, seatR, 0.055, 20, true, true)
	bs.leather.AddSphere([3]float64{stoolX, stoolH + 0.038, stoolZ}, seatR, 0.032, seatR, 6, 20)
	for i := range 12 {
		ang := 2.0 * math.Pi * float64(i) / 12.0
		bs.brass.AddSphere([3]float64{stoolX + math.Cos(ang)*(seatR+0.008), stoolH + 0.005, stoolZ + math.Sin(ang)*(seatR+0.008)}, 0.009, 0.009, 0.009, 4, 6)
	}

	// Folded woven ringside canvas towel draped across one edge of the stool.
	bs.canvas.AddOrientedBox([3]float64{stoolX + 0.14, stoolH + 0.058, stoolZ + 0.04}, 0.16, 0.032, 0.24, 0.06, 0.25, -0.15)
	bs.canvas.AddOrientedBox([3]float64{stoolX + 0.22, stoolH - 0.06, stoolZ + 0.05}, 0.032, 0.22, 0.22, 0, 0.25, 0.12)

	// Galvanized/chrome cornerman's spit bucket resting on y = 0 beside the stool.
	bktX := 0.25
	bktZ := 0.12
	bs.chrome.AddCylinder(bktX, 0.0, bktZ, 0.125, 0.165, 0.32, 18, true, false)
	bs.steel.addBucketInside(bktX, 0.02, bktZ, 0.118, 0.156, 0.29, 16)
	bs.chrome.AddTorus([3]float64{bktX, 0.32, bktZ}, 0.165, 0.012, 18, 6, 0, 0, 0)
	// Wire bail handle resting along the rim.
	bs.chrome.AddCylinderBetween([3]float64{bktX - 0.165, 0.30, bktZ}, [3]float64{bktX - 0.14, 0.44, bktZ - 0.06}, 0.007, 0.007, 6, true, true)
	bs.chrome.AddCylinderBetween([3]float64{bktX + 0.165, 0.30, bktZ}, [3]float64{bktX + 0.14, 0.44, bktZ - 0.06}, 0.007, 0.007, 6, true, true)
	bs.oak.AddCylinderBetween([3]float64{bktX - 0.14, 0.44, bktZ - 0.06}, [3]float64{bktX + 0.14, 0.44, bktZ - 0.06}, 0.015, 0.015, 8, true, true)

	// Cutman's oiled-oak & crimson caddy tray with squeeze bottle, tape rolls & clip-on work lamp.
	cadX := 0.16
	cadZ := -0.26
	bs.oak.AddBox(cadX-0.16, 0.0, cadZ-0.11, cadX+0.16, 0.16, cadZ+0.11)
	bs.crimson.AddBox(cadX-0.15, 0.16, cadZ-0.02, cadX+0.15, 0.24, cadZ+0.02)
	// Cobalt squeeze water bottle.
	bs.cobalt.AddCylinder(cadX-0.08, 0.16, cadZ+0.05, 0.038, 0.036, 0.18, 12, true, true)
	bs.canvas.AddCylinder(cadX-0.08, 0.34, cadZ+0.05, 0.024, 0.012, 0.05, 10, true, true)
	// Hand-wrap tape rolls.
	bs.rope.AddTorus([3]float64{cadX + 0.07, 0.185, cadZ + 0.05}, 0.032, 0.014, 12, 6, 0, 0, 0)
	bs.rope.AddTorus([3]float64{cadX + 0.07, 0.215, cadZ + 0.05}, 0.030, 0.013, 12, 6, 0, 0, 0)
	// Clip-on ringside rechargeable corner LED light & charge indicator.
	bs.steel.AddCylinderBetween([3]float64{cadX + 0.12, 0.18, cadZ - 0.08}, [3]float64{cadX + 0.10, h - 0.06, cadZ - 0.04}, 0.010, 0.010, 8, true, true)
	bxngAddFloodLamp(bs, [3]float64{cadX + 0.10, h - 0.06, cadZ - 0.04}, 0.085, 0.065)
	bs.timerGlow.AddBox(cadX+0.09, 0.10, cadZ+0.108, cadX+0.14, 0.13, cadZ+0.120)
}

// -----------------------------------------------------------------------------
// Preset 6: Locker-Room Glove Shelf & Bench (glove-shelf)
// -----------------------------------------------------------------------------

func bxngBuildGloveShelf(bs *bxngBuilderSet, w, d, h float64, rng *bxngRNG) {
	halfX := w * 0.5
	halfZ := d * 0.5
	rackBackZ := -halfZ + 0.04
	rackFrontZ := -halfZ + 0.38
	benchFrontZ := halfZ - 0.02
	benchH := 0.46

	// 4 vertical steel angle-iron rack uprights grounded at y = 0.
	for _, sx := range []float64{-halfX + 0.05, halfX - 0.05} {
		for _, sz := range []float64{rackBackZ, rackFrontZ} {
			bs.steel.AddBox(sx-0.028, 0, sz-0.028, sx+0.028, h-0.04, sz+0.028)
		}
		// Side steel cross bars.
		for _, sy := range []float64{0.48, 0.96, 1.44, h - 0.08} {
			bs.steel.AddBox(sx-0.022, sy-0.018, rackBackZ, sx+0.022, sy+0.018, rackFrontZ)
		}
	}
	// Back steel mesh/slat panel strips.
	for _, bx := range []float64{-halfX * 0.55, 0, halfX * 0.55} {
		bs.steel.AddBox(bx-0.02, 0.48, rackBackZ-0.01, bx+0.02, h-0.06, rackBackZ+0.01)
	}

	// Integrated front locker bench (oiled-oak slats on steel legs).
	for _, lx := range []float64{-halfX + 0.10, 0.0, halfX - 0.10} {
		bs.steel.AddBox(lx-0.028, 0, benchFrontZ-0.06, lx+0.028, benchH-0.04, benchFrontZ)
		bs.steel.AddBox(lx-0.024, benchH-0.08, rackFrontZ, lx+0.024, benchH-0.04, benchFrontZ)
	}
	for s := range 3 {
		z0 := rackFrontZ + 0.02 + float64(s)*0.105
		bs.oak.AddBox(-halfX+0.04, benchH-0.04, z0, halfX-0.04, benchH, z0+0.088)
	}

	// 4 oiled-oak shelving tiers stocked with boxing gloves, wraps, and headgear.
	shelfYs := []float64{0.50, 0.96, 1.42, h - 0.10}
	for tier, sy := range shelfYs {
		bs.oak.AddBox(-halfX+0.04, sy-0.032, rackBackZ, halfX-0.04, sy, rackFrontZ)
		if tier == 3 {
			continue // top canopy roof
		}
		// Place 3 pairs of boxing gloves or gear per shelf tier.
		for slot := range 3 {
			gx := -halfX*0.58 + float64(slot)*halfX*0.58
			yaw := rng.RangeF(-0.22, 0.22)
			if tier == 2 && slot == 1 {
				// Leather sparring headgear on top-middle slot.
				bs.leather.AddSphere([3]float64{gx, sy + 0.14, (rackBackZ + rackFrontZ) * 0.5}, 0.115, 0.135, 0.125, 8, 12)
				bs.crimson.AddTorus([3]float64{gx, sy + 0.17, (rackBackZ + rackFrontZ) * 0.5}, 0.116, 0.016, 14, 6, 0, 0, 0)
				continue
			}
			colorCode := (tier + slot) % 3
			bxngAddGlove(bs, [3]float64{gx - 0.095, sy, (rackBackZ+rackFrontZ)*0.5 + 0.02}, yaw, colorCode, 0.92)
			bxngAddGlove(bs, [3]float64{gx + 0.095, sy, (rackBackZ+rackFrontZ)*0.5 + 0.02}, -yaw, colorCode, 0.92)
		}
	}

	// Coiled jump ropes hanging on right-side chrome pegs.
	for i, py := range []float64{1.22, 1.56} {
		bs.chrome.AddCylinderBetween([3]float64{halfX - 0.04, py, (rackBackZ + rackFrontZ) * 0.5}, [3]float64{halfX + 0.09, py + 0.02, (rackBackZ + rackFrontZ) * 0.5}, 0.012, 0.012, 8, true, true)
		bs.rope.AddTorus([3]float64{halfX + 0.06, py - 0.12, (rackBackZ + rackFrontZ) * 0.5}, 0.11, 0.012, 14, 6, 0, math.Pi*0.5, 0)
		bs.oak.AddCylinder(halfX+0.06, py-0.25, (rackBackZ+rackFrontZ)*0.5-0.04+float64(i)*0.02, 0.014, 0.014, 0.11, 8, true, true)
	}

	// Top cornice canopy lighting bar & glowing locker-bay header plaque.
	bs.steel.AddBox(-halfX+0.02, h-0.10, rackBackZ-0.01, halfX-0.02, h, rackFrontZ+0.08)
	bs.floodGlow.AddBox(-halfX+0.14, h-0.125, rackFrontZ-0.04, halfX-0.14, h-0.10, rackFrontZ+0.02)
	bs.brass.AddBox(-0.34, h-0.09, rackFrontZ+0.075, 0.34, h-0.01, rackFrontZ+0.095)
	bs.timerGlow.AddBox(-0.26, h-0.072, rackFrontZ+0.092, 0.26, h-0.028, rackFrontZ+0.102)
}

// -----------------------------------------------------------------------------
// Preset 7: Overhead Championship Arena Lighting Rig (ring-lights-rig)
// -----------------------------------------------------------------------------

func bxngBuildRingLightsRig(bs *bxngBuilderSet, w, d, h float64, rng *bxngRNG) {
	halfX := w * 0.5
	halfZ := d * 0.5
	trussBotY := h - 0.52
	trussTopY := h - 0.12
	tw := 0.24 // truss section width

	// 4 grounded steel corner support truss towers (y = 0 to trussTopY) with bolted baseplates.
	towerCoords := [][2]float64{
		{-halfX + 0.18, -halfZ + 0.18},
		{halfX - 0.18, -halfZ + 0.18},
		{halfX - 0.18, halfZ - 0.18},
		{-halfX + 0.18, halfZ - 0.18},
	}
	for _, tc := range towerCoords {
		tx, tz := tc[0], tc[1]
		bs.steel.AddBox(tx-0.22, 0, tz-0.22, tx+0.22, 0.04, tz+0.22)
		// 4 corner chords of vertical box truss.
		for _, dx := range []float64{-0.10, 0.10} {
			for _, dz := range []float64{-0.10, 0.10} {
				bs.steel.AddCylinder(tx+dx, 0.04, tz+dz, 0.020, 0.020, trussTopY-0.04, 8, false, true)
			}
		}
		// Horizontal & diagonal lacing along vertical tower.
		bays := 8
		for b := range bays {
			y0 := 0.08 + float64(b)*(trussBotY-0.12)/float64(bays)
			y1 := 0.08 + float64(b+1)*(trussBotY-0.12)/float64(bays)
			bs.steel.AddCylinderBetween([3]float64{tx - 0.10, y0, tz - 0.10}, [3]float64{tx + 0.10, y1, tz - 0.10}, 0.011, 0.011, 6, false, false)
			bs.steel.AddCylinderBetween([3]float64{tx + 0.10, y0, tz + 0.10}, [3]float64{tx - 0.10, y1, tz + 0.10}, 0.011, 0.011, 6, false, false)
			bs.steel.AddCylinderBetween([3]float64{tx - 0.10, y0, tz + 0.10}, [3]float64{tx - 0.10, y1, tz - 0.10}, 0.011, 0.011, 6, false, false)
			bs.steel.AddCylinderBetween([3]float64{tx + 0.10, y0, tz - 0.10}, [3]float64{tx + 0.10, y1, tz + 0.10}, 0.011, 0.011, 6, false, false)
		}
		// Brass corner junction cap.
		bs.brass.AddBox(tx-0.15, trussTopY-0.04, tz-0.15, tx+0.15, trussTopY+0.06, tz+0.15)
	}

	// Perimeter overhead box truss (4 sides) + 2 cross-bridge beams.
	addTrussSpan := func(a, b [2]float64) {
		dx, dz := b[0]-a[0], b[1]-a[1]
		length := math.Hypot(dx, dz)
		if length < 1e-6 {
			return
		}
		px, pz := -dz/length*(tw*0.5), dx/length*(tw*0.5)
		// 4 longitudinal chords.
		for _, sy := range []float64{trussBotY, trussTopY} {
			for _, side := range []float64{-1, 1} {
				p0 := [3]float64{a[0] + px*side, sy, a[1] + pz*side}
				p1 := [3]float64{b[0] + px*side, sy, b[1] + pz*side}
				bs.steel.AddCylinderBetween(p0, p1, 0.022, 0.022, 8, true, true)
			}
		}
		// Diagonal web lacing.
		segs := 10
		for i := range segs {
			t0 := float64(i) / float64(segs)
			t1 := float64(i+1) / float64(segs)
			for _, side := range []float64{-1, 1} {
				p0 := [3]float64{a[0] + dx*t0 + px*side, trussBotY, a[1] + dz*t0 + pz*side}
				p1 := [3]float64{a[0] + dx*t1 + px*side, trussTopY, a[1] + dz*t1 + pz*side}
				bs.steel.AddCylinderBetween(p0, p1, 0.011, 0.011, 6, false, false)
			}
		}
	}

	for i := range 4 {
		addTrussSpan(towerCoords[i], towerCoords[(i+1)%4])
	}
	// Central cross-bridge truss bars supporting the scoreboard and central flood cluster.
	addTrussSpan([2]float64{-halfX + 0.18, 0}, [2]float64{halfX - 0.18, 0})
	addTrussSpan([2]float64{0, -halfZ + 0.18}, [2]float64{0, halfZ - 0.18})

	// 12 perimeter overhead arena floodlights (3 per side) with bright-white emissive diffusers.
	lampJitter := rng.RangeF(-0.04, 0.04)
	for _, frac := range []float64{-0.52, 0.0, 0.52} {
		bxngAddFloodLamp(bs, [3]float64{frac*(halfX-0.4) + lampJitter, trussBotY, -halfZ + 0.22}, 0.22, 0.16)
		bxngAddFloodLamp(bs, [3]float64{frac*(halfX-0.4) - lampJitter, trussBotY, halfZ - 0.22}, 0.22, 0.16)
		bxngAddFloodLamp(bs, [3]float64{-halfX + 0.22, trussBotY, frac*(halfZ-0.4) + lampJitter}, 0.22, 0.16)
		bxngAddFloodLamp(bs, [3]float64{halfX - 0.22, trussBotY, frac*(halfZ-0.4) - lampJitter}, 0.22, 0.16)
	}

	// Central 4-lamp arena ring cluster + 4-sided hanging digital fight-clock scoreboard.
	for _, ox := range []float64{-0.68, 0.68} {
		for _, oz := range []float64{-0.68, 0.68} {
			bxngAddFloodLamp(bs, [3]float64{ox, trussBotY, oz}, 0.24, 0.18)
		}
	}
	// Suspended scoreboard chassis hanging from central truss intersection.
	sbY := trussBotY - 0.44
	for _, cx := range []float64{-0.38, 0.38} {
		for _, cz := range []float64{-0.38, 0.38} {
			bs.chrome.AddCylinderBetween([3]float64{cx, trussBotY, cz}, [3]float64{cx, sbY + 0.22, cz}, 0.012, 0.012, 6, true, true)
		}
	}
	bxngAddRoundTimerBox(bs, [3]float64{0, sbY, 0}, 0.92, 0.44, 0.92, 0, true)
	bxngAddRoundTimerBox(bs, [3]float64{0, sbY, 0}, 0.92, 0.44, 0.92, math.Pi*0.5, true)
}

// -----------------------------------------------------------------------------
// Preset 8: Assembled Retro Boxing Gym Diorama (boxing-gym)
// -----------------------------------------------------------------------------

func bxngBuildBoxingGym(bs *bxngBuilderSet, w, d, h float64, rng *bxngRNG) {
	halfX := w * 0.5
	halfZ := d * 0.5
	floorH := 0.10

	// Oiled-oak gymnasium floorboard deck grounded at y = 0 with steel perimeter curb.
	bs.steel.AddBox(-halfX, 0, -halfZ, halfX, floorH-0.02, halfZ)
	bs.oak.AddBox(-halfX+0.08, floorH-0.02, -halfZ+0.08, halfX-0.08, floorH, halfZ-0.08)

	// Partial rear and left architectural gym walls (steel columns, wainscoting, upper clerestory frames).
	wallH := h - 0.14
	bs.oak.AddBox(-halfX+0.08, floorH, -halfZ+0.08, halfX-0.08, 1.35, -halfZ+0.24)
	bs.canvas.AddBox(-halfX+0.08, 1.35, -halfZ+0.08, halfX-0.08, wallH, -halfZ+0.20)
	bs.oak.AddBox(-halfX+0.08, floorH, -halfZ+0.24, -halfX+0.24, 1.35, halfZ-0.12)
	bs.canvas.AddBox(-halfX+0.08, 1.35, -halfZ+0.20, -halfX+0.20, wallH, halfZ-0.12)

	// Exposed steel wall I-beam pilasters and crimson gym stripe.
	for _, px := range []float64{-halfX + 0.18, -halfX * 0.34, halfX * 0.34, halfX - 0.18} {
		bs.steel.AddBox(px-0.09, floorH, -halfZ+0.06, px+0.09, wallH+0.08, -halfZ+0.30)
	}
	bs.crimson.AddBox(-halfX+0.22, 1.30, -halfZ+0.22, halfX-0.12, 1.44, -halfZ+0.27)
	bs.cobalt.AddBox(-halfX+0.22, 1.30, -halfZ+0.24, -halfX+0.27, 1.44, halfZ-0.16)

	// Wall-mounted vintage gym fight-clock marquee above rear wall.
	bxngAddRoundTimerBox(bs, [3]float64{0, wallH - 0.72, -halfZ + 0.32}, 1.85, 0.56, 0.16, 0, false)

	// 1. Center-left hero: Championship Boxing Ring (scaled to fit gym footprint).
	var ring bxngBuilderSet
	bxngBuildBoxingRing(&ring, 5.10, 5.10, 2.38, rng)
	bxngAppendSet(bs, &ring, [3]float64{-1.35, floorH, -0.35}, 0, 0, 0, 1.0)

	// 2. Overhead arena lighting rig framing the boxing ring.
	var rig bxngBuilderSet
	bxngBuildRingLightsRig(&rig, 5.45, 5.45, h-floorH, rng)
	bxngAppendSet(bs, &rig, [3]float64{-1.35, floorH, -0.35}, 0, 0, 0, 1.0)

	// 3. Rear-right training zone: Heavy Bag Rack.
	var bagRack bxngBuilderSet
	bxngBuildHeavyBagRack(&bagRack, 3.10, 1.48, 2.42, rng)
	bxngAppendSet(bs, &bagRack, [3]float64{3.35, floorH, -2.55}, 0, -0.18, 0, 1.0)

	// 4. Mid-right training zone: Speed-Bag Stand.
	var speedStand bxngBuilderSet
	bxngBuildSpeedBagStand(&speedStand, 1.22, 1.32, 2.24, rng)
	bxngAppendSet(bs, &speedStand, [3]float64{4.15, floorH, 0.55}, 0, -math.Pi*0.42, 0, 1.0)

	// 5. Front-center ringside: Round-Bell Timekeeper's Desk.
	var bellDesk bxngBuilderSet
	bxngBuildRoundBellDesk(&bellDesk, 1.80, 0.90, 1.34, rng)
	bxngAppendSet(bs, &bellDesk, [3]float64{0.45, floorH, 3.55}, 0, math.Pi, 0, 1.0)

	// 6. Ringside cornerman station: Corner Stool & Bucket.
	var stool bxngBuilderSet
	bxngBuildCornerStool(&stool, 0.92, 0.92, 0.86, rng)
	bxngAppendSet(bs, &stool, [3]float64{2.45, floorH, 2.35}, 0, -0.45, 0, 1.0)

	// 7. Left-wall locker station: Glove Shelf & Bench.
	var shelf bxngBuilderSet
	bxngBuildGloveShelf(&shelf, 1.75, 0.72, 2.02, rng)
	bxngAppendSet(bs, &shelf, [3]float64{-halfX + 0.68, floorH, 3.15}, 0, math.Pi*0.5, 0, 1.0)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with arena lighting
// -----------------------------------------------------------------------------

// BuildBoxingSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// boxing gym prop GLB asset under style-matched arena lighting.
func BuildBoxingSceneDoc(glbRelPath string, report BoxingReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.6, radius*2.35)

	az := 0.54
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.15, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := bxngLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := bxngResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = bxngResolveStyle(DefaultBoxingStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.06)
	fogMaxOp := float32(0.32)

	modelID := "boxing_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    bxngRoundF32(camX),
			Y:    bxngRoundF32(camY),
			PosZ: bxngRoundF32(camZ),
			RotX: bxngRoundF32(camPitch),
			RotY: bxngRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "boxing_arena_key_light",
			Name: "Arena Overhead Key Light",
			X:    bxngRoundF32(cx - dist*0.42),
			Y:    bxngRoundF32(cy + dist*1.12),
			PosZ: bxngRoundF32(cz + dist*0.52),
			RotX: -0.68,
			RotY: -0.54,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "boxing_gym_fill_light",
			Name: "Gym Rim Fill Light",
			X:    bxngRoundF32(cx + spanX*0.72),
			Y:    bxngRoundF32(max(1.9, spanY*0.85)),
			PosZ: bxngRoundF32(cz - spanZ*0.54),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     bxngRoundF32(max(14.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Boxing " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Boxing - " + report.Type,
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

// BuildBoxingSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated boxing gym asset.
func BuildBoxingSceneYAML(glbRelPath string, report BoxingReport) ([]byte, error) {
	doc := BuildBoxingSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate boxing scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode boxing scene: %w", err)
	}
	return raw, nil
}

func bxngLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(bxngClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func bxngRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
