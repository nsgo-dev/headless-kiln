package scenebiome

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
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

// Supported procedural medieval tavern & inn interior presets for BuildTavern.
const (
	TavernTypeBarCounter      = "bar-counter"
	TavernTypeHearthFireplace = "hearth-fireplace"
	TavernTypeFeastTable      = "feast-table"
	TavernTypeWineRack        = "wine-rack"
	TavernTypeWheelChandelier = "wheel-chandelier"
	TavernTypeTavernBooth     = "tavern-booth"
	TavernTypeKegStand        = "keg-stand"
	TavernTypeTavernHall      = "tavern-hall"
)

// Supported architectural & material styles for BuildTavern.
const (
	TavernStyleRustic  = "rustic"
	TavernStyleNoble   = "noble"
	TavernStyleNordic  = "nordic"
	TavernStyleCoastal = "coastal"
)

// Default parameters for procedural tavern interior generation.
const (
	DefaultTavernType    = TavernTypeBarCounter
	DefaultTavernStyle   = TavernStyleRustic
	DefaultTavernClutter = 0.7
	DefaultTavernSeed    = int64(1)
)

// TavernTypes returns all 8 supported tavern interior preset names in canonical order.
func TavernTypes() []string {
	return []string{
		TavernTypeBarCounter,
		TavernTypeHearthFireplace,
		TavernTypeFeastTable,
		TavernTypeWineRack,
		TavernTypeWheelChandelier,
		TavernTypeTavernBooth,
		TavernTypeKegStand,
		TavernTypeTavernHall,
	}
}

// TavernStyles returns all 4 supported tavern style names in canonical order.
func TavernStyles() []string {
	return []string{
		TavernStyleRustic,
		TavernStyleNoble,
		TavernStyleNordic,
		TavernStyleCoastal,
	}
}

// TavernSpec configures procedural medieval tavern & inn interior asset generation.
// All assets are ground-aligned with their bottom resting flush on Y = 0 and front facing +Z.
type TavernSpec struct {
	Type    string   `json:"type"`
	Style   string   `json:"style,omitempty"`
	Clutter *float64 `json:"clutter,omitempty"`
	Width   float64  `json:"width,omitempty"`
	Depth   float64  `json:"depth,omitempty"`
	Height  float64  `json:"height,omitempty"`
	Seed    int64    `json:"seed,omitempty"`
}

// TavernStats summarizes a generated procedural tavern interior asset.
type TavernStats struct {
	Type        string         `json:"type"`
	Style       string         `json:"style"`
	Clutter     float64        `json:"clutter"`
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

type tavMatDef struct {
	Color     math3d.Vec4 `json:"-" yaml:"-" xml:"-"`
	Roughness float32     `json:"-" yaml:"-" xml:"-"`
	Metallic  float32     `json:"-" yaml:"-" xml:"-"`
	Emissive  math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
}

type tavPalette struct {
	oakWood      tavMatDef
	darkTimber   tavMatDef
	wroughtIron  tavMatDef
	agedBrass    tavMatDef
	hearthStone  tavMatDef
	emberGlow    tavMatDef
	candleWax    tavMatDef
	candleFlame  tavMatDef
	pewterMetal  tavMatDef
	ceramicGlaze tavMatDef
	bottleGlass  tavMatDef
	linenFabric  tavMatDef
}

type tavResolvedSpec struct {
	assetType string
	style     string
	clutter   float64
	width     float64
	depth     float64
	height    float64
	seed      int64
	palette   tavPalette
}

func tavDefaultDims(assetType string) (w, d, h float64) {
	switch assetType {
	case TavernTypeBarCounter:
		return 3.2, 1.35, 2.35
	case TavernTypeHearthFireplace:
		return 2.6, 1.25, 3.2
	case TavernTypeFeastTable:
		return 2.8, 1.75, 0.80
	case TavernTypeWineRack:
		return 2.0, 0.65, 2.4
	case TavernTypeWheelChandelier:
		return 1.5, 1.5, 1.65
	case TavernTypeTavernBooth:
		return 1.9, 1.85, 1.45
	case TavernTypeKegStand:
		return 1.6, 0.95, 1.25
	case TavernTypeTavernHall:
		return 6.4, 5.2, 3.3
	default:
		return 2.0, 1.5, 2.0
	}
}

func tavHexColor(hex string) math3d.Vec4 {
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

func tavHexEmissive(hex string, strength float32) math3d.Vec3 {
	c := tavHexColor(hex)
	return math3d.Vec3{X: c.X * strength, Y: c.Y * strength, Z: c.Z * strength}
}

func tavResolvePalette(style string) (tavPalette, bool) {
	switch style {
	case TavernStyleRustic:
		return tavPalette{
			oakWood:      tavMatDef{Color: tavHexColor("#6b4426"), Roughness: 0.78, Metallic: 0.0},
			darkTimber:   tavMatDef{Color: tavHexColor("#3e2615"), Roughness: 0.84, Metallic: 0.0},
			wroughtIron:  tavMatDef{Color: tavHexColor("#27292c"), Roughness: 0.46, Metallic: 0.85},
			agedBrass:    tavMatDef{Color: tavHexColor("#b68b3e"), Roughness: 0.34, Metallic: 0.88},
			hearthStone:  tavMatDef{Color: tavHexColor("#706b63"), Roughness: 0.90, Metallic: 0.0},
			emberGlow:    tavMatDef{Color: tavHexColor("#ff5a14"), Roughness: 0.35, Metallic: 0.0, Emissive: tavHexEmissive("#ff5e12", 3.4)},
			candleWax:    tavMatDef{Color: tavHexColor("#ebe0c8"), Roughness: 0.62, Metallic: 0.0},
			candleFlame:  tavMatDef{Color: tavHexColor("#ffbd38"), Roughness: 0.20, Metallic: 0.0, Emissive: tavHexEmissive("#ffae24", 4.2)},
			pewterMetal:  tavMatDef{Color: tavHexColor("#8e9296"), Roughness: 0.36, Metallic: 0.82},
			ceramicGlaze: tavMatDef{Color: tavHexColor("#bfa88a"), Roughness: 0.48, Metallic: 0.04},
			bottleGlass:  tavMatDef{Color: tavHexColor("#1f4d2c"), Roughness: 0.14, Metallic: 0.08},
			linenFabric:  tavMatDef{Color: tavHexColor("#7b2e26"), Roughness: 0.88, Metallic: 0.0},
		}, true
	case TavernStyleNoble:
		return tavPalette{
			oakWood:      tavMatDef{Color: tavHexColor("#5c261c"), Roughness: 0.56, Metallic: 0.02},
			darkTimber:   tavMatDef{Color: tavHexColor("#311410"), Roughness: 0.60, Metallic: 0.02},
			wroughtIron:  tavMatDef{Color: tavHexColor("#242228"), Roughness: 0.38, Metallic: 0.88},
			agedBrass:    tavMatDef{Color: tavHexColor("#d6aa48"), Roughness: 0.24, Metallic: 0.94},
			hearthStone:  tavMatDef{Color: tavHexColor("#8a8278"), Roughness: 0.78, Metallic: 0.0},
			emberGlow:    tavMatDef{Color: tavHexColor("#ff6218"), Roughness: 0.32, Metallic: 0.0, Emissive: tavHexEmissive("#ff6618", 3.5)},
			candleWax:    tavMatDef{Color: tavHexColor("#f5eedc"), Roughness: 0.55, Metallic: 0.0},
			candleFlame:  tavMatDef{Color: tavHexColor("#ffc84a"), Roughness: 0.18, Metallic: 0.0, Emissive: tavHexEmissive("#ffc032", 4.4)},
			pewterMetal:  tavMatDef{Color: tavHexColor("#b2b4b8"), Roughness: 0.26, Metallic: 0.90},
			ceramicGlaze: tavMatDef{Color: tavHexColor("#ded6c4"), Roughness: 0.34, Metallic: 0.04},
			bottleGlass:  tavMatDef{Color: tavHexColor("#2e1824"), Roughness: 0.12, Metallic: 0.10},
			linenFabric:  tavMatDef{Color: tavHexColor("#681d2c"), Roughness: 0.82, Metallic: 0.0},
		}, true
	case TavernStyleNordic:
		return tavPalette{
			oakWood:      tavMatDef{Color: tavHexColor("#9a764c"), Roughness: 0.80, Metallic: 0.0},
			darkTimber:   tavMatDef{Color: tavHexColor("#523f2c"), Roughness: 0.86, Metallic: 0.0},
			wroughtIron:  tavMatDef{Color: tavHexColor("#2d3138"), Roughness: 0.44, Metallic: 0.88},
			agedBrass:    tavMatDef{Color: tavHexColor("#a88c56"), Roughness: 0.40, Metallic: 0.84},
			hearthStone:  tavMatDef{Color: tavHexColor("#5c636a"), Roughness: 0.88, Metallic: 0.0},
			emberGlow:    tavMatDef{Color: tavHexColor("#ff5210"), Roughness: 0.34, Metallic: 0.0, Emissive: tavHexEmissive("#ff5610", 3.6)},
			candleWax:    tavMatDef{Color: tavHexColor("#e4dcc8"), Roughness: 0.64, Metallic: 0.0},
			candleFlame:  tavMatDef{Color: tavHexColor("#ffb830"), Roughness: 0.20, Metallic: 0.0, Emissive: tavHexEmissive("#ffb222", 4.2)},
			pewterMetal:  tavMatDef{Color: tavHexColor("#848c94"), Roughness: 0.38, Metallic: 0.84},
			ceramicGlaze: tavMatDef{Color: tavHexColor("#9e9486"), Roughness: 0.56, Metallic: 0.02},
			bottleGlass:  tavMatDef{Color: tavHexColor("#4c3a1a"), Roughness: 0.16, Metallic: 0.08},
			linenFabric:  tavMatDef{Color: tavHexColor("#2c4658"), Roughness: 0.88, Metallic: 0.0},
		}, true
	case TavernStyleCoastal:
		return tavPalette{
			oakWood:      tavMatDef{Color: tavHexColor("#84705a"), Roughness: 0.84, Metallic: 0.0},
			darkTimber:   tavMatDef{Color: tavHexColor("#4c4338"), Roughness: 0.88, Metallic: 0.0},
			wroughtIron:  tavMatDef{Color: tavHexColor("#3a4042"), Roughness: 0.54, Metallic: 0.78},
			agedBrass:    tavMatDef{Color: tavHexColor("#9c8a48"), Roughness: 0.38, Metallic: 0.84},
			hearthStone:  tavMatDef{Color: tavHexColor("#8c887c"), Roughness: 0.86, Metallic: 0.0},
			emberGlow:    tavMatDef{Color: tavHexColor("#ff661a"), Roughness: 0.34, Metallic: 0.0, Emissive: tavHexEmissive("#ff6818", 3.2)},
			candleWax:    tavMatDef{Color: tavHexColor("#e8e2d0"), Roughness: 0.62, Metallic: 0.0},
			candleFlame:  tavMatDef{Color: tavHexColor("#ffc03a"), Roughness: 0.20, Metallic: 0.0, Emissive: tavHexEmissive("#ffb82c", 4.0)},
			pewterMetal:  tavMatDef{Color: tavHexColor("#8c9698"), Roughness: 0.40, Metallic: 0.78},
			ceramicGlaze: tavMatDef{Color: tavHexColor("#c4baa6"), Roughness: 0.46, Metallic: 0.04},
			bottleGlass:  tavMatDef{Color: tavHexColor("#1d544c"), Roughness: 0.14, Metallic: 0.08},
			linenFabric:  tavMatDef{Color: tavHexColor("#365668"), Roughness: 0.88, Metallic: 0.0},
		}, true
	default:
		return tavPalette{}, false
	}
}

func tavIsPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func tavResolveSpec(spec TavernSpec) (tavResolvedSpec, error) {
	assetType := strings.ToLower(strings.TrimSpace(spec.Type))
	if assetType == "" {
		assetType = DefaultTavernType
	}
	validType := false
	for _, t := range TavernTypes() {
		if assetType == t {
			validType = true
			break
		}
	}
	if !validType {
		return tavResolvedSpec{}, fmt.Errorf("scene: unsupported tavern type %q (want one of: %s)", spec.Type, strings.Join(TavernTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(spec.Style))
	if style == "" {
		style = DefaultTavernStyle
	}
	palette, ok := tavResolvePalette(style)
	if !ok {
		return tavResolvedSpec{}, fmt.Errorf("scene: unsupported tavern style %q (want one of: %s)", spec.Style, strings.Join(TavernStyles(), ", "))
	}

	clutter := DefaultTavernClutter
	if spec.Clutter != nil {
		clutter = *spec.Clutter
	}
	if math.IsNaN(clutter) || math.IsInf(clutter, 0) || clutter < 0 || clutter > 1 {
		return tavResolvedSpec{}, fmt.Errorf("scene: tavern clutter must be in [0, 1], got %v", clutter)
	}

	defW, defD, defH := tavDefaultDims(assetType)
	w := spec.Width
	if w == 0 {
		w = defW
	} else if !tavIsPositiveFinite(w) {
		return tavResolvedSpec{}, fmt.Errorf("scene: tavern width must be positive, got %v", spec.Width)
	}
	d := spec.Depth
	if d == 0 {
		d = defD
	} else if !tavIsPositiveFinite(d) {
		return tavResolvedSpec{}, fmt.Errorf("scene: tavern depth must be positive, got %v", spec.Depth)
	}
	h := spec.Height
	if h == 0 {
		h = defH
	} else if !tavIsPositiveFinite(h) {
		return tavResolvedSpec{}, fmt.Errorf("scene: tavern height must be positive, got %v", spec.Height)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultTavernSeed
	}

	return tavResolvedSpec{
		assetType: assetType,
		style:     style,
		clutter:   clutter,
		width:     w,
		depth:     d,
		height:    h,
		seed:      seed,
		palette:   palette,
	}, nil
}

// tavRNG is a deterministic xorshift64* PRNG for tavern prop variation.
type tavRNG struct {
	state uint64
}

func tavNewRNG(seed int64) *tavRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xfeedfacecafebeef
	}
	return &tavRNG{state: s}
}

func (r *tavRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *tavRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *tavRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

func (r *tavRNG) IntN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// tavMeshBuilder accumulates indexed triangle geometry with clean world-scale UVs and unit normals.
type tavMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func tavNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func tavCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func tavSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func tavAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func tavScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func tavTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *tavMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *tavMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := tavNormalize3(n)
	i0 := b.AddVertex(p0, nn, tavTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, tavTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, tavTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *tavMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := tavNormalize3(n)
	i0 := b.AddVertex(p0, nn, tavTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, tavTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, tavTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, tavTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

// addBox emits an axis-aligned closed box [x0,x1] x [y0,y1] x [z0,z1].
func (b *tavMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
	if x1 <= x0+1e-7 || y1 <= y0+1e-7 || z1 <= z0+1e-7 {
		return
	}
	// +Y top
	b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0})
	// -Y bottom
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0})
	// +Z front
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1})
	// -Z back
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1})
	// +X right
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0})
	// -X left
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0})
}

// addRotatedBoxY emits a box centered at (cx, cz) spanning [y0, y1] rotated around Y by yawRad.
func (b *tavMeshBuilder) AddRotatedBoxY(cx, cz, sx, sz, y0, y1, yawRad float64) {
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
func (b *tavMeshBuilder) AddTaperedBox(cx, cz, y0, y1, sx0, sz0, sx1, sz1 float64) {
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

	// Top & bottom
	b.AddQuad(t01, t11, t10, t00, [3]float64{0, 1, 0})
	b.AddQuad(b00, b10, b11, b01, [3]float64{0, -1, 0})
	// +Z front
	nF := tavCross3(tavSub3(b11, b01), tavSub3(t01, b01))
	b.AddQuad(b01, b11, t11, t01, nF)
	// -Z back
	nB := tavCross3(tavSub3(b00, b10), tavSub3(t10, b10))
	b.AddQuad(b10, b00, t00, t10, nB)
	// +X right
	nR := tavCross3(tavSub3(b10, b11), tavSub3(t11, b11))
	b.AddQuad(b11, b10, t10, t11, nR)
	// -X left
	nL := tavCross3(tavSub3(b01, b00), tavSub3(t00, b00))
	b.AddQuad(b00, b01, t01, t00, nL)
}

// addCylinderY emits a closed vertical cylinder or frustum along Y from y0 (rBot) to y1 (rTop).
func (b *tavMeshBuilder) AddCylinderY(cx, cz, y0, y1, rBot, rTop float64, segs int) {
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
func (b *tavMeshBuilder) AddStrut(p0, p1 [3]float64, r float64, segs int) {
	b.AddFrustum(p0, p1, r, r, segs)
}

// addFrustum emits a closed frustum tube between arbitrary 3D points p0 (r0) and p1 (r1).
func (b *tavMeshBuilder) AddFrustum(p0, p1 [3]float64, r0, r1 float64, segs int) {
	if (r0 <= 1e-7 && r1 <= 1e-7) || segs < 3 {
		return
	}
	axis := tavSub3(p1, p0)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length <= 1e-7 {
		return
	}
	dir := tavScale3(axis, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := tavNormalize3(tavCross3(up, dir))
	v := tavNormalize3(tavCross3(dir, u))

	dr := r0 - r1
	slopeLen := math.Hypot(length, dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)

		dir0 := tavAdd3(tavScale3(u, math.Cos(a0)), tavScale3(v, math.Sin(a0)))
		dir1 := tavAdd3(tavScale3(u, math.Cos(a1)), tavScale3(v, math.Sin(a1)))
		dirM := tavAdd3(tavScale3(u, math.Cos(am)), tavScale3(v, math.Sin(am)))

		q0 := tavAdd3(p0, tavScale3(dir0, r0))
		q1 := tavAdd3(p0, tavScale3(dir1, r0))
		t0 := tavAdd3(p1, tavScale3(dir0, r1))
		t1 := tavAdd3(p1, tavScale3(dir1, r1))

		nSide := tavNormalize3(tavAdd3(tavScale3(dirM, nRadial), tavScale3(dir, nAxial)))
		if r1 <= 1e-6 {
			b.AddTri(q0, q1, p1, nSide)
		} else if r0 <= 1e-6 {
			b.AddTri(p0, t1, t0, nSide)
		} else {
			b.AddQuad(q0, q1, t1, t0, nSide)
		}
		if r0 > 1e-6 {
			b.AddTri(p0, q1, q0, tavScale3(dir, -1))
		}
		if r1 > 1e-6 {
			b.AddTri(p1, t0, t1, dir)
		}
	}
}

type tavBuilders struct {
	oakWood      tavMeshBuilder
	darkTimber   tavMeshBuilder
	wroughtIron  tavMeshBuilder
	agedBrass    tavMeshBuilder
	hearthStone  tavMeshBuilder
	emberGlow    tavMeshBuilder
	candleWax    tavMeshBuilder
	candleFlame  tavMeshBuilder
	pewterMetal  tavMeshBuilder
	ceramicGlaze tavMeshBuilder
	bottleGlass  tavMeshBuilder
	linenFabric  tavMeshBuilder
}

// BuildTavern generates a deterministic, ground-aligned (Y=0) procedural medieval tavern
// interior prop or diorama with distinct PBR materials, clean UVs, unit normals, and glTF tangents.
func BuildTavern(spec TavernSpec) (*sceneclothedit1.Scene, TavernStats, error) {
	norm, err := tavResolveSpec(spec)
	if err != nil {
		return nil, TavernStats{}, err
	}

	rng := tavNewRNG(norm.seed)
	var tb tavBuilders

	switch norm.assetType {
	case TavernTypeBarCounter:
		tavBuildBarCounter(&tb, norm.width, norm.depth, norm.height, norm.clutter, rng)
	case TavernTypeHearthFireplace:
		tavBuildHearthFireplace(&tb, norm.width, norm.depth, norm.height, norm.clutter, rng)
	case TavernTypeFeastTable:
		tavBuildFeastTable(&tb, norm.width, norm.depth, norm.height, norm.clutter, rng)
	case TavernTypeWineRack:
		tavBuildWineRack(&tb, norm.width, norm.depth, norm.height, norm.clutter, rng)
	case TavernTypeWheelChandelier:
		tavBuildWheelChandelier(&tb, norm.width, norm.depth, norm.height, norm.clutter, rng)
	case TavernTypeTavernBooth:
		tavBuildTavernBooth(&tb, norm.width, norm.depth, norm.height, norm.clutter, rng)
	case TavernTypeKegStand:
		tavBuildKegStand(&tb, norm.width, norm.depth, norm.height, norm.clutter, rng)
	case TavernTypeTavernHall:
		tavBuildTavernHall(&tb, norm.width, norm.depth, norm.height, norm.clutter, rng)
	}

	type tavSlot struct {
		name    string
		builder *tavMeshBuilder
		mat     tavMatDef
	}
	pal := norm.palette
	slots := []tavSlot{
		{name: "oak_wood", builder: &tb.oakWood, mat: pal.oakWood},
		{name: "dark_timber", builder: &tb.darkTimber, mat: pal.darkTimber},
		{name: "wrought_iron", builder: &tb.wroughtIron, mat: pal.wroughtIron},
		{name: "aged_brass", builder: &tb.agedBrass, mat: pal.agedBrass},
		{name: "hearth_stone", builder: &tb.hearthStone, mat: pal.hearthStone},
		{name: "ember_glow", builder: &tb.emberGlow, mat: pal.emberGlow},
		{name: "candle_wax", builder: &tb.candleWax, mat: pal.candleWax},
		{name: "candle_flame", builder: &tb.candleFlame, mat: pal.candleFlame},
		{name: "pewter_metal", builder: &tb.pewterMetal, mat: pal.pewterMetal},
		{name: "ceramic_glaze", builder: &tb.ceramicGlaze, mat: pal.ceramicGlaze},
		{name: "bottle_glass", builder: &tb.bottleGlass, mat: pal.bottleGlass},
		{name: "linen_fabric", builder: &tb.linenFabric, mat: pal.linenFabric},
	}

	// Enforce exact Y=0 ground alignment across all builders (including wheel-chandelier rim).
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
			return nil, TavernStats{}, fmt.Errorf("scene: tavern %s %s tangents: %w", norm.assetType, sl.name, err)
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
		return nil, TavernStats{}, fmt.Errorf("scene: tavern %q produced no geometry", norm.assetType)
	}

	nodeName := "tavern_" + strings.ReplaceAll(norm.assetType, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, TavernStats{}, err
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
	stats := TavernStats{
		Type:        norm.assetType,
		Style:       norm.style,
		Clutter:     norm.clutter,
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

// BuildTavernSceneDoc constructs and validates a companion NSGo Game v4 .scene.yaml
// showcasing the generated tavern asset with warm hearth/candlelight interior framing.
func BuildTavernSceneDoc(stats TavernStats, modelPath string) (*sceneformat.SceneDoc, []byte, error) {
	if strings.TrimSpace(modelPath) == "" {
		return nil, nil, fmt.Errorf("scene: tavern scene model path cannot be empty")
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

	// Primary 3/4 warm tavern interior hero camera.
	camDist := radius * 2.65
	camX := cx + camDist*0.64
	camY := cy + radius*0.52
	camZ := cz + camDist*0.76
	camPitch, camYaw := LookAtEuler(camX, camY, camZ, cx, cy, cz)

	// Secondary elevated tavern overview camera.
	ovX := cx - camDist*0.70
	ovY := cy + radius*1.28
	ovZ := cz + camDist*0.64
	ovPitch, ovYaw := LookAtEuler(ovX, ovY, ovZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(math.Max(150, camDist*14))

	// Warm hearth/candlelight interior rig with subtle cool window rim contrast.
	hearthInt := float32(2.6)
	candleInt := float32(1.4)
	rimInt := float32(0.85)
	ambInt := float32(0.28)
	iblInt := float32(0.42)
	expVal := float32(1.05)

	keyPos := [3]float64{cx + radius*2.8, cy + radius*3.2, cz + radius*2.4}
	keyPitch, keyYaw := LookAtEuler(keyPos[0], keyPos[1], keyPos[2], cx, cy, cz)

	fillPos := [3]float64{cx - radius*2.6, cy + radius*1.6, cz + radius*2.2}
	fillPitch, fillYaw := LookAtEuler(fillPos[0], fillPos[1], fillPos[2], cx, cy, cz)

	rimPos := [3]float64{cx - radius*1.8, cy + radius*2.8, cz - radius*3.2}
	rimPitch, rimYaw := LookAtEuler(rimPos[0], rimPos[1], rimPos[2], cx, cy, cz)

	assetID := "tavern_" + strings.ReplaceAll(stats.Type, "-", "_")
	title := "Tavern " + strings.ToUpper(stats.Type[:1]) + stats.Type[1:] + " Interior"

	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    title,
		Environment: &sceneformat.EnvironmentDoc{
			Sky: &sceneformat.SkyDoc{
				Kind:    sceneformat.SkyGradient,
				Zenith:  "#14100d",
				Horizon: "#322418",
				Ground:  "#18110c",
			},
			AmbientColor:     "#b8885c",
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
						Name: "Tavern Hero Camera",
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
						Name: "Tavern Overview Camera",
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
						ID:   "hearth_key",
						Name: "Hearth Key Light",
						X:    RoundF32Signed(keyPos[0]),
						Y:    RoundF32Signed(keyPos[1]),
						PosZ: RoundF32Signed(keyPos[2]),
						RotX: RoundF32Signed(keyPitch),
						RotY: RoundF32Signed(keyYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     "#ffbe78",
							Intensity: &hearthInt,
							Shadows:   true,
							Shadow: sceneformat.ShadowSettings{
								MaxDistance: float32(math.Ceil(radius * 12)),
								Softness:    1.6,
							},
						},
					},
					{
						ID:   "candle_fill",
						Name: "Candlelight Fill",
						X:    RoundF32Signed(fillPos[0]),
						Y:    RoundF32Signed(fillPos[1]),
						PosZ: RoundF32Signed(fillPos[2]),
						RotX: RoundF32Signed(fillPitch),
						RotY: RoundF32Signed(fillYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     "#ff9848",
							Intensity: &candleInt,
						},
					},
					{
						ID:   "window_rim",
						Name: "Moonlit Window Rim",
						X:    RoundF32Signed(rimPos[0]),
						Y:    RoundF32Signed(rimPos[1]),
						PosZ: RoundF32Signed(rimPos[2]),
						RotX: RoundF32Signed(rimPitch),
						RotY: RoundF32Signed(rimYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     "#7c9ac4",
							Intensity: &rimInt,
						},
					},
					{
						ID:     assetID,
						Name:   title,
						Groups: []string{"tavern", stats.Type, stats.Style},
						Model:  modelPath,
					},
				},
			},
		},
	}

	if err := sceneformat.Validate(doc); err != nil {
		return nil, nil, fmt.Errorf("scene: validate tavern scene: %w", err)
	}
	encoded, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, nil, fmt.Errorf("scene: encode tavern scene: %w", err)
	}
	return doc, encoded, nil
}

// ============================================================================
// Reusable tavern sub-prop helpers (all tav-prefixed)
// ============================================================================

// tavAddTankard places a tapered pewter tavern tankard/mug resting on yBase.
func tavAddTankard(tb *tavBuilders, cx, yBase, cz, scale, yaw float64) {
	h := 0.145 * scale
	rBot := 0.044 * scale
	rTop := 0.036 * scale
	tb.pewterMetal.AddCylinderY(cx, cz, yBase, yBase+h, rBot, rTop, 10)
	// Base foot ring & lip band.
	tb.pewterMetal.AddCylinderY(cx, cz, yBase, yBase+0.016*scale, rBot*1.12, rBot*1.04, 10)
	tb.agedBrass.AddCylinderY(cx, cz, yBase+h*0.42, yBase+h*0.52, rBot*0.97, rBot*0.95, 10)
	// D-handle offset along yaw direction.
	dx, dz := math.Cos(yaw), math.Sin(yaw)
	pTopIn := [3]float64{cx + dx*rTop*0.9, yBase + h*0.80, cz + dz*rTop*0.9}
	pTopOut := [3]float64{cx + dx*(rBot+0.036*scale), yBase + h*0.76, cz + dz*(rBot+0.036*scale)}
	pBotOut := [3]float64{cx + dx*(rBot+0.034*scale), yBase + h*0.24, cz + dz*(rBot+0.034*scale)}
	pBotIn := [3]float64{cx + dx*rBot*0.9, yBase + h*0.20, cz + dz*rBot*0.9}
	hr := 0.008 * scale
	propkit.Handle([]propkit.Vec{pTopIn, pTopOut, pBotOut, pBotIn}, 4, 8, hr, hr, 0.4).AppendTo(&tb.pewterMetal.Pos, &tb.pewterMetal.Nrm, &tb.pewterMetal.Uv, &tb.pewterMetal.Idx)
}

// tavAddBottle places an upright glass wine/ale bottle resting on yBase.
func tavAddBottle(tb *tavBuilders, cx, yBase, cz, scale float64) {
	bodyH := 0.16 * scale
	shH := 0.06 * scale
	neckH := 0.08 * scale
	r := 0.040 * scale
	rNeck := 0.015 * scale
	tb.bottleGlass.AddCylinderY(cx, cz, yBase, yBase+bodyH, r, r, 10)
	tb.bottleGlass.AddCylinderY(cx, cz, yBase+bodyH, yBase+bodyH+shH, r, rNeck, 10)
	tb.bottleGlass.AddCylinderY(cx, cz, yBase+bodyH+shH, yBase+bodyH+shH+neckH, rNeck, rNeck*1.06, 8)
	// Cork stopper.
	tb.oakWood.AddCylinderY(cx, cz, yBase+bodyH+shH+neckH, yBase+bodyH+shH+neckH+0.016*scale, rNeck*0.82, rNeck*0.85, 8)
}

// tavAddBottleHorizontal places a reclining bottle along the Z axis (neck toward +Z).
func tavAddBottleHorizontal(tb *tavBuilders, cx, cy, cz, scale float64) {
	bodyLen := 0.16 * scale
	shLen := 0.055 * scale
	neckLen := 0.075 * scale
	r := 0.038 * scale
	rNeck := 0.014 * scale
	z0 := cz - (bodyLen+shLen+neckLen)*0.5
	z1 := z0 + bodyLen
	z2 := z1 + shLen
	z3 := z2 + neckLen
	tb.bottleGlass.AddFrustum([3]float64{cx, cy, z0}, [3]float64{cx, cy, z1}, r, r, 8)
	tb.bottleGlass.AddFrustum([3]float64{cx, cy, z1}, [3]float64{cx, cy, z2}, r, rNeck, 8)
	tb.bottleGlass.AddFrustum([3]float64{cx, cy, z2}, [3]float64{cx, cy, z3}, rNeck, rNeck*1.05, 8)
	tb.oakWood.AddFrustum([3]float64{cx, cy, z3}, [3]float64{cx, cy, z3 + 0.014*scale}, rNeck*0.8, rNeck*0.8, 6)
}

// tavAddPlate places a shallow ceramic or pewter tavern trencher/plate on yBase.
func tavAddPlate(tb *tavBuilders, cx, yBase, cz, radius float64, pewter bool) {
	b := &tb.ceramicGlaze
	if pewter {
		b = &tb.pewterMetal
	}
	b.AddCylinderY(cx, cz, yBase, yBase+0.014, radius*0.72, radius, 12)
	b.AddCylinderY(cx, cz, yBase+0.014, yBase+0.022, radius, radius*0.94, 12)
}

// tavAddCandle places a wax candle with emissive flame and optional brass/iron saucer.
func tavAddCandle(tb *tavBuilders, cx, yBase, cz, height, radius float64, withHolder bool) {
	yWax := yBase
	if withHolder {
		tb.agedBrass.AddCylinderY(cx, cz, yBase, yBase+0.014, radius*2.1, radius*2.3, 10)
		tb.agedBrass.AddCylinderY(cx, cz, yBase+0.014, yBase+0.038, radius*1.15, radius*1.25, 10)
		yWax = yBase + 0.032
	}
	tb.candleWax.AddCylinderY(cx, cz, yWax, yWax+height, radius, radius*0.92, 10)
	// Tapered glowing flame teardrop.
	flameH := max(0.032, radius*2.4)
	flameR := max(0.010, radius*0.62)
	yFlame := yWax + height
	tb.candleFlame.AddCylinderY(cx, cz, yFlame, yFlame+flameH*0.35, flameR*0.55, flameR, 8)
	tb.candleFlame.AddCylinderY(cx, cz, yFlame+flameH*0.35, yFlame+flameH, flameR, 0.0, 8)
}

// tavAddLantern places a hexagonal wrought-iron & brass tavern candle lantern on yBase.
func tavAddLantern(tb *tavBuilders, cx, yBase, cz, scale float64) {
	r := 0.095 * scale
	h := 0.24 * scale
	// Base plinth & top cap.
	tb.wroughtIron.AddCylinderY(cx, cz, yBase, yBase+0.025*scale, r*1.08, r, 6)
	tb.wroughtIron.AddCylinderY(cx, cz, yBase+h*0.76, yBase+h*0.94, r*1.08, r*0.36, 6)
	tb.agedBrass.AddCylinderY(cx, cz, yBase+h*0.94, yBase+h, r*0.38, r*0.26, 8)
	// Four corner cage struts.
	for i := range 4 {
		a := float64(i)*math.Pi*0.5 + math.Pi*0.25
		px := cx + r*0.86*math.Cos(a)
		pz := cz + r*0.86*math.Sin(a)
		tb.wroughtIron.AddStrut([3]float64{px, yBase + 0.02*scale, pz}, [3]float64{px, yBase + h*0.78, pz}, 0.009*scale, 6)
	}
	// Warm candle inside the lantern.
	tavAddCandle(tb, cx, yBase+0.025*scale, cz, h*0.36, 0.024*scale, false)
}

// tavAddBarrelHorizontalZ emits a bulged oak ale/wine cask lying along Z centered at (cx, cy, cz),
// with iron hoops and a brass tap spigot on the +Z front head.
func tavAddBarrelHorizontalZ(tb *tavBuilders, cx, cy, cz, length, radius float64, withSpigot bool) {
	rEnd := radius * 0.84
	z0 := cz - length*0.5
	z1 := cz - length*0.18
	z2 := cz + length*0.18
	z3 := cz + length*0.5
	segs := 14
	tb.oakWood.AddFrustum([3]float64{cx, cy, z0}, [3]float64{cx, cy, z1}, rEnd, radius, segs)
	tb.oakWood.AddFrustum([3]float64{cx, cy, z1}, [3]float64{cx, cy, z2}, radius, radius, segs)
	tb.oakWood.AddFrustum([3]float64{cx, cy, z2}, [3]float64{cx, cy, z3}, radius, rEnd, segs)

	// Recessed dark timber end-caps (chime rim effect).
	tb.darkTimber.AddFrustum([3]float64{cx, cy, z0 - 0.012}, [3]float64{cx, cy, z0 + 0.008}, rEnd*0.90, rEnd*0.90, segs)
	tb.darkTimber.AddFrustum([3]float64{cx, cy, z3 - 0.008}, [3]float64{cx, cy, z3 + 0.012}, rEnd*0.90, rEnd*0.90, segs)

	// Four wrought-iron hoops hugging the cask profile.
	hoops := [][2]float64{
		{z0 + length*0.10, rEnd + (radius-rEnd)*0.32 + 0.010},
		{z0 + length*0.30, radius + 0.008},
		{z0 + length*0.70, radius + 0.008},
		{z0 + length*0.90, rEnd + (radius-rEnd)*0.32 + 0.010},
	}
	for _, hp := range hoops {
		tb.wroughtIron.AddFrustum([3]float64{cx, cy, hp[0] - 0.018}, [3]float64{cx, cy, hp[0] + 0.018}, hp[1], hp[1], segs)
	}

	if withSpigot {
		spY := cy - rEnd*0.34
		tb.agedBrass.AddFrustum([3]float64{cx, spY, z3}, [3]float64{cx, spY, z3 + 0.095}, 0.020, 0.015, 8)
		tb.agedBrass.AddCylinderY(cx, z3+0.075, spY-0.036, spY+0.004, 0.010, 0.012, 8)
		// T-handle valve on top of spigot.
		tb.agedBrass.AddCylinderY(cx, z3+0.055, spY+0.010, spY+0.055, 0.008, 0.008, 6)
		tb.agedBrass.AddStrut([3]float64{cx - 0.032, spY + 0.052, z3 + 0.055}, [3]float64{cx + 0.032, spY + 0.052, z3 + 0.055}, 0.007, 6)
	}
}

// tavAddChain emits a segmented wrought-iron chain from p0 to p1.
func tavAddChain(tb *tavBuilders, p0, p1 [3]float64, linkR float64) {
	d := tavSub3(p1, p0)
	dist := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
	if dist < 1e-4 {
		return
	}
	nLinks := max(3, int(math.Round(dist/0.075)))
	for i := range nLinks {
		t0 := float64(i) / float64(nLinks)
		t1 := float64(i+1) / float64(nLinks)
		a := tavAdd3(p0, tavScale3(d, t0))
		b := tavAdd3(p0, tavScale3(d, t1))
		r := linkR
		if i%2 == 1 {
			r = linkR * 1.28
		}
		tb.wroughtIron.AddStrut(a, b, r, 6)
	}
}

// ============================================================================
// Preset 1: bar-counter
// ============================================================================

func tavBuildBarCounter(tb *tavBuilders, w, d, h, clutter float64, rng *tavRNG) {
	hw, hd := w*0.5, d*0.5
	counterH := min(h*0.48, 1.12)
	if counterH < 0.85 {
		counterH = h * 0.48
	}
	counterDepth := d * 0.56
	frontZ := hd - 0.12
	backZ := frontZ - counterDepth

	// Kick plinth resting on Y=0.
	plinthH := 0.12
	tb.darkTimber.AddBox(-hw+0.06, hw-0.06, 0, plinthH, backZ+0.04, frontZ-0.02)

	// Main oak counter body.
	tb.oakWood.AddBox(-hw+0.04, hw-0.04, plinthH, counterH-0.07, backZ, frontZ)

	// Recessed carved decorative front panels framed by dark timber pilasters.
	panelCount := max(3, int(math.Round(w/0.62)))
	panelSpan := (w - 0.16) / float64(panelCount)
	for i := range panelCount + 1 {
		px := -hw + 0.08 + float64(i)*panelSpan
		tb.darkTimber.AddBox(px-0.045, px+0.045, plinthH, counterH-0.07, frontZ-0.01, frontZ+0.045)
	}
	// Horizontal dado rails across front.
	tb.darkTimber.AddBox(-hw+0.04, hw-0.04, plinthH, plinthH+0.07, frontZ-0.01, frontZ+0.038)
	tb.darkTimber.AddBox(-hw+0.04, hw-0.04, counterH-0.14, counterH-0.07, frontZ-0.01, frontZ+0.042)
	for i := range panelCount {
		px0 := -hw + 0.08 + float64(i)*panelSpan + 0.07
		px1 := -hw + 0.08 + float64(i+1)*panelSpan - 0.07
		tb.oakWood.AddBox(px0, px1, plinthH+0.11, counterH-0.18, frontZ, frontZ+0.026)
		// Wrought-iron stud in panel center.
		tb.wroughtIron.AddBox(0.5*(px0+px1)-0.018, 0.5*(px0+px1)+0.018, plinthH+0.11+(counterH-0.29-plinthH)*0.5, plinthH+0.11+(counterH-0.29-plinthH)*0.5+0.036, frontZ+0.024, frontZ+0.040)
	}

	// Thick overhanging carved oak bar top slab.
	tb.darkTimber.AddBox(-hw, hw, counterH-0.07, counterH, backZ-0.04, frontZ+0.11)

	// Short L-shaped return wing on the -X end for authentic tavern bar silhouette.
	if w >= 2.2 {
		wingW := min(0.68, w*0.24)
		wingBackZ := -hd + 0.06
		tb.darkTimber.AddBox(-hw+0.04, -hw+wingW-0.04, 0, plinthH, wingBackZ+0.04, backZ)
		tb.oakWood.AddBox(-hw+0.04, -hw+wingW, plinthH, counterH-0.07, wingBackZ, backZ)
		tb.darkTimber.AddBox(-hw, -hw+wingW+0.04, counterH-0.07, counterH, wingBackZ-0.04, backZ+0.02)
	}

	// Brass footrail along the +Z front face with mounting brackets.
	railY := 0.20
	railZ := frontZ + 0.14
	tb.agedBrass.AddStrut([3]float64{-hw + 0.14, railY, railZ}, [3]float64{hw - 0.14, railY, railZ}, 0.022, 10)
	bracketCount := max(3, panelCount)
	for i := range bracketCount {
		bx := -hw + 0.24 + (w-0.48)*float64(i)/float64(max(1, bracketCount-1))
		tb.agedBrass.AddStrut([3]float64{bx, railY, frontZ}, [3]float64{bx, railY, railZ}, 0.014, 8)
		tb.agedBrass.AddCylinderY(bx, railZ, 0, railY, 0.016, 0.016, 8)
	}

	// Back-bar tap keg rack resting along -Z side behind counter.
	rackZ := -hd + 0.22
	rackH := counterH * 0.72
	tb.darkTimber.AddBox(-hw*0.25, hw-0.12, 0, 0.08, rackZ-0.18, rackZ+0.18)
	tb.darkTimber.AddBox(-hw*0.25, hw-0.12, rackH-0.06, rackH, rackZ-0.16, rackZ+0.16)
	for _, rx := range []float64{-hw * 0.22, hw - 0.16} {
		tb.darkTimber.AddBox(rx-0.04, rx+0.04, 0, rackH, rackZ-0.15, rackZ+0.15)
	}
	kegCount := max(1, int(math.Round((w*0.55)*clutter/0.52)))
	kegSpan := (hw - 0.24) - (-hw * 0.14)
	if kegSpan > 0.35 && clutter > 0.05 {
		if kegCount > 3 {
			kegCount = 3
		}
		for ki := range kegCount {
			kx := -hw*0.14 + kegSpan*(float64(ki)+0.5)/float64(kegCount)
			tavAddBarrelHorizontalZ(tb, kx, rackH+0.18, rackZ, 0.42, 0.17, true)
		}
	}

	// Overhanging timber canopy/glassware shelf supported by corner posts.
	if h > counterH+0.65 {
		shelfY := h - 0.14
		for _, sx := range []float64{-hw + 0.12, hw - 0.12} {
			tb.darkTimber.AddBox(sx-0.055, sx+0.055, counterH, shelfY, backZ+0.04, backZ+0.15)
			// Iron corner strap at top of post.
			tb.wroughtIron.AddBox(sx-0.062, sx+0.062, shelfY-0.12, shelfY+0.02, backZ+0.03, backZ+0.16)
		}
		// Overhanging timber shelf & valance beam.
		tb.oakWood.AddBox(-hw, hw, shelfY, shelfY+0.07, backZ-0.06, frontZ-0.06)
		tb.darkTimber.AddBox(-hw-0.03, hw+0.03, shelfY+0.07, h, backZ-0.08, frontZ-0.02)
		// Bottles stored on top of the overhead shelf.
		shelfBottles := int(math.Round(float64(panelCount*2) * clutter))
		for bi := range shelfBottles {
			bx := -hw + 0.28 + (w-0.56)*float64(bi)/float64(max(1, shelfBottles-1))
			bz := backZ + 0.12 + rng.RangeF(-0.04, 0.04)
			tavAddBottle(tb, bx, shelfY+0.07, bz, rng.RangeF(0.88, 1.12))
		}
	}

	// Bar top clutter: pewter tankards, glass bottles, ceramic plates, and candle lantern.
	mugCount := int(math.Round(float64(panelCount+2) * clutter))
	for mi := range mugCount {
		mx := -hw + 0.30 + (w-0.60)*rng.NextF()
		mz := backZ + 0.14 + (counterDepth-0.22)*rng.NextF()
		if mi%3 == 0 {
			tavAddBottle(tb, mx, counterH, mz, rng.RangeF(0.90, 1.15))
		} else {
			tavAddTankard(tb, mx, counterH, mz, rng.RangeF(0.92, 1.10), rng.RangeF(0, 2*math.Pi))
		}
	}
	if clutter >= 0.25 {
		tavAddLantern(tb, hw-0.28, counterH, frontZ-0.16, 1.0)
	}
}

// ============================================================================
// Preset 2: hearth-fireplace
// ============================================================================

func tavBuildHearthFireplace(tb *tavBuilders, w, d, h, clutter float64, rng *tavRNG) {
	hw, hd := w*0.5, d*0.5
	hearthPadH := 0.14
	mantleY := min(h*0.48, 1.58)
	if mantleY < 1.15 {
		mantleY = h * 0.48
	}

	// Raised flagstone hearth slab resting on Y=0.
	tb.hearthStone.AddBox(-hw-0.08, hw+0.08, 0, hearthPadH, -hd, hd)
	// Cobblestone hearth curb stones along +Z front edge.
	curbCount := max(5, int(math.Round(w/0.32)))
	curbW := (w + 0.14) / float64(curbCount)
	for i := range curbCount {
		x0 := -hw - 0.07 + float64(i)*curbW + 0.012
		x1 := x0 + curbW - 0.024
		tb.hearthStone.AddBox(x0, x1, hearthPadH, hearthPadH+0.045+rng.RangeF(0, 0.012), hd-0.22, hd+0.02)
	}

	// Massive stone hearth piers flanking the firebox opening.
	pierW := w * 0.26
	bodyFrontZ := hd * 0.38
	bodyBackZ := -hd
	fireboxW := w - 2*pierW
	archSpringY := mantleY - fireboxW*0.36
	if archSpringY < hearthPadH+0.55 {
		archSpringY = hearthPadH + 0.55
	}

	// Left & right cobblestone piers.
	tb.hearthStone.AddBox(-hw, -hw+pierW, hearthPadH, mantleY, bodyBackZ, bodyFrontZ)
	tb.hearthStone.AddBox(hw-pierW, hw, hearthPadH, mantleY, bodyBackZ, bodyFrontZ)
	// Back firebrick wall.
	tb.hearthStone.AddBox(-hw+pierW, hw-pierW, hearthPadH, mantleY, bodyBackZ, bodyBackZ+d*0.26)

	// Segmented stone voussoir arch spanning the firebox opening.
	archSegs := 9
	archR := fireboxW * 0.5
	archThick := 0.18
	for i := range archSegs {
		a0 := math.Pi * float64(i) / float64(archSegs)
		a1 := math.Pi * float64(i+1) / float64(archSegs)
		am := 0.5 * (a0 + a1)
		sx := -archR * math.Cos(am)
		sy := archSpringY + archR*0.62*math.Sin(am)
		// Keystone slightly taller & protruding.
		extraZ := 0.02
		if i == archSegs/2 {
			extraZ = 0.055
		}
		tb.hearthStone.AddBox(sx-0.11, sx+0.11, sy-0.08, sy+archThick*0.65, bodyFrontZ-0.28, bodyFrontZ+extraZ)
	}
	// Spandrel stone fill above the arch up to the mantlepiece.
	tb.hearthStone.AddBox(-hw+pierW, hw-pierW, archSpringY+archR*0.56, mantleY, bodyBackZ, bodyFrontZ)

	// Protruding cobblestone courses on pier faces for rugged medieval texture.
	courses := max(4, int(math.Round((mantleY-hearthPadH)/0.24)))
	courseH := (mantleY - hearthPadH) / float64(courses)
	for ci := range courses {
		cy0 := hearthPadH + float64(ci)*courseH + 0.015
		cy1 := cy0 + courseH - 0.03
		for _, side := range []float64{-1, 1} {
			px := side * (hw - pierW*0.5)
			jitter := rng.RangeF(0.015, 0.045)
			tb.hearthStone.AddBox(px-pierW*0.44, px+pierW*0.44, cy0, cy1, bodyFrontZ-0.02, bodyFrontZ+jitter)
		}
	}

	// Heavy hand-hewn oak mantlepiece beam with timber corbel brackets.
	mantleH := 0.18
	tb.darkTimber.AddBox(-hw-0.14, hw+0.14, mantleY, mantleY+mantleH, bodyBackZ, bodyFrontZ+0.24)
	for _, side := range []float64{-1, 1} {
		cx := side * (hw - pierW*0.52)
		tb.darkTimber.AddTaperedBox(cx, bodyFrontZ+0.09, mantleY-0.24, mantleY, 0.14, 0.08, 0.16, 0.22)
	}

	// Tapered stone chimney hood rising from mantlepiece to h.
	hoodY0 := mantleY + mantleH
	hoodH := h - hoodY0
	if hoodH > 0.2 {
		hoodSplit := hoodY0 + hoodH*0.68
		tb.hearthStone.AddTaperedBox(0, 0.5*(bodyBackZ+bodyFrontZ), hoodY0, hoodSplit, w*0.92, bodyFrontZ-bodyBackZ, w*0.56, (bodyFrontZ-bodyBackZ)*0.68)
		tb.hearthStone.AddTaperedBox(0, 0.5*(bodyBackZ+bodyFrontZ), hoodSplit, h, w*0.56, (bodyFrontZ-bodyBackZ)*0.68, w*0.48, (bodyFrontZ-bodyBackZ)*0.60)
		// Decorative wrought-iron chimney strap band.
		tb.wroughtIron.AddBox(-w*0.30, w*0.30, hoodSplit-0.03, hoodSplit+0.03, bodyBackZ, bodyFrontZ-0.12)
	}

	// Wrought-iron andirons (fire dogs) inside the firebox.
	fireZ := 0.5 * (bodyBackZ + d*0.26 + bodyFrontZ)
	for _, side := range []float64{-1, 1} {
		ax := side * (fireboxW * 0.28)
		tb.wroughtIron.AddBox(ax-0.025, ax+0.025, hearthPadH, hearthPadH+0.05, fireZ-0.24, fireZ+0.24)
		tb.wroughtIron.AddCylinderY(ax, fireZ+0.22, hearthPadH, hearthPadH+0.36, 0.022, 0.016, 8)
		tb.agedBrass.AddCylinderY(ax, fireZ+0.22, hearthPadH+0.36, hearthPadH+0.42, 0.032, 0.018, 8)
	}

	// Glowing ember bed and stacked charred firelogs.
	tb.emberGlow.AddTaperedBox(0, fireZ, hearthPadH, hearthPadH+0.11, fireboxW*0.68, 0.40, fireboxW*0.46, 0.24)
	logLen := fireboxW * 0.62
	tb.darkTimber.AddStrut([3]float64{-logLen * 0.5, hearthPadH + 0.10, fireZ - 0.06}, [3]float64{logLen * 0.5, hearthPadH + 0.14, fireZ + 0.05}, 0.062, 8)
	tb.darkTimber.AddStrut([3]float64{-logLen * 0.42, hearthPadH + 0.16, fireZ + 0.08}, [3]float64{logLen * 0.44, hearthPadH + 0.12, fireZ - 0.08}, 0.056, 8)
	tb.darkTimber.AddStrut([3]float64{-logLen * 0.28, hearthPadH + 0.22, fireZ - 0.02}, [3]float64{logLen * 0.30, hearthPadH + 0.26, fireZ + 0.02}, 0.048, 8)
	// Dancing fire tongues above the logs.
	for fi := range 4 {
		fx := (-0.22 + 0.14*float64(fi)) * fireboxW
		fz := fireZ + rng.RangeF(-0.06, 0.06)
		fh := 0.22 + rng.RangeF(0.05, 0.16)
		tb.candleFlame.AddCylinderY(fx, fz, hearthPadH+0.16, hearthPadH+0.16+fh, 0.055, 0.0, 7)
	}

	// Mantlepiece clutter: candles, pewter tankards, ceramic plates.
	mantleTop := mantleY + mantleH
	mantleZ := bodyFrontZ + 0.06
	if clutter > 0.1 {
		tavAddCandle(tb, -hw+0.26, mantleTop, mantleZ, 0.16, 0.026, true)
		tavAddCandle(tb, hw-0.26, mantleTop, mantleZ, 0.18, 0.026, true)
	}
	if clutter >= 0.45 {
		tavAddTankard(tb, -hw*0.35, mantleTop, mantleZ, 1.05, 0.4)
		tavAddBottle(tb, hw*0.32, mantleTop, mantleZ, 1.0)
	}
	if clutter >= 0.75 {
		tavAddPlate(tb, 0, mantleTop, mantleZ-0.02, 0.12, false)
	}
}

// ============================================================================
// Preset 3: feast-table
// ============================================================================

func tavBuildFeastTable(tb *tavBuilders, w, d, h, clutter float64, rng *tavRNG) {
	hw := w * 0.5
	tableH := h
	tableDepth := d * 0.50
	if tableDepth > 1.05 {
		tableDepth = 1.05
	}
	htd := tableDepth * 0.5
	plankThick := 0.065

	// Multi-plank heavy oak tabletop with subtle gaps between planks.
	plankCount := 4
	plankW := tableDepth / float64(plankCount)
	for pi := range plankCount {
		pz0 := -htd + float64(pi)*plankW + 0.005
		pz1 := -htd + float64(pi+1)*plankW - 0.005
		tb.oakWood.AddBox(-hw, hw, tableH-plankThick, tableH, pz0, pz1)
	}
	// Under-table apron rails.
	tb.darkTimber.AddBox(-hw+0.14, hw-0.14, tableH-plankThick-0.09, tableH-plankThick, -htd+0.08, -htd+0.14)
	tb.darkTimber.AddBox(-hw+0.14, hw-0.14, tableH-plankThick-0.09, tableH-plankThick, htd-0.14, htd-0.08)

	// Wrought-iron corner bands & nail straps on all 4 corners of the tabletop.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (hw - 0.05)
			cz := sz * (htd - 0.05)
			tb.wroughtIron.AddBox(cx-0.06, cx+0.06, tableH-plankThick-0.008, tableH+0.006, cz-0.06, cz+0.06)
		}
	}

	// Heavy medieval trestle legs & central stretcher beam.
	trestleCount := 2
	if w >= 3.4 {
		trestleCount = 3
	}
	for ti := range trestleCount {
		tx := -hw*0.66 + (w*0.66)*float64(ti)/float64(max(1, trestleCount-1))
		// Bottom foot runner resting on Y=0.
		tb.darkTimber.AddBox(tx-0.06, tx+0.06, 0, 0.08, -htd+0.04, htd-0.04)
		// Twin vertical trestle posts.
		for _, sz := range []float64{-1, 1} {
			tb.darkTimber.AddBox(tx-0.055, tx+0.055, 0.08, tableH-plankThick, sz*(htd*0.58)-0.05, sz*(htd*0.58)+0.05)
		}
		// Upper cross bolster.
		tb.darkTimber.AddBox(tx-0.055, tx+0.055, tableH-plankThick-0.08, tableH-plankThick, -htd+0.06, htd-0.06)
	}
	// Longitudinal lower stretcher beam with wooden wedges.
	tb.darkTimber.AddBox(-hw*0.76, hw*0.76, 0.16, 0.25, -0.045, 0.045)

	// Wooden benches flanking both +Z and -Z sides of the table.
	benchH := tableH * 0.58
	benchD := min(0.32, (d-tableDepth)*0.42)
	if benchD < 0.22 {
		benchD = 0.22
	}
	benchOffsetZ := htd + benchD*0.5 + 0.10
	benchHW := hw * 0.92
	for _, side := range []float64{-1, 1} {
		bz := side * benchOffsetZ
		tb.oakWood.AddBox(-benchHW, benchHW, benchH-0.045, benchH, bz-benchD*0.5, bz+benchD*0.5)
		for _, lx := range []float64{-benchHW * 0.72, benchHW * 0.72} {
			tb.darkTimber.AddBox(lx-0.04, lx+0.04, 0, benchH-0.045, bz-benchD*0.42, bz+benchD*0.42)
		}
		tb.darkTimber.AddBox(-benchHW*0.78, benchHW*0.78, 0.12, 0.17, bz-0.025, bz+0.025)
	}

	// Tabletop clutter: plates, tankards, bottles, and central candlestick(s).
	if clutter >= 0.15 {
		candleCount := 1
		if w >= 2.4 && clutter >= 0.5 {
			candleCount = 2
		}
		for ci := range candleCount {
			cx := 0.0
			if candleCount == 2 {
				cx = (-0.30 + 0.60*float64(ci)) * hw
			}
			tavAddCandle(tb, cx, tableH, 0, 0.17, 0.024, true)
		}
	}
	seatsPerSide := max(2, int(math.Round(w/0.68)))
	for _, side := range []float64{-1, 1} {
		for si := range seatsPerSide {
			if rng.NextF() > clutter+0.15 {
				continue
			}
			px := -hw*0.74 + (w*0.74)*float64(si)/float64(max(1, seatsPerSide-1)) + rng.RangeF(-0.04, 0.04)
			pz := side * (htd * 0.56)
			tavAddPlate(tb, px, tableH, pz, 0.115, si%2 == 0)
			if rng.NextF() < clutter {
				tavAddTankard(tb, px+0.15, tableH, pz-side*0.06, rng.RangeF(0.92, 1.08), rng.RangeF(0, 2*math.Pi))
			}
		}
	}
	bottleCount := int(math.Round(3.0 * clutter))
	for range bottleCount {
		bx := rng.RangeF(-hw*0.65, hw*0.65)
		bz := rng.RangeF(-htd*0.25, htd*0.25)
		tavAddBottle(tb, bx, tableH, bz, rng.RangeF(0.90, 1.12))
	}
}

// ============================================================================
// Preset 4: wine-rack
// ============================================================================

func tavBuildWineRack(tb *tavBuilders, w, d, h, clutter float64, rng *tavRNG) {
	hw, hd := w*0.5, d*0.5
	postW := 0.075

	// Heavy timber frame: base plinth, 4 vertical corner posts, crown cornice.
	tb.darkTimber.AddBox(-hw, hw, 0, 0.10, -hd, hd)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (hw - postW*0.5)
			pz := sz * (hd - postW*0.5)
			tb.darkTimber.AddBox(px-postW*0.5, px+postW*0.5, 0.10, h-0.10, pz-postW*0.5, pz+postW*0.5)
		}
	}
	// Back plank panel.
	tb.oakWood.AddBox(-hw+0.04, hw-0.04, 0.10, h-0.10, -hd+0.01, -hd+0.045)
	// Crown molding at top.
	tb.darkTimber.AddBox(-hw-0.04, hw+0.04, h-0.10, h, -hd-0.03, hd+0.05)

	// Lower cask bay (bottom ~38% of height) holding stacked horizontal oak wine casks.
	caskDeckY := 0.10
	caskShelfTopY := h * 0.40
	tb.darkTimber.AddBox(-hw+0.04, hw-0.04, caskShelfTopY-0.055, caskShelfTopY, -hd+0.04, hd-0.02)

	caskCount := max(2, int(math.Round((w-0.24)/0.56)))
	if caskCount > 4 {
		caskCount = 4
	}
	caskR := min((caskShelfTopY-caskDeckY-0.18)*0.46, (w-0.28)/float64(caskCount)*0.44)
	if caskR < 0.12 {
		caskR = 0.12
	}
	caskLen := d * 0.86
	for ci := range caskCount {
		cx := -hw + 0.14 + (w-0.28)*(float64(ci)+0.5)/float64(caskCount)
		// Notched cradle cleats under each barrel.
		tb.darkTimber.AddBox(cx-caskR*0.65, cx-caskR*0.35, caskDeckY, caskDeckY+0.09, -hd*0.65, hd*0.65)
		tb.darkTimber.AddBox(cx+caskR*0.35, cx+caskR*0.65, caskDeckY, caskDeckY+0.09, -hd*0.65, hd*0.65)
		if clutter > 0.05 || ci == 0 {
			tavAddBarrelHorizontalZ(tb, cx, caskDeckY+0.07+caskR, 0.02, caskLen, caskR, true)
		}
	}

	// Upper bottle rack shelves with vertical dividers & reclining glass wine bottles.
	upperH := (h - 0.10) - caskShelfTopY
	shelfRows := max(3, int(math.Round(upperH/0.26)))
	rowH := upperH / float64(shelfRows)
	cols := max(4, int(math.Round((w-0.20)/0.22)))
	colW := (w - 0.20) / float64(cols)

	for ri := range shelfRows {
		sy := caskShelfTopY + float64(ri)*rowH
		if ri > 0 {
			tb.oakWood.AddBox(-hw+postW, hw-postW, sy-0.025, sy, -hd+0.05, hd-0.04)
		}
		for ci := range cols {
			bx := -hw + 0.10 + (float64(ci)+0.5)*colW
			// Vertical cubby divider every 2 columns.
			if ci > 0 && ci%2 == 0 {
				dx := -hw + 0.10 + float64(ci)*colW
				tb.oakWood.AddBox(dx-0.012, dx+0.012, sy, sy+rowH-0.025, -hd+0.06, hd-0.06)
			}
			// Populate cubby with 1-2 reclining bottles based on clutter.
			if rng.NextF() <= clutter+0.08 {
				tavAddBottleHorizontal(tb, bx, sy+0.055, 0.04, rng.RangeF(0.92, 1.08))
				if rowH >= 0.22 && rng.NextF() <= clutter*0.85 {
					tavAddBottleHorizontal(tb, bx+rng.RangeF(-0.015, 0.015), sy+0.135, 0.02, rng.RangeF(0.88, 1.04))
				}
			}
		}
	}

	// Wrought-iron corner brackets on the front top corners.
	for _, sx := range []float64{-1, 1} {
		tb.wroughtIron.AddBox(sx*(hw-0.14)-0.04, sx*(hw-0.14)+0.04, h-0.24, h-0.10, hd-0.02, hd+0.02)
	}
}

// ============================================================================
// Preset 5: wheel-chandelier
// ============================================================================

func tavBuildWheelChandelier(tb *tavBuilders, w, d, h, clutter float64, rng *tavRNG) {
	wheelR := min(w, d) * 0.44
	if wheelR < 0.35 {
		wheelR = 0.35
	}
	rimY := 0.12
	rimH := 0.095
	rimThick := 0.075
	segs := 16

	// Segmented oak wagon-wheel rim + wrought-iron outer tire band.
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		segLen := 2.0 * wheelR * math.Sin(math.Pi/float64(segs)) * 1.04
		cx := wheelR * math.Cos(am)
		cz := wheelR * math.Sin(am)
		tb.oakWood.AddRotatedBoxY(cx, cz, rimThick, segLen, rimY, rimY+rimH, -am)
		// Outer iron rim band.
		ix := (wheelR + rimThick*0.5 + 0.008) * math.Cos(am)
		iz := (wheelR + rimThick*0.5 + 0.008) * math.Sin(am)
		tb.wroughtIron.AddRotatedBoxY(ix, iz, 0.018, segLen*1.04, rimY+0.01, rimY+rimH-0.01, -am)
	}

	// Central iron & oak wheel hub.
	tb.darkTimber.AddCylinderY(0, 0, rimY-0.04, rimY+rimH+0.04, 0.11, 0.11, 12)
	tb.wroughtIron.AddCylinderY(0, 0, rimY-0.06, rimY-0.02, 0.09, 0.04, 10)
	tb.agedBrass.AddCylinderY(0, 0, rimY+rimH+0.04, rimY+rimH+0.09, 0.075, 0.055, 10)

	// 8 radial oak spokes connecting hub to rim.
	spokeCount := 8
	for i := range spokeCount {
		a := 2.0 * math.Pi * float64(i) / float64(spokeCount)
		p0 := [3]float64{0.08 * math.Cos(a), rimY + rimH*0.5, 0.08 * math.Sin(a)}
		p1 := [3]float64{(wheelR - rimThick*0.4) * math.Cos(a), rimY + rimH*0.5, (wheelR - rimThick*0.4) * math.Sin(a)}
		tb.oakWood.AddStrut(p0, p1, 0.024, 8)
	}

	// Wrought-iron sconces and glowing wax candles perched around the wheel rim.
	candleCount := max(4, int(math.Round(8.0*(0.4+0.6*clutter))))
	if candleCount > 10 {
		candleCount = 10
	}
	for i := range candleCount {
		a := 2.0 * math.Pi * float64(i) / float64(candleCount)
		sx := wheelR * math.Cos(a)
		sz := wheelR * math.Sin(a)
		// Iron sconce cup & drip pan.
		tb.wroughtIron.AddCylinderY(sx, sz, rimY+rimH, rimY+rimH+0.025, 0.052, 0.064, 10)
		tb.agedBrass.AddCylinderY(sx, sz, rimY+rimH+0.025, rimY+rimH+0.045, 0.036, 0.038, 10)
		ch := rng.RangeF(0.11, 0.19)
		tavAddCandle(tb, sx, rimY+rimH+0.040, sz, ch, 0.024, false)
	}

	// Converging wrought-iron hanging chains rising to the ceiling canopy ring at y=h.
	topY := max(h, rimY+0.90)
	canopyY := topY - 0.14
	tb.wroughtIron.AddCylinderY(0, 0, canopyY, topY, 0.085, 0.055, 10)
	tb.agedBrass.AddCylinderY(0, 0, canopyY-0.04, canopyY, 0.048, 0.048, 10)
	// Central drop chain from canopy to hub.
	tavAddChain(tb, [3]float64{0, rimY + rimH + 0.08, 0}, [3]float64{0, canopyY - 0.03, 0}, 0.015)
	// 4 outer suspension chains from wheel rim to canopy ring.
	for i := range 4 {
		a := float64(i)*math.Pi*0.5 + math.Pi*0.25
		pRim := [3]float64{wheelR * math.Cos(a), rimY + rimH, wheelR * math.Sin(a)}
		pTop := [3]float64{0.05 * math.Cos(a), canopyY - 0.02, 0.05 * math.Sin(a)}
		tavAddChain(tb, pRim, pTop, 0.013)
	}
}

// ============================================================================
// Preset 6: tavern-booth
// ============================================================================

func tavBuildTavernBooth(tb *tavBuilders, w, d, h, clutter float64, rng *tavRNG) {
	hw, hd := w*0.5, d*0.5
	seatH := 0.45
	seatD := min(0.48, d*0.28)
	tableH := 0.76
	tableD := d - 2*seatD - 0.36
	if tableD < 0.50 {
		tableD = d * 0.34
	}

	// Twin high-backed carved wooden benches facing each other along Z.
	for _, side := range []float64{-1, 1} {
		backOuterZ := side * hd
		backInnerZ := side * (hd - 0.075)
		z0, z1 := min(backOuterZ, backInnerZ), max(backOuterZ, backInnerZ)
		// High backrest frame & paneled wainscot.
		tb.darkTimber.AddBox(-hw, hw, 0, h-0.06, z0, z1)
		tb.darkTimber.AddBox(-hw-0.03, hw+0.03, h-0.06, h, z0-0.02, z1+0.02)
		// Recessed oak panels on the inner backrest face.
		panelCount := max(2, int(math.Round(w/0.55)))
		pSpan := (w - 0.16) / float64(panelCount)
		innerFaceZ := backInnerZ - side*0.012
		for pi := range panelCount {
			px0 := -hw + 0.08 + float64(pi)*pSpan + 0.04
			px1 := -hw + 0.08 + float64(pi+1)*pSpan - 0.04
			tb.oakWood.AddBox(px0, px1, seatH+0.12, h-0.14, min(backInnerZ, innerFaceZ), max(backInnerZ, innerFaceZ))
		}

		// Side wing cheek panels enclosing the booth ends.
		wingFrontZ := side * (hd - seatD - 0.06)
		wz0, wz1 := min(backOuterZ, wingFrontZ), max(backOuterZ, wingFrontZ)
		for _, sx := range []float64{-1, 1} {
			wx := sx * (hw - 0.035)
			tb.darkTimber.AddBox(wx-0.035, wx+0.035, 0, h*0.78, wz0, wz1)
		}

		// Bench seat box + upholstered linen cushion pad.
		seatFrontZ := side * (hd - seatD)
		sz0, sz1 := min(backInnerZ, seatFrontZ), max(backInnerZ, seatFrontZ)
		tb.oakWood.AddBox(-hw+0.06, hw-0.06, 0, seatH-0.045, sz0, sz1)
		tb.linenFabric.AddBox(-hw+0.08, hw-0.08, seatH-0.045, seatH+0.02, sz0+0.02, sz1-0.02)
	}

	// Narrow central oak booth table with pedestal trestles.
	tHW := hw * 0.88
	tHD := tableD * 0.5
	tb.oakWood.AddBox(-tHW, tHW, tableH-0.05, tableH, -tHD, tHD)
	for _, lx := range []float64{-tHW * 0.62, tHW * 0.62} {
		tb.darkTimber.AddBox(lx-0.045, lx+0.045, 0, 0.07, -tHD*0.85, tHD*0.85)
		tb.darkTimber.AddBox(lx-0.04, lx+0.04, 0.07, tableH-0.05, -0.045, 0.045)
	}
	tb.darkTimber.AddBox(-tHW*0.66, tHW*0.66, 0.14, 0.20, -0.035, 0.035)

	// Central brass/iron candle lantern & tabletop mugs/plates.
	if clutter >= 0.15 {
		tavAddLantern(tb, 0, tableH, 0, 0.95)
	}
	if clutter >= 0.35 {
		tavAddTankard(tb, -tHW*0.52, tableH, -tHD*0.35, 0.98, rng.RangeF(0, 2*math.Pi))
		tavAddTankard(tb, tHW*0.48, tableH, tHD*0.32, 0.96, rng.RangeF(0, 2*math.Pi))
	}
	if clutter >= 0.65 {
		tavAddPlate(tb, -tHW*0.46, tableH, tHD*0.38, 0.105, false)
		tavAddBottle(tb, tHW*0.58, tableH, -tHD*0.28, 0.95)
	}
}

// ============================================================================
// Preset 7: keg-stand
// ============================================================================

func tavBuildKegStand(tb *tavBuilders, w, d, h, clutter float64, rng *tavRNG) {
	hw := w * 0.5
	cradleH := min(h*0.48, 0.58)
	barrelR := min((h-cradleH)*0.48, w*0.21)
	if barrelR < 0.16 {
		barrelR = 0.16
	}
	barrelLen := min(d*0.82, 0.76)

	// Heavy notched timber cradle frame resting on Y=0.
	legX := []float64{-hw + 0.12, 0, hw - 0.12}
	for _, lx := range legX {
		// Vertical posts front and back.
		for _, sz := range []float64{-1, 1} {
			lz := sz * (barrelLen * 0.32)
			tb.darkTimber.AddBox(lx-0.045, lx+0.045, 0, cradleH, lz-0.045, lz+0.045)
		}
		// Side tie runner.
		tb.darkTimber.AddBox(lx-0.04, lx+0.04, 0.10, 0.17, -barrelLen*0.36, barrelLen*0.36)
	}
	// Longitudinal cradle rails supporting the barrels.
	for _, sz := range []float64{-1, 1} {
		lz := sz * (barrelLen * 0.32)
		tb.oakWood.AddBox(-hw+0.06, hw-0.06, cradleH-0.08, cradleH, lz-0.05, lz+0.05)
	}
	// Lower shelf deck for drip bucket & mugs.
	tb.oakWood.AddBox(-hw+0.10, hw-0.10, 0.14, 0.18, -barrelLen*0.34, barrelLen*0.34)

	// Dual tapped ale barrels resting on the notched cradle.
	for _, side := range []float64{-1, 1} {
		bx := side * (hw * 0.46)
		// Notched cradle chock blocks hugging the barrel underside.
		tb.darkTimber.AddBox(bx-barrelR*0.65, bx-barrelR*0.38, cradleH, cradleH+0.08, -barrelLen*0.36, barrelLen*0.36)
		tb.darkTimber.AddBox(bx+barrelR*0.38, bx+barrelR*0.65, cradleH, cradleH+0.08, -barrelLen*0.36, barrelLen*0.36)
		tavAddBarrelHorizontalZ(tb, bx, cradleH+barrelR*0.92, -0.02, barrelLen, barrelR, true)
	}

	// Wooden stave drip bucket with iron hoops resting on Y=0 under the front spigots.
	if clutter >= 0.15 {
		bktX := -hw * 0.46
		bktZ := barrelLen*0.5 + 0.04
		tb.oakWood.AddCylinderY(bktX, bktZ, 0, 0.24, 0.105, 0.132, 12)
		tb.wroughtIron.AddCylinderY(bktX, bktZ, 0.04, 0.065, 0.112, 0.115, 12)
		tb.wroughtIron.AddCylinderY(bktX, bktZ, 0.17, 0.195, 0.128, 0.131, 12)
	}

	// Pewter mugs & bottles on the lower shelf and floor.
	if clutter >= 0.30 {
		tavAddTankard(tb, hw*0.46, 0.18, barrelLen*0.18, 1.05, rng.RangeF(0, 2*math.Pi))
		tavAddTankard(tb, hw*0.26, 0.18, barrelLen*0.10, 0.95, rng.RangeF(0, 2*math.Pi))
	}
	if clutter >= 0.65 {
		tavAddBottle(tb, 0, 0.18, barrelLen*0.16, 1.0)
	}
}

// ============================================================================
// Preset 8: tavern-hall (complete miniature medieval tavern interior diorama)
// ============================================================================

func tavBuildTavernHall(tb *tavBuilders, w, d, h, clutter float64, rng *tavRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.12

	// Heavy oak plank floor deck resting on Y=0.
	plankCount := max(8, int(math.Round(d/0.45)))
	pDepth := d / float64(plankCount)
	for pi := range plankCount {
		pz0 := -hd + float64(pi)*pDepth + 0.008
		pz1 := -hd + float64(pi+1)*pDepth - 0.008
		tb.oakWood.AddBox(-hw, hw, 0, floorH, pz0, pz1)
	}
	// Perimeter dark timber floor sill beams.
	tb.darkTimber.AddBox(-hw-0.04, hw+0.04, 0, floorH+0.03, -hd-0.04, -hd+0.08)
	tb.darkTimber.AddBox(-hw-0.04, -hw+0.08, 0, floorH+0.03, -hd, hd)

	// Cutaway L-shaped back (-Z) and left (-X) tavern walls with half-timber framing.
	wallT := 0.18
	tb.hearthStone.AddBox(-hw, hw, floorH, h, -hd, -hd+wallT)
	tb.hearthStone.AddBox(-hw, -hw+wallT, floorH, h, -hd, hd)
	// Exposed dark timber wall posts & ceiling tie beams.
	for _, px := range []float64{-hw + 0.10, -hw * 0.35, hw * 0.35, hw - 0.10} {
		tb.darkTimber.AddBox(px-0.08, px+0.08, floorH, h, -hd+wallT-0.04, -hd+wallT+0.08)
	}
	tb.darkTimber.AddBox(-hw, hw, h-0.16, h, -hd, -hd+wallT+0.12)
	tb.darkTimber.AddBox(-hw, -hw+wallT+0.12, h-0.16, h, -hd, hd)
	// Overhead timber ceiling rafters spanning across the hall.
	for _, rx := range []float64{-hw * 0.5, 0, hw * 0.5} {
		tb.darkTimber.AddBox(rx-0.07, rx+0.07, h-0.18, h-0.02, -hd+wallT, hd-0.20)
	}

	// Helper to build a sub-preset into a temporary builder set and merge translated into tb.
	placeSub := func(ox, oy, oz float64, build func(sub *tavBuilders)) {
		var sub tavBuilders
		build(&sub)
		merge := func(dst, src *tavMeshBuilder) {
			base := uint32(len(dst.Pos))
			for i := range src.Pos {
				p := src.Pos[i]
				dst.Pos = append(dst.Pos, math3d.Vec3{
					X: p.X + float32(ox),
					Y: p.Y + float32(oy),
					Z: p.Z + float32(oz),
				})
				dst.Nrm = append(dst.Nrm, src.Nrm[i])
				dst.Uv = append(dst.Uv, src.Uv[i])
			}
			for _, idx := range src.Idx {
				dst.Idx = append(dst.Idx, base+idx)
			}
		}
		merge(&tb.oakWood, &sub.oakWood)
		merge(&tb.darkTimber, &sub.darkTimber)
		merge(&tb.wroughtIron, &sub.wroughtIron)
		merge(&tb.agedBrass, &sub.agedBrass)
		merge(&tb.hearthStone, &sub.hearthStone)
		merge(&tb.emberGlow, &sub.emberGlow)
		merge(&tb.candleWax, &sub.candleWax)
		merge(&tb.candleFlame, &sub.candleFlame)
		merge(&tb.pewterMetal, &sub.pewterMetal)
		merge(&tb.ceramicGlaze, &sub.ceramicGlaze)
		merge(&tb.bottleGlass, &sub.bottleGlass)
		merge(&tb.linenFabric, &sub.linenFabric)
	}

	// 1. Stone hearth fireplace centered on the back (-Z) wall.
	hearthW := min(2.1, w*0.34)
	hearthD := min(1.05, d*0.22)
	hearthH := h - floorH - 0.12
	placeSub(-hw*0.18, floorH, -hd+wallT+hearthD*0.5, func(sub *tavBuilders) {
		tavBuildHearthFireplace(sub, hearthW, hearthD, hearthH, clutter, rng)
	})

	// 2. Tall wine rack tucked into the back-right corner.
	rackW := min(1.65, w*0.26)
	rackD := min(0.58, d*0.14)
	rackH := min(2.25, h-floorH-0.24)
	placeSub(hw-rackW*0.5-0.18, floorH, -hd+wallT+rackD*0.5+0.04, func(sub *tavBuilders) {
		tavBuildWineRack(sub, rackW, rackD, rackH, clutter, rng)
	})

	// 3. Bar counter positioned along the left-front quadrant.
	barW := min(2.35, w*0.38)
	barD := min(1.15, d*0.24)
	barH := min(2.10, h-floorH-0.30)
	placeSub(-hw+wallT+barW*0.5+0.18, floorH, hd*0.32, func(sub *tavBuilders) {
		tavBuildBarCounter(sub, barW, barD, barH, clutter, rng)
	})

	// 4. Feast banquet table with benches in the right-center hall floor.
	tblW := min(2.25, w*0.36)
	tblD := min(1.55, d*0.32)
	placeSub(hw*0.38, floorH, hd*0.26, func(sub *tavBuilders) {
		tavBuildFeastTable(sub, tblW, tblD, 0.78, clutter, rng)
	})

	// 5. Suspended wagon-wheel chandelier hanging from the central ceiling rafter.
	chandW := min(1.25, w*0.22)
	chandH := min(1.20, (h-floorH)*0.38)
	chandY := h - 0.18 - chandH
	if chandY < floorH+1.65 {
		chandY = floorH + 1.65
	}
	placeSub(0.15, chandY, 0.10, func(sub *tavBuilders) {
		tavBuildWheelChandelier(sub, chandW, chandW, chandH, clutter, rng)
	})
}
