package scenebookstoregen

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

// Supported procedural vintage bookstore, coffee-roastery, and antique shop prop presets for BuildBookstore.
const (
	BookstoreTypeBookIsland     = "book-island"
	BookstoreTypeEspressoBar    = "espresso-bar"
	BookstoreTypeAntiqueCurio   = "antique-curio"
	BookstoreTypeReadingNook    = "reading-nook"
	BookstoreTypeVinylRack      = "vinyl-rack"
	BookstoreTypeCashCounter    = "cash-counter"
	BookstoreTypeLadderShelving = "ladder-shelving"
	BookstoreTypeCozyBookshop   = "cozy-bookshop"
)

// Supported vintage bookstore and coffee-roastery material and lighting styles for BuildBookstore.
const (
	BookstoreStyleLondonWalnut  = "london-walnut"
	BookstoreStyleParisianCream = "parisian-cream"
	BookstoreStyleNordicBirch   = "nordic-birch"
	BookstoreStyleMidnightCafe  = "midnight-cafe"
)

// Default parameters for procedural vintage bookstore and coffee-roastery prop generation.
const (
	DefaultBookstoreType  = BookstoreTypeBookIsland
	DefaultBookstoreStyle = BookstoreStyleLondonWalnut
	DefaultBookstoreSeed  = int64(1)
)

// BookstoreTypes returns all 8 supported vintage bookstore preset names in canonical order.
func BookstoreTypes() []string {
	return []string{
		BookstoreTypeBookIsland,
		BookstoreTypeEspressoBar,
		BookstoreTypeAntiqueCurio,
		BookstoreTypeReadingNook,
		BookstoreTypeVinylRack,
		BookstoreTypeCashCounter,
		BookstoreTypeLadderShelving,
		BookstoreTypeCozyBookshop,
	}
}

// BookstoreStyles returns all 4 supported vintage bookstore style names in canonical order.
func BookstoreStyles() []string {
	return []string{
		BookstoreStyleLondonWalnut,
		BookstoreStyleParisianCream,
		BookstoreStyleNordicBirch,
		BookstoreStyleMidnightCafe,
	}
}

// BookstoreOptions configures procedural vintage bookstore, coffee-roastery, and antique shop prop generation.
// Generated assets rest flush on Y = 0 with deterministic geometry, UVs, outward unit normals,
// tangents, and multi-material PBR slots.
type BookstoreOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// BookstoreReport summarizes a generated procedural bookstore or coffee-roastery prop asset.
type BookstoreReport struct {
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

type bkstMatDef struct {
	color       math3d.Vec4
	roughness   float32
	metallic    float32
	emissive    math3d.Vec3
	alphaMode   render3d.AlphaMode
	doubleSided bool
}

type bkstPalette struct {
	walnutWood      bkstMatDef
	trimWood        bkstMatDef
	polishedBrass   bkstMatDef
	chromeSteel     bkstMatDef
	stitchedLeather bkstMatDef
	marbleCounter   bkstMatDef
	ceramicCream    bkstMatDef
	bookCrimson     bkstMatDef
	bookNavy        bkstMatDef
	bookForest      bkstMatDef
	bookOchre       bkstMatDef
	chalkboardSlate bkstMatDef
	cabinetGlass    bkstMatDef
	lampGlow        bkstMatDef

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

type bkstDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func bkstDefaultDims(preset string) (bkstDefaults, bool) {
	switch preset {
	case BookstoreTypeBookIsland:
		return bkstDefaults{Width: 2.10, Depth: 1.35, Height: 1.38}, true
	case BookstoreTypeEspressoBar:
		return bkstDefaults{Width: 2.40, Depth: 0.92, Height: 1.68}, true
	case BookstoreTypeAntiqueCurio:
		return bkstDefaults{Width: 1.32, Depth: 0.56, Height: 2.28}, true
	case BookstoreTypeReadingNook:
		return bkstDefaults{Width: 1.95, Depth: 1.35, Height: 1.72}, true
	case BookstoreTypeVinylRack:
		return bkstDefaults{Width: 1.56, Depth: 0.68, Height: 1.18}, true
	case BookstoreTypeCashCounter:
		return bkstDefaults{Width: 2.05, Depth: 0.90, Height: 2.24}, true
	case BookstoreTypeLadderShelving:
		return bkstDefaults{Width: 3.10, Depth: 0.88, Height: 3.05}, true
	case BookstoreTypeCozyBookshop:
		return bkstDefaults{Width: 6.40, Depth: 5.20, Height: 3.15}, true
	default:
		return bkstDefaults{}, false
	}
}

func bkstResolvePalette(style string) (bkstPalette, bool) {
	switch style {
	case BookstoreStyleLondonWalnut:
		return bkstPalette{
			walnutWood:      bkstMatDef{color: math3d.Vec4{X: 0.24, Y: 0.14, Z: 0.08, W: 1}, roughness: 0.52, metallic: 0.02},
			trimWood:        bkstMatDef{color: math3d.Vec4{X: 0.36, Y: 0.22, Z: 0.12, W: 1}, roughness: 0.58, metallic: 0.02},
			polishedBrass:   bkstMatDef{color: math3d.Vec4{X: 0.86, Y: 0.68, Z: 0.28, W: 1}, roughness: 0.22, metallic: 0.94},
			chromeSteel:     bkstMatDef{color: math3d.Vec4{X: 0.84, Y: 0.85, Z: 0.87, W: 1}, roughness: 0.16, metallic: 0.96},
			stitchedLeather: bkstMatDef{color: math3d.Vec4{X: 0.34, Y: 0.13, Z: 0.09, W: 1}, roughness: 0.48, metallic: 0.03},
			marbleCounter:   bkstMatDef{color: math3d.Vec4{X: 0.88, Y: 0.86, Z: 0.82, W: 1}, roughness: 0.28, metallic: 0.02},
			ceramicCream:    bkstMatDef{color: math3d.Vec4{X: 0.91, Y: 0.87, Z: 0.78, W: 1}, roughness: 0.36, metallic: 0.01},
			bookCrimson:     bkstMatDef{color: math3d.Vec4{X: 0.56, Y: 0.12, Z: 0.14, W: 1}, roughness: 0.76, metallic: 0.02},
			bookNavy:        bkstMatDef{color: math3d.Vec4{X: 0.13, Y: 0.20, Z: 0.36, W: 1}, roughness: 0.76, metallic: 0.02},
			bookForest:      bkstMatDef{color: math3d.Vec4{X: 0.11, Y: 0.34, Z: 0.21, W: 1}, roughness: 0.62, metallic: 0.03},
			bookOchre:       bkstMatDef{color: math3d.Vec4{X: 0.72, Y: 0.52, Z: 0.22, W: 1}, roughness: 0.78, metallic: 0.02},
			chalkboardSlate: bkstMatDef{color: math3d.Vec4{X: 0.13, Y: 0.15, Z: 0.16, W: 1}, roughness: 0.88, metallic: 0.04},
			cabinetGlass:    bkstMatDef{color: math3d.Vec4{X: 0.84, Y: 0.92, Z: 0.90, W: 0.32}, roughness: 0.08, metallic: 0.05, alphaMode: render3d.AlphaBlend, doubleSided: true},
			lampGlow:        bkstMatDef{color: math3d.Vec4{X: 1.00, Y: 0.86, Z: 0.52, W: 1}, roughness: 0.18, metallic: 0.02, emissive: math3d.Vec3{X: 3.60, Y: 2.35, Z: 0.92}},

			skyZenith:  "#2f3845",
			skyHorizon: "#7b6c5c",
			skyGround:  "#241a14",
			ambientHex: "#b89c80",
			fogHex:     "#59483b",
			keyHex:     "#ffebd2",
			rimHex:     "#a4bad4",
			pointHex:   "#ffb763",
			ambInt:     0.52,
			iblInt:     0.64,
			keyInt:     2.10,
			rimInt:     0.78,
			pointInt:   2.60,
			fogDensity: 0.012,
			exposure:   1.04,
		}, true

	case BookstoreStyleParisianCream:
		return bkstPalette{
			walnutWood:      bkstMatDef{color: math3d.Vec4{X: 0.84, Y: 0.79, Z: 0.71, W: 1}, roughness: 0.54, metallic: 0.01},
			trimWood:        bkstMatDef{color: math3d.Vec4{X: 0.56, Y: 0.42, Z: 0.28, W: 1}, roughness: 0.56, metallic: 0.02},
			polishedBrass:   bkstMatDef{color: math3d.Vec4{X: 0.90, Y: 0.77, Z: 0.44, W: 1}, roughness: 0.20, metallic: 0.92},
			chromeSteel:     bkstMatDef{color: math3d.Vec4{X: 0.88, Y: 0.88, Z: 0.90, W: 1}, roughness: 0.14, metallic: 0.95},
			stitchedLeather: bkstMatDef{color: math3d.Vec4{X: 0.64, Y: 0.44, Z: 0.34, W: 1}, roughness: 0.46, metallic: 0.02},
			marbleCounter:   bkstMatDef{color: math3d.Vec4{X: 0.95, Y: 0.93, Z: 0.90, W: 1}, roughness: 0.22, metallic: 0.02},
			ceramicCream:    bkstMatDef{color: math3d.Vec4{X: 0.96, Y: 0.94, Z: 0.89, W: 1}, roughness: 0.30, metallic: 0.01},
			bookCrimson:     bkstMatDef{color: math3d.Vec4{X: 0.72, Y: 0.34, Z: 0.38, W: 1}, roughness: 0.74, metallic: 0.01},
			bookNavy:        bkstMatDef{color: math3d.Vec4{X: 0.26, Y: 0.40, Z: 0.58, W: 1}, roughness: 0.74, metallic: 0.01},
			bookForest:      bkstMatDef{color: math3d.Vec4{X: 0.34, Y: 0.52, Z: 0.42, W: 1}, roughness: 0.64, metallic: 0.02},
			bookOchre:       bkstMatDef{color: math3d.Vec4{X: 0.84, Y: 0.69, Z: 0.40, W: 1}, roughness: 0.74, metallic: 0.01},
			chalkboardSlate: bkstMatDef{color: math3d.Vec4{X: 0.20, Y: 0.22, Z: 0.24, W: 1}, roughness: 0.84, metallic: 0.03},
			cabinetGlass:    bkstMatDef{color: math3d.Vec4{X: 0.90, Y: 0.94, Z: 0.96, W: 0.28}, roughness: 0.06, metallic: 0.04, alphaMode: render3d.AlphaBlend, doubleSided: true},
			lampGlow:        bkstMatDef{color: math3d.Vec4{X: 1.00, Y: 0.92, Z: 0.72, W: 1}, roughness: 0.16, metallic: 0.02, emissive: math3d.Vec3{X: 3.10, Y: 2.55, Z: 1.55}},

			skyZenith:  "#6e94ba",
			skyHorizon: "#e4d9c9",
			skyGround:  "#746555",
			ambientHex: "#dfd3c4",
			fogHex:     "#d8ccbe",
			keyHex:     "#fff5e6",
			rimHex:     "#c7ddf2",
			pointHex:   "#ffd499",
			ambInt:     0.64,
			iblInt:     0.78,
			keyInt:     2.30,
			rimInt:     0.82,
			pointInt:   1.95,
			fogDensity: 0.008,
			exposure:   1.06,
		}, true

	case BookstoreStyleNordicBirch:
		return bkstPalette{
			walnutWood:      bkstMatDef{color: math3d.Vec4{X: 0.76, Y: 0.63, Z: 0.46, W: 1}, roughness: 0.60, metallic: 0.01},
			trimWood:        bkstMatDef{color: math3d.Vec4{X: 0.86, Y: 0.78, Z: 0.64, W: 1}, roughness: 0.64, metallic: 0.01},
			polishedBrass:   bkstMatDef{color: math3d.Vec4{X: 0.80, Y: 0.69, Z: 0.44, W: 1}, roughness: 0.34, metallic: 0.86},
			chromeSteel:     bkstMatDef{color: math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.82, W: 1}, roughness: 0.26, metallic: 0.92},
			stitchedLeather: bkstMatDef{color: math3d.Vec4{X: 0.60, Y: 0.36, Z: 0.20, W: 1}, roughness: 0.54, metallic: 0.02},
			marbleCounter:   bkstMatDef{color: math3d.Vec4{X: 0.89, Y: 0.90, Z: 0.88, W: 1}, roughness: 0.34, metallic: 0.02},
			ceramicCream:    bkstMatDef{color: math3d.Vec4{X: 0.93, Y: 0.92, Z: 0.88, W: 1}, roughness: 0.42, metallic: 0.01},
			bookCrimson:     bkstMatDef{color: math3d.Vec4{X: 0.68, Y: 0.30, Z: 0.22, W: 1}, roughness: 0.80, metallic: 0.01},
			bookNavy:        bkstMatDef{color: math3d.Vec4{X: 0.22, Y: 0.32, Z: 0.42, W: 1}, roughness: 0.80, metallic: 0.01},
			bookForest:      bkstMatDef{color: math3d.Vec4{X: 0.32, Y: 0.44, Z: 0.35, W: 1}, roughness: 0.74, metallic: 0.01},
			bookOchre:       bkstMatDef{color: math3d.Vec4{X: 0.80, Y: 0.62, Z: 0.28, W: 1}, roughness: 0.80, metallic: 0.01},
			chalkboardSlate: bkstMatDef{color: math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.22, W: 1}, roughness: 0.86, metallic: 0.03},
			cabinetGlass:    bkstMatDef{color: math3d.Vec4{X: 0.88, Y: 0.95, Z: 0.96, W: 0.30}, roughness: 0.08, metallic: 0.04, alphaMode: render3d.AlphaBlend, doubleSided: true},
			lampGlow:        bkstMatDef{color: math3d.Vec4{X: 1.00, Y: 0.89, Z: 0.64, W: 1}, roughness: 0.20, metallic: 0.02, emissive: math3d.Vec3{X: 3.25, Y: 2.40, Z: 1.25}},

			skyZenith:  "#5d7e9e",
			skyHorizon: "#d6dfe4",
			skyGround:  "#5e5a52",
			ambientHex: "#cfd8dc",
			fogHex:     "#c7d2d8",
			keyHex:     "#f7f9ff",
			rimHex:     "#b8d4ec",
			pointHex:   "#ffc980",
			ambInt:     0.60,
			iblInt:     0.76,
			keyInt:     2.25,
			rimInt:     0.90,
			pointInt:   2.10,
			fogDensity: 0.009,
			exposure:   1.05,
		}, true

	case BookstoreStyleMidnightCafe:
		return bkstPalette{
			walnutWood:      bkstMatDef{color: math3d.Vec4{X: 0.14, Y: 0.09, Z: 0.07, W: 1}, roughness: 0.44, metallic: 0.04},
			trimWood:        bkstMatDef{color: math3d.Vec4{X: 0.22, Y: 0.14, Z: 0.10, W: 1}, roughness: 0.50, metallic: 0.04},
			polishedBrass:   bkstMatDef{color: math3d.Vec4{X: 0.82, Y: 0.52, Z: 0.24, W: 1}, roughness: 0.24, metallic: 0.94},
			chromeSteel:     bkstMatDef{color: math3d.Vec4{X: 0.74, Y: 0.76, Z: 0.80, W: 1}, roughness: 0.18, metallic: 0.96},
			stitchedLeather: bkstMatDef{color: math3d.Vec4{X: 0.18, Y: 0.12, Z: 0.11, W: 1}, roughness: 0.42, metallic: 0.04},
			marbleCounter:   bkstMatDef{color: math3d.Vec4{X: 0.26, Y: 0.28, Z: 0.30, W: 1}, roughness: 0.22, metallic: 0.05},
			ceramicCream:    bkstMatDef{color: math3d.Vec4{X: 0.84, Y: 0.78, Z: 0.68, W: 1}, roughness: 0.36, metallic: 0.02},
			bookCrimson:     bkstMatDef{color: math3d.Vec4{X: 0.48, Y: 0.10, Z: 0.16, W: 1}, roughness: 0.72, metallic: 0.02},
			bookNavy:        bkstMatDef{color: math3d.Vec4{X: 0.10, Y: 0.18, Z: 0.34, W: 1}, roughness: 0.72, metallic: 0.02},
			bookForest:      bkstMatDef{color: math3d.Vec4{X: 0.08, Y: 0.30, Z: 0.22, W: 1}, roughness: 0.56, metallic: 0.04},
			bookOchre:       bkstMatDef{color: math3d.Vec4{X: 0.66, Y: 0.44, Z: 0.18, W: 1}, roughness: 0.74, metallic: 0.02},
			chalkboardSlate: bkstMatDef{color: math3d.Vec4{X: 0.09, Y: 0.10, Z: 0.12, W: 1}, roughness: 0.88, metallic: 0.05},
			cabinetGlass:    bkstMatDef{color: math3d.Vec4{X: 0.72, Y: 0.82, Z: 0.88, W: 0.34}, roughness: 0.06, metallic: 0.06, alphaMode: render3d.AlphaBlend, doubleSided: true},
			lampGlow:        bkstMatDef{color: math3d.Vec4{X: 1.00, Y: 0.74, Z: 0.34, W: 1}, roughness: 0.16, metallic: 0.02, emissive: math3d.Vec3{X: 4.40, Y: 2.30, Z: 0.68}},

			skyZenith:  "#0d1424",
			skyHorizon: "#27334a",
			skyGround:  "#100d0c",
			ambientHex: "#4d5e7a",
			fogHex:     "#1d2433",
			keyHex:     "#a8c0e6",
			rimHex:     "#ffae5c",
			pointHex:   "#ff9d3b",
			ambInt:     0.38,
			iblInt:     0.52,
			keyInt:     1.55,
			rimInt:     1.10,
			pointInt:   3.40,
			fogDensity: 0.018,
			exposure:   1.02,
		}, true

	default:
		return bkstPalette{}, false
	}
}

type bkstNormalized struct {
	preset  string
	style   string
	width   float64
	depth   float64
	height  float64
	defDims bkstDefaults
	seed    int64
	palette bkstPalette
}

func bkstNormalizeOptions(opts BookstoreOptions) (bkstNormalized, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultBookstoreType
	}
	defDims, ok := bkstDefaultDims(preset)
	if !ok {
		return bkstNormalized{}, fmt.Errorf("unknown bookstore type %q (supported: %s)", opts.Type, strings.Join(BookstoreTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultBookstoreStyle
	}
	pal, ok := bkstResolvePalette(style)
	if !ok {
		return bkstNormalized{}, fmt.Errorf("unknown bookstore style %q (supported: %s)", opts.Style, strings.Join(BookstoreStyles(), ", "))
	}

	width := opts.Width
	if width < 0 || math.IsNaN(width) || math.IsInf(width, 0) {
		return bkstNormalized{}, fmt.Errorf("width must be > 0, got %v", opts.Width)
	}
	if width == 0 {
		width = defDims.Width
	}

	depth := opts.Depth
	if depth < 0 || math.IsNaN(depth) || math.IsInf(depth, 0) {
		return bkstNormalized{}, fmt.Errorf("depth must be > 0, got %v", opts.Depth)
	}
	if depth == 0 {
		depth = defDims.Depth
	}

	height := opts.Height
	if height < 0 || math.IsNaN(height) || math.IsInf(height, 0) {
		return bkstNormalized{}, fmt.Errorf("height must be > 0, got %v", opts.Height)
	}
	if height == 0 {
		height = defDims.Height
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultBookstoreSeed
	}

	return bkstNormalized{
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

// bkstRNG is a deterministic xorshift64* PRNG for repeatable procedural variation.
type bkstRNG struct {
	state uint64
}

func bkstNewRNG(seed int64) *bkstRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &bkstRNG{state: s}
}

func (r *bkstRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *bkstRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *bkstRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

func (r *bkstRNG) IntN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// bkstMeshBuilder accumulates indexed triangle geometry with world-scale UVs and outward unit normals.
type bkstMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func bkstNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func bkstCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func bkstSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func bkstClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func bkstTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *bkstMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *bkstMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := bkstNormalize3(n)
	i0 := b.AddVertex(p0, nn, bkstTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, bkstTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, bkstTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *bkstMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := bkstNormalize3(n)
	i0 := b.AddVertex(p0, nn, bkstTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, bkstTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, bkstTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, bkstTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

func (b *bkstMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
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

func (b *bkstMeshBuilder) AddFrustumBox(cx, cz, y0, y1, wBot, dBot, wTop, dTop float64) {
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

	nF := bkstCross3(bkstSub3(b11, b01), bkstSub3(t01, b01))
	nB := bkstCross3(bkstSub3(b00, b10), bkstSub3(t10, b10))
	nR := bkstCross3(bkstSub3(b10, b11), bkstSub3(t11, b11))
	nL := bkstCross3(bkstSub3(b01, b00), bkstSub3(t00, b00))

	b.AddQuad(b01, b11, t11, t01, nF)
	b.AddQuad(b10, b00, t00, t10, nB)
	b.AddQuad(b11, b10, t10, t11, nR)
	b.AddQuad(b00, b01, t01, t00, nL)
}

func (b *bkstMeshBuilder) AddOrientedBox(center, size [3]float64, pitch, yaw, roll float64) {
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

func (b *bkstMeshBuilder) AddCylinderY(cx, cz, y0, y1, rBot, rTop float64, segs int) {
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

		n0 := bkstNormalize3([3]float64{c0, slope, s0})
		n1 := bkstNormalize3([3]float64{c1, slope, s1})

		if rBot > 1e-7 && rTop > 1e-7 {
			i0 := b.AddVertex(pb0, n0, bkstTriplanarUV(pb0, n0))
			i1 := b.AddVertex(pt0, n0, bkstTriplanarUV(pt0, n0))
			i2 := b.AddVertex(pt1, n1, bkstTriplanarUV(pt1, n1))
			i3 := b.AddVertex(pb1, n1, bkstTriplanarUV(pb1, n1))
			b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
		} else if rBot > 1e-7 {
			nm := bkstNormalize3([3]float64{0.5 * (c0 + c1), slope, 0.5 * (s0 + s1)})
			b.AddTri(pb0, pt0, pb1, nm)
		} else {
			nm := bkstNormalize3([3]float64{0.5 * (c0 + c1), slope, 0.5 * (s0 + s1)})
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

func (b *bkstMeshBuilder) AddCylinderX(x0, x1, cy, cz, r float64, segs int) {
	if x1 <= x0+1e-7 || r <= 1e-7 || segs < 3 {
		return
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		pl0 := [3]float64{x0, cy + r*c0, cz + r*s0}
		pl1 := [3]float64{x0, cy + r*c1, cz + r*s1}
		pr0 := [3]float64{x1, cy + r*c0, cz + r*s0}
		pr1 := [3]float64{x1, cy + r*c1, cz + r*s1}

		n0 := bkstNormalize3([3]float64{0, c0, s0})
		n1 := bkstNormalize3([3]float64{0, c1, s1})

		i0 := b.AddVertex(pl0, n0, bkstTriplanarUV(pl0, n0))
		i1 := b.AddVertex(pl1, n1, bkstTriplanarUV(pl1, n1))
		i2 := b.AddVertex(pr1, n1, bkstTriplanarUV(pr1, n1))
		i3 := b.AddVertex(pr0, n0, bkstTriplanarUV(pr0, n0))
		b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)

		b.AddTri([3]float64{x1, cy, cz}, pr0, pr1, [3]float64{1, 0, 0})
		b.AddTri([3]float64{x0, cy, cz}, pl1, pl0, [3]float64{-1, 0, 0})
	}
}

func (b *bkstMeshBuilder) AddCylinderZ(cx, cy, z0, z1, r float64, segs int) {
	if z1 <= z0+1e-7 || r <= 1e-7 || segs < 3 {
		return
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		pb0 := [3]float64{cx + r*c0, cy + r*s0, z0}
		pb1 := [3]float64{cx + r*c1, cy + r*s1, z0}
		pf0 := [3]float64{cx + r*c0, cy + r*s0, z1}
		pf1 := [3]float64{cx + r*c1, cy + r*s1, z1}

		n0 := bkstNormalize3([3]float64{c0, s0, 0})
		n1 := bkstNormalize3([3]float64{c1, s1, 0})

		i0 := b.AddVertex(pb0, n0, bkstTriplanarUV(pb0, n0))
		i1 := b.AddVertex(pf0, n0, bkstTriplanarUV(pf0, n0))
		i2 := b.AddVertex(pf1, n1, bkstTriplanarUV(pf1, n1))
		i3 := b.AddVertex(pb1, n1, bkstTriplanarUV(pb1, n1))
		b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)

		b.AddTri([3]float64{cx, cy, z1}, pf0, pf1, [3]float64{0, 0, 1})
		b.AddTri([3]float64{cx, cy, z0}, pb1, pb0, [3]float64{0, 0, -1})
	}
}

func (b *bkstMeshBuilder) AddRingY(cx, cz, y0, y1, rInner, rOuter float64, segs int) {
	if y1 <= y0+1e-7 || rOuter <= rInner+1e-7 || rInner <= 1e-7 || segs < 3 {
		return
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		ob0 := [3]float64{cx + rOuter*c0, y0, cz + rOuter*s0}
		ob1 := [3]float64{cx + rOuter*c1, y0, cz + rOuter*s1}
		ot0 := [3]float64{cx + rOuter*c0, y1, cz + rOuter*s0}
		ot1 := [3]float64{cx + rOuter*c1, y1, cz + rOuter*s1}

		ib0 := [3]float64{cx + rInner*c0, y0, cz + rInner*s0}
		ib1 := [3]float64{cx + rInner*c1, y0, cz + rInner*s1}
		it0 := [3]float64{cx + rInner*c0, y1, cz + rInner*s0}
		it1 := [3]float64{cx + rInner*c1, y1, cz + rInner*s1}

		no0 := [3]float64{c0, 0, s0}
		no1 := [3]float64{c1, 0, s1}
		ni0 := [3]float64{-c0, 0, -s0}
		ni1 := [3]float64{-c1, 0, -s1}

		i0 := b.AddVertex(ob0, no0, bkstTriplanarUV(ob0, no0))
		i1 := b.AddVertex(ot0, no0, bkstTriplanarUV(ot0, no0))
		i2 := b.AddVertex(ot1, no1, bkstTriplanarUV(ot1, no1))
		i3 := b.AddVertex(ob1, no1, bkstTriplanarUV(ob1, no1))
		b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)

		j0 := b.AddVertex(ib0, ni0, bkstTriplanarUV(ib0, ni0))
		j1 := b.AddVertex(ib1, ni1, bkstTriplanarUV(ib1, ni1))
		j2 := b.AddVertex(it1, ni1, bkstTriplanarUV(it1, ni1))
		j3 := b.AddVertex(it0, ni0, bkstTriplanarUV(it0, ni0))
		b.Idx = append(b.Idx, j0, j1, j2, j0, j2, j3)

		b.AddQuad(it0, it1, ot1, ot0, [3]float64{0, 1, 0})
		b.AddQuad(ob0, ob1, ib1, ib0, [3]float64{0, -1, 0})
	}
}

func (b *bkstMeshBuilder) AddSphere(cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 || segs < 4 || rings < 3 {
		return
	}
	for r := range rings {
		v0 := math.Pi * float64(r) / float64(rings)
		v1 := math.Pi * float64(r+1) / float64(rings)
		sv0, cv0 := math.Sin(v0), math.Cos(v0)
		sv1, cv1 := math.Sin(v1), math.Cos(v1)

		for s := range segs {
			u0 := 2.0 * math.Pi * float64(s) / float64(segs)
			u1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			su0, cu0 := math.Sin(u0), math.Cos(u0)
			su1, cu1 := math.Sin(u1), math.Cos(u1)

			pt := func(sv, cv, su, cu float64) ([3]float64, [3]float64) {
				p := [3]float64{cx + rx*sv*cu, cy + ry*cv, cz + rz*sv*su}
				n := bkstNormalize3([3]float64{sv * cu / rx, cv / ry, sv * su / rz})
				return p, n
			}
			p00, n00 := pt(sv0, cv0, su0, cu0)
			p10, n10 := pt(sv0, cv0, su1, cu1)
			p01, n01 := pt(sv1, cv1, su0, cu0)
			p11, n11 := pt(sv1, cv1, su1, cu1)

			if r == 0 {
				i0 := b.AddVertex(p00, n00, bkstTriplanarUV(p00, n00))
				i1 := b.AddVertex(p11, n11, bkstTriplanarUV(p11, n11))
				i2 := b.AddVertex(p01, n01, bkstTriplanarUV(p01, n01))
				b.Idx = append(b.Idx, i0, i1, i2)
			} else if r == rings-1 {
				i0 := b.AddVertex(p00, n00, bkstTriplanarUV(p00, n00))
				i1 := b.AddVertex(p10, n10, bkstTriplanarUV(p10, n10))
				i2 := b.AddVertex(p01, n01, bkstTriplanarUV(p01, n01))
				b.Idx = append(b.Idx, i0, i1, i2)
			} else {
				i0 := b.AddVertex(p00, n00, bkstTriplanarUV(p00, n00))
				i1 := b.AddVertex(p10, n10, bkstTriplanarUV(p10, n10))
				i2 := b.AddVertex(p11, n11, bkstTriplanarUV(p11, n11))
				i3 := b.AddVertex(p01, n01, bkstTriplanarUV(p01, n01))
				b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
			}
		}
	}
}

func (b *bkstMeshBuilder) AddDomeY(cx, yBase, cz, radius, height float64, segs, rings int) {
	if radius <= 1e-7 || height <= 1e-7 || segs < 4 || rings < 2 {
		return
	}
	for r := range rings {
		t0 := 0.5 * math.Pi * float64(r) / float64(rings)
		t1 := 0.5 * math.Pi * float64(r+1) / float64(rings)
		r0, y0 := radius*math.Cos(t0), yBase+height*math.Sin(t0)
		r1, y1 := radius*math.Cos(t1), yBase+height*math.Sin(t1)
		s0, c0 := math.Sin(t0), math.Cos(t0)
		s1, c1 := math.Sin(t1), math.Cos(t1)

		for s := range segs {
			a0 := 2.0 * math.Pi * float64(s) / float64(segs)
			a1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			ca0, sa0 := math.Cos(a0), math.Sin(a0)
			ca1, sa1 := math.Cos(a1), math.Sin(a1)

			p00 := [3]float64{cx + r0*ca0, y0, cz + r0*sa0}
			p10 := [3]float64{cx + r0*ca1, y0, cz + r0*sa1}
			p01 := [3]float64{cx + r1*ca0, y1, cz + r1*sa0}
			p11 := [3]float64{cx + r1*ca1, y1, cz + r1*sa1}

			n00 := bkstNormalize3([3]float64{c0 * ca0 / radius, s0 / height, c0 * sa0 / radius})
			n10 := bkstNormalize3([3]float64{c0 * ca1 / radius, s0 / height, c0 * sa1 / radius})
			n01 := bkstNormalize3([3]float64{c1 * ca0 / radius, s1 / height, c1 * sa0 / radius})
			n11 := bkstNormalize3([3]float64{c1 * ca1 / radius, s1 / height, c1 * sa1 / radius})

			if r == rings-1 {
				i0 := b.AddVertex(p00, n00, bkstTriplanarUV(p00, n00))
				i1 := b.AddVertex(p01, [3]float64{0, 1, 0}, bkstTriplanarUV(p01, [3]float64{0, 1, 0}))
				i2 := b.AddVertex(p10, n10, bkstTriplanarUV(p10, n10))
				b.Idx = append(b.Idx, i0, i1, i2)
			} else {
				i0 := b.AddVertex(p00, n00, bkstTriplanarUV(p00, n00))
				i1 := b.AddVertex(p01, n01, bkstTriplanarUV(p01, n01))
				i2 := b.AddVertex(p11, n11, bkstTriplanarUV(p11, n11))
				i3 := b.AddVertex(p10, n10, bkstTriplanarUV(p10, n10))
				b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
			}
		}
	}
}

// addLatheY revolves a (radius, y) profile around the vertical axis at (cx, cz).
func (b *bkstMeshBuilder) AddLatheY(cx, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for k := 0; k < len(profile)-1; k++ {
		r0, y0 := profile[k][0], profile[k][1]
		r1, y1 := profile[k+1][0], profile[k+1][1]
		dy := y1 - y0
		if math.Abs(dy) < 1e-7 && math.Abs(r1-r0) < 1e-7 {
			continue
		}
		dr := r0 - r1
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			pb0 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
			pb1 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
			pt0 := [3]float64{cx + r1*c0, y1, cz + r1*s0}
			pt1 := [3]float64{cx + r1*c1, y1, cz + r1*s1}

			n0 := bkstNormalize3([3]float64{dy * c0, dr, dy * s0})
			n1 := bkstNormalize3([3]float64{dy * c1, dr, dy * s1})

			if r0 > 1e-7 && r1 > 1e-7 {
				i0 := b.AddVertex(pb0, n0, bkstTriplanarUV(pb0, n0))
				i1 := b.AddVertex(pt0, n0, bkstTriplanarUV(pt0, n0))
				i2 := b.AddVertex(pt1, n1, bkstTriplanarUV(pt1, n1))
				i3 := b.AddVertex(pb1, n1, bkstTriplanarUV(pb1, n1))
				b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
			} else if r0 > 1e-7 {
				nm := bkstNormalize3([3]float64{dy * 0.5 * (c0 + c1), dr, dy * 0.5 * (s0 + s1)})
				b.AddTri(pb0, pt0, pb1, nm)
			} else if r1 > 1e-7 {
				nm := bkstNormalize3([3]float64{dy * 0.5 * (c0 + c1), dr, dy * 0.5 * (s0 + s1)})
				b.AddTri(pt0, pt1, pb0, nm)
			}
		}
	}
	if rBot := profile[0][0]; rBot > 1e-7 {
		yBot := profile[0][1]
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + rBot*math.Cos(a0), yBot, cz + rBot*math.Sin(a0)}
			p1 := [3]float64{cx + rBot*math.Cos(a1), yBot, cz + rBot*math.Sin(a1)}
			b.AddTri([3]float64{cx, yBot, cz}, p0, p1, [3]float64{0, -1, 0})
		}
	}
	if rTop := profile[len(profile)-1][0]; rTop > 1e-7 {
		yTop := profile[len(profile)-1][1]
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + rTop*math.Cos(a0), yTop, cz + rTop*math.Sin(a0)}
			p1 := [3]float64{cx + rTop*math.Cos(a1), yTop, cz + rTop*math.Sin(a1)}
			b.AddTri([3]float64{cx, yTop, cz}, p1, p0, [3]float64{0, 1, 0})
		}
	}
}

func (b *bkstMeshBuilder) Translate(dx, dy, dz float64) {
	fdx, fdy, fdz := float32(dx), float32(dy), float32(dz)
	for i := range b.Pos {
		b.Pos[i].X += fdx
		b.Pos[i].Y += fdy
		b.Pos[i].Z += fdz
	}
}

func (b *bkstMeshBuilder) RotateY(yaw float64) {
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

func (b *bkstMeshBuilder) InternalAppendFrom(src *bkstMeshBuilder) {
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

func (b *bkstMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)

		n := bkstNormalize3([3]float64{
			float64(b.Nrm[i].X) * invX,
			float64(b.Nrm[i].Y) * invY,
			float64(b.Nrm[i].Z) * invZ,
		})
		b.Nrm[i] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	}
}

type bkstBuilderSet struct {
	walnutWood      bkstMeshBuilder
	trimWood        bkstMeshBuilder
	polishedBrass   bkstMeshBuilder
	chromeSteel     bkstMeshBuilder
	stitchedLeather bkstMeshBuilder
	marbleCounter   bkstMeshBuilder
	ceramicCream    bkstMeshBuilder
	bookCrimson     bkstMeshBuilder
	bookNavy        bkstMeshBuilder
	bookForest      bkstMeshBuilder
	bookOchre       bkstMeshBuilder
	chalkboardSlate bkstMeshBuilder
	cabinetGlass    bkstMeshBuilder
	lampGlow        bkstMeshBuilder
}

func bkstAllBuilders(bs *bkstBuilderSet) []*bkstMeshBuilder {
	return []*bkstMeshBuilder{
		&bs.walnutWood,
		&bs.trimWood,
		&bs.polishedBrass,
		&bs.chromeSteel,
		&bs.stitchedLeather,
		&bs.marbleCounter,
		&bs.ceramicCream,
		&bs.bookCrimson,
		&bs.bookNavy,
		&bs.bookForest,
		&bs.bookOchre,
		&bs.chalkboardSlate,
		&bs.cabinetGlass,
		&bs.lampGlow,
	}
}

func bkstBoundsY(bs *bkstBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range bkstAllBuilders(bs) {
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

func bkstPlaceSubSet(dst, src *bkstBuilderSet, yaw, dx, dy, dz float64) {
	dAll := bkstAllBuilders(dst)
	sAll := bkstAllBuilders(src)
	for i := range sAll {
		if len(sAll[i].Pos) == 0 {
			continue
		}
		sAll[i].RotateY(yaw)
		sAll[i].Translate(dx, dy, dz)
		dAll[i].InternalAppendFrom(sAll[i])
	}
}

func bkstPickBookMat(bs *bkstBuilderSet, idx int) *bkstMeshBuilder {
	switch ((idx % 5) + 5) % 5 {
	case 0:
		return &bs.bookCrimson
	case 1:
		return &bs.bookNavy
	case 2:
		return &bs.bookForest
	case 3:
		return &bs.bookOchre
	default:
		return &bs.stitchedLeather
	}
}

// bkstAddHardcoverStanding adds a standing hardcover book resting at y0 with covers and cream page block.
func bkstAddHardcoverStanding(bs *bkstBuilderSet, cx, y0, cz, thick, height, depth, tiltZ float64, colorIdx int) {
	cover := bkstPickBookMat(bs, colorIdx)
	if math.Abs(tiltZ) < 1e-4 {
		cover.AddBox(cx-thick*0.5, cx+thick*0.5, y0, y0+height, cz-depth*0.5, cz+depth*0.5)
		// Slightly proud spine rib and recessed page block at fore-edge and top.
		bs.ceramicCream.AddBox(cx-thick*0.36, cx+thick*0.36, y0+0.008, y0+height-0.008, cz-depth*0.46, cz+depth*0.48)
		// Subtle brass spine band on taller books.
		if height > 0.21 {
			bs.polishedBrass.AddBox(cx-thick*0.52, cx+thick*0.52, y0+height*0.72, y0+height*0.75, cz+depth*0.48, cz+depth*0.51)
		}
		return
	}
	cy := y0 + height*0.5*math.Cos(tiltZ)
	cover.AddOrientedBox([3]float64{cx, cy, cz}, [3]float64{thick, height, depth}, 0, 0, tiltZ)
	bs.ceramicCream.AddOrientedBox([3]float64{cx, cy, cz + 0.004}, [3]float64{thick * 0.70, height - 0.016, depth * 0.92}, 0, 0, tiltZ)
}

// bkstAddBookStack adds a neat horizontal stack of hardcover books starting at y0.
func bkstAddBookStack(bs *bkstBuilderSet, cx, y0, cz float64, count int, baseW, baseD float64, rng *bkstRNG) float64 {
	y := y0
	for i := range count {
		scale := 1.0 - float64(i)*0.045
		w := baseW * scale * rng.RangeF(0.94, 1.04)
		d := baseD * scale * rng.RangeF(0.94, 1.04)
		h := rng.RangeF(0.026, 0.042)
		yaw := rng.RangeF(-0.14, 0.14)
		cover := bkstPickBookMat(bs, i+rng.IntN(5))

		// Outer cover jacket.
		cover.AddOrientedBox([3]float64{cx, y + h*0.5, cz}, [3]float64{w, h, d}, 0, yaw, 0)
		// Cream page block slightly protruding on three edges.
		bs.ceramicCream.AddOrientedBox([3]float64{cx, y + h*0.5, cz}, [3]float64{w * 0.96, h * 0.72, d * 0.96}, 0, yaw, 0)
		y += h
	}
	return y
}

// bkstAddBookRow packs vertical hardcover books along [x0, x1] resting on y0.
func bkstAddBookRow(bs *bkstBuilderSet, x0, x1, y0, cz, maxH, depth float64, rng *bkstRNG) {
	x := x0 + 0.012
	idx := rng.IntN(5)
	for x < x1-0.06 {
		thick := rng.RangeF(0.026, 0.048)
		if x+thick > x1-0.04 {
			break
		}
		h := maxH * rng.RangeF(0.68, 0.96)
		d := depth * rng.RangeF(0.76, 0.95)
		zOff := (depth - d) * 0.35
		bkstAddHardcoverStanding(bs, x+thick*0.5, y0, cz+zOff, thick, h, d, 0, idx)
		x += thick + 0.003
		idx++
		// Occasional gap with a leaning book.
		if rng.NextF() < 0.09 && x+0.11 < x1 {
			leanH := maxH * rng.RangeF(0.72, 0.88)
			bkstAddHardcoverStanding(bs, x+0.045, y0, cz+0.01, 0.032, leanH, depth*0.86, -0.22, idx)
			x += 0.105
			idx++
		}
	}
}

// bkstAddCeramicMug adds a hollow ceramic mug on a saucer at (cx, y0, cz).
func bkstAddCeramicMug(bs *bkstBuilderSet, cx, y0, cz, scale float64) {
	// Saucer.
	bs.ceramicCream.AddCylinderY(cx, cz, y0, y0+0.010*scale, 0.052*scale, 0.072*scale, 16)
	// Cup body (ring + base).
	cupY0 := y0 + 0.010*scale
	cupY1 := cupY0 + 0.078*scale
	bs.ceramicCream.AddCylinderY(cx, cz, cupY0, cupY0+0.012*scale, 0.032*scale, 0.036*scale, 16)
	bs.ceramicCream.AddRingY(cx, cz, cupY0+0.010*scale, cupY1, 0.031*scale, 0.040*scale, 16)
	// Dark coffee surface inside.
	bs.walnutWood.AddCylinderY(cx, cz, cupY1-0.016*scale, cupY1-0.010*scale, 0.030*scale, 0.030*scale, 14)
	// Handle.
	bs.ceramicCream.AddBox(cx+0.036*scale, cx+0.062*scale, cupY0+0.050*scale, cupY0+0.060*scale, cz-0.006*scale, cz+0.006*scale)
	bs.ceramicCream.AddBox(cx+0.036*scale, cx+0.062*scale, cupY0+0.018*scale, cupY0+0.028*scale, cz-0.006*scale, cz+0.006*scale)
	bs.ceramicCream.AddBox(cx+0.052*scale, cx+0.062*scale, cupY0+0.018*scale, cupY0+0.060*scale, cz-0.006*scale, cz+0.006*scale)
}

// bkstAddBookStand adds a brass easel stand holding a face-out hardcover bestseller.
func bkstAddBookStand(bs *bkstBuilderSet, cx, y0, cz, yaw float64, colorIdx int) {
	var sub bkstBuilderSet
	// Brass easel lip and rear strut.
	sub.polishedBrass.AddBox(-0.085, 0.085, 0.0, 0.012, -0.05, 0.055)
	sub.polishedBrass.AddBox(-0.085, 0.085, 0.012, 0.032, 0.042, 0.055)
	sub.polishedBrass.AddOrientedBox([3]float64{-0.055, 0.10, -0.04}, [3]float64{0.012, 0.21, 0.012}, 0.28, 0, 0)
	sub.polishedBrass.AddOrientedBox([3]float64{0.055, 0.10, -0.04}, [3]float64{0.012, 0.21, 0.012}, 0.28, 0, 0)
	// Tilted face-out hardcover book.
	cover := bkstPickBookMat(&sub, colorIdx)
	cover.AddOrientedBox([3]float64{0, 0.135, 0.010}, [3]float64{0.17, 0.245, 0.028}, -0.24, 0, 0)
	sub.ceramicCream.AddOrientedBox([3]float64{0, 0.135, 0.006}, [3]float64{0.16, 0.232, 0.020}, -0.24, 0, 0)
	// Decorative brass title plate on front cover.
	sub.polishedBrass.AddOrientedBox([3]float64{0, 0.165, 0.023}, [3]float64{0.10, 0.045, 0.004}, -0.24, 0, 0)
	bkstPlaceSubSet(bs, &sub, yaw, cx, y0, cz)
}

// Preset 1: book-island — tiered walnut center display table piled with neat stacks of hardcover books,
// face-out bestseller stands, and a brass tabletop sign.
func bkstBuildBookIsland(bs *bkstBuilderSet, w, d, h float64, rng *bkstRNG) {
	hw, hd := w*0.5, d*0.5
	tableH := 0.78
	shelfY := 0.22

	// Turned corner legs with brass sabots (feet).
	legOffX := hw - 0.11
	legOffZ := hd - 0.11
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx, lz := sx*legOffX, sz*legOffZ
			bs.polishedBrass.AddCylinderY(lx, lz, 0.0, 0.06, 0.032, 0.036, 12)
			bs.walnutWood.AddLatheY(lx, lz, [][2]float64{
				{0.036, 0.06},
				{0.044, 0.14},
				{0.034, 0.20},
				{0.048, 0.24},
				{0.042, 0.56},
				{0.052, 0.66},
				{0.046, tableH - 0.05},
			}, 12)
		}
	}

	// Lower storage shelf with molded trim.
	bs.walnutWood.AddBox(-hw+0.07, hw-0.07, shelfY, shelfY+0.038, -hd+0.07, hd-0.07)
	bs.trimWood.AddBox(-hw+0.06, hw-0.06, shelfY+0.030, shelfY+0.044, -hd+0.06, hd-0.06)

	// Upper apron frame with brass corner plaques.
	bs.walnutWood.AddBox(-hw+0.08, hw-0.08, tableH-0.14, tableH-0.04, -hd+0.08, hd-0.08)
	for _, sz := range []float64{-1, 1} {
		bs.polishedBrass.AddBox(-0.18, 0.18, tableH-0.11, tableH-0.07, sz*(hd-0.075)-0.008, sz*(hd-0.075)+0.008)
	}

	// Main tabletop with stepped bullnose trim.
	bs.walnutWood.AddBox(-hw, hw, tableH-0.045, tableH, -hd, hd)
	bs.trimWood.AddBox(-hw-0.015, hw+0.015, tableH-0.022, tableH-0.004, -hd-0.015, hd+0.015)

	// Raised center display riser (tier 2).
	riserW, riserD, riserH := w*0.64, d*0.44, 0.19
	bs.walnutWood.AddBox(-riserW*0.5, riserW*0.5, tableH, tableH+riserH-0.025, -riserD*0.5, riserD*0.5)
	bs.trimWood.AddBox(-riserW*0.5-0.016, riserW*0.5+0.016, tableH+riserH-0.025, tableH+riserH, -riserD*0.5-0.016, riserD*0.5+0.016)
	bs.polishedBrass.AddBox(-riserW*0.5-0.018, riserW*0.5+0.018, tableH+0.015, tableH+0.030, -riserD*0.5-0.005, riserD*0.5+0.005)

	// Neat stacks of hardcover books on lower shelf.
	for i := range 5 {
		bx := -hw + 0.28 + float64(i)*((w-0.56)/4.0)
		bkstAddBookStack(bs, bx, shelfY+0.044, -0.22, 4+rng.IntN(3), 0.24, 0.18, rng)
		bkstAddBookStack(bs, bx, shelfY+0.044, 0.22, 4+rng.IntN(3), 0.23, 0.17, rng)
	}

	// Neat book stacks around the main tabletop perimeter.
	stackSpots := [][2]float64{
		{-hw + 0.22, -hd + 0.22},
		{-hw + 0.22, hd - 0.22},
		{hw - 0.22, -hd + 0.22},
		{hw - 0.22, hd - 0.22},
		{-0.42, hd - 0.21},
		{0.42, hd - 0.21},
		{-0.42, -hd + 0.21},
		{0.42, -hd + 0.21},
	}
	for _, pt := range stackSpots {
		bkstAddBookStack(bs, pt[0], tableH, pt[1], 4+rng.IntN(4), 0.23, 0.17, rng)
	}

	// Face-out bestseller stands on the upper tier and front edge.
	tierY := tableH + riserH
	bkstAddBookStand(bs, -0.44, tierY, 0.04, 0.18, 0)
	bkstAddBookStand(bs, 0.0, tierY, 0.06, 0.0, 1)
	bkstAddBookStand(bs, 0.44, tierY, 0.04, -0.18, 2)
	bkstAddBookStand(bs, -0.02, tableH, hd-0.18, 0.04, 3)
	bkstAddBookStand(bs, 0.02, tableH, -hd+0.18, math.Pi-0.04, 4)

	// Short book stacks on the rear of the upper tier.
	bkstAddBookStack(bs, -0.24, tierY, -0.12, 3, 0.21, 0.16, rng)
	bkstAddBookStack(bs, 0.24, tierY, -0.12, 3, 0.21, 0.16, rng)

	// Vintage brass tabletop sign frame on turned pedestal rising to target height.
	signBaseY := tierY
	signTop := max(h, signBaseY+0.38)
	bs.polishedBrass.AddCylinderY(0.0, -0.12, signBaseY, signBaseY+0.022, 0.072, 0.056, 16)
	bs.polishedBrass.AddCylinderY(0.0, -0.12, signBaseY+0.022, signTop-0.16, 0.012, 0.012, 10)
	// Brass frame + cream sign card.
	bs.polishedBrass.AddBox(-0.18, 0.18, signTop-0.17, signTop, -0.135, -0.105)
	bs.ceramicCream.AddBox(-0.162, 0.162, signTop-0.152, signTop-0.018, -0.138, -0.102)
	// Finial on top of sign frame.
	bs.polishedBrass.AddSphere(0.0, signTop+0.016, -0.12, 0.016, 0.018, 0.016, 10, 8)
}

// Preset 2: espresso-bar — compact artisan cafe counter with gleaming brass-and-chrome dual-group
// espresso machine, ceramic mugs, domed glass pastry cloche, and burr coffee grinder.
func bkstBuildEspressoBar(bs *bkstBuilderSet, w, d, h float64, rng *bkstRNG) {
	hw, hd := w*0.5, d*0.5
	counterH := 0.96

	// Brass kickplate & recessed plinth.
	bs.polishedBrass.AddBox(-hw+0.02, hw-0.02, 0.0, 0.09, -hd+0.04, hd-0.04)

	// Main walnut paneled counter body.
	bs.walnutWood.AddBox(-hw+0.02, hw-0.02, 0.09, counterH-0.05, -hd+0.04, hd-0.02)

	// Front wainscoting recessed panels and pilasters.
	panelCount := 4
	panelStep := (w - 0.16) / float64(panelCount)
	for i := range panelCount {
		px0 := -hw + 0.08 + float64(i)*panelStep + 0.04
		px1 := -hw + 0.08 + float64(i+1)*panelStep - 0.04
		bs.trimWood.AddBox(px0, px1, 0.18, counterH-0.14, hd-0.02, hd+0.008)
		bs.walnutWood.AddBox(px0+0.035, px1-0.035, 0.22, counterH-0.18, hd+0.004, hd+0.016)
	}
	// Customer brass footrail along front.
	bs.polishedBrass.AddCylinderX(-hw+0.10, hw-0.10, 0.16, hd+0.11, 0.016, 12)
	for _, bx := range []float64{-hw + 0.22, 0.0, hw - 0.22} {
		bs.polishedBrass.AddCylinderZ(bx, 0.16, hd-0.02, hd+0.11, 0.012, 10)
		bs.polishedBrass.AddCylinderY(bx, hd+0.11, 0.0, 0.16, 0.014, 0.012, 10)
	}

	// Polished marble countertop with slight overhang.
	bs.marbleCounter.AddBox(-hw-0.02, hw+0.02, counterH-0.05, counterH, -hd-0.02, hd+0.04)
	// Rear backsplash lip.
	bs.marbleCounter.AddBox(-hw-0.02, hw+0.02, counterH, counterH+0.10, -hd-0.02, -hd+0.03)

	// Warm under-counter brass accent strip glow.
	bs.lampGlow.AddBox(-hw+0.14, hw-0.14, counterH-0.068, counterH-0.052, hd+0.005, hd+0.025)

	// Gleaming dual-group brass-and-chrome espresso machine (left-center).
	emX := -0.32
	emZ := -0.06
	emW := 0.72
	emD := 0.44
	emY := counterH

	// Drip tray and slotted chrome grate.
	bs.chromeSteel.AddBox(emX-emW*0.48, emX+emW*0.48, emY, emY+0.055, emZ+0.04, emZ+emD*0.56)
	bs.polishedBrass.AddBox(emX-emW*0.49, emX+emW*0.49, emY+0.048, emY+0.060, emZ+0.04, emZ+emD*0.56)

	// Main espresso chassis (chrome rear + brass side cheeks + boiler housing).
	bs.chromeSteel.AddBox(emX-emW*0.46, emX+emW*0.46, emY+0.02, emY+0.42, emZ-emD*0.46, emZ+0.08)
	bs.polishedBrass.AddBox(emX-emW*0.48, emX-emW*0.43, emY+0.02, emY+0.44, emZ-emD*0.48, emZ+0.10)
	bs.polishedBrass.AddBox(emX+emW*0.43, emX+emW*0.48, emY+0.02, emY+0.44, emZ-emD*0.48, emZ+0.10)
	// Domed brass boiler crown & eagle finial.
	bs.polishedBrass.AddDomeY(emX, emY+0.42, emZ-0.10, 0.14, 0.12, 16, 8)
	bs.polishedBrass.AddSphere(emX, emY+0.56, emZ-0.10, 0.028, 0.036, 0.028, 12, 8)

	// Cup warmer brass guard rail on top of espresso machine.
	bs.polishedBrass.AddCylinderX(emX-emW*0.44, emX+emW*0.44, emY+0.48, emZ-emD*0.42, 0.008, 8)
	bs.polishedBrass.AddCylinderX(emX-emW*0.44, emX+emW*0.44, emY+0.48, emZ+0.04, 0.008, 8)
	for _, px := range []float64{emX - emW*0.42, emX + emW*0.42} {
		for _, pz := range []float64{emZ - emD*0.42, emZ + 0.04} {
			bs.polishedBrass.AddCylinderY(px, pz, emY+0.42, emY+0.49, 0.008, 0.008, 8)
		}
	}
	// Ceramic mugs warming on top.
	bkstAddCeramicMug(bs, emX-0.22, emY+0.42, emZ-0.18, 0.85)
	bkstAddCeramicMug(bs, emX+0.22, emY+0.42, emZ-0.18, 0.85)

	// Dual group heads, portafilters, and pressure gauge.
	for _, gx := range []float64{emX - 0.16, emX + 0.16} {
		bs.chromeSteel.AddCylinderY(gx, emZ+0.14, emY+0.21, emY+0.34, 0.048, 0.056, 14)
		bs.polishedBrass.AddCylinderY(gx, emZ+0.14, emY+0.19, emY+0.22, 0.044, 0.048, 14)
		// Portafilter handle projecting forward.
		bs.walnutWood.AddCylinderZ(gx, emY+0.20, emZ+0.18, emZ+0.33, 0.014, 10)
		bs.chromeSteel.AddCylinderY(gx, emZ+0.14, emY+0.16, emY+0.19, 0.010, 0.014, 8)
		// Espresso cup beneath group head.
		bkstAddCeramicMug(bs, gx, emY+0.060, emZ+0.14, 0.82)
	}
	// Central brass pressure gauge & warm pilot indicator.
	bs.polishedBrass.AddCylinderZ(emX, emY+0.33, emZ+0.075, emZ+0.105, 0.042, 14)
	bs.ceramicCream.AddCylinderZ(emX, emY+0.33, emZ+0.102, emZ+0.109, 0.034, 14)
	bs.lampGlow.AddSphere(emX, emY+0.25, emZ+0.09, 0.012, 0.012, 0.012, 8, 6)

	// Steam wands on both sides.
	for _, side := range []float64{-1, 1} {
		wx := emX + side*0.30
		bs.chromeSteel.AddOrientedBox([3]float64{wx, emY + 0.24, emZ + 0.15}, [3]float64{0.012, 0.19, 0.012}, 0.22, 0, -side*0.14)
		bs.walnutWood.AddCylinderZ(wx, emY+0.36, emZ+0.07, emZ+0.12, 0.020, 10)
	}

	// Burr coffee grinder (far left).
	grX := -hw + 0.28
	grZ := -0.08
	bs.chromeSteel.AddCylinderY(grX, grZ, emY, emY+0.22, 0.085, 0.072, 16)
	bs.polishedBrass.AddRingY(grX, grZ, emY+0.20, emY+0.25, 0.064, 0.078, 16)
	// Translucent bean hopper filled with dark roast beans.
	bs.cabinetGlass.AddCylinderY(grX, grZ, emY+0.25, emY+0.44, 0.052, 0.105, 16)
	bs.walnutWood.AddCylinderY(grX, grZ, emY+0.26, emY+0.38, 0.046, 0.085, 14)
	bs.polishedBrass.AddCylinderY(grX, grZ, emY+0.44, emY+0.46, 0.108, 0.102, 16)
	bs.polishedBrass.AddSphere(grX, emY+0.475, grZ, 0.018, 0.018, 0.018, 10, 8)

	// Domed glass pastry cloche on turned wooden cake stand (right side).
	clX := 0.54
	clZ := 0.02
	bs.trimWood.AddLatheY(clX, clZ, [][2]float64{
		{0.10, emY},
		{0.055, emY + 0.03},
		{0.036, emY + 0.09},
		{0.185, emY + 0.11},
		{0.190, emY + 0.13},
	}, 18)
	// Pastries (croissants & tartlets) inside cloche.
	for i := range 3 {
		ang := float64(i)*2.09 + rng.RangeF(-0.2, 0.2)
		px := clX + 0.072*math.Cos(ang)
		pz := clZ + 0.072*math.Sin(ang)
		bs.bookOchre.AddSphere(px, emY+0.162, pz, 0.052, 0.032, 0.036, 12, 8)
	}
	// Translucent glass cloche dome + glass knob.
	bs.cabinetGlass.AddCylinderY(clX, clZ, emY+0.13, emY+0.26, 0.172, 0.172, 20)
	bs.cabinetGlass.AddDomeY(clX, emY+0.26, clZ, 0.172, 0.13, 20, 10)
	bs.cabinetGlass.AddSphere(clX, emY+0.41, clZ, 0.024, 0.024, 0.024, 12, 8)

	// Stacked ceramic mugs and small chalkboard menu on far right.
	bkstAddCeramicMug(bs, hw-0.22, emY, 0.12, 1.0)
	bkstAddCeramicMug(bs, hw-0.36, emY, -0.14, 1.0)
	// Brass menu stand.
	bs.walnutWood.AddOrientedBox([3]float64{hw - 0.22, emY + 0.16, -0.18}, [3]float64{0.22, 0.30, 0.022}, -0.16, -0.22, 0)
	bs.chalkboardSlate.AddOrientedBox([3]float64{hw - 0.22, emY + 0.16, -0.17}, [3]float64{0.18, 0.26, 0.012}, -0.16, -0.22, 0)

	// Overhead brass pendant bar with two warm glowing cafe lamps reaching height h.
	railY := max(h-0.06, counterH+0.68)
	for _, px := range []float64{-hw + 0.18, hw - 0.18} {
		bs.polishedBrass.AddCylinderY(px, -hd+0.08, counterH, railY, 0.016, 0.016, 10)
	}
	bs.polishedBrass.AddCylinderX(-hw+0.16, hw-0.16, railY, -hd+0.08, 0.016, 10)
	for _, lx := range []float64{-0.42, 0.48} {
		bs.polishedBrass.AddCylinderZ(lx, railY, -hd+0.08, 0.04, 0.010, 8)
		bs.polishedBrass.AddDomeY(lx, railY-0.14, 0.04, 0.12, 0.11, 16, 8)
		bs.lampGlow.AddSphere(lx, railY-0.14, 0.04, 0.048, 0.045, 0.048, 12, 8)
	}
}

// Preset 3: antique-curio — tall glass-front mahogany display cabinet holding vintage clocks,
// brass compasses, ceramic vases, and leather folios.
func bkstBuildAntiqueCurio(bs *bkstBuilderSet, w, d, h float64, rng *bkstRNG) {
	hw, hd := w*0.5, d*0.5
	baseH := 0.56
	crownH := 0.14
	cabTop := h - crownH

	// Molded plinth base and bun feet.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.walnutWood.AddSphere(sx*(hw-0.09), 0.035, sz*(hd-0.09), 0.055, 0.038, 0.055, 12, 8)
		}
	}
	bs.walnutWood.AddBox(-hw, hw, 0.06, baseH, -hd, hd)
	bs.trimWood.AddBox(-hw-0.02, hw+0.02, baseH-0.035, baseH, -hd-0.02, hd+0.02)

	// Two lower drawers with brass handles.
	for _, sx := range []float64{-1, 1} {
		dx0 := sx*0.03 + min(0, sx*(hw-0.10))
		dx1 := sx*0.03 + max(0, sx*(hw-0.10))
		bs.trimWood.AddBox(dx0, dx1, 0.14, baseH-0.10, hd, hd+0.016)
		cx := 0.5 * (dx0 + dx1)
		bs.polishedBrass.AddCylinderX(cx-0.055, cx+0.055, 0.30, hd+0.032, 0.008, 8)
		bs.polishedBrass.AddSphere(cx-0.055, 0.30, hd+0.022, 0.012, 0.012, 0.012, 8, 6)
		bs.polishedBrass.AddSphere(cx+0.055, 0.30, hd+0.022, 0.012, 0.012, 0.012, 8, 6)
	}

	// Solid back panel and four tall corner stiles.
	bs.walnutWood.AddBox(-hw+0.01, hw-0.01, baseH, cabTop, -hd, -hd+0.035)
	stileW := 0.065
	for _, sx := range []float64{-1, 1} {
		x0 := sx*(hw-stileW*0.5) - stileW*0.5
		x1 := sx*(hw-stileW*0.5) + stileW*0.5
		bs.walnutWood.AddBox(x0, x1, baseH, cabTop, -hd, -hd+stileW)
		bs.walnutWood.AddBox(x0, x1, baseH, cabTop, hd-stileW, hd)
	}
	// Front double-door mullion frame & brass key escutcheons.
	bs.walnutWood.AddBox(-0.026, 0.026, baseH, cabTop, hd-0.04, hd+0.005)
	bs.walnutWood.AddBox(-hw+stileW, hw-stileW, baseH, baseH+0.045, hd-0.04, hd+0.005)
	bs.walnutWood.AddBox(-hw+stileW, hw-stileW, cabTop-0.045, cabTop, hd-0.04, hd+0.005)
	// Brass door handles and hinges.
	bs.polishedBrass.AddSphere(-0.052, baseH+(cabTop-baseH)*0.48, hd+0.020, 0.013, 0.018, 0.013, 10, 8)
	bs.polishedBrass.AddSphere(0.052, baseH+(cabTop-baseH)*0.48, hd+0.020, 0.013, 0.018, 0.013, 10, 8)
	for _, hy := range []float64{baseH + 0.18, cabTop - 0.18} {
		bs.polishedBrass.AddCylinderY(-hw+0.01, hd-0.01, hy-0.03, hy+0.03, 0.008, 0.008, 8)
		bs.polishedBrass.AddCylinderY(hw-0.01, hd-0.01, hy-0.03, hy+0.03, 0.008, 0.008, 8)
	}

	// Translucent glass front doors and side panes.
	bs.cabinetGlass.AddBox(-hw+stileW, -0.026, baseH+0.045, cabTop-0.045, hd-0.024, hd-0.014)
	bs.cabinetGlass.AddBox(0.026, hw-stileW, baseH+0.045, cabTop-0.045, hd-0.024, hd-0.014)
	bs.cabinetGlass.AddBox(-hw+0.014, -hw+0.024, baseH+0.04, cabTop-0.04, -hd+stileW, hd-stileW)
	bs.cabinetGlass.AddBox(hw-0.024, hw-0.014, baseH+0.04, cabTop-0.04, -hd+stileW, hd-stileW)

	// Stepped crown cornice.
	bs.walnutWood.AddBox(-hw-0.015, hw+0.015, cabTop, cabTop+0.055, -hd-0.015, hd+0.015)
	bs.trimWood.AddBox(-hw-0.045, hw+0.045, cabTop+0.055, h, -hd-0.045, hd+0.045)

	// Interior display shelves (3 tiers above base).
	spanH := cabTop - baseH
	shelfYs := []float64{
		baseH + 0.01,
		baseH + spanH*0.28,
		baseH + spanH*0.56,
		baseH + spanH*0.80,
	}
	for i := 1; i < len(shelfYs); i++ {
		sy := shelfYs[i]
		bs.trimWood.AddBox(-hw+0.045, hw-0.045, sy-0.022, sy, -hd+0.038, hd-0.055)
	}

	// Tier 0 (bottom interior): Antique leather-bound folios & ceramic urn.
	bkstAddBookStack(bs, -0.34, shelfYs[0], -0.02, 4, 0.28, 0.22, rng)
	bs.ceramicCream.AddLatheY(0.28, -0.02, [][2]float64{
		{0.070, shelfYs[0]},
		{0.095, shelfYs[0] + 0.06},
		{0.118, shelfYs[0] + 0.16},
		{0.072, shelfYs[0] + 0.26},
		{0.052, shelfYs[0] + 0.30},
		{0.072, shelfYs[0] + 0.34},
	}, 16)
	bs.polishedBrass.AddRingY(0.28, -0.02, shelfYs[0]+0.15, shelfYs[0]+0.175, 0.115, 0.123, 16)

	// Tier 1: Vintage mantle clock (center) flanked by brass compasses/astrolabe.
	sy1 := shelfYs[1]
	// Arch-top wooden mantle clock with brass bezel and cream dial.
	bs.walnutWood.AddBox(-0.14, 0.14, sy1, sy1+0.21, -0.09, 0.07)
	bs.walnutWood.AddCylinderZ(0.0, sy1+0.21, -0.09, 0.07, 0.12, 16)
	bs.polishedBrass.AddCylinderZ(0.0, sy1+0.19, 0.068, 0.088, 0.082, 16)
	bs.ceramicCream.AddCylinderZ(0.0, sy1+0.19, 0.084, 0.092, 0.068, 16)
	bs.chalkboardSlate.AddBox(-0.005, 0.005, sy1+0.19, sy1+0.24, 0.090, 0.098)
	bs.chalkboardSlate.AddBox(0.0, 0.042, sy1+0.185, sy1+0.195, 0.090, 0.098)
	// Brass pocket compasses on left & right.
	for _, cx := range []float64{-0.38, 0.38} {
		bs.polishedBrass.AddCylinderY(cx, 0.0, sy1, sy1+0.022, 0.064, 0.064, 16)
		bs.ceramicCream.AddCylinderY(cx, 0.0, sy1+0.022, sy1+0.028, 0.052, 0.052, 16)
		bs.bookCrimson.AddOrientedBox([3]float64{cx, sy1 + 0.032, 0.0}, [3]float64{0.010, 0.006, 0.075}, 0, rng.RangeF(-0.8, 0.8), 0)
	}

	// Tier 2: Brass armillary sphere / compass astrolabe & twin ceramic vases.
	sy2 := shelfYs[2]
	// Brass armillary sphere.
	bs.polishedBrass.AddCylinderY(0.0, -0.02, sy2, sy2+0.025, 0.068, 0.048, 14)
	bs.polishedBrass.AddCylinderY(0.0, -0.02, sy2+0.025, sy2+0.09, 0.014, 0.012, 10)
	bs.polishedBrass.AddRingY(0.0, -0.02, sy2+0.17, sy2+0.19, 0.095, 0.110, 18)
	bs.polishedBrass.AddSphere(0.0, sy2+0.18, -0.02, 0.028, 0.028, 0.028, 10, 8)
	// Fluted blue-navy & forest ceramic vases.
	bs.bookNavy.AddLatheY(-0.36, -0.02, [][2]float64{
		{0.055, sy2},
		{0.088, sy2 + 0.11},
		{0.042, sy2 + 0.24},
		{0.058, sy2 + 0.29},
	}, 16)
	bs.bookForest.AddLatheY(0.36, -0.02, [][2]float64{
		{0.060, sy2},
		{0.092, sy2 + 0.09},
		{0.074, sy2 + 0.19},
		{0.044, sy2 + 0.25},
		{0.056, sy2 + 0.28},
	}, 16)

	// Tier 3 (top shelf): Small antique clock & brass spyglass.
	sy3 := shelfYs[3]
	bs.polishedBrass.AddCylinderZ(-0.24, sy3+0.095, -0.04, 0.04, 0.075, 16)
	bs.ceramicCream.AddCylinderZ(-0.24, sy3+0.095, 0.036, 0.044, 0.062, 16)
	bs.polishedBrass.AddCylinderX(0.06, 0.42, sy3+0.045, 0.0, 0.026, 12)
	bs.stitchedLeather.AddCylinderX(0.14, 0.34, sy3+0.045, 0.0, 0.029, 12)
	bs.walnutWood.AddBox(0.10, 0.14, sy3, sy3+0.035, -0.04, 0.04)
	bs.walnutWood.AddBox(0.34, 0.38, sy3, sy3+0.035, -0.04, 0.04)
}

// Preset 4: reading-nook — tufted leather wingback armchair beside a walnut side table,
// warm glowing brass banker's floor lamp, and stacked books.
func bkstBuildReadingNook(bs *bkstBuilderSet, w, d, h float64, rng *bkstRNG) {
	// 1. Tufted leather wingback armchair (left-center, angled slightly toward the side table).
	var chair bkstBuilderSet
	seatH := 0.44
	chairW := 0.86
	chairD := 0.84

	// Four tapered wooden Queen Anne legs with brass ferrules.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx, lz := sx*(chairW*0.39), sz*(chairD*0.38)
			chair.polishedBrass.AddCylinderY(lx, lz, 0.0, 0.04, 0.022, 0.025, 10)
			chair.walnutWood.AddCylinderY(lx, lz, 0.04, 0.24, 0.025, 0.038, 10)
		}
	}

	// Upholstered seat base and plump seat cushion.
	chair.stitchedLeather.AddBox(-chairW*0.44, chairW*0.44, 0.22, 0.34, -chairD*0.42, chairD*0.44)
	chair.stitchedLeather.AddFrustumBox(0.0, 0.05, 0.34, seatH, chairW*0.72, chairD*0.74, chairW*0.68, chairD*0.70)

	// High contoured wingback backrest.
	chair.stitchedLeather.AddOrientedBox([3]float64{0.0, 0.78, -0.32}, [3]float64{chairW * 0.82, 0.76, 0.15}, -0.14, 0, 0)
	// Button-tuft leather dimples/buttons across backrest.
	for row := range 3 {
		by := 0.56 + float64(row)*0.18
		bz := -0.24 - float64(row)*0.024
		for col := -1; col <= 1; col++ {
			chair.polishedBrass.AddSphere(float64(col)*0.16, by, bz, 0.013, 0.013, 0.010, 8, 6)
		}
	}

	// Wing cheeks on left and right of headrest.
	for _, sx := range []float64{-1, 1} {
		chair.stitchedLeather.AddOrientedBox([3]float64{sx * (chairW * 0.42), 0.86, -0.18}, [3]float64{0.10, 0.50, 0.26}, -0.10, sx*0.18, 0)
	}

	// Rolled armrests with brass nailhead trim.
	for _, sx := range []float64{-1, 1} {
		ax := sx * (chairW * 0.41)
		chair.stitchedLeather.AddBox(ax-0.075, ax+0.075, 0.32, 0.60, -0.30, 0.38)
		chair.stitchedLeather.AddCylinderZ(ax, 0.61, -0.30, 0.40, 0.082, 14)
		// Brass tack studs along front arm face.
		for k := range 5 {
			ang := -0.7 + float64(k)*0.35
			chair.polishedBrass.AddSphere(ax+0.068*math.Sin(ang), 0.61+0.068*math.Cos(ang), 0.402, 0.008, 0.008, 0.006, 6, 4)
		}
	}

	bkstPlaceSubSet(bs, &chair, 0.24, -w*0.21, 0.0, 0.04)

	// 2. Round walnut pedestal side table (right-front).
	tblX := w * 0.22
	tblZ := 0.16
	tblH := 0.60
	// Tripod splayed feet + turned column.
	for i := range 3 {
		ang := float64(i)*2.094 + 0.35
		fx := tblX + 0.17*math.Cos(ang)
		fz := tblZ + 0.17*math.Sin(ang)
		bs.walnutWood.AddOrientedBox([3]float64{0.5 * (tblX + fx), 0.06, 0.5 * (tblZ + fz)}, [3]float64{0.22, 0.045, 0.048}, 0, -ang, -0.28)
		bs.polishedBrass.AddCylinderY(fx, fz, 0.0, 0.025, 0.022, 0.020, 8)
	}
	bs.walnutWood.AddLatheY(tblX, tblZ, [][2]float64{
		{0.055, 0.06},
		{0.040, 0.16},
		{0.058, 0.28},
		{0.034, 0.44},
		{0.065, tblH - 0.03},
	}, 14)
	// Rimmed round tabletop.
	bs.walnutWood.AddCylinderY(tblX, tblZ, tblH-0.032, tblH, 0.28, 0.29, 22)
	bs.trimWood.AddRingY(tblX, tblZ, tblH, tblH+0.016, 0.265, 0.29, 22)

	// Stacked books and a steaming ceramic mug on the side table.
	bkstAddBookStack(bs, tblX-0.07, tblH, tblZ-0.04, 3, 0.21, 0.16, rng)
	bkstAddCeramicMug(bs, tblX+0.11, tblH, tblZ+0.08, 0.95)

	// Extra floor book stack beside the armchair.
	bkstAddBookStack(bs, -w*0.24, 0.0, 0.50, 4, 0.24, 0.18, rng)

	// 3. Tall warm glowing brass banker's floor lamp (right-rear, reaching h).
	lampX := w * 0.30
	lampZ := -0.34
	lampTop := max(h, 1.58)
	// Weighted stepped brass base.
	bs.polishedBrass.AddLatheY(lampX, lampZ, [][2]float64{
		{0.165, 0.0},
		{0.165, 0.026},
		{0.125, 0.052},
		{0.055, 0.09},
		{0.020, 0.13},
	}, 18)
	// Slender vertical brass stem with ornamental collar.
	bs.polishedBrass.AddCylinderY(lampX, lampZ, 0.12, lampTop-0.22, 0.016, 0.014, 12)
	bs.polishedBrass.AddSphere(lampX, 0.95, lampZ, 0.028, 0.034, 0.028, 12, 8)
	// Swan-neck overhanging arm curving toward the armchair.
	bs.polishedBrass.AddOrientedBox([3]float64{lampX - 0.10, lampTop - 0.16, lampZ + 0.06}, [3]float64{0.24, 0.022, 0.022}, 0, -0.52, 0.42)
	// Classic banker's shade (emerald/forest glass exterior + brass end caps + glowing warm inner diffuser).
	shadeX := lampX - 0.20
	shadeY := lampTop - 0.14
	shadeZ := lampZ + 0.12
	bs.bookForest.AddOrientedBox([3]float64{shadeX, shadeY + 0.04, shadeZ}, [3]float64{0.28, 0.10, 0.17}, 0.18, -0.45, 0)
	bs.polishedBrass.AddOrientedBox([3]float64{shadeX, shadeY + 0.095, shadeZ}, [3]float64{0.29, 0.018, 0.06}, 0.18, -0.45, 0)
	bs.lampGlow.AddOrientedBox([3]float64{shadeX, shadeY - 0.005, shadeZ}, [3]float64{0.24, 0.032, 0.13}, 0.18, -0.45, 0)
	bs.lampGlow.AddSphere(shadeX, shadeY-0.02, shadeZ, 0.042, 0.036, 0.042, 12, 8)
	// Brass pull-chain.
	bs.polishedBrass.AddCylinderY(shadeX+0.03, shadeZ-0.02, shadeY-0.18, shadeY-0.03, 0.004, 0.004, 6)
	bs.polishedBrass.AddSphere(shadeX+0.03, shadeY-0.185, shadeZ-0.02, 0.010, 0.012, 0.010, 8, 6)
}

// Preset 5: vinyl-rack — angled mid-century wooden record-and-magazine browsing bin
// stocked with colorful LP sleeves.
func bkstBuildVinylRack(bs *bkstBuilderSet, w, d, h float64, rng *bkstRNG) {
	hw, hd := w*0.5, d*0.5
	legH := 0.34
	lowerTop := 0.72
	binBackH := h - 0.04
	binFrontH := 0.88

	// Four splayed mid-century tapered legs with brass ferrules.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := sx * (hw - 0.12)
			bz := sz * (hd - 0.11)
			bs.walnutWood.AddOrientedBox([3]float64{bx, legH * 0.5, bz}, [3]float64{0.044, legH + 0.02, 0.044}, -sz*0.14, 0, sx*0.14)
			bs.polishedBrass.AddCylinderY(bx+sx*0.024, bz+sz*0.024, 0.0, 0.055, 0.020, 0.024, 10)
		}
	}

	// Lower vertical LP storage cabinet box.
	bs.walnutWood.AddBox(-hw, hw, legH, legH+0.032, -hd, hd)
	bs.walnutWood.AddBox(-hw, hw, lowerTop-0.030, lowerTop, -hd, hd)
	bs.walnutWood.AddBox(-hw, hw, legH, binBackH, -hd, -hd+0.028)

	// Side cheeks extending up into angled flip-bin profile.
	for _, sx := range []float64{-1, 1} {
		x0 := sx*(hw-0.018) - 0.018
		x1 := sx*(hw-0.018) + 0.018
		bs.walnutWood.AddBox(x0, x1, legH, binFrontH, -hd, hd)
		bs.walnutWood.AddBox(x0, x1, binFrontH, binBackH, -hd, 0.02)
		// Angled brass trim rail along cheek slope.
		bs.polishedBrass.AddOrientedBox([3]float64{sx * (hw - 0.018), 0.5 * (binFrontH + binBackH), 0.18}, [3]float64{0.042, 0.020, d * 0.62}, 0.36, 0, 0)
	}

	// Front retaining lip of upper flip-bin & magazine display ledge.
	bs.trimWood.AddBox(-hw+0.036, hw-0.036, lowerTop, binFrontH, hd-0.032, hd)
	bs.walnutWood.AddBox(-hw+0.036, hw-0.036, legH+0.04, legH+0.12, hd-0.02, hd+0.04)

	// Vertical dividers splitting into 3 browsing bays.
	divXs := []float64{-w / 6.0, w / 6.0}
	for _, dx := range divXs {
		bs.trimWood.AddBox(dx-0.014, dx+0.014, legH+0.032, binFrontH-0.02, -hd+0.028, hd-0.032)
	}

	// Upper flip-bin colorful LP sleeves (leaning back for browsing) + peeking black vinyl discs.
	bayStarts := []float64{-hw + 0.05, divXs[0] + 0.025, divXs[1] + 0.025}
	bayW := (w - 0.16) / 3.0
	for bIdx, bx0 := range bayStarts {
		cx := bx0 + bayW*0.5
		sleeveW := bayW * 0.86
		sleeveH := 0.32
		// 7 staggered LP sleeves per bay.
		for s := range 7 {
			zPos := -hd + 0.14 + float64(s)*((d-0.28)/6.0)
			pitch := -0.18 + float64(s)*0.03
			mat := bkstPickBookMat(bs, bIdx*3+s)
			mat.AddOrientedBox([3]float64{cx, lowerTop + sleeveH*0.48, zPos}, [3]float64{sleeveW, sleeveH, 0.014}, pitch, 0, 0)
			// White spine/label edge or peeking vinyl disc on every third sleeve.
			if s%3 == 1 {
				bs.chalkboardSlate.AddCylinderZ(cx+0.04, lowerTop+sleeveH*0.72, zPos-0.004, zPos+0.004, 0.13, 18)
				bs.bookOchre.AddCylinderZ(cx+0.04, lowerTop+sleeveH*0.72, zPos-0.006, zPos+0.006, 0.042, 12)
			}
		}
		// Brass genre divider tab rising at the back of each bay.
		bs.polishedBrass.AddBox(cx-0.09, cx+0.09, lowerTop+0.28, lowerTop+0.39, -hd+0.06, -hd+0.072)
	}

	// Lower cubbies packed tightly with vertical LP records.
	for bIdx, bx0 := range bayStarts {
		x := bx0 + 0.01
		xEnd := bx0 + bayW - 0.02
		recIdx := bIdx * 7
		for x < xEnd-0.02 {
			thick := rng.RangeF(0.014, 0.022)
			mat := bkstPickBookMat(bs, recIdx)
			mat.AddBox(x, x+thick, legH+0.032, legH+0.345, -hd+0.06, hd-0.08)
			x += thick + 0.003
			recIdx++
		}
	}
}

// Preset 6: cash-counter — vintage bookshop checkout desk with ornate brass cash register,
// wrapped parcel stack, and hanging chalkboard.
func bkstBuildCashCounter(bs *bkstBuilderSet, w, d, h float64, rng *bkstRNG) {
	hw, hd := w*0.5, d*0.5
	deskH := 0.96

	// Brass kickplate + paneled walnut checkout counter body.
	bs.polishedBrass.AddBox(-hw+0.02, hw-0.02, 0.0, 0.08, -hd+0.04, hd-0.04)
	bs.walnutWood.AddBox(-hw+0.02, hw-0.02, 0.08, deskH-0.05, -hd+0.04, hd-0.02)

	// Raised front wood molding panels.
	for i := range 3 {
		px0 := -hw + 0.12 + float64(i)*((w-0.24)/3.0) + 0.03
		px1 := -hw + 0.12 + float64(i+1)*((w-0.24)/3.0) - 0.03
		bs.trimWood.AddBox(px0, px1, 0.18, deskH-0.14, hd-0.02, hd+0.012)
		bs.walnutWood.AddBox(px0+0.04, px1-0.04, 0.22, deskH-0.18, hd+0.008, hd+0.020)
	}

	// Customer brass handbag rail along front.
	bs.polishedBrass.AddCylinderX(-hw+0.12, hw-0.12, deskH-0.14, hd+0.08, 0.014, 10)
	for _, bx := range []float64{-hw + 0.20, hw - 0.20} {
		bs.polishedBrass.AddCylinderZ(bx, deskH-0.14, hd-0.01, hd+0.08, 0.011, 8)
	}

	// Thick walnut-and-marble desk countertop.
	bs.walnutWood.AddBox(-hw-0.03, hw+0.03, deskH-0.055, deskH-0.015, -hd-0.02, hd+0.04)
	bs.marbleCounter.AddBox(-hw-0.01, hw+0.01, deskH-0.015, deskH, -hd, hd+0.02)

	// Ornate vintage brass cash register (left-center).
	crX := -0.34
	crZ := 0.02
	// Cash drawer base with brass pull knob.
	bs.walnutWood.AddBox(crX-0.24, crX+0.24, deskH, deskH+0.11, crZ-0.21, crZ+0.21)
	bs.polishedBrass.AddBox(crX-0.25, crX+0.25, deskH+0.095, deskH+0.115, crZ-0.22, crZ+0.22)
	bs.polishedBrass.AddSphere(crX, deskH+0.055, crZ+0.225, 0.016, 0.016, 0.016, 10, 8)
	// Stepped brass register housing & sloped key bank.
	bs.polishedBrass.AddBox(crX-0.21, crX+0.21, deskH+0.115, deskH+0.36, crZ-0.18, crZ+0.04)
	bs.polishedBrass.AddOrientedBox([3]float64{crX, deskH + 0.21, crZ + 0.08}, [3]float64{0.38, 0.16, 0.16}, 0.56, 0, 0)
	// Ivory-ceramic register keys in 3 rows.
	for row := range 3 {
		for col := range 5 {
			kx := crX - 0.13 + float64(col)*0.065
			ky := deskH + 0.17 + float64(row)*0.042
			kz := crZ + 0.145 - float64(row)*0.038
			bs.ceramicCream.AddCylinderY(kx, kz, ky, ky+0.022, 0.014, 0.014, 8)
		}
	}
	// Brass price display hood & glass window + side crank.
	bs.polishedBrass.AddBox(crX-0.18, crX+0.18, deskH+0.36, deskH+0.47, crZ-0.14, crZ+0.02)
	bs.cabinetGlass.AddBox(crX-0.14, crX+0.14, deskH+0.38, deskH+0.44, crZ+0.015, crZ+0.028)
	bs.ceramicCream.AddBox(crX-0.12, crX+0.12, deskH+0.39, deskH+0.43, crZ-0.02, crZ+0.01)
	bs.polishedBrass.AddCylinderX(crX+0.21, crX+0.28, deskH+0.24, crZ-0.04, 0.012, 8)
	bs.walnutWood.AddCylinderX(crX+0.27, crX+0.33, deskH+0.30, crZ-0.04, 0.014, 8)
	bs.polishedBrass.AddBox(crX+0.255, crX+0.275, deskH+0.23, deskH+0.31, crZ-0.052, crZ-0.028)

	// Stack of kraft-wrapped book parcels tied with twine (right side).
	parX := 0.44
	parZ := 0.04
	py := deskH
	for i := range 3 {
		pw := 0.30 - float64(i)*0.03
		pd := 0.22 - float64(i)*0.02
		ph := 0.065 + rng.RangeF(-0.008, 0.008)
		yaw := rng.RangeF(-0.12, 0.12)
		bs.bookOchre.AddOrientedBox([3]float64{parX, py + ph*0.5, parZ}, [3]float64{pw, ph, pd}, 0, yaw, 0)
		// Crossed cream twine ribbons.
		bs.ceramicCream.AddOrientedBox([3]float64{parX, py + ph*0.5, parZ}, [3]float64{pw + 0.008, ph + 0.008, 0.016}, 0, yaw, 0)
		bs.ceramicCream.AddOrientedBox([3]float64{parX, py + ph*0.5, parZ}, [3]float64{0.016, ph + 0.008, pd + 0.008}, 0, yaw, 0)
		py += ph
	}

	// Small stack of receipt books & brass desk bell.
	bkstAddBookStack(bs, 0.08, deskH, -0.14, 2, 0.20, 0.15, rng)
	bs.polishedBrass.AddDomeY(0.08, deskH, 0.18, 0.048, 0.036, 14, 6)
	bs.polishedBrass.AddCylinderY(0.08, 0.18, deskH+0.036, deskH+0.048, 0.010, 0.010, 8)

	// Overhead timber-and-brass gantry frame supporting a hanging chalkboard sign.
	gantryTop := max(h, deskH+1.20)
	for _, sx := range []float64{-1, 1} {
		px := sx * (hw - 0.10)
		bs.walnutWood.AddBox(px-0.032, px+0.032, deskH, gantryTop, -0.04, 0.04)
		bs.polishedBrass.AddBox(px-0.042, px+0.042, deskH, deskH+0.06, -0.05, 0.05)
	}
	bs.walnutWood.AddBox(-hw+0.04, hw-0.04, gantryTop-0.06, gantryTop, -0.045, 0.045)
	// Brass hanging chains.
	boardTop := gantryTop - 0.22
	boardBot := boardTop - 0.44
	for _, cx := range []float64{-0.46, 0.46} {
		bs.polishedBrass.AddCylinderY(cx, 0.0, boardTop, gantryTop-0.05, 0.007, 0.007, 8)
		bs.polishedBrass.AddSphere(cx, boardTop, 0.0, 0.014, 0.014, 0.014, 8, 6)
	}
	// Framed slate chalkboard.
	bs.trimWood.AddBox(-0.62, 0.62, boardBot, boardTop, -0.026, 0.026)
	bs.chalkboardSlate.AddBox(-0.57, 0.57, boardBot+0.045, boardTop-0.045, -0.030, 0.030)
	// Small brass menu accent bar along top of frame.
	bs.polishedBrass.AddBox(-0.22, 0.22, boardTop-0.01, boardTop+0.025, -0.032, 0.032)
}

// Preset 7: ladder-shelving — floor-to-ceiling packed walnut bookstore wall shelves
// with a rolling brass-railed library ladder.
func bkstBuildLadderShelving(bs *bkstBuilderSet, w, d, h float64, rng *bkstRNG) {
	hw := w * 0.5
	shelfD := min(0.46, d*0.56)
	backZ := -d * 0.5
	frontZ := backZ + shelfD
	baseH := 0.58
	crownH := 0.16
	shelfTop := h - crownH

	// Lower wainscot cabinet base with doors & brass pulls.
	bs.walnutWood.AddBox(-hw, hw, 0.0, baseH, backZ, frontZ+0.06)
	bs.trimWood.AddBox(-hw-0.02, hw+0.02, baseH-0.04, baseH, backZ, frontZ+0.08)

	bays := 3
	bayW := (w - 0.16) / float64(bays)
	for i := range bays {
		bx0 := -hw + 0.08 + float64(i)*bayW + 0.04
		bx1 := -hw + 0.08 + float64(i+1)*bayW - 0.04
		bs.trimWood.AddBox(bx0, bx1, 0.10, baseH-0.09, frontZ+0.055, frontZ+0.075)
		bs.polishedBrass.AddSphere(0.5*(bx0+bx1), 0.34, frontZ+0.088, 0.014, 0.014, 0.014, 8, 6)
	}

	// Solid back wall, outer cheeks, and vertical pilasters between bays.
	bs.walnutWood.AddBox(-hw, hw, baseH, shelfTop, backZ, backZ+0.035)
	for i := 0; i <= bays; i++ {
		px := -hw + 0.04 + float64(i)*((w-0.08)/float64(bays))
		bs.walnutWood.AddBox(px-0.035, px+0.035, baseH, shelfTop, backZ, frontZ)
		bs.trimWood.AddBox(px-0.042, px+0.042, baseH, shelfTop, frontZ-0.02, frontZ+0.015)
	}

	// Molded crown cornice at ceiling height.
	bs.walnutWood.AddBox(-hw-0.02, hw+0.02, shelfTop, shelfTop+0.07, backZ, frontZ+0.04)
	bs.trimWood.AddBox(-hw-0.05, hw+0.05, shelfTop+0.07, h, backZ, frontZ+0.09)

	// 6 horizontal shelf tiers packed tightly with hardcover books.
	tiers := 6
	tierStep := (shelfTop - baseH - 0.08) / float64(tiers)
	for t := range tiers {
		sy := baseH + float64(t)*tierStep
		if t > 0 {
			bs.walnutWood.AddBox(-hw+0.04, hw-0.04, sy-0.028, sy, backZ+0.035, frontZ-0.01)
		}
		for i := range bays {
			bx0 := -hw + 0.04 + float64(i)*((w-0.08)/float64(bays)) + 0.042
			bx1 := -hw + 0.04 + float64(i+1)*((w-0.08)/float64(bays)) - 0.042
			bkstAddBookRow(bs, bx0, bx1, sy, backZ+shelfD*0.52, tierStep-0.055, shelfD*0.64, rng)
		}
	}

	// Horizontal rolling brass ladder rail mounted across upper shelf fascia.
	railY := shelfTop - 0.24
	railZ := frontZ + 0.075
	bs.polishedBrass.AddCylinderX(-hw+0.06, hw-0.06, railY, railZ, 0.016, 12)
	for i := 0; i <= bays; i++ {
		px := -hw + 0.04 + float64(i)*((w-0.08)/float64(bays))
		bs.polishedBrass.AddCylinderZ(px, railY, frontZ, railZ, 0.012, 8)
		bs.polishedBrass.AddCylinderZ(px, railY, frontZ-0.005, frontZ+0.015, 0.028, 10)
	}

	// Rolling library ladder hooked onto the brass rail and resting on Y = 0.
	ladX := w * 0.14
	ladW := 0.44
	ladTopZ := railZ
	ladBotZ := min(d*0.5-0.04, railZ+0.42)
	dz := ladBotZ - ladTopZ
	dy := railY
	ladLen := math.Sqrt(dz*dz + dy*dy)
	pitch := math.Atan2(dz, dy)

	// Angled walnut side stiles with brass roller hooks at top and rubber/brass feet at bottom.
	for _, sx := range []float64{-1, 1} {
		stX := ladX + sx*(ladW*0.5)
		bs.trimWood.AddOrientedBox([3]float64{stX, dy * 0.5, 0.5 * (ladTopZ + ladBotZ)}, [3]float64{0.036, ladLen, 0.068}, -pitch, 0, 0)
		// Brass top roller hook wrapping the rail.
		bs.polishedBrass.AddCylinderX(stX-0.022, stX+0.022, railY+0.022, railZ, 0.024, 10)
		bs.polishedBrass.AddBox(stX-0.016, stX+0.016, railY-0.08, railY+0.02, railZ-0.02, railZ+0.03)
		// Bottom brass wheel housing grounded at Y = 0.
		bs.polishedBrass.AddCylinderX(stX-0.022, stX+0.022, 0.026, ladBotZ, 0.026, 10)
	}

	// Horizontal treads + brass under-rods up the ladder.
	rungs := 8
	for r := 1; r <= rungs; r++ {
		f := float64(r) / float64(rungs+1)
		ry := f * dy
		rz := ladBotZ - f*dz
		bs.trimWood.AddBox(ladX-ladW*0.5+0.016, ladX+ladW*0.5-0.016, ry-0.012, ry+0.012, rz-0.045, rz+0.045)
		bs.polishedBrass.AddCylinderX(ladX-ladW*0.5, ladX+ladW*0.5, ry-0.022, rz, 0.006, 8)
	}
}

// Preset 8: cozy-bookshop — complete curated bookshop-cafe vignette combining ladder shelving,
// book island, reading nook, espresso bar, cash counter, antique curio, and vinyl rack.
func bkstBuildCozyBookshop(bs *bkstBuilderSet, w, d, h float64, rng *bkstRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.08

	// Planked timber floor platform resting on Y = 0 with subtle bevel trim.
	bs.trimWood.AddBox(-hw, hw, 0.0, floorH, -hd, hd)
	bs.walnutWood.AddBox(-hw-0.03, hw+0.03, 0.0, floorH-0.015, -hd-0.03, hd+0.03)

	// Corner L-shaped wainscot bookshop walls (back wall + left wall).
	wallT := 0.14
	wallH := h
	bs.walnutWood.AddBox(-hw, hw, floorH, floorH+1.05, -hd, -hd+wallT)
	bs.ceramicCream.AddBox(-hw, hw, floorH+1.05, wallH, -hd, -hd+wallT)
	bs.trimWood.AddBox(-hw, hw, floorH+1.02, floorH+1.10, -hd, -hd+wallT+0.03)
	bs.trimWood.AddBox(-hw, hw, wallH-0.12, wallH, -hd, -hd+wallT+0.04)

	bs.walnutWood.AddBox(-hw, -hw+wallT, floorH, floorH+1.05, -hd, hd)
	bs.ceramicCream.AddBox(-hw, -hw+wallT, floorH+1.05, wallH, -hd, hd)
	bs.trimWood.AddBox(-hw, -hw+wallT+0.03, floorH+1.02, floorH+1.10, -hd, hd)
	bs.trimWood.AddBox(-hw, -hw+wallT+0.04, wallH-0.12, wallH, -hd, hd)

	// 1. Ladder shelving along the back-left wall.
	var shelf bkstBuilderSet
	bkstBuildLadderShelving(&shelf, 3.00, 0.84, min(2.96, h-floorH-0.04), rng)
	bkstPlaceSubSet(bs, &shelf, 0.0, -hw+1.72, floorH, -hd+wallT+0.44)

	// 2. Antique curio cabinet along the back-right wall.
	var curio bkstBuilderSet
	bkstBuildAntiqueCurio(&curio, 1.24, 0.52, 2.22, rng)
	bkstPlaceSubSet(bs, &curio, 0.0, hw-0.90, floorH, -hd+wallT+0.30)

	// 3. Book island display table in the center.
	var island bkstBuilderSet
	bkstBuildBookIsland(&island, 1.90, 1.22, 1.32, rng)
	bkstPlaceSubSet(bs, &island, 0.0, -0.35, floorH, 0.10)

	// 4. Espresso bar along the left wall.
	var espresso bkstBuilderSet
	bkstBuildEspressoBar(&espresso, 2.15, 0.86, 1.62, rng)
	bkstPlaceSubSet(bs, &espresso, math.Pi*0.5, -hw+wallT+0.50, floorH, 1.05)

	// 5. Reading nook (wingback armchair + side table + glowing banker's lamp) in front-right corner.
	var nook bkstBuilderSet
	bkstBuildReadingNook(&nook, 1.80, 1.25, 1.66, rng)
	bkstPlaceSubSet(bs, &nook, -0.58, hw-1.22, floorH, 1.32)

	// 6. Cash counter near the right-mid entrance.
	var cash bkstBuilderSet
	bkstBuildCashCounter(&cash, 1.72, 0.82, 2.10, rng)
	bkstPlaceSubSet(bs, &cash, -math.Pi*0.5, hw-0.78, floorH, -0.28)

	// 7. Vinyl rack angled near the front-center browsing lane.
	var vinyl bkstBuilderSet
	bkstBuildVinylRack(&vinyl, 1.38, 0.62, 1.12, rng)
	bkstPlaceSubSet(bs, &vinyl, 0.14, -0.38, floorH, hd-0.68)
}

// BuildBookstore builds a deterministic procedural vintage bookstore, coffee-roastery, or antique shop
// 3D asset grounded at Y = 0 with outward unit normals, UVs, tangents, and multi-material PBR slots.
func BuildBookstore(opts BookstoreOptions) (*scenemodel.Built, BookstoreReport, error) {
	norm, err := bkstNormalizeOptions(opts)
	if err != nil {
		return nil, BookstoreReport{}, err
	}
	rng := bkstNewRNG(norm.seed)
	var bs bkstBuilderSet

	switch norm.preset {
	case BookstoreTypeBookIsland:
		bkstBuildBookIsland(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BookstoreTypeEspressoBar:
		bkstBuildEspressoBar(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BookstoreTypeAntiqueCurio:
		bkstBuildAntiqueCurio(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BookstoreTypeReadingNook:
		bkstBuildReadingNook(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BookstoreTypeVinylRack:
		bkstBuildVinylRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BookstoreTypeCashCounter:
		bkstBuildCashCounter(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BookstoreTypeLadderShelving:
		bkstBuildLadderShelving(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BookstoreTypeCozyBookshop:
		bkstBuildCozyBookshop(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := bkstBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bkstAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type bkstSlot struct {
		name    string
		builder *bkstMeshBuilder
		mat     bkstMatDef
	}
	slots := []bkstSlot{
		{name: "walnut_wood", builder: &bs.walnutWood, mat: pal.walnutWood},
		{name: "trim_wood", builder: &bs.trimWood, mat: pal.trimWood},
		{name: "polished_brass", builder: &bs.polishedBrass, mat: pal.polishedBrass},
		{name: "chrome_steel", builder: &bs.chromeSteel, mat: pal.chromeSteel},
		{name: "stitched_leather", builder: &bs.stitchedLeather, mat: pal.stitchedLeather},
		{name: "marble_counter", builder: &bs.marbleCounter, mat: pal.marbleCounter},
		{name: "ceramic_cream", builder: &bs.ceramicCream, mat: pal.ceramicCream},
		{name: "book_crimson", builder: &bs.bookCrimson, mat: pal.bookCrimson},
		{name: "book_navy", builder: &bs.bookNavy, mat: pal.bookNavy},
		{name: "book_forest", builder: &bs.bookForest, mat: pal.bookForest},
		{name: "book_ochre", builder: &bs.bookOchre, mat: pal.bookOchre},
		{name: "chalkboard_slate", builder: &bs.chalkboardSlate, mat: pal.chalkboardSlate},
		{name: "cabinet_glass", builder: &bs.cabinetGlass, mat: pal.cabinetGlass},
		{name: "lamp_glow", builder: &bs.lampGlow, mat: pal.lampGlow},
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
			return nil, BookstoreReport{}, fmt.Errorf("scene: bookstore %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, BookstoreReport{}, fmt.Errorf("scene: bookstore %q produced no geometry", norm.preset)
	}

	nodeName := "bookstore_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, BookstoreReport{}, err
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

	report := BookstoreReport{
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

// BuildBookstoreSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated vintage bookstore
// GLB asset under warm interior window light and brass reading-lamp accent lighting.
func BuildBookstoreSceneDoc(glbRelPath string, report BookstoreReport) *sceneformat.SceneDoc {
	pal, ok := bkstResolvePalette(report.Style)
	if !ok {
		pal, _ = bkstResolvePalette(DefaultBookstoreStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.50)

	az := 0.52
	el := 0.28
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.85, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := bkstLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(44)
	near := float32(0.05)
	far := float32(max(100.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.75)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "bookstore_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    bkstRoundF32(camX),
			Y:    bkstRoundF32(camY),
			PosZ: bkstRoundF32(camZ),
			RotX: bkstRoundF32(camPitch),
			RotY: bkstRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "window_key",
			Name: "Bookshop Window Key",
			X:    bkstRoundF32(cx - dist*0.62),
			Y:    bkstRoundF32(cy + dist*1.05),
			PosZ: bkstRoundF32(cz + dist*0.60),
			RotX: -0.72,
			RotY: -0.52,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "interior_rim",
			Name: "Bookshop Interior Rim",
			X:    bkstRoundF32(cx + dist*0.76),
			Y:    bkstRoundF32(cy + dist*0.48),
			PosZ: bkstRoundF32(cz - dist*0.74),
			RotX: -0.34,
			RotY: 2.32,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "lamp_accent",
			Name: "Banker Lamp Accent",
			X:    bkstRoundF32(cx + spanX*0.26),
			Y:    bkstRoundF32(max(1.2, spanY*0.62)),
			PosZ: bkstRoundF32(cz + spanZ*0.22),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     bkstRoundF32(max(5.5, radius*3.2)),
			},
		},
		{
			ID:    modelID,
			Name:  "Bookstore " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Vintage Bookstore - " + report.Type,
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

// BuildBookstoreSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated vintage bookstore, coffee-roastery, or antique shop asset.
func BuildBookstoreSceneYAML(glbRelPath string, report BookstoreReport) ([]byte, error) {
	doc := BuildBookstoreSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate bookstore scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode bookstore scene: %w", err)
	}
	return raw, nil
}

func bkstLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(bkstClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func bkstRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
