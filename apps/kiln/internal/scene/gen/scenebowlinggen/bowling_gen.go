package scenebowlinggen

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

// Supported procedural retro bowling alley & entertainment lounge presets for BuildBowling.
const (
	BowlingTypeBowlingLane  = "bowling-lane"
	BowlingTypePinRack      = "pin-rack"
	BowlingTypeBallReturn   = "ball-return"
	BowlingTypeScoringDesk  = "scoring-desk"
	BowlingTypeShoeCounter  = "shoe-counter"
	BowlingTypeNeonLaneSign = "neon-lane-sign"
	BowlingTypeLoungeSofa   = "lounge-sofa"
	BowlingTypeBowlingAlley = "bowling-alley"
)

// Supported visual styles for procedural bowling alley & lounge props.
const (
	BowlingStyleRetro70s    = "retro-70s"
	BowlingStyleCosmicNeon  = "cosmic-neon"
	BowlingStyleClassicWood = "classic-wood"
	BowlingStyleDiveAlley   = "dive-alley"
)

// Defaults for procedural bowling alley & lounge prop generation.
const (
	DefaultBowlingType  = BowlingTypeBowlingLane
	DefaultBowlingStyle = BowlingStyleRetro70s
	DefaultBowlingSeed  = int64(1)
)

// BowlingTypes returns all 8 supported bowling alley presets in canonical order.
func BowlingTypes() []string {
	return []string{
		BowlingTypeBowlingLane,
		BowlingTypePinRack,
		BowlingTypeBallReturn,
		BowlingTypeScoringDesk,
		BowlingTypeShoeCounter,
		BowlingTypeNeonLaneSign,
		BowlingTypeLoungeSofa,
		BowlingTypeBowlingAlley,
	}
}

// BowlingStyles returns all 4 supported bowling alley styles in canonical order.
func BowlingStyles() []string {
	return []string{
		BowlingStyleRetro70s,
		BowlingStyleCosmicNeon,
		BowlingStyleClassicWood,
		BowlingStyleDiveAlley,
	}
}

// BowlingOptions configures procedural retro bowling alley & entertainment lounge prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, UVs, outward unit
// normals, tangents, and distinct PBR material slots.
type BowlingOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// BowlingReport summarizes a generated procedural bowling alley or lounge asset.
type BowlingReport struct {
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

type bwlgDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func bwlgDefaultDims(preset string) (bwlgDefaults, bool) {
	switch preset {
	case BowlingTypeBowlingLane:
		return bwlgDefaults{Width: 1.72, Depth: 7.40, Height: 1.95}, true
	case BowlingTypePinRack:
		return bwlgDefaults{Width: 1.24, Depth: 1.18, Height: 0.50}, true
	case BowlingTypeBallReturn:
		return bwlgDefaults{Width: 0.62, Depth: 2.35, Height: 0.92}, true
	case BowlingTypeScoringDesk:
		return bwlgDefaults{Width: 1.22, Depth: 0.96, Height: 1.48}, true
	case BowlingTypeShoeCounter:
		return bwlgDefaults{Width: 2.60, Depth: 1.15, Height: 2.25}, true
	case BowlingTypeNeonLaneSign:
		return bwlgDefaults{Width: 2.30, Depth: 0.48, Height: 1.55}, true
	case BowlingTypeLoungeSofa:
		return bwlgDefaults{Width: 2.45, Depth: 1.95, Height: 0.98}, true
	case BowlingTypeBowlingAlley:
		return bwlgDefaults{Width: 5.40, Depth: 9.20, Height: 3.10}, true
	default:
		return bwlgDefaults{}, false
	}
}

type bwlgStylePalette struct {
	mapleLane     math3d.Vec4
	darkWood      math3d.Vec4
	gutterRubber  math3d.Vec4
	pinEnamel     math3d.Vec4
	pinStripe     math3d.Vec4
	ballPrimary   math3d.Vec4
	ballSecondary math3d.Vec4
	ballAccent    math3d.Vec4
	chromeTrim    math3d.Vec4
	fiberglass    math3d.Vec4
	vinylSeating  math3d.Vec4
	carpetFloor   math3d.Vec4
	neonPriBase   math3d.Vec4
	neonPriEmit   math3d.Vec3
	neonSecBase   math3d.Vec4
	neonSecEmit   math3d.Vec3
	scoreBase     math3d.Vec4
	scoreEmit     math3d.Vec3
	mapleRough    float32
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

func bwlgResolveStyle(style string) (string, bwlgStylePalette, error) {
	s := strings.ToLower(strings.TrimSpace(style))
	if s == "" {
		s = DefaultBowlingStyle
	}
	switch s {
	case BowlingStyleRetro70s:
		return s, bwlgStylePalette{
			mapleLane:     math3d.Vec4{X: 0.78, Y: 0.56, Z: 0.30, W: 1.0},
			darkWood:      math3d.Vec4{X: 0.32, Y: 0.18, Z: 0.10, W: 1.0},
			gutterRubber:  math3d.Vec4{X: 0.11, Y: 0.11, Z: 0.12, W: 1.0},
			pinEnamel:     math3d.Vec4{X: 0.96, Y: 0.94, Z: 0.89, W: 1.0},
			pinStripe:     math3d.Vec4{X: 0.82, Y: 0.12, Z: 0.14, W: 1.0},
			ballPrimary:   math3d.Vec4{X: 0.86, Y: 0.30, Z: 0.10, W: 1.0},
			ballSecondary: math3d.Vec4{X: 0.10, Y: 0.52, Z: 0.56, W: 1.0},
			ballAccent:    math3d.Vec4{X: 0.88, Y: 0.66, Z: 0.14, W: 1.0},
			chromeTrim:    math3d.Vec4{X: 0.86, Y: 0.88, Z: 0.90, W: 1.0},
			fiberglass:    math3d.Vec4{X: 0.88, Y: 0.44, Z: 0.14, W: 1.0},
			vinylSeating:  math3d.Vec4{X: 0.78, Y: 0.56, Z: 0.16, W: 1.0},
			carpetFloor:   math3d.Vec4{X: 0.24, Y: 0.16, Z: 0.14, W: 1.0},
			neonPriBase:   math3d.Vec4{X: 1.00, Y: 0.54, Z: 0.16, W: 1.0},
			neonPriEmit:   math3d.Vec3{X: 3.10, Y: 1.35, Z: 0.28},
			neonSecBase:   math3d.Vec4{X: 0.22, Y: 0.94, Z: 0.86, W: 1.0},
			neonSecEmit:   math3d.Vec3{X: 0.35, Y: 2.55, Z: 2.25},
			scoreBase:     math3d.Vec4{X: 0.48, Y: 0.98, Z: 0.62, W: 1.0},
			scoreEmit:     math3d.Vec3{X: 0.65, Y: 2.20, Z: 0.95},
			mapleRough:    0.18,
			skyZenith:     "#191524",
			skyHorizon:    "#4a3228",
			skyGround:     "#241914",
			ambientHex:    "#9e8268",
			fogHex:        "#2d211c",
			keyHex:        "#ffdcb0",
			rimHex:        "#5de0d6",
			pointHex:      "#ff9840",
			ambInt:        0.38,
			iblInt:        0.42,
			keyInt:        2.05,
			rimInt:        0.65,
			pointInt:      2.80,
			fogDensity:    0.010,
			exposure:      1.04,
		}, nil
	case BowlingStyleCosmicNeon:
		return s, bwlgStylePalette{
			mapleLane:     math3d.Vec4{X: 0.24, Y: 0.18, Z: 0.34, W: 1.0},
			darkWood:      math3d.Vec4{X: 0.10, Y: 0.08, Z: 0.18, W: 1.0},
			gutterRubber:  math3d.Vec4{X: 0.06, Y: 0.05, Z: 0.10, W: 1.0},
			pinEnamel:     math3d.Vec4{X: 0.90, Y: 0.94, Z: 1.00, W: 1.0},
			pinStripe:     math3d.Vec4{X: 0.96, Y: 0.12, Z: 0.64, W: 1.0},
			ballPrimary:   math3d.Vec4{X: 0.92, Y: 0.14, Z: 0.68, W: 1.0},
			ballSecondary: math3d.Vec4{X: 0.08, Y: 0.78, Z: 0.94, W: 1.0},
			ballAccent:    math3d.Vec4{X: 0.56, Y: 0.18, Z: 0.96, W: 1.0},
			chromeTrim:    math3d.Vec4{X: 0.80, Y: 0.84, Z: 0.94, W: 1.0},
			fiberglass:    math3d.Vec4{X: 0.14, Y: 0.10, Z: 0.28, W: 1.0},
			vinylSeating:  math3d.Vec4{X: 0.44, Y: 0.12, Z: 0.46, W: 1.0},
			carpetFloor:   math3d.Vec4{X: 0.10, Y: 0.07, Z: 0.22, W: 1.0},
			neonPriBase:   math3d.Vec4{X: 1.00, Y: 0.18, Z: 0.78, W: 1.0},
			neonPriEmit:   math3d.Vec3{X: 3.60, Y: 0.42, Z: 2.65},
			neonSecBase:   math3d.Vec4{X: 0.12, Y: 0.95, Z: 1.00, W: 1.0},
			neonSecEmit:   math3d.Vec3{X: 0.25, Y: 2.95, Z: 3.55},
			scoreBase:     math3d.Vec4{X: 0.34, Y: 0.86, Z: 1.00, W: 1.0},
			scoreEmit:     math3d.Vec3{X: 0.55, Y: 2.15, Z: 3.10},
			mapleRough:    0.15,
			skyZenith:     "#060414",
			skyHorizon:    "#1b0b38",
			skyGround:     "#0b0618",
			ambientHex:    "#58428c",
			fogHex:        "#140b29",
			keyHex:        "#c9b8ff",
			rimHex:        "#18e8ff",
			pointHex:      "#ff2cc4",
			ambInt:        0.30,
			iblInt:        0.34,
			keyInt:        1.55,
			rimInt:        0.85,
			pointInt:      3.40,
			fogDensity:    0.014,
			exposure:      1.08,
		}, nil
	case BowlingStyleClassicWood:
		return s, bwlgStylePalette{
			mapleLane:     math3d.Vec4{X: 0.84, Y: 0.66, Z: 0.40, W: 1.0},
			darkWood:      math3d.Vec4{X: 0.26, Y: 0.14, Z: 0.08, W: 1.0},
			gutterRubber:  math3d.Vec4{X: 0.14, Y: 0.13, Z: 0.13, W: 1.0},
			pinEnamel:     math3d.Vec4{X: 0.98, Y: 0.96, Z: 0.92, W: 1.0},
			pinStripe:     math3d.Vec4{X: 0.78, Y: 0.10, Z: 0.12, W: 1.0},
			ballPrimary:   math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.16, W: 1.0},
			ballSecondary: math3d.Vec4{X: 0.56, Y: 0.10, Z: 0.14, W: 1.0},
			ballAccent:    math3d.Vec4{X: 0.14, Y: 0.26, Z: 0.48, W: 1.0},
			chromeTrim:    math3d.Vec4{X: 0.88, Y: 0.86, Z: 0.80, W: 1.0},
			fiberglass:    math3d.Vec4{X: 0.84, Y: 0.78, Z: 0.68, W: 1.0},
			vinylSeating:  math3d.Vec4{X: 0.58, Y: 0.14, Z: 0.16, W: 1.0},
			carpetFloor:   math3d.Vec4{X: 0.30, Y: 0.14, Z: 0.14, W: 1.0},
			neonPriBase:   math3d.Vec4{X: 1.00, Y: 0.76, Z: 0.36, W: 1.0},
			neonPriEmit:   math3d.Vec3{X: 2.75, Y: 1.85, Z: 0.62},
			neonSecBase:   math3d.Vec4{X: 1.00, Y: 0.34, Z: 0.24, W: 1.0},
			neonSecEmit:   math3d.Vec3{X: 2.55, Y: 0.58, Z: 0.32},
			scoreBase:     math3d.Vec4{X: 0.96, Y: 0.84, Z: 0.46, W: 1.0},
			scoreEmit:     math3d.Vec3{X: 2.10, Y: 1.65, Z: 0.58},
			mapleRough:    0.16,
			skyZenith:     "#1e2330",
			skyHorizon:    "#5c4836",
			skyGround:     "#2b2019",
			ambientHex:    "#b59f88",
			fogHex:        "#332820",
			keyHex:        "#ffe8c8",
			rimHex:        "#b0c8e8",
			pointHex:      "#ffb85c",
			ambInt:        0.44,
			iblInt:        0.48,
			keyInt:        2.25,
			rimInt:        0.55,
			pointInt:      2.55,
			fogDensity:    0.008,
			exposure:      1.02,
		}, nil
	case BowlingStyleDiveAlley:
		return s, bwlgStylePalette{
			mapleLane:     math3d.Vec4{X: 0.54, Y: 0.37, Z: 0.20, W: 1.0},
			darkWood:      math3d.Vec4{X: 0.18, Y: 0.12, Z: 0.08, W: 1.0},
			gutterRubber:  math3d.Vec4{X: 0.09, Y: 0.09, Z: 0.09, W: 1.0},
			pinEnamel:     math3d.Vec4{X: 0.88, Y: 0.84, Z: 0.74, W: 1.0},
			pinStripe:     math3d.Vec4{X: 0.66, Y: 0.12, Z: 0.12, W: 1.0},
			ballPrimary:   math3d.Vec4{X: 0.42, Y: 0.12, Z: 0.16, W: 1.0},
			ballSecondary: math3d.Vec4{X: 0.12, Y: 0.32, Z: 0.28, W: 1.0},
			ballAccent:    math3d.Vec4{X: 0.18, Y: 0.18, Z: 0.20, W: 1.0},
			chromeTrim:    math3d.Vec4{X: 0.68, Y: 0.69, Z: 0.66, W: 1.0},
			fiberglass:    math3d.Vec4{X: 0.22, Y: 0.34, Z: 0.32, W: 1.0},
			vinylSeating:  math3d.Vec4{X: 0.44, Y: 0.16, Z: 0.16, W: 1.0},
			carpetFloor:   math3d.Vec4{X: 0.16, Y: 0.13, Z: 0.12, W: 1.0},
			neonPriBase:   math3d.Vec4{X: 1.00, Y: 0.42, Z: 0.18, W: 1.0},
			neonPriEmit:   math3d.Vec3{X: 2.85, Y: 0.92, Z: 0.26},
			neonSecBase:   math3d.Vec4{X: 0.48, Y: 0.94, Z: 0.44, W: 1.0},
			neonSecEmit:   math3d.Vec3{X: 0.82, Y: 2.25, Z: 0.68},
			scoreBase:     math3d.Vec4{X: 0.86, Y: 0.62, Z: 0.24, W: 1.0},
			scoreEmit:     math3d.Vec3{X: 1.95, Y: 1.15, Z: 0.30},
			mapleRough:    0.30,
			skyZenith:     "#101318",
			skyHorizon:    "#2b2520",
			skyGround:     "#14110f",
			ambientHex:    "#6e665c",
			fogHex:        "#1d1917",
			keyHex:        "#f5cfa0",
			rimHex:        "#7ea696",
			pointHex:      "#ff7b38",
			ambInt:        0.28,
			iblInt:        0.30,
			keyInt:        1.50,
			rimInt:        0.62,
			pointInt:      3.00,
			fogDensity:    0.018,
			exposure:      1.06,
		}, nil
	default:
		return "", bwlgStylePalette{}, fmt.Errorf("scene: unsupported bowling style %q (want one of: %s)", style, strings.Join(BowlingStyles(), ", "))
	}
}

type bwlgResolvedOpts struct {
	preset  string
	style   string
	palette bwlgStylePalette
	width   float64
	depth   float64
	height  float64
	defDims bwlgDefaults
	seed    int64
}

func bwlgResolveOpts(opts BowlingOptions) (bwlgResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultBowlingType
	}
	defs, ok := bwlgDefaultDims(preset)
	if !ok {
		return bwlgResolvedOpts{}, fmt.Errorf("scene: unsupported bowling type %q (want one of: %s)", opts.Type, strings.Join(BowlingTypes(), ", "))
	}

	style, pal, err := bwlgResolveStyle(opts.Style)
	if err != nil {
		return bwlgResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	}
	if !bwlgIsPosFinite(w) {
		return bwlgResolvedOpts{}, fmt.Errorf("scene: bowling width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	}
	if !bwlgIsPosFinite(d) {
		return bwlgResolvedOpts{}, fmt.Errorf("scene: bowling depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defs.Height
	}
	if !bwlgIsPosFinite(h) {
		return bwlgResolvedOpts{}, fmt.Errorf("scene: bowling height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultBowlingSeed
	}

	return bwlgResolvedOpts{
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

func bwlgIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// bwlgRNG is a deterministic xorshift64* PRNG for bowling alley asset generation.
type bwlgRNG struct {
	state uint64
}

func bwlgNewRNG(seed int64) *bwlgRNG {
	s := uint64(seed) ^ 0x424f574c494e4731
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &bwlgRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *bwlgRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *bwlgRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *bwlgRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

// bwlgMeshBuilder accumulates vertices, normals, UVs, and triangle indices for one material slot.
type bwlgMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type bwlgBuilderSet struct {
	mapleLane     bwlgMeshBuilder
	darkWood      bwlgMeshBuilder
	gutterRubber  bwlgMeshBuilder
	pinEnamel     bwlgMeshBuilder
	pinStripe     bwlgMeshBuilder
	ballPrimary   bwlgMeshBuilder
	ballSecondary bwlgMeshBuilder
	ballAccent    bwlgMeshBuilder
	chromeTrim    bwlgMeshBuilder
	fiberglass    bwlgMeshBuilder
	vinylSeating  bwlgMeshBuilder
	carpetFloor   bwlgMeshBuilder
	neonPrimary   bwlgMeshBuilder
	neonSecondary bwlgMeshBuilder
	scoreScreen   bwlgMeshBuilder
}

func bwlgAllBuilders(bs *bwlgBuilderSet) []*bwlgMeshBuilder {
	return []*bwlgMeshBuilder{
		&bs.mapleLane,
		&bs.darkWood,
		&bs.gutterRubber,
		&bs.pinEnamel,
		&bs.pinStripe,
		&bs.ballPrimary,
		&bs.ballSecondary,
		&bs.ballAccent,
		&bs.chromeTrim,
		&bs.fiberglass,
		&bs.vinylSeating,
		&bs.carpetFloor,
		&bs.neonPrimary,
		&bs.neonSecondary,
		&bs.scoreScreen,
	}
}

func bwlgVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func bwlgVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func bwlgVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func bwlgVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func bwlgVecNorm(a [3]float64) [3]float64 {
	l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func bwlgRotateEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func bwlgClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (b *bwlgMeshBuilder) AddVertex(p, n [3]float64, u, v float64) uint32 {
	nn := bwlgVecNorm(n)
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	b.Uv = append(b.Uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *bwlgMeshBuilder) AddQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	n := bwlgVecNorm(bwlgVecCross(bwlgVecSub(p1, p0), bwlgVecSub(p2, p0)))
	i0 := b.AddVertex(p0, n, uv0[0], uv0[1])
	i1 := b.AddVertex(p1, n, uv1[0], uv1[1])
	i2 := b.AddVertex(p2, n, uv2[0], uv2[1])
	i3 := b.AddVertex(p3, n, uv3[0], uv3[1])
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

func (b *bwlgMeshBuilder) AddBox(cx, cy, cz, sx, sy, sz float64) {
	b.AddRotatedBox([3]float64{cx, cy, cz}, [3]float64{sx, sy, sz}, 0, 0, 0)
}

func (b *bwlgMeshBuilder) AddRotatedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	xf := func(x, y, z float64) [3]float64 {
		return bwlgVecAdd(center, bwlgRotateEuler([3]float64{x, y, z}, rx, ry, rz))
	}
	// +Z front
	b.AddQuad(
		xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz),
		[2]float64{0, 0}, [2]float64{size[0], 0}, [2]float64{size[0], size[1]}, [2]float64{0, size[1]},
	)
	// -Z back
	b.AddQuad(
		xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz),
		[2]float64{0, 0}, [2]float64{size[0], 0}, [2]float64{size[0], size[1]}, [2]float64{0, size[1]},
	)
	// +X right
	b.AddQuad(
		xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz),
		[2]float64{0, 0}, [2]float64{size[2], 0}, [2]float64{size[2], size[1]}, [2]float64{0, size[1]},
	)
	// -X left
	b.AddQuad(
		xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz),
		[2]float64{0, 0}, [2]float64{size[2], 0}, [2]float64{size[2], size[1]}, [2]float64{0, size[1]},
	)
	// +Y top
	b.AddQuad(
		xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz),
		[2]float64{0, 0}, [2]float64{size[0], 0}, [2]float64{size[0], size[2]}, [2]float64{0, size[2]},
	)
	// -Y bottom
	b.AddQuad(
		xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz),
		[2]float64{0, 0}, [2]float64{size[0], 0}, [2]float64{size[0], size[2]}, [2]float64{0, size[2]},
	)
}

// addCylinder appends a tapered cylinder or frustum between p0 and p1 with smooth radial normals.
func (b *bwlgMeshBuilder) AddCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 6 {
		segs = 6
	}
	axis := bwlgVecSub(p1, p0)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	dir := bwlgVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	right := bwlgVecNorm(bwlgVecCross(ref, dir))
	fwd := bwlgVecNorm(bwlgVecCross(dir, right))

	slope := (r0 - r1) / length
	base := uint32(len(b.Pos))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := bwlgVecAdd(bwlgVecScale(right, ca), bwlgVecScale(fwd, sa))
		nrm := bwlgVecNorm(bwlgVecAdd(radDir, bwlgVecScale(dir, slope)))

		v0 := bwlgVecAdd(p0, bwlgVecScale(radDir, r0))
		v1 := bwlgVecAdd(p1, bwlgVecScale(radDir, r1))
		b.AddVertex(v0, nrm, u*2.0*math.Pi*max(r0, r1), 0)
		b.AddVertex(v1, nrm, u*2.0*math.Pi*max(r0, r1), length)
	}
	for i := 0; i < segs; i++ {
		k0 := base + uint32(2*i)
		k1 := k0 + 1
		k2 := k0 + 2
		k3 := k0 + 3
		b.Idx = append(b.Idx, k0, k2, k3, k0, k3, k1)
	}

	if cap0 && r0 > 1e-6 {
		n0 := bwlgVecScale(dir, -1)
		cIdx := b.AddVertex(p0, n0, 0.5, 0.5)
		ringStart := uint32(len(b.Pos))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := bwlgVecAdd(bwlgVecScale(right, ca), bwlgVecScale(fwd, sa))
			pt := bwlgVecAdd(p0, bwlgVecScale(radDir, r0))
			b.AddVertex(pt, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.Idx = append(b.Idx, cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		cIdx := b.AddVertex(p1, dir, 0.5, 0.5)
		ringStart := uint32(len(b.Pos))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := bwlgVecAdd(bwlgVecScale(right, ca), bwlgVecScale(fwd, sa))
			pt := bwlgVecAdd(p1, bwlgVecScale(radDir, r1))
			b.AddVertex(pt, dir, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.Idx = append(b.Idx, cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

// addLatheY revolves a 2D (radius, y) profile around the local Y axis centered at (cx, cy, cz).
func (b *bwlgMeshBuilder) AddLatheY(cx, cy, cz float64, profile [][2]float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 8 {
		return
	}
	nPts := len(profile)
	vCoord := make([]float64, nPts)
	for i := 1; i < nPts; i++ {
		dr := profile[i][0] - profile[i-1][0]
		dy := profile[i][1] - profile[i-1][1]
		vCoord[i] = vCoord[i-1] + math.Sqrt(dr*dr+dy*dy)
	}

	base := uint32(len(b.Pos))
	stride := uint32(segs + 1)
	for j := 0; j < nPts; j++ {
		r, py := profile[j][0], profile[j][1]
		var dr, dy float64
		switch {
		case j == 0:
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		case j == nPts-1:
			dr = profile[j][0] - profile[j-1][0]
			dy = profile[j][1] - profile[j-1][1]
		default:
			dr = profile[j+1][0] - profile[j-1][0]
			dy = profile[j+1][1] - profile[j-1][1]
		}
		nr, ny := dy, -dr
		nl := math.Sqrt(nr*nr + ny*ny)
		if nl < 1e-9 {
			nr, ny = 1, 0
		} else {
			nr, ny = nr/nl, ny/nl
		}
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := [3]float64{cx + r*ca, cy + py, cz + r*sa}
			nrm := [3]float64{nr * ca, ny, nr * sa}
			b.AddVertex(pt, nrm, u, vCoord[j])
		}
	}
	for j := 0; j < nPts-1; j++ {
		for i := 0; i < segs; i++ {
			k00 := base + uint32(j)*stride + uint32(i)
			k10 := k00 + 1
			k01 := k00 + stride
			k11 := k01 + 1
			b.Idx = append(b.Idx, k00, k01, k11, k00, k11, k10)
		}
	}

	if capBottom && profile[0][0] > 1e-6 {
		r, py := profile[0][0], profile[0][1]
		nrm := [3]float64{0, -1, 0}
		cIdx := b.AddVertex([3]float64{cx, cy + py, cz}, nrm, 0.5, 0.5)
		ringStart := uint32(len(b.Pos))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			b.AddVertex([3]float64{cx + r*ca, cy + py, cz + r*sa}, nrm, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.Idx = append(b.Idx, cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
	if capTop && profile[nPts-1][0] > 1e-6 {
		r, py := profile[nPts-1][0], profile[nPts-1][1]
		nrm := [3]float64{0, 1, 0}
		cIdx := b.AddVertex([3]float64{cx, cy + py, cz}, nrm, 0.5, 0.5)
		ringStart := uint32(len(b.Pos))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			b.AddVertex([3]float64{cx + r*ca, cy + py, cz + r*sa}, nrm, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.Idx = append(b.Idx, cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
}

// addEllipsoid appends a smooth UV sphere / ellipsoid centered at (cx, cy, cz).
func (b *bwlgMeshBuilder) AddEllipsoid(cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 {
		return
	}
	if segs < 8 {
		segs = 8
	}
	if rings < 6 {
		rings = 6
	}
	base := uint32(len(b.Pos))
	stride := uint32(segs + 1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			pt := [3]float64{cx + rx*nx, cy + ry*ny, cz + rz*nz}
			nrm := [3]float64{nx / max(1e-6, rx), ny / max(1e-6, ry), nz / max(1e-6, rz)}
			b.AddVertex(pt, nrm, u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			k00 := base + uint32(r)*stride + uint32(s)
			k10 := k00 + 1
			k01 := k00 + stride
			k11 := k01 + 1
			b.Idx = append(b.Idx, k00, k10, k11, k00, k11, k01)
		}
	}
}

// addTubePath sweeps a circular tube of radius tubeR along a 3D polyline.
func (b *bwlgMeshBuilder) AddTubePath(pts [][3]float64, tubeR float64, tubeSegs int, capEnds bool) {
	if len(pts) < 2 || tubeR <= 1e-6 {
		return
	}
	if tubeSegs < 6 {
		tubeSegs = 6
	}
	n := len(pts)
	tangents := make([][3]float64, n)
	for i := 0; i < n; i++ {
		switch {
		case i == 0:
			tangents[i] = bwlgVecNorm(bwlgVecSub(pts[1], pts[0]))
		case i == n-1:
			tangents[i] = bwlgVecNorm(bwlgVecSub(pts[n-1], pts[n-2]))
		default:
			tangents[i] = bwlgVecNorm(bwlgVecSub(pts[i+1], pts[i-1]))
		}
	}

	ref := [3]float64{0, 1, 0}
	if math.Abs(tangents[0][1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	rights := make([][3]float64, n)
	ups := make([][3]float64, n)
	rights[0] = bwlgVecNorm(bwlgVecCross(ref, tangents[0]))
	ups[0] = bwlgVecNorm(bwlgVecCross(tangents[0], rights[0]))
	for i := 1; i < n; i++ {
		dot := rights[i-1][0]*tangents[i][0] + rights[i-1][1]*tangents[i][1] + rights[i-1][2]*tangents[i][2]
		proj := bwlgVecSub(rights[i-1], bwlgVecScale(tangents[i], dot))
		if math.Sqrt(proj[0]*proj[0]+proj[1]*proj[1]+proj[2]*proj[2]) < 1e-6 {
			r2 := [3]float64{0, 1, 0}
			if math.Abs(tangents[i][1]) > 0.92 {
				r2 = [3]float64{1, 0, 0}
			}
			rights[i] = bwlgVecNorm(bwlgVecCross(r2, tangents[i]))
		} else {
			rights[i] = bwlgVecNorm(proj)
		}
		ups[i] = bwlgVecNorm(bwlgVecCross(tangents[i], rights[i]))
	}

	base := uint32(len(b.Pos))
	stride := uint32(tubeSegs + 1)
	arc := 0.0
	for i := 0; i < n; i++ {
		if i > 0 {
			d := bwlgVecSub(pts[i], pts[i-1])
			arc += math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
		}
		for s := 0; s <= tubeSegs; s++ {
			u := float64(s) / float64(tubeSegs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nrm := bwlgVecAdd(bwlgVecScale(rights[i], ca), bwlgVecScale(ups[i], sa))
			pt := bwlgVecAdd(pts[i], bwlgVecScale(nrm, tubeR))
			b.AddVertex(pt, nrm, u, arc)
		}
	}
	for i := 0; i < n-1; i++ {
		for s := 0; s < tubeSegs; s++ {
			k00 := base + uint32(i)*stride + uint32(s)
			k10 := k00 + 1
			k01 := k00 + stride
			k11 := k01 + 1
			b.Idx = append(b.Idx, k00, k10, k11, k00, k11, k01)
		}
	}
	if capEnds {
		n0 := bwlgVecScale(tangents[0], -1)
		c0 := b.AddVertex(pts[0], n0, 0.5, 0.5)
		r0 := uint32(len(b.Pos))
		for s := 0; s <= tubeSegs; s++ {
			ang := float64(s) / float64(tubeSegs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := bwlgVecAdd(bwlgVecScale(rights[0], ca), bwlgVecScale(ups[0], sa))
			b.AddVertex(bwlgVecAdd(pts[0], bwlgVecScale(rad, tubeR)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < tubeSegs; s++ {
			b.Idx = append(b.Idx, c0, r0+uint32(s+1), r0+uint32(s))
		}

		n1 := tangents[n-1]
		c1 := b.AddVertex(pts[n-1], n1, 0.5, 0.5)
		r1 := uint32(len(b.Pos))
		for s := 0; s <= tubeSegs; s++ {
			ang := float64(s) / float64(tubeSegs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := bwlgVecAdd(bwlgVecScale(rights[n-1], ca), bwlgVecScale(ups[n-1], sa))
			b.AddVertex(bwlgVecAdd(pts[n-1], bwlgVecScale(rad, tubeR)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < tubeSegs; s++ {
			b.Idx = append(b.Idx, c1, r1+uint32(s), r1+uint32(s+1))
		}
	}
}

// addGutterTrough builds a U-shaped curved bowling gutter running along Z from z0 to z1.
func (b *bwlgMeshBuilder) addGutterTrough(cx, topY, z0, z1, radius, thickness float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	rIn := radius
	rOut := radius + thickness
	for i := 0; i < segs; i++ {
		a0 := math.Pi + float64(i)/float64(segs)*math.Pi
		a1 := math.Pi + float64(i+1)/float64(segs)*math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		in0 := [3]float64{cx + rIn*c0, topY + rIn*s0, z0}
		in1 := [3]float64{cx + rIn*c1, topY + rIn*s1, z0}
		in2 := [3]float64{cx + rIn*c1, topY + rIn*s1, z1}
		in3 := [3]float64{cx + rIn*c0, topY + rIn*s0, z1}
		// Inner concave surface faces upward/inward toward trough center.
		b.AddQuad(in0, in3, in2, in1, [2]float64{0, 0}, [2]float64{0, z1 - z0}, [2]float64{0.1, z1 - z0}, [2]float64{0.1, 0})

		out0 := [3]float64{cx + rOut*c0, topY + rOut*s0, z0}
		out1 := [3]float64{cx + rOut*c1, topY + rOut*s1, z0}
		out2 := [3]float64{cx + rOut*c1, topY + rOut*s1, z1}
		out3 := [3]float64{cx + rOut*c0, topY + rOut*s0, z1}
		// Outer convex surface faces downward/outward.
		b.AddQuad(out0, out1, out2, out3, [2]float64{0, 0}, [2]float64{0.1, 0}, [2]float64{0.1, z1 - z0}, [2]float64{0, z1 - z0})

		// End caps at z0 and z1
		b.AddQuad(out0, in0, in1, out1, [2]float64{0, 0}, [2]float64{0, 0.1}, [2]float64{0.1, 0.1}, [2]float64{0.1, 0})
		b.AddQuad(in3, out3, out2, in2, [2]float64{0, 0}, [2]float64{0, 0.1}, [2]float64{0.1, 0.1}, [2]float64{0.1, 0})
	}
	// Top lip caps on left (-X) and right (+X) edges of the trough.
	b.AddQuad(
		[3]float64{cx - rOut, topY, z0},
		[3]float64{cx - rOut, topY, z1},
		[3]float64{cx - rIn, topY, z1},
		[3]float64{cx - rIn, topY, z0},
		[2]float64{0, 0}, [2]float64{0, z1 - z0}, [2]float64{thickness, z1 - z0}, [2]float64{thickness, 0},
	)
	b.AddQuad(
		[3]float64{cx + rIn, topY, z0},
		[3]float64{cx + rIn, topY, z1},
		[3]float64{cx + rOut, topY, z1},
		[3]float64{cx + rOut, topY, z0},
		[2]float64{0, 0}, [2]float64{0, z1 - z0}, [2]float64{thickness, z1 - z0}, [2]float64{thickness, 0},
	)
}

func (b *bwlgMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invSX := 1.0 / sx
	invSY := 1.0 / sy
	invSZ := 1.0 / sz
	for i := range b.Pos {
		p := b.Pos[i]
		b.Pos[i] = math3d.Vec3{
			X: float32(float64(p.X) * sx),
			Y: float32(float64(p.Y)*sy + dy),
			Z: float32(float64(p.Z) * sz),
		}
		n := b.Nrm[i]
		nn := bwlgVecNorm([3]float64{
			float64(n.X) * invSX,
			float64(n.Y) * invSY,
			float64(n.Z) * invSZ,
		})
		b.Nrm[i] = math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])}
	}
}

func bwlgSetBoundsY(bs *bwlgBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range bwlgAllBuilders(bs) {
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

func bwlgAppendBuilder(dst, src *bwlgMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	base := uint32(len(dst.Pos))
	for i := range src.Pos {
		p := [3]float64{float64(src.Pos[i].X) * scale, float64(src.Pos[i].Y) * scale, float64(src.Pos[i].Z) * scale}
		rp := bwlgVecAdd(offset, bwlgRotateEuler(p, rx, ry, rz))
		n := bwlgVecNorm(bwlgRotateEuler([3]float64{float64(src.Nrm[i].X), float64(src.Nrm[i].Y), float64(src.Nrm[i].Z)}, rx, ry, rz))
		dst.Pos = append(dst.Pos, math3d.Vec3{X: float32(rp[0]), Y: float32(rp[1]), Z: float32(rp[2])})
		dst.Nrm = append(dst.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
		dst.Uv = append(dst.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		dst.Idx = append(dst.Idx, base+idx)
	}
}

func bwlgAppendSet(dst, src *bwlgBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	ds := bwlgAllBuilders(dst)
	ss := bwlgAllBuilders(src)
	for i := range ds {
		bwlgAppendBuilder(ds[i], ss[i], offset, rx, ry, rz, scale)
	}
}

// --- Shared Bowling Prop Sub-Builders ---

// bwlgAddBowlingPin builds a classic regulation-proportioned bowling pin (~0.38m tall)
// with lathe-turned ivory enamel body and twin crimson neck stripes.
func bwlgAddBowlingPin(bs *bwlgBuilderSet, x, baseY, z, scale float64) {
	// Regulation ten-pin silhouette: height = 0.381m, max belly radius ~0.060m.
	profile := [][2]float64{
		{0.028 * scale, 0.000 * scale},
		{0.044 * scale, 0.036 * scale},
		{0.058 * scale, 0.088 * scale},
		{0.061 * scale, 0.130 * scale},
		{0.054 * scale, 0.178 * scale},
		{0.037 * scale, 0.228 * scale},
		{0.023 * scale, 0.266 * scale},
		{0.024 * scale, 0.296 * scale},
		{0.032 * scale, 0.330 * scale},
		{0.031 * scale, 0.356 * scale},
		{0.020 * scale, 0.374 * scale},
		{0.004 * scale, 0.381 * scale},
	}
	bs.pinEnamel.AddLatheY(x, baseY, z, profile, 16, true, true)

	// Twin red neck stripes around the slender neck.
	stripe1 := [][2]float64{
		{0.0248 * scale, 0.258 * scale},
		{0.0242 * scale, 0.270 * scale},
	}
	stripe2 := [][2]float64{
		{0.0248 * scale, 0.280 * scale},
		{0.0260 * scale, 0.292 * scale},
	}
	bs.pinStripe.AddLatheY(x, baseY, z, stripe1, 16, false, false)
	bs.pinStripe.AddLatheY(x, baseY, z, stripe2, 16, false, false)
}

// bwlgAddPinTriangle places the classic 1-2-3-4 triangular rack of 10 bowling pins
// with the head pin at (cx, baseY, headZ) and rows receding toward -Z.
func bwlgAddPinTriangle(bs *bwlgBuilderSet, cx, baseY, headZ, spacing, pinScale float64) {
	rowDZ := spacing * 0.8660254
	for row := 0; row < 4; row++ {
		z := headZ - float64(row)*rowDZ
		count := row + 1
		startX := cx - 0.5*float64(count-1)*spacing
		for col := 0; col < count; col++ {
			px := startX + float64(col)*spacing
			bwlgAddBowlingPin(bs, px, baseY, z, pinScale)
		}
	}
}

// bwlgAddBowlingBall builds a glossy bowling ball with three finger-hole dimples.
func bwlgAddBowlingBall(bs *bwlgBuilderSet, x, centerY, z, r float64, colorSlot int, yaw float64) {
	var ballB *bwlgMeshBuilder
	switch colorSlot % 3 {
	case 0:
		ballB = &bs.ballPrimary
	case 1:
		ballB = &bs.ballSecondary
	default:
		ballB = &bs.ballAccent
	}
	ballB.AddEllipsoid(x, centerY, z, r, r, r, 18, 12)

	// Three finger holes (two fingers + thumb) placed on upper hemisphere.
	holeOffsets := [][3]float64{
		{-0.018, 0.94, 0.24},
		{0.018, 0.94, 0.24},
		{0.0, 0.82, 0.52},
	}
	for _, off := range holeOffsets {
		dir := bwlgVecNorm(bwlgRotateEuler(off, 0, yaw, 0))
		p0 := bwlgVecAdd([3]float64{x, centerY, z}, bwlgVecScale(dir, r*0.92))
		p1 := bwlgVecAdd([3]float64{x, centerY, z}, bwlgVecScale(dir, r*1.01))
		bs.gutterRubber.AddCylinder(p0, p1, r*0.10, r*0.10, 8, false, true)
	}
}

// bwlgAddRentalShoe builds a stylized two-tone retro bowling rental shoe resting on baseY.
func bwlgAddRentalShoe(bs *bwlgBuilderSet, cx, baseY, cz, yaw float64, leftFoot bool) {
	var tmp bwlgBuilderSet
	sign := 1.0
	if leftFoot {
		sign = -1.0
	}
	// Rubber sole & heel
	tmp.gutterRubber.AddBox(0, 0.012, 0, 0.095, 0.024, 0.26)
	tmp.gutterRubber.AddBox(0, 0.016, -0.095, 0.092, 0.032, 0.07)
	// Main leather upper body
	tmp.vinylSeating.AddBox(0, 0.052, -0.02, 0.088, 0.064, 0.19)
	// Rounded toe cap (distinct retro accent color)
	tmp.pinEnamel.AddEllipsoid(0, 0.044, 0.085, 0.046, 0.032, 0.052, 12, 8)
	// Tongue & ankle collar
	tmp.pinStripe.AddBox(0, 0.088, -0.068, 0.086, 0.030, 0.085)
	// Side racing stripe
	tmp.pinEnamel.AddBox(sign*0.045, 0.052, 0.0, 0.008, 0.022, 0.14)

	bwlgAppendSet(bs, &tmp, [3]float64{cx, baseY, cz}, 0, yaw, 0, 1.0)
}

// bwlgAddLaneDigit builds a bold 7-segment style glowing lane number on a vertical plane facing +Z.
func bwlgAddLaneDigit(b *bwlgMeshBuilder, cx, cy, z, w, h, bar float64, digit int) {
	// Segment flags: top, top-right, bottom-right, bottom, bottom-left, top-left, mid
	segs := map[int][7]bool{
		0: {true, true, true, true, true, true, false},
		1: {false, true, true, false, false, false, false},
		2: {true, true, false, true, true, false, true},
		3: {true, true, true, true, false, false, true},
		4: {false, true, true, false, false, true, true},
		5: {true, false, true, true, false, true, true},
		6: {true, false, true, true, true, true, true},
		7: {true, true, true, false, false, false, false},
		8: {true, true, true, true, true, true, true},
		9: {true, true, true, true, false, true, true},
	}
	s, ok := segs[digit%10]
	if !ok {
		return
	}
	hw := w * 0.5
	hh := h * 0.5
	if s[0] { // top
		b.AddBox(cx, cy+hh-bar*0.5, z, w, bar, bar)
	}
	if s[1] { // top-right
		b.AddBox(cx+hw-bar*0.5, cy+hh*0.5, z, bar, hh, bar)
	}
	if s[2] { // bottom-right
		b.AddBox(cx+hw-bar*0.5, cy-hh*0.5, z, bar, hh, bar)
	}
	if s[3] { // bottom
		b.AddBox(cx, cy-hh+bar*0.5, z, w, bar, bar)
	}
	if s[4] { // bottom-left
		b.AddBox(cx-hw+bar*0.5, cy-hh*0.5, z, bar, hh, bar)
	}
	if s[5] { // top-left
		b.AddBox(cx-hw+bar*0.5, cy+hh*0.5, z, bar, hh, bar)
	}
	if s[6] { // middle
		b.AddBox(cx, cy, z, w, bar, bar)
	}
}

// --- Preset Builders ---

// 1. bowling-lane: Lacquered maple lane deck with twin gutters, foul line, pinsetter mask hood,
// glowing lane number, targeting arrows, and triangle of 10 pins.
func bwlgBuildBowlingLane(bs *bwlgBuilderSet, w, d, h float64, rng *bwlgRNG) {
	deckH := 0.14
	laneW := w * 0.62
	gutterR := w * 0.088
	gutterThick := 0.018
	capW := (w - laneW - 4.0*gutterR) * 0.5
	if capW < 0.06 {
		capW = 0.06
	}

	// Sub-floor structural plinth spanning full footprint.
	bs.darkWood.AddBox(0, deckH*0.32, 0, w, deckH*0.64, d)

	// Approach apron (+Z front section) and lacquered maple lane deck.
	approachZ := d * 0.30
	foulZ := d*0.5 - approachZ
	bs.mapleLane.AddBox(0, deckH*0.82, foulZ+approachZ*0.5, w*0.96, deckH*0.36, approachZ)
	laneLen := d - approachZ
	laneCenterZ := foulZ - laneLen*0.5
	bs.mapleLane.AddBox(0, deckH*0.82, laneCenterZ, laneW, deckH*0.36, laneLen)

	// Foul line bar + foul sensor boxes on each side.
	bs.pinStripe.AddBox(0, deckH+0.004, foulZ, laneW+gutterR*0.4, 0.008, 0.045)
	for _, side := range []float64{-1, 1} {
		bs.chromeTrim.AddBox(side*(laneW*0.5+gutterR*2.0+capW*0.4), deckH+0.04, foulZ, 0.07, 0.08, 0.12)
		bs.neonPrimary.AddBox(side*(laneW*0.5+gutterR*2.0+capW*0.4), deckH+0.085, foulZ, 0.03, 0.016, 0.03)
	}

	// Twin curved U-channel gutters running from foul line to pin pit.
	gutterX := laneW*0.5 + gutterR
	for _, side := range []float64{-1, 1} {
		bs.gutterRubber.addGutterTrough(side*gutterX, deckH, -d*0.5, foulZ, gutterR, gutterThick, 10)
		// Side capping / ball-bumper rails flanking the gutters.
		capX := side * (laneW*0.5 + gutterR*2.0 + capW*0.5)
		bs.darkWood.AddBox(capX, deckH*0.95, laneCenterZ, capW, deckH*0.55, laneLen)
		// Glowing cosmic guide strips inlaid along the capping top edge.
		bs.neonSecondary.AddBox(capX, deckH*1.23, laneCenterZ, 0.022, 0.012, laneLen*0.94)
	}

	// Seven inlaid targeting chevrons (arrows) on the maple deck.
	arrowBaseZ := foulZ - laneLen*0.24
	for i := -3; i <= 3; i++ {
		ax := float64(i) * (laneW * 0.115)
		az := arrowBaseZ - math.Abs(float64(i))*0.11
		bs.darkWood.AddBox(ax, deckH+0.003, az, 0.026, 0.006, 0.16)
		bs.neonSecondary.AddBox(ax, deckH+0.006, az-0.02, 0.012, 0.004, 0.10)
	}

	// Pin deck kickback side walls and rear pin pit backdrop.
	pitZ := -d * 0.5
	pitDepth := min(1.55, d*0.24)
	kickH := h * 0.48
	for _, side := range []float64{-1, 1} {
		kx := side * (w*0.5 - 0.05)
		bs.fiberglass.AddBox(kx, deckH+kickH*0.5, pitZ+pitDepth*0.5, 0.10, kickH, pitDepth)
		bs.chromeTrim.AddBox(kx, deckH+kickH+0.02, pitZ+pitDepth*0.5, 0.11, 0.03, pitDepth)
	}
	// Rear pin pit cushion wall.
	bs.gutterRubber.AddBox(0, deckH+h*0.42, pitZ+0.08, w-0.16, h*0.84, 0.14)

	// Sculpted pinsetter masking unit hood above the pins.
	maskZ := pitZ + pitDepth - 0.16
	maskBotY := deckH + 0.66
	maskTopY := h
	maskH := maskTopY - maskBotY
	// Main angled fiberglass mask fascia.
	bs.fiberglass.AddBox(0, maskBotY+maskH*0.5, maskZ, w*0.98, maskH, 0.34)
	// Recessed dark display window on the mask front.
	bs.gutterRubber.AddBox(0, maskBotY+maskH*0.50, maskZ+0.175, w*0.78, maskH*0.54, 0.04)
	// Chrome top and bottom trim moldings.
	bs.chromeTrim.AddBox(0, maskTopY-0.025, maskZ+0.02, w, 0.05, 0.38)
	bs.chromeTrim.AddBox(0, maskBotY+0.02, maskZ+0.02, w, 0.04, 0.38)
	// Sweeping neon accent bars framing the mask hood.
	bs.neonPrimary.AddBox(0, maskTopY-0.10, maskZ+0.19, w*0.88, 0.032, 0.024)
	bs.neonSecondary.AddBox(0, maskBotY+0.10, maskZ+0.19, w*0.88, 0.026, 0.024)

	// Glowing lane number digits centered in the mask window.
	laneNum := 1 + int(rng.NextU64()%8)
	bwlgAddLaneDigit(&bs.scoreScreen, 0, maskBotY+maskH*0.50, maskZ+0.20, 0.24, maskH*0.36, 0.036, laneNum)

	// Overhead pin-deck spotlight hood under the mask.
	bs.scoreScreen.AddBox(0, maskBotY-0.015, pitZ+pitDepth*0.55, laneW*0.76, 0.025, 0.18)

	// Triangle of 10 regulation bowling pins standing on the pin deck.
	headPinZ := pitZ + pitDepth*0.82
	pinSpacing := min(0.24, laneW*0.23)
	bwlgAddPinTriangle(bs, 0, deckH, headPinZ, pinSpacing, 0.96)
}

// 2. pin-rack: Standalone triangular arrangement of 10 classic red-necked bowling pins
// on a dark pin deck plinth with chrome bevel trim.
func bwlgBuildPinRack(bs *bwlgBuilderSet, w, d, h float64, rng *bwlgRNG) {
	plinthH := max(0.08, h*0.18)
	// Stepped dark rubber pin deck plinth.
	bs.gutterRubber.AddBox(0, plinthH*0.42, 0, w, plinthH*0.84, d)
	bs.mapleLane.AddBox(0, plinthH*0.92, 0, w*0.90, plinthH*0.18, d*0.90)

	// Chrome perimeter bevel trim around the plinth.
	trimT := 0.024
	bs.chromeTrim.AddBox(0, plinthH*0.88, d*0.46, w*0.96, trimT, trimT)
	bs.chromeTrim.AddBox(0, plinthH*0.88, -d*0.46, w*0.96, trimT, trimT)
	bs.chromeTrim.AddBox(-w*0.46, plinthH*0.88, 0, trimT, trimT, d*0.94)
	bs.chromeTrim.AddBox(w*0.46, plinthH*0.88, 0, trimT, trimT, d*0.94)

	// Subtle glowing spot markers under the 10 pin positions.
	spacing := min(w*0.24, d*0.25)
	headZ := d * 0.34
	rowDZ := spacing * 0.8660254
	for row := 0; row < 4; row++ {
		z := headZ - float64(row)*rowDZ
		count := row + 1
		startX := -0.5 * float64(count-1) * spacing
		for col := 0; col < count; col++ {
			px := startX + float64(col)*spacing
			bs.neonSecondary.AddCylinder(
				[3]float64{px, plinthH, z},
				[3]float64{px, plinthH + 0.004, z},
				0.034, 0.034, 12, false, true,
			)
		}
	}

	// 10 classic red-necked bowling pins.
	pinScale := (h - plinthH) / 0.381
	if pinScale < 0.7 {
		pinScale = 0.7
	}
	bwlgAddPinTriangle(bs, 0, plinthH, headZ, spacing, pinScale)

	// Optional slight deterministic micro-yaw variation on a spare display badge.
	_ = rng.Unit()
	bs.pinStripe.AddBox(0, plinthH*0.45, d*0.505, w*0.36, plinthH*0.28, 0.012)
}

// 3. ball-return: Sleek retro-hooded automatic ball return track stocked with glossy
// colorful bowling balls.
func bwlgBuildBallReturn(bs *bwlgBuilderSet, w, d, h float64, rng *bwlgRNG) {
	// Grounded dark rubber base plinth.
	baseH := 0.12
	bs.gutterRubber.AddBox(0, baseH*0.5, 0, w*0.92, baseH, d*0.96)

	// Front & rear support pedestals for the return rack.
	pedH := h * 0.52
	bs.fiberglass.AddBox(0, baseH+pedH*0.5, d*0.38, w*0.66, pedH, 0.24)
	bs.fiberglass.AddBox(0, baseH+pedH*0.5, -d*0.32, w*0.74, pedH, 0.56)

	// Sculpted retro-aerodynamic fiberglass ball-lift hood at the -Z lane-side end.
	hoodZ := -d * 0.28
	hoodH := h * 0.74
	bs.fiberglass.AddEllipsoid(0, baseH+hoodH*0.52, hoodZ, w*0.46, hoodH*0.48, d*0.24, 20, 14)
	// Hood side chrome fins & glowing accent stripe.
	for _, side := range []float64{-1, 1} {
		bs.chromeTrim.AddBox(side*w*0.46, baseH+hoodH*0.48, hoodZ+0.02, 0.024, 0.06, d*0.36)
		bs.neonPrimary.AddBox(side*w*0.48, baseH+hoodH*0.54, hoodZ+0.02, 0.016, 0.024, d*0.32)
	}
	// Hand-dryer air vent grille on top of the hood.
	bs.chromeTrim.AddCylinder(
		[3]float64{0, baseH + hoodH*0.95, hoodZ + 0.04},
		[3]float64{0, baseH + hoodH*1.01, hoodZ + 0.04},
		0.075, 0.065, 16, false, true,
	)
	bs.gutterRubber.AddCylinder(
		[3]float64{0, baseH + hoodH*1.01, hoodZ + 0.04},
		[3]float64{0, baseH + hoodH*1.02, hoodZ + 0.04},
		0.052, 0.052, 16, false, true,
	)

	// Twin parallel chrome return rails extending from the hood toward the bowler (+Z).
	railY := baseH + pedH
	railSpanZ0 := hoodZ + 0.14
	railSpanZ1 := d * 0.46
	railSep := w * 0.28
	for _, side := range []float64{-1, 1} {
		bs.chromeTrim.AddCylinder(
			[3]float64{side * railSep * 0.5, railY, railSpanZ0},
			[3]float64{side * railSep * 0.5, railY, railSpanZ1},
			0.022, 0.022, 12, true, true,
		)
	}
	// Lower storage return rail pair for extra balls.
	lowerY := baseH + pedH*0.42
	for _, side := range []float64{-1, 1} {
		bs.chromeTrim.AddCylinder(
			[3]float64{side * railSep * 0.5, lowerY, railSpanZ0 + 0.16},
			[3]float64{side * railSep * 0.5, lowerY, railSpanZ1 - 0.04},
			0.018, 0.018, 10, true, true,
		)
	}
	// Curved rubber bumper stop at the front (+Z) end of the rails.
	bs.gutterRubber.AddBox(0, railY+0.04, railSpanZ1+0.03, w*0.58, 0.11, 0.07)
	bs.neonSecondary.AddBox(0, railY+0.04, railSpanZ1+0.068, w*0.44, 0.024, 0.014)

	// Stock the upper and lower rails with glossy colorful bowling balls.
	ballR := 0.109
	ballCenterY := railY + math.Sqrt(max(0.001, ballR*ballR-(railSep*0.5)*(railSep*0.5)))
	ballStartZ := railSpanZ1 - ballR - 0.05
	ballStep := ballR*2.0 + 0.024
	for i := 0; i < 5; i++ {
		bz := ballStartZ - float64(i)*ballStep
		if bz < railSpanZ0+ballR {
			break
		}
		colorSlot := (i + int(rng.NextU64()%3)) % 3
		yaw := rng.RangeF(0, 2.0*math.Pi)
		bwlgAddBowlingBall(bs, 0, ballCenterY, bz, ballR, colorSlot, yaw)
	}
	// Three spare balls on the lower rack.
	lowerBallY := lowerY + math.Sqrt(max(0.001, ballR*ballR-(railSep*0.5)*(railSep*0.5)))
	for i := 0; i < 3; i++ {
		bz := ballStartZ - 0.10 - float64(i)*ballStep*1.12
		if bz < railSpanZ0+0.20 {
			break
		}
		colorSlot := (i + 1 + int(rng.NextU64()%3)) % 3
		yaw := rng.RangeF(0, 2.0*math.Pi)
		bwlgAddBowlingBall(bs, 0, lowerBallY, bz, ballR, colorSlot, yaw)
	}
}

// 4. scoring-desk: Pedestal player console with glowing CRT/LED scoreboard monitors and keypad.
func bwlgBuildScoringDesk(bs *bwlgBuilderSet, w, d, h float64, rng *bwlgRNG) {
	// Heavy circular chrome-trimmed base flange resting on y = 0.
	baseH := 0.07
	bs.gutterRubber.AddCylinder([3]float64{0, 0, 0}, [3]float64{0, baseH, 0}, w*0.30, w*0.26, 20, true, true)
	bs.chromeTrim.AddCylinder([3]float64{0, baseH, 0}, [3]float64{0, baseH + 0.025, 0}, w*0.25, w*0.24, 20, false, true)

	// Tapered central pedestal column.
	deskY := h * 0.62
	bs.fiberglass.AddCylinder([3]float64{0, baseH + 0.02, 0}, [3]float64{0, deskY, 0}, w*0.14, w*0.19, 18, false, true)
	bs.chromeTrim.AddCylinder([3]float64{0, deskY * 0.48, 0}, [3]float64{0, deskY*0.48 + 0.04, 0}, w*0.175, w*0.175, 18, false, false)

	// Main contoured console desk surface.
	bs.fiberglass.AddBox(0, deskY+0.05, 0.04, w, 0.10, d*0.76)
	bs.chromeTrim.AddBox(0, deskY+0.05, 0.04+d*0.385, w*1.01, 0.04, 0.022)
	// Angled front keypad panel with backlit buttons.
	kpCenter := [3]float64{0, deskY + 0.125, d * 0.20}
	bs.gutterRubber.AddRotatedBox(kpCenter, [3]float64{w * 0.52, 0.045, d * 0.28}, 0.24, 0, 0)
	for row := 0; row < 3; row++ {
		for col := 0; col < 5; col++ {
			bx := -w*0.20 + float64(col)*(w*0.10)
			bz := d*0.14 + float64(row)*0.055
			by := deskY + 0.155 - float64(row)*0.012
			if (row+col+int(rng.NextU64()))%3 == 0 {
				bs.neonPrimary.AddBox(bx, by, bz, 0.036, 0.016, 0.030)
			} else {
				bs.neonSecondary.AddBox(bx, by, bz, 0.036, 0.016, 0.030)
			}
		}
	}

	// Twin recessed cup holders flanking the keypad.
	for _, side := range []float64{-1, 1} {
		cx := side * w * 0.38
		bs.chromeTrim.AddCylinder([3]float64{cx, deskY + 0.095, d * 0.18}, [3]float64{cx, deskY + 0.115, d * 0.18}, 0.052, 0.052, 14, false, true)
		bs.gutterRubber.AddCylinder([3]float64{cx, deskY + 0.112, d * 0.18}, [3]float64{cx, deskY + 0.118, d * 0.18}, 0.040, 0.040, 14, false, true)
	}

	// Twin glowing CRT/LED scoreboard monitor hoods mounted on chrome necks at the rear of the desk.
	monY := deskY + (h-deskY)*0.56
	monW := w * 0.44
	monH := (h - deskY) * 0.68
	monD := d * 0.42
	for _, side := range []float64{-1, 1} {
		mx := side * (w * 0.245)
		mz := -d * 0.14
		// Support neck
		bs.chromeTrim.AddCylinder([3]float64{mx, deskY + 0.09, mz}, [3]float64{mx, monY - monH*0.42, mz}, 0.036, 0.032, 12, false, false)
		// Retro CRT housing & tapered rear shell
		bs.fiberglass.AddRotatedBox([3]float64{mx, monY, mz}, [3]float64{monW, monH, monD * 0.70}, -0.14, 0, 0)
		bs.gutterRubber.AddRotatedBox([3]float64{mx, monY, mz - monD*0.42}, [3]float64{monW * 0.72, monH * 0.72, monD * 0.34}, -0.14, 0, 0)
		// Dark bezel frame & glowing scoreboard screen
		bs.gutterRubber.AddRotatedBox([3]float64{mx, monY, mz + monD*0.35}, [3]float64{monW * 0.92, monH * 0.86, 0.03}, -0.14, 0, 0)
		bs.scoreScreen.AddRotatedBox([3]float64{mx, monY, mz + monD*0.37}, [3]float64{monW * 0.80, monH * 0.70, 0.018}, -0.14, 0, 0)
		// Top neon accent bar on each monitor
		bs.neonPrimary.AddBox(mx, monY+monH*0.50, mz+0.04, monW*0.76, 0.022, 0.022)
	}
}

// 5. shoe-counter: Retro bowling rental counter with pigeonhole cubbies stocked with rental shoes
// and a cash register.
func bwlgBuildShoeCounter(bs *bwlgBuilderSet, w, d, h float64, rng *bwlgRNG) {
	// Front rental counter desk (at +Z side).
	counterH := 1.02
	counterD := d * 0.46
	counterZ := d*0.5 - counterD*0.5

	// Chrome kickplate resting flush on y = 0.
	bs.chromeTrim.AddBox(0, 0.05, counterZ, w*0.96, 0.10, counterD*0.92)
	// Counter body & vertical wood-slat front fascia.
	bs.darkWood.AddBox(0, 0.10+(counterH-0.16)*0.5, counterZ, w*0.98, counterH-0.16, counterD*0.94)
	slatCount := 12
	for i := 0; i < slatCount; i++ {
		sx := -w*0.44 + float64(i)*(w*0.88/float64(slatCount-1))
		bs.mapleLane.AddBox(sx, 0.10+(counterH-0.16)*0.5, counterZ+counterD*0.48, 0.035, counterH-0.22, 0.022)
	}
	// Countertop laminate slab with chrome bullnose edge & neon under-lip strip.
	bs.fiberglass.AddBox(0, counterH-0.03, counterZ+0.02, w*1.02, 0.06, counterD*1.08)
	bs.chromeTrim.AddBox(0, counterH-0.03, counterZ+counterD*0.56, w*1.02, 0.045, 0.022)
	bs.neonSecondary.AddBox(0, counterH-0.08, counterZ+counterD*0.50, w*0.94, 0.020, 0.020)

	// Retro cash register on the right end of the counter.
	regX := w * 0.28
	regZ := counterZ
	bs.gutterRubber.AddBox(regX, counterH+0.045, regZ, 0.40, 0.09, 0.36)
	bs.chromeTrim.AddBox(regX, counterH+0.045, regZ+0.185, 0.34, 0.06, 0.016)
	bs.fiberglass.AddBox(regX, counterH+0.16, regZ-0.04, 0.34, 0.16, 0.26)
	bs.scoreScreen.AddBox(regX, counterH+0.27, regZ-0.10, 0.22, 0.075, 0.06)
	// Service bell & disinfectant spray bottle on the left side of the counter.
	bs.chromeTrim.AddEllipsoid(-w*0.26, counterH+0.018, counterZ+0.08, 0.055, 0.032, 0.055, 14, 8)
	bs.fiberglass.AddCylinder(
		[3]float64{-w * 0.38, counterH, counterZ - 0.04},
		[3]float64{-w * 0.38, counterH + 0.17, counterZ - 0.04},
		0.035, 0.028, 12, true, true,
	)
	bs.pinStripe.AddBox(-w*0.38, counterH+0.19, counterZ-0.02, 0.03, 0.035, 0.07)

	// Rear pigeonhole shoe cubby wall (at -Z side).
	rackD := d * 0.34
	rackZ := -d*0.5 + rackD*0.5
	rackH := h * 0.84
	bs.darkWood.AddBox(0, rackH*0.5, rackZ-rackD*0.46, w*0.98, rackH, 0.04)
	// Outer side walls and top/bottom frames.
	bs.darkWood.AddBox(-w*0.48, rackH*0.5, rackZ, 0.05, rackH, rackD)
	bs.darkWood.AddBox(w*0.48, rackH*0.5, rackZ, 0.05, rackH, rackD)
	bs.darkWood.AddBox(0, 0.04, rackZ, w*0.98, 0.08, rackD)
	bs.darkWood.AddBox(0, rackH-0.03, rackZ, w*0.98, 0.06, rackD)

	// Pigeonhole grid shelves & dividers stocked with rental shoes.
	rows := 4
	cols := 6
	shelfBot := 0.22
	shelfTop := rackH - 0.10
	cellH := (shelfTop - shelfBot) / float64(rows)
	cellW := (w * 0.92) / float64(cols)
	for r := 0; r <= rows; r++ {
		sy := shelfBot + float64(r)*cellH
		bs.mapleLane.AddBox(0, sy, rackZ, w*0.94, 0.024, rackD*0.92)
	}
	for c := 1; c < cols; c++ {
		cx := -w*0.46 + float64(c)*cellW
		bs.mapleLane.AddBox(cx, (shelfBot+shelfTop)*0.5, rackZ, 0.020, shelfTop-shelfBot, rackD*0.90)
	}
	for r := 0; r < rows; r++ {
		sy := shelfBot + float64(r)*cellH + 0.014
		for c := 0; c < cols; c++ {
			if (r+c+int(rng.NextU64()))%5 == 0 {
				continue // leave a few cubbies rented out for realism
			}
			cx := -w*0.46 + (float64(c)+0.5)*cellW
			bwlgAddRentalShoe(bs, cx-0.065, sy, rackZ+0.02, rng.RangeF(-0.08, 0.08), true)
			bwlgAddRentalShoe(bs, cx+0.065, sy, rackZ+0.02, rng.RangeF(-0.08, 0.08), false)
		}
	}

	// Overhead retro fascia canopy & glowing neon sign band above the shoe wall.
	fasciaY := rackH + (h-rackH)*0.5
	fasciaH := h - rackH
	bs.fiberglass.AddBox(0, fasciaY, rackZ+0.06, w*1.02, fasciaH, rackD*1.12)
	bs.chromeTrim.AddBox(0, h-0.02, rackZ+0.08, w*1.04, 0.04, rackD*1.16)
	bs.neonPrimary.AddBox(0, fasciaY, rackZ+rackD*0.64, w*0.82, fasciaH*0.28, 0.024)
	bs.neonSecondary.AddBox(0, fasciaY-fasciaH*0.30, rackZ+rackD*0.64, w*0.88, 0.022, 0.022)
}

// 6. neon-lane-sign: Curved glowing neon bowling pin & sweeping arrow marquee sign
// on a grounded display pedestal/bracket.
func bwlgBuildNeonLaneSign(bs *bwlgBuilderSet, w, d, h float64, rng *bwlgRNG) {
	// Grounded dark pedestal base + twin chrome mounting stanchions so the sign rests flush on y = 0.
	baseH := 0.10
	bs.gutterRubber.AddBox(0, baseH*0.5, 0, w*0.62, baseH, d*0.92)
	bs.chromeTrim.AddBox(0, baseH+0.015, 0, w*0.58, 0.03, d*0.84)

	signBotY := h * 0.24
	signTopY := h * 0.96
	signMidY := 0.5 * (signBotY + signTopY)
	signH := signTopY - signBotY

	for _, side := range []float64{-1, 1} {
		px := side * w * 0.24
		bs.chromeTrim.AddCylinder([3]float64{px, baseH, 0}, [3]float64{px, signBotY + 0.08, 0}, 0.036, 0.032, 12, false, false)
	}

	// Curved retro sheet-metal marquee backing built from angled panels along a gentle arc.
	arcSegs := 10
	arcSpan := w * 0.94
	curveDepth := d * 0.34
	panelW := arcSpan / float64(arcSegs)
	for i := 0; i < arcSegs; i++ {
		t := (float64(i)+0.5)/float64(arcSegs) - 0.5 // -0.5 .. +0.5
		px := t * arcSpan
		pz := -curveDepth * (4.0 * t * t)
		yaw := math.Atan(-8.0 * curveDepth * t / arcSpan)
		bs.fiberglass.AddRotatedBox([3]float64{px, signMidY, pz}, [3]float64{panelW * 1.04, signH, 0.12}, 0, yaw, 0)
		bs.chromeTrim.AddRotatedBox([3]float64{px, signTopY, pz + 0.02}, [3]float64{panelW * 1.06, 0.045, 0.16}, 0, yaw, 0)
		bs.chromeTrim.AddRotatedBox([3]float64{px, signBotY, pz + 0.02}, [3]float64{panelW * 1.06, 0.045, 0.16}, 0, yaw, 0)
	}
	// Rear neon transformer housing.
	bs.gutterRubber.AddBox(0, signMidY, -0.14, w*0.36, signH*0.42, 0.16)

	// Glowing neon tube border sweeping across top and bottom of the curved marquee.
	var topPts, botPts [][3]float64
	for i := 0; i <= 14; i++ {
		t := float64(i)/14.0 - 0.5
		px := t * arcSpan * 0.92
		pz := -curveDepth*(4.0*t*t) + 0.085
		topPts = append(topPts, [3]float64{px, signTopY - 0.08, pz})
		botPts = append(botPts, [3]float64{px, signBotY + 0.08, pz})
	}
	bs.neonSecondary.AddTubePath(topPts, 0.020, 10, true)
	bs.neonSecondary.AddTubePath(botPts, 0.020, 10, true)

	// Sculptural glowing neon bowling pin silhouette on the left half of the sign.
	pinCX := -w * 0.24
	pinOutline := [][2]float64{
		{-0.07, -0.34}, {-0.14, -0.14}, {-0.12, 0.04}, {-0.055, 0.16},
		{-0.068, 0.28}, {0.0, 0.35}, {0.068, 0.28}, {0.055, 0.16},
		{0.12, 0.04}, {0.14, -0.14}, {0.07, -0.34}, {-0.07, -0.34},
	}
	pinPts := make([][3]float64, len(pinOutline))
	for i, pt := range pinOutline {
		px := pinCX + pt[0]*signH
		py := signMidY + pt[1]*signH
		t := px / arcSpan
		pz := -curveDepth*(4.0*t*t) + 0.105
		pinPts[i] = [3]float64{px, py, pz}
	}
	bs.neonPrimary.AddTubePath(pinPts, 0.022, 10, true)
	// Twin neck stripe bars on the neon pin.
	for _, ny := range []float64{0.14, 0.20} {
		py := signMidY + ny*signH
		t := pinCX / arcSpan
		pz := -curveDepth*(4.0*t*t) + 0.115
		bs.neonSecondary.AddBox(pinCX, py, pz, 0.11*signH, 0.024, 0.024)
	}

	// Sweeping neon arrow pointing right across the sign face.
	var arrowShaft [][3]float64
	for i := 0; i <= 10; i++ {
		u := float64(i) / 10.0
		px := -w*0.02 + u*(w*0.42)
		py := signMidY + math.Sin(u*math.Pi)*0.08*signH
		t := px / arcSpan
		pz := -curveDepth*(4.0*t*t) + 0.110
		arrowShaft = append(arrowShaft, [3]float64{px, py, pz})
	}
	bs.neonPrimary.AddTubePath(arrowShaft, 0.024, 10, true)
	// Arrowhead chevron at the right tip.
	tip := arrowShaft[len(arrowShaft)-1]
	headPts := [][3]float64{
		{tip[0] - 0.18, tip[1] + 0.16, tip[2] + 0.005},
		{tip[0] + 0.02, tip[1], tip[2] + 0.005},
		{tip[0] - 0.18, tip[1] - 0.16, tip[2] + 0.005},
	}
	bs.neonPrimary.AddTubePath(headPts, 0.024, 10, true)

	// Atomic starburst accent dots.
	starCount := 3 + int(rng.NextU64()%2)
	for i := 0; i < starCount; i++ {
		sx := 0.04*w + float64(i)*0.11*w
		sy := signBotY + 0.20*signH + float64(i%2)*0.08*signH
		t := sx / arcSpan
		sz := -curveDepth*(4.0*t*t) + 0.105
		bs.scoreScreen.AddEllipsoid(sx, sy, sz, 0.028, 0.028, 0.020, 10, 6)
	}
}

// 7. lounge-sofa: Semi-circular molded fiberglass-and-vinyl bowler seating bench
// with central drink table.
func bwlgBuildLoungeSofa(bs *bwlgBuilderSet, w, d, h float64, rng *bwlgRNG) {
	// Circular carpet mat grounding the seating bay.
	bs.carpetFloor.AddCylinder([3]float64{0, 0, 0}, [3]float64{0, 0.024, 0}, max(w, d)*0.50, max(w, d)*0.50, 28, true, true)

	// Semi-circular molded fiberglass bench wrapping from -105 deg to +105 deg around the rear (-Z).
	arcR := min(w*0.40, d*0.42)
	seatY := h * 0.44
	backH := h * 0.56
	segs := 14
	startAng := -math.Pi * 0.58
	endAng := math.Pi * 0.58
	segArc := (endAng - startAng) / float64(segs)

	for i := 0; i < segs; i++ {
		a := startAng + (float64(i)+0.5)*segArc
		// Center of arc is at (0, 0, d*0.10), bench opens toward +Z.
		cx := arcR * math.Sin(a)
		cz := d*0.10 - arcR*math.Cos(a)
		segW := arcR*segArc*1.08 + 0.02

		// Molded fiberglass outer shell & under-seat apron.
		bs.fiberglass.AddRotatedBox([3]float64{cx, seatY - 0.06, cz}, [3]float64{segW, 0.14, 0.54}, 0, -a, 0)
		// Outer curved fiberglass backrest shell.
		bx := (arcR + 0.24) * math.Sin(a)
		bz := d*0.10 - (arcR+0.24)*math.Cos(a)
		bs.fiberglass.AddRotatedBox([3]float64{bx, seatY + backH*0.46, bz}, [3]float64{segW * 1.12, backH, 0.10}, -0.10, -a, 0)

		// Plush tufted vinyl seat cushion & backrest cushion.
		bs.vinylSeating.AddRotatedBox([3]float64{cx, seatY + 0.055, cz}, [3]float64{segW * 0.96, 0.11, 0.48}, 0, -a, 0)
		ix := (arcR + 0.16) * math.Sin(a)
		iz := d*0.10 - (arcR+0.16)*math.Cos(a)
		bs.vinylSeating.AddRotatedBox([3]float64{ix, seatY + backH*0.44, iz}, [3]float64{segW * 0.96, backH * 0.86, 0.12}, -0.10, -a, 0)

		// Chrome trim welt along backrest top edge.
		tx := (arcR + 0.24) * math.Sin(a)
		tz := d*0.10 - (arcR+0.24)*math.Cos(a)
		bs.chromeTrim.AddRotatedBox([3]float64{tx, seatY + backH*0.96, tz}, [3]float64{segW * 1.12, 0.032, 0.12}, 0, -a, 0)
	}

	// Chrome pedestal legs supporting the curved bench.
	for i := 0; i <= 4; i++ {
		a := startAng + float64(i)/4.0*(endAng-startAng)
		lx := arcR * math.Sin(a)
		lz := d*0.10 - arcR*math.Cos(a)
		bs.chromeTrim.AddCylinder([3]float64{lx, 0.024, lz}, [3]float64{lx, seatY - 0.10, lz}, 0.032, 0.026, 12, true, false)
		bs.gutterRubber.AddCylinder([3]float64{lx, 0.020, lz}, [3]float64{lx, 0.038, lz}, 0.050, 0.044, 12, true, true)
	}

	// Central tulip-base retro cocktail/drink table.
	tableX := 0.0
	tableZ := d * 0.14
	tableH := h * 0.64
	tableR := min(w, d) * 0.21
	bs.chromeTrim.AddCylinder([3]float64{tableX, 0.024, tableZ}, [3]float64{tableX, 0.065, tableZ}, tableR*0.58, tableR*0.36, 20, true, true)
	bs.chromeTrim.AddCylinder([3]float64{tableX, 0.060, tableZ}, [3]float64{tableX, tableH - 0.04, tableZ}, 0.045, 0.038, 16, false, false)
	bs.fiberglass.AddCylinder([3]float64{tableX, tableH - 0.045, tableZ}, [3]float64{tableX, tableH, tableZ}, tableR, tableR, 24, true, true)
	bs.chromeTrim.AddCylinder([3]float64{tableX, tableH - 0.042, tableZ}, [3]float64{tableX, tableH - 0.004, tableZ}, tableR+0.012, tableR+0.012, 24, false, false)

	// Glowing retro coaster ring + two soda tumblers on the drink table.
	bs.neonSecondary.AddCylinder([3]float64{tableX, tableH, tableZ}, [3]float64{tableX, tableH + 0.012, tableZ}, tableR*0.32, tableR*0.32, 16, false, true)
	for i := 0; i < 2; i++ {
		ang := rng.RangeF(0.4, 2.2) + float64(i)*math.Pi*0.85
		gx := tableX + tableR*0.54*math.Cos(ang)
		gz := tableZ + tableR*0.54*math.Sin(ang)
		bs.pinEnamel.AddCylinder([3]float64{gx, tableH, gz}, [3]float64{gx, tableH + 0.13, gz}, 0.030, 0.040, 12, true, true)
		bs.pinStripe.AddCylinder([3]float64{gx, tableH + 0.08, gz}, [3]float64{gx, tableH + 0.10, gz}, 0.038, 0.039, 12, false, false)
	}
}

// 8. bowling-alley: Complete curated bowling alley vignette combining twin bowling lanes,
// automatic ball return, pedestal scoring desk, semi-circular lounge sofa, and glowing neon signage.
func bwlgBuildBowlingAlley(bs *bwlgBuilderSet, w, d, h float64, rng *bwlgRNG) {
	floorH := 0.08
	// Full alley concourse carpet & wood approach floor.
	bs.carpetFloor.AddBox(0, floorH*0.5, 0, w, floorH, d)

	// Side architectural walls & dark wood wainscoting framing the alley vignette.
	wallH := h * 0.88
	for _, side := range []float64{-1, 1} {
		wx := side * (w*0.5 - 0.08)
		bs.darkWood.AddBox(wx, floorH+wallH*0.5, -d*0.06, 0.16, wallH, d*0.86)
		// Horizontal glowing neon racing stripes along both alley walls.
		bs.neonPrimary.AddBox(wx-side*0.085, floorH+wallH*0.66, -d*0.06, 0.020, 0.038, d*0.80)
		bs.neonSecondary.AddBox(wx-side*0.085, floorH+wallH*0.58, -d*0.06, 0.020, 0.028, d*0.80)
	}

	// 1. Twin parallel bowling lanes occupying the rear 70% of the alley.
	laneW := 1.72
	laneD := d * 0.66
	laneH := 1.95
	laneZ := -d*0.5 + laneD*0.5 + 0.14
	for i, side := range []float64{-1, 1} {
		var laneSet bwlgBuilderSet
		bwlgBuildBowlingLane(&laneSet, laneW, laneD, laneH, bwlgNewRNG(int64(rng.state^uint64(101+i*37))))
		bwlgAppendSet(bs, &laneSet, [3]float64{side * (laneW*0.5 + 0.24), floorH, laneZ}, 0, 0, 0, 1.0)
	}

	// 2. Central automatic ball return track positioned between the twin lanes.
	var retSet bwlgBuilderSet
	bwlgBuildBallReturn(&retSet, 0.56, 2.25, 0.90, bwlgNewRNG(int64(rng.state^202)))
	bwlgAppendSet(bs, &retSet, [3]float64{0, floorH, laneZ + laneD*0.32}, 0, 0, 0, 1.0)

	// 3. Pedestal scoring desk in the bowler approach concourse.
	var deskSet bwlgBuilderSet
	bwlgBuildScoringDesk(&deskSet, 1.18, 0.92, 1.44, bwlgNewRNG(int64(rng.state^303)))
	bwlgAppendSet(bs, &deskSet, [3]float64{0, floorH, d * 0.22}, 0, 0, 0, 1.0)

	// 4. Semi-circular bowler lounge sofa with central drink table behind the scoring desk.
	var sofaSet bwlgBuilderSet
	bwlgBuildLoungeSofa(&sofaSet, 2.40, 1.80, 0.96, bwlgNewRNG(int64(rng.state^404)))
	bwlgAppendSet(bs, &sofaSet, [3]float64{0, floorH, d * 0.37}, 0, math.Pi, 0, 0.94)

	// 5. Overhead neon lane sign spanning above the twin pinsetter hoods.
	var signSet bwlgBuilderSet
	bwlgBuildNeonLaneSign(&signSet, w*0.62, 0.44, 1.10, bwlgNewRNG(int64(rng.state^505)))
	bwlgAppendSet(bs, &signSet, [3]float64{0, floorH + laneH - 0.14, laneZ - laneD*0.36}, 0, 0, 0, 1.0)
}

// BuildBowling generates a deterministic procedural retro bowling alley or entertainment lounge prop
// aligned flush to y = 0 with clean UVs, outward unit normals, tangents, and distinct PBR materials.
func BuildBowling(opts BowlingOptions) (*scenemodel.Built, BowlingReport, error) {
	norm, err := bwlgResolveOpts(opts)
	if err != nil {
		return nil, BowlingReport{}, err
	}

	rng := bwlgNewRNG(norm.seed)
	var bs bwlgBuilderSet

	switch norm.preset {
	case BowlingTypeBowlingLane:
		bwlgBuildBowlingLane(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BowlingTypePinRack:
		bwlgBuildPinRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BowlingTypeBallReturn:
		bwlgBuildBallReturn(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BowlingTypeScoringDesk:
		bwlgBuildScoringDesk(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BowlingTypeShoeCounter:
		bwlgBuildShoeCounter(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BowlingTypeNeonLaneSign:
		bwlgBuildNeonLaneSign(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BowlingTypeLoungeSofa:
		bwlgBuildLoungeSofa(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BowlingTypeBowlingAlley:
		bwlgBuildBowlingAlley(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := bwlgSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bwlgAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type bwlgSlot struct {
		name      string
		builder   *bwlgMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []bwlgSlot{
		{
			name:      "lacquered_maple",
			builder:   &bs.mapleLane,
			color:     pal.mapleLane,
			roughness: pal.mapleRough,
			metallic:  0.02,
		},
		{
			name:      "dark_alley_wood",
			builder:   &bs.darkWood,
			color:     pal.darkWood,
			roughness: 0.48,
			metallic:  0.02,
		},
		{
			name:      "gutter_rubber",
			builder:   &bs.gutterRubber,
			color:     pal.gutterRubber,
			roughness: 0.78,
			metallic:  0.02,
		},
		{
			name:      "pin_enamel",
			builder:   &bs.pinEnamel,
			color:     pal.pinEnamel,
			roughness: 0.16,
			metallic:  0.02,
		},
		{
			name:      "pin_neck_stripe",
			builder:   &bs.pinStripe,
			color:     pal.pinStripe,
			roughness: 0.20,
			metallic:  0.04,
		},
		{
			name:      "ball_gloss_primary",
			builder:   &bs.ballPrimary,
			color:     pal.ballPrimary,
			roughness: 0.10,
			metallic:  0.12,
		},
		{
			name:      "ball_gloss_secondary",
			builder:   &bs.ballSecondary,
			color:     pal.ballSecondary,
			roughness: 0.10,
			metallic:  0.12,
		},
		{
			name:      "ball_gloss_accent",
			builder:   &bs.ballAccent,
			color:     pal.ballAccent,
			roughness: 0.10,
			metallic:  0.14,
		},
		{
			name:      "chrome_trim",
			builder:   &bs.chromeTrim,
			color:     pal.chromeTrim,
			roughness: 0.16,
			metallic:  0.94,
		},
		{
			name:      "molded_fiberglass",
			builder:   &bs.fiberglass,
			color:     pal.fiberglass,
			roughness: 0.28,
			metallic:  0.04,
		},
		{
			name:      "vinyl_seating",
			builder:   &bs.vinylSeating,
			color:     pal.vinylSeating,
			roughness: 0.46,
			metallic:  0.02,
		},
		{
			name:      "alley_carpet",
			builder:   &bs.carpetFloor,
			color:     pal.carpetFloor,
			roughness: 0.88,
			metallic:  0.0,
		},
		{
			name:      "neon_primary_glow",
			builder:   &bs.neonPrimary,
			color:     pal.neonPriBase,
			roughness: 0.18,
			metallic:  0.0,
			emissive:  pal.neonPriEmit,
		},
		{
			name:      "neon_secondary_glow",
			builder:   &bs.neonSecondary,
			color:     pal.neonSecBase,
			roughness: 0.18,
			metallic:  0.0,
			emissive:  pal.neonSecEmit,
		},
		{
			name:      "scoreboard_emissive",
			builder:   &bs.scoreScreen,
			color:     pal.scoreBase,
			roughness: 0.16,
			metallic:  0.0,
			emissive:  pal.scoreEmit,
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
			return nil, BowlingReport{}, fmt.Errorf("scene: bowling %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, BowlingReport{}, fmt.Errorf("scene: bowling %q produced no geometry", norm.preset)
	}

	nodeName := "bowling_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, BowlingReport{}, err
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

	report := BowlingReport{
		Type:        norm.preset,
		Style:       norm.style,
		Width:       bwlgRound6(bounds.Max[0] - bounds.Min[0]),
		Depth:       bwlgRound6(bounds.Max[2] - bounds.Min[2]),
		Height:      bwlgRound6(bounds.Max[1] - bounds.Min[1]),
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

// BuildBowlingSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated bowling
// alley or entertainment lounge GLB asset under stylized neon/lounge lighting with hero framing.
func BuildBowlingSceneDoc(glbRelPath string, report BowlingReport) *sceneformat.SceneDoc {
	_, pal, err := bwlgResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = bwlgResolveStyle(DefaultBowlingStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.55)

	az := 0.42
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.65, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := bwlgLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(120.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.75)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "bowling_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    bwlgRoundF32(camX),
			Y:    bwlgRoundF32(camY),
			PosZ: bwlgRoundF32(camZ),
			RotX: bwlgRoundF32(camPitch),
			RotY: bwlgRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "alley_key",
			Name: "Bowling Alley Key Light",
			X:    bwlgRoundF32(cx - dist*0.60),
			Y:    bwlgRoundF32(cy + dist*1.05),
			PosZ: bwlgRoundF32(cz + dist*0.60),
			RotX: -0.72,
			RotY: -0.55,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "alley_rim",
			Name: "Alley Neon Rim Light",
			X:    bwlgRoundF32(cx + dist*0.80),
			Y:    bwlgRoundF32(cy + dist*0.55),
			PosZ: bwlgRoundF32(cz - dist*0.80),
			RotX: -0.34,
			RotY: 2.38,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "neon_accent",
			Name: "Neon Marquee Accent",
			X:    bwlgRoundF32(cx + spanX*0.20),
			Y:    bwlgRoundF32(max(0.90, spanY*0.65)),
			PosZ: bwlgRoundF32(cz + spanZ*0.25),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     bwlgRoundF32(max(6.0, radius*3.4)),
			},
		},
		{
			ID:    modelID,
			Name:  "Bowling " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Retro Bowling Alley - " + report.Type,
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
				HeightFalloff: 0.24,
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

// BuildBowlingSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated bowling alley or lounge asset.
func BuildBowlingSceneYAML(glbRelPath string, report BowlingReport) ([]byte, error) {
	doc := BuildBowlingSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate bowling scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode bowling scene: %w", err)
	}
	return raw, nil
}

func bwlgLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(bwlgClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func bwlgRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

func bwlgRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
