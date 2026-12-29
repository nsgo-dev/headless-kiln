package scenebiome

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural castle throne room and banquet hall presets for BuildCastle.
const (
	CastleTypeRoyalThrone    = "royal-throne"
	CastleTypeBanquetTable   = "banquet-table"
	CastleTypeHeraldicBanner = "heraldic-banner"
	CastleTypeIronChandelier = "iron-chandelier"
	CastleTypeArmorStand     = "armor-stand"
	CastleTypeGreatHearth    = "great-hearth"
	CastleTypeWarTable       = "war-table"
	CastleTypeThroneHall     = "throne-hall"
)

// Supported castle material palettes for BuildCastle.
const (
	CastleStyleRoyalCrimson = "royal-crimson"
	CastleStyleObsidianDark = "obsidian-dark"
	CastleStyleGoldenSun    = "golden-sun"
	CastleStyleFrostCitadel = "frost-citadel"
)

// Defaults for procedural castle interior generation.
const (
	DefaultCastleType  = CastleTypeRoyalThrone
	DefaultCastleStyle = CastleStyleRoyalCrimson
	DefaultCastleSeed  = int64(1)
)

// CastleTypes returns all 8 supported castle interior presets in canonical order.
func CastleTypes() []string {
	return []string{
		CastleTypeRoyalThrone,
		CastleTypeBanquetTable,
		CastleTypeHeraldicBanner,
		CastleTypeIronChandelier,
		CastleTypeArmorStand,
		CastleTypeGreatHearth,
		CastleTypeWarTable,
		CastleTypeThroneHall,
	}
}

// CastleStyles returns all 4 supported castle material styles in canonical order.
func CastleStyles() []string {
	return []string{
		CastleStyleRoyalCrimson,
		CastleStyleObsidianDark,
		CastleStyleGoldenSun,
		CastleStyleFrostCitadel,
	}
}

// CastleOptions configures procedural castle throne room and banquet hall asset generation.
// Generated assets rest flush on y = 0 with deterministic geometry, outward unit normals,
// UVs, tangents, and multi-material PBR slots.
type CastleOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// CastleReport summarizes a generated procedural castle interior asset.
type CastleReport struct {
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

type cstlMatDef struct {
	Color     math3d.Vec4 `json:"-" yaml:"-" xml:"-"`
	Roughness float32     `json:"-" yaml:"-" xml:"-"`
	Metallic  float32     `json:"-" yaml:"-" xml:"-"`
	Emissive  math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
}

type cstlPalette struct {
	dressedStone cstlMatDef
	darkOak      cstlMatDef
	velvetFabric cstlMatDef
	brushedSteel cstlMatDef
	gildedGold   cstlMatDef
	wroughtIron  cstlMatDef
	emberGlow    cstlMatDef
	parchmentWax cstlMatDef
}

type cstlResolvedOpts struct {
	preset  string
	style   string
	width   float64
	depth   float64
	height  float64
	seed    int64
	palette cstlPalette
}

func cstlDefaultDims(preset string) (w, d, h float64, ok bool) {
	switch preset {
	case CastleTypeRoyalThrone:
		return 3.2, 3.6, 3.4, true
	case CastleTypeBanquetTable:
		return 4.4, 2.2, 1.45, true
	case CastleTypeHeraldicBanner:
		return 1.35, 0.72, 3.8, true
	case CastleTypeIronChandelier:
		return 2.4, 2.4, 2.6, true
	case CastleTypeArmorStand:
		return 1.15, 0.95, 2.15, true
	case CastleTypeGreatHearth:
		return 3.8, 1.55, 3.6, true
	case CastleTypeWarTable:
		return 2.8, 1.9, 1.25, true
	case CastleTypeThroneHall:
		return 11.0, 13.0, 5.6, true
	default:
		return 0, 0, 0, false
	}
}

func cstlPaletteForStyle(style string) (cstlPalette, bool) {
	switch style {
	case CastleStyleRoyalCrimson:
		return cstlPalette{
			dressedStone: cstlMatDef{Color: math3d.Vec4{X: 0.44, Y: 0.42, Z: 0.40, W: 1}, Roughness: 0.80, Metallic: 0.03},
			darkOak:      cstlMatDef{Color: math3d.Vec4{X: 0.24, Y: 0.15, Z: 0.09, W: 1}, Roughness: 0.66, Metallic: 0.04},
			velvetFabric: cstlMatDef{Color: math3d.Vec4{X: 0.56, Y: 0.07, Z: 0.10, W: 1}, Roughness: 0.86, Metallic: 0.02},
			brushedSteel: cstlMatDef{Color: math3d.Vec4{X: 0.74, Y: 0.76, Z: 0.80, W: 1}, Roughness: 0.28, Metallic: 0.90},
			gildedGold:   cstlMatDef{Color: math3d.Vec4{X: 0.88, Y: 0.68, Z: 0.22, W: 1}, Roughness: 0.22, Metallic: 0.94},
			wroughtIron:  cstlMatDef{Color: math3d.Vec4{X: 0.16, Y: 0.16, Z: 0.18, W: 1}, Roughness: 0.52, Metallic: 0.84},
			emberGlow:    cstlMatDef{Color: math3d.Vec4{X: 1.00, Y: 0.66, Z: 0.20, W: 1}, Roughness: 0.35, Metallic: 0.0, Emissive: math3d.Vec3{X: 3.8, Y: 1.85, Z: 0.35}},
			parchmentWax: cstlMatDef{Color: math3d.Vec4{X: 0.86, Y: 0.80, Z: 0.65, W: 1}, Roughness: 0.72, Metallic: 0.01},
		}, true
	case CastleStyleObsidianDark:
		return cstlPalette{
			dressedStone: cstlMatDef{Color: math3d.Vec4{X: 0.14, Y: 0.14, Z: 0.17, W: 1}, Roughness: 0.56, Metallic: 0.12},
			darkOak:      cstlMatDef{Color: math3d.Vec4{X: 0.12, Y: 0.09, Z: 0.08, W: 1}, Roughness: 0.62, Metallic: 0.06},
			velvetFabric: cstlMatDef{Color: math3d.Vec4{X: 0.28, Y: 0.06, Z: 0.24, W: 1}, Roughness: 0.84, Metallic: 0.04},
			brushedSteel: cstlMatDef{Color: math3d.Vec4{X: 0.42, Y: 0.44, Z: 0.50, W: 1}, Roughness: 0.32, Metallic: 0.92},
			gildedGold:   cstlMatDef{Color: math3d.Vec4{X: 0.76, Y: 0.50, Z: 0.22, W: 1}, Roughness: 0.26, Metallic: 0.92},
			wroughtIron:  cstlMatDef{Color: math3d.Vec4{X: 0.09, Y: 0.09, Z: 0.11, W: 1}, Roughness: 0.44, Metallic: 0.88},
			emberGlow:    cstlMatDef{Color: math3d.Vec4{X: 1.00, Y: 0.40, Z: 0.14, W: 1}, Roughness: 0.32, Metallic: 0.0, Emissive: math3d.Vec3{X: 4.2, Y: 1.15, Z: 0.25}},
			parchmentWax: cstlMatDef{Color: math3d.Vec4{X: 0.70, Y: 0.65, Z: 0.56, W: 1}, Roughness: 0.76, Metallic: 0.01},
		}, true
	case CastleStyleGoldenSun:
		return cstlPalette{
			dressedStone: cstlMatDef{Color: math3d.Vec4{X: 0.78, Y: 0.72, Z: 0.60, W: 1}, Roughness: 0.68, Metallic: 0.03},
			darkOak:      cstlMatDef{Color: math3d.Vec4{X: 0.38, Y: 0.24, Z: 0.13, W: 1}, Roughness: 0.58, Metallic: 0.04},
			velvetFabric: cstlMatDef{Color: math3d.Vec4{X: 0.72, Y: 0.48, Z: 0.10, W: 1}, Roughness: 0.80, Metallic: 0.06},
			brushedSteel: cstlMatDef{Color: math3d.Vec4{X: 0.84, Y: 0.82, Z: 0.76, W: 1}, Roughness: 0.24, Metallic: 0.92},
			gildedGold:   cstlMatDef{Color: math3d.Vec4{X: 0.96, Y: 0.78, Z: 0.28, W: 1}, Roughness: 0.18, Metallic: 0.96},
			wroughtIron:  cstlMatDef{Color: math3d.Vec4{X: 0.26, Y: 0.22, Z: 0.18, W: 1}, Roughness: 0.48, Metallic: 0.84},
			emberGlow:    cstlMatDef{Color: math3d.Vec4{X: 1.00, Y: 0.82, Z: 0.34, W: 1}, Roughness: 0.30, Metallic: 0.0, Emissive: math3d.Vec3{X: 3.9, Y: 2.45, Z: 0.60}},
			parchmentWax: cstlMatDef{Color: math3d.Vec4{X: 0.92, Y: 0.87, Z: 0.73, W: 1}, Roughness: 0.68, Metallic: 0.01},
		}, true
	case CastleStyleFrostCitadel:
		return cstlPalette{
			dressedStone: cstlMatDef{Color: math3d.Vec4{X: 0.58, Y: 0.66, Z: 0.74, W: 1}, Roughness: 0.54, Metallic: 0.08},
			darkOak:      cstlMatDef{Color: math3d.Vec4{X: 0.22, Y: 0.23, Z: 0.27, W: 1}, Roughness: 0.66, Metallic: 0.05},
			velvetFabric: cstlMatDef{Color: math3d.Vec4{X: 0.10, Y: 0.24, Z: 0.54, W: 1}, Roughness: 0.82, Metallic: 0.03},
			brushedSteel: cstlMatDef{Color: math3d.Vec4{X: 0.80, Y: 0.86, Z: 0.92, W: 1}, Roughness: 0.22, Metallic: 0.94},
			gildedGold:   cstlMatDef{Color: math3d.Vec4{X: 0.78, Y: 0.82, Z: 0.88, W: 1}, Roughness: 0.20, Metallic: 0.95},
			wroughtIron:  cstlMatDef{Color: math3d.Vec4{X: 0.18, Y: 0.22, Z: 0.28, W: 1}, Roughness: 0.46, Metallic: 0.86},
			emberGlow:    cstlMatDef{Color: math3d.Vec4{X: 0.42, Y: 0.86, Z: 1.00, W: 1}, Roughness: 0.28, Metallic: 0.0, Emissive: math3d.Vec3{X: 0.95, Y: 2.75, Z: 4.10}},
			parchmentWax: cstlMatDef{Color: math3d.Vec4{X: 0.82, Y: 0.86, Z: 0.90, W: 1}, Roughness: 0.66, Metallic: 0.02},
		}, true
	default:
		return cstlPalette{}, false
	}
}

func cstlResolveOptions(opts CastleOptions) (cstlResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultCastleType
	}
	defW, defD, defH, ok := cstlDefaultDims(preset)
	if !ok {
		return cstlResolvedOpts{}, fmt.Errorf("unknown castle type %q (want one of: %s)", opts.Type, strings.Join(CastleTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultCastleStyle
	}
	pal, ok := cstlPaletteForStyle(style)
	if !ok {
		return cstlResolvedOpts{}, fmt.Errorf("unknown castle style %q (want one of: %s)", opts.Style, strings.Join(CastleStyles(), ", "))
	}

	checkDim := func(name string, v, def float64) (float64, error) {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, fmt.Errorf("castle %s must be finite, got %v", name, v)
		}
		if v < 0 {
			return 0, fmt.Errorf("castle %s must be positive, got %v", name, v)
		}
		if v == 0 {
			return def, nil
		}
		return v, nil
	}

	w, err := checkDim("width", opts.Width, defW)
	if err != nil {
		return cstlResolvedOpts{}, err
	}
	d, err := checkDim("depth", opts.Depth, defD)
	if err != nil {
		return cstlResolvedOpts{}, err
	}
	h, err := checkDim("height", opts.Height, defH)
	if err != nil {
		return cstlResolvedOpts{}, err
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultCastleSeed
	}

	return cstlResolvedOpts{
		preset:  preset,
		style:   style,
		width:   w,
		depth:   d,
		height:  h,
		seed:    seed,
		palette: pal,
	}, nil
}

// ============================================================================
// Deterministic RNG & Mesh Builder Helpers
// ============================================================================

type cstlRNG struct {
	state uint64
}

func cstlNewRNG(seed int64) *cstlRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x243f6a8885a308d3
	}
	return &cstlRNG{state: s}
}

func (r *cstlRNG) NextU64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *cstlRNG) Float64() float64 {
	return float64(r.NextU64()>>11) / float64(1<<53)
}

func (r *cstlRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Float64()
}

type cstlMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type cstlBuilders struct {
	dressedStone cstlMeshBuilder
	darkOak      cstlMeshBuilder
	velvetFabric cstlMeshBuilder
	brushedSteel cstlMeshBuilder
	gildedGold   cstlMeshBuilder
	wroughtIron  cstlMeshBuilder
	emberGlow    cstlMeshBuilder
	parchmentWax cstlMeshBuilder
}

func cstlAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func cstlSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func cstlScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func cstlCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func cstlNormalize3(a [3]float64) [3]float64 {
	l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
	if l <= 1e-12 || math.IsNaN(l) {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func cstlTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *cstlMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *cstlMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := cstlNormalize3(n)
	i0 := b.AddVertex(p0, nn, cstlTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, cstlTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, cstlTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *cstlMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := cstlNormalize3(n)
	i0 := b.AddVertex(p0, nn, cstlTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, cstlTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, cstlTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, cstlTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

func (b *cstlMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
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

func (b *cstlMeshBuilder) AddRotatedBoxY(cx, cz, sx, sz, y0, y1, yawRad float64) {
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

func (b *cstlMeshBuilder) AddTaperedBox(cx, cz, y0, y1, sx0, sz0, sx1, sz1 float64) {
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
	b.AddQuad(b01, b11, t11, t01, cstlCross3(cstlSub3(b11, b01), cstlSub3(t01, b01)))
	b.AddQuad(b10, b00, t00, t10, cstlCross3(cstlSub3(b00, b10), cstlSub3(t10, b10)))
	b.AddQuad(b11, b10, t10, t11, cstlCross3(cstlSub3(b10, b11), cstlSub3(t11, b11)))
	b.AddQuad(b00, b01, t01, t00, cstlCross3(cstlSub3(b01, b00), cstlSub3(t00, b00)))
}

func (b *cstlMeshBuilder) AddCylinderY(cx, cz, y0, y1, rBot, rTop float64, segs int) {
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

func (b *cstlMeshBuilder) AddFrustum(p0, p1 [3]float64, r0, r1 float64, segs int) {
	if (r0 <= 1e-7 && r1 <= 1e-7) || segs < 3 {
		return
	}
	axis := cstlSub3(p1, p0)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length <= 1e-7 {
		return
	}
	dir := cstlScale3(axis, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := cstlNormalize3(cstlCross3(up, dir))
	v := cstlNormalize3(cstlCross3(dir, u))

	dr := r0 - r1
	slopeLen := math.Hypot(length, dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)

		dir0 := cstlAdd3(cstlScale3(u, math.Cos(a0)), cstlScale3(v, math.Sin(a0)))
		dir1 := cstlAdd3(cstlScale3(u, math.Cos(a1)), cstlScale3(v, math.Sin(a1)))
		dirM := cstlAdd3(cstlScale3(u, math.Cos(am)), cstlScale3(v, math.Sin(am)))

		q0 := cstlAdd3(p0, cstlScale3(dir0, r0))
		q1 := cstlAdd3(p0, cstlScale3(dir1, r0))
		t0 := cstlAdd3(p1, cstlScale3(dir0, r1))
		t1 := cstlAdd3(p1, cstlScale3(dir1, r1))

		nSide := cstlNormalize3(cstlAdd3(cstlScale3(dirM, nRadial), cstlScale3(dir, nAxial)))
		if r1 <= 1e-6 {
			b.AddTri(q0, q1, p1, nSide)
		} else if r0 <= 1e-6 {
			b.AddTri(p0, t1, t0, nSide)
		} else {
			b.AddQuad(q0, q1, t1, t0, nSide)
		}
		if r0 > 1e-6 {
			b.AddTri(p0, q1, q0, cstlScale3(dir, -1))
		}
		if r1 > 1e-6 {
			b.AddTri(p1, t0, t1, dir)
		}
	}
}

func (b *cstlMeshBuilder) AddStrut(p0, p1 [3]float64, r float64, segs int) {
	b.AddFrustum(p0, p1, r, r, segs)
}

func (b *cstlMeshBuilder) AddEllipsoid(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 || rings < 3 || segs < 4 {
		return
	}
	pt := func(phi, theta float64) [3]float64 {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		return [3]float64{cx + rx*sp*ct, cy + ry*cp, cz + rz*sp*st}
	}
	for r := range rings {
		phi0 := math.Pi * float64(r) / float64(rings)
		phi1 := math.Pi * float64(r+1) / float64(rings)
		for s := range segs {
			th0 := 2.0 * math.Pi * float64(s) / float64(segs)
			th1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			p00 := pt(phi0, th0)
			p01 := pt(phi0, th1)
			p10 := pt(phi1, th0)
			p11 := pt(phi1, th1)
			if r == 0 {
				n := cstlCross3(cstlSub3(p11, p00), cstlSub3(p10, p00))
				b.AddTri(p00, p11, p10, n)
			} else if r == rings-1 {
				n := cstlCross3(cstlSub3(p01, p00), cstlSub3(p10, p00))
				b.AddTri(p00, p01, p10, n)
			} else {
				n := cstlCross3(cstlSub3(p01, p00), cstlSub3(p10, p00))
				b.AddQuad(p00, p01, p11, p10, n)
			}
		}
	}
}

func (b *cstlMeshBuilder) addRingBandY(cx, cz, y0, y1, rInner, rOuter float64, segs int) {
	if y1 <= y0+1e-7 || rOuter <= rInner+1e-7 || segs < 6 {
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

		// Outer face
		b.AddQuad(ob1, ob0, ot0, ot1, [3]float64{cm, 0, sm})
		// Inner face
		b.AddQuad(ib0, ib1, it1, it0, [3]float64{-cm, 0, -sm})
		// Top face
		b.AddQuad(it0, it1, ot1, ot0, [3]float64{0, 1, 0})
		// Bottom face
		b.AddQuad(ob0, ob1, ib1, ib0, [3]float64{0, -1, 0})
	}
}

func cstlMergeMesh(dst, src *cstlMeshBuilder, ox, oy, oz, yaw float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	base := uint32(len(dst.Pos))
	c, s := float32(math.Cos(yaw)), float32(math.Sin(yaw))
	fx, fy, fz := float32(ox), float32(oy), float32(oz)

	for i := range src.Pos {
		p := src.Pos[i]
		n := src.Nrm[i]
		dst.Pos = append(dst.Pos, math3d.Vec3{
			X: fx + p.X*c + p.Z*s,
			Y: fy + p.Y,
			Z: fz - p.X*s + p.Z*c,
		})
		dst.Nrm = append(dst.Nrm, math3d.Vec3{
			X: n.X*c + n.Z*s,
			Y: n.Y,
			Z: -n.X*s + n.Z*c,
		})
		dst.Uv = append(dst.Uv, src.Uv[i])
	}
	for _, id := range src.Idx {
		dst.Idx = append(dst.Idx, base+id)
	}
}

func cstlMergeBuilders(dst, src *cstlBuilders, ox, oy, oz, yaw float64) {
	cstlMergeMesh(&dst.dressedStone, &src.dressedStone, ox, oy, oz, yaw)
	cstlMergeMesh(&dst.darkOak, &src.darkOak, ox, oy, oz, yaw)
	cstlMergeMesh(&dst.velvetFabric, &src.velvetFabric, ox, oy, oz, yaw)
	cstlMergeMesh(&dst.brushedSteel, &src.brushedSteel, ox, oy, oz, yaw)
	cstlMergeMesh(&dst.gildedGold, &src.gildedGold, ox, oy, oz, yaw)
	cstlMergeMesh(&dst.wroughtIron, &src.wroughtIron, ox, oy, oz, yaw)
	cstlMergeMesh(&dst.emberGlow, &src.emberGlow, ox, oy, oz, yaw)
	cstlMergeMesh(&dst.parchmentWax, &src.parchmentWax, ox, oy, oz, yaw)
}

// ============================================================================
// Shared Castle Sub-Prop Helpers
// ============================================================================

func cstlAddCandle(cb *cstlBuilders, cx, y, cz, radius, height float64) {
	cb.parchmentWax.AddCylinderY(cx, cz, y, y+height, radius, radius*0.92, 10)
	cb.wroughtIron.AddCylinderY(cx, cz, y+height, y+height+0.015, radius*0.14, radius*0.08, 6)
	flameH := max(0.045, radius*2.8)
	cb.emberGlow.AddEllipsoid(cx, y+height+0.01+flameH*0.5, cz, radius*0.58, flameH*0.62, radius*0.58, 5, 8)
}

func cstlAddGoblet(cb *cstlBuilders, cx, y, cz, scale float64) {
	cb.gildedGold.AddCylinderY(cx, cz, y, y+0.016*scale, 0.042*scale, 0.022*scale, 10)
	cb.gildedGold.AddCylinderY(cx, cz, y+0.016*scale, y+0.085*scale, 0.012*scale, 0.011*scale, 8)
	cb.gildedGold.AddEllipsoid(cx, y+0.052*scale, cz, 0.020*scale, 0.012*scale, 0.020*scale, 4, 8)
	cb.gildedGold.AddCylinderY(cx, cz, y+0.085*scale, y+0.165*scale, 0.022*scale, 0.048*scale, 12)
	cb.gildedGold.addRingBandY(cx, cz, y+0.162*scale, y+0.172*scale, 0.040*scale, 0.050*scale, 12)
}

func cstlAddTableCandelabra(cb *cstlBuilders, cx, y, cz, scale float64, rng *cstlRNG) {
	cb.gildedGold.AddCylinderY(cx, cz, y, y+0.025*scale, 0.095*scale, 0.055*scale, 12)
	cb.gildedGold.AddCylinderY(cx, cz, y+0.025*scale, y+0.26*scale, 0.022*scale, 0.016*scale, 10)
	cb.gildedGold.AddEllipsoid(cx, y+0.14*scale, cz, 0.032*scale, 0.020*scale, 0.032*scale, 4, 8)

	// Center candle cup & candle.
	cb.gildedGold.AddCylinderY(cx, cz, y+0.25*scale, y+0.285*scale, 0.018*scale, 0.044*scale, 10)
	cstlAddCandle(cb, cx, y+0.285*scale, cz, 0.018*scale, (0.14+rng.RangeF(-0.02, 0.02))*scale)

	// Two curved branching arms.
	armSpan := 0.14 * scale
	for _, s := range []float64{-1, 1} {
		cb.gildedGold.AddStrut([3]float64{cx, y + 0.17*scale, cz}, [3]float64{cx + s*armSpan*0.65, y + 0.19*scale, cz}, 0.010*scale, 6)
		cb.gildedGold.AddStrut([3]float64{cx + s*armSpan*0.65, y + 0.19*scale, cz}, [3]float64{cx + s*armSpan, y + 0.24*scale, cz}, 0.010*scale, 6)
		cb.gildedGold.AddCylinderY(cx+s*armSpan, cz, y+0.23*scale, y+0.265*scale, 0.016*scale, 0.038*scale, 10)
		cstlAddCandle(cb, cx+s*armSpan, y+0.265*scale, cz, 0.016*scale, (0.11+rng.RangeF(-0.02, 0.02))*scale)
	}
}

func cstlAddFloorCandelabra(cb *cstlBuilders, cx, y, cz, height float64, rng *cstlRNG) {
	// Tripod wrought-iron base.
	for i := range 3 {
		ang := float64(i)*2.0*math.Pi/3.0 + 0.3
		fx := cx + math.Cos(ang)*0.22
		fz := cz + math.Sin(ang)*0.22
		cb.wroughtIron.AddStrut([3]float64{fx, y + 0.02, fz}, [3]float64{cx, y + 0.24, cz}, 0.022, 8)
		cb.wroughtIron.AddCylinderY(fx, fz, y, y+0.03, 0.032, 0.024, 8)
	}
	// Central forged stem.
	stemTop := y + height*0.80
	cb.wroughtIron.AddCylinderY(cx, cz, y+0.12, stemTop, 0.028, 0.020, 10)
	cb.gildedGold.AddEllipsoid(cx, y+height*0.46, cz, 0.044, 0.030, 0.044, 5, 8)
	// Crown pan & three candles.
	cb.wroughtIron.AddCylinderY(cx, cz, stemTop-0.02, stemTop+0.03, 0.04, 0.16, 12)
	cb.gildedGold.addRingBandY(cx, cz, stemTop+0.02, stemTop+0.04, 0.145, 0.165, 12)
	cstlAddCandle(cb, cx, stemTop+0.03, cz, 0.026, height*0.15)
	for i := range 3 {
		ang := float64(i) * 2.0 * math.Pi / 3.0
		px := cx + math.Cos(ang)*0.095
		pz := cz + math.Sin(ang)*0.095
		cstlAddCandle(cb, px, stemTop+0.03, pz, 0.020, height*(0.11+rng.RangeF(-0.015, 0.015)))
	}
}

// ============================================================================
// Preset 1: royal-throne
// ============================================================================

func cstlBuildRoyalThrone(cb *cstlBuilders, w, d, h float64, rng *cstlRNG) {
	hw, hd := w*0.5, d*0.5
	stepCount := 3
	daisH := min(h*0.22, 0.66)
	stepH := daisH / float64(stepCount)

	// Stepped ashlar stone dais with front stair overhang.
	for i := range stepCount {
		y0 := float64(i) * stepH
		y1 := y0 + stepH
		insetX := float64(i) * min(0.24, w*0.075)
		insetFront := float64(i) * min(0.36, d*0.11)
		insetBack := float64(i) * min(0.10, d*0.03)
		cb.dressedStone.AddBox(-hw+insetX, hw-insetX, y0, y1, -hd+insetBack, hd-insetFront)
		// Subtle projecting nosing lip on each step.
		cb.dressedStone.AddBox(-hw+insetX-0.02, hw-insetX+0.02, y1-0.035, y1, -hd+insetBack-0.02, hd-insetFront+0.025)
	}

	// Plush velvet royal carpet runner cascading down the dais steps.
	carpetW := min(w*0.42, 1.35)
	trimW := 0.055
	for i := range stepCount {
		yTop := float64(i+1) * stepH
		zFront := hd - float64(i)*min(0.36, d*0.11) + 0.028
		zBack := -hd + float64(i)*min(0.10, d*0.03) + 0.14
		// Horizontal tread carpet.
		cb.velvetFabric.AddBox(-carpetW*0.5, carpetW*0.5, yTop, yTop+0.018, zBack, zFront)
		cb.gildedGold.AddBox(-carpetW*0.5-trimW, -carpetW*0.5, yTop, yTop+0.020, zBack, zFront)
		cb.gildedGold.AddBox(carpetW*0.5, carpetW*0.5+trimW, yTop, yTop+0.020, zBack, zFront)
		// Vertical riser carpet drop.
		yPrev := float64(i) * stepH
		cb.velvetFabric.AddBox(-carpetW*0.5, carpetW*0.5, yPrev, yTop+0.018, zFront-0.020, zFront+0.012)
		cb.gildedGold.AddBox(-carpetW*0.5-trimW, -carpetW*0.5, yPrev, yTop+0.020, zFront-0.020, zFront+0.014)
		cb.gildedGold.AddBox(carpetW*0.5, carpetW*0.5+trimW, yPrev, yTop+0.020, zFront-0.020, zFront+0.014)
	}
	// Floor extension apron in front of the lowest step.
	cb.velvetFabric.AddBox(-carpetW*0.5, carpetW*0.5, 0, 0.016, hd+0.01, hd+0.34)
	cb.gildedGold.AddBox(-carpetW*0.5-trimW, -carpetW*0.5, 0, 0.018, hd+0.01, hd+0.34)
	cb.gildedGold.AddBox(carpetW*0.5, carpetW*0.5+trimW, 0, 0.018, hd+0.01, hd+0.34)

	// Ornate high-backed gilded throne on the top platform.
	throneZ := -hd*0.22 + rng.RangeF(-0.02, 0.02)
	throneW := min(w*0.38, 1.18)
	throneD := min(d*0.30, 0.96)
	seatY := daisH + 0.56
	armY := seatY + 0.34
	backTopY := h - 0.32

	// Carved dark oak throne pedestal box & corner lion-paw gilded feet.
	cb.darkOak.AddBox(-throneW*0.5, throneW*0.5, daisH+0.06, seatY, throneZ-throneD*0.5, throneZ+throneD*0.46)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := sx * (throneW*0.5 - 0.06)
			fz := throneZ + sz*(throneD*0.45-0.06)
			cb.gildedGold.AddTaperedBox(fx, fz, daisH, daisH+0.10, 0.14, 0.14, 0.10, 0.10)
		}
	}
	// Gilded front apron molding.
	cb.gildedGold.AddBox(-throneW*0.46, throneW*0.46, daisH+0.14, seatY-0.06, throneZ+throneD*0.45, throneZ+throneD*0.49)

	// Plush velvet seat cushion.
	cb.velvetFabric.AddTaperedBox(0, throneZ+0.02, seatY, seatY+0.12, throneW*0.84, throneD*0.82, throneW*0.78, throneD*0.76)

	// Carved armrests with gilded front scroll finials.
	for _, sx := range []float64{-1, 1} {
		ax := sx * (throneW*0.5 - 0.08)
		cb.darkOak.AddBox(ax-0.08, ax+0.08, seatY, armY, throneZ-throneD*0.46, throneZ+throneD*0.44)
		cb.gildedGold.AddBox(ax-0.095, ax+0.095, armY-0.03, armY+0.04, throneZ-throneD*0.44, throneZ+throneD*0.48)
		cb.gildedGold.AddEllipsoid(ax, armY+0.02, throneZ+throneD*0.50, 0.075, 0.075, 0.075, 6, 10)
		// Front armrest support baluster.
		cb.gildedGold.AddCylinderY(ax, throneZ+throneD*0.38, seatY, armY-0.02, 0.048, 0.042, 10)
	}

	// Tall Gothic backrest frame, velvet upholstery panel, flanking spires, and gilded royal crest.
	backZ := throneZ - throneD*0.42
	cb.darkOak.AddBox(-throneW*0.52, throneW*0.52, daisH, backTopY, backZ-0.11, backZ+0.04)
	cb.velvetFabric.AddBox(-throneW*0.38, throneW*0.38, seatY+0.08, backTopY-0.14, backZ+0.03, backZ+0.09)
	cb.gildedGold.AddBox(-throneW*0.42, -throneW*0.38, seatY+0.08, backTopY-0.12, backZ+0.03, backZ+0.10)
	cb.gildedGold.AddBox(throneW*0.38, throneW*0.42, seatY+0.08, backTopY-0.12, backZ+0.03, backZ+0.10)
	cb.gildedGold.AddBox(-throneW*0.42, throneW*0.42, backTopY-0.16, backTopY-0.10, backZ+0.03, backZ+0.10)

	// Flanking pinnacle spires with gilded finials.
	for _, sx := range []float64{-1, 1} {
		px := sx * (throneW * 0.52)
		cb.darkOak.AddBox(px-0.07, px+0.07, daisH, backTopY+0.10, backZ-0.12, backZ+0.07)
		cb.gildedGold.AddCylinderY(px, backZ-0.02, backTopY+0.10, backTopY+0.34, 0.068, 0.008, 8)
		cb.gildedGold.AddEllipsoid(px, backTopY+0.12, backZ-0.02, 0.072, 0.055, 0.072, 5, 8)
	}

	// Crown / sunburst royal crest atop the backrest reaching full height h.
	cb.gildedGold.AddTaperedBox(0, backZ-0.02, backTopY-0.04, backTopY+0.14, throneW*0.86, 0.16, throneW*0.54, 0.14)
	cb.gildedGold.AddCylinderY(0, backZ-0.02, backTopY+0.12, h, 0.09, 0.012, 8)
	for _, sx := range []float64{-1, 1} {
		cb.gildedGold.AddFrustum(
			[3]float64{sx * throneW * 0.18, backTopY + 0.10, backZ - 0.02},
			[3]float64{sx * throneW * 0.28, h - 0.08, backZ - 0.02},
			0.05, 0.012, 8,
		)
	}
	// Central embossed crest emblem on the velvet backrest.
	crestY := seatY + (backTopY-seatY)*0.62
	cb.gildedGold.AddEllipsoid(0, crestY, backZ+0.095, throneW*0.16, throneW*0.20, 0.035, 6, 10)

	// Flanking wrought-iron standing candelabras on the top dais corners.
	for _, sx := range []float64{-1, 1} {
		cx := sx * (hw - min(0.62, w*0.20))
		cz := throneZ + 0.18
		cstlAddFloorCandelabra(cb, cx, daisH, cz, min(1.55, h*0.48), rng)
	}
}

// ============================================================================
// Preset 2: banquet-table
// ============================================================================

func cstlBuildBanquetTable(cb *cstlBuilders, w, d, h float64, rng *cstlRNG) {
	hw := w * 0.5
	tableD := min(d*0.52, 1.18)
	htd := tableD * 0.5
	tableY := min(h*0.58, 0.84)
	if tableY < 0.68 {
		tableY = 0.68
	}
	slabT := 0.085

	// Heavy oak plank tabletop with subtle seam gaps.
	plankN := 4
	pD := tableD / float64(plankN)
	for i := range plankN {
		z0 := -htd + float64(i)*pD + 0.004
		z1 := -htd + float64(i+1)*pD - 0.004
		cb.darkOak.AddBox(-hw, hw, tableY-slabT, tableY, z0, z1)
	}
	// Wrought-iron corner reinforcement straps.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cb.wroughtIron.AddBox(sx*hw-0.08, sx*hw+0.01, tableY-slabT-0.01, tableY+0.008, sz*htd-0.08, sz*htd+0.01)
		}
	}

	// Heavy carved trestle legs & mortise-and-tenon stretcher beam.
	trestleXs := []float64{-hw + 0.52, hw - 0.52}
	if w > 3.6 {
		trestleXs = []float64{-hw + 0.50, 0, hw - 0.50}
	}
	for _, tx := range trestleXs {
		// Floor runner foot.
		cb.darkOak.AddBox(tx-0.08, tx+0.08, 0, 0.11, -htd+0.05, htd-0.05)
		// Twin vertical trestle standards.
		cb.darkOak.AddTaperedBox(tx, -htd*0.44, 0.10, tableY-slabT, 0.14, 0.16, 0.12, 0.12)
		cb.darkOak.AddTaperedBox(tx, htd*0.44, 0.10, tableY-slabT, 0.14, 0.16, 0.12, 0.12)
		// Upper bolster beam.
		cb.darkOak.AddBox(tx-0.075, tx+0.075, tableY-slabT-0.09, tableY-slabT, -htd+0.06, htd-0.06)
	}
	// Longitudinal stretcher rail & iron wedges.
	cb.darkOak.AddBox(-hw+0.34, hw-0.34, 0.22, 0.31, -0.055, 0.055)
	for _, sx := range []float64{-1, 1} {
		cb.wroughtIron.AddBox(sx*(hw-0.39)-0.02, sx*(hw-0.39)+0.02, 0.18, 0.35, -0.07, 0.07)
	}

	// Flanking long oak banquet benches on both sides (+Z and -Z).
	benchY := tableY * 0.56
	benchD := min(0.36, d*0.17)
	benchOffZ := htd + benchD*0.5 + 0.14
	benchHW := hw - 0.20
	for _, sz := range []float64{-1, 1} {
		bz := sz * benchOffZ
		cb.darkOak.AddBox(-benchHW, benchHW, benchY-0.05, benchY, bz-benchD*0.5, bz+benchD*0.5)
		for _, bx := range []float64{-benchHW + 0.28, benchHW - 0.28} {
			cb.darkOak.AddBox(bx-0.05, bx+0.05, 0, benchY-0.05, bz-benchD*0.44, bz+benchD*0.44)
		}
		cb.darkOak.AddBox(-benchHW+0.24, benchHW-0.24, 0.14, 0.20, bz-0.03, bz+0.03)
	}

	// Velvet table runner with gilded trim along the tabletop centerline.
	runW := tableD * 0.30
	cb.velvetFabric.AddBox(-hw+0.12, hw-0.12, tableY, tableY+0.012, -runW*0.5, runW*0.5)
	cb.gildedGold.AddBox(-hw+0.12, hw-0.12, tableY, tableY+0.014, -runW*0.5-0.022, -runW*0.5)
	cb.gildedGold.AddBox(-hw+0.12, hw-0.12, tableY, tableY+0.014, runW*0.5, runW*0.5+0.022)
	// Overhanging velvet runner ends.
	for _, sx := range []float64{-1, 1} {
		cb.velvetFabric.AddBox(sx*hw-0.012, sx*hw+0.014, tableY-0.28, tableY+0.012, -runW*0.5, runW*0.5)
	}

	// Candelabras down the center runner.
	candCount := max(2, int(math.Round(w/1.8)))
	for i := range candCount {
		t := (float64(i) + 0.5) / float64(candCount)
		cx := -hw + 0.55 + t*(w-1.10)
		cstlAddTableCandelabra(cb, cx, tableY+0.012, rng.RangeF(-0.02, 0.02), 1.05, rng)
	}

	// Feast platters & gilded goblets along both sides.
	seatCount := max(3, int(math.Round(w/0.85)))
	for i := range seatCount {
		t := (float64(i) + 0.5) / float64(seatCount)
		px := -hw + 0.38 + t*(w-0.76)
		for _, sz := range []float64{-1, 1} {
			// Brushed steel charger platter.
			pz := sz * (htd - 0.20)
			cb.brushedSteel.AddCylinderY(px, pz, tableY, tableY+0.016, 0.13, 0.15, 14)
			// Gilded goblet offset beside each platter.
			cstlAddGoblet(cb, px+0.17*sz+rng.RangeF(-0.015, 0.015), tableY, pz-0.06*sz, 0.95)
		}
	}

	// Central serving trencher platters between candelabras.
	cb.brushedSteel.AddEllipsoid(0, tableY+0.022, 0, 0.28, 0.022, 0.16, 4, 12)
	cb.parchmentWax.AddEllipsoid(0, tableY+0.065, 0, 0.18, 0.055, 0.10, 5, 10)
}

// ============================================================================
// Preset 3: heraldic-banner
// ============================================================================

func cstlBuildHeraldicBanner(cb *cstlBuilders, w, d, h float64, rng *cstlRNG) {
	baseR := min(w*0.36, d*0.48)
	if baseR < 0.26 {
		baseR = 0.26
	}
	plinthH := min(0.32, h*0.10)

	// Stepped octagonal dressed stone freestanding plinth resting flush on y=0.
	cb.dressedStone.AddCylinderY(0, 0, 0, plinthH*0.55, baseR, baseR*0.92, 8)
	cb.dressedStone.AddCylinderY(0, 0, plinthH*0.55, plinthH, baseR*0.76, baseR*0.64, 8)
	cb.wroughtIron.AddCylinderY(0, 0, plinthH, plinthH+0.14, 0.085, 0.062, 10)
	cb.gildedGold.addRingBandY(0, 0, plinthH+0.12, plinthH+0.15, 0.058, 0.072, 10)

	// Tall turned dark oak mast pole rising to gilded finial spear.
	crossY := h * 0.84
	poleR := 0.036
	cb.darkOak.AddCylinderY(0, 0, plinthH+0.08, h-0.36, poleR, poleR*0.85, 12)

	// Gilded spearhead finial at the mast apex (reaches y = h).
	cb.gildedGold.AddEllipsoid(0, h-0.34, 0, 0.062, 0.058, 0.062, 6, 10)
	cb.gildedGold.AddCylinderY(0, 0, h-0.30, h-0.24, 0.042, 0.026, 8)
	cb.gildedGold.AddTaperedBox(0, 0, h-0.25, h, 0.12, 0.045, 0.012, 0.012)

	// Horizontal banner crossbar mounted slightly in front (+Z) of the mast.
	barZ := 0.075
	barW := min(w*0.94, 1.32)
	cb.wroughtIron.AddBox(-0.04, 0.04, crossY-0.04, crossY+0.04, -0.02, barZ+0.03)
	cb.wroughtIron.AddStrut([3]float64{-barW * 0.5, crossY, barZ}, [3]float64{barW * 0.5, crossY, barZ}, 0.024, 10)
	for _, s := range []float64{-1, 1} {
		cb.gildedGold.AddEllipsoid(s*barW*0.5, crossY, barZ, 0.048, 0.042, 0.042, 5, 8)
		cb.gildedGold.AddFrustum(
			[3]float64{s * (barW*0.5 + 0.03), crossY, barZ},
			[3]float64{s * (barW*0.5 + 0.13), crossY, barZ},
			0.030, 0.005, 8,
		)
	}
	// Hanging gold rings along crossbar.
	ringN := 5
	for i := range ringN {
		rx := -barW*0.40 + float64(i)*barW*0.80/float64(ringN-1)
		cb.gildedGold.AddCylinderY(rx, barZ, crossY-0.055, crossY+0.03, 0.028, 0.028, 8)
	}

	// Tall draped velvet swallowtail tapestry with gentle wave folds.
	tapW := barW * 0.84
	tapTop := crossY - 0.04
	tapBot := plinthH + 0.30
	notchY := tapBot + (tapTop-tapBot)*0.22
	phase := rng.RangeF(0, math.Pi*2)
	cols, rows := 10, 14
	thick := 0.022

	tapPos := func(u, v float64) (float64, float64, float64) {
		x := (u - 0.5) * tapW
		// Swallowtail notch: bottom edge rises toward center (u = 0.5).
		centerDist := math.Abs(u-0.5) * 2.0 // 0 at center, 1 at outer edges
		colBot := notchY*(1.0-centerDist) + tapBot*centerDist
		y := tapTop - v*(tapTop-colBot)
		wave := math.Sin(u*math.Pi*3.0+phase) * 0.024 * math.Sin(v*math.Pi)
		z := barZ + wave
		return x, y, z
	}

	for r := range rows {
		v0 := float64(r) / float64(rows)
		v1 := float64(r+1) / float64(rows)
		for c := range cols {
			u0 := float64(c) / float64(cols)
			u1 := float64(c+1) / float64(cols)

			x00, y00, z00 := tapPos(u0, v0)
			x10, y10, z10 := tapPos(u1, v0)
			x01, y01, z01 := tapPos(u0, v1)
			x11, y11, z11 := tapPos(u1, v1)

			// Front face (+Z)
			p00f := [3]float64{x00, y00, z00 + thick*0.5}
			p10f := [3]float64{x10, y10, z10 + thick*0.5}
			p11f := [3]float64{x11, y11, z11 + thick*0.5}
			p01f := [3]float64{x01, y01, z01 + thick*0.5}
			nF := cstlCross3(cstlSub3(p10f, p00f), cstlSub3(p01f, p00f))
			if nF[2] < 0 {
				nF = cstlScale3(nF, -1)
			}
			cb.velvetFabric.AddQuad(p01f, p11f, p10f, p00f, nF)

			// Back face (-Z)
			p00b := [3]float64{x00, y00, z00 - thick*0.5}
			p10b := [3]float64{x10, y10, z10 - thick*0.5}
			p11b := [3]float64{x11, y11, z11 - thick*0.5}
			p01b := [3]float64{x01, y01, z01 - thick*0.5}
			cb.velvetFabric.AddQuad(p00b, p10b, p11b, p01b, cstlScale3(nF, -1))

			// Edges of the cloth.
			if r == 0 {
				cb.velvetFabric.AddQuad(p00f, p10f, p10b, p00b, [3]float64{0, 1, 0})
			}
			if r == rows-1 {
				hem := cstlCross3(cstlSub3(p01b, p01f), cstlSub3(p11f, p01f))
				cb.velvetFabric.AddQuad(p01f, p01b, p11b, p11f, hem)
			}
			if c == 0 {
				cb.velvetFabric.AddQuad(p00b, p01b, p01f, p00f, [3]float64{-1, 0, 0})
			}
			if c == cols-1 {
				cb.velvetFabric.AddQuad(p10f, p11f, p11b, p10b, [3]float64{1, 0, 0})
			}
		}
	}

	// Gilded gold border trim strips on left/right edges & raised heraldic crest emblem.
	for _, s := range []float64{-1, 1} {
		ex := s * (tapW*0.5 - 0.025)
		cb.gildedGold.AddBox(ex-0.028, ex+0.028, tapBot, tapTop, barZ-thick*0.7, barZ+thick*0.7)
	}
	cb.gildedGold.AddBox(-tapW*0.5, tapW*0.5, tapTop-0.06, tapTop, barZ-thick*0.75, barZ+thick*0.75)

	// Heraldic diamond / crown emblem centered on the banner front.
	embY := tapTop - (tapTop-notchY)*0.44
	cb.gildedGold.AddRotatedBoxY(0, barZ+thick*0.75, tapW*0.30, 0.035, embY-0.18, embY+0.18, 0)
	cb.gildedGold.AddTaperedBox(0, barZ+thick*0.85, embY-0.30, embY-0.16, 0.02, 0.03, tapW*0.30, 0.035)
	cb.gildedGold.AddTaperedBox(0, barZ+thick*0.85, embY+0.18, embY+0.28, tapW*0.24, 0.035, tapW*0.32, 0.035)
}

// ============================================================================
// Preset 4: iron-chandelier
// ============================================================================

func cstlBuildIronChandelier(cb *cstlBuilders, w, d, h float64, rng *cstlRNG) {
	outerR := min(w, d) * 0.48
	if outerR < 0.55 {
		outerR = 0.55
	}
	lowerY := 0.24
	upperR := outerR * 0.56
	upperY := lowerY + min(0.74, h*0.30)
	canopyY := h - 0.08

	// Lower central wrought-iron & gilded boss drop resting flush at y=0.
	cb.gildedGold.AddCylinderY(0, 0, 0, 0.14, 0.015, 0.075, 10)
	cb.wroughtIron.AddEllipsoid(0, 0.18, 0, 0.095, 0.075, 0.095, 6, 10)
	cb.wroughtIron.AddCylinderY(0, 0, 0.18, upperY+0.22, 0.042, 0.036, 10)

	// Lower grand wrought-iron wheel band + gilded trim band.
	cb.wroughtIron.addRingBandY(0, 0, lowerY-0.06, lowerY+0.07, outerR-0.065, outerR, 24)
	cb.gildedGold.addRingBandY(0, 0, lowerY-0.01, lowerY+0.02, outerR-0.005, outerR+0.014, 24)

	// Upper secondary wrought-iron crown wheel.
	cb.wroughtIron.addRingBandY(0, 0, upperY-0.045, upperY+0.055, upperR-0.055, upperR, 18)
	cb.gildedGold.addRingBandY(0, 0, upperY-0.01, upperY+0.015, upperR-0.004, upperR+0.012, 18)

	// Radial wrought-iron spokes connecting hub to both wheels.
	spokeN := 8
	for i := range spokeN {
		ang := 2.0 * math.Pi * float64(i) / float64(spokeN)
		ca, sa := math.Cos(ang), math.Sin(ang)
		cb.wroughtIron.AddStrut(
			[3]float64{ca * 0.06, lowerY, sa * 0.06},
			[3]float64{ca * (outerR - 0.04), lowerY, sa * (outerR - 0.04)},
			0.020, 6,
		)
		// Angled suspension chain struts from lower wheel up to upper wheel / hub.
		if i%2 == 0 {
			cb.wroughtIron.AddStrut(
				[3]float64{ca * (outerR - 0.03), lowerY + 0.06, sa * (outerR - 0.03)},
				[3]float64{ca * (upperR - 0.03), upperY, sa * (upperR - 0.03)},
				0.016, 6,
			)
			cb.wroughtIron.AddStrut(
				[3]float64{ca * (upperR - 0.03), upperY + 0.05, sa * (upperR - 0.03)},
				[3]float64{0, canopyY - 0.45, 0},
				0.015, 6,
			)
		}
	}

	// Lower wheel candle sconces, drip pans, wax candles & glowing flames.
	lowerCandles := 12
	for i := range lowerCandles {
		ang := 2.0 * math.Pi * float64(i) / float64(lowerCandles)
		cx := math.Cos(ang) * (outerR - 0.01)
		cz := math.Sin(ang) * (outerR - 0.01)
		cb.wroughtIron.AddCylinderY(cx, cz, lowerY+0.06, lowerY+0.10, 0.032, 0.068, 10)
		cb.gildedGold.addRingBandY(cx, cz, lowerY+0.09, lowerY+0.11, 0.056, 0.072, 10)
		ch := 0.20 + rng.RangeF(-0.04, 0.05)
		cstlAddCandle(cb, cx, lowerY+0.10, cz, 0.028, ch)
	}

	// Upper wheel candles.
	upperCandles := 6
	for i := range upperCandles {
		ang := 2.0*math.Pi*float64(i)/float64(upperCandles) + math.Pi/6.0
		cx := math.Cos(ang) * (upperR - 0.01)
		cz := math.Sin(ang) * (upperR - 0.01)
		cb.wroughtIron.AddCylinderY(cx, cz, upperY+0.05, upperY+0.085, 0.028, 0.058, 10)
		ch := 0.16 + rng.RangeF(-0.03, 0.04)
		cstlAddCandle(cb, cx, upperY+0.085, cz, 0.024, ch)
	}

	// Central heavy suspension chain rising to ceiling rose canopy (y = h).
	chainStart := upperY + 0.20
	chainEnd := canopyY - 0.06
	linkStep := 0.085
	linkN := max(3, int(math.Ceil((chainEnd-chainStart)/linkStep)))
	for i := range linkN {
		ly := chainStart + float64(i)*(chainEnd-chainStart)/float64(linkN)
		if i%2 == 0 {
			cb.wroughtIron.AddBox(-0.034, 0.034, ly, ly+linkStep*0.85, -0.014, 0.014)
		} else {
			cb.wroughtIron.AddBox(-0.014, 0.014, ly, ly+linkStep*0.85, -0.034, 0.034)
		}
	}
	cb.wroughtIron.AddCylinderY(0, 0, canopyY-0.06, h, 0.08, 0.22, 12)
	cb.gildedGold.addRingBandY(0, 0, h-0.03, h, 0.20, 0.24, 12)
}

// ============================================================================
// Preset 5: armor-stand
// ============================================================================

func cstlBuildArmorStand(cb *cstlBuilders, w, d, h float64, rng *cstlRNG) {
	plinthR := min(w, d) * 0.48
	if plinthR < 0.34 {
		plinthR = 0.34
	}
	plinthH := min(0.28, h*0.14)

	// Carved octagonal stone display plinth with velvet top pad & gilded trim.
	cb.dressedStone.AddCylinderY(0, 0, 0, plinthH*0.55, plinthR, plinthR*0.95, 8)
	cb.dressedStone.AddCylinderY(0, 0, plinthH*0.55, plinthH, plinthR*0.84, plinthR*0.80, 8)
	cb.velvetFabric.AddCylinderY(0, 0, plinthH, plinthH+0.025, plinthR*0.74, plinthR*0.74, 8)
	cb.gildedGold.addRingBandY(0, 0, plinthH-0.01, plinthH+0.02, plinthR*0.76, plinthR*0.82, 8)

	// Dark oak central stand post & shoulder crossbar.
	armorBase := plinthH + 0.025
	armorH := h - armorBase
	waistY := armorBase + armorH*0.44
	shoulderY := armorBase + armorH*0.72
	neckY := armorBase + armorH*0.80

	cb.darkOak.AddCylinderY(0, 0, armorBase, armorBase+armorH*0.90, 0.042, 0.036, 12)
	armSpan := min(w*0.76, 0.78)
	cb.darkOak.AddStrut([3]float64{-armSpan * 0.5, shoulderY, 0}, [3]float64{armSpan * 0.5, shoulderY, 0}, 0.028, 10)
	for _, s := range []float64{-1, 1} {
		cb.gildedGold.AddEllipsoid(s*(armSpan*0.5+0.025), shoulderY, 0, 0.035, 0.035, 0.035, 5, 8)
	}

	// Knight plate greaves / leg armor pillars on plinth.
	for _, s := range []float64{-1, 1} {
		lx := s * 0.125
		cb.brushedSteel.AddCylinderY(lx, 0.02, armorBase, waistY-0.10, 0.068, 0.076, 10)
		cb.gildedGold.AddEllipsoid(lx, armorBase+armorH*0.24, 0.065, 0.062, 0.055, 0.045, 5, 8)
		cb.brushedSteel.AddBox(lx-0.065, lx+0.065, armorBase, armorBase+0.075, -0.05, 0.14)
	}

	// Contoured brushed steel cuirass breastplate & backplate.
	chestW := min(w*0.44, 0.42)
	chestD := min(d*0.36, 0.26)
	cb.brushedSteel.AddTaperedBox(0, 0, waistY, shoulderY+0.04, chestW*0.76, chestD*0.78, chestW*1.06, chestD*1.04)
	// Raised central medial keel ridge on breastplate.
	cb.brushedSteel.AddTaperedBox(0, chestD*0.36, waistY+0.05, shoulderY, chestW*0.34, 0.065, chestW*0.56, 0.085)
	// Gilded collar gorget & waist trim.
	cb.gildedGold.AddTaperedBox(0, 0, shoulderY+0.02, shoulderY+0.07, chestW*0.58, chestD*0.76, chestW*0.44, chestD*0.64)
	cb.gildedGold.AddBox(-chestW*0.44, chestW*0.44, waistY-0.018, waistY+0.022, -chestD*0.46, chestD*0.46)

	// Layered steel fauld & tasset skirt plates with velvet tabard strip.
	for i := range 3 {
		fy1 := waistY - float64(i)*0.058
		fy0 := fy1 - 0.052
		ws := 0.82 + float64(i)*0.07
		cb.brushedSteel.AddTaperedBox(0, 0, fy0, fy1, chestW*ws*1.04, chestD*ws, chestW*ws*0.96, chestD*ws*0.94)
	}
	cb.velvetFabric.AddBox(-0.085, 0.085, waistY-0.32, waistY-0.01, chestD*0.42, chestD*0.48)
	cb.gildedGold.AddBox(-0.095, 0.095, waistY-0.33, waistY-0.30, chestD*0.42, chestD*0.49)

	// Multi-lame shoulder pauldrons & hanging vambrace arms.
	for _, s := range []float64{-1, 1} {
		px := s * (chestW*0.52 + 0.065)
		cb.brushedSteel.AddEllipsoid(px, shoulderY+0.02, 0, 0.125, 0.10, 0.13, 6, 10)
		cb.brushedSteel.AddEllipsoid(px+s*0.03, shoulderY-0.075, 0, 0.10, 0.068, 0.11, 5, 8)
		cb.gildedGold.AddEllipsoid(px, shoulderY+0.065, 0, 0.105, 0.028, 0.115, 4, 8)
		// Hanging arm rerebrace + gauntlet cuff.
		cb.brushedSteel.AddCylinderY(px+s*0.04, 0, waistY-0.04, shoulderY-0.08, 0.052, 0.062, 10)
	}

	// Visored medieval knight helm atop the stand.
	helmY := neckY + (h-neckY)*0.48
	helmR := min((h-neckY)*0.42, 0.145)
	if helmR < 0.095 {
		helmR = 0.095
	}
	cb.brushedSteel.AddEllipsoid(0, helmY+0.03, 0, helmR, helmR*1.08, helmR*1.12, 7, 12)
	cb.brushedSteel.AddCylinderY(0, 0, helmY-helmR*0.72, helmY+0.03, helmR*0.96, helmR*0.98, 12)
	cb.brushedSteel.AddTaperedBox(0, helmR*0.86, helmY-helmR*0.52, helmY+0.02, helmR*1.12, 0.085, helmR*0.76, 0.125)
	cb.wroughtIron.AddBox(-helmR*0.64, helmR*0.64, helmY-0.012, helmY+0.024, helmR*0.92, helmR*1.08)
	// Gilded helm crest comb & velvet plume.
	crestShift := rng.RangeF(-0.015, 0.015)
	cb.gildedGold.AddBox(-0.020+crestShift, 0.020+crestShift, helmY+helmR*0.58, h, -helmR*1.04, helmR*0.96)
	cb.velvetFabric.AddEllipsoid(crestShift, h-0.06, -helmR*0.95, 0.038, 0.11, 0.12, 5, 8)

	// Heater shield resting proudly on the right side of the plinth.
	shX := plinthR * 0.56
	shZ := 0.14
	shYaw := -0.32 + rng.RangeF(-0.06, 0.06)
	cb.brushedSteel.AddRotatedBoxY(shX, shZ, 0.38, 0.045, armorBase+0.22, armorBase+0.78, shYaw)
	cb.gildedGold.AddRotatedBoxY(shX, shZ, 0.42, 0.035, armorBase+0.74, armorBase+0.80, shYaw)
	cb.brushedSteel.AddTaperedBox(shX, shZ, armorBase, armorBase+0.23, 0.04, 0.045, 0.36, 0.05)
	cb.gildedGold.AddEllipsoid(shX, armorBase+0.52, shZ+0.025, 0.075, 0.095, 0.03, 5, 8)
}

// ============================================================================
// Preset 6: great-hearth
// ============================================================================

func cstlBuildGreatHearth(cb *cstlBuilders, w, d, h float64, rng *cstlRNG) {
	hw, hd := w*0.5, d*0.5
	apronH := 0.18
	fireboxW := w * 0.54
	fireboxH := min(h*0.44, 1.65)
	mantelY := apronH + fireboxH

	// Raised carved stone hearth apron slab resting flush on y=0.
	cb.dressedStone.AddBox(-hw-0.12, hw+0.12, 0, apronH, -hd, hd+0.18)
	cb.dressedStone.AddBox(-hw-0.16, hw+0.16, apronH-0.045, apronH, -hd-0.02, hd+0.22)

	// Flanking monumental stone jamb piers & rear firebox masonry wall.
	jambW := (w - fireboxW) * 0.5
	cb.dressedStone.AddBox(-hw, -hw+jambW, apronH, mantelY, -hd, hd*0.84)
	cb.dressedStone.AddBox(hw-jambW, hw, apronH, mantelY, -hd, hd*0.84)
	cb.dressedStone.AddBox(-hw, hw, apronH, mantelY, -hd, -hd+d*0.26)
	// Decorative carved stone plinth bases & corbel brackets on jambs.
	for _, sx := range []float64{-1, 1} {
		jx := sx * (hw - jambW*0.5)
		cb.dressedStone.AddBox(jx-jambW*0.54, jx+jambW*0.54, apronH, apronH+0.16, -hd+0.04, hd*0.92)
		cb.dressedStone.AddTaperedBox(jx, hd*0.88, mantelY-0.36, mantelY, jambW*0.58, 0.16, jambW*0.74, 0.34)
	}

	// Heavy stone mantel lintel & dark oak overmantel shelf beam.
	cb.dressedStone.AddBox(-hw-0.14, hw+0.14, mantelY, mantelY+0.24, -hd, hd+0.06)
	cb.darkOak.AddBox(-hw-0.20, hw+0.20, mantelY+0.22, mantelY+0.34, -hd+0.04, hd+0.14)
	cb.gildedGold.AddBox(-fireboxW*0.5-0.06, fireboxW*0.5+0.06, mantelY+0.08, mantelY+0.16, hd+0.05, hd+0.09)

	// Tapered stone chimney breast hood rising to y = h with cornice cap.
	hoodBaseY := mantelY + 0.34
	cb.dressedStone.AddTaperedBox(0, -hd*0.18, hoodBaseY, h-0.16, w*0.96, d*0.86, w*0.64, d*0.56)
	cb.dressedStone.AddBox(-w*0.36, w*0.36, h-0.16, h, -hd*0.18-d*0.31, -hd*0.18+d*0.31)

	// Recessed heraldic velvet & gilded shield plaque mounted on the chimney hood.
	crestY := hoodBaseY + (h-hoodBaseY)*0.48
	crestZ := -hd*0.18 + d*0.38
	cb.velvetFabric.AddBox(-0.34, 0.34, crestY-0.34, crestY+0.34, crestZ-0.04, crestZ+0.02)
	cb.gildedGold.AddBox(-0.38, 0.38, crestY+0.30, crestY+0.38, crestZ-0.03, crestZ+0.04)
	cb.gildedGold.AddTaperedBox(0, crestZ+0.01, crestY-0.52, crestY-0.32, 0.04, 0.05, 0.68, 0.06)
	cb.gildedGold.AddEllipsoid(0, crestY, crestZ+0.04, 0.14, 0.18, 0.04, 6, 10)

	// Wrought-iron fireplace grate & scrolled andirons (fire dogs).
	fbZ := -hd * 0.10
	grateW := fireboxW * 0.68
	cb.wroughtIron.AddBox(-grateW*0.5, grateW*0.5, apronH+0.09, apronH+0.13, fbZ-0.28, fbZ+0.24)
	for _, sx := range []float64{-1, 1} {
		ax := sx * (grateW*0.5 + 0.08)
		cb.wroughtIron.AddBox(ax-0.04, ax+0.04, apronH, apronH+0.10, fbZ-0.32, fbZ+0.38)
		cb.wroughtIron.AddCylinderY(ax, fbZ+0.34, apronH+0.06, apronH+0.52, 0.034, 0.024, 10)
		cb.gildedGold.AddEllipsoid(ax, apronH+0.55, fbZ+0.34, 0.055, 0.055, 0.055, 5, 8)
	}

	// Blazing ember coal bed, stacked charred dark oak logs & flame tongues.
	cb.emberGlow.AddEllipsoid(0, apronH+0.14, fbZ, grateW*0.44, 0.11, 0.24, 6, 12)
	for i := range 4 {
		lx := rng.RangeF(-grateW*0.26, grateW*0.26)
		lz := fbZ + rng.RangeF(-0.12, 0.10)
		yaw := rng.RangeF(-0.55, 0.55)
		c, s := math.Cos(yaw), math.Sin(yaw)
		logLen := grateW * 0.42
		cb.darkOak.AddStrut(
			[3]float64{lx - c*logLen*0.5, apronH + 0.18 + float64(i%2)*0.08, lz - s*logLen*0.5},
			[3]float64{lx + c*logLen*0.5, apronH + 0.22 + float64(i%2)*0.08, lz + s*logLen*0.5},
			0.055, 8,
		)
	}
	// Sculpted glowing flame tongues rising from the logs.
	for i := range 5 {
		fx := -grateW*0.28 + float64(i)*grateW*0.14 + rng.RangeF(-0.03, 0.03)
		fz := fbZ + rng.RangeF(-0.08, 0.08)
		fh := 0.26 + rng.RangeF(0.02, 0.22)
		cb.emberGlow.AddEllipsoid(fx, apronH+0.24+fh*0.45, fz, 0.065, fh*0.55, 0.055, 5, 8)
	}

	// Mantelpiece candelabras & ceremonial goblets.
	cstlAddTableCandelabra(cb, -hw*0.64, mantelY+0.34, hd*0.56, 0.92, rng)
	cstlAddTableCandelabra(cb, hw*0.64, mantelY+0.34, hd*0.56, 0.92, rng)
	cstlAddGoblet(cb, -hw*0.28, mantelY+0.34, hd*0.60, 1.05)
	cstlAddGoblet(cb, hw*0.28, mantelY+0.34, hd*0.60, 1.05)
}

// ============================================================================
// Preset 7: war-table
// ============================================================================

func cstlBuildWarTable(cb *cstlBuilders, w, d, h float64, rng *cstlRNG) {
	hw, hd := w*0.5, d*0.5
	tableY := min(h*0.74, 0.92)
	if tableY < 0.72 {
		tableY = 0.72
	}
	frameT := 0.12

	// Heavy dark oak tabletop perimeter frame & recessed map bed.
	cb.darkOak.AddBox(-hw, hw, tableY-frameT, tableY-0.02, -hd, hd)
	rimW := 0.14
	cb.darkOak.AddBox(-hw, hw, tableY-0.02, tableY+0.035, -hd, -hd+rimW)
	cb.darkOak.AddBox(-hw, hw, tableY-0.02, tableY+0.035, hd-rimW, hd)
	cb.darkOak.AddBox(-hw, -hw+rimW, tableY-0.02, tableY+0.035, -hd+rimW, hd-rimW)
	cb.darkOak.AddBox(hw-rimW, hw, tableY-0.02, tableY+0.035, -hd+rimW, hd-rimW)

	// Gilded & wrought-iron corner reinforcements on the war-table frame.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cb.wroughtIron.AddBox(sx*hw-0.09, sx*hw+0.015, tableY-frameT-0.01, tableY+0.04, sz*hd-0.09, sz*hd+0.015)
			cb.gildedGold.AddEllipsoid(sx*(hw-0.06), tableY+0.042, sz*(hd-0.06), 0.022, 0.012, 0.022, 4, 6)
		}
	}

	// Four stout carved oak legs & heavy H-stretcher resting flush on y=0.
	legX := hw - 0.18
	legZ := hd - 0.18
	for _, lx := range []float64{-legX, legX} {
		for _, lz := range []float64{-legZ, legZ} {
			cb.darkOak.AddTaperedBox(lx, lz, 0, 0.14, 0.18, 0.18, 0.13, 0.13)
			cb.darkOak.AddBox(lx-0.065, lx+0.065, 0.14, tableY-frameT, lz-0.065, lz+0.065)
			cb.gildedGold.AddBox(lx-0.072, lx+0.072, 0.36, 0.40, lz-0.072, lz+0.072)
		}
		cb.darkOak.AddBox(lx-0.055, lx+0.055, 0.18, 0.27, -legZ, legZ)
	}
	cb.darkOak.AddBox(-legX, legX, 0.19, 0.26, -0.055, 0.055)

	// Carved parchment topography map spanning the recessed tabletop.
	mapHW := hw - rimW - 0.01
	mapHD := hd - rimW - 0.01
	mapBaseY := tableY - 0.015
	cb.parchmentWax.AddBox(-mapHW, mapHW, mapBaseY-0.01, mapBaseY+0.012, -mapHD, mapHD)

	// Procedural sculpted relief hills & mountain ridge on the parchment map.
	cols, rows := 16, 12
	phaseA := rng.RangeF(0, math.Pi*2)
	phaseB := rng.RangeF(0, math.Pi*2)
	heightAt := func(u, v float64) float64 {
		// Edge falloff so borders stay flat against the oak rim.
		ex := math.Sin(u * math.Pi)
		ez := math.Sin(v * math.Pi)
		edge := math.Pow(ex*ez, 0.65)
		ridge := 0.5 + 0.5*math.Sin(u*math.Pi*2.4+phaseA)*math.Cos(v*math.Pi*2.0+phaseB)
		peak := math.Exp(-((u-0.34)*(u-0.34)+(v-0.42)*(v-0.42))/0.055) * 0.9
		peak2 := math.Exp(-((u-0.72)*(u-0.72)+(v-0.62)*(v-0.62))/0.045) * 0.75
		return mapBaseY + 0.012 + edge*(0.03*ridge+0.095*peak+0.075*peak2)
	}
	for r := range rows {
		v0 := float64(r) / float64(rows)
		v1 := float64(r+1) / float64(rows)
		z0 := -mapHD + v0*(2*mapHD)
		z1 := -mapHD + v1*(2*mapHD)
		for c := range cols {
			u0 := float64(c) / float64(cols)
			u1 := float64(c+1) / float64(cols)
			x0 := -mapHW + u0*(2*mapHW)
			x1 := -mapHW + u1*(2*mapHW)

			p00 := [3]float64{x0, heightAt(u0, v0), z0}
			p10 := [3]float64{x1, heightAt(u1, v0), z0}
			p11 := [3]float64{x1, heightAt(u1, v1), z1}
			p01 := [3]float64{x0, heightAt(u0, v1), z1}
			n := cstlCross3(cstlSub3(p01, p00), cstlSub3(p10, p00))
			if n[1] < 0 {
				n = cstlScale3(n, -1)
			}
			cb.parchmentWax.AddQuad(p01, p11, p10, p00, n)
		}
	}

	// Miniature army tokens & fortress keep markers scattered across the map.
	tokenN := 10
	for i := range tokenN {
		u := 0.14 + rng.RangeF(0, 0.72)
		v := 0.14 + rng.RangeF(0, 0.72)
		tx := -mapHW + u*(2*mapHW)
		tz := -mapHD + v*(2*mapHD)
		ty := heightAt(u, v)
		switch i % 3 {
		case 0:
			// Velvet faction standard token.
			cb.velvetFabric.AddCylinderY(tx, tz, ty, ty+0.075, 0.032, 0.024, 8)
			cb.gildedGold.AddCylinderY(tx, tz, ty+0.075, ty+0.135, 0.008, 0.006, 6)
			cb.velvetFabric.AddBox(tx, tx+0.048, ty+0.10, ty+0.132, tz-0.006, tz+0.006)
		case 1:
			// Miniature stone fortress keep token.
			cb.dressedStone.AddBox(tx-0.036, tx+0.036, ty, ty+0.085, tz-0.036, tz+0.036)
			cb.dressedStone.AddBox(tx-0.042, tx+0.042, ty+0.085, ty+0.105, tz-0.042, tz+0.042)
		default:
			// Gilded command pawn token.
			cb.gildedGold.AddCylinderY(tx, tz, ty, ty+0.055, 0.028, 0.016, 8)
			cb.gildedGold.AddEllipsoid(tx, ty+0.068, tz, 0.022, 0.024, 0.022, 5, 8)
		}
	}

	// Brass dividers / compass calipers resting on the front-right rim.
	divX := hw - 0.34
	divZ := hd - 0.07
	cb.gildedGold.AddEllipsoid(divX, tableY+0.052, divZ, 0.022, 0.014, 0.022, 4, 6)
	cb.gildedGold.AddFrustum([3]float64{divX, tableY + 0.050, divZ}, [3]float64{divX - 0.16, tableY + 0.040, divZ - 0.04}, 0.010, 0.003, 6)
	cb.gildedGold.AddFrustum([3]float64{divX, tableY + 0.050, divZ}, [3]float64{divX - 0.14, tableY + 0.040, divZ + 0.05}, 0.010, 0.003, 6)

	// Rolled parchment scrolls on the left rim.
	cb.parchmentWax.AddStrut([3]float64{-hw + 0.08, tableY + 0.062, -0.26}, [3]float64{-hw + 0.08, tableY + 0.062, 0.22}, 0.030, 10)
	cb.velvetFabric.AddStrut([3]float64{-hw + 0.08, tableY + 0.062, -0.04}, [3]float64{-hw + 0.08, tableY + 0.062, 0.01}, 0.033, 10)

	// Corner brass candle holder with glowing flame illuminating the tactical map.
	lanX := -hw + 0.10
	lanZ := -hd + 0.10
	cb.wroughtIron.AddCylinderY(lanX, lanZ, tableY+0.035, tableY+0.065, 0.065, 0.045, 10)
	cstlAddCandle(cb, lanX, tableY+0.065, lanZ, 0.028, max(0.14, h-tableY-0.14))
}

// ============================================================================
// Preset 8: throne-hall (complete curated grand castle throne hall vignette)
// ============================================================================

func cstlBuildThroneHall(cb *cstlBuilders, w, d, h float64, rng *cstlRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.16

	// Dressed stone flagstone hall floor resting flush on y=0.
	cb.dressedStone.AddBox(-hw, hw, 0, floorH-0.02, -hd, hd)
	cols := max(8, int(math.Round(w/1.1)))
	rows := max(9, int(math.Round(d/1.1)))
	tw := w / float64(cols)
	td := d / float64(rows)
	for r := range rows {
		for c := range cols {
			x0 := -hw + float64(c)*tw + 0.015
			x1 := -hw + float64(c+1)*tw - 0.015
			z0 := -hd + float64(r)*td + 0.015
			z1 := -hd + float64(r+1)*td - 0.015
			hv := rng.RangeF(-0.004, 0.005)
			cb.dressedStone.AddBox(x0, x1, floorH-0.02, floorH+hv, z0, z1)
		}
	}

	// Cutaway back (-Z) and left (-X) castle stone walls with buttress pilasters and oak rafters.
	wallT := 0.34
	cb.dressedStone.AddBox(-hw, hw, floorH, h, -hd, -hd+wallT)
	cb.dressedStone.AddBox(-hw, -hw+wallT, floorH, h, -hd, hd)
	// Stone stringcourse cornice & Gothic buttress pilasters.
	cb.dressedStone.AddBox(-hw, hw, h-0.28, h, -hd, -hd+wallT+0.14)
	cb.dressedStone.AddBox(-hw, -hw+wallT+0.14, h-0.28, h, -hd, hd)
	for _, px := range []float64{-hw + 0.45, -hw * 0.42, hw * 0.42, hw - 0.45} {
		cb.dressedStone.AddBox(px-0.24, px+0.24, floorH, h-0.18, -hd+wallT-0.04, -hd+wallT+0.26)
	}
	for _, pz := range []float64{-hd + 0.8, -hd * 0.25, hd * 0.35, hd - 0.8} {
		cb.dressedStone.AddBox(-hw+wallT-0.04, -hw+wallT+0.26, floorH, h-0.18, pz-0.24, pz+0.24)
	}
	// Overhead dark oak ceiling tie beams spanning the hall.
	for _, bz := range []float64{-hd * 0.55, 0, hd * 0.55} {
		cb.darkOak.AddBox(-hw+wallT, hw-0.2, h-0.36, h-0.10, bz-0.14, bz+0.14)
	}

	// Long royal velvet carpet runner extending down the central nave from the entrance to the dais.
	carpetW := min(w*0.18, 1.95)
	cb.velvetFabric.AddBox(-carpetW*0.5, carpetW*0.5, floorH, floorH+0.02, -hd+wallT+3.2, hd-0.25)
	cb.gildedGold.AddBox(-carpetW*0.5-0.07, -carpetW*0.5, floorH, floorH+0.022, -hd+wallT+3.2, hd-0.25)
	cb.gildedGold.AddBox(carpetW*0.5, carpetW*0.5+0.07, floorH, floorH+0.022, -hd+wallT+3.2, hd-0.25)

	placeSub := func(ox, oy, oz, yaw float64, build func(sub *cstlBuilders)) {
		var sub cstlBuilders
		build(&sub)
		cstlMergeBuilders(cb, &sub, ox, oy, oz, yaw)
	}

	// 1. Royal throne & stepped stone dais centered at the far (-Z) end.
	throneW := min(3.4, w*0.34)
	throneD := min(3.4, d*0.28)
	throneH := min(3.5, h-floorH-0.6)
	placeSub(0, floorH, -hd+wallT+throneD*0.5+0.20, 0, func(sub *cstlBuilders) {
		cstlBuildRoyalThrone(sub, throneW, throneD, throneH, rng)
	})

	// 2. Monumental great hearth built into the left (-X) wall.
	hearthW := min(3.4, d*0.30)
	hearthH := min(3.6, h-floorH-0.4)
	placeSub(-hw+wallT+0.74, floorH, 0.4, math.Pi*0.5, func(sub *cstlBuilders) {
		cstlBuildGreatHearth(sub, hearthW, 1.42, hearthH, rng)
	})

	// 3. Two heraldic banners flanking the royal throne dais.
	for _, sx := range []float64{-1, 1} {
		placeSub(sx*(throneW*0.5+0.95), floorH, -hd+wallT+0.55, 0, func(sub *cstlBuilders) {
			cstlBuildHeraldicBanner(sub, 1.25, 0.68, min(3.7, h-floorH-0.5), rng)
		})
	}

	// 4. Two knight armor stands standing guard beside the dais approach.
	for _, sx := range []float64{-1, 1} {
		placeSub(sx*(carpetW*0.5+1.15), floorH, -hd+wallT+throneD+0.85, -sx*0.28, func(sub *cstlBuilders) {
			cstlBuildArmorStand(sub, 1.05, 0.90, 2.05, rng)
		})
	}

	// 5. Long banquet table along the right (+X) side of the hall.
	btW := min(4.2, d*0.36)
	placeSub(hw-1.55, floorH, 1.65, -math.Pi*0.5, func(sub *cstlBuilders) {
		cstlBuildBanquetTable(sub, btW, 2.05, 1.40, rng)
	})

	// 6. Tactical war-table in the front-left council alcove.
	placeSub(-hw+wallT+1.85, floorH, hd-1.75, 0.18, func(sub *cstlBuilders) {
		cstlBuildWarTable(sub, 2.45, 1.65, 1.20, rng)
	})

	// 7. Tiered wrought-iron chandelier suspended from the central oak rafter.
	chandH := min(2.35, (h-floorH)*0.48)
	chandBaseY := h - 0.32 - chandH
	if chandBaseY < floorH+2.2 {
		chandBaseY = floorH + 2.2
	}
	placeSub(0, chandBaseY, 0, 0, func(sub *cstlBuilders) {
		cstlBuildIronChandelier(sub, 2.3, 2.3, chandH, rng)
	})
}

// ============================================================================
// Public Build & Companion Scene API
// ============================================================================

// BuildCastle generates a deterministic, y=0 grounded procedural castle throne room
// or banquet hall asset with multi-material PBR slots, outward unit normals, UVs,
// and glTF tangents.
func BuildCastle(opts CastleOptions) (*scenemodel.Built, CastleReport, error) {
	norm, err := cstlResolveOptions(opts)
	if err != nil {
		return nil, CastleReport{}, err
	}

	rng := cstlNewRNG(norm.seed)
	var cb cstlBuilders

	switch norm.preset {
	case CastleTypeRoyalThrone:
		cstlBuildRoyalThrone(&cb, norm.width, norm.depth, norm.height, rng)
	case CastleTypeBanquetTable:
		cstlBuildBanquetTable(&cb, norm.width, norm.depth, norm.height, rng)
	case CastleTypeHeraldicBanner:
		cstlBuildHeraldicBanner(&cb, norm.width, norm.depth, norm.height, rng)
	case CastleTypeIronChandelier:
		cstlBuildIronChandelier(&cb, norm.width, norm.depth, norm.height, rng)
	case CastleTypeArmorStand:
		cstlBuildArmorStand(&cb, norm.width, norm.depth, norm.height, rng)
	case CastleTypeGreatHearth:
		cstlBuildGreatHearth(&cb, norm.width, norm.depth, norm.height, rng)
	case CastleTypeWarTable:
		cstlBuildWarTable(&cb, norm.width, norm.depth, norm.height, rng)
	case CastleTypeThroneHall:
		cstlBuildThroneHall(&cb, norm.width, norm.depth, norm.height, rng)
	}

	type cstlSlot struct {
		name    string
		builder *cstlMeshBuilder
		mat     cstlMatDef
	}
	pal := norm.palette
	slots := []cstlSlot{
		{name: "dressed_stone", builder: &cb.dressedStone, mat: pal.dressedStone},
		{name: "dark_oak", builder: &cb.darkOak, mat: pal.darkOak},
		{name: "velvet_fabric", builder: &cb.velvetFabric, mat: pal.velvetFabric},
		{name: "brushed_steel", builder: &cb.brushedSteel, mat: pal.brushedSteel},
		{name: "gilded_gold", builder: &cb.gildedGold, mat: pal.gildedGold},
		{name: "wrought_iron", builder: &cb.wroughtIron, mat: pal.wroughtIron},
		{name: "ember_glow", builder: &cb.emberGlow, mat: pal.emberGlow},
		{name: "parchment_wax", builder: &cb.parchmentWax, mat: pal.parchmentWax},
	}

	// Enforce flush y = 0 grounding across all builders.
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
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, CastleReport{}, fmt.Errorf("scene: castle %s %s tangents: %w", norm.preset, sl.name, err)
		}
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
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
		return nil, CastleReport{}, fmt.Errorf("scene: castle %q produced no geometry", norm.preset)
	}

	nodeName := "castle_" + strings.ReplaceAll(norm.preset, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, CastleReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := CastleReport{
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
	return built, rep, nil
}

// BuildCastleSceneDoc builds and validates a companion NSGo Game v4 SceneDoc
// staging the generated castle asset with dramatic torchlit hall lighting.
func BuildCastleSceneDoc(modelPath string, rep CastleReport) (*sceneformat.SceneDoc, error) {
	if strings.TrimSpace(modelPath) == "" {
		return nil, fmt.Errorf("scene: castle scene model path cannot be empty")
	}
	cx := 0.5 * (rep.Bounds.Min[0] + rep.Bounds.Max[0])
	cy := 0.5 * (rep.Bounds.Min[1] + rep.Bounds.Max[1])
	cz := 0.5 * (rep.Bounds.Min[2] + rep.Bounds.Max[2])

	dx := rep.Bounds.Max[0] - rep.Bounds.Min[0]
	dy := rep.Bounds.Max[1] - rep.Bounds.Min[1]
	dz := rep.Bounds.Max[2] - rep.Bounds.Min[2]
	radius := 0.5 * math.Sqrt(dx*dx+dy*dy+dz*dz)
	if radius < 0.8 {
		radius = 0.8
	}

	camDist := radius * 2.6
	camX := cx + camDist*0.58
	camY := cy + radius*0.48
	camZ := cz + camDist*0.80
	camPitch, camYaw := LookAtEuler(camX, camY, camZ, cx, cy, cz)

	ovX := cx - camDist*0.64
	ovY := cy + radius*1.18
	ovZ := cz + camDist*0.72
	ovPitch, ovYaw := LookAtEuler(ovX, ovY, ovZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(math.Max(150, camDist*14))

	keyColor := "#ffbe78"
	fillColor := "#ff863c"
	rimColor := "#7c98c8"
	ambColor := "#8f6f58"
	zenith := "#0f0d12"
	horizon := "#281c18"
	ground := "#140f0d"
	if rep.Style == CastleStyleFrostCitadel {
		keyColor = "#cfe6ff"
		fillColor = "#7db8f0"
		rimColor = "#b8d6ff"
		ambColor = "#6a829c"
		zenith = "#0c1420"
		horizon = "#1e3044"
		ground = "#101822"
	} else if rep.Style == CastleStyleGoldenSun {
		keyColor = "#ffe0a0"
		fillColor = "#f4b464"
		rimColor = "#9cb4d8"
		ambColor = "#a88c68"
		zenith = "#1c1814"
		horizon = "#3b2c1e"
		ground = "#1e1610"
	}

	keyInt := float32(2.6)
	fillInt := float32(1.3)
	rimInt := float32(0.95)
	ambInt := float32(0.28)
	iblInt := float32(0.46)
	expVal := float32(1.05)

	keyPos := [3]float64{cx + radius*2.6, cy + radius*3.1, cz + radius*2.4}
	keyPitch, keyYaw := LookAtEuler(keyPos[0], keyPos[1], keyPos[2], cx, cy, cz)

	fillPos := [3]float64{cx - radius*2.4, cy + radius*1.5, cz + radius*2.0}
	fillPitch, fillYaw := LookAtEuler(fillPos[0], fillPos[1], fillPos[2], cx, cy, cz)

	rimPos := [3]float64{cx - radius*1.8, cy + radius*2.6, cz - radius*3.0}
	rimPitch, rimYaw := LookAtEuler(rimPos[0], rimPos[1], rimPos[2], cx, cy, cz)

	assetID := "castle_" + strings.ReplaceAll(rep.Type, "-", "_")
	title := "Castle " + strings.ReplaceAll(rep.Type, "-", " ")

	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    title,
		Environment: &sceneformat.EnvironmentDoc{
			Sky: &sceneformat.SkyDoc{
				Kind:    sceneformat.SkyGradient,
				Zenith:  zenith,
				Horizon: horizon,
				Ground:  ground,
			},
			AmbientColor:     ambColor,
			AmbientIntensity: &ambInt,
			IBLIntensity:     &iblInt,
			Tonemapping:      sceneformat.TonemapACES,
			Exposure:         &expVal,
		},
		Layers: []sceneformat.LayerDoc{
			{
				Name: "main",
				Objects: []sceneformat.ObjectDoc{
					{
						ID:   "hero_cam",
						Name: "Castle Hero Camera",
						X:    RoundF32Signed(camX),
						Y:    RoundF32Signed(camY),
						PosZ: RoundF32Signed(camZ),
						RotX: RoundF32Signed(camPitch),
						RotY: RoundF32Signed(camYaw),
						Camera: &sceneformat.Camera3DDoc{
							FOV:     &fov,
							Near:    &near,
							Far:     &far,
							Current: true,
						},
					},
					{
						ID:   "overview_cam",
						Name: "Castle Overview Camera",
						X:    RoundF32Signed(ovX),
						Y:    RoundF32Signed(ovY),
						PosZ: RoundF32Signed(ovZ),
						RotX: RoundF32Signed(ovPitch),
						RotY: RoundF32Signed(ovYaw),
						Camera: &sceneformat.Camera3DDoc{
							FOV:  &fov,
							Near: &near,
							Far:  &far,
						},
					},
					{
						ID:   "torch_key",
						Name: "Castle Hall Key Light",
						X:    RoundF32Signed(keyPos[0]),
						Y:    RoundF32Signed(keyPos[1]),
						PosZ: RoundF32Signed(keyPos[2]),
						RotX: RoundF32Signed(keyPitch),
						RotY: RoundF32Signed(keyYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     keyColor,
							Intensity: &keyInt,
							Shadows:   true,
							Shadow: sceneformat.ShadowSettings{
								MaxDistance: float32(math.Ceil(radius * 12)),
								Softness:    1.5,
							},
						},
					},
					{
						ID:   "hearth_fill",
						Name: "Hearth Bounce Fill",
						X:    RoundF32Signed(fillPos[0]),
						Y:    RoundF32Signed(fillPos[1]),
						PosZ: RoundF32Signed(fillPos[2]),
						RotX: RoundF32Signed(fillPitch),
						RotY: RoundF32Signed(fillYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     fillColor,
							Intensity: &fillInt,
						},
					},
					{
						ID:   "moon_rim",
						Name: "Citadel Rim Light",
						X:    RoundF32Signed(rimPos[0]),
						Y:    RoundF32Signed(rimPos[1]),
						PosZ: RoundF32Signed(rimPos[2]),
						RotX: RoundF32Signed(rimPitch),
						RotY: RoundF32Signed(rimYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     rimColor,
							Intensity: &rimInt,
						},
					},
					{
						ID:     assetID,
						Name:   title,
						Groups: []string{"castle", rep.Type, rep.Style},
						Model:  modelPath,
					},
				},
			},
		},
	}

	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate castle scene: %w", err)
	}
	return doc, nil
}

// BuildCastleSceneYAML encodes a validated companion NSGo Game v4 .scene.yaml
// for a generated castle asset.
func BuildCastleSceneYAML(modelPath string, rep CastleReport) ([]byte, error) {
	doc, err := BuildCastleSceneDoc(modelPath, rep)
	if err != nil {
		return nil, err
	}
	yamlBytes, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode castle scene: %w", err)
	}
	return yamlBytes, nil
}
