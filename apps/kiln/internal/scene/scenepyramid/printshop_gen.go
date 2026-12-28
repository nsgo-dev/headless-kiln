package scenepyramid

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural vintage printshop, letterpress machine, type-case cabinet,
// and ink bench prop presets for BuildPrintshop.
const (
	PrintshopTypeLetterpressMachine = "letterpress-machine"
	PrintshopTypeTypeCabinet        = "type-cabinet"
	PrintshopTypeInkBench           = "ink-bench"
	PrintshopTypePaperGuillotine    = "paper-guillotine"
	PrintshopTypeDryingRack         = "drying-rack"
	PrintshopTypeBookbindPress      = "bookbind-press"
	PrintshopTypeBroadsheetStack    = "broadsheet-stack"
	PrintshopTypeVintagePrintshop   = "vintage-printshop"
)

// Supported material and studio lighting styles for BuildPrintshop.
const (
	PrintshopStyleGutenbergIron  = "gutenberg-iron"
	PrintshopStyleVictorianPress = "victorian-press"
	PrintshopStyleFleetStreet    = "fleet-street"
	PrintshopStyleArtisanOak     = "artisan-oak"
)

// Defaults for procedural vintage printshop prop generation.
const (
	DefaultPrintshopType  = PrintshopTypeLetterpressMachine
	DefaultPrintshopStyle = PrintshopStyleGutenbergIron
	DefaultPrintshopSeed  = int64(1)
)

// PrintshopTypes returns all 8 supported printshop prop presets in canonical order.
func PrintshopTypes() []string {
	return []string{
		PrintshopTypeLetterpressMachine,
		PrintshopTypeTypeCabinet,
		PrintshopTypeInkBench,
		PrintshopTypePaperGuillotine,
		PrintshopTypeDryingRack,
		PrintshopTypeBookbindPress,
		PrintshopTypeBroadsheetStack,
		PrintshopTypeVintagePrintshop,
	}
}

// PrintshopStyles returns all 4 supported printshop styles in canonical order.
func PrintshopStyles() []string {
	return []string{
		PrintshopStyleGutenbergIron,
		PrintshopStyleVictorianPress,
		PrintshopStyleFleetStreet,
		PrintshopStyleArtisanOak,
	}
}

// PrintshopOptions configures procedural vintage printshop, letterpress machine,
// type-case cabinet, and ink bench prop generation. Generated assets rest flush
// on y = 0 with deterministic geometry, clean UVs, outward unit normals,
// tangents, and multi-material PBR slots.
type PrintshopOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// PrintshopReport summarizes a generated procedural printshop prop asset.
type PrintshopReport struct {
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
}

type prntDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func prntDefaultDims(preset string) (prntDefaults, bool) {
	switch preset {
	case PrintshopTypeLetterpressMachine:
		return prntDefaults{Width: 2.35, Depth: 1.75, Height: 2.05}, true
	case PrintshopTypeTypeCabinet:
		return prntDefaults{Width: 1.55, Depth: 0.78, Height: 1.98}, true
	case PrintshopTypeInkBench:
		return prntDefaults{Width: 1.95, Depth: 0.92, Height: 1.58}, true
	case PrintshopTypePaperGuillotine:
		return prntDefaults{Width: 1.65, Depth: 1.38, Height: 1.88}, true
	case PrintshopTypeDryingRack:
		return prntDefaults{Width: 1.85, Depth: 0.95, Height: 2.18}, true
	case PrintshopTypeBookbindPress:
		return prntDefaults{Width: 1.50, Depth: 0.88, Height: 1.68}, true
	case PrintshopTypeBroadsheetStack:
		return prntDefaults{Width: 1.55, Depth: 1.25, Height: 1.18}, true
	case PrintshopTypeVintagePrintshop:
		return prntDefaults{Width: 9.60, Depth: 7.40, Height: 3.60}, true
	default:
		return prntDefaults{}, false
	}
}

type prntStyleSpec struct {
	castIronRGB   [3]float32
	castIronRgh   float32
	castIronMet   float32
	steelRGB      [3]float32
	steelRgh      float32
	steelMet      float32
	oakRGB        [3]float32
	oakRgh        float32
	brassRGB      [3]float32
	brassRgh      float32
	brassMet      float32
	leadRGB       [3]float32
	leadRgh       float32
	leadMet       float32
	blackInkRGB   [3]float32
	blackInkRgh   float32
	crimsonInkRGB [3]float32
	crimsonInkRgh float32
	paperRGB      [3]float32
	paperRgh      float32
	leatherRGB    [3]float32
	leatherRgh    float32
	enamelRGB     [3]float32
	enamelRgh     float32
	lampRGB       [3]float32
	lampGain      float32
	skyZenith     string
	skyHorizon    string
	skyGround     string
	fogColor      string
	keyHex        string
	fillHex       string
	ambientHex    string
	keyIntensity  float32
	fillIntensity float32
	ambientInt    float32
	iblInt        float32
	fogDensity    float32
}

func prntResolveStyle(name string) (string, prntStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultPrintshopStyle
	}
	switch s {
	case PrintshopStyleGutenbergIron:
		return s, prntStyleSpec{
			castIronRGB:   [3]float32{0.11, 0.11, 0.12},
			castIronRgh:   0.46,
			castIronMet:   0.86,
			steelRGB:      [3]float32{0.62, 0.64, 0.67},
			steelRgh:      0.24,
			steelMet:      0.94,
			oakRGB:        [3]float32{0.42, 0.27, 0.15},
			oakRgh:        0.72,
			brassRGB:      [3]float32{0.78, 0.58, 0.23},
			brassRgh:      0.30,
			brassMet:      0.90,
			leadRGB:       [3]float32{0.34, 0.36, 0.39},
			leadRgh:       0.42,
			leadMet:       0.84,
			blackInkRGB:   [3]float32{0.03, 0.03, 0.04},
			blackInkRgh:   0.10,
			crimsonInkRGB: [3]float32{0.58, 0.08, 0.07},
			crimsonInkRgh: 0.14,
			paperRGB:      [3]float32{0.91, 0.86, 0.75},
			paperRgh:      0.86,
			leatherRGB:    [3]float32{0.28, 0.13, 0.08},
			leatherRgh:    0.52,
			enamelRGB:     [3]float32{0.10, 0.26, 0.17},
			enamelRgh:     0.22,
			lampRGB:       [3]float32{1.00, 0.80, 0.44},
			lampGain:      4.6,
			skyZenith:     "#1e1c1a",
			skyHorizon:    "#5c4d3c",
			skyGround:     "#241d16",
			fogColor:      "#44382c",
			keyHex:        "#ffdfb0",
			fillHex:       "#9db4cc",
			ambientHex:    "#5e5040",
			keyIntensity:  2.35,
			fillIntensity: 0.88,
			ambientInt:    0.44,
			iblInt:        0.54,
			fogDensity:    0.0024,
		}, nil
	case PrintshopStyleVictorianPress:
		return s, prntStyleSpec{
			castIronRGB:   [3]float32{0.08, 0.16, 0.13},
			castIronRgh:   0.38,
			castIronMet:   0.82,
			steelRGB:      [3]float32{0.68, 0.70, 0.72},
			steelRgh:      0.20,
			steelMet:      0.95,
			oakRGB:        [3]float32{0.29, 0.16, 0.10},
			oakRgh:        0.64,
			brassRGB:      [3]float32{0.86, 0.66, 0.26},
			brassRgh:      0.24,
			brassMet:      0.93,
			leadRGB:       [3]float32{0.38, 0.40, 0.43},
			leadRgh:       0.40,
			leadMet:       0.85,
			blackInkRGB:   [3]float32{0.02, 0.02, 0.03},
			blackInkRgh:   0.08,
			crimsonInkRGB: [3]float32{0.48, 0.05, 0.11},
			crimsonInkRgh: 0.12,
			paperRGB:      [3]float32{0.94, 0.90, 0.80},
			paperRgh:      0.84,
			leatherRGB:    [3]float32{0.34, 0.08, 0.10},
			leatherRgh:    0.46,
			enamelRGB:     [3]float32{0.07, 0.22, 0.15},
			enamelRgh:     0.18,
			lampRGB:       [3]float32{1.00, 0.74, 0.34},
			lampGain:      5.0,
			skyZenith:     "#191d24",
			skyHorizon:    "#584737",
			skyGround:     "#1c1915",
			fogColor:      "#3c342b",
			keyHex:        "#ffd294",
			fillHex:       "#8ea8c2",
			ambientHex:    "#56483c",
			keyIntensity:  2.20,
			fillIntensity: 0.86,
			ambientInt:    0.42,
			iblInt:        0.52,
			fogDensity:    0.0028,
		}, nil
	case PrintshopStyleFleetStreet:
		return s, prntStyleSpec{
			castIronRGB:   [3]float32{0.16, 0.18, 0.21},
			castIronRgh:   0.44,
			castIronMet:   0.88,
			steelRGB:      [3]float32{0.58, 0.62, 0.66},
			steelRgh:      0.26,
			steelMet:      0.92,
			oakRGB:        [3]float32{0.34, 0.25, 0.18},
			oakRgh:        0.78,
			brassRGB:      [3]float32{0.68, 0.52, 0.25},
			brassRgh:      0.36,
			brassMet:      0.86,
			leadRGB:       [3]float32{0.30, 0.33, 0.36},
			leadRgh:       0.45,
			leadMet:       0.82,
			blackInkRGB:   [3]float32{0.02, 0.03, 0.04},
			blackInkRgh:   0.09,
			crimsonInkRGB: [3]float32{0.68, 0.10, 0.08},
			crimsonInkRgh: 0.15,
			paperRGB:      [3]float32{0.85, 0.83, 0.77},
			paperRgh:      0.88,
			leatherRGB:    [3]float32{0.14, 0.15, 0.19},
			leatherRgh:    0.54,
			enamelRGB:     [3]float32{0.15, 0.18, 0.24},
			enamelRgh:     0.24,
			lampRGB:       [3]float32{1.00, 0.86, 0.62},
			lampGain:      4.2,
			skyZenith:     "#202833",
			skyHorizon:    "#6e7780",
			skyGround:     "#202326",
			fogColor:      "#58616b",
			keyHex:        "#f5ead6",
			fillHex:       "#8faac4",
			ambientHex:    "#555f6b",
			keyIntensity:  2.30,
			fillIntensity: 0.94,
			ambientInt:    0.45,
			iblInt:        0.56,
			fogDensity:    0.0026,
		}, nil
	case PrintshopStyleArtisanOak:
		return s, prntStyleSpec{
			castIronRGB:   [3]float32{0.18, 0.15, 0.13},
			castIronRgh:   0.50,
			castIronMet:   0.82,
			steelRGB:      [3]float32{0.66, 0.66, 0.64},
			steelRgh:      0.24,
			steelMet:      0.92,
			oakRGB:        [3]float32{0.58, 0.39, 0.20},
			oakRgh:        0.66,
			brassRGB:      [3]float32{0.82, 0.56, 0.28},
			brassRgh:      0.28,
			brassMet:      0.90,
			leadRGB:       [3]float32{0.37, 0.37, 0.40},
			leadRgh:       0.40,
			leadMet:       0.84,
			blackInkRGB:   [3]float32{0.04, 0.04, 0.06},
			blackInkRgh:   0.11,
			crimsonInkRGB: [3]float32{0.64, 0.14, 0.09},
			crimsonInkRgh: 0.14,
			paperRGB:      [3]float32{0.95, 0.92, 0.85},
			paperRgh:      0.82,
			leatherRGB:    [3]float32{0.44, 0.22, 0.10},
			leatherRgh:    0.48,
			enamelRGB:     [3]float32{0.16, 0.32, 0.22},
			enamelRgh:     0.20,
			lampRGB:       [3]float32{1.00, 0.84, 0.52},
			lampGain:      4.4,
			skyZenith:     "#2b3c4d",
			skyHorizon:    "#cbb79c",
			skyGround:     "#33281d",
			fogColor:      "#bda88c",
			keyHex:        "#ffebc4",
			fillHex:       "#9cc0db",
			ambientHex:    "#6e6050",
			keyIntensity:  2.55,
			fillIntensity: 0.92,
			ambientInt:    0.48,
			iblInt:        0.58,
			fogDensity:    0.0018,
		}, nil
	default:
		return "", prntStyleSpec{}, fmt.Errorf("scene: unsupported printshop style %q (want one of: %s)", name, strings.Join(PrintshopStyles(), ", "))
	}
}

type prntResolvedOpts struct {
	preset  string
	style   string
	palette prntStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims prntDefaults
	seed    int64
}

func prntIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func prntResolveOptions(opts PrintshopOptions) (prntResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultPrintshopType
	}
	defs, ok := prntDefaultDims(preset)
	if !ok {
		return prntResolvedOpts{}, fmt.Errorf("scene: unsupported printshop type %q (want one of: %s)", opts.Type, strings.Join(PrintshopTypes(), ", "))
	}

	styleName, pal, err := prntResolveStyle(opts.Style)
	if err != nil {
		return prntResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !prntIsPosFinite(w) {
		return prntResolvedOpts{}, fmt.Errorf("scene: printshop width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !prntIsPosFinite(d) {
		return prntResolvedOpts{}, fmt.Errorf("scene: printshop depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !prntIsPosFinite(h) {
		return prntResolvedOpts{}, fmt.Errorf("scene: printshop height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultPrintshopSeed
	}

	return prntResolvedOpts{
		preset:  preset,
		style:   styleName,
		palette: pal,
		width:   w,
		depth:   d,
		height:  h,
		defDims: defs,
		seed:    seed,
	}, nil
}

// prntRNG is a deterministic xorshift64* PRNG for printshop prop generation.
type prntRNG struct {
	state uint64
}

func prntNewRNG(seed int64) *prntRNG {
	s := uint64(seed) ^ 0x50524e5453484f50
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &prntRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *prntRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *prntRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *prntRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// prntMeshBuilder accumulates geometry for one PBR material slot.
type prntMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type prntBuilderSet struct {
	castIron   prntMeshBuilder
	steel      prntMeshBuilder
	oak        prntMeshBuilder
	brass      prntMeshBuilder
	lead       prntMeshBuilder
	blackInk   prntMeshBuilder
	crimsonInk prntMeshBuilder
	paper      prntMeshBuilder
	leather    prntMeshBuilder
	enamel     prntMeshBuilder
	lamp       prntMeshBuilder
}

func (bs *prntBuilderSet) AllBuilders() []*prntMeshBuilder {
	return []*prntMeshBuilder{
		&bs.castIron,
		&bs.steel,
		&bs.oak,
		&bs.brass,
		&bs.lead,
		&bs.blackInk,
		&bs.crimsonInk,
		&bs.paper,
		&bs.leather,
		&bs.enamel,
		&bs.lamp,
	}
}

func prntClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func prntVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func prntVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func prntVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func prntVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func prntVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func prntVecNorm(a [3]float64) [3]float64 {
	l := prntVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func prntToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func prntRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func prntPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *prntMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := prntVecSub(c, a)
	ac := prntVecSub(d, a)
	cr := prntVecCross(ab, ac)
	if prntVecLen(cr) < 1e-12 {
		return
	}
	n := prntVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := prntToVec3(n)
	b.Pos = append(b.Pos, prntToVec3(a), prntToVec3(c), prntToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv, prntPlanarUV(a, n, uvScale), prntPlanarUV(c, n, uvScale), prntPlanarUV(d, n, uvScale))
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *prntMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := prntVecSub(c, a)
	ad := prntVecSub(e, a)
	cr := prntVecCross(ab, ad)
	if prntVecLen(cr) < 1e-12 {
		b.AddTri(a, c, d, uvScale)
		b.AddTri(a, d, e, uvScale)
		return
	}
	n := prntVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := prntToVec3(n)
	b.Pos = append(b.Pos, prntToVec3(a), prntToVec3(c), prntToVec3(d), prntToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		prntPlanarUV(a, n, uvScale),
		prntPlanarUV(c, n, uvScale),
		prntPlanarUV(d, n, uvScale),
		prntPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *prntMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-6 || y1-y0 < 1e-6 || z1-z0 < 1e-6 {
		return
	}
	p000 := [3]float64{x0, y0, z0}
	p100 := [3]float64{x1, y0, z0}
	p110 := [3]float64{x1, y1, z0}
	p010 := [3]float64{x0, y1, z0}
	p001 := [3]float64{x0, y0, z1}
	p101 := [3]float64{x1, y0, z1}
	p111 := [3]float64{x1, y1, z1}
	p011 := [3]float64{x0, y1, z1}

	b.AddQuad(p001, p101, p111, p011, 1.0) // +Z
	b.AddQuad(p100, p000, p010, p110, 1.0) // -Z
	b.AddQuad(p101, p100, p110, p111, 1.0) // +X
	b.AddQuad(p000, p001, p011, p010, 1.0) // -X
	b.AddQuad(p011, p111, p110, p010, 1.0) // +Y
	b.AddQuad(p000, p100, p101, p001, 1.0) // -Y
}

func (b *prntMeshBuilder) AddOrientedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	xform := func(x, y, z float64) [3]float64 {
		return prntVecAdd(center, prntRotEuler([3]float64{x, y, z}, rx, ry, rz))
	}
	p000 := xform(-hx, -hy, -hz)
	p100 := xform(hx, -hy, -hz)
	p110 := xform(hx, hy, -hz)
	p010 := xform(-hx, hy, -hz)
	p001 := xform(-hx, -hy, hz)
	p101 := xform(hx, -hy, hz)
	p111 := xform(hx, hy, hz)
	p011 := xform(-hx, hy, hz)

	b.AddQuad(p001, p101, p111, p011, 1.0)
	b.AddQuad(p100, p000, p010, p110, 1.0)
	b.AddQuad(p101, p100, p110, p111, 1.0)
	b.AddQuad(p000, p001, p011, p010, 1.0)
	b.AddQuad(p011, p111, p110, p010, 1.0)
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

func (b *prntMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if segs < 3 || height < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	y1 := y0 + height
	dr := rBot - rTop
	slopeLen := math.Sqrt(height*height + dr*dr)
	ny := dr / slopeLen
	nr := height / slopeLen

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}

		n0 := prntVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := prntVecNorm([3]float64{c1 * nr, ny, s1 * nr})

		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, prntToVec3(p00), prntToVec3(p01), prntToVec3(p11), prntToVec3(p10))
			b.Nrm = append(b.Nrm, prntToVec3(n0), prntToVec3(n0), prntToVec3(n1), prntToVec3(n1))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: 0},
				math3d.Vec2{X: u0, Y: float32(height)},
				math3d.Vec2{X: u1, Y: float32(height)},
				math3d.Vec2{X: u1, Y: 0},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		} else if rBot > 1e-6 {
			b.AddTri(p00, [3]float64{cx, y1, cz}, p10, 1.0)
		} else if rTop > 1e-6 {
			b.AddTri([3]float64{cx, y0, cz}, p01, p11, 1.0)
		}

		if capTop && rTop > 1e-6 {
			b.AddTri([3]float64{cx, y1, cz}, p11, p01, 1.0)
		}
		if capBot && rBot > 1e-6 {
			b.AddTri([3]float64{cx, y0, cz}, p00, p10, 1.0)
		}
	}
}

func (b *prntMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	axis := prntVecSub(c, a)
	length := prntVecLen(axis)
	if segs < 3 || length < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	dir := prntVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := prntVecNorm(prntVecCross(ref, dir))
	vAxis := prntVecNorm(prntVecCross(dir, uAxis))

	dr := rBot - rTop
	slopeLen := math.Sqrt(length*length + dr*dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	pt := func(origin [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return prntVecAdd(origin, prntVecAdd(prntVecScale(uAxis, r*ca), prntVecScale(vAxis, r*sa)))
	}
	nrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := prntVecAdd(prntVecScale(uAxis, ca), prntVecScale(vAxis, sa))
		return prntVecNorm(prntVecAdd(prntVecScale(rad, nRadial), prntVecScale(dir, nAxial)))
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)

		p00 := pt(a, rBot, a0)
		p10 := pt(a, rBot, a1)
		p11 := pt(c, rTop, a1)
		p01 := pt(c, rTop, a0)

		n0 := nrm(a0)
		n1 := nrm(a1)
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, prntToVec3(p00), prntToVec3(p10), prntToVec3(p11), prntToVec3(p01))
			b.Nrm = append(b.Nrm, prntToVec3(n0), prntToVec3(n1), prntToVec3(n1), prntToVec3(n0))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: 0},
				math3d.Vec2{X: u1, Y: 0},
				math3d.Vec2{X: u1, Y: float32(length)},
				math3d.Vec2{X: u0, Y: float32(length)},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		} else if rBot > 1e-6 {
			b.AddTri(p00, p10, c, 1.0)
		} else if rTop > 1e-6 {
			b.AddTri(a, p11, p01, 1.0)
		}

		if capTop && rTop > 1e-6 {
			b.AddTri(c, p01, p11, 1.0)
		}
		if capBot && rBot > 1e-6 {
			b.AddTri(a, p10, p00, 1.0)
		}
	}
}

func (b *prntMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
	if stacks < 3 || slices < 4 {
		return
	}
	pt := func(phi, theta float64) [3]float64 {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		return [3]float64{
			center[0] + rx*sp*ct,
			center[1] + ry*cp,
			center[2] + rz*sp*st,
		}
	}
	nrm := func(phi, theta float64) [3]float64 {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		return prntVecNorm([3]float64{
			(sp * ct) / max(1e-6, rx),
			cp / max(1e-6, ry),
			(sp * st) / max(1e-6, rz),
		})
	}
	for i := range stacks {
		phi0 := math.Pi * float64(i) / float64(stacks)
		phi1 := math.Pi * float64(i+1) / float64(stacks)
		v0 := float32(float64(i) / float64(stacks))
		v1 := float32(float64(i+1) / float64(stacks))
		for j := range slices {
			th0 := 2.0 * math.Pi * float64(j) / float64(slices)
			th1 := 2.0 * math.Pi * float64(j+1) / float64(slices)
			u0 := float32(float64(j) / float64(slices))
			u1 := float32(float64(j+1) / float64(slices))

			p00 := pt(phi0, th0)
			p01 := pt(phi0, th1)
			p10 := pt(phi1, th0)
			p11 := pt(phi1, th1)

			if i == 0 {
				b.AddTri(p00, p11, p10, 1.0)
			} else if i == stacks-1 {
				b.AddTri(p00, p01, p10, 1.0)
			} else {
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos, prntToVec3(p00), prntToVec3(p01), prntToVec3(p11), prntToVec3(p10))
				b.Nrm = append(b.Nrm,
					prntToVec3(nrm(phi0, th0)),
					prntToVec3(nrm(phi0, th1)),
					prntToVec3(nrm(phi1, th1)),
					prntToVec3(nrm(phi1, th0)),
				)
				b.Uv = append(b.Uv,
					math3d.Vec2{X: u0, Y: v0},
					math3d.Vec2{X: u1, Y: v0},
					math3d.Vec2{X: u1, Y: v1},
					math3d.Vec2{X: u0, Y: v1},
				)
				b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
			}
		}
	}
}

func (b *prntMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := prntVecAdd(center, prntRotEuler(lp, rx, ry, rz))
		n := prntVecNorm(prntRotEuler(ln, rx, ry, rz))
		return p, n
	}
	for i := range majorSegs {
		u0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		u1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		tu0 := float32(float64(i) / float64(majorSegs))
		tu1 := float32(float64(i+1) / float64(majorSegs))
		for j := range minorSegs {
			v0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			v1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			tv0 := float32(float64(j) / float64(minorSegs))
			tv1 := float32(float64(j+1) / float64(minorSegs))

			p00, n00 := ptAndNrm(u0, v0)
			p10, n10 := ptAndNrm(u1, v0)
			p11, n11 := ptAndNrm(u1, v1)
			p01, n01 := ptAndNrm(u0, v1)

			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, prntToVec3(p00), prntToVec3(p01), prntToVec3(p11), prntToVec3(p10))
			b.Nrm = append(b.Nrm, prntToVec3(n00), prntToVec3(n01), prntToVec3(n11), prntToVec3(n10))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: tu0, Y: tv0},
				math3d.Vec2{X: tu0, Y: tv1},
				math3d.Vec2{X: tu1, Y: tv1},
				math3d.Vec2{X: tu1, Y: tv0},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		}
	}
}

func (b *prntMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := prntVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = prntToVec3(n)
		}
	}
}

func (b *prntMeshBuilder) InternalAppendFrom(src *prntMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	base := uint32(len(b.Pos))
	for i := range src.Pos {
		p := [3]float64{
			float64(src.Pos[i].X) * scale,
			float64(src.Pos[i].Y) * scale,
			float64(src.Pos[i].Z) * scale,
		}
		pr := prntVecAdd(offset, prntRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := prntVecNorm(prntRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, prntToVec3(pr))
		b.Nrm = append(b.Nrm, prntToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func prntAppendSet(dst, src *prntBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func prntSetBoundsY(bs *prntBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range bs.AllBuilders() {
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

// BuildPrintshop generates a deterministic procedural vintage printshop,
// letterpress machine, type-case cabinet, or ink bench prop asset aligned flush
// to y = 0 with clean UVs, outward unit normals, tangents, and multi-material
// PBR slots.
func BuildPrintshop(opts PrintshopOptions) (*scenemodel.Built, PrintshopReport, error) {
	norm, err := prntResolveOptions(opts)
	if err != nil {
		return nil, PrintshopReport{}, err
	}

	rng := prntNewRNG(norm.seed)
	var bs prntBuilderSet

	switch norm.preset {
	case PrintshopTypeLetterpressMachine:
		prntBuildLetterpressMachine(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PrintshopTypeTypeCabinet:
		prntBuildTypeCabinet(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PrintshopTypeInkBench:
		prntBuildInkBench(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PrintshopTypePaperGuillotine:
		prntBuildPaperGuillotine(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PrintshopTypeDryingRack:
		prntBuildDryingRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PrintshopTypeBookbindPress:
		prntBuildBookbindPress(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PrintshopTypeBroadsheetStack:
		prntBuildBroadsheetStack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case PrintshopTypeVintagePrintshop:
		prntBuildVintagePrintshop(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := prntSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type prntSlot struct {
		name        string
		builder     *prntMeshBuilder
		color       math3d.Vec4
		roughness   float32
		metallic    float32
		emissive    math3d.Vec3
		doubleSided bool
	}

	slots := []prntSlot{
		{
			name:      "cast_iron",
			builder:   &bs.castIron,
			color:     math3d.Vec4{X: pal.castIronRGB[0], Y: pal.castIronRGB[1], Z: pal.castIronRGB[2], W: 1.0},
			roughness: pal.castIronRgh,
			metallic:  pal.castIronMet,
		},
		{
			name:      "oiled_steel",
			builder:   &bs.steel,
			color:     math3d.Vec4{X: pal.steelRGB[0], Y: pal.steelRGB[1], Z: pal.steelRGB[2], W: 1.0},
			roughness: pal.steelRgh,
			metallic:  pal.steelMet,
		},
		{
			name:      "aged_oak",
			builder:   &bs.oak,
			color:     math3d.Vec4{X: pal.oakRGB[0], Y: pal.oakRGB[1], Z: pal.oakRGB[2], W: 1.0},
			roughness: pal.oakRgh,
			metallic:  0.02,
		},
		{
			name:      "brushed_brass",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: pal.brassRgh,
			metallic:  pal.brassMet,
		},
		{
			name:      "lead_type",
			builder:   &bs.lead,
			color:     math3d.Vec4{X: pal.leadRGB[0], Y: pal.leadRGB[1], Z: pal.leadRGB[2], W: 1.0},
			roughness: pal.leadRgh,
			metallic:  pal.leadMet,
		},
		{
			name:      "black_ink",
			builder:   &bs.blackInk,
			color:     math3d.Vec4{X: pal.blackInkRGB[0], Y: pal.blackInkRGB[1], Z: pal.blackInkRGB[2], W: 1.0},
			roughness: pal.blackInkRgh,
			metallic:  0.04,
		},
		{
			name:      "crimson_ink",
			builder:   &bs.crimsonInk,
			color:     math3d.Vec4{X: pal.crimsonInkRGB[0], Y: pal.crimsonInkRGB[1], Z: pal.crimsonInkRGB[2], W: 1.0},
			roughness: pal.crimsonInkRgh,
			metallic:  0.04,
		},
		{
			name:        "cotton_paper",
			builder:     &bs.paper,
			color:       math3d.Vec4{X: pal.paperRGB[0], Y: pal.paperRGB[1], Z: pal.paperRGB[2], W: 1.0},
			roughness:   pal.paperRgh,
			metallic:    0.00,
			doubleSided: true,
		},
		{
			name:      "binding_leather",
			builder:   &bs.leather,
			color:     math3d.Vec4{X: pal.leatherRGB[0], Y: pal.leatherRGB[1], Z: pal.leatherRGB[2], W: 1.0},
			roughness: pal.leatherRgh,
			metallic:  0.02,
		},
		{
			name:      "enamel_shade",
			builder:   &bs.enamel,
			color:     math3d.Vec4{X: pal.enamelRGB[0], Y: pal.enamelRGB[1], Z: pal.enamelRGB[2], W: 1.0},
			roughness: pal.enamelRgh,
			metallic:  0.12,
		},
		{
			name:      "pendant_lamp_glow",
			builder:   &bs.lamp,
			color:     math3d.Vec4{X: pal.lampRGB[0], Y: pal.lampRGB[1], Z: pal.lampRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.lampRGB[0] * pal.lampGain,
				Y: pal.lampRGB[1] * pal.lampGain,
				Z: pal.lampRGB[2] * pal.lampGain,
			},
		},
	}

	var (
		parts       []scenemodel.Part
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasUVs      = true
		hasTangents = true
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
			return nil, PrintshopReport{}, fmt.Errorf("scene: printshop %s %s tangents: %w", norm.preset, sl.name, err)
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

		mat := scenemodel.Material{
			Name:        sl.name,
			BaseColor:   sl.color,
			Roughness:   sl.roughness,
			Metallic:    sl.metallic,
			Emissive:    sl.emissive,
			DoubleSided: sl.doubleSided,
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
		return nil, PrintshopReport{}, fmt.Errorf("scene: printshop %q produced no geometry", norm.preset)
	}

	nodeName := "printshop_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, PrintshopReport{}, err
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

	report := PrintshopReport{
		Type:        norm.preset,
		Style:       norm.style,
		Width:       norm.width,
		Depth:       norm.depth,
		Height:      norm.height,
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}

	return built, report, nil
}

// -----------------------------------------------------------------------------
// Shared Vintage Printshop Architectural & Mechanical Detail Helpers
// -----------------------------------------------------------------------------

// prntAddEnamelLamp builds an articulated brass gooseneck/stem workshop lamp
// with a flared vitreous enamel shade and a warm emissive filament bulb.
func prntAddEnamelLamp(bs *prntBuilderSet, mount [3]float64, head [3]float64, shadeR float64) {
	// Brass mounting clamp / base flange.
	bs.brass.AddCylinder(mount[0], mount[1]-0.015, mount[2], 0.032, 0.028, 0.035, 10, true, true)

	// Curved brass gooseneck arm via 2-segment elbow.
	mid := [3]float64{
		0.5*(mount[0]+head[0]) + (mount[0]-head[0])*0.18,
		max(mount[1], head[1]) + 0.14,
		0.5*(mount[2]+head[2]) + (mount[2]-head[2])*0.18,
	}
	bs.brass.AddCylinderBetween(mount, mid, 0.011, 0.010, 8, true, true)
	bs.brass.AddSphere(mid, 0.014, 0.014, 0.014, 6, 8)
	bs.brass.AddCylinderBetween(mid, [3]float64{head[0], head[1] + 0.055, head[2]}, 0.010, 0.010, 8, true, true)

	// Brass socket collar above the enamel shade.
	bs.brass.AddCylinder(head[0], head[1]+0.025, head[2], 0.028, 0.022, 0.045, 10, true, true)
	// Flared vitreous enamel shade.
	bs.enamel.AddCylinder(head[0], head[1]-0.065, head[2], shadeR, 0.032, 0.095, 14, false, true)
	// Rolled brass rim on the shade lip.
	bs.brass.AddTorus([3]float64{head[0], head[1] - 0.065, head[2]}, shadeR, 0.008, 16, 6, 0, 0, 0)
	// Warm glowing incandescent bulb inside the shade.
	bs.lamp.AddSphere([3]float64{head[0], head[1] - 0.045, head[2]}, shadeR*0.36, shadeR*0.42, shadeR*0.36, 8, 10)
}

// prntAddPendantLamp builds a hanging industrial enamel pendant lamp suspended
// from ceilingY down to headY at (cx, cz).
func prntAddPendantLamp(bs *prntBuilderSet, cx, cz, ceilingY, headY, shadeR float64) {
	// Ceiling canopy & cord.
	bs.castIron.AddCylinder(cx, ceilingY-0.04, cz, 0.055, 0.030, 0.04, 10, true, true)
	bs.castIron.AddCylinder(cx, headY+0.07, cz, 0.009, 0.009, max(0.05, ceilingY-0.04-(headY+0.07)), 8, true, true)
	// Brass socket.
	bs.brass.AddCylinder(cx, headY+0.02, cz, 0.032, 0.024, 0.055, 10, true, true)
	// Flared enamel dome shade.
	bs.enamel.AddCylinder(cx, headY-0.08, cz, shadeR, 0.036, 0.105, 16, false, true)
	bs.brass.AddTorus([3]float64{cx, headY - 0.08, cz}, shadeR, 0.009, 16, 6, 0, 0, 0)
	// Warm glowing bulb.
	bs.lamp.AddSphere([3]float64{cx, headY - 0.055, cz}, shadeR*0.34, shadeR*0.40, shadeR*0.34, 8, 10)
}

// prntAddSpokedWheel builds a cast-iron or brass spoked handwheel/flywheel
// centered at center, oriented along axis ('x', 'y', or 'z').
func prntAddSpokedWheel(bRim, bHub *prntMeshBuilder, center [3]float64, radius, rimThick float64, spokes int, axis byte) {
	var rx, ry, rz float64
	switch axis {
	case 'x':
		rz = math.Pi * 0.5
	case 'z':
		rx = math.Pi * 0.5
	}
	bRim.AddTorus(center, radius, rimThick, 20, 8, rx, ry, rz)
	// Central hub.
	hubHalf := rimThick * 1.6
	switch axis {
	case 'x':
		bHub.AddCylinderBetween(
			[3]float64{center[0] - hubHalf, center[1], center[2]},
			[3]float64{center[0] + hubHalf, center[1], center[2]},
			rimThick*2.1, rimThick*2.1, 12, true, true,
		)
	case 'z':
		bHub.AddCylinderBetween(
			[3]float64{center[0], center[1], center[2] - hubHalf},
			[3]float64{center[0], center[1], center[2] + hubHalf},
			rimThick*2.1, rimThick*2.1, 12, true, true,
		)
	default:
		bHub.AddCylinder(center[0], center[1]-hubHalf, center[2], rimThick*2.1, rimThick*2.1, hubHalf*2, 12, true, true)
	}
	// Spokes.
	for i := range spokes {
		ang := 2.0 * math.Pi * float64(i) / float64(spokes)
		ca, sa := math.Cos(ang), math.Sin(ang)
		var end [3]float64
		switch axis {
		case 'x':
			end = [3]float64{center[0], center[1] + radius*ca, center[2] + radius*sa}
		case 'z':
			end = [3]float64{center[0] + radius*ca, center[1] + radius*sa, center[2]}
		default:
			end = [3]float64{center[0] + radius*ca, center[1], center[2] + radius*sa}
		}
		bHub.AddCylinderBetween(center, end, rimThick*0.65, rimThick*0.52, 8, true, true)
	}
}

// prntAddPaperStack builds a stack of slightly jittered cream cotton rag paper
// sheets with optional printed black/crimson header strips on the top sheet.
func prntAddPaperStack(bs *prntBuilderSet, cx, y0, cz, sx, sz, totalH float64, layers int, printed bool, rng *prntRNG) {
	if layers < 1 {
		layers = 1
	}
	layerH := totalH / float64(layers)
	for i := range layers {
		jx := rng.RangeF(-0.008, 0.008)
		jz := rng.RangeF(-0.008, 0.008)
		ry := rng.RangeF(-0.025, 0.025)
		cy := y0 + (float64(i)+0.5)*layerH
		bs.paper.AddOrientedBox([3]float64{cx + jx, cy, cz + jz}, sx, layerH*0.94, sz, 0, ry, 0)
	}
	if printed {
		topY := y0 + totalH + 0.002
		// Crimson masthead bar and black broadsheet text columns on the top sheet.
		bs.crimsonInk.AddBox(cx-sx*0.36, topY, cz-sz*0.36, cx+sx*0.36, topY+0.0025, cz-sz*0.24)
		for col := range 3 {
			x0 := cx - sx*0.36 + float64(col)*sx*0.26
			bs.blackInk.AddBox(x0, topY, cz-sz*0.18, x0+sx*0.20, topY+0.002, cz+sz*0.34)
		}
	}
}

// prntAddGalleyTray builds a brushed-brass compositor's galley tray populated
// with rows of lead movable-type blocks.
func prntAddGalleyTray(bs *prntBuilderSet, center [3]float64, sx, sz, rx, ry, rz float64, rng *prntRNG) {
	trayH := 0.024
	wall := 0.012
	// Base plate.
	bs.brass.AddOrientedBox(center, sx, 0.006, sz, rx, ry, rz)
	// Three raised brass rim walls (open on one short end for sliding type).
	xform := func(lx, ly, lz float64) [3]float64 {
		return prntVecAdd(center, prntRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
	}
	bs.brass.AddOrientedBox(xform(0, trayH*0.5, -sz*0.5+wall*0.5), sx, trayH, wall, rx, ry, rz)
	bs.brass.AddOrientedBox(xform(-sx*0.5+wall*0.5, trayH*0.5, 0), wall, trayH, sz, rx, ry, rz)
	bs.brass.AddOrientedBox(xform(sx*0.5-wall*0.5, trayH*0.5, 0), wall, trayH, sz, rx, ry, rz)

	// Rows of lead movable-type blocks seated inside the tray.
	rows := 4
	cols := 6
	innerW := sx - wall*2.8
	innerD := sz - wall*2.8
	for r := range rows {
		for c := range cols {
			lx := -innerW*0.5 + (float64(c)+0.5)*innerW/float64(cols)
			lz := -innerD*0.5 + (float64(r)+0.5)*innerD/float64(rows)
			th := rng.RangeF(0.016, 0.023)
			bs.lead.AddOrientedBox(xform(lx, 0.003+th*0.5, lz), innerW/float64(cols)*0.82, th, innerD/float64(rows)*0.78, rx, ry, rz)
		}
	}
}

// prntAddInkTin builds a cylindrical printer's ink tin with brass lid ring and
// glossy ink surface.
func prntAddInkTin(bs *prntBuilderSet, cx, y0, cz, r, h float64, crimson bool) {
	bs.steel.AddCylinder(cx, y0, cz, r, r, h, 12, true, false)
	bs.brass.AddTorus([3]float64{cx, y0 + h, cz}, r, 0.005, 14, 6, 0, 0, 0)
	if crimson {
		bs.crimsonInk.AddCylinder(cx, y0+h*0.86, cz, r*0.92, r*0.92, h*0.14, 12, false, true)
	} else {
		bs.blackInk.AddCylinder(cx, y0+h*0.86, cz, r*0.92, r*0.92, h*0.14, 12, false, true)
	}
}

// prntAddLeatherBook builds a hardcover leather-bound book with recessed cream
// page block and raised spine bands.
func prntAddLeatherBook(bs *prntBuilderSet, center [3]float64, sx, sy, sz, ry float64) {
	coverT := 0.007
	// Top and bottom leather boards.
	bs.leather.AddOrientedBox([3]float64{center[0], center[1] - sy*0.5 + coverT*0.5, center[2]}, sx, coverT, sz, 0, ry, 0)
	bs.leather.AddOrientedBox([3]float64{center[0], center[1] + sy*0.5 - coverT*0.5, center[2]}, sx, coverT, sz, 0, ry, 0)
	// Spine on -X edge.
	spineOff := prntRotEuler([3]float64{-sx*0.5 + coverT*0.5, 0, 0}, 0, ry, 0)
	bs.leather.AddOrientedBox(prntVecAdd(center, spineOff), coverT*1.3, sy, sz, 0, ry, 0)
	// Cream cotton-rag page block recessed slightly inside the boards.
	pageOff := prntRotEuler([3]float64{0.004, 0, 0}, 0, ry, 0)
	bs.paper.AddOrientedBox(prntVecAdd(center, pageOff), sx-0.016, sy-coverT*2.0, sz-0.016, 0, ry, 0)
	// Brass spine trim bands.
	for _, f := range []float64{-0.32, 0.0, 0.32} {
		bOff := prntRotEuler([3]float64{-sx * 0.502, 0, f * sz}, 0, ry, 0)
		bs.brass.AddOrientedBox(prntVecAdd(center, bOff), 0.008, sy*0.92, 0.008, 0, ry, 0)
	}
}

// -----------------------------------------------------------------------------
// Preset 1: Letterpress Machine (letterpress-machine)
// -----------------------------------------------------------------------------

func prntBuildLetterpressMachine(bs *prntBuilderSet, w, d, h float64, rng *prntRNG) {
	halfW := w * 0.5
	halfD := d * 0.5

	// Heavy cast-iron plinth rails resting flush on y = 0.
	footH := 0.09
	bs.castIron.AddBox(-halfW*0.72, 0, -halfD*0.54, halfW*0.72, footH, -halfD*0.36)
	bs.castIron.AddBox(-halfW*0.72, 0, halfD*0.36, halfW*0.72, footH, halfD*0.54)
	// Cross tie-beams linking front and rear rails.
	bs.castIron.AddBox(-halfW*0.64, 0.02, -halfD*0.44, -halfW*0.50, footH+0.03, halfD*0.44)
	bs.castIron.AddBox(halfW*0.50, 0.02, -halfD*0.44, halfW*0.64, footH+0.03, halfD*0.44)

	// Twin arched cast-iron side cheeks (front and back frames).
	bedY := 0.92
	frameTopY := 1.56
	for _, zSign := range []float64{-1, 1} {
		zCenter := zSign * halfD * 0.45
		z0, z1 := zCenter-0.065, zCenter+0.065
		// Splayed lower legs.
		bs.castIron.AddBox(-halfW*0.62, footH, z0, -halfW*0.44, bedY, z1)
		bs.castIron.AddBox(halfW*0.44, footH, z0, halfW*0.62, bedY, z1)
		// Central waist girder.
		bs.castIron.AddBox(-halfW*0.64, bedY-0.14, z0-0.01, halfW*0.64, bedY+0.04, z1+0.01)
		// Arched upper cheeks supporting the impression cylinder bearings.
		bs.castIron.AddBox(-halfW*0.38, bedY, z0, -halfW*0.20, frameTopY-0.12, z1)
		bs.castIron.AddBox(halfW*0.20, bedY, z0, halfW*0.38, frameTopY-0.12, z1)
		bs.castIron.AddBox(-halfW*0.34, frameTopY-0.14, z0-0.01, halfW*0.34, frameTopY, z1+0.01)
		// Decorative brass bearing caps on the impression cylinder axle.
		bs.brass.AddCylinder(0, bedY+0.26, zCenter+zSign*0.07, 0.085, 0.085, 0.04, 12, true, true)
	}

	// Horizontal steel guide rails & reciprocating press bed.
	railLen := w * 0.72
	for _, rz := range []float64{-halfD * 0.28, halfD * 0.28} {
		bs.steel.AddCylinderBetween(
			[3]float64{-railLen * 0.5, bedY + 0.04, rz},
			[3]float64{railLen * 0.5, bedY + 0.04, rz},
			0.022, 0.022, 10, true, true,
		)
	}
	bedShift := rng.RangeF(-0.08, 0.08)
	// Cast-iron type bed carriage.
	bs.castIron.AddBox(-0.56+bedShift, bedY+0.05, -halfD*0.36, 0.56+bedShift, bedY+0.12, halfD*0.36)
	// Locked iron chase frame with lead movable-type forme inside.
	bs.castIron.AddBox(-0.46+bedShift, bedY+0.12, -halfD*0.30, 0.46+bedShift, bedY+0.16, -halfD*0.26)
	bs.castIron.AddBox(-0.46+bedShift, bedY+0.12, halfD*0.26, 0.46+bedShift, bedY+0.16, halfD*0.30)
	bs.castIron.AddBox(-0.46+bedShift, bedY+0.12, -halfD*0.28, -0.42+bedShift, bedY+0.16, halfD*0.28)
	bs.castIron.AddBox(0.42+bedShift, bedY+0.12, -halfD*0.28, 0.46+bedShift, bedY+0.16, halfD*0.28)
	// Dense rows of lead movable-type blocks locked in the forme.
	for row := range 5 {
		z0 := -halfD*0.23 + float64(row)*(halfD*0.46/5.0)
		for col := range 7 {
			x0 := -0.39 + bedShift + float64(col)*0.112
			th := rng.RangeF(0.032, 0.044)
			bs.lead.AddBox(x0, bedY+0.12, z0, x0+0.095, bedY+0.12+th, z0+0.062)
		}
	}
	// Brass quoins (locking wedges) along the chase margin.
	for _, qx := range []float64{-0.28 + bedShift, 0.0 + bedShift, 0.28 + bedShift} {
		bs.brass.AddBox(qx-0.035, bedY+0.12, halfD*0.21, qx+0.035, bedY+0.165, halfD*0.255)
	}

	// Main oiled-steel impression cylinder spanning between the side cheeks.
	cylY := bedY + 0.34
	bs.steel.AddCylinderBetween(
		[3]float64{0, cylY, -halfD * 0.42},
		[3]float64{0, cylY, halfD * 0.42},
		0.20, 0.20, 20, true, true,
	)
	// Brass end-rings and steel drive axle.
	bs.brass.AddTorus([3]float64{0, cylY, -halfD * 0.39}, 0.205, 0.015, 20, 6, math.Pi*0.5, 0, 0)
	bs.brass.AddTorus([3]float64{0, cylY, halfD * 0.39}, 0.205, 0.015, 20, 6, math.Pi*0.5, 0, 0)
	bs.steel.AddCylinderBetween(
		[3]float64{0, cylY, -halfD * 0.58},
		[3]float64{0, cylY, halfD * 0.58},
		0.036, 0.036, 12, true, true,
	)

	// Inking roller train (3 oiled-steel / black-inked rollers) and ink fountain trough on -X side.
	rollerOffsets := [][2]float64{{-0.34, 0.26}, {-0.46, 0.36}, {-0.54, 0.22}}
	for _, ro := range rollerOffsets {
		bs.blackInk.AddCylinderBetween(
			[3]float64{ro[0], bedY + ro[1], -halfD * 0.37},
			[3]float64{ro[0], bedY + ro[1], halfD * 0.37},
			0.044, 0.044, 14, true, true,
		)
		bs.steel.AddCylinderBetween(
			[3]float64{ro[0], bedY + ro[1], -halfD * 0.48},
			[3]float64{ro[0], bedY + ro[1], halfD * 0.48},
			0.016, 0.016, 10, true, true,
		)
	}
	// Cast-iron ink fountain duct filled with glossy black ink.
	bs.castIron.AddBox(-0.74, bedY+0.28, -halfD*0.40, -0.56, bedY+0.42, halfD*0.40)
	bs.blackInk.AddBox(-0.71, bedY+0.36, -halfD*0.36, -0.58, bedY+0.435, halfD*0.36)

	// Overhead brass pressure-adjusting screw & spoked handwheel.
	bs.steel.AddCylinder(0, frameTopY-0.06, 0, 0.034, 0.034, 0.34, 12, true, true)
	bs.brass.AddCylinder(0, frameTopY, 0, 0.062, 0.062, 0.055, 12, true, true)
	prntAddSpokedWheel(&bs.brass, &bs.brass, [3]float64{0, frameTopY + 0.28, 0}, 0.22, 0.022, 6, 'y')

	// Large spoked cast-iron flywheel on the +Z side with brass rim accent & turned oak handle.
	fwCenter := [3]float64{0.18, 0.78, halfD * 0.62}
	prntAddSpokedWheel(&bs.castIron, &bs.castIron, fwCenter, 0.46, 0.038, 6, 'z')
	bs.brass.AddTorus(fwCenter, 0.42, 0.012, 20, 6, math.Pi*0.5, 0, 0)
	// Turned oak crank handle on the flywheel rim.
	bs.oak.AddCylinderBetween(
		[3]float64{fwCenter[0] + 0.34, fwCenter[1], fwCenter[2] + 0.03},
		[3]float64{fwCenter[0] + 0.34, fwCenter[1], fwCenter[2] + 0.19},
		0.022, 0.018, 10, true, true,
	)

	// Slanted aged-oak paper feed table (-X) and delivery table (+X) with rag paper stacks.
	bs.oak.AddOrientedBox([3]float64{-halfW * 0.78, bedY + 0.42, 0}, 0.58, 0.036, d*0.64, 0, 0, -0.22)
	bs.castIron.AddCylinderBetween([3]float64{-halfW * 0.56, bedY, -halfD * 0.30}, [3]float64{-halfW * 0.88, bedY + 0.38, -halfD * 0.30}, 0.018, 0.018, 8, true, true)
	bs.castIron.AddCylinderBetween([3]float64{-halfW * 0.56, bedY, halfD * 0.30}, [3]float64{-halfW * 0.88, bedY + 0.38, halfD * 0.30}, 0.018, 0.018, 8, true, true)
	prntAddPaperStack(bs, -halfW*0.78, bedY+0.44, 0, 0.42, d*0.50, 0.065, 5, false, rng)

	bs.oak.AddOrientedBox([3]float64{halfW * 0.78, bedY + 0.14, 0}, 0.60, 0.036, d*0.64, 0, 0, 0.12)
	bs.castIron.AddCylinderBetween([3]float64{halfW * 0.56, bedY - 0.12, -halfD * 0.30}, [3]float64{halfW * 0.88, bedY + 0.12, -halfD * 0.30}, 0.018, 0.018, 8, true, true)
	bs.castIron.AddCylinderBetween([3]float64{halfW * 0.56, bedY - 0.12, halfD * 0.30}, [3]float64{halfW * 0.88, bedY + 0.12, halfD * 0.30}, 0.018, 0.018, 8, true, true)
	prntAddPaperStack(bs, halfW*0.78, bedY+0.17, 0, 0.44, d*0.52, 0.08, 6, true, rng)

	// Foot treadle bar at the bottom front.
	bs.castIron.AddBox(-0.34, 0.16, halfD*0.48, 0.34, 0.21, halfD*0.70)
	bs.steel.AddCylinderBetween([3]float64{-0.28, 0.18, halfD * 0.48}, [3]float64{-0.28, 0.52, halfD * 0.42}, 0.015, 0.015, 8, true, true)
	bs.steel.AddCylinderBetween([3]float64{0.28, 0.18, halfD * 0.48}, [3]float64{0.28, 0.52, halfD * 0.42}, 0.015, 0.015, 8, true, true)

	// Articulated brass & enamel work lamp mounted on the rear-right frame.
	prntAddEnamelLamp(bs,
		[3]float64{halfW * 0.32, frameTopY, -halfD * 0.42},
		[3]float64{0.18, h - 0.10, -0.06},
		0.13,
	)
}

// -----------------------------------------------------------------------------
// Preset 2: Type-Case Cabinet (type-cabinet)
// -----------------------------------------------------------------------------

func prntBuildTypeCabinet(bs *prntBuilderSet, w, d, h float64, rng *prntRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	bodyH := h * 0.74
	plinthH := 0.09

	// Aged-oak plinth base resting flush on y = 0.
	bs.oak.AddBox(-halfW, 0, -halfD, halfW, plinthH, halfD)
	// Cast-iron corner floor-protection brackets.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.castIron.AddBox(sx*halfW-0.05*sx, 0, sz*halfD-0.05*sz, sx*halfW+0.008*sx, plinthH+0.02, sz*halfD+0.008*sz)
		}
	}

	// Main oak cabinet carcass: left, right, back, top, and central vertical divider.
	wall := 0.042
	bs.oak.AddBox(-halfW, plinthH, -halfD, -halfW+wall, bodyH, halfD)
	bs.oak.AddBox(halfW-wall, plinthH, -halfD, halfW, bodyH, halfD)
	bs.oak.AddBox(-halfW, plinthH, -halfD, halfW, bodyH, -halfD+wall)
	bs.oak.AddBox(-0.022, plinthH, -halfD+wall, 0.022, bodyH, halfD-0.01)
	bs.oak.AddBox(-halfW-0.02, bodyH, -halfD-0.02, halfW+0.02, bodyH+0.045, halfD+0.02)

	// 12 California job-case type drawers (2 columns x 6 rows), with 2 drawers pulled partially open.
	colW := (w - wall*2 - 0.044) * 0.5
	rowH := (bodyH - plinthH - 0.08) / 6.0
	openCol := int(rng.NextU64() % 2)
	openRowA := 3
	openRowB := 4

	for col := range 2 {
		cx := -halfW + wall + colW*0.5 + float64(col)*(colW+0.044)
		for row := range 6 {
			y0 := plinthH + 0.04 + float64(row)*rowH
			y1 := y0 + rowH - 0.014
			pull := 0.0
			if (col == openCol && row == openRowA) || (col == 1-openCol && row == openRowB) {
				pull = rng.RangeF(0.24, 0.34)
			}

			// Drawer front panel.
			frontZ := halfD + pull
			bs.oak.AddBox(cx-colW*0.47, y0, frontZ-0.028, cx+colW*0.47, y1, frontZ)
			// Brass cup handle & label card frame on each drawer front.
			midY := 0.5 * (y0 + y1)
			bs.brass.AddBox(cx-0.055, midY-0.018, frontZ, cx+0.055, midY+0.016, frontZ+0.022)
			bs.brass.AddBox(cx-0.045, midY+0.026, frontZ, cx+0.045, midY+0.052, frontZ+0.009)
			bs.paper.AddBox(cx-0.036, midY+0.031, frontZ+0.008, cx+0.036, midY+0.047, frontZ+0.011)

			// If pulled open, construct the drawer box, divided type-case grid, and lead type blocks!
			if pull > 0.01 {
				backZ := frontZ - d*0.78
				// Side & bottom boards.
				bs.oak.AddBox(cx-colW*0.45, y0, backZ, cx+colW*0.45, y0+0.014, frontZ-0.028)
				bs.oak.AddBox(cx-colW*0.45, y0, backZ, cx-colW*0.42, y1-0.015, frontZ-0.028)
				bs.oak.AddBox(cx+colW*0.42, y0, backZ, cx+colW*0.45, y1-0.015, frontZ-0.028)
				// Internal California job-case wooden dividers.
				for dx := 1; dx <= 4; dx++ {
					px := cx - colW*0.42 + float64(dx)*(colW*0.84/5.0)
					bs.oak.AddBox(px-0.005, y0+0.014, halfD-0.04, px+0.005, y1-0.025, frontZ-0.028)
				}
				for dz := 1; dz <= 2; dz++ {
					pz := halfD - 0.02 + float64(dz)*(pull/3.0)
					bs.oak.AddBox(cx-colW*0.42, y0+0.014, pz-0.005, cx+colW*0.42, y1-0.025, pz+0.005)
				}
				// Lead movable-type sorts packed into the exposed compartments.
				for cxIdx := range 5 {
					cellX := cx - colW*0.35 + float64(cxIdx)*(colW*0.84/5.0)
					for czIdx := range 2 {
						cellZ := halfD + 0.02 + float64(czIdx)*(pull*0.42)
						bh := rng.RangeF(0.024, 0.042)
						bs.lead.AddBox(cellX-0.038, y0+0.014, cellZ-0.032, cellX+0.038, y0+0.014+bh, cellZ+0.032)
					}
				}
			}
		}
	}

	// Sloped compositor's working bank on top of the cabinet with brass ledge.
	bankBaseY := bodyH + 0.045
	bs.oak.AddOrientedBox([3]float64{0, bankBaseY + 0.14, -0.02}, w*0.98, 0.035, d*0.92, 0.24, 0, 0)
	// Rear & side oak cheeks supporting the sloped bank.
	bs.oak.AddBox(-halfW+0.02, bankBaseY, -halfD+0.02, -halfW+0.06, bankBaseY+0.25, -halfD+0.14)
	bs.oak.AddBox(halfW-0.06, bankBaseY, -halfD+0.02, halfW-0.02, bankBaseY+0.25, -halfD+0.14)
	// Brass lip rail along the lower edge of the sloped bank to catch galley trays.
	bs.brass.AddBox(-halfW*0.95, bankBaseY+0.03, halfD*0.76, halfW*0.95, bankBaseY+0.075, halfD*0.82)

	// Two brass galley trays loaded with lead movable type resting on the sloped bank.
	prntAddGalleyTray(bs, [3]float64{-w * 0.24, bankBaseY + 0.17, 0.02}, 0.44, 0.34, 0.24, 0, 0, rng)
	prntAddGalleyTray(bs, [3]float64{w * 0.23, bankBaseY + 0.17, 0.02}, 0.40, 0.32, 0.24, 0.04, 0, rng)

	// Proof sheet and crimson ink pot on the right side of the bank.
	prntAddPaperStack(bs, w*0.36, bankBaseY+0.06, halfD*0.40, 0.22, 0.26, 0.025, 3, true, rng)

	// Overhead brass & enamel compositor's lamp mounted to the rear riser.
	prntAddEnamelLamp(bs,
		[3]float64{0, bankBaseY + 0.24, -halfD + 0.06},
		[3]float64{0, h - 0.08, 0.08},
		0.13,
	)
}

// -----------------------------------------------------------------------------
// Preset 3: Ink Bench (ink-bench)
// -----------------------------------------------------------------------------

func prntBuildInkBench(bs *prntBuilderSet, w, d, h float64, rng *prntRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	tableY := 0.90
	legT := 0.085

	// Four sturdy aged-oak corner legs with cast-iron floor shoes.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * (halfW - legT*0.7)
			lz := sz * (halfD - legT*0.7)
			bs.castIron.AddBox(lx-legT*0.56, 0, lz-legT*0.56, lx+legT*0.56, 0.07, lz+legT*0.56)
			bs.oak.AddBox(lx-legT*0.5, 0.07, lz-legT*0.5, lx+legT*0.5, tableY-0.05, lz+legT*0.5)
		}
	}

	// Lower oak storage shelf & iron stretchers.
	shelfY := 0.26
	bs.oak.AddBox(-halfW+0.06, shelfY, -halfD+0.06, halfW-0.06, shelfY+0.036, halfD-0.06)
	bs.castIron.AddBox(-halfW+0.04, tableY-0.14, -halfD+0.06, halfW-0.04, tableY-0.05, -halfD+0.10)
	bs.castIron.AddBox(-halfW+0.04, tableY-0.14, halfD-0.10, halfW-0.04, tableY-0.05, halfD-0.06)

	// Thick oak butcher-block tabletop with brass edge trim.
	bs.oak.AddBox(-halfW, tableY-0.05, -halfD, halfW, tableY, halfD)
	bs.brass.AddBox(-halfW-0.008, tableY-0.04, halfD-0.005, halfW+0.008, tableY-0.01, halfD+0.008)

	// Heavy cast-iron / dark stone ink-mixing slab on the left-center top.
	slabX0, slabX1 := -halfW*0.84, 0.14
	slabZ0, slabZ1 := -halfD*0.72, halfD*0.70
	bs.castIron.AddBox(slabX0, tableY, slabZ0, slabX1, tableY+0.035, slabZ1)

	// Glossy black and crimson printer's ink patches rolled out on the ink slab.
	bs.blackInk.AddBox(slabX0+0.08, tableY+0.035, slabZ0+0.08, slabX0+0.52, tableY+0.042, slabZ1-0.08)
	bs.crimsonInk.AddBox(slabX0+0.58, tableY+0.035, slabZ0+0.12, slabX1-0.08, tableY+0.042, slabZ1-0.14)
	// Small glossy ink mounds from palette knife.
	for i := range 3 {
		mx := slabX0 + 0.16 + float64(i)*0.12 + rng.RangeF(-0.02, 0.02)
		mz := slabZ0 + 0.16 + rng.RangeF(-0.03, 0.03)
		bs.blackInk.AddSphere([3]float64{mx, tableY + 0.044, mz}, 0.036, 0.016, 0.030, 6, 8)
	}
	bs.crimsonInk.AddSphere([3]float64{slabX1 - 0.18, tableY + 0.044, slabZ0 + 0.20}, 0.034, 0.015, 0.028, 6, 8)

	// Twin-handled printer's brayer rollers resting on the ink slab and oak rack.
	addBrayer := func(cx, cy, cz, ry float64, crimson bool) {
		pA := prntVecAdd([3]float64{cx, cy, cz}, prntRotEuler([3]float64{-0.16, 0, 0}, 0, ry, 0))
		pB := prntVecAdd([3]float64{cx, cy, cz}, prntRotEuler([3]float64{0.16, 0, 0}, 0, ry, 0))
		if crimson {
			bs.crimsonInk.AddCylinderBetween(pA, pB, 0.032, 0.032, 12, true, true)
		} else {
			bs.blackInk.AddCylinderBetween(pA, pB, 0.034, 0.034, 12, true, true)
		}
		// Steel yoke arms + turned oak handle.
		hBase := prntVecAdd([3]float64{cx, cy, cz}, prntRotEuler([3]float64{0, 0, 0.12}, 0, ry, 0))
		hEnd := prntVecAdd([3]float64{cx, cy, cz}, prntRotEuler([3]float64{0, 0, 0.28}, 0, ry, 0))
		bs.steel.AddCylinderBetween(pA, hBase, 0.008, 0.008, 8, true, true)
		bs.steel.AddCylinderBetween(pB, hBase, 0.008, 0.008, 8, true, true)
		bs.oak.AddCylinderBetween(hBase, hEnd, 0.018, 0.014, 10, true, true)
	}
	addBrayer(slabX0+0.30, tableY+0.072, 0.05, rng.RangeF(-0.22, 0.22), false)
	addBrayer(slabX1-0.22, tableY+0.070, 0.08, rng.RangeF(-0.30, 0.30), true)

	// Steel palette knives resting beside the slab.
	bs.oak.AddOrientedBox([3]float64{0.26, tableY + 0.014, 0.16}, 0.022, 0.018, 0.11, 0, 0.28, 0)
	bs.steel.AddOrientedBox([3]float64{0.29, tableY + 0.010, 0.05}, 0.020, 0.004, 0.14, 0, 0.28, 0)

	// Ink tins arranged on the right bench top and on the lower shelf.
	prntAddInkTin(bs, 0.42, tableY, -0.18, 0.068, 0.13, false)
	prntAddInkTin(bs, 0.58, tableY, -0.15, 0.062, 0.12, true)
	prntAddInkTin(bs, 0.72, tableY, -0.20, 0.058, 0.11, false)
	// Proof paper stack on the right front corner.
	prntAddPaperStack(bs, 0.56, tableY, 0.16, 0.36, 0.28, 0.055, 5, true, rng)

	// Lower shelf supplies: bulk ink cans, extra rag paper ream, and leather apron roll.
	for i := range 4 {
		ix := -0.58 + float64(i)*0.22
		prntAddInkTin(bs, ix, shelfY+0.036, -0.04, 0.075, 0.16, i%2 == 1)
	}
	prntAddPaperStack(bs, 0.46, shelfY+0.036, 0.02, 0.52, 0.38, 0.14, 6, false, rng)
	bs.leather.AddCylinderBetween([3]float64{-0.76, shelfY + 0.09, -0.18}, [3]float64{-0.76, shelfY + 0.09, 0.18}, 0.055, 0.055, 12, true, true)

	// Rear wooden tool rail with brass hooks and clamped enamel bench lamp.
	bs.oak.AddBox(-halfW+0.04, tableY, -halfD+0.02, halfW-0.04, tableY+0.24, -halfD+0.06)
	prntAddEnamelLamp(bs,
		[3]float64{-0.18, tableY + 0.24, -halfD + 0.05},
		[3]float64{-0.18, h - 0.08, -0.02},
		0.13,
	)
}

// -----------------------------------------------------------------------------
// Preset 4: Paper Guillotine (paper-guillotine)
// -----------------------------------------------------------------------------

func prntBuildPaperGuillotine(bs *prntBuilderSet, w, d, h float64, rng *prntRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	bedY := 0.86

	// Heavy cast-iron A-frame pedestal stand resting on y = 0.
	for _, sx := range []float64{-1, 1} {
		lx := sx * (halfW * 0.66)
		bs.castIron.AddBox(lx-0.08, 0, -halfD*0.58, lx+0.08, 0.09, halfD*0.58)
		bs.castIron.AddBox(lx-0.06, 0.09, -halfD*0.44, lx+0.06, bedY, -halfD*0.26)
		bs.castIron.AddBox(lx-0.06, 0.09, halfD*0.26, lx+0.06, bedY, halfD*0.44)
		bs.castIron.AddBox(lx-0.05, 0.38, -halfD*0.36, lx+0.05, 0.48, halfD*0.36)
	}
	// Lower cross tie bar and foot-clamp treadle.
	bs.castIron.AddBox(-halfW*0.66, 0.34, -0.06, halfW*0.66, 0.42, 0.06)
	bs.castIron.AddBox(-0.28, 0.14, halfD*0.38, 0.28, 0.19, halfD*0.62)

	// Flat cast-iron cutting bed with inlaid brass measurement rule & back-gauge fence.
	bs.castIron.AddBox(-halfW*0.78, bedY-0.06, -halfD*0.64, halfW*0.78, bedY, halfD*0.62)
	bs.brass.AddBox(-0.04, bedY, -halfD*0.58, 0.04, bedY+0.008, halfD*0.56)
	// Back-gauge fence and steel leadscrew.
	fenceZ := -halfD*0.34 + rng.RangeF(-0.06, 0.06)
	bs.castIron.AddBox(-halfW*0.64, bedY, fenceZ-0.04, halfW*0.64, bedY+0.12, fenceZ)
	bs.steel.AddCylinderBetween([3]float64{0, bedY - 0.09, -halfD * 0.62}, [3]float64{0, bedY - 0.09, halfD * 0.68}, 0.018, 0.018, 10, true, true)
	prntAddSpokedWheel(&bs.brass, &bs.brass, [3]float64{0, bedY - 0.09, halfD * 0.72}, 0.11, 0.014, 4, 'z')

	// Massive arched cast-iron blade yoke spanning across the bed.
	archTopY := bedY + 0.66
	for _, sx := range []float64{-1, 1} {
		ax := sx * (halfW * 0.68)
		bs.castIron.AddBox(ax-0.075, bedY, -0.10, ax+0.075, archTopY-0.08, 0.10)
	}
	bs.castIron.AddBox(-halfW*0.72, archTopY-0.12, -0.11, halfW*0.72, archTopY, 0.11)

	// Overhead brass clamping handwheel & threaded steel press-clamp beam.
	bs.steel.AddCylinder(0, bedY+0.16, 0, 0.030, 0.030, archTopY-bedY+0.14, 12, true, true)
	bs.brass.AddCylinder(0, archTopY, 0, 0.056, 0.056, 0.05, 12, true, true)
	prntAddSpokedWheel(&bs.brass, &bs.brass, [3]float64{0, archTopY + 0.28, 0}, 0.22, 0.020, 6, 'y')
	// Clamp bar pressing down on the paper stack.
	bs.castIron.AddBox(-halfW*0.58, bedY+0.12, -0.055, halfW*0.58, bedY+0.19, 0.055)

	// Beveled oiled-steel guillotine blade angled inside the yoke.
	bs.steel.AddOrientedBox([3]float64{0, bedY + 0.29, 0.08}, w*0.64, 0.11, 0.018, 0, 0, -0.06)
	bs.castIron.AddOrientedBox([3]float64{0, bedY + 0.35, 0.08}, w*0.66, 0.045, 0.036, 0, 0, -0.06)

	// Long counterweighted pull-lever arm on the +X side with turned oak grip & iron ball.
	pivot := [3]float64{halfW * 0.68, bedY + 0.42, 0.10}
	gripEnd := [3]float64{halfW * 0.96, bedY + 0.12, 0.44}
	weightEnd := [3]float64{halfW * 0.56, bedY + 0.72, -0.22}
	bs.castIron.AddCylinderBetween(weightEnd, gripEnd, 0.024, 0.020, 10, true, true)
	bs.castIron.AddSphere(weightEnd, 0.095, 0.095, 0.095, 10, 12)
	bs.oak.AddCylinderBetween(gripEnd, [3]float64{gripEnd[0] + 0.08, gripEnd[1] - 0.06, gripEnd[2] + 0.12}, 0.024, 0.020, 10, true, true)
	bs.brass.AddSphere(pivot, 0.045, 0.045, 0.045, 8, 10)

	// Stack of cream cotton-rag paper clamped under the blade, plus offcut strips in front.
	prntAddPaperStack(bs, 0, bedY, -0.06, 0.62, 0.42, 0.11, 7, true, rng)
	prntAddPaperStack(bs, 0.04, bedY, 0.30, 0.56, 0.12, 0.035, 3, false, rng)

	// Overhead enamel task lamp mounted to the top of the cast-iron arch.
	prntAddEnamelLamp(bs,
		[3]float64{-halfW * 0.48, archTopY, -0.04},
		[3]float64{-0.14, h - 0.06, 0.12},
		0.12,
	)
}

// -----------------------------------------------------------------------------
// Preset 5: Drying Rack (drying-rack)
// -----------------------------------------------------------------------------

func prntBuildDryingRack(bs *prntBuilderSet, w, d, h float64, rng *prntRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	postT := 0.068

	// Four tall aged-oak corner posts with cast-iron floor caster brackets.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (halfW - postT*0.6)
			pz := sz * (halfD - postT*0.6)
			bs.castIron.AddBox(px-postT*0.65, 0, pz-postT*0.65, px+postT*0.65, 0.07, pz+postT*0.65)
			bs.oak.AddBox(px-postT*0.5, 0.07, pz-postT*0.5, px+postT*0.5, h-0.12, pz+postT*0.5)
		}
	}

	// Top cornice rails & iron diagonal side cross-braces.
	topY := h - 0.14
	bs.oak.AddBox(-halfW, topY, -halfD+0.02, halfW, topY+0.06, -halfD+0.08)
	bs.oak.AddBox(-halfW, topY, halfD-0.08, halfW, topY+0.06, halfD-0.02)
	for _, sx := range []float64{-1, 1} {
		px := sx * (halfW - postT*0.6)
		bs.castIron.AddCylinderBetween([3]float64{px, 0.16, -halfD + 0.06}, [3]float64{px, topY, halfD - 0.06}, 0.012, 0.012, 8, true, true)
		bs.castIron.AddCylinderBetween([3]float64{px, 0.16, halfD - 0.06}, [3]float64{px, topY, -halfD + 0.06}, 0.012, 0.012, 8, true, true)
	}

	// Bottom solid oak catch tray with stacked dry broadsheets.
	bs.oak.AddBox(-halfW+0.05, 0.14, -halfD+0.05, halfW-0.05, 0.18, halfD-0.05)
	prntAddPaperStack(bs, -0.34, 0.18, 0, 0.56, 0.42, 0.09, 5, true, rng)
	prntAddPaperStack(bs, 0.36, 0.18, 0.02, 0.52, 0.40, 0.07, 4, true, rng)

	// 5 tiers of slatted wooden drying trays holding freshly printed broadsheets.
	tiers := 5
	for t := range tiers {
		ty := 0.44 + float64(t)*0.27
		// Side oak runner rails.
		bs.oak.AddBox(-halfW+0.06, ty, -halfD+0.05, -halfW+0.11, ty+0.032, halfD-0.05)
		bs.oak.AddBox(halfW-0.11, ty, -halfD+0.05, halfW-0.06, ty+0.032, halfD-0.05)
		// 6 slatted oak bars per tray.
		for s := range 6 {
			sz := -halfD + 0.10 + float64(s)*((d-0.20)/5.0)
			bs.oak.AddBox(-halfW+0.08, ty+0.012, sz-0.018, halfW-0.08, ty+0.034, sz+0.018)
		}
		// 3 freshly printed cream cotton-rag broadsheets laid across each tier.
		for p := range 3 {
			px := -0.52 + float64(p)*0.52 + rng.RangeF(-0.03, 0.03)
			pz := rng.RangeF(-0.04, 0.04)
			ry := rng.RangeF(-0.06, 0.06)
			bs.paper.AddOrientedBox([3]float64{px, ty + 0.042, pz}, 0.42, 0.008, 0.62, 0, ry, 0)
			// Printed black ink text columns & crimson editorial header.
			bs.crimsonInk.AddOrientedBox([3]float64{px, ty + 0.047, pz - 0.22}, 0.34, 0.003, 0.06, 0, ry, 0)
			bs.blackInk.AddOrientedBox([3]float64{px - 0.08, ty + 0.047, pz + 0.05}, 0.14, 0.003, 0.38, 0, ry, 0)
			bs.blackInk.AddOrientedBox([3]float64{px + 0.09, ty + 0.047, pz + 0.05}, 0.14, 0.003, 0.38, 0, ry, 0)
		}
	}

	// Top tensioned steel wire line with hanging broadsheet proofs & brass clips.
	lineY := topY - 0.04
	bs.steel.AddCylinderBetween([3]float64{-halfW + 0.06, lineY, 0}, [3]float64{halfW - 0.06, lineY, 0}, 0.008, 0.008, 8, true, true)
	for i := range 3 {
		hx := -0.48 + float64(i)*0.48
		tilt := rng.RangeF(-0.08, 0.08)
		bs.brass.AddBox(hx-0.02, lineY-0.02, -0.015, hx+0.02, lineY+0.025, 0.015)
		bs.paper.AddOrientedBox([3]float64{hx, lineY - 0.16, 0}, 0.34, 0.28, 0.006, tilt, 0, 0)
	}

	// Warm clip-on brass & enamel inspection lamp at top center.
	prntAddEnamelLamp(bs,
		[3]float64{0, topY + 0.06, -halfD + 0.05},
		[3]float64{0, h - 0.04, 0.16},
		0.12,
	)
}

// -----------------------------------------------------------------------------
// Preset 6: Bookbinding Press (bookbind-press)
// -----------------------------------------------------------------------------

func prntBuildBookbindPress(bs *prntBuilderSet, w, d, h float64, rng *prntRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	benchY := 0.80
	legT := 0.075

	// Heavy oak bookbinder's bench resting flush on y = 0.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * (halfW - legT*0.7)
			lz := sz * (halfD - legT*0.7)
			bs.castIron.AddBox(lx-legT*0.56, 0, lz-legT*0.56, lx+legT*0.56, 0.06, lz+legT*0.56)
			bs.oak.AddBox(lx-legT*0.5, 0.06, lz-legT*0.5, lx+legT*0.5, benchY-0.05, lz+legT*0.5)
		}
	}
	// Lower shelf & thick oak tabletop.
	shelfY := 0.22
	bs.oak.AddBox(-halfW+0.06, shelfY, -halfD+0.06, halfW-0.06, shelfY+0.034, halfD-0.06)
	bs.oak.AddBox(-halfW, benchY-0.05, -halfD, halfW, benchY, halfD)

	// Cast-iron standing nipping bookbinding press centered on the left-center of the bench.
	px := -0.18
	// Lower cast-iron base platen.
	bs.castIron.AddBox(px-0.30, benchY, -0.24, px+0.30, benchY+0.065, 0.24)
	// Twin arched cast-iron yoke columns & crown bridge.
	archH := 0.54
	bs.castIron.AddBox(px-0.31, benchY+0.065, -0.055, px-0.23, benchY+archH-0.07, 0.055)
	bs.castIron.AddBox(px+0.23, benchY+0.065, -0.055, px+0.31, benchY+archH-0.07, 0.055)
	bs.castIron.AddBox(px-0.32, benchY+archH-0.09, -0.065, px+0.32, benchY+archH, 0.065)
	// Central threaded oiled-steel screw & brass boss nut.
	bs.brass.AddCylinder(px, benchY+archH, 0, 0.058, 0.052, 0.055, 12, true, true)
	bs.steel.AddCylinder(px, benchY+0.24, 0, 0.028, 0.028, archH+0.04, 14, true, true)
	// Upper movable iron platen pressing down on a stack of leather-bound volumes.
	bs.castIron.AddBox(px-0.24, benchY+0.22, -0.20, px+0.24, benchY+0.265, 0.20)
	// Heavy brushed-brass spoke-wheel / twin-ball flywheel handle at top of screw.
	wheelY := benchY + archH + 0.24
	prntAddSpokedWheel(&bs.brass, &bs.brass, [3]float64{px, wheelY, 0}, 0.20, 0.020, 4, 'y')
	bs.brass.AddSphere([3]float64{px - 0.22, wheelY, 0}, 0.042, 0.042, 0.042, 8, 10)
	bs.brass.AddSphere([3]float64{px + 0.22, wheelY, 0}, 0.042, 0.042, 0.042, 8, 10)

	// Stack of 3 leather-bound volumes clamped inside the press.
	for i := range 3 {
		by := benchY + 0.065 + 0.026 + float64(i)*0.050
		prntAddLeatherBook(bs, [3]float64{px, by, 0}, 0.34, 0.048, 0.26, rng.RangeF(-0.04, 0.04))
	}

	// Right side of bench: wooden bookbinder's sewing frame with linen signatures & glue pot.
	sx := 0.42
	bs.oak.AddBox(sx-0.22, benchY, -0.20, sx+0.22, benchY+0.028, 0.20)
	bs.oak.AddCylinder(sx-0.17, benchY+0.028, -0.14, 0.016, 0.016, 0.32, 10, true, true)
	bs.oak.AddCylinder(sx+0.17, benchY+0.028, -0.14, 0.016, 0.016, 0.32, 10, true, true)
	bs.oak.AddBox(sx-0.20, benchY+0.32, -0.16, sx+0.20, benchY+0.355, -0.12)
	// Linen sewing cords & folded paper signatures on the sewing bed.
	for i := range 3 {
		cx := sx - 0.09 + float64(i)*0.09
		bs.paper.AddCylinder(cx, benchY+0.028, -0.14, 0.004, 0.004, 0.29, 6, true, true)
	}
	prntAddPaperStack(bs, sx, benchY+0.028, 0.02, 0.28, 0.22, 0.065, 5, false, rng)
	// Brass glue/paste pot with crimson ribbon spool.
	prntAddInkTin(bs, sx+0.16, benchY, 0.24, 0.045, 0.085, true)

	// Lower shelf: row of standing finished leather-bound folio volumes & flat stacks.
	for i := range 7 {
		bx := -0.52 + float64(i)*0.068
		bh := rng.RangeF(0.26, 0.33)
		bs.leather.AddBox(bx, shelfY+0.034, -0.14, bx+0.054, shelfY+0.034+bh, 0.14)
		bs.paper.AddBox(bx+0.008, shelfY+0.042, -0.12, bx+0.046, shelfY+0.026+bh, 0.13)
		bs.brass.AddBox(bx+0.004, shelfY+0.034+bh*0.72, 0.138, bx+0.050, shelfY+0.034+bh*0.77, 0.144)
	}
	prntAddLeatherBook(bs, [3]float64{0.34, shelfY + 0.062, 0}, 0.34, 0.054, 0.26, 0.08)
	prntAddLeatherBook(bs, [3]float64{0.34, shelfY + 0.118, 0.01}, 0.32, 0.050, 0.24, -0.10)

	// Warm brass & enamel desk lamp mounted on the rear right corner of the bench.
	prntAddEnamelLamp(bs,
		[3]float64{halfW - 0.12, benchY, -halfD + 0.10},
		[3]float64{0.26, h - 0.10, -0.02},
		0.12,
	)
}

// -----------------------------------------------------------------------------
// Preset 7: Broadsheet Stack (broadsheet-stack)
// -----------------------------------------------------------------------------

func prntBuildBroadsheetStack(bs *prntBuilderSet, w, d, h float64, rng *prntRNG) {
	halfW := w * 0.5
	halfD := d * 0.5

	// Low aged-oak printer's skid / pallet resting flush on y = 0.
	skidH := 0.12
	for _, rz := range []float64{-halfD * 0.68, 0, halfD * 0.68} {
		bs.oak.AddBox(-halfW*0.92, 0, rz-0.055, halfW*0.92, skidH-0.032, rz+0.055)
	}
	for i := range 6 {
		sx := -halfW*0.90 + float64(i)*(w*0.90/5.0)
		bs.oak.AddBox(sx-0.095, skidH-0.032, -halfD*0.86, sx+0.095, skidH, halfD*0.86)
	}

	// Main tall stack of freshly printed cotton-rag broadsheets on left side of skid.
	prntAddPaperStack(bs, -0.34, skidH, 0.06, 0.58, 0.44, 0.46, 10, true, rng)
	// Twine / leather binding straps across the main bundle.
	bs.leather.AddBox(-0.36, skidH, -0.17, -0.32, skidH+0.47, 0.29)
	bs.leather.AddBox(-0.64, skidH+0.22, 0.04, -0.04, skidH+0.24, 0.08)

	// Secondary staggered stack of folded newspapers at front right.
	prntAddPaperStack(bs, 0.32, skidH, 0.22, 0.46, 0.36, 0.28, 7, true, rng)

	// Wooden crate pedestal at rear right holding bound leather editions, brass galley, and ink pots.
	crateH := 0.34
	bs.oak.AddBox(0.06, skidH, -0.46, 0.66, skidH+crateH, -0.04)
	bs.castIron.AddBox(0.05, skidH+0.02, -0.47, 0.67, skidH+0.06, -0.03)
	bs.castIron.AddBox(0.05, skidH+crateH-0.05, -0.47, 0.67, skidH+crateH-0.01, -0.03)

	// Angled wooden proof-reading easel on the rear-left corner displaying an open broadsheet.
	easelY := skidH + 0.46
	bs.oak.AddOrientedBox([3]float64{-0.34, easelY + 0.22, -0.18}, 0.50, 0.42, 0.028, -0.32, 0.14, 0)
	bs.paper.AddOrientedBox([3]float64{-0.33, easelY + 0.23, -0.16}, 0.44, 0.36, 0.010, -0.32, 0.14, 0)
	bs.crimsonInk.AddOrientedBox([3]float64{-0.33, easelY + 0.34, -0.19}, 0.36, 0.055, 0.012, -0.32, 0.14, 0)
	bs.blackInk.AddOrientedBox([3]float64{-0.33, easelY + 0.18, -0.14}, 0.34, 0.16, 0.012, -0.32, 0.14, 0)

	// Brass galley tray with lead type & stacked leather volumes on the crate top.
	topCrateY := skidH + crateH
	prntAddGalleyTray(bs, [3]float64{0.24, topCrateY + 0.005, -0.25}, 0.34, 0.26, 0, rng.RangeF(-0.14, 0.14), 0, rng)
	prntAddLeatherBook(bs, [3]float64{0.50, topCrateY + 0.030, -0.26}, 0.24, 0.056, 0.20, 0.12)
	prntAddLeatherBook(bs, [3]float64{0.50, topCrateY + 0.084, -0.25}, 0.22, 0.050, 0.18, -0.16)

	// Ink tins beside the crate.
	prntAddInkTin(bs, 0.08, skidH, 0.28, 0.055, 0.10, false)
	prntAddInkTin(bs, -0.02, skidH, 0.34, 0.048, 0.09, true)

	// Brass & enamel inspection lamp standing on the crate corner.
	prntAddEnamelLamp(bs,
		[3]float64{0.58, topCrateY, -0.40},
		[3]float64{0.22, h - 0.10, -0.12},
		0.11,
	)
}

// -----------------------------------------------------------------------------
// Preset 8: Vintage Printshop Assembled Studio Diorama (vintage-printshop)
// -----------------------------------------------------------------------------

func prntBuildVintagePrintshop(bs *prntBuilderSet, w, d, h float64, rng *prntRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	floorH := 0.14

	// 1. Aged-oak plank workshop floor platform resting flush on y = 0.
	bs.oak.AddBox(-halfW, 0, -halfD, halfW, floorH, halfD)
	// Cast-iron perimeter floor sill trim.
	bs.castIron.AddBox(-halfW-0.04, 0, -halfD-0.04, halfW+0.04, floorH+0.02, -halfD+0.02)
	bs.castIron.AddBox(-halfW-0.04, 0, halfD-0.02, halfW+0.04, floorH+0.02, halfD+0.04)
	bs.castIron.AddBox(-halfW-0.04, 0, -halfD, -halfW+0.02, floorH+0.02, halfD)
	bs.castIron.AddBox(halfW-0.02, 0, -halfD, halfW+0.04, floorH+0.02, halfD)

	// 2. Workshop back wall & left wainscot studio wall with timber columns & overhead rafters.
	wallH := h - 0.16
	bs.oak.AddBox(-halfW, floorH, -halfD, halfW, floorH+1.05, -halfD+0.20)
	bs.paper.AddBox(-halfW+0.04, floorH+1.05, -halfD+0.02, halfW-0.04, wallH, -halfD+0.18)
	bs.oak.AddBox(-halfW, floorH, -halfD, -halfW+0.20, floorH+1.05, halfD)
	bs.paper.AddBox(-halfW+0.02, floorH+1.05, -halfD+0.04, -halfW+0.18, wallH, halfD-0.04)

	// Structural timber posts & overhead ceiling cross-beams.
	for _, px := range []float64{-halfW + 0.16, -halfW * 0.34, halfW * 0.34, halfW - 0.16} {
		bs.oak.AddBox(px-0.11, floorH, -halfD+0.04, px+0.11, wallH, -halfD+0.28)
		bs.oak.AddBox(px-0.09, wallH-0.18, -halfD+0.10, px+0.09, wallH, halfD-0.10)
	}
	bs.oak.AddBox(-halfW, wallH-0.16, -halfD+0.04, halfW, wallH+0.06, -halfD+0.26)
	bs.oak.AddBox(-halfW, wallH-0.16, halfD-0.26, halfW, wallH+0.06, halfD-0.04)

	// Three hanging enamel studio pendant lamps suspended from the overhead timber beams.
	for _, lx := range []float64{-2.20, 0.25, 2.55} {
		prntAddPendantLamp(bs, lx, -0.35, wallH-0.16, wallH-0.78, 0.22)
	}

	// 3. Hero center-left: Letterpress Machine.
	var press prntBuilderSet
	prntBuildLetterpressMachine(&press, 2.35, 1.75, 2.05, rng)
	prntAppendSet(bs, &press, [3]float64{-1.10, floorH, 0.40}, 0, 0.08, 0, 1.0)

	// 4. Rear-left against the back wall: Type-Case Cabinet.
	var cabinet prntBuilderSet
	prntBuildTypeCabinet(&cabinet, 1.55, 0.78, 1.98, rng)
	prntAppendSet(bs, &cabinet, [3]float64{-2.75, floorH, -2.65}, 0, 0, 0, 1.0)

	// 5. Rear-center against the back wall: Ink Bench.
	var bench prntBuilderSet
	prntBuildInkBench(&bench, 1.95, 0.92, 1.58, rng)
	prntAppendSet(bs, &bench, [3]float64{0.10, floorH, -2.55}, 0, 0, 0, 1.0)

	// 6. Rear-right: Drying Rack angled slightly toward center.
	var rack prntBuilderSet
	prntBuildDryingRack(&rack, 1.85, 0.95, 2.18, rng)
	prntAppendSet(bs, &rack, [3]float64{3.10, floorH, -2.25}, 0, -0.26, 0, 1.0)

	// 7. Right-center foreground: Paper Guillotine.
	var guillotine prntBuilderSet
	prntBuildPaperGuillotine(&guillotine, 1.65, 1.38, 1.88, rng)
	prntAppendSet(bs, &guillotine, [3]float64{2.75, floorH, 0.75}, 0, -0.38, 0, 1.0)

	// 8. Left-wall side station: Bookbinding Press.
	var bookpress prntBuilderSet
	prntBuildBookbindPress(&bookpress, 1.50, 0.88, 1.68, rng)
	prntAppendSet(bs, &bookpress, [3]float64{-3.85, floorH, 0.65}, 0, math.Pi*0.5, 0, 1.0)

	// 9. Front-center delivery skid: Broadsheet Stack.
	var stack prntBuilderSet
	prntBuildBroadsheetStack(&stack, 1.55, 1.25, 1.18, rng)
	prntAppendSet(bs, &stack, [3]float64{0.55, floorH, 2.25}, 0, -0.18, 0, 1.0)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with vintage printshop lighting
// -----------------------------------------------------------------------------

// BuildPrintshopSceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated printshop prop GLB asset under style-matched studio lighting.
func BuildPrintshopSceneDoc(glbRelPath string, report PrintshopReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.6, radius*2.35)

	az := 0.54
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.15, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := prntLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := prntResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = prntResolveStyle(DefaultPrintshopStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.06)
	fogMaxOp := float32(0.32)

	modelID := "printshop_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    prntRoundF32(camX),
			Y:    prntRoundF32(camY),
			PosZ: prntRoundF32(camZ),
			RotX: prntRoundF32(camPitch),
			RotY: prntRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "printshop_key_light",
			Name: "Printshop Key Light",
			X:    prntRoundF32(cx - dist*0.58),
			Y:    prntRoundF32(cy + dist*1.08),
			PosZ: prntRoundF32(cz + dist*0.58),
			RotX: -0.62,
			RotY: -0.60,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "studio_window_fill",
			Name: "Studio Window Fill Light",
			X:    prntRoundF32(cx + spanX*0.72),
			Y:    prntRoundF32(max(1.9, spanY*0.85)),
			PosZ: prntRoundF32(cz - spanZ*0.54),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     prntRoundF32(max(14.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Printshop " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Printshop - " + report.Type,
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
				Color:         pal.fogColor,
				Density:       pal.fogDensity,
				MaxOpacity:    &fogMaxOp,
				HeightEnabled: true,
				HeightBase:    0,
				HeightFalloff: 0.14,
				HeightDensity: pal.fogDensity,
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

// BuildPrintshopSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated printshop asset.
func BuildPrintshopSceneYAML(glbRelPath string, report PrintshopReport) ([]byte, error) {
	doc := BuildPrintshopSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate printshop scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode printshop scene: %w", err)
	}
	return raw, nil
}

func prntLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(prntClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func prntRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
