package scenebiome

import (
	"fmt"
	"math"
	"strings"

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

// Supported procedural medieval blacksmith forge & armory workshop presets for BuildForge.
const (
	ForgeTypeStoneHearth  = "stone-hearth"
	ForgeTypeAnvilBlock   = "anvil-block"
	ForgeTypeQuenchTrough = "quench-trough"
	ForgeTypeGrindstone   = "grindstone"
	ForgeTypeBellows      = "bellows"
	ForgeTypeWorkbench    = "workbench"
	ForgeTypeArmorStand   = "armor-stand"
	ForgeTypeSmithyShop   = "smithy-shop"
)

// Supported masonry & metallurgy styles for BuildForge.
const (
	ForgeStyleMedieval = "medieval"
	ForgeStyleDwarven  = "dwarven"
	ForgeStyleNordic   = "nordic"
	ForgeStyleImperial = "imperial"
)

// Default parameters for procedural blacksmith workshop generation.
const (
	DefaultForgeType  = ForgeTypeStoneHearth
	DefaultForgeStyle = ForgeStyleMedieval
	DefaultForgeLit   = true
	DefaultForgeSeed  = int64(1)
)

// ForgeTypes returns all 8 supported blacksmith forge preset names in canonical order.
func ForgeTypes() []string {
	return []string{
		ForgeTypeStoneHearth,
		ForgeTypeAnvilBlock,
		ForgeTypeQuenchTrough,
		ForgeTypeGrindstone,
		ForgeTypeBellows,
		ForgeTypeWorkbench,
		ForgeTypeArmorStand,
		ForgeTypeSmithyShop,
	}
}

// ForgeStyles returns all 4 supported blacksmith forge style names in canonical order.
func ForgeStyles() []string {
	return []string{
		ForgeStyleMedieval,
		ForgeStyleDwarven,
		ForgeStyleNordic,
		ForgeStyleImperial,
	}
}

// ForgeSpec configures procedural medieval blacksmith forge, anvil, and armory workshop generation.
// All assets are ground-aligned with their bottom resting flush on Y = 0 and front facing +Z.
type ForgeSpec struct {
	Type   string  `json:"type"`
	Style  string  `json:"style,omitempty"`
	Lit    *bool   `json:"lit,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// ForgeStats summarizes a generated procedural blacksmith workshop asset.
type ForgeStats struct {
	Type        string         `json:"type"`
	Style       string         `json:"style"`
	Lit         bool           `json:"lit"`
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

type frgMatDef struct {
	Color     math3d.Vec4 `json:"-" yaml:"-" xml:"-"`
	Roughness float32     `json:"-" yaml:"-" xml:"-"`
	Metallic  float32     `json:"-" yaml:"-" xml:"-"`
	Emissive  math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
}

type frgPalette struct {
	forgeStone     frgMatDef
	brickMasonry   frgMatDef
	charredOak     frgMatDef
	forgedIron     frgMatDef
	polishedSteel  frgMatDef
	accentMetal    frgMatDef
	forgeEmbers    frgMatDef
	heatedMetal    frgMatDef
	bellowsLeather frgMatDef
	sandstoneWheel frgMatDef
	quenchWater    frgMatDef
}

type frgResolvedSpec struct {
	assetType string
	style     string
	lit       bool
	width     float64
	depth     float64
	height    float64
	seed      int64
	palette   frgPalette
}

func frgDefaultDims(assetType string) (w, d, h float64) {
	switch assetType {
	case ForgeTypeStoneHearth:
		return 2.4, 1.45, 3.0
	case ForgeTypeAnvilBlock:
		return 1.05, 0.78, 0.96
	case ForgeTypeQuenchTrough:
		return 1.35, 0.72, 0.86
	case ForgeTypeGrindstone:
		return 1.12, 0.86, 1.18
	case ForgeTypeBellows:
		return 1.65, 0.96, 1.38
	case ForgeTypeWorkbench:
		return 2.10, 0.95, 1.38
	case ForgeTypeArmorStand:
		return 0.94, 0.68, 1.78
	case ForgeTypeSmithyShop:
		return 6.2, 5.2, 3.2
	default:
		return 2.0, 1.4, 2.0
	}
}

func frgHexColor(hex string) math3d.Vec4 {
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

func frgHexEmissive(hex string, strength float32) math3d.Vec3 {
	c := frgHexColor(hex)
	return math3d.Vec3{X: c.X * strength, Y: c.Y * strength, Z: c.Z * strength}
}

func frgResolvePalette(style string, lit bool) (frgPalette, bool) {
	var pal frgPalette
	switch style {
	case ForgeStyleMedieval:
		pal = frgPalette{
			forgeStone:     frgMatDef{Color: frgHexColor("#5e5a54"), Roughness: 0.90, Metallic: 0.0},
			brickMasonry:   frgMatDef{Color: frgHexColor("#6e3b2c"), Roughness: 0.86, Metallic: 0.0},
			charredOak:     frgMatDef{Color: frgHexColor("#4c321e"), Roughness: 0.84, Metallic: 0.0},
			forgedIron:     frgMatDef{Color: frgHexColor("#26282c"), Roughness: 0.48, Metallic: 0.88},
			polishedSteel:  frgMatDef{Color: frgHexColor("#a6acb4"), Roughness: 0.28, Metallic: 0.92},
			accentMetal:    frgMatDef{Color: frgHexColor("#a67c3c"), Roughness: 0.36, Metallic: 0.86},
			forgeEmbers:    frgMatDef{Color: frgHexColor("#ff5210"), Roughness: 0.35, Metallic: 0.0, Emissive: frgHexEmissive("#ff6814", 3.8)},
			heatedMetal:    frgMatDef{Color: frgHexColor("#ffb848"), Roughness: 0.24, Metallic: 0.45, Emissive: frgHexEmissive("#ff9824", 4.6)},
			bellowsLeather: frgMatDef{Color: frgHexColor("#52321e"), Roughness: 0.72, Metallic: 0.0},
			sandstoneWheel: frgMatDef{Color: frgHexColor("#b49e76"), Roughness: 0.88, Metallic: 0.0},
			quenchWater:    frgMatDef{Color: frgHexColor("#1a2b2e"), Roughness: 0.09, Metallic: 0.12},
		}
	case ForgeStyleDwarven:
		pal = frgPalette{
			forgeStone:     frgMatDef{Color: frgHexColor("#44464e"), Roughness: 0.82, Metallic: 0.04},
			brickMasonry:   frgMatDef{Color: frgHexColor("#583834"), Roughness: 0.80, Metallic: 0.02},
			charredOak:     frgMatDef{Color: frgHexColor("#3a2418"), Roughness: 0.80, Metallic: 0.0},
			forgedIron:     frgMatDef{Color: frgHexColor("#22252c"), Roughness: 0.40, Metallic: 0.90},
			polishedSteel:  frgMatDef{Color: frgHexColor("#b6bcc6"), Roughness: 0.24, Metallic: 0.95},
			accentMetal:    frgMatDef{Color: frgHexColor("#d8a434"), Roughness: 0.26, Metallic: 0.94},
			forgeEmbers:    frgMatDef{Color: frgHexColor("#ff6614"), Roughness: 0.30, Metallic: 0.0, Emissive: frgHexEmissive("#ff7818", 4.5)},
			heatedMetal:    frgMatDef{Color: frgHexColor("#ffd264"), Roughness: 0.20, Metallic: 0.40, Emissive: frgHexEmissive("#ffbe3c", 5.2)},
			bellowsLeather: frgMatDef{Color: frgHexColor("#46281c"), Roughness: 0.68, Metallic: 0.0},
			sandstoneWheel: frgMatDef{Color: frgHexColor("#9c8f78"), Roughness: 0.84, Metallic: 0.0},
			quenchWater:    frgMatDef{Color: frgHexColor("#182530"), Roughness: 0.08, Metallic: 0.14},
		}
	case ForgeStyleNordic:
		pal = frgPalette{
			forgeStone:     frgMatDef{Color: frgHexColor("#4d545c"), Roughness: 0.88, Metallic: 0.0},
			brickMasonry:   frgMatDef{Color: frgHexColor("#5e463e"), Roughness: 0.86, Metallic: 0.0},
			charredOak:     frgMatDef{Color: frgHexColor("#6e5236"), Roughness: 0.82, Metallic: 0.0},
			forgedIron:     frgMatDef{Color: frgHexColor("#2a2f36"), Roughness: 0.44, Metallic: 0.88},
			polishedSteel:  frgMatDef{Color: frgHexColor("#9aa4b0"), Roughness: 0.30, Metallic: 0.90},
			accentMetal:    frgMatDef{Color: frgHexColor("#8e98a4"), Roughness: 0.34, Metallic: 0.90},
			forgeEmbers:    frgMatDef{Color: frgHexColor("#ff4c10"), Roughness: 0.36, Metallic: 0.0, Emissive: frgHexEmissive("#ff5a14", 3.6)},
			heatedMetal:    frgMatDef{Color: frgHexColor("#ffae3e"), Roughness: 0.26, Metallic: 0.45, Emissive: frgHexEmissive("#ff8c20", 4.4)},
			bellowsLeather: frgMatDef{Color: frgHexColor("#5a3e28"), Roughness: 0.74, Metallic: 0.0},
			sandstoneWheel: frgMatDef{Color: frgHexColor("#a69c88"), Roughness: 0.88, Metallic: 0.0},
			quenchWater:    frgMatDef{Color: frgHexColor("#162834"), Roughness: 0.10, Metallic: 0.12},
		}
	case ForgeStyleImperial:
		pal = frgPalette{
			forgeStone:     frgMatDef{Color: frgHexColor("#7e776c"), Roughness: 0.78, Metallic: 0.0},
			brickMasonry:   frgMatDef{Color: frgHexColor("#844838"), Roughness: 0.80, Metallic: 0.0},
			charredOak:     frgMatDef{Color: frgHexColor("#5a3222"), Roughness: 0.70, Metallic: 0.02},
			forgedIron:     frgMatDef{Color: frgHexColor("#2d2c32"), Roughness: 0.38, Metallic: 0.90},
			polishedSteel:  frgMatDef{Color: frgHexColor("#c4c8d0"), Roughness: 0.22, Metallic: 0.95},
			accentMetal:    frgMatDef{Color: frgHexColor("#cfa442"), Roughness: 0.24, Metallic: 0.94},
			forgeEmbers:    frgMatDef{Color: frgHexColor("#ff5c18"), Roughness: 0.34, Metallic: 0.0, Emissive: frgHexEmissive("#ff6e1c", 4.0)},
			heatedMetal:    frgMatDef{Color: frgHexColor("#ffc454"), Roughness: 0.22, Metallic: 0.42, Emissive: frgHexEmissive("#ffa62c", 4.8)},
			bellowsLeather: frgMatDef{Color: frgHexColor("#5e2c20"), Roughness: 0.66, Metallic: 0.0},
			sandstoneWheel: frgMatDef{Color: frgHexColor("#c4b28a"), Roughness: 0.84, Metallic: 0.0},
			quenchWater:    frgMatDef{Color: frgHexColor("#1c3032"), Roughness: 0.08, Metallic: 0.12},
		}
	default:
		return frgPalette{}, false
	}

	if !lit {
		// Cold, unlit forge: dark charcoal ash and cooled forged steel with zero emissive glow.
		pal.forgeEmbers = frgMatDef{
			Color:     frgHexColor("#201e1d"),
			Roughness: 0.95,
			Metallic:  0.0,
			Emissive:  math3d.Vec3{},
		}
		pal.heatedMetal = frgMatDef{
			Color:     frgHexColor("#44484e"),
			Roughness: 0.42,
			Metallic:  0.88,
			Emissive:  math3d.Vec3{},
		}
	}

	return pal, true
}

func frgIsPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func frgResolveSpec(spec ForgeSpec) (frgResolvedSpec, error) {
	assetType := strings.ToLower(strings.TrimSpace(spec.Type))
	if assetType == "" {
		assetType = DefaultForgeType
	}
	validType := false
	for _, t := range ForgeTypes() {
		if assetType == t {
			validType = true
			break
		}
	}
	if !validType {
		return frgResolvedSpec{}, fmt.Errorf("scene: unsupported forge type %q (want one of: %s)", spec.Type, strings.Join(ForgeTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(spec.Style))
	if style == "" {
		style = DefaultForgeStyle
	}
	lit := DefaultForgeLit
	if spec.Lit != nil {
		lit = *spec.Lit
	}
	palette, ok := frgResolvePalette(style, lit)
	if !ok {
		return frgResolvedSpec{}, fmt.Errorf("scene: unsupported forge style %q (want one of: %s)", spec.Style, strings.Join(ForgeStyles(), ", "))
	}

	defW, defD, defH := frgDefaultDims(assetType)
	w := spec.Width
	if w == 0 {
		w = defW
	} else if !frgIsPositiveFinite(w) {
		return frgResolvedSpec{}, fmt.Errorf("scene: forge width must be positive, got %v", spec.Width)
	}
	d := spec.Depth
	if d == 0 {
		d = defD
	} else if !frgIsPositiveFinite(d) {
		return frgResolvedSpec{}, fmt.Errorf("scene: forge depth must be positive, got %v", spec.Depth)
	}
	h := spec.Height
	if h == 0 {
		h = defH
	} else if !frgIsPositiveFinite(h) {
		return frgResolvedSpec{}, fmt.Errorf("scene: forge height must be positive, got %v", spec.Height)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultForgeSeed
	}

	return frgResolvedSpec{
		assetType: assetType,
		style:     style,
		lit:       lit,
		width:     w,
		depth:     d,
		height:    h,
		seed:      seed,
		palette:   palette,
	}, nil
}

// frgRNG is a deterministic xorshift64* PRNG for forge prop variation.
type frgRNG struct {
	state uint64
}

func frgNewRNG(seed int64) *frgRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xfeedfacecafebeef
	}
	return &frgRNG{state: s}
}

func (r *frgRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *frgRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *frgRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

// frgMeshBuilder accumulates indexed triangle geometry with clean world-scale UVs and unit normals.
type frgMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func frgNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func frgCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func frgSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func frgAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func frgScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func frgTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *frgMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *frgMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := frgNormalize3(n)
	i0 := b.AddVertex(p0, nn, frgTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, frgTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, frgTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *frgMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := frgNormalize3(n)
	i0 := b.AddVertex(p0, nn, frgTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, frgTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, frgTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, frgTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

// addBox emits an axis-aligned closed box [x0,x1] x [y0,y1] x [z0,z1].
func (b *frgMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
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
func (b *frgMeshBuilder) AddRotatedBoxY(cx, cz, sx, sz, y0, y1, yawRad float64) {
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

// addTaperedBox emits a closed frustum box centered at (cx, cz) from y0 (sx0, sz0) to y1 (sx1, sz1).
func (b *frgMeshBuilder) AddTaperedBox(cx, cz, y0, y1, sx0, sz0, sx1, sz1 float64) {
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
	nF := frgCross3(frgSub3(b11, b01), frgSub3(t01, b01))
	b.AddQuad(b01, b11, t11, t01, nF)
	nB := frgCross3(frgSub3(b00, b10), frgSub3(t10, b10))
	b.AddQuad(b10, b00, t00, t10, nB)
	nR := frgCross3(frgSub3(b10, b11), frgSub3(t11, b11))
	b.AddQuad(b11, b10, t10, t11, nR)
	nL := frgCross3(frgSub3(b01, b00), frgSub3(t00, b00))
	b.AddQuad(b00, b01, t01, t00, nL)
}

// addCylinderY emits a closed vertical cylinder or frustum along Y from y0 (rBot) to y1 (rTop).
func (b *frgMeshBuilder) AddCylinderY(cx, cz, y0, y1, rBot, rTop float64, segs int) {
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

// addStrut emits a closed cylindrical tube/rod between arbitrary 3D points p0 and p1.
func (b *frgMeshBuilder) AddStrut(p0, p1 [3]float64, r float64, segs int) {
	b.AddFrustum(p0, p1, r, r, segs)
}

// addFrustum emits a closed frustum tube between arbitrary 3D points p0 (r0) and p1 (r1).
func (b *frgMeshBuilder) AddFrustum(p0, p1 [3]float64, r0, r1 float64, segs int) {
	if (r0 <= 1e-7 && r1 <= 1e-7) || segs < 3 {
		return
	}
	axis := frgSub3(p1, p0)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length <= 1e-7 {
		return
	}
	dir := frgScale3(axis, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := frgNormalize3(frgCross3(up, dir))
	v := frgNormalize3(frgCross3(dir, u))

	dr := r0 - r1
	slopeLen := math.Hypot(length, dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)

		dir0 := frgAdd3(frgScale3(u, math.Cos(a0)), frgScale3(v, math.Sin(a0)))
		dir1 := frgAdd3(frgScale3(u, math.Cos(a1)), frgScale3(v, math.Sin(a1)))
		dirM := frgAdd3(frgScale3(u, math.Cos(am)), frgScale3(v, math.Sin(am)))

		q0 := frgAdd3(p0, frgScale3(dir0, r0))
		q1 := frgAdd3(p0, frgScale3(dir1, r0))
		t0 := frgAdd3(p1, frgScale3(dir0, r1))
		t1 := frgAdd3(p1, frgScale3(dir1, r1))

		nSide := frgNormalize3(frgAdd3(frgScale3(dirM, nRadial), frgScale3(dir, nAxial)))
		if r1 <= 1e-6 {
			b.AddTri(q0, q1, p1, nSide)
		} else if r0 <= 1e-6 {
			b.AddTri(p0, t1, t0, nSide)
		} else {
			b.AddQuad(q0, q1, t1, t0, nSide)
		}
		if r0 > 1e-6 {
			b.AddTri(p0, q1, q0, frgScale3(dir, -1))
		}
		if r1 > 1e-6 {
			b.AddTri(p1, t0, t1, dir)
		}
	}
}

// addEllipsoid emits a closed ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func (b *frgMeshBuilder) AddEllipsoid(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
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
				n := frgCross3(frgSub3(p11, p00), frgSub3(p10, p00))
				b.AddTri(p00, p11, p10, n)
			} else if r == rings-1 {
				n := frgCross3(frgSub3(p01, p00), frgSub3(p10, p00))
				b.AddTri(p00, p01, p10, n)
			} else {
				n := frgCross3(frgSub3(p01, p00), frgSub3(p10, p00))
				b.AddQuad(p00, p01, p11, p10, n)
			}
		}
	}
}

type frgBuilders struct {
	forgeStone     frgMeshBuilder
	brickMasonry   frgMeshBuilder
	charredOak     frgMeshBuilder
	forgedIron     frgMeshBuilder
	polishedSteel  frgMeshBuilder
	accentMetal    frgMeshBuilder
	forgeEmbers    frgMeshBuilder
	heatedMetal    frgMeshBuilder
	bellowsLeather frgMeshBuilder
	sandstoneWheel frgMeshBuilder
	quenchWater    frgMeshBuilder
}

// BuildForge generates a deterministic, ground-aligned (Y=0) procedural medieval blacksmith
// forge, anvil, tool, armor stand, or smithy workshop diorama with distinct PBR materials,
// clean UVs, outward unit normals, and glTF tangents.
func BuildForge(spec ForgeSpec) (*sceneclothedit1.Scene, ForgeStats, error) {
	norm, err := frgResolveSpec(spec)
	if err != nil {
		return nil, ForgeStats{}, err
	}

	rng := frgNewRNG(norm.seed)
	var fb frgBuilders

	switch norm.assetType {
	case ForgeTypeStoneHearth:
		frgBuildStoneHearth(&fb, norm.width, norm.depth, norm.height, rng)
	case ForgeTypeAnvilBlock:
		frgBuildAnvilBlock(&fb, norm.width, norm.depth, norm.height, rng)
	case ForgeTypeQuenchTrough:
		frgBuildQuenchTrough(&fb, norm.width, norm.depth, norm.height, rng)
	case ForgeTypeGrindstone:
		frgBuildGrindstone(&fb, norm.width, norm.depth, norm.height, rng)
	case ForgeTypeBellows:
		frgBuildBellows(&fb, norm.width, norm.depth, norm.height, rng)
	case ForgeTypeWorkbench:
		frgBuildWorkbench(&fb, norm.width, norm.depth, norm.height, rng)
	case ForgeTypeArmorStand:
		frgBuildArmorStand(&fb, norm.width, norm.depth, norm.height, rng)
	case ForgeTypeSmithyShop:
		frgBuildSmithyShop(&fb, norm.width, norm.depth, norm.height, rng)
	}

	type frgSlot struct {
		name    string
		builder *frgMeshBuilder
		mat     frgMatDef
	}
	pal := norm.palette
	slots := []frgSlot{
		{name: "forge_stone", builder: &fb.forgeStone, mat: pal.forgeStone},
		{name: "brick_masonry", builder: &fb.brickMasonry, mat: pal.brickMasonry},
		{name: "charred_oak", builder: &fb.charredOak, mat: pal.charredOak},
		{name: "forged_iron", builder: &fb.forgedIron, mat: pal.forgedIron},
		{name: "polished_steel", builder: &fb.polishedSteel, mat: pal.polishedSteel},
		{name: "accent_metal", builder: &fb.accentMetal, mat: pal.accentMetal},
		{name: "forge_embers", builder: &fb.forgeEmbers, mat: pal.forgeEmbers},
		{name: "heated_metal", builder: &fb.heatedMetal, mat: pal.heatedMetal},
		{name: "bellows_leather", builder: &fb.bellowsLeather, mat: pal.bellowsLeather},
		{name: "sandstone_wheel", builder: &fb.sandstoneWheel, mat: pal.sandstoneWheel},
		{name: "quench_water", builder: &fb.quenchWater, mat: pal.quenchWater},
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
			Indices:   sl.builder.Idx,
		})
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, ForgeStats{}, fmt.Errorf("scene: forge %s %s tangents: %w", norm.assetType, sl.name, err)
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
		return nil, ForgeStats{}, fmt.Errorf("scene: forge %q produced no geometry", norm.assetType)
	}

	nodeName := "forge_" + strings.ReplaceAll(norm.assetType, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, ForgeStats{}, err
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
	stats := ForgeStats{
		Type:        norm.assetType,
		Style:       norm.style,
		Lit:         norm.lit,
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

// BuildForgeSceneDoc constructs and validates a companion NSGo Game v4 .scene.yaml
// showcasing the generated blacksmith forge asset with warm forge-fire lighting & hero framing.
func BuildForgeSceneDoc(stats ForgeStats, modelPath string) (*sceneformat.SceneDoc, []byte, error) {
	if strings.TrimSpace(modelPath) == "" {
		return nil, nil, fmt.Errorf("scene: forge scene model path cannot be empty")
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

	// Primary 3/4 blacksmith hero camera.
	camDist := radius * 2.65
	camX := cx + camDist*0.62
	camY := cy + radius*0.50
	camZ := cz + camDist*0.78
	camPitch, camYaw := LookAtEuler(camX, camY, camZ, cx, cy, cz)

	// Secondary elevated workshop overview camera.
	ovX := cx - camDist*0.68
	ovY := cy + radius*1.26
	ovZ := cz + camDist*0.66
	ovPitch, ovYaw := LookAtEuler(ovX, ovY, ovZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(math.Max(150, camDist*14))

	// Warm forge-fire lighting rig when lit, cooler steel-daylight rig when unlit.
	keyColor := "#ff9c4c"
	fillColor := "#ff6c24"
	rimColor := "#7a98c4"
	ambColor := "#a8744e"
	keyInt := float32(2.8)
	fillInt := float32(1.5)
	rimInt := float32(0.95)
	ambInt := float32(0.26)
	iblInt := float32(0.45)
	expVal := float32(1.06)
	if !stats.Lit {
		keyColor = "#d8e0ec"
		fillColor = "#9aa8ba"
		rimColor = "#6c84a6"
		ambColor = "#7a828c"
		keyInt = float32(2.2)
		fillInt = float32(1.0)
		rimInt = float32(0.85)
		ambInt = float32(0.32)
	}

	keyPos := [3]float64{cx + radius*2.7, cy + radius*3.0, cz + radius*2.5}
	keyPitch, keyYaw := LookAtEuler(keyPos[0], keyPos[1], keyPos[2], cx, cy, cz)

	fillPos := [3]float64{cx - radius*2.5, cy + radius*1.4, cz + radius*2.1}
	fillPitch, fillYaw := LookAtEuler(fillPos[0], fillPos[1], fillPos[2], cx, cy, cz)

	rimPos := [3]float64{cx - radius*1.9, cy + radius*2.7, cz - radius*3.1}
	rimPitch, rimYaw := LookAtEuler(rimPos[0], rimPos[1], rimPos[2], cx, cy, cz)

	assetID := "forge_" + strings.ReplaceAll(stats.Type, "-", "_")
	title := "Blacksmith Forge " + strings.ToUpper(stats.Type[:1]) + stats.Type[1:]

	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    title,
		Environment: &sceneformat.EnvironmentDoc{
			Sky: &sceneformat.SkyDoc{
				Kind:    sceneformat.SkyGradient,
				Zenith:  "#121010",
				Horizon: "#2e1f16",
				Ground:  "#16100c",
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
						Name: "Forge Hero Camera",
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
						Name: "Forge Overview Camera",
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
						ID:   "forge_fire_key",
						Name: "Forge Fire Key Light",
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
						ID:   "ember_fill",
						Name: "Ember Bounce Fill",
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
						ID:   "steel_rim",
						Name: "Workshop Cool Rim",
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
						Groups: []string{"forge", stats.Type, stats.Style},
						Model:  modelPath,
					},
				},
			},
		},
	}

	if err := sceneformat.Validate(doc); err != nil {
		return nil, nil, fmt.Errorf("scene: validate forge scene: %w", err)
	}
	yamlBytes, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, nil, fmt.Errorf("scene: encode forge scene: %w", err)
	}
	return doc, yamlBytes, nil
}

// ============================================================================
// Shared Blacksmith Sub-Prop Helpers
// ============================================================================

// frgAddHammer places a resting blacksmith cross-peen hammer on horizontal surface y.
func frgAddHammer(fb *frgBuilders, cx, y, cz, scale, yaw float64) {
	c, s := math.Cos(yaw), math.Sin(yaw)
	pt := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{cx + lx*c + lz*s, y + ly, cz - lx*s + lz*c}
	}
	handleLen := 0.34 * scale
	handleR := 0.016 * scale
	headY := 0.032 * scale
	// Oak shaft lying along local -X to +X.
	fb.charredOak.AddStrut(pt(-handleLen*0.68, headY, 0), pt(handleLen*0.32, headY, 0), handleR, 8)
	// Forged iron head block & polished steel striking face.
	fb.forgedIron.AddRotatedBoxY(cx+handleLen*0.24*c, cz-handleLen*0.24*s, 0.055*scale, 0.115*scale, y, y+headY*2.0, yaw)
	fb.polishedSteel.AddRotatedBoxY(cx+handleLen*0.24*c+0.055*scale*s, cz-handleLen*0.24*s+0.055*scale*c, 0.048*scale, 0.022*scale, y+0.004*scale, y+headY*1.85, yaw)
}

// frgAddTongs places a pair of long forged-iron smithing tongs between base and tip.
func frgAddTongs(fb *frgBuilders, p0, p1 [3]float64) {
	axis := frgSub3(p1, p0)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < 0.05 {
		return
	}
	dir := frgScale3(axis, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.9 {
		up = [3]float64{1, 0, 0}
	}
	side := frgNormalize3(frgCross3(up, dir))
	pivot := frgAdd3(p0, frgScale3(axis, 0.78))
	// Twin scissor reins meeting at the pivot.
	fb.forgedIron.AddStrut(frgAdd3(p0, frgScale3(side, 0.024)), pivot, 0.009, 6)
	fb.forgedIron.AddStrut(frgAdd3(p0, frgScale3(side, -0.024)), pivot, 0.009, 6)
	// Pivot rivet.
	fb.accentMetal.AddEllipsoid(pivot[0], pivot[1], pivot[2], 0.016, 0.016, 0.016, 4, 6)
	// Curved gripping jaws beyond pivot.
	jawMid1 := frgAdd3(frgAdd3(pivot, frgScale3(axis, 0.12)), frgScale3(side, 0.022))
	jawMid2 := frgAdd3(frgAdd3(pivot, frgScale3(axis, 0.12)), frgScale3(side, -0.022))
	tip1 := frgAdd3(p1, frgScale3(side, 0.010))
	tip2 := frgAdd3(p1, frgScale3(side, -0.010))
	fb.forgedIron.AddStrut(pivot, jawMid1, 0.010, 6)
	fb.forgedIron.AddStrut(jawMid1, tip1, 0.009, 6)
	fb.forgedIron.AddStrut(pivot, jawMid2, 0.010, 6)
	fb.forgedIron.AddStrut(jawMid2, tip2, 0.009, 6)
}

// frgAddIngot places a trapezoidal forged metal bar ingot resting on y.
func frgAddIngot(b *frgMeshBuilder, cx, y, cz, length, width, height, yaw float64) {
	// Approximate beveled ingot with lower main body + narrower top crown.
	b.AddRotatedBoxY(cx, cz, length, width, y, y+height*0.62, yaw)
	b.AddRotatedBoxY(cx, cz, length*0.86, width*0.76, y+height*0.62, y+height, yaw)
}

// frgAddHorseshoe places a U-shaped forged iron horseshoe flat on surface y.
func frgAddHorseshoe(fb *frgBuilders, cx, y, cz, radius, yaw float64) {
	segs := 7
	thick := radius * 0.24
	h := 0.012
	for i := range segs {
		a0 := -math.Pi*0.72 + (math.Pi*1.44)*float64(i)/float64(segs) + yaw
		a1 := -math.Pi*0.72 + (math.Pi*1.44)*float64(i+1)/float64(segs) + yaw
		p0 := [3]float64{cx + radius*math.Cos(a0), y + h*0.5, cz + radius*math.Sin(a0)}
		p1 := [3]float64{cx + radius*math.Cos(a1), y + h*0.5, cz + radius*math.Sin(a1)}
		fb.forgedIron.AddStrut(p0, p1, thick*0.5, 6)
	}
}

// frgMergeBuilders translates and optionally Y-rotates src into dst.
func frgMergeBuilders(dst, src *frgBuilders, ox, oy, oz, yawRad float64) {
	c, s := math.Cos(yawRad), math.Sin(yawRad)
	mergeOne := func(d, sr *frgMeshBuilder) {
		base := uint32(len(d.Pos))
		for i := range sr.Pos {
			p := sr.Pos[i]
			n := sr.Nrm[i]
			px := float64(p.X)*c + float64(p.Z)*s + ox
			py := float64(p.Y) + oy
			pz := -float64(p.X)*s + float64(p.Z)*c + oz
			nx := float64(n.X)*c + float64(n.Z)*s
			ny := float64(n.Y)
			nz := -float64(n.X)*s + float64(n.Z)*c
			d.Pos = append(d.Pos, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
			d.Nrm = append(d.Nrm, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
			d.Uv = append(d.Uv, sr.Uv[i])
		}
		for _, idx := range sr.Idx {
			d.Idx = append(d.Idx, base+idx)
		}
	}
	mergeOne(&dst.forgeStone, &src.forgeStone)
	mergeOne(&dst.brickMasonry, &src.brickMasonry)
	mergeOne(&dst.charredOak, &src.charredOak)
	mergeOne(&dst.forgedIron, &src.forgedIron)
	mergeOne(&dst.polishedSteel, &src.polishedSteel)
	mergeOne(&dst.accentMetal, &src.accentMetal)
	mergeOne(&dst.forgeEmbers, &src.forgeEmbers)
	mergeOne(&dst.heatedMetal, &src.heatedMetal)
	mergeOne(&dst.bellowsLeather, &src.bellowsLeather)
	mergeOne(&dst.sandstoneWheel, &src.sandstoneWheel)
	mergeOne(&dst.quenchWater, &src.quenchWater)
}

// ============================================================================
// Preset 1: stone-hearth (stone & brick blacksmith forge hearth with hood & bellows)
// ============================================================================

func frgBuildStoneHearth(fb *frgBuilders, w, d, h float64, rng *frgRNG) {
	// Reserve left strip for attached side bellows if width allows.
	hearthW := w * 0.74
	bellowsZone := w - hearthW
	hx0 := -w*0.5 + bellowsZone*0.65
	hx1 := hx0 + hearthW
	hcx := 0.5 * (hx0 + hx1)
	hd := d * 0.5

	tableH := min(h*0.32, 0.94)
	if tableH < 0.55 {
		tableH = 0.55
	}
	hoodBaseY := min(h*0.58, tableH+0.78)
	if hoodBaseY < tableH+0.45 {
		hoodBaseY = tableH + 0.45
	}
	hoodTopY := min(h*0.84, hoodBaseY+0.88)
	if hoodTopY < hoodBaseY+0.35 {
		hoodTopY = hoodBaseY + 0.35
	}

	// Stepped stone foundation plinth resting on Y=0.
	fb.forgeStone.AddBox(hx0-0.06, hx1+0.06, 0, 0.14, -hd-0.04, hd+0.04)

	// Lower masonry base piers flanking an arched coal-storage alcove.
	pierW := hearthW * 0.28
	fb.forgeStone.AddBox(hx0, hx0+pierW, 0.14, tableH-0.08, -hd, hd)
	fb.forgeStone.AddBox(hx1-pierW, hx1, 0.14, tableH-0.08, -hd, hd)
	// Back wall of lower base.
	fb.forgeStone.AddBox(hx0+pierW, hx1-pierW, 0.14, tableH-0.08, -hd, -hd+d*0.30)
	// Arched voussoir stones spanning the lower coal alcove.
	alcoveSpan := hearthW - 2*pierW
	archR := alcoveSpan * 0.48
	archCY := tableH - 0.14 - archR*0.42
	if archCY < 0.24 {
		archCY = 0.24
	}
	for i := range 7 {
		ang := math.Pi * (0.12 + 0.76*float64(i)/6.0)
		vx := hcx + math.Cos(ang)*archR
		vy := archCY + math.Sin(ang)*archR*0.55
		fb.brickMasonry.AddBox(vx-0.075, vx+0.075, vy-0.055, vy+0.055, hd-0.18, hd+0.02)
	}
	// Stored coal chunks inside lower alcove.
	for range 8 {
		cx := hcx + rng.RangeF(-alcoveSpan*0.34, alcoveSpan*0.34)
		cz := rng.RangeF(-hd+d*0.36, hd-0.14)
		r := rng.RangeF(0.055, 0.095)
		fb.forgeStone.AddEllipsoid(cx, 0.14+r*0.65, cz, r*1.1, r*0.75, r, 4, 6)
	}

	// Heavy hearth table slab (firebrick top & dressed stone edge).
	fb.forgeStone.AddBox(hx0-0.04, hx1+0.04, tableH-0.08, tableH, -hd-0.03, hd+0.05)
	fb.brickMasonry.AddBox(hx0+0.06, hx1-0.06, tableH, tableH+0.04, -hd+0.08, hd-0.06)

	// Corner masonry quoins & stone blocks along the hearth base.
	for row := range 3 {
		ry0 := 0.16 + float64(row)*(tableH-0.26)/3.0
		ry1 := ry0 + 0.14
		fb.forgeStone.AddBox(hx0-0.02, hx0+0.14, ry0, ry1, hd-0.12, hd+0.02)
		fb.forgeStone.AddBox(hx1-0.14, hx1+0.02, ry0, ry1, hd-0.12, hd+0.02)
	}

	// Raised firebrick & stone curb enclosing the coal pit on back, left, and right.
	curbH := 0.16
	fb.brickMasonry.AddBox(hx0+0.04, hx1-0.04, tableH+0.04, tableH+curbH, -hd+0.04, -hd+0.26)
	fb.brickMasonry.AddBox(hx0+0.04, hx0+0.22, tableH+0.04, tableH+curbH, -hd+0.26, hd-0.18)
	fb.brickMasonry.AddBox(hx1-0.22, hx1-0.04, tableH+0.04, tableH+curbH, -hd+0.26, hd-0.18)
	// Low front brick lip holding embers in the pit.
	fb.brickMasonry.AddBox(hx0+0.22, hx1-0.22, tableH+0.04, tableH+0.11, hd-0.22, hd-0.10)

	// Glowing coal & ember mound filling the central fire pit.
	pitW := hearthW - 0.52
	pitD := d - 0.56
	pitCZ := 0.04
	fb.forgeEmbers.AddEllipsoid(hcx, tableH+0.10, pitCZ, pitW*0.44, 0.11, pitD*0.42, 6, 12)
	for range 16 {
		ex := hcx + rng.RangeF(-pitW*0.36, pitW*0.36)
		ez := pitCZ + rng.RangeF(-pitD*0.34, pitD*0.34)
		er := rng.RangeF(0.045, 0.088)
		fb.forgeEmbers.AddEllipsoid(ex, tableH+0.13+rng.RangeF(0, 0.05), ez, er*1.15, er*0.72, er, 4, 7)
	}
	// Glowing white-hot steel billet heating inside the ember bed.
	fb.heatedMetal.AddRotatedBoxY(hcx+0.06, pitCZ+0.14, 0.36, 0.055, tableH+0.14, tableH+0.185, 0.32)
	fb.forgedIron.AddStrut([3]float64{hcx + 0.18, tableH + 0.165, pitCZ + 0.20}, [3]float64{hcx + 0.42, tableH + 0.12, hd + 0.02}, 0.012, 6)

	// Back masonry fireback & side hood support pillars.
	fb.forgeStone.AddBox(hx0, hx1, tableH, hoodBaseY, -hd, -hd+0.24)
	fb.forgeStone.AddBox(hx0, hx0+0.22, tableH, hoodBaseY, -hd+0.24, hd-0.28)
	fb.forgeStone.AddBox(hx1-0.22, hx1, tableH, hoodBaseY, -hd+0.24, hd-0.28)
	// Forged iron hood lintel beam & decorative rivets.
	fb.forgedIron.AddBox(hx0-0.03, hx1+0.03, hoodBaseY-0.06, hoodBaseY+0.03, hd-0.24, hd+0.06)
	for i := range 5 {
		rx := hx0 + 0.12 + float64(i)*(hearthW-0.24)/4.0
		fb.accentMetal.AddEllipsoid(rx, hoodBaseY-0.015, hd+0.062, 0.020, 0.020, 0.014, 4, 6)
	}

	// Overhanging tapered stone chimney hood.
	fb.forgeStone.AddBox(hx0-0.06, hx1+0.06, hoodBaseY, hoodBaseY+0.10, -hd-0.02, hd+0.08)
	fb.forgeStone.AddTaperedBox(hcx, -0.06, hoodBaseY+0.10, hoodTopY, hearthW+0.08, d*0.92, hearthW*0.48, d*0.46)
	// Iron reinforcement bands around the hood & flue.
	fb.forgedIron.AddTaperedBox(hcx, -0.06, hoodBaseY+0.34, hoodBaseY+0.40, hearthW*0.94, d*0.80, hearthW*0.88, d*0.75)
	// Upper stone chimney flue & crown cap reaching full height h.
	flueW := hearthW * 0.44
	flueD := d * 0.42
	fb.forgeStone.AddBox(hcx-flueW*0.5, hcx+flueW*0.5, hoodTopY, h-0.10, -0.06-flueD*0.5, -0.06+flueD*0.5)
	fb.forgeStone.AddBox(hcx-flueW*0.56, hcx+flueW*0.56, h-0.10, h, -0.06-flueD*0.56, -0.06+flueD*0.56)

	// Right-side forged iron tool rack holding poker and tongs.
	rackX := hx1 + 0.05
	fb.forgedIron.AddBox(hx1, rackX+0.04, tableH+0.26, tableH+0.30, -0.24, 0.24)
	// Iron poker hanging on rack.
	fb.forgedIron.AddStrut([3]float64{rackX + 0.02, tableH + 0.28, -0.10}, [3]float64{rackX + 0.02, 0.14, -0.10}, 0.012, 6)
	fb.forgedIron.AddStrut([3]float64{rackX + 0.02, 0.18, -0.10}, [3]float64{rackX + 0.02, 0.12, -0.01}, 0.011, 6)
	// Hanging tongs on rack.
	frgAddTongs(fb, [3]float64{rackX + 0.03, tableH + 0.28, 0.10}, [3]float64{rackX + 0.03, 0.18, 0.10})

	// Attached leather & oak bellows on the left feeding an iron/brass tuyere into the fire pit.
	belX := hx0 - bellowsZone*0.50
	belY := tableH * 0.78
	// Timber bellows support post grounded at Y=0.
	fb.charredOak.AddBox(belX-0.06, belX+0.06, 0, belY, -0.12, 0.12)
	fb.charredOak.AddBox(belX-0.18, belX+0.18, 0, 0.07, -0.22, 0.22)
	// Lower & upper wooden bellows paddles.
	fb.charredOak.AddTaperedBox(belX, 0, belY, belY+0.04, 0.44, 0.44, 0.44, 0.44)
	fb.charredOak.AddTaperedBox(belX, 0, belY+0.22, belY+0.26, 0.44, 0.44, 0.44, 0.44)
	// Pleated leather chamber.
	fb.bellowsLeather.AddTaperedBox(belX, 0, belY+0.04, belY+0.13, 0.40, 0.40, 0.34, 0.34)
	fb.bellowsLeather.AddTaperedBox(belX, 0, belY+0.13, belY+0.22, 0.34, 0.34, 0.40, 0.40)
	// Brass nozzle / tuyere pipe feeding through the left hearth wall into the coals.
	fb.accentMetal.AddFrustum([3]float64{belX + 0.20, belY + 0.13, 0}, [3]float64{hx0 + 0.18, tableH + 0.08, 0}, 0.055, 0.030, 10)
	// Overhead wooden pump lever.
	fb.charredOak.AddStrut([3]float64{belX - 0.18, belY + 0.46, 0}, [3]float64{belX + 0.22, belY + 0.62, 0}, 0.022, 8)
	fb.forgedIron.AddStrut([3]float64{belX - 0.02, belY + 0.26, 0}, [3]float64{belX - 0.02, belY + 0.52, 0}, 0.012, 6)
}

// ============================================================================
// Preset 2: anvil-block (horned forged-iron anvil on iron-banded oak stump)
// ============================================================================

func frgBuildAnvilBlock(fb *frgBuilders, w, d, h float64, rng *frgRNG) {
	stumpH := h * 0.60
	anvilH := h - stumpH
	stumpR := min(w, d) * 0.42
	if stumpR < 0.20 {
		stumpR = 0.20
	}

	// Thick weathered oak tree-stump block with slight flared base resting on Y=0.
	fb.charredOak.AddCylinderY(0, 0, 0, stumpH*0.20, stumpR*1.12, stumpR*1.02, 16)
	fb.charredOak.AddCylinderY(0, 0, stumpH*0.20, stumpH, stumpR*1.02, stumpR*0.95, 16)
	// Subtle organic bark ridges around the stump circumference.
	for i := range 6 {
		ang := float64(i)*math.Pi/3.0 + rng.RangeF(-0.15, 0.15)
		rx := math.Cos(ang) * stumpR * 0.96
		rz := math.Sin(ang) * stumpR * 0.96
		fb.charredOak.AddCylinderY(rx, rz, 0, stumpH*0.22, 0.055, 0.025, 6)
	}

	// Dual heavy forged-iron hoop bands & brass/iron rivets clamping the oak stump.
	for _, frac := range []float64{0.26, 0.78} {
		by0 := stumpH * frac
		by1 := by0 + 0.052
		rBand := stumpR*(1.02-0.07*frac) + 0.012
		fb.forgedIron.AddCylinderY(0, 0, by0, by1, rBand, rBand, 18)
		for ri := range 8 {
			ang := 2.0 * math.Pi * float64(ri) / 8.0
			fb.accentMetal.AddEllipsoid(math.Cos(ang)*(rBand+0.008), 0.5*(by0+by1), math.Sin(ang)*(rBand+0.008), 0.012, 0.012, 0.012, 4, 6)
		}
	}

	// Classic horned forged-iron blacksmith anvil mounted atop the stump.
	anvilLen := min(w*0.86, 0.88)
	anvilW := min(d*0.38, 0.24)
	if anvilW < 0.14 {
		anvilW = 0.14
	}
	baseY := stumpH
	footH := anvilH * 0.26
	waistH := anvilH * 0.36
	faceY0 := baseY + footH + waistH
	faceY1 := h

	// Spread anvil base feet with mounting iron spikes.
	fb.forgedIron.AddTaperedBox(-anvilLen*0.04, 0, baseY, baseY+footH, anvilLen*0.54, anvilW*1.32, anvilLen*0.42, anvilW*0.92)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fb.forgedIron.AddBox(
				-anvilLen*0.04+sx*anvilLen*0.24-0.025,
				-anvilLen*0.04+sx*anvilLen*0.24+0.025,
				baseY-0.02, baseY+0.05,
				sz*anvilW*0.58-0.02, sz*anvilW*0.58+0.02,
			)
		}
	}
	// Tapered hourglass waist.
	fb.forgedIron.AddTaperedBox(-anvilLen*0.04, 0, baseY+footH, faceY0, anvilLen*0.36, anvilW*0.74, anvilLen*0.44, anvilW*0.88)
	// Upper anvil body & heel extending to -X.
	fb.forgedIron.AddBox(-anvilLen*0.48, anvilLen*0.18, faceY0, faceY1-0.035, -anvilW*0.50, anvilW*0.50)
	// Hardened polished-steel flat working face plate on top.
	fb.polishedSteel.AddBox(-anvilLen*0.48, anvilLen*0.18, faceY1-0.035, faceY1, -anvilW*0.51, anvilW*0.51)
	// Hardy hole & pritchel hole dark iron accents on the heel.
	fb.forgedIron.AddBox(-anvilLen*0.38, -anvilLen*0.32, faceY1-0.005, faceY1+0.004, -0.022, 0.022)
	fb.forgedIron.AddCylinderY(-anvilLen*0.26, 0, faceY1-0.005, faceY1+0.004, 0.012, 0.012, 8)

	// Step/table ledge transitioning into the tapered conical horn extending toward +X.
	fb.forgedIron.AddBox(anvilLen*0.18, anvilLen*0.26, faceY0+0.02, faceY1-0.022, -anvilW*0.38, anvilW*0.38)
	hornY := faceY0 + (faceY1-faceY0)*0.56
	fb.polishedSteel.AddFrustum(
		[3]float64{anvilLen * 0.24, hornY, 0},
		[3]float64{anvilLen * 0.56, hornY + 0.018, 0},
		anvilW*0.34, 0.016, 12,
	)

	// Resting smithing hammer perched across the stump rim.
	frgAddHammer(fb, -stumpR*0.32, stumpH, stumpR*0.54, 0.95, 0.35+rng.RangeF(-0.15, 0.15))

	// Glowing white-hot forged blade blank / steel ingot resting diagonally on the anvil face.
	fb.heatedMetal.AddRotatedBoxY(-anvilLen*0.10, 0.01, anvilLen*0.36, 0.052, faceY1, faceY1+0.022, 0.22)
	// Tapered blade tang & point on the glowing blank.
	fb.heatedMetal.AddRotatedBoxY(-anvilLen*0.10+0.18*math.Cos(0.22), 0.01-0.18*math.Sin(0.22), 0.08, 0.032, faceY1, faceY1+0.018, 0.22)
}

// ============================================================================
// Preset 3: quench-trough (oak-plank & iron-banded water quenching trough)
// ============================================================================

func frgBuildQuenchTrough(fb *frgBuilders, w, d, h float64, rng *frgRNG) {
	// Reserve right margin for the slag/ash bucket.
	troughW := w * 0.76
	tx0 := -w * 0.5
	tx1 := tx0 + troughW
	tcx := 0.5 * (tx0 + tx1)
	hd := d * 0.5

	legH := h * 0.30
	wallT := 0.065
	rimY := h

	// Four sturdy oak corner legs + lower tie stretchers resting on Y=0.
	legInsetX := 0.10
	legInsetZ := 0.08
	for _, lx := range []float64{tx0 + legInsetX, tx1 - legInsetX} {
		for _, lz := range []float64{-hd + legInsetZ, hd - legInsetZ} {
			fb.charredOak.AddBox(lx-0.05, lx+0.05, 0, legH+0.06, lz-0.05, lz+0.05)
		}
		// Side cross-skid.
		fb.charredOak.AddBox(lx-0.045, lx+0.045, 0.08, 0.15, -hd+0.04, hd-0.04)
	}
	// Longitudinal stretcher rail.
	fb.charredOak.AddBox(tx0+legInsetX, tx1-legInsetX, 0.10, 0.16, -0.04, 0.04)

	// Heavy oak-plank trough floor & 4 thick plank walls.
	fb.charredOak.AddBox(tx0, tx1, legH, legH+0.07, -hd, hd)
	// Front & back walls built as stacked horizontal oak planks with slight bevel gaps.
	plankRows := 3
	wallSpanY := rimY - (legH + 0.07)
	pH := wallSpanY / float64(plankRows)
	for r := range plankRows {
		py0 := legH + 0.07 + float64(r)*pH + 0.004
		py1 := legH + 0.07 + float64(r+1)*pH - 0.004
		fb.charredOak.AddBox(tx0, tx1, py0, py1, hd-wallT, hd)
		fb.charredOak.AddBox(tx0, tx1, py0, py1, -hd, -hd+wallT)
		fb.charredOak.AddBox(tx0, tx0+wallT, py0, py1, -hd+wallT, hd-wallT)
		fb.charredOak.AddBox(tx1-wallT, tx1, py0, py1, -hd+wallT, hd-wallT)
	}

	// Forged iron reinforcing bands wrapping the trough perimeter with corner rivets.
	for _, frac := range []float64{0.25, 0.78} {
		by0 := legH + 0.07 + wallSpanY*frac
		by1 := by0 + 0.042
		pad := 0.012
		fb.forgedIron.AddBox(tx0-pad, tx1+pad, by0, by1, hd, hd+pad)
		fb.forgedIron.AddBox(tx0-pad, tx1+pad, by0, by1, -hd-pad, -hd)
		fb.forgedIron.AddBox(tx0-pad, tx0, by0, by1, -hd-pad, hd+pad)
		fb.forgedIron.AddBox(tx1, tx1+pad, by0, by1, -hd-pad, hd+pad)
		for _, rx := range []float64{tx0 + 0.05, tx1 - 0.05} {
			fb.accentMetal.AddEllipsoid(rx, 0.5*(by0+by1), hd+pad+0.006, 0.012, 0.012, 0.010, 4, 6)
		}
	}

	// Dark reflective quenching water filling the interior basin.
	waterY := rimY - 0.085
	fb.quenchWater.AddBox(tx0+wallT-0.004, tx1-wallT+0.004, waterY-0.025, waterY, -hd+wallT-0.004, hd-wallT+0.004)
	// Subtle iron dip-bar resting across the trough rim.
	fb.forgedIron.AddStrut([3]float64{tcx - 0.14, rimY + 0.012, -hd - 0.03}, [3]float64{tcx - 0.14, rimY + 0.012, hd + 0.03}, 0.014, 8)

	// Leaning blacksmith tongs resting against the front-right rim.
	frgAddTongs(fb, [3]float64{tx1 - 0.18, 0.02, hd + 0.20}, [3]float64{tx1 - 0.14, rimY + 0.14, hd - 0.04})

	// Side oak-stave & iron-hooped slag bucket resting on Y=0.
	bktX := tx1 + (w-troughW)*0.56
	bktZ := 0.04
	bktR := min((w-troughW)*0.40, 0.16)
	bktH := min(h*0.42, 0.34)
	fb.charredOak.AddCylinderY(bktX, bktZ, 0, bktH, bktR*0.84, bktR, 12)
	fb.forgedIron.AddCylinderY(bktX, bktZ, bktH*0.22, bktH*0.32, bktR*0.90, bktR*0.92, 12)
	fb.forgedIron.AddCylinderY(bktX, bktZ, bktH*0.74, bktH*0.84, bktR*0.98, bktR*1.00, 12)
	// Wire bail handle arched over the bucket.
	fb.forgedIron.AddStrut([3]float64{bktX - bktR, bktH * 0.92, bktZ}, [3]float64{bktX, bktH + 0.14, bktZ}, 0.008, 6)
	fb.forgedIron.AddStrut([3]float64{bktX + bktR, bktH * 0.92, bktZ}, [3]float64{bktX, bktH + 0.14, bktZ}, 0.008, 6)
	// Iron slag & warm ember chunks inside the bucket.
	for range 5 {
		sx := bktX + rng.RangeF(-bktR*0.5, bktR*0.5)
		sz := bktZ + rng.RangeF(-bktR*0.5, bktR*0.5)
		sr := rng.RangeF(0.032, 0.052)
		fb.forgeStone.AddEllipsoid(sx, bktH-0.02, sz, sr, sr*0.7, sr, 4, 6)
	}
	fb.forgeEmbers.AddEllipsoid(bktX, bktH-0.01, bktZ, bktR*0.45, 0.035, bktR*0.45, 4, 7)
}

// ============================================================================
// Preset 4: grindstone (foot-treadle A-frame sharpening wheel & drip pan)
// ============================================================================

func frgBuildGrindstone(fb *frgBuilders, w, d, h float64, rng *frgRNG) {
	hw := w * 0.44
	hd := d * 0.46
	axleY := h * 0.68
	wheelR := min(h-axleY, min(d*0.42, 0.36))
	if wheelR < 0.20 {
		wheelR = 0.20
	}
	wheelThick := min(w*0.18, 0.14)

	// Heavy wooden A-frame uprights on left (-X) and right (+X) grounded at Y=0.
	frameX := wheelThick*0.5 + 0.14
	if frameX > hw-0.08 {
		frameX = hw - 0.08
	}
	for _, side := range []float64{-1, 1} {
		fx := side * frameX
		// Front & rear splayed A-frame legs meeting at the top axle journal block.
		fb.charredOak.AddStrut([3]float64{fx, 0, hd}, [3]float64{fx, axleY, 0.04}, 0.042, 6)
		fb.charredOak.AddStrut([3]float64{fx, 0, -hd}, [3]float64{fx, axleY, -0.04}, 0.042, 6)
		// Base floor runner connecting front and rear feet.
		fb.charredOak.AddBox(fx-0.042, fx+0.042, 0, 0.075, -hd-0.04, hd+0.04)
		// Horizontal mid-height rail & top journal cap block.
		fb.charredOak.AddBox(fx-0.038, fx+0.038, axleY*0.44, axleY*0.52, -hd*0.64, hd*0.64)
		fb.charredOak.AddBox(fx-0.050, fx+0.050, axleY-0.055, axleY+0.055, -0.09, 0.09)
		// Forged iron axle bearing pillow block.
		fb.forgedIron.AddBox(fx-0.055, fx+0.055, axleY-0.035, axleY+0.045, -0.055, 0.055)
	}
	// Cross-tie beams linking left and right A-frames.
	fb.charredOak.AddBox(-frameX, frameX, 0.02, 0.08, -hd+0.04, -hd+0.12)
	fb.charredOak.AddBox(-frameX, frameX, 0.02, 0.08, hd-0.12, hd-0.04)
	fb.charredOak.AddBox(-frameX, frameX, axleY*0.44, axleY*0.51, -hd*0.58, -hd*0.48)

	// Large circular sandstone grinding wheel rotating around the X axis.
	fb.sandstoneWheel.AddFrustum(
		[3]float64{-wheelThick * 0.5, axleY, 0},
		[3]float64{wheelThick * 0.5, axleY, 0},
		wheelR, wheelR, 28,
	)
	// Iron hub flanges & brass axle washers on both faces of the stone wheel.
	fb.forgedIron.AddFrustum(
		[3]float64{-wheelThick*0.5 - 0.022, axleY, 0},
		[3]float64{wheelThick*0.5 + 0.022, axleY, 0},
		wheelR*0.24, wheelR*0.24, 14,
	)
	fb.accentMetal.AddFrustum(
		[3]float64{-wheelThick*0.5 - 0.032, axleY, 0},
		[3]float64{wheelThick*0.5 + 0.032, axleY, 0},
		wheelR*0.14, wheelR*0.14, 12,
	)

	// Forged iron axle shaft & offset hand/treadle crank on +X side.
	crankX := frameX + 0.14
	fb.forgedIron.AddStrut([3]float64{-frameX - 0.10, axleY, 0}, [3]float64{crankX, axleY, 0}, 0.022, 10)
	crankDrop := 0.14
	fb.forgedIron.AddStrut([3]float64{crankX, axleY, 0}, [3]float64{crankX, axleY - crankDrop, 0.04}, 0.018, 8)
	// Wooden crank handle grip extending outward.
	fb.charredOak.AddStrut([3]float64{crankX, axleY - crankDrop, 0.04}, [3]float64{crankX + 0.14, axleY - crankDrop, 0.04}, 0.022, 8)

	// Foot treadle pedal & iron connecting rod linked to the crank.
	treadleY0 := 0.08
	treadleY1 := 0.22
	fb.charredOak.AddStrut([3]float64{0, treadleY0, -hd + 0.08}, [3]float64{0, treadleY1, hd + 0.04}, 0.032, 6)
	fb.charredOak.AddRotatedBoxY(0, hd*0.62, 0.24, 0.12, treadleY1-0.02, treadleY1+0.025, 0)
	fb.forgedIron.AddStrut([3]float64{0.10, treadleY1, hd * 0.40}, [3]float64{crankX, axleY - crankDrop, 0.04}, 0.012, 6)

	// Suspended wooden water drip pan beneath the grinding wheel.
	panW := wheelThick + 0.14
	panD := wheelR * 1.45
	panY0 := axleY - wheelR - 0.12
	if panY0 < 0.24 {
		panY0 = 0.24
	}
	panY1 := panY0 + 0.11
	fb.charredOak.AddBox(-panW*0.5, panW*0.5, panY0, panY0+0.025, -panD*0.5, panD*0.5)
	fb.charredOak.AddBox(-panW*0.5, panW*0.5, panY0, panY1, panD*0.5-0.025, panD*0.5)
	fb.charredOak.AddBox(-panW*0.5, panW*0.5, panY0, panY1, -panD*0.5, -panD*0.5+0.025)
	fb.charredOak.AddBox(-panW*0.5, -panW*0.5+0.025, panY0, panY1, -panD*0.5, panD*0.5)
	fb.charredOak.AddBox(panW*0.5-0.025, panW*0.5, panY0, panY1, -panD*0.5, panD*0.5)
	// Water inside drip pan.
	fb.quenchWater.AddBox(-panW*0.5+0.025, panW*0.5-0.025, panY1-0.035, panY1-0.015, -panD*0.5+0.025, panD*0.5-0.025)

	// Tool rest bar in front of the wheel + resting forged blade being sharpened.
	restZ := wheelR + 0.06
	fb.forgedIron.AddBox(-frameX, frameX, axleY-0.02, axleY+0.02, restZ-0.02, restZ+0.02)
	if rng.NextF() >= 0 {
		fb.polishedSteel.AddRotatedBoxY(-0.08, restZ+0.02, 0.045, 0.28, axleY+0.02, axleY+0.032, 0.12)
	}
}

// ============================================================================
// Preset 5: bellows (oversized double-chamber hinged leather & oak bellows)
// ============================================================================

func frgBuildBellows(fb *frgBuilders, w, d, h float64, rng *frgRNG) {
	standH := h * 0.56
	belLen := w * 0.72
	belW := d * 0.80
	midY := standH * 0.92
	chamberH := min(h*0.20, 0.26)

	// Heavy timber trestle stand grounded at Y=0.
	legX := belLen * 0.24
	legZ := belW * 0.44
	for _, sz := range []float64{-1, 1} {
		// Vertical posts & angled braces.
		fb.charredOak.AddBox(-0.055, 0.055, 0, standH+0.26, sz*legZ-0.055, sz*legZ+0.055)
		fb.charredOak.AddStrut([3]float64{-legX, 0, sz * legZ}, [3]float64{0, standH * 0.72, sz * legZ}, 0.042, 6)
		fb.charredOak.AddStrut([3]float64{legX, 0, sz * legZ}, [3]float64{0, standH * 0.72, sz * legZ}, 0.042, 6)
		// Floor skid beam.
		fb.charredOak.AddBox(-legX-0.08, legX+0.08, 0, 0.075, sz*legZ-0.055, sz*legZ+0.055)
	}
	// Transverse tie beams & trunnion cradle.
	fb.charredOak.AddBox(-0.05, 0.05, 0.08, 0.16, -legZ, legZ)
	fb.charredOak.AddBox(-0.06, 0.06, midY-0.06, midY, -legZ-0.04, legZ+0.04)

	// Helper to emit a pear/teardrop oak bellows paddle centered along X from -belLen*0.52 to +belLen*0.42.
	addPaddle := func(y0, y1 float64) {
		// Rear circular bulb.
		fb.charredOak.AddCylinderY(-belLen*0.18, 0, y0, y1, belW*0.44, belW*0.44, 16)
		// Forward tapered snout plank.
		fb.charredOak.AddTaperedBox(belLen*0.12, 0, y0, y1, belLen*0.58, belW*0.64, belLen*0.58, belW*0.64)
		fb.charredOak.AddBox(belLen*0.26, belLen*0.46, y0, y1, -belW*0.18, belW*0.18)
	}

	// Lower, middle (fixed), and upper hinged oak paddles.
	botY := midY - chamberH
	topY := midY + chamberH
	addPaddle(botY-0.04, botY)
	addPaddle(midY-0.025, midY+0.025)
	addPaddle(topY, topY+0.04)

	// Double-chamber pleated leather expansion gussets between paddles.
	for _, seg := range [][2]float64{
		{botY, botY + chamberH*0.48},
		{botY + chamberH*0.48, midY - 0.025},
		{midY + 0.025, midY + chamberH*0.50},
		{midY + chamberH*0.50, topY},
	} {
		rA, rB := belW*0.41, belW*0.35
		if seg[0] > botY && seg[0] < midY || seg[0] > midY+0.05 {
			rA, rB = belW*0.35, belW*0.41
		}
		fb.bellowsLeather.AddCylinderY(-belLen*0.18, 0, seg[0], seg[1], rA, rB, 16)
		fb.bellowsLeather.AddTaperedBox(belLen*0.10, 0, seg[0], seg[1], belLen*0.48, rA*1.32, belLen*0.48, rB*1.32)
	}

	// Brass studs rimming the upper and lower paddle edges.
	for i := range 10 {
		ang := math.Pi*0.45 + math.Pi*1.10*float64(i)/9.0
		sx := -belLen*0.18 + math.Cos(ang)*belW*0.42
		sz := math.Sin(ang) * belW * 0.42
		fb.accentMetal.AddEllipsoid(sx, topY+0.045, sz, 0.013, 0.010, 0.013, 4, 6)
	}

	// Iron snout collar & long tapered brass blast nozzle extending toward +X.
	snoutX := belLen * 0.46
	fb.forgedIron.AddFrustum([3]float64{snoutX - 0.06, midY, 0}, [3]float64{snoutX + 0.06, midY, 0}, 0.11, 0.085, 12)
	fb.accentMetal.AddFrustum([3]float64{snoutX + 0.06, midY, 0}, [3]float64{w * 0.50, midY, 0}, 0.075, 0.028, 14)

	// Counterweight stone resting on the upper paddle & overhead wooden pump lever.
	fb.forgeStone.AddBox(-belLen*0.26, -belLen*0.08, topY+0.04, topY+0.13, -0.09, 0.09)
	fulcrumY := h - 0.14
	fb.charredOak.AddBox(-0.05, 0.05, standH+0.18, fulcrumY+0.06, -legZ-0.02, legZ+0.02)
	fb.forgedIron.AddBox(-0.06, 0.06, fulcrumY-0.02, fulcrumY+0.06, -0.06, 0.06)
	// Pivoted lever pole & iron pull rod to the lower bellows board.
	leverTilt := rng.RangeF(-0.04, 0.04)
	fb.charredOak.AddStrut([3]float64{-belLen * 0.56, fulcrumY + 0.08 + leverTilt, 0}, [3]float64{belLen * 0.34, fulcrumY - 0.06 - leverTilt, 0}, 0.026, 8)
	fb.forgedIron.AddStrut([3]float64{-belLen * 0.48, fulcrumY + 0.05 + leverTilt, 0}, [3]float64{-belLen * 0.48, botY - 0.02, 0}, 0.012, 6)
}

// ============================================================================
// Preset 6: workbench (scarred oak blacksmith workbench with vise & tool rack)
// ============================================================================

func frgBuildWorkbench(fb *frgBuilders, w, d, h float64, rng *frgRNG) {
	hw, hd := w*0.5, d*0.5
	topY := min(h*0.64, 0.90)
	if topY < 0.65 {
		topY = 0.65
	}
	slabT := 0.085

	// Heavy oak butcher-block tabletop composed of thick planks.
	plankN := 4
	pDepth := d / float64(plankN)
	for i := range plankN {
		z0 := -hd + float64(i)*pDepth + 0.004
		z1 := -hd + float64(i+1)*pDepth - 0.004
		fb.charredOak.AddBox(-hw, hw, topY-slabT, topY, z0, z1)
	}
	// Iron edge reinforcement brackets on bench corners.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fb.forgedIron.AddBox(sx*hw-0.06, sx*hw+0.012, topY-slabT-0.01, topY+0.006, sz*hd-0.06, sz*hd+0.012)
		}
	}

	// Four stout oak legs resting on Y=0 + lower storage shelf.
	legOffX := hw - 0.14
	legOffZ := hd - 0.12
	for _, lx := range []float64{-legOffX, legOffX} {
		for _, lz := range []float64{-legOffZ, legOffZ} {
			fb.charredOak.AddBox(lx-0.055, lx+0.055, 0, topY-slabT, lz-0.055, lz+0.055)
		}
		fb.charredOak.AddBox(lx-0.045, lx+0.045, 0.20, 0.27, -legOffZ, legOffZ)
	}
	// Lower shelf planks.
	fb.charredOak.AddBox(-legOffX, legOffX, 0.24, 0.29, -legOffZ+0.04, legOffZ-0.04)

	// Mounted forged-iron post vise clamped to front-left corner with vertical leg to Y=0.
	viseX := -hw + 0.26
	viseZ := hd + 0.06
	fb.forgedIron.AddBox(viseX-0.055, viseX+0.055, topY-0.14, topY+0.09, hd-0.06, viseZ+0.04)
	// Front movable jaw & vertical post reaching floor Y=0.
	fb.forgedIron.AddBox(viseX-0.055, viseX+0.055, topY-0.14, topY+0.09, viseZ+0.08, viseZ+0.13)
	fb.forgedIron.AddStrut([3]float64{viseX, 0, viseZ + 0.02}, [3]float64{viseX, topY - 0.12, viseZ + 0.02}, 0.024, 8)
	// Steel screw box & T-handle tommy bar.
	fb.polishedSteel.AddStrut([3]float64{viseX, topY - 0.04, hd - 0.04}, [3]float64{viseX, topY - 0.04, viseZ + 0.20}, 0.018, 8)
	fb.polishedSteel.AddStrut([3]float64{viseX - 0.13, topY - 0.04, viseZ + 0.18}, [3]float64{viseX + 0.13, topY - 0.04, viseZ + 0.18}, 0.010, 8)

	// Stacked forged metal ingots on the right side of the benchtop.
	ingX := hw - 0.34
	ingZ := 0.08
	frgAddIngot(&fb.polishedSteel, ingX-0.07, topY, ingZ, 0.20, 0.075, 0.042, 0.05)
	frgAddIngot(&fb.polishedSteel, ingX+0.07, topY, ingZ+0.02, 0.20, 0.075, 0.042, -0.04)
	frgAddIngot(&fb.accentMetal, ingX, topY+0.042, ingZ+0.01, 0.19, 0.072, 0.040, 0.08)

	// Stack of forged iron horseshoes near center-front.
	for i := range 4 {
		frgAddHorseshoe(fb, -0.05+rng.RangeF(-0.015, 0.015), topY+float64(i)*0.013, 0.16+rng.RangeF(-0.015, 0.015), 0.068, rng.RangeF(-0.5, 0.5))
	}

	// Resting smithing hammer, chisel, and heated metal bar on a firebrick.
	frgAddHammer(fb, 0.28, topY, 0.14, 0.92, -0.42+rng.RangeF(-0.15, 0.15))
	fb.polishedSteel.AddRotatedBoxY(0.08, -0.06, 0.22, 0.024, topY, topY+0.018, 0.25)
	fb.brickMasonry.AddBox(-0.48, -0.22, topY, topY+0.045, -0.14, 0.04)
	fb.heatedMetal.AddRotatedBoxY(-0.35, -0.05, 0.26, 0.042, topY+0.045, topY+0.068, 0.14)

	// Rear upright timber tool rack rising to full height h with hanging tools.
	rackZ := -hd + 0.06
	fb.charredOak.AddBox(-hw+0.12, -hw+0.20, topY, h, rackZ-0.04, rackZ+0.04)
	fb.charredOak.AddBox(hw-0.20, hw-0.12, topY, h, rackZ-0.04, rackZ+0.04)
	fb.charredOak.AddBox(-hw+0.10, hw-0.10, h-0.12, h-0.03, rackZ-0.03, rackZ+0.05)
	fb.forgedIron.AddBox(-hw+0.20, hw-0.20, topY+(h-topY)*0.56, topY+(h-topY)*0.62, rackZ+0.02, rackZ+0.07)
	// Hanging tongs & chisels along the rear tool rack.
	rackHangY := topY + (h-topY)*0.58
	frgAddTongs(fb, [3]float64{-0.42, rackHangY, rackZ + 0.07}, [3]float64{-0.42, topY + 0.08, rackZ + 0.07})
	frgAddTongs(fb, [3]float64{-0.18, rackHangY, rackZ + 0.07}, [3]float64{-0.18, topY + 0.10, rackZ + 0.07})
	for i := range 3 {
		tx := 0.14 + float64(i)*0.18
		fb.charredOak.AddStrut([3]float64{tx, rackHangY, rackZ + 0.07}, [3]float64{tx, rackHangY - 0.14, rackZ + 0.07}, 0.013, 6)
		fb.polishedSteel.AddStrut([3]float64{tx, rackHangY - 0.14, rackZ + 0.07}, [3]float64{tx, topY + 0.08, rackZ + 0.07}, 0.011, 6)
	}
}

// ============================================================================
// Preset 7: armor-stand (wooden armorer's dummy stand with cuirass, pauldrons & helm)
// ============================================================================

func frgBuildArmorStand(fb *frgBuilders, w, d, h float64, rng *frgRNG) {
	baseR := min(w, d) * 0.48
	if baseR < 0.24 {
		baseR = 0.24
	}
	postR := 0.042
	shoulderY := h * 0.72
	waistY := h * 0.46
	neckY := h * 0.80

	// Cruciform oak base resting flush on Y=0 with angled buttress braces.
	fb.charredOak.AddBox(-baseR, baseR, 0, 0.075, -0.065, 0.065)
	fb.charredOak.AddBox(-0.065, 0.065, 0, 0.075, -baseR, baseR)
	// Iron corner plates on base feet.
	for _, s := range []float64{-1, 1} {
		fb.forgedIron.AddBox(s*baseR-0.035, s*baseR+0.035, 0.065, 0.082, -0.055, 0.055)
		fb.forgedIron.AddBox(-0.055, 0.055, 0.065, 0.082, s*baseR-0.035, s*baseR+0.035)
		fb.charredOak.AddStrut([3]float64{s * baseR * 0.72, 0.06, 0}, [3]float64{0, 0.34, 0}, 0.028, 6)
		fb.charredOak.AddStrut([3]float64{0, 0.06, s * baseR * 0.72}, [3]float64{0, 0.34, 0}, 0.028, 6)
	}

	// Central vertical oak post & horizontal shoulder crossbar with brass finials.
	fb.charredOak.AddCylinderY(0, 0, 0.06, h*0.92, postR, postR*0.92, 12)
	armSpan := min(w*0.82, 0.74)
	fb.charredOak.AddStrut([3]float64{-armSpan * 0.5, shoulderY, 0}, [3]float64{armSpan * 0.5, shoulderY, 0}, 0.030, 10)
	for _, s := range []float64{-1, 1} {
		fb.accentMetal.AddEllipsoid(s*(armSpan*0.5+0.025), shoulderY, 0, 0.035, 0.035, 0.035, 5, 8)
	}

	// Forged steel breastplate cuirass (contoured chest + backplate + gorget).
	chestW := min(w*0.44, 0.38)
	chestD := min(d*0.36, 0.24)
	fb.polishedSteel.AddTaperedBox(0, 0, waistY, shoulderY+0.04, chestW*0.76, chestD*0.78, chestW*1.04, chestD*1.04)
	// Raised central breastplate ridge & pectoral contour.
	fb.polishedSteel.AddTaperedBox(0, chestD*0.36, waistY+0.06, shoulderY, chestW*0.36, 0.06, chestW*0.58, 0.08)
	// Decorative accent trim along collar & waist.
	fb.accentMetal.AddTaperedBox(0, 0, shoulderY+0.02, shoulderY+0.065, chestW*0.56, chestD*0.74, chestW*0.44, chestD*0.64)
	fb.accentMetal.AddBox(-chestW*0.42, chestW*0.42, waistY-0.015, waistY+0.02, -chestD*0.44, chestD*0.44)

	// Layered fauld & tasset skirt plates hanging below the waist with leather belt straps.
	for i := range 3 {
		fy1 := waistY - float64(i)*0.058
		fy0 := fy1 - 0.054
		wScale := 0.80 + float64(i)*0.07
		fb.polishedSteel.AddTaperedBox(0, 0, fy0, fy1, chestW*wScale*1.04, chestD*wScale, chestW*wScale*0.96, chestD*wScale*0.94)
	}
	fb.bellowsLeather.AddBox(-chestW*0.44, chestW*0.44, waistY-0.025, waistY+0.025, -chestD*0.46, chestD*0.46)
	fb.accentMetal.AddBox(-0.04, 0.04, waistY-0.032, waistY+0.032, chestD*0.44, chestD*0.49)

	// Layered curved steel shoulder pauldrons mounted on both sides.
	for _, s := range []float64{-1, 1} {
		px := s * (chestW*0.52 + 0.06)
		fb.polishedSteel.AddEllipsoid(px, shoulderY+0.02, 0, 0.115, 0.095, 0.125, 6, 10)
		fb.polishedSteel.AddEllipsoid(px+s*0.03, shoulderY-0.07, 0, 0.095, 0.065, 0.105, 5, 8)
		fb.accentMetal.AddEllipsoid(px, shoulderY+0.06, 0, 0.095, 0.025, 0.110, 4, 8)
	}

	// Crested medieval steel helm mounted atop the stand.
	helmY := neckY + (h-neckY)*0.48
	helmR := min((h-neckY)*0.42, 0.135)
	if helmR < 0.095 {
		helmR = 0.095
	}
	// Dome skull & lower visor skirt.
	fb.polishedSteel.AddEllipsoid(0, helmY+0.03, 0, helmR, helmR*1.08, helmR*1.12, 7, 12)
	fb.polishedSteel.AddCylinderY(0, 0, helmY-helmR*0.72, helmY+0.03, helmR*0.96, helmR*0.98, 12)
	// Pointed front visor beak & dark eye-slit strip.
	fb.polishedSteel.AddTaperedBox(0, helmR*0.86, helmY-helmR*0.52, helmY+0.02, helmR*1.10, 0.08, helmR*0.76, 0.12)
	fb.forgedIron.AddBox(-helmR*0.62, helmR*0.62, helmY-0.01, helmY+0.025, helmR*0.90, helmR*1.06)
	// Raised metallic helm crest ridge.
	crestTilt := rng.RangeF(-0.02, 0.02)
	fb.accentMetal.AddBox(-0.018+crestTilt, 0.018+crestTilt, helmY+helmR*0.58, h, -helmR*1.02, helmR*0.96)
}

// ============================================================================
// Preset 8: smithy-shop (complete miniature medieval blacksmith workshop diorama)
// ============================================================================

func frgBuildSmithyShop(fb *frgBuilders, w, d, h float64, rng *frgRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.12

	// Cobblestone & flagstone workshop floor resting on Y=0.
	fb.forgeStone.AddBox(-hw, hw, 0, floorH-0.02, -hd, hd)
	cols := max(6, int(math.Round(w/0.75)))
	rows := max(5, int(math.Round(d/0.75)))
	tileW := w / float64(cols)
	tileD := d / float64(rows)
	for r := range rows {
		for c := range cols {
			x0 := -hw + float64(c)*tileW + 0.014
			x1 := -hw + float64(c+1)*tileW - 0.014
			z0 := -hd + float64(r)*tileD + 0.014
			z1 := -hd + float64(r+1)*tileD - 0.014
			hVar := rng.RangeF(-0.005, 0.006)
			fb.forgeStone.AddBox(x0, x1, floorH-0.02, floorH+hVar, z0, z1)
		}
	}
	// Dark timber perimeter sill beams.
	fb.charredOak.AddBox(-hw-0.04, hw+0.04, 0, floorH+0.03, -hd-0.04, -hd+0.08)
	fb.charredOak.AddBox(-hw-0.04, -hw+0.08, 0, floorH+0.03, -hd, hd)

	// Cutaway L-shaped back (-Z) and left (-X) stone & half-timber workshop walls.
	wallT := 0.18
	fb.forgeStone.AddBox(-hw, hw, floorH, h, -hd, -hd+wallT)
	fb.forgeStone.AddBox(-hw, -hw+wallT, floorH, h, -hd, hd)
	// Exposed charred timber wall posts, top plates, and overhead roof rafters.
	for _, px := range []float64{-hw + 0.10, -hw * 0.34, hw * 0.34, hw - 0.10} {
		fb.charredOak.AddBox(px-0.08, px+0.08, floorH, h, -hd+wallT-0.04, -hd+wallT+0.08)
	}
	fb.charredOak.AddBox(-hw, hw, h-0.16, h, -hd, -hd+wallT+0.12)
	fb.charredOak.AddBox(-hw, -hw+wallT+0.12, h-0.16, h, -hd, hd)
	for _, rx := range []float64{-hw * 0.52, 0, hw * 0.52} {
		fb.charredOak.AddBox(rx-0.07, rx+0.07, h-0.18, h-0.02, -hd+wallT, hd-0.18)
	}

	placeSub := func(ox, oy, oz, yaw float64, build func(sub *frgBuilders)) {
		var sub frgBuilders
		build(&sub)
		frgMergeBuilders(fb, &sub, ox, oy, oz, yaw)
	}

	// 1. Stone forge hearth centered along the back (-Z) wall.
	hearthW := min(2.25, w*0.38)
	hearthD := min(1.30, d*0.26)
	hearthH := h - floorH - 0.08
	placeSub(-hw*0.14, floorH, -hd+wallT+hearthD*0.5+0.02, 0, func(sub *frgBuilders) {
		frgBuildStoneHearth(sub, hearthW, hearthD, hearthH, rng)
	})

	// 2. Horned anvil block centered in the hero forging triangle.
	placeSub(-0.18, floorH, 0.28, 0.20, func(sub *frgBuilders) {
		frgBuildAnvilBlock(sub, 1.02, 0.76, 0.94, rng)
	})

	// 3. Quench trough beside the anvil block for immediate blade quenching.
	placeSub(-hw*0.52, floorH, 0.18, math.Pi*0.42, func(sub *frgBuilders) {
		frgBuildQuenchTrough(sub, 1.24, 0.66, 0.82, rng)
	})

	// 4. Foot-treadle grindstone in the front-left corner.
	placeSub(-hw+wallT+0.78, floorH, hd-0.78, 0.35, func(sub *frgBuilders) {
		frgBuildGrindstone(sub, 1.04, 0.80, 1.12, rng)
	})

	// 5. Heavy blacksmith workbench along the right side.
	wbW := min(1.90, d*0.38)
	placeSub(hw-0.68, floorH, 0.45, -math.Pi*0.5, func(sub *frgBuilders) {
		frgBuildWorkbench(sub, wbW, 0.88, 1.32, rng)
	})

	// 6. Finished plate armor stand displayed in the back-right corner.
	placeSub(hw-0.78, floorH, -hd+wallT+0.62, -0.45, func(sub *frgBuilders) {
		frgBuildArmorStand(sub, 0.90, 0.66, 1.72, rng)
	})
}
