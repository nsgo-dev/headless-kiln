package scenebiome

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural medieval/fantasy marketplace presets for BuildMarket.
const (
	MarketTypeProduceStall  = "produce-stall"
	MarketTypeWeaponStall   = "weapon-stall"
	MarketTypePotionStall   = "potion-stall"
	MarketTypeFabricStall   = "fabric-stall"
	MarketTypeMerchantCart  = "merchant-cart"
	MarketTypeBarrelCluster = "barrel-cluster"
	MarketTypeBazaarTent    = "bazaar-tent"
	MarketTypeMarketSquare  = "market-square"
)

// Supported color palettes for BuildMarket.
const (
	MarketPaletteWarm    = "warm"
	MarketPaletteRoyal   = "royal"
	MarketPaletteDesert  = "desert"
	MarketPaletteRustic  = "rustic"
	MarketPaletteEmerald = "emerald"
)

// Default parameters for procedural marketplace asset generation.
const (
	DefaultMarketType    = MarketTypeProduceStall
	DefaultMarketPalette = MarketPaletteWarm
	DefaultMarketGoods   = 0.7
	DefaultMarketSeed    = int64(1)
)

// MarketTypes returns all 8 supported marketplace presets in canonical order.
func MarketTypes() []string {
	return []string{
		MarketTypeProduceStall,
		MarketTypeWeaponStall,
		MarketTypePotionStall,
		MarketTypeFabricStall,
		MarketTypeMerchantCart,
		MarketTypeBarrelCluster,
		MarketTypeBazaarTent,
		MarketTypeMarketSquare,
	}
}

// MarketPalettes returns all 5 supported marketplace color palettes in canonical order.
func MarketPalettes() []string {
	return []string{
		MarketPaletteWarm,
		MarketPaletteRoyal,
		MarketPaletteDesert,
		MarketPaletteRustic,
		MarketPaletteEmerald,
	}
}

// DefaultMarketDimensions returns the default width, depth, and height (in metres) for marketType.
func DefaultMarketDimensions(marketType string) (width, depth, height float64) {
	switch strings.ToLower(strings.TrimSpace(marketType)) {
	case MarketTypeWeaponStall:
		return 3.0, 2.0, 2.7
	case MarketTypePotionStall:
		return 2.6, 1.8, 2.7
	case MarketTypeFabricStall:
		return 3.0, 2.0, 2.8
	case MarketTypeMerchantCart:
		return 1.5, 2.6, 2.1
	case MarketTypeBarrelCluster:
		return 2.2, 1.8, 1.3
	case MarketTypeBazaarTent:
		return 3.8, 3.8, 3.2
	case MarketTypeMarketSquare:
		return 10.0, 10.0, 3.2
	default: // produce-stall
		return 2.8, 1.8, 2.6
	}
}

// MarketSpec configures procedural medieval/fantasy marketplace stall, cart, and bazaar prop generation.
// All assets are ground-aligned with their bottom resting flush on Y = 0 and front facing +Z.
type MarketSpec struct {
	Type    string   `json:"type,omitempty"`
	Width   float64  `json:"width,omitempty"`
	Depth   float64  `json:"depth,omitempty"`
	Height  float64  `json:"height,omitempty"`
	Palette string   `json:"palette,omitempty"`
	Goods   *float64 `json:"goods,omitempty"`
	Seed    int64    `json:"seed,omitempty"`
}

// MarketStats summarizes a generated procedural marketplace asset.
type MarketStats struct {
	Type        string         `json:"type"`
	Palette     string         `json:"palette"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Goods       float64        `json:"goods"`
	Seed        int64          `json:"seed"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
}

type mktPaletteDefs struct {
	timber     sceneobject.FurnitureMatDef
	timberDark sceneobject.FurnitureMatDef
	canvasA    sceneobject.FurnitureMatDef
	canvasB    sceneobject.FurnitureMatDef
	cloth      sceneobject.FurnitureMatDef
	burlap     sceneobject.FurnitureMatDef
	iron       sceneobject.FurnitureMatDef
	brass      sceneobject.FurnitureMatDef
	glass      sceneobject.FurnitureMatDef
	potionGlow sceneobject.FurnitureMatDef
	produceA   sceneobject.FurnitureMatDef
	produceB   sceneobject.FurnitureMatDef
	cobble     sceneobject.FurnitureMatDef
}

type mktResolvedSpec struct {
	marketType string
	palette    string
	width      float64
	depth      float64
	height     float64
	goods      float64
	seed       int64
	mats       mktPaletteDefs
}

func mktResolvePalette(palette string) (mktPaletteDefs, bool) {
	iron := sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#31363c"), Roughness: 0.42, Metallic: 0.86}
	brass := sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#c69b3a"), Roughness: 0.30, Metallic: 0.88}
	glass := sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#a6d8dc"), Roughness: 0.12, Metallic: 0.08}
	burlap := sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#b59a6e"), Roughness: 0.92, Metallic: 0.0}
	cobble := sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#7a7770"), Roughness: 0.88, Metallic: 0.0}

	switch palette {
	case MarketPaletteWarm:
		return mktPaletteDefs{
			timber:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#7c502c"), Roughness: 0.80, Metallic: 0.0},
			timberDark: sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#4d3019"), Roughness: 0.84, Metallic: 0.0},
			canvasA:    sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#b8332a"), Roughness: 0.88, Metallic: 0.0},
			canvasB:    sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#e8dbc1"), Roughness: 0.88, Metallic: 0.0},
			cloth:      sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#c96b24"), Roughness: 0.85, Metallic: 0.0},
			burlap:     burlap,
			iron:       iron,
			brass:      brass,
			glass:      glass,
			potionGlow: sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#ff9a2e"), Roughness: 0.18, Metallic: 0.0, Emissive: sceneobject.FurnEmissive("#ff8c1a", 2.8)},
			produceA:   sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#c83728"), Roughness: 0.56, Metallic: 0.0},
			produceB:   sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#6f9938"), Roughness: 0.62, Metallic: 0.0},
			cobble:     cobble,
		}, true
	case MarketPaletteRoyal:
		return mktPaletteDefs{
			timber:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#5e3c24"), Roughness: 0.78, Metallic: 0.0},
			timberDark: sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#382315"), Roughness: 0.82, Metallic: 0.0},
			canvasA:    sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#283b7a"), Roughness: 0.86, Metallic: 0.0},
			canvasB:    sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#e5d5a8"), Roughness: 0.86, Metallic: 0.0},
			cloth:      sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#6a2258"), Roughness: 0.82, Metallic: 0.0},
			burlap:     burlap,
			iron:       iron,
			brass:      brass,
			glass:      glass,
			potionGlow: sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#78b4ff"), Roughness: 0.18, Metallic: 0.0, Emissive: sceneobject.FurnEmissive("#4c8cff", 3.0)},
			produceA:   sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#a82c42"), Roughness: 0.56, Metallic: 0.0},
			produceB:   sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#d6a336"), Roughness: 0.60, Metallic: 0.0},
			cobble:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#73757c"), Roughness: 0.86, Metallic: 0.0},
		}, true
	case MarketPaletteDesert:
		return mktPaletteDefs{
			timber:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#9a6d3e"), Roughness: 0.82, Metallic: 0.0},
			timberDark: sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#664526"), Roughness: 0.86, Metallic: 0.0},
			canvasA:    sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#c45c2c"), Roughness: 0.88, Metallic: 0.0},
			canvasB:    sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#ebd7b0"), Roughness: 0.88, Metallic: 0.0},
			cloth:      sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#25707a"), Roughness: 0.84, Metallic: 0.0},
			burlap:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#c4a878"), Roughness: 0.92, Metallic: 0.0},
			iron:       iron,
			brass:      brass,
			glass:      glass,
			potionGlow: sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#3cd6c8"), Roughness: 0.18, Metallic: 0.0, Emissive: sceneobject.FurnEmissive("#24bfb0", 2.8)},
			produceA:   sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#d46a26"), Roughness: 0.58, Metallic: 0.0},
			produceB:   sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#88a340"), Roughness: 0.62, Metallic: 0.0},
			cobble:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#b0956e"), Roughness: 0.88, Metallic: 0.0},
		}, true
	case MarketPaletteRustic:
		return mktPaletteDefs{
			timber:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#6e5238"), Roughness: 0.86, Metallic: 0.0},
			timberDark: sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#423121"), Roughness: 0.90, Metallic: 0.0},
			canvasA:    sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#7c492d"), Roughness: 0.90, Metallic: 0.0},
			canvasB:    sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#d6c7aa"), Roughness: 0.90, Metallic: 0.0},
			cloth:      sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#5b643c"), Roughness: 0.88, Metallic: 0.0},
			burlap:     burlap,
			iron:       iron,
			brass:      sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#9d7b38"), Roughness: 0.38, Metallic: 0.82},
			glass:      glass,
			potionGlow: sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#f0b83e"), Roughness: 0.20, Metallic: 0.0, Emissive: sceneobject.FurnEmissive("#e8a224", 2.6)},
			produceA:   sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#b03a28"), Roughness: 0.60, Metallic: 0.0},
			produceB:   sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#6b8532"), Roughness: 0.64, Metallic: 0.0},
			cobble:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#6d6a62"), Roughness: 0.90, Metallic: 0.0},
		}, true
	case MarketPaletteEmerald:
		return mktPaletteDefs{
			timber:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#6b4628"), Roughness: 0.80, Metallic: 0.0},
			timberDark: sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#3e2816"), Roughness: 0.84, Metallic: 0.0},
			canvasA:    sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#1f6b47"), Roughness: 0.86, Metallic: 0.0},
			canvasB:    sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#e6dec8"), Roughness: 0.86, Metallic: 0.0},
			cloth:      sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#2a8c62"), Roughness: 0.84, Metallic: 0.0},
			burlap:     burlap,
			iron:       iron,
			brass:      brass,
			glass:      glass,
			potionGlow: sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#44f08c"), Roughness: 0.18, Metallic: 0.0, Emissive: sceneobject.FurnEmissive("#22d86e", 3.0)},
			produceA:   sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#cc442c"), Roughness: 0.56, Metallic: 0.0},
			produceB:   sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#4d9e48"), Roughness: 0.60, Metallic: 0.0},
			cobble:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#6e756e"), Roughness: 0.88, Metallic: 0.0},
		}, true
	default:
		return mktPaletteDefs{}, false
	}
}

func mktResolveSpec(spec MarketSpec) (mktResolvedSpec, error) {
	mType := strings.ToLower(strings.TrimSpace(spec.Type))
	if mType == "" {
		mType = DefaultMarketType
	}
	validType := false
	for _, t := range MarketTypes() {
		if mType == t {
			validType = true
			break
		}
	}
	if !validType {
		return mktResolvedSpec{}, fmt.Errorf("scene: unsupported market type %q (want one of: %s)", spec.Type, strings.Join(MarketTypes(), ", "))
	}

	palette := strings.ToLower(strings.TrimSpace(spec.Palette))
	if palette == "" {
		palette = DefaultMarketPalette
	}
	mats, ok := mktResolvePalette(palette)
	if !ok {
		return mktResolvedSpec{}, fmt.Errorf("scene: unsupported market palette %q (want one of: %s)", spec.Palette, strings.Join(MarketPalettes(), ", "))
	}

	defW, defD, defH := DefaultMarketDimensions(mType)
	w := spec.Width
	if w == 0 {
		w = defW
	}
	if !sceneprop.IsPositiveFinite(w) {
		return mktResolvedSpec{}, fmt.Errorf("scene: market width must be positive, got %v", spec.Width)
	}
	d := spec.Depth
	if d == 0 {
		d = defD
	}
	if !sceneprop.IsPositiveFinite(d) {
		return mktResolvedSpec{}, fmt.Errorf("scene: market depth must be positive, got %v", spec.Depth)
	}
	h := spec.Height
	if h == 0 {
		h = defH
	}
	if !sceneprop.IsPositiveFinite(h) {
		return mktResolvedSpec{}, fmt.Errorf("scene: market height must be positive, got %v", spec.Height)
	}

	goods := DefaultMarketGoods
	if spec.Goods != nil {
		goods = *spec.Goods
	}
	if math.IsNaN(goods) || math.IsInf(goods, 0) || goods < 0 || goods > 1 {
		return mktResolvedSpec{}, fmt.Errorf("scene: market goods must be between 0 and 1, got %v", goods)
	}

	return mktResolvedSpec{
		marketType: mType,
		palette:    palette,
		width:      w,
		depth:      d,
		height:     h,
		goods:      goods,
		seed:       spec.Seed,
		mats:       mats,
	}, nil
}

// mktMeshBuilder extends furnitureMeshBuilder with tubes, thick quads, ellipsoids,
// striped sagging canopies, and rigid Y-axis transforms.
type mktMeshBuilder struct {
	sceneobject.FurnitureMeshBuilder
}

func mktNorm(v [3]float64) ([3]float64, float64) {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= 1e-12 {
		return [3]float64{0, 1, 0}, 0
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}, l
}

func mktCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mktBasis(dir [3]float64) (u, v [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u, _ = mktNorm(mktCross(ref, dir))
	v, _ = mktNorm(mktCross(dir, u))
	return u, v
}

func (b *mktMeshBuilder) AddTube(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis, length := mktNorm([3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]})
	if length <= 1e-9 || (r0 <= 1e-9 && r1 <= 1e-9) {
		return
	}
	uAxis, vAxis := mktBasis(axis)
	avgR := 0.5 * (r0 + r1)
	slope := (r0 - r1) / length

	ringPos := func(origin [3]float64, r, ang float64) [3]float64 {
		c, s := math.Cos(ang), math.Sin(ang)
		return [3]float64{
			origin[0] + r*(c*uAxis[0]+s*vAxis[0]),
			origin[1] + r*(c*uAxis[1]+s*vAxis[1]),
			origin[2] + r*(c*uAxis[2]+s*vAxis[2]),
		}
	}
	ringNrm := func(ang float64) [3]float64 {
		c, s := math.Cos(ang), math.Sin(ang)
		rn := [3]float64{
			c*uAxis[0] + s*vAxis[0] + slope*axis[0],
			c*uAxis[1] + s*vAxis[1] + slope*axis[1],
			c*uAxis[2] + s*vAxis[2] + slope*axis[2],
		}
		n, _ := mktNorm(rn)
		return n
	}

	base := uint32(len(b.Pos))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		q0 := ringPos(p0, r0, ang)
		q1 := ringPos(p1, r1, ang)
		n := ringNrm(ang)
		uCoord := float32(t * 2 * math.Pi * max(avgR, 0.04))
		b.Pos = append(b.Pos,
			math3d.Vec3{X: float32(q0[0]), Y: float32(q0[1]), Z: float32(q0[2])},
			math3d.Vec3{X: float32(q1[0]), Y: float32(q1[1]), Z: float32(q1[2])},
		)
		nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
		b.Nrm = append(b.Nrm, nv, nv)
		b.Uv = append(b.Uv,
			math3d.Vec2{X: uCoord, Y: 0},
			math3d.Vec2{X: uCoord, Y: float32(length)},
		)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(2*i)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		b.Idx = append(b.Idx, i0, i2, i3, i0, i3, i1)
	}
	if cap0 && r0 > 1e-9 {
		n0 := [3]float64{-axis[0], -axis[1], -axis[2]}
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2 * math.Pi
			b.AddTri(p0, ringPos(p0, r0, a1), ringPos(p0, r0, a0), n0)
		}
	}
	if cap1 && r1 > 1e-9 {
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2 * math.Pi
			b.AddTri(p1, ringPos(p1, r1, a0), ringPos(p1, r1, a1), axis)
		}
	}
}

func (b *mktMeshBuilder) AddThickQuad(p0, p1, p2, p3 [3]float64, thickness float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p3[0] - p0[0], p3[1] - p0[1], p3[2] - p0[2]}
	n, l := mktNorm(mktCross(e1, e2))
	if l <= 1e-9 {
		return
	}
	ht := thickness * 0.5
	shift := func(p [3]float64, s float64) [3]float64 {
		return [3]float64{p[0] + n[0]*s, p[1] + n[1]*s, p[2] + n[2]*s}
	}
	f0, f1, f2, f3 := shift(p0, ht), shift(p1, ht), shift(p2, ht), shift(p3, ht)
	b0, b1, b2, b3 := shift(p0, -ht), shift(p1, -ht), shift(p2, -ht), shift(p3, -ht)

	b.AddQuad(f0, f1, f2, f3, n)
	b.AddQuad(b3, b2, b1, b0, [3]float64{-n[0], -n[1], -n[2]})

	addRim := func(a0, a1, c1, c0 [3]float64) {
		re1 := [3]float64{a1[0] - a0[0], a1[1] - a0[1], a1[2] - a0[2]}
		re2 := [3]float64{c0[0] - a0[0], c0[1] - a0[1], c0[2] - a0[2]}
		rn, rl := mktNorm(mktCross(re1, re2))
		if rl > 1e-9 {
			b.AddQuad(a0, a1, c1, c0, rn)
		}
	}
	addRim(b0, b1, f1, f0)
	addRim(b1, b2, f2, f1)
	addRim(b2, b3, f3, f2)
	addRim(b3, b0, f0, f3)
}

func (b *mktMeshBuilder) AddEllipsoid(cx, cy, cz, rx, ry, rz float64, segsU, segsV int) {
	if segsU < 6 {
		segsU = 6
	}
	if segsV < 4 {
		segsV = 4
	}
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 {
		return
	}
	base := uint32(len(b.Pos))
	for iv := 0; iv <= segsV; iv++ {
		v := float64(iv) / float64(segsV)
		phi := v * math.Pi
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		for iu := 0; iu <= segsU; iu++ {
			u := float64(iu) / float64(segsU)
			theta := u * 2 * math.Pi
			sinT, cosT := math.Sin(theta), math.Cos(theta)

			px := cx + rx*sinP*cosT
			py := cy + ry*cosP
			pz := cz + rz*sinP*sinT

			nx, ny, nz := sinP*cosT/rx, cosP/ry, sinP*sinT/rz
			n, _ := mktNorm([3]float64{nx, ny, nz})

			b.Pos = append(b.Pos, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
			b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segsU + 1)
	for iv := 0; iv < segsV; iv++ {
		for iu := 0; iu < segsU; iu++ {
			i0 := base + uint32(iv)*stride + uint32(iu)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			b.Idx = append(b.Idx, i0, i1, i3, i0, i3, i2)
		}
	}
}

func (b *mktMeshBuilder) TransformSince(start int, tx, ty, tz, yaw float64) {
	cy, sy := float32(math.Cos(yaw)), float32(math.Sin(yaw))
	ftx, fty, ftz := float32(tx), float32(ty), float32(tz)
	for i := start; i < len(b.Pos); i++ {
		p := b.Pos[i]
		rx := p.X*cy + p.Z*sy
		rz := -p.X*sy + p.Z*cy
		b.Pos[i] = math3d.Vec3{X: rx + ftx, Y: p.Y + fty, Z: rz + ftz}
		n := b.Nrm[i]
		rnx := n.X*cy + n.Z*sy
		rnz := -n.X*sy + n.Z*cy
		b.Nrm[i] = math3d.Vec3{X: rnx, Y: n.Y, Z: rnz}
	}
}

type mktBuilders struct {
	timber     mktMeshBuilder
	timberDark mktMeshBuilder
	canvasA    mktMeshBuilder
	canvasB    mktMeshBuilder
	cloth      mktMeshBuilder
	burlap     mktMeshBuilder
	iron       mktMeshBuilder
	brass      mktMeshBuilder
	glass      mktMeshBuilder
	potionGlow mktMeshBuilder
	produceA   mktMeshBuilder
	produceB   mktMeshBuilder
	cobble     mktMeshBuilder
}

type mktMark struct {
	timber, timberDark, canvasA, canvasB, cloth, burlap int
	iron, brass, glass, potionGlow                      int
	produceA, produceB, cobble                          int
}

func (mb *mktBuilders) Mark() mktMark {
	return mktMark{
		timber:     len(mb.timber.Pos),
		timberDark: len(mb.timberDark.Pos),
		canvasA:    len(mb.canvasA.Pos),
		canvasB:    len(mb.canvasB.Pos),
		cloth:      len(mb.cloth.Pos),
		burlap:     len(mb.burlap.Pos),
		iron:       len(mb.iron.Pos),
		brass:      len(mb.brass.Pos),
		glass:      len(mb.glass.Pos),
		potionGlow: len(mb.potionGlow.Pos),
		produceA:   len(mb.produceA.Pos),
		produceB:   len(mb.produceB.Pos),
		cobble:     len(mb.cobble.Pos),
	}
}

func (mb *mktBuilders) TransformSince(m mktMark, tx, ty, tz, yaw float64) {
	mb.timber.TransformSince(m.timber, tx, ty, tz, yaw)
	mb.timberDark.TransformSince(m.timberDark, tx, ty, tz, yaw)
	mb.canvasA.TransformSince(m.canvasA, tx, ty, tz, yaw)
	mb.canvasB.TransformSince(m.canvasB, tx, ty, tz, yaw)
	mb.cloth.TransformSince(m.cloth, tx, ty, tz, yaw)
	mb.burlap.TransformSince(m.burlap, tx, ty, tz, yaw)
	mb.iron.TransformSince(m.iron, tx, ty, tz, yaw)
	mb.brass.TransformSince(m.brass, tx, ty, tz, yaw)
	mb.glass.TransformSince(m.glass, tx, ty, tz, yaw)
	mb.potionGlow.TransformSince(m.potionGlow, tx, ty, tz, yaw)
	mb.produceA.TransformSince(m.produceA, tx, ty, tz, yaw)
	mb.produceB.TransformSince(m.produceB, tx, ty, tz, yaw)
	mb.cobble.TransformSince(m.cobble, tx, ty, tz, yaw)
}

// BuildMarket generates a deterministic, ground-aligned (Y = 0, front facing +Z) procedural
// medieval/fantasy marketplace stall, merchant cart, bazaar prop cluster, or market square.
func BuildMarket(spec MarketSpec) (*sceneclothedit1.Scene, MarketStats, error) {
	norm, err := mktResolveSpec(spec)
	if err != nil {
		return nil, MarketStats{}, err
	}

	rng := sceneprop.NewPropRNG(norm.seed)
	var mb mktBuilders

	switch norm.marketType {
	case MarketTypeProduceStall:
		mktBuildProduceStall(&mb, norm.width, norm.depth, norm.height, norm.goods, rng)
	case MarketTypeWeaponStall:
		mktBuildWeaponStall(&mb, norm.width, norm.depth, norm.height, norm.goods, rng)
	case MarketTypePotionStall:
		mktBuildPotionStall(&mb, norm.width, norm.depth, norm.height, norm.goods, rng)
	case MarketTypeFabricStall:
		mktBuildFabricStall(&mb, norm.width, norm.depth, norm.height, norm.goods, rng)
	case MarketTypeMerchantCart:
		mktBuildMerchantCart(&mb, norm.width, norm.depth, norm.height, norm.goods, rng)
	case MarketTypeBarrelCluster:
		mktBuildBarrelCluster(&mb, norm.width, norm.depth, norm.height, norm.goods, rng)
	case MarketTypeBazaarTent:
		mktBuildBazaarTent(&mb, norm.width, norm.depth, norm.height, norm.goods, rng)
	case MarketTypeMarketSquare:
		mktBuildMarketSquare(&mb, norm.width, norm.depth, norm.height, norm.goods, rng)
	}

	type slotSpec struct {
		name    string
		builder *mktMeshBuilder
		mat     sceneobject.FurnitureMatDef
	}
	mats := norm.mats
	slots := []slotSpec{
		{name: "timber", builder: &mb.timber, mat: mats.timber},
		{name: "timber_dark", builder: &mb.timberDark, mat: mats.timberDark},
		{name: "canvas_primary", builder: &mb.canvasA, mat: mats.canvasA},
		{name: "canvas_secondary", builder: &mb.canvasB, mat: mats.canvasB},
		{name: "cloth", builder: &mb.cloth, mat: mats.cloth},
		{name: "burlap", builder: &mb.burlap, mat: mats.burlap},
		{name: "iron", builder: &mb.iron, mat: mats.iron},
		{name: "brass", builder: &mb.brass, mat: mats.brass},
		{name: "glass", builder: &mb.glass, mat: mats.glass},
		{name: "potion_glow", builder: &mb.potionGlow, mat: mats.potionGlow},
		{name: "produce_red", builder: &mb.produceA, mat: mats.produceA},
		{name: "produce_green", builder: &mb.produceB, mat: mats.produceB},
		{name: "cobblestone", builder: &mb.cobble, mat: mats.cobble},
	}

	// Ground-align the lowest vertex flush onto Y = 0.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, p := range sl.builder.Pos {
			minY = min(minY, float64(p.Y))
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sl := range slots {
			for i := range sl.builder.Pos {
				sl.builder.Pos[i].Y += shift
			}
		}
	}

	var (
		parts       []scenemodel.Part
		matNames    = make(map[uint32]string)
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
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, MarketStats{}, fmt.Errorf("scene: market %s %s tangents: %w", norm.marketType, sl.name, err)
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
		matNames[nextID] = sl.name
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, MarketStats{}, fmt.Errorf("scene: market %q (%s) produced no geometry", norm.marketType, norm.palette)
	}

	nodeName := "market_" + norm.marketType + "_" + norm.palette
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, MarketStats{}, err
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

	sc := &sceneclothedit1.Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}
	stats := MarketStats{
		Type:        norm.marketType,
		Palette:     norm.palette,
		Width:       norm.width,
		Depth:       norm.depth,
		Height:      norm.height,
		Goods:       norm.goods,
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}
	return sc, stats, nil
}

// --- Shared Marketplace Component Builders ---

// mktAddStallFrame builds a timber market booth frame with 4 corner posts, counter deck,
// front skirt planks, side rails, diagonal braces, and roof purlins.
func mktAddStallFrame(mb *mktBuilders, w, d, h, counterY, postW float64) (yFrontTop, yBackTop float64) {
	hw, hd := w*0.5, d*0.5
	yBackTop = h
	yFrontTop = h * 0.84
	px := hw - postW*0.5
	pz := hd - postW*0.5

	// 4 vertical corner posts.
	mb.timber.AddBox(-px-postW*0.5, -px+postW*0.5, 0, yBackTop, -pz-postW*0.5, -pz+postW*0.5)
	mb.timber.AddBox(px-postW*0.5, px+postW*0.5, 0, yBackTop, -pz-postW*0.5, -pz+postW*0.5)
	mb.timber.AddBox(-px-postW*0.5, -px+postW*0.5, 0, yFrontTop, pz-postW*0.5, pz+postW*0.5)
	mb.timber.AddBox(px-postW*0.5, px+postW*0.5, 0, yFrontTop, pz-postW*0.5, pz+postW*0.5)

	// Counter top plank deck with subtle front overhang.
	deckThick := 0.055
	mb.timber.AddBeveledBox(-hw-0.04, hw+0.04, counterY-deckThick, counterY, -hd*0.35, hd+0.08, 0.012)

	// Front and side skirt panels below counter.
	skirtH := counterY - deckThick - 0.08
	plankCount := 4
	plankH := skirtH / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		y0 := 0.08 + float64(i)*plankH
		y1 := y0 + plankH - 0.012
		mb.timberDark.AddBox(-px+postW*0.4, px-postW*0.4, y0, y1, pz-0.02, pz+0.02)
		mb.timberDark.AddBox(-px-0.02, -px+0.02, y0, y1, -hd*0.32, pz-postW*0.4)
		mb.timberDark.AddBox(px-0.02, px+0.02, y0, y1, -hd*0.32, pz-postW*0.4)
	}

	// Lower storage shelf beneath counter.
	mb.timberDark.AddBox(-px+postW*0.4, px-postW*0.4, 0.14, 0.18, -hd*0.30, pz-0.04)

	// Top beams (front, back, and angled side rafters).
	beamH := postW * 0.85
	mb.timber.AddBox(-hw-0.06, hw+0.06, yBackTop-beamH, yBackTop, -pz-postW*0.45, -pz+postW*0.45)
	mb.timber.AddBox(-hw-0.06, hw+0.06, yFrontTop-beamH, yFrontTop, pz-postW*0.45, pz+postW*0.45)
	for _, sx := range []float64{-px, px} {
		mb.timber.AddTube(
			[3]float64{sx, yBackTop - beamH*0.5, -pz - 0.08},
			[3]float64{sx, yFrontTop - beamH*0.5, pz + 0.16},
			postW*0.42, postW*0.42, 6, true, true,
		)
	}

	// Diagonal knee braces on front corners for medieval timber silhouette.
	braceDrop := min(0.36, (yFrontTop-counterY)*0.28)
	for _, sign := range []float64{-1, 1} {
		mb.timberDark.AddTube(
			[3]float64{sign * (px - postW*0.3), yFrontTop - braceDrop, pz},
			[3]float64{sign * (px - braceDrop), yFrontTop - beamH*0.5, pz},
			postW*0.30, postW*0.30, 6, true, true,
		)
	}
	return yFrontTop, yBackTop
}

// mktAddStripedCanopy emits a sagging striped fabric awning over a stall, plus an optional
// scalloped valance hanging along the front (+Z) eave.
func mktAddStripedCanopy(bA, bB *mktMeshBuilder, x0, x1, zBack, zFront, yBack, yFront, sag, thick float64, stripes, depthSegs int, scalloped bool) {
	if stripes < 2 {
		stripes = 2
	}
	if depthSegs < 3 {
		depthSegs = 3
	}
	dx := (x1 - x0) / float64(stripes)
	for si := 0; si < stripes; si++ {
		target := bA
		if si%2 == 1 {
			target = bB
		}
		sx0 := x0 + float64(si)*dx
		sx1 := sx0 + dx
		for di := 0; di < depthSegs; di++ {
			t0 := float64(di) / float64(depthSegs)
			t1 := float64(di+1) / float64(depthSegs)
			zb0 := zBack + (zFront-zBack)*t0
			zb1 := zBack + (zFront-zBack)*t1
			// Parabolic catenary sag between back and front purlins.
			yb0 := yBack + (yFront-yBack)*t0 - sag*4*t0*(1-t0)
			yb1 := yBack + (yFront-yBack)*t1 - sag*4*t1*(1-t1)
			target.AddThickQuad(
				[3]float64{sx0, yb0, zb0},
				[3]float64{sx0, yb1, zb1},
				[3]float64{sx1, yb1, zb1},
				[3]float64{sx1, yb0, zb0},
				thick,
			)
		}
		// Front hanging valance flap.
		valH := 0.22
		if scalloped {
			valH = 0.28
			xm := 0.5 * (sx0 + sx1)
			target.AddThickQuad(
				[3]float64{sx0, yFront, zFront},
				[3]float64{sx0, yFront - valH*0.58, zFront + 0.01},
				[3]float64{xm, yFront - valH, zFront + 0.015},
				[3]float64{xm, yFront, zFront},
				thick,
			)
			target.AddThickQuad(
				[3]float64{xm, yFront, zFront},
				[3]float64{xm, yFront - valH, zFront + 0.015},
				[3]float64{sx1, yFront - valH*0.58, zFront + 0.01},
				[3]float64{sx1, yFront, zFront},
				thick,
			)
		} else {
			target.AddThickQuad(
				[3]float64{sx0, yFront, zFront},
				[3]float64{sx0, yFront - valH, zFront + 0.01},
				[3]float64{sx1, yFront - valH, zFront + 0.01},
				[3]float64{sx1, yFront, zFront},
				thick,
			)
		}
	}
}

// mktAddBarrel emits a stave-built oak barrel with 4 forged iron hoops resting on yBase.
func mktAddBarrel(mb *mktBuilders, cx, yBase, cz, radius, height float64) {
	rings := []sceneprop.LatheRing{
		{Y: yBase, R: radius * 0.84},
		{Y: yBase + height*0.22, R: radius * 0.96},
		{Y: yBase + height*0.50, R: radius},
		{Y: yBase + height*0.78, R: radius * 0.96},
		{Y: yBase + height, R: radius * 0.84},
	}
	mb.timber.AddLatheAt(cx, cz, rings, 14, true, true)
	// Recessed top lid lip.
	mb.timberDark.AddLatheAt(cx, cz, []sceneprop.LatheRing{
		{Y: yBase + height - 0.02, R: radius * 0.78},
		{Y: yBase + height + 0.01, R: radius * 0.78},
	}, 14, false, true)
	// 4 forged iron hoops.
	for _, frac := range []float64{0.12, 0.34, 0.66, 0.88} {
		// Interpolate barrel radius at height fraction.
		midDist := math.Abs(frac-0.5) * 2.0
		hr := radius*(1.0-0.16*midDist*midDist) + 0.008
		mb.iron.AddTorus(
			[3]float64{cx, yBase + height*frac, cz},
			[3]float64{1, 0, 0},
			[3]float64{0, 0, 1},
			[3]float64{0, 1, 0},
			hr, 0.012, 16, 6,
		)
	}
}

// mktAddCrate emits a wooden shipping crate with corner posts and side slats resting on yBase.
func mktAddCrate(mb *mktBuilders, cx, yBase, cz, sx, sy, sz float64, openTop bool) {
	hx, hz := sx*0.5, sz*0.5
	wall := min(0.032, min(sx, sz)*0.09)
	// Bottom floor.
	mb.timber.AddBox(cx-hx, cx+hx, yBase, yBase+wall, cz-hz, cz+hz)
	// 4 side walls.
	mb.timber.AddBox(cx-hx, cx+hx, yBase, yBase+sy, cz-hz, cz-hz+wall)
	mb.timber.AddBox(cx-hx, cx+hx, yBase, yBase+sy, cz+hz-wall, cz+hz)
	mb.timber.AddBox(cx-hx, cx-hx+wall, yBase, yBase+sy, cz-hz+wall, cz+hz-wall)
	mb.timber.AddBox(cx+hx-wall, cx+hx, yBase, yBase+sy, cz-hz+wall, cz+hz-wall)
	// Darker corner framing rails.
	rail := wall * 1.35
	for _, sxSign := range []float64{-1, 1} {
		for _, szSign := range []float64{-1, 1} {
			rx := cx + sxSign*(hx-rail*0.5)
			rz := cz + szSign*(hz-rail*0.5)
			mb.timberDark.AddBox(rx-rail*0.5, rx+rail*0.5, yBase, yBase+sy+0.004, rz-rail*0.5, rz+rail*0.5)
		}
	}
	if !openTop {
		mb.timber.AddBox(cx-hx, cx+hx, yBase+sy-wall, yBase+sy, cz-hz, cz+hz)
	}
}

// mktAddGrainSack emits a tied burlap grain sack resting on yBase.
func mktAddGrainSack(mb *mktBuilders, cx, yBase, cz, rx, ry, rz float64) {
	// Plump lower belly.
	mb.burlap.AddEllipsoid(cx, yBase+ry*0.46, cz, rx, ry*0.48, rz, 12, 8)
	// Tied neck cinch & flared top cuff.
	neckY := yBase + ry*0.86
	mb.burlap.AddLatheAt(cx, cz, []sceneprop.LatheRing{
		{Y: neckY - ry*0.08, R: min(rx, rz) * 0.45},
		{Y: neckY, R: min(rx, rz) * 0.24},
		{Y: yBase + ry*1.02, R: min(rx, rz) * 0.42},
	}, 10, false, true)
	// Tie cord around neck.
	mb.timberDark.AddTorus(
		[3]float64{cx, neckY, cz},
		[3]float64{1, 0, 0},
		[3]float64{0, 0, 1},
		[3]float64{0, 1, 0},
		min(rx, rz)*0.26, 0.012, 10, 6,
	)
}

// mktAddLantern emits a hanging wrought-iron & brass market lantern with glowing core.
func mktAddLantern(mb *mktBuilders, cx, yTop, cz, scale float64) {
	// Hanging chain/rod.
	bodyTop := yTop - 0.14*scale
	bodyBot := bodyTop - 0.26*scale
	r := 0.085 * scale
	mb.iron.AddTube([3]float64{cx, yTop, cz}, [3]float64{cx, bodyTop + 0.04*scale, cz}, 0.010*scale, 0.010*scale, 6, true, true)
	// Brass cap & base.
	mb.brass.AddLatheAt(cx, cz, []sceneprop.LatheRing{
		{Y: bodyTop, R: r * 1.15},
		{Y: bodyTop + 0.05*scale, R: r * 0.45},
		{Y: bodyTop + 0.08*scale, R: r * 0.18},
	}, 8, true, true)
	mb.brass.AddLatheAt(cx, cz, []sceneprop.LatheRing{
		{Y: bodyBot - 0.03*scale, R: r * 0.65},
		{Y: bodyBot, R: r * 1.05},
	}, 8, true, true)
	// Glowing inner core.
	mb.potionGlow.AddEllipsoid(cx, 0.5*(bodyTop+bodyBot), cz, r*0.62, 0.10*scale, r*0.62, 10, 6)
	// 4 iron cage ribs.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		px := cx + math.Cos(ang)*r*0.95
		pz := cz + math.Sin(ang)*r*0.95
		mb.iron.AddTube([3]float64{px, bodyBot, pz}, [3]float64{px, bodyTop, pz}, 0.008*scale, 0.008*scale, 6, true, true)
	}
}

// --- Preset 1: Produce Stall ---

func mktBuildProduceStall(mb *mktBuilders, w, d, h, goods float64, rng *sceneprop.PropRNG) {
	counterY := min(0.88, h*0.35)
	yFront, yBack := mktAddStallFrame(mb, w, d, h, counterY, 0.09)

	// Striped fabric canopy with subtle sag curve.
	stripes := max(5, int(math.Round(w*2.4)))
	mktAddStripedCanopy(
		&mb.canvasA, &mb.canvasB,
		-w*0.54, w*0.54,
		-d*0.55, d*0.62,
		yBack+0.04, yFront+0.02,
		0.08, 0.016, stripes, 5, false,
	)

	// Slanted wooden display crates along the counter.
	crateCount := max(2, int(math.Round(w/0.75)))
	spanW := w * 0.86
	crateW := spanW/float64(crateCount) - 0.08
	crateD := min(0.56, d*0.36)
	crateH := 0.18
	for i := 0; i < crateCount; i++ {
		cx := -spanW*0.5 + (float64(i)+0.5)*(spanW/float64(crateCount))
		cz := d * 0.16
		// Rear wooden wedge propping the display crate at an inviting tilt.
		mb.timberDark.AddBox(cx-crateW*0.42, cx+crateW*0.42, counterY, counterY+0.08, cz-crateD*0.45, cz-crateD*0.18)
		mktAddCrate(mb, cx, counterY+0.02, cz, crateW, crateH, crateD, true)

		// Fill crate with stacked fruit/vegetables proportional to goods density.
		if goods > 0.05 {
			itemR := 0.055
			cols := max(2, int(crateW/(itemR*2.1)))
			rows := max(2, int(crateD/(itemR*2.1)))
			layers := 1
			if goods > 0.45 {
				layers = 2
			}
			for ly := 0; ly < layers; ly++ {
				for r := 0; r < rows; r++ {
					for c := 0; c < cols; c++ {
						if rng.Float64() > 0.25+goods*0.85 {
							continue
						}
						fx := cx - crateW*0.34 + (float64(c)+0.5)*(crateW*0.68/float64(cols)) + (rng.Float64()-0.5)*0.015
						fz := cz - crateD*0.34 + (float64(r)+0.5)*(crateD*0.68/float64(rows)) + (rng.Float64()-0.5)*0.015
						fy := counterY + 0.08 + float64(ly)*itemR*1.45
						target := &mb.produceA
						if (i+ly)%2 == 1 {
							target = &mb.produceB
						}
						rx := itemR * (0.9 + rng.Float64()*0.22)
						ry := itemR * (0.82 + rng.Float64()*0.20)
						target.AddEllipsoid(fx, fy, fz, rx, ry, rx, 8, 6)
					}
				}
			}
		}
	}

	// Grain sacks tucked under the counter and beside the stall.
	sackCount := int(math.Round(goods * 3.0))
	for i := 0; i < sackCount; i++ {
		sx := -w*0.30 + float64(i)*0.42 + (rng.Float64()-0.5)*0.05
		mktAddGrainSack(mb, sx, 0.18, d*0.02, 0.17, 0.44, 0.15)
	}
	if goods >= 0.5 {
		mktAddBarrel(mb, w*0.5+0.26, 0, d*0.18, 0.22, 0.62)
	}
}

// --- Preset 2: Weapon Stall ---

func mktBuildWeaponStall(mb *mktBuilders, w, d, h, goods float64, rng *sceneprop.PropRNG) {
	counterY := min(0.90, h*0.35)
	yFront, yBack := mktAddStallFrame(mb, w, d, h, counterY, 0.115)

	// Heavy timber planked roof awning with forged iron corner straps.
	plankCount := 6
	zBack, zFront := -d*0.58, d*0.62
	for i := 0; i < plankCount; i++ {
		t0 := float64(i) / float64(plankCount)
		t1 := float64(i+1) / float64(plankCount)
		zb0 := zBack + (zFront-zBack)*t0
		zb1 := zBack + (zFront-zBack)*t1
		yb0 := yBack + 0.04 + (yFront-yBack)*t0
		yb1 := yBack + 0.04 + (yFront-yBack)*t1
		target := &mb.timberDark
		if i%2 == 1 {
			target = &mb.timber
		}
		target.AddThickQuad(
			[3]float64{-w * 0.56, yb0, zb0},
			[3]float64{-w * 0.56, yb1, zb1},
			[3]float64{w * 0.56, yb1, zb1},
			[3]float64{w * 0.56, yb0, zb0},
			0.045,
		)
	}
	// Iron reinforcement bands on counter front corners.
	for _, sign := range []float64{-1, 1} {
		mb.iron.AddBox(sign*(w*0.5-0.02)-0.04, sign*(w*0.5-0.02)+0.04, counterY-0.08, counterY+0.01, d*0.5-0.05, d*0.5+0.09)
	}

	// Angled back weapon display rack.
	rackZ := -d * 0.36
	mb.timberDark.AddBox(-w*0.42, w*0.42, counterY+0.28, counterY+0.36, rackZ-0.04, rackZ+0.04)
	mb.timberDark.AddBox(-w*0.42, w*0.42, counterY+0.88, counterY+0.96, rackZ-0.06, rackZ+0.02)

	// Forged blades mounted on the angled display rack, count scaled by goods.
	bladeCount := int(math.Round(1 + goods*5))
	if goods <= 0.02 {
		bladeCount = 0
	}
	for i := 0; i < bladeCount; i++ {
		bx := -w*0.34 + float64(i)*(w*0.68/float64(max(bladeCount-1, 1)))
		if bladeCount == 1 {
			bx = 0
		}
		tilt := (rng.Float64() - 0.5) * 0.06
		// Blade steel.
		mb.iron.AddBox(bx-0.024, bx+0.024, counterY+0.34, counterY+1.06+tilt, rackZ+0.04, rackZ+0.062)
		// Brass crossguard & pommel.
		mb.brass.AddBox(bx-0.09, bx+0.09, counterY+0.30, counterY+0.35, rackZ+0.03, rackZ+0.075)
		mb.timberDark.AddTube([3]float64{bx, counterY + 0.14, rackZ + 0.052}, [3]float64{bx, counterY + 0.30, rackZ + 0.052}, 0.018, 0.018, 6, true, true)
		mb.brass.AddEllipsoid(bx, counterY+0.12, rackZ+0.052, 0.026, 0.026, 0.026, 8, 6)
	}

	// Round wooden & iron-rimmed shields leaning against the counter front.
	shieldCount := int(math.Round(goods * 2.0))
	for i := 0; i < shieldCount; i++ {
		sx := -w*0.28 + float64(i)*w*0.56
		sz := d*0.5 + 0.11
		sr := 0.28
		mb.timberDark.AddTube([3]float64{sx, sr + 0.02, sz - 0.03}, [3]float64{sx, sr + 0.02, sz + 0.02}, sr, sr, 14, true, true)
		mb.iron.AddTorus([3]float64{sx, sr + 0.02, sz + 0.01}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, sr, 0.018, 16, 6)
		mb.brass.AddEllipsoid(sx, sr+0.02, sz+0.035, 0.065, 0.065, 0.04, 8, 6)
	}

	// Blacksmith anvil on a timber stump beside the right flank, and barrel on left flank.
	anvilX, anvilZ := w*0.5+0.34, d*0.14
	mb.timberDark.AddTube([3]float64{anvilX, 0, anvilZ}, [3]float64{anvilX, 0.44, anvilZ}, 0.20, 0.18, 10, true, true)
	mb.iron.AddBox(anvilX-0.16, anvilX+0.16, 0.44, 0.52, anvilZ-0.11, anvilZ+0.11)
	mb.iron.AddBox(anvilX-0.10, anvilX+0.10, 0.52, 0.62, anvilZ-0.07, anvilZ+0.07)
	mb.iron.AddBox(anvilX-0.22, anvilX+0.20, 0.62, 0.72, anvilZ-0.09, anvilZ+0.09)
	mb.iron.AddTube([3]float64{anvilX + 0.20, 0.67, anvilZ}, [3]float64{anvilX + 0.36, 0.67, anvilZ}, 0.055, 0.012, 8, true, true)

	mktAddBarrel(mb, -w*0.5-0.30, 0, d*0.12, 0.23, 0.66)
}

// --- Preset 3: Potion Stall ---

func mktBuildPotionStall(mb *mktBuilders, w, d, h, goods float64, rng *sceneprop.PropRNG) {
	counterY := min(0.88, h*0.34)
	yFront, yBack := mktAddStallFrame(mb, w, d, h, counterY, 0.085)

	// Velvet-draped awning (cloth + canvasA accent stripes) with scalloped front.
	stripes := max(5, int(math.Round(w*2.2)))
	mktAddStripedCanopy(
		&mb.cloth, &mb.canvasA,
		-w*0.54, w*0.54,
		-d*0.55, d*0.64,
		yBack+0.04, yFront+0.02,
		0.09, 0.018, stripes, 5, true,
	)

	// Brass corner finials on the front posts.
	for _, sign := range []float64{-1, 1} {
		px := sign * (w*0.5 - 0.045)
		pz := d*0.5 - 0.045
		mb.brass.AddEllipsoid(px, yFront+0.08, pz, 0.055, 0.075, 0.055, 10, 8)
	}

	// Tiered wooden apothecary shelves along the back wall.
	shelfZ := -d * 0.34
	shelfLevels := []float64{counterY + 0.36, counterY + 0.78}
	for _, sy := range shelfLevels {
		mb.timber.AddBox(-w*0.44, w*0.44, sy-0.025, sy, shelfZ-0.14, shelfZ+0.14)
	}

	// Helper to emit one glowing glass potion flask/vial resting on yBase.
	addFlask := func(fx, yBase, fz, scale float64, tall bool) {
		if tall {
			r := 0.042 * scale
			bodyH := 0.16 * scale
			mb.potionGlow.AddTube([3]float64{fx, yBase + 0.01, fz}, [3]float64{fx, yBase + bodyH*0.82, fz}, r*0.86, r*0.82, 10, true, true)
			mb.glass.AddTube([3]float64{fx, yBase, fz}, [3]float64{fx, yBase + bodyH, fz}, r, r*0.92, 10, true, false)
			mb.glass.AddTube([3]float64{fx, yBase + bodyH, fz}, [3]float64{fx, yBase + bodyH + 0.05*scale, fz}, r*0.42, r*0.48, 8, false, true)
			mb.timberDark.AddTube([3]float64{fx, yBase + bodyH + 0.04*scale, fz}, [3]float64{fx, yBase + bodyH + 0.08*scale, fz}, r*0.36, r*0.32, 8, true, true)
		} else {
			r := 0.068 * scale
			mb.potionGlow.AddEllipsoid(fx, yBase+r*0.92, fz, r*0.88, r*0.82, r*0.88, 10, 8)
			mb.glass.AddTube([3]float64{fx, yBase + r*1.55, fz}, [3]float64{fx, yBase + r*2.35, fz}, r*0.36, r*0.44, 8, false, true)
			mb.timberDark.AddTube([3]float64{fx, yBase + r*2.25, fz}, [3]float64{fx, yBase + r*2.65, fz}, r*0.30, r*0.26, 8, true, true)
		}
	}

	// Populate counter and both back shelves with potion flasks scaled by goods.
	if goods > 0.02 {
		counterFlasks := max(2, int(math.Round(goods*8)))
		for i := 0; i < counterFlasks; i++ {
			fx := -w*0.38 + float64(i)*(w*0.76/float64(max(counterFlasks-1, 1))) + (rng.Float64()-0.5)*0.04
			fz := d*0.18 + (rng.Float64()-0.5)*0.18
			addFlask(fx, counterY, fz, 0.85+rng.Float64()*0.35, i%2 == 0)
		}
		for li, sy := range shelfLevels {
			shelfFlasks := max(2, int(math.Round(goods*7)))
			for i := 0; i < shelfFlasks; i++ {
				fx := -w*0.36 + float64(i)*(w*0.72/float64(max(shelfFlasks-1, 1)))
				addFlask(fx, sy, shelfZ+(rng.Float64()-0.5)*0.06, 0.78+rng.Float64()*0.30, (i+li)%2 == 1)
			}
		}
	}

	// Hanging wrought-iron bracket & glowing apothecary lantern on the right front corner.
	hookX := w*0.5 + 0.14
	hookY := yFront - 0.14
	hookZ := d*0.5 + 0.12
	mb.iron.AddTube([3]float64{w*0.5 - 0.05, hookY, d*0.5 - 0.05}, [3]float64{hookX, hookY, hookZ}, 0.015, 0.015, 6, true, true)
	mktAddLantern(mb, hookX, hookY, hookZ, 1.0)
}

// --- Preset 4: Fabric Stall ---

func mktBuildFabricStall(mb *mktBuilders, w, d, h, goods float64, rng *sceneprop.PropRNG) {
	counterY := min(0.86, h*0.32)
	yFront, yBack := mktAddStallFrame(mb, w, d, h, counterY, 0.09)

	// Scalloped bazaar canopy.
	stripes := max(6, int(math.Round(w*2.6)))
	mktAddStripedCanopy(
		&mb.canvasA, &mb.canvasB,
		-w*0.56, w*0.56,
		-d*0.56, d*0.66,
		yBack+0.05, yFront+0.02,
		0.11, 0.016, stripes, 5, true,
	)

	// Overhead brass display rod for draped silk bolts.
	rodY := yFront - 0.28
	rodZ := -d * 0.12
	mb.brass.AddTube([3]float64{-w * 0.48, rodY, rodZ}, [3]float64{w * 0.48, rodY, rodZ}, 0.018, 0.018, 8, true, true)

	// Draped cloth banners hanging from the overhead rod.
	drapeCount := int(math.Round(1 + goods*4))
	if goods <= 0.02 {
		drapeCount = 0
	}
	clothTargets := []*mktMeshBuilder{&mb.cloth, &mb.canvasA, &mb.canvasB}
	for i := 0; i < drapeCount; i++ {
		cx := -w*0.36 + float64(i)*(w*0.72/float64(max(drapeCount-1, 1)))
		if drapeCount == 1 {
			cx = 0
		}
		dw := min(0.32, w*0.18)
		dh := 0.72 + rng.Float64()*0.28
		t := clothTargets[i%len(clothTargets)]
		t.AddThickQuad(
			[3]float64{cx - dw*0.5, rodY, rodZ + 0.02},
			[3]float64{cx - dw*0.5, rodY - dh, rodZ + 0.06},
			[3]float64{cx + dw*0.5, rodY - dh, rodZ + 0.06},
			[3]float64{cx + dw*0.5, rodY, rodZ + 0.02},
			0.018,
		)
	}

	// Stacked horizontal fabric bolts on the counter.
	boltCount := int(math.Round(goods * 6))
	for i := 0; i < boltCount; i++ {
		col := i % 3
		row := i / 3
		bx := -w*0.30 + float64(col)*w*0.30
		by := counterY + 0.075 + float64(row)*0.135
		bz := d*0.18 - float64(row)*0.04
		t := clothTargets[(i+1)%len(clothTargets)]
		t.AddTube([3]float64{bx - 0.24, by, bz}, [3]float64{bx + 0.24, by, bz}, 0.072, 0.072, 12, true, true)
	}

	// Rolled carpets/rugs leaning against both front posts.
	rugCount := int(math.Round(goods * 4))
	for i := 0; i < rugCount; i++ {
		side := -1.0
		if i%2 == 1 {
			side = 1.0
		}
		slot := float64(i / 2)
		rx := side * (w*0.5 + 0.12 + slot*0.16)
		rz := d*0.38 - slot*0.16
		t := clothTargets[(i+2)%len(clothTargets)]
		t.AddTube(
			[3]float64{rx, 0, rz + 0.14},
			[3]float64{rx - side*0.14, 1.25 + rng.Float64()*0.25, rz - 0.08},
			0.078, 0.074, 12, true, true,
		)
	}
}

// --- Preset 5: Merchant Cart ---

func mktBuildMerchantCart(mb *mktBuilders, w, d, h, goods float64, rng *sceneprop.PropRNG) {
	wheelR := min(0.46, h*0.24)
	bedW := w * 0.78
	bedL := d * 0.62
	bedY := wheelR + 0.08
	axleZ := -d * 0.06

	// Iron-capped wooden axle.
	mb.timberDark.AddTube([3]float64{-w * 0.5, wheelR, axleZ}, [3]float64{w * 0.5, wheelR, axleZ}, 0.045, 0.045, 10, true, true)

	// Two spoked wooden wheels with iron tire rims resting at Y = 0.
	for _, sign := range []float64{-1, 1} {
		wx := sign * (w*0.5 - 0.05)
		// Outer wooden rim & iron tire.
		mb.timber.AddTorus([3]float64{wx, wheelR, axleZ}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, [3]float64{1, 0, 0}, wheelR-0.025, 0.032, 20, 8)
		mb.iron.AddTorus([3]float64{wx, wheelR, axleZ}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, [3]float64{1, 0, 0}, wheelR, 0.014, 20, 6)
		// Hub.
		mb.timberDark.AddTube([3]float64{wx - 0.06, wheelR, axleZ}, [3]float64{wx + 0.06, wheelR, axleZ}, 0.075, 0.075, 10, true, true)
		// 8 radial spokes.
		for si := 0; si < 8; si++ {
			ang := float64(si) * math.Pi / 4.0
			mb.timber.AddTube(
				[3]float64{wx, wheelR, axleZ},
				[3]float64{wx, wheelR + math.Sin(ang)*(wheelR-0.04), axleZ + math.Cos(ang)*(wheelR-0.04)},
				0.020, 0.018, 6, true, true,
			)
		}
	}

	// Slatted cargo bed floor & side rails.
	bedZ0 := axleZ - bedL*0.48
	bedZ1 := axleZ + bedL*0.52
	mb.timber.AddBeveledBox(-bedW*0.5, bedW*0.5, bedY-0.05, bedY, bedZ0, bedZ1, 0.01)

	sideH := min(0.42, h*0.22)
	// Corner stakes & horizontal slats.
	for _, sx := range []float64{-bedW * 0.48, bedW * 0.48} {
		for _, sz := range []float64{bedZ0 + 0.04, 0.5 * (bedZ0 + bedZ1), bedZ1 - 0.04} {
			mb.timberDark.AddBox(sx-0.03, sx+0.03, bedY, bedY+sideH, sz-0.03, sz+0.03)
		}
		for rail := 0; rail < 2; rail++ {
			ry := bedY + sideH*0.36 + float64(rail)*sideH*0.44
			mb.timber.AddBox(sx-0.02, sx+0.02, ry-0.04, ry+0.04, bedZ0, bedZ1)
		}
	}
	// Back & front tailgate planks.
	mb.timber.AddBox(-bedW*0.48, bedW*0.48, bedY, bedY+sideH*0.85, bedZ0-0.02, bedZ0+0.03)
	mb.timber.AddBox(-bedW*0.48, bedW*0.48, bedY, bedY+sideH*0.70, bedZ1-0.03, bedZ1+0.02)

	// Twin forward pulling shafts (+Z) and front rest legs touching Y = 0.
	shaftZEnd := d * 0.5
	for _, sx := range []float64{-bedW * 0.34, bedW * 0.34} {
		mb.timber.AddTube([3]float64{sx, bedY - 0.03, bedZ1 - 0.1}, [3]float64{sx, bedY + 0.04, shaftZEnd}, 0.032, 0.026, 8, true, true)
		mb.timberDark.AddTube([3]float64{sx, 0, bedZ1 - 0.08}, [3]float64{sx, bedY - 0.03, bedZ1 - 0.08}, 0.028, 0.028, 8, true, true)
	}

	// Arched canvas hood over bent timber ribs.
	hoodBaseY := bedY + sideH
	archH := max(0.45, h-hoodBaseY)
	ribSegs := 8
	for _, rz := range []float64{bedZ0 + 0.06, 0.5 * (bedZ0 + bedZ1), bedZ1 - 0.06} {
		prev := [3]float64{-bedW * 0.48, hoodBaseY, rz}
		for i := 1; i <= ribSegs; i++ {
			ang := math.Pi * (1.0 - float64(i)/float64(ribSegs))
			cur := [3]float64{math.Cos(ang) * bedW * 0.48, hoodBaseY + math.Sin(ang)*archH, rz}
			mb.timberDark.AddTube(prev, cur, 0.018, 0.018, 6, true, true)
			prev = cur
		}
	}
	for i := 0; i < ribSegs; i++ {
		a0 := math.Pi * (1.0 - float64(i)/float64(ribSegs))
		a1 := math.Pi * (1.0 - float64(i+1)/float64(ribSegs))
		x0, y0 := math.Cos(a0)*bedW*0.50, hoodBaseY+math.Sin(a0)*archH
		x1, y1 := math.Cos(a1)*bedW*0.50, hoodBaseY+math.Sin(a1)*archH
		target := &mb.canvasA
		if i%2 == 1 {
			target = &mb.canvasB
		}
		target.AddThickQuad(
			[3]float64{x0, y0, bedZ0},
			[3]float64{x0, y0, bedZ1},
			[3]float64{x1, y1, bedZ1},
			[3]float64{x1, y1, bedZ0},
			0.016,
		)
	}

	// Loaded cargo: crates and burlap sacks scaled by goods.
	if goods > 0.05 {
		mktAddCrate(mb, -bedW*0.20, bedY, axleZ-bedL*0.14, bedW*0.44, 0.34, bedL*0.36, false)
		if goods > 0.35 {
			mktAddGrainSack(mb, bedW*0.20, bedY, axleZ-bedL*0.10, 0.18, 0.42, 0.16)
		}
		if goods > 0.60 {
			mktAddGrainSack(mb, -bedW*0.16+(rng.Float64()-0.5)*0.04, bedY, axleZ+bedL*0.24, 0.17, 0.38, 0.15)
			mktAddCrate(mb, bedW*0.18, bedY, axleZ+bedL*0.22, bedW*0.36, 0.28, bedL*0.30, true)
		}
	}
}

// --- Preset 6: Barrel Cluster ---

func mktBuildBarrelCluster(mb *mktBuilders, w, d, h, goods float64, rng *sceneprop.PropRNG) {
	s := min(w/2.2, d/1.8)
	barrelH := min(0.86*s, h*0.72)
	barrelR := 0.28 * s

	// Primary upright oak barrel group.
	mktAddBarrel(mb, -0.34*s, 0, -0.18*s, barrelR, barrelH)
	mktAddBarrel(mb, 0.26*s, 0, -0.26*s, barrelR*0.92, barrelH*0.94)

	// Wooden shipping crates beside and stacked behind.
	crateS := 0.56 * s
	mktAddCrate(mb, -0.58*s, 0, 0.34*s, crateS, crateS*0.88, crateS, false)
	if goods >= 0.30 {
		mktAddCrate(mb, -0.54*s+(rng.Float64()-0.5)*0.04, crateS*0.88, 0.30*s, crateS*0.72, crateS*0.64, crateS*0.72, false)
	}

	// Tied burlap grain sacks leaning against the barrels.
	sackCount := max(1, int(math.Round(1+goods*3)))
	sackCoords := [][2]float64{
		{0.34 * s, 0.30 * s},
		{0.66 * s, 0.14 * s},
		{-0.02 * s, 0.42 * s},
		{0.58 * s, -0.34 * s},
	}
	for i := 0; i < min(sackCount, len(sackCoords)); i++ {
		jx := (rng.Float64() - 0.5) * 0.05 * s
		jz := (rng.Float64() - 0.5) * 0.05 * s
		mktAddGrainSack(mb, sackCoords[i][0]+jx, 0, sackCoords[i][1]+jz, 0.21*s, 0.56*s, 0.18*s)
	}

	// Extra side barrel when goods density is high.
	if goods >= 0.65 {
		mktAddBarrel(mb, 0.02*s, 0, -0.54*s, barrelR*0.86, barrelH*0.88)
	}
}

// --- Preset 7: Bazaar Tent ---

func mktBuildBazaarTent(mb *mktBuilders, w, d, h, goods float64, rng *sceneprop.PropRNG) {
	rx, rz := w*0.46, d*0.46
	eaveY := h * 0.56
	peakY := h * 0.92

	// Center pole & ornate brass spire finial.
	mb.timber.AddTube([3]float64{0, 0, 0}, [3]float64{0, peakY + 0.08, 0}, 0.058, 0.048, 10, true, true)
	mb.brass.AddEllipsoid(0, peakY+0.14, 0, 0.08, 0.08, 0.08, 10, 8)
	mb.brass.AddTube([3]float64{0, peakY + 0.18, 0}, [3]float64{0, h, 0}, 0.042, 0.008, 8, true, true)

	// 8-sided octagonal pavilion roof with alternating striped gores and slight inward sag.
	sides := 8
	ringSegs := 4
	for i := 0; i < sides; i++ {
		a0 := (float64(i) + 0.5) / float64(sides) * 2 * math.Pi
		a1 := (float64(i+1) + 0.5) / float64(sides) * 2 * math.Pi
		target := &mb.canvasA
		if i%2 == 1 {
			target = &mb.canvasB
		}
		for ri := 0; ri < ringSegs; ri++ {
			t0 := float64(ri) / float64(ringSegs)
			t1 := float64(ri+1) / float64(ringSegs)
			r0x, r0z := rx*t0, rz*t0
			r1x, r1z := rx*t1, rz*t1
			// Concave desert pavilion swoop.
			y0 := peakY + (eaveY-peakY)*t0 - 0.14*t0*(1-t0)
			y1 := peakY + (eaveY-peakY)*t1 - 0.14*t1*(1-t1)
			p00 := [3]float64{math.Sin(a0) * r0x, y0, math.Cos(a0) * r0z}
			p01 := [3]float64{math.Sin(a1) * r0x, y0, math.Cos(a1) * r0z}
			p10 := [3]float64{math.Sin(a0) * r1x, y1, math.Cos(a0) * r1z}
			p11 := [3]float64{math.Sin(a1) * r1x, y1, math.Cos(a1) * r1z}
			target.AddThickQuad(p00, p10, p11, p01, 0.018)
		}

		// Corner eave pole + guy rope + iron ground peg.
		px := math.Sin(a0) * rx * 0.96
		pz := math.Cos(a0) * rz * 0.96
		mb.timberDark.AddTube([3]float64{px, 0, pz}, [3]float64{px, eaveY, pz}, 0.028, 0.024, 6, true, true)
		pegX := math.Sin(a0) * rx * 1.18
		pegZ := math.Cos(a0) * rz * 1.18
		mb.burlap.AddTube([3]float64{px, eaveY - 0.04, pz}, [3]float64{pegX, 0.06, pegZ}, 0.010, 0.010, 6, true, true)
		mb.iron.AddTube([3]float64{pegX, 0, pegZ}, [3]float64{pegX, 0.16, pegZ}, 0.016, 0.012, 6, true, true)

		// Side wall panels (leave front entrance facing +Z open with parted cloth flaps).
		midAng := 0.5 * (a0 + a1)
		if math.Cos(midAng) < 0.72 {
			mb.cloth.AddThickQuad(
				[3]float64{math.Sin(a0) * rx * 0.95, eaveY, math.Cos(a0) * rz * 0.95},
				[3]float64{math.Sin(a0) * rx * 0.95, 0.02, math.Cos(a0) * rz * 0.95},
				[3]float64{math.Sin(a1) * rx * 0.95, 0.02, math.Cos(a1) * rz * 0.95},
				[3]float64{math.Sin(a1) * rx * 0.95, eaveY, math.Cos(a1) * rz * 0.95},
				0.016,
			)
		} else {
			// Parted open entrance flaps tied back to the front posts.
			for _, ang := range []float64{a0, a1} {
				fx, fz := math.Sin(ang)*rx*0.95, math.Cos(ang)*rz*0.95
				mb.cloth.AddThickQuad(
					[3]float64{fx, eaveY, fz},
					[3]float64{fx * 0.85, 0.02, fz * 0.96},
					[3]float64{fx * 0.55, 0.02, fz * 0.99},
					[3]float64{fx * 0.65, eaveY, fz * 0.98},
					0.016,
				)
			}
		}
	}

	// Woven carpet floor inside the pavilion.
	mb.cloth.AddBox(-rx*0.72, rx*0.72, 0.0, 0.024, -rz*0.72, rz*0.72)
	mb.canvasA.AddBox(-rx*0.58, rx*0.58, 0.024, 0.032, -rz*0.58, rz*0.58)

	// Interior bazaar cushions, crates, and hanging lantern scaled by goods.
	if goods > 0.1 {
		mktAddCrate(mb, -rx*0.38, 0.032, -rz*0.34, 0.52, 0.44, 0.46, false)
		mktAddGrainSack(mb, rx*0.34+(rng.Float64()-0.5)*0.08, 0.032, -rz*0.32, 0.22, 0.54, 0.20)
	}
	if goods > 0.45 {
		mktAddLantern(mb, 0.22, eaveY-0.02, rz*0.36, 0.95)
		mb.canvasB.AddEllipsoid(-rx*0.28, 0.14, rz*0.24, 0.28, 0.11, 0.24, 10, 6)
	}
}

// --- Preset 8: Market Square Diorama ---

func mktBuildMarketSquare(mb *mktBuilders, w, d, h, goods float64, rng *sceneprop.PropRNG) {
	hw, hd := w*0.5, d*0.5
	plazaH := 0.08

	// Cobblestone plaza slab with raised stone curb border.
	mb.cobble.AddBeveledBox(-hw, hw, 0, plazaH, -hd, hd, 0.02)
	// Grid of slightly varied cobblestone pavers across the square.
	cols := max(6, int(math.Round(w*1.1)))
	rows := max(6, int(math.Round(d*1.1)))
	cellW := (w - 0.30) / float64(cols)
	cellD := (d - 0.30) / float64(rows)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			px := -hw + 0.15 + (float64(c)+0.5)*cellW
			pz := -hd + 0.15 + (float64(r)+0.5)*cellD
			ph := plazaH + 0.012 + rng.Float64()*0.014
			mb.cobble.AddBox(px-cellW*0.44, px+cellW*0.44, plazaH, ph, pz-cellD*0.44, pz+cellD*0.44)
		}
	}

	// Scale sub-stalls cleanly to fit the plaza perimeter.
	stallScale := min(w/10.0, d/10.0)
	stallW := 2.7 * stallScale
	stallD := 1.75 * stallScale
	stallH := min(h, 2.65*stallScale)
	ringX := hw - stallD*0.65 - 0.35*stallScale
	ringZ := hd - stallD*0.65 - 0.35*stallScale

	// 4 varied stalls framing the cobblestone square and facing inward.
	m1 := mb.Mark()
	mktBuildProduceStall(mb, stallW, stallD, stallH, goods, rng)
	mb.TransformSince(m1, -ringX*0.58, plazaH, -ringZ, 0.12)

	m2 := mb.Mark()
	mktBuildPotionStall(mb, stallW*0.95, stallD, stallH, goods, rng)
	mb.TransformSince(m2, ringX*0.58, plazaH, -ringZ, -0.14)

	m3 := mb.Mark()
	mktBuildWeaponStall(mb, stallW, stallD, stallH, goods, rng)
	mb.TransformSince(m3, -ringX, plazaH, ringZ*0.18, math.Pi*0.5-0.10)

	m4 := mb.Mark()
	mktBuildFabricStall(mb, stallW, stallD, stallH, goods, rng)
	mb.TransformSince(m4, ringX, plazaH, ringZ*0.18, -math.Pi*0.5+0.10)

	// Central wrought-iron lantern post on a stone plinth.
	postH := max(2.6, h*0.95)
	mb.cobble.AddBeveledBox(-0.42, 0.42, plazaH, plazaH+0.26, -0.42, 0.42, 0.03)
	mb.iron.AddTube([3]float64{0, plazaH + 0.26, 0}, [3]float64{0, plazaH + postH, 0}, 0.065, 0.042, 10, true, true)
	mb.brass.AddEllipsoid(0, plazaH+postH+0.08, 0, 0.08, 0.10, 0.08, 10, 8)
	for _, sign := range []float64{-1, 1} {
		armX := sign * 0.44
		armY := plazaH + postH - 0.24
		mb.iron.AddTube([3]float64{0, armY, 0}, [3]float64{armX, armY, 0}, 0.018, 0.016, 6, true, true)
		mktAddLantern(mb, armX, armY, 0, 1.0)
	}

	// Parked merchant cart & corner barrel cluster inside the square.
	mc := mb.Mark()
	mktBuildMerchantCart(mb, 1.35*stallScale, 2.25*stallScale, 1.85*stallScale, goods, rng)
	mb.TransformSince(mc, -ringX*0.36, plazaH, ringZ*0.64, 0.72)

	mbc := mb.Mark()
	mktBuildBarrelCluster(mb, 1.85*stallScale, 1.55*stallScale, 1.15*stallScale, goods, rng)
	mb.TransformSince(mbc, ringX*0.42, plazaH, ringZ*0.66, -0.45)
}

// BuildMarketSceneYAML constructs and validates a ready-to-render NSGo Game version-4
// SceneDoc referencing glbRef, framed with golden-hour market lighting and a hero 3/4 camera.
func BuildMarketSceneYAML(glbRef string, stats MarketStats) ([]byte, error) {
	w := stats.Bounds.Max[0] - stats.Bounds.Min[0]
	d := stats.Bounds.Max[2] - stats.Bounds.Min[2]
	h := stats.Bounds.Max[1] - stats.Bounds.Min[1]
	cx := 0.5 * (stats.Bounds.Min[0] + stats.Bounds.Max[0])
	cy := max(0.5, stats.Bounds.Min[1]+h*0.44)
	cz := 0.5 * (stats.Bounds.Min[2] + stats.Bounds.Max[2])
	radius := max(1.6, 0.5*math.Sqrt(w*w+d*d+h*h))

	// Golden-hour hero 3/4 camera looking toward the front (+Z) of the stall/square.
	camX := cx + radius*1.45
	camY := max(1.6, cy+radius*0.68)
	camZ := cz + radius*1.85
	pitch, yaw := LookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.1)
	far := float32(math.Max(200, radius*25))

	title := "Market " + stats.Type
	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    title,
		Layers: []sceneformat.LayerDoc{
			{
				Name: "main",
				Objects: []sceneformat.ObjectDoc{
					{
						ID:   "market_cam",
						Name: "Market Hero Camera",
						X:    RoundF32Signed(camX),
						Y:    RoundF32Signed(camY),
						PosZ: RoundF32Signed(camZ),
						RotX: RoundF32Signed(pitch),
						RotY: RoundF32Signed(yaw),
						Camera: &sceneformat.Camera3DDoc{
							FOV:     &fov,
							Near:    &near,
							Far:     &far,
							Current: true,
						},
					},
					{
						ID:     "market_asset",
						Name:   title,
						Groups: []string{"market", stats.Type, stats.Palette},
						Model:  glbRef,
					},
				},
			},
		},
	}

	if _, err := scenelighting.ApplyMood(doc, "sunset", scenelighting.MoodOptions{Intensity: 1.05, Fog: 0.22}); err != nil {
		return nil, fmt.Errorf("scene: apply market mood: %w", err)
	}
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate market scene: %w", err)
	}
	encoded, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode market scene: %w", err)
	}
	return encoded, nil
}
