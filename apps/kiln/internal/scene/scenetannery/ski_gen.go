package scenetannery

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

// Supported procedural alpine ski resort, gondola, and mountain chalet prop presets for BuildSki.
const (
	SkiTypeLiftTower     = "lift-tower"
	SkiTypeGondolaCabin  = "gondola-cabin"
	SkiTypeSkiRack       = "ski-rack"
	SkiTypeChaletHearth  = "chalet-hearth"
	SkiTypeSnowCannon    = "snow-cannon"
	SkiTypeTrailSignpost = "trail-signpost"
	SkiTypeTimberDeck    = "timber-deck"
	SkiTypeAlpineStation = "alpine-station"
)

// Supported visual styles for procedural alpine ski resort and chalet assets.
const (
	SkiStyleSwissTimber  = "swiss-timber"
	SkiStyleModernAlpine = "modern-alpine"
	SkiStyleRetro80s     = "retro-80s"
	SkiStyleNightPowder  = "night-powder"
)

// Defaults for procedural ski resort prop generation.
const (
	DefaultSkiType  = SkiTypeLiftTower
	DefaultSkiStyle = SkiStyleSwissTimber
	DefaultSkiSeed  = int64(1)
)

// SkiTypes returns all 8 supported alpine ski resort presets in canonical order.
func SkiTypes() []string {
	return []string{
		SkiTypeLiftTower,
		SkiTypeGondolaCabin,
		SkiTypeSkiRack,
		SkiTypeChaletHearth,
		SkiTypeSnowCannon,
		SkiTypeTrailSignpost,
		SkiTypeTimberDeck,
		SkiTypeAlpineStation,
	}
}

// SkiStyles returns all 4 supported alpine visual styles in canonical order.
func SkiStyles() []string {
	return []string{
		SkiStyleSwissTimber,
		SkiStyleModernAlpine,
		SkiStyleRetro80s,
		SkiStyleNightPowder,
	}
}

// SkiOptions configures procedural alpine ski resort, gondola, and mountain chalet prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, UVs, outward unit
// normals, tangents, and distinct PBR material slots.
type SkiOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// SkiReport summarizes a generated procedural alpine ski resort asset.
type SkiReport struct {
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

type skirDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func skirDefaultDims(preset string) (skirDefaults, bool) {
	switch preset {
	case SkiTypeLiftTower:
		return skirDefaults{Width: 4.20, Depth: 2.60, Height: 7.60}, true
	case SkiTypeGondolaCabin:
		return skirDefaults{Width: 2.30, Depth: 2.60, Height: 3.35}, true
	case SkiTypeSkiRack:
		return skirDefaults{Width: 2.80, Depth: 1.25, Height: 1.85}, true
	case SkiTypeChaletHearth:
		return skirDefaults{Width: 2.60, Depth: 1.50, Height: 3.20}, true
	case SkiTypeSnowCannon:
		return skirDefaults{Width: 1.75, Depth: 2.35, Height: 2.15}, true
	case SkiTypeTrailSignpost:
		return skirDefaults{Width: 1.65, Depth: 1.35, Height: 2.85}, true
	case SkiTypeTimberDeck:
		return skirDefaults{Width: 4.60, Depth: 3.40, Height: 2.75}, true
	case SkiTypeAlpineStation:
		return skirDefaults{Width: 13.20, Depth: 10.40, Height: 7.80}, true
	default:
		return skirDefaults{}, false
	}
}

type skirPalette struct {
	freshSnow       math3d.Vec4
	larchTimber     math3d.Vec4
	galvanizedSteel math3d.Vec4
	darkIron        math3d.Vec4
	stoneMasonry    math3d.Vec4
	gondolaEnamel   math3d.Vec4
	tintedGlass     math3d.Vec4
	safetyYellow    math3d.Vec4
	trailGreen      math3d.Vec4
	trailBlue       math3d.Vec4
	hearthBase      math3d.Vec4
	hearthEmit      math3d.Vec3

	skyZenith  string
	skyHorizon string
	skyGround  string
	ambientHex string
	fogHex     string
	keyHex     string
	rimHex     string
	pointHex   string
	ambInt     float32
	iblInt     float32
	keyInt     float32
	rimInt     float32
	pointInt   float32
	fogDensity float32
	exposure   float32
}

func skirResolveStyle(style string) (string, skirPalette, error) {
	s := strings.ToLower(strings.TrimSpace(style))
	if s == "" {
		s = DefaultSkiStyle
	}
	switch s {
	case SkiStyleSwissTimber:
		return s, skirPalette{
			freshSnow:       math3d.Vec4{X: 0.90, Y: 0.93, Z: 0.97, W: 1.0},
			larchTimber:     math3d.Vec4{X: 0.44, Y: 0.27, Z: 0.14, W: 1.0},
			galvanizedSteel: math3d.Vec4{X: 0.66, Y: 0.70, Z: 0.74, W: 1.0},
			darkIron:        math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1.0},
			stoneMasonry:    math3d.Vec4{X: 0.46, Y: 0.47, Z: 0.49, W: 1.0},
			gondolaEnamel:   math3d.Vec4{X: 0.76, Y: 0.11, Z: 0.12, W: 1.0},
			tintedGlass:     math3d.Vec4{X: 0.14, Y: 0.24, Z: 0.34, W: 1.0},
			safetyYellow:    math3d.Vec4{X: 0.92, Y: 0.68, Z: 0.08, W: 1.0},
			trailGreen:      math3d.Vec4{X: 0.12, Y: 0.56, Z: 0.24, W: 1.0},
			trailBlue:       math3d.Vec4{X: 0.10, Y: 0.36, Z: 0.78, W: 1.0},
			hearthBase:      math3d.Vec4{X: 0.98, Y: 0.54, Z: 0.16, W: 1.0},
			hearthEmit:      math3d.Vec3{X: 2.20, Y: 0.95, Z: 0.24},
			skyZenith:       "#2563a8",
			skyHorizon:      "#c6e2f7",
			skyGround:       "#dce6f0",
			ambientHex:      "#b8d2ec",
			fogHex:          "#cfe2f2",
			keyHex:          "#fff4df",
			rimHex:          "#9cc6f5",
			pointHex:        "#ffaa52",
			ambInt:          0.46,
			iblInt:          0.54,
			keyInt:          2.85,
			rimInt:          0.85,
			pointInt:        1.65,
			fogDensity:      0.008,
			exposure:        1.05,
		}, nil
	case SkiStyleModernAlpine:
		return s, skirPalette{
			freshSnow:       math3d.Vec4{X: 0.86, Y: 0.90, Z: 0.95, W: 1.0},
			larchTimber:     math3d.Vec4{X: 0.26, Y: 0.21, Z: 0.17, W: 1.0},
			galvanizedSteel: math3d.Vec4{X: 0.56, Y: 0.60, Z: 0.66, W: 1.0},
			darkIron:        math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.14, W: 1.0},
			stoneMasonry:    math3d.Vec4{X: 0.36, Y: 0.39, Z: 0.43, W: 1.0},
			gondolaEnamel:   math3d.Vec4{X: 0.16, Y: 0.20, Z: 0.26, W: 1.0},
			tintedGlass:     math3d.Vec4{X: 0.08, Y: 0.16, Z: 0.26, W: 1.0},
			safetyYellow:    math3d.Vec4{X: 0.95, Y: 0.42, Z: 0.06, W: 1.0},
			trailGreen:      math3d.Vec4{X: 0.10, Y: 0.62, Z: 0.36, W: 1.0},
			trailBlue:       math3d.Vec4{X: 0.08, Y: 0.44, Z: 0.86, W: 1.0},
			hearthBase:      math3d.Vec4{X: 0.96, Y: 0.72, Z: 0.42, W: 1.0},
			hearthEmit:      math3d.Vec3{X: 1.95, Y: 1.32, Z: 0.62},
			skyZenith:       "#344860",
			skyHorizon:      "#a8bacd",
			skyGround:       "#cfd8e2",
			ambientHex:      "#9fb4ca",
			fogHex:          "#b5c6d8",
			keyHex:          "#eef5ff",
			rimHex:          "#7aa8d8",
			pointHex:        "#ffd296",
			ambInt:          0.42,
			iblInt:          0.52,
			keyInt:          2.55,
			rimInt:          0.95,
			pointInt:        1.55,
			fogDensity:      0.011,
			exposure:        1.02,
		}, nil
	case SkiStyleRetro80s:
		return s, skirPalette{
			freshSnow:       math3d.Vec4{X: 0.94, Y: 0.95, Z: 0.99, W: 1.0},
			larchTimber:     math3d.Vec4{X: 0.56, Y: 0.35, Z: 0.18, W: 1.0},
			galvanizedSteel: math3d.Vec4{X: 0.74, Y: 0.77, Z: 0.82, W: 1.0},
			darkIron:        math3d.Vec4{X: 0.18, Y: 0.16, Z: 0.24, W: 1.0},
			stoneMasonry:    math3d.Vec4{X: 0.54, Y: 0.52, Z: 0.56, W: 1.0},
			gondolaEnamel:   math3d.Vec4{X: 0.86, Y: 0.14, Z: 0.46, W: 1.0},
			tintedGlass:     math3d.Vec4{X: 0.10, Y: 0.38, Z: 0.48, W: 1.0},
			safetyYellow:    math3d.Vec4{X: 0.98, Y: 0.82, Z: 0.10, W: 1.0},
			trailGreen:      math3d.Vec4{X: 0.08, Y: 0.76, Z: 0.56, W: 1.0},
			trailBlue:       math3d.Vec4{X: 0.12, Y: 0.48, Z: 0.96, W: 1.0},
			hearthBase:      math3d.Vec4{X: 1.00, Y: 0.44, Z: 0.26, W: 1.0},
			hearthEmit:      math3d.Vec3{X: 2.35, Y: 0.78, Z: 0.46},
			skyZenith:       "#1b4fc4",
			skyHorizon:      "#8cd6f8",
			skyGround:       "#e2eef8",
			ambientHex:      "#b2d8f8",
			fogHex:          "#c6e4fa",
			keyHex:          "#fff8e8",
			rimHex:          "#ff86c4",
			pointHex:        "#ff9452",
			ambInt:          0.48,
			iblInt:          0.56,
			keyInt:          2.95,
			rimInt:          0.92,
			pointInt:        1.70,
			fogDensity:      0.007,
			exposure:        1.08,
		}, nil
	case SkiStyleNightPowder:
		return s, skirPalette{
			freshSnow:       math3d.Vec4{X: 0.68, Y: 0.78, Z: 0.92, W: 1.0},
			larchTimber:     math3d.Vec4{X: 0.32, Y: 0.20, Z: 0.12, W: 1.0},
			galvanizedSteel: math3d.Vec4{X: 0.48, Y: 0.55, Z: 0.65, W: 1.0},
			darkIron:        math3d.Vec4{X: 0.10, Y: 0.12, Z: 0.16, W: 1.0},
			stoneMasonry:    math3d.Vec4{X: 0.30, Y: 0.34, Z: 0.42, W: 1.0},
			gondolaEnamel:   math3d.Vec4{X: 0.64, Y: 0.14, Z: 0.18, W: 1.0},
			tintedGlass:     math3d.Vec4{X: 0.06, Y: 0.12, Z: 0.24, W: 1.0},
			safetyYellow:    math3d.Vec4{X: 0.96, Y: 0.62, Z: 0.08, W: 1.0},
			trailGreen:      math3d.Vec4{X: 0.12, Y: 0.58, Z: 0.32, W: 1.0},
			trailBlue:       math3d.Vec4{X: 0.14, Y: 0.42, Z: 0.88, W: 1.0},
			hearthBase:      math3d.Vec4{X: 1.00, Y: 0.66, Z: 0.22, W: 1.0},
			hearthEmit:      math3d.Vec3{X: 2.95, Y: 1.55, Z: 0.42},
			skyZenith:       "#0a1328",
			skyHorizon:      "#1d335a",
			skyGround:       "#121d32",
			ambientHex:      "#4c6ea0",
			fogHex:          "#1a2c4a",
			keyHex:          "#a8ccff",
			rimHex:          "#6898e6",
			pointHex:        "#ffb454",
			ambInt:          0.26,
			iblInt:          0.32,
			keyInt:          1.75,
			rimInt:          0.95,
			pointInt:        2.45,
			fogDensity:      0.015,
			exposure:        1.12,
		}, nil
	default:
		return "", skirPalette{}, fmt.Errorf("unknown ski style %q (want %s)", style, strings.Join(SkiStyles(), ", "))
	}
}

type skirResolvedOpts struct {
	preset  string
	style   string
	palette skirPalette
	width   float64
	depth   float64
	height  float64
	defDims skirDefaults
	seed    int64
}

func skirResolveOpts(opts SkiOptions) (skirResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultSkiType
	}
	defs, ok := skirDefaultDims(preset)
	if !ok {
		return skirResolvedOpts{}, fmt.Errorf("unknown ski preset %q (want %s)", opts.Type, strings.Join(SkiTypes(), ", "))
	}
	style, pal, err := skirResolveStyle(opts.Style)
	if err != nil {
		return skirResolvedOpts{}, err
	}

	w := defs.Width
	if opts.Width != 0 {
		if !skirIsPosFinite(opts.Width) {
			return skirResolvedOpts{}, fmt.Errorf("ski width must be positive and finite, got %v", opts.Width)
		}
		w = opts.Width
	}
	d := defs.Depth
	if opts.Depth != 0 {
		if !skirIsPosFinite(opts.Depth) {
			return skirResolvedOpts{}, fmt.Errorf("ski depth must be positive and finite, got %v", opts.Depth)
		}
		d = opts.Depth
	}
	h := defs.Height
	if opts.Height != 0 {
		if !skirIsPosFinite(opts.Height) {
			return skirResolvedOpts{}, fmt.Errorf("ski height must be positive and finite, got %v", opts.Height)
		}
		h = opts.Height
	}
	seed := opts.Seed
	if seed == 0 {
		seed = DefaultSkiSeed
	}
	return skirResolvedOpts{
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

func skirIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// skirRNG is a deterministic xorshift64* PRNG for alpine prop variations.
type skirRNG struct {
	state uint64
}

func skirNewRNG(seed int64) *skirRNG {
	s := uint64(seed) ^ 0x534b494c4f444745
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &skirRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *skirRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *skirRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *skirRNG) Signed(amp float64) float64 {
	return (r.Unit()*2.0 - 1.0) * amp
}

// skirMeshBuilder accumulates triangle mesh data for one PBR material slot.
type skirMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type skirBuilderSet struct {
	freshSnow       skirMeshBuilder
	larchTimber     skirMeshBuilder
	galvanizedSteel skirMeshBuilder
	darkIron        skirMeshBuilder
	stoneMasonry    skirMeshBuilder
	gondolaEnamel   skirMeshBuilder
	tintedGlass     skirMeshBuilder
	safetyYellow    skirMeshBuilder
	trailGreen      skirMeshBuilder
	trailBlue       skirMeshBuilder
	hearthEmissive  skirMeshBuilder
}

func skirAllBuilders(bs *skirBuilderSet) []*skirMeshBuilder {
	return []*skirMeshBuilder{
		&bs.freshSnow,
		&bs.larchTimber,
		&bs.galvanizedSteel,
		&bs.darkIron,
		&bs.stoneMasonry,
		&bs.gondolaEnamel,
		&bs.tintedGlass,
		&bs.safetyYellow,
		&bs.trailGreen,
		&bs.trailBlue,
		&bs.hearthEmissive,
	}
}

func skirVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func skirVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func skirVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func skirVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func skirVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func skirVecNorm(a [3]float64) [3]float64 {
	l := skirVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func skirRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func skirClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func skirToVec3(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func skirPerpBasis(dir [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := skirVecNorm(skirVecCross(up, dir))
	v := skirVecNorm(skirVecCross(dir, u))
	return u, v
}

func (b *skirMeshBuilder) AddTri(a, c, d [3]float64, uvA, uvC, uvD [2]float64) {
	cr := skirVecCross(skirVecSub(c, a), skirVecSub(d, a))
	if skirVecLen(cr) < 1e-12 {
		return
	}
	nv := skirToVec3(skirVecNorm(cr))
	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos, skirToVec3(a), skirToVec3(c), skirToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: float32(uvA[0]), Y: float32(uvA[1])},
		math3d.Vec2{X: float32(uvC[0]), Y: float32(uvC[1])},
		math3d.Vec2{X: float32(uvD[0]), Y: float32(uvD[1])},
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *skirMeshBuilder) AddQuad(a, c, d, e [3]float64, uScale, vScale float64) {
	uvA := [2]float64{0, 0}
	uvC := [2]float64{uScale, 0}
	uvD := [2]float64{uScale, vScale}
	uvE := [2]float64{0, vScale}
	b.AddTri(a, c, d, uvA, uvC, uvD)
	b.AddTri(a, d, e, uvA, uvD, uvE)
}

func (b *skirMeshBuilder) AddBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	corners := [8][3]float64{
		{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {-hx, hy, -hz},
		{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz},
	}
	for i := range corners {
		corners[i] = skirVecAdd(skirRotEuler(corners[i], rx, ry, rz), center)
	}
	// Front (+Z), Back (-Z), Right (+X), Left (-X), Top (+Y), Bottom (-Y)
	b.AddQuad(corners[4], corners[5], corners[6], corners[7], size[0], size[1])
	b.AddQuad(corners[1], corners[0], corners[3], corners[2], size[0], size[1])
	b.AddQuad(corners[5], corners[1], corners[2], corners[6], size[2], size[1])
	b.AddQuad(corners[0], corners[4], corners[7], corners[3], size[2], size[1])
	b.AddQuad(corners[7], corners[6], corners[2], corners[3], size[0], size[2])
	b.AddQuad(corners[0], corners[1], corners[5], corners[4], size[0], size[2])
}

func (b *skirMeshBuilder) AddCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := skirVecSub(p1, p0)
	length := skirVecLen(axis)
	if length < 1e-6 {
		return
	}
	dir := skirVecScale(axis, 1.0/length)
	u, v := skirPerpBasis(dir)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := skirVecAdd(skirVecScale(u, ca), skirVecScale(v, sa))
		ring0[i] = skirVecAdd(p0, skirVecScale(radial, r0))
		ring1[i] = skirVecAdd(p1, skirVecScale(radial, r1))
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		b.AddTri(ring0[i], ring0[j], ring1[j], [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length})
		b.AddTri(ring0[i], ring1[j], ring1[i], [2]float64{u0, 0}, [2]float64{u1, length}, [2]float64{u0, length})
	}
	if cap0 && r0 > 1e-6 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.AddTri(p0, ring0[j], ring0[i], [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		}
	}
	if cap1 && r1 > 1e-6 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.AddTri(p1, ring1[i], ring1[j], [2]float64{0.5, 0.5}, [2]float64{0, 1}, [2]float64{1, 1})
		}
	}
}

func (b *skirMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, rings, segs int) {
	if rings < 3 {
		rings = 3
	}
	if segs < 6 {
		segs = 6
	}
	pts := make([][][3]float64, rings+1)
	for r := 0; r <= rings; r++ {
		phi := math.Pi * float64(r) / float64(rings)
		sp, cp := math.Sin(phi), math.Cos(phi)
		pts[r] = make([][3]float64, segs)
		for s := 0; s < segs; s++ {
			th := 2.0 * math.Pi * float64(s) / float64(segs)
			pts[r][s] = [3]float64{
				center[0] + rx*sp*math.Cos(th),
				center[1] + ry*cp,
				center[2] + rz*sp*math.Sin(th),
			}
		}
	}
	for r := 0; r < rings; r++ {
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			if r < rings-1 {
				b.AddTri(pts[r][s], pts[r+1][sn], pts[r+1][s], [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
			if r > 0 {
				b.AddTri(pts[r][s], pts[r][sn], pts[r+1][sn], [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1})
			}
		}
	}
}

func (b *skirMeshBuilder) AddTorus(center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	dir := skirVecNorm(axis)
	u, v := skirPerpBasis(dir)

	grid := make([][][3]float64, majorSegs)
	for i := 0; i < majorSegs; i++ {
		th := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		ct, st := math.Cos(th), math.Sin(th)
		rad := skirVecAdd(skirVecScale(u, ct), skirVecScale(v, st))
		ringCenter := skirVecAdd(center, skirVecScale(rad, majorR))
		grid[i] = make([][3]float64, minorSegs)
		for j := 0; j < minorSegs; j++ {
			ph := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			cp, sp := math.Cos(ph), math.Sin(ph)
			offset := skirVecAdd(skirVecScale(rad, minorR*cp), skirVecScale(dir, minorR*sp))
			grid[i][j] = skirVecAdd(ringCenter, offset)
		}
	}

	for i := 0; i < majorSegs; i++ {
		in := (i + 1) % majorSegs
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			jn := (j + 1) % minorSegs
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)
			b.AddTri(grid[i][j], grid[in][j], grid[in][jn], [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1})
			b.AddTri(grid[i][j], grid[in][jn], grid[i][jn], [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
		}
	}
}

// addArrowBlade emits a pointed directional sign blade extending along +X from x=0 to x=length,
// centered in Y and Z, then rotated by yaw around Y and translated to origin.
func (b *skirMeshBuilder) addArrowBlade(origin [3]float64, length, height, thickness, yaw float64) {
	tipLen := min(length*0.26, height*0.75)
	bodyLen := length - tipLen
	hy := height * 0.5
	hz := thickness * 0.5

	// 5-vertex 2D arrow profile in XY plane (CCW when viewed from +Z).
	pts2D := [5][2]float64{
		{0, -hy},
		{bodyLen, -hy},
		{length, 0},
		{bodyLen, hy},
		{0, hy},
	}

	xf := func(x, y, z float64) [3]float64 {
		p := skirRotEuler([3]float64{x, y, z}, 0, yaw, 0)
		return skirVecAdd(origin, p)
	}

	var front, back [5][3]float64
	for i := 0; i < 5; i++ {
		front[i] = xf(pts2D[i][0], pts2D[i][1], hz)
		back[i] = xf(pts2D[i][0], pts2D[i][1], -hz)
	}

	// Front face (+Z)
	b.AddTri(front[0], front[1], front[3], [2]float64{0, 0}, [2]float64{bodyLen, 0}, [2]float64{bodyLen, height})
	b.AddTri(front[0], front[3], front[4], [2]float64{0, 0}, [2]float64{bodyLen, height}, [2]float64{0, height})
	b.AddTri(front[1], front[2], front[3], [2]float64{bodyLen, 0}, [2]float64{length, hy}, [2]float64{bodyLen, height})

	// Back face (-Z)
	b.AddTri(back[0], back[3], back[1], [2]float64{0, 0}, [2]float64{bodyLen, height}, [2]float64{bodyLen, 0})
	b.AddTri(back[0], back[4], back[3], [2]float64{0, 0}, [2]float64{0, height}, [2]float64{bodyLen, height})
	b.AddTri(back[1], back[3], back[2], [2]float64{bodyLen, 0}, [2]float64{bodyLen, height}, [2]float64{length, hy})

	// Perimeter edges
	for i := 0; i < 5; i++ {
		j := (i + 1) % 5
		edgeLen := math.Hypot(pts2D[j][0]-pts2D[i][0], pts2D[j][1]-pts2D[i][1])
		b.AddQuad(back[i], back[j], front[j], front[i], edgeLen, thickness)
	}
}

func (b *skirMeshBuilder) InternalAppendTransformed(src *skirMeshBuilder, ox, oy, oz, scale, rotY float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	base := uint32(len(b.Pos))
	cy, sy := math.Cos(rotY), math.Sin(rotY)
	for i := range src.Pos {
		px := float64(src.Pos[i].X) * scale
		py := float64(src.Pos[i].Y) * scale
		pz := float64(src.Pos[i].Z) * scale
		rx := px*cy + pz*sy + ox
		ry := py + oy
		rz := -px*sy + pz*cy + oz
		b.Pos = append(b.Pos, math3d.Vec3{X: float32(rx), Y: float32(ry), Z: float32(rz)})

		nx := float64(src.Nrm[i].X)
		ny := float64(src.Nrm[i].Y)
		nz := float64(src.Nrm[i].Z)
		rnx := nx*cy + nz*sy
		rnz := -nx*sy + nz*cy
		nl := math.Sqrt(rnx*rnx + ny*ny + rnz*rnz)
		if nl > 1e-9 {
			b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(rnx / nl), Y: float32(ny / nl), Z: float32(rnz / nl)})
		} else {
			b.Nrm = append(b.Nrm, math3d.Vec3{X: 0, Y: 1, Z: 0})
		}
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func skirMergeSet(dst, src *skirBuilderSet, ox, oy, oz, scale, rotY float64) {
	dstBuilders := skirAllBuilders(dst)
	srcBuilders := skirAllBuilders(src)
	for i := range dstBuilders {
		dstBuilders[i].InternalAppendTransformed(srcBuilders[i], ox, oy, oz, scale, rotY)
	}
}

func (b *skirMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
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
		} else {
			b.Nrm[i] = math3d.Vec3{X: 0, Y: 1, Z: 0}
		}
	}
}

func skirGroundAndScale(bs *skirBuilderSet, targetW, targetD, targetH float64, def skirDefaults) {
	builders := skirAllBuilders(bs)
	minY := math.Inf(1)
	for _, b := range builders {
		for _, p := range b.Pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return
	}
	sx := targetW / def.Width
	sy := targetH / def.Height
	sz := targetD / def.Depth
	dy := -minY * sy
	for _, b := range builders {
		b.ScaleShift(sx, sy, sz, dy)
	}
}

// --- Preset 1: lift-tower ---
func skirBuildLiftTower(bs *skirBuilderSet, rng *skirRNG) {
	// Concrete stepped footing with snow collar.
	bs.stoneMasonry.AddBox([3]float64{0, 0.32, 0}, [3]float64{1.45, 0.64, 1.45}, 0, 0, 0)
	bs.stoneMasonry.AddBox([3]float64{0, 0.74, 0}, [3]float64{1.05, 0.24, 1.05}, 0, 0, 0)
	bs.freshSnow.AddSphere([3]float64{0, 0.14, 0}, 1.05, 0.24, 1.05, 5, 12)

	// Anchor base flange & bolts.
	bs.darkIron.AddCylinderBetween([3]float64{0, 0.86, 0}, [3]float64{0, 0.94, 0}, 0.44, 0.44, 12, true, true)
	for i := 0; i < 8; i++ {
		ang := 2.0 * math.Pi * float64(i) / 8.0
		bx, bz := 0.36*math.Cos(ang), 0.36*math.Sin(ang)
		bs.darkIron.AddCylinderBetween([3]float64{bx, 0.86, bz}, [3]float64{bx, 1.00, bz}, 0.025, 0.025, 6, false, true)
	}

	// Main tapered galvanized tubular steel pylon mast.
	mastTopY := 6.75
	bs.galvanizedSteel.AddCylinderBetween([3]float64{0, 0.92, 0}, [3]float64{0, mastTopY, 0}, 0.30, 0.20, 14, false, true)
	// Mast splice collar rings.
	for _, cy := range []float64{2.75, 4.65} {
		r := 0.30 - (0.10 * (cy - 0.92) / (mastTopY - 0.92)) + 0.03
		bs.galvanizedSteel.AddCylinderBetween([3]float64{0, cy - 0.05, 0}, [3]float64{0, cy + 0.05, 0}, r, r, 14, true, true)
	}

	// Side climbing ladder (+Z face) with safety cage hoops.
	ladZ := 0.36
	bs.galvanizedSteel.AddCylinderBetween([3]float64{-0.18, 0.86, ladZ}, [3]float64{-0.18, 6.25, ladZ}, 0.022, 0.022, 6, true, true)
	bs.galvanizedSteel.AddCylinderBetween([3]float64{0.18, 0.86, ladZ}, [3]float64{0.18, 6.25, ladZ}, 0.022, 0.022, 6, true, true)
	for y := 1.15; y <= 6.10; y += 0.32 {
		bs.galvanizedSteel.AddCylinderBetween([3]float64{-0.18, y, ladZ}, [3]float64{0.18, y, ladZ}, 0.015, 0.015, 6, false, false)
	}
	for _, cy := range []float64{2.8, 3.8, 4.8, 5.8} {
		bs.darkIron.AddTorus([3]float64{0, cy, ladZ + 0.24}, [3]float64{0, 1, 0}, 0.26, 0.016, 12, 6)
	}

	// Upper service maintenance catwalk & guardrails.
	walkY := 5.95
	bs.galvanizedSteel.AddBox([3]float64{0, walkY, 0.62}, [3]float64{1.65, 0.07, 0.72}, 0, 0, 0)
	for _, px := range []float64{-0.78, 0.78} {
		bs.galvanizedSteel.AddCylinderBetween([3]float64{px, walkY, 0.94}, [3]float64{px, walkY + 0.88, 0.94}, 0.022, 0.022, 6, true, true)
		bs.galvanizedSteel.AddCylinderBetween([3]float64{px, walkY, 0.30}, [3]float64{px, walkY + 0.88, 0.30}, 0.022, 0.022, 6, true, true)
		bs.galvanizedSteel.AddCylinderBetween([3]float64{px, walkY + 0.86, 0.30}, [3]float64{px, walkY + 0.86, 0.94}, 0.02, 0.02, 6, false, false)
	}
	bs.galvanizedSteel.AddCylinderBetween([3]float64{-0.78, walkY + 0.86, 0.94}, [3]float64{0.78, walkY + 0.86, 0.94}, 0.022, 0.022, 6, false, false)
	bs.galvanizedSteel.AddCylinderBetween([3]float64{-0.78, walkY + 0.45, 0.94}, [3]float64{0.78, walkY + 0.45, 0.94}, 0.018, 0.018, 6, false, false)

	// Angled cross-arm T-bar yoke & diagonal knee braces.
	armY := 6.65
	armHalfSpan := 1.95
	tilt := 0.06 + rng.Signed(0.02)
	bs.galvanizedSteel.AddBox([3]float64{0, armY, 0}, [3]float64{armHalfSpan * 2.0, 0.24, 0.26}, 0, 0, tilt)
	bs.freshSnow.AddBox([3]float64{0, armY + 0.15, 0}, [3]float64{armHalfSpan * 1.85, 0.08, 0.22}, 0, 0, tilt)
	for _, side := range []float64{-1, 1} {
		endX := side * armHalfSpan
		endY := armY + side*armHalfSpan*math.Tan(tilt)
		bs.galvanizedSteel.AddCylinderBetween([3]float64{side * 0.18, 5.55, 0}, [3]float64{side * 1.25, armY - 0.08 + side*1.25*math.Tan(tilt), 0}, 0.055, 0.055, 8, true, true)
		// Safety yellow end-cap bumper.
		bs.safetyYellow.AddBox([3]float64{endX, endY, 0}, [3]float64{0.16, 0.28, 0.30}, 0, 0, tilt)

		// Sheave wheel battery: rocker beam + 4 grooved wheels + haul cable stub.
		rockY := endY - 0.34
		bs.galvanizedSteel.AddBox([3]float64{endX, rockY + 0.12, 0}, [3]float64{0.14, 0.16, 1.85}, 0, 0, 0)
		bs.galvanizedSteel.AddCylinderBetween([3]float64{endX, endY - 0.08, 0}, [3]float64{endX, rockY + 0.16, 0}, 0.055, 0.055, 8, false, false)
		for _, wz := range []float64{-0.75, -0.25, 0.25, 0.75} {
			bs.darkIron.AddCylinderBetween([3]float64{endX - 0.045, rockY, wz}, [3]float64{endX + 0.045, rockY, wz}, 0.18, 0.18, 12, true, true)
			bs.galvanizedSteel.AddCylinderBetween([3]float64{endX - 0.065, rockY, wz}, [3]float64{endX + 0.065, rockY, wz}, 0.06, 0.06, 8, true, true)
		}
		// Haul cable resting across the sheave wheels.
		bs.darkIron.AddCylinderBetween([3]float64{endX, rockY - 0.19, -1.25}, [3]float64{endX, rockY - 0.19, 1.25}, 0.022, 0.022, 6, true, true)
	}

	// Mast top cap, anemometer stub, and alpine floodlight beacon.
	bs.galvanizedSteel.AddCylinderBetween([3]float64{0, mastTopY, 0}, [3]float64{0, mastTopY + 0.55, 0}, 0.05, 0.035, 8, true, true)
	bs.darkIron.AddBox([3]float64{0, mastTopY + 0.62, 0.12}, [3]float64{0.34, 0.18, 0.24}, 0.25, 0, 0)
	bs.hearthEmissive.AddBox([3]float64{0, mastTopY + 0.61, 0.24}, [3]float64{0.28, 0.12, 0.04}, 0.25, 0, 0)
}

// --- Preset 2: gondola-cabin ---
func skirBuildGondolaCabin(bs *skirBuilderSet, rng *skirRNG) {
	// Ground snow pad & dark rubber bumper skids (y = 0).
	bs.freshSnow.AddBox([3]float64{0, 0.04, 0}, [3]float64{2.15, 0.08, 2.35}, 0, 0, 0)
	for _, sx := range []float64{-0.68, 0.68} {
		bs.darkIron.AddBox([3]float64{sx, 0.12, 0}, [3]float64{0.16, 0.10, 1.75}, 0, 0, 0)
	}

	// Lower cabin enameled hull & protective bumper band.
	hullY := 0.56
	bs.gondolaEnamel.AddBox([3]float64{0, hullY, 0}, [3]float64{1.82, 0.78, 2.02}, 0, 0, 0)
	bs.darkIron.AddBox([3]float64{0, 0.26, 0}, [3]float64{1.90, 0.12, 2.10}, 0, 0, 0)
	// Safety stripe accent along waistline.
	bs.safetyYellow.AddBox([3]float64{0, 0.92, 0}, [3]float64{1.86, 0.08, 2.06}, 0, 0, 0)

	// Interior floor & opposing alpine timber benches.
	bs.darkIron.AddBox([3]float64{0, 0.24, 0}, [3]float64{1.66, 0.06, 1.86}, 0, 0, 0)
	for _, sz := range []float64{-0.66, 0.66} {
		bs.larchTimber.AddBox([3]float64{0, 0.64, sz}, [3]float64{1.48, 0.07, 0.36}, 0, 0, 0)
		bs.larchTimber.AddBox([3]float64{0, 0.88, sz * 1.18}, [3]float64{1.48, 0.26, 0.06}, 0, 0, 0)
	}

	// Panoramic tinted windows (recessed slightly inside corner mullions).
	winY := 1.44
	bs.tintedGlass.AddBox([3]float64{0, winY, 0}, [3]float64{1.74, 0.92, 1.94}, 0, 0, 0)
	// 4 chamfered corner mullions + door vertical frame bars.
	for _, sx := range []float64{-0.88, 0.88} {
		for _, sz := range []float64{-0.98, 0.98} {
			bs.galvanizedSteel.AddCylinderBetween([3]float64{sx, 0.22, sz}, [3]float64{sx, 1.96, sz}, 0.065, 0.055, 8, true, true)
		}
		// Side door center seam bar.
		bs.darkIron.AddBox([3]float64{sx, winY, 0}, [3]float64{0.05, 0.94, 0.06}, 0, 0, 0)
	}

	// Rounded/stepped roof dome + snow dusting + overhead cabin interior/exterior light.
	bs.gondolaEnamel.AddBox([3]float64{0, 2.02, 0}, [3]float64{1.84, 0.24, 2.04}, 0, 0, 0)
	bs.gondolaEnamel.AddBox([3]float64{0, 2.18, 0}, [3]float64{1.56, 0.14, 1.74}, 0, 0, 0)
	bs.freshSnow.AddBox([3]float64{0, 2.28, 0}, [3]float64{1.42, 0.09, 1.58}, 0, 0, 0)
	bs.hearthEmissive.AddBox([3]float64{0, 1.92, 0.98}, [3]float64{0.42, 0.08, 0.05}, 0, 0, 0)

	// Curved tubular steel roof hanger arm sweeping up to cable grip clamp.
	bs.galvanizedSteel.AddCylinderBetween([3]float64{0, 2.22, 0}, [3]float64{0, 2.66, -0.18}, 0.065, 0.055, 10, true, true)
	bs.galvanizedSteel.AddCylinderBetween([3]float64{0, 2.66, -0.18}, [3]float64{0, 3.16, 0.0}, 0.055, 0.05, 10, true, true)
	bs.safetyYellow.AddBox([3]float64{0, 3.18, 0}, [3]float64{0.26, 0.22, 0.42}, 0, 0, 0)
	bs.darkIron.AddCylinderBetween([3]float64{0, 3.28, -0.42}, [3]float64{0, 3.28, 0.42}, 0.025, 0.025, 8, true, true)

	// Exterior twin ski holsters on +X and -X sides with skis tucked inside.
	lean := 0.04 + rng.Signed(0.02)
	for _, side := range []float64{-1, 1} {
		hx := side * 0.98
		bs.galvanizedSteel.AddBox([3]float64{hx, 0.62, -0.34}, [3]float64{0.14, 0.56, 0.26}, 0, 0, 0)
		bs.galvanizedSteel.AddBox([3]float64{hx, 0.62, 0.34}, [3]float64{0.14, 0.56, 0.26}, 0, 0, 0)
		bs.darkIron.AddBox([3]float64{hx + side*0.06, 0.84, 0}, [3]float64{0.04, 0.06, 0.92}, 0, 0, 0)
		// Pair of skis standing in the holster.
		skiMat := &bs.trailBlue
		if side > 0 {
			skiMat = &bs.safetyYellow
		}
		skiMat.AddBox([3]float64{hx + side*0.02, 1.15, -0.34}, [3]float64{0.025, 1.48, 0.10}, lean, 0, 0)
		skiMat.AddBox([3]float64{hx + side*0.02, 1.15, 0.34}, [3]float64{0.025, 1.48, 0.10}, -lean, 0, 0)
	}
}

// --- Preset 3: ski-rack ---
func skirBuildSkiRack(bs *skirBuilderSet, rng *skirRNG) {
	// Snow base mounds under A-frame timber runners.
	bs.freshSnow.AddBox([3]float64{0, 0.05, 0}, [3]float64{2.75, 0.10, 1.22}, 0, 0, 0)

	// Timber A-frame end legs, base skids, and top ridge beam.
	for _, ex := range []float64{-1.22, 1.22} {
		bs.larchTimber.AddBox([3]float64{ex, 0.14, 0}, [3]float64{0.12, 0.12, 1.10}, 0, 0, 0)
		bs.larchTimber.AddCylinderBetween([3]float64{ex, 0.16, -0.46}, [3]float64{ex, 1.66, 0}, 0.06, 0.055, 8, true, true)
		bs.larchTimber.AddCylinderBetween([3]float64{ex, 0.16, 0.46}, [3]float64{ex, 1.66, 0}, 0.06, 0.055, 8, true, true)
		// Mid horizontal tie brace & iron gusset.
		bs.larchTimber.AddBox([3]float64{ex, 0.86, 0}, [3]float64{0.10, 0.09, 0.62}, 0, 0, 0)
		bs.darkIron.AddBox([3]float64{ex, 1.56, 0}, [3]float64{0.14, 0.16, 0.18}, 0, 0, 0)
	}

	// Horizontal slotted divider bars & pitched snow-dusted timber header roof.
	bs.galvanizedSteel.AddCylinderBetween([3]float64{-1.22, 1.08, -0.22}, [3]float64{1.22, 1.08, -0.22}, 0.028, 0.028, 8, true, true)
	bs.galvanizedSteel.AddCylinderBetween([3]float64{-1.22, 1.08, 0.22}, [3]float64{1.22, 1.08, 0.22}, 0.028, 0.028, 8, true, true)
	bs.larchTimber.AddBox([3]float64{0, 1.68, -0.14}, [3]float64{2.72, 0.07, 0.36}, 0.36, 0, 0)
	bs.larchTimber.AddBox([3]float64{0, 1.68, 0.14}, [3]float64{2.72, 0.07, 0.36}, -0.36, 0, 0)
	bs.freshSnow.AddBox([3]float64{0, 1.75, -0.14}, [3]float64{2.66, 0.06, 0.32}, 0.36, 0, 0)
	bs.freshSnow.AddBox([3]float64{0, 1.75, 0.14}, [3]float64{2.66, 0.06, 0.32}, -0.36, 0, 0)

	// Stocked twin-tip skis on front side (+Z) in varied colors with bindings.
	skiSlots := []*skirMeshBuilder{&bs.gondolaEnamel, &bs.trailBlue, &bs.safetyYellow, &bs.trailGreen, &bs.gondolaEnamel}
	for i, mat := range skiSlots {
		x := -0.92 + float64(i)*0.46
		tilt := -0.16 + rng.Signed(0.03)
		h := 1.48 + rng.Signed(0.08)
		for _, dx := range []float64{-0.06, 0.06} {
			mat.AddBox([3]float64{x + dx, 0.10 + h*0.5, 0.30}, [3]float64{0.095, h, 0.022}, tilt, 0, 0)
			// Curved twin-tip nose & binding block.
			mat.AddBox([3]float64{x + dx, 0.10 + h - 0.02, 0.30 - h*0.08 + 0.04}, [3]float64{0.09, 0.14, 0.022}, tilt+0.42, 0, 0)
			bs.darkIron.AddBox([3]float64{x + dx, 0.10 + h*0.46, 0.33}, [3]float64{0.07, 0.18, 0.05}, tilt, 0, 0)
		}
		// Companion ski poles tucked beside every other pair.
		if i%2 == 0 {
			bs.galvanizedSteel.AddCylinderBetween([3]float64{x + 0.16, 0.10, 0.38}, [3]float64{x + 0.14, 1.24, 0.22}, 0.012, 0.010, 6, true, true)
			bs.darkIron.AddCylinderBetween([3]float64{x + 0.16, 0.18, 0.37}, [3]float64{x + 0.16, 0.20, 0.37}, 0.045, 0.045, 8, true, true)
			bs.darkIron.AddCylinderBetween([3]float64{x + 0.14, 1.12, 0.24}, [3]float64{x + 0.14, 1.26, 0.22}, 0.022, 0.022, 6, true, true)
		}
	}

	// Stocked snowboards on back side (-Z) with dual bindings.
	boardSlots := []*skirMeshBuilder{&bs.trailGreen, &bs.safetyYellow, &bs.trailBlue}
	for i, mat := range boardSlots {
		x := -0.72 + float64(i)*0.72
		tilt := 0.17 + rng.Signed(0.03)
		mat.AddBox([3]float64{x, 0.84, -0.32}, [3]float64{0.27, 1.44, 0.026}, tilt, 0, 0)
		bs.darkIron.AddBox([3]float64{x, 0.64, -0.35}, [3]float64{0.20, 0.14, 0.07}, tilt, 0.22, 0)
		bs.darkIron.AddBox([3]float64{x, 1.02, -0.29}, [3]float64{0.20, 0.14, 0.07}, tilt, -0.18, 0)
	}
}

// --- Preset 4: chalet-hearth ---
func skirBuildChaletHearth(bs *skirBuilderSet, rng *skirRNG) {
	// Raised stone hearth apron & firebox base (y = 0).
	bs.stoneMasonry.AddBox([3]float64{0, 0.14, 0.12}, [3]float64{2.48, 0.28, 1.38}, 0, 0, 0)
	// Stone piers flanking the firebox opening.
	bs.stoneMasonry.AddBox([3]float64{-0.76, 0.88, -0.08}, [3]float64{0.68, 1.24, 0.96}, 0, 0, 0)
	bs.stoneMasonry.AddBox([3]float64{0.76, 0.88, -0.08}, [3]float64{0.68, 1.24, 0.96}, 0, 0, 0)
	// Rear fireback wall & lintel stone above firebox.
	bs.stoneMasonry.AddBox([3]float64{0, 0.88, -0.44}, [3]float64{0.92, 1.24, 0.24}, 0, 0, 0)
	bs.stoneMasonry.AddBox([3]float64{0, 1.44, -0.08}, [3]float64{2.20, 0.28, 0.96}, 0, 0, 0)
	// Tapered alpine chimney breast rising to top.
	bs.stoneMasonry.AddBox([3]float64{0, 2.38, -0.14}, [3]float64{1.68, 1.62, 0.82}, 0, 0, 0)
	bs.stoneMasonry.AddBox([3]float64{0, 3.12, -0.14}, [3]float64{1.80, 0.14, 0.90}, 0, 0, 0)

	// Cast-iron firebox grate, crossed logs, and glowing embers.
	bs.darkIron.AddBox([3]float64{0, 0.34, -0.04}, [3]float64{0.74, 0.06, 0.48}, 0, 0, 0)
	for _, lx := range []float64{-0.28, 0, 0.28} {
		bs.darkIron.AddBox([3]float64{lx, 0.42, 0.16}, [3]float64{0.04, 0.18, 0.04}, 0, 0, 0)
	}
	// Glowing ember bed + flame tongues.
	bs.hearthEmissive.AddSphere([3]float64{0, 0.44, -0.04}, 0.28, 0.12, 0.20, 5, 10)
	bs.hearthEmissive.AddSphere([3]float64{-0.10, 0.58, -0.02}, 0.11, 0.20, 0.10, 5, 8)
	bs.hearthEmissive.AddSphere([3]float64{0.09, 0.62, -0.05}, 0.10, 0.24, 0.10, 5, 8)
	// Crossed firewood logs over embers.
	bs.larchTimber.AddCylinderBetween([3]float64{-0.32, 0.40, 0.06}, [3]float64{0.28, 0.50, -0.12}, 0.055, 0.05, 8, true, true)
	bs.larchTimber.AddCylinderBetween([3]float64{0.30, 0.40, 0.08}, [3]float64{-0.26, 0.52, -0.10}, 0.055, 0.05, 8, true, true)

	// Heavy hand-hewn timber mantel beam & corbel brackets.
	bs.larchTimber.AddBox([3]float64{0, 1.62, 0.08}, [3]float64{2.46, 0.18, 0.42}, 0, 0, 0)
	for _, cx := range []float64{-0.78, 0.78} {
		bs.larchTimber.AddBox([3]float64{cx, 1.44, 0.22}, [3]float64{0.18, 0.24, 0.22}, 0, 0, 0)
		bs.darkIron.AddBox([3]float64{cx, 1.62, 0.29}, [3]float64{0.08, 0.20, 0.03}, 0, 0, 0)
	}

	// Side stacked firewood hoop & split logs (+X side).
	rackX := 1.02
	bs.darkIron.AddTorus([3]float64{rackX, 0.52, 0.46}, [3]float64{0, 0, 1}, 0.26, 0.018, 14, 6)
	for row := 0; row < 3; row++ {
		cnt := 3 - row%2
		for k := 0; k < cnt; k++ {
			lx := rackX + (float64(k)-0.5*float64(cnt-1))*0.13 + rng.Signed(0.01)
			ly := 0.34 + float64(row)*0.11
			bs.larchTimber.AddCylinderBetween([3]float64{lx, ly, 0.24}, [3]float64{lx, ly, 0.68}, 0.05, 0.048, 7, true, true)
		}
	}

	// Mounted crossed vintage skis & warm sconce on chimney breast above mantel.
	bs.gondolaEnamel.AddBox([3]float64{0, 2.38, 0.31}, [3]float64{1.42, 0.10, 0.03}, 0, 0, 0.42)
	bs.safetyYellow.AddBox([3]float64{0, 2.38, 0.34}, [3]float64{1.42, 0.10, 0.03}, 0, 0, -0.42)
	bs.darkIron.AddBox([3]float64{0, 2.38, 0.36}, [3]float64{0.14, 0.14, 0.05}, 0, 0, 0)
	// Pair of warm chalet lanterns on mantel ends.
	for _, lx := range []float64{-0.96, 0.96} {
		bs.darkIron.AddCylinderBetween([3]float64{lx, 1.71, 0.16}, [3]float64{lx, 1.98, 0.16}, 0.08, 0.07, 8, true, true)
		bs.hearthEmissive.AddSphere([3]float64{lx, 1.84, 0.16}, 0.055, 0.08, 0.055, 5, 8)
	}
}

// --- Preset 5: snow-cannon ---
func skirBuildSnowCannon(bs *skirBuilderSet, rng *skirRNG) {
	// Three pneumatic tires (2 rear + 1 front steerable) resting flush on y = 0.
	wheelR := 0.26
	wheels := [][3]float64{
		{-0.68, wheelR, -0.52},
		{0.68, wheelR, -0.52},
		{0.0, wheelR, 0.72},
	}
	for _, w := range wheels {
		bs.darkIron.AddTorus(w, [3]float64{1, 0, 0}, wheelR-0.08, 0.08, 14, 8)
		bs.safetyYellow.AddCylinderBetween([3]float64{w[0] - 0.06, w[1], w[2]}, [3]float64{w[0] + 0.06, w[1], w[2]}, 0.11, 0.11, 10, true, true)
	}

	// Tubular steel tripod chassis & outrigger jack legs.
	axleY := wheelR
	bs.galvanizedSteel.AddCylinderBetween([3]float64{-0.68, axleY, -0.52}, [3]float64{0.68, axleY, -0.52}, 0.045, 0.045, 8, true, true)
	bs.galvanizedSteel.AddCylinderBetween([3]float64{-0.56, axleY, -0.52}, [3]float64{0, axleY + 0.16, 0.72}, 0.042, 0.042, 8, true, true)
	bs.galvanizedSteel.AddCylinderBetween([3]float64{0.56, axleY, -0.52}, [3]float64{0, axleY + 0.16, 0.72}, 0.042, 0.042, 8, true, true)
	bs.galvanizedSteel.AddCylinderBetween([3]float64{0, axleY, 0.72}, [3]float64{0, axleY + 0.26, 0.72}, 0.04, 0.04, 8, true, true)
	// Central turntable deck & elevation yoke.
	bs.galvanizedSteel.AddCylinderBetween([3]float64{0, axleY + 0.12, -0.12}, [3]float64{0, axleY + 0.42, -0.12}, 0.24, 0.22, 12, true, true)
	for _, sx := range []float64{-0.46, 0.46} {
		bs.galvanizedSteel.AddCylinderBetween([3]float64{sx * 0.45, axleY + 0.36, -0.12}, [3]float64{sx, 1.24, -0.06}, 0.042, 0.038, 8, true, true)
	}

	// Tilted yellow-and-steel snowmaking fan turbine barrel.
	elev := 0.34 + rng.Signed(0.05)
	cE, sE := math.Cos(elev), math.Sin(elev)
	barrelOrigin := [3]float64{0, 1.28, -0.06}
	pRear := [3]float64{0, barrelOrigin[1] - 0.68*sE, barrelOrigin[2] - 0.68*cE}
	pMid := [3]float64{0, barrelOrigin[1] + 0.18*sE, barrelOrigin[2] + 0.18*cE}
	pFront := [3]float64{0, barrelOrigin[1] + 0.96*sE, barrelOrigin[2] + 0.96*cE}
	dir := skirVecNorm(skirVecSub(pFront, pRear))

	// Outer yellow fan cowling & tapered nozzle cone.
	bs.safetyYellow.AddCylinderBetween(pRear, pMid, 0.44, 0.42, 16, true, false)
	bs.safetyYellow.AddCylinderBetween(pMid, pFront, 0.42, 0.34, 16, false, true)
	// Rear intake grille ring & fan hub.
	bs.galvanizedSteel.AddTorus(pRear, dir, 0.40, 0.035, 16, 6)
	bs.darkIron.AddCylinderBetween(skirVecAdd(pRear, skirVecScale(dir, -0.06)), skirVecAdd(pRear, skirVecScale(dir, 0.18)), 0.14, 0.12, 10, true, true)

	// Front stainless-steel nozzle ring studded with nucleator jets.
	bs.galvanizedSteel.AddTorus(pFront, dir, 0.35, 0.032, 16, 8)
	uB, vB := skirPerpBasis(dir)
	for i := 0; i < 12; i++ {
		ang := 2.0 * math.Pi * float64(i) / 12.0
		rad := skirVecAdd(skirVecScale(uB, math.Cos(ang)), skirVecScale(vB, math.Sin(ang)))
		n0 := skirVecAdd(pFront, skirVecScale(rad, 0.35))
		n1 := skirVecAdd(n0, skirVecScale(dir, 0.09))
		bs.darkIron.AddCylinderBetween(n0, n1, 0.016, 0.010, 6, true, true)
	}

	// Overhead work floodlight mounted atop the barrel.
	lampPos := [3]float64{0, pMid[1] + 0.54, pMid[2] + 0.12}
	bs.galvanizedSteel.AddCylinderBetween([3]float64{0, pMid[1] + 0.38, pMid[2]}, lampPos, 0.025, 0.025, 6, false, false)
	bs.darkIron.AddBox(lampPos, [3]float64{0.24, 0.14, 0.16}, -elev*0.5, 0, 0)
	bs.hearthEmissive.AddBox([3]float64{0, lampPos[1], lampPos[2] + 0.09}, [3]float64{0.19, 0.10, 0.03}, -elev*0.5, 0, 0)

	// Side-mounted weatherproof electrical control box & beacon.
	bs.galvanizedSteel.AddBox([3]float64{-0.54, 0.78, -0.34}, [3]float64{0.34, 0.44, 0.28}, 0, 0, 0)
	bs.safetyYellow.AddBox([3]float64{-0.54, 0.78, -0.19}, [3]float64{0.28, 0.36, 0.03}, 0, 0, 0)
	bs.hearthEmissive.AddCylinderBetween([3]float64{-0.54, 1.00, -0.34}, [3]float64{-0.54, 1.12, -0.34}, 0.035, 0.03, 8, false, true)
	bs.freshSnow.AddSphere([3]float64{0.46, 0.10, -0.52}, 0.36, 0.10, 0.32, 4, 8)
}

// --- Preset 6: trail-signpost ---
func skirBuildTrailSignpost(bs *skirBuilderSet, rng *skirRNG) {
	// Packed snowdrift mound & stone base collar (y = 0).
	bs.freshSnow.AddSphere([3]float64{0, 0.16, 0}, 0.62, 0.22, 0.62, 5, 12)
	bs.stoneMasonry.AddCylinderBetween([3]float64{0, 0.0, 0}, [3]float64{0, 0.34, 0}, 0.28, 0.24, 8, true, true)

	// Sturdy chamfered timber post + pitched snow-dusted finial cap.
	bs.larchTimber.AddCylinderBetween([3]float64{0, 0.32, 0}, [3]float64{0, 2.66, 0}, 0.11, 0.095, 8, true, true)
	bs.larchTimber.AddBox([3]float64{0, 2.72, 0}, [3]float64{0.28, 0.10, 0.28}, 0, 0, 0)
	bs.freshSnow.AddBox([3]float64{0, 2.80, 0}, [3]float64{0.24, 0.08, 0.24}, 0, 0, 0)

	// Solar trail marker beacon near top of post.
	bs.darkIron.AddBox([3]float64{0, 2.54, 0.11}, [3]float64{0.10, 0.14, 0.08}, 0, 0, 0)
	bs.hearthEmissive.AddBox([3]float64{0, 2.54, 0.16}, [3]float64{0.07, 0.09, 0.025}, 0, 0, 0)

	// 4 color-coded directional difficulty trail blades (green, blue, black diamond, lodge yellow).
	type bladeSpec struct {
		y   float64
		yaw float64
		len float64
		mat *skirMeshBuilder
		bad *skirMeshBuilder
	}
	blades := []bladeSpec{
		{y: 2.26, yaw: 0.22 + rng.Signed(0.12), len: 0.86, mat: &bs.trailGreen, bad: &bs.freshSnow},
		{y: 1.94, yaw: -2.45 + rng.Signed(0.12), len: 0.90, mat: &bs.trailBlue, bad: &bs.freshSnow},
		{y: 1.62, yaw: -0.62 + rng.Signed(0.12), len: 0.88, mat: &bs.darkIron, bad: &bs.safetyYellow},
		{y: 1.30, yaw: 2.35 + rng.Signed(0.12), len: 0.80, mat: &bs.safetyYellow, bad: &bs.darkIron},
	}
	for _, bl := range blades {
		bl.mat.addArrowBlade([3]float64{0, bl.y, 0}, bl.len, 0.21, 0.036, bl.yaw)
		// Mounting iron collar ring around post.
		bs.darkIron.AddCylinderBetween([3]float64{0, bl.y - 0.04, 0}, [3]float64{0, bl.y + 0.04, 0}, 0.115, 0.115, 8, true, true)
		// Difficulty badge emblem on front & back of blade.
		for _, side := range []float64{-1, 1} {
			off := skirRotEuler([3]float64{bl.len * 0.34, 0, side * 0.022}, 0, bl.yaw, 0)
			bl.bad.AddBox(skirVecAdd([3]float64{0, bl.y, 0}, off), [3]float64{0.10, 0.10, 0.012}, 0, bl.yaw, math.Pi*0.25)
		}
		// Light snow dusting along top edge of each blade.
		snowOff := skirRotEuler([3]float64{bl.len * 0.38, 0.12, 0}, 0, bl.yaw, 0)
		bs.freshSnow.AddBox(skirVecAdd([3]float64{0, bl.y, 0}, snowOff), [3]float64{bl.len * 0.65, 0.035, 0.034}, 0, bl.yaw, 0)
	}
}

// --- Preset 7: timber-deck ---
func skirBuildTimberDeck(bs *skirBuilderSet, rng *skirRNG) {
	deckW, deckD := 4.40, 3.00
	deckY := 0.56

	// Concrete pier footings & snow banks (y = 0).
	for _, px := range []float64{-1.95, 0, 1.95} {
		for _, pz := range []float64{-1.28, 1.28} {
			bs.stoneMasonry.AddBox([3]float64{px, 0.24, pz}, [3]float64{0.32, 0.48, 0.32}, 0, 0, 0)
		}
	}
	bs.freshSnow.AddSphere([3]float64{-1.95, 0.12, 1.32}, 0.58, 0.16, 0.42, 4, 8)
	bs.freshSnow.AddSphere([3]float64{1.95, 0.12, 1.32}, 0.58, 0.16, 0.42, 4, 8)

	// Structural rim joists & planked alpine larch deck floor.
	bs.larchTimber.AddBox([3]float64{0, deckY - 0.08, -1.28}, [3]float64{deckW, 0.14, 0.14}, 0, 0, 0)
	bs.larchTimber.AddBox([3]float64{0, deckY - 0.08, 1.28}, [3]float64{deckW, 0.14, 0.14}, 0, 0, 0)
	plankCount := 14
	plankStep := deckD / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		pz := -deckD*0.5 + (float64(i)+0.5)*plankStep
		bs.larchTimber.AddBox([3]float64{0, deckY, pz}, [3]float64{deckW, 0.05, plankStep * 0.88}, 0, 0, 0)
	}

	// Front entry steps (+Z center) descending to y = 0.
	bs.larchTimber.AddBox([3]float64{0, 0.36, 1.66}, [3]float64{1.35, 0.07, 0.32}, 0, 0, 0)
	bs.larchTimber.AddBox([3]float64{0, 0.18, 1.94}, [3]float64{1.35, 0.07, 0.32}, 0, 0, 0)
	for _, sx := range []float64{-0.58, 0.58} {
		bs.larchTimber.AddBox([3]float64{sx, 0.24, 1.72}, [3]float64{0.10, 0.48, 0.68}, 0, 0, 0)
	}

	// Peeled-log perimeter railing posts, rails, and snowdrifts.
	railH := 0.96
	postXs := []float64{-2.10, -0.72, 0.72, 2.10}
	for _, px := range postXs {
		// Back railing posts (-Z)
		bs.larchTimber.AddCylinderBetween([3]float64{px, deckY, -1.42}, [3]float64{px, deckY + railH, -1.42}, 0.065, 0.06, 8, true, true)
		// Front railing posts (+Z, leaving center entry open)
		bs.larchTimber.AddCylinderBetween([3]float64{px, deckY, 1.42}, [3]float64{px, deckY + railH, 1.42}, 0.065, 0.06, 8, true, true)
		bs.darkIron.AddBox([3]float64{px, deckY + 0.06, 1.42}, [3]float64{0.15, 0.10, 0.15}, 0, 0, 0)
	}
	// Side mid posts.
	for _, sx := range []float64{-2.10, 2.10} {
		bs.larchTimber.AddCylinderBetween([3]float64{sx, deckY, 0}, [3]float64{sx, deckY + railH, 0}, 0.06, 0.058, 8, true, true)
		for _, rh := range []float64{0.46, railH - 0.04} {
			bs.larchTimber.AddCylinderBetween([3]float64{sx, deckY + rh, -1.42}, [3]float64{sx, deckY + rh, 1.42}, 0.048, 0.048, 8, false, false)
		}
		bs.freshSnow.AddBox([3]float64{sx, deckY + railH + 0.03, 0}, [3]float64{0.10, 0.06, 2.75}, 0, 0, 0)
	}
	// Back & front top/mid rails.
	for _, rh := range []float64{0.46, railH - 0.04} {
		bs.larchTimber.AddCylinderBetween([3]float64{-2.10, deckY + rh, -1.42}, [3]float64{2.10, deckY + rh, -1.42}, 0.048, 0.048, 8, false, false)
		bs.larchTimber.AddCylinderBetween([3]float64{-2.10, deckY + rh, 1.42}, [3]float64{-0.72, deckY + rh, 1.42}, 0.048, 0.048, 8, false, false)
		bs.larchTimber.AddCylinderBetween([3]float64{0.72, deckY + rh, 1.42}, [3]float64{2.10, deckY + rh, 1.42}, 0.048, 0.048, 8, false, false)
	}
	bs.freshSnow.AddBox([3]float64{0, deckY + railH + 0.03, -1.42}, [3]float64{4.15, 0.06, 0.10}, 0, 0, 0)

	// Alpine picnic table with dual benches on deck.
	tx := rng.Signed(0.18)
	tz := -0.18
	bs.larchTimber.AddBox([3]float64{tx, deckY + 0.74, tz}, [3]float64{1.65, 0.06, 0.78}, 0, 0, 0)
	bs.larchTimber.AddBox([3]float64{tx, deckY + 0.44, tz - 0.62}, [3]float64{1.65, 0.055, 0.28}, 0, 0, 0)
	bs.larchTimber.AddBox([3]float64{tx, deckY + 0.44, tz + 0.62}, [3]float64{1.65, 0.055, 0.28}, 0, 0, 0)
	for _, lx := range []float64{-0.58, 0.58} {
		bs.larchTimber.AddCylinderBetween([3]float64{tx + lx, deckY, tz - 0.54}, [3]float64{tx + lx, deckY + 0.72, tz - 0.16}, 0.045, 0.045, 6, true, true)
		bs.larchTimber.AddCylinderBetween([3]float64{tx + lx, deckY, tz + 0.54}, [3]float64{tx + lx, deckY + 0.72, tz + 0.16}, 0.045, 0.045, 6, true, true)
		bs.larchTimber.AddBox([3]float64{tx + lx, deckY + 0.38, tz}, [3]float64{0.08, 0.08, 1.42}, 0, 0, 0)
	}

	// Tall corner string-lantern posts & hanging warm alpine bulbs.
	lanternTopY := deckY + 2.15
	for _, lx := range []float64{-2.10, 2.10} {
		bs.larchTimber.AddCylinderBetween([3]float64{lx, deckY + railH, -1.42}, [3]float64{lx, lanternTopY, -1.42}, 0.06, 0.05, 8, true, true)
		// Hanging iron lantern bracket at left/right posts.
		bs.galvanizedSteel.AddCylinderBetween([3]float64{lx, lanternTopY - 0.10, -1.42}, [3]float64{lx, lanternTopY - 0.10, -1.08}, 0.02, 0.02, 6, true, true)
		bs.darkIron.AddCylinderBetween([3]float64{lx, lanternTopY - 0.10, -1.08}, [3]float64{lx, lanternTopY - 0.24, -1.08}, 0.09, 0.06, 8, true, true)
		bs.hearthEmissive.AddSphere([3]float64{lx, lanternTopY - 0.30, -1.08}, 0.065, 0.08, 0.065, 5, 8)
	}
	// Warm string-light cable with 5 glowing bulbs sagging across the back rail.
	prevPt := [3]float64{-2.10, lanternTopY - 0.12, -1.42}
	for i := 1; i <= 6; i++ {
		t := float64(i) / 6.0
		px := -2.10 + 4.20*t
		sag := 4.0 * t * (1.0 - t) * 0.28
		pt := [3]float64{px, lanternTopY - 0.12 - sag, -1.42}
		bs.darkIron.AddCylinderBetween(prevPt, pt, 0.010, 0.010, 5, false, false)
		if i < 6 {
			bs.hearthEmissive.AddSphere([3]float64{pt[0], pt[1] - 0.06, pt[2]}, 0.045, 0.055, 0.045, 4, 8)
		}
		prevPt = pt
	}
}

// --- Preset 8: alpine-station ---
func skirBuildAlpineStation(bs *skirBuilderSet, rng *skirRNG) {
	// Sculpted snow station terrace pad with stone retaining edge (y = 0).
	bs.stoneMasonry.AddBox([3]float64{0, 0.10, 0}, [3]float64{12.80, 0.20, 9.80}, 0, 0, 0)
	bs.freshSnow.AddBox([3]float64{0, 0.22, 0}, [3]float64{12.50, 0.10, 9.50}, 0, 0, 0)

	padY := 0.26

	var tower skirBuilderSet
	skirBuildLiftTower(&tower, rng)
	skirMergeSet(bs, &tower, -3.40, padY, -2.20, 0.96, 0.12)

	var gondola skirBuilderSet
	skirBuildGondolaCabin(&gondola, rng)
	skirMergeSet(bs, &gondola, -1.80, padY, 1.35, 1.0, 0.38)

	var deck skirBuilderSet
	skirBuildTimberDeck(&deck, rng)
	skirMergeSet(bs, &deck, 3.25, padY, -1.15, 1.0, -0.10)

	var rack skirBuilderSet
	skirBuildSkiRack(&rack, rng)
	skirMergeSet(bs, &rack, 2.35, padY, 2.55, 1.0, -0.28)

	var signpost skirBuilderSet
	skirBuildTrailSignpost(&signpost, rng)
	skirMergeSet(bs, &signpost, -4.65, padY, 2.80, 1.0, 0.25)

	var cannon skirBuilderSet
	skirBuildSnowCannon(&cannon, rng)
	skirMergeSet(bs, &cannon, 4.70, padY, 2.75, 1.0, -0.62)
}

// BuildSki generates a deterministic procedural alpine ski resort, gondola, or
// mountain chalet prop asset ready for GLB export or rendering.
func BuildSki(opts SkiOptions) (*scenemodel.Built, SkiReport, error) {
	norm, err := skirResolveOpts(opts)
	if err != nil {
		return nil, SkiReport{}, err
	}

	rng := skirNewRNG(norm.seed)
	var bs skirBuilderSet

	switch norm.preset {
	case SkiTypeLiftTower:
		skirBuildLiftTower(&bs, rng)
	case SkiTypeGondolaCabin:
		skirBuildGondolaCabin(&bs, rng)
	case SkiTypeSkiRack:
		skirBuildSkiRack(&bs, rng)
	case SkiTypeChaletHearth:
		skirBuildChaletHearth(&bs, rng)
	case SkiTypeSnowCannon:
		skirBuildSnowCannon(&bs, rng)
	case SkiTypeTrailSignpost:
		skirBuildTrailSignpost(&bs, rng)
	case SkiTypeTimberDeck:
		skirBuildTimberDeck(&bs, rng)
	case SkiTypeAlpineStation:
		skirBuildAlpineStation(&bs, rng)
	default:
		return nil, SkiReport{}, fmt.Errorf("unknown ski preset %q", norm.preset)
	}

	skirGroundAndScale(&bs, norm.width, norm.depth, norm.height, norm.defDims)

	type slotSpec struct {
		name      string
		builder   *skirMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}
	pal := norm.palette
	slots := []slotSpec{
		{
			name:      "fresh_snow",
			builder:   &bs.freshSnow,
			color:     pal.freshSnow,
			roughness: 0.90,
			metallic:  0.0,
		},
		{
			name:      "larch_timber",
			builder:   &bs.larchTimber,
			color:     pal.larchTimber,
			roughness: 0.76,
			metallic:  0.0,
		},
		{
			name:      "galvanized_steel",
			builder:   &bs.galvanizedSteel,
			color:     pal.galvanizedSteel,
			roughness: 0.36,
			metallic:  0.86,
		},
		{
			name:      "dark_iron",
			builder:   &bs.darkIron,
			color:     pal.darkIron,
			roughness: 0.48,
			metallic:  0.72,
		},
		{
			name:      "stone_masonry",
			builder:   &bs.stoneMasonry,
			color:     pal.stoneMasonry,
			roughness: 0.88,
			metallic:  0.0,
		},
		{
			name:      "gondola_enamel",
			builder:   &bs.gondolaEnamel,
			color:     pal.gondolaEnamel,
			roughness: 0.24,
			metallic:  0.25,
		},
		{
			name:      "tinted_glass",
			builder:   &bs.tintedGlass,
			color:     pal.tintedGlass,
			roughness: 0.10,
			metallic:  0.15,
		},
		{
			name:      "safety_yellow",
			builder:   &bs.safetyYellow,
			color:     pal.safetyYellow,
			roughness: 0.32,
			metallic:  0.15,
		},
		{
			name:      "trail_green",
			builder:   &bs.trailGreen,
			color:     pal.trailGreen,
			roughness: 0.38,
			metallic:  0.08,
		},
		{
			name:      "trail_blue",
			builder:   &bs.trailBlue,
			color:     pal.trailBlue,
			roughness: 0.38,
			metallic:  0.08,
		},
		{
			name:      "hearth_emissive",
			builder:   &bs.hearthEmissive,
			color:     pal.hearthBase,
			roughness: 0.18,
			metallic:  0.0,
			emissive:  pal.hearthEmit,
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
			return nil, SkiReport{}, fmt.Errorf("scene: ski %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, SkiReport{}, fmt.Errorf("scene: ski %q produced no geometry", norm.preset)
	}

	nodeName := "ski_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, SkiReport{}, err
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

	report := SkiReport{
		Type:        norm.preset,
		Style:       norm.style,
		Width:       skirRound6(bounds.Max[0] - bounds.Min[0]),
		Depth:       skirRound6(bounds.Max[2] - bounds.Min[2]),
		Height:      skirRound6(bounds.Max[1] - bounds.Min[1]),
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

// BuildSkiSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated alpine
// ski resort or chalet prop GLB asset under style-matched alpine lighting with hero camera framing.
func BuildSkiSceneDoc(glbRelPath string, report SkiReport) *sceneformat.SceneDoc {
	_, pal, err := skirResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = skirResolveStyle(DefaultSkiStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.55)

	az := 0.54
	el := 0.26
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.6, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := skirLookAtEuler(camX, camY, camZ, cx, cy, cz)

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

	modelID := "ski_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    skirRoundF32(camX),
			Y:    skirRoundF32(camY),
			PosZ: skirRoundF32(camZ),
			RotX: skirRoundF32(camPitch),
			RotY: skirRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "alpine_sun",
			Name: "Alpine Key Light",
			X:    skirRoundF32(cx - dist*0.55),
			Y:    skirRoundF32(cy + dist*1.25),
			PosZ: skirRoundF32(cz + dist*0.55),
			RotX: -0.78,
			RotY: -0.54,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "snow_bounce",
			Name: "Alpine Rim Light",
			X:    skirRoundF32(cx + dist*0.80),
			Y:    skirRoundF32(cy + dist*0.52),
			PosZ: skirRoundF32(cz - dist*0.80),
			RotX: -0.32,
			RotY: 2.36,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "lodge_glow",
			Name: "Chalet Warm Accent Light",
			X:    skirRoundF32(cx),
			Y:    skirRoundF32(max(1.8, spanY*1.25)),
			PosZ: skirRoundF32(cz + spanZ*0.22),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     skirRoundF32(max(6.0, radius*3.2)),
			},
		},
		{
			ID:    modelID,
			Name:  "Ski " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Alpine Ski Props - " + report.Type,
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

// BuildSkiSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated alpine ski resort prop asset.
func BuildSkiSceneYAML(glbRelPath string, report SkiReport) ([]byte, error) {
	doc := BuildSkiSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate ski scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode ski scene: %w", err)
	}
	return raw, nil
}

func skirLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(skirClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func skirRound6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}

func skirRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
