package scenebiome

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural RPG dungeon loot & clutter presets for BuildLoot.
const (
	LootTypeTreasureChest = "treasure-chest"
	LootTypeMimicChest    = "mimic-chest"
	LootTypeAlchemyTable  = "alchemy-table"
	LootTypeBookshelf     = "bookshelf"
	LootTypeWeaponRack    = "weapon-rack"
	LootTypeBrazier       = "brazier"
	LootTypeIronCage      = "iron-cage"
	LootTypeTreasureVault = "treasure-vault"
)

// Supported interactive prop states for BuildLoot.
const (
	LootStateClosed = "closed"
	LootStateOpen   = "open"
	LootStateLooted = "looted"
)

// Supported rarity tiers controlling metal trim and arcane gem/potion emissives.
const (
	LootTierCommon    = "common"
	LootTierRare      = "rare"
	LootTierEpic      = "epic"
	LootTierLegendary = "legendary"
)

// Default parameters for procedural dungeon loot prop generation.
const (
	DefaultLootType  = LootTypeTreasureChest
	DefaultLootState = LootStateOpen
	DefaultLootTier  = LootTierRare
	DefaultLootSeed  = int64(1)
)

// LootTypes returns all 8 supported dungeon loot prop presets in canonical order.
func LootTypes() []string {
	return []string{
		LootTypeTreasureChest,
		LootTypeMimicChest,
		LootTypeAlchemyTable,
		LootTypeBookshelf,
		LootTypeWeaponRack,
		LootTypeBrazier,
		LootTypeIronCage,
		LootTypeTreasureVault,
	}
}

// LootStates returns all 3 supported interactive states in canonical order.
func LootStates() []string {
	return []string{
		LootStateClosed,
		LootStateOpen,
		LootStateLooted,
	}
}

// LootTiers returns all 4 supported rarity tiers in canonical order.
func LootTiers() []string {
	return []string{
		LootTierCommon,
		LootTierRare,
		LootTierEpic,
		LootTierLegendary,
	}
}

// LootSpec configures procedural RPG dungeon clutter and interactive loot prop generation.
// All assets are ground-aligned with their bottom resting flush on Y = 0 and front facing +Z.
type LootSpec struct {
	Type   string  `json:"type"`
	State  string  `json:"state,omitempty"`
	Tier   string  `json:"tier,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// LootStats summarizes a generated procedural dungeon loot prop or diorama.
type LootStats struct {
	Type        string         `json:"type"`
	State       string         `json:"state"`
	Tier        string         `json:"tier"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Seed        int64          `json:"seed"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasTangents bool           `json:"hasTangents"`
}

type lootMatDef struct {
	Color     math3d.Vec4 `json:"-" yaml:"-" xml:"-"`
	Roughness float32     `json:"-" yaml:"-" xml:"-"`
	Metallic  float32     `json:"-" yaml:"-" xml:"-"`
	Emissive  math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
}

type lootPalette struct {
	agedOak      lootMatDef
	darkTimber   lootMatDef
	metalTrim    lootMatDef
	wroughtIron  lootMatDef
	goldCoins    lootMatDef
	arcaneGlow   lootMatDef
	leatherRed   lootMatDef
	leatherBlue  lootMatDef
	parchment    lootMatDef
	forgedSteel  lootMatDef
	fireCoals    lootMatDef
	flameGlow    lootMatDef
	dungeonStone lootMatDef
	potionGlass  lootMatDef
}

type lootResolvedSpec struct {
	assetType string
	state     string
	tier      string
	width     float64
	depth     float64
	height    float64
	seed      int64
	palette   lootPalette
}

func lootDefaultDims(assetType string) (w, d, h float64) {
	switch assetType {
	case LootTypeTreasureChest:
		return 1.15, 0.72, 0.78
	case LootTypeMimicChest:
		return 1.18, 0.76, 0.86
	case LootTypeAlchemyTable:
		return 1.85, 0.88, 1.75
	case LootTypeBookshelf:
		return 1.55, 0.48, 2.35
	case LootTypeWeaponRack:
		return 1.50, 0.62, 1.70
	case LootTypeBrazier:
		return 0.78, 0.78, 1.25
	case LootTypeIronCage:
		return 1.05, 1.05, 2.15
	case LootTypeTreasureVault:
		return 5.40, 4.40, 2.65
	default:
		return 1.20, 0.80, 1.00
	}
}

func lootHexColor(hex string) math3d.Vec4 {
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

func lootHexEmissive(hex string, strength float32) math3d.Vec3 {
	c := lootHexColor(hex)
	return math3d.Vec3{X: c.X * strength, Y: c.Y * strength, Z: c.Z * strength}
}

func lootResolvePalette(tier, state string) (lootPalette, bool) {
	pal := lootPalette{
		agedOak:      lootMatDef{Color: lootHexColor("#694628"), Roughness: 0.80, Metallic: 0.0},
		darkTimber:   lootMatDef{Color: lootHexColor("#3a2516"), Roughness: 0.86, Metallic: 0.0},
		wroughtIron:  lootMatDef{Color: lootHexColor("#282b30"), Roughness: 0.48, Metallic: 0.84},
		goldCoins:    lootMatDef{Color: lootHexColor("#e4b738"), Roughness: 0.24, Metallic: 0.96},
		leatherRed:   lootMatDef{Color: lootHexColor("#7a2224"), Roughness: 0.72, Metallic: 0.02},
		leatherBlue:  lootMatDef{Color: lootHexColor("#243e66"), Roughness: 0.72, Metallic: 0.02},
		parchment:    lootMatDef{Color: lootHexColor("#dfd2b2"), Roughness: 0.84, Metallic: 0.0},
		forgedSteel:  lootMatDef{Color: lootHexColor("#9fa8b4"), Roughness: 0.26, Metallic: 0.94},
		fireCoals:    lootMatDef{Color: lootHexColor("#ff4a12"), Roughness: 0.42, Metallic: 0.0, Emissive: lootHexEmissive("#ff5210", 3.2)},
		flameGlow:    lootMatDef{Color: lootHexColor("#ffb830"), Roughness: 0.18, Metallic: 0.0, Emissive: lootHexEmissive("#ffaa22", 4.4)},
		dungeonStone: lootMatDef{Color: lootHexColor("#585550"), Roughness: 0.90, Metallic: 0.0},
		potionGlass:  lootMatDef{Color: lootHexColor("#8ac8d8"), Roughness: 0.12, Metallic: 0.10},
	}

	if state != LootStateOpen {
		// Unlit coals when brazier/vault is closed or looted.
		pal.fireCoals = lootMatDef{Color: lootHexColor("#222022"), Roughness: 0.92, Metallic: 0.0}
	}

	switch tier {
	case LootTierCommon:
		// Forged iron trim and emerald-green arcane glow.
		pal.metalTrim = lootMatDef{Color: lootHexColor("#444950"), Roughness: 0.50, Metallic: 0.82}
		pal.arcaneGlow = lootMatDef{Color: lootHexColor("#38c468"), Roughness: 0.22, Metallic: 0.08, Emissive: lootHexEmissive("#34c864", 2.4)}
		pal.potionGlass = lootMatDef{Color: lootHexColor("#5c9c74"), Roughness: 0.14, Metallic: 0.08}
	case LootTierRare:
		// Burnished silver trim and sapphire-blue arcane glow.
		pal.metalTrim = lootMatDef{Color: lootHexColor("#bcc6d2"), Roughness: 0.26, Metallic: 0.93}
		pal.arcaneGlow = lootMatDef{Color: lootHexColor("#28a4ff"), Roughness: 0.18, Metallic: 0.10, Emissive: lootHexEmissive("#249cff", 3.2)}
		pal.potionGlass = lootMatDef{Color: lootHexColor("#4ca0d8"), Roughness: 0.12, Metallic: 0.10}
	case LootTierEpic:
		// Gilded gold trim and royal-violet arcane glow.
		pal.agedOak = lootMatDef{Color: lootHexColor("#563222"), Roughness: 0.72, Metallic: 0.02}
		pal.metalTrim = lootMatDef{Color: lootHexColor("#dfb23c"), Roughness: 0.22, Metallic: 0.96}
		pal.arcaneGlow = lootMatDef{Color: lootHexColor("#be44ff"), Roughness: 0.16, Metallic: 0.12, Emissive: lootHexEmissive("#b83cff", 3.6)}
		pal.potionGlass = lootMatDef{Color: lootHexColor("#9454c4"), Roughness: 0.12, Metallic: 0.10}
	case LootTierLegendary:
		// Dark obsidian trim and blazing solar-orange/crimson arcane glow.
		pal.agedOak = lootMatDef{Color: lootHexColor("#34201c"), Roughness: 0.64, Metallic: 0.04}
		pal.darkTimber = lootMatDef{Color: lootHexColor("#1e1416"), Roughness: 0.70, Metallic: 0.04}
		pal.metalTrim = lootMatDef{Color: lootHexColor("#221c2c"), Roughness: 0.18, Metallic: 0.95, Emissive: lootHexEmissive("#4c2068", 0.35)}
		pal.arcaneGlow = lootMatDef{Color: lootHexColor("#ff6a18"), Roughness: 0.14, Metallic: 0.14, Emissive: lootHexEmissive("#ff5e12", 4.5)}
		pal.potionGlass = lootMatDef{Color: lootHexColor("#d86832"), Roughness: 0.10, Metallic: 0.12}
	default:
		return lootPalette{}, false
	}
	return pal, true
}

func lootIsPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func lootResolveSpec(spec LootSpec) (lootResolvedSpec, error) {
	assetType := strings.ToLower(strings.TrimSpace(spec.Type))
	if assetType == "" {
		assetType = DefaultLootType
	}
	validType := false
	for _, t := range LootTypes() {
		if assetType == t {
			validType = true
			break
		}
	}
	if !validType {
		return lootResolvedSpec{}, fmt.Errorf("scene: unsupported loot type %q (want one of: %s)", spec.Type, strings.Join(LootTypes(), ", "))
	}

	state := strings.ToLower(strings.TrimSpace(spec.State))
	if state == "" {
		state = DefaultLootState
	}
	validState := false
	for _, s := range LootStates() {
		if state == s {
			validState = true
			break
		}
	}
	if !validState {
		return lootResolvedSpec{}, fmt.Errorf("scene: unsupported loot state %q (want one of: %s)", spec.State, strings.Join(LootStates(), ", "))
	}

	tier := strings.ToLower(strings.TrimSpace(spec.Tier))
	if tier == "" {
		tier = DefaultLootTier
	}
	palette, ok := lootResolvePalette(tier, state)
	if !ok {
		return lootResolvedSpec{}, fmt.Errorf("scene: unsupported loot tier %q (want one of: %s)", spec.Tier, strings.Join(LootTiers(), ", "))
	}

	defW, defD, defH := lootDefaultDims(assetType)
	w := spec.Width
	if w == 0 {
		w = defW
	} else if !lootIsPositiveFinite(w) {
		return lootResolvedSpec{}, fmt.Errorf("scene: loot width must be positive, got %v", spec.Width)
	}
	d := spec.Depth
	if d == 0 {
		d = defD
	} else if !lootIsPositiveFinite(d) {
		return lootResolvedSpec{}, fmt.Errorf("scene: loot depth must be positive, got %v", spec.Depth)
	}
	h := spec.Height
	if h == 0 {
		h = defH
	} else if !lootIsPositiveFinite(h) {
		return lootResolvedSpec{}, fmt.Errorf("scene: loot height must be positive, got %v", spec.Height)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultLootSeed
	}

	return lootResolvedSpec{
		assetType: assetType,
		state:     state,
		tier:      tier,
		width:     w,
		depth:     d,
		height:    h,
		seed:      seed,
		palette:   palette,
	}, nil
}

// lootRNG is a deterministic xorshift64* PRNG for dungeon loot prop variation.
type lootRNG struct {
	state uint64
}

func lootNewRNG(seed int64) *lootRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xfeedfacecafebeef
	}
	return &lootRNG{state: s}
}

func (r *lootRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *lootRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *lootRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

func (r *lootRNG) IntN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// lootMeshBuilder accumulates indexed triangle geometry with clean world-scale UVs and unit normals.
type lootMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func lootNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func lootCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func lootSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func lootAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func lootScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func lootTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *lootMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *lootMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := lootNormalize3(n)
	i0 := b.AddVertex(p0, nn, lootTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, lootTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, lootTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *lootMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := lootNormalize3(n)
	i0 := b.AddVertex(p0, nn, lootTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, lootTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, lootTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, lootTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

// addBox emits an axis-aligned closed box [x0,x1] x [y0,y1] x [z0,z1].
func (b *lootMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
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

// addRotatedBoxY emits a box centered at (cx, cz) spanning [y0, y1] rotated around Y by yawRad.
func (b *lootMeshBuilder) AddRotatedBoxY(cx, cz, sx, sz, y0, y1, yawRad float64) {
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

// addRotatedBoxZ emits a box centered at (cx, cy, cz) rotated around Z by rollRad (useful for tilted books).
func (b *lootMeshBuilder) addRotatedBoxZ(cx, cy, cz, sx, sy, sz, rollRad float64) {
	if sx <= 1e-7 || sy <= 1e-7 || sz <= 1e-7 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c, s := math.Cos(rollRad), math.Sin(rollRad)
	xf := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{cx + lx*c - ly*s, cy + lx*s + ly*c, cz + lz}
	}
	nxf := func(nx, ny, nz float64) [3]float64 {
		return [3]float64{nx*c - ny*s, nx*s + ny*c, nz}
	}
	b.AddQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), nxf(0, 1, 0))
	b.AddQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), nxf(0, -1, 0))
	b.AddQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), [3]float64{0, 0, 1})
	b.AddQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), [3]float64{0, 0, -1})
	b.AddQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), nxf(1, 0, 0))
	b.AddQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), nxf(-1, 0, 0))
}

// addCylinderY emits a closed vertical cylinder or frustum along Y from y0 (rBot) to y1 (rTop).
func (b *lootMeshBuilder) AddCylinderY(cx, cz, y0, y1, rBot, rTop float64, segs int) {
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

// addFrustum emits a closed frustum tube between arbitrary 3D points p0 (r0) and p1 (r1).
func (b *lootMeshBuilder) AddFrustum(p0, p1 [3]float64, r0, r1 float64, segs int) {
	if (r0 <= 1e-7 && r1 <= 1e-7) || segs < 3 {
		return
	}
	axis := lootSub3(p1, p0)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length <= 1e-7 {
		return
	}
	dir := lootScale3(axis, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := lootNormalize3(lootCross3(up, dir))
	v := lootNormalize3(lootCross3(dir, u))

	dr := r0 - r1
	slopeLen := math.Hypot(length, dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)

		dir0 := lootAdd3(lootScale3(u, math.Cos(a0)), lootScale3(v, math.Sin(a0)))
		dir1 := lootAdd3(lootScale3(u, math.Cos(a1)), lootScale3(v, math.Sin(a1)))
		dirM := lootAdd3(lootScale3(u, math.Cos(am)), lootScale3(v, math.Sin(am)))

		q0 := lootAdd3(p0, lootScale3(dir0, r0))
		q1 := lootAdd3(p0, lootScale3(dir1, r0))
		t0 := lootAdd3(p1, lootScale3(dir0, r1))
		t1 := lootAdd3(p1, lootScale3(dir1, r1))

		nSide := lootNormalize3(lootAdd3(lootScale3(dirM, nRadial), lootScale3(dir, nAxial)))
		if r1 <= 1e-6 {
			b.AddTri(q0, q1, p1, nSide)
		} else if r0 <= 1e-6 {
			b.AddTri(p0, t1, t0, nSide)
		} else {
			b.AddQuad(q0, q1, t1, t0, nSide)
		}
		if r0 > 1e-6 {
			b.AddTri(p0, q1, q0, lootScale3(dir, -1))
		}
		if r1 > 1e-6 {
			b.AddTri(p1, t0, t1, dir)
		}
	}
}

func (b *lootMeshBuilder) AddStrut(p0, p1 [3]float64, r float64, segs int) {
	b.AddFrustum(p0, p1, r, r, segs)
}

// addEllipsoid emits a UV-mapped ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func (b *lootMeshBuilder) AddEllipsoid(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 || rings < 2 || segs < 3 {
		return
	}
	pt := func(phi, theta float64) ([3]float64, [3]float64) {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		p := [3]float64{
			cx + rx*sp*ct,
			cy + ry*cp,
			cz + rz*sp*st,
		}
		n := lootNormalize3([3]float64{sp * ct / rx, cp / ry, sp * st / rz})
		return p, n
	}
	for r := range rings {
		phi0 := math.Pi * float64(r) / float64(rings)
		phi1 := math.Pi * float64(r+1) / float64(rings)
		for s := range segs {
			th0 := 2.0 * math.Pi * float64(s) / float64(segs)
			th1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			p00, n00 := pt(phi0, th0)
			p01, _ := pt(phi0, th1)
			p10, n10 := pt(phi1, th0)
			p11, _ := pt(phi1, th1)
			nm := lootNormalize3(lootAdd3(n00, n10))
			if r == 0 {
				b.AddTri(p00, p11, p10, nm)
			} else if r == rings-1 {
				b.AddTri(p00, p01, p10, nm)
			} else {
				b.AddQuad(p00, p01, p11, p10, nm)
			}
		}
	}
}

// addGem emits an 8-sided bipyramid faceted gemstone centered at (cx, cy, cz).
func (b *lootMeshBuilder) addGem(cx, cy, cz, r, h float64, segs int) {
	if r <= 1e-7 || h <= 1e-7 || segs < 4 {
		return
	}
	top := [3]float64{cx, cy + h*0.55, cz}
	bot := [3]float64{cx, cy - h*0.45, cz}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		p0 := [3]float64{cx + r*math.Cos(a0), cy, cz + r*math.Sin(a0)}
		p1 := [3]float64{cx + r*math.Cos(a1), cy, cz + r*math.Sin(a1)}
		nTop := lootCross3(lootSub3(p0, p1), lootSub3(top, p1))
		b.AddTri(p1, p0, top, nTop)
		nBot := lootCross3(lootSub3(p1, p0), lootSub3(bot, p0))
		b.AddTri(p0, p1, bot, nBot)
	}
}

// addRingY emits a horizontal torus ring in XZ centered at (cx, cy, cz).
func (b *lootMeshBuilder) AddRingY(cx, cy, cz, majorR, minorR float64, segs int) {
	if majorR <= 1e-7 || minorR <= 1e-7 || segs < 6 {
		return
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		p0 := [3]float64{cx + majorR*math.Cos(a0), cy, cz + majorR*math.Sin(a0)}
		p1 := [3]float64{cx + majorR*math.Cos(a1), cy, cz + majorR*math.Sin(a1)}
		b.AddStrut(p0, p1, minorR, 6)
	}
}

// addRingXY emits a vertical ring in the XY plane centered at (cx, cy, cz) (for suspension rings).
func (b *lootMeshBuilder) addRingXY(cx, cy, cz, majorR, minorR float64, segs int) {
	if majorR <= 1e-7 || minorR <= 1e-7 || segs < 6 {
		return
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		p0 := [3]float64{cx + majorR*math.Cos(a0), cy + majorR*math.Sin(a0), cz}
		p1 := [3]float64{cx + majorR*math.Cos(a1), cy + majorR*math.Sin(a1), cz}
		b.AddStrut(p0, p1, minorR, 6)
	}
}

type lootBuilders struct {
	agedOak      lootMeshBuilder
	darkTimber   lootMeshBuilder
	metalTrim    lootMeshBuilder
	wroughtIron  lootMeshBuilder
	goldCoins    lootMeshBuilder
	arcaneGlow   lootMeshBuilder
	leatherRed   lootMeshBuilder
	leatherBlue  lootMeshBuilder
	parchment    lootMeshBuilder
	forgedSteel  lootMeshBuilder
	fireCoals    lootMeshBuilder
	flameGlow    lootMeshBuilder
	dungeonStone lootMeshBuilder
	potionGlass  lootMeshBuilder
}

// lootRotatePointsX rotates all vertices and normals in a lootBuilders set around the X axis
// passing through (0, pivotY, pivotZ) by angleRad (positive opens a chest lid backward).
func lootRotateBuildersX(lb *lootBuilders, pivotY, pivotZ, angleRad float64) {
	if math.Abs(angleRad) < 1e-9 {
		return
	}
	c, s := math.Cos(angleRad), math.Sin(angleRad)
	rot := func(m *lootMeshBuilder) {
		for i := range m.Pos {
			dy := float64(m.Pos[i].Y) - pivotY
			dz := float64(m.Pos[i].Z) - pivotZ
			m.Pos[i].Y = float32(pivotY + dy*c - dz*s)
			m.Pos[i].Z = float32(pivotZ + dy*s + dz*c)

			ny := float64(m.Nrm[i].Y)
			nz := float64(m.Nrm[i].Z)
			m.Nrm[i].Y = float32(ny*c - nz*s)
			m.Nrm[i].Z = float32(ny*s + nz*c)
		}
	}
	lootForEachBuilder(lb, rot)
}

// lootRotateBuildersY rotates all vertices and normals in lb around the Y axis passing through (pivotX, 0, pivotZ).
func lootRotateBuildersY(lb *lootBuilders, pivotX, pivotZ, angleRad float64) {
	if math.Abs(angleRad) < 1e-9 {
		return
	}
	c, s := math.Cos(angleRad), math.Sin(angleRad)
	rot := func(m *lootMeshBuilder) {
		for i := range m.Pos {
			dx := float64(m.Pos[i].X) - pivotX
			dz := float64(m.Pos[i].Z) - pivotZ
			m.Pos[i].X = float32(pivotX + dx*c + dz*s)
			m.Pos[i].Z = float32(pivotZ - dx*s + dz*c)

			nx := float64(m.Nrm[i].X)
			nz := float64(m.Nrm[i].Z)
			m.Nrm[i].X = float32(nx*c + nz*s)
			m.Nrm[i].Z = float32(-nx*s + nz*c)
		}
	}
	lootForEachBuilder(lb, rot)
}

func lootForEachBuilder(lb *lootBuilders, fn func(*lootMeshBuilder)) {
	fn(&lb.agedOak)
	fn(&lb.darkTimber)
	fn(&lb.metalTrim)
	fn(&lb.wroughtIron)
	fn(&lb.goldCoins)
	fn(&lb.arcaneGlow)
	fn(&lb.leatherRed)
	fn(&lb.leatherBlue)
	fn(&lb.parchment)
	fn(&lb.forgedSteel)
	fn(&lb.fireCoals)
	fn(&lb.flameGlow)
	fn(&lb.dungeonStone)
	fn(&lb.potionGlass)
}

func lootMergeBuilders(dst, src *lootBuilders, ox, oy, oz float64) {
	merge := func(d, s *lootMeshBuilder) {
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
	merge(&dst.agedOak, &src.agedOak)
	merge(&dst.darkTimber, &src.darkTimber)
	merge(&dst.metalTrim, &src.metalTrim)
	merge(&dst.wroughtIron, &src.wroughtIron)
	merge(&dst.goldCoins, &src.goldCoins)
	merge(&dst.arcaneGlow, &src.arcaneGlow)
	merge(&dst.leatherRed, &src.leatherRed)
	merge(&dst.leatherBlue, &src.leatherBlue)
	merge(&dst.parchment, &src.parchment)
	merge(&dst.forgedSteel, &src.forgedSteel)
	merge(&dst.fireCoals, &src.fireCoals)
	merge(&dst.flameGlow, &src.flameGlow)
	merge(&dst.dungeonStone, &src.dungeonStone)
	merge(&dst.potionGlass, &src.potionGlass)
}

// BuildLoot generates a deterministic, ground-aligned (Y=0) procedural RPG dungeon loot prop
// or treasure-vault diorama with distinct PBR materials, clean UVs, unit normals, and glTF tangents.
func BuildLoot(spec LootSpec) (*sceneclothedit1.Scene, LootStats, error) {
	norm, err := lootResolveSpec(spec)
	if err != nil {
		return nil, LootStats{}, err
	}

	rng := lootNewRNG(norm.seed)
	var lb lootBuilders

	switch norm.assetType {
	case LootTypeTreasureChest:
		lootBuildTreasureChest(&lb, norm.width, norm.depth, norm.height, norm.state, rng)
	case LootTypeMimicChest:
		lootBuildMimicChest(&lb, norm.width, norm.depth, norm.height, norm.state, rng)
	case LootTypeAlchemyTable:
		lootBuildAlchemyTable(&lb, norm.width, norm.depth, norm.height, norm.state, rng)
	case LootTypeBookshelf:
		lootBuildBookshelf(&lb, norm.width, norm.depth, norm.height, norm.state, rng)
	case LootTypeWeaponRack:
		lootBuildWeaponRack(&lb, norm.width, norm.depth, norm.height, norm.state, rng)
	case LootTypeBrazier:
		lootBuildBrazier(&lb, norm.width, norm.depth, norm.height, norm.state, rng)
	case LootTypeIronCage:
		lootBuildIronCage(&lb, norm.width, norm.depth, norm.height, norm.state, rng)
	case LootTypeTreasureVault:
		lootBuildTreasureVault(&lb, norm.width, norm.depth, norm.height, norm.state, rng)
	}

	type lootSlot struct {
		name    string
		builder *lootMeshBuilder
		mat     lootMatDef
	}
	pal := norm.palette
	slots := []lootSlot{
		{name: "aged_oak", builder: &lb.agedOak, mat: pal.agedOak},
		{name: "dark_timber", builder: &lb.darkTimber, mat: pal.darkTimber},
		{name: "metal_trim", builder: &lb.metalTrim, mat: pal.metalTrim},
		{name: "wrought_iron", builder: &lb.wroughtIron, mat: pal.wroughtIron},
		{name: "gold_coins", builder: &lb.goldCoins, mat: pal.goldCoins},
		{name: "arcane_glow", builder: &lb.arcaneGlow, mat: pal.arcaneGlow},
		{name: "leather_red", builder: &lb.leatherRed, mat: pal.leatherRed},
		{name: "leather_blue", builder: &lb.leatherBlue, mat: pal.leatherBlue},
		{name: "parchment", builder: &lb.parchment, mat: pal.parchment},
		{name: "forged_steel", builder: &lb.forgedSteel, mat: pal.forgedSteel},
		{name: "fire_coals", builder: &lb.fireCoals, mat: pal.fireCoals},
		{name: "flame_glow", builder: &lb.flameGlow, mat: pal.flameGlow},
		{name: "dungeon_stone", builder: &lb.dungeonStone, mat: pal.dungeonStone},
		{name: "potion_glass", builder: &lb.potionGlass, mat: pal.potionGlass},
	}

	// Enforce exact Y=0 ground alignment across all builders.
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
			Indices:   authorwinding.FaceOutward(sl.builder.Pos, sl.builder.Nrm, sl.builder.Idx),
		})
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, LootStats{}, fmt.Errorf("scene: loot %s %s tangents: %w", norm.assetType, sl.name, err)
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
		return nil, LootStats{}, fmt.Errorf("scene: loot %q produced no geometry", norm.assetType)
	}

	nodeName := "loot_" + strings.ReplaceAll(norm.assetType, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, LootStats{}, err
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
	stats := LootStats{
		Type:        norm.assetType,
		State:       norm.state,
		Tier:        norm.tier,
		Width:       bounds.Max[0] - bounds.Min[0],
		Depth:       bounds.Max[2] - bounds.Min[2],
		Height:      bounds.Max[1] - bounds.Min[1],
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasTangents: hasTangents,
	}
	return sc, stats, nil
}

// BuildLootSceneDoc constructs and validates a companion NSGo Game v4 .scene.yaml
// showcasing the generated dungeon loot prop with moody torchlit dungeon framing.
func BuildLootSceneDoc(stats LootStats, modelPath string) (*sceneformat.SceneDoc, []byte, error) {
	if strings.TrimSpace(modelPath) == "" {
		return nil, nil, fmt.Errorf("scene: loot scene model path cannot be empty")
	}
	cx := 0.5 * (stats.Bounds.Min[0] + stats.Bounds.Max[0])
	cy := 0.5 * (stats.Bounds.Min[1] + stats.Bounds.Max[1])
	cz := 0.5 * (stats.Bounds.Min[2] + stats.Bounds.Max[2])

	dx := stats.Bounds.Max[0] - stats.Bounds.Min[0]
	dy := stats.Bounds.Max[1] - stats.Bounds.Min[1]
	dz := stats.Bounds.Max[2] - stats.Bounds.Min[2]
	radius := 0.5 * math.Sqrt(dx*dx+dy*dy+dz*dz)
	if radius < 0.65 {
		radius = 0.65
	}

	// Primary 3/4 moody torchlit hero camera.
	camDist := radius * 2.60
	camX := cx + camDist*0.62
	camY := cy + radius*0.56
	camZ := cz + camDist*0.78
	camPitch, camYaw := LookAtEuler(camX, camY, camZ, cx, cy, cz)

	// Secondary elevated dungeon overview camera.
	ovX := cx - camDist*0.68
	ovY := cy + radius*1.32
	ovZ := cz + camDist*0.65
	ovPitch, ovYaw := LookAtEuler(ovX, ovY, ovZ, cx, cy, cz)

	fov := float32(44)
	near := float32(0.05)
	far := float32(math.Max(120, camDist*14))

	torchInt := float32(2.8)
	emberFill := float32(1.2)
	cryptRim := float32(0.95)
	ambInt := float32(0.22)
	iblInt := float32(0.35)
	expVal := float32(1.08)

	keyPos := [3]float64{cx + radius*2.5, cy + radius*2.8, cz + radius*2.3}
	keyPitch, keyYaw := LookAtEuler(keyPos[0], keyPos[1], keyPos[2], cx, cy, cz)

	fillPos := [3]float64{cx - radius*2.4, cy + radius*1.4, cz + radius*2.0}
	fillPitch, fillYaw := LookAtEuler(fillPos[0], fillPos[1], fillPos[2], cx, cy, cz)

	rimPos := [3]float64{cx - radius*1.6, cy + radius*2.6, cz - radius*3.0}
	rimPitch, rimYaw := LookAtEuler(rimPos[0], rimPos[1], rimPos[2], cx, cy, cz)

	assetID := "loot_" + strings.ReplaceAll(stats.Type, "-", "_")
	title := "Dungeon Loot " + strings.ToUpper(stats.Type[:1]) + stats.Type[1:]

	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    title,
		Environment: &sceneformat.EnvironmentDoc{
			Sky: &sceneformat.SkyDoc{
				Kind:    sceneformat.SkyGradient,
				Zenith:  "#0c0d14",
				Horizon: "#241a16",
				Ground:  "#120e0c",
			},
			AmbientColor:     "#8e7464",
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
						Name: "Dungeon Loot Hero Camera",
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
						Name: "Dungeon Loot Overview Camera",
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
						Name: "Dungeon Torch Key Light",
						X:    RoundF32Signed(keyPos[0]),
						Y:    RoundF32Signed(keyPos[1]),
						PosZ: RoundF32Signed(keyPos[2]),
						RotX: RoundF32Signed(keyPitch),
						RotY: RoundF32Signed(keyYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     "#ffaa58",
							Intensity: &torchInt,
							Shadows:   true,
							Shadow: sceneformat.ShadowSettings{
								MaxDistance: float32(math.Ceil(radius * 12)),
								Softness:    1.5,
							},
						},
					},
					{
						ID:   "ember_fill",
						Name: "Brazier Ember Fill",
						X:    RoundF32Signed(fillPos[0]),
						Y:    RoundF32Signed(fillPos[1]),
						PosZ: RoundF32Signed(fillPos[2]),
						RotX: RoundF32Signed(fillPitch),
						RotY: RoundF32Signed(fillYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     "#ff7c34",
							Intensity: &emberFill,
						},
					},
					{
						ID:   "crypt_rim",
						Name: "Arcane Crypt Rim",
						X:    RoundF32Signed(rimPos[0]),
						Y:    RoundF32Signed(rimPos[1]),
						PosZ: RoundF32Signed(rimPos[2]),
						RotX: RoundF32Signed(rimPitch),
						RotY: RoundF32Signed(rimYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     "#6886c4",
							Intensity: &cryptRim,
						},
					},
					{
						ID:     assetID,
						Name:   title,
						Groups: []string{"loot", stats.Type, stats.State, stats.Tier},
						Model:  modelPath,
					},
				},
			},
		},
	}

	if err := sceneformat.Validate(doc); err != nil {
		return nil, nil, fmt.Errorf("scene: validate loot scene: %w", err)
	}
	encoded, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, nil, fmt.Errorf("scene: encode loot scene: %w", err)
	}
	return doc, encoded, nil
}

// ============================================================================
// Shared sub-prop builders (chest shell, coins, candles, potions, books, flames)
// ============================================================================

// lootAddArchedLid builds an arched banded chest lid in local coordinates resting on y = baseH,
// spanning [-hw, hw] x [-hd, hd] with arch rise lidH, into dst.
func lootAddArchedLid(dst *lootBuilders, hw, hd, baseH, lidH float64, addClasp bool) {
	archSegs := 8
	bandT := 0.016
	bandW := max(0.045, hw*0.11)
	plankT := 0.036
	capT := 0.014 // of the end caps, whose lower edge the rim covers

	// Arched timber slats along the barrel-vault profile.
	for i := range archSegs {
		a0 := math.Pi * float64(i) / float64(archSegs)
		a1 := math.Pi * float64(i+1) / float64(archSegs)
		am := 0.5 * (a0 + a1)

		z0 := -hd * math.Cos(a0)
		y0 := baseH + lidH*math.Sin(a0)
		z1 := -hd * math.Cos(a1)
		y1 := baseH + lidH*math.Sin(a1)

		// Outer normal in YZ plane.
		nz := -math.Cos(am)
		ny := math.Sin(am)
		nLen := math.Hypot(ny, nz)
		if nLen > 1e-7 {
			ny /= nLen
			nz /= nLen
		}

		// Inner profile, a plank's thickness in from the outer one.
		iz0, iy0 := z0+math.Cos(a0)*plankT, y0-math.Sin(a0)*plankT
		iz1, iy1 := z1+math.Cos(a1)*plankT, y1-math.Sin(a1)*plankT

		// Outer face.
		dst.agedOak.AddQuad(
			[3]float64{-hw, y0, z0},
			[3]float64{hw, y0, z0},
			[3]float64{hw, y1, z1},
			[3]float64{-hw, y1, z1},
			[3]float64{0, ny, nz},
		)
		// Inner face.
		dst.darkTimber.AddQuad(
			[3]float64{hw, iy0, iz0},
			[3]float64{-hw, iy0, iz0},
			[3]float64{-hw, iy1, iz1},
			[3]float64{hw, iy1, iz1},
			[3]float64{0, -ny, -nz},
		)
		// End-cap arch triangles on left (-X) and right (+X).
		dst.agedOak.AddTri(
			[3]float64{hw, baseH, 0},
			[3]float64{hw, y0, z0},
			[3]float64{hw, y1, z1},
			[3]float64{1, 0, 0},
		)
		dst.agedOak.AddTri(
			[3]float64{-hw, baseH, 0},
			[3]float64{-hw, y1, z1},
			[3]float64{-hw, y0, z0},
			[3]float64{-1, 0, 0},
		)
		// Inner sides of the end caps, which an open lid shows.
		for _, side := range []float64{-1, 1} {
			x := side * (hw - capT)
			dst.darkTimber.AddTri(
				[3]float64{x, baseH, 0},
				[3]float64{x, iy0, iz0},
				[3]float64{x, iy1, iz1},
				[3]float64{-side, 0, 0},
			)
		}

		// Raised metal trim straps arching over the lid (left, center, right).
		strapXs := []float64{-hw + bandW*0.55, 0, hw - bandW*0.55}
		for _, sx := range strapXs {
			x0, x1 := sx-bandW*0.5, sx+bandW*0.5
			oz0, oy0 := z0+nz*bandT, y0+ny*bandT
			oz1, oy1 := z1+nz*bandT, y1+ny*bandT
			dst.metalTrim.AddQuad(
				[3]float64{x0, oy0, oz0},
				[3]float64{x1, oy0, oz0},
				[3]float64{x1, oy1, oz1},
				[3]float64{x0, oy1, oz1},
				[3]float64{0, ny, nz},
			)
			// Strap side cheeks.
			dst.metalTrim.AddQuad(
				[3]float64{x1, y0, z0},
				[3]float64{x1, oy0, oz0},
				[3]float64{x1, oy1, oz1},
				[3]float64{x1, y1, z1},
				[3]float64{1, 0, 0},
			)
			dst.metalTrim.AddQuad(
				[3]float64{x0, oy0, oz0},
				[3]float64{x0, y0, z0},
				[3]float64{x0, y1, z1},
				[3]float64{x0, oy1, oz1},
				[3]float64{-1, 0, 0},
			)
		}
	}

	// Lower edges of the slats at the front and back.
	for _, side := range []float64{-1, 1} {
		z0, z1 := side*(hd-plankT), side*hd
		dst.agedOak.AddQuad(
			[3]float64{-hw, baseH, z0},
			[3]float64{hw, baseH, z0},
			[3]float64{hw, baseH, z1},
			[3]float64{-hw, baseH, z1},
			[3]float64{0, -1, 0},
		)
	}

	// Lower lid rim molding frame.
	rimH := 0.032
	dst.metalTrim.AddBox(-hw-0.014, hw+0.014, baseH, baseH+rimH, hd-0.015, hd+0.018)
	dst.metalTrim.AddBox(-hw-0.014, hw+0.014, baseH, baseH+rimH, -hd-0.018, -hd+0.015)
	dst.metalTrim.AddBox(-hw-0.016, -hw+0.015, baseH, baseH+rimH, -hd, hd)
	dst.metalTrim.AddBox(hw-0.015, hw+0.016, baseH, baseH+rimH, -hd, hd)

	// Corner studs along lid rim.
	for _, sx := range []float64{-hw + 0.03, 0, hw - 0.03} {
		dst.wroughtIron.AddEllipsoid(sx, baseH+rimH*0.5, hd+0.022, 0.014, 0.014, 0.010, 4, 6)
	}

	// Front clasp tongue attached to lid front rim.
	if addClasp {
		dst.metalTrim.AddBox(-0.048, 0.048, baseH-0.055, baseH+0.045, hd+0.012, hd+0.036)
	}
}

func lootAddChestBase(lb *lootBuilders, hw, hd, baseH float64, hollow bool) {
	footH := 0.045
	wallT := 0.055

	// Four corner feet raising the chest slightly off Y=0.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := sx * (hw - 0.06)
			fz := sz * (hd - 0.06)
			lb.metalTrim.AddBox(fx-0.065, fx+0.065, 0, footH, fz-0.065, fz+0.065)
		}
	}

	if hollow {
		// Hollow box with recessed interior cavity.
		lb.darkTimber.AddBox(-hw, hw, footH, footH+wallT, -hd, hd)
		lb.agedOak.AddBox(-hw, hw, footH+wallT, baseH, hd-wallT, hd)
		lb.agedOak.AddBox(-hw, hw, footH+wallT, baseH, -hd, -hd+wallT)
		lb.agedOak.AddBox(-hw, -hw+wallT, footH+wallT, baseH, -hd+wallT, hd-wallT)
		lb.agedOak.AddBox(hw-wallT, hw, footH+wallT, baseH, -hd+wallT, hd-wallT)
	} else {
		lb.agedOak.AddBox(-hw, hw, footH, baseH, -hd, hd)
	}

	// Vertical metal corner brackets & center trim band.
	bandW := max(0.05, hw*0.11)
	for _, sx := range []float64{-hw + bandW*0.45, 0, hw - bandW*0.45} {
		lb.metalTrim.AddBox(sx-bandW*0.5, sx+bandW*0.5, footH, baseH+0.004, hd-0.008, hd+0.016)
		lb.metalTrim.AddBox(sx-bandW*0.5, sx+bandW*0.5, footH, baseH+0.004, -hd-0.016, -hd+0.008)
	}
	// Horizontal base & lip metal bands around all 4 sides.
	for _, by := range []float64{footH, baseH - 0.036} {
		lb.metalTrim.AddBox(-hw-0.014, hw+0.014, by, by+0.036, hd-0.01, hd+0.015)
		lb.metalTrim.AddBox(-hw-0.014, hw+0.014, by, by+0.036, -hd-0.015, -hd+0.01)
		lb.metalTrim.AddBox(-hw-0.015, -hw+0.01, by, by+0.036, -hd-0.01, hd+0.01)
		lb.metalTrim.AddBox(hw-0.01, hw+0.015, by, by+0.036, -hd-0.01, hd+0.01)
	}

	// Corner studs & side carrying rings.
	for _, sx := range []float64{-hw + 0.04, 0, hw - 0.04} {
		for _, sy := range []float64{footH + 0.018, baseH - 0.018} {
			lb.wroughtIron.AddEllipsoid(sx, sy, hd+0.020, 0.013, 0.013, 0.009, 4, 6)
		}
	}
	midY := footH + (baseH-footH)*0.55
	for _, side := range []float64{-1, 1} {
		rx := side * (hw + 0.026)
		lb.wroughtIron.AddBox(rx-0.014, rx+0.014, midY-0.03, midY+0.03, -0.04, 0.04)
		lb.wroughtIron.AddRingY(rx+side*0.016, midY-0.045, 0, 0.055, 0.011, 10)
	}

	// Back hinge barrels.
	for _, hx := range []float64{-hw * 0.58, hw * 0.58} {
		lb.wroughtIron.AddBox(hx-0.04, hx+0.04, baseH-0.04, baseH+0.025, -hd-0.030, -hd)
	}
}

func lootAddFlameTongues(lb *lootBuilders, cx, baseY, cz, spreadR, maxH float64, count int, rng *lootRNG) {
	for i := range count {
		ang := 2.0*math.Pi*float64(i)/float64(count) + rng.RangeF(-0.3, 0.3)
		rad := spreadR * rng.RangeF(0.0, 0.72)
		if i == 0 {
			rad = 0
		}
		fx := cx + rad*math.Cos(ang)
		fz := cz + rad*math.Sin(ang)
		fh := maxH * rng.RangeF(0.58, 1.05)
		if i == 0 {
			fh = maxH * 1.15
		}
		fr := max(0.028, spreadR*rng.RangeF(0.22, 0.36))
		leanX := rng.RangeF(-0.04, 0.04)
		leanZ := rng.RangeF(-0.04, 0.04)
		mid := [3]float64{fx + leanX*0.5, baseY + fh*0.48, fz + leanZ*0.5}
		tip := [3]float64{fx + leanX, baseY + fh, fz + leanZ}
		lb.flameGlow.AddFrustum([3]float64{fx, baseY, fz}, mid, fr, fr*0.65, 7)
		lb.flameGlow.AddFrustum(mid, tip, fr*0.65, 0.002, 7)
	}
}

func lootAddCandle(lb *lootBuilders, cx, baseY, cz, h, r float64, lit bool) {
	lb.parchment.AddCylinderY(cx, cz, baseY, baseY+h, r, r*0.92, 8)
	// Dripping wax collar.
	lb.parchment.AddCylinderY(cx, cz, baseY+h-0.018, baseY+h+0.004, r*1.12, r*1.04, 8)
	// Wick.
	lb.wroughtIron.AddCylinderY(cx, cz, baseY+h, baseY+h+0.016, 0.003, 0.002, 5)
	if lit {
		lb.flameGlow.AddCylinderY(cx, cz, baseY+h+0.014, baseY+h+0.056, 0.012, 0.002, 6)
		lb.flameGlow.AddEllipsoid(cx, baseY+h+0.022, cz, 0.012, 0.016, 0.012, 4, 6)
	}
}

func lootAddPotionFlask(lb *lootBuilders, cx, baseY, cz, scale float64, glowing bool) {
	bulbR := 0.058 * scale
	bulbY := baseY + bulbR*0.85
	neckH := 0.075 * scale
	// Glass outer bulb & neck.
	lb.potionGlass.AddEllipsoid(cx, bulbY, cz, bulbR, bulbR*0.92, bulbR, 6, 10)
	lb.potionGlass.AddCylinderY(cx, cz, bulbY+bulbR*0.65, bulbY+bulbR*0.65+neckH, bulbR*0.36, bulbR*0.30, 8)
	lb.potionGlass.AddCylinderY(cx, cz, bulbY+bulbR*0.65+neckH-0.010*scale, bulbY+bulbR*0.65+neckH+0.006*scale, bulbR*0.44, bulbR*0.44, 8)
	// Cork stopper.
	lb.agedOak.AddCylinderY(cx, cz, bulbY+bulbR*0.65+neckH, bulbY+bulbR*0.65+neckH+0.026*scale, bulbR*0.26, bulbR*0.32, 8)
	// Glowing arcane liquid core inside.
	if glowing {
		lb.arcaneGlow.AddEllipsoid(cx, bulbY-0.005*scale, cz, bulbR*0.82, bulbR*0.72, bulbR*0.82, 5, 8)
	}
}

// ============================================================================
// Preset 1: treasure-chest
// ============================================================================

func lootBuildTreasureChest(lb *lootBuilders, w, d, h float64, state string, rng *lootRNG) {
	hw, hd := w*0.5, d*0.5
	baseH := h * 0.56
	lidH := h - baseH

	hollow := state != LootStateClosed
	lootAddChestBase(lb, hw, hd, baseH, hollow)

	// Padlock plate on the chest front.
	lockY := baseH - 0.065
	lb.metalTrim.AddBox(-0.065, 0.065, lockY-0.065, lockY+0.045, hd+0.012, hd+0.032)

	// Build arched lid into sub-builder and hinge around back edge (y=baseH, z=-hd).
	var lid lootBuilders
	lootAddArchedLid(&lid, hw, hd, baseH, lidH, true)

	switch state {
	case LootStateClosed:
		// Padlock latched shut in front.
		lb.wroughtIron.AddBox(-0.042, 0.042, lockY-0.095, lockY-0.010, hd+0.028, hd+0.058)
		lb.wroughtIron.addRingXY(0, lockY-0.002, hd+0.043, 0.026, 0.007, 8)
		lootMergeBuilders(lb, &lid, 0, 0, 0)
	case LootStateOpen:
		// Hinge lid wide open (~102 deg backward).
		lootRotateBuildersX(&lid, baseH, -hd, -102.0*math.Pi/180.0)
		lootMergeBuilders(lb, &lid, 0, 0, 0)

		// Overflowing mound of gold coins inside the chest cavity.
		moundY := baseH - 0.03
		lb.goldCoins.AddEllipsoid(0, moundY, 0, hw*0.84, lidH*0.62, hd*0.78, 7, 14)
		lb.goldCoins.AddEllipsoid(-hw*0.28, moundY+0.03, hd*0.12, hw*0.38, lidH*0.42, hd*0.42, 5, 10)
		lb.goldCoins.AddEllipsoid(hw*0.30, moundY+0.02, -hd*0.10, hw*0.36, lidH*0.38, hd*0.40, 5, 10)

		// Individual stacked coin cylinders & spilling coins on top and around the floor.
		for i := range 22 {
			cx := rng.RangeF(-hw*0.72, hw*0.72)
			cz := rng.RangeF(-hd*0.64, hd*0.64)
			cy := moundY + lidH*0.38*(1.0-0.6*math.Min(1.0, (cx*cx)/(hw*hw)+(cz*cz)/(hd*hd)))
			stackH := rng.RangeF(0.012, 0.045)
			if i%5 == 0 {
				// Spilled coin stack on the dungeon floor in front of the chest.
				fx := rng.RangeF(-hw*0.85, hw*0.85)
				fz := hd + rng.RangeF(0.06, 0.24)
				lb.goldCoins.AddCylinderY(fx, fz, 0, rng.RangeF(0.010, 0.032), 0.028, 0.028, 8)
				continue
			}
			lb.goldCoins.AddCylinderY(cx, cz, cy, cy+stackH, 0.026, 0.026, 8)
		}

		// Glowing faceted arcane gems nestled atop the gold mound.
		for i := range 7 {
			gx := rng.RangeF(-hw*0.58, hw*0.58)
			gz := rng.RangeF(-hd*0.45, hd*0.48)
			gy := moundY + lidH*0.46 + rng.RangeF(0.0, 0.06)
			if i == 0 {
				gx, gz, gy = 0, hd*0.08, moundY+lidH*0.64
			}
			lb.arcaneGlow.addGem(gx, gy, gz, rng.RangeF(0.038, 0.062), rng.RangeF(0.065, 0.110), 6)
		}

		// Unlatched padlock hanging at an angle on the front clasp.
		lb.wroughtIron.addRotatedBoxZ(0.025, lockY-0.065, hd+0.044, 0.072, 0.078, 0.026, 0.35)
	case LootStateLooted:
		// Lid propped half-open (~78 deg), empty hollow interior with a couple stray coins.
		lootRotateBuildersX(&lid, baseH, -hd, -78.0*math.Pi/180.0)
		lootMergeBuilders(lb, &lid, 0, 0, 0)

		floorY := 0.045 + 0.055
		for range 3 {
			cx := rng.RangeF(-hw*0.55, hw*0.55)
			cz := rng.RangeF(-hd*0.45, hd*0.45)
			lb.goldCoins.AddCylinderY(cx, cz, floorY, floorY+0.010, 0.026, 0.026, 8)
		}
	}
}

// ============================================================================
// Preset 2: mimic-chest
// ============================================================================

func lootBuildMimicChest(lb *lootBuilders, w, d, h float64, state string, rng *lootRNG) {
	hw, hd := w*0.5, d*0.5
	baseH := h * 0.50
	lidH := h - baseH

	lootAddChestBase(lb, hw, hd, baseH, true)

	// Dark fleshy interior palate lining the mouth cavity.
	lb.leatherRed.AddBox(-hw+0.055, hw-0.055, 0.09, baseH-0.02, -hd+0.055, hd-0.055)

	// Lower row of jagged bone-white teeth along the front & side lips.
	toothCount := 7
	for i := range toothCount {
		t := -0.82 + 1.64*float64(i)/float64(toothCount-1)
		tx := t * (hw - 0.06)
		th := 0.085 + rng.RangeF(0.0, 0.055)
		if i == 0 || i == toothCount-1 {
			th *= 1.25 // Corner fangs.
		}
		lb.parchment.AddFrustum(
			[3]float64{tx, baseH - 0.01, hd - 0.035},
			[3]float64{tx + rng.RangeF(-0.01, 0.01), baseH + th, hd - 0.015},
			0.026, 0.002, 5,
		)
	}
	for _, side := range []float64{-1, 1} {
		for j := range 3 {
			tz := hd - 0.14 - float64(j)*((d-0.28)/2.5)
			th := 0.065 + rng.RangeF(0.0, 0.035)
			lb.parchment.AddFrustum(
				[3]float64{side * (hw - 0.045), baseH - 0.01, tz},
				[3]float64{side * (hw - 0.030), baseH + th, tz},
				0.022, 0.002, 5,
			)
		}
	}

	// Build hinged upper jaw (arched lid + upper jagged teeth + predatory glowing eyes).
	var jaw lootBuilders
	lootAddArchedLid(&jaw, hw, hd, baseH, lidH, false)

	// Upper row of downward-pointing fangs attached to the lid front rim.
	for i := range toothCount {
		t := -0.80 + 1.60*float64(i)/float64(toothCount-1)
		tx := t * (hw - 0.06)
		th := 0.090 + rng.RangeF(0.0, 0.055)
		if i == 1 || i == toothCount-2 {
			th *= 1.28
		}
		jaw.parchment.AddFrustum(
			[3]float64{tx, baseH + 0.01, hd - 0.035},
			[3]float64{tx, baseH - th, hd - 0.015},
			0.026, 0.002, 5,
		)
	}

	// Cluster of glowing predatory eyes across the brow of the lid.
	eyeSpecs := [][3]float64{
		{-hw * 0.42, baseH + lidH*0.56, 0.042},
		{-hw * 0.18, baseH + lidH*0.64, 0.052},
		{hw * 0.20, baseH + lidH*0.62, 0.050},
		{hw * 0.44, baseH + lidH*0.52, 0.038},
	}
	for _, es := range eyeSpecs {
		ey := es[1]
		// Compute front surface Z on the arch at height ey.
		sVal := min(0.95, max(0.05, (ey-baseH)/lidH))
		ez := hd * math.Sqrt(1.0-sVal*sVal)
		er := es[2]
		// Dark iron/organic eyelid socket + glowing iris orb.
		jaw.darkTimber.AddEllipsoid(es[0], ey, ez+0.008, er*1.25, er*0.95, er*0.75, 5, 8)
		jaw.arcaneGlow.AddEllipsoid(es[0], ey, ez+0.022, er*0.88, er*0.72, er*0.60, 5, 8)
	}

	var jawAngleDeg float64
	switch state {
	case LootStateClosed:
		jawAngleDeg = -14.0 // Slightly cracked open, menacing eyes peeking out.
	case LootStateLooted:
		jawAngleDeg = -34.0 // Defeated/slumped jaw.
	default:
		jawAngleDeg = -64.0 // Wide-open predatory maw.
	}
	lootRotateBuildersX(&jaw, baseH, -hd, jawAngleDeg*math.Pi/180.0)
	lootMergeBuilders(lb, &jaw, 0, 0, 0)

	// Curling fleshy crimson tongue protruding from the maw when open or looted.
	if state != LootStateClosed {
		tonguePts := [][3]float64{
			{0, baseH - 0.06, -hd * 0.20},
			{0.02, baseH + 0.02, hd * 0.35},
			{0.05, baseH + 0.04, hd * 0.95},
			{0.08, baseH - 0.08, hd * 1.38},
			{0.03, baseH - 0.24, hd * 1.56},
			{-0.04, baseH - 0.30, hd * 1.38},
		}
		if state == LootStateLooted {
			// Slumped lolling tongue hanging down to the floor.
			tonguePts = [][3]float64{
				{0, baseH - 0.06, 0},
				{0.04, baseH - 0.04, hd * 0.55},
				{0.10, baseH - 0.16, hd * 1.05},
				{0.16, 0.06, hd * 1.32},
			}
		}
		for i := 0; i < len(tonguePts)-1; i++ {
			t0 := float64(i) / float64(len(tonguePts)-1)
			t1 := float64(i+1) / float64(len(tonguePts)-1)
			r0 := 0.068*(1.0-0.55*t0) + 0.015
			r1 := 0.068*(1.0-0.55*t1) + 0.015
			lb.leatherRed.AddFrustum(tonguePts[i], tonguePts[i+1], r0, r1, 8)
		}
	}
}

// ============================================================================
// Preset 3: alchemy-table
// ============================================================================

func lootBuildAlchemyTable(lb *lootBuilders, w, d, h float64, state string, rng *lootRNG) {
	hw, hd := w*0.5, d*0.5
	tableH := min(h*0.48, 0.86)
	legT := 0.08

	// Four sturdy dark-timber legs with lower stretcher shelf.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * (hw - 0.10)
			lz := sz * (hd - 0.10)
			lb.darkTimber.AddBox(lx-legT*0.5, lx+legT*0.5, 0, tableH-0.05, lz-legT*0.5, lz+legT*0.5)
			lb.metalTrim.AddBox(lx-legT*0.58, lx+legT*0.58, 0, 0.04, lz-legT*0.58, lz+legT*0.58)
		}
	}
	// Lower cross-stretchers and storage plank.
	lb.darkTimber.AddBox(-hw+0.10, hw-0.10, 0.18, 0.24, -hd+0.10, -hd+0.16)
	lb.darkTimber.AddBox(-hw+0.10, hw-0.10, 0.18, 0.24, hd-0.16, hd-0.10)
	lb.agedOak.AddBox(-hw+0.12, hw-0.12, 0.22, 0.26, -hd+0.14, hd-0.14)

	// Thick oak workbench tabletop with iron corner plates.
	lb.agedOak.AddBox(-hw, hw, tableH-0.06, tableH, -hd, hd)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (hw - 0.05)
			cz := sz * (hd - 0.05)
			lb.metalTrim.AddBox(cx-0.06, cx+0.06, tableH-0.065, tableH+0.006, cz-0.06, cz+0.06)
		}
	}

	// Tiered apothecary backboard & two upper reagent shelves along -Z.
	shelfD := min(0.24, d*0.30)
	backZ0 := -hd
	backZ1 := -hd + shelfD
	lb.darkTimber.AddBox(-hw+0.04, -hw+0.11, tableH, h, backZ0, backZ1)
	lb.darkTimber.AddBox(hw-0.11, hw-0.04, tableH, h, backZ0, backZ1)
	lb.agedOak.AddBox(-hw+0.08, hw-0.08, tableH, h-0.04, backZ0, backZ0+0.03)
	// Crown molding rail.
	lb.darkTimber.AddBox(-hw, hw, h-0.06, h, backZ0-0.02, backZ1+0.03)

	shelfY1 := tableH + (h-tableH)*0.38
	shelfY2 := tableH + (h-tableH)*0.72
	for _, sy := range []float64{shelfY1, shelfY2} {
		lb.agedOak.AddBox(-hw+0.09, hw-0.09, sy-0.03, sy, backZ0+0.02, backZ1)
	}

	// Alembic distillation apparatus on the left half of the tabletop.
	alembicX := -hw * 0.48
	alembicZ := 0.06
	// Wrought-iron tripod burner stand.
	for i := range 3 {
		a := 2.0 * math.Pi * float64(i) / 3.0
		lb.wroughtIron.AddStrut(
			[3]float64{alembicX + 0.14*math.Cos(a), tableH, alembicZ + 0.14*math.Sin(a)},
			[3]float64{alembicX + 0.09*math.Cos(a), tableH + 0.15, alembicZ + 0.09*math.Sin(a)},
			0.012, 6,
		)
	}
	lb.wroughtIron.AddRingY(alembicX, tableH+0.15, alembicZ, 0.095, 0.012, 10)
	if state == LootStateOpen {
		lb.flameGlow.AddCylinderY(alembicX, alembicZ, tableH+0.02, tableH+0.11, 0.035, 0.004, 7)
	}
	// Glass boiling retort & condenser tube leading to a receiving flask.
	lb.potionGlass.AddEllipsoid(alembicX, tableH+0.24, alembicZ, 0.115, 0.105, 0.115, 7, 12)
	if state != LootStateLooted {
		lb.arcaneGlow.AddEllipsoid(alembicX, tableH+0.21, alembicZ, 0.094, 0.075, 0.094, 6, 10)
	}
	lb.potionGlass.AddCylinderY(alembicX, alembicZ, tableH+0.33, tableH+0.44, 0.036, 0.030, 8)
	// Curved condenser tube.
	lb.potionGlass.AddStrut([3]float64{alembicX, tableH + 0.43, alembicZ}, [3]float64{alembicX + 0.16, tableH + 0.48, alembicZ + 0.02}, 0.014, 6)
	lb.potionGlass.AddStrut([3]float64{alembicX + 0.16, tableH + 0.48, alembicZ + 0.02}, [3]float64{alembicX + 0.30, tableH + 0.24, alembicZ + 0.04}, 0.014, 6)
	lootAddPotionFlask(lb, alembicX+0.32, tableH, alembicZ+0.04, 1.15, state == LootStateOpen)

	// Stone mortar & pestle on the right side.
	mortarX := hw * 0.56
	mortarZ := hd * 0.26
	lb.dungeonStone.AddCylinderY(mortarX, mortarZ, tableH, tableH+0.12, 0.075, 0.105, 10)
	lb.dungeonStone.AddStrut(
		[3]float64{mortarX - 0.02, tableH + 0.08, mortarZ},
		[3]float64{mortarX + 0.07, tableH + 0.22, mortarZ - 0.03},
		0.018, 6,
	)

	// Spellbook in the center-right of the workbench.
	bookX := hw * 0.12
	bookZ := hd * 0.22
	if state == LootStateOpen {
		// Open spellbook angled up on a small wooden lectern wedge.
		lb.darkTimber.AddBox(bookX-0.18, bookX+0.18, tableH, tableH+0.04, bookZ-0.13, bookZ+0.13)
		lb.leatherRed.addRotatedBoxZ(bookX-0.11, tableH+0.06, bookZ, 0.20, 0.022, 0.26, -0.18)
		lb.leatherRed.addRotatedBoxZ(bookX+0.11, tableH+0.06, bookZ, 0.20, 0.022, 0.26, 0.18)
		lb.parchment.addRotatedBoxZ(bookX-0.10, tableH+0.078, bookZ, 0.18, 0.026, 0.23, -0.18)
		lb.parchment.addRotatedBoxZ(bookX+0.10, tableH+0.078, bookZ, 0.18, 0.026, 0.23, 0.18)
		// Glowing arcane rune sigil on the right page.
		lb.arcaneGlow.AddBox(bookX+0.05, bookX+0.14, tableH+0.095, tableH+0.104, bookZ-0.05, bookZ+0.05)
	} else {
		// Closed leather-bound grimoire resting flat.
		yaw := 0.12
		if state == LootStateLooted {
			yaw = 0.42
		}
		lb.leatherRed.AddRotatedBoxY(bookX, bookZ, 0.24, 0.30, tableH, tableH+0.055, yaw)
		lb.parchment.AddRotatedBoxY(bookX, bookZ, 0.22, 0.27, tableH+0.012, tableH+0.044, yaw)
		lb.metalTrim.AddRotatedBoxY(bookX, bookZ, 0.25, 0.05, tableH+0.050, tableH+0.062, yaw)
	}

	// Potion flasks lined up on the upper apothecary shelves.
	flaskSlots := 6
	if state == LootStateLooted {
		flaskSlots = 2
	}
	for sIdx, sy := range []float64{shelfY1, shelfY2} {
		for i := range flaskSlots {
			t := -0.78 + 1.56*float64(i)/float64(max(1, flaskSlots-1))
			fx := t*(hw-0.22) + rng.RangeF(-0.025, 0.025)
			fz := backZ0 + shelfD*0.52 + rng.RangeF(-0.02, 0.02)
			sc := rng.RangeF(0.85, 1.25)
			glow := state == LootStateOpen && (i+sIdx)%2 == 0
			lootAddPotionFlask(lb, fx, sy, fz, sc, glow)
		}
	}

	// Burning candle on the right corner of the workbench.
	lootAddCandle(lb, hw-0.16, tableH, -hd+shelfD+0.12, 0.16, 0.028, state == LootStateOpen)
}

// ============================================================================
// Preset 4: bookshelf
// ============================================================================

func lootBuildBookshelf(lb *lootBuilders, w, d, h float64, state string, rng *lootRNG) {
	hw, hd := w*0.5, d*0.5
	sideT := 0.06
	backT := 0.035

	// Heavy plinth base, side stiles, back panel, and carved crown cornice.
	lb.darkTimber.AddBox(-hw-0.03, hw+0.03, 0, 0.12, -hd-0.02, hd+0.03)
	lb.darkTimber.AddBox(-hw, -hw+sideT, 0.12, h-0.12, -hd, hd)
	lb.darkTimber.AddBox(hw-sideT, hw, 0.12, h-0.12, -hd, hd)
	lb.agedOak.AddBox(-hw+sideT, hw-sideT, 0.12, h-0.12, -hd, -hd+backT)
	// Carved crown cornice + metal corner accents.
	lb.darkTimber.AddBox(-hw-0.05, hw+0.05, h-0.12, h, -hd-0.03, hd+0.05)
	lb.metalTrim.AddBox(-hw-0.055, hw+0.055, h-0.135, h-0.115, hd+0.02, hd+0.055)

	// 4 interior shelves dividing the bookcase into 5 compartments.
	shelfCount := 5
	usableH := h - 0.24
	rowH := usableH / float64(shelfCount)
	innerW := w - 2*sideT - 0.04

	for row := range shelfCount {
		sy := 0.12 + float64(row)*rowH
		if row > 0 {
			lb.agedOak.AddBox(-hw+sideT, hw-sideT, sy-0.032, sy, -hd+backT, hd-0.01)
		}

		// Populate shelf with varied leather-bound tomes, rolled scrolls, and top-shelf skull/candle.
		if row == shelfCount-1 {
			// Top shelf: glowing candle + carved skull bookend + rolled parchment scrolls.
			lootAddCandle(lb, -hw*0.52, sy, 0.02, 0.18, 0.030, state == LootStateOpen)
			// Stylized bone skull bookend on right side.
			skX := hw * 0.54
			lb.parchment.AddEllipsoid(skX, sy+0.11, 0.02, 0.085, 0.095, 0.095, 6, 10)
			lb.parchment.AddBox(skX-0.055, skX+0.055, sy, sy+0.075, -0.02, 0.09)
			// Glowing eye sockets on the skull.
			lb.arcaneGlow.AddEllipsoid(skX-0.032, sy+0.115, 0.098, 0.018, 0.018, 0.012, 4, 6)
			lb.arcaneGlow.AddEllipsoid(skX+0.032, sy+0.115, 0.098, 0.018, 0.018, 0.012, 4, 6)
			// Rolled scrolls tied in center.
			for s := range 3 {
				sx := -0.14 + float64(s)*0.12
				lb.parchment.AddFrustum([3]float64{sx, sy + 0.035, -hd + 0.08}, [3]float64{sx, sy + 0.035, hd - 0.04}, 0.032, 0.032, 8)
				lb.metalTrim.AddFrustum([3]float64{sx, sy + 0.035, -0.02}, [3]float64{sx, sy + 0.035, 0.02}, 0.035, 0.035, 8)
			}
			continue
		}

		// Pack varied books across the shelf width.
		cursorX := -innerW * 0.5
		maxX := innerW * 0.5
		for cursorX < maxX-0.07 {
			// Leave ransacked gaps when looted.
			if state == LootStateLooted && rng.NextF() < 0.48 {
				cursorX += rng.RangeF(0.10, 0.22)
				continue
			}
			if state == LootStateOpen && rng.NextF() < 0.14 {
				cursorX += rng.RangeF(0.06, 0.12)
				continue
			}

			bw := rng.RangeF(0.038, 0.072)
			bh := rowH * rng.RangeF(0.56, 0.80)
			bd := (d - backT - 0.08) * rng.RangeF(0.75, 0.96)
			tilt := 0.0
			if state != LootStateClosed && rng.NextF() < 0.28 {
				tilt = rng.RangeF(-0.18, 0.18)
			}
			bx := cursorX + bw*0.5 + math.Abs(tilt)*bh*0.35
			if bx+bw*0.5 > maxX {
				break
			}
			bz := -hd + backT + bd*0.5 + rng.RangeF(0.01, 0.04)

			cover := &lb.leatherRed
			switch rng.IntN(3) {
			case 1:
				cover = &lb.leatherBlue
			case 2:
				cover = &lb.darkTimber
			}
			cover.addRotatedBoxZ(bx, sy+bh*0.5, bz, bw, bh, bd, tilt)
			// Gold/silver spine band accent.
			lb.metalTrim.addRotatedBoxZ(bx, sy+bh*0.72, bz+bd*0.5+0.003, bw*0.92, 0.018, 0.008, tilt)
			cursorX = bx + bw*0.5 + 0.006 + math.Abs(tilt)*bh*0.35
		}
	}
}

// ============================================================================
// Preset 5: weapon-rack
// ============================================================================

func lootBuildWeaponRack(lb *lootBuilders, w, d, h float64, state string, rng *lootRNG) {
	hw, hd := w*0.5, d*0.5

	// Heavy timber A-frame / trestle armory stand resting on Y=0.
	for _, side := range []float64{-1, 1} {
		px := side * (hw - 0.09)
		// Base runner foot.
		lb.darkTimber.AddBox(px-0.06, px+0.06, 0, 0.08, -hd, hd)
		// Twin angled upright posts meeting at the top rail.
		lb.darkTimber.AddBox(px-0.05, px+0.05, 0.08, h*0.88, -0.06, 0.06)
		// Angled side braces.
		lb.agedOak.AddStrut([3]float64{px, 0.08, hd - 0.06}, [3]float64{px, h * 0.45, 0.03}, 0.035, 6)
		lb.agedOak.AddStrut([3]float64{px, 0.08, -hd + 0.06}, [3]float64{px, h * 0.45, -0.03}, 0.035, 6)
		// Iron cap finial.
		lb.metalTrim.AddBox(px-0.065, px+0.065, h*0.88, h*0.93, -0.075, 0.075)
	}

	// Lower tray trough, mid notched cradle rail, and top tie beam.
	lb.agedOak.AddBox(-hw+0.06, hw-0.06, 0.14, 0.21, -0.14, 0.14)
	lb.agedOak.AddBox(-hw+0.06, hw-0.06, h*0.56, h*0.62, -0.06, 0.08)
	lb.darkTimber.AddBox(-hw+0.04, hw-0.04, h*0.84, h*0.90, -0.055, 0.055)

	if state == LootStateClosed {
		// Iron security locking crossbar pinned across the weapon rack.
		lb.wroughtIron.AddBox(-hw+0.02, hw-0.02, h*0.64, h*0.69, 0.08, 0.12)
		lb.metalTrim.AddBox(-0.05, 0.05, h*0.61, h*0.71, 0.11, 0.15)
	}

	if state == LootStateLooted {
		// Mostly empty rack: only one lone crooked dagger left behind.
		dx := -hw * 0.35
		lb.forgedSteel.AddBox(dx-0.018, dx+0.018, 0.22, 0.56, -0.008, 0.008)
		lb.metalTrim.AddBox(dx-0.06, dx+0.06, 0.56, 0.585, -0.018, 0.018)
		lb.leatherRed.AddCylinderY(dx, 0, 0.585, 0.70, 0.016, 0.016, 6)
		return
	}

	// 1. Two forged broadswords standing blade-down on the left side.
	swordXs := []float64{-hw * 0.54, -hw * 0.22}
	for i, sx := range swordXs {
		bladeH := h*0.58 + rng.RangeF(-0.04, 0.04)
		baseY := 0.21
		// Double-edged forged steel blade + fuller ridge.
		lb.forgedSteel.AddBox(sx-0.032, sx+0.032, baseY+0.12, baseY+bladeH, -0.009, 0.009)
		lb.forgedSteel.AddFrustum([3]float64{sx, baseY + 0.12, 0}, [3]float64{sx, baseY, 0}, 0.028, 0.003, 4)
		// Crossguard, leather grip, and tier metal pommel.
		guardY := baseY + bladeH
		lb.metalTrim.AddBox(sx-0.13, sx+0.13, guardY, guardY+0.028, -0.022, 0.022)
		lb.leatherRed.AddCylinderY(sx, 0, guardY+0.028, guardY+0.21, 0.020, 0.018, 8)
		lb.metalTrim.AddEllipsoid(sx, guardY+0.235, 0, 0.034, 0.030, 0.026, 5, 8)
		if i == 0 {
			lb.arcaneGlow.addGem(sx, guardY+0.014, 0.024, 0.016, 0.028, 6)
		}
	}

	// 2. Tall forged halberd / polearm standing in the center-right.
	halX := hw * 0.12
	lb.darkTimber.AddCylinderY(halX, 0.01, 0.21, h*0.96, 0.020, 0.019, 8)
	// Spear spike tip.
	lb.forgedSteel.AddFrustum([3]float64{halX, h * 0.94, 0.01}, [3]float64{halX, h * 1.12, 0.01}, 0.026, 0.002, 4)
	// Curved axe blade cheek & rear fluke.
	lb.forgedSteel.AddBox(halX+0.01, halX+0.19, h*0.76, h*0.96, 0.0, 0.020)
	lb.forgedSteel.AddBox(halX-0.12, halX-0.01, h*0.84, h*0.90, 0.0, 0.018)
	lb.metalTrim.AddCylinderY(halX, 0.01, h*0.75, h*0.95, 0.026, 0.026, 8)

	// 3. Round heraldic bossed shield mounted on the right side facing +Z.
	shX := hw * 0.56
	shY := h * 0.50
	shZ := 0.11
	shR := min(0.32, w*0.23)
	// Shield wooden face & crimson heraldry disc.
	lb.leatherRed.AddFrustum([3]float64{shX, shY, shZ - 0.022}, [3]float64{shX, shY, shZ + 0.018}, shR, shR*0.96, 16)
	// Metal rim ring & central forged steel shield boss.
	lb.metalTrim.addRingXY(shX, shY, shZ+0.008, shR, 0.020, 16)
	lb.forgedSteel.AddEllipsoid(shX, shY, shZ+0.025, shR*0.26, shR*0.26, 0.055, 5, 10)
}

// ============================================================================
// Preset 6: brazier
// ============================================================================

func lootBuildBrazier(lb *lootBuilders, w, d, h float64, state string, rng *lootRNG) {
	rBase := min(w, d) * 0.44
	bowlY0 := h * 0.58
	bowlY1 := h * 0.80
	bowlR := rBase * 0.96

	// Heavy wrought-iron pedestal ring & three curved tripod legs resting on Y=0.
	lb.wroughtIron.AddRingY(0, 0.08, 0, rBase*0.72, 0.024, 14)
	for i := range 3 {
		a := 2.0*math.Pi*float64(i)/3.0 + math.Pi/6.0
		ca, sa := math.Cos(a), math.Sin(a)
		pFoot := [3]float64{rBase * 0.92 * ca, 0.02, rBase * 0.92 * sa}
		pKnee := [3]float64{rBase * 0.52 * ca, bowlY0 * 0.55, rBase * 0.52 * sa}
		pRim := [3]float64{bowlR * 0.95 * ca, bowlY1, bowlR * 0.95 * sa}
		// Claw foot pad.
		lb.metalTrim.AddCylinderY(pFoot[0], pFoot[2], 0, 0.045, 0.055, 0.042, 8)
		lb.wroughtIron.AddStrut(pFoot, pKnee, 0.032, 7)
		lb.wroughtIron.AddStrut(pKnee, pRim, 0.030, 7)
		// Decorative spear finial atop each tripod leg.
		lb.metalTrim.AddFrustum(pRim, [3]float64{bowlR * 1.04 * ca, bowlY1 + 0.09, bowlR * 1.04 * sa}, 0.026, 0.004, 6)
	}

	// Central support column & riveted fire bowl.
	lb.wroughtIron.AddCylinderY(0, 0, 0.08, bowlY0, 0.055, 0.085, 10)
	lb.wroughtIron.AddCylinderY(0, 0, bowlY0, bowlY1, bowlR*0.58, bowlR, 14)
	lb.metalTrim.AddRingY(0, bowlY1, 0, bowlR*1.01, 0.026, 16)
	lb.metalTrim.AddRingY(0, bowlY0+0.04, 0, bowlR*0.66, 0.020, 14)

	// Bed of glowing coals (or dark charred coals if unlit).
	coalY := bowlY1 - 0.02
	lb.fireCoals.AddEllipsoid(0, coalY, 0, bowlR*0.86, 0.095, bowlR*0.86, 6, 12)
	for range 12 {
		ca := rng.RangeF(0, 2*math.Pi)
		cr := bowlR * rng.RangeF(0.08, 0.72)
		lb.fireCoals.AddEllipsoid(cr*math.Cos(ca), coalY+rng.RangeF(0.03, 0.08), cr*math.Sin(ca),
			rng.RangeF(0.035, 0.065), rng.RangeF(0.028, 0.050), rng.RangeF(0.035, 0.065), 4, 6)
	}

	switch state {
	case LootStateOpen:
		// Blazing stylized flame tongues rising above the coals.
		lootAddFlameTongues(lb, 0, coalY+0.04, 0, bowlR*0.68, h*0.36, 7, rng)
	case LootStateClosed:
		// Iron damper grate resting over the unlit bowl.
		for i := -2; i <= 2; i++ {
			off := float64(i) * bowlR * 0.28
			span := math.Sqrt(max(0.01, bowlR*bowlR-off*off)) * 0.88
			lb.wroughtIron.AddBox(-span, span, bowlY1+0.02, bowlY1+0.042, off-0.012, off+0.012)
		}
	case LootStateLooted:
		// Extinguished ash bed with no flame tongues.
	}
}

// ============================================================================
// Preset 7: iron-cage
// ============================================================================

func lootBuildIronCage(lb *lootBuilders, w, d, h float64, state string, rng *lootRNG) {
	hw, hd := w*0.5, d*0.5
	cageH := h * 0.80
	barR := 0.016

	// Heavy iron floor pan resting on Y=0 & ceiling frame.
	lb.wroughtIron.AddBox(-hw, hw, 0, 0.06, -hd, hd)
	lb.metalTrim.AddBox(-hw-0.015, hw+0.015, 0.055, 0.11, -hd-0.015, hd+0.015)

	// Four heavy corner posts & horizontal riveted iron bands.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (hw - 0.03)
			cz := sz * (hd - 0.03)
			lb.wroughtIron.AddBox(cx-0.032, cx+0.032, 0.06, cageH, cz-0.032, cz+0.032)
		}
	}
	for _, by := range []float64{cageH * 0.34, cageH * 0.68, cageH - 0.05} {
		// Back, left, right bands (front band leaves room for hinged door).
		lb.metalTrim.AddBox(-hw-0.01, hw+0.01, by, by+0.055, -hd-0.01, -hd+0.04)
		lb.metalTrim.AddBox(-hw-0.01, -hw+0.04, by, by+0.055, -hd, hd)
		lb.metalTrim.AddBox(hw-0.04, hw+0.01, by, by+0.055, -hd, hd)
		if by >= cageH-0.06 {
			lb.metalTrim.AddBox(-hw-0.01, hw+0.01, by, by+0.055, hd-0.04, hd+0.01)
		}
	}

	// Vertical bars on back (-Z), left (-X), and right (+X) sides.
	barsPerSide := 5
	for i := 1; i < barsPerSide; i++ {
		t := -1.0 + 2.0*float64(i)/float64(barsPerSide)
		bx := t * (hw - 0.06)
		bz := t * (hd - 0.06)
		lb.wroughtIron.AddCylinderY(bx, -hd+0.03, 0.06, cageH, barR, barR, 6)
		lb.wroughtIron.AddCylinderY(-hw+0.03, bz, 0.06, cageH, barR, barR, 6)
		lb.wroughtIron.AddCylinderY(hw-0.03, bz, 0.06, cageH, barR, barR, 6)
	}

	// Hinged front barred door pivoting around left front post (-hw+0.03, hd-0.03).
	var door lootBuilders
	doorY0 := 0.11
	doorY1 := cageH - 0.055
	doorX0 := -hw + 0.05
	doorX1 := hw - 0.05
	doorZ := hd - 0.03
	door.metalTrim.AddBox(doorX0, doorX1, doorY0, doorY0+0.045, doorZ-0.02, doorZ+0.02)
	door.metalTrim.AddBox(doorX0, doorX1, doorY1-0.045, doorY1, doorZ-0.02, doorZ+0.02)
	door.metalTrim.AddBox(doorX0, doorX0+0.04, doorY0, doorY1, doorZ-0.02, doorZ+0.02)
	door.metalTrim.AddBox(doorX1-0.04, doorX1, doorY0, doorY1, doorZ-0.02, doorZ+0.02)
	for i := 1; i < barsPerSide; i++ {
		t := float64(i) / float64(barsPerSide)
		bx := doorX0 + t*(doorX1-doorX0)
		door.wroughtIron.AddCylinderY(bx, doorZ, doorY0, doorY1, barR, barR, 6)
	}
	// Door latch plate.
	door.metalTrim.AddBox(doorX1-0.11, doorX1+0.02, (doorY0+doorY1)*0.5-0.05, (doorY0+doorY1)*0.5+0.05, doorZ-0.025, doorZ+0.035)

	switch state {
	case LootStateClosed:
		// Door latched shut.
		lootMergeBuilders(lb, &door, 0, 0, 0)
	case LootStateOpen:
		// Door swung wide open outward (~100 deg).
		lootRotateBuildersY(&door, doorX0, doorZ, -100.0*math.Pi/180.0)
		lootMergeBuilders(lb, &door, 0, 0, 0)
	case LootStateLooted:
		// Door ajar (~58 deg) with a broken iron chain/manacle on the cage floor.
		lootRotateBuildersY(&door, doorX0, doorZ, -58.0*math.Pi/180.0)
		lootMergeBuilders(lb, &door, 0, 0, 0)
		lb.wroughtIron.AddRingY(rng.RangeF(-0.12, 0.12), 0.08, rng.RangeF(-0.10, 0.10), 0.075, 0.015, 10)
		lb.wroughtIron.AddRingY(0.08, 0.08, 0.10, 0.065, 0.014, 10)
	}

	// Conical iron top suspension struts converging to a heavy overhead hanging ring.
	apexY := h - 0.18
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lb.wroughtIron.AddStrut(
				[3]float64{sx * (hw - 0.03), cageH, sz * (hd - 0.03)},
				[3]float64{0, apexY, 0},
				0.022, 6,
			)
		}
	}
	lb.metalTrim.AddCylinderY(0, 0, apexY-0.03, apexY+0.05, 0.065, 0.048, 10)
	lb.metalTrim.addRingXY(0, apexY+0.12, 0, 0.085, 0.020, 12)
}

// ============================================================================
// Preset 8: treasure-vault (complete miniature dungeon loot-room diorama)
// ============================================================================

func lootBuildTreasureVault(lb *lootBuilders, w, d, h float64, state string, rng *lootRNG) {
	hw, hd := w*0.5, d*0.5
	slabH := 0.16

	// Flagged dungeon stone floor slab resting on Y=0.
	tilesX := max(5, int(math.Round(w/0.85)))
	tilesZ := max(4, int(math.Round(d/0.85)))
	tw := w / float64(tilesX)
	td := d / float64(tilesZ)
	for ix := range tilesX {
		for iz := range tilesZ {
			x0 := -hw + float64(ix)*tw + 0.012
			x1 := -hw + float64(ix+1)*tw - 0.012
			z0 := -hd + float64(iz)*td + 0.012
			z1 := -hd + float64(iz+1)*td - 0.012
			topH := slabH + rng.RangeF(-0.008, 0.008)
			lb.dungeonStone.AddBox(x0, x1, 0, topH, z0, z1)
		}
	}
	// Raised stone dais under the hero treasure chest.
	daisH := slabH + 0.12
	lb.dungeonStone.AddBox(-0.95, 0.95, slabH, daisH, -0.65, 0.72)
	lb.metalTrim.AddBox(-0.98, 0.98, daisH-0.025, daisH+0.005, -0.68, 0.75)

	// Cutaway low dungeon stone back (-Z) and left (-X) walls with corner pilasters.
	wallT := 0.22
	wallH := h
	lb.dungeonStone.AddBox(-hw, hw, slabH, wallH, -hd, -hd+wallT)
	lb.dungeonStone.AddBox(-hw, -hw+wallT, slabH, wallH, -hd, hd)
	for _, px := range []float64{-hw + 0.14, 0, hw - 0.14} {
		lb.dungeonStone.AddBox(px-0.14, px+0.14, slabH, wallH+0.06, -hd-0.04, -hd+wallT+0.08)
	}

	placeSub := func(ox, oy, oz, yawRad float64, build func(sub *lootBuilders)) {
		var sub lootBuilders
		build(&sub)
		if math.Abs(yawRad) > 1e-6 {
			lootRotateBuildersY(&sub, 0, 0, yawRad)
		}
		lootMergeBuilders(lb, &sub, ox, oy, oz)
	}

	// 1. Hero treasure chest centered on the stone dais.
	placeSub(0, daisH, 0.02, 0, func(sub *lootBuilders) {
		lootBuildTreasureChest(sub, 1.25, 0.78, 0.84, state, rng)
	})

	// 2. Tall library bookshelf along the back-left wall.
	placeSub(-hw*0.52, slabH, -hd+wallT+0.30, 0, func(sub *lootBuilders) {
		lootBuildBookshelf(sub, min(1.45, w*0.28), 0.46, min(2.20, h-slabH-0.15), state, rng)
	})

	// 3. Weapon rack along the back-right wall.
	placeSub(hw*0.52, slabH, -hd+wallT+0.38, -0.14, func(sub *lootBuilders) {
		lootBuildWeaponRack(sub, min(1.40, w*0.27), 0.58, min(1.62, h-slabH-0.25), state, rng)
	})

	// 4. Wizard's alchemy table along the left cutaway wall (rotated +90 deg to face inward).
	placeSub(-hw+wallT+0.52, slabH, hd*0.30, math.Pi*0.5, func(sub *lootBuilders) {
		lootBuildAlchemyTable(sub, min(1.65, d*0.38), 0.82, min(1.68, h-slabH-0.25), state, rng)
	})

	// 5. Twin glowing wrought-iron braziers flanking the hero treasure dais.
	for _, side := range []float64{-1, 1} {
		placeSub(side*1.55, slabH, hd*0.42, 0, func(sub *lootBuilders) {
			lootBuildBrazier(sub, 0.70, 0.70, 1.18, state, rng)
		})
	}
}
