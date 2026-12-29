package sceneperf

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

// Supported procedural Parisian patisserie & chocolatier prop presets for BuildPatisserie.
const (
	PatisserieTypePastryVitrine      = "pastry-vitrine"
	PatisserieTypeMacaronTower       = "macaron-tower"
	PatisserieTypeChocolateFountain  = "chocolate-fountain"
	PatisserieTypeMarbleCafeCounter  = "marble-cafe-counter"
	PatisserieTypeBistroTableSet     = "bistro-table-set"
	PatisserieTypeCakePedestal       = "cake-pedestal"
	PatisserieTypeBreadRack          = "bread-rack"
	PatisserieTypeParisianPatisserie = "parisian-patisserie"
)

// Supported material and lighting styles for BuildPatisserie.
const (
	PatisserieStyleParisPistachio = "paris-pistachio"
	PatisserieStyleRoseMacaron    = "rose-macaron"
	PatisserieStyleBelgianCocoa   = "belgian-cocoa"
	PatisserieStyleGildedIvory    = "gilded-ivory"
)

// Defaults for procedural Parisian patisserie asset generation.
const (
	DefaultPatisserieType  = PatisserieTypePastryVitrine
	DefaultPatisserieStyle = PatisserieStyleParisPistachio
	DefaultPatisserieSeed  = int64(1)
)

// PatisserieTypes returns all 8 supported patisserie prop presets in canonical order.
func PatisserieTypes() []string {
	return []string{
		PatisserieTypePastryVitrine,
		PatisserieTypeMacaronTower,
		PatisserieTypeChocolateFountain,
		PatisserieTypeMarbleCafeCounter,
		PatisserieTypeBistroTableSet,
		PatisserieTypeCakePedestal,
		PatisserieTypeBreadRack,
		PatisserieTypeParisianPatisserie,
	}
}

// PatisserieStyles returns all 4 supported patisserie styles in canonical order.
func PatisserieStyles() []string {
	return []string{
		PatisserieStyleParisPistachio,
		PatisserieStyleRoseMacaron,
		PatisserieStyleBelgianCocoa,
		PatisserieStyleGildedIvory,
	}
}

// PatisserieOptions configures procedural Parisian patisserie prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, clean UVs,
// outward unit normals, tangents, and multi-material PBR slots.
type PatisserieOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// PatisserieReport summarizes a generated procedural patisserie prop asset.
type PatisserieReport struct {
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

type ptsrDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func ptsrDefaultDims(preset string) (ptsrDefaults, bool) {
	switch preset {
	case PatisserieTypePastryVitrine:
		return ptsrDefaults{Width: 1.86, Depth: 0.94, Height: 1.38}, true
	case PatisserieTypeMacaronTower:
		return ptsrDefaults{Width: 0.56, Depth: 0.56, Height: 0.88}, true
	case PatisserieTypeChocolateFountain:
		return ptsrDefaults{Width: 0.72, Depth: 0.72, Height: 1.08}, true
	case PatisserieTypeMarbleCafeCounter:
		return ptsrDefaults{Width: 2.64, Depth: 0.98, Height: 1.18}, true
	case PatisserieTypeBistroTableSet:
		return ptsrDefaults{Width: 1.58, Depth: 1.58, Height: 1.02}, true
	case PatisserieTypeCakePedestal:
		return ptsrDefaults{Width: 0.54, Depth: 0.54, Height: 0.68}, true
	case PatisserieTypeBreadRack:
		return ptsrDefaults{Width: 1.44, Depth: 0.58, Height: 2.12}, true
	case PatisserieTypeParisianPatisserie:
		return ptsrDefaults{Width: 7.80, Depth: 5.80, Height: 3.32}, true
	default:
		return ptsrDefaults{}, false
	}
}

type ptsrStyleSpec struct {
	boiserieRGB   [3]float32
	boiserieRough float32
	marbleRGB     [3]float32
	marbleRough   float32
	brassRGB      [3]float32
	brassRough    float32
	glassRGB      [3]float32
	chocolateRGB  [3]float32
	chocRough     float32
	roseRGB       [3]float32
	mintRGB       [3]float32
	lemonRGB      [3]float32
	pastryRGB     [3]float32
	porcelainRGB  [3]float32
	tileRGB       [3]float32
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

func ptsrResolveStyle(name string) (string, ptsrStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultPatisserieStyle
	}
	switch s {
	case PatisserieStyleParisPistachio:
		return s, ptsrStyleSpec{
			boiserieRGB:   [3]float32{0.62, 0.75, 0.64},
			boiserieRough: 0.40,
			marbleRGB:     [3]float32{0.93, 0.92, 0.90},
			marbleRough:   0.16,
			brassRGB:      [3]float32{0.89, 0.72, 0.34},
			brassRough:    0.18,
			glassRGB:      [3]float32{0.88, 0.94, 0.95},
			chocolateRGB:  [3]float32{0.16, 0.08, 0.05},
			chocRough:     0.10,
			roseRGB:       [3]float32{0.92, 0.58, 0.67},
			mintRGB:       [3]float32{0.62, 0.85, 0.72},
			lemonRGB:      [3]float32{0.96, 0.88, 0.50},
			pastryRGB:     [3]float32{0.78, 0.52, 0.24},
			porcelainRGB:  [3]float32{0.96, 0.95, 0.92},
			tileRGB:       [3]float32{0.20, 0.23, 0.21},
			ledRGB:        [3]float32{1.00, 0.89, 0.68},
			ledGain:       4.2,
			skyZenith:     "#dce9e2",
			skyHorizon:    "#f6efe4",
			skyGround:     "#d8d2c7",
			fogColor:      "#efe9df",
			keyHex:        "#fff4e0",
			fillHex:       "#d4ece0",
			ambientHex:    "#e2e7df",
			keyIntensity:  2.45,
			fillIntensity: 1.25,
			ambientInt:    0.58,
			iblInt:        0.74,
			fogDensity:    0.0012,
		}, nil
	case PatisserieStyleRoseMacaron:
		return s, ptsrStyleSpec{
			boiserieRGB:   [3]float32{0.86, 0.67, 0.71},
			boiserieRough: 0.38,
			marbleRGB:     [3]float32{0.95, 0.92, 0.90},
			marbleRough:   0.15,
			brassRGB:      [3]float32{0.92, 0.71, 0.52},
			brassRough:    0.17,
			glassRGB:      [3]float32{0.94, 0.90, 0.92},
			chocolateRGB:  [3]float32{0.22, 0.10, 0.07},
			chocRough:     0.11,
			roseRGB:       [3]float32{0.89, 0.42, 0.56},
			mintRGB:       [3]float32{0.70, 0.84, 0.74},
			lemonRGB:      [3]float32{0.98, 0.84, 0.60},
			pastryRGB:     [3]float32{0.81, 0.55, 0.27},
			porcelainRGB:  [3]float32{0.98, 0.94, 0.93},
			tileRGB:       [3]float32{0.31, 0.24, 0.26},
			ledRGB:        [3]float32{1.00, 0.85, 0.72},
			ledGain:       4.4,
			skyZenith:     "#f0dce2",
			skyHorizon:    "#fbeee8",
			skyGround:     "#dfd1ce",
			fogColor:      "#f5e7e4",
			keyHex:        "#ffeedc",
			fillHex:       "#f8cfd9",
			ambientHex:    "#eedce0",
			keyIntensity:  2.40,
			fillIntensity: 1.30,
			ambientInt:    0.60,
			iblInt:        0.76,
			fogDensity:    0.0013,
		}, nil
	case PatisserieStyleBelgianCocoa:
		return s, ptsrStyleSpec{
			boiserieRGB:   [3]float32{0.26, 0.17, 0.13},
			boiserieRough: 0.44,
			marbleRGB:     [3]float32{0.90, 0.86, 0.80},
			marbleRough:   0.18,
			brassRGB:      [3]float32{0.84, 0.64, 0.28},
			brassRough:    0.22,
			glassRGB:      [3]float32{0.90, 0.88, 0.84},
			chocolateRGB:  [3]float32{0.11, 0.05, 0.03},
			chocRough:     0.08,
			roseRGB:       [3]float32{0.76, 0.34, 0.40},
			mintRGB:       [3]float32{0.56, 0.72, 0.55},
			lemonRGB:      [3]float32{0.90, 0.74, 0.42},
			pastryRGB:     [3]float32{0.74, 0.47, 0.20},
			porcelainRGB:  [3]float32{0.94, 0.90, 0.84},
			tileRGB:       [3]float32{0.14, 0.11, 0.10},
			ledRGB:        [3]float32{1.00, 0.78, 0.44},
			ledGain:       4.8,
			skyZenith:     "#241914",
			skyHorizon:    "#4a3529",
			skyGround:     "#1a120e",
			fogColor:      "#35251c",
			keyHex:        "#ffddb0",
			fillHex:       "#d89c60",
			ambientHex:    "#5c4436",
			keyIntensity:  2.35,
			fillIntensity: 1.35,
			ambientInt:    0.44,
			iblInt:        0.62,
			fogDensity:    0.0018,
		}, nil
	case PatisserieStyleGildedIvory:
		return s, ptsrStyleSpec{
			boiserieRGB:   [3]float32{0.91, 0.88, 0.81},
			boiserieRough: 0.36,
			marbleRGB:     [3]float32{0.96, 0.96, 0.95},
			marbleRough:   0.14,
			brassRGB:      [3]float32{0.95, 0.78, 0.32},
			brassRough:    0.16,
			glassRGB:      [3]float32{0.90, 0.94, 0.98},
			chocolateRGB:  [3]float32{0.18, 0.09, 0.06},
			chocRough:     0.09,
			roseRGB:       [3]float32{0.88, 0.62, 0.74},
			mintRGB:       [3]float32{0.68, 0.86, 0.80},
			lemonRGB:      [3]float32{0.97, 0.91, 0.56},
			pastryRGB:     [3]float32{0.82, 0.58, 0.28},
			porcelainRGB:  [3]float32{0.98, 0.98, 0.96},
			tileRGB:       [3]float32{0.24, 0.25, 0.28},
			ledRGB:        [3]float32{1.00, 0.93, 0.76},
			ledGain:       4.5,
			skyZenith:     "#e4e8f0",
			skyHorizon:    "#f9f5ec",
			skyGround:     "#dedad2",
			fogColor:      "#f2eee6",
			keyHex:        "#fff8eb",
			fillHex:       "#e2e9f5",
			ambientHex:    "#eceae4",
			keyIntensity:  2.55,
			fillIntensity: 1.20,
			ambientInt:    0.62,
			iblInt:        0.78,
			fogDensity:    0.0011,
		}, nil
	default:
		return "", ptsrStyleSpec{}, fmt.Errorf("scene: unsupported patisserie style %q (want one of: %s)", name, strings.Join(PatisserieStyles(), ", "))
	}
}

type ptsrResolvedOpts struct {
	preset  string
	style   string
	palette ptsrStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims ptsrDefaults
	seed    int64
}

func ptsrIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func ptsrResolveOptions(opts PatisserieOptions) (ptsrResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultPatisserieType
	}
	defs, ok := ptsrDefaultDims(preset)
	if !ok {
		return ptsrResolvedOpts{}, fmt.Errorf("scene: unsupported patisserie type %q (want one of: %s)", opts.Type, strings.Join(PatisserieTypes(), ", "))
	}

	styleName, pal, err := ptsrResolveStyle(opts.Style)
	if err != nil {
		return ptsrResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !ptsrIsPosFinite(w) {
		return ptsrResolvedOpts{}, fmt.Errorf("scene: patisserie width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !ptsrIsPosFinite(d) {
		return ptsrResolvedOpts{}, fmt.Errorf("scene: patisserie depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !ptsrIsPosFinite(h) {
		return ptsrResolvedOpts{}, fmt.Errorf("scene: patisserie height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultPatisserieSeed
	}

	return ptsrResolvedOpts{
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

// ptsrRNG is a deterministic xorshift64* PRNG for patisserie prop generation.
type ptsrRNG struct {
	state uint64
}

func ptsrNewRNG(seed int64) *ptsrRNG {
	s := uint64(seed) ^ 0x5041544953534552
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &ptsrRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *ptsrRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *ptsrRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *ptsrRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

func (r *ptsrRNG) IntN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// ptsrMeshBuilder accumulates geometry for one PBR material slot.
type ptsrMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type ptsrBuilderSet struct {
	boiserie  ptsrMeshBuilder
	marble    ptsrMeshBuilder
	brass     ptsrMeshBuilder
	glass     ptsrMeshBuilder
	chocolate ptsrMeshBuilder
	rose      ptsrMeshBuilder
	mint      ptsrMeshBuilder
	lemon     ptsrMeshBuilder
	pastry    ptsrMeshBuilder
	porcelain ptsrMeshBuilder
	tile      ptsrMeshBuilder
	led       ptsrMeshBuilder
}

func (bs *ptsrBuilderSet) AllBuilders() []*ptsrMeshBuilder {
	return []*ptsrMeshBuilder{
		&bs.boiserie,
		&bs.marble,
		&bs.brass,
		&bs.glass,
		&bs.chocolate,
		&bs.rose,
		&bs.mint,
		&bs.lemon,
		&bs.pastry,
		&bs.porcelain,
		&bs.tile,
		&bs.led,
	}
}

func (bs *ptsrBuilderSet) macaronSlot(idx int) *ptsrMeshBuilder {
	switch ((idx % 3) + 3) % 3 {
	case 0:
		return &bs.rose
	case 1:
		return &bs.mint
	default:
		return &bs.lemon
	}
}

func ptsrClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func ptsrVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func ptsrVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func ptsrVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func ptsrVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func ptsrVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func ptsrVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func ptsrVecNorm(a [3]float64) [3]float64 {
	l := ptsrVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func ptsrToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func ptsrRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func ptsrPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *ptsrMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := ptsrVecSub(c, a)
	ac := ptsrVecSub(d, a)
	cr := ptsrVecCross(ab, ac)
	if ptsrVecLen(cr) < 1e-12 {
		return
	}
	n := ptsrVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := ptsrToVec3(n)
	b.Pos = append(b.Pos, ptsrToVec3(a), ptsrToVec3(c), ptsrToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		ptsrPlanarUV(a, n, uvScale),
		ptsrPlanarUV(c, n, uvScale),
		ptsrPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *ptsrMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := ptsrVecSub(c, a)
	ad := ptsrVecSub(e, a)
	cr := ptsrVecCross(ab, ad)
	if ptsrVecLen(cr) < 1e-12 {
		cr = ptsrVecCross(ptsrVecSub(d, c), ptsrVecSub(e, c))
		if ptsrVecLen(cr) < 1e-12 {
			return
		}
	}
	n := ptsrVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := ptsrToVec3(n)
	b.Pos = append(b.Pos, ptsrToVec3(a), ptsrToVec3(c), ptsrToVec3(d), ptsrToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		ptsrPlanarUV(a, n, uvScale),
		ptsrPlanarUV(c, n, uvScale),
		ptsrPlanarUV(d, n, uvScale),
		ptsrPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *ptsrMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *ptsrMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return ptsrVecAdd(center, ptsrRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *ptsrMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	if segs < 4 || h < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	y1 := y0 + h
	dr := rBot - rTop
	slopeLen := math.Sqrt(h*h + dr*dr)
	ny := dr / slopeLen
	nr := h / slopeLen

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}

		n0 := ptsrVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := ptsrVecNorm([3]float64{c1 * nr, ny, s1 * nr})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, ptsrToVec3(p00), ptsrToVec3(p01), ptsrToVec3(p11), ptsrToVec3(p10))
			b.Nrm = append(b.Nrm, ptsrToVec3(n0), ptsrToVec3(n0), ptsrToVec3(n1), ptsrToVec3(n1))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: 0},
				math3d.Vec2{X: u0, Y: float32(h)},
				math3d.Vec2{X: u1, Y: float32(h)},
				math3d.Vec2{X: u1, Y: 0},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		} else if rBot > 1e-6 {
			b.AddTri(p00, p01, p10, 1.0)
		} else if rTop > 1e-6 {
			b.AddTri(p00, p01, p11, 1.0)
		}
	}

	if capBot && rBot > 1e-6 {
		center := [3]float64{cx, y0, cz}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + rBot*math.Cos(a0), y0, cz + rBot*math.Sin(a0)}
			p1 := [3]float64{cx + rBot*math.Cos(a1), y0, cz + rBot*math.Sin(a1)}
			b.AddTri(center, p0, p1, 1.0)
		}
	}
	if capTop && rTop > 1e-6 {
		center := [3]float64{cx, y1, cz}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + rTop*math.Cos(a0), y1, cz + rTop*math.Sin(a0)}
			p1 := [3]float64{cx + rTop*math.Cos(a1), y1, cz + rTop*math.Sin(a1)}
			b.AddTri(center, p1, p0, 1.0)
		}
	}
}

func (b *ptsrMeshBuilder) AddCylinderBetween(a, c [3]float64, rA, rC float64, segs int, capA, capC bool) {
	dir := ptsrVecSub(c, a)
	length := ptsrVecLen(dir)
	if segs < 4 || length < 1e-6 || (rA < 1e-6 && rC < 1e-6) {
		return
	}
	axis := ptsrVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(ptsrVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := ptsrVecNorm(ptsrVecCross(ref, axis))
	vAxis := ptsrVecNorm(ptsrVecCross(axis, uAxis))

	dr := rA - rC
	slopeLen := math.Sqrt(length*length + dr*dr)
	na := dr / slopeLen
	nr := length / slopeLen

	ringPt := func(center [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return ptsrVecAdd(center, ptsrVecAdd(ptsrVecScale(uAxis, r*ca), ptsrVecScale(vAxis, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := ptsrVecAdd(ptsrVecScale(uAxis, ca), ptsrVecScale(vAxis, sa))
		return ptsrVecNorm(ptsrVecAdd(ptsrVecScale(radial, nr), ptsrVecScale(axis, na)))
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		p00 := ringPt(a, rA, a0)
		p10 := ringPt(a, rA, a1)
		p11 := ringPt(c, rC, a1)
		p01 := ringPt(c, rC, a0)
		n0 := ringNrm(a0)
		n1 := ringNrm(a1)
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		if rA > 1e-6 && rC > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, ptsrToVec3(p00), ptsrToVec3(p10), ptsrToVec3(p11), ptsrToVec3(p01))
			b.Nrm = append(b.Nrm, ptsrToVec3(n0), ptsrToVec3(n1), ptsrToVec3(n1), ptsrToVec3(n0))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: 0},
				math3d.Vec2{X: u1, Y: 0},
				math3d.Vec2{X: u1, Y: float32(length)},
				math3d.Vec2{X: u0, Y: float32(length)},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		} else if rA > 1e-6 {
			b.AddTri(p00, p10, p01, 1.0)
		} else if rC > 1e-6 {
			b.AddTri(p00, p11, p01, 1.0)
		}
	}

	if capA && rA > 1e-6 {
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			b.AddTri(a, ringPt(a, rA, a1), ringPt(a, rA, a0), 1.0)
		}
	}
	if capC && rC > 1e-6 {
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			b.AddTri(c, ringPt(c, rC, a0), ringPt(c, rC, a1), 1.0)
		}
	}
}

func (b *ptsrMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
	if stacks < 3 || slices < 4 || rx < 1e-6 || ry < 1e-6 || rz < 1e-6 {
		return
	}
	for i := range stacks {
		phi0 := -math.Pi*0.5 + math.Pi*float64(i)/float64(stacks)
		phi1 := -math.Pi*0.5 + math.Pi*float64(i+1)/float64(stacks)
		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)
		for j := range slices {
			th0 := 2.0 * math.Pi * float64(j) / float64(slices)
			th1 := 2.0 * math.Pi * float64(j+1) / float64(slices)
			ct0, st0 := math.Cos(th0), math.Sin(th0)
			ct1, st1 := math.Cos(th1), math.Sin(th1)

			pt := func(cp, sp, ct, st float64) ([3]float64, [3]float64) {
				p := [3]float64{center[0] + rx*cp*ct, center[1] + ry*sp, center[2] + rz*cp*st}
				n := ptsrVecNorm([3]float64{cp * ct / rx, sp / ry, cp * st / rz})
				return p, n
			}
			p00, n00 := pt(cp0, sp0, ct0, st0)
			p10, n10 := pt(cp0, sp0, ct1, st1)
			p11, n11 := pt(cp1, sp1, ct1, st1)
			p01, n01 := pt(cp1, sp1, ct0, st0)

			u0 := float32(float64(j) / float64(slices))
			u1 := float32(float64(j+1) / float64(slices))
			v0 := float32(float64(i) / float64(stacks))
			v1 := float32(float64(i+1) / float64(stacks))

			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, ptsrToVec3(p00), ptsrToVec3(p01), ptsrToVec3(p11), ptsrToVec3(p10))
			b.Nrm = append(b.Nrm, ptsrToVec3(n00), ptsrToVec3(n01), ptsrToVec3(n11), ptsrToVec3(n10))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u0, Y: v1},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u1, Y: v0},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		}
	}
}

func (b *ptsrMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majSegs, minSegs int, rx, ry, rz float64) {
	if majSegs < 6 || minSegs < 4 || majorR < 1e-6 || minorR < 1e-6 {
		return
	}
	pt := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		wp := ptsrVecAdd(center, ptsrRotEuler(lp, rx, ry, rz))
		wn := ptsrVecNorm(ptsrRotEuler(ln, rx, ry, rz))
		return wp, wn
	}
	for i := range majSegs {
		u0 := 2.0 * math.Pi * float64(i) / float64(majSegs)
		u1 := 2.0 * math.Pi * float64(i+1) / float64(majSegs)
		for j := range minSegs {
			v0 := 2.0 * math.Pi * float64(j) / float64(minSegs)
			v1 := 2.0 * math.Pi * float64(j+1) / float64(minSegs)
			p00, n00 := pt(u0, v0)
			p10, n10 := pt(u1, v0)
			p11, n11 := pt(u1, v1)
			p01, n01 := pt(u0, v1)

			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, ptsrToVec3(p00), ptsrToVec3(p01), ptsrToVec3(p11), ptsrToVec3(p10))
			b.Nrm = append(b.Nrm, ptsrToVec3(n00), ptsrToVec3(n01), ptsrToVec3(n11), ptsrToVec3(n10))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: float32(i) / float32(majSegs), Y: float32(j) / float32(minSegs)},
				math3d.Vec2{X: float32(i) / float32(majSegs), Y: float32(j+1) / float32(minSegs)},
				math3d.Vec2{X: float32(i+1) / float32(majSegs), Y: float32(j+1) / float32(minSegs)},
				math3d.Vec2{X: float32(i+1) / float32(majSegs), Y: float32(j) / float32(minSegs)},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		}
	}
}

func (b *ptsrMeshBuilder) AddLathe(cx, y0, cz float64, profile [][2]float64, segs int, capBot, capTop bool) {
	if len(profile) < 2 || segs < 4 {
		return
	}
	for k := 0; k < len(profile)-1; k++ {
		r0, h0 := profile[k][0], profile[k][1]
		r1, h1 := profile[k+1][0], profile[k+1][1]
		dh := h1 - h0
		dr := r0 - r1
		slopeLen := math.Sqrt(dh*dh + dr*dr)
		if slopeLen < 1e-7 {
			continue
		}
		ny := dr / slopeLen
		nr := dh / slopeLen
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p00 := [3]float64{cx + r0*c0, y0 + h0, cz + r0*s0}
			p10 := [3]float64{cx + r0*c1, y0 + h0, cz + r0*s1}
			p11 := [3]float64{cx + r1*c1, y0 + h1, cz + r1*s1}
			p01 := [3]float64{cx + r1*c0, y0 + h1, cz + r1*s0}

			n0 := ptsrVecNorm([3]float64{c0 * nr, ny, s0 * nr})
			n1 := ptsrVecNorm([3]float64{c1 * nr, ny, s1 * nr})
			u0 := float32(float64(i) / float64(segs))
			u1 := float32(float64(i+1) / float64(segs))
			v0 := float32(h0)
			v1 := float32(h1)

			if r0 > 1e-6 && r1 > 1e-6 {
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos, ptsrToVec3(p00), ptsrToVec3(p01), ptsrToVec3(p11), ptsrToVec3(p10))
				b.Nrm = append(b.Nrm, ptsrToVec3(n0), ptsrToVec3(n0), ptsrToVec3(n1), ptsrToVec3(n1))
				b.Uv = append(b.Uv,
					math3d.Vec2{X: u0, Y: v0},
					math3d.Vec2{X: u0, Y: v1},
					math3d.Vec2{X: u1, Y: v1},
					math3d.Vec2{X: u1, Y: v0},
				)
				b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
			} else if r0 > 1e-6 {
				b.AddTri(p00, p01, p10, 1.0)
			} else if r1 > 1e-6 {
				b.AddTri(p00, p01, p11, 1.0)
			}
		}
	}
	first := profile[0]
	if capBot && first[0] > 1e-6 {
		r0, h0 := first[0], first[1]
		center := [3]float64{cx, y0 + h0, cz}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + r0*math.Cos(a0), y0 + h0, cz + r0*math.Sin(a0)}
			p1 := [3]float64{cx + r0*math.Cos(a1), y0 + h0, cz + r0*math.Sin(a1)}
			b.AddTri(center, p0, p1, 1.0)
		}
	}
	last := profile[len(profile)-1]
	if capTop && last[0] > 1e-6 {
		r1, h1 := last[0], last[1]
		center := [3]float64{cx, y0 + h1, cz}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + r1*math.Cos(a0), y0 + h1, cz + r1*math.Sin(a0)}
			p1 := [3]float64{cx + r1*math.Cos(a1), y0 + h1, cz + r1*math.Sin(a1)}
			b.AddTri(center, p1, p0, 1.0)
		}
	}
}

func (b *ptsrMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invSX := 1.0 / max(1e-9, sx)
	invSY := 1.0 / max(1e-9, sy)
	invSZ := 1.0 / max(1e-9, sz)
	for i := range b.Pos {
		p := b.Pos[i]
		b.Pos[i] = math3d.Vec3{
			X: float32(float64(p.X) * sx),
			Y: float32(float64(p.Y)*sy + dy),
			Z: float32(float64(p.Z) * sz),
		}
		n := b.Nrm[i]
		nn := ptsrVecNorm([3]float64{
			float64(n.X) * invSX,
			float64(n.Y) * invSY,
			float64(n.Z) * invSZ,
		})
		b.Nrm[i] = ptsrToVec3(nn)
	}
}

func ptsrSetBoundsY(bs *ptsrBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range bs.AllBuilders() {
		for _, p := range b.Pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
			if float64(p.Y) > maxY {
				maxY = float64(p.Y)
			}
		}
	}
	return minY, maxY
}

func ptsrAppendBuilder(dst, src *ptsrMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	base := uint32(len(dst.Pos))
	for i := range src.Pos {
		p := [3]float64{float64(src.Pos[i].X) * scale, float64(src.Pos[i].Y) * scale, float64(src.Pos[i].Z) * scale}
		rp := ptsrVecAdd(offset, ptsrRotEuler(p, rx, ry, rz))
		n := [3]float64{float64(src.Nrm[i].X), float64(src.Nrm[i].Y), float64(src.Nrm[i].Z)}
		rn := ptsrVecNorm(ptsrRotEuler(n, rx, ry, rz))
		dst.Pos = append(dst.Pos, ptsrToVec3(rp))
		dst.Nrm = append(dst.Nrm, ptsrToVec3(rn))
		dst.Uv = append(dst.Uv, src.Uv[i])
	}
	for _, ix := range src.Idx {
		dst.Idx = append(dst.Idx, base+ix)
	}
}

func ptsrAppendSet(dst, src *ptsrBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dAll := dst.AllBuilders()
	sAll := src.AllBuilders()
	for i := range dAll {
		ptsrAppendBuilder(dAll[i], sAll[i], offset, rx, ry, rz, scale)
	}
}

// -----------------------------------------------------------------------------
// Reusable Parisian patisserie sub-props (macarons, croissants, tarts, eclairs,
// espresso cups, pendant globe lamps, price plaques)
// -----------------------------------------------------------------------------

func ptsrAddMacaron(bs *ptsrBuilderSet, center [3]float64, r float64, flavorIdx int, rx, ry, rz float64) {
	shell := bs.macaronSlot(flavorIdx)
	// Bottom shell, creamy filling ring, top domed shell.
	if rx == 0 && ry == 0 && rz == 0 {
		shell.AddSphere([3]float64{center[0], center[1] - r*0.26, center[2]}, r, r*0.36, r, 5, 10)
		bs.porcelain.AddCylinder(center[0], center[1]-r*0.18, center[2], r*0.92, r*0.92, r*0.36, 10, true, true)
		shell.AddSphere([3]float64{center[0], center[1] + r*0.26, center[2]}, r, r*0.38, r, 5, 10)
		return
	}
	var tmp ptsrBuilderSet
	s := tmp.macaronSlot(flavorIdx)
	s.AddSphere([3]float64{0, -r * 0.26, 0}, r, r*0.36, r, 4, 8)
	tmp.porcelain.AddCylinder(0, -r*0.18, 0, r*0.92, r*0.92, r*0.36, 8, true, true)
	s.AddSphere([3]float64{0, r * 0.26, 0}, r, r*0.38, r, 4, 8)
	ptsrAppendSet(bs, &tmp, center, rx, ry, rz, 1.0)
}

func ptsrAddCroissant(bs *ptsrBuilderSet, cx, y0, cz, scale, yaw float64) {
	// Crescent formed from 5 tapered golden pastry segments along a curved arc.
	const segs = 5
	arcR := 0.068 * scale
	radii := [segs]float64{0.013, 0.022, 0.028, 0.022, 0.013}
	for i := range segs {
		t := -0.95 + 1.90*float64(i)/float64(segs-1)
		lx := arcR * math.Sin(t)
		lz := arcR * (1.0 - math.Cos(t)) * 0.72
		p := ptsrRotEuler([3]float64{lx, radii[i] * scale * 0.78, lz}, 0, yaw, 0)
		r := radii[i] * scale
		bs.pastry.AddSphere(
			[3]float64{cx + p[0], y0 + p[1], cz + p[2]},
			r*1.12, r*0.84, r*1.06, 5, 8,
		)
	}
}

func ptsrAddFruitTart(bs *ptsrBuilderSet, cx, y0, cz, r float64, topping int) {
	// Fluted golden tart shell.
	bs.pastry.AddLathe(cx, y0, cz, [][2]float64{
		{r * 0.82, 0},
		{r * 0.96, r * 0.30},
		{r * 1.00, r * 0.34},
		{r * 0.86, r * 0.34},
	}, 14, true, true)
	// Custard bed.
	bs.lemon.AddCylinder(cx, y0+r*0.20, cz, r*0.82, r*0.82, r*0.16, 12, false, true)
	// Glazed berry or chocolate ganache crown.
	var crown *ptsrMeshBuilder
	switch topping % 3 {
	case 0:
		crown = &bs.rose
	case 1:
		crown = &bs.chocolate
	default:
		crown = &bs.mint
	}
	for k := range 6 {
		a := 2.0 * math.Pi * float64(k) / 6.0
		crown.AddSphere([3]float64{cx + r*0.42*math.Cos(a), y0 + r*0.42, cz + r*0.42*math.Sin(a)}, r*0.24, r*0.22, r*0.24, 4, 7)
	}
	crown.AddSphere([3]float64{cx, y0 + r*0.50, cz}, r*0.25, r*0.25, r*0.25, 4, 7)
}

func ptsrAddChocolateEclair(bs *ptsrBuilderSet, cx, y0, cz, scale, yaw float64) {
	// Choux pastry body + glossy dark chocolate fondant glaze on top.
	length := 0.125 * scale
	rad := 0.020 * scale
	pA := ptsrVecAdd([3]float64{cx, y0 + rad, cz}, ptsrRotEuler([3]float64{-length * 0.42, 0, 0}, 0, yaw, 0))
	pB := ptsrVecAdd([3]float64{cx, y0 + rad, cz}, ptsrRotEuler([3]float64{length * 0.42, 0, 0}, 0, yaw, 0))
	bs.pastry.AddCylinderBetween(pA, pB, rad, rad, 10, true, true)
	bs.pastry.AddSphere(pA, rad, rad, rad, 4, 8)
	bs.pastry.AddSphere(pB, rad, rad, rad, 4, 8)

	gA := [3]float64{pA[0], pA[1] + rad*0.56, pA[2]}
	gB := [3]float64{pB[0], pB[1] + rad*0.56, pB[2]}
	bs.chocolate.AddCylinderBetween(gA, gB, rad*0.76, rad*0.76, 8, true, true)
	// Tiny brass/gold-leaf dot.
	bs.brass.AddBox(cx-0.008*scale, y0+rad*1.92, cz-0.006*scale, cx+0.008*scale, y0+rad*2.02, cz+0.006*scale)
}

func ptsrAddEspressoCup(bs *ptsrBuilderSet, cx, y0, cz, scale float64) {
	// Porcelain saucer.
	bs.porcelain.AddLathe(cx, y0, cz, [][2]float64{
		{0.036 * scale, 0},
		{0.062 * scale, 0.011 * scale},
		{0.058 * scale, 0.013 * scale},
		{0.032 * scale, 0.004 * scale},
	}, 14, true, true)
	// Brass rim accent on saucer.
	bs.brass.AddTorus([3]float64{cx, y0 + 0.012*scale, cz}, 0.060*scale, 0.0022*scale, 14, 5, 0, 0, 0)
	// Porcelain cup.
	bs.porcelain.AddLathe(cx, y0+0.006*scale, cz, [][2]float64{
		{0.022 * scale, 0},
		{0.032 * scale, 0.054 * scale},
		{0.029 * scale, 0.056 * scale},
		{0.020 * scale, 0.010 * scale},
	}, 14, true, false)
	// Coffee crema surface.
	bs.chocolate.AddCylinder(cx, y0+0.044*scale, cz, 0.026*scale, 0.026*scale, 0.004*scale, 12, false, true)
	// Cup handle.
	bs.porcelain.AddTorus([3]float64{cx + 0.033*scale, y0 + 0.036*scale, cz}, 0.013*scale, 0.0035*scale, 10, 5, math.Pi*0.5, 0, 0)
}

func ptsrAddPendantGlobe(bs *ptsrBuilderSet, cx, topY, cz, dropLen, globeR float64) {
	// Brass ceiling canopy.
	bs.brass.AddLathe(cx, topY-0.04, cz, [][2]float64{
		{0.065, 0.04},
		{0.052, 0.015},
		{0.018, 0.0},
	}, 14, true, true)
	// Brass suspension rod.
	rodBot := topY - dropLen + globeR
	bs.brass.AddCylinder(cx, rodBot, cz, 0.009, 0.009, max(0.05, topY-0.03-rodBot), 8, true, true)
	// Brass gallery collar above globe.
	bs.brass.AddCylinder(cx, rodBot-0.022, cz, 0.042, 0.024, 0.034, 14, true, true)
	// Glowing warm milk-glass pendant globe.
	bs.led.AddSphere([3]float64{cx, topY - dropLen, cz}, globeR, globeR, globeR, 8, 14)
	// Bottom brass finial cap.
	bs.brass.AddCylinder(cx, topY-dropLen-globeR-0.022, cz, 0.006, 0.022, 0.024, 10, true, true)
}

func ptsrAddPricePlaque(bs *ptsrBuilderSet, cx, y0, cz, scale float64) {
	bs.brass.AddCylinder(cx, y0, cz, 0.014*scale, 0.012*scale, 0.004*scale, 10, true, true)
	bs.brass.AddCylinder(cx, y0+0.004*scale, cz, 0.0025*scale, 0.0025*scale, 0.036*scale, 6, false, true)
	bs.porcelain.AddOrientedBox([3]float64{cx, y0 + 0.046*scale, cz}, [3]float64{0.058 * scale, 0.030 * scale, 0.005 * scale}, -0.35, 0, 0)
}

// -----------------------------------------------------------------------------
// BuildPatisserie entry point
// -----------------------------------------------------------------------------

// BuildPatisserie generates a deterministic procedural Parisian patisserie &
// chocolatier prop asset aligned flush to y = 0 with clean UVs, outward unit
// normals, tangents, and multi-material PBR slots.
func BuildPatisserie(opts PatisserieOptions) (*scenemodel.Built, PatisserieReport, error) {
	norm, err := ptsrResolveOptions(opts)
	if err != nil {
		return nil, PatisserieReport{}, err
	}

	rng := ptsrNewRNG(norm.seed)
	var bs ptsrBuilderSet

	switch norm.preset {
	case PatisserieTypePastryVitrine:
		ptsrBuildPastryVitrine(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PatisserieTypeMacaronTower:
		ptsrBuildMacaronTower(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PatisserieTypeChocolateFountain:
		ptsrBuildChocolateFountain(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PatisserieTypeMarbleCafeCounter:
		ptsrBuildMarbleCafeCounter(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PatisserieTypeBistroTableSet:
		ptsrBuildBistroTableSet(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PatisserieTypeCakePedestal:
		ptsrBuildCakePedestal(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PatisserieTypeBreadRack:
		ptsrBuildBreadRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PatisserieTypeParisianPatisserie:
		ptsrBuildParisianPatisserie(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := ptsrSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type ptsrSlot struct {
		name         string
		builder      *ptsrMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []ptsrSlot{
		{
			name:      "boiserie_wood",
			builder:   &bs.boiserie,
			color:     math3d.Vec4{X: pal.boiserieRGB[0], Y: pal.boiserieRGB[1], Z: pal.boiserieRGB[2], W: 1.0},
			roughness: pal.boiserieRough,
			metallic:  0.02,
		},
		{
			name:      "carrara_marble",
			builder:   &bs.marble,
			color:     math3d.Vec4{X: pal.marbleRGB[0], Y: pal.marbleRGB[1], Z: pal.marbleRGB[2], W: 1.0},
			roughness: pal.marbleRough,
			metallic:  0.03,
		},
		{
			name:      "polished_brass",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: pal.brassRough,
			metallic:  0.94,
		},
		{
			name:         "vitrine_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.30},
			roughness:    0.05,
			metallic:     0.04,
			transmission: 0.86,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "dark_chocolate",
			builder:   &bs.chocolate,
			color:     math3d.Vec4{X: pal.chocolateRGB[0], Y: pal.chocolateRGB[1], Z: pal.chocolateRGB[2], W: 1.0},
			roughness: pal.chocRough,
			metallic:  0.02,
		},
		{
			name:      "macaron_rose",
			builder:   &bs.rose,
			color:     math3d.Vec4{X: pal.roseRGB[0], Y: pal.roseRGB[1], Z: pal.roseRGB[2], W: 1.0},
			roughness: 0.34,
			metallic:  0.01,
		},
		{
			name:      "macaron_mint",
			builder:   &bs.mint,
			color:     math3d.Vec4{X: pal.mintRGB[0], Y: pal.mintRGB[1], Z: pal.mintRGB[2], W: 1.0},
			roughness: 0.34,
			metallic:  0.01,
		},
		{
			name:      "macaron_lemon",
			builder:   &bs.lemon,
			color:     math3d.Vec4{X: pal.lemonRGB[0], Y: pal.lemonRGB[1], Z: pal.lemonRGB[2], W: 1.0},
			roughness: 0.34,
			metallic:  0.01,
		},
		{
			name:      "golden_pastry",
			builder:   &bs.pastry,
			color:     math3d.Vec4{X: pal.pastryRGB[0], Y: pal.pastryRGB[1], Z: pal.pastryRGB[2], W: 1.0},
			roughness: 0.56,
			metallic:  0.01,
		},
		{
			name:      "porcelain_cream",
			builder:   &bs.porcelain,
			color:     math3d.Vec4{X: pal.porcelainRGB[0], Y: pal.porcelainRGB[1], Z: pal.porcelainRGB[2], W: 1.0},
			roughness: 0.18,
			metallic:  0.02,
		},
		{
			name:      "floor_tile",
			builder:   &bs.tile,
			color:     math3d.Vec4{X: pal.tileRGB[0], Y: pal.tileRGB[1], Z: pal.tileRGB[2], W: 1.0},
			roughness: 0.46,
			metallic:  0.04,
		},
		{
			name:      "warm_globe_led",
			builder:   &bs.led,
			color:     math3d.Vec4{X: pal.ledRGB[0], Y: pal.ledRGB[1], Z: pal.ledRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.02,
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
			Indices:   authorwinding.FaceOutward(sl.builder.Pos, sl.builder.Nrm, sl.builder.Idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, PatisserieReport{}, fmt.Errorf("scene: patisserie %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, PatisserieReport{}, fmt.Errorf("scene: patisserie %q produced no geometry", norm.preset)
	}

	nodeName := "patisserie_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, PatisserieReport{}, err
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

	report := PatisserieReport{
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
// Preset 1: pastry-vitrine (Curved Glass Parisian Pastry Display Case)
// -----------------------------------------------------------------------------

func ptsrBuildPastryVitrine(bs *ptsrBuilderSet, w, d, h float64, rng *ptsrRNG) {
	hw := w * 0.5
	hd := d * 0.5
	baseH := h * 0.52

	// Brass toe-kick plinth and boiserie cabinet base.
	bs.brass.AddBox(-hw+0.03, 0, -hd+0.03, hw-0.03, 0.08, hd-0.03)
	bs.boiserie.AddBox(-hw, 0.08, -hd, hw, baseH-0.04, hd)

	// Molded front boiserie panels with brass inlay bead frames.
	panelCount := 3
	pw := (w - 0.16) / float64(panelCount)
	for i := range panelCount {
		px0 := -hw + 0.08 + float64(i)*pw + 0.03
		px1 := px0 + pw - 0.06
		bs.brass.AddBox(px0, 0.14, hd, px1, baseH-0.11, hd+0.014)
		bs.boiserie.AddBox(px0+0.025, 0.165, hd+0.008, px1-0.025, baseH-0.135, hd+0.022)
	}
	// Side recessed panels.
	for _, sx := range []float64{-1, 1} {
		x0, x1 := sx*hw, sx*(hw+0.014)
		bs.brass.AddBox(x0, 0.14, -hd+0.08, x1, baseH-0.11, hd-0.08)
	}

	// White Carrara marble display deck + bullnose overhang.
	bs.marble.AddBox(-hw-0.02, baseH-0.04, -hd-0.02, hw+0.02, baseH, hd+0.02)

	// Rear brass service posts and top brass rail.
	topH := h - 0.03
	for _, sx := range []float64{-1, 1} {
		px := sx * (hw - 0.025)
		bs.brass.AddBox(px-0.018, baseH, -hd+0.015, px+0.018, topH, -hd+0.055)
	}
	// Top flat glass crown & brass header frame.
	topFrontZ := hd - 0.34
	bs.brass.AddBox(-hw, topH-0.028, -hd+0.01, hw, topH, topFrontZ+0.02)
	bs.glass.AddBox(-hw+0.02, topH-0.018, -hd+0.03, hw-0.02, topH-0.004, topFrontZ)
	// Warm LED light strip integrated into top canopy.
	bs.led.AddBox(-hw+0.08, topH-0.036, -hd+0.12, hw-0.08, topH-0.024, -hd+0.16)

	// Curved front glass canopy constructed from faceted arc segments with brass side ribs.
	const arcSegs = 8
	arcY0 := baseH
	arcY1 := topH - 0.014
	arcZ0 := hd - 0.02
	arcZ1 := topFrontZ
	for i := range arcSegs {
		t0 := float64(i) / float64(arcSegs)
		t1 := float64(i+1) / float64(arcSegs)
		ang0 := t0 * math.Pi * 0.5
		ang1 := t1 * math.Pi * 0.5
		y0 := arcY0 + (arcY1-arcY0)*math.Sin(ang0)
		z0 := arcZ1 + (arcZ0-arcZ1)*math.Cos(ang0)
		y1 := arcY0 + (arcY1-arcY0)*math.Sin(ang1)
		z1 := arcZ1 + (arcZ0-arcZ1)*math.Cos(ang1)

		// Curved glass pane segment.
		bs.glass.AddQuad(
			[3]float64{-hw + 0.02, y0, z0},
			[3]float64{hw - 0.02, y0, z0},
			[3]float64{hw - 0.02, y1, z1},
			[3]float64{-hw + 0.02, y1, z1},
			1.0,
		)
		// Side glass triangle/quad fill from back post to curve.
		for _, sx := range []float64{-1, 1} {
			x := sx * (hw - 0.012)
			if sx > 0 {
				bs.glass.AddQuad(
					[3]float64{x, y0, -hd + 0.04},
					[3]float64{x, y0, z0},
					[3]float64{x, y1, z1},
					[3]float64{x, y1, -hd + 0.04},
					1.0,
				)
			} else {
				bs.glass.AddQuad(
					[3]float64{x, y0, z0},
					[3]float64{x, y0, -hd + 0.04},
					[3]float64{x, y1, -hd + 0.04},
					[3]float64{x, y1, z1},
					1.0,
				)
			}
			// Brass curved mullion rib on each side.
			bs.brass.AddCylinderBetween(
				[3]float64{sx * (hw - 0.015), y0, z0},
				[3]float64{sx * (hw - 0.015), y1, z1},
				0.012, 0.012, 6, true, true,
			)
		}
	}

	// Two stepped interior glass display shelves + brass support brackets + under-shelf LED bars.
	shelfYs := [2]float64{baseH + (topH-baseH)*0.34, baseH + (topH-baseH)*0.67}
	shelfFrontZs := [2]float64{hd - 0.16, hd - 0.28}
	for sIdx := range 2 {
		sy := shelfYs[sIdx]
		fz := shelfFrontZs[sIdx]
		bs.glass.AddBox(-hw+0.05, sy-0.008, -hd+0.06, hw-0.05, sy, fz)
		bs.brass.AddBox(-hw+0.05, sy-0.014, fz-0.018, hw-0.05, sy-0.006, fz)
		bs.led.AddBox(-hw+0.10, sy-0.020, fz-0.042, hw-0.10, sy-0.012, fz-0.026)
		for _, bx := range []float64{-hw + 0.08, 0, hw - 0.08} {
			bs.brass.AddBox(bx-0.012, sy-0.036, -hd+0.05, bx+0.012, sy-0.008, fz-0.04)
		}
	}

	// Bottom marble deck pastries: porcelain trays with croissants, fruit tarts, and chocolate eclairs.
	trayCount := 3
	tw := (w - 0.24) / float64(trayCount)
	for t := range trayCount {
		tx := -hw + 0.12 + (float64(t)+0.5)*tw
		bs.porcelain.AddBox(tx-tw*0.44, baseH, -hd+0.14, tx+tw*0.44, baseH+0.014, hd-0.14)
		bs.brass.AddBox(tx-tw*0.45, baseH, hd-0.15, tx+tw*0.45, baseH+0.018, hd-0.13)
		ptsrAddPricePlaque(bs, tx, baseH+0.014, hd-0.17, 0.85)
		for row := range 2 {
			rz := -hd + 0.28 + float64(row)*0.22
			for col := range 3 {
				rx := tx + (float64(col)-1.0)*(tw*0.26)
				switch t {
				case 0:
					ptsrAddCroissant(bs, rx, baseH+0.014, rz, 0.92, rng.RangeF(-0.35, 0.35))
				case 1:
					ptsrAddFruitTart(bs, rx, baseH+0.014, rz, 0.046, col+row+rng.IntN(3))
				default:
					ptsrAddChocolateEclair(bs, rx, baseH+0.014, rz, 0.95, rng.RangeF(-0.18, 0.18))
				}
			}
		}
	}

	// Middle shelf: rows of pastel macarons and miniature berry tarts.
	midY := shelfYs[0]
	for i := range 9 {
		mx := -hw + 0.20 + float64(i)*((w-0.40)/8.0)
		ptsrAddMacaron(bs, [3]float64{mx, midY + 0.020, 0.02 + rng.RangeF(-0.02, 0.02)}, 0.028, i+rng.IntN(3), 0, 0, 0)
		ptsrAddMacaron(bs, [3]float64{mx, midY + 0.020, -0.14 + rng.RangeF(-0.02, 0.02)}, 0.028, i+1, 0, 0, 0)
	}

	// Top shelf: mini entremets glazed in dark chocolate and pastel cream.
	topShelfY := shelfYs[1]
	for i := range 6 {
		cx := -hw + 0.26 + float64(i)*((w-0.52)/5.0)
		cz := -0.14 + rng.RangeF(-0.02, 0.02)
		bs.porcelain.AddCylinder(cx, topShelfY, cz, 0.062, 0.064, 0.008, 12, true, true)
		if i%2 == 0 {
			bs.chocolate.AddCylinder(cx, topShelfY+0.008, cz, 0.046, 0.044, 0.052, 12, true, true)
			bs.brass.AddSphere([3]float64{cx, topShelfY + 0.066, cz}, 0.010, 0.010, 0.010, 4, 6)
		} else {
			bs.rose.AddCylinder(cx, topShelfY+0.008, cz, 0.046, 0.044, 0.050, 12, true, true)
			bs.porcelain.AddSphere([3]float64{cx, topShelfY + 0.064, cz}, 0.016, 0.012, 0.016, 4, 7)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 2: macaron-tower (Tiered Parisian Macaron Pyramid on Brass Pedestal)
// -----------------------------------------------------------------------------

func ptsrBuildMacaronTower(bs *ptsrBuilderSet, w, d, h float64, rng *ptsrRNG) {
	baseR := min(w, d) * 0.44
	pedestalH := h * 0.24

	// Weighted Carrara marble foot with stepped brass collar.
	bs.marble.AddLathe(0, 0, 0, [][2]float64{
		{baseR * 0.72, 0},
		{baseR * 0.70, 0.025},
		{baseR * 0.52, 0.045},
		{baseR * 0.26, 0.070},
		{baseR * 0.22, pedestalH * 0.65},
		{baseR * 0.40, pedestalH * 0.88},
		{baseR * 0.96, pedestalH * 0.94},
		{baseR * 1.00, pedestalH},
	}, 20, true, true)

	// Ornate brass platter rim & base accent ring.
	bs.brass.AddTorus([3]float64{0, pedestalH, 0}, baseR*0.99, 0.010, 24, 6, 0, 0, 0)
	bs.brass.AddTorus([3]float64{0, 0.045, 0}, baseR*0.53, 0.008, 20, 6, 0, 0, 0)
	// Subtle warm under-platter LED halo ring.
	bs.led.AddTorus([3]float64{0, pedestalH - 0.018, 0}, baseR*0.48, 0.008, 20, 6, 0, 0, 0)

	// Conical porcelain/ivory pyramid core.
	coneH := h - pedestalH - 0.07
	coneBotR := baseR * 0.80
	coneTopR := baseR * 0.11
	bs.porcelain.AddCylinder(0, pedestalH, 0, coneBotR, coneTopR, coneH, 18, true, true)

	// 7 concentric rings of pastel rose, mint, and lemon macarons wrapping the cone.
	const tiers = 7
	flavorOffset := rng.IntN(3)
	for tier := range tiers {
		frac := (float64(tier) + 0.45) / float64(tiers)
		ty := pedestalH + frac*coneH
		ringR := coneBotR*(1.0-frac) + coneTopR*frac + 0.018
		macR := 0.030 - frac*0.005
		count := max(6, int(math.Round(2.0*math.Pi*ringR/(macR*2.12))))
		phase := float64(tier)*0.31 + rng.RangeF(-0.08, 0.08)
		for k := range count {
			ang := phase + 2.0*math.Pi*float64(k)/float64(count)
			mx := ringR * math.Cos(ang)
			mz := ringR * math.Sin(ang)
			// Tilt each macaron slightly outward along the pyramid slope.
			flavor := (tier + flavorOffset) % 3
			if k%4 == 0 {
				flavor = (tier + k + flavorOffset) % 3
			}
			ptsrAddMacaron(bs, [3]float64{mx, ty, mz}, macR, flavor, 0.22, -ang, 0)
		}
	}

	// Crown topper: glossy dark chocolate medallion + brass finial spire + top macaron.
	crownY := pedestalH + coneH
	bs.brass.AddCylinder(0, crownY, 0, coneTopR*1.15, coneTopR*0.85, 0.018, 14, true, true)
	bs.chocolate.AddSphere([3]float64{0, crownY + 0.032, 0}, 0.032, 0.022, 0.032, 6, 12)
	ptsrAddMacaron(bs, [3]float64{0, crownY + 0.056, 0}, 0.024, flavorOffset, 0, 0, 0)

	// Small brass boutique placard resting beside the pedestal.
	ptsrAddPricePlaque(bs, baseR*0.76, 0, baseR*0.58, 0.95)
}

// -----------------------------------------------------------------------------
// Preset 3: chocolate-fountain (Belgian Chocolatier Tiered Chocolate Fountain)
// -----------------------------------------------------------------------------

func ptsrBuildChocolateFountain(bs *ptsrBuilderSet, w, d, h float64, rng *ptsrRNG) {
	baseR := min(w, d) * 0.46
	plinthH := h * 0.16

	// Square Carrara marble serving plinth with boiserie trim and brass corner feet.
	bs.boiserie.AddBox(-baseR*0.95, 0.02, -baseR*0.95, baseR*0.95, plinthH-0.025, baseR*0.95)
	bs.marble.AddBox(-baseR, plinthH-0.025, -baseR, baseR, plinthH, baseR)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.brass.AddCylinder(sx*baseR*0.86, 0, sz*baseR*0.86, 0.024, 0.020, 0.024, 10, true, true)
		}
	}

	// Heated polished brass fountain base & wide catching basin.
	basinBot := plinthH
	basinH := h * 0.24
	basinR := baseR * 0.64
	bs.brass.AddLathe(0, basinBot, 0, [][2]float64{
		{basinR * 0.72, 0},
		{basinR * 0.78, basinH * 0.25},
		{basinR * 0.66, basinH * 0.58},
		{basinR * 0.96, basinH * 0.85},
		{basinR * 1.00, basinH},
		{basinR * 0.92, basinH},
		{basinR * 0.86, basinH * 0.74},
	}, 22, true, false)

	// Warm under-basin LED accent ring & front brass temperature dial.
	bs.led.AddTorus([3]float64{0, basinBot + basinH*0.55, 0}, basinR*0.67, 0.009, 20, 6, 0, 0, 0)
	bs.brass.AddCylinderBetween(
		[3]float64{0, basinBot + basinH*0.30, basinR * 0.74},
		[3]float64{0, basinBot + basinH*0.30, basinR * 0.84},
		0.020, 0.018, 10, true, true,
	)

	// Glossy dark chocolate pool filling the basin.
	poolY := basinBot + basinH*0.84
	bs.chocolate.AddCylinder(0, poolY, 0, basinR*0.90, basinR*0.90, 0.018, 22, true, true)
	bs.chocolate.AddTorus([3]float64{0, poolY + 0.016, 0}, basinR*0.56, 0.010, 20, 6, 0, 0, 0)

	// Central auger column + 4 cascading chocolate umbrella tiers.
	colTop := h - 0.04
	bs.brass.AddCylinder(0, poolY, 0, 0.036, 0.028, colTop-poolY, 14, true, true)

	tierFracs := [4]float64{0.22, 0.45, 0.68, 0.89}
	tierRadii := [4]float64{basinR * 0.68, basinR * 0.54, basinR * 0.40, basinR * 0.25}
	for i := range 4 {
		ty := poolY + (colTop-poolY)*tierFracs[i]
		tr := tierRadii[i]
		// Brass umbrella lip underneath.
		bs.brass.AddCylinder(0, ty-0.016, 0, tr*0.92, tr*0.96, 0.012, 18, true, true)
		// Flowing glossy dark chocolate dome & curtain sheet.
		curtainH := 0.095
		if i == 0 {
			curtainH = ty - poolY
		}
		bs.chocolate.AddLathe(0, ty-curtainH, 0, [][2]float64{
			{tr * 0.86, 0},
			{tr * 0.94, curtainH * 0.52},
			{tr * 1.00, curtainH * 0.92},
			{tr * 0.82, curtainH + 0.022},
			{0.034, curtainH + 0.048},
		}, 20, false, false)
	}
	// Top chocolate crown fountain cap.
	bs.chocolate.AddSphere([3]float64{0, colTop, 0}, 0.046, 0.034, 0.046, 6, 12)

	// Flanking dipping bowls (porcelain) filled with pastel macarons & berry bites + brass skewer cup.
	bowlAngles := [3]float64{0.58 + rng.RangeF(-0.1, 0.1), 2.52 + rng.RangeF(-0.1, 0.1), -1.05 + rng.RangeF(-0.1, 0.1)}
	for i, ang := range bowlAngles {
		bx := baseR * 0.72 * math.Cos(ang)
		bz := baseR * 0.72 * math.Sin(ang)
		bs.porcelain.AddLathe(bx, plinthH, bz, [][2]float64{
			{0.044, 0},
			{0.068, 0.042},
			{0.064, 0.044},
			{0.040, 0.008},
		}, 14, true, false)
		for k := range 4 {
			ka := float64(k) * math.Pi * 0.5
			px := bx + 0.022*math.Cos(ka)
			pz := bz + 0.022*math.Sin(ka)
			if i == 0 {
				bs.rose.AddSphere([3]float64{px, plinthH + 0.034, pz}, 0.017, 0.020, 0.017, 4, 7)
			} else if i == 1 {
				ptsrAddMacaron(bs, [3]float64{px, plinthH + 0.034, pz}, 0.018, k+i, 0.25, ka, 0)
			} else {
				bs.pastry.AddOrientedBox([3]float64{px, plinthH + 0.048, pz}, [3]float64{0.012, 0.072, 0.012}, 0.22, ka, 0)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 4: marble-cafe-counter (Parisian Marble Boutique Counter & Espresso Urn)
// -----------------------------------------------------------------------------

func ptsrBuildMarbleCafeCounter(bs *ptsrBuilderSet, w, d, h float64, rng *ptsrRNG) {
	hw := w * 0.5
	hd := d * 0.5
	counterH := h * 0.80

	// Brass toe-kick & customer brass footrail.
	bs.brass.AddBox(-hw+0.03, 0, -hd+0.04, hw-0.03, 0.09, hd-0.06)
	railZ := hd + 0.05
	bs.brass.AddCylinderBetween([3]float64{-hw + 0.14, 0.16, railZ}, [3]float64{hw - 0.14, 0.16, railZ}, 0.016, 0.016, 10, true, true)
	for _, bx := range []float64{-hw + 0.18, 0, hw - 0.18} {
		bs.brass.AddCylinderBetween([3]float64{bx, 0.16, hd - 0.04}, [3]float64{bx, 0.16, railZ}, 0.012, 0.012, 8, true, true)
		bs.brass.AddCylinder(bx, 0, railZ, 0.022, 0.014, 0.16, 8, true, true)
	}

	// Main painted boiserie counter body with 4 recessed architectural panels & fluted pilasters.
	bs.boiserie.AddBox(-hw, 0.09, -hd+0.02, hw, counterH-0.05, hd-0.04)
	const panels = 4
	pw := (w - 0.22) / float64(panels)
	for i := range panels {
		px0 := -hw + 0.11 + float64(i)*pw + 0.03
		px1 := px0 + pw - 0.06
		bs.brass.AddBox(px0, 0.17, hd-0.04, px1, counterH-0.13, hd-0.024)
		bs.boiserie.AddBox(px0+0.026, 0.195, hd-0.030, px1-0.026, counterH-0.155, hd-0.016)
	}
	for i := 0; i <= panels; i++ {
		px := -hw + 0.11 + float64(i)*pw
		bs.boiserie.AddBox(px-0.028, 0.09, hd-0.045, px+0.028, counterH-0.05, hd-0.010)
		bs.brass.AddBox(px-0.032, counterH-0.09, hd-0.05, px+0.032, counterH-0.055, hd-0.004)
	}

	// Cantilevered white Carrara marble slab countertop with warm under-lip LED strip.
	bs.marble.AddBox(-hw-0.03, counterH-0.05, -hd, hw+0.03, counterH, hd+0.04)
	bs.led.AddBox(-hw+0.08, counterH-0.062, hd-0.01, hw-0.08, counterH-0.050, hd+0.01)

	// Left counter prop: polished brass espresso / hot-chocolate urn with dome lid & cups.
	urnX := -hw + 0.42
	urnZ := -0.06
	bs.brass.AddBox(urnX-0.22, counterH, urnZ-0.18, urnX+0.22, counterH+0.035, urnZ+0.20)
	bs.brass.AddCylinder(urnX, counterH+0.035, urnZ-0.02, 0.14, 0.135, 0.24, 18, true, true)
	bs.brass.AddSphere([3]float64{urnX, counterH + 0.275, urnZ - 0.02}, 0.135, 0.085, 0.135, 7, 16)
	bs.brass.AddCylinder(urnX, counterH+0.355, urnZ-0.02, 0.014, 0.022, 0.042, 10, true, true)
	// Steam wand & group spout.
	bs.brass.AddCylinderBetween(
		[3]float64{urnX + 0.09, counterH + 0.20, urnZ + 0.09},
		[3]float64{urnX + 0.13, counterH + 0.09, urnZ + 0.16},
		0.008, 0.006, 8, true, true,
	)
	ptsrAddEspressoCup(bs, urnX-0.06, counterH+0.035, urnZ+0.11, 0.92)
	ptsrAddEspressoCup(bs, urnX+0.07, counterH+0.035, urnZ+0.11, 0.92)

	// Center counter prop: glass cake cloche with chocolate tart on marble riser.
	clocheX := rng.RangeF(-0.08, 0.08)
	clocheZ := 0.02
	bs.marble.AddCylinder(clocheX, counterH, clocheZ, 0.18, 0.18, 0.026, 18, true, true)
	ptsrAddFruitTart(bs, clocheX, counterH+0.026, clocheZ, 0.125, 1)
	bs.glass.AddLathe(clocheX, counterH+0.026, clocheZ, [][2]float64{
		{0.168, 0},
		{0.168, 0.14},
		{0.145, 0.19},
		{0.082, 0.22},
		{0.016, 0.232},
	}, 18, false, true)
	bs.brass.AddSphere([3]float64{clocheX, counterH + 0.268, clocheZ}, 0.020, 0.020, 0.020, 5, 10)

	// Right-center: pastel gift pastry boxes stacked with brass ribbon bows.
	boxX := hw - 0.86
	boxZ := 0.04
	bs.rose.AddBox(boxX-0.14, counterH, boxZ-0.14, boxX+0.14, counterH+0.09, boxZ+0.14)
	bs.brass.AddBox(boxX-0.145, counterH, boxZ-0.012, boxX+0.145, counterH+0.095, boxZ+0.012)
	bs.mint.AddOrientedBox([3]float64{boxX, counterH + 0.128, boxZ}, [3]float64{0.22, 0.076, 0.22}, 0, rng.RangeF(0.18, 0.42), 0)

	// Far right: brass counter globe lamp (warm emissive) & vintage menu easel.
	lampX := hw - 0.30
	lampZ := -0.06
	bs.brass.AddLathe(lampX, counterH, lampZ, [][2]float64{
		{0.085, 0},
		{0.072, 0.022},
		{0.018, 0.045},
		{0.014, 0.20},
		{0.048, 0.225},
	}, 14, true, true)
	bs.led.AddSphere([3]float64{lampX, counterH + 0.295, lampZ}, 0.086, 0.086, 0.086, 8, 14)
	ptsrAddPricePlaque(bs, lampX-0.22, counterH, 0.16, 1.35)
}

// -----------------------------------------------------------------------------
// Preset 5: bistro-table-set (Parisian Marble Bistro Table & Two Bentwood Chairs)
// -----------------------------------------------------------------------------

func ptsrBuildBistroTableSet(bs *ptsrBuilderSet, w, d, h float64, rng *ptsrRNG) {
	tableH := h * 0.74
	topR := min(w, d) * 0.26

	// Cast brass Parisian bistro tripod pedestal base & fluted column.
	for i := range 3 {
		ang := 2.0*math.Pi*float64(i)/3.0 + math.Pi/6.0
		foot := [3]float64{topR * 0.68 * math.Cos(ang), 0.022, topR * 0.68 * math.Sin(ang)}
		hub := [3]float64{0, 0.14, 0}
		bs.brass.AddCylinderBetween(foot, hub, 0.022, 0.032, 8, true, true)
		bs.brass.AddCylinder(foot[0], 0, foot[2], 0.032, 0.024, 0.026, 10, true, true)
	}
	bs.brass.AddLathe(0, 0.09, 0, [][2]float64{
		{0.062, 0},
		{0.048, 0.08},
		{0.034, 0.14},
		{0.028, tableH - 0.18},
		{0.056, tableH - 0.12},
		{0.14, tableH - 0.04},
	}, 16, true, true)

	// Round white Carrara marble tabletop wrapped in a polished brass edge band.
	bs.marble.AddCylinder(0, tableH-0.032, 0, topR, topR, 0.032, 24, true, true)
	bs.brass.AddTorus([3]float64{0, tableH - 0.016, 0}, topR+0.004, 0.016, 24, 8, 0, 0, 0)

	// Tabletop props: two porcelain espresso cups, brass 2-tier pastry stand, and warm mini globe lamp.
	ptsrAddEspressoCup(bs, -topR*0.46, tableH, 0.06, 0.96)
	ptsrAddEspressoCup(bs, topR*0.46, tableH, -0.05, 0.96)

	// Center 2-tier brass pastry stand with croissants and macarons.
	bs.brass.AddCylinder(0, tableH, 0, 0.042, 0.014, 0.022, 12, true, true)
	bs.brass.AddCylinder(0, tableH+0.022, 0, 0.008, 0.008, 0.24, 8, true, true)
	bs.brass.AddTorus([3]float64{0, tableH + 0.275, 0}, 0.020, 0.0045, 12, 5, math.Pi*0.5, 0, 0)
	bs.porcelain.AddCylinder(0, tableH+0.09, 0, 0.125, 0.130, 0.010, 16, true, true)
	bs.porcelain.AddCylinder(0, tableH+0.20, 0, 0.088, 0.092, 0.010, 16, true, true)
	ptsrAddCroissant(bs, -0.05, tableH+0.10, 0.03, 0.72, 0.4)
	ptsrAddCroissant(bs, 0.05, tableH+0.10, -0.03, 0.72, -2.5)
	for k := range 4 {
		a := float64(k)*math.Pi*0.5 + 0.3
		ptsrAddMacaron(bs, [3]float64{0.044 * math.Cos(a), tableH + 0.222, 0.044 * math.Sin(a)}, 0.020, k+rng.IntN(3), 0, 0, 0)
	}

	// Mini glowing brass table globe lamp.
	lampX, lampZ := -0.04, -topR*0.52
	bs.brass.AddCylinder(lampX, tableH, lampZ, 0.036, 0.026, 0.018, 12, true, true)
	bs.brass.AddCylinder(lampX, tableH+0.018, lampZ, 0.008, 0.008, 0.082, 8, true, true)
	bs.led.AddSphere([3]float64{lampX, tableH + 0.145, lampZ}, 0.048, 0.048, 0.048, 6, 12)

	// Two Parisian bentwood bistro chairs facing the table.
	chairDist := topR + 0.28
	for idx, side := range []float64{-1, 1} {
		yaw := math.Pi * 0.5
		if side > 0 {
			yaw = -math.Pi * 0.5
		}
		yaw += rng.RangeF(-0.18, 0.18)
		var ch ptsrBuilderSet
		ptsrBuildBistroChair(&ch, 0.44, 0.44, h*0.86, idx)
		ptsrAppendSet(bs, &ch, [3]float64{side * chairDist, 0, rng.RangeF(-0.06, 0.06)}, 0, yaw, 0, 1.0)
	}
}

func ptsrBuildBistroChair(bs *ptsrBuilderSet, w, d, h float64, cushionTint int) {
	seatY := h * 0.52
	seatR := min(w, d) * 0.47
	// Four gently splayed bentwood legs + circular stretcher ring.
	for i := range 4 {
		a := math.Pi*0.25 + float64(i)*math.Pi*0.5
		top := [3]float64{seatR * 0.78 * math.Cos(a), seatY - 0.02, seatR * 0.78 * math.Sin(a)}
		bot := [3]float64{seatR * 0.96 * math.Cos(a), 0, seatR * 0.96 * math.Sin(a)}
		bs.boiserie.AddCylinderBetween(bot, top, 0.014, 0.016, 8, true, true)
		bs.brass.AddCylinder(bot[0], 0, bot[2], 0.016, 0.015, 0.032, 8, true, true)
	}
	bs.boiserie.AddTorus([3]float64{0, seatY * 0.38, 0}, seatR*0.86, 0.011, 18, 6, 0, 0, 0)
	// Circular bentwood seat frame & pastel upholstered cushion.
	bs.boiserie.AddTorus([3]float64{0, seatY - 0.012, 0}, seatR*0.95, 0.016, 20, 6, 0, 0, 0)
	cushion := bs.macaronSlot(cushionTint)
	cushion.AddCylinder(0, seatY-0.012, 0, seatR*0.90, seatR*0.88, 0.036, 18, true, true)

	// Arched Parisian bentwood backrest hoop (at -Z local).
	const hoopSegs = 12
	backW := seatR * 0.88
	backH := h - seatY
	for i := range hoopSegs {
		t0 := float64(i) / float64(hoopSegs)
		t1 := float64(i+1) / float64(hoopSegs)
		a0 := math.Pi * t0
		a1 := math.Pi * t1
		p0 := [3]float64{-backW * math.Cos(a0), seatY + backH*math.Sin(a0), -seatR * 0.84}
		p1 := [3]float64{-backW * math.Cos(a1), seatY + backH*math.Sin(a1), -seatR * 0.84}
		bs.boiserie.AddCylinderBetween(p0, p1, 0.015, 0.015, 7, true, true)
	}
	// Inner brass/bentwood backrest medallion arch.
	for i := range 8 {
		t0 := float64(i) / 8.0
		t1 := float64(i+1) / 8.0
		a0 := math.Pi * t0
		a1 := math.Pi * t1
		p0 := [3]float64{-backW * 0.56 * math.Cos(a0), seatY + 0.05 + backH*0.66*math.Sin(a0), -seatR * 0.84}
		p1 := [3]float64{-backW * 0.56 * math.Cos(a1), seatY + 0.05 + backH*0.66*math.Sin(a1), -seatR * 0.84}
		bs.brass.AddCylinderBetween(p0, p1, 0.008, 0.008, 6, true, true)
	}
}

// -----------------------------------------------------------------------------
// Preset 6: cake-pedestal (Sculpted Marble Cake Stand, Chocolate Entremet & Cloche)
// -----------------------------------------------------------------------------

func ptsrBuildCakePedestal(bs *ptsrBuilderSet, w, d, h float64, rng *ptsrRNG) {
	plateR := min(w, d) * 0.44
	standH := h * 0.34

	// Turned marble & brass footed cake pedestal.
	bs.marble.AddLathe(0, 0, 0, [][2]float64{
		{plateR * 0.62, 0},
		{plateR * 0.58, 0.022},
		{plateR * 0.36, 0.044},
		{plateR * 0.18, 0.082},
		{plateR * 0.24, standH * 0.54},
		{plateR * 0.16, standH * 0.78},
		{plateR * 0.34, standH * 0.90},
		{plateR * 1.00, standH * 0.94},
		{plateR * 1.00, standH},
	}, 22, true, true)
	bs.brass.AddTorus([3]float64{0, standH, 0}, plateR*0.99, 0.009, 24, 6, 0, 0, 0)
	bs.brass.AddTorus([3]float64{0, standH * 0.54, 0}, plateR*0.245, 0.008, 16, 6, 0, 0, 0)

	// Layered Parisian opera / chocolate mirror-glaze entremet cake.
	cakeR := plateR * 0.74
	cakeH := h * 0.26
	// Porcelain lace doily disk.
	bs.porcelain.AddCylinder(0, standH, 0, cakeR*1.08, cakeR*1.08, 0.005, 20, true, true)
	// Sponge & ganache body.
	bs.chocolate.AddCylinder(0, standH+0.005, 0, cakeR, cakeR*0.99, cakeH, 22, true, true)
	// Decorative cream stripe band around mid-cake.
	bs.porcelain.AddCylinder(0, standH+0.005+cakeH*0.42, 0, cakeR*1.012, cakeR*1.012, cakeH*0.14, 22, false, false)

	// Piped cream rosettes & pastel macarons crowning the top edge.
	cakeTop := standH + 0.005 + cakeH
	const rosettes = 8
	for i := range rosettes {
		a := 2.0*math.Pi*float64(i)/float64(rosettes) + rng.RangeF(-0.04, 0.04)
		rx := cakeR * 0.74 * math.Cos(a)
		rz := cakeR * 0.74 * math.Sin(a)
		bs.porcelain.AddSphere([3]float64{rx, cakeTop + 0.016, rz}, 0.022, 0.018, 0.022, 5, 8)
		if i%2 == 0 {
			ptsrAddMacaron(bs, [3]float64{rx * 0.92, cakeTop + 0.036, rz * 0.92}, 0.020, i/2+rng.IntN(3), 0.35, -a, 0)
		} else {
			bs.rose.AddSphere([3]float64{rx, cakeTop + 0.034, rz}, 0.013, 0.015, 0.013, 4, 7)
		}
	}
	// Center brass gold-leaf garnish curl.
	bs.brass.AddTorus([3]float64{0, cakeTop + 0.026, 0}, 0.032, 0.005, 14, 5, 0.55, 0.4, 0)

	// Curved translucent glass cloche dome with brass knob finial.
	domeH := h - standH - 0.05
	bs.glass.AddLathe(0, standH+0.004, 0, [][2]float64{
		{plateR * 0.92, 0},
		{plateR * 0.92, domeH * 0.58},
		{plateR * 0.82, domeH * 0.78},
		{plateR * 0.54, domeH * 0.93},
		{plateR * 0.14, domeH},
	}, 22, false, true)
	bs.brass.AddCylinder(0, standH+domeH, 0, 0.012, 0.018, 0.020, 10, true, true)
	bs.brass.AddSphere([3]float64{0, standH + domeH + 0.034, 0}, 0.022, 0.022, 0.022, 5, 10)

	// Warm brass display spotlight / votive accent beside pedestal base.
	spotX, spotZ := plateR*0.84, plateR*0.58
	bs.brass.AddCylinder(spotX, 0, spotZ, 0.036, 0.032, 0.016, 12, true, true)
	bs.led.AddCylinder(spotX, 0.016, spotZ, 0.026, 0.024, 0.044, 12, false, true)
}

// -----------------------------------------------------------------------------
// Preset 7: bread-rack (Parisian Boulangerie-Patisserie Wrought-Brass Bread Rack)
// -----------------------------------------------------------------------------

func ptsrBuildBreadRack(bs *ptsrBuilderSet, w, d, h float64, rng *ptsrRNG) {
	hw := w * 0.5
	hd := d * 0.5

	// Lower painted boiserie baguette bin & plinth.
	binH := 0.48
	bs.brass.AddBox(-hw+0.02, 0, -hd+0.02, hw-0.02, 0.06, hd-0.02)
	bs.boiserie.AddBox(-hw, 0.06, -hd, hw, binH, hd)
	bs.marble.AddBox(-hw-0.015, binH, -hd-0.015, hw+0.015, binH+0.032, hd+0.015)

	// Tall painted boiserie back panel with brass side uprights.
	crownY := h - 0.16
	bs.boiserie.AddBox(-hw+0.02, binH+0.03, -hd, hw-0.02, crownY, -hd+0.05)
	for _, sx := range []float64{-1, 1} {
		px := sx * (hw - 0.025)
		bs.brass.AddCylinder(px, 0, -hd+0.04, 0.020, 0.020, crownY, 10, true, true)
		bs.brass.AddCylinder(px, 0, hd-0.04, 0.020, 0.020, crownY, 10, true, true)
		// Side brass lattice crossbars.
		for _, y := range []float64{0.84, 1.24, 1.64} {
			bs.brass.AddCylinderBetween([3]float64{px, y, -hd + 0.04}, [3]float64{px, y, hd - 0.04}, 0.010, 0.010, 6, true, true)
		}
	}

	// Crown cornice molding + illuminated warm cornice LED bar + dual brass globe sconces.
	bs.boiserie.AddBox(-hw-0.04, crownY, -hd-0.02, hw+0.04, h-0.04, hd+0.04)
	bs.brass.AddBox(-hw-0.05, h-0.04, -hd-0.03, hw+0.05, h, hd+0.05)
	bs.led.AddBox(-hw+0.12, crownY-0.024, hd-0.08, hw-0.12, crownY-0.008, hd-0.04)
	for _, sx := range []float64{-0.46, 0.46} {
		bs.brass.AddCylinderBetween([3]float64{sx * w * 0.5, crownY + 0.04, hd + 0.02}, [3]float64{sx * w * 0.5, crownY + 0.04, hd + 0.14}, 0.010, 0.010, 8, true, true)
		bs.led.AddSphere([3]float64{sx * w * 0.5, crownY + 0.04, hd + 0.19}, 0.054, 0.054, 0.054, 6, 12)
	}

	// Four tilted wooden bread shelves with brass front guard rails & baked goods.
	shelfYs := [4]float64{0.78, 1.12, 1.46, 1.78}
	for sIdx, sy := range shelfYs {
		// Slatted shelf board tilted slightly forward for display.
		bs.boiserie.AddOrientedBox([3]float64{0, sy, 0.02}, [3]float64{w - 0.10, 0.024, d - 0.12}, 0.16, 0, 0)
		// Brass front guard rail.
		bs.brass.AddCylinderBetween([3]float64{-hw + 0.04, sy + 0.02, hd - 0.04}, [3]float64{hw - 0.04, sy + 0.02, hd - 0.04}, 0.009, 0.009, 8, true, true)

		switch sIdx {
		case 0:
			// Upright golden baguettes leaning in lower-middle shelf.
			for k := range 7 {
				bx := -hw + 0.18 + float64(k)*((w-0.36)/6.0)
				tilt := rng.RangeF(-0.12, 0.12)
				p0 := [3]float64{bx, sy + 0.02, 0.06}
				p1 := [3]float64{bx + tilt*0.22, sy + 0.30, -0.10}
				bs.pastry.AddCylinderBetween(p0, p1, 0.032, 0.026, 8, true, true)
				bs.pastry.AddSphere(p1, 0.026, 0.030, 0.026, 4, 7)
			}
		case 1:
			// Round artisan country boules with dusted flour tops.
			for k := range 4 {
				bx := -hw + 0.24 + float64(k)*((w-0.48)/3.0)
				bs.pastry.AddSphere([3]float64{bx, sy + 0.075, 0.02 + rng.RangeF(-0.02, 0.02)}, 0.115, 0.078, 0.110, 6, 10)
				bs.porcelain.AddCylinder(bx, sy+0.145, 0.02, 0.055, 0.030, 0.008, 10, false, true)
			}
		case 2:
			// Row of golden croissants on porcelain liner trays.
			bs.porcelain.AddOrientedBox([3]float64{0, sy + 0.018, 0.02}, [3]float64{w - 0.20, 0.010, d - 0.20}, 0.16, 0, 0)
			for k := range 6 {
				bx := -hw + 0.20 + float64(k)*((w-0.40)/5.0)
				ptsrAddCroissant(bs, bx, sy+0.024, 0.04, 0.94, rng.RangeF(-0.30, 0.30))
			}
		default:
			// Braided brioche loaves & chocolate pain-au-chocolat.
			for k := range 5 {
				bx := -hw + 0.22 + float64(k)*((w-0.44)/4.0)
				bs.pastry.AddOrientedBox([3]float64{bx, sy + 0.052, 0.02}, [3]float64{0.16, 0.082, 0.11}, 0.16, rng.RangeF(-0.1, 0.1), 0)
				bs.chocolate.AddOrientedBox([3]float64{bx, sy + 0.094, 0.02}, [3]float64{0.12, 0.014, 0.05}, 0.16, 0, 0)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 8: parisian-patisserie (Assembled Parisian Patisserie & Chocolatier Boutique)
// -----------------------------------------------------------------------------

func ptsrBuildParisianPatisserie(bs *ptsrBuilderSet, w, d, h float64, rng *ptsrRNG) {
	hw := w * 0.5
	hd := d * 0.5
	floorH := 0.08

	// Checkered Carrara marble and dark charcoal Parisian boutique floor.
	const tilesX = 10
	const tilesZ = 8
	tw := w / float64(tilesX)
	td := d / float64(tilesZ)
	for ix := range tilesX {
		for iz := range tilesZ {
			x0 := -hw + float64(ix)*tw
			z0 := -hd + float64(iz)*td
			if (ix+iz)%2 == 0 {
				bs.marble.AddBox(x0, 0, z0, x0+tw, floorH, z0+td)
			} else {
				bs.tile.AddBox(x0, 0, z0, x0+tw, floorH, z0+td)
			}
		}
	}

	// Back Parisian boiserie wall with wainscoting, crown molding, and arched display niches.
	wallZ := -hd + 0.18
	bs.boiserie.AddBox(-hw, floorH, -hd, hw, h, wallZ)
	// Baseboard & crown molding.
	bs.marble.AddBox(-hw, floorH, wallZ, hw, floorH+0.16, wallZ+0.04)
	bs.boiserie.AddBox(-hw, h-0.22, wallZ, hw, h, wallZ+0.12)
	bs.brass.AddBox(-hw, h-0.24, wallZ+0.02, hw, h-0.21, wallZ+0.14)

	// Left side partial return wall with tall boutique mullioned window.
	bs.boiserie.AddBox(-hw, floorH, -hd, -hw+0.18, floorH+0.92, hd*0.55)
	bs.boiserie.AddBox(-hw, h-0.36, -hd, -hw+0.18, h, hd*0.55)
	bs.glass.AddBox(-hw+0.07, floorH+0.92, -hd+0.35, -hw+0.11, h-0.36, hd*0.45)
	for _, wz := range []float64{-hd + 0.35, -hd + 1.55, -hd + 2.75, hd * 0.45} {
		bs.brass.AddBox(-hw+0.04, floorH+0.92, wz-0.025, -hw+0.15, h-0.36, wz+0.025)
	}

	// Illuminated Parisian boutique fascia sign on the back wall.
	signY0 := h - 0.68
	signY1 := h - 0.34
	bs.brass.AddBox(-1.65, signY0-0.03, wallZ, 1.65, signY1+0.03, wallZ+0.08)
	bs.porcelain.AddBox(-1.60, signY0, wallZ+0.04, 1.60, signY1, wallZ+0.09)
	// Glowing warm marquee light bars framing the patisserie sign.
	bs.led.AddBox(-1.54, signY1-0.04, wallZ+0.09, 1.54, signY1-0.01, wallZ+0.115)
	bs.led.AddBox(-1.54, signY0+0.01, wallZ+0.09, 1.54, signY0+0.04, wallZ+0.115)
	// Decorative brass monogram bars spelling a stylized sign rhythm.
	for i := range 9 {
		lx := -1.28 + float64(i)*0.32
		bs.brass.AddBox(lx-0.06, signY0+0.08, wallZ+0.09, lx+0.06, signY1-0.08, wallZ+0.12)
	}

	// Ceiling beams & 3 hanging brass/milk-glass pendant globe lamps.
	for _, bx := range []float64{-2.20, 0, 2.20} {
		bs.boiserie.AddBox(bx-0.08, h-0.14, -hd, bx+0.08, h, hd*0.65)
		ptsrAddPendantGlobe(bs, bx, h-0.14, 0.15, 0.78, 0.14)
	}

	// Back-wall boulangerie bread racks flanking the center wall.
	for _, rx := range []float64{-2.55, 2.55} {
		var rack ptsrBuilderSet
		ptsrBuildBreadRack(&rack, 1.44, 0.58, 2.12, rng)
		ptsrAppendSet(bs, &rack, [3]float64{rx, floorH, wallZ + 0.34}, 0, 0, 0, 1.0)
	}

	// Center back marble service counter with macaron tower & chocolate fountain displayed on top.
	var counter ptsrBuilderSet
	ptsrBuildMarbleCafeCounter(&counter, 2.64, 0.98, 1.18, rng)
	ptsrAppendSet(bs, &counter, [3]float64{0, floorH, wallZ + 0.96}, 0, 0, 0, 1.0)

	// Center-left hero curved glass pastry vitrine.
	var vitrine ptsrBuilderSet
	ptsrBuildPastryVitrine(&vitrine, 1.86, 0.94, 1.38, rng)
	ptsrAppendSet(bs, &vitrine, [3]float64{-1.45, floorH, 0.35}, 0, 0.10, 0, 1.0)

	// Center-right display plinth holding the macaron tower, chocolate fountain, and cake pedestal.
	tableY := floorH + 0.86
	bs.boiserie.AddBox(0.75, floorH, -0.10, 2.65, tableY-0.04, 0.88)
	bs.marble.AddBox(0.70, tableY-0.04, -0.14, 2.70, tableY, 0.92)
	bs.brass.AddBox(0.72, floorH, -0.12, 2.68, floorH+0.08, 0.90)

	var tower ptsrBuilderSet
	ptsrBuildMacaronTower(&tower, 0.56, 0.56, 0.88, rng)
	ptsrAppendSet(bs, &tower, [3]float64{1.12, tableY, 0.38}, 0, 0, 0, 0.92)

	var fountain ptsrBuilderSet
	ptsrBuildChocolateFountain(&fountain, 0.72, 0.72, 1.08, rng)
	ptsrAppendSet(bs, &fountain, [3]float64{1.78, tableY, 0.34}, 0, 0, 0, 0.78)

	var cake ptsrBuilderSet
	ptsrBuildCakePedestal(&cake, 0.54, 0.54, 0.68, rng)
	ptsrAppendSet(bs, &cake, [3]float64{2.38, tableY, 0.42}, 0, 0, 0, 0.88)

	// Foreground Parisian café seating: two bistro table sets.
	for _, tx := range []float64{-1.85, 1.85} {
		var bistro ptsrBuilderSet
		ptsrBuildBistroTableSet(&bistro, 1.58, 1.58, 1.02, rng)
		ptsrAppendSet(bs, &bistro, [3]float64{tx, floorH, hd - 1.12}, 0, rng.RangeF(-0.22, 0.22), 0, 0.94)
	}
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with Parisian patisserie lighting
// -----------------------------------------------------------------------------

// BuildPatisserieSceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated patisserie prop GLB asset under style-matched Parisian boutique lighting.
func BuildPatisserieSceneDoc(glbRelPath string, report PatisserieReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(1.8, radius*2.45)

	az := 0.42
	el := 0.22
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.75, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := ptsrLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := ptsrResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = ptsrResolveStyle(DefaultPatisserieStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.05)
	fogMaxOp := float32(0.24)

	modelID := "patisserie_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    ptsrRoundF32(camX),
			Y:    ptsrRoundF32(camY),
			PosZ: ptsrRoundF32(camZ),
			RotX: ptsrRoundF32(camPitch),
			RotY: ptsrRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "patisserie_sun_key",
			Name: "Parisian Boutique Window Key Light",
			X:    ptsrRoundF32(cx - dist*0.44),
			Y:    ptsrRoundF32(cy + dist*1.10),
			PosZ: ptsrRoundF32(cz + dist*0.62),
			RotX: -0.66,
			RotY: -0.45,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "patisserie_globe_fill",
			Name: "Patisserie Warm Globe Accent Fill",
			X:    ptsrRoundF32(cx + spanX*0.62),
			Y:    ptsrRoundF32(max(1.3, spanY*0.95)),
			PosZ: ptsrRoundF32(cz + spanZ*0.50),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     ptsrRoundF32(max(10.0, radius*4.8)),
			},
		},
		{
			ID:    modelID,
			Name:  "Patisserie " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Patisserie - " + report.Type,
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

// BuildPatisserieSceneYAML builds, validates, and encodes the companion NSGo Game
// v4 `.scene.yaml` for a generated patisserie asset.
func BuildPatisserieSceneYAML(glbRelPath string, report PatisserieReport) ([]byte, error) {
	doc := BuildPatisserieSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate patisserie scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode patisserie scene: %w", err)
	}
	return raw, nil
}

func ptsrLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(ptsrClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func ptsrRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
