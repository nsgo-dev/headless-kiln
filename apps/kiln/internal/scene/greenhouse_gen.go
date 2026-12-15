package scene

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// Supported procedural botanical greenhouse and conservatory prop presets for BuildGreenhouse.
const (
	GreenhouseTypeGlassHouse      = "glass-house"
	GreenhouseTypePottingBench    = "potting-bench"
	GreenhouseTypeTerrariumDome   = "terrarium-dome"
	GreenhouseTypePlanterBed      = "planter-bed"
	GreenhouseTypeHangingBaskets  = "hanging-baskets"
	GreenhouseTypeWateringStation = "watering-station"
	GreenhouseTypeTrellisArbor    = "trellis-arbor"
	GreenhouseTypeConservatory    = "conservatory"
)

// Supported botanical architecture and material styles for BuildGreenhouse.
const (
	GreenhouseStyleVictorianIron  = "victorian-iron"
	GreenhouseStyleCottageCedar   = "cottage-cedar"
	GreenhouseStyleBotanicalWhite = "botanical-white"
	GreenhouseStyleHydroScifi     = "hydro-scifi"
)

// Default parameters for procedural botanical greenhouse generation.
const (
	DefaultGreenhouseType  = GreenhouseTypeGlassHouse
	DefaultGreenhouseStyle = GreenhouseStyleVictorianIron
	DefaultGreenhouseSeed  = int64(1)
)

// GreenhouseTypes returns all 8 supported greenhouse preset names in canonical order.
func GreenhouseTypes() []string {
	return []string{
		GreenhouseTypeGlassHouse,
		GreenhouseTypePottingBench,
		GreenhouseTypeTerrariumDome,
		GreenhouseTypePlanterBed,
		GreenhouseTypeHangingBaskets,
		GreenhouseTypeWateringStation,
		GreenhouseTypeTrellisArbor,
		GreenhouseTypeConservatory,
	}
}

// GreenhouseStyles returns all 4 supported greenhouse material styles in canonical order.
func GreenhouseStyles() []string {
	return []string{
		GreenhouseStyleVictorianIron,
		GreenhouseStyleCottageCedar,
		GreenhouseStyleBotanicalWhite,
		GreenhouseStyleHydroScifi,
	}
}

// GreenhouseOptions configures procedural botanical greenhouse and conservatory prop generation.
// All assets are ground-aligned with their bottom resting flush on Y = 0 and front facing +Z.
type GreenhouseOptions struct {
	Type   string  `json:"type"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// GreenhouseReport summarizes a generated procedural greenhouse asset.
type GreenhouseReport struct {
	Type        string   `json:"type"`
	Style       string   `json:"style"`
	Width       float64  `json:"width"`
	Depth       float64  `json:"depth"`
	Height      float64  `json:"height"`
	Seed        int64    `json:"seed"`
	Vertices    int      `json:"vertices"`
	Triangles   int      `json:"triangles"`
	Materials   []string `json:"materials"`
	Bounds      Box      `json:"bounds"`
	HasTangents bool     `json:"hasTangents"`
}

type grnhMatDef struct {
	color        math3d.Vec4
	roughness    float32
	metallic     float32
	emissive     math3d.Vec3
	transmission float32
	ior          float32
	alphaMode    render3d.AlphaMode
	doubleSided  bool
}

type grnhPalette struct {
	frameMetal    grnhMatDef
	brickMasonry  grnhMatDef
	cedarWood     grnhMatDef
	glassPane     grnhMatDef
	terracotta    grnhMatDef
	darkSoil      grnhMatDef
	foliageDeep   grnhMatDef
	foliageBright grnhMatDef
	blossomPetal  grnhMatDef
	brassCopper   grnhMatDef
	growLight     grnhMatDef
}

type grnhResolvedOpts struct {
	assetType string
	style     string
	width     float64
	depth     float64
	height    float64
	seed      int64
	palette   grnhPalette
}

func grnhDefaultDims(assetType string) (w, d, h float64) {
	switch assetType {
	case GreenhouseTypeGlassHouse:
		return 4.6, 5.6, 3.6
	case GreenhouseTypePottingBench:
		return 1.65, 0.78, 1.55
	case GreenhouseTypeTerrariumDome:
		return 1.25, 1.25, 1.85
	case GreenhouseTypePlanterBed:
		return 2.20, 1.05, 0.92
	case GreenhouseTypeHangingBaskets:
		return 1.85, 0.95, 2.15
	case GreenhouseTypeWateringStation:
		return 1.55, 0.95, 1.35
	case GreenhouseTypeTrellisArbor:
		return 2.15, 1.10, 2.55
	case GreenhouseTypeConservatory:
		return 7.2, 6.4, 4.2
	default:
		return 2.4, 2.4, 2.4
	}
}

func grnhHexColor(hex string, alpha float32) math3d.Vec4 {
	hex = strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(hex) != 6 {
		return math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: alpha}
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
		W: alpha,
	}
}

func grnhResolvePalette(style string) (grnhPalette, bool) {
	switch style {
	case GreenhouseStyleVictorianIron:
		return grnhPalette{
			frameMetal:    grnhMatDef{color: grnhHexColor("#223029", 1), roughness: 0.42, metallic: 0.84},
			brickMasonry:  grnhMatDef{color: grnhHexColor("#8e4635", 1), roughness: 0.86, metallic: 0.0},
			cedarWood:     grnhMatDef{color: grnhHexColor("#754b2f", 1), roughness: 0.74, metallic: 0.0},
			glassPane:     grnhMatDef{color: grnhHexColor("#d6efe7", 0.34), roughness: 0.08, metallic: 0.05, transmission: 0.72, ior: 1.52, alphaMode: render3d.AlphaBlend, doubleSided: true},
			terracotta:    grnhMatDef{color: grnhHexColor("#b85d3b", 1), roughness: 0.78, metallic: 0.0},
			darkSoil:      grnhMatDef{color: grnhHexColor("#3a281d", 1), roughness: 0.94, metallic: 0.0},
			foliageDeep:   grnhMatDef{color: grnhHexColor("#2c6b36", 1), roughness: 0.62, metallic: 0.0, doubleSided: true},
			foliageBright: grnhMatDef{color: grnhHexColor("#63a344", 1), roughness: 0.58, metallic: 0.0, doubleSided: true},
			blossomPetal:  grnhMatDef{color: grnhHexColor("#d9597a", 1), roughness: 0.52, metallic: 0.0, doubleSided: true},
			brassCopper:   grnhMatDef{color: grnhHexColor("#c49a45", 1), roughness: 0.30, metallic: 0.90},
			growLight:     grnhMatDef{color: grnhHexColor("#f5ead0", 1), roughness: 0.25, metallic: 0.0, emissive: math3d.Vec3{X: 0.25, Y: 0.20, Z: 0.12}},
		}, true
	case GreenhouseStyleCottageCedar:
		return grnhPalette{
			frameMetal:    grnhMatDef{color: grnhHexColor("#3c322a", 1), roughness: 0.48, metallic: 0.72},
			brickMasonry:  grnhMatDef{color: grnhHexColor("#a99679", 1), roughness: 0.88, metallic: 0.0},
			cedarWood:     grnhMatDef{color: grnhHexColor("#a26539", 1), roughness: 0.70, metallic: 0.0},
			glassPane:     grnhMatDef{color: grnhHexColor("#edf5ea", 0.32), roughness: 0.09, metallic: 0.04, transmission: 0.74, ior: 1.52, alphaMode: render3d.AlphaBlend, doubleSided: true},
			terracotta:    grnhMatDef{color: grnhHexColor("#c46842", 1), roughness: 0.76, metallic: 0.0},
			darkSoil:      grnhMatDef{color: grnhHexColor("#412d20", 1), roughness: 0.94, metallic: 0.0},
			foliageDeep:   grnhMatDef{color: grnhHexColor("#377538", 1), roughness: 0.60, metallic: 0.0, doubleSided: true},
			foliageBright: grnhMatDef{color: grnhHexColor("#7cb34b", 1), roughness: 0.56, metallic: 0.0, doubleSided: true},
			blossomPetal:  grnhMatDef{color: grnhHexColor("#e89a3c", 1), roughness: 0.50, metallic: 0.0, doubleSided: true},
			brassCopper:   grnhMatDef{color: grnhHexColor("#c77346", 1), roughness: 0.32, metallic: 0.88},
			growLight:     grnhMatDef{color: grnhHexColor("#faf2dc", 1), roughness: 0.28, metallic: 0.0, emissive: math3d.Vec3{X: 0.18, Y: 0.16, Z: 0.10}},
		}, true
	case GreenhouseStyleBotanicalWhite:
		return grnhPalette{
			frameMetal:    grnhMatDef{color: grnhHexColor("#eae9e2", 1), roughness: 0.34, metallic: 0.28},
			brickMasonry:  grnhMatDef{color: grnhHexColor("#cfc7b8", 1), roughness: 0.82, metallic: 0.0},
			cedarWood:     grnhMatDef{color: grnhHexColor("#b7a184", 1), roughness: 0.68, metallic: 0.0},
			glassPane:     grnhMatDef{color: grnhHexColor("#e3f3f9", 0.30), roughness: 0.06, metallic: 0.05, transmission: 0.78, ior: 1.52, alphaMode: render3d.AlphaBlend, doubleSided: true},
			terracotta:    grnhMatDef{color: grnhHexColor("#c77858", 1), roughness: 0.74, metallic: 0.0},
			darkSoil:      grnhMatDef{color: grnhHexColor("#3c2b21", 1), roughness: 0.93, metallic: 0.0},
			foliageDeep:   grnhMatDef{color: grnhHexColor("#266c45", 1), roughness: 0.58, metallic: 0.0, doubleSided: true},
			foliageBright: grnhMatDef{color: grnhHexColor("#59ad66", 1), roughness: 0.54, metallic: 0.0, doubleSided: true},
			blossomPetal:  grnhMatDef{color: grnhHexColor("#9e72cf", 1), roughness: 0.48, metallic: 0.0, doubleSided: true},
			brassCopper:   grnhMatDef{color: grnhHexColor("#d9b45b", 1), roughness: 0.26, metallic: 0.92},
			growLight:     grnhMatDef{color: grnhHexColor("#f6f8f4", 1), roughness: 0.22, metallic: 0.0, emissive: math3d.Vec3{X: 0.16, Y: 0.16, Z: 0.14}},
		}, true
	case GreenhouseStyleHydroScifi:
		return grnhPalette{
			frameMetal:    grnhMatDef{color: grnhHexColor("#3a4957", 1), roughness: 0.28, metallic: 0.88},
			brickMasonry:  grnhMatDef{color: grnhHexColor("#3e464f", 1), roughness: 0.72, metallic: 0.12},
			cedarWood:     grnhMatDef{color: grnhHexColor("#4c5b66", 1), roughness: 0.46, metallic: 0.35},
			glassPane:     grnhMatDef{color: grnhHexColor("#9de9f7", 0.36), roughness: 0.07, metallic: 0.08, transmission: 0.74, ior: 1.55, alphaMode: render3d.AlphaBlend, doubleSided: true},
			terracotta:    grnhMatDef{color: grnhHexColor("#c7cfd6", 1), roughness: 0.38, metallic: 0.22},
			darkSoil:      grnhMatDef{color: grnhHexColor("#2b3230", 1), roughness: 0.88, metallic: 0.0},
			foliageDeep:   grnhMatDef{color: grnhHexColor("#1d7c58", 1), roughness: 0.52, metallic: 0.0, doubleSided: true},
			foliageBright: grnhMatDef{color: grnhHexColor("#44c986", 1), roughness: 0.48, metallic: 0.0, doubleSided: true},
			blossomPetal:  grnhMatDef{color: grnhHexColor("#e35bd6", 1), roughness: 0.42, metallic: 0.0, doubleSided: true},
			brassCopper:   grnhMatDef{color: grnhHexColor("#89a9bc", 1), roughness: 0.24, metallic: 0.92},
			growLight:     grnhMatDef{color: grnhHexColor("#f0a6ff", 1), roughness: 0.18, metallic: 0.0, emissive: math3d.Vec3{X: 2.1, Y: 0.65, Z: 2.4}},
		}, true
	default:
		return grnhPalette{}, false
	}
}

func grnhResolveOpts(opts GreenhouseOptions) (grnhResolvedOpts, error) {
	assetType := strings.ToLower(strings.TrimSpace(opts.Type))
	if assetType == "" {
		assetType = DefaultGreenhouseType
	}
	validType := false
	for _, t := range GreenhouseTypes() {
		if assetType == t {
			validType = true
			break
		}
	}
	if !validType {
		return grnhResolvedOpts{}, fmt.Errorf("unknown greenhouse type %q (want one of: %s)", opts.Type, strings.Join(GreenhouseTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultGreenhouseStyle
	}
	pal, ok := grnhResolvePalette(style)
	if !ok {
		return grnhResolvedOpts{}, fmt.Errorf("unknown greenhouse style %q (want one of: %s)", opts.Style, strings.Join(GreenhouseStyles(), ", "))
	}

	dw, dd, dh := grnhDefaultDims(assetType)
	w, d, h := opts.Width, opts.Depth, opts.Height
	if w < 0 || math.IsNaN(w) || math.IsInf(w, 0) {
		return grnhResolvedOpts{}, fmt.Errorf("width must be positive, got %v", opts.Width)
	}
	if d < 0 || math.IsNaN(d) || math.IsInf(d, 0) {
		return grnhResolvedOpts{}, fmt.Errorf("depth must be positive, got %v", opts.Depth)
	}
	if h < 0 || math.IsNaN(h) || math.IsInf(h, 0) {
		return grnhResolvedOpts{}, fmt.Errorf("height must be positive, got %v", opts.Height)
	}
	if w == 0 {
		w = dw
	}
	if d == 0 {
		d = dd
	}
	if h == 0 {
		h = dh
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultGreenhouseSeed
	}

	return grnhResolvedOpts{
		assetType: assetType,
		style:     style,
		width:     w,
		depth:     d,
		height:    h,
		seed:      seed,
		palette:   pal,
	}, nil
}

// ============================================================================
// Deterministic RNG and Low-Level Mesh Builders (all grnh-prefixed)
// ============================================================================

type grnhRNG struct {
	state uint64
}

func grnhNewRNG(seed int64) *grnhRNG {
	s := uint64(seed) ^ 0x517cc1b727220a95
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &grnhRNG{state: s}
}

func (r *grnhRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *grnhRNG) float01() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *grnhRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float01()
}

type grnhMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func grnhSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func grnhAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func grnhScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func grnhCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func grnhNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func grnhTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *grnhMeshBuilder) addVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.uv = append(b.uv, uv)
	return id
}

func (b *grnhMeshBuilder) addTri(p0, p1, p2, n [3]float64) {
	nn := grnhNormalize3(n)
	i0 := b.addVertex(p0, nn, grnhTriplanarUV(p0, nn))
	i1 := b.addVertex(p1, nn, grnhTriplanarUV(p1, nn))
	i2 := b.addVertex(p2, nn, grnhTriplanarUV(p2, nn))
	b.idx = append(b.idx, i0, i1, i2)
}

func (b *grnhMeshBuilder) addQuad(p0, p1, p2, p3, n [3]float64) {
	nn := grnhNormalize3(n)
	i0 := b.addVertex(p0, nn, grnhTriplanarUV(p0, nn))
	i1 := b.addVertex(p1, nn, grnhTriplanarUV(p1, nn))
	i2 := b.addVertex(p2, nn, grnhTriplanarUV(p2, nn))
	i3 := b.addVertex(p3, nn, grnhTriplanarUV(p3, nn))
	b.idx = append(b.idx, i0, i1, i2, i0, i2, i3)
}

func (b *grnhMeshBuilder) addBox(x0, x1, y0, y1, z0, z1 float64) {
	if x1 <= x0+1e-7 || y1 <= y0+1e-7 || z1 <= z0+1e-7 {
		return
	}
	b.addQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0})
	b.addQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0})
	b.addQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1})
	b.addQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1})
	b.addQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0})
	b.addQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0})
}

func (b *grnhMeshBuilder) addRotatedBoxY(cx, cz, sx, sz, y0, y1, yawRad float64) {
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
	b.addQuad(xf(-hx, y1, hz), xf(hx, y1, hz), xf(hx, y1, -hz), xf(-hx, y1, -hz), [3]float64{0, 1, 0})
	b.addQuad(xf(-hx, y0, -hz), xf(hx, y0, -hz), xf(hx, y0, hz), xf(-hx, y0, hz), [3]float64{0, -1, 0})
	b.addQuad(xf(-hx, y0, hz), xf(hx, y0, hz), xf(hx, y1, hz), xf(-hx, y1, hz), nxf(0, 0, 1))
	b.addQuad(xf(hx, y0, -hz), xf(-hx, y0, -hz), xf(-hx, y1, -hz), xf(hx, y1, -hz), nxf(0, 0, -1))
	b.addQuad(xf(hx, y0, hz), xf(hx, y0, -hz), xf(hx, y1, -hz), xf(hx, y1, hz), nxf(1, 0, 0))
	b.addQuad(xf(-hx, y0, -hz), xf(-hx, y0, hz), xf(-hx, y1, hz), xf(-hx, y1, -hz), nxf(-1, 0, 0))
}

func (b *grnhMeshBuilder) addCylinderY(cx, cz, y0, y1, rBot, rTop float64, segs int) {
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
			b.addTri(pb1, pb0, [3]float64{cx, y1, cz}, nSide)
		} else if rBot <= 1e-6 {
			b.addTri([3]float64{cx, y0, cz}, pt0, pt1, nSide)
		} else {
			b.addQuad(pb1, pb0, pt0, pt1, nSide)
		}
		if rBot > 1e-6 {
			b.addTri([3]float64{cx, y0, cz}, pb0, pb1, [3]float64{0, -1, 0})
		}
		if rTop > 1e-6 {
			b.addTri([3]float64{cx, y1, cz}, pt1, pt0, [3]float64{0, 1, 0})
		}
	}
}

func (b *grnhMeshBuilder) addFrustum(p0, p1 [3]float64, r0, r1 float64, segs int) {
	if (r0 <= 1e-7 && r1 <= 1e-7) || segs < 3 {
		return
	}
	axis := grnhSub3(p1, p0)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length <= 1e-7 {
		return
	}
	dir := grnhScale3(axis, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := grnhNormalize3(grnhCross3(up, dir))
	v := grnhNormalize3(grnhCross3(dir, u))

	dr := r0 - r1
	slopeLen := math.Hypot(length, dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)

		dir0 := grnhAdd3(grnhScale3(u, math.Cos(a0)), grnhScale3(v, math.Sin(a0)))
		dir1 := grnhAdd3(grnhScale3(u, math.Cos(a1)), grnhScale3(v, math.Sin(a1)))
		dirM := grnhAdd3(grnhScale3(u, math.Cos(am)), grnhScale3(v, math.Sin(am)))

		q0 := grnhAdd3(p0, grnhScale3(dir0, r0))
		q1 := grnhAdd3(p0, grnhScale3(dir1, r0))
		t0 := grnhAdd3(p1, grnhScale3(dir0, r1))
		t1 := grnhAdd3(p1, grnhScale3(dir1, r1))

		nSide := grnhNormalize3(grnhAdd3(grnhScale3(dirM, nRadial), grnhScale3(dir, nAxial)))
		if r1 <= 1e-6 {
			b.addTri(q0, q1, p1, nSide)
		} else if r0 <= 1e-6 {
			b.addTri(p0, t1, t0, nSide)
		} else {
			b.addQuad(q0, q1, t1, t0, nSide)
		}
		if r0 > 1e-6 {
			b.addTri(p0, q1, q0, grnhScale3(dir, -1))
		}
		if r1 > 1e-6 {
			b.addTri(p1, t0, t1, dir)
		}
	}
}

func (b *grnhMeshBuilder) addStrut(p0, p1 [3]float64, r float64, segs int) {
	b.addFrustum(p0, p1, r, r, segs)
}

func (b *grnhMeshBuilder) addEllipsoid(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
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
				n := grnhCross3(grnhSub3(p11, p00), grnhSub3(p10, p00))
				b.addTri(p00, p11, p10, n)
			} else if r == rings-1 {
				n := grnhCross3(grnhSub3(p01, p00), grnhSub3(p10, p00))
				b.addTri(p00, p01, p10, n)
			} else {
				n := grnhCross3(grnhSub3(p01, p00), grnhSub3(p10, p00))
				b.addQuad(p00, p01, p11, p10, n)
			}
		}
	}
}

// addPane emits a thin rectangular slab oriented between two horizontal endpoints and two heights,
// or a sloped roof panel with explicit corners and thickness along its normal.
func (b *grnhMeshBuilder) addSlopedPanel(p0, p1, p2, p3 [3]float64, thick float64) {
	n := grnhNormalize3(grnhCross3(grnhSub3(p1, p0), grnhSub3(p3, p0)))
	off := grnhScale3(n, thick*0.5)
	a0 := grnhAdd3(p0, off)
	a1 := grnhAdd3(p1, off)
	a2 := grnhAdd3(p2, off)
	a3 := grnhAdd3(p3, off)
	b0 := grnhSub3(p0, off)
	b1 := grnhSub3(p1, off)
	b2 := grnhSub3(p2, off)
	b3 := grnhSub3(p3, off)
	b.addQuad(a0, a1, a2, a3, n)
	b.addQuad(b3, b2, b1, b0, grnhScale3(n, -1))
	n01 := grnhCross3(grnhSub3(a1, a0), grnhSub3(b0, a0))
	b.addQuad(a0, b0, b1, a1, n01)
	n12 := grnhCross3(grnhSub3(a2, a1), grnhSub3(b1, a1))
	b.addQuad(a1, b1, b2, a2, n12)
	n23 := grnhCross3(grnhSub3(a3, a2), grnhSub3(b2, a2))
	b.addQuad(a2, b2, b3, a3, n23)
	n30 := grnhCross3(grnhSub3(a0, a3), grnhSub3(b3, a3))
	b.addQuad(a3, b3, b0, a0, n30)
}

type grnhBuilders struct {
	frameMetal    grnhMeshBuilder
	brickMasonry  grnhMeshBuilder
	cedarWood     grnhMeshBuilder
	glassPane     grnhMeshBuilder
	terracotta    grnhMeshBuilder
	darkSoil      grnhMeshBuilder
	foliageDeep   grnhMeshBuilder
	foliageBright grnhMeshBuilder
	blossomPetal  grnhMeshBuilder
	brassCopper   grnhMeshBuilder
	growLight     grnhMeshBuilder
}

func grnhMergeBuilders(dst, src *grnhBuilders, ox, oy, oz float64) {
	merge := func(d, s *grnhMeshBuilder) {
		base := uint32(len(d.pos))
		for i := range s.pos {
			p := s.pos[i]
			d.pos = append(d.pos, math3d.Vec3{
				X: p.X + float32(ox),
				Y: p.Y + float32(oy),
				Z: p.Z + float32(oz),
			})
			d.nrm = append(d.nrm, s.nrm[i])
			d.uv = append(d.uv, s.uv[i])
		}
		for _, idx := range s.idx {
			d.idx = append(d.idx, base+idx)
		}
	}
	merge(&dst.frameMetal, &src.frameMetal)
	merge(&dst.brickMasonry, &src.brickMasonry)
	merge(&dst.cedarWood, &src.cedarWood)
	merge(&dst.glassPane, &src.glassPane)
	merge(&dst.terracotta, &src.terracotta)
	merge(&dst.darkSoil, &src.darkSoil)
	merge(&dst.foliageDeep, &src.foliageDeep)
	merge(&dst.foliageBright, &src.foliageBright)
	merge(&dst.blossomPetal, &src.blossomPetal)
	merge(&dst.brassCopper, &src.brassCopper)
	merge(&dst.growLight, &src.growLight)
}

// ============================================================================
// Public Build Entry Points
// ============================================================================

// BuildGreenhouse generates a deterministic, ground-aligned (Y=0) procedural botanical
// greenhouse or conservatory prop asset with clean outward unit normals, UVs, tangents,
// and rich multi-material PBR slots.
func BuildGreenhouse(opts GreenhouseOptions) (*scenemodel.Built, GreenhouseReport, error) {
	norm, err := grnhResolveOpts(opts)
	if err != nil {
		return nil, GreenhouseReport{}, err
	}

	rng := grnhNewRNG(norm.seed)
	var gb grnhBuilders

	switch norm.assetType {
	case GreenhouseTypeGlassHouse:
		grnhBuildGlassHouse(&gb, norm.width, norm.depth, norm.height, false, rng)
	case GreenhouseTypePottingBench:
		grnhBuildPottingBench(&gb, norm.width, norm.depth, norm.height, rng)
	case GreenhouseTypeTerrariumDome:
		grnhBuildTerrariumDome(&gb, norm.width, norm.depth, norm.height, rng)
	case GreenhouseTypePlanterBed:
		grnhBuildPlanterBed(&gb, norm.width, norm.depth, norm.height, rng)
	case GreenhouseTypeHangingBaskets:
		grnhBuildHangingBaskets(&gb, norm.width, norm.depth, norm.height, rng)
	case GreenhouseTypeWateringStation:
		grnhBuildWateringStation(&gb, norm.width, norm.depth, norm.height, rng)
	case GreenhouseTypeTrellisArbor:
		grnhBuildTrellisArbor(&gb, norm.width, norm.depth, norm.height, rng)
	case GreenhouseTypeConservatory:
		grnhBuildConservatory(&gb, norm.width, norm.depth, norm.height, rng)
	}

	type grnhSlot struct {
		name    string
		builder *grnhMeshBuilder
		mat     grnhMatDef
	}
	pal := norm.palette
	slots := []grnhSlot{
		{name: "frame_metal", builder: &gb.frameMetal, mat: pal.frameMetal},
		{name: "brick_masonry", builder: &gb.brickMasonry, mat: pal.brickMasonry},
		{name: "cedar_wood", builder: &gb.cedarWood, mat: pal.cedarWood},
		{name: "glass_pane", builder: &gb.glassPane, mat: pal.glassPane},
		{name: "terracotta", builder: &gb.terracotta, mat: pal.terracotta},
		{name: "dark_soil", builder: &gb.darkSoil, mat: pal.darkSoil},
		{name: "foliage_deep", builder: &gb.foliageDeep, mat: pal.foliageDeep},
		{name: "foliage_bright", builder: &gb.foliageBright, mat: pal.foliageBright},
		{name: "blossom_petal", builder: &gb.blossomPetal, mat: pal.blossomPetal},
		{name: "brass_copper", builder: &gb.brassCopper, mat: pal.brassCopper},
		{name: "grow_light", builder: &gb.growLight, mat: pal.growLight},
	}

	// Enforce exact Y=0 ground alignment across all builders.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, p := range sl.builder.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-6 {
		shiftY := float32(-minY)
		for _, sl := range slots {
			for i := range sl.builder.pos {
				sl.builder.pos[i].Y += shiftY
			}
		}
	}

	var (
		parts       []scenemodel.Part
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasTangents = true
		bounds      = Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.builder.pos) == 0 || len(sl.builder.idx) == 0 {
			continue
		}
		mesh := render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   sl.builder.idx,
		}
		if err := regeneratePartTangents(&mesh); err != nil {
			return nil, GreenhouseReport{}, fmt.Errorf("scene: greenhouse %s %s tangents: %w", norm.assetType, sl.name, err)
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
			BaseColor:    sl.mat.color,
			Roughness:    sl.mat.roughness,
			Metallic:     sl.mat.metallic,
			Emissive:     sl.mat.emissive,
			Transmission: sl.mat.transmission,
			IOR:          sl.mat.ior,
			AlphaMode:    sl.mat.alphaMode,
			DoubleSided:  sl.mat.doubleSided,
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
		return nil, GreenhouseReport{}, fmt.Errorf("scene: greenhouse %q produced no geometry", norm.assetType)
	}

	nodeName := "greenhouse_" + strings.ReplaceAll(norm.assetType, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, GreenhouseReport{}, err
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

	rep := GreenhouseReport{
		Type:        norm.assetType,
		Style:       norm.style,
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
	return built, rep, nil
}

// BuildGreenhouseSceneDoc builds a companion NSGo Game v4 SceneDoc with botanical daylight
// (or hydroponic studio lighting for hydro-scifi) and hero framing for the generated asset.
func BuildGreenhouseSceneDoc(glbRelPath string, rep GreenhouseReport) *sceneformat.SceneDoc {
	cx := 0.5 * (rep.Bounds.Min[0] + rep.Bounds.Max[0])
	cy := 0.5 * (rep.Bounds.Min[1] + rep.Bounds.Max[1])
	cz := 0.5 * (rep.Bounds.Min[2] + rep.Bounds.Max[2])

	dx := rep.Bounds.Max[0] - rep.Bounds.Min[0]
	dy := rep.Bounds.Max[1] - rep.Bounds.Min[1]
	dz := rep.Bounds.Max[2] - rep.Bounds.Min[2]
	radius := 0.5 * math.Sqrt(dx*dx+dy*dy+dz*dz)
	if radius < 0.75 {
		radius = 0.75
	}

	camDist := radius * 2.55
	camX := cx + camDist*0.60
	camY := cy + radius*0.48
	camZ := cz + camDist*0.80
	camPitch, camYaw := lookAtEuler(camX, camY, camZ, cx, cy, cz)

	ovX := cx - camDist*0.65
	ovY := cy + radius*1.20
	ovZ := cz + camDist*0.68
	ovPitch, ovYaw := lookAtEuler(ovX, ovY, ovZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(math.Max(150, camDist*14))

	zenith := "#6fa7d8"
	horizon := "#dfeee6"
	ground := "#5c7056"
	keyColor := "#fff3d6"
	fillColor := "#b7e0d4"
	rimColor := "#d8f0c8"
	ambColor := "#a8c7b8"
	keyInt := float32(2.6)
	fillInt := float32(1.1)
	rimInt := float32(0.85)
	ambInt := float32(0.36)
	iblInt := float32(0.55)
	expVal := float32(1.04)

	if rep.Style == GreenhouseStyleHydroScifi {
		zenith = "#0e1824"
		horizon = "#1e3447"
		ground = "#121a22"
		keyColor = "#d9f4ff"
		fillColor = "#d08aff"
		rimColor = "#58e8d8"
		ambColor = "#5c7a91"
		keyInt = float32(2.3)
		fillInt = float32(1.35)
		rimInt = float32(1.15)
		ambInt = float32(0.28)
		iblInt = float32(0.45)
	}

	keyPos := [3]float64{cx + radius*2.8, cy + radius*3.2, cz + radius*2.4}
	keyPitch, keyYaw := lookAtEuler(keyPos[0], keyPos[1], keyPos[2], cx, cy, cz)

	fillPos := [3]float64{cx - radius*2.4, cy + radius*1.5, cz + radius*2.2}
	fillPitch, fillYaw := lookAtEuler(fillPos[0], fillPos[1], fillPos[2], cx, cy, cz)

	rimPos := [3]float64{cx - radius*1.8, cy + radius*2.6, cz - radius*3.0}
	rimPitch, rimYaw := lookAtEuler(rimPos[0], rimPos[1], rimPos[2], cx, cy, cz)

	assetID := "greenhouse_" + strings.ReplaceAll(rep.Type, "-", "_")
	title := "Botanical Greenhouse " + strings.ToUpper(rep.Type[:1]) + rep.Type[1:]

	return &sceneformat.SceneDoc{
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
						Name: "Greenhouse Hero Camera",
						X:    roundF32Signed(camX),
						Y:    roundF32Signed(camY),
						PosZ: roundF32Signed(camZ),
						RotX: roundF32Signed(camPitch),
						RotY: roundF32Signed(camYaw),
						Camera: &sceneformat.Camera3DDoc{
							FOV:     &fov,
							Near:    &near,
							Far:     &far,
							Current: true,
						},
					},
					{
						ID:   "overview_cam",
						Name: "Greenhouse Overview Camera",
						X:    roundF32Signed(ovX),
						Y:    roundF32Signed(ovY),
						PosZ: roundF32Signed(ovZ),
						RotX: roundF32Signed(ovPitch),
						RotY: roundF32Signed(ovYaw),
						Camera: &sceneformat.Camera3DDoc{
							FOV:  &fov,
							Near: &near,
							Far:  &far,
						},
					},
					{
						ID:   "sun_key",
						Name: "Botanical Key Light",
						X:    roundF32Signed(keyPos[0]),
						Y:    roundF32Signed(keyPos[1]),
						PosZ: roundF32Signed(keyPos[2]),
						RotX: roundF32Signed(keyPitch),
						RotY: roundF32Signed(keyYaw),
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
						ID:   "conservatory_fill",
						Name: "Conservatory Fill Light",
						X:    roundF32Signed(fillPos[0]),
						Y:    roundF32Signed(fillPos[1]),
						PosZ: roundF32Signed(fillPos[2]),
						RotX: roundF32Signed(fillPitch),
						RotY: roundF32Signed(fillYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     fillColor,
							Intensity: &fillInt,
						},
					},
					{
						ID:   "foliage_rim",
						Name: "Foliage Rim Light",
						X:    roundF32Signed(rimPos[0]),
						Y:    roundF32Signed(rimPos[1]),
						PosZ: roundF32Signed(rimPos[2]),
						RotX: roundF32Signed(rimPitch),
						RotY: roundF32Signed(rimYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     rimColor,
							Intensity: &rimInt,
						},
					},
					{
						ID:     assetID,
						Name:   title,
						Groups: []string{"greenhouse", rep.Type, rep.Style},
						Model:  glbRelPath,
					},
				},
			},
		},
	}
}

// BuildGreenhouseSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated botanical greenhouse asset.
func BuildGreenhouseSceneYAML(glbRelPath string, rep GreenhouseReport) ([]byte, error) {
	if strings.TrimSpace(glbRelPath) == "" {
		return nil, fmt.Errorf("scene: greenhouse scene model path cannot be empty")
	}
	doc := BuildGreenhouseSceneDoc(glbRelPath, rep)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate greenhouse scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode greenhouse scene: %w", err)
	}
	return raw, nil
}

// ============================================================================
// Shared Botanical & Architectural Helpers
// ============================================================================

func grnhAddTerracottaPot(gb *grnhBuilders, cx, y0, cz, rBot, rTop, h float64, withSoil bool) {
	rimH := min(h*0.22, 0.045)
	bodyH := max(0.02, h-rimH)
	gb.terracotta.addCylinderY(cx, cz, y0, y0+bodyH, rBot, rTop, 12)
	gb.terracotta.addCylinderY(cx, cz, y0+bodyH, y0+h, rTop*1.08, rTop*1.12, 12)
	if withSoil {
		gb.darkSoil.addCylinderY(cx, cz, y0+h-rimH*0.55, y0+h-rimH*0.18, rTop*0.90, rTop*0.94, 10)
		gb.darkSoil.addEllipsoid(cx, y0+h-rimH*0.18, cz, rTop*0.86, rimH*0.45, rTop*0.86, 4, 8)
	}
}

func grnhAddFernCluster(gb *grnhBuilders, cx, y0, cz, radius, height float64, fronds int, rng *grnhRNG) {
	if fronds < 4 {
		fronds = 4
	}
	for i := range fronds {
		ang := 2.0*math.Pi*float64(i)/float64(fronds) + rng.rangeF(-0.18, 0.18)
		reach := radius * rng.rangeF(0.75, 1.15)
		archH := height * rng.rangeF(0.70, 1.10)
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{cx, y0, cz}
		p1 := [3]float64{cx + ca*reach*0.48, y0 + archH*0.85, cz + sa*reach*0.48}
		p2 := [3]float64{cx + ca*reach, y0 + archH*0.38, cz + sa*reach}

		target := &gb.foliageDeep
		if i%3 == 0 {
			target = &gb.foliageBright
		}
		target.addFrustum(p0, p1, radius*0.08, radius*0.055, 5)
		target.addFrustum(p1, p2, radius*0.055, radius*0.018, 5)

		// Leaf leaflets along the frond spine.
		leafW := radius * 0.19
		for s := 1; s <= 3; s++ {
			t := float64(s) / 3.5
			lx := cx + ca*reach*t
			ly := y0 + archH*(0.92*math.Sin(t*math.Pi*0.78))
			lz := cz + sa*reach*t
			target.addEllipsoid(lx, ly, lz, leafW*(1.1-0.35*t), radius*0.035, leafW*(1.1-0.35*t), 3, 6)
		}
	}
}

func grnhAddHerbBush(gb *grnhBuilders, cx, y0, cz, radius, height float64, withBlossoms bool, rng *grnhRNG) {
	gb.foliageDeep.addEllipsoid(cx, y0+height*0.42, cz, radius*0.82, height*0.46, radius*0.82, 5, 8)
	for i := range 5 {
		ang := 2.0*math.Pi*float64(i)/5.0 + rng.rangeF(-0.25, 0.25)
		ox := math.Cos(ang) * radius * 0.42
		oz := math.Sin(ang) * radius * 0.42
		oy := y0 + height*rng.rangeF(0.35, 0.72)
		rSub := radius * rng.rangeF(0.34, 0.48)
		if i%2 == 0 {
			gb.foliageBright.addEllipsoid(cx+ox, oy, cz+oz, rSub, rSub*0.78, rSub, 4, 7)
		} else {
			gb.foliageDeep.addEllipsoid(cx+ox, oy, cz+oz, rSub, rSub*0.82, rSub, 4, 7)
		}
	}
	if withBlossoms {
		for i := range 3 {
			ang := 2.0*math.Pi*float64(i)/3.0 + rng.rangeF(-0.4, 0.4)
			bx := cx + math.Cos(ang)*radius*0.45
			bz := cz + math.Sin(ang)*radius*0.45
			by := y0 + height*rng.rangeF(0.68, 0.92)
			br := max(0.028, radius*0.20)
			gb.blossomPetal.addEllipsoid(bx, by, bz, br, br*0.72, br, 4, 6)
		}
	}
}

func grnhAddArchRib(b *grnhMeshBuilder, x0, x1, yBase, yCrown, z, r float64, segs int) {
	cx := 0.5 * (x0 + x1)
	rx := 0.5 * math.Abs(x1-x0)
	ry := max(0.05, yCrown-yBase)
	for i := range segs {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		p0 := [3]float64{cx - rx*math.Cos(a0), yBase + ry*math.Sin(a0), z}
		p1 := [3]float64{cx - rx*math.Cos(a1), yBase + ry*math.Sin(a1), z}
		b.addStrut(p0, p1, r, 6)
	}
}

func grnhAddArchRibZ(b *grnhMeshBuilder, z0, z1, yBase, yCrown, x, r float64, segs int) {
	cz := 0.5 * (z0 + z1)
	rz := 0.5 * math.Abs(z1-z0)
	ry := max(0.05, yCrown-yBase)
	for i := range segs {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		p0 := [3]float64{x, yBase + ry*math.Sin(a0), cz - rz*math.Cos(a0)}
		p1 := [3]float64{x, yBase + ry*math.Sin(a1), cz - rz*math.Cos(a1)}
		b.addStrut(p0, p1, r, 6)
	}
}

// ============================================================================
// Preset 1: glass-house (Victorian gable-roof glasshouse frame)
// ============================================================================

func grnhBuildGlassHouse(gb *grnhBuilders, w, d, h float64, openFront bool, rng *grnhRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := 0.12
	kneeH := min(0.78, h*0.23)
	eaveY := h * 0.64
	ridgeY := h - 0.24
	wallT := 0.16
	frameR := 0.032
	paneT := 0.018

	// Grounded stone/brick plinth perimeter slab.
	gb.brickMasonry.addBox(-hw-0.06, hw+0.06, 0, plinthH, -hd-0.06, hd+0.06)

	// Brick kneewalls along left, right, and back.
	gb.brickMasonry.addBox(-hw, -hw+wallT, plinthH, kneeH, -hd, hd)
	gb.brickMasonry.addBox(hw-wallT, hw, plinthH, kneeH, -hd, hd)
	gb.brickMasonry.addBox(-hw, hw, plinthH, kneeH, -hd, -hd+wallT)

	// Stone coping sill ledges atop the kneewalls.
	copingH := 0.055
	gb.brickMasonry.addBox(-hw-0.03, -hw+wallT+0.03, kneeH, kneeH+copingH, -hd-0.03, hd+0.03)
	gb.brickMasonry.addBox(hw-wallT-0.03, hw+0.03, kneeH, kneeH+copingH, -hd-0.03, hd+0.03)
	gb.brickMasonry.addBox(-hw-0.03, hw+0.03, kneeH, kneeH+copingH, -hd-0.03, -hd+wallT+0.03)

	sillY := kneeH + copingH
	doorW := min(1.52, w*0.36)
	doorH := min(eaveY-0.18, 2.08)

	if !openFront {
		// Front brick kneewall wings flanking the double doorway.
		gb.brickMasonry.addBox(-hw, -doorW*0.5, plinthH, kneeH, hd-wallT, hd)
		gb.brickMasonry.addBox(doorW*0.5, hw, plinthH, kneeH, hd-wallT, hd)
		gb.brickMasonry.addBox(-hw-0.03, -doorW*0.5+0.02, kneeH, sillY, hd-wallT-0.03, hd+0.03)
		gb.brickMasonry.addBox(doorW*0.5-0.02, hw+0.03, kneeH, sillY, hd-wallT-0.03, hd+0.03)
		// Front entry step.
		gb.brickMasonry.addBox(-doorW*0.56, doorW*0.56, 0, plinthH*0.85, hd+0.04, hd+0.34)
	}

	// Main corner posts and eave beams.
	colW := 0.085
	for _, sx := range []float64{-hw + wallT*0.5, hw - wallT*0.5} {
		for _, sz := range []float64{-hd + wallT*0.5, hd - wallT*0.5} {
			gb.frameMetal.addBox(sx-colW*0.5, sx+colW*0.5, sillY, eaveY, sz-colW*0.5, sz+colW*0.5)
		}
		// Side eave top beam.
		gb.frameMetal.addBox(sx-colW*0.5, sx+colW*0.5, eaveY-0.07, eaveY+0.03, -hd, hd)
	}
	// Back & front eave tie beams.
	gb.frameMetal.addBox(-hw, hw, eaveY-0.07, eaveY+0.03, -hd+wallT*0.5-colW*0.5, -hd+wallT*0.5+colW*0.5)
	gb.frameMetal.addBox(-hw, hw, eaveY-0.07, eaveY+0.03, hd-wallT*0.5-colW*0.5, hd-wallT*0.5+colW*0.5)

	// Side wall bays: vertical mullions, horizontal transom, arched fanlight mullions, and glass panes.
	sideBays := max(3, int(math.Round(d/1.15)))
	midTransomY := sillY + (eaveY-sillY)*0.72
	for _, side := range []float64{-1, 1} {
		wx := side * (hw - wallT*0.5)
		gb.frameMetal.addBox(wx-0.025, wx+0.025, midTransomY-0.025, midTransomY+0.025, -hd+wallT, hd-wallT)
		for i := range sideBays {
			z0 := -hd + wallT*0.5 + (d-wallT)*float64(i)/float64(sideBays)
			z1 := -hd + wallT*0.5 + (d-wallT)*float64(i+1)/float64(sideBays)
			if i > 0 {
				gb.frameMetal.addBox(wx-0.03, wx+0.03, sillY, eaveY, z0-0.03, z0+0.03)
			}
			// Decorative Victorian arch inside upper bay.
			grnhAddArchRibZ(&gb.frameMetal, z0+0.04, z1-0.04, midTransomY, eaveY-0.09, wx, frameR*0.65, 8)
			// Translucent glass pane filling the bay.
			gb.glassPane.addBox(wx-paneT*0.5, wx+paneT*0.5, sillY+0.02, eaveY-0.06, z0+0.03, z1-0.03)
		}
	}

	// Back wall bays + gable glass triangle.
	backBays := max(3, int(math.Round(w/1.15)))
	bz := -hd + wallT*0.5
	gb.frameMetal.addBox(-hw+wallT, hw-wallT, midTransomY-0.025, midTransomY+0.025, bz-0.025, bz+0.025)
	for i := range backBays {
		x0 := -hw + wallT*0.5 + (w-wallT)*float64(i)/float64(backBays)
		x1 := -hw + wallT*0.5 + (w-wallT)*float64(i+1)/float64(backBays)
		if i > 0 {
			gb.frameMetal.addBox(x0-0.03, x0+0.03, sillY, eaveY, bz-0.03, bz+0.03)
		}
		grnhAddArchRib(&gb.frameMetal, x0+0.04, x1-0.04, midTransomY, eaveY-0.09, bz, frameR*0.65, 8)
		gb.glassPane.addBox(x0+0.03, x1-0.03, sillY+0.02, eaveY-0.06, bz-paneT*0.5, bz+paneT*0.5)
	}
	// Back gable triangle glass + king post.
	gb.frameMetal.addStrut([3]float64{0, eaveY, bz}, [3]float64{0, ridgeY, bz}, frameR, 6)
	gb.frameMetal.addStrut([3]float64{-hw + wallT*0.5, eaveY, bz}, [3]float64{0, ridgeY, bz}, frameR*1.15, 6)
	gb.frameMetal.addStrut([3]float64{hw - wallT*0.5, eaveY, bz}, [3]float64{0, ridgeY, bz}, frameR*1.15, 6)
	gb.glassPane.addTri(
		[3]float64{-hw + wallT, eaveY, bz},
		[3]float64{hw - wallT, eaveY, bz},
		[3]float64{0, ridgeY - 0.04, bz},
		[3]float64{0, 0, -1},
	)

	// Front wall: double doors, side windows, and arched transom (unless openFront for conservatory cutaway).
	fz := hd - wallT*0.5
	gb.frameMetal.addStrut([3]float64{-hw + wallT*0.5, eaveY, fz}, [3]float64{0, ridgeY, fz}, frameR*1.15, 6)
	gb.frameMetal.addStrut([3]float64{hw - wallT*0.5, eaveY, fz}, [3]float64{0, ridgeY, fz}, frameR*1.15, 6)
	gb.frameMetal.addStrut([3]float64{0, eaveY, fz}, [3]float64{0, ridgeY, fz}, frameR, 6)
	if !openFront {
		// Door jambs and header.
		gb.frameMetal.addBox(-doorW*0.5-0.04, -doorW*0.5+0.04, plinthH, eaveY, fz-0.045, fz+0.045)
		gb.frameMetal.addBox(doorW*0.5-0.04, doorW*0.5+0.04, plinthH, eaveY, fz-0.045, fz+0.045)
		gb.frameMetal.addBox(-doorW*0.5, doorW*0.5, doorH-0.04, doorH+0.04, fz-0.045, fz+0.045)
		// Arched transom above double doors.
		grnhAddArchRib(&gb.frameMetal, -doorW*0.48, doorW*0.48, doorH+0.02, eaveY-0.06, fz, frameR*0.75, 10)
		gb.glassPane.addBox(-doorW*0.46, doorW*0.46, doorH+0.03, eaveY-0.06, fz-paneT*0.5, fz+paneT*0.5)

		// Double doors (left & right leaves) with lower kick panels, upper glass, and brass handles.
		leafW := doorW*0.5 - 0.05
		for _, side := range []float64{-1, 1} {
			lx0 := side * 0.02
			lx1 := side * (0.02 + leafW)
			if lx0 > lx1 {
				lx0, lx1 = lx1, lx0
			}
			// Outer stiles and rails.
			gb.frameMetal.addBox(lx0, lx0+0.055, plinthH+0.02, doorH-0.04, fz-0.03, fz+0.03)
			gb.frameMetal.addBox(lx1-0.055, lx1, plinthH+0.02, doorH-0.04, fz-0.03, fz+0.03)
			gb.frameMetal.addBox(lx0, lx1, plinthH+0.02, kneeH, fz-0.028, fz+0.028)
			gb.frameMetal.addBox(lx0, lx1, doorH-0.09, doorH-0.04, fz-0.03, fz+0.03)
			// Door glass insert.
			gb.glassPane.addBox(lx0+0.055, lx1-0.055, kneeH, doorH-0.09, fz-paneT*0.45, fz+paneT*0.45)
			// Brass door handle.
			hx := side * 0.09
			gb.brassCopper.addCylinderY(hx, fz+0.055, plinthH+0.92, plinthH+1.08, 0.014, 0.014, 8)
			gb.brassCopper.addStrut([3]float64{hx, plinthH + 0.94, fz + 0.02}, [3]float64{hx, plinthH + 0.94, fz + 0.055}, 0.010, 6)
			gb.brassCopper.addStrut([3]float64{hx, plinthH + 1.06, fz + 0.02}, [3]float64{hx, plinthH + 1.06, fz + 0.055}, 0.010, 6)
		}

		// Front flanking windows.
		for _, side := range []float64{-1, 1} {
			wx0 := side * (doorW*0.5 + 0.04)
			wx1 := side * (hw - wallT*0.5 - 0.03)
			if wx0 > wx1 {
				wx0, wx1 = wx1, wx0
			}
			if wx1-wx0 > 0.25 {
				gb.frameMetal.addBox(wx0, wx1, midTransomY-0.025, midTransomY+0.025, fz-0.025, fz+0.025)
				grnhAddArchRib(&gb.frameMetal, wx0+0.03, wx1-0.03, midTransomY, eaveY-0.09, fz, frameR*0.65, 8)
				gb.glassPane.addBox(wx0+0.02, wx1-0.02, sillY+0.02, eaveY-0.06, fz-paneT*0.5, fz+paneT*0.5)
			}
		}
		// Front gable glass triangle.
		gb.glassPane.addTri(
			[3]float64{-hw + wallT, eaveY, fz},
			[3]float64{0, ridgeY - 0.04, fz},
			[3]float64{hw - wallT, eaveY, fz},
			[3]float64{0, 0, 1},
		)
	}

	// Gable roof rafters, ridge beam, purlins, and sloped glass roof panels.
	gb.frameMetal.addBox(-0.045, 0.045, ridgeY-0.045, ridgeY+0.045, -hd-0.04, hd+0.04)
	for i := 0; i <= sideBays; i++ {
		rz := -hd + wallT*0.5 + (d-wallT)*float64(i)/float64(sideBays)
		gb.frameMetal.addStrut([3]float64{-hw + wallT*0.5, eaveY, rz}, [3]float64{0, ridgeY, rz}, frameR, 6)
		gb.frameMetal.addStrut([3]float64{hw - wallT*0.5, eaveY, rz}, [3]float64{0, ridgeY, rz}, frameR, 6)
		// Collar tie near upper roof for interior truss character.
		if i > 0 && i < sideBays {
			tieY := eaveY + (ridgeY-eaveY)*0.55
			tieX := (hw - wallT*0.5) * 0.45
			gb.frameMetal.addStrut([3]float64{-tieX, tieY, rz}, [3]float64{tieX, tieY, rz}, frameR*0.65, 6)
		}
	}

	// Mid-slope purlins and sloped translucent glass roof panels.
	midX := (hw - wallT*0.5) * 0.5
	midY := 0.5 * (eaveY + ridgeY)
	gb.frameMetal.addBox(-midX-0.022, -midX+0.022, midY-0.022, midY+0.022, -hd+wallT*0.5, hd-wallT*0.5)
	gb.frameMetal.addBox(midX-0.022, midX+0.022, midY-0.022, midY+0.022, -hd+wallT*0.5, hd-wallT*0.5)

	// Left roof slope glass panel.
	gb.glassPane.addSlopedPanel(
		[3]float64{-hw + wallT*0.5, eaveY + 0.02, -hd + wallT*0.5},
		[3]float64{-hw + wallT*0.5, eaveY + 0.02, hd - wallT*0.5},
		[3]float64{-0.03, ridgeY + 0.01, hd - wallT*0.5},
		[3]float64{-0.03, ridgeY + 0.01, -hd + wallT*0.5},
		paneT,
	)
	// Right roof slope glass panel.
	gb.glassPane.addSlopedPanel(
		[3]float64{0.03, ridgeY + 0.01, -hd + wallT*0.5},
		[3]float64{0.03, ridgeY + 0.01, hd - wallT*0.5},
		[3]float64{hw - wallT*0.5, eaveY + 0.02, hd - wallT*0.5},
		[3]float64{hw - wallT*0.5, eaveY + 0.02, -hd + wallT*0.5},
		paneT,
	)

	// Raised ridge vent skylight cupola with decorative cresting finials.
	ventZ0, ventZ1 := -hd*0.56, hd*0.56
	ventW := min(0.68, w*0.16)
	ventTopY := ridgeY + 0.24
	for _, vz := range []float64{ventZ0, 0, ventZ1} {
		gb.frameMetal.addStrut([3]float64{-ventW * 0.5, ridgeY - 0.06, vz}, [3]float64{-ventW * 0.5, ventTopY - 0.06, vz}, frameR*0.65, 6)
		gb.frameMetal.addStrut([3]float64{ventW * 0.5, ridgeY - 0.06, vz}, [3]float64{ventW * 0.5, ventTopY - 0.06, vz}, frameR*0.65, 6)
		gb.frameMetal.addStrut([3]float64{-ventW * 0.5, ventTopY - 0.06, vz}, [3]float64{0, ventTopY, vz}, frameR*0.65, 6)
		gb.frameMetal.addStrut([3]float64{ventW * 0.5, ventTopY - 0.06, vz}, [3]float64{0, ventTopY, vz}, frameR*0.65, 6)
	}
	gb.frameMetal.addBox(-0.025, 0.025, ventTopY-0.02, ventTopY+0.03, ventZ0-0.04, ventZ1+0.04)
	gb.glassPane.addSlopedPanel(
		[3]float64{-ventW * 0.5, ventTopY - 0.06, ventZ0},
		[3]float64{-ventW * 0.5, ventTopY - 0.06, ventZ1},
		[3]float64{0, ventTopY, ventZ1},
		[3]float64{0, ventTopY, ventZ0},
		paneT*0.8,
	)
	gb.glassPane.addSlopedPanel(
		[3]float64{0, ventTopY, ventZ0},
		[3]float64{0, ventTopY, ventZ1},
		[3]float64{ventW * 0.5, ventTopY - 0.06, ventZ1},
		[3]float64{ventW * 0.5, ventTopY - 0.06, ventZ0},
		paneT*0.8,
	)

	// Victorian ridge cresting finials along the roof ridge.
	finialCount := max(5, int(math.Round(d/0.85)))
	for i := range finialCount {
		fzPos := -hd*0.82 + (d*0.82)*float64(i)/float64(max(1, finialCount-1))
		baseY := ridgeY + 0.03
		if fzPos >= ventZ0 && fzPos <= ventZ1 {
			baseY = ventTopY + 0.02
		}
		gb.frameMetal.addCylinderY(0, fzPos, baseY, baseY+0.12, 0.018, 0.004, 6)
		gb.brassCopper.addEllipsoid(0, baseY+0.13, fzPos, 0.022, 0.028, 0.022, 4, 6)
	}

	// Overhead suspended grow-light / lantern rail inside the ridge.
	railY := eaveY + (ridgeY-eaveY)*0.36
	gb.brassCopper.addBox(-0.07, 0.07, railY, railY+0.04, -hd*0.64, hd*0.64)
	gb.growLight.addBox(-0.05, 0.05, railY-0.025, railY, -hd*0.60, hd*0.60)
	gb.frameMetal.addStrut([3]float64{0, railY + 0.04, -hd * 0.5}, [3]float64{0, ridgeY, -hd * 0.5}, 0.012, 6)
	gb.frameMetal.addStrut([3]float64{0, railY + 0.04, hd * 0.5}, [3]float64{0, ridgeY, hd * 0.5}, 0.012, 6)

	// Flanking entrance potted ferns for standalone glass-house preset.
	if !openFront {
		for _, side := range []float64{-1, 1} {
			px := side * (doorW*0.5 + 0.34)
			pz := hd + 0.26
			grnhAddTerracottaPot(gb, px, 0, pz, 0.12, 0.17, 0.26, true)
			grnhAddFernCluster(gb, px, 0.24, pz, 0.24, 0.30, 7, rng)
		}
	}
}

// ============================================================================
// Preset 2: potting-bench (wooden gardening table with pots, soil, tools)
// ============================================================================

func grnhBuildPottingBench(gb *grnhBuilders, w, d, h float64, rng *grnhRNG) {
	hw, hd := w*0.5, d*0.5
	tableY := min(0.88, h*0.58)
	legT := 0.065
	topT := 0.048
	shelfY := 0.22

	// Four sturdy cedar legs (front legs stop at tabletop, back legs rise to support pegboard).
	for _, sx := range []float64{-hw + legT*0.5 + 0.03, hw - legT*0.5 - 0.03} {
		// Front leg.
		gb.cedarWood.addBox(sx-legT*0.5, sx+legT*0.5, 0, tableY-topT, hd-legT-0.03, hd-0.03)
		// Back upright post extending to top of pegboard.
		gb.cedarWood.addBox(sx-legT*0.5, sx+legT*0.5, 0, h-0.04, -hd+0.03, -hd+legT+0.03)
		// Side aprons and lower stretchers.
		gb.cedarWood.addBox(sx-0.02, sx+0.02, tableY-0.16, tableY-topT, -hd+legT+0.03, hd-legT-0.03)
		gb.cedarWood.addBox(sx-0.022, sx+0.022, shelfY-0.04, shelfY, -hd+legT+0.03, hd-legT-0.03)
	}

	// Lower slatted storage shelf.
	slats := 5
	for i := range slats {
		sz0 := -hd + 0.06 + (d-0.14)*float64(i)/float64(slats)
		sz1 := sz0 + (d-0.14)/float64(slats)*0.78
		gb.cedarWood.addBox(-hw+0.04, hw-0.04, shelfY, shelfY+0.026, sz0, sz1)
	}

	// Front apron with recessed utility drawer and brass pull knob.
	gb.cedarWood.addBox(-hw+0.06, hw-0.06, tableY-0.17, tableY-topT, hd-0.09, hd-0.05)
	gb.cedarWood.addBox(-w*0.26, w*0.26, tableY-0.155, tableY-topT-0.015, hd-0.055, hd-0.032)
	gb.brassCopper.addEllipsoid(0, tableY-0.105, hd-0.015, 0.024, 0.024, 0.020, 4, 8)

	// Main tabletop work surface with raised back & side soil-retaining lips.
	gb.cedarWood.addBox(-hw, hw, tableY-topT, tableY, -hd, hd)
	lipH := 0.12
	gb.cedarWood.addBox(-hw, hw, tableY, tableY+lipH, -hd, -hd+0.03)
	gb.cedarWood.addBox(-hw, -hw+0.03, tableY, tableY+lipH*0.85, -hd, hd-0.04)
	gb.cedarWood.addBox(hw-0.03, hw, tableY, tableY+lipH*0.85, -hd, hd-0.04)

	// Overhead tool pegboard backboard and top display shelf.
	pegY0 := tableY + lipH + 0.04
	pegY1 := h - 0.14
	gb.cedarWood.addBox(-hw+0.04, hw-0.04, pegY0, pegY1, -hd+0.035, -hd+0.065)
	// Iron frame trim around pegboard.
	gb.frameMetal.addBox(-hw+0.03, hw-0.03, pegY0-0.015, pegY0+0.015, -hd+0.025, -hd+0.072)
	gb.frameMetal.addBox(-hw+0.03, hw-0.03, pegY1-0.015, pegY1+0.015, -hd+0.025, -hd+0.072)
	// Top shelf & under-shelf grow-light strip.
	gb.cedarWood.addBox(-hw, hw, h-0.045, h, -hd, -hd+0.24)
	gb.brassCopper.addBox(-hw*0.72, hw*0.72, h-0.068, h-0.045, -hd+0.08, -hd+0.15)
	gb.growLight.addBox(-hw*0.66, hw*0.66, h-0.082, h-0.068, -hd+0.09, -hd+0.14)

	// Props on the tabletop:
	// 1. Potting soil mound on the right-center work zone.
	soilX := w * 0.14
	soilZ := 0.04
	gb.darkSoil.addEllipsoid(soilX, tableY+0.035, soilZ, 0.24, 0.09, 0.18, 5, 10)
	gb.darkSoil.addEllipsoid(soilX+0.11, tableY+0.02, soilZ-0.06, 0.12, 0.05, 0.11, 4, 8)

	// 2. Handheld garden trowel resting beside the soil mound.
	trowelX := soilX + 0.24
	trowelZ := soilZ + 0.12
	gb.cedarWood.addFrustum([3]float64{trowelX, tableY + 0.022, trowelZ + 0.10}, [3]float64{trowelX - 0.05, tableY + 0.026, trowelZ - 0.02}, 0.016, 0.013, 8)
	gb.frameMetal.addFrustum([3]float64{trowelX - 0.05, tableY + 0.024, trowelZ - 0.02}, [3]float64{trowelX - 0.11, tableY + 0.018, trowelZ - 0.15}, 0.028, 0.008, 6)

	// 3. Terracotta pots on the tabletop (one planted with fresh herb sprout, two awaiting potting).
	grnhAddTerracottaPot(gb, -hw*0.58, tableY, -0.06, 0.085, 0.125, 0.19, true)
	grnhAddHerbBush(gb, -hw*0.58, tableY+0.18, -0.06, 0.13, 0.18, true, rng)
	grnhAddTerracottaPot(gb, -hw*0.26, tableY, -0.10, 0.072, 0.105, 0.16, true)
	grnhAddFernCluster(gb, -hw*0.26, tableY+0.15, -0.10, 0.14, 0.16, 6, rng)
	grnhAddTerracottaPot(gb, -hw*0.42, tableY, 0.15, 0.062, 0.088, 0.13, false)

	// 4. Seed packets leaning against the left side lip.
	for i := range 3 {
		sx := -hw + 0.09 + float64(i)*0.075
		sz := hd - 0.16
		gb.blossomPetal.addRotatedBoxY(sx, sz, 0.065, 0.012, tableY, tableY+0.11, 0.18*float64(i-1))
	}

	// 5. Pegboard hanging tools (hand fork, pruning shears, dibber) on brass pegs.
	pegZ := -hd + 0.085
	for i := range 4 {
		px := -hw*0.62 + (w*0.62)*float64(i)/3.0
		py := pegY0 + (pegY1-pegY0)*0.68
		gb.brassCopper.addStrut([3]float64{px, py, -hd + 0.06}, [3]float64{px, py, pegZ + 0.03}, 0.009, 6)
		gb.cedarWood.addCylinderY(px, pegZ+0.015, py-0.14, py-0.01, 0.014, 0.016, 6)
		gb.frameMetal.addBox(px-0.022, px+0.022, py-0.25, py-0.14, pegZ+0.008, pegZ+0.022)
	}

	// 6. Spare stacked pots and soil sack on the lower shelf.
	grnhAddTerracottaPot(gb, -hw*0.52, shelfY+0.026, 0.0, 0.10, 0.14, 0.21, false)
	grnhAddTerracottaPot(gb, -hw*0.20, shelfY+0.026, 0.02, 0.09, 0.13, 0.18, false)
	gb.darkSoil.addEllipsoid(hw*0.36, shelfY+0.14, 0.0, 0.24, 0.13, 0.20, 5, 8)
	// Small potted herbs on the top shelf.
	grnhAddTerracottaPot(gb, -hw*0.55, h, -hd+0.12, 0.05, 0.072, 0.11, true)
	grnhAddHerbBush(gb, -hw*0.55, h+0.10, -hd+0.12, 0.08, 0.11, true, rng)
	grnhAddTerracottaPot(gb, hw*0.52, h, -hd+0.12, 0.05, 0.072, 0.11, true)
	grnhAddFernCluster(gb, hw*0.52, h+0.10, -hd+0.12, 0.09, 0.11, 5, rng)
}

// ============================================================================
// Preset 3: terrarium-dome (ornate octagonal brass-and-glass display dome)
// ============================================================================

func grnhBuildTerrariumDome(gb *grnhBuilders, w, d, h float64, rng *grnhRNG) {
	rad := 0.5 * min(w, d)
	pedH := h * 0.42
	domeWallH := h * 0.30
	cupolaH := h * 0.22
	finialH := h - pedH - domeWallH - cupolaH
	sides := 8

	// Stepped octagonal masonry & wood pedestal base.
	gb.brickMasonry.addCylinderY(0, 0, 0, pedH*0.22, rad*0.96, rad*0.90, sides)
	gb.cedarWood.addCylinderY(0, 0, pedH*0.22, pedH*0.84, rad*0.76, rad*0.74, sides)
	gb.brickMasonry.addCylinderY(0, 0, pedH*0.84, pedH, rad*0.94, rad*0.98, sides)
	// Brass collar ring at dome seat.
	gb.brassCopper.addCylinderY(0, 0, pedH, pedH+0.045, rad*0.95, rad*0.95, sides)

	domeBaseY := pedH + 0.045
	domeEaveY := domeBaseY + domeWallH
	domeTopY := domeEaveY + cupolaH
	domeR := rad * 0.88
	cupolaR := rad * 0.32

	// Octagonal glass walls, cupola facets, and ornate brass corner ribs.
	for i := range sides {
		a0 := 2.0*math.Pi*float64(i)/float64(sides) + math.Pi/8.0
		a1 := 2.0*math.Pi*float64(i+1)/float64(sides) + math.Pi/8.0
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		pBot0 := [3]float64{domeR * c0, domeBaseY, domeR * s0}
		pBot1 := [3]float64{domeR * c1, domeBaseY, domeR * s1}
		pMid0 := [3]float64{domeR * c0, domeEaveY, domeR * s0}
		pMid1 := [3]float64{domeR * c1, domeEaveY, domeR * s1}
		pCap0 := [3]float64{cupolaR * c0, domeTopY - 0.05, cupolaR * s0}
		pCap1 := [3]float64{cupolaR * c1, domeTopY - 0.05, cupolaR * s1}

		// Brass vertical rib and cupola arched rib.
		gb.brassCopper.addStrut(pBot0, pMid0, 0.018, 6)
		gb.brassCopper.addStrut(pMid0, pCap0, 0.016, 6)
		gb.brassCopper.addStrut(pMid0, pMid1, 0.016, 6)
		gb.brassCopper.addStrut(pCap0, pCap1, 0.014, 6)

		// Translucent glass wall and cupola facets.
		gb.glassPane.addSlopedPanel(pBot0, pBot1, pMid1, pMid0, 0.014)
		gb.glassPane.addSlopedPanel(pMid0, pMid1, pCap1, pCap0, 0.014)
	}

	// Ornate crown cap, internal grow-light halo, and turned brass finial.
	gb.brassCopper.addCylinderY(0, 0, domeTopY-0.06, domeTopY, cupolaR*1.04, cupolaR*0.45, sides)
	gb.growLight.addCylinderY(0, 0, domeTopY-0.08, domeTopY-0.055, cupolaR*0.82, cupolaR*0.82, sides)
	gb.brassCopper.addCylinderY(0, 0, domeTopY, domeTopY+finialH*0.55, 0.036, 0.014, 8)
	gb.brassCopper.addEllipsoid(0, domeTopY+finialH*0.65, 0, 0.045, 0.055, 0.045, 5, 8)
	gb.brassCopper.addCylinderY(0, 0, domeTopY+finialH*0.75, domeTopY+finialH, 0.014, 0.002, 6)

	// Interior miniature botanical biome: dark soil bed, mossy stones, ferns, and blossoms.
	soilY := domeBaseY + 0.02
	gb.darkSoil.addCylinderY(0, 0, domeBaseY, soilY+0.05, domeR*0.86, domeR*0.82, sides)
	gb.darkSoil.addEllipsoid(0, soilY+0.06, 0, domeR*0.74, 0.08, domeR*0.74, 5, 10)

	// Mossy rocks inside the terrarium.
	for i := range 4 {
		ang := 2.0*math.Pi*float64(i)/4.0 + rng.rangeF(-0.3, 0.3)
		rx := math.Cos(ang) * domeR * 0.42
		rz := math.Sin(ang) * domeR * 0.42
		stoneR := domeR * rng.rangeF(0.14, 0.22)
		gb.brickMasonry.addEllipsoid(rx, soilY+0.08, rz, stoneR, stoneR*0.68, stoneR*0.88, 4, 7)
		gb.foliageBright.addEllipsoid(rx, soilY+0.08+stoneR*0.48, rz, stoneR*0.85, stoneR*0.28, stoneR*0.76, 4, 7)
	}

	// Central focal fern and surrounding miniature flora.
	grnhAddFernCluster(gb, 0, soilY+0.11, 0, domeR*0.58, domeWallH*0.88, 10, rng)
	for i := range 3 {
		ang := 2.0*math.Pi*float64(i)/3.0 + 0.45
		fx := math.Cos(ang) * domeR * 0.36
		fz := math.Sin(ang) * domeR * 0.36
		grnhAddHerbBush(gb, fx, soilY+0.09, fz, domeR*0.22, domeWallH*0.45, true, rng)
	}
}

// ============================================================================
// Preset 4: planter-bed (raised cedar-and-stone greenhouse planter trough)
// ============================================================================

func grnhBuildPlanterBed(gb *grnhBuilders, w, d, h float64, rng *grnhRNG) {
	hw, hd := w*0.5, d*0.5
	baseH := 0.16
	troughH := min(0.58, h*0.64)
	wallT := 0.08

	// Grounded stone/brick plinth base.
	gb.brickMasonry.addBox(-hw-0.02, hw+0.02, 0, baseH, -hd-0.02, hd+0.02)

	// Raised cedar plank trough walls (3 horizontal plank tiers with subtle inset).
	tiers := 3
	tierH := (troughH - baseH) / float64(tiers)
	for t := range tiers {
		y0 := baseH + float64(t)*tierH + 0.004
		y1 := baseH + float64(t+1)*tierH - 0.004
		gb.cedarWood.addBox(-hw, hw, y0, y1, -hd, -hd+wallT)
		gb.cedarWood.addBox(-hw, hw, y0, y1, hd-wallT, hd)
		gb.cedarWood.addBox(-hw, -hw+wallT, y0, y1, -hd+wallT, hd-wallT)
		gb.cedarWood.addBox(hw-wallT, hw, y0, y1, -hd+wallT, hd-wallT)
	}

	// Corner wrought-iron corner brackets and wide cedar cap ledge.
	for _, sx := range []float64{-hw, hw} {
		for _, sz := range []float64{-hd, hd} {
			gb.frameMetal.addBox(sx-0.032, sx+0.032, baseH, troughH, sz-0.032, sz+0.032)
		}
	}
	rimY := troughH + 0.045
	gb.cedarWood.addBox(-hw-0.03, hw+0.03, troughH, rimY, -hd-0.03, -hd+wallT+0.02)
	gb.cedarWood.addBox(-hw-0.03, hw+0.03, troughH, rimY, hd-wallT-0.02, hd+0.03)
	gb.cedarWood.addBox(-hw-0.03, -hw+wallT+0.02, troughH, rimY, -hd+wallT, hd-wallT)
	gb.cedarWood.addBox(hw-wallT-0.02, hw+0.03, troughH, rimY, -hd+wallT, hd-wallT)

	// Rich dark soil bed inside the trough.
	soilY := troughH - 0.03
	gb.darkSoil.addBox(-hw+wallT, hw-wallT, baseH, soilY, -hd+wallT, hd-wallT)
	// Gentle soil mounds along two planting rows.
	innerW := w - wallT*2.2
	innerD := d - wallT*2.2
	cols := max(3, int(math.Round(innerW/0.46)))
	rows := 2
	plantH := max(0.24, h-soilY)
	for r := range rows {
		rz := -innerD*0.24 + innerD*0.48*float64(r)
		for c := range cols {
			rx := -innerW*0.40 + (innerW*0.80)*float64(c)/float64(max(1, cols-1)) + rng.rangeF(-0.03, 0.03)
			gb.darkSoil.addEllipsoid(rx, soilY+0.01, rz, 0.16, 0.045, 0.14, 4, 7)
			if (r+c)%2 == 0 {
				grnhAddHerbBush(gb, rx, soilY+0.02, rz, 0.16, plantH*rng.rangeF(0.75, 1.05), true, rng)
			} else {
				grnhAddFernCluster(gb, rx, soilY+0.02, rz, 0.19, plantH*rng.rangeF(0.80, 1.05), 7, rng)
			}
		}
	}

	// Small terracotta accent pots perched on the front corners of the rim.
	grnhAddTerracottaPot(gb, -hw+0.12, rimY, hd-0.05, 0.045, 0.065, 0.10, true)
	grnhAddHerbBush(gb, -hw+0.12, rimY+0.09, hd-0.05, 0.07, 0.10, false, rng)

	// Slim overhead grow-light bar supported by twin back-edge metal stalks.
	barY := max(h-0.04, rimY+plantH+0.08)
	gb.frameMetal.addStrut([3]float64{-hw * 0.78, rimY, -hd + 0.04}, [3]float64{-hw * 0.78, barY, -hd + 0.04}, 0.016, 6)
	gb.frameMetal.addStrut([3]float64{hw * 0.78, rimY, -hd + 0.04}, [3]float64{hw * 0.78, barY, -hd + 0.04}, 0.016, 6)
	gb.frameMetal.addStrut([3]float64{-hw * 0.78, barY, -hd + 0.04}, [3]float64{-hw * 0.78, barY, 0}, 0.015, 6)
	gb.frameMetal.addStrut([3]float64{hw * 0.78, barY, -hd + 0.04}, [3]float64{hw * 0.78, barY, 0}, 0.015, 6)
	gb.brassCopper.addBox(-hw*0.80, hw*0.80, barY-0.01, barY+0.025, -0.04, 0.04)
	gb.growLight.addBox(-hw*0.76, hw*0.76, barY-0.026, barY-0.01, -0.028, 0.028)
}

// ============================================================================
// Preset 5: hanging-baskets (wrought-iron arch stand + cascading baskets)
// ============================================================================

func grnhBuildHangingBaskets(gb *grnhBuilders, w, d, h float64, rng *grnhRNG) {
	hw := w * 0.5
	postX := hw * 0.84
	archBaseY := h * 0.68
	archTopY := h - 0.04
	footD := min(0.76, d*0.82)

	// Grounded brick/stone anchor plinths and wrought-iron footed stand bases.
	for _, side := range []float64{-1, 1} {
		px := side * postX
		gb.brickMasonry.addBox(px-0.16, px+0.16, 0, 0.12, -footD*0.5, footD*0.5)
		gb.frameMetal.addBox(px-0.08, px+0.08, 0.12, 0.16, -footD*0.44, footD*0.44)
		// Twin vertical iron uprights with decorative scroll braces.
		gb.frameMetal.addCylinderY(px, 0, 0.15, archBaseY, 0.026, 0.024, 8)
		gb.frameMetal.addStrut([3]float64{px, 0.16, -footD * 0.36}, [3]float64{px, 0.52, 0}, 0.015, 6)
		gb.frameMetal.addStrut([3]float64{px, 0.16, footD * 0.36}, [3]float64{px, 0.52, 0}, 0.015, 6)
	}

	// Ornate double wrought-iron overhead arch with scrollwork cross-ties.
	grnhAddArchRib(&gb.frameMetal, -postX, postX, archBaseY, archTopY, 0, 0.024, 14)
	grnhAddArchRib(&gb.frameMetal, -postX*0.88, postX*0.88, archBaseY, archTopY-0.12, 0, 0.014, 12)
	// Decorative radial ties between outer and inner arch.
	for i := 1; i < 6; i++ {
		ang := math.Pi * float64(i) / 6.0
		pOut := [3]float64{-postX * math.Cos(ang), archBaseY + (archTopY-archBaseY)*math.Sin(ang), 0}
		pIn := [3]float64{-postX * 0.88 * math.Cos(ang), archBaseY + (archTopY-0.12-archBaseY)*math.Sin(ang), 0}
		gb.frameMetal.addStrut(pOut, pIn, 0.011, 5)
	}

	// Helper to suspend one cascading foliage basket from a point on the arch.
	addBasket := func(bx, hookY, dropLen, basketR float64) {
		rimY := hookY - dropLen
		bowlH := basketR * 0.85
		// Brass suspension hook.
		gb.brassCopper.addEllipsoid(bx, hookY-0.02, 0, 0.022, 0.032, 0.022, 4, 6)
		// 3 taut iron hanging chains from hook to basket rim.
		for k := range 3 {
			ang := 2.0*math.Pi*float64(k)/3.0 + 0.3
			rx := bx + math.Cos(ang)*basketR*0.92
			rz := math.Sin(ang) * basketR * 0.92
			gb.frameMetal.addStrut([3]float64{bx, hookY - 0.03, 0}, [3]float64{rx, rimY, rz}, 0.008, 5)
		}
		// Ribbed terracotta basket bowl and dark soil.
		gb.terracotta.addCylinderY(bx, 0, rimY-bowlH, rimY, basketR*0.48, basketR, 12)
		gb.frameMetal.addCylinderY(bx, 0, rimY-0.02, rimY+0.015, basketR*1.03, basketR*1.03, 12)
		gb.darkSoil.addEllipsoid(bx, rimY, 0, basketR*0.88, 0.04, basketR*0.88, 4, 8)
		// Lush crown foliage and blossoms.
		grnhAddHerbBush(gb, bx, rimY+0.01, 0, basketR*1.08, basketR*0.95, true, rng)
		// Cascading trailing vine tendrils hanging below the rim.
		for v := range 6 {
			ang := 2.0*math.Pi*float64(v)/6.0 + rng.rangeF(-0.2, 0.2)
			vx := bx + math.Cos(ang)*basketR*0.94
			vz := math.Sin(ang) * basketR * 0.94
			tendrilLen := bowlH * rng.rangeF(1.25, 2.05)
			p0 := [3]float64{vx, rimY + 0.02, vz}
			p1 := [3]float64{vx + math.Cos(ang)*0.07, rimY - tendrilLen*0.5, vz + math.Sin(ang)*0.07}
			p2 := [3]float64{vx + math.Cos(ang)*0.04, rimY - tendrilLen, vz + math.Sin(ang)*0.04}
			gb.foliageDeep.addFrustum(p0, p1, 0.018, 0.013, 5)
			gb.foliageBright.addFrustum(p1, p2, 0.013, 0.007, 5)
			gb.foliageBright.addEllipsoid(p1[0], p1[1], p1[2], 0.045, 0.032, 0.045, 3, 6)
			if v%2 == 0 {
				gb.blossomPetal.addEllipsoid(p2[0], p2[1]+0.03, p2[2], 0.032, 0.026, 0.032, 3, 6)
			}
		}
	}

	// Center high basket + two flanking lower baskets.
	addBasket(0, archTopY-0.12, h*0.24, min(0.24, w*0.13))
	sideHookY := archBaseY + (archTopY-0.12-archBaseY)*0.72
	addBasket(-postX*0.52, sideHookY, h*0.26, min(0.21, w*0.115))
	addBasket(postX*0.52, sideHookY, h*0.26, min(0.21, w*0.115))
}

// ============================================================================
// Preset 6: watering-station (rain-barrel cistern, spigot, copper can, basin)
// ============================================================================

func grnhBuildWateringStation(gb *grnhBuilders, w, d, h float64, rng *grnhRNG) {
	hw, hd := w*0.5, d*0.5
	padH := 0.09

	// Grounded flagstone drainage pad.
	gb.brickMasonry.addBox(-hw, hw, 0, padH, -hd, hd)

	// Rain-barrel cistern on a raised stone stand (left-back side).
	barrelR := min(0.36, min(w*0.25, d*0.36))
	standH := 0.24
	barrelX := -hw * 0.36
	barrelZ := -hd * 0.12
	gb.brickMasonry.addCylinderY(barrelX, barrelZ, padH, padH+standH, barrelR*1.04, barrelR*1.02, 12)

	barrelY0 := padH + standH
	barrelH := max(0.75, h-barrelY0)
	barrelY1 := barrelY0 + barrelH
	midY := barrelY0 + barrelH*0.5

	// Bulged stave-built wooden barrel (lower half expanding, upper half tapering).
	gb.cedarWood.addCylinderY(barrelX, barrelZ, barrelY0, midY, barrelR*0.92, barrelR*1.04, 16)
	gb.cedarWood.addCylinderY(barrelX, barrelZ, midY, barrelY1, barrelR*1.04, barrelR*0.94, 16)
	// Recessed water surface inside top rim.
	gb.glassPane.addCylinderY(barrelX, barrelZ, barrelY1-0.06, barrelY1-0.03, barrelR*0.86, barrelR*0.86, 14)

	// Three wrought-iron barrel hoops.
	for _, f := range []float64{0.18, 0.50, 0.84} {
		hy := barrelY0 + barrelH*f
		hr := barrelR * (0.94 + 0.11*math.Sin(f*math.Pi))
		gb.frameMetal.addCylinderY(barrelX, barrelZ, hy-0.022, hy+0.022, hr, hr, 16)
	}

	// Brass spigot & cross-valve projecting toward the stone catch basin.
	spigotY := barrelY0 + barrelH*0.24
	spigotX0 := barrelX + barrelR*0.94
	spigotX1 := spigotX0 + 0.17
	gb.brassCopper.addStrut([3]float64{spigotX0, spigotY, barrelZ}, [3]float64{spigotX1, spigotY, barrelZ}, 0.022, 8)
	gb.brassCopper.addStrut([3]float64{spigotX1, spigotY, barrelZ}, [3]float64{spigotX1, spigotY - 0.075, barrelZ}, 0.018, 8)
	// Valve T-handle.
	gb.brassCopper.addCylinderY(spigotX0+0.09, barrelZ, spigotY+0.01, spigotY+0.07, 0.012, 0.012, 6)
	gb.brassCopper.addStrut([3]float64{spigotX0 + 0.09, spigotY + 0.065, barrelZ - 0.055}, [3]float64{spigotX0 + 0.09, spigotY + 0.065, barrelZ + 0.055}, 0.011, 6)

	// Carved stone catch basin directly below the spigot.
	basinX := spigotX1 + 0.06
	basinZ := barrelZ
	basinW := 0.44
	basinD := 0.42
	basinH := 0.34
	wallT := 0.055
	gb.brickMasonry.addBox(basinX-basinW*0.5, basinX+basinW*0.5, padH, padH+0.08, basinZ-basinD*0.5, basinZ+basinD*0.5)
	gb.brickMasonry.addBox(basinX-basinW*0.5, basinX+basinW*0.5, padH+0.08, padH+basinH, basinZ-basinD*0.5, basinZ-basinD*0.5+wallT)
	gb.brickMasonry.addBox(basinX-basinW*0.5, basinX+basinW*0.5, padH+0.08, padH+basinH, basinZ+basinD*0.5-wallT, basinZ+basinD*0.5)
	gb.brickMasonry.addBox(basinX-basinW*0.5, basinX-basinW*0.5+wallT, padH+0.08, padH+basinH, basinZ-basinD*0.5+wallT, basinZ+basinD*0.5-wallT)
	gb.brickMasonry.addBox(basinX+basinW*0.5-wallT, basinX+basinW*0.5, padH+0.08, padH+basinH, basinZ-basinD*0.5+wallT, basinZ+basinD*0.5-wallT)
	// Translucent water fill inside basin.
	gb.glassPane.addBox(basinX-basinW*0.5+wallT, basinX+basinW*0.5-wallT, padH+basinH-0.06, padH+basinH-0.03, basinZ-basinD*0.5+wallT, basinZ+basinD*0.5-wallT)

	// Classic copper watering can resting on the front-right pad.
	canX := hw * 0.42
	canZ := hd * 0.34
	canR := 0.115
	canH := 0.24
	gb.brassCopper.addCylinderY(canX, canZ, padH, padH+canH, canR, canR*0.92, 12)
	// Tapered pouring spout and flared rose head.
	spoutBase := [3]float64{canX - canR*0.82, padH + 0.05, canZ}
	spoutTip := [3]float64{canX - canR*2.55, padH + canH + 0.08, canZ}
	gb.brassCopper.addFrustum(spoutBase, spoutTip, 0.026, 0.013, 8)
	gb.brassCopper.addFrustum(spoutTip, [3]float64{spoutTip[0] - 0.055, spoutTip[1] + 0.02, canZ}, 0.015, 0.044, 10)
	// Curved carry handle over top and back.
	gb.brassCopper.addStrut([3]float64{canX - canR*0.65, padH + canH, canZ}, [3]float64{canX, padH + canH + 0.11, canZ}, 0.011, 6)
	gb.brassCopper.addStrut([3]float64{canX, padH + canH + 0.11, canZ}, [3]float64{canX + canR*1.35, padH + canH*0.82, canZ}, 0.011, 6)
	gb.brassCopper.addStrut([3]float64{canX + canR*1.35, padH + canH*0.82, canZ}, [3]float64{canX + canR*0.95, padH + 0.06, canZ}, 0.011, 6)

	// Potted fern accent on the back-right corner.
	grnhAddTerracottaPot(gb, hw*0.58, padH, -hd*0.42, 0.085, 0.12, 0.18, true)
	grnhAddFernCluster(gb, hw*0.58, padH+0.17, -hd*0.42, 0.17, 0.22, 6, rng)
}

// ============================================================================
// Preset 7: trellis-arbor (curved timber-and-iron garden arch with vines)
// ============================================================================

func grnhBuildTrellisArbor(gb *grnhBuilders, w, d, h float64, rng *grnhRNG) {
	hw, hd := w*0.5, d*0.5
	postT := 0.095
	plinthH := 0.18
	archBaseY := h * 0.68
	archTopY := h - 0.06
	postX := hw - postT*0.5 - 0.06
	postZ := hd - postT*0.5 - 0.06

	// Stone/brick pier bases and four cedar arbor posts.
	for _, sx := range []float64{-postX, postX} {
		gb.brickMasonry.addBox(sx-0.13, sx+0.13, 0, plinthH, -hd, hd)
		for _, sz := range []float64{-postZ, postZ} {
			gb.cedarWood.addBox(sx-postT*0.5, sx+postT*0.5, plinthH, archBaseY, sz-postT*0.5, sz+postT*0.5)
		}
		// Side trellis rails and criss-cross iron latticework.
		for _, ry := range []float64{plinthH + 0.10, archBaseY - 0.08} {
			gb.cedarWood.addBox(sx-0.032, sx+0.032, ry-0.03, ry+0.03, -postZ, postZ)
		}
		// Diagonal lattice slats.
		latSteps := 5
		for i := range latSteps {
			y0 := plinthH + 0.12 + (archBaseY-plinthH-0.24)*float64(i)/float64(latSteps)
			y1 := plinthH + 0.12 + (archBaseY-plinthH-0.24)*float64(i+1)/float64(latSteps)
			gb.frameMetal.addStrut([3]float64{sx, y0, -postZ + 0.04}, [3]float64{sx, y1, postZ - 0.04}, 0.011, 5)
			gb.frameMetal.addStrut([3]float64{sx, y0, postZ - 0.04}, [3]float64{sx, y1, -postZ + 0.04}, 0.011, 5)
		}
	}

	// Paired curved timber arch ribs (front & back) connected by pergola purlins.
	grnhAddArchRib(&gb.cedarWood, -postX, postX, archBaseY, archTopY, -postZ, 0.044, 14)
	grnhAddArchRib(&gb.cedarWood, -postX, postX, archBaseY, archTopY, postZ, 0.044, 14)
	// Inner decorative iron arch loops.
	grnhAddArchRib(&gb.frameMetal, -postX+0.11, postX-0.11, archBaseY, archTopY-0.11, -postZ, 0.015, 12)
	grnhAddArchRib(&gb.frameMetal, -postX+0.11, postX-0.11, archBaseY, archTopY-0.11, postZ, 0.015, 12)

	// Overhead pergola purlins spanning front-to-back across the arch.
	purlins := 9
	for i := range purlins {
		ang := math.Pi * float64(i) / float64(purlins-1)
		px := -postX * math.Cos(ang)
		py := archBaseY + (archTopY-archBaseY)*math.Sin(ang)
		gb.cedarWood.addStrut([3]float64{px, py, -hd - 0.08}, [3]float64{px, py, hd + 0.08}, 0.024, 6)
	}

	// Climbing vines, foliage clusters, and blossoms draping up both sides and across the arch.
	for _, side := range []float64{-1, 1} {
		sx := side * postX
		// Potted/bedded soil mound at the inner foot of each pier.
		gb.darkSoil.addEllipsoid(sx-side*0.04, plinthH+0.02, 0, 0.14, 0.06, hd*0.55, 4, 8)
		// Climbing vine stems spiraling up the side lattice.
		vineSteps := 7
		prev := [3]float64{sx, plinthH + 0.04, rng.rangeF(-postZ*0.5, postZ*0.5)}
		for s := 1; s <= vineSteps; s++ {
			t := float64(s) / float64(vineSteps)
			vy := plinthH + (archBaseY-plinthH)*t
			vz := math.Sin(t*math.Pi*2.2+side) * postZ * 0.72
			vx := sx + side*0.04*math.Cos(t*math.Pi*3.0)
			cur := [3]float64{vx, vy, vz}
			gb.foliageDeep.addFrustum(prev, cur, 0.022, 0.018, 5)
			leafR := rng.rangeF(0.11, 0.17)
			gb.foliageDeep.addEllipsoid(cur[0], cur[1], cur[2], leafR, leafR*0.78, leafR*1.1, 4, 7)
			if s%2 == 0 {
				gb.foliageBright.addEllipsoid(cur[0]+side*0.05, cur[1]+0.04, cur[2]+0.05, leafR*0.72, leafR*0.58, leafR*0.72, 4, 6)
				gb.blossomPetal.addEllipsoid(cur[0]+side*0.09, cur[1]+0.02, cur[2]-0.04, 0.048, 0.042, 0.048, 4, 6)
			}
			prev = cur
		}
	}

	// Crown foliage & blossoms cascading along the overhead arch.
	archLeaves := 11
	for i := range archLeaves {
		ang := math.Pi * (0.08 + 0.84*float64(i)/float64(archLeaves-1))
		ax := -postX * math.Cos(ang)
		ay := archBaseY + (archTopY-archBaseY)*math.Sin(ang) + 0.04
		az := rng.rangeF(-postZ*0.85, postZ*0.85)
		lr := rng.rangeF(0.13, 0.21)
		gb.foliageDeep.addEllipsoid(ax, ay, az, lr, lr*0.68, lr*1.15, 4, 7)
		gb.foliageBright.addEllipsoid(ax+rng.rangeF(-0.08, 0.08), ay+0.05, -az*0.6, lr*0.78, lr*0.55, lr*0.82, 4, 6)
		if i%2 == 0 {
			gb.blossomPetal.addEllipsoid(ax, ay+0.07, az+rng.rangeF(-0.08, 0.08), 0.055, 0.044, 0.055, 4, 6)
		}
	}
}

// ============================================================================
// Preset 8: conservatory (curated botanical conservatory vignette)
// ============================================================================

func grnhBuildConservatory(gb *grnhBuilders, w, d, h float64, rng *grnhRNG) {
	hw, hd := w*0.5, d*0.5
	floorY := 0.12

	// 1. Cutaway Victorian glasshouse shell (open front for clear interior staging).
	grnhBuildGlassHouse(gb, w, d, h, true, rng)

	// Central paved stone aisle inlaid on the floor.
	gb.brickMasonry.addBox(-0.68, 0.68, floorY-0.01, floorY+0.015, -hd+0.25, hd+0.15)
	aisleY := floorY + 0.015

	placeSub := func(ox, oy, oz float64, build func(sub *grnhBuilders)) {
		var sub grnhBuilders
		build(&sub)
		grnhMergeBuilders(gb, &sub, ox, oy, oz)
	}

	// 2. Central focal terrarium dome in the heart of the conservatory.
	domeW := min(1.30, w*0.20)
	domeH := min(1.88, h*0.48)
	placeSub(0, aisleY, 0.15, func(sub *grnhBuilders) {
		grnhBuildTerrariumDome(sub, domeW, domeW, domeH, rng)
	})

	// 3. Flanking raised cedar-and-stone planter beds along left and right glass bays.
	bedW := min(2.15, w*0.30)
	bedD := min(0.95, d*0.17)
	placeSub(-hw*0.56, floorY, hd*0.28, func(sub *grnhBuilders) {
		grnhBuildPlanterBed(sub, bedW, bedD, 0.90, rng)
	})
	placeSub(hw*0.56, floorY, hd*0.28, func(sub *grnhBuilders) {
		grnhBuildPlanterBed(sub, bedW, bedD, 0.90, rng)
	})

	// 4. Potting bench stationed against the back-left glass bay.
	benchW := min(1.60, w*0.25)
	placeSub(-hw*0.48, floorY, -hd*0.56, func(sub *grnhBuilders) {
		grnhBuildPottingBench(sub, benchW, 0.74, 1.50, rng)
	})

	// 5. Watering station (rain-barrel cistern, basin, copper can) in the back-right corner.
	placeSub(hw*0.48, floorY, -hd*0.54, func(sub *grnhBuilders) {
		grnhBuildWateringStation(sub, min(1.50, w*0.23), 0.90, 1.32, rng)
	})

	// 6. Decorative potted ferns framing the front open entry piers.
	for _, side := range []float64{-1, 1} {
		px := side * (hw - 0.55)
		pz := hd - 0.25
		grnhAddTerracottaPot(gb, px, floorY, pz, 0.14, 0.20, 0.30, true)
		grnhAddFernCluster(gb, px, floorY+0.28, pz, 0.28, 0.36, 8, rng)
	}
}
