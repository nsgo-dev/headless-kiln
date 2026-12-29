package scenevetclinic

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

// Supported procedural veterinary clinic and animal hospital prop presets for BuildVetclinic.
const (
	VetclinicTypeExamTable     = "exam-table"
	VetclinicTypeKennelBank    = "kennel-bank"
	VetclinicTypeXrayLightbox  = "xray-lightbox"
	VetclinicTypeSupplyCart    = "supply-cart"
	VetclinicTypePetScale      = "pet-scale"
	VetclinicTypeReceptionDesk = "reception-desk"
	VetclinicTypeGroomingTub   = "grooming-tub"
	VetclinicTypeVetExamRoom   = "vet-exam-room"
)

// Supported material and lighting styles for BuildVetclinic.
const (
	VetclinicStyleClinicalTeal = "clinical-teal"
	VetclinicStyleWarmBirch    = "warm-birch"
	VetclinicStyleModernSteel  = "modern-steel"
	VetclinicStylePastelMint   = "pastel-mint"
)

// Defaults for procedural veterinary clinic prop generation.
const (
	DefaultVetclinicType  = VetclinicTypeExamTable
	DefaultVetclinicStyle = VetclinicStyleClinicalTeal
	DefaultVetclinicSeed  = int64(1)
)

// VetclinicTypes returns all 8 supported veterinary clinic prop presets in canonical order.
func VetclinicTypes() []string {
	return []string{
		VetclinicTypeExamTable,
		VetclinicTypeKennelBank,
		VetclinicTypeXrayLightbox,
		VetclinicTypeSupplyCart,
		VetclinicTypePetScale,
		VetclinicTypeReceptionDesk,
		VetclinicTypeGroomingTub,
		VetclinicTypeVetExamRoom,
	}
}

// VetclinicStyles returns all 4 supported veterinary clinic styles in canonical order.
func VetclinicStyles() []string {
	return []string{
		VetclinicStyleClinicalTeal,
		VetclinicStyleWarmBirch,
		VetclinicStyleModernSteel,
		VetclinicStylePastelMint,
	}
}

// VetclinicOptions configures procedural veterinary clinic and animal hospital
// prop generation. Generated assets rest flush on y = 0 with deterministic
// geometry, clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type VetclinicOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// VetclinicReport summarizes a generated procedural veterinary clinic prop asset.
type VetclinicReport struct {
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

type vtclDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func vtclDefaultDims(preset string) (vtclDefaults, bool) {
	switch preset {
	case VetclinicTypeExamTable:
		return vtclDefaults{Width: 1.56, Depth: 0.78, Height: 1.88}, true
	case VetclinicTypeKennelBank:
		return vtclDefaults{Width: 1.84, Depth: 0.82, Height: 2.02}, true
	case VetclinicTypeXrayLightbox:
		return vtclDefaults{Width: 1.38, Depth: 0.56, Height: 1.92}, true
	case VetclinicTypeSupplyCart:
		return vtclDefaults{Width: 0.94, Depth: 0.58, Height: 1.18}, true
	case VetclinicTypePetScale:
		return vtclDefaults{Width: 1.14, Depth: 0.68, Height: 1.08}, true
	case VetclinicTypeReceptionDesk:
		return vtclDefaults{Width: 2.40, Depth: 0.92, Height: 1.24}, true
	case VetclinicTypeGroomingTub:
		return vtclDefaults{Width: 1.52, Depth: 0.78, Height: 1.72}, true
	case VetclinicTypeVetExamRoom:
		return vtclDefaults{Width: 7.40, Depth: 5.80, Height: 3.15}, true
	default:
		return vtclDefaults{}, false
	}
}

type vtclStyleSpec struct {
	steelRGB      [3]float32
	steelRough    float32
	steelMetal    float32
	laminateRGB   [3]float32
	laminateRough float32
	vinylRGB      [3]float32
	vinylRough    float32
	rubberRGB     [3]float32
	chromeRGB     [3]float32
	woodRGB       [3]float32
	acrylicRGB    [3]float32
	slateRGB      [3]float32
	accentRGB     [3]float32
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

func vtclResolveStyle(name string) (string, vtclStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultVetclinicStyle
	}
	switch s {
	case VetclinicStyleClinicalTeal:
		return s, vtclStyleSpec{
			steelRGB:      [3]float32{0.78, 0.81, 0.84},
			steelRough:    0.24,
			steelMetal:    0.92,
			laminateRGB:   [3]float32{0.93, 0.95, 0.96},
			laminateRough: 0.42,
			vinylRGB:      [3]float32{0.16, 0.56, 0.58},
			vinylRough:    0.58,
			rubberRGB:     [3]float32{0.13, 0.15, 0.17},
			chromeRGB:     [3]float32{0.88, 0.90, 0.93},
			woodRGB:       [3]float32{0.76, 0.62, 0.46},
			acrylicRGB:    [3]float32{0.82, 0.93, 0.96},
			slateRGB:      [3]float32{0.20, 0.24, 0.28},
			accentRGB:     [3]float32{0.82, 0.26, 0.24},
			lightRGB:      [3]float32{0.88, 0.96, 1.00},
			lightGain:     4.2,
			skyZenith:     "#243a44",
			skyHorizon:    "#628794",
			skyGround:     "#263034",
			fogColor:      "#4b6974",
			keyHex:        "#f5fbff",
			fillHex:       "#9ad4db",
			ambientHex:    "#4a626a",
			keyIntensity:  2.25,
			fillIntensity: 0.95,
			ambientInt:    0.44,
			iblInt:        0.58,
			fogDensity:    0.0016,
		}, nil
	case VetclinicStyleWarmBirch:
		return s, vtclStyleSpec{
			steelRGB:      [3]float32{0.80, 0.80, 0.78},
			steelRough:    0.28,
			steelMetal:    0.88,
			laminateRGB:   [3]float32{0.95, 0.92, 0.86},
			laminateRough: 0.46,
			vinylRGB:      [3]float32{0.38, 0.54, 0.44},
			vinylRough:    0.62,
			rubberRGB:     [3]float32{0.18, 0.17, 0.16},
			chromeRGB:     [3]float32{0.86, 0.85, 0.82},
			woodRGB:       [3]float32{0.82, 0.66, 0.44},
			acrylicRGB:    [3]float32{0.92, 0.94, 0.88},
			slateRGB:      [3]float32{0.26, 0.24, 0.22},
			accentRGB:     [3]float32{0.84, 0.46, 0.22},
			lightRGB:      [3]float32{1.00, 0.96, 0.88},
			lightGain:     3.8,
			skyZenith:     "#3b342b",
			skyHorizon:    "#8f7e68",
			skyGround:     "#302a22",
			fogColor:      "#6e6150",
			keyHex:        "#fff7ea",
			fillHex:       "#d4c3a4",
			ambientHex:    "#605446",
			keyIntensity:  2.15,
			fillIntensity: 0.92,
			ambientInt:    0.46,
			iblInt:        0.56,
			fogDensity:    0.0018,
		}, nil
	case VetclinicStyleModernSteel:
		return s, vtclStyleSpec{
			steelRGB:      [3]float32{0.72, 0.76, 0.82},
			steelRough:    0.18,
			steelMetal:    0.95,
			laminateRGB:   [3]float32{0.84, 0.87, 0.90},
			laminateRough: 0.36,
			vinylRGB:      [3]float32{0.22, 0.34, 0.48},
			vinylRough:    0.52,
			rubberRGB:     [3]float32{0.11, 0.12, 0.14},
			chromeRGB:     [3]float32{0.90, 0.93, 0.96},
			woodRGB:       [3]float32{0.44, 0.38, 0.34},
			acrylicRGB:    [3]float32{0.78, 0.88, 0.96},
			slateRGB:      [3]float32{0.16, 0.19, 0.24},
			accentRGB:     [3]float32{0.20, 0.52, 0.86},
			lightRGB:      [3]float32{0.84, 0.94, 1.00},
			lightGain:     4.6,
			skyZenith:     "#192330",
			skyHorizon:    "#4a5e74",
			skyGround:     "#1c222a",
			fogColor:      "#364454",
			keyHex:        "#eef6ff",
			fillHex:       "#88b2dc",
			ambientHex:    "#3d4b5c",
			keyIntensity:  2.35,
			fillIntensity: 1.00,
			ambientInt:    0.40,
			iblInt:        0.62,
			fogDensity:    0.0015,
		}, nil
	case VetclinicStylePastelMint:
		return s, vtclStyleSpec{
			steelRGB:      [3]float32{0.82, 0.85, 0.84},
			steelRough:    0.25,
			steelMetal:    0.90,
			laminateRGB:   [3]float32{0.96, 0.98, 0.97},
			laminateRough: 0.40,
			vinylRGB:      [3]float32{0.46, 0.78, 0.68},
			vinylRough:    0.56,
			rubberRGB:     [3]float32{0.16, 0.20, 0.20},
			chromeRGB:     [3]float32{0.89, 0.92, 0.91},
			woodRGB:       [3]float32{0.84, 0.76, 0.64},
			acrylicRGB:    [3]float32{0.84, 0.97, 0.92},
			slateRGB:      [3]float32{0.24, 0.30, 0.30},
			accentRGB:     [3]float32{0.90, 0.44, 0.46},
			lightRGB:      [3]float32{0.92, 1.00, 0.96},
			lightGain:     4.0,
			skyZenith:     "#2e4844",
			skyHorizon:    "#7fb0a6",
			skyGround:     "#2c3b38",
			fogColor:      "#628c84",
			keyHex:        "#f8fffc",
			fillHex:       "#b2e2d4",
			ambientHex:    "#58746e",
			keyIntensity:  2.20,
			fillIntensity: 0.98,
			ambientInt:    0.48,
			iblInt:        0.60,
			fogDensity:    0.0016,
		}, nil
	default:
		return "", vtclStyleSpec{}, fmt.Errorf("scene: unsupported vetclinic style %q (want one of: %s)", name, strings.Join(VetclinicStyles(), ", "))
	}
}

type vtclResolvedOpts struct {
	preset  string
	style   string
	palette vtclStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims vtclDefaults
	seed    int64
}

func vtclIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func vtclResolveOptions(opts VetclinicOptions) (vtclResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultVetclinicType
	}
	defs, ok := vtclDefaultDims(preset)
	if !ok {
		return vtclResolvedOpts{}, fmt.Errorf("scene: unsupported vetclinic type %q (want one of: %s)", opts.Type, strings.Join(VetclinicTypes(), ", "))
	}

	styleName, pal, err := vtclResolveStyle(opts.Style)
	if err != nil {
		return vtclResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !vtclIsPosFinite(w) {
		return vtclResolvedOpts{}, fmt.Errorf("scene: vetclinic width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !vtclIsPosFinite(d) {
		return vtclResolvedOpts{}, fmt.Errorf("scene: vetclinic depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !vtclIsPosFinite(h) {
		return vtclResolvedOpts{}, fmt.Errorf("scene: vetclinic height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultVetclinicSeed
	}

	return vtclResolvedOpts{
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

// vtclRNG is a deterministic xorshift64* PRNG for veterinary clinic prop generation.
type vtclRNG struct {
	state uint64
}

func vtclNewRNG(seed int64) *vtclRNG {
	s := uint64(seed) ^ 0x5654434c56455443
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &vtclRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *vtclRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *vtclRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *vtclRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// vtclMeshBuilder accumulates geometry for one PBR material slot.
type vtclMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type vtclBuilderSet struct {
	stainless vtclMeshBuilder
	laminate  vtclMeshBuilder
	vinyl     vtclMeshBuilder
	rubber    vtclMeshBuilder
	chrome    vtclMeshBuilder
	wood      vtclMeshBuilder
	acrylic   vtclMeshBuilder
	slate     vtclMeshBuilder
	accent    vtclMeshBuilder
	light     vtclMeshBuilder
}

func (bs *vtclBuilderSet) AllBuilders() []*vtclMeshBuilder {
	return []*vtclMeshBuilder{
		&bs.stainless,
		&bs.laminate,
		&bs.vinyl,
		&bs.rubber,
		&bs.chrome,
		&bs.wood,
		&bs.acrylic,
		&bs.slate,
		&bs.accent,
		&bs.light,
	}
}

func vtclClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func vtclVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func vtclVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func vtclVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func vtclVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func vtclVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func vtclVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func vtclVecNorm(a [3]float64) [3]float64 {
	l := vtclVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func vtclToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func vtclRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func vtclPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *vtclMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := vtclVecSub(c, a)
	ad := vtclVecSub(e, a)
	cr := vtclVecCross(ab, ad)
	if vtclVecLen(cr) < 1e-12 {
		cr = vtclVecCross(vtclVecSub(d, c), vtclVecSub(e, c))
		if vtclVecLen(cr) < 1e-12 {
			return
		}
	}
	n := vtclVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := vtclToVec3(n)
	b.Pos = append(b.Pos, vtclToVec3(a), vtclToVec3(c), vtclToVec3(d), vtclToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		vtclPlanarUV(a, n, uvScale),
		vtclPlanarUV(c, n, uvScale),
		vtclPlanarUV(d, n, uvScale),
		vtclPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *vtclMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *vtclMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return vtclVecAdd(center, vtclRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *vtclMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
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

		n0 := vtclVecNorm([3]float64{c0, slope, s0})
		n1 := vtclVecNorm([3]float64{c1, slope, s1})

		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		v0 := float32(0)
		v1 := float32(h)

		base := uint32(len(b.Pos))
		b.Pos = append(b.Pos, vtclToVec3(pb0), vtclToVec3(pt0), vtclToVec3(pt1), vtclToVec3(pb1))
		b.Nrm = append(b.Nrm, vtclToVec3(n0), vtclToVec3(n0), vtclToVec3(n1), vtclToVec3(n1))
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

func (b *vtclMeshBuilder) AddCylinderBetween(a, c [3]float64, rA, rC float64, segs int, capA, capC bool) {
	dir := vtclVecSub(c, a)
	length := vtclVecLen(dir)
	if length < 1e-6 || (rA < 1e-6 && rC < 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	axis := vtclVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(vtclVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	u := vtclVecNorm(vtclVecCross(axis, ref))
	v := vtclVecNorm(vtclVecCross(axis, u))
	slope := (rA - rC) / length

	ptAt := func(origin [3]float64, rad, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return vtclVecAdd(origin, vtclVecAdd(vtclVecScale(u, rad*ca), vtclVecScale(v, rad*sa)))
	}
	nrmAt := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := vtclVecAdd(vtclVecScale(u, ca), vtclVecScale(v, sa))
		return vtclVecNorm(vtclVecAdd(radial, vtclVecScale(axis, slope)))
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
		b.Pos = append(b.Pos, vtclToVec3(p00), vtclToVec3(p10), vtclToVec3(p11), vtclToVec3(p01))
		b.Nrm = append(b.Nrm, vtclToVec3(n0), vtclToVec3(n1), vtclToVec3(n1), vtclToVec3(n0))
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
		nv := vtclToVec3(axis)
		b.Pos = append(b.Pos, vtclToVec3(c))
		b.Nrm = append(b.Nrm, nv)
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			b.Pos = append(b.Pos, vtclToVec3(ptAt(c, rC, ang)))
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
		nv := vtclToVec3(vtclVecScale(axis, -1))
		b.Pos = append(b.Pos, vtclToVec3(a))
		b.Nrm = append(b.Nrm, nv)
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			b.Pos = append(b.Pos, vtclToVec3(ptAt(a, rA, ang)))
			b.Nrm = append(b.Nrm, nv)
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(next), ringStart+uint32(i))
		}
	}
}

func (b *vtclMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, rings, segs int) {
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
			n := vtclVecNorm([3]float64{nx / rx, ny / ry, nz / rz})
			b.Pos = append(b.Pos, vtclToVec3(p))
			b.Nrm = append(b.Nrm, vtclToVec3(n))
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

func (b *vtclMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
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
			p := vtclVecAdd(center, vtclRotEuler(lp, rx, ry, rz))
			n := vtclVecNorm(vtclRotEuler(ln, rx, ry, rz))
			b.Pos = append(b.Pos, vtclToVec3(p))
			b.Nrm = append(b.Nrm, vtclToVec3(n))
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

func (b *vtclMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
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
			n := vtclVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = vtclToVec3(n)
		}
	}
}

func (b *vtclMeshBuilder) InternalAppendFrom(src *vtclMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := vtclVecAdd(offset, vtclRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := vtclVecNorm(vtclRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, vtclToVec3(pr))
		b.Nrm = append(b.Nrm, vtclToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func vtclAppendSet(dst, src *vtclBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func vtclSetBoundsY(bs *vtclBuilderSet) (float64, float64) {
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

// vtclAddCaster adds a dark rubber swivel caster wheel with chrome fork at ground y = 0.
func vtclAddCaster(bs *vtclBuilderSet, x, z, wheelR float64) {
	bs.rubber.AddCylinderBetween(
		[3]float64{x - 0.014, wheelR, z},
		[3]float64{x + 0.014, wheelR, z},
		wheelR, wheelR, 14, true, true,
	)
	bs.chrome.AddCylinder(x, wheelR*1.6, z, 0.012, 0.014, wheelR*0.65, 10, true, true)
	bs.slate.AddBox(x-0.020, wheelR, z-0.016, x-0.014, wheelR*1.75, z+0.016)
	bs.slate.AddBox(x+0.014, wheelR, z-0.016, x+0.020, wheelR*1.75, z+0.016)
}

// vtclAddMedicineJar adds a translucent acrylic veterinary medicine/swab jar with lid & label.
func vtclAddMedicineJar(bs *vtclBuilderSet, x, y, z, radius, height float64, coloredLid bool) {
	bs.acrylic.AddCylinder(x, y, z, radius, radius, height*0.84, 14, true, true)
	if coloredLid {
		bs.accent.AddCylinder(x, y+height*0.84, z, radius*1.04, radius*1.02, height*0.16, 14, true, true)
	} else {
		bs.stainless.AddCylinder(x, y+height*0.84, z, radius*1.04, radius*1.02, height*0.16, 14, true, true)
	}
	bs.laminate.AddCylinder(x, y+height*0.24, z, radius*1.015, radius*1.015, height*0.34, 14, false, false)
}

// vtclAddDrawerPull adds a horizontal U-shaped chrome bar handle facing +Z.
func vtclAddDrawerPull(bs *vtclBuilderSet, cx, cy, z, span float64) {
	hs := span * 0.5
	bs.chrome.AddCylinderBetween([3]float64{cx - hs, cy, z}, [3]float64{cx - hs, cy, z + 0.024}, 0.006, 0.006, 8, true, true)
	bs.chrome.AddCylinderBetween([3]float64{cx + hs, cy, z}, [3]float64{cx + hs, cy, z + 0.024}, 0.006, 0.006, 8, true, true)
	bs.chrome.AddCylinderBetween([3]float64{cx - hs - 0.004, cy, z + 0.024}, [3]float64{cx + hs + 0.004, cy, z + 0.024}, 0.007, 0.007, 10, true, true)
}

// BuildVetclinic generates a deterministic procedural veterinary clinic and
// animal hospital prop asset aligned flush to y = 0 with clean UVs, outward
// unit normals, tangents, and multi-material PBR slots.
func BuildVetclinic(opts VetclinicOptions) (*scenemodel.Built, VetclinicReport, error) {
	norm, err := vtclResolveOptions(opts)
	if err != nil {
		return nil, VetclinicReport{}, err
	}

	rng := vtclNewRNG(norm.seed)
	var bs vtclBuilderSet

	switch norm.preset {
	case VetclinicTypeExamTable:
		vtclBuildExamTable(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case VetclinicTypeKennelBank:
		vtclBuildKennelBank(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case VetclinicTypeXrayLightbox:
		vtclBuildXrayLightbox(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case VetclinicTypeSupplyCart:
		vtclBuildSupplyCart(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case VetclinicTypePetScale:
		vtclBuildPetScale(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case VetclinicTypeReceptionDesk:
		vtclBuildReceptionDesk(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case VetclinicTypeGroomingTub:
		vtclBuildGroomingTub(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case VetclinicTypeVetExamRoom:
		vtclBuildVetExamRoom(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := vtclSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type vtclSlot struct {
		name         string
		builder      *vtclMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []vtclSlot{
		{
			name:      "stainless_steel",
			builder:   &bs.stainless,
			color:     math3d.Vec4{X: pal.steelRGB[0], Y: pal.steelRGB[1], Z: pal.steelRGB[2], W: 1.0},
			roughness: pal.steelRough,
			metallic:  pal.steelMetal,
		},
		{
			name:      "white_laminate",
			builder:   &bs.laminate,
			color:     math3d.Vec4{X: pal.laminateRGB[0], Y: pal.laminateRGB[1], Z: pal.laminateRGB[2], W: 1.0},
			roughness: pal.laminateRough,
			metallic:  0.04,
		},
		{
			name:      "clinical_vinyl",
			builder:   &bs.vinyl,
			color:     math3d.Vec4{X: pal.vinylRGB[0], Y: pal.vinylRGB[1], Z: pal.vinylRGB[2], W: 1.0},
			roughness: pal.vinylRough,
			metallic:  0.02,
		},
		{
			name:      "rubber_mat",
			builder:   &bs.rubber,
			color:     math3d.Vec4{X: pal.rubberRGB[0], Y: pal.rubberRGB[1], Z: pal.rubberRGB[2], W: 1.0},
			roughness: 0.84,
			metallic:  0.02,
		},
		{
			name:      "chrome_wire",
			builder:   &bs.chrome,
			color:     math3d.Vec4{X: pal.chromeRGB[0], Y: pal.chromeRGB[1], Z: pal.chromeRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.96,
		},
		{
			name:      "wood_accent",
			builder:   &bs.wood,
			color:     math3d.Vec4{X: pal.woodRGB[0], Y: pal.woodRGB[1], Z: pal.woodRGB[2], W: 1.0},
			roughness: 0.54,
			metallic:  0.02,
		},
		{
			name:         "acrylic_jar",
			builder:      &bs.acrylic,
			color:        math3d.Vec4{X: pal.acrylicRGB[0], Y: pal.acrylicRGB[1], Z: pal.acrylicRGB[2], W: 0.34},
			roughness:    0.06,
			metallic:     0.04,
			transmission: 0.78,
			ior:          1.49,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "dark_slate",
			builder:   &bs.slate,
			color:     math3d.Vec4{X: pal.slateRGB[0], Y: pal.slateRGB[1], Z: pal.slateRGB[2], W: 1.0},
			roughness: 0.38,
			metallic:  0.46,
		},
		{
			name:      "medical_accent",
			builder:   &bs.accent,
			color:     math3d.Vec4{X: pal.accentRGB[0], Y: pal.accentRGB[1], Z: pal.accentRGB[2], W: 1.0},
			roughness: 0.44,
			metallic:  0.05,
		},
		{
			name:      "clinical_light",
			builder:   &bs.light,
			color:     math3d.Vec4{X: pal.lightRGB[0], Y: pal.lightRGB[1], Z: pal.lightRGB[2], W: 1.0},
			roughness: 0.10,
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
			return nil, VetclinicReport{}, fmt.Errorf("scene: vetclinic %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, VetclinicReport{}, fmt.Errorf("scene: vetclinic %q produced no geometry", norm.preset)
	}

	nodeName := "vetclinic_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, VetclinicReport{}, err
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

	report := VetclinicReport{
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
// 1. exam-table: Hydraulic brushed-stainless veterinary exam table with rubber
//    traction mat, laminate supply pedestal, chrome tie rails & articulated LED
//    surgical exam lamp
// -----------------------------------------------------------------------------

func vtclBuildExamTable(bs *vtclBuilderSet, w, d, h float64, rng *vtclRNG) {
	hw, hd := w*0.5, d*0.5
	tableY := 0.88

	// Heavy brushed stainless base plate with 4 dark rubber leveling pads.
	baseW := w * 0.62
	baseD := d * 0.72
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.rubber.AddCylinder(sx*(baseW*0.44), 0, sz*(baseD*0.42), 0.036, 0.038, 0.022, 12, true, true)
		}
	}
	bs.stainless.AddBox(-baseW*0.5, 0.022, -baseD*0.5, baseW*0.5, 0.068, baseD*0.5)
	bs.vinyl.AddBox(-baseW*0.5-0.008, 0.026, -baseD*0.5-0.008, baseW*0.5+0.008, 0.048, baseD*0.5+0.008)

	// Dual hydraulic foot pedals protruding on the front side.
	for _, px := range []float64{-0.14, 0.14} {
		bs.chrome.AddCylinderBetween([3]float64{px, 0.055, baseD * 0.35}, [3]float64{px, 0.085, baseD*0.5 + 0.12}, 0.012, 0.012, 10, true, true)
		bs.rubber.AddBox(px-0.045, 0.078, baseD*0.5+0.07, px+0.045, 0.098, baseD*0.5+0.15)
	}

	// Telescoping stainless hydraulic lift column + side white laminate drawer pedestal.
	bs.stainless.AddBox(-0.22, 0.068, -0.18, 0.22, 0.44, 0.18)
	bs.chrome.AddCylinder(0, 0.44, 0, 0.085, 0.085, tableY-0.48, 18, true, true)
	bs.stainless.AddBox(-0.34, tableY-0.09, -0.24, 0.34, tableY-0.03, 0.24)

	// Under-table hygienic white laminate utility cabinet on left side with 2 drawers.
	cabX0, cabX1 := -hw+0.12, -0.26
	bs.laminate.AddBox(cabX0, 0.38, -hd+0.09, cabX1, tableY-0.04, hd-0.09)
	bs.vinyl.AddBox(cabX0-0.006, 0.38, -hd+0.085, cabX1+0.006, 0.415, hd-0.085)
	for i := range 2 {
		dy0 := 0.44 + float64(i)*0.20
		bs.laminate.AddBox(cabX0+0.02, dy0, hd-0.09, cabX1-0.02, dy0+0.17, hd-0.065)
		bs.vinyl.AddBox(cabX0+0.02, dy0+0.145, hd-0.065, cabX1-0.02, dy0+0.17, hd-0.058)
		vtclAddDrawerPull(bs, 0.5*(cabX0+cabX1), dy0+0.085, hd-0.065, 0.14)
	}

	// Brushed stainless steel tabletop with raised rolled fluid-containment rim.
	bs.stainless.AddBox(-hw, tableY-0.035, -hd, hw, tableY, hd)
	rimH := 0.024
	bs.stainless.AddBox(-hw, tableY, -hd, hw, tableY+rimH, -hd+0.028)
	bs.stainless.AddBox(-hw, tableY, hd-0.028, hw, tableY+rimH, hd)
	bs.stainless.AddBox(-hw, tableY, -hd, -hw+0.028, tableY+rimH, hd)
	bs.stainless.AddBox(hw-0.028, tableY, -hd, hw, tableY+rimH, hd)

	// Non-slip dark rubber examination traction mat seated inside tabletop.
	bs.rubber.AddBox(-hw+0.08, tableY, -hd+0.07, hw-0.34, tableY+0.014, hd-0.07)

	// Chrome wire restraint tie-down rails along front & rear tabletop edges.
	for _, sz := range []float64{-1, 1} {
		rz := sz * (hd + 0.032)
		bs.chrome.AddCylinderBetween([3]float64{-hw + 0.14, tableY - 0.015, rz}, [3]float64{hw - 0.14, tableY - 0.015, rz}, 0.008, 0.008, 10, true, true)
		for _, rx := range []float64{-hw + 0.18, 0, hw - 0.18} {
			bs.chrome.AddCylinderBetween([3]float64{rx, tableY - 0.015, sz * hd}, [3]float64{rx, tableY - 0.015, rz}, 0.007, 0.007, 8, true, true)
		}
	}

	// Instrument tray & translucent acrylic medicine jars on the right end of tabletop.
	bs.stainless.AddBox(hw-0.30, tableY+0.004, -0.22, hw-0.06, tableY+0.022, 0.22)
	jarJitter := rng.RangeF(-0.015, 0.015)
	vtclAddMedicineJar(bs, hw-0.18+jarJitter, tableY+0.022, -0.10, 0.036, 0.11, false)
	vtclAddMedicineJar(bs, hw-0.16-jarJitter, tableY+0.022, 0.02, 0.032, 0.095, true)
	// Wood clipboard & medical chart resting near front-right corner.
	bs.wood.AddOrientedBox([3]float64{hw - 0.18, tableY + 0.028, 0.14}, [3]float64{0.18, 0.008, 0.13}, 0, 0.18, 0)
	bs.laminate.AddOrientedBox([3]float64{hw - 0.18, tableY + 0.034, 0.14}, [3]float64{0.16, 0.003, 0.11}, 0, 0.18, 0)

	// Articulated overhead surgical exam lamp mounted to rear-right tabletop rail.
	clampX, clampZ := hw-0.12, -hd-0.02
	bs.slate.AddBox(clampX-0.04, tableY-0.06, clampZ-0.035, clampX+0.04, tableY+0.05, clampZ+0.035)
	postTop := [3]float64{clampX, tableY + 0.62, clampZ}
	elbow := [3]float64{clampX - 0.26, h - 0.06, clampZ + 0.14}
	lampHead := [3]float64{0.12 + rng.RangeF(-0.08, 0.08), h - 0.24, 0.02}
	bs.chrome.AddCylinder(clampX, tableY+0.05, clampZ, 0.016, 0.015, postTop[1]-(tableY+0.05), 12, true, true)
	bs.slate.AddSphere(postTop, 0.028, 0.028, 0.028, 8, 10)
	bs.chrome.AddCylinderBetween(postTop, elbow, 0.013, 0.012, 10, true, true)
	bs.slate.AddSphere(elbow, 0.026, 0.026, 0.026, 8, 10)
	bs.chrome.AddCylinderBetween(elbow, [3]float64{lampHead[0], lampHead[1] + 0.08, lampHead[2]}, 0.012, 0.011, 10, true, true)

	// Domed surgical exam lamp hood with cool-white glowing LED lens & chrome positioning handle.
	bs.laminate.AddCylinder(lampHead[0], lampHead[1]+0.01, lampHead[2], 0.19, 0.10, 0.08, 22, false, true)
	bs.vinyl.AddTorus([3]float64{lampHead[0], lampHead[1] + 0.015, lampHead[2]}, 0.192, 0.012, 22, 8, 0, 0, 0)
	bs.light.AddCylinder(lampHead[0], lampHead[1], lampHead[2], 0.17, 0.17, 0.016, 20, true, true)
	bs.chrome.AddCylinder(lampHead[0], lampHead[1]-0.065, lampHead[2], 0.010, 0.012, 0.065, 10, true, true)
}

// -----------------------------------------------------------------------------
// 2. kennel-bank: Two-tier modular stainless veterinary boarding & recovery
//    kennel bank with chrome wire bar doors, rubber comfort mats & status lights
// -----------------------------------------------------------------------------

func vtclBuildKennelBank(bs *vtclBuilderSet, w, d, h float64, rng *vtclRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := 0.12
	midY := 1.06
	topHeaderY := h - 0.14

	// Clinical vinyl plinth kickplate & hygienic white laminate outer cabinet shell.
	bs.vinyl.AddBox(-hw+0.02, 0, -hd+0.02, hw-0.02, plinthH, hd-0.04)
	bs.laminate.AddBox(-hw, plinthH, -hd, -hw+0.045, h, hd)
	bs.laminate.AddBox(hw-0.045, plinthH, -hd, hw, h, hd)
	bs.laminate.AddBox(-hw, plinthH, -hd, hw, h, -hd+0.045)
	bs.laminate.AddBox(-hw, topHeaderY, -hd, hw, h, hd)
	bs.vinyl.AddBox(-hw-0.008, h-0.045, -hd-0.008, hw+0.008, h, hd+0.008)

	// Stainless steel floor deck, mid divider shelf & vertical compartment walls.
	bs.stainless.AddBox(-hw+0.045, plinthH, -hd+0.045, hw-0.045, plinthH+0.035, hd-0.01)
	bs.stainless.AddBox(-hw+0.045, midY-0.022, -hd+0.045, hw-0.045, midY+0.022, hd-0.01)
	// Lower tier divider (2 large dog runs).
	bs.stainless.AddBox(-0.018, plinthH+0.035, -hd+0.045, 0.018, midY-0.022, hd-0.02)
	// Upper tier dividers (3 cat / small-pet cages).
	innerW := w - 0.09
	for i := 1; i <= 2; i++ {
		dx := -hw + 0.045 + innerW*float64(i)/3.0
		bs.stainless.AddBox(dx-0.014, midY+0.022, -hd+0.045, dx+0.014, topHeaderY, hd-0.02)
	}

	// Helper to build one chrome wire kennel door with perimeter frame, bars, latch & chart clip.
	addKennelDoor := func(x0, x1, y0, y1 float64) {
		z := hd - 0.016
		pad := 0.022
		fx0, fx1 := x0+pad, x1-pad
		fy0, fy1 := y0+pad, y1-pad

		// Outer chrome wire door frame.
		bs.chrome.AddCylinderBetween([3]float64{fx0, fy0, z}, [3]float64{fx1, fy0, z}, 0.009, 0.009, 8, true, true)
		bs.chrome.AddCylinderBetween([3]float64{fx0, fy1, z}, [3]float64{fx1, fy1, z}, 0.009, 0.009, 8, true, true)
		bs.chrome.AddCylinderBetween([3]float64{fx0, fy0, z}, [3]float64{fx0, fy1, z}, 0.009, 0.009, 8, true, true)
		bs.chrome.AddCylinderBetween([3]float64{fx1, fy0, z}, [3]float64{fx1, fy1, z}, 0.009, 0.009, 8, true, true)

		// Vertical chrome wire grille bars.
		span := fx1 - fx0
		bars := max(4, int(math.Round(span/0.072)))
		for i := 1; i < bars; i++ {
			bx := fx0 + span*float64(i)/float64(bars)
			bs.chrome.AddCylinderBetween([3]float64{bx, fy0, z}, [3]float64{bx, fy1, z}, 0.0045, 0.0045, 6, true, true)
		}
		// Horizontal stiffening crossbars.
		for _, frac := range []float64{0.33, 0.67} {
			by := fy0 + (fy1-fy0)*frac
			bs.chrome.AddCylinderBetween([3]float64{fx0, by, z}, [3]float64{fx1, by, z}, 0.0055, 0.0055, 6, true, true)
		}
		// Spring-bolt latch assembly on right edge & hinges on left edge.
		midDoorY := 0.5 * (fy0 + fy1)
		bs.slate.AddBox(fx1-0.05, midDoorY-0.032, z-0.008, fx1+0.012, midDoorY+0.032, z+0.018)
		bs.accent.AddBox(fx1-0.025, midDoorY-0.012, z+0.018, fx1+0.008, midDoorY+0.012, z+0.034)
		for _, hy := range []float64{fy0 + 0.10, fy1 - 0.10} {
			bs.stainless.AddCylinder(fx0-0.008, hy-0.025, z, 0.010, 0.010, 0.05, 8, true, true)
		}
		// Acrylic patient chart sleeve on upper left of door.
		bs.acrylic.AddBox(fx0+0.03, fy1-0.16, z+0.006, fx0+0.15, fy1-0.03, z+0.016)
		bs.laminate.AddBox(fx0+0.04, fy1-0.15, z+0.008, fx0+0.14, fy1-0.04, z+0.012)
	}

	// Lower 2 runs: rubber mats, stainless bowls & chrome doors.
	for i := range 2 {
		x0 := -hw + 0.045 + float64(i)*(innerW*0.5)
		x1 := x0 + innerW*0.5
		if i == 0 {
			x1 -= 0.018
		} else {
			x0 += 0.018
		}
		bs.rubber.AddBox(x0+0.05, plinthH+0.035, -hd+0.10, x1-0.05, plinthH+0.058, hd-0.16)
		bx := 0.5*(x0+x1) + rng.RangeF(-0.12, 0.12)
		bs.stainless.AddCylinder(bx, plinthH+0.035, hd-0.12, 0.085, 0.072, 0.055, 16, true, true)
		addKennelDoor(x0, x1, plinthH+0.035, midY-0.022)
	}

	// Upper 3 cages: rubber mats, smaller bowls & chrome doors.
	for i := range 3 {
		x0 := -hw + 0.045 + innerW*float64(i)/3.0
		x1 := -hw + 0.045 + innerW*float64(i+1)/3.0
		if i > 0 {
			x0 += 0.014
		}
		if i < 2 {
			x1 -= 0.014
		}
		bs.rubber.AddBox(x0+0.04, midY+0.022, -hd+0.09, x1-0.04, midY+0.042, hd-0.14)
		bx := 0.5*(x0+x1) + rng.RangeF(-0.07, 0.07)
		bs.stainless.AddCylinder(bx, midY+0.022, hd-0.11, 0.062, 0.052, 0.042, 14, true, true)
		addKennelDoor(x0, x1, midY+0.022, topHeaderY)
	}

	// Header warming/monitoring LED strip & digital temperature readout panel.
	bs.slate.AddBox(-0.22, topHeaderY+0.028, hd-0.004, 0.22, topHeaderY+0.095, hd+0.016)
	bs.light.AddBox(-0.19, topHeaderY+0.040, hd+0.014, 0.19, topHeaderY+0.082, hd+0.022)
	for _, sx := range []float64{-hw + 0.26, hw - 0.26} {
		bs.light.AddBox(sx-0.14, topHeaderY+0.046, hd-0.002, sx+0.14, topHeaderY+0.074, hd+0.010)
	}
}

// -----------------------------------------------------------------------------
// 3. xray-lightbox: Mobile dual-bay veterinary radiograph illuminator stand with
//    cool-white glowing screen, X-ray film silhouettes, clips & film shelf
// -----------------------------------------------------------------------------

func vtclBuildXrayLightbox(bs *vtclBuilderSet, w, d, h float64, rng *vtclRNG) {
	hw, hd := w*0.5, d*0.5
	wheelR := 0.036
	baseY := wheelR * 2.1

	// Rolling H-frame base with 4 rubber casters.
	for _, sx := range []float64{-1, 1} {
		lx := sx * (hw - 0.12)
		vtclAddCaster(bs, lx, -hd+0.08, wheelR)
		vtclAddCaster(bs, lx, hd-0.08, wheelR)
		bs.slate.AddBox(lx-0.032, baseY, -hd+0.04, lx+0.032, baseY+0.048, hd-0.04)
	}
	bs.slate.AddBox(-hw+0.12, baseY+0.006, -0.045, hw-0.12, baseY+0.046, 0.045)

	// Twin chrome vertical support columns with rear brace bar.
	boxBot := 1.06
	boxTop := h - 0.06
	for _, sx := range []float64{-1, 1} {
		px := sx * (hw - 0.12)
		bs.chrome.AddCylinder(px, baseY+0.048, -0.02, 0.022, 0.022, boxBot-baseY+0.16, 12, true, true)
	}
	bs.stainless.AddBox(-hw+0.12, 0.52, -0.04, hw-0.12, 0.56, 0.00)

	// Lower laminate radiograph folder storage shelf with clinical vinyl trim & film sleeves.
	shelfY := 0.58
	bs.laminate.AddBox(-hw+0.10, shelfY, -hd+0.10, hw-0.10, shelfY+0.034, hd-0.08)
	bs.vinyl.AddBox(-hw+0.10, shelfY, hd-0.09, hw-0.10, shelfY+0.034, hd-0.072)
	for i := range 5 {
		fx := -hw + 0.24 + float64(i)*0.075
		bs.acrylic.AddBox(fx, shelfY+0.034, -0.12, fx+0.012, shelfY+0.34, 0.16)
		bs.wood.AddBox(fx+0.012, shelfY+0.034, -0.11, fx+0.022, shelfY+0.32, 0.15)
	}
	vtclAddMedicineJar(bs, hw-0.22, shelfY+0.034, 0.04, 0.04, 0.12, true)

	// Wide anodized dark-slate dual-bay X-ray illuminator cabinet.
	bs.slate.AddBox(-hw, boxBot, -0.11, hw, boxTop, 0.05)
	bs.stainless.AddBox(-hw-0.012, boxBot-0.012, -0.115, hw+0.012, boxBot+0.018, 0.065)
	bs.vinyl.AddBox(-hw-0.012, boxTop-0.025, -0.115, hw+0.012, boxTop+0.012, 0.062)

	// Bottom control strip with dimmer knobs & power indicator switch.
	ctrlY := boxBot + 0.045
	bs.laminate.AddBox(-hw+0.04, boxBot+0.018, 0.05, hw-0.04, ctrlY+0.032, 0.072)
	for _, kx := range []float64{-0.38, 0.0, 0.38} {
		bs.slate.AddCylinderBetween([3]float64{kx, ctrlY + 0.005, 0.072}, [3]float64{kx, ctrlY + 0.005, 0.094}, 0.016, 0.014, 12, true, true)
	}
	bs.accent.AddBox(hw-0.16, ctrlY-0.008, 0.072, hw-0.10, ctrlY+0.018, 0.088)

	// Dual glowing cool-white emissive lightbox viewing panels.
	scrBot := ctrlY + 0.048
	scrTop := boxTop - 0.065
	bayGap := 0.035
	bayW := (w - 0.12 - bayGap) * 0.5
	for bay := range 2 {
		bx0 := -hw + 0.06 + float64(bay)*(bayW+bayGap)
		bx1 := bx0 + bayW
		bcx := 0.5 * (bx0 + bx1)
		bcy := 0.5 * (scrBot + scrTop)

		// Glowing white diffuser panel.
		bs.light.AddBox(bx0, scrBot, 0.048, bx1, scrTop, 0.062)
		// Chrome top spring-roller film grip bar.
		bs.chrome.AddCylinderBetween([3]float64{bx0 + 0.02, scrTop - 0.015, 0.068}, [3]float64{bx1 - 0.02, scrTop - 0.015, 0.068}, 0.008, 0.008, 10, true, true)
		// Translucent radiograph film overlay & subtle dark-slate skeletal rib/spine motif.
		tilt := rng.RangeF(-0.02, 0.02)
		bs.acrylic.AddOrientedBox([3]float64{bcx, bcy, 0.067}, [3]float64{bayW * 0.84, (scrTop - scrBot) * 0.82, 0.003}, 0, 0, tilt)
		bs.slate.AddBox(bcx-0.010, bcy-0.20, 0.068, bcx+0.010, bcy+0.20, 0.071)
		for r := -2; r <= 2; r++ {
			ry := bcy + float64(r)*0.065
			span := 0.14 - math.Abs(float64(r))*0.018
			bs.slate.AddBox(bcx-span, ry-0.008, 0.068, bcx+span, ry+0.008, 0.071)
		}
	}
}

// -----------------------------------------------------------------------------
// 4. supply-cart: Mobile stainless & laminate veterinary treatment cart with
//    color-coded drawers, sharps bin, IV pole, acrylic jars & vitals monitor
// -----------------------------------------------------------------------------

func vtclBuildSupplyCart(bs *vtclBuilderSet, w, d, h float64, rng *vtclRNG) {
	hw, hd := w*0.5, d*0.5
	wheelR := 0.040
	cabBot := wheelR * 2.2
	cabTop := 0.90

	// 4 rubber swivel casters + corner rubber bumpers.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			vtclAddCaster(bs, sx*(hw-0.08), sz*(hd-0.08), wheelR)
			bs.rubber.AddCylinder(sx*(hw-0.02), cabBot-0.01, sz*(hd-0.02), 0.038, 0.038, 0.036, 12, true, true)
		}
	}

	// White laminate cart cabinet chassis with brushed stainless base frame.
	bs.stainless.AddBox(-hw+0.02, cabBot, -hd+0.02, hw-0.02, cabBot+0.032, hd-0.02)
	bs.laminate.AddBox(-hw+0.03, cabBot+0.032, -hd+0.03, hw-0.03, cabTop, hd-0.03)

	// 4 stacked drawers on front (+Z) with clinical vinyl accent headers & chrome pulls.
	drawAreaH := cabTop - (cabBot + 0.05)
	drawH := drawAreaH / 4.0
	for i := range 4 {
		y0 := cabBot + 0.045 + float64(i)*drawH
		y1 := y0 + drawH - 0.016
		bs.laminate.AddBox(-hw+0.05, y0, hd-0.03, hw-0.05, y1, hd-0.004)
		bs.vinyl.AddBox(-hw+0.05, y1-0.024, hd-0.004, hw-0.05, y1, hd+0.004)
		vtclAddDrawerPull(bs, 0, 0.5*(y0+y1), hd-0.004, w*0.42)
	}

	// Side-mounted chrome push handle on left (-X) & biohazard sharps bin on right (+X).
	bs.chrome.AddCylinderBetween([3]float64{-hw + 0.02, cabTop - 0.06, -hd + 0.08}, [3]float64{-hw - 0.07, cabTop - 0.02, -hd + 0.08}, 0.011, 0.011, 10, true, true)
	bs.chrome.AddCylinderBetween([3]float64{-hw + 0.02, cabTop - 0.06, hd - 0.08}, [3]float64{-hw - 0.07, cabTop - 0.02, hd - 0.08}, 0.011, 0.011, 10, true, true)
	bs.chrome.AddCylinderBetween([3]float64{-hw - 0.07, cabTop - 0.02, -hd + 0.07}, [3]float64{-hw - 0.07, cabTop - 0.02, hd - 0.07}, 0.012, 0.012, 10, true, true)

	bs.accent.AddBox(hw-0.02, cabBot+0.26, -0.11, hw+0.12, cabBot+0.54, 0.11)
	bs.laminate.AddBox(hw-0.02, cabBot+0.54, -0.115, hw+0.125, cabBot+0.575, 0.115)

	// Brushed stainless top work tray with 3-sided chrome wire guard rail.
	bs.stainless.AddBox(-hw+0.01, cabTop, -hd+0.01, hw-0.01, cabTop+0.026, hd-0.01)
	railY := cabTop + 0.085
	bs.chrome.AddCylinderBetween([3]float64{-hw + 0.04, railY, -hd + 0.04}, [3]float64{hw - 0.04, railY, -hd + 0.04}, 0.007, 0.007, 8, true, true)
	bs.chrome.AddCylinderBetween([3]float64{-hw + 0.04, railY, -hd + 0.04}, [3]float64{-hw + 0.04, railY, hd - 0.04}, 0.007, 0.007, 8, true, true)
	bs.chrome.AddCylinderBetween([3]float64{hw - 0.04, railY, -hd + 0.04}, [3]float64{hw - 0.04, railY, hd - 0.04}, 0.007, 0.007, 8, true, true)
	for _, pt := range [][2]float64{{-hw + 0.04, -hd + 0.04}, {hw - 0.04, -hd + 0.04}, {-hw + 0.04, hd - 0.04}, {hw - 0.04, hd - 0.04}} {
		bs.chrome.AddCylinder(pt[0], cabTop+0.026, pt[1], 0.007, 0.007, railY-(cabTop+0.026), 8, true, true)
	}

	// Top medical supplies: translucent acrylic jars, kidney dish & glowing vitals monitor.
	topY := cabTop + 0.026
	vtclAddMedicineJar(bs, -hw+0.14, topY, -0.10, 0.042, 0.13, false)
	vtclAddMedicineJar(bs, -hw+0.25, topY, -0.11, 0.036, 0.105, true)
	vtclAddMedicineJar(bs, -hw+0.18, topY, 0.06, 0.030, 0.085, true)
	bs.stainless.AddCylinder(0.02, topY, 0.08, 0.095, 0.105, 0.026, 16, true, true)

	// Compact veterinary vital-signs monitor on rear-right corner with glowing screen.
	monX := hw - 0.20 + rng.RangeF(-0.02, 0.02)
	bs.slate.AddBox(monX-0.13, topY, -hd+0.06, monX+0.13, h-0.02, -hd+0.17)
	bs.light.AddBox(monX-0.105, topY+0.045, -hd+0.168, monX+0.105, h-0.055, -hd+0.176)
	bs.accent.AddBox(monX+0.06, topY+0.014, -hd+0.168, monX+0.10, topY+0.030, -hd+0.178)
}

// -----------------------------------------------------------------------------
// 5. pet-scale: Walk-on brushed stainless veterinary floor scale with ribbed
//    non-slip dark rubber mat, sloped access ramps & glowing LED digital head
// -----------------------------------------------------------------------------

func vtclBuildPetScale(bs *vtclBuilderSet, w, d, h float64, rng *vtclRNG) {
	hw, hd := w*0.5, d*0.5
	deckH := 0.068

	// 4 rubber load-cell feet + brushed stainless weighing platform.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.rubber.AddCylinder(sx*(hw-0.08), 0, sz*(hd-0.07), 0.032, 0.034, 0.020, 12, true, true)
		}
	}
	bs.stainless.AddBox(-hw, 0.020, -hd, hw, deckH, hd)
	bs.vinyl.AddBox(-hw-0.008, 0.024, -hd-0.008, hw+0.008, 0.044, hd+0.008)

	// Gently sloped stainless entry lip along front (+Z).
	bs.stainless.AddOrientedBox([3]float64{0, 0.034, hd + 0.055}, [3]float64{w * 0.94, 0.016, 0.13}, 0.34, 0, 0)

	// Textured non-slip dark rubber weighing mat with transverse traction ribs.
	bs.rubber.AddBox(-hw+0.04, deckH, -hd+0.04, hw-0.04, deckH+0.016, hd-0.04)
	ribs := 9
	for i := range ribs {
		rx := -hw + 0.10 + (w-0.20)*float64(i)/float64(ribs-1)
		bs.rubber.AddBox(rx-0.012, deckH+0.016, -hd+0.07, rx+0.012, deckH+0.022, hd-0.07)
	}

	// Rear chrome tubular display column rising from back-left/center bracket.
	colX := rng.RangeF(-0.04, 0.04)
	colZ := -hd + 0.055
	bs.slate.AddBox(colX-0.06, deckH, colZ-0.04, colX+0.06, deckH+0.06, colZ+0.04)
	bs.chrome.AddCylinder(colX, deckH+0.06, colZ, 0.022, 0.020, h-deckH-0.22, 14, true, true)

	// Angled dark-slate digital weight indicator head with glowing LED screen & tare keys.
	headY := h - 0.10
	bs.slate.AddOrientedBox([3]float64{colX, headY, colZ + 0.045}, [3]float64{0.34, 0.18, 0.075}, -0.32, 0, 0)
	bs.laminate.AddOrientedBox([3]float64{colX, headY, colZ + 0.080}, [3]float64{0.31, 0.15, 0.012}, -0.32, 0, 0)
	bs.light.AddOrientedBox([3]float64{colX, headY + 0.024, colZ + 0.087}, [3]float64{0.25, 0.072, 0.008}, -0.32, 0, 0)
	for i := range 4 {
		bx := colX - 0.09 + float64(i)*0.06
		if i == 3 {
			bs.accent.AddOrientedBox([3]float64{bx, headY - 0.042, colZ + 0.092}, [3]float64{0.038, 0.024, 0.012}, -0.32, 0, 0)
		} else {
			bs.vinyl.AddOrientedBox([3]float64{bx, headY - 0.042, colZ + 0.092}, [3]float64{0.038, 0.024, 0.012}, -0.32, 0, 0)
		}
	}
}

// -----------------------------------------------------------------------------
// 6. reception-desk: Veterinary clinic check-in reception counter with wood-slat
//    front, backlit cross emblem, acrylic sneeze guard, treat jar & workstation
// -----------------------------------------------------------------------------

func vtclBuildReceptionDesk(bs *vtclBuilderSet, w, d, h float64, rng *vtclRNG) {
	hw, hd := w*0.5, d*0.5
	deskY := 0.78
	ledgeY := 1.08

	// Recessed clinical vinyl kickplate plinth + white laminate wrap-around counter shell.
	bs.vinyl.AddBox(-hw+0.04, 0, -hd+0.04, hw-0.04, 0.10, hd-0.04)
	bs.laminate.AddBox(-hw, 0.10, hd-0.12, hw, ledgeY, hd)
	bs.laminate.AddBox(-hw, 0.10, -hd, -hw+0.10, ledgeY, hd)
	bs.laminate.AddBox(hw-0.10, 0.10, -hd, hw, ledgeY, hd)

	// Warm wood-accent vertical slatted front fascia on +Z.
	slats := 18
	slatSpan := w - 0.24
	for i := range slats {
		sx := -hw + 0.12 + slatSpan*float64(i)/float64(slats-1)
		bs.wood.AddBox(sx-0.016, 0.14, hd, sx+0.016, ledgeY-0.04, hd+0.024)
	}

	// Front backlit veterinary cross sign plaque centered on reception fascia.
	bs.laminate.AddBox(-0.24, 0.44, hd+0.020, 0.24, 0.86, hd+0.042)
	bs.light.AddBox(-0.21, 0.47, hd+0.040, 0.21, 0.83, hd+0.048)
	bs.accent.AddBox(-0.045, 0.54, hd+0.046, 0.045, 0.76, hd+0.056)
	bs.accent.AddBox(-0.11, 0.605, hd+0.046, 0.11, 0.695, hd+0.056)

	// Wood-accent raised check-in transaction ledge & interior staff work desktop.
	bs.wood.AddBox(-hw-0.03, ledgeY, hd-0.30, hw+0.03, ledgeY+0.042, hd+0.05)
	bs.laminate.AddBox(-hw+0.10, deskY-0.035, -hd+0.02, hw-0.10, deskY, hd-0.12)

	// Under-counter staff drawer pedestal on right side.
	bs.laminate.AddBox(hw-0.58, 0.10, -hd+0.06, hw-0.12, deskY-0.035, hd-0.16)
	for i := range 3 {
		dy0 := 0.14 + float64(i)*0.195
		bs.vinyl.AddBox(hw-0.56, dy0+0.15, -hd+0.045, hw-0.14, dy0+0.175, -hd+0.06)
		bs.chrome.AddCylinderBetween([3]float64{hw - 0.42, dy0 + 0.09, -hd + 0.04}, [3]float64{hw - 0.28, dy0 + 0.09, -hd + 0.04}, 0.006, 0.006, 8, true, true)
	}

	// Translucent acrylic sneeze guard screen in chrome standoffs along top transaction ledge.
	guardTop := h
	bs.acrylic.AddBox(-hw*0.58, ledgeY+0.042, hd-0.12, hw*0.58, guardTop, hd-0.106)
	for _, gx := range []float64{-hw * 0.52, 0, hw * 0.52} {
		bs.chrome.AddCylinder(gx, ledgeY+0.042, hd-0.113, 0.014, 0.014, 0.07, 10, true, true)
	}

	// Countertop pet-treat acrylic jar & check-in clipboard.
	vtclAddMedicineJar(bs, hw-0.28, ledgeY+0.042, hd-0.10, 0.068, 0.18, false)
	bs.wood.AddOrientedBox([3]float64{-hw + 0.34, ledgeY + 0.050, hd - 0.12}, [3]float64{0.22, 0.010, 0.16}, 0, rng.RangeF(-0.22, 0.22), 0)

	// Staff-side computer workstation with glowing appointment monitor & keyboard.
	monX := -0.22
	bs.slate.AddBox(monX-0.08, deskY, 0.02, monX+0.08, deskY+0.02, 0.14)
	bs.slate.AddBox(monX-0.025, deskY+0.02, 0.06, monX+0.025, deskY+0.16, 0.10)
	bs.slate.AddBox(monX-0.24, deskY+0.12, 0.04, monX+0.24, deskY+0.42, 0.075)
	bs.light.AddBox(monX-0.22, deskY+0.14, 0.032, monX+0.22, deskY+0.40, 0.042)
	bs.slate.AddBox(monX-0.19, deskY, -0.24, monX+0.19, deskY+0.018, -0.10)
}

// -----------------------------------------------------------------------------
// 7. grooming-tub: Elevated brushed stainless veterinary hydrotherapy & bathing
//    tub with rubber grate, walk-up ramp, restraint arm, sprayer & task light
// -----------------------------------------------------------------------------

func vtclBuildGroomingTub(bs *vtclBuilderSet, w, d, h float64, rng *vtclRNG) {
	hw, hd := w*0.5, d*0.5
	tubFloorY := 0.72
	tubRimY := 1.18
	splashTopY := h - 0.08

	// 4 stainless tubular legs with rubber feet & lower cross-bracing.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx, lz := sx*(hw-0.08), sz*(hd-0.08)
			bs.rubber.AddCylinder(lx, 0, lz, 0.032, 0.032, 0.025, 10, true, true)
			bs.stainless.AddCylinder(lx, 0.025, lz, 0.024, 0.024, tubFloorY-0.025, 12, true, true)
		}
	}
	bs.stainless.AddCylinderBetween([3]float64{-hw + 0.08, 0.24, -hd + 0.08}, [3]float64{hw - 0.08, 0.24, -hd + 0.08}, 0.016, 0.016, 10, true, true)
	bs.stainless.AddCylinderBetween([3]float64{-hw + 0.08, 0.24, -hd + 0.08}, [3]float64{-hw + 0.08, 0.24, hd - 0.08}, 0.016, 0.016, 10, true, true)
	bs.stainless.AddCylinderBetween([3]float64{hw - 0.08, 0.24, -hd + 0.08}, [3]float64{hw - 0.08, 0.24, hd - 0.08}, 0.016, 0.016, 10, true, true)

	// Deep stainless steel tub basin: bottom, rear wall, side walls, front wall with access cutout.
	bs.stainless.AddBox(-hw, tubFloorY-0.04, -hd, hw, tubFloorY, hd)
	bs.stainless.AddBox(-hw, tubFloorY, -hd, hw, splashTopY, -hd+0.038)
	bs.stainless.AddBox(-hw, tubFloorY, -hd, -hw+0.038, splashTopY-0.14, hd)
	bs.stainless.AddBox(hw-0.038, tubFloorY, -hd, hw, splashTopY-0.14, hd)
	// Front tub apron with sliding pet-entry door on left side.
	bs.stainless.AddBox(-hw, tubFloorY, hd-0.038, -0.06, tubRimY-0.08, hd)
	bs.stainless.AddBox(-0.06, tubFloorY, hd-0.038, hw, tubRimY, hd)
	bs.vinyl.AddBox(-hw-0.006, tubRimY-0.02, hd-0.044, hw+0.006, tubRimY+0.016, hd+0.008)

	// Raised non-slip dark rubber floor grate inside tub + chrome center drain.
	for i := range 7 {
		gz := -hd + 0.10 + (d-0.20)*float64(i)/6.0
		bs.rubber.AddBox(-hw+0.07, tubFloorY+0.015, gz-0.024, hw-0.07, tubFloorY+0.035, gz+0.024)
	}
	bs.chrome.AddCylinder(0.28, tubFloorY+0.001, 0, 0.055, 0.055, 0.012, 16, true, true)

	// Retractable slatted walk-up pet ramp angled from front-left access door to floor.
	rampLen := 0.88
	rampCenter := [3]float64{-hw*0.5 + 0.04, tubFloorY * 0.48, hd + 0.34}
	bs.stainless.AddOrientedBox(rampCenter, [3]float64{0.44, 0.032, rampLen}, 0.72, 0, 0)
	bs.rubber.AddOrientedBox([3]float64{rampCenter[0], rampCenter[1] + 0.016, rampCenter[2] + 0.012}, [3]float64{0.38, 0.014, rampLen * 0.92}, 0.72, 0, 0)

	// Chrome gooseneck faucet, mixing valve & coiled rubber sprayer hose on rear splashback.
	fx := 0.36 + rng.RangeF(-0.04, 0.04)
	bs.chrome.AddBox(fx-0.09, tubRimY+0.08, -hd+0.038, fx+0.09, tubRimY+0.15, -hd+0.088)
	bs.chrome.AddCylinderBetween([3]float64{fx, tubRimY + 0.14, -hd + 0.07}, [3]float64{fx, tubRimY + 0.30, -hd + 0.11}, 0.012, 0.011, 10, true, true)
	bs.chrome.AddCylinderBetween([3]float64{fx, tubRimY + 0.30, -hd + 0.11}, [3]float64{fx, tubRimY + 0.24, -hd + 0.24}, 0.011, 0.010, 10, true, true)
	bs.rubber.AddTorus([3]float64{fx + 0.14, tubRimY + 0.02, -hd + 0.09}, 0.075, 0.010, 16, 6, 0, 0, 0)

	// Overhead chrome restraint bar with dual tie rings.
	barY := splashTopY - 0.04
	bs.chrome.AddCylinderBetween([3]float64{-hw + 0.14, barY, -hd + 0.04}, [3]float64{-hw + 0.14, barY, 0.04}, 0.011, 0.011, 10, true, true)
	bs.chrome.AddCylinderBetween([3]float64{hw - 0.14, barY, -hd + 0.04}, [3]float64{hw - 0.14, barY, 0.04}, 0.011, 0.011, 10, true, true)
	bs.chrome.AddCylinderBetween([3]float64{-hw + 0.14, barY, 0.04}, [3]float64{hw - 0.14, barY, 0.04}, 0.012, 0.012, 10, true, true)
	for _, rx := range []float64{-0.28, 0.28} {
		bs.chrome.AddTorus([3]float64{rx, barY - 0.024, 0.04}, 0.022, 0.005, 14, 6, math.Pi*0.5, 0, 0)
	}

	// Stainless shampoo caddy on left splashback holding acrylic & accent bottles.
	bs.stainless.AddBox(-hw+0.08, tubRimY+0.06, -hd+0.038, -hw+0.44, tubRimY+0.12, -hd+0.16)
	vtclAddMedicineJar(bs, -hw+0.16, tubRimY+0.12, -hd+0.10, 0.034, 0.15, true)
	vtclAddMedicineJar(bs, -hw+0.26, tubRimY+0.12, -hd+0.10, 0.032, 0.13, false)
	vtclAddMedicineJar(bs, -hw+0.36, tubRimY+0.12, -hd+0.10, 0.034, 0.14, true)

	// Waterproof overhead cool-white LED grooming task bar along top splashback lip.
	bs.slate.AddBox(-hw+0.18, splashTopY, -hd+0.01, hw-0.18, h, -hd+0.11)
	bs.light.AddBox(-hw+0.22, splashTopY-0.012, -hd+0.03, hw-0.22, splashTopY+0.006, -hd+0.095)
}

// -----------------------------------------------------------------------------
// 8. vet-exam-room: Assembled veterinary clinic exam room combining exam table,
//    kennel bank, X-ray lightbox, supply cart, pet scale, grooming tub & desk
// -----------------------------------------------------------------------------

func vtclBuildVetExamRoom(bs *vtclBuilderSet, w, d, h float64, rng *vtclRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.12
	wallT := 0.18

	// Hygienic clinic floor deck with clinical vinyl cove perimeter baseboard.
	bs.laminate.AddBox(-hw, 0, -hd, hw, floorH, hd)
	bs.vinyl.AddBox(-hw+0.18, floorH, -hd+0.18, hw-0.18, floorH+0.008, -hd+0.24)
	bs.vinyl.AddBox(-hw+0.18, floorH, hd-0.24, hw-0.18, floorH+0.008, hd-0.18)

	// L-shaped rear (-Z) and left (-X) clinic walls with clinical vinyl wainscot trim.
	bs.laminate.AddBox(-hw, floorH, -hd, hw, h, -hd+wallT)
	bs.laminate.AddBox(-hw, floorH, -hd+wallT, -hw+wallT, h, hd)
	bs.vinyl.AddBox(-hw+wallT, floorH, -hd+wallT, hw, floorH+0.14, -hd+wallT+0.018)
	bs.vinyl.AddBox(-hw+wallT, floorH+1.10, -hd+wallT, hw, floorH+1.18, -hd+wallT+0.016)
	bs.vinyl.AddBox(-hw+wallT, floorH, -hd+wallT, -hw+wallT+0.018, floorH+0.14, hd)
	bs.vinyl.AddBox(-hw+wallT, floorH+1.10, -hd+wallT, -hw+wallT+0.016, floorH+1.18, hd)

	// Upper wall-mounted laminate medicine cabinets on rear wall + ceiling LED troffer lights.
	bs.laminate.AddBox(-1.10, 2.08, -hd+wallT, 1.10, 2.74, -hd+wallT+0.36)
	for i := range 3 {
		cx0 := -1.06 + float64(i)*0.71
		bs.acrylic.AddBox(cx0+0.05, 2.16, -hd+wallT+0.355, cx0+0.64, 2.66, -hd+wallT+0.37)
		bs.chrome.AddCylinder(cx0+0.61, 2.34, -hd+wallT+0.38, 0.007, 0.007, 0.12, 8, true, true)
	}
	// Recessed overhead ceiling troffer light panels floating at clinic ceiling height.
	for _, lx := range []float64{-1.45, 1.45} {
		bs.slate.AddBox(lx-0.65, h-0.06, -0.55, lx+0.65, h, 0.55)
		bs.light.AddBox(lx-0.58, h-0.072, -0.48, lx+0.58, h-0.056, 0.48)
	}

	// 1. Hero hydraulic stainless exam table centered in the room.
	var examTable vtclBuilderSet
	vtclBuildExamTable(&examTable, 1.56, 0.78, 1.88, rng)
	vtclAppendSet(bs, &examTable, [3]float64{0.10, floorH, -0.10}, 0, 0.04, 0, 1.0)

	// 2. Mobile supply cart angled beside the exam table.
	var cart vtclBuilderSet
	vtclBuildSupplyCart(&cart, 0.94, 0.58, 1.18, rng)
	vtclAppendSet(bs, &cart, [3]float64{1.65, floorH, -0.35}, 0, -0.38, 0, 1.0)

	// 3. Dual-bay X-ray radiograph lightbox against the rear wall.
	var xray vtclBuilderSet
	vtclBuildXrayLightbox(&xray, 1.38, 0.56, 1.92, rng)
	vtclAppendSet(bs, &xray, [3]float64{-0.15, floorH, -hd + 0.54}, 0, 0, 0, 1.0)

	// 4. Two-tier kennel bank along the left wall.
	var kennel vtclBuilderSet
	vtclBuildKennelBank(&kennel, 1.84, 0.82, 2.02, rng)
	vtclAppendSet(bs, &kennel, [3]float64{-hw + 0.64, floorH, -0.85}, 0, math.Pi*0.5, 0, 1.0)

	// 5. Walk-in grooming & hydrotherapy tub in rear-right wet-prep corner.
	var tub vtclBuilderSet
	vtclBuildGroomingTub(&tub, 1.52, 0.78, 1.72, rng)
	vtclAppendSet(bs, &tub, [3]float64{2.45, floorH, -hd + 0.62}, 0, 0, 0, 1.0)

	// 6. Walk-on pet scale near the front-right intake zone.
	var scale vtclBuilderSet
	vtclBuildPetScale(&scale, 1.14, 0.68, 1.08, rng)
	vtclAppendSet(bs, &scale, [3]float64{2.15, floorH, 1.55}, 0, -0.25, 0, 1.0)

	// 7. Compact intake / check-in reception counter along front-left bay.
	var desk vtclBuilderSet
	vtclBuildReceptionDesk(&desk, 2.40, 0.92, 1.24, rng)
	vtclAppendSet(bs, &desk, [3]float64{-1.85, floorH, 1.75}, 0, 0.18, 0, 0.86)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with veterinary clinic lighting
// -----------------------------------------------------------------------------

// BuildVetclinicSceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated veterinary clinic prop GLB asset under style-matched clinic lighting.
func BuildVetclinicSceneDoc(glbRelPath string, report VetclinicReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.8, radius*2.40)

	az := 0.48
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.05, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := vtclLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := vtclResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = vtclResolveStyle(DefaultVetclinicStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(180.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.05)
	fogMaxOp := float32(0.28)

	modelID := "vetclinic_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    vtclRoundF32(camX),
			Y:    vtclRoundF32(camY),
			PosZ: vtclRoundF32(camZ),
			RotX: vtclRoundF32(camPitch),
			RotY: vtclRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "clinic_key",
			Name: "Clinic Key Light",
			X:    vtclRoundF32(cx - dist*0.58),
			Y:    vtclRoundF32(cy + dist*1.12),
			PosZ: vtclRoundF32(cz + dist*0.64),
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
			ID:   "clinic_fill",
			Name: "Clinic Fill Light",
			X:    vtclRoundF32(cx + spanX*0.72),
			Y:    vtclRoundF32(max(1.8, spanY*0.88)),
			PosZ: vtclRoundF32(cz - spanZ*0.52),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     vtclRoundF32(max(14.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Vetclinic " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Vetclinic - " + report.Type,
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

// BuildVetclinicSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated veterinary clinic asset.
func BuildVetclinicSceneYAML(glbRelPath string, report VetclinicReport) ([]byte, error) {
	doc := BuildVetclinicSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate vetclinic scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode vetclinic scene: %w", err)
	}
	return raw, nil
}

func vtclLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(vtclClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func vtclRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
