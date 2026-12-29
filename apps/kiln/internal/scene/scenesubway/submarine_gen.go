package scenesubway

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

// Supported procedural submarine control room, torpedo bay, and naval bridge prop presets for BuildSubmarine.
const (
	SubmarineTypePeriscopeStation = "periscope-station"
	SubmarineTypeHelmConsole      = "helm-console"
	SubmarineTypeTorpedoRack      = "torpedo-rack"
	SubmarineTypeBulkheadHatch    = "bulkhead-hatch"
	SubmarineTypeSonarDesk        = "sonar-desk"
	SubmarineTypeBunkBay          = "bunk-bay"
	SubmarineTypeBallastManifold  = "ballast-manifold"
	SubmarineTypeSubBridge        = "sub-bridge"
)

// Supported material and lighting styles for BuildSubmarine.
const (
	SubmarineStyleColdWarSteel = "cold-war-steel"
	SubmarineStyleDieselBrass  = "diesel-brass"
	SubmarineStyleStealthBlack = "stealth-black"
	SubmarineStyleRedAlert     = "red-alert"
)

// Defaults for procedural submarine and naval bridge asset generation.
const (
	DefaultSubmarineType  = SubmarineTypePeriscopeStation
	DefaultSubmarineStyle = SubmarineStyleColdWarSteel
	DefaultSubmarineSeed  = int64(1)
)

// SubmarineTypes returns all 8 supported submarine prop presets in canonical order.
func SubmarineTypes() []string {
	return []string{
		SubmarineTypePeriscopeStation,
		SubmarineTypeHelmConsole,
		SubmarineTypeTorpedoRack,
		SubmarineTypeBulkheadHatch,
		SubmarineTypeSonarDesk,
		SubmarineTypeBunkBay,
		SubmarineTypeBallastManifold,
		SubmarineTypeSubBridge,
	}
}

// SubmarineStyles returns all 4 supported submarine styles in canonical order.
func SubmarineStyles() []string {
	return []string{
		SubmarineStyleColdWarSteel,
		SubmarineStyleDieselBrass,
		SubmarineStyleStealthBlack,
		SubmarineStyleRedAlert,
	}
}

// SubmarineOptions configures procedural submarine control room, torpedo bay, and naval
// bridge prop generation. Generated assets rest flush on y = 0 with deterministic geometry,
// clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type SubmarineOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// SubmarineReport summarizes a generated procedural submarine or naval bridge asset.
type SubmarineReport struct {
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

type submDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func submDefaultDims(preset string) (submDefaults, bool) {
	switch preset {
	case SubmarineTypePeriscopeStation:
		return submDefaults{Width: 2.2, Depth: 2.2, Height: 3.2}, true
	case SubmarineTypeHelmConsole:
		return submDefaults{Width: 2.6, Depth: 1.8, Height: 1.95}, true
	case SubmarineTypeTorpedoRack:
		return submDefaults{Width: 3.8, Depth: 2.2, Height: 2.6}, true
	case SubmarineTypeBulkheadHatch:
		return submDefaults{Width: 2.4, Depth: 1.4, Height: 2.65}, true
	case SubmarineTypeSonarDesk:
		return submDefaults{Width: 2.4, Depth: 1.6, Height: 2.1}, true
	case SubmarineTypeBunkBay:
		return submDefaults{Width: 2.2, Depth: 1.1, Height: 2.35}, true
	case SubmarineTypeBallastManifold:
		return submDefaults{Width: 3.0, Depth: 1.3, Height: 2.5}, true
	case SubmarineTypeSubBridge:
		return submDefaults{Width: 11.0, Depth: 8.0, Height: 3.6}, true
	default:
		return submDefaults{}, false
	}
}

type submStyleSpec struct {
	hullSteelRGB   [3]float32
	hullSteelRough float32
	hullSteelMetal float32
	darkSteelRGB   [3]float32
	chromeRGB      [3]float32
	brassRGB       [3]float32
	brassRough     float32
	pipeRedRGB     [3]float32
	pipeYellowRGB  [3]float32
	rubberDeckRGB  [3]float32
	canvasRGB      [3]float32
	glassRGB       [3]float32
	sonarCRTRGB    [3]float32
	sonarCRTGain   float32
	ledAmberRGB    [3]float32
	ledAmberGain   float32
	ledCrimsonRGB  [3]float32
	ledCrimsonGain float32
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

func submResolveStyle(name string) (string, submStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultSubmarineStyle
	}
	switch s {
	case SubmarineStyleColdWarSteel:
		return s, submStyleSpec{
			hullSteelRGB:   [3]float32{0.34, 0.39, 0.43},
			hullSteelRough: 0.46,
			hullSteelMetal: 0.72,
			darkSteelRGB:   [3]float32{0.14, 0.17, 0.20},
			chromeRGB:      [3]float32{0.76, 0.80, 0.84},
			brassRGB:       [3]float32{0.82, 0.64, 0.24},
			brassRough:     0.24,
			pipeRedRGB:     [3]float32{0.68, 0.14, 0.12},
			pipeYellowRGB:  [3]float32{0.82, 0.64, 0.12},
			rubberDeckRGB:  [3]float32{0.11, 0.12, 0.13},
			canvasRGB:      [3]float32{0.36, 0.40, 0.31},
			glassRGB:       [3]float32{0.10, 0.22, 0.18},
			sonarCRTRGB:    [3]float32{0.16, 0.96, 0.42},
			sonarCRTGain:   3.8,
			ledAmberRGB:    [3]float32{1.00, 0.64, 0.14},
			ledAmberGain:   3.4,
			ledCrimsonRGB:  [3]float32{0.96, 0.14, 0.16},
			ledCrimsonGain: 3.8,
			skyZenith:      "#081018",
			skyHorizon:     "#1a2b3c",
			skyGround:      "#0b1218",
			fogColor:       "#14222e",
			keyHex:         "#d8e8f2",
			fillHex:        "#4a8c76",
			ambientHex:     "#2b3c4a",
			keyIntensity:   1.85,
			fillInt:        0.85,
			ambientInt:     0.34,
			iblInt:         0.42,
			fogDensity:     0.0040,
		}, nil
	case SubmarineStyleDieselBrass:
		return s, submStyleSpec{
			hullSteelRGB:   [3]float32{0.24, 0.30, 0.27},
			hullSteelRough: 0.56,
			hullSteelMetal: 0.66,
			darkSteelRGB:   [3]float32{0.13, 0.14, 0.13},
			chromeRGB:      [3]float32{0.68, 0.68, 0.64},
			brassRGB:       [3]float32{0.88, 0.66, 0.22},
			brassRough:     0.20,
			pipeRedRGB:     [3]float32{0.58, 0.18, 0.14},
			pipeYellowRGB:  [3]float32{0.76, 0.54, 0.16},
			rubberDeckRGB:  [3]float32{0.12, 0.11, 0.10},
			canvasRGB:      [3]float32{0.54, 0.48, 0.36},
			glassRGB:       [3]float32{0.16, 0.24, 0.18},
			sonarCRTRGB:    [3]float32{0.24, 0.90, 0.38},
			sonarCRTGain:   3.4,
			ledAmberRGB:    [3]float32{1.00, 0.72, 0.22},
			ledAmberGain:   3.8,
			ledCrimsonRGB:  [3]float32{0.92, 0.18, 0.14},
			ledCrimsonGain: 3.4,
			skyZenith:      "#0c0d09",
			skyHorizon:     "#26241b",
			skyGround:      "#12100b",
			fogColor:       "#1c1a14",
			keyHex:         "#ffe4b8",
			fillHex:        "#c88838",
			ambientHex:     "#3c3528",
			keyIntensity:   1.90,
			fillInt:        0.92,
			ambientInt:     0.32,
			iblInt:         0.40,
			fogDensity:     0.0044,
		}, nil
	case SubmarineStyleStealthBlack:
		return s, submStyleSpec{
			hullSteelRGB:   [3]float32{0.12, 0.14, 0.17},
			hullSteelRough: 0.40,
			hullSteelMetal: 0.78,
			darkSteelRGB:   [3]float32{0.07, 0.08, 0.10},
			chromeRGB:      [3]float32{0.62, 0.66, 0.72},
			brassRGB:       [3]float32{0.56, 0.50, 0.36},
			brassRough:     0.30,
			pipeRedRGB:     [3]float32{0.52, 0.10, 0.12},
			pipeYellowRGB:  [3]float32{0.72, 0.52, 0.12},
			rubberDeckRGB:  [3]float32{0.06, 0.07, 0.08},
			canvasRGB:      [3]float32{0.20, 0.22, 0.26},
			glassRGB:       [3]float32{0.08, 0.18, 0.24},
			sonarCRTRGB:    [3]float32{0.14, 0.94, 0.76},
			sonarCRTGain:   4.2,
			ledAmberRGB:    [3]float32{0.98, 0.58, 0.12},
			ledAmberGain:   3.2,
			ledCrimsonRGB:  [3]float32{0.96, 0.16, 0.22},
			ledCrimsonGain: 3.8,
			skyZenith:      "#04070d",
			skyHorizon:     "#101c2a",
			skyGround:      "#06090e",
			fogColor:       "#0c1520",
			keyHex:         "#c6dcf4",
			fillHex:        "#2c6ea0",
			ambientHex:     "#1d2a3a",
			keyIntensity:   1.70,
			fillInt:        0.88,
			ambientInt:     0.28,
			iblInt:         0.38,
			fogDensity:     0.0036,
		}, nil
	case SubmarineStyleRedAlert:
		return s, submStyleSpec{
			hullSteelRGB:   [3]float32{0.22, 0.15, 0.16},
			hullSteelRough: 0.48,
			hullSteelMetal: 0.74,
			darkSteelRGB:   [3]float32{0.11, 0.08, 0.09},
			chromeRGB:      [3]float32{0.66, 0.56, 0.58},
			brassRGB:       [3]float32{0.80, 0.52, 0.20},
			brassRough:     0.26,
			pipeRedRGB:     [3]float32{0.80, 0.12, 0.12},
			pipeYellowRGB:  [3]float32{0.86, 0.56, 0.10},
			rubberDeckRGB:  [3]float32{0.10, 0.08, 0.09},
			canvasRGB:      [3]float32{0.32, 0.24, 0.22},
			glassRGB:       [3]float32{0.24, 0.10, 0.12},
			sonarCRTRGB:    [3]float32{0.18, 0.94, 0.40},
			sonarCRTGain:   4.0,
			ledAmberRGB:    [3]float32{1.00, 0.52, 0.10},
			ledAmberGain:   4.2,
			ledCrimsonRGB:  [3]float32{1.00, 0.10, 0.12},
			ledCrimsonGain: 5.4,
			skyZenith:      "#120406",
			skyHorizon:     "#361014",
			skyGround:      "#140507",
			fogColor:       "#260a0e",
			keyHex:         "#ffc8cc",
			fillHex:        "#dc2228",
			ambientHex:     "#4a181c",
			keyIntensity:   1.65,
			fillInt:        1.15,
			ambientInt:     0.30,
			iblInt:         0.34,
			fogDensity:     0.0048,
		}, nil
	default:
		return "", submStyleSpec{}, fmt.Errorf("scene: unsupported submarine style %q (want one of: %s)", name, strings.Join(SubmarineStyles(), ", "))
	}
}

type submResolvedOpts struct {
	preset  string
	style   string
	palette submStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims submDefaults
	seed    int64
}

func submIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func submResolveOptions(opts SubmarineOptions) (submResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultSubmarineType
	}
	defs, ok := submDefaultDims(preset)
	if !ok {
		return submResolvedOpts{}, fmt.Errorf("scene: unsupported submarine type %q (want one of: %s)", opts.Type, strings.Join(SubmarineTypes(), ", "))
	}

	styleName, pal, err := submResolveStyle(opts.Style)
	if err != nil {
		return submResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !submIsPosFinite(w) {
		return submResolvedOpts{}, fmt.Errorf("scene: submarine width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !submIsPosFinite(d) {
		return submResolvedOpts{}, fmt.Errorf("scene: submarine depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !submIsPosFinite(h) {
		return submResolvedOpts{}, fmt.Errorf("scene: submarine height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultSubmarineSeed
	}

	return submResolvedOpts{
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

// submRNG is a deterministic xorshift64* PRNG for submarine prop generation.
type submRNG struct {
	state uint64
}

func submNewRNG(seed int64) *submRNG {
	s := uint64(seed) ^ 0x5355424d4152494e
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &submRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *submRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *submRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *submRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// submMeshBuilder accumulates geometry for one PBR material slot.
type submMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type submBuilderSet struct {
	hullSteel  submMeshBuilder
	darkSteel  submMeshBuilder
	chrome     submMeshBuilder
	brass      submMeshBuilder
	pipeRed    submMeshBuilder
	pipeYellow submMeshBuilder
	rubberDeck submMeshBuilder
	canvas     submMeshBuilder
	glass      submMeshBuilder
	sonarCRT   submMeshBuilder
	ledAmber   submMeshBuilder
	ledCrimson submMeshBuilder
}

func (bs *submBuilderSet) AllBuilders() []*submMeshBuilder {
	return []*submMeshBuilder{
		&bs.hullSteel,
		&bs.darkSteel,
		&bs.chrome,
		&bs.brass,
		&bs.pipeRed,
		&bs.pipeYellow,
		&bs.rubberDeck,
		&bs.canvas,
		&bs.glass,
		&bs.sonarCRT,
		&bs.ledAmber,
		&bs.ledCrimson,
	}
}

func submClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func submVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func submVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func submVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func submVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func submVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func submVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func submVecNorm(a [3]float64) [3]float64 {
	l := submVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func submToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func submRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func submPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *submMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := submVecSub(c, a)
	ac := submVecSub(d, a)
	cr := submVecCross(ab, ac)
	if submVecLen(cr) < 1e-12 {
		return
	}
	n := submVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := submToVec3(n)
	b.Pos = append(b.Pos, submToVec3(a), submToVec3(c), submToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		submPlanarUV(a, n, uvScale),
		submPlanarUV(c, n, uvScale),
		submPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *submMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := submVecSub(c, a)
	ad := submVecSub(e, a)
	cr := submVecCross(ab, ad)
	if submVecLen(cr) < 1e-12 {
		cr = submVecCross(submVecSub(d, c), submVecSub(e, c))
		if submVecLen(cr) < 1e-12 {
			return
		}
	}
	n := submVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := submToVec3(n)
	b.Pos = append(b.Pos, submToVec3(a), submToVec3(c), submToVec3(d), submToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		submPlanarUV(a, n, uvScale),
		submPlanarUV(c, n, uvScale),
		submPlanarUV(d, n, uvScale),
		submPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *submMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *submMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return submVecAdd(center, submRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *submMeshBuilder) AddBeamBetween(a, c [3]float64, w, h float64) {
	dir := submVecSub(c, a)
	length := submVecLen(dir)
	if length < 1e-6 {
		return
	}
	fwd := submVecScale(dir, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(submVecDot(fwd, up)) > 0.96 {
		up = [3]float64{1, 0, 0}
	}
	right := submVecNorm(submVecCross(fwd, up))
	orthoUp := submVecNorm(submVecCross(right, fwd))

	hw, hh := w*0.5, h*0.5
	pt := func(base [3]float64, sx, sy float64) [3]float64 {
		return submVecAdd(base, submVecAdd(submVecScale(right, sx), submVecScale(orthoUp, sy)))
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

func (b *submMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

		n0 := submVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := submVecNorm([3]float64{c1 * nr, ny, s1 * nr})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		v0 := float32(0)
		v1 := float32(height)

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, submToVec3(p00), submToVec3(p01), submToVec3(p11), submToVec3(p10))
			b.Nrm = append(b.Nrm, submToVec3(n0), submToVec3(n0), submToVec3(n1), submToVec3(n1))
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

func (b *submMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	dir := submVecSub(c, a)
	length := submVecLen(dir)
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := submVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(submVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := submVecNorm(submVecCross(ref, axis))
	vAxis := submVecNorm(submVecCross(axis, uAxis))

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
		return submVecAdd(base, submVecAdd(submVecScale(uAxis, r*ca), submVecScale(vAxis, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := submVecAdd(submVecScale(uAxis, ca*nr), submVecScale(vAxis, sa*nr))
		return submVecNorm(submVecAdd(radial, submVecScale(axis, na)))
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
			b.Pos = append(b.Pos, submToVec3(p00), submToVec3(p10), submToVec3(p11), submToVec3(p01))
			b.Nrm = append(b.Nrm, submToVec3(n0), submToVec3(n1), submToVec3(n1), submToVec3(n0))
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

func (b *submMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return submVecNorm([3]float64{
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
				b.Pos = append(b.Pos, submToVec3(p00), submToVec3(p01), submToVec3(p11), submToVec3(p10))
				b.Nrm = append(b.Nrm,
					submToVec3(nrm(phi0, th0)),
					submToVec3(nrm(phi0, th1)),
					submToVec3(nrm(phi1, th1)),
					submToVec3(nrm(phi1, th0)),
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

func (b *submMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := submVecAdd(center, submRotEuler(lp, rx, ry, rz))
		n := submVecNorm(submRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, submToVec3(p00), submToVec3(p01), submToVec3(p11), submToVec3(p10))
			b.Nrm = append(b.Nrm, submToVec3(n00), submToVec3(n01), submToVec3(n11), submToVec3(n10))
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

// submAddValveWheel builds a spoked naval valve handwheel centered at center,
// oriented in the XY plane facing +Z (rotated by rx, ry, rz).
func submAddValveWheel(b *submMeshBuilder, center [3]float64, radius, rimR float64, spokes int, rx, ry, rz float64) {
	b.AddTorus(center, radius, rimR, 20, 6, rx+math.Pi*0.5, ry, rz)
	hubA := submVecAdd(center, submRotEuler([3]float64{0, 0, -rimR * 1.4}, rx, ry, rz))
	hubC := submVecAdd(center, submRotEuler([3]float64{0, 0, rimR * 1.4}, rx, ry, rz))
	b.AddCylinderBetween(hubA, hubC, rimR*1.5, rimR*1.5, 10, true, true)
	for i := range spokes {
		ang := 2.0 * math.Pi * float64(i) / float64(spokes)
		tip := submVecAdd(center, submRotEuler([3]float64{radius * math.Cos(ang), radius * math.Sin(ang), 0}, rx, ry, rz))
		b.AddCylinderBetween(center, tip, rimR*0.65, rimR*0.55, 6, true, true)
	}
}

func (b *submMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := submVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = submToVec3(n)
		}
	}
}

func (b *submMeshBuilder) InternalAppendFrom(src *submMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := submVecAdd(offset, submRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := submVecNorm(submRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, submToVec3(pr))
		b.Nrm = append(b.Nrm, submToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func submAppendSet(dst, src *submBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func submSetBoundsY(bs *submBuilderSet) (float64, float64) {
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

// BuildSubmarine generates a deterministic procedural submarine control room,
// torpedo bay, or naval bridge prop asset aligned flush to y = 0 with clean UVs,
// outward unit normals, tangents, and multi-material PBR slots.
func BuildSubmarine(opts SubmarineOptions) (*scenemodel.Built, SubmarineReport, error) {
	norm, err := submResolveOptions(opts)
	if err != nil {
		return nil, SubmarineReport{}, err
	}

	rng := submNewRNG(norm.seed)
	var bs submBuilderSet

	switch norm.preset {
	case SubmarineTypePeriscopeStation:
		submBuildPeriscopeStation(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SubmarineTypeHelmConsole:
		submBuildHelmConsole(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SubmarineTypeTorpedoRack:
		submBuildTorpedoRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SubmarineTypeBulkheadHatch:
		submBuildBulkheadHatch(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SubmarineTypeSonarDesk:
		submBuildSonarDesk(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SubmarineTypeBunkBay:
		submBuildBunkBay(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SubmarineTypeBallastManifold:
		submBuildBallastManifold(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SubmarineTypeSubBridge:
		submBuildSubBridge(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := submSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type submSlot struct {
		name         string
		builder      *submMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []submSlot{
		{
			name:      "hull_steel",
			builder:   &bs.hullSteel,
			color:     math3d.Vec4{X: pal.hullSteelRGB[0], Y: pal.hullSteelRGB[1], Z: pal.hullSteelRGB[2], W: 1.0},
			roughness: pal.hullSteelRough,
			metallic:  pal.hullSteelMetal,
		},
		{
			name:      "dark_steel",
			builder:   &bs.darkSteel,
			color:     math3d.Vec4{X: pal.darkSteelRGB[0], Y: pal.darkSteelRGB[1], Z: pal.darkSteelRGB[2], W: 1.0},
			roughness: 0.52,
			metallic:  0.80,
		},
		{
			name:      "chrome_steel",
			builder:   &bs.chrome,
			color:     math3d.Vec4{X: pal.chromeRGB[0], Y: pal.chromeRGB[1], Z: pal.chromeRGB[2], W: 1.0},
			roughness: 0.18,
			metallic:  0.94,
		},
		{
			name:      "brushed_brass",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: pal.brassRough,
			metallic:  0.92,
		},
		{
			name:      "pipe_red",
			builder:   &bs.pipeRed,
			color:     math3d.Vec4{X: pal.pipeRedRGB[0], Y: pal.pipeRedRGB[1], Z: pal.pipeRedRGB[2], W: 1.0},
			roughness: 0.38,
			metallic:  0.22,
		},
		{
			name:      "pipe_yellow",
			builder:   &bs.pipeYellow,
			color:     math3d.Vec4{X: pal.pipeYellowRGB[0], Y: pal.pipeYellowRGB[1], Z: pal.pipeYellowRGB[2], W: 1.0},
			roughness: 0.40,
			metallic:  0.20,
		},
		{
			name:      "rubber_deck",
			builder:   &bs.rubberDeck,
			color:     math3d.Vec4{X: pal.rubberDeckRGB[0], Y: pal.rubberDeckRGB[1], Z: pal.rubberDeckRGB[2], W: 1.0},
			roughness: 0.82,
			metallic:  0.04,
		},
		{
			name:      "canvas_fabric",
			builder:   &bs.canvas,
			color:     math3d.Vec4{X: pal.canvasRGB[0], Y: pal.canvasRGB[1], Z: pal.canvasRGB[2], W: 1.0},
			roughness: 0.90,
			metallic:  0.02,
		},
		{
			name:         "tinted_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.38},
			roughness:    0.06,
			metallic:     0.10,
			transmission: 0.68,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "sonar_crt",
			builder:   &bs.sonarCRT,
			color:     math3d.Vec4{X: pal.sonarCRTRGB[0], Y: pal.sonarCRTRGB[1], Z: pal.sonarCRTRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.sonarCRTRGB[0] * pal.sonarCRTGain,
				Y: pal.sonarCRTRGB[1] * pal.sonarCRTGain,
				Z: pal.sonarCRTRGB[2] * pal.sonarCRTGain,
			},
		},
		{
			name:      "led_amber",
			builder:   &bs.ledAmber,
			color:     math3d.Vec4{X: pal.ledAmberRGB[0], Y: pal.ledAmberRGB[1], Z: pal.ledAmberRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.ledAmberRGB[0] * pal.ledAmberGain,
				Y: pal.ledAmberRGB[1] * pal.ledAmberGain,
				Z: pal.ledAmberRGB[2] * pal.ledAmberGain,
			},
		},
		{
			name:      "led_crimson",
			builder:   &bs.ledCrimson,
			color:     math3d.Vec4{X: pal.ledCrimsonRGB[0], Y: pal.ledCrimsonRGB[1], Z: pal.ledCrimsonRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.ledCrimsonRGB[0] * pal.ledCrimsonGain,
				Y: pal.ledCrimsonRGB[1] * pal.ledCrimsonGain,
				Z: pal.ledCrimsonRGB[2] * pal.ledCrimsonGain,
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
			return nil, SubmarineReport{}, fmt.Errorf("scene: submarine %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, SubmarineReport{}, fmt.Errorf("scene: submarine %q produced no geometry", norm.preset)
	}

	nodeName := "submarine_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, SubmarineReport{}, err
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

	report := SubmarineReport{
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
// 1. periscope-station: Raised attack-periscope dais with hydraulic optical mast,
//    binocular eyepiece, fold-down brass grips, bearing ring, and hoist valves
// -----------------------------------------------------------------------------

func submBuildPeriscopeStation(bs *submBuilderSet, w, d, h float64, rng *submRNG) {
	rBase := min(w, d) * 0.48
	daisH := 0.18
	yaw := rng.RangeF(-0.35, 0.35)

	// Octagonal/circular raised attack-center deck platform with rubber anti-slip pad.
	bs.hullSteel.AddCylinder(0, 0, 0, rBase, rBase*0.97, daisH, 24, true, true)
	bs.rubberDeck.AddCylinder(0, daisH, 0, rBase*0.88, rBase*0.88, 0.025, 24, true, true)
	bs.brass.AddTorus([3]float64{0, daisH + 0.018, 0}, rBase*0.90, 0.022, 24, 6, 0, 0, 0)

	// Central floor well collar & bolted azimuth bearing ring.
	bs.darkSteel.AddCylinder(0, daisH+0.02, 0, 0.34, 0.32, 0.20, 20, true, true)
	bs.brass.AddCylinder(0, daisH+0.20, 0, 0.30, 0.30, 0.05, 20, true, true)
	for i := range 12 {
		a := 2.0 * math.Pi * float64(i) / 12.0
		bx, bz := 0.31*math.Cos(a), 0.31*math.Sin(a)
		bs.brass.AddCylinder(bx, daisH+0.19, bz, 0.016, 0.016, 0.04, 6, true, true)
	}

	// Main telescoping chrome periscope mast extending from deck well to overhead gland.
	bs.chrome.AddCylinder(0, daisH+0.22, 0, 0.115, 0.115, h-daisH-0.26, 20, true, true)
	// Upper pressure-hull ceiling stuffing box / gland collar.
	bs.hullSteel.AddCylinder(0, h-0.28, 0, 0.30, 0.34, 0.24, 20, true, true)
	bs.darkSteel.AddCylinder(0, h-0.36, 0, 0.20, 0.24, 0.10, 16, true, true)
	bs.brass.AddTorus([3]float64{0, h - 0.35, 0}, 0.20, 0.022, 20, 6, 0, 0, 0)

	// Rotatable optical head housing, twin fold-down grips, and binocular eyepiece at eye level.
	eyeY := 1.62
	headPt := func(lx, ly, lz float64) [3]float64 {
		return submVecAdd([3]float64{0, eyeY, 0}, submRotEuler([3]float64{lx, ly, lz}, 0, yaw, 0))
	}
	bs.hullSteel.AddOrientedBox(headPt(0, 0, 0.06), [3]float64{0.34, 0.36, 0.30}, 0, yaw, 0)
	bs.darkSteel.AddOrientedBox(headPt(0, 0.16, 0.04), [3]float64{0.36, 0.06, 0.32}, 0, yaw, 0)
	bs.brass.AddCylinder(0, eyeY-0.22, 0, 0.155, 0.155, 0.06, 20, true, true)

	// Binocular eyepiece barrels, tinted lenses, and rubber eye cups.
	for _, side := range []float64{-0.065, 0.065} {
		bs.darkSteel.AddCylinderBetween(headPt(side, 0.04, 0.18), headPt(side, 0.04, 0.30), 0.036, 0.032, 12, true, true)
		bs.rubberDeck.AddCylinderBetween(headPt(side, 0.04, 0.30), headPt(side, 0.04, 0.34), 0.036, 0.042, 12, true, true)
		bs.glass.AddCylinderBetween(headPt(side, 0.04, 0.325), headPt(side, 0.04, 0.338), 0.024, 0.024, 12, true, true)
	}

	// Twin fold-down brass/steel training handles.
	for _, side := range []float64{-1, 1} {
		bs.brass.AddCylinderBetween(headPt(side*0.16, -0.06, 0.06), headPt(side*0.36, -0.10, 0.18), 0.024, 0.020, 10, true, true)
		bs.rubberDeck.AddCylinderBetween(headPt(side*0.34, -0.095, 0.17), headPt(side*0.44, -0.115, 0.23), 0.026, 0.024, 10, true, true)
	}

	// Side azimuth & depth rangefinder readout pod with glowing sonar CRT & amber LEDs.
	bs.darkSteel.AddOrientedBox(headPt(0, -0.24, 0.15), [3]float64{0.24, 0.14, 0.12}, -0.35, yaw, 0)
	bs.sonarCRT.AddOrientedBox(headPt(-0.04, -0.235, 0.212), [3]float64{0.10, 0.065, 0.015}, -0.35, yaw, 0)
	bs.ledAmber.AddOrientedBox(headPt(0.065, -0.22, 0.212), [3]float64{0.035, 0.025, 0.015}, -0.35, yaw, 0)
	bs.ledCrimson.AddOrientedBox(headPt(0.065, -0.26, 0.212), [3]float64{0.035, 0.025, 0.015}, -0.35, yaw, 0)

	// Twin vertical hydraulic hoist rams and red/yellow pressure lines behind the mast.
	for _, side := range []float64{-0.26, 0.26} {
		bs.darkSteel.AddCylinder(side, daisH+0.02, -0.34, 0.055, 0.055, 1.35, 12, true, true)
		bs.chrome.AddCylinder(side, daisH+1.35, -0.34, 0.032, 0.032, h-daisH-1.58, 12, true, true)
		bs.brass.AddCylinder(side, daisH+1.30, -0.34, 0.068, 0.068, 0.08, 12, true, true)
	}
	bs.pipeRed.AddCylinderBetween([3]float64{-0.42, daisH + 0.04, -0.42}, [3]float64{-0.42, h - 0.18, -0.42}, 0.026, 0.026, 10, true, true)
	bs.pipeYellow.AddCylinderBetween([3]float64{0.42, daisH + 0.04, -0.42}, [3]float64{0.42, h - 0.18, -0.42}, 0.026, 0.026, 10, true, true)
	bs.pipeRed.AddCylinderBetween([3]float64{-0.42, 1.05, -0.42}, [3]float64{-0.26, 1.05, -0.34}, 0.020, 0.020, 8, true, true)
	bs.pipeYellow.AddCylinderBetween([3]float64{0.42, 1.05, -0.42}, [3]float64{0.26, 1.05, -0.34}, 0.020, 0.020, 8, true, true)

	// Hydraulic hoist valve control pedestal & brass valve handwheel.
	bs.hullSteel.AddBox(-0.62, daisH+0.02, -0.22, -0.36, daisH+0.96, 0.08)
	submAddValveWheel(&bs.brass, [3]float64{-0.49, daisH + 0.72, 0.13}, 0.11, 0.016, 5, 0, 0, rng.RangeF(0, 1.2))
	bs.ledAmber.AddBox(-0.56, daisH+0.84, 0.08, -0.50, daisH+0.89, 0.10)
	bs.ledCrimson.AddBox(-0.46, daisH+0.84, 0.08, -0.40, daisH+0.89, 0.10)

	// Curved safety guard rail stanchions around the rear half of the dais.
	railPts := 5
	railR := rBase * 0.84
	railH := daisH + 0.96
	for i := range railPts {
		a := math.Pi + 0.18 + (math.Pi-0.36)*float64(i)/float64(railPts-1)
		px, pz := railR*math.Cos(a), railR*math.Sin(a)
		bs.darkSteel.AddCylinder(px, daisH+0.02, pz, 0.024, 0.024, 0.96, 8, true, true)
		if i > 0 {
			pa := math.Pi + 0.18 + (math.Pi-0.36)*float64(i-1)/float64(railPts-1)
			ppx, ppz := railR*math.Cos(pa), railR*math.Sin(pa)
			bs.chrome.AddCylinderBetween([3]float64{ppx, railH, ppz}, [3]float64{px, railH, pz}, 0.022, 0.022, 8, true, true)
			bs.darkSteel.AddCylinderBetween([3]float64{ppx, daisH + 0.52, ppz}, [3]float64{px, daisH + 0.52, pz}, 0.016, 0.016, 8, true, true)
		}
	}
}

// -----------------------------------------------------------------------------
// 2. helm-console: Twin-station submarine diving & planesman control desk with
//    dual diving yokes, engine order telegraph, illuminated gauges, and seats
// -----------------------------------------------------------------------------

func submBuildHelmConsole(bs *submBuilderSet, w, d, h float64, rng *submRNG) {
	hw, hd := w*0.5, d*0.5

	// Heavy ribbed rubber anti-slip deck mat under the helm station.
	bs.rubberDeck.AddBox(-hw, 0, -hd, hw, 0.045, hd)
	bs.darkSteel.AddBox(-hw+0.05, 0.045, -hd+0.06, hw-0.05, 0.09, -0.02)

	// Main sloped steel console cabinet.
	cabW := w * 0.88
	hcw := cabW * 0.5
	bs.hullSteel.AddBox(-hcw, 0.09, -hd+0.12, hcw, 0.86, -0.10)
	// Angled lower knee panel & kickplate.
	bs.darkSteel.AddBox(-hcw+0.06, 0.09, -0.10, hcw-0.06, 0.24, 0.04)
	// Sloped upper instrument hood with glare visor.
	bs.hullSteel.AddOrientedBox([3]float64{0, 1.12, -hd + 0.42}, [3]float64{cabW, 0.56, 0.54}, -0.32, 0, 0)
	bs.darkSteel.AddBox(-hcw-0.02, 1.38, -hd+0.12, hcw+0.02, 1.44, -0.04)

	// Side cheek plates & brass corner grab rails.
	for _, side := range []float64{-1, 1} {
		sx := side * (hcw + 0.03)
		bs.darkSteel.AddBox(sx-0.03, 0.09, -hd+0.10, sx+0.03, 1.42, -0.08)
		bs.brass.AddCylinderBetween([3]float64{sx, 0.72, -0.06}, [3]float64{sx, 1.28, -0.06}, 0.018, 0.018, 8, true, true)
	}

	// Illuminated depth, trim, and course dials (5 recessed circular gauges with brass bezels & tinted glass).
	for i := range 5 {
		gx := -hcw + 0.26 + (cabW-0.52)*float64(i)/4.0
		gy := 1.14
		gz := -0.12
		bs.brass.AddTorus([3]float64{gx, gy, gz}, 0.115, 0.016, 18, 6, math.Pi*0.5-0.32, 0, 0)
		if i == 2 {
			bs.sonarCRT.AddCylinderBetween([3]float64{gx, gy, gz - 0.02}, [3]float64{gx, gy + 0.005, gz + 0.008}, 0.105, 0.105, 16, true, true)
		} else {
			bs.ledAmber.AddCylinderBetween([3]float64{gx, gy, gz - 0.02}, [3]float64{gx, gy + 0.005, gz + 0.008}, 0.102, 0.102, 16, true, true)
		}
		bs.glass.AddCylinderBetween([3]float64{gx, gy, gz + 0.012}, [3]float64{gx, gy + 0.004, gz + 0.022}, 0.108, 0.108, 16, true, true)
	}

	// Overhead status annunciator bar with crimson/amber/green indicator lamps.
	bs.darkSteel.AddBox(-hcw+0.12, 1.44, -hd+0.26, hcw-0.12, h-0.18, -hd+0.44)
	bs.hullSteel.AddCylinder(-hcw+0.28, 1.40, -hd+0.34, 0.032, 0.032, h-1.56, 10, true, true)
	bs.hullSteel.AddCylinder(hcw-0.28, 1.40, -hd+0.34, 0.032, 0.032, h-1.56, 10, true, true)
	lamps := 10
	for i := range lamps {
		lx := -hcw + 0.26 + (cabW-0.52)*float64(i)/float64(lamps-1)
		y0, y1 := h-0.36, h-0.26
		z0, z1 := -hd+0.43, -hd+0.46
		switch i % 3 {
		case 0:
			bs.sonarCRT.AddBox(lx-0.04, y0, z0, lx+0.04, y1, z1)
		case 1:
			bs.ledAmber.AddBox(lx-0.04, y0, z0, lx+0.04, y1, z1)
		default:
			bs.ledCrimson.AddBox(lx-0.04, y0, z0, lx+0.04, y1, z1)
		}
	}

	// Center Engine Order Telegraph (EOT) brass quadrant with twin throttle levers.
	bs.brass.AddBox(-0.14, 0.84, -0.34, 0.14, 0.94, -0.08)
	for _, side := range []float64{-0.06, 0.06} {
		tilt := rng.RangeF(-0.35, 0.35)
		base := [3]float64{side, 0.92, -0.20}
		tip := submVecAdd(base, submRotEuler([3]float64{0, 0.26, 0}, tilt, 0, 0))
		bs.chrome.AddCylinderBetween(base, tip, 0.014, 0.012, 8, true, true)
		bs.pipeRed.AddSphere(tip, 0.032, 0.032, 0.032, 8, 10)
	}

	// Dual aircraft-style diving & stern-planes control yokes (left = bow planes, right = rudder/stern).
	for _, side := range []float64{-0.62, 0.62} {
		colBase := [3]float64{side, 0.72, -0.10}
		colTop := [3]float64{side, 0.94, 0.22}
		bs.darkSteel.AddCylinderBetween(colBase, colTop, 0.042, 0.034, 12, true, true)
		bs.brass.AddSphere(colTop, 0.052, 0.052, 0.048, 8, 12)
		// Horizontal yoke bar and twin vertical hand grips.
		bs.darkSteel.AddCylinderBetween([3]float64{side - 0.24, 0.94, 0.22}, [3]float64{side + 0.24, 0.94, 0.22}, 0.022, 0.022, 10, true, true)
		for _, g := range []float64{-0.24, 0.24} {
			bs.rubberDeck.AddCylinderBetween([3]float64{side + g, 0.86, 0.22}, [3]float64{side + g, 1.08, 0.22}, 0.026, 0.024, 10, true, true)
			bs.brass.AddSphere([3]float64{side + g, 1.09, 0.22}, 0.024, 0.024, 0.024, 6, 8)
		}
	}

	// Twin bolted swivel helmsman/planesman chairs with canvas cushions.
	for _, side := range []float64{-0.62, 0.62} {
		cz := 0.56
		bs.darkSteel.AddCylinder(side, 0.045, cz, 0.20, 0.12, 0.08, 12, true, true)
		bs.chrome.AddCylinder(side, 0.12, cz, 0.045, 0.045, 0.36, 10, true, true)
		bs.darkSteel.AddBox(side-0.24, 0.46, cz-0.22, side+0.24, 0.52, cz+0.22)
		bs.canvas.AddBox(side-0.22, 0.52, cz-0.20, side+0.22, 0.60, cz+0.20)
		// Seat backrest.
		bs.darkSteel.AddBox(side-0.04, 0.50, cz+0.20, side+0.04, 0.98, cz+0.25)
		bs.canvas.AddBox(side-0.20, 0.68, cz+0.15, side+0.20, 1.04, cz+0.22)
	}
}

// -----------------------------------------------------------------------------
// 3. torpedo-rack: Heavy naval two-tier torpedo loading cradle with overhead
//    hoist beam, twin heavyweight torpedoes, warhead bands, and brass propellers
// -----------------------------------------------------------------------------

func submBuildTorpedoRack(bs *submBuilderSet, w, d, h float64, rng *submRNG) {
	hw, hd := w*0.5, d*0.5

	// Heavy skid deck plate and twin longitudinal base I-beams.
	bs.rubberDeck.AddBox(-hw, 0, -hd, hw, 0.05, hd)
	bs.darkSteel.AddBox(-hw+0.08, 0.05, -hd+0.12, hw-0.08, 0.18, -hd+0.30)
	bs.darkSteel.AddBox(-hw+0.08, 0.05, hd-0.30, hw-0.08, 0.18, hd-0.12)

	// Four vertical structural gantry posts & diagonal bracing.
	postX := [2]float64{-hw + 0.24, hw - 0.24}
	postZ := [2]float64{-hd + 0.21, hd - 0.21}
	for _, px := range postX {
		for _, pz := range postZ {
			bs.hullSteel.AddBox(px-0.08, 0.18, pz-0.08, px+0.08, h-0.16, pz+0.08)
		}
		// End frame cross-beams.
		bs.darkSteel.AddBox(px-0.06, 0.80, -hd+0.22, px+0.06, 0.92, hd-0.22)
		bs.darkSteel.AddBox(px-0.06, 1.66, -hd+0.22, px+0.06, 1.78, hd-0.22)
		bs.hullSteel.AddBox(px-0.09, h-0.22, -hd+0.14, px+0.09, h-0.06, hd-0.14)
	}

	// Overhead central hoist I-beam rail & rolling chain-block trolley.
	bs.pipeYellow.AddBox(-hw+0.12, h-0.20, -0.10, hw-0.12, h-0.04, 0.10)
	bs.darkSteel.AddBox(-hw+0.12, h-0.24, -0.14, hw-0.12, h-0.20, 0.14)
	trolleyX := rng.RangeF(-0.6, 0.6)
	bs.darkSteel.AddBox(trolleyX-0.22, h-0.38, -0.18, trolleyX+0.22, h-0.16, 0.18)
	bs.brass.AddCylinderBetween([3]float64{trolleyX, h - 0.38, 0}, [3]float64{trolleyX, h - 0.64, 0}, 0.022, 0.022, 8, true, true)
	bs.brass.AddTorus([3]float64{trolleyX, h - 0.70, 0}, 0.065, 0.018, 12, 6, math.Pi*0.5, 0, 0)

	// Build two heavyweight 533mm torpedoes (lower tier & upper tier).
	torpLen := w * 0.84
	torpR := 0.265
	tierY := [2]float64{0.66, 1.52}
	for tierIdx, ty := range tierY {
		tz := 0.0
		if tierIdx == 0 {
			tz = 0.06
		} else {
			tz = -0.06
		}
		xTail := -torpLen * 0.48
		xBodyStart := xTail + 0.52
		xNoseStart := torpLen*0.48 - 0.48
		xTip := torpLen * 0.48

		// Main cylindrical torpedo hull.
		bs.darkSteel.AddCylinderBetween([3]float64{xBodyStart, ty, tz}, [3]float64{xNoseStart, ty, tz}, torpR, torpR, 20, true, true)
		// High-visibility exercise/warhead paint bands (yellow & red).
		bs.pipeYellow.AddCylinderBetween([3]float64{xNoseStart - 0.38, ty, tz}, [3]float64{xNoseStart - 0.10, ty, tz}, torpR+0.008, torpR+0.008, 20, true, true)
		bs.pipeRed.AddCylinderBetween([3]float64{xBodyStart + 0.18, ty, tz}, [3]float64{xBodyStart + 0.36, ty, tz}, torpR+0.008, torpR+0.008, 20, true, true)
		// Rounded acoustic-homing nose cone.
		bs.hullSteel.AddSphere([3]float64{xNoseStart, ty, tz}, xTip-xNoseStart, torpR, torpR, 10, 16)
		bs.brass.AddTorus([3]float64{xNoseStart, ty, tz}, torpR+0.006, 0.014, 18, 6, 0, 0, math.Pi*0.5)

		// Tapered afterbody & cruciform tail shroud / stabilizer fins.
		bs.hullSteel.AddCylinderBetween([3]float64{xTail + 0.10, ty, tz}, [3]float64{xBodyStart, ty, tz}, torpR*0.42, torpR, 18, true, true)
		bs.darkSteel.AddBox(xTail+0.08, ty-torpR*0.95, tz-0.02, xTail+0.44, ty+torpR*0.95, tz+0.02)
		bs.darkSteel.AddBox(xTail+0.08, ty-0.02, tz-torpR*0.95, xTail+0.44, ty+0.02, tz+torpR*0.95)
		// Contra-rotating brass propellers at tail shaft.
		bs.brass.AddCylinderBetween([3]float64{xTail - 0.06, ty, tz}, [3]float64{xTail + 0.12, ty, tz}, 0.045, 0.055, 10, true, true)
		for bIdx := range 4 {
			ang := float64(bIdx) * math.Pi * 0.5
			by := math.Cos(ang) * 0.18
			bz := math.Sin(ang) * 0.18
			bs.brass.AddOrientedBox([3]float64{xTail, ty + by*0.6, tz + bz*0.6}, [3]float64{0.03, 0.16, 0.06}, ang+0.4, 0, 0)
		}

		// Curved clamping cradle straps & brass turnbuckles at two stations along the hull.
		for _, sx := range []float64{-0.75, 0.65} {
			bs.hullSteel.AddBox(sx-0.08, ty-torpR-0.14, tz-0.36, sx+0.08, ty-torpR+0.02, tz+0.36)
			bs.brass.AddTorus([3]float64{sx, ty, tz}, torpR+0.022, 0.018, 18, 6, 0, 0, math.Pi*0.5)
		}
	}

	// Side compressed-air charging manifold & armed-status indicator box.
	bs.pipeRed.AddCylinderBetween([3]float64{-hw + 0.16, 0.24, hd - 0.16}, [3]float64{-hw + 0.16, 2.05, hd - 0.16}, 0.028, 0.028, 10, true, true)
	bs.pipeYellow.AddCylinderBetween([3]float64{-hw + 0.28, 0.24, hd - 0.16}, [3]float64{-hw + 0.28, 2.05, hd - 0.16}, 0.024, 0.024, 10, true, true)
	submAddValveWheel(&bs.brass, [3]float64{-hw + 0.16, 1.24, hd - 0.06}, 0.10, 0.015, 5, 0, 0, 0.3)

	// Ordnance readiness indicator box with amber & crimson LEDs.
	bs.darkSteel.AddBox(hw-0.46, 1.38, hd-0.22, hw-0.14, 1.76, hd-0.04)
	bs.ledCrimson.AddBox(hw-0.40, 1.60, hd-0.04, hw-0.32, 1.68, hd-0.01)
	bs.ledAmber.AddBox(hw-0.28, 1.60, hd-0.04, hw-0.20, 1.68, hd-0.01)
	bs.sonarCRT.AddBox(hw-0.40, 1.44, hd-0.04, hw-0.20, 1.54, hd-0.015)
}

// -----------------------------------------------------------------------------
// 4. bulkhead-hatch: Pressure-hull watertight bulkhead wall with circular
//    quick-acting hatch door, brass 6-spoke dogging wheel, porthole, & pipes
// -----------------------------------------------------------------------------

func submBuildBulkheadHatch(bs *submBuilderSet, w, d, h float64, rng *submRNG) {
	hw, hd := w*0.5, d*0.5
	wallT := 0.28
	openAng := rng.RangeF(0.0, 0.12)

	// Deck sill & rubber floor threshold strips on both sides of the bulkhead.
	bs.rubberDeck.AddBox(-hw, 0, -hd, hw, 0.04, hd)
	bs.darkSteel.AddBox(-hw, 0.04, -wallT*0.7, hw, 0.22, wallT*0.7)

	// Heavy pressure-hull bulkhead wall framing (left, right, top, bottom around hatch opening).
	openR := 0.72
	hatchY := 1.24
	bs.hullSteel.AddBox(-hw, 0.04, -wallT*0.5, -openR+0.08, h, wallT*0.5)
	bs.hullSteel.AddBox(openR-0.08, 0.04, -wallT*0.5, hw, h, wallT*0.5)
	bs.hullSteel.AddBox(-openR+0.08, 0.04, -wallT*0.5, openR-0.08, hatchY-openR+0.06, wallT*0.5)
	bs.hullSteel.AddBox(-openR+0.08, hatchY+openR-0.06, -wallT*0.5, openR-0.08, h, wallT*0.5)

	// Vertical structural T-stiffeners & rivet ribs on bulkhead flanks.
	for _, rx := range []float64{-hw + 0.16, -hw + 0.42, hw - 0.42, hw - 0.16} {
		bs.darkSteel.AddBox(rx-0.04, 0.04, -wallT*0.5-0.08, rx+0.04, h, wallT*0.5+0.08)
	}
	bs.darkSteel.AddBox(-hw, h-0.14, -wallT*0.5-0.10, hw, h, wallT*0.5+0.10)

	// Circular watertight hatch coaming & thick rubber pressure gasket.
	bs.darkSteel.AddTorus([3]float64{0, hatchY, 0}, openR, 0.12, 28, 8, math.Pi*0.5, 0, 0)
	bs.rubberDeck.AddTorus([3]float64{0, hatchY, wallT*0.5 + 0.02}, openR-0.05, 0.036, 28, 6, math.Pi*0.5, 0, 0)

	// Heavy double-barrel steel hinges on the left edge.
	for _, hy := range []float64{hatchY - 0.34, hatchY + 0.34} {
		bs.darkSteel.AddBox(-openR-0.14, hy-0.07, wallT*0.5-0.02, -openR+0.08, hy+0.07, wallT*0.5+0.18)
		bs.chrome.AddCylinder(-openR-0.06, hy-0.11, wallT*0.5+0.12, 0.028, 0.028, 0.22, 10, true, true)
	}

	// Circular armored hatch door leaf (slightly cracked or closed based on seed).
	doorCenter := [3]float64{0, hatchY, wallT*0.5 + 0.09}
	bs.hullSteel.AddCylinderBetween(
		submVecAdd(doorCenter, [3]float64{0, 0, -0.05}),
		submVecAdd(doorCenter, [3]float64{0, 0, 0.06}),
		openR-0.04, openR-0.07, 28, true, true,
	)
	bs.darkSteel.AddTorus(submVecAdd(doorCenter, [3]float64{0, 0, 0.05}), openR-0.10, 0.026, 24, 6, math.Pi*0.5, 0, 0)

	// Central 6-spoke brass quick-acting dogging handwheel & 6 radial locking dogs.
	submAddValveWheel(&bs.brass, submVecAdd(doorCenter, [3]float64{0, 0, 0.18}), 0.28, 0.024, 6, 0, 0, openAng)
	bs.chrome.AddCylinderBetween(doorCenter, submVecAdd(doorCenter, [3]float64{0, 0, 0.18}), 0.036, 0.036, 10, true, true)
	for i := range 6 {
		a := float64(i)*math.Pi/3.0 + math.Pi/6.0
		dx, dy := (openR-0.14)*math.Cos(a), (openR-0.14)*math.Sin(a)
		bs.brass.AddOrientedBox(submVecAdd(doorCenter, [3]float64{dx, dy, 0.07}), [3]float64{0.14, 0.045, 0.04}, 0, 0, a)
	}

	// Small armored circular porthole in upper door quadrant with brass bezel & tinted glass.
	portPos := submVecAdd(doorCenter, [3]float64{0, 0.36, 0.06})
	bs.brass.AddTorus(portPos, 0.12, 0.022, 18, 6, math.Pi*0.5, 0, 0)
	bs.glass.AddCylinderBetween(submVecAdd(portPos, [3]float64{0, 0, -0.01}), submVecAdd(portPos, [3]float64{0, 0, 0.015}), 0.105, 0.105, 16, true, true)

	// Overhead watertight status warning cage (crimson & amber lamps) and bulkhead pipes.
	bs.darkSteel.AddBox(-0.22, h-0.36, wallT*0.5, 0.22, h-0.16, wallT*0.5+0.14)
	bs.ledCrimson.AddSphere([3]float64{-0.10, h - 0.26, wallT*0.5 + 0.14}, 0.055, 0.055, 0.055, 8, 10)
	bs.ledAmber.AddSphere([3]float64{0.10, h - 0.26, wallT*0.5 + 0.14}, 0.055, 0.055, 0.055, 8, 10)

	// Horizontal fire-main (red) and compressed-air (yellow) pipes penetrating the bulkhead.
	bs.pipeRed.AddCylinderBetween([3]float64{-hw + 0.06, h - 0.34, -hd + 0.18}, [3]float64{-hw + 0.06, h - 0.34, hd - 0.18}, 0.042, 0.042, 10, true, true)
	bs.pipeYellow.AddCylinderBetween([3]float64{hw - 0.06, h - 0.34, -hd + 0.18}, [3]float64{hw - 0.06, h - 0.34, hd - 0.18}, 0.042, 0.042, 10, true, true)
	// Pressure-equalizer brass valve on right flank.
	bs.pipeYellow.AddCylinderBetween([3]float64{hw - 0.26, 0.30, wallT*0.5 + 0.10}, [3]float64{hw - 0.26, h - 0.34, wallT*0.5 + 0.10}, 0.028, 0.028, 10, true, true)
	submAddValveWheel(&bs.brass, [3]float64{hw - 0.26, 1.32, wallT*0.5 + 0.20}, 0.11, 0.016, 5, 0, 0, 0.4)
}

// -----------------------------------------------------------------------------
// 5. sonar-desk: Acoustic-warfare sonar operator station with hooded circular
//    PPI green-phosphor CRT, waterfall display, rotary knobs, and headphones
// -----------------------------------------------------------------------------

func submBuildSonarDesk(bs *submBuilderSet, w, d, h float64, rng *submRNG) {
	hw, hd := w*0.5, d*0.5

	// Rubber anti-static deck pad & bolted naval steel desk legs.
	bs.rubberDeck.AddBox(-hw, 0, -hd, hw, 0.04, hd)
	bs.hullSteel.AddBox(-hw+0.08, 0.04, -hd+0.10, -hw+0.34, 0.80, hd-0.18)
	bs.hullSteel.AddBox(hw-0.34, 0.04, -hd+0.10, hw-0.08, 0.80, hd-0.18)
	bs.darkSteel.AddBox(-hw+0.34, 0.04, -hd+0.10, hw-0.34, 0.78, -hd+0.36)

	// Main desk work surface with rubber wrist pad.
	bs.hullSteel.AddBox(-hw+0.04, 0.78, -hd+0.08, hw-0.04, 0.86, hd-0.12)
	bs.rubberDeck.AddBox(-hw+0.16, 0.86, 0.16, hw-0.16, 0.885, hd-0.16)

	// Upper hooded sonar electronics rack & angled CRT chassis.
	bs.hullSteel.AddBox(-hw+0.08, 0.86, -hd+0.10, hw-0.08, h-0.16, 0.08)
	bs.darkSteel.AddBox(-hw+0.06, h-0.18, -hd+0.08, hw-0.06, h, 0.22)

	// Large circular PPI (Plan Position Indicator) sonar CRT scope on the left-center.
	ppiX, ppiY, ppiZ := -0.34, 1.38, 0.09
	ppiR := 0.34
	// Glare hood cylinder around the circular CRT.
	from := len(bs.darkSteel.Idx)
	bs.darkSteel.AddCylinderBetween([3]float64{ppiX, ppiY, ppiZ - 0.04}, [3]float64{ppiX, ppiY, ppiZ + 0.16}, ppiR+0.04, ppiR+0.02, 24, false, false)
	authorwinding.Thicken(&bs.darkSteel.Pos, &bs.darkSteel.Nrm, &bs.darkSteel.Uv, &bs.darkSteel.Idx, from, 0.015)
	bs.brass.AddTorus([3]float64{ppiX, ppiY, ppiZ + 0.02}, ppiR+0.01, 0.024, 24, 6, math.Pi*0.5, 0, 0)
	// Glowing green phosphor CRT screen & tinted glass dome cover.
	bs.sonarCRT.AddCylinderBetween([3]float64{ppiX, ppiY, ppiZ - 0.02}, [3]float64{ppiX, ppiY, ppiZ + 0.02}, ppiR-0.02, ppiR-0.02, 24, true, true)
	bs.glass.AddCylinderBetween([3]float64{ppiX, ppiY, ppiZ + 0.03}, [3]float64{ppiX, ppiY, ppiZ + 0.045}, ppiR-0.01, ppiR-0.01, 24, true, true)

	// Secondary rectangular waterfall spectrogram CRT on the right side.
	wfX0, wfX1 := 0.22, hw-0.20
	wfY0, wfY1 := 1.12, 1.66
	bs.darkSteel.AddBox(wfX0-0.04, wfY0-0.04, 0.06, wfX1+0.04, wfY1+0.04, 0.14)
	bs.sonarCRT.AddBox(wfX0, wfY0, 0.09, wfX1, wfY1, 0.11)
	bs.glass.AddBox(wfX0, wfY0, 0.115, wfX1, wfY1, 0.13)

	// Row of rotary brass gain/bearing knobs & illuminated range-scale LEDs.
	for i := range 6 {
		kx := -hw + 0.28 + (w-0.56)*float64(i)/5.0
		bs.brass.AddCylinderBetween([3]float64{kx, 0.96, 0.08}, [3]float64{kx, 0.96, 0.14}, 0.032, 0.026, 12, true, true)
		if i%2 == 0 {
			bs.ledAmber.AddBox(kx-0.02, 1.03, 0.08, kx+0.02, 1.055, 0.10)
		} else {
			bs.ledCrimson.AddBox(kx-0.02, 1.03, 0.08, kx+0.02, 1.055, 0.10)
		}
	}

	// Desktop bearing trackball / joystick controller.
	joyX := 0.48
	bs.darkSteel.AddBox(joyX-0.14, 0.86, 0.20, joyX+0.14, 0.94, 0.48)
	bs.chrome.AddCylinder(joyX, 0.94, 0.34, 0.014, 0.014, 0.14, 8, true, true)
	bs.pipeRed.AddSphere([3]float64{joyX, 1.09, 0.34}, 0.034, 0.034, 0.034, 8, 10)

	// Side-mounted dual-cup acoustic headphones resting on a brass hook.
	hpX := -hw + 0.04
	bs.brass.AddCylinderBetween([3]float64{hpX, 1.24, 0.0}, [3]float64{hpX - 0.10, 1.24, 0.0}, 0.012, 0.012, 8, true, true)
	bs.darkSteel.AddTorus([3]float64{hpX - 0.08, 1.15, 0.0}, 0.085, 0.012, 14, 6, 0, math.Pi*0.5, 0)
	bs.rubberDeck.AddSphere([3]float64{hpX - 0.08, 1.06, -0.075}, 0.045, 0.055, 0.032, 8, 10)
	bs.rubberDeck.AddSphere([3]float64{hpX - 0.08, 1.06, 0.075}, 0.045, 0.055, 0.032, 8, 10)

	// Rear armored signal cable trunking and overhead warm chart light.
	bs.pipeYellow.AddCylinderBetween([3]float64{-0.45, 0.10, -hd + 0.08}, [3]float64{-0.45, h - 0.12, -hd + 0.08}, 0.036, 0.036, 10, true, true)
	bs.pipeRed.AddCylinderBetween([3]float64{0.45, 0.10, -hd + 0.08}, [3]float64{0.45, h - 0.12, -hd + 0.08}, 0.032, 0.032, 10, true, true)
	lampShift := rng.RangeF(-0.12, 0.12)
	bs.brass.AddBox(-0.22+lampShift, h-0.22, 0.12, 0.22+lampShift, h-0.16, 0.20)
	bs.ledAmber.AddBox(-0.18+lampShift, h-0.23, 0.13, 0.18+lampShift, h-0.21, 0.19)
}

// -----------------------------------------------------------------------------
// 6. bunk-bay: Three-tier submarine crew berthing stack with canvas mattresses,
//    rolled pillows, footlocker drawers, boarding ladder, and reading lamps
// -----------------------------------------------------------------------------

func submBuildBunkBay(bs *submBuilderSet, w, d, h float64, rng *submRNG) {
	hw, hd := w*0.5, d*0.5

	// Rubber deck strip & four vertical tubular steel corner posts.
	bs.rubberDeck.AddBox(-hw, 0, -hd, hw, 0.035, hd)
	postX := [2]float64{-hw + 0.06, hw - 0.06}
	postZ := [2]float64{-hd + 0.06, hd - 0.06}
	for _, px := range postX {
		for _, pz := range postZ {
			bs.darkSteel.AddCylinder(px, 0.035, pz, 0.034, 0.034, h-0.08, 10, true, true)
			bs.hullSteel.AddCylinder(px, 0.035, pz, 0.062, 0.062, 0.04, 10, true, true)
		}
	}

	// Rear hull bulkhead backing panel.
	bs.hullSteel.AddBox(-hw+0.04, 0.04, -hd+0.02, hw-0.04, h-0.08, -hd+0.09)

	// Under-bunk lockable steel footlocker drawers with brass pulls.
	bs.hullSteel.AddBox(-hw+0.08, 0.04, -hd+0.10, hw-0.08, 0.34, hd-0.08)
	for i := range 3 {
		dx0 := -hw + 0.12 + (w-0.24)*float64(i)/3.0 + 0.02
		dx1 := -hw + 0.12 + (w-0.24)*float64(i+1)/3.0 - 0.02
		bs.darkSteel.AddBox(dx0, 0.08, hd-0.08, dx1, 0.30, hd-0.05)
		bs.brass.AddBox((dx0+dx1)*0.5-0.08, 0.17, hd-0.05, (dx0+dx1)*0.5+0.08, 0.21, hd-0.02)
	}

	// Three stacked naval bunk pans, canvas mattresses, rolled pillows, safety rails, and personal reading lamps.
	bunkYs := [3]float64{0.36, 1.02, 1.68}
	for idx, by := range bunkYs {
		// Steel bunk pan & front lip.
		bs.hullSteel.AddBox(-hw+0.08, by, -hd+0.10, hw-0.08, by+0.07, hd-0.08)
		bs.darkSteel.AddBox(-hw+0.08, by+0.07, hd-0.11, hw-0.08, by+0.14, hd-0.07)
		// Canvas mattress pad.
		bs.canvas.AddBox(-hw+0.12, by+0.07, -hd+0.14, hw-0.12, by+0.20, hd-0.12)
		// Rolled canvas pillow at alternating head ends.
		pillX := -hw + 0.28
		if (idx+int(rng.NextU64()%2))%2 == 1 {
			pillX = hw - 0.28
		}
		bs.canvas.AddCylinderBetween([3]float64{pillX, by + 0.24, -hd + 0.20}, [3]float64{pillX, by + 0.24, hd - 0.20}, 0.075, 0.075, 10, true, true)
		// Chrome privacy curtain rod with brass rings.
		bs.chrome.AddCylinderBetween([3]float64{-hw + 0.08, by + 0.54, hd - 0.08}, [3]float64{hw - 0.08, by + 0.54, hd - 0.08}, 0.012, 0.012, 8, true, true)
		for r := range 4 {
			rx := -hw + 0.24 + (w-0.48)*float64(r)/3.0
			bs.brass.AddTorus([3]float64{rx, by + 0.54, hd - 0.08}, 0.020, 0.005, 10, 4, 0, 0, math.Pi*0.5)
		}
		// Personal bulkhead reading lamp (warm amber emissive).
		lampX := -hw + 0.26
		bs.darkSteel.AddBox(lampX-0.06, by+0.36, -hd+0.09, lampX+0.06, by+0.44, -hd+0.16)
		bs.ledAmber.AddBox(lampX-0.04, by+0.37, -hd+0.15, lampX+0.04, by+0.42, -hd+0.18)
	}

	// Side-mounted vertical boarding ladder with non-slip chrome rungs.
	ladX0, ladX1 := hw-0.48, hw-0.12
	ladZ := hd - 0.01
	bs.darkSteel.AddCylinder(ladX0, 0.04, ladZ, 0.018, 0.018, h-0.18, 8, true, true)
	bs.darkSteel.AddCylinder(ladX1, 0.04, ladZ, 0.018, 0.018, h-0.18, 8, true, true)
	for i := range 6 {
		ry := 0.30 + float64(i)*0.32
		bs.chrome.AddCylinderBetween([3]float64{ladX0, ry, ladZ}, [3]float64{ladX1, ry, ladZ}, 0.014, 0.014, 8, true, true)
	}

	// Overhead ventilation ducting & painted red/yellow shipboard pipes with brass shutoff valve.
	bs.pipeRed.AddCylinderBetween([3]float64{-hw + 0.04, h - 0.14, -hd + 0.24}, [3]float64{hw - 0.04, h - 0.14, -hd + 0.24}, 0.036, 0.036, 10, true, true)
	bs.pipeYellow.AddCylinderBetween([3]float64{-hw + 0.04, h - 0.24, -hd + 0.24}, [3]float64{hw - 0.04, h - 0.24, -hd + 0.24}, 0.028, 0.028, 10, true, true)
	submAddValveWheel(&bs.brass, [3]float64{-hw + 0.36, h - 0.14, -hd + 0.32}, 0.085, 0.013, 5, 0, 0, 0.2)
}

// -----------------------------------------------------------------------------
// 7. ballast-manifold: Main Ballast Tank (MBT) blow-and-vent hydraulic valve
//    panel with red/yellow headers, 6 brass wheel valves, gauges, & air flasks
// -----------------------------------------------------------------------------

func submBuildBallastManifold(bs *submBuilderSet, w, d, h float64, rng *submRNG) {
	hw, hd := w*0.5, d*0.5

	// Heavy rubber drip pan & steel A-frame stanchion base.
	bs.rubberDeck.AddBox(-hw, 0, -hd, hw, 0.045, hd)
	bs.darkSteel.AddBox(-hw+0.08, 0.045, -hd+0.10, hw-0.08, 0.12, hd-0.10)

	// Main vertical naval steel manifold backing frame.
	panW := w * 0.72
	hpw := panW * 0.5
	bs.hullSteel.AddBox(-hpw, 0.12, -0.18, hpw, h-0.12, 0.02)
	for _, sx := range []float64{-hpw - 0.05, hpw + 0.05} {
		bs.darkSteel.AddBox(sx-0.05, 0.12, -0.26, sx+0.05, h-0.06, 0.08)
		bs.darkSteel.AddBeamBetween([3]float64{sx, 0.16, hd - 0.16}, [3]float64{sx, 1.35, 0.04}, 0.07, 0.07)
	}

	// Horizontal red high-pressure air header and yellow hydraulic return header.
	redY := 0.88
	yelY := 1.48
	bs.pipeRed.AddCylinderBetween([3]float64{-hpw - 0.16, redY, 0.16}, [3]float64{hpw + 0.16, redY, 0.16}, 0.058, 0.058, 14, true, true)
	bs.pipeYellow.AddCylinderBetween([3]float64{-hpw - 0.16, yelY, 0.16}, [3]float64{hpw + 0.16, yelY, 0.16}, 0.052, 0.052, 14, true, true)

	// 6 vertical riser pipes with flanged collars and spoked brass handwheel valves.
	valves := 6
	for i := range valves {
		vx := -hpw + 0.24 + (panW-0.48)*float64(i)/float64(valves-1)
		if i%2 == 0 {
			bs.pipeRed.AddCylinderBetween([3]float64{vx, 0.14, 0.16}, [3]float64{vx, h - 0.24, 0.16}, 0.036, 0.036, 10, true, true)
		} else {
			bs.pipeYellow.AddCylinderBetween([3]float64{vx, 0.14, 0.16}, [3]float64{vx, h - 0.24, 0.16}, 0.036, 0.036, 10, true, true)
		}
		vy := redY
		if i%2 == 1 {
			vy = yelY
		}
		// Flanged valve body & brass wheel rotated per seed.
		bs.darkSteel.AddCylinderBetween([3]float64{vx, vy, 0.04}, [3]float64{vx, vy, 0.26}, 0.068, 0.056, 10, true, true)
		bs.chrome.AddCylinderBetween([3]float64{vx, vy, 0.24}, [3]float64{vx, vy, 0.34}, 0.022, 0.022, 8, true, true)
		submAddValveWheel(&bs.brass, [3]float64{vx, vy, 0.35}, 0.135, 0.018, 5, 0, 0, rng.RangeF(0, math.Pi))
	}

	// Upper row of 4 circular brass-bezeled pressure gauges with glass faces & status LEDs.
	for i := range 4 {
		gx := -hpw + 0.32 + (panW-0.64)*float64(i)/3.0
		gy := h - 0.44
		bs.brass.AddTorus([3]float64{gx, gy, 0.06}, 0.11, 0.016, 18, 6, math.Pi*0.5, 0, 0)
		bs.sonarCRT.AddCylinderBetween([3]float64{gx, gy, 0.02}, [3]float64{gx, gy, 0.05}, 0.098, 0.098, 16, true, true)
		bs.glass.AddCylinderBetween([3]float64{gx, gy, 0.055}, [3]float64{gx, gy, 0.068}, 0.102, 0.102, 16, true, true)
		if i%2 == 0 {
			bs.ledAmber.AddBox(gx-0.035, gy-0.18, 0.02, gx+0.035, gy-0.13, 0.05)
		} else {
			bs.ledCrimson.AddBox(gx-0.035, gy-0.18, 0.02, gx+0.035, gy-0.13, 0.05)
		}
	}

	// Side-mounted twin vertical high-pressure compressed-air accumulator flasks.
	for _, side := range []float64{-1, 1} {
		fx := side * (hpw + 0.28)
		bs.darkSteel.AddCylinder(fx, 0.12, -0.04, 0.145, 0.145, 1.55, 16, true, true)
		bs.darkSteel.AddSphere([3]float64{fx, 1.67, -0.04}, 0.145, 0.16, 0.145, 8, 14)
		bs.pipeYellow.AddCylinder(fx, 1.26, -0.04, 0.150, 0.150, 0.14, 16, true, true)
		bs.brass.AddCylinder(fx, 1.80, -0.04, 0.042, 0.036, 0.14, 10, true, true)
		bs.pipeRed.AddCylinderBetween([3]float64{fx, 1.88, -0.04}, [3]float64{side * hpw, 1.88, 0.16}, 0.026, 0.026, 8, true, true)
	}

	// Emergency MBT blow pull-levers (crimson handles) on lower front rail.
	for _, lx := range []float64{-0.26, 0.26} {
		bs.chrome.AddCylinderBetween([3]float64{lx, 0.44, 0.02}, [3]float64{lx, 0.58, 0.28}, 0.016, 0.016, 8, true, true)
		bs.pipeRed.AddCylinderBetween([3]float64{lx - 0.08, 0.58, 0.28}, [3]float64{lx + 0.08, 0.58, 0.28}, 0.026, 0.026, 8, true, true)
	}
}

// -----------------------------------------------------------------------------
// 8. sub-bridge: Assembled submarine control room / attack center combining
//    periscope station, helm console, sonar desk, ballast manifold, bulkhead
//    hatch, bunk alcove, and ribbed pressure-hull deck with overhead pipes
// -----------------------------------------------------------------------------

func submBuildSubBridge(bs *submBuilderSet, w, d, h float64, rng *submRNG) {
	hw, hd := w*0.5, d*0.5
	deckH := 0.16

	// Ribbed rubber submarine deck floor with raised steel trim border.
	bs.rubberDeck.AddBox(-hw, 0, -hd, hw, deckH, hd)
	bs.darkSteel.AddBox(-hw, 0, -hd, hw, deckH+0.02, -hd+0.16)
	bs.darkSteel.AddBox(-hw, 0, hd-0.16, hw, deckH+0.02, hd)
	bs.darkSteel.AddBox(-hw, 0, -hd, -hw+0.16, deckH+0.02, hd)
	bs.darkSteel.AddBox(hw-0.16, 0, -hd, hw, deckH+0.02, hd)

	// Curved pressure-hull framing ribs along port & starboard walls and overhead arch beams.
	ribs := 6
	for i := range ribs {
		rz := -hd + 0.45 + (d-0.90)*float64(i)/float64(ribs-1)
		// Left & right angled hull ribs curving inward near the overhead.
		bs.hullSteel.AddBeamBetween([3]float64{-hw + 0.14, deckH, rz}, [3]float64{-hw + 0.24, h * 0.56, rz}, 0.16, 0.22)
		bs.hullSteel.AddBeamBetween([3]float64{-hw + 0.24, h * 0.56, rz}, [3]float64{-hw * 0.56, h - 0.14, rz}, 0.16, 0.22)
		bs.hullSteel.AddBeamBetween([3]float64{hw - 0.14, deckH, rz}, [3]float64{hw - 0.24, h * 0.56, rz}, 0.16, 0.22)
		bs.hullSteel.AddBeamBetween([3]float64{hw - 0.24, h * 0.56, rz}, [3]float64{hw * 0.56, h - 0.14, rz}, 0.16, 0.22)
		// Overhead ceiling cross-beam.
		bs.darkSteel.AddBeamBetween([3]float64{-hw * 0.56, h - 0.14, rz}, [3]float64{hw * 0.56, h - 0.14, rz}, 0.16, 0.18)
	}

	// Longitudinal overhead red & yellow pressure-hull mains and battle-lantern fixtures.
	bs.pipeRed.AddCylinderBetween([3]float64{-hw * 0.42, h - 0.28, -hd + 0.20}, [3]float64{-hw * 0.42, h - 0.28, hd - 0.20}, 0.055, 0.055, 10, true, true)
	bs.pipeYellow.AddCylinderBetween([3]float64{hw * 0.42, h - 0.28, -hd + 0.20}, [3]float64{hw * 0.42, h - 0.28, hd - 0.20}, 0.055, 0.055, 10, true, true)
	for _, lz := range []float64{-hd * 0.42, 0.0, hd * 0.42} {
		bs.darkSteel.AddBox(-0.34, h-0.26, lz-0.10, 0.34, h-0.16, lz+0.10)
		bs.ledCrimson.AddBox(-0.28, h-0.28, lz-0.06, 0.28, h-0.25, lz+0.06)
	}

	// 1. Centerpiece attack periscope station on central dais.
	var peri submBuilderSet
	submBuildPeriscopeStation(&peri, 2.2, 2.2, 3.2, rng)
	submAppendSet(bs, &peri, [3]float64{0, deckH, -0.15}, 0, 0, 0, 0.94)

	// 2. Forward helm & diving planes console.
	var helm submBuilderSet
	submBuildHelmConsole(&helm, 2.6, 1.8, 1.95, rng)
	submAppendSet(bs, &helm, [3]float64{0, deckH, hd * 0.58}, 0, math.Pi, 0, 0.92)

	// 3. Port-side sonar operator desk facing inward toward the attack plot.
	var sonar submBuilderSet
	submBuildSonarDesk(&sonar, 2.4, 1.6, 2.1, rng)
	submAppendSet(bs, &sonar, [3]float64{-hw * 0.62, deckH, 0.35}, 0, math.Pi*0.5, 0, 0.92)

	// 4. Starboard-side main ballast tank valve manifold along the hull ribs.
	var ballast submBuilderSet
	submBuildBallastManifold(&ballast, 3.0, 1.3, 2.5, rng)
	submAppendSet(bs, &ballast, [3]float64{hw * 0.64, deckH, 0.15}, 0, -math.Pi*0.5, 0, 0.92)

	// 5. Aft watertight pressure bulkhead hatch sealing the compartment.
	var hatch submBuilderSet
	submBuildBulkheadHatch(&hatch, 2.4, 1.4, 2.65, rng)
	submAppendSet(bs, &hatch, [3]float64{0, deckH, -hd + 0.78}, 0, 0, 0, 0.96)

	// 6. Aft-port crew hot-racking bunk alcove.
	var bunk submBuilderSet
	submBuildBunkBay(&bunk, 2.2, 1.1, 2.35, rng)
	submAppendSet(bs, &bunk, [3]float64{-hw * 0.62, deckH, -hd * 0.60}, 0, math.Pi*0.5, 0, 0.88)

	// 7. Forward-starboard ready torpedo rack tucked along the bow bay edge.
	var torp submBuilderSet
	submBuildTorpedoRack(&torp, 3.8, 2.2, 2.6, rng)
	submAppendSet(bs, &torp, [3]float64{hw * 0.54, deckH, -hd * 0.62}, 0, 0, 0, 0.66)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with naval interior lighting
// -----------------------------------------------------------------------------

// BuildSubmarineSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// submarine control room or naval prop GLB asset under style-matched interior lighting.
func BuildSubmarineSceneDoc(glbRelPath string, report SubmarineReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(3.4, radius*2.40)

	az := 0.52
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.25, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := submLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := submResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = submResolveStyle(DefaultSubmarineStyle)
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

	modelID := "submarine_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    submRoundF32(camX),
			Y:    submRoundF32(camY),
			PosZ: submRoundF32(camZ),
			RotX: submRoundF32(camPitch),
			RotY: submRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "bridge_key",
			Name: "Bridge Overhead Key",
			X:    submRoundF32(cx - dist*0.65),
			Y:    submRoundF32(cy + dist*1.12),
			PosZ: submRoundF32(cz + dist*0.58),
			RotX: -0.62,
			RotY: -0.68,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "compartment_fill",
			Name: "Compartment Accent Fill",
			X:    submRoundF32(cx + spanX*0.74),
			Y:    submRoundF32(max(2.0, spanY*0.86)),
			PosZ: submRoundF32(cz - spanZ*0.56),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     submRoundF32(max(16.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Submarine " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Submarine - " + report.Type,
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

// BuildSubmarineSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated submarine asset.
func BuildSubmarineSceneYAML(glbRelPath string, report SubmarineReport) ([]byte, error) {
	doc := BuildSubmarineSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate submarine scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode submarine scene: %w", err)
	}
	return raw, nil
}

func submLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(submClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func submRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
