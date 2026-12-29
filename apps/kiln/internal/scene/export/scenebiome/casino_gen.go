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

// Supported procedural casino, VIP lounge, and gaming hall prop presets for BuildCasino.
const (
	CasinoTypeRouletteTable  = "roulette-table"
	CasinoTypeBlackjackTable = "blackjack-table"
	CasinoTypeSlotMachine    = "slot-machine"
	CasinoTypePokerTable     = "poker-table"
	CasinoTypeChipCage       = "chip-cage"
	CasinoTypeNeonArch       = "neon-arch"
	CasinoTypeBarStoolSet    = "bar-stool-set"
	CasinoTypeCasinoFloor    = "casino-floor"
)

// Supported material and lighting styles for BuildCasino.
const (
	CasinoStyleVegasGold   = "vegas-gold"
	CasinoStyleMonteCarlo  = "monte-carlo"
	CasinoStyleCyberNeon   = "cyber-neon"
	CasinoStyleVintageNoir = "vintage-noir"
)

// Default parameters for procedural casino and gaming hall generation.
const (
	DefaultCasinoType  = CasinoTypeRouletteTable
	DefaultCasinoStyle = CasinoStyleVegasGold
	DefaultCasinoSeed  = int64(1)
)

// CasinoTypes returns all 8 supported casino and gaming hall preset names in canonical order.
func CasinoTypes() []string {
	return []string{
		CasinoTypeRouletteTable,
		CasinoTypeBlackjackTable,
		CasinoTypeSlotMachine,
		CasinoTypePokerTable,
		CasinoTypeChipCage,
		CasinoTypeNeonArch,
		CasinoTypeBarStoolSet,
		CasinoTypeCasinoFloor,
	}
}

// CasinoStyles returns all 4 supported casino material style names in canonical order.
func CasinoStyles() []string {
	return []string{
		CasinoStyleVegasGold,
		CasinoStyleMonteCarlo,
		CasinoStyleCyberNeon,
		CasinoStyleVintageNoir,
	}
}

// CasinoOptions configures procedural casino, VIP lounge, and gaming hall prop generation.
// Generated assets rest flush on Y = 0 with deterministic geometry, UVs, outward unit normals,
// tangents, and rich multi-material PBR slots.
type CasinoOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// CasinoReport summarizes a generated procedural casino or gaming hall asset.
type CasinoReport struct {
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

type csnoMatDef struct {
	Color     math3d.Vec4 `json:"-" yaml:"-" xml:"-"`
	Roughness float32     `json:"-" yaml:"-" xml:"-"`
	Metallic  float32     `json:"-" yaml:"-" xml:"-"`
	Emissive  math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
}

type csnoPalette struct {
	baizeFelt        csnoMatDef
	mahoganyWood     csnoMatDef
	stitchedLeather  csnoMatDef
	velvetUpholstery csnoMatDef
	polishedBrass    csnoMatDef
	chromeSteel      csnoMatDef
	veinedMarble     csnoMatDef
	obsidianTrim     csnoMatDef
	chipRed          csnoMatDef
	chipGold         csnoMatDef
	displayGlass     csnoMatDef
	neonPrimary      csnoMatDef
	neonAccent       csnoMatDef
	reelEmissive     csnoMatDef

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

type csnoDims struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

type csnoResolvedOptions struct {
	preset  string
	style   string
	defDims csnoDims
	width   float64
	depth   float64
	height  float64
	seed    int64
	palette csnoPalette
}

func csnoDefaultDims(preset string) (csnoDims, bool) {
	switch preset {
	case CasinoTypeRouletteTable:
		return csnoDims{Width: 2.50, Depth: 1.32, Height: 0.96}, true
	case CasinoTypeBlackjackTable:
		return csnoDims{Width: 2.10, Depth: 1.50, Height: 0.94}, true
	case CasinoTypeSlotMachine:
		return csnoDims{Width: 0.78, Depth: 0.72, Height: 1.92}, true
	case CasinoTypePokerTable:
		return csnoDims{Width: 2.60, Depth: 1.70, Height: 0.92}, true
	case CasinoTypeChipCage:
		return csnoDims{Width: 3.20, Depth: 1.40, Height: 2.65}, true
	case CasinoTypeNeonArch:
		return csnoDims{Width: 3.40, Depth: 0.78, Height: 3.15}, true
	case CasinoTypeBarStoolSet:
		return csnoDims{Width: 1.90, Depth: 1.90, Height: 1.18}, true
	case CasinoTypeCasinoFloor:
		return csnoDims{Width: 7.40, Depth: 6.20, Height: 3.25}, true
	default:
		return csnoDims{}, false
	}
}

func csnoHexColor(hex string) math3d.Vec4 {
	return csnoHexColorAlpha(hex, 1.0)
}

func csnoHexColorAlpha(hex string, alpha float32) math3d.Vec4 {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: alpha}
	}
	var r, g, b uint8
	_, _ = fmt.Sscanf(s, "%02x%02x%02x", &r, &g, &b)
	return math3d.Vec4{
		X: float32(r) / 255.0,
		Y: float32(g) / 255.0,
		Z: float32(b) / 255.0,
		W: alpha,
	}
}

func csnoHexEmissive(hex string, strength float32) math3d.Vec3 {
	c := csnoHexColor(hex)
	return math3d.Vec3{X: c.X * strength, Y: c.Y * strength, Z: c.Z * strength}
}

func csnoResolvePalette(style string) (csnoPalette, bool) {
	switch style {
	case CasinoStyleVegasGold:
		return csnoPalette{
			baizeFelt:        csnoMatDef{Color: csnoHexColor("#0e5a36"), Roughness: 0.88, Metallic: 0.0},
			mahoganyWood:     csnoMatDef{Color: csnoHexColor("#541f14"), Roughness: 0.34, Metallic: 0.02},
			stitchedLeather:  csnoMatDef{Color: csnoHexColor("#1d1614"), Roughness: 0.44, Metallic: 0.04},
			velvetUpholstery: csnoMatDef{Color: csnoHexColor("#7a1420"), Roughness: 0.82, Metallic: 0.0},
			polishedBrass:    csnoMatDef{Color: csnoHexColor("#d9a944"), Roughness: 0.18, Metallic: 0.94},
			chromeSteel:      csnoMatDef{Color: csnoHexColor("#d8dde4"), Roughness: 0.14, Metallic: 0.96},
			veinedMarble:     csnoMatDef{Color: csnoHexColor("#e7dfd0"), Roughness: 0.26, Metallic: 0.02},
			obsidianTrim:     csnoMatDef{Color: csnoHexColor("#18161a"), Roughness: 0.36, Metallic: 0.10},
			chipRed:          csnoMatDef{Color: csnoHexColor("#b81d24"), Roughness: 0.40, Metallic: 0.05},
			chipGold:         csnoMatDef{Color: csnoHexColor("#f0d890"), Roughness: 0.36, Metallic: 0.16},
			displayGlass:     csnoMatDef{Color: csnoHexColorAlpha("#d4ecf2", 0.28), Roughness: 0.06, Metallic: 0.10},
			neonPrimary:      csnoMatDef{Color: csnoHexColor("#ffbf38"), Roughness: 0.20, Metallic: 0.0, Emissive: csnoHexEmissive("#ffba28", 2.8)},
			neonAccent:       csnoMatDef{Color: csnoHexColor("#ff2d55"), Roughness: 0.20, Metallic: 0.0, Emissive: csnoHexEmissive("#ff244e", 2.6)},
			reelEmissive:     csnoMatDef{Color: csnoHexColor("#fff2cf"), Roughness: 0.24, Metallic: 0.0, Emissive: csnoHexEmissive("#ffe9b0", 1.9)},
			skyZenith:        "#09060d",
			skyHorizon:       "#251624",
			skyGround:        "#140b0e",
			ambientHex:       "#ffe6c2",
			fogHex:           "#1c1118",
			keyHex:           "#ffdca6",
			rimHex:           "#ff5b7c",
			pointHex:         "#ffc252",
			ambInt:           0.38,
			iblInt:           0.54,
			keyInt:           2.25,
			rimInt:           1.05,
			pointInt:         2.80,
			exposure:         1.08,
			fogDensity:       0.011,
		}, true
	case CasinoStyleMonteCarlo:
		return csnoPalette{
			baizeFelt:        csnoMatDef{Color: csnoHexColor("#124833"), Roughness: 0.88, Metallic: 0.0},
			mahoganyWood:     csnoMatDef{Color: csnoHexColor("#61291b"), Roughness: 0.30, Metallic: 0.02},
			stitchedLeather:  csnoMatDef{Color: csnoHexColor("#44161a"), Roughness: 0.42, Metallic: 0.04},
			velvetUpholstery: csnoMatDef{Color: csnoHexColor("#1a3852"), Roughness: 0.84, Metallic: 0.0},
			polishedBrass:    csnoMatDef{Color: csnoHexColor("#e0be6b"), Roughness: 0.20, Metallic: 0.92},
			chromeSteel:      csnoMatDef{Color: csnoHexColor("#cdd3da"), Roughness: 0.16, Metallic: 0.95},
			veinedMarble:     csnoMatDef{Color: csnoHexColor("#f1ece2"), Roughness: 0.22, Metallic: 0.02},
			obsidianTrim:     csnoMatDef{Color: csnoHexColor("#1f2228"), Roughness: 0.38, Metallic: 0.08},
			chipRed:          csnoMatDef{Color: csnoHexColor("#9e1f2c"), Roughness: 0.40, Metallic: 0.04},
			chipGold:         csnoMatDef{Color: csnoHexColor("#f5e6c4"), Roughness: 0.36, Metallic: 0.12},
			displayGlass:     csnoMatDef{Color: csnoHexColorAlpha("#e2f0f5", 0.26), Roughness: 0.05, Metallic: 0.10},
			neonPrimary:      csnoMatDef{Color: csnoHexColor("#ffe2a8"), Roughness: 0.22, Metallic: 0.0, Emissive: csnoHexEmissive("#ffd88a", 2.3)},
			neonAccent:       csnoMatDef{Color: csnoHexColor("#54c8a6"), Roughness: 0.22, Metallic: 0.0, Emissive: csnoHexEmissive("#42ba96", 1.9)},
			reelEmissive:     csnoMatDef{Color: csnoHexColor("#fff6e4"), Roughness: 0.24, Metallic: 0.0, Emissive: csnoHexEmissive("#fff0d4", 1.7)},
			skyZenith:        "#0c101c",
			skyHorizon:       "#2b242a",
			skyGround:        "#181416",
			ambientHex:       "#f5e7d2",
			fogHex:           "#211d20",
			keyHex:           "#ffe9c7",
			rimHex:           "#8bc4d8",
			pointHex:         "#ffd68a",
			ambInt:           0.44,
			iblInt:           0.60,
			keyInt:           2.10,
			rimInt:           0.90,
			pointInt:         2.40,
			exposure:         1.06,
			fogDensity:       0.009,
		}, true
	case CasinoStyleCyberNeon:
		return csnoPalette{
			baizeFelt:        csnoMatDef{Color: csnoHexColor("#0b3b49"), Roughness: 0.82, Metallic: 0.04},
			mahoganyWood:     csnoMatDef{Color: csnoHexColor("#1d1c29"), Roughness: 0.28, Metallic: 0.18},
			stitchedLeather:  csnoMatDef{Color: csnoHexColor("#151822"), Roughness: 0.40, Metallic: 0.08},
			velvetUpholstery: csnoMatDef{Color: csnoHexColor("#44144a"), Roughness: 0.78, Metallic: 0.04},
			polishedBrass:    csnoMatDef{Color: csnoHexColor("#c49a52"), Roughness: 0.20, Metallic: 0.94},
			chromeSteel:      csnoMatDef{Color: csnoHexColor("#d6e2ec"), Roughness: 0.12, Metallic: 0.98},
			veinedMarble:     csnoMatDef{Color: csnoHexColor("#262a36"), Roughness: 0.24, Metallic: 0.08},
			obsidianTrim:     csnoMatDef{Color: csnoHexColor("#0e1018"), Roughness: 0.30, Metallic: 0.18},
			chipRed:          csnoMatDef{Color: csnoHexColor("#e62472"), Roughness: 0.34, Metallic: 0.10},
			chipGold:         csnoMatDef{Color: csnoHexColor("#38e4f0"), Roughness: 0.34, Metallic: 0.16},
			displayGlass:     csnoMatDef{Color: csnoHexColorAlpha("#80e8ff", 0.28), Roughness: 0.06, Metallic: 0.14},
			neonPrimary:      csnoMatDef{Color: csnoHexColor("#ff24b8"), Roughness: 0.18, Metallic: 0.0, Emissive: csnoHexEmissive("#ff1cb0", 3.2)},
			neonAccent:       csnoMatDef{Color: csnoHexColor("#14f0ff"), Roughness: 0.18, Metallic: 0.0, Emissive: csnoHexEmissive("#0ce8ff", 3.0)},
			reelEmissive:     csnoMatDef{Color: csnoHexColor("#b8f4ff"), Roughness: 0.20, Metallic: 0.0, Emissive: csnoHexEmissive("#6ae8ff", 2.2)},
			skyZenith:        "#050412",
			skyHorizon:       "#170c2e",
			skyGround:        "#090814",
			ambientHex:       "#b2d4ff",
			fogHex:           "#100a22",
			keyHex:           "#9ceeff",
			rimHex:           "#ff36b8",
			pointHex:         "#22e8ff",
			ambInt:           0.34,
			iblInt:           0.50,
			keyInt:           1.95,
			rimInt:           1.35,
			pointInt:         3.10,
			exposure:         1.10,
			fogDensity:       0.013,
		}, true
	case CasinoStyleVintageNoir:
		return csnoPalette{
			baizeFelt:        csnoMatDef{Color: csnoHexColor("#5e1720"), Roughness: 0.90, Metallic: 0.0},
			mahoganyWood:     csnoMatDef{Color: csnoHexColor("#3a1e16"), Roughness: 0.42, Metallic: 0.02},
			stitchedLeather:  csnoMatDef{Color: csnoHexColor("#261a14"), Roughness: 0.50, Metallic: 0.04},
			velvetUpholstery: csnoMatDef{Color: csnoHexColor("#402026"), Roughness: 0.86, Metallic: 0.0},
			polishedBrass:    csnoMatDef{Color: csnoHexColor("#a88642"), Roughness: 0.28, Metallic: 0.88},
			chromeSteel:      csnoMatDef{Color: csnoHexColor("#aeb4bc"), Roughness: 0.22, Metallic: 0.92},
			veinedMarble:     csnoMatDef{Color: csnoHexColor("#b8afa2"), Roughness: 0.34, Metallic: 0.02},
			obsidianTrim:     csnoMatDef{Color: csnoHexColor("#171514"), Roughness: 0.44, Metallic: 0.06},
			chipRed:          csnoMatDef{Color: csnoHexColor("#8e1c1c"), Roughness: 0.46, Metallic: 0.04},
			chipGold:         csnoMatDef{Color: csnoHexColor("#d8c6a4"), Roughness: 0.42, Metallic: 0.10},
			displayGlass:     csnoMatDef{Color: csnoHexColorAlpha("#c8d0d4", 0.26), Roughness: 0.08, Metallic: 0.08},
			neonPrimary:      csnoMatDef{Color: csnoHexColor("#ffaa48"), Roughness: 0.24, Metallic: 0.0, Emissive: csnoHexEmissive("#ff9c32", 2.2)},
			neonAccent:       csnoMatDef{Color: csnoHexColor("#d93842"), Roughness: 0.24, Metallic: 0.0, Emissive: csnoHexEmissive("#cc2934", 1.9)},
			reelEmissive:     csnoMatDef{Color: csnoHexColor("#f4dec0"), Roughness: 0.28, Metallic: 0.0, Emissive: csnoHexEmissive("#ebd0a6", 1.5)},
			skyZenith:        "#080708",
			skyHorizon:       "#1f1a18",
			skyGround:        "#0e0c0b",
			ambientHex:       "#e2cfb8",
			fogHex:           "#181412",
			keyHex:           "#ffcf96",
			rimHex:           "#8aa0b8",
			pointHex:         "#ff9e44",
			ambInt:           0.32,
			iblInt:           0.44,
			keyInt:           2.00,
			rimInt:           0.85,
			pointInt:         2.35,
			exposure:         1.02,
			fogDensity:       0.014,
		}, true
	default:
		return csnoPalette{}, false
	}
}

func csnoIsPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func csnoResolveOptions(opts CasinoOptions) (csnoResolvedOptions, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultCasinoType
	}
	defDims, ok := csnoDefaultDims(preset)
	if !ok {
		return csnoResolvedOptions{}, fmt.Errorf("scene: unsupported casino type %q (want one of: %s)", opts.Type, strings.Join(CasinoTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultCasinoStyle
	}
	pal, ok := csnoResolvePalette(style)
	if !ok {
		return csnoResolvedOptions{}, fmt.Errorf("scene: unsupported casino style %q (want one of: %s)", opts.Style, strings.Join(CasinoStyles(), ", "))
	}

	w := opts.Width
	if w == 0 {
		w = defDims.Width
	} else if !csnoIsPositiveFinite(w) {
		return csnoResolvedOptions{}, fmt.Errorf("scene: casino width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defDims.Depth
	} else if !csnoIsPositiveFinite(d) {
		return csnoResolvedOptions{}, fmt.Errorf("scene: casino depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defDims.Height
	} else if !csnoIsPositiveFinite(h) {
		return csnoResolvedOptions{}, fmt.Errorf("scene: casino height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultCasinoSeed
	}

	return csnoResolvedOptions{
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

// csnoRNG is a deterministic xorshift64* PRNG for casino prop layout variations.
type csnoRNG struct {
	state uint64
}

func csnoNewRNG(seed int64) *csnoRNG {
	s := uint64(seed) ^ 0x434153494e4f3737
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &csnoRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *csnoRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *csnoRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *csnoRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

func (r *csnoRNG) IntN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// csnoMeshBuilder accumulates indexed triangle geometry with world-scale UVs and outward unit normals.
type csnoMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func csnoNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func csnoCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func csnoSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func csnoScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func csnoClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func csnoTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *csnoMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *csnoMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := csnoNormalize3(n)
	i0 := b.AddVertex(p0, nn, csnoTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, csnoTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, csnoTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *csnoMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := csnoNormalize3(n)
	i0 := b.AddVertex(p0, nn, csnoTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, csnoTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, csnoTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, csnoTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

func (b *csnoMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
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

func (b *csnoMeshBuilder) AddRotatedBoxY(cx, cz, sx, sz, y0, y1, yawRad float64) {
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

func (b *csnoMeshBuilder) AddTaperedBox(cx, cz, y0, y1, sx0, sz0, sx1, sz1 float64) {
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
	b.AddQuad(b01, b11, t11, t01, csnoCross3(csnoSub3(b11, b01), csnoSub3(t01, b01)))
	b.AddQuad(b10, b00, t00, t10, csnoCross3(csnoSub3(b00, b10), csnoSub3(t10, b10)))
	b.AddQuad(b11, b10, t10, t11, csnoCross3(csnoSub3(b10, b11), csnoSub3(t11, b11)))
	b.AddQuad(b00, b01, t01, t00, csnoCross3(csnoSub3(b01, b00), csnoSub3(t00, b00)))
}

func (b *csnoMeshBuilder) AddCylinderY(cx, cz, y0, y1, rBot, rTop float64, segs int) {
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

// addCylinderX emits a horizontal cylinder aligned along the X axis (used for slot machine reels).
func (b *csnoMeshBuilder) AddCylinderX(x0, x1, cy, cz, r float64, segs int) {
	if x1 <= x0+1e-7 || r <= 1e-7 || segs < 3 {
		return
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(0.5*(a0+a1)), math.Sin(0.5*(a0+a1))

		pl0 := [3]float64{x0, cy + r*c0, cz + r*s0}
		pl1 := [3]float64{x0, cy + r*c1, cz + r*s1}
		pr0 := [3]float64{x1, cy + r*c0, cz + r*s0}
		pr1 := [3]float64{x1, cy + r*c1, cz + r*s1}

		nSide := [3]float64{0, cm, sm}
		b.AddQuad(pl0, pr0, pr1, pl1, nSide)
		b.AddTri([3]float64{x0, cy, cz}, pl1, pl0, [3]float64{-1, 0, 0})
		b.AddTri([3]float64{x1, cy, cz}, pr0, pr1, [3]float64{1, 0, 0})
	}
}

// addHollowRingY emits a vertical annular ring (outerR > innerR) from y0 to y1.
func (b *csnoMeshBuilder) AddHollowRingY(cx, cz, y0, y1, innerR, outerR float64, segs int) {
	if y1 <= y0+1e-7 || outerR <= innerR+1e-7 || segs < 3 {
		return
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(0.5*(a0+a1)), math.Sin(0.5*(a0+a1))

		ob0 := [3]float64{cx + outerR*c0, y0, cz + outerR*s0}
		ob1 := [3]float64{cx + outerR*c1, y0, cz + outerR*s1}
		ot0 := [3]float64{cx + outerR*c0, y1, cz + outerR*s0}
		ot1 := [3]float64{cx + outerR*c1, y1, cz + outerR*s1}

		ib0 := [3]float64{cx + innerR*c0, y0, cz + innerR*s0}
		ib1 := [3]float64{cx + innerR*c1, y0, cz + innerR*s1}
		it0 := [3]float64{cx + innerR*c0, y1, cz + innerR*s0}
		it1 := [3]float64{cx + innerR*c1, y1, cz + innerR*s1}

		b.AddQuad(ob1, ob0, ot0, ot1, [3]float64{cm, 0, sm})
		b.AddQuad(ib0, ib1, it1, it0, [3]float64{-cm, 0, -sm})
		b.AddQuad(it0, it1, ot1, ot0, [3]float64{0, 1, 0})
		b.AddQuad(ob0, ob1, ib1, ib0, [3]float64{0, -1, 0})
	}
}

// addOvalSlabY emits a solid elliptical prism centered at (cx, cz) from y0 to y1.
func (b *csnoMeshBuilder) addOvalSlabY(cx, cz, y0, y1, rx, rz float64, segs int) {
	if y1 <= y0+1e-7 || rx <= 1e-7 || rz <= 1e-7 || segs < 6 {
		return
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(0.5*(a0+a1)), math.Sin(0.5*(a0+a1))

		pb0 := [3]float64{cx + rx*c0, y0, cz + rz*s0}
		pb1 := [3]float64{cx + rx*c1, y0, cz + rz*s1}
		pt0 := [3]float64{cx + rx*c0, y1, cz + rz*s0}
		pt1 := [3]float64{cx + rx*c1, y1, cz + rz*s1}

		nSide := csnoNormalize3([3]float64{cm / rx, 0, sm / rz})
		b.AddQuad(pb1, pb0, pt0, pt1, nSide)
		b.AddTri([3]float64{cx, y0, cz}, pb0, pb1, [3]float64{0, -1, 0})
		b.AddTri([3]float64{cx, y1, cz}, pt1, pt0, [3]float64{0, 1, 0})
	}
}

// addOvalRingY emits a hollow elliptical rail from y0 to y1 (outerRx > innerRx, outerRz > innerRz).
func (b *csnoMeshBuilder) addOvalRingY(cx, cz, y0, y1, innerRx, innerRz, outerRx, outerRz float64, segs int) {
	if y1 <= y0+1e-7 || outerRx <= innerRx+1e-7 || outerRz <= innerRz+1e-7 || segs < 6 {
		return
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(0.5*(a0+a1)), math.Sin(0.5*(a0+a1))

		ob0 := [3]float64{cx + outerRx*c0, y0, cz + outerRz*s0}
		ob1 := [3]float64{cx + outerRx*c1, y0, cz + outerRz*s1}
		ot0 := [3]float64{cx + outerRx*c0, y1, cz + outerRz*s0}
		ot1 := [3]float64{cx + outerRx*c1, y1, cz + outerRz*s1}

		ib0 := [3]float64{cx + innerRx*c0, y0, cz + innerRz*s0}
		ib1 := [3]float64{cx + innerRx*c1, y0, cz + innerRz*s1}
		it0 := [3]float64{cx + innerRx*c0, y1, cz + innerRz*s0}
		it1 := [3]float64{cx + innerRx*c1, y1, cz + innerRz*s1}

		nOut := csnoNormalize3([3]float64{cm / outerRx, 0, sm / outerRz})
		nIn := csnoNormalize3([3]float64{-cm / innerRx, 0, -sm / innerRz})
		b.AddQuad(ob1, ob0, ot0, ot1, nOut)
		b.AddQuad(ib0, ib1, it1, it0, nIn)
		b.AddQuad(it0, it1, ot1, ot0, [3]float64{0, 1, 0})
		b.AddQuad(ob0, ob1, ib1, ib0, [3]float64{0, -1, 0})
	}
}

// addSemiDiscY emits a semicircular slab in XZ facing +Z (angles 0..Pi) centered at (cx, cz) from y0 to y1.
func (b *csnoMeshBuilder) addSemiDiscY(cx, cz, y0, y1, rx, rz float64, segs int) {
	if y1 <= y0+1e-7 || rx <= 1e-7 || rz <= 1e-7 || segs < 4 {
		return
	}
	for i := range segs {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(0.5*(a0+a1)), math.Sin(0.5*(a0+a1))

		pb0 := [3]float64{cx + rx*c0, y0, cz + rz*s0}
		pb1 := [3]float64{cx + rx*c1, y0, cz + rz*s1}
		pt0 := [3]float64{cx + rx*c0, y1, cz + rz*s0}
		pt1 := [3]float64{cx + rx*c1, y1, cz + rz*s1}

		nSide := csnoNormalize3([3]float64{cm / rx, 0, sm / rz})
		b.AddQuad(pb1, pb0, pt0, pt1, nSide)
		b.AddTri([3]float64{cx, y0, cz}, pb0, pb1, [3]float64{0, -1, 0})
		b.AddTri([3]float64{cx, y1, cz}, pt1, pt0, [3]float64{0, 1, 0})
	}
	// Flat dealer-side back face along z = cz.
	b.AddQuad(
		[3]float64{cx + rx, y0, cz},
		[3]float64{cx - rx, y0, cz},
		[3]float64{cx - rx, y1, cz},
		[3]float64{cx + rx, y1, cz},
		[3]float64{0, 0, -1},
	)
}

// addSemiArcRailY emits a semicircular padded rail around the +Z rim of a blackjack table.
func (b *csnoMeshBuilder) addSemiArcRailY(cx, cz, y0, y1, innerRx, innerRz, outerRx, outerRz float64, segs int) {
	if y1 <= y0+1e-7 || outerRx <= innerRx+1e-7 || outerRz <= innerRz+1e-7 || segs < 4 {
		return
	}
	for i := range segs {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(0.5*(a0+a1)), math.Sin(0.5*(a0+a1))

		ob0 := [3]float64{cx + outerRx*c0, y0, cz + outerRz*s0}
		ob1 := [3]float64{cx + outerRx*c1, y0, cz + outerRz*s1}
		ot0 := [3]float64{cx + outerRx*c0, y1, cz + outerRz*s0}
		ot1 := [3]float64{cx + outerRx*c1, y1, cz + outerRz*s1}

		ib0 := [3]float64{cx + innerRx*c0, y0, cz + innerRz*s0}
		ib1 := [3]float64{cx + innerRx*c1, y0, cz + innerRz*s1}
		it0 := [3]float64{cx + innerRx*c0, y1, cz + innerRz*s0}
		it1 := [3]float64{cx + innerRx*c1, y1, cz + innerRz*s1}

		nOut := csnoNormalize3([3]float64{cm / outerRx, 0, sm / outerRz})
		nIn := csnoNormalize3([3]float64{-cm / innerRx, 0, -sm / innerRz})
		b.AddQuad(ob1, ob0, ot0, ot1, nOut)
		b.AddQuad(ib0, ib1, it1, it0, nIn)
		b.AddQuad(it0, it1, ot1, ot0, [3]float64{0, 1, 0})
		b.AddQuad(ob0, ob1, ib1, ib0, [3]float64{0, -1, 0})
	}
	// End caps at angle 0 (+X) and angle Pi (-X).
	b.AddQuad(
		[3]float64{cx + outerRx, y0, cz},
		[3]float64{cx + innerRx, y0, cz},
		[3]float64{cx + innerRx, y1, cz},
		[3]float64{cx + outerRx, y1, cz},
		[3]float64{0, 0, -1},
	)
	b.AddQuad(
		[3]float64{cx - innerRx, y0, cz},
		[3]float64{cx - outerRx, y0, cz},
		[3]float64{cx - outerRx, y1, cz},
		[3]float64{cx - innerRx, y1, cz},
		[3]float64{0, 0, -1},
	)
}

func (b *csnoMeshBuilder) AddFrustum(p0, p1 [3]float64, r0, r1 float64, segs int) {
	if (r0 <= 1e-7 && r1 <= 1e-7) || segs < 3 {
		return
	}
	axis := csnoSub3(p1, p0)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length <= 1e-7 {
		return
	}
	dir := csnoScale3(axis, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := csnoNormalize3(csnoCross3(up, dir))
	v := csnoNormalize3(csnoCross3(dir, u))

	dr := r0 - r1
	slopeLen := math.Hypot(length, dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(0.5*(a0+a1)), math.Sin(0.5*(a0+a1))

		rad := func(c, s float64) [3]float64 {
			return [3]float64{u[0]*c + v[0]*s, u[1]*c + v[1]*s, u[2]*c + v[2]*s}
		}
		d0 := rad(c0, s0)
		d1 := rad(c1, s1)
		dm := rad(cm, sm)

		q0 := [3]float64{p0[0] + d0[0]*r0, p0[1] + d0[1]*r0, p0[2] + d0[2]*r0}
		q1 := [3]float64{p0[0] + d1[0]*r0, p0[1] + d1[1]*r0, p0[2] + d1[2]*r0}
		t0 := [3]float64{p1[0] + d0[0]*r1, p1[1] + d0[1]*r1, p1[2] + d0[2]*r1}
		t1 := [3]float64{p1[0] + d1[0]*r1, p1[1] + d1[1]*r1, p1[2] + d1[2]*r1}

		nSide := csnoNormalize3([3]float64{
			dm[0]*nRadial + dir[0]*nAxial,
			dm[1]*nRadial + dir[1]*nAxial,
			dm[2]*nRadial + dir[2]*nAxial,
		})
		if r1 <= 1e-6 {
			b.AddTri(q0, q1, p1, nSide)
		} else if r0 <= 1e-6 {
			b.AddTri(p0, t1, t0, nSide)
		} else {
			b.AddQuad(q0, q1, t1, t0, nSide)
		}
		if r0 > 1e-6 {
			b.AddTri(p0, q1, q0, csnoScale3(dir, -1))
		}
		if r1 > 1e-6 {
			b.AddTri(p1, t0, t1, dir)
		}
	}
}

func (b *csnoMeshBuilder) AddStrut(p0, p1 [3]float64, r float64, segs int) {
	b.AddFrustum(p0, p1, r, r, segs)
}

func (b *csnoMeshBuilder) AddSphere(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 || rings < 2 || segs < 3 {
		return
	}
	pt := func(phi, theta float64) ([3]float64, [3]float64) {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		p := [3]float64{cx + rx*sp*ct, cy + ry*cp, cz + rz*sp*st}
		n := csnoNormalize3([3]float64{(sp * ct) / rx, cp / ry, (sp * st) / rz})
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
				i0 := b.AddVertex(v00, n00, csnoTriplanarUV(v00, n00))
				i1 := b.AddVertex(v11, n11, csnoTriplanarUV(v11, n11))
				i2 := b.AddVertex(v10, n10, csnoTriplanarUV(v10, n10))
				b.Idx = append(b.Idx, i0, i1, i2)
			} else if r == rings-1 {
				i0 := b.AddVertex(v00, n00, csnoTriplanarUV(v00, n00))
				i1 := b.AddVertex(v01, n01, csnoTriplanarUV(v01, n01))
				i2 := b.AddVertex(v10, n10, csnoTriplanarUV(v10, n10))
				b.Idx = append(b.Idx, i0, i1, i2)
			} else {
				i0 := b.AddVertex(v00, n00, csnoTriplanarUV(v00, n00))
				i1 := b.AddVertex(v01, n01, csnoTriplanarUV(v01, n01))
				i2 := b.AddVertex(v11, n11, csnoTriplanarUV(v11, n11))
				i3 := b.AddVertex(v10, n10, csnoTriplanarUV(v10, n10))
				b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
			}
		}
	}
}

func (b *csnoMeshBuilder) AddArchRing(cx, cy, z0, z1, innerR, outerR float64, segs int) {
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

		b.AddQuad(in0F, out0F, out1F, in1F, [3]float64{0, 0, 1})
		b.AddQuad(out0B, in0B, in1B, out1B, [3]float64{0, 0, -1})
		b.AddQuad(out0F, out0B, out1B, out1F, [3]float64{cm, sm, 0})
		b.AddQuad(in0B, in0F, in1F, in1B, [3]float64{-cm, -sm, 0})
	}
}

func (b *csnoMeshBuilder) AddTorusY(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-7 || minorR <= 1e-7 || majorSegs < 4 || minorSegs < 3 {
		return
	}
	pt := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		p := [3]float64{cx + r*cu, cy + minorR*sv, cz + r*su}
		n := csnoNormalize3([3]float64{cv * cu, sv, cv * su})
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
			i0 := b.AddVertex(p00, n00, csnoTriplanarUV(p00, n00))
			i1 := b.AddVertex(p01, n01, csnoTriplanarUV(p01, n01))
			i2 := b.AddVertex(p11, n11, csnoTriplanarUV(p11, n11))
			i3 := b.AddVertex(p10, n10, csnoTriplanarUV(p10, n10))
			b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
		}
	}
}

func (b *csnoMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		p := b.Pos[i]
		b.Pos[i] = math3d.Vec3{
			X: float32(float64(p.X) * sx),
			Y: float32(float64(p.Y)*sy + dy),
			Z: float32(float64(p.Z) * sz),
		}
		n := b.Nrm[i]
		nn := csnoNormalize3([3]float64{float64(n.X) * invX, float64(n.Y) * invY, float64(n.Z) * invZ})
		b.Nrm[i] = math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])}
	}
}

type csnoBuilderSet struct {
	baizeFelt        csnoMeshBuilder
	mahoganyWood     csnoMeshBuilder
	stitchedLeather  csnoMeshBuilder
	velvetUpholstery csnoMeshBuilder
	polishedBrass    csnoMeshBuilder
	chromeSteel      csnoMeshBuilder
	veinedMarble     csnoMeshBuilder
	obsidianTrim     csnoMeshBuilder
	chipRed          csnoMeshBuilder
	chipGold         csnoMeshBuilder
	displayGlass     csnoMeshBuilder
	neonPrimary      csnoMeshBuilder
	neonAccent       csnoMeshBuilder
	reelEmissive     csnoMeshBuilder
}

func csnoAllBuilders(bs *csnoBuilderSet) []*csnoMeshBuilder {
	return []*csnoMeshBuilder{
		&bs.baizeFelt,
		&bs.mahoganyWood,
		&bs.stitchedLeather,
		&bs.velvetUpholstery,
		&bs.polishedBrass,
		&bs.chromeSteel,
		&bs.veinedMarble,
		&bs.obsidianTrim,
		&bs.chipRed,
		&bs.chipGold,
		&bs.displayGlass,
		&bs.neonPrimary,
		&bs.neonAccent,
		&bs.reelEmissive,
	}
}

func csnoBoundsY(bs *csnoBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range csnoAllBuilders(bs) {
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

func csnoMergeTransformed(dst, src *csnoBuilderSet, ox, oy, oz, yawRad float64) {
	c, s := math.Cos(yawRad), math.Sin(yawRad)
	dstList := csnoAllBuilders(dst)
	srcList := csnoAllBuilders(src)
	for bi := range dstList {
		d, sr := dstList[bi], srcList[bi]
		base := uint32(len(d.Pos))
		for i := range sr.Pos {
			p := sr.Pos[i]
			px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
			d.Pos = append(d.Pos, math3d.Vec3{
				X: float32(ox + px*c + pz*s),
				Y: float32(oy + py),
				Z: float32(oz - px*s + pz*c),
			})
			n := sr.Nrm[i]
			nx, ny, nz := float64(n.X), float64(n.Y), float64(n.Z)
			d.Nrm = append(d.Nrm, math3d.Vec3{
				X: float32(nx*c + nz*s),
				Y: float32(ny),
				Z: float32(-nx*s + nz*c),
			})
			d.Uv = append(d.Uv, sr.Uv[i])
		}
		for _, id := range sr.Idx {
			d.Idx = append(d.Idx, base+id)
		}
	}
}

// csnoAddChipStack places a neat stack of casino chips resting on surfaceY.
func csnoAddChipStack(bs *csnoBuilderSet, cx, cz, surfaceY float64, count int, red bool, rng *csnoRNG) {
	const chipR = 0.022
	const chipH = 0.0055
	if count < 1 {
		count = 1
	}
	y := surfaceY
	for i := range count {
		jx := rng.RangeF(-0.0012, 0.0012)
		jz := rng.RangeF(-0.0012, 0.0012)
		useRed := red
		if i%4 == 3 {
			useRed = !red
		}
		if useRed {
			bs.chipRed.AddCylinderY(cx+jx, cz+jz, y, y+chipH, chipR, chipR, 12)
		} else {
			bs.chipGold.AddCylinderY(cx+jx, cz+jz, y, y+chipH, chipR, chipR, 12)
		}
		y += chipH
	}
}

// csnoAddSwivelStool builds a chrome-and-velvet casino bar stool resting at y = 0.
func csnoAddSwivelStool(bs *csnoBuilderSet, cx, cz, seatH, yawRad float64) {
	// Weighted chrome disc base + central hydraulic column.
	bs.chromeSteel.AddCylinderY(cx, cz, 0.0, 0.025, 0.20, 0.18, 18)
	bs.chromeSteel.AddCylinderY(cx, cz, 0.025, seatH-0.06, 0.028, 0.026, 12)
	// Footrest ring + 4 spokes.
	footY := seatH * 0.36
	bs.chromeSteel.AddTorusY(cx, footY, cz, 0.17, 0.011, 18, 8)
	for i := range 4 {
		a := yawRad + float64(i)*0.5*math.Pi
		bs.chromeSteel.AddStrut(
			[3]float64{cx, footY, cz},
			[3]float64{cx + 0.165*math.Cos(a), footY, cz + 0.165*math.Sin(a)},
			0.009, 6,
		)
	}
	// Brass collar & velvet padded seat cushion.
	bs.polishedBrass.AddCylinderY(cx, cz, seatH-0.07, seatH-0.045, 0.14, 0.17, 16)
	bs.velvetUpholstery.AddCylinderY(cx, cz, seatH-0.045, seatH+0.035, 0.185, 0.18, 18)
	bs.polishedBrass.AddTorusY(cx, seatH-0.035, cz, 0.185, 0.010, 18, 8)
	// Curved low backrest oriented opposite yawRad (facing toward table center).
	backDist := 0.165
	bx := cx + backDist*math.Sin(yawRad)
	bz := cz + backDist*math.Cos(yawRad)
	bs.chromeSteel.AddStrut(
		[3]float64{cx + 0.12*math.Sin(yawRad), seatH - 0.04, cz + 0.12*math.Cos(yawRad)},
		[3]float64{bx, seatH + 0.16, bz},
		0.012, 8,
	)
	bs.velvetUpholstery.AddRotatedBoxY(bx, bz, 0.28, 0.055, seatH+0.08, seatH+0.25, yawRad)
	bs.polishedBrass.AddRotatedBoxY(bx, bz, 0.29, 0.020, seatH+0.24, seatH+0.265, yawRad)
}

// csnoAddLoungeChair builds a tufted VIP poker/lounge chair resting at y = 0.
func csnoAddLoungeChair(bs *csnoBuilderSet, cx, cz, yawRad float64) {
	c, s := math.Cos(yawRad), math.Sin(yawRad)
	xf := func(lx, lz float64) (float64, float64) {
		return cx + lx*c + lz*s, cz - lx*s + lz*c
	}
	// Four mahogany legs with brass ferrules.
	for _, sx := range []float64{-0.19, 0.19} {
		for _, sz := range []float64{-0.19, 0.19} {
			lx, lz := xf(sx, sz)
			bs.polishedBrass.AddCylinderY(lx, lz, 0.0, 0.06, 0.022, 0.020, 8)
			bs.mahoganyWood.AddCylinderY(lx, lz, 0.06, 0.44, 0.022, 0.024, 8)
		}
	}
	// Seat frame & leather cushion.
	bs.mahoganyWood.AddRotatedBoxY(cx, cz, 0.46, 0.46, 0.42, 0.46, yawRad)
	bs.stitchedLeather.AddRotatedBoxY(cx, cz, 0.44, 0.44, 0.46, 0.53, yawRad)
	// Backrest & armrests.
	bx, bz := xf(0, 0.20)
	bs.mahoganyWood.AddRotatedBoxY(bx, bz, 0.46, 0.04, 0.46, 0.90, yawRad)
	bs.velvetUpholstery.AddRotatedBoxY(bx-0.02*s, bz-0.02*c, 0.40, 0.05, 0.52, 0.87, yawRad)
	for _, side := range []float64{-0.21, 0.21} {
		ax, az := xf(side, 0.02)
		bs.mahoganyWood.AddRotatedBoxY(ax, az, 0.045, 0.38, 0.52, 0.68, yawRad)
		bs.stitchedLeather.AddRotatedBoxY(ax, az, 0.055, 0.36, 0.68, 0.71, yawRad)
	}
}

// 1. roulette-table: mahogany-rimmed green-felt table with recessed spinning brass-and-rosewood wheel bowl, pocket dividers, chip stacks.
func csnoBuildRouletteTable(bs *csnoBuilderSet, w, d, h float64, rng *csnoRNG) {
	hw, hd := w*0.5, d*0.5
	tableTopY := h * 0.86
	railTopY := h * 0.94

	// Twin fluted mahogany pedestals resting on plinths + brass footrail.
	for _, px := range []float64{-hw * 0.56, hw * 0.56} {
		bs.obsidianTrim.AddBox(px-0.28, px+0.28, 0.0, 0.04, -hd*0.64, hd*0.64)
		bs.polishedBrass.AddBox(px-0.25, px+0.25, 0.04, 0.07, -hd*0.58, hd*0.58)
		bs.mahoganyWood.AddTaperedBox(px, 0, 0.07, tableTopY-0.12, 0.34, hd*0.86, 0.42, hd*0.96)
		bs.polishedBrass.AddBox(px-0.22, px+0.22, tableTopY-0.14, tableTopY-0.11, -hd*0.50, hd*0.50)
	}
	// Brass stretcher footrail.
	bs.polishedBrass.AddStrut([3]float64{-hw * 0.56, 0.16, 0}, [3]float64{hw * 0.56, 0.16, 0}, 0.022, 10)
	bs.polishedBrass.AddStrut([3]float64{-hw * 0.72, 0.16, hd * 0.60}, [3]float64{hw * 0.72, 0.16, hd * 0.60}, 0.018, 10)
	bs.polishedBrass.AddStrut([3]float64{-hw * 0.72, 0.16, -hd * 0.60}, [3]float64{hw * 0.72, 0.16, -hd * 0.60}, 0.018, 10)

	// Main mahogany apron & tabletop base.
	bs.mahoganyWood.AddBox(-hw, hw, tableTopY-0.12, tableTopY, -hd, hd)
	// Outer mahogany & brass perimeter rim.
	rimW := 0.11
	bs.mahoganyWood.AddBox(-hw, hw, tableTopY, railTopY, hd-rimW, hd)
	bs.mahoganyWood.AddBox(-hw, hw, tableTopY, railTopY, -hd, -hd+rimW)
	bs.mahoganyWood.AddBox(-hw, -hw+rimW, tableTopY, railTopY, -hd+rimW, hd-rimW)
	bs.mahoganyWood.AddBox(hw-rimW, hw, tableTopY, railTopY, -hd+rimW, hd-rimW)
	// Brass inlay trim strips along the rim.
	bs.polishedBrass.AddBox(-hw+0.02, hw-0.02, railTopY, railTopY+0.012, hd-rimW+0.02, hd-rimW+0.045)
	bs.polishedBrass.AddBox(-hw+0.02, hw-0.02, railTopY, railTopY+0.012, -hd+rimW-0.045, -hd+rimW-0.02)

	// Green baize felt betting surface (right 62% of table).
	feltX0 := -hw + rimW + 0.01
	feltX1 := hw - rimW - 0.01
	feltZ0 := -hd + rimW + 0.01
	feltZ1 := hd - rimW - 0.01
	bs.baizeFelt.AddBox(feltX0, feltX1, tableTopY, tableTopY+0.016, feltZ0, feltZ1)

	// Recessed roulette wheel well on the left side (-X).
	wheelCX := -hw * 0.48
	wheelCZ := 0.0
	wheelOuterR := min(hd-rimW-0.05, hw*0.42)
	wheelMidR := wheelOuterR * 0.76
	wheelInnerR := wheelOuterR * 0.56
	bowlY := tableTopY + 0.016

	// Rosewood outer bowl rim + slanted ball track.
	bs.mahoganyWood.AddHollowRingY(wheelCX, wheelCZ, bowlY, bowlY+0.095, wheelMidR, wheelOuterR, 28)
	bs.polishedBrass.AddTorusY(wheelCX, bowlY+0.095, wheelCZ, wheelOuterR-0.018, 0.014, 28, 8)
	// Spinning rotor base.
	bs.obsidianTrim.AddCylinderY(wheelCX, wheelCZ, bowlY, bowlY+0.045, wheelMidR-0.005, wheelInnerR, 28)

	// 18 alternating red/black pocket wedges + brass fret dividers around the rotor.
	pockets := 18
	spinPhase := rng.RangeF(0, 2.0*math.Pi)
	for i := range pockets {
		a := spinPhase + 2.0*math.Pi*float64(i)/float64(pockets)
		ca, sa := math.Cos(a), math.Sin(a)
		// Brass pocket divider fret.
		bs.polishedBrass.AddStrut(
			[3]float64{wheelCX + wheelInnerR*0.86*ca, bowlY + 0.052, wheelCZ + wheelInnerR*0.86*sa},
			[3]float64{wheelCX + wheelMidR*0.95*ca, bowlY + 0.052, wheelCZ + wheelMidR*0.95*sa},
			0.0055, 6,
		)
		// Colored pocket pad.
		am := a + math.Pi/float64(pockets)
		pmX := wheelCX + (wheelInnerR+wheelMidR)*0.48*math.Cos(am)
		pmZ := wheelCZ + (wheelInnerR+wheelMidR)*0.48*math.Sin(am)
		if i == 0 {
			bs.baizeFelt.AddRotatedBoxY(pmX, pmZ, 0.045, 0.032, bowlY+0.042, bowlY+0.055, am)
		} else if i%2 == 1 {
			bs.chipRed.AddRotatedBoxY(pmX, pmZ, 0.045, 0.032, bowlY+0.042, bowlY+0.055, am)
		} else {
			bs.obsidianTrim.AddRotatedBoxY(pmX, pmZ, 0.045, 0.032, bowlY+0.042, bowlY+0.055, am)
		}
	}

	// Central brass turret cone & 4-spoke finial spinner.
	bs.polishedBrass.AddCylinderY(wheelCX, wheelCZ, bowlY+0.04, bowlY+0.13, wheelInnerR*0.58, 0.038, 20)
	bs.polishedBrass.AddCylinderY(wheelCX, wheelCZ, bowlY+0.13, bowlY+0.18, 0.020, 0.016, 14)
	bs.polishedBrass.AddSphere(wheelCX, bowlY+0.195, wheelCZ, 0.026, 0.026, 0.026, 8, 12)
	for i := range 4 {
		a := spinPhase + float64(i)*0.5*math.Pi
		tipX := wheelCX + 0.095*math.Cos(a)
		tipZ := wheelCZ + 0.095*math.Sin(a)
		bs.polishedBrass.AddStrut([3]float64{wheelCX, bowlY + 0.155, wheelCZ}, [3]float64{tipX, bowlY + 0.155, tipZ}, 0.008, 6)
		bs.polishedBrass.AddSphere(tipX, bowlY+0.155, tipZ, 0.013, 0.013, 0.013, 6, 8)
	}
	// Ivory roulette ball resting in the track.
	ballA := spinPhase + 0.7
	bs.veinedMarble.AddSphere(wheelCX+wheelOuterR*0.84*math.Cos(ballA), bowlY+0.072, wheelCZ+wheelOuterR*0.84*math.Sin(ballA), 0.012, 0.012, 0.012, 6, 8)

	// Brass betting grid inlay lines on the right felt section.
	gridX0 := 0.05
	gridX1 := feltX1 - 0.10
	gridZ0 := feltZ0 + 0.12
	gridZ1 := feltZ1 - 0.12
	gridY0 := bowlY
	gridY1 := bowlY + 0.004
	bs.polishedBrass.AddBox(gridX0, gridX1, gridY0, gridY1, gridZ0, gridZ0+0.012)
	bs.polishedBrass.AddBox(gridX0, gridX1, gridY0, gridY1, gridZ1-0.012, gridZ1)
	for col := range 5 {
		t := float64(col) / 4.0
		gx := gridX0 + t*(gridX1-gridX0)
		bs.polishedBrass.AddBox(gx-0.005, gx+0.005, gridY0, gridY1, gridZ0, gridZ1)
	}
	for row := 1; row <= 2; row++ {
		t := float64(row) / 3.0
		gz := gridZ0 + t*(gridZ1-gridZ0)
		bs.polishedBrass.AddBox(gridX0, gridX1, gridY0, gridY1, gz-0.005, gz+0.005)
	}

	// Illuminated winning-number marquee pillar at the far left end.
	signX := -hw + 0.06
	signZ := -hd + 0.12
	bs.polishedBrass.AddCylinderY(signX, signZ, railTopY, railTopY+0.24, 0.016, 0.016, 10)
	bs.obsidianTrim.AddBox(signX-0.03, signX+0.03, railTopY+0.24, railTopY+0.44, signZ-0.09, signZ+0.09)
	bs.neonPrimary.AddBox(signX+0.025, signX+0.035, railTopY+0.26, railTopY+0.42, signZ-0.075, signZ+0.075)

	// Chip stacks arranged along the betting layout.
	chipSpots := [][2]float64{
		{gridX0 + 0.14, gridZ0 + 0.14},
		{gridX0 + 0.22, gridZ0 + 0.24},
		{gridX0 + 0.42, gridZ1 - 0.14},
		{gridX0 + 0.68, 0.02},
		{gridX1 - 0.16, gridZ0 + 0.18},
		{gridX1 - 0.12, gridZ1 - 0.18},
	}
	for i, sp := range chipSpots {
		cnt := 4 + rng.IntN(6)
		csnoAddChipStack(bs, sp[0], sp[1], bowlY, cnt, i%2 == 0, rng)
	}
}

// 2. blackjack-table: semicircular padded-rail felt table with dealer chip tray, card shoe, player betting spots, stools.
func csnoBuildBlackjackTable(bs *csnoBuilderSet, w, d, h float64, rng *csnoRNG) {
	rx := w * 0.44
	rz := d * 0.52
	tableCZ := -d * 0.26
	tableTopY := h * 0.84
	railTopY := h * 0.94

	// Twin sculptural pedestal base + brass footrail arc.
	bs.obsidianTrim.addSemiDiscY(0, tableCZ, 0.0, 0.04, rx*0.62, rz*0.62, 20)
	bs.mahoganyWood.AddBox(-rx*0.42, rx*0.42, 0.04, tableTopY-0.10, tableCZ+0.06, tableCZ+rz*0.52)
	bs.polishedBrass.addSemiArcRailY(0, tableCZ, 0.14, 0.175, rx*0.68, rz*0.68, rx*0.72, rz*0.72, 20)

	// Mahogany under-apron & green baize semicircular playing surface.
	bs.mahoganyWood.addSemiDiscY(0, tableCZ, tableTopY-0.10, tableTopY, rx, rz, 24)
	bs.baizeFelt.addSemiDiscY(0, tableCZ, tableTopY, tableTopY+0.018, rx-0.10, rz-0.10, 24)
	// Padded stitched leather outer armrest rail around the curved player arc.
	bs.stitchedLeather.addSemiArcRailY(0, tableCZ, tableTopY, railTopY, rx-0.11, rz-0.11, rx+0.03, rz+0.03, 24)
	// Mahogany straight dealer rail + brass trim.
	bs.mahoganyWood.AddBox(-rx-0.03, rx+0.03, tableTopY, tableTopY+0.045, tableCZ-0.06, tableCZ+0.02)
	bs.polishedBrass.AddBox(-rx*0.75, rx*0.75, tableTopY+0.018, tableTopY+0.024, tableCZ+0.02, tableCZ+0.04)

	feltY := tableTopY + 0.018
	// Dealer chip tray (recessed brass-framed bank with chip rows).
	bs.obsidianTrim.AddBox(-0.24, 0.24, feltY, feltY+0.035, tableCZ+0.05, tableCZ+0.24)
	bs.polishedBrass.AddBox(-0.25, 0.25, feltY+0.030, feltY+0.042, tableCZ+0.04, tableCZ+0.25)
	for col := range 6 {
		cx := -0.18 + float64(col)*0.072
		if col%2 == 0 {
			bs.chipRed.AddCylinderY(cx, tableCZ+0.145, feltY+0.035, feltY+0.062, 0.024, 0.024, 12)
		} else {
			bs.chipGold.AddCylinderY(cx, tableCZ+0.145, feltY+0.035, feltY+0.062, 0.024, 0.024, 12)
		}
	}

	// Dealing card shoe on dealer's right (+X) and clear discard rack on dealer's left (-X).
	bs.obsidianTrim.AddRotatedBoxY(0.38, tableCZ+0.18, 0.11, 0.24, feltY, feltY+0.10, -0.32)
	bs.veinedMarble.AddRotatedBoxY(0.38, tableCZ+0.18, 0.085, 0.16, feltY+0.01, feltY+0.09, -0.32)
	bs.displayGlass.AddRotatedBoxY(-0.38, tableCZ+0.18, 0.10, 0.12, feltY, feltY+0.11, 0.25)

	// 5 player betting circles + brass rim inlays + chip stacks + 5 swivel stools.
	for i := range 5 {
		a := math.Pi * (0.16 + 0.68*float64(i)/4.0)
		// Betting circle on felt.
		bx := (rx - 0.27) * math.Cos(a)
		bz := tableCZ + (rz-0.27)*math.Sin(a)
		bs.polishedBrass.AddHollowRingY(bx, bz, feltY, feltY+0.005, 0.052, 0.062, 16)
		csnoAddChipStack(bs, bx+rng.RangeF(-0.015, 0.015), bz+rng.RangeF(-0.015, 0.015), feltY, 3+rng.IntN(5), i%2 == 0, rng)

		// Player swivel stool outside the curved rail.
		sx := (rx + 0.26) * math.Cos(a)
		sz := tableCZ + (rz+0.26)*math.Sin(a)
		stoolYaw := math.Atan2(math.Cos(a), math.Sin(a))
		csnoAddSwivelStool(bs, sx, sz, tableTopY-0.18, stoolYaw)
	}

	// Subtle neon under-rail accent glow strip.
	bs.neonPrimary.addSemiArcRailY(0, tableCZ, tableTopY-0.02, tableTopY, rx-0.01, rz-0.01, rx+0.015, rz+0.015, 24)
}

// 3. slot-machine: upright chrome-and-neon cabinet with 3 cylindrical symbol reels, pull lever, coin tray, glowing topper crown.
func csnoBuildSlotMachine(bs *csnoBuilderSet, w, d, h float64, rng *csnoRNG) {
	hw, hd := w*0.5, d*0.5
	baseH := h * 0.34
	deckY := h * 0.44
	reelBotY := h * 0.49
	reelTopY := h * 0.72
	marqueeTopY := h * 0.87

	// Plinth base & lower belly cabinet.
	bs.obsidianTrim.AddBox(-hw*0.92, hw*0.92, 0.0, 0.06, -hd*0.86, hd*0.86)
	bs.mahoganyWood.AddBox(-hw*0.88, hw*0.88, 0.06, baseH, -hd*0.82, hd*0.76)
	// Chrome lower trim & recessed coin payout tray.
	bs.chromeSteel.AddBox(-hw*0.92, hw*0.92, 0.06, 0.14, hd*0.66, hd*0.92)
	bs.obsidianTrim.AddBox(-hw*0.74, hw*0.74, 0.08, 0.16, hd*0.68, hd*0.88)
	// Scattered gold coins in tray.
	for range 6 {
		cx := rng.RangeF(-hw*0.55, hw*0.55)
		cz := rng.RangeF(hd*0.73, hd*0.84)
		bs.polishedBrass.AddCylinderY(cx, cz, 0.16, 0.168, 0.018, 0.018, 10)
	}

	// Illuminated belly glass panel.
	bs.reelEmissive.AddBox(-hw*0.70, hw*0.70, 0.22, baseH-0.04, hd*0.75, hd*0.78)
	bs.polishedBrass.AddBox(-hw*0.76, hw*0.76, 0.20, 0.22, hd*0.74, hd*0.80)

	// Projecting ergonomic button deck.
	bs.obsidianTrim.AddBox(-hw*0.92, hw*0.92, baseH, deckY, -hd*0.82, hd*0.96)
	bs.chromeSteel.AddBox(-hw*0.94, hw*0.94, deckY-0.03, deckY+0.01, hd*0.92, hd*0.98)
	// Illuminated spin & bet buttons across deck.
	for i := range 5 {
		bx := -hw*0.62 + float64(i)*(hw*1.24/4.0)
		if i == 4 {
			bs.neonAccent.AddBox(bx-0.048, bx+0.048, deckY, deckY+0.028, hd*0.72, hd*0.86)
		} else {
			bs.neonPrimary.AddBox(bx-0.038, bx+0.038, deckY, deckY+0.024, hd*0.74, hd*0.85)
		}
	}

	// Upper cabinet housing & chrome bezel.
	bs.mahoganyWood.AddBox(-hw*0.90, hw*0.90, deckY, marqueeTopY, -hd*0.82, hd*0.68)
	bs.chromeSteel.AddBox(-hw*0.94, -hw*0.84, 0.06, marqueeTopY, -hd*0.84, hd*0.72)
	bs.chromeSteel.AddBox(hw*0.84, hw*0.94, 0.06, marqueeTopY, -hd*0.84, hd*0.72)
	bs.chromeSteel.AddBox(-hw*0.94, hw*0.94, reelBotY-0.03, reelBotY+0.01, hd*0.62, hd*0.74)
	bs.chromeSteel.AddBox(-hw*0.94, hw*0.94, reelTopY-0.01, reelTopY+0.03, hd*0.62, hd*0.74)

	// 3 cylindrical spinning symbol reels inside the viewing bay.
	reelCY := 0.5 * (reelBotY + reelTopY)
	reelCZ := hd * 0.44
	reelR := (reelTopY - reelBotY) * 0.42
	reelSpan := hw * 1.48
	reelW := reelSpan / 3.4
	for i := range 3 {
		rx0 := -reelSpan*0.5 + float64(i)*(reelSpan/3.0) + 0.02
		rx1 := rx0 + reelW
		bs.reelEmissive.AddCylinderX(rx0, rx1, reelCY, reelCZ, reelR, 18)
		// Raised symbol bands on each reel (red 7s / gold bars).
		symAngle := rng.RangeF(-0.35, 0.35)
		sy := reelCY + (reelR+0.008)*math.Sin(symAngle)
		sz := reelCZ + (reelR+0.008)*math.Cos(symAngle)
		if i == 1 {
			bs.chipRed.AddBox(rx0+0.02, rx1-0.02, sy-0.025, sy+0.025, sz-0.008, sz+0.010)
		} else {
			bs.polishedBrass.AddBox(rx0+0.02, rx1-0.02, sy-0.022, sy+0.022, sz-0.008, sz+0.010)
		}
	}
	// Red horizontal payline wire & clear glass reel window.
	bs.neonAccent.AddBox(-hw*0.78, hw*0.78, reelCY-0.006, reelCY+0.006, hd*0.67, hd*0.69)
	bs.displayGlass.AddBox(-hw*0.80, hw*0.80, reelBotY+0.01, reelTopY-0.01, hd*0.68, hd*0.71)

	// Upper backlit marquee header.
	bs.reelEmissive.AddBox(-hw*0.76, hw*0.76, reelTopY+0.05, marqueeTopY-0.04, hd*0.66, hd*0.71)
	bs.polishedBrass.AddBox(-hw*0.84, hw*0.84, marqueeTopY-0.04, marqueeTopY+0.01, -hd*0.84, hd*0.74)

	// Glowing Art Deco topper crown & jackpot beacon dome.
	bs.polishedBrass.AddArchRing(0, marqueeTopY, -0.06, 0.08, hw*0.34, hw*0.58, 16)
	bs.neonPrimary.AddArchRing(0, marqueeTopY, -0.04, 0.10, hw*0.42, hw*0.50, 16)
	bs.neonAccent.AddCylinderY(0, 0, marqueeTopY+hw*0.54, h, 0.055, 0.048, 14)

	// Neon side tubes running vertically along both cabinet edges.
	bs.neonPrimary.AddCylinderY(-hw*0.95, hd*0.72, 0.18, marqueeTopY-0.04, 0.014, 0.014, 8)
	bs.neonPrimary.AddCylinderY(hw*0.95, hd*0.72, 0.18, marqueeTopY-0.04, 0.014, 0.014, 8)

	// Classic mechanical pull lever on the right side (+X).
	pivotX := hw * 0.94
	pivotY := deckY + 0.10
	pivotZ := hd * 0.16
	bs.chromeSteel.AddCylinderX(pivotX, pivotX+0.07, pivotY, pivotZ, 0.055, 14)
	elbow := [3]float64{pivotX + 0.13, pivotY, pivotZ}
	knob := [3]float64{pivotX + 0.15, pivotY + 0.44, pivotZ + 0.08}
	bs.chromeSteel.AddStrut([3]float64{pivotX + 0.05, pivotY, pivotZ}, elbow, 0.015, 8)
	bs.chromeSteel.AddStrut(elbow, knob, 0.013, 8)
	bs.chipRed.AddSphere(knob[0], knob[1]+0.03, knob[2], 0.046, 0.046, 0.046, 10, 14)
}

// 4. poker-table: oval leather-rail green-baize table with cup holders, chip stacks, dealer button, chairs.
func csnoBuildPokerTable(bs *csnoBuilderSet, w, d, h float64, rng *csnoRNG) {
	tableRx := w * 0.36
	tableRz := d * 0.30
	tableTopY := h * 0.78
	railTopY := h * 0.88

	// Twin carved mahogany pedestal columns + oval brass footrail.
	for _, px := range []float64{-tableRx * 0.45, tableRx * 0.45} {
		bs.obsidianTrim.AddCylinderY(px, 0, 0.0, 0.04, 0.24, 0.22, 16)
		bs.polishedBrass.AddCylinderY(px, 0, 0.04, 0.07, 0.20, 0.18, 16)
		bs.mahoganyWood.AddCylinderY(px, 0, 0.07, tableTopY-0.10, 0.14, 0.18, 16)
	}
	bs.polishedBrass.AddStrut([3]float64{-tableRx * 0.45, 0.15, 0}, [3]float64{tableRx * 0.45, 0.15, 0}, 0.020, 8)

	// Oval mahogany under-apron, green baize playing surface, racetrack inlay, and padded leather rail.
	bs.mahoganyWood.addOvalSlabY(0, 0, tableTopY-0.10, tableTopY, tableRx, tableRz, 32)
	bs.baizeFelt.addOvalSlabY(0, 0, tableTopY, tableTopY+0.016, tableRx-0.12, tableRz-0.12, 32)
	bs.polishedBrass.addOvalRingY(0, 0, tableTopY+0.016, tableTopY+0.021, tableRx-0.24, tableRz-0.22, tableRx-0.22, tableRz-0.20, 32)
	bs.stitchedLeather.addOvalRingY(0, 0, tableTopY, railTopY, tableRx-0.12, tableRz-0.12, tableRx+0.02, tableRz+0.02, 32)
	// Subtle neon under-rail accent ring.
	bs.neonPrimary.addOvalRingY(0, 0, tableTopY-0.025, tableTopY-0.005, tableRx-0.01, tableRz-0.01, tableRx+0.012, tableRz+0.012, 32)

	feltY := tableTopY + 0.016
	// White/gold dealer button + community card row in the center.
	bs.chipGold.AddCylinderY(-0.18, -0.10, feltY, feltY+0.014, 0.036, 0.036, 14)
	for i := range 5 {
		cx := -0.18 + float64(i)*0.09
		bs.veinedMarble.AddBox(cx-0.032, cx+0.032, feltY, feltY+0.004, -0.045, 0.045)
	}

	// 6 player positions: brass cup holders embedded in rail, chip stacks on felt, and VIP lounge chairs.
	seatCount := 6
	for i := range seatCount {
		a := 2.0*math.Pi*float64(i)/float64(seatCount) + math.Pi/6.0
		ca, sa := math.Cos(a), math.Sin(a)

		// Recessed brass cup holder on the armrest rail.
		cupX := (tableRx - 0.05) * ca
		cupZ := (tableRz - 0.05) * sa
		bs.polishedBrass.AddHollowRingY(cupX, cupZ, railTopY-0.01, railTopY+0.010, 0.032, 0.044, 14)
		bs.obsidianTrim.AddCylinderY(cupX, cupZ, railTopY-0.03, railTopY-0.005, 0.032, 0.032, 12)

		// Player chip stacks on the baize.
		chipX := (tableRx - 0.28) * ca
		chipZ := (tableRz - 0.25) * sa
		csnoAddChipStack(bs, chipX, chipZ, feltY, 4+rng.IntN(6), i%2 == 0, rng)
		csnoAddChipStack(bs, chipX+0.05*sa, chipZ-0.05*ca, feltY, 3+rng.IntN(4), i%2 == 1, rng)

		// Lounge chair placed around the perimeter facing table center.
		chX := (tableRx + 0.36) * ca
		chZ := (tableRz + 0.36) * sa
		chairYaw := math.Atan2(chX, chZ)
		csnoAddLoungeChair(bs, chX, chZ, chairYaw)
	}
}

// 5. chip-cage: ornate gilded-bar cashier teller booth with marble counter, barred windows, glowing sign.
func csnoBuildChipCage(bs *csnoBuilderSet, w, d, h float64, rng *csnoRNG) {
	hw, hd := w*0.5, d*0.5
	counterY := h * 0.40
	grilleTopY := h * 0.80
	corniceY := h * 0.86

	// Base plinth, mahogany paneling, and thick veined marble teller counter.
	bs.obsidianTrim.AddBox(-hw, hw, 0.0, 0.07, -hd, hd)
	bs.mahoganyWood.AddBox(-hw+0.04, hw-0.04, 0.07, counterY-0.06, -hd+0.04, hd-0.06)
	// Decorative brass front wainscoting frames.
	for i := range 3 {
		px0 := -hw*0.86 + float64(i)*(w*0.58/2.0)
		px1 := px0 + w*0.24
		bs.polishedBrass.AddBox(px0, px1, 0.18, counterY-0.14, hd-0.065, hd-0.045)
		bs.obsidianTrim.AddBox(px0+0.03, px1-0.03, 0.21, counterY-0.17, hd-0.060, hd-0.040)
	}
	// Overhanging marble counter slab.
	bs.veinedMarble.AddBox(-hw-0.04, hw+0.04, counterY-0.06, counterY, -hd-0.02, hd+0.12)
	bs.polishedBrass.AddBox(-hw-0.045, hw+0.045, counterY-0.075, counterY-0.06, -hd-0.025, hd+0.125)

	// Back wall & side walls forming the enclosed cashier booth.
	bs.mahoganyWood.AddBox(-hw+0.04, hw-0.04, counterY, corniceY, -hd+0.04, -hd+0.14)
	bs.mahoganyWood.AddBox(-hw+0.04, -hw+0.16, counterY, corniceY, -hd+0.04, hd-0.04)
	bs.mahoganyWood.AddBox(hw-0.16, hw-0.04, counterY, corniceY, -hd+0.04, hd-0.04)

	// 4 fluted marble & brass front piers dividing 3 arched teller bays.
	bays := 3
	baySpan := (w - 0.36) / float64(bays)
	for i := range bays + 1 {
		px := -hw + 0.18 + float64(i)*baySpan
		bs.mahoganyWood.AddBox(px-0.065, px+0.065, counterY, corniceY, hd-0.14, hd+0.02)
		bs.polishedBrass.AddBox(px-0.075, px+0.075, counterY, counterY+0.05, hd-0.15, hd+0.03)
		bs.polishedBrass.AddBox(px-0.075, px+0.075, grilleTopY-0.04, grilleTopY+0.02, hd-0.15, hd+0.03)
	}

	// Gilded vertical teller bars, curved arch headers, transaction deal trays, and chip stacks per bay.
	for i := range bays {
		bx0 := -hw + 0.18 + float64(i)*baySpan + 0.065
		bx1 := bx0 + baySpan - 0.13
		bcx := 0.5 * (bx0 + bx1)
		bayW := bx1 - bx0

		// Recessed brass transaction deal tray.
		bs.polishedBrass.AddBox(bcx-0.16, bcx+0.16, counterY, counterY+0.015, hd-0.04, hd+0.09)
		// Pass-through arch opening at the bottom + vertical gilded bars above.
		passH := counterY + 0.24
		bs.polishedBrass.AddBox(bx0, bx1, passH-0.015, passH+0.015, hd-0.08, hd-0.04)
		barCount := 7
		for b := range barCount {
			t := float64(b+1) / float64(barCount+1)
			barX := bx0 + t*bayW
			yBot := passH
			if b == 0 || b == barCount-1 {
				yBot = counterY
			}
			bs.polishedBrass.AddCylinderY(barX, hd-0.06, yBot, grilleTopY-0.06, 0.011, 0.011, 8)
		}
		// Ornate gilded arch ring at top of each teller window.
		bs.polishedBrass.AddArchRing(bcx, grilleTopY-bayW*0.36, hd-0.09, hd-0.03, bayW*0.36, bayW*0.46, 14)

		// Chip stacks inside the teller window behind the bars.
		csnoAddChipStack(bs, bcx-0.12, hd-0.28, counterY, 5+rng.IntN(5), true, rng)
		csnoAddChipStack(bs, bcx+0.12, hd-0.28, counterY, 4+rng.IntN(5), false, rng)
	}

	// Heavy mahogany & brass cornice entablature + roof deck.
	bs.mahoganyWood.AddBox(-hw-0.06, hw+0.06, grilleTopY, corniceY, -hd-0.04, hd+0.08)
	bs.polishedBrass.AddBox(-hw-0.08, hw+0.08, corniceY, corniceY+0.04, -hd-0.06, hd+0.10)

	// Glowing Art Deco "CASHIER" sign crest mounted atop the cornice.
	signW := w * 0.62
	bs.obsidianTrim.AddBox(-signW*0.5, signW*0.5, corniceY+0.04, h-0.04, hd-0.10, hd+0.04)
	bs.polishedBrass.AddBox(-signW*0.52, signW*0.52, corniceY+0.03, corniceY+0.07, hd-0.11, hd+0.06)
	bs.polishedBrass.AddBox(-signW*0.52, signW*0.52, h-0.06, h, hd-0.11, hd+0.06)
	bs.reelEmissive.AddBox(-signW*0.46, signW*0.46, corniceY+0.08, h-0.08, hd+0.035, hd+0.055)
	// Neon tube border around the cashier sign.
	bs.neonPrimary.AddBox(-signW*0.49, signW*0.49, corniceY+0.065, corniceY+0.09, hd+0.05, hd+0.07)
	bs.neonPrimary.AddBox(-signW*0.49, signW*0.49, h-0.085, h-0.06, hd+0.05, hd+0.07)
	bs.neonAccent.AddBox(-signW*0.49, -signW*0.465, corniceY+0.08, h-0.08, hd+0.05, hd+0.07)
	bs.neonAccent.AddBox(signW*0.465, signW*0.49, corniceY+0.08, h-0.08, hd+0.05, hd+0.07)
}

// 6. neon-arch: Art Deco gilded-and-neon entrance portal arch with glowing bulb trim.
func csnoBuildNeonArch(bs *csnoBuilderSet, w, d, h float64, rng *csnoRNG) {
	hw, hd := w*0.5, d*0.5
	pierW := w * 0.16
	springY := h * 0.56
	innerR := hw - pierW
	outerR := hw - 0.04

	// Twin stepped marble-and-mahogany Art Deco piers.
	for _, side := range []float64{-1, 1} {
		x0 := side*(hw-pierW) - pierW*0.5
		x1 := x0 + pierW
		if side < 0 {
			x0 = -hw
			x1 = -hw + pierW
		} else {
			x0 = hw - pierW
			x1 = hw
		}
		// Heavy plinth base.
		bs.obsidianTrim.AddBox(x0-0.04, x1+0.04, 0.0, 0.14, -hd-0.04, hd+0.04)
		bs.polishedBrass.AddBox(x0-0.02, x1+0.02, 0.14, 0.20, -hd-0.02, hd+0.02)
		// Pier shaft.
		bs.veinedMarble.AddBox(x0, x1, 0.20, springY, -hd*0.86, hd*0.86)
		bs.mahoganyWood.AddBox(x0+0.04, x1-0.04, 0.20, springY, -hd, hd)
		// Vertical brass fluting & neon ribs on front and back.
		midX := 0.5 * (x0 + x1)
		for _, fz := range []float64{-hd - 0.015, hd + 0.015} {
			bs.polishedBrass.AddCylinderY(midX-pierW*0.26, fz, 0.22, springY-0.02, 0.020, 0.020, 8)
			bs.polishedBrass.AddCylinderY(midX+pierW*0.26, fz, 0.22, springY-0.02, 0.020, 0.020, 8)
			bs.neonPrimary.AddCylinderY(midX, fz, 0.24, springY-0.02, 0.018, 0.018, 8)
		}
		// Pier capital.
		bs.polishedBrass.AddBox(x0-0.04, x1+0.04, springY-0.05, springY+0.03, -hd-0.04, hd+0.04)
	}

	// Main gilded semicircular arch ring + recessed neon tube channels.
	bs.mahoganyWood.AddArchRing(0, springY, -hd*0.86, hd*0.86, innerR, outerR, 28)
	bs.polishedBrass.AddArchRing(0, springY, -hd, hd, innerR-0.03, innerR+0.04, 28)
	bs.polishedBrass.AddArchRing(0, springY, -hd, hd, outerR-0.04, outerR+0.03, 28)
	bs.neonPrimary.AddArchRing(0, springY, hd*0.84, hd+0.025, innerR+0.09, innerR+0.14, 28)
	bs.neonPrimary.AddArchRing(0, springY, -hd-0.025, -hd*0.84, innerR+0.09, innerR+0.14, 28)
	bs.neonAccent.AddArchRing(0, springY, hd*0.84, hd+0.025, outerR-0.14, outerR-0.09, 28)
	bs.neonAccent.AddArchRing(0, springY, -hd-0.025, -hd*0.84, outerR-0.14, outerR-0.09, 28)

	// Glowing marquee bulbs tracing the arch curve on both faces.
	bulbCount := 15
	bulbR := 0.5 * (innerR + outerR)
	for i := range bulbCount {
		a := math.Pi * (0.06 + 0.88*float64(i)/float64(bulbCount-1))
		bx := bulbR * math.Cos(a)
		by := springY + bulbR*math.Sin(a)
		for _, fz := range []float64{-hd - 0.03, hd + 0.03} {
			if (i+rng.IntN(2))%2 == 0 {
				bs.reelEmissive.AddSphere(bx, by, fz, 0.032, 0.032, 0.024, 6, 8)
			} else {
				bs.neonPrimary.AddSphere(bx, by, fz, 0.032, 0.032, 0.024, 6, 8)
			}
		}
	}

	// Stepped Art Deco sunburst pediment crest at the apex.
	apexY := springY + outerR
	crestH := max(0.28, h-apexY)
	bs.obsidianTrim.AddBox(-w*0.24, w*0.24, apexY-0.06, apexY+crestH*0.55, -hd*0.65, hd*0.65)
	bs.polishedBrass.AddBox(-w*0.16, w*0.16, apexY+crestH*0.55, apexY+crestH*0.85, -hd*0.55, hd*0.55)
	bs.neonAccent.AddBox(-w*0.08, w*0.08, apexY+crestH*0.85, apexY+crestH, -hd*0.42, hd*0.42)
	// Sunburst golden rays fanning out from the keystone.
	for i := -2; i <= 2; i++ {
		ang := math.Pi*0.5 + float64(i)*0.22
		p0 := [3]float64{0, apexY - 0.04, hd*0.68 + 0.01}
		p1 := [3]float64{0.34 * math.Cos(ang), apexY - 0.04 + 0.34*math.Sin(ang), hd*0.68 + 0.01}
		bs.polishedBrass.AddStrut(p0, p1, 0.014, 6)
	}
}

// 7. bar-stool-set: polished chrome-and-velvet cocktail high-top table with 4 swivel stools and glassware.
func csnoBuildBarStoolSet(bs *csnoBuilderSet, w, d, h float64, rng *csnoRNG) {
	tableH := h * 0.90
	topR := min(w, d) * 0.22

	// Weighted chrome pedestal base, fluted column, and brass footrest ring.
	bs.chromeSteel.AddCylinderY(0, 0, 0.0, 0.035, topR*0.68, topR*0.62, 22)
	bs.obsidianTrim.AddCylinderY(0, 0, 0.035, 0.055, topR*0.58, topR*0.54, 20)
	bs.chromeSteel.AddCylinderY(0, 0, 0.055, tableH-0.05, 0.048, 0.044, 16)
	bs.polishedBrass.AddTorusY(0, 0.28, 0, topR*0.52, 0.013, 20, 8)
	for i := range 4 {
		a := float64(i) * 0.5 * math.Pi
		bs.polishedBrass.AddStrut([3]float64{0, 0.28, 0}, [3]float64{topR * 0.50 * math.Cos(a), 0.28, topR * 0.50 * math.Sin(a)}, 0.010, 6)
	}

	// Beveled veined-marble cocktail tabletop with polished brass rim & subtle under-rim neon glow.
	bs.mahoganyWood.AddCylinderY(0, 0, tableH-0.055, tableH-0.025, topR*0.92, topR*0.98, 26)
	bs.veinedMarble.AddCylinderY(0, 0, tableH-0.025, tableH, topR, topR*0.99, 26)
	bs.polishedBrass.AddTorusY(0, tableH-0.012, 0, topR+0.008, 0.015, 26, 8)
	bs.neonPrimary.AddTorusY(0, tableH-0.042, 0, topR*0.93, 0.008, 24, 6)

	// Cocktail glassware (martini glasses + rocks glasses) and chip coasters on tabletop.
	for i := range 3 {
		a := rng.RangeF(0, 2.0*math.Pi) + float64(i)*2.1
		gr := rng.RangeF(0.08, topR*0.62)
		gx, gz := gr*math.Cos(a), gr*math.Sin(a)
		// Brass coaster.
		bs.polishedBrass.AddCylinderY(gx, gz, tableH, tableH+0.005, 0.042, 0.042, 12)
		if i%2 == 0 {
			// Martini glass.
			bs.displayGlass.AddCylinderY(gx, gz, tableH+0.005, tableH+0.012, 0.032, 0.010, 12)
			bs.displayGlass.AddCylinderY(gx, gz, tableH+0.012, tableH+0.090, 0.005, 0.005, 8)
			bs.displayGlass.AddCylinderY(gx, gz, tableH+0.090, tableH+0.145, 0.008, 0.050, 14)
		} else {
			// Lowball rocks glass.
			bs.displayGlass.AddCylinderY(gx, gz, tableH+0.005, tableH+0.095, 0.032, 0.036, 12)
		}
	}
	csnoAddChipStack(bs, -0.05, 0.06, tableH, 4+rng.IntN(4), true, rng)

	// 4 chrome-and-velvet swivel stools evenly spaced around the high-top table.
	stoolDist := topR + 0.34
	stoolH := tableH - 0.26
	for i := range 4 {
		a := math.Pi*0.25 + float64(i)*0.5*math.Pi
		sx := stoolDist * math.Cos(a)
		sz := stoolDist * math.Sin(a)
		stoolYaw := math.Atan2(sx, sz)
		csnoAddSwivelStool(bs, sx, sz, stoolH, stoolYaw)
	}
}

// 8. casino-floor: complete curated casino hall vignette combining roulette table, blackjack table, slot machine bank, neon arch, and cocktail stools.
func csnoBuildCasinoFloor(bs *csnoBuilderSet, w, d, h float64, rng *csnoRNG) {
	hw, hd := w*0.5, d*0.5
	floorY := 0.06

	// Plush patterned casino hall floor plinth with veined marble walkway border & brass strips.
	bs.obsidianTrim.AddBox(-hw, hw, 0.0, floorY, -hd, hd)
	bs.velvetUpholstery.AddBox(-hw+0.28, hw-0.28, floorY, floorY+0.012, -hd+0.28, hd-0.28)
	bs.veinedMarble.AddBox(-hw+0.04, hw-0.04, floorY, floorY+0.008, hd-0.62, hd-0.04)
	bs.polishedBrass.AddBox(-hw+0.26, hw-0.26, floorY+0.008, floorY+0.016, hd-0.64, hd-0.60)
	bs.polishedBrass.AddBox(-hw+0.26, hw-0.26, floorY+0.008, floorY+0.016, -hd+0.26, -hd+0.30)

	// Art Deco Neon Arch entrance framing the rear/center backdrop.
	var archSub csnoBuilderSet
	csnoBuildNeonArch(&archSub, 3.30, 0.72, h-floorY-0.02, rng)
	csnoMergeTransformed(bs, &archSub, 0.0, floorY, -hd+0.68, 0.0)

	// Bank of 3 upright slot machines along the right wall (+X) facing inward (-X).
	for i := range 3 {
		var slotSub csnoBuilderSet
		csnoBuildSlotMachine(&slotSub, 0.76, 0.70, 1.90, rng)
		sz := -1.10 + float64(i)*1.02
		csnoMergeTransformed(bs, &slotSub, hw-0.78, floorY, sz, -math.Pi*0.5)
	}

	// Roulette table hero centerpiece on the left-center floor.
	var rouSub csnoBuilderSet
	csnoBuildRouletteTable(&rouSub, 2.35, 1.24, 0.94, rng)
	csnoMergeTransformed(bs, &rouSub, -hw*0.36, floorY, -0.35, 0.18)

	// Blackjack table angled in the front-center right zone.
	var bjSub csnoBuilderSet
	csnoBuildBlackjackTable(&bjSub, 1.95, 1.40, 0.92, rng)
	csnoMergeTransformed(bs, &bjSub, 0.65, floorY, 1.25, -0.25)

	// Cocktail bar-stool lounge set in the front-left VIP corner.
	var barSub csnoBuilderSet
	csnoBuildBarStoolSet(&barSub, 1.65, 1.65, 1.14, rng)
	csnoMergeTransformed(bs, &barSub, -hw*0.58, floorY, hd*0.48, 0.35)
}

// BuildCasino generates a procedural casino, VIP lounge, or gaming hall prop or floor vignette
// aligned flush to Y = 0 with deterministic geometry, UVs, outward unit normals, tangents,
// and rich multi-material PBR slots.
func BuildCasino(opts CasinoOptions) (*scenemodel.Built, CasinoReport, error) {
	norm, err := csnoResolveOptions(opts)
	if err != nil {
		return nil, CasinoReport{}, err
	}

	rng := csnoNewRNG(norm.seed)
	var bs csnoBuilderSet

	switch norm.preset {
	case CasinoTypeRouletteTable:
		csnoBuildRouletteTable(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CasinoTypeBlackjackTable:
		csnoBuildBlackjackTable(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CasinoTypeSlotMachine:
		csnoBuildSlotMachine(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CasinoTypePokerTable:
		csnoBuildPokerTable(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CasinoTypeChipCage:
		csnoBuildChipCage(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CasinoTypeNeonArch:
		csnoBuildNeonArch(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CasinoTypeBarStoolSet:
		csnoBuildBarStoolSet(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CasinoTypeCasinoFloor:
		csnoBuildCasinoFloor(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := csnoBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range csnoAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type csnoSlot struct {
		name    string
		builder *csnoMeshBuilder
		mat     csnoMatDef
	}
	slots := []csnoSlot{
		{name: "baize_felt", builder: &bs.baizeFelt, mat: pal.baizeFelt},
		{name: "mahogany_wood", builder: &bs.mahoganyWood, mat: pal.mahoganyWood},
		{name: "stitched_leather", builder: &bs.stitchedLeather, mat: pal.stitchedLeather},
		{name: "velvet_upholstery", builder: &bs.velvetUpholstery, mat: pal.velvetUpholstery},
		{name: "polished_brass", builder: &bs.polishedBrass, mat: pal.polishedBrass},
		{name: "chrome_steel", builder: &bs.chromeSteel, mat: pal.chromeSteel},
		{name: "veined_marble", builder: &bs.veinedMarble, mat: pal.veinedMarble},
		{name: "obsidian_trim", builder: &bs.obsidianTrim, mat: pal.obsidianTrim},
		{name: "chip_red", builder: &bs.chipRed, mat: pal.chipRed},
		{name: "chip_gold", builder: &bs.chipGold, mat: pal.chipGold},
		{name: "display_glass", builder: &bs.displayGlass, mat: pal.displayGlass},
		{name: "neon_primary", builder: &bs.neonPrimary, mat: pal.neonPrimary},
		{name: "neon_accent", builder: &bs.neonAccent, mat: pal.neonAccent},
		{name: "reel_emissive", builder: &bs.reelEmissive, mat: pal.reelEmissive},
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
			return nil, CasinoReport{}, fmt.Errorf("scene: casino %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, CasinoReport{}, fmt.Errorf("scene: casino %q produced no geometry", norm.preset)
	}

	nodeName := "casino_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, CasinoReport{}, err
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

	report := CasinoReport{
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

// BuildCasinoSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated casino
// or VIP lounge GLB asset under dramatic lounge and neon lighting with hero camera framing.
func BuildCasinoSceneDoc(glbRelPath string, report CasinoReport) *sceneformat.SceneDoc {
	pal, ok := csnoResolvePalette(report.Style)
	if !ok {
		pal, _ = csnoResolvePalette(DefaultCasinoStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(1.9, radius*2.55)

	az := 0.48
	el := 0.30
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.60, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := csnoLookAtEuler(camX, camY, camZ, cx, cy, cz)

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

	modelID := "casino_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    csnoRoundF32(camX),
			Y:    csnoRoundF32(camY),
			PosZ: csnoRoundF32(camZ),
			RotX: csnoRoundF32(camPitch),
			RotY: csnoRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "casino_key",
			Name: "Chandelier Key Light",
			X:    csnoRoundF32(cx - dist*0.62),
			Y:    csnoRoundF32(cy + dist*1.08),
			PosZ: csnoRoundF32(cz + dist*0.64),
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
			ID:   "casino_rim",
			Name: "Neon Rim Light",
			X:    csnoRoundF32(cx + dist*0.78),
			Y:    csnoRoundF32(cy + dist*0.54),
			PosZ: csnoRoundF32(cz - dist*0.76),
			RotX: -0.34,
			RotY: 2.35,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "lounge_accent",
			Name: "Gaming Table Accent Light",
			X:    csnoRoundF32(cx + spanX*0.16),
			Y:    csnoRoundF32(max(0.85, spanY*0.62)),
			PosZ: csnoRoundF32(cz + spanZ*0.26),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     csnoRoundF32(max(4.5, radius*2.8)),
			},
		},
		{
			ID:    modelID,
			Name:  "Casino " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Casino Hall - " + report.Type,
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

// BuildCasinoSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated casino or VIP lounge asset.
func BuildCasinoSceneYAML(glbRelPath string, report CasinoReport) ([]byte, error) {
	doc := BuildCasinoSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate casino scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode casino scene: %w", err)
	}
	return raw, nil
}

func csnoLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(csnoClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func csnoRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
