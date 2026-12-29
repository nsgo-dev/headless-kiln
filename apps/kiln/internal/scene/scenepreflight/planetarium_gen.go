package scenepreflight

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

// Supported procedural planetarium, space-museum, and rocket-launch prop presets for BuildPlanetarium.
const (
	PlanetariumTypeStarProjector = "star-projector"
	PlanetariumTypeDomeSeating   = "dome-seating"
	PlanetariumTypeRocketGantry  = "rocket-gantry"
	PlanetariumTypeLunarLander   = "lunar-lander"
	PlanetariumTypeSatelliteDish = "satellite-dish"
	PlanetariumTypeMissionDesk   = "mission-desk"
	PlanetariumTypePlanetMobile  = "planet-mobile"
	PlanetariumTypeSpaceExhibit  = "space-exhibit"
)

// Supported material and lighting styles for BuildPlanetarium.
const (
	PlanetariumStyleApolloRetro = "apollo-retro"
	PlanetariumStyleDeepCosmos  = "deep-cosmos"
	PlanetariumStyleModernWhite = "modern-white"
	PlanetariumStyleBrassOrrery = "brass-orrery"
)

// Defaults for procedural planetarium and space-museum asset generation.
const (
	DefaultPlanetariumType  = PlanetariumTypeStarProjector
	DefaultPlanetariumStyle = PlanetariumStyleApolloRetro
	DefaultPlanetariumSeed  = int64(1)
)

// PlanetariumTypes returns all 8 supported planetarium and space-museum presets in canonical order.
func PlanetariumTypes() []string {
	return []string{
		PlanetariumTypeStarProjector,
		PlanetariumTypeDomeSeating,
		PlanetariumTypeRocketGantry,
		PlanetariumTypeLunarLander,
		PlanetariumTypeSatelliteDish,
		PlanetariumTypeMissionDesk,
		PlanetariumTypePlanetMobile,
		PlanetariumTypeSpaceExhibit,
	}
}

// PlanetariumStyles returns all 4 supported planetarium styles in canonical order.
func PlanetariumStyles() []string {
	return []string{
		PlanetariumStyleApolloRetro,
		PlanetariumStyleDeepCosmos,
		PlanetariumStyleModernWhite,
		PlanetariumStyleBrassOrrery,
	}
}

// PlanetariumOptions configures procedural planetarium, space-museum, and rocket-launch
// prop generation. Generated assets rest flush on y = 0 with deterministic geometry,
// clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type PlanetariumOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// PlanetariumReport summarizes a generated procedural planetarium or space-museum asset.
type PlanetariumReport struct {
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

type plntDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func plntDefaultDims(preset string) (plntDefaults, bool) {
	switch preset {
	case PlanetariumTypeStarProjector:
		return plntDefaults{Width: 2.4, Depth: 2.4, Height: 3.2}, true
	case PlanetariumTypeDomeSeating:
		return plntDefaults{Width: 6.4, Depth: 3.8, Height: 1.35}, true
	case PlanetariumTypeRocketGantry:
		return plntDefaults{Width: 5.4, Depth: 5.4, Height: 16.0}, true
	case PlanetariumTypeLunarLander:
		return plntDefaults{Width: 4.6, Depth: 4.6, Height: 4.2}, true
	case PlanetariumTypeSatelliteDish:
		return plntDefaults{Width: 5.2, Depth: 5.2, Height: 7.4}, true
	case PlanetariumTypeMissionDesk:
		return plntDefaults{Width: 4.2, Depth: 2.0, Height: 1.48}, true
	case PlanetariumTypePlanetMobile:
		return plntDefaults{Width: 4.4, Depth: 4.4, Height: 4.2}, true
	case PlanetariumTypeSpaceExhibit:
		return plntDefaults{Width: 14.0, Depth: 12.0, Height: 5.2}, true
	default:
		return plntDefaults{}, false
	}
}

type plntStyleSpec struct {
	aluminumRGB   [3]float32
	aluminumRough float32
	aluminumMetal float32
	goldFoilRGB   [3]float32
	ceramicRGB    [3]float32
	graphiteRGB   [3]float32
	concreteRGB   [3]float32
	glassRGB      [3]float32
	upholsteryRGB [3]float32
	accentRGB     [3]float32
	starEmitRGB   [3]float32
	starEmitGain  float32
	crtEmitRGB    [3]float32
	crtEmitGain   float32
	sunEmitRGB    [3]float32
	sunEmitGain   float32
	statusEmitRGB [3]float32
	statusGain    float32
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

func plntResolveStyle(name string) (string, plntStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultPlanetariumStyle
	}
	switch s {
	case PlanetariumStyleApolloRetro:
		return s, plntStyleSpec{
			aluminumRGB:   [3]float32{0.76, 0.78, 0.80},
			aluminumRough: 0.28,
			aluminumMetal: 0.88,
			goldFoilRGB:   [3]float32{0.92, 0.72, 0.22},
			ceramicRGB:    [3]float32{0.90, 0.89, 0.85},
			graphiteRGB:   [3]float32{0.18, 0.20, 0.22},
			concreteRGB:   [3]float32{0.48, 0.48, 0.46},
			glassRGB:      [3]float32{0.12, 0.20, 0.24},
			upholsteryRGB: [3]float32{0.18, 0.30, 0.34},
			accentRGB:     [3]float32{0.86, 0.28, 0.12},
			starEmitRGB:   [3]float32{0.85, 0.94, 1.00},
			starEmitGain:  3.6,
			crtEmitRGB:    [3]float32{0.24, 0.96, 0.48},
			crtEmitGain:   3.2,
			sunEmitRGB:    [3]float32{1.00, 0.78, 0.26},
			sunEmitGain:   4.0,
			statusEmitRGB: [3]float32{1.00, 0.62, 0.16},
			statusGain:    3.4,
			skyZenith:     "#0a1020",
			skyHorizon:    "#223048",
			skyGround:     "#141820",
			fogColor:      "#1c2638",
			keyHex:        "#fff2dc",
			fillHex:       "#7ea4d4",
			ambientHex:    "#4a5668",
			keyIntensity:  2.2,
			fillInt:       0.85,
			ambientInt:    0.36,
			iblInt:        0.46,
			fogDensity:    0.0028,
		}, nil
	case PlanetariumStyleDeepCosmos:
		return s, plntStyleSpec{
			aluminumRGB:   [3]float32{0.46, 0.52, 0.62},
			aluminumRough: 0.26,
			aluminumMetal: 0.90,
			goldFoilRGB:   [3]float32{0.86, 0.66, 0.24},
			ceramicRGB:    [3]float32{0.68, 0.73, 0.82},
			graphiteRGB:   [3]float32{0.10, 0.12, 0.18},
			concreteRGB:   [3]float32{0.18, 0.20, 0.26},
			glassRGB:      [3]float32{0.08, 0.16, 0.32},
			upholsteryRGB: [3]float32{0.10, 0.16, 0.36},
			accentRGB:     [3]float32{0.22, 0.52, 0.88},
			starEmitRGB:   [3]float32{0.42, 0.82, 1.00},
			starEmitGain:  4.6,
			crtEmitRGB:    [3]float32{0.18, 0.86, 1.00},
			crtEmitGain:   3.8,
			sunEmitRGB:    [3]float32{1.00, 0.72, 0.30},
			sunEmitGain:   4.4,
			statusEmitRGB: [3]float32{0.34, 0.78, 1.00},
			statusGain:    4.0,
			skyZenith:     "#03050e",
			skyHorizon:    "#0c1630",
			skyGround:     "#060914",
			fogColor:      "#0a1124",
			keyHex:        "#c8dcff",
			fillHex:       "#4c74c8",
			ambientHex:    "#283658",
			keyIntensity:  1.65,
			fillInt:       0.92,
			ambientInt:    0.28,
			iblInt:        0.38,
			fogDensity:    0.0042,
		}, nil
	case PlanetariumStyleModernWhite:
		return s, plntStyleSpec{
			aluminumRGB:   [3]float32{0.82, 0.84, 0.86},
			aluminumRough: 0.24,
			aluminumMetal: 0.86,
			goldFoilRGB:   [3]float32{0.94, 0.76, 0.28},
			ceramicRGB:    [3]float32{0.95, 0.96, 0.97},
			graphiteRGB:   [3]float32{0.24, 0.26, 0.30},
			concreteRGB:   [3]float32{0.72, 0.73, 0.74},
			glassRGB:      [3]float32{0.16, 0.26, 0.34},
			upholsteryRGB: [3]float32{0.22, 0.25, 0.30},
			accentRGB:     [3]float32{0.16, 0.48, 0.82},
			starEmitRGB:   [3]float32{0.88, 0.96, 1.00},
			starEmitGain:  3.4,
			crtEmitRGB:    [3]float32{0.30, 0.82, 1.00},
			crtEmitGain:   3.0,
			sunEmitRGB:    [3]float32{1.00, 0.84, 0.36},
			sunEmitGain:   3.8,
			statusEmitRGB: [3]float32{0.24, 0.88, 0.74},
			statusGain:    3.0,
			skyZenith:     "#1e2a3c",
			skyHorizon:    "#627690",
			skyGround:     "#2c323c",
			fogColor:      "#5a6b82",
			keyHex:        "#ffffff",
			fillHex:       "#b8d0ec",
			ambientHex:    "#6c7a8c",
			keyIntensity:  2.45,
			fillInt:       0.90,
			ambientInt:    0.46,
			iblInt:        0.58,
			fogDensity:    0.0020,
		}, nil
	case PlanetariumStyleBrassOrrery:
		return s, plntStyleSpec{
			aluminumRGB:   [3]float32{0.82, 0.64, 0.28},
			aluminumRough: 0.26,
			aluminumMetal: 0.92,
			goldFoilRGB:   [3]float32{0.94, 0.74, 0.24},
			ceramicRGB:    [3]float32{0.86, 0.80, 0.68},
			graphiteRGB:   [3]float32{0.16, 0.14, 0.13},
			concreteRGB:   [3]float32{0.34, 0.30, 0.26},
			glassRGB:      [3]float32{0.14, 0.20, 0.22},
			upholsteryRGB: [3]float32{0.44, 0.14, 0.16},
			accentRGB:     [3]float32{0.64, 0.36, 0.16},
			starEmitRGB:   [3]float32{1.00, 0.88, 0.62},
			starEmitGain:  3.8,
			crtEmitRGB:    [3]float32{1.00, 0.74, 0.28},
			crtEmitGain:   3.4,
			sunEmitRGB:    [3]float32{1.00, 0.76, 0.22},
			sunEmitGain:   4.6,
			statusEmitRGB: [3]float32{1.00, 0.68, 0.20},
			statusGain:    3.6,
			skyZenith:     "#0c0912",
			skyHorizon:    "#2b2024",
			skyGround:     "#140f0c",
			fogColor:      "#21191a",
			keyHex:        "#ffe8c2",
			fillHex:       "#b08a62",
			ambientHex:    "#4e3e34",
			keyIntensity:  2.05,
			fillInt:       0.80,
			ambientInt:    0.34,
			iblInt:        0.44,
			fogDensity:    0.0032,
		}, nil
	default:
		return "", plntStyleSpec{}, fmt.Errorf("scene: unsupported planetarium style %q (want one of: %s)", name, strings.Join(PlanetariumStyles(), ", "))
	}
}

type plntResolvedOpts struct {
	preset  string
	style   string
	palette plntStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims plntDefaults
	seed    int64
}

func plntIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func plntResolveOptions(opts PlanetariumOptions) (plntResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultPlanetariumType
	}
	defs, ok := plntDefaultDims(preset)
	if !ok {
		return plntResolvedOpts{}, fmt.Errorf("scene: unsupported planetarium type %q (want one of: %s)", opts.Type, strings.Join(PlanetariumTypes(), ", "))
	}

	styleName, pal, err := plntResolveStyle(opts.Style)
	if err != nil {
		return plntResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !plntIsPosFinite(w) {
		return plntResolvedOpts{}, fmt.Errorf("scene: planetarium width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !plntIsPosFinite(d) {
		return plntResolvedOpts{}, fmt.Errorf("scene: planetarium depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !plntIsPosFinite(h) {
		return plntResolvedOpts{}, fmt.Errorf("scene: planetarium height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultPlanetariumSeed
	}

	return plntResolvedOpts{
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

// plntRNG is a deterministic xorshift64* PRNG for planetarium prop generation.
type plntRNG struct {
	state uint64
}

func plntNewRNG(seed int64) *plntRNG {
	s := uint64(seed) ^ 0x504c4e545249554d
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &plntRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *plntRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *plntRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *plntRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// plntMeshBuilder accumulates geometry for one PBR material slot.
type plntMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type plntBuilderSet struct {
	aluminum   plntMeshBuilder
	goldFoil   plntMeshBuilder
	ceramic    plntMeshBuilder
	graphite   plntMeshBuilder
	concrete   plntMeshBuilder
	glass      plntMeshBuilder
	upholstery plntMeshBuilder
	accent     plntMeshBuilder
	starEmit   plntMeshBuilder
	crtEmit    plntMeshBuilder
	sunEmit    plntMeshBuilder
	statusEmit plntMeshBuilder
}

func (bs *plntBuilderSet) AllBuilders() []*plntMeshBuilder {
	return []*plntMeshBuilder{
		&bs.aluminum,
		&bs.goldFoil,
		&bs.ceramic,
		&bs.graphite,
		&bs.concrete,
		&bs.glass,
		&bs.upholstery,
		&bs.accent,
		&bs.starEmit,
		&bs.crtEmit,
		&bs.sunEmit,
		&bs.statusEmit,
	}
}

func plntClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func plntVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func plntVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func plntVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func plntVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func plntVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func plntVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func plntVecNorm(a [3]float64) [3]float64 {
	l := plntVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func plntToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func plntRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func plntPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *plntMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := plntVecSub(c, a)
	ac := plntVecSub(d, a)
	cr := plntVecCross(ab, ac)
	if plntVecLen(cr) < 1e-12 {
		return
	}
	n := plntVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := plntToVec3(n)
	b.Pos = append(b.Pos, plntToVec3(a), plntToVec3(c), plntToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		plntPlanarUV(a, n, uvScale),
		plntPlanarUV(c, n, uvScale),
		plntPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *plntMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := plntVecSub(c, a)
	ad := plntVecSub(e, a)
	cr := plntVecCross(ab, ad)
	if plntVecLen(cr) < 1e-12 {
		cr = plntVecCross(plntVecSub(d, c), plntVecSub(e, c))
		if plntVecLen(cr) < 1e-12 {
			return
		}
	}
	n := plntVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := plntToVec3(n)
	b.Pos = append(b.Pos, plntToVec3(a), plntToVec3(c), plntToVec3(d), plntToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		plntPlanarUV(a, n, uvScale),
		plntPlanarUV(c, n, uvScale),
		plntPlanarUV(d, n, uvScale),
		plntPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *plntMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

	// +Z front
	b.AddQuad(p001, p101, p111, p011, 1.0)
	// -Z back
	b.AddQuad(p100, p000, p010, p110, 1.0)
	// +X right
	b.AddQuad(p101, p100, p110, p111, 1.0)
	// -X left
	b.AddQuad(p000, p001, p011, p010, 1.0)
	// +Y top
	b.AddQuad(p011, p111, p110, p010, 1.0)
	// -Y bottom
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

func (b *plntMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return plntVecAdd(center, plntRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *plntMeshBuilder) AddBeamBetween(a, c [3]float64, w, h float64) {
	dir := plntVecSub(c, a)
	length := plntVecLen(dir)
	if length < 1e-6 {
		return
	}
	fwd := plntVecScale(dir, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(plntVecDot(fwd, up)) > 0.96 {
		up = [3]float64{1, 0, 0}
	}
	right := plntVecNorm(plntVecCross(fwd, up))
	orthoUp := plntVecNorm(plntVecCross(right, fwd))

	hw, hh := w*0.5, h*0.5
	pt := func(base [3]float64, sx, sy float64) [3]float64 {
		return plntVecAdd(base, plntVecAdd(plntVecScale(right, sx), plntVecScale(orthoUp, sy)))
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

func (b *plntMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

		n0 := plntVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := plntVecNorm([3]float64{c1 * nr, ny, s1 * nr})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		v0 := float32(0)
		v1 := float32(height)

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, plntToVec3(p00), plntToVec3(p01), plntToVec3(p11), plntToVec3(p10))
			b.Nrm = append(b.Nrm, plntToVec3(n0), plntToVec3(n0), plntToVec3(n1), plntToVec3(n1))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u0, Y: v1},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u1, Y: v0},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		} else if rBot > 1e-6 {
			// Cone pointing up.
			b.AddTri(p00, p01, p10, 1.0)
		} else if rTop > 1e-6 {
			// Inverted cone.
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

func (b *plntMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	dir := plntVecSub(c, a)
	length := plntVecLen(dir)
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := plntVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(plntVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := plntVecNorm(plntVecCross(ref, axis))
	vAxis := plntVecNorm(plntVecCross(axis, uAxis))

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
		return plntVecAdd(base, plntVecAdd(plntVecScale(uAxis, r*ca), plntVecScale(vAxis, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := plntVecAdd(plntVecScale(uAxis, ca*nr), plntVecScale(vAxis, sa*nr))
		return plntVecNorm(plntVecAdd(radial, plntVecScale(axis, na)))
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
			b.Pos = append(b.Pos, plntToVec3(p00), plntToVec3(p10), plntToVec3(p11), plntToVec3(p01))
			b.Nrm = append(b.Nrm, plntToVec3(n0), plntToVec3(n1), plntToVec3(n1), plntToVec3(n0))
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

func (b *plntMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return plntVecNorm([3]float64{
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
				b.Pos = append(b.Pos, plntToVec3(p00), plntToVec3(p01), plntToVec3(p11), plntToVec3(p10))
				b.Nrm = append(b.Nrm,
					plntToVec3(nrm(phi0, th0)),
					plntToVec3(nrm(phi0, th1)),
					plntToVec3(nrm(phi1, th1)),
					plntToVec3(nrm(phi1, th0)),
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

func (b *plntMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := plntVecAdd(center, plntRotEuler(lp, rx, ry, rz))
		n := plntVecNorm(plntRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, plntToVec3(p00), plntToVec3(p01), plntToVec3(p11), plntToVec3(p10))
			b.Nrm = append(b.Nrm, plntToVec3(n00), plntToVec3(n01), plntToVec3(n11), plntToVec3(n10))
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

func (b *plntMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := plntVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = plntToVec3(n)
		}
	}
}

func (b *plntMeshBuilder) InternalAppendFrom(src *plntMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := plntVecAdd(offset, plntRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := plntVecNorm(plntRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, plntToVec3(pr))
		b.Nrm = append(b.Nrm, plntToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func plntAppendSet(dst, src *plntBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func plntSetBoundsY(bs *plntBuilderSet) (float64, float64) {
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

// BuildPlanetarium generates a deterministic procedural planetarium, space-museum, or
// rocket-launch prop asset aligned flush to y = 0 with clean UVs, outward unit normals,
// tangents, and multi-material PBR slots.
func BuildPlanetarium(opts PlanetariumOptions) (*scenemodel.Built, PlanetariumReport, error) {
	norm, err := plntResolveOptions(opts)
	if err != nil {
		return nil, PlanetariumReport{}, err
	}

	rng := plntNewRNG(norm.seed)
	var bs plntBuilderSet

	switch norm.preset {
	case PlanetariumTypeStarProjector:
		plntBuildStarProjector(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PlanetariumTypeDomeSeating:
		plntBuildDomeSeating(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PlanetariumTypeRocketGantry:
		plntBuildRocketGantry(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PlanetariumTypeLunarLander:
		plntBuildLunarLander(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PlanetariumTypeSatelliteDish:
		plntBuildSatelliteDish(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PlanetariumTypeMissionDesk:
		plntBuildMissionDesk(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PlanetariumTypePlanetMobile:
		plntBuildPlanetMobile(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PlanetariumTypeSpaceExhibit:
		plntBuildSpaceExhibit(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := plntSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type plntSlot struct {
		name      string
		builder   *plntMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []plntSlot{
		{
			name:      "anodized_aluminum",
			builder:   &bs.aluminum,
			color:     math3d.Vec4{X: pal.aluminumRGB[0], Y: pal.aluminumRGB[1], Z: pal.aluminumRGB[2], W: 1.0},
			roughness: pal.aluminumRough,
			metallic:  pal.aluminumMetal,
		},
		{
			name:      "gold_mylar_foil",
			builder:   &bs.goldFoil,
			color:     math3d.Vec4{X: pal.goldFoilRGB[0], Y: pal.goldFoilRGB[1], Z: pal.goldFoilRGB[2], W: 1.0},
			roughness: 0.24,
			metallic:  0.94,
		},
		{
			name:      "ceramic_hull",
			builder:   &bs.ceramic,
			color:     math3d.Vec4{X: pal.ceramicRGB[0], Y: pal.ceramicRGB[1], Z: pal.ceramicRGB[2], W: 1.0},
			roughness: 0.36,
			metallic:  0.08,
		},
		{
			name:      "matte_graphite",
			builder:   &bs.graphite,
			color:     math3d.Vec4{X: pal.graphiteRGB[0], Y: pal.graphiteRGB[1], Z: pal.graphiteRGB[2], W: 1.0},
			roughness: 0.56,
			metallic:  0.64,
		},
		{
			name:      "concrete_base",
			builder:   &bs.concrete,
			color:     math3d.Vec4{X: pal.concreteRGB[0], Y: pal.concreteRGB[1], Z: pal.concreteRGB[2], W: 1.0},
			roughness: 0.86,
			metallic:  0.00,
		},
		{
			name:      "glass_lens",
			builder:   &bs.glass,
			color:     math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 1.0},
			roughness: 0.06,
			metallic:  0.22,
		},
		{
			name:      "space_upholstery",
			builder:   &bs.upholstery,
			color:     math3d.Vec4{X: pal.upholsteryRGB[0], Y: pal.upholsteryRGB[1], Z: pal.upholsteryRGB[2], W: 1.0},
			roughness: 0.78,
			metallic:  0.02,
		},
		{
			name:      "rocket_accent",
			builder:   &bs.accent,
			color:     math3d.Vec4{X: pal.accentRGB[0], Y: pal.accentRGB[1], Z: pal.accentRGB[2], W: 1.0},
			roughness: 0.42,
			metallic:  0.14,
		},
		{
			name:      "star_emissive",
			builder:   &bs.starEmit,
			color:     math3d.Vec4{X: pal.starEmitRGB[0], Y: pal.starEmitRGB[1], Z: pal.starEmitRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.starEmitRGB[0] * pal.starEmitGain,
				Y: pal.starEmitRGB[1] * pal.starEmitGain,
				Z: pal.starEmitRGB[2] * pal.starEmitGain,
			},
		},
		{
			name:      "crt_emissive",
			builder:   &bs.crtEmit,
			color:     math3d.Vec4{X: pal.crtEmitRGB[0], Y: pal.crtEmitRGB[1], Z: pal.crtEmitRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.06,
			emissive: math3d.Vec3{
				X: pal.crtEmitRGB[0] * pal.crtEmitGain,
				Y: pal.crtEmitRGB[1] * pal.crtEmitGain,
				Z: pal.crtEmitRGB[2] * pal.crtEmitGain,
			},
		},
		{
			name:      "sun_emissive",
			builder:   &bs.sunEmit,
			color:     math3d.Vec4{X: pal.sunEmitRGB[0], Y: pal.sunEmitRGB[1], Z: pal.sunEmitRGB[2], W: 1.0},
			roughness: 0.16,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.sunEmitRGB[0] * pal.sunEmitGain,
				Y: pal.sunEmitRGB[1] * pal.sunEmitGain,
				Z: pal.sunEmitRGB[2] * pal.sunEmitGain,
			},
		},
		{
			name:      "status_emissive",
			builder:   &bs.statusEmit,
			color:     math3d.Vec4{X: pal.statusEmitRGB[0], Y: pal.statusEmitRGB[1], Z: pal.statusEmitRGB[2], W: 1.0},
			roughness: 0.18,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.statusEmitRGB[0] * pal.statusGain,
				Y: pal.statusEmitRGB[1] * pal.statusGain,
				Z: pal.statusEmitRGB[2] * pal.statusGain,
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
			return nil, PlanetariumReport{}, fmt.Errorf("scene: planetarium %s %s tangents: %w", norm.preset, sl.name, err)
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
			Name:      sl.name,
			BaseColor: sl.color,
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
			Emissive:  sl.emissive,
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
		return nil, PlanetariumReport{}, fmt.Errorf("scene: planetarium %q produced no geometry", norm.preset)
	}

	nodeName := "planetarium_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, PlanetariumReport{}, err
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

	report := PlanetariumReport{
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
// 1. star-projector: Zeiss-style dumbbell dual-sphere optical star-field
//    projector on motorized articulated gimbal pedestal with glowing lens ports
// -----------------------------------------------------------------------------

func plntBuildStarProjector(bs *plntBuilderSet, w, d, h float64, rng *plntRNG) {
	baseR := min(w, d) * 0.48
	// Stepped circular observatory floor dais with perimeter glow ring.
	bs.concrete.AddCylinder(0, 0, 0, baseR, baseR*0.96, 0.16, 20, true, true)
	bs.aluminum.AddTorus([3]float64{0, 0.16, 0}, baseR*0.92, 0.025, 24, 6, 0, 0, 0)
	bs.statusEmit.AddTorus([3]float64{0, 0.165, 0}, baseR*0.86, 0.014, 24, 6, 0, 0, 0)

	// Motorized azimuth drive pedestal base.
	pedH := h * 0.34
	bs.graphite.AddCylinder(0, 0.16, 0, baseR*0.52, baseR*0.44, pedH*0.55, 16, true, true)
	bs.aluminum.AddCylinder(0, 0.16+pedH*0.55, 0, baseR*0.46, baseR*0.46, 0.08, 16, true, true)
	bs.ceramic.AddCylinder(0, 0.24+pedH*0.55, 0, baseR*0.38, baseR*0.34, pedH*0.45, 16, true, true)

	// Front pedestal telemetry control panel.
	panelZ := baseR * 0.44
	bs.graphite.AddOrientedBox([3]float64{0, 0.52, panelZ}, [3]float64{0.44, 0.28, 0.12}, -0.35, 0, 0)
	bs.crtEmit.AddOrientedBox([3]float64{-0.06, 0.54, panelZ + 0.055}, [3]float64{0.22, 0.14, 0.02}, -0.35, 0, 0)
	for i := range 3 {
		bs.statusEmit.AddSphere([3]float64{0.10 + float64(i)*0.04, 0.54, panelZ + 0.06}, 0.015, 0.015, 0.015, 4, 6)
	}

	// Articulated U-shaped motorized gimbal fork yoke.
	yokeBaseY := 0.24 + pedH
	pivotY := h * 0.62
	forkHalfX := baseR * 0.56
	bs.aluminum.AddBox(-forkHalfX-0.08, yokeBaseY, -0.16, forkHalfX+0.08, yokeBaseY+0.14, 0.16)
	for _, side := range []float64{-1, 1} {
		sx := side * forkHalfX
		bs.aluminum.AddBeamBetween([3]float64{sx, yokeBaseY + 0.08, 0}, [3]float64{sx, pivotY, 0}, 0.14, 0.20)
		// Gimbal trunnion bearing drum & servo motor housing.
		bs.graphite.AddCylinderBetween([3]float64{sx - side*0.08, pivotY, 0}, [3]float64{sx + side*0.18, pivotY, 0}, 0.14, 0.14, 12, true, true)
		bs.goldFoil.AddCylinderBetween([3]float64{sx + side*0.18, pivotY, 0}, [3]float64{sx + side*0.24, pivotY, 0}, 0.10, 0.09, 10, true, true)
	}

	// Tilted Zeiss dumbbell optical assembly mounted between gimbal pivots.
	tiltPitch := rng.RangeF(0.38, 0.56)
	tiltYaw := rng.RangeF(-0.22, 0.22)
	var dumbbell plntBuilderSet
	armHalf := h * 0.30
	sphereR := h * 0.135

	// Central planetary projector cage (4 longitudinal aluminum struts + planet drums).
	cageR := sphereR * 0.58
	for i := range 4 {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		cx, cz := cageR*math.Cos(ang), cageR*math.Sin(ang)
		dumbbell.aluminum.AddCylinderBetween([3]float64{cx, -armHalf * 0.72, cz}, [3]float64{cx, armHalf * 0.72, cz}, 0.025, 0.025, 8, true, true)
	}
	// Central hub collar & 2 planet projector optical drums.
	dumbbell.graphite.AddCylinder(0, -0.14, 0, cageR*1.08, cageR*1.08, 0.28, 14, true, true)
	dumbbell.goldFoil.AddTorus([3]float64{0, 0, 0}, cageR*1.12, 0.022, 20, 6, 0, 0, 0)
	for _, dy := range []float64{-armHalf * 0.36, armHalf * 0.36} {
		dumbbell.ceramic.AddCylinder(0, dy-0.09, 0, cageR*0.86, cageR*0.86, 0.18, 12, true, true)
		for k := range 4 {
			a := float64(k) * math.Pi * 0.5
			pIn := [3]float64{cageR * 0.80 * math.Cos(a), dy, cageR * 0.80 * math.Sin(a)}
			pOut := [3]float64{cageR * 1.18 * math.Cos(a), dy, cageR * 1.18 * math.Sin(a)}
			dumbbell.aluminum.AddCylinderBetween(pIn, pOut, 0.04, 0.036, 8, false, true)
			dumbbell.glass.AddSphere(pOut, 0.032, 0.032, 0.032, 4, 6)
		}
	}

	// Twin star-field projection spheres at +Y and -Y ends of the dumbbell.
	for _, endSign := range []float64{-1, 1} {
		cy := endSign * armHalf
		center := [3]float64{0, cy, 0}
		dumbbell.graphite.AddSphere(center, sphereR, sphereR, sphereR, 10, 16)
		dumbbell.aluminum.AddTorus(center, sphereR*1.01, 0.022, 20, 6, 0, 0, 0)

		// Protruding star-field optical lens barrels distributed over hemisphere.
		rings := []struct {
			lat   float64
			count int
		}{
			{0.0, 6},
			{0.62 * endSign, 5},
			{1.15 * endSign, 3},
		}
		for _, rg := range rings {
			for k := range rg.count {
				lon := 2.0*math.Pi*float64(k)/float64(rg.count) + rg.lat*0.7
				dir := [3]float64{
					math.Cos(rg.lat) * math.Cos(lon),
					math.Sin(rg.lat),
					math.Cos(rg.lat) * math.Sin(lon),
				}
				p0 := plntVecAdd(center, plntVecScale(dir, sphereR*0.88))
				p1 := plntVecAdd(center, plntVecScale(dir, sphereR*1.26))
				pLens := plntVecAdd(center, plntVecScale(dir, sphereR*1.28))
				dumbbell.aluminum.AddCylinderBetween(p0, p1, 0.052, 0.044, 8, false, true)
				dumbbell.glass.AddCylinderBetween(p1, pLens, 0.042, 0.040, 8, false, true)
				dumbbell.starEmit.AddSphere(pLens, 0.032, 0.032, 0.032, 4, 6)
			}
		}
		// Polar apex master projector lens.
		apexDir := [3]float64{0, endSign, 0}
		p0 := plntVecAdd(center, plntVecScale(apexDir, sphereR*0.90))
		p1 := plntVecAdd(center, plntVecScale(apexDir, sphereR*1.32))
		dumbbell.aluminum.AddCylinderBetween(p0, p1, 0.068, 0.056, 10, false, true)
		dumbbell.starEmit.AddSphere(p1, 0.046, 0.046, 0.046, 5, 8)
	}

	plntAppendSet(bs, &dumbbell, [3]float64{0, pivotY, 0}, tiltPitch, tiltYaw, 0, 1.0)
}

// -----------------------------------------------------------------------------
// 2. dome-seating: curved concentric amphitheater rows of reclined planetarium
//    theater chairs with floor aisle lights
// -----------------------------------------------------------------------------

func plntBuildDomeSeating(bs *plntBuilderSet, w, d, h float64, rng *plntRNG) {
	// Two concentric curved amphitheater riser tiers facing -Z (toward dome screen).
	arcSpan := 1.18 // radians
	rInner := w * 0.62
	rMid := rInner + d*0.42
	rOuter := rInner + d*0.86
	centerZ := -rInner - d*0.18
	segs := 18

	addArcTier := func(r0, r1, y0, y1 float64) {
		for i := range segs {
			a0 := -arcSpan*0.5 + arcSpan*float64(i)/float64(segs)
			a1 := -arcSpan*0.5 + arcSpan*float64(i+1)/float64(segs)
			s0, c0 := math.Sin(a0), math.Cos(a0)
			s1, c1 := math.Sin(a1), math.Cos(a1)

			i0b := [3]float64{r0 * s0, y0, centerZ + r0*c0}
			i1b := [3]float64{r0 * s1, y0, centerZ + r0*c1}
			o0b := [3]float64{r1 * s0, y0, centerZ + r1*c0}
			o1b := [3]float64{r1 * s1, y0, centerZ + r1*c1}

			i0t := [3]float64{r0 * s0, y1, centerZ + r0*c0}
			i1t := [3]float64{r0 * s1, y1, centerZ + r0*c1}
			o0t := [3]float64{r1 * s0, y1, centerZ + r1*c0}
			o1t := [3]float64{r1 * s1, y1, centerZ + r1*c1}

			// Top deck
			bs.concrete.AddQuad(i0t, i1t, o1t, o0t, 0.5)
			// Bottom face
			bs.concrete.AddQuad(o0b, o1b, i1b, i0b, 0.5)
			// Inner concave riser face
			bs.concrete.AddQuad(i0b, i1b, i1t, i0t, 0.5)
			// Outer convex back face
			bs.concrete.AddQuad(o1b, o0b, o0t, o1t, 0.5)
			if i == 0 {
				bs.concrete.AddQuad(o0b, i0b, i0t, o0t, 0.5)
			}
			if i == segs-1 {
				bs.concrete.AddQuad(i1b, o1b, o1t, i1t, 0.5)
			}

			// Glowing floor aisle nosing strip along front edge of each tier.
			strip0 := [3]float64{(r0 + 0.03) * s0, y1 + 0.015, centerZ + (r0+0.03)*c0}
			strip1 := [3]float64{(r0 + 0.03) * s1, y1 + 0.015, centerZ + (r0+0.03)*c1}
			bs.statusEmit.AddBeamBetween(strip0, strip1, 0.028, 0.022)
		}
	}

	tier1H := 0.14
	tier2H := 0.38
	addArcTier(rInner, rMid, 0, tier1H)
	addArcTier(rMid, rOuter, 0, tier2H)

	// Side aisle step light bollards.
	for _, side := range []float64{-1, 1} {
		ang := side * (arcSpan*0.5 - 0.03)
		for _, spec := range []struct{ r, y float64 }{
			{rInner + 0.18, tier1H},
			{rMid + 0.18, tier2H},
		} {
			px := spec.r * math.Sin(ang)
			pz := centerZ + spec.r*math.Cos(ang)
			bs.graphite.AddBox(px-0.04, spec.y, pz-0.04, px+0.04, spec.y+0.26, pz+0.04)
			bs.statusEmit.AddBox(px-0.03, spec.y+0.18, pz-0.045, px+0.03, spec.y+0.23, pz+0.045)
		}
	}

	// Build reusable reclined planetarium theater chair facing -Z.
	buildChair := func(recline float64) plntBuilderSet {
		var ch plntBuilderSet
		// Cast aluminum central pedestal & footplate.
		ch.aluminum.AddBox(-0.18, 0, -0.18, 0.18, 0.04, 0.18)
		ch.graphite.AddCylinder(0, 0.04, 0, 0.06, 0.05, 0.34, 10, true, true)
		// Contoured reclined seat cushion & outer ceramic shell.
		ch.upholstery.AddOrientedBox([3]float64{0, 0.42, -0.02}, [3]float64{0.56, 0.11, 0.52}, 0.14, 0, 0)
		ch.ceramic.AddOrientedBox([3]float64{0, 0.36, -0.01}, [3]float64{0.58, 0.04, 0.50}, 0.14, 0, 0)
		// Reclined high backrest + acoustic shell + headrest pillow.
		ch.upholstery.AddOrientedBox([3]float64{0, 0.72, 0.30}, [3]float64{0.54, 0.58, 0.10}, recline, 0, 0)
		ch.ceramic.AddOrientedBox([3]float64{0, 0.71, 0.36}, [3]float64{0.56, 0.60, 0.04}, recline, 0, 0)
		ch.upholstery.AddOrientedBox([3]float64{0, 0.96, 0.42}, [3]float64{0.42, 0.15, 0.11}, recline+0.08, 0, 0)
		// Twin sculpted armrests with interactive glow pad on right arm.
		for _, side := range []float64{-1, 1} {
			ax := side * 0.31
			ch.aluminum.AddBox(ax-0.03, 0.38, -0.12, ax+0.03, 0.58, 0.24)
			ch.upholstery.AddBox(ax-0.045, 0.58, -0.18, ax+0.045, 0.64, 0.24)
		}
		ch.crtEmit.AddBox(0.285, 0.635, -0.14, 0.335, 0.655, -0.06)
		return ch
	}

	chairRows := []struct {
		r     float64
		y     float64
		count int
	}{
		{(rInner + rMid) * 0.50, tier1H, 5},
		{(rMid + rOuter) * 0.50, tier2H, 7},
	}
	baseRecline := rng.RangeF(0.36, 0.46)
	chairScale := plntClamp(h/1.35, 0.85, 1.15)
	for _, row := range chairRows {
		for i := range row.count {
			t := 0.5
			if row.count > 1 {
				t = float64(i) / float64(row.count-1)
			}
			ang := -arcSpan*0.42 + arcSpan*0.84*t
			cx := row.r * math.Sin(ang)
			cz := centerZ + row.r*math.Cos(ang)
			ch := buildChair(baseRecline + rng.RangeF(-0.03, 0.03))
			plntAppendSet(bs, &ch, [3]float64{cx, row.y, cz}, 0, ang, 0, chairScale)
		}
	}
}

// -----------------------------------------------------------------------------
// 3. rocket-gantry: steel lattice launch umbilical tower with swing arms,
//    service platforms, and multistage rocket silhouette
// -----------------------------------------------------------------------------

func plntBuildRocketGantry(bs *plntBuilderSet, w, d, h float64, rng *plntRNG) {
	hw := w * 0.5
	hd := d * 0.5
	padH := 0.72

	// Reinforced concrete launch pad plinth with recessed flame trench.
	bs.concrete.AddBox(-hw, 0, -hd, hw, padH*0.55, hd)
	bs.concrete.AddBox(-hw*0.92, padH*0.55, -hd*0.92, -0.85, padH, hd*0.92)
	bs.concrete.AddBox(0.85, padH*0.55, -hd*0.92, hw*0.92, padH, hd*0.92)
	// Angled steel flame deflector wedge under the rocket nozzles.
	bs.graphite.AddOrientedBox([3]float64{0.45, padH * 0.45, 0}, [3]float64{1.4, 0.55, 1.3}, 0, 0, -0.35)

	// Perimeter launch pad floodlights.
	for _, sx := range []float64{-hw * 0.86, hw * 0.86} {
		for _, sz := range []float64{-hd * 0.86, hd * 0.86} {
			bs.graphite.AddCylinder(sx, padH*0.55, sz, 0.06, 0.05, 0.85, 8, true, true)
			bs.statusEmit.AddBox(sx-0.12, padH*0.55+0.82, sz-0.08, sx+0.12, padH*0.55+0.96, sz+0.08)
		}
	}

	// Steel lattice umbilical tower on the -X side of the pad.
	tx0, tx1 := -hw*0.80, -hw*0.18
	tz0, tz1 := -hd*0.36, hd*0.36
	towerH := h * 0.88
	bays := 6
	bayH := (towerH - padH) / float64(bays)

	corners := [4][2]float64{
		{tx0, tz0}, {tx1, tz0}, {tx1, tz1}, {tx0, tz1},
	}
	for _, c := range corners {
		bs.accent.AddBeamBetween([3]float64{c[0], padH, c[1]}, [3]float64{c[0], towerH, c[1]}, 0.14, 0.14)
	}

	// Internal elevator shaft & observation strip.
	ecx, ecz := (tx0+tx1)*0.5, (tz0+tz1)*0.5
	bs.aluminum.AddBox(ecx-0.28, padH, ecz-0.28, ecx+0.28, towerH-0.4, ecz+0.28)
	bs.glass.AddBox(ecx+0.26, padH+0.4, ecz-0.14, ecx+0.30, towerH-0.8, ecz+0.14)

	// Cross-bracing trusses and cantilevered service platforms at each bay.
	for b := range bays {
		y0 := padH + float64(b)*bayH
		y1 := y0 + bayH
		for side := range 4 {
			c0 := corners[side]
			c1 := corners[(side+1)%4]
			p00 := [3]float64{c0[0], y0, c0[1]}
			p10 := [3]float64{c1[0], y0, c1[1]}
			p01 := [3]float64{c0[0], y1, c0[1]}
			p11 := [3]float64{c1[0], y1, c1[1]}
			bs.accent.AddBeamBetween(p01, p11, 0.09, 0.09)
			bs.accent.AddBeamBetween(p00, p11, 0.06, 0.06)
			bs.accent.AddBeamBetween(p10, p01, 0.06, 0.06)
		}
		// Service platform deck & safety railing every 2nd bay.
		if b == 1 || b == 3 || b == 5 {
			bs.graphite.AddBox(tx0-0.16, y1-0.06, tz0-0.18, tx1+0.34, y1+0.04, tz1+0.18)
			bs.aluminum.AddBox(tx0-0.16, y1+0.42, tz0-0.18, tx1+0.34, y1+0.47, tz0-0.14)
			bs.aluminum.AddBox(tx0-0.16, y1+0.42, tz1+0.14, tx1+0.34, y1+0.47, tz1+0.18)
		}
	}

	// Lightning arrestor mast & warning beacon atop tower.
	bs.aluminum.AddCylinder(ecx, towerH, ecz, 0.08, 0.02, h*0.12, 8, true, true)
	bs.statusEmit.AddSphere([3]float64{ecx, towerH + h*0.12, ecz}, 0.10, 0.10, 0.10, 5, 8)

	// Multistage rocket standing on hold-down clamps on the +X side of the pad.
	rx := hw * 0.34
	rz := 0.0
	rBaseY := padH + 0.55
	r1 := min(w, d) * 0.145
	stage1H := h * 0.36
	stage2H := h * 0.24
	stage3H := h * 0.16
	fairingH := h * 0.12

	// Hold-down clamps connecting pad to rocket base.
	for k := range 4 {
		a := float64(k)*math.Pi*0.5 + math.Pi*0.25
		pPad := [3]float64{rx + r1*1.55*math.Cos(a), padH, rz + r1*1.55*math.Sin(a)}
		pHull := [3]float64{rx + r1*0.95*math.Cos(a), rBaseY + 0.15, rz + r1*0.95*math.Sin(a)}
		bs.graphite.AddBeamBetween(pPad, pHull, 0.14, 0.14)
	}

	// 5 clustered engine bell nozzles + subtle pre-ignition glow.
	nozzleOffsets := [][2]float64{
		{0, 0},
		{r1 * 0.55, 0}, {-r1 * 0.55, 0},
		{0, r1 * 0.55}, {0, -r1 * 0.55},
	}
	for _, off := range nozzleOffsets {
		bs.graphite.AddCylinder(rx+off[0], rBaseY-0.46, rz+off[1], r1*0.28, r1*0.14, 0.48, 10, true, true)
		bs.sunEmit.AddSphere([3]float64{rx + off[0], rBaseY - 0.44, rz + off[1]}, r1*0.16, 0.08, r1*0.16, 4, 6)
	}

	// Stage 1 main fuselage + black roll-pattern interstage + 4 stabilizer fins.
	bs.ceramic.AddCylinder(rx, rBaseY, rz, r1, r1, stage1H*0.86, 18, true, true)
	bs.graphite.AddCylinder(rx, rBaseY+stage1H*0.86, rz, r1*1.01, r1*0.96, stage1H*0.14, 18, true, true)
	for k := range 4 {
		a := float64(k) * math.Pi * 0.5
		fx := rx + r1*1.28*math.Cos(a)
		fz := rz + r1*1.28*math.Sin(a)
		bs.graphite.AddOrientedBox([3]float64{fx, rBaseY + 0.65, fz}, [3]float64{r1 * 0.72, 1.25, 0.08}, 0, -a, 0)
	}

	// Stage 2 fuselage + gold instrument ring.
	y2 := rBaseY + stage1H
	r2 := r1 * 0.86
	bs.ceramic.AddCylinder(rx, y2, rz, r1*0.96, r2, 0.42, 18, true, true)
	bs.ceramic.AddCylinder(rx, y2+0.42, rz, r2, r2, stage2H-0.42, 18, true, true)
	bs.goldFoil.AddCylinder(rx, y2+stage2H-0.28, rz, r2*1.01, r2*1.01, 0.28, 18, true, true)

	// Stage 3 + payload fairing + launch escape spire.
	y3 := y2 + stage2H
	r3 := r2 * 0.78
	bs.graphite.AddCylinder(rx, y3, rz, r2, r3, 0.45, 16, true, true)
	bs.ceramic.AddCylinder(rx, y3+0.45, rz, r3, r3, stage3H-0.45, 16, true, true)
	yFair := y3 + stage3H
	bs.ceramic.AddCylinder(rx, yFair, rz, r3, 0.08, fairingH, 16, true, true)
	bs.accent.AddCylinder(rx, yFair+fairingH, rz, 0.08, 0.02, h*0.05, 10, true, true)

	// 3 articulated umbilical swing arms reaching from tower toward rocket.
	armHeights := []float64{rBaseY + stage1H*0.72, y2 + stage2H*0.65, y3 + stage3H*0.75}
	for i, ay := range armHeights {
		swingAng := rng.RangeF(-0.08, 0.08)
		armLen := (rx - r1*0.95) - tx1
		if i == 2 {
			armLen = (rx - r3*0.95) - tx1
		}
		pStart := [3]float64{tx1, ay, 0}
		pEnd := [3]float64{tx1 + armLen*math.Cos(swingAng), ay, armLen * math.Sin(swingAng)}
		bs.accent.AddBeamBetween(pStart, pEnd, 0.22, 0.24)
		bs.goldFoil.AddSphere(pEnd, 0.16, 0.16, 0.16, 5, 8)
		bs.statusEmit.AddSphere([3]float64{tx1 + 0.12, ay + 0.18, 0}, 0.06, 0.06, 0.06, 4, 6)
	}
}

// -----------------------------------------------------------------------------
// 4. lunar-lander: octagonal gold-foil descent stage with 4 splayed landing
//    legs, ladder, ascent cabin, and high-gain dish antenna
// -----------------------------------------------------------------------------

func plntBuildLunarLander(bs *plntBuilderSet, w, d, h float64, rng *plntRNG) {
	footR := min(w, d) * 0.46
	stageR := footR * 0.56
	stageY0 := h * 0.26
	stageH := h * 0.28

	// Octagonal gold-foil descent stage body.
	bs.goldFoil.AddCylinder(0, stageY0, 0, stageR, stageR, stageH, 8, true, true)
	// Structural graphite corner ribs & top/bottom octagonal collar frames.
	bs.graphite.AddCylinder(0, stageY0-0.05, 0, stageR*1.03, stageR*1.03, 0.08, 8, true, true)
	bs.graphite.AddCylinder(0, stageY0+stageH-0.04, 0, stageR*1.03, stageR*1.03, 0.08, 8, true, true)
	for i := range 8 {
		a := float64(i) * math.Pi * 0.25
		px, pz := stageR*1.01*math.Cos(a), stageR*1.01*math.Sin(a)
		bs.graphite.AddCylinderBetween([3]float64{px, stageY0, pz}, [3]float64{px, stageY0 + stageH, pz}, 0.045, 0.045, 6, true, true)
	}

	// Central descent engine bell nozzle underneath.
	bs.graphite.AddCylinder(0, stageY0-0.62, 0, stageR*0.36, stageR*0.18, 0.64, 14, true, true)
	bs.aluminum.AddTorus([3]float64{0, stageY0 - 0.62, 0}, stageR*0.36, 0.025, 16, 6, 0, 0, 0)

	// 4 splayed articulated landing legs with circular footpads flush at y = 0.
	padR := footR * 0.16
	for k := range 4 {
		a := float64(k)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(a), math.Sin(a)
		foot := [3]float64{footR * ca, 0.06, footR * sa}
		hipTop := [3]float64{stageR * 0.96 * ca, stageY0 + stageH*0.86, stageR * 0.96 * sa}
		hipBot := [3]float64{stageR * 0.96 * ca, stageY0 + stageH*0.16, stageR * 0.96 * sa}
		knee := [3]float64{(footR*0.58 + stageR*0.42) * ca, stageY0 + stageH*0.40, (footR*0.58 + stageR*0.42) * sa}

		// Primary telescopic leg strut + gold thermal wrap.
		bs.aluminum.AddCylinderBetween(foot, hipTop, 0.055, 0.070, 8, true, true)
		bs.goldFoil.AddCylinderBetween(knee, hipTop, 0.078, 0.082, 8, true, true)
		// Secondary A-frame drag struts to adjacent descent corners.
		aL, aR := a-0.36, a+0.36
		anchorL := [3]float64{stageR * 0.98 * math.Cos(aL), stageY0 + stageH*0.18, stageR * 0.98 * math.Sin(aL)}
		anchorR := [3]float64{stageR * 0.98 * math.Cos(aR), stageY0 + stageH*0.18, stageR * 0.98 * math.Sin(aR)}
		bs.aluminum.AddCylinderBetween(knee, anchorL, 0.036, 0.036, 6, true, true)
		bs.aluminum.AddCylinderBetween(knee, anchorR, 0.036, 0.036, 6, true, true)
		bs.aluminum.AddCylinderBetween(hipBot, knee, 0.042, 0.042, 6, true, true)

		// Dish-shaped circular landing footpad resting flush on y = 0.
		bs.goldFoil.AddCylinder(foot[0], 0, foot[2], padR, padR*0.78, 0.08, 12, true, true)
		bs.aluminum.AddSphere([3]float64{foot[0], 0.08, foot[2]}, padR*0.35, 0.06, padR*0.35, 4, 8)
	}

	// Front EVA porch and rung ladder on +Z leg face.
	porchZ := stageR * 1.12
	bs.aluminum.AddBox(-0.34, stageY0+stageH-0.06, stageR*0.85, 0.34, stageY0+stageH+0.02, porchZ+0.20)
	railTopL := [3]float64{-0.18, stageY0 + stageH, porchZ + 0.14}
	railTopR := [3]float64{0.18, stageY0 + stageH, porchZ + 0.14}
	railBotL := [3]float64{-0.18, 0.32, porchZ + 0.44}
	railBotR := [3]float64{0.18, 0.32, porchZ + 0.44}
	bs.aluminum.AddCylinderBetween(railBotL, railTopL, 0.022, 0.022, 6, true, true)
	bs.aluminum.AddCylinderBetween(railBotR, railTopR, 0.022, 0.022, 6, true, true)
	for r := range 6 {
		t := float64(r+1) / 7.0
		pL := plntVecAdd(railBotL, plntVecScale(plntVecSub(railTopL, railBotL), t))
		pR := plntVecAdd(railBotR, plntVecScale(plntVecSub(railTopR, railBotR), t))
		bs.aluminum.AddCylinderBetween(pL, pR, 0.016, 0.016, 6, true, true)
	}

	// Faceted ascent cabin perched on top of descent stage.
	ascY0 := stageY0 + stageH + 0.04
	ascH := h * 0.34
	bs.ceramic.AddBox(-stageR*0.64, ascY0, -stageR*0.58, stageR*0.64, ascY0+ascH, stageR*0.54)
	// Forward angled crew cockpit cheeks & side fuel-tank pods.
	bs.ceramic.AddOrientedBox([3]float64{0, ascY0 + ascH*0.52, stageR * 0.52}, [3]float64{stageR * 0.96, ascH * 0.86, stageR * 0.44}, 0.12, 0, 0)
	for _, side := range []float64{-1, 1} {
		bs.graphite.AddSphere([3]float64{side * stageR * 0.70, ascY0 + ascH*0.46, -0.06}, stageR*0.30, ascH*0.38, stageR*0.36, 7, 10)
		// RCS quad thruster pods on cabin flanks.
		bs.aluminum.AddBox(side*stageR*0.86-0.08, ascY0+ascH*0.62, 0.16, side*stageR*0.86+0.08, ascY0+ascH*0.76, 0.34)
	}

	// Twin canted triangular-feel cockpit windows + cabin CRT glow.
	for _, side := range []float64{-1, 1} {
		wx := side * stageR * 0.24
		bs.glass.AddOrientedBox([3]float64{wx, ascY0 + ascH*0.64, stageR * 0.72}, [3]float64{0.34, 0.28, 0.05}, -0.18, side*0.24, 0)
		bs.crtEmit.AddOrientedBox([3]float64{wx, ascY0 + ascH*0.62, stageR * 0.69}, [3]float64{0.22, 0.16, 0.03}, -0.18, side*0.24, 0)
	}
	// Forward EVA hatch below windows.
	bs.graphite.AddBox(-0.24, ascY0+0.08, stageR*0.72, 0.24, ascY0+0.64, stageR*0.77)

	// Top rendezvous docking collar & steerable S-band parabolic dish antenna.
	topY := ascY0 + ascH
	bs.aluminum.AddCylinder(0, topY, -0.05, 0.36, 0.34, 0.22, 12, true, true)
	bs.graphite.AddCylinder(0, topY+0.20, -0.05, 0.28, 0.28, 0.06, 12, true, true)

	dishYaw := rng.RangeF(-0.5, 0.5)
	dishPitch := rng.RangeF(-0.55, -0.25)
	mastTop := [3]float64{stageR * 0.34, topY + 0.42, stageR * 0.22}
	bs.aluminum.AddCylinderBetween([3]float64{stageR * 0.34, topY, stageR * 0.22}, mastTop, 0.04, 0.035, 8, true, true)
	plntAddParabolicDish(bs, mastTop, 0.42, 0.14, dishPitch, dishYaw)

	// Whip telemetry antenna & status beacon on opposite roof corner.
	bs.aluminum.AddCylinder(-stageR*0.36, topY, -stageR*0.22, 0.02, 0.01, 0.68, 6, true, true)
	bs.statusEmit.AddSphere([3]float64{-stageR * 0.36, topY + 0.70, -stageR * 0.22}, 0.05, 0.05, 0.05, 4, 6)
}

// -----------------------------------------------------------------------------
// 5. satellite-dish: deep-space parabolic telemetry antenna mounted on rotating
//    concrete-and-steel azimuth pedestal
// -----------------------------------------------------------------------------

func plntBuildSatelliteDish(bs *plntBuilderSet, w, d, h float64, rng *plntRNG) {
	baseR := min(w, d) * 0.34
	pierH := h * 0.32

	// Octagonal concrete foundation pier with steel equipment door & anchor plinth.
	bs.concrete.AddCylinder(0, 0, 0, baseR*1.16, baseR*1.08, 0.28, 8, true, true)
	bs.concrete.AddCylinder(0, 0.28, 0, baseR*0.92, baseR*0.84, pierH-0.28, 8, true, true)
	bs.graphite.AddBox(-0.42, 0.28, baseR*0.80, 0.42, min(pierH-0.2, 2.05), baseR*0.90)
	bs.statusEmit.AddBox(-0.18, min(pierH-0.35, 1.90), baseR*0.90, 0.18, min(pierH-0.25, 2.00), baseR*0.93)

	// Maintenance catwalk ring around top of concrete pier.
	bs.aluminum.AddCylinder(0, pierH, 0, baseR*1.12, baseR*1.12, 0.10, 16, true, true)
	bs.aluminum.AddTorus([3]float64{0, pierH + 0.72, 0}, baseR*1.08, 0.028, 20, 6, 0, 0, 0)
	for i := range 8 {
		a := float64(i) * math.Pi * 0.25
		px, pz := baseR*1.08*math.Cos(a), baseR*1.08*math.Sin(a)
		bs.aluminum.AddCylinder(px, pierH+0.10, pz, 0.025, 0.025, 0.62, 6, true, true)
	}

	// Rotating steel azimuth turret drum & elevation yoke.
	turretY := pierH + 0.10
	turretH := h * 0.16
	bs.graphite.AddCylinder(0, turretY, 0, baseR*0.72, baseR*0.66, turretH, 16, true, true)
	bs.accent.AddCylinder(0, turretY+turretH*0.42, 0, baseR*0.74, baseR*0.74, 0.16, 16, true, true)

	azYaw := rng.RangeF(-0.55, 0.55)
	elPitch := rng.RangeF(-0.68, -0.36)

	var turret plntBuilderSet
	pivotY := turretH + h*0.16
	yokeHalfX := baseR * 0.62
	for _, side := range []float64{-1, 1} {
		sx := side * yokeHalfX
		turret.aluminum.AddBeamBetween([3]float64{sx * 0.75, turretH * 0.8, 0}, [3]float64{sx, pivotY, 0}, 0.28, 0.34)
		turret.graphite.AddCylinderBetween([3]float64{sx - side*0.14, pivotY, 0}, [3]float64{sx + side*0.18, pivotY, 0}, 0.22, 0.22, 12, true, true)
	}
	// Elevation counterweight boom behind dish pivot.
	turret.graphite.AddOrientedBox([3]float64{0, pivotY - 0.35, -baseR * 0.72}, [3]float64{baseR * 0.95, 0.48, 0.55}, 0, 0, 0)

	// Deep-space parabolic reflector dish + quadripod feed horn.
	dishR := min(w, d) * 0.48
	dishDepth := dishR * 0.34
	plntAddParabolicDish(&turret, [3]float64{0, pivotY, 0}, dishR, dishDepth, elPitch, 0)

	plntAppendSet(bs, &turret, [3]float64{0, turretY, 0}, 0, azYaw, 0, 1.0)
}

func plntAddParabolicDish(bs *plntBuilderSet, center [3]float64, radius, depth, rx, ry float64) {
	var local plntBuilderSet
	rings := 6
	segs := 18
	thick := max(0.05, radius*0.04)

	dishPt := func(rFrac, ang, zOff float64) [3]float64 {
		r := radius * rFrac
		z := depth*(rFrac*rFrac) + zOff
		return [3]float64{r * math.Cos(ang), r * math.Sin(ang), z}
	}

	for r := range rings {
		rf0 := float64(r) / float64(rings)
		rf1 := float64(r+1) / float64(rings)
		for s := range segs {
			a0 := 2.0 * math.Pi * float64(s) / float64(segs)
			a1 := 2.0 * math.Pi * float64(s+1) / float64(segs)

			f00 := dishPt(rf0, a0, 0)
			f10 := dishPt(rf1, a0, 0)
			f11 := dishPt(rf1, a1, 0)
			f01 := dishPt(rf0, a1, 0)

			b00 := dishPt(rf0, a0, -thick)
			b10 := dishPt(rf1, a0, -thick)
			b11 := dishPt(rf1, a1, -thick)
			b01 := dishPt(rf0, a1, -thick)

			if r == 0 {
				local.ceramic.AddTri(f00, f10, f11, 1.0)
				local.aluminum.AddTri(b00, b11, b10, 1.0)
			} else {
				local.ceramic.AddQuad(f00, f10, f11, f01, 1.0)
				local.aluminum.AddQuad(b00, b01, b11, b10, 1.0)
			}
			if r == rings-1 {
				local.aluminum.AddQuad(f10, b10, b11, f11, 1.0)
			}
		}
	}

	// Radial backing structural ribs & rear hub.
	local.graphite.AddCylinderBetween([3]float64{0, 0, -thick - radius*0.18}, [3]float64{0, 0, -thick}, radius*0.26, radius*0.30, 12, true, true)
	for k := range 8 {
		a := float64(k) * math.Pi * 0.25
		pIn := [3]float64{radius * 0.24 * math.Cos(a), radius * 0.24 * math.Sin(a), -thick - 0.08}
		pOut := dishPt(0.96, a, -thick-0.02)
		local.aluminum.AddBeamBetween(pIn, pOut, max(0.03, radius*0.03), max(0.05, radius*0.05))
	}

	// Quadripod feed-horn support struts converging at focal point.
	focalZ := depth + radius*0.62
	focalPt := [3]float64{0, 0, focalZ}
	for k := range 4 {
		a := float64(k)*math.Pi*0.5 + math.Pi*0.25
		anchor := dishPt(0.76, a, 0.02)
		local.aluminum.AddCylinderBetween(anchor, focalPt, max(0.016, radius*0.018), max(0.012, radius*0.014), 6, true, true)
	}
	// Telemetry cryogenic receiver horn & glowing beacon at focal point.
	local.goldFoil.AddCylinderBetween([3]float64{0, 0, focalZ - radius*0.12}, [3]float64{0, 0, focalZ + radius*0.08}, radius*0.10, radius*0.07, 10, true, true)
	local.crtEmit.AddSphere([3]float64{0, 0, focalZ + radius*0.10}, radius*0.055, radius*0.055, radius*0.055, 5, 8)

	plntAppendSet(bs, &local, center, rx, ry, 0, 1.0)
}

// -----------------------------------------------------------------------------
// 6. mission-desk: retro-Apollo curved flight-director console with triple
//    glowing CRT telemetry monitors and status lamps
// -----------------------------------------------------------------------------

func plntBuildMissionDesk(bs *plntBuilderSet, w, d, h float64, rng *plntRNG) {
	// Three curved/angled console bays: center bay facing +Z, left/right wings angled inward.
	bayW := w * 0.34
	bayD := d * 0.56
	deskH := h * 0.54
	wingAngle := 0.30

	buildBay := func(hasOverheadStatus bool) plntBuilderSet {
		var bay plntBuilderSet
		hw := bayW * 0.5
		hd := bayD * 0.5

		// Recessed dark toe-kick plinth & main enamel cabinet body.
		bay.graphite.AddBox(-hw+0.04, 0, -hd+0.08, hw-0.04, 0.12, hd-0.14)
		bay.ceramic.AddBox(-hw, 0.12, -hd, hw, deskH, hd-0.08)
		// Front overhang lip & aluminum edge trim.
		bay.aluminum.AddBox(-hw, deskH-0.04, hd-0.10, hw, deskH+0.02, hd+0.04)

		// Sloped retro-Apollo control deck with pushbutton matrices & toggle banks.
		bay.graphite.AddOrientedBox([3]float64{0, deskH + 0.08, 0.02}, [3]float64{bayW - 0.08, 0.08, bayD * 0.54}, 0.22, 0, 0)
		cols := 6
		for c := range cols {
			bx := -hw*0.72 + (hw*1.44)*float64(c)/float64(cols-1)
			for r := range 2 {
				bz := 0.12 - float64(r)*0.12
				by := deskH + 0.11 + float64(r)*0.028
				if (c+r)%3 == 0 {
					bay.statusEmit.AddBox(bx-0.032, by, bz-0.024, bx+0.032, by+0.024, bz+0.024)
				} else if (c+r)%4 == 1 {
					bay.accent.AddBox(bx-0.032, by, bz-0.024, bx+0.032, by+0.028, bz+0.024)
				} else {
					bay.aluminum.AddBox(bx-0.028, by, bz-0.020, bx+0.028, by+0.022, bz+0.020)
				}
			}
		}

		// Upper hooded CRT monitor housing.
		hoodY0 := deskH + 0.14
		hoodH := h * 0.34
		bay.ceramic.AddBox(-hw+0.02, hoodY0, -hd, hw-0.02, hoodY0+hoodH, -hd+bayD*0.52)
		// Hooded visor overhang.
		bay.graphite.AddBox(-hw+0.04, hoodY0+hoodH-0.04, -hd+bayD*0.48, hw-0.04, hoodY0+hoodH+0.02, -hd+bayD*0.64)
		// Recessed CRT bezel, glass screen, and glowing telemetry phosphor surface.
		scrZ := -hd + bayD*0.52
		bay.graphite.AddBox(-hw*0.78, hoodY0+0.06, scrZ-0.02, hw*0.78, hoodY0+hoodH-0.06, scrZ+0.02)
		bay.crtEmit.AddBox(-hw*0.68, hoodY0+0.10, scrZ+0.01, hw*0.68, hoodY0+hoodH-0.10, scrZ+0.03)
		bay.glass.AddBox(-hw*0.70, hoodY0+0.09, scrZ+0.03, hw*0.70, hoodY0+hoodH-0.09, scrZ+0.042)

		// Overhead flight-director status lamp bar (GO / NO-GO / TELEMETRY).
		if hasOverheadStatus {
			barY := hoodY0 + hoodH + 0.02
			bay.aluminum.AddBox(-hw*0.65, barY, -hd+0.12, hw*0.65, barY+0.14, -hd+0.26)
			for i := range 5 {
				lx := -hw*0.48 + (hw*0.96)*float64(i)/4.0
				bay.statusEmit.AddBox(lx-0.045, barY+0.03, -hd+0.25, lx+0.045, barY+0.11, -hd+0.28)
			}
		}
		return bay
	}

	// Center bay.
	centerBay := buildBay(true)
	plntAppendSet(bs, &centerBay, [3]float64{0, 0, -d * 0.18}, 0, 0, 0, 1.0)

	// Left and right angled wings.
	wingOffsetX := bayW * 0.96
	wingOffsetZ := -d*0.18 + bayW*0.15
	leftBay := buildBay(false)
	rightBay := buildBay(false)
	plntAppendSet(bs, &leftBay, [3]float64{-wingOffsetX, 0, wingOffsetZ}, 0, wingAngle, 0, 1.0)
	plntAppendSet(bs, &rightBay, [3]float64{wingOffsetX, 0, wingOffsetZ}, 0, -wingAngle, 0, 1.0)

	// Twin gooseneck task lamps at the bay seams.
	for _, side := range []float64{-1, 1} {
		lx := side * bayW * 0.50
		lz := -d*0.18 + 0.04
		bs.aluminum.AddCylinder(lx, deskH+0.06, lz, 0.02, 0.015, 0.36, 8, true, true)
		bs.graphite.AddOrientedBox([3]float64{lx, deskH + 0.44, lz + 0.06}, [3]float64{0.14, 0.06, 0.10}, 0.25, 0, 0)
		bs.starEmit.AddBox(lx-0.05, deskH+0.40, lz+0.03, lx+0.05, deskH+0.42, lz+0.09)
	}

	// Operator swivel chair parked in front of center bay.
	chairZ := d * 0.34
	chairYaw := rng.RangeF(-0.22, 0.22)
	var chair plntBuilderSet
	for k := range 5 {
		a := 2.0 * math.Pi * float64(k) / 5.0
		chair.graphite.AddBeamBetween([3]float64{0, 0.06, 0}, [3]float64{0.28 * math.Cos(a), 0.04, 0.28 * math.Sin(a)}, 0.035, 0.035)
		chair.graphite.AddCylinder(0.28*math.Cos(a), 0, 0.28*math.Sin(a), 0.028, 0.028, 0.04, 6, true, true)
	}
	chair.aluminum.AddCylinder(0, 0.06, 0, 0.035, 0.030, 0.40, 8, true, true)
	chair.upholstery.AddBox(-0.24, 0.46, -0.22, 0.24, 0.54, 0.22)
	chair.upholstery.AddOrientedBox([3]float64{0, 0.78, 0.20}, [3]float64{0.44, 0.40, 0.08}, -0.10, 0, 0)
	chair.aluminum.AddBeamBetween([3]float64{0, 0.50, 0.16}, [3]float64{0, 0.72, 0.24}, 0.05, 0.04)
	plntAppendSet(bs, &chair, [3]float64{0, 0, chairZ}, 0, chairYaw, 0, 1.0)
}

// -----------------------------------------------------------------------------
// 7. planet-mobile: pedestal-mounted glowing sun & ringed-planet solar-system
//    orbital sculpture
// -----------------------------------------------------------------------------

func plntBuildPlanetMobile(bs *plntBuilderSet, w, d, h float64, rng *plntRNG) {
	maxR := min(w, d) * 0.46
	pedR := maxR * 0.34
	pedH := h * 0.14

	// Tiered circular observatory pedestal with brass/aluminum compass ring & glow band.
	bs.concrete.AddCylinder(0, 0, 0, pedR, pedR*0.92, pedH*0.65, 20, true, true)
	bs.aluminum.AddCylinder(0, pedH*0.65, 0, pedR*0.86, pedR*0.76, pedH*0.35, 20, true, true)
	bs.statusEmit.AddTorus([3]float64{0, pedH * 0.68, 0}, pedR*0.87, 0.016, 24, 6, 0, 0, 0)

	// Central orrery gear drum & vertical spindle rising to the glowing Sun.
	sunY := h * 0.54
	bs.graphite.AddCylinder(0, pedH, 0, pedR*0.42, pedR*0.34, h*0.12, 14, true, true)
	bs.aluminum.AddCylinder(0, pedH+h*0.12, 0, 0.065, 0.045, sunY-(pedH+h*0.12), 12, true, true)

	// Glowing central Sun sphere with equatorial astrolabe halo ring.
	sunR := maxR * 0.19
	bs.sunEmit.AddSphere([3]float64{0, sunY, 0}, sunR, sunR, sunR, 10, 16)
	bs.goldFoil.AddTorus([3]float64{0, sunY, 0}, sunR*1.26, 0.022, 24, 6, 0.35, 0.25, 0)

	// Overhead meridian arch framing the orbital sculpture + zenith star finial.
	archR := maxR * 0.96
	archSegs := 20
	for i := range archSegs {
		a0 := -math.Pi*0.42 + (math.Pi*0.84)*float64(i)/float64(archSegs)
		a1 := -math.Pi*0.42 + (math.Pi*0.84)*float64(i+1)/float64(archSegs)
		p0 := [3]float64{archR * math.Sin(a0), sunY + archR*0.82*math.Cos(a0), 0}
		p1 := [3]float64{archR * math.Sin(a1), sunY + archR*0.82*math.Cos(a1), 0}
		bs.aluminum.AddCylinderBetween(p0, p1, 0.032, 0.032, 6, false, false)
	}
	bs.starEmit.AddSphere([3]float64{0, sunY + archR*0.82 + 0.08, 0}, 0.08, 0.08, 0.08, 5, 8)

	// 5 concentric tilted orbital rings and sculptural planets.
	type plntOrbit struct {
		rFrac    float64
		tiltX    float64
		tiltZ    float64
		planetR  float64
		kind     int // 0=accent, 1=earth+moon, 2=mars, 3=saturn+rings, 4=ice-giant
		angleOff float64
	}
	orbits := []plntOrbit{
		{0.34, 0.08, -0.06, 0.075, 0, rng.RangeF(0, 2*math.Pi)},
		{0.48, -0.06, 0.08, 0.115, 1, rng.RangeF(0, 2*math.Pi)},
		{0.62, 0.10, 0.05, 0.095, 2, rng.RangeF(0, 2*math.Pi)},
		{0.78, -0.12, -0.08, 0.175, 3, rng.RangeF(0, 2*math.Pi)},
		{0.92, 0.07, -0.11, 0.130, 4, rng.RangeF(0, 2*math.Pi)},
	}

	for _, orb := range orbits {
		r := maxR * orb.rFrac
		bs.aluminum.AddTorus([3]float64{0, sunY, 0}, r, 0.014, 28, 6, orb.tiltX, 0, orb.tiltZ)

		localPos := [3]float64{r * math.Cos(orb.angleOff), 0, r * math.Sin(orb.angleOff)}
		worldPos := plntVecAdd([3]float64{0, sunY, 0}, plntRotEuler(localPos, orb.tiltX, 0, orb.tiltZ))
		// Radial brass/aluminum strut arm from central spindle to planet.
		bs.aluminum.AddCylinderBetween([3]float64{0, sunY - 0.18, 0}, worldPos, 0.014, 0.010, 6, true, true)

		switch orb.kind {
		case 0:
			bs.graphite.AddSphere(worldPos, orb.planetR, orb.planetR, orb.planetR, 6, 10)
		case 1:
			bs.upholstery.AddSphere(worldPos, orb.planetR, orb.planetR, orb.planetR, 8, 12)
			moonPos := plntVecAdd(worldPos, [3]float64{orb.planetR * 1.9, orb.planetR * 0.4, 0})
			bs.aluminum.AddCylinderBetween(worldPos, moonPos, 0.008, 0.008, 5, true, true)
			bs.ceramic.AddSphere(moonPos, orb.planetR*0.32, orb.planetR*0.32, orb.planetR*0.32, 5, 8)
		case 2:
			bs.accent.AddSphere(worldPos, orb.planetR, orb.planetR, orb.planetR, 7, 10)
		case 3:
			// Ringed Saturn planet with concentric tilted rings.
			bs.goldFoil.AddSphere(worldPos, orb.planetR, orb.planetR*0.92, orb.planetR, 8, 14)
			bs.ceramic.AddTorus(worldPos, orb.planetR*1.68, orb.planetR*0.14, 22, 6, 0.42, 0.2, 0.15)
			bs.aluminum.AddTorus(worldPos, orb.planetR*2.02, orb.planetR*0.09, 22, 6, 0.42, 0.2, 0.15)
		case 4:
			bs.glass.AddSphere(worldPos, orb.planetR, orb.planetR, orb.planetR, 8, 12)
			bs.starEmit.AddTorus(worldPos, orb.planetR*1.25, 0.012, 18, 6, 0.2, 0, 0.3)
		}
	}
}

// -----------------------------------------------------------------------------
// 8. space-exhibit: complete curated space-museum hall vignette combining
//    star projector, lunar lander, planet mobile, mission desk, and dome seating
// -----------------------------------------------------------------------------

func plntBuildSpaceExhibit(bs *plntBuilderSet, w, d, h float64, rng *plntRNG) {
	hw := w * 0.5
	hd := d * 0.5
	floorH := 0.20

	// Museum gallery floor plinth with glowing concentric celestial floor rings.
	bs.concrete.AddBox(-hw, 0, -hd, hw, floorH, hd)
	bs.statusEmit.AddTorus([3]float64{0, floorH + 0.01, 0}, min(hw, hd)*0.42, 0.02, 32, 6, 0, 0, 0)
	bs.aluminum.AddTorus([3]float64{0, floorH + 0.01, 0}, min(hw, hd)*0.72, 0.025, 36, 6, 0, 0, 0)

	// Curved rear planetarium dome cyclorama wall with acoustic ribs & glowing star nodes.
	backZ := -hd + 0.35
	wallSegs := 14
	for i := range wallSegs {
		t0 := float64(i) / float64(wallSegs)
		t1 := float64(i+1) / float64(wallSegs)
		x0 := -hw + 0.20 + (w-0.40)*t0
		x1 := -hw + 0.20 + (w-0.40)*t1
		z0 := backZ + 0.65*math.Sin(math.Pi*t0)
		z1 := backZ + 0.65*math.Sin(math.Pi*t1)
		// Slightly inward-curving dome cyclorama wall panel.
		bs.graphite.AddQuad(
			[3]float64{x0, floorH, z0},
			[3]float64{x1, floorH, z1},
			[3]float64{x1, h - 0.18, z1 + 0.45},
			[3]float64{x0, h - 0.18, z0 + 0.45},
			0.4,
		)
		bs.ceramic.AddQuad(
			[3]float64{x1, floorH, z1 - 0.16},
			[3]float64{x0, floorH, z0 - 0.16},
			[3]float64{x0, h - 0.18, z0 + 0.28},
			[3]float64{x1, h - 0.18, z1 + 0.28},
			0.4,
		)
		// Vertical acoustic aluminum rib every 2nd segment.
		if i%2 == 0 {
			bs.aluminum.AddBeamBetween([3]float64{x0, floorH, z0 + 0.04}, [3]float64{x0, h - 0.18, z0 + 0.48}, 0.10, 0.12)
		}
		// Embedded glowing constellation star nodes on cyclorama wall.
		sy := floorH + h*0.35 + rng.RangeF(0, h*0.48)
		sx := 0.5 * (x0 + x1)
		sz := 0.5*(z0+z1) + 0.25*(sy/h)*0.45 + 0.08
		bs.starEmit.AddSphere([3]float64{sx, sy, sz}, 0.05, 0.05, 0.05, 4, 6)
	}
	// Overhead cyclorama light cove beam.
	bs.ceramic.AddBox(-hw+0.15, h-0.22, backZ-0.10, hw-0.15, h, backZ+1.35)
	bs.starEmit.AddBox(-hw+0.60, h-0.25, backZ+0.78, hw-0.60, h-0.20, backZ+0.92)

	// 1. Centerpiece star projector on raised central dais.
	var proj plntBuilderSet
	plntBuildStarProjector(&proj, 2.4, 2.4, 3.2, rng)
	plntAppendSet(bs, &proj, [3]float64{0, floorH, -0.35}, 0, 0.15, 0, 0.92)

	// 2. Lunar lander display in rear-left museum alcove.
	var lander plntBuilderSet
	plntBuildLunarLander(&lander, 4.6, 4.6, 4.2, rng)
	plntAppendSet(bs, &lander, [3]float64{-hw * 0.54, floorH, -hd * 0.34}, 0, 0.42, 0, 0.72)

	// 3. Planet mobile orbital sculpture in rear-right zone.
	var mobile plntBuilderSet
	plntBuildPlanetMobile(&mobile, 4.4, 4.4, 4.2, rng)
	plntAppendSet(bs, &mobile, [3]float64{hw * 0.54, floorH, -hd * 0.30}, 0, -0.30, 0, 0.76)

	// 4. Mission-control flight-director desk in front-left interactive zone.
	var desk plntBuilderSet
	plntBuildMissionDesk(&desk, 4.2, 2.0, 1.48, rng)
	plntAppendSet(bs, &desk, [3]float64{-hw * 0.44, floorH, hd * 0.44}, 0, 0.32, 0, 0.85)

	// 5. Curved planetarium dome seating row in front-right viewing zone.
	var seating plntBuilderSet
	plntBuildDomeSeating(&seating, 6.4, 3.8, 1.35, rng)
	plntAppendSet(bs, &seating, [3]float64{hw * 0.34, floorH, hd * 0.48}, 0, -0.26, 0, 0.76)

	// Exhibit information plaque stanchions flanking the central dais.
	for _, side := range []float64{-1, 1} {
		px := side * 2.15
		pz := 1.55
		bs.aluminum.AddCylinder(px, floorH, pz, 0.14, 0.12, 0.06, 10, true, true)
		bs.aluminum.AddCylinder(px, floorH+0.06, pz, 0.03, 0.025, 0.98, 8, true, true)
		bs.graphite.AddOrientedBox([3]float64{px, floorH + 1.06, pz}, [3]float64{0.56, 0.34, 0.05}, -0.58, 0, 0)
		bs.crtEmit.AddOrientedBox([3]float64{px, floorH + 1.08, pz + 0.025}, [3]float64{0.46, 0.24, 0.02}, -0.58, 0, 0)
	}
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with observatory / hall lighting
// -----------------------------------------------------------------------------

// BuildPlanetariumSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// planetarium or space-museum GLB asset under style-matched observatory lighting.
func BuildPlanetariumSceneDoc(glbRelPath string, report PlanetariumReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(3.6, radius*2.45)

	az := 0.52
	el := 0.26
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.3, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := plntLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := plntResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = plntResolveStyle(DefaultPlanetariumStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillInt
	expVal := float32(1.04)
	fogMaxOp := float32(0.45)

	modelID := "planetarium_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    plntRoundF32(camX),
			Y:    plntRoundF32(camY),
			PosZ: plntRoundF32(camZ),
			RotX: plntRoundF32(camPitch),
			RotY: plntRoundF32(camYaw),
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
			X:    plntRoundF32(cx - dist*0.72),
			Y:    plntRoundF32(cy + dist*1.12),
			PosZ: plntRoundF32(cz + dist*0.62),
			RotX: -0.62,
			RotY: -0.70,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "dome_fill",
			Name: "Dome Accent Fill",
			X:    plntRoundF32(cx + spanX*0.80),
			Y:    plntRoundF32(max(2.2, spanY*0.88)),
			PosZ: plntRoundF32(cz - spanZ*0.60),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     plntRoundF32(max(16.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Planetarium " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Planetarium - " + report.Type,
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

// BuildPlanetariumSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated planetarium asset.
func BuildPlanetariumSceneYAML(glbRelPath string, report PlanetariumReport) ([]byte, error) {
	doc := BuildPlanetariumSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate planetarium scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode planetarium scene: %w", err)
	}
	return raw, nil
}

func plntLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(plntClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func plntRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
