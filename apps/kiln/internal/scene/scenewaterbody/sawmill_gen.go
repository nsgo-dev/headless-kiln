package scenewaterbody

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

// Supported procedural logging camp, sawmill, and lumberyard prop presets for BuildSawmill.
const (
	SawmillTypeBandSawmill   = "band-sawmill"
	SawmillTypeLogPile       = "log-pile"
	SawmillTypeLumberCart    = "lumber-cart"
	SawmillTypeTimberCrane   = "timber-crane"
	SawmillTypeWoodSplitter  = "wood-splitter"
	SawmillTypePlanksStack   = "planks-stack"
	SawmillTypeSawdustHopper = "sawdust-hopper"
	SawmillTypeSawmillYard   = "sawmill-yard"
)

// Supported timber and industrial material styles for BuildSawmill.
const (
	SawmillStylePacificPine     = "pacific-pine"
	SawmillStyleRedwoodRust     = "redwood-rust"
	SawmillStyleNordicBirch     = "nordic-birch"
	SawmillStyleIndustrialSteel = "industrial-steel"
)

// Default parameters for procedural sawmill and lumberyard asset generation.
const (
	DefaultSawmillType  = SawmillTypeBandSawmill
	DefaultSawmillStyle = SawmillStylePacificPine
	DefaultSawmillSeed  = int64(1)
)

// SawmillTypes returns all 8 supported sawmill and lumberyard prop preset names in canonical order.
func SawmillTypes() []string {
	return []string{
		SawmillTypeBandSawmill,
		SawmillTypeLogPile,
		SawmillTypeLumberCart,
		SawmillTypeTimberCrane,
		SawmillTypeWoodSplitter,
		SawmillTypePlanksStack,
		SawmillTypeSawdustHopper,
		SawmillTypeSawmillYard,
	}
}

// SawmillStyles returns all 4 supported material style names in canonical order.
func SawmillStyles() []string {
	return []string{
		SawmillStylePacificPine,
		SawmillStyleRedwoodRust,
		SawmillStyleNordicBirch,
		SawmillStyleIndustrialSteel,
	}
}

// SawmillOptions configures procedural logging camp, sawmill, and lumberyard prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, outward unit normals,
// world-scale UVs, tangents, and multi-material PBR slots.
type SawmillOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// SawmillReport summarizes a generated procedural sawmill or lumberyard asset.
type SawmillReport struct {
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
	HasNormals  bool           `json:"hasNormals"`
	HasTangents bool           `json:"hasTangents"`
	HasEmissive bool           `json:"hasEmissive"`
}

type swmlMatDef struct {
	Color     math3d.Vec4 `json:"-" yaml:"-" xml:"-"`
	Roughness float32     `json:"-" yaml:"-" xml:"-"`
	Metallic  float32     `json:"-" yaml:"-" xml:"-"`
	Emissive  math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
}

type swmlPalette struct {
	roughBark       swmlMatDef
	freshHeartwood  swmlMatDef
	weatheredTimber swmlMatDef
	castIron        swmlMatDef
	bladeSteel      swmlMatDef
	rustedTin       swmlMatDef
	sawdustGold     swmlMatDef
	workLamp        swmlMatDef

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

type swmlResolvedOpts struct {
	assetType string
	style     string
	width     float64
	depth     float64
	height    float64
	seed      int64
	palette   swmlPalette
}

func swmlDefaultDims(assetType string) (w, d, h float64, ok bool) {
	switch assetType {
	case SawmillTypeBandSawmill:
		return 3.2, 6.4, 2.6, true
	case SawmillTypeLogPile:
		return 3.6, 4.4, 2.1, true
	case SawmillTypeLumberCart:
		return 1.8, 3.2, 1.65, true
	case SawmillTypeTimberCrane:
		return 4.4, 4.8, 6.4, true
	case SawmillTypeWoodSplitter:
		return 2.6, 2.2, 1.5, true
	case SawmillTypePlanksStack:
		return 2.4, 4.2, 2.1, true
	case SawmillTypeSawdustHopper:
		return 3.8, 4.0, 5.8, true
	case SawmillTypeSawmillYard:
		return 14.0, 12.0, 6.6, true
	default:
		return 0, 0, 0, false
	}
}

func swmlHexColor(hex string) math3d.Vec4 {
	hex = strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(hex) != 6 {
		return math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}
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
		W: 1,
	}
}

func swmlResolvePalette(style string) (swmlPalette, bool) {
	switch style {
	case SawmillStylePacificPine:
		return swmlPalette{
			roughBark:       swmlMatDef{Color: swmlHexColor("#4a3628"), Roughness: 0.94, Metallic: 0.0},
			freshHeartwood:  swmlMatDef{Color: swmlHexColor("#e0b878"), Roughness: 0.72, Metallic: 0.0},
			weatheredTimber: swmlMatDef{Color: swmlHexColor("#7a5a3d"), Roughness: 0.86, Metallic: 0.0},
			castIron:        swmlMatDef{Color: swmlHexColor("#2f3c38"), Roughness: 0.48, Metallic: 0.86},
			bladeSteel:      swmlMatDef{Color: swmlHexColor("#c4ccd2"), Roughness: 0.20, Metallic: 0.95},
			rustedTin:       swmlMatDef{Color: swmlHexColor("#7f8580"), Roughness: 0.58, Metallic: 0.68},
			sawdustGold:     swmlMatDef{Color: swmlHexColor("#d6ad5c"), Roughness: 0.94, Metallic: 0.0},
			workLamp:        swmlMatDef{Color: swmlHexColor("#ffd782"), Roughness: 0.22, Metallic: 0.0, Emissive: math3d.Vec3{X: 2.5, Y: 1.7, Z: 0.65}},
			skyZenith:       "#3f6ea6",
			skyHorizon:      "#c8d6dc",
			skyGround:       "#4d5943",
			ambientHex:      "#cbd6d0",
			keyHex:          "#ffebd0",
			rimHex:          "#9ec4e0",
			pointHex:        "#ffc86e",
			fogHex:          "#c0d0d4",
			ambInt:          0.44,
			iblInt:          0.56,
			keyInt:          2.45,
			rimInt:          0.76,
			pointInt:        2.2,
			exposure:        1.04,
			fogDensity:      0.008,
		}, true
	case SawmillStyleRedwoodRust:
		return swmlPalette{
			roughBark:       swmlMatDef{Color: swmlHexColor("#5c2e20"), Roughness: 0.93, Metallic: 0.0},
			freshHeartwood:  swmlMatDef{Color: swmlHexColor("#cc8454"), Roughness: 0.74, Metallic: 0.0},
			weatheredTimber: swmlMatDef{Color: swmlHexColor("#6b4232"), Roughness: 0.88, Metallic: 0.0},
			castIron:        swmlMatDef{Color: swmlHexColor("#3a2d28"), Roughness: 0.56, Metallic: 0.82},
			bladeSteel:      swmlMatDef{Color: swmlHexColor("#b8bdc0"), Roughness: 0.24, Metallic: 0.92},
			rustedTin:       swmlMatDef{Color: swmlHexColor("#9e4e2e"), Roughness: 0.72, Metallic: 0.58},
			sawdustGold:     swmlMatDef{Color: swmlHexColor("#cc8c46"), Roughness: 0.94, Metallic: 0.0},
			workLamp:        swmlMatDef{Color: swmlHexColor("#ffbe62"), Roughness: 0.24, Metallic: 0.0, Emissive: math3d.Vec3{X: 2.6, Y: 1.45, Z: 0.48}},
			skyZenith:       "#52739e",
			skyHorizon:      "#e2c49c",
			skyGround:       "#5c4738",
			ambientHex:      "#d6bfa4",
			keyHex:          "#ffdaa8",
			rimHex:          "#b2c2d4",
			pointHex:        "#ffb454",
			fogHex:          "#d6bea0",
			ambInt:          0.42,
			iblInt:          0.52,
			keyInt:          2.5,
			rimInt:          0.70,
			pointInt:        2.4,
			exposure:        1.03,
			fogDensity:      0.009,
		}, true
	case SawmillStyleNordicBirch:
		return swmlPalette{
			roughBark:       swmlMatDef{Color: swmlHexColor("#9e9a92"), Roughness: 0.90, Metallic: 0.0},
			freshHeartwood:  swmlMatDef{Color: swmlHexColor("#ebd9b7"), Roughness: 0.68, Metallic: 0.0},
			weatheredTimber: swmlMatDef{Color: swmlHexColor("#8a7e6e"), Roughness: 0.86, Metallic: 0.0},
			castIron:        swmlMatDef{Color: swmlHexColor("#37424d"), Roughness: 0.44, Metallic: 0.88},
			bladeSteel:      swmlMatDef{Color: swmlHexColor("#d4dce2"), Roughness: 0.18, Metallic: 0.96},
			rustedTin:       swmlMatDef{Color: swmlHexColor("#929aa0"), Roughness: 0.52, Metallic: 0.72},
			sawdustGold:     swmlMatDef{Color: swmlHexColor("#e3cc8c"), Roughness: 0.92, Metallic: 0.0},
			workLamp:        swmlMatDef{Color: swmlHexColor("#ffe29a"), Roughness: 0.20, Metallic: 0.0, Emissive: math3d.Vec3{X: 2.4, Y: 1.8, Z: 0.80}},
			skyZenith:       "#4c729c",
			skyHorizon:      "#dce6ee",
			skyGround:       "#6c7470",
			ambientHex:      "#d4dfe6",
			keyHex:          "#fff3dc",
			rimHex:          "#b0d4f0",
			pointHex:        "#ffd27a",
			fogHex:          "#d0dce4",
			ambInt:          0.48,
			iblInt:          0.60,
			keyInt:          2.35,
			rimInt:          0.82,
			pointInt:        2.0,
			exposure:        1.05,
			fogDensity:      0.007,
		}, true
	case SawmillStyleIndustrialSteel:
		return swmlPalette{
			roughBark:       swmlMatDef{Color: swmlHexColor("#382c24"), Roughness: 0.94, Metallic: 0.0},
			freshHeartwood:  swmlMatDef{Color: swmlHexColor("#cca46a"), Roughness: 0.75, Metallic: 0.0},
			weatheredTimber: swmlMatDef{Color: swmlHexColor("#52463c"), Roughness: 0.88, Metallic: 0.0},
			castIron:        swmlMatDef{Color: swmlHexColor("#28323c"), Roughness: 0.40, Metallic: 0.90},
			bladeSteel:      swmlMatDef{Color: swmlHexColor("#cdd6de"), Roughness: 0.16, Metallic: 0.97},
			rustedTin:       swmlMatDef{Color: swmlHexColor("#5c646b"), Roughness: 0.48, Metallic: 0.78},
			sawdustGold:     swmlMatDef{Color: swmlHexColor("#c99d4e"), Roughness: 0.94, Metallic: 0.0},
			workLamp:        swmlMatDef{Color: swmlHexColor("#ffcf68"), Roughness: 0.20, Metallic: 0.0, Emissive: math3d.Vec3{X: 2.8, Y: 1.8, Z: 0.62}},
			skyZenith:       "#38485c",
			skyHorizon:      "#b8c0c8",
			skyGround:       "#464848",
			ambientHex:      "#b8c2cc",
			keyHex:          "#ffe6c4",
			rimHex:          "#8fb0cc",
			pointHex:        "#ffc25c",
			fogHex:          "#aeb6be",
			ambInt:          0.40,
			iblInt:          0.52,
			keyInt:          2.3,
			rimInt:          0.74,
			pointInt:        2.6,
			exposure:        1.02,
			fogDensity:      0.010,
		}, true
	default:
		return swmlPalette{}, false
	}
}

func swmlIsPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func swmlResolveOptions(opts SawmillOptions) (swmlResolvedOpts, error) {
	assetType := strings.ToLower(strings.TrimSpace(opts.Type))
	if assetType == "" {
		assetType = DefaultSawmillType
	}
	defW, defD, defH, ok := swmlDefaultDims(assetType)
	if !ok {
		return swmlResolvedOpts{}, fmt.Errorf("scene: unsupported sawmill type %q (want one of: %s)", opts.Type, strings.Join(SawmillTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultSawmillStyle
	}
	pal, ok := swmlResolvePalette(style)
	if !ok {
		return swmlResolvedOpts{}, fmt.Errorf("scene: unsupported sawmill style %q (want one of: %s)", opts.Style, strings.Join(SawmillStyles(), ", "))
	}

	w := opts.Width
	if w == 0 {
		w = defW
	} else if !swmlIsPositiveFinite(w) {
		return swmlResolvedOpts{}, fmt.Errorf("scene: sawmill width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defD
	} else if !swmlIsPositiveFinite(d) {
		return swmlResolvedOpts{}, fmt.Errorf("scene: sawmill depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defH
	} else if !swmlIsPositiveFinite(h) {
		return swmlResolvedOpts{}, fmt.Errorf("scene: sawmill height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultSawmillSeed
	}

	return swmlResolvedOpts{
		assetType: assetType,
		style:     style,
		width:     w,
		depth:     d,
		height:    h,
		seed:      seed,
		palette:   pal,
	}, nil
}

// swmlRNG is a deterministic xorshift64* PRNG for lumberyard variations.
type swmlRNG struct {
	state uint64
}

func swmlNewRNG(seed int64) *swmlRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xd1b54a32d192ed03
	}
	return &swmlRNG{state: s}
}

func (r *swmlRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *swmlRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *swmlRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

// swmlMeshBuilder accumulates indexed triangle geometry with clean world-scale UVs and outward unit normals.
type swmlMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func swmlClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func swmlNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func swmlCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func swmlSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func swmlAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func swmlScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func swmlDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func swmlTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *swmlMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *swmlMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := swmlNormalize3(n)
	i0 := b.AddVertex(p0, nn, swmlTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, swmlTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, swmlTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *swmlMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := swmlNormalize3(n)
	i0 := b.AddVertex(p0, nn, swmlTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, swmlTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, swmlTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, swmlTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

// addBox emits a closed axis-aligned box [x0,x1] x [y0,y1] x [z0,z1].
func (b *swmlMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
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
func (b *swmlMeshBuilder) AddBeam(a, c [3]float64, w, h float64) {
	axis := swmlSub3(c, a)
	length := math.Sqrt(swmlDot3(axis, axis))
	if length < 1e-6 || w <= 1e-7 || h <= 1e-7 {
		return
	}
	dir := swmlScale3(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	right := swmlNormalize3(swmlCross3(dir, ref))
	up := swmlNormalize3(swmlCross3(right, dir))

	hw, hh := w*0.5, h*0.5
	pt := func(base [3]float64, rx, uy float64) [3]float64 {
		return swmlAdd3(base, swmlAdd3(swmlScale3(right, rx), swmlScale3(up, uy)))
	}

	a0 := pt(a, -hw, -hh)
	a1 := pt(a, hw, -hh)
	a2 := pt(a, hw, hh)
	a3 := pt(a, -hw, hh)

	c0 := pt(c, -hw, -hh)
	c1 := pt(c, hw, -hh)
	c2 := pt(c, hw, hh)
	c3 := pt(c, -hw, hh)

	negDir := swmlScale3(dir, -1)
	negRight := swmlScale3(right, -1)
	negUp := swmlScale3(up, -1)

	b.AddQuad(a0, a3, a2, a1, negDir)
	b.AddQuad(c0, c1, c2, c3, dir)
	b.AddQuad(a0, a1, c1, c0, negUp)
	b.AddQuad(a1, a2, c2, c1, right)
	b.AddQuad(a2, a3, c3, c2, up)
	b.AddQuad(a3, a0, c0, c3, negRight)
}

// addCylinderY emits a closed vertical frustum/cylinder centered at (cx, cz) from y0 (r0) to y1 (r1).
func (b *swmlMeshBuilder) AddCylinderY(cx, cz, y0, y1, r0, r1 float64, segs int) {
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

		nSide := swmlNormalize3([3]float64{nr * cm, ny, nr * sm})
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
func (b *swmlMeshBuilder) AddCylinderX(cy, cz, x0, x1, r0, r1 float64, segs int) {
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

		nSide := swmlNormalize3([3]float64{nx, nr * cm, nr * sm})
		if r1 <= 1e-7 {
			b.AddTri(p00, p10, [3]float64{x1, cy, cz}, nSide)
		} else if r0 <= 1e-7 {
			b.AddTri([3]float64{x0, cy, cz}, p11, p01, nSide)
		} else {
			b.AddQuad(p00, p10, p11, p01, nSide)
		}

		if r1 > 1e-7 {
			b.AddTri([3]float64{x1, cy, cz}, p01, p11, [3]float64{1, 0, 0})
		}
		if r0 > 1e-7 {
			b.AddTri([3]float64{x0, cy, cz}, p10, p00, [3]float64{-1, 0, 0})
		}
	}
}

// addCylinderZ emits a closed horizontal cylinder/frustum along Z from z0 (r0) to z1 (r1) at (cx, cy).
func (b *swmlMeshBuilder) AddCylinderZ(cx, cy, z0, z1, r0, r1 float64, segs int) {
	if z1 <= z0+1e-7 || (r0 <= 1e-7 && r1 <= 1e-7) || segs < 3 {
		return
	}
	dz := z1 - z0
	dr := r0 - r1
	slopeLen := math.Hypot(dz, dr)
	nz := dr / slopeLen
	nr := dz / slopeLen

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(am), math.Sin(am)

		p00 := [3]float64{cx + r0*c0, cy + r0*s0, z0}
		p10 := [3]float64{cx + r0*c1, cy + r0*s1, z0}
		p11 := [3]float64{cx + r1*c1, cy + r1*s1, z1}
		p01 := [3]float64{cx + r1*c0, cy + r1*s0, z1}

		nSide := swmlNormalize3([3]float64{nr * cm, nr * sm, nz})
		if r1 <= 1e-7 {
			b.AddTri(p10, p00, [3]float64{cx, cy, z1}, nSide)
		} else if r0 <= 1e-7 {
			b.AddTri([3]float64{cx, cy, z0}, p01, p11, nSide)
		} else {
			b.AddQuad(p10, p00, p01, p11, nSide)
		}

		if r1 > 1e-7 {
			b.AddTri([3]float64{cx, cy, z1}, p01, p11, [3]float64{0, 0, 1})
		}
		if r0 > 1e-7 {
			b.AddTri([3]float64{cx, cy, z0}, p10, p00, [3]float64{0, 0, -1})
		}
	}
}

// addRingX emits a hollow ring/wheel rim centered at (cy, cz) from x0 to x1 with inner radius rIn and outer radius rOut.
func (b *swmlMeshBuilder) AddRingX(cy, cz, x0, x1, rIn, rOut float64, segs int) {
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
		b.AddQuad(i01, o01, o11, i11, [3]float64{1, 0, 0})
		b.AddQuad(o00, i00, i10, o10, [3]float64{-1, 0, 0})
	}
}

// addRingZ emits a hollow ring centered at (cx, cy) from z0 to z1.
func (b *swmlMeshBuilder) AddRingZ(cx, cy, z0, z1, rIn, rOut float64, segs int) {
	if z1 <= z0+1e-7 || rOut <= rIn+1e-7 || segs < 3 {
		return
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(am), math.Sin(am)

		o00 := [3]float64{cx + rOut*c0, cy + rOut*s0, z0}
		o10 := [3]float64{cx + rOut*c1, cy + rOut*s1, z0}
		o11 := [3]float64{cx + rOut*c1, cy + rOut*s1, z1}
		o01 := [3]float64{cx + rOut*c0, cy + rOut*s0, z1}

		i00 := [3]float64{cx + rIn*c0, cy + rIn*s0, z0}
		i10 := [3]float64{cx + rIn*c1, cy + rIn*s1, z0}
		i11 := [3]float64{cx + rIn*c1, cy + rIn*s1, z1}
		i01 := [3]float64{cx + rIn*c0, cy + rIn*s0, z1}

		b.AddQuad(o10, o00, o01, o11, [3]float64{cm, sm, 0})
		b.AddQuad(i00, i10, i11, i01, [3]float64{-cm, -sm, 0})
		b.AddQuad(o01, i01, i11, o11, [3]float64{0, 0, 1})
		b.AddQuad(i00, o00, o10, i10, [3]float64{0, 0, -1})
	}
}

// swmlBuilders holds the 8 multi-material mesh builders for sawmill and lumberyard assets.
type swmlBuilders struct {
	roughBark       swmlMeshBuilder
	freshHeartwood  swmlMeshBuilder
	weatheredTimber swmlMeshBuilder
	castIron        swmlMeshBuilder
	bladeSteel      swmlMeshBuilder
	rustedTin       swmlMeshBuilder
	sawdustGold     swmlMeshBuilder
	workLamp        swmlMeshBuilder
}

// BuildSawmill generates a procedural logging camp, sawmill, or lumberyard prop asset
// resting flush on y = 0 with deterministic geometry, outward unit normals, world-scale UVs,
// tangents, and multi-material PBR slots.
func BuildSawmill(opts SawmillOptions) (*scenemodel.Built, SawmillReport, error) {
	norm, err := swmlResolveOptions(opts)
	if err != nil {
		return nil, SawmillReport{}, err
	}

	rng := swmlNewRNG(norm.seed)
	var sb swmlBuilders

	switch norm.assetType {
	case SawmillTypeBandSawmill:
		swmlBuildBandSawmill(&sb, norm.width, norm.depth, norm.height, rng)
	case SawmillTypeLogPile:
		swmlBuildLogPile(&sb, norm.width, norm.depth, norm.height, rng)
	case SawmillTypeLumberCart:
		swmlBuildLumberCart(&sb, norm.width, norm.depth, norm.height, rng)
	case SawmillTypeTimberCrane:
		swmlBuildTimberCrane(&sb, norm.width, norm.depth, norm.height, rng)
	case SawmillTypeWoodSplitter:
		swmlBuildWoodSplitter(&sb, norm.width, norm.depth, norm.height, rng)
	case SawmillTypePlanksStack:
		swmlBuildPlanksStack(&sb, norm.width, norm.depth, norm.height, rng)
	case SawmillTypeSawdustHopper:
		swmlBuildSawdustHopper(&sb, norm.width, norm.depth, norm.height, rng)
	case SawmillTypeSawmillYard:
		swmlBuildSawmillYard(&sb, norm.width, norm.depth, norm.height, rng)
	}

	type swmlSlot struct {
		name    string
		builder *swmlMeshBuilder
		mat     swmlMatDef
	}
	pal := norm.palette
	slots := []swmlSlot{
		{name: "rough_bark", builder: &sb.roughBark, mat: pal.roughBark},
		{name: "fresh_heartwood", builder: &sb.freshHeartwood, mat: pal.freshHeartwood},
		{name: "weathered_timber", builder: &sb.weatheredTimber, mat: pal.weatheredTimber},
		{name: "cast_iron", builder: &sb.castIron, mat: pal.castIron},
		{name: "blade_steel", builder: &sb.bladeSteel, mat: pal.bladeSteel},
		{name: "rusted_tin", builder: &sb.rustedTin, mat: pal.rustedTin},
		{name: "sawdust_gold", builder: &sb.sawdustGold, mat: pal.sawdustGold},
		{name: "work_lamp", builder: &sb.workLamp, mat: pal.workLamp},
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
		hasNormals  = true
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
		if len(mesh.Normals) != len(mesh.Positions) {
			hasNormals = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, SawmillReport{}, fmt.Errorf("scene: sawmill %s %s tangents: %w", norm.assetType, sl.name, err)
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
		if sl.mat.Emissive.X > 0 || sl.mat.Emissive.Y > 0 || sl.mat.Emissive.Z > 0 {
			hasEmissive = true
		}

		mat := scenemodel.Material{
			Name:      sl.name,
			BaseColor: sl.mat.Color,
			Roughness: sl.mat.Roughness,
			Metallic:  sl.mat.Metallic,
			Emissive:  sl.mat.Emissive,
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
		return nil, SawmillReport{}, fmt.Errorf("scene: sawmill %q produced no geometry", norm.assetType)
	}

	nodeName := "sawmill_" + strings.ReplaceAll(norm.assetType, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, SawmillReport{}, err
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

	report := SawmillReport{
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
		HasNormals:  hasNormals,
		HasTangents: hasTangents,
		HasEmissive: hasEmissive,
	}
	return built, report, nil
}

// BuildSawmillSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated sawmill
// or lumberyard GLB asset with crisp forest-clearing sunlight and hero camera framing.
func BuildSawmillSceneDoc(glbRelPath string, report SawmillReport) *sceneformat.SceneDoc {
	pal, ok := swmlResolvePalette(report.Style)
	if !ok {
		pal, _ = swmlResolvePalette(DefaultSawmillStyle)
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
	el := 0.28
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.8, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := swmlLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(140.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.76)
	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "sawmill_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    swmlRoundF32(camX),
			Y:    swmlRoundF32(camY),
			PosZ: swmlRoundF32(camZ),
			RotX: swmlRoundF32(camPitch),
			RotY: swmlRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "sawmill_sun",
			Name: "Forest Clearing Sun",
			X:    swmlRoundF32(cx - dist*0.72),
			Y:    swmlRoundF32(cy + dist*1.12),
			PosZ: swmlRoundF32(cz + dist*0.56),
			RotX: -0.74,
			RotY: -0.62,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "sawmill_rim",
			Name: "Timberline Sky Rim",
			X:    swmlRoundF32(cx + dist*0.80),
			Y:    swmlRoundF32(cy + dist*0.50),
			PosZ: swmlRoundF32(cz - dist*0.80),
			RotX: -0.32,
			RotY: 2.38,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "sawmill_worklamp",
			Name: "Sawmill Work Lamp",
			X:    swmlRoundF32(cx + spanX*0.24),
			Y:    swmlRoundF32(max(1.0, spanY*0.62)),
			PosZ: swmlRoundF32(cz + spanZ*0.30),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     swmlRoundF32(max(6.0, radius*2.8)),
			},
		},
		{
			ID:    modelID,
			Name:  "Sawmill " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Logging Sawmill - " + report.Type,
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

// BuildSawmillSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated sawmill or lumberyard asset.
func BuildSawmillSceneYAML(glbRelPath string, report SawmillReport) ([]byte, error) {
	if strings.TrimSpace(glbRelPath) == "" {
		return nil, fmt.Errorf("scene: sawmill scene model path cannot be empty")
	}
	doc := BuildSawmillSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate sawmill scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode sawmill scene: %w", err)
	}
	return raw, nil
}

func swmlLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(swmlClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func swmlRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}

// ============================================================================
// Shared Lumberyard Component Helpers
// ============================================================================

// swmlAddTimberLogZ emits a horizontal timber log along Z with rough bark barrel
// and fresh-cut heartwood end caps.
func swmlAddTimberLogZ(sb *swmlBuilders, cx, cy, z0, z1, r0, r1 float64, segs int) {
	sb.roughBark.AddCylinderZ(cx, cy, z0, z1, r0, r1, segs)
	// Slightly protruding fresh-cut end-grain discs so heartwood reads cleanly on both ends.
	sb.freshHeartwood.AddCylinderZ(cx, cy, z0-0.012, z0+0.008, r0*0.92, r0*0.92, segs)
	sb.freshHeartwood.AddCylinderZ(cx, cy, z1-0.008, z1+0.012, r1*0.92, r1*0.92, segs)
}

// swmlAddRailWheelX emits a flanged cast-iron narrow-gauge rail wheel oriented along X.
func swmlAddRailWheelX(sb *swmlBuilders, cx, cy, cz, radius, width float64) {
	hw := width * 0.5
	// Steel tread + inner flange.
	sb.bladeSteel.AddRingX(cy, cz, cx-hw, cx+hw, radius*0.76, radius, 14)
	sb.castIron.AddRingX(cy, cz, cx-hw*1.05, cx-hw*0.55, radius*0.72, radius*1.12, 14)
	// Cast-iron hub + 6 spokes.
	sb.castIron.AddCylinderX(cy, cz, cx-hw*1.15, cx+hw*1.15, radius*0.26, radius*0.26, 10)
	for i := range 6 {
		ang := float64(i) * math.Pi / 3.0
		sb.castIron.AddBeam(
			[3]float64{cx, cy, cz},
			[3]float64{cx, cy + radius*0.80*math.Cos(ang), cz + radius*0.80*math.Sin(ang)},
			width*0.42, radius*0.14,
		)
	}
}

// swmlAddRailTrackZ emits a grounded narrow-gauge timber-sleeper and steel-rail track along Z.
func swmlAddRailTrackZ(sb *swmlBuilders, cx, z0, z1, gauge float64, sleepers int) float64 {
	sleeperH := 0.08
	railH := 0.06
	halfG := gauge * 0.5
	sleeperW := gauge + 0.42
	if sleepers < 3 {
		sleepers = 3
	}
	for i := range sleepers {
		sz := z0 + 0.16 + (z1-z0-0.32)*float64(i)/float64(sleepers-1)
		sb.weatheredTimber.AddBox(cx-sleeperW*0.5, cx+sleeperW*0.5, 0, sleeperH, sz-0.075, sz+0.075)
		// Iron tie plates clamping rails to sleepers.
		for _, sx := range []float64{-halfG, halfG} {
			sb.castIron.AddBox(cx+sx-0.05, cx+sx+0.05, sleeperH, sleeperH+0.018, sz-0.05, sz+0.05)
		}
	}
	// Dual steel rails running the full length.
	for _, sx := range []float64{-halfG, halfG} {
		sb.castIron.AddBox(cx+sx-0.032, cx+sx+0.032, sleeperH, sleeperH+railH*0.65, z0, z1)
		sb.bladeSteel.AddBox(cx+sx-0.028, cx+sx+0.028, sleeperH+railH*0.65, sleeperH+railH, z0, z1)
	}
	return sleeperH + railH
}

// swmlAddWorkLamp emits a hanging industrial hooded work lamp with glowing bulb.
func swmlAddWorkLamp(sb *swmlBuilders, cx, topY, cz float64) {
	sb.castIron.AddCylinderY(cx, cz, topY-0.12, topY, 0.02, 0.02, 8)
	sb.rustedTin.AddCylinderY(cx, cz, topY-0.22, topY-0.10, 0.16, 0.05, 12)
	sb.workLamp.AddCylinderY(cx, cz, topY-0.30, topY-0.18, 0.065, 0.045, 10)
}

// swmlAddSawdustMound emits a layered conical sawdust pile resting on yBase.
func swmlAddSawdustMound(sb *swmlBuilders, cx, yBase, cz, radius, height float64) {
	sb.sawdustGold.AddCylinderY(cx, cz, yBase, yBase+height*0.45, radius, radius*0.62, 12)
	sb.sawdustGold.AddCylinderY(cx, cz, yBase+height*0.45, yBase+height, radius*0.62, radius*0.08, 12)
}

// ============================================================================
// Preset 1: band-sawmill
// Heavy cast-iron-and-timber horizontal band sawmill carriage on steel rails
// with flywheel blade guards, log clamps, fresh timber log, and work lamp.
// ============================================================================

func swmlBuildBandSawmill(sb *swmlBuilders, w, d, h float64, rng *swmlRNG) {
	hd := d * 0.5
	gauge := min(1.55, w*0.56)
	sleepers := max(8, int(math.Round(d/0.58)))

	// 1. Grounded timber sleepers and dual steel mill rails along Z.
	railTopY := swmlAddRailTrackZ(sb, 0, -hd, hd, gauge, sleepers)

	// 2. Heavy timber log-bed cross-bunks and cast-iron log dog clamps along the track.
	bunkH := 0.24
	bunkTopY := railTopY + bunkH
	bunkCount := max(4, int(math.Round(d/1.35)))
	for i := range bunkCount {
		bz := -hd*0.72 + (d*0.72*2.0)*float64(i)/float64(max(1, bunkCount-1))
		sb.castIron.AddBox(-gauge*0.46, gauge*0.46, railTopY, bunkTopY, bz-0.07, bz+0.07)
		// Vertical steel log-stop dogs on left side and screw clamp on right side.
		sb.bladeSteel.AddBox(-gauge*0.36, -gauge*0.31, bunkTopY, bunkTopY+0.34, bz-0.035, bz+0.035)
		if i == 1 || i == bunkCount-2 {
			sb.castIron.AddBox(gauge*0.30, gauge*0.42, bunkTopY, bunkTopY+0.26, bz-0.05, bz+0.05)
			sb.bladeSteel.AddCylinderX(bunkTopY+0.18, bz, gauge*0.18, gauge*0.48, 0.022, 0.022, 8)
		}
	}

	// 3. Large debarked pine timber log clamped on the bed, partially slabbed on top.
	logR := min(0.32, gauge*0.22)
	logY := bunkTopY + logR*0.92
	logZ0 := -hd * 0.68
	logZ1 := hd * 0.66
	swmlAddTimberLogZ(sb, -0.02, logY, logZ0, logZ1, logR*1.04, logR*0.96, 14)
	// Freshly sawn flat heartwood plank slab emerging behind the blade.
	carriageZ := rng.RangeF(-0.35, 0.25)
	sb.freshHeartwood.AddBox(-logR*0.86, logR*0.84, logY+logR*0.56, logY+logR*0.78, carriageZ+0.08, logZ1+0.01)

	// 4. Heavy cast-iron-and-timber sawmill gantry carriage straddling the rails.
	carrZ0 := carriageZ - 0.62
	carrZ1 := carriageZ + 0.62
	wheelR := 0.16
	wheelY := railTopY + wheelR
	for _, sx := range []float64{-gauge * 0.5, gauge * 0.5} {
		swmlAddRailWheelX(sb, sx, wheelY, carrZ0+0.14, wheelR, 0.08)
		swmlAddRailWheelX(sb, sx, wheelY, carrZ1-0.14, wheelR, 0.08)
		// Heavy cast-iron side bogie beam connecting front and rear wheels.
		sb.castIron.AddBox(sx-0.09, sx+0.09, wheelY+0.04, wheelY+0.24, carrZ0-0.04, carrZ1+0.04)
	}

	// Twin upright gantry columns + timber gussets + top tie beam.
	colTopY := h * 0.90
	colX := gauge*0.5 + 0.02
	for _, sx := range []float64{-colX, colX} {
		sb.castIron.AddBox(sx-0.10, sx+0.10, wheelY+0.22, colTopY, carriageZ-0.11, carriageZ+0.11)
		// Diagonal timber bracing down to the bogie ends.
		sb.weatheredTimber.AddBeam([3]float64{sx, wheelY + 0.24, carrZ0 + 0.08}, [3]float64{sx, colTopY * 0.72, carriageZ - 0.08}, 0.08, 0.08)
		sb.weatheredTimber.AddBeam([3]float64{sx, wheelY + 0.24, carrZ1 - 0.08}, [3]float64{sx, colTopY * 0.72, carriageZ + 0.08}, 0.08, 0.08)
		// Vertical steel elevation lead-screws beside each column.
		sb.bladeSteel.AddCylinderY(sx*0.86, carriageZ-0.16, wheelY+0.24, colTopY-0.06, 0.024, 0.024, 8)
	}
	// Overhead gantry header beam + top cross-shaft + elevation handwheel.
	sb.castIron.AddBox(-colX-0.14, colX+0.14, colTopY-0.14, colTopY+0.08, carriageZ-0.13, carriageZ+0.13)
	sb.weatheredTimber.AddBox(-colX-0.10, colX+0.10, colTopY+0.08, colTopY+0.18, carriageZ-0.10, carriageZ+0.10)
	sb.bladeSteel.AddCylinderX(colTopY+0.02, carriageZ-0.16, -colX-0.18, colX+0.22, 0.025, 0.025, 8)
	// Operator handwheel on the right side.
	sb.castIron.AddRingX(colTopY*0.64, carriageZ+0.22, colX+0.16, colX+0.22, 0.16, 0.21, 12)
	sb.castIron.AddCylinderX(colTopY*0.64, carriageZ+0.22, colX+0.08, colX+0.24, 0.035, 0.035, 8)

	// 5. Saw head carriage: twin band-saw flywheel housings, blade guard shroud, and taut steel blade.
	headY := logY + logR*0.66
	flyR := min(0.38, h*0.16)
	flyX := colX + 0.24
	// Main steel saw-head bridge bar.
	sb.castIron.AddBox(-flyX-flyR*0.8, flyX+flyR*0.8, headY+0.06, headY+0.34, carriageZ-0.16, carriageZ+0.16)
	// Left & right cylindrical flywheel guards (cast iron + rusted tin cover plates).
	for _, sx := range []float64{-flyX, flyX} {
		sb.castIron.AddCylinderZ(sx, headY+flyR*0.55, carriageZ-0.18, carriageZ+0.18, flyR, flyR, 14)
		sb.rustedTin.AddCylinderZ(sx, headY+flyR*0.55, carriageZ+0.16, carriageZ+0.21, flyR*0.94, flyR*0.88, 14)
		sb.bladeSteel.AddCylinderZ(sx, headY+flyR*0.55, carriageZ-0.21, carriageZ+0.24, 0.055, 0.055, 8)
	}
	// Exposed razor-sharp horizontal band-saw blade spanning across the log.
	sb.bladeSteel.AddBox(-flyX, flyX, headY-0.012, headY+0.012, carriageZ-0.028, carriageZ+0.028)
	// Drive motor / engine block mounted atop the left side of the saw head.
	sb.castIron.AddBox(-colX*0.75, -colX*0.10, headY+0.34, headY+0.78, carriageZ-0.22, carriageZ+0.22)
	sb.rustedTin.AddCylinderY(-colX*0.56, carriageZ-0.14, headY+0.78, headY+1.06, 0.045, 0.055, 8)
	// Sawdust exhaust chute on the right side dropping into a golden sawdust mound.
	sb.rustedTin.AddBeam(
		[3]float64{flyX + 0.10, headY + 0.16, carriageZ},
		[3]float64{flyX + 0.42, 0.36, carriageZ + 0.18},
		0.14, 0.14,
	)
	swmlAddSawdustMound(sb, flyX+0.44, 0, carriageZ+0.20, 0.48, 0.28)

	// 6. Overhead gooseneck work lamp mounted to the gantry crown.
	sb.castIron.AddBeam(
		[3]float64{0, colTopY + 0.12, carriageZ},
		[3]float64{0, h, carriageZ + 0.38},
		0.035, 0.035,
	)
	swmlAddWorkLamp(sb, 0, h, carriageZ+0.38)
}

// ============================================================================
// Preset 2: log-pile
// Tiered pyramid stack of debarked pine logs braced by heavy timber stakes
// and iron binding chains.
// ============================================================================

func swmlBuildLogPile(sb *swmlBuilders, w, d, h float64, rng *swmlRNG) {
	hw, hd := w*0.5, d*0.5
	skidR := 0.11

	// 1. Two transverse heavy timber ground skids resting flush on Y=0.
	for _, sz := range []float64{-hd * 0.56, hd * 0.56} {
		sb.weatheredTimber.AddBox(-hw*0.92, hw*0.92, 0, skidR*2.0, sz-0.11, sz+0.11)
	}
	baseY := skidR * 2.0

	// 2. Tiered pyramid stack of 4-3-2-1 debarked pine logs along Z.
	// Size log radius to fit both width and height cleanly.
	maxRByW := (w * 0.80) / 8.0
	maxRByH := (h - baseY) / (2.0 + 3.0*math.Sqrt(3.0))
	logR := min(maxRByW, maxRByH*1.12)
	logR = max(0.14, logR)
	rowStepY := logR * 1.72

	tiers := []int{4, 3, 2, 1}
	topPeakY := baseY
	for rowIdx, count := range tiers {
		cy := baseY + logR + float64(rowIdx)*rowStepY
		if cy+logR > h*1.08 && rowIdx >= 2 {
			break
		}
		topPeakY = cy + logR
		spanX := float64(count-1) * (logR * 2.02)
		for i := range count {
			cx := -spanX*0.5 + float64(i)*(logR*2.02) + rng.RangeF(-0.015, 0.015)
			rJitter := logR * rng.RangeF(0.95, 1.04)
			z0 := -hd*0.96 + rng.RangeF(-0.08, 0.08)
			z1 := hd*0.96 + rng.RangeF(-0.08, 0.08)
			swmlAddTimberLogZ(sb, cx, cy, z0, z1, rJitter*1.03, rJitter*0.97, 14)
		}
	}

	// 3. Heavy timber retention stakes + angled side braces flanking the bottom tiers.
	stakeX := float64(tiers[0])*logR + 0.14
	stakeH := min(h*0.82, baseY+rowStepY*2.2)
	for _, sx := range []float64{-stakeX, stakeX} {
		for _, sz := range []float64{-hd * 0.56, hd * 0.56} {
			sb.weatheredTimber.AddCylinderY(sx, sz, 0, stakeH, 0.075, 0.065, 8)
			// Diagonal timber strut bracing the stake outward.
			outX := sx + math.Copysign(0.42, sx)
			sb.weatheredTimber.AddBeam(
				[3]float64{outX, 0.06, sz},
				[3]float64{sx, stakeH * 0.72, sz},
				0.085, 0.085,
			)
			// Iron stake collar ring.
			sb.castIron.AddCylinderY(sx, sz, stakeH*0.66, stakeH*0.76, 0.085, 0.085, 8)
		}
	}

	// 4. Heavy iron binding chains draped over the log pyramid at two Z stations.
	for _, cz := range []float64{-hd * 0.42, hd * 0.42} {
		// Left-slope chain -> crown -> right-slope chain.
		pLeft := [3]float64{-stakeX, baseY + 0.15, cz}
		pMidL := [3]float64{-logR * 1.6, topPeakY - logR*1.1, cz}
		pPeak := [3]float64{0, topPeakY + 0.04, cz}
		pMidR := [3]float64{logR * 1.6, topPeakY - logR*1.1, cz}
		pRight := [3]float64{stakeX, baseY + 0.15, cz}
		sb.castIron.AddBeam(pLeft, pMidL, 0.042, 0.042)
		sb.castIron.AddBeam(pMidL, pPeak, 0.042, 0.042)
		sb.castIron.AddBeam(pPeak, pMidR, 0.042, 0.042)
		sb.castIron.AddBeam(pMidR, pRight, 0.042, 0.042)
		// Chain tension binder lever on the right stake.
		sb.bladeSteel.AddBeam(
			[3]float64{stakeX + 0.05, baseY + 0.25, cz},
			[3]float64{stakeX + 0.12, baseY + 0.65, cz},
			0.035, 0.035,
		)
	}

	// Small sawdust/bark scatter mounds near the base skids.
	swmlAddSawdustMound(sb, -stakeX*0.7, 0, hd*0.72, 0.34, 0.12)
	swmlAddSawdustMound(sb, stakeX*0.6, 0, -hd*0.75, 0.30, 0.10)
}

// ============================================================================
// Preset 3: lumber-cart
// Narrow-gauge iron-wheeled mill flatbed trolley loaded with neatly banded
// sawn planks.
// ============================================================================

func swmlBuildLumberCart(sb *swmlBuilders, w, d, h float64, rng *swmlRNG) {
	hd := d * 0.5
	gauge := min(0.92, w*0.56)
	sleepers := max(6, int(math.Round(d/0.46)))

	// 1. Short narrow-gauge timber-and-steel rail bed resting flush on Y=0.
	railTopY := swmlAddRailTrackZ(sb, 0, -hd, hd, gauge, sleepers)

	// 2. Four spoked flanged cast-iron wheels + solid axles + axle boxes.
	wheelR := min(0.22, h*0.14)
	wheelY := railTopY + wheelR
	cartZ0 := -hd * 0.76
	cartZ1 := hd * 0.76
	axleZ0 := cartZ0 + (cartZ1-cartZ0)*0.22
	axleZ1 := cartZ1 - (cartZ1-cartZ0)*0.22
	for _, az := range []float64{axleZ0, axleZ1} {
		swmlAddRailWheelX(sb, -gauge*0.5, wheelY, az, wheelR, 0.075)
		swmlAddRailWheelX(sb, gauge*0.5, wheelY, az, wheelR, 0.075)
		sb.castIron.AddCylinderX(wheelY, az, -gauge*0.58, gauge*0.58, 0.038, 0.038, 10)
		sb.castIron.AddBox(-gauge*0.60, -gauge*0.44, wheelY-0.06, wheelY+0.12, az-0.07, az+0.07)
		sb.castIron.AddBox(gauge*0.44, gauge*0.60, wheelY-0.06, wheelY+0.12, az-0.07, az+0.07)
	}

	// 3. Heavy timber-and-cast-iron flatbed chassis with end bumpers and push handle.
	bedW := min(w*0.86, gauge+0.58)
	hbW := bedW * 0.5
	deckY0 := wheelY + wheelR*0.62
	deckY1 := deckY0 + 0.14
	sb.castIron.AddBox(-hbW, hbW, deckY0, deckY0+0.08, cartZ0, cartZ1)
	sb.weatheredTimber.AddBox(-hbW+0.03, hbW-0.03, deckY0+0.08, deckY1, cartZ0+0.02, cartZ1-0.02)

	// Front and rear iron coupler bumpers.
	for _, bz := range []float64{cartZ0 - 0.08, cartZ1 + 0.08} {
		sb.castIron.AddBox(-0.22, 0.22, deckY0, deckY0+0.10, bz-0.06, bz+0.06)
		sb.bladeSteel.AddCylinderZ(0, deckY0+0.05, bz-0.09, bz+0.09, 0.04, 0.04, 8)
	}

	// Vertical iron-socketed side stakes holding the lumber stack.
	stakeH := max(0.55, h-deckY1-0.12)
	for _, sx := range []float64{-hbW + 0.05, hbW - 0.05} {
		for _, sz := range []float64{cartZ0 + 0.28, 0, cartZ1 - 0.28} {
			sb.castIron.AddBox(sx-0.05, sx+0.05, deckY0+0.02, deckY1+0.12, sz-0.05, sz+0.05)
			sb.weatheredTimber.AddBox(sx-0.035, sx+0.035, deckY1, deckY1+stakeH, sz-0.035, sz+0.035)
		}
	}

	// 4. Neatly banded stack of fresh-sawn lumber planks with cross-stickers.
	stackW := bedW - 0.22
	stackZ0 := cartZ0 - 0.14
	stackZ1 := cartZ1 + 0.14
	rows := 6
	cols := 5
	availH := max(0.45, h-deckY1-0.06)
	rowPitch := availH / float64(rows)
	plankH := rowPitch * 0.72
	stickerH := rowPitch - plankH
	plankW := (stackW - float64(cols-1)*0.022) / float64(cols)

	curY := deckY1 + 0.02
	for r := range rows {
		for c := range cols {
			px0 := -stackW*0.5 + float64(c)*(plankW+0.022)
			zOff0 := rng.RangeF(-0.04, 0.04)
			zOff1 := rng.RangeF(-0.04, 0.04)
			sb.freshHeartwood.AddBox(px0, px0+plankW, curY, curY+plankH, stackZ0+zOff0, stackZ1+zOff1)
		}
		curY += plankH
		if r < rows-1 {
			for _, sz := range []float64{cartZ0 + 0.32, 0, cartZ1 - 0.32} {
				sb.weatheredTimber.AddBox(-stackW*0.5, stackW*0.5, curY, curY+stickerH, sz-0.025, sz+0.025)
			}
		}
		curY += stickerH
	}

	// 5. Two steel banding straps wrapping the entire lumber bundle.
	for _, bz := range []float64{cartZ0 + 0.52, cartZ1 - 0.52} {
		sb.castIron.AddBox(-stackW*0.5-0.02, stackW*0.5+0.02, deckY1, deckY1+0.022, bz-0.022, bz+0.022)
		sb.castIron.AddBox(-stackW*0.5-0.02, stackW*0.5+0.02, curY-0.02, curY+0.015, bz-0.022, bz+0.022)
		sb.castIron.AddBox(-stackW*0.5-0.02, -stackW*0.5, deckY1, curY+0.015, bz-0.022, bz+0.022)
		sb.castIron.AddBox(stackW*0.5, stackW*0.5+0.02, deckY1, curY+0.015, bz-0.022, bz+0.022)
	}
}

// ============================================================================
// Preset 4: timber-crane
// Guyed wooden-and-steel logging derrick crane with jib boom, winch drum,
// hanging log tongs, and work lamp.
// ============================================================================

func swmlBuildTimberCrane(sb *swmlBuilders, w, d, h float64, rng *swmlRNG) {
	mastZ := -d * 0.16
	jibTipZ := d * 0.42
	mastH := h * 0.94

	// 1. Heavy timber cross-sill base crib and cast-iron pivot shoe resting on Y=0.
	sillSpan := min(2.4, w*0.58)
	sb.weatheredTimber.AddBox(-sillSpan*0.5, sillSpan*0.5, 0, 0.20, mastZ-0.22, mastZ+0.22)
	sb.weatheredTimber.AddBox(-0.22, 0.22, 0, 0.20, mastZ-sillSpan*0.48, mastZ+sillSpan*0.48)
	sb.castIron.AddCylinderY(0, mastZ, 0.20, 0.46, 0.34, 0.24, 12)

	// 2. Tall tapered vertical timber derrick mast with iron banding collars.
	sb.weatheredTimber.AddCylinderY(0, mastZ, 0.44, mastH, 0.20, 0.14, 12)
	for _, frac := range []float64{0.25, 0.55, 0.85, 0.98} {
		cy := mastH * frac
		r := 0.20*(1-frac) + 0.14*frac + 0.02
		sb.castIron.AddCylinderY(0, mastZ, cy-0.06, cy+0.06, r, r, 12)
	}
	// Mast crown iron cap + sheave wheel.
	sb.castIron.AddCylinderY(0, mastZ, mastH, h, 0.18, 0.12, 10)
	sb.bladeSteel.AddRingX(mastH-0.16, mastZ+0.20, -0.05, 0.05, 0.12, 0.20, 12)

	// 3. Two heavy back stiff-leg / guy-wire timber struts anchored to timber cribs.
	anchorX := w * 0.44
	anchorZ := -d * 0.44
	for _, sx := range []float64{-anchorX, anchorX} {
		// Grounded timber anchor crib + iron clevis.
		sb.weatheredTimber.AddBox(sx-0.28, sx+0.28, 0, 0.26, anchorZ-0.28, anchorZ+0.28)
		sb.castIron.AddBox(sx-0.12, sx+0.12, 0.26, 0.42, anchorZ-0.12, anchorZ+0.12)
		// Stiff-leg timber brace from anchor up to mast crown.
		sb.weatheredTimber.AddBeam([3]float64{sx, 0.34, anchorZ}, [3]float64{0, mastH - 0.18, mastZ}, 0.14, 0.14)
		// Steel guy cable parallel to brace.
		sb.bladeSteel.AddBeam([3]float64{sx, 0.42, anchorZ + 0.08}, [3]float64{0, mastH + 0.04, mastZ}, 0.025, 0.025)
		// Horizontal sill connecting anchor back to mast base.
		sb.weatheredTimber.AddBeam([3]float64{sx, 0.10, anchorZ}, [3]float64{0, 0.10, mastZ}, 0.16, 0.18)
	}

	// 4. Angled jib boom hinged at mast base extending up and forward toward +Z.
	boomStart := [3]float64{0, 0.72, mastZ + 0.20}
	boomTip := [3]float64{0, mastH * 0.84, jibTipZ}
	sb.weatheredTimber.AddBeam(boomStart, boomTip, 0.20, 0.22)
	// Cast-iron hinge bracket and mid-boom truss collars.
	sb.castIron.AddBox(-0.18, 0.18, 0.56, 0.90, mastZ+0.10, mastZ+0.36)
	midBoom := swmlScale3(swmlAdd3(boomStart, boomTip), 0.5)
	sb.castIron.AddBox(-0.14, 0.14, midBoom[1]-0.14, midBoom[1]+0.14, midBoom[2]-0.14, midBoom[2]+0.14)
	// Boom-tip pulley bracket and grooved steel sheave.
	sb.castIron.AddBox(-0.14, 0.14, boomTip[1]-0.16, boomTip[1]+0.16, boomTip[2]-0.14, boomTip[2]+0.18)
	sb.bladeSteel.AddRingX(boomTip[1]-0.18, boomTip[2]+0.08, -0.045, 0.045, 0.12, 0.20, 12)

	// Topping-lift wire cable from mast crown to boom tip.
	sb.bladeSteel.AddBeam([3]float64{0, mastH - 0.06, mastZ + 0.14}, [3]float64{0, boomTip[1] + 0.10, boomTip[2]}, 0.028, 0.028)

	// 5. Geared cast-iron winch drum mounted on the mast base.
	winchY := 1.25
	winchZ := mastZ - 0.34
	sb.castIron.AddBox(-0.36, 0.36, winchY-0.22, winchY+0.18, winchZ-0.18, mastZ-0.10)
	sb.castIron.AddCylinderX(winchY, winchZ, -0.32, 0.32, 0.16, 0.16, 12)
	sb.bladeSteel.AddRingX(winchY, winchZ, 0.32, 0.39, 0.18, 0.26, 14)
	sb.castIron.AddBeam([3]float64{0.38, winchY, winchZ}, [3]float64{0.56, winchY + 0.24, winchZ}, 0.04, 0.04)

	// Hoist cable from winch up mast, along boom, and down from boom tip to hanging log tongs.
	sb.bladeSteel.AddBeam([3]float64{0, winchY + 0.12, winchZ}, [3]float64{0, mastH - 0.16, mastZ + 0.20}, 0.024, 0.024)
	sb.bladeSteel.AddBeam([3]float64{0, mastH - 0.16, mastZ + 0.20}, [3]float64{0, boomTip[1] - 0.08, boomTip[2] + 0.08}, 0.024, 0.024)

	logY := max(0.85, h*0.20+rng.RangeF(-0.10, 0.12))
	logR := 0.26
	tongTopY := logY + logR + 0.44
	sb.bladeSteel.AddCylinderY(0, jibTipZ+0.08, tongTopY, boomTip[1]-0.18, 0.020, 0.020, 8)
	// Shackle ring and scissor log tongs gripping a suspended timber log.
	sb.castIron.AddRingZ(0, tongTopY, jibTipZ+0.04, jibTipZ+0.12, 0.06, 0.11, 10)
	for _, sx := range []float64{-1, 1} {
		pTop := [3]float64{0, tongTopY - 0.04, jibTipZ + 0.08}
		pKnee := [3]float64{sx * (logR + 0.12), logY + logR*0.65, jibTipZ + 0.08}
		pJaw := [3]float64{sx * (logR - 0.02), logY - 0.04, jibTipZ + 0.08}
		sb.bladeSteel.AddBeam(pTop, pKnee, 0.045, 0.045)
		sb.bladeSteel.AddBeam(pKnee, pJaw, 0.045, 0.045)
	}
	// Suspended debarked pine log held along X by the tongs.
	sb.roughBark.AddCylinderX(logY, jibTipZ+0.08, -1.15, 1.15, logR*1.03, logR*0.97, 14)
	sb.freshHeartwood.AddCylinderX(logY, jibTipZ+0.08, -1.16, -1.14, logR*0.92, logR*0.92, 14)
	sb.freshHeartwood.AddCylinderX(logY, jibTipZ+0.08, 1.14, 1.16, logR*0.90, logR*0.90, 14)

	// 6. Work lamp mounted on the mast head illuminating the hoist zone.
	swmlAddWorkLamp(sb, 0.24, mastH*0.72, mastZ+0.28)
}

// ============================================================================
// Preset 5: wood-splitter
// Chopping stump block with embedded steel splitting axe, stacked firewood
// cord, and X-legged sawhorse.
// ============================================================================

func swmlBuildWoodSplitter(sb *swmlBuilders, w, d, h float64, rng *swmlRNG) {
	hw, hd := w*0.5, d*0.5

	// 1. Wide flared chopping stump block resting flush on Y=0 near front-left.
	stumpX := -hw * 0.34
	stumpZ := hd * 0.18
	stumpH := min(0.76, h*0.52)
	stumpR := min(0.36, w*0.16)
	// Flared root base + trunk barrel + fresh cut heartwood top.
	sb.roughBark.AddCylinderY(stumpX, stumpZ, 0, stumpH*0.28, stumpR*1.22, stumpR*1.04, 14)
	sb.roughBark.AddCylinderY(stumpX, stumpZ, stumpH*0.28, stumpH, stumpR*1.04, stumpR*0.98, 14)
	sb.freshHeartwood.AddCylinderY(stumpX, stumpZ, stumpH-0.015, stumpH+0.01, stumpR*0.92, stumpR*0.92, 14)

	// 2. Embedded steel splitting axe lodged into the chopping block.
	axeX := stumpX + 0.04
	axeZ := stumpZ + 0.02
	// Wedged steel axe head embedded into the top face.
	sb.bladeSteel.AddBox(axeX-0.035, axeX+0.035, stumpH-0.02, stumpH+0.16, axeZ-0.11, axeZ+0.12)
	sb.castIron.AddBox(axeX-0.042, axeX+0.042, stumpH+0.08, stumpH+0.17, axeZ-0.12, axeZ-0.03)
	// Angled hickory axe handle rising cleanly from the eye.
	sb.weatheredTimber.AddBeam(
		[3]float64{axeX, stumpH + 0.12, axeZ - 0.06},
		[3]float64{axeX + 0.24, min(h, stumpH+0.82), axeZ - 0.32},
		0.042, 0.055,
	)

	// Freshly split firewood billet resting beside the axe on the stump.
	sb.freshHeartwood.AddBox(stumpX-0.22, stumpX-0.08, stumpH, stumpH+0.30, stumpZ-0.12, stumpZ+0.04)
	sb.roughBark.AddBox(stumpX-0.24, stumpX-0.20, stumpH, stumpH+0.30, stumpZ-0.12, stumpZ+0.04)

	// Wood-chip and sawdust ring around the chopping stump.
	swmlAddSawdustMound(sb, stumpX+0.26, 0, stumpZ+0.22, 0.36, 0.11)

	// 3. Stacked firewood cord rack along the back edge.
	rackZ := -hd * 0.44
	rackW := w * 0.78
	rackH := min(1.18, h*0.80)
	// Two ground rails + twin vertical end-posts with iron straps.
	sb.weatheredTimber.AddBox(-rackW*0.5, rackW*0.5, 0, 0.07, rackZ-0.16, rackZ-0.08)
	sb.weatheredTimber.AddBox(-rackW*0.5, rackW*0.5, 0, 0.07, rackZ+0.08, rackZ+0.16)
	for _, sx := range []float64{-rackW * 0.5, rackW * 0.5} {
		sb.weatheredTimber.AddBox(sx-0.05, sx+0.05, 0, rackH, rackZ-0.16, rackZ-0.06)
		sb.weatheredTimber.AddBox(sx-0.05, sx+0.05, 0, rackH, rackZ+0.06, rackZ+0.16)
		sb.castIron.AddBox(sx-0.06, sx+0.06, rackH*0.84, rackH*0.92, rackZ-0.17, rackZ+0.17)
	}
	// Rows of neatly stacked split firewood billets.
	billetRows := 5
	billetCols := 8
	billetW := (rackW - 0.20) / float64(billetCols)
	billetH := (rackH - 0.18) / float64(billetRows)
	for r := range billetRows {
		by0 := 0.08 + float64(r)*billetH
		for c := range billetCols {
			bx0 := -rackW*0.5 + 0.10 + float64(c)*billetW + rng.RangeF(-0.008, 0.008)
			bz0 := rackZ - 0.22 + rng.RangeF(-0.03, 0.03)
			bz1 := rackZ + 0.22 + rng.RangeF(-0.03, 0.03)
			sb.freshHeartwood.AddBox(bx0+0.01, bx0+billetW-0.01, by0+0.01, by0+billetH-0.01, bz0, bz1)
			// Bark cap on top of each split billet.
			sb.roughBark.AddBox(bx0+0.01, bx0+billetW-0.01, by0+billetH-0.035, by0+billetH-0.008, bz0, bz1)
		}
	}

	// 4. Classic X-legged timber sawhorse on the front-right holding a log to be bucked.
	horseX := hw * 0.38
	horseZ := hd * 0.24
	horseLen := min(0.95, w*0.38)
	horseH := min(0.84, h*0.58)
	for _, ox := range []float64{-horseLen * 0.36, horseLen * 0.36} {
		lx := horseX + ox
		sb.weatheredTimber.AddBeam([3]float64{lx, 0, horseZ - 0.34}, [3]float64{lx, horseH, horseZ + 0.20}, 0.065, 0.065)
		sb.weatheredTimber.AddBeam([3]float64{lx, 0, horseZ + 0.34}, [3]float64{lx, horseH, horseZ - 0.20}, 0.065, 0.065)
		sb.castIron.AddCylinderX(horseH*0.62, horseZ, lx-0.05, lx+0.05, 0.025, 0.025, 8)
	}
	// Longitudinal stretcher bars connecting the X-frames.
	sb.weatheredTimber.AddBox(horseX-horseLen*0.42, horseX+horseLen*0.42, horseH*0.34, horseH*0.42, horseZ-0.22, horseZ-0.16)
	sb.weatheredTimber.AddBox(horseX-horseLen*0.42, horseX+horseLen*0.42, horseH*0.34, horseH*0.42, horseZ+0.16, horseZ+0.22)
	// Bucking log cradled in the sawhorse V-notch.
	sb.roughBark.AddCylinderX(horseH*0.80, horseZ, horseX-horseLen*0.64, horseX+horseLen*0.64, 0.11, 0.10, 12)
	sb.freshHeartwood.AddCylinderX(horseH*0.80, horseZ, horseX-horseLen*0.65, horseX-horseLen*0.63, 0.095, 0.095, 12)
	sb.freshHeartwood.AddCylinderX(horseH*0.80, horseZ, horseX+horseLen*0.63, horseX+horseLen*0.65, 0.088, 0.088, 12)
}

// ============================================================================
// Preset 6: planks-stack
// Stickered air-drying kiln stack of fresh lumber boards under a corrugated
// tin rain cap.
// ============================================================================

func swmlBuildPlanksStack(sb *swmlBuilders, w, d, h float64, rng *swmlRNG) {
	hw, hd := w*0.5, d*0.5
	stackW := w * 0.78
	stackD := d * 0.88

	// 1. Three heavy weathered-timber foundation bolsters resting flush on Y=0.
	bolsterH := 0.18
	for _, bz := range []float64{-stackD * 0.42, 0, stackD * 0.42} {
		sb.weatheredTimber.AddBox(-stackW*0.54, stackW*0.54, 0, bolsterH, bz-0.09, bz+0.09)
	}

	// 2. Multi-tier stickered air-drying stack of fresh-sawn boards.
	roofBaseY := h * 0.84
	tiers := 9
	cols := 6
	availH := max(0.60, roofBaseY-bolsterH-0.08)
	tierPitch := availH / float64(tiers)
	boardH := tierPitch * 0.66
	stickerH := tierPitch - boardH
	boardW := (stackW - float64(cols-1)*0.03) / float64(cols)

	curY := bolsterH
	for t := range tiers {
		for c := range cols {
			bx0 := -stackW*0.5 + float64(c)*(boardW+0.03)
			z0 := -stackD*0.5 + rng.RangeF(-0.04, 0.04)
			z1 := stackD*0.5 + rng.RangeF(-0.04, 0.04)
			sb.freshHeartwood.AddBox(bx0, bx0+boardW, curY, curY+boardH, z0, z1)
		}
		curY += boardH
		if t < tiers-1 {
			for _, sz := range []float64{-stackD * 0.42, -stackD * 0.14, stackD * 0.14, stackD * 0.42} {
				sb.weatheredTimber.AddBox(-stackW*0.52, stackW*0.52, curY, curY+stickerH, sz-0.025, sz+0.025)
			}
		}
		curY += stickerH
	}

	// Steel strapping bands binding the middle of the stack.
	for _, sz := range []float64{-stackD * 0.28, stackD * 0.28} {
		sb.castIron.AddBox(-stackW*0.52, stackW*0.52, bolsterH, bolsterH+0.02, sz-0.02, sz+0.02)
		sb.castIron.AddBox(-stackW*0.52, stackW*0.52, curY-0.02, curY+0.015, sz-0.02, sz+0.02)
		sb.castIron.AddBox(-stackW*0.52, -stackW*0.50, bolsterH, curY+0.015, sz-0.02, sz+0.02)
		sb.castIron.AddBox(stackW*0.50, stackW*0.52, bolsterH, curY+0.015, sz-0.02, sz+0.02)
	}

	// 3. Sloped timber purlin frame + corrugated tin rain cap overhanging the stack.
	roofYLow := curY + 0.06
	roofYHigh := h - 0.06
	for _, pz := range []float64{-stackD * 0.42, 0, stackD * 0.42} {
		// Tapered wedge spacer giving the rain cap a shedding slope across X.
		sb.weatheredTimber.AddBox(-stackW*0.50, -stackW*0.36, curY, roofYHigh-0.05, pz-0.05, pz+0.05)
		sb.weatheredTimber.AddBox(stackW*0.36, stackW*0.50, curY, roofYLow+0.04, pz-0.05, pz+0.05)
		sb.weatheredTimber.AddBeam(
			[3]float64{-hw, roofYHigh - 0.04, pz},
			[3]float64{hw, roofYLow, pz},
			0.07, 0.08,
		)
	}

	// Corrugated tin rain-cap ribs running along X across the full depth.
	ribs := max(12, int(math.Round(d/0.24)))
	ribW := (d * 1.02) / float64(ribs)
	for i := range ribs {
		rz := -hd*1.02 + (float64(i)+0.5)*ribW
		thick := 0.028
		if i%2 == 0 {
			thick = 0.052
		}
		sb.rustedTin.AddBeam(
			[3]float64{-hw * 1.04, roofYHigh, rz},
			[3]float64{hw * 1.04, roofYLow + 0.04, rz},
			ribW*0.94, thick,
		)
	}

	// Heavy timber ballast blocks resting on top of the tin roof to anchor against wind.
	for _, bz := range []float64{-stackD * 0.30, stackD * 0.30} {
		sb.weatheredTimber.AddBox(-0.22, 0.22, 0.5*(roofYLow+roofYHigh)+0.03, 0.5*(roofYLow+roofYHigh)+0.16, bz-0.09, bz+0.09)
	}
}

// ============================================================================
// Preset 7: sawdust-hopper
// Elevated timber-and-steel conical sawdust collection silo with blower duct,
// cyclone separator, and drive-through truck bay.
// ============================================================================

func swmlBuildSawdustHopper(sb *swmlBuilders, w, d, h float64, rng *swmlRNG) {
	legX := w * 0.36
	legZ := d * 0.34
	bayH := h * 0.44
	binTopY := h * 0.78

	// 1. Four heavy trestle columns on cast-iron footings forming an open truck bay.
	for _, sx := range []float64{-legX, legX} {
		for _, sz := range []float64{-legZ, legZ} {
			// Cast-iron footing shoe resting flush on Y=0.
			sb.castIron.AddBox(sx-0.20, sx+0.20, 0, 0.16, sz-0.20, sz+0.20)
			// Heavy timber support post.
			sb.weatheredTimber.AddBox(sx-0.12, sx+0.12, 0.16, binTopY, sz-0.12, sz+0.12)
			// Iron collar straps at bay deck level.
			sb.castIron.AddBox(sx-0.14, sx+0.14, bayH-0.08, bayH+0.08, sz-0.14, sz+0.14)
		}
	}

	// Perimeter ring beams + X-bracing on left and right sides (leaving front/back open for trucks).
	sb.weatheredTimber.AddBox(-legX-0.14, legX+0.14, bayH-0.14, bayH+0.10, -legZ-0.12, -legZ+0.12)
	sb.weatheredTimber.AddBox(-legX-0.14, legX+0.14, bayH-0.14, bayH+0.10, legZ-0.12, legZ+0.12)
	sb.weatheredTimber.AddBox(-legX-0.12, -legX+0.12, bayH-0.14, bayH+0.10, -legZ-0.14, legZ+0.14)
	sb.weatheredTimber.AddBox(legX-0.12, legX+0.12, bayH-0.14, bayH+0.10, -legZ-0.14, legZ+0.14)
	for _, sx := range []float64{-legX, legX} {
		sb.weatheredTimber.AddBeam([3]float64{sx, 0.24, -legZ}, [3]float64{sx, bayH - 0.10, legZ}, 0.10, 0.10)
		sb.weatheredTimber.AddBeam([3]float64{sx, 0.24, legZ}, [3]float64{sx, bayH - 0.10, -legZ}, 0.10, 0.10)
	}

	// 2. Elevated cylindrical/octagonal steel-clad storage silo + conical discharge hopper.
	siloR := min(legX, legZ) * 0.96
	chuteY := bayH * 0.56
	// Lower inverted conical steel hopper tapering down into the truck bay.
	sb.rustedTin.AddCylinderY(0, 0, chuteY, bayH+0.06, 0.34, siloR, 14)
	// Cast-iron discharge gate box and manual pull lever.
	sb.castIron.AddBox(-0.38, 0.38, chuteY-0.22, chuteY+0.06, -0.38, 0.38)
	sb.bladeSteel.AddBeam([3]float64{0.36, chuteY - 0.08, 0}, [3]float64{0.82, chuteY - 0.26, 0}, 0.035, 0.035)
	// Upper storage bin cylinder with cast-iron stiffening rings.
	sb.rustedTin.AddCylinderY(0, 0, bayH+0.06, binTopY, siloR, siloR, 14)
	for _, frac := range []float64{0.15, 0.50, 0.85} {
		ry := bayH + (binTopY-bayH)*frac
		sb.castIron.AddCylinderY(0, 0, ry-0.04, ry+0.04, siloR+0.04, siloR+0.04, 14)
	}
	// Conical sheet-metal silo roof cap.
	roofTopY := h * 0.90
	sb.rustedTin.AddCylinderY(0, 0, binTopY, roofTopY, siloR*1.08, 0.22, 14)

	// 3. Roof-mounted cyclone separator + sloped blower intake duct from ground blower housing.
	cycX := -legX * 0.38
	cycZ := -legZ * 0.20
	sb.castIron.AddCylinderY(cycX, cycZ, roofTopY-0.18, h, 0.34, 0.34, 12)
	sb.bladeSteel.AddCylinderY(cycX, cycZ, h-0.12, h+0.02, 0.18, 0.18, 10)
	// Ground-level blower fan box on the left side.
	fanX := -w * 0.44
	fanZ := -legZ * 0.55
	sb.castIron.AddBox(fanX-0.34, fanX+0.34, 0, 0.68, fanZ-0.32, fanZ+0.32)
	sb.rustedTin.AddCylinderX(0.38, fanZ, fanX-0.42, fanX+0.42, 0.28, 0.28, 12)
	// Sloped sheet-metal blower duct climbing from fan to cyclone.
	sb.rustedTin.AddBeam(
		[3]float64{fanX, 0.64, fanZ},
		[3]float64{cycX - 0.24, roofTopY + 0.16, cycZ},
		0.24, 0.24,
	)

	// 4. Steel access ladder on the right front leg + work lamp illuminating the bay.
	ladX := legX + 0.18
	ladZ := legZ - 0.10
	sb.castIron.AddBox(ladX-0.025, ladX+0.025, 0.08, binTopY+0.15, ladZ-0.22, ladZ-0.17)
	sb.castIron.AddBox(ladX-0.025, ladX+0.025, 0.08, binTopY+0.15, ladZ+0.17, ladZ+0.22)
	rungs := max(8, int(math.Round(binTopY/0.34)))
	for i := range rungs {
		ry := 0.26 + (binTopY-0.36)*float64(i)/float64(max(1, rungs-1))
		sb.bladeSteel.AddCylinderZ(ladX, ry, ladZ-0.20, ladZ+0.20, 0.016, 0.016, 6)
	}

	swmlAddWorkLamp(sb, 0, bayH-0.14, legZ-0.14)

	// 5. Golden sawdust spill mound directly beneath the discharge gate on Y=0.
	swmlAddSawdustMound(sb, rng.RangeF(-0.08, 0.08), 0, rng.RangeF(-0.08, 0.08), min(1.05, legX*0.72), 0.36)
}

// ============================================================================
// Preset 8: sawmill-yard
// Curated lumberyard vignette combining band sawmill, log pile, lumber cart,
// planks stack, timber crane, and wood splitter on a grounded timber-curbed pad.
// ============================================================================

func swmlMergeSub(dst, src *swmlBuilders, ox, oy, oz float64) {
	mergeOne := func(d, s *swmlMeshBuilder) {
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
	mergeOne(&dst.roughBark, &src.roughBark)
	mergeOne(&dst.freshHeartwood, &src.freshHeartwood)
	mergeOne(&dst.weatheredTimber, &src.weatheredTimber)
	mergeOne(&dst.castIron, &src.castIron)
	mergeOne(&dst.bladeSteel, &src.bladeSteel)
	mergeOne(&dst.rustedTin, &src.rustedTin)
	mergeOne(&dst.sawdustGold, &src.sawdustGold)
	mergeOne(&dst.workLamp, &src.workLamp)
}

func swmlBuildSawmillYard(sb *swmlBuilders, w, d, h float64, rng *swmlRNG) {
	hw, hd := w*0.5, d*0.5
	yardH := 0.16

	// Grounded timber-curbed compacted sawdust yard base resting flush on Y=0.
	sb.weatheredTimber.AddBox(-hw, hw, 0, yardH, -hd, hd)
	sb.sawdustGold.AddBox(-hw+0.24, hw-0.24, yardH*0.55, yardH+0.03, -hd+0.24, hd-0.24)
	yardY := yardH + 0.03

	place := func(ox, oz float64, build func(sub *swmlBuilders)) {
		var sub swmlBuilders
		build(&sub)
		swmlMergeSub(sb, &sub, ox, yardY, oz)
	}

	// 1. Hero Band Sawmill in the center-left work lane.
	place(-hw*0.26, -hd*0.04, func(sub *swmlBuilders) {
		swmlBuildBandSawmill(sub, min(3.0, w*0.24), min(5.8, d*0.50), min(2.5, h*0.42), rng)
	})

	// 2. Tiered Log Pile staged in the back-left staging area.
	place(-hw*0.56, -hd*0.46, func(sub *swmlBuilders) {
		swmlBuildLogPile(sub, min(3.2, w*0.26), min(3.8, d*0.34), 1.95, rng)
	})

	// 3. Tall Guyed Timber Crane rising in the back-right quadrant.
	place(hw*0.40, -hd*0.32, func(sub *swmlBuilders) {
		swmlBuildTimberCrane(sub, min(4.0, w*0.32), min(4.2, d*0.38), max(5.2, h-yardY), rng)
	})

	// 4. Loaded Lumber Cart rolling forward in the front-left lane.
	place(-hw*0.58, hd*0.42, func(sub *swmlBuilders) {
		swmlBuildLumberCart(sub, 1.7, 3.0, 1.55, rng)
	})

	// 5. Air-Drying Planks Stack under corrugated tin cap in the front-right quadrant.
	place(hw*0.48, hd*0.42, func(sub *swmlBuilders) {
		swmlBuildPlanksStack(sub, 2.2, 3.8, 1.95, rng)
	})

	// 6. Wood Splitter chopping station tucked in the front-center clearing.
	place(hw*0.04, hd*0.52, func(sub *swmlBuilders) {
		swmlBuildWoodSplitter(sub, 2.3, 2.0, 1.4, rng)
	})

	// 7. Split-rail timber fence along the back perimeter of the lumberyard.
	for i := range 7 {
		px := -hw + 0.55 + (w-1.10)*float64(i)/6.0
		sb.weatheredTimber.AddBox(px-0.06, px+0.06, yardY, yardY+0.96, -hd+0.22, -hd+0.34)
	}
	sb.weatheredTimber.AddBox(-hw+0.55, hw-0.55, yardY+0.72, yardY+0.82, -hd+0.25, -hd+0.31)
	sb.weatheredTimber.AddBox(-hw+0.55, hw-0.55, yardY+0.36, yardY+0.46, -hd+0.25, -hd+0.31)
}
