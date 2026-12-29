package scenevfx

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

// Supported procedural medieval watermill prop presets for BuildWatermill.
const (
	WatermillTypePaddleWheel     = "paddle-wheel"
	WatermillTypeMillstoneHopper = "millstone-hopper"
	WatermillTypeSluiceGate      = "sluice-gate"
	WatermillTypeWaterFlume      = "water-flume"
	WatermillTypeFlourSackPallet = "flour-sack-pallet"
	WatermillTypeGrainHoist      = "grain-hoist"
	WatermillTypeMillGearbox     = "mill-gearbox"
	WatermillTypeTimberWatermill = "timber-watermill"
)

// Supported regional material styles for BuildWatermill.
const (
	WatermillStyleCotswoldOak  = "cotswold-oak"
	WatermillStyleAlpineSpruce = "alpine-spruce"
	WatermillStyleMossyGranite = "mossy-granite"
	WatermillStyleBlackForest  = "black-forest"
)

// Default parameters for procedural watermill prop generation.
const (
	DefaultWatermillType  = WatermillTypePaddleWheel
	DefaultWatermillStyle = WatermillStyleCotswoldOak
	DefaultWatermillSeed  = int64(1)
)

// WatermillTypes returns all 8 supported watermill prop preset names in canonical order.
func WatermillTypes() []string {
	return []string{
		WatermillTypePaddleWheel,
		WatermillTypeMillstoneHopper,
		WatermillTypeSluiceGate,
		WatermillTypeWaterFlume,
		WatermillTypeFlourSackPallet,
		WatermillTypeGrainHoist,
		WatermillTypeMillGearbox,
		WatermillTypeTimberWatermill,
	}
}

// WatermillStyles returns all 4 supported watermill material style names in canonical order.
func WatermillStyles() []string {
	return []string{
		WatermillStyleCotswoldOak,
		WatermillStyleAlpineSpruce,
		WatermillStyleMossyGranite,
		WatermillStyleBlackForest,
	}
}

// WatermillOptions configures procedural medieval timber watermill prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, outward unit normals,
// world-scale UVs, tangents, and multi-material PBR slots.
type WatermillOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// WatermillReport summarizes a generated procedural watermill prop asset.
type WatermillReport struct {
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

type wtmlMatDef struct {
	color       math3d.Vec4
	roughness   float32
	metallic    float32
	emissive    math3d.Vec3
	alphaMode   render3d.AlphaMode
	doubleSided bool
}

type wtmlPalette struct {
	weatheredOak     wtmlMatDef
	riverStone       wtmlMatDef
	graniteMillstone wtmlMatDef
	forgedIron       wtmlMatDef
	burlapSack       wtmlMatDef
	flourCream       wtmlMatDef
	wetMoss          wtmlMatDef
	millraceWater    wtmlMatDef
	lanternGlass     wtmlMatDef

	skyZenith  string
	skyHorizon string
	skyGround  string
	ambientHex string
	keyHex     string
	rimHex     string
	pointHex   string
	fogHex     string
	ambInt     float32
	iblInt     float32
	keyInt     float32
	rimInt     float32
	pointInt   float32
	exposure   float32
	fogDensity float32
}

type wtmlResolvedOpts struct {
	assetType string
	style     string
	width     float64
	depth     float64
	height    float64
	seed      int64
	palette   wtmlPalette
}

func wtmlDefaultDims(assetType string) (w, d, h float64, ok bool) {
	switch assetType {
	case WatermillTypePaddleWheel:
		return 2.2, 4.4, 4.5, true
	case WatermillTypeMillstoneHopper:
		return 2.3, 2.2, 2.45, true
	case WatermillTypeSluiceGate:
		return 3.2, 1.9, 3.4, true
	case WatermillTypeWaterFlume:
		return 6.2, 1.8, 3.3, true
	case WatermillTypeFlourSackPallet:
		return 2.1, 1.7, 1.55, true
	case WatermillTypeGrainHoist:
		return 2.6, 3.3, 4.6, true
	case WatermillTypeMillGearbox:
		return 2.6, 2.5, 2.6, true
	case WatermillTypeTimberWatermill:
		return 11.8, 9.6, 7.6, true
	default:
		return 0, 0, 0, false
	}
}

func wtmlHexColor(hex string, alpha float32) math3d.Vec4 {
	hex = strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(hex) != 6 {
		return math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: alpha}
	}
	parseByte := func(s string) float32 {
		var v uint8
		for i := range 2 {
			v <<= 4
			c := s[i]
			switch {
			case c >= '0' && c <= '9':
				v |= c - '0'
			case c >= 'a' && c <= 'f':
				v |= c - 'a' + 10
			case c >= 'A' && c <= 'F':
				v |= c - 'A' + 10
			}
		}
		f := float64(v) / 255.0
		if f <= 0.04045 {
			return float32(f / 12.92)
		}
		return float32(math.Pow((f+0.055)/1.055, 2.4))
	}
	return math3d.Vec4{
		X: parseByte(hex[0:2]),
		Y: parseByte(hex[2:4]),
		Z: parseByte(hex[4:6]),
		W: alpha,
	}
}

func wtmlResolvePalette(style string) (wtmlPalette, bool) {
	switch style {
	case WatermillStyleCotswoldOak:
		return wtmlPalette{
			weatheredOak:     wtmlMatDef{color: wtmlHexColor("#6b4c32", 1), roughness: 0.83, metallic: 0.0},
			riverStone:       wtmlMatDef{color: wtmlHexColor("#a99672", 1), roughness: 0.89, metallic: 0.0},
			graniteMillstone: wtmlMatDef{color: wtmlHexColor("#848078", 1), roughness: 0.91, metallic: 0.0},
			forgedIron:       wtmlMatDef{color: wtmlHexColor("#2e3136", 1), roughness: 0.44, metallic: 0.88},
			burlapSack:       wtmlMatDef{color: wtmlHexColor("#b99c6e", 1), roughness: 0.94, metallic: 0.0},
			flourCream:       wtmlMatDef{color: wtmlHexColor("#efe5d0", 1), roughness: 0.92, metallic: 0.0},
			wetMoss:          wtmlMatDef{color: wtmlHexColor("#3a592b", 1), roughness: 0.68, metallic: 0.0},
			millraceWater:    wtmlMatDef{color: wtmlHexColor("#3b7c8a", 0.62), roughness: 0.10, metallic: 0.04, alphaMode: render3d.AlphaBlend, doubleSided: true},
			lanternGlass:     wtmlMatDef{color: wtmlHexColor("#ffd275", 1), roughness: 0.24, metallic: 0.0, emissive: math3d.Vec3{X: 2.3, Y: 1.55, Z: 0.58}},
			skyZenith:        "#4c7db3",
			skyHorizon:       "#dfd2b8",
			skyGround:        "#565c43",
			ambientHex:       "#d6ceb8",
			keyHex:           "#ffe7bf",
			rimHex:           "#a4c7e6",
			pointHex:         "#ffc166",
			fogHex:           "#d4cbb6",
			ambInt:           0.44,
			iblInt:           0.56,
			keyInt:           2.45,
			rimInt:           0.76,
			pointInt:         2.25,
			exposure:         1.05,
			fogDensity:       0.008,
		}, true
	case WatermillStyleAlpineSpruce:
		return wtmlPalette{
			weatheredOak:     wtmlMatDef{color: wtmlHexColor("#966c44", 1), roughness: 0.79, metallic: 0.0},
			riverStone:       wtmlMatDef{color: wtmlHexColor("#8e9498", 1), roughness: 0.87, metallic: 0.0},
			graniteMillstone: wtmlMatDef{color: wtmlHexColor("#929497", 1), roughness: 0.90, metallic: 0.0},
			forgedIron:       wtmlMatDef{color: wtmlHexColor("#353b42", 1), roughness: 0.42, metallic: 0.86},
			burlapSack:       wtmlMatDef{color: wtmlHexColor("#c4aa7e", 1), roughness: 0.93, metallic: 0.0},
			flourCream:       wtmlMatDef{color: wtmlHexColor("#f4efe4", 1), roughness: 0.91, metallic: 0.0},
			wetMoss:          wtmlMatDef{color: wtmlHexColor("#456936", 1), roughness: 0.66, metallic: 0.0},
			millraceWater:    wtmlMatDef{color: wtmlHexColor("#2f8ca8", 0.58), roughness: 0.08, metallic: 0.05, alphaMode: render3d.AlphaBlend, doubleSided: true},
			lanternGlass:     wtmlMatDef{color: wtmlHexColor("#ffda82", 1), roughness: 0.22, metallic: 0.0, emissive: math3d.Vec3{X: 2.45, Y: 1.70, Z: 0.68}},
			skyZenith:        "#3972bc",
			skyHorizon:       "#d6e4ef",
			skyGround:        "#50634e",
			ambientHex:       "#d8e2eb",
			keyHex:           "#fff1d6",
			rimHex:           "#aad2f4",
			pointHex:         "#ffca72",
			fogHex:           "#cedce8",
			ambInt:           0.46,
			iblInt:           0.60,
			keyInt:           2.55,
			rimInt:           0.82,
			pointInt:         2.35,
			exposure:         1.06,
			fogDensity:       0.007,
		}, true
	case WatermillStyleMossyGranite:
		return wtmlPalette{
			weatheredOak:     wtmlMatDef{color: wtmlHexColor("#544639", 1), roughness: 0.86, metallic: 0.0},
			riverStone:       wtmlMatDef{color: wtmlHexColor("#686e6b", 1), roughness: 0.91, metallic: 0.0},
			graniteMillstone: wtmlMatDef{color: wtmlHexColor("#737775", 1), roughness: 0.92, metallic: 0.0},
			forgedIron:       wtmlMatDef{color: wtmlHexColor("#3a3430", 1), roughness: 0.52, metallic: 0.80},
			burlapSack:       wtmlMatDef{color: wtmlHexColor("#a99169", 1), roughness: 0.95, metallic: 0.0},
			flourCream:       wtmlMatDef{color: wtmlHexColor("#e4dccb", 1), roughness: 0.93, metallic: 0.0},
			wetMoss:          wtmlMatDef{color: wtmlHexColor("#2c5424", 1), roughness: 0.62, metallic: 0.0},
			millraceWater:    wtmlMatDef{color: wtmlHexColor("#2e6670", 0.66), roughness: 0.11, metallic: 0.04, alphaMode: render3d.AlphaBlend, doubleSided: true},
			lanternGlass:     wtmlMatDef{color: wtmlHexColor("#ffc463", 1), roughness: 0.25, metallic: 0.0, emissive: math3d.Vec3{X: 2.35, Y: 1.48, Z: 0.50}},
			skyZenith:        "#4b6275",
			skyHorizon:       "#b9c4c2",
			skyGround:        "#3d4a3a",
			ambientHex:       "#b8c2be",
			keyHex:           "#f0e4cc",
			rimHex:           "#91b0bd",
			pointHex:         "#ffb858",
			fogHex:           "#b2bdb9",
			ambInt:           0.40,
			iblInt:           0.50,
			keyInt:           2.20,
			rimInt:           0.72,
			pointInt:         2.40,
			exposure:         1.02,
			fogDensity:       0.011,
		}, true
	case WatermillStyleBlackForest:
		return wtmlPalette{
			weatheredOak:     wtmlMatDef{color: wtmlHexColor("#3b281c", 1), roughness: 0.84, metallic: 0.0},
			riverStone:       wtmlMatDef{color: wtmlHexColor("#5e5a55", 1), roughness: 0.90, metallic: 0.0},
			graniteMillstone: wtmlMatDef{color: wtmlHexColor("#6d6b68", 1), roughness: 0.91, metallic: 0.0},
			forgedIron:       wtmlMatDef{color: wtmlHexColor("#23262b", 1), roughness: 0.40, metallic: 0.90},
			burlapSack:       wtmlMatDef{color: wtmlHexColor("#ad8e5e", 1), roughness: 0.94, metallic: 0.0},
			flourCream:       wtmlMatDef{color: wtmlHexColor("#e9dec8", 1), roughness: 0.92, metallic: 0.0},
			wetMoss:          wtmlMatDef{color: wtmlHexColor("#264722", 1), roughness: 0.65, metallic: 0.0},
			millraceWater:    wtmlMatDef{color: wtmlHexColor("#285563", 0.64), roughness: 0.09, metallic: 0.05, alphaMode: render3d.AlphaBlend, doubleSided: true},
			lanternGlass:     wtmlMatDef{color: wtmlHexColor("#ffbe55", 1), roughness: 0.23, metallic: 0.0, emissive: math3d.Vec3{X: 2.55, Y: 1.52, Z: 0.48}},
			skyZenith:        "#2d445c",
			skyHorizon:       "#99a89d",
			skyGround:        "#2c3829",
			ambientHex:       "#a5b0a6",
			keyHex:           "#f7d9a8",
			rimHex:           "#7ea2ba",
			pointHex:         "#ffae48",
			fogHex:           "#8f9e95",
			ambInt:           0.38,
			iblInt:           0.48,
			keyInt:           2.15,
			rimInt:           0.70,
			pointInt:         2.55,
			exposure:         1.03,
			fogDensity:       0.012,
		}, true
	default:
		return wtmlPalette{}, false
	}
}

func wtmlIsPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func wtmlResolveOptions(opts WatermillOptions) (wtmlResolvedOpts, error) {
	assetType := strings.ToLower(strings.TrimSpace(opts.Type))
	if assetType == "" {
		assetType = DefaultWatermillType
	}
	defW, defD, defH, ok := wtmlDefaultDims(assetType)
	if !ok {
		return wtmlResolvedOpts{}, fmt.Errorf("scene: unsupported watermill type %q (want one of: %s)", opts.Type, strings.Join(WatermillTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultWatermillStyle
	}
	pal, ok := wtmlResolvePalette(style)
	if !ok {
		return wtmlResolvedOpts{}, fmt.Errorf("scene: unsupported watermill style %q (want one of: %s)", opts.Style, strings.Join(WatermillStyles(), ", "))
	}

	w := opts.Width
	if w == 0 {
		w = defW
	} else if !wtmlIsPositiveFinite(w) {
		return wtmlResolvedOpts{}, fmt.Errorf("scene: watermill width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defD
	} else if !wtmlIsPositiveFinite(d) {
		return wtmlResolvedOpts{}, fmt.Errorf("scene: watermill depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defH
	} else if !wtmlIsPositiveFinite(h) {
		return wtmlResolvedOpts{}, fmt.Errorf("scene: watermill height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultWatermillSeed
	}

	return wtmlResolvedOpts{
		assetType: assetType,
		style:     style,
		width:     w,
		depth:     d,
		height:    h,
		seed:      seed,
		palette:   pal,
	}, nil
}

// wtmlRNG is a deterministic xorshift64* PRNG for watermill prop variations.
type wtmlRNG struct {
	state uint64
}

func wtmlNewRNG(seed int64) *wtmlRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xfeedfacecafebeef
	}
	return &wtmlRNG{state: s}
}

func (r *wtmlRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *wtmlRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *wtmlRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

// wtmlMeshBuilder accumulates indexed triangle geometry with clean world-scale UVs and outward unit normals.
type wtmlMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func wtmlNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func wtmlCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func wtmlSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func wtmlAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func wtmlScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func wtmlDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func wtmlTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *wtmlMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *wtmlMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := wtmlNormalize3(n)
	i0 := b.AddVertex(p0, nn, wtmlTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, wtmlTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, wtmlTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *wtmlMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := wtmlNormalize3(n)
	i0 := b.AddVertex(p0, nn, wtmlTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, wtmlTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, wtmlTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, wtmlTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

// addBox emits a closed axis-aligned box [x0,x1] x [y0,y1] x [z0,z1].
func (b *wtmlMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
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

// addBeam emits a rectangular beam along segment a->c with cross-section thickness w x h.
func (b *wtmlMeshBuilder) AddBeam(a, c [3]float64, w, h float64) {
	axis := wtmlSub3(c, a)
	length := math.Sqrt(wtmlDot3(axis, axis))
	if length < 1e-6 || w <= 1e-7 || h <= 1e-7 {
		return
	}
	dir := wtmlScale3(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	right := wtmlNormalize3(wtmlCross3(dir, ref))
	up := wtmlNormalize3(wtmlCross3(right, dir))

	hw, hh := w*0.5, h*0.5
	pt := func(base [3]float64, rx, uy float64) [3]float64 {
		return wtmlAdd3(base, wtmlAdd3(wtmlScale3(right, rx), wtmlScale3(up, uy)))
	}

	a0 := pt(a, -hw, -hh)
	a1 := pt(a, hw, -hh)
	a2 := pt(a, hw, hh)
	a3 := pt(a, -hw, hh)

	c0 := pt(c, -hw, -hh)
	c1 := pt(c, hw, -hh)
	c2 := pt(c, hw, hh)
	c3 := pt(c, -hw, hh)

	negDir := wtmlScale3(dir, -1)
	negRight := wtmlScale3(right, -1)
	negUp := wtmlScale3(up, -1)

	b.AddQuad(a0, a3, a2, a1, negDir)
	b.AddQuad(c0, c1, c2, c3, dir)
	b.AddQuad(a0, a1, c1, c0, negUp)
	b.AddQuad(a1, a2, c2, c1, right)
	b.AddQuad(a2, a3, c3, c2, up)
	b.AddQuad(a3, a0, c0, c3, negRight)
}

// addCylinderY emits a closed vertical frustum/cylinder centered at (cx, cz) from y0 (r0) to y1 (r1).
func (b *wtmlMeshBuilder) AddCylinderY(cx, cz, y0, y1, r0, r1 float64, segs int) {
	if y1 <= y0+1e-7 || (r0 <= 1e-7 && r1 <= 1e-7) || segs < 3 {
		return
	}
	dy := y1 - y0
	dr := r0 - r1
	slopeLen := math.Hypot(dy, dr)
	ny := dr / slopeLen
	nr := dy / slopeLen

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(am), math.Sin(am)

		p00 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
		p10 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
		p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
		p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}

		nSide := wtmlNormalize3([3]float64{nr * cm, ny, nr * sm})
		if r1 <= 1e-7 {
			b.AddTri(p10, p00, [3]float64{cx, y1, cz}, nSide)
		} else if r0 <= 1e-7 {
			b.AddTri([3]float64{cx, y0, cz}, p01, p11, nSide)
		} else {
			b.AddQuad(p10, p00, p01, p11, nSide)
		}

		if r1 > 1e-7 {
			b.AddTri([3]float64{cx, y1, cz}, p11, p01, [3]float64{0, 1, 0})
		}
		if r0 > 1e-7 {
			b.AddTri([3]float64{cx, y0, cz}, p00, p10, [3]float64{0, -1, 0})
		}
	}
}

// addCylinderX emits a closed horizontal cylinder/frustum along X from x0 (r0) to x1 (r1) at (cy, cz).
func (b *wtmlMeshBuilder) AddCylinderX(cy, cz, x0, x1, r0, r1 float64, segs int) {
	if x1 <= x0+1e-7 || (r0 <= 1e-7 && r1 <= 1e-7) || segs < 3 {
		return
	}
	dx := x1 - x0
	dr := r0 - r1
	slopeLen := math.Hypot(dx, dr)
	nx := dr / slopeLen
	nr := dx / slopeLen

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(am), math.Sin(am)

		p00 := [3]float64{x0, cy + r0*c0, cz + r0*s0}
		p10 := [3]float64{x0, cy + r0*c1, cz + r0*s1}
		p11 := [3]float64{x1, cy + r1*c1, cz + r1*s1}
		p01 := [3]float64{x1, cy + r1*c0, cz + r1*s0}

		nSide := wtmlNormalize3([3]float64{nx, nr * cm, nr * sm})
		b.AddQuad(p00, p10, p11, p01, nSide)

		if r1 > 1e-7 {
			b.AddTri([3]float64{x1, cy, cz}, p01, p11, [3]float64{1, 0, 0})
		}
		if r0 > 1e-7 {
			b.AddTri([3]float64{x0, cy, cz}, p10, p00, [3]float64{-1, 0, 0})
		}
	}
}

// addRingY emits a closed hollow cylindrical ring around Y from y0 to y1 with radii rIn..rOut.
func (b *wtmlMeshBuilder) AddRingY(cx, cz, y0, y1, rIn, rOut float64, segs int) {
	if y1 <= y0+1e-7 || rOut <= rIn+1e-7 || segs < 3 {
		return
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(am), math.Sin(am)

		o00 := [3]float64{cx + rOut*c0, y0, cz + rOut*s0}
		o10 := [3]float64{cx + rOut*c1, y0, cz + rOut*s1}
		o11 := [3]float64{cx + rOut*c1, y1, cz + rOut*s1}
		o01 := [3]float64{cx + rOut*c0, y1, cz + rOut*s0}

		i00 := [3]float64{cx + rIn*c0, y0, cz + rIn*s0}
		i10 := [3]float64{cx + rIn*c1, y0, cz + rIn*s1}
		i11 := [3]float64{cx + rIn*c1, y1, cz + rIn*s1}
		i01 := [3]float64{cx + rIn*c0, y1, cz + rIn*s0}

		b.AddQuad(o10, o00, o01, o11, [3]float64{cm, 0, sm})
		b.AddQuad(i00, i10, i11, i01, [3]float64{-cm, 0, -sm})
		b.AddQuad(o01, i01, i11, o11, [3]float64{0, 1, 0})
		b.AddQuad(o10, i10, i00, o00, [3]float64{0, -1, 0})
	}
}

// addRingX emits a closed hollow cylindrical ring around X from x0 to x1 with radii rIn..rOut.
func (b *wtmlMeshBuilder) AddRingX(cy, cz, x0, x1, rIn, rOut float64, segs int) {
	if x1 <= x0+1e-7 || rOut <= rIn+1e-7 || segs < 3 {
		return
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(am), math.Sin(am)

		o00 := [3]float64{x0, cy + rOut*c0, cz + rOut*s0}
		o10 := [3]float64{x0, cy + rOut*c1, cz + rOut*s1}
		o11 := [3]float64{x1, cy + rOut*c1, cz + rOut*s1}
		o01 := [3]float64{x1, cy + rOut*c0, cz + rOut*s0}

		i00 := [3]float64{x0, cy + rIn*c0, cz + rIn*s0}
		i10 := [3]float64{x0, cy + rIn*c1, cz + rIn*s1}
		i11 := [3]float64{x1, cy + rIn*c1, cz + rIn*s1}
		i01 := [3]float64{x1, cy + rIn*c0, cz + rIn*s0}

		b.AddQuad(o00, o10, o11, o01, [3]float64{0, cm, sm})
		b.AddQuad(i10, i00, i01, i11, [3]float64{0, -cm, -sm})
		b.AddQuad(o01, o11, i11, i01, [3]float64{1, 0, 0})
		b.AddQuad(o10, o00, i00, i10, [3]float64{-1, 0, 0})
	}
}

// addEllipsoid emits a smooth UV ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func (b *wtmlMeshBuilder) AddEllipsoid(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 || rings < 2 || segs < 3 {
		return
	}
	pt := func(phi, theta float64) ([3]float64, [3]float64) {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		p := [3]float64{cx + rx*sp*ct, cy + ry*cp, cz + rz*sp*st}
		n := wtmlNormalize3([3]float64{(sp * ct) / rx, cp / ry, (sp * st) / rz})
		return p, n
	}
	for r := range rings {
		p0 := math.Pi * float64(r) / float64(rings)
		p1 := math.Pi * float64(r+1) / float64(rings)
		for s := range segs {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			a, na := pt(p0, t0)
			bPt, nb := pt(p0, t1)
			c, nc := pt(p1, t1)
			d, nd := pt(p1, t0)
			nAvg := wtmlNormalize3([3]float64{
				na[0] + nb[0] + nc[0] + nd[0],
				na[1] + nb[1] + nc[1] + nd[1],
				na[2] + nb[2] + nc[2] + nd[2],
			})
			if r == 0 {
				b.AddTri(a, c, d, nAvg)
			} else if r == rings-1 {
				b.AddTri(a, bPt, d, nAvg)
			} else {
				b.AddQuad(a, bPt, c, d, nAvg)
			}
		}
	}
}

// addConvexPrismZ extrudes a CCW 2D profile [(x,y)...] along Z from z0 to z1.
func (b *wtmlMeshBuilder) AddConvexPrismZ(profile [][2]float64, z0, z1 float64) {
	n := len(profile)
	if n < 3 || z1 <= z0+1e-7 {
		return
	}
	p0f := [3]float64{profile[0][0], profile[0][1], z1}
	p0b := [3]float64{profile[0][0], profile[0][1], z0}
	for i := 1; i < n-1; i++ {
		p1f := [3]float64{profile[i][0], profile[i][1], z1}
		p2f := [3]float64{profile[i+1][0], profile[i+1][1], z1}
		b.AddTri(p0f, p1f, p2f, [3]float64{0, 0, 1})

		p1b := [3]float64{profile[i][0], profile[i][1], z0}
		p2b := [3]float64{profile[i+1][0], profile[i+1][1], z0}
		b.AddTri(p0b, p2b, p1b, [3]float64{0, 0, -1})
	}
	for i := range n {
		j := (i + 1) % n
		ax, ay := profile[i][0], profile[i][1]
		bx, by := profile[j][0], profile[j][1]
		ex, ey := bx-ax, by-ay
		nSide := wtmlNormalize3([3]float64{ey, -ex, 0})
		b.AddQuad(
			[3]float64{ax, ay, z1},
			[3]float64{ax, ay, z0},
			[3]float64{bx, by, z0},
			[3]float64{bx, by, z1},
			nSide,
		)
	}
}

type wtmlBuilders struct {
	weatheredOak     wtmlMeshBuilder
	riverStone       wtmlMeshBuilder
	graniteMillstone wtmlMeshBuilder
	forgedIron       wtmlMeshBuilder
	burlapSack       wtmlMeshBuilder
	flourCream       wtmlMeshBuilder
	wetMoss          wtmlMeshBuilder
	millraceWater    wtmlMeshBuilder
	lanternGlass     wtmlMeshBuilder
}

// BuildWatermill generates a deterministic, y=0 grounded procedural medieval timber watermill
// prop with multi-material PBR slots, clean outward unit normals, UVs, and glTF tangents.
func BuildWatermill(opts WatermillOptions) (*scenemodel.Built, WatermillReport, error) {
	norm, err := wtmlResolveOptions(opts)
	if err != nil {
		return nil, WatermillReport{}, err
	}

	rng := wtmlNewRNG(norm.seed)
	var wb wtmlBuilders

	switch norm.assetType {
	case WatermillTypePaddleWheel:
		wtmlBuildPaddleWheel(&wb, norm.width, norm.depth, norm.height, rng)
	case WatermillTypeMillstoneHopper:
		wtmlBuildMillstoneHopper(&wb, norm.width, norm.depth, norm.height, rng)
	case WatermillTypeSluiceGate:
		wtmlBuildSluiceGate(&wb, norm.width, norm.depth, norm.height, rng)
	case WatermillTypeWaterFlume:
		wtmlBuildWaterFlume(&wb, norm.width, norm.depth, norm.height, rng)
	case WatermillTypeFlourSackPallet:
		wtmlBuildFlourSackPallet(&wb, norm.width, norm.depth, norm.height, rng)
	case WatermillTypeGrainHoist:
		wtmlBuildGrainHoist(&wb, norm.width, norm.depth, norm.height, rng)
	case WatermillTypeMillGearbox:
		wtmlBuildMillGearbox(&wb, norm.width, norm.depth, norm.height, rng)
	case WatermillTypeTimberWatermill:
		wtmlBuildTimberWatermill(&wb, norm.width, norm.depth, norm.height, rng)
	}

	type wtmlSlot struct {
		name    string
		builder *wtmlMeshBuilder
		mat     wtmlMatDef
	}
	pal := norm.palette
	slots := []wtmlSlot{
		{name: "weathered_oak", builder: &wb.weatheredOak, mat: pal.weatheredOak},
		{name: "river_stone", builder: &wb.riverStone, mat: pal.riverStone},
		{name: "granite_millstone", builder: &wb.graniteMillstone, mat: pal.graniteMillstone},
		{name: "forged_iron", builder: &wb.forgedIron, mat: pal.forgedIron},
		{name: "burlap_sack", builder: &wb.burlapSack, mat: pal.burlapSack},
		{name: "flour_cream", builder: &wb.flourCream, mat: pal.flourCream},
		{name: "wet_moss", builder: &wb.wetMoss, mat: pal.wetMoss},
		{name: "millrace_water", builder: &wb.millraceWater, mat: pal.millraceWater},
		{name: "lantern_glass", builder: &wb.lanternGlass, mat: pal.lanternGlass},
	}

	// Enforce exact Y=0 ground alignment across all material builders.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, p := range sl.builder.Pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-6 {
		shiftY := float32(-minY)
		for _, sl := range slots {
			for i := range sl.builder.Pos {
				sl.builder.Pos[i].Y += shiftY
			}
		}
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
			return nil, WatermillReport{}, fmt.Errorf("scene: watermill %s %s tangents: %w", norm.assetType, sl.name, err)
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
		return nil, WatermillReport{}, fmt.Errorf("scene: watermill %q produced no geometry", norm.assetType)
	}

	nodeName := "watermill_" + strings.ReplaceAll(norm.assetType, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, WatermillReport{}, err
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

	report := WatermillReport{
		Type:        norm.assetType,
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

func wtmlRoundF32(v float64) float32 {
	return float32(math.Round(v*1000) / 1000)
}

func wtmlLookAtEuler(fromX, fromY, fromZ, toX, toY, toZ float64) (pitch, yaw float64) {
	dx := toX - fromX
	dy := toY - fromY
	dz := toZ - fromZ
	horiz := math.Hypot(dx, dz)
	if horiz < 1e-6 {
		return 0, 0
	}
	yaw = math.Atan2(-dx, -dz)
	pitch = math.Atan2(dy, horiz)
	return pitch, yaw
}

// BuildWatermillSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated medieval
// watermill GLB asset with riverside daylight lighting and hero camera framing.
func BuildWatermillSceneDoc(glbRelPath string, report WatermillReport) *sceneformat.SceneDoc {
	pal, ok := wtmlResolvePalette(report.Style)
	if !ok {
		pal, _ = wtmlResolvePalette(DefaultWatermillStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.4, radius*2.7)

	az := 0.52
	el := 0.26
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.7, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := wtmlLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(140.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.78)
	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "watermill_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    wtmlRoundF32(camX),
			Y:    wtmlRoundF32(camY),
			PosZ: wtmlRoundF32(camZ),
			RotX: wtmlRoundF32(camPitch),
			RotY: wtmlRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "millrace_sun",
			Name: "Riverside Sun Key",
			X:    wtmlRoundF32(cx - dist*0.70),
			Y:    wtmlRoundF32(cy + dist*1.10),
			PosZ: wtmlRoundF32(cz + dist*0.60),
			RotX: -0.74,
			RotY: -0.64,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "valley_rim",
			Name: "Valley Sky Rim",
			X:    wtmlRoundF32(cx + dist*0.78),
			Y:    wtmlRoundF32(cy + dist*0.50),
			PosZ: wtmlRoundF32(cz - dist*0.78),
			RotX: -0.30,
			RotY: 2.35,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "mill_lantern",
			Name: "Oil Lantern Glow",
			X:    wtmlRoundF32(cx + spanX*0.24),
			Y:    wtmlRoundF32(max(0.9, spanY*0.42)),
			PosZ: wtmlRoundF32(cz + spanZ*0.36),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     wtmlRoundF32(max(6.0, radius*2.8)),
			},
		},
		{
			ID:    modelID,
			Name:  "Watermill " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Medieval Watermill - " + report.Type,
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

// BuildWatermillSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated medieval watermill asset.
func BuildWatermillSceneYAML(glbRelPath string, report WatermillReport) ([]byte, error) {
	if strings.TrimSpace(glbRelPath) == "" {
		return nil, fmt.Errorf("scene: watermill scene model path cannot be empty")
	}
	doc := BuildWatermillSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate watermill scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode watermill scene: %w", err)
	}
	return raw, nil
}

// wtmlAddLantern emits a forged-iron oil lantern with warm emissive glass hanging at (cx, cy, cz).
func wtmlAddLantern(wb *wtmlBuilders, cx, cy, cz, scale float64) {
	r := 0.11 * scale
	h := 0.28 * scale
	wb.forgedIron.AddCylinderY(cx, cz, cy-h*0.5-0.04*scale, cy-h*0.5, r*1.15, r*0.95, 8)
	wb.lanternGlass.AddCylinderY(cx, cz, cy-h*0.5, cy+h*0.5, r*0.82, r*0.88, 8)
	wb.forgedIron.AddCylinderY(cx, cz, cy+h*0.5, cy+h*0.5+0.09*scale, r*1.22, r*0.24, 8)
	wb.forgedIron.AddCylinderY(cx, cz, cy+h*0.5+0.09*scale, cy+h*0.5+0.15*scale, 0.025*scale, 0.025*scale, 6)
	for i := range 4 {
		ang := float64(i) * math.Pi * 0.5
		px := cx + r*0.92*math.Cos(ang)
		pz := cz + r*0.92*math.Sin(ang)
		wb.forgedIron.AddCylinderY(px, pz, cy-h*0.5, cy+h*0.5, 0.014*scale, 0.014*scale, 6)
	}
}

// wtmlAddSack emits a plump burlap flour sack centered at (cx, cz) resting on y0.
func wtmlAddSack(wb *wtmlBuilders, cx, y0, cz, rx, ry, rz float64, openFlour bool) {
	wb.burlapSack.AddEllipsoid(cx, y0+ry, cz, rx, ry, rz, 8, 12)
	if openFlour {
		wb.burlapSack.AddRingY(cx, cz, y0+ry*1.55, y0+ry*1.85, rx*0.58, rx*0.74, 12)
		wb.flourCream.AddEllipsoid(cx, y0+ry*1.72, cz, rx*0.60, ry*0.30, rz*0.60, 6, 10)
	} else {
		// Cinched twine collar and gathered top ear.
		wb.forgedIron.AddRingY(cx, cz, y0+ry*1.76, y0+ry*1.86, rx*0.24, rx*0.34, 10)
		wb.burlapSack.AddCylinderY(cx, cz, y0+ry*1.82, y0+ry*2.12, rx*0.24, rx*0.36, 10)
	}
}

// ============================================================================
// Preset 1: paddle-wheel
// Overshot timber paddle wheel mounted on mossy river-stone pillow-block piers
// over a stone-lined tailrace with translucent flowing millrace water.
// ============================================================================

func wtmlBuildPaddleWheel(wb *wtmlBuilders, w, d, h float64, rng *wtmlRNG) {
	hw, hd := w*0.5, d*0.5
	chanW := w * 0.54
	hChanW := chanW * 0.5
	wheelR := min(d*0.44, (h-0.45)*0.48)
	axleY := wheelR + 0.42
	wheelW := chanW * 0.72
	hWheelW := wheelW * 0.5

	// 1. Grounded stone tailrace bed, flanking river-stone piers, and translucent water.
	bedH := 0.24
	wb.riverStone.AddBox(-hw, hw, 0, bedH, -hd, hd)
	pierTopY := axleY - 0.14
	pierZ := min(0.72, d*0.18)
	// Left and right stone cheeks + bearing piers.
	wb.riverStone.AddBox(-hw, -hChanW, bedH, pierTopY*0.48, -hd, hd)
	wb.riverStone.AddBox(hChanW, hw, bedH, pierTopY*0.48, -hd, hd)
	wb.riverStone.AddBox(-hw, -hChanW, bedH, pierTopY, -pierZ, pierZ)
	wb.riverStone.AddBox(hChanW, hw, bedH, pierTopY, -pierZ, pierZ)
	// Carved stone capstone slabs under the axle bearings.
	wb.graniteMillstone.AddBox(-hw-0.04, -hChanW+0.03, pierTopY, pierTopY+0.12, -pierZ-0.04, pierZ+0.04)
	wb.graniteMillstone.AddBox(hChanW-0.03, hw+0.04, pierTopY, pierTopY+0.12, -pierZ-0.04, pierZ+0.04)

	// Wet dark moss patches hugging the waterline along the stone cheeks.
	wb.wetMoss.AddBox(-hChanW-0.03, -hChanW+0.05, bedH+0.12, bedH+0.44, -hd*0.86, hd*0.82)
	wb.wetMoss.AddBox(hChanW-0.05, hChanW+0.03, bedH+0.12, bedH+0.42, -hd*0.78, hd*0.88)

	// Translucent flowing millrace water filling the tailrace channel.
	waterY := bedH + 0.34
	wb.millraceWater.AddBox(-hChanW+0.02, hChanW-0.02, bedH+0.02, waterY, -hd+0.04, hd-0.04)

	// 2. Heavy oak main axle, forged-iron gudgeon journals, and pillow-block straps.
	wb.weatheredOak.AddCylinderX(axleY, 0, -hw+0.12, hw-0.12, 0.18, 0.18, 12)
	for _, px := range []float64{-hw + (hw-hChanW)*0.5, hw - (hw-hChanW)*0.5} {
		wb.forgedIron.AddBox(px-0.16, px+0.16, pierTopY+0.12, axleY+0.20, -0.22, 0.22)
		wb.forgedIron.AddCylinderX(axleY, 0, px-0.20, px+0.20, 0.21, 0.21, 12)
	}
	// Iron hub collars flanking the wheel spokes.
	wb.forgedIron.AddRingX(axleY, 0, -hWheelW-0.06, -hWheelW+0.04, 0.17, 0.25, 12)
	wb.forgedIron.AddRingX(axleY, 0, hWheelW-0.04, hWheelW+0.06, 0.17, 0.25, 12)

	// 3. Twin timber shroud rims with forged-iron tire bands and 8 radial spokes per side.
	rimT := 0.08
	rimInner := wheelR * 0.78
	for _, sx := range []float64{-hWheelW, hWheelW - rimT} {
		wb.weatheredOak.AddRingX(axleY, 0, sx, sx+rimT, rimInner, wheelR, 24)
		wb.forgedIron.AddRingX(axleY, 0, sx-0.01, sx+rimT+0.01, wheelR-0.03, wheelR+0.02, 24)
	}
	// Inner wooden drum sole board closing the back of the overshot buckets.
	wb.weatheredOak.AddRingX(axleY, 0, -hWheelW+rimT, hWheelW-rimT, rimInner-0.04, rimInner+0.02, 24)

	rotOffset := rng.RangeF(0, math.Pi/8.0)
	spokes := 8
	for i := range spokes {
		ang := rotOffset + 2.0*math.Pi*float64(i)/float64(spokes)
		cy := axleY + (rimInner+0.06)*math.Cos(ang)
		cz := (rimInner + 0.06) * math.Sin(ang)
		for _, sx := range []float64{-hWheelW + rimT*0.5, hWheelW - rimT*0.5} {
			wb.weatheredOak.AddBeam([3]float64{sx, axleY, 0}, [3]float64{sx, cy, cz}, 0.09, 0.08)
		}
	}

	// 4. 16 angled wooden bucket paddles around the overshot rim + wet moss flecks.
	buckets := 16
	for i := range buckets {
		ang := rotOffset + 2.0*math.Pi*float64(i)/float64(buckets)
		angTip := ang + 0.14
		yIn := axleY + rimInner*math.Cos(ang)
		zIn := rimInner * math.Sin(ang)
		yOut := axleY + (wheelR-0.02)*math.Cos(angTip)
		zOut := (wheelR - 0.02) * math.Sin(angTip)
		wb.weatheredOak.AddBeam(
			[3]float64{0, yIn, zIn},
			[3]float64{0, yOut, zOut},
			wheelW-rimT*1.6, 0.055,
		)
	}
	// Iron tie-bolts spanning between the two shrouds.
	for i := range 8 {
		ang := rotOffset + 2.0*math.Pi*float64(i)/8.0 + math.Pi/8.0
		by := axleY + (wheelR-0.08)*math.Cos(ang)
		bz := (wheelR - 0.08) * math.Sin(ang)
		wb.forgedIron.AddCylinderX(by, bz, -hWheelW-0.04, hWheelW+0.04, 0.025, 0.025, 8)
	}

	// 5. Wrought-iron lantern bracket mounted on the front-right stone pier.
	lanX := hChanW + (hw-hChanW)*0.5
	lanZ := pierZ + 0.18
	lanY := pierTopY + 0.42
	wb.forgedIron.AddBeam([3]float64{lanX, pierTopY + 0.08, pierZ}, [3]float64{lanX, lanY + 0.22, lanZ}, 0.045, 0.045)
	wtmlAddLantern(wb, lanX, lanY, lanZ, 1.0)
}

// ============================================================================
// Preset 2: millstone-hopper
// Heavy oak hurst frame carrying carved granite bedstone & runner stone,
// timber tun casing, pyramidal grain hopper, flour chute, and dusted meal bin.
// ============================================================================

func wtmlBuildMillstoneHopper(wb *wtmlBuilders, w, d, h float64, rng *wtmlRNG) {
	hw, hd := w*0.5, d*0.5
	deckY := h * 0.40
	legOffX := hw * 0.78
	legOffZ := hd * 0.72

	// 1. River-stone footing pads and heavy oak hurst frame.
	for _, sx := range []float64{-legOffX, legOffX} {
		for _, sz := range []float64{-legOffZ, legOffZ} {
			wb.riverStone.AddBox(sx-0.18, sx+0.18, 0, 0.14, sz-0.18, sz+0.18)
			wb.weatheredOak.AddBox(sx-0.11, sx+0.11, 0.14, deckY, sz-0.11, sz+0.11)
		}
	}
	// Lower stretchers and thick oak hurst deck.
	wb.weatheredOak.AddBox(-legOffX, legOffX, 0.34, 0.46, -legOffZ-0.05, -legOffZ+0.05)
	wb.weatheredOak.AddBox(-legOffX, legOffX, 0.34, 0.46, legOffZ-0.05, legOffZ+0.05)
	wb.weatheredOak.AddBox(-legOffX-0.05, -legOffX+0.05, 0.34, 0.46, -legOffZ, legOffZ)
	wb.weatheredOak.AddBox(legOffX-0.05, legOffX+0.05, 0.34, 0.46, -legOffZ, legOffZ)
	wb.weatheredOak.AddBox(-hw*0.92, hw*0.92, deckY, deckY+0.12, -hd*0.86, hd*0.86)
	stoneBaseY := deckY + 0.12

	// 2. Carved granite bedstone + runner millstone with forged-iron hoop bands and iron rynd spindle.
	stoneR := min(w, d) * 0.34
	bedH := 0.24
	runH := 0.24
	wb.graniteMillstone.AddCylinderY(0, -hd*0.04, stoneBaseY, stoneBaseY+bedH, stoneR, stoneR, 20)
	wb.forgedIron.AddRingY(0, -hd*0.04, stoneBaseY+0.08, stoneBaseY+0.15, stoneR-0.01, stoneR+0.02, 20)
	wb.graniteMillstone.AddCylinderY(0, -hd*0.04, stoneBaseY+bedH+0.015, stoneBaseY+bedH+0.015+runH, stoneR*0.96, stoneR*0.96, 20)
	wb.forgedIron.AddRingY(0, -hd*0.04, stoneBaseY+bedH+0.09, stoneBaseY+bedH+0.16, stoneR*0.95, stoneR*0.98, 20)

	// Vertical iron drive spindle rising from under the hurst frame through the millstone eye.
	wb.forgedIron.AddCylinderY(0, -hd*0.04, 0.14, stoneBaseY+bedH+runH+0.22, 0.075, 0.075, 10)
	wb.forgedIron.AddCylinderY(0, -hd*0.04, 0.24, 0.42, 0.28, 0.28, 14)

	// 3. Partial wooden tun casing collar + inclined oak flour spout & dusted flour bin in front.
	tunTopY := stoneBaseY + bedH + runH + 0.06
	wb.weatheredOak.AddRingY(0, -hd*0.04, stoneBaseY, tunTopY, stoneR+0.04, stoneR+0.11, 16)
	wb.forgedIron.AddRingY(0, -hd*0.04, stoneBaseY+0.12, stoneBaseY+0.17, stoneR+0.10, stoneR+0.13, 16)
	wb.forgedIron.AddRingY(0, -hd*0.04, tunTopY-0.12, tunTopY-0.07, stoneR+0.10, stoneR+0.13, 16)

	// Inclined flour chute discharging to a front flour-dusted meal bin.
	spoutZ0 := stoneR * 0.85
	spoutZ1 := hd * 0.72
	wb.weatheredOak.AddBeam([3]float64{0, stoneBaseY + 0.18, spoutZ0}, [3]float64{0, stoneBaseY - 0.10, spoutZ1}, 0.26, 0.10)
	wb.flourCream.AddBeam([3]float64{0, stoneBaseY + 0.21, spoutZ0 + 0.04}, [3]float64{0, stoneBaseY - 0.06, spoutZ1 - 0.02}, 0.18, 0.04)

	binZ := hd * 0.68
	wb.weatheredOak.AddBox(-0.42, 0.42, 0, 0.64, binZ-0.28, binZ+0.28)
	wb.flourCream.AddEllipsoid(0, 0.62, binZ, 0.34, 0.14, 0.22, 6, 10)

	// 4. Timber horse support frame + inverted pyramidal grain hopper above the runner stone.
	horseH := h - tunTopY
	hopBotY := tunTopY + horseH*0.24
	hopTopY := h
	for _, sx := range []float64{-stoneR * 0.85, stoneR * 0.85} {
		wb.weatheredOak.AddBox(sx-0.06, sx+0.06, tunTopY, hopBotY+0.24, -hd*0.04-0.06, -hd*0.04+0.06)
	}
	wb.weatheredOak.AddBox(-stoneR*0.92, stoneR*0.92, hopBotY+0.18, hopBotY+0.28, -hd*0.04-0.18, -hd*0.04+0.18)

	// Inverted pyramidal hopper built as a 4-sided tapered frustum with grain heap inside.
	hopBotR := 0.18
	hopTopR := min(0.56, stoneR*0.72)
	wb.weatheredOak.AddCylinderY(0, -hd*0.04, hopBotY, hopTopY, hopBotR, hopTopR, 4)
	wb.forgedIron.AddRingY(0, -hd*0.04, hopTopY-0.06, hopTopY+0.01, hopTopR*0.92, hopTopR*1.04, 4)
	wb.flourCream.AddEllipsoid(0, hopTopY-0.04, -hd*0.04, hopTopR*0.58, 0.10, hopTopR*0.58, 6, 8)

	// 5. Leaning burlap flour sack resting beside the hurst frame.
	sackX := -hw*0.58 + rng.RangeF(-0.04, 0.04)
	wtmlAddSack(wb, sackX, 0, hd*0.52, 0.26, 0.34, 0.22, false)
}

// ============================================================================
// Preset 3: sluice-gate
// Heavy stone millrace piers, slotted oak guide frame, iron-bound sliding gate
// paddle, threaded lift screw with spoked iron handwheel, and translucent stream.
// ============================================================================

func wtmlBuildSluiceGate(wb *wtmlBuilders, w, d, h float64, rng *wtmlRNG) {
	hw, hd := w*0.5, d*0.5
	chanW := w * 0.46
	hChanW := chanW * 0.5
	bedH := 0.22
	pierH := h * 0.48

	// 1. Stone millrace floor and flanking river-stone piers with mossy waterlines.
	wb.riverStone.AddBox(-hw, hw, 0, bedH, -hd, hd)
	wb.riverStone.AddBox(-hw, -hChanW, bedH, pierH, -hd, hd)
	wb.riverStone.AddBox(hChanW, hw, bedH, pierH, -hd, hd)
	// Coping stones topping both piers.
	wb.graniteMillstone.AddBox(-hw-0.04, -hChanW+0.04, pierH, pierH+0.12, -hd-0.04, hd+0.04)
	wb.graniteMillstone.AddBox(hChanW-0.04, hw+0.04, pierH, pierH+0.12, -hd-0.04, hd+0.04)

	wb.wetMoss.AddBox(-hChanW-0.03, -hChanW+0.06, bedH+0.10, bedH+0.56, -hd*0.92, hd*0.92)
	wb.wetMoss.AddBox(hChanW-0.06, hChanW+0.03, bedH+0.10, bedH+0.54, -hd*0.92, hd*0.92)

	// 2. Translucent millrace water: higher headwater upstream (-Z), lower tailwater downstream (+Z).
	wb.millraceWater.AddBox(-hChanW+0.02, hChanW-0.02, bedH+0.02, pierH*0.74, -hd+0.03, -0.04)
	wb.millraceWater.AddBox(-hChanW+0.02, hChanW-0.02, bedH+0.02, bedH+0.36, 0.04, hd-0.03)

	// 3. Heavy oak sluice tower posts, diagonal pier braces, and upper crosshead beam.
	frameTopY := h * 0.84
	for _, sx := range []float64{-hChanW - 0.12, hChanW + 0.12} {
		wb.weatheredOak.AddBox(sx-0.11, sx+0.11, bedH, frameTopY, -0.12, 0.12)
		// Diagonal braces anchoring posts to the stone piers.
		outX := sx - 0.56
		if sx > 0 {
			outX = sx + 0.56
		}
		wb.weatheredOak.AddBeam([3]float64{outX, pierH + 0.12, 0}, [3]float64{sx, frameTopY - 0.35, 0}, 0.11, 0.11)
	}
	// Upper crosshead beam with iron cheek plates.
	wb.weatheredOak.AddBox(-hChanW-0.36, hChanW+0.36, frameTopY-0.14, frameTopY+0.08, -0.15, 0.15)
	wb.forgedIron.AddBox(-0.22, 0.22, frameTopY-0.16, frameTopY+0.14, -0.17, 0.17)

	// 4. Sliding timber sluice gate paddle bound with forged-iron straps.
	gateLift := rng.RangeF(0.16, 0.34)
	gateBotY := bedH + gateLift
	gateTopY := min(frameTopY-0.28, gateBotY+pierH*0.88)
	wb.weatheredOak.AddBox(-hChanW+0.02, hChanW-0.02, gateBotY, gateTopY, -0.055, 0.055)
	for _, fy := range []float64{gateBotY + 0.14, 0.5 * (gateBotY + gateTopY), gateTopY - 0.14} {
		wb.forgedIron.AddBox(-hChanW+0.01, hChanW-0.01, fy-0.035, fy+0.035, -0.075, 0.075)
	}
	wb.wetMoss.AddBox(-hChanW+0.06, hChanW-0.06, gateBotY, gateBotY+0.18, -0.07, 0.07)

	// 5. Vertical forged-iron lift screw and horizontal spoked handwheel at the top.
	wb.forgedIron.AddCylinderY(0, 0, gateTopY-0.06, h-0.06, 0.045, 0.045, 10)
	wheelY := h - 0.18
	wheelR := min(0.42, chanW*0.34)
	wb.forgedIron.AddRingY(0, 0, wheelY-0.035, wheelY+0.035, wheelR-0.05, wheelR, 18)
	for i := range 6 {
		ang := float64(i) * math.Pi / 3.0
		wb.forgedIron.AddBeam(
			[3]float64{0, wheelY, 0},
			[3]float64{wheelR * math.Cos(ang), wheelY, wheelR * math.Sin(ang)},
			0.035, 0.035,
		)
	}

	// 6. Timber footbridge plank spanning the piers on the downstream side.
	bridgeZ := hd * 0.56
	wb.weatheredOak.AddBox(-hw+0.08, hw-0.08, pierH+0.12, pierH+0.20, bridgeZ-0.26, bridgeZ+0.26)
}

// ============================================================================
// Preset 4: water-flume
// Elevated oak aqueduct / launder trough on stone-footed A-frame trestle bents
// with forged-iron tie rods, mossy sills, and translucent cascading millrace water.
// ============================================================================

func wtmlBuildWaterFlume(wb *wtmlBuilders, w, d, h float64, rng *wtmlRNG) {
	hw := w * 0.5
	troughW := min(1.05, d*0.58)
	htW := troughW * 0.5
	troughH := 0.58
	troughY := max(1.4, h-troughH-0.18)
	wallT := 0.08

	// 1. Four A-frame oak trestle bents seated on mossy river-stone footings.
	bents := 4
	splayZ := min(d*0.44, htW+0.42)
	for i := range bents {
		bx := -hw + 0.55 + (w-1.10)*float64(i)/float64(bents-1)
		// Stone footing piers.
		wb.riverStone.AddBox(bx-0.22, bx+0.22, 0, 0.24, -splayZ-0.18, -splayZ+0.18)
		wb.riverStone.AddBox(bx-0.22, bx+0.22, 0, 0.24, splayZ-0.18, splayZ+0.18)
		wb.wetMoss.AddBox(bx-0.23, bx+0.23, 0.16, 0.28, -splayZ-0.19, -splayZ+0.19)
		wb.wetMoss.AddBox(bx-0.23, bx+0.23, 0.16, 0.28, splayZ-0.19, splayZ+0.19)

		// Batter legs rising to the trough cradle cap beam.
		wb.weatheredOak.AddBeam([3]float64{bx, 0.24, -splayZ}, [3]float64{bx, troughY, -htW - 0.06}, 0.13, 0.13)
		wb.weatheredOak.AddBeam([3]float64{bx, 0.24, splayZ}, [3]float64{bx, troughY, htW + 0.06}, 0.13, 0.13)
		// Cross-ties and X-bracing.
		midY := 0.24 + (troughY-0.24)*0.48
		wb.weatheredOak.AddBeam([3]float64{bx, midY, -splayZ * 0.78}, [3]float64{bx, midY, splayZ * 0.78}, 0.10, 0.10)
		wb.weatheredOak.AddBeam([3]float64{bx, 0.36, -splayZ * 0.92}, [3]float64{bx, troughY - 0.12, htW}, 0.08, 0.08)
		wb.weatheredOak.AddBeam([3]float64{bx, 0.36, splayZ * 0.92}, [3]float64{bx, troughY - 0.12, -htW}, 0.08, 0.08)
		// Cap beam + side yoke posts clasping the trough walls.
		wb.weatheredOak.AddBox(bx-0.10, bx+0.10, troughY-0.14, troughY, -htW-0.22, htW+0.22)
		wb.weatheredOak.AddBox(bx-0.07, bx+0.07, troughY, troughY+troughH+0.12, -htW-0.15, -htW-0.02)
		wb.weatheredOak.AddBox(bx-0.07, bx+0.07, troughY, troughY+troughH+0.12, htW+0.02, htW+0.15)
		// Forged-iron tie rod across the top of the yoke.
		wb.forgedIron.AddCylinderY(bx, -htW-0.08, troughY-0.16, troughY+troughH+0.16, 0.022, 0.022, 6)
		wb.forgedIron.AddCylinderY(bx, htW+0.08, troughY-0.16, troughY+troughH+0.16, 0.022, 0.022, 6)
		wb.forgedIron.AddBox(bx-0.025, bx+0.025, troughY+troughH+0.08, troughY+troughH+0.13, -htW-0.16, htW+0.16)
	}
	// Longitudinal stringers tying the bents together.
	for _, sz := range []float64{-htW * 0.72, htW * 0.72} {
		wb.weatheredOak.AddBox(-hw+0.10, hw-0.10, troughY-0.16, troughY-0.02, sz-0.07, sz+0.07)
	}

	// 2. Open-top timber flume trough (floor + side walls + mossy exterior drips).
	wb.weatheredOak.AddBox(-hw, hw, troughY, troughY+wallT, -htW, htW)
	wb.weatheredOak.AddBox(-hw, hw, troughY+wallT, troughY+troughH, -htW, -htW+wallT)
	wb.weatheredOak.AddBox(-hw, hw, troughY+wallT, troughY+troughH, htW-wallT, htW)
	wb.wetMoss.AddBox(-hw+0.3, hw-0.4, troughY-0.03, troughY+0.16, -htW-0.02, -htW+0.02)
	wb.wetMoss.AddBox(-hw+0.5, hw-0.2, troughY-0.03, troughY+0.14, htW-0.02, htW+0.02)

	// 3. Translucent flowing millrace water inside the trough + curved waterfall cascade off the +X lip.
	waterH := troughH * rng.RangeF(0.60, 0.74)
	wb.millraceWater.AddBox(-hw+0.02, hw+0.04, troughY+wallT+0.01, troughY+wallT+waterH, -htW+wallT+0.01, htW-wallT-0.01)

	// Segmented parabolic water cascade spilling from the +X discharge lip toward a mossy splash basin.
	cascadeSegs := 6
	prevX := hw
	prevY := troughY + wallT + waterH*0.5
	for i := 1; i <= cascadeSegs; i++ {
		t := float64(i) / float64(cascadeSegs)
		nx := hw + 0.58*t
		ny := (troughY + wallT + waterH*0.5) * (1.0 - t*t)
		if ny < 0.08 {
			ny = 0.08
		}
		wb.millraceWater.AddBeam(
			[3]float64{prevX, prevY, 0},
			[3]float64{nx, ny, 0},
			troughW-wallT*2.4, 0.09,
		)
		prevX, prevY = nx, ny
	}
}

// ============================================================================
// Preset 5: flour-sack-pallet
// Slatted oak dunnage pallet stacked with plump burlap flour sacks, an open
// flour-brimming sack with scoop, and an iron-hooped flour barrel.
// ============================================================================

func wtmlBuildFlourSackPallet(wb *wtmlBuilders, w, d, h float64, rng *wtmlRNG) {
	hw := w * 0.5
	palW := w * 0.68
	palD := d * 0.88
	palX0 := -hw
	palX1 := -hw + palW
	palCX := 0.5 * (palX0 + palX1)

	// 1. Heavy slatted oak dunnage pallet (3 runners + 6 top deck planks).
	runnerH := 0.11
	plankH := 0.045
	deckY := runnerH + plankH
	for _, rz := range []float64{-palD*0.5 + 0.08, 0, palD*0.5 - 0.08} {
		wb.weatheredOak.AddBox(palX0, palX1, 0, runnerH, rz-0.06, rz+0.06)
	}
	planks := 6
	plankW := (palW - 0.18) / float64(planks)
	for i := range planks {
		px0 := palX0 + 0.03 + float64(i)*(plankW+0.025)
		wb.weatheredOak.AddBox(px0, px0+plankW, runnerH, deckY, -palD*0.5, palD*0.5)
	}

	// 2. Bottom tier of 4 plump burlap flour sacks resting on the pallet.
	sxOff := palW * 0.24
	szOff := palD * 0.24
	sackRX := min(0.32, palW*0.23)
	sackRY := min(0.24, h*0.17)
	sackRZ := min(0.28, palD*0.23)
	for _, dx := range []float64{-sxOff, sxOff} {
		for _, dz := range []float64{-szOff, szOff} {
			jx := rng.RangeF(-0.02, 0.02)
			jz := rng.RangeF(-0.02, 0.02)
			wtmlAddSack(wb, palCX+dx+jx, deckY, dz+jz, sackRX, sackRY, sackRZ, false)
		}
	}

	// 3. Second tier of 2 cross-stacked sacks + top upright open sack brimming with flour cream.
	tier2Y := deckY + sackRY*1.65
	wtmlAddSack(wb, palCX-sxOff*0.55, tier2Y, rng.RangeF(-0.04, 0.04), sackRX*0.95, sackRY*0.95, sackRZ*1.02, false)
	wtmlAddSack(wb, palCX+sxOff*0.55, tier2Y, rng.RangeF(-0.04, 0.04), sackRX*0.95, sackRY*0.95, sackRZ*1.02, false)

	// Open upright flour sack on the front-left corner with dusted flour mound and wooden scoop.
	openY := tier2Y + sackRY*1.50
	wtmlAddSack(wb, palCX, openY, 0, sackRX*0.86, sackRY*1.12, sackRZ*0.86, true)
	// Wooden flour scoop tucked into the open flour heap.
	wb.weatheredOak.AddBeam(
		[3]float64{palCX + 0.04, openY + sackRY*1.85, 0.02},
		[3]float64{palCX + 0.28, openY + sackRY*2.25, 0.14},
		0.055, 0.035,
	)

	// 4. Iron-hooped oak flour barrel standing beside the pallet (+X side).
	barX := palX1 + (hw-palX1)*0.52
	barZ := rng.RangeF(-0.12, 0.12)
	barR := min(0.32, (hw-palX1)*0.46)
	barH := min(0.92, h*0.64)
	wb.weatheredOak.AddCylinderY(barX, barZ, 0, barH*0.5, barR*0.88, barR, 14)
	wb.weatheredOak.AddCylinderY(barX, barZ, barH*0.5, barH, barR, barR*0.88, 14)
	for _, hy := range []float64{barH * 0.16, barH * 0.42, barH * 0.58, barH * 0.84} {
		hr := barR * 0.96
		if hy > barH*0.30 && hy < barH*0.70 {
			hr = barR * 1.01
		}
		wb.forgedIron.AddRingY(barX, barZ, hy-0.025, hy+0.025, hr-0.015, hr+0.012, 14)
	}
	// Light dusting of flour on the barrel lid.
	wb.flourCream.AddCylinderY(barX, barZ, barH, barH+0.025, barR*0.72, barR*0.64, 12)
}

// ============================================================================
// Preset 6: grain-hoist
// Cantilevered medieval gable sack hoist with stone plinth, oak mast & jib,
// weather hood, iron pulley sheave, windlass drum, suspended flour sack, and lantern.
// ============================================================================

func wtmlBuildGrainHoist(wb *wtmlBuilders, w, d, h float64, rng *wtmlRNG) {
	mastZ := -d * 0.28
	jibTipZ := d * 0.36
	jibY := h * 0.86

	// 1. Mossy river-stone plinth and timber cross-sill base.
	baseW := min(1.65, w*0.64)
	wb.riverStone.AddBox(-baseW*0.5, baseW*0.5, 0, 0.24, mastZ-0.62, mastZ+0.62)
	wb.wetMoss.AddBox(-baseW*0.51, baseW*0.51, 0, 0.12, mastZ-0.63, mastZ+0.63)
	wb.weatheredOak.AddBox(-baseW*0.46, baseW*0.46, 0.24, 0.38, mastZ-0.14, mastZ+0.14)
	wb.weatheredOak.AddBox(-0.14, 0.14, 0.24, 0.38, mastZ-0.56, mastZ+0.56)

	// 2. Heavy vertical oak mast with four diagonal foot braces.
	wb.weatheredOak.AddBox(-0.14, 0.14, 0.24, h*0.95, mastZ-0.14, mastZ+0.14)
	wb.weatheredOak.AddBeam([3]float64{-baseW * 0.42, 0.36, mastZ}, [3]float64{-0.12, 1.40, mastZ}, 0.11, 0.11)
	wb.weatheredOak.AddBeam([3]float64{baseW * 0.42, 0.36, mastZ}, [3]float64{0.12, 1.40, mastZ}, 0.11, 0.11)
	wb.weatheredOak.AddBeam([3]float64{0, 0.36, mastZ - 0.50}, [3]float64{0, 1.40, mastZ - 0.12}, 0.11, 0.11)
	wb.weatheredOak.AddBeam([3]float64{0, 0.36, mastZ + 0.50}, [3]float64{0, 1.40, mastZ + 0.12}, 0.11, 0.11)

	// 3. Cantilevered oak jib boom, diagonal knee brace, iron collars, and gable weather hood.
	wb.weatheredOak.AddBox(-0.11, 0.11, jibY-0.11, jibY+0.11, mastZ-0.24, jibTipZ+0.14)
	wb.weatheredOak.AddBeam([3]float64{0, jibY - 1.35, mastZ + 0.12}, [3]float64{0, jibY - 0.08, jibTipZ - 0.42}, 0.12, 0.12)
	wb.forgedIron.AddBox(-0.16, 0.16, jibY-0.14, jibY+0.14, mastZ-0.16, mastZ+0.16)
	wb.forgedIron.AddBox(-0.13, 0.13, jibY-0.13, jibY+0.13, jibTipZ-0.12, jibTipZ+0.14)

	// Small pitched timber weather hood sheltering the jib beam.
	hoodY0 := jibY + 0.11
	hoodPeakY := h
	hoodProf := [][2]float64{
		{-0.52, hoodY0},
		{0.52, hoodY0},
		{0, hoodPeakY},
	}
	wb.weatheredOak.AddConvexPrismZ(hoodProf, mastZ-0.28, jibTipZ+0.24)

	// 4. Hand windlass drum with iron ratchet + grooved pulley sheave at jib tip.
	winchY := 1.18
	wb.weatheredOak.AddCylinderX(winchY, mastZ+0.24, -0.34, 0.34, 0.11, 0.11, 10)
	wb.forgedIron.AddCylinderX(winchY, mastZ+0.24, -0.38, -0.34, 0.18, 0.18, 12)
	wb.forgedIron.AddBox(0.32, 0.40, winchY-0.03, winchY+0.28, mastZ+0.21, mastZ+0.27)
	wb.weatheredOak.AddCylinderX(winchY+0.26, mastZ+0.24, 0.36, 0.56, 0.035, 0.035, 8)

	pulleyY := jibY - 0.28
	pulleyR := 0.22
	wb.forgedIron.AddBox(-0.12, -0.07, pulleyY-0.06, jibY, jibTipZ-0.06, jibTipZ+0.06)
	wb.forgedIron.AddBox(0.07, 0.12, pulleyY-0.06, jibY, jibTipZ-0.06, jibTipZ+0.06)
	wb.forgedIron.AddCylinderX(pulleyY, jibTipZ, -0.14, 0.14, 0.04, 0.04, 8)
	wb.weatheredOak.AddCylinderX(pulleyY, jibTipZ, -0.06, 0.06, pulleyR, pulleyR, 14)
	wb.forgedIron.AddRingX(pulleyY, jibTipZ, -0.065, 0.065, pulleyR-0.04, pulleyR+0.01, 14)

	// 5. Hemp hoist rope, iron hook, and suspended plump burlap flour sack.
	sackBotY := max(0.58, h*0.24+rng.RangeF(-0.08, 0.08))
	sackRY := 0.34
	sackTopY := sackBotY + sackRY*2.12
	wb.burlapSack.AddBeam([3]float64{0, winchY + 0.08, mastZ + 0.24}, [3]float64{0, pulleyY + pulleyR*0.6, jibTipZ - 0.12}, 0.038, 0.038)
	wb.burlapSack.AddCylinderY(0, jibTipZ, sackTopY+0.12, pulleyY, 0.024, 0.024, 8)
	wb.forgedIron.AddCylinderY(0, jibTipZ, sackTopY, sackTopY+0.16, 0.055, 0.04, 8)
	wtmlAddSack(wb, 0, sackBotY, jibTipZ, 0.30, sackRY, 0.26, false)

	// Warm oil lantern hanging from a side bracket on the mast.
	lanX := 0.44
	lanY := 2.45
	wb.forgedIron.AddBeam([3]float64{0.12, lanY + 0.22, mastZ}, [3]float64{lanX, lanY + 0.22, mastZ}, 0.04, 0.04)
	wtmlAddLantern(wb, lanX, lanY, mastZ, 1.0)
}

// ============================================================================
// Preset 7: mill-gearbox
// Medieval timber pit wheel, meshed vertical wallower lantern pinion, upright
// king shaft, and great spur wheel mounted in a heavy oak hurst timber frame.
// ============================================================================

func wtmlBuildMillGearbox(wb *wtmlBuilders, w, d, h float64, rng *wtmlRNG) {
	hw, hd := w*0.5, d*0.5
	frameTopY := h * 0.88
	postX := hw * 0.82
	postZ := hd * 0.78

	// 1. River-stone footings and heavy oak open hurst timber frame.
	for _, sx := range []float64{-postX, postX} {
		for _, sz := range []float64{-postZ, postZ} {
			wb.riverStone.AddBox(sx-0.18, sx+0.18, 0, 0.16, sz-0.18, sz+0.18)
			wb.weatheredOak.AddBox(sx-0.11, sx+0.11, 0.16, frameTopY, sz-0.11, sz+0.11)
		}
	}
	// Sill beams and top tie beams.
	for _, y := range []float64{0.22, frameTopY - 0.12} {
		wb.weatheredOak.AddBox(-postX-0.12, postX+0.12, y, y+0.14, -postZ-0.08, -postZ+0.08)
		wb.weatheredOak.AddBox(-postX-0.12, postX+0.12, y, y+0.14, postZ-0.08, postZ+0.08)
		wb.weatheredOak.AddBox(-postX-0.08, -postX+0.08, y, y+0.14, -postZ, postZ)
		wb.weatheredOak.AddBox(postX-0.08, postX+0.08, y, y+0.14, -postZ, postZ)
	}
	// Central bearing bridge beams supporting the horizontal axle and upright king shaft.
	axleY := h * 0.44
	wb.weatheredOak.AddBox(-postX, postX, axleY-0.28, axleY-0.14, -0.14, 0.14)
	wb.weatheredOak.AddBox(-0.14, 0.14, frameTopY-0.12, frameTopY+0.04, -postZ, postZ)

	// 2. Horizontal main oak drive shaft (from waterwheel) with forged-iron pillow bearings.
	wb.weatheredOak.AddCylinderX(axleY, 0, -hw, hw*0.18, 0.15, 0.15, 12)
	wb.forgedIron.AddCylinderX(axleY, 0, -postX-0.12, -postX+0.12, 0.19, 0.19, 12)
	wb.forgedIron.AddCylinderX(axleY, 0, -0.06, 0.16, 0.18, 0.18, 12)

	// 3. Vertical wooden pit wheel (spoked timber ring with 16 face cogs) on the horizontal shaft.
	pitX := -hw * 0.28
	pitR := min(h*0.36, d*0.38)
	wb.weatheredOak.AddRingX(axleY, 0, pitX-0.09, pitX+0.09, pitR*0.74, pitR, 20)
	wb.forgedIron.AddRingX(axleY, 0, pitX-0.10, pitX+0.10, pitR-0.02, pitR+0.02, 20)
	rotPit := rng.RangeF(0, math.Pi/8.0)
	for i := range 6 {
		ang := rotPit + float64(i)*math.Pi/3.0
		wb.weatheredOak.AddBeam(
			[3]float64{pitX, axleY, 0},
			[3]float64{pitX, axleY + pitR*0.82*math.Cos(ang), pitR * 0.82 * math.Sin(ang)},
			0.09, 0.08,
		)
	}
	// 16 wooden cogs protruding on the +X face of the pit wheel to mesh with the wallower.
	for i := range 16 {
		ang := rotPit + 2.0*math.Pi*float64(i)/16.0
		cy := axleY + pitR*0.86*math.Cos(ang)
		cz := pitR * 0.86 * math.Sin(ang)
		wb.weatheredOak.AddBox(pitX+0.08, pitX+0.20, cy-0.045, cy+0.045, cz-0.045, cz+0.045)
	}

	// 4. Upright oak king shaft with iron pivot shoe, wallower lantern pinion, and upper great spur wheel.
	kingX := pitX + 0.44
	wb.weatheredOak.AddCylinderY(kingX, 0, 0.24, h, 0.13, 0.13, 12)
	wb.forgedIron.AddCylinderY(kingX, 0, 0.16, 0.32, 0.18, 0.16, 12)
	wb.forgedIron.AddCylinderY(kingX, 0, frameTopY-0.14, frameTopY+0.08, 0.17, 0.17, 12)

	// Wallower lantern pinion (two iron-banded oak discs connected by 10 vertical staves).
	walY0 := axleY + pitR*0.42
	walY1 := walY0 + 0.34
	walR := 0.34
	wb.weatheredOak.AddCylinderY(kingX, 0, walY0, walY0+0.07, walR, walR, 14)
	wb.weatheredOak.AddCylinderY(kingX, 0, walY1-0.07, walY1, walR, walR, 14)
	wb.forgedIron.AddRingY(kingX, 0, walY0+0.01, walY0+0.06, walR-0.01, walR+0.02, 14)
	wb.forgedIron.AddRingY(kingX, 0, walY1-0.06, walY1-0.01, walR-0.01, walR+0.02, 14)
	for i := range 10 {
		ang := 2.0 * math.Pi * float64(i) / 10.0
		sx := kingX + (walR-0.06)*math.Cos(ang)
		sz := (walR - 0.06) * math.Sin(ang)
		wb.weatheredOak.AddCylinderY(sx, sz, walY0+0.05, walY1-0.05, 0.028, 0.028, 6)
	}

	// Great spur wheel near the top of the king shaft with 14 radial teeth.
	spurY := frameTopY - 0.36
	spurR := min(0.72, w*0.28)
	wb.weatheredOak.AddRingY(kingX, 0, spurY-0.07, spurY+0.07, spurR*0.68, spurR, 18)
	wb.forgedIron.AddRingY(kingX, 0, spurY-0.08, spurY+0.08, 0.13, 0.21, 12)
	for i := range 6 {
		ang := float64(i) * math.Pi / 3.0
		wb.weatheredOak.AddBeam(
			[3]float64{kingX, spurY, 0},
			[3]float64{kingX + spurR*0.76*math.Cos(ang), spurY, spurR * 0.76 * math.Sin(ang)},
			0.08, 0.08,
		)
	}
	for i := range 14 {
		ang := 2.0 * math.Pi * float64(i) / 14.0
		tx0 := kingX + (spurR-0.02)*math.Cos(ang)
		tz0 := (spurR - 0.02) * math.Sin(ang)
		tx1 := kingX + (spurR+0.11)*math.Cos(ang)
		tz1 := (spurR + 0.11) * math.Sin(ang)
		wb.weatheredOak.AddBeam([3]float64{tx0, spurY, tz0}, [3]float64{tx1, spurY, tz1}, 0.065, 0.09)
	}

	// Forged-iron brake lever standing on the +X side of the frame.
	wb.forgedIron.AddBeam([3]float64{postX - 0.10, 0.36, postZ * 0.45}, [3]float64{postX + 0.18, h * 0.62, postZ * 0.45}, 0.045, 0.045)
}

// ============================================================================
// Preset 8: timber-watermill
// Complete composed medieval watermill scene: mossy stone ground story,
// half-timbered upper millhouse with steep gable roof and hoist lucarne,
// turning overshot paddle wheel, elevated water flume, sluice gate, and
// stacked flour sacks on the loading deck.
// ============================================================================

func wtmlMergeSub(dst, src *wtmlBuilders, ox, oy, oz float64) {
	mergeOne := func(d, s *wtmlMeshBuilder) {
		base := uint32(len(d.Pos))
		for i := range s.Pos {
			p := s.Pos[i]
			d.Pos = append(d.Pos, math3d.Vec3{
				X: p.X + float32(ox),
				Y: p.Y + float32(oy),
				Z: p.Z + float32(oz),
			})
			d.Nrm = append(d.Nrm, s.Nrm[i])
			d.Uv = append(d.Uv, s.Uv[i])
		}
		for _, idx := range s.Idx {
			d.Idx = append(d.Idx, base+idx)
		}
	}
	mergeOne(&dst.weatheredOak, &src.weatheredOak)
	mergeOne(&dst.riverStone, &src.riverStone)
	mergeOne(&dst.graniteMillstone, &src.graniteMillstone)
	mergeOne(&dst.forgedIron, &src.forgedIron)
	mergeOne(&dst.burlapSack, &src.burlapSack)
	mergeOne(&dst.flourCream, &src.flourCream)
	mergeOne(&dst.wetMoss, &src.wetMoss)
	mergeOne(&dst.millraceWater, &src.millraceWater)
	mergeOne(&dst.lanternGlass, &src.lanternGlass)
}

func wtmlBuildTimberWatermill(wb *wtmlBuilders, w, d, h float64, rng *wtmlRNG) {
	hw, hd := w*0.5, d*0.5
	bankH := 0.48
	raceX0 := hw * 0.22
	raceX1 := hw * 0.66

	// 1. Grounded stone millbank plinth with a recessed stone-lined millrace stream.
	wb.riverStone.AddBox(-hw, raceX0, 0, bankH, -hd, hd)
	wb.riverStone.AddBox(raceX1, hw, 0, bankH, -hd, hd)
	wb.riverStone.AddBox(raceX0, raceX1, 0, 0.16, -hd, hd)
	// Wet moss along both millrace banks.
	wb.wetMoss.AddBox(raceX0-0.06, raceX0+0.08, 0.18, bankH+0.04, -hd+0.1, hd-0.1)
	wb.wetMoss.AddBox(raceX1-0.08, raceX1+0.06, 0.18, bankH+0.04, -hd+0.1, hd-0.1)
	// Translucent flowing millrace water filling the stream channel.
	wb.millraceWater.AddBox(raceX0+0.02, raceX1-0.02, 0.17, bankH-0.08, -hd+0.04, hd-0.04)

	// 2. Two-story medieval timber millhouse seated on the left bank (-X side).
	houseX0 := -hw * 0.84
	houseX1 := raceX0 - 0.12
	houseCX := 0.5 * (houseX0 + houseX1)
	houseW := houseX1 - houseX0
	houseZ0 := -hd * 0.62
	houseZ1 := hd * 0.46
	houseCZ := 0.5 * (houseZ0 + houseZ1)
	houseD := houseZ1 - houseZ0

	stoneTopY := bankH + (h-bankH)*0.34
	eaveY := bankH + (h-bankH)*0.66
	ridgeY := h

	// Ground floor: mossy river-stone masonry walls.
	wb.riverStone.AddBox(houseX0, houseX1, bankH, stoneTopY, houseZ0, houseZ1)
	wb.wetMoss.AddBox(houseX0-0.03, houseX1+0.03, bankH, bankH+0.42, houseZ0-0.03, houseZ1+0.03)

	// Upper story: slightly cantilevered jettied half-timbered millhouse (flour-cream plaster + oak frame).
	jet := 0.18
	ux0, ux1 := houseX0-jet, houseX1+jet
	uz0, uz1 := houseZ0-jet, houseZ1+jet
	wb.flourCream.AddBox(ux0+0.04, ux1-0.04, stoneTopY, eaveY, uz0+0.04, uz1-0.04)

	// Oak timber framing: sill plate, wall plate, corner posts, intermediate studs, and Tudor diagonal braces.
	postT := 0.16
	wb.weatheredOak.AddBox(ux0-0.02, ux1+0.02, stoneTopY-0.08, stoneTopY+0.10, uz0-0.02, uz1+0.02)
	wb.weatheredOak.AddBox(ux0-0.04, ux1+0.04, eaveY-0.14, eaveY+0.04, uz0-0.04, uz1+0.04)
	for i := range 4 {
		px := ux0 + (ux1-ux0)*float64(i)/3.0
		wb.weatheredOak.AddBox(px-postT*0.5, px+postT*0.5, stoneTopY, eaveY, uz1-postT*0.6, uz1+0.04)
		wb.weatheredOak.AddBox(px-postT*0.5, px+postT*0.5, stoneTopY, eaveY, uz0-0.04, uz0+postT*0.6)
	}
	for i := range 3 {
		pz := uz0 + (uz1-uz0)*float64(i)/2.0
		wb.weatheredOak.AddBox(ux0-0.04, ux0+postT*0.6, stoneTopY, eaveY, pz-postT*0.5, pz+postT*0.5)
		wb.weatheredOak.AddBox(ux1-postT*0.6, ux1+0.04, stoneTopY, eaveY, pz-postT*0.5, pz+postT*0.5)
	}
	// Diagonal timber corner braces on the front facade (+Z).
	wb.weatheredOak.AddBeam([3]float64{ux0 + 0.08, stoneTopY + 0.10, uz1 + 0.02}, [3]float64{ux0 + houseW*0.32, eaveY - 0.12, uz1 + 0.02}, 0.11, 0.08)
	wb.weatheredOak.AddBeam([3]float64{ux1 - 0.08, stoneTopY + 0.10, uz1 + 0.02}, [3]float64{ux1 - houseW*0.32, eaveY - 0.12, uz1 + 0.02}, 0.11, 0.08)

	// Front arched timber doorway with iron strap hinges and stone threshold step.
	doorW := 1.15
	doorH := stoneTopY - bankH - 0.24
	wb.graniteMillstone.AddBox(houseCX-doorW*0.65, houseCX+doorW*0.65, bankH, bankH+0.14, houseZ1, houseZ1+0.42)
	wb.weatheredOak.AddBox(houseCX-doorW*0.5, houseCX+doorW*0.5, bankH+0.14, bankH+0.14+doorH, houseZ1-0.06, houseZ1+0.08)
	wb.forgedIron.AddBox(houseCX-doorW*0.46, houseCX+doorW*0.18, bankH+0.56, bankH+0.64, houseZ1+0.06, houseZ1+0.11)
	wb.forgedIron.AddBox(houseCX-doorW*0.46, houseCX+doorW*0.18, bankH+doorH-0.46, bankH+doorH-0.38, houseZ1+0.06, houseZ1+0.11)

	// Warm emissive mullioned windows on the front upper story and side wall.
	winY0 := stoneTopY + (eaveY-stoneTopY)*0.30
	winY1 := stoneTopY + (eaveY-stoneTopY)*0.76
	for _, wx := range []float64{houseCX - houseW*0.26, houseCX + houseW*0.26} {
		wb.weatheredOak.AddBox(wx-0.42, wx+0.42, winY0-0.06, winY1+0.06, uz1-0.02, uz1+0.09)
		wb.lanternGlass.AddBox(wx-0.34, wx+0.34, winY0, winY1, uz1+0.01, uz1+0.06)
		wb.weatheredOak.AddBox(wx-0.03, wx+0.03, winY0, winY1, uz1+0.04, uz1+0.09)
		wb.weatheredOak.AddBox(wx-0.34, wx+0.34, 0.5*(winY0+winY1)-0.03, 0.5*(winY0+winY1)+0.03, uz1+0.04, uz1+0.09)
	}

	// Steep pitched gable roof with overhanging eaves, gable plaster infill, and ridge beam.
	overX := 0.42
	overZ := 0.48
	gableProf := [][2]float64{
		{ux0 + 0.04, eaveY},
		{ux1 - 0.04, eaveY},
		{houseCX, ridgeY - 0.22},
	}
	wb.flourCream.AddConvexPrismZ(gableProf, uz0+0.04, uz1-0.04)

	roofThick := 0.20
	wb.weatheredOak.AddBeam([3]float64{ux0 - overX, eaveY - 0.22, houseCZ}, [3]float64{houseCX, ridgeY, houseCZ}, houseD+overZ*2.0, roofThick)
	wb.weatheredOak.AddBeam([3]float64{ux1 + overX, eaveY - 0.22, houseCZ}, [3]float64{houseCX, ridgeY, houseCZ}, houseD+overZ*2.0, roofThick)
	wb.weatheredOak.AddBox(houseCX-0.14, houseCX+0.14, ridgeY-0.08, ridgeY+0.14, uz0-overZ, uz1+overZ)

	// River-stone chimney stack rising through the left roof slope.
	chimX := houseX0 + houseW*0.24
	chimZ := houseCZ - houseD*0.18
	wb.riverStone.AddBox(chimX-0.42, chimX+0.42, eaveY-0.4, ridgeY+0.42, chimZ-0.42, chimZ+0.42)
	wb.graniteMillstone.AddBox(chimX-0.48, chimX+0.48, ridgeY+0.38, ridgeY+0.50, chimZ-0.48, chimZ+0.48)

	// Front gable hoist beam + hanging oil lantern.
	hoistY := eaveY + (ridgeY-eaveY)*0.56
	wb.weatheredOak.AddBox(houseCX-0.10, houseCX+0.10, hoistY-0.10, hoistY+0.10, uz1-0.20, uz1+1.05)
	wb.forgedIron.AddCylinderX(hoistY-0.18, uz1+0.88, houseCX-0.08, houseCX+0.08, 0.14, 0.14, 10)
	wtmlAddLantern(wb, houseCX+doorW*0.72, bankH+doorH*0.86, houseZ1+0.32, 1.1)

	// 3. Overshot paddle wheel turning in the millrace along the +X wall of the millhouse.
	place := func(ox, oy, oz float64, build func(sub *wtmlBuilders)) {
		var sub wtmlBuilders
		build(&sub)
		wtmlMergeSub(wb, &sub, ox, oy, oz)
	}

	wheelCX := 0.5 * (raceX0 + raceX1)
	wheelW := (raceX1 - raceX0) * 0.94
	place(wheelCX, 0.12, houseCZ, func(sub *wtmlBuilders) {
		wtmlBuildPaddleWheel(sub, wheelW, min(3.8, houseD*0.72), min(4.0, stoneTopY+1.4), rng)
	})
	// Heavy oak main axle bridging from the wheel hub into the millhouse wall.
	wb.weatheredOak.AddCylinderX(2.1, houseCZ, houseX1-0.20, wheelCX, 0.18, 0.18, 12)

	// 4. Elevated water flume feeding the top of the overshot paddle wheel from the +X bank.
	flumeW := max(2.8, hw-wheelCX)
	place(wheelCX+flumeW*0.44, bankH, houseCZ-houseD*0.24, func(sub *wtmlBuilders) {
		wtmlBuildWaterFlume(sub, flumeW, 1.35, min(3.5, stoneTopY+1.25), rng)
	})

	// 5. Upstream sluice gate controlling the millrace intake (-Z end).
	place(wheelCX, 0.08, -hd*0.76, func(sub *wtmlBuilders) {
		wtmlBuildSluiceGate(sub, (raceX1-raceX0)*1.38, 1.35, 2.55, rng)
	})

	// 6. Stacked flour sack pallet on the front loading yard (+Z) + spare leaning granite millstone.
	place(houseX0+houseW*0.28, bankH, houseZ1+1.25, func(sub *wtmlBuilders) {
		wtmlBuildFlourSackPallet(sub, 1.95, 1.55, 1.45, rng)
	})
	// Spare carved granite millstone resting against the front-right stone wall.
	spareX := houseX1 - 0.72
	spareZ := houseZ1 + 0.34
	wb.graniteMillstone.AddCylinderY(spareX, spareZ, bankH, bankH+0.26, 0.58, 0.58, 18)
	wb.forgedIron.AddRingY(spareX, spareZ, bankH+0.09, bankH+0.17, 0.57, 0.60, 18)
}
