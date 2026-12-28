package scenefloristry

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

// Supported procedural bakery and kitchen interior prop presets for BuildBakery.
const (
	BakeryTypeBrickOven      = "brick-oven"
	BakeryTypePrepCounter    = "prep-counter"
	BakeryTypeBreadRack      = "bread-rack"
	BakeryTypeCauldronHearth = "cauldron-hearth"
	BakeryTypeSpiceShelf     = "spice-shelf"
	BakeryTypeButcherBlock   = "butcher-block"
	BakeryTypePastryCase     = "pastry-case"
	BakeryTypeBakeryInterior = "bakery-interior"
)

// Supported architectural and material styles for BuildBakery.
const (
	BakeryStyleRusticStone  = "rustic-stone"
	BakeryStyleParisianCafe = "parisian-cafe"
	BakeryStyleCottageOak   = "cottage-oak"
	BakeryStyleModernBistro = "modern-bistro"
)

// Default parameters for procedural bakery and kitchen interior generation.
const (
	DefaultBakeryType  = BakeryTypeBrickOven
	DefaultBakeryStyle = BakeryStyleRusticStone
	DefaultBakerySeed  = int64(1)
)

// BakeryTypes returns all 8 supported bakery and kitchen preset names in canonical order.
func BakeryTypes() []string {
	return []string{
		BakeryTypeBrickOven,
		BakeryTypePrepCounter,
		BakeryTypeBreadRack,
		BakeryTypeCauldronHearth,
		BakeryTypeSpiceShelf,
		BakeryTypeButcherBlock,
		BakeryTypePastryCase,
		BakeryTypeBakeryInterior,
	}
}

// BakeryStyles returns all 4 supported bakery material style names in canonical order.
func BakeryStyles() []string {
	return []string{
		BakeryStyleRusticStone,
		BakeryStyleParisianCafe,
		BakeryStyleCottageOak,
		BakeryStyleModernBistro,
	}
}

// BakeryOptions configures procedural bakery and kitchen interior prop generation.
// Generated assets are ground-aligned with their bottom resting flush on Y = 0 and front facing +Z.
type BakeryOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// BakeryReport summarizes a generated procedural bakery or kitchen interior asset.
type BakeryReport struct {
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

type bkyMatDef struct {
	Color     math3d.Vec4 `json:"-" yaml:"-" xml:"-"`
	Roughness float32     `json:"-" yaml:"-" xml:"-"`
	Metallic  float32     `json:"-" yaml:"-" xml:"-"`
	Emissive  math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
}

type bkyPalette struct {
	brickMasonry    bkyMatDef
	hearthStone     bkyMatDef
	oakTimber       bkyMatDef
	darkWood        bkyMatDef
	flourDough      bkyMatDef
	breadCrust      bkyMatDef
	wroughtIron     bkyMatDef
	burnishedCopper bkyMatDef
	ceramicGlaze    bkyMatDef
	displayGlass    bkyMatDef
	emberGlow       bkyMatDef
	herbGreen       bkyMatDef
	berrySoup       bkyMatDef
	linenCloth      bkyMatDef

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
	exposure   float32
	fogDensity float32
}

type bkyDims struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

type bkyResolvedOptions struct {
	preset  string
	style   string
	defDims bkyDims
	width   float64
	depth   float64
	height  float64
	seed    int64
	palette bkyPalette
}

func bkyDefaultDims(preset string) (bkyDims, bool) {
	switch preset {
	case BakeryTypeBrickOven:
		return bkyDims{Width: 1.85, Depth: 1.65, Height: 2.45}, true
	case BakeryTypePrepCounter:
		return bkyDims{Width: 2.10, Depth: 0.95, Height: 1.12}, true
	case BakeryTypeBreadRack:
		return bkyDims{Width: 1.60, Depth: 0.68, Height: 2.05}, true
	case BakeryTypeCauldronHearth:
		return bkyDims{Width: 1.90, Depth: 1.40, Height: 1.95}, true
	case BakeryTypeSpiceShelf:
		return bkyDims{Width: 1.55, Depth: 0.42, Height: 1.48}, true
	case BakeryTypeButcherBlock:
		return bkyDims{Width: 1.05, Depth: 0.85, Height: 1.08}, true
	case BakeryTypePastryCase:
		return bkyDims{Width: 1.75, Depth: 0.88, Height: 1.38}, true
	case BakeryTypeBakeryInterior:
		return bkyDims{Width: 6.20, Depth: 4.80, Height: 3.10}, true
	default:
		return bkyDims{}, false
	}
}

func bkyHexColor(hex string) math3d.Vec4 {
	return bkyHexColorAlpha(hex, 1.0)
}

func bkyHexColorAlpha(hex string, alpha float32) math3d.Vec4 {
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

func bkyHexEmissive(hex string, strength float32) math3d.Vec3 {
	c := bkyHexColor(hex)
	return math3d.Vec3{X: c.X * strength, Y: c.Y * strength, Z: c.Z * strength}
}

func bkyResolvePalette(style string) (bkyPalette, bool) {
	switch style {
	case BakeryStyleRusticStone:
		return bkyPalette{
			brickMasonry:    bkyMatDef{Color: bkyHexColor("#9c4d34"), Roughness: 0.88, Metallic: 0.0},
			hearthStone:     bkyMatDef{Color: bkyHexColor("#777067"), Roughness: 0.90, Metallic: 0.0},
			oakTimber:       bkyMatDef{Color: bkyHexColor("#946438"), Roughness: 0.72, Metallic: 0.0},
			darkWood:        bkyMatDef{Color: bkyHexColor("#4f321c"), Roughness: 0.80, Metallic: 0.0},
			flourDough:      bkyMatDef{Color: bkyHexColor("#f0e6d2"), Roughness: 0.92, Metallic: 0.0},
			breadCrust:      bkyMatDef{Color: bkyHexColor("#be7a34"), Roughness: 0.74, Metallic: 0.0},
			wroughtIron:     bkyMatDef{Color: bkyHexColor("#2a2c30"), Roughness: 0.44, Metallic: 0.86},
			burnishedCopper: bkyMatDef{Color: bkyHexColor("#c47344"), Roughness: 0.28, Metallic: 0.90},
			ceramicGlaze:    bkyMatDef{Color: bkyHexColor("#d6c2a1"), Roughness: 0.36, Metallic: 0.04},
			displayGlass:    bkyMatDef{Color: bkyHexColorAlpha("#d8ebe6", 0.34), Roughness: 0.08, Metallic: 0.08},
			emberGlow:       bkyMatDef{Color: bkyHexColor("#ff6216"), Roughness: 0.32, Metallic: 0.0, Emissive: bkyHexEmissive("#ff5e12", 3.6)},
			herbGreen:       bkyMatDef{Color: bkyHexColor("#4c6e3b"), Roughness: 0.84, Metallic: 0.0},
			berrySoup:       bkyMatDef{Color: bkyHexColor("#9c3224"), Roughness: 0.24, Metallic: 0.02},
			linenCloth:      bkyMatDef{Color: bkyHexColor("#dfd0b4"), Roughness: 0.88, Metallic: 0.0},
			skyZenith:       "#2a201b",
			skyHorizon:      "#583e2b",
			skyGround:       "#221812",
			ambientHex:      "#ffe2bd",
			fogHex:          "#443022",
			keyHex:          "#ffdfad",
			rimHex:          "#9cb6d4",
			pointHex:        "#ff8f3a",
			ambInt:          0.42,
			iblInt:          0.48,
			keyInt:          2.10,
			rimInt:          0.65,
			pointInt:        2.40,
			exposure:        1.05,
			fogDensity:      0.012,
		}, true
	case BakeryStyleParisianCafe:
		return bkyPalette{
			brickMasonry:    bkyMatDef{Color: bkyHexColor("#d8ccb8"), Roughness: 0.78, Metallic: 0.0},
			hearthStone:     bkyMatDef{Color: bkyHexColor("#c5beb2"), Roughness: 0.56, Metallic: 0.02},
			oakTimber:       bkyMatDef{Color: bkyHexColor("#73452c"), Roughness: 0.52, Metallic: 0.02},
			darkWood:        bkyMatDef{Color: bkyHexColor("#3a2117"), Roughness: 0.56, Metallic: 0.02},
			flourDough:      bkyMatDef{Color: bkyHexColor("#f7f1e4"), Roughness: 0.86, Metallic: 0.0},
			breadCrust:      bkyMatDef{Color: bkyHexColor("#cf8c3c"), Roughness: 0.66, Metallic: 0.0},
			wroughtIron:     bkyMatDef{Color: bkyHexColor("#22242a"), Roughness: 0.34, Metallic: 0.88},
			burnishedCopper: bkyMatDef{Color: bkyHexColor("#d8a94c"), Roughness: 0.22, Metallic: 0.94},
			ceramicGlaze:    bkyMatDef{Color: bkyHexColor("#e8e4da"), Roughness: 0.24, Metallic: 0.04},
			displayGlass:    bkyMatDef{Color: bkyHexColorAlpha("#e2f0f5", 0.30), Roughness: 0.06, Metallic: 0.10},
			emberGlow:       bkyMatDef{Color: bkyHexColor("#ff6e20"), Roughness: 0.30, Metallic: 0.0, Emissive: bkyHexEmissive("#ff6a1a", 3.4)},
			herbGreen:       bkyMatDef{Color: bkyHexColor("#4d7a48"), Roughness: 0.78, Metallic: 0.0},
			berrySoup:       bkyMatDef{Color: bkyHexColor("#8e1e36"), Roughness: 0.20, Metallic: 0.04},
			linenCloth:      bkyMatDef{Color: bkyHexColor("#7a2430"), Roughness: 0.82, Metallic: 0.0},
			skyZenith:       "#342d2a",
			skyHorizon:      "#7d6654",
			skyGround:       "#2c2420",
			ambientHex:      "#fff0d8",
			fogHex:          "#5c4c40",
			keyHex:          "#fff0d2",
			rimHex:          "#b8cce2",
			pointHex:        "#ffaa52",
			ambInt:          0.52,
			iblInt:          0.62,
			keyInt:          2.25,
			rimInt:          0.75,
			pointInt:        2.10,
			exposure:        1.08,
			fogDensity:      0.008,
		}, true
	case BakeryStyleCottageOak:
		return bkyPalette{
			brickMasonry:    bkyMatDef{Color: bkyHexColor("#c98a6c"), Roughness: 0.84, Metallic: 0.0},
			hearthStone:     bkyMatDef{Color: bkyHexColor("#a99a84"), Roughness: 0.86, Metallic: 0.0},
			oakTimber:       bkyMatDef{Color: bkyHexColor("#b88a52"), Roughness: 0.68, Metallic: 0.0},
			darkWood:        bkyMatDef{Color: bkyHexColor("#6b4c2d"), Roughness: 0.76, Metallic: 0.0},
			flourDough:      bkyMatDef{Color: bkyHexColor("#f5eedc"), Roughness: 0.90, Metallic: 0.0},
			breadCrust:      bkyMatDef{Color: bkyHexColor("#c98438"), Roughness: 0.72, Metallic: 0.0},
			wroughtIron:     bkyMatDef{Color: bkyHexColor("#35383d"), Roughness: 0.48, Metallic: 0.82},
			burnishedCopper: bkyMatDef{Color: bkyHexColor("#d07e52"), Roughness: 0.28, Metallic: 0.88},
			ceramicGlaze:    bkyMatDef{Color: bkyHexColor("#c9d9d4"), Roughness: 0.32, Metallic: 0.04},
			displayGlass:    bkyMatDef{Color: bkyHexColorAlpha("#e4f2ec", 0.32), Roughness: 0.08, Metallic: 0.08},
			emberGlow:       bkyMatDef{Color: bkyHexColor("#ff6618"), Roughness: 0.32, Metallic: 0.0, Emissive: bkyHexEmissive("#ff6214", 3.5)},
			herbGreen:       bkyMatDef{Color: bkyHexColor("#598245"), Roughness: 0.82, Metallic: 0.0},
			berrySoup:       bkyMatDef{Color: bkyHexColor("#b04228"), Roughness: 0.24, Metallic: 0.02},
			linenCloth:      bkyMatDef{Color: bkyHexColor("#7896a8"), Roughness: 0.86, Metallic: 0.0},
			skyZenith:       "#3c474d",
			skyHorizon:      "#8a775f",
			skyGround:       "#342c22",
			ambientHex:      "#fff2d6",
			fogHex:          "#685c4c",
			keyHex:          "#ffebd0",
			rimHex:          "#b2cfe0",
			pointHex:        "#ff9a44",
			ambInt:          0.54,
			iblInt:          0.60,
			keyInt:          2.20,
			rimInt:          0.70,
			pointInt:        2.20,
			exposure:        1.08,
			fogDensity:      0.009,
		}, true
	case BakeryStyleModernBistro:
		return bkyPalette{
			brickMasonry:    bkyMatDef{Color: bkyHexColor("#4c4b4e"), Roughness: 0.82, Metallic: 0.02},
			hearthStone:     bkyMatDef{Color: bkyHexColor("#3b3d40"), Roughness: 0.68, Metallic: 0.04},
			oakTimber:       bkyMatDef{Color: bkyHexColor("#7d5b3e"), Roughness: 0.58, Metallic: 0.02},
			darkWood:        bkyMatDef{Color: bkyHexColor("#2a221e"), Roughness: 0.62, Metallic: 0.02},
			flourDough:      bkyMatDef{Color: bkyHexColor("#ece6da"), Roughness: 0.88, Metallic: 0.0},
			breadCrust:      bkyMatDef{Color: bkyHexColor("#a66328"), Roughness: 0.70, Metallic: 0.0},
			wroughtIron:     bkyMatDef{Color: bkyHexColor("#1e2024"), Roughness: 0.30, Metallic: 0.92},
			burnishedCopper: bkyMatDef{Color: bkyHexColor("#cc7d4e"), Roughness: 0.24, Metallic: 0.92},
			ceramicGlaze:    bkyMatDef{Color: bkyHexColor("#c2beb6"), Roughness: 0.42, Metallic: 0.04},
			displayGlass:    bkyMatDef{Color: bkyHexColorAlpha("#d0e4ea", 0.28), Roughness: 0.05, Metallic: 0.12},
			emberGlow:       bkyMatDef{Color: bkyHexColor("#ff5a14"), Roughness: 0.30, Metallic: 0.0, Emissive: bkyHexEmissive("#ff5810", 3.8)},
			herbGreen:       bkyMatDef{Color: bkyHexColor("#3f6338"), Roughness: 0.80, Metallic: 0.0},
			berrySoup:       bkyMatDef{Color: bkyHexColor("#8a2820"), Roughness: 0.22, Metallic: 0.02},
			linenCloth:      bkyMatDef{Color: bkyHexColor("#484c46"), Roughness: 0.86, Metallic: 0.0},
			skyZenith:       "#1c1f24",
			skyHorizon:      "#424448",
			skyGround:       "#191a1c",
			ambientHex:      "#e8dfd4",
			fogHex:          "#2e3034",
			keyHex:          "#ffe8c8",
			rimHex:          "#8eb0cc",
			pointHex:        "#ff8c38",
			ambInt:          0.44,
			iblInt:          0.56,
			keyInt:          2.15,
			rimInt:          0.80,
			pointInt:        2.50,
			exposure:        1.06,
			fogDensity:      0.010,
		}, true
	default:
		return bkyPalette{}, false
	}
}

func bkyIsPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func bkyResolveOptions(opts BakeryOptions) (bkyResolvedOptions, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultBakeryType
	}
	defDims, ok := bkyDefaultDims(preset)
	if !ok {
		return bkyResolvedOptions{}, fmt.Errorf("scene: unsupported bakery type %q (want one of: %s)", opts.Type, strings.Join(BakeryTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultBakeryStyle
	}
	pal, ok := bkyResolvePalette(style)
	if !ok {
		return bkyResolvedOptions{}, fmt.Errorf("scene: unsupported bakery style %q (want one of: %s)", opts.Style, strings.Join(BakeryStyles(), ", "))
	}

	w := opts.Width
	if w == 0 {
		w = defDims.Width
	} else if !bkyIsPositiveFinite(w) {
		return bkyResolvedOptions{}, fmt.Errorf("scene: bakery width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defDims.Depth
	} else if !bkyIsPositiveFinite(d) {
		return bkyResolvedOptions{}, fmt.Errorf("scene: bakery depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defDims.Height
	} else if !bkyIsPositiveFinite(h) {
		return bkyResolvedOptions{}, fmt.Errorf("scene: bakery height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultBakerySeed
	}

	return bkyResolvedOptions{
		preset:  preset,
		style:   style,
		defDims: defDims,
		width:   w,
		depth:   d,
		height:  h,
		seed:    seed,
		palette: pal,
	}, nil
}

// bkyRNG is a deterministic xorshift64* PRNG for bakery prop placement variations.
type bkyRNG struct {
	state uint64
}

func bkyNewRNG(seed int64) *bkyRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xba1e5a11deadbeef
	}
	return &bkyRNG{state: s}
}

func (r *bkyRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *bkyRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *bkyRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

// bkyMeshBuilder accumulates indexed triangle geometry with clean world-scale UVs and outward unit normals.
type bkyMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func bkyNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func bkyCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func bkySub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func bkyAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func bkyScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func bkyClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func bkyTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *bkyMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *bkyMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := bkyNormalize3(n)
	i0 := b.AddVertex(p0, nn, bkyTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, bkyTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, bkyTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *bkyMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := bkyNormalize3(n)
	i0 := b.AddVertex(p0, nn, bkyTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, bkyTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, bkyTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, bkyTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

func (b *bkyMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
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

func (b *bkyMeshBuilder) AddRotatedBoxY(cx, cz, sx, sz, y0, y1, yawRad float64) {
	if sx <= 1e-7 || sz <= 1e-7 || y1 <= y0+1e-7 {
		return
	}
	hx, hz := sx*0.5, sz*0.5
	c, s := math.Cos(yawRad), math.Sin(yawRad)
	xf := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{cx + lx*c + lz*s, ly, cz - lx*s + lz*c}
	}
	nxf := func(nx, ny, nz float64) [3]float64 {
		return [3]float64{nx*c + nz*s, ny, -nx*s + nz*c}
	}
	b.AddQuad(xf(-hx, y1, hz), xf(hx, y1, hz), xf(hx, y1, -hz), xf(-hx, y1, -hz), [3]float64{0, 1, 0})
	b.AddQuad(xf(-hx, y0, -hz), xf(hx, y0, -hz), xf(hx, y0, hz), xf(-hx, y0, hz), [3]float64{0, -1, 0})
	b.AddQuad(xf(-hx, y0, hz), xf(hx, y0, hz), xf(hx, y1, hz), xf(-hx, y1, hz), nxf(0, 0, 1))
	b.AddQuad(xf(hx, y0, -hz), xf(-hx, y0, -hz), xf(-hx, y1, -hz), xf(hx, y1, -hz), nxf(0, 0, -1))
	b.AddQuad(xf(hx, y0, hz), xf(hx, y0, -hz), xf(hx, y1, -hz), xf(hx, y1, hz), nxf(1, 0, 0))
	b.AddQuad(xf(-hx, y0, -hz), xf(-hx, y0, hz), xf(-hx, y1, hz), xf(-hx, y1, -hz), nxf(-1, 0, 0))
}

// addOrientedBox emits a closed box centered at center with full extents size, rotated by pitch (X), yaw (Y), roll (Z).
func (b *bkyMeshBuilder) AddOrientedBox(center, size [3]float64, pitch, yaw, roll float64) {
	if size[0] <= 1e-7 || size[1] <= 1e-7 || size[2] <= 1e-7 {
		return
	}
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	cr, sr := math.Cos(roll), math.Sin(roll)

	rot := func(x, y, z float64) [3]float64 {
		// Roll (Z)
		x1 := x*cr - y*sr
		y1 := x*sr + y*cr
		z1 := z
		// Pitch (X)
		y2 := y1*cp - z1*sp
		z2 := y1*sp + z1*cp
		x2 := x1
		// Yaw (Y)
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

func (b *bkyMeshBuilder) AddTaperedBox(cx, cz, y0, y1, sx0, sz0, sx1, sz1 float64) {
	if y1 <= y0+1e-7 || (sx0 <= 1e-7 && sx1 <= 1e-7) || (sz0 <= 1e-7 && sz1 <= 1e-7) {
		return
	}
	hx0, hz0 := sx0*0.5, sz0*0.5
	hx1, hz1 := sx1*0.5, sz1*0.5

	b00 := [3]float64{cx - hx0, y0, cz - hz0}
	b10 := [3]float64{cx + hx0, y0, cz - hz0}
	b11 := [3]float64{cx + hx0, y0, cz + hz0}
	b01 := [3]float64{cx - hx0, y0, cz + hz0}

	t00 := [3]float64{cx - hx1, y1, cz - hz1}
	t10 := [3]float64{cx + hx1, y1, cz - hz1}
	t11 := [3]float64{cx + hx1, y1, cz + hz1}
	t01 := [3]float64{cx - hx1, y1, cz + hz1}

	b.AddQuad(t01, t11, t10, t00, [3]float64{0, 1, 0})
	b.AddQuad(b00, b10, b11, b01, [3]float64{0, -1, 0})
	b.AddQuad(b01, b11, t11, t01, bkyCross3(bkySub3(b11, b01), bkySub3(t01, b01)))
	b.AddQuad(b10, b00, t00, t10, bkyCross3(bkySub3(b00, b10), bkySub3(t10, b10)))
	b.AddQuad(b11, b10, t10, t11, bkyCross3(bkySub3(b10, b11), bkySub3(t11, b11)))
	b.AddQuad(b00, b01, t01, t00, bkyCross3(bkySub3(b01, b00), bkySub3(t00, b00)))
}

func (b *bkyMeshBuilder) AddCylinderY(cx, cz, y0, y1, rBot, rTop float64, segs int) {
	if y1 <= y0+1e-7 || (rBot <= 1e-7 && rTop <= 1e-7) || segs < 3 {
		return
	}
	dy := y1 - y0
	dr := rBot - rTop
	slopeLen := math.Hypot(dy, dr)
	ny := dr / slopeLen
	nr := dy / slopeLen
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(0.5*(a0+a1)), math.Sin(0.5*(a0+a1))

		pb0 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		pb1 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		pt0 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}
		pt1 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}

		nSide := [3]float64{nr * cm, ny, nr * sm}
		if rTop <= 1e-6 {
			b.AddTri(pb1, pb0, [3]float64{cx, y1, cz}, nSide)
		} else if rBot <= 1e-6 {
			b.AddTri([3]float64{cx, y0, cz}, pt0, pt1, nSide)
		} else {
			b.AddQuad(pb1, pb0, pt0, pt1, nSide)
		}
		if rBot > 1e-6 {
			b.AddTri([3]float64{cx, y0, cz}, pb0, pb1, [3]float64{0, -1, 0})
		}
		if rTop > 1e-6 {
			b.AddTri([3]float64{cx, y1, cz}, pt1, pt0, [3]float64{0, 1, 0})
		}
	}
}

func (b *bkyMeshBuilder) AddStrut(p0, p1 [3]float64, r float64, segs int) {
	b.AddFrustum(p0, p1, r, r, segs)
}

func (b *bkyMeshBuilder) AddFrustum(p0, p1 [3]float64, r0, r1 float64, segs int) {
	if (r0 <= 1e-7 && r1 <= 1e-7) || segs < 3 {
		return
	}
	axis := bkySub3(p1, p0)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length <= 1e-7 {
		return
	}
	dir := bkyScale3(axis, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := bkyNormalize3(bkyCross3(up, dir))
	v := bkyNormalize3(bkyCross3(dir, u))

	dr := r0 - r1
	slopeLen := math.Hypot(length, dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)

		dir0 := bkyAdd3(bkyScale3(u, math.Cos(a0)), bkyScale3(v, math.Sin(a0)))
		dir1 := bkyAdd3(bkyScale3(u, math.Cos(a1)), bkyScale3(v, math.Sin(a1)))
		dirM := bkyAdd3(bkyScale3(u, math.Cos(am)), bkyScale3(v, math.Sin(am)))

		q0 := bkyAdd3(p0, bkyScale3(dir0, r0))
		q1 := bkyAdd3(p0, bkyScale3(dir1, r0))
		t0 := bkyAdd3(p1, bkyScale3(dir0, r1))
		t1 := bkyAdd3(p1, bkyScale3(dir1, r1))

		nSide := bkyNormalize3(bkyAdd3(bkyScale3(dirM, nRadial), bkyScale3(dir, nAxial)))
		if r1 <= 1e-6 {
			b.AddTri(q0, q1, p1, nSide)
		} else if r0 <= 1e-6 {
			b.AddTri(p0, t1, t0, nSide)
		} else {
			b.AddQuad(q0, q1, t1, t0, nSide)
		}
		if r0 > 1e-6 {
			b.AddTri(p0, q1, q0, bkyScale3(dir, -1))
		}
		if r1 > 1e-6 {
			b.AddTri(p1, t0, t1, dir)
		}
	}
}

func (b *bkyMeshBuilder) AddEllipsoid(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 || rings < 2 || segs < 3 {
		return
	}
	pt := func(phi, theta float64) ([3]float64, [3]float64) {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		p := [3]float64{cx + rx*sp*ct, cy + ry*cp, cz + rz*sp*st}
		n := bkyNormalize3([3]float64{(sp * ct) / rx, cp / ry, (sp * st) / rz})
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
				i0 := b.AddVertex(v00, n00, bkyTriplanarUV(v00, n00))
				i1 := b.AddVertex(v11, n11, bkyTriplanarUV(v11, n11))
				i2 := b.AddVertex(v10, n10, bkyTriplanarUV(v10, n10))
				b.Idx = append(b.Idx, i0, i1, i2)
			} else if r == rings-1 {
				i0 := b.AddVertex(v00, n00, bkyTriplanarUV(v00, n00))
				i1 := b.AddVertex(v01, n01, bkyTriplanarUV(v01, n01))
				i2 := b.AddVertex(v10, n10, bkyTriplanarUV(v10, n10))
				b.Idx = append(b.Idx, i0, i1, i2)
			} else {
				i0 := b.AddVertex(v00, n00, bkyTriplanarUV(v00, n00))
				i1 := b.AddVertex(v01, n01, bkyTriplanarUV(v01, n01))
				i2 := b.AddVertex(v11, n11, bkyTriplanarUV(v11, n11))
				i3 := b.AddVertex(v10, n10, bkyTriplanarUV(v10, n10))
				b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
			}
		}
	}
}

// addDome emits a closed upper half-ellipsoid resting at y = cy with bottom cap.
func (b *bkyMeshBuilder) AddDome(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 || rings < 2 || segs < 3 {
		return
	}
	pt := func(phi, theta float64) ([3]float64, [3]float64) {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		p := [3]float64{cx + rx*sp*ct, cy + ry*cp, cz + rz*sp*st}
		n := bkyNormalize3([3]float64{(sp * ct) / rx, cp / ry, (sp * st) / rz})
		return p, n
	}
	for r := range rings {
		p0 := 0.5 * math.Pi * float64(r) / float64(rings)
		p1 := 0.5 * math.Pi * float64(r+1) / float64(rings)
		for s := range segs {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			v00, n00 := pt(p0, t0)
			v01, n01 := pt(p0, t1)
			v10, n10 := pt(p1, t0)
			v11, n11 := pt(p1, t1)
			if r == 0 {
				i0 := b.AddVertex(v00, n00, bkyTriplanarUV(v00, n00))
				i1 := b.AddVertex(v11, n11, bkyTriplanarUV(v11, n11))
				i2 := b.AddVertex(v10, n10, bkyTriplanarUV(v10, n10))
				b.Idx = append(b.Idx, i0, i1, i2)
			} else {
				i0 := b.AddVertex(v00, n00, bkyTriplanarUV(v00, n00))
				i1 := b.AddVertex(v01, n01, bkyTriplanarUV(v01, n01))
				i2 := b.AddVertex(v11, n11, bkyTriplanarUV(v11, n11))
				i3 := b.AddVertex(v10, n10, bkyTriplanarUV(v10, n10))
				b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
			}
		}
	}
	// Bottom cap at y = cy.
	for s := range segs {
		t0 := 2.0 * math.Pi * float64(s) / float64(segs)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
		pb0 := [3]float64{cx + rx*math.Cos(t0), cy, cz + rz*math.Sin(t0)}
		pb1 := [3]float64{cx + rx*math.Cos(t1), cy, cz + rz*math.Sin(t1)}
		b.AddTri([3]float64{cx, cy, cz}, pb0, pb1, [3]float64{0, -1, 0})
	}
}

// addArchRing emits a semicircular arch ring in the XY plane centered at (cx, cy) spanning [z0, z1].
func (b *bkyMeshBuilder) AddArchRing(cx, cy, z0, z1, innerR, outerR float64, segs int) {
	if z1 <= z0+1e-7 || outerR <= innerR+1e-7 || segs < 3 {
		return
	}
	for i := range segs {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(am), math.Sin(am)

		in0F := [3]float64{cx + innerR*c0, cy + innerR*s0, z1}
		in1F := [3]float64{cx + innerR*c1, cy + innerR*s1, z1}
		out0F := [3]float64{cx + outerR*c0, cy + outerR*s0, z1}
		out1F := [3]float64{cx + outerR*c1, cy + outerR*s1, z1}

		in0B := [3]float64{cx + innerR*c0, cy + innerR*s0, z0}
		in1B := [3]float64{cx + innerR*c1, cy + innerR*s1, z0}
		out0B := [3]float64{cx + outerR*c0, cy + outerR*s0, z0}
		out1B := [3]float64{cx + outerR*c1, cy + outerR*s1, z0}

		// Front (+Z) and back (-Z) faces
		b.AddQuad(in0F, out0F, out1F, in1F, [3]float64{0, 0, 1})
		b.AddQuad(out0B, in0B, in1B, out1B, [3]float64{0, 0, -1})
		// Outer rim and inner soffit
		b.AddQuad(out0F, out0B, out1B, out1F, [3]float64{cm, sm, 0})
		b.AddQuad(in0B, in0F, in1F, in1B, [3]float64{-cm, -sm, 0})
	}
}

// addTorusY emits a closed torus lying horizontally in XZ around (cx, cy, cz).
func (b *bkyMeshBuilder) AddTorusY(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-7 || minorR <= 1e-7 || majorSegs < 4 || minorSegs < 3 {
		return
	}
	pt := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		p := [3]float64{cx + r*cu, cy + minorR*sv, cz + r*su}
		n := bkyNormalize3([3]float64{cv * cu, sv, cv * su})
		return p, n
	}
	for i := range majorSegs {
		u0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		u1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		for j := range minorSegs {
			v0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			v1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			p00, n00 := pt(u0, v0)
			p10, n10 := pt(u1, v0)
			p11, n11 := pt(u1, v1)
			p01, n01 := pt(u0, v1)
			i0 := b.AddVertex(p00, n00, bkyTriplanarUV(p00, n00))
			i1 := b.AddVertex(p01, n01, bkyTriplanarUV(p01, n01))
			i2 := b.AddVertex(p11, n11, bkyTriplanarUV(p11, n11))
			i3 := b.AddVertex(p10, n10, bkyTriplanarUV(p10, n10))
			b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
		}
	}
}

func (b *bkyMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		p := b.Pos[i]
		b.Pos[i] = math3d.Vec3{
			X: float32(float64(p.X) * sx),
			Y: float32(float64(p.Y)*sy + dy),
			Z: float32(float64(p.Z) * sz),
		}
		n := b.Nrm[i]
		nn := bkyNormalize3([3]float64{float64(n.X) * invX, float64(n.Y) * invY, float64(n.Z) * invZ})
		b.Nrm[i] = math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])}
	}
}

type bkyBuilderSet struct {
	brickMasonry    bkyMeshBuilder
	hearthStone     bkyMeshBuilder
	oakTimber       bkyMeshBuilder
	darkWood        bkyMeshBuilder
	flourDough      bkyMeshBuilder
	breadCrust      bkyMeshBuilder
	wroughtIron     bkyMeshBuilder
	burnishedCopper bkyMeshBuilder
	ceramicGlaze    bkyMeshBuilder
	displayGlass    bkyMeshBuilder
	emberGlow       bkyMeshBuilder
	herbGreen       bkyMeshBuilder
	berrySoup       bkyMeshBuilder
	linenCloth      bkyMeshBuilder
}

func bkyAllBuilders(bs *bkyBuilderSet) []*bkyMeshBuilder {
	return []*bkyMeshBuilder{
		&bs.brickMasonry,
		&bs.hearthStone,
		&bs.oakTimber,
		&bs.darkWood,
		&bs.flourDough,
		&bs.breadCrust,
		&bs.wroughtIron,
		&bs.burnishedCopper,
		&bs.ceramicGlaze,
		&bs.displayGlass,
		&bs.emberGlow,
		&bs.herbGreen,
		&bs.berrySoup,
		&bs.linenCloth,
	}
}

func bkyBoundsY(bs *bkyBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range bkyAllBuilders(bs) {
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

func bkyMergeTranslated(dst, src *bkyBuilderSet, ox, oy, oz float64) {
	dstList := bkyAllBuilders(dst)
	srcList := bkyAllBuilders(src)
	for bi := range dstList {
		d, s := dstList[bi], srcList[bi]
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
}

// ============================================================================
// Shared culinary prop helpers
// ============================================================================

func bkyAddBoule(bs *bkyBuilderSet, cx, baseY, cz, r float64) {
	bs.breadCrust.AddDome(cx, baseY, cz, r, r*0.68, r*0.95, 5, 12)
	// Subtle flour-dusted scoring cross on top of the boule.
	bs.flourDough.AddBox(cx-r*0.52, cx+r*0.52, baseY+r*0.60, baseY+r*0.67, cz-r*0.07, cz+r*0.07)
	bs.flourDough.AddBox(cx-r*0.07, cx+r*0.07, baseY+r*0.60, baseY+r*0.67, cz-r*0.48, cz+r*0.48)
}

func bkyAddBaguette(bs *bkyBuilderSet, cx, baseY, cz, length, radius, yaw float64) {
	c, s := math.Cos(yaw), math.Sin(yaw)
	p0 := [3]float64{cx - length*0.42*c, baseY + radius, cz - length*0.42*s}
	p1 := [3]float64{cx + length*0.42*c, baseY + radius, cz + length*0.42*s}
	bs.breadCrust.AddStrut(p0, p1, radius, 10)
	// Tapered ends.
	end0 := [3]float64{cx - length*0.52*c, baseY + radius*0.92, cz - length*0.52*s}
	end1 := [3]float64{cx + length*0.52*c, baseY + radius*0.92, cz + length*0.52*s}
	bs.breadCrust.AddFrustum(p0, end0, radius, radius*0.25, 8)
	bs.breadCrust.AddFrustum(p1, end1, radius, radius*0.25, 8)
	// Diagonal flour score marks.
	for _, f := range []float64{-0.24, 0.0, 0.24} {
		sx := cx + length*f*c
		sz := cz + length*f*s
		bs.flourDough.AddRotatedBoxY(sx, sz, radius*0.45, radius*1.35, baseY+radius*1.75, baseY+radius*1.98, yaw+0.42)
	}
}

func bkyAddCroissant(bs *bkyBuilderSet, cx, baseY, cz, scale, yaw float64) {
	c, s := math.Cos(yaw), math.Sin(yaw)
	xf := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{cx + lx*c + lz*s, baseY + ly, cz - lx*s + lz*c}
	}
	r := 0.026 * scale
	pL := xf(-0.075*scale, r*0.7, 0.025*scale)
	pM1 := xf(-0.032*scale, r*1.05, -0.012*scale)
	pC := xf(0, r*1.15, -0.020*scale)
	pM2 := xf(0.032*scale, r*1.05, -0.012*scale)
	pR := xf(0.075*scale, r*0.7, 0.025*scale)
	bs.breadCrust.AddFrustum(pL, pM1, r*0.42, r*0.95, 8)
	bs.breadCrust.AddFrustum(pM1, pC, r*0.95, r*1.12, 8)
	bs.breadCrust.AddFrustum(pC, pM2, r*1.12, r*0.95, 8)
	bs.breadCrust.AddFrustum(pM2, pR, r*0.95, r*0.42, 8)
}

func bkyAddFlourSack(bs *bkyBuilderSet, cx, baseY, cz, r, h, yaw float64, openTop bool) {
	// Plump lower body resting flush at baseY.
	bs.linenCloth.AddCylinderY(cx, cz, baseY, baseY+h*0.18, r*0.88, r*1.02, 12)
	bs.linenCloth.AddCylinderY(cx, cz, baseY+h*0.18, baseY+h*0.66, r*1.02, r*0.92, 12)
	if openTop {
		// Rolled cuff showing white flour heaped inside.
		bs.linenCloth.AddTorusY(cx, baseY+h*0.68, cz, r*0.86, r*0.12, 12, 6)
		bs.flourDough.AddDome(cx, baseY+h*0.62, cz, r*0.82, h*0.24, r*0.82, 4, 12)
	} else {
		// Gathered neck, twine tie, and flared ruffled top.
		bs.linenCloth.AddCylinderY(cx, cz, baseY+h*0.66, baseY+h*0.82, r*0.92, r*0.36, 12)
		bs.darkWood.AddTorusY(cx, baseY+h*0.82, cz, r*0.38, r*0.06, 10, 5)
		bs.linenCloth.AddCylinderY(cx, cz, baseY+h*0.82, baseY+h, r*0.34, r*0.56, 10)
	}
	_ = yaw
}

func bkyAddSpiceJar(bs *bkyBuilderSet, cx, baseY, cz, r, h float64, withBerryLabel bool) {
	bs.ceramicGlaze.AddCylinderY(cx, cz, baseY, baseY+h*0.12, r*0.86, r, 10)
	bs.ceramicGlaze.AddCylinderY(cx, cz, baseY+h*0.12, baseY+h*0.72, r, r*0.94, 10)
	bs.ceramicGlaze.AddCylinderY(cx, cz, baseY+h*0.72, baseY+h*0.84, r*0.94, r*0.68, 10)
	// Cork/wooden stopper lid.
	bs.oakTimber.AddCylinderY(cx, cz, baseY+h*0.84, baseY+h, r*0.60, r*0.66, 10)
	if withBerryLabel {
		bs.linenCloth.AddCylinderY(cx, cz, baseY+h*0.32, baseY+h*0.54, r*1.01, r*0.99, 10)
	}
}

func bkyAddGlassBottle(bs *bkyBuilderSet, cx, baseY, cz, r, h float64) {
	bs.displayGlass.AddCylinderY(cx, cz, baseY, baseY+h*0.54, r, r, 10)
	bs.displayGlass.AddCylinderY(cx, cz, baseY+h*0.54, baseY+h*0.72, r, r*0.38, 10)
	bs.displayGlass.AddCylinderY(cx, cz, baseY+h*0.72, baseY+h*0.90, r*0.38, r*0.42, 10)
	// Cork stopper.
	bs.oakTimber.AddCylinderY(cx, cz, baseY+h*0.90, baseY+h, r*0.32, r*0.36, 8)
}

func bkyAddCopperPan(bs *bkyBuilderSet, hookX, hookY, hookZ, panR, handleLen float64) {
	// Hanging handle vertical downward from hook.
	bs.wroughtIron.AddTorusY(hookX, hookY, hookZ, 0.016, 0.005, 8, 5)
	bs.wroughtIron.AddBox(hookX-0.012, hookX+0.012, hookY-handleLen, hookY, hookZ-0.006, hookZ+0.006)
	// Circular copper pan body facing +Z.
	panCY := hookY - handleLen - panR*0.92
	pFront := [3]float64{hookX, panCY, hookZ + 0.028}
	pBack := [3]float64{hookX, panCY, hookZ - 0.022}
	bs.burnishedCopper.AddFrustum(pBack, pFront, panR*0.86, panR, 14)
	// Bright inner rim accent.
	bs.wroughtIron.AddFrustum(pFront, [3]float64{hookX, panCY, hookZ + 0.034}, panR*0.96, panR*0.92, 14)
}

func bkyAddCake(bs *bkyBuilderSet, cx, baseY, cz, r, h float64, layered bool) {
	// Ceramic pedestal stand.
	standH := 0.055
	bs.ceramicGlaze.AddCylinderY(cx, cz, baseY, baseY+0.014, r*0.58, r*0.42, 12)
	bs.ceramicGlaze.AddCylinderY(cx, cz, baseY+0.014, baseY+standH-0.012, r*0.18, r*0.20, 10)
	bs.ceramicGlaze.AddCylinderY(cx, cz, baseY+standH-0.012, baseY+standH, r*1.12, r*1.16, 14)

	y := baseY + standH
	if layered {
		// Lower sponge + frosting band + upper tier + berry crown.
		bs.flourDough.AddCylinderY(cx, cz, y, y+h*0.56, r, r, 14)
		bs.berrySoup.AddCylinderY(cx, cz, y+h*0.24, y+h*0.32, r*1.02, r*1.02, 14)
		bs.flourDough.AddCylinderY(cx, cz, y+h*0.56, y+h, r*0.72, r*0.70, 14)
		for i := range 6 {
			a := 2.0 * math.Pi * float64(i) / 6.0
			bs.berrySoup.AddEllipsoid(cx+r*0.46*math.Cos(a), y+h+0.016, cz+r*0.46*math.Sin(a), 0.016, 0.014, 0.016, 4, 8)
		}
		bs.herbGreen.AddEllipsoid(cx, y+h+0.020, cz, 0.022, 0.010, 0.016, 3, 6)
	} else {
		// Fluted fruit tart with crust rim and glossy berry glaze.
		bs.breadCrust.AddCylinderY(cx, cz, y, y+h*0.78, r*0.92, r, 14)
		bs.berrySoup.AddCylinderY(cx, cz, y+h*0.74, y+h*0.92, r*0.86, r*0.86, 14)
		bs.flourDough.AddEllipsoid(cx, y+h*0.94, cz, r*0.24, h*0.24, r*0.24, 4, 8)
	}
}

// ============================================================================
// Preset 1: brick-oven
// ============================================================================

func bkyBuildBrickOven(bs *bkyBuilderSet, w, d, h float64, rng *bkyRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := h * 0.37
	hearthSlabH := 0.11
	hearthTop := plinthH + hearthSlabH
	domeR := min(hw*0.86, hd*0.78)
	domeH := h * 0.34
	alcoveW := w * 0.56
	alcoveH := plinthH * 0.78

	// Masonry plinth base with arched firewood storage alcove on the front (+Z).
	pillarW := (w - alcoveW) * 0.5
	bs.hearthStone.AddBox(-hw, -hw+pillarW, 0, plinthH, -hd, hd*0.82)
	bs.hearthStone.AddBox(hw-pillarW, hw, 0, plinthH, -hd, hd*0.82)
	// Back wall of plinth behind firewood alcove.
	bs.hearthStone.AddBox(-hw+pillarW, hw-pillarW, 0, plinthH, -hd, -hd*0.20)
	// Lintel over firewood alcove.
	bs.hearthStone.AddBox(-hw+pillarW, hw-pillarW, alcoveH, plinthH, -hd*0.20, hd*0.82)
	bs.brickMasonry.AddArchRing(0, alcoveH-0.12, hd*0.74, hd*0.85, alcoveW*0.44, alcoveW*0.52, 10)

	// Stacked firewood logs resting inside the lower alcove.
	logR := 0.055
	logZ0, logZ1 := -hd*0.14, hd*0.64
	for row := range 3 {
		cols := 5 - row
		ly := logR + float64(row)*logR*1.72
		span := float64(cols-1) * logR * 2.10
		for ci := range cols {
			lx := -span*0.5 + float64(ci)*logR*2.10 + rng.RangeF(-0.008, 0.008)
			bs.darkWood.AddFrustum([3]float64{lx, ly, logZ0}, [3]float64{lx, ly, logZ1}, logR*0.92, logR, 8)
		}
	}

	// Heavy stone hearth slab projecting forward as a landing ledge.
	bs.hearthStone.AddBox(-hw-0.06, hw+0.06, plinthH, hearthTop, -hd-0.04, hd)
	// Decorative brick cornice band under slab.
	bs.brickMasonry.AddBox(-hw-0.03, hw+0.03, plinthH-0.06, plinthH, -hd-0.02, hd*0.86)

	// Domed brick oven chamber seated on hearthTop.
	domeCZ := -hd * 0.14
	bs.brickMasonry.AddDome(0, hearthTop, domeCZ, domeR, domeH, domeR*0.96, 8, 18)
	// Stone collar ring around dome base.
	bs.hearthStone.AddTorusY(0, hearthTop+0.04, domeCZ, domeR*0.98, 0.055, 18, 6)

	// Vaulted front baking tunnel & brick arch mouth facing +Z.
	mouthW := domeR * 0.64
	mouthH := domeH * 0.56
	tunnelZ0 := domeCZ + domeR*0.62
	tunnelZ1 := hd * 0.68
	// Side cheeks of oven mouth.
	bs.brickMasonry.AddBox(-mouthW*0.68, -mouthW*0.46, hearthTop, hearthTop+mouthH*0.62, tunnelZ0, tunnelZ1)
	bs.brickMasonry.AddBox(mouthW*0.46, mouthW*0.68, hearthTop, hearthTop+mouthH*0.62, tunnelZ0, tunnelZ1)
	// Brick arch voussoirs framing the oven mouth.
	bs.brickMasonry.AddArchRing(0, hearthTop+mouthH*0.56, tunnelZ0-0.08, tunnelZ1+0.04, mouthW*0.44, mouthW*0.68, 12)
	// Dark interior recessed back-baffle behind the glowing embers.
	bs.wroughtIron.AddBox(-mouthW*0.44, mouthW*0.44, hearthTop+0.01, hearthTop+mouthH*0.90, tunnelZ0-0.16, tunnelZ0-0.04)

	// Glowing ember bed & burning logs visible inside the oven mouth.
	bs.emberGlow.AddEllipsoid(0, hearthTop+0.045, tunnelZ0+0.06, mouthW*0.36, 0.055, 0.16, 4, 10)
	for range 5 {
		ex := rng.RangeF(-mouthW*0.26, mouthW*0.26)
		ez := tunnelZ0 + rng.RangeF(-0.02, 0.14)
		bs.emberGlow.AddEllipsoid(ex, hearthTop+0.065, ez, 0.05, 0.038, 0.05, 3, 8)
	}
	bs.darkWood.AddFrustum([3]float64{-mouthW * 0.25, hearthTop + 0.06, tunnelZ0 + 0.02}, [3]float64{mouthW * 0.22, hearthTop + 0.11, tunnelZ0 + 0.14}, 0.032, 0.028, 7)

	// Tapered brick chimney flue rising above the front arch neck to total height h.
	flueBaseY := hearthTop + domeH*0.72
	flueZ := tunnelZ0 + (tunnelZ1-tunnelZ0)*0.32
	bs.brickMasonry.AddTaperedBox(0, flueZ, flueBaseY, h-0.14, 0.44, 0.42, 0.32, 0.30)
	// Iron flue damper collar & stone chimney cap.
	bs.wroughtIron.AddBox(-0.22, 0.22, flueBaseY+0.26, flueBaseY+0.32, flueZ-0.21, flueZ+0.21)
	bs.hearthStone.AddBox(-0.22, 0.22, h-0.14, h-0.04, flueZ-0.21, flueZ+0.21)
	bs.hearthStone.AddBox(-0.18, 0.18, h-0.04, h, flueZ-0.17, flueZ+0.17)

	// Freshly baked crusty boule resting on the front stone landing ledge.
	bkyAddBoule(bs, -hw*0.42, hearthTop, hd-0.16, 0.13)

	// Long-handled wooden baker's peel leaning against the right side of the oven.
	peelX := hw + 0.10
	bs.oakTimber.AddOrientedBox([3]float64{peelX, 0.20, hd * 0.45}, [3]float64{0.022, 0.38, 0.30}, 0, 0.12, 0.14)
	bs.oakTimber.AddStrut([3]float64{peelX - 0.02, 0.36, hd * 0.45}, [3]float64{peelX - 0.16, min(h*0.78, 1.85), hd * 0.38}, 0.020, 8)
}

// ============================================================================
// Preset 2: prep-counter
// ============================================================================

func bkyBuildPrepCounter(bs *bkyBuilderSet, w, d, h float64, rng *bkyRNG) {
	hw, hd := w*0.5, d*0.5
	topH := h * 0.80
	topThick := 0.085
	legS := 0.085
	shelfY := 0.22

	// Heavy butcher-block top slab.
	bs.oakTimber.AddBox(-hw, hw, topH-topThick, topH, -hd, hd)

	// Four sturdy corner timber legs resting on Y=0 + apron rails.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * (hw - legS*0.75)
			lz := sz * (hd - legS*0.75)
			bs.darkWood.AddBox(lx-legS*0.5, lx+legS*0.5, 0, topH-topThick, lz-legS*0.5, lz+legS*0.5)
		}
	}
	// Under-counter apron box & twin front drawers with forged iron pulls.
	apronY0 := topH - topThick - 0.18
	bs.darkWood.AddBox(-hw+legS, hw-legS, apronY0, topH-topThick, -hd+legS, hd-legS)
	for _, side := range []float64{-1, 1} {
		dx := side * (hw * 0.42)
		dw := hw*0.74 - 0.04
		bs.oakTimber.AddBox(dx-dw*0.5, dx+dw*0.5, apronY0+0.025, topH-topThick-0.025, hd-legS, hd-legS+0.025)
		// Forged cup pull handle.
		bs.wroughtIron.AddBox(dx-0.075, dx+0.075, apronY0+0.075, apronY0+0.105, hd-legS+0.025, hd-legS+0.055)
	}

	// Lower slatted storage shelf.
	bs.darkWood.AddBox(-hw+legS*0.5, hw-legS*0.5, shelfY-0.03, shelfY, -hd+legS*0.5, hd-legS*0.5)
	slatCount := 5
	slatSpan := (d - 2*legS) / float64(slatCount)
	for i := range slatCount {
		z0 := -hd + legS + float64(i)*slatSpan + 0.012
		z1 := -hd + legS + float64(i+1)*slatSpan - 0.012
		bs.oakTimber.AddBox(-hw+legS, hw-legS, shelfY, shelfY+0.026, z0, z1)
	}

	// Resting flour sacks on the lower shelf and floor side.
	bkyAddFlourSack(bs, -hw*0.48, shelfY+0.026, 0.02, 0.17, 0.40, 0.1, false)
	bkyAddFlourSack(bs, -hw*0.14, shelfY+0.026, -0.04, 0.16, 0.36, -0.2, true)
	bkyAddFlourSack(bs, hw*0.46, shelfY+0.026, 0.04, 0.15, 0.34, 0.3, false)

	// Countertop props: flour dusting patch, kneaded dough mound, rolling pin, mixing bowl, and bench scraper.
	bs.flourDough.AddCylinderY(-0.08, 0.04, topH, topH+0.006, 0.30, 0.28, 14)
	bs.flourDough.AddDome(-0.08, topH+0.004, 0.02, 0.16, 0.11, 0.14, 5, 12)
	// Smaller dough balls proofing nearby.
	for i := range 3 {
		bx := 0.24 + float64(i)*0.11 + rng.RangeF(-0.01, 0.01)
		bz := -0.14 + rng.RangeF(-0.03, 0.03)
		bs.flourDough.AddDome(bx, topH, bz, 0.048, 0.038, 0.046, 4, 10)
	}

	// Turned wooden rolling pin with tapered handles resting on the counter.
	pinZ := hd * 0.42
	pinY := topH + 0.028
	bs.oakTimber.AddStrut([3]float64{-0.42, pinY, pinZ}, [3]float64{-0.12, pinY, pinZ + 0.04}, 0.028, 10)
	bs.darkWood.AddStrut([3]float64{-0.50, pinY, pinZ - 0.01}, [3]float64{-0.42, pinY, pinZ}, 0.014, 8)
	bs.darkWood.AddStrut([3]float64{-0.12, pinY, pinZ + 0.04}, [3]float64{-0.04, pinY, pinZ + 0.05}, 0.014, 8)

	// Ceramic mixing bowl & wooden spoon on the left end.
	bowlX, bowlZ := -hw*0.64, -hd*0.14
	bs.ceramicGlaze.AddCylinderY(bowlX, bowlZ, topH, topH+0.14, 0.10, 0.16, 14)
	bs.flourDough.AddCylinderY(bowlX, bowlZ, topH+0.10, topH+0.125, 0.13, 0.135, 12)
	bs.oakTimber.AddStrut([3]float64{bowlX + 0.02, topH + 0.08, bowlZ}, [3]float64{bowlX + 0.14, topH + 0.26, bowlZ + 0.08}, 0.010, 6)

	// Steel bench scraper & stacked spice jar on the right end.
	bs.wroughtIron.AddBox(hw*0.52, hw*0.66, topH, topH+0.008, hd*0.18, hd*0.42)
	bs.oakTimber.AddStrut([3]float64{hw * 0.52, topH + 0.016, hd * 0.30}, [3]float64{hw * 0.66, topH + 0.016, hd * 0.30}, 0.014, 8)
	bkyAddSpiceJar(bs, hw*0.68, topH, -hd*0.30, 0.055, 0.17, true)
	bkyAddGlassBottle(bs, hw*0.50, topH, -hd*0.36, 0.040, 0.22)
}

// ============================================================================
// Preset 3: bread-rack
// ============================================================================

func bkyBuildBreadRack(bs *bkyBuilderSet, w, d, h float64, rng *bkyRNG) {
	hw, hd := w*0.5, d*0.5
	postW := 0.065

	// Vertical wooden rack uprights (front and back) with tapered upper profile.
	for _, sx := range []float64{-1, 1} {
		px := sx * (hw - postW*0.5)
		// Rear full-height post.
		bs.darkWood.AddBox(px-postW*0.5, px+postW*0.5, 0, h-0.16, -hd, -hd+postW)
		// Front post slightly stepped back near top.
		bs.darkWood.AddBox(px-postW*0.5, px+postW*0.5, 0, h-0.28, hd-postW, hd)
		// Side base runner and upper tie bar.
		bs.darkWood.AddBox(px-postW*0.5, px+postW*0.5, 0, 0.07, -hd, hd)
		bs.darkWood.AddBox(px-postW*0.5, px+postW*0.5, h-0.32, h-0.26, -hd, hd)
	}
	// Back cross-bracing rails.
	for _, ry := range []float64{0.35, 0.95, 1.55} {
		if ry < h-0.25 {
			bs.darkWood.AddBox(-hw+postW, hw-postW, ry, ry+0.045, -hd, -hd+0.03)
		}
	}

	// Top pediment & wooden bakery header sign board.
	bs.oakTimber.AddBox(-hw-0.03, hw+0.03, h-0.22, h-0.04, -hd+0.04, -hd+0.12)
	bs.darkWood.AddBox(-hw-0.06, hw+0.06, h-0.04, h, -hd, -hd+0.16)
	bs.burnishedCopper.AddBox(-hw*0.52, hw*0.52, h-0.16, h-0.10, -hd+0.12, -hd+0.14)

	// Four multi-tier display shelves stocked with breads and pastries.
	tiers := []float64{0.24, 0.72, 1.18, 1.60}
	for ti, sy := range tiers {
		if sy > h-0.30 {
			continue
		}
		// Slatted wooden shelf deck + front lip retainer rail.
		bs.oakTimber.AddBox(-hw+postW, hw-postW, sy-0.032, sy, -hd+postW*0.5, hd-postW*0.4)
		bs.darkWood.AddBox(-hw+postW, hw-postW, sy, sy+0.042, hd-postW*0.5, hd-postW*0.1)

		switch ti {
		case 0:
			// Bottom tier: twin woven/timber bread baskets overflowing with rolls.
			for _, side := range []float64{-1, 1} {
				bx := side * hw * 0.42
				bw := hw * 0.70
				bs.oakTimber.AddBox(bx-bw*0.5, bx+bw*0.5, sy, sy+0.18, -hd*0.55, hd*0.55)
				bs.linenCloth.AddBox(bx-bw*0.46, bx+bw*0.46, sy+0.16, sy+0.20, -hd*0.50, hd*0.50)
				for ri := range 3 {
					rx := bx + (float64(ri)-1)*bw*0.26
					bkyAddBoule(bs, rx, sy+0.19, rng.RangeF(-0.04, 0.04), 0.085)
				}
			}
		case 1:
			// Second tier: crusty artisan boules lined across the shelf.
			count := max(3, int(math.Round(w/0.34)))
			span := w - 2*postW - 0.24
			for ci := range count {
				lx := -span*0.5 + span*float64(ci)/float64(max(1, count-1))
				bkyAddBoule(bs, lx, sy, rng.RangeF(-0.04, 0.04), 0.115+rng.RangeF(-0.01, 0.01))
			}
		case 2:
			// Third tier: crisp scored baguettes arranged side by side.
			count := max(4, int(math.Round(w/0.22)))
			span := w - 2*postW - 0.22
			for ci := range count {
				lx := -span*0.5 + span*float64(ci)/float64(max(1, count-1))
				bkyAddBaguette(bs, lx, sy, 0.02, min(0.46, d*0.72), 0.036, math.Pi*0.5+rng.RangeF(-0.08, 0.08))
			}
		default:
			// Top tier: golden croissants and sweet pastries on wooden trays.
			bs.darkWood.AddBox(-hw*0.78, hw*0.78, sy, sy+0.018, -hd*0.58, hd*0.58)
			count := max(4, int(math.Round(w/0.24)))
			span := w * 0.68
			for ci := range count {
				cx := -span*0.5 + span*float64(ci)/float64(max(1, count-1))
				bkyAddCroissant(bs, cx, sy+0.018, -0.05, 1.15, rng.RangeF(-0.2, 0.2))
				bkyAddCroissant(bs, cx, sy+0.018, 0.11, 1.05, rng.RangeF(-0.2, 0.2))
			}
		}
	}
}

// ============================================================================
// Preset 4: cauldron-hearth
// ============================================================================

func bkyBuildCauldronHearth(bs *bkyBuilderSet, w, d, h float64, rng *bkyRNG) {
	hw, hd := w*0.5, d*0.5
	slabH := 0.14
	backWallH := h * 0.86
	wallT := 0.22

	// Raised stone hearth floor slab resting flush on Y=0.
	bs.hearthStone.AddBox(-hw, hw, 0, slabH, -hd, hd)
	// Stone hearth back-wall surround & side cheek piers framing the fire.
	bs.hearthStone.AddBox(-hw, hw, slabH, backWallH, -hd, -hd+wallT)
	bs.hearthStone.AddBox(-hw, -hw+0.26, slabH, backWallH*0.76, -hd+wallT, hd*0.36)
	bs.hearthStone.AddBox(hw-0.26, hw, slabH, backWallH*0.76, -hd+wallT, hd*0.36)
	// Brick chimney hood / mantel lintel across the top of the hearth back.
	bs.brickMasonry.AddBox(-hw-0.04, hw+0.04, backWallH-0.12, backWallH+0.06, -hd-0.02, -hd+wallT+0.22)
	bs.darkWood.AddBox(-hw-0.06, hw+0.06, backWallH+0.06, min(h, backWallH+0.16), -hd-0.03, -hd+wallT+0.28)

	// Circular stone firepit curb on the hearth slab.
	fireCZ := 0.12
	fireR := min(hw*0.48, hd*0.42)
	for i := range 12 {
		a := 2.0 * math.Pi * float64(i) / 12.0
		sx := fireR * math.Cos(a)
		sz := fireCZ + fireR*math.Sin(a)
		bs.hearthStone.AddRotatedBoxY(sx, sz, 0.15, 0.11, slabH, slabH+0.09, -a)
	}

	// Glowing ember bed & crossed firewood logs inside the firepit.
	bs.emberGlow.AddEllipsoid(0, slabH+0.045, fireCZ, fireR*0.66, 0.06, fireR*0.64, 4, 12)
	for i := range 6 {
		a := float64(i) * math.Pi / 3.0
		r := fireR * 0.35
		bs.emberGlow.AddEllipsoid(r*math.Cos(a), slabH+0.065, fireCZ+r*math.Sin(a), 0.055, 0.04, 0.055, 3, 8)
		p0 := [3]float64{fireR * 0.72 * math.Cos(a), slabH + 0.04, fireCZ + fireR*0.72*math.Sin(a)}
		p1 := [3]float64{fireR * 0.18 * math.Cos(a+0.4), slabH + 0.14, fireCZ + fireR*0.18*math.Sin(a+0.4)}
		bs.darkWood.AddFrustum(p0, p1, 0.036, 0.028, 7)
	}

	// Forged wrought-iron tripod standing around the firepit, meeting at apex.
	apexY := min(h*0.86, slabH+1.38)
	apex := [3]float64{0, apexY, fireCZ}
	tripodR := fireR * 1.18
	for i := range 3 {
		a := math.Pi/2.0 + float64(i)*2.0*math.Pi/3.0
		foot := [3]float64{tripodR * math.Cos(a), slabH, fireCZ + tripodR*math.Sin(a)}
		bs.wroughtIron.AddStrut(foot, apex, 0.018, 8)
		bs.wroughtIron.AddCylinderY(foot[0], foot[2], slabH, slabH+0.03, 0.036, 0.022, 8)
	}
	// Forged apex collar ring & hanging chain links.
	bs.wroughtIron.AddTorusY(0, apexY-0.02, fireCZ, 0.055, 0.014, 10, 6)
	cauldronTopY := slabH + 0.68
	for li := range 5 {
		ly := apexY - 0.08 - float64(li)*0.075
		if ly <= cauldronTopY+0.06 {
			break
		}
		bs.wroughtIron.AddTorusY(0, ly, fireCZ, 0.022, 0.007, 8, 5)
	}
	// Iron bail handle arching over the cauldron.
	cauldronR := min(fireR*0.72, 0.30)
	bs.wroughtIron.AddArchRing(0, cauldronTopY, fireCZ-0.010, fireCZ+0.010, cauldronR*0.86, cauldronR*0.95, 10)

	// Cast-iron hanging cauldron with rounded belly, flared lip rim, and simmering soup surface.
	cauldronCY := cauldronTopY - cauldronR*0.58
	bs.wroughtIron.AddEllipsoid(0, cauldronCY, fireCZ, cauldronR, cauldronR*0.86, cauldronR, 7, 16)
	bs.wroughtIron.AddTorusY(0, cauldronTopY, fireCZ, cauldronR*0.88, 0.026, 16, 6)
	// Rich bubbling soup surface & herbs floating on top.
	bs.berrySoup.AddCylinderY(0, fireCZ, cauldronTopY-0.05, cauldronTopY-0.015, cauldronR*0.82, cauldronR*0.84, 14)
	for range 4 {
		bx := rng.RangeF(-cauldronR*0.42, cauldronR*0.42)
		bz := fireCZ + rng.RangeF(-cauldronR*0.42, cauldronR*0.42)
		bs.herbGreen.AddEllipsoid(bx, cauldronTopY-0.01, bz, 0.028, 0.010, 0.022, 3, 6)
	}
	// Wooden stirring ladle resting against the cauldron rim.
	bs.oakTimber.AddStrut([3]float64{0.05, cauldronTopY - 0.08, fireCZ - 0.04}, [3]float64{cauldronR * 0.95, cauldronTopY + 0.24, fireCZ + 0.12}, 0.012, 6)

	// Burnished copper kettle sitting on the right hearth corner.
	ketX, ketZ := hw*0.64, hd*0.48
	bs.burnishedCopper.AddCylinderY(ketX, ketZ, slabH, slabH+0.16, 0.11, 0.085, 12)
	bs.burnishedCopper.AddDome(ketX, slabH+0.16, ketZ, 0.082, 0.04, 0.082, 4, 10)
	bs.wroughtIron.AddArchRing(ketX, slabH+0.17, ketZ-0.008, ketZ+0.008, 0.075, 0.09, 8)
	bs.burnishedCopper.AddFrustum([3]float64{ketX - 0.08, slabH + 0.08, ketZ}, [3]float64{ketX - 0.16, slabH + 0.17, ketZ}, 0.022, 0.012, 8)
}

// ============================================================================
// Preset 5: spice-shelf
// ============================================================================

func bkyBuildSpiceShelf(bs *bkyBuilderSet, w, d, h float64, rng *bkyRNG) {
	hw, hd := w*0.5, d*0.5
	backT := 0.035
	sideT := 0.042

	// Beadboard timber back panel resting flush on Y=0 (freestanding pantry dresser / wall rack).
	plankCount := max(6, int(math.Round(w/0.18)))
	plankW := (w - 2*sideT) / float64(plankCount)
	for i := range plankCount {
		x0 := -hw + sideT + float64(i)*plankW + 0.004
		x1 := -hw + sideT + float64(i+1)*plankW - 0.004
		bs.oakTimber.AddBox(x0, x1, 0, h-0.08, -hd, -hd+backT)
	}
	// Side cheek panels, base plinth, and top crown molding.
	bs.darkWood.AddBox(-hw, -hw+sideT, 0, h-0.04, -hd, hd)
	bs.darkWood.AddBox(hw-sideT, hw, 0, h-0.04, -hd, hd)
	bs.darkWood.AddBox(-hw, hw, 0, 0.06, -hd, hd)
	bs.darkWood.AddBox(-hw-0.04, hw+0.04, h-0.06, h, -hd-0.02, hd+0.05)

	// Lower copper/iron hanging rail with suspended copper pans & skillets.
	railY := h * 0.34
	bs.wroughtIron.AddStrut([3]float64{-hw + sideT, railY, 0.02}, [3]float64{hw - sideT, railY, 0.02}, 0.012, 8)
	panCount := max(3, int(math.Round(w/0.38)))
	panSpan := w - 2*sideT - 0.28
	for pi := range panCount {
		px := -panSpan*0.5 + panSpan*float64(pi)/float64(max(1, panCount-1))
		panR := 0.085 + 0.018*float64(pi%2)
		bkyAddCopperPan(bs, px, railY, 0.02, panR, 0.14+0.03*float64(pi%2))
	}

	// Three upper pantry shelves stocked with ceramic spice jars, glass bottles, and mortar.
	shelfYs := []float64{h * 0.42, h * 0.64, h * 0.84}
	for si, sy := range shelfYs {
		bs.oakTimber.AddBox(-hw+sideT, hw-sideT, sy-0.032, sy, -hd+backT, hd-0.01)
		// Front retaining gallery rail.
		bs.burnishedCopper.AddStrut([3]float64{-hw + sideT, sy + 0.042, hd - 0.03}, [3]float64{hw - sideT, sy + 0.042, hd - 0.03}, 0.006, 6)

		switch si {
		case 0:
			// Lower shelf: ceramic spice jars + stone mortar & pestle.
			jarCount := max(4, int(math.Round(w/0.26)))
			span := w - 2*sideT - 0.26
			for ji := range jarCount {
				jx := -span*0.5 + span*float64(ji)/float64(max(1, jarCount-1))
				if ji == jarCount-1 {
					// Stone mortar and pestle.
					bs.hearthStone.AddCylinderY(jx, 0.02, sy, sy+0.11, 0.052, 0.072, 10)
					bs.hearthStone.AddStrut([3]float64{jx, sy + 0.05, 0.02}, [3]float64{jx + 0.045, sy + 0.17, 0.04}, 0.015, 7)
				} else {
					bkyAddSpiceJar(bs, jx, sy, rng.RangeF(-0.02, 0.03), 0.048, 0.14+rng.RangeF(0, 0.03), ji%2 == 0)
				}
			}
		case 1:
			// Middle shelf: glass oil/vinegar bottles and herb jars.
			itemCount := max(5, int(math.Round(w/0.22)))
			span := w - 2*sideT - 0.22
			for ii := range itemCount {
				ix := -span*0.5 + span*float64(ii)/float64(max(1, itemCount-1))
				if ii%2 == 0 {
					bkyAddGlassBottle(bs, ix, sy, rng.RangeF(-0.03, 0.02), 0.038, 0.19+rng.RangeF(0, 0.03))
				} else {
					bkyAddSpiceJar(bs, ix, sy, rng.RangeF(-0.02, 0.03), 0.044, 0.13, true)
				}
			}
		default:
			// Top shelf: ceramic pitchers, canisters, and copper pots.
			itemCount := max(4, int(math.Round(w/0.30)))
			span := w - 2*sideT - 0.28
			for ii := range itemCount {
				ix := -span*0.5 + span*float64(ii)/float64(max(1, itemCount-1))
				if ii%2 == 0 {
					bs.burnishedCopper.AddCylinderY(ix, 0, sy, sy+0.13, 0.068, 0.068, 12)
					bs.burnishedCopper.AddDome(ix, sy+0.13, 0, 0.068, 0.028, 0.068, 3, 10)
					bs.wroughtIron.AddEllipsoid(ix, sy+0.165, 0, 0.016, 0.014, 0.016, 3, 6)
				} else {
					bkyAddSpiceJar(bs, ix, sy, 0.01, 0.056, 0.16, false)
				}
			}
		}
	}
}

// ============================================================================
// Preset 6: butcher-block
// ============================================================================

func bkyBuildButcherBlock(bs *bkyBuilderSet, w, d, h float64, rng *bkyRNG) {
	hw, hd := w*0.5, d*0.5
	blockTop := h * 0.84
	blockThick := 0.22
	blockBot := blockTop - blockThick
	legS := 0.105

	// Heavy end-grain timber chopping slab with iron corner reinforcement bands.
	bs.oakTimber.AddBox(-hw, hw, blockBot, blockTop, -hd, hd)
	// Wrought-iron perimeter tension band & rivets.
	bs.wroughtIron.AddBox(-hw-0.010, hw+0.010, blockBot+0.03, blockBot+0.075, -hd-0.010, -hd+0.005)
	bs.wroughtIron.AddBox(-hw-0.010, hw+0.010, blockBot+0.03, blockBot+0.075, hd-0.005, hd+0.010)
	bs.wroughtIron.AddBox(-hw-0.010, -hw+0.005, blockBot+0.03, blockBot+0.075, -hd-0.010, hd+0.010)
	bs.wroughtIron.AddBox(hw-0.005, hw+0.010, blockBot+0.03, blockBot+0.075, -hd-0.010, hd+0.010)

	// Four stout braced legs resting flush on Y=0 + lower stretcher shelf.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * (hw - legS*0.75)
			lz := sz * (hd - legS*0.75)
			bs.darkWood.AddBox(lx-legS*0.5, lx+legS*0.5, 0, blockBot, lz-legS*0.5, lz+legS*0.5)
		}
	}
	shelfY := 0.20
	bs.darkWood.AddBox(-hw+legS*0.4, hw-legS*0.4, shelfY-0.035, shelfY, -hd+legS*0.4, hd-legS*0.4)
	bs.oakTimber.AddBox(-hw+legS*0.6, hw-legS*0.6, shelfY, shelfY+0.03, -hd+legS*0.6, hd-legS*0.6)

	// Side towel bar with draped linen kitchen cloth on the left (-X) side.
	barX := -hw - 0.065
	bs.wroughtIron.AddStrut([3]float64{barX, blockBot + 0.09, -hd * 0.62}, [3]float64{barX, blockBot + 0.09, hd * 0.62}, 0.012, 8)
	bs.wroughtIron.AddStrut([3]float64{-hw, blockBot + 0.09, -hd * 0.56}, [3]float64{barX, blockBot + 0.09, -hd * 0.56}, 0.010, 6)
	bs.wroughtIron.AddStrut([3]float64{-hw, blockBot + 0.09, hd * 0.56}, [3]float64{barX, blockBot + 0.09, hd * 0.56}, 0.010, 6)
	bs.linenCloth.AddBox(barX-0.018, barX+0.018, blockBot-0.28, blockBot+0.10, -hd*0.32, hd*0.32)

	// Side cutting board resting on the left half of the block top.
	bs.darkWood.AddRotatedBoxY(-hw*0.36, 0.06, w*0.42, d*0.54, blockTop, blockTop+0.024, 0.06)

	// Steel butcher's cleaver standing embedded at a slight angle into the timber top.
	cleaverCX, cleaverCZ := hw*0.26, -hd*0.08
	bs.wroughtIron.AddOrientedBox([3]float64{cleaverCX, blockTop + 0.065, cleaverCZ}, [3]float64{0.012, 0.13, 0.22}, -0.18, 0.24, 0.08)
	// Wooden riveted cleaver handle extending upward-back.
	bs.darkWood.AddStrut([3]float64{cleaverCX - 0.01, blockTop + 0.10, cleaverCZ - 0.10}, [3]float64{cleaverCX - 0.04, blockTop + 0.16, cleaverCZ - 0.24}, 0.018, 8)
	bs.burnishedCopper.AddEllipsoid(cleaverCX-0.025, blockTop+0.13, cleaverCZ-0.17, 0.019, 0.008, 0.008, 3, 6)

	// Tied green herb bundle (rosemary/thyme sprigs) resting on the cutting board.
	herbX, herbZ := -hw*0.34, 0.04
	for i := range 7 {
		ang := -0.32 + float64(i)*0.11 + rng.RangeF(-0.02, 0.02)
		p0 := [3]float64{herbX - 0.14*math.Cos(ang), blockTop + 0.038, herbZ - 0.14*math.Sin(ang)}
		p1 := [3]float64{herbX + 0.14*math.Cos(ang), blockTop + 0.052 + 0.01*float64(i%2), herbZ + 0.14*math.Sin(ang)}
		bs.herbGreen.AddFrustum(p0, p1, 0.014, 0.026, 6)
	}
	// Twine tie wrapping the herb stems.
	bs.linenCloth.AddCylinderY(herbX-0.04, herbZ, blockTop+0.025, blockTop+0.068, 0.032, 0.032, 8)

	// Garlic bulbs & ceramic salt pinch bowl on the back corner.
	bs.flourDough.AddEllipsoid(-hw*0.42, blockTop+0.046, -hd*0.44, 0.032, 0.026, 0.032, 4, 8)
	bs.flourDough.AddEllipsoid(-hw*0.26, blockTop+0.044, -hd*0.48, 0.028, 0.024, 0.028, 4, 8)
	bs.ceramicGlaze.AddCylinderY(hw*0.52, hd*0.46, blockTop, blockTop+0.055, 0.048, 0.058, 10)
}

// ============================================================================
// Preset 7: pastry-case
// ============================================================================

func bkyBuildPastryCase(bs *bkyBuilderSet, w, d, h float64, rng *bkyRNG) {
	hw, hd := w*0.5, d*0.5
	baseH := h * 0.48
	glassTop := h
	mullionT := 0.034

	// Paneled timber / bistro base cabinet resting flush on Y=0.
	bs.darkWood.AddBox(-hw, hw, 0, 0.07, -hd, hd)
	bs.oakTimber.AddBox(-hw+0.02, hw-0.02, 0.07, baseH-0.05, -hd+0.02, hd-0.02)
	// Recessed decorative front wainscoting panels.
	panelCount := max(2, int(math.Round(w/0.55)))
	panelSpan := (w - 0.16) / float64(panelCount)
	for pi := range panelCount {
		x0 := -hw + 0.08 + float64(pi)*panelSpan + 0.03
		x1 := -hw + 0.08 + float64(pi+1)*panelSpan - 0.03
		bs.darkWood.AddBox(x0, x1, 0.14, baseH-0.12, hd-0.02, hd+0.012)
	}
	// Stone/marble counter deck separating cabinet base from glass showcase.
	bs.hearthStone.AddBox(-hw-0.025, hw+0.025, baseH-0.05, baseH, -hd-0.02, hd+0.025)

	// Glass showcase frame with brass/copper corner mullions and slanted front glass.
	topFrontZ := hd * 0.42
	// Rear vertical mullions.
	for _, sx := range []float64{-1, 1} {
		px := sx * (hw - mullionT*0.5)
		bs.burnishedCopper.AddBox(px-mullionT*0.5, px+mullionT*0.5, baseH, glassTop, -hd, -hd+mullionT)
		// Slanted front corner mullion from (hd, baseH) to (topFrontZ, glassTop).
		bs.burnishedCopper.AddStrut([3]float64{px, baseH, hd - mullionT*0.5}, [3]float64{px, glassTop, topFrontZ}, mullionT*0.55, 8)
		// Top side rail.
		bs.burnishedCopper.AddBox(px-mullionT*0.5, px+mullionT*0.5, glassTop-mullionT, glassTop, -hd, topFrontZ)
	}
	// Top front & rear horizontal rails.
	bs.burnishedCopper.AddBox(-hw, hw, glassTop-mullionT, glassTop, topFrontZ-mullionT*0.5, topFrontZ+mullionT*0.5)
	bs.burnishedCopper.AddBox(-hw, hw, glassTop-mullionT, glassTop, -hd, -hd+mullionT)

	// Transparent display glass panes (top, slanted front, left & right cheeks).
	bs.displayGlass.AddBox(-hw+mullionT, hw-mullionT, glassTop-0.018, glassTop-0.004, -hd+mullionT, topFrontZ)
	frontMidY := 0.5 * (baseH + glassTop)
	frontMidZ := 0.5 * (hd + topFrontZ)
	frontSlopeLen := math.Hypot(glassTop-baseH, hd-topFrontZ)
	frontPitch := -math.Atan2(hd-topFrontZ, glassTop-baseH)
	bs.displayGlass.AddOrientedBox([3]float64{0, frontMidY, frontMidZ}, [3]float64{w - 2*mullionT, frontSlopeLen, 0.014}, frontPitch, 0, 0)
	for _, sx := range []float64{-1, 1} {
		gx := sx * (hw - mullionT*0.5)
		bs.displayGlass.AddBox(gx-0.007, gx+0.007, baseH+0.01, glassTop-mullionT, -hd+mullionT, topFrontZ)
	}

	// Internal glass display shelf halfway up the showcase.
	midShelfY := baseH + (glassTop-baseH)*0.48
	bs.burnishedCopper.AddBox(-hw+mullionT, hw-mullionT, midShelfY-0.018, midShelfY, -hd+mullionT, topFrontZ+0.06)
	bs.displayGlass.AddBox(-hw+mullionT, hw-mullionT, midShelfY, midShelfY+0.012, -hd+mullionT, topFrontZ+0.08)

	// Stocked pastries on base deck: layered frosted cakes & fruit tarts.
	cakeCount := max(3, int(math.Round(w/0.52)))
	cakeSpan := w - 0.42
	for ci := range cakeCount {
		cx := -cakeSpan*0.5 + cakeSpan*float64(ci)/float64(max(1, cakeCount-1))
		bkyAddCake(bs, cx, baseH, rng.RangeF(-0.04, 0.06), 0.135, 0.16, ci%2 == 0)
	}

	// Stocked pastries on middle shelf: tarts, croissants, and eclairs on ceramic trays.
	trayCount := max(3, int(math.Round(w/0.50)))
	traySpan := w - 0.38
	for ti := range trayCount {
		tx := -traySpan*0.5 + traySpan*float64(ti)/float64(max(1, trayCount-1))
		bs.ceramicGlaze.AddBox(tx-0.16, tx+0.16, midShelfY+0.012, midShelfY+0.026, -0.14, 0.12)
		if ti%2 == 0 {
			bkyAddCake(bs, tx, midShelfY+0.026, -0.01, 0.10, 0.08, false)
		} else {
			bkyAddCroissant(bs, tx-0.06, midShelfY+0.026, -0.02, 0.95, 0.15)
			bkyAddCroissant(bs, tx+0.06, midShelfY+0.026, 0.02, 0.95, -0.15)
		}
	}
}

// ============================================================================
// Preset 8: bakery-interior (complete curated bakery room vignette)
// ============================================================================

func bkyBuildBakeryInterior(bs *bkyBuilderSet, w, d, h float64, rng *bkyRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.12
	wallT := 0.18

	// Checker/plank bakery floor deck resting flush on Y=0.
	tileCols := max(6, int(math.Round(w/0.65)))
	tileRows := max(5, int(math.Round(d/0.65)))
	tw := w / float64(tileCols)
	td := d / float64(tileRows)
	for r := range tileRows {
		for c := range tileCols {
			x0 := -hw + float64(c)*tw + 0.006
			x1 := -hw + float64(c+1)*tw - 0.006
			z0 := -hd + float64(r)*td + 0.006
			z1 := -hd + float64(r+1)*td - 0.006
			if (r+c)%2 == 0 {
				bs.hearthStone.AddBox(x0, x1, 0, floorH, z0, z1)
			} else {
				bs.oakTimber.AddBox(x0, x1, 0, floorH, z0, z1)
			}
		}
	}
	// Timber perimeter floor trim.
	bs.darkWood.AddBox(-hw-0.04, hw+0.04, 0, floorH+0.03, -hd-0.04, -hd+0.06)
	bs.darkWood.AddBox(-hw-0.04, -hw+0.06, 0, floorH+0.03, -hd, hd)

	// Cutaway L-shaped back (-Z) and left (-X) bakery walls with wainscoting & brick upper wall.
	wainscotH := floorH + 1.05
	bs.darkWood.AddBox(-hw, hw, floorH, wainscotH, -hd, -hd+wallT)
	bs.darkWood.AddBox(-hw, -hw+wallT, floorH, wainscotH, -hd, hd)
	bs.brickMasonry.AddBox(-hw, hw, wainscotH, h, -hd, -hd+wallT)
	bs.brickMasonry.AddBox(-hw, -hw+wallT, wainscotH, h, -hd, hd)

	// Half-timber vertical posts and overhead ceiling beams.
	for _, px := range []float64{-hw + 0.10, -hw * 0.32, hw * 0.32, hw - 0.10} {
		bs.darkWood.AddBox(px-0.075, px+0.075, floorH, h, -hd+wallT-0.03, -hd+wallT+0.07)
	}
	bs.darkWood.AddBox(-hw, hw, h-0.16, h, -hd, -hd+wallT+0.12)
	bs.darkWood.AddBox(-hw, -hw+wallT+0.12, h-0.16, h, -hd, hd)
	for _, rx := range []float64{-hw * 0.45, 0.05, hw * 0.52} {
		bs.darkWood.AddBox(rx-0.065, rx+0.065, h-0.16, h-0.02, -hd+wallT, hd-0.24)
	}

	// Twin warm copper pendant lamps hanging from the overhead beams.
	for _, lx := range []float64{-hw * 0.35, hw * 0.35} {
		lampY := h - 0.62
		bs.wroughtIron.AddStrut([3]float64{lx, h - 0.16, 0.15}, [3]float64{lx, lampY + 0.12, 0.15}, 0.010, 6)
		bs.burnishedCopper.AddCylinderY(lx, 0.15, lampY, lampY+0.14, 0.18, 0.05, 12)
		bs.emberGlow.AddEllipsoid(lx, lampY-0.01, 0.15, 0.055, 0.055, 0.055, 4, 10)
	}

	placeSub := func(ox, oy, oz float64, build func(sub *bkyBuilderSet)) {
		var sub bkyBuilderSet
		build(&sub)
		bkyMergeTranslated(bs, &sub, ox, oy, oz)
	}

	// 1. Brick oven against the back-left corner.
	ovenW := min(1.75, w*0.30)
	ovenD := min(1.45, d*0.32)
	ovenH := min(2.35, h-floorH-0.16)
	placeSub(-hw+wallT+ovenW*0.5+0.16, floorH, -hd+wallT+ovenD*0.5+0.06, func(sub *bkyBuilderSet) {
		bkyBuildBrickOven(sub, ovenW, ovenD, ovenH, rng)
	})

	// 2. Spice shelf mounted along the back-center wall.
	shelfW := min(1.45, w*0.24)
	shelfD := min(0.38, d*0.10)
	shelfH := min(1.38, (h-floorH)*0.48)
	placeSub(0.18, floorH+0.78, -hd+wallT+shelfD*0.5+0.02, func(sub *bkyBuilderSet) {
		bkyBuildSpiceShelf(sub, shelfW, shelfD, shelfH, rng)
	})

	// 3. Multi-tier bread rack stocked with loaves in the back-right corner.
	rackW := min(1.50, w*0.26)
	rackD := min(0.62, d*0.15)
	rackH := min(2.00, h-floorH-0.25)
	placeSub(hw-rackW*0.5-0.16, floorH, -hd+wallT+rackD*0.5+0.06, func(sub *bkyBuilderSet) {
		bkyBuildBreadRack(sub, rackW, rackD, rackH, rng)
	})

	// 4. Flour-dusted prep counter in the front-left / center-left workspace.
	prepW := min(1.90, w*0.32)
	prepD := min(0.88, d*0.20)
	placeSub(-hw+wallT+prepW*0.5+0.26, floorH, hd*0.32, func(sub *bkyBuilderSet) {
		bkyBuildPrepCounter(sub, prepW, prepD, 1.08, rng)
	})

	// 5. Heavy butcher block tucked between oven and front counter.
	placeSub(-0.08, floorH, -0.05, func(sub *bkyBuilderSet) {
		bkyBuildButcherBlock(sub, 0.92, 0.76, 1.02, rng)
	})

	// 6. Glass-front pastry display case in the front-right customer zone.
	caseW := min(1.68, w*0.29)
	caseD := min(0.82, d*0.19)
	placeSub(hw-caseW*0.5-0.22, floorH, hd*0.36, func(sub *bkyBuilderSet) {
		bkyBuildPastryCase(sub, caseW, caseD, 1.32, rng)
	})
}

// BuildBakery generates a procedural bakery or kitchen interior prop or room vignette
// aligned flush to Y = 0 with deterministic geometry, UVs, outward unit normals,
// tangents, and rich multi-material PBR slots.
func BuildBakery(opts BakeryOptions) (*scenemodel.Built, BakeryReport, error) {
	norm, err := bkyResolveOptions(opts)
	if err != nil {
		return nil, BakeryReport{}, err
	}

	rng := bkyNewRNG(norm.seed)
	var bs bkyBuilderSet

	switch norm.preset {
	case BakeryTypeBrickOven:
		bkyBuildBrickOven(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BakeryTypePrepCounter:
		bkyBuildPrepCounter(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BakeryTypeBreadRack:
		bkyBuildBreadRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BakeryTypeCauldronHearth:
		bkyBuildCauldronHearth(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BakeryTypeSpiceShelf:
		bkyBuildSpiceShelf(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BakeryTypeButcherBlock:
		bkyBuildButcherBlock(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BakeryTypePastryCase:
		bkyBuildPastryCase(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BakeryTypeBakeryInterior:
		bkyBuildBakeryInterior(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := bkyBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bkyAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type bkySlot struct {
		name    string
		builder *bkyMeshBuilder
		mat     bkyMatDef
	}
	slots := []bkySlot{
		{name: "brick_masonry", builder: &bs.brickMasonry, mat: pal.brickMasonry},
		{name: "hearth_stone", builder: &bs.hearthStone, mat: pal.hearthStone},
		{name: "oak_timber", builder: &bs.oakTimber, mat: pal.oakTimber},
		{name: "dark_wood", builder: &bs.darkWood, mat: pal.darkWood},
		{name: "flour_dough", builder: &bs.flourDough, mat: pal.flourDough},
		{name: "bread_crust", builder: &bs.breadCrust, mat: pal.breadCrust},
		{name: "wrought_iron", builder: &bs.wroughtIron, mat: pal.wroughtIron},
		{name: "burnished_copper", builder: &bs.burnishedCopper, mat: pal.burnishedCopper},
		{name: "ceramic_glaze", builder: &bs.ceramicGlaze, mat: pal.ceramicGlaze},
		{name: "display_glass", builder: &bs.displayGlass, mat: pal.displayGlass},
		{name: "ember_glow", builder: &bs.emberGlow, mat: pal.emberGlow},
		{name: "herb_green", builder: &bs.herbGreen, mat: pal.herbGreen},
		{name: "berry_soup", builder: &bs.berrySoup, mat: pal.berrySoup},
		{name: "linen_cloth", builder: &bs.linenCloth, mat: pal.linenCloth},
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
			return nil, BakeryReport{}, fmt.Errorf("scene: bakery %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, BakeryReport{}, fmt.Errorf("scene: bakery %q produced no geometry", norm.preset)
	}

	nodeName := "bakery_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, BakeryReport{}, err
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

	report := BakeryReport{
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

// BuildBakerySceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated bakery
// or kitchen GLB asset under warm hearth lighting with hero camera framing.
func BuildBakerySceneDoc(glbRelPath string, report BakeryReport) *sceneformat.SceneDoc {
	pal, ok := bkyResolvePalette(report.Style)
	if !ok {
		pal, _ = bkyResolvePalette(DefaultBakeryStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(1.9, radius*2.55)

	az := 0.46
	el := 0.28
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.55, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := bkyLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(100.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.80)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "bakery_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    bkyRoundF32(camX),
			Y:    bkyRoundF32(camY),
			PosZ: bkyRoundF32(camZ),
			RotX: bkyRoundF32(camPitch),
			RotY: bkyRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "bakery_key",
			Name: "Warm Bakery Key Light",
			X:    bkyRoundF32(cx - dist*0.65),
			Y:    bkyRoundF32(cy + dist*1.05),
			PosZ: bkyRoundF32(cz + dist*0.65),
			RotX: -0.70,
			RotY: -0.58,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "bakery_rim",
			Name: "Cool Kitchen Rim Light",
			X:    bkyRoundF32(cx + dist*0.78),
			Y:    bkyRoundF32(cy + dist*0.52),
			PosZ: bkyRoundF32(cz - dist*0.78),
			RotX: -0.34,
			RotY: 2.35,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "hearth_glow",
			Name: "Hearth Warmth Light",
			X:    bkyRoundF32(cx - spanX*0.18),
			Y:    bkyRoundF32(max(0.75, spanY*0.48)),
			PosZ: bkyRoundF32(cz + spanZ*0.28),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     bkyRoundF32(max(4.5, radius*2.8)),
			},
		},
		{
			ID:    modelID,
			Name:  "Bakery " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Bakery Kitchen - " + report.Type,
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
				HeightFalloff: 0.25,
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

// BuildBakerySceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated bakery or kitchen interior asset.
func BuildBakerySceneYAML(glbRelPath string, report BakeryReport) ([]byte, error) {
	doc := BuildBakerySceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate bakery scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode bakery scene: %w", err)
	}
	return raw, nil
}

func bkyLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(bkyClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func bkyRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
