package scenetemple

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

// Supported procedural industrial timber and logging lumberyard prop presets for BuildLumberyard.
const (
	LumberyardTypeLogCrib       = "log-crib"
	LumberyardTypePlankRack     = "plank-rack"
	LumberyardTypeGantryHoist   = "gantry-hoist"
	LumberyardTypeSawdustHopper = "sawdust-hopper"
	LumberyardTypeLumberPallet  = "lumber-pallet"
	LumberyardTypeSawbuckHorse  = "sawbuck-horse"
	LumberyardTypeTallyShed     = "tally-shed"
	LumberyardTypeLumberyardBay = "lumberyard-bay"
)

// Supported regional and industrial material styles for BuildLumberyard.
const (
	LumberyardStylePacificCedar    = "pacific-cedar"
	LumberyardStyleNordicPine      = "nordic-pine"
	LumberyardStyleRedwoodMill     = "redwood-mill"
	LumberyardStyleIndustrialSteel = "industrial-steel"
)

// Default parameters for procedural lumberyard prop generation.
const (
	DefaultLumberyardType  = LumberyardTypeLogCrib
	DefaultLumberyardStyle = LumberyardStylePacificCedar
	DefaultLumberyardSeed  = int64(1)
)

// LumberyardTypes returns all 8 supported lumberyard prop preset names in canonical order.
func LumberyardTypes() []string {
	return []string{
		LumberyardTypeLogCrib,
		LumberyardTypePlankRack,
		LumberyardTypeGantryHoist,
		LumberyardTypeSawdustHopper,
		LumberyardTypeLumberPallet,
		LumberyardTypeSawbuckHorse,
		LumberyardTypeTallyShed,
		LumberyardTypeLumberyardBay,
	}
}

// LumberyardStyles returns all 4 supported lumberyard material style names in canonical order.
func LumberyardStyles() []string {
	return []string{
		LumberyardStylePacificCedar,
		LumberyardStyleNordicPine,
		LumberyardStyleRedwoodMill,
		LumberyardStyleIndustrialSteel,
	}
}

// LumberyardOptions configures procedural industrial lumberyard prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, outward unit normals,
// world-scale UVs, tangents, and multi-material PBR slots.
type LumberyardOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// LumberyardReport summarizes a generated procedural lumberyard prop asset.
type LumberyardReport struct {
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

type lmbyMatDef struct {
	color       math3d.Vec4
	roughness   float32
	metallic    float32
	emissive    math3d.Vec3
	alphaMode   render3d.AlphaMode
	doubleSided bool
}

type lmbyPalette struct {
	coniferBark    lmbyMatDef
	cutHeartwood   lmbyMatDef
	kilnPlank      lmbyMatDef
	paintedSteel   lmbyMatDef
	galvanizedTin  lmbyMatDef
	polyStrap      lmbyMatDef
	sawdustPile    lmbyMatDef
	floodlightLamp lmbyMatDef
	concretePad    lmbyMatDef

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

type lmbyResolvedOpts struct {
	assetType string
	style     string
	width     float64
	depth     float64
	height    float64
	seed      int64
	palette   lmbyPalette
}

func lmbyDefaultDims(assetType string) (w, d, h float64, ok bool) {
	switch assetType {
	case LumberyardTypeLogCrib:
		return 4.4, 2.1, 2.0, true
	case LumberyardTypePlankRack:
		return 4.8, 2.2, 3.2, true
	case LumberyardTypeGantryHoist:
		return 5.6, 2.8, 4.6, true
	case LumberyardTypeSawdustHopper:
		return 2.8, 2.8, 4.2, true
	case LumberyardTypeLumberPallet:
		return 2.4, 1.25, 1.35, true
	case LumberyardTypeSawbuckHorse:
		return 2.1, 1.3, 1.45, true
	case LumberyardTypeTallyShed:
		return 3.6, 3.0, 3.1, true
	case LumberyardTypeLumberyardBay:
		return 11.6, 8.8, 5.4, true
	default:
		return 0, 0, 0, false
	}
}

func lmbyHexColor(hex string, alpha float32) math3d.Vec4 {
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

func lmbyResolvePalette(style string) (lmbyPalette, bool) {
	switch style {
	case LumberyardStylePacificCedar:
		return lmbyPalette{
			coniferBark:    lmbyMatDef{color: lmbyHexColor("#4b3326", 1), roughness: 0.92, metallic: 0.0},
			cutHeartwood:   lmbyMatDef{color: lmbyHexColor("#dbb076", 1), roughness: 0.78, metallic: 0.0},
			kilnPlank:      lmbyMatDef{color: lmbyHexColor("#c48f5a", 1), roughness: 0.68, metallic: 0.0},
			paintedSteel:   lmbyMatDef{color: lmbyHexColor("#d89a1e", 1), roughness: 0.42, metallic: 0.74},
			galvanizedTin:  lmbyMatDef{color: lmbyHexColor("#8e989e", 1), roughness: 0.36, metallic: 0.82},
			polyStrap:      lmbyMatDef{color: lmbyHexColor("#1d2024", 1), roughness: 0.52, metallic: 0.14},
			sawdustPile:    lmbyMatDef{color: lmbyHexColor("#dab46a", 1), roughness: 0.95, metallic: 0.0},
			floodlightLamp: lmbyMatDef{color: lmbyHexColor("#ffdf8c", 1), roughness: 0.22, metallic: 0.0, emissive: math3d.Vec3{X: 2.6, Y: 1.95, Z: 0.85}},
			concretePad:    lmbyMatDef{color: lmbyHexColor("#7d807d", 1), roughness: 0.90, metallic: 0.0},
			skyZenith:      "#3e6fa3",
			skyHorizon:     "#d8d6c8",
			skyGround:      "#4d5242",
			ambientHex:     "#d0d4cc",
			keyHex:         "#ffebd0",
			rimHex:         "#9ec4e4",
			pointHex:       "#ffd078",
			fogHex:         "#cbd0c6",
			ambInt:         0.45,
			iblInt:         0.58,
			keyInt:         2.50,
			rimInt:         0.78,
			pointInt:       2.30,
			exposure:       1.05,
			fogDensity:     0.007,
		}, true
	case LumberyardStyleNordicPine:
		return lmbyPalette{
			coniferBark:    lmbyMatDef{color: lmbyHexColor("#3a2f28", 1), roughness: 0.93, metallic: 0.0},
			cutHeartwood:   lmbyMatDef{color: lmbyHexColor("#ead7af", 1), roughness: 0.76, metallic: 0.0},
			kilnPlank:      lmbyMatDef{color: lmbyHexColor("#dcc190", 1), roughness: 0.66, metallic: 0.0},
			paintedSteel:   lmbyMatDef{color: lmbyHexColor("#2f6491", 1), roughness: 0.40, metallic: 0.78},
			galvanizedTin:  lmbyMatDef{color: lmbyHexColor("#a2abb2", 1), roughness: 0.34, metallic: 0.84},
			polyStrap:      lmbyMatDef{color: lmbyHexColor("#22262b", 1), roughness: 0.50, metallic: 0.16},
			sawdustPile:    lmbyMatDef{color: lmbyHexColor("#e7d29a", 1), roughness: 0.95, metallic: 0.0},
			floodlightLamp: lmbyMatDef{color: lmbyHexColor("#ffe7a6", 1), roughness: 0.20, metallic: 0.0, emissive: math3d.Vec3{X: 2.7, Y: 2.15, Z: 1.05}},
			concretePad:    lmbyMatDef{color: lmbyHexColor("#8e9296", 1), roughness: 0.89, metallic: 0.0},
			skyZenith:      "#3568ad",
			skyHorizon:     "#d4e2ec",
			skyGround:      "#4c5c50",
			ambientHex:     "#d4dfe8",
			keyHex:         "#fff3dc",
			rimHex:         "#a8d0f2",
			pointHex:       "#ffd988",
			fogHex:         "#ccd9e4",
			ambInt:         0.47,
			iblInt:         0.62,
			keyInt:         2.55,
			rimInt:         0.84,
			pointInt:       2.35,
			exposure:       1.06,
			fogDensity:     0.006,
		}, true
	case LumberyardStyleRedwoodMill:
		return lmbyPalette{
			coniferBark:    lmbyMatDef{color: lmbyHexColor("#592a1e", 1), roughness: 0.94, metallic: 0.0},
			cutHeartwood:   lmbyMatDef{color: lmbyHexColor("#ca7a52", 1), roughness: 0.80, metallic: 0.0},
			kilnPlank:      lmbyMatDef{color: lmbyHexColor("#ab583a", 1), roughness: 0.70, metallic: 0.0},
			paintedSteel:   lmbyMatDef{color: lmbyHexColor("#b84329", 1), roughness: 0.45, metallic: 0.72},
			galvanizedTin:  lmbyMatDef{color: lmbyHexColor("#7c8284", 1), roughness: 0.40, metallic: 0.78},
			polyStrap:      lmbyMatDef{color: lmbyHexColor("#1b1a1c", 1), roughness: 0.54, metallic: 0.14},
			sawdustPile:    lmbyMatDef{color: lmbyHexColor("#c48752", 1), roughness: 0.96, metallic: 0.0},
			floodlightLamp: lmbyMatDef{color: lmbyHexColor("#ffc76b", 1), roughness: 0.24, metallic: 0.0, emissive: math3d.Vec3{X: 2.55, Y: 1.72, Z: 0.62}},
			concretePad:    lmbyMatDef{color: lmbyHexColor("#777068", 1), roughness: 0.91, metallic: 0.0},
			skyZenith:      "#455c78",
			skyHorizon:     "#dfbfa0",
			skyGround:      "#4d4234",
			ambientHex:     "#d6c3b0",
			keyHex:         "#ffdfb2",
			rimHex:         "#9cb7cf",
			pointHex:       "#ffbe5c",
			fogHex:         "#cfba9f",
			ambInt:         0.42,
			iblInt:         0.52,
			keyInt:         2.35,
			rimInt:         0.74,
			pointInt:       2.45,
			exposure:       1.04,
			fogDensity:     0.009,
		}, true
	case LumberyardStyleIndustrialSteel:
		return lmbyPalette{
			coniferBark:    lmbyMatDef{color: lmbyHexColor("#332c26", 1), roughness: 0.91, metallic: 0.0},
			cutHeartwood:   lmbyMatDef{color: lmbyHexColor("#ccb895", 1), roughness: 0.79, metallic: 0.0},
			kilnPlank:      lmbyMatDef{color: lmbyHexColor("#b59d78", 1), roughness: 0.70, metallic: 0.0},
			paintedSteel:   lmbyMatDef{color: lmbyHexColor("#3d5162", 1), roughness: 0.38, metallic: 0.84},
			galvanizedTin:  lmbyMatDef{color: lmbyHexColor("#737c84", 1), roughness: 0.35, metallic: 0.86},
			polyStrap:      lmbyMatDef{color: lmbyHexColor("#181b1f", 1), roughness: 0.48, metallic: 0.18},
			sawdustPile:    lmbyMatDef{color: lmbyHexColor("#cfa963", 1), roughness: 0.94, metallic: 0.0},
			floodlightLamp: lmbyMatDef{color: lmbyHexColor("#ffebb8", 1), roughness: 0.20, metallic: 0.0, emissive: math3d.Vec3{X: 2.8, Y: 2.25, Z: 1.15}},
			concretePad:    lmbyMatDef{color: lmbyHexColor("#6a6e72", 1), roughness: 0.90, metallic: 0.0},
			skyZenith:      "#3c4c5c",
			skyHorizon:     "#aeb8c0",
			skyGround:      "#3e4245",
			ambientHex:     "#b8c2c8",
			keyHex:         "#f2eadc",
			rimHex:         "#8ea8be",
			pointHex:       "#ffd580",
			fogHex:         "#a8b2ba",
			ambInt:         0.41,
			iblInt:         0.52,
			keyInt:         2.25,
			rimInt:         0.76,
			pointInt:       2.50,
			exposure:       1.03,
			fogDensity:     0.010,
		}, true
	default:
		return lmbyPalette{}, false
	}
}

func lmbyIsPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func lmbyResolveOptions(opts LumberyardOptions) (lmbyResolvedOpts, error) {
	assetType := strings.ToLower(strings.TrimSpace(opts.Type))
	if assetType == "" {
		assetType = DefaultLumberyardType
	}
	defW, defD, defH, ok := lmbyDefaultDims(assetType)
	if !ok {
		return lmbyResolvedOpts{}, fmt.Errorf("scene: unsupported lumberyard type %q (want one of: %s)", opts.Type, strings.Join(LumberyardTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultLumberyardStyle
	}
	pal, ok := lmbyResolvePalette(style)
	if !ok {
		return lmbyResolvedOpts{}, fmt.Errorf("scene: unsupported lumberyard style %q (want one of: %s)", opts.Style, strings.Join(LumberyardStyles(), ", "))
	}

	w := opts.Width
	if w == 0 {
		w = defW
	} else if !lmbyIsPositiveFinite(w) {
		return lmbyResolvedOpts{}, fmt.Errorf("scene: lumberyard width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defD
	} else if !lmbyIsPositiveFinite(d) {
		return lmbyResolvedOpts{}, fmt.Errorf("scene: lumberyard depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defH
	} else if !lmbyIsPositiveFinite(h) {
		return lmbyResolvedOpts{}, fmt.Errorf("scene: lumberyard height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultLumberyardSeed
	}

	return lmbyResolvedOpts{
		assetType: assetType,
		style:     style,
		width:     w,
		depth:     d,
		height:    h,
		seed:      seed,
		palette:   pal,
	}, nil
}

// lmbyRNG is a deterministic xorshift64* PRNG for lumberyard prop variations.
type lmbyRNG struct {
	state uint64
}

func lmbyNewRNG(seed int64) *lmbyRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xfeedfacecafebeef
	}
	return &lmbyRNG{state: s}
}

func (r *lmbyRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *lmbyRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *lmbyRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

// lmbyMeshBuilder accumulates indexed triangle geometry with world-scale UVs and outward unit normals.
type lmbyMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func lmbyNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func lmbyCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func lmbySub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func lmbyAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func lmbyScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func lmbyDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func lmbyTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *lmbyMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *lmbyMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := lmbyNormalize3(n)
	i0 := b.AddVertex(p0, nn, lmbyTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, lmbyTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, lmbyTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *lmbyMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := lmbyNormalize3(n)
	i0 := b.AddVertex(p0, nn, lmbyTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, lmbyTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, lmbyTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, lmbyTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

// addBox emits a closed axis-aligned box [x0,x1] x [y0,y1] x [z0,z1].
func (b *lmbyMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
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
func (b *lmbyMeshBuilder) AddBeam(a, c [3]float64, w, h float64) {
	axis := lmbySub3(c, a)
	length := math.Sqrt(lmbyDot3(axis, axis))
	if length < 1e-6 || w <= 1e-7 || h <= 1e-7 {
		return
	}
	dir := lmbyScale3(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	right := lmbyNormalize3(lmbyCross3(dir, ref))
	up := lmbyNormalize3(lmbyCross3(right, dir))

	hw, hh := w*0.5, h*0.5
	pt := func(base [3]float64, rx, uy float64) [3]float64 {
		return lmbyAdd3(base, lmbyAdd3(lmbyScale3(right, rx), lmbyScale3(up, uy)))
	}

	a0 := pt(a, -hw, -hh)
	a1 := pt(a, hw, -hh)
	a2 := pt(a, hw, hh)
	a3 := pt(a, -hw, hh)

	c0 := pt(c, -hw, -hh)
	c1 := pt(c, hw, -hh)
	c2 := pt(c, hw, hh)
	c3 := pt(c, -hw, hh)

	negDir := lmbyScale3(dir, -1)
	negRight := lmbyScale3(right, -1)
	negUp := lmbyScale3(up, -1)

	b.AddQuad(a0, a3, a2, a1, negDir)
	b.AddQuad(c0, c1, c2, c3, dir)
	b.AddQuad(a0, a1, c1, c0, negUp)
	b.AddQuad(a1, a2, c2, c1, right)
	b.AddQuad(a2, a3, c3, c2, up)
	b.AddQuad(a3, a0, c0, c3, negRight)
}

// addCylinderY emits a closed vertical frustum/cylinder centered at (cx, cz) from y0 (r0) to y1 (r1).
func (b *lmbyMeshBuilder) AddCylinderY(cx, cz, y0, y1, r0, r1 float64, segs int) {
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

		nSide := lmbyNormalize3([3]float64{nr * cm, ny, nr * sm})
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
func (b *lmbyMeshBuilder) AddCylinderX(cy, cz, x0, x1, r0, r1 float64, segs int) {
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

		nSide := lmbyNormalize3([3]float64{nx, nr * cm, nr * sm})
		b.AddQuad(p00, p10, p11, p01, nSide)

		if r1 > 1e-7 {
			b.AddTri([3]float64{x1, cy, cz}, p01, p11, [3]float64{1, 0, 0})
		}
		if r0 > 1e-7 {
			b.AddTri([3]float64{x0, cy, cz}, p10, p00, [3]float64{-1, 0, 0})
		}
	}
}

// addTruncatedPyramidY emits a closed four-sided frustum centered at (cx, cz) from y0 (hw0, hd0) to y1 (hw1, hd1).
func (b *lmbyMeshBuilder) addTruncatedPyramidY(cx, cz, y0, y1, hw0, hd0, hw1, hd1 float64) {
	if y1 <= y0+1e-7 || (hw0 <= 1e-7 && hw1 <= 1e-7) || (hd0 <= 1e-7 && hd1 <= 1e-7) {
		return
	}
	b0 := [3]float64{cx - hw0, y0, cz - hd0}
	b1 := [3]float64{cx + hw0, y0, cz - hd0}
	b2 := [3]float64{cx + hw0, y0, cz + hd0}
	b3 := [3]float64{cx - hw0, y0, cz + hd0}

	t0 := [3]float64{cx - hw1, y1, cz - hd1}
	t1 := [3]float64{cx + hw1, y1, cz - hd1}
	t2 := [3]float64{cx + hw1, y1, cz + hd1}
	t3 := [3]float64{cx - hw1, y1, cz + hd1}

	if hw1 > 1e-7 && hd1 > 1e-7 {
		b.AddQuad(t3, t2, t1, t0, [3]float64{0, 1, 0})
	}
	if hw0 > 1e-7 && hd0 > 1e-7 {
		b.AddQuad(b0, b1, b2, b3, [3]float64{0, -1, 0})
	}

	side := func(p0, p1, p2, p3 [3]float64) {
		e1 := lmbySub3(p1, p0)
		e2 := lmbySub3(p3, p0)
		n := lmbyNormalize3(lmbyCross3(e1, e2))
		b.AddQuad(p0, p1, p2, p3, n)
	}
	side(b3, b2, t2, t3) // +Z
	side(b1, b0, t0, t1) // -Z
	side(b2, b1, t1, t2) // +X
	side(b0, b3, t3, t0) // -X
}

type lmbyBuilders struct {
	coniferBark    lmbyMeshBuilder
	cutHeartwood   lmbyMeshBuilder
	kilnPlank      lmbyMeshBuilder
	paintedSteel   lmbyMeshBuilder
	galvanizedTin  lmbyMeshBuilder
	polyStrap      lmbyMeshBuilder
	sawdustPile    lmbyMeshBuilder
	floodlightLamp lmbyMeshBuilder
	concretePad    lmbyMeshBuilder
}

// lmbyAddLogX emits a debarked conifer log along X with distinct pale cut end-grain discs at both ends.
func lmbyAddLogX(lb *lmbyBuilders, x0, x1, cy, cz, r0, r1 float64, segs int) {
	if x1 <= x0+0.04 {
		return
	}
	capThick := min(0.025, (x1-x0)*0.04)
	lb.coniferBark.AddCylinderX(cy, cz, x0+capThick, x1-capThick, r0, r1, segs)
	lb.cutHeartwood.AddCylinderX(cy, cz, x0, x0+capThick, r0*0.93, r0*0.93, segs)
	lb.cutHeartwood.AddCylinderX(cy, cz, x1-capThick, x1, r1*0.93, r1*0.93, segs)
}

// lmbyAddFloodlight emits a compact industrial yard floodlight fixture with emissive face.
func lmbyAddFloodlight(lb *lmbyBuilders, cx, cy, cz, w, h, d float64) {
	hw, hh, hd := w*0.5, h*0.5, d*0.5
	lb.polyStrap.AddBox(cx-hw, cx+hw, cy-hh, cy+hh, cz-hd, cz+hd*0.4)
	lb.galvanizedTin.AddBox(cx-hw*1.06, cx+hw*1.06, cy+hh*0.85, cy+hh*1.12, cz-hd*0.6, cz+hd*1.15)
	lb.floodlightLamp.AddBox(cx-hw*0.86, cx+hw*0.86, cy-hh*0.78, cy+hh*0.78, cz+hd*0.35, cz+hd*0.95)
}

// lmbyAddCorrugatedRoofX emits a sloped galvanized corrugated tin roof sheet spanning X=[x0,x1], Z=[z0,z1],
// sloping from yFront at z1 to yBack at z0.
func lmbyAddCorrugatedRoofX(lb *lmbyBuilders, x0, x1, z0, z1, yBack, yFront float64, ribs int) {
	if ribs < 4 {
		ribs = 4
	}
	spanX := x1 - x0
	if spanX <= 1e-4 {
		return
	}
	// Main sloped sheet deck.
	midX := 0.5 * (x0 + x1)
	lb.galvanizedTin.AddBeam([3]float64{midX, yBack, z0}, [3]float64{midX, yFront, z1}, spanX, 0.035)
	// Corrugation ribs running down the slope.
	ribW := min(0.055, spanX/float64(ribs*2))
	for i := range ribs {
		rx := x0 + spanX*(float64(i)+0.5)/float64(ribs)
		lb.galvanizedTin.AddBeam([3]float64{rx, yBack + 0.025, z0}, [3]float64{rx, yFront + 0.025, z1}, ribW, 0.03)
	}
}

// BuildLumberyard generates a deterministic, y=0 grounded procedural industrial timber and logging
// lumberyard prop with multi-material PBR slots, clean outward unit normals, UVs, and glTF tangents.
func BuildLumberyard(opts LumberyardOptions) (*scenemodel.Built, LumberyardReport, error) {
	norm, err := lmbyResolveOptions(opts)
	if err != nil {
		return nil, LumberyardReport{}, err
	}

	rng := lmbyNewRNG(norm.seed)
	var lb lmbyBuilders

	switch norm.assetType {
	case LumberyardTypeLogCrib:
		lmbyBuildLogCrib(&lb, norm.width, norm.depth, norm.height, rng)
	case LumberyardTypePlankRack:
		lmbyBuildPlankRack(&lb, norm.width, norm.depth, norm.height, rng)
	case LumberyardTypeGantryHoist:
		lmbyBuildGantryHoist(&lb, norm.width, norm.depth, norm.height, rng)
	case LumberyardTypeSawdustHopper:
		lmbyBuildSawdustHopper(&lb, norm.width, norm.depth, norm.height, rng)
	case LumberyardTypeLumberPallet:
		lmbyBuildLumberPallet(&lb, norm.width, norm.depth, norm.height, rng)
	case LumberyardTypeSawbuckHorse:
		lmbyBuildSawbuckHorse(&lb, norm.width, norm.depth, norm.height, rng)
	case LumberyardTypeTallyShed:
		lmbyBuildTallyShed(&lb, norm.width, norm.depth, norm.height, rng)
	case LumberyardTypeLumberyardBay:
		lmbyBuildLumberyardBay(&lb, norm.width, norm.depth, norm.height, rng)
	}

	type lmbySlot struct {
		name    string
		builder *lmbyMeshBuilder
		mat     lmbyMatDef
	}
	pal := norm.palette
	slots := []lmbySlot{
		{name: "conifer_bark", builder: &lb.coniferBark, mat: pal.coniferBark},
		{name: "cut_heartwood", builder: &lb.cutHeartwood, mat: pal.cutHeartwood},
		{name: "kiln_plank", builder: &lb.kilnPlank, mat: pal.kilnPlank},
		{name: "painted_steel", builder: &lb.paintedSteel, mat: pal.paintedSteel},
		{name: "galvanized_tin", builder: &lb.galvanizedTin, mat: pal.galvanizedTin},
		{name: "poly_strap", builder: &lb.polyStrap, mat: pal.polyStrap},
		{name: "sawdust_pile", builder: &lb.sawdustPile, mat: pal.sawdustPile},
		{name: "floodlight_lamp", builder: &lb.floodlightLamp, mat: pal.floodlightLamp},
		{name: "concrete_pad", builder: &lb.concretePad, mat: pal.concretePad},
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
			return nil, LumberyardReport{}, fmt.Errorf("scene: lumberyard %s %s tangents: %w", norm.assetType, sl.name, err)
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
		return nil, LumberyardReport{}, fmt.Errorf("scene: lumberyard %q produced no geometry", norm.assetType)
	}

	nodeName := "lumberyard_" + strings.ReplaceAll(norm.assetType, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, LumberyardReport{}, err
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

	report := LumberyardReport{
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

func lmbyRoundF32(v float64) float32 {
	return float32(math.Round(v*1000) / 1000)
}

func lmbyLookAtEuler(fromX, fromY, fromZ, toX, toY, toZ float64) (pitch, yaw float64) {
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

// BuildLumberyardSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated industrial
// lumberyard GLB asset with crisp yard daylight lighting and hero camera framing.
func BuildLumberyardSceneDoc(glbRelPath string, report LumberyardReport) *sceneformat.SceneDoc {
	pal, ok := lmbyResolvePalette(report.Style)
	if !ok {
		pal, _ = lmbyResolvePalette(DefaultLumberyardStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.4, radius*2.7)

	az := 0.54
	el := 0.27
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.7, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := lmbyLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(140.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.75)
	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "lumberyard_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    lmbyRoundF32(camX),
			Y:    lmbyRoundF32(camY),
			PosZ: lmbyRoundF32(camZ),
			RotX: lmbyRoundF32(camPitch),
			RotY: lmbyRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "yard_sun",
			Name: "Lumberyard Sun Key",
			X:    lmbyRoundF32(cx - dist*0.68),
			Y:    lmbyRoundF32(cy + dist*1.12),
			PosZ: lmbyRoundF32(cz + dist*0.58),
			RotX: -0.76,
			RotY: -0.62,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "timber_rim",
			Name: "Timber Sky Rim",
			X:    lmbyRoundF32(cx + dist*0.76),
			Y:    lmbyRoundF32(cy + dist*0.52),
			PosZ: lmbyRoundF32(cz - dist*0.76),
			RotX: -0.32,
			RotY: 2.34,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "yard_floodlight",
			Name: "Yard Floodlight Fill",
			X:    lmbyRoundF32(cx + spanX*0.26),
			Y:    lmbyRoundF32(max(1.2, spanY*0.78)),
			PosZ: lmbyRoundF32(cz + spanZ*0.34),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     lmbyRoundF32(max(6.5, radius*3.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Lumberyard " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Industrial Lumberyard - " + report.Type,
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
				HeightFalloff: 0.20,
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

// BuildLumberyardSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated industrial lumberyard asset.
func BuildLumberyardSceneYAML(glbRelPath string, report LumberyardReport) ([]byte, error) {
	if strings.TrimSpace(glbRelPath) == "" {
		return nil, fmt.Errorf("scene: lumberyard scene model path cannot be empty")
	}
	doc := BuildLumberyardSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate lumberyard scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode lumberyard scene: %w", err)
	}
	return raw, nil
}

// ============================================================================
// Preset 1: log-crib (default)
// Heavy steel-stanchion cradle bunks stacked with debarked conifer logs showing
// bright cut end-grain discs, cinch strapping, and yard sleeper skids.
// ============================================================================

func lmbyBuildLogCrib(lb *lmbyBuilders, w, d, h float64, rng *lmbyRNG) {
	hw, hd := w*0.5, d*0.5
	padH := min(0.10, h*0.06)
	bunkBaseH := min(0.14, h*0.08)
	bedY := padH + bunkBaseH
	postW := min(0.12, w*0.032)
	innerHD := hd - postW - 0.04

	// 1. Three steel U-cradle bunks on concrete sleepers spaced along X.
	bunkXs := []float64{-hw * 0.68, 0, hw * 0.68}
	for _, bx := range bunkXs {
		// Concrete sleeper pad.
		lb.concretePad.AddBox(bx-0.16, bx+0.16, 0, padH, -hd, hd)
		// Horizontal steel bunk I-beam sill.
		lb.paintedSteel.AddBox(bx-postW*0.65, bx+postW*0.65, padH, bedY, -hd, hd)
		// Left and right tall steel stanchion uprights.
		for _, sgn := range []float64{-1, 1} {
			sz := sgn * (hd - postW*0.5)
			lb.paintedSteel.AddBox(bx-postW*0.5, bx+postW*0.5, bedY, h, sz-postW*0.5, sz+postW*0.5)
			// Top steel cap collar.
			lb.galvanizedTin.AddBox(bx-postW*0.62, bx+postW*0.62, h-0.05, h+0.02, sz-postW*0.62, sz+postW*0.62)
			// Diagonal corner gusset bracing the stanchion into the sill.
			lb.paintedSteel.AddBeam(
				[3]float64{bx, bedY + 0.02, sgn * (innerHD - 0.24)},
				[3]float64{bx, bedY + 0.34, sgn * (hd - postW)},
				postW*0.7, 0.06,
			)
		}
	}
	// Longitudinal steel tie rails connecting the bunks along both sides.
	for _, sgn := range []float64{-1, 1} {
		rz := sgn * (hd - postW*0.5)
		lb.paintedSteel.AddBox(bunkXs[0], bunkXs[2], padH+0.04, bedY-0.02, rz-0.04, rz+0.04)
		lb.paintedSteel.AddBox(bunkXs[0], bunkXs[2], bedY+(h-bedY)*0.45, bedY+(h-bedY)*0.45+0.07, rz-0.035, rz+0.035)
	}

	// 2. Stacked tiers of debarked conifer logs along X with pale cut end-grain discs.
	rows := []int{5, 4, 3}
	baseR := min(innerHD/float64(rows[0]), (h-bedY)/(float64(len(rows))*1.82))
	baseR = max(0.08, baseR)

	curY := bedY + baseR
	for rIdx, count := range rows {
		spacing := baseR * 2.02
		if count > 1 {
			maxSpan := innerHD*2.0 - baseR*2.0
			if spacing*float64(count-1) > maxSpan && maxSpan > 0 {
				spacing = maxSpan / float64(count-1)
			}
		}
		for i := range count {
			cz := -0.5*spacing*float64(count-1) + float64(i)*spacing
			r0 := baseR * rng.RangeF(0.91, 1.03)
			r1 := r0 * rng.RangeF(0.92, 1.02)
			x0 := -hw * rng.RangeF(0.94, 1.02)
			x1 := hw * rng.RangeF(0.94, 1.02)
			cy := curY + rng.RangeF(-0.012, 0.012)
			lmbyAddLogX(lb, x0, x1, cy, cz, r0, r1, 12)
		}
		curY += baseR * 1.72
		if rIdx == len(rows)-1 {
			break
		}
	}
	stackTopY := curY - baseR*0.72

	// 3. Two black poly cinch straps wrapping over the log stack between the bunks.
	for _, sx := range []float64{-hw * 0.34, hw * 0.34} {
		lb.polyStrap.AddBox(sx-0.03, sx+0.03, bedY, stackTopY+0.04, -innerHD-0.02, -innerHD+0.02)
		lb.polyStrap.AddBox(sx-0.03, sx+0.03, bedY, stackTopY+0.04, innerHD-0.02, innerHD+0.02)
		lb.polyStrap.AddBox(sx-0.03, sx+0.03, stackTopY, stackTopY+0.04, -innerHD-0.02, innerHD+0.02)
	}

	// 4. Scattered golden bark/sawdust mounds beneath the crib.
	lb.sawdustPile.AddCylinderY(-hw*0.26, 0.12, 0, 0.11, 0.42, 0.05, 10)
	lb.sawdustPile.AddCylinderY(hw*0.30, -0.18, 0, 0.09, 0.36, 0.04, 10)
}

// ============================================================================
// Preset 2: plank-rack
// Cantilever industrial plank drying rack with steel masts, angled support arms,
// stacked kiln-dried plank lifts separated by air stickers, tin rain canopy,
// and an under-canopy yard floodlight.
// ============================================================================

func lmbyBuildPlankRack(lb *lmbyBuilders, w, d, h float64, rng *lmbyRNG) {
	hw, hd := w*0.5, d*0.5
	padH := 0.10
	mastZ := -hd * 0.56
	mastTopY := h * 0.90
	colW := min(0.16, w*0.038)

	// 1. Three upright steel cantilever masts on concrete pads with deep base feet.
	mastXs := []float64{-hw * 0.72, 0, hw * 0.72}
	for _, mx := range mastXs {
		lb.concretePad.AddBox(mx-0.22, mx+0.22, 0, padH, -hd, hd*0.86)
		// Heavy base foot I-beam extending forward under the load.
		lb.paintedSteel.AddBox(mx-colW*0.65, mx+colW*0.65, padH, padH+0.16, -hd*0.92, hd*0.78)
		// Vertical steel H-column mast.
		lb.paintedSteel.AddBox(mx-colW*0.5, mx+colW*0.5, padH+0.14, mastTopY, mastZ-colW*0.65, mastZ+colW*0.65)
		// Rear gusset foot brace.
		lb.paintedSteel.AddBeam(
			[3]float64{mx, padH + 0.14, -hd * 0.88},
			[3]float64{mx, padH + 0.62, mastZ - colW*0.4},
			colW*0.65, 0.07,
		)
	}

	// Rear horizontal tie rails and X-bracing between masts.
	for _, y := range []float64{padH + 0.22, mastTopY * 0.52, mastTopY - 0.12} {
		lb.paintedSteel.AddBox(mastXs[0], mastXs[2], y, y+0.08, mastZ-colW*0.75, mastZ-colW*0.35)
	}
	for i := range 2 {
		xA, xB := mastXs[i], mastXs[i+1]
		lb.paintedSteel.AddBeam([3]float64{xA, padH + 0.28, mastZ - colW*0.55}, [3]float64{xB, mastTopY - 0.16, mastZ - colW*0.55}, 0.055, 0.055)
		lb.paintedSteel.AddBeam([3]float64{xB, padH + 0.28, mastZ - colW*0.55}, [3]float64{xA, mastTopY - 0.16, mastZ - colW*0.55}, 0.055, 0.055)
	}

	// 2. Four vertical tiers of cantilevered steel arms holding kiln-dried plank bundles.
	tiers := 4
	armStartZ := mastZ + colW*0.5
	armEndZ := hd * 0.72
	for t := range tiers {
		ty := padH + 0.26 + (mastTopY-padH-0.68)*float64(t)/float64(tiers)
		for _, mx := range mastXs {
			lb.paintedSteel.AddBeam(
				[3]float64{mx, ty, armStartZ},
				[3]float64{mx, ty + 0.04, armEndZ},
				colW*0.55, 0.09,
			)
			// Vertical end-stop lip at the arm tip.
			lb.paintedSteel.AddBox(mx-colW*0.28, mx+colW*0.28, ty+0.02, ty+0.18, armEndZ-0.04, armEndZ+0.03)
		}

		// Stacked bundle of planed kiln-dried planks resting on this tier's arms.
		bundleZ0 := armStartZ + 0.08
		bundleZ1 := armEndZ - 0.10
		plankCourses := 4
		courseH := min(0.075, (mastTopY-padH-0.68)/float64(tiers*6))
		curY := ty + 0.07
		for c := range plankCourses {
			x0 := -hw * rng.RangeF(0.92, 0.99)
			x1 := hw * rng.RangeF(0.92, 0.99)
			lb.kilnPlank.AddBox(x0, x1, curY, curY+courseH, bundleZ0, bundleZ1)
			// Light cut ends visible on both X extremities.
			lb.cutHeartwood.AddBox(x0-0.015, x0+0.01, curY+0.004, curY+courseH-0.004, bundleZ0+0.01, bundleZ1-0.01)
			lb.cutHeartwood.AddBox(x1-0.01, x1+0.015, curY+0.004, curY+courseH-0.004, bundleZ0+0.01, bundleZ1-0.01)
			curY += courseH
			if c < plankCourses-1 {
				// Thin air-drying wood stickers between courses.
				for _, sx := range []float64{-hw * 0.62, 0, hw * 0.62} {
					lb.cutHeartwood.AddBox(sx-0.03, sx+0.03, curY, curY+0.022, bundleZ0+0.02, bundleZ1-0.02)
				}
				curY += 0.022
			}
		}

		// Two black poly strapping bands per plank bundle.
		for _, sx := range []float64{-hw * 0.36, hw * 0.36} {
			lb.polyStrap.AddBox(sx-0.022, sx+0.022, ty+0.06, curY+0.015, bundleZ0-0.015, bundleZ0+0.015)
			lb.polyStrap.AddBox(sx-0.022, sx+0.022, ty+0.06, curY+0.015, bundleZ1-0.015, bundleZ1+0.015)
			lb.polyStrap.AddBox(sx-0.022, sx+0.022, curY-0.005, curY+0.02, bundleZ0-0.015, bundleZ1+0.015)
		}
	}

	// 3. Sloped corrugated galvanized tin rain canopy over the top of the rack.
	roofBackY := mastTopY + 0.06
	roofFrontY := h
	for _, mx := range mastXs {
		lb.paintedSteel.AddBeam([3]float64{mx, roofBackY - 0.06, -hd}, [3]float64{mx, roofFrontY - 0.06, hd}, 0.08, 0.10)
	}
	lmbyAddCorrugatedRoofX(lb, -hw, hw, -hd, hd, roofBackY, roofFrontY, 16)

	// 4. Under-canopy yard floodlight centered on the front fascia.
	lmbyAddFloodlight(lb, 0, roofFrontY-0.18, hd*0.82, 0.34, 0.16, 0.16)
}

// ============================================================================
// Preset 3: gantry-hoist
// Industrial overhead A-frame timber gantry crane with top I-beam bridge girder,
// rolling hoist trolley, log-grappling tongs lifting a conifer log, and floodlights.
// ============================================================================

func lmbyBuildGantryHoist(lb *lmbyBuilders, w, d, h float64, rng *lmbyRNG) {
	hw, hd := w*0.5, d*0.5
	padH := 0.12
	girderH := min(0.38, h*0.095)
	girderY1 := h
	girderY0 := h - girderH
	legX := hw * 0.86
	legT := min(0.16, w*0.032)

	// 1. Twin A-frame painted steel end legs on concrete rail plinths.
	for _, sx := range []float64{-legX, legX} {
		// Concrete wheel/rail plinth.
		lb.concretePad.AddBox(sx-0.28, sx+0.28, 0, padH, -hd, hd)
		// Heavy steel bottom sill beam with caster wheel blocks.
		lb.paintedSteel.AddBox(sx-legT*0.7, sx+legT*0.7, padH, padH+0.18, -hd*0.95, hd*0.95)
		for _, wz := range []float64{-hd * 0.80, hd * 0.80} {
			lb.polyStrap.AddCylinderX(padH+0.09, wz, sx-legT*0.95, sx+legT*0.95, 0.11, 0.11, 10)
		}
		// Converging A-frame legs rising to the top bridge girder.
		lb.paintedSteel.AddBeam([3]float64{sx, padH + 0.16, -hd * 0.86}, [3]float64{sx, girderY0 + 0.06, -0.14}, legT, legT)
		lb.paintedSteel.AddBeam([3]float64{sx, padH + 0.16, hd * 0.86}, [3]float64{sx, girderY0 + 0.06, 0.14}, legT, legT)
		// Mid-height horizontal tie beam and top gusset plate.
		midY := padH + (girderY0-padH)*0.52
		lb.paintedSteel.AddBox(sx-legT*0.45, sx+legT*0.45, midY-0.06, midY+0.06, -hd*0.46, hd*0.46)
		lb.paintedSteel.AddBox(sx-legT*0.75, sx+legT*0.75, girderY0-0.18, girderY1, -0.26, 0.26)
		// Diagonal knee braces from A-frame legs inward to the bridge girder.
		inward := -1.0
		if sx < 0 {
			inward = 1.0
		}
		lb.paintedSteel.AddBeam(
			[3]float64{sx, girderY0 - 0.95, 0},
			[3]float64{sx + inward*0.95, girderY0 + 0.04, 0},
			legT*0.72, legT*0.72,
		)
	}

	// 2. Massive top I-beam bridge girder (bottom flange, vertical web, top flange).
	flangeW := min(0.32, d*0.14)
	flangeT := girderH * 0.18
	webT := flangeW * 0.26
	lb.paintedSteel.AddBox(-hw, hw, girderY0, girderY0+flangeT, -flangeW*0.5, flangeW*0.5)
	lb.paintedSteel.AddBox(-hw, hw, girderY1-flangeT, girderY1, -flangeW*0.5, flangeW*0.5)
	lb.paintedSteel.AddBox(-hw, hw, girderY0+flangeT, girderY1-flangeT, -webT*0.5, webT*0.5)

	// Galvanized steel end-stop bumpers on the girder ends.
	for _, ex := range []float64{-hw + 0.04, hw - 0.04} {
		lb.galvanizedTin.AddBox(ex-0.04, ex+0.04, girderY0-0.04, girderY1+0.04, -flangeW*0.56, flangeW*0.56)
	}

	// 3. Rolling steel hoist trolley carriage with winch drum, cable drops, spreader beam, and suspended log.
	trolleyX := rng.RangeF(-hw*0.16, hw*0.16)
	trolleyW := min(0.76, w*0.16)
	trolleyY0 := girderY0 - 0.28
	lb.galvanizedTin.AddBox(trolleyX-trolleyW*0.5, trolleyX+trolleyW*0.5, trolleyY0, girderY0+0.08, -flangeW*0.72, flangeW*0.72)
	// Electric hoist motor cylinder + cable drum.
	lb.polyStrap.AddCylinderX(trolleyY0+0.12, 0.16, trolleyX-trolleyW*0.36, trolleyX+trolleyW*0.36, 0.11, 0.11, 12)

	// Suspended spreader bar + twin chains + grappling tongs holding a debarked conifer log.
	logLen := min(w*0.56, 3.0)
	logR := min(0.24, h*0.058)
	logY := max(0.85, h*0.34+rng.RangeF(-0.14, 0.14))
	spreaderY := logY + logR + 0.44
	spreaderHW := logLen * 0.34

	// Twin steel hoist cables from trolley to spreader bar.
	lb.polyStrap.AddBeam([3]float64{trolleyX - 0.14, trolleyY0, 0}, [3]float64{trolleyX - spreaderHW*0.65, spreaderY, 0}, 0.032, 0.032)
	lb.polyStrap.AddBeam([3]float64{trolleyX + 0.14, trolleyY0, 0}, [3]float64{trolleyX + spreaderHW*0.65, spreaderY, 0}, 0.032, 0.032)
	// Painted steel spreader beam.
	lb.paintedSteel.AddBox(trolleyX-spreaderHW, trolleyX+spreaderHW, spreaderY-0.06, spreaderY+0.06, -0.07, 0.07)

	// Twin steel grappling tongs gripping the log.
	for _, gx := range []float64{trolleyX - spreaderHW*0.82, trolleyX + spreaderHW*0.82} {
		lb.polyStrap.AddCylinderY(gx, 0, logY+logR+0.06, spreaderY-0.05, 0.025, 0.025, 8)
		lb.galvanizedTin.AddBeam([3]float64{gx, logY + logR + 0.10, 0}, [3]float64{gx, logY - 0.02, -logR * 1.08}, 0.04, 0.05)
		lb.galvanizedTin.AddBeam([3]float64{gx, logY + logR + 0.10, 0}, [3]float64{gx, logY - 0.02, logR * 1.08}, 0.04, 0.05)
	}

	// Freshly cut debarked conifer log suspended in the tongs.
	lmbyAddLogX(lb, trolleyX-logLen*0.5, trolleyX+logLen*0.5, logY, 0, logR, logR*0.95, 14)

	// 4. Twin overhead yard floodlights mounted beneath the top bridge girder.
	lmbyAddFloodlight(lb, -hw*0.52, girderY0-0.12, flangeW*0.55, 0.32, 0.15, 0.16)
	lmbyAddFloodlight(lb, hw*0.52, girderY0-0.12, flangeW*0.55, 0.32, 0.15, 0.16)
}

// ============================================================================
// Preset 4: sawdust-hopper
// Elevated industrial gravity sawdust collector hopper bin with 4-leg steel frame,
// inverted pyramid chute, corrugated galvanized bin walls, cyclone intake duct,
// access ladder, and golden sawdust pile underneath.
// ============================================================================

func lmbyBuildSawdustHopper(lb *lmbyBuilders, w, d, h float64, rng *lmbyRNG) {
	hw, hd := w*0.5, d*0.5
	padH := 0.12
	chuteY := h * 0.28
	hopperTopY := h * 0.54
	binTopY := h * 0.84
	legX := hw * 0.78
	legZ := hd * 0.78
	legT := min(0.14, w*0.055)

	// 1. Four concrete footings, painted steel support legs, and cross-bracing.
	for _, sx := range []float64{-legX, legX} {
		for _, sz := range []float64{-legZ, legZ} {
			lb.concretePad.AddBox(sx-0.22, sx+0.22, 0, padH, sz-0.22, sz+0.22)
			lb.paintedSteel.AddBox(sx-legT*0.5, sx+legT*0.5, padH, hopperTopY+0.08, sz-legT*0.5, sz+legT*0.5)
		}
	}
	// Perimeter tie collar at hopper waist.
	lb.paintedSteel.AddBox(-legX-legT*0.6, legX+legT*0.6, hopperTopY-0.08, hopperTopY+0.08, -legZ-legT*0.6, -legZ+legT*0.6)
	lb.paintedSteel.AddBox(-legX-legT*0.6, legX+legT*0.6, hopperTopY-0.08, hopperTopY+0.08, legZ-legT*0.6, legZ+legT*0.6)
	lb.paintedSteel.AddBox(-legX-legT*0.6, -legX+legT*0.6, hopperTopY-0.08, hopperTopY+0.08, -legZ, legZ)
	lb.paintedSteel.AddBox(legX-legT*0.6, legX+legT*0.6, hopperTopY-0.08, hopperTopY+0.08, -legZ, legZ)

	// Diagonal bracing on left, right, and back faces (leaving front open for truck/cart access).
	lb.paintedSteel.AddBeam([3]float64{-legX, padH + 0.14, -legZ}, [3]float64{legX, hopperTopY - 0.10, -legZ}, 0.06, 0.06)
	lb.paintedSteel.AddBeam([3]float64{legX, padH + 0.14, -legZ}, [3]float64{-legX, hopperTopY - 0.10, -legZ}, 0.06, 0.06)
	for _, sx := range []float64{-legX, legX} {
		lb.paintedSteel.AddBeam([3]float64{sx, padH + 0.14, -legZ}, [3]float64{sx, hopperTopY - 0.10, legZ}, 0.06, 0.06)
	}

	// 2. Inverted truncated-pyramid lower hopper cone and sliding discharge gate.
	binHW := legX * 0.96
	binHD := legZ * 0.96
	chuteHW := min(0.32, binHW*0.32)
	chuteHD := min(0.32, binHD*0.32)
	lb.paintedSteel.addTruncatedPyramidY(0, 0, chuteY, hopperTopY, chuteHW, chuteHD, binHW, binHD)
	// Discharge collar + black sliding gate handle.
	lb.galvanizedTin.AddBox(-chuteHW*1.08, chuteHW*1.08, chuteY-0.16, chuteY+0.02, -chuteHD*1.08, chuteHD*1.08)
	lb.polyStrap.AddBox(-chuteHW*1.2, chuteHW*1.55, chuteY-0.10, chuteY-0.04, -0.05, 0.05)

	// 3. Upper galvanized corrugated storage bin body with painted steel stiffener ribs.
	lb.galvanizedTin.AddBox(-binHW, binHW, hopperTopY, binTopY, -binHD, binHD)
	for _, ry := range []float64{hopperTopY + (binTopY-hopperTopY)*0.5, binTopY - 0.06} {
		lb.paintedSteel.AddBox(-binHW-0.05, binHW+0.05, ry-0.04, ry+0.04, -binHD-0.05, binHD+0.05)
	}
	// Pyramidal weathered tin bin roof cap.
	lb.galvanizedTin.addTruncatedPyramidY(0, 0, binTopY, h*0.92, binHW+0.06, binHD+0.06, binHW*0.42, binHD*0.42)

	// 4. Top cyclone dust separator cylinder and side intake duct pipe.
	cycR := min(0.34, w*0.13)
	lb.galvanizedTin.AddCylinderY(0, 0, h*0.88, h, cycR, cycR, 14)
	lb.paintedSteel.AddCylinderY(0, 0, h*0.96, h+0.02, cycR*1.06, cycR*1.06, 14)
	lb.galvanizedTin.AddCylinderX(h*0.93, 0, cycR*0.6, hw*0.95, 0.11, 0.11, 10)

	// 5. Steel access ladder climbing the +X side of the hopper frame.
	ladX := legX + legT*0.65
	for _, lz := range []float64{-0.20, 0.20} {
		lb.polyStrap.AddBox(ladX-0.025, ladX+0.025, padH, binTopY+0.25, lz-0.025, lz+0.025)
	}
	rungs := 10
	for i := range rungs {
		ry := padH + 0.28 + (binTopY-padH-0.36)*float64(i)/float64(rungs-1)
		lb.polyStrap.AddBox(ladX-0.02, ladX+0.02, ry-0.015, ry+0.015, -0.20, 0.20)
	}

	// 6. Golden conical sawdust pile spilled on the ground directly beneath the chute.
	pileR := min(hw*0.68, hd*0.68) * rng.RangeF(0.92, 1.06)
	pileH := min(chuteY*0.62, 0.56) * rng.RangeF(0.92, 1.08)
	lb.sawdustPile.AddCylinderY(0, 0, 0, pileH, pileR, 0.06, 14)

	// Side status work floodlight on the front-left corner leg.
	lmbyAddFloodlight(lb, -legX, hopperTopY-0.24, legZ+0.12, 0.26, 0.14, 0.14)
}

// ============================================================================
// Preset 5: lumber-pallet
// Mill-yard strapped lumber bundle on a heavy timber skid pallet with forklift
// stringer runners, stacked kiln-dried courses, air stickers, edge guards,
// and black poly strapping bands.
// ============================================================================

func lmbyBuildLumberPallet(lb *lmbyBuilders, w, d, h float64, rng *lmbyRNG) {
	hw, hd := w*0.5, d*0.5
	runnerH := min(0.11, h*0.10)
	deckH := min(0.035, h*0.035)
	palletTopY := runnerH + deckH

	// 1. Heavy timber pallet base: 3 longitudinal stringers + cross deck slats.
	for _, rz := range []float64{-hd * 0.82, 0, hd * 0.82} {
		lb.cutHeartwood.AddBox(-hw*0.94, hw*0.94, 0, runnerH, rz-0.05, rz+0.05)
	}
	slats := 7
	for i := range slats {
		sx := -hw*0.92 + (hw*1.84)*float64(i)/float64(slats-1)
		lb.kilnPlank.AddBox(sx-0.06, sx+0.06, runnerH, palletTopY, -hd*0.94, hd*0.94)
	}

	// 2. Stacked courses of planed kiln-dried dimensional lumber boards with light end-grain.
	courses := 7
	boardCols := 4
	availH := h - palletTopY - 0.04
	stickerGap := 0.024
	courseH := (availH - stickerGap*2.0) / float64(courses)
	boardD := (d*0.92 - 0.015*float64(boardCols-1)) / float64(boardCols)

	curY := palletTopY
	for c := range courses {
		for col := range boardCols {
			z0 := -d*0.46 + float64(col)*(boardD+0.015)
			z1 := z0 + boardD
			x0 := -hw * rng.RangeF(0.95, 1.00)
			x1 := hw * rng.RangeF(0.95, 1.00)
			lb.kilnPlank.AddBox(x0, x1, curY, curY+courseH*0.92, z0, z1)
			lb.cutHeartwood.AddBox(x0-0.012, x0+0.008, curY+0.004, curY+courseH*0.90, z0+0.006, z1-0.006)
			lb.cutHeartwood.AddBox(x1-0.008, x1+0.012, curY+0.004, curY+courseH*0.90, z0+0.006, z1-0.006)
		}
		curY += courseH
		// Insert cross air-drying stickers after course 2 and course 5.
		if c == 1 || c == 4 {
			for _, sx := range []float64{-hw * 0.70, 0, hw * 0.70} {
				lb.cutHeartwood.AddBox(sx-0.03, sx+0.03, curY, curY+stickerGap, -hd*0.90, hd*0.90)
			}
			curY += stickerGap
		}
	}
	bundleTopY := curY

	// 3. Three tight black poly strapping bands with painted steel corner edge guards.
	for _, sx := range []float64{-hw * 0.62, 0, hw * 0.62} {
		lb.polyStrap.AddBox(sx-0.022, sx+0.022, palletTopY-0.01, bundleTopY+0.018, -hd*0.95, -hd*0.91)
		lb.polyStrap.AddBox(sx-0.022, sx+0.022, palletTopY-0.01, bundleTopY+0.018, hd*0.91, hd*0.95)
		lb.polyStrap.AddBox(sx-0.022, sx+0.022, bundleTopY-0.004, bundleTopY+0.02, -hd*0.95, hd*0.95)
		// Steel corner protectors and top crimp seal.
		for _, sgn := range []float64{-1, 1} {
			lb.paintedSteel.AddBox(sx-0.035, sx+0.035, bundleTopY-0.03, bundleTopY+0.026, sgn*hd*0.94-0.025, sgn*hd*0.94+0.025)
		}
		lb.galvanizedTin.AddBox(sx-0.032, sx+0.032, bundleTopY+0.014, bundleTopY+0.032, -0.04, 0.04)
	}

	// Subtle sawdust dusting next to the pallet base.
	lb.sawdustPile.AddCylinderY(hw*0.42, hd*0.72, 0, 0.045, 0.24, 0.03, 10)
}

// ============================================================================
// Preset 6: sawbuck-horse
// Heavy-duty timber crosscut sawbuck horse cradling a debarked conifer log
// mid-cut, with a steel crosscut saw, freshly bucked log round, and sawdust mound.
// ============================================================================

func lmbyBuildSawbuckHorse(lb *lmbyBuilders, w, d, h float64, rng *lmbyRNG) {
	hw, hd := w*0.5, d*0.5
	cradleY := h * 0.56
	legTopY := h * 0.84
	legSpanX := hw * 0.70
	legW := min(0.095, w*0.05)

	// 1. Three crossed X-frame timber trestle legs with steel pivot bolts.
	xs := []float64{-legSpanX, 0, legSpanX}
	for _, x := range xs {
		lb.kilnPlank.AddBeam([3]float64{x, 0, -hd * 0.88}, [3]float64{x, legTopY, hd * 0.52}, legW, legW)
		lb.kilnPlank.AddBeam([3]float64{x, 0, hd * 0.88}, [3]float64{x, legTopY, -hd * 0.52}, legW, legW)
		// Steel pivot bolt & washer plate at the X-intersection.
		lb.paintedSteel.AddCylinderX(cradleY-0.08, 0, x-legW*0.75, x+legW*0.75, 0.055, 0.055, 10)
	}

	// Longitudinal stretcher rails joining the 3 X-frames.
	for _, sgn := range []float64{-1, 1} {
		lb.cutHeartwood.AddBox(-legSpanX-0.08, legSpanX+0.08, h*0.20, h*0.20+0.08, sgn*hd*0.56-0.04, sgn*hd*0.56+0.04)
		lb.cutHeartwood.AddBox(-legSpanX-0.06, legSpanX+0.06, cradleY-0.14, cradleY-0.07, sgn*0.18-0.035, sgn*0.18+0.035)
	}

	// 2. Thick conifer log resting snugly in the upper V-cradle.
	logR := min(0.20, h*0.15)
	logCY := cradleY + logR*0.86
	lmbyAddLogX(lb, -hw, hw*0.92, logCY, 0, logR, logR*0.95, 14)

	// 3. Two-person steel crosscut saw blade resting in the kerf on the +X end of the log.
	cutX := legSpanX * 0.58
	sawTopY := logCY + logR + 0.16
	lb.galvanizedTin.AddBox(cutX-0.008, cutX+0.008, logCY+logR*0.35, sawTopY, -hd*0.82, hd*0.82)
	// Turned wood vertical handles at both ends of the crosscut saw.
	for _, sgn := range []float64{-1, 1} {
		hz := sgn * hd * 0.80
		lb.cutHeartwood.AddCylinderY(cutX, hz, sawTopY-0.04, sawTopY+0.20, 0.026, 0.026, 8)
		lb.paintedSteel.AddCylinderY(cutX, hz, sawTopY-0.08, sawTopY-0.02, 0.032, 0.032, 8)
	}

	// 4. Freshly bucked short log round resting on the ground beside the sawbuck.
	roundR := logR * rng.RangeF(0.86, 0.98)
	lmbyAddLogX(lb, hw*0.48, hw*0.98, roundR, hd*0.64, roundR, roundR, 12)

	// 5. Golden sawdust pile directly beneath the cut line.
	lb.sawdustPile.AddCylinderY(cutX, 0.04, 0, 0.16, 0.36, 0.05, 12)
}

// ============================================================================
// Preset 7: tally-shed
// Compact lumberyard scaler / tallyman's office shed on a concrete pad with
// lap-sided timber walls, wide tally counter window, sloped corrugated tin roof,
// glowing interior work window, and exterior gooseneck floodlight.
// ============================================================================

func lmbyBuildTallyShed(lb *lmbyBuilders, w, d, h float64, rng *lmbyRNG) {
	hw, hd := w*0.5, d*0.5
	padH := 0.14
	wallX0, wallX1 := -hw*0.84, hw*0.84
	wallZ0, wallZ1 := -hd*0.78, hd*0.58
	wallW := wallX1 - wallX0
	backEaveY := h * 0.78
	frontEaveY := h * 0.94

	// 1. Brushed concrete foundation slab with front step apron.
	lb.concretePad.AddBox(-hw, hw, 0, padH, -hd, hd*0.92)

	// 2. Lap-sided kiln-dried timber shed shell with corner trim posts.
	lb.kilnPlank.AddBox(wallX0, wallX1, padH, backEaveY, wallZ0, wallZ1)
	// Clerestory wedge closing the front slope up to frontEaveY.
	lb.kilnPlank.AddBox(wallX0, wallX1, backEaveY-0.02, frontEaveY-0.08, wallZ0+0.04, wallZ1)

	// Corner trim posts and horizontal fascia boards.
	trimT := 0.11
	for _, cx := range []float64{wallX0, wallX1} {
		for _, cz := range []float64{wallZ0, wallZ1} {
			lb.cutHeartwood.AddBox(cx-trimT*0.5, cx+trimT*0.5, padH, frontEaveY-0.06, cz-trimT*0.5, cz+trimT*0.5)
		}
	}
	// Horizontal lap siding accent strips along the front wall.
	for i := range 6 {
		sy := padH + 0.18 + float64(i)*0.14
		lb.cutHeartwood.AddBox(wallX0-0.02, wallX1+0.02, sy, sy+0.025, wallZ1-0.01, wallZ1+0.025)
	}

	// 3. Wide front tally counter window with glowing interior pane & cantilevered wooden desk shelf.
	winX0 := wallX0 + wallW*0.14
	winX1 := wallX1 - wallW*0.14
	counterY := padH + 1.02
	winTopY := min(backEaveY-0.18, counterY+0.96)

	// Window frame, mullions, and warm emissive illuminated glass.
	lb.paintedSteel.AddBox(winX0-0.07, winX1+0.07, counterY-0.04, winTopY+0.07, wallZ1-0.02, wallZ1+0.08)
	lb.floodlightLamp.AddBox(winX0, winX1, counterY+0.02, winTopY, wallZ1+0.01, wallZ1+0.06)
	lb.paintedSteel.AddBox(-0.025, 0.025, counterY+0.02, winTopY, wallZ1+0.04, wallZ1+0.09)
	// Cantilevered exterior timber tally desk shelf with painted steel brackets.
	lb.cutHeartwood.AddBox(winX0-0.12, winX1+0.12, counterY-0.06, counterY+0.02, wallZ1+0.04, wallZ1+0.44)
	for _, bx := range []float64{winX0 + 0.12, winX1 - 0.12} {
		lb.paintedSteel.AddBeam([3]float64{bx, counterY - 0.34, wallZ1 + 0.02}, [3]float64{bx, counterY - 0.05, wallZ1 + 0.38}, 0.045, 0.045)
	}

	// 4. Side entry door on the +X wall with steel strap hinges and handle.
	doorZ0 := wallZ0 + (wallZ1-wallZ0)*0.22
	doorZ1 := doorZ0 + min(0.92, (wallZ1-wallZ0)*0.56)
	doorTopY := min(backEaveY-0.14, padH+1.98)
	lb.cutHeartwood.AddBox(wallX1-0.02, wallX1+0.06, padH+0.02, doorTopY, doorZ0, doorZ1)
	lb.polyStrap.AddBox(wallX1+0.04, wallX1+0.09, padH+0.95, padH+1.12, doorZ1-0.14, doorZ1-0.08)
	lb.paintedSteel.AddBox(wallX1+0.04, wallX1+0.08, padH+0.44, padH+0.50, doorZ0+0.04, doorZ0+0.34)
	lb.paintedSteel.AddBox(wallX1+0.04, wallX1+0.08, doorTopY-0.46, doorTopY-0.40, doorZ0+0.04, doorZ0+0.34)

	// 5. Sloped corrugated galvanized tin roof with generous front awning overhang.
	roofX0, roofX1 := -hw, hw
	roofZ0, roofZ1 := -hd*0.96, hd*0.96
	for _, rx := range []float64{wallX0 + 0.12, 0, wallX1 - 0.12} {
		lb.paintedSteel.AddBeam([3]float64{rx, backEaveY - 0.06, roofZ0 + 0.06}, [3]float64{rx, h - 0.06, roofZ1 - 0.06}, 0.07, 0.09)
	}
	lmbyAddCorrugatedRoofX(lb, roofX0, roofX1, roofZ0, roofZ1, backEaveY, h, 14)

	// 6. Exterior yard floodlight mounted under the front roof overhang + stacked sample boards.
	lmbyAddFloodlight(lb, 0, frontEaveY-0.14, wallZ1+0.36, 0.34, 0.15, 0.16)
	stackX := wallX0 - 0.14
	for i := range 4 {
		by := padH + float64(i)*0.07
		lb.kilnPlank.AddBox(stackX-0.22, stackX+0.12, by, by+0.055, wallZ0+0.12, wallZ1-rng.RangeF(0.05, 0.25))
	}
}

// ============================================================================
// Preset 8: lumberyard-bay
// Complete composed industrial lumberyard storage and loading bay: concrete yard
// slab, corner safety bollards, cantilever plank rack, steel log crib, overhead
// gantry hoist, strapped lumber pallet, crosscut sawbuck, and tall floodlight mast.
// ============================================================================

func lmbyMergeSub(dst, src *lmbyBuilders, ox, oy, oz float64) {
	mergeOne := func(d, s *lmbyMeshBuilder) {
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
	mergeOne(&dst.coniferBark, &src.coniferBark)
	mergeOne(&dst.cutHeartwood, &src.cutHeartwood)
	mergeOne(&dst.kilnPlank, &src.kilnPlank)
	mergeOne(&dst.paintedSteel, &src.paintedSteel)
	mergeOne(&dst.galvanizedTin, &src.galvanizedTin)
	mergeOne(&dst.polyStrap, &src.polyStrap)
	mergeOne(&dst.sawdustPile, &src.sawdustPile)
	mergeOne(&dst.floodlightLamp, &src.floodlightLamp)
	mergeOne(&dst.concretePad, &src.concretePad)
}

func lmbyBuildLumberyardBay(lb *lmbyBuilders, w, d, h float64, rng *lmbyRNG) {
	hw, hd := w*0.5, d*0.5
	slabH := 0.16

	// 1. Grounded brushed concrete yard slab with corner painted-steel safety bollards.
	lb.concretePad.AddBox(-hw, hw, 0, slabH, -hd, hd)
	for _, bx := range []float64{-hw + 0.32, hw - 0.32} {
		for _, bz := range []float64{-hd + 0.32, hd - 0.32} {
			lb.paintedSteel.AddCylinderY(bx, bz, slabH, slabH+0.92, 0.085, 0.085, 10)
			lb.polyStrap.AddCylinderY(bx, bz, slabH+0.68, slabH+0.80, 0.09, 0.09, 10)
		}
	}

	place := func(ox, oy, oz float64, build func(sub *lmbyBuilders)) {
		var sub lmbyBuilders
		build(&sub)
		lmbyMergeSub(lb, &sub, ox, oy, oz)
	}

	// 2. Rear-left: cantilever plank drying rack loaded with kiln-dried lumber.
	place(-hw*0.44, slabH, -hd*0.54, func(sub *lmbyBuilders) {
		lmbyBuildPlankRack(sub, w*0.44, d*0.26, min(3.3, h*0.64), rng)
	})

	// 3. Front-left: steel-stanchion log crib stacked with debarked conifer logs.
	place(-hw*0.46, slabH, hd*0.36, func(sub *lmbyBuilders) {
		lmbyBuildLogCrib(sub, w*0.38, d*0.24, min(2.0, h*0.40), rng)
	})

	// 4. Center-right: overhead A-frame gantry hoist spanning the loading lane.
	place(hw*0.34, slabH, -hd*0.18, func(sub *lmbyBuilders) {
		lmbyBuildGantryHoist(sub, w*0.46, d*0.32, min(4.5, h*0.84), rng)
	})

	// 5. Front-right: strapped lumber pallet staged for forklift pickup.
	place(hw*0.24, slabH, hd*0.52, func(sub *lmbyBuilders) {
		lmbyBuildLumberPallet(sub, w*0.22, d*0.16, min(1.35, h*0.26), rng)
	})

	// 6. Front-far-right: crosscut sawbuck horse and golden sawdust work zone.
	place(hw*0.66, slabH, hd*0.48, func(sub *lmbyBuilders) {
		lmbyBuildSawbuckHorse(sub, w*0.18, d*0.16, min(1.4, h*0.28), rng)
	})

	// 7. Back-right corner: tall painted-steel yard floodlight mast with twin emissive heads.
	mastX := hw * 0.84
	mastZ := -hd * 0.78
	lb.concretePad.AddBox(mastX-0.34, mastX+0.34, slabH, slabH+0.32, mastZ-0.34, mastZ+0.34)
	lb.paintedSteel.AddCylinderY(mastX, mastZ, slabH+0.30, h-0.18, 0.11, 0.075, 10)
	// Crossbar at top of mast carrying twin floodlights aimed into the bay.
	lb.galvanizedTin.AddBox(mastX-0.55, mastX+0.55, h-0.24, h-0.14, mastZ-0.06, mastZ+0.06)
	lmbyAddFloodlight(lb, mastX-0.34, h-0.12, mastZ+0.10, 0.38, 0.18, 0.18)
	lmbyAddFloodlight(lb, mastX+0.34, h-0.12, mastZ+0.10, 0.38, 0.18, 0.18)
}
