package scenefactory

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

// Supported procedural fine-art auction house and gallery saleroom prop presets for BuildAuction.
const (
	AuctionTypeRostrum        = "auction-rostrum"
	AuctionTypeVelvetPedestal = "velvet-pedestal"
	AuctionTypeEaselFrame     = "easel-frame"
	AuctionTypeBidderSeating  = "bidder-seating"
	AuctionTypePhoneBidDesk   = "phone-bid-desk"
	AuctionTypeCatalogStand   = "catalog-stand"
	AuctionTypeSpotlightArch  = "spotlight-arch"
	AuctionTypeSaleroom       = "auction-saleroom"
)

// Supported material and lighting styles for BuildAuction.
const (
	AuctionStyleLondonCrimson = "london-crimson"
	AuctionStyleParisIvory    = "paris-ivory"
	AuctionStyleGenevaNoir    = "geneva-noir"
	AuctionStyleGildedEmerald = "gilded-emerald"
)

// Defaults for procedural fine-art auction house prop generation.
const (
	DefaultAuctionType  = AuctionTypeRostrum
	DefaultAuctionStyle = AuctionStyleLondonCrimson
	DefaultAuctionSeed  = int64(1)
)

// AuctionTypes returns all 8 supported auction house prop presets in canonical order.
func AuctionTypes() []string {
	return []string{
		AuctionTypeRostrum,
		AuctionTypeVelvetPedestal,
		AuctionTypeEaselFrame,
		AuctionTypeBidderSeating,
		AuctionTypePhoneBidDesk,
		AuctionTypeCatalogStand,
		AuctionTypeSpotlightArch,
		AuctionTypeSaleroom,
	}
}

// AuctionStyles returns all 4 supported auction house styles in canonical order.
func AuctionStyles() []string {
	return []string{
		AuctionStyleLondonCrimson,
		AuctionStyleParisIvory,
		AuctionStyleGenevaNoir,
		AuctionStyleGildedEmerald,
	}
}

// AuctionOptions configures procedural fine-art auction house and gallery saleroom
// prop generation. Generated assets rest flush on y = 0 with deterministic
// geometry, clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type AuctionOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// AuctionReport summarizes a generated procedural auction house prop asset.
type AuctionReport struct {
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

type auctDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func auctDefaultDims(preset string) (auctDefaults, bool) {
	switch preset {
	case AuctionTypeRostrum:
		return auctDefaults{Width: 1.18, Depth: 0.92, Height: 1.48}, true
	case AuctionTypeVelvetPedestal:
		return auctDefaults{Width: 1.56, Depth: 1.24, Height: 1.92}, true
	case AuctionTypeEaselFrame:
		return auctDefaults{Width: 1.24, Depth: 0.98, Height: 2.18}, true
	case AuctionTypeBidderSeating:
		return auctDefaults{Width: 1.88, Depth: 0.68, Height: 0.94}, true
	case AuctionTypePhoneBidDesk:
		return auctDefaults{Width: 2.48, Depth: 0.88, Height: 1.28}, true
	case AuctionTypeCatalogStand:
		return auctDefaults{Width: 0.78, Depth: 0.56, Height: 1.38}, true
	case AuctionTypeSpotlightArch:
		return auctDefaults{Width: 3.60, Depth: 0.96, Height: 3.25}, true
	case AuctionTypeSaleroom:
		return auctDefaults{Width: 7.40, Depth: 6.40, Height: 3.45}, true
	default:
		return auctDefaults{}, false
	}
}

type auctStyleSpec struct {
	mahoganyRGB  [3]float32
	mahoganyRgh  float32
	goldRGB      [3]float32
	goldRgh      float32
	velvetRGB    [3]float32
	velvetRgh    float32
	marbleRGB    [3]float32
	marbleRgh    float32
	brassRGB     [3]float32
	brassRgh     float32
	glassRGB     [3]float32
	parchmentRGB [3]float32
	canvasRGB    [3]float32
	obsidianRGB  [3]float32
	spotRGB      [3]float32
	spotGain     float32
	ledRGB       [3]float32
	ledGain      float32
	skyZenith    string
	skyHorizon   string
	skyGround    string
	fogColor     string
	keyHex       string
	fillHex      string
	ambientHex   string
	keyIntensity float32
	fillInt      float32
	ambientInt   float32
	iblInt       float32
	fogDensity   float32
}

func auctResolveStyle(name string) (string, auctStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultAuctionStyle
	}
	switch s {
	case AuctionStyleLondonCrimson:
		return s, auctStyleSpec{
			mahoganyRGB:  [3]float32{0.20, 0.08, 0.05},
			mahoganyRgh:  0.28,
			goldRGB:      [3]float32{0.88, 0.70, 0.28},
			goldRgh:      0.20,
			velvetRGB:    [3]float32{0.48, 0.06, 0.10},
			velvetRgh:    0.86,
			marbleRGB:    [3]float32{0.91, 0.90, 0.87},
			marbleRgh:    0.18,
			brassRGB:     [3]float32{0.80, 0.66, 0.34},
			brassRgh:     0.26,
			glassRGB:     [3]float32{0.88, 0.94, 0.95},
			parchmentRGB: [3]float32{0.94, 0.90, 0.81},
			canvasRGB:    [3]float32{0.24, 0.32, 0.36},
			obsidianRGB:  [3]float32{0.09, 0.09, 0.10},
			spotRGB:      [3]float32{1.00, 0.88, 0.64},
			spotGain:     4.6,
			ledRGB:       [3]float32{1.00, 0.72, 0.22},
			ledGain:      3.8,
			skyZenith:    "#1e1416",
			skyHorizon:   "#5a3a36",
			skyGround:    "#181012",
			fogColor:     "#3c2828",
			keyHex:       "#ffebb8",
			fillHex:      "#b8c4d8",
			ambientHex:   "#4f3834",
			keyIntensity: 2.35,
			fillInt:      0.92,
			ambientInt:   0.42,
			iblInt:       0.56,
			fogDensity:   0.0018,
		}, nil
	case AuctionStyleParisIvory:
		return s, auctStyleSpec{
			mahoganyRGB:  [3]float32{0.34, 0.20, 0.12},
			mahoganyRgh:  0.32,
			goldRGB:      [3]float32{0.94, 0.78, 0.36},
			goldRgh:      0.18,
			velvetRGB:    [3]float32{0.86, 0.81, 0.71},
			velvetRgh:    0.82,
			marbleRGB:    [3]float32{0.95, 0.93, 0.88},
			marbleRgh:    0.16,
			brassRGB:     [3]float32{0.86, 0.74, 0.44},
			brassRgh:     0.24,
			glassRGB:     [3]float32{0.91, 0.95, 0.96},
			parchmentRGB: [3]float32{0.97, 0.94, 0.88},
			canvasRGB:    [3]float32{0.44, 0.50, 0.46},
			obsidianRGB:  [3]float32{0.15, 0.14, 0.14},
			spotRGB:      [3]float32{1.00, 0.94, 0.78},
			spotGain:     4.2,
			ledRGB:       [3]float32{0.96, 0.82, 0.44},
			ledGain:      3.4,
			skyZenith:    "#4a4640",
			skyHorizon:   "#cfc4b2",
			skyGround:    "#36302a",
			fogColor:     "#a89c8a",
			keyHex:       "#fff6e4",
			fillHex:      "#c8d6e6",
			ambientHex:   "#72685a",
			keyIntensity: 2.55,
			fillInt:      1.05,
			ambientInt:   0.50,
			iblInt:       0.64,
			fogDensity:   0.0014,
		}, nil
	case AuctionStyleGenevaNoir:
		return s, auctStyleSpec{
			mahoganyRGB:  [3]float32{0.11, 0.10, 0.11},
			mahoganyRgh:  0.24,
			goldRGB:      [3]float32{0.84, 0.76, 0.54},
			goldRgh:      0.22,
			velvetRGB:    [3]float32{0.13, 0.14, 0.17},
			velvetRgh:    0.88,
			marbleRGB:    [3]float32{0.84, 0.85, 0.88},
			marbleRgh:    0.14,
			brassRGB:     [3]float32{0.78, 0.74, 0.62},
			brassRgh:     0.22,
			glassRGB:     [3]float32{0.84, 0.90, 0.96},
			parchmentRGB: [3]float32{0.91, 0.91, 0.89},
			canvasRGB:    [3]float32{0.18, 0.24, 0.34},
			obsidianRGB:  [3]float32{0.05, 0.06, 0.07},
			spotRGB:      [3]float32{0.96, 0.95, 0.90},
			spotGain:     5.0,
			ledRGB:       [3]float32{0.40, 0.84, 1.00},
			ledGain:      4.2,
			skyZenith:    "#0e1118",
			skyHorizon:   "#2e3646",
			skyGround:    "#0a0c10",
			fogColor:     "#202632",
			keyHex:       "#eef2fa",
			fillHex:      "#849cbe",
			ambientHex:   "#2e3442",
			keyIntensity: 2.30,
			fillInt:      0.98,
			ambientInt:   0.38,
			iblInt:       0.54,
			fogDensity:   0.0022,
		}, nil
	case AuctionStyleGildedEmerald:
		return s, auctStyleSpec{
			mahoganyRGB:  [3]float32{0.24, 0.10, 0.06},
			mahoganyRgh:  0.26,
			goldRGB:      [3]float32{0.92, 0.72, 0.24},
			goldRgh:      0.19,
			velvetRGB:    [3]float32{0.07, 0.34, 0.22},
			velvetRgh:    0.85,
			marbleRGB:    [3]float32{0.92, 0.91, 0.85},
			marbleRgh:    0.18,
			brassRGB:     [3]float32{0.84, 0.68, 0.30},
			brassRgh:     0.25,
			glassRGB:     [3]float32{0.86, 0.94, 0.91},
			parchmentRGB: [3]float32{0.95, 0.91, 0.80},
			canvasRGB:    [3]float32{0.34, 0.26, 0.18},
			obsidianRGB:  [3]float32{0.08, 0.10, 0.09},
			spotRGB:      [3]float32{1.00, 0.84, 0.52},
			spotGain:     4.8,
			ledRGB:       [3]float32{0.98, 0.76, 0.24},
			ledGain:      4.0,
			skyZenith:    "#10201a",
			skyHorizon:   "#385648",
			skyGround:    "#0e1814",
			fogColor:     "#243a30",
			keyHex:       "#ffe2a8",
			fillHex:      "#98c0b4",
			ambientHex:   "#324a3e",
			keyIntensity: 2.28,
			fillInt:      0.90,
			ambientInt:   0.42,
			iblInt:       0.55,
			fogDensity:   0.0020,
		}, nil
	default:
		return "", auctStyleSpec{}, fmt.Errorf("scene: unsupported auction style %q (want one of: %s)", name, strings.Join(AuctionStyles(), ", "))
	}
}

type auctResolvedOpts struct {
	preset  string
	style   string
	palette auctStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims auctDefaults
	seed    int64
}

func auctIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func auctResolveOptions(opts AuctionOptions) (auctResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultAuctionType
	}
	defs, ok := auctDefaultDims(preset)
	if !ok {
		return auctResolvedOpts{}, fmt.Errorf("scene: unsupported auction type %q (want one of: %s)", opts.Type, strings.Join(AuctionTypes(), ", "))
	}

	styleName, pal, err := auctResolveStyle(opts.Style)
	if err != nil {
		return auctResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !auctIsPosFinite(w) {
		return auctResolvedOpts{}, fmt.Errorf("scene: auction width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !auctIsPosFinite(d) {
		return auctResolvedOpts{}, fmt.Errorf("scene: auction depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !auctIsPosFinite(h) {
		return auctResolvedOpts{}, fmt.Errorf("scene: auction height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultAuctionSeed
	}

	return auctResolvedOpts{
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

// auctRNG is a deterministic xorshift64* PRNG for auction prop generation.
type auctRNG struct {
	state uint64
}

func auctNewRNG(seed int64) *auctRNG {
	s := uint64(seed) ^ 0x41554354494f4e48
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &auctRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *auctRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *auctRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *auctRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// auctMeshBuilder accumulates geometry for one PBR material slot.
type auctMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type auctBuilderSet struct {
	mahogany  auctMeshBuilder
	gold      auctMeshBuilder
	velvet    auctMeshBuilder
	marble    auctMeshBuilder
	brass     auctMeshBuilder
	glass     auctMeshBuilder
	parchment auctMeshBuilder
	canvas    auctMeshBuilder
	obsidian  auctMeshBuilder
	spot      auctMeshBuilder
	led       auctMeshBuilder
}

func (bs *auctBuilderSet) AllBuilders() []*auctMeshBuilder {
	return []*auctMeshBuilder{
		&bs.mahogany,
		&bs.gold,
		&bs.velvet,
		&bs.marble,
		&bs.brass,
		&bs.glass,
		&bs.parchment,
		&bs.canvas,
		&bs.obsidian,
		&bs.spot,
		&bs.led,
	}
}

func auctClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func auctVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func auctVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func auctVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func auctVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func auctVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func auctVecNorm(a [3]float64) [3]float64 {
	l := auctVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func auctToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func auctRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func auctPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *auctMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := auctVecSub(c, a)
	ac := auctVecSub(d, a)
	cr := auctVecCross(ab, ac)
	if auctVecLen(cr) < 1e-12 {
		return
	}
	n := auctVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := auctToVec3(n)
	b.Pos = append(b.Pos, auctToVec3(a), auctToVec3(c), auctToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv, auctPlanarUV(a, n, uvScale), auctPlanarUV(c, n, uvScale), auctPlanarUV(d, n, uvScale))
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *auctMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := auctVecSub(c, a)
	ad := auctVecSub(e, a)
	cr := auctVecCross(ab, ad)
	if auctVecLen(cr) < 1e-12 {
		b.AddTri(a, c, d, uvScale)
		b.AddTri(a, d, e, uvScale)
		return
	}
	n := auctVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := auctToVec3(n)
	b.Pos = append(b.Pos, auctToVec3(a), auctToVec3(c), auctToVec3(d), auctToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		auctPlanarUV(a, n, uvScale),
		auctPlanarUV(c, n, uvScale),
		auctPlanarUV(d, n, uvScale),
		auctPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *auctMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *auctMeshBuilder) AddOrientedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	xform := func(x, y, z float64) [3]float64 {
		return auctVecAdd(center, auctRotEuler([3]float64{x, y, z}, rx, ry, rz))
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

func (b *auctMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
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

		n0 := auctVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := auctVecNorm([3]float64{c1 * nr, ny, s1 * nr})

		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, auctToVec3(p00), auctToVec3(p01), auctToVec3(p11), auctToVec3(p10))
			b.Nrm = append(b.Nrm, auctToVec3(n0), auctToVec3(n0), auctToVec3(n1), auctToVec3(n1))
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

func (b *auctMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	axis := auctVecSub(c, a)
	length := auctVecLen(axis)
	if segs < 3 || length < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	dir := auctVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := auctVecNorm(auctVecCross(ref, dir))
	vAxis := auctVecNorm(auctVecCross(dir, uAxis))

	dr := rBot - rTop
	slopeLen := math.Sqrt(length*length + dr*dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	pt := func(origin [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return auctVecAdd(origin, auctVecAdd(auctVecScale(uAxis, r*ca), auctVecScale(vAxis, r*sa)))
	}
	nrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := auctVecAdd(auctVecScale(uAxis, ca), auctVecScale(vAxis, sa))
		return auctVecNorm(auctVecAdd(auctVecScale(rad, nRadial), auctVecScale(dir, nAxial)))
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
			b.Pos = append(b.Pos, auctToVec3(p00), auctToVec3(p10), auctToVec3(p11), auctToVec3(p01))
			b.Nrm = append(b.Nrm, auctToVec3(n0), auctToVec3(n1), auctToVec3(n1), auctToVec3(n0))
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

func (b *auctMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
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
		return auctVecNorm([3]float64{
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
				b.Pos = append(b.Pos, auctToVec3(p00), auctToVec3(p01), auctToVec3(p11), auctToVec3(p10))
				b.Nrm = append(b.Nrm,
					auctToVec3(nrm(phi0, th0)),
					auctToVec3(nrm(phi0, th1)),
					auctToVec3(nrm(phi1, th1)),
					auctToVec3(nrm(phi1, th0)),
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

func (b *auctMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := auctVecAdd(center, auctRotEuler(lp, rx, ry, rz))
		n := auctVecNorm(auctRotEuler(ln, rx, ry, rz))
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
			b.Pos = append(b.Pos, auctToVec3(p00), auctToVec3(p01), auctToVec3(p11), auctToVec3(p10))
			b.Nrm = append(b.Nrm, auctToVec3(n00), auctToVec3(n01), auctToVec3(n11), auctToVec3(n10))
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

// addCatenaryTube builds a sagging velvet rope or cable between points a and c.
func (b *auctMeshBuilder) AddCatenaryTube(a, c [3]float64, sag, radius float64, steps, segs int) {
	if steps < 4 || segs < 4 || radius < 1e-6 {
		return
	}
	prev := a
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps)
		p := [3]float64{
			a[0] + (c[0]-a[0])*t,
			a[1] + (c[1]-a[1])*t - sag*4.0*t*(1.0-t),
			a[2] + (c[2]-a[2])*t,
		}
		b.AddCylinderBetween(prev, p, radius, radius, segs, i == 1, i == steps)
		prev = p
	}
}

func (b *auctMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := auctVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = auctToVec3(n)
		}
	}
}

func (b *auctMeshBuilder) InternalAppendFrom(src *auctMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := auctVecAdd(offset, auctRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := auctVecNorm(auctRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, auctToVec3(pr))
		b.Nrm = append(b.Nrm, auctToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func auctAppendSet(dst, src *auctBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func auctSetBoundsY(bs *auctBuilderSet) (float64, float64) {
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

// BuildAuction generates a deterministic procedural fine-art auction house or
// gallery saleroom prop asset aligned flush to y = 0 with clean UVs, outward
// unit normals, tangents, and multi-material PBR slots.
func BuildAuction(opts AuctionOptions) (*scenemodel.Built, AuctionReport, error) {
	norm, err := auctResolveOptions(opts)
	if err != nil {
		return nil, AuctionReport{}, err
	}

	rng := auctNewRNG(norm.seed)
	var bs auctBuilderSet

	switch norm.preset {
	case AuctionTypeRostrum:
		auctBuildRostrum(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case AuctionTypeVelvetPedestal:
		auctBuildVelvetPedestal(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case AuctionTypeEaselFrame:
		auctBuildEaselFrame(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case AuctionTypeBidderSeating:
		auctBuildBidderSeating(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case AuctionTypePhoneBidDesk:
		auctBuildPhoneBidDesk(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case AuctionTypeCatalogStand:
		auctBuildCatalogStand(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case AuctionTypeSpotlightArch:
		auctBuildSpotlightArch(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case AuctionTypeSaleroom:
		auctBuildSaleroom(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := auctSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type auctSlot struct {
		name         string
		builder      *auctMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []auctSlot{
		{
			name:      "mahogany_wood",
			builder:   &bs.mahogany,
			color:     math3d.Vec4{X: pal.mahoganyRGB[0], Y: pal.mahoganyRGB[1], Z: pal.mahoganyRGB[2], W: 1.0},
			roughness: pal.mahoganyRgh,
			metallic:  0.03,
		},
		{
			name:      "gilded_gold",
			builder:   &bs.gold,
			color:     math3d.Vec4{X: pal.goldRGB[0], Y: pal.goldRGB[1], Z: pal.goldRGB[2], W: 1.0},
			roughness: pal.goldRgh,
			metallic:  0.94,
		},
		{
			name:      "plush_velvet",
			builder:   &bs.velvet,
			color:     math3d.Vec4{X: pal.velvetRGB[0], Y: pal.velvetRGB[1], Z: pal.velvetRGB[2], W: 1.0},
			roughness: pal.velvetRgh,
			metallic:  0.00,
		},
		{
			name:      "veined_marble",
			builder:   &bs.marble,
			color:     math3d.Vec4{X: pal.marbleRGB[0], Y: pal.marbleRGB[1], Z: pal.marbleRGB[2], W: 1.0},
			roughness: pal.marbleRgh,
			metallic:  0.02,
		},
		{
			name:      "brushed_brass",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: pal.brassRgh,
			metallic:  0.90,
		},
		{
			name:         "vitrine_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.28},
			roughness:    0.04,
			metallic:     0.02,
			transmission: 0.84,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "catalog_parchment",
			builder:   &bs.parchment,
			color:     math3d.Vec4{X: pal.parchmentRGB[0], Y: pal.parchmentRGB[1], Z: pal.parchmentRGB[2], W: 1.0},
			roughness: 0.82,
			metallic:  0.00,
		},
		{
			name:      "canvas_art",
			builder:   &bs.canvas,
			color:     math3d.Vec4{X: pal.canvasRGB[0], Y: pal.canvasRGB[1], Z: pal.canvasRGB[2], W: 1.0},
			roughness: 0.64,
			metallic:  0.02,
		},
		{
			name:      "obsidian_trim",
			builder:   &bs.obsidian,
			color:     math3d.Vec4{X: pal.obsidianRGB[0], Y: pal.obsidianRGB[1], Z: pal.obsidianRGB[2], W: 1.0},
			roughness: 0.22,
			metallic:  0.12,
		},
		{
			name:      "spotlight_glow",
			builder:   &bs.spot,
			color:     math3d.Vec4{X: pal.spotRGB[0], Y: pal.spotRGB[1], Z: pal.spotRGB[2], W: 1.0},
			roughness: 0.10,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.spotRGB[0] * pal.spotGain,
				Y: pal.spotRGB[1] * pal.spotGain,
				Z: pal.spotRGB[2] * pal.spotGain,
			},
		},
		{
			name:      "bid_board_led",
			builder:   &bs.led,
			color:     math3d.Vec4{X: pal.ledRGB[0], Y: pal.ledRGB[1], Z: pal.ledRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.ledRGB[0] * pal.ledGain,
				Y: pal.ledRGB[1] * pal.ledGain,
				Z: pal.ledRGB[2] * pal.ledGain,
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
			return nil, AuctionReport{}, fmt.Errorf("scene: auction %s %s tangents: %w", norm.preset, sl.name, err)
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
			Name:         sl.name,
			BaseColor:    sl.color,
			Roughness:    sl.roughness,
			Metallic:     sl.metallic,
			Emissive:     sl.emissive,
			Transmission: sl.transmission,
			IOR:          sl.ior,
			AlphaMode:    sl.alphaMode,
			DoubleSided:  sl.doubleSided,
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
		return nil, AuctionReport{}, fmt.Errorf("scene: auction %q produced no geometry", norm.preset)
	}

	nodeName := "auction_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, AuctionReport{}, err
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

	report := AuctionReport{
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
// Shared auction house sub-assembly helpers
// -----------------------------------------------------------------------------

// auctAddBidPaddle adds a ceremonial wooden-handled numbered auction bid paddle.
func auctAddBidPaddle(bs *auctBuilderSet, center [3]float64, rx, ry, rz float64) {
	// Paddle face (parchment card framed by a thin mahogany rim).
	bs.mahogany.AddOrientedBox(center, 0.14, 0.012, 0.18, rx, ry, rz)
	faceOff := auctRotEuler([3]float64{0, 0.006, 0}, rx, ry, rz)
	bs.parchment.AddOrientedBox(auctVecAdd(center, faceOff), 0.122, 0.004, 0.162, rx, ry, rz)
	// Decorative dark number bar on the face.
	numOff := auctRotEuler([3]float64{0, 0.009, 0}, rx, ry, rz)
	bs.obsidian.AddOrientedBox(auctVecAdd(center, numOff), 0.064, 0.002, 0.022, rx, ry, rz)
	// Turned mahogany handle with brass ferrule ring.
	hStart := auctVecAdd(center, auctRotEuler([3]float64{0, 0, 0.09}, rx, ry, rz))
	hMid := auctVecAdd(center, auctRotEuler([3]float64{0, 0, 0.11}, rx, ry, rz))
	hEnd := auctVecAdd(center, auctRotEuler([3]float64{0, 0, 0.21}, rx, ry, rz))
	bs.brass.AddCylinderBetween(hStart, hMid, 0.012, 0.012, 10, true, true)
	bs.mahogany.AddCylinderBetween(hMid, hEnd, 0.010, 0.013, 10, true, true)
}

// auctAddGavelAndBlock adds an auctioneer's turned mahogany gavel with brass bands
// resting atop a circular sound block.
func auctAddGavelAndBlock(bs *auctBuilderSet, baseCenter [3]float64, yaw float64) {
	cx, cy, cz := baseCenter[0], baseCenter[1], baseCenter[2]
	// Sound block: stepped mahogany cylinder with obsidian strike inlay and brass trim ring.
	bs.mahogany.AddCylinder(cx, cy, cz, 0.072, 0.068, 0.022, 20, true, true)
	bs.brass.AddCylinder(cx, cy+0.020, cz, 0.069, 0.069, 0.005, 20, false, false)
	bs.obsidian.AddCylinder(cx, cy+0.022, cz, 0.056, 0.056, 0.004, 20, false, true)

	// Gavel resting diagonally across the sound block.
	headCenter := [3]float64{cx + 0.012*math.Cos(yaw), cy + 0.048, cz + 0.012*math.Sin(yaw)}
	headAxis := auctRotEuler([3]float64{0.055, 0, 0}, 0, yaw, 0)
	hA := auctVecSub(headCenter, headAxis)
	hB := auctVecAdd(headCenter, headAxis)
	bs.mahogany.AddCylinderBetween(hA, hB, 0.022, 0.022, 14, true, true)
	// Brass end bands on gavel head.
	bA1 := auctVecAdd(headCenter, auctRotEuler([3]float64{-0.042, 0, 0}, 0, yaw, 0))
	bA2 := auctVecAdd(headCenter, auctRotEuler([3]float64{-0.032, 0, 0}, 0, yaw, 0))
	bs.brass.AddCylinderBetween(bA1, bA2, 0.0235, 0.0235, 14, false, false)
	bB1 := auctVecAdd(headCenter, auctRotEuler([3]float64{0.032, 0, 0}, 0, yaw, 0))
	bB2 := auctVecAdd(headCenter, auctRotEuler([3]float64{0.042, 0, 0}, 0, yaw, 0))
	bs.brass.AddCylinderBetween(bB1, bB2, 0.0235, 0.0235, 14, false, false)
	// Turned gavel handle extending toward +Z.
	handleEnd := auctVecAdd(headCenter, auctRotEuler([3]float64{0, -0.014, 0.21}, 0, yaw, 0))
	bs.mahogany.AddCylinderBetween(headCenter, handleEnd, 0.0085, 0.0115, 10, true, true)
	bs.brass.AddSphere(handleEnd, 0.012, 0.012, 0.012, 6, 10)
}

// auctAddOpenCatalog adds an open fine-art auction catalog with splayed parchment
// pages, mahogany/velvet cover boards, and a ribbon bookmark.
func auctAddOpenCatalog(bs *auctBuilderSet, center [3]float64, w, d, tiltX, yaw float64) {
	// Outer velvet-bound cover boards.
	bs.velvet.AddOrientedBox(center, w, 0.010, d, tiltX, yaw, 0)
	// Left and right slightly canted page blocks.
	lOff := auctRotEuler([3]float64{-w * 0.24, 0.014, 0}, tiltX, yaw, 0)
	rOff := auctRotEuler([3]float64{w * 0.24, 0.014, 0}, tiltX, yaw, 0)
	bs.parchment.AddOrientedBox(auctVecAdd(center, lOff), w*0.46, 0.014, d*0.92, tiltX, yaw, 0.07)
	bs.parchment.AddOrientedBox(auctVecAdd(center, rOff), w*0.46, 0.014, d*0.92, tiltX, yaw, -0.07)
	// Gilded spine crease & ribbon bookmark.
	spineOff := auctRotEuler([3]float64{0, 0.016, 0.02}, tiltX, yaw, 0)
	bs.gold.AddOrientedBox(auctVecAdd(center, spineOff), 0.010, 0.006, d*0.96, tiltX, yaw, 0)
}

// auctAddCatalogStack adds a tidy stack of closed fine-art catalogs.
func auctAddCatalogStack(bs *auctBuilderSet, base [3]float64, count int, w, d, bookH float64, rng *auctRNG) {
	y := base[1]
	for range count {
		yaw := rng.RangeF(-0.08, 0.08)
		ox := rng.RangeF(-0.008, 0.008)
		oz := rng.RangeF(-0.008, 0.008)
		c := [3]float64{base[0] + ox, y + bookH*0.5, base[2] + oz}
		bs.velvet.AddOrientedBox(c, w, bookH, d, 0, yaw, 0)
		bs.parchment.AddOrientedBox([3]float64{c[0], c[1], c[2]}, w*0.93, bookH*0.72, d*0.94, 0, yaw, 0)
		// Gold foil spine strip on -X edge.
		spOff := auctRotEuler([3]float64{-w * 0.49, 0, 0}, 0, yaw, 0)
		bs.gold.AddOrientedBox(auctVecAdd(c, spOff), 0.008, bookH*0.76, d*0.96, 0, yaw, 0)
		y += bookH
	}
}

// auctAddStanchionPost adds a weighted brushed-brass gallery stanchion post with
// a marble base inlay and ball finial.
func auctAddStanchionPost(bs *auctBuilderSet, x, y0, z, height float64) {
	// Weighted dome base.
	bs.brass.AddCylinder(x, y0, z, 0.145, 0.135, 0.028, 18, true, true)
	bs.marble.AddCylinder(x, y0+0.028, z, 0.115, 0.088, 0.032, 18, false, true)
	bs.brass.AddCylinder(x, y0+0.060, z, 0.046, 0.032, 0.026, 14, false, true)
	// Upright shaft.
	shaftTop := y0 + height - 0.075
	bs.brass.AddCylinder(x, y0+0.086, z, 0.020, 0.018, shaftTop-(y0+0.086), 14, false, true)
	// Rope collar ring + ball finial.
	bs.brass.AddTorus([3]float64{x, shaftTop - 0.015, z}, 0.032, 0.007, 14, 6, 0, 0, 0)
	bs.brass.AddSphere([3]float64{x, y0 + height - 0.038, z}, 0.036, 0.038, 0.036, 8, 14)
}

// auctAddTrackSpotlight adds a cylindrical brushed-brass museum track spotlight
// housing with mounting yoke and glowing warm emitter lens aimed toward target.
func auctAddTrackSpotlight(bs *auctBuilderSet, mountPos, targetPos [3]float64) {
	dir := auctVecNorm(auctVecSub(targetPos, mountPos))
	// Yoke stem from track down to lamp pivot.
	pivot := [3]float64{mountPos[0], mountPos[1] - 0.08, mountPos[2]}
	bs.brass.AddCylinderBetween(mountPos, pivot, 0.012, 0.012, 10, true, true)
	bs.brass.AddBox(mountPos[0]-0.03, mountPos[1]-0.022, mountPos[2]-0.022, mountPos[0]+0.03, mountPos[1]+0.010, mountPos[2]+0.022)

	// Cylindrical spotlight can oriented along dir.
	back := auctVecSub(pivot, auctVecScale(dir, 0.08))
	front := auctVecAdd(pivot, auctVecScale(dir, 0.14))
	lensEnd := auctVecAdd(pivot, auctVecScale(dir, 0.155))
	bs.obsidian.AddCylinderBetween(back, front, 0.044, 0.052, 14, true, false)
	bs.brass.AddCylinderBetween(auctVecAdd(pivot, auctVecScale(dir, 0.10)), front, 0.055, 0.056, 14, false, false)
	// Glowing warm lens disk recessed inside bezel.
	bs.spot.AddCylinderBetween(auctVecAdd(pivot, auctVecScale(dir, 0.132)), lensEnd, 0.044, 0.042, 14, true, true)
}

// -----------------------------------------------------------------------------
// Preset 1: auction-rostrum
// -----------------------------------------------------------------------------

func auctBuildRostrum(bs *auctBuilderSet, w, d, h float64, rng *auctRNG) {
	halfW := w * 0.5
	halfD := d * 0.5

	// 1. Two-tier stepped mahogany & marble plinth base with brass edge strip.
	step1H := 0.10
	step2H := 0.08
	bs.mahogany.AddBox(-halfW, 0, -halfD, halfW, step1H, halfD)
	bs.brass.AddBox(-halfW-0.008, step1H-0.016, halfD-0.012, halfW+0.008, step1H, halfD+0.008)
	bs.marble.AddBox(-halfW*0.86, step1H, -halfD*0.82, halfW*0.86, step1H+step2H, halfD*0.82)

	// 2. Main rostrum pedestal cabinet (raised on the plinth, open at -Z for the auctioneer).
	cabBaseY := step1H + step2H
	cabTopY := h * 0.74
	cabW := w * 0.76
	cabD := d * 0.62
	// Front apron wall (+Z) and side wing panels.
	bs.mahogany.AddBox(-cabW*0.5, cabBaseY, cabD*0.5-0.07, cabW*0.5, cabTopY, cabD*0.5)
	bs.mahogany.AddBox(-cabW*0.5, cabBaseY, -cabD*0.5, -cabW*0.5+0.07, cabTopY, cabD*0.5)
	bs.mahogany.AddBox(cabW*0.5-0.07, cabBaseY, -cabD*0.5, cabW*0.5, cabTopY, cabD*0.5)
	// Interior ledger shelf.
	bs.mahogany.AddBox(-cabW*0.44, cabBaseY+0.34, -cabD*0.42, cabW*0.44, cabBaseY+0.38, cabD*0.42)

	// 3. Fluted front corner pilasters, recessed velvet front panel, and gilded house crest.
	for _, sx := range []float64{-1.0, 1.0} {
		px := sx * (cabW*0.5 - 0.055)
		bs.mahogany.AddBox(px-0.065, cabBaseY, cabD*0.5-0.02, px+0.065, cabTopY, cabD*0.5+0.045)
		bs.brass.AddBox(px-0.072, cabBaseY, cabD*0.5-0.02, px+0.072, cabBaseY+0.045, cabD*0.5+0.055)
		bs.brass.AddBox(px-0.072, cabTopY-0.045, cabD*0.5-0.02, px+0.072, cabTopY, cabD*0.5+0.055)
		// Vertical gilded flutes on each pilaster.
		for _, fx := range []float64{-0.025, 0.0, 0.025} {
			bs.gold.AddBox(px+fx-0.006, cabBaseY+0.06, cabD*0.5+0.042, px+fx+0.006, cabTopY-0.06, cabD*0.5+0.052)
		}
	}
	// Recessed velvet centerpiece panel framed in gilded gold.
	panelW := cabW*0.5 - 0.14
	bs.velvet.AddBox(-panelW, cabBaseY+0.09, cabD*0.5-0.005, panelW, cabTopY-0.09, cabD*0.5+0.015)
	bs.gold.AddBox(-panelW-0.02, cabTopY-0.10, cabD*0.5+0.005, panelW+0.02, cabTopY-0.07, cabD*0.5+0.028)
	bs.gold.AddBox(-panelW-0.02, cabBaseY+0.07, cabD*0.5+0.005, panelW+0.02, cabBaseY+0.10, cabD*0.5+0.028)
	bs.gold.AddBox(-panelW-0.02, cabBaseY+0.07, cabD*0.5+0.005, -panelW+0.01, cabTopY-0.07, cabD*0.5+0.028)
	bs.gold.AddBox(panelW-0.01, cabBaseY+0.07, cabD*0.5+0.005, panelW+0.02, cabTopY-0.07, cabD*0.5+0.028)
	// Circular gilded auction house crest emblem in the center.
	crestY := 0.5 * (cabBaseY + cabTopY)
	bs.gold.AddTorus([3]float64{0, crestY, cabD*0.5 + 0.022}, 0.11, 0.016, 20, 8, math.Pi*0.5, 0, 0)
	bs.gold.AddSphere([3]float64{0, crestY, cabD*0.5 + 0.022}, 0.055, 0.055, 0.022, 8, 14)

	// 4. Stepped cornice & sloped auctioneer reading desk with brass book lip.
	bs.mahogany.AddBox(-cabW*0.56, cabTopY, -cabD*0.54, cabW*0.56, cabTopY+0.065, cabD*0.56)
	bs.brass.AddBox(-cabW*0.57, cabTopY+0.055, -cabD*0.55, cabW*0.57, cabTopY+0.075, cabD*0.57)
	deskY := cabTopY + 0.11
	deskTilt := -0.18
	bs.mahogany.AddOrientedBox([3]float64{0, deskY, 0.02}, cabW*1.08, 0.042, cabD*1.06, deskTilt, 0, 0)
	// Plush velvet desk blotter inset.
	bs.velvet.AddOrientedBox([3]float64{0, deskY + 0.023, 0.01}, cabW*0.74, 0.008, cabD*0.72, deskTilt, 0, 0)
	// Brass book-stop lip along lower (-Z) edge of reading desk.
	lipPos := auctVecAdd([3]float64{0, deskY, 0.02}, auctRotEuler([3]float64{0, 0.032, -cabD * 0.48}, deskTilt, 0, 0))
	bs.brass.AddOrientedBox(lipPos, cabW*0.92, 0.026, 0.018, deskTilt, 0, 0)

	// 5. Ceremonial gavel & sound block on the right side of the desk + open ledger on the left.
	gavelYaw := rng.RangeF(-0.35, 0.35)
	auctAddGavelAndBlock(bs, [3]float64{cabW * 0.30, deskY + 0.038, 0.08}, gavelYaw)
	auctAddOpenCatalog(bs, [3]float64{-cabW * 0.14, deskY + 0.026, -0.02}, 0.34, 0.24, deskTilt, rng.RangeF(-0.06, 0.06))

	// 6. Twin gooseneck microphones & brass swan-neck banker's reading lamp with warm glow.
	for _, mx := range []float64{-0.26, 0.26} {
		mBase := [3]float64{mx, deskY + 0.05, cabD * 0.34}
		mMid := [3]float64{mx * 0.92, deskY + 0.22, cabD * 0.24}
		mTip := [3]float64{mx * 0.85, deskY + 0.27, cabD * 0.10}
		bs.brass.AddCylinder(mBase[0], mBase[1]-0.02, mBase[2], 0.022, 0.018, 0.022, 12, true, true)
		bs.obsidian.AddCylinderBetween(mBase, mMid, 0.006, 0.0055, 8, true, true)
		bs.obsidian.AddCylinderBetween(mMid, mTip, 0.0055, 0.005, 8, true, true)
		bs.brass.AddSphere(mTip, 0.014, 0.014, 0.022, 6, 10)
	}

	// Banker's reading lamp centered at the top crest of the desk.
	lampBase := [3]float64{0, deskY + 0.075, cabD * 0.42}
	lampTop := [3]float64{0, h - 0.07, cabD * 0.36}
	bs.brass.AddCylinder(lampBase[0], lampBase[1]-0.02, lampBase[2], 0.032, 0.024, 0.030, 12, true, true)
	bs.brass.AddCylinderBetween(lampBase, lampTop, 0.009, 0.008, 10, true, true)
	// Horizontal brass lamp hood + warm glowing light tube.
	hoodCenter := [3]float64{0, h - 0.055, cabD * 0.29}
	bs.brass.AddCylinderBetween(
		[3]float64{hoodCenter[0] - 0.18, hoodCenter[1], hoodCenter[2]},
		[3]float64{hoodCenter[0] + 0.18, hoodCenter[1], hoodCenter[2]},
		0.028, 0.028, 14, true, true,
	)
	bs.spot.AddCylinderBetween(
		[3]float64{hoodCenter[0] - 0.16, hoodCenter[1] - 0.016, hoodCenter[2] - 0.010},
		[3]float64{hoodCenter[0] + 0.16, hoodCenter[1] - 0.016, hoodCenter[2] - 0.010},
		0.014, 0.014, 12, true, true,
	)
}

// -----------------------------------------------------------------------------
// Preset 2: velvet-pedestal
// -----------------------------------------------------------------------------

func auctBuildVelvetPedestal(bs *auctBuilderSet, w, d, h float64, rng *auctRNG) {
	// 1. Stepped veined white marble plinth + fluted pedestal shaft + cornice cap.
	pedW := 0.62
	pedH := h * 0.56
	bs.marble.AddBox(-pedW*0.60, 0, -pedW*0.60, pedW*0.60, 0.10, pedW*0.60)
	bs.marble.AddBox(-pedW*0.52, 0.10, -pedW*0.52, pedW*0.52, 0.18, pedW*0.52)
	bs.brass.AddBox(-pedW*0.53, 0.175, -pedW*0.53, pedW*0.53, 0.195, pedW*0.53)
	// Main shaft.
	bs.marble.AddBox(-pedW*0.44, 0.195, -pedW*0.44, pedW*0.44, pedH-0.12, pedW*0.44)
	// Subtle vertical brass inlay channels on all four sides.
	for _, s := range []float64{-1.0, 1.0} {
		for _, off := range []float64{-0.12, 0.0, 0.12} {
			bs.brass.AddBox(off-0.008, 0.24, s*(pedW*0.44)-0.006, off+0.008, pedH-0.16, s*(pedW*0.44)+0.006)
			bs.brass.AddBox(s*(pedW*0.44)-0.006, 0.24, off-0.008, s*(pedW*0.44)+0.006, pedH-0.16, off+0.008)
		}
	}
	// Capital cornice.
	bs.marble.AddBox(-pedW*0.52, pedH-0.12, -pedW*0.52, pedW*0.52, pedH-0.04, pedW*0.52)
	bs.marble.AddBox(-pedW*0.58, pedH-0.04, -pedW*0.58, pedW*0.58, pedH, pedW*0.58)

	// 2. Draped plush velvet display cloth & raised cushion pillow on top of the marble capital.
	bs.velvet.AddBox(-pedW*0.59, pedH, -pedW*0.59, pedW*0.59, pedH+0.032, pedW*0.59)
	// Hanging velvet drape valance flaps on all four sides with gold fringe trim.
	valanceDrop := 0.14
	for _, s := range []float64{-1.0, 1.0} {
		bs.velvet.AddBox(-pedW*0.59, pedH-valanceDrop, s*pedW*0.59-0.012, pedW*0.59, pedH+0.025, s*pedW*0.59+0.012)
		bs.gold.AddBox(-pedW*0.59, pedH-valanceDrop-0.018, s*pedW*0.59-0.014, pedW*0.59, pedH-valanceDrop, s*pedW*0.59+0.014)
		bs.velvet.AddBox(s*pedW*0.59-0.012, pedH-valanceDrop, -pedW*0.59, s*pedW*0.59+0.012, pedH+0.025, pedW*0.59)
		bs.gold.AddBox(s*pedW*0.59-0.014, pedH-valanceDrop-0.018, -pedW*0.59, s*pedW*0.59+0.014, pedH-valanceDrop, pedW*0.59)
	}
	// Center velvet pillow cushion with corner gold tassels.
	cushionY := pedH + 0.032
	bs.velvet.AddSphere([3]float64{0, cushionY + 0.038, 0}, 0.21, 0.048, 0.21, 8, 16)
	for _, sx := range []float64{-0.17, 0.17} {
		for _, sz := range []float64{-0.17, 0.17} {
			bs.gold.AddSphere([3]float64{sx, cushionY + 0.022, sz}, 0.022, 0.018, 0.022, 6, 10)
		}
	}

	// 3. Headline gilded fine-art trophy urn / sculpture centered inside the vitrine.
	urnBaseY := cushionY + 0.072
	urnYaw := rng.RangeF(-0.3, 0.3)
	bs.gold.AddCylinder(0, urnBaseY, 0, 0.105, 0.078, 0.042, 18, true, true)
	bs.gold.AddCylinder(0, urnBaseY+0.042, 0, 0.046, 0.034, 0.082, 16, false, true)
	bs.gold.AddSphere([3]float64{0, urnBaseY + 0.225, 0}, 0.142, 0.138, 0.142, 12, 20)
	bs.gold.AddCylinder(0, urnBaseY+0.335, 0, 0.072, 0.112, 0.095, 18, false, true)
	bs.gold.AddTorus([3]float64{0, urnBaseY + 0.432, 0}, 0.112, 0.016, 18, 8, 0, 0, 0)
	// Twin scrolled gold handles on the urn.
	for _, side := range []float64{-1.0, 1.0} {
		hOff := auctRotEuler([3]float64{side * 0.155, urnBaseY + 0.265, 0}, 0, urnYaw, 0)
		bs.gold.AddTorus(hOff, 0.055, 0.012, 14, 6, math.Pi*0.5, urnYaw, 0)
	}
	// Crown finial on urn lid.
	bs.gold.AddSphere([3]float64{0, urnBaseY + 0.475, 0}, 0.072, 0.044, 0.072, 8, 16)
	bs.gold.AddSphere([3]float64{0, urnBaseY + 0.535, 0}, 0.022, 0.028, 0.022, 6, 12)

	// 4. Translucent museum vitrine glass enclosure with slender brushed brass corner rails.
	vitHalf := pedW * 0.54
	vitBot := pedH + 0.028
	vitTop := h - 0.03
	rail := 0.014
	for _, sx := range []float64{-1.0, 1.0} {
		for _, sz := range []float64{-1.0, 1.0} {
			bs.brass.AddBox(sx*vitHalf-rail, vitBot, sz*vitHalf-rail, sx*vitHalf+rail, vitTop, sz*vitHalf+rail)
		}
	}
	// Top and bottom brass vitrine frame bars.
	for _, yBar := range []float64{vitBot, vitTop - rail} {
		bs.brass.AddBox(-vitHalf, yBar, vitHalf-rail, vitHalf, yBar+rail, vitHalf+rail)
		bs.brass.AddBox(-vitHalf, yBar, -vitHalf-rail, vitHalf, yBar+rail, -vitHalf+rail)
		bs.brass.AddBox(vitHalf-rail, yBar, -vitHalf, vitHalf+rail, yBar+rail, vitHalf)
		bs.brass.AddBox(-vitHalf-rail, yBar, -vitHalf, -vitHalf+rail, yBar+rail, vitHalf)
	}
	// Four glass panes + top glass pane.
	gT := 0.008
	bs.glass.AddBox(-vitHalf+rail, vitBot+rail, vitHalf-gT*0.5, vitHalf-rail, vitTop-rail, vitHalf+gT*0.5)
	bs.glass.AddBox(-vitHalf+rail, vitBot+rail, -vitHalf-gT*0.5, vitHalf-rail, vitTop-rail, -vitHalf+gT*0.5)
	bs.glass.AddBox(vitHalf-gT*0.5, vitBot+rail, -vitHalf+rail, vitHalf+gT*0.5, vitTop-rail, vitHalf-rail)
	bs.glass.AddBox(-vitHalf-gT*0.5, vitBot+rail, -vitHalf+rail, -vitHalf+gT*0.5, vitTop-rail, vitHalf-rail)
	bs.glass.AddBox(-vitHalf+rail, vitTop-gT, -vitHalf+rail, vitHalf-rail, vitTop, vitHalf-rail)

	// 5. Flanking brushed brass stanchion posts with draped plush velvet barrier ropes.
	stX := w*0.5 - 0.16
	stZ := d*0.5 - 0.16
	stH := 0.92
	posts := [][2]float64{
		{-stX, stZ},
		{stX, stZ},
		{-stX, -stZ},
		{stX, -stZ},
	}
	for _, p := range posts {
		auctAddStanchionPost(bs, p[0], 0, p[1], stH)
	}
	ropeY := stH - 0.09
	bs.velvet.AddCatenaryTube([3]float64{-stX, ropeY, stZ}, [3]float64{stX, ropeY, stZ}, 0.22, 0.018, 12, 8)
	bs.velvet.AddCatenaryTube([3]float64{-stX, ropeY, -stZ}, [3]float64{-stX, ropeY, stZ}, 0.18, 0.018, 10, 8)
	bs.velvet.AddCatenaryTube([3]float64{stX, ropeY, -stZ}, [3]float64{stX, ropeY, stZ}, 0.18, 0.018, 10, 8)

	// Small brass lot placard on the front marble plinth.
	bs.brass.AddBox(-0.14, 0.34, pedW*0.44, 0.14, 0.44, pedW*0.44+0.016)
	bs.parchment.AddBox(-0.125, 0.352, pedW*0.44+0.014, 0.125, 0.428, pedW*0.44+0.020)
}

// -----------------------------------------------------------------------------
// Preset 3: easel-frame
// -----------------------------------------------------------------------------

func auctBuildEaselFrame(bs *auctBuilderSet, w, d, h float64, rng *auctRNG) {
	// 1. Heavy polished mahogany gallery A-frame display easel.
	legTilt := 0.14
	frontBaseY := 0.0
	frontTopY := h * 0.96
	legSpreadBot := w * 0.38
	legSpreadTop := w * 0.14
	frontBaseZ := d * 0.26
	frontTopZ := -d * 0.02

	// Two angled front legs.
	for _, sx := range []float64{-1.0, 1.0} {
		pBot := [3]float64{sx * legSpreadBot, frontBaseY, frontBaseZ}
		pTop := [3]float64{sx * legSpreadTop, frontTopY, frontTopZ}
		bs.mahogany.AddCylinderBetween(pBot, pTop, 0.032, 0.026, 8, true, true)
		// Brass foot ferrule.
		fTop := auctVecAdd(pBot, auctVecScale(auctVecNorm(auctVecSub(pTop, pBot)), 0.07))
		bs.brass.AddCylinderBetween(pBot, fTop, 0.035, 0.033, 8, true, true)
	}
	// Rear articulated support strut & brass hinge chain.
	rearBot := [3]float64{0, 0, -d * 0.46}
	rearTop := [3]float64{0, frontTopY - 0.04, frontTopZ - 0.02}
	bs.mahogany.AddCylinderBetween(rearBot, rearTop, 0.030, 0.025, 8, true, true)
	bs.brass.AddCylinderBetween(rearBot, auctVecAdd(rearBot, auctVecScale(auctVecNorm(auctVecSub(rearTop, rearBot)), 0.07)), 0.034, 0.032, 8, true, true)
	// Top brass hinge crown joining all three legs.
	bs.mahogany.AddBox(-legSpreadTop-0.06, frontTopY-0.06, frontTopZ-0.04, legSpreadTop+0.06, frontTopY+0.03, frontTopZ+0.04)
	bs.brass.AddCylinderBetween([3]float64{-legSpreadTop - 0.07, frontTopY - 0.015, frontTopZ}, [3]float64{legSpreadTop + 0.07, frontTopY - 0.015, frontTopZ}, 0.018, 0.018, 12, true, true)

	// Center mast with brass ratchet height-adjuster teeth + crossbars.
	mastBot := [3]float64{0, 0.24, frontBaseZ - 0.03}
	mastTop := [3]float64{0, frontTopY - 0.04, frontTopZ}
	bs.mahogany.AddCylinderBetween(mastBot, mastTop, 0.026, 0.024, 8, true, true)
	bs.brass.AddCylinderBetween([3]float64{0, 0.34, frontBaseZ - 0.01}, [3]float64{0, frontTopY - 0.16, frontTopZ + 0.02}, 0.008, 0.008, 8, true, true)
	// Lower horizontal stabilizer stretcher & brass rear tie-bar.
	bs.mahogany.AddBox(-legSpreadBot*0.86, 0.26, frontBaseZ-0.06, legSpreadBot*0.86, 0.32, frontBaseZ-0.01)
	bs.brass.AddCylinderBetween([3]float64{0, 0.30, frontBaseZ - 0.04}, [3]float64{0, 0.30, -d * 0.34}, 0.009, 0.009, 8, true, true)

	// Painting support ledge shelf with velvet lining & brass lot plaque.
	shelfY := h * 0.34
	shelfZ := frontBaseZ - (shelfY/frontTopY)*(frontBaseZ-frontTopZ) + 0.06
	bs.mahogany.AddOrientedBox([3]float64{0, shelfY, shelfZ}, w*0.86, 0.055, 0.12, -legTilt, 0, 0)
	bs.velvet.AddOrientedBox([3]float64{0, shelfY + 0.028, shelfZ}, w*0.82, 0.010, 0.095, -legTilt, 0, 0)
	bs.brass.AddOrientedBox([3]float64{0, shelfY - 0.004, shelfZ + 0.062}, 0.22, 0.042, 0.010, -legTilt, 0, 0)
	bs.parchment.AddOrientedBox([3]float64{0, shelfY - 0.004, shelfZ + 0.068}, 0.19, 0.030, 0.004, -legTilt, 0, 0)

	// 2. Grand ornate gilded gold baroque picture frame resting on the easel ledge.
	frameW := w * 0.92
	frameH := h * 0.56
	frameCenter := [3]float64{
		0,
		shelfY + 0.04 + frameH*0.5*math.Cos(legTilt),
		shelfZ - frameH*0.5*math.Sin(legTilt) + 0.01,
	}
	fBorder := 0.105
	fThick := 0.068

	// Outer gilded frame rails (top, bottom, left, right) + stepped inner cove molding.
	addFrameBar := func(lx, ly, lz, sx, sy, sz float64, bld *auctMeshBuilder) {
		p := auctVecAdd(frameCenter, auctRotEuler([3]float64{lx, ly, lz}, -legTilt, 0, 0))
		bld.AddOrientedBox(p, sx, sy, sz, -legTilt, 0, 0)
	}
	// Outer baroque profile.
	addFrameBar(0, frameH*0.5-fBorder*0.5, 0, frameW, fBorder, fThick, &bs.gold)
	addFrameBar(0, -frameH*0.5+fBorder*0.5, 0, frameW, fBorder, fThick, &bs.gold)
	addFrameBar(-frameW*0.5+fBorder*0.5, 0, 0, fBorder, frameH-2*fBorder, fThick, &bs.gold)
	addFrameBar(frameW*0.5-fBorder*0.5, 0, 0, fBorder, frameH-2*fBorder, fThick, &bs.gold)
	// Raised outer beaded ridge.
	addFrameBar(0, frameH*0.5-0.016, fThick*0.42, frameW+0.02, 0.028, 0.028, &bs.gold)
	addFrameBar(0, -frameH*0.5+0.016, fThick*0.42, frameW+0.02, 0.028, 0.028, &bs.gold)
	addFrameBar(-frameW*0.5+0.016, 0, fThick*0.42, 0.028, frameH+0.02, 0.028, &bs.gold)
	addFrameBar(frameW*0.5-0.016, 0, fThick*0.42, 0.028, frameH+0.02, 0.028, &bs.gold)
	// Recessed velvet liner bevel inside the gilded frame.
	innerW := frameW - 2*fBorder
	innerH := frameH - 2*fBorder
	addFrameBar(0, innerH*0.5-0.014, 0.010, innerW, 0.028, 0.032, &bs.velvet)
	addFrameBar(0, -innerH*0.5+0.014, 0.010, innerW, 0.028, 0.032, &bs.velvet)
	addFrameBar(-innerW*0.5+0.014, 0, 0.010, 0.028, innerH, 0.032, &bs.velvet)
	addFrameBar(innerW*0.5-0.014, 0, 0.010, 0.028, innerH, 0.032, &bs.velvet)
	// Ornate baroque corner flourishes.
	for _, sx := range []float64{-1.0, 1.0} {
		for _, sy := range []float64{-1.0, 1.0} {
			cp := auctVecAdd(frameCenter, auctRotEuler([3]float64{sx * (frameW*0.5 - 0.04), sy * (frameH*0.5 - 0.04), fThick * 0.52}, -legTilt, 0, 0))
			bs.gold.AddSphere(cp, 0.042, 0.042, 0.022, 6, 10)
		}
	}

	// 3. Stretched oil-on-canvas fine-art painting with subtle relief composition.
	addFrameBar(0, 0, -0.012, innerW+0.02, innerH+0.02, 0.024, &bs.mahogany)
	addFrameBar(0, 0, 0.006, innerW-0.04, innerH-0.04, 0.012, &bs.canvas)
	// Abstract gilded horizon / impasto highlight motif on the canvas (seed-varied).
	motifX := rng.RangeF(-0.08, 0.08)
	motifY := rng.RangeF(-0.06, 0.10)
	addFrameBar(motifX, motifY-0.12, 0.014, (innerW-0.14)*0.78, innerH*0.26, 0.006, &bs.parchment)
	addFrameBar(-motifX*0.6, motifY+0.14, 0.015, (innerW-0.18)*0.42, innerH*0.22, 0.006, &bs.gold)

	// 4. Mounted brushed-brass museum picture-light bar with glowing warm emitter at top of frame.
	barAnchor := auctVecAdd(frameCenter, auctRotEuler([3]float64{0, frameH * 0.5, -0.01}, -legTilt, 0, 0))
	barFront := auctVecAdd(frameCenter, auctRotEuler([3]float64{0, frameH*0.5 + 0.08, 0.16}, -legTilt, 0, 0))
	for _, bx := range []float64{-0.14, 0.14} {
		p0 := auctVecAdd(barAnchor, [3]float64{bx, 0, 0})
		p1 := auctVecAdd(barFront, [3]float64{bx, 0, 0})
		bs.brass.AddCylinderBetween(p0, p1, 0.008, 0.008, 8, true, true)
	}
	bs.brass.AddCylinderBetween(
		auctVecAdd(barFront, [3]float64{-0.26, 0, 0}),
		auctVecAdd(barFront, [3]float64{0.26, 0, 0}),
		0.022, 0.022, 12, true, true,
	)
	bs.spot.AddCylinderBetween(
		auctVecAdd(barFront, [3]float64{-0.24, -0.014, -0.008}),
		auctVecAdd(barFront, [3]float64{0.24, -0.014, -0.008}),
		0.012, 0.012, 10, true, true,
	)
}

// -----------------------------------------------------------------------------
// Preset 4: bidder-seating
// -----------------------------------------------------------------------------

func auctAddSingleChair(bs *auctBuilderSet, cx, cz, chairW, chairD, chairH float64) {
	seatY := chairH * 0.48
	hw := chairW * 0.46
	hd := chairD * 0.42

	// 1. Four tapered mahogany legs with brass sabots (feet ferrules).
	legCoords := [][2]float64{
		{-hw + 0.03, hd - 0.03},
		{hw - 0.03, hd - 0.03},
		{-hw + 0.03, -hd + 0.03},
		{hw - 0.03, -hd + 0.03},
	}
	for _, lc := range legCoords {
		bs.mahogany.AddCylinder(cx+lc[0], 0.04, cz+lc[1], 0.018, 0.025, seatY-0.04, 10, true, true)
		bs.brass.AddCylinder(cx+lc[0], 0, cz+lc[1], 0.016, 0.019, 0.045, 10, true, true)
	}

	// 2. Mahogany seat apron frame + plush velvet seat cushion.
	bs.mahogany.AddBox(cx-hw, seatY-0.055, cz-hd, cx+hw, seatY, cz+hd)
	bs.velvet.AddBox(cx-hw+0.015, seatY, cz-hd+0.015, cx+hw-0.015, seatY+0.068, cz+hd-0.015)
	// Crowned cushion top.
	bs.velvet.AddSphere([3]float64{cx, seatY + 0.062, cz}, hw*0.92, 0.026, hd*0.92, 6, 14)

	// 3. Curved mahogany armrests with velvet elbow pads.
	armY := seatY + 0.21
	for _, sx := range []float64{-1.0, 1.0} {
		ax := cx + sx*(hw-0.025)
		bs.mahogany.AddCylinder(ax, seatY, cz+hd-0.06, 0.016, 0.018, armY-seatY, 8, true, true)
		bs.mahogany.AddBox(ax-0.022, armY-0.018, cz-hd+0.02, ax+0.022, armY+0.012, cz+hd-0.02)
		bs.velvet.AddBox(ax-0.018, armY+0.010, cz-hd+0.08, ax+0.018, armY+0.024, cz+hd-0.08)
	}

	// 4. Oval medallion backrest frame (mahogany stiles + top rail + plush velvet upholstery + brass studs).
	backZ := cz - hd + 0.035
	bs.mahogany.AddCylinderBetween([3]float64{cx - hw + 0.03, seatY, backZ}, [3]float64{cx - hw + 0.04, chairH - 0.06, backZ - 0.04}, 0.022, 0.020, 10, true, true)
	bs.mahogany.AddCylinderBetween([3]float64{cx + hw - 0.03, seatY, backZ}, [3]float64{cx + hw - 0.04, chairH - 0.06, backZ - 0.04}, 0.022, 0.020, 10, true, true)
	bs.mahogany.AddOrientedBox([3]float64{cx, chairH - 0.035, backZ - 0.04}, chairW*0.86, 0.055, 0.038, -0.08, 0, 0)
	// Velvet medallion cushion.
	medCenter := [3]float64{cx, 0.5*(seatY+chairH) + 0.03, backZ - 0.01}
	bs.velvet.AddSphere(medCenter, hw*0.74, (chairH-seatY)*0.40, 0.042, 8, 16)
	// Decorative brass backrest medallion studs.
	for i := range 8 {
		ang := 2.0 * math.Pi * float64(i) / 8.0
		sx := medCenter[0] + hw*0.66*math.Cos(ang)
		sy := medCenter[1] + (chairH-seatY)*0.34*math.Sin(ang)
		bs.brass.AddSphere([3]float64{sx, sy, medCenter[2] + 0.036}, 0.008, 0.008, 0.006, 4, 6)
	}
}

func auctBuildBidderSeating(bs *auctBuilderSet, w, d, h float64, rng *auctRNG) {
	// Row of 3 linked fine-art saleroom bidder chairs with brass ganging clips.
	chairCount := 3
	gap := 0.05
	chairW := (w - float64(chairCount-1)*gap) / float64(chairCount)
	startX := -w*0.5 + chairW*0.5

	for i := range chairCount {
		cx := startX + float64(i)*(chairW+gap)
		auctAddSingleChair(bs, cx, 0, chairW, d, h)
		if i < chairCount-1 {
			// Brass floor-level & seat-level chair ganging connector clips.
			midX := cx + chairW*0.5 + gap*0.5
			bs.brass.AddBox(midX-0.055, 0.16, -d*0.26, midX+0.055, 0.185, -d*0.22)
			bs.brass.AddBox(midX-0.055, h*0.44, -d*0.26, midX+0.055, h*0.465, -d*0.22)
		}
	}

	// Resting auction bid paddle on the right chair + closed auction catalog on the left chair.
	seatTopY := h*0.48 + 0.088
	auctAddBidPaddle(bs, [3]float64{startX + 2*(chairW+gap) + 0.02, seatTopY, 0.02}, 0, rng.RangeF(-0.45, 0.35), 0)
	auctAddCatalogStack(bs, [3]float64{startX - 0.02, seatTopY - 0.004, 0.03}, 1, 0.22, 0.28, 0.018, rng)
}

// -----------------------------------------------------------------------------
// Preset 5: phone-bid-desk
// -----------------------------------------------------------------------------

func auctBuildPhoneBidDesk(bs *auctBuilderSet, w, d, h float64, rng *auctRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	deskH := h * 0.62

	// 1. Long 3-station mahogany telephone-bidding specialist desk with brass kickplate.
	bs.mahogany.AddBox(-halfW, 0, -halfD, halfW, deskH-0.04, halfD)
	// Brass kickplate along front (+Z) and side bases.
	bs.brass.AddBox(-halfW-0.006, 0, halfD-0.010, halfW+0.006, 0.085, halfD+0.008)
	// Front decorative mahogany wainscoting panels + brass trim frames (3 bays).
	bayW := w / 3.0
	for i := range 3 {
		bx := -halfW + (float64(i)+0.5)*bayW
		bs.velvet.AddBox(bx-bayW*0.38, 0.16, halfD-0.005, bx+bayW*0.38, deskH-0.14, halfD+0.012)
		bs.brass.AddBox(bx-bayW*0.39, 0.14, halfD+0.004, bx+bayW*0.39, 0.165, halfD+0.020)
		bs.brass.AddBox(bx-bayW*0.39, deskH-0.145, halfD+0.004, bx+bayW*0.39, deskH-0.12, halfD+0.020)
	}
	// Polished overhanging desktop slab.
	bs.mahogany.AddBox(-halfW-0.04, deskH-0.04, -halfD-0.04, halfW+0.04, deskH, halfD+0.05)

	// 2. Front modesty riser + 4 acoustic velvet-lined mahogany privacy dividers between the 3 stations.
	riserH := h * 0.90
	bs.mahogany.AddBox(-halfW-0.02, deskH, halfD-0.05, halfW+0.02, riserH, halfD+0.02)
	bs.brass.AddBox(-halfW-0.03, riserH, halfD-0.055, halfW+0.03, riserH+0.022, halfD+0.025)
	for i := range 4 {
		dx := -halfW + float64(i)*bayW
		bs.mahogany.AddBox(dx-0.024, deskH, -halfD+0.06, dx+0.024, riserH-0.04, halfD-0.02)
		// Velvet acoustic absorber inlays on divider faces.
		bs.velvet.AddBox(dx-0.028, deskH+0.04, -halfD+0.12, dx+0.028, riserH-0.08, halfD-0.08)
	}

	// 3. Per-station specialist equipment: telephone console + handset, open ledger, bid paddle, banker's lamp.
	for i := range 3 {
		bx := -halfW + (float64(i)+0.5)*bayW
		// Telephone base & angled keypad console on the left of each bay.
		tx := bx - bayW*0.24
		tz := 0.04
		bs.obsidian.AddBox(tx-0.09, deskH, tz-0.11, tx+0.09, deskH+0.055, tz+0.11)
		bs.brass.AddBox(tx-0.065, deskH+0.055, tz-0.06, tx+0.065, deskH+0.066, tz+0.06)
		// Handset resting across cradle.
		bs.obsidian.AddCylinderBetween([3]float64{tx - 0.09, deskH + 0.082, tz - 0.05}, [3]float64{tx - 0.09, deskH + 0.082, tz + 0.07}, 0.015, 0.015, 10, true, true)
		bs.obsidian.AddSphere([3]float64{tx - 0.09, deskH + 0.072, tz - 0.065}, 0.026, 0.022, 0.026, 6, 10)
		bs.obsidian.AddSphere([3]float64{tx - 0.09, deskH + 0.072, tz + 0.085}, 0.026, 0.022, 0.026, 6, 10)

		// Open bidding catalog ledger in the center of each station.
		auctAddOpenCatalog(bs, [3]float64{bx + 0.04, deskH + 0.008, -0.06}, 0.30, 0.22, 0, rng.RangeF(-0.08, 0.08))

		// Numbered bid paddle leaning on the right side of each bay.
		auctAddBidPaddle(bs, [3]float64{bx + bayW*0.30, deskH + 0.012, 0.02}, 0, rng.RangeF(-0.3, 0.3), 0)

		// Compact brass desk lamp clipped to the top of the front riser.
		lampX := bx
		bs.brass.AddCylinder(lampX, riserH+0.02, halfD-0.02, 0.014, 0.012, 0.10, 10, true, true)
		bs.brass.AddCylinderBetween([3]float64{lampX - 0.11, riserH + 0.12, halfD - 0.05}, [3]float64{lampX + 0.11, riserH + 0.12, halfD - 0.05}, 0.022, 0.022, 12, true, true)
		bs.spot.AddCylinderBetween([3]float64{lampX - 0.095, riserH + 0.106, halfD - 0.06}, [3]float64{lampX + 0.095, riserH + 0.106, halfD - 0.06}, 0.011, 0.011, 10, true, true)
	}

	// 4. Front glowing digital bid-status ticker strip embedded along the riser facade (+Z).
	tickerH := 0.10
	tickerY := deskH + 0.12
	bs.obsidian.AddBox(-halfW*0.84, tickerY, halfD+0.015, halfW*0.84, tickerY+tickerH, halfD+0.042)
	bs.brass.AddBox(-halfW*0.85, tickerY-0.012, halfD+0.012, halfW*0.85, tickerY, halfD+0.048)
	bs.brass.AddBox(-halfW*0.85, tickerY+tickerH, halfD+0.012, halfW*0.85, tickerY+tickerH+0.012, halfD+0.048)
	// Segmented glowing LED readout bars across the ticker.
	for i := range 9 {
		lx := -halfW*0.74 + float64(i)*(halfW*1.48/8.0)
		barW := 0.07 + 0.04*rng.Unit()
		bs.led.AddBox(lx-barW*0.5, tickerY+0.026, halfD+0.038, lx+barW*0.5, tickerY+tickerH-0.026, halfD+0.048)
	}
}

// -----------------------------------------------------------------------------
// Preset 6: catalog-stand
// -----------------------------------------------------------------------------

func auctBuildCatalogStand(bs *auctBuilderSet, w, d, h float64, rng *auctRNG) {
	halfW := w * 0.5
	halfD := d * 0.5

	// 1. Weighted veined marble stepped plinth with brass edge trim.
	bs.marble.AddBox(-halfW*0.86, 0, -halfD*0.86, halfW*0.86, 0.075, halfD*0.86)
	bs.brass.AddBox(-halfW*0.76, 0.075, -halfD*0.76, halfW*0.76, 0.105, halfD*0.76)

	// 2. Twin mahogany upright columns with brass collars and lower brochure rack.
	colTopY := h * 0.78
	for _, sx := range []float64{-1.0, 1.0} {
		cx := sx * (halfW * 0.68)
		bs.mahogany.AddBox(cx-0.038, 0.105, -0.055, cx+0.038, colTopY, 0.055)
		bs.brass.AddBox(cx-0.044, 0.105, -0.062, cx+0.044, 0.155, 0.062)
		bs.brass.AddBox(cx-0.044, colTopY-0.045, -0.062, cx+0.044, colTopY, 0.062)
	}

	// Lower tiered mahogany & brass brochure shelf stocked with fine-art catalogs and spare bid paddles.
	shelf1Y := h * 0.34
	bs.mahogany.AddBox(-halfW*0.74, shelf1Y, -halfD*0.58, halfW*0.74, shelf1Y+0.032, halfD*0.58)
	bs.brass.AddCylinderBetween([3]float64{-halfW * 0.68, shelf1Y + 0.09, halfD * 0.52}, [3]float64{halfW * 0.68, shelf1Y + 0.09, halfD * 0.52}, 0.008, 0.008, 8, true, true)
	auctAddCatalogStack(bs, [3]float64{-halfW * 0.28, shelf1Y + 0.032, 0}, 5, 0.24, 0.30, 0.018, rng)
	auctAddCatalogStack(bs, [3]float64{halfW * 0.28, shelf1Y + 0.032, 0}, 4, 0.24, 0.30, 0.018, rng)

	// Mid rack with upright bid paddles.
	shelf2Y := h * 0.56
	bs.mahogany.AddBox(-halfW*0.70, shelf2Y, -halfD*0.44, halfW*0.70, shelf2Y+0.028, halfD*0.44)
	for i := range 3 {
		px := -0.18 + float64(i)*0.18
		auctAddBidPaddle(bs, [3]float64{px, shelf2Y + 0.034, 0.02}, 0, rng.RangeF(-0.18, 0.18), 0)
	}

	// 3. Sloped top display lectern holding an open gilded-edge fine-art auction catalog.
	lecternY := colTopY + 0.04
	tilt := 0.26
	bs.mahogany.AddOrientedBox([3]float64{0, lecternY, 0.02}, w*0.94, 0.036, d*0.86, tilt, 0, 0)
	bs.velvet.AddOrientedBox([3]float64{0, lecternY + 0.020, 0.02}, w*0.84, 0.008, d*0.74, tilt, 0, 0)
	// Brass lip at the front (+Z) bottom edge of the sloped lectern.
	lipPos := auctVecAdd([3]float64{0, lecternY, 0.02}, auctRotEuler([3]float64{0, 0.028, d * 0.40}, tilt, 0, 0))
	bs.brass.AddOrientedBox(lipPos, w*0.88, 0.024, 0.016, tilt, 0, 0)
	auctAddOpenCatalog(bs, [3]float64{0, lecternY + 0.028, 0.01}, 0.44, 0.30, tilt, 0)

	// 4. Elevated lot-preview placard frame & miniature brass clip lamp at the top crest.
	placBaseY := lecternY + 0.10
	bs.brass.AddCylinder(-0.18, placBaseY-0.02, -d*0.32, 0.010, 0.010, 0.18, 8, true, true)
	bs.brass.AddCylinder(0.18, placBaseY-0.02, -d*0.32, 0.010, 0.010, 0.18, 8, true, true)
	bs.gold.AddBox(-0.26, placBaseY+0.04, -d*0.34, 0.26, h-0.04, -d*0.30)
	bs.parchment.AddBox(-0.23, placBaseY+0.065, -d*0.305, 0.23, h-0.065, -d*0.292)
	// Small glowing brass clip lamp illuminating the open catalog.
	lampPos := [3]float64{0, h - 0.02, -d*0.30 + 0.10}
	bs.brass.AddCylinderBetween([3]float64{0, h - 0.04, -d * 0.32}, lampPos, 0.008, 0.008, 8, true, true)
	bs.brass.AddCylinderBetween([3]float64{-0.10, lampPos[1], lampPos[2]}, [3]float64{0.10, lampPos[1], lampPos[2]}, 0.018, 0.018, 10, true, true)
	bs.spot.AddCylinderBetween([3]float64{-0.085, lampPos[1] - 0.012, lampPos[2]}, [3]float64{0.085, lampPos[1] - 0.012, lampPos[2]}, 0.010, 0.010, 10, true, true)
}

// -----------------------------------------------------------------------------
// Preset 7: spotlight-arch
// -----------------------------------------------------------------------------

func auctBuildSpotlightArch(bs *auctBuilderSet, w, d, h float64, rng *auctRNG) {
	halfW := w * 0.5
	pierW := 0.42
	pierD := d * 0.62
	archSpringY := h * 0.72

	// 1. Twin veined marble & mahogany architectural flanking piers with gilded capitals.
	for _, sx := range []float64{-1.0, 1.0} {
		px := sx * (halfW - pierW*0.5)
		// Stepped marble plinth.
		bs.marble.AddBox(px-pierW*0.62, 0, -pierD*0.64, px+pierW*0.62, 0.16, pierD*0.64)
		bs.marble.AddBox(px-pierW*0.52, 0.16, -pierD*0.54, px+pierW*0.52, 0.28, pierD*0.54)
		bs.brass.AddBox(px-pierW*0.54, 0.27, -pierD*0.56, px+pierW*0.54, 0.30, pierD*0.56)
		// Main pier shaft (mahogany core clad with marble pilasters & recessed velvet accent panels).
		bs.mahogany.AddBox(px-pierW*0.44, 0.30, -pierD*0.44, px+pierW*0.44, archSpringY, pierD*0.44)
		bs.velvet.AddBox(px-pierW*0.26, 0.44, pierD*0.44-0.008, px+pierW*0.26, archSpringY-0.14, pierD*0.44+0.012)
		bs.gold.AddBox(px-pierW*0.28, 0.42, pierD*0.44, px+pierW*0.28, 0.45, pierD*0.44+0.022)
		bs.gold.AddBox(px-pierW*0.28, archSpringY-0.15, pierD*0.44, px+pierW*0.28, archSpringY-0.12, pierD*0.44+0.022)
		// Gilded capital cornice.
		bs.marble.AddBox(px-pierW*0.56, archSpringY, -pierD*0.56, px+pierW*0.56, archSpringY+0.12, pierD*0.56)
		bs.gold.AddBox(px-pierW*0.60, archSpringY+0.12, -pierD*0.60, px+pierW*0.60, archSpringY+0.18, pierD*0.60)
	}

	// 2. Sweeping overhead arched mahogany & gilded proscenium beam + top entablature cornice.
	beamY0 := archSpringY + 0.18
	beamTop := h - 0.10
	bs.mahogany.AddBox(-halfW-0.08, beamY0+0.26, -pierD*0.52, halfW+0.08, beamTop, pierD*0.52)
	bs.gold.AddBox(-halfW-0.12, beamTop, -pierD*0.58, halfW+0.12, h, pierD*0.58)
	bs.brass.AddBox(-halfW-0.06, beamY0+0.24, -pierD*0.54, halfW+0.06, beamY0+0.28, pierD*0.54)

	// Segmented curved arch soffit ribs spanning between the two piers.
	archSpan := (halfW - pierW) * 2.0
	archSteps := 14
	archRise := 0.34
	for i := range archSteps {
		t0 := float64(i) / float64(archSteps)
		t1 := float64(i+1) / float64(archSteps)
		x0 := -archSpan*0.5 + archSpan*t0
		x1 := -archSpan*0.5 + archSpan*t1
		y0 := beamY0 + archRise*math.Sin(math.Pi*t0)
		y1 := beamY0 + archRise*math.Sin(math.Pi*t1)
		p0 := [3]float64{x0, y0, 0}
		p1 := [3]float64{x1, y1, 0}
		bs.gold.AddCylinderBetween(
			[3]float64{p0[0], p0[1], pierD * 0.42},
			[3]float64{p1[0], p1[1], pierD * 0.42},
			0.034, 0.034, 8, true, true,
		)
		bs.gold.AddCylinderBetween(
			[3]float64{p0[0], p0[1], -pierD * 0.42},
			[3]float64{p1[0], p1[1], -pierD * 0.42},
			0.034, 0.034, 8, true, true,
		)
		bs.mahogany.AddCylinderBetween(p0, p1, 0.048, 0.048, 8, true, true)
	}

	// 3. Suspended brass museum spotlight track rail + 5 aimed track spotlights with glowing lenses.
	trackY := beamY0 + 0.14
	trackZ := pierD*0.5 + 0.18
	bs.brass.AddCylinderBetween([3]float64{-archSpan * 0.46, trackY, trackZ}, [3]float64{archSpan * 0.46, trackY, trackZ}, 0.018, 0.018, 10, true, true)
	// Cantilever support arms back to the entablature.
	for _, sx := range []float64{-archSpan * 0.40, 0, archSpan * 0.40} {
		bs.brass.AddCylinderBetween([3]float64{sx, trackY + 0.14, pierD * 0.45}, [3]float64{sx, trackY, trackZ}, 0.012, 0.012, 8, true, true)
	}
	spotCount := 5
	for i := range spotCount {
		frac := (float64(i) / float64(spotCount-1)) - 0.5
		sx := frac * archSpan * 0.78
		targetX := sx * 0.55
		targetZ := -0.35 + rng.RangeF(-0.12, 0.12)
		auctAddTrackSpotlight(bs, [3]float64{sx, trackY, trackZ}, [3]float64{targetX, 1.10, targetZ})
	}

	// 4. Overhead illuminated digital bid board centered on the front entablature (+Z).
	boardW := min(1.56, archSpan*0.64)
	boardH := 0.36
	boardY0 := beamY0 + 0.32
	boardZ := pierD*0.52 + 0.02
	bs.obsidian.AddBox(-boardW*0.5, boardY0, boardZ, boardW*0.5, boardY0+boardH, boardZ+0.055)
	// Gilded bezel frame around the bid board.
	bs.gold.AddBox(-boardW*0.5-0.025, boardY0-0.02, boardZ-0.005, boardW*0.5+0.025, boardY0+0.006, boardZ+0.065)
	bs.gold.AddBox(-boardW*0.5-0.025, boardY0+boardH-0.006, boardZ-0.005, boardW*0.5+0.025, boardY0+boardH+0.02, boardZ+0.065)
	bs.gold.AddBox(-boardW*0.5-0.025, boardY0, boardZ-0.005, -boardW*0.5+0.006, boardY0+boardH, boardZ+0.065)
	bs.gold.AddBox(boardW*0.5-0.006, boardY0, boardZ-0.005, boardW*0.5+0.025, boardY0+boardH, boardZ+0.065)
	// Translucent protective glass over the digital display.
	bs.glass.AddBox(-boardW*0.48, boardY0+0.015, boardZ+0.054, boardW*0.48, boardY0+boardH-0.015, boardZ+0.062)
	// Glowing multi-currency LED bid rows (USD / EUR / GBP / CHF readout segments).
	for row := range 3 {
		ry := boardY0 + 0.055 + float64(row)*0.105
		for col := range 4 {
			rx := -boardW*0.36 + float64(col)*(boardW*0.24)
			segW := 0.14 + 0.05*rng.Unit()
			bs.led.AddBox(rx-segW*0.5, ry, boardZ+0.044, rx+segW*0.5, ry+0.042, boardZ+0.053)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 8: auction-saleroom (assembled hero scene)
// -----------------------------------------------------------------------------

func auctBuildSaleroom(bs *auctBuilderSet, w, d, h float64, rng *auctRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	floorH := 0.12

	// 1. Polished mahogany saleroom floor slab with marble border inlay and plush velvet center aisle runner.
	bs.mahogany.AddBox(-halfW, 0, -halfD, halfW, floorH, halfD)
	// Marble perimeter border strip.
	borderW := 0.34
	bs.marble.AddBox(-halfW, floorH-0.005, -halfD, halfW, floorH+0.008, -halfD+borderW)
	bs.marble.AddBox(-halfW, floorH-0.005, halfD-borderW, halfW, floorH+0.008, halfD)
	bs.marble.AddBox(-halfW, floorH-0.005, -halfD, -halfW+borderW, floorH+0.008, halfD)
	bs.marble.AddBox(halfW-borderW, floorH-0.005, -halfD, halfW, floorH+0.008, halfD)
	// Center velvet aisle carpet runner with brass edging strips.
	bs.velvet.AddBox(-0.68, floorH, -halfD+1.65, 0.68, floorH+0.018, halfD-0.25)
	bs.brass.AddBox(-0.71, floorH, -halfD+1.65, -0.68, floorH+0.020, halfD-0.25)
	bs.brass.AddBox(0.68, floorH, -halfD+1.65, 0.71, floorH+0.020, halfD-0.25)

	// 2. Back architectural gallery wainscoting wall with velvet backdrop drapery and crown molding.
	wallT := 0.18
	wallZ := -halfD + wallT
	wainscotH := floorH + 1.12
	bs.mahogany.AddBox(-halfW, floorH, -halfD, halfW, wainscotH, wallZ)
	bs.marble.AddBox(-halfW, wainscotH, -halfD, halfW, h-0.16, wallZ-0.02)
	// Chair rail & gilded crown cornice.
	bs.mahogany.AddBox(-halfW, wainscotH-0.02, -halfD, halfW, wainscotH+0.05, wallZ+0.03)
	bs.gold.AddBox(-halfW, h-0.16, -halfD, halfW, h, wallZ+0.07)
	// Rich pleated velvet gallery backdrop hanging behind the focal stage.
	for i := range 9 {
		fx := -1.80 + float64(i)*0.45
		bs.velvet.AddCylinder(fx, floorH+0.12, wallZ+0.03, 0.11, 0.10, h-floorH-0.30, 10, true, true)
	}

	// 3. Elevated mahogany & marble auction stage dais across the front-center back wall.
	daisH := 0.16
	bs.mahogany.AddBox(-2.85, floorH, wallZ, 2.85, floorH+daisH, wallZ+1.75)
	bs.brass.AddBox(-2.86, floorH+daisH-0.02, wallZ+1.74, 2.86, floorH+daisH+0.008, wallZ+1.78)
	// Central step up onto the dais.
	bs.marble.AddBox(-0.92, floorH, wallZ+1.75, 0.92, floorH+daisH*0.5, wallZ+2.05)

	// 4. Focal spotlight-arch framing the centerpiece easel & pedestal on the dais.
	var arch auctBuilderSet
	auctBuildSpotlightArch(&arch, 3.60, 0.96, h-floorH-daisH-0.04, rng)
	auctAppendSet(bs, &arch, [3]float64{0.25, floorH + daisH, wallZ + 0.72}, 0, 0, 0, 1.0)

	// 5. Auctioneer rostrum positioned on the left wing of the dais, angled slightly toward the room.
	var rostrum auctBuilderSet
	auctBuildRostrum(&rostrum, 1.18, 0.92, 1.48, rng)
	auctAppendSet(bs, &rostrum, [3]float64{-2.05, floorH + daisH, wallZ + 1.02}, 0, 0.24, 0, 1.0)

	// 6. Headline lot easel-frame displayed center-stage under the spotlight arch.
	var easel auctBuilderSet
	auctBuildEaselFrame(&easel, 1.24, 0.98, 2.18, rng)
	auctAppendSet(bs, &easel, [3]float64{0.20, floorH + daisH, wallZ + 0.92}, 0, 0.04, 0, 1.0)

	// 7. Velvet display pedestal with museum vitrine & brass stanchions on the right wing of the dais.
	var pedestal auctBuilderSet
	auctBuildVelvetPedestal(&pedestal, 1.56, 1.24, 1.92, rng)
	auctAppendSet(bs, &pedestal, [3]float64{2.18, floorH + daisH, wallZ + 1.05}, 0, -0.22, 0, 0.88)

	// 8. Specialist telephone-bidding desk along the left flank facing the auction floor.
	var phoneDesk auctBuilderSet
	auctBuildPhoneBidDesk(&phoneDesk, 2.48, 0.88, 1.28, rng)
	auctAppendSet(bs, &phoneDesk, [3]float64{-halfW + 0.78, floorH, 0.65}, 0, math.Pi*0.5, 0, 1.0)

	// 9. Two rows of linked bidder-seating facing the stage across the center aisle.
	for _, rz := range []float64{0.42, 1.68} {
		var rowLeft, rowRight auctBuilderSet
		auctBuildBidderSeating(&rowLeft, 1.88, 0.68, 0.94, rng)
		auctAppendSet(bs, &rowLeft, [3]float64{-1.45, floorH, rz}, 0, math.Pi, 0, 0.96)
		auctBuildBidderSeating(&rowRight, 1.88, 0.68, 0.94, rng)
		auctAppendSet(bs, &rowRight, [3]float64{1.65, floorH, rz}, 0, math.Pi, 0, 0.96)
	}

	// 10. Catalog stand near the front-right entrance welcoming collectors.
	var stand auctBuilderSet
	auctBuildCatalogStand(&stand, 0.78, 0.56, 1.38, rng)
	auctAppendSet(bs, &stand, [3]float64{halfW - 0.88, floorH, halfD - 0.84}, 0, -0.45, 0, 1.0)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with gallery saleroom lighting
// -----------------------------------------------------------------------------

// BuildAuctionSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// fine-art auction house prop GLB asset under style-matched gallery lighting.
func BuildAuctionSceneDoc(glbRelPath string, report AuctionReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.8, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.8, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.8, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(1.9, radius*2.45)

	az := 0.48
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.90, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := auctLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := auctResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = auctResolveStyle(DefaultAuctionStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(180.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillInt
	expVal := float32(1.06)
	fogMaxOp := float32(0.30)

	modelID := "auction_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    auctRoundF32(camX),
			Y:    auctRoundF32(camY),
			PosZ: auctRoundF32(camZ),
			RotX: auctRoundF32(camPitch),
			RotY: auctRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "saleroom_key_light",
			Name: "Saleroom Key Light",
			X:    auctRoundF32(cx - dist*0.56),
			Y:    auctRoundF32(cy + dist*1.08),
			PosZ: auctRoundF32(cz + dist*0.62),
			RotX: -0.62,
			RotY: -0.54,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "gallery_fill_light",
			Name: "Gallery Fill Light",
			X:    auctRoundF32(cx + spanX*0.74),
			Y:    auctRoundF32(max(1.8, spanY*0.92)),
			PosZ: auctRoundF32(cz + spanZ*0.56),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     auctRoundF32(max(14.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Auction " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Auction - " + report.Type,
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
				HeightFalloff: 0.16,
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

// BuildAuctionSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated fine-art auction house prop asset.
func BuildAuctionSceneYAML(glbRelPath string, report AuctionReport) ([]byte, error) {
	doc := BuildAuctionSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate auction scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode auction scene: %w", err)
	}
	return raw, nil
}

func auctLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(auctClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func auctRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
