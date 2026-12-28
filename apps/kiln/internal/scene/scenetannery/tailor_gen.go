package scenetannery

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

// Supported procedural bespoke tailor shop prop presets for BuildTailor.
const (
	TailorTypeDressMannequin    = "dress-mannequin"
	TailorTypeCuttingTable      = "cutting-table"
	TailorTypeFabricBoltRack    = "fabric-bolt-rack"
	TailorTypeSewingMachineDesk = "sewing-machine-desk"
	TailorTypeTriFoldMirror     = "tri-fold-mirror"
	TailorTypeFittingPodium     = "fitting-podium"
	TailorTypeGarmentRack       = "garment-rack"
	TailorTypeTailorAtelier     = "tailor-atelier"
)

// Supported material and lighting styles for BuildTailor.
const (
	TailorStyleSavileRow       = "savile-row"
	TailorStyleParisianCouture = "parisian-couture"
	TailorStyleMilanVelvet     = "milan-velvet"
	TailorStyleVintageLinen    = "vintage-linen"
)

// Defaults for procedural bespoke tailor shop asset generation.
const (
	DefaultTailorType  = TailorTypeDressMannequin
	DefaultTailorStyle = TailorStyleSavileRow
	DefaultTailorSeed  = int64(1)
)

// TailorTypes returns all 8 supported tailor prop presets in canonical order.
func TailorTypes() []string {
	return []string{
		TailorTypeDressMannequin,
		TailorTypeCuttingTable,
		TailorTypeFabricBoltRack,
		TailorTypeSewingMachineDesk,
		TailorTypeTriFoldMirror,
		TailorTypeFittingPodium,
		TailorTypeGarmentRack,
		TailorTypeTailorAtelier,
	}
}

// TailorStyles returns all 4 supported tailor styles in canonical order.
func TailorStyles() []string {
	return []string{
		TailorStyleSavileRow,
		TailorStyleParisianCouture,
		TailorStyleMilanVelvet,
		TailorStyleVintageLinen,
	}
}

// TailorOptions configures procedural bespoke tailor shop prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, clean UVs,
// outward unit normals, tangents, and multi-material PBR slots.
type TailorOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// TailorReport summarizes a generated procedural tailor prop asset.
type TailorReport struct {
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

type talrDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func talrDefaultDims(preset string) (talrDefaults, bool) {
	switch preset {
	case TailorTypeDressMannequin:
		return talrDefaults{Width: 0.54, Depth: 0.48, Height: 1.68}, true
	case TailorTypeCuttingTable:
		return talrDefaults{Width: 2.20, Depth: 1.12, Height: 1.42}, true
	case TailorTypeFabricBoltRack:
		return talrDefaults{Width: 1.84, Depth: 0.62, Height: 2.18}, true
	case TailorTypeSewingMachineDesk:
		return talrDefaults{Width: 1.24, Depth: 0.62, Height: 1.30}, true
	case TailorTypeTriFoldMirror:
		return talrDefaults{Width: 1.62, Depth: 0.56, Height: 2.02}, true
	case TailorTypeFittingPodium:
		return talrDefaults{Width: 1.48, Depth: 1.48, Height: 1.06}, true
	case TailorTypeGarmentRack:
		return talrDefaults{Width: 1.68, Depth: 0.64, Height: 1.94}, true
	case TailorTypeTailorAtelier:
		return talrDefaults{Width: 7.40, Depth: 5.80, Height: 3.30}, true
	default:
		return talrDefaults{}, false
	}
}

type talrStyleSpec struct {
	walnutRGB     [3]float32
	walnutRough   float32
	brassRGB      [3]float32
	brassRough    float32
	linenRGB      [3]float32
	woolRGB       [3]float32
	silkRGB       [3]float32
	velvetRGB     [3]float32
	ironRGB       [3]float32
	steelRGB      [3]float32
	mirrorRGB     [3]float32
	goldTrimRGB   [3]float32
	parchmentRGB  [3]float32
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

func talrResolveStyle(name string) (string, talrStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultTailorStyle
	}
	switch s {
	case TailorStyleSavileRow:
		return s, talrStyleSpec{
			walnutRGB:     [3]float32{0.24, 0.14, 0.08},
			walnutRough:   0.44,
			brassRGB:      [3]float32{0.82, 0.66, 0.34},
			brassRough:    0.26,
			linenRGB:      [3]float32{0.84, 0.79, 0.68},
			woolRGB:       [3]float32{0.12, 0.17, 0.28},
			silkRGB:       [3]float32{0.14, 0.34, 0.26},
			velvetRGB:     [3]float32{0.52, 0.09, 0.12},
			ironRGB:       [3]float32{0.07, 0.07, 0.08},
			steelRGB:      [3]float32{0.84, 0.86, 0.88},
			mirrorRGB:     [3]float32{0.91, 0.94, 0.96},
			goldTrimRGB:   [3]float32{0.92, 0.76, 0.30},
			parchmentRGB:  [3]float32{0.91, 0.87, 0.78},
			lampRGB:       [3]float32{1.00, 0.84, 0.56},
			lampGain:      4.2,
			skyZenith:     "#1b1613",
			skyHorizon:    "#3f3126",
			skyGround:     "#14100d",
			fogColor:      "#2c221b",
			keyHex:        "#ffe8c4",
			fillHex:       "#ffbd70",
			ambientHex:    "#584536",
			keyIntensity:  2.25,
			fillIntensity: 1.10,
			ambientInt:    0.46,
			iblInt:        0.58,
			fogDensity:    0.0018,
		}, nil
	case TailorStyleParisianCouture:
		return s, talrStyleSpec{
			walnutRGB:     [3]float32{0.68, 0.60, 0.50},
			walnutRough:   0.38,
			brassRGB:      [3]float32{0.88, 0.77, 0.52},
			brassRough:    0.22,
			linenRGB:      [3]float32{0.92, 0.89, 0.84},
			woolRGB:       [3]float32{0.44, 0.43, 0.46},
			silkRGB:       [3]float32{0.82, 0.56, 0.62},
			velvetRGB:     [3]float32{0.38, 0.14, 0.28},
			ironRGB:       [3]float32{0.12, 0.11, 0.13},
			steelRGB:      [3]float32{0.89, 0.90, 0.92},
			mirrorRGB:     [3]float32{0.94, 0.95, 0.97},
			goldTrimRGB:   [3]float32{0.95, 0.84, 0.52},
			parchmentRGB:  [3]float32{0.95, 0.93, 0.89},
			lampRGB:       [3]float32{1.00, 0.91, 0.74},
			lampGain:      3.9,
			skyZenith:     "#2b2628",
			skyHorizon:    "#5b5052",
			skyGround:     "#211d1e",
			fogColor:      "#433b3d",
			keyHex:        "#fff4e4",
			fillHex:       "#ffd2be",
			ambientHex:    "#706466",
			keyIntensity:  2.35,
			fillIntensity: 1.05,
			ambientInt:    0.52,
			iblInt:        0.64,
			fogDensity:    0.0015,
		}, nil
	case TailorStyleMilanVelvet:
		return s, talrStyleSpec{
			walnutRGB:     [3]float32{0.16, 0.09, 0.06},
			walnutRough:   0.34,
			brassRGB:      [3]float32{0.76, 0.56, 0.28},
			brassRough:    0.28,
			linenRGB:      [3]float32{0.78, 0.72, 0.62},
			woolRGB:       [3]float32{0.16, 0.17, 0.19},
			silkRGB:       [3]float32{0.68, 0.32, 0.18},
			velvetRGB:     [3]float32{0.07, 0.34, 0.24},
			ironRGB:       [3]float32{0.05, 0.05, 0.06},
			steelRGB:      [3]float32{0.82, 0.83, 0.85},
			mirrorRGB:     [3]float32{0.88, 0.91, 0.93},
			goldTrimRGB:   [3]float32{0.90, 0.70, 0.26},
			parchmentRGB:  [3]float32{0.87, 0.81, 0.70},
			lampRGB:       [3]float32{1.00, 0.78, 0.44},
			lampGain:      4.6,
			skyZenith:     "#130f0e",
			skyHorizon:    "#32241d",
			skyGround:     "#0e0b0a",
			fogColor:      "#231914",
			keyHex:        "#ffdfb0",
			fillHex:       "#f59e4c",
			ambientHex:    "#4a382c",
			keyIntensity:  2.15,
			fillIntensity: 1.20,
			ambientInt:    0.40,
			iblInt:        0.54,
			fogDensity:    0.0022,
		}, nil
	case TailorStyleVintageLinen:
		return s, talrStyleSpec{
			walnutRGB:     [3]float32{0.44, 0.30, 0.17},
			walnutRough:   0.52,
			brassRGB:      [3]float32{0.72, 0.60, 0.34},
			brassRough:    0.34,
			linenRGB:      [3]float32{0.86, 0.80, 0.67},
			woolRGB:       [3]float32{0.20, 0.30, 0.44},
			silkRGB:       [3]float32{0.78, 0.60, 0.22},
			velvetRGB:     [3]float32{0.48, 0.18, 0.16},
			ironRGB:       [3]float32{0.14, 0.14, 0.15},
			steelRGB:      [3]float32{0.78, 0.80, 0.82},
			mirrorRGB:     [3]float32{0.90, 0.92, 0.90},
			goldTrimRGB:   [3]float32{0.86, 0.72, 0.32},
			parchmentRGB:  [3]float32{0.92, 0.88, 0.76},
			lampRGB:       [3]float32{1.00, 0.90, 0.68},
			lampGain:      3.8,
			skyZenith:     "#24221b",
			skyHorizon:    "#524a38",
			skyGround:     "#1c1914",
			fogColor:      "#3c362a",
			keyHex:        "#fff3d6",
			fillHex:       "#f2c27a",
			ambientHex:    "#635946",
			keyIntensity:  2.30,
			fillIntensity: 1.00,
			ambientInt:    0.50,
			iblInt:        0.60,
			fogDensity:    0.0017,
		}, nil
	default:
		return "", talrStyleSpec{}, fmt.Errorf("scene: unsupported tailor style %q (want one of: %s)", name, strings.Join(TailorStyles(), ", "))
	}
}

type talrResolvedOpts struct {
	preset  string
	style   string
	palette talrStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims talrDefaults
	seed    int64
}

func talrIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func talrResolveOptions(opts TailorOptions) (talrResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultTailorType
	}
	defs, ok := talrDefaultDims(preset)
	if !ok {
		return talrResolvedOpts{}, fmt.Errorf("scene: unsupported tailor type %q (want one of: %s)", opts.Type, strings.Join(TailorTypes(), ", "))
	}

	styleName, pal, err := talrResolveStyle(opts.Style)
	if err != nil {
		return talrResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !talrIsPosFinite(w) {
		return talrResolvedOpts{}, fmt.Errorf("scene: tailor width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !talrIsPosFinite(d) {
		return talrResolvedOpts{}, fmt.Errorf("scene: tailor depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !talrIsPosFinite(h) {
		return talrResolvedOpts{}, fmt.Errorf("scene: tailor height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTailorSeed
	}

	return talrResolvedOpts{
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

// talrRNG is a deterministic xorshift64* PRNG for tailor prop generation.
type talrRNG struct {
	state uint64
}

func talrNewRNG(seed int64) *talrRNG {
	s := uint64(seed) ^ 0x54414c5253455753
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &talrRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *talrRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *talrRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *talrRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

func (r *talrRNG) IntN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// talrMeshBuilder accumulates geometry for one PBR material slot.
type talrMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type talrBuilderSet struct {
	walnut    talrMeshBuilder
	brass     talrMeshBuilder
	linen     talrMeshBuilder
	wool      talrMeshBuilder
	silk      talrMeshBuilder
	velvet    talrMeshBuilder
	iron      talrMeshBuilder
	steel     talrMeshBuilder
	mirror    talrMeshBuilder
	goldTrim  talrMeshBuilder
	parchment talrMeshBuilder
	lampGlow  talrMeshBuilder
}

func (bs *talrBuilderSet) AllBuilders() []*talrMeshBuilder {
	return []*talrMeshBuilder{
		&bs.walnut,
		&bs.brass,
		&bs.linen,
		&bs.wool,
		&bs.silk,
		&bs.velvet,
		&bs.iron,
		&bs.steel,
		&bs.mirror,
		&bs.goldTrim,
		&bs.parchment,
		&bs.lampGlow,
	}
}

func (bs *talrBuilderSet) clothSlot(kind int) *talrMeshBuilder {
	switch kind % 4 {
	case 0:
		return &bs.wool
	case 1:
		return &bs.silk
	case 2:
		return &bs.velvet
	default:
		return &bs.linen
	}
}

func talrClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func talrVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func talrVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func talrVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func talrVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func talrVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func talrVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func talrVecNorm(a [3]float64) [3]float64 {
	l := talrVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func talrToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func talrRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func talrPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *talrMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := talrVecSub(c, a)
	ac := talrVecSub(d, a)
	cr := talrVecCross(ab, ac)
	if talrVecLen(cr) < 1e-12 {
		return
	}
	n := talrVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := talrToVec3(n)
	b.Pos = append(b.Pos, talrToVec3(a), talrToVec3(c), talrToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		talrPlanarUV(a, n, uvScale),
		talrPlanarUV(c, n, uvScale),
		talrPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *talrMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := talrVecSub(c, a)
	ad := talrVecSub(e, a)
	cr := talrVecCross(ab, ad)
	if talrVecLen(cr) < 1e-12 {
		cr = talrVecCross(talrVecSub(d, c), talrVecSub(e, c))
		if talrVecLen(cr) < 1e-12 {
			return
		}
	}
	n := talrVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := talrToVec3(n)
	b.Pos = append(b.Pos, talrToVec3(a), talrToVec3(c), talrToVec3(d), talrToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		talrPlanarUV(a, n, uvScale),
		talrPlanarUV(c, n, uvScale),
		talrPlanarUV(d, n, uvScale),
		talrPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *talrMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *talrMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return talrVecAdd(center, talrRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *talrMeshBuilder) AddBeamBetween(a, c [3]float64, width, thickness float64) {
	dir := talrVecSub(c, a)
	length := talrVecLen(dir)
	if length < 1e-6 || width < 1e-6 || thickness < 1e-6 {
		return
	}
	axis := talrVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(talrVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := talrVecNorm(talrVecCross(ref, axis))
	vAxis := talrVecNorm(talrVecCross(axis, uAxis))

	hu, hv := width*0.5, thickness*0.5
	pt := func(base [3]float64, su, sv float64) [3]float64 {
		return talrVecAdd(base, talrVecAdd(talrVecScale(uAxis, su*hu), talrVecScale(vAxis, sv*hv)))
	}
	a00 := pt(a, -1, -1)
	a10 := pt(a, 1, -1)
	a11 := pt(a, 1, 1)
	a01 := pt(a, -1, 1)
	c00 := pt(c, -1, -1)
	c10 := pt(c, 1, -1)
	c11 := pt(c, 1, 1)
	c01 := pt(c, -1, 1)

	b.AddQuad(a00, a10, c10, c00, 1.0)
	b.AddQuad(a10, a11, c11, c10, 1.0)
	b.AddQuad(a11, a01, c01, c11, 1.0)
	b.AddQuad(a01, a00, c00, c01, 1.0)
	b.AddQuad(a00, a01, a11, a10, 1.0)
	b.AddQuad(c00, c10, c11, c01, 1.0)
}

func (b *talrMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if height < 1e-6 || segs < 3 {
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

		n0 := talrVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := talrVecNorm([3]float64{c1 * nr, ny, s1 * nr})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		v0 := float32(0)
		v1 := float32(height)

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, talrToVec3(p00), talrToVec3(p01), talrToVec3(p11), talrToVec3(p10))
			b.Nrm = append(b.Nrm, talrToVec3(n0), talrToVec3(n0), talrToVec3(n1), talrToVec3(n1))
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

func (b *talrMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	dir := talrVecSub(c, a)
	length := talrVecLen(dir)
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := talrVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(talrVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := talrVecNorm(talrVecCross(ref, axis))
	vAxis := talrVecNorm(talrVecCross(axis, uAxis))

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
		return talrVecAdd(base, talrVecAdd(talrVecScale(uAxis, r*ca), talrVecScale(vAxis, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := talrVecAdd(talrVecScale(uAxis, ca*nr), talrVecScale(vAxis, sa*nr))
		return talrVecNorm(talrVecAdd(radial, talrVecScale(axis, na)))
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
			b.Pos = append(b.Pos, talrToVec3(p00), talrToVec3(p10), talrToVec3(p11), talrToVec3(p01))
			b.Nrm = append(b.Nrm, talrToVec3(n0), talrToVec3(n1), talrToVec3(n1), talrToVec3(n0))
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

func (b *talrMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return talrVecNorm([3]float64{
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
				b.Pos = append(b.Pos, talrToVec3(p00), talrToVec3(p01), talrToVec3(p11), talrToVec3(p10))
				b.Nrm = append(b.Nrm,
					talrToVec3(nrm(phi0, th0)),
					talrToVec3(nrm(phi0, th1)),
					talrToVec3(nrm(phi1, th1)),
					talrToVec3(nrm(phi1, th0)),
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

func (b *talrMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := talrVecAdd(center, talrRotEuler(lp, rx, ry, rz))
		n := talrVecNorm(talrRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, talrToVec3(p00), talrToVec3(p01), talrToVec3(p11), talrToVec3(p10))
			b.Nrm = append(b.Nrm, talrToVec3(n00), talrToVec3(n01), talrToVec3(n11), talrToVec3(n10))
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

func (b *talrMeshBuilder) AddLathe(cx, y0, cz float64, profile [][2]float64, segs int, capBot, capTop bool) {
	if len(profile) < 2 || segs < 3 {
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

			n0 := talrVecNorm([3]float64{c0 * nr, ny, s0 * nr})
			n1 := talrVecNorm([3]float64{c1 * nr, ny, s1 * nr})
			u0 := float32(float64(i) / float64(segs))
			u1 := float32(float64(i+1) / float64(segs))

			if r0 > 1e-6 && r1 > 1e-6 {
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos, talrToVec3(p00), talrToVec3(p01), talrToVec3(p11), talrToVec3(p10))
				b.Nrm = append(b.Nrm, talrToVec3(n0), talrToVec3(n0), talrToVec3(n1), talrToVec3(n1))
				b.Uv = append(b.Uv,
					math3d.Vec2{X: u0, Y: float32(h0)},
					math3d.Vec2{X: u0, Y: float32(h1)},
					math3d.Vec2{X: u1, Y: float32(h1)},
					math3d.Vec2{X: u1, Y: float32(h0)},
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
		r0, h0 := profile[0][0], profile[0][1]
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

// addEllipticalLathe builds a lofted surface from elliptical cross-sections
// [rx, rz, height, zOffset], producing anatomically sculpted dressmaker torsos
// and draped coats with smooth outward normals.
func (b *talrMeshBuilder) addEllipticalLathe(cx, y0, cz float64, profile [][4]float64, segs int, capBot, capTop bool) {
	if len(profile) < 2 || segs < 4 {
		return
	}
	ringPt := func(k int, a float64) [3]float64 {
		rx, rz, h, zo := profile[k][0], profile[k][1], profile[k][2], profile[k][3]
		return [3]float64{
			cx + rx*math.Cos(a),
			y0 + h,
			cz + zo + rz*math.Sin(a),
		}
	}
	for k := 0; k < len(profile)-1; k++ {
		h0, h1 := profile[k][2], profile[k+1][2]
		rx0, rz0, zo0 := profile[k][0], profile[k][1], profile[k][3]
		rx1, rz1, zo1 := profile[k+1][0], profile[k+1][1], profile[k+1][3]
		drx := rx1 - rx0
		drz := rz1 - rz0
		dzo := zo1 - zo0
		dh := h1 - h0

		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p00 := ringPt(k, a0)
			p10 := ringPt(k, a1)
			p11 := ringPt(k+1, a1)
			p01 := ringPt(k+1, a0)

			nrmAt := func(a, rx, rz float64) [3]float64 {
				ca, sa := math.Cos(a), math.Sin(a)
				tProf := [3]float64{drx * ca, dh, dzo + drz*sa}
				tAng := [3]float64{-rx * sa, 0, rz * ca}
				return talrVecNorm(talrVecCross(tProf, tAng))
			}

			n00 := nrmAt(a0, max(1e-4, rx0), max(1e-4, rz0))
			n01 := nrmAt(a0, max(1e-4, rx1), max(1e-4, rz1))
			n11 := nrmAt(a1, max(1e-4, rx1), max(1e-4, rz1))
			n10 := nrmAt(a1, max(1e-4, rx0), max(1e-4, rz0))

			u0 := float32(float64(i) / float64(segs))
			u1 := float32(float64(i+1) / float64(segs))
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, talrToVec3(p00), talrToVec3(p01), talrToVec3(p11), talrToVec3(p10))
			b.Nrm = append(b.Nrm, talrToVec3(n00), talrToVec3(n01), talrToVec3(n11), talrToVec3(n10))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: float32(h0)},
				math3d.Vec2{X: u0, Y: float32(h1)},
				math3d.Vec2{X: u1, Y: float32(h1)},
				math3d.Vec2{X: u1, Y: float32(h0)},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		}
	}
	if capBot {
		center := [3]float64{cx, y0 + profile[0][2], cz + profile[0][3]}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			b.AddTri(center, ringPt(0, a0), ringPt(0, a1), 1.0)
		}
	}
	last := len(profile) - 1
	if capTop {
		center := [3]float64{cx, y0 + profile[last][2], cz + profile[last][3]}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			b.AddTri(center, ringPt(last, a1), ringPt(last, a0), 1.0)
		}
	}
}

func (b *talrMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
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
		nn := talrVecNorm([3]float64{
			float64(n.X) * invSX,
			float64(n.Y) * invSY,
			float64(n.Z) * invSZ,
		})
		b.Nrm[i] = talrToVec3(nn)
	}
}

func talrSetBoundsY(bs *talrBuilderSet) (float64, float64) {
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

func talrAppendBuilder(dst, src *talrMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	base := uint32(len(dst.Pos))
	for i := range src.Pos {
		p := [3]float64{float64(src.Pos[i].X) * scale, float64(src.Pos[i].Y) * scale, float64(src.Pos[i].Z) * scale}
		rp := talrVecAdd(offset, talrRotEuler(p, rx, ry, rz))
		n := [3]float64{float64(src.Nrm[i].X), float64(src.Nrm[i].Y), float64(src.Nrm[i].Z)}
		rn := talrVecNorm(talrRotEuler(n, rx, ry, rz))
		dst.Pos = append(dst.Pos, talrToVec3(rp))
		dst.Nrm = append(dst.Nrm, talrToVec3(rn))
		dst.Uv = append(dst.Uv, src.Uv[i])
	}
	for _, ix := range src.Idx {
		dst.Idx = append(dst.Idx, base+ix)
	}
}

func talrAppendSet(dst, src *talrBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dAll := dst.AllBuilders()
	sAll := src.AllBuilders()
	for i := range dAll {
		talrAppendBuilder(dAll[i], sAll[i], offset, rx, ry, rz, scale)
	}
}

// -----------------------------------------------------------------------------
// Reusable tailor atelier sub-props (gooseneck lamp, fabric bolts, shears,
// pincushions, spools, coat hangers)
// -----------------------------------------------------------------------------

// talrAddGooseneckLamp builds a classic articulated brass atelier task lamp
// with weighted base or clamp, curved gooseneck stem, bell shade, and warm
// emissive tungsten bulb.
func talrAddGooseneckLamp(bs *talrBuilderSet, baseX, baseY, baseZ, aimDirX, aimDirZ, reach, height float64) {
	// Weighted brass base disc & stepped collar.
	bs.brass.AddCylinder(baseX, baseY, baseZ, 0.068, 0.058, 0.018, 16, true, true)
	bs.brass.AddCylinder(baseX, baseY+0.018, baseZ, 0.022, 0.016, 0.028, 12, true, true)
	// Toggle switch knob on base.
	bs.iron.AddCylinder(baseX+aimDirX*0.036, baseY+0.018, baseZ+aimDirZ*0.036, 0.007, 0.006, 0.012, 8, true, true)

	// Segmented curved brass gooseneck stem.
	pts := [][3]float64{
		{baseX, baseY + 0.042, baseZ},
		{baseX - aimDirX*0.02, baseY + height*0.42, baseZ - aimDirZ*0.02},
		{baseX + aimDirX*reach*0.30, baseY + height*0.86, baseZ + aimDirZ*reach*0.30},
		{baseX + aimDirX*reach*0.76, baseY + height*0.98, baseZ + aimDirZ*reach*0.76},
		{baseX + aimDirX*reach, baseY + height*0.80, baseZ + aimDirZ*reach},
	}
	for i := 0; i < len(pts)-1; i++ {
		bs.brass.AddCylinderBetween(pts[i], pts[i+1], 0.0085, 0.0080, 10, true, true)
	}

	// Lamp shade bell angled down toward work surface.
	top := pts[len(pts)-1]
	bot := [3]float64{top[0] + aimDirX*0.035, top[1] - 0.11, top[2] + aimDirZ*0.035}
	bs.brass.AddCylinderBetween(top, bot, 0.024, 0.072, 16, true, false)
	bs.goldTrim.AddCylinderBetween(
		[3]float64{bot[0] - aimDirX*0.004, bot[1] + 0.008, bot[2] - aimDirZ*0.004},
		bot, 0.070, 0.074, 16, false, false,
	)
	// Warm glowing emissive tungsten bulb tucked inside the shade.
	bulbCenter := [3]float64{
		0.45*top[0] + 0.55*bot[0],
		0.45*top[1] + 0.55*bot[1] - 0.012,
		0.45*top[2] + 0.55*bot[2],
	}
	bs.lampGlow.AddSphere(bulbCenter, 0.030, 0.036, 0.030, 8, 12)
}

// talrAddFabricBolt builds a rolled rectangular/cylindrical cloth bolt resting
// at (cx, y0, cz) with core cardboard tube ends, wrapped textile body, and
// parchment belly-band label.
func talrAddFabricBolt(bs *talrBuilderSet, cx, y0, cz, length, radius, yaw float64, clothKind int) {
	cloth := bs.clothSlot(clothKind)
	c, s := math.Cos(yaw), math.Sin(yaw)
	halfL := length * 0.5
	a := [3]float64{cx - c*halfL, y0 + radius, cz - s*halfL}
	b := [3]float64{cx + c*halfL, y0 + radius, cz + s*halfL}
	cloth.AddCylinderBetween(a, b, radius, radius, 14, true, true)

	// Inner cardboard core protruding slightly at both ends.
	coreA := [3]float64{cx - c*(halfL+0.012), y0 + radius, cz - s*(halfL+0.012)}
	coreB := [3]float64{cx + c*(halfL+0.012), y0 + radius, cz + s*(halfL+0.012)}
	bs.parchment.AddCylinderBetween(coreA, a, radius*0.36, radius*0.36, 10, true, false)
	bs.parchment.AddCylinderBetween(b, coreB, radius*0.36, radius*0.36, 10, false, true)

	// Parchment merchant belly-band & brass seal around center of bolt.
	bandA := [3]float64{cx - c*0.038, y0 + radius, cz - s*0.038}
	bandB := [3]float64{cx + c*0.038, y0 + radius, cz + s*0.038}
	bs.parchment.AddCylinderBetween(bandA, bandB, radius+0.003, radius+0.003, 14, false, false)
	bs.goldTrim.AddCylinderBetween(
		[3]float64{cx - c*0.006, y0 + radius, cz - s*0.006},
		[3]float64{cx + c*0.006, y0 + radius, cz + s*0.006},
		radius+0.0045, radius+0.0045, 14, false, false,
	)
}

// talrAddTailorShears builds forged steel & japanned-handle dressmaker's shears
// resting flat on y0.
func talrAddTailorShears(bs *talrBuilderSet, cx, y0, cz, yaw float64) {
	rot := func(lx, ly, lz float64) [3]float64 {
		return talrVecAdd([3]float64{cx, y0, cz}, talrRotEuler([3]float64{lx, ly, lz}, 0, yaw, 0))
	}
	// Two slightly crossed tapered steel blades.
	bs.steel.AddOrientedBox(rot(0.055, 0.006, -0.004), [3]float64{0.145, 0.005, 0.016}, 0, yaw+0.08, 0)
	bs.steel.AddOrientedBox(rot(0.055, 0.011, 0.004), [3]float64{0.145, 0.005, 0.016}, 0, yaw-0.08, 0)
	// Brass pivot screw.
	bs.brass.AddCylinder(rot(-0.012, 0.002, 0)[0], y0+0.002, rot(-0.012, 0.002, 0)[2], 0.006, 0.006, 0.014, 8, true, true)
	// Black japanned finger & thumb handle loops.
	bs.iron.AddTorus(rot(-0.068, 0.010, -0.022), 0.022, 0.0055, 14, 6, 0, yaw, 0)
	bs.iron.AddTorus(rot(-0.072, 0.010, 0.024), 0.028, 0.006, 14, 6, 0, yaw, 0)
}

// talrAddPincushion builds a classic crimson velvet tomato pincushion with
// brass-headed sewing pins resting on y0.
func talrAddPincushion(bs *talrBuilderSet, cx, y0, cz float64, rng *talrRNG) {
	bs.walnut.AddCylinder(cx, y0, cz, 0.036, 0.032, 0.010, 14, true, true)
	bs.velvet.AddSphere([3]float64{cx, y0 + 0.030, cz}, 0.044, 0.026, 0.044, 8, 14)
	bs.brass.AddSphere([3]float64{cx, y0 + 0.054, cz}, 0.006, 0.004, 0.006, 6, 8)
	for i := range 6 {
		ang := float64(i)*math.Pi/3.0 + rng.RangeF(-0.18, 0.18)
		tilt := 0.35 + rng.RangeF(0.0, 0.28)
		p0 := [3]float64{cx + math.Cos(ang)*0.016, y0 + 0.040, cz + math.Sin(ang)*0.016}
		p1 := [3]float64{
			p0[0] + math.Cos(ang)*math.Sin(tilt)*0.034,
			p0[1] + math.Cos(tilt)*0.034,
			p0[2] + math.Sin(ang)*math.Sin(tilt)*0.034,
		}
		bs.steel.AddCylinderBetween(p0, p1, 0.0012, 0.0012, 6, false, false)
		bs.goldTrim.AddSphere(p1, 0.0038, 0.0038, 0.0038, 6, 8)
	}
}

// talrAddThreadSpool builds a wooden bobbin wound with dyed silk or wool thread.
func talrAddThreadSpool(bs *talrBuilderSet, cx, y0, cz, height, radius float64, clothKind int) {
	bs.walnut.AddCylinder(cx, y0, cz, radius, radius, 0.005, 12, true, true)
	bs.clothSlot(clothKind).AddCylinder(cx, y0+0.005, cz, radius*0.86, radius*0.86, height-0.010, 12, false, false)
	bs.walnut.AddCylinder(cx, y0+height-0.005, cz, radius, radius, 0.005, 12, true, true)
	bs.parchment.AddCylinder(cx, y0+height, cz, radius*0.62, radius*0.62, 0.0015, 10, false, true)
}

// -----------------------------------------------------------------------------
// BuildTailor main entry point
// -----------------------------------------------------------------------------

// BuildTailor generates a deterministic procedural bespoke tailor shop prop
// asset aligned flush to y = 0 with clean UVs, outward unit normals, tangents,
// and multi-material PBR slots.
func BuildTailor(opts TailorOptions) (*scenemodel.Built, TailorReport, error) {
	norm, err := talrResolveOptions(opts)
	if err != nil {
		return nil, TailorReport{}, err
	}

	rng := talrNewRNG(norm.seed)
	var bs talrBuilderSet

	switch norm.preset {
	case TailorTypeDressMannequin:
		talrBuildDressMannequin(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TailorTypeCuttingTable:
		talrBuildCuttingTable(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TailorTypeFabricBoltRack:
		talrBuildFabricBoltRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TailorTypeSewingMachineDesk:
		talrBuildSewingMachineDesk(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TailorTypeTriFoldMirror:
		talrBuildTriFoldMirror(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TailorTypeFittingPodium:
		talrBuildFittingPodium(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TailorTypeGarmentRack:
		talrBuildGarmentRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TailorTypeTailorAtelier:
		talrBuildTailorAtelier(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := talrSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type talrSlot struct {
		name        string
		builder     *talrMeshBuilder
		color       math3d.Vec4
		roughness   float32
		metallic    float32
		emissive    math3d.Vec3
		doubleSided bool
	}

	slots := []talrSlot{
		{
			name:      "dark_walnut",
			builder:   &bs.walnut,
			color:     math3d.Vec4{X: pal.walnutRGB[0], Y: pal.walnutRGB[1], Z: pal.walnutRGB[2], W: 1.0},
			roughness: pal.walnutRough,
			metallic:  0.02,
		},
		{
			name:      "brushed_brass",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: pal.brassRough,
			metallic:  0.92,
		},
		{
			name:      "linen_canvas",
			builder:   &bs.linen,
			color:     math3d.Vec4{X: pal.linenRGB[0], Y: pal.linenRGB[1], Z: pal.linenRGB[2], W: 1.0},
			roughness: 0.86,
			metallic:  0.00,
		},
		{
			name:      "dyed_wool",
			builder:   &bs.wool,
			color:     math3d.Vec4{X: pal.woolRGB[0], Y: pal.woolRGB[1], Z: pal.woolRGB[2], W: 1.0},
			roughness: 0.88,
			metallic:  0.00,
		},
		{
			name:      "dyed_silk",
			builder:   &bs.silk,
			color:     math3d.Vec4{X: pal.silkRGB[0], Y: pal.silkRGB[1], Z: pal.silkRGB[2], W: 1.0},
			roughness: 0.36,
			metallic:  0.08,
		},
		{
			name:      "crimson_velvet",
			builder:   &bs.velvet,
			color:     math3d.Vec4{X: pal.velvetRGB[0], Y: pal.velvetRGB[1], Z: pal.velvetRGB[2], W: 1.0},
			roughness: 0.78,
			metallic:  0.02,
		},
		{
			name:      "japanned_iron",
			builder:   &bs.iron,
			color:     math3d.Vec4{X: pal.ironRGB[0], Y: pal.ironRGB[1], Z: pal.ironRGB[2], W: 1.0},
			roughness: 0.22,
			metallic:  0.82,
		},
		{
			name:      "polished_steel",
			builder:   &bs.steel,
			color:     math3d.Vec4{X: pal.steelRGB[0], Y: pal.steelRGB[1], Z: pal.steelRGB[2], W: 1.0},
			roughness: 0.16,
			metallic:  0.96,
		},
		{
			name:      "mirror_glass",
			builder:   &bs.mirror,
			color:     math3d.Vec4{X: pal.mirrorRGB[0], Y: pal.mirrorRGB[1], Z: pal.mirrorRGB[2], W: 1.0},
			roughness: 0.04,
			metallic:  0.96,
		},
		{
			name:      "brass_gold_trim",
			builder:   &bs.goldTrim,
			color:     math3d.Vec4{X: pal.goldTrimRGB[0], Y: pal.goldTrimRGB[1], Z: pal.goldTrimRGB[2], W: 1.0},
			roughness: 0.26,
			metallic:  0.84,
		},
		{
			name:      "parchment_label",
			builder:   &bs.parchment,
			color:     math3d.Vec4{X: pal.parchmentRGB[0], Y: pal.parchmentRGB[1], Z: pal.parchmentRGB[2], W: 1.0},
			roughness: 0.76,
			metallic:  0.00,
		},
		{
			name:      "warm_lamp_glow",
			builder:   &bs.lampGlow,
			color:     math3d.Vec4{X: pal.lampRGB[0], Y: pal.lampRGB[1], Z: pal.lampRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.02,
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
			Indices:   sl.builder.Idx,
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, TailorReport{}, fmt.Errorf("scene: tailor %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, TailorReport{}, fmt.Errorf("scene: tailor %q produced no geometry", norm.preset)
	}

	nodeName := "tailor_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, TailorReport{}, err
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

	report := TailorReport{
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
// 1. Dress Mannequin (dress-mannequin)
// -----------------------------------------------------------------------------

func talrBuildDressMannequin(bs *talrBuilderSet, w, d, h float64, rng *talrRNG) {
	// Ornate dark walnut tripod cabriole pedestal with brass claw ferrules.
	hubY := 0.22
	bs.walnut.AddLathe(0, 0.14, 0, [][2]float64{
		{0.036, 0.00},
		{0.056, 0.05},
		{0.052, 0.12},
		{0.034, 0.18},
		{0.044, 0.22},
		{0.028, 0.26},
	}, 18, true, true)
	bs.brass.AddCylinder(0, 0.39, 0, 0.030, 0.024, 0.028, 16, true, true)

	legSpread := min(w, d) * 0.46
	for i := range 3 {
		ang := float64(i)*(2.0*math.Pi/3.0) + math.Pi/6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{ca * 0.038, hubY, sa * 0.038}
		p1 := [3]float64{ca * (legSpread * 0.56), 0.12, sa * (legSpread * 0.56)}
		p2 := [3]float64{ca * legSpread, 0.026, sa * legSpread}
		bs.walnut.AddBeamBetween(p0, p1, 0.042, 0.034)
		bs.walnut.AddBeamBetween(p1, p2, 0.036, 0.030)
		// Brass ferrule foot resting flush on y = 0.
		bs.brass.AddCylinder(p2[0], 0, p2[2], 0.024, 0.018, 0.030, 12, true, true)
	}

	// Telescoping brushed brass vertical support pole with height-lock thumbscrew collar.
	torsoBotY := 0.78
	bs.brass.AddCylinder(0, 0.41, 0, 0.018, 0.018, 0.24, 16, true, true)
	bs.brass.AddCylinder(0, 0.62, 0, 0.026, 0.026, 0.036, 16, true, true)
	bs.brass.AddCylinderBetween([3]float64{0.022, 0.638, 0}, [3]float64{0.058, 0.638, 0}, 0.005, 0.005, 8, true, true)
	bs.brass.AddSphere([3]float64{0.062, 0.638, 0}, 0.011, 0.011, 0.011, 6, 10)
	bs.brass.AddCylinder(0, 0.65, 0, 0.013, 0.013, torsoBotY-0.63, 14, true, true)

	// Sculpted linen-covered bespoke dressmaker's torso (hip -> waist -> bust -> shoulders -> neck).
	// Profile entries: [rx, rz, localH, zOffset]
	torsoProfile := [][4]float64{
		{0.158, 0.118, 0.00, 0.000},
		{0.184, 0.132, 0.09, -0.006},
		{0.168, 0.120, 0.18, -0.004},
		{0.132, 0.096, 0.28, 0.000},
		{0.136, 0.104, 0.36, 0.006},
		{0.174, 0.136, 0.48, 0.014},
		{0.194, 0.126, 0.58, 0.004},
		{0.182, 0.102, 0.65, -0.004},
		{0.110, 0.078, 0.70, -0.004},
		{0.066, 0.064, 0.74, -0.002},
		{0.062, 0.060, 0.79, -0.002},
	}
	bs.linen.addEllipticalLathe(0, torsoBotY, 0, torsoProfile, 28, true, true)

	// Dark walnut hip base cap & sculpted armhole cap plates.
	bs.walnut.AddCylinder(0, torsoBotY-0.016, 0, 0.150, 0.156, 0.018, 22, true, true)
	for _, side := range []float64{-1, 1} {
		bs.walnut.AddSphere([3]float64{side * 0.186, torsoBotY + 0.59, 0.002}, 0.022, 0.056, 0.052, 8, 12)
	}

	// Black cotton tailoring seam tape rings (waistline, bustline, hipline, center-front vertical).
	bs.iron.AddTorus([3]float64{0, torsoBotY + 0.28, 0}, 0.116, 0.004, 24, 6, 0, 0, 0)
	bs.iron.AddBox(-0.004, torsoBotY+0.02, 0.128, 0.004, torsoBotY+0.68, 0.142)

	// Turned dark walnut & brushed brass neck finial cap.
	neckTopY := torsoBotY + 0.79
	bs.brass.AddCylinder(0, neckTopY-0.004, -0.002, 0.066, 0.064, 0.016, 20, true, true)
	bs.walnut.AddLathe(0, neckTopY+0.012, -0.002, [][2]float64{
		{0.064, 0.00},
		{0.048, 0.024},
		{0.022, 0.048},
		{0.036, 0.072},
		{0.028, 0.098},
		{0.006, 0.118},
	}, 16, true, true)
	bs.brass.AddSphere([3]float64{0, min(h-0.016, neckTopY+0.132), -0.002}, 0.014, 0.016, 0.014, 8, 12)

	// Yellow tailor's measuring tape draped around the neck and hanging down the chest.
	bs.goldTrim.AddTorus([3]float64{0, neckTopY - 0.018, -0.002}, 0.070, 0.007, 20, 6, 0.14, 0, 0)
	bs.goldTrim.AddBox(-0.066, torsoBotY+0.34, 0.126, -0.048, neckTopY-0.02, 0.134)
	bs.goldTrim.AddBox(0.044, torsoBotY+0.42, 0.128, 0.062, neckTopY-0.02, 0.136)
	bs.brass.AddBox(-0.066, torsoBotY+0.32, 0.125, -0.048, torsoBotY+0.345, 0.135)
	bs.brass.AddBox(0.044, torsoBotY+0.40, 0.127, 0.062, torsoBotY+0.425, 0.137)

	// Draped bespoke silk/velvet swatch sash across one shoulder with brass tailoring pins.
	sashSlot := bs.clothSlot(1 + rng.IntN(2))
	sashSlot.AddOrientedBox([3]float64{0.03, torsoBotY + 0.44, 0.124}, [3]float64{0.10, 0.44, 0.014}, 0.06, 0.0, -0.52)
	sashSlot.AddOrientedBox([3]float64{-0.11, torsoBotY + 0.22, 0.118}, [3]float64{0.09, 0.24, 0.012}, 0.04, 0.12, -0.14)
	// Pinned satin swatch card.
	bs.parchment.AddOrientedBox([3]float64{0.10, torsoBotY + 0.36, 0.126}, [3]float64{0.055, 0.072, 0.005}, 0, 0.22, 0.05)

	// Compact brass pedestal accent uplight resting at the base to illuminate the dress form.
	ulX, ulZ := 0.15, 0.16
	bs.brass.AddCylinder(ulX, 0, ulZ, 0.038, 0.032, 0.024, 14, true, true)
	bs.brass.AddCylinderBetween([3]float64{ulX, 0.020, ulZ}, [3]float64{ulX - 0.028, 0.088, ulZ - 0.032}, 0.022, 0.030, 12, true, false)
	bs.lampGlow.AddSphere([3]float64{ulX - 0.024, 0.078, ulZ - 0.028}, 0.018, 0.018, 0.018, 8, 10)
}

// -----------------------------------------------------------------------------
// 2. Cutting Table (cutting-table)
// -----------------------------------------------------------------------------

func talrBuildCuttingTable(bs *talrBuilderSet, w, d, h float64, rng *talrRNG) {
	tableH := min(0.90, h*0.64)
	topThick := 0.056
	hw, hd := w*0.5, d*0.5

	// Heavy beveled dark walnut cutting tabletop.
	bs.walnut.AddBox(-hw, tableH-topThick, -hd, hw, tableH, hd)
	bs.walnut.AddBox(-hw+0.02, tableH-topThick-0.018, -hd+0.02, hw-0.02, tableH-topThick, hd-0.02)

	// Inlaid brushed brass yardstick ruler along the front edge.
	bs.brass.AddBox(-hw+0.12, tableH-0.004, hd-0.058, hw-0.12, tableH+0.002, hd-0.026)
	for i := 0; i <= 10; i++ {
		tx := -hw + 0.16 + float64(i)*(w-0.32)/10.0
		bs.iron.AddBox(tx-0.002, tableH+0.001, hd-0.056, tx+0.002, tableH+0.003, hd-0.032)
	}

	// Apron frame and 3 under-table pattern drawers with brass cup pulls.
	apronBot := tableH - topThick - 0.16
	bs.walnut.AddBox(-hw+0.07, apronBot, -hd+0.07, hw-0.07, tableH-topThick, hd-0.07)
	drawerCount := 3
	drawerW := (w - 0.24) / float64(drawerCount)
	for i := range drawerCount {
		dx0 := -hw + 0.12 + float64(i)*drawerW + 0.014
		dx1 := dx0 + drawerW - 0.028
		dm := 0.5 * (dx0 + dx1)
		bs.walnut.AddBox(dx0, apronBot+0.016, hd-0.072, dx1, tableH-topThick-0.016, hd-0.054)
		// Brass cup pull handle & label holder.
		bs.brass.AddBox(dm-0.048, apronBot+0.062, hd-0.054, dm+0.048, apronBot+0.094, hd-0.040)
		bs.brass.AddCylinderBetween([3]float64{dm - 0.038, apronBot + 0.074, hd - 0.034}, [3]float64{dm + 0.038, apronBot + 0.074, hd - 0.034}, 0.006, 0.006, 8, true, true)
	}

	// 4 sturdy tapered walnut legs with brass foot ferrules.
	legX := hw - 0.10
	legZ := hd - 0.10
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx, lz := sx*legX, sz*legZ
			bs.walnut.AddBox(lx-0.038, 0.06, lz-0.038, lx+0.038, tableH-topThick, lz+0.038)
			bs.brass.AddBox(lx-0.040, 0, lz-0.040, lx+0.040, 0.064, lz+0.040)
		}
	}

	// Lower slatted fabric-bolt storage shelf.
	shelfY := 0.22
	bs.walnut.AddBox(-legX, shelfY-0.022, -legZ, legX, shelfY, legZ)
	// Stacked rolled fabric bolts resting on the lower shelf.
	for i := range 4 {
		bx := -0.58 + float64(i)*0.38
		talrAddFabricBolt(bs, bx, shelfY, -0.04+rng.RangeF(-0.04, 0.04), d*0.66, 0.068, math.Pi*0.5+rng.RangeF(-0.04, 0.04), i)
	}
	talrAddFabricBolt(bs, -0.38, shelfY+0.12, 0.0, d*0.64, 0.064, math.Pi*0.5+0.03, 2)
	talrAddFabricBolt(bs, 0.02, shelfY+0.12, 0.0, d*0.64, 0.064, math.Pi*0.5-0.02, 0)

	// Unrolled bespoke suiting wool cloth draped across the cutting table top.
	bs.wool.AddBox(-0.68, tableH, -0.34, 0.42, tableH+0.010, 0.32)
	// Partially unrolled bolt cylinder at left end of the cloth.
	talrAddFabricBolt(bs, -0.72, tableH, -0.01, 0.68, 0.056, math.Pi*0.5, 0)
	// Brown/parchment cardboard jacket lapel pattern templates pinned onto the wool.
	bs.parchment.AddOrientedBox([3]float64{-0.18, tableH + 0.014, -0.02}, [3]float64{0.46, 0.004, 0.28}, 0, 0.08, 0)
	bs.parchment.AddOrientedBox([3]float64{0.20, tableH + 0.014, 0.08}, [3]float64{0.26, 0.004, 0.34}, 0, -0.14, 0)
	// Heavy round brass pattern weights holding down the templates.
	for _, wp := range [][2]float64{{-0.30, -0.08}, {-0.04, 0.06}, {0.22, -0.02}} {
		bs.brass.AddCylinder(wp[0], tableH+0.016, wp[1], 0.028, 0.026, 0.018, 14, true, true)
		bs.brass.AddCylinder(wp[0], tableH+0.034, wp[1], 0.009, 0.009, 0.014, 10, true, true)
	}

	// Forged tailor's shears, tomato pincushion, wooden L-square, and thread spools on the right.
	talrAddTailorShears(bs, 0.68, tableH, 0.14, 0.48+rng.RangeF(-0.15, 0.15))
	talrAddPincushion(bs, 0.82, tableH, -0.14, rng)
	talrAddThreadSpool(bs, 0.70, tableH, -0.26, 0.058, 0.020, 1)
	talrAddThreadSpool(bs, 0.76, tableH, -0.22, 0.052, 0.018, 2)
	// Wooden tailor's L-square ruler.
	bs.brass.AddBox(0.48, tableH+0.002, -0.34, 0.52, tableH+0.008, 0.02)
	bs.brass.AddBox(0.48, tableH+0.002, -0.34, 0.88, tableH+0.008, -0.30)

	// Articulated brass gooseneck task lamp clamped to rear-right corner.
	talrAddGooseneckLamp(bs, hw-0.18, tableH, -hd+0.16, -0.68, 0.72, 0.28, h-tableH)
}

// -----------------------------------------------------------------------------
// 3. Fabric Bolt Rack (fabric-bolt-rack)
// -----------------------------------------------------------------------------

func talrBuildFabricBoltRack(bs *talrBuilderSet, w, d, h float64, rng *talrRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := 0.12
	corniceH := 0.11

	// Molded dark walnut plinth base with brass kickplate strip.
	bs.walnut.AddBox(-hw, 0, -hd, hw, plinthH, hd)
	bs.brass.AddBox(-hw+0.02, 0.01, hd-0.004, hw-0.02, 0.055, hd+0.004)

	// Side upright stiles, center divider, and slatted rear panel.
	stileW := 0.056
	bs.walnut.AddBox(-hw, plinthH, -hd, -hw+stileW, h-corniceH, hd)
	bs.walnut.AddBox(hw-stileW, plinthH, -hd, hw, h-corniceH, hd)
	bs.walnut.AddBox(-0.024, plinthH, -hd+0.02, 0.024, h-corniceH, hd-0.03)
	bs.walnut.AddBox(-hw+stileW, plinthH, -hd, hw-stileW, h-corniceH, -hd+0.028)

	// Decorative crown cornice molding at the top.
	bs.walnut.AddBox(-hw-0.03, h-corniceH, -hd-0.02, hw+0.03, h-0.04, hd+0.04)
	bs.walnut.AddBox(-hw-0.05, h-0.04, -hd-0.03, hw+0.05, h, hd+0.06)
	bs.brass.AddBox(-hw-0.01, h-corniceH-0.012, hd+0.002, hw+0.01, h-corniceH+0.006, hd+0.018)

	// 4 tiered horizontal shelves with front brass retaining rods & label plates.
	shelfYs := []float64{0.14, 0.62, 1.10, 1.58}
	for si, sy := range shelfYs {
		bs.walnut.AddBox(-hw+stileW, sy-0.032, -hd+0.028, hw-stileW, sy, hd-0.01)
		// Brass front retaining rail & end brackets.
		bs.brass.AddCylinderBetween([3]float64{-hw + stileW, sy + 0.042, hd - 0.028}, [3]float64{hw - stileW, sy + 0.042, hd - 0.028}, 0.008, 0.008, 10, true, true)
		bs.brass.AddBox(-0.06, sy-0.026, hd-0.012, 0.06, sy-0.006, hd+0.002)

		// Populate both left and right bays with richly colored fabric bolts.
		for _, bayCenter := range []float64{-hw * 0.5, hw * 0.5} {
			if si == 0 {
				// Bottom bay: tall vertical standing bolts leaning slightly back.
				for k := range 4 {
					bx := bayCenter - 0.30 + float64(k)*0.20
					cloth := bs.clothSlot(si + k + rng.IntN(2))
					r := 0.062 + rng.RangeF(-0.006, 0.006)
					boltH := 0.40 + rng.RangeF(-0.03, 0.03)
					cloth.AddCylinder(bx, sy, 0.02, r, r, boltH, 14, true, true)
					bs.parchment.AddCylinder(bx, sy+boltH*0.42, 0.02, r+0.003, r+0.003, 0.055, 14, false, false)
					bs.parchment.AddCylinder(bx, sy+boltH, 0.02, r*0.34, r*0.34, 0.014, 10, false, true)
				}
			} else {
				// Upper bays: stacked horizontal fabric bolts perpendicular to shelf face.
				for k := range 3 {
					bx := bayCenter - 0.24 + float64(k)*0.24
					r := 0.066 + rng.RangeF(-0.005, 0.005)
					talrAddFabricBolt(bs, bx, sy, 0.02, d*0.78, r, math.Pi*0.5+rng.RangeF(-0.03, 0.03), si*3+k)
				}
				// Second row resting in the valleys.
				for k := range 2 {
					bx := bayCenter - 0.12 + float64(k)*0.24
					r := 0.060 + rng.RangeF(-0.004, 0.004)
					talrAddFabricBolt(bs, bx, sy+0.118, 0.03, d*0.76, r, math.Pi*0.5+rng.RangeF(-0.03, 0.03), si*2+k+1)
				}
			}
		}
	}

	// Twin overhead brass picture/gallery lamps mounted to the cornice illuminating the bolts.
	for _, gx := range []float64{-hw * 0.48, hw * 0.48} {
		bs.brass.AddCylinderBetween([3]float64{gx, h - 0.04, hd + 0.04}, [3]float64{gx, h - 0.02, hd + 0.22}, 0.009, 0.009, 8, true, true)
		bs.brass.AddCylinderBetween([3]float64{gx - 0.24, h - 0.02, hd + 0.22}, [3]float64{gx + 0.24, h - 0.02, hd + 0.22}, 0.018, 0.018, 12, true, true)
		bs.lampGlow.AddBox(gx-0.21, h-0.042, hd+0.205, gx+0.21, h-0.028, hd+0.232)
	}
}

// -----------------------------------------------------------------------------
// 4. Sewing Machine Desk (sewing-machine-desk)
// -----------------------------------------------------------------------------

func talrBuildSewingMachineDesk(bs *talrBuilderSet, w, d, h float64, rng *talrRNG) {
	deskH := 0.76
	hw, hd := w*0.5, d*0.5

	// Dark walnut cabinet tabletop with hinged left drop-leaf extension.
	bs.walnut.AddBox(-hw, deskH-0.036, -hd, hw, deskH, hd)
	bs.brass.AddBox(-hw+0.28, deskH-0.004, -hd+0.08, -hw+0.30, deskH+0.002, -hd+0.18)
	bs.brass.AddBox(-hw+0.28, deskH-0.004, hd-0.18, -hw+0.30, deskH+0.002, hd-0.08)

	// Left & right banks of 3 small notions drawers with brass knob pulls.
	for _, side := range []float64{-1, 1} {
		x0 := side * (hw - 0.28)
		x1 := side * (hw - 0.04)
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		bs.walnut.AddBox(x0, deskH-0.38, -hd+0.04, x1, deskH-0.036, hd-0.04)
		for row := range 3 {
			dy0 := deskH - 0.36 + float64(row)*0.105
			dy1 := dy0 + 0.092
			mx := 0.5 * (x0 + x1)
			bs.walnut.AddBox(x0+0.014, dy0, hd-0.042, x1-0.014, dy1, hd-0.026)
			bs.brass.AddSphere([3]float64{mx, 0.5 * (dy0 + dy1), hd - 0.012}, 0.011, 0.011, 0.011, 6, 10)
		}
	}

	// Ornate black japanned cast-iron treadle base frame with spoked flywheel & foot pedal.
	for _, side := range []float64{-1, 1} {
		fx := side * (hw - 0.14)
		// Front & rear curved iron legs.
		bs.iron.AddBeamBetween([3]float64{fx, 0.02, -hd + 0.07}, [3]float64{fx, deskH - 0.04, -hd + 0.09}, 0.026, 0.022)
		bs.iron.AddBeamBetween([3]float64{fx, 0.02, hd - 0.07}, [3]float64{fx, deskH - 0.04, hd - 0.09}, 0.026, 0.022)
		// Diagonal X-brace iron scrollwork.
		bs.iron.AddBeamBetween([3]float64{fx, 0.08, -hd + 0.08}, [3]float64{fx, deskH - 0.20, hd - 0.08}, 0.018, 0.016)
		bs.iron.AddBeamBetween([3]float64{fx, 0.08, hd - 0.08}, [3]float64{fx, deskH - 0.20, -hd + 0.08}, 0.018, 0.016)
		// Bottom skid bar resting on brass casters at y = 0.
		bs.iron.AddBox(fx-0.020, 0.024, -hd+0.05, fx+0.020, 0.052, hd-0.05)
		bs.brass.AddCylinder(fx, 0, -hd+0.08, 0.016, 0.016, 0.026, 10, true, true)
		bs.brass.AddCylinder(fx, 0, hd-0.08, 0.016, 0.016, 0.026, 10, true, true)
	}
	// Cross tie rod & cast-iron foot treadle plate.
	bs.iron.AddCylinderBetween([3]float64{-hw + 0.14, 0.16, 0}, [3]float64{hw - 0.14, 0.16, 0}, 0.010, 0.010, 10, true, true)
	bs.iron.AddOrientedBox([3]float64{0, 0.16, 0.02}, [3]float64{0.34, 0.016, 0.24}, 0.16, 0, 0)
	// Large spoked cast-iron flywheel on right inner side.
	fwX := hw - 0.22
	bs.iron.AddTorus([3]float64{fwX, 0.26, 0}, 0.165, 0.014, 24, 8, 0, 0, math.Pi*0.5)
	for i := range 5 {
		ang := float64(i) * (2.0 * math.Pi / 5.0)
		bs.iron.AddCylinderBetween(
			[3]float64{fwX, 0.26, 0},
			[3]float64{fwX, 0.26 + math.Cos(ang)*0.16, math.Sin(ang) * 0.16},
			0.007, 0.007, 8, false, false,
		)
	}
	// Leather/walnut drive belt rising from flywheel to machine handwheel.
	bs.walnut.AddCylinderBetween([3]float64{fwX, 0.36, 0.06}, [3]float64{0.24, deskH + 0.14, 0.02}, 0.005, 0.005, 6, false, false)

	// Classic black japanned cast-iron sewing machine with gold filigree trim.
	mY := deskH
	// Machine flat bed plate & polished steel needle throat plate.
	bs.iron.AddBox(-0.24, mY, -0.11, 0.24, mY+0.032, 0.11)
	bs.goldTrim.AddBox(-0.23, mY+0.032, -0.10, 0.23, mY+0.035, -0.088)
	bs.goldTrim.AddBox(-0.23, mY+0.032, 0.088, 0.23, mY+0.035, 0.10)
	bs.steel.AddBox(-0.20, mY+0.032, -0.055, -0.10, mY+0.036, 0.055)
	// Right upright cast-iron pillar & curved upper arm.
	bs.iron.AddCylinder(0.15, mY+0.03, 0, 0.046, 0.040, 0.21, 16, true, true)
	bs.iron.AddCylinderBetween([3]float64{0.15, mY + 0.22, 0}, [3]float64{-0.15, mY + 0.22, 0}, 0.036, 0.032, 16, true, true)
	// Gold medallion emblem & pinstripe band along the sewing arm.
	bs.goldTrim.AddCylinderBetween([3]float64{0.09, mY + 0.22, 0}, [3]float64{0.07, mY + 0.22, 0}, 0.037, 0.037, 16, false, false)
	bs.goldTrim.AddCylinderBetween([3]float64{-0.06, mY + 0.22, 0}, [3]float64{-0.08, mY + 0.22, 0}, 0.035, 0.035, 16, false, false)
	// Left needle-head housing, presser foot, tension dial & needle bar.
	bs.iron.AddCylinder(-0.15, mY+0.13, 0, 0.028, 0.032, 0.12, 14, true, true)
	bs.steel.AddCylinder(-0.15, mY+0.042, 0, 0.005, 0.005, 0.092, 8, true, true)
	bs.steel.AddBox(-0.165, mY+0.036, -0.012, -0.135, mY+0.044, 0.012)
	bs.steel.AddCylinderBetween([3]float64{-0.15, mY + 0.17, 0.028}, [3]float64{-0.15, mY + 0.17, 0.054}, 0.016, 0.014, 12, true, true)
	// Polished steel right-hand balance handwheel.
	bs.steel.AddTorus([3]float64{0.23, mY + 0.17, 0}, 0.066, 0.011, 20, 8, 0, 0, math.Pi*0.5)
	bs.steel.AddCylinderBetween([3]float64{0.19, mY + 0.17, 0}, [3]float64{0.24, mY + 0.17, 0}, 0.014, 0.014, 12, true, true)
	// Brass spool pin with silk thread spool atop the arm.
	bs.brass.AddCylinder(0.11, mY+0.25, 0, 0.004, 0.004, 0.062, 8, true, true)
	talrAddThreadSpool(bs, 0.11, mY+0.252, 0, 0.046, 0.016, 2)

	// Swatch of dyed silk cloth feeding under the presser foot & desk accessories.
	bs.silk.AddOrientedBox([3]float64{-0.22, mY + 0.038, 0.02}, [3]float64{0.24, 0.006, 0.18}, 0, 0.08, 0)
	talrAddPincushion(bs, 0.42, deskH, 0.14, rng)
	talrAddThreadSpool(bs, 0.48, deskH, -0.08, 0.054, 0.018, 0)
	talrAddThreadSpool(bs, 0.52, deskH, -0.02, 0.048, 0.016, 1)

	// Warm emissive brass gooseneck sewing task lamp mounted at rear-left of desk.
	talrAddGooseneckLamp(bs, -hw+0.14, deskH, -hd+0.12, 0.72, 0.52, 0.24, h-deskH)
}

// -----------------------------------------------------------------------------
// 5. Tri-Fold Mirror (tri-fold-mirror)
// -----------------------------------------------------------------------------

func talrBuildTriFoldMirror(bs *talrBuilderSet, w, d, h float64, rng *talrRNG) {
	centerW := w * 0.44
	wingW := w * 0.30
	wingAng := 0.42 + rng.RangeF(-0.04, 0.04) // ~24 deg angled inward toward viewer
	frameT := 0.048
	frameBorder := 0.068
	panelBotY := 0.10
	panelTopY := h - 0.12

	// Helper to build one framed mirror panel in local space (centered on X=0, facing +Z).
	buildPanel := func(dst *talrBuilderSet, pw float64, archedTop bool) {
		hpw := pw * 0.5
		// Left, right, bottom, and top dark walnut rails.
		dst.walnut.AddBox(-hpw, panelBotY, -frameT*0.5, -hpw+frameBorder, panelTopY, frameT*0.5)
		dst.walnut.AddBox(hpw-frameBorder, panelBotY, -frameT*0.5, hpw, panelTopY, frameT*0.5)
		dst.walnut.AddBox(-hpw, panelBotY, -frameT*0.5, hpw, panelBotY+frameBorder, frameT*0.5)
		dst.walnut.AddBox(-hpw, panelTopY-frameBorder, -frameT*0.5, hpw, panelTopY, frameT*0.5)
		// Rear walnut backing board.
		dst.walnut.AddBox(-hpw+0.01, panelBotY+0.01, -frameT*0.5, hpw-0.01, panelTopY-0.01, -frameT*0.18)
		// Inner brushed brass fillet bead around the glass.
		dst.brass.AddBox(-hpw+frameBorder, panelBotY+frameBorder, frameT*0.10, hpw-frameBorder, panelTopY-frameBorder, frameT*0.26)
		// Reflective silvered mirror glass pane.
		dst.mirror.AddBox(-hpw+frameBorder+0.012, panelBotY+frameBorder+0.012, frameT*0.16, hpw-frameBorder-0.012, panelTopY-frameBorder-0.012, frameT*0.30)
		// Lower walnut plinth feet with brass ferrules resting flush on y = 0.
		for _, sx := range []float64{-1, 1} {
			fx := sx * (hpw - 0.06)
			dst.walnut.AddBox(fx-0.032, 0.024, -0.09, fx+0.032, panelBotY, 0.09)
			dst.brass.AddCylinder(fx, 0, -0.06, 0.014, 0.014, 0.026, 10, true, true)
			dst.brass.AddCylinder(fx, 0, 0.06, 0.014, 0.014, 0.026, 10, true, true)
		}
		if archedTop {
			// Crown pediment crest rail with brass finial medallion.
			dst.walnut.AddBox(-hpw-0.025, panelTopY, -frameT*0.62, hpw+0.025, panelTopY+0.055, frameT*0.68)
			dst.walnut.AddBox(-hpw*0.55, panelTopY+0.055, -frameT*0.52, hpw*0.55, panelTopY+0.10, frameT*0.58)
			dst.brass.AddSphere([3]float64{0, panelTopY + 0.115, 0.01}, 0.022, 0.022, 0.022, 8, 12)
		} else {
			dst.walnut.AddBox(-hpw-0.015, panelTopY, -frameT*0.55, hpw+0.015, panelTopY+0.042, frameT*0.60)
		}
	}

	// Center mirror panel at z = -d*0.22.
	centerZ := -d * 0.22
	var center talrBuilderSet
	buildPanel(&center, centerW, true)
	talrAppendSet(bs, &center, [3]float64{0, 0, centerZ}, 0, 0, 0, 1.0)

	// Left & right hinged wing panels angled forward toward the client.
	for _, side := range []float64{-1, 1} {
		hingeX := side * (centerW * 0.5)
		// 3 brushed brass barrel hinges along each vertical seam.
		for _, hy := range []float64{0.34, 1.02, 1.66} {
			bs.brass.AddCylinder(hingeX, hy-0.036, centerZ+frameT*0.48, 0.010, 0.010, 0.072, 10, true, true)
		}
		var wing talrBuilderSet
		buildPanel(&wing, wingW, false)
		yaw := -side * wingAng
		cx := hingeX + side*(wingW*0.5)*math.Cos(wingAng)
		cz := centerZ + (wingW*0.5)*math.Sin(wingAng)
		talrAppendSet(bs, &wing, [3]float64{cx, 0, cz}, 0, yaw, 0, 1.0)
	}

	// Twin warm brass vanity sconce lamps mounted at the upper left & right of the center panel.
	sconceY := panelTopY - 0.24
	for _, sx := range []float64{-1, 1} {
		lx := sx * (centerW*0.5 - 0.034)
		bs.brass.AddCylinderBetween([3]float64{lx, sconceY, centerZ + frameT*0.46}, [3]float64{lx, sconceY, centerZ + frameT*0.46 + 0.09}, 0.018, 0.010, 10, true, true)
		bs.brass.AddCylinder(lx, sconceY+0.01, centerZ+frameT*0.46+0.09, 0.014, 0.028, 0.042, 12, true, true)
		bs.lampGlow.AddSphere([3]float64{lx, sconceY + 0.072, centerZ + frameT*0.46 + 0.09}, 0.032, 0.042, 0.032, 8, 12)
	}
}

// -----------------------------------------------------------------------------
// 6. Fitting Podium (fitting-podium)
// -----------------------------------------------------------------------------

func talrBuildFittingPodium(bs *talrBuilderSet, w, d, h float64, rng *talrRNG) {
	rOuter := min(w, d) * 0.48
	rUpper := rOuter * 0.78
	tier1H := 0.14
	tier2H := 0.28

	// Lower octagonal dark walnut dais step with brushed brass stair-nosing trim.
	bs.walnut.AddCylinder(0, 0, 0, rOuter, rOuter, tier1H, 8, true, true)
	bs.brass.AddCylinder(0, tier1H-0.014, 0, rOuter+0.008, rOuter+0.008, 0.016, 8, false, true)
	bs.velvet.AddCylinder(0, tier1H, 0, rOuter*0.95, rOuter*0.95, 0.010, 8, false, true)

	// Upper octagonal dark walnut podium platform topped with plush crimson velvet carpet.
	bs.walnut.AddCylinder(0, tier1H, 0, rUpper, rUpper, tier2H-tier1H, 8, true, true)
	bs.brass.AddCylinder(0, tier2H-0.014, 0, rUpper+0.008, rUpper+0.008, 0.016, 8, false, true)
	bs.velvet.AddCylinder(0, tier2H, 0, rUpper*0.93, rUpper*0.93, 0.014, 8, false, true)
	// Decorative inlaid brass perimeter ring on the velvet top.
	bs.goldTrim.AddTorus([3]float64{0, tier2H + 0.014, 0}, rUpper*0.84, 0.005, 24, 6, 0, 0, 0)

	// Two curved brushed brass stanchion posts on rear-left & rear-right with draped velvet rope.
	postH := min(h, tier2H+0.76)
	p1 := [3]float64{-rUpper * 0.62, tier2H, -rUpper * 0.56}
	p2 := [3]float64{rUpper * 0.62, tier2H, -rUpper * 0.56}
	for _, p := range [][3]float64{p1, p2} {
		bs.brass.AddCylinder(p[0], p[1], p[2], 0.044, 0.032, 0.028, 14, true, true)
		bs.brass.AddCylinder(p[0], p[1]+0.028, p[2], 0.016, 0.014, postH-p[1]-0.056, 12, true, true)
		bs.brass.AddSphere([3]float64{p[0], postH - 0.018, p[2]}, 0.026, 0.026, 0.026, 8, 12)
	}
	// Catenary velvet barrier rope between the two stanchions.
	ropeSegs := 8
	for i := range ropeSegs {
		t0 := float64(i) / float64(ropeSegs)
		t1 := float64(i+1) / float64(ropeSegs)
		pt := func(t float64) [3]float64 {
			sag := 0.14 * 4.0 * t * (1.0 - t)
			return [3]float64{
				p1[0]*(1-t) + p2[0]*t,
				postH - 0.07 - sag,
				p1[2]*(1-t) + p2[2]*t,
			}
		}
		bs.velvet.AddCylinderBetween(pt(t0), pt(t1), 0.014, 0.014, 10, true, true)
	}

	// Tailor's standing brass chalk hem-marker gauge resting on the podium.
	hmX, hmZ := rUpper*0.44, rUpper*0.24
	bs.iron.AddCylinder(hmX, tier2H+0.014, hmZ, 0.075, 0.068, 0.022, 14, true, true)
	bs.brass.AddCylinder(hmX, tier2H+0.036, hmZ, 0.008, 0.008, 0.62, 10, true, true)
	// Sliding chalk puffer clamp & rubber bulb.
	clampY := tier2H + 0.34 + rng.RangeF(-0.05, 0.05)
	bs.brass.AddBox(hmX-0.022, clampY-0.018, hmZ-0.022, hmX+0.022, clampY+0.018, hmZ+0.022)
	bs.parchment.AddCylinderBetween([3]float64{hmX, clampY, hmZ}, [3]float64{hmX - 0.072, clampY, hmZ}, 0.008, 0.004, 8, true, true)
	bs.velvet.AddSphere([3]float64{hmX + 0.048, clampY - 0.012, hmZ}, 0.024, 0.018, 0.018, 8, 10)

	// 4 warm brass recessed step uplight pods around the lower octagonal rim.
	for i := range 4 {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		ux := math.Cos(ang) * (rOuter * 0.88)
		uz := math.Sin(ang) * (rOuter * 0.88)
		bs.brass.AddCylinder(ux, tier1H, uz, 0.030, 0.026, 0.016, 12, true, true)
		bs.lampGlow.AddCylinder(ux, tier1H+0.016, uz, 0.020, 0.020, 0.006, 12, false, true)
	}
}

// -----------------------------------------------------------------------------
// 7. Garment Rack (garment-rack)
// -----------------------------------------------------------------------------

func talrBuildGarmentRack(bs *talrBuilderSet, w, d, h float64, rng *talrRNG) {
	hw, hd := w*0.5, d*0.5
	railY := h - 0.22
	casterH := 0.055

	// Heavy dark walnut end trestle columns with arched base skids & brass swivel casters.
	for _, side := range []float64{-1, 1} {
		tx := side * (hw - 0.08)
		// Base skid beam.
		bs.walnut.AddBox(tx-0.036, casterH, -hd+0.04, tx+0.036, casterH+0.058, hd-0.04)
		// Front & rear brass swivel casters flush with y = 0.
		for _, sz := range []float64{-1, 1} {
			cz := sz * (hd - 0.09)
			bs.brass.AddCylinder(tx, 0.032, cz, 0.016, 0.016, casterH-0.026, 10, true, true)
			bs.iron.AddTorus([3]float64{tx, 0.022, cz}, 0.014, 0.008, 12, 6, 0, 0, math.Pi*0.5)
		}
		// Vertical turned walnut column & angled support braces.
		bs.walnut.AddCylinder(tx, casterH+0.058, 0, 0.030, 0.024, railY-(casterH+0.058), 14, true, true)
		bs.walnut.AddBeamBetween([3]float64{tx, casterH + 0.05, -hd + 0.10}, [3]float64{tx, casterH + 0.34, 0}, 0.028, 0.028)
		bs.walnut.AddBeamBetween([3]float64{tx, casterH + 0.05, hd - 0.10}, [3]float64{tx, casterH + 0.34, 0}, 0.028, 0.028)
		// Brass top collar & finial.
		bs.brass.AddCylinder(tx, railY-0.026, 0, 0.032, 0.032, 0.052, 14, true, true)
		bs.brass.AddSphere([3]float64{tx, railY + 0.044, 0}, 0.026, 0.028, 0.026, 8, 12)
	}

	// Lower walnut accessory/shoe shelf with stacked bespoke hat boxes.
	shelfY := casterH + 0.08
	bs.walnut.AddBox(-hw+0.08, shelfY-0.024, -hd+0.12, hw-0.08, shelfY, hd-0.12)
	// Hat boxes resting on lower shelf.
	bs.linen.AddCylinder(-0.42, shelfY, 0, 0.15, 0.15, 0.16, 18, true, true)
	bs.velvet.AddCylinder(-0.42, shelfY+0.14, 0, 0.156, 0.156, 0.032, 18, true, true)
	bs.parchment.AddCylinder(0.44, shelfY, 0, 0.14, 0.14, 0.14, 18, true, true)
	bs.wool.AddCylinder(0.44, shelfY+0.12, 0, 0.146, 0.146, 0.030, 18, true, true)

	// Brushed brass hanging crossbar extending slightly past columns with turned end finials.
	bs.brass.AddCylinderBetween([3]float64{-hw + 0.02, railY, 0}, [3]float64{hw - 0.02, railY, 0}, 0.017, 0.017, 14, true, true)
	bs.brass.AddSphere([3]float64{-hw + 0.01, railY, 0}, 0.022, 0.022, 0.022, 8, 10)
	bs.brass.AddSphere([3]float64{hw - 0.01, railY, 0}, 0.022, 0.022, 0.022, 8, 10)

	// 6 tailored bespoke suit jackets / overcoats hanging on contoured walnut hangers.
	garmentCount := 6
	span := w - 0.38
	for i := range garmentCount {
		gx := -span*0.5 + float64(i)*span/float64(garmentCount-1) + rng.RangeF(-0.012, 0.012)
		// Brass hook & contoured walnut hanger bar.
		bs.brass.AddTorus([3]float64{gx, railY + 0.008, 0}, 0.022, 0.004, 12, 6, 0, math.Pi*0.5, 0)
		bs.brass.AddCylinder(gx, railY-0.068, 0, 0.0035, 0.0035, 0.056, 8, true, true)
		bs.walnut.AddBeamBetween([3]float64{gx, railY - 0.065, 0}, [3]float64{gx, railY - 0.125, -0.20}, 0.018, 0.026)
		bs.walnut.AddBeamBetween([3]float64{gx, railY - 0.065, 0}, [3]float64{gx, railY - 0.125, 0.20}, 0.018, 0.026)

		// Sculpted hanging jacket torso & sleeves.
		cloth := bs.clothSlot(i)
		coatLen := 0.78 + rng.RangeF(-0.06, 0.10)
		shoulderY := railY - 0.12
		hemY := shoulderY - coatLen
		// Jacket body slab (wider along Z across hanger shoulders, narrow along X).
		cloth.AddBox(gx-0.042, hemY, -0.21, gx+0.042, shoulderY, 0.21)
		// Draped left & right sleeves.
		cloth.AddBox(gx-0.036, hemY+0.12, -0.24, gx+0.036, shoulderY-0.02, -0.19)
		cloth.AddBox(gx-0.036, hemY+0.12, 0.19, gx+0.036, shoulderY-0.02, 0.24)
		// Contrasting silk lapel & brass cuff buttons.
		bs.silk.AddBox(gx-0.046, shoulderY-0.28, -0.07, gx-0.041, shoulderY-0.02, 0.07)
		bs.goldTrim.AddSphere([3]float64{gx - 0.045, hemY + 0.34, 0.02}, 0.007, 0.007, 0.007, 6, 8)
		bs.goldTrim.AddSphere([3]float64{gx - 0.045, hemY + 0.26, 0.02}, 0.007, 0.007, 0.007, 6, 8)
	}

	// Overhead brass showcase lighting arch with warm emissive gallery bulbs.
	archY := h - 0.03
	bs.brass.AddCylinder(-hw+0.08, railY+0.02, 0, 0.010, 0.010, archY-railY-0.02, 10, true, true)
	bs.brass.AddCylinder(hw-0.08, railY+0.02, 0, 0.010, 0.010, archY-railY-0.02, 10, true, true)
	bs.brass.AddCylinderBetween([3]float64{-hw + 0.08, archY, 0}, [3]float64{hw - 0.08, archY, 0}, 0.011, 0.011, 10, true, true)
	for _, lx := range []float64{-0.42, 0, 0.42} {
		bs.brass.AddCylinder(lx, archY-0.042, 0, 0.028, 0.016, 0.040, 12, true, true)
		bs.lampGlow.AddSphere([3]float64{lx, archY - 0.048, 0}, 0.020, 0.020, 0.020, 8, 10)
	}
}

// -----------------------------------------------------------------------------
// 8. Tailor Atelier (tailor-atelier) — full bespoke diorama scene
// -----------------------------------------------------------------------------

func talrBuildTailorAtelier(bs *talrBuilderSet, w, d, h float64, rng *talrRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.08
	wallT := 0.16
	wallZ := -hd + wallT

	// Dark walnut herringbone floor deck with brass threshold trim.
	bs.walnut.AddBox(-hw, 0, -hd, hw, floorH, hd)
	bs.brass.AddBox(-hw+0.04, floorH-0.004, hd-0.06, hw-0.04, floorH+0.004, hd-0.02)

	// Wainscoted rear & left atelier walls (dark walnut dado below, warm parchment plaster above).
	dadoH := 1.12
	bs.walnut.AddBox(-hw, floorH, -hd, hw, floorH+dadoH, wallZ)
	bs.parchment.AddBox(-hw, floorH+dadoH, -hd, hw, h, wallZ)
	// Chair rail & crown molding along rear wall.
	bs.walnut.AddBox(-hw, floorH+dadoH-0.03, wallZ, hw, floorH+dadoH+0.03, wallZ+0.035)
	bs.walnut.AddBox(-hw, h-0.12, wallZ, hw, h, wallZ+0.06)

	// Left return wall with recessed wainscot panels.
	bs.walnut.AddBox(-hw, floorH, -hd, -hw+wallT, floorH+dadoH, hd*0.55)
	bs.parchment.AddBox(-hw, floorH+dadoH, -hd, -hw+wallT, h, hd*0.55)
	bs.walnut.AddBox(-hw+wallT, floorH+dadoH-0.03, -hd, -hw+wallT+0.035, floorH+dadoH+0.03, hd*0.55)

	// 1. Rear-left tall fabric bolt merchant rack against the rear wall.
	var rack talrBuilderSet
	talrBuildFabricBoltRack(&rack, 1.84, 0.62, 2.18, rng)
	talrAppendSet(bs, &rack, [3]float64{-2.25, floorH, wallZ + 0.34}, 0, 0, 0, 1.0)

	// 2. Rear-center rolling bespoke garment rack filled with tailored jackets.
	var garments talrBuilderSet
	talrBuildGarmentRack(&garments, 1.68, 0.64, 1.94, rng)
	talrAppendSet(bs, &garments, [3]float64{0.05, floorH, wallZ + 0.42}, 0, 0, 0, 1.0)

	// 3. Rear-right full-length tri-fold cheval fitting mirror.
	var mirror talrBuilderSet
	talrBuildTriFoldMirror(&mirror, 1.62, 0.56, 2.02, rng)
	talrAppendSet(bs, &mirror, [3]float64{2.35, floorH, wallZ + 0.58}, 0, -0.32, 0, 1.0)

	// 4. Right-foreground octagonal crimson-velvet fitting podium in front of the mirror.
	var podium talrBuilderSet
	talrBuildFittingPodium(&podium, 1.48, 1.48, 1.06, rng)
	talrAppendSet(bs, &podium, [3]float64{2.10, floorH, 0.85}, 0, -0.26, 0, 1.0)

	// 5. Center-foreground master tailor's cutting table with wool cloth, shears & gooseneck lamp.
	var table talrBuilderSet
	talrBuildCuttingTable(&table, 2.20, 1.12, 1.42, rng)
	talrAppendSet(bs, &table, [3]float64{-0.55, floorH, 0.92}, 0, 0, 0, 1.0)

	// 6. Left-foreground vintage treadle sewing machine desk angled slightly toward the light.
	var sewing talrBuilderSet
	talrBuildSewingMachineDesk(&sewing, 1.24, 0.62, 1.30, rng)
	talrAppendSet(bs, &sewing, [3]float64{-2.78, floorH, 0.60}, 0, math.Pi*0.44, 0, 1.0)

	// 7. Two bespoke linen dressmaker mannequins: one beside the cutting table, one near the podium.
	var man1 talrBuilderSet
	talrBuildDressMannequin(&man1, 0.54, 0.48, 1.68, rng)
	talrAppendSet(bs, &man1, [3]float64{0.92, floorH, 0.20}, 0, -0.36+rng.RangeF(-0.08, 0.08), 0, 1.0)

	var man2 talrBuilderSet
	talrBuildDressMannequin(&man2, 0.54, 0.48, 1.68, rng)
	talrAppendSet(bs, &man2, [3]float64{-1.98, floorH, 1.55}, 0, 0.42+rng.RangeF(-0.08, 0.08), 0, 1.0)

	// Twin overhead suspended brass atelier pendant chandeliers with warm tungsten globes.
	for _, px := range []float64{-1.25, 1.45} {
		py := h - 0.56
		bs.brass.AddCylinder(px, py+0.12, 0.35, 0.010, 0.010, 0.44, 10, true, true)
		bs.brass.AddCylinder(px, h-0.04, 0.35, 0.075, 0.060, 0.04, 14, true, true)
		bs.brass.AddCylinder(px, py, 0.35, 0.24, 0.06, 0.14, 18, false, true)
		bs.lampGlow.AddSphere([3]float64{px, py - 0.01, 0.35}, 0.072, 0.072, 0.072, 10, 14)
	}

	// Gilded brass "BESPOKE ATELIER" plaque mounted on the rear wall above the garment rack.
	bs.walnut.AddBox(-0.88, h-0.66, wallZ, 0.88, h-0.30, wallZ+0.04)
	bs.brass.AddBox(-0.82, h-0.61, wallZ+0.038, 0.82, h-0.35, wallZ+0.052)
	bs.goldTrim.AddBox(-0.62, h-0.50, wallZ+0.052, 0.62, h-0.46, wallZ+0.060)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with warm atelier lighting
// -----------------------------------------------------------------------------

// BuildTailorSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// tailor prop GLB asset under style-matched warm bespoke atelier lighting.
func BuildTailorSceneDoc(glbRelPath string, report TailorReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.45)

	az := 0.46
	el := 0.22
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.85, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := talrLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := talrResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = talrResolveStyle(DefaultTailorStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.04)
	fogMaxOp := float32(0.28)

	modelID := "tailor_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    talrRoundF32(camX),
			Y:    talrRoundF32(camY),
			PosZ: talrRoundF32(camZ),
			RotX: talrRoundF32(camPitch),
			RotY: talrRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "tailor_atelier_key",
			Name: "Atelier Overhead Key Light",
			X:    talrRoundF32(cx - dist*0.50),
			Y:    talrRoundF32(cy + dist*1.12),
			PosZ: talrRoundF32(cz + dist*0.64),
			RotX: -0.66,
			RotY: -0.54,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "tailor_lamp_fill",
			Name: "Warm Task Lamp Fill",
			X:    talrRoundF32(cx + spanX*0.65),
			Y:    talrRoundF32(max(1.4, spanY*0.82)),
			PosZ: talrRoundF32(cz + spanZ*0.56),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     talrRoundF32(max(12.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Tailor " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Tailor - " + report.Type,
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

// BuildTailorSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated tailor asset.
func BuildTailorSceneYAML(glbRelPath string, report TailorReport) ([]byte, error) {
	doc := BuildTailorSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate tailor scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode tailor scene: %w", err)
	}
	return raw, nil
}

func talrLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(talrClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func talrRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
