package scenedistillery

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

// Supported procedural medieval royal armory prop presets for BuildArmory.
const (
	ArmoryTypeHalberdRack    = "halberd-rack"
	ArmoryTypeArmorMannequin = "armor-mannequin"
	ArmoryTypeShieldWall     = "shield-wall"
	ArmoryTypeCrossbowBench  = "crossbow-bench"
	ArmoryTypeSwordStand     = "sword-stand"
	ArmoryTypeBannerPole     = "banner-pole"
	ArmoryTypeMunitionsChest = "munitions-chest"
	ArmoryTypeRoyalArmory    = "royal-armory"
)

// Supported material and lighting styles for BuildArmory.
const (
	ArmoryStyleRoyalSteel    = "royal-steel"
	ArmoryStyleGildedPaladin = "gilded-paladin"
	ArmoryStyleDarkIron      = "dark-iron"
	ArmoryStyleBronzeLegion  = "bronze-legion"
)

// Defaults for procedural medieval royal armory prop generation.
const (
	DefaultArmoryType  = ArmoryTypeHalberdRack
	DefaultArmoryStyle = ArmoryStyleRoyalSteel
	DefaultArmorySeed  = int64(1)
)

// ArmoryTypes returns all 8 supported armory prop presets in canonical order.
func ArmoryTypes() []string {
	return []string{
		ArmoryTypeHalberdRack,
		ArmoryTypeArmorMannequin,
		ArmoryTypeShieldWall,
		ArmoryTypeCrossbowBench,
		ArmoryTypeSwordStand,
		ArmoryTypeBannerPole,
		ArmoryTypeMunitionsChest,
		ArmoryTypeRoyalArmory,
	}
}

// ArmoryStyles returns all 4 supported armory material and lighting styles in canonical order.
func ArmoryStyles() []string {
	return []string{
		ArmoryStyleRoyalSteel,
		ArmoryStyleGildedPaladin,
		ArmoryStyleDarkIron,
		ArmoryStyleBronzeLegion,
	}
}

// ArmoryOptions configures procedural medieval royal armory prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, clean UVs,
// outward unit normals, tangents, and multi-material PBR slots.
type ArmoryOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// ArmoryReport summarizes a generated procedural armory prop asset.
type ArmoryReport struct {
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

type armrDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func armrDefaultDims(preset string) (armrDefaults, bool) {
	switch preset {
	case ArmoryTypeHalberdRack:
		return armrDefaults{Width: 2.20, Depth: 0.92, Height: 2.55}, true
	case ArmoryTypeArmorMannequin:
		return armrDefaults{Width: 1.10, Depth: 0.90, Height: 2.15}, true
	case ArmoryTypeShieldWall:
		return armrDefaults{Width: 2.80, Depth: 0.65, Height: 2.40}, true
	case ArmoryTypeCrossbowBench:
		return armrDefaults{Width: 2.10, Depth: 1.05, Height: 1.35}, true
	case ArmoryTypeSwordStand:
		return armrDefaults{Width: 1.75, Depth: 0.78, Height: 1.55}, true
	case ArmoryTypeBannerPole:
		return armrDefaults{Width: 1.25, Depth: 0.95, Height: 3.10}, true
	case ArmoryTypeMunitionsChest:
		return armrDefaults{Width: 1.45, Depth: 0.88, Height: 1.08}, true
	case ArmoryTypeRoyalArmory:
		return armrDefaults{Width: 7.80, Depth: 6.40, Height: 4.40}, true
	default:
		return armrDefaults{}, false
	}
}

type armrStyleSpec struct {
	steelRGB      [3]float32
	steelRough    float32
	ironRGB       [3]float32
	ironRough     float32
	oakRGB        [3]float32
	brassRGB      [3]float32
	brassRough    float32
	velvetRGB     [3]float32
	leatherRGB    [3]float32
	stoneRGB      [3]float32
	mailRGB       [3]float32
	flameRGB      [3]float32
	flameGain     float32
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

func armrResolveStyle(name string) (string, armrStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultArmoryStyle
	}
	switch s {
	case ArmoryStyleRoyalSteel:
		return s, armrStyleSpec{
			steelRGB:      [3]float32{0.72, 0.75, 0.80},
			steelRough:    0.22,
			ironRGB:       [3]float32{0.16, 0.17, 0.19},
			ironRough:     0.44,
			oakRGB:        [3]float32{0.32, 0.21, 0.13},
			brassRGB:      [3]float32{0.84, 0.66, 0.28},
			brassRough:    0.24,
			velvetRGB:     [3]float32{0.56, 0.10, 0.13},
			leatherRGB:    [3]float32{0.34, 0.19, 0.11},
			stoneRGB:      [3]float32{0.56, 0.54, 0.50},
			mailRGB:       [3]float32{0.42, 0.44, 0.48},
			flameRGB:      [3]float32{1.00, 0.66, 0.24},
			flameGain:     2.8,
			skyZenith:     "#141b29",
			skyHorizon:    "#4a3e35",
			skyGround:     "#201c18",
			fogColor:      "#352f29",
			keyHex:        "#ffd9a8",
			fillHex:       "#7d9ec4",
			ambientHex:    "#63594d",
			keyIntensity:  2.4,
			fillIntensity: 1.5,
			ambientInt:    0.54,
			iblInt:        0.88,
			fogDensity:    0.012,
		}, nil
	case ArmoryStyleGildedPaladin:
		return s, armrStyleSpec{
			steelRGB:      [3]float32{0.84, 0.85, 0.88},
			steelRough:    0.16,
			ironRGB:       [3]float32{0.24, 0.26, 0.30},
			ironRough:     0.38,
			oakRGB:        [3]float32{0.40, 0.28, 0.17},
			brassRGB:      [3]float32{0.94, 0.78, 0.34},
			brassRough:    0.18,
			velvetRGB:     [3]float32{0.12, 0.24, 0.56},
			leatherRGB:    [3]float32{0.46, 0.28, 0.16},
			stoneRGB:      [3]float32{0.72, 0.68, 0.60},
			mailRGB:       [3]float32{0.58, 0.60, 0.64},
			flameRGB:      [3]float32{1.00, 0.88, 0.54},
			flameGain:     2.5,
			skyZenith:     "#1b2a47",
			skyHorizon:    "#6d6354",
			skyGround:     "#2b261f",
			fogColor:      "#4d463c",
			keyHex:        "#fff0cc",
			fillHex:       "#8fb2e0",
			ambientHex:    "#7a7262",
			keyIntensity:  2.6,
			fillIntensity: 1.6,
			ambientInt:    0.60,
			iblInt:        0.95,
			fogDensity:    0.010,
		}, nil
	case ArmoryStyleDarkIron:
		return s, armrStyleSpec{
			steelRGB:      [3]float32{0.34, 0.36, 0.40},
			steelRough:    0.34,
			ironRGB:       [3]float32{0.09, 0.10, 0.12},
			ironRough:     0.52,
			oakRGB:        [3]float32{0.19, 0.13, 0.09},
			brassRGB:      [3]float32{0.60, 0.46, 0.24},
			brassRough:    0.34,
			velvetRGB:     [3]float32{0.36, 0.08, 0.12},
			leatherRGB:    [3]float32{0.20, 0.13, 0.09},
			stoneRGB:      [3]float32{0.38, 0.39, 0.42},
			mailRGB:       [3]float32{0.24, 0.26, 0.29},
			flameRGB:      [3]float32{1.00, 0.46, 0.16},
			flameGain:     3.1,
			skyZenith:     "#0b0e17",
			skyHorizon:    "#2c2422",
			skyGround:     "#121114",
			fogColor:      "#211e1f",
			keyHex:        "#e0b284",
			fillHex:       "#5d728f",
			ambientHex:    "#423d3d",
			keyIntensity:  2.1,
			fillIntensity: 1.3,
			ambientInt:    0.45,
			iblInt:        0.72,
			fogDensity:    0.016,
		}, nil
	case ArmoryStyleBronzeLegion:
		return s, armrStyleSpec{
			steelRGB:      [3]float32{0.68, 0.52, 0.34},
			steelRough:    0.26,
			ironRGB:       [3]float32{0.18, 0.15, 0.13},
			ironRough:     0.46,
			oakRGB:        [3]float32{0.36, 0.22, 0.12},
			brassRGB:      [3]float32{0.88, 0.68, 0.30},
			brassRough:    0.22,
			velvetRGB:     [3]float32{0.64, 0.14, 0.10},
			leatherRGB:    [3]float32{0.42, 0.23, 0.12},
			stoneRGB:      [3]float32{0.66, 0.58, 0.48},
			mailRGB:       [3]float32{0.48, 0.38, 0.28},
			flameRGB:      [3]float32{1.00, 0.74, 0.32},
			flameGain:     2.7,
			skyZenith:     "#211815",
			skyHorizon:    "#6e4e35",
			skyGround:     "#2b2017",
			fogColor:      "#4c3a2b",
			keyHex:        "#ffcf8c",
			fillHex:       "#968976",
			ambientHex:    "#735d47",
			keyIntensity:  2.5,
			fillIntensity: 1.4,
			ambientInt:    0.56,
			iblInt:        0.86,
			fogDensity:    0.013,
		}, nil
	default:
		return "", armrStyleSpec{}, fmt.Errorf("scene: unsupported armory style %q (want one of: %s)", name, strings.Join(ArmoryStyles(), ", "))
	}
}

type armrResolvedOpts struct {
	preset  string
	style   string
	palette armrStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims armrDefaults
	seed    int64
}

func armrIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func armrResolveOptions(opts ArmoryOptions) (armrResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultArmoryType
	}
	defs, ok := armrDefaultDims(preset)
	if !ok {
		return armrResolvedOpts{}, fmt.Errorf("scene: unsupported armory type %q (want one of: %s)", opts.Type, strings.Join(ArmoryTypes(), ", "))
	}

	styleName, pal, err := armrResolveStyle(opts.Style)
	if err != nil {
		return armrResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !armrIsPosFinite(w) {
		return armrResolvedOpts{}, fmt.Errorf("scene: armory width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !armrIsPosFinite(d) {
		return armrResolvedOpts{}, fmt.Errorf("scene: armory depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !armrIsPosFinite(h) {
		return armrResolvedOpts{}, fmt.Errorf("scene: armory height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultArmorySeed
	}

	return armrResolvedOpts{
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

// armrRNG is a deterministic xorshift64* PRNG for armory prop generation.
type armrRNG struct {
	state uint64
}

func armrNewRNG(seed int64) *armrRNG {
	s := uint64(seed) ^ 0x41524d4f52594745
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &armrRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *armrRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *armrRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *armrRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// armrMeshBuilder accumulates geometry for one PBR material slot.
type armrMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type armrBuilderSet struct {
	steel   armrMeshBuilder
	iron    armrMeshBuilder
	oak     armrMeshBuilder
	brass   armrMeshBuilder
	velvet  armrMeshBuilder
	leather armrMeshBuilder
	stone   armrMeshBuilder
	mail    armrMeshBuilder
	flame   armrMeshBuilder
}

func (bs *armrBuilderSet) AllBuilders() []*armrMeshBuilder {
	return []*armrMeshBuilder{
		&bs.steel,
		&bs.iron,
		&bs.oak,
		&bs.brass,
		&bs.velvet,
		&bs.leather,
		&bs.stone,
		&bs.mail,
		&bs.flame,
	}
}

func armrClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func armrVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func armrVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func armrVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func armrVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func armrVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func armrVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func armrVecNorm(a [3]float64) [3]float64 {
	l := armrVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func armrToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func armrRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func (b *armrMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64, uScale, vScale float64) {
	nn := armrVecNorm(n)
	base := uint32(len(b.Pos))
	nv := armrToVec3(nn)
	b.Pos = append(b.Pos, armrToVec3(p0), armrToVec3(p1), armrToVec3(p2), armrToVec3(p3))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uScale), Y: 0},
		math3d.Vec2{X: float32(uScale), Y: float32(vScale)},
		math3d.Vec2{X: 0, Y: float32(vScale)},
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *armrMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	if dx < 1e-6 || dy < 1e-6 || dz < 1e-6 {
		return
	}
	// +Z
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1}, dx, dy)
	// -Z
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1}, dx, dy)
	// +X
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0}, dz, dy)
	// -X
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0}, dz, dy)
	// +Y
	b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0}, dx, dz)
	// -Y
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0}, dx, dz)
}

func (b *armrMeshBuilder) AddRotatedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	xf := func(p [3]float64) [3]float64 {
		return armrVecAdd(center, armrRotEuler(p, rx, ry, rz))
	}
	xn := func(n [3]float64) [3]float64 {
		return armrVecNorm(armrRotEuler(n, rx, ry, rz))
	}
	dx, dy, dz := size[0], size[1], size[2]
	// +Z
	b.AddQuad(xf([3]float64{-hx, -hy, hz}), xf([3]float64{hx, -hy, hz}), xf([3]float64{hx, hy, hz}), xf([3]float64{-hx, hy, hz}), xn([3]float64{0, 0, 1}), dx, dy)
	// -Z
	b.AddQuad(xf([3]float64{hx, -hy, -hz}), xf([3]float64{-hx, -hy, -hz}), xf([3]float64{-hx, hy, -hz}), xf([3]float64{hx, hy, -hz}), xn([3]float64{0, 0, -1}), dx, dy)
	// +X
	b.AddQuad(xf([3]float64{hx, -hy, hz}), xf([3]float64{hx, -hy, -hz}), xf([3]float64{hx, hy, -hz}), xf([3]float64{hx, hy, hz}), xn([3]float64{1, 0, 0}), dz, dy)
	// -X
	b.AddQuad(xf([3]float64{-hx, -hy, -hz}), xf([3]float64{-hx, -hy, hz}), xf([3]float64{-hx, hy, hz}), xf([3]float64{-hx, hy, -hz}), xn([3]float64{-1, 0, 0}), dz, dy)
	// +Y
	b.AddQuad(xf([3]float64{-hx, hy, hz}), xf([3]float64{hx, hy, hz}), xf([3]float64{hx, hy, -hz}), xf([3]float64{-hx, hy, -hz}), xn([3]float64{0, 1, 0}), dx, dz)
	// -Y
	b.AddQuad(xf([3]float64{-hx, -hy, -hz}), xf([3]float64{hx, -hy, -hz}), xf([3]float64{hx, -hy, hz}), xf([3]float64{-hx, -hy, hz}), xn([3]float64{0, -1, 0}), dx, dz)
}

func (b *armrMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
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

		p00 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}
		n0 := armrVecNorm([3]float64{c0, slope, s0})
		n1 := armrVecNorm([3]float64{c1, slope, s1})
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		base := uint32(len(b.Pos))
		b.Pos = append(b.Pos, armrToVec3(p00), armrToVec3(p10), armrToVec3(p11), armrToVec3(p01))
		b.Nrm = append(b.Nrm, armrToVec3(n0), armrToVec3(n1), armrToVec3(n1), armrToVec3(n0))
		b.Uv = append(b.Uv,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: float32(h)},
			math3d.Vec2{X: u0, Y: float32(h)},
		)
		b.Idx = append(b.Idx, base, base+2, base+1, base, base+3, base+2)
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

func (b *armrMeshBuilder) AddCylinderBetween(a, c [3]float64, rA, rC float64, segs int, capA, capC bool) {
	dir := armrVecSub(c, a)
	length := armrVecLen(dir)
	if length < 1e-6 || (rA < 1e-6 && rC < 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	axis := armrVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(armrVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	u := armrVecNorm(armrVecCross(axis, ref))
	v := armrVecNorm(armrVecCross(axis, u))
	slope := (rA - rC) / length

	ptAt := func(origin [3]float64, rad, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return armrVecAdd(origin, armrVecAdd(armrVecScale(u, rad*ca), armrVecScale(v, rad*sa)))
	}
	nrmAt := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := armrVecAdd(armrVecScale(u, ca), armrVecScale(v, sa))
		return armrVecNorm(armrVecAdd(radial, armrVecScale(axis, slope)))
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
		b.Pos = append(b.Pos, armrToVec3(p00), armrToVec3(p10), armrToVec3(p11), armrToVec3(p01))
		b.Nrm = append(b.Nrm, armrToVec3(n0), armrToVec3(n1), armrToVec3(n1), armrToVec3(n0))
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
		nv := armrToVec3(axis)
		b.Pos = append(b.Pos, armrToVec3(c))
		b.Nrm = append(b.Nrm, nv)
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			b.Pos = append(b.Pos, armrToVec3(ptAt(c, rC, ang)))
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
		nv := armrToVec3(armrVecScale(axis, -1))
		b.Pos = append(b.Pos, armrToVec3(a))
		b.Nrm = append(b.Nrm, nv)
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			b.Pos = append(b.Pos, armrToVec3(ptAt(a, rA, ang)))
			b.Nrm = append(b.Nrm, nv)
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(next), ringStart+uint32(i))
		}
	}
}

func (b *armrMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, rings, segs int) {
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
			n := armrVecNorm([3]float64{nx / rx, ny / ry, nz / rz})
			b.Pos = append(b.Pos, armrToVec3(p))
			b.Nrm = append(b.Nrm, armrToVec3(n))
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

func (b *armrMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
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
			p := armrVecAdd(center, armrRotEuler(lp, rx, ry, rz))
			n := armrVecNorm(armrRotEuler(ln, rx, ry, rz))
			b.Pos = append(b.Pos, armrToVec3(p))
			b.Nrm = append(b.Nrm, armrToVec3(n))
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

func (b *armrMeshBuilder) AddLathe(cx, y0, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 {
		return
	}
	if segs < 8 {
		segs = 8
	}
	for k := 0; k < len(profile)-1; k++ {
		r0, py0 := profile[k][0], y0+profile[k][1]
		r1, py1 := profile[k+1][0], y0+profile[k+1][1]
		dr := r1 - r0
		dy := py1 - py0
		segLen := math.Hypot(dr, dy)
		if segLen < 1e-6 || (r0 < 1e-6 && r1 < 1e-6) {
			continue
		}
		nr := dy / segLen
		ny := -dr / segLen
		v0 := float32(k) / float32(len(profile)-1)
		v1 := float32(k+1) / float32(len(profile)-1)
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			p00 := [3]float64{cx + r0*c0, py0, cz + r0*s0}
			p10 := [3]float64{cx + r0*c1, py0, cz + r0*s1}
			p11 := [3]float64{cx + r1*c1, py1, cz + r1*s1}
			p01 := [3]float64{cx + r1*c0, py1, cz + r1*s0}
			n0 := armrVecNorm([3]float64{nr * c0, ny, nr * s0})
			n1 := armrVecNorm([3]float64{nr * c1, ny, nr * s1})
			u0 := float32(i) / float32(segs)
			u1 := float32(i+1) / float32(segs)

			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, armrToVec3(p00), armrToVec3(p10), armrToVec3(p11), armrToVec3(p01))
			b.Nrm = append(b.Nrm, armrToVec3(n0), armrToVec3(n1), armrToVec3(n1), armrToVec3(n0))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u1, Y: v0},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u0, Y: v1},
			)
			b.Idx = append(b.Idx, base, base+2, base+1, base, base+3, base+2)
		}
	}
}

func (b *armrMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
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
			n := armrVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = armrToVec3(n)
		}
	}
}

func (b *armrMeshBuilder) InternalAppendFrom(src *armrMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := armrVecAdd(offset, armrRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := armrVecNorm(armrRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, armrToVec3(pr))
		b.Nrm = append(b.Nrm, armrToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func armrAppendSet(dst, src *armrBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func armrSetBoundsY(bs *armrBuilderSet) (float64, float64) {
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

// armrAddRivetRow places a deterministic row of domed rivets between a and b.
func armrAddRivetRow(dst *armrMeshBuilder, a, b [3]float64, count int, r float64) {
	if count < 2 {
		return
	}
	for i := range count {
		t := float64(i) / float64(count-1)
		p := [3]float64{
			a[0] + (b[0]-a[0])*t,
			a[1] + (b[1]-a[1])*t,
			a[2] + (b[2]-a[2])*t,
		}
		dst.AddSphere(p, r, r, r, 4, 6)
	}
}

// armrAddTorchSconce adds a wrought-iron wall or post torch sconce with an emissive flame.
// Facing along +Z from the mount point.
func armrAddTorchSconce(bs *armrBuilderSet, mount [3]float64, scale float64) {
	x, y, z := mount[0], mount[1], mount[2]
	// Backplate and bracket arm.
	bs.iron.AddBox(x-0.045*scale, y-0.11*scale, z-0.015*scale, x+0.045*scale, y+0.11*scale, z+0.015*scale)
	bs.brass.AddSphere([3]float64{x, y + 0.08*scale, z + 0.018*scale}, 0.012*scale, 0.012*scale, 0.010*scale, 4, 6)
	bs.brass.AddSphere([3]float64{x, y - 0.08*scale, z + 0.018*scale}, 0.012*scale, 0.012*scale, 0.010*scale, 4, 6)
	bs.iron.AddCylinderBetween(
		[3]float64{x, y - 0.03*scale, z + 0.01*scale},
		[3]float64{x, y + 0.04*scale, z + 0.16*scale},
		0.016*scale, 0.014*scale, 8, true, true,
	)
	// Iron cresset ring & torch shaft.
	tx, ty, tz := x, y+0.04*scale, z+0.16*scale
	bs.iron.AddTorus([3]float64{tx, ty + 0.04*scale, tz}, 0.042*scale, 0.009*scale, 10, 6, 0, 0, 0)
	bs.oak.AddCylinder(tx, ty-0.14*scale, tz, 0.014*scale, 0.024*scale, 0.24*scale, 8, true, true)
	bs.iron.AddCylinder(tx, ty+0.09*scale, tz, 0.028*scale, 0.046*scale, 0.07*scale, 10, true, true)
	// Warm emissive flame teardrop.
	bs.flame.AddSphere([3]float64{tx, ty + 0.19*scale, tz}, 0.036*scale, 0.068*scale, 0.036*scale, 6, 8)
	bs.flame.AddCylinder(tx, ty+0.21*scale, tz, 0.028*scale, 0.004*scale, 0.075*scale, 8, false, true)
}

// armrAddBrazier adds a standing wrought-iron floor brazier with glowing embers and flame.
func armrAddBrazier(bs *armrBuilderSet, base [3]float64, scale float64) {
	x, y, z := base[0], base[1], base[2]
	h := 1.05 * scale
	// Three splayed wrought-iron legs.
	for i := range 3 {
		a := float64(i) * 2.0 * math.Pi / 3.0
		foot := [3]float64{x + math.Cos(a)*0.24*scale, y, z + math.Sin(a)*0.24*scale}
		top := [3]float64{x + math.Cos(a)*0.14*scale, y + h*0.86, z + math.Sin(a)*0.14*scale}
		bs.iron.AddCylinderBetween(foot, top, 0.018*scale, 0.015*scale, 8, true, true)
		bs.brass.AddSphere(foot, 0.022*scale, 0.018*scale, 0.022*scale, 4, 6)
	}
	// Mid-height iron brace ring.
	bs.iron.AddTorus([3]float64{x, y + h*0.42, z}, 0.17*scale, 0.012*scale, 14, 6, 0, 0, 0)
	// Shallow iron fire bowl with brass rim.
	bs.iron.AddCylinder(x, y+h*0.78, z, 0.12*scale, 0.24*scale, 0.16*scale, 14, true, true)
	bs.brass.AddTorus([3]float64{x, y + h*0.94, z}, 0.24*scale, 0.014*scale, 16, 6, 0, 0, 0)
	// Glowing ember bed and central flame tongue.
	bs.flame.AddSphere([3]float64{x, y + h*0.95, z}, 0.17*scale, 0.055*scale, 0.17*scale, 6, 10)
	bs.flame.AddSphere([3]float64{x, y + h*1.04, z}, 0.085*scale, 0.14*scale, 0.085*scale, 6, 8)
}

// armrAddHalberd adds a single medieval halberd polearm centered at (x, y0, z) with slight tilt.
func armrAddHalberd(bs *armrBuilderSet, x, y0, z, totalH, tiltZ float64) {
	shaftH := totalH * 0.78
	basePt := [3]float64{x, y0, z}
	topPt := [3]float64{x + math.Sin(tiltZ)*shaftH, y0 + math.Cos(tiltZ)*shaftH, z}
	// Oak polearm shaft.
	bs.oak.AddCylinderBetween(basePt, topPt, 0.018, 0.016, 10, true, true)
	// Brass butt shoe & leather hand grip.
	shoeTop := [3]float64{x + math.Sin(tiltZ)*0.10, y0 + math.Cos(tiltZ)*0.10, z}
	bs.brass.AddCylinderBetween(basePt, shoeTop, 0.021, 0.019, 10, true, true)
	gripA := [3]float64{x + math.Sin(tiltZ)*(shaftH*0.32), y0 + math.Cos(tiltZ)*(shaftH*0.32), z}
	gripB := [3]float64{x + math.Sin(tiltZ)*(shaftH*0.52), y0 + math.Cos(tiltZ)*(shaftH*0.52), z}
	bs.leather.AddCylinderBetween(gripA, gripB, 0.022, 0.022, 10, true, true)
	// Iron langet socket collar.
	sockA := [3]float64{x + math.Sin(tiltZ)*(shaftH-0.18), y0 + math.Cos(tiltZ)*(shaftH-0.18), z}
	sockB := [3]float64{x + math.Sin(tiltZ)*(shaftH+0.08), y0 + math.Cos(tiltZ)*(shaftH+0.08), z}
	bs.iron.AddCylinderBetween(sockA, sockB, 0.022, 0.020, 10, true, true)
	bs.brass.AddSphere(sockB, 0.024, 0.016, 0.024, 4, 8)

	// Top thrusting needle spike.
	spikeTip := [3]float64{x + math.Sin(tiltZ)*totalH, y0 + math.Cos(tiltZ)*totalH, z}
	bs.steel.AddCylinderBetween(sockB, spikeTip, 0.018, 0.002, 6, true, true)

	// Crescent axe blade (+X side) & rear fluke beak (-X side).
	headC := [3]float64{x + math.Sin(tiltZ)*(shaftH+0.02), y0 + math.Cos(tiltZ)*(shaftH+0.02), z}
	bs.steel.AddRotatedBox(
		armrVecAdd(headC, [3]float64{0.095, 0.01, 0}),
		[3]float64{0.16, 0.22, 0.014}, 0, 0, -tiltZ-0.08,
	)
	bs.steel.AddRotatedBox(
		armrVecAdd(headC, [3]float64{0.145, 0.09, 0}),
		[3]float64{0.08, 0.09, 0.010}, 0, 0, -tiltZ+0.32,
	)
	bs.steel.AddRotatedBox(
		armrVecAdd(headC, [3]float64{0.145, -0.07, 0}),
		[3]float64{0.08, 0.09, 0.010}, 0, 0, -tiltZ-0.38,
	)
	// Rear armor-piercing fluke.
	bs.steel.AddRotatedBox(
		armrVecAdd(headC, [3]float64{-0.085, 0.02, 0}),
		[3]float64{0.14, 0.048, 0.014}, 0, 0, -tiltZ+0.26,
	)
	// Velvet tassel beneath socket.
	bs.velvet.AddCylinder(sockA[0], sockA[1]-0.08, sockA[2], 0.026, 0.016, 0.08, 8, true, true)
}

// armrAddSwordHorizontal adds a detailed medieval sword resting horizontally along X.
func armrAddSwordHorizontal(bs *armrBuilderSet, center [3]float64, totalLen float64, gilded bool) {
	x, y, z := center[0], center[1], center[2]
	bladeLen := totalLen * 0.74
	gripLen := totalLen * 0.18
	guardX := x - totalLen*0.5 + gripLen + 0.06
	bladeEndX := guardX + bladeLen

	// Tapered double-edged blade with central fuller ridge.
	bs.steel.AddBox(guardX, y-0.026, z-0.007, guardX+bladeLen*0.82, y+0.026, z+0.007)
	bs.steel.AddBox(guardX+0.04, y-0.010, z-0.010, guardX+bladeLen*0.62, y+0.010, z+0.010)
	// Pointed blade tip.
	bs.steel.AddCylinderBetween(
		[3]float64{guardX + bladeLen*0.80, y, z},
		[3]float64{bladeEndX, y, z},
		0.024, 0.002, 6, true, true,
	)

	// Crossguard, leather grip, and faceted pommel.
	hiltDst := &bs.iron
	if gilded {
		hiltDst = &bs.brass
	}
	hiltDst.AddBox(guardX-0.018, y-0.125, z-0.016, guardX+0.018, y+0.125, z+0.016)
	hiltDst.AddSphere([3]float64{guardX, y + 0.13, z}, 0.018, 0.018, 0.018, 4, 6)
	hiltDst.AddSphere([3]float64{guardX, y - 0.13, z}, 0.018, 0.018, 0.018, 4, 6)

	bs.leather.AddCylinderBetween(
		[3]float64{guardX - 0.018, y, z},
		[3]float64{guardX - 0.018 - gripLen, y, z},
		0.018, 0.015, 10, true, true,
	)
	bs.brass.AddTorus([3]float64{guardX - 0.018 - gripLen*0.5, y, z}, 0.017, 0.004, 10, 5, 0, 0, math.Pi*0.5)

	pommelX := guardX - 0.018 - gripLen - 0.032
	hiltDst.AddSphere([3]float64{pommelX, y, z}, 0.032, 0.032, 0.024, 6, 8)
}

// armrAddHeaterShield adds a sculpted medieval heater shield facing +Z.
func armrAddHeaterShield(bs *armrBuilderSet, center [3]float64, sw, sh, thick float64, ornate bool) {
	cx, cy, cz := center[0], center[1], center[2]
	// Upper rectangular body + tapered lower heater point built from layered tiers.
	upperH := sh * 0.48
	lowerH := sh - upperH
	bs.steel.AddBox(cx-sw*0.50, cy+sh*0.5-upperH, cz-thick*0.5, cx+sw*0.50, cy+sh*0.5, cz+thick*0.5)
	bs.velvet.AddBox(cx-sw*0.44, cy+sh*0.5-upperH+0.02, cz+thick*0.35, cx+sw*0.44, cy+sh*0.5-0.03, cz+thick*0.62)

	steps := 5
	for i := range steps {
		t0 := float64(i) / float64(steps)
		t1 := float64(i+1) / float64(steps)
		yTop := cy + sh*0.5 - upperH - t0*lowerH
		yBot := cy + sh*0.5 - upperH - t1*lowerH
		wFrac := 1.0 - 0.88*math.Pow(0.5*(t0+t1), 1.35)
		hw := sw * 0.50 * wFrac
		bs.steel.AddBox(cx-hw, yBot, cz-thick*0.5, cx+hw, yTop, cz+thick*0.5)
		if hw > 0.05 {
			bs.velvet.AddBox(cx-hw*0.86, yBot+0.01, cz+thick*0.35, cx+hw*0.86, yTop, cz+thick*0.62)
		}
	}

	// Embossed heraldic cross or chevron & central shield boss.
	trimDst := &bs.iron
	if ornate {
		trimDst = &bs.brass
	}
	trimDst.AddBox(cx-0.028, cy-sh*0.36, cz+thick*0.55, cx+0.028, cy+sh*0.46, cz+thick*0.82)
	trimDst.AddBox(cx-sw*0.44, cy+sh*0.10, cz+thick*0.55, cx+sw*0.44, cy+sh*0.16, cz+thick*0.82)
	trimDst.AddSphere([3]float64{cx, cy + sh*0.13, cz + thick*0.85}, 0.062, 0.062, 0.038, 6, 10)
	// Rear leather grip straps.
	bs.leather.AddBox(cx-sw*0.26, cy+sh*0.04, cz-thick*0.95, cx+sw*0.26, cy+sh*0.10, cz-thick*0.50)
	bs.leather.AddBox(cx-sw*0.20, cy-sh*0.16, cz-thick*0.95, cx+sw*0.20, cy-sh*0.10, cz-thick*0.50)
}

// BuildArmory generates a deterministic procedural medieval royal armory prop asset
// aligned flush to y = 0 with clean UVs, outward unit normals, tangents, and
// multi-material PBR slots.
func BuildArmory(opts ArmoryOptions) (*scenemodel.Built, ArmoryReport, error) {
	norm, err := armrResolveOptions(opts)
	if err != nil {
		return nil, ArmoryReport{}, err
	}

	rng := armrNewRNG(norm.seed)
	var bs armrBuilderSet

	switch norm.preset {
	case ArmoryTypeHalberdRack:
		armrBuildHalberdRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ArmoryTypeArmorMannequin:
		armrBuildArmorMannequin(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ArmoryTypeShieldWall:
		armrBuildShieldWall(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ArmoryTypeCrossbowBench:
		armrBuildCrossbowBench(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ArmoryTypeSwordStand:
		armrBuildSwordStand(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ArmoryTypeBannerPole:
		armrBuildBannerPole(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ArmoryTypeMunitionsChest:
		armrBuildMunitionsChest(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ArmoryTypeRoyalArmory:
		armrBuildRoyalArmory(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := armrSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type armrSlot struct {
		name        string
		builder     *armrMeshBuilder
		color       math3d.Vec4
		roughness   float32
		metallic    float32
		emissive    math3d.Vec3
		doubleSided bool
	}

	slots := []armrSlot{
		{
			name:      "plate_steel",
			builder:   &bs.steel,
			color:     math3d.Vec4{X: pal.steelRGB[0], Y: pal.steelRGB[1], Z: pal.steelRGB[2], W: 1.0},
			roughness: pal.steelRough,
			metallic:  0.92,
		},
		{
			name:      "forged_iron",
			builder:   &bs.iron,
			color:     math3d.Vec4{X: pal.ironRGB[0], Y: pal.ironRGB[1], Z: pal.ironRGB[2], W: 1.0},
			roughness: pal.ironRough,
			metallic:  0.84,
		},
		{
			name:      "aged_oak",
			builder:   &bs.oak,
			color:     math3d.Vec4{X: pal.oakRGB[0], Y: pal.oakRGB[1], Z: pal.oakRGB[2], W: 1.0},
			roughness: 0.62,
			metallic:  0.02,
		},
		{
			name:      "gilded_brass",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: pal.brassRough,
			metallic:  0.90,
		},
		{
			name:        "heraldic_velvet",
			builder:     &bs.velvet,
			color:       math3d.Vec4{X: pal.velvetRGB[0], Y: pal.velvetRGB[1], Z: pal.velvetRGB[2], W: 1.0},
			roughness:   0.84,
			metallic:    0.02,
			doubleSided: true,
		},
		{
			name:      "saddle_leather",
			builder:   &bs.leather,
			color:     math3d.Vec4{X: pal.leatherRGB[0], Y: pal.leatherRGB[1], Z: pal.leatherRGB[2], W: 1.0},
			roughness: 0.66,
			metallic:  0.02,
		},
		{
			name:      "castle_limestone",
			builder:   &bs.stone,
			color:     math3d.Vec4{X: pal.stoneRGB[0], Y: pal.stoneRGB[1], Z: pal.stoneRGB[2], W: 1.0},
			roughness: 0.86,
			metallic:  0.02,
		},
		{
			name:      "chain_mail",
			builder:   &bs.mail,
			color:     math3d.Vec4{X: pal.mailRGB[0], Y: pal.mailRGB[1], Z: pal.mailRGB[2], W: 1.0},
			roughness: 0.48,
			metallic:  0.86,
		},
		{
			name:      "torch_flame",
			builder:   &bs.flame,
			color:     math3d.Vec4{X: pal.flameRGB[0], Y: pal.flameRGB[1], Z: pal.flameRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.flameRGB[0] * pal.flameGain,
				Y: pal.flameRGB[1] * pal.flameGain,
				Z: pal.flameRGB[2] * pal.flameGain,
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
			return nil, ArmoryReport{}, fmt.Errorf("scene: armory %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, ArmoryReport{}, fmt.Errorf("scene: armory %q produced no geometry", norm.preset)
	}

	nodeName := "armory_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, ArmoryReport{}, err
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

	report := ArmoryReport{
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
// 1. halberd-rack: Heavy oak & wrought-iron polearm rack holding five medieval
//    halberds with crescent axe heads, rear flukes, leather grips, and sconce.
// -----------------------------------------------------------------------------

func armrBuildHalberdRack(bs *armrBuilderSet, w, d, h float64, rng *armrRNG) {
	hw := w * 0.5
	hd := d * 0.5
	plinthH := 0.14

	// Cut limestone base plinth and heavy oak sole plates.
	bs.stone.AddBox(-hw, 0, -hd, hw, plinthH, hd)
	bs.oak.AddBox(-hw+0.08, plinthH, -hd+0.08, hw-0.08, plinthH+0.10, hd-0.08)

	// Lower notched butt trough for halberd shafts.
	troughY := plinthH + 0.10
	bs.oak.AddBox(-hw+0.18, troughY, -0.18, hw-0.18, troughY+0.12, -0.12)
	bs.oak.AddBox(-hw+0.18, troughY, 0.12, hw-0.18, troughY+0.12, 0.18)

	// Twin A-frame oak end standards with iron corner brackets and brass rivets.
	frameH := h * 0.68
	for _, side := range []float64{-1, 1} {
		px := side * (hw - 0.18)
		bs.oak.AddBox(px-0.07, troughY, -0.10, px+0.07, frameH, 0.10)
		// Front & rear angled buttress struts.
		bs.oak.AddCylinderBetween(
			[3]float64{px, troughY + 0.04, -hd + 0.14},
			[3]float64{px, frameH * 0.64, -0.06},
			0.045, 0.040, 8, true, true,
		)
		bs.oak.AddCylinderBetween(
			[3]float64{px, troughY + 0.04, hd - 0.14},
			[3]float64{px, frameH * 0.64, 0.06},
			0.045, 0.040, 8, true, true,
		)
		// Forged iron strap brackets & brass finials.
		bs.iron.AddBox(px-0.08, troughY+0.06, -0.12, px+0.08, troughY+0.16, 0.12)
		bs.iron.AddBox(px-0.08, frameH-0.18, -0.12, px+0.08, frameH-0.06, 0.12)
		bs.brass.AddSphere([3]float64{px, frameH + 0.06, 0}, 0.055, 0.065, 0.055, 6, 8)
		armrAddRivetRow(&bs.brass, [3]float64{px - 0.04, frameH - 0.12, 0.125}, [3]float64{px + 0.04, frameH - 0.12, 0.125}, 3, 0.011)
	}

	// Horizontal oak crossbeam and wrought-iron notched retention rail.
	bs.oak.AddBox(-hw+0.18, frameH-0.22, -0.07, hw-0.18, frameH-0.08, 0.07)
	bs.iron.AddBox(-hw+0.20, frameH-0.19, 0.07, hw-0.20, frameH-0.11, 0.14)
	bs.iron.AddBox(-hw+0.20, troughY+0.55, -0.05, hw-0.20, troughY+0.63, 0.05)

	// Five full-height medieval halberds with subtle seeded tilt variation.
	count := 5
	usableW := w - 0.68
	for i := range count {
		t := float64(i) / float64(count-1)
		hx := -usableW*0.5 + t*usableW
		tilt := rng.RangeF(-0.025, 0.025)
		hLen := h - troughY - rng.RangeF(0.0, 0.06)
		armrAddHalberd(bs, hx, troughY+0.02, 0.0, hLen, tilt)
		// Iron clasp loop around each shaft.
		bs.iron.AddTorus([3]float64{hx, frameH - 0.15, 0.02}, 0.032, 0.008, 10, 5, 0, 0, 0)
	}

	// Side-mounted wrought-iron torch sconce on the right standard.
	armrAddTorchSconce(bs, [3]float64{hw - 0.18, frameH - 0.42, 0.10}, 0.92)
}

// -----------------------------------------------------------------------------
// 2. armor-mannequin: Full articulated knight plate armor on a stepped limestone
//    and oak pedestal with heraldic drape, close-helm, pauldrons, and sconce.
// -----------------------------------------------------------------------------

func armrBuildArmorMannequin(bs *armrBuilderSet, w, d, h float64, rng *armrRNG) {
	hw := w * 0.5
	hd := d * 0.5
	baseH := 0.28

	// Stepped octagonal castle limestone pedestal with gilded brass edge ring.
	bs.stone.AddCylinder(0, 0, 0, min(hw, hd), min(hw, hd)*0.96, 0.14, 8, true, true)
	bs.stone.AddCylinder(0, 0.14, 0, min(hw, hd)*0.82, min(hw, hd)*0.78, 0.14, 8, true, true)
	bs.brass.AddTorus([3]float64{0, baseH, 0}, min(hw, hd)*0.78, 0.014, 16, 6, 0, 0, 0)
	// Velvet plinth carpet runner draped over front edge.
	bs.velvet.AddBox(-0.22, baseH, -0.26, 0.22, baseH+0.015, min(hw, hd)*0.80)
	bs.velvet.AddBox(-0.22, 0.08, min(hw, hd)*0.78, 0.22, baseH+0.015, min(hw, hd)*0.82)

	// Central oak T-post armor stand.
	bs.oak.AddCylinder(0, baseH, 0, 0.048, 0.042, h*0.64, 10, true, true)
	bs.oak.AddCylinderBetween([3]float64{-0.30, h * 0.72, 0}, [3]float64{0.30, h * 0.72, 0}, 0.032, 0.032, 8, true, true)

	// Sabatons, greaves, poleyns (knees), and cuisses (thighs).
	for _, side := range []float64{-1, 1} {
		lx := side * 0.13
		// Articulated sabaton foot.
		bs.steel.AddBox(lx-0.065, baseH+0.01, -0.07, lx+0.065, baseH+0.09, 0.15)
		bs.brass.AddBox(lx-0.068, baseH+0.02, 0.08, lx+0.068, baseH+0.05, 0.16)
		// Greave shin plate.
		bs.steel.AddCylinder(lx, baseH+0.09, 0.0, 0.058, 0.068, 0.36, 12, true, true)
		// Domed poleyn knee cop with brass ridge.
		bs.steel.AddSphere([3]float64{lx, baseH + 0.47, 0.02}, 0.076, 0.072, 0.078, 6, 10)
		bs.brass.AddTorus([3]float64{lx, baseH + 0.47, 0.01}, 0.072, 0.008, 12, 5, 0, 0, 0)
		// Cuisse thigh armor.
		bs.steel.AddCylinder(lx, baseH+0.50, 0.0, 0.072, 0.084, 0.34, 12, true, true)
	}

	// Chainmail skirt & layered faulds / tassets with leather belt.
	waistY := baseH + 0.84
	bs.mail.AddCylinder(0, waistY-0.16, 0, 0.23, 0.19, 0.24, 14, true, true)
	for i := range 3 {
		fy := waistY - 0.02 + float64(i)*0.055
		fr := 0.22 - float64(i)*0.012
		bs.steel.AddCylinder(0, fy, 0, fr+0.015, fr, 0.052, 14, true, true)
	}
	bs.leather.AddCylinder(0, waistY+0.12, 0, 0.205, 0.205, 0.055, 14, true, true)
	bs.brass.AddBox(-0.045, waistY+0.115, 0.195, 0.045, waistY+0.18, 0.225)

	// Sculpted cuirass (breastplate + backplate) with central keel ridge and gilded trim.
	chestY := waistY + 0.18
	bs.steel.AddLathe(0, chestY, 0, [][2]float64{
		{0.18, 0.00},
		{0.22, 0.12},
		{0.25, 0.26},
		{0.23, 0.38},
		{0.15, 0.46},
	}, 16)
	bs.brass.AddBox(-0.016, chestY+0.02, 0.21, 0.016, chestY+0.42, 0.265)
	bs.velvet.AddBox(-0.11, chestY+0.14, 0.225, 0.11, chestY+0.34, 0.255)
	bs.brass.AddBox(-0.022, chestY+0.16, 0.248, 0.022, chestY+0.32, 0.268)
	bs.brass.AddBox(-0.075, chestY+0.23, 0.248, 0.075, chestY+0.265, 0.268)

	// Layered pauldrons, rerebraces, couters, vambraces, and gauntlets.
	shY := chestY + 0.40
	for _, side := range []float64{-1, 1} {
		sx := side * 0.28
		bs.steel.AddSphere([3]float64{sx, shY, 0}, 0.125, 0.11, 0.115, 6, 10)
		bs.brass.AddTorus([3]float64{sx, shY - 0.03, 0}, 0.115, 0.010, 12, 5, 0, 0, side*0.35)
		// Upper arm + elbow + forearm.
		elbow := [3]float64{sx + side*0.04, shY - 0.28, 0.02}
		wrist := [3]float64{sx + side*0.02, shY - 0.54, 0.08}
		bs.steel.AddCylinderBetween([3]float64{sx, shY - 0.04, 0}, elbow, 0.068, 0.056, 10, true, true)
		bs.steel.AddSphere(elbow, 0.068, 0.064, 0.068, 6, 8)
		bs.steel.AddCylinderBetween(elbow, wrist, 0.055, 0.044, 10, true, true)
		// Flared steel gauntlet cuff & fist.
		bs.steel.AddSphere(armrVecAdd(wrist, [3]float64{0, -0.05, 0.02}), 0.050, 0.062, 0.046, 6, 8)
		bs.leather.AddCylinderBetween(
			armrVecAdd(wrist, [3]float64{0, 0.02, 0}),
			armrVecAdd(wrist, [3]float64{0, -0.02, 0}),
			0.048, 0.048, 8, true, true,
		)
	}

	// Gorget neck guard and visored close-helm with gilded comb & heraldic plume.
	neckY := chestY + 0.45
	bs.steel.AddCylinder(0, neckY, 0, 0.135, 0.105, 0.09, 14, true, true)
	bs.brass.AddTorus([3]float64{0, neckY + 0.01, 0}, 0.135, 0.010, 14, 5, 0, 0, 0)

	helmY := neckY + 0.20
	bs.steel.AddSphere([3]float64{0, helmY, 0}, 0.125, 0.155, 0.145, 8, 12)
	// Pointed visor beak & ocular slit.
	bs.steel.AddRotatedBox([3]float64{0, helmY - 0.01, 0.125}, [3]float64{0.15, 0.11, 0.09}, 0.14, 0, 0)
	bs.iron.AddBox(-0.072, helmY+0.025, 0.155, 0.072, helmY+0.042, 0.175)
	// Gilded crest ridge & crimson velvet plume.
	bs.brass.AddBox(-0.015, helmY+0.12, -0.11, 0.015, helmY+0.21, 0.11)
	plumeTilt := rng.RangeF(-0.08, 0.08)
	bs.velvet.AddRotatedBox([3]float64{plumeTilt * 0.2, helmY + 0.22, -0.08}, [3]float64{0.055, 0.14, 0.22}, -0.35, 0, plumeTilt)

	// Small iron candle/torch sconce mounted on the pedestal corner.
	armrAddTorchSconce(bs, [3]float64{hw * 0.62, baseH + 0.14, hd * 0.48}, 0.72)
}

// -----------------------------------------------------------------------------
// 3. shield-wall: Cut limestone armory wall bay displaying five heraldic shields,
//    crossed lances, oak mounting ledgers, and twin flaming wall torch sconces.
// -----------------------------------------------------------------------------

func armrBuildShieldWall(bs *armrBuilderSet, w, d, h float64, rng *armrRNG) {
	hw := w * 0.5
	hd := d * 0.5
	plinthH := 0.22
	wallZ := -hd + 0.18

	// Castle limestone base plinth and ashlar masonry wall backdrop.
	bs.stone.AddBox(-hw, 0, -hd, hw, plinthH, hd)
	bs.stone.AddBox(-hw+0.06, plinthH, -hd, hw-0.06, h-0.16, wallZ)
	// Flanking stone pilasters and molded stone cornice cap.
	bs.stone.AddBox(-hw, plinthH, -hd, -hw+0.26, h, wallZ+0.12)
	bs.stone.AddBox(hw-0.26, plinthH, -hd, hw, h, wallZ+0.12)
	bs.stone.AddBox(-hw-0.02, h-0.18, -hd-0.02, hw+0.02, h, wallZ+0.16)

	// Horizontal aged-oak mounting ledgers with forged-iron brackets.
	for _, ly := range []float64{h * 0.36, h * 0.68} {
		bs.oak.AddBox(-hw+0.26, ly-0.07, wallZ, hw-0.26, ly+0.07, wallZ+0.09)
		armrAddRivetRow(&bs.iron, [3]float64{-hw + 0.40, ly, wallZ + 0.095}, [3]float64{hw - 0.40, ly, wallZ + 0.095}, 6, 0.015)
	}

	// Crossed ceremonial lances behind the central heater shield.
	lanceZ := wallZ + 0.11
	bs.oak.AddCylinderBetween([3]float64{-0.72, plinthH + 0.20, lanceZ}, [3]float64{0.72, h - 0.28, lanceZ}, 0.018, 0.015, 8, true, true)
	bs.oak.AddCylinderBetween([3]float64{0.72, plinthH + 0.20, lanceZ}, [3]float64{-0.72, h - 0.28, lanceZ}, 0.018, 0.015, 8, true, true)
	bs.steel.AddCylinderBetween([3]float64{0.72, h - 0.28, lanceZ}, [3]float64{0.84, h - 0.12, lanceZ}, 0.022, 0.002, 6, true, true)
	bs.steel.AddCylinderBetween([3]float64{-0.72, h - 0.28, lanceZ}, [3]float64{-0.84, h - 0.12, lanceZ}, 0.022, 0.002, 6, true, true)

	// Central royal heater shield.
	shZ := wallZ + 0.18
	armrAddHeaterShield(bs, [3]float64{0, h * 0.56, shZ}, 0.66, 0.86, 0.065, true)

	// Flanking pair of knightly heater shields.
	for _, side := range []float64{-1, 1} {
		jx := rng.RangeF(-0.02, 0.02)
		armrAddHeaterShield(bs, [3]float64{side*0.78 + jx, h * 0.60, shZ - 0.02}, 0.48, 0.64, 0.055, false)
	}

	// Lower pair of round iron-rimmed bucklers with brass umbo bosses.
	for _, side := range []float64{-1, 1} {
		bx := side * 0.68
		by := h * 0.28
		bs.oak.AddCylinderBetween([3]float64{bx, by, shZ - 0.04}, [3]float64{bx, by, shZ + 0.01}, 0.23, 0.22, 16, true, true)
		bs.iron.AddTorus([3]float64{bx, by, shZ - 0.01}, 0.23, 0.018, 18, 6, math.Pi*0.5, 0, 0)
		bs.brass.AddSphere([3]float64{bx, by, shZ + 0.01}, 0.065, 0.065, 0.042, 6, 10)
	}

	// Twin flanking wrought-iron wall torch sconces mounted on the pilasters.
	armrAddTorchSconce(bs, [3]float64{-hw + 0.14, h * 0.64, wallZ + 0.12}, 0.96)
	armrAddTorchSconce(bs, [3]float64{hw - 0.14, h * 0.64, wallZ + 0.12}, 0.96)
}

// -----------------------------------------------------------------------------
// 4. crossbow-bench: Heavy oak armorer's workbench with twin steel-prod crossbows,
//    fletched bolt rack, leather quiver, armorer's tools, and bench oil lamp.
// -----------------------------------------------------------------------------

func armrBuildCrossbowBench(bs *armrBuilderSet, w, d, h float64, rng *armrRNG) {
	hw := w * 0.5
	hd := d * 0.5
	topY := h * 0.66
	slabT := 0.09

	// Four sturdy oak trestle legs, stretchers, and lower munitions shelf.
	legW := 0.095
	for _, sx := range []float64{-1, 1} {
		lx := sx * (hw - 0.12)
		for _, sz := range []float64{-1, 1} {
			lz := sz * (hd - 0.12)
			bs.oak.AddBox(lx-legW*0.5, 0, lz-legW*0.5, lx+legW*0.5, topY-slabT, lz+legW*0.5)
			bs.iron.AddBox(lx-legW*0.55, 0, lz-legW*0.55, lx+legW*0.55, 0.08, lz+legW*0.55)
		}
		// Side cross-stretcher.
		bs.oak.AddBox(lx-0.04, 0.22, -hd+0.12, lx+0.04, 0.30, hd-0.12)
	}
	// Long stretcher and lower timber shelf.
	bs.oak.AddBox(-hw+0.12, 0.24, -0.05, hw-0.12, 0.31, 0.05)
	bs.oak.AddBox(-hw+0.16, 0.28, -hd+0.16, hw-0.16, 0.33, hd-0.16)

	// Thick aged-oak benchtop with iron corner straps and brass rivets.
	bs.oak.AddBox(-hw, topY-slabT, -hd, hw, topY, hd)
	bs.iron.AddBox(-hw-0.01, topY-slabT, -hd-0.01, -hw+0.16, topY+0.005, hd+0.01)
	bs.iron.AddBox(hw-0.16, topY-slabT, -hd-0.01, hw+0.01, topY+0.005, hd+0.01)
	armrAddRivetRow(&bs.brass, [3]float64{-hw + 0.08, topY + 0.006, -hd + 0.08}, [3]float64{-hw + 0.08, topY + 0.006, hd - 0.08}, 5, 0.010)
	armrAddRivetRow(&bs.brass, [3]float64{hw - 0.08, topY + 0.006, -hd + 0.08}, [3]float64{hw - 0.08, topY + 0.006, hd - 0.08}, 5, 0.010)

	// Rear oak backboard & bolt-hanging rail.
	bs.oak.AddBox(-hw+0.06, topY, -hd+0.02, hw-0.06, h*0.92, -hd+0.08)
	bs.iron.AddBox(-hw+0.12, h*0.82, -hd+0.08, hw-0.12, h*0.86, -hd+0.13)

	// Helper to place one heavy steel-prod medieval crossbow on the bench.
	addCrossbow := func(cx, cz, yaw float64) {
		var cb armrBuilderSet
		// Carved oak tiller stock.
		cb.oak.AddBox(-0.42, 0.02, -0.032, 0.36, 0.085, 0.032)
		cb.brass.AddBox(-0.08, 0.075, -0.028, 0.02, 0.095, 0.028) // brass nut housing
		cb.iron.AddRotatedBox([3]float64{-0.18, 0.01, 0}, [3]float64{0.18, 0.018, 0.014}, 0, 0, -0.22)
		// Steel bow prod curved across Z.
		cb.steel.AddRotatedBox([3]float64{0.26, 0.055, 0.16}, [3]float64{0.038, 0.026, 0.34}, 0, 0.26, 0)
		cb.steel.AddRotatedBox([3]float64{0.26, 0.055, -0.16}, [3]float64{0.038, 0.026, 0.34}, 0, -0.26, 0)
		// Front iron foot stirrup & bowstring.
		cb.iron.AddTorus([3]float64{0.42, 0.055, 0}, 0.065, 0.010, 12, 5, 0, 0, 0)
		cb.leather.AddCylinderBetween([3]float64{0.21, 0.065, 0.32}, [3]float64{0.21, 0.065, -0.32}, 0.006, 0.006, 6, true, true)
		// Loaded steel-tipped crossbow bolt in the flight groove.
		cb.oak.AddCylinderBetween([3]float64{-0.04, 0.095, 0}, [3]float64{0.34, 0.095, 0}, 0.008, 0.007, 6, true, true)
		cb.steel.AddCylinderBetween([3]float64{0.34, 0.095, 0}, [3]float64{0.42, 0.095, 0}, 0.013, 0.002, 6, true, true)
		armrAppendSet(bs, &cb, [3]float64{cx, topY, cz}, 0, yaw, 0, 1.0)
	}

	addCrossbow(-0.36, 0.08, rng.RangeF(-0.08, 0.08))
	addCrossbow(0.32, -0.06, math.Pi+rng.RangeF(-0.10, 0.10))

	// Stitched leather bolt quiver & upright bundle of bolts on the left bench end.
	qx, qz := -hw+0.26, -hd+0.28
	bs.leather.AddCylinder(qx, topY, qz, 0.085, 0.105, 0.30, 12, true, true)
	bs.brass.AddTorus([3]float64{qx, topY + 0.28, qz}, 0.105, 0.009, 12, 5, 0, 0, 0)
	for i := range 6 {
		a := float64(i) * math.Pi / 3.0
		bx := qx + math.Cos(a)*0.045
		bz := qz + math.Sin(a)*0.045
		bs.oak.AddCylinder(bx, topY+0.12, bz, 0.007, 0.007, 0.30, 6, true, true)
		bs.velvet.AddBox(bx-0.015, topY+0.36, bz-0.003, bx+0.015, topY+0.42, bz+0.003)
	}

	// Armorer's hammer & spare coil of leather bowstring on the lower shelf.
	bs.oak.AddCylinderBetween([3]float64{-0.20, 0.35, 0.10}, [3]float64{0.16, 0.35, 0.18}, 0.016, 0.014, 8, true, true)
	bs.iron.AddBox(0.12, 0.33, 0.12, 0.22, 0.41, 0.24)
	bs.leather.AddTorus([3]float64{0.46, 0.36, 0.06}, 0.11, 0.022, 14, 6, 0, 0, 0)

	// Mounted iron bench sconce lantern at the right rear backboard.
	armrAddTorchSconce(bs, [3]float64{hw - 0.24, h * 0.78, -hd + 0.08}, 0.85)
}

// -----------------------------------------------------------------------------
// 5. sword-stand: Tiered royal oak and velvet-lined display rack holding four
//    horizontal medieval swords across graduated notched cradles.
// -----------------------------------------------------------------------------

func armrBuildSwordStand(bs *armrBuilderSet, w, d, h float64, rng *armrRNG) {
	hw := w * 0.5
	hd := d * 0.5
	baseH := 0.14

	// Stepped limestone base plinth & velvet display mat.
	bs.stone.AddBox(-hw, 0, -hd, hw, baseH, hd)
	bs.velvet.AddBox(-hw+0.12, baseH, -hd+0.12, hw-0.12, baseH+0.016, hd-0.12)

	// Twin sculpted oak uprights with wrought-iron scrolled feet and brass finials.
	upSpan := w * 0.34
	upH := h - 0.12
	for _, side := range []float64{-1, 1} {
		ux := side * upSpan
		bs.oak.AddBox(ux-0.055, baseH, -0.09, ux+0.055, upH, 0.09)
		bs.oak.AddBox(ux-0.065, baseH, -hd+0.10, ux+0.065, baseH+0.11, hd-0.10)
		// Forged-iron reinforcement straps & corner scrolls.
		bs.iron.AddBox(ux-0.062, baseH+0.10, -0.105, ux+0.062, baseH+0.18, 0.105)
		bs.iron.AddBox(ux-0.062, upH-0.16, -0.105, ux+0.062, upH-0.08, 0.105)
		bs.brass.AddSphere([3]float64{ux, upH + 0.055, 0}, 0.052, 0.062, 0.052, 6, 8)
	}

	// Lower oak tie-beam with heraldic velvet inlay & brass crest boss.
	bs.oak.AddBox(-upSpan, baseH+0.18, -0.05, upSpan, baseH+0.30, 0.05)
	bs.velvet.AddBox(-upSpan+0.08, baseH+0.20, 0.045, upSpan-0.08, baseH+0.28, 0.062)
	bs.brass.AddSphere([3]float64{0, baseH + 0.24, 0.062}, 0.036, 0.036, 0.022, 6, 8)

	// Four graduated horizontal swords on notched velvet-padded brass cradles.
	levels := []struct {
		yFrac  float64
		lenFac float64
		gilded bool
	}{
		{0.34, 0.92, false},
		{0.52, 0.86, true},
		{0.70, 0.80, false},
		{0.86, 0.74, true},
	}
	for _, lv := range levels {
		sy := baseH + (upH-baseH)*lv.yFrac
		sLen := w * lv.lenFac
		shift := rng.RangeF(-0.03, 0.03)
		// Cradle hooks protruding +Z from both uprights.
		for _, side := range []float64{-1, 1} {
			ux := side * upSpan
			bs.brass.AddBox(ux-0.024, sy-0.028, 0.09, ux+0.024, sy-0.008, 0.22)
			bs.brass.AddBox(ux-0.024, sy-0.028, 0.20, ux+0.024, sy+0.032, 0.225)
			bs.velvet.AddBox(ux-0.022, sy-0.010, 0.10, ux+0.022, sy+0.002, 0.20)
		}
		armrAddSwordHorizontal(bs, [3]float64{shift, sy + 0.024, 0.155}, sLen, lv.gilded)
	}

	// Small wrought-iron torch sconce mounted on the right upright rear.
	armrAddTorchSconce(bs, [3]float64{upSpan, upH - 0.34, 0.09}, 0.78)
}

// -----------------------------------------------------------------------------
// 6. banner-pole: Tall royal heraldic standard on a limestone & iron cruciform
//    base with gilded spear finial, crossbar, draped velvet banner, and cresset.
// -----------------------------------------------------------------------------

func armrBuildBannerPole(bs *armrBuilderSet, w, d, h float64, rng *armrRNG) {
	hw := w * 0.5
	hd := d * 0.5
	baseR := min(hw, hd) * 0.72

	// Heavy stepped limestone & forged-iron cruciform pedestal base.
	bs.stone.AddCylinder(0, 0, 0, baseR, baseR*0.92, 0.16, 8, true, true)
	bs.iron.AddBox(-baseR*0.90, 0.16, -0.07, baseR*0.90, 0.24, 0.07)
	bs.iron.AddBox(-0.07, 0.16, -baseR*0.90, 0.07, 0.24, baseR*0.90)
	bs.iron.AddCylinder(0, 0.16, 0, 0.12, 0.075, 0.32, 10, true, true)
	bs.brass.AddTorus([3]float64{0, 0.46, 0}, 0.082, 0.014, 12, 6, 0, 0, 0)

	// Tall oak standard pole with spaced gilded brass bands.
	poleTop := h - 0.30
	bs.oak.AddCylinder(0, 0.44, 0, 0.036, 0.028, poleTop-0.44, 12, true, true)
	for _, yFrac := range []float64{0.34, 0.58, 0.80} {
		bs.brass.AddTorus([3]float64{0, h * yFrac, 0}, 0.036, 0.010, 12, 6, 0, 0, 0)
	}

	// Gilded spearhead finial at the top of the pole.
	bs.brass.AddSphere([3]float64{0, poleTop, 0}, 0.052, 0.052, 0.052, 6, 8)
	bs.steel.AddCylinder(0, poleTop+0.03, 0, 0.036, 0.002, 0.27, 6, true, true)

	// Horizontal gilded crossbar with acorn end-caps.
	barY := poleTop - 0.16
	barHalf := hw * 0.88
	bs.brass.AddCylinderBetween([3]float64{-barHalf, barY, 0.04}, [3]float64{barHalf, barY, 0.04}, 0.020, 0.020, 10, true, true)
	bs.brass.AddSphere([3]float64{-barHalf - 0.03, barY, 0.04}, 0.036, 0.030, 0.030, 6, 8)
	bs.brass.AddSphere([3]float64{barHalf + 0.03, barY, 0.04}, 0.036, 0.030, 0.030, 6, 8)

	// Draped heraldic velvet banner with subtle seeded cloth ripple and swallowtail hem.
	bannerW := barHalf * 1.72
	bannerH := h * 0.58
	rows := 10
	cols := 6
	phase := rng.RangeF(0, math.Pi*2.0)
	for r := range rows {
		v0 := float64(r) / float64(rows)
		v1 := float64(r+1) / float64(rows)
		y0 := barY - v0*bannerH
		y1 := barY - v1*bannerH
		for c := range cols {
			u0 := float64(c) / float64(cols)
			u1 := float64(c+1) / float64(cols)
			x0 := -bannerW*0.5 + u0*bannerW
			x1 := -bannerW*0.5 + u1*bannerW
			// Swallowtail cutout at the bottom two rows near center.
			if r >= rows-2 && c >= 2 && c <= 3 {
				continue
			}
			zAt := func(u, v float64) float64 {
				return 0.045 + 0.032*v*math.Sin(u*math.Pi*2.0+v*2.6+phase)
			}
			p0 := [3]float64{x0, y1, zAt(u0, v1)}
			p1 := [3]float64{x1, y1, zAt(u1, v1)}
			p2 := [3]float64{x1, y0, zAt(u1, v0)}
			p3 := [3]float64{x0, y0, zAt(u0, v0)}
			e1 := armrVecSub(p1, p0)
			e2 := armrVecSub(p3, p0)
			n := armrVecNorm(armrVecCross(e1, e2))
			bs.velvet.AddQuad(p0, p1, p2, p3, n, (u1-u0)*bannerW, (v1-v0)*bannerH)
		}
	}

	// Gilded heraldic border strips and central cross emblem on banner face.
	bs.brass.AddBox(-bannerW*0.50, barY-bannerH*0.80, 0.055, -bannerW*0.46, barY-0.02, 0.072)
	bs.brass.AddBox(bannerW*0.46, barY-bannerH*0.80, 0.055, bannerW*0.50, barY-0.02, 0.072)
	bs.brass.AddBox(-0.035, barY-bannerH*0.56, 0.068, 0.035, barY-bannerH*0.16, 0.088)
	bs.brass.AddBox(-bannerW*0.28, barY-bannerH*0.36, 0.068, bannerW*0.28, barY-bannerH*0.30, 0.088)

	// Mid-pole iron cresset torch sconce projecting toward +Z.
	armrAddTorchSconce(bs, [3]float64{0, h * 0.40, 0.04}, 0.88)
}

// -----------------------------------------------------------------------------
// 7. munitions-chest: Heavy iron-bound royal oak armory chest with cambered lid,
//    brass rivets, forged hasp, lifting rings, interior tray, and oil lamp.
// -----------------------------------------------------------------------------

func armrBuildMunitionsChest(bs *armrBuilderSet, w, d, h float64, rng *armrRNG) {
	hw := w * 0.5
	hd := d * 0.5
	skidH := 0.09
	bodyTop := h * 0.64

	// Twin oak sled runners with iron floor shoes.
	for _, sx := range []float64{-1, 1} {
		rx := sx * (hw - 0.14)
		bs.oak.AddBox(rx-0.06, 0, -hd+0.04, rx+0.06, skidH, hd-0.04)
		bs.iron.AddBox(rx-0.065, 0, -hd+0.03, rx+0.065, 0.025, hd-0.03)
	}

	// Main oak chest body walls & recessed interior velvet lining.
	wallT := 0.07
	bs.oak.AddBox(-hw, skidH, -hd, hw, bodyTop, hd)
	bs.velvet.AddBox(-hw+wallT, bodyTop-0.04, -hd+wallT, hw-wallT, bodyTop+0.01, hd-wallT)

	// Three forged-iron vertical reinforcing straps wrapping the chest body.
	for _, sx := range []float64{-hw + 0.16, 0, hw - 0.16} {
		bs.iron.AddBox(sx-0.04, skidH, -hd-0.014, sx+0.04, bodyTop+0.01, hd+0.014)
		armrAddRivetRow(&bs.brass, [3]float64{sx, skidH + 0.08, hd + 0.018}, [3]float64{sx, bodyTop - 0.06, hd + 0.018}, 4, 0.012)
	}
	// Perimeter iron rim band & heavy front lock escutcheon / hasp.
	bs.iron.AddBox(-hw-0.015, bodyTop-0.07, -hd-0.015, hw+0.015, bodyTop+0.01, hd+0.015)
	bs.brass.AddBox(-0.09, bodyTop-0.18, hd+0.012, 0.09, bodyTop-0.02, hd+0.038)
	bs.iron.AddBox(-0.032, bodyTop-0.14, hd+0.032, 0.032, bodyTop+0.03, hd+0.056)

	// Side forged-iron carrying rings.
	for _, side := range []float64{-1, 1} {
		bs.iron.AddTorus([3]float64{side * (hw + 0.035), skidH + (bodyTop-skidH)*0.55, 0}, 0.075, 0.014, 12, 6, 0, 0, math.Pi*0.5)
	}

	// Cambered arched oak lid built from stepped barrel staves & iron straps,
	// resting slightly ajar to display interior munitions.
	lidOpen := rng.RangeF(0.18, 0.28)
	var lid armrBuilderSet
	lidH := h - bodyTop
	segs := 7
	for i := range segs {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		zPos := -math.Cos(am) * (hd - 0.02)
		yPos := math.Sin(am) * (lidH * 0.78)
		staveW := (d / float64(segs)) * 1.15
		lid.oak.AddRotatedBox([3]float64{0, yPos, zPos}, [3]float64{w, 0.055, staveW}, am-math.Pi*0.5, 0, 0)
		for _, sx := range []float64{-hw + 0.16, 0, hw - 0.16} {
			lid.iron.AddRotatedBox([3]float64{sx, yPos + 0.01, zPos}, [3]float64{0.085, 0.062, staveW}, am-math.Pi*0.5, 0, 0)
		}
	}
	// Solid arched oak lid end caps.
	for _, side := range []float64{-1, 1} {
		lid.oak.AddBox(side*(hw-0.05)-0.03, 0, -hd+0.04, side*(hw-0.05)+0.03, lidH*0.72, hd-0.04)
	}
	// Pivot lid around the rear hinge edge (z = -hd).
	armrAppendSet(bs, &lid, [3]float64{0, bodyTop, -hd + hd*math.Cos(lidOpen)}, -lidOpen, 0, 0, 1.0)

	// Interior munitions tray: neatly stacked steel-tipped bolts & leather baldric roll.
	for i := range 5 {
		bz := -0.18 + float64(i)*0.09
		bs.oak.AddCylinderBetween([3]float64{-hw + 0.24, bodyTop + 0.02, bz}, [3]float64{0.18, bodyTop + 0.02, bz}, 0.010, 0.010, 6, true, true)
		bs.steel.AddCylinderBetween([3]float64{0.18, bodyTop + 0.02, bz}, [3]float64{0.28, bodyTop + 0.02, bz}, 0.015, 0.002, 6, true, true)
	}
	bs.leather.AddCylinder(hw-0.28, bodyTop, 0.0, 0.09, 0.09, 0.14, 12, true, true)

	// Small wrought-iron inspection oil lamp / candle sconce mounted at the right front corner.
	armrAddTorchSconce(bs, [3]float64{hw - 0.16, bodyTop - 0.18, hd + 0.02}, 0.72)
}

// -----------------------------------------------------------------------------
// 8. royal-armory: Complete composed medieval royal armory hall bay with stone
//    flagstone floor, Gothic wall arch, weapon racks, armor stand, shield wall,
//    crossbow bench, munitions chest, heraldic banners, and flaming braziers.
// -----------------------------------------------------------------------------

func armrBuildRoyalArmory(bs *armrBuilderSet, w, d, h float64, rng *armrRNG) {
	hw := w * 0.5
	hd := d * 0.5
	floorH := 0.18

	// Cut castle limestone flagstone floor deck with perimeter stone plinth curb.
	bs.stone.AddBox(-hw, 0, -hd, hw, floorH, hd)
	// Crimson royal heraldic runner carpet down the central aisle.
	bs.velvet.AddBox(-1.10, floorH, -hd+0.55, 1.10, floorH+0.018, hd-0.25)
	bs.brass.AddBox(-1.14, floorH, -hd+0.55, -1.10, floorH+0.022, hd-0.25)
	bs.brass.AddBox(1.10, floorH, -hd+0.55, 1.14, floorH+0.022, hd-0.25)

	// Rear masonry wall with Gothic stone pilasters, cornice, and overhead oak beams.
	wallT := 0.34
	bs.stone.AddBox(-hw, floorH, -hd, hw, h, -hd+wallT)
	for _, px := range []float64{-hw + 0.28, -1.75, 1.75, hw - 0.28} {
		bs.stone.AddBox(px-0.22, floorH, -hd+wallT, px+0.22, h-0.20, -hd+wallT+0.28)
		bs.stone.AddBox(px-0.28, h-0.36, -hd+wallT, px+0.28, h-0.16, -hd+wallT+0.36)
	}
	// Heavy aged-oak ceiling tie-beams spanning the armory hall.
	bs.oak.AddBox(-hw, h-0.32, -hd+wallT, hw, h-0.06, -hd+wallT+0.34)
	for _, sx := range []float64{-hw + 0.28, hw - 0.28} {
		bs.oak.AddBox(sx-0.14, h-0.32, -hd+wallT, sx+0.14, h-0.06, hd-0.20)
		// Rear-to-front stone side wall wainscot pillars.
		bs.stone.AddBox(sx-0.22, floorH, hd-0.56, sx+0.22, h-0.28, hd-0.12)
	}

	// 1. Center rear shield wall display bay.
	var sw armrBuilderSet
	armrBuildShieldWall(&sw, 2.80, 0.65, 2.40, rng)
	armrAppendSet(bs, &sw, [3]float64{0, floorH, -hd + wallT + 0.22}, 0, 0, 0, 1.0)

	// 2. Twin royal heraldic banner poles flanking the shield wall.
	for _, side := range []float64{-1, 1} {
		var bp armrBuilderSet
		armrBuildBannerPole(&bp, 1.25, 0.95, 3.10, rng)
		armrAppendSet(bs, &bp, [3]float64{side * 2.25, floorH, -hd + wallT + 0.72}, 0, 0, 0, 0.92)
	}

	// 3. Full plate armor mannequin on a raised center-left limestone dais.
	bs.stone.AddBox(-2.15, floorH, -0.85, -0.75, floorH+0.16, 0.55)
	var am armrBuilderSet
	armrBuildArmorMannequin(&am, 1.10, 0.90, 2.15, rng)
	armrAppendSet(bs, &am, [3]float64{-1.45, floorH + 0.16, -0.15}, 0, 0.28, 0, 1.0)

	// 4. Halberd polearm rack along the left bay.
	var hr armrBuilderSet
	armrBuildHalberdRack(&hr, 2.20, 0.92, 2.55, rng)
	armrAppendSet(bs, &hr, [3]float64{-hw + 0.85, floorH, 0.55}, 0, math.Pi*0.5, 0, 0.96)

	// 5. Tiered sword display stand on the right mid-bay.
	var ss armrBuilderSet
	armrBuildSwordStand(&ss, 1.75, 0.78, 1.55, rng)
	armrAppendSet(bs, &ss, [3]float64{hw - 1.15, floorH, -0.45}, 0, -math.Pi*0.35, 0, 0.96)

	// 6. Armorer's crossbow workbench in the right foreground.
	var cb armrBuilderSet
	armrBuildCrossbowBench(&cb, 2.10, 1.05, 1.35, rng)
	armrAppendSet(bs, &cb, [3]float64{1.95, floorH, 1.55}, 0, -0.22, 0, 0.94)

	// 7. Iron-bound munitions chest in the left foreground.
	var mc armrBuilderSet
	armrBuildMunitionsChest(&mc, 1.45, 0.88, 1.08, rng)
	armrAppendSet(bs, &mc, [3]float64{-1.85, floorH, 1.85}, 0, 0.34, 0, 0.94)

	// 8. Twin standing wrought-iron floor braziers flanking the hall entrance.
	armrAddBrazier(bs, [3]float64{-1.45, floorH, hd - 0.65}, 1.0)
	armrAddBrazier(bs, [3]float64{1.45, floorH, hd - 0.65}, 1.0)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with castle armory lighting
// -----------------------------------------------------------------------------

// BuildArmorySceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// armory prop GLB asset under style-matched atmospheric lighting.
func BuildArmorySceneDoc(glbRelPath string, report ArmoryReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.8, radius*2.45)

	az := 0.48
	el := 0.22
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.15, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := armrLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := armrResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = armrResolveStyle(DefaultArmoryStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.05)
	fogMaxOp := float32(0.32)

	modelID := "armory_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    armrRoundF32(camX),
			Y:    armrRoundF32(camY),
			PosZ: armrRoundF32(camZ),
			RotX: armrRoundF32(camPitch),
			RotY: armrRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "armory_key",
			Name: "Armory Key Light",
			X:    armrRoundF32(cx - dist*0.56),
			Y:    armrRoundF32(cy + dist*1.08),
			PosZ: armrRoundF32(cz + dist*0.62),
			RotX: -0.62,
			RotY: -0.54,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "armory_fill",
			Name: "Armory Torch Fill",
			X:    armrRoundF32(cx + spanX*0.72),
			Y:    armrRoundF32(max(1.8, spanY*0.82)),
			PosZ: armrRoundF32(cz + spanZ*0.55),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     armrRoundF32(max(14.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Armory " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Armory - " + report.Type,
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
				HeightFalloff: 0.12,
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

// BuildArmorySceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated armory asset.
func BuildArmorySceneYAML(glbRelPath string, report ArmoryReport) ([]byte, error) {
	doc := BuildArmorySceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate armory scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode armory scene: %w", err)
	}
	return raw, nil
}

func armrLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(armrClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func armrRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
