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

// Supported procedural desert oasis, nomad tent, sandstone arch, and caravan prop presets for BuildDesert.
const (
	DesertTypeOasisPool     = "oasis-pool"
	DesertTypeNomadTent     = "nomad-tent"
	DesertTypeSandstoneArch = "sandstone-arch"
	DesertTypeDatePalm      = "date-palm"
	DesertTypeDesertObelisk = "desert-obelisk"
	DesertTypeCaravanCamp   = "caravan-camp"
	DesertTypeCactusCluster = "cactus-cluster"
	DesertTypeDesertDiorama = "desert-diorama"
)

// Supported desert biome palettes for BuildDesert.
const (
	DesertBiomeSahara    = "sahara"
	DesertBiomeRedRock   = "red-rock"
	DesertBiomeDunesGold = "dunes-gold"
	DesertBiomeMoonlit   = "moonlit"
)

// Default parameters for procedural desert asset generation.
const (
	DefaultDesertType  = DesertTypeOasisPool
	DefaultDesertBiome = DesertBiomeSahara
	DefaultDesertSeed  = int64(1)
)

// DesertTypes returns all 8 supported desert environment preset names in canonical order.
func DesertTypes() []string {
	return []string{
		DesertTypeOasisPool,
		DesertTypeNomadTent,
		DesertTypeSandstoneArch,
		DesertTypeDatePalm,
		DesertTypeDesertObelisk,
		DesertTypeCaravanCamp,
		DesertTypeCactusCluster,
		DesertTypeDesertDiorama,
	}
}

// DesertBiomes returns all 4 supported desert biome material palettes in canonical order.
func DesertBiomes() []string {
	return []string{
		DesertBiomeSahara,
		DesertBiomeRedRock,
		DesertBiomeDunesGold,
		DesertBiomeMoonlit,
	}
}

// DesertSpec configures procedural desert oasis, nomad tent, sandstone arch, and caravan prop generation.
// All assets are ground-aligned with their bottom resting flush on Y = 0 and front facing +Z.
type DesertSpec struct {
	Type   string  `json:"type"`
	Biome  string  `json:"biome,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// DesertStats summarizes a generated procedural desert asset.
type DesertStats struct {
	Type        string         `json:"type"`
	Biome       string         `json:"biome"`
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

type desMatDef struct {
	Color     math3d.Vec4 `json:"-" yaml:"-" xml:"-"`
	Roughness float32     `json:"-" yaml:"-" xml:"-"`
	Metallic  float32     `json:"-" yaml:"-" xml:"-"`
	Emissive  math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
}

type desPalette struct {
	desertSand       desMatDef
	sandstone        desMatDef
	sandstoneDark    desMatDef
	oasisWater       desMatDef
	palmBark         desMatDef
	palmFrond        desMatDef
	tentClothPrimary desMatDef
	tentClothStripe  desMatDef
	timberPole       desMatDef
	terracotta       desMatDef
	brassMetal       desMatDef
	sunGlow          desMatDef
}

type desResolvedSpec struct {
	assetType string
	biome     string
	width     float64
	depth     float64
	height    float64
	seed      int64
	palette   desPalette
}

func desDefaultDims(assetType string) (w, d, h float64) {
	switch assetType {
	case DesertTypeOasisPool:
		return 9.2, 8.4, 5.4
	case DesertTypeNomadTent:
		return 6.4, 5.6, 3.8
	case DesertTypeSandstoneArch:
		return 7.6, 3.2, 5.2
	case DesertTypeDatePalm:
		return 3.8, 3.8, 6.2
	case DesertTypeDesertObelisk:
		return 3.2, 3.2, 6.8
	case DesertTypeCaravanCamp:
		return 6.2, 5.4, 2.8
	case DesertTypeCactusCluster:
		return 3.4, 3.0, 3.6
	case DesertTypeDesertDiorama:
		return 15.0, 13.0, 6.4
	default:
		return 4.0, 4.0, 4.0
	}
}

func desHexColor(hex string) math3d.Vec4 {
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

func desEmissive(hex string, strength float32) math3d.Vec3 {
	c := desHexColor(hex)
	return math3d.Vec3{X: c.X * strength, Y: c.Y * strength, Z: c.Z * strength}
}

func desResolvePalette(biome string) (desPalette, bool) {
	switch biome {
	case DesertBiomeSahara:
		return desPalette{
			desertSand:       desMatDef{Color: desHexColor("#d8b375"), Roughness: 0.92, Metallic: 0.0},
			sandstone:        desMatDef{Color: desHexColor("#b88754"), Roughness: 0.88, Metallic: 0.0},
			sandstoneDark:    desMatDef{Color: desHexColor("#8a5d36"), Roughness: 0.90, Metallic: 0.0},
			oasisWater:       desMatDef{Color: desHexColor("#22a8b2"), Roughness: 0.08, Metallic: 0.05},
			palmBark:         desMatDef{Color: desHexColor("#6b4c32"), Roughness: 0.88, Metallic: 0.0},
			palmFrond:        desMatDef{Color: desHexColor("#487a34"), Roughness: 0.72, Metallic: 0.0},
			tentClothPrimary: desMatDef{Color: desHexColor("#9e2e24"), Roughness: 0.86, Metallic: 0.0},
			tentClothStripe:  desMatDef{Color: desHexColor("#ebe0c8"), Roughness: 0.86, Metallic: 0.0},
			timberPole:       desMatDef{Color: desHexColor("#7a5838"), Roughness: 0.84, Metallic: 0.0},
			terracotta:       desMatDef{Color: desHexColor("#ba5d38"), Roughness: 0.74, Metallic: 0.0},
			brassMetal:       desMatDef{Color: desHexColor("#d4a442"), Roughness: 0.30, Metallic: 0.88},
			sunGlow:          desMatDef{Color: desHexColor("#ffbe42"), Roughness: 0.20, Metallic: 0.0, Emissive: desEmissive("#ffae28", 2.8)},
		}, true
	case DesertBiomeRedRock:
		return desPalette{
			desertSand:       desMatDef{Color: desHexColor("#c46842"), Roughness: 0.92, Metallic: 0.0},
			sandstone:        desMatDef{Color: desHexColor("#a64830"), Roughness: 0.88, Metallic: 0.0},
			sandstoneDark:    desMatDef{Color: desHexColor("#6e2c1e"), Roughness: 0.90, Metallic: 0.0},
			oasisWater:       desMatDef{Color: desHexColor("#24949a"), Roughness: 0.09, Metallic: 0.05},
			palmBark:         desMatDef{Color: desHexColor("#5e3e2a"), Roughness: 0.88, Metallic: 0.0},
			palmFrond:        desMatDef{Color: desHexColor("#536e38"), Roughness: 0.74, Metallic: 0.0},
			tentClothPrimary: desMatDef{Color: desHexColor("#2d4a6e"), Roughness: 0.86, Metallic: 0.0},
			tentClothStripe:  desMatDef{Color: desHexColor("#e6c48a"), Roughness: 0.86, Metallic: 0.0},
			timberPole:       desMatDef{Color: desHexColor("#6c4830"), Roughness: 0.84, Metallic: 0.0},
			terracotta:       desMatDef{Color: desHexColor("#c4522e"), Roughness: 0.74, Metallic: 0.0},
			brassMetal:       desMatDef{Color: desHexColor("#c9943c"), Roughness: 0.32, Metallic: 0.86},
			sunGlow:          desMatDef{Color: desHexColor("#ff8e30"), Roughness: 0.22, Metallic: 0.0, Emissive: desEmissive("#ff7a1c", 2.8)},
		}, true
	case DesertBiomeDunesGold:
		return desPalette{
			desertSand:       desMatDef{Color: desHexColor("#e4be5c"), Roughness: 0.90, Metallic: 0.0},
			sandstone:        desMatDef{Color: desHexColor("#c89642"), Roughness: 0.86, Metallic: 0.0},
			sandstoneDark:    desMatDef{Color: desHexColor("#8f6428"), Roughness: 0.88, Metallic: 0.0},
			oasisWater:       desMatDef{Color: desHexColor("#2ec2b8"), Roughness: 0.07, Metallic: 0.05},
			palmBark:         desMatDef{Color: desHexColor("#755234"), Roughness: 0.86, Metallic: 0.0},
			palmFrond:        desMatDef{Color: desHexColor("#3f8236"), Roughness: 0.70, Metallic: 0.0},
			tentClothPrimary: desMatDef{Color: desHexColor("#82243a"), Roughness: 0.86, Metallic: 0.0},
			tentClothStripe:  desMatDef{Color: desHexColor("#f2e2b2"), Roughness: 0.85, Metallic: 0.0},
			timberPole:       desMatDef{Color: desHexColor("#84603c"), Roughness: 0.82, Metallic: 0.0},
			terracotta:       desMatDef{Color: desHexColor("#c8683a"), Roughness: 0.72, Metallic: 0.0},
			brassMetal:       desMatDef{Color: desHexColor("#e2b64c"), Roughness: 0.26, Metallic: 0.90},
			sunGlow:          desMatDef{Color: desHexColor("#ffd458"), Roughness: 0.18, Metallic: 0.0, Emissive: desEmissive("#ffc636", 3.0)},
		}, true
	case DesertBiomeMoonlit:
		return desPalette{
			desertSand:       desMatDef{Color: desHexColor("#7a869c"), Roughness: 0.92, Metallic: 0.0},
			sandstone:        desMatDef{Color: desHexColor("#58647a"), Roughness: 0.88, Metallic: 0.0},
			sandstoneDark:    desMatDef{Color: desHexColor("#384254"), Roughness: 0.90, Metallic: 0.0},
			oasisWater:       desMatDef{Color: desHexColor("#246c88"), Roughness: 0.08, Metallic: 0.06},
			palmBark:         desMatDef{Color: desHexColor("#444854"), Roughness: 0.88, Metallic: 0.0},
			palmFrond:        desMatDef{Color: desHexColor("#2b5446"), Roughness: 0.74, Metallic: 0.0},
			tentClothPrimary: desMatDef{Color: desHexColor("#2b355e"), Roughness: 0.86, Metallic: 0.0},
			tentClothStripe:  desMatDef{Color: desHexColor("#c4cedc"), Roughness: 0.86, Metallic: 0.0},
			timberPole:       desMatDef{Color: desHexColor("#4e525c"), Roughness: 0.84, Metallic: 0.0},
			terracotta:       desMatDef{Color: desHexColor("#7a5652"), Roughness: 0.76, Metallic: 0.0},
			brassMetal:       desMatDef{Color: desHexColor("#b8a878"), Roughness: 0.30, Metallic: 0.86},
			sunGlow:          desMatDef{Color: desHexColor("#88d8ff"), Roughness: 0.18, Metallic: 0.0, Emissive: desEmissive("#5cc4ff", 2.8)},
		}, true
	default:
		return desPalette{}, false
	}
}

func desIsPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func desResolveSpec(spec DesertSpec) (desResolvedSpec, error) {
	assetType := strings.ToLower(strings.TrimSpace(spec.Type))
	if assetType == "" {
		assetType = DefaultDesertType
	}
	validType := false
	for _, t := range DesertTypes() {
		if assetType == t {
			validType = true
			break
		}
	}
	if !validType {
		return desResolvedSpec{}, fmt.Errorf("scene: unsupported desert type %q (want one of: %s)", spec.Type, strings.Join(DesertTypes(), ", "))
	}

	biome := strings.ToLower(strings.TrimSpace(spec.Biome))
	if biome == "" {
		biome = DefaultDesertBiome
	}
	palette, ok := desResolvePalette(biome)
	if !ok {
		return desResolvedSpec{}, fmt.Errorf("scene: unsupported desert biome %q (want one of: %s)", spec.Biome, strings.Join(DesertBiomes(), ", "))
	}

	defW, defD, defH := desDefaultDims(assetType)
	w := spec.Width
	if w == 0 {
		w = defW
	} else if !desIsPositiveFinite(w) {
		return desResolvedSpec{}, fmt.Errorf("scene: desert width must be positive, got %v", spec.Width)
	}
	d := spec.Depth
	if d == 0 {
		d = defD
	} else if !desIsPositiveFinite(d) {
		return desResolvedSpec{}, fmt.Errorf("scene: desert depth must be positive, got %v", spec.Depth)
	}
	h := spec.Height
	if h == 0 {
		h = defH
	} else if !desIsPositiveFinite(h) {
		return desResolvedSpec{}, fmt.Errorf("scene: desert height must be positive, got %v", spec.Height)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultDesertSeed
	}

	return desResolvedSpec{
		assetType: assetType,
		biome:     biome,
		width:     w,
		depth:     d,
		height:    h,
		seed:      seed,
		palette:   palette,
	}, nil
}

// desRNG is a deterministic xorshift64* PRNG for desert prop variation.
type desRNG struct {
	state uint64
}

func desNewRNG(seed int64) *desRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xfeedfacecafebeef
	}
	return &desRNG{state: s}
}

func (r *desRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *desRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *desRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

// desMeshBuilder accumulates indexed triangle geometry with clean world-scale UVs and unit normals.
type desMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func desNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func desCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func desSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func desAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func desScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func desTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *desMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *desMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := desNormalize3(n)
	i0 := b.AddVertex(p0, nn, desTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, desTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, desTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *desMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := desNormalize3(n)
	i0 := b.AddVertex(p0, nn, desTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, desTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, desTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, desTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

func (b *desMeshBuilder) addQuadAuto(p0, p1, p2, p3 [3]float64) {
	n := desCross3(desSub3(p1, p0), desSub3(p2, p0))
	b.AddQuad(p0, p1, p2, p3, n)
}

func (b *desMeshBuilder) AddDoubleQuad(p0, p1, p2, p3 [3]float64) {
	n := desNormalize3(desCross3(desSub3(p1, p0), desSub3(p2, p0)))
	b.AddQuad(p0, p1, p2, p3, n)
	b.AddQuad(p3, p2, p1, p0, desScale3(n, -1))
}

func (b *desMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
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

func (b *desMeshBuilder) AddRotatedBoxY(cx, cz, sx, sz, y0, y1, yawRad float64) {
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

func (b *desMeshBuilder) AddTaperedBox(cx, cz, y0, y1, sx0, sz0, sx1, sz1 float64) {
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

	if sx1 > 1e-7 && sz1 > 1e-7 {
		b.AddQuad(t01, t11, t10, t00, [3]float64{0, 1, 0})
	}
	if sx0 > 1e-7 && sz0 > 1e-7 {
		b.AddQuad(b00, b10, b11, b01, [3]float64{0, -1, 0})
	}
	b.addQuadAuto(b01, b11, t11, t01)
	b.addQuadAuto(b10, b00, t00, t10)
	b.addQuadAuto(b11, b10, t10, t11)
	b.addQuadAuto(b00, b01, t01, t00)
}

func (b *desMeshBuilder) AddCylinderY(cx, cz, y0, y1, r0, r1 float64, segs int) {
	if y1 <= y0+1e-7 || segs < 3 || (r0 <= 1e-7 && r1 <= 1e-7) {
		return
	}
	dy := y1 - y0
	dr := r0 - r1
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
		p10 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
		p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
		p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}

		n0 := desNormalize3([3]float64{c0 * dy, dr, s0 * dy})
		n1 := desNormalize3([3]float64{c1 * dy, dr, s1 * dy})
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		v0 := float32(y0)
		v1 := float32(y1)

		if r1 <= 1e-6 {
			i0 := b.AddVertex(p00, n0, math3d.Vec2{X: u0, Y: v0})
			i1 := b.AddVertex(p10, n1, math3d.Vec2{X: u1, Y: v0})
			i2 := b.AddVertex([3]float64{cx, y1, cz}, desNormalize3(desAdd3(n0, n1)), math3d.Vec2{X: 0.5 * (u0 + u1), Y: v1})
			b.Idx = append(b.Idx, i0, i2, i1)
		} else if r0 <= 1e-6 {
			i0 := b.AddVertex([3]float64{cx, y0, cz}, desNormalize3(desAdd3(n0, n1)), math3d.Vec2{X: 0.5 * (u0 + u1), Y: v0})
			i1 := b.AddVertex(p11, n1, math3d.Vec2{X: u1, Y: v1})
			i2 := b.AddVertex(p01, n0, math3d.Vec2{X: u0, Y: v1})
			b.Idx = append(b.Idx, i0, i2, i1)
		} else {
			i0 := b.AddVertex(p00, n0, math3d.Vec2{X: u0, Y: v0})
			i1 := b.AddVertex(p10, n1, math3d.Vec2{X: u1, Y: v0})
			i2 := b.AddVertex(p11, n1, math3d.Vec2{X: u1, Y: v1})
			i3 := b.AddVertex(p01, n0, math3d.Vec2{X: u0, Y: v1})
			b.Idx = append(b.Idx, i0, i2, i1, i0, i3, i2)
		}
	}
	if r1 > 1e-6 {
		topCenter := [3]float64{cx, y1, cz}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + r1*math.Cos(a0), y1, cz + r1*math.Sin(a0)}
			p1 := [3]float64{cx + r1*math.Cos(a1), y1, cz + r1*math.Sin(a1)}
			b.AddTri(topCenter, p1, p0, [3]float64{0, 1, 0})
		}
	}
	if r0 > 1e-6 {
		botCenter := [3]float64{cx, y0, cz}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + r0*math.Cos(a0), y0, cz + r0*math.Sin(a0)}
			p1 := [3]float64{cx + r0*math.Cos(a1), y0, cz + r0*math.Sin(a1)}
			b.AddTri(botCenter, p0, p1, [3]float64{0, -1, 0})
		}
	}
}

func (b *desMeshBuilder) addSegmentTube(p0, p1 [3]float64, r0, r1 float64, segs int, capEnds bool) {
	dir := desSub3(p1, p0)
	length := math.Sqrt(dir[0]*dir[0] + dir[1]*dir[1] + dir[2]*dir[2])
	if length < 1e-6 || segs < 3 || (r0 <= 1e-7 && r1 <= 1e-7) {
		return
	}
	axis := desScale3(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(axis[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := desNormalize3(desCross3(ref, axis))
	vAxis := desNormalize3(desCross3(axis, uAxis))

	ringPt := func(center [3]float64, r, a float64) ([3]float64, [3]float64) {
		ca, sa := math.Cos(a), math.Sin(a)
		n := desAdd3(desScale3(uAxis, ca), desScale3(vAxis, sa))
		return desAdd3(center, desScale3(n, r)), n
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		q00, n0 := ringPt(p0, r0, a0)
		q10, n1 := ringPt(p0, r0, a1)
		q11, _ := ringPt(p1, r1, a1)
		q01, _ := ringPt(p1, r1, a0)

		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		i0 := b.AddVertex(q00, n0, math3d.Vec2{X: u0, Y: 0})
		i1 := b.AddVertex(q10, n1, math3d.Vec2{X: u1, Y: 0})
		i2 := b.AddVertex(q11, n1, math3d.Vec2{X: u1, Y: float32(length)})
		i3 := b.AddVertex(q01, n0, math3d.Vec2{X: u0, Y: float32(length)})
		b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)

		if capEnds && r0 > 1e-6 {
			b.AddTri(p0, q10, q00, desScale3(axis, -1))
		}
		if capEnds && r1 > 1e-6 {
			b.AddTri(p1, q01, q11, axis)
		}
	}
}

func (b *desMeshBuilder) AddBeam(p0, p1, upHint [3]float64, w, h float64) {
	dir := desSub3(p1, p0)
	length := math.Sqrt(dir[0]*dir[0] + dir[1]*dir[1] + dir[2]*dir[2])
	if length < 1e-6 || w <= 1e-6 || h <= 1e-6 {
		return
	}
	fwd := desScale3(dir, 1.0/length)
	right := desCross3(fwd, upHint)
	if math.Sqrt(right[0]*right[0]+right[1]*right[1]+right[2]*right[2]) < 1e-5 {
		right = desCross3(fwd, [3]float64{1, 0, 0})
	}
	right = desNormalize3(right)
	up := desNormalize3(desCross3(right, fwd))

	hw, hh := w*0.5, h*0.5
	pt := func(base [3]float64, r, u float64) [3]float64 {
		return desAdd3(desAdd3(base, desScale3(right, r)), desScale3(up, u))
	}
	a0, a1, a2, a3 := pt(p0, -hw, -hh), pt(p0, hw, -hh), pt(p0, hw, hh), pt(p0, -hw, hh)
	b0, b1, b2, b3 := pt(p1, -hw, -hh), pt(p1, hw, -hh), pt(p1, hw, hh), pt(p1, -hw, hh)

	b.AddQuad(a3, a2, b2, b3, up)
	b.AddQuad(b0, b1, a1, a0, desScale3(up, -1))
	b.AddQuad(a1, b1, b2, a2, right)
	b.AddQuad(b0, a0, a3, b3, desScale3(right, -1))
	b.AddQuad(a0, a1, a2, a3, desScale3(fwd, -1))
	b.AddQuad(b1, b0, b3, b2, fwd)
}

func (b *desMeshBuilder) AddEllipsoid(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 || rings < 3 || segs < 4 {
		return
	}
	for r := range rings {
		phi0 := -0.5*math.Pi + math.Pi*float64(r)/float64(rings)
		phi1 := -0.5*math.Pi + math.Pi*float64(r+1)/float64(rings)
		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)
		for s := range segs {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			ct0, st0 := math.Cos(t0), math.Sin(t0)
			ct1, st1 := math.Cos(t1), math.Sin(t1)

			pt := func(cp, sp, ct, st float64) ([3]float64, [3]float64) {
				p := [3]float64{cx + rx*cp*ct, cy + ry*sp, cz + rz*cp*st}
				n := desNormalize3([3]float64{(cp * ct) / rx, sp / ry, (cp * st) / rz})
				return p, n
			}
			p00, n00 := pt(cp0, sp0, ct0, st0)
			p10, n10 := pt(cp0, sp0, ct1, st1)
			p11, n11 := pt(cp1, sp1, ct1, st1)
			p01, n01 := pt(cp1, sp1, ct0, st0)

			u0 := float32(s) / float32(segs)
			u1 := float32(s+1) / float32(segs)
			v0 := float32(r) / float32(rings)
			v1 := float32(r+1) / float32(rings)

			i0 := b.AddVertex(p00, n00, math3d.Vec2{X: u0, Y: v0})
			i1 := b.AddVertex(p10, n10, math3d.Vec2{X: u1, Y: v0})
			i2 := b.AddVertex(p11, n11, math3d.Vec2{X: u1, Y: v1})
			i3 := b.AddVertex(p01, n01, math3d.Vec2{X: u0, Y: v1})
			if r > 0 {
				b.Idx = append(b.Idx, i0, i2, i1)
			}
			if r < rings-1 {
				b.Idx = append(b.Idx, i0, i3, i2)
			}
		}
	}
}

func (b *desMeshBuilder) AddLathe(cx, yBase, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 4 {
		return
	}
	for k := 0; k < len(profile)-1; k++ {
		r0, y0 := profile[k][0], yBase+profile[k][1]
		r1, y1 := profile[k+1][0], yBase+profile[k+1][1]
		dy := y1 - y0
		dr := r0 - r1
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p00 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
			p10 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
			p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
			p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}

			n0 := desNormalize3([3]float64{c0 * dy, dr, s0 * dy})
			n1 := desNormalize3([3]float64{c1 * dy, dr, s1 * dy})
			u0 := float32(i) / float32(segs)
			u1 := float32(i+1) / float32(segs)

			if r0 <= 1e-5 && r1 <= 1e-5 {
				continue
			}
			if r0 <= 1e-5 {
				i0 := b.AddVertex([3]float64{cx, y0, cz}, [3]float64{0, -1, 0}, math3d.Vec2{X: 0.5 * (u0 + u1), Y: float32(y0)})
				i1 := b.AddVertex(p11, n1, math3d.Vec2{X: u1, Y: float32(y1)})
				i2 := b.AddVertex(p01, n0, math3d.Vec2{X: u0, Y: float32(y1)})
				b.Idx = append(b.Idx, i0, i2, i1)
			} else if r1 <= 1e-5 {
				i0 := b.AddVertex(p00, n0, math3d.Vec2{X: u0, Y: float32(y0)})
				i1 := b.AddVertex(p10, n1, math3d.Vec2{X: u1, Y: float32(y0)})
				i2 := b.AddVertex([3]float64{cx, y1, cz}, [3]float64{0, 1, 0}, math3d.Vec2{X: 0.5 * (u0 + u1), Y: float32(y1)})
				b.Idx = append(b.Idx, i0, i2, i1)
			} else {
				i0 := b.AddVertex(p00, n0, math3d.Vec2{X: u0, Y: float32(y0)})
				i1 := b.AddVertex(p10, n1, math3d.Vec2{X: u1, Y: float32(y0)})
				i2 := b.AddVertex(p11, n1, math3d.Vec2{X: u1, Y: float32(y1)})
				i3 := b.AddVertex(p01, n0, math3d.Vec2{X: u0, Y: float32(y1)})
				b.Idx = append(b.Idx, i0, i2, i1, i0, i3, i2)
			}
		}
	}
}

type desBuilders struct {
	desertSand       desMeshBuilder
	sandstone        desMeshBuilder
	sandstoneDark    desMeshBuilder
	oasisWater       desMeshBuilder
	palmBark         desMeshBuilder
	palmFrond        desMeshBuilder
	tentClothPrimary desMeshBuilder
	tentClothStripe  desMeshBuilder
	timberPole       desMeshBuilder
	terracotta       desMeshBuilder
	brassMetal       desMeshBuilder
	sunGlow          desMeshBuilder
}

func desMergeInto(dst, src *desBuilders, ox, oy, oz float64) {
	merge := func(d, s *desMeshBuilder) {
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
	merge(&dst.desertSand, &src.desertSand)
	merge(&dst.sandstone, &src.sandstone)
	merge(&dst.sandstoneDark, &src.sandstoneDark)
	merge(&dst.oasisWater, &src.oasisWater)
	merge(&dst.palmBark, &src.palmBark)
	merge(&dst.palmFrond, &src.palmFrond)
	merge(&dst.tentClothPrimary, &src.tentClothPrimary)
	merge(&dst.tentClothStripe, &src.tentClothStripe)
	merge(&dst.timberPole, &src.timberPole)
	merge(&dst.terracotta, &src.terracotta)
	merge(&dst.brassMetal, &src.brassMetal)
	merge(&dst.sunGlow, &src.sunGlow)
}

// BuildDesert generates a deterministic, ground-aligned (Y=0) procedural desert oasis,
// nomad tent, sandstone arch, or caravan prop asset with distinct PBR materials,
// clean UVs, unit normals, and glTF tangents.
func BuildDesert(spec DesertSpec) (*sceneclothedit1.Scene, DesertStats, error) {
	norm, err := desResolveSpec(spec)
	if err != nil {
		return nil, DesertStats{}, err
	}

	rng := desNewRNG(norm.seed)
	var db desBuilders

	switch norm.assetType {
	case DesertTypeOasisPool:
		desBuildOasisPool(&db, norm.width, norm.depth, norm.height, rng)
	case DesertTypeNomadTent:
		desBuildNomadTent(&db, norm.width, norm.depth, norm.height, rng)
	case DesertTypeSandstoneArch:
		desBuildSandstoneArch(&db, norm.width, norm.depth, norm.height, rng)
	case DesertTypeDatePalm:
		desBuildDatePalm(&db, norm.width, norm.depth, norm.height, rng)
	case DesertTypeDesertObelisk:
		desBuildDesertObelisk(&db, norm.width, norm.depth, norm.height, rng)
	case DesertTypeCaravanCamp:
		desBuildCaravanCamp(&db, norm.width, norm.depth, norm.height, rng)
	case DesertTypeCactusCluster:
		desBuildCactusCluster(&db, norm.width, norm.depth, norm.height, rng)
	case DesertTypeDesertDiorama:
		desBuildDesertDiorama(&db, norm.width, norm.depth, norm.height, rng)
	}

	type desSlot struct {
		name    string
		builder *desMeshBuilder
		mat     desMatDef
	}
	pal := norm.palette
	slots := []desSlot{
		{name: "desert_sand", builder: &db.desertSand, mat: pal.desertSand},
		{name: "sandstone", builder: &db.sandstone, mat: pal.sandstone},
		{name: "sandstone_dark", builder: &db.sandstoneDark, mat: pal.sandstoneDark},
		{name: "oasis_water", builder: &db.oasisWater, mat: pal.oasisWater},
		{name: "palm_bark", builder: &db.palmBark, mat: pal.palmBark},
		{name: "palm_frond", builder: &db.palmFrond, mat: pal.palmFrond},
		{name: "tent_cloth_primary", builder: &db.tentClothPrimary, mat: pal.tentClothPrimary},
		{name: "tent_cloth_stripe", builder: &db.tentClothStripe, mat: pal.tentClothStripe},
		{name: "timber_pole", builder: &db.timberPole, mat: pal.timberPole},
		{name: "terracotta", builder: &db.terracotta, mat: pal.terracotta},
		{name: "brass_metal", builder: &db.brassMetal, mat: pal.brassMetal},
		{name: "sun_glow", builder: &db.sunGlow, mat: pal.sunGlow},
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
			return nil, DesertStats{}, fmt.Errorf("scene: desert %s %s tangents: %w", norm.assetType, sl.name, err)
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
		return nil, DesertStats{}, fmt.Errorf("scene: desert %q produced no geometry", norm.assetType)
	}

	nodeName := "desert_" + strings.ReplaceAll(norm.assetType, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, DesertStats{}, err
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
	stats := DesertStats{
		Type:        norm.assetType,
		Biome:       norm.biome,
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

// BuildDesertSceneDoc constructs and validates a companion NSGo Game v4 .scene.yaml
// showcasing the generated desert asset with bright sun-baked desert lighting and hero framing.
func BuildDesertSceneDoc(stats DesertStats, modelPath string) (*sceneformat.SceneDoc, []byte, error) {
	if strings.TrimSpace(modelPath) == "" {
		return nil, nil, fmt.Errorf("scene: desert scene model path cannot be empty")
	}
	cx := 0.5 * (stats.Bounds.Min[0] + stats.Bounds.Max[0])
	cy := 0.5 * (stats.Bounds.Min[1] + stats.Bounds.Max[1])
	cz := 0.5 * (stats.Bounds.Min[2] + stats.Bounds.Max[2])

	dx := stats.Bounds.Max[0] - stats.Bounds.Min[0]
	dy := stats.Bounds.Max[1] - stats.Bounds.Min[1]
	dz := stats.Bounds.Max[2] - stats.Bounds.Min[2]
	radius := 0.5 * math.Sqrt(dx*dx+dy*dy+dz*dz)
	if radius < 0.75 {
		radius = 0.75
	}

	camDist := radius * 2.65
	camX := cx + camDist*0.64
	camY := cy + radius*0.44
	camZ := cz + camDist*0.78
	camPitch, camYaw := LookAtEuler(camX, camY, camZ, cx, cy, cz)

	ovX := cx - camDist*0.70
	ovY := cy + radius*1.30
	ovZ := cz + camDist*0.64
	ovPitch, ovYaw := LookAtEuler(ovX, ovY, ovZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(math.Max(200, camDist*16))

	zenith, horizon, ground := "#2b74c4", "#f8d89e", "#c89b5e"
	ambientColor, sunColor, fillColor, rimColor := "#f0d4a4", "#fff2cf", "#b4d6f8", "#e8a862"
	sunInt := float32(3.6)
	skyFillInt := float32(0.95)
	bounceRimInt := float32(0.85)
	ambInt := float32(0.42)
	iblInt := float32(0.70)
	expVal := float32(1.0)

	switch stats.Biome {
	case DesertBiomeRedRock:
		zenith, horizon, ground = "#2d6cb5", "#f2b884", "#a85436"
		ambientColor, sunColor, rimColor = "#eac098", "#ffe4be", "#dc7c4a"
	case DesertBiomeDunesGold:
		zenith, horizon, ground = "#246ec8", "#fae09c", "#d8ab50"
		ambientColor, sunColor, rimColor = "#f5dc9e", "#fff5d2", "#f0b858"
	case DesertBiomeMoonlit:
		zenith, horizon, ground = "#0c1428", "#243454", "#323c4e"
		ambientColor, sunColor, fillColor, rimColor = "#4e6288", "#b8d6ff", "#4c6ca0", "#6888b8"
		sunInt = float32(1.85)
		skyFillInt = float32(0.65)
		bounceRimInt = float32(0.55)
		ambInt = float32(0.30)
		iblInt = float32(0.50)
	}

	sunPos := [3]float64{cx + radius*3.2, cy + radius*3.6, cz + radius*2.2}
	sunPitch, sunYaw := LookAtEuler(sunPos[0], sunPos[1], sunPos[2], cx, cy, cz)

	fillPos := [3]float64{cx - radius*2.8, cy + radius*2.4, cz + radius*2.0}
	fillPitch, fillYaw := LookAtEuler(fillPos[0], fillPos[1], fillPos[2], cx, cy, cz)

	rimPos := [3]float64{cx - radius*2.2, cy + radius*1.6, cz - radius*3.2}
	rimPitch, rimYaw := LookAtEuler(rimPos[0], rimPos[1], rimPos[2], cx, cy, cz)

	assetID := "desert_" + strings.ReplaceAll(stats.Type, "-", "_")
	title := "Desert " + strings.ToUpper(stats.Type[:1]) + stats.Type[1:]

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
			AmbientColor:     ambientColor,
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
						Name: "Desert Hero Camera",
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
						Name: "Desert Overview Camera",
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
						ID:   "desert_sun",
						Name: "Desert Sun",
						X:    RoundF32Signed(sunPos[0]),
						Y:    RoundF32Signed(sunPos[1]),
						PosZ: RoundF32Signed(sunPos[2]),
						RotX: RoundF32Signed(sunPitch),
						RotY: RoundF32Signed(sunYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     sunColor,
							Intensity: &sunInt,
							Shadows:   true,
							Shadow: sceneformat.ShadowSettings{
								MaxDistance: float32(math.Ceil(radius * 12)),
								Softness:    1.3,
							},
						},
					},
					{
						ID:   "sky_fill",
						Name: "Desert Sky Fill",
						X:    RoundF32Signed(fillPos[0]),
						Y:    RoundF32Signed(fillPos[1]),
						PosZ: RoundF32Signed(fillPos[2]),
						RotX: RoundF32Signed(fillPitch),
						RotY: RoundF32Signed(fillYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     fillColor,
							Intensity: &skyFillInt,
						},
					},
					{
						ID:   "sand_bounce_rim",
						Name: "Warm Sand Bounce Rim",
						X:    RoundF32Signed(rimPos[0]),
						Y:    RoundF32Signed(rimPos[1]),
						PosZ: RoundF32Signed(rimPos[2]),
						RotX: RoundF32Signed(rimPitch),
						RotY: RoundF32Signed(rimYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     rimColor,
							Intensity: &bounceRimInt,
						},
					},
					{
						ID:     assetID,
						Name:   title,
						Groups: []string{"desert", stats.Type, stats.Biome},
						Model:  modelPath,
					},
				},
			},
		},
	}

	if err := sceneformat.Validate(doc); err != nil {
		return nil, nil, fmt.Errorf("scene: desert scene validation failed: %w", err)
	}
	yamlBytes, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, nil, fmt.Errorf("scene: encode desert scene: %w", err)
	}
	return doc, yamlBytes, nil
}

// ============================================================================
// Reusable desert prop & organic sub-builders
// ============================================================================

// desAddBoulder builds a wind-faceted sandstone boulder resting at yBase.
func desAddBoulder(b *desMeshBuilder, cx, yBase, cz, rx, ry, rz float64, rng *desRNG) {
	rings := 4
	segs := 7
	yaw := rng.RangeF(0, 2*math.Pi)
	cy, sy := math.Cos(yaw), math.Sin(yaw)

	grid := make([][][3]float64, rings+1)
	for r := 0; r <= rings; r++ {
		grid[r] = make([][3]float64, segs)
		phi := -0.5*math.Pi + math.Pi*float64(r)/float64(rings)
		cp, sp := math.Cos(phi), math.Sin(phi)
		for s := 0; s < segs; s++ {
			th := 2.0 * math.Pi * float64(s) / float64(segs)
			// Deterministic faceted angular jitter.
			jitter := 0.86 + 0.24*math.Sin(th*2.0+float64(r)*1.3+yaw) + 0.10*math.Cos(th*3.0-yaw*1.7)
			lx := rx * cp * math.Cos(th) * jitter
			lz := rz * cp * math.Sin(th) * jitter
			ly := ry * (0.5 + 0.5*sp)
			if r == 0 {
				ly = 0
			}
			// Slightly flatten top ledge like weathered desert rock.
			if sp > 0.65 {
				ly = ry * (0.82 + 0.14*(sp-0.65)/0.35)
			}
			wx := cx + lx*cy - lz*sy
			wz := cz + lx*sy + lz*cy
			grid[r][s] = [3]float64{wx, yBase + ly, wz}
		}
	}

	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			p00 := grid[r][s]
			p10 := grid[r][sn]
			p11 := grid[r+1][sn]
			p01 := grid[r+1][s]
			if r == 0 {
				n := desCross3(desSub3(p11, p00), desSub3(p01, p00))
				b.AddTri(p00, p11, p01, n)
			} else if r == rings-1 {
				n := desCross3(desSub3(p10, p00), desSub3(p01, p00))
				b.AddTri(p00, p10, p01, n)
			} else {
				n := desCross3(desSub3(p11, p00), desSub3(p01, p00))
				b.AddQuad(p00, p01, p11, p10, n)
			}
		}
	}
}

// desAddPalmTree builds a curved ringed date-palm tree with fruit clusters and arched frond crown.
func desAddPalmTree(db *desBuilders, baseX, baseY, baseZ, height, leanDist, leanYaw float64, rng *desRNG) {
	trunkSegs := 10
	baseR := max(0.14, height*0.038)
	topR := max(0.08, baseR*0.56)
	cl, sl := math.Cos(leanYaw), math.Sin(leanYaw)

	// Compute curved spine points along quadratic arc.
	spine := make([][3]float64, trunkSegs+1)
	for i := 0; i <= trunkSegs; i++ {
		t := float64(i) / float64(trunkSegs)
		// S-curve lean: leans out then curves gently upward near crown.
		curve := leanDist * (1.35*t - 0.35*t*t)
		y := baseY + height*0.84*t
		spine[i] = [3]float64{
			baseX + cl*curve,
			y,
			baseZ + sl*curve,
		}
	}

	// Build segmented ringed bark trunk.
	for i := 0; i < trunkSegs; i++ {
		t0 := float64(i) / float64(trunkSegs)
		t1 := float64(i+1) / float64(trunkSegs)
		r0 := baseR*(1.0-t0) + topR*t0
		r1 := baseR*(1.0-t1) + topR*t1
		// Flare bottom collar for each bark ring.
		db.palmBark.addSegmentTube(spine[i], spine[i+1], r0*1.12, r1*0.95, 8, i == 0 || i == trunkSegs-1)
	}

	crown := spine[trunkSegs]
	// Crown shaft bulb.
	db.palmBark.AddEllipsoid(crown[0], crown[1]+0.08, crown[2], topR*1.45, topR*1.65, topR*1.45, 5, 8)

	// Hanging date fruit clusters beneath the frond crown.
	dateClusters := 4
	for c := range dateClusters {
		ang := leanYaw + 2.0*math.Pi*float64(c)/float64(dateClusters) + rng.RangeF(-0.2, 0.2)
		ca, sa := math.Cos(ang), math.Sin(ang)
		stemStart := [3]float64{crown[0] + ca*topR*0.8, crown[1] + 0.02, crown[2] + sa*topR*0.8}
		stemEnd := [3]float64{crown[0] + ca*(topR*2.1), crown[1] - height*0.075, crown[2] + sa*(topR*2.1)}
		db.palmBark.addSegmentTube(stemStart, stemEnd, 0.022, 0.014, 5, true)
		// Cluster of dates.
		for d := range 3 {
			dy := -0.05 * float64(d)
			dr := 0.07 - 0.012*float64(d)
			db.terracotta.AddEllipsoid(stemEnd[0]+ca*0.03*float64(d), stemEnd[1]+dy, stemEnd[2]+sa*0.03*float64(d), dr, dr*1.15, dr, 4, 6)
		}
	}

	// Radiating arched palm fronds (2 tiers: lower drooping + upper arching).
	frondLen := max(1.15, height*0.36)
	tiers := []struct {
		count   int
		rise    float64
		droop   float64
		lenMult float64
		offset  float64
	}{
		{count: 7, rise: 0.42, droop: 0.82, lenMult: 1.0, offset: 0.0},
		{count: 5, rise: 0.85, droop: 0.40, lenMult: 0.82, offset: math.Pi / 7.0},
	}

	for _, tier := range tiers {
		for f := range tier.count {
			ang := tier.offset + 2.0*math.Pi*float64(f)/float64(tier.count) + rng.RangeF(-0.14, 0.14)
			ca, sa := math.Cos(ang), math.Sin(ang)
			// Perpendicular horizontal vector for leaflet spread.
			px, pz := -sa, ca
			fLen := frondLen * tier.lenMult * rng.RangeF(0.90, 1.10)

			steps := 6
			var prevCenter [3]float64
			var prevLeft, prevRight [3]float64
			for s := 0; s <= steps; s++ {
				u := float64(s) / float64(steps)
				horiz := fLen * u
				// Arch upward then droop gracefully at tip.
				elev := fLen * (tier.rise*u*(1.0-0.55*u) - tier.droop*u*u*u)
				center := [3]float64{
					crown[0] + ca*horiz,
					crown[1] + 0.12 + elev,
					crown[2] + sa*horiz,
				}
				// Leaf blade half-width peaks near mid-frond and tapers to point at tip.
				leafW := fLen * 0.19 * math.Sin(math.Pi*math.Pow(u, 0.72))
				leafDrop := leafW * 0.34
				leftPt := [3]float64{center[0] + px*leafW, center[1] - leafDrop, center[2] + pz*leafW}
				rightPt := [3]float64{center[0] - px*leafW, center[1] - leafDrop, center[2] - pz*leafW}

				if s > 0 {
					// Central rib & V-shaped double-sided frond leaflets.
					db.palmFrond.AddDoubleQuad(prevCenter, center, leftPt, prevLeft)
					db.palmFrond.AddDoubleQuad(prevCenter, prevRight, rightPt, center)
					if s <= 4 {
						db.palmBark.addSegmentTube(prevCenter, center, 0.028*(1.0-0.5*u), 0.022*(1.0-0.5*u), 4, false)
					}
				}
				prevCenter = center
				prevLeft = leftPt
				prevRight = rightPt
			}
		}
	}
}

// desAddReedClump places a small cluster of slender lakeside reeds.
func desAddReedClump(db *desBuilders, cx, yBase, cz, h float64, rng *desRNG) {
	blades := 5
	for i := range blades {
		ang := 2.0*math.Pi*float64(i)/float64(blades) + rng.RangeF(-0.3, 0.3)
		lean := h * rng.RangeF(0.14, 0.28)
		bh := h * rng.RangeF(0.75, 1.15)
		ox := cx + rng.RangeF(-0.08, 0.08)
		oz := cz + rng.RangeF(-0.08, 0.08)
		p0 := [3]float64{ox, yBase, oz}
		pMid := [3]float64{ox + math.Cos(ang)*lean*0.45, yBase + bh*0.55, oz + math.Sin(ang)*lean*0.45}
		pTip := [3]float64{ox + math.Cos(ang)*lean, yBase + bh, oz + math.Sin(ang)*lean}
		db.palmFrond.addSegmentTube(p0, pMid, 0.024, 0.016, 4, false)
		db.palmFrond.addSegmentTube(pMid, pTip, 0.016, 0.005, 4, true)
	}
}

// desAddAmphora builds a lathed terracotta desert water amphora with twin handles.
func desAddAmphora(db *desBuilders, cx, yBase, cz, height float64, yaw float64) {
	rScale := height * 0.34
	profile := [][2]float64{
		{0.0, 0.0},
		{rScale * 0.42, 0.0},
		{rScale * 0.56, height * 0.14},
		{rScale * 0.96, height * 0.44},
		{rScale * 1.00, height * 0.60},
		{rScale * 0.62, height * 0.76},
		{rScale * 0.34, height * 0.84},
		{rScale * 0.36, height * 0.94},
		{rScale * 0.48, height * 1.00},
		{rScale * 0.28, height * 1.00},
		{rScale * 0.24, height * 0.86},
	}
	db.terracotta.AddLathe(cx, yBase, cz, profile, 12)

	// Twin curved handles.
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	for _, side := range []float64{-1, 1} {
		hTop := [3]float64{cx + side*cy*rScale*0.36, yBase + height*0.90, cz + side*sy*rScale*0.36}
		hMid := [3]float64{cx + side*cy*rScale*0.88, yBase + height*0.79, cz + side*sy*rScale*0.88}
		hBot := [3]float64{cx + side*cy*rScale*0.84, yBase + height*0.62, cz + side*sy*rScale*0.84}
		db.terracotta.addSegmentTube(hTop, hMid, height*0.036, height*0.036, 5, true)
		db.terracotta.addSegmentTube(hMid, hBot, height*0.036, height*0.036, 5, true)
	}
}

// desAddLantern builds a burnished brass desert lantern with a glowing emissive core.
func desAddLantern(db *desBuilders, cx, yBase, cz, height float64) {
	r := height * 0.28
	// Brass pedestal base & top dome.
	db.brassMetal.AddCylinderY(cx, cz, yBase, yBase+height*0.14, r*1.05, r*0.85, 8)
	db.brassMetal.AddCylinderY(cx, cz, yBase+height*0.68, yBase+height*0.86, r*1.05, r*0.32, 8)
	db.brassMetal.AddCylinderY(cx, cz, yBase+height*0.86, yBase+height*1.0, r*0.18, r*0.06, 6)

	// Glowing lantern glass core.
	db.sunGlow.AddCylinderY(cx, cz, yBase+height*0.14, yBase+height*0.68, r*0.68, r*0.74, 8)

	// 4 vertical brass cage ribs.
	for i := range 4 {
		a := math.Pi*0.25 + 0.5*math.Pi*float64(i)
		rx, rz := cx+math.Cos(a)*r*0.86, cz+math.Sin(a)*r*0.86
		db.brassMetal.AddCylinderY(rx, rz, yBase+height*0.12, yBase+height*0.70, r*0.09, r*0.09, 5)
	}
}

// desAddCarpetRoll adds a rolled woven spice carpet resting horizontally on yBase.
func desAddCarpetRoll(db *desBuilders, cx, yBase, cz, length, radius, yaw float64) {
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	hl := length * 0.5
	p0 := [3]float64{cx - cy*hl, yBase + radius, cz - sy*hl}
	p1 := [3]float64{cx + cy*hl, yBase + radius, cz + sy*hl}
	db.tentClothPrimary.addSegmentTube(p0, p1, radius, radius, 10, true)

	// Decorative stripe bands wrapped around the roll.
	for _, frac := range []float64{-0.32, 0.0, 0.32} {
		q0 := [3]float64{cx + cy*(frac*length-0.06), yBase + radius, cz + sy*(frac*length-0.06)}
		q1 := [3]float64{cx + cy*(frac*length+0.06), yBase + radius, cz + sy*(frac*length+0.06)}
		db.tentClothStripe.addSegmentTube(q0, q1, radius*1.05, radius*1.05, 10, false)
	}
}

// desAddCushion adds a plump woven floor cushion resting on yBase.
func desAddCushion(db *desBuilders, cx, yBase, cz, rx, ry, rz float64, stripe bool) {
	target := &db.tentClothPrimary
	if stripe {
		target = &db.tentClothStripe
	}
	target.AddEllipsoid(cx, yBase+ry, cz, rx, ry, rz, 5, 10)
}

// desAddCampfire builds a desert stone campfire ring with crossed logs and glowing embers.
func desAddCampfire(db *desBuilders, cx, yBase, cz, radius float64, rng *desRNG) {
	stones := 10
	for i := range stones {
		a := 2.0 * math.Pi * float64(i) / float64(stones)
		sx := cx + math.Cos(a)*radius
		sz := cz + math.Sin(a)*radius
		sr := radius * rng.RangeF(0.20, 0.28)
		target := &db.sandstone
		if i%2 == 1 {
			target = &db.sandstoneDark
		}
		desAddBoulder(target, sx, yBase, sz, sr, sr*0.68, sr*0.92, rng)
	}

	// Glowing ember bed.
	db.sunGlow.AddEllipsoid(cx, yBase+0.05, cz, radius*0.58, 0.11, radius*0.58, 4, 10)

	// Crossed firewood logs resting over the embers.
	for i := range 4 {
		a := math.Pi*float64(i)/4.0 + 0.2
		ca, sa := math.Cos(a), math.Sin(a)
		p0 := [3]float64{cx - ca*radius*0.72, yBase + 0.06, cz - sa*radius*0.72}
		p1 := [3]float64{cx + ca*radius*0.48, yBase + 0.28, cz + sa*radius*0.48}
		db.timberPole.addSegmentTube(p0, p1, 0.055, 0.042, 6, true)
	}
}

// desAddSaguaro builds a ribbed columnar saguaro cactus with curved upturned arms.
func desAddSaguaro(db *desBuilders, cx, yBase, cz, height, trunkR, yaw float64, arms int, rng *desRNG) {
	// Fluted ribbed column built via custom ribbed rings.
	ribs := 10
	segs := ribs * 2
	vSteps := 8
	ringPts := func(y, rBase float64) [][3]float64 {
		pts := make([][3]float64, segs)
		for i := range segs {
			a := yaw + 2.0*math.Pi*float64(i)/float64(segs)
			flute := 1.0
			if i%2 == 0 {
				flute = 1.12
			} else {
				flute = 0.88
			}
			r := rBase * flute
			pts[i] = [3]float64{cx + math.Cos(a)*r, y, cz + math.Sin(a)*r}
		}
		return pts
	}

	prev := ringPts(yBase, trunkR*0.92)
	for s := 1; s <= vSteps; s++ {
		t := float64(s) / float64(vSteps)
		y := yBase + height*0.92*t
		rScale := 0.92 + 0.14*math.Sin(math.Pi*t)
		cur := ringPts(y, trunkR*rScale)
		for i := range segs {
			in := (i + 1) % segs
			n := desCross3(desSub3(cur[i], prev[i]), desSub3(prev[in], prev[i]))
			db.palmFrond.AddQuad(prev[i], cur[i], cur[in], prev[in], n)
		}
		prev = cur
	}
	// Rounded crown dome at top.
	db.palmFrond.AddEllipsoid(cx, yBase+height*0.92, cz, trunkR*0.95, trunkR*0.95, trunkR*0.95, 5, 10)

	// Curved upturned saguaro arms.
	for aIdx := range arms {
		armAng := yaw + float64(aIdx)*2.2 + rng.RangeF(-0.25, 0.25)
		ca, sa := math.Cos(armAng), math.Sin(armAng)
		armY := yBase + height*(0.36+0.16*float64(aIdx%2))
		armOut := trunkR * rng.RangeF(2.4, 3.3)
		armUp := height * rng.RangeF(0.28, 0.42)
		armR := trunkR * 0.72

		p0 := [3]float64{cx + ca*trunkR*0.5, armY, cz + sa*trunkR*0.5}
		p1 := [3]float64{cx + ca*armOut*0.75, armY - 0.04, cz + sa*armOut*0.75}
		p2 := [3]float64{cx + ca*armOut, armY + armUp*0.22, cz + sa*armOut}
		p3 := [3]float64{cx + ca*armOut, armY + armUp, cz + sa*armOut}

		db.palmFrond.addSegmentTube(p0, p1, armR*0.92, armR*0.95, 8, false)
		db.palmFrond.addSegmentTube(p1, p2, armR*0.95, armR*0.92, 8, false)
		db.palmFrond.addSegmentTube(p2, p3, armR*0.92, armR*0.84, 8, false)
		db.palmFrond.AddEllipsoid(p3[0], p3[1], p3[2], armR*0.86, armR*0.86, armR*0.86, 4, 8)
	}
}

// desAddPricklyPear builds branching flattened cactus pads with small fruit buds.
func desAddPricklyPear(db *desBuilders, cx, yBase, cz, scale, yaw float64, rng *desRNG) {
	// Base pad rooted in sand.
	db.palmFrond.AddEllipsoid(cx, yBase+0.24*scale, cz, 0.24*scale, 0.28*scale, 0.08*scale, 5, 8)

	cy, sy := math.Cos(yaw), math.Sin(yaw)
	branches := [][4]float64{
		{-0.22, 0.48, 0.04, 0.85},
		{0.24, 0.52, -0.05, 0.90},
		{0.02, 0.66, 0.08, 0.78},
		{-0.34, 0.78, 0.06, 0.68},
		{0.34, 0.82, -0.06, 0.70},
	}
	for i, br := range branches {
		lx, ly, lz, sc := br[0]*scale, br[1]*scale, br[2]*scale, br[3]*scale
		wx := cx + lx*cy - lz*sy
		wz := cz + lx*sy + lz*cy
		db.palmFrond.AddEllipsoid(wx, yBase+ly, wz, 0.22*sc, 0.26*sc, 0.07*sc, 5, 8)
		if i >= 2 {
			// Small prickly-pear fruit bud on top rim.
			db.terracotta.AddEllipsoid(wx+rng.RangeF(-0.04, 0.04)*scale, yBase+ly+0.26*sc, wz, 0.055*sc, 0.075*sc, 0.055*sc, 4, 6)
		}
	}
}

// ============================================================================
// Preset 1: oasis-pool (sculpted sandy basin, turquoise water, palms, reeds, boulders)
// ============================================================================

func desBuildOasisPool(db *desBuilders, w, d, h float64, rng *desRNG) {
	rx, rz := w*0.5, d*0.5
	rings := 8
	segs := 28
	waterY := 0.34
	rimPeakY := 0.72

	// Sculpted sandy basin: outer skirt resting on Y=0, rising to dune rim, dipping into pool bed.
	ringPts := make([][][3]float64, rings+1)
	for r := 0; r <= rings; r++ {
		ringPts[r] = make([][3]float64, segs)
		u := float64(r) / float64(rings) // 0 = center, 1 = outer skirt at Y=0
		for s := 0; s < segs; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(segs)
			// Natural organic shoreline undulation.
			wobble := 1.0 + 0.08*math.Sin(a*3.0+0.6) + 0.05*math.Cos(a*5.0-0.4)
			px := rx * u * math.Cos(a) * wobble
			pz := rz * u * math.Sin(a) * wobble

			var py float64
			switch {
			case u < 0.48:
				// Submerged sandy pool bowl.
				py = 0.08 + 0.24*(u/0.48)*(u/0.48)
			case u < 0.78:
				// Rising sandy shoreline up to dune crest.
				t := (u - 0.48) / 0.30
				py = 0.32 + (rimPeakY-0.32)*math.Sin(t*math.Pi*0.5)
				py += 0.10 * math.Sin(a*2.0+1.1) * t
			default:
				// Outer dune slope descending cleanly to Y=0.
				t := (u - 0.78) / 0.22
				crest := rimPeakY + 0.10*math.Sin(a*2.0+1.1)
				py = crest * (1.0 - t)
			}
			if r == rings {
				py = 0.0
			}
			ringPts[r][s] = [3]float64{px, py, pz}
		}
	}

	// Emit sandy basin top surface.
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			p00 := ringPts[r][s]
			p10 := ringPts[r][sn]
			p11 := ringPts[r+1][sn]
			p01 := ringPts[r+1][s]
			if r == 0 {
				center := [3]float64{0, 0.08, 0}
				db.desertSand.AddTri(center, p11, p01, [3]float64{0, 1, 0})
			} else {
				n := desCross3(desSub3(p01, p00), desSub3(p11, p00))
				db.desertSand.AddQuad(p00, p01, p11, p10, n)
			}
		}
	}
	// Flat bottom cap at Y=0.
	botCenter := [3]float64{0, 0, 0}
	for s := 0; s < segs; s++ {
		sn := (s + 1) % segs
		db.desertSand.AddTri(botCenter, ringPts[rings][s], ringPts[rings][sn], [3]float64{0, -1, 0})
	}

	// Turquoise desert spring water disk filling the basin.
	wRx, wRz := rx*0.56, rz*0.56
	wCenter := [3]float64{0, waterY, 0}
	for s := 0; s < segs; s++ {
		a0 := 2.0 * math.Pi * float64(s) / float64(segs)
		a1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
		wob0 := 1.0 + 0.08*math.Sin(a0*3.0+0.6) + 0.05*math.Cos(a0*5.0-0.4)
		wob1 := 1.0 + 0.08*math.Sin(a1*3.0+0.6) + 0.05*math.Cos(a1*5.0-0.4)
		p0 := [3]float64{wRx * math.Cos(a0) * wob0, waterY, wRz * math.Sin(a0) * wob0}
		p1 := [3]float64{wRx * math.Cos(a1) * wob1, waterY, wRz * math.Sin(a1) * wob1}
		db.oasisWater.AddTri(wCenter, p1, p0, [3]float64{0, 1, 0})
	}

	// Clustered curved date-palm trees around the north-west and east banks.
	palmAngles := []float64{-2.35, -1.75, -0.55, 0.35}
	for i, ang := range palmAngles {
		ca, sa := math.Cos(ang), math.Sin(ang)
		px := rx * 0.68 * ca
		pz := rz * 0.68 * sa
		ph := (h - 0.55) * rng.RangeF(0.76, 1.0)
		if i == 0 {
			ph = h - 0.55
		}
		leanYaw := ang + math.Pi + rng.RangeF(-0.45, 0.45) // lean gracefully over the water
		desAddPalmTree(db, px, 0.52, pz, ph, rng.RangeF(0.45, 0.95), leanYaw, rng)
	}

	// Shoreline reed clumps along water's edge.
	reedCount := 9
	for i := range reedCount {
		a := 2.0*math.Pi*float64(i)/float64(reedCount) + rng.RangeF(-0.18, 0.18)
		px := rx * 0.50 * math.Cos(a)
		pz := rz * 0.50 * math.Sin(a)
		desAddReedClump(db, px, waterY-0.06, pz, rng.RangeF(0.55, 0.95), rng)
	}

	// Sun-baked sandstone boulders rimming the pool.
	boulderCount := 8
	for i := range boulderCount {
		a := 2.0*math.Pi*float64(i)/float64(boulderCount) + 0.35
		px := rx * rng.RangeF(0.58, 0.76) * math.Cos(a)
		pz := rz * rng.RangeF(0.58, 0.76) * math.Sin(a)
		br := rng.RangeF(0.32, 0.62)
		target := &db.sandstone
		if i%3 == 0 {
			target = &db.sandstoneDark
		}
		desAddBoulder(target, px, 0.42, pz, br*1.2, br*0.72, br*0.95, rng)
	}
}

// ============================================================================
// Preset 2: nomad-tent (sweeping Bedouin pavilion tent, poles, ropes, carpets, lantern)
// ============================================================================

func desBuildNomadTent(db *desBuilders, w, d, h float64, rng *desRNG) {
	hw, hd := w*0.5, d*0.5
	sandH := 0.10

	// Grounded sand foundation pad.
	db.desertSand.AddTaperedBox(0, 0, 0, sandH, w*1.04, d*1.04, w*0.96, d*0.96)

	// Layered woven floor carpet inside the pavilion.
	carpetW, carpetD := w*0.64, d*0.60
	db.tentClothPrimary.AddBox(-carpetW*0.5, carpetW*0.5, sandH, sandH+0.035, -carpetD*0.5, carpetD*0.5)
	db.tentClothStripe.AddBox(-carpetW*0.42, carpetW*0.42, sandH+0.035, sandH+0.052, -carpetD*0.42, carpetD*0.42)
	db.tentClothPrimary.AddBox(-carpetW*0.26, carpetW*0.26, sandH+0.052, sandH+0.066, -carpetD*0.26, carpetD*0.26)

	// Structural timber poles: center king-post, front & back ridge posts, and 4 corner eaves poles.
	tentW := w * 0.76
	tentD := d * 0.72
	htw, htd := tentW*0.5, tentD*0.5
	ridgeY := h
	eaveY := h * 0.56

	// Central & end ridge poles.
	for _, rz := range []float64{-htd * 0.75, 0, htd * 0.75} {
		db.timberPole.AddCylinderY(0, rz, 0, ridgeY, 0.068, 0.054, 8)
		db.brassMetal.AddEllipsoid(0, ridgeY+0.05, rz, 0.075, 0.09, 0.075, 4, 8)
	}
	// Horizontal ridge beam.
	db.timberPole.AddBeam([3]float64{0, ridgeY - 0.06, -htd * 0.80}, [3]float64{0, ridgeY - 0.06, htd * 0.85}, [3]float64{0, 1, 0}, 0.09, 0.09)

	// Corner eaves poles & front awning props.
	corners := [][2]float64{
		{-htw, -htd}, {htw, -htd},
		{-htw, htd}, {htw, htd},
		{-htw, 0}, {htw, 0},
	}
	for _, c := range corners {
		db.timberPole.AddCylinderY(c[0], c[1], 0, eaveY, 0.052, 0.044, 6)
	}

	// Sweeping catenary striped Bedouin canopy (alternating primary & stripe bands along Z).
	uSegs := 10 // across X (left eave -> ridge -> right eave)
	vSegs := 10 // along Z (back -> front awning)
	canopyPt := func(iu, iv int) [3]float64 {
		u := -1.0 + 2.0*float64(iu)/float64(uSegs) // -1..1
		v := -1.0 + 2.0*float64(iv)/float64(vSegs) // -1..1
		au := math.Abs(u)
		x := u * htw * 1.04
		z := v * htd * 1.06
		// Graceful catenary sag between ridge (au=0) and eave (au=1).
		y := ridgeY*(1.0-au) + eaveY*au - h*0.10*math.Sin(math.Pi*au)
		// Subtle sag between ridge poles along Z.
		y -= h * 0.035 * math.Abs(math.Sin(math.Pi*v)) * (1.0 - 0.5*au)
		return [3]float64{x, y, z}
	}

	for iv := 0; iv < vSegs; iv++ {
		target := &db.tentClothPrimary
		if iv%2 == 1 {
			target = &db.tentClothStripe
		}
		for iu := 0; iu < uSegs; iu++ {
			p00 := canopyPt(iu, iv)
			p10 := canopyPt(iu+1, iv)
			p11 := canopyPt(iu+1, iv+1)
			p01 := canopyPt(iu, iv+1)
			target.AddDoubleQuad(p00, p01, p11, p10)
		}
	}

	// Draped back wall & side curtains (open at +Z front entrance).
	// Back wall (-Z).
	for iu := 0; iu < uSegs; iu++ {
		top0 := canopyPt(iu, 0)
		top1 := canopyPt(iu+1, 0)
		bot0 := [3]float64{top0[0] * 1.03, sandH * 0.5, top0[2] - 0.14}
		bot1 := [3]float64{top1[0] * 1.03, sandH * 0.5, top1[2] - 0.14}
		target := &db.tentClothPrimary
		if iu%2 == 1 {
			target = &db.tentClothStripe
		}
		target.AddDoubleQuad(bot0, top0, top1, bot1)
	}
	// Left & right side walls (partial back-to-mid drape, swept open near front).
	for _, side := range []int{0, uSegs} {
		sx := -1.0
		if side == uSegs {
			sx = 1.0
		}
		for iv := 0; iv < vSegs-2; iv++ {
			top0 := canopyPt(side, iv)
			top1 := canopyPt(side, iv+1)
			bot0 := [3]float64{top0[0] + sx*0.14, sandH * 0.5, top0[2]}
			bot1 := [3]float64{top1[0] + sx*0.14, sandH * 0.5, top1[2]}
			target := &db.tentClothPrimary
			if iv%2 == 1 {
				target = &db.tentClothStripe
			}
			target.AddDoubleQuad(bot0, top0, top1, bot1)
		}
	}

	// Pegged guy ropes from all 4 outer corners to angled wooden tent stakes.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			eavePt := [3]float64{sx * htw * 1.02, eaveY, sz * htd * 1.02}
			stakePt := [3]float64{sx * hw * 0.96, 0.04, sz * hd * 0.96}
			db.tentClothStripe.addSegmentTube(eavePt, stakePt, 0.014, 0.014, 5, false)
			// Angled wooden tent peg driven into sand.
			pegTop := [3]float64{stakePt[0] + sx*0.07, 0.24, stakePt[2] + sz*0.07}
			db.timberPole.addSegmentTube([3]float64{stakePt[0], 0, stakePt[2]}, pegTop, 0.026, 0.020, 5, true)
		}
	}

	// Hanging brass lantern suspended near the front entrance ridge.
	lanY := ridgeY - 0.72
	db.brassMetal.AddCylinderY(0, htd*0.62, lanY+0.42, ridgeY-0.06, 0.012, 0.012, 5)
	desAddLantern(db, 0, lanY, htd*0.62, 0.44)

	// Interior floor cushions, terracotta amphorae, and rolled spice carpets.
	desAddCushion(db, -htw*0.42, sandH+0.05, -htd*0.18, 0.34, 0.13, 0.28, false)
	desAddCushion(db, -htw*0.46, sandH+0.05, htd*0.24, 0.30, 0.12, 0.26, true)
	desAddCushion(db, htw*0.42, sandH+0.05, -htd*0.22, 0.32, 0.13, 0.28, true)
	desAddAmphora(db, htw*0.58, sandH, htd*0.36, 0.62, rng.RangeF(0, math.Pi))
	desAddAmphora(db, htw*0.44, sandH, htd*0.48, 0.48, rng.RangeF(0, math.Pi))
	desAddCarpetRoll(db, -htw*0.54, sandH, -htd*0.52, 1.05, 0.12, 0.25)
}

// ============================================================================
// Preset 3: sandstone-arch (wind-eroded stratified natural desert rock arch / mesa bridge)
// ============================================================================

func desBuildSandstoneArch(db *desBuilders, w, d, h float64, rng *desRNG) {
	hw, hd := w*0.5, d*0.5

	// Sweeping stratified arch built from stepped cross-section rings along a natural parabolic span.
	archSteps := 22
	ringSegs := 10
	rings := make([][][3]float64, archSteps+1)

	for i := 0; i <= archSteps; i++ {
		t := float64(i) / float64(archSteps) // 0 = left foot, 0.5 = crown, 1 = right foot
		ang := math.Pi * (1.0 - t)           // Pi -> 0
		// Centerline along arch span.
		cx := (hw * 0.78) * math.Cos(ang)
		cy := (h * 0.80) * math.Sin(ang)
		if i == 0 || i == archSteps {
			cy = 0
		}
		// Tangent vector in XY plane.
		tx := (hw * 0.78) * math.Sin(ang)
		ty := -(h * 0.80) * math.Cos(ang)
		tLen := math.Sqrt(tx*tx + ty*ty)
		if tLen < 1e-6 {
			tx, ty = 1, 0
		} else {
			tx /= tLen
			ty /= tLen
		}
		// Radial normal in XY plane (pointing outward from arch center).
		nx, ny := -ty, tx

		// Thickness tapers from wide mesa buttresses at feet to weathered span at crown.
		footFactor := math.Abs(2.0*t - 1.0) // 1 at feet, 0 at crown
		radInPlane := (h * 0.14) + (h*0.14)*footFactor*footFactor
		radDepth := (hd * 0.56) + (hd*0.36)*footFactor*footFactor

		rings[i] = make([][3]float64, ringSegs)
		for s := 0; s < ringSegs; s++ {
			phi := 2.0 * math.Pi * float64(s) / float64(ringSegs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			// Wind-eroded stratified rippling.
			strata := 1.0 + 0.12*math.Sin(cy*5.5+phi*2.0) + 0.08*math.Cos(cx*2.2-phi*3.0)
			px := cx + nx*(radInPlane*cp*strata)
			py := cy + ny*(radInPlane*cp*strata)
			pz := radDepth * sp * (0.94 + 0.12*math.Sin(cy*4.2+float64(i)*0.7))
			if i == 0 || i == archSteps {
				py = 0
			}
			if py < 0 {
				py = 0
			}
			rings[i][s] = [3]float64{px, py, pz}
		}
	}

	// Emit stratified arch quads alternating sandstone and sandstoneDark bands.
	for i := 0; i < archSteps; i++ {
		target := &db.sandstone
		if i%4 == 1 || i%4 == 2 {
			// Give alternating sedimentary banding look near feet and crown.
			if i%3 == 0 {
				target = &db.sandstoneDark
			}
		}
		for s := 0; s < ringSegs; s++ {
			sn := (s + 1) % ringSegs
			p00 := rings[i][s]
			p10 := rings[i][sn]
			p11 := rings[i+1][sn]
			p01 := rings[i+1][s]
			n := desCross3(desSub3(p10, p00), desSub3(p11, p00))
			target.AddQuad(p00, p10, p11, p01, n)
			// Undersides of the two feet, of the sandstone of the lowest ledges in whose plane they lie.
			if i == 0 {
				db.sandstone.AddTri([3]float64{-hw * 0.78, 0, 0}, p10, p00, [3]float64{0, -1, 0})
			}
			if i == archSteps-1 {
				db.sandstone.AddTri([3]float64{hw * 0.78, 0, 0}, p01, p11, [3]float64{0, -1, 0})
			}
		}
	}

	// Horizontal stratified sedimentary mesa ledges protruding from both buttress piers.
	for _, side := range []float64{-1, 1} {
		bx := side * hw * 0.78
		layers := 5
		for l := range layers {
			ly0 := float64(l) * (h * 0.11)
			ly1 := ly0 + h*0.095
			scale := 1.15 - 0.14*float64(l) + rng.RangeF(-0.05, 0.06)
			lw := w * 0.24 * scale
			ld := d * 0.82 * scale
			target := &db.sandstone
			if l%2 == 1 {
				target = &db.sandstoneDark
			}
			target.AddRotatedBoxY(bx, 0, lw, ld, ly0, ly1, rng.RangeF(-0.12, 0.12))
		}
	}

	// Stratified crest cap stone slab along the top of the arch bridge.
	db.sandstoneDark.AddTaperedBox(0, 0, h*0.86, h, w*0.42, d*0.54, w*0.32, d*0.44)

	// Wind-blown sand aprons and talus rubble boulders clustered around both feet.
	for _, side := range []float64{-1, 1} {
		fx := side * hw * 0.76
		db.desertSand.AddEllipsoid(fx, 0.16, 0, w*0.24, 0.22, d*0.58, 5, 10)
		for b := range 5 {
			ang := rng.RangeF(0, 2*math.Pi)
			dist := rng.RangeF(0.35, 1.05)
			px := fx + math.Cos(ang)*dist
			pz := math.Sin(ang) * dist * 0.75
			br := rng.RangeF(0.20, 0.44)
			target := &db.sandstone
			if b%2 == 1 {
				target = &db.sandstoneDark
			}
			desAddBoulder(target, px, 0, pz, br*1.2, br*0.72, br, rng)
		}
	}
}

// ============================================================================
// Preset 4: date-palm (standalone curved segmented date-palm tree with fruit & fronds)
// ============================================================================

func desBuildDatePalm(db *desBuilders, w, d, h float64, rng *desRNG) {
	// Grounded sandy root mound & desert stones at base.
	moundR := min(w, d) * 0.34
	db.desertSand.AddEllipsoid(0, 0.12, 0, moundR, 0.18, moundR, 5, 12)
	for i := range 4 {
		a := 2.0*math.Pi*float64(i)/4.0 + rng.RangeF(-0.3, 0.3)
		sr := moundR * rng.RangeF(0.18, 0.28)
		desAddBoulder(&db.sandstone, math.Cos(a)*moundR*0.55, 0.04, math.Sin(a)*moundR*0.55, sr*1.2, sr*0.7, sr, rng)
	}

	leanDist := min(w, d) * rng.RangeF(0.16, 0.26)
	leanYaw := rng.RangeF(0, 2*math.Pi)
	desAddPalmTree(db, 0, 0.12, 0, h-0.12, leanDist, leanYaw, rng)
}

// ============================================================================
// Preset 5: desert-obelisk (weathered half-buried ancient sandstone obelisk with sun-crest)
// ============================================================================

func desBuildDesertObelisk(db *desBuilders, w, d, h float64, rng *desRNG) {
	hw, hd := w*0.5, d*0.5

	// Sunken wind-blown sand drift mound engulfing the lower plinth.
	db.desertSand.AddTaperedBox(0, 0, 0, 0.28, w*1.04, d*1.04, w*0.86, d*0.86)
	db.desertSand.AddEllipsoid(-hw*0.24, 0.30, -hd*0.18, hw*0.72, 0.42, hd*0.68, 5, 10)
	db.desertSand.AddEllipsoid(hw*0.30, 0.22, hd*0.24, hw*0.56, 0.28, hd*0.52, 5, 10)

	// Stepped carved sandstone plinth.
	plinthW := min(w, d) * 0.62
	plinthH := h * 0.14
	db.sandstoneDark.AddTaperedBox(0, 0, 0.0, plinthH*0.55, plinthW*1.12, plinthW*1.12, plinthW*1.02, plinthW*1.02)
	db.sandstone.AddTaperedBox(0, 0, plinthH*0.55, plinthH, plinthW*0.92, plinthW*0.92, plinthW*0.82, plinthW*0.82)

	// Tapered 4-sided obelisk shaft with horizontal weathered carved bands.
	shaftBaseW := plinthW * 0.62
	shaftTopW := shaftBaseW * 0.56
	shaftY0 := plinthH
	shaftY1 := h * 0.86
	db.sandstone.AddTaperedBox(0, 0, shaftY0, shaftY1, shaftBaseW, shaftBaseW, shaftTopW, shaftTopW)

	// Recessed dark sandstone relief collar bands along the shaft.
	for _, frac := range []float64{0.22, 0.48, 0.74, 0.94} {
		by := shaftY0 + (shaftY1-shaftY0)*frac
		bw := shaftBaseW*(1.0-frac) + shaftTopW*frac
		db.sandstoneDark.AddBox(-bw*0.53, bw*0.53, by-0.05, by+0.05, -bw*0.53, bw*0.53)
	}

	// Pyramidion capstone at summit with gilded brass cap trim.
	db.sandstoneDark.AddTaperedBox(0, 0, shaftY1, h*0.93, shaftTopW*1.04, shaftTopW*1.04, shaftTopW*0.48, shaftTopW*0.48)
	db.brassMetal.AddTaperedBox(0, 0, h*0.93, h, shaftTopW*0.48, shaftTopW*0.48, 0.01, 0.01)

	// Glowing sun-crest inlay framed in burnished brass on the +Z front and -Z back faces.
	crestY := shaftY0 + (shaftY1-shaftY0)*0.60
	crestZ := (shaftBaseW*0.40 + shaftTopW*0.60) * 0.50
	for _, side := range []float64{-1, 1} {
		zFace := side * crestZ
		db.brassMetal.AddEllipsoid(0, crestY, zFace, shaftTopW*0.36, shaftTopW*0.36, 0.06, 5, 10)
		db.sunGlow.AddEllipsoid(0, crestY, zFace+side*0.03, shaftTopW*0.24, shaftTopW*0.24, 0.05, 5, 10)
		// Vertical glowing rune strip beneath the sun disk.
		db.sunGlow.AddBox(-0.05, 0.05, shaftY0+0.35, crestY-shaftTopW*0.45, zFace-0.02, zFace+side*0.05)
		if side < 0 {
			db.sunGlow.AddBox(-0.05, 0.05, shaftY0+0.35, crestY-shaftTopW*0.45, zFace+side*0.05, zFace+0.02)
		}
	}

	// Fallen weathered stone blocks & rubble half-buried in the sand drift.
	for i := range 4 {
		a := math.Pi*0.25 + 0.5*math.Pi*float64(i) + rng.RangeF(-0.2, 0.2)
		px := math.Cos(a) * hw * 0.68
		pz := math.Sin(a) * hd * 0.68
		db.sandstone.AddRotatedBoxY(px, pz, 0.48, 0.34, 0.06, 0.32, rng.RangeF(0, math.Pi))
	}
}

// ============================================================================
// Preset 6: caravan-camp (pack saddles, amphorae, rolled carpets, campfire, shade tarp)
// ============================================================================

func desBuildCaravanCamp(db *desBuilders, w, d, h float64, rng *desRNG) {
	hw, hd := w*0.5, d*0.5
	sandH := 0.08

	// Packed-sand desert camp clearing resting at Y=0.
	db.desertSand.AddTaperedBox(0, 0, 0, sandH, w*1.02, d*1.02, w*0.95, d*0.95)

	// Central stone-ring campfire in the front-center clearing.
	desAddCampfire(db, 0.15, sandH, hd*0.24, min(w, d)*0.11, rng)

	// Tethered sun-shade tarp stretched over the back-left resting area.
	tarpX0, tarpX1 := -hw*0.82, hw*0.24
	tarpZ0, tarpZ1 := -hd*0.78, hd*0.02
	poleFrontY := h
	poleBackY := h * 0.72

	// 4 pitched timber poles.
	db.timberPole.AddCylinderY(tarpX0, tarpZ0, 0, poleBackY, 0.048, 0.040, 6)
	db.timberPole.AddCylinderY(tarpX1, tarpZ0, 0, poleBackY, 0.048, 0.040, 6)
	db.timberPole.AddCylinderY(tarpX0, tarpZ1, 0, poleFrontY, 0.052, 0.042, 6)
	db.timberPole.AddCylinderY(tarpX1, tarpZ1, 0, poleFrontY, 0.052, 0.042, 6)

	// Sagged striped sun-shade canopy mesh.
	tuSegs, tvSegs := 8, 6
	tarpPt := func(iu, iv int) [3]float64 {
		u := float64(iu) / float64(tuSegs)
		v := float64(iv) / float64(tvSegs)
		x := tarpX0 + (tarpX1-tarpX0)*u
		z := tarpZ0 + (tarpZ1-tarpZ0)*v
		y := poleBackY*(1.0-v) + poleFrontY*v - 0.18*math.Sin(math.Pi*u)*math.Sin(math.Pi*v)
		return [3]float64{x, y, z}
	}
	for iu := 0; iu < tuSegs; iu++ {
		target := &db.tentClothStripe
		if iu%2 == 0 {
			target = &db.tentClothPrimary
		}
		for iv := 0; iv < tvSegs; iv++ {
			target.AddDoubleQuad(tarpPt(iu, iv), tarpPt(iu, iv+1), tarpPt(iu+1, iv+1), tarpPt(iu+1, iv))
		}
	}

	// Guy ropes & pegs tethering the shade tarp corners.
	ropes := [][4]float64{
		{tarpX0, poleBackY, tarpZ0, -1},
		{tarpX1, poleBackY, tarpZ0, 1},
		{tarpX0, poleFrontY, tarpZ1, -1},
		{tarpX1, poleFrontY, tarpZ1, 1},
	}
	for _, rp := range ropes {
		sx := rp[3]
		pegX := rp[0] + sx*0.58
		pegZ := rp[2] + (rp[2]/hd)*0.42
		db.tentClothStripe.addSegmentTube([3]float64{rp[0], rp[1], rp[2]}, [3]float64{pegX, 0.04, pegZ}, 0.012, 0.012, 4, false)
		db.timberPole.AddCylinderY(pegX, pegZ, 0, 0.22, 0.024, 0.018, 5)
	}

	// Woven camp rug and floor cushions beneath the shade tarp.
	rugCX := 0.5 * (tarpX0 + tarpX1)
	rugCZ := 0.5 * (tarpZ0 + tarpZ1)
	db.tentClothPrimary.AddBox(tarpX0+0.25, tarpX1-0.25, sandH, sandH+0.03, tarpZ0+0.25, tarpZ1-0.25)
	db.tentClothStripe.AddBox(tarpX0+0.42, tarpX1-0.42, sandH+0.03, sandH+0.048, tarpZ0+0.42, tarpZ1-0.42)
	desAddCushion(db, rugCX-0.45, sandH+0.04, rugCZ-0.15, 0.30, 0.11, 0.24, false)
	desAddCushion(db, rugCX+0.35, sandH+0.04, rugCZ-0.22, 0.28, 0.11, 0.24, true)
	desAddLantern(db, rugCX+0.05, sandH+0.05, rugCZ+0.28, 0.38)

	// Wooden A-frame pack saddles & brass rings stacked on the right side.
	for i := range 2 {
		sx := hw * (0.48 + 0.18*float64(i))
		sz := -hd * (0.34 - 0.36*float64(i))
		// Twin wooden saddle side rails and arched pommels.
		db.timberPole.AddRotatedBoxY(sx, sz, 0.72, 0.56, sandH, sandH+0.12, 0.25*float64(i))
		db.timberPole.AddBeam([3]float64{sx - 0.26, sandH + 0.08, sz - 0.22}, [3]float64{sx, sandH + 0.52, sz - 0.22}, [3]float64{0, 0, 1}, 0.07, 0.07)
		db.timberPole.AddBeam([3]float64{sx + 0.26, sandH + 0.08, sz - 0.22}, [3]float64{sx, sandH + 0.52, sz - 0.22}, [3]float64{0, 0, 1}, 0.07, 0.07)
		db.timberPole.AddBeam([3]float64{sx - 0.26, sandH + 0.08, sz + 0.22}, [3]float64{sx, sandH + 0.52, sz + 0.22}, [3]float64{0, 0, 1}, 0.07, 0.07)
		db.timberPole.AddBeam([3]float64{sx + 0.26, sandH + 0.08, sz + 0.22}, [3]float64{sx, sandH + 0.52, sz + 0.22}, [3]float64{0, 0, 1}, 0.07, 0.07)
		db.brassMetal.AddEllipsoid(sx, sandH+0.54, sz-0.22, 0.06, 0.06, 0.06, 4, 6)
		db.brassMetal.AddEllipsoid(sx, sandH+0.54, sz+0.22, 0.06, 0.06, 0.06, 4, 6)
	}

	// Terracotta water amphorae cluster.
	desAddAmphora(db, hw*0.58, sandH, hd*0.36, 0.68, rng.RangeF(0, math.Pi))
	desAddAmphora(db, hw*0.42, sandH, hd*0.50, 0.54, rng.RangeF(0, math.Pi))
	desAddAmphora(db, hw*0.72, sandH, hd*0.54, 0.46, rng.RangeF(0, math.Pi))

	// Rolled spice carpets stacked on the front-left side.
	desAddCarpetRoll(db, -hw*0.56, sandH, hd*0.42, 1.15, 0.13, 0.18)
	desAddCarpetRoll(db, -hw*0.52, sandH, hd*0.64, 1.05, 0.12, -0.10)
	desAddCarpetRoll(db, -hw*0.54, sandH+0.22, hd*0.53, 1.08, 0.12, 0.05)
}

// ============================================================================
// Preset 7: cactus-cluster (ribbed saguaro & prickly-pear desert cactus cluster)
// ============================================================================

func desBuildCactusCluster(db *desBuilders, w, d, h float64, rng *desRNG) {
	rx, rz := w*0.5, d*0.5

	// Rocky red-sand soil mound grounded at Y=0.
	db.desertSand.AddTaperedBox(0, 0, 0, 0.16, w*0.92, d*0.92, w*0.76, d*0.76)
	db.desertSand.AddEllipsoid(0, 0.18, 0, rx*0.86, 0.24, rz*0.86, 5, 12)

	// Hero ribbed saguaro cactus with 3 upturned arms.
	heroH := max(1.8, h-0.22)
	desAddSaguaro(db, -rx*0.14, 0.20, -rz*0.08, heroH, min(0.24, w*0.075), rng.RangeF(0, math.Pi), 3, rng)

	// Companion smaller saguaro with 2 arms.
	desAddSaguaro(db, rx*0.36, 0.18, -rz*0.24, heroH*0.64, min(0.18, w*0.056), rng.RangeF(0, math.Pi), 2, rng)

	// Prickly-pear cactus clusters in the foreground.
	desAddPricklyPear(db, -rx*0.46, 0.16, rz*0.32, 0.95, rng.RangeF(0, math.Pi), rng)
	desAddPricklyPear(db, rx*0.26, 0.16, rz*0.38, 0.85, rng.RangeF(0, math.Pi), rng)

	// Scattered desert sandstone rocks around the cactus bases.
	for i := range 7 {
		a := 2.0*math.Pi*float64(i)/7.0 + rng.RangeF(-0.2, 0.2)
		px := rx * rng.RangeF(0.42, 0.78) * math.Cos(a)
		pz := rz * rng.RangeF(0.42, 0.78) * math.Sin(a)
		sr := rng.RangeF(0.16, 0.34)
		target := &db.sandstone
		if i%2 == 1 {
			target = &db.sandstoneDark
		}
		desAddBoulder(target, px, 0.04, pz, sr*1.25, sr*0.68, sr, rng)
	}
}

// ============================================================================
// Preset 8: desert-diorama (complete miniature desert oasis scene)
// ============================================================================

func desBuildDesertDiorama(db *desBuilders, w, d, h float64, rng *desRNG) {
	hw, hd := w*0.5, d*0.5
	baseH := 0.24

	// Sculpted golden sand dune plateau resting cleanly at Y=0.
	db.desertSand.AddTaperedBox(0, 0, 0, baseH, w, d, w*0.96, d*0.96)
	// Gentle undulating perimeter dunes along back and sides.
	db.desertSand.AddEllipsoid(-hw*0.52, baseH+0.12, -hd*0.52, hw*0.44, 0.42, hd*0.38, 5, 10)
	db.desertSand.AddEllipsoid(hw*0.48, baseH+0.16, -hd*0.54, hw*0.46, 0.48, hd*0.36, 5, 10)
	db.desertSand.AddEllipsoid(-hw*0.62, baseH+0.08, hd*0.34, hw*0.30, 0.26, hd*0.32, 5, 10)

	placeSub := func(ox, oy, oz float64, build func(sub *desBuilders)) {
		var sub desBuilders
		build(&sub)
		desMergeInto(db, &sub, ox, oy, oz)
	}

	// 1. Turquoise oasis pool with clustered palms, reeds, and boulders in the central-front basin.
	poolW := min(6.2, w*0.44)
	poolD := min(5.4, d*0.42)
	placeSub(-hw*0.04, baseH-0.02, hd*0.18, func(sub *desBuilders) {
		desBuildOasisPool(sub, poolW, poolD, min(5.0, h-baseH), rng)
	})

	// 2. Sweeping Bedouin nomad tent pitched on the back-left dune terrace.
	tentW := min(4.8, w*0.34)
	tentD := min(4.2, d*0.34)
	placeSub(-hw*0.44, baseH+0.04, -hd*0.42, func(sub *desBuilders) {
		desBuildNomadTent(sub, tentW, tentD, min(3.4, h*0.54), rng)
	})

	// 3. Wind-eroded stratified sandstone arch framing the back-right horizon.
	archW := min(5.8, w*0.40)
	archD := min(2.4, d*0.20)
	placeSub(hw*0.40, baseH+0.04, -hd*0.48, func(sub *desBuilders) {
		desBuildSandstoneArch(sub, archW, archD, min(4.6, h*0.74), rng)
	})

	// 4. Caravan camp rest-stop in the front-right clearing.
	campW := min(4.2, w*0.30)
	campD := min(3.8, d*0.30)
	placeSub(hw*0.50, baseH, hd*0.36, func(sub *desBuilders) {
		desBuildCaravanCamp(sub, campW, campD, min(2.4, h*0.40), rng)
	})

	// 5. Desert cactus cluster accent on the front-left sandy slope.
	placeSub(-hw*0.64, baseH, hd*0.42, func(sub *desBuilders) {
		desBuildCactusCluster(sub, 2.2, 2.0, 2.5, rng)
	})
}
