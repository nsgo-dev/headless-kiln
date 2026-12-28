package sceneprop

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural RPG & shooter game pickup, collectible, and loot container types.
const (
	PickupTypeHealthPotion  = "health-potion"
	PickupTypeManaPotion    = "mana-potion"
	PickupTypeCoinStack     = "coin-stack"
	PickupTypeGemCrystal    = "gem-crystal"
	PickupTypeAmmoCrate     = "ammo-crate"
	PickupTypeMedkit        = "medkit"
	PickupTypeKeycard       = "keycard"
	PickupTypeTreasureChest = "treasure-chest"
	PickupTypeOrbRelic      = "orb-relic"
)

// Supported rarity tiers that tune metallic trim and emissive glow color.
const (
	PickupRarityCommon    = "common"
	PickupRarityUncommon  = "uncommon"
	PickupRarityRare      = "rare"
	PickupRarityEpic      = "epic"
	PickupRarityLegendary = "legendary"
)

// Supported pivot modes for generated pickups.
const (
	PickupPivotBottom = "bottom"
	PickupPivotCenter = "center"
)

// Default parameters for procedural game pickup generation.
const (
	DefaultPickupType     = PickupTypeHealthPotion
	DefaultPickupRarity   = PickupRarityCommon
	DefaultPickupPivot    = PickupPivotBottom
	DefaultPickupOpen     = 0.0
	DefaultPickupEmissive = 2.5
	DefaultPickupScale    = 1.0
	DefaultPickupSeed     = int64(1)
)

// PickupTypes returns all 9 supported pickup types in canonical order.
func PickupTypes() []string {
	return []string{
		PickupTypeHealthPotion,
		PickupTypeManaPotion,
		PickupTypeCoinStack,
		PickupTypeGemCrystal,
		PickupTypeAmmoCrate,
		PickupTypeMedkit,
		PickupTypeKeycard,
		PickupTypeTreasureChest,
		PickupTypeOrbRelic,
	}
}

// PickupRarities returns all 5 supported rarity tiers in canonical order.
func PickupRarities() []string {
	return []string{
		PickupRarityCommon,
		PickupRarityUncommon,
		PickupRarityRare,
		PickupRarityEpic,
		PickupRarityLegendary,
	}
}

// PickupPivots returns all supported pivot modes in canonical order.
func PickupPivots() []string {
	return []string{
		PickupPivotBottom,
		PickupPivotCenter,
	}
}

// PickupSpec configures procedural game pickup, collectible, and loot container generation.
type PickupSpec struct {
	Type             string  `json:"type"`
	Rarity           string  `json:"rarity,omitempty"`
	Pivot            string  `json:"pivot,omitempty"`
	Open             float64 `json:"open,omitempty"`
	Emissive         float64 `json:"emissive,omitempty"`
	EmissiveExplicit bool    `json:"-"`
	Scale            float64 `json:"scale,omitempty"`
	Seed             int64   `json:"seed,omitempty"`
}

// PickupStats summarizes a generated procedural game pickup mesh.
type PickupStats struct {
	Type        string         `json:"type"`
	Rarity      string         `json:"rarity"`
	Pivot       string         `json:"pivot"`
	Open        float64        `json:"open"`
	Emissive    float64        `json:"emissive"`
	Scale       float64        `json:"scale"`
	Seed        int64          `json:"seed"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasTangents bool           `json:"hasTangents"`
}

type pickupRarityPalette struct {
	trimColor     math3d.Vec4
	trimMetallic  float32
	trimRoughness float32
	glowColor     math3d.Vec4
}

type resolvedPickupSpec struct {
	pickupType string
	rarity     string
	pivot      string
	open       float64
	emissive   float64
	scale      float64
	seed       int64
	palette    pickupRarityPalette
}

func pickupColor(hex string) math3d.Vec4 {
	c, err := scenescatter.ParseCurveColor(hex)
	if err != nil {
		return math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}
	}
	return c
}

func resolvePickupRarityPalette(rarity string) (pickupRarityPalette, bool) {
	switch rarity {
	case PickupRarityCommon:
		return pickupRarityPalette{
			trimColor:     pickupColor("#b8c0c8"),
			trimMetallic:  0.88,
			trimRoughness: 0.32,
			glowColor:     pickupColor("#f0f5ff"),
		}, true
	case PickupRarityUncommon:
		return pickupRarityPalette{
			trimColor:     pickupColor("#7ea888"),
			trimMetallic:  0.90,
			trimRoughness: 0.28,
			glowColor:     pickupColor("#2ee66b"),
		}, true
	case PickupRarityRare:
		return pickupRarityPalette{
			trimColor:     pickupColor("#74a4e8"),
			trimMetallic:  0.92,
			trimRoughness: 0.25,
			glowColor:     pickupColor("#2b8cff"),
		}, true
	case PickupRarityEpic:
		return pickupRarityPalette{
			trimColor:     pickupColor("#b27ee8"),
			trimMetallic:  0.94,
			trimRoughness: 0.22,
			glowColor:     pickupColor("#b042ff"),
		}, true
	case PickupRarityLegendary:
		return pickupRarityPalette{
			trimColor:     pickupColor("#f0be42"),
			trimMetallic:  0.96,
			trimRoughness: 0.18,
			glowColor:     pickupColor("#ffaa1a"),
		}, true
	default:
		return pickupRarityPalette{}, false
	}
}

func resolvePickupSpec(spec PickupSpec) (resolvedPickupSpec, error) {
	pickupType := strings.ToLower(strings.TrimSpace(spec.Type))
	if pickupType == "" {
		pickupType = DefaultPickupType
	}
	validType := false
	for _, t := range PickupTypes() {
		if pickupType == t {
			validType = true
			break
		}
	}
	if !validType {
		return resolvedPickupSpec{}, fmt.Errorf("scene: unsupported pickup type %q (want one of: %s)", spec.Type, strings.Join(PickupTypes(), ", "))
	}

	rarity := strings.ToLower(strings.TrimSpace(spec.Rarity))
	if rarity == "" {
		rarity = DefaultPickupRarity
	}
	palette, ok := resolvePickupRarityPalette(rarity)
	if !ok {
		return resolvedPickupSpec{}, fmt.Errorf("scene: unsupported pickup rarity %q (want one of: %s)", spec.Rarity, strings.Join(PickupRarities(), ", "))
	}

	pivot := strings.ToLower(strings.TrimSpace(spec.Pivot))
	if pivot == "" {
		pivot = DefaultPickupPivot
	}
	if pivot != PickupPivotBottom && pivot != PickupPivotCenter {
		return resolvedPickupSpec{}, fmt.Errorf("scene: unsupported pickup pivot %q (want one of: %s)", spec.Pivot, strings.Join(PickupPivots(), ", "))
	}

	if math.IsNaN(spec.Open) || math.IsInf(spec.Open, 0) || spec.Open < 0 || spec.Open > 1 {
		return resolvedPickupSpec{}, fmt.Errorf("scene: pickup open must be in [0, 1], got %v", spec.Open)
	}

	emissive := spec.Emissive
	if !spec.EmissiveExplicit && emissive == 0 {
		emissive = DefaultPickupEmissive
	}
	if math.IsNaN(emissive) || math.IsInf(emissive, 0) || emissive < 0 {
		return resolvedPickupSpec{}, fmt.Errorf("scene: pickup emissive must be >= 0, got %v", spec.Emissive)
	}

	scale := spec.Scale
	if scale == 0 {
		scale = DefaultPickupScale
	}
	if !IsPositiveFinite(scale) {
		return resolvedPickupSpec{}, fmt.Errorf("scene: pickup scale must be positive, got %v", spec.Scale)
	}

	return resolvedPickupSpec{
		pickupType: pickupType,
		rarity:     rarity,
		pivot:      pivot,
		open:       spec.Open,
		emissive:   emissive,
		scale:      scale,
		seed:       spec.Seed,
		palette:    palette,
	}, nil
}

// pickupMeshBuilder extends weaponMeshBuilder with rigid transforms and pickup-specific primitives.
type pickupMeshBuilder struct {
	weaponMeshBuilder
}

func (b *pickupMeshBuilder) Translate(dx, dy, dz float64) {
	fx, fy, fz := float32(dx), float32(dy), float32(dz)
	for i := range b.Pos {
		b.Pos[i].X += fx
		b.Pos[i].Y += fy
		b.Pos[i].Z += fz
	}
}

// rotateAroundXAxis pivots all vertices and normals around the line (y = pivotY, z = pivotZ)
// by angleRad such that positive angle tilts +Z upward toward +Y.
func (b *pickupMeshBuilder) rotateAroundXAxis(pivotY, pivotZ, angleRad float64) {
	if math.Abs(angleRad) < 1e-12 {
		return
	}
	ca, sa := math.Cos(angleRad), math.Sin(angleRad)
	for i := range b.Pos {
		dy := float64(b.Pos[i].Y) - pivotY
		dz := float64(b.Pos[i].Z) - pivotZ
		b.Pos[i].Y = float32(pivotY + dy*ca + dz*sa)
		b.Pos[i].Z = float32(pivotZ - dy*sa + dz*ca)
	}
	for i := range b.Nrm {
		ny := float64(b.Nrm[i].Y)
		nz := float64(b.Nrm[i].Z)
		b.Nrm[i].Y = float32(ny*ca + nz*sa)
		b.Nrm[i].Z = float32(-ny*sa + nz*ca)
	}
}

func (b *pickupMeshBuilder) InternalAppendFrom(other *pickupMeshBuilder) {
	if len(other.Pos) == 0 || len(other.Idx) == 0 {
		return
	}
	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos, other.Pos...)
	b.Nrm = append(b.Nrm, other.Nrm...)
	b.Uv = append(b.Uv, other.Uv...)
	for _, idx := range other.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

// addBeveledBox emits a box centered at center with extents (sx, sy, sz) and chamfer bevel.
func (b *pickupMeshBuilder) AddBeveledBox(center [3]float64, sx, sy, sz, bevel float64) {
	maxB := 0.45 * min(sx, min(sy, sz))
	bv := min(bevel, maxB)
	if bv <= 1e-6 {
		b.AddBox(
			center[0]-sx*0.5, center[0]+sx*0.5,
			center[1]-sy*0.5, center[1]+sy*0.5,
			center[2]-sz*0.5, center[2]+sz*0.5,
		)
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	// Build a chamfered octagonal cross-section in XZ and loft across 4 Y rings (bottom bevel -> wall -> top bevel).
	profile := func(y, rx, rz, c float64) [][3]float64 {
		cx := max(rx-c, 1e-5)
		cz := max(rz-c, 1e-5)
		return [][3]float64{
			{center[0] + cx, y, center[2] + rz},
			{center[0] + rx, y, center[2] + cz},
			{center[0] + rx, y, center[2] - cz},
			{center[0] + cx, y, center[2] - rz},
			{center[0] - cx, y, center[2] - rz},
			{center[0] - rx, y, center[2] - cz},
			{center[0] - rx, y, center[2] + cz},
			{center[0] - cx, y, center[2] + rz},
		}
	}
	rings := [][][3]float64{
		profile(center[1]-hy, hx-bv, hz-bv, bv*0.5),
		profile(center[1]-hy+bv, hx, hz, bv),
		profile(center[1]+hy-bv, hx, hz, bv),
		profile(center[1]+hy, hx-bv, hz-bv, bv*0.5),
	}
	b.AddLoftedRings(rings, true, true, false)
}

// addBeveledCoin emits a single gold coin with chamfered edges and a raised embossed center medallion
// in local axes (ax, ay, az) where ay is the coin's up normal.
func (b *pickupMeshBuilder) addBeveledCoin(center, ax, ay, az [3]float64, radius, thickness float64, segs int) {
	if segs < 10 {
		segs = 10
	}
	halfT := thickness * 0.5
	bevel := min(thickness*0.26, radius*0.14)
	rOuter := radius
	rBevel := radius - bevel
	rEmbInner := radius * 0.72
	embH := thickness * 0.14

	makeRing := func(yOff, rad float64) [][3]float64 {
		ring := make([][3]float64, segs)
		for i := range segs {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(a), math.Sin(a)
			radial := PVecAdd(PVecScale(ax, ca*rad), PVecScale(az, -sa*rad))
			ring[i] = PVecAdd(PVecAdd(center, PVecScale(ay, yOff)), radial)
		}
		return ring
	}

	rings := [][][3]float64{
		makeRing(-halfT, rBevel),
		makeRing(-halfT+bevel, rOuter),
		makeRing(halfT-bevel, rOuter),
		makeRing(halfT, rBevel),
		makeRing(halfT+embH, rEmbInner),
	}
	b.AddLoftedRings(rings, true, true, false)
}

// addCrystalShard emits a faceted N-sided crystal prism along local direction dir (unit),
// starting at base, widening to radius r at mid-body, and tapering to a sharp tip at length L.
func (b *pickupMeshBuilder) addCrystalShard(base, dir [3]float64, length, radius float64, sides int, phase float64) {
	if sides < 4 {
		sides = 6
	}
	d := scenescatter.CVecNormalize(dir)
	up := [3]float64{0, 1, 0}
	if math.Abs(scenescatter.CVecDot(d, up)) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := scenescatter.CVecNormalize(scenescatter.SVecCross(up, d))
	v := scenescatter.CVecNormalize(scenescatter.SVecCross(d, u))

	makeRing := func(dist, rad float64) [][3]float64 {
		ring := make([][3]float64, sides)
		origin := PVecAdd(base, PVecScale(d, dist))
		for i := range sides {
			a := phase + 2.0*math.Pi*float64(i)/float64(sides)
			ca, sa := math.Cos(a), math.Sin(a)
			ring[i] = PVecAdd(origin, PVecAdd(PVecScale(u, ca*rad), PVecScale(v, -sa*rad)))
		}
		return ring
	}

	r0 := makeRing(0, radius*0.76)
	r1 := makeRing(length*0.24, radius*1.04)
	r2 := makeRing(length*0.72, radius*0.92)
	tip := PVecAdd(base, PVecScale(d, length))
	b.AddLoftedRings([][][3]float64{r0, r1, r2}, true, false, false)
	b.AddRingToTip(r2, tip)
}

// addCylinderBetween emits a closed N-sided cylinder from p0 to p1 with radius r.
func (b *pickupMeshBuilder) AddCylinderBetween(p0, p1 [3]float64, r float64, segs int, smooth bool) {
	d := wVecSub(p1, p0)
	if wVecLen(d) <= 1e-9 || r <= 1e-9 {
		return
	}
	dn := scenescatter.CVecNormalize(d)
	up := [3]float64{0, 1, 0}
	if math.Abs(scenescatter.CVecDot(dn, up)) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := scenescatter.CVecNormalize(scenescatter.SVecCross(up, dn))
	v := scenescatter.CVecNormalize(scenescatter.SVecCross(dn, u))

	makeRing := func(origin [3]float64) [][3]float64 {
		ring := make([][3]float64, segs)
		for i := range segs {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(a), math.Sin(a)
			ring[i] = PVecAdd(origin, PVecAdd(PVecScale(u, ca*r), PVecScale(v, -sa*r)))
		}
		return ring
	}
	b.AddLoftedRings([][][3]float64{makeRing(p0), makeRing(p1)}, true, true, smooth)
}

type pickupMaterialSlot struct {
	name        string
	builder     *pickupMeshBuilder
	color       math3d.Vec4
	metallic    float32
	roughness   float32
	emissive    math3d.Vec3
	alphaMode   render3d.AlphaMode
	doubleSided bool
}

// BuildPickup generates a deterministic procedural RPG or shooter game pickup, collectible,
// or loot container with rarity-tuned metallic trim and emissive glow, configurable bottom or
// center pivot, clean UVs, unit normals, and glTF tangents.
func BuildPickup(spec PickupSpec) (*sceneclothedit1.Scene, PickupStats, error) {
	norm, err := resolvePickupSpec(spec)
	if err != nil {
		return nil, PickupStats{}, err
	}

	rng := NewPropRNG(norm.seed)
	var bodyB, detailB, glassB, trimB, liquidB, emissiveB pickupMeshBuilder

	emScale := float32(norm.emissive)
	pal := norm.palette
	rarityEmissive := math3d.Vec3{
		X: pal.glowColor.X * emScale,
		Y: pal.glowColor.Y * emScale,
		Z: pal.glowColor.Z * emScale,
	}

	// Default material configs; each pickup type customizes body, detail, glass, and liquid.
	bodyMat := pickupMaterialSlot{name: "body", builder: &bodyB, color: pickupColor("#7c6e5c"), metallic: 0.1, roughness: 0.65}
	detailMat := pickupMaterialSlot{name: "detail", builder: &detailB, color: pickupColor("#4a4f55"), metallic: 0.5, roughness: 0.45}
	glassMat := pickupMaterialSlot{
		name:        "glass",
		builder:     &glassB,
		color:       math3d.Vec4{X: 0.85, Y: 0.93, Z: 0.98, W: 0.34},
		metallic:    0.05,
		roughness:   0.08,
		alphaMode:   render3d.AlphaBlend,
		doubleSided: true,
	}
	trimMat := pickupMaterialSlot{
		name:      "trim",
		builder:   &trimB,
		color:     pal.trimColor,
		metallic:  pal.trimMetallic,
		roughness: pal.trimRoughness,
	}
	liquidMat := pickupMaterialSlot{
		name:      "liquid",
		builder:   &liquidB,
		color:     pickupColor("#e62238"),
		metallic:  0.02,
		roughness: 0.12,
	}
	emissiveMat := pickupMaterialSlot{
		name:      "emissive",
		builder:   &emissiveB,
		color:     pal.glowColor,
		metallic:  0.05,
		roughness: 0.12,
		emissive:  rarityEmissive,
	}

	switch norm.pickupType {
	case PickupTypeHealthPotion:
		detailMat.name = "cork"
		detailMat.color = pickupColor("#9e7246")
		detailMat.metallic = 0.0
		detailMat.roughness = 0.88
		crimson := pickupColor("#e62238")
		liquidMat.color = crimson
		liquidMat.emissive = math3d.Vec3{X: crimson.X * emScale, Y: crimson.Y * emScale, Z: crimson.Z * emScale}
		buildPickupHealthPotion(&glassB, &liquidB, &detailB, &trimB, &emissiveB, norm.scale, rng)

	case PickupTypeManaPotion:
		detailMat.name = "stopper"
		detailMat.color = pickupColor("#8a6845")
		detailMat.metallic = 0.0
		detailMat.roughness = 0.84
		cobalt := pickupColor("#1e6cff")
		liquidMat.color = cobalt
		liquidMat.emissive = math3d.Vec3{X: cobalt.X * emScale, Y: cobalt.Y * emScale, Z: cobalt.Z * emScale}
		buildPickupManaPotion(&glassB, &liquidB, &detailB, &trimB, &emissiveB, norm.scale, rng)

	case PickupTypeCoinStack:
		bodyMat.name = "gold"
		bodyMat.color = pickupColor("#e8b838")
		bodyMat.metallic = 0.96
		bodyMat.roughness = 0.20
		detailMat.name = "gold_dark"
		detailMat.color = pickupColor("#b58624")
		detailMat.metallic = 0.92
		detailMat.roughness = 0.30
		buildPickupCoinStack(&bodyB, &detailB, &trimB, &emissiveB, norm.scale, rng)

	case PickupTypeGemCrystal:
		detailMat.name = "rock_base"
		detailMat.color = pickupColor("#343840")
		detailMat.metallic = 0.08
		detailMat.roughness = 0.84
		glassMat.name = "crystal_shell"
		glassMat.color = math3d.Vec4{
			X: 0.35 + 0.65*pal.glowColor.X,
			Y: 0.35 + 0.65*pal.glowColor.Y,
			Z: 0.35 + 0.65*pal.glowColor.Z,
			W: 0.44,
		}
		glassMat.roughness = 0.06
		buildPickupGemCrystal(&glassB, &emissiveB, &trimB, &detailB, norm.scale, rng)

	case PickupTypeAmmoCrate:
		bodyMat.name = "olive_metal"
		bodyMat.color = pickupColor("#465636")
		bodyMat.metallic = 0.42
		bodyMat.roughness = 0.56
		detailMat.name = "stencil"
		detailMat.color = pickupColor("#d9a72e")
		detailMat.metallic = 0.12
		detailMat.roughness = 0.62
		buildPickupAmmoCrate(&bodyB, &detailB, &trimB, &emissiveB, norm.scale, rng)

	case PickupTypeMedkit:
		bodyMat.name = "case_white"
		bodyMat.color = pickupColor("#eceff4")
		bodyMat.metallic = 0.08
		bodyMat.roughness = 0.34
		detailMat.name = "cross_red"
		detailMat.color = pickupColor("#d9262e")
		detailMat.metallic = 0.05
		detailMat.roughness = 0.38
		buildPickupMedkit(&bodyB, &detailB, &trimB, &emissiveB, norm.scale, rng)

	case PickupTypeKeycard:
		bodyMat.name = "card_body"
		bodyMat.color = pickupColor("#222833")
		bodyMat.metallic = 0.32
		bodyMat.roughness = 0.34
		detailMat.name = "gold_chip"
		detailMat.color = pickupColor("#e6b83a")
		detailMat.metallic = 0.96
		detailMat.roughness = 0.22
		buildPickupKeycard(&bodyB, &detailB, &trimB, &emissiveB, norm.scale, rng)

	case PickupTypeTreasureChest:
		bodyMat.name = "wood"
		bodyMat.color = pickupColor("#6e4422")
		bodyMat.metallic = 0.0
		bodyMat.roughness = 0.78
		detailMat.name = "iron"
		detailMat.color = pickupColor("#363b42")
		detailMat.metallic = 0.86
		detailMat.roughness = 0.42
		buildPickupTreasureChest(&bodyB, &detailB, &trimB, &emissiveB, norm.scale, norm.open, rng)

	case PickupTypeOrbRelic:
		bodyMat.name = "obsidian"
		bodyMat.color = pickupColor("#1e202a")
		bodyMat.metallic = 0.55
		bodyMat.roughness = 0.24
		detailMat.name = "relic_ring"
		detailMat.color = pickupColor("#3e4452")
		detailMat.metallic = 0.82
		detailMat.roughness = 0.34
		buildPickupOrbRelic(&bodyB, &detailB, &trimB, &emissiveB, norm.scale, rng)
	}

	allBuilders := []*pickupMeshBuilder{&bodyB, &detailB, &glassB, &trimB, &liquidB, &emissiveB}

	// Compute raw combined bounds before applying pivot alignment.
	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, b := range allBuilders {
		for _, p := range b.Pos {
			rawMin[0] = min(rawMin[0], float64(p.X))
			rawMin[1] = min(rawMin[1], float64(p.Y))
			rawMin[2] = min(rawMin[2], float64(p.Z))
			rawMax[0] = max(rawMax[0], float64(p.X))
			rawMax[1] = max(rawMax[1], float64(p.Y))
			rawMax[2] = max(rawMax[2], float64(p.Z))
		}
	}

	if !math.IsInf(rawMin[0], 0) {
		switch norm.pivot {
		case PickupPivotBottom:
			// Rest flush on Y = 0 while preserving authored X/Z placement.
			for _, b := range allBuilders {
				b.Translate(0, -rawMin[1], 0)
			}
		case PickupPivotCenter:
			cx := 0.5 * (rawMin[0] + rawMax[0])
			cy := 0.5 * (rawMin[1] + rawMax[1])
			cz := 0.5 * (rawMin[2] + rawMax[2])
			for _, b := range allBuilders {
				b.Translate(-cx, -cy, -cz)
			}
		}
	}

	slots := []pickupMaterialSlot{bodyMat, detailMat, trimMat, liquidMat, emissiveMat, glassMat}

	var (
		parts       []scenemodel.Part
		matNames    = make(map[uint32]string)
		usedMats    []string
		totalVerts  int
		totalTris   int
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
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, PickupStats{}, fmt.Errorf("scene: pickup %s %s tangents: %w", norm.pickupType, sl.name, err)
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
			AlphaMode:   sl.alphaMode,
			DoubleSided: sl.doubleSided,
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
		return nil, PickupStats{}, fmt.Errorf("scene: pickup %q produced no geometry", norm.pickupType)
	}

	nodeName := "pickup_" + strings.ReplaceAll(norm.pickupType, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, PickupStats{}, err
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
	stats := PickupStats{
		Type:        norm.pickupType,
		Rarity:      norm.rarity,
		Pivot:       norm.pivot,
		Open:        norm.open,
		Emissive:    norm.emissive,
		Scale:       norm.scale,
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasTangents: hasTangents,
	}
	return sc, stats, nil
}

// buildPickupHealthPotion builds a faceted glass potion flask with a glowing crimson liquid core,
// cork stopper, metallic rarity collar, and glowing neck sigil.
func buildPickupHealthPotion(glass, liquid, cork, trim, emissive *pickupMeshBuilder, s float64, rng *PropRNG) {
	sides := 8
	if rng.Intn(2) == 1 {
		sides = 10
	}
	bellyScale := rng.RangeF(0.96, 1.06)

	// Faceted outer glass flask profile (y, radius).
	flaskProfile := [][2]float64{
		{0.00 * s, 0.062 * s * bellyScale},
		{0.025 * s, 0.095 * s * bellyScale},
		{0.095 * s, 0.118 * s * bellyScale},
		{0.165 * s, 0.104 * s * bellyScale},
		{0.210 * s, 0.044 * s},
		{0.268 * s, 0.036 * s},
		{0.285 * s, 0.048 * s},
		{0.298 * s, 0.044 * s},
	}
	flaskRings := make([][][3]float64, len(flaskProfile))
	for i, pr := range flaskProfile {
		flaskRings[i] = polygonRing(pr[0], pr[1], pr[1], sides, 0)
	}
	glass.AddLoftedRings(flaskRings, true, true, false)

	// Glowing crimson liquid core nested inside the faceted belly.
	liqProfile := [][2]float64{
		{0.016 * s, 0.052 * s * bellyScale},
		{0.034 * s, 0.084 * s * bellyScale},
		{0.095 * s, 0.104 * s * bellyScale},
		{0.152 * s, 0.090 * s * bellyScale},
		{0.168 * s, 0.072 * s * bellyScale},
	}
	liqRings := make([][][3]float64, len(liqProfile))
	for i, pr := range liqProfile {
		liqRings[i] = polygonRing(pr[0], pr[1], pr[1], sides, 0)
	}
	liquid.AddLoftedRings(liqRings, true, true, false)

	// Tapered cork stopper seated in the neck.
	corkRings := [][][3]float64{
		polygonRing(0.265*s, 0.028*s, 0.028*s, 10, 0),
		polygonRing(0.326*s, 0.035*s, 0.035*s, 10, 0),
		polygonRing(0.334*s, 0.031*s, 0.031*s, 10, 0),
	}
	cork.AddLoftedRings(corkRings, true, true, false)

	// Metallic collar ring around the neck + base foot bezel.
	collarRings := [][][3]float64{
		polygonRing(0.212*s, 0.047*s, 0.047*s, sides, 0),
		polygonRing(0.226*s, 0.052*s, 0.052*s, sides, 0),
		polygonRing(0.242*s, 0.052*s, 0.052*s, sides, 0),
		polygonRing(0.254*s, 0.044*s, 0.044*s, sides, 0),
	}
	trim.AddLoftedRings(collarRings, true, true, false)

	footRings := [][][3]float64{
		polygonRing(0.00*s, 0.068*s*bellyScale, 0.068*s*bellyScale, sides, 0),
		polygonRing(0.016*s, 0.080*s*bellyScale, 0.080*s*bellyScale, sides, 0),
	}
	trim.AddLoftedRings(footRings, true, true, false)

	// Rarity-tinted glowing collar gem sigils on front (+Z) and back (-Z).
	for _, sz := range []float64{1, -1} {
		emissive.addFacetedCrystalOrb([3]float64{0, 0.234 * s, sz * 0.053 * s}, 0.015*s, 3, 6)
	}
}

// buildPickupManaPotion builds a tall tapered vial with a glowing cobalt-blue liquid core,
// stopper, silver/rarity filigree band and vertical ribs, and a glowing rarity medallion.
func buildPickupManaPotion(glass, liquid, stopper, trim, emissive *pickupMeshBuilder, s float64, rng *PropRNG) {
	sides := 6
	if rng.Intn(2) == 1 {
		sides = 8
	}
	taper := rng.RangeF(0.95, 1.06)

	// Tall tapered crystal vial profile.
	vialProfile := [][2]float64{
		{0.00 * s, 0.036 * s},
		{0.025 * s, 0.052 * s * taper},
		{0.120 * s, 0.076 * s * taper},
		{0.215 * s, 0.066 * s * taper},
		{0.268 * s, 0.032 * s},
		{0.338 * s, 0.026 * s},
		{0.354 * s, 0.038 * s},
		{0.366 * s, 0.034 * s},
	}
	vialRings := make([][][3]float64, len(vialProfile))
	for i, pr := range vialProfile {
		vialRings[i] = polygonRing(pr[0], pr[1], pr[1], sides, math.Pi/float64(sides))
	}
	glass.AddLoftedRings(vialRings, true, true, false)

	// Glowing cobalt-blue liquid core.
	liqProfile := [][2]float64{
		{0.018 * s, 0.034 * s},
		{0.042 * s, 0.048 * s * taper},
		{0.120 * s, 0.065 * s * taper},
		{0.205 * s, 0.056 * s * taper},
		{0.232 * s, 0.042 * s * taper},
	}
	liqRings := make([][][3]float64, len(liqProfile))
	for i, pr := range liqProfile {
		liqRings[i] = polygonRing(pr[0], pr[1], pr[1], sides, math.Pi/float64(sides))
	}
	liquid.AddLoftedRings(liqRings, true, true, false)

	// Tapered stopper.
	stopperRings := [][][3]float64{
		polygonRing(0.335*s, 0.021*s, 0.021*s, 8, 0),
		polygonRing(0.392*s, 0.027*s, 0.027*s, 8, 0),
		polygonRing(0.402*s, 0.020*s, 0.020*s, 8, 0),
	}
	stopper.AddLoftedRings(stopperRings, true, true, false)

	// Filigree metal collar, waist band, base pedestal ring, and vertical filigree ribs.
	for _, band := range [][3]float64{
		{0.00 * s, 0.024 * s, 0.056 * s * taper},
		{0.115 * s, 0.135 * s, 0.081 * s * taper},
		{0.262 * s, 0.286 * s, 0.038 * s},
	} {
		rings := [][][3]float64{
			polygonRing(band[0], band[2]*0.95, band[2]*0.95, sides, math.Pi/float64(sides)),
			polygonRing(0.5*(band[0]+band[1]), band[2]*1.03, band[2]*1.03, sides, math.Pi/float64(sides)),
			polygonRing(band[1], band[2]*0.95, band[2]*0.95, sides, math.Pi/float64(sides)),
		}
		trim.AddLoftedRings(rings, true, true, false)
	}

	// 4 vertical filigree ribs connecting base ring to shoulder collar.
	for i := range 4 {
		a := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(a), math.Sin(a)
		p0 := [3]float64{ca * 0.053 * s * taper, 0.020 * s, -sa * 0.053 * s * taper}
		p1 := [3]float64{ca * 0.079 * s * taper, 0.125 * s, -sa * 0.079 * s * taper}
		p2 := [3]float64{ca * 0.036 * s, 0.270 * s, -sa * 0.036 * s}
		trim.AddCylinderBetween(p0, p1, 0.006*s, 6, false)
		trim.AddCylinderBetween(p1, p2, 0.006*s, 6, false)
	}

	// Glowing rarity filigree diamonds on front and back waist band.
	for _, sz := range []float64{1, -1} {
		emissive.addFacetedCrystalOrb([3]float64{0, 0.125 * s, sz * 0.084 * s * taper}, 0.016*s, 3, 6)
	}
}

// buildPickupCoinStack builds stacked and scattered embossed beveled gold coins with
// metallic specular bevels and a rarity-tuned crown emblem.
func buildPickupCoinStack(gold, goldDark, trim, emissive *pickupMeshBuilder, s float64, rng *PropRNG) {
	coinR := 0.058 * s
	coinT := 0.013 * s
	ax := [3]float64{1, 0, 0}
	ay := [3]float64{0, 1, 0}
	az := [3]float64{0, 0, 1}

	mainCount := 7 + rng.Intn(3)
	sideCount := 4 + rng.Intn(2)
	thirdCount := 2 + rng.Intn(2)

	addStack := func(baseX, baseZ float64, count int) [3]float64 {
		var topCenter [3]float64
		for i := range count {
			jx := rng.RangeF(-0.006, 0.006) * s
			jz := rng.RangeF(-0.006, 0.006) * s
			cy := (float64(i) + 0.5) * coinT
			c := [3]float64{baseX + jx, cy, baseZ + jz}
			target := gold
			if i%3 == 1 {
				target = goldDark
			}
			target.addBeveledCoin(c, ax, ay, az, coinR, coinT, 16)
			if i == count-1 {
				// Top coin gets a rarity-tuned metallic rim bevel accent.
				trim.AddTorus(
					[3]float64{c[0], c[1] + coinT*0.46, c[2]},
					ax, az, ay,
					coinR*0.76, coinT*0.14, 16, 6,
				)
				topCenter = [3]float64{c[0], c[1] + coinT*0.58, c[2]}
			}
		}
		return topCenter
	}

	topMain := addStack(-0.032*s, -0.015*s, mainCount)
	addStack(0.068*s, 0.025*s, sideCount)
	addStack(-0.055*s, 0.088*s, thirdCount)

	// 2 loose scattered coins resting flat nearby.
	for i := range 2 {
		ang := rng.RangeF(0, 2*math.Pi)
		dist := (0.125 + 0.03*float64(i)) * s
		cx := math.Cos(ang) * dist
		cz := math.Sin(ang) * dist
		gold.addBeveledCoin([3]float64{cx, coinT * 0.5, cz}, ax, ay, az, coinR*0.95, coinT, 14)
	}

	// 1 leaning coin propped against the main stack.
	tilt := 0.55
	lAy := scenescatter.CVecNormalize([3]float64{math.Sin(tilt), math.Cos(tilt), 0.15})
	lAx := scenescatter.CVecNormalize(scenescatter.SVecCross(lAy, [3]float64{0, 0, 1}))
	lAz := scenescatter.CVecNormalize(scenescatter.SVecCross(lAx, lAy))
	leanCenter := [3]float64{0.026 * s, coinR * 0.62, -0.062 * s}
	gold.addBeveledCoin(leanCenter, lAx, lAy, lAz, coinR, coinT, 14)

	// Glowing rarity crown jewel emblem resting atop the tallest coin stack.
	emissive.addFacetedCrystalOrb([3]float64{topMain[0], topMain[1] + 0.014*s, topMain[2]}, 0.018*s, 3, 6)
}

// buildPickupGemCrystal builds a faceted hexagonal crystal cluster with translucent outer facets,
// bright emissive inner crystal cores, a mineral base, and metallic rarity setting prongs.
func buildPickupGemCrystal(shell, emissive, trim, rock *pickupMeshBuilder, s float64, rng *PropRNG) {
	// Dark faceted mineral matrix pedestal resting on Y = 0.
	rockRings := [][][3]float64{
		polygonRing(0.00*s, 0.125*s, 0.115*s, 8, 0.2),
		polygonRing(0.035*s, 0.115*s, 0.105*s, 8, 0.35),
		polygonRing(0.055*s, 0.085*s, 0.080*s, 8, 0.35),
	}
	rock.AddLoftedRings(rockRings, true, true, false)

	// Metallic rarity collar ring encircling the crystal cluster base.
	trim.AddTorus(
		[3]float64{0, 0.044 * s, 0},
		[3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0},
		0.098*s, 0.012*s, 12, 6,
	)

	// Central tall hexagonal crystal spire (outer translucent shell + inner bright emissive core).
	mainH := rng.RangeF(0.34, 0.39) * s
	mainR := 0.068 * s
	mainBase := [3]float64{0, 0.035 * s, 0}
	shell.addCrystalShard(mainBase, [3]float64{0, 1, 0}, mainH, mainR, 6, 0)
	emissive.addCrystalShard([3]float64{0, 0.050 * s, 0}, [3]float64{0, 1, 0}, mainH*0.80, mainR*0.64, 6, 0)

	// 4 secondary surrounding crystal shards angled outward.
	shardCount := 4 + rng.Intn(2)
	for i := range shardCount {
		ang := 2.0*math.Pi*float64(i)/float64(shardCount) + rng.RangeF(-0.18, 0.18)
		tilt := rng.RangeF(0.28, 0.52)
		dir := scenescatter.CVecNormalize([3]float64{math.Cos(ang) * math.Sin(tilt), math.Cos(tilt), -math.Sin(ang) * math.Sin(tilt)})
		base := [3]float64{math.Cos(ang) * 0.045 * s, 0.030 * s, -math.Sin(ang) * 0.045 * s}
		h := rng.RangeF(0.16, 0.24) * s
		r := rng.RangeF(0.032, 0.044) * s
		shell.addCrystalShard(base, dir, h, r, 6, ang)
		emissive.addCrystalShard(PVecAdd(base, PVecScale(dir, 0.015*s)), dir, h*0.76, r*0.62, 6, ang)

		// Metallic setting prong gripping each secondary shard base.
		prongTip := PVecAdd(base, PVecScale(dir, h*0.32))
		prongBase := [3]float64{math.Cos(ang) * 0.098 * s, 0.044 * s, -math.Sin(ang) * 0.098 * s}
		trim.AddCylinderBetween(prongBase, prongTip, 0.008*s, 6, false)
	}
}

// buildPickupAmmoCrate builds a military metal ammunition box with hinged lid, reinforcement ribs,
// clasps, carry handle, stenciled stripe, and rarity status indicator bar.
func buildPickupAmmoCrate(body, stencil, trim, emissive *pickupMeshBuilder, s float64, rng *PropRNG) {
	w := 0.46 * s
	h := 0.22 * s
	d := 0.22 * s
	lidH := 0.042 * s

	// Lower metal box body.
	body.AddBeveledBox([3]float64{0, h * 0.5, 0}, w, h, d, 0.014*s)

	// Side reinforcement ribs.
	ribCount := 2 + rng.Intn(2)
	for i := range ribCount {
		t := (float64(i) + 1.0) / float64(ribCount+1)
		rx := -w*0.42 + w*0.84*t
		for _, sz := range []float64{1, -1} {
			body.AddBox(rx-0.010*s, rx+0.010*s, 0.025*s, h-0.025*s, sz*(d*0.5-0.002*s), sz*(d*0.5+0.008*s))
		}
	}

	// Overhanging hinged lid.
	lidY := h + lidH*0.5 - 0.004*s
	body.AddBeveledBox([3]float64{0, lidY, 0}, w+0.018*s, lidH, d+0.018*s, 0.010*s)

	// Stenciled military stripe on front (+Z) and back (-Z) faces.
	for _, sz := range []float64{1, -1} {
		z0 := sz * (d*0.5 + 0.001*s)
		z1 := sz * (d*0.5 + 0.006*s)
		if z0 > z1 {
			z0, z1 = z1, z0
		}
		stencil.AddBox(-w*0.36, w*0.36, h*0.44, h*0.58, z0, z1)
	}

	// Rear hinge knuckles (-Z) and front toggle clasps (+Z).
	for _, sx := range []float64{-0.13 * s, 0.13 * s} {
		// Rear hinge barrel.
		trim.AddCylinderBetween(
			[3]float64{sx - 0.024*s, h, -d*0.5 - 0.009*s},
			[3]float64{sx + 0.024*s, h, -d*0.5 - 0.009*s},
			0.009*s, 8, false,
		)
		// Front latch clasp.
		trim.AddBox(sx-0.018*s, sx+0.018*s, h-0.048*s, h+0.016*s, d*0.5+0.004*s, d*0.5+0.020*s)
	}

	// Top carry handle (mounting brackets + U-bar).
	topY := h + lidH - 0.004*s
	handleH := 0.048 * s
	handleSpan := 0.11 * s
	for _, sx := range []float64{-handleSpan, handleSpan} {
		trim.AddBox(sx-0.014*s, sx+0.014*s, topY-0.004*s, topY+0.014*s, -0.018*s, 0.018*s)
		trim.AddCylinderBetween(
			[3]float64{sx, topY + 0.010*s, 0},
			[3]float64{sx, topY + handleH, 0},
			0.008*s, 8, false,
		)
	}
	trim.AddCylinderBetween(
		[3]float64{-handleSpan, topY + handleH, 0},
		[3]float64{handleSpan, topY + handleH, 0},
		0.010*s, 8, false,
	)

	// Glowing rarity status indicator bar on front lid lip.
	emissive.AddBox(-0.055*s, 0.055*s, h+0.006*s, h+0.020*s, d*0.5+0.009*s, d*0.5+0.016*s)
}

// buildPickupMedkit builds a beveled white first-aid case with raised 3D red cross emblems,
// metallic corner bumpers, latch, carry handle, and glowing rarity indicator strip.
func buildPickupMedkit(body, cross, trim, emissive *pickupMeshBuilder, s float64, rng *PropRNG) {
	w := 0.36 * s * rng.RangeF(0.96, 1.04)
	h := 0.28 * s
	d := 0.13 * s

	// Beveled clamshell white case.
	body.AddBeveledBox([3]float64{0, h * 0.5, 0}, w, h, d, 0.022*s)

	// Raised 3D medical cross emblem on front (+Z) and back (-Z).
	armLen := 0.135 * s
	armW := 0.042 * s
	crossDepth := 0.012 * s
	for _, sz := range []float64{1, -1} {
		z0 := sz * (d*0.5 - 0.002*s)
		z1 := sz * (d*0.5 + crossDepth)
		if z0 > z1 {
			z0, z1 = z1, z0
		}
		// Vertical bar of cross.
		cross.AddBox(-armW*0.5, armW*0.5, h*0.5-armLen*0.5, h*0.5+armLen*0.5, z0, z1)
		// Horizontal bar of cross.
		cross.AddBox(-armLen*0.5, armLen*0.5, h*0.5-armW*0.5, h*0.5+armW*0.5, z0, z1)
	}

	// Metallic rarity corner bumpers on all 4 corners.
	bump := 0.042 * s
	for _, sx := range []float64{-1, 1} {
		x0, x1 := sx*(w*0.5-bump), sx*(w*0.5+0.005*s)
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		for _, sy := range []float64{0, h - bump} {
			trim.AddBox(x0, x1, sy, sy+bump, -d*0.5-0.004*s, d*0.5+0.004*s)
		}
	}

	// Top latches flanking the carry handle.
	for _, sx := range []float64{-0.11 * s, 0.11 * s} {
		trim.AddBox(sx-0.016*s, sx+0.016*s, h-0.012*s, h+0.014*s, -0.024*s, 0.024*s)
	}

	// Top carry handle.
	handleSpan := 0.068 * s
	handleH := 0.046 * s
	for _, sx := range []float64{-handleSpan, handleSpan} {
		trim.AddCylinderBetween(
			[3]float64{sx, h - 0.004*s, 0},
			[3]float64{sx, h + handleH, 0},
			0.009*s, 8, false,
		)
	}
	trim.AddCylinderBetween(
		[3]float64{-handleSpan, h + handleH, 0},
		[3]float64{handleSpan, h + handleH, 0},
		0.011*s, 8, false,
	)

	// Glowing rarity status bar along top front edge.
	emissive.AddBox(-0.048*s, 0.048*s, h-0.036*s, h-0.022*s, d*0.5-0.001*s, d*0.5+0.008*s)
}

// buildPickupKeycard builds a sleek sci-fi access card with a real framed lanyard slot,
// gold contact chip pad, metallic edge trim, and a glowing rarity security strip.
func buildPickupKeycard(body, chip, trim, emissive *pickupMeshBuilder, s float64, rng *PropRNG) {
	w := 0.24 * s
	h := 0.15 * s
	t := 0.014 * s

	// Lower main card body (below lanyard slot opening).
	slotY0 := 0.116 * s
	slotY1 := 0.132 * s
	slotHalfW := 0.026 * s

	// Build card body around the real lanyard slot through-hole, its edges inside the rails.
	inset := 0.002 * s
	body.AddBox(-w*0.5, w*0.5, inset, slotY0-inset, -t*0.5, t*0.5)
	body.AddBox(-w*0.5, -slotHalfW, slotY0-inset, slotY1+inset, -t*0.5, t*0.5)
	body.AddBox(slotHalfW, w*0.5, slotY0-inset, slotY1+inset, -t*0.5, t*0.5)
	body.AddBox(-w*0.5, w*0.5, slotY1+inset, h-inset, -t*0.5, t*0.5)

	// Metallic rarity-tuned outer bezel rails around the card perimeter and lanyard slot.
	rail := 0.007 * s
	trim.AddBox(-w*0.5-rail*0.5, w*0.5+rail*0.5, 0, rail, -t*0.55, t*0.55)
	trim.AddBox(-w*0.5-rail*0.5, w*0.5+rail*0.5, h-rail, h, -t*0.55, t*0.55)
	trim.AddBox(-w*0.5-rail*0.5, -w*0.5+rail*0.5, 0, h, -t*0.55, t*0.55)
	trim.AddBox(w*0.5-rail*0.5, w*0.5+rail*0.5, 0, h, -t*0.55, t*0.55)
	// Lanyard slot collar rim.
	trim.AddBox(-slotHalfW-0.004*s, slotHalfW+0.004*s, slotY0-0.004*s, slotY0, -t*0.62, t*0.62)
	trim.AddBox(-slotHalfW-0.004*s, slotHalfW+0.004*s, slotY1, slotY1+0.004*s, -t*0.62, t*0.62)

	// Gold chip contact pad on front face (+Z) with 2x2 raised micro-pads.
	chipCX := -0.056 * s
	chipCY := 0.068 * s
	chipW := 0.044 * s
	chipH := 0.036 * s
	chip.AddBox(chipCX-chipW*0.5, chipCX+chipW*0.5, chipCY-chipH*0.5, chipCY+chipH*0.5, t*0.48, t*0.64)
	for _, ix := range []float64{-0.26, 0.26} {
		for _, iy := range []float64{-0.26, 0.26} {
			cx := chipCX + ix*chipW
			cy := chipCY + iy*chipH
			chip.AddBox(cx-chipW*0.18, cx+chipW*0.18, cy-chipH*0.18, cy+chipH*0.18, t*0.62, t*0.72)
		}
	}

	// Glowing rarity security strip along the lower front & back plus clearance pips.
	emissive.AddBox(-w*0.42, w*0.42, 0.018*s, 0.032*s, -t*0.62, t*0.62)

	pips := 2 + rng.Intn(3)
	for i := range pips {
		px := 0.025*s + float64(i)*0.022*s
		emissive.AddBox(px-0.006*s, px+0.006*s, 0.064*s, 0.080*s, t*0.48, t*0.68)
	}
}

// buildPickupTreasureChest builds a banded wooden chest with an arched lid, iron straps,
// padlock, rarity-tuned trim, and glowing interior treasure aura. open in [0, 1] rotates the
// arched lid around its rear hinge.
func buildPickupTreasureChest(wood, iron, trim, emissive *pickupMeshBuilder, s, open float64, rng *PropRNG) {
	w := 0.62 * s
	d := 0.38 * s
	baseH := 0.28 * s
	archH := 0.16 * s
	wallT := 0.032 * s
	halfW := w * 0.5
	halfD := d * 0.5

	// Wooden chest base built as 4 walls + floor so opening the lid reveals the interior.
	wood.AddBox(-halfW, halfW, 0, wallT, -halfD, halfD)                        // floor
	wood.AddBox(-halfW, halfW, wallT, baseH, halfD-wallT, halfD)               // front wall
	wood.AddBox(-halfW, halfW, wallT, baseH, -halfD, -halfD+wallT)             // back wall
	wood.AddBox(-halfW, -halfW+wallT, wallT, baseH, -halfD+wallT, halfD-wallT) // left wall
	wood.AddBox(halfW-wallT, halfW, wallT, baseH, -halfD+wallT, halfD-wallT)   // right wall

	// Base iron straps wrapping the front, back, and sides.
	strapW := 0.042 * s
	strapT := 0.009 * s
	strapXs := []float64{-halfW + strapW*0.6, 0, halfW - strapW*0.6}
	for _, sx := range strapXs {
		iron.AddBox(sx-strapW*0.5, sx+strapW*0.5, 0, baseH, halfD-0.001*s, halfD+strapT)
		iron.AddBox(sx-strapW*0.5, sx+strapW*0.5, 0, baseH, -halfD-strapT, -halfD+0.001*s)
	}
	// Horizontal base rim band.
	iron.AddBox(-halfW-strapT, halfW+strapT, baseH-0.026*s, baseH, -halfD-strapT, halfD+strapT)

	// Rarity-tuned front lockplate & padlock on the base.
	trim.AddBeveledBox([3]float64{0, baseH - 0.055*s, halfD + 0.012*s}, 0.095*s, 0.095*s, 0.018*s, 0.006*s)
	// Padlock body + shackle ring.
	trim.AddBeveledBox([3]float64{0, baseH - 0.095*s, halfD + 0.026*s}, 0.052*s, 0.056*s, 0.022*s, 0.005*s)
	trim.AddTorus(
		[3]float64{0, baseH - 0.062*s, halfD + 0.026*s},
		[3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1},
		0.017*s, 0.005*s, 12, 6,
	)

	// Glowing rarity keyhole rune + interior glowing treasure hoard core.
	emissive.AddBox(-0.010*s, 0.010*s, baseH-0.106*s, baseH-0.082*s, halfD+0.036*s, halfD+0.041*s)
	// Interior glowing treasure gems visible when lid opens.
	gemCount := 3 + rng.Intn(3)
	for range gemCount {
		gx := rng.RangeF(-halfW*0.55, halfW*0.55)
		gz := rng.RangeF(-halfD*0.45, halfD*0.45)
		gr := rng.RangeF(0.038, 0.056) * s
		emissive.addFacetedCrystalOrb([3]float64{gx, wallT + gr*0.85, gz}, gr, 3, 6)
	}

	// Build arched lid parts into temporary builders so we can pivot them cleanly around the rear hinge.
	var lidWood, lidIron, lidTrim pickupMeshBuilder
	lidWood.AddVaultedArchX(-halfW, halfW, baseH, halfD, archH, 10)

	// Arched iron straps across the lid.
	for _, sx := range strapXs {
		lidIron.AddVaultedArchX(sx-strapW*0.5, sx+strapW*0.5, baseH, halfD+strapT, archH+strapT, 10)
	}
	// Rarity trim crest band along the center ridge and front lid hasp.
	lidTrim.AddBox(-halfW-strapT*0.5, halfW+strapT*0.5, baseH+archH-0.006*s, baseH+archH+0.014*s, -0.018*s, 0.018*s)
	lidTrim.AddBox(-0.024*s, 0.024*s, baseH-0.016*s, baseH+0.030*s, halfD+0.008*s, halfD+0.022*s)

	// Rotate lid around the rear hinge (y = baseH, z = -halfD).
	// Maximum opening angle is 105 degrees.
	openAngle := open * (105.0 * math.Pi / 180.0)
	if openAngle > 0 {
		lidWood.rotateAroundXAxis(baseH, -halfD, openAngle)
		lidIron.rotateAroundXAxis(baseH, -halfD, openAngle)
		lidTrim.rotateAroundXAxis(baseH, -halfD, openAngle)
	}

	wood.InternalAppendFrom(&lidWood)
	iron.InternalAppendFrom(&lidIron)
	trim.InternalAppendFrom(&lidTrim)
}

// buildPickupOrbRelic builds a levitating mystical orb with a glowing emissive core cradled
// inside intersecting metallic gyro rings and an arcane pedestal hover ring.
func buildPickupOrbRelic(body, detail, trim, emissive *pickupMeshBuilder, s float64, rng *PropRNG) {
	centerY := 0.24 * s
	center := [3]float64{0, centerY, 0}

	// Subtle arcane base hover ring resting at Y = 0 so bottom-pivot placement is grounded.
	detail.AddTorus(
		[3]float64{0, 0.014 * s, 0},
		[3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0},
		0.115*s, 0.014*s, 20, 8,
	)

	// Glowing mystical core orb at center.
	emissive.addFacetedCrystalOrb(center, 0.072*s, 4, 12)

	// 4 small dark obsidian floating rune brackets framing the orb equator.
	for i := range 4 {
		a := float64(i) * math.Pi * 0.5
		ca, sa := math.Cos(a), math.Sin(a)
		pos := [3]float64{ca * 0.092 * s, centerY, -sa * 0.092 * s}
		ax := [3]float64{ca, 0, -sa}
		ay := [3]float64{0, 1, 0}
		az := [3]float64{sa, 0, ca}
		body.AddOrientedBox(pos, ax, ay, az, 0.016*s, 0.048*s, 0.022*s)
	}

	// 3 intersecting metallic gyro rings tuned by rarity.
	ringDefs := []struct {
		majorR float64
		minorR float64
		tiltX  float64
		tiltZ  float64
	}{
		{0.125 * s, 0.011 * s, rng.RangeF(0.35, 0.55), rng.RangeF(-0.25, 0.25)},
		{0.158 * s, 0.012 * s, rng.RangeF(-0.75, -0.45), rng.RangeF(0.45, 0.75)},
		{0.192 * s, 0.013 * s, rng.RangeF(0.85, 1.15), rng.RangeF(-0.85, -0.55)},
	}
	for _, rd := range ringDefs {
		// Construct an orthonormal basis tilted by (tiltX, tiltZ).
		cx, sx := math.Cos(rd.tiltX), math.Sin(rd.tiltX)
		cz, sz := math.Cos(rd.tiltZ), math.Sin(rd.tiltZ)
		axisU := scenescatter.CVecNormalize([3]float64{cz, sz, 0})
		rawV := [3]float64{-sz * cx, cz * cx, sx}
		axisV := scenescatter.CVecNormalize(wVecSub(rawV, PVecScale(axisU, scenescatter.CVecDot(rawV, axisU))))
		axisN := scenescatter.CVecNormalize(scenescatter.SVecCross(axisU, axisV))
		trim.AddTorus(center, axisU, axisV, axisN, rd.majorR, rd.minorR, 28, 8)

		// Small pivot studs at opposite poles of each gyro ring.
		for _, sign := range []float64{-1, 1} {
			p0 := PVecAdd(center, PVecScale(axisU, sign*(rd.majorR-rd.minorR)))
			p1 := PVecAdd(center, PVecScale(axisU, sign*(rd.majorR+rd.minorR*1.6)))
			body.AddCylinderBetween(p0, p1, rd.minorR*0.65, 6, false)
		}
	}
}
