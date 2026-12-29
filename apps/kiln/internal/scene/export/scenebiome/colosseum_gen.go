package scenebiome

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

// Supported procedural Classical Roman Forum, Aqueduct & Colosseum prop presets for BuildColosseum.
const (
	ColosseumTypeRomanArch        = "roman-arch"
	ColosseumTypeCorinthianColumn = "corinthian-column"
	ColosseumTypeTriumphalArch    = "triumphal-arch"
	ColosseumTypeChariotProp      = "chariot-prop"
	ColosseumTypeMosaicPlinth     = "mosaic-plinth"
	ColosseumTypeMarbleRostra     = "marble-rostra"
	ColosseumTypeAqueductBay      = "aqueduct-bay"
	ColosseumTypeRomanForum       = "roman-forum"
)

// Supported Classical Roman atmospheric and material styles for BuildColosseum.
const (
	ColosseumStyleImperialMarble = "imperial-marble"
	ColosseumStyleTravertineSun  = "travertine-sun"
	ColosseumStyleBronzeSenate   = "bronze-senate"
	ColosseumStyleRuinedPompeii  = "ruined-pompeii"
)

// Default parameters for procedural Classical Roman architecture and prop generation.
const (
	DefaultColosseumType  = ColosseumTypeRomanArch
	DefaultColosseumStyle = ColosseumStyleImperialMarble
	DefaultColosseumSeed  = int64(1)
)

// ColosseumTypes returns all 8 supported Roman architecture and prop preset names in canonical order.
func ColosseumTypes() []string {
	return []string{
		ColosseumTypeRomanArch,
		ColosseumTypeCorinthianColumn,
		ColosseumTypeTriumphalArch,
		ColosseumTypeChariotProp,
		ColosseumTypeMosaicPlinth,
		ColosseumTypeMarbleRostra,
		ColosseumTypeAqueductBay,
		ColosseumTypeRomanForum,
	}
}

// ColosseumStyles returns all 4 supported Roman material style names in canonical order.
func ColosseumStyles() []string {
	return []string{
		ColosseumStyleImperialMarble,
		ColosseumStyleTravertineSun,
		ColosseumStyleBronzeSenate,
		ColosseumStyleRuinedPompeii,
	}
}

// ColosseumOptions configures procedural Classical Roman Forum, Aqueduct, and Colosseum prop generation.
// Generated assets rest flush on Y = 0 with deterministic geometry, UVs, outward unit normals,
// tangents, and multi-material PBR slots.
type ColosseumOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// ColosseumReport summarizes a generated procedural Roman architecture or prop asset.
type ColosseumReport struct {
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

type clsmMatDef struct {
	color       math3d.Vec4
	roughness   float32
	metallic    float32
	emissive    math3d.Vec3
	alphaMode   render3d.AlphaMode
	doubleSided bool
}

type clsmPalette struct {
	carraraMarble       clsmMatDef
	travertineLimestone clsmMatDef
	redPorphyry         clsmMatDef
	imperialCrimson     clsmMatDef
	burnishedBronze     clsmMatDef
	agedOak             clsmMatDef
	mosaicDark          clsmMatDef
	aqueductWater       clsmMatDef
	brazierGlow         clsmMatDef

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

type clsmDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func clsmDefaultDims(preset string) (clsmDefaults, bool) {
	switch preset {
	case ColosseumTypeRomanArch:
		return clsmDefaults{Width: 6.80, Depth: 2.60, Height: 8.40}, true
	case ColosseumTypeCorinthianColumn:
		return clsmDefaults{Width: 1.90, Depth: 1.90, Height: 6.40}, true
	case ColosseumTypeTriumphalArch:
		return clsmDefaults{Width: 10.60, Depth: 4.20, Height: 9.20}, true
	case ColosseumTypeChariotProp:
		return clsmDefaults{Width: 2.40, Depth: 3.80, Height: 1.75}, true
	case ColosseumTypeMosaicPlinth:
		return clsmDefaults{Width: 3.40, Depth: 3.40, Height: 2.65}, true
	case ColosseumTypeMarbleRostra:
		return clsmDefaults{Width: 7.40, Depth: 4.40, Height: 2.85}, true
	case ColosseumTypeAqueductBay:
		return clsmDefaults{Width: 9.60, Depth: 3.20, Height: 10.20}, true
	case ColosseumTypeRomanForum:
		return clsmDefaults{Width: 18.00, Depth: 18.00, Height: 9.60}, true
	default:
		return clsmDefaults{}, false
	}
}

func clsmResolvePalette(style string) (clsmPalette, bool) {
	switch style {
	case ColosseumStyleImperialMarble:
		return clsmPalette{
			carraraMarble:       clsmMatDef{color: math3d.Vec4{X: 0.92, Y: 0.90, Z: 0.86, W: 1}, roughness: 0.30, metallic: 0.02},
			travertineLimestone: clsmMatDef{color: math3d.Vec4{X: 0.82, Y: 0.76, Z: 0.65, W: 1}, roughness: 0.76, metallic: 0.02},
			redPorphyry:         clsmMatDef{color: math3d.Vec4{X: 0.44, Y: 0.16, Z: 0.20, W: 1}, roughness: 0.28, metallic: 0.05},
			imperialCrimson:     clsmMatDef{color: math3d.Vec4{X: 0.64, Y: 0.10, Z: 0.13, W: 1}, roughness: 0.84, metallic: 0.01, doubleSided: true},
			burnishedBronze:     clsmMatDef{color: math3d.Vec4{X: 0.82, Y: 0.62, Z: 0.28, W: 1}, roughness: 0.26, metallic: 0.92},
			agedOak:             clsmMatDef{color: math3d.Vec4{X: 0.36, Y: 0.24, Z: 0.15, W: 1}, roughness: 0.78, metallic: 0.02},
			mosaicDark:          clsmMatDef{color: math3d.Vec4{X: 0.22, Y: 0.23, Z: 0.25, W: 1}, roughness: 0.46, metallic: 0.04},
			aqueductWater:       clsmMatDef{color: math3d.Vec4{X: 0.14, Y: 0.56, Z: 0.68, W: 0.72}, roughness: 0.08, metallic: 0.04, alphaMode: render3d.AlphaBlend},
			brazierGlow:         clsmMatDef{color: math3d.Vec4{X: 1.00, Y: 0.68, Z: 0.22, W: 1}, roughness: 0.20, metallic: 0.02, emissive: math3d.Vec3{X: 3.40, Y: 1.65, Z: 0.36}},

			skyZenith:  "#2b69a8",
			skyHorizon: "#d6e2ec",
			skyGround:  "#7d7261",
			ambientHex: "#b8c4d4",
			fogHex:     "#cfd9e2",
			keyHex:     "#fff4dd",
			rimHex:     "#b8d4f0",
			pointHex:   "#ff9d3b",
			ambInt:     0.64,
			iblInt:     0.82,
			keyInt:     2.60,
			rimInt:     0.85,
			pointInt:   2.30,
			fogDensity: 0.008,
			exposure:   1.04,
		}, true

	case ColosseumStyleTravertineSun:
		return clsmPalette{
			carraraMarble:       clsmMatDef{color: math3d.Vec4{X: 0.88, Y: 0.81, Z: 0.69, W: 1}, roughness: 0.42, metallic: 0.02},
			travertineLimestone: clsmMatDef{color: math3d.Vec4{X: 0.79, Y: 0.66, Z: 0.49, W: 1}, roughness: 0.82, metallic: 0.02},
			redPorphyry:         clsmMatDef{color: math3d.Vec4{X: 0.52, Y: 0.21, Z: 0.18, W: 1}, roughness: 0.38, metallic: 0.04},
			imperialCrimson:     clsmMatDef{color: math3d.Vec4{X: 0.72, Y: 0.18, Z: 0.12, W: 1}, roughness: 0.86, metallic: 0.01, doubleSided: true},
			burnishedBronze:     clsmMatDef{color: math3d.Vec4{X: 0.88, Y: 0.68, Z: 0.26, W: 1}, roughness: 0.24, metallic: 0.94},
			agedOak:             clsmMatDef{color: math3d.Vec4{X: 0.44, Y: 0.28, Z: 0.16, W: 1}, roughness: 0.80, metallic: 0.02},
			mosaicDark:          clsmMatDef{color: math3d.Vec4{X: 0.30, Y: 0.25, Z: 0.21, W: 1}, roughness: 0.56, metallic: 0.03},
			aqueductWater:       clsmMatDef{color: math3d.Vec4{X: 0.18, Y: 0.62, Z: 0.64, W: 0.70}, roughness: 0.07, metallic: 0.05, alphaMode: render3d.AlphaBlend},
			brazierGlow:         clsmMatDef{color: math3d.Vec4{X: 1.00, Y: 0.78, Z: 0.30, W: 1}, roughness: 0.18, metallic: 0.03, emissive: math3d.Vec3{X: 3.90, Y: 2.15, Z: 0.48}},

			skyZenith:  "#346894",
			skyHorizon: "#eec892",
			skyGround:  "#785b3b",
			ambientHex: "#d4b082",
			fogHex:     "#e0bf92",
			keyHex:     "#ffdfa8",
			rimHex:     "#f0b880",
			pointHex:   "#ffb244",
			ambInt:     0.66,
			iblInt:     0.86,
			keyInt:     2.85,
			rimInt:     0.90,
			pointInt:   2.50,
			fogDensity: 0.010,
			exposure:   1.06,
		}, true

	case ColosseumStyleBronzeSenate:
		return clsmPalette{
			carraraMarble:       clsmMatDef{color: math3d.Vec4{X: 0.84, Y: 0.83, Z: 0.81, W: 1}, roughness: 0.26, metallic: 0.04},
			travertineLimestone: clsmMatDef{color: math3d.Vec4{X: 0.68, Y: 0.64, Z: 0.58, W: 1}, roughness: 0.70, metallic: 0.04},
			redPorphyry:         clsmMatDef{color: math3d.Vec4{X: 0.36, Y: 0.11, Z: 0.18, W: 1}, roughness: 0.22, metallic: 0.08},
			imperialCrimson:     clsmMatDef{color: math3d.Vec4{X: 0.52, Y: 0.07, Z: 0.14, W: 1}, roughness: 0.80, metallic: 0.02, doubleSided: true},
			burnishedBronze:     clsmMatDef{color: math3d.Vec4{X: 0.72, Y: 0.56, Z: 0.30, W: 1}, roughness: 0.20, metallic: 0.96},
			agedOak:             clsmMatDef{color: math3d.Vec4{X: 0.28, Y: 0.19, Z: 0.13, W: 1}, roughness: 0.74, metallic: 0.03},
			mosaicDark:          clsmMatDef{color: math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.20, W: 1}, roughness: 0.34, metallic: 0.10},
			aqueductWater:       clsmMatDef{color: math3d.Vec4{X: 0.10, Y: 0.44, Z: 0.58, W: 0.74}, roughness: 0.06, metallic: 0.06, alphaMode: render3d.AlphaBlend},
			brazierGlow:         clsmMatDef{color: math3d.Vec4{X: 1.00, Y: 0.60, Z: 0.24, W: 1}, roughness: 0.20, metallic: 0.04, emissive: math3d.Vec3{X: 3.60, Y: 1.40, Z: 0.32}},

			skyZenith:  "#1d2e4c",
			skyHorizon: "#8ea0ba",
			skyGround:  "#3c3834",
			ambientHex: "#8d99ad",
			fogHex:     "#7b8aa1",
			keyHex:     "#ffe6c4",
			rimHex:     "#82a8dc",
			pointHex:   "#ff8e38",
			ambInt:     0.50,
			iblInt:     0.68,
			keyInt:     2.25,
			rimInt:     1.05,
			pointInt:   2.85,
			fogDensity: 0.012,
			exposure:   1.02,
		}, true

	case ColosseumStyleRuinedPompeii:
		return clsmPalette{
			carraraMarble:       clsmMatDef{color: math3d.Vec4{X: 0.70, Y: 0.66, Z: 0.60, W: 1}, roughness: 0.68, metallic: 0.02},
			travertineLimestone: clsmMatDef{color: math3d.Vec4{X: 0.56, Y: 0.51, Z: 0.45, W: 1}, roughness: 0.90, metallic: 0.02},
			redPorphyry:         clsmMatDef{color: math3d.Vec4{X: 0.46, Y: 0.22, Z: 0.19, W: 1}, roughness: 0.64, metallic: 0.04},
			imperialCrimson:     clsmMatDef{color: math3d.Vec4{X: 0.48, Y: 0.17, Z: 0.15, W: 1}, roughness: 0.92, metallic: 0.01, doubleSided: true},
			burnishedBronze:     clsmMatDef{color: math3d.Vec4{X: 0.42, Y: 0.48, Z: 0.40, W: 1}, roughness: 0.54, metallic: 0.72},
			agedOak:             clsmMatDef{color: math3d.Vec4{X: 0.24, Y: 0.20, Z: 0.17, W: 1}, roughness: 0.90, metallic: 0.01},
			mosaicDark:          clsmMatDef{color: math3d.Vec4{X: 0.18, Y: 0.17, Z: 0.17, W: 1}, roughness: 0.78, metallic: 0.03},
			aqueductWater:       clsmMatDef{color: math3d.Vec4{X: 0.22, Y: 0.42, Z: 0.44, W: 0.76}, roughness: 0.14, metallic: 0.03, alphaMode: render3d.AlphaBlend},
			brazierGlow:         clsmMatDef{color: math3d.Vec4{X: 1.00, Y: 0.42, Z: 0.14, W: 1}, roughness: 0.24, metallic: 0.02, emissive: math3d.Vec3{X: 4.10, Y: 1.15, Z: 0.20}},

			skyZenith:  "#3b3634",
			skyHorizon: "#a88774",
			skyGround:  "#342d28",
			ambientHex: "#8d7c70",
			fogHex:     "#968072",
			keyHex:     "#ffcaa0",
			rimHex:     "#c48d72",
			pointHex:   "#ff6a28",
			ambInt:     0.48,
			iblInt:     0.60,
			keyInt:     2.10,
			rimInt:     0.95,
			pointInt:   3.00,
			fogDensity: 0.018,
			exposure:   1.00,
		}, true

	default:
		return clsmPalette{}, false
	}
}

type clsmNormalized struct {
	preset  string
	style   string
	width   float64
	depth   float64
	height  float64
	defDims clsmDefaults
	seed    int64
	palette clsmPalette
}

func clsmNormalizeOptions(opts ColosseumOptions) (clsmNormalized, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultColosseumType
	}
	defDims, ok := clsmDefaultDims(preset)
	if !ok {
		return clsmNormalized{}, fmt.Errorf("unknown colosseum type %q (supported: %s)", opts.Type, strings.Join(ColosseumTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultColosseumStyle
	}
	pal, ok := clsmResolvePalette(style)
	if !ok {
		return clsmNormalized{}, fmt.Errorf("unknown colosseum style %q (supported: %s)", opts.Style, strings.Join(ColosseumStyles(), ", "))
	}

	width := opts.Width
	if width < 0 || math.IsNaN(width) || math.IsInf(width, 0) {
		return clsmNormalized{}, fmt.Errorf("width must be > 0, got %v", opts.Width)
	}
	if width == 0 {
		width = defDims.Width
	}

	depth := opts.Depth
	if depth < 0 || math.IsNaN(depth) || math.IsInf(depth, 0) {
		return clsmNormalized{}, fmt.Errorf("depth must be > 0, got %v", opts.Depth)
	}
	if depth == 0 {
		depth = defDims.Depth
	}

	height := opts.Height
	if height < 0 || math.IsNaN(height) || math.IsInf(height, 0) {
		return clsmNormalized{}, fmt.Errorf("height must be > 0, got %v", opts.Height)
	}
	if height == 0 {
		height = defDims.Height
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultColosseumSeed
	}

	return clsmNormalized{
		preset:  preset,
		style:   style,
		width:   width,
		depth:   depth,
		height:  height,
		defDims: defDims,
		seed:    seed,
		palette: pal,
	}, nil
}

// clsmRNG is a deterministic xorshift64* PRNG for repeatable procedural variation.
type clsmRNG struct {
	state uint64
}

func clsmNewRNG(seed int64) *clsmRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &clsmRNG{state: s}
}

func (r *clsmRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *clsmRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *clsmRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

// clsmMeshBuilder accumulates indexed triangle geometry with world-scale UVs and outward unit normals.
type clsmMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func clsmNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func clsmCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func clsmSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func clsmClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clsmTriplanarUV(p, n [3]float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	switch {
	case ay >= ax && ay >= az:
		return math3d.Vec2{X: float32(p[0]), Y: float32(p[2])}
	case ax >= ay && ax >= az:
		return math3d.Vec2{X: float32(p[2]), Y: float32(p[1])}
	default:
		return math3d.Vec2{X: float32(p[0]), Y: float32(p[1])}
	}
}

func (b *clsmMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *clsmMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := clsmNormalize3(n)
	i0 := b.AddVertex(p0, nn, clsmTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, clsmTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, clsmTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *clsmMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := clsmNormalize3(n)
	i0 := b.AddVertex(p0, nn, clsmTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, clsmTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, clsmTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, clsmTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

func (b *clsmMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
	if x1 <= x0+1e-7 || y1 <= y0+1e-7 || z1 <= z0+1e-7 {
		return
	}
	b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0})
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0})
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1})
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1})
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0})
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0})
}

func (b *clsmMeshBuilder) AddFrustumBox(cx, cz, y0, y1, wBot, dBot, wTop, dTop float64) {
	if y1 <= y0+1e-7 || wBot <= 1e-7 || dBot <= 1e-7 || wTop <= 1e-7 || dTop <= 1e-7 {
		return
	}
	hwb, hdb := wBot*0.5, dBot*0.5
	hwt, hdt := wTop*0.5, dTop*0.5

	b00 := [3]float64{cx - hwb, y0, cz - hdb}
	b10 := [3]float64{cx + hwb, y0, cz - hdb}
	b11 := [3]float64{cx + hwb, y0, cz + hdb}
	b01 := [3]float64{cx - hwb, y0, cz + hdb}

	t00 := [3]float64{cx - hwt, y1, cz - hdt}
	t10 := [3]float64{cx + hwt, y1, cz - hdt}
	t11 := [3]float64{cx + hwt, y1, cz + hdt}
	t01 := [3]float64{cx - hwt, y1, cz + hdt}

	b.AddQuad(t01, t11, t10, t00, [3]float64{0, 1, 0})
	b.AddQuad(b00, b10, b11, b01, [3]float64{0, -1, 0})

	nF := clsmCross3(clsmSub3(b11, b01), clsmSub3(t01, b01))
	nB := clsmCross3(clsmSub3(b00, b10), clsmSub3(t10, b10))
	nR := clsmCross3(clsmSub3(b10, b11), clsmSub3(t11, b11))
	nL := clsmCross3(clsmSub3(b01, b00), clsmSub3(t00, b00))

	b.AddQuad(b01, b11, t11, t01, nF)
	b.AddQuad(b10, b00, t00, t10, nB)
	b.AddQuad(b11, b10, t10, t11, nR)
	b.AddQuad(b00, b01, t01, t00, nL)
}

func (b *clsmMeshBuilder) AddOrientedBox(center, size [3]float64, pitch, yaw, roll float64) {
	if size[0] <= 1e-7 || size[1] <= 1e-7 || size[2] <= 1e-7 {
		return
	}
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	cr, sr := math.Cos(roll), math.Sin(roll)

	rot := func(x, y, z float64) [3]float64 {
		x1 := x*cr - y*sr
		y1 := x*sr + y*cr
		z1 := z
		y2 := y1*cp - z1*sp
		z2 := y1*sp + z1*cp
		x2 := x1
		x3 := x2*cy + z2*sy
		z3 := -x2*sy + z2*cy
		return [3]float64{x3, y2, z3}
	}
	xf := func(lx, ly, lz float64) [3]float64 {
		r := rot(lx, ly, lz)
		return [3]float64{center[0] + r[0], center[1] + r[1], center[2] + r[2]}
	}
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	b.AddQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), rot(0, 1, 0))
	b.AddQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), rot(0, -1, 0))
	b.AddQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), rot(0, 0, 1))
	b.AddQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), rot(0, 0, -1))
	b.AddQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), rot(1, 0, 0))
	b.AddQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), rot(-1, 0, 0))
}

func (b *clsmMeshBuilder) AddCylinderY(cx, cz, y0, y1, rBot, rTop float64, segs int) {
	if y1 <= y0+1e-7 || (rBot <= 1e-7 && rTop <= 1e-7) || segs < 3 {
		return
	}
	dy := y1 - y0
	slope := (rBot - rTop) / dy
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		pb0 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		pb1 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		pt0 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}
		pt1 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}

		n0 := clsmNormalize3([3]float64{c0, slope, s0})
		n1 := clsmNormalize3([3]float64{c1, slope, s1})

		if rBot > 1e-7 && rTop > 1e-7 {
			i0 := b.AddVertex(pb0, n0, clsmTriplanarUV(pb0, n0))
			i1 := b.AddVertex(pt0, n0, clsmTriplanarUV(pt0, n0))
			i2 := b.AddVertex(pt1, n1, clsmTriplanarUV(pt1, n1))
			i3 := b.AddVertex(pb1, n1, clsmTriplanarUV(pb1, n1))
			b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
		} else if rBot > 1e-7 {
			nm := clsmNormalize3([3]float64{0.5 * (c0 + c1), slope, 0.5 * (s0 + s1)})
			b.AddTri(pb0, pt0, pb1, nm)
		} else {
			nm := clsmNormalize3([3]float64{0.5 * (c0 + c1), slope, 0.5 * (s0 + s1)})
			b.AddTri(pt0, pt1, pb0, nm)
		}

		if rTop > 1e-7 {
			b.AddTri([3]float64{cx, y1, cz}, pt1, pt0, [3]float64{0, 1, 0})
		}
		if rBot > 1e-7 {
			b.AddTri([3]float64{cx, y0, cz}, pb0, pb1, [3]float64{0, -1, 0})
		}
	}
}

// addFlutedColumnY emits a classical fluted column shaft with subtle entasis swelling.
func (b *clsmMeshBuilder) addFlutedColumnY(cx, cz, y0, y1, rBot, rTop, fluteDepth float64, flutes, rings int) {
	if y1 <= y0+1e-7 || rBot <= 1e-7 || rTop <= 1e-7 || flutes < 4 || rings < 1 {
		return
	}
	segs := flutes * 2
	radAt := func(t, ang float64) float64 {
		base := rBot + (rTop-rBot)*t + 0.025*rBot*math.Sin(math.Pi*t)
		groove := math.Cos(float64(flutes) * ang)
		return base - fluteDepth*0.5*(1.0-groove)
	}
	for r := range rings {
		t0 := float64(r) / float64(rings)
		t1 := float64(r+1) / float64(rings)
		ya := y0 + (y1-y0)*t0
		yb := y0 + (y1-y0)*t1
		for s := range segs {
			a0 := 2.0 * math.Pi * float64(s) / float64(segs)
			a1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			rb0, rb1 := radAt(t0, a0), radAt(t0, a1)
			rt0, rt1 := radAt(t1, a0), radAt(t1, a1)

			pb0 := [3]float64{cx + rb0*c0, ya, cz + rb0*s0}
			pb1 := [3]float64{cx + rb1*c1, ya, cz + rb1*s1}
			pt0 := [3]float64{cx + rt0*c0, yb, cz + rt0*s0}
			pt1 := [3]float64{cx + rt1*c1, yb, cz + rt1*s1}

			n := clsmCross3(clsmSub3(pt0, pb0), clsmSub3(pb1, pb0))
			b.AddQuad(pb0, pt0, pt1, pb1, n)

			if r == 0 {
				b.AddTri([3]float64{cx, ya, cz}, pb0, pb1, [3]float64{0, -1, 0})
			}
			if r == rings-1 {
				b.AddTri([3]float64{cx, yb, cz}, pt1, pt0, [3]float64{0, 1, 0})
			}
		}
	}
}

func (b *clsmMeshBuilder) AddRingY(cx, cz, y0, y1, rInner, rOuter float64, segs int) {
	if y1 <= y0+1e-7 || rOuter <= rInner+1e-7 || rInner <= 1e-7 || segs < 3 {
		return
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(0.5*(a0+a1)), math.Sin(0.5*(a0+a1))

		ob0 := [3]float64{cx + rOuter*c0, y0, cz + rOuter*s0}
		ob1 := [3]float64{cx + rOuter*c1, y0, cz + rOuter*s1}
		ot0 := [3]float64{cx + rOuter*c0, y1, cz + rOuter*s0}
		ot1 := [3]float64{cx + rOuter*c1, y1, cz + rOuter*s1}

		ib0 := [3]float64{cx + rInner*c0, y0, cz + rInner*s0}
		ib1 := [3]float64{cx + rInner*c1, y0, cz + rInner*s1}
		it0 := [3]float64{cx + rInner*c0, y1, cz + rInner*s0}
		it1 := [3]float64{cx + rInner*c1, y1, cz + rInner*s1}

		b.AddQuad(ob0, ot0, ot1, ob1, [3]float64{cm, 0, sm})
		b.AddQuad(ib1, it1, it0, ib0, [3]float64{-cm, 0, -sm})
		b.AddQuad(it0, it1, ot1, ot0, [3]float64{0, 1, 0})
		b.AddQuad(ob0, ob1, ib1, ib0, [3]float64{0, -1, 0})
	}
}

// addArcWallY emits a curved wall arc in the XZ plane around (cx, cz) from ang0 to ang1.
func (b *clsmMeshBuilder) addArcWallY(cx, cz, y0, y1, rInner, rOuter, ang0, ang1 float64, segs int) {
	if y1 <= y0+1e-7 || rOuter <= rInner+1e-7 || segs < 1 || math.Abs(ang1-ang0) < 1e-6 {
		return
	}
	for i := range segs {
		a0 := ang0 + (ang1-ang0)*float64(i)/float64(segs)
		a1 := ang0 + (ang1-ang0)*float64(i+1)/float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(0.5*(a0+a1)), math.Sin(0.5*(a0+a1))

		ob0 := [3]float64{cx + rOuter*c0, y0, cz + rOuter*s0}
		ob1 := [3]float64{cx + rOuter*c1, y0, cz + rOuter*s1}
		ot0 := [3]float64{cx + rOuter*c0, y1, cz + rOuter*s0}
		ot1 := [3]float64{cx + rOuter*c1, y1, cz + rOuter*s1}

		ib0 := [3]float64{cx + rInner*c0, y0, cz + rInner*s0}
		ib1 := [3]float64{cx + rInner*c1, y0, cz + rInner*s1}
		it0 := [3]float64{cx + rInner*c0, y1, cz + rInner*s0}
		it1 := [3]float64{cx + rInner*c1, y1, cz + rInner*s1}

		b.AddQuad(ob0, ot0, ot1, ob1, [3]float64{cm, 0, sm})
		b.AddQuad(ib1, it1, it0, ib0, [3]float64{-cm, 0, -sm})
		b.AddQuad(it0, it1, ot1, ot0, [3]float64{0, 1, 0})
		b.AddQuad(ob0, ob1, ib1, ib0, [3]float64{0, -1, 0})

		if i == 0 {
			nCap := [3]float64{s0, 0, -c0}
			b.AddQuad(ib0, it0, ot0, ob0, nCap)
		}
		if i == segs-1 {
			nCap := [3]float64{-s1, 0, c1}
			b.AddQuad(ob1, ot1, it1, ib1, nCap)
		}
	}
}

// addArchSpanZ emits a semicircular arch barrel (voussoir ring + spandrel fill up to yTop)
// centered at (cx, ySpring, cz) spanning along X with opening radius rInner and depth thickness depthZ.
func (b *clsmMeshBuilder) addArchSpanZ(cx, ySpring, cz, rInner, rOuter, yTop, depthZ float64, segs int) {
	if rOuter <= rInner+1e-7 || depthZ <= 1e-7 || segs < 4 {
		return
	}
	z0, z1 := cz-depthZ*0.5, cz+depthZ*0.5
	for i := range segs {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(0.5*(a0+a1)), math.Sin(0.5*(a0+a1))

		// Inner arch soffit and outer extrados points.
		ix0, iy0 := cx+rInner*c0, ySpring+rInner*s0
		ix1, iy1 := cx+rInner*c1, ySpring+rInner*s1
		ox0, oy0 := cx+rOuter*c0, ySpring+rOuter*s0
		ox1, oy1 := cx+rOuter*c1, ySpring+rOuter*s1

		// Front (+Z) and back (-Z) voussoir ring faces.
		b.AddQuad(
			[3]float64{ix0, iy0, z1}, [3]float64{ox0, oy0, z1},
			[3]float64{ox1, oy1, z1}, [3]float64{ix1, iy1, z1},
			[3]float64{0, 0, 1},
		)
		b.AddQuad(
			[3]float64{ox0, oy0, z0}, [3]float64{ix0, iy0, z0},
			[3]float64{ix1, iy1, z0}, [3]float64{ox1, oy1, z0},
			[3]float64{0, 0, -1},
		)
		// Inner barrel vault soffit (inward normal toward arch center).
		b.AddQuad(
			[3]float64{ix0, iy0, z0}, [3]float64{ix0, iy0, z1},
			[3]float64{ix1, iy1, z1}, [3]float64{ix1, iy1, z0},
			[3]float64{-cm, -sm, 0},
		)
		// Outer extrados face (only if no spandrel covers it, or as clean closure).
		if yTop <= ySpring+rOuter+1e-5 {
			b.AddQuad(
				[3]float64{ox0, oy0, z1}, [3]float64{ox0, oy0, z0},
				[3]float64{ox1, oy1, z0}, [3]float64{ox1, oy1, z1},
				[3]float64{cm, sm, 0},
			)
		} else {
			// Spandrel wall fill from outer extrados up to yTop.
			b.AddQuad(
				[3]float64{ox0, oy0, z1}, [3]float64{ox0, yTop, z1},
				[3]float64{ox1, yTop, z1}, [3]float64{ox1, oy1, z1},
				[3]float64{0, 0, 1},
			)
			b.AddQuad(
				[3]float64{ox1, oy1, z0}, [3]float64{ox1, yTop, z0},
				[3]float64{ox0, yTop, z0}, [3]float64{ox0, oy0, z0},
				[3]float64{0, 0, -1},
			)
			// Top face of spandrel.
			b.AddQuad(
				[3]float64{ox1, yTop, z1}, [3]float64{ox0, yTop, z1},
				[3]float64{ox0, yTop, z0}, [3]float64{ox1, yTop, z0},
				[3]float64{0, 1, 0},
			)
		}
	}
}

func (b *clsmMeshBuilder) AddCylinderSegment(p0, p1 [3]float64, r0, r1 float64, segs int) {
	axis := clsmSub3(p1, p0)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < 1e-7 || (r0 <= 1e-7 && r1 <= 1e-7) || segs < 3 {
		return
	}
	dir := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	uAxis := clsmNormalize3(clsmCross3(up, dir))
	vAxis := clsmNormalize3(clsmCross3(dir, uAxis))
	slope := (r0 - r1) / length

	ringPt := func(base [3]float64, r, ang float64) ([3]float64, [3]float64) {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := [3]float64{
			ca*uAxis[0] + sa*vAxis[0],
			ca*uAxis[1] + sa*vAxis[1],
			ca*uAxis[2] + sa*vAxis[2],
		}
		p := [3]float64{base[0] + r*rad[0], base[1] + r*rad[1], base[2] + r*rad[2]}
		n := clsmNormalize3([3]float64{rad[0] + slope*dir[0], rad[1] + slope*dir[1], rad[2] + slope*dir[2]})
		return p, n
	}

	negDir := [3]float64{-dir[0], -dir[1], -dir[2]}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		b0, nb0 := ringPt(p0, r0, a0)
		b1, nb1 := ringPt(p0, r0, a1)
		t0, nt0 := ringPt(p1, r1, a0)
		t1, nt1 := ringPt(p1, r1, a1)

		if r0 > 1e-7 && r1 > 1e-7 {
			i0 := b.AddVertex(b0, nb0, clsmTriplanarUV(b0, nb0))
			i1 := b.AddVertex(b1, nb1, clsmTriplanarUV(b1, nb1))
			i2 := b.AddVertex(t1, nt1, clsmTriplanarUV(t1, nt1))
			i3 := b.AddVertex(t0, nt0, clsmTriplanarUV(t0, nt0))
			b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
		} else if r0 > 1e-7 {
			b.AddTri(b0, b1, t0, clsmCross3(clsmSub3(b1, b0), clsmSub3(t0, b0)))
		} else {
			b.AddTri(t0, b0, t1, clsmCross3(clsmSub3(b0, t0), clsmSub3(t1, t0)))
		}

		if r0 > 1e-7 {
			b.AddTri(p0, b1, b0, negDir)
		}
		if r1 > 1e-7 {
			b.AddTri(p1, t0, t1, dir)
		}
	}
}

func (b *clsmMeshBuilder) AddEllipsoid(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 || rings < 2 || segs < 3 {
		return
	}
	pt := func(phi, theta float64) ([3]float64, [3]float64) {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		p := [3]float64{cx + rx*sp*ct, cy + ry*cp, cz + rz*sp*st}
		n := clsmNormalize3([3]float64{(sp * ct) / rx, cp / ry, (sp * st) / rz})
		return p, n
	}
	for r := range rings {
		p0 := math.Pi * float64(r) / float64(rings)
		p1 := math.Pi * float64(r+1) / float64(rings)
		for s := range segs {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			v00, n00 := pt(p0, t0)
			v01, n01 := pt(p0, t1)
			v10, n10 := pt(p1, t0)
			v11, n11 := pt(p1, t1)
			if r == 0 {
				i0 := b.AddVertex(v00, n00, clsmTriplanarUV(v00, n00))
				i1 := b.AddVertex(v11, n11, clsmTriplanarUV(v11, n11))
				i2 := b.AddVertex(v10, n10, clsmTriplanarUV(v10, n10))
				b.Idx = append(b.Idx, i0, i1, i2)
			} else if r == rings-1 {
				i0 := b.AddVertex(v00, n00, clsmTriplanarUV(v00, n00))
				i1 := b.AddVertex(v01, n01, clsmTriplanarUV(v01, n01))
				i2 := b.AddVertex(v10, n10, clsmTriplanarUV(v10, n10))
				b.Idx = append(b.Idx, i0, i1, i2)
			} else {
				i0 := b.AddVertex(v00, n00, clsmTriplanarUV(v00, n00))
				i1 := b.AddVertex(v01, n01, clsmTriplanarUV(v01, n01))
				i2 := b.AddVertex(v11, n11, clsmTriplanarUV(v11, n11))
				i3 := b.AddVertex(v10, n10, clsmTriplanarUV(v10, n10))
				b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
			}
		}
	}
}

func (b *clsmMeshBuilder) Translate(dx, dy, dz float64) {
	fdx, fdy, fdz := float32(dx), float32(dy), float32(dz)
	for i := range b.Pos {
		b.Pos[i].X += fdx
		b.Pos[i].Y += fdy
		b.Pos[i].Z += fdz
	}
}

func (b *clsmMeshBuilder) RotateY(yaw float64) {
	if math.Abs(yaw) < 1e-9 {
		return
	}
	c, s := math.Cos(yaw), math.Sin(yaw)
	for i := range b.Pos {
		x, z := float64(b.Pos[i].X), float64(b.Pos[i].Z)
		b.Pos[i].X = float32(x*c + z*s)
		b.Pos[i].Z = float32(-x*s + z*c)
		nx, nz := float64(b.Nrm[i].X), float64(b.Nrm[i].Z)
		b.Nrm[i].X = float32(nx*c + nz*s)
		b.Nrm[i].Z = float32(-nx*s + nz*c)
	}
}

func (b *clsmMeshBuilder) InternalAppendFrom(src *clsmMeshBuilder) {
	if len(src.Pos) == 0 {
		return
	}
	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos, src.Pos...)
	b.Nrm = append(b.Nrm, src.Nrm...)
	b.Uv = append(b.Uv, src.Uv...)
	for _, id := range src.Idx {
		b.Idx = append(b.Idx, base+id)
	}
}

func (b *clsmMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)

		n := clsmNormalize3([3]float64{
			float64(b.Nrm[i].X) * invX,
			float64(b.Nrm[i].Y) * invY,
			float64(b.Nrm[i].Z) * invZ,
		})
		b.Nrm[i] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	}
}

type clsmBuilders struct {
	carraraMarble       clsmMeshBuilder
	travertineLimestone clsmMeshBuilder
	redPorphyry         clsmMeshBuilder
	imperialCrimson     clsmMeshBuilder
	burnishedBronze     clsmMeshBuilder
	agedOak             clsmMeshBuilder
	mosaicDark          clsmMeshBuilder
	aqueductWater       clsmMeshBuilder
	brazierGlow         clsmMeshBuilder
}

func clsmAllBuilders(bs *clsmBuilders) []*clsmMeshBuilder {
	return []*clsmMeshBuilder{
		&bs.carraraMarble,
		&bs.travertineLimestone,
		&bs.redPorphyry,
		&bs.imperialCrimson,
		&bs.burnishedBronze,
		&bs.agedOak,
		&bs.mosaicDark,
		&bs.aqueductWater,
		&bs.brazierGlow,
	}
}

func (bs *clsmBuilders) Translate(dx, dy, dz float64) {
	for _, b := range clsmAllBuilders(bs) {
		b.Translate(dx, dy, dz)
	}
}

func (bs *clsmBuilders) RotateY(yaw float64) {
	for _, b := range clsmAllBuilders(bs) {
		b.RotateY(yaw)
	}
}

func (bs *clsmBuilders) InternalAppendFrom(src *clsmBuilders) {
	dstList := clsmAllBuilders(bs)
	srcList := clsmAllBuilders(src)
	for i := range dstList {
		dstList[i].InternalAppendFrom(srcList[i])
	}
}

// clsmAddBrazier places a Roman bronze tripod/pedestal fire brazier resting at yBase.
func clsmAddBrazier(bs *clsmBuilders, cx, cz, yBase, scale float64) {
	// Marble base plinth.
	bs.carraraMarble.AddBox(cx-0.28*scale, cx+0.28*scale, yBase, yBase+0.16*scale, cz-0.28*scale, cz+0.28*scale)
	// Bronze tripod legs & central stem.
	for i := range 3 {
		ang := 2.0 * math.Pi * float64(i) / 3.0
		lx, lz := cx+0.20*scale*math.Cos(ang), cz+0.20*scale*math.Sin(ang)
		tx, tz := cx+0.14*scale*math.Cos(ang), cz+0.14*scale*math.Sin(ang)
		bs.burnishedBronze.AddCylinderSegment(
			[3]float64{lx, yBase + 0.16*scale, lz},
			[3]float64{tx, yBase + 0.86*scale, tz},
			0.032*scale, 0.026*scale, 8,
		)
	}
	bs.burnishedBronze.AddCylinderY(cx, cz, yBase+0.16*scale, yBase+0.74*scale, 0.055*scale, 0.042*scale, 10)
	// Flared fire basin.
	bs.burnishedBronze.AddCylinderY(cx, cz, yBase+0.72*scale, yBase+0.96*scale, 0.16*scale, 0.30*scale, 14)
	bs.burnishedBronze.AddRingY(cx, cz, yBase+0.94*scale, yBase+1.00*scale, 0.25*scale, 0.33*scale, 14)
	// Glowing coal mound & stylized flame core.
	bs.brazierGlow.AddEllipsoid(cx, yBase+0.98*scale, cz, 0.22*scale, 0.09*scale, 0.22*scale, 6, 12)
	bs.brazierGlow.AddEllipsoid(cx, yBase+1.12*scale, cz, 0.11*scale, 0.18*scale, 0.11*scale, 6, 10)
}

// clsmAddBanner places an imperial crimson vexillum banner hanging from a bronze crossbar.
func clsmAddBanner(bs *clsmBuilders, cx, yTop, cz, w, h float64, rng *clsmRNG) {
	// Bronze crossbar with finial knobs.
	barY := yTop
	bs.burnishedBronze.AddCylinderSegment(
		[3]float64{cx - w*0.58, barY, cz},
		[3]float64{cx + w*0.58, barY, cz},
		0.035, 0.035, 8,
	)
	bs.burnishedBronze.AddEllipsoid(cx-w*0.60, barY, cz, 0.055, 0.055, 0.055, 5, 8)
	bs.burnishedBronze.AddEllipsoid(cx+w*0.60, barY, cz, 0.055, 0.055, 0.055, 5, 8)

	// Draped cloth panel with subtle vertical ripples.
	segsY := 6
	sway := rng.RangeF(-0.04, 0.04)
	for i := range segsY {
		t0 := float64(i) / float64(segsY)
		t1 := float64(i+1) / float64(segsY)
		ya := barY - t0*h
		yb := barY - t1*h
		za := cz + 0.04*math.Sin(t0*math.Pi*1.5) + sway*t0
		zb := cz + 0.04*math.Sin(t1*math.Pi*1.5) + sway*t1
		hw := w * 0.5
		if i == segsY-1 {
			// Swallowtail pointed bottom trim.
			bs.imperialCrimson.AddTri([3]float64{cx - hw, ya, za}, [3]float64{cx, yb - 0.14*h, zb}, [3]float64{cx + hw, ya, za}, [3]float64{0, 0, 1})
		} else {
			bs.imperialCrimson.AddQuad(
				[3]float64{cx - hw, yb, zb}, [3]float64{cx + hw, yb, zb},
				[3]float64{cx + hw, ya, za}, [3]float64{cx - hw, ya, za},
				[3]float64{0, 0, 1},
			)
		}
	}
	// Bronze laurel medallion emblem on banner face.
	bs.burnishedBronze.AddCylinderSegment(
		[3]float64{cx, barY - h*0.42, cz + 0.02},
		[3]float64{cx, barY - h*0.42, cz + 0.06},
		w*0.24, w*0.20, 12,
	)
}

// clsmBuildRomanArch generates a two-tier travertine Colosseum facade arcade bay.
func clsmBuildRomanArch(bs *clsmBuilders, rng *clsmRNG) {
	w := 6.80
	d := 2.20
	hw, hd := w*0.5, d*0.5

	// Stepped travertine stylobate podium.
	bs.travertineLimestone.AddBox(-hw-0.25, hw+0.25, 0.0, 0.32, -hd-0.28, hd+0.28)
	bs.travertineLimestone.AddBox(-hw-0.10, hw+0.10, 0.32, 0.60, -hd-0.14, hd+0.14)
	bs.mosaicDark.AddBox(-hw+0.6, hw-0.6, 0.60, 0.64, -hd-0.06, hd+0.06)

	// Lower tier piers flanking the central semicircular arcade bay.
	pierW := 1.45
	openW := w - 2*pierW
	archR := openW * 0.5
	tier1Base := 0.60
	spring1 := 2.70
	entab1 := spring1 + archR + 0.55

	for _, side := range []float64{-1, 1} {
		px0 := side * (openW * 0.5)
		px1 := side * hw
		if px0 > px1 {
			px0, px1 = px1, px0
		}
		// Pier shaft.
		bs.travertineLimestone.AddBox(px0, px1, tier1Base, entab1, -hd, hd)
		// Pier plinth & impost capital.
		bs.carraraMarble.AddBox(px0-0.08, px1+0.08, tier1Base, tier1Base+0.26, -hd-0.08, hd+0.08)
		bs.carraraMarble.AddBox(px0-0.12, px1+0.12, spring1-0.22, spring1+0.04, -hd-0.12, hd+0.12)

		// Engaged half-column on front (+Z) and back (-Z) faces.
		colX := side * (openW*0.5 + pierW*0.52)
		for _, face := range []float64{-1, 1} {
			colZ := face * (hd + 0.06)
			bs.carraraMarble.AddBox(colX-0.36, colX+0.36, tier1Base, tier1Base+0.24, colZ-0.32, colZ+0.32)
			bs.carraraMarble.AddCylinderY(colX, colZ, tier1Base+0.24, tier1Base+0.38, 0.32, 0.27, 14)
			bs.travertineLimestone.AddCylinderY(colX, colZ, tier1Base+0.38, entab1-0.32, 0.26, 0.23, 14)
			bs.carraraMarble.AddCylinderY(colX, colZ, entab1-0.32, entab1-0.12, 0.24, 0.33, 14)
			bs.carraraMarble.AddBox(colX-0.35, colX+0.35, entab1-0.12, entab1, colZ-0.32, colZ+0.32)
		}
	}

	// Lower semicircular arch voussoirs + spandrel masonry.
	bs.travertineLimestone.addArchSpanZ(0, spring1, 0, archR, archR+0.42, entab1, d, 16)
	// Carved marble keystone & archivolts.
	bs.carraraMarble.AddFrustumBox(0, hd+0.05, spring1+archR-0.08, spring1+archR+0.52, 0.30, 0.26, 0.44, 0.32)
	bs.carraraMarble.AddFrustumBox(0, -hd-0.05, spring1+archR-0.08, spring1+archR+0.52, 0.30, 0.26, 0.44, 0.32)

	// Mid-level entablature (architrave, red porphyry frieze, projecting cornice with dentils).
	bs.travertineLimestone.AddBox(-hw-0.10, hw+0.10, entab1, entab1+0.28, -hd-0.16, hd+0.16)
	bs.redPorphyry.AddBox(-hw-0.06, hw+0.06, entab1+0.28, entab1+0.54, -hd-0.12, hd+0.12)
	bs.carraraMarble.AddBox(-hw-0.26, hw+0.26, entab1+0.54, entab1+0.80, -hd-0.34, hd+0.34)
	for x := -hw + 0.25; x <= hw-0.25; x += 0.42 {
		bs.carraraMarble.AddBox(x-0.10, x+0.10, entab1+0.48, entab1+0.56, hd+0.12, hd+0.26)
		bs.carraraMarble.AddBox(x-0.10, x+0.10, entab1+0.48, entab1+0.56, -hd-0.26, -hd-0.12)
	}

	// Upper tier arcade bay.
	tier2Base := entab1 + 0.80
	parapetH := 0.56
	// Low parapet balustrade inside the upper arch opening.
	bs.travertineLimestone.AddBox(-openW*0.5, openW*0.5, tier2Base, tier2Base+parapetH, -0.36, 0.36)
	bs.carraraMarble.AddBox(-openW*0.5-0.04, openW*0.5+0.04, tier2Base+parapetH, tier2Base+parapetH+0.12, -0.44, 0.44)

	spring2 := tier2Base + 1.55
	archR2 := archR * 0.92
	pierW2 := (w - 2*archR2) * 0.5
	entab2 := spring2 + archR2 + 0.50

	for _, side := range []float64{-1, 1} {
		px0 := side * archR2
		px1 := side * (hw - 0.08)
		if px0 > px1 {
			px0, px1 = px1, px0
		}
		bs.travertineLimestone.AddBox(px0, px1, tier2Base, entab2, -hd*0.88, hd*0.88)
		bs.carraraMarble.AddBox(px0-0.10, px1+0.10, spring2-0.18, spring2+0.04, -hd*0.92, hd*0.92)

		// Engaged fluted marble half-columns on upper tier.
		colX := side * (archR2 + pierW2*0.48)
		for _, face := range []float64{-1, 1} {
			colZ := face * (hd*0.88 + 0.05)
			bs.carraraMarble.AddBox(colX-0.30, colX+0.30, tier2Base, tier2Base+0.22, colZ-0.28, colZ+0.28)
			bs.carraraMarble.addFlutedColumnY(colX, colZ, tier2Base+0.22, entab2-0.30, 0.22, 0.19, 0.018, 12, 3)
			bs.carraraMarble.AddCylinderY(colX, colZ, entab2-0.30, entab2-0.08, 0.20, 0.29, 12)
			bs.carraraMarble.AddBox(colX-0.32, colX+0.32, entab2-0.08, entab2, colZ-0.28, colZ+0.28)
		}
	}

	// Upper semicircular arch + keystone.
	bs.travertineLimestone.addArchSpanZ(0, spring2, 0, archR2, archR2+0.38, entab2, d*0.88, 16)
	bs.carraraMarble.AddFrustumBox(0, hd*0.88+0.04, spring2+archR2-0.06, spring2+archR2+0.44, 0.26, 0.22, 0.38, 0.28)

	// Crown entablature & attic cornice with bronze medallions.
	bs.travertineLimestone.AddBox(-hw-0.06, hw+0.06, entab2, entab2+0.26, -hd*0.96, hd*0.96)
	bs.carraraMarble.AddBox(-hw-0.28, hw+0.28, entab2+0.26, entab2+0.54, -hd-0.22, hd+0.22)
	bs.travertineLimestone.AddBox(-hw+0.10, hw-0.10, entab2+0.54, entab2+0.96, -hd*0.72, hd*0.72)

	// Bronze parapet shields & velarium mast sockets.
	for _, sx := range []float64{-2.2, 0, 2.2} {
		bs.burnishedBronze.AddCylinderSegment(
			[3]float64{sx, entab2 + 0.74, hd*0.72 + 0.02},
			[3]float64{sx, entab2 + 0.74, hd*0.72 + 0.10},
			0.22, 0.18, 12,
		)
	}
	// Crimson banner hanging inside upper arch bay.
	clsmAddBanner(bs, 0, spring2+archR2-0.18, hd*0.42, 0.96, 1.85, rng)

	// Flanking bronze fire braziers in front of the lower piers.
	clsmAddBrazier(bs, -openW*0.5-0.65, hd+0.58, 0.0, 0.92)
	clsmAddBrazier(bs, openW*0.5+0.65, hd+0.58, 0.0, 0.92)
}

// clsmBuildCorinthianColumn generates a tall fluted Carrara marble temple column on an Attic base
// with a tiered Corinthian acanthus capital.
func clsmBuildCorinthianColumn(bs *clsmBuilders, rng *clsmRNG) {
	// Square travertine plinth & molded marble sub-base.
	bs.travertineLimestone.AddBox(-0.88, 0.88, 0.0, 0.26, -0.88, 0.88)
	bs.carraraMarble.AddBox(-0.76, 0.76, 0.26, 0.46, -0.76, 0.76)

	// Attic base: lower torus, scotia concave neck, upper torus, fillet.
	bs.carraraMarble.AddCylinderY(0, 0, 0.46, 0.64, 0.66, 0.64, 24)
	bs.carraraMarble.AddCylinderY(0, 0, 0.64, 0.76, 0.60, 0.56, 24)
	bs.carraraMarble.AddCylinderY(0, 0, 0.76, 0.90, 0.58, 0.56, 24)
	bs.burnishedBronze.AddRingY(0, 0, 0.88, 0.95, 0.48, 0.57, 24)

	// Tall fluted Carrara marble shaft with subtle entasis.
	shaftY0 := 0.95
	shaftY1 := 5.10
	bs.carraraMarble.addFlutedColumnY(0, 0, shaftY0, shaftY1, 0.46, 0.39, 0.032, 16, 6)

	// Red porphyry collar band & bronze astragal molding near capital neck.
	bs.redPorphyry.AddCylinderY(0, 0, shaftY1-0.28, shaftY1-0.10, 0.41, 0.41, 20)
	bs.burnishedBronze.AddRingY(0, 0, shaftY1-0.08, shaftY1+0.02, 0.36, 0.44, 20)

	// Corinthian bell (kalathos).
	capY0 := shaftY1 + 0.02
	capY1 := 5.95
	bs.carraraMarble.AddCylinderY(0, 0, capY0, capY1, 0.40, 0.58, 20)

	// Two staggered tiers of sculpted acanthus leaves wrapping the bell.
	for tier := range 2 {
		leaves := 8
		yLeaf := capY0 + 0.14 + float64(tier)*0.30
		rLeaf := 0.44 + float64(tier)*0.07
		hLeaf := 0.36 + float64(tier)*0.06
		offset := float64(tier) * (math.Pi / float64(leaves))
		for i := range leaves {
			ang := offset + 2.0*math.Pi*float64(i)/float64(leaves) + rng.RangeF(-0.02, 0.02)
			lx, lz := rLeaf*math.Cos(ang), rLeaf*math.Sin(ang)
			bs.carraraMarble.AddOrientedBox(
				[3]float64{lx, yLeaf + hLeaf*0.42, lz},
				[3]float64{0.18, hLeaf, 0.09},
				-0.24, -ang+math.Pi*0.5, 0,
			)
			// Outward curled acanthus tip in burnished bronze.
			tx, tz := (rLeaf+0.08)*math.Cos(ang), (rLeaf+0.08)*math.Sin(ang)
			bs.burnishedBronze.AddEllipsoid(tx, yLeaf+hLeaf*0.76, tz, 0.07, 0.055, 0.07, 5, 8)
		}
	}

	// Four corner volute scrolls supporting the abacus corners.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			vx, vz := sx*0.56, sz*0.56
			bs.carraraMarble.AddCylinderSegment(
				[3]float64{sx * 0.34, capY1 - 0.18, sz * 0.34},
				[3]float64{vx, capY1 - 0.04, vz},
				0.075, 0.095, 10,
			)
			bs.burnishedBronze.AddEllipsoid(vx, capY1-0.02, vz, 0.11, 0.09, 0.11, 5, 8)
		}
	}

	// Molded square abacus slab + crown entablature block with bronze rosettes.
	bs.carraraMarble.AddFrustumBox(0, 0, capY1, capY1+0.18, 1.24, 1.24, 1.44, 1.44)
	bs.travertineLimestone.AddBox(-0.78, 0.78, capY1+0.18, capY1+0.44, -0.78, 0.78)
	for i := range 4 {
		ang := float64(i) * math.Pi * 0.5
		rx, rz := 0.74*math.Cos(ang), 0.74*math.Sin(ang)
		bs.burnishedBronze.AddEllipsoid(rx, capY1+0.09, rz, 0.08, 0.08, 0.08, 5, 8)
	}
}

// clsmBuildTriumphalArch generates a monumental triple-passage Roman victory arch
// with attic inscription frieze and bronze laurel reliefs.
func clsmBuildTriumphalArch(bs *clsmBuilders, rng *clsmRNG) {
	w := 10.60
	d := 3.40
	hw, hd := w*0.5, d*0.5

	// Podium pads under the four main piers (leaving all three passages walk-through flush at Y=0).
	// Pier X spans: outer [-5.3, -3.7], inner-left [-2.3, -1.35], inner-right [1.35, 2.3], outer [3.7, 5.3].
	piers := [][2]float64{
		{-hw, -3.70},
		{-2.30, -1.35},
		{1.35, 2.30},
		{3.70, hw},
	}

	mainSpring := 3.40
	mainR := 1.35
	sideSpring := 2.40
	sideR := 0.70
	entabY := 5.65

	for _, pr := range piers {
		x0, x1 := pr[0], pr[1]
		// Stepped travertine & marble pier base.
		bs.travertineLimestone.AddBox(x0-0.06, x1+0.06, 0.0, 0.52, -hd-0.12, hd+0.12)
		bs.carraraMarble.AddBox(x0-0.02, x1+0.02, 0.52, 0.72, -hd-0.06, hd+0.06)
		// Main pier masonry body.
		bs.travertineLimestone.AddBox(x0, x1, 0.72, entabY, -hd, hd)
		// Impost moldings at side & main arch springlines.
		bs.carraraMarble.AddBox(x0-0.06, x1+0.06, sideSpring-0.16, sideSpring+0.04, -hd-0.06, hd+0.06)
		bs.carraraMarble.AddBox(x0-0.08, x1+0.08, mainSpring-0.18, mainSpring+0.04, -hd-0.08, hd+0.08)

		// Detached fluted Corinthian column on front & back pedestals of each pier.
		colX := 0.5 * (x0 + x1)
		for _, face := range []float64{-1, 1} {
			colZ := face * (hd + 0.36)
			bs.travertineLimestone.AddBox(colX-0.42, colX+0.42, 0.0, 0.92, colZ-0.36, colZ+0.36)
			bs.carraraMarble.AddBox(colX-0.46, colX+0.46, 0.92, 1.06, colZ-0.40, colZ+0.40)
			bs.carraraMarble.addFlutedColumnY(colX, colZ, 1.06, entabY-0.42, 0.24, 0.21, 0.02, 12, 4)
			bs.carraraMarble.AddCylinderY(colX, colZ, entabY-0.42, entabY-0.14, 0.22, 0.34, 12)
			bs.burnishedBronze.AddRingY(colX, colZ, entabY-0.45, entabY-0.38, 0.20, 0.26, 12)
			bs.carraraMarble.AddBox(colX-0.36, colX+0.36, entabY-0.14, entabY, colZ-0.34, colZ+0.34)
		}
	}

	// Central triumphal passage arch & two flanking side passage arches.
	bs.travertineLimestone.addArchSpanZ(0, mainSpring, 0, mainR, mainR+0.48, entabY, d, 18)
	bs.carraraMarble.AddFrustumBox(0, hd+0.06, mainSpring+mainR-0.08, mainSpring+mainR+0.56, 0.34, 0.26, 0.48, 0.34)
	bs.carraraMarble.AddFrustumBox(0, -hd-0.06, mainSpring+mainR-0.08, mainSpring+mainR+0.56, 0.34, 0.26, 0.48, 0.34)

	for _, sx := range []float64{-3.00, 3.00} {
		bs.travertineLimestone.addArchSpanZ(sx, sideSpring, 0, sideR, sideR+0.34, entabY, d, 14)
		// Red porphyry sculptural relief tablet & bronze laurel wreath above each side arch.
		for _, face := range []float64{-1, 1} {
			rz := face * (hd + 0.04)
			bs.redPorphyry.AddBox(sx-0.62, sx+0.62, 3.65, 4.90, rz-0.06, rz+0.06)
			bs.carraraMarble.AddBox(sx-0.68, sx+0.68, 3.58, 3.66, rz-0.09, rz+0.09)
			bs.carraraMarble.AddBox(sx-0.68, sx+0.68, 4.90, 4.98, rz-0.09, rz+0.09)
			// Bronze laurel wreath ring.
			bs.burnishedBronze.AddCylinderSegment(
				[3]float64{sx, 4.28, rz + face*0.04},
				[3]float64{sx, 4.28, rz + face*0.12},
				0.34, 0.28, 14,
			)
		}
	}

	// Deep projecting entablature with architrave, porphyry frieze, and heavy cornice.
	bs.travertineLimestone.AddBox(-hw-0.18, hw+0.18, entabY, entabY+0.34, -hd-0.54, hd+0.54)
	bs.redPorphyry.AddBox(-hw-0.10, hw+0.10, entabY+0.34, entabY+0.72, -hd-0.46, hd+0.46)
	bs.carraraMarble.AddBox(-hw-0.36, hw+0.36, entabY+0.72, entabY+1.06, -hd-0.72, hd+0.72)

	// Attic story with framed Carrara marble inscription panel and bronze relief lettering bars.
	atticY0 := entabY + 1.06
	atticY1 := atticY0 + 1.72
	bs.travertineLimestone.AddBox(-hw+0.10, hw-0.10, atticY0, atticY1, -hd+0.10, hd-0.10)
	bs.carraraMarble.AddBox(-hw-0.04, hw+0.04, atticY1, atticY1+0.28, -hd-0.08, hd+0.08)

	for _, face := range []float64{-1, 1} {
		fz := face * (hd - 0.04)
		// Central inscription panel.
		bs.carraraMarble.AddBox(-2.45, 2.45, atticY0+0.20, atticY1-0.20, fz-0.06, fz+0.06)
		// Sculpted bronze inscription lines & flanking laurel garlands.
		for row := range 3 {
			ry := atticY0 + 0.44 + float64(row)*0.34
			barW := 1.95 - float64(row)*0.22
			bs.burnishedBronze.AddBox(-barW, barW, ry, ry+0.09, fz-0.09, fz+0.09)
		}
		for _, sx := range []float64{-3.65, 3.65} {
			bs.redPorphyry.AddBox(sx-0.82, sx+0.82, atticY0+0.26, atticY1-0.26, fz-0.06, fz+0.06)
			bs.burnishedBronze.AddCylinderSegment(
				[3]float64{sx, atticY0 + 0.86, fz + face*0.04},
				[3]float64{sx, atticY0 + 0.86, fz + face*0.12},
				0.30, 0.25, 12,
			)
		}
	}

	// Bronze triumphal trophy & eagle crest atop the attic.
	crestY := atticY1 + 0.28
	bs.carraraMarble.AddBox(-1.65, 1.65, crestY, crestY+0.34, -0.75, 0.75)
	bs.burnishedBronze.AddCylinderY(0, 0, crestY+0.34, crestY+0.78, 0.34, 0.24, 14)
	bs.burnishedBronze.AddEllipsoid(0, crestY+0.92, 0, 0.24, 0.26, 0.22, 6, 12)
	// Outstretched bronze eagle wings.
	for _, side := range []float64{-1, 1} {
		bs.burnishedBronze.AddOrientedBox(
			[3]float64{side * 0.62, crestY + 1.02, 0},
			[3]float64{0.96, 0.22, 0.10},
			0, 0, side*0.36,
		)
	}

	// Ceremonial crimson banners & braziers.
	clsmAddBanner(bs, 0, mainSpring+mainR-0.22, hd*0.35, 1.05, 1.80, rng)
	clsmAddBrazier(bs, -4.55, hd+0.96, 0.0, 0.95)
	clsmAddBrazier(bs, 4.55, hd+0.96, 0.0, 0.95)
}

// clsmAddWheelX emits a spoked wooden chariot wheel centered at (cx, cy, cz) with its axle along X.
func clsmAddWheelX(bs *clsmBuilders, cx, cy, cz, radius, tireW float64, spokes int) {
	rimThick := 0.075
	rIn := radius - rimThick
	segs := 20
	x0, x1 := cx-tireW*0.5, cx+tireW*0.5

	// Wooden felloe rim + outer burnished bronze tire band.
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(0.5*(a0+a1)), math.Sin(0.5*(a0+a1))

		// Oak rim faces.
		bs.agedOak.AddQuad(
			[3]float64{x1, cy + rIn*s0, cz + rIn*c0}, [3]float64{x1, cy + radius*s0, cz + radius*c0},
			[3]float64{x1, cy + radius*s1, cz + radius*c1}, [3]float64{x1, cy + rIn*s1, cz + rIn*c1},
			[3]float64{1, 0, 0},
		)
		bs.agedOak.AddQuad(
			[3]float64{x0, cy + radius*s0, cz + radius*c0}, [3]float64{x0, cy + rIn*s0, cz + rIn*c0},
			[3]float64{x0, cy + rIn*s1, cz + rIn*c1}, [3]float64{x0, cy + radius*s1, cz + radius*c1},
			[3]float64{-1, 0, 0},
		)
		bs.agedOak.AddQuad(
			[3]float64{x0, cy + rIn*s0, cz + rIn*c0}, [3]float64{x1, cy + rIn*s0, cz + rIn*c0},
			[3]float64{x1, cy + rIn*s1, cz + rIn*c1}, [3]float64{x0, cy + rIn*s1, cz + rIn*c1},
			[3]float64{0, -sm, -cm},
		)
		// Outer bronze tire band.
		rTire := radius + 0.015
		bs.burnishedBronze.AddQuad(
			[3]float64{x1, cy + rTire*s0, cz + rTire*c0}, [3]float64{x0, cy + rTire*s0, cz + rTire*c0},
			[3]float64{x0, cy + rTire*s1, cz + rTire*c1}, [3]float64{x1, cy + rTire*s1, cz + rTire*c1},
			[3]float64{0, sm, cm},
		)
		// Its sides close the gap down to the oak rim.
		for _, x := range []float64{x0, x1} {
			bs.burnishedBronze.AddQuad(
				[3]float64{x, cy + radius*s0, cz + radius*c0}, [3]float64{x, cy + rTire*s0, cz + rTire*c0},
				[3]float64{x, cy + rTire*s1, cz + rTire*c1}, [3]float64{x, cy + radius*s1, cz + radius*c1},
				[3]float64{x - cx, 0, 0},
			)
		}
	}

	// Bronze hub & cap.
	bs.burnishedBronze.AddCylinderSegment(
		[3]float64{cx - tireW*0.95, cy, cz},
		[3]float64{cx + tireW*0.95, cy, cz},
		0.11, 0.11, 14,
	)

	// Radial oak spokes.
	for i := range spokes {
		ang := 2.0 * math.Pi * float64(i) / float64(spokes)
		p0 := [3]float64{cx, cy + 0.08*math.Sin(ang), cz + 0.08*math.Cos(ang)}
		p1 := [3]float64{cx, cy + rIn*math.Sin(ang), cz + rIn*math.Cos(ang)}
		bs.agedOak.AddCylinderSegment(p0, p1, 0.026, 0.022, 8)
	}
}

// clsmBuildChariotProp generates a two-wheeled gilded-bronze-and-oak Roman racing/war chariot
// with spoked wheels, curved breastwork, and draft pole.
func clsmBuildChariotProp(bs *clsmBuilders, _ *clsmRNG) {
	wheelR := 0.56
	axleY := wheelR
	axleZ := -0.45
	trackHalf := 0.96

	// Two 8-spoked wheels resting flush at Y = 0.
	clsmAddWheelX(bs, -trackHalf, axleY, axleZ, wheelR, 0.09, 8)
	clsmAddWheelX(bs, trackHalf, axleY, axleZ, wheelR, 0.09, 8)

	// Heavy oak axle beam & bronze end linchpins.
	bs.agedOak.AddCylinderSegment(
		[3]float64{-trackHalf - 0.14, axleY, axleZ},
		[3]float64{trackHalf + 0.14, axleY, axleZ},
		0.055, 0.055, 10,
	)
	for _, side := range []float64{-1, 1} {
		bs.burnishedBronze.AddEllipsoid(side*(trackHalf+0.16), axleY, axleZ, 0.06, 0.06, 0.06, 5, 8)
	}

	// Chariot floor deck (oak planks + bronze chassis frame).
	deckY := axleY + 0.08
	bs.agedOak.AddBox(-0.68, 0.68, deckY, deckY+0.07, axleZ-0.46, axleZ+0.58)
	bs.burnishedBronze.AddBox(-0.72, 0.72, deckY-0.02, deckY+0.04, axleZ-0.50, axleZ-0.42)
	bs.burnishedBronze.AddBox(-0.72, 0.72, deckY-0.02, deckY+0.04, axleZ+0.54, axleZ+0.62)

	// Curved semicircular front & side breastwork (oak inner shell + gilded bronze outer shell).
	cabZ := axleZ + 0.08
	wallH := 0.86
	bs.agedOak.addArcWallY(0, cabZ, deckY+0.07, deckY+0.07+wallH, 0.58, 0.64, 0, math.Pi, 16)
	bs.burnishedBronze.addArcWallY(0, cabZ, deckY+0.07, deckY+0.07+wallH-0.04, 0.64, 0.68, 0.06, math.Pi-0.06, 16)
	// Molded bronze top rail & front boss medallion.
	bs.burnishedBronze.addArcWallY(0, cabZ, deckY+0.07+wallH, deckY+0.07+wallH+0.06, 0.55, 0.71, -0.02, math.Pi+0.02, 16)
	bs.burnishedBronze.AddEllipsoid(0, deckY+0.52, cabZ+0.69, 0.16, 0.16, 0.06, 6, 12)
	// Imperial crimson banner trim draped inside/front of breastwork.
	bs.imperialCrimson.addArcWallY(0, cabZ, deckY+0.12, deckY+0.46, 0.685, 0.70, 0.45, math.Pi-0.45, 10)

	// Side handrails & rear entry step posts.
	for _, side := range []float64{-1, 1} {
		px := side * 0.63
		bs.burnishedBronze.AddCylinderY(px, axleZ-0.42, deckY+0.07, deckY+0.88, 0.032, 0.028, 8)
		bs.burnishedBronze.AddCylinderSegment(
			[3]float64{px, deckY + 0.88, axleZ - 0.42},
			[3]float64{px, deckY + 0.94, cabZ + 0.02},
			0.032, 0.032, 8,
		)
	}

	// Curved oak draft pole extending forward (+Z) with bronze reinforcement and double yoke.
	p0 := [3]float64{0, deckY - 0.02, axleZ + 0.20}
	p1 := [3]float64{0, deckY + 0.14, axleZ + 1.35}
	p2 := [3]float64{0, deckY + 0.42, axleZ + 2.45}
	bs.agedOak.AddCylinderSegment(p0, p1, 0.048, 0.044, 10)
	bs.agedOak.AddCylinderSegment(p1, p2, 0.044, 0.038, 10)
	// Bronze finial eagle-tip at pole end.
	bs.burnishedBronze.AddEllipsoid(p2[0], p2[1]+0.03, p2[2]+0.06, 0.065, 0.065, 0.09, 5, 10)

	// Cross yoke bar for two horses with curved bronze neck collars.
	yokeZ := p2[2] - 0.18
	yokeY := p2[1] - 0.02
	bs.agedOak.AddCylinderSegment(
		[3]float64{-0.92, yokeY, yokeZ},
		[3]float64{0.92, yokeY, yokeZ},
		0.038, 0.038, 10,
	)
	for _, side := range []float64{-1, 1} {
		yx := side * 0.56
		bs.burnishedBronze.AddCylinderSegment(
			[3]float64{yx - 0.22, yokeY - 0.14, yokeZ},
			[3]float64{yx, yokeY + 0.02, yokeZ},
			0.024, 0.028, 8,
		)
		bs.burnishedBronze.AddCylinderSegment(
			[3]float64{yx + 0.22, yokeY - 0.14, yokeZ},
			[3]float64{yx, yokeY + 0.02, yokeZ},
			0.024, 0.028, 8,
		)
	}

	// Subtle ground-resting wooden support chock under the forward pole tip for display stability.
	bs.agedOak.AddBox(-0.16, 0.16, 0.0, 0.08, axleZ-0.15, axleZ+0.15)
}

// clsmBuildMosaicPlinth generates an octagonal travertine courtyard pedestal inlaid with patterned
// marble tiles supporting a bronze eagle/urn trophy.
func clsmBuildMosaicPlinth(bs *clsmBuilders, _ *clsmRNG) {
	// Two-step octagonal travertine plinth.
	bs.travertineLimestone.AddCylinderY(0, 0, 0.0, 0.24, 1.68, 1.64, 8)
	bs.carraraMarble.AddCylinderY(0, 0, 0.24, 0.44, 1.46, 1.44, 8)
	bs.travertineLimestone.AddCylinderY(0, 0, 0.44, 0.96, 1.32, 1.28, 8)
	bs.carraraMarble.AddCylinderY(0, 0, 0.96, 1.08, 1.42, 1.46, 8)

	// Patterned radial mosaic inlay deck on top of pedestal (marble, red porphyry, dark basalt).
	deckY := 1.08
	bs.mosaicDark.AddCylinderY(0, 0, deckY, deckY+0.03, 1.34, 1.34, 8)
	bs.carraraMarble.AddRingY(0, 0, deckY+0.01, deckY+0.04, 0.92, 1.24, 8)
	bs.redPorphyry.AddRingY(0, 0, deckY+0.01, deckY+0.045, 0.56, 0.90, 8)
	bs.carraraMarble.AddCylinderY(0, 0, deckY+0.01, deckY+0.05, 0.54, 0.54, 8)

	// Eight radial mosaic divider spokes.
	for i := range 8 {
		ang := 2.0 * math.Pi * float64(i) / 8.0
		mx, mz := 0.92*math.Cos(ang), 0.92*math.Sin(ang)
		bs.mosaicDark.AddOrientedBox(
			[3]float64{mx, deckY + 0.035, mz},
			[3]float64{0.68, 0.035, 0.07},
			0, -ang, 0,
		)
	}

	// Central tiered marble & porphyry trophy altar.
	bs.carraraMarble.AddBox(-0.46, 0.46, deckY+0.04, deckY+0.26, -0.46, 0.46)
	bs.redPorphyry.AddBox(-0.36, 0.36, deckY+0.26, deckY+0.74, -0.36, 0.36)
	bs.carraraMarble.AddBox(-0.44, 0.44, deckY+0.74, deckY+0.88, -0.44, 0.44)

	// Burnished bronze ceremonial urn & eagle finial trophy.
	urnY := deckY + 0.88
	bs.burnishedBronze.AddCylinderY(0, 0, urnY, urnY+0.12, 0.24, 0.14, 16)
	bs.burnishedBronze.AddEllipsoid(0, urnY+0.34, 0, 0.28, 0.24, 0.28, 8, 16)
	bs.burnishedBronze.AddCylinderY(0, 0, urnY+0.50, urnY+0.64, 0.14, 0.22, 16)
	// Swept urn handles.
	for _, side := range []float64{-1, 1} {
		bs.burnishedBronze.AddCylinderSegment(
			[3]float64{side * 0.24, urnY + 0.28, 0},
			[3]float64{side * 0.38, urnY + 0.46, 0},
			0.032, 0.026, 8,
		)
		bs.burnishedBronze.AddCylinderSegment(
			[3]float64{side * 0.38, urnY + 0.46, 0},
			[3]float64{side * 0.20, urnY + 0.58, 0},
			0.026, 0.024, 8,
		)
	}
	// Four corner incense bowls with warm glowing embers.
	for i := range 4 {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		bx, bz := 1.08*math.Cos(ang), 1.08*math.Sin(ang)
		bs.burnishedBronze.AddCylinderY(bx, bz, deckY+0.03, deckY+0.22, 0.10, 0.16, 10)
		bs.brazierGlow.AddEllipsoid(bx, deckY+0.23, bz, 0.11, 0.05, 0.11, 5, 8)
	}
}

// clsmBuildMarbleRostra generates a curved Senatorial speaker's platform with stepped marble
// approach, bronze ship-prow rams, and stone balustrade.
func clsmBuildMarbleRostra(bs *clsmBuilders, _ *clsmRNG) {
	platH := 1.38
	rOuter := 3.40
	rInner := 0.20
	cz := -1.10

	// Curved semicircular travertine core & Carrara marble dado facade facing +Z.
	bs.travertineLimestone.addArcWallY(0, cz, 0.0, 0.26, rInner, rOuter+0.18, 0, math.Pi, 18)
	bs.carraraMarble.addArcWallY(0, cz, 0.26, platH-0.16, rInner, rOuter, 0, math.Pi, 18)
	bs.carraraMarble.addArcWallY(0, cz, platH-0.16, platH, rInner, rOuter+0.14, 0, math.Pi, 18)

	// Red porphyry inlaid panels along the curved front wall.
	for i := range 5 {
		ang := 0.28 + (math.Pi-0.56)*float64(i)/4.0
		px, pz := (rOuter+0.02)*math.Cos(ang), cz+(rOuter+0.02)*math.Sin(ang)
		bs.redPorphyry.AddOrientedBox(
			[3]float64{px, 0.74, pz},
			[3]float64{0.72, 0.68, 0.08},
			0, -ang+math.Pi*0.5, 0,
		)
	}

	// Five iconic bronze naval ship-prow rams (rostra) projecting from the curved facade.
	for i := range 5 {
		ang := 0.28 + (math.Pi-0.56)*float64(i)/4.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		bx, bz := (rOuter-0.06)*ca, cz+(rOuter-0.06)*sa
		tx, tz := (rOuter+0.78)*ca, cz+(rOuter+0.78)*sa
		// Tapered main ram beak.
		bs.burnishedBronze.AddCylinderSegment(
			[3]float64{bx, 0.78, bz},
			[3]float64{tx, 0.84, tz},
			0.16, 0.045, 10,
		)
		// Upper & lower bronze trident prongs.
		bs.burnishedBronze.AddCylinderSegment(
			[3]float64{bx, 0.92, bz},
			[3]float64{tx - 0.14*ca, 0.98, tz - 0.14*sa},
			0.055, 0.022, 8,
		)
		bs.burnishedBronze.AddCylinderSegment(
			[3]float64{bx, 0.64, bz},
			[3]float64{tx - 0.14*ca, 0.68, tz - 0.14*sa},
			0.055, 0.022, 8,
		)
	}

	// Rear stepped marble approach staircase (-Z side) with cheek walls.
	steps := 6
	stepW := 3.60
	stepD := 1.40 / float64(steps)
	stepH := platH / float64(steps)
	for s := range steps {
		zFront := cz - float64(steps-1-s)*stepD
		zBack := cz - float64(steps-s)*stepD
		yTop := float64(s+1) * stepH
		bs.carraraMarble.AddBox(-stepW*0.5, stepW*0.5, 0.0, yTop, zBack, zFront)
	}
	// Flanking stair cheek walls.
	for _, side := range []float64{-1, 1} {
		wx0 := side * (stepW * 0.5)
		wx1 := side * (stepW*0.5 + 0.32)
		if wx0 > wx1 {
			wx0, wx1 = wx1, wx0
		}
		bs.travertineLimestone.AddBox(wx0, wx1, 0.0, platH+0.12, cz-1.45, cz+0.05)
	}

	// Stone balustrade along the curved platform edge (leaving center speaking opening).
	balH := 0.82
	for _, arc := range [][2]float64{{0.08, 1.18}, {math.Pi - 1.18, math.Pi - 0.08}} {
		bs.carraraMarble.addArcWallY(0, cz, platH+balH-0.12, platH+balH, rOuter-0.34, rOuter-0.06, arc[0], arc[1], 8)
		count := 5
		for k := range count {
			ang := arc[0] + (arc[1]-arc[0])*float64(k)/float64(count-1)
			bx, bz := (rOuter-0.20)*math.Cos(ang), cz+(rOuter-0.20)*math.Sin(ang)
			bs.carraraMarble.AddCylinderY(bx, bz, platH, platH+balH-0.12, 0.085, 0.070, 10)
		}
	}

	// Central marble orator's lectern with crimson imperial drape.
	lecZ := cz + rOuter - 0.55
	bs.carraraMarble.AddBox(-0.56, 0.56, platH, platH+1.05, lecZ-0.34, lecZ+0.34)
	bs.carraraMarble.AddBox(-0.64, 0.64, platH+1.05, platH+1.16, lecZ-0.40, lecZ+0.40)
	bs.imperialCrimson.AddBox(-0.42, 0.42, platH+0.18, platH+1.04, lecZ+0.33, lecZ+0.38)
	bs.burnishedBronze.AddEllipsoid(0, platH+0.64, lecZ+0.39, 0.14, 0.14, 0.04, 5, 10)

	// Two flanking bronze tripod braziers on the rostra terrace.
	clsmAddBrazier(bs, -1.65, cz+1.60, platH, 0.85)
	clsmAddBrazier(bs, 1.65, cz+1.60, platH, 0.85)
}

// clsmBuildAqueductBay generates a towering double-tier stone Roman aqueduct bridge span
// with semicircular arches and upper water channel.
func clsmBuildAqueductBay(bs *clsmBuilders, _ *clsmRNG) {
	w := 9.60
	d := 2.80
	hw, hd := w*0.5, d*0.5

	// Three heavy lower travertine piers with triangular cutwater bases.
	pierXs := []float64{-4.10, 0.0, 4.10}
	pierW := 1.40
	spring1 := 3.60
	archR1 := (4.10 - pierW) * 0.5 // 1.35m
	ledge1 := spring1 + archR1 + 0.55

	for _, px := range pierXs {
		// Stepped pier footing.
		bs.travertineLimestone.AddBox(px-pierW*0.60, px+pierW*0.60, 0.0, 0.55, -hd-0.22, hd+0.22)
		// Main lower pier shaft.
		bs.travertineLimestone.AddBox(px-pierW*0.5, px+pierW*0.5, 0.55, ledge1, -hd, hd)
		// Triangular cutwater buttresses on +Z and -Z faces.
		bs.travertineLimestone.AddFrustumBox(px, hd+0.28, 0.0, 2.20, pierW*0.85, 0.58, pierW*0.42, 0.18)
		bs.travertineLimestone.AddFrustumBox(px, -hd-0.28, 0.0, 2.20, pierW*0.85, 0.58, pierW*0.42, 0.18)
		// Impost capital at springline.
		bs.carraraMarble.AddBox(px-pierW*0.58, px+pierW*0.58, spring1-0.20, spring1+0.04, -hd-0.10, hd+0.10)
	}

	// Two wide lower semicircular arches + marble keystones.
	for _, ax := range []float64{-2.05, 2.05} {
		bs.travertineLimestone.addArchSpanZ(ax, spring1, 0, archR1, archR1+0.42, ledge1, d, 16)
		bs.carraraMarble.AddFrustumBox(ax, hd+0.05, spring1+archR1-0.06, spring1+archR1+0.46, 0.28, 0.22, 0.40, 0.28)
		bs.carraraMarble.AddFrustumBox(ax, -hd-0.05, spring1+archR1-0.06, spring1+archR1+0.46, 0.28, 0.22, 0.40, 0.28)
	}

	// Mid-level stringcourse cornice dividing lower and upper tiers.
	bs.carraraMarble.AddBox(-hw-0.12, hw+0.12, ledge1, ledge1+0.34, -hd-0.20, hd+0.20)

	// Upper tier: four narrower semicircular arches on five slender piers.
	tier2Base := ledge1 + 0.34
	d2 := d * 0.74
	hd2 := d2 * 0.5
	upperSpan := 2.20
	upperPierW := 0.68
	archR2 := (upperSpan - upperPierW) * 0.5 // 0.76m
	spring2 := tier2Base + 1.55
	channelFloor := spring2 + archR2 + 0.44

	for i := range 5 {
		px := -4.40 + float64(i)*upperSpan
		bs.travertineLimestone.AddBox(px-upperPierW*0.5, px+upperPierW*0.5, tier2Base, channelFloor, -hd2, hd2)
		bs.carraraMarble.AddBox(px-upperPierW*0.58, px+upperPierW*0.58, spring2-0.14, spring2+0.03, -hd2-0.06, hd2+0.06)
	}
	for i := range 4 {
		ax := -3.30 + float64(i)*upperSpan
		bs.travertineLimestone.addArchSpanZ(ax, spring2, 0, archR2, archR2+0.30, channelFloor, d2, 14)
	}

	// Crown cornice and open U-shaped stone specus (water channel).
	bs.carraraMarble.AddBox(-hw-0.06, hw+0.06, channelFloor, channelFloor+0.24, -hd2-0.18, hd2+0.18)
	specusBase := channelFloor + 0.24
	specusTop := specusBase + 0.96
	wallT := 0.30
	// Channel floor and side walls.
	bs.mosaicDark.AddBox(-hw, hw, specusBase, specusBase+0.14, -hd2+wallT, hd2-wallT)
	bs.travertineLimestone.AddBox(-hw, hw, specusBase, specusTop, hd2-wallT, hd2)
	bs.travertineLimestone.AddBox(-hw, hw, specusBase, specusTop, -hd2, -hd2+wallT)
	bs.carraraMarble.AddBox(-hw-0.04, hw+0.04, specusTop, specusTop+0.14, hd2-wallT-0.04, hd2+0.06)
	bs.carraraMarble.AddBox(-hw-0.04, hw+0.04, specusTop, specusTop+0.14, -hd2-0.06, -hd2+wallT+0.04)

	// Translucent flowing aqueduct water filling the specus channel.
	bs.aqueductWater.AddBox(-hw+0.04, hw-0.04, specusBase+0.14, specusTop-0.18, -hd2+wallT+0.02, hd2-wallT-0.02)

	// Bronze sluice gate frame & oak inspection catwalk brackets on the upper channel.
	bs.burnishedBronze.AddBox(-0.18, 0.18, specusBase+0.14, specusTop+0.42, hd2-wallT-0.06, hd2+0.06)
	bs.burnishedBronze.AddBox(-0.18, 0.18, specusBase+0.14, specusTop+0.42, -hd2-0.06, -hd2+wallT+0.06)
	bs.burnishedBronze.AddBox(-0.14, 0.14, specusTop+0.30, specusTop+0.44, -hd2-0.06, hd2+0.06)
	bs.agedOak.AddBox(-1.40, 1.40, specusBase-0.08, specusBase+0.02, hd2+0.06, hd2+0.46)
}

// clsmBuildRomanForum generates a complete curated imperial forum vignette combining a triumphal arch,
// corinthian colonnade, marble rostra, mosaic plinth, and chariot prop on a paved piazza.
func clsmBuildRomanForum(bs *clsmBuilders, rng *clsmRNG) {
	// Stepped travertine & marble piazza floor with dark mosaic border and red porphyry runner.
	bs.travertineLimestone.AddBox(-9.0, 9.0, 0.0, 0.24, -9.0, 9.0)
	bs.carraraMarble.AddBox(-8.4, 8.4, 0.24, 0.34, -8.4, 8.4)
	// Dark mosaic perimeter frame & red porphyry processional axis.
	bs.mosaicDark.AddBox(-7.8, 7.8, 0.34, 0.37, -7.8, -7.2)
	bs.mosaicDark.AddBox(-7.8, 7.8, 0.34, 0.37, 7.2, 7.8)
	bs.mosaicDark.AddBox(-7.8, -7.2, 0.34, 0.37, -7.2, 7.2)
	bs.mosaicDark.AddBox(7.2, 7.8, 0.34, 0.37, -7.2, 7.2)
	bs.redPorphyry.AddBox(-1.55, 1.55, 0.34, 0.38, -6.2, 6.8)

	floorY := 0.34

	// 1. Monumental triumphal arch anchoring the north end of the forum (-Z).
	var arch clsmBuilders
	clsmBuildTriumphalArch(&arch, rng)
	arch.Translate(0, floorY, -5.80)
	bs.InternalAppendFrom(&arch)

	// 2. Flanking Corinthian colonnade (two columns on west, two on east) topped with marble architraves.
	for _, sx := range []float64{-6.60, 6.60} {
		for _, sz := range []float64{-0.80, 3.80} {
			var col clsmBuilders
			clsmBuildCorinthianColumn(&col, rng)
			col.Translate(sx, floorY, sz)
			bs.InternalAppendFrom(&col)
		}
		// Linking marble architrave lintel spanning each colonnade pair.
		bs.travertineLimestone.AddBox(sx-0.68, sx+0.68, floorY+6.40, floorY+6.88, -1.65, 4.65)
		bs.carraraMarble.AddBox(sx-0.80, sx+0.80, floorY+6.88, floorY+7.12, -1.80, 4.80)
	}

	// 3. Senatorial marble rostra positioned along the west-center terrace facing the piazza.
	var rostra clsmBuilders
	clsmBuildMarbleRostra(&rostra, rng)
	rostra.RotateY(0.52)
	rostra.Translate(-3.40, floorY, 1.65)
	bs.InternalAppendFrom(&rostra)

	// 4. Octagonal mosaic plinth centerpiece in the eastern piazza.
	var plinth clsmBuilders
	clsmBuildMosaicPlinth(&plinth, rng)
	plinth.Translate(3.35, floorY, 0.45)
	bs.InternalAppendFrom(&plinth)

	// 5. Ceremonial Roman chariot prop parked at an inviting hero angle in the southern foreground.
	var chariot clsmBuilders
	clsmBuildChariotProp(&chariot, rng)
	chariot.RotateY(-0.58)
	chariot.Translate(2.55, floorY, 5.40)
	bs.InternalAppendFrom(&chariot)

	// 6. Forecourt ceremonial bronze braziers framing the southern entrance.
	clsmAddBrazier(bs, -2.40, 7.10, floorY, 1.05)
	clsmAddBrazier(bs, 2.40, 7.10, floorY, 1.05)
}

// BuildColosseum builds a deterministic Classical Roman Forum, Aqueduct, or Colosseum prop asset.
func BuildColosseum(opts ColosseumOptions) (*scenemodel.Built, ColosseumReport, error) {
	norm, err := clsmNormalizeOptions(opts)
	if err != nil {
		return nil, ColosseumReport{}, err
	}

	rng := clsmNewRNG(norm.seed)
	var bs clsmBuilders

	switch norm.preset {
	case ColosseumTypeRomanArch:
		clsmBuildRomanArch(&bs, rng)
	case ColosseumTypeCorinthianColumn:
		clsmBuildCorinthianColumn(&bs, rng)
	case ColosseumTypeTriumphalArch:
		clsmBuildTriumphalArch(&bs, rng)
	case ColosseumTypeChariotProp:
		clsmBuildChariotProp(&bs, rng)
	case ColosseumTypeMosaicPlinth:
		clsmBuildMosaicPlinth(&bs, rng)
	case ColosseumTypeMarbleRostra:
		clsmBuildMarbleRostra(&bs, rng)
	case ColosseumTypeAqueductBay:
		clsmBuildAqueductBay(&bs, rng)
	case ColosseumTypeRomanForum:
		clsmBuildRomanForum(&bs, rng)
	default:
		return nil, ColosseumReport{}, fmt.Errorf("unknown colosseum type %q", norm.preset)
	}

	// Compute raw bounds to apply optional dimension scaling and guarantee flush Y = 0 grounding.
	rawMinY := math.Inf(1)
	for _, b := range clsmAllBuilders(&bs) {
		for _, p := range b.Pos {
			if float64(p.Y) < rawMinY {
				rawMinY = float64(p.Y)
			}
		}
	}
	if math.IsInf(rawMinY, 1) {
		return nil, ColosseumReport{}, fmt.Errorf("scene: colosseum %q produced no geometry", norm.preset)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth
	dy := -rawMinY * sy

	for _, b := range clsmAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type clsmSlot struct {
		name    string
		builder *clsmMeshBuilder
		mat     clsmMatDef
	}
	slots := []clsmSlot{
		{name: "carrara_marble", builder: &bs.carraraMarble, mat: pal.carraraMarble},
		{name: "travertine_limestone", builder: &bs.travertineLimestone, mat: pal.travertineLimestone},
		{name: "red_porphyry", builder: &bs.redPorphyry, mat: pal.redPorphyry},
		{name: "imperial_crimson", builder: &bs.imperialCrimson, mat: pal.imperialCrimson},
		{name: "burnished_bronze", builder: &bs.burnishedBronze, mat: pal.burnishedBronze},
		{name: "aged_oak", builder: &bs.agedOak, mat: pal.agedOak},
		{name: "mosaic_dark", builder: &bs.mosaicDark, mat: pal.mosaicDark},
		{name: "aqueduct_water", builder: &bs.aqueductWater, mat: pal.aqueductWater},
		{name: "brazier_glow", builder: &bs.brazierGlow, mat: pal.brazierGlow},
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
			return nil, ColosseumReport{}, fmt.Errorf("scene: colosseum %s %s tangents: %w", norm.preset, sl.name, err)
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
		if sl.mat.emissive.X > 0 || sl.mat.emissive.Y > 0 || sl.mat.emissive.Z > 0 {
			hasEmissive = true
		}

		mat := scenemodel.Material{
			Name:        sl.name,
			BaseColor:   sl.mat.color,
			Roughness:   sl.mat.roughness,
			Metallic:    sl.mat.metallic,
			Emissive:    sl.mat.emissive,
			AlphaMode:   sl.mat.alphaMode,
			DoubleSided: sl.mat.doubleSided,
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
		return nil, ColosseumReport{}, fmt.Errorf("scene: colosseum %q produced no geometry", norm.preset)
	}

	nodeName := "colosseum_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, ColosseumReport{}, err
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

	report := ColosseumReport{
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

// BuildColosseumSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated Classical Roman
// GLB asset under Mediterranean sky and warm brazier accent lighting with hero camera framing.
func BuildColosseumSceneDoc(glbRelPath string, report ColosseumReport) *sceneformat.SceneDoc {
	pal, ok := clsmResolvePalette(report.Style)
	if !ok {
		pal, _ = clsmResolvePalette(DefaultColosseumStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.4, radius*2.55)

	az := 0.54
	el := 0.30
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.75, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := clsmLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(120.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.80)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "colosseum_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    clsmRoundF32(camX),
			Y:    clsmRoundF32(camY),
			PosZ: clsmRoundF32(camZ),
			RotX: clsmRoundF32(camPitch),
			RotY: clsmRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "mediterranean_sun",
			Name: "Mediterranean Sun",
			X:    clsmRoundF32(cx - dist*0.65),
			Y:    clsmRoundF32(cy + dist*1.18),
			PosZ: clsmRoundF32(cz + dist*0.56),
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
			ID:   "forum_rim",
			Name: "Forum Sky Rim",
			X:    clsmRoundF32(cx + dist*0.78),
			Y:    clsmRoundF32(cy + dist*0.52),
			PosZ: clsmRoundF32(cz - dist*0.78),
			RotX: -0.36,
			RotY: 2.34,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "brazier_accent",
			Name: "Roman Brazier Accent",
			X:    clsmRoundF32(cx + spanX*0.24),
			Y:    clsmRoundF32(max(1.1, spanY*0.44)),
			PosZ: clsmRoundF32(cz + spanZ*0.28),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     clsmRoundF32(max(6.0, radius*3.2)),
			},
		},
		{
			ID:    modelID,
			Name:  "Colosseum " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Roman Forum - " + report.Type,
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

// BuildColosseumSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated Classical Roman architecture or prop asset.
func BuildColosseumSceneYAML(glbRelPath string, report ColosseumReport) ([]byte, error) {
	doc := BuildColosseumSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate colosseum scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode colosseum scene: %w", err)
	}
	return raw, nil
}

func clsmLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(clsmClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func clsmRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
