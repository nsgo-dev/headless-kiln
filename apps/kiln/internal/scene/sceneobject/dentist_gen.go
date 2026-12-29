package sceneobject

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

// Supported procedural dental clinic and operatory prop presets for BuildDentist.
const (
	DentistTypeDentalChair        = "dental-chair"
	DentistTypeInstrumentDelivery = "instrument-delivery"
	DentistTypeOverheadLamp       = "overhead-lamp"
	DentistTypeSterilizerCabinet  = "sterilizer-cabinet"
	DentistTypeXrayArm            = "xray-arm"
	DentistTypeDoctorStool        = "doctor-stool"
	DentistTypeRinseSinkUnit      = "rinse-sink-unit"
	DentistTypeDentalOperatory    = "dental-operatory"
)

// Supported material and lighting styles for BuildDentist.
const (
	DentistStyleModernMint  = "modern-mint"
	DentistStyleRetroCream  = "retro-cream"
	DentistStyleClinicalSky = "clinical-sky"
	DentistStyleNoirVintage = "noir-vintage"
)

// Defaults for procedural dental clinic prop generation.
const (
	DefaultDentistType  = DentistTypeDentalChair
	DefaultDentistStyle = DentistStyleModernMint
	DefaultDentistSeed  = int64(1)
)

// DentistTypes returns all 8 supported dental clinic prop presets in canonical order.
func DentistTypes() []string {
	return []string{
		DentistTypeDentalChair,
		DentistTypeInstrumentDelivery,
		DentistTypeOverheadLamp,
		DentistTypeSterilizerCabinet,
		DentistTypeXrayArm,
		DentistTypeDoctorStool,
		DentistTypeRinseSinkUnit,
		DentistTypeDentalOperatory,
	}
}

// DentistStyles returns all 4 supported dental clinic styles in canonical order.
func DentistStyles() []string {
	return []string{
		DentistStyleModernMint,
		DentistStyleRetroCream,
		DentistStyleClinicalSky,
		DentistStyleNoirVintage,
	}
}

// DentistOptions configures procedural dental clinic and operatory prop
// generation. Generated assets rest flush on y = 0 with deterministic
// geometry, clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type DentistOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// DentistReport summarizes a generated procedural dental clinic prop asset.
type DentistReport struct {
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

type dntsDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func dntsDefaultDims(preset string) (dntsDefaults, bool) {
	switch preset {
	case DentistTypeDentalChair:
		return dntsDefaults{Width: 1.05, Depth: 1.92, Height: 1.38}, true
	case DentistTypeInstrumentDelivery:
		return dntsDefaults{Width: 0.88, Depth: 0.86, Height: 1.48}, true
	case DentistTypeOverheadLamp:
		return dntsDefaults{Width: 0.82, Depth: 1.36, Height: 2.18}, true
	case DentistTypeSterilizerCabinet:
		return dntsDefaults{Width: 1.76, Depth: 0.68, Height: 2.04}, true
	case DentistTypeXrayArm:
		return dntsDefaults{Width: 0.64, Depth: 1.42, Height: 1.96}, true
	case DentistTypeDoctorStool:
		return dntsDefaults{Width: 0.62, Depth: 0.62, Height: 0.94}, true
	case DentistTypeRinseSinkUnit:
		return dntsDefaults{Width: 0.96, Depth: 0.66, Height: 1.54}, true
	case DentistTypeDentalOperatory:
		return dntsDefaults{Width: 5.20, Depth: 4.60, Height: 2.85}, true
	default:
		return dntsDefaults{}, false
	}
}

type dntsStyleSpec struct {
	vinylRGB      [3]float32
	vinylRough    float32
	enamelRGB     [3]float32
	enamelRough   float32
	chromeRGB     [3]float32
	stainlessRGB  [3]float32
	rubberRGB     [3]float32
	glassRGB      [3]float32
	chassisRGB    [3]float32
	accentRGB     [3]float32
	tileRGB       [3]float32
	lightRGB      [3]float32
	lightGain     float32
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

func dntsResolveStyle(name string) (string, dntsStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultDentistStyle
	}
	switch s {
	case DentistStyleModernMint:
		return s, dntsStyleSpec{
			vinylRGB:      [3]float32{0.34, 0.72, 0.64},
			vinylRough:    0.46,
			enamelRGB:     [3]float32{0.95, 0.97, 0.97},
			enamelRough:   0.20,
			chromeRGB:     [3]float32{0.91, 0.93, 0.95},
			stainlessRGB:  [3]float32{0.78, 0.81, 0.83},
			rubberRGB:     [3]float32{0.12, 0.14, 0.15},
			glassRGB:      [3]float32{0.84, 0.95, 0.94},
			chassisRGB:    [3]float32{0.20, 0.24, 0.26},
			accentRGB:     [3]float32{0.18, 0.66, 0.56},
			tileRGB:       [3]float32{0.88, 0.92, 0.91},
			lightRGB:      [3]float32{0.88, 0.98, 1.00},
			lightGain:     4.6,
			skyZenith:     "#233c3b",
			skyHorizon:    "#6da29c",
			skyGround:     "#253130",
			fogColor:      "#547c78",
			keyHex:        "#f5fffd",
			fillHex:       "#a4dfd4",
			ambientHex:    "#4a6864",
			keyIntensity:  2.30,
			fillIntensity: 0.98,
			ambientInt:    0.46,
			iblInt:        0.60,
			fogDensity:    0.0014,
		}, nil
	case DentistStyleRetroCream:
		return s, dntsStyleSpec{
			vinylRGB:      [3]float32{0.28, 0.56, 0.52},
			vinylRough:    0.54,
			enamelRGB:     [3]float32{0.94, 0.90, 0.80},
			enamelRough:   0.24,
			chromeRGB:     [3]float32{0.89, 0.88, 0.84},
			stainlessRGB:  [3]float32{0.77, 0.76, 0.73},
			rubberRGB:     [3]float32{0.18, 0.16, 0.15},
			glassRGB:      [3]float32{0.90, 0.92, 0.85},
			chassisRGB:    [3]float32{0.28, 0.25, 0.22},
			accentRGB:     [3]float32{0.80, 0.44, 0.24},
			tileRGB:       [3]float32{0.87, 0.83, 0.74},
			lightRGB:      [3]float32{1.00, 0.95, 0.84},
			lightGain:     4.0,
			skyZenith:     "#3a3329",
			skyHorizon:    "#94836a",
			skyGround:     "#2f2922",
			fogColor:      "#726552",
			keyHex:        "#fff6e6",
			fillHex:       "#d6c4a4",
			ambientHex:    "#605444",
			keyIntensity:  2.15,
			fillIntensity: 0.92,
			ambientInt:    0.48,
			iblInt:        0.56,
			fogDensity:    0.0017,
		}, nil
	case DentistStyleClinicalSky:
		return s, dntsStyleSpec{
			vinylRGB:      [3]float32{0.26, 0.56, 0.82},
			vinylRough:    0.44,
			enamelRGB:     [3]float32{0.94, 0.96, 0.99},
			enamelRough:   0.18,
			chromeRGB:     [3]float32{0.92, 0.94, 0.97},
			stainlessRGB:  [3]float32{0.76, 0.80, 0.86},
			rubberRGB:     [3]float32{0.11, 0.13, 0.17},
			glassRGB:      [3]float32{0.82, 0.92, 0.99},
			chassisRGB:    [3]float32{0.18, 0.23, 0.30},
			accentRGB:     [3]float32{0.16, 0.48, 0.84},
			tileRGB:       [3]float32{0.86, 0.90, 0.95},
			lightRGB:      [3]float32{0.84, 0.95, 1.00},
			lightGain:     4.8,
			skyZenith:     "#1c2d42",
			skyHorizon:    "#628cb8",
			skyGround:     "#1e2734",
			fogColor:      "#4b6b8c",
			keyHex:        "#f2f8ff",
			fillHex:       "#96c4ee",
			ambientHex:    "#445d78",
			keyIntensity:  2.35,
			fillIntensity: 1.02,
			ambientInt:    0.44,
			iblInt:        0.62,
			fogDensity:    0.0015,
		}, nil
	case DentistStyleNoirVintage:
		return s, dntsStyleSpec{
			vinylRGB:      [3]float32{0.42, 0.14, 0.15},
			vinylRough:    0.50,
			enamelRGB:     [3]float32{0.24, 0.25, 0.27},
			enamelRough:   0.26,
			chromeRGB:     [3]float32{0.84, 0.82, 0.78},
			stainlessRGB:  [3]float32{0.66, 0.67, 0.69},
			rubberRGB:     [3]float32{0.08, 0.08, 0.09},
			glassRGB:      [3]float32{0.76, 0.80, 0.78},
			chassisRGB:    [3]float32{0.12, 0.12, 0.14},
			accentRGB:     [3]float32{0.76, 0.56, 0.24},
			tileRGB:       [3]float32{0.34, 0.35, 0.37},
			lightRGB:      [3]float32{1.00, 0.88, 0.68},
			lightGain:     4.2,
			skyZenith:     "#14161a",
			skyHorizon:    "#3d4048",
			skyGround:     "#121316",
			fogColor:      "#292c32",
			keyHex:        "#ffeed4",
			fillHex:       "#788496",
			ambientHex:    "#32353c",
			keyIntensity:  2.10,
			fillIntensity: 0.82,
			ambientInt:    0.34,
			iblInt:        0.48,
			fogDensity:    0.0022,
		}, nil
	default:
		return "", dntsStyleSpec{}, fmt.Errorf("scene: unsupported dentist style %q (want one of: %s)", name, strings.Join(DentistStyles(), ", "))
	}
}

type dntsResolvedOpts struct {
	preset  string
	style   string
	palette dntsStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims dntsDefaults
	seed    int64
}

func dntsIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func dntsResolveOptions(opts DentistOptions) (dntsResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultDentistType
	}
	defs, ok := dntsDefaultDims(preset)
	if !ok {
		return dntsResolvedOpts{}, fmt.Errorf("scene: unsupported dentist type %q (want one of: %s)", opts.Type, strings.Join(DentistTypes(), ", "))
	}

	styleName, pal, err := dntsResolveStyle(opts.Style)
	if err != nil {
		return dntsResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !dntsIsPosFinite(w) {
		return dntsResolvedOpts{}, fmt.Errorf("scene: dentist width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !dntsIsPosFinite(d) {
		return dntsResolvedOpts{}, fmt.Errorf("scene: dentist depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !dntsIsPosFinite(h) {
		return dntsResolvedOpts{}, fmt.Errorf("scene: dentist height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultDentistSeed
	}

	return dntsResolvedOpts{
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

// dntsRNG is a deterministic xorshift64* PRNG for dental clinic prop generation.
type dntsRNG struct {
	state uint64
}

func dntsNewRNG(seed int64) *dntsRNG {
	s := uint64(seed) ^ 0x444e545344454e54
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &dntsRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *dntsRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *dntsRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *dntsRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// dntsMeshBuilder accumulates geometry for one PBR material slot.
type dntsMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type dntsBuilderSet struct {
	vinyl     dntsMeshBuilder
	enamel    dntsMeshBuilder
	chrome    dntsMeshBuilder
	stainless dntsMeshBuilder
	rubber    dntsMeshBuilder
	glass     dntsMeshBuilder
	chassis   dntsMeshBuilder
	accent    dntsMeshBuilder
	tile      dntsMeshBuilder
	light     dntsMeshBuilder
}

func (bs *dntsBuilderSet) AllBuilders() []*dntsMeshBuilder {
	return []*dntsMeshBuilder{
		&bs.vinyl,
		&bs.enamel,
		&bs.chrome,
		&bs.stainless,
		&bs.rubber,
		&bs.glass,
		&bs.chassis,
		&bs.accent,
		&bs.tile,
		&bs.light,
	}
}

func dntsClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func dntsVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func dntsVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func dntsVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func dntsVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func dntsVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func dntsVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func dntsVecNorm(a [3]float64) [3]float64 {
	l := dntsVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func dntsToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func dntsRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func dntsPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *dntsMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := dntsVecSub(c, a)
	ad := dntsVecSub(e, a)
	cr := dntsVecCross(ab, ad)
	if dntsVecLen(cr) < 1e-12 {
		cr = dntsVecCross(dntsVecSub(d, c), dntsVecSub(e, c))
		if dntsVecLen(cr) < 1e-12 {
			return
		}
	}
	n := dntsVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := dntsToVec3(n)
	b.Pos = append(b.Pos, dntsToVec3(a), dntsToVec3(c), dntsToVec3(d), dntsToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		dntsPlanarUV(a, n, uvScale),
		dntsPlanarUV(c, n, uvScale),
		dntsPlanarUV(d, n, uvScale),
		dntsPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *dntsMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *dntsMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return dntsVecAdd(center, dntsRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *dntsMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	if h < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	y1 := y0 + h
	slope := (rBot - rTop) / h

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		pb0 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		pb1 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		pt1 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		pt0 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}

		n0 := dntsVecNorm([3]float64{c0, slope, s0})
		n1 := dntsVecNorm([3]float64{c1, slope, s1})

		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		v0 := float32(0)
		v1 := float32(h)

		base := uint32(len(b.Pos))
		b.Pos = append(b.Pos, dntsToVec3(pb0), dntsToVec3(pt0), dntsToVec3(pt1), dntsToVec3(pb1))
		b.Nrm = append(b.Nrm, dntsToVec3(n0), dntsToVec3(n0), dntsToVec3(n1), dntsToVec3(n1))
		b.Uv = append(b.Uv,
			math3d.Vec2{X: u0, Y: v0},
			math3d.Vec2{X: u0, Y: v1},
			math3d.Vec2{X: u1, Y: v1},
			math3d.Vec2{X: u1, Y: v0},
		)
		b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
	}

	if capTop && rTop > 1e-6 {
		centerIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)})
		b.Nrm = append(b.Nrm, math3d.Vec3{X: 0, Y: 1, Z: 0})
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx + rTop*c), Y: float32(y1), Z: float32(cz + rTop*s)})
			b.Nrm = append(b.Nrm, math3d.Vec3{X: 0, Y: 1, Z: 0})
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(next), ringStart+uint32(i))
		}
	}

	if capBot && rBot > 1e-6 {
		centerIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)})
		b.Nrm = append(b.Nrm, math3d.Vec3{X: 0, Y: -1, Z: 0})
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx + rBot*c), Y: float32(y0), Z: float32(cz + rBot*s)})
			b.Nrm = append(b.Nrm, math3d.Vec3{X: 0, Y: -1, Z: 0})
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(i), ringStart+uint32(next))
		}
	}
}

func (b *dntsMeshBuilder) AddCylinderBetween(a, c [3]float64, rA, rC float64, segs int, capA, capC bool) {
	dir := dntsVecSub(c, a)
	length := dntsVecLen(dir)
	if length < 1e-6 || (rA < 1e-6 && rC < 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	axis := dntsVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dntsVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	u := dntsVecNorm(dntsVecCross(axis, ref))
	v := dntsVecNorm(dntsVecCross(axis, u))
	slope := (rA - rC) / length

	ptAt := func(origin [3]float64, rad, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return dntsVecAdd(origin, dntsVecAdd(dntsVecScale(u, rad*ca), dntsVecScale(v, rad*sa)))
	}
	nrmAt := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := dntsVecAdd(dntsVecScale(u, ca), dntsVecScale(v, sa))
		return dntsVecNorm(dntsVecAdd(radial, dntsVecScale(axis, slope)))
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		p00 := ptAt(a, rA, a0)
		p10 := ptAt(a, rA, a1)
		p11 := ptAt(c, rC, a1)
		p01 := ptAt(c, rC, a0)
		n0 := nrmAt(a0)
		n1 := nrmAt(a1)
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		base := uint32(len(b.Pos))
		b.Pos = append(b.Pos, dntsToVec3(p00), dntsToVec3(p10), dntsToVec3(p11), dntsToVec3(p01))
		b.Nrm = append(b.Nrm, dntsToVec3(n0), dntsToVec3(n1), dntsToVec3(n1), dntsToVec3(n0))
		b.Uv = append(b.Uv,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: float32(length)},
			math3d.Vec2{X: u0, Y: float32(length)},
		)
		b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
	}

	if capC && rC > 1e-6 {
		centerIdx := uint32(len(b.Pos))
		nv := dntsToVec3(axis)
		b.Pos = append(b.Pos, dntsToVec3(c))
		b.Nrm = append(b.Nrm, nv)
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			b.Pos = append(b.Pos, dntsToVec3(ptAt(c, rC, ang)))
			b.Nrm = append(b.Nrm, nv)
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(i), ringStart+uint32(next))
		}
	}

	if capA && rA > 1e-6 {
		centerIdx := uint32(len(b.Pos))
		nv := dntsToVec3(dntsVecScale(axis, -1))
		b.Pos = append(b.Pos, dntsToVec3(a))
		b.Nrm = append(b.Nrm, nv)
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			b.Pos = append(b.Pos, dntsToVec3(ptAt(a, rA, ang)))
			b.Nrm = append(b.Nrm, nv)
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(next), ringStart+uint32(i))
		}
	}
}

func (b *dntsMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, rings, segs int) {
	if rx < 1e-6 || ry < 1e-6 || rz < 1e-6 {
		return
	}
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	base := uint32(len(b.Pos))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := math.Pi * v
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := 2.0 * math.Pi * u
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			p := [3]float64{center[0] + rx*nx, center[1] + ry*ny, center[2] + rz*nz}
			n := dntsVecNorm([3]float64{nx / rx, ny / ry, nz / rz})
			b.Pos = append(b.Pos, dntsToVec3(p))
			b.Nrm = append(b.Nrm, dntsToVec3(n))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			i0 := base + uint32(r)*stride + uint32(s)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			if r > 0 {
				b.Idx = append(b.Idx, i0, i1, i2)
			}
			if r < rings-1 {
				b.Idx = append(b.Idx, i1, i3, i2)
			}
		}
	}
}

func (b *dntsMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorR < 1e-6 || minorR < 1e-6 {
		return
	}
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 5 {
		minorSegs = 5
	}
	base := uint32(len(b.Pos))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := 2.0 * math.Pi * u
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := 2.0 * math.Pi * v
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			lp := [3]float64{r * ct, minorR * sp, r * st}
			ln := [3]float64{cp * ct, sp, cp * st}
			p := dntsVecAdd(center, dntsRotEuler(lp, rx, ry, rz))
			n := dntsVecNorm(dntsRotEuler(ln, rx, ry, rz))
			b.Pos = append(b.Pos, dntsToVec3(p))
			b.Nrm = append(b.Nrm, dntsToVec3(n))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(u * 2.0), Y: float32(v)})
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			b.Idx = append(b.Idx, i0, i2, i1, i1, i2, i3)
		}
	}
}

// addCoiledHose sweeps a smooth helical rubber air-hose between two anchor points
// with a natural gravity sag and tight coil turns.
func (b *dntsMeshBuilder) addCoiledHose(a, c [3]float64, sag, coilR, tubeR float64, turns, steps int) {
	if steps < 8 {
		steps = 8
	}
	pts := make([][3]float64, steps+1)
	dir := dntsVecSub(c, a)
	horiz := [3]float64{dir[0], 0, dir[2]}
	if dntsVecLen(horiz) < 1e-6 {
		horiz = [3]float64{1, 0, 0}
	}
	side := dntsVecNorm(dntsVecCross(horiz, [3]float64{0, 1, 0}))
	up := [3]float64{0, 1, 0}

	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		base := [3]float64{
			a[0] + dir[0]*t,
			a[1] + dir[1]*t - sag*4.0*t*(1.0-t),
			a[2] + dir[2]*t,
		}
		env := math.Sin(math.Pi * t)
		ang := 2.0 * math.Pi * float64(turns) * t
		off := dntsVecAdd(
			dntsVecScale(side, coilR*env*math.Cos(ang)),
			dntsVecScale(up, coilR*env*math.Sin(ang)),
		)
		pts[i] = dntsVecAdd(base, off)
	}
	for i := 0; i < steps; i++ {
		b.AddCylinderBetween(pts[i], pts[i+1], tubeR, tubeR, 7, i == 0, i == steps-1)
	}
}

func (b *dntsMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	if len(b.Pos) == 0 {
		return
	}
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	needNorm := math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
		if needNorm {
			n := dntsVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = dntsToVec3(n)
		}
	}
}

func (b *dntsMeshBuilder) InternalAppendFrom(src *dntsMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := dntsVecAdd(offset, dntsRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := dntsVecNorm(dntsRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, dntsToVec3(pr))
		b.Nrm = append(b.Nrm, dntsToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func dntsAppendSet(dst, src *dntsBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func dntsSetBoundsY(bs *dntsBuilderSet) (float64, float64) {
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

// dntsAddCaster adds a dark rubber dual-wheel swivel caster with chrome stem at ground y = 0.
func dntsAddCaster(bs *dntsBuilderSet, x, z, wheelR float64) {
	bs.rubber.AddCylinderBetween(
		[3]float64{x - 0.015, wheelR, z},
		[3]float64{x + 0.015, wheelR, z},
		wheelR, wheelR, 14, true, true,
	)
	bs.chrome.AddCylinder(x, wheelR*1.55, z, 0.011, 0.013, wheelR*0.75, 10, true, true)
	bs.chassis.AddBox(x-0.020, wheelR*0.9, z-0.014, x-0.015, wheelR*1.75, z+0.014)
	bs.chassis.AddBox(x+0.015, wheelR*0.9, z-0.014, x+0.020, wheelR*1.75, z+0.014)
}

// dntsAddHandpiece adds a realistic dental handpiece (drill/syringe/scaler) with chrome body & accent ring.
func dntsAddHandpiece(bs *dntsBuilderSet, base, tip [3]float64, rBase, rTip float64) {
	dir := dntsVecSub(tip, base)
	l := dntsVecLen(dir)
	if l < 1e-5 {
		return
	}
	u := dntsVecScale(dir, 1.0/l)
	collar := dntsVecAdd(base, dntsVecScale(u, l*0.18))
	gripEnd := dntsVecAdd(base, dntsVecScale(u, l*0.78))
	bs.chassis.AddCylinderBetween(base, collar, rBase*1.05, rBase, 10, true, true)
	bs.chrome.AddCylinderBetween(collar, gripEnd, rBase, rTip*1.25, 12, true, true)
	bs.accent.AddCylinderBetween(
		dntsVecAdd(base, dntsVecScale(u, l*0.24)),
		dntsVecAdd(base, dntsVecScale(u, l*0.32)),
		rBase*1.06, rBase*1.06, 10, true, true,
	)
	bs.stainless.AddCylinderBetween(gripEnd, tip, rTip*1.15, rTip*0.65, 10, true, true)
}

// BuildDentist generates a procedural dental clinic or operatory prop asset
// according to opts.
func BuildDentist(opts DentistOptions) (*scenemodel.Built, DentistReport, error) {
	norm, err := dntsResolveOptions(opts)
	if err != nil {
		return nil, DentistReport{}, err
	}

	rng := dntsNewRNG(norm.seed)
	var bs dntsBuilderSet

	switch norm.preset {
	case DentistTypeDentalChair:
		dntsBuildDentalChair(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DentistTypeInstrumentDelivery:
		dntsBuildInstrumentDelivery(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DentistTypeOverheadLamp:
		dntsBuildOverheadLamp(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DentistTypeSterilizerCabinet:
		dntsBuildSterilizerCabinet(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DentistTypeXrayArm:
		dntsBuildXrayArm(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DentistTypeDoctorStool:
		dntsBuildDoctorStool(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DentistTypeRinseSinkUnit:
		dntsBuildRinseSinkUnit(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DentistTypeDentalOperatory:
		dntsBuildDentalOperatory(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := dntsSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type dntsSlot struct {
		name         string
		builder      *dntsMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []dntsSlot{
		{
			name:      "clinical_vinyl",
			builder:   &bs.vinyl,
			color:     math3d.Vec4{X: pal.vinylRGB[0], Y: pal.vinylRGB[1], Z: pal.vinylRGB[2], W: 1.0},
			roughness: pal.vinylRough,
			metallic:  0.02,
		},
		{
			name:      "enamel_steel",
			builder:   &bs.enamel,
			color:     math3d.Vec4{X: pal.enamelRGB[0], Y: pal.enamelRGB[1], Z: pal.enamelRGB[2], W: 1.0},
			roughness: pal.enamelRough,
			metallic:  0.14,
		},
		{
			name:      "polished_chrome",
			builder:   &bs.chrome,
			color:     math3d.Vec4{X: pal.chromeRGB[0], Y: pal.chromeRGB[1], Z: pal.chromeRGB[2], W: 1.0},
			roughness: 0.11,
			metallic:  0.97,
		},
		{
			name:      "brushed_stainless",
			builder:   &bs.stainless,
			color:     math3d.Vec4{X: pal.stainlessRGB[0], Y: pal.stainlessRGB[1], Z: pal.stainlessRGB[2], W: 1.0},
			roughness: 0.27,
			metallic:  0.91,
		},
		{
			name:      "rubber_tubing",
			builder:   &bs.rubber,
			color:     math3d.Vec4{X: pal.rubberRGB[0], Y: pal.rubberRGB[1], Z: pal.rubberRGB[2], W: 1.0},
			roughness: 0.82,
			metallic:  0.02,
		},
		{
			name:         "frosted_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.42},
			roughness:    0.18,
			metallic:     0.04,
			transmission: 0.72,
			ior:          1.50,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "dark_chassis",
			builder:   &bs.chassis,
			color:     math3d.Vec4{X: pal.chassisRGB[0], Y: pal.chassisRGB[1], Z: pal.chassisRGB[2], W: 1.0},
			roughness: 0.38,
			metallic:  0.48,
		},
		{
			name:      "clinic_accent",
			builder:   &bs.accent,
			color:     math3d.Vec4{X: pal.accentRGB[0], Y: pal.accentRGB[1], Z: pal.accentRGB[2], W: 1.0},
			roughness: 0.40,
			metallic:  0.06,
		},
		{
			name:      "floor_tile",
			builder:   &bs.tile,
			color:     math3d.Vec4{X: pal.tileRGB[0], Y: pal.tileRGB[1], Z: pal.tileRGB[2], W: 1.0},
			roughness: 0.48,
			metallic:  0.02,
		},
		{
			name:      "dental_light",
			builder:   &bs.light,
			color:     math3d.Vec4{X: pal.lightRGB[0], Y: pal.lightRGB[1], Z: pal.lightRGB[2], W: 1.0},
			roughness: 0.09,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.lightRGB[0] * pal.lightGain,
				Y: pal.lightRGB[1] * pal.lightGain,
				Z: pal.lightRGB[2] * pal.lightGain,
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
			return nil, DentistReport{}, fmt.Errorf("scene: dentist %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, DentistReport{}, fmt.Errorf("scene: dentist %q produced no geometry", norm.preset)
	}

	nodeName := "dentist_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, DentistReport{}, err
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

	report := DentistReport{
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
// 1. dental-chair: Articulated electro-hydraulic dental patient chair with
//    heavy enameled steel base, pantograph lift arm, contoured clinical vinyl
//    cushion, reclined backrest, double-joint headrest, folding armrests, and
//    foot rheostat pedal with coiled dark rubber air hose.
// -----------------------------------------------------------------------------

func dntsBuildDentalChair(bs *dntsBuilderSet, w, d, h float64, rng *dntsRNG) {
	recline := rng.RangeF(0.46, 0.56) // backrest tilt from vertical (radians)

	// Heavy contoured steel floor base plate with rubber perimeter bumper.
	bs.rubber.AddBox(-0.32, 0.0, -0.58, 0.32, 0.018, 0.44)
	bs.enamel.AddBox(-0.30, 0.018, -0.56, 0.30, 0.082, 0.42)
	bs.chassis.AddBox(-0.26, 0.082, -0.50, 0.26, 0.105, 0.34)
	// Base utility junction box and LED power status indicator.
	bs.enamel.AddBox(-0.22, 0.02, -0.68, 0.22, 0.15, -0.54)
	bs.light.AddBox(-0.08, 0.145, -0.66, 0.08, 0.156, -0.62)

	// Pantograph hydraulic lift column & pleated rubber bellows boot.
	bs.chassis.AddOrientedBox([3]float64{0, 0.31, -0.18}, [3]float64{0.24, 0.44, 0.20}, 0.28, 0, 0)
	bs.chrome.AddCylinderBetween([3]float64{-0.07, 0.11, -0.30}, [3]float64{-0.07, 0.48, -0.02}, 0.026, 0.026, 12, true, true)
	bs.chrome.AddCylinderBetween([3]float64{0.07, 0.11, -0.30}, [3]float64{0.07, 0.48, -0.02}, 0.026, 0.026, 12, true, true)
	for i := range 5 {
		by := 0.13 + float64(i)*0.055
		bs.rubber.AddTorus([3]float64{0, by, -0.22 + float64(i)*0.025}, 0.09, 0.018, 16, 8, 0.24, 0, 0)
	}

	// Under-seat enameled steel saddle & pivot yoke.
	seatY := 0.54
	bs.enamel.AddBox(-0.26, seatY-0.08, -0.22, 0.26, seatY, 0.30)
	bs.chassis.AddCylinderBetween([3]float64{-0.28, seatY - 0.02, -0.16}, [3]float64{0.28, seatY - 0.02, -0.16}, 0.032, 0.032, 12, true, true)

	// Contoured clinical vinyl seat cushion with side bolsters.
	bs.vinyl.AddBox(-0.27, seatY, -0.18, 0.27, seatY+0.11, 0.34)
	bs.vinyl.AddSphere([3]float64{-0.24, seatY + 0.07, 0.08}, 0.075, 0.06, 0.26, 8, 12)
	bs.vinyl.AddSphere([3]float64{0.24, seatY + 0.07, 0.08}, 0.075, 0.06, 0.26, 8, 12)

	// Articulated leg rest & calf support panel sloping toward +Z.
	bs.enamel.AddOrientedBox([3]float64{0, seatY - 0.06, 0.56}, [3]float64{0.46, 0.045, 0.48}, 0.32, 0, 0)
	bs.vinyl.AddOrientedBox([3]float64{0, seatY - 0.01, 0.57}, [3]float64{0.48, 0.085, 0.48}, 0.32, 0, 0)
	// Foot toe-guard scuff pad in dark rubber.
	bs.rubber.AddOrientedBox([3]float64{0, seatY - 0.14, 0.86}, [3]float64{0.42, 0.055, 0.24}, 0.36, 0, 0)

	// Reclined enameled shell backrest + tapered clinical vinyl lumbar/shoulder cushion.
	backLen := 0.68
	backMidY := seatY + 0.08 + math.Cos(recline)*backLen*0.5
	backMidZ := -0.18 - math.Sin(recline)*backLen*0.5
	bs.enamel.AddOrientedBox([3]float64{0, backMidY - 0.03, backMidZ - 0.035}, [3]float64{0.46, backLen, 0.045}, -recline, 0, 0)
	bs.vinyl.AddOrientedBox([3]float64{0, backMidY, backMidZ + 0.015}, [3]float64{0.48, backLen * 0.96, 0.095}, -recline, 0, 0)
	// Lumbar bolster roll.
	bs.vinyl.AddCylinderBetween(
		[3]float64{-0.22, seatY + 0.18, -0.22},
		[3]float64{0.22, seatY + 0.18, -0.22},
		0.055, 0.055, 14, true, true,
	)

	// Double-articulated chrome headrest stem & contoured patient headrest pillow.
	topBackY := seatY + 0.08 + math.Cos(recline)*backLen
	topBackZ := -0.18 - math.Sin(recline)*backLen
	headY := min(h-0.09, topBackY+0.14)
	headZ := topBackZ - 0.10
	bs.chrome.AddCylinderBetween([3]float64{0, topBackY - 0.02, topBackZ}, [3]float64{0, headY - 0.03, headZ + 0.02}, 0.018, 0.018, 12, true, true)
	bs.chassis.AddSphere([3]float64{0, headY - 0.03, headZ + 0.02}, 0.028, 0.028, 0.028, 8, 10)
	bs.enamel.AddOrientedBox([3]float64{0, headY, headZ - 0.02}, [3]float64{0.24, 0.16, 0.035}, -recline*0.7, 0, 0)
	bs.vinyl.AddSphere([3]float64{0, headY + 0.015, headZ + 0.02}, 0.135, 0.085, 0.065, 10, 14)

	// Pair of sculpted folding armrests (enameled arms + vinyl pads).
	for _, sign := range []float64{-1, 1} {
		ax := sign * 0.34
		bs.chrome.AddCylinderBetween([3]float64{sign * 0.25, seatY + 0.04, -0.10}, [3]float64{ax, seatY + 0.16, -0.06}, 0.018, 0.018, 10, true, true)
		bs.enamel.AddBox(ax-0.032, seatY+0.14, -0.10, ax+0.032, seatY+0.18, 0.34)
		bs.vinyl.AddBox(ax-0.042, seatY+0.18, -0.08, ax+0.042, seatY+0.23, 0.36)
	}

	// Side mounting bracket for delivery arm / assistant console + accent badge.
	bs.chrome.AddCylinderBetween([3]float64{0.26, seatY - 0.02, 0.04}, [3]float64{0.44, seatY - 0.02, 0.04}, 0.024, 0.024, 12, true, true)
	bs.enamel.AddCylinder(0.44, seatY-0.06, 0.04, 0.048, 0.048, 0.10, 14, true, true)
	bs.accent.AddBox(-0.22, 0.09, 0.39, 0.22, 0.115, 0.425)

	// Circular dental foot-control rheostat pedal on the floor beside the chair + coiled hose.
	pedalX := -min(w*0.44, 0.44)
	pedalZ := -0.34
	bs.rubber.AddCylinder(pedalX, 0.0, pedalZ, 0.105, 0.098, 0.026, 18, true, true)
	bs.chrome.AddCylinder(pedalX, 0.026, pedalZ, 0.088, 0.082, 0.022, 18, true, true)
	bs.chassis.AddCylinder(pedalX, 0.048, pedalZ, 0.038, 0.032, 0.034, 14, true, true)
	bs.chrome.AddTorus([3]float64{pedalX, 0.068, pedalZ}, 0.068, 0.008, 16, 6, 0, 0, 0)
	bs.rubber.addCoiledHose(
		[3]float64{pedalX + 0.07, 0.03, pedalZ - 0.04},
		[3]float64{-0.18, 0.08, -0.58},
		0.03, 0.016, 0.007, 7, 24,
	)

	// Reference outer span trim so dimensions closely match w, d, h.
	_ = d
}

// -----------------------------------------------------------------------------
// 2. instrument-delivery: Mobile dental instrument delivery cart with 5-caster
//    chrome base, pantograph column, enameled control head, 4 handpieces on
//    coiled dark rubber air hoses, stainless tray, pressure gauge & glowing
//    intraoral monitor.
// -----------------------------------------------------------------------------

func dntsBuildInstrumentDelivery(bs *dntsBuilderSet, w, d, h float64, rng *dntsRNG) {
	wheelR := 0.034
	hubY := wheelR*2.0 + 0.02

	// 5-star polished chrome caster base with dark rubber dual casters.
	bs.chrome.AddCylinder(0, hubY-0.02, 0, 0.065, 0.055, 0.07, 16, true, true)
	armR := min(w, d) * 0.42
	for i := range 5 {
		ang := 2.0*math.Pi*float64(i)/5.0 + 0.3
		cx := armR * math.Cos(ang)
		cz := armR * math.Sin(ang)
		bs.chrome.AddCylinderBetween([3]float64{0, hubY + 0.02, 0}, [3]float64{cx, hubY, cz}, 0.020, 0.016, 10, true, true)
		dntsAddCaster(bs, cx, cz, wheelR)
	}

	// Vertical enameled steel telescoping column + utility air-supply manifold.
	colTop := 0.86
	bs.enamel.AddCylinder(0, hubY+0.04, 0, 0.048, 0.042, colTop-hubY-0.04, 16, true, true)
	bs.chrome.AddCylinder(0, colTop-0.04, 0, 0.028, 0.028, 0.14, 14, true, true)
	// Clean-water reservoir bottle in frosted glass clipped to column.
	bs.glass.AddCylinder(-0.095, 0.46, -0.04, 0.044, 0.044, 0.22, 14, true, true)
	bs.enamel.AddCylinder(-0.095, 0.68, -0.04, 0.046, 0.040, 0.035, 14, true, true)
	bs.accent.AddBox(-0.06, 0.56, -0.055, -0.02, 0.60, -0.025)

	// Glossy enameled instrument control console head.
	headY := 0.94
	bs.enamel.AddBox(-0.28, headY, -0.22, 0.28, headY+0.12, 0.22)
	bs.chassis.AddBox(-0.24, headY+0.12, -0.18, 0.24, headY+0.135, 0.18)
	// Illuminated touch membrane keypad strip + air pressure gauge.
	bs.light.AddBox(-0.20, headY+0.132, -0.15, 0.04, headY+0.142, -0.08)
	bs.chrome.AddCylinder(0.14, headY+0.13, -0.12, 0.036, 0.036, 0.018, 16, true, true)
	bs.light.AddCylinder(0.14, headY+0.146, -0.12, 0.028, 0.028, 0.005, 16, true, true)

	// Brushed stainless steel rectangular instrument tray with raised lip.
	trayY := headY + 0.135
	bs.stainless.AddBox(-0.22, trayY, -0.04, 0.22, trayY+0.014, 0.20)
	bs.stainless.AddBox(-0.22, trayY, -0.04, 0.22, trayY+0.026, -0.028)
	bs.stainless.AddBox(-0.22, trayY, 0.188, 0.22, trayY+0.026, 0.20)
	bs.stainless.AddBox(-0.22, trayY, -0.04, -0.208, trayY+0.026, 0.20)
	bs.stainless.AddBox(0.208, trayY, -0.04, 0.22, trayY+0.026, 0.20)
	// Dental mouth mirror, explorer probe, and cotton roll cup on tray.
	bs.chrome.AddCylinderBetween([3]float64{-0.14, trayY + 0.018, 0.02}, [3]float64{0.02, trayY + 0.018, 0.05}, 0.004, 0.003, 8, true, true)
	bs.chrome.AddCylinder(0.032, trayY+0.016, 0.052, 0.014, 0.014, 0.004, 12, true, true)
	bs.stainless.AddCylinderBetween([3]float64{-0.14, trayY + 0.018, 0.10}, [3]float64{0.04, trayY + 0.018, 0.12}, 0.0035, 0.002, 8, true, true)
	bs.glass.AddCylinder(0.14, trayY+0.014, 0.09, 0.028, 0.032, 0.055, 14, true, true)
	bs.accent.AddBox(-0.18, trayY+0.014, 0.14, -0.06, trayY+0.024, 0.175)

	// 4 front-mounted handpiece holsters with handpieces & coiled dark rubber air hoses.
	for i := range 4 {
		hx := -0.18 + float64(i)*0.12
		bs.chassis.AddOrientedBox([3]float64{hx, headY + 0.05, 0.235}, [3]float64{0.042, 0.065, 0.048}, -0.30, 0, 0)
		dntsAddHandpiece(
			bs,
			[3]float64{hx, headY + 0.02, 0.24},
			[3]float64{hx, headY + 0.17, 0.29},
			0.011, 0.006,
		)
		sag := rng.RangeF(0.24, 0.34)
		bs.rubber.addCoiledHose(
			[3]float64{hx, headY + 0.01, 0.235},
			[3]float64{hx * 0.45, headY - 0.12, 0.06},
			sag, 0.014, 0.0065, 8, 24,
		)
	}

	// Articulated side monitor arm supporting a glowing cool-white intraoral display.
	monBase := [3]float64{0.24, headY + 0.06, -0.14}
	monElbow := [3]float64{0.34, headY + 0.24, -0.18}
	monCenter := [3]float64{0.24, h - 0.18, -0.16}
	bs.chrome.AddCylinderBetween(monBase, monElbow, 0.014, 0.014, 10, true, true)
	bs.chrome.AddCylinderBetween(monElbow, [3]float64{monCenter[0], monCenter[1], monCenter[2] - 0.03}, 0.013, 0.013, 10, true, true)
	bs.chassis.AddOrientedBox(monCenter, [3]float64{0.36, 0.24, 0.028}, 0.08, -0.22, 0)
	bs.light.AddOrientedBox([3]float64{monCenter[0] - 0.004, monCenter[1], monCenter[2] + 0.014}, [3]float64{0.32, 0.20, 0.008}, 0.08, -0.22, 0)
}

// -----------------------------------------------------------------------------
// 3. overhead-lamp: Articulated dental operatory overhead arm lamp on floor
//    post with dual spring-balanced pantograph arms, sculpted cowling head,
//    dual positioning handles, faceted reflector, frosted lens & emissive LEDs.
// -----------------------------------------------------------------------------

func dntsBuildOverheadLamp(bs *dntsBuilderSet, w, d, h float64, rng *dntsRNG) {
	yaw := rng.RangeF(-0.08, 0.08)

	// Weighted enameled steel floor pedestal base & vertical post column.
	postZ := -d * 0.36
	bs.rubber.AddCylinder(0, 0.0, postZ, 0.25, 0.24, 0.02, 20, true, true)
	bs.enamel.AddCylinder(0, 0.02, postZ, 0.23, 0.19, 0.08, 20, true, true)
	bs.chrome.AddCylinder(0, 0.10, postZ, 0.038, 0.035, h-0.36, 16, true, true)
	bs.enamel.AddCylinder(0, 0.10, postZ, 0.056, 0.048, 0.58, 16, true, true)

	// Upper swivel collar & spring-balanced first arm segment.
	pivot1 := [3]float64{0, h - 0.26, postZ}
	bs.chassis.AddCylinder(pivot1[0], pivot1[1]-0.04, pivot1[2], 0.052, 0.052, 0.09, 14, true, true)

	elbow := [3]float64{math.Sin(yaw) * 0.22, h - 0.04, postZ + 0.56}
	bs.enamel.AddCylinderBetween(pivot1, elbow, 0.028, 0.024, 12, true, true)
	bs.chrome.AddCylinderBetween(
		[3]float64{pivot1[0], pivot1[1] - 0.04, pivot1[2] + 0.02},
		[3]float64{elbow[0], elbow[1] - 0.04, elbow[2]},
		0.014, 0.014, 10, true, true,
	)
	bs.chassis.AddSphere(elbow, 0.036, 0.036, 0.036, 10, 12)

	// Second articulated forearm descending toward patient zone (+Z).
	wrist := [3]float64{math.Sin(yaw) * 0.30, h - 0.38, d * 0.34}
	bs.chrome.AddCylinderBetween(elbow, wrist, 0.020, 0.018, 12, true, true)
	bs.rubber.addCoiledHose(
		[3]float64{pivot1[0] + 0.04, pivot1[1] - 0.02, pivot1[2] + 0.04},
		[3]float64{elbow[0] + 0.03, elbow[1] - 0.03, elbow[2] - 0.02},
		0.05, 0.012, 0.006, 6, 18,
	)

	// U-shaped chrome gimbal yoke & curved dental operating lamp head.
	bs.chassis.AddSphere(wrist, 0.028, 0.028, 0.028, 8, 10)
	headC := [3]float64{wrist[0], wrist[1] - 0.14, wrist[2] + 0.06}
	bs.chrome.AddCylinderBetween(wrist, [3]float64{headC[0] - 0.18, headC[1], headC[2]}, 0.011, 0.011, 10, true, true)
	bs.chrome.AddCylinderBetween(wrist, [3]float64{headC[0] + 0.18, headC[1], headC[2]}, 0.011, 0.011, 10, true, true)

	// Sculpted cowling housing, dual side sterile handles, reflector & glowing LED lens.
	pitch := 0.32
	bs.enamel.AddOrientedBox(headC, [3]float64{0.34, 0.11, 0.22}, pitch, yaw, 0)
	bs.accent.AddOrientedBox([3]float64{headC[0], headC[1] + 0.058, headC[2] - 0.02}, [3]float64{0.18, 0.018, 0.12}, pitch, yaw, 0)
	// Faceted bright emissive LED core + frosted glass protective diffuser lens.
	bs.light.AddOrientedBox([3]float64{headC[0], headC[1] - 0.048, headC[2] + 0.016}, [3]float64{0.26, 0.024, 0.15}, pitch, yaw, 0)
	bs.glass.AddOrientedBox([3]float64{headC[0], headC[1] - 0.064, headC[2] + 0.022}, [3]float64{0.28, 0.010, 0.17}, pitch, yaw, 0)

	// Left & right removable autoclavable positioning handles.
	for _, sign := range []float64{-1, 1} {
		hx := headC[0] + sign*0.21
		bs.chrome.AddCylinderBetween(
			[3]float64{headC[0] + sign*0.16, headC[1] - 0.02, headC[2] + 0.02},
			[3]float64{hx, headC[1] - 0.12, headC[2] + 0.09},
			0.010, 0.012, 10, true, true,
		)
		bs.vinyl.AddCylinderBetween(
			[3]float64{hx, headC[1] - 0.11, headC[2] + 0.08},
			[3]float64{hx + sign*0.02, headC[1] - 0.21, headC[2] + 0.12},
			0.014, 0.013, 10, true, true,
		)
	}
	_ = w
}

// -----------------------------------------------------------------------------
// 4. sterilizer-cabinet: Dental sterilization & instrument cabinetry station
//    with lower drawers, countertop brushed-stainless steam autoclave,
//    ultrasonic cleaner, upper frosted-glass cabinet doors & glowing LED bar.
// -----------------------------------------------------------------------------

func dntsBuildSterilizerCabinet(bs *dntsBuilderSet, w, d, h float64, rng *dntsRNG) {
	hw := w * 0.5
	hd := d * 0.5
	counterY := 0.88

	// Recessed dark kick-plate plinth & lower enameled steel cabinet carcass.
	bs.chassis.AddBox(-hw+0.02, 0.0, -hd+0.02, hw-0.02, 0.10, hd-0.06)
	bs.enamel.AddBox(-hw, 0.10, -hd, hw, counterY-0.035, hd-0.02)

	// Three columns of lower instrument drawers with brushed stainless bar pulls.
	colW := (w - 0.08) / 3.0
	for col := range 3 {
		x0 := -hw + 0.04 + float64(col)*colW + 0.012
		x1 := x0 + colW - 0.024
		drawerHeights := []float64{0.16, 0.18, 0.20, 0.18}
		curY := 0.12
		for _, dh := range drawerHeights {
			bs.enamel.AddBox(x0, curY, hd-0.02, x1, curY+dh-0.012, hd)
			midX := 0.5 * (x0 + x1)
			pullY := curY + dh*0.58
			bs.stainless.AddCylinderBetween([3]float64{midX - 0.08, pullY, hd + 0.024}, [3]float64{midX + 0.08, pullY, hd + 0.024}, 0.008, 0.008, 10, true, true)
			bs.chrome.AddCylinderBetween([3]float64{midX - 0.07, pullY, hd}, [3]float64{midX - 0.07, pullY, hd + 0.024}, 0.006, 0.006, 8, true, true)
			bs.chrome.AddCylinderBetween([3]float64{midX + 0.07, pullY, hd}, [3]float64{midX + 0.07, pullY, hd + 0.024}, 0.006, 0.006, 8, true, true)
			curY += dh
		}
	}

	// Solid clinical countertop & rear backsplash wall panel.
	bs.tile.AddBox(-hw-0.01, counterY-0.035, -hd, hw+0.01, counterY, hd+0.02)
	bs.enamel.AddBox(-hw, counterY, -hd, hw, h-0.56, -hd+0.04)

	// Countertop brushed-stainless steam autoclave sterilizer (left bay).
	acX := -hw + 0.42
	acZ := -0.02
	bs.stainless.AddBox(acX-0.25, counterY, acZ-0.24, acX+0.25, counterY+0.38, acZ+0.20)
	bs.chassis.AddBox(acX-0.23, counterY+0.02, acZ+0.19, acX+0.23, counterY+0.36, acZ+0.215)
	// Circular autoclave chamber door with locking wheel & pressure dial.
	bs.chrome.AddCylinderBetween([3]float64{acX - 0.03, counterY + 0.19, acZ + 0.20}, [3]float64{acX - 0.03, counterY + 0.19, acZ + 0.245}, 0.125, 0.118, 20, true, true)
	bs.chassis.AddCylinderBetween([3]float64{acX - 0.03, counterY + 0.19, acZ + 0.24}, [3]float64{acX - 0.03, counterY + 0.19, acZ + 0.27}, 0.038, 0.032, 12, true, true)
	bs.accent.AddBox(acX+0.12, counterY+0.08, acZ+0.21, acX+0.20, counterY+0.16, acZ+0.225)
	// Glowing autoclave cycle status readout.
	bs.light.AddBox(acX+0.11, counterY+0.24, acZ+0.21, acX+0.21, counterY+0.31, acZ+0.228)

	// Countertop ultrasonic instrument cleaner bath (center-right) & pouch stack.
	usX := 0.24
	bs.stainless.AddBox(usX-0.16, counterY, -0.14, usX+0.16, counterY+0.20, 0.14)
	bs.chrome.AddBox(usX-0.15, counterY+0.20, -0.13, usX+0.15, counterY+0.22, 0.13)
	bs.light.AddBox(usX-0.08, counterY+0.12, 0.138, usX+0.08, counterY+0.165, 0.148)

	// Glove box dispenser & stainless sterilization cassette stack (right bay).
	gx := hw - 0.22
	bs.accent.AddBox(gx-0.11, counterY, -0.10, gx+0.11, counterY+0.09, 0.08)
	bs.enamel.AddBox(gx-0.08, counterY+0.09, -0.06, gx+0.08, counterY+0.11, 0.04)
	for i := range 3 {
		cy := counterY + 0.01 + float64(i)*0.036
		jitter := rng.RangeF(-0.008, 0.008)
		bs.stainless.AddBox(gx-0.12+jitter, cy, 0.11, gx+0.10+jitter, cy+0.028, 0.24)
	}

	// Upper wall cabinet with under-cabinet LED task light bar & frosted glass doors.
	upBot := h - 0.58
	upFront := -hd + 0.36
	bs.enamel.AddBox(-hw, upBot, -hd, hw, h, upFront-0.02)
	// Under-cabinet glowing cool-white LED work strip.
	bs.light.AddBox(-hw+0.10, upBot-0.018, -hd+0.08, hw-0.10, upBot, -hd+0.14)
	// Internal shelf & wrapped sterile packs visible behind frosted glass.
	bs.enamel.AddBox(-hw+0.04, upBot+0.26, -hd+0.04, hw-0.04, upBot+0.285, upFront-0.04)
	for i := range 4 {
		px := -hw + 0.18 + float64(i)*(w-0.36)/3.0
		bs.stainless.AddBox(px-0.09, upBot+0.03, -hd+0.10, px+0.09, upBot+0.18, upFront-0.08)
		bs.accent.AddBox(px-0.08, upBot+0.29, -hd+0.12, px+0.08, upBot+0.44, upFront-0.08)
	}
	// Three framed frosted clinical glass doors with chrome handles.
	for col := range 3 {
		x0 := -hw + 0.03 + float64(col)*colW + 0.01
		x1 := x0 + colW - 0.02
		bs.enamel.AddBox(x0, upBot+0.01, upFront-0.02, x0+0.035, h-0.01, upFront)
		bs.enamel.AddBox(x1-0.035, upBot+0.01, upFront-0.02, x1, h-0.01, upFront)
		bs.enamel.AddBox(x0, upBot+0.01, upFront-0.02, x1, upBot+0.045, upFront)
		bs.enamel.AddBox(x0, h-0.045, upFront-0.02, x1, h-0.01, upFront)
		bs.glass.AddBox(x0+0.032, upBot+0.042, upFront-0.015, x1-0.032, h-0.042, upFront-0.004)
		bs.chrome.AddCylinderBetween([3]float64{x0 + 0.06, upBot + 0.10, upFront + 0.02}, [3]float64{x0 + 0.06, upBot + 0.24, upFront + 0.02}, 0.007, 0.007, 8, true, true)
	}
}

// -----------------------------------------------------------------------------
// 5. xray-arm: Wall/post-mounted intraoral dental X-ray machine with enameled
//    control console, illuminated exposure readout, coiled hand-switch cord,
//    articulated scissor pantograph arm, gimbal yoke, tubehead & aiming cone.
// -----------------------------------------------------------------------------

func dntsBuildXrayArm(bs *dntsBuilderSet, w, d, h float64, rng *dntsRNG) {
	armYaw := rng.RangeF(-0.10, 0.10)
	backZ := -d * 0.42

	// Floor-standing mounting stanchion column + wall bracket plate.
	bs.rubber.AddBox(-0.22, 0.0, backZ-0.14, 0.22, 0.02, backZ+0.14)
	bs.enamel.AddBox(-0.18, 0.02, backZ-0.10, 0.18, h-0.16, backZ+0.06)
	bs.chassis.AddBox(-0.14, 0.08, backZ+0.06, 0.14, h-0.22, backZ+0.09)

	// Enameled X-ray control console box with glowing digital kVp/mA exposure screen.
	conY := 1.18
	bs.enamel.AddBox(-0.20, conY, backZ+0.06, 0.20, conY+0.36, backZ+0.19)
	bs.chassis.AddBox(-0.16, conY+0.14, backZ+0.185, 0.16, conY+0.32, backZ+0.205)
	bs.light.AddBox(-0.13, conY+0.19, backZ+0.20, 0.13, conY+0.29, backZ+0.212)
	bs.accent.AddCylinder(-0.10, conY+0.07, backZ+0.19, 0.018, 0.018, 0.014, 12, true, true)
	bs.accent.AddCylinder(0.10, conY+0.07, backZ+0.19, 0.018, 0.018, 0.014, 12, true, true)

	// Coiled dark rubber exposure-switch cord & handheld dead-man trigger.
	trigPos := [3]float64{0.25, conY + 0.06, backZ + 0.16}
	bs.chassis.AddBox(trigPos[0]-0.025, trigPos[1]-0.06, trigPos[2]-0.025, trigPos[0]+0.025, trigPos[1]+0.06, trigPos[2]+0.025)
	bs.accent.AddCylinder(trigPos[0], trigPos[1]+0.06, trigPos[2], 0.014, 0.014, 0.016, 10, true, true)
	bs.rubber.addCoiledHose(
		[3]float64{0.16, conY + 0.04, backZ + 0.14},
		[3]float64{trigPos[0], trigPos[1] - 0.06, trigPos[2]},
		0.18, 0.014, 0.006, 9, 24,
	)

	// Upper swivel hinge & dual-stage pantograph extension arm.
	p0 := [3]float64{0, h - 0.22, backZ + 0.12}
	bs.chrome.AddCylinder(p0[0], p0[1]-0.06, p0[2], 0.042, 0.042, 0.12, 14, true, true)

	p1 := [3]float64{math.Sin(armYaw) * 0.18, h - 0.05, backZ + 0.66}
	bs.enamel.AddCylinderBetween(p0, p1, 0.030, 0.028, 12, true, true)
	bs.chrome.AddCylinderBetween(
		[3]float64{p0[0], p0[1] - 0.05, p0[2]},
		[3]float64{p1[0], p1[1] - 0.05, p1[2]},
		0.014, 0.014, 10, true, true,
	)
	bs.chassis.AddSphere(p1, 0.042, 0.042, 0.042, 10, 12)

	p2 := [3]float64{math.Sin(armYaw) * 0.26, h - 0.44, d * 0.24}
	bs.enamel.AddCylinderBetween(p1, p2, 0.026, 0.022, 12, true, true)
	bs.chrome.AddCylinderBetween(
		[3]float64{p1[0], p1[1] - 0.045, p1[2]},
		[3]float64{p2[0], p2[1] - 0.045, p2[2]},
		0.013, 0.013, 10, true, true,
	)
	bs.chassis.AddSphere(p2, 0.034, 0.034, 0.034, 10, 12)

	// Forked gimbal yoke, cylindrical X-ray tubehead & aiming collimator cone (PID).
	headC := [3]float64{p2[0], p2[1] - 0.16, p2[2] + 0.02}
	bs.chrome.AddCylinderBetween(p2, [3]float64{headC[0] - 0.12, headC[1], headC[2]}, 0.012, 0.012, 10, true, true)
	bs.chrome.AddCylinderBetween(p2, [3]float64{headC[0] + 0.12, headC[1], headC[2]}, 0.012, 0.012, 10, true, true)

	// Cylindrical tubehead tilted downward toward patient jaw.
	rearHead := [3]float64{headC[0], headC[1] + 0.05, headC[2] - 0.10}
	frontHead := [3]float64{headC[0], headC[1] - 0.05, headC[2] + 0.12}
	bs.enamel.AddCylinderBetween(rearHead, frontHead, 0.095, 0.088, 18, true, true)
	bs.accent.AddTorus([3]float64{headC[0], headC[1], headC[2] + 0.02}, 0.094, 0.010, 18, 8, math.Pi*0.5-0.42, 0, 0)
	// Protruding dark aiming collimator cone (PID) + laser target ring.
	coneTip := [3]float64{headC[0], headC[1] - 0.16, headC[2] + 0.34}
	bs.chassis.AddCylinderBetween(frontHead, coneTip, 0.044, 0.036, 16, true, true)
	bs.light.AddTorus(coneTip, 0.034, 0.005, 16, 6, math.Pi*0.5-0.42, 0, 0)
	_ = w
}

// -----------------------------------------------------------------------------
// 6. doctor-stool: Ergonomic rolling dental operator stool with 5-star chrome
//    caster base, circular footring, pneumatic gas-lift cylinder, contoured
//    clinical vinyl seat, wrap-around lumbar/arm support & height-preset LED.
// -----------------------------------------------------------------------------

func dntsBuildDoctorStool(bs *dntsBuilderSet, w, d, h float64, rng *dntsRNG) {
	wheelR := 0.032
	hubY := wheelR*2.0 + 0.018
	baseR := min(w, d) * 0.46

	// 5-star polished chrome base with dual-wheel rubber casters.
	bs.chrome.AddCylinder(0, hubY-0.02, 0, 0.052, 0.046, 0.068, 16, true, true)
	for i := range 5 {
		ang := 2.0*math.Pi*float64(i)/5.0 + rng.RangeF(-0.04, 0.04)
		cx := baseR * math.Cos(ang)
		cz := baseR * math.Sin(ang)
		bs.chrome.AddCylinderBetween([3]float64{0, hubY + 0.02, 0}, [3]float64{cx, hubY, cz}, 0.018, 0.014, 10, true, true)
		dntsAddCaster(bs, cx, cz, wheelR)
	}

	// Pneumatic gas-lift cylinder, chrome footring & under-seat control hub.
	seatY := 0.52
	bs.chassis.AddCylinder(0, hubY+0.04, 0, 0.030, 0.028, 0.24, 14, true, true)
	bs.chrome.AddCylinder(0, hubY+0.26, 0, 0.018, 0.018, seatY-hubY-0.28, 14, true, true)
	// Circular chrome footring with radial spokes.
	ringY := 0.22
	bs.chrome.AddTorus([3]float64{0, ringY, 0}, baseR*0.72, 0.012, 24, 8, 0, 0, 0)
	for i := range 5 {
		ang := 2.0 * math.Pi * float64(i) / 5.0
		bs.chrome.AddCylinderBetween(
			[3]float64{0, ringY, 0},
			[3]float64{baseR * 0.72 * math.Cos(ang), ringY, baseR * 0.72 * math.Sin(ang)},
			0.008, 0.008, 8, true, true,
		)
	}

	// Under-seat adjustment mechanism, height levers & subtle memory-height LED strip.
	bs.chassis.AddCylinder(0, seatY-0.05, 0, 0.11, 0.14, 0.05, 16, true, true)
	bs.chrome.AddCylinderBetween([3]float64{0.08, seatY - 0.03, 0.04}, [3]float64{0.21, seatY - 0.04, 0.08}, 0.007, 0.007, 8, true, true)
	bs.rubber.AddBox(0.19, seatY-0.055, 0.06, 0.24, seatY-0.025, 0.11)
	bs.light.AddBox(-0.06, seatY-0.038, 0.125, 0.06, seatY-0.024, 0.142)

	// Thick contoured clinical vinyl saddle/round seat cushion.
	bs.enamel.AddCylinder(0, seatY, 0, 0.195, 0.205, 0.025, 22, true, true)
	bs.vinyl.AddCylinder(0, seatY+0.025, 0, 0.21, 0.205, 0.075, 22, true, true)
	bs.vinyl.AddSphere([3]float64{0, seatY + 0.09, 0}, 0.205, 0.036, 0.205, 8, 18)

	// Curved chrome backrest spine & ergonomic clinical vinyl lumbar pad.
	backTopY := h - 0.04
	bs.chrome.AddCylinderBetween([3]float64{0, seatY - 0.02, -0.10}, [3]float64{0, seatY + 0.04, -0.24}, 0.016, 0.016, 10, true, true)
	bs.chrome.AddCylinderBetween([3]float64{0, seatY + 0.04, -0.24}, [3]float64{0, backTopY - 0.08, -0.22}, 0.016, 0.014, 10, true, true)
	bs.enamel.AddOrientedBox([3]float64{0, backTopY - 0.08, -0.225}, [3]float64{0.34, 0.16, 0.03}, 0.10, 0, 0)
	bs.vinyl.AddOrientedBox([3]float64{0, backTopY - 0.075, -0.195}, [3]float64{0.36, 0.17, 0.055}, 0.10, 0, 0)
	bs.accent.AddBox(-0.10, backTopY-0.11, -0.245, 0.10, backTopY-0.07, -0.235)
}

// -----------------------------------------------------------------------------
// 7. rinse-sink-unit: Dental cuspidor & clinical scrub sink station with
//    enameled pedestal cabinet, brushed stainless basin, frosted-glass rinse
//    bowl, chrome gooseneck cup-filler & sensor faucet, dual coiled suction
//    hoses, dispenser & glowing touch-free sensor bar.
// -----------------------------------------------------------------------------

func dntsBuildRinseSinkUnit(bs *dntsBuilderSet, w, d, h float64, rng *dntsRNG) {
	hw := w * 0.5
	hd := d * 0.5
	counterY := 0.86

	// Recessed dark plinth & glossy enameled steel sink pedestal cabinet.
	bs.chassis.AddBox(-hw+0.02, 0.0, -hd+0.02, hw-0.02, 0.10, hd-0.05)
	bs.enamel.AddBox(-hw, 0.10, -hd, hw, counterY-0.04, hd-0.02)
	// Twin cabinet doors with stainless vertical handles & foot-pedal water valve.
	for _, sign := range []float64{-1, 1} {
		x0 := sign*0.012 + min(0, sign*(hw-0.04))
		x1 := sign*0.012 + max(0, sign*(hw-0.04))
		bs.enamel.AddBox(x0, 0.13, hd-0.02, x1, counterY-0.07, hd)
		hx := sign * 0.055
		bs.stainless.AddCylinderBetween([3]float64{hx, 0.44, hd + 0.022}, [3]float64{hx, 0.66, hd + 0.022}, 0.008, 0.008, 10, true, true)
	}
	bs.chrome.AddBox(-0.10, 0.02, hd-0.02, 0.10, 0.055, hd+0.06)

	// Countertop slab with brushed stainless scrub basin (left) & frosted-glass cuspidor bowl (right).
	bs.tile.AddBox(-hw-0.01, counterY-0.04, -hd, hw+0.01, counterY, hd+0.02)
	// Brushed stainless rectangular sink rim & basin walls.
	sinkX0, sinkX1 := -hw+0.08, 0.04
	bs.stainless.AddBox(sinkX0, counterY-0.01, -0.18, sinkX1, counterY+0.018, 0.20)
	bs.chassis.AddBox(sinkX0+0.03, counterY+0.005, -0.15, sinkX1-0.03, counterY+0.016, 0.17)
	bs.chrome.AddCylinder(0.5*(sinkX0+sinkX1), counterY+0.014, 0.01, 0.026, 0.026, 0.008, 14, true, true)

	// Gooseneck chrome sensor faucet above stainless scrub sink.
	fx := 0.5 * (sinkX0 + sinkX1)
	fz := -0.22
	bs.chrome.AddCylinder(fx, counterY, fz, 0.022, 0.018, 0.24, 12, true, true)
	bs.chrome.AddCylinderBetween([3]float64{fx, counterY + 0.24, fz}, [3]float64{fx, counterY + 0.30, fz + 0.11}, 0.014, 0.013, 10, true, true)
	bs.chrome.AddCylinderBetween([3]float64{fx, counterY + 0.30, fz + 0.11}, [3]float64{fx, counterY + 0.22, fz + 0.18}, 0.012, 0.011, 10, true, true)

	// Frosted clinical glass dental cuspidor rinse bowl & chrome cup-filler spout (right side).
	bowlX := hw - 0.22
	bowlZ := 0.02
	bs.enamel.AddCylinder(bowlX, counterY, bowlZ, 0.075, 0.065, 0.05, 16, true, true)
	bs.glass.AddCylinder(bowlX, counterY+0.04, bowlZ, 0.085, 0.165, 0.11, 20, true, false)
	bs.glass.AddTorus([3]float64{bowlX, counterY + 0.15, bowlZ}, 0.162, 0.012, 20, 8, 0, 0, 0)
	bs.chrome.AddCylinder(bowlX, counterY+0.045, bowlZ, 0.032, 0.032, 0.012, 14, true, true)
	// Cup-filler chrome spout & paper rinse cup.
	bs.chrome.AddCylinder(bowlX+0.12, counterY, bowlZ-0.14, 0.014, 0.012, 0.20, 10, true, true)
	bs.chrome.AddCylinderBetween([3]float64{bowlX + 0.12, counterY + 0.20, bowlZ - 0.14}, [3]float64{bowlX + 0.04, counterY + 0.18, bowlZ - 0.06}, 0.009, 0.008, 10, true, true)
	bs.accent.AddCylinder(bowlX+0.04, counterY, bowlZ-0.18, 0.028, 0.036, 0.082, 14, true, true)

	// Dual assistant saliva ejector / HVE suction wands on coiled dark rubber hoses.
	for i := range 2 {
		sx := hw - 0.03
		sz := -0.06 + float64(i)*0.11
		bs.chassis.AddBox(sx-0.02, counterY-0.14, sz-0.025, sx+0.035, counterY-0.06, sz+0.025)
		dntsAddHandpiece(bs, [3]float64{sx + 0.02, counterY - 0.12, sz}, [3]float64{sx + 0.04, counterY + 0.05, sz + 0.02}, 0.010, 0.006)
		bs.rubber.addCoiledHose(
			[3]float64{sx + 0.02, counterY - 0.13, sz},
			[3]float64{hw - 0.02, counterY - 0.42, sz - 0.06},
			rng.RangeF(0.14, 0.20), 0.013, 0.006, 7, 20,
		)
	}

	// Rear backsplash tower with touch-free soap/towel dispenser & glowing LED mirror/sensor bar.
	bs.enamel.AddBox(-hw, counterY, -hd, hw, h, -hd+0.06)
	bs.stainless.AddBox(-hw+0.08, counterY+0.24, -hd+0.06, -0.04, h-0.10, -hd+0.14)
	bs.light.AddBox(-hw+0.10, h-0.09, -hd+0.06, hw-0.10, h-0.04, -hd+0.09)
	bs.accent.AddBox(0.06, counterY+0.28, -hd+0.06, 0.24, counterY+0.48, -hd+0.15)
}

// -----------------------------------------------------------------------------
// 8. dental-operatory: Assembled dental clinic operatory suite combining floor
//    plinth, clinical partition walls, overhead LED light fixture, dental chair,
//    instrument delivery cart, overhead arm lamp, doctor stool, X-ray arm,
//    sterilizer cabinet, and rinse sink unit.
// -----------------------------------------------------------------------------

func dntsBuildDentalOperatory(bs *dntsBuilderSet, w, d, h float64, rng *dntsRNG) {
	hw := w * 0.5
	hd := d * 0.5
	floorH := 0.06

	// Seamless clinical tile floor plinth & architectural corner walls.
	bs.tile.AddBox(-hw, 0.0, -hd, hw, floorH, hd)
	wallT := 0.10
	// Rear wall (-Z) and left partition wall (-X) with clinical wainscoting accent band.
	bs.enamel.AddBox(-hw, floorH, -hd, hw, h, -hd+wallT)
	bs.enamel.AddBox(-hw, floorH, -hd, -hw+wallT, h, hd)
	bs.accent.AddBox(-hw+wallT, floorH+0.96, -hd+wallT, hw, floorH+1.06, -hd+wallT+0.015)
	bs.accent.AddBox(-hw+wallT, floorH+0.96, -hd+wallT, -hw+wallT+0.015, floorH+1.06, hd)
	bs.chassis.AddBox(-hw+wallT, floorH, -hd+wallT, hw, floorH+0.10, -hd+wallT+0.02)
	bs.chassis.AddBox(-hw+wallT, floorH, -hd+wallT, -hw+wallT+0.02, floorH+0.10, hd)

	// Suspended ceiling troffer frame with glowing cool-white LED operatory light panel.
	bs.chassis.AddBox(-0.90, h-0.06, -0.70, 0.90, h, 0.70)
	bs.light.AddBox(-0.82, h-0.07, -0.62, 0.82, h-0.045, 0.62)

	// 1. Centerpiece articulated dental patient chair.
	var chair dntsBuilderSet
	dntsBuildDentalChair(&chair, 1.05, 1.92, 1.38, rng)
	dntsAppendSet(bs, &chair, [3]float64{0.10, floorH, 0.15}, 0, 0.05, 0, 1.0)

	// 2. Mobile instrument delivery cart with intraoral monitor beside the chair.
	var delivery dntsBuilderSet
	dntsBuildInstrumentDelivery(&delivery, 0.88, 0.86, 1.48, rng)
	dntsAppendSet(bs, &delivery, [3]float64{1.18, floorH, 0.12}, 0, -0.45, 0, 1.0)

	// 3. Articulated overhead arm lamp arching over the patient chair.
	var lamp dntsBuilderSet
	dntsBuildOverheadLamp(&lamp, 0.82, 1.36, 2.18, rng)
	dntsAppendSet(bs, &lamp, [3]float64{0.82, floorH, -0.62}, 0, -0.42, 0, 1.0)

	// 4. Ergonomic doctor stool at the 10-o'clock dentist working position.
	var stool dntsBuilderSet
	dntsBuildDoctorStool(&stool, 0.62, 0.62, 0.94, rng)
	dntsAppendSet(bs, &stool, [3]float64{-0.72, floorH, -0.58}, 0, 0.55, 0, 1.0)

	// 5. Intraoral X-ray arm positioned along the left partition wall.
	var xray dntsBuilderSet
	dntsBuildXrayArm(&xray, 0.64, 1.42, 1.96, rng)
	dntsAppendSet(bs, &xray, [3]float64{-hw + wallT + 0.68, floorH, 0.10}, 0, math.Pi*0.5, 0, 1.0)

	// 6. Sterilization & autoclave cabinet station along the rear wall.
	var cab dntsBuilderSet
	dntsBuildSterilizerCabinet(&cab, 1.76, 0.68, 2.04, rng)
	dntsAppendSet(bs, &cab, [3]float64{-0.55, floorH, -hd + wallT + 0.36}, 0, 0, 0, 1.0)

	// 7. Dental rinse sink & cuspidor scrub unit in the rear-right corner.
	var sink dntsBuilderSet
	dntsBuildRinseSinkUnit(&sink, 0.96, 0.66, 1.54, rng)
	dntsAppendSet(bs, &sink, [3]float64{1.55, floorH, -hd + wallT + 0.36}, 0, 0, 0, 1.0)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with dental clinic lighting
// -----------------------------------------------------------------------------

// BuildDentistSceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated dental clinic prop GLB asset under style-matched clinic lighting.
func BuildDentistSceneDoc(glbRelPath string, report DentistReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.6, radius*2.35)

	az := 0.50
	el := 0.25
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.00, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := dntsLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := dntsResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = dntsResolveStyle(DefaultDentistStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(180.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.05)
	fogMaxOp := float32(0.26)

	modelID := "dentist_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    dntsRoundF32(camX),
			Y:    dntsRoundF32(camY),
			PosZ: dntsRoundF32(camZ),
			RotX: dntsRoundF32(camPitch),
			RotY: dntsRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "operatory_key",
			Name: "Operatory Key Light",
			X:    dntsRoundF32(cx - dist*0.56),
			Y:    dntsRoundF32(cy + dist*1.10),
			PosZ: dntsRoundF32(cz + dist*0.62),
			RotX: -0.66,
			RotY: -0.58,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "operatory_fill",
			Name: "Operatory Fill Light",
			X:    dntsRoundF32(cx + spanX*0.72),
			Y:    dntsRoundF32(max(1.8, spanY*0.88)),
			PosZ: dntsRoundF32(cz - spanZ*0.52),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     dntsRoundF32(max(14.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Dentist " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Dentist - " + report.Type,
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

// BuildDentistSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated dental clinic asset.
func BuildDentistSceneYAML(glbRelPath string, report DentistReport) ([]byte, error) {
	doc := BuildDentistSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate dentist scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode dentist scene: %w", err)
	}
	return raw, nil
}

func dntsLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(dntsClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func dntsRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
