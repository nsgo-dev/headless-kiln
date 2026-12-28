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

// Supported procedural museum, art gallery, and exhibition hall prop presets for BuildMuseum.
const (
	MuseumTypePedestalCase    = "pedestal-case"
	MuseumTypeFramedPainting  = "framed-painting"
	MuseumTypeVelvetStanchion = "velvet-stanchion"
	MuseumTypeFossilSkeleton  = "fossil-skeleton"
	MuseumTypeMarbleBust      = "marble-bust"
	MuseumTypeInfoPlaque      = "info-plaque"
	MuseumTypeGalleryBench    = "gallery-bench"
	MuseumTypeExhibitionHall  = "exhibition-hall"
)

// Supported architectural and curatorial styles for BuildMuseum.
const (
	MuseumStyleClassicalMarble = "classical-marble"
	MuseumStyleModernMinimal   = "modern-minimal"
	MuseumStyleEgyptianGold    = "egyptian-gold"
	MuseumStyleNocturneHeist   = "nocturne-heist"
)

// Default parameters for procedural museum and exhibition hall prop generation.
const (
	DefaultMuseumType  = MuseumTypePedestalCase
	DefaultMuseumStyle = MuseumStyleClassicalMarble
	DefaultMuseumSeed  = int64(1)
)

// MuseumTypes returns all 8 supported museum prop preset names in canonical order.
func MuseumTypes() []string {
	return []string{
		MuseumTypePedestalCase,
		MuseumTypeFramedPainting,
		MuseumTypeVelvetStanchion,
		MuseumTypeFossilSkeleton,
		MuseumTypeMarbleBust,
		MuseumTypeInfoPlaque,
		MuseumTypeGalleryBench,
		MuseumTypeExhibitionHall,
	}
}

// MuseumStyles returns all 4 supported museum material and lighting style names in canonical order.
func MuseumStyles() []string {
	return []string{
		MuseumStyleClassicalMarble,
		MuseumStyleModernMinimal,
		MuseumStyleEgyptianGold,
		MuseumStyleNocturneHeist,
	}
}

// MuseumOptions configures procedural museum, art gallery, and exhibition hall prop generation.
// Generated assets are ground-aligned with their bottom resting flush on Y = 0 and front facing +Z.
type MuseumOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// MuseumReport summarizes a generated procedural museum or exhibition hall asset.
type MuseumReport struct {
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

type musmMatDef struct {
	Color     math3d.Vec4 `json:"-" yaml:"-" xml:"-"`
	Roughness float32     `json:"-" yaml:"-" xml:"-"`
	Metallic  float32     `json:"-" yaml:"-" xml:"-"`
	Emissive  math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
}

type musmPalette struct {
	veinedMarble   musmMatDef
	alabasterStone musmMatDef
	polishedBrass  musmMatDef
	crimsonVelvet  musmMatDef
	displayGlass   musmMatDef
	fossilBone     musmMatDef
	darkWalnut     musmMatDef
	tuftedLeather  musmMatDef
	steelArmature  musmMatDef
	canvasArt      musmMatDef
	pigmentAccent  musmMatDef
	plaqueFace     musmMatDef
	galleryLight   musmMatDef
	alarmLaser     musmMatDef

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

type musmDims struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

type musmResolvedOptions struct {
	preset  string
	style   string
	defDims musmDims
	width   float64
	depth   float64
	height  float64
	seed    int64
	palette musmPalette
}

func musmDefaultDims(preset string) (musmDims, bool) {
	switch preset {
	case MuseumTypePedestalCase:
		return musmDims{Width: 0.90, Depth: 0.90, Height: 2.05}, true
	case MuseumTypeFramedPainting:
		return musmDims{Width: 1.40, Depth: 0.46, Height: 1.88}, true
	case MuseumTypeVelvetStanchion:
		return musmDims{Width: 1.90, Depth: 0.42, Height: 1.02}, true
	case MuseumTypeFossilSkeleton:
		return musmDims{Width: 2.60, Depth: 1.10, Height: 1.95}, true
	case MuseumTypeMarbleBust:
		return musmDims{Width: 0.68, Depth: 0.68, Height: 1.72}, true
	case MuseumTypeInfoPlaque:
		return musmDims{Width: 0.68, Depth: 0.56, Height: 1.18}, true
	case MuseumTypeGalleryBench:
		return musmDims{Width: 1.95, Depth: 0.78, Height: 0.52}, true
	case MuseumTypeExhibitionHall:
		return musmDims{Width: 6.40, Depth: 5.40, Height: 3.25}, true
	default:
		return musmDims{}, false
	}
}

func musmHexColor(hex string) math3d.Vec4 {
	return musmHexColorAlpha(hex, 1.0)
}

func musmHexColorAlpha(hex string, alpha float32) math3d.Vec4 {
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

func musmHexEmissive(hex string, strength float32) math3d.Vec3 {
	c := musmHexColor(hex)
	return math3d.Vec3{X: c.X * strength, Y: c.Y * strength, Z: c.Z * strength}
}

func musmResolvePalette(style string) (musmPalette, bool) {
	switch style {
	case MuseumStyleClassicalMarble:
		return musmPalette{
			veinedMarble:   musmMatDef{Color: musmHexColor("#e4dfd5"), Roughness: 0.34, Metallic: 0.02},
			alabasterStone: musmMatDef{Color: musmHexColor("#f2ece0"), Roughness: 0.42, Metallic: 0.0},
			polishedBrass:  musmMatDef{Color: musmHexColor("#d6ad4e"), Roughness: 0.22, Metallic: 0.94},
			crimsonVelvet:  musmMatDef{Color: musmHexColor("#7a1524"), Roughness: 0.92, Metallic: 0.0},
			displayGlass:   musmMatDef{Color: musmHexColorAlpha("#dceef2", 0.28), Roughness: 0.06, Metallic: 0.08},
			fossilBone:     musmMatDef{Color: musmHexColor("#cfc1a4"), Roughness: 0.78, Metallic: 0.0},
			darkWalnut:     musmMatDef{Color: musmHexColor("#3e2618"), Roughness: 0.56, Metallic: 0.02},
			tuftedLeather:  musmMatDef{Color: musmHexColor("#5c2e1c"), Roughness: 0.46, Metallic: 0.02},
			steelArmature:  musmMatDef{Color: musmHexColor("#2f3339"), Roughness: 0.34, Metallic: 0.88},
			canvasArt:      musmMatDef{Color: musmHexColor("#ede5d4"), Roughness: 0.86, Metallic: 0.0},
			pigmentAccent:  musmMatDef{Color: musmHexColor("#2a4d6e"), Roughness: 0.72, Metallic: 0.02},
			plaqueFace:     musmMatDef{Color: musmHexColor("#1e2024"), Roughness: 0.52, Metallic: 0.08},
			galleryLight:   musmMatDef{Color: musmHexColor("#fff4da"), Roughness: 0.18, Metallic: 0.0, Emissive: musmHexEmissive("#ffebc0", 3.2)},
			alarmLaser:     musmMatDef{Color: musmHexColor("#d6ad4e"), Roughness: 0.24, Metallic: 0.90},
			skyZenith:      "#2e3238",
			skyHorizon:     "#6a645a",
			skyGround:      "#2c2824",
			ambientHex:     "#fff5e6",
			fogHex:         "#504a42",
			keyHex:         "#fff0d8",
			rimHex:         "#b8cde0",
			pointHex:       "#ffe2b0",
			ambInt:         0.52,
			iblInt:         0.62,
			keyInt:         2.25,
			rimInt:         0.72,
			pointInt:       2.10,
			exposure:       1.08,
			fogDensity:     0.006,
		}, true
	case MuseumStyleModernMinimal:
		return musmPalette{
			veinedMarble:   musmMatDef{Color: musmHexColor("#cfd3d8"), Roughness: 0.44, Metallic: 0.02},
			alabasterStone: musmMatDef{Color: musmHexColor("#f4f5f7"), Roughness: 0.48, Metallic: 0.0},
			polishedBrass:  musmMatDef{Color: musmHexColor("#c4b89e"), Roughness: 0.26, Metallic: 0.90},
			crimsonVelvet:  musmMatDef{Color: musmHexColor("#2a2c32"), Roughness: 0.90, Metallic: 0.0},
			displayGlass:   musmMatDef{Color: musmHexColorAlpha("#e4f0f4", 0.24), Roughness: 0.04, Metallic: 0.10},
			fossilBone:     musmMatDef{Color: musmHexColor("#ddd5c6"), Roughness: 0.74, Metallic: 0.0},
			darkWalnut:     musmMatDef{Color: musmHexColor("#242428"), Roughness: 0.50, Metallic: 0.04},
			tuftedLeather:  musmMatDef{Color: musmHexColor("#202226"), Roughness: 0.42, Metallic: 0.04},
			steelArmature:  musmMatDef{Color: musmHexColor("#8e949c"), Roughness: 0.26, Metallic: 0.94},
			canvasArt:      musmMatDef{Color: musmHexColor("#f6f6f4"), Roughness: 0.84, Metallic: 0.0},
			pigmentAccent:  musmHexColorMat("#c8422e", 0.68, 0.02),
			plaqueFace:     musmMatDef{Color: musmHexColor("#e8eaec"), Roughness: 0.46, Metallic: 0.04},
			galleryLight:   musmMatDef{Color: musmHexColor("#f8fbff"), Roughness: 0.16, Metallic: 0.0, Emissive: musmHexEmissive("#edf4ff", 3.4)},
			alarmLaser:     musmMatDef{Color: musmHexColor("#8e949c"), Roughness: 0.28, Metallic: 0.90},
			skyZenith:      "#3c424a",
			skyHorizon:     "#828890",
			skyGround:      "#303338",
			ambientHex:     "#f4f6fa",
			fogHex:         "#626870",
			keyHex:         "#ffffff",
			rimHex:         "#c6d6e8",
			pointHex:       "#f0f4ff",
			ambInt:         0.58,
			iblInt:         0.68,
			keyInt:         2.35,
			rimInt:         0.80,
			pointInt:       2.00,
			exposure:       1.10,
			fogDensity:     0.005,
		}, true
	case MuseumStyleEgyptianGold:
		return musmPalette{
			veinedMarble:   musmMatDef{Color: musmHexColor("#c9ad7c"), Roughness: 0.62, Metallic: 0.02},
			alabasterStone: musmMatDef{Color: musmHexColor("#e2cda0"), Roughness: 0.54, Metallic: 0.0},
			polishedBrass:  musmMatDef{Color: musmHexColor("#ebb83a"), Roughness: 0.18, Metallic: 0.96},
			crimsonVelvet:  musmMatDef{Color: musmHexColor("#1e3866"), Roughness: 0.88, Metallic: 0.02},
			displayGlass:   musmMatDef{Color: musmHexColorAlpha("#e6e2cc", 0.28), Roughness: 0.06, Metallic: 0.08},
			fossilBone:     musmMatDef{Color: musmHexColor("#bfa67a"), Roughness: 0.82, Metallic: 0.0},
			darkWalnut:     musmMatDef{Color: musmHexColor("#2c1c12"), Roughness: 0.58, Metallic: 0.02},
			tuftedLeather:  musmMatDef{Color: musmHexColor("#7a3a1e"), Roughness: 0.50, Metallic: 0.02},
			steelArmature:  musmMatDef{Color: musmHexColor("#3a3228"), Roughness: 0.36, Metallic: 0.86},
			canvasArt:      musmMatDef{Color: musmHexColor("#dfc896"), Roughness: 0.84, Metallic: 0.0},
			pigmentAccent:  musmMatDef{Color: musmHexColor("#1f5a6e"), Roughness: 0.64, Metallic: 0.06},
			plaqueFace:     musmMatDef{Color: musmHexColor("#221b14"), Roughness: 0.50, Metallic: 0.08},
			galleryLight:   musmMatDef{Color: musmHexColor("#ffe8b0"), Roughness: 0.20, Metallic: 0.0, Emissive: musmHexEmissive("#ffd478", 3.6)},
			alarmLaser:     musmMatDef{Color: musmHexColor("#ebb83a"), Roughness: 0.20, Metallic: 0.94},
			skyZenith:      "#241c14",
			skyHorizon:     "#685034",
			skyGround:      "#261c12",
			ambientHex:     "#ffebd0",
			fogHex:         "#4a3824",
			keyHex:         "#ffe0a8",
			rimHex:         "#7ca4c4",
			pointHex:       "#ffbe58",
			ambInt:         0.48,
			iblInt:         0.56,
			keyInt:         2.30,
			rimInt:         0.68,
			pointInt:       2.40,
			exposure:       1.06,
			fogDensity:     0.008,
		}, true
	case MuseumStyleNocturneHeist:
		return musmPalette{
			veinedMarble:   musmMatDef{Color: musmHexColor("#262b36"), Roughness: 0.28, Metallic: 0.06},
			alabasterStone: musmMatDef{Color: musmHexColor("#c4ccd8"), Roughness: 0.38, Metallic: 0.02},
			polishedBrass:  musmMatDef{Color: musmHexColor("#b89242"), Roughness: 0.24, Metallic: 0.94},
			crimsonVelvet:  musmMatDef{Color: musmHexColor("#520e1c"), Roughness: 0.90, Metallic: 0.0},
			displayGlass:   musmMatDef{Color: musmHexColorAlpha("#8eb8cc", 0.30), Roughness: 0.05, Metallic: 0.14},
			fossilBone:     musmMatDef{Color: musmHexColor("#a8a296"), Roughness: 0.76, Metallic: 0.0},
			darkWalnut:     musmMatDef{Color: musmHexColor("#1a1518"), Roughness: 0.48, Metallic: 0.04},
			tuftedLeather:  musmMatDef{Color: musmHexColor("#2b141a"), Roughness: 0.44, Metallic: 0.04},
			steelArmature:  musmMatDef{Color: musmHexColor("#1c2028"), Roughness: 0.30, Metallic: 0.92},
			canvasArt:      musmMatDef{Color: musmHexColor("#b8bcc4"), Roughness: 0.82, Metallic: 0.0},
			pigmentAccent:  musmMatDef{Color: musmHexColor("#223456"), Roughness: 0.66, Metallic: 0.04},
			plaqueFace:     musmMatDef{Color: musmHexColor("#12151c"), Roughness: 0.46, Metallic: 0.12},
			galleryLight:   musmMatDef{Color: musmHexColor("#b8dcff"), Roughness: 0.16, Metallic: 0.0, Emissive: musmHexEmissive("#7ec4ff", 3.8)},
			alarmLaser:     musmMatDef{Color: musmHexColor("#ff1e38"), Roughness: 0.12, Metallic: 0.0, Emissive: musmHexEmissive("#ff122c", 6.2)},
			skyZenith:      "#080c16",
			skyHorizon:     "#162034",
			skyGround:      "#0a0c12",
			ambientHex:     "#7aa0cc",
			fogHex:         "#101828",
			keyHex:         "#9ec4ee",
			rimHex:         "#ff4258",
			pointHex:       "#ff2a44",
			ambInt:         0.30,
			iblInt:         0.40,
			keyInt:         1.65,
			rimInt:         0.95,
			pointInt:       2.60,
			exposure:       1.04,
			fogDensity:     0.014,
		}, true
	default:
		return musmPalette{}, false
	}
}

func musmHexColorMat(hex string, roughness, metallic float32) musmMatDef {
	return musmMatDef{Color: musmHexColor(hex), Roughness: roughness, Metallic: metallic}
}

func musmIsPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func musmResolveOptions(opts MuseumOptions) (musmResolvedOptions, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultMuseumType
	}
	defDims, ok := musmDefaultDims(preset)
	if !ok {
		return musmResolvedOptions{}, fmt.Errorf("scene: unsupported museum type %q (want one of: %s)", opts.Type, strings.Join(MuseumTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultMuseumStyle
	}
	pal, ok := musmResolvePalette(style)
	if !ok {
		return musmResolvedOptions{}, fmt.Errorf("scene: unsupported museum style %q (want one of: %s)", opts.Style, strings.Join(MuseumStyles(), ", "))
	}

	w := opts.Width
	if w == 0 {
		w = defDims.Width
	} else if !musmIsPositiveFinite(w) {
		return musmResolvedOptions{}, fmt.Errorf("scene: museum width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defDims.Depth
	} else if !musmIsPositiveFinite(d) {
		return musmResolvedOptions{}, fmt.Errorf("scene: museum depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defDims.Height
	} else if !musmIsPositiveFinite(h) {
		return musmResolvedOptions{}, fmt.Errorf("scene: museum height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultMuseumSeed
	}

	return musmResolvedOptions{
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

// musmRNG is a deterministic xorshift64* PRNG for subtle curatorial placement variations.
type musmRNG struct {
	state uint64
}

func musmNewRNG(seed int64) *musmRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x51a7e0f9c0ffee42
	}
	return &musmRNG{state: s}
}

func (r *musmRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *musmRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *musmRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

// musmMeshBuilder accumulates indexed triangle geometry with clean world-scale UVs and outward unit normals.
type musmMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func musmNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func musmCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func musmSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func musmAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func musmScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func musmClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func musmTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *musmMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *musmMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := musmNormalize3(n)
	i0 := b.AddVertex(p0, nn, musmTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, musmTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, musmTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *musmMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := musmNormalize3(n)
	i0 := b.AddVertex(p0, nn, musmTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, musmTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, musmTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, musmTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

func (b *musmMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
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

func (b *musmMeshBuilder) AddOrientedBox(center, size [3]float64, pitch, yaw, roll float64) {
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

func (b *musmMeshBuilder) AddTaperedBox(cx, cz, y0, y1, sx0, sz0, sx1, sz1 float64) {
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
	b.AddQuad(b01, b11, t11, t01, musmCross3(musmSub3(b11, b01), musmSub3(t01, b01)))
	b.AddQuad(b10, b00, t00, t10, musmCross3(musmSub3(b00, b10), musmSub3(t10, b10)))
	b.AddQuad(b11, b10, t10, t11, musmCross3(musmSub3(b10, b11), musmSub3(t11, b11)))
	b.AddQuad(b00, b01, t01, t00, musmCross3(musmSub3(b01, b00), musmSub3(t00, b00)))
}

func (b *musmMeshBuilder) AddCylinderY(cx, cz, y0, y1, rBot, rTop float64, segs int) {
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

func (b *musmMeshBuilder) addOvalCylinderY(cx, cz, y0, y1, rx, rz float64, segs int) {
	if y1 <= y0+1e-7 || rx <= 1e-7 || rz <= 1e-7 || segs < 4 {
		return
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(am), math.Sin(am)

		pb0 := [3]float64{cx + rx*c0, y0, cz + rz*s0}
		pb1 := [3]float64{cx + rx*c1, y0, cz + rz*s1}
		pt0 := [3]float64{cx + rx*c0, y1, cz + rz*s0}
		pt1 := [3]float64{cx + rx*c1, y1, cz + rz*s1}

		nSide := musmNormalize3([3]float64{cm / rx, 0, sm / rz})
		b.AddQuad(pb1, pb0, pt0, pt1, nSide)
		b.AddTri([3]float64{cx, y0, cz}, pb0, pb1, [3]float64{0, -1, 0})
		b.AddTri([3]float64{cx, y1, cz}, pt1, pt0, [3]float64{0, 1, 0})
	}
}

func (b *musmMeshBuilder) AddStrut(p0, p1 [3]float64, r float64, segs int) {
	b.AddFrustum(p0, p1, r, r, segs)
}

func (b *musmMeshBuilder) AddFrustum(p0, p1 [3]float64, r0, r1 float64, segs int) {
	if (r0 <= 1e-7 && r1 <= 1e-7) || segs < 3 {
		return
	}
	axis := musmSub3(p1, p0)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length <= 1e-7 {
		return
	}
	dir := musmScale3(axis, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := musmNormalize3(musmCross3(up, dir))
	v := musmNormalize3(musmCross3(dir, u))

	dr := r0 - r1
	slopeLen := math.Hypot(length, dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)

		dir0 := musmAdd3(musmScale3(u, math.Cos(a0)), musmScale3(v, math.Sin(a0)))
		dir1 := musmAdd3(musmScale3(u, math.Cos(a1)), musmScale3(v, math.Sin(a1)))
		dirM := musmAdd3(musmScale3(u, math.Cos(am)), musmScale3(v, math.Sin(am)))

		q0 := musmAdd3(p0, musmScale3(dir0, r0))
		q1 := musmAdd3(p0, musmScale3(dir1, r0))
		t0 := musmAdd3(p1, musmScale3(dir0, r1))
		t1 := musmAdd3(p1, musmScale3(dir1, r1))

		nSide := musmNormalize3(musmAdd3(musmScale3(dirM, nRadial), musmScale3(dir, nAxial)))
		if r1 <= 1e-6 {
			b.AddTri(q0, q1, p1, nSide)
		} else if r0 <= 1e-6 {
			b.AddTri(p0, t1, t0, nSide)
		} else {
			b.AddQuad(q0, q1, t1, t0, nSide)
		}
		if r0 > 1e-6 {
			b.AddTri(p0, q1, q0, musmScale3(dir, -1))
		}
		if r1 > 1e-6 {
			b.AddTri(p1, t0, t1, dir)
		}
	}
}

func (b *musmMeshBuilder) AddEllipsoid(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 || rings < 2 || segs < 3 {
		return
	}
	pt := func(phi, theta float64) ([3]float64, [3]float64) {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		p := [3]float64{cx + rx*sp*ct, cy + ry*cp, cz + rz*sp*st}
		n := musmNormalize3([3]float64{(sp * ct) / rx, cp / ry, (sp * st) / rz})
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
				i0 := b.AddVertex(v00, n00, musmTriplanarUV(v00, n00))
				i1 := b.AddVertex(v11, n11, musmTriplanarUV(v11, n11))
				i2 := b.AddVertex(v10, n10, musmTriplanarUV(v10, n10))
				b.Idx = append(b.Idx, i0, i1, i2)
			} else if r == rings-1 {
				i0 := b.AddVertex(v00, n00, musmTriplanarUV(v00, n00))
				i1 := b.AddVertex(v01, n01, musmTriplanarUV(v01, n01))
				i2 := b.AddVertex(v10, n10, musmTriplanarUV(v10, n10))
				b.Idx = append(b.Idx, i0, i1, i2)
			} else {
				i0 := b.AddVertex(v00, n00, musmTriplanarUV(v00, n00))
				i1 := b.AddVertex(v01, n01, musmTriplanarUV(v01, n01))
				i2 := b.AddVertex(v11, n11, musmTriplanarUV(v11, n11))
				i3 := b.AddVertex(v10, n10, musmTriplanarUV(v10, n10))
				b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
			}
		}
	}
}

func (b *musmMeshBuilder) AddTorusY(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-7 || minorR <= 1e-7 || majorSegs < 4 || minorSegs < 3 {
		return
	}
	pt := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		p := [3]float64{cx + r*cu, cy + minorR*sv, cz + r*su}
		n := musmNormalize3([3]float64{cv * cu, sv, cv * su})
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
			i0 := b.AddVertex(p00, n00, musmTriplanarUV(p00, n00))
			i1 := b.AddVertex(p01, n01, musmTriplanarUV(p01, n01))
			i2 := b.AddVertex(p11, n11, musmTriplanarUV(p11, n11))
			i3 := b.AddVertex(p10, n10, musmTriplanarUV(p10, n10))
			b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
		}
	}
}

// addLatheY emits a revolved profile around the vertical axis at (cx, cz).
// profile is a slice of [2]float64{y, radius} ordered from bottom to top.
func (b *musmMeshBuilder) AddLatheY(cx, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for k := 0; k < len(profile)-1; k++ {
		y0, r0 := profile[k][0], profile[k][1]
		y1, r1 := profile[k+1][0], profile[k+1][1]
		if math.Abs(y1-y0) <= 1e-7 && math.Abs(r1-r0) <= 1e-7 {
			continue
		}
		dy := y1 - y0
		dr := r0 - r1
		slopeLen := math.Hypot(dy, dr)
		if slopeLen <= 1e-7 {
			continue
		}
		ny := dr / slopeLen
		nr := dy / slopeLen
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			am := 0.5 * (a0 + a1)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			cm, sm := math.Cos(am), math.Sin(am)

			pb0 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
			pb1 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
			pt0 := [3]float64{cx + r1*c0, y1, cz + r1*s0}
			pt1 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
			nSide := musmNormalize3([3]float64{nr * cm, ny, nr * sm})

			if r1 <= 1e-6 && r0 > 1e-6 {
				b.AddTri(pb1, pb0, [3]float64{cx, y1, cz}, nSide)
			} else if r0 <= 1e-6 && r1 > 1e-6 {
				b.AddTri([3]float64{cx, y0, cz}, pt0, pt1, nSide)
			} else if r0 > 1e-6 && r1 > 1e-6 {
				b.AddQuad(pb1, pb0, pt0, pt1, nSide)
			}
		}
	}
	// Close bottom and top caps if open.
	if profile[0][1] > 1e-6 {
		y0, r0 := profile[0][0], profile[0][1]
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			pb0 := [3]float64{cx + r0*math.Cos(a0), y0, cz + r0*math.Sin(a0)}
			pb1 := [3]float64{cx + r0*math.Cos(a1), y0, cz + r0*math.Sin(a1)}
			b.AddTri([3]float64{cx, y0, cz}, pb0, pb1, [3]float64{0, -1, 0})
		}
	}
	last := profile[len(profile)-1]
	if last[1] > 1e-6 {
		y1, r1 := last[0], last[1]
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			pt0 := [3]float64{cx + r1*math.Cos(a0), y1, cz + r1*math.Sin(a0)}
			pt1 := [3]float64{cx + r1*math.Cos(a1), y1, cz + r1*math.Sin(a1)}
			b.AddTri([3]float64{cx, y1, cz}, pt1, pt0, [3]float64{0, 1, 0})
		}
	}
}

// addPolylineTube emits a chain of frustum segments along pts with per-point radii.
func (b *musmMeshBuilder) AddPolylineTube(pts [][3]float64, radii []float64, segs int) {
	if len(pts) < 2 || len(radii) != len(pts) {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		b.AddFrustum(pts[i], pts[i+1], radii[i], radii[i+1], segs)
	}
}

func (b *musmMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	if len(b.Pos) == 0 {
		return
	}
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		p := b.Pos[i]
		b.Pos[i] = math3d.Vec3{
			X: float32(float64(p.X) * sx),
			Y: float32(float64(p.Y)*sy + dy),
			Z: float32(float64(p.Z) * sz),
		}
		n := b.Nrm[i]
		nn := musmNormalize3([3]float64{float64(n.X) * invX, float64(n.Y) * invY, float64(n.Z) * invZ})
		b.Nrm[i] = math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])}
	}
}

func (b *musmMeshBuilder) mergeTransform(src *musmMeshBuilder, ox, oy, oz, yawRad float64) {
	if len(src.Pos) == 0 {
		return
	}
	base := uint32(len(b.Pos))
	c, s := math.Cos(yawRad), math.Sin(yawRad)
	for i, p := range src.Pos {
		px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
		rx := px*c + pz*s + ox
		ry := py + oy
		rz := -px*s + pz*c + oz
		b.Pos = append(b.Pos, math3d.Vec3{X: float32(rx), Y: float32(ry), Z: float32(rz)})

		n := src.Nrm[i]
		nx, ny, nz := float64(n.X), float64(n.Y), float64(n.Z)
		nn := musmNormalize3([3]float64{nx*c + nz*s, ny, -nx*s + nz*c})
		b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

type musmBuilderSet struct {
	veinedMarble   musmMeshBuilder
	alabasterStone musmMeshBuilder
	polishedBrass  musmMeshBuilder
	crimsonVelvet  musmMeshBuilder
	displayGlass   musmMeshBuilder
	fossilBone     musmMeshBuilder
	darkWalnut     musmMeshBuilder
	tuftedLeather  musmMeshBuilder
	steelArmature  musmMeshBuilder
	canvasArt      musmMeshBuilder
	pigmentAccent  musmMeshBuilder
	plaqueFace     musmMeshBuilder
	galleryLight   musmMeshBuilder
	alarmLaser     musmMeshBuilder
}

func musmAllBuilders(bs *musmBuilderSet) []*musmMeshBuilder {
	return []*musmMeshBuilder{
		&bs.veinedMarble,
		&bs.alabasterStone,
		&bs.polishedBrass,
		&bs.crimsonVelvet,
		&bs.displayGlass,
		&bs.fossilBone,
		&bs.darkWalnut,
		&bs.tuftedLeather,
		&bs.steelArmature,
		&bs.canvasArt,
		&bs.pigmentAccent,
		&bs.plaqueFace,
		&bs.galleryLight,
		&bs.alarmLaser,
	}
}

func musmMergeBuilders(dst, src *musmBuilderSet, ox, oy, oz, yawRad float64) {
	da := musmAllBuilders(dst)
	sa := musmAllBuilders(src)
	for i := range da {
		da[i].mergeTransform(sa[i], ox, oy, oz, yawRad)
	}
}

func musmBoundsY(bs *musmBuilderSet) (minY, maxY float64) {
	minY = math.Inf(1)
	maxY = math.Inf(-1)
	for _, b := range musmAllBuilders(bs) {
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

// ============================================================================
// Preset 1: pedestal-case (fluted marble plinth, velvet cushion, golden relic, glass vitrine)
// ============================================================================

func musmBuildPedestalCase(bs *musmBuilderSet, w, d, h float64, style string, rng *musmRNG) {
	plinthH := h * 0.54
	caseH := h - plinthH

	// Stepped marble plinth base resting flush on Y = 0.
	bs.veinedMarble.AddBox(-w*0.50, w*0.50, 0, 0.08, -d*0.50, d*0.50)
	bs.veinedMarble.AddTaperedBox(0, 0, 0.08, 0.16, w*0.96, d*0.96, w*0.84, d*0.84)
	bs.polishedBrass.AddBox(-w*0.43, w*0.43, 0.16, 0.185, -d*0.43, d*0.43)

	// Fluted marble pedestal shaft with vertical architectural pilasters on all four faces.
	shaftY0 := 0.185
	shaftY1 := plinthH - 0.14
	shaftW := w * 0.76
	shaftD := d * 0.76
	bs.veinedMarble.AddBox(-shaftW*0.5, shaftW*0.5, shaftY0, shaftY1, -shaftD*0.5, shaftD*0.5)

	fluteCount := 4
	for i := range fluteCount {
		t := -0.34 + 0.68*float64(i)/float64(fluteCount-1)
		fx := t * shaftW
		fz := t * shaftD
		bs.alabasterStone.AddBox(fx-0.022, fx+0.022, shaftY0+0.03, shaftY1-0.03, shaftD*0.5, shaftD*0.5+0.018)
		bs.alabasterStone.AddBox(fx-0.022, fx+0.022, shaftY0+0.03, shaftY1-0.03, -shaftD*0.5-0.018, -shaftD*0.5)
		bs.alabasterStone.AddBox(shaftW*0.5, shaftW*0.5+0.018, shaftY0+0.03, shaftY1-0.03, fz-0.022, fz+0.022)
		bs.alabasterStone.AddBox(-shaftW*0.5-0.018, -shaftW*0.5, shaftY0+0.03, shaftY1-0.03, fz-0.022, fz+0.022)
	}

	// Molded cornice capital with brass collar band.
	bs.veinedMarble.AddTaperedBox(0, 0, shaftY1, plinthH-0.05, shaftW*1.04, shaftD*1.04, w*0.98, d*0.98)
	bs.veinedMarble.AddBox(-w*0.49, w*0.49, plinthH-0.05, plinthH, -d*0.49, d*0.49)
	bs.polishedBrass.AddBox(-w*0.48, w*0.48, plinthH-0.065, plinthH-0.045, -d*0.48, d*0.48)

	// Recessed display deck and tufted crimson velvet cushion.
	deckY := plinthH
	bs.crimsonVelvet.AddBox(-w*0.41, w*0.41, deckY, deckY+0.03, -d*0.41, d*0.41)
	cushW, cushD := w*0.24, d*0.24
	bs.crimsonVelvet.AddEllipsoid(0, deckY+0.055, 0, cushW, 0.048, cushD, 6, 12)
	// Four brass corner tassels on the velvet cushion.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.polishedBrass.AddEllipsoid(sx*cushW*0.86, deckY+0.038, sz*cushD*0.86, 0.018, 0.014, 0.018, 4, 8)
		}
	}

	// Four subtle recessed corner uplights illuminating the relic.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx, lz := sx*w*0.36, sz*d*0.36
			bs.steelArmature.AddCylinderY(lx, lz, deckY+0.01, deckY+0.045, 0.022, 0.018, 8)
			bs.galleryLight.AddCylinderY(lx, lz, deckY+0.045, deckY+0.058, 0.016, 0.016, 8)
		}
	}

	// Centerpiece golden relic: ceremonial turned chalice + jeweled royal crown diadem.
	relicY := deckY + 0.092
	chaliceH := min(caseH*0.52, 0.44)
	chaliceProfile := [][2]float64{
		{relicY, 0.115},
		{relicY + 0.025, 0.105},
		{relicY + 0.055, 0.042},
		{relicY + chaliceH*0.36, 0.028},
		{relicY + chaliceH*0.46, 0.052},
		{relicY + chaliceH*0.54, 0.030},
		{relicY + chaliceH*0.68, 0.105},
		{relicY + chaliceH*0.92, 0.135},
		{relicY + chaliceH, 0.145},
		{relicY + chaliceH, 0.128},
		{relicY + chaliceH*0.72, 0.088},
	}
	bs.polishedBrass.AddLatheY(0, 0, chaliceProfile, 16)
	// Crown diadem ring encircling the upper rim / base accent with ruby-velvet velvet liner.
	crownY := relicY + 0.018
	bs.polishedBrass.AddTorusY(0, crownY+0.01, 0, 0.155, 0.012, 16, 8)
	crestCount := 8
	yawOff := rng.RangeF(-0.15, 0.15)
	for i := range crestCount {
		a := yawOff + 2.0*math.Pi*float64(i)/float64(crestCount)
		cx := 0.155 * math.Cos(a)
		cz := 0.155 * math.Sin(a)
		bs.polishedBrass.AddCylinderY(cx, cz, crownY+0.01, crownY+0.065, 0.012, 0.004, 6)
		bs.crimsonVelvet.AddEllipsoid(cx, crownY+0.072, cz, 0.012, 0.014, 0.012, 4, 6)
	}

	// Translucent 5-sided glass security vitrine with slender brass corner mullions.
	vW := w * 0.44
	vD := d * 0.44
	vY0 := deckY + 0.01
	vY1 := h - 0.015
	glassT := 0.012
	bs.displayGlass.AddBox(-vW, vW, vY0, vY1, vD-glassT, vD)
	bs.displayGlass.AddBox(-vW, vW, vY0, vY1, -vD, -vD+glassT)
	bs.displayGlass.AddBox(vW-glassT, vW, vY0, vY1, -vD+glassT, vD-glassT)
	bs.displayGlass.AddBox(-vW, -vW+glassT, vY0, vY1, -vD+glassT, vD-glassT)
	bs.displayGlass.AddBox(-vW, vW, vY1-glassT, vY1, -vD, vD)

	mullionR := 0.014
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.polishedBrass.AddBox(sx*vW-mullionR, sx*vW+mullionR, vY0, vY1+0.01, sz*vD-mullionR, sz*vD+mullionR)
		}
	}
	// Top brass vitrine rim frame.
	bs.polishedBrass.AddBox(-vW-mullionR, vW+mullionR, vY1-0.005, vY1+0.015, vD-mullionR, vD+mullionR)
	bs.polishedBrass.AddBox(-vW-mullionR, vW+mullionR, vY1-0.005, vY1+0.015, -vD-mullionR, -vD+mullionR)
	bs.polishedBrass.AddBox(vW-mullionR, vW+mullionR, vY1-0.005, vY1+0.015, -vD, vD)
	bs.polishedBrass.AddBox(-vW-mullionR, -vW+mullionR, vY1-0.005, vY1+0.015, -vD, vD)

	// In nocturne-heist style, add crisscrossing crimson laser-alarm security beams around the vitrine.
	if style == MuseumStyleNocturneHeist {
		beamLevels := []float64{vY0 + caseH*0.24, vY0 + caseH*0.58, vY0 + caseH*0.82}
		for i, by := range beamLevels {
			yA := by
			yB := by + 0.06*float64(1-(i%2)*2)
			bs.alarmLaser.AddStrut([3]float64{-vW - 0.02, yA, vD + 0.02}, [3]float64{vW + 0.02, yB, vD + 0.02}, 0.005, 6)
			bs.alarmLaser.AddStrut([3]float64{-vW - 0.02, yB, -vD - 0.02}, [3]float64{vW + 0.02, yA, -vD - 0.02}, 0.005, 6)
			bs.alarmLaser.AddStrut([3]float64{vW + 0.02, yA, -vD - 0.02}, [3]float64{vW + 0.02, yB, vD + 0.02}, 0.005, 6)
			bs.alarmLaser.AddStrut([3]float64{-vW - 0.02, yB, -vD - 0.02}, [3]float64{-vW - 0.02, yA, vD + 0.02}, 0.005, 6)
		}
	}
}

// ============================================================================
// Preset 2: framed-painting (ornate gilded gallery frame on easel + brass picture light)
// ============================================================================

func musmBuildFramedPainting(bs *musmBuilderSet, w, d, h float64, rng *musmRNG) {
	// Heavy dark-walnut museum display easel resting flush on Y = 0 so the prop is freestanding.
	legX := w * 0.34
	frontZ := d * 0.24
	rearZ := -d * 0.44
	topY := h * 0.90
	ledgeY := h * 0.34

	// Twin front A-frame uprights & rear stabilizer leg with brass foot ferrules.
	bs.darkWalnut.AddStrut([3]float64{-legX, 0.03, frontZ}, [3]float64{-legX * 0.28, topY, -0.02}, 0.028, 8)
	bs.darkWalnut.AddStrut([3]float64{legX, 0.03, frontZ}, [3]float64{legX * 0.28, topY, -0.02}, 0.028, 8)
	bs.darkWalnut.AddStrut([3]float64{0, 0.03, rearZ}, [3]float64{0, topY * 0.94, -0.02}, 0.028, 8)
	// Brass floor sabots resting at Y = 0.
	bs.polishedBrass.AddCylinderY(-legX, frontZ, 0, 0.045, 0.034, 0.030, 10)
	bs.polishedBrass.AddCylinderY(legX, frontZ, 0, 0.045, 0.034, 0.030, 10)
	bs.polishedBrass.AddCylinderY(0, rearZ, 0, 0.045, 0.034, 0.030, 10)
	// Horizontal crossbars and brass support ledge.
	bs.darkWalnut.AddBox(-legX*0.88, legX*0.88, ledgeY-0.045, ledgeY, frontZ-0.11, frontZ+0.05)
	bs.polishedBrass.AddBox(-legX*0.84, legX*0.84, ledgeY-0.015, ledgeY+0.01, frontZ+0.04, frontZ+0.065)
	bs.darkWalnut.AddStrut([3]float64{-legX * 0.65, ledgeY * 0.45, frontZ * 0.8}, [3]float64{legX * 0.65, ledgeY * 0.45, frontZ * 0.8}, 0.018, 6)
	bs.darkWalnut.AddStrut([3]float64{0, ledgeY * 0.45, frontZ * 0.8}, [3]float64{0, ledgeY * 0.45, rearZ * 0.72}, 0.018, 6)

	// Ornate gilded mitered picture frame resting on the easel ledge.
	frameW := w * 0.94
	frameH := h * 0.56
	frameY0 := ledgeY
	frameY1 := ledgeY + frameH
	frameZ := frontZ - 0.03
	frameDepth := 0.085
	barW := 0.095

	// Outer gilded frame rails.
	bs.polishedBrass.AddBox(-frameW*0.5, frameW*0.5, frameY1-barW, frameY1, frameZ-frameDepth*0.5, frameZ+frameDepth*0.5)
	bs.polishedBrass.AddBox(-frameW*0.5, frameW*0.5, frameY0, frameY0+barW, frameZ-frameDepth*0.5, frameZ+frameDepth*0.5)
	bs.polishedBrass.AddBox(-frameW*0.5, -frameW*0.5+barW, frameY0+barW, frameY1-barW, frameZ-frameDepth*0.5, frameZ+frameDepth*0.5)
	bs.polishedBrass.AddBox(frameW*0.5-barW, frameW*0.5, frameY0+barW, frameY1-barW, frameZ-frameDepth*0.5, frameZ+frameDepth*0.5)

	// Stepped inner dark walnut fillet & corner gilded rosettes.
	inW := frameW - 2*barW
	inH := frameH - 2*barW
	inY0 := frameY0 + barW
	inY1 := frameY1 - barW
	fillet := 0.025
	bs.darkWalnut.AddBox(-inW*0.5, inW*0.5, inY1-fillet, inY1, frameZ-0.02, frameZ+0.035)
	bs.darkWalnut.AddBox(-inW*0.5, inW*0.5, inY0, inY0+fillet, frameZ-0.02, frameZ+0.035)
	bs.darkWalnut.AddBox(-inW*0.5, -inW*0.5+fillet, inY0+fillet, inY1-fillet, frameZ-0.02, frameZ+0.035)
	bs.darkWalnut.AddBox(inW*0.5-fillet, inW*0.5, inY0+fillet, inY1-fillet, frameZ-0.02, frameZ+0.035)

	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{frameY0 + barW*0.5, frameY1 - barW*0.5} {
			bs.polishedBrass.AddEllipsoid(sx*(frameW*0.5-barW*0.5), sy, frameZ+frameDepth*0.48, 0.038, 0.038, 0.022, 5, 8)
		}
	}

	// Recessed backing board & canvas surface.
	bs.darkWalnut.AddBox(-inW*0.5, inW*0.5, inY0, inY1, frameZ-0.035, frameZ-0.005)
	cW := inW - 2*fillet
	cH := inH - 2*fillet
	cY0 := inY0 + fillet
	cY1 := inY1 - fillet
	cZ := frameZ + 0.005
	bs.canvasArt.AddBox(-cW*0.5, cW*0.5, cY0, cY1, cZ-0.01, cZ+0.008)

	// Layered geometric canvas composition (horizon plane, architectural arch, sun disc, diagonal accent).
	shiftX := rng.RangeF(-0.04, 0.04) * cW
	bs.pigmentAccent.AddBox(-cW*0.46, cW*0.46, cY0+0.02, cY0+cH*0.36, cZ+0.008, cZ+0.018)
	bs.crimsonVelvet.AddBox(-cW*0.34+shiftX, cW*0.14+shiftX, cY0+cH*0.24, cY0+cH*0.76, cZ+0.012, cZ+0.022)
	bs.polishedBrass.AddEllipsoid(cW*0.22+shiftX, cY0+cH*0.68, cZ+0.018, cW*0.13, cW*0.13, 0.012, 6, 12)
	bs.darkWalnut.AddOrientedBox([3]float64{-cW * 0.06, cY0 + cH*0.50, cZ + 0.022}, [3]float64{cW * 0.54, 0.035, 0.010}, 0, 0, 0.42)

	// Cantilevered overhead brass picture light with glowing diffuser bar.
	lampBaseY := frameY1 - 0.03
	lampTopY := min(h-0.04, frameY1+0.16)
	lampZ := frameZ + 0.24
	for _, sx := range []float64{-0.18, 0.18} {
		bs.polishedBrass.AddStrut([3]float64{sx, lampBaseY, frameZ}, [3]float64{sx, lampTopY, frameZ + 0.04}, 0.010, 6)
		bs.polishedBrass.AddStrut([3]float64{sx, lampTopY, frameZ + 0.04}, [3]float64{sx, lampTopY - 0.02, lampZ}, 0.010, 6)
	}
	shadeW := min(frameW*0.48, 0.56)
	bs.polishedBrass.AddStrut([3]float64{-shadeW * 0.5, lampTopY - 0.02, lampZ}, [3]float64{shadeW * 0.5, lampTopY - 0.02, lampZ}, 0.026, 10)
	bs.galleryLight.AddBox(-shadeW*0.44, shadeW*0.44, lampTopY-0.048, lampTopY-0.028, lampZ-0.014, lampZ+0.014)
}

// ============================================================================
// Preset 3: velvet-stanchion (pair of polished brass barrier posts + catenary velvet rope)
// ============================================================================

func musmBuildVelvetStanchion(bs *musmBuilderSet, w, d, h float64, rng *musmRNG) {
	baseR := min(d*0.46, 0.175)
	postX := max(baseR*1.4, w*0.5-baseR)
	ringY := h * 0.84
	finialY := h - 0.042

	buildPost := func(px float64) {
		// Weighted circular stepped brass base resting flush on Y = 0.
		bs.steelArmature.AddCylinderY(px, 0, 0, 0.014, baseR*1.02, baseR*1.02, 16)
		bs.polishedBrass.AddLatheY(px, 0, [][2]float64{
			{0.014, baseR},
			{0.038, baseR * 0.96},
			{0.068, baseR * 0.72},
			{0.092, 0.048},
			{0.125, 0.032},
		}, 16)
		// Vertical polished brass shaft with decorative collar rings.
		bs.polishedBrass.AddCylinderY(px, 0, 0.125, ringY, 0.024, 0.022, 14)
		bs.polishedBrass.AddTorusY(px, 0.24, 0, 0.030, 0.008, 12, 6)
		bs.polishedBrass.AddTorusY(px, ringY-0.02, 0, 0.036, 0.010, 12, 6)
		// Rope attachment collar ring & crown sphere finial.
		bs.polishedBrass.AddTorusY(px, ringY+0.01, 0, 0.044, 0.007, 14, 6)
		bs.polishedBrass.AddCylinderY(px, 0, ringY, finialY-0.032, 0.026, 0.020, 12)
		bs.polishedBrass.AddEllipsoid(px, finialY, 0, 0.042, 0.042, 0.042, 7, 12)
	}

	buildPost(-postX)
	buildPost(postX)

	// Draped crimson velvet rope catenary between the two posts.
	sag := h*0.30 + rng.RangeF(-0.025, 0.025)
	ropeSegs := 18
	pts := make([][3]float64, ropeSegs+1)
	radii := make([]float64, ropeSegs+1)
	startX := -postX + 0.055
	endX := postX - 0.055
	for i := 0; i <= ropeSegs; i++ {
		t := float64(i) / float64(ropeSegs)
		x := startX + (endX-startX)*t
		u := 2.0*t - 1.0 // -1..1
		// Smooth catenary approximation: cosh curve normalized to 0 at ends and -1 at center.
		k := 1.45
		cat := (math.Cosh(k*u) - math.Cosh(k)) / (1.0 - math.Cosh(k))
		y := ringY - sag*cat
		pts[i] = [3]float64{x, y, 0}
		radii[i] = 0.022
	}
	bs.crimsonVelvet.AddPolylineTube(pts, radii, 10)

	// Brass snap-hook ferrules at both ends of the velvet rope.
	bs.polishedBrass.AddFrustum([3]float64{-postX + 0.035, ringY + 0.005, 0}, pts[1], 0.018, 0.026, 10)
	bs.polishedBrass.AddFrustum([3]float64{postX - 0.035, ringY + 0.005, 0}, pts[ropeSegs-1], 0.018, 0.026, 10)
}

// ============================================================================
// Preset 4: fossil-skeleton (mounted prehistoric ribcage & skull on steel armature + oval platform)
// ============================================================================

func musmBuildFossilSkeleton(bs *musmBuilderSet, w, d, h float64, rng *musmRNG) {
	platH := 0.24
	rx := w * 0.49
	rz := d * 0.48

	// Stepped oval museum display platform resting flush on Y = 0.
	bs.darkWalnut.addOvalCylinderY(0, 0, 0, 0.07, rx, rz, 28)
	bs.veinedMarble.addOvalCylinderY(0, 0, 0.07, platH-0.025, rx*0.94, rz*0.92, 28)
	bs.alabasterStone.addOvalCylinderY(0, 0, platH-0.025, platH, rx*0.88, rz*0.85, 28)
	// Subtle brass perimeter trim bollards around the oval plinth.
	for i := range 8 {
		a := 2.0 * math.Pi * float64(i) / 8.0
		bx := rx * 0.90 * math.Cos(a)
		bz := rz * 0.87 * math.Sin(a)
		bs.polishedBrass.AddCylinderY(bx, bz, platH, platH+0.12, 0.014, 0.012, 8)
		bs.polishedBrass.AddEllipsoid(bx, platH+0.13, bz, 0.018, 0.018, 0.018, 4, 8)
	}

	// Steel armature support columns rising from the platform to the spine.
	spineMidY := platH + (h-platH)*0.56
	hipX := -w * 0.14
	chestX := w * 0.16
	bs.steelArmature.AddCylinderY(hipX, 0, platH, spineMidY-0.04, 0.022, 0.018, 10)
	bs.steelArmature.AddCylinderY(chestX, 0, platH, spineMidY+0.04, 0.022, 0.018, 10)
	bs.steelArmature.AddCylinderY(hipX, 0, platH, platH+0.03, 0.075, 0.055, 12)
	bs.steelArmature.AddCylinderY(chestX, 0, platH, platH+0.03, 0.075, 0.055, 12)

	// Curved prehistoric spine with individual vertebrae & dorsal neural spines.
	spineN := 18
	spinePts := make([][3]float64, spineN)
	spineRad := make([]float64, spineN)
	archBias := rng.RangeF(-0.02, 0.02)
	for i := range spineN {
		t := float64(i) / float64(spineN-1) // 0 = tail tip (-X), 1 = neck/skull (+X)
		x := -w*0.42 + w*0.76*t
		// Graceful S-curve: tail sweeps low, torso arches high, neck lifts toward skull.
		y := spineMidY + 0.18*math.Sin((t-0.18)*math.Pi*1.15) + 0.14*math.Pow(t, 2.2) + archBias
		if t < 0.25 {
			y -= (0.25 - t) * 0.72
		}
		z := 0.03 * math.Sin(t*math.Pi*2.0)
		spinePts[i] = [3]float64{x, y, z}
		spineRad[i] = 0.014 + 0.032*math.Sin(t*math.Pi)
	}
	// Continuous steel dorsal armature rod tucked under the spine.
	armPts := make([][3]float64, spineN)
	armRad := make([]float64, spineN)
	for i, p := range spinePts {
		armPts[i] = [3]float64{p[0], p[1] - 0.045, p[2]}
		armRad[i] = 0.010
	}
	bs.steelArmature.AddPolylineTube(armPts, armRad, 6)
	bs.fossilBone.AddPolylineTube(spinePts, spineRad, 8)

	// Individual vertebral discs and neural spines.
	for i := 1; i < spineN-1; i++ {
		p := spinePts[i]
		r := spineRad[i]
		bs.fossilBone.AddEllipsoid(p[0], p[1], p[2], r*1.1, r*1.15, r*1.15, 4, 8)
		bs.fossilBone.AddFrustum(p, [3]float64{p[0] - 0.02, p[1] + r*2.4, p[2]}, r*0.45, r*0.18, 6)
	}

	// Sweeping curved ribcage (8 pairs of arched ribs along torso vertebrae).
	for ri := 6; ri <= 13; ri++ {
		p := spinePts[ri]
		u := float64(ri-6) / 7.0
		ribSpan := (0.24 + 0.14*math.Sin(u*math.Pi)) * min(1.0, d/1.0)
		ribDrop := 0.34 + 0.14*math.Sin(u*math.Pi)
		for _, side := range []float64{-1, 1} {
			rPts := make([][3]float64, 7)
			rRad := make([]float64, 7)
			for k := range 7 {
				f := float64(k) / 6.0
				ang := f * math.Pi * 0.88
				rxOff := -0.04 * f
				ryOff := -ribDrop * (0.5 - 0.5*math.Cos(ang))
				rzOff := side * ribSpan * math.Sin(ang)
				rPts[k] = [3]float64{p[0] + rxOff, p[1] + ryOff, p[2] + rzOff}
				rRad[k] = 0.016 * (1.0 - 0.55*f)
			}
			bs.fossilBone.AddPolylineTube(rPts, rRad, 6)
		}
	}

	// Sculpted prehistoric skull + jaw at the front (+X) end of the spine.
	headP := spinePts[spineN-1]
	hx := headP[0] + 0.12
	hy := min(h-0.16, headP[1]+0.08)
	hz := headP[2]
	// Cranium, elongated snout, brow crests, and articulated lower jaw.
	bs.fossilBone.AddEllipsoid(hx, hy+0.02, hz, 0.14, 0.11, 0.10, 6, 10)
	bs.fossilBone.AddOrientedBox([3]float64{hx + 0.14, hy + 0.01, hz}, [3]float64{0.24, 0.10, 0.12}, 0, 0, -0.10)
	bs.fossilBone.AddOrientedBox([3]float64{hx + 0.12, hy - 0.09, hz}, [3]float64{0.22, 0.055, 0.10}, 0, 0, -0.26)
	// Brow crests and twin fossil teeth rows.
	for _, s := range []float64{-1, 1} {
		bs.fossilBone.AddFrustum([3]float64{hx - 0.02, hy + 0.09, hz + s*0.06}, [3]float64{hx - 0.12, hy + 0.18, hz + s*0.09}, 0.022, 0.008, 6)
		for ti := range 4 {
			tx := hx + 0.06 + float64(ti)*0.048
			bs.fossilBone.AddFrustum([3]float64{tx, hy - 0.035, hz + s*0.045}, [3]float64{tx + 0.005, hy - 0.075, hz + s*0.042}, 0.009, 0.002, 5)
		}
	}

	// Articulated hind limbs anchored toward the oval platform.
	pelvisP := spinePts[5]
	bs.fossilBone.AddEllipsoid(pelvisP[0], pelvisP[1]-0.04, pelvisP[2], 0.11, 0.09, 0.14, 5, 8)
	for _, s := range []float64{-1, 1} {
		hip := [3]float64{pelvisP[0], pelvisP[1] - 0.05, pelvisP[2] + s*0.11}
		knee := [3]float64{pelvisP[0] + 0.10, (pelvisP[1] + platH) * 0.56, pelvisP[2] + s*0.14}
		ankle := [3]float64{pelvisP[0] - 0.04, platH + 0.18, pelvisP[2] + s*0.13}
		foot := [3]float64{pelvisP[0] + 0.06, platH + 0.02, pelvisP[2] + s*0.14}
		bs.fossilBone.AddFrustum(hip, knee, 0.036, 0.026, 7)
		bs.fossilBone.AddFrustum(knee, ankle, 0.026, 0.020, 7)
		bs.fossilBone.AddFrustum(ankle, foot, 0.020, 0.024, 7)
		bs.fossilBone.AddBox(foot[0]-0.05, foot[0]+0.09, platH, platH+0.03, foot[2]-0.045, foot[2]+0.045)
	}
}

// ============================================================================
// Preset 5: marble-bust (classical sculpted bust silhouette on stepped alabaster pedestal)
// ============================================================================

func musmBuildMarbleBust(bs *musmBuilderSet, w, d, h float64, rng *musmRNG) {
	pedH := h * 0.62
	bustH := h - pedH

	// Stepped marble & alabaster classical pedestal resting flush on Y = 0.
	bs.veinedMarble.AddBox(-w*0.50, w*0.50, 0, 0.08, -d*0.50, d*0.50)
	bs.veinedMarble.AddTaperedBox(0, 0, 0.08, 0.16, w*0.92, d*0.92, w*0.76, d*0.76)
	bs.polishedBrass.AddBox(-w*0.39, w*0.39, 0.16, 0.185, -d*0.39, d*0.39)

	// Octagonal/fluted pedestal column.
	colR := min(w, d) * 0.34
	bs.veinedMarble.AddCylinderY(0, 0, 0.185, pedH-0.12, colR, colR*0.94, 12)
	bs.polishedBrass.AddTorusY(0, pedH-0.12, 0, colR*0.98, 0.016, 16, 8)
	// Stepped alabaster cap.
	bs.alabasterStone.AddTaperedBox(0, 0, pedH-0.12, pedH-0.04, w*0.78, d*0.78, w*0.94, d*0.94)
	bs.alabasterStone.AddBox(-w*0.47, w*0.47, pedH-0.04, pedH, -d*0.47, d*0.47)

	// Turned classical bust socle foot.
	socleH := bustH * 0.19
	bs.alabasterStone.AddLatheY(0, 0, [][2]float64{
		{pedH, 0.115},
		{pedH + socleH*0.28, 0.105},
		{pedH + socleH*0.62, 0.056},
		{pedH + socleH, 0.082},
	}, 16)

	// Sculpted classical toga chest & shoulders.
	chestY0 := pedH + socleH
	chestY1 := pedH + bustH*0.54
	chestMidY := 0.5 * (chestY0 + chestY1)
	bs.alabasterStone.AddEllipsoid(0, chestMidY, 0, w*0.33, (chestY1-chestY0)*0.58, d*0.21, 7, 14)
	// Diagonal classical toga sash fold across the torso.
	bs.alabasterStone.AddOrientedBox([3]float64{0, chestMidY, d * 0.14}, [3]float64{w * 0.52, 0.055, 0.045}, 0.12, 0, 0.52)

	// Anatomical neck and head with subtle classical turn.
	neckY0 := chestY1 - 0.02
	neckY1 := pedH + bustH*0.67
	bs.alabasterStone.AddCylinderY(0, 0.01, neckY0, neckY1, 0.068, 0.058, 12)

	headYaw := rng.RangeF(-0.14, 0.14)
	headY := pedH + bustH*0.82
	headRX, headRY, headRZ := 0.105, bustH*0.175, 0.122
	bs.alabasterStone.AddEllipsoid(0, headY, 0.015, headRX, headRY, headRZ, 8, 14)

	// Facial features (nose bridge, brow ridge, cheekbones, chin) rotated by headYaw.
	cY, sY := math.Cos(headYaw), math.Sin(headYaw)
	rotPt := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{lx*cY + lz*sY, headY + ly, 0.015 - lx*sY + lz*cY}
	}
	bs.alabasterStone.AddOrientedBox(rotPt(0, 0.005, headRZ*0.95), [3]float64{0.026, 0.055, 0.036}, -0.18, headYaw, 0)
	bs.alabasterStone.AddOrientedBox(rotPt(0, 0.042, headRZ*0.86), [3]float64{0.115, 0.024, 0.034}, 0, headYaw, 0)
	bs.alabasterStone.AddEllipsoid(rotPt(0, -headRY*0.62, headRZ*0.72)[0], rotPt(0, -headRY*0.62, headRZ*0.72)[1], rotPt(0, -headRY*0.62, headRZ*0.72)[2], 0.042, 0.036, 0.038, 4, 8)

	// Carved classical curls / laurel wreath crown around the upper head.
	for i := range 10 {
		a := math.Pi*0.12 + math.Pi*0.76*float64(i)/9.0
		lx := (headRX + 0.014) * math.Cos(a)
		ly := headRY * (0.48 + 0.36*math.Sin(a))
		lz := -headRZ*0.18 - 0.02*math.Cos(2*a)
		p := rotPt(lx, ly, lz)
		bs.alabasterStone.AddEllipsoid(p[0], p[1], p[2], 0.032, 0.028, 0.034, 4, 7)
	}
	// Subtle gilded laurel band accent.
	bs.polishedBrass.AddTorusY(0, headY+headRY*0.44, 0.01, headRX*0.98, 0.009, 16, 6)
}

// ============================================================================
// Preset 6: info-plaque (angled museum lectern sign with brass trim and high-contrast panel)
// ============================================================================

func musmBuildInfoPlaque(bs *musmBuilderSet, w, d, h float64, rng *musmRNG) {
	// Weighted marble/steel base plinth resting flush on Y = 0.
	baseW := w * 0.78
	baseD := d * 0.84
	bs.steelArmature.AddBox(-baseW*0.5, baseW*0.5, 0, 0.035, -baseD*0.5, baseD*0.5)
	bs.veinedMarble.AddTaperedBox(0, 0, 0.035, 0.095, baseW*0.94, baseD*0.94, baseW*0.80, baseD*0.80)
	bs.polishedBrass.AddBox(-baseW*0.41, baseW*0.41, 0.095, 0.112, -baseD*0.41, baseD*0.41)

	// Twin angled walnut & steel lectern uprights.
	colTopY := h * 0.78
	colX := w * 0.22
	bs.darkWalnut.AddStrut([3]float64{-colX, 0.10, -0.02}, [3]float64{-colX * 0.88, colTopY, -0.05}, 0.026, 8)
	bs.darkWalnut.AddStrut([3]float64{colX, 0.10, -0.02}, [3]float64{colX * 0.88, colTopY, -0.05}, 0.026, 8)
	bs.steelArmature.AddStrut([3]float64{-colX * 0.92, colTopY * 0.52, -0.035}, [3]float64{colX * 0.92, colTopY * 0.52, -0.035}, 0.014, 6)

	// Angled lectern reading board (~36 deg ergonomic tilt facing +Z).
	tilt := 0.62 + rng.RangeF(-0.04, 0.04)
	boardCenter := [3]float64{0, colTopY + 0.06, 0.02}
	boardW := w * 0.96
	boardH := d * 0.82

	// Walnut backing, mitered brass trim frame, high-contrast informational plaque face.
	bs.darkWalnut.AddOrientedBox(boardCenter, [3]float64{boardW, 0.032, boardH}, tilt, 0, 0)
	bs.polishedBrass.AddOrientedBox(
		[3]float64{boardCenter[0], boardCenter[1] + 0.014*math.Cos(tilt), boardCenter[2] + 0.014*math.Sin(tilt)},
		[3]float64{boardW + 0.024, 0.018, boardH + 0.024},
		tilt, 0, 0,
	)
	faceOff := 0.024
	faceC := [3]float64{boardCenter[0], boardCenter[1] + faceOff*math.Cos(tilt), boardCenter[2] + faceOff*math.Sin(tilt)}
	bs.plaqueFace.AddOrientedBox(faceC, [3]float64{boardW - 0.042, 0.008, boardH - 0.042}, tilt, 0, 0)

	// Raised brass title bar, schematic diagram square, and relief text lines on the plaque.
	upN := [3]float64{0, math.Cos(tilt), math.Sin(tilt)}
	downSlope := [3]float64{0, -math.Sin(tilt), math.Cos(tilt)}
	plaquePt := func(lx, lz float64) [3]float64 {
		return [3]float64{
			faceC[0] + lx,
			faceC[1] + upN[1]*0.008 + downSlope[1]*lz,
			faceC[2] + upN[2]*0.008 + downSlope[2]*lz,
		}
	}
	bs.polishedBrass.AddOrientedBox(plaquePt(0, -boardH*0.32), [3]float64{boardW * 0.72, 0.007, 0.026}, tilt, 0, 0)
	bs.alabasterStone.AddOrientedBox(plaquePt(-boardW*0.24, 0.04), [3]float64{boardW * 0.24, 0.006, boardH * 0.42}, tilt, 0, 0)
	for li := range 4 {
		lz := -boardH*0.14 + float64(li)*0.052
		lineW := boardW * (0.42 - 0.04*float64(li%2))
		bs.alabasterStone.AddOrientedBox(plaquePt(boardW*0.14, lz), [3]float64{lineW, 0.005, 0.014}, tilt, 0, 0)
	}
}

// ============================================================================
// Preset 7: gallery-bench (tufted leather-and-walnut double-sided museum viewing bench)
// ============================================================================

func musmBuildGalleryBench(bs *musmBuilderSet, w, d, h float64, rng *musmRNG) {
	cushH := min(0.14, h*0.27)
	frameY1 := h - cushH
	frameY0 := frameY1 - 0.075

	// Sculpted dark-walnut H-frame trestle legs with brass floor sabots resting flush on Y = 0.
	legInsetX := w*0.5 - 0.18
	legInsetZ := d*0.5 - 0.08
	for _, sx := range []float64{-1, 1} {
		lx := sx * legInsetX
		for _, sz := range []float64{-1, 1} {
			lz := sz * legInsetZ
			bs.polishedBrass.AddBox(lx-0.036, lx+0.036, 0, 0.048, lz-0.036, lz+0.036)
			bs.darkWalnut.AddTaperedBox(lx, lz, 0.048, frameY0, 0.066, 0.066, 0.078, 0.078)
		}
		// Side leg cross-brace.
		bs.darkWalnut.AddBox(lx-0.028, lx+0.028, 0.14, 0.195, -legInsetZ, legInsetZ)
	}
	// Longitudinal stretcher beam & seat apron rail.
	bs.darkWalnut.AddBox(-legInsetX, legInsetX, 0.145, 0.19, -0.032, 0.032)
	bs.darkWalnut.AddBox(-w*0.49, w*0.49, frameY0, frameY1, -d*0.49, d*0.49)
	// Brass inlay accent along apron perimeter.
	bs.polishedBrass.AddBox(-w*0.495, w*0.495, frameY0+0.015, frameY0+0.028, d*0.485, d*0.498)
	bs.polishedBrass.AddBox(-w*0.495, w*0.495, frameY0+0.015, frameY0+0.028, -d*0.498, -d*0.485)

	// Thick double-sided tufted leather cushion with grid of pillow bolsters and recessed buttons.
	cols := max(4, int(math.Round(w/0.34)))
	rows := 2
	cellW := (w - 0.06) / float64(cols)
	cellD := (d - 0.06) / float64(rows)
	bs.tuftedLeather.AddBox(-w*0.48, w*0.48, frameY1, frameY1+cushH*0.58, -d*0.48, d*0.48)
	for c := range cols {
		for r := range rows {
			cx := -w*0.48 + 0.03 + (float64(c)+0.5)*cellW
			cz := -d*0.48 + 0.03 + (float64(r)+0.5)*cellD
			puff := cushH * (0.48 + rng.RangeF(-0.02, 0.02))
			bs.tuftedLeather.AddEllipsoid(cx, frameY1+cushH*0.54, cz, cellW*0.49, puff, cellD*0.49, 5, 10)
		}
	}
	// Recessed leather/brass tuft buttons at grid intersections.
	for c := 1; c < cols; c++ {
		bx := -w*0.48 + 0.03 + float64(c)*cellW
		bs.polishedBrass.AddEllipsoid(bx, frameY1+cushH*0.82, 0, 0.016, 0.010, 0.016, 4, 8)
	}
}

// ============================================================================
// Preset 8: exhibition-hall (complete curated museum gallery vignette)
// ============================================================================

func musmBuildExhibitionHall(bs *musmBuilderSet, w, d, h float64, style string, rng *musmRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.14

	// Checkered veined-marble & alabaster gallery floor slab resting flush on Y = 0.
	bs.darkWalnut.AddBox(-hw-0.04, hw+0.04, 0, floorH-0.02, -hd-0.04, hd+0.04)
	cols := max(6, int(math.Round(w/0.85)))
	rows := max(5, int(math.Round(d/0.85)))
	tileW := w / float64(cols)
	tileD := d / float64(rows)
	for r := range rows {
		for c := range cols {
			x0 := -hw + float64(c)*tileW + 0.010
			x1 := -hw + float64(c+1)*tileW - 0.010
			z0 := -hd + float64(r)*tileD + 0.010
			z1 := -hd + float64(r+1)*tileD - 0.010
			if (r+c)%2 == 0 {
				bs.veinedMarble.AddBox(x0, x1, floorH-0.02, floorH, z0, z1)
			} else {
				bs.alabasterStone.AddBox(x0, x1, floorH-0.02, floorH, z0, z1)
			}
		}
	}
	// Brass floor border inlay strip.
	bs.polishedBrass.AddBox(-hw+0.24, hw-0.24, floorH-0.005, floorH+0.004, hd-0.28, hd-0.24)
	bs.polishedBrass.AddBox(hw-0.28, hw-0.24, floorH-0.005, floorH+0.004, -hd+0.24, hd-0.24)

	// Cutaway L-shaped back (-Z) and left (-X) architectural gallery walls.
	wallT := 0.20
	bs.veinedMarble.AddBox(-hw, hw, floorH, h, -hd, -hd+wallT)
	bs.veinedMarble.AddBox(-hw, -hw+wallT, floorH, h, -hd, hd)

	// Walnut wainscoting dado rail, molded baseboard, and crown cornice.
	wainscotH := floorH + 0.88
	bs.darkWalnut.AddBox(-hw+wallT, hw, floorH, wainscotH, -hd+wallT, -hd+wallT+0.04)
	bs.darkWalnut.AddBox(-hw+wallT, -hw+wallT+0.04, floorH, wainscotH, -hd+wallT, hd)
	bs.polishedBrass.AddBox(-hw+wallT, hw, wainscotH, wainscotH+0.035, -hd+wallT, -hd+wallT+0.055)
	bs.polishedBrass.AddBox(-hw+wallT, -hw+wallT+0.055, wainscotH, wainscotH+0.035, -hd+wallT, hd)
	// Crown cornice molding along wall tops.
	bs.alabasterStone.AddBox(-hw, hw, h-0.16, h, -hd, -hd+wallT+0.12)
	bs.alabasterStone.AddBox(-hw, -hw+wallT+0.12, h-0.16, h, -hd, hd)

	// Overhead steel gallery track-lighting rail with aimed emissive spotlights.
	railY := h - 0.22
	bs.steelArmature.AddBox(-hw*0.78, hw*0.78, railY, railY+0.04, -hd+wallT+0.78, -hd+wallT+0.84)
	for _, sx := range []float64{-hw * 0.56, 0, hw * 0.56} {
		bs.steelArmature.AddCylinderY(sx, -hd+wallT+0.81, railY-0.14, railY, 0.042, 0.032, 10)
		bs.galleryLight.AddCylinderY(sx, -hd+wallT+0.81, railY-0.16, railY-0.14, 0.036, 0.036, 10)
	}

	placeSub := func(ox, oy, oz, yaw float64, build func(sub *musmBuilderSet)) {
		var sub musmBuilderSet
		build(&sub)
		musmMergeBuilders(bs, &sub, ox, oy, oz, yaw)
	}

	// 1. Hero pedestal display case centered in the gallery focal zone.
	placeSub(-0.35, floorH, -0.15, 0, func(sub *musmBuilderSet) {
		musmBuildPedestalCase(sub, 0.88, 0.88, 2.02, style, rng)
	})

	// 2. Pair of velvet stanchion barriers flanking the front & side of the hero pedestal.
	placeSub(-0.35, floorH, 0.72, 0, func(sub *musmBuilderSet) {
		musmBuildVelvetStanchion(sub, 1.72, 0.36, 0.98, rng)
	})

	// 3. Mounted fossil skeleton display in the right gallery bay.
	placeSub(hw-1.35, floorH, -hd+wallT+1.10, -0.35, func(sub *musmBuilderSet) {
		musmBuildFossilSkeleton(sub, 2.25, 0.96, 1.82, rng)
	})

	// 4. Ornate framed painting displayed prominently along the back (-Z) gallery wall.
	placeSub(-hw*0.42, floorH, -hd+wallT+0.34, 0, func(sub *musmBuilderSet) {
		musmBuildFramedPainting(sub, 1.38, 0.44, 1.84, rng)
	})

	// 5. Classical marble bust on stepped pedestal near the left (-X) gallery wall.
	placeSub(-hw+wallT+0.54, floorH, 0.32, math.Pi*0.46, func(sub *musmBuilderSet) {
		musmBuildMarbleBust(sub, 0.66, 0.66, 1.68, rng)
	})

	// 6. Tufted leather-and-walnut gallery viewing bench in the front viewing corridor.
	placeSub(-0.20, floorH, hd-0.88, 0, func(sub *musmBuilderSet) {
		musmBuildGalleryBench(sub, 1.88, 0.76, 0.50, rng)
	})

	// 7. Angled museum info plaque lectern beside the fossil display.
	placeSub(hw-1.15, floorH, 0.68, -0.45, func(sub *musmBuilderSet) {
		musmBuildInfoPlaque(sub, 0.64, 0.52, 1.14, rng)
	})

	// In nocturne-heist style, add crisscrossing hallway laser-alarm tripwires across the exhibition floor.
	if style == MuseumStyleNocturneHeist {
		bs.alarmLaser.AddStrut([3]float64{-hw + wallT + 0.05, floorH + 0.62, 0.15}, [3]float64{hw - 0.10, floorH + 1.48, 0.85}, 0.006, 6)
		bs.alarmLaser.AddStrut([3]float64{-hw + wallT + 0.05, floorH + 1.38, 0.95}, [3]float64{hw - 0.10, floorH + 0.58, -0.25}, 0.006, 6)
		bs.alarmLaser.AddStrut([3]float64{-hw + wallT + 0.05, floorH + 1.05, -0.55}, [3]float64{hw - 0.10, floorH + 1.05, 0.35}, 0.006, 6)
	}
}

// BuildMuseum generates a procedural museum, art gallery, or exhibition hall prop or
// gallery vignette aligned flush to Y = 0 with deterministic geometry, UVs, outward
// unit normals, tangents, and rich multi-material PBR slots.
func BuildMuseum(opts MuseumOptions) (*scenemodel.Built, MuseumReport, error) {
	norm, err := musmResolveOptions(opts)
	if err != nil {
		return nil, MuseumReport{}, err
	}

	rng := musmNewRNG(norm.seed)
	var bs musmBuilderSet

	switch norm.preset {
	case MuseumTypePedestalCase:
		musmBuildPedestalCase(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.style, rng)
	case MuseumTypeFramedPainting:
		musmBuildFramedPainting(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case MuseumTypeVelvetStanchion:
		musmBuildVelvetStanchion(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case MuseumTypeFossilSkeleton:
		musmBuildFossilSkeleton(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case MuseumTypeMarbleBust:
		musmBuildMarbleBust(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case MuseumTypeInfoPlaque:
		musmBuildInfoPlaque(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case MuseumTypeGalleryBench:
		musmBuildGalleryBench(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case MuseumTypeExhibitionHall:
		musmBuildExhibitionHall(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.style, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := musmBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range musmAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type musmSlot struct {
		name    string
		builder *musmMeshBuilder
		mat     musmMatDef
	}
	slots := []musmSlot{
		{name: "veined_marble", builder: &bs.veinedMarble, mat: pal.veinedMarble},
		{name: "alabaster_stone", builder: &bs.alabasterStone, mat: pal.alabasterStone},
		{name: "polished_brass", builder: &bs.polishedBrass, mat: pal.polishedBrass},
		{name: "crimson_velvet", builder: &bs.crimsonVelvet, mat: pal.crimsonVelvet},
		{name: "display_glass", builder: &bs.displayGlass, mat: pal.displayGlass},
		{name: "fossil_bone", builder: &bs.fossilBone, mat: pal.fossilBone},
		{name: "dark_walnut", builder: &bs.darkWalnut, mat: pal.darkWalnut},
		{name: "tufted_leather", builder: &bs.tuftedLeather, mat: pal.tuftedLeather},
		{name: "steel_armature", builder: &bs.steelArmature, mat: pal.steelArmature},
		{name: "canvas_art", builder: &bs.canvasArt, mat: pal.canvasArt},
		{name: "pigment_accent", builder: &bs.pigmentAccent, mat: pal.pigmentAccent},
		{name: "plaque_face", builder: &bs.plaqueFace, mat: pal.plaqueFace},
		{name: "gallery_light", builder: &bs.galleryLight, mat: pal.galleryLight},
		{name: "alarm_laser", builder: &bs.alarmLaser, mat: pal.alarmLaser},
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
			return nil, MuseumReport{}, fmt.Errorf("scene: museum %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, MuseumReport{}, fmt.Errorf("scene: museum %q produced no geometry", norm.preset)
	}

	nodeName := "museum_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MuseumReport{}, err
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

	report := MuseumReport{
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

// BuildMuseumSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated museum
// or gallery GLB asset under curatorial gallery lighting with hero camera framing.
func BuildMuseumSceneDoc(glbRelPath string, report MuseumReport) *sceneformat.SceneDoc {
	pal, ok := musmResolvePalette(report.Style)
	if !ok {
		pal, _ = musmResolvePalette(DefaultMuseumStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(1.9, radius*2.55)

	az := 0.44
	el := 0.26
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.55, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := musmLookAtEuler(camX, camY, camZ, cx, cy, cz)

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

	modelID := "museum_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    musmRoundF32(camX),
			Y:    musmRoundF32(camY),
			PosZ: musmRoundF32(camZ),
			RotX: musmRoundF32(camPitch),
			RotY: musmRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "gallery_key",
			Name: "Gallery Track Key Light",
			X:    musmRoundF32(cx - dist*0.62),
			Y:    musmRoundF32(cy + dist*1.08),
			PosZ: musmRoundF32(cz + dist*0.62),
			RotX: -0.72,
			RotY: -0.56,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "gallery_rim",
			Name: "Gallery Rim Accent Light",
			X:    musmRoundF32(cx + dist*0.76),
			Y:    musmRoundF32(cy + dist*0.50),
			PosZ: musmRoundF32(cz - dist*0.76),
			RotX: -0.34,
			RotY: 2.36,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "vitrine_accent",
			Name: "Exhibit Accent Light",
			X:    musmRoundF32(cx),
			Y:    musmRoundF32(max(0.85, spanY*0.72)),
			PosZ: musmRoundF32(cz + spanZ*0.32),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     musmRoundF32(max(4.5, radius*2.8)),
			},
		},
		{
			ID:    modelID,
			Name:  "Museum " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Museum Gallery - " + report.Type,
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

// BuildMuseumSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated museum or exhibition hall asset.
func BuildMuseumSceneYAML(glbRelPath string, report MuseumReport) ([]byte, error) {
	doc := BuildMuseumSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate museum scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode museum scene: %w", err)
	}
	return raw, nil
}

func musmLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(musmClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func musmRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
