package scenelighting

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural medieval cloister, cathedral, and monastery presets for BuildMonastery.
const (
	MonasteryTypeCloisterArch      = "cloister-arch"
	MonasteryTypeStainedWindow     = "stained-window"
	MonasteryTypePipeOrgan         = "pipe-organ"
	MonasteryTypePewRow            = "pew-row"
	MonasteryTypeBellTower         = "bell-tower"
	MonasteryTypeAltarShrine       = "altar-shrine"
	MonasteryTypeScriptoriumDesk   = "scriptorium-desk"
	MonasteryTypeCloisterCourtyard = "cloister-courtyard"
)

// Supported visual styles for procedural monastery and cathedral assets.
const (
	MonasteryStyleGothicLimestone = "gothic-limestone"
	MonasteryStyleAbbeySandstone  = "abbey-sandstone"
	MonasteryStyleCandlelitCrypt  = "candlelit-crypt"
	MonasteryStyleRuinedMoss      = "ruined-moss"
)

// Defaults for procedural monastery generation.
const (
	DefaultMonasteryType  = MonasteryTypeCloisterArch
	DefaultMonasteryStyle = MonasteryStyleGothicLimestone
	DefaultMonasterySeed  = int64(1)
)

// MonasteryTypes returns all 8 supported monastery presets in canonical order.
func MonasteryTypes() []string {
	return []string{
		MonasteryTypeCloisterArch,
		MonasteryTypeStainedWindow,
		MonasteryTypePipeOrgan,
		MonasteryTypePewRow,
		MonasteryTypeBellTower,
		MonasteryTypeAltarShrine,
		MonasteryTypeScriptoriumDesk,
		MonasteryTypeCloisterCourtyard,
	}
}

// MonasteryStyles returns all 4 supported monastery visual styles in canonical order.
func MonasteryStyles() []string {
	return []string{
		MonasteryStyleGothicLimestone,
		MonasteryStyleAbbeySandstone,
		MonasteryStyleCandlelitCrypt,
		MonasteryStyleRuinedMoss,
	}
}

// MonasteryOptions configures procedural medieval cloister, cathedral, and monastery prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, UVs, outward unit
// normals, tangents, and distinct PBR materials.
type MonasteryOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// MonasteryReport summarizes a generated procedural monastery asset.
type MonasteryReport struct {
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
	HasEmissive bool           `json:"hasEmissive"`
}

type mnstDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func mnstDefaultDims(preset string) (mnstDefaults, bool) {
	switch preset {
	case MonasteryTypeCloisterArch:
		return mnstDefaults{Width: 3.60, Depth: 1.20, Height: 4.40}, true
	case MonasteryTypeStainedWindow:
		return mnstDefaults{Width: 2.40, Depth: 0.65, Height: 4.60}, true
	case MonasteryTypePipeOrgan:
		return mnstDefaults{Width: 4.40, Depth: 2.10, Height: 5.60}, true
	case MonasteryTypePewRow:
		return mnstDefaults{Width: 3.20, Depth: 1.80, Height: 1.15}, true
	case MonasteryTypeBellTower:
		return mnstDefaults{Width: 3.80, Depth: 3.80, Height: 10.20}, true
	case MonasteryTypeAltarShrine:
		return mnstDefaults{Width: 3.40, Depth: 2.20, Height: 2.85}, true
	case MonasteryTypeScriptoriumDesk:
		return mnstDefaults{Width: 1.50, Depth: 1.35, Height: 1.45}, true
	case MonasteryTypeCloisterCourtyard:
		return mnstDefaults{Width: 13.60, Depth: 13.60, Height: 10.20}, true
	default:
		return mnstDefaults{}, false
	}
}

type mnstStylePalette struct {
	dressedStone     math3d.Vec4
	carvedTrim       math3d.Vec4
	mossAccent       math3d.Vec4
	darkOak          math3d.Vec4
	slateRoof        math3d.Vec4
	castBronze       math3d.Vec4
	gildedGold       math3d.Vec4
	organTin         math3d.Vec4
	altarCloth       math3d.Vec4
	stainedRubyBase  math3d.Vec4
	stainedRubyEmit  math3d.Vec3
	stainedSapphBase math3d.Vec4
	stainedSapphEmit math3d.Vec3
	candleFlameBase  math3d.Vec4
	candleFlameEmit  math3d.Vec3
	skyZenith        string
	skyHorizon       string
	skyGround        string
	ambientHex       string
	fogHex           string
	keyHex           string
	rimHex           string
	pointHex         string
	ambInt           float32
	iblInt           float32
	keyInt           float32
	rimInt           float32
	pointInt         float32
	fogDensity       float32
	exposure         float32
}

func mnstResolveStyle(style string) (string, mnstStylePalette, error) {
	s := strings.ToLower(strings.TrimSpace(style))
	if s == "" {
		s = DefaultMonasteryStyle
	}
	switch s {
	case MonasteryStyleGothicLimestone:
		return s, mnstStylePalette{
			dressedStone:     math3d.Vec4{X: 0.68, Y: 0.66, Z: 0.61, W: 1.0},
			carvedTrim:       math3d.Vec4{X: 0.79, Y: 0.76, Z: 0.70, W: 1.0},
			mossAccent:       math3d.Vec4{X: 0.25, Y: 0.36, Z: 0.20, W: 1.0},
			darkOak:          math3d.Vec4{X: 0.25, Y: 0.16, Z: 0.10, W: 1.0},
			slateRoof:        math3d.Vec4{X: 0.22, Y: 0.25, Z: 0.30, W: 1.0},
			castBronze:       math3d.Vec4{X: 0.48, Y: 0.37, Z: 0.22, W: 1.0},
			gildedGold:       math3d.Vec4{X: 0.90, Y: 0.73, Z: 0.26, W: 1.0},
			organTin:         math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.83, W: 1.0},
			altarCloth:       math3d.Vec4{X: 0.91, Y: 0.87, Z: 0.79, W: 1.0},
			stainedRubyBase:  math3d.Vec4{X: 0.82, Y: 0.14, Z: 0.18, W: 1.0},
			stainedRubyEmit:  math3d.Vec3{X: 2.35, Y: 0.42, Z: 0.48},
			stainedSapphBase: math3d.Vec4{X: 0.14, Y: 0.36, Z: 0.82, W: 1.0},
			stainedSapphEmit: math3d.Vec3{X: 0.42, Y: 1.05, Z: 2.45},
			candleFlameBase:  math3d.Vec4{X: 1.00, Y: 0.90, Z: 0.62, W: 1.0},
			candleFlameEmit:  math3d.Vec3{X: 3.40, Y: 2.20, Z: 0.75},
			skyZenith:        "#2d4468",
			skyHorizon:       "#b6c2d2",
			skyGround:        "#3d3a34",
			ambientHex:       "#9ba4b2",
			fogHex:           "#8d97a6",
			keyHex:           "#fff1d8",
			rimHex:           "#a6c2e8",
			pointHex:         "#ffbe68",
			ambInt:           0.44,
			iblInt:           0.50,
			keyInt:           2.25,
			rimInt:           0.72,
			pointInt:         2.30,
			fogDensity:       0.008,
			exposure:         1.02,
		}, nil
	case MonasteryStyleAbbeySandstone:
		return s, mnstStylePalette{
			dressedStone:     math3d.Vec4{X: 0.74, Y: 0.61, Z: 0.45, W: 1.0},
			carvedTrim:       math3d.Vec4{X: 0.84, Y: 0.73, Z: 0.56, W: 1.0},
			mossAccent:       math3d.Vec4{X: 0.34, Y: 0.40, Z: 0.22, W: 1.0},
			darkOak:          math3d.Vec4{X: 0.34, Y: 0.21, Z: 0.12, W: 1.0},
			slateRoof:        math3d.Vec4{X: 0.50, Y: 0.27, Z: 0.20, W: 1.0},
			castBronze:       math3d.Vec4{X: 0.56, Y: 0.42, Z: 0.24, W: 1.0},
			gildedGold:       math3d.Vec4{X: 0.94, Y: 0.76, Z: 0.28, W: 1.0},
			organTin:         math3d.Vec4{X: 0.82, Y: 0.79, Z: 0.73, W: 1.0},
			altarCloth:       math3d.Vec4{X: 0.94, Y: 0.88, Z: 0.76, W: 1.0},
			stainedRubyBase:  math3d.Vec4{X: 0.88, Y: 0.44, Z: 0.12, W: 1.0},
			stainedRubyEmit:  math3d.Vec3{X: 2.55, Y: 1.25, Z: 0.32},
			stainedSapphBase: math3d.Vec4{X: 0.14, Y: 0.56, Z: 0.42, W: 1.0},
			stainedSapphEmit: math3d.Vec3{X: 0.36, Y: 1.65, Z: 1.18},
			candleFlameBase:  math3d.Vec4{X: 1.00, Y: 0.92, Z: 0.68, W: 1.0},
			candleFlameEmit:  math3d.Vec3{X: 3.60, Y: 2.45, Z: 0.88},
			skyZenith:        "#2c4c7a",
			skyHorizon:       "#e2ba86",
			skyGround:        "#4d3c2b",
			ambientHex:       "#b59b7c",
			fogHex:           "#b89c78",
			keyHex:           "#ffe2b2",
			rimHex:           "#ffd090",
			pointHex:         "#ffc66e",
			ambInt:           0.46,
			iblInt:           0.52,
			keyInt:           2.45,
			rimInt:           0.76,
			pointInt:         2.45,
			fogDensity:       0.007,
			exposure:         1.04,
		}, nil
	case MonasteryStyleCandlelitCrypt:
		return s, mnstStylePalette{
			dressedStone:     math3d.Vec4{X: 0.28, Y: 0.28, Z: 0.31, W: 1.0},
			carvedTrim:       math3d.Vec4{X: 0.39, Y: 0.38, Z: 0.41, W: 1.0},
			mossAccent:       math3d.Vec4{X: 0.16, Y: 0.22, Z: 0.18, W: 1.0},
			darkOak:          math3d.Vec4{X: 0.15, Y: 0.10, Z: 0.08, W: 1.0},
			slateRoof:        math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.19, W: 1.0},
			castBronze:       math3d.Vec4{X: 0.38, Y: 0.29, Z: 0.18, W: 1.0},
			gildedGold:       math3d.Vec4{X: 0.82, Y: 0.62, Z: 0.22, W: 1.0},
			organTin:         math3d.Vec4{X: 0.62, Y: 0.64, Z: 0.69, W: 1.0},
			altarCloth:       math3d.Vec4{X: 0.52, Y: 0.14, Z: 0.16, W: 1.0},
			stainedRubyBase:  math3d.Vec4{X: 0.78, Y: 0.10, Z: 0.24, W: 1.0},
			stainedRubyEmit:  math3d.Vec3{X: 2.75, Y: 0.32, Z: 0.82},
			stainedSapphBase: math3d.Vec4{X: 0.34, Y: 0.16, Z: 0.76, W: 1.0},
			stainedSapphEmit: math3d.Vec3{X: 1.10, Y: 0.48, Z: 2.60},
			candleFlameBase:  math3d.Vec4{X: 1.00, Y: 0.84, Z: 0.48, W: 1.0},
			candleFlameEmit:  math3d.Vec3{X: 4.10, Y: 2.35, Z: 0.65},
			skyZenith:        "#080b18",
			skyHorizon:       "#1e2238",
			skyGround:        "#101016",
			ambientHex:       "#4c506c",
			fogHex:           "#181b2c",
			keyHex:           "#9db0d8",
			rimHex:           "#8872b8",
			pointHex:         "#ff9c3c",
			ambInt:           0.24,
			iblInt:           0.28,
			keyInt:           1.40,
			rimInt:           0.68,
			pointInt:         3.35,
			fogDensity:       0.017,
			exposure:         1.08,
		}, nil
	case MonasteryStyleRuinedMoss:
		return s, mnstStylePalette{
			dressedStone:     math3d.Vec4{X: 0.49, Y: 0.51, Z: 0.46, W: 1.0},
			carvedTrim:       math3d.Vec4{X: 0.58, Y: 0.60, Z: 0.54, W: 1.0},
			mossAccent:       math3d.Vec4{X: 0.22, Y: 0.40, Z: 0.18, W: 1.0},
			darkOak:          math3d.Vec4{X: 0.22, Y: 0.19, Z: 0.14, W: 1.0},
			slateRoof:        math3d.Vec4{X: 0.24, Y: 0.29, Z: 0.27, W: 1.0},
			castBronze:       math3d.Vec4{X: 0.30, Y: 0.44, Z: 0.36, W: 1.0},
			gildedGold:       math3d.Vec4{X: 0.66, Y: 0.56, Z: 0.28, W: 1.0},
			organTin:         math3d.Vec4{X: 0.64, Y: 0.67, Z: 0.65, W: 1.0},
			altarCloth:       math3d.Vec4{X: 0.72, Y: 0.70, Z: 0.62, W: 1.0},
			stainedRubyBase:  math3d.Vec4{X: 0.74, Y: 0.58, Z: 0.20, W: 1.0},
			stainedRubyEmit:  math3d.Vec3{X: 1.85, Y: 1.45, Z: 0.48},
			stainedSapphBase: math3d.Vec4{X: 0.22, Y: 0.56, Z: 0.52, W: 1.0},
			stainedSapphEmit: math3d.Vec3{X: 0.58, Y: 1.50, Z: 1.38},
			candleFlameBase:  math3d.Vec4{X: 0.96, Y: 0.90, Z: 0.64, W: 1.0},
			candleFlameEmit:  math3d.Vec3{X: 2.65, Y: 2.05, Z: 0.85},
			skyZenith:        "#334040",
			skyHorizon:       "#84948c",
			skyGround:        "#262d24",
			ambientHex:       "#78887c",
			fogHex:           "#64746a",
			keyHex:           "#dbe6d8",
			rimHex:           "#9eb8a8",
			pointHex:         "#f2c872",
			ambInt:           0.40,
			iblInt:           0.44,
			keyInt:           1.75,
			rimInt:           0.66,
			pointInt:         2.20,
			fogDensity:       0.016,
			exposure:         0.99,
		}, nil
	default:
		return "", mnstStylePalette{}, fmt.Errorf("scene: unsupported monastery style %q (want one of: %s)", style, strings.Join(MonasteryStyles(), ", "))
	}
}

type mnstResolvedOpts struct {
	preset  string
	style   string
	palette mnstStylePalette
	width   float64
	depth   float64
	height  float64
	defDims mnstDefaults
	seed    int64
}

func mnstResolveOptions(opts MonasteryOptions) (mnstResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultMonasteryType
	}
	defs, ok := mnstDefaultDims(preset)
	if !ok {
		return mnstResolvedOpts{}, fmt.Errorf("scene: unsupported monastery type %q (want one of: %s)", opts.Type, strings.Join(MonasteryTypes(), ", "))
	}

	style, pal, err := mnstResolveStyle(opts.Style)
	if err != nil {
		return mnstResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	}
	if !mnstIsPosFinite(w) {
		return mnstResolvedOpts{}, fmt.Errorf("scene: monastery width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	}
	if !mnstIsPosFinite(d) {
		return mnstResolvedOpts{}, fmt.Errorf("scene: monastery depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defs.Height
	}
	if !mnstIsPosFinite(h) {
		return mnstResolvedOpts{}, fmt.Errorf("scene: monastery height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultMonasterySeed
	}

	return mnstResolvedOpts{
		preset:  preset,
		style:   style,
		palette: pal,
		width:   w,
		depth:   d,
		height:  h,
		defDims: defs,
		seed:    seed,
	}, nil
}

func mnstIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// mnstRNG is a deterministic xorshift64* PRNG for monastery prop variations.
type mnstRNG struct {
	state uint64
}

func mnstNewRNG(seed int64) *mnstRNG {
	s := uint64(seed) ^ 0x4d4f4e4153545259
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &mnstRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *mnstRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mnstRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mnstRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

// mnstMeshBuilder accumulates geometry for one PBR material slot.
type mnstMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type mnstBuilderSet struct {
	dressedStone mnstMeshBuilder
	carvedTrim   mnstMeshBuilder
	mossAccent   mnstMeshBuilder
	darkOak      mnstMeshBuilder
	slateRoof    mnstMeshBuilder
	castBronze   mnstMeshBuilder
	gildedGold   mnstMeshBuilder
	organTin     mnstMeshBuilder
	altarCloth   mnstMeshBuilder
	stainedRuby  mnstMeshBuilder
	stainedSapph mnstMeshBuilder
	candleFlame  mnstMeshBuilder
}

func mnstAllBuilders(bs *mnstBuilderSet) []*mnstMeshBuilder {
	return []*mnstMeshBuilder{
		&bs.dressedStone,
		&bs.carvedTrim,
		&bs.mossAccent,
		&bs.darkOak,
		&bs.slateRoof,
		&bs.castBronze,
		&bs.gildedGold,
		&bs.organTin,
		&bs.altarCloth,
		&bs.stainedRuby,
		&bs.stainedSapph,
		&bs.candleFlame,
	}
}

func mnstVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mnstVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mnstVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mnstVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mnstVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mnstVecNorm(a [3]float64) [3]float64 {
	l := mnstVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mnstRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func mnstRotY(p [3]float64, yaw float64) [3]float64 {
	if yaw == 0 {
		return p
	}
	c, s := math.Cos(yaw), math.Sin(yaw)
	return [3]float64{p[0]*c + p[2]*s, p[1], -p[0]*s + p[2]*c}
}

func mnstClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mnstToVec3(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func mnstPerpBasis(dir [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := mnstVecNorm(mnstVecCross(up, dir))
	v := mnstVecNorm(mnstVecCross(dir, u))
	return u, v
}

func (b *mnstMeshBuilder) AddTri(a, c, d [3]float64, uvA, uvC, uvD [2]float64) {
	cr := mnstVecCross(mnstVecSub(c, a), mnstVecSub(d, a))
	if mnstVecLen(cr) < 1e-12 {
		return
	}
	nv := mnstToVec3(mnstVecNorm(cr))
	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos, mnstToVec3(a), mnstToVec3(c), mnstToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: float32(uvA[0]), Y: float32(uvA[1])},
		math3d.Vec2{X: float32(uvC[0]), Y: float32(uvC[1])},
		math3d.Vec2{X: float32(uvD[0]), Y: float32(uvD[1])},
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *mnstMeshBuilder) AddQuad(a, c, d, e [3]float64, uScale, vScale float64) {
	if uScale < 1e-4 {
		uScale = 1
	}
	if vScale < 1e-4 {
		vScale = 1
	}
	uvA := [2]float64{0, 0}
	uvC := [2]float64{uScale, 0}
	uvD := [2]float64{uScale, vScale}
	uvE := [2]float64{0, vScale}
	b.AddTri(a, c, d, uvA, uvC, uvD)
	b.AddTri(a, d, e, uvA, uvD, uvE)
}

func (b *mnstMeshBuilder) AddBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	corners := [8][3]float64{
		{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {-hx, hy, -hz},
		{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz},
	}
	for i := range corners {
		corners[i] = mnstVecAdd(mnstRotEuler(corners[i], rx, ry, rz), center)
	}
	b.AddQuad(corners[4], corners[5], corners[6], corners[7], size[0], size[1])
	b.AddQuad(corners[1], corners[0], corners[3], corners[2], size[0], size[1])
	b.AddQuad(corners[5], corners[1], corners[2], corners[6], size[2], size[1])
	b.AddQuad(corners[0], corners[4], corners[7], corners[3], size[2], size[1])
	b.AddQuad(corners[7], corners[6], corners[2], corners[3], size[0], size[2])
	b.AddQuad(corners[0], corners[1], corners[5], corners[4], size[0], size[2])
}

func (b *mnstMeshBuilder) AddCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mnstVecSub(p1, p0)
	length := mnstVecLen(axis)
	if length < 1e-6 {
		return
	}
	dir := mnstVecScale(axis, 1.0/length)
	u, v := mnstPerpBasis(dir)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mnstVecAdd(mnstVecScale(u, ca), mnstVecScale(v, sa))
		ring0[i] = mnstVecAdd(p0, mnstVecScale(radial, r0))
		ring1[i] = mnstVecAdd(p1, mnstVecScale(radial, r1))
	}

	circ := math.Pi * (r0 + r1)
	if circ < 0.05 {
		circ = 0.05
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs) * circ
		u1 := float64(i+1) / float64(segs) * circ
		b.AddTri(ring0[i], ring0[ni], ring1[ni], [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length})
		b.AddTri(ring0[i], ring1[ni], ring1[i], [2]float64{u0, 0}, [2]float64{u1, length}, [2]float64{u0, length})
	}
	if cap0 && r0 > 1e-5 {
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(ni) / float64(segs)
			b.AddTri(p0, ring0[ni], ring0[i],
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)})
		}
	}
	if cap1 && r1 > 1e-5 {
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(ni) / float64(segs)
			b.AddTri(p1, ring1[i], ring1[ni],
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)})
		}
	}
}

func (b *mnstMeshBuilder) AddPyramid(baseCenter [3]float64, w, d, h, yaw float64) {
	hw, hd := w*0.5, d*0.5
	c0 := mnstVecAdd(baseCenter, mnstRotY([3]float64{-hw, 0, -hd}, yaw))
	c1 := mnstVecAdd(baseCenter, mnstRotY([3]float64{hw, 0, -hd}, yaw))
	c2 := mnstVecAdd(baseCenter, mnstRotY([3]float64{hw, 0, hd}, yaw))
	c3 := mnstVecAdd(baseCenter, mnstRotY([3]float64{-hw, 0, hd}, yaw))
	apex := [3]float64{baseCenter[0], baseCenter[1] + h, baseCenter[2]}

	b.AddTri(c3, c2, apex, [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w * 0.5, h})
	b.AddTri(c2, c1, apex, [2]float64{0, 0}, [2]float64{d, 0}, [2]float64{d * 0.5, h})
	b.AddTri(c1, c0, apex, [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w * 0.5, h})
	b.AddTri(c0, c3, apex, [2]float64{0, 0}, [2]float64{d, 0}, [2]float64{d * 0.5, h})
	b.AddQuad(c0, c1, c2, c3, w, d)
}

func (b *mnstMeshBuilder) AddSphere(center [3]float64, radius float64, lonSegs, latSegs int) {
	if radius <= 1e-5 {
		return
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	if latSegs < 4 {
		latSegs = 4
	}
	grid := make([][][3]float64, latSegs+1)
	for lat := 0; lat <= latSegs; lat++ {
		theta := math.Pi * float64(lat) / float64(latSegs)
		st, ct := math.Sin(theta), math.Cos(theta)
		grid[lat] = make([][3]float64, lonSegs+1)
		for lon := 0; lon <= lonSegs; lon++ {
			phi := 2.0 * math.Pi * float64(lon) / float64(lonSegs)
			sp, cp := math.Sin(phi), math.Cos(phi)
			grid[lat][lon] = [3]float64{
				center[0] + radius*st*cp,
				center[1] + radius*ct,
				center[2] + radius*st*sp,
			}
		}
	}
	for lat := 0; lat < latSegs; lat++ {
		v0 := float64(lat) / float64(latSegs)
		v1 := float64(lat+1) / float64(latSegs)
		for lon := 0; lon < lonSegs; lon++ {
			u0 := float64(lon) / float64(lonSegs)
			u1 := float64(lon+1) / float64(lonSegs)
			p00 := grid[lat][lon]
			p10 := grid[lat+1][lon]
			p11 := grid[lat+1][lon+1]
			p01 := grid[lat][lon+1]
			if lat > 0 {
				b.AddTri(p00, p01, p11, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1})
			}
			if lat < latSegs-1 {
				b.AddTri(p00, p11, p10, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
}

func (b *mnstMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		p := b.Pos[i]
		b.Pos[i] = math3d.Vec3{
			X: float32(float64(p.X) * sx),
			Y: float32(float64(p.Y)*sy + dy),
			Z: float32(float64(p.Z) * sz),
		}
	}
	if sx != 1 || sy != 1 || sz != 1 {
		for i := range b.Nrm {
			n := b.Nrm[i]
			nv := mnstVecNorm([3]float64{
				float64(n.X) * invX,
				float64(n.Y) * invY,
				float64(n.Z) * invZ,
			})
			b.Nrm[i] = mnstToVec3(nv)
		}
	}
}

func mnstSetBoundsY(bs *mnstBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range mnstAllBuilders(bs) {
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

// mnstLocalPoint transforms a local (lx, ly, lz) point into world coordinates around (ox, oy, oz) with yaw.
func mnstLocalPoint(ox, oy, oz, yaw, lx, ly, lz float64) [3]float64 {
	r := mnstRotY([3]float64{lx, ly, lz}, yaw)
	return [3]float64{ox + r[0], oy + r[1], oz + r[2]}
}

// mnstAddLocalBox adds a box defined in local space around (ox, oy, oz) rotated by yaw.
func mnstAddLocalBox(b *mnstMeshBuilder, ox, oy, oz, yaw, lx, ly, lz, w, h, d, rx, ry, rz float64) {
	center := mnstLocalPoint(ox, oy, oz, yaw, lx, ly, lz)
	b.AddBox(center, [3]float64{w, h, d}, rx, yaw+ry, rz)
}

// mnstAddLocalCyl adds a cylinder between two local points rotated by yaw around (ox, oy, oz).
func mnstAddLocalCyl(b *mnstMeshBuilder, ox, oy, oz, yaw float64, p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	w0 := mnstLocalPoint(ox, oy, oz, yaw, p0[0], p0[1], p0[2])
	w1 := mnstLocalPoint(ox, oy, oz, yaw, p1[0], p1[1], p1[2])
	b.AddCylinderBetween(w0, w1, r0, r1, segs, cap0, cap1)
}

// mnstAddGothicArchRing builds a pointed Gothic arch spanning [-span/2, +span/2] starting at springY and rising by archRise.
func mnstAddGothicArchRing(b *mnstMeshBuilder, ox, oy, oz, yaw, span, springY, archRise, thick, depth float64, segsPerSide int) {
	if segsPerSide < 3 {
		segsPerSide = 3
	}
	halfSpan := span * 0.5
	for _, side := range []float64{-1, 1} {
		for i := 0; i < segsPerSide; i++ {
			t0 := float64(i) / float64(segsPerSide)
			t1 := float64(i+1) / float64(segsPerSide)
			// Equilateral-like pointed curve using cosine/sine blend
			a0 := t0 * (math.Pi * 0.48)
			a1 := t1 * (math.Pi * 0.48)
			x0 := side * halfSpan * math.Cos(a0)
			y0 := springY + archRise*math.Sin(a0)
			x1 := side * halfSpan * math.Cos(a1)
			y1 := springY + archRise*math.Sin(a1)
			mx := 0.5 * (x0 + x1)
			my := 0.5 * (y0 + y1)
			dx := x1 - x0
			dy := y1 - y0
			segLen := math.Hypot(dx, dy) + thick*0.22
			angleZ := math.Atan2(dy, dx)
			mnstAddLocalBox(b, ox, oy, oz, yaw, mx, my, 0, segLen, thick, depth, 0, 0, angleZ)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 1: cloister-arch
// -----------------------------------------------------------------------------

func mnstBuildCloisterArch(bs *mnstBuilderSet, ox, oy, oz, yaw, w, d, h float64, rng *mnstRNG) {
	plinthH := h * 0.12
	pierW := w * 0.17
	pierX := w*0.5 - pierW*0.5
	springY := h * 0.54
	archRise := h * 0.28
	lintelY := h * 0.87

	// Stepped mossy stone plinth beneath the left and right piers and low parapet sill.
	mnstAddLocalBox(&bs.dressedStone, ox, oy, oz, yaw, 0, plinthH*0.35, 0, w, plinthH*0.70, d*0.92, 0, 0, 0)
	mnstAddLocalBox(&bs.carvedTrim, ox, oy, oz, yaw, 0, plinthH*0.85, 0, w*0.96, plinthH*0.30, d*0.84, 0, 0, 0)

	// Moss patches along the plinth edges.
	for i := 0; i < 4; i++ {
		mx := mnstClamp((float64(i)-1.5)*w*0.24+rng.RangeF(-0.08, 0.08), -w*0.44, w*0.44)
		mz := (float64(i%2)*2 - 1) * d * 0.40
		mw := w * (0.10 + rng.RangeF(0, 0.06))
		mnstAddLocalBox(&bs.mossAccent, ox, oy, oz, yaw, mx, plinthH*0.18, mz, mw, plinthH*0.22, d*0.16, 0, rng.RangeF(-0.2, 0.2), 0)
	}

	// Twin clustered trefoil columns on left & right.
	colBot := plinthH
	colTop := springY - h*0.04
	mainR := pierW * 0.30
	subR := pierW * 0.16
	for _, side := range []float64{-1, 1} {
		px := side * pierX
		// Molded pier pedestal.
		mnstAddLocalBox(&bs.dressedStone, ox, oy, oz, yaw, px, colBot+h*0.04, 0, pierW*1.08, h*0.08, d*0.76, 0, 0, 0)
		// Central column shaft + front/back + inner colonnettes (trefoil cluster).
		mnstAddLocalCyl(&bs.dressedStone, ox, oy, oz, yaw, [3]float64{px, colBot + h*0.07, 0}, [3]float64{px, colTop, 0}, mainR, mainR*0.95, 10, true, true)
		for _, dz := range []float64{-mainR * 0.95, mainR * 0.95} {
			mnstAddLocalCyl(&bs.carvedTrim, ox, oy, oz, yaw, [3]float64{px, colBot + h*0.07, dz}, [3]float64{px, colTop, dz}, subR, subR*0.94, 8, true, true)
		}
		mnstAddLocalCyl(&bs.carvedTrim, ox, oy, oz, yaw, [3]float64{px - side*mainR*0.92, colBot + h*0.07, 0}, [3]float64{px - side*mainR*0.92, colTop, 0}, subR, subR*0.94, 8, true, true)

		// Foliate bell capital + abacus block.
		mnstAddLocalCyl(&bs.carvedTrim, ox, oy, oz, yaw, [3]float64{px, colTop, 0}, [3]float64{px, springY - h*0.01, 0}, mainR*1.05, mainR*1.55, 10, true, true)
		mnstAddLocalBox(&bs.carvedTrim, ox, oy, oz, yaw, px, springY, 0, pierW*1.16, h*0.045, d*0.80, 0, 0, 0)
	}

	// Pointed Gothic arch voussoirs (outer + recessed inner rib).
	archSpan := w - pierW*1.85
	mnstAddGothicArchRing(&bs.dressedStone, ox, oy, oz, yaw, archSpan, springY, archRise, h*0.065, d*0.68, 6)
	mnstAddGothicArchRing(&bs.carvedTrim, ox, oy, oz, yaw, archSpan*0.90, springY, archRise*0.93, h*0.038, d*0.76, 6)

	// Carved keystone at the arch apex.
	mnstAddLocalBox(&bs.carvedTrim, ox, oy, oz, yaw, 0, springY+archRise, 0, w*0.08, h*0.09, d*0.82, 0, 0, 0)

	// Spandrel wall masonry flanks above the arch haunches.
	for _, side := range []float64{-1, 1} {
		mnstAddLocalBox(&bs.dressedStone, ox, oy, oz, yaw, side*w*0.36, springY+archRise*0.62, 0, w*0.26, archRise*0.92, d*0.60, 0, 0, 0)
	}

	// Ribbed vault lintel cornice & sloped slate cap.
	mnstAddLocalBox(&bs.dressedStone, ox, oy, oz, yaw, 0, lintelY, 0, w*1.02, h*0.09, d*0.76, 0, 0, 0)
	mnstAddLocalBox(&bs.carvedTrim, ox, oy, oz, yaw, 0, lintelY+h*0.06, 0, w*1.06, h*0.045, d*0.94, 0, 0, 0)
	mnstAddLocalBox(&bs.slateRoof, ox, oy, oz, yaw, 0, h*0.96, 0, w*1.04, h*0.06, d*0.88, 0, 0, 0)

	// Vault rib brackets on front and back underside of lintel.
	for i := -1; i <= 1; i++ {
		rx := float64(i) * w * 0.38
		mnstAddLocalBox(&bs.carvedTrim, ox, oy, oz, yaw, rx, lintelY-h*0.06, 0, w*0.05, h*0.07, d*0.92, 0, 0, 0)
	}
}

// -----------------------------------------------------------------------------
// Preset 2: stained-window
// -----------------------------------------------------------------------------

func mnstBuildStainedWindow(bs *mnstBuilderSet, ox, oy, oz, yaw, w, d, h float64, rng *mnstRNG) {
	sillH := h * 0.14
	jambW := w * 0.14
	innerW := w - jambW*2
	springY := h * 0.62
	archRise := h * 0.30

	// Heavy stone apron wall and beveled sill.
	mnstAddLocalBox(&bs.dressedStone, ox, oy, oz, yaw, 0, sillH*0.42, 0, w, sillH*0.84, d, 0, 0, 0)
	mnstAddLocalBox(&bs.carvedTrim, ox, oy, oz, yaw, 0, sillH*0.94, 0, w*1.06, sillH*0.24, d*1.12, 0, 0, 0)

	// Flanking Gothic buttress jambs with stepped pinnacles.
	for _, side := range []float64{-1, 1} {
		jx := side * (w*0.5 - jambW*0.5)
		mnstAddLocalBox(&bs.dressedStone, ox, oy, oz, yaw, jx, sillH+(springY-sillH)*0.5, 0, jambW, springY-sillH, d*0.96, 0, 0, 0)
		mnstAddLocalBox(&bs.carvedTrim, ox, oy, oz, yaw, jx, springY+h*0.02, 0, jambW*1.12, h*0.05, d*1.08, 0, 0, 0)
		// Upper side wall spandrel & pinnacle finial.
		mnstAddLocalBox(&bs.dressedStone, ox, oy, oz, yaw, jx, springY+archRise*0.46, 0, jambW*0.96, archRise*0.88, d*0.90, 0, 0, 0)
		pinBase := mnstLocalPoint(ox, oy, oz, yaw, jx, springY+archRise*0.90, 0)
		bs.carvedTrim.AddPyramid(pinBase, jambW*0.86, d*0.82, h*0.14, yaw)
	}

	// Pointed outer hood mold and inner tracery arch.
	mnstAddGothicArchRing(&bs.dressedStone, ox, oy, oz, yaw, innerW+jambW*0.4, springY, archRise, h*0.055, d*0.94, 6)
	mnstAddGothicArchRing(&bs.carvedTrim, ox, oy, oz, yaw, innerW, springY, archRise*0.92, h*0.032, d*0.72, 6)

	// Two vertical mullions dividing the window into 3 tall lancets.
	mullionW := w * 0.042
	lancetH := springY - sillH
	for _, mx := range []float64{-innerW / 6.0, innerW / 6.0} {
		mnstAddLocalBox(&bs.carvedTrim, ox, oy, oz, yaw, mx, sillH+lancetH*0.5, 0, mullionW, lancetH, d*0.44, 0, 0, 0)
	}
	// Horizontal transom bar mid-height.
	transomY := sillH + lancetH*0.52
	mnstAddLocalBox(&bs.carvedTrim, ox, oy, oz, yaw, 0, transomY, 0, innerW, h*0.024, d*0.40, 0, 0, 0)

	// Glowing multi-colored stained glass lancet panes (alternating ruby & sapphire).
	paneW := innerW/3.0 - mullionW*0.85
	paneD := d * 0.14
	for col := 0; col < 3; col++ {
		px := (float64(col) - 1.0) * (innerW / 3.0)
		// Lower pane & upper pane with alternating colors.
		lowerH := (transomY - sillH) * 0.90
		upperH := (springY - transomY) * 0.90
		if (col+int(rng.NextU64()%2))%2 == 0 {
			mnstAddLocalBox(&bs.stainedRuby, ox, oy, oz, yaw, px, sillH+lowerH*0.5+0.02, 0, paneW, lowerH, paneD, 0, 0, 0)
			mnstAddLocalBox(&bs.stainedSapph, ox, oy, oz, yaw, px, transomY+upperH*0.5+0.02, 0, paneW, upperH, paneD, 0, 0, 0)
		} else {
			mnstAddLocalBox(&bs.stainedSapph, ox, oy, oz, yaw, px, sillH+lowerH*0.5+0.02, 0, paneW, lowerH, paneD, 0, 0, 0)
			mnstAddLocalBox(&bs.stainedRuby, ox, oy, oz, yaw, px, transomY+upperH*0.5+0.02, 0, paneW, upperH, paneD, 0, 0, 0)
		}
		// Gilded lead cames across each lancet.
		for k := 1; k <= 3; k++ {
			cy := sillH + lancetH*float64(k)/4.0
			mnstAddLocalBox(&bs.gildedGold, ox, oy, oz, yaw, px, cy, 0, paneW, 0.016, paneD*1.25, 0, 0, 0)
		}
	}

	// Circular rose window medallion in the upper pointed tympanum.
	roseY := springY + archRise*0.44
	roseR := min(innerW*0.30, archRise*0.36)
	spokes := 8
	for i := 0; i < spokes; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(spokes)
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Tracery spoke from center to rim.
		p0 := [3]float64{0, roseY, 0}
		p1 := [3]float64{roseR * ca, roseY + roseR*sa, 0}
		mnstAddLocalCyl(&bs.carvedTrim, ox, oy, oz, yaw, p0, p1, 0.022, 0.022, 6, true, true)
		// Stained-glass petal block.
		angMid := ang + math.Pi/float64(spokes)
		px := roseR * 0.56 * math.Cos(angMid)
		py := roseY + roseR*0.56*math.Sin(angMid)
		petalTarget := &bs.stainedRuby
		if i%2 == 1 {
			petalTarget = &bs.stainedSapph
		}
		mnstAddLocalBox(petalTarget, ox, oy, oz, yaw, px, py, 0, roseR*0.52, roseR*0.34, paneD*1.1, 0, 0, angMid)
		// Outer stone rim chord.
		angNext := 2.0 * math.Pi * float64(i+1) / float64(spokes)
		r0 := [3]float64{roseR * math.Cos(ang), roseY + roseR*math.Sin(ang), 0}
		r1 := [3]float64{roseR * math.Cos(angNext), roseY + roseR*math.Sin(angNext), 0}
		mnstAddLocalCyl(&bs.carvedTrim, ox, oy, oz, yaw, r0, r1, 0.036, 0.036, 6, true, true)
	}
	// Central gilded rose boss.
	bs.gildedGold.AddSphere(mnstLocalPoint(ox, oy, oz, yaw, 0, roseY, 0), roseR*0.18, 8, 6)
}

// -----------------------------------------------------------------------------
// Preset 3: pipe-organ
// -----------------------------------------------------------------------------

func mnstBuildPipeOrgan(bs *mnstBuilderSet, ox, oy, oz, yaw, w, d, h float64, rng *mnstRNG) {
	daisH := h * 0.04
	caseD := d * 0.58
	caseZ := -d * 0.16
	lowerH := h * 0.34
	pipeBaseY := daisH + lowerH

	// Stone platform dais.
	mnstAddLocalBox(&bs.dressedStone, ox, oy, oz, yaw, 0, daisH*0.5, 0, w*1.02, daisH, d, 0, 0, 0)

	// Carved dark-oak lower organ case & side pilasters.
	mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, 0, daisH+lowerH*0.5, caseZ, w*0.92, lowerH, caseD, 0, 0, 0)
	// Cornice belt molding separating lower console from upper pipe facade.
	mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, 0, pipeBaseY, caseZ, w*0.98, h*0.04, caseD*1.08, 0, 0, 0)
	mnstAddLocalBox(&bs.gildedGold, ox, oy, oz, yaw, 0, pipeBaseY+h*0.025, caseZ+caseD*0.55, w*0.94, h*0.016, 0.03, 0, 0, 0)

	// Upper backing case and 4 vertical oak dividing stiles (creating 3 towers + 2 flats).
	upperH := h - pipeBaseY - h*0.10
	mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, 0, pipeBaseY+upperH*0.48, caseZ-caseD*0.16, w*0.90, upperH*0.94, caseD*0.64, 0, 0, 0)
	stileXs := []float64{-w * 0.45, -w * 0.24, -w * 0.12, w * 0.12, w * 0.24, w * 0.45}
	for _, sx := range stileXs {
		mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, sx, pipeBaseY+upperH*0.50, caseZ+caseD*0.36, w*0.045, upperH, caseD*0.26, 0, 0, 0)
	}

	// Tiered gleaming tin acoustic pipes across 3 towers (center, left, right) and 2 recessed flats.
	pipeZ := caseZ + caseD*0.32
	// Center tall tower (7 pipes).
	for i := 0; i < 7; i++ {
		frac := float64(i)/6.0*2.0 - 1.0
		px := frac * w * 0.095
		pH := upperH * (0.94 - 0.12*math.Abs(frac) + rng.RangeF(-0.01, 0.01))
		pR := w * (0.0155 - 0.002*math.Abs(frac))
		footH := pH * 0.14
		mnstAddLocalCyl(&bs.castBronze, ox, oy, oz, yaw, [3]float64{px, pipeBaseY + 0.03, pipeZ + 0.04}, [3]float64{px, pipeBaseY + 0.03 + footH, pipeZ + 0.04}, pR*0.45, pR, 8, true, false)
		mnstAddLocalCyl(&bs.organTin, ox, oy, oz, yaw, [3]float64{px, pipeBaseY + 0.03 + footH, pipeZ + 0.04}, [3]float64{px, pipeBaseY + 0.03 + pH, pipeZ + 0.04}, pR, pR, 8, false, true)
	}
	// Outer flanking towers (5 pipes each).
	for _, side := range []float64{-1, 1} {
		baseX := side * w * 0.345
		for i := 0; i < 5; i++ {
			frac := float64(i)/4.0*2.0 - 1.0
			px := baseX + frac*w*0.075
			pH := upperH * (0.86 - 0.10*math.Abs(frac))
			pR := w * 0.014
			footH := pH * 0.14
			mnstAddLocalCyl(&bs.castBronze, ox, oy, oz, yaw, [3]float64{px, pipeBaseY + 0.03, pipeZ + 0.03}, [3]float64{px, pipeBaseY + 0.03 + footH, pipeZ + 0.03}, pR*0.45, pR, 8, true, false)
			mnstAddLocalCyl(&bs.organTin, ox, oy, oz, yaw, [3]float64{px, pipeBaseY + 0.03 + footH, pipeZ + 0.03}, [3]float64{px, pipeBaseY + 0.03 + pH, pipeZ + 0.03}, pR, pR, 8, false, true)
		}
	}
	// Two intermediate flats (5 shorter pipes each).
	for _, side := range []float64{-1, 1} {
		baseX := side * w * 0.18
		for i := 0; i < 5; i++ {
			frac := float64(i)/4.0*2.0 - 1.0
			px := baseX + frac*w*0.042
			pH := upperH * (0.64 + 0.08*math.Abs(frac))
			pR := w * 0.0095
			mnstAddLocalCyl(&bs.organTin, ox, oy, oz, yaw, [3]float64{px, pipeBaseY + 0.04, pipeZ - 0.02}, [3]float64{px, pipeBaseY + 0.04 + pH, pipeZ - 0.02}, pR, pR, 6, true, true)
		}
	}

	// Crown cornices & gilded Gothic spirelets atop the 3 towers.
	mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, 0, pipeBaseY+upperH, caseZ+caseD*0.10, w*0.98, h*0.045, caseD*0.95, 0, 0, 0)
	for _, tx := range []float64{-w * 0.345, 0, w * 0.345} {
		spireH := h * 0.085
		if tx == 0 {
			spireH = h * 0.115
		}
		apexBase := mnstLocalPoint(ox, oy, oz, yaw, tx, pipeBaseY+upperH+h*0.02, caseZ+caseD*0.24)
		bs.darkOak.AddPyramid(apexBase, w*0.18, caseD*0.42, spireH, yaw)
		bs.gildedGold.AddSphere(mnstLocalPoint(ox, oy, oz, yaw, tx, pipeBaseY+upperH+h*0.02+spireH+0.04, caseZ+caseD*0.24), 0.045, 6, 4)
	}

	// Console projection, dual manual keyboards, stop jambs, music desk, and organist bench.
	consoleZ := caseZ + caseD*0.50 + d*0.12
	consoleW := w * 0.42
	mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, 0, daisH+h*0.11, consoleZ, consoleW, h*0.22, d*0.24, 0, 0, 0)
	// Lower & upper ivory manuals.
	mnstAddLocalBox(&bs.altarCloth, ox, oy, oz, yaw, 0, daisH+h*0.17, consoleZ+d*0.08, consoleW*0.72, 0.032, d*0.12, 0, 0, 0)
	mnstAddLocalBox(&bs.altarCloth, ox, oy, oz, yaw, 0, daisH+h*0.20, consoleZ+d*0.02, consoleW*0.72, 0.032, d*0.11, 0, 0, 0)
	// Bronze drawknobs flanking the manuals.
	for _, side := range []float64{-1, 1} {
		for k := 0; k < 3; k++ {
			bs.castBronze.AddSphere(mnstLocalPoint(ox, oy, oz, yaw, side*consoleW*0.42, daisH+h*0.18+float64(k)*0.045, consoleZ+d*0.07), 0.018, 6, 4)
		}
	}
	// Angled music desk with illuminated parchment score.
	mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, 0, daisH+h*0.25, consoleZ-d*0.03, consoleW*0.44, 0.24, 0.024, -0.32, 0, 0)
	mnstAddLocalBox(&bs.altarCloth, ox, oy, oz, yaw, 0, daisH+h*0.255, consoleZ-d*0.01, consoleW*0.36, 0.19, 0.014, -0.32, 0, 0)

	// Organist bench in front of console.
	benchZ := consoleZ + d*0.24
	benchH := h * 0.11
	mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, 0, daisH+benchH, benchZ, consoleW*0.86, 0.055, d*0.16, 0, 0, 0)
	for _, side := range []float64{-1, 1} {
		mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, side*consoleW*0.36, daisH+benchH*0.5, benchZ, 0.06, benchH, d*0.14, 0, 0, 0)
	}
}

// -----------------------------------------------------------------------------
// Preset 4: pew-row
// -----------------------------------------------------------------------------

func mnstBuildPewRow(bs *mnstBuilderSet, ox, oy, oz, yaw, w, d, h float64, rng *mnstRNG) {
	// Two nave pews arranged front-to-back along Z.
	pewZs := []float64{-d * 0.26, d * 0.26}
	pewDepth := d * 0.36
	seatH := h * 0.44
	backH := h * 0.86

	for idx, pz := range pewZs {
		// Seat plank.
		mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, 0, seatH, pz+pewDepth*0.06, w*0.92, 0.055, pewDepth*0.56, 0, 0, 0)
		// Slightly reclined backrest panel + carved top rail.
		mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, 0, seatH+(backH-seatH)*0.5, pz-pewDepth*0.22, w*0.92, backH-seatH, 0.05, 0.12, 0, 0)
		mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, 0, backH+0.02, pz-pewDepth*0.25, w*0.94, 0.065, 0.085, 0, 0, 0)
		// Gilded trim bead along the backrest cap.
		mnstAddLocalBox(&bs.gildedGold, ox, oy, oz, yaw, 0, backH-0.02, pz-pewDepth*0.19, w*0.86, 0.018, 0.018, 0, 0, 0)

		// Rear hymnal book ledge + scattered parchment hymnals.
		mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, 0, seatH+0.16, pz-pewDepth*0.32, w*0.86, 0.032, 0.11, 0, 0, 0)
		for b := 0; b < 3; b++ {
			bx := (float64(b)-1.0)*w*0.28 + rng.RangeF(-0.08, 0.08)
			mnstAddLocalBox(&bs.altarCloth, ox, oy, oz, yaw, bx, seatH+0.195, pz-pewDepth*0.32, 0.15, 0.036, 0.09, 0, rng.RangeF(-0.15, 0.15), 0)
		}

		// Kneeling rail on low front brackets.
		kneelZ := pz + pewDepth*0.44
		mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, 0, 0.14, kneelZ, w*0.86, 0.045, 0.14, 0, 0, 0)
		mnstAddLocalBox(&bs.altarCloth, ox, oy, oz, yaw, 0, 0.17, kneelZ, w*0.82, 0.024, 0.11, 0, 0, 0)
		for _, kx := range []float64{-w * 0.36, 0, w * 0.36} {
			mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, kx, 0.07, kneelZ, 0.05, 0.14, 0.12, 0, 0, 0)
		}

		// Sculpted Gothic end-standards with pointed fleur-de-lis finials.
		for _, side := range []float64{-1, 1} {
			ex := side * (w*0.5 - 0.055)
			mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, ex, backH*0.50, pz, 0.09, backH, pewDepth*0.78, 0, 0, 0)
			// Molded foot shoe.
			mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, ex, 0.04, pz, 0.13, 0.08, pewDepth*0.88, 0, 0, 0)
			// Pointed poppyhead finial at the top of each standard.
			finBase := mnstLocalPoint(ox, oy, oz, yaw, ex, backH, pz-pewDepth*0.10)
			bs.darkOak.AddPyramid(finBase, 0.11, 0.14, h-backH, yaw)
			if idx == 0 {
				bs.castBronze.AddSphere(mnstLocalPoint(ox, oy, oz, yaw, ex, h+0.01, pz-pewDepth*0.10), 0.026, 6, 4)
			}
		}

		// Center under-seat support divider.
		mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, 0, seatH*0.5, pz+pewDepth*0.02, 0.06, seatH, pewDepth*0.52, 0, 0, 0)
	}
}

// -----------------------------------------------------------------------------
// Preset 5: bell-tower
// -----------------------------------------------------------------------------

func mnstBuildBellTower(bs *mnstBuilderSet, ox, oy, oz, yaw, w, d, h float64, rng *mnstRNG) {
	plinthH := h * 0.08
	shaftH := h * 0.44
	belfryY := plinthH + shaftH
	belfryH := h * 0.22
	parapetY := belfryY + belfryH
	spireH := h - parapetY - h*0.04

	// Stepped ashlar plinth base.
	mnstAddLocalBox(&bs.dressedStone, ox, oy, oz, yaw, 0, plinthH*0.35, 0, w, plinthH*0.70, d, 0, 0, 0)
	mnstAddLocalBox(&bs.carvedTrim, ox, oy, oz, yaw, 0, plinthH*0.85, 0, w*0.92, plinthH*0.30, d*0.92, 0, 0, 0)

	// Lower tower shaft.
	shaftW := w * 0.80
	shaftD := d * 0.80
	mnstAddLocalBox(&bs.dressedStone, ox, oy, oz, yaw, 0, plinthH+shaftH*0.5, 0, shaftW, shaftH, shaftD, 0, 0, 0)

	// Four stepped corner buttresses.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := sx * shaftW * 0.50
			bz := sz * shaftD * 0.50
			mnstAddLocalBox(&bs.dressedStone, ox, oy, oz, yaw, bx, plinthH+shaftH*0.38, bz, w*0.14, shaftH*0.76, d*0.14, 0, 0, 0)
			mnstAddLocalBox(&bs.carvedTrim, ox, oy, oz, yaw, bx, plinthH+shaftH*0.78, bz, w*0.16, h*0.025, d*0.16, 0, 0, 0)
		}
	}

	// String-course moldings and narrow lancet slit windows on the shaft.
	for _, fy := range []float64{0.35, 0.72, 1.0} {
		cy := plinthH + shaftH*fy
		mnstAddLocalBox(&bs.carvedTrim, ox, oy, oz, yaw, 0, cy, 0, shaftW*1.06, h*0.022, shaftD*1.06, 0, 0, 0)
	}
	for _, side := range []float64{-1, 1} {
		mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, 0, plinthH+shaftH*0.54, side*(shaftD*0.5+0.01), w*0.08, shaftH*0.20, 0.06, 0, 0, 0)
		mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, side*(shaftW*0.5+0.01), plinthH+shaftH*0.54, 0, 0.06, shaftH*0.20, d*0.08, 0, 0, 0)
	}

	// Open belfry chamber: 4 sturdy corner piers leaving arched openings on all 4 sides.
	pierW := shaftW * 0.24
	pierOffX := shaftW*0.5 - pierW*0.5
	pierOffZ := shaftD*0.5 - pierW*0.5
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mnstAddLocalBox(&bs.dressedStone, ox, oy, oz, yaw, sx*pierOffX, belfryY+belfryH*0.5, sz*pierOffZ, pierW, belfryH, pierW, 0, 0, 0)
		}
	}

	// Louvered oak acoustic slats at the lower half of each belfry opening.
	openW := shaftW - pierW*2.0
	for k := 0; k < 3; k++ {
		ly := belfryY + belfryH*(0.12+float64(k)*0.11)
		for _, side := range []float64{-1, 1} {
			mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, 0, ly, side*(shaftD*0.44), openW*0.92, 0.04, 0.16, side*0.42, 0, 0)
			mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, side*(shaftW*0.44), ly, 0, 0.16, 0.04, openW*0.92, 0, 0, -side*0.42)
		}
	}

	// Heavy oak headstock yoke beam & cast-bronze suspended abbey bell inside the belfry.
	beamY := belfryY + belfryH*0.80
	mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, 0, beamY, 0, shaftW*0.86, 0.18, 0.20, 0, 0, 0)
	bellTop := beamY - 0.12
	bellH := belfryH * 0.44
	bellR := min(openW*0.30, 0.48)
	// Crown, waist, sound bow, and clapper.
	mnstAddLocalCyl(&bs.castBronze, ox, oy, oz, yaw, [3]float64{0, bellTop - bellH*0.25, 0}, [3]float64{0, bellTop, 0}, bellR*0.54, bellR*0.34, 12, true, true)
	mnstAddLocalCyl(&bs.castBronze, ox, oy, oz, yaw, [3]float64{0, bellTop - bellH*0.72, 0}, [3]float64{0, bellTop - bellH*0.25, 0}, bellR*0.78, bellR*0.54, 12, false, false)
	mnstAddLocalCyl(&bs.castBronze, ox, oy, oz, yaw, [3]float64{0, bellTop - bellH, 0}, [3]float64{0, bellTop - bellH*0.72, 0}, bellR, bellR*0.78, 12, true, false)
	bs.castBronze.AddSphere(mnstLocalPoint(ox, oy, oz, yaw, 0, bellTop-bellH-0.06, 0), bellR*0.16, 8, 6)

	// Corbelled parapet cornice & corner pinnacles.
	mnstAddLocalBox(&bs.carvedTrim, ox, oy, oz, yaw, 0, parapetY, 0, shaftW*1.12, h*0.036, shaftD*1.12, 0, 0, 0)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			pBase := mnstLocalPoint(ox, oy, oz, yaw, sx*shaftW*0.48, parapetY+h*0.018, sz*shaftD*0.48)
			bs.carvedTrim.AddPyramid(pBase, pierW*0.70, pierW*0.70, h*0.065, yaw)
		}
	}

	// Pointed 4-sided slate spire & gilded cross finial.
	spireBase := mnstLocalPoint(ox, oy, oz, yaw, 0, parapetY+h*0.018, 0)
	bs.slateRoof.AddPyramid(spireBase, shaftW*0.96, shaftD*0.96, spireH, yaw)
	crossY := parapetY + h*0.018 + spireH
	mnstAddLocalCyl(&bs.gildedGold, ox, oy, oz, yaw, [3]float64{0, crossY - 0.04, 0}, [3]float64{0, crossY + h*0.042, 0}, 0.028, 0.022, 6, true, true)
	mnstAddLocalBox(&bs.gildedGold, ox, oy, oz, yaw, 0, crossY+h*0.026, 0, w*0.10, 0.045, 0.045, 0, 0, 0)

	// Moss tufts around the base plinth.
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.1 + rng.RangeF(-0.3, 0.3)
		mx := math.Cos(ang) * w * 0.46
		mz := math.Sin(ang) * d * 0.46
		mnstAddLocalBox(&bs.mossAccent, ox, oy, oz, yaw, mx, plinthH*0.16, mz, w*0.14, plinthH*0.24, d*0.14, 0, ang, 0)
	}
}

// -----------------------------------------------------------------------------
// Preset 6: altar-shrine
// -----------------------------------------------------------------------------

func mnstBuildAltarShrine(bs *mnstBuilderSet, ox, oy, oz, yaw, w, d, h float64, rng *mnstRNG) {
	// 3-tier stepped stone & marble sanctuary dais.
	stepH := h * 0.065
	for i := 0; i < 3; i++ {
		scale := 1.0 - float64(i)*0.11
		cy := stepH * (float64(i) + 0.5)
		target := &bs.dressedStone
		if i == 2 {
			target = &bs.carvedTrim
		}
		mnstAddLocalBox(target, ox, oy, oz, yaw, 0, cy, 0, w*scale, stepH, d*scale, 0, 0, 0)
	}
	daisTop := stepH * 3.0

	// Carved stone mensa (altar table) with blind-arcade front colonnettes and marble slab.
	altarW := w * 0.66
	altarD := d * 0.44
	altarH := h * 0.34
	mnstAddLocalBox(&bs.dressedStone, ox, oy, oz, yaw, 0, daisTop+altarH*0.46, -d*0.04, altarW*0.92, altarH*0.92, altarD*0.86, 0, 0, 0)
	for i := -2; i <= 2; i++ {
		cx := float64(i) * altarW * 0.20
		mnstAddLocalCyl(&bs.carvedTrim, ox, oy, oz, yaw, [3]float64{cx, daisTop + 0.04, altarD*0.40 - d*0.04}, [3]float64{cx, daisTop + altarH*0.88, altarD*0.40 - d*0.04}, 0.036, 0.032, 8, true, true)
	}
	mensaY := daisTop + altarH
	mnstAddLocalBox(&bs.carvedTrim, ox, oy, oz, yaw, 0, mensaY-0.04, -d*0.04, altarW*1.04, 0.09, altarD*1.06, 0, 0, 0)

	// Draped embroidered altar cloth with gilded hem trim.
	mnstAddLocalBox(&bs.altarCloth, ox, oy, oz, yaw, 0, mensaY+0.015, -d*0.04, altarW*0.98, 0.022, altarD*1.02, 0, 0, 0)
	mnstAddLocalBox(&bs.altarCloth, ox, oy, oz, yaw, 0, mensaY-altarH*0.32, altarD*0.49-d*0.04, altarW*0.82, altarH*0.64, 0.028, 0, 0, 0)
	mnstAddLocalBox(&bs.gildedGold, ox, oy, oz, yaw, 0, mensaY-altarH*0.60, altarD*0.505-d*0.04, altarW*0.82, 0.032, 0.018, 0, 0, 0)

	// Stepped gradine shelf & golden gabled reliquary shrine + altar cross.
	gradY := mensaY + 0.08
	gradZ := -d*0.04 - altarD*0.26
	mnstAddLocalBox(&bs.carvedTrim, ox, oy, oz, yaw, 0, gradY, gradZ, altarW*0.90, 0.12, altarD*0.34, 0, 0, 0)

	relY := gradY + 0.06
	relW := altarW * 0.30
	relH := h * 0.16
	relD := altarD * 0.28
	mnstAddLocalBox(&bs.gildedGold, ox, oy, oz, yaw, 0, relY+relH*0.5, gradZ, relW, relH, relD, 0, 0, 0)
	bs.gildedGold.AddPyramid(mnstLocalPoint(ox, oy, oz, yaw, 0, relY+relH, gradZ), relW*1.06, relD*1.06, relH*0.55, yaw)
	// Sanctuary cross rising above the reliquary.
	crossBot := relY + relH*1.45
	crossTop := h * 0.98
	mnstAddLocalCyl(&bs.gildedGold, ox, oy, oz, yaw, [3]float64{0, crossBot, gradZ}, [3]float64{0, crossTop, gradZ}, 0.026, 0.020, 6, true, true)
	mnstAddLocalBox(&bs.gildedGold, ox, oy, oz, yaw, 0, crossBot+(crossTop-crossBot)*0.68, gradZ, relW*0.62, 0.048, 0.042, 0, 0, 0)
	// Ruby jewel at cross center.
	bs.stainedRuby.AddSphere(mnstLocalPoint(ox, oy, oz, yaw, 0, crossBot+(crossTop-crossBot)*0.68, gradZ+0.028), 0.034, 6, 4)

	// Twin 3-branch cast-bronze & gilded candelabras with glowing candle flames.
	for _, side := range []float64{-1, 1} {
		cx := side * altarW * 0.36
		baseY := gradY + 0.06
		stemTop := baseY + h*0.18
		mnstAddLocalCyl(&bs.castBronze, ox, oy, oz, yaw, [3]float64{cx, baseY, gradZ}, [3]float64{cx, baseY + 0.06, gradZ}, 0.11, 0.04, 8, true, true)
		mnstAddLocalCyl(&bs.castBronze, ox, oy, oz, yaw, [3]float64{cx, baseY + 0.05, gradZ}, [3]float64{cx, stemTop, gradZ}, 0.026, 0.022, 8, false, true)
		// Crossbar for 3 tapers.
		mnstAddLocalBox(&bs.gildedGold, ox, oy, oz, yaw, cx, stemTop, gradZ, 0.28, 0.024, 0.024, 0, 0, 0)
		for _, dx := range []float64{-0.12, 0, 0.12} {
			candleH := 0.18 + rng.RangeF(-0.02, 0.02)
			if dx == 0 {
				candleH += 0.05
			}
			mnstAddLocalCyl(&bs.altarCloth, ox, oy, oz, yaw, [3]float64{cx + dx, stemTop + 0.01, gradZ}, [3]float64{cx + dx, stemTop + 0.01 + candleH, gradZ}, 0.020, 0.018, 6, true, true)
			bs.candleFlame.AddSphere(mnstLocalPoint(ox, oy, oz, yaw, cx+dx, stemTop+0.035+candleH, gradZ), 0.030, 6, 4)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 7: scriptorium-desk
// -----------------------------------------------------------------------------

func mnstBuildScriptoriumDesk(bs *mnstBuilderSet, ox, oy, oz, yaw, w, d, h float64, rng *mnstRNG) {
	deskZ := -d * 0.14
	deskW := w * 0.86
	deskD := d * 0.56
	deskH := h * 0.64

	// Heavy oak trestle side frames & bottom stretcher bar.
	for _, side := range []float64{-1, 1} {
		lx := side * (deskW*0.5 - 0.06)
		mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, lx, 0.045, deskZ, 0.10, 0.09, deskD*0.92, 0, 0, 0)
		mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, lx, deskH*0.5, deskZ-deskD*0.26, 0.08, deskH, 0.10, 0, 0, 0)
		mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, lx, deskH*0.44, deskZ+deskD*0.26, 0.08, deskH*0.88, 0.10, 0, 0, 0)
	}
	mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, 0, deskH*0.22, deskZ, deskW*0.92, 0.07, 0.09, 0, 0, 0)

	// Lower parchment & codex storage shelf.
	shelfY := deskH * 0.44
	mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, 0, shelfY, deskZ, deskW*0.86, 0.04, deskD*0.64, 0, 0, 0)
	// Stacked parchment codices on lower shelf.
	for i := 0; i < 3; i++ {
		cy := shelfY + 0.045 + float64(i)*0.055
		mnstAddLocalBox(&bs.altarCloth, ox, oy, oz, yaw, -deskW*0.18+rng.RangeF(-0.02, 0.02), cy, deskZ, 0.28, 0.042, 0.22, 0, rng.RangeF(-0.14, 0.14), 0)
		mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, -deskW*0.18, cy+0.024, deskZ, 0.29, 0.010, 0.23, 0, 0, 0)
	}

	// Steeply slanted oak writing desktop + raised book-stop lip + upper shelf.
	slopeAngle := 0.34
	mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, 0, deskH+0.08, deskZ+0.02, deskW, 0.055, deskD*0.86, slopeAngle, 0, 0)
	mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, 0, deskH-0.02, deskZ+deskD*0.40, deskW, 0.05, 0.035, 0, 0, 0)
	// Backboard & upper ink/codex ledge.
	topLedgeY := h * 0.90
	mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, 0, deskH+(topLedgeY-deskH)*0.5, deskZ-deskD*0.42, deskW, topLedgeY-deskH, 0.055, 0, 0, 0)
	mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, 0, topLedgeY, deskZ-deskD*0.30, deskW*0.96, 0.045, deskD*0.32, 0, 0, 0)

	// Open illuminated manuscript codex resting on the slanted desk.
	mnstAddLocalBox(&bs.darkOak, ox, oy, oz, yaw, -0.05, deskH+0.125, deskZ+0.03, 0.46, 0.025, 0.32, slopeAngle, 0, 0)
	mnstAddLocalBox(&bs.altarCloth, ox, oy, oz, yaw, -0.05, deskH+0.145, deskZ+0.035, 0.43, 0.022, 0.29, slopeAngle, 0, 0)
	// Gilded & ruby illumination initial on the parchment page.
	mnstAddLocalBox(&bs.gildedGold, ox, oy, oz, yaw, -0.15, deskH+0.16, deskZ+0.01, 0.075, 0.008, 0.075, slopeAngle, 0, 0)
	mnstAddLocalBox(&bs.stainedRuby, ox, oy, oz, yaw, 0.06, deskH+0.16, deskZ+0.05, 0.09, 0.008, 0.06, slopeAngle, 0, 0)

	// Cast-bronze inkpot & quill on upper ledge + tallow candle with glowing flame.
	mnstAddLocalCyl(&bs.castBronze, ox, oy, oz, yaw, [3]float64{deskW * 0.28, topLedgeY + 0.02, deskZ - deskD*0.28}, [3]float64{deskW * 0.28, topLedgeY + 0.09, deskZ - deskD*0.28}, 0.038, 0.028, 8, true, true)
	mnstAddLocalCyl(&bs.altarCloth, ox, oy, oz, yaw, [3]float64{deskW * 0.28, topLedgeY + 0.07, deskZ - deskD*0.28}, [3]float64{deskW*0.28 + 0.09, topLedgeY + 0.26, deskZ - deskD*0.24}, 0.008, 0.016, 5, true, true)

	// Brass candlestick + wax taper + glowing candle flame on left side of upper ledge.
	cx := -deskW * 0.32
	cz := deskZ - deskD*0.28
	mnstAddLocalCyl(&bs.castBronze, ox, oy, oz, yaw, [3]float64{cx, topLedgeY + 0.02, cz}, [3]float64{cx, topLedgeY + 0.06, cz}, 0.065, 0.024, 8, true, true)
	mnstAddLocalCyl(&bs.altarCloth, ox, oy, oz, yaw, [3]float64{cx, topLedgeY + 0.06, cz}, [3]float64{cx, topLedgeY + 0.20, cz}, 0.022, 0.020, 6, true, true)
	bs.candleFlame.AddSphere(mnstLocalPoint(ox, oy, oz, yaw, cx, topLedgeY+0.225, cz), 0.028, 6, 4)

	// 3-legged turned oak monk's stool tucked in front of desk.
	stoolZ := d * 0.32
	stoolH := h * 0.34
	mnstAddLocalCyl(&bs.darkOak, ox, oy, oz, yaw, [3]float64{0, stoolH - 0.045, stoolZ}, [3]float64{0, stoolH, stoolZ}, 0.20, 0.20, 10, true, true)
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + 0.4
		topP := [3]float64{math.Cos(ang) * 0.11, stoolH - 0.04, stoolZ + math.Sin(ang)*0.11}
		botP := [3]float64{math.Cos(ang) * 0.18, 0, stoolZ + math.Sin(ang)*0.18}
		mnstAddLocalCyl(&bs.darkOak, ox, oy, oz, yaw, botP, topP, 0.024, 0.028, 6, true, true)
	}
}

// -----------------------------------------------------------------------------
// Preset 8: cloister-courtyard
// -----------------------------------------------------------------------------

func mnstBuildCloisterCourtyard(bs *mnstBuilderSet, w, d, h float64, rng *mnstRNG) {
	// Dressed-stone abbey courtyard paving slab + central mossy cloister garth lawn.
	slabH := 0.22
	bs.dressedStone.AddBox([3]float64{0, slabH * 0.5, 0}, [3]float64{w, slabH, d}, 0, 0, 0)
	bs.mossAccent.AddBox([3]float64{0, slabH + 0.03, 0}, [3]float64{w * 0.46, 0.06, d * 0.46}, 0, 0, 0)
	// Carved stone curb framing the central garth.
	curbHalf := w * 0.24
	for _, side := range []float64{-1, 1} {
		bs.carvedTrim.AddBox([3]float64{0, slabH + 0.10, side * curbHalf}, [3]float64{w * 0.50, 0.20, 0.24}, 0, 0, 0)
		bs.carvedTrim.AddBox([3]float64{side * curbHalf, slabH + 0.10, 0}, [3]float64{0.24, 0.20, d * 0.50}, 0, 0, 0)
	}

	// Perimeter cloister arcade: 2 arches along back wall, 2 arches along left walkway.
	mnstBuildCloisterArch(bs, -w*0.18, slabH, -d*0.38, 0, 3.40, 1.10, 4.20, rng)
	mnstBuildCloisterArch(bs, w*0.10, slabH, -d*0.38, 0, 3.40, 1.10, 4.20, rng)
	mnstBuildCloisterArch(bs, -w*0.38, slabH, -d*0.10, math.Pi*0.5, 3.40, 1.10, 4.20, rng)
	mnstBuildCloisterArch(bs, -w*0.38, slabH, d*0.18, math.Pi*0.5, 3.40, 1.10, 4.20, rng)

	// Stained-glass chapel wall bay on the right flank.
	mnstBuildStainedWindow(bs, w*0.38, slabH, d*0.14, -math.Pi*0.5, 2.40, 0.65, 4.50, rng)

	// Abbey bell tower rising at the rear-right corner.
	mnstBuildBellTower(bs, w*0.33, slabH, -d*0.31, 0, 3.40, 3.40, h-slabH, rng)

	// Central sanctuary altar shrine on the cloister garth axis.
	mnstBuildAltarShrine(bs, 0, slabH+0.05, 0, 0, 2.80, 1.90, 2.55, rng)

	// Pew row facing the central shrine & scriptorium desk tucked under the left arcade.
	mnstBuildPewRow(bs, 0, slabH, d*0.30, 0, 3.00, 1.65, 1.10, rng)
	mnstBuildScriptoriumDesk(bs, -w*0.26, slabH, -d*0.22, math.Pi*0.25, 1.40, 1.25, 1.38, rng)
}

// BuildMonastery generates a procedural medieval cloister, cathedral, or monastery prop
// aligned flush to y = 0 with clean UVs, outward unit normals, tangents, and distinct PBR materials.
func BuildMonastery(opts MonasteryOptions) (*scenemodel.Built, MonasteryReport, error) {
	norm, err := mnstResolveOptions(opts)
	if err != nil {
		return nil, MonasteryReport{}, err
	}

	rng := mnstNewRNG(norm.seed)
	var bs mnstBuilderSet

	switch norm.preset {
	case MonasteryTypeCloisterArch:
		mnstBuildCloisterArch(&bs, 0, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case MonasteryTypeStainedWindow:
		mnstBuildStainedWindow(&bs, 0, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case MonasteryTypePipeOrgan:
		mnstBuildPipeOrgan(&bs, 0, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case MonasteryTypePewRow:
		mnstBuildPewRow(&bs, 0, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case MonasteryTypeBellTower:
		mnstBuildBellTower(&bs, 0, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case MonasteryTypeAltarShrine:
		mnstBuildAltarShrine(&bs, 0, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case MonasteryTypeScriptoriumDesk:
		mnstBuildScriptoriumDesk(&bs, 0, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case MonasteryTypeCloisterCourtyard:
		mnstBuildCloisterCourtyard(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := mnstSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range mnstAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type mnstSlot struct {
		name      string
		builder   *mnstMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []mnstSlot{
		{
			name:      "dressed_stone",
			builder:   &bs.dressedStone,
			color:     pal.dressedStone,
			roughness: 0.84,
			metallic:  0.0,
		},
		{
			name:      "carved_trim",
			builder:   &bs.carvedTrim,
			color:     pal.carvedTrim,
			roughness: 0.78,
			metallic:  0.0,
		},
		{
			name:      "moss_accent",
			builder:   &bs.mossAccent,
			color:     pal.mossAccent,
			roughness: 0.92,
			metallic:  0.0,
		},
		{
			name:      "dark_oak",
			builder:   &bs.darkOak,
			color:     pal.darkOak,
			roughness: 0.62,
			metallic:  0.02,
		},
		{
			name:      "slate_roof",
			builder:   &bs.slateRoof,
			color:     pal.slateRoof,
			roughness: 0.72,
			metallic:  0.05,
		},
		{
			name:      "cast_bronze",
			builder:   &bs.castBronze,
			color:     pal.castBronze,
			roughness: 0.34,
			metallic:  0.86,
		},
		{
			name:      "gilded_gold",
			builder:   &bs.gildedGold,
			color:     pal.gildedGold,
			roughness: 0.22,
			metallic:  0.92,
		},
		{
			name:      "organ_tin",
			builder:   &bs.organTin,
			color:     pal.organTin,
			roughness: 0.20,
			metallic:  0.90,
		},
		{
			name:      "altar_cloth",
			builder:   &bs.altarCloth,
			color:     pal.altarCloth,
			roughness: 0.88,
			metallic:  0.0,
		},
		{
			name:      "stained_ruby",
			builder:   &bs.stainedRuby,
			color:     pal.stainedRubyBase,
			roughness: 0.16,
			metallic:  0.04,
			emissive:  pal.stainedRubyEmit,
		},
		{
			name:      "stained_sapphire",
			builder:   &bs.stainedSapph,
			color:     pal.stainedSapphBase,
			roughness: 0.16,
			metallic:  0.04,
			emissive:  pal.stainedSapphEmit,
		},
		{
			name:      "candle_flame",
			builder:   &bs.candleFlame,
			color:     pal.candleFlameBase,
			roughness: 0.12,
			metallic:  0.0,
			emissive:  pal.candleFlameEmit,
		},
	}

	var (
		parts       []scenemodel.Part
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasUVs      = true
		hasTangents = true
		hasEmissive = false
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
			return nil, MonasteryReport{}, fmt.Errorf("scene: monastery %s %s tangents: %w", norm.preset, sl.name, err)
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
		if sl.emissive.X > 0 || sl.emissive.Y > 0 || sl.emissive.Z > 0 {
			hasEmissive = true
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
		return nil, MonasteryReport{}, fmt.Errorf("scene: monastery %q produced no geometry", norm.preset)
	}

	nodeName := "monastery_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MonasteryReport{}, err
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

	report := MonasteryReport{
		Type:        norm.preset,
		Style:       norm.style,
		Width:       scenescatter.Round6(bounds.Max[0] - bounds.Min[0]),
		Depth:       scenescatter.Round6(bounds.Max[2] - bounds.Min[2]),
		Height:      scenescatter.Round6(bounds.Max[1] - bounds.Min[1]),
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
		HasEmissive: hasEmissive,
	}
	return built, report, nil
}

// BuildMonasterySceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated monastery
// GLB asset under cathedral/cloister lighting with hero framing.
func BuildMonasterySceneDoc(glbRelPath string, report MonasteryReport) *sceneformat.SceneDoc {
	_, pal, err := mnstResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = mnstResolveStyle(DefaultMonasteryStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.4, radius*2.65)

	az := 0.46
	el := 0.22
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.85, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := mnstLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(160.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.76)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "monastery_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    mnstRoundF32(camX),
			Y:    mnstRoundF32(camY),
			PosZ: mnstRoundF32(camZ),
			RotX: mnstRoundF32(camPitch),
			RotY: mnstRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "cloister_key",
			Name: "Cloister Key Light",
			X:    mnstRoundF32(cx - dist*0.58),
			Y:    mnstRoundF32(cy + dist*1.08),
			PosZ: mnstRoundF32(cz + dist*0.60),
			RotX: -0.72,
			RotY: -0.48,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "nave_rim",
			Name: "Nave Rim Light",
			X:    mnstRoundF32(cx + dist*0.80),
			Y:    mnstRoundF32(cy + dist*0.54),
			PosZ: mnstRoundF32(cz - dist*0.74),
			RotX: -0.34,
			RotY: 2.38,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "sanctuary_glow",
			Name: "Sanctuary Candlelight",
			X:    mnstRoundF32(cx + spanX*0.10),
			Y:    mnstRoundF32(max(1.20, spanY*0.55)),
			PosZ: mnstRoundF32(cz + spanZ*0.26),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     mnstRoundF32(max(7.0, radius*3.6)),
			},
		},
		{
			ID:    modelID,
			Name:  "Monastery " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Medieval Monastery - " + report.Type,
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
				Color:         pal.fogHex,
				Density:       fogDensity,
				MaxOpacity:    &fogMaxOp,
				HeightEnabled: true,
				HeightBase:    0,
				HeightFalloff: 0.22,
				HeightDensity: fogDensity,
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

// BuildMonasterySceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated monastery asset.
func BuildMonasterySceneYAML(glbRelPath string, report MonasteryReport) ([]byte, error) {
	doc := BuildMonasterySceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate monastery scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode monastery scene: %w", err)
	}
	return raw, nil
}

func mnstLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(mnstClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func mnstRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
