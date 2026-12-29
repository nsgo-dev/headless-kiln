package sceneclinic

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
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

// Supported procedural vintage big-top circus and acrobatics arena presets for BuildCircus.
const (
	CircusTypeBigTopTent        = "big-top-tent"
	CircusTypeCircusRing        = "circus-ring"
	CircusTypeTrapezeRig        = "trapeze-rig"
	CircusTypeCannonProp        = "cannon-prop"
	CircusTypeWagonCaravan      = "wagon-caravan"
	CircusTypePerformerPedestal = "performer-pedestal"
	CircusTypeSpotlightStand    = "spotlight-stand"
	CircusTypeCircusGround      = "circus-ground"
)

// Supported visual styles for procedural circus and fairground assets.
const (
	CircusStyleVintageScarlet = "vintage-scarlet"
	CircusStyleRoyalGold      = "royal-gold"
	CircusStyleMidnightTroupe = "midnight-troupe"
	CircusStyleFadedCreepy    = "faded-creepy"
)

// Defaults for procedural circus generation.
const (
	DefaultCircusType  = CircusTypeBigTopTent
	DefaultCircusStyle = CircusStyleVintageScarlet
	DefaultCircusSeed  = int64(1)
)

// CircusTypes returns all 8 supported circus presets in canonical order.
func CircusTypes() []string {
	return []string{
		CircusTypeBigTopTent,
		CircusTypeCircusRing,
		CircusTypeTrapezeRig,
		CircusTypeCannonProp,
		CircusTypeWagonCaravan,
		CircusTypePerformerPedestal,
		CircusTypeSpotlightStand,
		CircusTypeCircusGround,
	}
}

// CircusStyles returns all 4 supported circus visual styles in canonical order.
func CircusStyles() []string {
	return []string{
		CircusStyleVintageScarlet,
		CircusStyleRoyalGold,
		CircusStyleMidnightTroupe,
		CircusStyleFadedCreepy,
	}
}

// CircusOptions configures procedural vintage big-top circus and acrobatics prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, UVs, outward unit
// normals, tangents, and distinct PBR materials.
type CircusOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// CircusReport summarizes a generated procedural circus asset.
type CircusReport struct {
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

type crcsDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func crcsDefaultDims(preset string) (crcsDefaults, bool) {
	switch preset {
	case CircusTypeBigTopTent:
		return crcsDefaults{Width: 12.40, Depth: 8.80, Height: 8.20}, true
	case CircusTypeCircusRing:
		return crcsDefaults{Width: 8.20, Depth: 8.20, Height: 1.85}, true
	case CircusTypeTrapezeRig:
		return crcsDefaults{Width: 6.80, Depth: 5.40, Height: 7.40}, true
	case CircusTypeCannonProp:
		return crcsDefaults{Width: 2.10, Depth: 4.20, Height: 2.65}, true
	case CircusTypeWagonCaravan:
		return crcsDefaults{Width: 2.65, Depth: 5.40, Height: 3.35}, true
	case CircusTypePerformerPedestal:
		return crcsDefaults{Width: 1.95, Depth: 1.95, Height: 2.60}, true
	case CircusTypeSpotlightStand:
		return crcsDefaults{Width: 1.15, Depth: 1.25, Height: 2.35}, true
	case CircusTypeCircusGround:
		return crcsDefaults{Width: 14.60, Depth: 14.60, Height: 7.60}, true
	default:
		return crcsDefaults{}, false
	}
}

type crcsStylePalette struct {
	canvasPrimary math3d.Vec4
	canvasCream   math3d.Vec4
	sawdust       math3d.Vec4
	caravanWood   math3d.Vec4
	timberPole    math3d.Vec4
	gildedBrass   math3d.Vec4
	darkIron      math3d.Vec4
	ropeRigging   math3d.Vec4
	velvetDrape   math3d.Vec4
	marqueeBase   math3d.Vec4
	marqueeEmit   math3d.Vec3
	spotBase      math3d.Vec4
	spotEmit      math3d.Vec3
	skyZenith     string
	skyHorizon    string
	skyGround     string
	ambientHex    string
	fogHex        string
	keyHex        string
	rimHex        string
	pointHex      string
	ambInt        float32
	iblInt        float32
	keyInt        float32
	rimInt        float32
	pointInt      float32
	fogDensity    float32
	exposure      float32
}

func crcsResolveStyle(style string) (string, crcsStylePalette, error) {
	s := strings.ToLower(strings.TrimSpace(style))
	if s == "" {
		s = DefaultCircusStyle
	}
	switch s {
	case CircusStyleVintageScarlet:
		return s, crcsStylePalette{
			canvasPrimary: math3d.Vec4{X: 0.72, Y: 0.11, Z: 0.12, W: 1.0},
			canvasCream:   math3d.Vec4{X: 0.93, Y: 0.87, Z: 0.74, W: 1.0},
			sawdust:       math3d.Vec4{X: 0.76, Y: 0.61, Z: 0.39, W: 1.0},
			caravanWood:   math3d.Vec4{X: 0.52, Y: 0.16, Z: 0.13, W: 1.0},
			timberPole:    math3d.Vec4{X: 0.28, Y: 0.18, Z: 0.11, W: 1.0},
			gildedBrass:   math3d.Vec4{X: 0.89, Y: 0.71, Z: 0.26, W: 1.0},
			darkIron:      math3d.Vec4{X: 0.14, Y: 0.14, Z: 0.16, W: 1.0},
			ropeRigging:   math3d.Vec4{X: 0.72, Y: 0.62, Z: 0.44, W: 1.0},
			velvetDrape:   math3d.Vec4{X: 0.56, Y: 0.06, Z: 0.09, W: 1.0},
			marqueeBase:   math3d.Vec4{X: 1.00, Y: 0.92, Z: 0.70, W: 1.0},
			marqueeEmit:   math3d.Vec3{X: 3.10, Y: 2.25, Z: 0.95},
			spotBase:      math3d.Vec4{X: 1.00, Y: 0.96, Z: 0.84, W: 1.0},
			spotEmit:      math3d.Vec3{X: 3.80, Y: 3.25, Z: 2.20},
			skyZenith:     "#1c2748",
			skyHorizon:    "#d47a56",
			skyGround:     "#3b2b20",
			ambientHex:    "#9c8270",
			fogHex:        "#6e4a3d",
			keyHex:        "#ffdcb2",
			rimHex:        "#ff9662",
			pointHex:      "#ffbe5c",
			ambInt:        0.38,
			iblInt:        0.44,
			keyInt:        2.20,
			rimInt:        0.72,
			pointInt:      2.60,
			fogDensity:    0.011,
			exposure:      1.04,
		}, nil
	case CircusStyleRoyalGold:
		return s, crcsStylePalette{
			canvasPrimary: math3d.Vec4{X: 0.11, Y: 0.20, Z: 0.48, W: 1.0},
			canvasCream:   math3d.Vec4{X: 0.96, Y: 0.91, Z: 0.78, W: 1.0},
			sawdust:       math3d.Vec4{X: 0.80, Y: 0.66, Z: 0.44, W: 1.0},
			caravanWood:   math3d.Vec4{X: 0.14, Y: 0.24, Z: 0.50, W: 1.0},
			timberPole:    math3d.Vec4{X: 0.24, Y: 0.16, Z: 0.10, W: 1.0},
			gildedBrass:   math3d.Vec4{X: 0.96, Y: 0.78, Z: 0.28, W: 1.0},
			darkIron:      math3d.Vec4{X: 0.15, Y: 0.16, Z: 0.20, W: 1.0},
			ropeRigging:   math3d.Vec4{X: 0.78, Y: 0.68, Z: 0.46, W: 1.0},
			velvetDrape:   math3d.Vec4{X: 0.60, Y: 0.08, Z: 0.14, W: 1.0},
			marqueeBase:   math3d.Vec4{X: 1.00, Y: 0.94, Z: 0.74, W: 1.0},
			marqueeEmit:   math3d.Vec3{X: 3.40, Y: 2.55, Z: 1.05},
			spotBase:      math3d.Vec4{X: 1.00, Y: 0.97, Z: 0.88, W: 1.0},
			spotEmit:      math3d.Vec3{X: 3.90, Y: 3.45, Z: 2.40},
			skyZenith:     "#162854",
			skyHorizon:    "#d8b074",
			skyGround:     "#2e2a24",
			ambientHex:    "#989ec0",
			fogHex:        "#565c78",
			keyHex:        "#ffe8bf",
			rimHex:        "#ffd078",
			pointHex:      "#ffd468",
			ambInt:        0.42,
			iblInt:        0.50,
			keyInt:        2.35,
			rimInt:        0.80,
			pointInt:      2.80,
			fogDensity:    0.010,
			exposure:      1.05,
		}, nil
	case CircusStyleMidnightTroupe:
		return s, crcsStylePalette{
			canvasPrimary: math3d.Vec4{X: 0.22, Y: 0.10, Z: 0.34, W: 1.0},
			canvasCream:   math3d.Vec4{X: 0.70, Y: 0.72, Z: 0.80, W: 1.0},
			sawdust:       math3d.Vec4{X: 0.42, Y: 0.36, Z: 0.34, W: 1.0},
			caravanWood:   math3d.Vec4{X: 0.18, Y: 0.12, Z: 0.28, W: 1.0},
			timberPole:    math3d.Vec4{X: 0.14, Y: 0.12, Z: 0.16, W: 1.0},
			gildedBrass:   math3d.Vec4{X: 0.76, Y: 0.62, Z: 0.38, W: 1.0},
			darkIron:      math3d.Vec4{X: 0.10, Y: 0.11, Z: 0.15, W: 1.0},
			ropeRigging:   math3d.Vec4{X: 0.52, Y: 0.48, Z: 0.46, W: 1.0},
			velvetDrape:   math3d.Vec4{X: 0.30, Y: 0.08, Z: 0.38, W: 1.0},
			marqueeBase:   math3d.Vec4{X: 0.96, Y: 0.76, Z: 1.00, W: 1.0},
			marqueeEmit:   math3d.Vec3{X: 2.65, Y: 1.40, Z: 3.30},
			spotBase:      math3d.Vec4{X: 0.86, Y: 0.92, Z: 1.00, W: 1.0},
			spotEmit:      math3d.Vec3{X: 2.40, Y: 2.85, Z: 3.90},
			skyZenith:     "#070818",
			skyHorizon:    "#231942",
			skyGround:     "#100d1c",
			ambientHex:    "#585082",
			fogHex:        "#181430",
			keyHex:        "#b8c8ff",
			rimHex:        "#c97aff",
			pointHex:      "#ffb86c",
			ambInt:        0.26,
			iblInt:        0.32,
			keyInt:        1.75,
			rimInt:        0.92,
			pointInt:      3.10,
			fogDensity:    0.015,
			exposure:      1.08,
		}, nil
	case CircusStyleFadedCreepy:
		return s, crcsStylePalette{
			canvasPrimary: math3d.Vec4{X: 0.44, Y: 0.21, Z: 0.19, W: 1.0},
			canvasCream:   math3d.Vec4{X: 0.66, Y: 0.61, Z: 0.49, W: 1.0},
			sawdust:       math3d.Vec4{X: 0.46, Y: 0.42, Z: 0.33, W: 1.0},
			caravanWood:   math3d.Vec4{X: 0.31, Y: 0.24, Z: 0.20, W: 1.0},
			timberPole:    math3d.Vec4{X: 0.19, Y: 0.16, Z: 0.13, W: 1.0},
			gildedBrass:   math3d.Vec4{X: 0.54, Y: 0.47, Z: 0.26, W: 1.0},
			darkIron:      math3d.Vec4{X: 0.16, Y: 0.15, Z: 0.14, W: 1.0},
			ropeRigging:   math3d.Vec4{X: 0.48, Y: 0.44, Z: 0.34, W: 1.0},
			velvetDrape:   math3d.Vec4{X: 0.32, Y: 0.11, Z: 0.12, W: 1.0},
			marqueeBase:   math3d.Vec4{X: 0.84, Y: 0.90, Z: 0.64, W: 1.0},
			marqueeEmit:   math3d.Vec3{X: 1.55, Y: 1.95, Z: 0.82},
			spotBase:      math3d.Vec4{X: 0.88, Y: 0.96, Z: 0.78, W: 1.0},
			spotEmit:      math3d.Vec3{X: 2.10, Y: 2.65, Z: 1.45},
			skyZenith:     "#141a18",
			skyHorizon:    "#4a5248",
			skyGround:     "#1c1d18",
			ambientHex:    "#606a5c",
			fogHex:        "#363d35",
			keyHex:        "#c9d4be",
			rimHex:        "#8fa67e",
			pointHex:      "#c8d67a",
			ambInt:        0.30,
			iblInt:        0.34,
			keyInt:        1.55,
			rimInt:        0.65,
			pointInt:      2.15,
			fogDensity:    0.022,
			exposure:      0.98,
		}, nil
	default:
		return "", crcsStylePalette{}, fmt.Errorf("scene: unsupported circus style %q (want one of: %s)", style, strings.Join(CircusStyles(), ", "))
	}
}

type crcsResolvedOpts struct {
	preset  string
	style   string
	palette crcsStylePalette
	width   float64
	depth   float64
	height  float64
	defDims crcsDefaults
	seed    int64
}

func crcsResolveOptions(opts CircusOptions) (crcsResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultCircusType
	}
	defs, ok := crcsDefaultDims(preset)
	if !ok {
		return crcsResolvedOpts{}, fmt.Errorf("scene: unsupported circus type %q (want one of: %s)", opts.Type, strings.Join(CircusTypes(), ", "))
	}

	style, pal, err := crcsResolveStyle(opts.Style)
	if err != nil {
		return crcsResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	}
	if !crcsIsPosFinite(w) {
		return crcsResolvedOpts{}, fmt.Errorf("scene: circus width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	}
	if !crcsIsPosFinite(d) {
		return crcsResolvedOpts{}, fmt.Errorf("scene: circus depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defs.Height
	}
	if !crcsIsPosFinite(h) {
		return crcsResolvedOpts{}, fmt.Errorf("scene: circus height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultCircusSeed
	}

	return crcsResolvedOpts{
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

func crcsIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// crcsRNG is a deterministic xorshift64* PRNG for circus prop variations.
type crcsRNG struct {
	state uint64
}

func crcsNewRNG(seed int64) *crcsRNG {
	s := uint64(seed) ^ 0x4349524355533334
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &crcsRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *crcsRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *crcsRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *crcsRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

// crcsMeshBuilder accumulates geometry for one PBR material slot.
type crcsMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type crcsBuilderSet struct {
	canvasPrimary crcsMeshBuilder
	canvasCream   crcsMeshBuilder
	sawdust       crcsMeshBuilder
	caravanWood   crcsMeshBuilder
	timberPole    crcsMeshBuilder
	gildedBrass   crcsMeshBuilder
	darkIron      crcsMeshBuilder
	ropeRigging   crcsMeshBuilder
	velvetDrape   crcsMeshBuilder
	marqueeGlow   crcsMeshBuilder
	spotlightLens crcsMeshBuilder
}

func crcsAllBuilders(bs *crcsBuilderSet) []*crcsMeshBuilder {
	return []*crcsMeshBuilder{
		&bs.canvasPrimary,
		&bs.canvasCream,
		&bs.sawdust,
		&bs.caravanWood,
		&bs.timberPole,
		&bs.gildedBrass,
		&bs.darkIron,
		&bs.ropeRigging,
		&bs.velvetDrape,
		&bs.marqueeGlow,
		&bs.spotlightLens,
	}
}

func crcsVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func crcsVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func crcsVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func crcsVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func crcsVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func crcsVecNorm(a [3]float64) [3]float64 {
	l := crcsVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func crcsRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func crcsRotY(p [3]float64, yaw float64) [3]float64 {
	if yaw == 0 {
		return p
	}
	c, s := math.Cos(yaw), math.Sin(yaw)
	return [3]float64{p[0]*c + p[2]*s, p[1], -p[0]*s + p[2]*c}
}

func crcsClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func crcsToVec3(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func crcsPerpBasis(dir [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := crcsVecNorm(crcsVecCross(up, dir))
	v := crcsVecNorm(crcsVecCross(dir, u))
	return u, v
}

func (b *crcsMeshBuilder) AddTri(a, c, d [3]float64, uvA, uvC, uvD [2]float64) {
	cr := crcsVecCross(crcsVecSub(c, a), crcsVecSub(d, a))
	if crcsVecLen(cr) < 1e-12 {
		return
	}
	nv := crcsToVec3(crcsVecNorm(cr))
	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos, crcsToVec3(a), crcsToVec3(c), crcsToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: float32(uvA[0]), Y: float32(uvA[1])},
		math3d.Vec2{X: float32(uvC[0]), Y: float32(uvC[1])},
		math3d.Vec2{X: float32(uvD[0]), Y: float32(uvD[1])},
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *crcsMeshBuilder) AddQuad(a, c, d, e [3]float64, uScale, vScale float64) {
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

func (b *crcsMeshBuilder) AddDoubleQuad(a, c, d, e [3]float64, uScale, vScale float64) {
	b.AddQuad(a, c, d, e, uScale, vScale)
	b.AddQuad(e, d, c, a, uScale, vScale)
}

func (b *crcsMeshBuilder) AddBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	corners := [8][3]float64{
		{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {-hx, hy, -hz},
		{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz},
	}
	for i := range corners {
		corners[i] = crcsVecAdd(crcsRotEuler(corners[i], rx, ry, rz), center)
	}
	b.AddQuad(corners[4], corners[5], corners[6], corners[7], size[0], size[1])
	b.AddQuad(corners[1], corners[0], corners[3], corners[2], size[0], size[1])
	b.AddQuad(corners[5], corners[1], corners[2], corners[6], size[2], size[1])
	b.AddQuad(corners[0], corners[4], corners[7], corners[3], size[2], size[1])
	b.AddQuad(corners[7], corners[6], corners[2], corners[3], size[0], size[2])
	b.AddQuad(corners[0], corners[1], corners[5], corners[4], size[0], size[2])
}

func (b *crcsMeshBuilder) AddCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := crcsVecSub(p1, p0)
	length := crcsVecLen(axis)
	if length < 1e-6 {
		return
	}
	dir := crcsVecScale(axis, 1.0/length)
	u, v := crcsPerpBasis(dir)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := crcsVecAdd(crcsVecScale(u, ca), crcsVecScale(v, sa))
		ring0[i] = crcsVecAdd(p0, crcsVecScale(radial, r0))
		ring1[i] = crcsVecAdd(p1, crcsVecScale(radial, r1))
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

// addTubeWall adds a tube with a wall: outside it widens from r0 at p0 to r1 at p1, inside it has the radius rIn all along.
func (b *crcsMeshBuilder) addTubeWall(p0, p1 [3]float64, r0, r1, rIn float64, segs int) {
	axis := crcsVecSub(p1, p0)
	length := crcsVecLen(axis)
	if length < 1e-6 {
		return
	}
	u, v := crcsPerpBasis(crcsVecScale(axis, 1.0/length))
	at := func(c [3]float64, r float64, i int) [3]float64 {
		ang := 2.0 * math.Pi * float64(i%segs) / float64(segs)
		return crcsVecAdd(c, crcsVecAdd(crcsVecScale(u, r*math.Cos(ang)), crcsVecScale(v, r*math.Sin(ang))))
	}
	arc := 2.0 * math.Pi * r1 / float64(segs)
	for i := 0; i < segs; i++ {
		b.AddQuad(at(p0, r0, i), at(p0, r0, i+1), at(p1, r1, i+1), at(p1, r1, i), arc, length)
		b.AddQuad(at(p1, r1, i), at(p1, r1, i+1), at(p1, rIn, i+1), at(p1, rIn, i), arc, r1-rIn)
		b.AddQuad(at(p1, rIn, i), at(p1, rIn, i+1), at(p0, rIn, i+1), at(p0, rIn, i), arc, length)
		b.AddQuad(at(p0, rIn, i), at(p0, rIn, i+1), at(p0, r0, i+1), at(p0, r0, i), arc, r0-rIn)
	}
}

// addBore adds the inside of a round hole: its wall from the floor at p0 to the mouth at p1, and the floor.
func (b *crcsMeshBuilder) addBore(p0, p1 [3]float64, r0, r1 float64, segs int) {
	firstVertex, firstIndex := len(b.Nrm), len(b.Idx)
	b.AddCylinderBetween(p0, p1, r0, r1, segs, true, false)
	for i := firstVertex; i < len(b.Nrm); i++ {
		b.Nrm[i] = b.Nrm[i].Scale(-1)
	}
	for i := firstIndex; i+2 < len(b.Idx); i += 3 {
		b.Idx[i+1], b.Idx[i+2] = b.Idx[i+2], b.Idx[i+1]
	}
}

func (b *crcsMeshBuilder) AddSphere(center [3]float64, radius float64, lonSegs, latSegs int) {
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
			a := grid[lat][lon]
			c := grid[lat+1][lon]
			d := grid[lat+1][lon+1]
			e := grid[lat][lon+1]
			if lat > 0 {
				b.AddTri(a, e, d, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1})
			}
			if lat < latSegs-1 {
				b.AddTri(a, d, c, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
}

func (b *crcsMeshBuilder) AddTorusArc(center [3]float64, majorR, minorR float64, startAng, endAng float64, majSegs, minSegs int, rx, ry, rz float64) {
	if majSegs < 3 {
		majSegs = 3
	}
	if minSegs < 4 {
		minSegs = 4
	}
	fullLoop := math.Abs((endAng-startAng)-2.0*math.Pi) < 1e-4
	steps := majSegs
	if !fullLoop {
		steps = majSegs + 1
	}
	grid := make([][][3]float64, steps)
	for i := 0; i < steps; i++ {
		t := float64(i) / float64(majSegs)
		u := startAng + (endAng-startAng)*t
		cu, su := math.Cos(u), math.Sin(u)
		grid[i] = make([][3]float64, minSegs)
		for j := 0; j < minSegs; j++ {
			v := 2.0 * math.Pi * float64(j) / float64(minSegs)
			cv, sv := math.Cos(v), math.Sin(v)
			rr := majorR + minorR*cv
			local := [3]float64{rr * cu, minorR * sv, rr * su}
			grid[i][j] = crcsVecAdd(crcsRotEuler(local, rx, ry, rz), center)
		}
	}
	for i := 0; i < majSegs; i++ {
		ni := i + 1
		if fullLoop {
			ni = (i + 1) % majSegs
		}
		u0 := float64(i) / float64(majSegs)
		u1 := float64(i+1) / float64(majSegs)
		for j := 0; j < minSegs; j++ {
			nj := (j + 1) % minSegs
			v0 := float64(j) / float64(minSegs)
			v1 := float64(j+1) / float64(minSegs)
			a := grid[i][j]
			c := grid[i][nj]
			d := grid[ni][nj]
			e := grid[ni][j]
			b.AddTri(a, c, d, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1})
			b.AddTri(a, d, e, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}
	if fullLoop {
		return
	}
	first, last := grid[0], grid[majSegs]
	for j := 1; j+1 < minSegs; j++ {
		uv := func(j int) [2]float64 {
			v := 2.0 * math.Pi * float64(j) / float64(minSegs)
			return [2]float64{0.5 + 0.5*math.Cos(v), 0.5 + 0.5*math.Sin(v)}
		}
		b.AddTri(first[0], first[j+1], first[j], uv(0), uv(j+1), uv(j))
		b.AddTri(last[0], last[j], last[j+1], uv(0), uv(j), uv(j+1))
	}
}

func (b *crcsMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)

		nx := float64(b.Nrm[i].X) * invX
		ny := float64(b.Nrm[i].Y) * invY
		nz := float64(b.Nrm[i].Z) * invZ
		nl := math.Sqrt(nx*nx + ny*ny + nz*nz)
		if nl > 1e-9 {
			b.Nrm[i] = math3d.Vec3{X: float32(nx / nl), Y: float32(ny / nl), Z: float32(nz / nl)}
		}
	}
}

func crcsSetBoundsY(bs *crcsBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range crcsAllBuilders(bs) {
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

// crcsLocalPt transforms a local point (lx, ly, lz) by yaw around Y and translates to (ox, 0, oz).
func crcsLocalPt(ox, oz, yaw, lx, ly, lz float64) [3]float64 {
	r := crcsRotY([3]float64{lx, ly, lz}, yaw)
	return [3]float64{ox + r[0], r[1], oz + r[2]}
}

// crcsAddSpokedWheel builds a vintage spoked circus carriage wheel aligned in the local YZ plane (axle along X).
func crcsAddSpokedWheel(bs *crcsBuilderSet, ox, oz, yaw float64, cx, cy, cz, radius, rimWidth float64, spokes int) {
	pt := func(lx, ly, lz float64) [3]float64 {
		return crcsLocalPt(ox, oz, yaw, cx+lx, cy+ly, cz+lz)
	}
	// Outer steel tire & wooden felloe ring (torus rotated so ring lies in YZ plane).
	tireR := rimWidth * 0.34
	felloeR := rimWidth * 0.44
	center := pt(0, 0, 0)
	bs.darkIron.AddTorusArc(center, radius-tireR*0.65, tireR, 0, 2*math.Pi, 22, 8, 0, yaw, math.Pi*0.5)
	bs.timberPole.AddTorusArc(center, radius-tireR*1.45, felloeR, 0, 2*math.Pi, 22, 8, 0, yaw, math.Pi*0.5)

	// Central wooden hub and brass hubcap.
	hubHalf := rimWidth * 0.85
	bs.timberPole.AddCylinderBetween(pt(-hubHalf, 0, 0), pt(hubHalf, 0, 0), radius*0.17, radius*0.17, 12, true, true)
	bs.gildedBrass.AddCylinderBetween(pt(hubHalf*0.75, 0, 0), pt(hubHalf*1.22, 0, 0), radius*0.13, radius*0.09, 12, true, true)
	bs.gildedBrass.AddCylinderBetween(pt(-hubHalf*0.75, 0, 0), pt(-hubHalf*1.22, 0, 0), radius*0.13, radius*0.09, 12, true, true)

	// Radial wooden spokes.
	if spokes < 6 {
		spokes = 6
	}
	spokeR := radius * 0.038
	innerR := radius * 0.14
	outerR := radius - tireR*1.55
	for i := 0; i < spokes; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(spokes)
		dy := math.Cos(ang)
		dz := math.Sin(ang)
		bs.timberPole.AddCylinderBetween(
			pt(0, dy*innerR, dz*innerR),
			pt(0, dy*outerR, dz*outerR),
			spokeR, spokeR*0.82, 6, false, false,
		)
	}
}

// crcsAddStarEmblem adds a raised 5-point gilded star emblem flush against a vertical surface, with a flat back for one that stands free.
func crcsAddStarEmblem(b *crcsMeshBuilder, center, right, up, normal [3]float64, outerR, innerR, depth float64) {
	front := crcsVecAdd(center, crcsVecScale(normal, depth))
	pts := make([][3]float64, 10)
	basePts := make([][3]float64, 10)
	for i := 0; i < 10; i++ {
		ang := math.Pi*0.5 + 2.0*math.Pi*float64(i)/10.0
		r := outerR
		if i%2 == 1 {
			r = innerR
		}
		off := crcsVecAdd(crcsVecScale(right, math.Cos(ang)*r), crcsVecScale(up, math.Sin(ang)*r))
		basePts[i] = crcsVecAdd(center, off)
		pts[i] = crcsVecAdd(center, crcsVecAdd(off, crcsVecScale(normal, depth*0.55)))
	}
	for i := 0; i < 10; i++ {
		ni := (i + 1) % 10
		b.AddTri(front, pts[i], pts[ni], [2]float64{0.5, 0.5}, [2]float64{0.8, 0.2}, [2]float64{0.2, 0.2})
		b.AddQuad(basePts[i], basePts[ni], pts[ni], pts[i], outerR, depth)
		b.AddTri(center, basePts[ni], basePts[i], [2]float64{0.5, 0.5}, [2]float64{0.2, 0.2}, [2]float64{0.8, 0.2})
	}
}

// crcsBuildBigTopTent builds a towering twin-peak striped canvas circus pavilion with central
// king poles, scalloped valance, pennant flags, guy-lines, and arched entrance drape.
func crcsBuildBigTopTent(bs *crcsBuilderSet, ox, oz, yaw, w, d, h float64, rng *crcsRNG) {
	pt := func(lx, ly, lz float64) [3]float64 {
		return crcsLocalPt(ox, oz, yaw, lx, ly, lz)
	}

	rx := w * 0.45
	rz := d * 0.44
	eaveY := h * 0.34
	peakY := h * 0.85
	poleTopY := h * 0.97
	peakSpanX := rx * 0.44
	saddleY := peakY * 0.82

	// Ground sawdust oval pad inside the tent footprint.
	floorSegs := 32
	for i := 0; i < floorSegs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(floorSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(floorSegs)
		p0 := pt(rx*0.97*math.Cos(a0), 0.04, rz*0.97*math.Sin(a0))
		p1 := pt(rx*0.97*math.Cos(a1), 0.04, rz*0.97*math.Sin(a1))
		pc := pt(0, 0.05, 0)
		bs.sawdust.AddTri(pc, p1, p0, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)}, [2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)})
		b0 := pt(rx*0.97*math.Cos(a0), 0.0, rz*0.97*math.Sin(a0))
		b1 := pt(rx*0.97*math.Cos(a1), 0.0, rz*0.97*math.Sin(a1))
		bs.sawdust.AddQuad(b0, b1, p1, p0, 0.8, 0.05)
	}

	// Twin-peak roof and striped perimeter side walls.
	segs := 32
	rings := 6
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		aMid := 0.5 * (a0 + a1)

		stripe := &bs.canvasPrimary
		if i%2 == 1 {
			stripe = &bs.canvasCream
		}

		// Determine ridge/peak target for each perimeter angle so the roof forms twin peaks.
		target := func(ang float64) (float64, float64) {
			cx := math.Cos(ang)
			if cx > 0.22 {
				return peakSpanX, peakY
			}
			if cx < -0.22 {
				return -peakSpanX, peakY
			}
			// Smooth saddle ridge between the two king poles.
			tx := (cx / 0.22) * peakSpanX
			u := math.Abs(cx) / 0.22
			ty := saddleY + (peakY-saddleY)*(u*u)
			return tx, ty
		}

		tx0, ty0 := target(a0)
		tx1, ty1 := target(a1)
		ex0, ez0 := rx*math.Cos(a0), rz*math.Sin(a0)
		ex1, ez1 := rx*math.Cos(a1), rz*math.Sin(a1)

		// Concave catenary roof panels from eave up to peak/ridge.
		for r := 0; r < rings; r++ {
			t0 := float64(r) / float64(rings)
			t1 := float64(r+1) / float64(rings)
			// Catenary sag profile: steeper near the peaks, gently flared near eaves.
			sag0 := math.Pow(t0, 1.55)
			sag1 := math.Pow(t1, 1.55)

			q00 := pt(ex0+(tx0-ex0)*t0, eaveY+(ty0-eaveY)*sag0, ez0*(1.0-t0))
			q10 := pt(ex1+(tx1-ex1)*t0, eaveY+(ty1-eaveY)*sag0, ez1*(1.0-t0))
			q11 := pt(ex1+(tx1-ex1)*t1, eaveY+(ty1-eaveY)*sag1, ez1*(1.0-t1))
			q01 := pt(ex0+(tx0-ex0)*t1, eaveY+(ty0-eaveY)*sag1, ez0*(1.0-t1))
			stripe.AddDoubleQuad(q00, q10, q11, q01, 1.2, 1.2)
		}

		// Perimeter side walls, leaving an entrance opening around +Z (ang ~ pi/2).
		frontDist := math.Abs(math.Mod(aMid+2*math.Pi, 2*math.Pi) - math.Pi*0.5)
		if frontDist > 0.24 {
			w00 := pt(ex0*0.97, 0.0, ez0*0.97)
			w10 := pt(ex1*0.97, 0.0, ez1*0.97)
			w11 := pt(ex1, eaveY, ez1)
			w01 := pt(ex0, eaveY, ez0)
			stripe.AddDoubleQuad(w00, w10, w11, w01, 1.0, eaveY)
		}

		// Scalloped eave valance hanging below the eave rim.
		valDrop := h * 0.068
		valOut := 1.025
		v0 := pt(ex0*valOut, eaveY, ez0*valOut)
		v1 := pt(ex1*valOut, eaveY, ez1*valOut)
		vm := pt(0.5*(ex0+ex1)*valOut*1.01, eaveY-valDrop, 0.5*(ez0+ez1)*valOut*1.01)
		vl := pt((ex0*0.78+ex1*0.22)*valOut, eaveY-valDrop*0.72, (ez0*0.78+ez1*0.22)*valOut)
		vr := pt((ex0*0.22+ex1*0.78)*valOut, eaveY-valDrop*0.72, (ez0*0.22+ez1*0.78)*valOut)
		stripe.AddTri(v0, vl, vm, [2]float64{0, 1}, [2]float64{0.25, 0.3}, [2]float64{0.5, 0})
		stripe.AddTri(v0, vm, v1, [2]float64{0, 1}, [2]float64{0.5, 0}, [2]float64{1, 1})
		stripe.AddTri(vm, vr, v1, [2]float64{0.5, 0}, [2]float64{0.75, 0.3}, [2]float64{1, 1})
		// Reverse face of valance for double-sided readability.
		stripe.AddTri(vm, vl, v0, [2]float64{0.5, 0}, [2]float64{0.25, 0.3}, [2]float64{0, 1})
		stripe.AddTri(v1, vm, v0, [2]float64{1, 1}, [2]float64{0.5, 0}, [2]float64{0, 1})
		stripe.AddTri(v1, vr, vm, [2]float64{1, 1}, [2]float64{0.75, 0.3}, [2]float64{0.5, 0})

		// Gilded tassel ball at the bottom tip of each scallop.
		bs.gildedBrass.AddSphere(vm, h*0.011, 6, 4)

		// Perimeter quarter-poles and guy-lines every 2nd segment.
		if i%2 == 0 && frontDist > 0.24 {
			bs.timberPole.AddCylinderBetween(pt(ex0*0.96, 0, ez0*0.96), pt(ex0, eaveY+0.12, ez0), 0.055, 0.048, 8, true, true)
			bs.gildedBrass.AddSphere(pt(ex0, eaveY+0.15, ez0), 0.075, 8, 6)
			// Outward guy-line and ground stake.
			stakeX := ex0 * 1.18
			stakeZ := ez0 * 1.18
			bs.ropeRigging.AddCylinderBetween(pt(ex0, eaveY, ez0), pt(stakeX, 0.14, stakeZ), 0.014, 0.014, 5, false, false)
			bs.timberPole.AddCylinderBetween(pt(stakeX, 0.0, stakeZ), pt(stakeX*1.02, 0.34, stakeZ*1.02), 0.032, 0.024, 6, true, true)
		}
	}

	// Twin central king poles rising through the roof peaks with gilded finials and pennant flags.
	flagPhase := rng.RangeF(-0.22, 0.22)
	for idx, px := range []float64{-peakSpanX, peakSpanX} {
		bs.timberPole.AddCylinderBetween(pt(px, 0, 0), pt(px, poleTopY, 0), 0.16, 0.11, 12, true, true)
		bs.gildedBrass.AddCylinderBetween(pt(px, peakY-0.12, 0), pt(px, peakY+0.12, 0), 0.28, 0.20, 12, true, true)
		bs.gildedBrass.AddSphere(pt(px, poleTopY+0.12, 0), 0.17, 10, 8)

		// Fluttering triangular pennant flag on each king pole.
		dirSign := 1.0
		if idx == 0 {
			dirSign = -1.0
		}
		flagLen := w * 0.13
		flagH := h * 0.075
		fTop := pt(px, poleTopY-0.06, 0)
		fBot := pt(px, poleTopY-0.06-flagH, 0)
		fTip := pt(px+dirSign*flagLen, poleTopY-0.06-flagH*0.42, math.Sin(flagPhase+float64(idx))*0.28)
		flagBuilder := &bs.canvasPrimary
		if idx%2 == 1 {
			flagBuilder = &bs.gildedBrass
		}
		flagBuilder.AddTri(fTop, fBot, fTip, [2]float64{0, 1}, [2]float64{0, 0}, [2]float64{1, 0.5})
		flagBuilder.AddTri(fTop, fTip, fBot, [2]float64{0, 1}, [2]float64{1, 0.5}, [2]float64{0, 0})
	}
	// Ridge rope cable connecting the two king poles.
	bs.ropeRigging.AddCylinderBetween(pt(-peakSpanX, peakY+0.02, 0), pt(peakSpanX, peakY+0.02, 0), 0.028, 0.028, 6, false, false)

	// Arched entrance portico on +Z with marquee sign, glowing bulbs, and parted velvet drapes.
	entW := w * 0.24
	entH := eaveY * 0.94
	entZ := rz * 1.05
	for _, side := range []float64{-1, 1} {
		px := side * entW * 0.5
		bs.timberPole.AddCylinderBetween(pt(px, 0, entZ), pt(px, entH, entZ), 0.11, 0.095, 10, true, true)
		bs.gildedBrass.AddCylinderBetween(pt(px, 0, entZ), pt(px, 0.24, entZ), 0.15, 0.13, 10, true, true)
		bs.gildedBrass.AddSphere(pt(px, entH+0.12, entZ), 0.14, 10, 6)

		// Parted velvet entrance curtain swept to the side.
		drapeSegs := 6
		for s := 0; s < drapeSegs; s++ {
			t0 := float64(s) / float64(drapeSegs)
			t1 := float64(s+1) / float64(drapeSegs)
			y0 := entH * (1.0 - t0)
			y1 := entH * (1.0 - t1)
			// Sweep outward at mid-height where tied back.
			in0 := side * (entW * (0.04 + 0.42*math.Sin(t0*math.Pi*0.72)))
			in1 := side * (entW * (0.04 + 0.42*math.Sin(t1*math.Pi*0.72)))
			outX := side * entW * 0.48
			d0 := pt(in0, y0, entZ-0.06)
			d1 := pt(outX, y0, entZ-0.04)
			d2 := pt(outX, y1, entZ-0.04)
			d3 := pt(in1, y1, entZ-0.06)
			bs.velvetDrape.AddDoubleQuad(d0, d1, d2, d3, 0.8, 0.6)
		}
		// Brass tie-back band.
		bs.gildedBrass.AddTorusArc(pt(side*entW*0.44, entH*0.36, entZ-0.05), 0.14, 0.032, 0, 2*math.Pi, 12, 6, 0, yaw, 0)
	}

	// Arched entrance header beam and gilded marquee crest.
	bs.caravanWood.AddBox(pt(0, entH+0.18, entZ), [3]float64{entW * 1.18, 0.46, 0.24}, 0, yaw, 0)
	bs.gildedBrass.AddBox(pt(0, entH+0.43, entZ), [3]float64{entW * 1.24, 0.08, 0.28}, 0, yaw, 0)
	bs.gildedBrass.AddBox(pt(0, entH-0.06, entZ), [3]float64{entW * 1.24, 0.08, 0.28}, 0, yaw, 0)
	// Arched pediment above entrance.
	bs.gildedBrass.AddTorusArc(pt(0, entH+0.44, entZ+0.02), entW*0.34, 0.065, 0, math.Pi, 14, 8, -math.Pi*0.5, yaw, 0)

	// Glowing carnival marquee bulbs across the entrance header.
	bulbCount := 9
	for i := 0; i < bulbCount; i++ {
		t := float64(i)/float64(bulbCount-1) - 0.5
		bx := t * entW * 1.04
		bs.marqueeGlow.AddSphere(pt(bx, entH+0.18, entZ+0.15), 0.062, 8, 6)
	}
}

// crcsBuildCircusRing builds a circular sawdust arena curb with red-and-gold padded rim panels,
// ringmaster podium, and performer stepping stools.
func crcsBuildCircusRing(bs *crcsBuilderSet, ox, oz, yaw, w, d, h float64, rng *crcsRNG) {
	pt := func(lx, ly, lz float64) [3]float64 {
		return crcsLocalPt(ox, oz, yaw, lx, ly, lz)
	}

	outerR := min(w, d) * 0.47
	innerR := outerR - 0.36
	curbH := min(0.52, h*0.30)
	segs := 24

	// Circular sawdust arena floor slightly mounded in the center.
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c := pt(0, 0.08, 0)
		p0 := pt(innerR*1.02*math.Cos(a0), 0.04, innerR*1.02*math.Sin(a0))
		p1 := pt(innerR*1.02*math.Cos(a1), 0.04, innerR*1.02*math.Sin(a1))
		bs.sawdust.AddTri(c, p1, p0,
			[2]float64{0.5, 0.5},
			[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
			[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)})
	}

	// Segmented padded arena curb with front entrance gap on +Z.
	entranceGap := func(i int) bool {
		aMid := 2.0 * math.Pi * (float64(i) + 0.5) / float64(segs)
		return math.Abs(math.Mod(aMid+2*math.Pi, 2*math.Pi)-math.Pi*0.5) < 0.22
	}
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		if entranceGap(i) {
			continue
		}

		ca0, sa0 := math.Cos(a0), math.Sin(a0)
		ca1, sa1 := math.Cos(a1), math.Sin(a1)

		// Lower timber base plinth.
		baseH := curbH * 0.24
		o0b := pt(outerR*ca0, 0, outerR*sa0)
		o1b := pt(outerR*ca1, 0, outerR*sa1)
		o1m := pt(outerR*ca1, baseH, outerR*sa1)
		o0m := pt(outerR*ca0, baseH, outerR*sa0)
		bs.timberPole.AddQuad(o1b, o0b, o0m, o1m, 0.8, baseH)

		// Outer & inner curb panels (alternating scarlet/primary canvas and velvet).
		panel := &bs.canvasPrimary
		if i%2 == 1 {
			panel = &bs.velvetDrape
		}
		o0t := pt(outerR*ca0, curbH, outerR*sa0)
		o1t := pt(outerR*ca1, curbH, outerR*sa1)
		i0b := pt(innerR*ca0, 0, innerR*sa0)
		i1b := pt(innerR*ca1, 0, innerR*sa1)
		i0t := pt(innerR*ca0, curbH, innerR*sa0)
		i1t := pt(innerR*ca1, curbH, innerR*sa1)

		panel.AddQuad(o1m, o0m, o0t, o1t, 0.9, curbH-baseH)
		panel.AddQuad(i0b, i1b, i1t, i0t, 0.9, curbH)
		// Rounded/padded velvet top cap.
		bs.velvetDrape.AddQuad(o1t, o0t, i0t, i1t, 0.9, outerR-innerR)
		// The curb ends at the entrance gap; a rib stands at the start of each segment, so only its far end is bare.
		lastBeforeGap := entranceGap(i+1) && !entranceGap(i)
		if lastBeforeGap {
			panel.AddQuad(i1b, o1b, o1t, i1t, outerR-innerR, curbH)
		}

		// Gilded brass divider rib & molding strips.
		midR := 0.5 * (outerR + innerR)
		ribAng := -a0 + yaw
		bs.gildedBrass.AddBox(pt(midR*ca0, curbH*0.52, midR*sa0), [3]float64{outerR - innerR + 0.05, curbH + 0.04, 0.075}, 0, ribAng, 0)
		bs.gildedBrass.AddCylinderBetween(pt((outerR+0.015)*ca0, curbH*0.88, (outerR+0.015)*sa0), pt((outerR+0.015)*ca1, curbH*0.88, (outerR+0.015)*sa1), 0.025, 0.025, 6, false, lastBeforeGap)
	}

	// Entrance gateway posts with glowing globe lanterns flanking the +Z opening.
	for _, side := range []float64{-1, 1} {
		ang := math.Pi*0.5 + side*0.24
		midR := 0.5 * (outerR + innerR)
		px, pz := midR*math.Cos(ang), midR*math.Sin(ang)
		postH := h * 0.88
		bs.caravanWood.AddCylinderBetween(pt(px, 0, pz), pt(px, postH*0.82, pz), 0.13, 0.10, 10, true, true)
		bs.gildedBrass.AddCylinderBetween(pt(px, 0, pz), pt(px, 0.16, pz), 0.17, 0.15, 10, true, true)
		bs.gildedBrass.AddCylinderBetween(pt(px, postH*0.80, pz), pt(px, postH*0.88, pz), 0.14, 0.11, 10, true, true)
		bs.marqueeGlow.AddSphere(pt(px, postH*0.95, pz), 0.14, 10, 8)
	}

	// Ringmaster podium at the rear edge (-Z).
	podZ := -innerR * 0.72
	podW := min(1.35, outerR*0.36)
	podH := min(0.86, h*0.46)
	bs.timberPole.AddCylinderBetween(pt(0, 0.04, podZ), pt(0, podH*0.24, podZ), podW*0.64, podW*0.60, 8, true, true)
	bs.velvetDrape.AddCylinderBetween(pt(0, podH*0.24, podZ), pt(0, podH, podZ), podW*0.56, podW*0.52, 8, true, true)
	bs.gildedBrass.AddTorusArc(pt(0, podH, podZ), podW*0.52, 0.036, 0, 2*math.Pi, 16, 6, 0, yaw, 0)
	bs.gildedBrass.AddTorusArc(pt(0, podH*0.26, podZ), podW*0.58, 0.030, 0, 2*math.Pi, 16, 6, 0, yaw, 0)
	// Rear brass railing on the ringmaster podium.
	railH := podH + 0.62
	for _, aOff := range []float64{-0.65, 0.0, 0.65} {
		ang := -math.Pi*0.5 + aOff
		rx := math.Cos(ang) * podW * 0.46
		rz := podZ + math.Sin(ang)*podW*0.46
		bs.gildedBrass.AddCylinderBetween(pt(rx, podH, rz), pt(rx, railH, rz), 0.022, 0.022, 8, true, true)
		bs.gildedBrass.AddSphere(pt(rx, railH+0.03, rz), 0.036, 8, 6)
	}
	bs.gildedBrass.AddTorusArc(pt(0, railH, podZ), podW*0.46, 0.024, -math.Pi*0.5-0.65, -math.Pi*0.5+0.65, 10, 6, 0, yaw, 0)

	// Two striped performer stepping stools inside the ring.
	stoolAngles := []float64{0.35 + rng.RangeF(-0.15, 0.15), math.Pi - 0.40 + rng.RangeF(-0.15, 0.15)}
	for idx, ang := range stoolAngles {
		sr := innerR * (0.44 + 0.08*float64(idx))
		sx := math.Cos(ang) * sr
		sz := math.Sin(ang) * sr
		stoolR := 0.34
		stoolH := 0.44 + 0.08*float64(idx)
		crcsAddStripedDrum(bs, ox, oz, yaw, sx, 0.04, sz, stoolR, stoolR*0.86, stoolH, 12)
		bs.gildedBrass.AddTorusArc(pt(sx, 0.04+stoolH, sz), stoolR*0.86, 0.024, 0, 2*math.Pi, 14, 6, 0, yaw, 0)
		bs.velvetDrape.AddCylinderBetween(pt(sx, 0.04+stoolH, sz), pt(sx, 0.04+stoolH+0.05, sz), stoolR*0.84, stoolR*0.82, 12, true, true)
	}
}

// crcsAddStripedDrum builds a tapered cylindrical drum with alternating canvasPrimary and canvasCream vertical stripes.
func crcsAddStripedDrum(bs *crcsBuilderSet, ox, oz, yaw float64, cx, y0, cz, rBot, rTop, height float64, stripes int) {
	if stripes < 4 {
		stripes = 4
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return crcsLocalPt(ox, oz, yaw, cx+lx, y0+ly, cz+lz)
	}
	for i := 0; i < stripes; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(stripes)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(stripes)
		b := &bs.canvasPrimary
		if i%2 == 1 {
			b = &bs.canvasCream
		}
		p00 := pt(rBot*math.Cos(a0), 0, rBot*math.Sin(a0))
		p10 := pt(rBot*math.Cos(a1), 0, rBot*math.Sin(a1))
		p11 := pt(rTop*math.Cos(a1), height, rTop*math.Sin(a1))
		p01 := pt(rTop*math.Cos(a0), height, rTop*math.Sin(a0))
		b.AddQuad(p10, p00, p01, p11, 0.5, height)
		// Top & bottom cap wedges.
		b.AddTri(pt(0, height, 0), p11, p01, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)}, [2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)})
		b.AddTri(pt(0, 0, 0), p00, p10, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)}, [2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)})
	}
}

// crcsBuildTrapezeRig builds a tall guyed steel-and-timber aerialist frame with suspended
// trapeze bars, climbing rope ladder, aerialist perch platform, and safety net.
func crcsBuildTrapezeRig(bs *crcsBuilderSet, ox, oz, yaw, w, d, h float64, rng *crcsRNG) {
	pt := func(lx, ly, lz float64) [3]float64 {
		return crcsLocalPt(ox, oz, yaw, lx, ly, lz)
	}

	halfSpanX := w * 0.36
	baseHalfZ := d * 0.24
	topHalfZ := d * 0.08
	topY := h * 0.94

	// Twin A-frame towers on left (-X) and right (+X).
	for _, sideX := range []float64{-1, 1} {
		tx := sideX * halfSpanX
		for _, sideZ := range []float64{-1, 1} {
			pBot := pt(tx, 0.06, sideZ*baseHalfZ)
			pTop := pt(tx, topY, sideZ*topHalfZ)
			bs.darkIron.AddCylinderBetween(pBot, pTop, 0.075, 0.058, 10, true, true)
			// Ground footplate.
			bs.darkIron.AddBox(pt(tx, 0.03, sideZ*baseHalfZ), [3]float64{0.34, 0.06, 0.34}, 0, yaw, 0)
			// Gilded bolted collar at tower top.
			bs.gildedBrass.AddSphere(pt(tx, topY+0.04, sideZ*topHalfZ), 0.085, 8, 6)
		}
		// Horizontal timber cross-rungs and diagonal X-braces up each A-frame.
		rungs := 5
		for r := 1; r <= rungs; r++ {
			t := float64(r) / float64(rungs+1)
			ry := t * topY
			rz := baseHalfZ + (topHalfZ-baseHalfZ)*t
			bs.timberPole.AddCylinderBetween(pt(tx, ry, -rz), pt(tx, ry, rz), 0.042, 0.042, 8, true, true)
			if r < rungs {
				tNext := float64(r+1) / float64(rungs+1)
				ryNext := tNext * topY
				rzNext := baseHalfZ + (topHalfZ-baseHalfZ)*tNext
				bs.darkIron.AddCylinderBetween(pt(tx, ry, -rz), pt(tx, ryNext, rzNext), 0.022, 0.022, 6, false, false)
				bs.darkIron.AddCylinderBetween(pt(tx, ry, rz), pt(tx, ryNext, -rzNext), 0.022, 0.022, 6, false, false)
			}
		}
		// Top cap beam on each tower.
		bs.darkIron.AddCylinderBetween(pt(tx, topY, -topHalfZ*1.3), pt(tx, topY, topHalfZ*1.3), 0.068, 0.068, 10, true, true)

		// Outward guy-lines anchored to ground stakes.
		for _, sideZ := range []float64{-1, 1} {
			gx := sideX * (w * 0.49)
			gz := sideZ * (d * 0.46)
			bs.ropeRigging.AddCylinderBetween(pt(tx, topY*0.95, sideZ*topHalfZ), pt(gx, 0.16, gz), 0.016, 0.016, 6, false, false)
			bs.timberPole.AddCylinderBetween(pt(gx, 0.0, gz), pt(gx*1.02, 0.34, gz*1.02), 0.036, 0.028, 6, true, true)
		}
	}

	// Overhead steel truss beam spanning between the two towers.
	for _, sideZ := range []float64{-1, 1} {
		bs.darkIron.AddCylinderBetween(pt(-halfSpanX, topY, sideZ*topHalfZ), pt(halfSpanX, topY, sideZ*topHalfZ), 0.062, 0.062, 10, true, true)
		bs.darkIron.AddCylinderBetween(pt(-halfSpanX, topY-0.38, sideZ*topHalfZ*1.12), pt(halfSpanX, topY-0.38, sideZ*topHalfZ*1.12), 0.042, 0.042, 8, true, true)
	}
	trussBays := 8
	for b := 0; b <= trussBays; b++ {
		t := float64(b) / float64(trussBays)
		bx := -halfSpanX + 2*halfSpanX*t
		bs.darkIron.AddCylinderBetween(pt(bx, topY, -topHalfZ), pt(bx, topY, topHalfZ), 0.034, 0.034, 6, false, false)
		if b < trussBays {
			bxNext := -halfSpanX + 2*halfSpanX*float64(b+1)/float64(trussBays)
			bs.darkIron.AddCylinderBetween(pt(bx, topY-0.38, -topHalfZ*1.12), pt(bxNext, topY, -topHalfZ), 0.022, 0.022, 6, false, false)
			bs.darkIron.AddCylinderBetween(pt(bx, topY-0.38, topHalfZ*1.12), pt(bxNext, topY, topHalfZ), 0.022, 0.022, 6, false, false)
		}
	}

	// Elevated wooden aerialist perch platform on the left tower.
	perchY := h * 0.68
	perchW := 0.92
	perchD := d * 0.32
	perchX := -halfSpanX + 0.16
	bs.caravanWood.AddBox(pt(perchX, perchY, 0), [3]float64{perchW, 0.10, perchD}, 0, yaw, 0)
	bs.gildedBrass.AddBox(pt(perchX, perchY-0.06, 0), [3]float64{perchW + 0.06, 0.04, perchD + 0.06}, 0, yaw, 0)
	// Perch safety handrail on the outer edge.
	for _, sz := range []float64{-perchD * 0.45, perchD * 0.45} {
		bs.darkIron.AddCylinderBetween(pt(perchX-perchW*0.44, perchY, sz), pt(perchX-perchW*0.44, perchY+0.88, sz), 0.024, 0.024, 6, true, true)
	}
	bs.darkIron.AddCylinderBetween(pt(perchX-perchW*0.44, perchY+0.86, -perchD*0.45), pt(perchX-perchW*0.44, perchY+0.86, perchD*0.45), 0.024, 0.024, 6, true, true)

	// Climbing rope ladder from ground to perch platform.
	ladX := perchX - perchW*0.20
	ladHalfZ := 0.24
	for _, sz := range []float64{-ladHalfZ, ladHalfZ} {
		bs.ropeRigging.AddCylinderBetween(pt(ladX, 0.02, sz), pt(ladX, perchY, sz), 0.018, 0.018, 6, false, false)
	}
	ladRungs := 14
	for i := 1; i <= ladRungs; i++ {
		ry := perchY * float64(i) / float64(ladRungs+1)
		bs.timberPole.AddCylinderBetween(pt(ladX, ry, -ladHalfZ*1.08), pt(ladX, ry, ladHalfZ*1.08), 0.022, 0.022, 6, true, true)
	}

	// Two suspended flying trapeze bars hanging from the overhead beam.
	barSpecs := []struct {
		anchorX float64
		drop    float64
		swing   float64
	}{
		{-halfSpanX * 0.22, h * 0.42, 0.22 + rng.RangeF(-0.08, 0.08)},
		{halfSpanX * 0.36, h * 0.38, -0.18 + rng.RangeF(-0.08, 0.08)},
	}
	for _, spec := range barSpecs {
		barHalfZ := 0.44
		barX := spec.anchorX + spec.drop*math.Sin(spec.swing)
		barY := topY - 0.38 - spec.drop*math.Cos(spec.swing)
		for _, sz := range []float64{-barHalfZ, barHalfZ} {
			bs.ropeRigging.AddCylinderBetween(pt(spec.anchorX, topY-0.38, sz*0.72), pt(barX, barY, sz), 0.016, 0.016, 6, false, false)
			bs.gildedBrass.AddSphere(pt(barX, barY, sz), 0.036, 6, 4)
		}
		bs.gildedBrass.AddCylinderBetween(pt(barX, barY, -barHalfZ*1.06), pt(barX, barY, barHalfZ*1.06), 0.028, 0.028, 8, true, true)
	}

	// Tensioned safety net suspended below the trapeze zone.
	netY := h * 0.16
	netHalfX := halfSpanX * 0.84
	netHalfZ := d * 0.30
	// Four angled steel outrigger posts supporting the net corners.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.darkIron.AddCylinderBetween(
				pt(sx*(netHalfX*0.84), 0.0, sz*(netHalfZ*0.78)),
				pt(sx*netHalfX, netY+0.12, sz*netHalfZ),
				0.042, 0.034, 8, true, true,
			)
		}
	}
	// Safety net border cables & criss-cross mesh cords with gentle catenary dip.
	netGridX := 9
	netGridZ := 6
	for ix := 0; ix <= netGridX; ix++ {
		tx := float64(ix)/float64(netGridX)*2.0 - 1.0
		nx := tx * netHalfX
		sagX := 1.0 - tx*tx
		for iz := 0; iz < netGridZ; iz++ {
			tz0 := float64(iz)/float64(netGridZ)*2.0 - 1.0
			tz1 := float64(iz+1)/float64(netGridZ)*2.0 - 1.0
			y0 := netY - 0.18*sagX*(1.0-tz0*tz0)
			y1 := netY - 0.18*sagX*(1.0-tz1*tz1)
			r := 0.012
			if ix == 0 || ix == netGridX {
				r = 0.020
			}
			bs.ropeRigging.AddCylinderBetween(pt(nx, y0, tz0*netHalfZ), pt(nx, y1, tz1*netHalfZ), r, r, 5, false, false)
		}
	}
	for iz := 0; iz <= netGridZ; iz++ {
		tz := float64(iz)/float64(netGridZ)*2.0 - 1.0
		nz := tz * netHalfZ
		sagZ := 1.0 - tz*tz
		for ix := 0; ix < netGridX; ix++ {
			tx0 := float64(ix)/float64(netGridX)*2.0 - 1.0
			tx1 := float64(ix+1)/float64(netGridX)*2.0 - 1.0
			y0 := netY - 0.18*(1.0-tx0*tx0)*sagZ
			y1 := netY - 0.18*(1.0-tx1*tx1)*sagZ
			r := 0.012
			if iz == 0 || iz == netGridZ {
				r = 0.020
			}
			bs.ropeRigging.AddCylinderBetween(pt(tx0*netHalfX, y0, nz), pt(tx1*netHalfX, y1, nz), r, r, 5, false, false)
		}
	}
}

// crcsBuildCannonProp builds an ornate gilded human-cannonball barrel mounted on spoked circus
// carriage wheels with decorative brass bands and star emblems.
func crcsBuildCannonProp(bs *crcsBuilderSet, ox, oz, yaw, w, d, h float64, rng *crcsRNG) {
	pt := func(lx, ly, lz float64) [3]float64 {
		return crcsLocalPt(ox, oz, yaw, lx, ly, lz)
	}

	wheelR := min(0.56, h*0.22)
	axleY := wheelR
	trackHalfX := w * 0.42
	frontZ := d * 0.16
	rearZ := -d * 0.24

	// Four spoked carriage wheels.
	crcsAddSpokedWheel(bs, ox, oz, yaw, -trackHalfX, axleY, frontZ, wheelR, 0.11, 10)
	crcsAddSpokedWheel(bs, ox, oz, yaw, trackHalfX, axleY, frontZ, wheelR, 0.11, 10)
	crcsAddSpokedWheel(bs, ox, oz, yaw, -trackHalfX, axleY*0.86, rearZ, wheelR*0.86, 0.10, 8)
	crcsAddSpokedWheel(bs, ox, oz, yaw, trackHalfX, axleY*0.86, rearZ, wheelR*0.86, 0.10, 8)

	// Forged iron axles and undercarriage deck.
	bs.darkIron.AddCylinderBetween(pt(-trackHalfX*1.08, axleY, frontZ), pt(trackHalfX*1.08, axleY, frontZ), 0.055, 0.055, 10, true, true)
	bs.darkIron.AddCylinderBetween(pt(-trackHalfX*1.08, axleY*0.86, rearZ), pt(trackHalfX*1.08, axleY*0.86, rearZ), 0.048, 0.048, 10, true, true)
	deckY := axleY + 0.14
	bs.timberPole.AddBox(pt(0, deckY, -d*0.04), [3]float64{w * 0.68, 0.14, d * 0.62}, 0, yaw, 0)
	bs.gildedBrass.AddBox(pt(0, deckY+0.08, -d*0.04), [3]float64{w * 0.72, 0.04, d * 0.65}, 0, yaw, 0)

	// Twin ornate carriage side cheeks cradling the cannon trunnions.
	cheekHalfX := w * 0.28
	trunnionY := deckY + 0.52
	trunnionZ := frontZ * 0.35
	for _, side := range []float64{-1, 1} {
		cx := side * cheekHalfX
		bs.caravanWood.AddBox(pt(cx, deckY+0.30, -d*0.02), [3]float64{0.12, 0.48, d * 0.50}, 0, yaw, 0)
		bs.gildedBrass.AddBox(pt(cx, deckY+0.55, -d*0.02), [3]float64{0.15, 0.05, d * 0.52}, 0, yaw, 0)
		// Trunnion iron clamp cap.
		bs.darkIron.AddCylinderBetween(pt(cx-0.08, trunnionY, trunnionZ), pt(cx+0.08, trunnionY, trunnionZ), 0.11, 0.11, 10, true, true)

		// Star emblem on each carriage cheek.
		nrm := crcsRotY([3]float64{side, 0, 0}, yaw)
		rgt := crcsRotY([3]float64{0, 0, -side}, yaw)
		up := [3]float64{0, 1, 0}
		crcsAddStarEmblem(&bs.gildedBrass, pt(cx+side*0.065, deckY+0.30, -d*0.02), rgt, up, nrm, 0.16, 0.07, 0.035)

		// Small marquee accent bulbs along the carriage cheek.
		for _, bz := range []float64{-d * 0.20, d * 0.16} {
			bs.marqueeGlow.AddSphere(pt(cx+side*0.08, deckY+0.44, bz), 0.042, 6, 4)
		}
	}

	// Elevation screw jack beneath the cannon breech.
	bs.darkIron.AddCylinderBetween(pt(0, deckY+0.08, rearZ*0.65), pt(0, deckY+0.62, rearZ*0.65), 0.042, 0.042, 8, true, true)
	bs.gildedBrass.AddTorusArc(pt(0, deckY+0.32, rearZ*0.65), 0.14, 0.024, 0, 2*math.Pi, 12, 6, 0, yaw, 0)

	// Human-cannonball barrel tilted upward at ~32 degrees (+Z, +Y).
	elev := 0.54 + rng.RangeF(-0.06, 0.06)
	dir := [3]float64{0, math.Sin(elev), math.Cos(elev)}
	barrelLen := d * 0.88
	breechOff := -barrelLen * 0.34
	muzzleOff := barrelLen * 0.66
	breechPt := pt(0, trunnionY+dir[1]*breechOff, trunnionZ+dir[2]*breechOff)
	muzzlePt := pt(0, trunnionY+dir[1]*muzzleOff, trunnionZ+dir[2]*muzzleOff)

	// Main painted cannon barrel (tapered cylinder).
	breechR := w * 0.21
	muzzleR := w * 0.165
	bs.canvasPrimary.AddCylinderBetween(breechPt, muzzlePt, breechR, muzzleR, 20, true, false)

	// Inner dark bore lining near the muzzle.
	boreStart := pt(0, trunnionY+dir[1]*(muzzleOff-0.55), trunnionZ+dir[2]*(muzzleOff-0.55))
	bs.darkIron.addBore(boreStart, muzzlePt, muzzleR*0.78, muzzleR*0.80, 20)

	// Flared gilded brass muzzle ring and decorative reinforcement bands along the barrel.
	for _, frac := range []float64{0.04, 0.32, 0.62, 0.90} {
		off0 := breechOff + barrelLen*frac
		off1 := off0 + 0.11
		r := breechR + (muzzleR-breechR)*frac + 0.028
		p0 := pt(0, trunnionY+dir[1]*off0, trunnionZ+dir[2]*off0)
		p1 := pt(0, trunnionY+dir[1]*off1, trunnionZ+dir[2]*off1)
		bs.gildedBrass.addTubeWall(p0, p1, r, r, muzzleR*0.90, 20)
	}
	// Flared muzzle lip, a ring around the mouth of the bore.
	lip0 := pt(0, trunnionY+dir[1]*(muzzleOff-0.14), trunnionZ+dir[2]*(muzzleOff-0.14))
	lip1 := pt(0, trunnionY+dir[1]*(muzzleOff+0.08), trunnionZ+dir[2]*(muzzleOff+0.08))
	bs.gildedBrass.addTubeWall(lip0, lip1, muzzleR*1.08, muzzleR*1.28, muzzleR*0.80, 20)

	// Cascabel breech dome & gilded pommel sphere.
	bs.gildedBrass.AddSphere(breechPt, breechR*0.92, 14, 10)
	pommelPt := pt(0, trunnionY+dir[1]*(breechOff-breechR*1.12), trunnionZ+dir[2]*(breechOff-breechR*1.12))
	bs.gildedBrass.AddSphere(pommelPt, breechR*0.36, 10, 8)

	// Raised gilded star emblems on both sides of the cannon barrel.
	starOff := breechOff + barrelLen*0.48
	starR := breechR + (muzzleR-breechR)*0.48
	for _, side := range []float64{-1, 1} {
		nrm := crcsRotY([3]float64{side, 0, 0}, yaw)
		rgt := crcsRotY([3]float64{0, dir[1], dir[2]}, yaw)
		up := crcsRotY([3]float64{0, dir[2], -dir[1]}, yaw)
		sc := pt(side*starR, trunnionY+dir[1]*starOff, trunnionZ+dir[2]*starOff)
		crcsAddStarEmblem(&bs.gildedBrass, sc, rgt, up, nrm, 0.19, 0.085, 0.036)
	}

	// Front tow drawbar resting cleanly on the ground.
	bs.timberPole.AddCylinderBetween(pt(0, deckY-0.06, d*0.26), pt(0, 0.14, d*0.48), 0.045, 0.036, 8, true, true)
	bs.darkIron.AddTorusArc(pt(0, 0.14, d*0.50), 0.08, 0.020, 0, 2*math.Pi, 10, 6, math.Pi*0.5, yaw, 0)
}

// crcsBuildWagonCaravan builds a painted vintage wooden performer wagon with spoked wheels,
// arched barrel roof, shuttered glowing windows, brass coach lanterns, and rear steps.
func crcsBuildWagonCaravan(bs *crcsBuilderSet, ox, oz, yaw, w, d, h float64, rng *crcsRNG) {
	pt := func(lx, ly, lz float64) [3]float64 {
		return crcsLocalPt(ox, oz, yaw, lx, ly, lz)
	}

	wheelR := min(0.54, h*0.165)
	axleY := wheelR
	trackHalfX := w * 0.44
	frontAxleZ := d * 0.25
	rearAxleZ := -d * 0.24

	// Four spoked wooden carriage wheels.
	crcsAddSpokedWheel(bs, ox, oz, yaw, -trackHalfX, axleY, frontAxleZ, wheelR*0.88, 0.10, 10)
	crcsAddSpokedWheel(bs, ox, oz, yaw, trackHalfX, axleY, frontAxleZ, wheelR*0.88, 0.10, 10)
	crcsAddSpokedWheel(bs, ox, oz, yaw, -trackHalfX, axleY, rearAxleZ, wheelR, 0.11, 12)
	crcsAddSpokedWheel(bs, ox, oz, yaw, trackHalfX, axleY, rearAxleZ, wheelR, 0.11, 12)

	// Axles and chassis longitudinal beams.
	bs.darkIron.AddCylinderBetween(pt(-trackHalfX*1.06, axleY*0.88, frontAxleZ), pt(trackHalfX*1.06, axleY*0.88, frontAxleZ), 0.048, 0.048, 8, true, true)
	bs.darkIron.AddCylinderBetween(pt(-trackHalfX*1.06, axleY, rearAxleZ), pt(trackHalfX*1.06, axleY, rearAxleZ), 0.052, 0.052, 8, true, true)

	floorY := wheelR*1.45 + 0.12
	bodyW := w * 0.80
	bodyD := d * 0.68
	bodyZ := -d * 0.03
	wallH := h * 0.44
	eaveY := floorY + wallH
	roofApexY := h * 0.94

	// Chassis floor frame.
	bs.timberPole.AddBox(pt(0, floorY-0.08, bodyZ+0.12), [3]float64{bodyW * 0.96, 0.16, bodyD + 0.72}, 0, yaw, 0)

	// Painted wooden cabin body (lower wainscot + upper painted panels + gilded pilasters).
	bs.caravanWood.AddBox(pt(0, floorY+wallH*0.26, bodyZ), [3]float64{bodyW, wallH * 0.52, bodyD}, 0, yaw, 0)
	bs.canvasPrimary.AddBox(pt(0, floorY+wallH*0.76, bodyZ), [3]float64{bodyW * 1.02, wallH * 0.48, bodyD * 1.01}, 0, yaw, 0)
	// Horizontal gilded belt-rail and cornice moldings.
	bs.gildedBrass.AddBox(pt(0, floorY+wallH*0.52, bodyZ), [3]float64{bodyW * 1.06, 0.065, bodyD * 1.04}, 0, yaw, 0)
	bs.gildedBrass.AddBox(pt(0, eaveY, bodyZ), [3]float64{bodyW * 1.08, 0.075, bodyD * 1.06}, 0, yaw, 0)

	// Corner gilded pilasters.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.gildedBrass.AddBox(pt(sx*bodyW*0.51, floorY+wallH*0.50, bodyZ+sz*bodyD*0.50), [3]float64{0.08, wallH, 0.08}, 0, yaw, 0)
		}
	}

	// Bowed arched barrel-vault roof extending slightly over the front cab.
	roofD := bodyD * 1.16
	roofZ := bodyZ + 0.14
	roofSegs := 12
	roofRise := roofApexY - eaveY
	roofHalfW := bodyW * 0.58
	for i := 0; i < roofSegs; i++ {
		t0 := float64(i)/float64(roofSegs)*math.Pi - math.Pi*0.5
		t1 := float64(i+1)/float64(roofSegs)*math.Pi - math.Pi*0.5
		x0 := roofHalfW * math.Sin(t0)
		y0 := eaveY + roofRise*math.Cos(t0)
		x1 := roofHalfW * math.Sin(t1)
		y1 := eaveY + roofRise*math.Cos(t1)
		b := &bs.canvasCream
		if i%2 == 0 {
			b = &bs.canvasPrimary
		}
		zFront := roofZ + roofD*0.5
		zBack := roofZ - roofD*0.5
		b.AddDoubleQuad(pt(x0, y0, zFront), pt(x1, y1, zFront), pt(x1, y1, zBack), pt(x0, y0, zBack), 0.6, roofD)
		// Front & rear arched gable end-caps.
		bs.caravanWood.AddTri(pt(0, eaveY, zFront), pt(x1, y1, zFront), pt(x0, y0, zFront), [2]float64{0.5, 0}, [2]float64{1, 1}, [2]float64{0, 1})
		bs.caravanWood.AddTri(pt(0, eaveY, zBack), pt(x0, y0, zBack), pt(x1, y1, zBack), [2]float64{0.5, 0}, [2]float64{0, 1}, [2]float64{1, 1})
	}

	// Iron stovepipe chimney on the roof.
	chimX := bodyW * 0.24 * (1.0 - 2.0*math.Round(rng.Unit()))
	chimZ := bodyZ - bodyD*0.20
	bs.darkIron.AddCylinderBetween(pt(chimX, roofApexY-0.15, chimZ), pt(chimX, roofApexY+0.44, chimZ), 0.065, 0.058, 10, true, true)
	bs.darkIron.AddCylinderBetween(pt(chimX, roofApexY+0.44, chimZ), pt(chimX, roofApexY+0.54, chimZ), 0.11, 0.02, 10, true, true)

	// Side shuttered glowing windows (2 per side).
	winY := floorY + wallH*0.66
	winH := wallH * 0.34
	winD := bodyD * 0.19
	for _, side := range []float64{-1, 1} {
		wx := side * (bodyW*0.51 + 0.02)
		for _, wz := range []float64{bodyZ - bodyD*0.22, bodyZ + bodyD*0.20} {
			// Glowing warm interior window glass.
			bs.marqueeGlow.AddBox(pt(wx, winY, wz), [3]float64{0.04, winH, winD}, 0, yaw, 0)
			// Timber frame and cross mullions.
			bs.timberPole.AddBox(pt(wx+side*0.02, winY, wz), [3]float64{0.04, winH + 0.06, 0.04}, 0, yaw, 0)
			bs.timberPole.AddBox(pt(wx+side*0.02, winY, wz), [3]float64{0.04, 0.04, winD + 0.06}, 0, yaw, 0)
			// Flared painted wooden shutters flanking each window.
			for _, sSide := range []float64{-1, 1} {
				bs.caravanWood.AddBox(pt(wx+side*0.05, winY, wz+sSide*(winD*0.68)), [3]float64{0.04, winH * 1.04, winD * 0.42}, 0, yaw-side*sSide*0.28, 0)
			}
		}
	}

	// Front driver's bench seat and brass coach lanterns (+Z).
	cabZ := bodyZ + bodyD*0.5 + 0.36
	bs.caravanWood.AddBox(pt(0, floorY+0.26, cabZ), [3]float64{bodyW * 0.84, 0.10, 0.44}, 0, yaw, 0)
	bs.velvetDrape.AddBox(pt(0, floorY+0.34, cabZ), [3]float64{bodyW * 0.80, 0.08, 0.38}, 0, yaw, 0)
	bs.caravanWood.AddBox(pt(0, floorY+0.42, cabZ+0.24), [3]float64{bodyW * 0.86, 0.42, 0.07}, 0, yaw, 0)
	for _, side := range []float64{-1, 1} {
		lx := side * bodyW * 0.48
		ly := floorY + wallH*0.72
		lz := bodyZ + bodyD*0.5 + 0.14
		bs.gildedBrass.AddCylinderBetween(pt(lx, ly-0.18, lz), pt(lx, ly+0.16, lz), 0.07, 0.09, 8, true, true)
		bs.marqueeGlow.AddSphere(pt(lx, ly, lz), 0.075, 8, 6)
	}

	// Rear entry door and wooden steps reaching flush to y = 0 (-Z).
	doorZ := bodyZ - bodyD*0.5 - 0.02
	bs.caravanWood.AddBox(pt(0, floorY+wallH*0.44, doorZ), [3]float64{bodyW * 0.42, wallH * 0.84, 0.06}, 0, yaw, 0)
	bs.gildedBrass.AddSphere(pt(bodyW*0.14, floorY+wallH*0.44, doorZ-0.05), 0.04, 6, 4)

	steps := 4
	stepW := bodyW * 0.46
	stepRun := 0.72
	for s := 0; s < steps; s++ {
		t := float64(s) / float64(steps)
		sy := floorY*(1.0-t) - 0.06
		if sy < 0.04 {
			sy = 0.04
		}
		sz := doorZ - 0.14 - stepRun*t
		bs.timberPole.AddBox(pt(0, sy, sz), [3]float64{stepW, 0.065, 0.22}, 0, yaw, 0)
	}
	for _, side := range []float64{-1, 1} {
		bs.timberPole.AddCylinderBetween(
			pt(side*stepW*0.48, floorY-0.04, doorZ-0.06),
			pt(side*stepW*0.48, 0.03, doorZ-0.14-stepRun),
			0.038, 0.038, 6, true, true,
		)
	}
}

// crcsBuildPerformerPedestal builds a tiered striped cylindrical acrobatics/balancing pedestal
// with gilded brass trim rings and an ornate overhead brass hoop arch.
func crcsBuildPerformerPedestal(bs *crcsBuilderSet, ox, oz, yaw, w, d, h float64, rng *crcsRNG) {
	pt := func(lx, ly, lz float64) [3]float64 {
		return crcsLocalPt(ox, oz, yaw, lx, ly, lz)
	}

	baseR := min(w, d) * 0.44
	plinthH := h * 0.10
	drumH := h * 0.34
	deckY := plinthH + drumH

	// Broad stepped base plinth.
	bs.caravanWood.AddCylinderBetween(pt(0, 0, 0), pt(0, plinthH*0.58, 0), baseR, baseR*0.95, 20, true, true)
	bs.gildedBrass.AddTorusArc(pt(0, plinthH*0.60, 0), baseR*0.94, 0.036, 0, 2*math.Pi, 20, 6, 0, yaw, 0)
	bs.caravanWood.AddCylinderBetween(pt(0, plinthH*0.58, 0), pt(0, plinthH, 0), baseR*0.90, baseR*0.86, 20, true, true)

	// Tapered striped cylindrical acrobatics drum.
	drumTopR := baseR * 0.72
	crcsAddStripedDrum(bs, ox, oz, yaw, 0, plinthH, 0, baseR*0.84, drumTopR, drumH, 16)

	// Gilded trim bands and decorative brass studs around the drum.
	bs.gildedBrass.AddTorusArc(pt(0, plinthH+0.02, 0), baseR*0.84, 0.032, 0, 2*math.Pi, 20, 6, 0, yaw, 0)
	bs.gildedBrass.AddTorusArc(pt(0, deckY, 0), drumTopR+0.02, 0.042, 0, 2*math.Pi, 20, 8, 0, yaw, 0)
	studs := 8
	for i := 0; i < studs; i++ {
		ang := 2.0*math.Pi*float64(i)/float64(studs) + rng.RangeF(-0.04, 0.04)
		rMid := 0.5*(baseR*0.84+drumTopR) + 0.025
		bs.gildedBrass.AddSphere(pt(rMid*math.Cos(ang), plinthH+drumH*0.5, rMid*math.Sin(ang)), 0.042, 8, 6)
	}

	// Cushioned velvet balancing deck on top.
	bs.velvetDrape.AddCylinderBetween(pt(0, deckY, 0), pt(0, deckY+0.08, 0), drumTopR*0.96, drumTopR*0.92, 20, true, true)

	// Twin brass finial stanchions rising on left and right of the pedestal deck.
	archR := drumTopR * 0.94
	archCenterY := deckY + h*0.18
	for _, side := range []float64{-1, 1} {
		sx := side * archR
		bs.gildedBrass.AddCylinderBetween(pt(sx, deckY, 0), pt(sx, archCenterY, 0), 0.048, 0.040, 10, true, true)
		bs.gildedBrass.AddSphere(pt(sx, deckY+0.06, 0), 0.068, 8, 6)
	}

	// Ornate overhead brass hoop arch spanning above the pedestal.
	bs.gildedBrass.AddTorusArc(pt(0, archCenterY, 0), archR, 0.042, 0, math.Pi, 22, 8, -math.Pi*0.5, yaw, 0)
	bs.gildedBrass.AddTorusArc(pt(0, archCenterY, 0), archR*0.86, 0.018, 0.08, math.Pi-0.08, 18, 6, -math.Pi*0.5, yaw, 0)

	// Glowing star bulbs studded around the brass hoop arch.
	bulbs := 7
	for i := 0; i < bulbs; i++ {
		ang := math.Pi * (0.12 + 0.76*float64(i)/float64(bulbs-1))
		bx := archR * math.Cos(ang)
		by := archCenterY + archR*math.Sin(ang)
		bs.marqueeGlow.AddSphere(pt(bx, by, 0.048), 0.042, 8, 6)
	}
	// Apex finial star crest at the top of the hoop arch.
	apexY := archCenterY + archR + 0.14
	bs.gildedBrass.AddSphere(pt(0, archCenterY+archR+0.04, 0), 0.062, 8, 6)
	nrm := crcsRotY([3]float64{0, 0, 1}, yaw)
	rgt := crcsRotY([3]float64{1, 0, 0}, yaw)
	crcsAddStarEmblem(&bs.gildedBrass, pt(0, apexY+0.04, 0), rgt, [3]float64{0, 1, 0}, nrm, 0.14, 0.06, 0.032)
}

// crcsBuildSpotlightStand builds a vintage brass-and-iron tripod carbon-arc stage spotlight
// with hinged barn doors and a glowing Fresnel lens.
func crcsBuildSpotlightStand(bs *crcsBuilderSet, ox, oz, yaw, w, d, h float64, rng *crcsRNG) {
	pt := func(lx, ly, lz float64) [3]float64 {
		return crcsLocalPt(ox, oz, yaw, lx, ly, lz)
	}

	footR := min(w, d) * 0.44
	hubY := h * 0.44
	topColY := h * 0.74

	// Three splayed forged-iron tripod legs with brass feet and central spreader struts.
	for i := 0; i < 3; i++ {
		ang := 2.0*math.Pi*float64(i)/3.0 + math.Pi*0.5
		fx := footR * math.Cos(ang)
		fz := footR * math.Sin(ang)
		bs.darkIron.AddCylinderBetween(pt(fx, 0.03, fz), pt(0, hubY, 0), 0.028, 0.024, 8, true, true)
		bs.gildedBrass.AddCylinderBetween(pt(fx, 0.0, fz), pt(fx, 0.06, fz), 0.048, 0.036, 8, true, true)
		// Mid-leg spreader brace.
		bs.darkIron.AddCylinderBetween(pt(fx*0.56, hubY*0.44, fz*0.56), pt(0, hubY*0.34, 0), 0.016, 0.016, 6, false, false)
	}

	// Central hub collar and telescoping riser column.
	bs.darkIron.AddCylinderBetween(pt(0, hubY*0.30, 0), pt(0, hubY+0.12, 0), 0.056, 0.052, 10, true, true)
	bs.gildedBrass.AddCylinderBetween(pt(0, hubY+0.10, 0), pt(0, topColY, 0), 0.034, 0.032, 10, true, true)
	bs.gildedBrass.AddCylinderBetween(pt(0, hubY+0.12, 0), pt(0, hubY+0.20, 0), 0.062, 0.058, 10, true, true)

	// U-shaped iron yoke cradle holding the spotlight drum.
	lampY := h * 0.85
	yokeHalfX := 0.25
	bs.darkIron.AddBox(pt(0, topColY+0.02, 0), [3]float64{yokeHalfX * 2.04, 0.048, 0.065}, 0, yaw, 0)
	for _, side := range []float64{-1, 1} {
		bs.darkIron.AddBox(pt(side*yokeHalfX, 0.5*(topColY+lampY), 0), [3]float64{0.044, lampY - topColY + 0.04, 0.065}, 0, yaw, 0)
		// Brass tilt-lock handwheel on each side of the yoke.
		bs.gildedBrass.AddCylinderBetween(pt(side*yokeHalfX, lampY, 0), pt(side*(yokeHalfX+0.08), lampY, 0), 0.022, 0.022, 8, true, true)
		bs.gildedBrass.AddTorusArc(pt(side*(yokeHalfX+0.08), lampY, 0), 0.065, 0.014, 0, 2*math.Pi, 10, 6, 0, yaw, math.Pi*0.5)
	}

	// Tilted carbon-arc spotlight housing (aiming forward +Z and slightly downward).
	pitch := -0.22 + rng.RangeF(-0.08, 0.08)
	fwd := [3]float64{0, math.Sin(pitch), math.Cos(pitch)}
	upL := [3]float64{0, math.Cos(pitch), -math.Sin(pitch)}
	lampR := 0.20
	rearPt := pt(0, lampY-fwd[1]*0.32, -fwd[2]*0.32)
	frontPt := pt(0, lampY+fwd[1]*0.28, fwd[2]*0.28)

	// Main ventilated cylindrical lamp drum & rear cooling cap.
	bs.darkIron.AddCylinderBetween(rearPt, frontPt, lampR*0.92, lampR, 18, true, true)
	capPt := pt(0, lampY-fwd[1]*0.40, -fwd[2]*0.40)
	bs.gildedBrass.AddCylinderBetween(capPt, rearPt, lampR*0.58, lampR*0.78, 14, true, true)
	// Top ventilation chimney fin.
	bs.darkIron.AddBox(pt(0, lampY+upL[1]*(lampR+0.04), upL[2]*(lampR+0.04)), [3]float64{0.14, 0.09, 0.34}, -pitch, yaw, 0)
	// Brass focus crank knob at rear.
	bs.gildedBrass.AddSphere(pt(0, lampY-fwd[1]*0.44, -fwd[2]*0.44), 0.048, 8, 6)

	// Gilded front lens bezel & glowing Fresnel lens face.
	bezelFront := pt(0, lampY+fwd[1]*0.32, fwd[2]*0.32)
	bs.gildedBrass.addTubeWall(frontPt, bezelFront, lampR*1.08, lampR*1.12, lampR*0.96, 18)
	lensBack := pt(0, lampY+fwd[1]*0.27, fwd[2]*0.27)
	lensFront := pt(0, lampY+fwd[1]*0.31, fwd[2]*0.31)
	bs.spotlightLens.AddCylinderBetween(lensBack, lensFront, lampR*0.90, lampR*0.86, 18, false, true)

	// Four hinged barn-door shutters flared outward around the front bezel.
	doorLen := 0.24
	doorW := lampR * 1.48
	doorSpecs := []struct {
		dir    [3]float64
		across [3]float64
	}{
		{[3]float64{1, 0, 0}, upL},
		{[3]float64{-1, 0, 0}, upL},
		{upL, [3]float64{1, 0, 0}},
		{crcsVecScale(upL, -1), [3]float64{1, 0, 0}},
	}
	for _, ds := range doorSpecs {
		hingeOff := crcsVecAdd(crcsVecScale(fwd, 0.31), crcsVecScale(ds.dir, lampR*1.04))
		tipOff := crcsVecAdd(crcsVecScale(fwd, 0.31+doorLen*0.78), crcsVecScale(ds.dir, lampR*1.04+doorLen*0.62))
		hA := crcsVecAdd(hingeOff, crcsVecScale(ds.across, -doorW*0.5))
		hB := crcsVecAdd(hingeOff, crcsVecScale(ds.across, doorW*0.5))
		tB := crcsVecAdd(tipOff, crcsVecScale(ds.across, doorW*0.64))
		tA := crcsVecAdd(tipOff, crcsVecScale(ds.across, -doorW*0.64))
		bs.darkIron.AddDoubleQuad(
			pt(hA[0], lampY+hA[1], hA[2]),
			pt(hB[0], lampY+hB[1], hB[2]),
			pt(tB[0], lampY+tB[1], tB[2]),
			pt(tA[0], lampY+tA[1], tA[2]),
			doorW, doorLen,
		)
	}
}

// crcsBuildCircusGround builds a complete curated circus arena vignette combining circus ring,
// performer pedestal, human-cannonball prop, trapeze rig, performer wagon caravan, spotlight
// stands, and perimeter festoon string lights.
func crcsBuildCircusGround(bs *crcsBuilderSet, w, d, h float64, rng *crcsRNG) {
	// Broad fairground sawdust apron resting flush on y = 0.
	apronR := min(w, d) * 0.48
	apronSegs := 32
	for i := 0; i < apronSegs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(apronSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(apronSegs)
		p0 := [3]float64{apronR * math.Cos(a0), 0.03, apronR * math.Sin(a0)}
		p1 := [3]float64{apronR * math.Cos(a1), 0.03, apronR * math.Sin(a1)}
		bs.sawdust.AddTri([3]float64{0, 0.03, 0}, p1, p0,
			[2]float64{0.5, 0.5},
			[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
			[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)})
		b0 := [3]float64{apronR * math.Cos(a0), 0.0, apronR * math.Sin(a0)}
		b1 := [3]float64{apronR * math.Cos(a1), 0.0, apronR * math.Sin(a1)}
		bs.sawdust.AddQuad(b1, b0, p0, p1, 1.0, 0.04)
	}

	// 1. Central circus ring.
	crcsBuildCircusRing(bs, 0, 0.40, 0, 7.20, 7.20, 1.75, rng)

	// 2. Performer pedestal placed prominently inside the ring.
	crcsBuildPerformerPedestal(bs, 0.15, 0.25, 0.12, 1.65, 1.65, 2.35, rng)

	// 3. Human-cannonball prop angled inward from the front-left apron.
	crcsBuildCannonProp(bs, -4.10, 3.60, 0.85, 1.85, 3.60, 2.30, rng)

	// 4. Tall trapeze rig towering over the rear-right quadrant.
	crcsBuildTrapezeRig(bs, 3.30, -3.50, -0.35, 5.80, 4.40, h*0.96, rng)

	// 5. Painted performer wagon caravan parked along the outer left flank.
	crcsBuildWagonCaravan(bs, -4.70, -2.50, 0.42, 2.40, 4.90, 3.10, rng)

	// 6. Twin vintage spotlight stands flanking the front apron, aimed toward the ring.
	crcsBuildSpotlightStand(bs, -2.55, 5.10, 2.72, 1.05, 1.15, 2.25, rng)
	crcsBuildSpotlightStand(bs, 3.20, 4.60, -2.52, 1.05, 1.15, 2.25, rng)

	// 7. Perimeter festival poles with festoon string lights draped around the arena.
	poleCount := 6
	poleR := apronR * 0.92
	poleH := 3.65
	poles := make([][3]float64, poleCount)
	for i := 0; i < poleCount; i++ {
		ang := 2.0*math.Pi*float64(i)/float64(poleCount) + 0.26
		px := poleR * math.Cos(ang)
		pz := poleR * math.Sin(ang)
		poles[i] = [3]float64{px, poleH, pz}
		bs.timberPole.AddCylinderBetween([3]float64{px, 0, pz}, [3]float64{px, poleH, pz}, 0.068, 0.054, 8, true, true)
		bs.gildedBrass.AddSphere([3]float64{px, poleH + 0.08, pz}, 0.095, 8, 6)
	}
	for i := 0; i < poleCount; i++ {
		p0 := poles[i]
		p1 := poles[(i+1)%poleCount]
		cableSegs := 6
		for s := 0; s < cableSegs; s++ {
			t0 := float64(s) / float64(cableSegs)
			t1 := float64(s+1) / float64(cableSegs)
			sag0 := -0.45 * math.Sin(math.Pi*t0)
			sag1 := -0.45 * math.Sin(math.Pi*t1)
			q0 := [3]float64{p0[0] + (p1[0]-p0[0])*t0, p0[1] + sag0, p0[2] + (p1[2]-p0[2])*t0}
			q1 := [3]float64{p0[0] + (p1[0]-p0[0])*t1, p0[1] + sag1, p0[2] + (p1[2]-p0[2])*t1}
			bs.ropeRigging.AddCylinderBetween(q0, q1, 0.014, 0.014, 5, false, false)
			if s > 0 {
				bs.marqueeGlow.AddSphere([3]float64{q0[0], q0[1] - 0.08, q0[2]}, 0.058, 6, 4)
			}
		}
	}
}

// BuildCircus generates a procedural vintage big-top circus or acrobatics arena prop
// aligned flush to y = 0 with clean UVs, outward unit normals, tangents, and distinct PBR materials.
func BuildCircus(opts CircusOptions) (*scenemodel.Built, CircusReport, error) {
	norm, err := crcsResolveOptions(opts)
	if err != nil {
		return nil, CircusReport{}, err
	}

	rng := crcsNewRNG(norm.seed)
	var bs crcsBuilderSet

	switch norm.preset {
	case CircusTypeBigTopTent:
		crcsBuildBigTopTent(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CircusTypeCircusRing:
		crcsBuildCircusRing(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CircusTypeTrapezeRig:
		crcsBuildTrapezeRig(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CircusTypeCannonProp:
		crcsBuildCannonProp(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CircusTypeWagonCaravan:
		crcsBuildWagonCaravan(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CircusTypePerformerPedestal:
		crcsBuildPerformerPedestal(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CircusTypeSpotlightStand:
		crcsBuildSpotlightStand(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CircusTypeCircusGround:
		crcsBuildCircusGround(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := crcsSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range crcsAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type crcsSlot struct {
		name      string
		builder   *crcsMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []crcsSlot{
		{
			name:      "canvas_primary",
			builder:   &bs.canvasPrimary,
			color:     pal.canvasPrimary,
			roughness: 0.84,
			metallic:  0.0,
		},
		{
			name:      "canvas_cream",
			builder:   &bs.canvasCream,
			color:     pal.canvasCream,
			roughness: 0.86,
			metallic:  0.0,
		},
		{
			name:      "sawdust_sand",
			builder:   &bs.sawdust,
			color:     pal.sawdust,
			roughness: 0.94,
			metallic:  0.0,
		},
		{
			name:      "caravan_wood",
			builder:   &bs.caravanWood,
			color:     pal.caravanWood,
			roughness: 0.56,
			metallic:  0.04,
		},
		{
			name:      "timber_pole",
			builder:   &bs.timberPole,
			color:     pal.timberPole,
			roughness: 0.68,
			metallic:  0.02,
		},
		{
			name:      "gilded_brass",
			builder:   &bs.gildedBrass,
			color:     pal.gildedBrass,
			roughness: 0.24,
			metallic:  0.88,
		},
		{
			name:      "dark_iron",
			builder:   &bs.darkIron,
			color:     pal.darkIron,
			roughness: 0.42,
			metallic:  0.84,
		},
		{
			name:      "rope_rigging",
			builder:   &bs.ropeRigging,
			color:     pal.ropeRigging,
			roughness: 0.90,
			metallic:  0.0,
		},
		{
			name:      "velvet_drape",
			builder:   &bs.velvetDrape,
			color:     pal.velvetDrape,
			roughness: 0.88,
			metallic:  0.0,
		},
		{
			name:      "marquee_glow",
			builder:   &bs.marqueeGlow,
			color:     pal.marqueeBase,
			roughness: 0.18,
			metallic:  0.0,
			emissive:  pal.marqueeEmit,
		},
		{
			name:      "spotlight_lens",
			builder:   &bs.spotlightLens,
			color:     pal.spotBase,
			roughness: 0.12,
			metallic:  0.05,
			emissive:  pal.spotEmit,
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
			Indices:   authorwinding.FaceOutward(sl.builder.Pos, sl.builder.Nrm, sl.builder.Idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, CircusReport{}, fmt.Errorf("scene: circus %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, CircusReport{}, fmt.Errorf("scene: circus %q produced no geometry", norm.preset)
	}

	nodeName := "circus_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, CircusReport{}, err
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

	report := CircusReport{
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

// BuildCircusSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated circus
// GLB asset under dramatic carnival lighting with hero framing.
func BuildCircusSceneDoc(glbRelPath string, report CircusReport) *sceneformat.SceneDoc {
	_, pal, err := crcsResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = crcsResolveStyle(DefaultCircusStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.4, radius*2.65)

	az := 0.48
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.85, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := crcsLookAtEuler(camX, camY, camZ, cx, cy, cz)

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

	modelID := "circus_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    crcsRoundF32(camX),
			Y:    crcsRoundF32(camY),
			PosZ: crcsRoundF32(camZ),
			RotX: crcsRoundF32(camPitch),
			RotY: crcsRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "bigtop_key",
			Name: "Big-Top Key Light",
			X:    crcsRoundF32(cx - dist*0.56),
			Y:    crcsRoundF32(cy + dist*1.05),
			PosZ: crcsRoundF32(cz + dist*0.62),
			RotX: -0.70,
			RotY: -0.50,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "arena_rim",
			Name: "Arena Rim Light",
			X:    crcsRoundF32(cx + dist*0.80),
			Y:    crcsRoundF32(cy + dist*0.52),
			PosZ: crcsRoundF32(cz - dist*0.76),
			RotX: -0.34,
			RotY: 2.38,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "marquee_accent",
			Name: "Marquee & Spotlight Accent",
			X:    crcsRoundF32(cx + spanX*0.14),
			Y:    crcsRoundF32(max(1.20, spanY*0.62)),
			PosZ: crcsRoundF32(cz + spanZ*0.30),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     crcsRoundF32(max(7.0, radius*3.6)),
			},
		},
		{
			ID:    modelID,
			Name:  "Circus " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Circus & Acrobatics - " + report.Type,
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

// BuildCircusSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated circus asset.
func BuildCircusSceneYAML(glbRelPath string, report CircusReport) ([]byte, error) {
	doc := BuildCircusSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate circus scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode circus scene: %w", err)
	}
	return raw, nil
}

func crcsLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(crcsClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func crcsRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
