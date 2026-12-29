package scenewrinkle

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

// Supported procedural windmill, watermill, and rural grain-mill prop presets for BuildWindmill.
const (
	WindmillTypeDutchWindmill  = "dutch-windmill"
	WindmillTypeWaterwheelMill = "waterwheel-mill"
	WindmillTypeGrainSilo      = "grain-silo"
	WindmillTypeMillstonePress = "millstone-press"
	WindmillTypeFlourWagon     = "flour-wagon"
	WindmillTypeWoodenSluice   = "wooden-sluice"
	WindmillTypeHayCrane       = "hay-crane"
	WindmillTypeMillHomestead  = "mill-homestead"
)

// Supported architectural material styles for BuildWindmill.
const (
	WindmillStyleDutchBrick        = "dutch-brick"
	WindmillStyleAlpineTimber      = "alpine-timber"
	WindmillStyleStoneMedieval     = "stone-medieval"
	WindmillStyleWeatheredFrontier = "weathered-frontier"
)

// Default parameters for procedural windmill and rural grain-mill asset generation.
const (
	DefaultWindmillType  = WindmillTypeDutchWindmill
	DefaultWindmillStyle = WindmillStyleDutchBrick
	DefaultWindmillSeed  = int64(1)
)

// WindmillTypes returns all 8 supported windmill and grain-mill prop preset names in canonical order.
func WindmillTypes() []string {
	return []string{
		WindmillTypeDutchWindmill,
		WindmillTypeWaterwheelMill,
		WindmillTypeGrainSilo,
		WindmillTypeMillstonePress,
		WindmillTypeFlourWagon,
		WindmillTypeWoodenSluice,
		WindmillTypeHayCrane,
		WindmillTypeMillHomestead,
	}
}

// WindmillStyles returns all 4 supported material style names in canonical order.
func WindmillStyles() []string {
	return []string{
		WindmillStyleDutchBrick,
		WindmillStyleAlpineTimber,
		WindmillStyleStoneMedieval,
		WindmillStyleWeatheredFrontier,
	}
}

// WindmillOptions configures procedural windmill, watermill, and rural grain-mill prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, outward unit normals,
// world-scale UVs, tangents, and multi-material PBR slots.
type WindmillOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// WindmillReport summarizes a generated procedural windmill or rural grain-mill asset.
type WindmillReport struct {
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

type wmilMatDef struct {
	Color     math3d.Vec4 `json:"-" yaml:"-" xml:"-"`
	Roughness float32     `json:"-" yaml:"-" xml:"-"`
	Metallic  float32     `json:"-" yaml:"-" xml:"-"`
	Emissive  math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
}

type wmilPalette struct {
	masonry      wmilMatDef
	oakTimber    wmilMatDef
	cedarShingle wmilMatDef
	sailCanvas   wmilMatDef
	burlapSack   wmilMatDef
	ironBand     wmilMatDef
	graniteStone wmilMatDef
	lanternGlass wmilMatDef
	goldenHay    wmilMatDef
	millWater    wmilMatDef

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

type wmilResolvedOpts struct {
	assetType string
	style     string
	width     float64
	depth     float64
	height    float64
	seed      int64
	palette   wmilPalette
}

func wmilDefaultDims(assetType string) (w, d, h float64, ok bool) {
	switch assetType {
	case WindmillTypeDutchWindmill:
		return 5.4, 5.4, 10.6, true
	case WindmillTypeWaterwheelMill:
		return 7.6, 5.8, 6.2, true
	case WindmillTypeGrainSilo:
		return 3.6, 3.6, 7.8, true
	case WindmillTypeMillstonePress:
		return 2.4, 2.2, 2.3, true
	case WindmillTypeFlourWagon:
		return 2.0, 3.4, 1.75, true
	case WindmillTypeWoodenSluice:
		return 6.4, 1.8, 3.2, true
	case WindmillTypeHayCrane:
		return 2.6, 3.4, 4.4, true
	case WindmillTypeMillHomestead:
		return 14.4, 12.4, 10.8, true
	default:
		return 0, 0, 0, false
	}
}

func wmilHexColor(hex string) math3d.Vec4 {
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

func wmilResolvePalette(style string) (wmilPalette, bool) {
	switch style {
	case WindmillStyleDutchBrick:
		return wmilPalette{
			masonry:      wmilMatDef{Color: wmilHexColor("#9c4936"), Roughness: 0.86, Metallic: 0.0},
			oakTimber:    wmilMatDef{Color: wmilHexColor("#4e3422"), Roughness: 0.82, Metallic: 0.0},
			cedarShingle: wmilMatDef{Color: wmilHexColor("#5e3f2d"), Roughness: 0.85, Metallic: 0.0},
			sailCanvas:   wmilMatDef{Color: wmilHexColor("#efe5cc"), Roughness: 0.88, Metallic: 0.0},
			burlapSack:   wmilMatDef{Color: wmilHexColor("#b89a6a"), Roughness: 0.94, Metallic: 0.0},
			ironBand:     wmilMatDef{Color: wmilHexColor("#2c3035"), Roughness: 0.44, Metallic: 0.88},
			graniteStone: wmilMatDef{Color: wmilHexColor("#7d7c77"), Roughness: 0.90, Metallic: 0.0},
			lanternGlass: wmilMatDef{Color: wmilHexColor("#ffcf70"), Roughness: 0.25, Metallic: 0.0, Emissive: math3d.Vec3{X: 2.2, Y: 1.45, Z: 0.55}},
			goldenHay:    wmilMatDef{Color: wmilHexColor("#d8ae4e"), Roughness: 0.92, Metallic: 0.0},
			millWater:    wmilMatDef{Color: wmilHexColor("#4c8296"), Roughness: 0.14, Metallic: 0.05},
			skyZenith:    "#4a7ab5",
			skyHorizon:   "#d9c9a9",
			skyGround:    "#5c5442",
			ambientHex:   "#d4c9b8",
			keyHex:       "#ffe6bf",
			rimHex:       "#9ec3e6",
			pointHex:     "#ffbe66",
			fogHex:       "#cfc4ad",
			ambInt:       0.42,
			iblInt:       0.55,
			keyInt:       2.4,
			rimInt:       0.75,
			pointInt:     2.2,
			exposure:     1.05,
			fogDensity:   0.008,
		}, true
	case WindmillStyleAlpineTimber:
		return wmilPalette{
			masonry:      wmilMatDef{Color: wmilHexColor("#cbc3b2"), Roughness: 0.88, Metallic: 0.0},
			oakTimber:    wmilMatDef{Color: wmilHexColor("#7a5130"), Roughness: 0.80, Metallic: 0.0},
			cedarShingle: wmilMatDef{Color: wmilHexColor("#44372f"), Roughness: 0.86, Metallic: 0.0},
			sailCanvas:   wmilMatDef{Color: wmilHexColor("#f2eee4"), Roughness: 0.86, Metallic: 0.0},
			burlapSack:   wmilMatDef{Color: wmilHexColor("#c2a77b"), Roughness: 0.92, Metallic: 0.0},
			ironBand:     wmilMatDef{Color: wmilHexColor("#32383e"), Roughness: 0.42, Metallic: 0.86},
			graniteStone: wmilMatDef{Color: wmilHexColor("#898b8c"), Roughness: 0.88, Metallic: 0.0},
			lanternGlass: wmilMatDef{Color: wmilHexColor("#ffd980"), Roughness: 0.22, Metallic: 0.0, Emissive: math3d.Vec3{X: 2.4, Y: 1.65, Z: 0.65}},
			goldenHay:    wmilMatDef{Color: wmilHexColor("#dec062"), Roughness: 0.90, Metallic: 0.0},
			millWater:    wmilMatDef{Color: wmilHexColor("#3e88a3"), Roughness: 0.12, Metallic: 0.06},
			skyZenith:    "#3b74bd",
			skyHorizon:   "#d4e2ed",
			skyGround:    "#596652",
			ambientHex:   "#d8e0e8",
			keyHex:       "#fff0d4",
			rimHex:       "#a8d0f2",
			pointHex:     "#ffc870",
			fogHex:       "#cddae6",
			ambInt:       0.46,
			iblInt:       0.60,
			keyInt:       2.5,
			rimInt:       0.80,
			pointInt:     2.0,
			exposure:     1.06,
			fogDensity:   0.007,
		}, true
	case WindmillStyleStoneMedieval:
		return wmilPalette{
			masonry:      wmilMatDef{Color: wmilHexColor("#736f67"), Roughness: 0.92, Metallic: 0.0},
			oakTimber:    wmilMatDef{Color: wmilHexColor("#3c2b1e"), Roughness: 0.86, Metallic: 0.0},
			cedarShingle: wmilMatDef{Color: wmilHexColor("#3c403c"), Roughness: 0.88, Metallic: 0.0},
			sailCanvas:   wmilMatDef{Color: wmilHexColor("#dfd4ba"), Roughness: 0.90, Metallic: 0.0},
			burlapSack:   wmilMatDef{Color: wmilHexColor("#a68c60"), Roughness: 0.95, Metallic: 0.0},
			ironBand:     wmilMatDef{Color: wmilHexColor("#242527"), Roughness: 0.50, Metallic: 0.84},
			graniteStone: wmilMatDef{Color: wmilHexColor("#686660"), Roughness: 0.92, Metallic: 0.0},
			lanternGlass: wmilMatDef{Color: wmilHexColor("#ffb852"), Roughness: 0.28, Metallic: 0.0, Emissive: math3d.Vec3{X: 2.3, Y: 1.30, Z: 0.42}},
			goldenHay:    wmilMatDef{Color: wmilHexColor("#c49e46"), Roughness: 0.94, Metallic: 0.0},
			millWater:    wmilMatDef{Color: wmilHexColor("#3c6773"), Roughness: 0.16, Metallic: 0.04},
			skyZenith:    "#4a5e78",
			skyHorizon:   "#c2beb3",
			skyGround:    "#474a3e",
			ambientHex:   "#bfbca8",
			keyHex:       "#ffe0b2",
			rimHex:       "#8fa8c2",
			pointHex:     "#ffaa4c",
			fogHex:       "#b8b5ab",
			ambInt:       0.38,
			iblInt:       0.48,
			keyInt:       2.2,
			rimInt:       0.68,
			pointInt:     2.6,
			exposure:     1.02,
			fogDensity:   0.011,
		}, true
	case WindmillStyleWeatheredFrontier:
		return wmilPalette{
			masonry:      wmilMatDef{Color: wmilHexColor("#a69076"), Roughness: 0.91, Metallic: 0.0},
			oakTimber:    wmilMatDef{Color: wmilHexColor("#6b5c4d"), Roughness: 0.89, Metallic: 0.0},
			cedarShingle: wmilMatDef{Color: wmilHexColor("#695749"), Roughness: 0.90, Metallic: 0.0},
			sailCanvas:   wmilMatDef{Color: wmilHexColor("#e3d6be"), Roughness: 0.91, Metallic: 0.0},
			burlapSack:   wmilMatDef{Color: wmilHexColor("#b09772"), Roughness: 0.95, Metallic: 0.0},
			ironBand:     wmilMatDef{Color: wmilHexColor("#3d332d"), Roughness: 0.56, Metallic: 0.78},
			graniteStone: wmilMatDef{Color: wmilHexColor("#8a8073"), Roughness: 0.91, Metallic: 0.0},
			lanternGlass: wmilMatDef{Color: wmilHexColor("#ffc463"), Roughness: 0.26, Metallic: 0.0, Emissive: math3d.Vec3{X: 2.1, Y: 1.38, Z: 0.48}},
			goldenHay:    wmilMatDef{Color: wmilHexColor("#d6b25c"), Roughness: 0.93, Metallic: 0.0},
			millWater:    wmilMatDef{Color: wmilHexColor("#557d87"), Roughness: 0.16, Metallic: 0.04},
			skyZenith:    "#5c82ad",
			skyHorizon:   "#e0c9a4",
			skyGround:    "#6e5e46",
			ambientHex:   "#d6c4a8",
			keyHex:       "#ffdfa8",
			rimHex:       "#b2c8db",
			pointHex:     "#ffb659",
			fogHex:       "#d6c3a5",
			ambInt:       0.44,
			iblInt:       0.54,
			keyInt:       2.45,
			rimInt:       0.72,
			pointInt:     2.1,
			exposure:     1.04,
			fogDensity:   0.009,
		}, true
	default:
		return wmilPalette{}, false
	}
}

func wmilIsPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func wmilResolveOptions(opts WindmillOptions) (wmilResolvedOpts, error) {
	assetType := strings.ToLower(strings.TrimSpace(opts.Type))
	if assetType == "" {
		assetType = DefaultWindmillType
	}
	defW, defD, defH, ok := wmilDefaultDims(assetType)
	if !ok {
		return wmilResolvedOpts{}, fmt.Errorf("scene: unsupported windmill type %q (want one of: %s)", opts.Type, strings.Join(WindmillTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultWindmillStyle
	}
	pal, ok := wmilResolvePalette(style)
	if !ok {
		return wmilResolvedOpts{}, fmt.Errorf("scene: unsupported windmill style %q (want one of: %s)", opts.Style, strings.Join(WindmillStyles(), ", "))
	}

	w := opts.Width
	if w == 0 {
		w = defW
	} else if !wmilIsPositiveFinite(w) {
		return wmilResolvedOpts{}, fmt.Errorf("scene: windmill width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defD
	} else if !wmilIsPositiveFinite(d) {
		return wmilResolvedOpts{}, fmt.Errorf("scene: windmill depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defH
	} else if !wmilIsPositiveFinite(h) {
		return wmilResolvedOpts{}, fmt.Errorf("scene: windmill height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultWindmillSeed
	}

	return wmilResolvedOpts{
		assetType: assetType,
		style:     style,
		width:     w,
		depth:     d,
		height:    h,
		seed:      seed,
		palette:   pal,
	}, nil
}

// wmilRNG is a deterministic xorshift64* PRNG for rural grain-mill variations.
type wmilRNG struct {
	state uint64
}

func wmilNewRNG(seed int64) *wmilRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xfeedfacecafebeef
	}
	return &wmilRNG{state: s}
}

func (r *wmilRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *wmilRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *wmilRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

// wmilMeshBuilder accumulates indexed triangle geometry with clean world-scale UVs and outward unit normals.
type wmilMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func wmilClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func wmilNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func wmilCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func wmilSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func wmilAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func wmilScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func wmilDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func wmilTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *wmilMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *wmilMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := wmilNormalize3(n)
	i0 := b.AddVertex(p0, nn, wmilTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, wmilTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, wmilTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *wmilMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := wmilNormalize3(n)
	i0 := b.AddVertex(p0, nn, wmilTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, wmilTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, wmilTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, wmilTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

// addBox emits a closed axis-aligned box [x0,x1] x [y0,y1] x [z0,z1].
func (b *wmilMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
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

// addBeam emits a rectangular beam along segment a->b with cross-section thickness w x h.
func (b *wmilMeshBuilder) AddBeam(a, c [3]float64, w, h float64) {
	axis := wmilSub3(c, a)
	length := math.Sqrt(wmilDot3(axis, axis))
	if length < 1e-6 || w <= 1e-7 || h <= 1e-7 {
		return
	}
	dir := wmilScale3(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	right := wmilNormalize3(wmilCross3(dir, ref))
	up := wmilNormalize3(wmilCross3(right, dir))

	hw, hh := w*0.5, h*0.5
	pt := func(base [3]float64, rx, uy float64) [3]float64 {
		return wmilAdd3(base, wmilAdd3(wmilScale3(right, rx), wmilScale3(up, uy)))
	}

	a0 := pt(a, -hw, -hh)
	a1 := pt(a, hw, -hh)
	a2 := pt(a, hw, hh)
	a3 := pt(a, -hw, hh)

	c0 := pt(c, -hw, -hh)
	c1 := pt(c, hw, -hh)
	c2 := pt(c, hw, hh)
	c3 := pt(c, -hw, hh)

	negDir := wmilScale3(dir, -1)
	negRight := wmilScale3(right, -1)
	negUp := wmilScale3(up, -1)

	b.AddQuad(a0, a3, a2, a1, negDir)
	b.AddQuad(c0, c1, c2, c3, dir)
	b.AddQuad(a0, a1, c1, c0, negUp)
	b.AddQuad(a1, a2, c2, c1, right)
	b.AddQuad(a2, a3, c3, c2, up)
	b.AddQuad(a3, a0, c0, c3, negRight)
}

// addCylinderY emits a closed vertical frustum/cylinder centered at (cx, cz) from y0 (r0) to y1 (r1).
func (b *wmilMeshBuilder) AddCylinderY(cx, cz, y0, y1, r0, r1 float64, segs int) {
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

		nSide := wmilNormalize3([3]float64{nr * cm, ny, nr * sm})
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
func (b *wmilMeshBuilder) AddCylinderX(cy, cz, x0, x1, r0, r1 float64, segs int) {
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

		nSide := wmilNormalize3([3]float64{nx, nr * cm, nr * sm})
		b.AddQuad(p00, p10, p11, p01, nSide)

		if r1 > 1e-7 {
			b.AddTri([3]float64{x1, cy, cz}, p01, p11, [3]float64{1, 0, 0})
		}
		if r0 > 1e-7 {
			b.AddTri([3]float64{x0, cy, cz}, p10, p00, [3]float64{-1, 0, 0})
		}
	}
}

// addCylinderZ emits a closed horizontal cylinder/frustum along Z from z0 (r0) to z1 (r1) at (cx, cy).
func (b *wmilMeshBuilder) AddCylinderZ(cx, cy, z0, z1, r0, r1 float64, segs int) {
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

		nSide := wmilNormalize3([3]float64{nr * cm, nr * sm, nz})
		b.AddQuad(p10, p00, p01, p11, nSide)

		if r1 > 1e-7 {
			b.AddTri([3]float64{cx, cy, z1}, p01, p11, [3]float64{0, 0, 1})
		}
		if r0 > 1e-7 {
			b.AddTri([3]float64{cx, cy, z0}, p10, p00, [3]float64{0, 0, -1})
		}
	}
}

// addRingY emits a closed hollow cylindrical ring around Y from y0 to y1 with radii rIn..rOut.
func (b *wmilMeshBuilder) AddRingY(cx, cz, y0, y1, rIn, rOut float64, segs int) {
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
func (b *wmilMeshBuilder) AddRingX(cy, cz, x0, x1, rIn, rOut float64, segs int) {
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

// addRingZ emits a closed hollow cylindrical ring around Z from z0 to z1 with radii rIn..rOut.
func (b *wmilMeshBuilder) AddRingZ(cx, cy, z0, z1, rIn, rOut float64, segs int) {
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
		b.AddQuad(o01, o11, i11, i01, [3]float64{0, 0, 1})
		b.AddQuad(o10, o00, i00, i10, [3]float64{0, 0, -1})
	}
}

// addEllipsoid emits a smooth UV ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func (b *wmilMeshBuilder) AddEllipsoid(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 || rings < 2 || segs < 3 {
		return
	}
	pt := func(phi, theta float64) ([3]float64, [3]float64) {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		p := [3]float64{cx + rx*sp*ct, cy + ry*cp, cz + rz*sp*st}
		n := wmilNormalize3([3]float64{(sp * ct) / rx, cp / ry, (sp * st) / rz})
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
			nAvg := wmilNormalize3([3]float64{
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
func (b *wmilMeshBuilder) AddConvexPrismZ(profile [][2]float64, z0, z1 float64) {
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
		nSide := wmilNormalize3([3]float64{ey, -ex, 0})
		b.AddQuad(
			[3]float64{ax, ay, z1},
			[3]float64{ax, ay, z0},
			[3]float64{bx, by, z0},
			[3]float64{bx, by, z1},
			nSide,
		)
	}
}

type wmilBuilders struct {
	masonry      wmilMeshBuilder
	oakTimber    wmilMeshBuilder
	cedarShingle wmilMeshBuilder
	sailCanvas   wmilMeshBuilder
	burlapSack   wmilMeshBuilder
	ironBand     wmilMeshBuilder
	graniteStone wmilMeshBuilder
	lanternGlass wmilMeshBuilder
	goldenHay    wmilMeshBuilder
	millWater    wmilMeshBuilder
}

// BuildWindmill generates a deterministic, y=0 grounded procedural windmill, watermill,
// or rural grain-mill prop with multi-material PBR slots, clean outward unit normals,
// UVs, and glTF tangents.
func BuildWindmill(opts WindmillOptions) (*scenemodel.Built, WindmillReport, error) {
	norm, err := wmilResolveOptions(opts)
	if err != nil {
		return nil, WindmillReport{}, err
	}

	rng := wmilNewRNG(norm.seed)
	var wb wmilBuilders

	switch norm.assetType {
	case WindmillTypeDutchWindmill:
		wmilBuildDutchWindmill(&wb, norm.width, norm.depth, norm.height, rng)
	case WindmillTypeWaterwheelMill:
		wmilBuildWaterwheelMill(&wb, norm.width, norm.depth, norm.height, rng)
	case WindmillTypeGrainSilo:
		wmilBuildGrainSilo(&wb, norm.width, norm.depth, norm.height, rng)
	case WindmillTypeMillstonePress:
		wmilBuildMillstonePress(&wb, norm.width, norm.depth, norm.height, rng)
	case WindmillTypeFlourWagon:
		wmilBuildFlourWagon(&wb, norm.width, norm.depth, norm.height, rng)
	case WindmillTypeWoodenSluice:
		wmilBuildWoodenSluice(&wb, norm.width, norm.depth, norm.height, rng)
	case WindmillTypeHayCrane:
		wmilBuildHayCrane(&wb, norm.width, norm.depth, norm.height, rng)
	case WindmillTypeMillHomestead:
		wmilBuildMillHomestead(&wb, norm.width, norm.depth, norm.height, rng)
	}

	type wmilSlot struct {
		name    string
		builder *wmilMeshBuilder
		mat     wmilMatDef
	}
	pal := norm.palette
	slots := []wmilSlot{
		{name: "masonry", builder: &wb.masonry, mat: pal.masonry},
		{name: "oak_timber", builder: &wb.oakTimber, mat: pal.oakTimber},
		{name: "cedar_shingle", builder: &wb.cedarShingle, mat: pal.cedarShingle},
		{name: "sail_canvas", builder: &wb.sailCanvas, mat: pal.sailCanvas},
		{name: "burlap_sack", builder: &wb.burlapSack, mat: pal.burlapSack},
		{name: "iron_band", builder: &wb.ironBand, mat: pal.ironBand},
		{name: "granite_stone", builder: &wb.graniteStone, mat: pal.graniteStone},
		{name: "lantern_glass", builder: &wb.lanternGlass, mat: pal.lanternGlass},
		{name: "golden_hay", builder: &wb.goldenHay, mat: pal.goldenHay},
		{name: "mill_water", builder: &wb.millWater, mat: pal.millWater},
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
			return nil, WindmillReport{}, fmt.Errorf("scene: windmill %s %s tangents: %w", norm.assetType, sl.name, err)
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
		return nil, WindmillReport{}, fmt.Errorf("scene: windmill %q produced no geometry", norm.assetType)
	}

	nodeName := "windmill_" + strings.ReplaceAll(norm.assetType, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, WindmillReport{}, err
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

	report := WindmillReport{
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

// BuildWindmillSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated windmill
// or rural grain-mill GLB asset with pastoral golden-hour lighting and hero camera framing.
func BuildWindmillSceneDoc(glbRelPath string, report WindmillReport) *sceneformat.SceneDoc {
	pal, ok := wmilResolvePalette(report.Style)
	if !ok {
		pal, _ = wmilResolvePalette(DefaultWindmillStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.4, radius*2.7)

	az := 0.46
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.7, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := wmilLookAtEuler(camX, camY, camZ, cx, cy, cz)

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

	modelID := "windmill_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    wmilRoundF32(camX),
			Y:    wmilRoundF32(camY),
			PosZ: wmilRoundF32(camZ),
			RotX: wmilRoundF32(camPitch),
			RotY: wmilRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "mill_sun",
			Name: "Pastoral Sun Key",
			X:    wmilRoundF32(cx - dist*0.72),
			Y:    wmilRoundF32(cy + dist*1.12),
			PosZ: wmilRoundF32(cz + dist*0.58),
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
			ID:   "mill_rim",
			Name: "Countryside Sky Rim",
			X:    wmilRoundF32(cx + dist*0.80),
			Y:    wmilRoundF32(cy + dist*0.48),
			PosZ: wmilRoundF32(cz - dist*0.80),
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
			Name: "Mill Lantern Glow",
			X:    wmilRoundF32(cx + spanX*0.22),
			Y:    wmilRoundF32(max(0.9, spanY*0.38)),
			PosZ: wmilRoundF32(cz + spanZ*0.36),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     wmilRoundF32(max(6.0, radius*2.8)),
			},
		},
		{
			ID:    modelID,
			Name:  "Windmill " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Rural Grain Mill - " + report.Type,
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

// BuildWindmillSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated windmill or rural grain-mill asset.
func BuildWindmillSceneYAML(glbRelPath string, report WindmillReport) ([]byte, error) {
	if strings.TrimSpace(glbRelPath) == "" {
		return nil, fmt.Errorf("scene: windmill scene model path cannot be empty")
	}
	doc := BuildWindmillSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate windmill scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode windmill scene: %w", err)
	}
	return raw, nil
}

func wmilLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(wmilClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func wmilRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}

// ============================================================================
// Shared Rural Mill Prop Helpers
// ============================================================================

// wmilAddBurlapSack places a plump tied burlap grain sack resting at baseY.
func wmilAddBurlapSack(wb *wmilBuilders, cx, baseY, cz, rx, ry, rz float64) {
	wb.burlapSack.AddEllipsoid(cx, baseY+ry*0.86, cz, rx, ry*0.92, rz, 6, 10)
	// Pinched neck tie and flared gathered top cuff.
	neckY := baseY + ry*1.64
	wb.oakTimber.AddCylinderY(cx, cz, neckY-0.03, neckY+0.03, rx*0.36, rx*0.34, 8)
	wb.burlapSack.AddCylinderY(cx, cz, neckY+0.02, neckY+0.14, rx*0.30, rx*0.44, 8)
}

// wmilAddSpokedWheelX builds a wooden spoked wheel centered at (cx, cy, cz) with axle along X.
func wmilAddSpokedWheelX(wb *wmilBuilders, cx, cy, cz, radius, rimW, rimT float64, spokes int) {
	x0, x1 := cx-rimW*0.5, cx+rimW*0.5
	// Outer iron tire band and wooden felloe rim.
	wb.ironBand.AddRingX(cy, cz, x0-0.008, x1+0.008, radius-rimT*0.24, radius, 20)
	wb.oakTimber.AddRingX(cy, cz, x0, x1, radius-rimT, radius-rimT*0.22, 20)
	// Central hub with iron band collars.
	hubR := max(0.08, radius*0.20)
	wb.oakTimber.AddCylinderX(cy, cz, x0-0.06, x1+0.06, hubR, hubR, 12)
	wb.ironBand.AddCylinderX(cy, cz, x0-0.07, x0-0.03, hubR*1.06, hubR*1.06, 12)
	wb.ironBand.AddCylinderX(cy, cz, x1+0.03, x1+0.07, hubR*1.06, hubR*1.06, 12)
	// Radial timber spokes.
	spokeW := max(0.035, radius*0.08)
	for i := range spokes {
		ang := 2.0 * math.Pi * float64(i) / float64(spokes)
		sy := math.Cos(ang)
		sz := math.Sin(ang)
		a := [3]float64{cx, cy + hubR*0.75*sy, cz + hubR*0.75*sz}
		c := [3]float64{cx, cy + (radius-rimT*0.85)*sy, cz + (radius-rimT*0.85)*sz}
		wb.oakTimber.AddBeam(a, c, spokeW, spokeW*0.85)
	}
}

// wmilAddFramedLanternWindow adds a timber-framed warm emissive lantern window on a vertical wall face.
func wmilAddFramedLanternWindow(wb *wmilBuilders, cx, cy, cz, winW, winH, depth float64, faceAxis string) {
	frameT := 0.06
	hw, hh := winW*0.5, winH*0.5
	switch faceAxis {
	case "+z":
		wb.lanternGlass.AddBox(cx-hw+frameT, cx+hw-frameT, cy-hh+frameT, cy+hh-frameT, cz, cz+depth*0.6)
		wb.oakTimber.AddBox(cx-hw, cx+hw, cy-hh, cy-hh+frameT, cz, cz+depth)
		wb.oakTimber.AddBox(cx-hw, cx+hw, cy+hh-frameT, cy+hh, cz, cz+depth)
		wb.oakTimber.AddBox(cx-hw, cx-hw+frameT, cy-hh, cy+hh, cz, cz+depth)
		wb.oakTimber.AddBox(cx+hw-frameT, cx+hw, cy-hh, cy+hh, cz, cz+depth)
		wb.oakTimber.AddBox(cx-0.025, cx+0.025, cy-hh, cy+hh, cz, cz+depth*0.9)
		wb.oakTimber.AddBox(cx-hw, cx+hw, cy-0.025, cy+0.025, cz, cz+depth*0.9)
	case "-z":
		wb.lanternGlass.AddBox(cx-hw+frameT, cx+hw-frameT, cy-hh+frameT, cy+hh-frameT, cz-depth*0.6, cz)
		wb.oakTimber.AddBox(cx-hw, cx+hw, cy-hh, cy-hh+frameT, cz-depth, cz)
		wb.oakTimber.AddBox(cx-hw, cx+hw, cy+hh-frameT, cy+hh, cz-depth, cz)
		wb.oakTimber.AddBox(cx-hw, cx-hw+frameT, cy-hh, cy+hh, cz-depth, cz)
		wb.oakTimber.AddBox(cx+hw-frameT, cx+hw, cy-hh, cy+hh, cz-depth, cz)
		wb.oakTimber.AddBox(cx-0.025, cx+0.025, cy-hh, cy+hh, cz-depth*0.9, cz)
		wb.oakTimber.AddBox(cx-hw, cx+hw, cy-0.025, cy+0.025, cz-depth*0.9, cz)
	case "+x":
		wb.lanternGlass.AddBox(cx, cx+depth*0.6, cy-hh+frameT, cy+hh-frameT, cz-hw+frameT, cz+hw-frameT)
		wb.oakTimber.AddBox(cx, cx+depth, cy-hh, cy-hh+frameT, cz-hw, cz+hw)
		wb.oakTimber.AddBox(cx, cx+depth, cy+hh-frameT, cy+hh, cz-hw, cz+hw)
		wb.oakTimber.AddBox(cx, cx+depth, cy-hh, cy+hh, cz-hw, cz-hw+frameT)
		wb.oakTimber.AddBox(cx, cx+depth, cy-hh, cy+hh, cz+hw-frameT, cz+hw)
		wb.oakTimber.AddBox(cx, cx+depth*0.9, cy-hh, cy+hh, cz-0.025, cz+0.025)
		wb.oakTimber.AddBox(cx, cx+depth*0.9, cy-0.025, cy+0.025, cz-hw, cz+hw)
	case "-x":
		wb.lanternGlass.AddBox(cx-depth*0.6, cx, cy-hh+frameT, cy+hh-frameT, cz-hw+frameT, cz+hw-frameT)
		wb.oakTimber.AddBox(cx-depth, cx, cy-hh, cy-hh+frameT, cz-hw, cz+hw)
		wb.oakTimber.AddBox(cx-depth, cx, cy+hh-frameT, cy+hh, cz-hw, cz+hw)
		wb.oakTimber.AddBox(cx-depth, cx, cy-hh, cy+hh, cz-hw, cz-hw+frameT)
		wb.oakTimber.AddBox(cx-depth, cx, cy-hh, cy+hh, cz+hw-frameT, cz+hw)
		wb.oakTimber.AddBox(cx-depth*0.9, cx, cy-hh, cy+hh, cz-0.025, cz+0.025)
		wb.oakTimber.AddBox(cx-depth*0.9, cx, cy-0.025, cy+0.025, cz-hw, cz+hw)
	}
}

// ============================================================================
// Preset 1: dutch-windmill
// Tapered octagonal stone-and-shingle mill tower, wooden balcony gallery,
// domed cap with tailpole, and 4 lattice canvas-sail blades.
// ============================================================================

func wmilBuildDutchWindmill(wb *wmilBuilders, w, d, h float64, rng *wmilRNG) {
	baseR := min(w, d) * 0.42
	plinthH := h * 0.08
	masonryTopY := h * 0.34
	galleryY := h * 0.33
	towerTopY := h * 0.74
	capTopY := h * 0.94

	rPlinth := baseR * 1.06
	rMasonryTop := baseR * 0.86
	rTowerTop := baseR * 0.56

	// 1. Octagonal granite foundation plinth and lower stone/brick masonry base.
	wb.graniteStone.AddCylinderY(0, 0, 0, plinthH, rPlinth, rPlinth*0.98, 8)
	wb.masonry.AddCylinderY(0, 0, plinthH, masonryTopY, baseR, rMasonryTop, 8)
	// Iron tension collar at transition.
	wb.ironBand.AddCylinderY(0, 0, masonryTopY-0.12, masonryTopY+0.04, rMasonryTop*1.015, rMasonryTop*1.015, 8)

	// 2. Upper tapered octagonal shingled smock tower.
	wb.cedarShingle.AddCylinderY(0, 0, masonryTopY, towerTopY, rMasonryTop*0.99, rTowerTop, 8)
	// Corner oak vertical trim ribs along the 8 octagonal edges.
	for i := range 8 {
		ang := 2.0 * math.Pi * float64(i) / 8.0
		c, s := math.Cos(ang), math.Sin(ang)
		a := [3]float64{rMasonryTop * 0.99 * c, masonryTopY, rMasonryTop * 0.99 * s}
		bPt := [3]float64{rTowerTop * c, towerTopY, rTowerTop * s}
		wb.oakTimber.AddBeam(a, bPt, 0.11, 0.11)
	}

	// 3. Wooden balcony gallery (stage) encircling the tower with diagonal knee braces & railing.
	galOuterR := rMasonryTop + 0.92
	galInnerR := rMasonryTop * 0.94
	wb.oakTimber.AddRingY(0, 0, galleryY-0.12, galleryY+0.04, galInnerR, galOuterR, 8)
	railH := 0.92
	for i := range 8 {
		ang := 2.0 * math.Pi * float64(i) / 8.0
		angNext := 2.0 * math.Pi * float64(i+1) / 8.0
		c, s := math.Cos(ang), math.Sin(ang)
		cn, sn := math.Cos(angNext), math.Sin(angNext)
		// Diagonal support strut from lower masonry wall to outer gallery edge.
		wb.oakTimber.AddBeam(
			[3]float64{baseR * 0.92 * c, galleryY - 1.25, baseR * 0.92 * s},
			[3]float64{(galOuterR - 0.12) * c, galleryY - 0.08, (galOuterR - 0.12) * s},
			0.12, 0.12,
		)
		// Railing corner post.
		px, pz := (galOuterR-0.08)*c, (galOuterR-0.08)*s
		wb.oakTimber.AddBox(px-0.055, px+0.055, galleryY+0.04, galleryY+railH, pz-0.055, pz+0.055)
		// Top & mid railing bars between posts.
		nx, nz := (galOuterR-0.08)*cn, (galOuterR-0.08)*sn
		wb.oakTimber.AddBeam([3]float64{px, galleryY + railH - 0.04, pz}, [3]float64{nx, galleryY + railH - 0.04, nz}, 0.08, 0.08)
		wb.oakTimber.AddBeam([3]float64{px, galleryY + railH*0.52, pz}, [3]float64{nx, galleryY + railH*0.52, nz}, 0.06, 0.06)
	}

	// 4. Domed ogival shingled cap + timber cap collar + rear winding tailpole.
	wb.oakTimber.AddCylinderY(0, 0, towerTopY-0.08, towerTopY+0.14, rTowerTop*1.08, rTowerTop*1.08, 12)
	capH := capTopY - towerTopY
	wb.cedarShingle.AddCylinderY(0, 0, towerTopY+0.12, towerTopY+capH*0.48, rTowerTop*1.10, rTowerTop*0.92, 12)
	wb.cedarShingle.AddCylinderY(0, 0, towerTopY+capH*0.48, towerTopY+capH*0.82, rTowerTop*0.92, rTowerTop*0.48, 12)
	wb.cedarShingle.AddCylinderY(0, 0, towerTopY+capH*0.82, capTopY, rTowerTop*0.48, 0.06, 12)
	wb.ironBand.AddCylinderY(0, 0, capTopY-0.04, h, 0.05, 0.015, 8)
	// Rear wooden tailpole & brace extending down toward the gallery on -Z.
	wb.oakTimber.AddBeam(
		[3]float64{0, towerTopY + capH*0.36, -rTowerTop * 0.90},
		[3]float64{0, galleryY + 0.35, -galOuterR * 1.18},
		0.14, 0.14,
	)
	for _, sx := range []float64{-1, 1} {
		wb.oakTimber.AddBeam(
			[3]float64{sx * rTowerTop * 0.55, towerTopY + capH*0.26, -rTowerTop * 0.72},
			[3]float64{0, galleryY + 1.45, -galOuterR * 0.98},
			0.09, 0.09,
		)
	}

	// 5. Front arched oak doorway on +Z with granite steps, plus warm lantern windows.
	doorZ := baseR * 0.94
	doorW, doorH := 1.08, 1.95
	wb.graniteStone.AddBox(-doorW*0.65, doorW*0.65, 0, plinthH*0.55, doorZ-0.1, doorZ+0.55)
	wb.graniteStone.AddBox(-doorW*0.58, doorW*0.58, plinthH*0.55, plinthH, doorZ-0.1, doorZ+0.32)
	wb.oakTimber.AddBox(-doorW*0.5, doorW*0.5, plinthH, plinthH+doorH, doorZ-0.16, doorZ+0.08)
	wb.ironBand.AddBox(-doorW*0.44, doorW*0.44, plinthH+doorH*0.28, plinthH+doorH*0.33, doorZ+0.06, doorZ+0.11)
	wb.ironBand.AddBox(-doorW*0.44, doorW*0.44, plinthH+doorH*0.72, plinthH+doorH*0.77, doorZ+0.06, doorZ+0.11)
	// Lantern windows on tower sides (+X, -X, +Z upper).
	wmilAddFramedLanternWindow(wb, rMasonryTop*0.92, plinthH+doorH*0.68, 0, 0.62, 0.86, 0.14, "+x")
	wmilAddFramedLanternWindow(wb, -rMasonryTop*0.92, plinthH+doorH*0.68, 0, 0.62, 0.86, 0.14, "-x")
	midR := 0.5 * (rMasonryTop + rTowerTop)
	wmilAddFramedLanternWindow(wb, 0, 0.5*(masonryTopY+towerTopY), midR*0.92, 0.58, 0.78, 0.14, "+z")
	wmilAddFramedLanternWindow(wb, 0, 0.5*(masonryTopY+towerTopY), -midR*0.92, 0.58, 0.78, 0.14, "-z")

	// 6. Heavy windshaft hub and 4 lattice canvas-sail blades on +Z.
	hubY := towerTopY + capH*0.34
	hubZ := rTowerTop*1.08 + 0.42
	wb.oakTimber.AddCylinderZ(0, hubY, rTowerTop*0.55, hubZ+0.26, 0.24, 0.20, 12)
	wb.ironBand.AddCylinderZ(0, hubY, hubZ-0.06, hubZ+0.30, 0.25, 0.22, 12)

	bladeLen := min(h*0.46, hubY-0.75)
	rollOffset := rng.RangeF(0.28, 0.58)
	for i := range 4 {
		ang := rollOffset + float64(i)*math.Pi*0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Perpendicular tangent vector in XY plane for sail width.
		tx, ty := -sa, ca
		// Main timber stock spar.
		pStart := [3]float64{0.18 * ca, hubY + 0.18*sa, hubZ + 0.08}
		pEnd := [3]float64{bladeLen * ca, hubY + bladeLen*sa, hubZ + 0.08}
		wb.oakTimber.AddBeam(pStart, pEnd, 0.13, 0.15)

		// Lattice outer edge rail and crossbars starting 22% out along the stock.
		sailStart := bladeLen * 0.22
		sailW := bladeLen * 0.21
		railStart := [3]float64{sailStart*ca + sailW*tx, hubY + sailStart*sa + sailW*ty, hubZ + 0.12}
		railEnd := [3]float64{bladeLen*ca + sailW*tx, hubY + bladeLen*sa + sailW*ty, hubZ + 0.12}
		wb.oakTimber.AddBeam(railStart, railEnd, 0.06, 0.06)
		// Mid longitudinal batten.
		midStart := [3]float64{sailStart*ca + sailW*0.5*tx, hubY + sailStart*sa + sailW*0.5*ty, hubZ + 0.11}
		midEnd := [3]float64{bladeLen*ca + sailW*0.5*tx, hubY + bladeLen*sa + sailW*0.5*ty, hubZ + 0.11}
		wb.oakTimber.AddBeam(midStart, midEnd, 0.045, 0.045)

		rungs := 7
		for r := range rungs + 1 {
			t := float64(r) / float64(rungs)
			dist := sailStart + (bladeLen-sailStart)*t
			a := [3]float64{dist * ca, hubY + dist*sa, hubZ + 0.10}
			c := [3]float64{dist*ca + sailW*tx, hubY + dist*sa + sailW*ty, hubZ + 0.12}
			wb.oakTimber.AddBeam(a, c, 0.045, 0.045)
		}

		// Cream sail canvas sheet stretched over the lattice frame.
		c0 := [3]float64{sailStart*ca + 0.04*tx, hubY + sailStart*sa + 0.04*ty, hubZ + 0.14}
		c1 := [3]float64{bladeLen*ca + 0.04*tx, hubY + bladeLen*sa + 0.04*ty, hubZ + 0.14}
		c2 := [3]float64{bladeLen*ca + (sailW-0.02)*tx, hubY + bladeLen*sa + (sailW-0.02)*ty, hubZ + 0.16}
		c3 := [3]float64{sailStart*ca + (sailW-0.02)*tx, hubY + sailStart*sa + (sailW-0.02)*ty, hubZ + 0.16}
		// Front and back faces for solid canvas sheet.
		c0b := [3]float64{c0[0], c0[1], c0[2] - 0.025}
		c1b := [3]float64{c1[0], c1[1], c1[2] - 0.025}
		c2b := [3]float64{c2[0], c2[1], c2[2] - 0.025}
		c3b := [3]float64{c3[0], c3[1], c3[2] - 0.025}
		wb.sailCanvas.AddQuad(c0, c1, c2, c3, [3]float64{0, 0, 1})
		wb.sailCanvas.AddQuad(c3b, c2b, c1b, c0b, [3]float64{0, 0, -1})
	}
}

// ============================================================================
// Preset 2: waterwheel-mill
// Timber-and-stone riverside millhouse with oversized spoked wooden overshot
// waterwheel and elevated wooden flume chute.
// ============================================================================

func wmilBuildWaterwheelMill(wb *wmilBuilders, w, d, h float64, rng *wmilRNG) {
	// Millhouse occupies the left/center portion; waterwheel + flume sit on the +X side.
	houseW := w * 0.64
	houseD := d * 0.86
	hx0 := -w * 0.50
	hx1 := hx0 + houseW
	hcx := 0.5 * (hx0 + hx1)
	hz0, hz1 := -houseD*0.5, houseD*0.5

	stoneH := h * 0.36
	eaveY := h * 0.64
	ridgeY := h

	// 1. Stone foundation & ground story.
	wb.graniteStone.AddBox(hx0-0.12, hx1+0.12, 0, 0.32, hz0-0.12, hz1+0.12)
	wb.masonry.AddBox(hx0, hx1, 0.32, stoneH, hz0, hz1)

	// 2. Timber-framed upper story with overhanging jetty beam and half-timber studs.
	wb.sailCanvas.AddBox(hx0-0.08, hx1+0.08, stoneH, eaveY, hz0-0.08, hz1+0.08)
	wb.oakTimber.AddBox(hx0-0.14, hx1+0.14, stoneH-0.08, stoneH+0.14, hz0-0.14, hz1+0.14)
	wb.oakTimber.AddBox(hx0-0.14, hx1+0.14, eaveY-0.12, eaveY+0.06, hz0-0.14, hz1+0.14)
	// Vertical timber posts & cross braces along front/back and sides.
	for _, zPos := range []float64{hz0 - 0.10, hz1 + 0.10} {
		for i := range 4 {
			px := hx0 - 0.08 + (houseW+0.16)*float64(i)/3.0
			wb.oakTimber.AddBox(px-0.07, px+0.07, stoneH, eaveY, zPos-0.06, zPos+0.06)
		}
		wb.oakTimber.AddBeam([3]float64{hx0, stoneH + 0.1, zPos}, [3]float64{hx0 + houseW*0.33, eaveY - 0.1, zPos}, 0.09, 0.09)
		wb.oakTimber.AddBeam([3]float64{hx1, stoneH + 0.1, zPos}, [3]float64{hx1 - houseW*0.33, eaveY - 0.1, zPos}, 0.09, 0.09)
	}

	// 3. Steep gabled cedar-shingle roof with timber gable trim & stone chimney.
	overhangX := 0.38
	overhangZ := 0.36
	gableProfile := [][2]float64{
		{hx0 - 0.08, eaveY},
		{hx1 + 0.08, eaveY},
		{hcx, ridgeY - 0.18},
	}
	wb.oakTimber.AddConvexPrismZ(gableProfile, hz0-0.08, hz1+0.08)

	roofThick := 0.16
	leftRoof := [][2]float64{
		{hx0 - overhangX, eaveY - 0.12},
		{hcx, ridgeY + roofThick},
		{hcx, ridgeY - 0.06},
		{hx0 - overhangX + 0.12, eaveY - 0.24},
	}
	rightRoof := [][2]float64{
		{hcx, ridgeY + roofThick},
		{hx1 + overhangX, eaveY - 0.12},
		{hx1 + overhangX - 0.12, eaveY - 0.24},
		{hcx, ridgeY - 0.06},
	}
	wb.cedarShingle.AddConvexPrismZ(leftRoof, hz0-overhangZ, hz1+overhangZ)
	wb.cedarShingle.AddConvexPrismZ(rightRoof, hz0-overhangZ, hz1+overhangZ)
	wb.oakTimber.AddBox(hcx-0.11, hcx+0.11, ridgeY+0.02, ridgeY+0.24, hz0-overhangZ-0.06, hz1+overhangZ+0.06)

	// Stone chimney on left slope.
	chimX := hx0 + houseW*0.24
	chimZ := hz0 + houseD*0.28
	wb.masonry.AddBox(chimX-0.34, chimX+0.34, eaveY, ridgeY+0.55, chimZ-0.34, chimZ+0.34)
	wb.graniteStone.AddBox(chimX-0.40, chimX+0.40, ridgeY+0.55, ridgeY+0.68, chimZ-0.40, chimZ+0.40)

	// Front oak door and warm lantern windows.
	wb.oakTimber.AddBox(hcx-0.55, hcx+0.55, 0.32, 2.08, hz1-0.06, hz1+0.12)
	wb.ironBand.AddBox(hcx-0.48, hcx+0.48, 0.78, 0.84, hz1+0.10, hz1+0.15)
	wb.ironBand.AddBox(hcx-0.48, hcx+0.48, 1.56, 1.62, hz1+0.10, hz1+0.15)
	wmilAddFramedLanternWindow(wb, hcx-houseW*0.28, stoneH+0.95, hz1+0.08, 0.72, 0.86, 0.14, "+z")
	wmilAddFramedLanternWindow(wb, hcx+houseW*0.28, stoneH+0.95, hz1+0.08, 0.72, 0.86, 0.14, "+z")
	wmilAddFramedLanternWindow(wb, hx0-0.08, stoneH+0.95, 0, 0.72, 0.86, 0.14, "-x")

	// 4. Oversized spoked wooden overshot waterwheel on the +X side.
	wheelR := min(stoneH*0.92, houseD*0.36)
	wheelW := min(1.05, w*0.16)
	wheelCX := hx1 + 0.24 + wheelW*0.5
	wheelCY := wheelR + 0.18
	wheelCZ := 0.0

	// Shallow stone millrace channel under the wheel resting flush at y=0.
	wb.graniteStone.AddBox(hx1+0.04, wheelCX+wheelW*0.5+0.36, 0, 0.22, hz0-0.24, hz1+0.24)
	wb.millWater.AddBox(hx1+0.14, wheelCX+wheelW*0.5+0.26, 0.18, 0.28, hz0-0.18, hz1+0.18)

	// Dual spoked wheel rims + heavy iron-banded central axle shaft into millhouse wall.
	rimThick := 0.14
	rimBandW := 0.14
	wb.oakTimber.AddCylinderX(wheelCY, wheelCZ, hx1-0.2, wheelCX+wheelW*0.5+0.32, 0.18, 0.18, 12)
	wb.ironBand.AddCylinderX(wheelCY, wheelCZ, wheelCX+wheelW*0.5+0.26, wheelCX+wheelW*0.5+0.38, 0.21, 0.21, 12)
	// Outer wheel axle support pier on +X.
	pierX := wheelCX + wheelW*0.5 + 0.28
	wb.graniteStone.AddBox(pierX-0.22, pierX+0.22, 0, wheelCY+0.26, wheelCZ-0.28, wheelCZ+0.28)

	for _, rx := range []float64{wheelCX - wheelW*0.5 + rimBandW*0.5, wheelCX + wheelW*0.5 - rimBandW*0.5} {
		wmilAddSpokedWheelX(wb, rx, wheelCY, wheelCZ, wheelR, rimBandW, rimThick, 12)
	}
	// Overshot wooden water buckets/paddles spanning between the two rims.
	buckets := 16
	phase := rng.RangeF(0, 0.25)
	for i := range buckets {
		ang := phase + 2.0*math.Pi*float64(i)/float64(buckets)
		cy := wheelCY + (wheelR-rimThick*0.65)*math.Cos(ang)
		cz := wheelCZ + (wheelR-rimThick*0.65)*math.Sin(ang)
		wb.oakTimber.AddBox(wheelCX-wheelW*0.48, wheelCX+wheelW*0.48, cy-0.06, cy+0.06, cz-0.12, cz+0.12)
	}

	// 5. Elevated timber overshot flume chute feeding water from -Z onto the top of the wheel.
	flumeY := wheelCY + wheelR + 0.16
	flumeZ0 := hz0 - 0.55
	flumeZ1 := wheelCZ + 0.18
	flumeHW := wheelW * 0.42
	wb.oakTimber.AddBox(wheelCX-flumeHW, wheelCX+flumeHW, flumeY, flumeY+0.08, flumeZ0, flumeZ1)
	wb.oakTimber.AddBox(wheelCX-flumeHW, wheelCX-flumeHW+0.07, flumeY+0.08, flumeY+0.38, flumeZ0, flumeZ1)
	wb.oakTimber.AddBox(wheelCX+flumeHW-0.07, wheelCX+flumeHW, flumeY+0.08, flumeY+0.38, flumeZ0, flumeZ1)
	wb.millWater.AddBox(wheelCX-flumeHW+0.07, wheelCX+flumeHW-0.07, flumeY+0.08, flumeY+0.28, flumeZ0+0.04, flumeZ1+0.06)
	// Trestle support posts holding up the elevated flume chute.
	for _, fz := range []float64{flumeZ0 + 0.18, 0.5 * (flumeZ0 + flumeZ1)} {
		wb.oakTimber.AddBeam([3]float64{wheelCX - flumeHW - 0.18, 0, fz}, [3]float64{wheelCX - flumeHW + 0.05, flumeY, fz}, 0.12, 0.12)
		wb.oakTimber.AddBeam([3]float64{wheelCX + flumeHW + 0.18, 0, fz}, [3]float64{wheelCX + flumeHW - 0.05, flumeY, fz}, 0.12, 0.12)
		wb.oakTimber.AddBox(wheelCX-flumeHW-0.12, wheelCX+flumeHW+0.12, flumeY-0.10, flumeY+0.02, fz-0.08, fz+0.08)
	}
	// Stacked burlap flour sacks beside front door.
	wmilAddBurlapSack(wb, hx1-0.55, 0.32, hz1+0.42, 0.24, 0.32, 0.20)
	wmilAddBurlapSack(wb, hx1-0.96, 0.32, hz1+0.38, 0.22, 0.28, 0.19)
}

// ============================================================================
// Preset 3: grain-silo
// Tall cylindrical timber-or-stone granary silo with conical shingled roof,
// iron tension bands, loading spout, and external timber ladder.
// ============================================================================

func wmilBuildGrainSilo(wb *wmilBuilders, w, d, h float64, rng *wmilRNG) {
	bodyR := min(w, d) * 0.42
	plinthH := h * 0.08
	eaveY := h * 0.72
	roofTopY := h * 0.94

	// 1. Circular granite foundation plinth.
	wb.graniteStone.AddCylinderY(0, 0, 0, plinthH, bodyR*1.08, bodyR*1.04, 16)

	// 2. Tall cylindrical granary shaft (masonry lower + timber stave upper).
	midY := plinthH + (eaveY-plinthH)*0.32
	wb.masonry.AddCylinderY(0, 0, plinthH, midY, bodyR, bodyR*0.99, 16)
	wb.oakTimber.AddCylinderY(0, 0, midY, eaveY, bodyR*0.99, bodyR*0.97, 16)

	// 3. Horizontal wrought-iron tension bands with bolted turnbuckle lugs.
	bands := 5
	for i := range bands {
		by := midY + (eaveY-midY-0.28)*float64(i)/float64(bands-1) + 0.12
		wb.ironBand.AddCylinderY(0, 0, by-0.04, by+0.04, bodyR*1.015, bodyR*1.015, 16)
		// Turnbuckle lug on +X.
		wb.ironBand.AddBox(bodyR*0.98, bodyR*1.12, by-0.06, by+0.06, -0.07, 0.07)
	}

	// 4. Conical cedar-shingled roof with overhanging eaves & vented finial cupola.
	wb.oakTimber.AddCylinderY(0, 0, eaveY-0.08, eaveY+0.08, bodyR*1.12, bodyR*1.12, 16)
	wb.cedarShingle.AddCylinderY(0, 0, eaveY+0.06, roofTopY, bodyR*1.16, bodyR*0.18, 16)
	// Cupola vent lantern at apex.
	cupR := bodyR * 0.22
	wb.oakTimber.AddCylinderY(0, 0, roofTopY-0.06, roofTopY+0.26, cupR, cupR, 8)
	wb.cedarShingle.AddCylinderY(0, 0, roofTopY+0.26, h, cupR*1.28, 0.03, 8)

	// 5. Angled gravity loading spout chute on +Z with iron support strut.
	spoutTopY := eaveY - 0.55
	spoutBotY := max(1.15, plinthH+0.95)
	spoutZ0 := bodyR * 0.85
	spoutZ1 := bodyR + 0.88 + rng.RangeF(-0.06, 0.06)
	wb.ironBand.AddBeam([3]float64{0, spoutTopY, spoutZ0}, [3]float64{0, spoutBotY, spoutZ1}, 0.26, 0.26)
	wb.ironBand.AddBeam([3]float64{0, spoutBotY - 0.45, bodyR * 0.94}, [3]float64{0, spoutBotY + 0.10, spoutZ1 - 0.12}, 0.08, 0.08)
	// Burlap sacks waiting under the spout.
	wmilAddBurlapSack(wb, -0.22, 0, spoutZ1, 0.24, 0.34, 0.22)
	wmilAddBurlapSack(wb, 0.26, 0, spoutZ1-0.08, 0.23, 0.31, 0.21)

	// 6. External wooden service ladder on -X side and ground access hatch on +X.
	ladX := -bodyR - 0.14
	wb.oakTimber.AddBox(ladX-0.04, ladX+0.04, 0, eaveY-0.12, -0.24, -0.17)
	wb.oakTimber.AddBox(ladX-0.04, ladX+0.04, 0, eaveY-0.12, 0.17, 0.24)
	rungs := max(8, int(math.Round((eaveY-0.3)/0.42)))
	for i := range rungs {
		ry := 0.30 + (eaveY-0.60)*float64(i)/float64(max(1, rungs-1))
		wb.oakTimber.AddBox(ladX-0.03, ladX+0.03, ry-0.025, ry+0.025, -0.20, 0.20)
	}
	// Warm lantern window above the loading spout.
	wmilAddFramedLanternWindow(wb, 0, eaveY-1.35, bodyR*0.98, 0.48, 0.62, 0.12, "+z")
}

// ============================================================================
// Preset 4: millstone-press
// Carved granite runner & bed millstones on heavy timber frame with grain
// hopper and flour chute.
// ============================================================================

func wmilBuildMillstonePress(wb *wmilBuilders, w, d, h float64, rng *wmilRNG) {
	frameW := w * 0.86
	frameD := d * 0.84
	hfW, hfD := frameW*0.5, frameD*0.5
	deckY := h * 0.36
	topBeamY := h * 0.88

	// 1. Heavy mortise-and-tenon oak timber trestle frame resting flush on Y=0.
	postS := 0.16
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (hfW - postS*0.5)
			pz := sz * (hfD - postS*0.5)
			wb.oakTimber.AddBox(px-postS*0.5, px+postS*0.5, 0, topBeamY, pz-postS*0.5, pz+postS*0.5)
		}
	}
	// Horizontal base tie beams, deck platform, and overhead gantry crossbeams.
	wb.oakTimber.AddBox(-hfW, hfW, 0.14, 0.28, -hfD+0.04, -hfD+0.18)
	wb.oakTimber.AddBox(-hfW, hfW, 0.14, 0.28, hfD-0.18, hfD-0.04)
	wb.oakTimber.AddBox(-hfW, hfW, deckY-0.14, deckY, -hfD, hfD)
	wb.oakTimber.AddBox(-hfW-0.10, hfW+0.10, topBeamY-0.16, topBeamY+0.04, -0.14, 0.14)
	for _, sx := range []float64{-1, 1} {
		px := sx * (hfW - postS*0.5)
		wb.oakTimber.AddBox(px-0.09, px+0.09, topBeamY-0.14, topBeamY, -hfD, hfD)
	}

	// 2. Carved granite bedstone & runner millstone with central eye and iron spindle.
	stoneR := min(frameW, frameD) * 0.38
	bedH := h * 0.14
	runnerH := h * 0.13
	wb.graniteStone.AddRingY(0, 0, deckY, deckY+bedH, stoneR*0.16, stoneR, 20)
	wb.graniteStone.AddRingY(0, 0, deckY+bedH+0.015, deckY+bedH+0.015+runnerH, stoneR*0.18, stoneR*0.97, 20)
	// Iron tension hoop around runner stone and central iron rynd/spindle shaft.
	wb.ironBand.AddRingY(0, 0, deckY+bedH+0.04, deckY+bedH+0.10, stoneR*0.96, stoneR*0.995, 20)
	wb.ironBand.AddCylinderY(0, 0, 0.18, topBeamY+0.16, 0.055, 0.055, 10)
	// Carved radial grinding grooves (raised ribs) on top of runner stone.
	for i := range 8 {
		ang := float64(i)*math.Pi*0.25 + rng.RangeF(-0.04, 0.04)
		c, s := math.Cos(ang), math.Sin(ang)
		a := [3]float64{stoneR * 0.24 * c, deckY + bedH + runnerH + 0.02, stoneR * 0.24 * s}
		bPt := [3]float64{stoneR * 0.90 * c, deckY + bedH + runnerH + 0.02, stoneR * 0.90 * s}
		wb.graniteStone.AddBeam(a, bPt, 0.04, 0.025)
	}

	// 3. Inverted pyramidal wooden grain hopper suspended above the millstone eye.
	hopBotY := deckY + bedH + runnerH + 0.16
	hopTopY := h
	wb.oakTimber.AddCylinderY(0, 0, hopBotY, hopTopY, 0.14, stoneR*0.58, 4)
	wb.ironBand.AddCylinderY(0, 0, hopTopY-0.06, hopTopY+0.02, stoneR*0.59, stoneR*0.59, 4)
	wb.goldenHay.AddCylinderY(0, 0, hopTopY-0.12, hopTopY-0.02, stoneR*0.48, stoneR*0.48, 4)

	// 4. Wooden flour discharge chute on +Z feeding into a burlap flour sack on the ground.
	chuteZ0 := stoneR * 0.82
	chuteZ1 := hfD + 0.42
	wb.oakTimber.AddBeam([3]float64{0, deckY + 0.04, chuteZ0}, [3]float64{0, deckY - 0.34, chuteZ1}, 0.28, 0.10)
	wmilAddBurlapSack(wb, 0, 0, chuteZ1+0.04, 0.25, 0.34, 0.22)
}

// ============================================================================
// Preset 5: flour-wagon
// Spoked-wheel wooden farm cart piled with tied burlap grain sacks.
// ============================================================================

func wmilBuildFlourWagon(wb *wmilBuilders, w, d, h float64, rng *wmilRNG) {
	wheelR := min(0.56, h*0.34)
	bedW := w * 0.72
	bedLen := d * 0.66
	bedZ0 := -d * 0.46
	bedZ1 := bedZ0 + bedLen
	bedY := wheelR + 0.10
	railH := min(0.46, h*0.28)

	// 1. Four spoked wooden wheels (two rear, two front) resting flush on Y=0.
	rearZ := bedZ0 + bedLen*0.24
	frontZ := bedZ1 - bedLen*0.22
	wheelX := bedW*0.5 + 0.12
	for _, wz := range []float64{rearZ, frontZ} {
		wmilAddSpokedWheelX(wb, -wheelX, wheelR, wz, wheelR, 0.11, 0.09, 10)
		wmilAddSpokedWheelX(wb, wheelX, wheelR, wz, wheelR, 0.11, 0.09, 10)
		// Heavy axle timber + iron axle caps.
		wb.oakTimber.AddBox(-wheelX-0.08, wheelX+0.08, wheelR-0.07, wheelR+0.07, wz-0.07, wz+0.07)
		wb.ironBand.AddCylinderX(wheelR, wz, -wheelX-0.14, -wheelX-0.06, 0.06, 0.06, 8)
		wb.ironBand.AddCylinderX(wheelR, wz, wheelX+0.06, wheelX+0.14, 0.06, 0.06, 8)
	}

	// 2. Chassis stringers, planked wagon bed, and slatted side rails.
	wb.oakTimber.AddBox(-bedW*0.5, bedW*0.5, bedY, bedY+0.10, bedZ0, bedZ1)
	bedTop := bedY + 0.10
	// Side vertical stakes and dual horizontal rail planks.
	for _, sx := range []float64{-1, 1} {
		rx := sx * (bedW*0.5 - 0.04)
		for i := range 5 {
			sz := bedZ0 + 0.08 + (bedLen-0.16)*float64(i)/4.0
			wb.oakTimber.AddBox(rx-0.04, rx+0.04, bedTop, bedTop+railH, sz-0.04, sz+0.04)
		}
		wb.oakTimber.AddBox(rx-0.035, rx+0.035, bedTop+railH*0.36, bedTop+railH*0.56, bedZ0, bedZ1)
		wb.oakTimber.AddBox(rx-0.035, rx+0.035, bedTop+railH*0.76, bedTop+railH*0.96, bedZ0, bedZ1)
	}
	// Front & back tailboards.
	wb.oakTimber.AddBox(-bedW*0.5, bedW*0.5, bedTop, bedTop+railH*0.90, bedZ0, bedZ0+0.07)
	wb.oakTimber.AddBox(-bedW*0.5, bedW*0.5, bedTop, bedTop+railH*0.76, bedZ1-0.07, bedZ1)

	// 3. Front horse-harness shafts extending along +Z with iron rings.
	shaftEndZ := d * 0.50
	for _, sx := range []float64{-1, 1} {
		sxPos := sx * (bedW * 0.36)
		wb.oakTimber.AddBeam([3]float64{sxPos, bedY + 0.04, bedZ1}, [3]float64{sxPos * 0.88, bedY + 0.18, shaftEndZ}, 0.08, 0.08)
		wb.ironBand.AddCylinderZ(sxPos*0.88, bedY+0.18, shaftEndZ-0.05, shaftEndZ+0.04, 0.055, 0.055, 8)
	}
	wb.oakTimber.AddBox(-bedW*0.38, bedW*0.38, bedY+0.02, bedY+0.10, bedZ1+0.18, bedZ1+0.26)

	// 4. Golden straw liner + generous pile of plump tied burlap flour sacks.
	wb.goldenHay.AddBox(-bedW*0.44, bedW*0.44, bedTop, bedTop+0.10, bedZ0+0.08, bedZ1-0.08)
	sackY0 := bedTop + 0.08
	midZ := 0.5 * (bedZ0 + bedZ1)
	bottomSacks := [][2]float64{
		{-bedW * 0.22, midZ - bedLen*0.26},
		{bedW * 0.22, midZ - bedLen*0.24},
		{-bedW * 0.21, midZ + 0.02},
		{bedW * 0.21, midZ + 0.04},
		{-bedW * 0.20, midZ + bedLen*0.26},
		{bedW * 0.20, midZ + bedLen*0.24},
	}
	for _, sc := range bottomSacks {
		jx := rng.RangeF(-0.03, 0.03)
		jz := rng.RangeF(-0.03, 0.03)
		wmilAddBurlapSack(wb, sc[0]+jx, sackY0, sc[1]+jz, 0.24, 0.28, 0.22)
	}
	// Second tier of sacks piled in the center.
	wmilAddBurlapSack(wb, rng.RangeF(-0.04, 0.04), sackY0+0.36, midZ-bedLen*0.14, 0.25, 0.27, 0.23)
	wmilAddBurlapSack(wb, rng.RangeF(-0.04, 0.04), sackY0+0.36, midZ+bedLen*0.14, 0.24, 0.26, 0.22)
	wmilAddBurlapSack(wb, 0, sackY0+0.64, midZ, 0.23, 0.25, 0.21)
}

// ============================================================================
// Preset 6: wooden-sluice
// Elevated timber water flume aqueduct supported on A-frame trestles with
// sluice gate wheel and flowing millstream water.
// ============================================================================

func wmilBuildWoodenSluice(wb *wmilBuilders, w, d, h float64, rng *wmilRNG) {
	hw := w * 0.5
	troughY := h * 0.58
	troughW := min(0.86, d*0.54)
	troughH := 0.44
	htW := troughW * 0.5
	wallT := 0.07

	// 1. Elevated timber aqueduct trough along X from -hw to +hw.
	wb.oakTimber.AddBox(-hw, hw, troughY, troughY+wallT, -htW, htW)
	wb.oakTimber.AddBox(-hw, hw, troughY+wallT, troughY+troughH, -htW, -htW+wallT)
	wb.oakTimber.AddBox(-hw, hw, troughY+wallT, troughY+troughH, htW-wallT, htW)
	// Flowing mill water inside the flume channel.
	wb.millWater.AddBox(-hw+0.04, hw-0.04, troughY+wallT, troughY+troughH*0.74, -htW+wallT, htW-wallT)

	// External timber rib collars and iron tie rods along the trough.
	bents := max(3, int(math.Round(w/1.8)))
	for i := range bents {
		bx := -hw + 0.45 + (w-0.90)*float64(i)/float64(max(1, bents-1))
		// A-frame trestle legs resting on granite padstones at Y=0.
		footZ := d * 0.46
		wb.graniteStone.AddBox(bx-0.18, bx+0.18, 0, 0.16, -footZ-0.16, -footZ+0.16)
		wb.graniteStone.AddBox(bx-0.18, bx+0.18, 0, 0.16, footZ-0.16, footZ+0.16)
		wb.oakTimber.AddBeam([3]float64{bx, 0.14, -footZ}, [3]float64{bx, troughY, -htW - 0.04}, 0.13, 0.13)
		wb.oakTimber.AddBeam([3]float64{bx, 0.14, footZ}, [3]float64{bx, troughY, htW + 0.04}, 0.13, 0.13)
		// Cross-beams and X-bracing between A-frame legs.
		wb.oakTimber.AddBox(bx-0.09, bx+0.09, troughY-0.12, troughY+0.02, -htW-0.22, htW+0.22)
		wb.oakTimber.AddBox(bx-0.07, bx+0.07, troughY*0.44, troughY*0.52, -footZ*0.72, footZ*0.72)
		wb.oakTimber.AddBeam([3]float64{bx, 0.24, -footZ * 0.90}, [3]float64{bx, troughY - 0.12, htW * 0.90}, 0.07, 0.07)
		wb.oakTimber.AddBeam([3]float64{bx, 0.24, footZ * 0.90}, [3]float64{bx, troughY - 0.12, -htW * 0.90}, 0.07, 0.07)
		// Iron strap bracket wrapping the trough at each bent.
		wb.ironBand.AddBox(bx-0.03, bx+0.03, troughY-0.02, troughY+troughH+0.04, -htW-0.02, -htW+0.02)
		wb.ironBand.AddBox(bx-0.03, bx+0.03, troughY-0.02, troughY+troughH+0.04, htW-0.02, htW+0.02)
	}

	// 2. Sluice gate tower frame + iron lift screw + spoked handwheel near center.
	gateX := rng.RangeF(-0.12, 0.12)
	gateTopY := h * 0.92
	for _, sz := range []float64{-htW - 0.06, htW + 0.06} {
		wb.oakTimber.AddBox(gateX-0.08, gateX+0.08, troughY-0.10, gateTopY, sz-0.08, sz+0.08)
	}
	wb.oakTimber.AddBox(gateX-0.10, gateX+0.10, gateTopY-0.12, gateTopY+0.04, -htW-0.18, htW+0.18)
	// Sliding timber sluice gate paddle inside the trough.
	wb.oakTimber.AddBox(gateX-0.04, gateX+0.04, troughY+wallT+0.06, troughY+troughH+0.26, -htW+wallT+0.01, htW-wallT-0.01)
	// Threaded iron lift rod and horizontal spoked control wheel above the gate header.
	wb.ironBand.AddCylinderY(gateX, 0, troughY+troughH+0.20, h, 0.035, 0.035, 8)
	wheelR := min(0.36, troughW*0.42)
	wheelY := gateTopY + 0.14
	wb.ironBand.AddRingY(gateX, 0, wheelY-0.03, wheelY+0.03, wheelR-0.05, wheelR, 16)
	for i := range 6 {
		ang := float64(i) * math.Pi / 3.0
		wb.ironBand.AddBeam(
			[3]float64{gateX, wheelY, 0},
			[3]float64{gateX + wheelR*math.Cos(ang), wheelY, wheelR * math.Sin(ang)},
			0.032, 0.032,
		)
	}
}

// ============================================================================
// Preset 7: hay-crane
// Cantilevered wooden barn hoist jib with pulley wheel, rope, and suspended
// hay bale.
// ============================================================================

func wmilBuildHayCrane(wb *wmilBuilders, w, d, h float64, rng *wmilRNG) {
	mastZ := -d * 0.28
	jibTipZ := d * 0.38
	jibY := h * 0.88

	// 1. Grounded granite footing plinth and timber cross-sill base.
	baseW := min(1.6, w*0.64)
	wb.graniteStone.AddBox(-baseW*0.5, baseW*0.5, 0, 0.22, mastZ-0.62, mastZ+0.62)
	wb.oakTimber.AddBox(-baseW*0.46, baseW*0.46, 0.22, 0.36, mastZ-0.14, mastZ+0.14)
	wb.oakTimber.AddBox(-0.14, 0.14, 0.22, 0.36, mastZ-0.56, mastZ+0.56)

	// 2. Heavy vertical oak mast with four diagonal foot braces.
	wb.oakTimber.AddBox(-0.14, 0.14, 0.22, h, mastZ-0.14, mastZ+0.14)
	wb.oakTimber.AddBeam([3]float64{-baseW * 0.42, 0.34, mastZ}, [3]float64{-0.12, 1.35, mastZ}, 0.11, 0.11)
	wb.oakTimber.AddBeam([3]float64{baseW * 0.42, 0.34, mastZ}, [3]float64{0.12, 1.35, mastZ}, 0.11, 0.11)
	wb.oakTimber.AddBeam([3]float64{0, 0.34, mastZ - 0.50}, [3]float64{0, 1.35, mastZ - 0.12}, 0.11, 0.11)
	wb.oakTimber.AddBeam([3]float64{0, 0.34, mastZ + 0.50}, [3]float64{0, 1.35, mastZ + 0.12}, 0.11, 0.11)

	// 3. Cantilevered horizontal jib boom with diagonal knee brace and iron collar straps.
	wb.oakTimber.AddBox(-0.11, 0.11, jibY-0.11, jibY+0.11, mastZ-0.24, jibTipZ+0.12)
	wb.oakTimber.AddBeam([3]float64{0, jibY - 1.35, mastZ + 0.12}, [3]float64{0, jibY - 0.08, jibTipZ - 0.42}, 0.12, 0.12)
	wb.ironBand.AddBox(-0.16, 0.16, jibY-0.14, jibY+0.14, mastZ-0.16, mastZ+0.16)
	wb.ironBand.AddBox(-0.13, 0.13, jibY-0.13, jibY+0.13, jibTipZ-0.12, jibTipZ+0.14)

	// 4. Hand windlass crank drum on the mast + grooved iron pulley wheel at the jib tip.
	winchY := 1.15
	wb.oakTimber.AddCylinderX(winchY, mastZ+0.24, -0.34, 0.34, 0.11, 0.11, 10)
	wb.ironBand.AddBox(0.32, 0.40, winchY-0.03, winchY+0.26, mastZ+0.21, mastZ+0.27)
	wb.oakTimber.AddCylinderX(winchY+0.24, mastZ+0.24, 0.36, 0.54, 0.035, 0.035, 8)

	pulleyY := jibY - 0.28
	pulleyR := 0.22
	wb.ironBand.AddBox(-0.12, -0.07, pulleyY-0.06, jibY, jibTipZ-0.06, jibTipZ+0.06)
	wb.ironBand.AddBox(0.07, 0.12, pulleyY-0.06, jibY, jibTipZ-0.06, jibTipZ+0.06)
	wb.ironBand.AddCylinderX(pulleyY, jibTipZ, -0.14, 0.14, 0.04, 0.04, 8)
	wb.oakTimber.AddCylinderX(pulleyY, jibTipZ, -0.06, 0.06, pulleyR, pulleyR, 14)
	wb.ironBand.AddRingX(pulleyY, jibTipZ, -0.065, 0.065, pulleyR-0.04, pulleyR+0.01, 14)

	// 5. Hoist rope running from windlass drum up to pulley and down to a suspended hay bale.
	baleH := 0.64
	baleW := 0.94
	baleD := 0.68
	baleBotY := max(0.55, h*0.24+rng.RangeF(-0.08, 0.08))
	baleTopY := baleBotY + baleH

	wb.burlapSack.AddBeam([3]float64{0, winchY + 0.08, mastZ + 0.24}, [3]float64{0, pulleyY + pulleyR*0.6, jibTipZ - 0.12}, 0.04, 0.04)
	wb.burlapSack.AddCylinderY(0, jibTipZ, baleTopY+0.12, pulleyY, 0.024, 0.024, 8)
	// Iron hoist hook and sling straps around the golden hay bale.
	wb.ironBand.AddCylinderY(0, jibTipZ, baleTopY, baleTopY+0.16, 0.05, 0.04, 8)
	wb.goldenHay.AddBox(-baleW*0.5, baleW*0.5, baleBotY, baleTopY, jibTipZ-baleD*0.5, jibTipZ+baleD*0.5)
	// Twine bindings wrapping the hay bale.
	for _, bx := range []float64{-baleW * 0.28, baleW * 0.28} {
		wb.burlapSack.AddBox(bx-0.025, bx+0.025, baleBotY-0.015, baleTopY+0.015, jibTipZ-baleD*0.51, jibTipZ+baleD*0.51)
		wb.burlapSack.AddBeam([3]float64{bx, baleTopY, jibTipZ}, [3]float64{0, baleTopY + 0.14, jibTipZ}, 0.03, 0.03)
	}
}

// ============================================================================
// Preset 8: mill-homestead
// Curated rural mill vignette combining dutch windmill, grain silo, flour
// wagon, millstone press, and wooden sluice on a grounded mill yard base.
// ============================================================================

func wmilMergeSub(dst, src *wmilBuilders, ox, oy, oz float64) {
	mergeOne := func(d, s *wmilMeshBuilder) {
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
	mergeOne(&dst.masonry, &src.masonry)
	mergeOne(&dst.oakTimber, &src.oakTimber)
	mergeOne(&dst.cedarShingle, &src.cedarShingle)
	mergeOne(&dst.sailCanvas, &src.sailCanvas)
	mergeOne(&dst.burlapSack, &src.burlapSack)
	mergeOne(&dst.ironBand, &src.ironBand)
	mergeOne(&dst.graniteStone, &src.graniteStone)
	mergeOne(&dst.lanternGlass, &src.lanternGlass)
	mergeOne(&dst.goldenHay, &src.goldenHay)
	mergeOne(&dst.millWater, &src.millWater)
}

func wmilBuildMillHomestead(wb *wmilBuilders, w, d, h float64, rng *wmilRNG) {
	hw, hd := w*0.5, d*0.5
	yardH := 0.18

	// Grounded stone-curbed rural mill yard slab resting flush on Y=0.
	wb.graniteStone.AddBox(-hw, hw, 0, yardH, -hd, hd)
	wb.burlapSack.AddBox(-hw+0.28, hw-0.28, yardH*0.6, yardH+0.03, -hd+0.28, hd-0.28)
	yardY := yardH + 0.03

	place := func(ox, oz float64, build func(sub *wmilBuilders)) {
		var sub wmilBuilders
		build(&sub)
		wmilMergeSub(wb, &sub, ox, yardY, oz)
	}

	// 1. Hero Dutch Windmill in the back-left quadrant.
	place(-hw*0.36, -hd*0.24, func(sub *wmilBuilders) {
		wmilBuildDutchWindmill(sub, min(5.0, w*0.36), min(5.0, d*0.40), max(8.2, h-yardY), rng)
	})

	// 2. Cylindrical Grain Silo in the back-right quadrant.
	place(hw*0.44, -hd*0.32, func(sub *wmilBuilders) {
		wmilBuildGrainSilo(sub, 3.2, 3.2, min(7.2, (h-yardY)*0.72), rng)
	})

	// 3. Elevated Wooden Sluice running along the right-central edge.
	place(hw*0.30, hd*0.18, func(sub *wmilBuilders) {
		wmilBuildWoodenSluice(sub, min(5.2, w*0.38), 1.6, 2.75, rng)
	})

	// 4. Flour Wagon parked in the front-left courtyard.
	place(-hw*0.42, hd*0.38, func(sub *wmilBuilders) {
		wmilBuildFlourWagon(sub, 1.9, 3.1, 1.65, rng)
	})

	// 5. Millstone Press station in the front-center courtyard.
	place(-hw*0.02, hd*0.36, func(sub *wmilBuilders) {
		wmilBuildMillstonePress(sub, 2.1, 1.95, 2.15, rng)
	})

	// 6. Low timber split-rail perimeter posts framing the back edge of the mill yard.
	for i := range 6 {
		px := -hw + 0.6 + (w-1.2)*float64(i)/5.0
		wb.oakTimber.AddBox(px-0.06, px+0.06, yardY, yardY+0.92, -hd+0.24, -hd+0.36)
	}
	wb.oakTimber.AddBox(-hw+0.6, hw-0.6, yardY+0.68, yardY+0.78, -hd+0.27, -hd+0.33)
	wb.oakTimber.AddBox(-hw+0.6, hw-0.6, yardY+0.34, yardY+0.44, -hd+0.27, -hd+0.33)
}
