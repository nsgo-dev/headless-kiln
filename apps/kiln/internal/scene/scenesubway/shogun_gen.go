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

// Supported procedural feudal Japanese castle keep, tenshu, and samurai armory prop presets for BuildShogun.
const (
	ShogunTypeArmorDisplay = "armor-display"
	ShogunTypeKatanaRack   = "katana-rack"
	ShogunTypeShojiScreen  = "shoji-screen"
	ShogunTypeWarDrum      = "war-drum"
	ShogunTypeBannerStand  = "banner-stand"
	ShogunTypeCastleGate   = "castle-gate"
	ShogunTypeTatamiDais   = "tatami-dais"
	ShogunTypeShogunHall   = "shogun-hall"
)

// Supported material and lighting styles for BuildShogun.
const (
	ShogunStyleEdoLacquer      = "edo-lacquer"
	ShogunStyleKyotoGold       = "kyoto-gold"
	ShogunStyleObsidianClan    = "obsidian-clan"
	ShogunStyleCrimsonAshigaru = "crimson-ashigaru"
)

// Defaults for procedural shogun castle keep and samurai armory asset generation.
const (
	DefaultShogunType  = ShogunTypeArmorDisplay
	DefaultShogunStyle = ShogunStyleEdoLacquer
	DefaultShogunSeed  = int64(1)
)

// ShogunTypes returns all 8 supported shogun castle keep and armory presets in canonical order.
func ShogunTypes() []string {
	return []string{
		ShogunTypeArmorDisplay,
		ShogunTypeKatanaRack,
		ShogunTypeShojiScreen,
		ShogunTypeWarDrum,
		ShogunTypeBannerStand,
		ShogunTypeCastleGate,
		ShogunTypeTatamiDais,
		ShogunTypeShogunHall,
	}
}

// ShogunStyles returns all 4 supported shogun styles in canonical order.
func ShogunStyles() []string {
	return []string{
		ShogunStyleEdoLacquer,
		ShogunStyleKyotoGold,
		ShogunStyleObsidianClan,
		ShogunStyleCrimsonAshigaru,
	}
}

// ShogunOptions configures procedural feudal Japanese castle keep, tenshu, and
// samurai armory prop generation. Generated assets rest flush on y = 0 with
// deterministic geometry, clean UVs, outward unit normals, tangents, and
// multi-material PBR slots.
type ShogunOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// ShogunReport summarizes a generated procedural shogun castle keep or samurai armory asset.
type ShogunReport struct {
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

type shgnDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func shgnDefaultDims(preset string) (shgnDefaults, bool) {
	switch preset {
	case ShogunTypeArmorDisplay:
		return shgnDefaults{Width: 1.15, Depth: 0.90, Height: 1.95}, true
	case ShogunTypeKatanaRack:
		return shgnDefaults{Width: 1.25, Depth: 0.45, Height: 1.10}, true
	case ShogunTypeShojiScreen:
		return shgnDefaults{Width: 2.80, Depth: 0.65, Height: 2.15}, true
	case ShogunTypeWarDrum:
		return shgnDefaults{Width: 1.60, Depth: 1.25, Height: 1.85}, true
	case ShogunTypeBannerStand:
		return shgnDefaults{Width: 0.95, Depth: 0.70, Height: 3.10}, true
	case ShogunTypeCastleGate:
		return shgnDefaults{Width: 5.40, Depth: 2.80, Height: 4.60}, true
	case ShogunTypeTatamiDais:
		return shgnDefaults{Width: 3.80, Depth: 2.60, Height: 1.35}, true
	case ShogunTypeShogunHall:
		return shgnDefaults{Width: 11.50, Depth: 9.60, Height: 4.80}, true
	default:
		return shgnDefaults{}, false
	}
}

type shgnStyleSpec struct {
	lacquerRGB    [3]float32
	lacquerRough  float32
	goldRGB       [3]float32
	timberRGB     [3]float32
	tatamiRGB     [3]float32
	paperRGB      [3]float32
	paperEmissive [3]float32
	steelRGB      [3]float32
	hideRGB       [3]float32
	stoneRGB      [3]float32
	silkRGB       [3]float32
	ironRGB       [3]float32
	tileRGB       [3]float32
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
	fillInt       float32
	ambientInt    float32
	iblInt        float32
	fogDensity    float32
}

func shgnResolveStyle(name string) (string, shgnStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultShogunStyle
	}
	switch s {
	case ShogunStyleEdoLacquer:
		return s, shgnStyleSpec{
			lacquerRGB:    [3]float32{0.07, 0.06, 0.06},
			lacquerRough:  0.14,
			goldRGB:       [3]float32{0.92, 0.74, 0.26},
			timberRGB:     [3]float32{0.26, 0.16, 0.10},
			tatamiRGB:     [3]float32{0.66, 0.62, 0.42},
			paperRGB:      [3]float32{0.95, 0.91, 0.82},
			paperEmissive: [3]float32{0.24, 0.19, 0.12},
			steelRGB:      [3]float32{0.78, 0.81, 0.85},
			hideRGB:       [3]float32{0.84, 0.76, 0.62},
			stoneRGB:      [3]float32{0.42, 0.41, 0.39},
			silkRGB:       [3]float32{0.62, 0.11, 0.12},
			ironRGB:       [3]float32{0.18, 0.18, 0.20},
			tileRGB:       [3]float32{0.22, 0.24, 0.27},
			lanternRGB:    [3]float32{1.00, 0.72, 0.32},
			lanternGain:   3.8,
			skyZenith:     "#14101c",
			skyHorizon:    "#3d2a26",
			skyGround:     "#16110e",
			fogColor:      "#291d1a",
			keyHex:        "#ffe2bc",
			fillHex:       "#ff9a4c",
			ambientHex:    "#4a382c",
			keyIntensity:  2.05,
			fillInt:       0.95,
			ambientInt:    0.34,
			iblInt:        0.44,
			fogDensity:    0.0032,
		}, nil
	case ShogunStyleKyotoGold:
		return s, shgnStyleSpec{
			lacquerRGB:    [3]float32{0.24, 0.09, 0.06},
			lacquerRough:  0.16,
			goldRGB:       [3]float32{0.98, 0.82, 0.32},
			timberRGB:     [3]float32{0.38, 0.24, 0.14},
			tatamiRGB:     [3]float32{0.74, 0.70, 0.48},
			paperRGB:      [3]float32{0.98, 0.94, 0.84},
			paperEmissive: [3]float32{0.32, 0.26, 0.15},
			steelRGB:      [3]float32{0.84, 0.86, 0.89},
			hideRGB:       [3]float32{0.88, 0.80, 0.66},
			stoneRGB:      [3]float32{0.52, 0.50, 0.46},
			silkRGB:       [3]float32{0.22, 0.16, 0.44},
			ironRGB:       [3]float32{0.24, 0.21, 0.19},
			tileRGB:       [3]float32{0.28, 0.29, 0.31},
			lanternRGB:    [3]float32{1.00, 0.84, 0.44},
			lanternGain:   3.4,
			skyZenith:     "#384d6c",
			skyHorizon:    "#d8a468",
			skyGround:     "#4c3a28",
			fogColor:      "#a8845c",
			keyHex:        "#fff0cc",
			fillHex:       "#f0b868",
			ambientHex:    "#6e5a44",
			keyIntensity:  2.35,
			fillInt:       0.90,
			ambientInt:    0.44,
			iblInt:        0.56,
			fogDensity:    0.0020,
		}, nil
	case ShogunStyleObsidianClan:
		return s, shgnStyleSpec{
			lacquerRGB:    [3]float32{0.05, 0.06, 0.09},
			lacquerRough:  0.18,
			goldRGB:       [3]float32{0.76, 0.62, 0.32},
			timberRGB:     [3]float32{0.14, 0.13, 0.14},
			tatamiRGB:     [3]float32{0.46, 0.47, 0.38},
			paperRGB:      [3]float32{0.82, 0.86, 0.90},
			paperEmissive: [3]float32{0.14, 0.18, 0.26},
			steelRGB:      [3]float32{0.72, 0.78, 0.86},
			hideRGB:       [3]float32{0.70, 0.68, 0.62},
			stoneRGB:      [3]float32{0.28, 0.30, 0.34},
			silkRGB:       [3]float32{0.12, 0.20, 0.34},
			ironRGB:       [3]float32{0.12, 0.13, 0.16},
			tileRGB:       [3]float32{0.14, 0.16, 0.20},
			lanternRGB:    [3]float32{0.96, 0.68, 0.36},
			lanternGain:   4.2,
			skyZenith:     "#060914",
			skyHorizon:    "#1b263c",
			skyGround:     "#0a0d14",
			fogColor:      "#121a2a",
			keyHex:        "#bfd4f2",
			fillHex:       "#e89242",
			ambientHex:    "#243046",
			keyIntensity:  1.75,
			fillInt:       0.88,
			ambientInt:    0.28,
			iblInt:        0.36,
			fogDensity:    0.0040,
		}, nil
	case ShogunStyleCrimsonAshigaru:
		return s, shgnStyleSpec{
			lacquerRGB:    [3]float32{0.56, 0.08, 0.07},
			lacquerRough:  0.15,
			goldRGB:       [3]float32{0.94, 0.72, 0.22},
			timberRGB:     [3]float32{0.22, 0.13, 0.09},
			tatamiRGB:     [3]float32{0.62, 0.56, 0.38},
			paperRGB:      [3]float32{0.94, 0.87, 0.76},
			paperEmissive: [3]float32{0.28, 0.16, 0.09},
			steelRGB:      [3]float32{0.76, 0.77, 0.80},
			hideRGB:       [3]float32{0.82, 0.72, 0.56},
			stoneRGB:      [3]float32{0.38, 0.35, 0.34},
			silkRGB:       [3]float32{0.76, 0.12, 0.10},
			ironRGB:       [3]float32{0.16, 0.14, 0.15},
			tileRGB:       [3]float32{0.20, 0.19, 0.21},
			lanternRGB:    [3]float32{1.00, 0.56, 0.20},
			lanternGain:   4.4,
			skyZenith:     "#1c090a",
			skyHorizon:    "#582018",
			skyGround:     "#1a0b09",
			fogColor:      "#3a1812",
			keyHex:        "#ffd4b0",
			fillHex:       "#f06430",
			ambientHex:    "#522820",
			keyIntensity:  1.95,
			fillInt:       1.05,
			ambientInt:    0.32,
			iblInt:        0.40,
			fogDensity:    0.0038,
		}, nil
	default:
		return "", shgnStyleSpec{}, fmt.Errorf("scene: unsupported shogun style %q (want one of: %s)", name, strings.Join(ShogunStyles(), ", "))
	}
}

type shgnResolvedOpts struct {
	preset  string
	style   string
	palette shgnStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims shgnDefaults
	seed    int64
}

func shgnIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func shgnResolveOptions(opts ShogunOptions) (shgnResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultShogunType
	}
	defs, ok := shgnDefaultDims(preset)
	if !ok {
		return shgnResolvedOpts{}, fmt.Errorf("scene: unsupported shogun type %q (want one of: %s)", opts.Type, strings.Join(ShogunTypes(), ", "))
	}

	styleName, pal, err := shgnResolveStyle(opts.Style)
	if err != nil {
		return shgnResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !shgnIsPosFinite(w) {
		return shgnResolvedOpts{}, fmt.Errorf("scene: shogun width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !shgnIsPosFinite(d) {
		return shgnResolvedOpts{}, fmt.Errorf("scene: shogun depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !shgnIsPosFinite(h) {
		return shgnResolvedOpts{}, fmt.Errorf("scene: shogun height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultShogunSeed
	}

	return shgnResolvedOpts{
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

// shgnRNG is a deterministic xorshift64* PRNG for shogun prop generation.
type shgnRNG struct {
	state uint64
}

func shgnNewRNG(seed int64) *shgnRNG {
	s := uint64(seed) ^ 0x53484f47554e4b54
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &shgnRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *shgnRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *shgnRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *shgnRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// shgnMeshBuilder accumulates geometry for one PBR material slot.
type shgnMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type shgnBuilderSet struct {
	lacquer shgnMeshBuilder
	gold    shgnMeshBuilder
	timber  shgnMeshBuilder
	tatami  shgnMeshBuilder
	paper   shgnMeshBuilder
	steel   shgnMeshBuilder
	hide    shgnMeshBuilder
	stone   shgnMeshBuilder
	silk    shgnMeshBuilder
	iron    shgnMeshBuilder
	tile    shgnMeshBuilder
	lantern shgnMeshBuilder
}

func (bs *shgnBuilderSet) AllBuilders() []*shgnMeshBuilder {
	return []*shgnMeshBuilder{
		&bs.lacquer,
		&bs.gold,
		&bs.timber,
		&bs.tatami,
		&bs.paper,
		&bs.steel,
		&bs.hide,
		&bs.stone,
		&bs.silk,
		&bs.iron,
		&bs.tile,
		&bs.lantern,
	}
}

func shgnClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func shgnVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func shgnVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func shgnVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func shgnVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func shgnVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func shgnVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func shgnVecNorm(a [3]float64) [3]float64 {
	l := shgnVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func shgnToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func shgnRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func shgnPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *shgnMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := shgnVecSub(c, a)
	ac := shgnVecSub(d, a)
	cr := shgnVecCross(ab, ac)
	if shgnVecLen(cr) < 1e-12 {
		return
	}
	n := shgnVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := shgnToVec3(n)
	b.Pos = append(b.Pos, shgnToVec3(a), shgnToVec3(c), shgnToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		shgnPlanarUV(a, n, uvScale),
		shgnPlanarUV(c, n, uvScale),
		shgnPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *shgnMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := shgnVecSub(c, a)
	ad := shgnVecSub(e, a)
	cr := shgnVecCross(ab, ad)
	if shgnVecLen(cr) < 1e-12 {
		cr = shgnVecCross(shgnVecSub(d, c), shgnVecSub(e, c))
		if shgnVecLen(cr) < 1e-12 {
			return
		}
	}
	n := shgnVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := shgnToVec3(n)
	b.Pos = append(b.Pos, shgnToVec3(a), shgnToVec3(c), shgnToVec3(d), shgnToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		shgnPlanarUV(a, n, uvScale),
		shgnPlanarUV(c, n, uvScale),
		shgnPlanarUV(d, n, uvScale),
		shgnPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *shgnMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *shgnMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return shgnVecAdd(center, shgnRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *shgnMeshBuilder) AddFrustumBox(cx, y0, cz, wBot, dBot, wTop, dTop, height float64) {
	if height < 1e-6 {
		return
	}
	y1 := y0 + height
	hwb, hdb := wBot*0.5, dBot*0.5
	hwt, hdt := wTop*0.5, dTop*0.5
	p000 := [3]float64{cx - hwb, y0, cz - hdb}
	p100 := [3]float64{cx + hwb, y0, cz - hdb}
	p110 := [3]float64{cx + hwt, y1, cz - hdt}
	p010 := [3]float64{cx - hwt, y1, cz - hdt}
	p001 := [3]float64{cx - hwb, y0, cz + hdb}
	p101 := [3]float64{cx + hwb, y0, cz + hdb}
	p111 := [3]float64{cx + hwt, y1, cz + hdt}
	p011 := [3]float64{cx - hwt, y1, cz + hdt}

	b.AddQuad(p001, p101, p111, p011, 1.0)
	b.AddQuad(p100, p000, p010, p110, 1.0)
	b.AddQuad(p101, p100, p110, p111, 1.0)
	b.AddQuad(p000, p001, p011, p010, 1.0)
	b.AddQuad(p011, p111, p110, p010, 1.0)
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

func (b *shgnMeshBuilder) AddBeamBetween(a, c [3]float64, w, h float64) {
	dir := shgnVecSub(c, a)
	length := shgnVecLen(dir)
	if length < 1e-6 {
		return
	}
	fwd := shgnVecScale(dir, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(shgnVecDot(fwd, up)) > 0.96 {
		up = [3]float64{1, 0, 0}
	}
	right := shgnVecNorm(shgnVecCross(fwd, up))
	orthoUp := shgnVecNorm(shgnVecCross(right, fwd))

	hw, hh := w*0.5, h*0.5
	pt := func(base [3]float64, sx, sy float64) [3]float64 {
		return shgnVecAdd(base, shgnVecAdd(shgnVecScale(right, sx), shgnVecScale(orthoUp, sy)))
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

func (b *shgnMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

		n0 := shgnVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := shgnVecNorm([3]float64{c1 * nr, ny, s1 * nr})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		v0 := float32(0)
		v1 := float32(height)

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, shgnToVec3(p00), shgnToVec3(p01), shgnToVec3(p11), shgnToVec3(p10))
			b.Nrm = append(b.Nrm, shgnToVec3(n0), shgnToVec3(n0), shgnToVec3(n1), shgnToVec3(n1))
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

func (b *shgnMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	dir := shgnVecSub(c, a)
	length := shgnVecLen(dir)
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := shgnVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(shgnVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := shgnVecNorm(shgnVecCross(ref, axis))
	vAxis := shgnVecNorm(shgnVecCross(axis, uAxis))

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
		return shgnVecAdd(base, shgnVecAdd(shgnVecScale(uAxis, r*ca), shgnVecScale(vAxis, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := shgnVecAdd(shgnVecScale(uAxis, ca*nr), shgnVecScale(vAxis, sa*nr))
		return shgnVecNorm(shgnVecAdd(radial, shgnVecScale(axis, na)))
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
			b.Pos = append(b.Pos, shgnToVec3(p00), shgnToVec3(p10), shgnToVec3(p11), shgnToVec3(p01))
			b.Nrm = append(b.Nrm, shgnToVec3(n0), shgnToVec3(n1), shgnToVec3(n1), shgnToVec3(n0))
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

func (b *shgnMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return shgnVecNorm([3]float64{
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
				b.Pos = append(b.Pos, shgnToVec3(p00), shgnToVec3(p01), shgnToVec3(p11), shgnToVec3(p10))
				b.Nrm = append(b.Nrm,
					shgnToVec3(nrm(phi0, th0)),
					shgnToVec3(nrm(phi0, th1)),
					shgnToVec3(nrm(phi1, th1)),
					shgnToVec3(nrm(phi1, th0)),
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

func (b *shgnMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := shgnVecAdd(center, shgnRotEuler(lp, rx, ry, rz))
		n := shgnVecNorm(shgnRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, shgnToVec3(p00), shgnToVec3(p01), shgnToVec3(p11), shgnToVec3(p10))
			b.Nrm = append(b.Nrm, shgnToVec3(n00), shgnToVec3(n01), shgnToVec3(n11), shgnToVec3(n10))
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

func (b *shgnMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := shgnVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = shgnToVec3(n)
		}
	}
}

func (b *shgnMeshBuilder) InternalAppendFrom(src *shgnMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := shgnVecAdd(offset, shgnRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := shgnVecNorm(shgnRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, shgnToVec3(pr))
		b.Nrm = append(b.Nrm, shgnToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func shgnAppendSet(dst, src *shgnBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func shgnSetBoundsY(bs *shgnBuilderSet) (float64, float64) {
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

// shgnAddKamon adds a circular gilded clan crest medallion (three-petal tomoe/mitsuboshi motif)
// facing +Z (or rotated via ry) at the given center and radius.
func shgnAddKamon(bs *shgnBuilderSet, center [3]float64, radius, rotY float64) {
	pt := func(lx, ly, lz float64) [3]float64 {
		return shgnVecAdd(center, shgnRotEuler([3]float64{lx, ly, lz}, 0, rotY, 0))
	}
	bs.gold.AddTorus(center, radius, radius*0.14, 18, 6, math.Pi*0.5, rotY, 0)
	bs.gold.AddSphere(center, radius*0.24, radius*0.24, radius*0.16, 6, 8)
	for i := range 3 {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi*0.5
		px := math.Cos(ang) * radius * 0.50
		py := math.Sin(ang) * radius * 0.50
		bs.gold.AddSphere(pt(px, py, radius*0.04), radius*0.20, radius*0.20, radius*0.12, 6, 8)
	}
}

// BuildShogun generates a deterministic procedural feudal Japanese castle keep,
// tenshu, or samurai armory prop asset aligned flush to y = 0 with clean UVs,
// outward unit normals, tangents, and multi-material PBR slots.
func BuildShogun(opts ShogunOptions) (*scenemodel.Built, ShogunReport, error) {
	norm, err := shgnResolveOptions(opts)
	if err != nil {
		return nil, ShogunReport{}, err
	}

	rng := shgnNewRNG(norm.seed)
	var bs shgnBuilderSet

	switch norm.preset {
	case ShogunTypeArmorDisplay:
		shgnBuildArmorDisplay(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ShogunTypeKatanaRack:
		shgnBuildKatanaRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ShogunTypeShojiScreen:
		shgnBuildShojiScreen(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ShogunTypeWarDrum:
		shgnBuildWarDrum(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ShogunTypeBannerStand:
		shgnBuildBannerStand(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ShogunTypeCastleGate:
		shgnBuildCastleGate(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ShogunTypeTatamiDais:
		shgnBuildTatamiDais(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ShogunTypeShogunHall:
		shgnBuildShogunHall(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := shgnSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type shgnSlot struct {
		name         string
		builder      *shgnMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []shgnSlot{
		{
			name:      "urushi_lacquer",
			builder:   &bs.lacquer,
			color:     math3d.Vec4{X: pal.lacquerRGB[0], Y: pal.lacquerRGB[1], Z: pal.lacquerRGB[2], W: 1.0},
			roughness: pal.lacquerRough,
			metallic:  0.08,
		},
		{
			name:      "gilded_gold",
			builder:   &bs.gold,
			color:     math3d.Vec4{X: pal.goldRGB[0], Y: pal.goldRGB[1], Z: pal.goldRGB[2], W: 1.0},
			roughness: 0.20,
			metallic:  0.94,
		},
		{
			name:      "hinoki_timber",
			builder:   &bs.timber,
			color:     math3d.Vec4{X: pal.timberRGB[0], Y: pal.timberRGB[1], Z: pal.timberRGB[2], W: 1.0},
			roughness: 0.64,
			metallic:  0.04,
		},
		{
			name:      "tatami_straw",
			builder:   &bs.tatami,
			color:     math3d.Vec4{X: pal.tatamiRGB[0], Y: pal.tatamiRGB[1], Z: pal.tatamiRGB[2], W: 1.0},
			roughness: 0.86,
			metallic:  0.02,
		},
		{
			name:         "shoji_paper",
			builder:      &bs.paper,
			color:        math3d.Vec4{X: pal.paperRGB[0], Y: pal.paperRGB[1], Z: pal.paperRGB[2], W: 0.82},
			roughness:    0.72,
			metallic:     0.01,
			emissive:     math3d.Vec3{X: pal.paperEmissive[0], Y: pal.paperEmissive[1], Z: pal.paperEmissive[2]},
			transmission: 0.42,
			ior:          1.45,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "katana_steel",
			builder:   &bs.steel,
			color:     math3d.Vec4{X: pal.steelRGB[0], Y: pal.steelRGB[1], Z: pal.steelRGB[2], W: 1.0},
			roughness: 0.18,
			metallic:  0.95,
		},
		{
			name:      "taiko_hide",
			builder:   &bs.hide,
			color:     math3d.Vec4{X: pal.hideRGB[0], Y: pal.hideRGB[1], Z: pal.hideRGB[2], W: 1.0},
			roughness: 0.68,
			metallic:  0.02,
		},
		{
			name:      "castle_stone",
			builder:   &bs.stone,
			color:     math3d.Vec4{X: pal.stoneRGB[0], Y: pal.stoneRGB[1], Z: pal.stoneRGB[2], W: 1.0},
			roughness: 0.88,
			metallic:  0.03,
		},
		{
			name:        "clan_silk",
			builder:     &bs.silk,
			color:       math3d.Vec4{X: pal.silkRGB[0], Y: pal.silkRGB[1], Z: pal.silkRGB[2], W: 1.0},
			roughness:   0.76,
			metallic:    0.04,
			doubleSided: true,
		},
		{
			name:      "forged_iron",
			builder:   &bs.iron,
			color:     math3d.Vec4{X: pal.ironRGB[0], Y: pal.ironRGB[1], Z: pal.ironRGB[2], W: 1.0},
			roughness: 0.42,
			metallic:  0.86,
		},
		{
			name:      "roof_tile",
			builder:   &bs.tile,
			color:     math3d.Vec4{X: pal.tileRGB[0], Y: pal.tileRGB[1], Z: pal.tileRGB[2], W: 1.0},
			roughness: 0.56,
			metallic:  0.12,
		},
		{
			name:      "lantern_glow",
			builder:   &bs.lantern,
			color:     math3d.Vec4{X: pal.lanternRGB[0], Y: pal.lanternRGB[1], Z: pal.lanternRGB[2], W: 1.0},
			roughness: 0.16,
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
			Indices:   authorwinding.FaceOutward(sl.builder.Pos, sl.builder.Nrm, sl.builder.Idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, ShogunReport{}, fmt.Errorf("scene: shogun %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, ShogunReport{}, fmt.Errorf("scene: shogun %q produced no geometry", norm.preset)
	}

	nodeName := "shogun_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, ShogunReport{}, err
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

	report := ShogunReport{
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
// 1. armor-display: O-yoroi samurai armor on lacquered gusoku-bitsu chest stand
// -----------------------------------------------------------------------------

func shgnBuildArmorDisplay(bs *shgnBuilderSet, w, d, h float64, rng *shgnRNG) {
	// Stepped hinoki plinth & gusoku-bitsu lacquered armor storage chest.
	plinthH := 0.06
	bs.timber.AddBox(-0.46, 0, -0.36, 0.46, plinthH, 0.36)

	chestW, chestD, chestH := 0.66, 0.52, 0.54
	chestY0 := plinthH
	chestY1 := chestY0 + chestH
	bs.lacquer.AddBox(-chestW*0.5, chestY0, -chestD*0.5, chestW*0.5, chestY1, chestD*0.5)
	// Overhanging lacquered lid.
	lidH := 0.05
	bs.lacquer.AddBox(-chestW*0.52, chestY1, -chestD*0.53, chestW*0.52, chestY1+lidH, chestD*0.53)
	// Forged iron corner reinforcements & side carrying handles.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (chestW*0.5 - 0.02)
			cz := sz * (chestD*0.5 - 0.02)
			bs.iron.AddBox(cx-0.035, chestY0, cz-0.035, cx+0.035, chestY0+0.07, cz+0.035)
			bs.iron.AddBox(cx-0.035, chestY1-0.06, cz-0.035, cx+0.035, chestY1+0.01, cz+0.035)
		}
		// Side iron carrying ring & mount plate.
		bs.iron.AddBox(sx*chestW*0.5-0.01, chestY0+chestH*0.48, -0.06, sx*chestW*0.5+0.015, chestY0+chestH*0.62, 0.06)
		bs.iron.AddTorus([3]float64{sx * (chestW*0.5 + 0.025), chestY0 + chestH*0.50, 0}, 0.045, 0.008, 12, 6, 0, math.Pi*0.5, 0)
	}
	// Front brass/gold lock plate and clan kamon crest.
	bs.gold.AddBox(-0.07, chestY1-0.09, chestD*0.5-0.005, 0.07, chestY1+0.02, chestD*0.5+0.018)
	shgnAddKamon(bs, [3]float64{0, chestY0 + chestH*0.50, chestD*0.5 + 0.012}, 0.11, 0)

	// Central wooden armor display pole and shoulder crossbar.
	standTop := chestY1 + lidH
	poleTop := h - 0.24
	bs.timber.AddCylinder(0, standTop, 0, 0.030, 0.024, poleTop-standTop, 12, true, true)
	bs.timber.AddBox(-0.44, standTop+0.78, -0.025, 0.44, standTop+0.83, 0.025)

	// Kusazuri (layered tassets) hanging around waist over the chest lid.
	waistY := standTop + 0.28
	tassetPanels := 6
	for i := range tassetPanels {
		ang := float64(i)*2.0*math.Pi/float64(tassetPanels) + math.Pi/6.0
		r := 0.23
		cx := math.Sin(ang) * r
		cz := math.Cos(ang) * r
		for tier := range 4 {
			ty := waistY - 0.03 - float64(tier)*0.068
			tw := 0.18 + float64(tier)*0.012
			bs.lacquer.AddOrientedBox([3]float64{cx * (1.0 + float64(tier)*0.07), ty, cz * (1.0 + float64(tier)*0.07)}, [3]float64{tw, 0.052, 0.022}, 0.14, ang, 0)
			bs.silk.AddOrientedBox([3]float64{cx * (1.0 + float64(tier)*0.07), ty - 0.022, cz * (1.0 + float64(tier)*0.07)}, [3]float64{tw * 0.92, 0.016, 0.026}, 0.14, ang, 0)
		}
	}

	// Do (lamellar cuirass torso) built from contoured lacquered lames & silk lacing.
	torsoBot := waistY + 0.02
	torsoTop := standTop + 0.80
	lames := 6
	for i := range lames {
		t := float64(i) / float64(lames-1)
		y := torsoBot + t*(torsoTop-torsoBot)
		rx := 0.21 + 0.045*math.Sin(t*math.Pi)
		rz := 0.15 + 0.035*math.Sin(t*math.Pi)
		bs.lacquer.AddCylinder(0, y, 0, rx, rx*1.01, 0.068, 16, true, true)
		bs.silk.AddCylinder(0, y-0.010, 0, rx*1.015, rx*1.015, 0.018, 16, false, false)
		if i == lames-1 {
			bs.gold.AddCylinder(0, y+0.056, 0, rx*1.02, rx*1.02, 0.018, 16, false, false)
		}
		_ = rz
	}
	// Chest front gold trim & knotted silk agemaki sash cord.
	bs.gold.AddBox(-0.18, torsoTop-0.04, 0.21, 0.18, torsoTop+0.01, 0.245)
	bs.silk.AddTorus([3]float64{0, torsoBot + 0.03, 0}, 0.225, 0.022, 20, 6, 0, 0, 0)
	bs.silk.AddCylinderBetween([3]float64{0, torsoBot + 0.03, 0.23}, [3]float64{-0.06, torsoBot - 0.16, 0.27}, 0.016, 0.012, 8, true, true)
	bs.silk.AddCylinderBetween([3]float64{0, torsoBot + 0.03, 0.23}, [3]float64{0.06, torsoBot - 0.16, 0.27}, 0.016, 0.012, 8, true, true)

	// Sode (tiered curved shoulder guards) on left & right.
	for _, side := range []float64{-1, 1} {
		for tier := range 5 {
			sy := torsoTop + 0.02 - float64(tier)*0.072
			sx := side * (0.31 + float64(tier)*0.024)
			bs.lacquer.AddOrientedBox([3]float64{sx, sy, 0}, [3]float64{0.028, 0.062, 0.26}, 0, 0, -side*0.24)
			bs.silk.AddOrientedBox([3]float64{sx + side*0.004, sy - 0.026, 0}, [3]float64{0.032, 0.016, 0.25}, 0, 0, -side*0.24)
			if tier == 0 {
				bs.gold.AddOrientedBox([3]float64{sx + side*0.008, sy + 0.026, 0}, [3]float64{0.032, 0.016, 0.27}, 0, 0, -side*0.24)
			}
		}
	}

	// Menpo (iron face mask & throat guard) and Kabuto helmet.
	headY := torsoTop + 0.22
	bs.iron.AddSphere([3]float64{0, headY - 0.04, 0.05}, 0.095, 0.09, 0.10, 8, 12)
	// Kabuto ribbed iron bowl.
	bs.iron.AddSphere([3]float64{0, headY + 0.07, 0}, 0.155, 0.145, 0.165, 10, 16)
	bs.gold.AddSphere([3]float64{0, headY + 0.215, 0}, 0.036, 0.024, 0.036, 6, 10)
	// Mabizashi (helmet visor) & fukigaeshi (ear turnbacks).
	bs.lacquer.AddOrientedBox([3]float64{0, headY + 0.03, 0.165}, [3]float64{0.22, 0.022, 0.10}, 0.34, 0, 0)
	bs.gold.AddOrientedBox([3]float64{0, headY + 0.032, 0.21}, [3]float64{0.225, 0.014, 0.018}, 0.34, 0, 0)
	for _, side := range []float64{-1, 1} {
		bs.lacquer.AddOrientedBox([3]float64{side * 0.16, headY + 0.01, 0.05}, [3]float64{0.025, 0.11, 0.09}, 0, side*0.32, -side*0.25)
		bs.gold.AddSphere([3]float64{side * 0.175, headY + 0.01, 0.06}, 0.024, 0.024, 0.012, 6, 8)
	}
	// Shikoro (flared rear neck guard tiers).
	for tier := range 4 {
		sy := headY - 0.01 - float64(tier)*0.046
		r := 0.16 + float64(tier)*0.024
		bs.lacquer.AddCylinder(0, sy, -0.02, r*1.04, r, 0.034, 14, false, false)
		bs.silk.AddCylinder(0, sy-0.008, -0.02, r*1.05, r*1.05, 0.012, 14, false, false)
	}

	// Crescent gold maedate helmet horns (kuwagata).
	hornSpread := rng.RangeF(0.24, 0.29)
	for _, side := range []float64{-1, 1} {
		p0 := [3]float64{side * 0.02, headY + 0.10, 0.16}
		p1 := [3]float64{side * (hornSpread * 0.65), headY + 0.22, 0.18}
		p2 := [3]float64{side * hornSpread, headY + 0.38, 0.16}
		p3 := [3]float64{side * (hornSpread * 0.72), headY + 0.49, 0.14}
		bs.gold.AddBeamBetween(p0, p1, 0.042, 0.016)
		bs.gold.AddBeamBetween(p1, p2, 0.036, 0.014)
		bs.gold.AddBeamBetween(p2, p3, 0.022, 0.010)
	}
	// Central gold sun disc on helmet brow.
	bs.gold.AddSphere([3]float64{0, headY + 0.13, 0.175}, 0.048, 0.048, 0.018, 8, 12)
	_ = w
	_ = d
}

// -----------------------------------------------------------------------------
// 2. katana-rack: Ornate tiered katana-kake sword stand with 3 curved blades
// -----------------------------------------------------------------------------

func shgnBuildKatanaRack(bs *shgnBuilderSet, w, d, h float64, rng *shgnRNG) {
	rackSpan := 0.56
	// Swept lacquered feet with gold end-caps.
	for _, side := range []float64{-1, 1} {
		fx := side * rackSpan * 0.5
		bs.lacquer.AddBox(fx-0.045, 0, -0.20, fx+0.045, 0.065, 0.20)
		bs.lacquer.AddOrientedBox([3]float64{fx, 0.06, -0.20}, [3]float64{0.085, 0.06, 0.07}, -0.35, 0, 0)
		bs.lacquer.AddOrientedBox([3]float64{fx, 0.06, 0.20}, [3]float64{0.085, 0.06, 0.07}, 0.35, 0, 0)
		bs.gold.AddBox(fx-0.048, 0.01, -0.21, fx+0.048, 0.032, -0.17)
		bs.gold.AddBox(fx-0.048, 0.01, 0.17, fx+0.048, 0.032, 0.21)

		// Upright notched sword-support pillar.
		bs.lacquer.AddBox(fx-0.034, 0.06, -0.045, fx+0.034, h-0.08, 0.045)
		bs.gold.AddBox(fx-0.038, h-0.085, -0.050, fx+0.038, h-0.055, 0.050)
	}
	// Lower stretcher rail and decorative central kamon panel.
	bs.lacquer.AddBox(-rackSpan*0.5, 0.14, -0.025, rackSpan*0.5, 0.22, 0.025)
	bs.lacquer.AddBox(-rackSpan*0.44, 0.22, -0.018, rackSpan*0.44, 0.44, 0.018)
	bs.gold.AddBox(-rackSpan*0.44, 0.43, -0.022, rackSpan*0.44, 0.455, 0.022)
	shgnAddKamon(bs, [3]float64{0, 0.33, 0.024}, 0.075, 0)
	shgnAddKamon(bs, [3]float64{0, 0.33, -0.024}, 0.075, math.Pi)

	// Three horizontal samurai blades: bottom wakizashi (sheathed), middle katana (drawn steel), top tachi (sheathed).
	type swordSpec struct {
		y       float64
		length  float64
		curve   float64
		drawn   bool
		hiltDir float64
	}
	curveBias := rng.RangeF(0.032, 0.046)
	swords := []swordSpec{
		{y: 0.56, length: 0.84, curve: curveBias * 0.75, drawn: false, hiltDir: -1},
		{y: 0.78, length: 1.12, curve: curveBias * 1.05, drawn: true, hiltDir: -1},
		{y: 0.98, length: 1.22, curve: curveBias * 1.25, drawn: false, hiltDir: -1},
	}

	for _, sw := range swords {
		// Cradle notches on both uprights.
		for _, side := range []float64{-1, 1} {
			fx := side * rackSpan * 0.5
			bs.lacquer.AddBox(fx-0.040, sw.y-0.045, -0.058, fx+0.040, sw.y-0.010, 0.058)
			bs.gold.AddBox(fx-0.042, sw.y-0.014, -0.060, fx+0.042, sw.y-0.002, 0.060)
		}

		// Curved blade / scabbard spline across X.
		hiltLen := sw.length * 0.26
		bladeLen := sw.length - hiltLen
		xStart := sw.hiltDir * (sw.length * 0.5)
		xTsuba := xStart - sw.hiltDir*hiltLen
		xTip := -xStart

		// Tsuka (silk-wrapped hilt) with gold fuchi/kashira caps.
		segsHilt := 6
		for i := range segsHilt {
			t0 := float64(i) / float64(segsHilt)
			t1 := float64(i+1) / float64(segsHilt)
			x0 := xStart + (xTsuba-xStart)*t0
			x1 := xStart + (xTsuba-xStart)*t1
			y0 := sw.y + sw.curve*0.25*(1-t0)*(1-t0)
			y1 := sw.y + sw.curve*0.25*(1-t1)*(1-t1)
			bs.silk.AddBeamBetween([3]float64{x0, y0, 0}, [3]float64{x1, y1, 0}, 0.026, 0.036)
			if i%2 == 0 {
				bs.gold.AddSphere([3]float64{(x0 + x1) * 0.5, (y0 + y1) * 0.5, 0.016}, 0.008, 0.008, 0.005, 4, 6)
			}
		}
		bs.gold.AddCylinderBetween([3]float64{xStart, sw.y + sw.curve*0.25, 0}, [3]float64{xStart - sw.hiltDir*0.025, sw.y + sw.curve*0.22, 0}, 0.020, 0.020, 10, true, true)
		bs.gold.AddCylinderBetween([3]float64{xTsuba + sw.hiltDir*0.022, sw.y, 0}, [3]float64{xTsuba, sw.y, 0}, 0.021, 0.021, 10, true, true)

		// Tsuba (disc handguard).
		bs.iron.AddCylinderBetween([3]float64{xTsuba - sw.hiltDir*0.005, sw.y, 0}, [3]float64{xTsuba + sw.hiltDir*0.007, sw.y, 0}, 0.044, 0.044, 16, true, true)
		bs.gold.AddTorus([3]float64{xTsuba, sw.y, 0}, 0.043, 0.005, 16, 6, 0, 0, math.Pi*0.5)

		// Blade (drawn hammered steel) or Saya (glossy lacquered scabbard).
		segsBlade := 12
		for i := range segsBlade {
			t0 := float64(i) / float64(segsBlade)
			t1 := float64(i+1) / float64(segsBlade)
			x0 := xTsuba + (xTip-xTsuba)*t0
			x1 := xTsuba + (xTip-xTsuba)*t1
			y0 := sw.y + sw.curve*t0*t0
			y1 := sw.y + sw.curve*t1*t1
			if sw.drawn {
				// Habaki blade collar near tsuba.
				if i == 0 {
					bs.gold.AddBeamBetween([3]float64{x0, y0, 0}, [3]float64{x0 + (x1-x0)*0.45, y0 + (y1-y0)*0.45, 0}, 0.016, 0.032)
				}
				bh := 0.030 * (1.0 - 0.35*t1*t1)
				bs.steel.AddBeamBetween([3]float64{x0, y0, 0}, [3]float64{x1, y1, 0}, 0.008, bh)
			} else {
				bs.lacquer.AddBeamBetween([3]float64{x0, y0, 0}, [3]float64{x1, y1, 0}, 0.024, 0.038)
				if i == 2 {
					// Sageo silk cord wrap around scabbard.
					bs.silk.AddBeamBetween([3]float64{x0, y0, 0}, [3]float64{x1, y1, 0}, 0.030, 0.044)
				}
				if i == segsBlade-1 {
					// Gold kojiri scabbard tip cap.
					bs.gold.AddBeamBetween([3]float64{x0, y0, 0}, [3]float64{x1, y1, 0}, 0.026, 0.040)
				}
			}
		}
		_ = bladeLen
	}
	_ = w
	_ = d
}

// -----------------------------------------------------------------------------
// 3. shoji-screen: Folding multi-panel shoji partition with kumiko lattice & rice paper
// -----------------------------------------------------------------------------

func shgnBuildShojiScreen(bs *shgnBuilderSet, w, d, h float64, rng *shgnRNG) {
	panels := 4
	panelW := w / float64(panels) * 1.06
	frameT := 0.042
	frameW := 0.055
	foldAng := rng.RangeF(0.24, 0.34)

	// Compute zig-zag folding panel center positions so the whole screen sits centered on X=0, Z=0.
	totalX := 0.0
	for range panels {
		totalX += panelW * math.Cos(foldAng)
	}
	curX := -totalX * 0.5
	curZ := -0.5 * panelW * math.Sin(foldAng) * 0.5

	for p := range panels {
		dir := 1.0
		if p%2 == 1 {
			dir = -1.0
		}
		ang := dir * foldAng
		dx := panelW * math.Cos(ang)
		dz := panelW * math.Sin(ang)
		cx := curX + dx*0.5
		cz := curZ + dz*0.5

		var panel shgnBuilderSet
		hw := panelW * 0.5
		// Outer hinoki stiles & rails.
		panel.timber.AddBox(-hw, 0, -frameT*0.5, -hw+frameW, h, frameT*0.5)
		panel.timber.AddBox(hw-frameW, 0, -frameT*0.5, hw, h, frameT*0.5)
		panel.timber.AddBox(-hw+frameW, 0, -frameT*0.5, hw-frameW, 0.07, frameT*0.5)
		panel.timber.AddBox(-hw+frameW, h-0.07, -frameT*0.5, hw-frameW, h, frameT*0.5)

		// Lower lacquered koshita kick-board with gold trim rail.
		kickTop := h * 0.24
		panel.lacquer.AddBox(-hw+frameW, 0.07, -frameT*0.32, hw-frameW, kickTop, frameT*0.32)
		panel.timber.AddBox(-hw+frameW, kickTop, -frameT*0.5, hw-frameW, kickTop+0.045, frameT*0.5)
		panel.gold.AddBox(-hw+frameW, kickTop+0.042, -frameT*0.52, hw-frameW, kickTop+0.056, frameT*0.52)

		// Translucent shoji rice paper sheet.
		paperBot := kickTop + 0.045
		paperTop := h - 0.07
		panel.paper.AddBox(-hw+frameW, paperBot, -0.005, hw-frameW, paperTop, 0.005)

		// Kumiko wooden lattice grid (vertical & horizontal muntins).
		vCols := 3
		for c := 1; c < vCols; c++ {
			lx := -hw + frameW + (panelW-2*frameW)*float64(c)/float64(vCols)
			panel.timber.AddBox(lx-0.009, paperBot, -0.014, lx+0.009, paperTop, 0.014)
		}
		hRows := 6
		for r := 1; r < hRows; r++ {
			ly := paperBot + (paperTop-paperBot)*float64(r)/float64(hRows)
			panel.timber.AddBox(-hw+frameW, ly-0.009, -0.014, hw-frameW, ly+0.009, 0.014)
		}

		// Brass/gold corner brackets and hinged edge joints.
		for _, sx := range []float64{-1, 1} {
			bx := sx * (hw - 0.028)
			panel.gold.AddBox(bx-0.030, 0.004, -frameT*0.55, bx+0.030, 0.068, frameT*0.55)
			panel.gold.AddBox(bx-0.030, h-0.068, -frameT*0.55, bx+0.030, h-0.004, frameT*0.55)
		}
		// Subtle clan kamon medallion on center of lower kickboard.
		shgnAddKamon(&panel, [3]float64{0, 0.07 + (kickTop-0.07)*0.5, frameT*0.35 + 0.006}, 0.065, 0)

		shgnAppendSet(bs, &panel, [3]float64{cx, 0, cz}, 0, -ang, 0, 1.0)
		curX += dx
		curZ += dz
	}
	_ = d
}

// -----------------------------------------------------------------------------
// 4. war-drum: Grand jin-daiko war drum on braced hinoki yagura trestle stand
// -----------------------------------------------------------------------------

func shgnBuildWarDrum(bs *shgnBuilderSet, w, d, h float64, rng *shgnRNG) {
	// Heavy hinoki trestle base feet & swept legs.
	footSpanX := 0.56
	for _, side := range []float64{-1, 1} {
		fx := side * footSpanX
		bs.timber.AddBox(fx-0.065, 0, -0.52, fx+0.065, 0.11, 0.52)
		bs.gold.AddBox(fx-0.068, 0.01, -0.53, fx+0.068, 0.04, -0.46)
		bs.gold.AddBox(fx-0.068, 0.01, 0.46, fx+0.068, 0.04, 0.53)

		// Twin A-frame angled struts rising to cradle the drum.
		bs.timber.AddBeamBetween([3]float64{fx, 0.10, -0.40}, [3]float64{fx * 0.78, h * 0.62, -0.05}, 0.085, 0.085)
		bs.timber.AddBeamBetween([3]float64{fx, 0.10, 0.40}, [3]float64{fx * 0.78, h * 0.62, 0.05}, 0.085, 0.085)
		// Upper saddle block.
		bs.lacquer.AddBox(fx*0.78-0.055, h*0.58, -0.14, fx*0.78+0.055, h*0.66, 0.14)
	}
	// Cross-stretchers uniting left & right trestle legs.
	bs.timber.AddBox(-footSpanX, 0.18, -0.055, footSpanX, 0.28, 0.055)
	bs.timber.AddBox(-footSpanX*0.86, 0.54, -0.22, footSpanX*0.86, 0.62, -0.14)
	bs.timber.AddBox(-footSpanX*0.86, 0.54, 0.14, footSpanX*0.86, 0.62, 0.22)
	// Decorative lacquered & gilded front apron beam.
	bs.lacquer.AddBox(-footSpanX*0.82, 0.28, 0.15, footSpanX*0.82, 0.46, 0.20)
	shgnAddKamon(bs, [3]float64{0, 0.37, 0.21}, 0.075, 0)

	// Curved barrel-stave taiko drum body oriented along Z axis.
	drumCenterY := h * 0.66
	drumLen := 0.88
	rEnd := 0.44
	rMid := 0.54 + rng.RangeF(-0.015, 0.015)
	zSlices := 10
	radSegs := 28

	for i := range zSlices {
		t0 := float64(i) / float64(zSlices)
		t1 := float64(i+1) / float64(zSlices)
		z0 := -drumLen*0.5 + t0*drumLen
		z1 := -drumLen*0.5 + t1*drumLen
		r0 := rEnd + (rMid-rEnd)*math.Sin(t0*math.Pi)
		r1 := rEnd + (rMid-rEnd)*math.Sin(t1*math.Pi)
		bs.lacquer.AddCylinderBetween([3]float64{0, drumCenterY, z0}, [3]float64{0, drumCenterY, z1}, r0, r1, radSegs, false, false)
	}
	// Gilded ornamental bands around barrel girth.
	for _, zBand := range []float64{-drumLen * 0.34, 0, drumLen * 0.34} {
		t := (zBand + drumLen*0.5) / drumLen
		rBand := rEnd + (rMid-rEnd)*math.Sin(t*math.Pi) + 0.008
		bs.gold.AddTorus([3]float64{0, drumCenterY, zBand}, rBand, 0.016, radSegs, 6, math.Pi*0.5, 0, 0)
	}

	// Taut stretched taiko hide drumheads on front (+Z) & back (-Z) with brass byo tack studs.
	for _, sz := range []float64{-1, 1} {
		zFace := sz * (drumLen * 0.5)
		bs.hide.AddCylinderBetween([3]float64{0, drumCenterY, zFace - sz*0.03}, [3]float64{0, drumCenterY, zFace + sz*0.015}, rEnd+0.012, rEnd+0.008, radSegs, true, true)
		// Double row of brass tack studs (byo) around rim.
		tacks := 20
		for k := range tacks {
			ang := 2.0 * math.Pi * float64(k) / float64(tacks)
			tx := math.Cos(ang) * (rEnd + 0.018)
			ty := drumCenterY + math.Sin(ang)*(rEnd+0.018)
			bs.gold.AddSphere([3]float64{tx, ty, zFace - sz*0.045}, 0.014, 0.014, 0.014, 5, 8)
		}
		// Painted clan crest ring on drumhead.
		bs.lacquer.AddTorus([3]float64{0, drumCenterY, zFace + sz*0.018}, rEnd*0.48, 0.012, 24, 6, math.Pi*0.5, 0, 0)
		rotY := 0.0
		if sz < 0 {
			rotY = math.Pi
		}
		shgnAddKamon(bs, [3]float64{0, drumCenterY, zFace + sz*0.020}, rEnd*0.26, rotY)
	}

	// Side forged iron carrying rings (kan) bolted to barrel sides.
	for _, sx := range []float64{-1, 1} {
		bs.iron.AddSphere([3]float64{sx * (rMid + 0.01), drumCenterY, 0}, 0.038, 0.038, 0.038, 6, 8)
		bs.iron.AddTorus([3]float64{sx * (rMid + 0.03), drumCenterY - 0.06, 0}, 0.062, 0.012, 14, 6, 0, math.Pi*0.5, 0)
	}

	// Pair of hinoki bachi drumsticks resting on side bracket pegs.
	bs.timber.AddCylinderBetween([3]float64{footSpanX*0.78 + 0.06, 0.56, -0.26}, [3]float64{footSpanX*0.78 + 0.06, 0.56, 0.28}, 0.018, 0.022, 10, true, true)
	bs.timber.AddCylinderBetween([3]float64{-footSpanX*0.78 - 0.06, 0.56, -0.26}, [3]float64{-footSpanX*0.78 - 0.06, 0.56, 0.28}, 0.018, 0.022, 10, true, true)
	_ = w
	_ = d
}

// -----------------------------------------------------------------------------
// 5. banner-stand: Samurai nobori war banner & uma-jirushi battle standard
// -----------------------------------------------------------------------------

func shgnBuildBannerStand(bs *shgnBuilderSet, w, d, h float64, rng *shgnRNG) {
	// Weighted castle stonework & lacquered plinth base.
	bs.stone.AddFrustumBox(0, 0, 0, 0.62, 0.62, 0.52, 0.52, 0.16)
	bs.lacquer.AddFrustumBox(0, 0.16, 0, 0.44, 0.44, 0.34, 0.34, 0.12)
	bs.gold.AddBox(-0.23, 0.155, -0.23, 0.23, 0.18, 0.23)
	// Four iron collar braces gripping the main pole socket.
	bs.iron.AddCylinder(0, 0.28, 0, 0.075, 0.055, 0.16, 12, true, true)

	// Main vertical hinoki pole (offset slightly left so nobori banner hangs centered).
	poleX := -0.28
	poleTop := h - 0.26
	bs.timber.AddCylinder(poleX, 0.12, 0, 0.028, 0.022, poleTop-0.12, 12, true, true)
	// Angled support brace from central base socket to vertical pole.
	bs.timber.AddBeamBetween([3]float64{0, 0.30, 0}, [3]float64{poleX, 0.48, 0}, 0.05, 0.05)
	bs.iron.AddCylinder(poleX, 0.45, 0, 0.036, 0.036, 0.07, 12, true, true)

	// Horizontal top cross-arm (yokogi) and gilded finial rings.
	bannerW := 0.66
	armY := poleTop - 0.12
	bs.timber.AddCylinderBetween([3]float64{poleX - 0.04, armY, 0}, [3]float64{poleX + bannerW + 0.06, armY, 0}, 0.018, 0.015, 10, true, true)
	bs.gold.AddSphere([3]float64{poleX + bannerW + 0.06, armY, 0}, 0.024, 0.024, 0.024, 6, 8)
	// Spearhead yari finial atop the vertical pole.
	bs.gold.AddCylinder(poleX, poleTop, 0, 0.026, 0.022, 0.05, 10, true, true)
	bs.steel.AddCylinder(poleX, poleTop+0.05, 0, 0.022, 0.002, 0.21, 6, true, false)

	// Chichi cloth attachment loops along pole & cross-arm.
	bannerTop := armY - 0.04
	bannerBot := 0.56
	for i := range 6 {
		ly := bannerBot + (bannerTop-bannerBot)*float64(i)/5.0
		bs.silk.AddTorus([3]float64{poleX + 0.025, ly, 0}, 0.028, 0.007, 10, 5, 0, 0, 0)
	}
	for i := range 4 {
		lx := poleX + 0.10 + (bannerW-0.16)*float64(i)/3.0
		bs.silk.AddTorus([3]float64{lx, armY - 0.018, 0}, 0.022, 0.006, 10, 5, 0, math.Pi*0.5, 0)
	}

	// Slightly billowed nobori banner cloth mesh (subdivided grid for realistic wave).
	waveAmp := rng.RangeF(0.035, 0.065)
	wavePhase := rng.RangeF(0, math.Pi)
	rows := 14
	cols := 6
	clothPt := func(r, c int) [3]float64 {
		u := float64(c) / float64(cols)
		v := float64(r) / float64(rows)
		x := poleX + 0.04 + u*(bannerW-0.04)
		y := bannerTop - v*(bannerTop-bannerBot)
		z := waveAmp * math.Sin(v*math.Pi*1.6+wavePhase) * math.Sin(u*math.Pi*0.85)
		return [3]float64{x, y, z}
	}
	for r := range rows {
		for c := range cols {
			p00 := clothPt(r, c)
			p10 := clothPt(r, c+1)
			p11 := clothPt(r+1, c+1)
			p01 := clothPt(r+1, c)
			// Top & bottom trim bands in gilded gold; main body in clan silk.
			if r == 0 || r == rows-1 {
				bs.gold.AddQuad(p00, p10, p11, p01, 1.0)
				bs.gold.AddQuad(p00, p01, p11, p10, 1.0) // back of the band; unlike the silk, the gilding is single-sided
			} else {
				bs.silk.AddQuad(p00, p10, p11, p01, 1.0)
			}
		}
	}
	// Weighted lacquered bottom dowel.
	bs.lacquer.AddCylinderBetween([3]float64{poleX + 0.03, bannerBot, 0}, [3]float64{poleX + bannerW + 0.02, bannerBot, 0}, 0.015, 0.015, 10, true, true)

	// Prominent clan kamon crest medallion on upper third of banner (front & back).
	midU := poleX + 0.04 + (bannerW-0.04)*0.5
	midY := bannerTop - (bannerTop-bannerBot)*0.32
	midZ := waveAmp * math.Sin(0.32*math.Pi*1.6+wavePhase) * math.Sin(0.5*math.Pi*0.85)
	shgnAddKamon(bs, [3]float64{midU, midY, midZ + 0.016}, 0.14, 0)
	shgnAddKamon(bs, [3]float64{midU, midY, midZ - 0.016}, 0.14, math.Pi)
	_ = w
	_ = d
}

// -----------------------------------------------------------------------------
// 6. castle-gate: Monumental feudal castle keep yaguramon gatehouse portal
// -----------------------------------------------------------------------------

func shgnBuildCastleGate(bs *shgnBuilderSet, w, d, h float64, rng *shgnRNG) {
	hw := w * 0.5
	gateClearW := 2.40
	pierW := (w - gateClearW) * 0.5
	pierH := 1.45

	// Battered ishigaki castle stonework foundation piers on left & right.
	for _, side := range []float64{-1, 1} {
		px := side * (gateClearW*0.5 + pierW*0.5)
		bs.stone.AddFrustumBox(px, 0, 0, pierW, 1.75, pierW*0.86, 1.48, pierH)
		// Stepped stone cap slab.
		bs.stone.AddBox(px-pierW*0.48, pierH, -0.80, px+pierW*0.48, pierH+0.12, 0.80)

		// Carved stone courses accent blocks.
		courses := 4
		for c := range courses {
			cy := 0.12 + float64(c)*0.33
			jitter := rng.RangeF(-0.02, 0.02)
			bs.stone.AddBox(px-pierW*0.44+jitter, cy, 0.72, px+pierW*0.44+jitter, cy+0.24, 0.84)
			bs.stone.AddBox(px-pierW*0.44-jitter, cy, -0.84, px+pierW*0.44-jitter, cy+0.24, -0.72)
		}

		// Massive dark hinoki gatehouse columns rising from stone piers to roof eaves.
		colTop := h - 1.25
		for _, cz := range []float64{-0.52, 0.52} {
			colX := side * (gateClearW*0.5 + 0.24)
			bs.timber.AddBox(colX-0.14, pierH+0.12, cz-0.14, colX+0.14, colTop, cz+0.14)
			bs.iron.AddBox(colX-0.155, pierH+0.12, cz-0.155, colX+0.155, pierH+0.30, cz+0.155)
			bs.iron.AddBox(colX-0.155, colTop-0.22, cz-0.155, colX+0.155, colTop-0.06, cz+0.155)
		}
		// Timber guardhouse side infill panels & plastered shoji window slits.
		bs.timber.AddBox(px-pierW*0.36, pierH+0.12, -0.46, px+pierW*0.36, colTop-0.10, 0.46)
		bs.paper.AddBox(px-pierW*0.20, pierH+0.78, -0.48, px+pierW*0.20, colTop-0.42, 0.48)
		bs.timber.AddBox(px-0.02, pierH+0.78, -0.49, px+0.02, colTop-0.42, 0.49)
	}

	// Stone threshold paving across central gate passage.
	bs.stone.AddBox(-gateClearW*0.52, 0, -0.95, gateClearW*0.52, 0.08, 0.95)

	// Heavy kabukimon lintel beam (koryo) and bracket complex (tokyō) spanning the gate.
	lintelY := h - 1.48
	bs.timber.AddBox(-hw+0.15, lintelY, -0.66, hw-0.15, lintelY+0.30, 0.66)
	bs.lacquer.AddBox(-gateClearW*0.55, lintelY+0.04, 0.65, gateClearW*0.55, lintelY+0.26, 0.72)
	shgnAddKamon(bs, [3]float64{0, lintelY + 0.15, 0.74}, 0.16, 0)
	// Decorative iron bolt plates along lintel.
	for i := -3; i <= 3; i++ {
		bx := float64(i) * 0.68
		bs.iron.AddSphere([3]float64{bx, lintelY + 0.15, 0.68}, 0.036, 0.036, 0.022, 6, 8)
	}

	// Double heavy timber castle doors (slightly ajar inward) with iron straps & ring knockers.
	doorH := lintelY - 0.12
	doorW := gateClearW * 0.48
	openAng := rng.RangeF(0.28, 0.42)
	for _, side := range []float64{-1, 1} {
		hingeX := side * (gateClearW * 0.49)
		var door shgnBuilderSet
		// Door leaf built from x=0 to -side*doorW in local coords.
		x0 := 0.0
		x1 := -side * doorW
		door.timber.AddBox(x0, 0.08, -0.06, x1, doorH, 0.06)
		// Horizontal forged iron reinforcement straps & stud rows.
		for _, sy := range []float64{0.32, doorH * 0.50, doorH - 0.24} {
			door.iron.AddBox(x0, sy-0.055, -0.072, x1, sy+0.055, 0.072)
			for s := 1; s <= 4; s++ {
				sx := x0 + (x1-x0)*float64(s)/5.0
				door.iron.AddSphere([3]float64{sx, sy, 0.078}, 0.020, 0.020, 0.014, 5, 6)
			}
		}
		// Ring knocker near meeting edge.
		knockerX := -side * (doorW * 0.76)
		door.gold.AddSphere([3]float64{knockerX, doorH * 0.48, 0.08}, 0.055, 0.055, 0.022, 6, 10)
		door.iron.AddTorus([3]float64{knockerX, doorH*0.48 - 0.06, 0.10}, 0.075, 0.014, 14, 6, math.Pi*0.5, 0, 0)
		shgnAppendSet(bs, &door, [3]float64{hingeX, 0, -0.06}, 0, -side*openAng, 0, 1.0)
	}

	// Sweeping upturned kawara tiled hip-and-gable roof (irimoya-zukuri).
	eaveY := h - 1.18
	ridgeY := h - 0.24
	roofW := w + 0.70
	roofD := d + 0.20
	roofLayers := 6
	for i := range roofLayers {
		t0 := float64(i) / float64(roofLayers)
		t1 := float64(i+1) / float64(roofLayers)
		// Concave upward sweep toward the eaves.
		y0 := eaveY + (ridgeY-eaveY)*math.Pow(t0, 1.35)
		y1 := eaveY + (ridgeY-eaveY)*math.Pow(t1, 1.35)
		w0 := roofW * (1.0 - 0.22*t0)
		w1 := roofW * (1.0 - 0.22*t1)
		d0 := roofD * (1.0 - 0.86*t0)
		d1 := roofD * (1.0 - 0.86*t1)
		bs.tile.AddFrustumBox(0, y0, 0, w0, d0, w1, d1, max(0.06, y1-y0))
	}
	// Timber rafter tail soffit under eaves.
	rafters := 11
	for i := range rafters {
		rx := -roofW*0.44 + (roofW*0.88)*float64(i)/float64(rafters-1)
		bs.timber.AddBox(rx-0.04, eaveY-0.12, -roofD*0.46, rx+0.04, eaveY, roofD*0.46)
	}
	// Heavy ridge beam (mune) & gilded shachihoko finials at both ridge ends.
	ridgeHalfW := roofW * 0.39
	bs.tile.AddBox(-ridgeHalfW, ridgeY-0.04, -0.18, ridgeHalfW, ridgeY+0.20, 0.18)
	bs.gold.AddBox(-ridgeHalfW, ridgeY+0.18, -0.10, ridgeHalfW, ridgeY+0.24, 0.10)
	for _, side := range []float64{-1, 1} {
		fx := side * (ridgeHalfW + 0.06)
		bs.gold.AddBeamBetween([3]float64{fx, ridgeY + 0.08, 0}, [3]float64{fx + side*0.14, ridgeY + 0.34, 0}, 0.14, 0.12)
		bs.gold.AddBeamBetween([3]float64{fx + side*0.14, ridgeY + 0.34, 0}, [3]float64{fx + side*0.04, ridgeY + 0.56, 0}, 0.10, 0.08)
	}

	// Twin hanging castle chochin lanterns under front eaves with warm emissive cores.
	for _, side := range []float64{-1, 1} {
		lx := side * (gateClearW*0.5 + 0.28)
		lz := 0.92
		bs.iron.AddCylinder(lx, eaveY-0.46, lz, 0.012, 0.012, 0.46, 8, true, true)
		bs.lacquer.AddCylinder(lx, eaveY-0.52, lz, 0.12, 0.10, 0.07, 12, true, true)
		bs.lantern.AddSphere([3]float64{lx, eaveY - 0.72, lz}, 0.16, 0.22, 0.16, 10, 14)
		bs.lacquer.AddCylinder(lx, eaveY-0.96, lz, 0.10, 0.12, 0.06, 12, true, true)
	}
}

// -----------------------------------------------------------------------------
// 7. tatami-dais: Elevated shogun audience platform (jodan-no-ma) with table & candlesticks
// -----------------------------------------------------------------------------

func shgnBuildTatamiDais(bs *shgnBuilderSet, w, d, h float64, rng *shgnRNG) {
	hw, hd := w*0.5, d*0.5
	stepH := 0.16
	daisH := 0.38

	// Lower timber step along the front (+Z).
	bs.timber.AddBox(-hw*0.62, 0, hd-0.02, hw*0.62, stepH, hd+0.34)
	bs.lacquer.AddBox(-hw*0.62, stepH-0.03, hd+0.32, hw*0.62, stepH+0.005, hd+0.355)

	// Main elevated dark hinoki & urushi lacquer platform box.
	bs.timber.AddBox(-hw, 0, -hd, hw, daisH-0.05, hd)
	bs.lacquer.AddBox(-hw-0.02, daisH-0.07, -hd-0.02, hw+0.02, daisH, hd+0.02)
	// Gilded corner kanagu fittings around platform fascia.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (hw + 0.01)
			cz := sz * (hd + 0.01)
			bs.gold.AddBox(cx-0.07, daisH-0.08, cz-0.07, cx+0.07, daisH+0.008, cz+0.07)
		}
	}

	// Woven tatami straw mats laid in traditional grid with dark silk brocade heri borders.
	cols, rows := 3, 2
	matW := (w - 0.16) / float64(cols)
	matD := (d - 0.16) / float64(rows)
	for r := range rows {
		for c := range cols {
			x0 := -hw + 0.08 + float64(c)*matW
			z0 := -hd + 0.08 + float64(r)*matD
			bs.silk.AddBox(x0, daisH, z0, x0+matW-0.008, daisH+0.032, z0+matD-0.008)
			bs.tatami.AddBox(x0+0.035, daisH+0.005, z0+0.035, x0+matW-0.043, daisH+0.038, z0+matD-0.043)
		}
	}
	topY := daisH + 0.038

	// Layered zabuton silk throne cushion & low lacquered kyosoku armrest at center-rear.
	bs.silk.AddBox(-0.46, topY, -0.56, 0.46, topY+0.09, 0.24)
	bs.gold.AddBox(-0.47, topY+0.04, -0.57, 0.47, topY+0.055, 0.25)
	// Kyosoku curved armrest on right side of cushion.
	bs.lacquer.AddBox(0.54, topY, -0.44, 0.64, topY+0.04, 0.14)
	bs.lacquer.AddBox(0.56, topY+0.04, -0.36, 0.62, topY+0.28, -0.30)
	bs.lacquer.AddBox(0.56, topY+0.04, 0.02, 0.62, topY+0.28, 0.08)
	bs.lacquer.AddBox(0.52, topY+0.28, -0.44, 0.66, topY+0.33, 0.14)
	bs.silk.AddBox(0.53, topY+0.33, -0.40, 0.65, topY+0.36, 0.10)

	// Low lacquered command table (tsukue) in front of cushion with rolled war scroll & inkstone.
	tblZ := 0.56
	tblH := 0.34
	bs.lacquer.AddBox(-0.58, topY+tblH-0.04, tblZ-0.26, 0.58, topY+tblH, tblZ+0.26)
	bs.gold.AddBox(-0.59, topY+tblH-0.02, tblZ-0.27, 0.59, topY+tblH+0.004, tblZ+0.27)
	for _, sx := range []float64{-0.48, 0.48} {
		for _, sz := range []float64{-0.18, 0.18} {
			bs.lacquer.AddBox(sx-0.035, topY, tblZ+sz-0.035, sx+0.035, topY+tblH-0.04, tblZ+sz+0.035)
		}
	}
	// Unrolled map/edict scroll on table.
	scrollYaw := rng.RangeF(-0.08, 0.08)
	bs.paper.AddOrientedBox([3]float64{-0.06, topY + tblH + 0.006, tblZ}, [3]float64{0.46, 0.010, 0.28}, 0, scrollYaw, 0)
	bs.lacquer.AddCylinderBetween([3]float64{-0.29, topY + tblH + 0.018, tblZ - 0.15}, [3]float64{-0.29, topY + tblH + 0.018, tblZ + 0.15}, 0.018, 0.018, 10, true, true)
	bs.lacquer.AddCylinderBetween([3]float64{0.17, topY + tblH + 0.018, tblZ - 0.15}, [3]float64{0.17, topY + tblH + 0.018, tblZ + 0.15}, 0.018, 0.018, 10, true, true)
	bs.gold.AddSphere([3]float64{-0.29, topY + tblH + 0.018, tblZ + 0.155}, 0.020, 0.020, 0.012, 5, 8)
	bs.gold.AddSphere([3]float64{0.17, topY + tblH + 0.018, tblZ + 0.155}, 0.020, 0.020, 0.012, 5, 8)
	// Inkstone & brush rest.
	bs.stone.AddBox(0.28, topY+tblH, tblZ-0.08, 0.44, topY+tblH+0.024, tblZ+0.08)

	// Flanking bronze/lacquer floor candlesticks (shokudai) with glowing warm candle flames.
	candleH := h - topY - 0.12
	for _, side := range []float64{-1, 1} {
		cx := side * (hw - 0.34)
		cz := 0.32
		bs.iron.AddCylinder(cx, topY, cz, 0.16, 0.06, 0.08, 12, true, true)
		bs.lacquer.AddCylinder(cx, topY+0.08, cz, 0.026, 0.018, candleH-0.22, 10, true, true)
		bs.gold.AddCylinder(cx, topY+candleH-0.16, cz, 0.04, 0.10, 0.04, 12, true, true)
		bs.paper.AddCylinder(cx, topY+candleH-0.12, cz, 0.024, 0.028, 0.14, 10, true, true)
		bs.lantern.AddSphere([3]float64{cx, topY + candleH + 0.055, cz}, 0.026, 0.048, 0.026, 8, 10)
	}
}

// -----------------------------------------------------------------------------
// 8. shogun-hall: Assembled grand tenshu audience & armory hall scene
// -----------------------------------------------------------------------------

func shgnBuildShogunHall(bs *shgnBuilderSet, w, d, h float64, rng *shgnRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.22

	// Castle stonework plinth & polished dark hinoki timber floor deck.
	bs.stone.AddBox(-hw, 0, -hd, hw, 0.14, hd)
	bs.timber.AddBox(-hw+0.12, 0.14, -hd+0.12, hw-0.12, floorH, hd-0.12)
	// Central woven tatami ceremonial runner leading from entrance gate to audience dais.
	bs.silk.AddBox(-1.35, floorH, -hd+0.80, 1.35, floorH+0.022, hd-0.60)
	bs.tatami.AddBox(-1.25, floorH+0.004, -hd+0.90, 1.25, floorH+0.028, hd-0.70)

	// Structural tenshu timber perimeter pillars and overhead crossbeams.
	colY1 := h - 0.30
	for _, sx := range []float64{-hw + 0.36, -hw * 0.45, hw * 0.45, hw - 0.36} {
		bs.timber.AddBox(sx-0.16, floorH, -hd+0.26, sx+0.16, colY1, -hd+0.58)
		bs.gold.AddBox(sx-0.175, colY1-0.24, -hd+0.245, sx+0.175, colY1-0.10, -hd+0.595)
	}
	// Overhead gilded nageshi header beam along rear tokonoma wall.
	bs.timber.AddBox(-hw+0.20, colY1-0.18, -hd+0.22, hw-0.20, h, -hd+0.78)
	bs.lacquer.AddBox(-hw+0.30, colY1-0.12, -hd+0.76, hw-0.30, colY1+0.10, -hd+0.84)
	shgnAddKamon(bs, [3]float64{0, colY1 - 0.01, -hd + 0.87}, 0.24, 0)

	// 1. Central elevated shogun tatami-dais audience platform at rear center.
	var dais shgnBuilderSet
	shgnBuildTatamiDais(&dais, 3.80, 2.60, 1.35, rng)
	shgnAppendSet(bs, &dais, [3]float64{0, floorH, -hd + 2.35}, 0, 0, 0, 0.96)

	// 2. Twin shoji-screen wing partitions framing the rear alcove behind & beside the dais.
	var screenL shgnBuilderSet
	shgnBuildShojiScreen(&screenL, 2.80, 0.65, 2.15, rng)
	shgnAppendSet(bs, &screenL, [3]float64{-hw * 0.56, floorH, -hd + 1.10}, 0, 0.24, 0, 0.95)

	var screenR shgnBuilderSet
	shgnBuildShojiScreen(&screenR, 2.80, 0.65, 2.15, rng)
	shgnAppendSet(bs, &screenR, [3]float64{hw * 0.56, floorH, -hd + 1.10}, 0, -0.24, 0, 0.95)

	// 3. Flanking samurai armor-display stands guarding the dais.
	var armorL shgnBuilderSet
	shgnBuildArmorDisplay(&armorL, 1.15, 0.90, 1.95, rng)
	shgnAppendSet(bs, &armorL, [3]float64{-hw * 0.58, floorH, -0.40}, 0, 0.42, 0, 1.0)

	var armorR shgnBuilderSet
	shgnBuildArmorDisplay(&armorR, 1.15, 0.90, 1.95, rng)
	shgnAppendSet(bs, &armorR, [3]float64{hw * 0.58, floorH, -0.40}, 0, -0.42, 0, 1.0)

	// 4. Ornate katana-rack positioned on right armory flank.
	var rack shgnBuilderSet
	shgnBuildKatanaRack(&rack, 1.25, 0.45, 1.10, rng)
	shgnAppendSet(bs, &rack, [3]float64{hw * 0.46, floorH, 1.35}, 0, -0.65, 0, 1.05)

	// 5. Grand jin-daiko war-drum positioned on left ceremonial flank.
	var drum shgnBuilderSet
	shgnBuildWarDrum(&drum, 1.60, 1.25, 1.85, rng)
	shgnAppendSet(bs, &drum, [3]float64{-hw * 0.48, floorH, 1.30}, 0, 0.55, 0, 0.96)

	// 6. Twin nobori banner-stands flanking the rear dais corners.
	var bannerL shgnBuilderSet
	shgnBuildBannerStand(&bannerL, 0.95, 0.70, 3.10, rng)
	shgnAppendSet(bs, &bannerL, [3]float64{-2.55, floorH, -hd + 1.80}, 0, 0.25, 0, 0.96)

	var bannerR shgnBuilderSet
	shgnBuildBannerStand(&bannerR, 0.95, 0.70, 3.10, rng)
	shgnAppendSet(bs, &bannerR, [3]float64{2.55, floorH, -hd + 1.80}, 0, -0.25, 0, 0.96)

	// 7. Monumental castle-gate portal framing the front entrance of the hall.
	var gate shgnBuilderSet
	shgnBuildCastleGate(&gate, 5.40, 2.80, 4.60, rng)
	shgnAppendSet(bs, &gate, [3]float64{0, floorH, hd - 1.15}, 0, 0, 0, 0.88)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with feudal keep lighting
// -----------------------------------------------------------------------------

// BuildShogunSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// shogun castle keep or samurai armory GLB asset under style-matched lighting.
func BuildShogunSceneDoc(glbRelPath string, report ShogunReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(3.2, radius*2.45)

	az := 0.48
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.15, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := shgnLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := shgnResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = shgnResolveStyle(DefaultShogunStyle)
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

	modelID := "shogun_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    shgnRoundF32(camX),
			Y:    shgnRoundF32(camY),
			PosZ: shgnRoundF32(camZ),
			RotX: shgnRoundF32(camPitch),
			RotY: shgnRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "tenshu_key",
			Name: "Tenshu Key Light",
			X:    shgnRoundF32(cx - dist*0.66),
			Y:    shgnRoundF32(cy + dist*1.12),
			PosZ: shgnRoundF32(cz + dist*0.62),
			RotX: -0.60,
			RotY: -0.66,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "lantern_fill",
			Name: "Lantern Warm Fill",
			X:    shgnRoundF32(cx + spanX*0.74),
			Y:    shgnRoundF32(max(2.0, spanY*0.84)),
			PosZ: shgnRoundF32(cz - spanZ*0.56),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     shgnRoundF32(max(16.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Shogun " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Shogun - " + report.Type,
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

// BuildShogunSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated shogun asset.
func BuildShogunSceneYAML(glbRelPath string, report ShogunReport) ([]byte, error) {
	doc := BuildShogunSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate shogun scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode shogun scene: %w", err)
	}
	return raw, nil
}

func shgnLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(shgnClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func shgnRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
