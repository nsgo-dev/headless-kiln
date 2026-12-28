package sceneboathousegen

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

// Supported procedural lakeside rowing boathouse prop presets for BuildBoathouse.
const (
	BoathouseTypeScullRack     = "scull-rack"
	BoathouseTypeOarWall       = "oar-wall"
	BoathouseTypeTimberPier    = "timber-pier"
	BoathouseTypeBoatHoist     = "boat-hoist"
	BoathouseTypeRowboatCradle = "rowboat-cradle"
	BoathouseTypeLifeRingPost  = "life-ring-post"
	BoathouseTypeRegattaBench  = "regatta-bench"
	BoathouseTypeLakeBoathouse = "lake-boathouse"
)

// Supported material and lighting styles for BuildBoathouse.
const (
	BoathouseStyleOxfordCedar     = "oxford-cedar"
	BoathouseStyleNewEnglandWhite = "new-england-white"
	BoathouseStyleNordicPine      = "nordic-pine"
	BoathouseStyleRegattaNavy     = "regatta-navy"
)

// Defaults for procedural lakeside rowing boathouse asset generation.
const (
	DefaultBoathouseType  = BoathouseTypeScullRack
	DefaultBoathouseStyle = BoathouseStyleOxfordCedar
	DefaultBoathouseSeed  = int64(1)
)

// BoathouseTypes returns all 8 supported boathouse prop presets in canonical order.
func BoathouseTypes() []string {
	return []string{
		BoathouseTypeScullRack,
		BoathouseTypeOarWall,
		BoathouseTypeTimberPier,
		BoathouseTypeBoatHoist,
		BoathouseTypeRowboatCradle,
		BoathouseTypeLifeRingPost,
		BoathouseTypeRegattaBench,
		BoathouseTypeLakeBoathouse,
	}
}

// BoathouseStyles returns all 4 supported boathouse styles in canonical order.
func BoathouseStyles() []string {
	return []string{
		BoathouseStyleOxfordCedar,
		BoathouseStyleNewEnglandWhite,
		BoathouseStyleNordicPine,
		BoathouseStyleRegattaNavy,
	}
}

// BoathouseOptions configures procedural lakeside rowing boathouse prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, clean UVs,
// outward unit normals, tangents, and multi-material PBR slots.
type BoathouseOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// BoathouseReport summarizes a generated procedural boathouse prop asset.
type BoathouseReport struct {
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

type bthsBoatDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func bthsBoatDefaultDims(preset string) (bthsBoatDefaults, bool) {
	switch preset {
	case BoathouseTypeScullRack:
		return bthsBoatDefaults{Width: 4.80, Depth: 1.36, Height: 2.28}, true
	case BoathouseTypeOarWall:
		return bthsBoatDefaults{Width: 2.60, Depth: 0.42, Height: 2.40}, true
	case BoathouseTypeTimberPier:
		return bthsBoatDefaults{Width: 4.60, Depth: 3.00, Height: 2.15}, true
	case BoathouseTypeBoatHoist:
		return bthsBoatDefaults{Width: 3.10, Depth: 2.50, Height: 3.20}, true
	case BoathouseTypeRowboatCradle:
		return bthsBoatDefaults{Width: 3.40, Depth: 1.46, Height: 1.38}, true
	case BoathouseTypeLifeRingPost:
		return bthsBoatDefaults{Width: 0.86, Depth: 0.86, Height: 2.12}, true
	case BoathouseTypeRegattaBench:
		return bthsBoatDefaults{Width: 1.96, Depth: 0.72, Height: 1.54}, true
	case BoathouseTypeLakeBoathouse:
		return bthsBoatDefaults{Width: 9.20, Depth: 6.80, Height: 4.40}, true
	default:
		return bthsBoatDefaults{}, false
	}
}

type bthsBoatStyleSpec struct {
	cedarRGB      [3]float32
	cedarRough    float32
	pierRGB       [3]float32
	pierRough     float32
	trimRGB       [3]float32
	trimRough     float32
	steelRGB      [3]float32
	brassRGB      [3]float32
	crimsonRGB    [3]float32
	navyRGB       [3]float32
	ropeRGB       [3]float32
	orangeRGB     [3]float32
	whiteRGB      [3]float32
	ironRGB       [3]float32
	lanternRGB    [3]float32
	lanternGain   float32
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

func bthsBoatResolveStyle(name string) (string, bthsBoatStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultBoathouseStyle
	}
	switch s {
	case BoathouseStyleOxfordCedar:
		return s, bthsBoatStyleSpec{
			cedarRGB:      [3]float32{0.46, 0.21, 0.10},
			cedarRough:    0.22,
			pierRGB:       [3]float32{0.38, 0.36, 0.33},
			pierRough:     0.84,
			trimRGB:       [3]float32{0.26, 0.18, 0.12},
			trimRough:     0.58,
			steelRGB:      [3]float32{0.66, 0.69, 0.72},
			brassRGB:      [3]float32{0.85, 0.68, 0.32},
			crimsonRGB:    [3]float32{0.62, 0.11, 0.13},
			navyRGB:       [3]float32{0.09, 0.16, 0.34},
			ropeRGB:       [3]float32{0.69, 0.59, 0.42},
			orangeRGB:     [3]float32{0.92, 0.34, 0.08},
			whiteRGB:      [3]float32{0.92, 0.90, 0.86},
			ironRGB:       [3]float32{0.14, 0.15, 0.16},
			lanternRGB:    [3]float32{1.00, 0.80, 0.44},
			lanternGain:   4.4,
			skyZenith:     "#23374f",
			skyHorizon:    "#9ab0bf",
			skyGround:     "#222c33",
			fogColor:      "#7f96a6",
			keyHex:        "#fff0d4",
			fillHex:       "#ffba6b",
			ambientHex:    "#607385",
			keyIntensity:  2.40,
			fillIntensity: 1.10,
			ambientInt:    0.50,
			iblInt:        0.65,
			fogDensity:    0.0022,
		}, nil
	case BoathouseStyleNewEnglandWhite:
		return s, bthsBoatStyleSpec{
			cedarRGB:      [3]float32{0.56, 0.27, 0.13},
			cedarRough:    0.24,
			pierRGB:       [3]float32{0.50, 0.48, 0.45},
			pierRough:     0.82,
			trimRGB:       [3]float32{0.88, 0.87, 0.83},
			trimRough:     0.52,
			steelRGB:      [3]float32{0.72, 0.75, 0.77},
			brassRGB:      [3]float32{0.88, 0.73, 0.36},
			crimsonRGB:    [3]float32{0.70, 0.14, 0.16},
			navyRGB:       [3]float32{0.12, 0.22, 0.42},
			ropeRGB:       [3]float32{0.75, 0.67, 0.52},
			orangeRGB:     [3]float32{0.95, 0.38, 0.10},
			whiteRGB:      [3]float32{0.96, 0.95, 0.92},
			ironRGB:       [3]float32{0.18, 0.19, 0.21},
			lanternRGB:    [3]float32{1.00, 0.87, 0.58},
			lanternGain:   4.0,
			skyZenith:     "#35618c",
			skyHorizon:    "#c7dae8",
			skyGround:     "#344452",
			fogColor:      "#a8c0d1",
			keyHex:        "#fff7e6",
			fillHex:       "#ffd08f",
			ambientHex:    "#7a90a3",
			keyIntensity:  2.55,
			fillIntensity: 1.00,
			ambientInt:    0.56,
			iblInt:        0.72,
			fogDensity:    0.0018,
		}, nil
	case BoathouseStyleNordicPine:
		return s, bthsBoatStyleSpec{
			cedarRGB:      [3]float32{0.64, 0.42, 0.20},
			cedarRough:    0.28,
			pierRGB:       [3]float32{0.34, 0.36, 0.38},
			pierRough:     0.86,
			trimRGB:       [3]float32{0.20, 0.22, 0.24},
			trimRough:     0.64,
			steelRGB:      [3]float32{0.62, 0.66, 0.70},
			brassRGB:      [3]float32{0.78, 0.62, 0.30},
			crimsonRGB:    [3]float32{0.58, 0.20, 0.13},
			navyRGB:       [3]float32{0.14, 0.29, 0.40},
			ropeRGB:       [3]float32{0.64, 0.56, 0.44},
			orangeRGB:     [3]float32{0.88, 0.36, 0.11},
			whiteRGB:      [3]float32{0.89, 0.90, 0.88},
			ironRGB:       [3]float32{0.11, 0.12, 0.13},
			lanternRGB:    [3]float32{1.00, 0.78, 0.42},
			lanternGain:   4.6,
			skyZenith:     "#1c2f40",
			skyHorizon:    "#7e96a8",
			skyGround:     "#1d252b",
			fogColor:      "#688091",
			keyHex:        "#ffe8c6",
			fillHex:       "#f5b362",
			ambientHex:    "#556a7a",
			keyIntensity:  2.25,
			fillIntensity: 1.15,
			ambientInt:    0.46,
			iblInt:        0.60,
			fogDensity:    0.0026,
		}, nil
	case BoathouseStyleRegattaNavy:
		return s, bthsBoatStyleSpec{
			cedarRGB:      [3]float32{0.40, 0.16, 0.08},
			cedarRough:    0.20,
			pierRGB:       [3]float32{0.32, 0.30, 0.28},
			pierRough:     0.85,
			trimRGB:       [3]float32{0.10, 0.17, 0.30},
			trimRough:     0.46,
			steelRGB:      [3]float32{0.68, 0.71, 0.75},
			brassRGB:      [3]float32{0.90, 0.74, 0.34},
			crimsonRGB:    [3]float32{0.68, 0.10, 0.15},
			navyRGB:       [3]float32{0.07, 0.13, 0.28},
			ropeRGB:       [3]float32{0.72, 0.63, 0.45},
			orangeRGB:     [3]float32{0.94, 0.35, 0.07},
			whiteRGB:      [3]float32{0.94, 0.92, 0.87},
			ironRGB:       [3]float32{0.12, 0.13, 0.15},
			lanternRGB:    [3]float32{1.00, 0.83, 0.48},
			lanternGain:   4.5,
			skyZenith:     "#17263d",
			skyHorizon:    "#6e87a6",
			skyGround:     "#18202c",
			fogColor:      "#5a7391",
			keyHex:        "#ffebd0",
			fillHex:       "#ffb866",
			ambientHex:    "#4f637d",
			keyIntensity:  2.35,
			fillIntensity: 1.18,
			ambientInt:    0.44,
			iblInt:        0.62,
			fogDensity:    0.0024,
		}, nil
	default:
		return "", bthsBoatStyleSpec{}, fmt.Errorf("scene: unsupported boathouse style %q (want one of: %s)", name, strings.Join(BoathouseStyles(), ", "))
	}
}

type bthsBoatResolvedOpts struct {
	preset  string
	style   string
	palette bthsBoatStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims bthsBoatDefaults
	seed    int64
}

func bthsBoatIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func bthsBoatResolveOptions(opts BoathouseOptions) (bthsBoatResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultBoathouseType
	}
	defs, ok := bthsBoatDefaultDims(preset)
	if !ok {
		return bthsBoatResolvedOpts{}, fmt.Errorf("scene: unsupported boathouse type %q (want one of: %s)", opts.Type, strings.Join(BoathouseTypes(), ", "))
	}

	styleName, pal, err := bthsBoatResolveStyle(opts.Style)
	if err != nil {
		return bthsBoatResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !bthsBoatIsPosFinite(w) {
		return bthsBoatResolvedOpts{}, fmt.Errorf("scene: boathouse width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !bthsBoatIsPosFinite(d) {
		return bthsBoatResolvedOpts{}, fmt.Errorf("scene: boathouse depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !bthsBoatIsPosFinite(h) {
		return bthsBoatResolvedOpts{}, fmt.Errorf("scene: boathouse height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultBoathouseSeed
	}

	return bthsBoatResolvedOpts{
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

// bthsBoatRNG is a deterministic xorshift64* PRNG for boathouse prop generation.
type bthsBoatRNG struct {
	state uint64
}

func bthsBoatNewRNG(seed int64) *bthsBoatRNG {
	s := uint64(seed) ^ 0x42544853524f5753
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &bthsBoatRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *bthsBoatRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *bthsBoatRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *bthsBoatRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

func (r *bthsBoatRNG) IntN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// bthsBoatMeshBuilder accumulates geometry for one PBR material slot.
type bthsBoatMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type bthsBoatBuilderSet struct {
	cedar       bthsBoatMeshBuilder
	pier        bthsBoatMeshBuilder
	trim        bthsBoatMeshBuilder
	steel       bthsBoatMeshBuilder
	brass       bthsBoatMeshBuilder
	crimson     bthsBoatMeshBuilder
	navy        bthsBoatMeshBuilder
	rope        bthsBoatMeshBuilder
	orange      bthsBoatMeshBuilder
	white       bthsBoatMeshBuilder
	iron        bthsBoatMeshBuilder
	lanternGlow bthsBoatMeshBuilder
}

func (bs *bthsBoatBuilderSet) AllBuilders() []*bthsBoatMeshBuilder {
	return []*bthsBoatMeshBuilder{
		&bs.cedar,
		&bs.pier,
		&bs.trim,
		&bs.steel,
		&bs.brass,
		&bs.crimson,
		&bs.navy,
		&bs.rope,
		&bs.orange,
		&bs.white,
		&bs.iron,
		&bs.lanternGlow,
	}
}

func (bs *bthsBoatBuilderSet) bladeSlot(kind int) *bthsBoatMeshBuilder {
	switch kind % 3 {
	case 0:
		return &bs.crimson
	case 1:
		return &bs.navy
	default:
		return &bs.white
	}
}

func bthsBoatClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func bthsBoatVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func bthsBoatVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func bthsBoatVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func bthsBoatVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func bthsBoatVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func bthsBoatVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func bthsBoatVecNorm(a [3]float64) [3]float64 {
	l := bthsBoatVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func bthsBoatToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func bthsBoatRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func bthsBoatPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *bthsBoatMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := bthsBoatVecSub(c, a)
	ac := bthsBoatVecSub(d, a)
	cr := bthsBoatVecCross(ab, ac)
	if bthsBoatVecLen(cr) < 1e-12 {
		return
	}
	n := bthsBoatVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := bthsBoatToVec3(n)
	b.Pos = append(b.Pos, bthsBoatToVec3(a), bthsBoatToVec3(c), bthsBoatToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		bthsBoatPlanarUV(a, n, uvScale),
		bthsBoatPlanarUV(c, n, uvScale),
		bthsBoatPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *bthsBoatMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := bthsBoatVecSub(c, a)
	ad := bthsBoatVecSub(e, a)
	cr := bthsBoatVecCross(ab, ad)
	if bthsBoatVecLen(cr) < 1e-12 {
		cr = bthsBoatVecCross(bthsBoatVecSub(d, c), bthsBoatVecSub(e, c))
		if bthsBoatVecLen(cr) < 1e-12 {
			return
		}
	}
	n := bthsBoatVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := bthsBoatToVec3(n)
	b.Pos = append(b.Pos, bthsBoatToVec3(a), bthsBoatToVec3(c), bthsBoatToVec3(d), bthsBoatToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		bthsBoatPlanarUV(a, n, uvScale),
		bthsBoatPlanarUV(c, n, uvScale),
		bthsBoatPlanarUV(d, n, uvScale),
		bthsBoatPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *bthsBoatMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *bthsBoatMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return bthsBoatVecAdd(center, bthsBoatRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *bthsBoatMeshBuilder) AddBeamBetween(a, c [3]float64, width, thickness float64) {
	dir := bthsBoatVecSub(c, a)
	length := bthsBoatVecLen(dir)
	if length < 1e-6 || width < 1e-6 || thickness < 1e-6 {
		return
	}
	axis := bthsBoatVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(bthsBoatVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := bthsBoatVecNorm(bthsBoatVecCross(ref, axis))
	vAxis := bthsBoatVecNorm(bthsBoatVecCross(axis, uAxis))

	hu, hv := width*0.5, thickness*0.5
	pt := func(base [3]float64, su, sv float64) [3]float64 {
		return bthsBoatVecAdd(base, bthsBoatVecAdd(bthsBoatVecScale(uAxis, su*hu), bthsBoatVecScale(vAxis, sv*hv)))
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

func (b *bthsBoatMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

		n0 := bthsBoatVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := bthsBoatVecNorm([3]float64{c1 * nr, ny, s1 * nr})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		v0 := float32(0)
		v1 := float32(height)

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, bthsBoatToVec3(p00), bthsBoatToVec3(p01), bthsBoatToVec3(p11), bthsBoatToVec3(p10))
			b.Nrm = append(b.Nrm, bthsBoatToVec3(n0), bthsBoatToVec3(n0), bthsBoatToVec3(n1), bthsBoatToVec3(n1))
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

func (b *bthsBoatMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	dir := bthsBoatVecSub(c, a)
	length := bthsBoatVecLen(dir)
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := bthsBoatVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(bthsBoatVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := bthsBoatVecNorm(bthsBoatVecCross(ref, axis))
	vAxis := bthsBoatVecNorm(bthsBoatVecCross(axis, uAxis))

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
		return bthsBoatVecAdd(base, bthsBoatVecAdd(bthsBoatVecScale(uAxis, r*ca), bthsBoatVecScale(vAxis, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := bthsBoatVecAdd(bthsBoatVecScale(uAxis, ca*nr), bthsBoatVecScale(vAxis, sa*nr))
		return bthsBoatVecNorm(bthsBoatVecAdd(radial, bthsBoatVecScale(axis, na)))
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
			b.Pos = append(b.Pos, bthsBoatToVec3(p00), bthsBoatToVec3(p10), bthsBoatToVec3(p11), bthsBoatToVec3(p01))
			b.Nrm = append(b.Nrm, bthsBoatToVec3(n0), bthsBoatToVec3(n1), bthsBoatToVec3(n1), bthsBoatToVec3(n0))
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

func (b *bthsBoatMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return bthsBoatVecNorm([3]float64{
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
				b.Pos = append(b.Pos, bthsBoatToVec3(p00), bthsBoatToVec3(p01), bthsBoatToVec3(p11), bthsBoatToVec3(p10))
				b.Nrm = append(b.Nrm,
					bthsBoatToVec3(nrm(phi0, th0)),
					bthsBoatToVec3(nrm(phi0, th1)),
					bthsBoatToVec3(nrm(phi1, th1)),
					bthsBoatToVec3(nrm(phi1, th0)),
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

func (b *bthsBoatMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := bthsBoatVecAdd(center, bthsBoatRotEuler(lp, rx, ry, rz))
		n := bthsBoatVecNorm(bthsBoatRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, bthsBoatToVec3(p00), bthsBoatToVec3(p01), bthsBoatToVec3(p11), bthsBoatToVec3(p10))
			b.Nrm = append(b.Nrm, bthsBoatToVec3(n00), bthsBoatToVec3(n01), bthsBoatToVec3(n11), bthsBoatToVec3(n10))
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

func (b *bthsBoatMeshBuilder) AddLathe(cx, y0, cz float64, profile [][2]float64, segs int, capBot, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for k := 0; k < len(profile)-1; k++ {
		r0, h0 := profile[k][0], profile[k][1]
		r1, h1 := profile[k+1][0], profile[k+1][1]
		dh := h1 - h0
		if dh <= 1e-6 {
			continue
		}
		b.AddCylinder(cx, y0+h0, cz, r0, r1, dh, segs, capBot && k == 0, capTop && k == len(profile)-2)
	}
}

func (b *bthsBoatMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invSX := 1.0 / max(1e-6, sx)
	invSY := 1.0 / max(1e-6, sy)
	invSZ := 1.0 / max(1e-6, sz)
	for i := range b.Pos {
		p := b.Pos[i]
		b.Pos[i] = math3d.Vec3{
			X: float32(float64(p.X) * sx),
			Y: float32(float64(p.Y)*sy + dy),
			Z: float32(float64(p.Z) * sz),
		}
		n := b.Nrm[i]
		nn := bthsBoatVecNorm([3]float64{
			float64(n.X) * invSX,
			float64(n.Y) * invSY,
			float64(n.Z) * invSZ,
		})
		b.Nrm[i] = bthsBoatToVec3(nn)
	}
}

func bthsBoatSetBoundsY(bs *bthsBoatBuilderSet) (float64, float64) {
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

func bthsBoatAppendBuilder(dst, src *bthsBoatMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	base := uint32(len(dst.Pos))
	for i := range src.Pos {
		p := [3]float64{float64(src.Pos[i].X) * scale, float64(src.Pos[i].Y) * scale, float64(src.Pos[i].Z) * scale}
		rp := bthsBoatVecAdd(offset, bthsBoatRotEuler(p, rx, ry, rz))
		n := [3]float64{float64(src.Nrm[i].X), float64(src.Nrm[i].Y), float64(src.Nrm[i].Z)}
		rn := bthsBoatVecNorm(bthsBoatRotEuler(n, rx, ry, rz))
		dst.Pos = append(dst.Pos, bthsBoatToVec3(rp))
		dst.Nrm = append(dst.Nrm, bthsBoatToVec3(rn))
		dst.Uv = append(dst.Uv, src.Uv[i])
	}
	for _, ix := range src.Idx {
		dst.Idx = append(dst.Idx, base+ix)
	}
}

func bthsBoatAppendSet(dst, src *bthsBoatBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dAll := dst.AllBuilders()
	sAll := src.AllBuilders()
	for i := range dAll {
		bthsBoatAppendBuilder(dAll[i], sAll[i], offset, rx, ry, rz, scale)
	}
}

// -----------------------------------------------------------------------------
// Reusable lakeside boathouse sub-props (dock lantern, brass cleat, coiled
// hemp rope, ship bell, life preserver ring, racing scull hull, rowing oar)
// -----------------------------------------------------------------------------

// bthsBoatAddDockLantern builds a nautical caged brass dock lantern with a glowing
// warm amber glass core, top ventilator cap, and suspension bail.
func bthsBoatAddDockLantern(bs *bthsBoatBuilderSet, cx, y0, cz, scale float64) {
	s := scale
	// Stepped brass base plinth.
	bs.brass.AddCylinder(cx, y0, cz, 0.072*s, 0.062*s, 0.026*s, 14, true, true)
	bs.brass.AddCylinder(cx, y0+0.026*s, cz, 0.056*s, 0.058*s, 0.024*s, 14, true, true)
	// Warm glowing amber lantern globe.
	bs.lanternGlow.AddCylinder(cx, y0+0.050*s, cz, 0.044*s, 0.048*s, 0.135*s, 14, true, true)
	// Four protective brass cage bars around the glass.
	for i := range 4 {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		gx := cx + math.Cos(ang)*0.056*s
		gz := cz + math.Sin(ang)*0.056*s
		bs.brass.AddCylinder(gx, y0+0.046*s, gz, 0.0045*s, 0.0045*s, 0.145*s, 8, true, true)
	}
	// Mid guard ring around glass.
	bs.brass.AddTorus([3]float64{cx, y0 + 0.118*s, cz}, 0.056*s, 0.0045*s, 16, 6, 0, 0, 0)
	// Flared ventilator hood & chimney finial.
	bs.brass.AddCylinder(cx, y0+0.185*s, cz, 0.080*s, 0.042*s, 0.048*s, 14, true, true)
	bs.brass.AddCylinder(cx, y0+0.233*s, cz, 0.032*s, 0.026*s, 0.032*s, 12, true, true)
	bs.brass.AddTorus([3]float64{cx, y0 + 0.278*s, cz}, 0.022*s, 0.0045*s, 12, 6, math.Pi*0.5, 0, 0)
}

// bthsBoatAddBrassCleat builds a polished brass nautical horn cleat bolted to y0.
func bthsBoatAddBrassCleat(bs *bthsBoatBuilderSet, cx, y0, cz, yaw, scale float64) {
	s := scale
	rot := func(lx, ly, lz float64) [3]float64 {
		return bthsBoatVecAdd([3]float64{cx, y0, cz}, bthsBoatRotEuler([3]float64{lx * s, ly * s, lz * s}, 0, yaw, 0))
	}
	// Base mounting plate with bolt heads.
	bs.brass.AddOrientedBox(rot(0, 0.009, 0), [3]float64{0.15 * s, 0.018 * s, 0.052 * s}, 0, yaw, 0)
	for _, sx := range []float64{-0.048, 0.048} {
		for _, sz := range []float64{-0.015, 0.015} {
			bp := rot(sx, 0.020, sz)
			bs.iron.AddCylinder(bp[0], bp[1], bp[2], 0.005*s, 0.005*s, 0.006*s, 6, true, true)
		}
	}
	// Twin splayed neck posts.
	bs.brass.AddCylinderBetween(rot(-0.028, 0.016, 0), rot(-0.036, 0.054, 0), 0.012*s, 0.010*s, 10, true, true)
	bs.brass.AddCylinderBetween(rot(0.028, 0.016, 0), rot(0.036, 0.054, 0), 0.012*s, 0.010*s, 10, true, true)
	// Swept double-ended horn bar.
	bs.brass.AddCylinderBetween(rot(-0.125, 0.062, 0), rot(0, 0.056, 0), 0.009*s, 0.015*s, 10, true, true)
	bs.brass.AddCylinderBetween(rot(0, 0.056, 0), rot(0.125, 0.062, 0), 0.015*s, 0.009*s, 10, true, true)
}

// bthsBoatAddCoiledRope builds a layered coiled hemp mooring rope resting on y0.
func bthsBoatAddCoiledRope(bs *bthsBoatBuilderSet, cx, y0, cz, outerR, tubeR float64, turns int) {
	if turns < 2 {
		turns = 2
	}
	for layer := range 2 {
		ly := y0 + tubeR + float64(layer)*(tubeR*1.68)
		count := turns - layer
		for i := range count {
			r := outerR - float64(i)*tubeR*1.82 - float64(layer)*tubeR*0.65
			if r <= tubeR*1.2 {
				continue
			}
			bs.rope.AddTorus([3]float64{cx, ly, cz}, r, tubeR, 20, 8, 0, 0, 0)
		}
	}
	// Trailing tail of rope draped off the coil edge.
	p0 := [3]float64{cx + outerR*0.92, y0 + tubeR, cz + outerR*0.18}
	p1 := [3]float64{cx + outerR*1.28, y0 + tubeR, cz + outerR*0.42}
	bs.rope.AddCylinderBetween(p0, p1, tubeR*0.95, tubeR*0.92, 8, true, true)
}

// bthsBoatAddShipBell builds a turned brass regatta ship bell on a wall bracket
// extending along (dirX, 0, dirZ).
func bthsBoatAddShipBell(bs *bthsBoatBuilderSet, bx, by, bz, dirX, dirZ float64) {
	// Wall mount escutcheon & scrolled arm.
	bs.brass.AddBox(bx-0.030, by-0.055, bz-0.030, bx+0.030, by+0.055, bz+0.030)
	armEnd := [3]float64{bx + dirX*0.16, by + 0.025, bz + dirZ*0.16}
	bs.brass.AddBeamBetween([3]float64{bx, by + 0.025, bz}, armEnd, 0.020, 0.024)
	bs.brass.AddBeamBetween([3]float64{bx, by - 0.040, bz}, [3]float64{bx + dirX*0.11, by + 0.020, bz + dirZ*0.11}, 0.016, 0.016)
	// Turned bell body hanging down from armEnd.
	bellTopY := armEnd[1] - 0.015
	bs.brass.AddLathe(armEnd[0], bellTopY-0.14, armEnd[2], [][2]float64{
		{0.088, 0.00},
		{0.070, 0.028},
		{0.056, 0.068},
		{0.048, 0.108},
		{0.026, 0.132},
		{0.018, 0.145},
	}, 18, false, true)
	// Clapper sphere & braided hemp pull lanyard.
	bs.brass.AddSphere([3]float64{armEnd[0], bellTopY - 0.145, armEnd[2]}, 0.018, 0.018, 0.018, 8, 10)
	bs.rope.AddCylinder(armEnd[0], bellTopY-0.31, armEnd[2], 0.008, 0.008, 0.155, 8, true, true)
	bs.rope.AddSphere([3]float64{armEnd[0], bellTopY - 0.315, armEnd[2]}, 0.016, 0.018, 0.016, 8, 10)
}

// bthsBoatAddLifeRing builds a safety orange/white striped life preserver ring with
// four reflective white bands and perimeter hemp grab-line loops.
func bthsBoatAddLifeRing(bs *bthsBoatBuilderSet, center [3]float64, majorR, minorR, rx, ry, rz float64) {
	// Main safety orange torus body.
	bs.orange.AddTorus(center, majorR, minorR, 24, 10, rx, ry, rz)
	// Four crisp white striped bands at 90-degree intervals.
	for i := range 4 {
		ang := float64(i) * math.Pi * 0.5
		lp := [3]float64{math.Cos(ang) * majorR, 0, math.Sin(ang) * majorR}
		p := bthsBoatVecAdd(center, bthsBoatRotEuler(lp, rx, ry, rz))
		bs.white.AddOrientedBox(p, [3]float64{minorR * 2.15, minorR * 2.15, minorR * 1.45}, rx, ry-ang, rz)
	}
	// Outer perimeter hemp grab-line ring secured at the four band loops.
	bs.rope.AddTorus(center, majorR+minorR+0.014, 0.008, 24, 6, rx, ry, rz)
}

// bthsBoatAddRowingOar builds a detailed sweep/scull rowing oar along the local +Y
// axis (from handle at y=0 to blade tip at y=length), then transforms it to
// origin with Euler rotation (rx, ry, rz).
func bthsBoatAddRowingOar(bs *bthsBoatBuilderSet, origin [3]float64, length, rx, ry, rz float64, bladeKind int) {
	var tmp bthsBoatBuilderSet
	// Grip handle (hemp/leather wrapped).
	tmp.rope.AddCylinder(0, 0, 0, 0.017, 0.018, 0.24, 10, true, true)
	// Varnished cedar shaft.
	shaftEnd := length * 0.72
	tmp.cedar.AddCylinder(0, 0.24, 0, 0.022, 0.019, shaftEnd-0.24, 12, true, true)
	// Leather sleeve & brass button collar (roughly 30% up the shaft).
	collarY := length * 0.30
	tmp.iron.AddCylinder(0, collarY-0.06, 0, 0.025, 0.025, 0.14, 12, true, true)
	tmp.brass.AddCylinder(0, collarY+0.01, 0, 0.036, 0.034, 0.024, 12, true, true)
	// Painted spoon blade with club stripe & white tip trim.
	bladeLen := length - shaftEnd
	bladeMat := bs.bladeSlot(bladeKind)
	// Note: since we build in tmp, pick the corresponding slot in tmp.
	var tmpBlade *bthsBoatMeshBuilder
	switch bladeKind % 3 {
	case 0:
		tmpBlade = &tmp.crimson
	case 1:
		tmpBlade = &tmp.navy
	default:
		tmpBlade = &tmp.white
	}
	_ = bladeMat
	// Loom-to-blade shoulder taper.
	tmpBlade.AddBox(-0.024, shaftEnd-0.02, -0.014, 0.024, shaftEnd+bladeLen*0.24, 0.014)
	// Wide spoon blade body.
	tmpBlade.AddBox(-0.078, shaftEnd+bladeLen*0.20, -0.009, 0.078, length-0.06, 0.009)
	// Contrasting regatta chevron/band across the blade.
	if bladeKind%3 == 2 {
		tmp.navy.AddBox(-0.080, shaftEnd+bladeLen*0.52, -0.0105, 0.080, shaftEnd+bladeLen*0.68, 0.0105)
	} else {
		tmp.white.AddBox(-0.080, shaftEnd+bladeLen*0.52, -0.0105, 0.080, shaftEnd+bladeLen*0.68, 0.0105)
	}
	// Brass protective tip cap.
	tmp.brass.AddBox(-0.074, length-0.06, -0.010, 0.074, length, 0.010)
	// Center spine rib along the blade.
	tmp.cedar.AddCylinder(0, shaftEnd-0.01, 0, 0.015, 0.006, bladeLen*0.78, 8, false, true)

	bthsBoatAppendSet(bs, &tmp, origin, rx, ry, rz, 1.0)
}

// bthsBoatAddRacingScull builds a sleek varnished mahogany/cedar racing scull
// shell oriented along the X axis (center at origin, keel bottom at y0),
// complete with bow/stern canvas decks, cockpit coaming, sliding seat tracks,
// and galvanized aluminum/steel wing riggers with brass oarlocks.
func bthsBoatAddRacingScull(bs *bthsBoatBuilderSet, cx, y0, cz, length, beam, hullH float64, accentKind int) {
	halfL := length * 0.5
	segsX := 16
	profPts := 7 // half-section from keel to gunwale

	// Loft smooth double-ended racing shell hull along X.
	type ringPt struct {
		p [3]float64
		n [3]float64
	}
	rings := make([][]ringPt, segsX+1)
	for ix := 0; ix <= segsX; ix++ {
		t := float64(ix) / float64(segsX) // 0..1 from stern to bow
		x := cx - halfL + t*length
		// Sleek needle taper at bow and stern.
		s := math.Sin(math.Pi * t)
		wScale := math.Pow(s, 0.72)
		hScale := 0.36 + 0.64*math.Pow(s, 0.55)
		halfW := max(0.006, beam*0.5*wScale)
		localH := max(0.032, hullH*hScale)
		keelDrop := hullH * 0.14 * (1.0 - s) // slight sheer rise at ends

		ring := make([]ringPt, profPts*2-1)
		// Build cross-section from port gunwale -> keel -> starboard gunwale.
		for k := 0; k < profPts*2-1; k++ {
			u := float64(k)/float64(profPts-1) - 1.0 // -1..1
			au := math.Abs(u)
			z := cz + u*halfW
			y := y0 + keelDrop + localH*math.Pow(au, 1.55)
			// Outward normal approximation.
			nz := u
			ny := -(1.0 - au*0.78)
			if au > 0.92 {
				ny = -0.15
			}
			n := bthsBoatVecNorm([3]float64{0, ny, nz})
			ring[k] = ringPt{p: [3]float64{x, y, z}, n: n}
		}
		rings[ix] = ring
	}

	// Emit outer hull quads with outward normals.
	for ix := 0; ix < segsX; ix++ {
		r0 := rings[ix]
		r1 := rings[ix+1]
		for k := 0; k < len(r0)-1; k++ {
			a := r0[k].p
			c := r1[k].p
			d := r1[k+1].p
			e := r0[k+1].p
			bs.cedar.AddQuad(a, c, d, e, 1.0)
		}
	}

	// Fore & aft varnished decks with white/crimson regatta stripe.
	cockpitHalfL := length * 0.17
	for _, side := range []float64{-1, 1} {
		xInner := cx + side*cockpitHalfL
		xOuter := cx + side*(halfL-0.08)
		xMin, xMax := min(xInner, xOuter), max(xInner, xOuter)
		deckW := beam * 0.34
		bs.cedar.AddBox(xMin, y0+hullH*0.86, cz-deckW, xMax, y0+hullH*0.95, cz+deckW)
		stripe := bs.bladeSlot(accentKind)
		stripe.AddBox(xMin+0.06, y0+hullH*0.95, cz-0.022, xMax-0.06, y0+hullH*0.966, cz+0.022)
	}

	// Cockpit gunwale coaming rim & sliding seat tracks.
	coamY := y0 + hullH*0.94
	bs.cedar.AddBox(cx-cockpitHalfL, coamY, cz-beam*0.44, cx+cockpitHalfL, coamY+0.045, cz-beam*0.38)
	bs.cedar.AddBox(cx-cockpitHalfL, coamY, cz+beam*0.38, cx+cockpitHalfL, coamY+0.045, cz+beam*0.44)
	// Twin steel slide rails & contoured wooden rowing seat.
	bs.steel.AddBox(cx-cockpitHalfL*0.75, y0+hullH*0.38, cz-0.09, cx+cockpitHalfL*0.75, y0+hullH*0.41, cz-0.07)
	bs.steel.AddBox(cx-cockpitHalfL*0.75, y0+hullH*0.38, cz+0.07, cx+cockpitHalfL*0.75, y0+hullH*0.41, cz+0.09)
	bs.trim.AddBox(cx-0.11, y0+hullH*0.42, cz-0.13, cx+0.11, y0+hullH*0.47, cz+0.13)

	// Port & starboard galvanized steel tubular outrigger stays + brass oarlocks.
	for _, sz := range []float64{-1, 1} {
		lockPt := [3]float64{cx + 0.04, y0 + hullH*1.12, cz + sz*(beam*0.5+0.26)}
		bs.steel.AddCylinderBetween([3]float64{cx - 0.24, coamY, cz + sz*beam*0.42}, lockPt, 0.008, 0.007, 8, true, true)
		bs.steel.AddCylinderBetween([3]float64{cx + 0.24, coamY, cz + sz*beam*0.42}, lockPt, 0.008, 0.007, 8, true, true)
		// Brass oarlock pin & gate.
		bs.brass.AddCylinder(lockPt[0], lockPt[1]-0.015, lockPt[2], 0.007, 0.007, 0.065, 8, true, true)
		bs.brass.AddTorus([3]float64{lockPt[0], lockPt[1] + 0.045, lockPt[2]}, 0.022, 0.005, 10, 6, 0, 0, math.Pi*0.5)
	}

	// Protective white rubber bow ball.
	bs.white.AddSphere([3]float64{cx + halfL, y0 + hullH*0.62, cz}, 0.024, 0.024, 0.024, 8, 10)
}

// -----------------------------------------------------------------------------
// BuildBoathouse main entry point
// -----------------------------------------------------------------------------

// BuildBoathouse generates a deterministic procedural lakeside rowing boathouse
// prop asset aligned flush to y = 0 with clean UVs, outward unit normals,
// tangents, and multi-material PBR slots.
func BuildBoathouse(opts BoathouseOptions) (*scenemodel.Built, BoathouseReport, error) {
	norm, err := bthsBoatResolveOptions(opts)
	if err != nil {
		return nil, BoathouseReport{}, err
	}

	rng := bthsBoatNewRNG(norm.seed)
	var bs bthsBoatBuilderSet

	switch norm.preset {
	case BoathouseTypeScullRack:
		bthsBoatBuildScullRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BoathouseTypeOarWall:
		bthsBoatBuildOarWall(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BoathouseTypeTimberPier:
		bthsBoatBuildTimberPier(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BoathouseTypeBoatHoist:
		bthsBoatBuildBoatHoist(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BoathouseTypeRowboatCradle:
		bthsBoatBuildRowboatCradle(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BoathouseTypeLifeRingPost:
		bthsBoatBuildLifeRingPost(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BoathouseTypeRegattaBench:
		bthsBoatBuildRegattaBench(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BoathouseTypeLakeBoathouse:
		bthsBoatBuildLakeBoathouse(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := bthsBoatSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type bthsBoatSlot struct {
		name        string
		builder     *bthsBoatMeshBuilder
		color       math3d.Vec4
		roughness   float32
		metallic    float32
		emissive    math3d.Vec3
		doubleSided bool
	}

	slots := []bthsBoatSlot{
		{
			name:        "varnished_cedar",
			builder:     &bs.cedar,
			color:       math3d.Vec4{X: pal.cedarRGB[0], Y: pal.cedarRGB[1], Z: pal.cedarRGB[2], W: 1.0},
			roughness:   pal.cedarRough,
			metallic:    0.04,
			doubleSided: true,
		},
		{
			name:      "weathered_pier",
			builder:   &bs.pier,
			color:     math3d.Vec4{X: pal.pierRGB[0], Y: pal.pierRGB[1], Z: pal.pierRGB[2], W: 1.0},
			roughness: pal.pierRough,
			metallic:  0.00,
		},
		{
			name:      "boathouse_trim",
			builder:   &bs.trim,
			color:     math3d.Vec4{X: pal.trimRGB[0], Y: pal.trimRGB[1], Z: pal.trimRGB[2], W: 1.0},
			roughness: pal.trimRough,
			metallic:  0.02,
		},
		{
			name:      "galvanized_steel",
			builder:   &bs.steel,
			color:     math3d.Vec4{X: pal.steelRGB[0], Y: pal.steelRGB[1], Z: pal.steelRGB[2], W: 1.0},
			roughness: 0.34,
			metallic:  0.86,
		},
		{
			name:      "polished_brass",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: 0.22,
			metallic:  0.94,
		},
		{
			name:      "crimson_blade",
			builder:   &bs.crimson,
			color:     math3d.Vec4{X: pal.crimsonRGB[0], Y: pal.crimsonRGB[1], Z: pal.crimsonRGB[2], W: 1.0},
			roughness: 0.34,
			metallic:  0.02,
		},
		{
			name:      "navy_blade",
			builder:   &bs.navy,
			color:     math3d.Vec4{X: pal.navyRGB[0], Y: pal.navyRGB[1], Z: pal.navyRGB[2], W: 1.0},
			roughness: 0.34,
			metallic:  0.02,
		},
		{
			name:      "hemp_rope",
			builder:   &bs.rope,
			color:     math3d.Vec4{X: pal.ropeRGB[0], Y: pal.ropeRGB[1], Z: pal.ropeRGB[2], W: 1.0},
			roughness: 0.90,
			metallic:  0.00,
		},
		{
			name:      "safety_orange",
			builder:   &bs.orange,
			color:     math3d.Vec4{X: pal.orangeRGB[0], Y: pal.orangeRGB[1], Z: pal.orangeRGB[2], W: 1.0},
			roughness: 0.46,
			metallic:  0.00,
		},
		{
			name:      "safety_white",
			builder:   &bs.white,
			color:     math3d.Vec4{X: pal.whiteRGB[0], Y: pal.whiteRGB[1], Z: pal.whiteRGB[2], W: 1.0},
			roughness: 0.44,
			metallic:  0.00,
		},
		{
			name:      "dark_iron",
			builder:   &bs.iron,
			color:     math3d.Vec4{X: pal.ironRGB[0], Y: pal.ironRGB[1], Z: pal.ironRGB[2], W: 1.0},
			roughness: 0.42,
			metallic:  0.84,
		},
		{
			name:      "dock_lantern_glow",
			builder:   &bs.lanternGlow,
			color:     math3d.Vec4{X: pal.lanternRGB[0], Y: pal.lanternRGB[1], Z: pal.lanternRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.lanternRGB[0] * pal.lanternGain,
				Y: pal.lanternRGB[1] * pal.lanternGain,
				Z: pal.lanternRGB[2] * pal.lanternGain,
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
			return nil, BoathouseReport{}, fmt.Errorf("scene: boathouse %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, BoathouseReport{}, fmt.Errorf("scene: boathouse %q produced no geometry", norm.preset)
	}

	nodeName := "boathouse_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, BoathouseReport{}, err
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

	report := BoathouseReport{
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
// 1. Racing Scull Rack (scull-rack)
// -----------------------------------------------------------------------------

func bthsBoatBuildScullRack(bs *bthsBoatBuilderSet, w, d, h float64, rng *bthsBoatRNG) {
	hd := d * 0.5
	postSpan := w * 0.56
	postH := h - 0.16

	// Two heavy timber A-frame cantilever rack towers bolted to steel base shoes.
	for _, side := range []float64{-1, 1} {
		px := side * postSpan * 0.5
		// Horizontal sleeper foot beam resting flush on y = 0.
		bs.pier.AddBox(px-0.08, 0, -hd+0.08, px+0.08, 0.10, hd-0.08)
		// Galvanized steel anchor shoes.
		bs.steel.AddBox(px-0.095, 0.005, -0.14, px+0.095, 0.13, 0.14)
		// Main vertical timber column.
		bs.trim.AddBox(px-0.065, 0.10, -0.065, px+0.065, postH, 0.065)
		// Diagonal stability knees to front & rear of sleeper.
		bs.trim.AddBeamBetween([3]float64{px, 0.10, -hd + 0.18}, [3]float64{px, 0.62, -0.04}, 0.06, 0.06)
		bs.trim.AddBeamBetween([3]float64{px, 0.10, hd - 0.18}, [3]float64{px, 0.62, 0.04}, 0.06, 0.06)
		// Cap molding on top of column.
		bs.trim.AddBox(px-0.09, postH, -0.09, px+0.09, postH+0.045, 0.09)

		// 3 tiers of cantilevered galvanized steel cradle arms wrapped with hemp padding.
		for tier := range 3 {
			ty := 0.56 + float64(tier)*0.56
			// Double-sided arms extending forward (+Z) and slightly backward (-Z) for balance.
			bs.steel.AddBox(px-0.032, ty-0.025, -0.34, px+0.032, ty+0.025, 0.46)
			// Under-arm diagonal steel brace.
			bs.steel.AddBeamBetween([3]float64{px, ty - 0.22, 0.05}, [3]float64{px, ty - 0.01, 0.34}, 0.028, 0.028)
			// Soft hemp/canvas hull protection pads & brass end stops.
			bs.rope.AddBox(px-0.042, ty+0.022, 0.08, px+0.042, ty+0.048, 0.42)
			bs.brass.AddCylinder(px, ty+0.025, 0.44, 0.014, 0.014, 0.075, 10, true, true)
		}
	}

	// Longitudinal tie-beams connecting the two rack towers.
	bs.trim.AddBox(-postSpan*0.5, 0.16, -0.045, postSpan*0.5, 0.25, 0.045)
	bs.trim.AddBox(-postSpan*0.5, postH-0.16, -0.045, postSpan*0.5, postH-0.06, 0.045)
	// Cross X-bracing steel tension rods.
	bs.steel.AddCylinderBetween([3]float64{-postSpan * 0.5, 0.24, -0.05}, [3]float64{postSpan * 0.5, postH - 0.14, -0.05}, 0.011, 0.011, 8, true, true)
	bs.steel.AddCylinderBetween([3]float64{postSpan * 0.5, 0.24, -0.05}, [3]float64{-postSpan * 0.5, postH - 0.14, -0.05}, 0.011, 0.011, 8, true, true)

	// 3 sleek varnished cedar racing sculls resting horizontally on the 3 padded tiers.
	for tier := range 3 {
		ty := 0.56 + float64(tier)*0.56 + 0.048
		scullLen := w * (0.94 - float64(tier)*0.03 + rng.RangeF(-0.02, 0.02))
		beam := 0.34 - float64(tier)*0.015
		hullH := 0.20
		bthsBoatAddRacingScull(bs, rng.RangeF(-0.08, 0.08), ty, 0.25, scullLen, beam, hullH, tier)
	}

	// Pair of stored sculling oars resting along the rear rack arms.
	bthsBoatAddRowingOar(bs, [3]float64{-w * 0.32, 0.62, -0.22}, 2.45, 0, 0, -math.Pi*0.5, 0)
	bthsBoatAddRowingOar(bs, [3]float64{-w * 0.30, 1.18, -0.22}, 2.45, 0, 0, -math.Pi*0.5, 1)

	// Coiled mooring rope & brass cleat at the right foot beam, plus glowing brass dock lantern atop right post.
	bthsBoatAddCoiledRope(bs, postSpan*0.5+0.28, 0, 0.24, 0.18, 0.022, 3)
	bthsBoatAddBrassCleat(bs, postSpan*0.5, 0.10, hd-0.16, math.Pi*0.5, 0.90)
	bthsBoatAddDockLantern(bs, postSpan*0.5, postH+0.045, 0, 0.85)
}

// -----------------------------------------------------------------------------
// 2. Oar Wall Rack (oar-wall)
// -----------------------------------------------------------------------------

func bthsBoatBuildOarWall(bs *bthsBoatBuilderSet, w, d, h float64, rng *bthsBoatRNG) {
	hw := w * 0.5
	wallZ := -d*0.5 + 0.04

	// Weathered timber wainscoted backing panel with horizontal tongue-and-groove planks.
	plankCount := 10
	plankH := (h - 0.16) / float64(plankCount)
	for i := range plankCount {
		y0 := 0.08 + float64(i)*plankH
		bs.pier.AddBox(-hw, y0+0.004, wallZ-0.04, hw, y0+plankH-0.004, wallZ)
	}
	// Heavy base plinth resting flush on y = 0 & top cornice trim.
	bs.trim.AddBox(-hw-0.03, 0, wallZ-0.05, hw+0.03, 0.10, wallZ+0.12)
	bs.trim.AddBox(-hw-0.04, h-0.10, wallZ-0.05, hw+0.04, h, wallZ+0.10)
	// Side stiles.
	bs.trim.AddBox(-hw-0.02, 0.10, wallZ-0.02, -hw+0.07, h-0.10, wallZ+0.05)
	bs.trim.AddBox(hw-0.07, 0.10, wallZ-0.02, hw+0.02, h-0.10, wallZ+0.05)

	// Upper & lower horizontal oak/trim peg rails with turned brass rack pins.
	railY1, railY2 := 0.52, 1.54
	for _, ry := range []float64{railY1, railY2} {
		bs.trim.AddBox(-hw+0.07, ry-0.045, wallZ, hw-0.07, ry+0.045, wallZ+0.055)
	}

	// 6 vertical rowing oars racked side-by-side with alternating crimson, navy & white painted blades.
	oarCount := 6
	span := w - 0.44
	for i := range oarCount {
		ox := -span*0.5 + float64(i)*span/float64(oarCount-1)
		// Twin brass cradle pegs on both rails flanking the shaft.
		for _, ry := range []float64{railY1, railY2} {
			for _, dx := range []float64{-0.034, 0.034} {
				bs.brass.AddCylinderBetween([3]float64{ox + dx, ry, wallZ + 0.045}, [3]float64{ox + dx, ry + 0.014, wallZ + 0.17}, 0.009, 0.011, 8, true, true)
			}
		}
		oarLen := h - 0.34 + rng.RangeF(-0.04, 0.04)
		bthsBoatAddRowingOar(bs, [3]float64{ox, 0.12, wallZ + 0.11}, oarLen, 0, rng.RangeF(-0.08, 0.08), 0, i)
	}

	// Regatta club trophy shield plaque mounted near top center.
	bs.trim.AddBox(-0.34, h-0.46, wallZ, 0.34, h-0.14, wallZ+0.04)
	bs.navy.AddBox(-0.29, h-0.42, wallZ+0.038, 0.29, h-0.18, wallZ+0.050)
	bs.crimson.AddBox(-0.26, h-0.32, wallZ+0.050, 0.26, h-0.28, wallZ+0.056)
	bs.brass.AddBox(-0.18, h-0.40, wallZ+0.050, 0.18, h-0.35, wallZ+0.058)

	// Mounted brass ship bell on left stile & glowing brass wall sconce lantern on right stile.
	bthsBoatAddShipBell(bs, -hw+0.12, 1.88, wallZ+0.05, 0, 1.0)
	// Sconce bracket & glowing brass lantern.
	bs.brass.AddBeamBetween([3]float64{hw - 0.12, 1.92, wallZ + 0.04}, [3]float64{hw - 0.12, 1.92, wallZ + 0.22}, 0.020, 0.020)
	bthsBoatAddDockLantern(bs, hw-0.12, 1.93, wallZ+0.20, 0.78)
}

// -----------------------------------------------------------------------------
// 3. Timber Pier (timber-pier)
// -----------------------------------------------------------------------------

func bthsBoatBuildTimberPier(bs *bthsBoatBuilderSet, w, d, h float64, rng *bthsBoatRNG) {
	hw, hd := w*0.5, d*0.5
	deckY := 0.96
	plankT := 0.055

	// 6 heavy round driven timber pilings extending from y = 0 up through deckY (mooring bollards on front edge).
	pilingXs := []float64{-hw + 0.24, 0, hw - 0.24}
	pilingZs := []float64{-hd + 0.24, hd - 0.24}
	for iz, pz := range pilingZs {
		for ix, px := range pilingXs {
			pTop := deckY - 0.08
			if iz == 1 && (ix == 0 || ix == 2) {
				// Front corner mooring bollards rise above the deck.
				pTop = deckY + 0.78
			} else if iz == 0 && ix == 0 {
				// Rear-left lantern piling rises high for the dock lantern.
				pTop = h - 0.28
			}
			bs.pier.AddCylinder(px, 0, pz, 0.13, 0.115, pTop, 14, true, true)
			// Forged iron piling bands near waterline & cap.
			bs.iron.AddCylinder(px, 0.26, pz, 0.132, 0.132, 0.045, 14, false, false)
			if pTop > deckY {
				bs.iron.AddCylinder(px, pTop-0.12, pz, 0.120, 0.120, 0.040, 14, false, false)
				bs.brass.AddCylinder(px, pTop, pz, 0.122, 0.095, 0.025, 14, true, true)
			}
		}
	}

	// Longitudinal heavy deck stringers & diagonal underwater cross-bracing.
	for _, pz := range pilingZs {
		bs.pier.AddBox(-hw+0.10, deckY-0.24, pz-0.08, hw-0.10, deckY-0.06, pz+0.08)
	}
	for _, px := range pilingXs {
		bs.pier.AddBox(px-0.08, deckY-0.24, -hd+0.10, px+0.08, deckY-0.06, hd-0.10)
		bs.pier.AddBeamBetween([3]float64{px, 0.18, -hd + 0.24}, [3]float64{px, deckY - 0.16, hd - 0.24}, 0.075, 0.075)
		bs.pier.AddBeamBetween([3]float64{px, 0.18, hd - 0.24}, [3]float64{px, deckY - 0.16, -hd + 0.24}, 0.075, 0.075)
	}

	// Weathered gray timber decking planks with authentic spacing gaps & slight height variation.
	plankCount := 18
	plankW := (w - 0.08) / float64(plankCount)
	for i := range plankCount {
		x0 := -hw + 0.04 + float64(i)*plankW
		jitterY := rng.RangeF(-0.004, 0.004)
		bs.pier.AddBox(x0+0.008, deckY-plankT+jitterY, -hd, x0+plankW-0.008, deckY+jitterY, hd)
	}

	// Perimeter bull-rail curb beams along front & back edges.
	bs.trim.AddBox(-hw+0.42, deckY, hd-0.14, hw-0.42, deckY+0.09, hd-0.02)
	bs.trim.AddBox(-hw+0.42, deckY, -hd+0.02, hw-0.42, deckY+0.09, -hd+0.14)

	// Wooden boarding ladder descending from the front-center pier edge to y = 0.
	ladX := 0.36
	for _, sx := range []float64{-0.22, 0.22} {
		bs.trim.AddBox(ladX+sx-0.028, 0, hd, ladX+sx+0.028, deckY+0.18, hd+0.075)
	}
	for r := range 4 {
		ry := 0.18 + float64(r)*0.24
		bs.trim.AddBox(ladX-0.22, ry-0.018, hd+0.01, ladX+0.22, ry+0.018, hd+0.068)
	}

	// Twin polished brass mooring cleats along the front bull rail.
	bthsBoatAddBrassCleat(bs, -hw*0.42, deckY+0.09, hd-0.08, 0, 1.0)
	bthsBoatAddBrassCleat(bs, hw*0.46, deckY+0.09, hd-0.08, 0, 1.0)

	// Coiled hemp mooring rope wrapped around the right front bollard & stacked beside it.
	bthsBoatAddCoiledRope(bs, hw-0.66, deckY, hd-0.52, 0.24, 0.026, 3)
	for k := range 4 {
		bs.rope.AddTorus([3]float64{hw - 0.24, deckY + 0.14 + float64(k)*0.044, hd - 0.24}, 0.142, 0.022, 18, 8, 0, 0, 0)
	}

	// Glowing warm brass dock lantern mounted atop the rear-left tall piling.
	bthsBoatAddDockLantern(bs, -hw+0.24, h-0.255, -hd+0.24, 1.0)
}

// -----------------------------------------------------------------------------
// 4. Boat Hoist (boat-hoist)
// -----------------------------------------------------------------------------

func bthsBoatBuildBoatHoist(bs *bthsBoatBuilderSet, w, d, h float64, rng *bthsBoatRNG) {
	hw, hd := w*0.5, d*0.5
	beamY := h - 0.24

	// Twin galvanized steel A-frame portal legs resting on timber pier footings.
	for _, side := range []float64{-1, 1} {
		lx := side * (hw - 0.20)
		// Timber base sill flush with y = 0.
		bs.pier.AddBox(lx-0.14, 0, -hd+0.06, lx+0.14, 0.11, hd-0.06)
		// Bolted dark iron base plates.
		for _, sz := range []float64{-1, 1} {
			pz := sz * (hd - 0.26)
			bs.iron.AddBox(lx-0.10, 0.11, pz-0.10, lx+0.10, 0.14, pz+0.10)
			// Sloped galvanized steel A-frame legs converging at beamY.
			bs.steel.AddBeamBetween([3]float64{lx, 0.14, pz}, [3]float64{lx, beamY, sz * 0.14}, 0.09, 0.09)
		}
		// Horizontal mid tie bar & top gusset plate.
		bs.steel.AddBox(lx-0.04, 1.12, -hd*0.64, lx+0.04, 1.20, hd*0.64)
		bs.steel.AddBox(lx-0.07, beamY-0.14, -0.24, lx+0.07, beamY+0.10, 0.24)
	}

	// Heavy overhead galvanized steel I-beam spanning across the gantry.
	bs.steel.AddBox(-hw+0.04, beamY-0.12, -0.025, hw-0.04, beamY+0.12, 0.025) // web
	bs.steel.AddBox(-hw+0.02, beamY+0.10, -0.11, hw-0.02, beamY+0.145, 0.11)  // top flange
	bs.steel.AddBox(-hw+0.02, beamY-0.145, -0.11, hw-0.02, beamY-0.10, 0.11)  // bottom flange
	// Corner knee braces under I-beam.
	for _, side := range []float64{-1, 1} {
		bs.steel.AddBeamBetween([3]float64{side * (hw - 0.20), beamY - 0.62, 0}, [3]float64{side * (hw - 0.78), beamY - 0.12, 0}, 0.065, 0.065)
	}

	// Twin overhead trolley carriages, pulley sheaves, and hemp lifting cables.
	slingY := 1.05 + rng.RangeF(-0.08, 0.08)
	sheaveXs := []float64{-hw * 0.44, hw * 0.44}
	for _, sx := range sheaveXs {
		// Trolley block gripping bottom flange.
		bs.iron.AddBox(sx-0.11, beamY-0.24, -0.13, sx+0.11, beamY-0.12, 0.13)
		// Brass pulley wheel.
		bs.brass.AddCylinderBetween([3]float64{sx, beamY - 0.26, -0.032}, [3]float64{sx, beamY - 0.26, 0.032}, 0.085, 0.085, 16, true, true)
		// Vertical steel/hemp drop cable to spreader bar.
		bs.rope.AddCylinder(sx, slingY+0.42, 0, 0.012, 0.012, (beamY-0.26)-(slingY+0.42), 10, true, true)
		// Lower pulley block & iron hoist hook.
		bs.iron.AddBox(sx-0.045, slingY+0.32, -0.045, sx+0.045, slingY+0.44, 0.045)
		bs.brass.AddTorus([3]float64{sx, slingY + 0.28, 0}, 0.034, 0.010, 12, 6, math.Pi*0.5, 0, 0)

		// Woven hemp hull lifting sling cradle hanging beneath the spreader bar.
		bs.rope.AddBeamBetween([3]float64{sx, slingY + 0.26, 0}, [3]float64{sx, slingY - 0.24, -0.44}, 0.065, 0.018)
		bs.rope.AddBeamBetween([3]float64{sx, slingY + 0.26, 0}, [3]float64{sx, slingY - 0.24, 0.44}, 0.065, 0.018)
		bs.rope.AddBox(sx-0.055, slingY-0.26, -0.44, sx+0.055, slingY-0.22, 0.44)
	}
	// Galvanized spreader bar connecting the two sling hooks.
	bs.steel.AddBox(sheaveXs[0]-0.10, slingY+0.26, -0.032, sheaveXs[1]+0.10, slingY+0.33, 0.032)

	// Hand-crank mooring winch drum & brass ratchet gear mounted on the right A-frame.
	wx, wy, wz := hw-0.20, 1.18, hd*0.36
	bs.iron.AddBox(wx-0.12, wy-0.12, wz-0.14, wx+0.12, wy+0.12, wz+0.14)
	bs.rope.AddCylinderBetween([3]float64{wx - 0.14, wy, wz}, [3]float64{wx + 0.14, wy, wz}, 0.088, 0.088, 16, true, true)
	bs.brass.AddCylinderBetween([3]float64{wx + 0.14, wy, wz}, [3]float64{wx + 0.18, wy, wz}, 0.115, 0.115, 16, true, true)
	// Crank handle arm & wooden grip.
	bs.iron.AddBeamBetween([3]float64{wx + 0.18, wy, wz}, [3]float64{wx + 0.18, wy + 0.24, wz + 0.10}, 0.022, 0.022)
	bs.cedar.AddCylinderBetween([3]float64{wx + 0.18, wy + 0.24, wz + 0.10}, [3]float64{wx + 0.32, wy + 0.24, wz + 0.10}, 0.016, 0.016, 10, true, true)

	// Coiled spare hoisting line on left sill & brass mooring cleat.
	bthsBoatAddCoiledRope(bs, -hw+0.20, 0.11, hd*0.36, 0.18, 0.022, 3)
	bthsBoatAddBrassCleat(bs, hw-0.20, 0.11, -hd*0.38, math.Pi*0.5, 0.95)

	// Warm brass dock work lantern suspended beneath the center of the overhead I-beam.
	bs.iron.AddCylinder(0, beamY-0.46, 0, 0.008, 0.008, 0.32, 8, true, true)
	bthsBoatAddDockLantern(bs, 0, beamY-0.72, 0, 0.92)
}

// -----------------------------------------------------------------------------
// 5. Rowboat Cradle (rowboat-cradle)
// -----------------------------------------------------------------------------

func bthsBoatBuildRowboatCradle(bs *bthsBoatBuilderSet, w, d, h float64, rng *bthsBoatRNG) {
	cradleH := 0.56

	// Twin heavy weathered timber boatwright trestle saw-horses with padded V-chocks.
	for _, side := range []float64{-1, 1} {
		tx := side * w * 0.26
		// Splayed A-frame trestle legs resting flush on y = 0.
		bs.pier.AddBeamBetween([3]float64{tx - 0.12, 0, -0.52}, [3]float64{tx - 0.04, cradleH, -0.44}, 0.075, 0.075)
		bs.pier.AddBeamBetween([3]float64{tx + 0.12, 0, -0.52}, [3]float64{tx + 0.04, cradleH, -0.44}, 0.075, 0.075)
		bs.pier.AddBeamBetween([3]float64{tx - 0.12, 0, 0.52}, [3]float64{tx - 0.04, cradleH, 0.44}, 0.075, 0.075)
		bs.pier.AddBeamBetween([3]float64{tx + 0.12, 0, 0.52}, [3]float64{tx + 0.04, cradleH, 0.44}, 0.075, 0.075)
		// Crossbar & angled padded V-cradle chocks.
		bs.pier.AddBox(tx-0.06, cradleH-0.08, -0.54, tx+0.06, cradleH+0.02, 0.54)
		bs.rope.AddOrientedBox([3]float64{tx, cradleH + 0.09, -0.28}, [3]float64{0.11, 0.05, 0.44}, 0.34, 0, 0)
		bs.rope.AddOrientedBox([3]float64{tx, cradleH + 0.09, 0.28}, [3]float64{0.11, 0.05, 0.44}, -0.34, 0, 0)
		// Steel gusset bolts.
		bs.steel.AddBox(tx-0.07, cradleH-0.06, -0.48, tx+0.07, cradleH, -0.40)
		bs.steel.AddBox(tx-0.07, cradleH-0.06, 0.40, tx+0.07, cradleH, 0.48)
	}
	// Longitudinal keel stretcher bar linking the two trestles.
	bs.pier.AddBox(-w*0.26, 0.24, -0.045, w*0.26, 0.32, 0.045)

	// Classic varnished cedar wooden skiff / rowboat resting in the cradle.
	boatLen := w * 0.94
	boatBeam := d * 0.78
	hullH := 0.52
	keelY := cradleH + 0.02
	halfL := boatLen * 0.5
	segsX := 14
	profPts := 6

	type hullPt struct {
		p [3]float64
	}
	rings := make([][]hullPt, segsX+1)
	for ix := 0; ix <= segsX; ix++ {
		t := float64(ix) / float64(segsX) // 0 = transom stern, 1 = pointed bow
		x := -halfL + t*boatLen
		// Wide transom at stern (t=0), full midship, pointed stem at bow (t=1).
		var wScale float64
		if t < 0.55 {
			wScale = 0.62 + 0.38*math.Sin(math.Pi*0.5*(t/0.55))
		} else {
			wScale = math.Pow(math.Cos(math.Pi*0.5*((t-0.55)/0.45)), 0.78)
		}
		halfW := max(0.014, boatBeam*0.5*wScale)
		sheerRise := 0.09 * math.Pow(math.Abs(t-0.46)*1.8, 1.6)
		localH := hullH + sheerRise

		ring := make([]hullPt, profPts*2-1)
		for k := 0; k < profPts*2-1; k++ {
			u := float64(k)/float64(profPts-1) - 1.0
			au := math.Abs(u)
			z := u * halfW
			y := keelY + localH*math.Pow(au, 1.35)
			ring[k] = hullPt{p: [3]float64{x, y, z}}
		}
		rings[ix] = ring
	}
	for ix := 0; ix < segsX; ix++ {
		r0, r1 := rings[ix], rings[ix+1]
		for k := 0; k < len(r0)-1; k++ {
			bs.cedar.AddQuad(r0[k].p, r1[k].p, r1[k+1].p, r0[k+1].p, 1.0)
		}
	}
	// Transom stern panel & outer keel skeg.
	bs.cedar.AddBox(-halfL-0.02, keelY+0.02, -boatBeam*0.30, -halfL+0.03, keelY+hullH+0.04, boatBeam*0.30)
	bs.trim.AddBox(-halfL+0.04, keelY-0.04, -0.024, halfL-0.28, keelY+0.02, 0.024)
	// Painted navy sheer stripe along gunwales & interior wooden thwarts (benches).
	for _, sz := range []float64{-1, 1} {
		bs.navy.AddBox(-halfL*0.86, keelY+hullH-0.05, sz*boatBeam*0.44, halfL*0.45, keelY+hullH+0.01, sz*boatBeam*0.49)
		// Brass oarlock sockets on midship gunwales.
		bs.brass.AddCylinder(0.08, keelY+hullH+0.01, sz*boatBeam*0.47, 0.016, 0.016, 0.055, 10, true, true)
		bs.brass.AddTorus([3]float64{0.08, keelY + hullH + 0.08, sz * boatBeam * 0.47}, 0.024, 0.006, 10, 6, 0, 0, math.Pi*0.5)
	}
	// Three wooden rowing thwarts & floorboards.
	for _, tx := range []float64{-halfL * 0.62, -0.06, halfL * 0.42} {
		bs.trim.AddBox(tx-0.13, keelY+hullH*0.64, -boatBeam*0.36, tx+0.13, keelY+hullH*0.69, boatBeam*0.36)
	}
	bs.pier.AddBox(-halfL*0.68, keelY+0.08, -boatBeam*0.24, halfL*0.44, keelY+0.12, boatBeam*0.24)

	// Resting wooden oar laid diagonally across the thwarts.
	bthsBoatAddRowingOar(bs, [3]float64{-halfL * 0.55, keelY + hullH*0.76, -0.14}, 2.15, 0.06, 0.14, -math.Pi*0.5+rng.RangeF(-0.04, 0.04), 0)

	// Side brass lantern post rising from the rear trestle with glowing dock lantern.
	postX, postZ := -w*0.26, -0.50
	bs.iron.AddCylinder(postX, cradleH, postZ, 0.016, 0.014, h-cradleH-0.28, 10, true, true)
	bthsBoatAddDockLantern(bs, postX, h-0.28, postZ, 0.85)
}

// -----------------------------------------------------------------------------
// 6. Life Ring Post (life-ring-post)
// -----------------------------------------------------------------------------

func bthsBoatBuildLifeRingPost(bs *bthsBoatBuilderSet, w, d, h float64, rng *bthsBoatRNG) {
	postH := h - 0.30

	// Weathered timber pier base deck plinth resting flush on y = 0.
	bs.pier.AddBox(-w*0.46, 0, -d*0.46, w*0.46, 0.12, d*0.46)
	// Galvanized steel anchor collar & bolts.
	bs.steel.AddBox(-0.14, 0.12, -0.14, 0.14, 0.22, 0.14)
	for _, sx := range []float64{-0.11, 0.11} {
		for _, sz := range []float64{-0.11, 0.11} {
			bs.iron.AddCylinder(sx, 0.22, sz, 0.012, 0.012, 0.018, 6, true, true)
		}
	}

	// Heavy chamfered boathouse timber bollard post.
	bs.trim.AddBox(-0.095, 0.12, -0.095, 0.095, postH, 0.095)
	// Painted navy & white nautical depth/station stripe bands near top of post.
	bs.navy.AddBox(-0.098, postH-0.36, -0.098, 0.098, postH-0.22, 0.098)
	bs.white.AddBox(-0.098, postH-0.22, -0.098, 0.098, postH-0.12, 0.098)
	// Flared timber post cap.
	bs.trim.AddBox(-0.125, postH, -0.125, 0.125, postH+0.045, 0.125)

	// Brass J-hook & hanging safety orange/white striped life preserver ring on front face (+Z).
	ringY := postH * 0.64
	bs.brass.AddBox(-0.025, ringY+0.26, 0.095, 0.025, ringY+0.34, 0.14)
	bs.brass.AddCylinderBetween([3]float64{0, ringY + 0.29, 0.13}, [3]float64{0, ringY + 0.31, 0.24}, 0.012, 0.012, 10, true, true)
	bthsBoatAddLifeRing(bs, [3]float64{0, ringY, 0.185}, 0.26, 0.056, math.Pi*0.5, rng.RangeF(-0.06, 0.06), 0)

	// Mounted brass ship bell on right side face (+X).
	bthsBoatAddShipBell(bs, 0.10, postH*0.76, 0, 1.0, 0)
	// Adjust bell bracket on +X side with an extra brass cleat on -X side.
	bthsBoatAddBrassCleat(bs, -0.105, postH*0.42, 0, math.Pi*0.5, 0.85)

	// Coiled hemp rescue throw line resting on the timber plinth beside the post.
	bthsBoatAddCoiledRope(bs, 0.22, 0.12, -0.16, 0.16, 0.020, 3)

	// Glowing warm brass dock lantern crowning the top of the post.
	bthsBoatAddDockLantern(bs, 0, postH+0.045, 0, 0.94)
}

// -----------------------------------------------------------------------------
// 7. Regatta Bench (regatta-bench)
// -----------------------------------------------------------------------------

func bthsBoatBuildRegattaBench(bs *bthsBoatBuilderSet, w, d, h float64, rng *bthsBoatRNG) {
	hw, hd := w*0.5, d*0.5
	seatY := 0.46
	backTopY := 0.94

	// Heavy painted boathouse timber end leg frames resting flush on y = 0.
	for _, side := range []float64{-1, 1} {
		lx := side * (hw - 0.14)
		// Front & rear vertical legs.
		bs.trim.AddBox(lx-0.042, 0, hd-0.14, lx+0.042, seatY+0.20, hd-0.06)
		bs.trim.AddBox(lx-0.042, 0, -hd+0.06, lx+0.042, backTopY, -hd+0.14)
		// Side seat stretcher & lower boot-rack rail.
		bs.trim.AddBox(lx-0.036, seatY-0.07, -hd+0.12, lx+0.036, seatY, hd-0.12)
		bs.trim.AddBox(lx-0.034, 0.14, -hd+0.14, lx+0.034, 0.20, hd-0.14)
		// Curved/sloped varnished cedar armrest.
		bs.cedar.AddBox(lx-0.050, seatY+0.20, -hd+0.10, lx+0.050, seatY+0.255, hd-0.04)
		// Brass decorative bolt caps.
		bs.brass.AddSphere([3]float64{lx + side*0.044, seatY - 0.035, hd - 0.10}, 0.011, 0.011, 0.011, 6, 8)
		bs.brass.AddSphere([3]float64{lx + side*0.044, seatY - 0.035, -hd + 0.10}, 0.011, 0.011, 0.011, 6, 8)
	}

	// Varnished cedar slatted seat (5 contoured planks).
	seatPlanks := 5
	seatSpan := d - 0.22
	for i := range seatPlanks {
		z0 := -hd + 0.14 + float64(i)*seatSpan/float64(seatPlanks)
		bs.cedar.AddBox(-hw+0.10, seatY, z0+0.008, hw-0.10, seatY+0.034, z0+seatSpan/float64(seatPlanks)-0.008)
	}

	// Slatted cedar backrest with club navy/crimson stripe crest panel in center.
	for i := range 3 {
		by := seatY + 0.14 + float64(i)*0.115
		bs.cedar.AddBox(-hw+0.14, by, -hd+0.10, hw-0.14, by+0.085, -hd+0.138)
	}
	// Polished brass commemorative regatta club nameplate on top backrest slat.
	bs.brass.AddBox(-0.22, backTopY-0.12, -hd+0.138, 0.22, backTopY-0.05, -hd+0.150)

	// Lower weathered timber slatted gear/boot shelf under seat.
	for i := range 3 {
		sz := -hd + 0.18 + float64(i)*0.15
		bs.pier.AddBox(-hw+0.16, 0.16, sz, hw-0.16, 0.195, sz+0.11)
	}

	// Coiled hemp dock line resting on the lower shelf & safety orange throw cushion on the seat.
	bthsBoatAddCoiledRope(bs, -hw*0.38, 0.195, 0.02, 0.15, 0.018, 3)
	bs.orange.AddBox(hw*0.20, seatY+0.034, -0.14, hw*0.20+0.36, seatY+0.095, 0.18)
	bs.white.AddBox(hw*0.20+0.14, seatY+0.094, -0.14, hw*0.20+0.22, seatY+0.100, 0.18)

	// Integrated right-side boathouse lantern post with glowing warm brass dock lantern.
	postX := hw - 0.14
	postZ := -hd + 0.10
	postTop := h - 0.24
	bs.trim.AddBox(postX-0.044, backTopY, postZ-0.044, postX+0.044, postTop, postZ+0.044)
	bs.brass.AddBeamBetween([3]float64{postX, postTop - 0.06, postZ}, [3]float64{postX, postTop - 0.06, postZ + 0.18 + rng.RangeF(-0.01, 0.01)}, 0.018, 0.018)
	bthsBoatAddDockLantern(bs, postX, postTop-0.04, postZ+0.16, 0.80)
}

// -----------------------------------------------------------------------------
// 8. Lake Boathouse (lake-boathouse) — full lakeside boathouse & regatta dock
// -----------------------------------------------------------------------------

func bthsBoatBuildLakeBoathouse(bs *bthsBoatBuilderSet, w, d, h float64, rng *bthsBoatRNG) {
	hw, hd := w*0.5, d*0.5
	deckY := 0.88
	eaveY := deckY + 2.48
	ridgeY := h - 0.12

	// 1. Wide weathered timber lakeside pier deck & driven pilings spanning the entire footprint.
	pilingXs := []float64{-hw + 0.35, -hw * 0.35, hw * 0.35, hw - 0.35}
	pilingZs := []float64{-hd + 0.35, 0, hd - 0.35}
	for iz, pz := range pilingZs {
		for _, px := range pilingXs {
			pTop := deckY - 0.06
			if iz == 2 {
				pTop = deckY + 0.56
			}
			bs.pier.AddCylinder(px, 0, pz, 0.135, 0.12, pTop, 12, true, true)
			bs.iron.AddCylinder(px, 0.24, pz, 0.138, 0.138, 0.045, 12, false, false)
			if iz == 2 {
				bs.brass.AddCylinder(px, pTop, pz, 0.124, 0.098, 0.024, 12, true, true)
			}
		}
	}
	// Heavy under-deck stringers & planked pier floor.
	for _, pz := range pilingZs {
		bs.pier.AddBox(-hw+0.12, deckY-0.22, pz-0.09, hw-0.12, deckY-0.05, pz+0.09)
	}
	plankCount := 30
	plankW := (w - 0.12) / float64(plankCount)
	for i := range plankCount {
		x0 := -hw + 0.06 + float64(i)*plankW
		bs.pier.AddBox(x0+0.008, deckY-0.055, -hd, x0+plankW-0.008, deckY, hd)
	}
	// Front perimeter bull-rail curb.
	bs.trim.AddBox(-hw+0.55, deckY, hd-0.16, hw-0.55, deckY+0.09, hd-0.03)

	// 2. Open-front timber-frame boathouse pavilion covering the rear 62% of the pier.
	houseBackZ := -hd + 0.18
	houseFrontZ := hd * 0.26
	houseHalfW := hw - 0.24
	// Six structural boathouse timber columns & knee braces.
	colXs := []float64{-houseHalfW, 0, houseHalfW}
	for _, cx := range colXs {
		for _, cz := range []float64{houseBackZ, houseFrontZ} {
			bs.trim.AddBox(cx-0.10, deckY, cz-0.10, cx+0.10, eaveY, cz+0.10)
			if cz == houseFrontZ && cx != 0 {
				bs.trim.AddBeamBetween([3]float64{cx, eaveY - 0.56, cz}, [3]float64{cx - math.Copysign(0.56, cx), eaveY - 0.06, cz}, 0.075, 0.075)
			}
		}
	}
	// Rear boathouse clapboard wall & left return wall.
	bs.trim.AddBox(-houseHalfW, deckY, houseBackZ-0.10, houseHalfW, eaveY, houseBackZ+0.06)
	bs.trim.AddBox(-houseHalfW-0.08, deckY, houseBackZ, -houseHalfW+0.08, eaveY, houseFrontZ*0.65)
	// Eave fascia beams.
	bs.trim.AddBox(-houseHalfW-0.28, eaveY-0.12, houseFrontZ-0.10, houseHalfW+0.28, eaveY+0.08, houseFrontZ+0.16)
	bs.trim.AddBox(-houseHalfW-0.28, eaveY-0.12, houseBackZ-0.16, houseHalfW+0.28, eaveY+0.08, houseBackZ+0.10)

	// Pitched gable boathouse roof planes with cedar/weathered decking & painted navy/white fascia.
	roofMidZ := 0.5 * (houseBackZ + houseFrontZ)
	roofHalfZ := 0.5*(houseFrontZ-houseBackZ) + 0.42
	rise := ridgeY - eaveY
	slopeLen := math.Sqrt(roofHalfZ*roofHalfZ + rise*rise)
	slopeAng := math.Atan2(rise, roofHalfZ)
	bs.pier.AddOrientedBox([3]float64{0, eaveY + rise*0.5, roofMidZ - roofHalfZ*0.5}, [3]float64{w + 0.36, 0.12, slopeLen}, -slopeAng, 0, 0)
	bs.pier.AddOrientedBox([3]float64{0, eaveY + rise*0.5, roofMidZ + roofHalfZ*0.5}, [3]float64{w + 0.36, 0.12, slopeLen}, slopeAng, 0, 0)
	// Ridge beam & white gable fascia board.
	bs.trim.AddBox(-hw-0.22, ridgeY-0.08, roofMidZ-0.09, hw+0.22, ridgeY+0.09, roofMidZ+0.09)
	// Regatta club signboard mounted on the front eave beam.
	bs.navy.AddBox(-1.35, eaveY-0.10, houseFrontZ+0.15, 1.35, eaveY+0.34, houseFrontZ+0.21)
	bs.white.AddBox(-1.26, eaveY-0.02, houseFrontZ+0.21, 1.26, eaveY+0.26, houseFrontZ+0.23)
	bs.crimson.AddBox(-0.92, eaveY+0.08, houseFrontZ+0.23, 0.92, eaveY+0.16, houseFrontZ+0.245)

	// 3. Assemble hero boathouse sub-props across the pier & sheltered bay.
	// Rear-left: Racing scull rack loaded with 3 cedar shells.
	var scullRack bthsBoatBuilderSet
	bthsBoatBuildScullRack(&scullRack, 4.10, 1.24, 2.12, rng)
	bthsBoatAppendSet(bs, &scullRack, [3]float64{-2.10, deckY, houseBackZ + 0.88}, 0, 0, 0, 1.0)

	// Rear-right: Oar wall rack with 6 painted club oars & ship bell.
	var oarWall bthsBoatBuilderSet
	bthsBoatBuildOarWall(&oarWall, 2.50, 0.40, 2.25, rng)
	bthsBoatAppendSet(bs, &oarWall, [3]float64{2.45, deckY, houseBackZ + 0.28}, 0, 0, 0, 1.0)

	// Front-right sheltered slip: Galvanized steel boat hoist gantry.
	var hoist bthsBoatBuilderSet
	bthsBoatBuildBoatHoist(&hoist, 2.65, 2.15, 2.38, rng)
	bthsBoatAppendSet(bs, &hoist, [3]float64{2.35, deckY, 0.65}, 0, 0, 0, 1.0)

	// Front-left pier apron: Wooden rowboat resting on boatwright trestle cradle.
	var cradle bthsBoatBuilderSet
	bthsBoatBuildRowboatCradle(&cradle, 3.10, 1.36, 1.30, rng)
	bthsBoatAppendSet(bs, &cradle, [3]float64{-2.15, deckY, 1.65}, 0, 0.08, 0, 1.0)

	// Front-right pier corner: Safety life-ring station post with glowing brass lantern.
	var lifePost bthsBoatBuilderSet
	bthsBoatBuildLifeRingPost(&lifePost, 0.80, 0.80, 2.02, rng)
	bthsBoatAppendSet(bs, &lifePost, [3]float64{hw - 0.85, deckY, hd - 0.85}, 0, -0.35, 0, 1.0)

	// Center-front pier apron: Regatta spectator bench facing the water.
	var bench bthsBoatBuilderSet
	bthsBoatBuildRegattaBench(&bench, 1.88, 0.68, 1.48, rng)
	bthsBoatAppendSet(bs, &bench, [3]float64{0.35, deckY, hd - 0.92}, 0, 0, 0, 1.0)

	// Additional brass mooring cleats & coiled hemp lines along the dock edge.
	bthsBoatAddBrassCleat(bs, -hw*0.58, deckY+0.09, hd-0.10, 0, 1.0)
	bthsBoatAddBrassCleat(bs, hw*0.18, deckY+0.09, hd-0.10, 0, 1.0)
	bthsBoatAddCoiledRope(bs, -hw+0.88, deckY, hd-0.70, 0.22, 0.024, 3)

	// Hanging glowing brass dock lanterns under the front boathouse eave.
	for _, lx := range []float64{-houseHalfW + 0.45, houseHalfW - 0.45} {
		bs.iron.AddCylinder(lx, eaveY-0.36, houseFrontZ+0.02, 0.008, 0.008, 0.26, 8, true, true)
		bthsBoatAddDockLantern(bs, lx, eaveY-0.60, houseFrontZ+0.02, 0.88)
	}
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with lakeside regatta lighting
// -----------------------------------------------------------------------------

// BuildBoathouseSceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated boathouse prop GLB asset under style-matched lakeside lighting.
func BuildBoathouseSceneDoc(glbRelPath string, report BoathouseReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.4, radius*2.45)

	az := 0.50
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.90, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := bthsBoatLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := bthsBoatResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = bthsBoatResolveStyle(DefaultBoathouseStyle)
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

	modelID := "boathouse_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    bthsBoatRoundF32(camX),
			Y:    bthsBoatRoundF32(camY),
			PosZ: bthsBoatRoundF32(camZ),
			RotX: bthsBoatRoundF32(camPitch),
			RotY: bthsBoatRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "boathouse_sun_key",
			Name: "Lakeside Morning Sun Key",
			X:    bthsBoatRoundF32(cx - dist*0.55),
			Y:    bthsBoatRoundF32(cy + dist*1.10),
			PosZ: bthsBoatRoundF32(cz + dist*0.62),
			RotX: -0.62,
			RotY: -0.56,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "boathouse_lantern_fill",
			Name: "Warm Dock Lantern Fill",
			X:    bthsBoatRoundF32(cx + spanX*0.55),
			Y:    bthsBoatRoundF32(max(1.5, spanY*0.78)),
			PosZ: bthsBoatRoundF32(cz + spanZ*0.52),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     bthsBoatRoundF32(max(14.0, radius*5.2)),
			},
		},
		{
			ID:    modelID,
			Name:  "Boathouse " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Boathouse - " + report.Type,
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

// BuildBoathouseSceneYAML builds, validates, and encodes the companion NSGo
// Game v4 `.scene.yaml` for a generated boathouse asset.
func BuildBoathouseSceneYAML(glbRelPath string, report BoathouseReport) ([]byte, error) {
	doc := BuildBoathouseSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate boathouse scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode boathouse scene: %w", err)
	}
	return raw, nil
}

func bthsBoatLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(bthsBoatClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func bthsBoatRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
