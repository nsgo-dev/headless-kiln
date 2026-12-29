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

// Supported procedural vintage apothecary and pharmacy prop presets for BuildPharmacy.
const (
	PharmacyTypeApothecaryChest   = "apothecary-chest"
	PharmacyTypeDispensaryCounter = "dispensary-counter"
	PharmacyTypeMortarStation     = "mortar-station"
	PharmacyTypeTinctureShelf     = "tincture-shelf"
	PharmacyTypeBalanceScale      = "balance-scale"
	PharmacyTypeHerbDryingRack    = "herb-drying-rack"
	PharmacyTypeGlassVitrine      = "glass-vitrine"
	PharmacyTypeVintagePharmacy   = "vintage-pharmacy"
)

// Supported material and lighting styles for BuildPharmacy.
const (
	PharmacyStyleVictorianWalnut  = "victorian-walnut"
	PharmacyStyleEdwardianCream   = "edwardian-cream"
	PharmacyStyleEmeraldChemist   = "emerald-chemist"
	PharmacyStyleModernDispensary = "modern-dispensary"
)

// Defaults for procedural vintage apothecary and pharmacy asset generation.
const (
	DefaultPharmacyType  = PharmacyTypeApothecaryChest
	DefaultPharmacyStyle = PharmacyStyleVictorianWalnut
	DefaultPharmacySeed  = int64(1)
)

// PharmacyTypes returns all 8 supported pharmacy prop presets in canonical order.
func PharmacyTypes() []string {
	return []string{
		PharmacyTypeApothecaryChest,
		PharmacyTypeDispensaryCounter,
		PharmacyTypeMortarStation,
		PharmacyTypeTinctureShelf,
		PharmacyTypeBalanceScale,
		PharmacyTypeHerbDryingRack,
		PharmacyTypeGlassVitrine,
		PharmacyTypeVintagePharmacy,
	}
}

// PharmacyStyles returns all 4 supported pharmacy styles in canonical order.
func PharmacyStyles() []string {
	return []string{
		PharmacyStyleVictorianWalnut,
		PharmacyStyleEdwardianCream,
		PharmacyStyleEmeraldChemist,
		PharmacyStyleModernDispensary,
	}
}

// PharmacyOptions configures procedural vintage apothecary and pharmacy prop
// generation. Generated assets rest flush on y = 0 with deterministic geometry,
// clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type PharmacyOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// PharmacyReport summarizes a generated procedural pharmacy prop asset.
type PharmacyReport struct {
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

type phrmDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func phrmDefaultDims(preset string) (phrmDefaults, bool) {
	switch preset {
	case PharmacyTypeApothecaryChest:
		return phrmDefaults{Width: 1.90, Depth: 0.56, Height: 2.30}, true
	case PharmacyTypeDispensaryCounter:
		return phrmDefaults{Width: 2.40, Depth: 0.88, Height: 1.38}, true
	case PharmacyTypeMortarStation:
		return phrmDefaults{Width: 1.35, Depth: 0.78, Height: 1.42}, true
	case PharmacyTypeTinctureShelf:
		return phrmDefaults{Width: 1.85, Depth: 0.44, Height: 2.35}, true
	case PharmacyTypeBalanceScale:
		return phrmDefaults{Width: 0.76, Depth: 0.46, Height: 0.86}, true
	case PharmacyTypeHerbDryingRack:
		return phrmDefaults{Width: 1.55, Depth: 0.72, Height: 2.10}, true
	case PharmacyTypeGlassVitrine:
		return phrmDefaults{Width: 1.30, Depth: 0.62, Height: 2.28}, true
	case PharmacyTypeVintagePharmacy:
		return phrmDefaults{Width: 7.40, Depth: 5.80, Height: 3.20}, true
	default:
		return phrmDefaults{}, false
	}
}

type phrmStyleSpec struct {
	woodRGB       [3]float32
	woodRough     float32
	brassRGB      [3]float32
	brassRough    float32
	brassMetal    float32
	marbleRGB     [3]float32
	ceramicRGB    [3]float32
	cobaltRGB     [3]float32
	amberRGB      [3]float32
	emeraldRGB    [3]float32
	vitrineRGB    [3]float32
	botanicalRGB  [3]float32
	parchmentRGB  [3]float32
	corkRGB       [3]float32
	lampRGB       [3]float32
	lampGain      float32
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

func phrmResolveStyle(name string) (string, phrmStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultPharmacyStyle
	}
	switch s {
	case PharmacyStyleVictorianWalnut:
		return s, phrmStyleSpec{
			woodRGB:       [3]float32{0.24, 0.13, 0.08},
			woodRough:     0.44,
			brassRGB:      [3]float32{0.78, 0.60, 0.24},
			brassRough:    0.26,
			brassMetal:    0.94,
			marbleRGB:     [3]float32{0.91, 0.89, 0.86},
			ceramicRGB:    [3]float32{0.94, 0.92, 0.87},
			cobaltRGB:     [3]float32{0.10, 0.24, 0.72},
			amberRGB:      [3]float32{0.68, 0.34, 0.08},
			emeraldRGB:    [3]float32{0.10, 0.46, 0.26},
			vitrineRGB:    [3]float32{0.84, 0.91, 0.90},
			botanicalRGB:  [3]float32{0.28, 0.36, 0.20},
			parchmentRGB:  [3]float32{0.89, 0.82, 0.67},
			corkRGB:       [3]float32{0.56, 0.39, 0.24},
			lampRGB:       [3]float32{1.00, 0.78, 0.44},
			lampGain:      3.8,
			skyZenith:     "#1c1512",
			skyHorizon:    "#3d2e24",
			skyGround:     "#16100d",
			fogColor:      "#2b2019",
			keyHex:        "#ffe8c8",
			fillHex:       "#ffbe78",
			ambientHex:    "#4a382c",
			keyIntensity:  2.25,
			fillIntensity: 1.05,
			ambientInt:    0.42,
			iblInt:        0.52,
			fogDensity:    0.0028,
		}, nil
	case PharmacyStyleEdwardianCream:
		return s, phrmStyleSpec{
			woodRGB:       [3]float32{0.84, 0.79, 0.69},
			woodRough:     0.38,
			brassRGB:      [3]float32{0.84, 0.70, 0.38},
			brassRough:    0.22,
			brassMetal:    0.92,
			marbleRGB:     [3]float32{0.94, 0.93, 0.91},
			ceramicRGB:    [3]float32{0.96, 0.95, 0.92},
			cobaltRGB:     [3]float32{0.14, 0.34, 0.78},
			amberRGB:      [3]float32{0.74, 0.42, 0.14},
			emeraldRGB:    [3]float32{0.14, 0.54, 0.36},
			vitrineRGB:    [3]float32{0.88, 0.94, 0.95},
			botanicalRGB:  [3]float32{0.34, 0.43, 0.25},
			parchmentRGB:  [3]float32{0.92, 0.87, 0.76},
			corkRGB:       [3]float32{0.62, 0.45, 0.29},
			lampRGB:       [3]float32{1.00, 0.88, 0.66},
			lampGain:      3.4,
			skyZenith:     "#2b3036",
			skyHorizon:    "#605c54",
			skyGround:     "#262320",
			fogColor:      "#45413b",
			keyHex:        "#fff4e2",
			fillHex:       "#dbe6f2",
			ambientHex:    "#686258",
			keyIntensity:  2.45,
			fillIntensity: 1.15,
			ambientInt:    0.48,
			iblInt:        0.58,
			fogDensity:    0.0020,
		}, nil
	case PharmacyStyleEmeraldChemist:
		return s, phrmStyleSpec{
			woodRGB:       [3]float32{0.09, 0.24, 0.17},
			woodRough:     0.40,
			brassRGB:      [3]float32{0.82, 0.63, 0.22},
			brassRough:    0.24,
			brassMetal:    0.95,
			marbleRGB:     [3]float32{0.90, 0.87, 0.80},
			ceramicRGB:    [3]float32{0.93, 0.90, 0.83},
			cobaltRGB:     [3]float32{0.08, 0.20, 0.68},
			amberRGB:      [3]float32{0.72, 0.36, 0.06},
			emeraldRGB:    [3]float32{0.08, 0.56, 0.30},
			vitrineRGB:    [3]float32{0.80, 0.90, 0.86},
			botanicalRGB:  [3]float32{0.26, 0.39, 0.22},
			parchmentRGB:  [3]float32{0.87, 0.80, 0.64},
			corkRGB:       [3]float32{0.52, 0.35, 0.20},
			lampRGB:       [3]float32{1.00, 0.74, 0.36},
			lampGain:      4.2,
			skyZenith:     "#0d1a15",
			skyHorizon:    "#213c31",
			skyGround:     "#0e1713",
			fogColor:      "#182b23",
			keyHex:        "#ffe4b8",
			fillHex:       "#82c4a4",
			ambientHex:    "#2f4a3d",
			keyIntensity:  2.20,
			fillIntensity: 1.00,
			ambientInt:    0.40,
			iblInt:        0.48,
			fogDensity:    0.0030,
		}, nil
	case PharmacyStyleModernDispensary:
		return s, phrmStyleSpec{
			woodRGB:       [3]float32{0.48, 0.30, 0.18},
			woodRough:     0.36,
			brassRGB:      [3]float32{0.76, 0.74, 0.68},
			brassRough:    0.28,
			brassMetal:    0.90,
			marbleRGB:     [3]float32{0.95, 0.95, 0.94},
			ceramicRGB:    [3]float32{0.97, 0.97, 0.96},
			cobaltRGB:     [3]float32{0.12, 0.36, 0.84},
			amberRGB:      [3]float32{0.70, 0.38, 0.10},
			emeraldRGB:    [3]float32{0.12, 0.58, 0.42},
			vitrineRGB:    [3]float32{0.90, 0.95, 0.97},
			botanicalRGB:  [3]float32{0.30, 0.44, 0.24},
			parchmentRGB:  [3]float32{0.94, 0.92, 0.86},
			corkRGB:       [3]float32{0.60, 0.44, 0.28},
			lampRGB:       [3]float32{0.96, 0.95, 0.88},
			lampGain:      3.2,
			skyZenith:     "#242c34",
			skyHorizon:    "#58646e",
			skyGround:     "#22262a",
			fogColor:      "#3c444c",
			keyHex:        "#ffffff",
			fillHex:       "#cce0f4",
			ambientHex:    "#5c6670",
			keyIntensity:  2.55,
			fillIntensity: 1.20,
			ambientInt:    0.50,
			iblInt:        0.62,
			fogDensity:    0.0018,
		}, nil
	default:
		return "", phrmStyleSpec{}, fmt.Errorf("scene: unsupported pharmacy style %q (want one of: %s)", name, strings.Join(PharmacyStyles(), ", "))
	}
}

type phrmResolvedOpts struct {
	preset  string
	style   string
	palette phrmStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims phrmDefaults
	seed    int64
}

func phrmIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func phrmResolveOptions(opts PharmacyOptions) (phrmResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultPharmacyType
	}
	defs, ok := phrmDefaultDims(preset)
	if !ok {
		return phrmResolvedOpts{}, fmt.Errorf("scene: unsupported pharmacy type %q (want one of: %s)", opts.Type, strings.Join(PharmacyTypes(), ", "))
	}

	styleName, pal, err := phrmResolveStyle(opts.Style)
	if err != nil {
		return phrmResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !phrmIsPosFinite(w) {
		return phrmResolvedOpts{}, fmt.Errorf("scene: pharmacy width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !phrmIsPosFinite(d) {
		return phrmResolvedOpts{}, fmt.Errorf("scene: pharmacy depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !phrmIsPosFinite(h) {
		return phrmResolvedOpts{}, fmt.Errorf("scene: pharmacy height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultPharmacySeed
	}

	return phrmResolvedOpts{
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

// phrmRNG is a deterministic xorshift64* PRNG for pharmacy prop generation.
type phrmRNG struct {
	state uint64
}

func phrmNewRNG(seed int64) *phrmRNG {
	s := uint64(seed) ^ 0x5048524d41504f54
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &phrmRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *phrmRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *phrmRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *phrmRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

func (r *phrmRNG) IntN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// phrmMeshBuilder accumulates geometry for one PBR material slot.
type phrmMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type phrmBuilderSet struct {
	walnut     phrmMeshBuilder
	brass      phrmMeshBuilder
	marble     phrmMeshBuilder
	ceramic    phrmMeshBuilder
	cobalt     phrmMeshBuilder
	amber      phrmMeshBuilder
	emerald    phrmMeshBuilder
	vitrine    phrmMeshBuilder
	botanicals phrmMeshBuilder
	parchment  phrmMeshBuilder
	cork       phrmMeshBuilder
	warmLight  phrmMeshBuilder
}

func (bs *phrmBuilderSet) AllBuilders() []*phrmMeshBuilder {
	return []*phrmMeshBuilder{
		&bs.walnut,
		&bs.brass,
		&bs.marble,
		&bs.ceramic,
		&bs.cobalt,
		&bs.amber,
		&bs.emerald,
		&bs.vitrine,
		&bs.botanicals,
		&bs.parchment,
		&bs.cork,
		&bs.warmLight,
	}
}

func (bs *phrmBuilderSet) glassSlot(kind int) *phrmMeshBuilder {
	switch kind % 3 {
	case 0:
		return &bs.cobalt
	case 1:
		return &bs.amber
	default:
		return &bs.emerald
	}
}

func phrmClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func phrmVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func phrmVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func phrmVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func phrmVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func phrmVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func phrmVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func phrmVecNorm(a [3]float64) [3]float64 {
	l := phrmVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func phrmToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func phrmRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func phrmPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *phrmMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := phrmVecSub(c, a)
	ac := phrmVecSub(d, a)
	cr := phrmVecCross(ab, ac)
	if phrmVecLen(cr) < 1e-12 {
		return
	}
	n := phrmVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := phrmToVec3(n)
	b.Pos = append(b.Pos, phrmToVec3(a), phrmToVec3(c), phrmToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		phrmPlanarUV(a, n, uvScale),
		phrmPlanarUV(c, n, uvScale),
		phrmPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *phrmMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := phrmVecSub(c, a)
	ad := phrmVecSub(e, a)
	cr := phrmVecCross(ab, ad)
	if phrmVecLen(cr) < 1e-12 {
		cr = phrmVecCross(phrmVecSub(d, c), phrmVecSub(e, c))
		if phrmVecLen(cr) < 1e-12 {
			return
		}
	}
	n := phrmVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := phrmToVec3(n)
	b.Pos = append(b.Pos, phrmToVec3(a), phrmToVec3(c), phrmToVec3(d), phrmToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		phrmPlanarUV(a, n, uvScale),
		phrmPlanarUV(c, n, uvScale),
		phrmPlanarUV(d, n, uvScale),
		phrmPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *phrmMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *phrmMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return phrmVecAdd(center, phrmRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *phrmMeshBuilder) AddBeamBetween(a, c [3]float64, w, h float64) {
	dir := phrmVecSub(c, a)
	length := phrmVecLen(dir)
	if length < 1e-6 {
		return
	}
	fwd := phrmVecScale(dir, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(phrmVecDot(fwd, up)) > 0.96 {
		up = [3]float64{1, 0, 0}
	}
	right := phrmVecNorm(phrmVecCross(fwd, up))
	orthoUp := phrmVecNorm(phrmVecCross(right, fwd))

	hw, hh := w*0.5, h*0.5
	pt := func(base [3]float64, sx, sy float64) [3]float64 {
		return phrmVecAdd(base, phrmVecAdd(phrmVecScale(right, sx), phrmVecScale(orthoUp, sy)))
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

func (b *phrmMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

		n0 := phrmVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := phrmVecNorm([3]float64{c1 * nr, ny, s1 * nr})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		v0 := float32(0)
		v1 := float32(height)

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, phrmToVec3(p00), phrmToVec3(p01), phrmToVec3(p11), phrmToVec3(p10))
			b.Nrm = append(b.Nrm, phrmToVec3(n0), phrmToVec3(n0), phrmToVec3(n1), phrmToVec3(n1))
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

func (b *phrmMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	dir := phrmVecSub(c, a)
	length := phrmVecLen(dir)
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := phrmVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(phrmVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := phrmVecNorm(phrmVecCross(ref, axis))
	vAxis := phrmVecNorm(phrmVecCross(axis, uAxis))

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
		return phrmVecAdd(base, phrmVecAdd(phrmVecScale(uAxis, r*ca), phrmVecScale(vAxis, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := phrmVecAdd(phrmVecScale(uAxis, ca*nr), phrmVecScale(vAxis, sa*nr))
		return phrmVecNorm(phrmVecAdd(radial, phrmVecScale(axis, na)))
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
			b.Pos = append(b.Pos, phrmToVec3(p00), phrmToVec3(p10), phrmToVec3(p11), phrmToVec3(p01))
			b.Nrm = append(b.Nrm, phrmToVec3(n0), phrmToVec3(n1), phrmToVec3(n1), phrmToVec3(n0))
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

func (b *phrmMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return phrmVecNorm([3]float64{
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
				b.Pos = append(b.Pos, phrmToVec3(p00), phrmToVec3(p01), phrmToVec3(p11), phrmToVec3(p10))
				b.Nrm = append(b.Nrm,
					phrmToVec3(nrm(phi0, th0)),
					phrmToVec3(nrm(phi0, th1)),
					phrmToVec3(nrm(phi1, th1)),
					phrmToVec3(nrm(phi1, th0)),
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

func (b *phrmMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := phrmVecAdd(center, phrmRotEuler(lp, rx, ry, rz))
		n := phrmVecNorm(phrmRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, phrmToVec3(p00), phrmToVec3(p01), phrmToVec3(p11), phrmToVec3(p10))
			b.Nrm = append(b.Nrm, phrmToVec3(n00), phrmToVec3(n01), phrmToVec3(n11), phrmToVec3(n10))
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

func (b *phrmMeshBuilder) AddFlatRing(center [3]float64, innerR, outerR, thickness float64, segs int, rx, ry, rz float64) {
	if segs < 6 || outerR <= innerR || thickness < 1e-6 {
		return
	}
	hh := thickness * 0.5
	pt := func(r, y, ang float64) [3]float64 {
		lp := [3]float64{r * math.Cos(ang), y, r * math.Sin(ang)}
		return phrmVecAdd(center, phrmRotEuler(lp, rx, ry, rz))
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

		b.AddQuad(inTop0, outTop0, outTop1, inTop1, 1.0)
		b.AddQuad(outBot0, inBot0, inBot1, outBot1, 1.0)
		b.AddQuad(outBot0, outBot1, outTop1, outTop0, 1.0)
		b.AddQuad(inBot1, inBot0, inTop0, inTop1, 1.0)
	}
}

// addLathe sweeps a 2D (radius, y) profile around the Y axis at (cx, yBase, cz).
func (b *phrmMeshBuilder) AddLathe(cx, yBase, cz float64, profile [][2]float64, segs int, capBot, capTop bool) {
	if len(profile) < 2 || segs < 4 {
		return
	}
	for s := 0; s < len(profile)-1; s++ {
		r0, y0 := profile[s][0], yBase+profile[s][1]
		r1, y1 := profile[s+1][0], yBase+profile[s+1][1]
		dy := y1 - y0
		dr := r0 - r1
		segLen := math.Sqrt(dy*dy + dr*dr)
		if segLen < 1e-7 {
			continue
		}
		ny := dr / segLen
		nr := dy / segLen
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p00 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
			p10 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
			p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
			p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}

			n0 := phrmVecNorm([3]float64{c0 * nr, ny, s0 * nr})
			n1 := phrmVecNorm([3]float64{c1 * nr, ny, s1 * nr})
			u0 := float32(float64(i) / float64(segs))
			u1 := float32(float64(i+1) / float64(segs))
			v0 := float32(profile[s][1])
			v1 := float32(profile[s+1][1])

			if r0 > 1e-6 && r1 > 1e-6 {
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos, phrmToVec3(p00), phrmToVec3(p01), phrmToVec3(p11), phrmToVec3(p10))
				b.Nrm = append(b.Nrm, phrmToVec3(n0), phrmToVec3(n0), phrmToVec3(n1), phrmToVec3(n1))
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
	if capBot && profile[0][0] > 1e-6 {
		r0, y0 := profile[0][0], yBase+profile[0][1]
		center := [3]float64{cx, y0, cz}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + r0*math.Cos(a0), y0, cz + r0*math.Sin(a0)}
			p1 := [3]float64{cx + r0*math.Cos(a1), y0, cz + r0*math.Sin(a1)}
			b.AddTri(center, p0, p1, 1.0)
		}
	}
	last := profile[len(profile)-1]
	if capTop && last[0] > 1e-6 {
		r1, y1 := last[0], yBase+last[1]
		center := [3]float64{cx, y1, cz}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + r1*math.Cos(a0), y1, cz + r1*math.Sin(a0)}
			p1 := [3]float64{cx + r1*math.Cos(a1), y1, cz + r1*math.Sin(a1)}
			b.AddTri(center, p1, p0, 1.0)
		}
	}
}

func (b *phrmMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := phrmVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = phrmToVec3(n)
		}
	}
}

func (b *phrmMeshBuilder) InternalAppendFrom(src *phrmMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := phrmVecAdd(offset, phrmRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := phrmVecNorm(phrmRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, phrmToVec3(pr))
		b.Nrm = append(b.Nrm, phrmToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func phrmAppendSet(dst, src *phrmBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func phrmSetBoundsY(bs *phrmBuilderSet) (float64, float64) {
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

// -----------------------------------------------------------------------------
// Shared apothecary sub-prop helpers (bottles, ceramic jars, herb bundles)
// -----------------------------------------------------------------------------

// phrmAddBottle builds a stoppered apothecary glass jar/tincture bottle with a
// front parchment label. variant: 0=round shoulder bottle, 1=tall narrow phial,
// 2=bulbous show globe / carboy.
func phrmAddBottle(bs *phrmBuilderSet, x, y, z, r, h float64, glassKind, variant int) {
	gb := bs.glassSlot(glassKind)
	switch variant % 3 {
	case 0:
		// Classic cylindrical apothecary bottle with sloped shoulder and lip.
		bodyH := h * 0.62
		shH := h * 0.14
		neckH := h * 0.16
		gb.AddLathe(x, y, z, [][2]float64{
			{r * 0.92, 0},
			{r, h * 0.04},
			{r, bodyH},
			{r * 0.40, bodyH + shH},
			{r * 0.36, bodyH + shH + neckH*0.75},
			{r * 0.46, bodyH + shH + neckH},
		}, 12, true, true)
		// Cork stopper.
		bs.cork.AddCylinder(x, y+bodyH+shH+neckH*0.85, z, r*0.30, r*0.35, h*0.11, 10, false, true)
		// Front parchment label plate.
		bs.parchment.AddBox(x-r*0.58, y+bodyH*0.24, z+r*0.95, x+r*0.58, y+bodyH*0.78, z+r*1.02)
	case 1:
		// Tall tapered tincture bottle with ground-glass finial stopper.
		bodyH := h * 0.68
		neckH := h * 0.18
		gb.AddLathe(x, y, z, [][2]float64{
			{r * 0.85, 0},
			{r * 0.92, bodyH * 0.15},
			{r * 0.88, bodyH},
			{r * 0.36, bodyH + neckH*0.55},
			{r * 0.44, bodyH + neckH},
		}, 12, true, true)
		gb.AddSphere([3]float64{x, y + bodyH + neckH + r*0.32, z}, r*0.34, r*0.30, r*0.34, 6, 10)
		bs.parchment.AddBox(x-r*0.50, y+bodyH*0.28, z+r*0.86, x+r*0.50, y+bodyH*0.74, z+r*0.93)
	default:
		// Pedestal bulbous apothecary show globe / elixir flask.
		gb.AddLathe(x, y, z, [][2]float64{
			{r * 0.80, 0},
			{r * 0.42, h * 0.12},
			{r * 1.05, h * 0.44},
			{r * 0.96, h * 0.64},
			{r * 0.34, h * 0.80},
			{r * 0.44, h * 0.88},
		}, 14, true, true)
		bs.brass.AddTorus([3]float64{x, y + h*0.12, z}, r*0.44, r*0.07, 12, 5, 0, 0, 0)
		bs.cork.AddCylinder(x, y+h*0.86, z, r*0.28, r*0.34, h*0.14, 10, false, true)
		bs.parchment.AddBox(x-r*0.52, y+h*0.36, z+r*0.98, x+r*0.52, y+h*0.56, z+r*1.06)
	}
}

// phrmAddCeramicJar builds a glazed white ceramic albarello apothecary crock
// with a brass-rimmed lid and parchment prescription label.
func phrmAddCeramicJar(bs *phrmBuilderSet, x, y, z, r, h float64) {
	bs.ceramic.AddLathe(x, y, z, [][2]float64{
		{r * 0.82, 0},
		{r * 0.96, h * 0.14},
		{r * 0.84, h * 0.48},
		{r * 0.98, h * 0.78},
		{r * 0.78, h * 0.88},
		{r * 0.86, h * 0.94},
	}, 14, true, true)
	bs.ceramic.AddSphere([3]float64{x, y + h*0.94, z}, r*0.66, h*0.10, r*0.66, 6, 12)
	bs.brass.AddCylinder(x, y+h*1.01, z, r*0.16, r*0.12, h*0.07, 10, true, true)
	bs.parchment.AddBox(x-r*0.56, y+h*0.34, z+r*0.85, x+r*0.56, y+h*0.64, z+r*0.92)
}

// phrmAddHerbBundle builds an inverted hanging dried botanical bundle tied with
// twine at the top hook point (x, yTop, z).
func phrmAddHerbBundle(bs *phrmBuilderSet, x, yTop, z, bundleLen, spread float64, rng *phrmRNG) {
	// Twine tie and brass hanging ring.
	bs.brass.AddTorus([3]float64{x, yTop, z}, 0.014, 0.004, 10, 5, math.Pi*0.5, 0, 0)
	bs.cork.AddCylinder(x, yTop-0.06, z, 0.020, 0.016, 0.045, 8, true, true)

	// 7 hanging botanical stems fanning downward with dried flower/leaf clusters.
	for i := range 7 {
		ang := 2.0*math.Pi*float64(i)/7.0 + rng.RangeF(-0.22, 0.22)
		rad := spread * rng.RangeF(0.45, 1.0)
		stemLen := bundleLen * rng.RangeF(0.76, 1.04)
		topPt := [3]float64{x + math.Cos(ang)*0.008, yTop - 0.04, z + math.Sin(ang)*0.008}
		botPt := [3]float64{x + math.Cos(ang)*rad, yTop - stemLen, z + math.Sin(ang)*rad}
		bs.botanicals.AddCylinderBetween(topPt, botPt, 0.007, 0.005, 6, true, true)
		// Dried leaf/blossom clusters along lower half of stem.
		midPt := [3]float64{
			(topPt[0] + botPt[0]*2) / 3,
			(topPt[1] + botPt[1]*2) / 3,
			(topPt[2] + botPt[2]*2) / 3,
		}
		bs.botanicals.AddSphere(midPt, 0.024, 0.036, 0.024, 5, 8)
		bs.botanicals.AddSphere(botPt, 0.028, 0.042, 0.028, 5, 8)
	}
}

// BuildPharmacy generates a deterministic procedural vintage apothecary and
// pharmacy prop asset aligned flush to y = 0 with clean UVs, outward unit
// normals, tangents, and multi-material PBR slots.
func BuildPharmacy(opts PharmacyOptions) (*scenemodel.Built, PharmacyReport, error) {
	norm, err := phrmResolveOptions(opts)
	if err != nil {
		return nil, PharmacyReport{}, err
	}

	rng := phrmNewRNG(norm.seed)
	var bs phrmBuilderSet

	switch norm.preset {
	case PharmacyTypeApothecaryChest:
		phrmBuildApothecaryChest(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PharmacyTypeDispensaryCounter:
		phrmBuildDispensaryCounter(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PharmacyTypeMortarStation:
		phrmBuildMortarStation(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PharmacyTypeTinctureShelf:
		phrmBuildTinctureShelf(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PharmacyTypeBalanceScale:
		phrmBuildBalanceScale(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PharmacyTypeHerbDryingRack:
		phrmBuildHerbDryingRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PharmacyTypeGlassVitrine:
		phrmBuildGlassVitrine(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PharmacyTypeVintagePharmacy:
		phrmBuildVintagePharmacy(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := phrmSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type phrmSlot struct {
		name         string
		builder      *phrmMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []phrmSlot{
		{
			name:      "polished_walnut",
			builder:   &bs.walnut,
			color:     math3d.Vec4{X: pal.woodRGB[0], Y: pal.woodRGB[1], Z: pal.woodRGB[2], W: 1.0},
			roughness: pal.woodRough,
			metallic:  0.04,
		},
		{
			name:      "antique_brass",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: pal.brassRough,
			metallic:  pal.brassMetal,
		},
		{
			name:      "carrara_marble",
			builder:   &bs.marble,
			color:     math3d.Vec4{X: pal.marbleRGB[0], Y: pal.marbleRGB[1], Z: pal.marbleRGB[2], W: 1.0},
			roughness: 0.18,
			metallic:  0.02,
		},
		{
			name:      "glazed_ceramic",
			builder:   &bs.ceramic,
			color:     math3d.Vec4{X: pal.ceramicRGB[0], Y: pal.ceramicRGB[1], Z: pal.ceramicRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.02,
		},
		{
			name:         "cobalt_glass",
			builder:      &bs.cobalt,
			color:        math3d.Vec4{X: pal.cobaltRGB[0], Y: pal.cobaltRGB[1], Z: pal.cobaltRGB[2], W: 0.62},
			roughness:    0.06,
			metallic:     0.05,
			transmission: 0.78,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:         "amber_glass",
			builder:      &bs.amber,
			color:        math3d.Vec4{X: pal.amberRGB[0], Y: pal.amberRGB[1], Z: pal.amberRGB[2], W: 0.64},
			roughness:    0.07,
			metallic:     0.05,
			transmission: 0.74,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:         "emerald_glass",
			builder:      &bs.emerald,
			color:        math3d.Vec4{X: pal.emeraldRGB[0], Y: pal.emeraldRGB[1], Z: pal.emeraldRGB[2], W: 0.62},
			roughness:    0.06,
			metallic:     0.05,
			transmission: 0.76,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:         "vitrine_glass",
			builder:      &bs.vitrine,
			color:        math3d.Vec4{X: pal.vitrineRGB[0], Y: pal.vitrineRGB[1], Z: pal.vitrineRGB[2], W: 0.28},
			roughness:    0.04,
			metallic:     0.06,
			transmission: 0.86,
			ior:          1.50,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "dried_botanicals",
			builder:   &bs.botanicals,
			color:     math3d.Vec4{X: pal.botanicalRGB[0], Y: pal.botanicalRGB[1], Z: pal.botanicalRGB[2], W: 1.0},
			roughness: 0.88,
			metallic:  0.00,
		},
		{
			name:      "parchment_label",
			builder:   &bs.parchment,
			color:     math3d.Vec4{X: pal.parchmentRGB[0], Y: pal.parchmentRGB[1], Z: pal.parchmentRGB[2], W: 1.0},
			roughness: 0.84,
			metallic:  0.00,
		},
		{
			name:      "cork_stopper",
			builder:   &bs.cork,
			color:     math3d.Vec4{X: pal.corkRGB[0], Y: pal.corkRGB[1], Z: pal.corkRGB[2], W: 1.0},
			roughness: 0.82,
			metallic:  0.00,
		},
		{
			name:      "warm_cabinet_light",
			builder:   &bs.warmLight,
			color:     math3d.Vec4{X: pal.lampRGB[0], Y: pal.lampRGB[1], Z: pal.lampRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.lampRGB[0] * pal.lampGain,
				Y: pal.lampRGB[1] * pal.lampGain,
				Z: pal.lampRGB[2] * pal.lampGain,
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
			return nil, PharmacyReport{}, fmt.Errorf("scene: pharmacy %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, PharmacyReport{}, fmt.Errorf("scene: pharmacy %q produced no geometry", norm.preset)
	}

	nodeName := "pharmacy_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, PharmacyReport{}, err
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

	report := PharmacyReport{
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
// 1. apothecary-chest: Tall bank of labeled walnut medicine drawers with jars
// -----------------------------------------------------------------------------

func phrmBuildApothecaryChest(bs *phrmBuilderSet, w, d, h float64, rng *phrmRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := 0.14
	ledgeY := h * 0.74
	corniceY := h - 0.12

	// Stepped walnut plinth base & brass kickplate.
	bs.walnut.AddBox(-hw-0.03, 0, -hd-0.02, hw+0.03, 0.06, hd+0.04)
	bs.walnut.AddBox(-hw-0.01, 0.06, -hd-0.01, hw+0.01, plinthH, hd+0.02)
	bs.brass.AddBox(-hw-0.01, 0.01, hd+0.04, hw+0.01, 0.055, hd+0.046)

	// Main drawer carcass & fluted side pilasters.
	bs.walnut.AddBox(-hw, plinthH, -hd, hw, ledgeY, hd-0.02)
	for _, side := range []float64{-1, 1} {
		px := side * (hw - 0.045)
		bs.walnut.AddBox(px-0.045, plinthH, hd-0.03, px+0.045, corniceY, hd+0.03)
		bs.brass.AddBox(px-0.025, plinthH+0.04, hd+0.03, px+0.025, plinthH+0.08, hd+0.042)
		bs.brass.AddBox(px-0.025, ledgeY-0.06, hd+0.03, px+0.025, ledgeY-0.02, hd+0.042)
	}

	// Multi-column × multi-row apothecary drawer grid (6 cols × 7 rows).
	cols, rows := 6, 7
	innerW := w - 0.22
	innerH := ledgeY - plinthH - 0.08
	cellW := innerW / float64(cols)
	cellH := innerH / float64(rows)
	startX := -innerW * 0.5
	startY := plinthH + 0.04

	// Pick two drawers to pull slightly open deterministically by seed.
	openA := rng.IntN(cols * rows)
	openB := (openA + 7 + rng.IntN(cols*rows-1)) % (cols * rows)

	for r := range rows {
		for c := range cols {
			idx := r*cols + c
			pull := 0.0
			if idx == openA {
				pull = rng.RangeF(0.06, 0.13)
			} else if idx == openB {
				pull = rng.RangeF(0.04, 0.09)
			}
			dx0 := startX + float64(c)*cellW + 0.012
			dx1 := startX + float64(c+1)*cellW - 0.012
			dy0 := startY + float64(r)*cellH + 0.010
			dy1 := startY + float64(r+1)*cellH - 0.010
			dcx := 0.5 * (dx0 + dx1)
			dcy := 0.5 * (dy0 + dy1)

			// Drawer face & pulled box body.
			faceZ := hd + pull
			bs.walnut.AddBox(dx0, dy0, hd-0.04, dx1, dy1, faceZ)
			if pull > 0.02 {
				// Visible dried herbs peeking out of the slightly open drawer.
				bs.botanicals.AddBox(dx0+0.015, dy0+0.015, hd-0.02, dx1-0.015, dy1-0.025, faceZ-0.018)
			}

			// Brass label holder frame & parchment herb label.
			lw := (dx1 - dx0) * 0.62
			lh := (dy1 - dy0) * 0.28
			bs.brass.AddBox(dcx-lw*0.5-0.008, dcy+0.012, faceZ, dcx+lw*0.5+0.008, dcy+0.012+lh+0.012, faceZ+0.008)
			bs.parchment.AddBox(dcx-lw*0.5, dcy+0.018, faceZ+0.006, dcx+lw*0.5, dcy+0.018+lh, faceZ+0.012)

			// Antique brass cup/knob drawer pull below the label.
			bs.brass.AddCylinderBetween(
				[3]float64{dcx, dcy - 0.024, faceZ},
				[3]float64{dcx, dcy - 0.024, faceZ + 0.024},
				0.013, 0.017, 10, true, true,
			)
		}
	}

	// Carrara marble dispensing ledge separating drawers from upper bottle gallery.
	bs.marble.AddBox(-hw-0.03, ledgeY, -hd-0.01, hw+0.03, ledgeY+0.04, hd+0.05)

	// Upper open display gallery with paneled backboard, shelf, and stepped cornice.
	bs.walnut.AddBox(-hw, ledgeY+0.04, -hd, hw, corniceY, -hd+0.04)
	bs.walnut.AddBox(-hw, ledgeY+0.04, -hd, -hw+0.05, corniceY, hd-0.04)
	bs.walnut.AddBox(hw-0.05, ledgeY+0.04, -hd, hw, corniceY, hd-0.04)
	midShelfY := ledgeY + 0.04 + (corniceY-ledgeY-0.04)*0.52
	bs.walnut.AddBox(-hw+0.05, midShelfY-0.024, -hd+0.04, hw-0.05, midShelfY, hd-0.06)
	bs.brass.AddCylinderBetween(
		[3]float64{-hw + 0.06, midShelfY + 0.045, hd - 0.075},
		[3]float64{hw - 0.06, midShelfY + 0.045, hd - 0.075},
		0.007, 0.007, 8, true, true,
	)

	// Populate both upper ledges with apothecary glass jars & ceramic crocks.
	for i := range 7 {
		bx := -hw + 0.22 + float64(i)*((w-0.44)/6.0) + rng.RangeF(-0.02, 0.02)
		bz := rng.RangeF(-0.04, 0.08)
		if i%3 == 1 {
			phrmAddCeramicJar(bs, bx, ledgeY+0.04, bz, 0.062, 0.20+rng.RangeF(0, 0.04))
		} else {
			phrmAddBottle(bs, bx, ledgeY+0.04, bz, 0.055, 0.22+rng.RangeF(0, 0.05), i+rng.IntN(3), i)
		}
	}
	for i := range 8 {
		bx := -hw + 0.19 + float64(i)*((w-0.38)/7.0) + rng.RangeF(-0.015, 0.015)
		bz := rng.RangeF(-0.06, 0.04)
		phrmAddBottle(bs, bx, midShelfY, bz, 0.044, 0.17+rng.RangeF(0, 0.05), i+1, i+rng.IntN(3))
	}

	// Crown cornice molding & warm recessed cabinet light bar.
	bs.walnut.AddBox(-hw-0.04, corniceY, -hd-0.02, hw+0.04, h-0.05, hd+0.05)
	bs.walnut.AddBox(-hw-0.07, h-0.05, -hd-0.04, hw+0.07, h, hd+0.08)
	bs.brass.AddBox(-hw-0.03, corniceY-0.018, hd+0.03, hw+0.03, corniceY+0.008, hd+0.058)
	bs.warmLight.AddBox(-hw+0.14, corniceY-0.030, -hd+0.10, hw-0.14, corniceY-0.006, -hd+0.16)
}

// -----------------------------------------------------------------------------
// 2. dispensary-counter: Paneled apothecary counter with Carrara marble top
// -----------------------------------------------------------------------------

func phrmBuildDispensaryCounter(bs *phrmBuilderSet, w, d, h float64, rng *phrmRNG) {
	hw, hd := w*0.5, d*0.5
	counterH := h * 0.68
	marbleT := 0.055

	// Plinth base & brass kickplate.
	bs.walnut.AddBox(-hw+0.02, 0, -hd+0.02, hw-0.02, 0.10, hd-0.02)
	bs.brass.AddBox(-hw+0.02, 0.01, hd-0.02, hw-0.02, 0.085, hd-0.01)

	// Main counter carcass.
	bs.walnut.AddBox(-hw+0.04, 0.10, -hd+0.04, hw-0.04, counterH-marbleT, hd-0.04)

	// 4 recessed Victorian paneled bays across the front facade with brass medallions.
	bays := 4
	bayW := (w - 0.18) / float64(bays)
	for i := range bays {
		x0 := -hw + 0.09 + float64(i)*bayW + 0.025
		x1 := -hw + 0.09 + float64(i+1)*bayW - 0.025
		cx := 0.5 * (x0 + x1)
		// Raised molding frame.
		bs.walnut.AddBox(x0, 0.18, hd-0.04, x1, 0.22, hd-0.012)
		bs.walnut.AddBox(x0, counterH-marbleT-0.10, hd-0.04, x1, counterH-marbleT-0.06, hd-0.012)
		bs.walnut.AddBox(x0, 0.18, hd-0.04, x0+0.04, counterH-marbleT-0.06, hd-0.012)
		bs.walnut.AddBox(x1-0.04, 0.18, hd-0.04, x1, counterH-marbleT-0.06, hd-0.012)
		// Decorative brass apothecary emblem in each panel center.
		bs.brass.AddTorus([3]float64{cx, 0.5 * (0.22 + counterH - marbleT - 0.10), hd - 0.028}, 0.055, 0.008, 16, 5, math.Pi*0.5, 0, 0)
	}

	// Rear-side pharmacist drawers (3 wide drawers).
	for i := range 3 {
		x0 := -hw + 0.12 + float64(i)*((w-0.24)/3.0) + 0.02
		x1 := -hw + 0.12 + float64(i+1)*((w-0.24)/3.0) - 0.02
		cx := 0.5 * (x0 + x1)
		bs.walnut.AddBox(x0, counterH-marbleT-0.22, -hd+0.01, x1, counterH-marbleT-0.05, -hd+0.04)
		bs.brass.AddBox(cx-0.055, counterH-marbleT-0.145, -hd-0.008, cx+0.055, counterH-marbleT-0.125, -hd+0.01)
	}

	// Thick beveled white Carrara marble countertop.
	bs.marble.AddBox(-hw-0.02, counterH-marbleT, -hd-0.02, hw+0.02, counterH, hd+0.04)
	bs.brass.AddBox(-hw-0.025, counterH-marbleT-0.012, hd+0.028, hw+0.025, counterH-marbleT+0.004, hd+0.045)

	// Elevated glazed prescription screen / glass sneeze-guard along the front-center rim.
	screenH := h - counterH
	screenZ := hd - 0.10
	postXs := []float64{-hw + 0.18, -hw * 0.32, hw * 0.32, hw - 0.18}
	for _, px := range postXs {
		bs.brass.AddCylinder(px, counterH, screenZ, 0.024, 0.018, screenH-0.04, 12, true, true)
		bs.brass.AddSphere([3]float64{px, counterH + screenH - 0.02, screenZ}, 0.028, 0.028, 0.028, 8, 10)
	}
	// Top and bottom brass screen rails & glass panels.
	bs.brass.AddCylinderBetween(
		[3]float64{postXs[0], counterH + screenH - 0.05, screenZ},
		[3]float64{postXs[len(postXs)-1], counterH + screenH - 0.05, screenZ},
		0.014, 0.014, 10, true, true,
	)
	bs.brass.AddCylinderBetween(
		[3]float64{postXs[0], counterH + 0.04, screenZ},
		[3]float64{postXs[len(postXs)-1], counterH + 0.04, screenZ},
		0.012, 0.012, 10, true, true,
	)
	bs.vitrine.AddBox(postXs[0]+0.02, counterH+0.04, screenZ-0.006, postXs[len(postXs)-1]-0.02, counterH+screenH-0.055, screenZ+0.006)
	// Warm showcase light tube mounted under the top brass rail.
	bs.warmLight.AddCylinderBetween(
		[3]float64{postXs[0] + 0.08, counterH + screenH - 0.075, screenZ - 0.022},
		[3]float64{postXs[len(postXs)-1] - 0.08, counterH + screenH - 0.075, screenZ - 0.022},
		0.012, 0.012, 10, true, true,
	)

	// Countertop props: open prescription ledger, brass coin/pill tray, and flanking apothecary show globes.
	ledgerX := rng.RangeF(-0.22, 0.14)
	bs.cork.AddOrientedBox([3]float64{ledgerX, counterH + 0.012, -0.06}, [3]float64{0.34, 0.022, 0.24}, 0, rng.RangeF(-0.14, 0.14), 0)
	bs.parchment.AddOrientedBox([3]float64{ledgerX, counterH + 0.026, -0.06}, [3]float64{0.31, 0.014, 0.21}, 0, rng.RangeF(-0.08, 0.08), 0)

	// Brass compounding tray & small ceramic jar.
	trayX := ledgerX + 0.44
	bs.brass.AddBox(trayX-0.12, counterH, -0.10, trayX+0.12, counterH+0.012, 0.10)
	bs.brass.AddBox(trayX-0.13, counterH+0.012, -0.11, trayX+0.13, counterH+0.026, -0.095)
	bs.brass.AddBox(trayX-0.13, counterH+0.012, 0.095, trayX+0.13, counterH+0.026, 0.11)
	phrmAddCeramicJar(bs, trayX+0.26, counterH, -0.04, 0.064, 0.19)

	// Twin tall colored apothecary show globes at the outer ends of the marble counter.
	phrmAddBottle(bs, -hw+0.26, counterH, -0.06, 0.082, 0.34, 0, 2)
	phrmAddBottle(bs, hw-0.26, counterH, -0.06, 0.082, 0.34, 2, 2)
	phrmAddBottle(bs, -hw+0.44, counterH, -0.14, 0.048, 0.21, 1, 0)
}

// -----------------------------------------------------------------------------
// 3. mortar-station: Compounding bench with glazed ceramic mortar, herbs & lamp
// -----------------------------------------------------------------------------

func phrmBuildMortarStation(bs *phrmBuilderSet, w, d, h float64, rng *phrmRNG) {
	hw, hd := w*0.5, d*0.5
	tableH := h * 0.60
	marbleT := 0.045

	// 4 turned/tapered walnut legs with brass foot ferrules and lower stretcher shelf.
	legOffX := hw - 0.08
	legOffZ := hd - 0.08
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx, lz := sx*legOffX, sz*legOffZ
			bs.brass.AddCylinder(lx, 0, lz, 0.032, 0.030, 0.06, 10, true, true)
			bs.walnut.AddCylinder(lx, 0.06, lz, 0.030, 0.038, tableH-marbleT-0.06, 10, true, true)
		}
	}
	// Lower shelf & upper apron with 2 spice drawers.
	shelfY := 0.22
	bs.walnut.AddBox(-legOffX, shelfY-0.024, -legOffZ, legOffX, shelfY, legOffZ)
	bs.walnut.AddBox(-hw+0.05, tableH-marbleT-0.15, -hd+0.05, hw-0.05, tableH-marbleT, hd-0.05)
	for _, sx := range []float64{-0.28, 0.28} {
		bs.walnut.AddBox(sx-0.22, tableH-marbleT-0.125, hd-0.05, sx+0.22, tableH-marbleT-0.025, hd-0.032)
		bs.brass.AddCylinderBetween([3]float64{sx, tableH - marbleT - 0.075, hd - 0.032}, [3]float64{sx, tableH - marbleT - 0.075, hd - 0.008}, 0.012, 0.016, 10, true, true)
		bs.parchment.AddBox(sx-0.09, tableH-marbleT-0.055, hd-0.032, sx+0.09, tableH-marbleT-0.032, hd-0.026)
	}

	// Lower shelf ceramic crocks & dried herb basket.
	phrmAddCeramicJar(bs, -0.34, shelfY, 0.02, 0.085, 0.24)
	phrmAddCeramicJar(bs, -0.10, shelfY, -0.04, 0.075, 0.21)
	phrmAddBottle(bs, 0.22, shelfY, 0.04, 0.068, 0.27, 1, 0)
	phrmAddBottle(bs, 0.40, shelfY, -0.04, 0.062, 0.24, 0, 2)

	// Thick white Carrara marble compounding slab.
	bs.marble.AddBox(-hw, tableH-marbleT, -hd, hw, tableH, hd)

	// Centerpiece heavy white glazed ceramic mortar (hollowed thick bowl) & angled pestle.
	mx, mz := -0.06, 0.04
	bs.ceramic.AddLathe(mx, tableH, mz, [][2]float64{
		{0.105, 0.000},
		{0.115, 0.025},
		{0.095, 0.045},
		{0.155, 0.120},
		{0.175, 0.190},
		{0.185, 0.215},
		{0.160, 0.220},
		{0.140, 0.185},
		{0.115, 0.100},
		{0.065, 0.055},
		{0.002, 0.048},
	}, 20, true, false)

	// Crushed dried botanical herbs inside the mortar bowl & a small pile on the marble.
	bs.botanicals.AddSphere([3]float64{mx, tableH + 0.078, mz}, 0.095, 0.034, 0.095, 8, 12)
	bs.botanicals.AddSphere([3]float64{mx + 0.24, tableH + 0.018, mz + 0.12}, 0.065, 0.024, 0.055, 6, 10)

	// Ceramic pestle resting at a natural angle inside the mortar bowl.
	pestleYaw := rng.RangeF(0.25, 0.85)
	pBot := [3]float64{mx - 0.03*math.Cos(pestleYaw), tableH + 0.085, mz - 0.03*math.Sin(pestleYaw)}
	pTop := [3]float64{mx + 0.16*math.Cos(pestleYaw), tableH + 0.30, mz + 0.16*math.Sin(pestleYaw)}
	bs.ceramic.AddCylinderBetween(pBot, pTop, 0.036, 0.022, 12, true, true)
	bs.ceramic.AddSphere(pBot, 0.038, 0.038, 0.038, 8, 10)
	bs.ceramic.AddSphere(pTop, 0.025, 0.025, 0.025, 6, 10)

	// Rear tiered wooden reagent bottle rack with 6 small dropper bottles.
	bs.walnut.AddBox(-hw+0.08, tableH, -hd+0.04, hw-0.28, tableH+0.07, -hd+0.18)
	for i := range 6 {
		bx := -hw + 0.17 + float64(i)*0.14
		phrmAddBottle(bs, bx, tableH+0.07, -hd+0.11, 0.034, 0.15+rng.RangeF(0, 0.04), i, i%2)
	}

	// Parchment prescription formula scroll & brass spatula on right side of marble slab.
	bs.parchment.AddBox(0.24, tableH+0.002, -0.06, 0.56, tableH+0.009, 0.18)
	bs.brass.AddBeamBetween([3]float64{0.20, tableH + 0.012, 0.24}, [3]float64{0.44, tableH + 0.012, 0.20}, 0.016, 0.006)

	// Articulated antique brass apothecary desk lamp at rear-right corner with warm bulb.
	lampX, lampZ := hw-0.16, -hd+0.16
	bs.brass.AddCylinder(lampX, tableH, lampZ, 0.085, 0.065, 0.035, 14, true, true)
	jointA := [3]float64{lampX, tableH + 0.035, lampZ}
	jointB := [3]float64{lampX + 0.02, tableH + 0.36, lampZ - 0.02}
	jointC := [3]float64{lampX - 0.16, h - 0.10, lampZ + 0.12}
	bs.brass.AddCylinderBetween(jointA, jointB, 0.014, 0.012, 10, true, true)
	bs.brass.AddSphere(jointB, 0.022, 0.022, 0.022, 6, 8)
	bs.brass.AddCylinderBetween(jointB, jointC, 0.012, 0.010, 10, true, true)
	// Conical brass lamp shade & warm glowing emissive bulb.
	shadeTop := jointC
	shadeBot := [3]float64{jointC[0] - 0.04, jointC[1] - 0.11, jointC[2] + 0.03}
	bs.brass.AddCylinderBetween(shadeBot, shadeTop, 0.11, 0.032, 16, false, true)
	bs.warmLight.AddSphere([3]float64{shadeBot[0] + 0.01, shadeBot[1] + 0.03, shadeBot[2] - 0.01}, 0.042, 0.046, 0.042, 8, 12)
}

// -----------------------------------------------------------------------------
// 4. tincture-shelf: Tall multi-tiered apothecary bottle & elixir shelving unit
// -----------------------------------------------------------------------------

func phrmBuildTinctureShelf(bs *phrmBuilderSet, w, d, h float64, rng *phrmRNG) {
	hw, hd := w*0.5, d*0.5
	baseH := 0.14
	corniceY := h - 0.12

	// Stepped base plinth & paneled backboard.
	bs.walnut.AddBox(-hw-0.02, 0, -hd-0.01, hw+0.02, baseH, hd+0.03)
	bs.walnut.AddBox(-hw, baseH, -hd, hw, corniceY, -hd+0.035)
	// Left, right, and center vertical walnut dividers.
	for _, vx := range []float64{-hw + 0.03, 0, hw - 0.03} {
		bs.walnut.AddBox(vx-0.03, baseH, -hd+0.035, vx+0.03, corniceY, hd)
	}

	// 5 interior shelves with brass gallery guard rails & richly varied apothecary bottles.
	tiers := 5
	usableH := corniceY - baseH - 0.06
	tierH := usableH / float64(tiers)

	for t := range tiers {
		sy := baseH + float64(t)*tierH
		if t > 0 {
			bs.walnut.AddBox(-hw+0.03, sy-0.028, -hd+0.035, hw-0.03, sy, hd-0.01)
		}
		// Brass guard rail along shelf front to keep tincture bottles from sliding.
		railY := sy + 0.042
		bs.brass.AddCylinderBetween([3]float64{-hw + 0.06, railY, hd - 0.025}, [3]float64{-0.03, railY, hd - 0.025}, 0.006, 0.006, 8, true, true)
		bs.brass.AddCylinderBetween([3]float64{0.03, railY, hd - 0.025}, [3]float64{hw - 0.06, railY, hd - 0.025}, 0.006, 0.006, 8, true, true)

		// Populate left & right bays with bottles & ceramic jars.
		for _, baySign := range []float64{-1, 1} {
			bayCenter := baySign * (hw * 0.5)
			baySpan := hw - 0.14
			count := 4 + (t % 2)
			for i := range count {
				frac := (float64(i) + 0.5) / float64(count)
				bx := bayCenter - baySpan*0.5 + frac*baySpan + rng.RangeF(-0.015, 0.015)
				bz := rng.RangeF(-0.04, 0.06)
				bh := min(tierH-0.09, 0.18+rng.RangeF(0.02, 0.10))
				br := 0.040 + rng.RangeF(0, 0.018)
				if (t+i)%5 == 0 {
					phrmAddCeramicJar(bs, bx, sy, bz, br*1.08, bh*0.92)
				} else {
					phrmAddBottle(bs, bx, sy, bz, br, bh, t+i+rng.IntN(3), t+i)
				}
			}
		}
	}

	// Crown cornice molding & warm cabinet illumination strip.
	bs.walnut.AddBox(-hw-0.04, corniceY, -hd-0.02, hw+0.04, h-0.05, hd+0.04)
	bs.walnut.AddBox(-hw-0.06, h-0.05, -hd-0.03, hw+0.06, h, hd+0.06)
	bs.brass.AddBox(-hw-0.03, corniceY-0.016, hd+0.01, hw+0.03, corniceY+0.006, hd+0.044)
	bs.warmLight.AddBox(-hw+0.12, corniceY-0.028, -hd+0.08, -0.08, corniceY-0.008, -hd+0.13)
	bs.warmLight.AddBox(0.08, corniceY-0.028, -hd+0.08, hw-0.12, corniceY-0.008, -hd+0.13)
}

// -----------------------------------------------------------------------------
// 5. balance-scale: Antique precision brass apothecary balance scale on marble
// -----------------------------------------------------------------------------

func phrmBuildBalanceScale(bs *phrmBuilderSet, w, d, h float64, rng *phrmRNG) {
	hw, hd := w*0.5, d*0.5
	baseH := h * 0.18
	marbleT := 0.028
	tilt := rng.RangeF(-0.09, 0.09)

	// Stepped walnut plinth box with brass leveling feet & recessed weights drawer.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.brass.AddCylinder(sx*(hw-0.05), 0, sz*(hd-0.05), 0.022, 0.016, 0.022, 10, true, true)
		}
	}
	bs.walnut.AddBox(-hw, 0.022, -hd, hw, baseH-marbleT, hd)
	// Front weights drawer with brass pull & parchment calibration tag.
	bs.walnut.AddBox(-hw*0.58, 0.042, hd, hw*0.58, baseH-marbleT-0.018, hd+0.016)
	bs.brass.AddCylinderBetween([3]float64{0, 0.022 + (baseH-marbleT-0.022)*0.45, hd + 0.016}, [3]float64{0, 0.022 + (baseH-marbleT-0.022)*0.45, hd + 0.038}, 0.010, 0.014, 10, true, true)
	bs.parchment.AddBox(-0.08, baseH-marbleT-0.042, hd+0.016, 0.08, baseH-marbleT-0.024, hd+0.020)

	// Inlaid white Carrara marble deck plate.
	bs.marble.AddBox(-hw+0.02, baseH-marbleT, -hd+0.02, hw-0.02, baseH, hd-0.02)

	// Graduated brass calibration weights lined up in front of the central pillar.
	for i := range 5 {
		wx := -0.14 + float64(i)*0.052
		wr := 0.018 - float64(i)*0.0022
		wh := 0.042 - float64(i)*0.0055
		bs.brass.AddCylinder(wx, baseH, hd-0.085, wr, wr*0.92, wh, 12, true, true)
		bs.brass.AddSphere([3]float64{wx, baseH + wh + wr*0.35, hd - 0.085}, wr*0.42, wr*0.42, wr*0.42, 6, 8)
	}

	// Central turned antique brass pillar & graduated index pointer arc.
	pillarTop := h - 0.14
	bs.brass.AddLathe(0, baseH, -0.02, [][2]float64{
		{0.068, 0.000},
		{0.056, 0.024},
		{0.032, 0.055},
		{0.024, pillarTop - baseH - 0.08},
		{0.036, pillarTop - baseH - 0.04},
		{0.022, pillarTop - baseH},
	}, 16, true, true)
	// Crown finial above fulcrum.
	bs.brass.AddSphere([3]float64{0, pillarTop + 0.045, -0.02}, 0.026, 0.034, 0.026, 8, 12)
	// Parchment zero-index dial plate mounted low on the pillar.
	bs.parchment.AddBox(-0.055, baseH+0.12, 0.010, 0.055, baseH+0.18, 0.018)

	// Horizontal knife-edge brass balance beam (tilted slightly by seed).
	armLen := hw * 0.78
	fulcrum := [3]float64{0, pillarTop, -0.02}
	bs.brass.AddSphere(fulcrum, 0.022, 0.022, 0.026, 6, 10)
	leftTip := [3]float64{-armLen * math.Cos(tilt), pillarTop + armLen*math.Sin(tilt), -0.02}
	rightTip := [3]float64{armLen * math.Cos(tilt), pillarTop - armLen*math.Sin(tilt), -0.02}
	bs.brass.AddBeamBetween(leftTip, rightTip, 0.026, 0.018)
	// Pointer needle descending from fulcrum toward the index dial.
	needleTip := [3]float64{0.18 * math.Sin(tilt), pillarTop - 0.18*math.Cos(tilt), 0.018}
	bs.brass.AddCylinderBetween([3]float64{0, pillarTop, 0.010}, needleTip, 0.006, 0.003, 8, true, true)

	// Twin suspended dished brass weighing pans with 3 suspension chains/rods each.
	drop := (pillarTop - baseH) * 0.56
	for idx, tip := range [][3]float64{leftTip, rightTip} {
		panY := tip[1] - drop
		panR := 0.105
		// Brass suspension hook ring.
		bs.brass.AddTorus(tip, 0.016, 0.004, 12, 5, 0, 0, 0)
		// 3 fine suspension rods.
		for c := range 3 {
			ang := 2.0*math.Pi*float64(c)/3.0 + math.Pi/6.0
			rimPt := [3]float64{tip[0] + panR*0.92*math.Cos(ang), panY + 0.012, tip[2] + panR*0.92*math.Sin(ang)}
			bs.brass.AddCylinderBetween(tip, rimPt, 0.0035, 0.0035, 6, true, true)
		}
		// Dished brass weighing pan.
		bs.brass.AddLathe(tip[0], panY-0.018, tip[2], [][2]float64{
			{0.035, 0.000},
			{panR * 0.75, 0.008},
			{panR, 0.024},
			{panR * 0.94, 0.028},
			{panR * 0.70, 0.014},
			{0.002, 0.008},
		}, 18, true, false)

		if idx == 0 {
			// Dried botanical herb mound being weighed on the left pan.
			bs.botanicals.AddSphere([3]float64{tip[0], panY + 0.016, tip[2]}, 0.054, 0.028, 0.054, 6, 10)
		} else {
			// Counterbalance brass weight cylinder on the right pan.
			bs.brass.AddCylinder(tip[0], panY+0.006, tip[2], 0.024, 0.022, 0.048, 12, true, true)
		}
	}

	// Small warm brass inspection lamp mounted at back-right corner of plinth.
	lx, lz := hw-0.09, -hd+0.09
	bs.brass.AddCylinder(lx, baseH, lz, 0.032, 0.022, 0.025, 10, true, true)
	bs.brass.AddCylinder(lx, baseH+0.025, lz, 0.008, 0.008, 0.16, 8, true, true)
	bs.warmLight.AddSphere([3]float64{lx, baseH + 0.205, lz}, 0.028, 0.032, 0.028, 8, 10)
}

// -----------------------------------------------------------------------------
// 6. herb-drying-rack: Timber botanical drying frame with hanging herb bundles
// -----------------------------------------------------------------------------

func phrmBuildHerbDryingRack(bs *phrmBuilderSet, w, d, h float64, rng *phrmRNG) {
	hw, hd := w*0.5, d*0.5
	trayY := 0.42

	// Sturdy timber A-frame / trestle uprights with mortised foot skids.
	for _, sx := range []float64{-1, 1} {
		px := sx * (hw - 0.07)
		bs.walnut.AddBox(px-0.04, 0, -hd, px+0.04, 0.06, hd)
		bs.walnut.AddBox(px-0.035, 0.06, -0.04, px+0.035, h-0.08, 0.04)
		// Angled diagonal brace struts from foot skid to upright.
		bs.walnut.AddBeamBetween([3]float64{px, 0.06, -hd + 0.06}, [3]float64{px, trayY + 0.36, -0.02}, 0.045, 0.045)
		bs.walnut.AddBeamBetween([3]float64{px, 0.06, hd - 0.06}, [3]float64{px, trayY + 0.36, 0.02}, 0.045, 0.045)
		// Top cross-arm bracket supporting double drying rails.
		bs.walnut.AddBox(px-0.035, h-0.14, -hd*0.62, px+0.035, h-0.06, hd*0.62)
	}
	// Top crest beam & brass hanging hook bar.
	bs.walnut.AddBox(-hw, h-0.08, -0.045, hw, h, 0.045)

	// Lower wooden sorting tray with raised lip & ceramic herb bowls.
	bs.walnut.AddBox(-hw+0.04, trayY-0.03, -hd+0.08, hw-0.04, trayY, hd-0.08)
	bs.walnut.AddBox(-hw+0.04, trayY, hd-0.10, hw-0.04, trayY+0.045, hd-0.08)
	bs.walnut.AddBox(-hw+0.04, trayY, -hd+0.08, hw-0.04, trayY+0.045, -hd+0.10)

	// 2 ceramic herb bowls filled with dried blossoms & 2 amber essence bottles on the sorting tray.
	for _, bx := range []float64{-0.36, 0.04} {
		bs.ceramic.AddLathe(bx, trayY, 0.04, [][2]float64{
			{0.08, 0.00},
			{0.13, 0.05},
			{0.14, 0.09},
			{0.12, 0.095},
			{0.08, 0.04},
			{0.002, 0.03},
		}, 16, true, false)
		bs.botanicals.AddSphere([3]float64{bx, trayY + 0.065, 0.04}, 0.095, 0.036, 0.095, 6, 10)
	}
	phrmAddBottle(bs, 0.36, trayY, 0.06, 0.052, 0.21, 1, 0)
	phrmAddBottle(bs, 0.50, trayY, -0.05, 0.046, 0.19, 2, 1)
	bs.parchment.AddBox(-0.56, trayY+0.002, -0.14, -0.34, trayY+0.008, -0.02)

	// 3 horizontal brass drying rods across the frame at staggered heights.
	rails := []struct {
		y float64
		z float64
	}{
		{h - 0.18, -hd * 0.42},
		{h - 0.18, hd * 0.42},
		{h - 0.68, 0.0},
	}
	for rIdx, rl := range rails {
		bs.brass.AddCylinderBetween([3]float64{-hw + 0.07, rl.y, rl.z}, [3]float64{hw - 0.07, rl.y, rl.z}, 0.011, 0.011, 10, true, true)
		count := 5
		if rIdx == 2 {
			count = 6
		}
		for i := range count {
			frac := (float64(i) + 0.5) / float64(count)
			hx := -hw + 0.20 + frac*(w-0.40) + rng.RangeF(-0.025, 0.025)
			phrmAddHerbBundle(bs, hx, rl.y-0.01, rl.z, rng.RangeF(0.30, 0.42), rng.RangeF(0.055, 0.085), rng)
		}
	}

	// Warm hanging brass apothecary lantern suspended from the center crest beam.
	bs.brass.AddCylinderBetween([3]float64{0, h - 0.08, 0}, [3]float64{0, h - 0.22, 0}, 0.006, 0.006, 8, true, true)
	bs.brass.AddCylinder(0, h-0.26, 0, 0.068, 0.032, 0.04, 12, true, true)
	bs.warmLight.AddCylinder(0, h-0.38, 0, 0.052, 0.052, 0.12, 12, true, true)
	bs.brass.AddCylinder(0, h-0.41, 0, 0.062, 0.056, 0.03, 12, true, true)
}

// -----------------------------------------------------------------------------
// 7. glass-vitrine: Tall glazed apothecary curio vitrine with show globes
// -----------------------------------------------------------------------------

func phrmBuildGlassVitrine(bs *phrmBuilderSet, w, d, h float64, rng *phrmRNG) {
	hw, hd := w*0.5, d*0.5
	baseH := h * 0.28
	vitTop := h - 0.14

	// Lower paneled walnut cupboard base with brass handles.
	bs.walnut.AddBox(-hw-0.02, 0, -hd-0.02, hw+0.02, 0.09, hd+0.03)
	bs.walnut.AddBox(-hw, 0.09, -hd, hw, baseH-0.035, hd)
	// Twin cupboard doors with brass knobs.
	bs.walnut.AddBox(-hw+0.06, 0.14, hd, -0.015, baseH-0.07, hd+0.018)
	bs.walnut.AddBox(0.015, 0.14, hd, hw-0.06, baseH-0.07, hd+0.018)
	bs.brass.AddSphere([3]float64{-0.055, 0.14 + (baseH-0.21)*0.5, hd + 0.034}, 0.016, 0.016, 0.016, 6, 8)
	bs.brass.AddSphere([3]float64{0.055, 0.14 + (baseH-0.21)*0.5, hd + 0.034}, 0.016, 0.016, 0.016, 6, 8)
	// Marble base ledge inside vitrine.
	bs.marble.AddBox(-hw-0.015, baseH-0.035, -hd-0.015, hw+0.015, baseH, hd+0.025)

	// 4 corner walnut/brass mullions & rear mirror/wood back panel.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx, cz := sx*(hw-0.035), sz*(hd-0.035)
			bs.walnut.AddBox(cx-0.035, baseH, cz-0.035, cx+0.035, vitTop, cz+0.035)
		}
	}
	bs.walnut.AddBox(-hw+0.04, baseH, -hd+0.01, hw-0.04, vitTop, -hd+0.04)

	// Translucent clear vitrine glass front and side panes.
	bs.vitrine.AddBox(-hw+0.07, baseH+0.01, hd-0.026, hw-0.07, vitTop-0.01, hd-0.014)
	bs.vitrine.AddBox(-hw+0.014, baseH+0.01, -hd+0.07, -hw+0.026, vitTop-0.01, hd-0.07)
	bs.vitrine.AddBox(hw-0.026, baseH+0.01, -hd+0.07, hw-0.014, vitTop-0.01, hd-0.07)

	// 3 interior glass display shelves supported by brass corner brackets.
	tiers := 3
	usableH := vitTop - baseH - 0.08
	step := usableH / float64(tiers+1)
	shelfYs := []float64{baseH}
	for t := 1; t <= tiers; t++ {
		sy := baseH + float64(t)*step
		shelfYs = append(shelfYs, sy)
		bs.vitrine.AddBox(-hw+0.06, sy-0.014, -hd+0.06, hw-0.06, sy, hd-0.05)
		for _, sx := range []float64{-hw + 0.07, hw - 0.07} {
			bs.brass.AddBox(sx-0.015, sy-0.032, -hd+0.08, sx+0.015, sy-0.014, hd-0.08)
		}
	}

	// Populate shelves with prized apothecary show globes, albarello ceramic jars, & parchment specimen cards.
	for row, sy := range shelfYs {
		items := 4
		for i := range items {
			ix := -hw + 0.22 + float64(i)*((w-0.44)/float64(items-1)) + rng.RangeF(-0.015, 0.015)
			iz := rng.RangeF(-0.06, 0.05)
			if (row+i)%3 == 0 {
				phrmAddBottle(bs, ix, sy, iz, 0.064, min(step-0.06, 0.28), row+i, 2)
			} else if (row+i)%3 == 1 {
				phrmAddCeramicJar(bs, ix, sy, iz, 0.060, min(step-0.07, 0.23))
			} else {
				phrmAddBottle(bs, ix, sy, iz, 0.048, min(step-0.06, 0.25), row+i+1, 0)
			}
			// Small tilted parchment specimen card in front of each display piece.
			bs.parchment.AddOrientedBox([3]float64{ix, sy + 0.022, hd - 0.11}, [3]float64{0.075, 0.042, 0.006}, -0.32, 0, 0)
		}
	}

	// Crown pediment cornice & warm emissive showcase strip lighting.
	bs.walnut.AddBox(-hw-0.03, vitTop, -hd-0.02, hw+0.03, h-0.06, hd+0.04)
	bs.walnut.AddBox(-hw-0.06, h-0.06, -hd-0.04, hw+0.06, h, hd+0.06)
	bs.brass.AddBox(-hw-0.02, vitTop-0.015, hd+0.01, hw+0.02, vitTop+0.008, hd+0.045)
	bs.warmLight.AddBox(-hw+0.12, vitTop-0.032, -0.06, hw-0.12, vitTop-0.008, 0.06)
}

// -----------------------------------------------------------------------------
// 8. vintage-pharmacy: Full assembled apothecary shop interior diorama
// -----------------------------------------------------------------------------

func phrmBuildVintagePharmacy(bs *phrmBuilderSet, w, d, h float64, rng *phrmRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.12

	// Checkered white Carrara marble & polished walnut shop floor deck with brass border inlay.
	bs.walnut.AddBox(-hw, 0, -hd, hw, floorH-0.012, hd)
	tilesX, tilesZ := 8, 6
	tileW := (w - 0.24) / float64(tilesX)
	tileD := (d - 0.24) / float64(tilesZ)
	for ix := range tilesX {
		for iz := range tilesZ {
			x0 := -hw + 0.12 + float64(ix)*tileW
			z0 := -hd + 0.12 + float64(iz)*tileD
			if (ix+iz)%2 == 0 {
				bs.marble.AddBox(x0, floorH-0.012, z0, x0+tileW-0.006, floorH, z0+tileD-0.006)
			} else {
				bs.walnut.AddBox(x0, floorH-0.012, z0, x0+tileW-0.006, floorH, z0+tileD-0.006)
			}
		}
	}
	bs.brass.AddBox(-hw+0.08, floorH-0.008, -hd+0.08, hw-0.08, floorH+0.004, -hd+0.12)
	bs.brass.AddBox(-hw+0.08, floorH-0.008, hd-0.12, hw-0.08, floorH+0.004, hd-0.08)

	// Rear wainscot timber backdrop wall & crown beam.
	wallZ := -hd + 0.14
	bs.walnut.AddBox(-hw, floorH, -hd, hw, h-0.12, wallZ)
	bs.walnut.AddBox(-hw-0.04, h-0.12, -hd-0.02, hw+0.04, h, wallZ+0.12)
	bs.brass.AddBox(-hw+0.12, h-0.14, wallZ+0.08, hw-0.12, h-0.11, wallZ+0.12)

	// 1. Rear-left classic apothecary medicine drawer chest.
	var chest phrmBuilderSet
	phrmBuildApothecaryChest(&chest, 1.90, 0.56, 2.30, rng)
	phrmAppendSet(bs, &chest, [3]float64{-1.45, floorH, wallZ + 0.34}, 0, 0, 0, 1.0)

	// 2. Rear-right tall tincture bottle shelving unit.
	var shelf phrmBuilderSet
	phrmBuildTinctureShelf(&shelf, 1.85, 0.44, 2.35, rng)
	phrmAppendSet(bs, &shelf, [3]float64{1.25, floorH, wallZ + 0.28}, 0, 0, 0, 1.0)

	// 3. Foreground Carrara-marble dispensary service counter.
	var counter phrmBuilderSet
	phrmBuildDispensaryCounter(&counter, 2.40, 0.88, 1.38, rng)
	phrmAppendSet(bs, &counter, [3]float64{-0.15, floorH, 1.25}, 0, 0, 0, 1.02)

	// 4. Precision brass balance scale set on the dispensary counter's marble top.
	var scale phrmBuilderSet
	phrmBuildBalanceScale(&scale, 0.76, 0.46, 0.86, rng)
	phrmAppendSet(bs, &scale, [3]float64{-0.55, floorH + 1.38*0.68*1.02, 1.18}, 0, 0.18, 0, 0.68)

	// 5. Left-wing mortar & pestle compounding workstation.
	var mortar phrmBuilderSet
	phrmBuildMortarStation(&mortar, 1.35, 0.78, 1.42, rng)
	phrmAppendSet(bs, &mortar, [3]float64{-2.65, floorH, 0.55}, 0, math.Pi*0.42, 0, 0.96)

	// 6. Right-wing glazed apothecary display vitrine.
	var vitrine phrmBuilderSet
	phrmBuildGlassVitrine(&vitrine, 1.30, 0.62, 2.28, rng)
	phrmAppendSet(bs, &vitrine, [3]float64{2.70, floorH, 0.35}, 0, -math.Pi*0.40, 0, 0.98)

	// 7. Back-left botanical herb drying rack.
	var rack phrmBuilderSet
	phrmBuildHerbDryingRack(&rack, 1.55, 0.72, 2.10, rng)
	phrmAppendSet(bs, &rack, [3]float64{-2.85, floorH, -1.55}, 0, 0.38, 0, 0.92)

	// Twin overhead brass pendant apothecary lamps glowing above the counter.
	for _, lx := range []float64{-0.95, 0.85} {
		bs.brass.AddCylinder(lx, h-0.55, 1.10, 0.010, 0.010, 0.45, 8, true, true)
		bs.brass.AddCylinder(lx, h-0.64, 1.10, 0.15, 0.05, 0.09, 16, false, true)
		bs.warmLight.AddSphere([3]float64{lx, h - 0.69, 1.10}, 0.075, 0.082, 0.075, 8, 12)
	}
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with warm apothecary shop lighting
// -----------------------------------------------------------------------------

// BuildPharmacySceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated pharmacy prop GLB asset under style-matched apothecary lighting.
func BuildPharmacySceneDoc(glbRelPath string, report PharmacyReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.4, radius*2.45)

	az := 0.46
	el := 0.22
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.85, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := phrmLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := phrmResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = phrmResolveStyle(DefaultPharmacyStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.04)
	fogMaxOp := float32(0.32)

	modelID := "pharmacy_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    phrmRoundF32(camX),
			Y:    phrmRoundF32(camY),
			PosZ: phrmRoundF32(camZ),
			RotX: phrmRoundF32(camPitch),
			RotY: phrmRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "pharmacy_key",
			Name: "Pharmacy Key Light",
			X:    phrmRoundF32(cx - dist*0.58),
			Y:    phrmRoundF32(cy + dist*1.08),
			PosZ: phrmRoundF32(cz + dist*0.66),
			RotX: -0.62,
			RotY: -0.58,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "apothecary_fill",
			Name: "Apothecary Cabinet Fill",
			X:    phrmRoundF32(cx + spanX*0.72),
			Y:    phrmRoundF32(max(1.6, spanY*0.86)),
			PosZ: phrmRoundF32(cz + spanZ*0.54),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     phrmRoundF32(max(14.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Pharmacy " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Pharmacy - " + report.Type,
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

// BuildPharmacySceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated pharmacy asset.
func BuildPharmacySceneYAML(glbRelPath string, report PharmacyReport) ([]byte, error) {
	doc := BuildPharmacySceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate pharmacy scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode pharmacy scene: %w", err)
	}
	return raw, nil
}

func phrmLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(phrmClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func phrmRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
