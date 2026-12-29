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

// Supported procedural rural farm, barn, windmill, and countryside prop presets for BuildFarm.
const (
	FarmTypeBarn      = "barn"
	FarmTypeWindmill  = "windmill"
	FarmTypeWell      = "well"
	FarmTypeScarecrow = "scarecrow"
	FarmTypeHaystack  = "haystack"
	FarmTypeFarmCart  = "farm-cart"
	FarmTypeCropPlot  = "crop-plot"
	FarmTypeFarmstead = "farmstead"
)

// Supported rural architectural and seasonal material styles for BuildFarm.
const (
	FarmStyleClassic  = "classic"
	FarmStyleMedieval = "medieval"
	FarmStyleNordic   = "nordic"
	FarmStyleAutumn   = "autumn"
)

// Supported crop varieties for crop-plot, farm-cart, and farmstead presets.
const (
	FarmCropWheat   = "wheat"
	FarmCropPumpkin = "pumpkin"
	FarmCropCabbage = "cabbage"
)

// Default parameters for procedural rural farm asset generation.
const (
	DefaultFarmType  = FarmTypeBarn
	DefaultFarmStyle = FarmStyleClassic
	DefaultFarmCrop  = FarmCropWheat
	DefaultFarmSeed  = int64(1)
)

// FarmTypes returns all 8 supported rural farm preset names in canonical order.
func FarmTypes() []string {
	return []string{
		FarmTypeBarn,
		FarmTypeWindmill,
		FarmTypeWell,
		FarmTypeScarecrow,
		FarmTypeHaystack,
		FarmTypeFarmCart,
		FarmTypeCropPlot,
		FarmTypeFarmstead,
	}
}

// FarmStyles returns all 4 supported rural farm material styles in canonical order.
func FarmStyles() []string {
	return []string{
		FarmStyleClassic,
		FarmStyleMedieval,
		FarmStyleNordic,
		FarmStyleAutumn,
	}
}

// FarmCrops returns all 3 supported crop varieties in canonical order.
func FarmCrops() []string {
	return []string{
		FarmCropWheat,
		FarmCropPumpkin,
		FarmCropCabbage,
	}
}

// FarmSpec configures procedural rural farm, barn, windmill, and countryside prop generation.
// All assets are ground-aligned with their bottom resting flush on Y = 0 and front facing +Z.
type FarmSpec struct {
	Type   string  `json:"type"`
	Style  string  `json:"style,omitempty"`
	Crop   string  `json:"crop,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// FarmStats summarizes a generated procedural rural farm asset.
type FarmStats struct {
	Type        string         `json:"type"`
	Style       string         `json:"style"`
	Crop        string         `json:"crop"`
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

type farmMatDef struct {
	color     math3d.Vec4
	roughness float32
	metallic  float32
}

type farmPalette struct {
	barnWood        farmMatDef
	barnTrim        farmMatDef
	weatheredTimber farmMatDef
	roofShingle     farmMatDef
	cobblestone     farmMatDef
	goldenStraw     farmMatDef
	tilledSoil      farmMatDef
	cropFoliage     farmMatDef
	pumpkinOrange   farmMatDef
	wroughtIron     farmMatDef
	sailCanvas      farmMatDef
	tunicCloth      farmMatDef
}

type farmResolvedSpec struct {
	assetType string
	style     string
	crop      string
	width     float64
	depth     float64
	height    float64
	seed      int64
	palette   farmPalette
}

func farmDefaultDims(assetType string) (w, d, h float64) {
	switch assetType {
	case FarmTypeBarn:
		return 6.4, 8.0, 6.2
	case FarmTypeWindmill:
		return 4.6, 4.6, 9.4
	case FarmTypeWell:
		return 1.85, 1.85, 2.75
	case FarmTypeScarecrow:
		return 1.65, 0.85, 2.25
	case FarmTypeHaystack:
		return 2.9, 2.5, 2.35
	case FarmTypeFarmCart:
		return 1.95, 3.2, 1.45
	case FarmTypeCropPlot:
		return 3.2, 2.4, 1.05
	case FarmTypeFarmstead:
		return 12.6, 10.6, 6.4
	default:
		return 3.0, 3.0, 3.0
	}
}

func farmHexColor(hex string) math3d.Vec4 {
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

func farmResolvePalette(style string) (farmPalette, bool) {
	switch style {
	case FarmStyleClassic:
		return farmPalette{
			barnWood:        farmMatDef{color: farmHexColor("#9c2b23"), roughness: 0.78, metallic: 0.0},
			barnTrim:        farmMatDef{color: farmHexColor("#ece6d8"), roughness: 0.72, metallic: 0.0},
			weatheredTimber: farmMatDef{color: farmHexColor("#6c4b2e"), roughness: 0.85, metallic: 0.0},
			roofShingle:     farmMatDef{color: farmHexColor("#443c36"), roughness: 0.84, metallic: 0.0},
			cobblestone:     farmMatDef{color: farmHexColor("#7f7b72"), roughness: 0.90, metallic: 0.0},
			goldenStraw:     farmMatDef{color: farmHexColor("#d6ad4e"), roughness: 0.92, metallic: 0.0},
			tilledSoil:      farmMatDef{color: farmHexColor("#4e3824"), roughness: 0.95, metallic: 0.0},
			cropFoliage:     farmMatDef{color: farmHexColor("#487a34"), roughness: 0.76, metallic: 0.0},
			pumpkinOrange:   farmMatDef{color: farmHexColor("#de6e1c"), roughness: 0.62, metallic: 0.0},
			wroughtIron:     farmMatDef{color: farmHexColor("#2b2e32"), roughness: 0.45, metallic: 0.86},
			sailCanvas:      farmMatDef{color: farmHexColor("#e4dac2"), roughness: 0.88, metallic: 0.0},
			tunicCloth:      farmMatDef{color: farmHexColor("#465d78"), roughness: 0.88, metallic: 0.0},
		}, true
	case FarmStyleMedieval:
		return farmPalette{
			barnWood:        farmMatDef{color: farmHexColor("#7d6245"), roughness: 0.86, metallic: 0.0},
			barnTrim:        farmMatDef{color: farmHexColor("#d4c5a6"), roughness: 0.82, metallic: 0.0},
			weatheredTimber: farmMatDef{color: farmHexColor("#4a3623"), roughness: 0.88, metallic: 0.0},
			roofShingle:     farmMatDef{color: farmHexColor("#6b4c32"), roughness: 0.88, metallic: 0.0},
			cobblestone:     farmMatDef{color: farmHexColor("#726c62"), roughness: 0.92, metallic: 0.0},
			goldenStraw:     farmMatDef{color: farmHexColor("#c49e48"), roughness: 0.94, metallic: 0.0},
			tilledSoil:      farmMatDef{color: farmHexColor("#463524"), roughness: 0.95, metallic: 0.0},
			cropFoliage:     farmMatDef{color: farmHexColor("#4d6e32"), roughness: 0.80, metallic: 0.0},
			pumpkinOrange:   farmMatDef{color: farmHexColor("#cc621b"), roughness: 0.66, metallic: 0.0},
			wroughtIron:     farmMatDef{color: farmHexColor("#262628"), roughness: 0.50, metallic: 0.84},
			sailCanvas:      farmMatDef{color: farmHexColor("#d8ccb2"), roughness: 0.90, metallic: 0.0},
			tunicCloth:      farmMatDef{color: farmHexColor("#6d4132"), roughness: 0.90, metallic: 0.0},
		}, true
	case FarmStyleNordic:
		return farmPalette{
			barnWood:        farmMatDef{color: farmHexColor("#7a2824"), roughness: 0.82, metallic: 0.0},
			barnTrim:        farmMatDef{color: farmHexColor("#e2e4e2"), roughness: 0.74, metallic: 0.0},
			weatheredTimber: farmMatDef{color: farmHexColor("#5e5346"), roughness: 0.86, metallic: 0.0},
			roofShingle:     farmMatDef{color: farmHexColor("#353c42"), roughness: 0.84, metallic: 0.0},
			cobblestone:     farmMatDef{color: farmHexColor("#6a7076"), roughness: 0.90, metallic: 0.0},
			goldenStraw:     farmMatDef{color: farmHexColor("#c8ad62"), roughness: 0.92, metallic: 0.0},
			tilledSoil:      farmMatDef{color: farmHexColor("#3f352c"), roughness: 0.95, metallic: 0.0},
			cropFoliage:     farmMatDef{color: farmHexColor("#3c6642"), roughness: 0.78, metallic: 0.0},
			pumpkinOrange:   farmMatDef{color: farmHexColor("#d26820"), roughness: 0.64, metallic: 0.0},
			wroughtIron:     farmMatDef{color: farmHexColor("#2c3238"), roughness: 0.44, metallic: 0.88},
			sailCanvas:      farmMatDef{color: farmHexColor("#dce0dc"), roughness: 0.88, metallic: 0.0},
			tunicCloth:      farmMatDef{color: farmHexColor("#344e64"), roughness: 0.88, metallic: 0.0},
		}, true
	case FarmStyleAutumn:
		return farmPalette{
			barnWood:        farmMatDef{color: farmHexColor("#8e3920"), roughness: 0.82, metallic: 0.0},
			barnTrim:        farmMatDef{color: farmHexColor("#e8d9be"), roughness: 0.76, metallic: 0.0},
			weatheredTimber: farmMatDef{color: farmHexColor("#634024"), roughness: 0.86, metallic: 0.0},
			roofShingle:     farmMatDef{color: farmHexColor("#543d2e"), roughness: 0.86, metallic: 0.0},
			cobblestone:     farmMatDef{color: farmHexColor("#867a6c"), roughness: 0.90, metallic: 0.0},
			goldenStraw:     farmMatDef{color: farmHexColor("#e0aa3c"), roughness: 0.90, metallic: 0.0},
			tilledSoil:      farmMatDef{color: farmHexColor("#553820"), roughness: 0.94, metallic: 0.0},
			cropFoliage:     farmMatDef{color: farmHexColor("#7d7828"), roughness: 0.78, metallic: 0.0},
			pumpkinOrange:   farmMatDef{color: farmHexColor("#eb6c14"), roughness: 0.58, metallic: 0.0},
			wroughtIron:     farmMatDef{color: farmHexColor("#332c28"), roughness: 0.48, metallic: 0.82},
			sailCanvas:      farmMatDef{color: farmHexColor("#e6d5b4"), roughness: 0.88, metallic: 0.0},
			tunicCloth:      farmMatDef{color: farmHexColor("#7c4428"), roughness: 0.88, metallic: 0.0},
		}, true
	default:
		return farmPalette{}, false
	}
}

func farmIsPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func farmResolveSpec(spec FarmSpec) (farmResolvedSpec, error) {
	assetType := strings.ToLower(strings.TrimSpace(spec.Type))
	if assetType == "" {
		assetType = DefaultFarmType
	}
	validType := false
	for _, t := range FarmTypes() {
		if assetType == t {
			validType = true
			break
		}
	}
	if !validType {
		return farmResolvedSpec{}, fmt.Errorf("scene: unsupported farm type %q (want one of: %s)", spec.Type, strings.Join(FarmTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(spec.Style))
	if style == "" {
		style = DefaultFarmStyle
	}
	palette, ok := farmResolvePalette(style)
	if !ok {
		return farmResolvedSpec{}, fmt.Errorf("scene: unsupported farm style %q (want one of: %s)", spec.Style, strings.Join(FarmStyles(), ", "))
	}

	crop := strings.ToLower(strings.TrimSpace(spec.Crop))
	if crop == "" {
		crop = DefaultFarmCrop
	}
	validCrop := false
	for _, c := range FarmCrops() {
		if crop == c {
			validCrop = true
			break
		}
	}
	if !validCrop {
		return farmResolvedSpec{}, fmt.Errorf("scene: unsupported farm crop %q (want one of: %s)", spec.Crop, strings.Join(FarmCrops(), ", "))
	}

	defW, defD, defH := farmDefaultDims(assetType)
	w := spec.Width
	if w == 0 {
		w = defW
	} else if !farmIsPositiveFinite(w) {
		return farmResolvedSpec{}, fmt.Errorf("scene: farm width must be positive, got %v", spec.Width)
	}
	d := spec.Depth
	if d == 0 {
		d = defD
	} else if !farmIsPositiveFinite(d) {
		return farmResolvedSpec{}, fmt.Errorf("scene: farm depth must be positive, got %v", spec.Depth)
	}
	h := spec.Height
	if h == 0 {
		h = defH
	} else if !farmIsPositiveFinite(h) {
		return farmResolvedSpec{}, fmt.Errorf("scene: farm height must be positive, got %v", spec.Height)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultFarmSeed
	}

	return farmResolvedSpec{
		assetType: assetType,
		style:     style,
		crop:      crop,
		width:     w,
		depth:     d,
		height:    h,
		seed:      seed,
		palette:   palette,
	}, nil
}

// farmRNG is a deterministic xorshift64* PRNG for rural prop variation.
type farmRNG struct {
	state uint64
}

func farmNewRNG(seed int64) *farmRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xfeedfacecafebeef
	}
	return &farmRNG{state: s}
}

func (r *farmRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *farmRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *farmRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

// farmMeshBuilder accumulates indexed triangle geometry with clean world-scale UVs and unit normals.
type farmMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func farmNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func farmCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func farmSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func farmAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func farmScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func farmTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *farmMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *farmMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := farmNormalize3(n)
	i0 := b.AddVertex(p0, nn, farmTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, farmTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, farmTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *farmMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := farmNormalize3(n)
	i0 := b.AddVertex(p0, nn, farmTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, farmTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, farmTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, farmTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

// addBox emits an axis-aligned closed box [x0,x1] x [y0,y1] x [z0,z1].
func (b *farmMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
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
func (b *farmMeshBuilder) AddRotatedBoxY(cx, cz, sx, sz, y0, y1, yawRad float64) {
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
func (b *farmMeshBuilder) AddTaperedBox(cx, cz, y0, y1, sx0, sz0, sx1, sz1 float64) {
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
	b.AddQuad(b01, b11, t11, t01, farmCross3(farmSub3(b11, b01), farmSub3(t01, b01)))
	b.AddQuad(b10, b00, t00, t10, farmCross3(farmSub3(b00, b10), farmSub3(t10, b10)))
	b.AddQuad(b11, b10, t10, t11, farmCross3(farmSub3(b10, b11), farmSub3(t11, b11)))
	b.AddQuad(b00, b01, t01, t00, farmCross3(farmSub3(b01, b00), farmSub3(t00, b00)))
}

// addBeam emits a closed rectangular beam from p0 to p1 with cross-section (width along u, thickness along v).
func (b *farmMeshBuilder) AddBeam(p0, p1, upHint [3]float64, width, thickness float64) {
	axis := farmSub3(p1, p0)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length <= 1e-7 || width <= 1e-7 || thickness <= 1e-7 {
		return
	}
	dir := farmScale3(axis, 1.0/length)
	up := farmNormalize3(upHint)
	if math.Abs(dir[0]*up[0]+dir[1]*up[1]+dir[2]*up[2]) > 0.96 {
		if math.Abs(dir[1]) < 0.9 {
			up = [3]float64{0, 1, 0}
		} else {
			up = [3]float64{1, 0, 0}
		}
	}
	u := farmNormalize3(farmCross3(up, dir))
	v := farmNormalize3(farmCross3(dir, u))
	hu := farmScale3(u, width*0.5)
	hv := farmScale3(v, thickness*0.5)

	pt := func(base [3]float64, su, sv float64) [3]float64 {
		return farmAdd3(base, farmAdd3(farmScale3(hu, su), farmScale3(hv, sv)))
	}
	a00, a10, a11, a01 := pt(p0, -1, -1), pt(p0, 1, -1), pt(p0, 1, 1), pt(p0, -1, 1)
	b00, b10, b11, b01 := pt(p1, -1, -1), pt(p1, 1, -1), pt(p1, 1, 1), pt(p1, -1, 1)

	b.AddQuad(a01, a11, b11, b01, v)
	b.AddQuad(a10, a00, b00, b10, farmScale3(v, -1))
	b.AddQuad(a11, a10, b10, b11, u)
	b.AddQuad(a00, a01, b01, b00, farmScale3(u, -1))
	b.AddQuad(a00, a10, a11, a01, farmScale3(dir, -1))
	b.AddQuad(b01, b11, b10, b00, dir)
}

// addCylinderY emits a closed vertical cylinder or frustum along Y from y0 (rBot) to y1 (rTop).
func (b *farmMeshBuilder) AddCylinderY(cx, cz, y0, y1, rBot, rTop float64, segs int) {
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

// addRingY emits a closed hollow cylindrical ring wall along Y from y0 to y1.
func (b *farmMeshBuilder) AddRingY(cx, cz, y0, y1, rInner, rOuter float64, segs int) {
	if y1 <= y0+1e-7 || rOuter <= rInner+1e-6 || segs < 3 {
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

		b.AddQuad(ob1, ob0, ot0, ot1, [3]float64{cm, 0, sm})
		b.AddQuad(ib0, ib1, it1, it0, [3]float64{-cm, 0, -sm})
		b.AddQuad(ot1, ot0, it0, it1, [3]float64{0, 1, 0})
		b.AddQuad(ob0, ob1, ib1, ib0, [3]float64{0, -1, 0})
	}
}

// addFrustum emits a closed frustum tube between arbitrary 3D points p0 (r0) and p1 (r1).
func (b *farmMeshBuilder) AddFrustum(p0, p1 [3]float64, r0, r1 float64, segs int) {
	if (r0 <= 1e-7 && r1 <= 1e-7) || segs < 3 {
		return
	}
	axis := farmSub3(p1, p0)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length <= 1e-7 {
		return
	}
	dir := farmScale3(axis, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := farmNormalize3(farmCross3(up, dir))
	v := farmNormalize3(farmCross3(dir, u))

	dr := r0 - r1
	slopeLen := math.Hypot(length, dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)

		dir0 := farmAdd3(farmScale3(u, math.Cos(a0)), farmScale3(v, math.Sin(a0)))
		dir1 := farmAdd3(farmScale3(u, math.Cos(a1)), farmScale3(v, math.Sin(a1)))
		dirM := farmAdd3(farmScale3(u, math.Cos(am)), farmScale3(v, math.Sin(am)))

		q0 := farmAdd3(p0, farmScale3(dir0, r0))
		q1 := farmAdd3(p0, farmScale3(dir1, r0))
		t0 := farmAdd3(p1, farmScale3(dir0, r1))
		t1 := farmAdd3(p1, farmScale3(dir1, r1))

		nSide := farmNormalize3(farmAdd3(farmScale3(dirM, nRadial), farmScale3(dir, nAxial)))
		if r1 <= 1e-6 {
			b.AddTri(q0, q1, p1, nSide)
		} else if r0 <= 1e-6 {
			b.AddTri(p0, t1, t0, nSide)
		} else {
			b.AddQuad(q0, q1, t1, t0, nSide)
		}
		if r0 > 1e-6 {
			b.AddTri(p0, q1, q0, farmScale3(dir, -1))
		}
		if r1 > 1e-6 {
			b.AddTri(p1, t0, t1, dir)
		}
	}
}

func (b *farmMeshBuilder) AddStrut(p0, p1 [3]float64, r float64, segs int) {
	b.AddFrustum(p0, p1, r, r, segs)
}

// addEllipsoid emits a UV ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func (b *farmMeshBuilder) AddEllipsoid(cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 || latSegs < 3 || lonSegs < 4 {
		return
	}
	pt := func(phi, theta float64) ([3]float64, [3]float64) {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		p := [3]float64{cx + rx*sp*ct, cy + ry*cp, cz + rz*sp*st}
		n := farmNormalize3([3]float64{sp * ct / rx, cp / ry, sp * st / rz})
		return p, n
	}
	for i := range latSegs {
		phi0 := math.Pi * float64(i) / float64(latSegs)
		phi1 := math.Pi * float64(i+1) / float64(latSegs)
		for j := range lonSegs {
			th0 := 2.0 * math.Pi * float64(j) / float64(lonSegs)
			th1 := 2.0 * math.Pi * float64(j+1) / float64(lonSegs)
			p00, _ := pt(phi0, th0)
			p10, _ := pt(phi1, th0)
			p11, _ := pt(phi1, th1)
			p01, _ := pt(phi0, th1)
			_, nm := pt(0.5*(phi0+phi1), 0.5*(th0+th1))
			if i == 0 {
				b.AddTri(p00, p11, p10, nm)
			} else if i == latSegs-1 {
				b.AddTri(p00, p01, p10, nm)
			} else {
				b.AddQuad(p00, p01, p11, p10, nm)
			}
		}
	}
}

// addConvexPrismZ extrudes a convex CCW 2D profile [(x,y)...] along Z from z0 to z1.
func (b *farmMeshBuilder) AddConvexPrismZ(profile [][2]float64, z0, z1 float64) {
	n := len(profile)
	if n < 3 || z1 <= z0+1e-7 {
		return
	}
	// Front (+Z) and back (-Z) caps using triangle fan from vertex 0.
	p0f := [3]float64{profile[0][0], profile[0][1], z1}
	p0b := [3]float64{profile[0][0], profile[0][1], z0}
	for i := 1; i < n-1; i++ {
		p1f := [3]float64{profile[i][0], profile[i][1], z1}
		p2f := [3]float64{profile[i+1][0], profile[i+1][1], z1}
		b.AddTri(p0f, p1f, p2f, [3]float64{0, 0, 1})

		p1b := [3]float64{profile[i][0], profile[i][1], z0}
		p2b := [3]float64{profile[i+1][0], profile[i+1][1], z0}
		b.AddTri(p0b, p2b, p1b, [3]float64{0, 0, -1})
	}
	// Side quads.
	for i := range n {
		j := (i + 1) % n
		ax, ay := profile[i][0], profile[i][1]
		bx, by := profile[j][0], profile[j][1]
		ex, ey := bx-ax, by-ay
		// Outward normal for CCW profile is (ey, -ex, 0).
		nSide := farmNormalize3([3]float64{ey, -ex, 0})
		b.AddQuad(
			[3]float64{ax, ay, z1},
			[3]float64{ax, ay, z0},
			[3]float64{bx, by, z0},
			[3]float64{bx, by, z1},
			nSide,
		)
	}
}

type farmBuilders struct {
	barnWood        farmMeshBuilder
	barnTrim        farmMeshBuilder
	weatheredTimber farmMeshBuilder
	roofShingle     farmMeshBuilder
	cobblestone     farmMeshBuilder
	goldenStraw     farmMeshBuilder
	tilledSoil      farmMeshBuilder
	cropFoliage     farmMeshBuilder
	pumpkinOrange   farmMeshBuilder
	wroughtIron     farmMeshBuilder
	sailCanvas      farmMeshBuilder
	tunicCloth      farmMeshBuilder
}

// BuildFarm generates a deterministic, ground-aligned (Y=0) procedural rural farm,
// barn, windmill, or countryside prop with distinct PBR materials, clean UVs, unit normals, and glTF tangents.
func BuildFarm(spec FarmSpec) (*sceneclothedit1.Scene, FarmStats, error) {
	norm, err := farmResolveSpec(spec)
	if err != nil {
		return nil, FarmStats{}, err
	}

	rng := farmNewRNG(norm.seed)
	var fb farmBuilders

	switch norm.assetType {
	case FarmTypeBarn:
		farmBuildBarn(&fb, norm.width, norm.depth, norm.height, rng)
	case FarmTypeWindmill:
		farmBuildWindmill(&fb, norm.width, norm.depth, norm.height, rng)
	case FarmTypeWell:
		farmBuildWell(&fb, norm.width, norm.depth, norm.height, rng)
	case FarmTypeScarecrow:
		farmBuildScarecrow(&fb, norm.width, norm.depth, norm.height, rng)
	case FarmTypeHaystack:
		farmBuildHaystack(&fb, norm.width, norm.depth, norm.height, rng)
	case FarmTypeFarmCart:
		farmBuildFarmCart(&fb, norm.width, norm.depth, norm.height, norm.crop, rng)
	case FarmTypeCropPlot:
		farmBuildCropPlot(&fb, norm.width, norm.depth, norm.height, norm.crop, rng)
	case FarmTypeFarmstead:
		farmBuildFarmstead(&fb, norm.width, norm.depth, norm.height, norm.crop, rng)
	}

	type farmSlot struct {
		name    string
		builder *farmMeshBuilder
		mat     farmMatDef
	}
	pal := norm.palette
	slots := []farmSlot{
		{name: "barn_wood", builder: &fb.barnWood, mat: pal.barnWood},
		{name: "barn_trim", builder: &fb.barnTrim, mat: pal.barnTrim},
		{name: "weathered_timber", builder: &fb.weatheredTimber, mat: pal.weatheredTimber},
		{name: "roof_shingle", builder: &fb.roofShingle, mat: pal.roofShingle},
		{name: "cobblestone", builder: &fb.cobblestone, mat: pal.cobblestone},
		{name: "golden_straw", builder: &fb.goldenStraw, mat: pal.goldenStraw},
		{name: "tilled_soil", builder: &fb.tilledSoil, mat: pal.tilledSoil},
		{name: "crop_foliage", builder: &fb.cropFoliage, mat: pal.cropFoliage},
		{name: "pumpkin_orange", builder: &fb.pumpkinOrange, mat: pal.pumpkinOrange},
		{name: "wrought_iron", builder: &fb.wroughtIron, mat: pal.wroughtIron},
		{name: "sail_canvas", builder: &fb.sailCanvas, mat: pal.sailCanvas},
		{name: "tunic_cloth", builder: &fb.tunicCloth, mat: pal.tunicCloth},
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
			return nil, FarmStats{}, fmt.Errorf("scene: farm %s %s tangents: %w", norm.assetType, sl.name, err)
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
			BaseColor: sl.mat.color,
			Roughness: sl.mat.roughness,
			Metallic:  sl.mat.metallic,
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
		return nil, FarmStats{}, fmt.Errorf("scene: farm %q produced no geometry", norm.assetType)
	}

	nodeName := "farm_" + strings.ReplaceAll(norm.assetType, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, FarmStats{}, err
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
	stats := FarmStats{
		Type:        norm.assetType,
		Style:       norm.style,
		Crop:        norm.crop,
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

// BuildFarmSceneDoc constructs and validates a companion NSGo Game v4 .scene.yaml
// showcasing the generated rural farm asset with sunny golden countryside lighting and hero framing.
func BuildFarmSceneDoc(stats FarmStats, modelPath string) (*sceneformat.SceneDoc, []byte, error) {
	if strings.TrimSpace(modelPath) == "" {
		return nil, nil, fmt.Errorf("scene: farm scene model path cannot be empty")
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

	// Primary 3/4 golden-hour countryside hero camera.
	camDist := radius * 2.6
	camX := cx + camDist*0.66
	camY := cy + radius*0.48
	camZ := cz + camDist*0.76
	camPitch, camYaw := LookAtEuler(camX, camY, camZ, cx, cy, cz)

	// Secondary elevated countryside overview camera.
	ovX := cx - camDist*0.72
	ovY := cy + radius*1.32
	ovZ := cz + camDist*0.62
	ovPitch, ovYaw := LookAtEuler(ovX, ovY, ovZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(math.Max(200, camDist*16))

	sunInt := float32(3.1)
	skyFillInt := float32(0.95)
	bounceRimInt := float32(0.75)
	ambInt := float32(0.38)
	iblInt := float32(0.65)
	expVal := float32(1.0)

	sunPos := [3]float64{cx + radius*3.2, cy + radius*3.4, cz + radius*2.4}
	sunPitch, sunYaw := LookAtEuler(sunPos[0], sunPos[1], sunPos[2], cx, cy, cz)

	fillPos := [3]float64{cx - radius*2.8, cy + radius*2.4, cz + radius*2.0}
	fillPitch, fillYaw := LookAtEuler(fillPos[0], fillPos[1], fillPos[2], cx, cy, cz)

	rimPos := [3]float64{cx - radius*2.0, cy + radius*1.8, cz - radius*3.2}
	rimPitch, rimYaw := LookAtEuler(rimPos[0], rimPos[1], rimPos[2], cx, cy, cz)

	assetID := "farm_" + strings.ReplaceAll(stats.Type, "-", "_")
	title := "Farm " + strings.ToUpper(stats.Type[:1]) + stats.Type[1:]

	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    title,
		Environment: &sceneformat.EnvironmentDoc{
			Sky: &sceneformat.SkyDoc{
				Kind:    sceneformat.SkyGradient,
				Zenith:  "#4c86c6",
				Horizon: "#f2d6a2",
				Ground:  "#6e7848",
			},
			AmbientColor:     "#e8d4b0",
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
						Name: "Countryside Hero Camera",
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
						Name: "Countryside Overview Camera",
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
						ID:   "golden_sun",
						Name: "Golden Countryside Sun",
						X:    RoundF32Signed(sunPos[0]),
						Y:    RoundF32Signed(sunPos[1]),
						PosZ: RoundF32Signed(sunPos[2]),
						RotX: RoundF32Signed(sunPitch),
						RotY: RoundF32Signed(sunYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     "#fff0cc",
							Intensity: &sunInt,
							Shadows:   true,
							Shadow: sceneformat.ShadowSettings{
								MaxDistance: float32(math.Ceil(radius * 12)),
								Softness:    1.4,
							},
						},
					},
					{
						ID:   "sky_fill",
						Name: "Countryside Sky Fill",
						X:    RoundF32Signed(fillPos[0]),
						Y:    RoundF32Signed(fillPos[1]),
						PosZ: RoundF32Signed(fillPos[2]),
						RotX: RoundF32Signed(fillPitch),
						RotY: RoundF32Signed(fillYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     "#a6c8f0",
							Intensity: &skyFillInt,
						},
					},
					{
						ID:   "meadow_rim",
						Name: "Warm Meadow Rim",
						X:    RoundF32Signed(rimPos[0]),
						Y:    RoundF32Signed(rimPos[1]),
						PosZ: RoundF32Signed(rimPos[2]),
						RotX: RoundF32Signed(rimPitch),
						RotY: RoundF32Signed(rimYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     "#f5c278",
							Intensity: &bounceRimInt,
						},
					},
					{
						ID:     assetID,
						Name:   title,
						Groups: []string{"farm", stats.Type, stats.Style, stats.Crop},
						Model:  modelPath,
					},
				},
			},
		},
	}

	if err := sceneformat.Validate(doc); err != nil {
		return nil, nil, fmt.Errorf("scene: validate farm scene: %w", err)
	}
	encoded, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, nil, fmt.Errorf("scene: encode farm scene: %w", err)
	}
	return doc, encoded, nil
}

// ============================================================================
// Reusable countryside prop helpers (all farm-prefixed)
// ============================================================================

func farmAddPumpkin(fb *farmBuilders, cx, yBase, cz, radius, yaw float64) {
	ry := radius * 0.74
	cy := yBase + ry*0.92
	ribs := 8
	for i := range ribs {
		a := yaw + 2.0*math.Pi*float64(i)/float64(ribs)
		ox := math.Cos(a) * radius * 0.24
		oz := math.Sin(a) * radius * 0.24
		fb.pumpkinOrange.AddEllipsoid(cx+ox, cy, cz+oz, radius*0.76, ry, radius*0.76, 6, 8)
	}
	// Curved green stem at crown.
	p0 := [3]float64{cx, yBase + ry*1.75, cz}
	p1 := [3]float64{cx + math.Cos(yaw)*radius*0.18, yBase + ry*2.15, cz + math.Sin(yaw)*radius*0.18}
	fb.cropFoliage.AddFrustum(p0, p1, radius*0.12, radius*0.06, 6)
}

func farmAddCabbage(fb *farmBuilders, cx, yBase, cz, radius, yaw float64) {
	cy := yBase + radius*0.78
	fb.cropFoliage.AddEllipsoid(cx, cy, cz, radius*0.86, radius*0.78, radius*0.86, 6, 8)
	// Outer spreading cabbage leaves.
	for i := range 5 {
		a := yaw + 2.0*math.Pi*float64(i)/5.0
		lx := cx + math.Cos(a)*radius*0.72
		lz := cz + math.Sin(a)*radius*0.72
		fb.cropFoliage.AddEllipsoid(lx, yBase+radius*0.42, lz, radius*0.58, radius*0.26, radius*0.58, 4, 6)
	}
}

func farmAddWheatClump(fb *farmBuilders, cx, yBase, cz, stalkH float64, rng *farmRNG) {
	stalks := 5
	for i := range stalks {
		a := 2.0*math.Pi*float64(i)/float64(stalks) + rng.RangeF(-0.25, 0.25)
		rOff := rng.RangeF(0.02, 0.09)
		lean := rng.RangeF(0.05, 0.14)
		h := stalkH * rng.RangeF(0.84, 1.08)
		p0 := [3]float64{cx + math.Cos(a)*rOff, yBase, cz + math.Sin(a)*rOff}
		pMid := [3]float64{p0[0] + math.Cos(a)*lean*0.45, yBase + h*0.66, p0[2] + math.Sin(a)*lean*0.45}
		pTop := [3]float64{p0[0] + math.Cos(a)*lean, yBase + h, p0[2] + math.Sin(a)*lean}
		fb.goldenStraw.AddFrustum(p0, pMid, 0.014, 0.010, 5)
		// Plump golden wheat ear at tip.
		fb.goldenStraw.AddFrustum(pMid, pTop, 0.024, 0.008, 5)
	}
	// Low green leaf blades at stalk base.
	for i := range 3 {
		a := rng.RangeF(0, 2.0*math.Pi)
		p0 := [3]float64{cx, yBase, cz}
		p1 := [3]float64{cx + math.Cos(a)*0.16, yBase + stalkH*0.26, cz + math.Sin(a)*0.16}
		fb.cropFoliage.AddBeam(p0, p1, [3]float64{0, 1, 0}, 0.035, 0.010)
		_ = i
	}
}

func farmAddHayBale(fb *farmBuilders, cx, yBase, cz, lenX, lenZ, h, yaw float64) {
	fb.goldenStraw.AddRotatedBoxY(cx, cz, lenX, lenZ, yBase, yBase+h, yaw)
	// Two dark twine binding bands wrapping around the bale.
	c, s := math.Cos(yaw), math.Sin(yaw)
	for _, side := range []float64{-0.26, 0.26} {
		lx := side * lenX
		bx := cx + lx*c
		bz := cz - lx*s
		fb.weatheredTimber.AddRotatedBoxY(bx, bz, 0.028, lenZ+0.018, yBase-0.004, yBase+h+0.004, yaw)
	}
}

func farmAddPitchfork(fb *farmBuilders, base, tip [3]float64) {
	axis := farmSub3(tip, base)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < 0.3 {
		return
	}
	dir := farmScale3(axis, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	side := farmNormalize3(farmCross3(up, dir))
	tineBend := farmNormalize3(farmCross3(dir, side))

	// Wooden handle shaft.
	ferrulePos := farmAdd3(base, farmScale3(dir, length*0.76))
	fb.weatheredTimber.AddFrustum(base, ferrulePos, 0.022, 0.020, 6)
	// Iron ferrule collar & crossbar.
	barPos := farmAdd3(base, farmScale3(dir, length*0.80))
	fb.wroughtIron.AddFrustum(ferrulePos, barPos, 0.025, 0.023, 6)
	leftBar := farmAdd3(barPos, farmScale3(side, -0.14))
	rightBar := farmAdd3(barPos, farmScale3(side, 0.14))
	fb.wroughtIron.AddStrut(leftBar, rightBar, 0.012, 6)

	// Three forged iron tines extending to tip with slight upward curve.
	tineLen := length * 0.22
	for _, off := range []float64{-0.13, 0, 0.13} {
		t0 := farmAdd3(barPos, farmScale3(side, off))
		tMid := farmAdd3(t0, farmAdd3(farmScale3(dir, tineLen*0.55), farmScale3(tineBend, 0.02)))
		tEnd := farmAdd3(t0, farmAdd3(farmScale3(dir, tineLen), farmScale3(tineBend, 0.055)))
		fb.wroughtIron.AddFrustum(t0, tMid, 0.010, 0.008, 5)
		fb.wroughtIron.AddFrustum(tMid, tEnd, 0.008, 0.003, 5)
	}
}

func farmAddSpokedWheel(fb *farmBuilders, cx, cy, cz, radius, tireW float64, spokes int) {
	// Wooden hub along X axis.
	hubR := radius * 0.18
	fb.weatheredTimber.AddFrustum(
		[3]float64{cx - tireW*0.75, cy, cz},
		[3]float64{cx + tireW*0.75, cy, cz},
		hubR, hubR, 10,
	)
	fb.wroughtIron.AddFrustum(
		[3]float64{cx - tireW*0.82, cy, cz},
		[3]float64{cx + tireW*0.82, cy, cz},
		hubR*0.48, hubR*0.48, 8,
	)

	// Radial wooden spokes.
	rimInner := radius * 0.84
	for i := range spokes {
		a := 2.0 * math.Pi * float64(i) / float64(spokes)
		p0 := [3]float64{cx, cy + math.Sin(a)*hubR*0.8, cz + math.Cos(a)*hubR*0.8}
		p1 := [3]float64{cx, cy + math.Sin(a)*rimInner, cz + math.Cos(a)*rimInner}
		fb.weatheredTimber.AddFrustum(p0, p1, radius*0.048, radius*0.038, 6)
	}

	// Segmented wooden felloe rim + outer wrought-iron tire band.
	rimSegs := max(14, spokes*2)
	woodOuter := radius * 0.96
	for i := range rimSegs {
		a0 := 2.0 * math.Pi * float64(i) / float64(rimSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(rimSegs)
		p0 := [3]float64{cx, cy + math.Sin(a0)*((rimInner+woodOuter)*0.5), cz + math.Cos(a0)*((rimInner+woodOuter)*0.5)}
		p1 := [3]float64{cx, cy + math.Sin(a1)*((rimInner+woodOuter)*0.5), cz + math.Cos(a1)*((rimInner+woodOuter)*0.5)}
		fb.weatheredTimber.AddBeam(p0, p1, [3]float64{1, 0, 0}, woodOuter-rimInner, tireW*0.92)

		t0 := [3]float64{cx, cy + math.Sin(a0)*((woodOuter+radius)*0.5), cz + math.Cos(a0)*((woodOuter+radius)*0.5)}
		t1 := [3]float64{cx, cy + math.Sin(a1)*((woodOuter+radius)*0.5), cz + math.Cos(a1)*((woodOuter+radius)*0.5)}
		fb.wroughtIron.AddBeam(t0, t1, [3]float64{1, 0, 0}, radius-woodOuter+0.008, tireW)
	}
}

func farmAddSplitRailFenceSegment(fb *farmBuilders, p0, p1 [3]float64, fenceH float64) {
	// Vertical timber posts at endpoints.
	fb.weatheredTimber.AddCylinderY(p0[0], p0[2], p0[1], p0[1]+fenceH, 0.068, 0.060, 6)
	fb.weatheredTimber.AddCylinderY(p1[0], p1[2], p1[1], p1[1]+fenceH, 0.068, 0.060, 6)
	// Two horizontal split rails.
	for _, frac := range []float64{0.42, 0.80} {
		ry := p0[1] + fenceH*frac
		fb.weatheredTimber.AddBeam(
			[3]float64{p0[0], ry, p0[2]},
			[3]float64{p1[0], ry, p1[2]},
			[3]float64{0, 1, 0},
			0.055, 0.085,
		)
	}
}

// ============================================================================
// Preset 1: barn (gambrel-roof timber barn with X-braced double doors & loft hoist)
// ============================================================================

func farmBuildBarn(fb *farmBuilders, w, d, h float64, rng *farmRNG) {
	hw, hd := w*0.5, d*0.5
	foundH := min(h*0.09, 0.58)
	eaveY := h * 0.50
	kneeY := h * 0.78
	ridgeY := h * 0.94
	kneeX := hw * 0.64

	// Cobblestone foundation plinth resting on Y=0 + corner stone quoins.
	fb.cobblestone.AddBox(-hw-0.08, hw+0.08, 0, foundH, -hd-0.08, hd+0.08)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fb.cobblestone.AddBox(sx*hw-0.14, sx*hw+0.14, 0, foundH+0.08, sz*hd-0.14, sz*hd+0.14)
		}
	}

	// Main lower painted barn walls.
	fb.barnWood.AddBox(-hw, hw, foundH, eaveY, -hd, hd)

	// Subtle vertical board-and-batten ribs along left and right walls.
	battenCount := max(6, int(math.Round(d/0.75)))
	for i := range battenCount {
		bz := -hd + 0.35 + (d-0.70)*float64(i)/float64(max(1, battenCount-1))
		fb.barnWood.AddBox(-hw-0.025, -hw, foundH, eaveY, bz-0.03, bz+0.03)
		fb.barnWood.AddBox(hw, hw+0.025, foundH, eaveY, bz-0.03, bz+0.03)
	}

	// White corner trim boards.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fb.barnTrim.AddBox(sx*hw-0.08, sx*hw+0.08, foundH, eaveY, sz*hd-0.08, sz*hd+0.08)
		}
	}

	// Upper gambrel gable volume (CCW profile extruded along Z).
	gambrelProfile := [][2]float64{
		{-hw, eaveY},
		{hw, eaveY},
		{kneeX, kneeY},
		{0, ridgeY},
		{-kneeX, kneeY},
	}
	fb.barnWood.AddConvexPrismZ(gambrelProfile, -hd, hd)

	// Gambrel roof slopes (4 shingled roof planes overhanging front/back/sides).
	roofOverZ := 0.38
	roofT := 0.14
	addRoofSlope := func(x0, y0, x1, y1 float64) {
		dx, dy := x1-x0, y1-y0
		l := math.Hypot(dx, dy)
		// Outward normal pointing up/out from roof slope.
		nx, ny := -dy/l, dx/l
		if ny < 0 {
			nx, ny = -nx, -ny
		}
		ex := dx / l * 0.22
		ey := dy / l * 0.22
		ax, ay := x0-ex, y0-ey
		bx, by := x1+ex*0.35, y1+ey*0.35
		prof := [][2]float64{
			{ax, ay},
			{bx, by},
			{bx + nx*roofT, by + ny*roofT},
			{ax + nx*roofT, ay + ny*roofT},
		}
		// Ensure CCW winding.
		cross := (prof[1][0]-prof[0][0])*(prof[2][1]-prof[0][1]) - (prof[1][1]-prof[0][1])*(prof[2][0]-prof[0][0])
		if cross < 0 {
			prof[1], prof[3] = prof[3], prof[1]
		}
		fb.roofShingle.AddConvexPrismZ(prof, -hd-roofOverZ, hd+roofOverZ)
	}
	// Right lower, right upper, left upper, left lower slopes.
	addRoofSlope(hw, eaveY, kneeX, kneeY)
	addRoofSlope(kneeX, kneeY, 0, ridgeY)
	addRoofSlope(-kneeX, kneeY, 0, ridgeY)
	addRoofSlope(-hw, eaveY, -kneeX, kneeY)

	// White gable fascia trim along front & back gambrel roof edges.
	for _, fz := range []float64{hd + roofOverZ - 0.04, -hd - roofOverZ + 0.04} {
		fb.barnTrim.AddBeam([3]float64{-hw - 0.14, eaveY - 0.10, fz}, [3]float64{-kneeX, kneeY + 0.06, fz}, [3]float64{0, 0, 1}, 0.12, 0.09)
		fb.barnTrim.AddBeam([3]float64{-kneeX, kneeY + 0.06, fz}, [3]float64{0, ridgeY + 0.09, fz}, [3]float64{0, 0, 1}, 0.12, 0.09)
		fb.barnTrim.AddBeam([3]float64{0, ridgeY + 0.09, fz}, [3]float64{kneeX, kneeY + 0.06, fz}, [3]float64{0, 0, 1}, 0.12, 0.09)
		fb.barnTrim.AddBeam([3]float64{kneeX, kneeY + 0.06, fz}, [3]float64{hw + 0.14, eaveY - 0.10, fz}, [3]float64{0, 0, 1}, 0.12, 0.09)
	}
	// Timber ridge cap beam.
	fb.weatheredTimber.AddBox(-0.10, 0.10, ridgeY+0.06, ridgeY+0.20, -hd-roofOverZ, hd+roofOverZ)

	// Front (+Z) X-braced double barn doors.
	doorW := min(w*0.44, 2.8)
	doorH := min(eaveY-foundH-0.18, 2.55)
	hdw := doorW * 0.5
	doorY0 := foundH
	doorY1 := foundH + doorH
	doorZ := hd + 0.03
	// White outer door frame.
	fb.barnTrim.AddBox(-hdw-0.12, hdw+0.12, doorY1, doorY1+0.12, hd, doorZ+0.07)
	fb.barnTrim.AddBox(-hdw-0.12, -hdw, doorY0, doorY1+0.12, hd, doorZ+0.07)
	fb.barnTrim.AddBox(hdw, hdw+0.12, doorY0, doorY1+0.12, hd, doorZ+0.07)
	// Stone entry ramp threshold.
	fb.cobblestone.AddTaperedBox(0, hd+0.26, 0, foundH, doorW+0.5, 0.65, doorW+0.3, 0.35)

	// Left and right door leaves with white perimeter & X-bracing.
	for _, side := range []float64{-1, 1} {
		lx0 := 0.03
		lx1 := hdw - 0.02
		if side < 0 {
			lx0, lx1 = -hdw+0.02, -0.03
		}
		fb.barnWood.AddBox(lx0, lx1, doorY0, doorY1, hd, doorZ+0.03)
		// Perimeter white trim rails.
		fb.barnTrim.AddBox(lx0, lx1, doorY0, doorY0+0.10, doorZ, doorZ+0.06)
		fb.barnTrim.AddBox(lx0, lx1, doorY1-0.10, doorY1, doorZ, doorZ+0.06)
		fb.barnTrim.AddBox(lx0, lx0+0.09, doorY0, doorY1, doorZ, doorZ+0.06)
		fb.barnTrim.AddBox(lx1-0.09, lx1, doorY0, doorY1, doorZ, doorZ+0.06)
		// White X-brace diagonals.
		fb.barnTrim.AddBeam([3]float64{lx0 + 0.06, doorY0 + 0.06, doorZ + 0.04}, [3]float64{lx1 - 0.06, doorY1 - 0.06, doorZ + 0.04}, [3]float64{0, 0, 1}, 0.09, 0.045)
		fb.barnTrim.AddBeam([3]float64{lx1 - 0.06, doorY0 + 0.06, doorZ + 0.04}, [3]float64{lx0 + 0.06, doorY1 - 0.06, doorZ + 0.04}, [3]float64{0, 0, 1}, 0.09, 0.045)
		// Wrought-iron strap hinges.
		hxOuter := lx1
		hxInner := lx1 - 0.36
		if side < 0 {
			hxOuter = lx0
			hxInner = lx0 + 0.36
		}
		for _, hy := range []float64{doorY0 + doorH*0.24, doorY0 + doorH*0.76} {
			fb.wroughtIron.AddBox(min(hxOuter, hxInner), max(hxOuter, hxInner), hy-0.03, hy+0.03, doorZ+0.04, doorZ+0.075)
		}
	}
	// Center iron latch handles.
	fb.wroughtIron.AddBox(-0.08, -0.02, doorY0+doorH*0.46, doorY0+doorH*0.56, doorZ+0.05, doorZ+0.09)
	fb.wroughtIron.AddBox(0.02, 0.08, doorY0+doorH*0.46, doorY0+doorH*0.56, doorZ+0.05, doorZ+0.09)

	// Upper hayloft window / loading door + projecting timber beam hoist & pulley.
	loftW := min(w*0.24, 1.4)
	loftH := min((kneeY-eaveY)*0.85, 1.35)
	loftY0 := eaveY + 0.16
	loftY1 := loftY0 + loftH
	hlw := loftW * 0.5
	fb.barnTrim.AddBox(-hlw-0.08, hlw+0.08, loftY0-0.08, loftY1+0.08, hd, hd+0.07)
	fb.weatheredTimber.AddBox(-hlw, hlw, loftY0, loftY1, hd+0.02, hd+0.05)
	fb.barnTrim.AddBeam([3]float64{-hlw, loftY0, hd + 0.06}, [3]float64{hlw, loftY1, hd + 0.06}, [3]float64{0, 0, 1}, 0.07, 0.04)
	fb.barnTrim.AddBeam([3]float64{hlw, loftY0, hd + 0.06}, [3]float64{-hlw, loftY1, hd + 0.06}, [3]float64{0, 0, 1}, 0.07, 0.04)

	// Projecting hay-hoist ridge beam with wrought-iron pulley & hook.
	hoistZ := hd + 1.05
	hoistY := ridgeY - 0.22
	fb.weatheredTimber.AddBox(-0.09, 0.09, hoistY-0.09, hoistY+0.09, hd-0.2, hoistZ)
	fb.wroughtIron.AddBox(-0.04, 0.04, hoistY-0.32, hoistY-0.08, hoistZ-0.18, hoistZ-0.06)
	fb.wroughtIron.AddFrustum(
		[3]float64{-0.05, hoistY - 0.26, hoistZ - 0.12},
		[3]float64{0.05, hoistY - 0.26, hoistZ - 0.12},
		0.11, 0.11, 10,
	)
	fb.goldenStraw.AddStrut([3]float64{0, hoistY - 0.26, hoistZ - 0.12}, [3]float64{0, loftY0 + 0.2, hoistZ - 0.12}, 0.018, 6)
	fb.wroughtIron.AddCylinderY(0, hoistZ-0.12, loftY0+0.05, loftY0+0.22, 0.035, 0.025, 6)

	// Side windows with white trim frames & cross muntins.
	winCount := max(2, int(math.Round(d/2.6)))
	winY0 := foundH + (eaveY-foundH)*0.36
	winY1 := winY0 + min((eaveY-foundH)*0.40, 0.92)
	for i := range winCount {
		wz := -hd + 1.3 + (d-2.6)*float64(i)/float64(max(1, winCount-1))
		for _, sx := range []float64{-1, 1} {
			wx0 := sx * hw
			wx1 := sx * (hw + 0.06)
			if wx0 > wx1 {
				wx0, wx1 = wx1, wx0
			}
			fb.barnTrim.AddBox(wx0, wx1, winY0-0.06, winY1+0.06, wz-0.42, wz+0.42)
			fb.weatheredTimber.AddBox(wx0-sx*0.01, wx1+sx*0.01, winY0, winY1, wz-0.34, wz+0.34)
			fb.barnTrim.AddBox(wx0-sx*0.02, wx1+sx*0.02, (winY0+winY1)*0.5-0.03, (winY0+winY1)*0.5+0.03, wz-0.36, wz+0.36)
			fb.barnTrim.AddBox(wx0-sx*0.02, wx1+sx*0.02, winY0, winY1, wz-0.03, wz+0.03)
		}
	}

	// Roof cupola vent centered on ridge.
	cupW := min(w*0.18, 1.1)
	cupH := min(h*0.13, 0.85)
	fb.barnTrim.AddBox(-cupW*0.5, cupW*0.5, ridgeY-0.05, ridgeY+cupH*0.65, -cupW*0.5, cupW*0.5)
	fb.weatheredTimber.AddBox(-cupW*0.36, cupW*0.36, ridgeY+0.12, ridgeY+cupH*0.55, -cupW*0.52, cupW*0.52)
	fb.weatheredTimber.AddBox(-cupW*0.52, cupW*0.52, ridgeY+0.12, ridgeY+cupH*0.55, -cupW*0.36, cupW*0.36)
	fb.roofShingle.AddCylinderY(0, 0, ridgeY+cupH*0.62, ridgeY+cupH*1.12, cupW*0.86, 0.02, 4)
	_ = rng
}

// ============================================================================
// Preset 2: windmill (tapered stone/timber Dutch windmill with 4 lattice sail blades)
// ============================================================================

func farmBuildWindmill(fb *farmBuilders, w, d, h float64, rng *farmRNG) {
	baseR := min(w, d) * 0.44
	midR := baseR * 0.82
	topR := baseR * 0.60
	stoneH := h * 0.24
	towerTop := h * 0.78
	capTop := h

	// Tapered cobblestone base plinth resting on Y=0.
	fb.cobblestone.AddCylinderY(0, 0, 0, stoneH, baseR*1.06, baseR*0.95, 12)
	// Stone belt ring.
	fb.cobblestone.AddCylinderY(0, 0, stoneH-0.08, stoneH+0.12, baseR*0.98, baseR*0.96, 12)

	// Tapered main windmill tower body (lower stone + upper timber siding).
	midY := h * 0.50
	fb.cobblestone.AddCylinderY(0, 0, stoneH, midY, baseR*0.94, midR, 12)
	fb.barnWood.AddCylinderY(0, 0, midY, towerTop, midR, topR, 12)

	// Timber reinforcement rings & cornice gallery beneath the cap.
	fb.weatheredTimber.AddCylinderY(0, 0, midY-0.08, midY+0.10, midR*1.04, midR*1.04, 12)
	fb.weatheredTimber.AddCylinderY(0, 0, towerTop-0.18, towerTop+0.04, topR*1.08, topR*1.10, 12)

	// Conical rotatable shingled cap with wooden finial.
	fb.roofShingle.AddCylinderY(0, 0, towerTop, capTop-0.25, topR*1.16, 0.14, 12)
	fb.weatheredTimber.AddCylinderY(0, 0, capTop-0.28, capTop, 0.16, 0.04, 8)

	// Rear (-Z) timber tailpole bracing frame for turning the cap.
	tailBase := [3]float64{0, 0.9, -baseR * 1.45}
	tailTop := [3]float64{0, towerTop + (capTop-towerTop)*0.32, -topR * 0.92}
	fb.weatheredTimber.AddStrut(tailBase, tailTop, 0.075, 6)
	fb.weatheredTimber.AddStrut([3]float64{-topR * 0.72, towerTop + 0.18, -topR * 0.52}, tailBase, 0.055, 6)
	fb.weatheredTimber.AddStrut([3]float64{topR * 0.72, towerTop + 0.18, -topR * 0.52}, tailBase, 0.055, 6)

	// Arched base doorway on +Z with stone voussoir surround and timber door.
	doorW := min(baseR*0.62, 1.15)
	doorH := min(stoneH*0.85, 1.95)
	dz := baseR * 0.95
	fb.cobblestone.AddBox(-doorW*0.66, doorW*0.66, 0, 0.18, dz-0.15, dz+0.42)
	fb.cobblestone.AddBox(-doorW*0.64, -doorW*0.46, 0.18, doorH*0.78, dz-0.24, dz+0.18)
	fb.cobblestone.AddBox(doorW*0.46, doorW*0.64, 0.18, doorH*0.78, dz-0.24, dz+0.18)
	// Arch stones over doorway.
	archSegs := 7
	archR := doorW * 0.55
	archCY := doorH * 0.78
	for i := range archSegs {
		a0 := math.Pi * float64(i) / float64(archSegs)
		a1 := math.Pi * float64(i+1) / float64(archSegs)
		p0 := [3]float64{math.Cos(a0) * archR, archCY + math.Sin(a0)*archR*0.75, dz + 0.06}
		p1 := [3]float64{math.Cos(a1) * archR, archCY + math.Sin(a1)*archR*0.75, dz + 0.06}
		fb.cobblestone.AddBeam(p0, p1, [3]float64{0, 0, 1}, 0.22, 0.34)
	}
	fb.weatheredTimber.AddBox(-doorW*0.46, doorW*0.46, 0.18, archCY+archR*0.60, dz-0.20, dz+0.06)
	fb.wroughtIron.AddBox(-doorW*0.44, -doorW*0.10, 0.65, 0.73, dz+0.06, dz+0.10)
	fb.wroughtIron.AddBox(-doorW*0.44, -doorW*0.10, archCY-0.20, archCY-0.12, dz+0.06, dz+0.10)

	// Small tower windows.
	for _, wy := range []float64{h * 0.42, h * 0.62} {
		t := (wy - stoneH) / (towerTop - stoneH)
		wr := baseR*0.94*(1-t) + topR*t
		for _, a := range []float64{0.35 * math.Pi, -0.35 * math.Pi, math.Pi} {
			wx := math.Sin(a) * wr
			wz := math.Cos(a) * wr
			fb.barnTrim.AddRotatedBoxY(wx, wz, 0.52, 0.16, wy-0.34, wy+0.34, a)
			fb.weatheredTimber.AddRotatedBoxY(wx, wz, 0.38, 0.18, wy-0.26, wy+0.26, a)
		}
	}

	// Windshaft projecting forward (+Z) from the cap + 4 lattice sail blades.
	hubY := towerTop + (capTop-towerTop)*0.36
	hubZ := topR*1.12 + 0.48
	fb.weatheredTimber.AddFrustum(
		[3]float64{0, hubY + 0.08, 0},
		[3]float64{0, hubY, hubZ + 0.18},
		0.22, 0.18, 8,
	)
	fb.wroughtIron.AddFrustum(
		[3]float64{0, hubY, hubZ - 0.10},
		[3]float64{0, hubY, hubZ + 0.24},
		0.23, 0.20, 8,
	)

	bladeLen := min(h*0.46, towerTop-0.85)
	if bladeLen < 1.8 {
		bladeLen = 1.8
	}
	baseAngle := 0.36 + rng.RangeF(-0.12, 0.12)
	bladeW := bladeLen * 0.22
	for bi := range 4 {
		ang := baseAngle + float64(bi)*math.Pi*0.5
		dir := [3]float64{math.Cos(ang), math.Sin(ang), 0}
		// Trailing perpendicular vector in XY plane.
		trail := [3]float64{-math.Sin(ang), math.Cos(ang), 0}
		// Slight aerodynamic twist along Z for the sail plane.
		sailDir := farmNormalize3(farmAdd3(farmScale3(trail, 0.94), [3]float64{0, 0, 0.34}))

		// Main timber stock/spar.
		sparStart := [3]float64{0, hubY, hubZ}
		sparEnd := farmAdd3(sparStart, farmScale3(dir, bladeLen))
		fb.weatheredTimber.AddBeam(sparStart, sparEnd, [3]float64{0, 0, 1}, 0.13, 0.13)

		// Outer longitudinal lattice rail along trailing edge.
		latStart := farmAdd3(sparStart, farmAdd3(farmScale3(dir, bladeLen*0.20), farmScale3(sailDir, bladeW)))
		latEnd := farmAdd3(sparStart, farmAdd3(farmScale3(dir, bladeLen*0.98), farmScale3(sailDir, bladeW)))
		fb.weatheredTimber.AddBeam(latStart, latEnd, [3]float64{0, 0, 1}, 0.055, 0.055)

		// Cross-bars (rungs) of the wooden lattice.
		rungs := 7
		for ri := range rungs {
			frac := 0.20 + 0.78*float64(ri)/float64(rungs-1)
			r0 := farmAdd3(sparStart, farmScale3(dir, bladeLen*frac))
			r1 := farmAdd3(r0, farmScale3(sailDir, bladeW))
			fb.weatheredTimber.AddBeam(r0, r1, [3]float64{0, 0, 1}, 0.045, 0.045)
		}

		// Cloth sail panel stretched across the wooden lattice.
		c0 := farmAdd3(sparStart, farmAdd3(farmScale3(dir, bladeLen*0.22), farmScale3(sailDir, bladeW*0.50)))
		c1 := farmAdd3(sparStart, farmAdd3(farmScale3(dir, bladeLen*0.96), farmScale3(sailDir, bladeW*0.50)))
		fb.sailCanvas.AddBeam(c0, c1, [3]float64{0, 0, 1}, bladeW*0.88, 0.024)
	}
}

// ============================================================================
// Preset 3: well (circular stone village well with shingled A-frame roof & bucket)
// ============================================================================

func farmBuildWell(fb *farmBuilders, w, d, h float64, rng *farmRNG) {
	wellR := min(w, d) * 0.39
	innerR := wellR * 0.72
	apronH := 0.09
	wallH := min(h*0.34, 0.95)
	eaveY := h * 0.70
	ridgeY := h

	// Circular cobblestone ground apron resting on Y=0.
	fb.cobblestone.AddCylinderY(0, 0, 0, apronH, wellR*1.20, wellR*1.16, 16)
	// Hollow circular stone well shaft wall.
	fb.cobblestone.AddRingY(0, 0, apronH, wallH, innerR, wellR, 16)
	// Coping stones ringing the top lip of the well.
	copingCount := 12
	for i := range copingCount {
		a := 2.0 * math.Pi * float64(i) / float64(copingCount)
		cx := math.Cos(a) * (innerR + wellR) * 0.5
		cz := math.Sin(a) * (innerR + wellR) * 0.5
		fb.cobblestone.AddRotatedBoxY(cx, cz, (wellR-innerR)*1.18, 2.0*math.Pi*wellR/float64(copingCount)*0.86, wallH, wallH+0.10, -a)
	}
	// Recessed dark interior well floor disk.
	fb.tilledSoil.AddCylinderY(0, 0, apronH, apronH+0.12, innerR+0.02, innerR+0.02, 12)

	// Two heavy timber support posts on -X and +X sides with diagonal knee braces.
	postX := (innerR + wellR) * 0.52
	for _, sx := range []float64{-1, 1} {
		px := sx * postX
		fb.weatheredTimber.AddBox(px-0.065, px+0.065, wallH, eaveY+0.06, -0.065, 0.065)
		// Knee braces to roof beam.
		fb.weatheredTimber.AddBeam(
			[3]float64{px, eaveY - 0.38, 0},
			[3]float64{px - sx*0.32, eaveY, 0},
			[3]float64{0, 0, 1}, 0.07, 0.07,
		)
	}
	// Cross tie beam at eave level.
	fb.weatheredTimber.AddBox(-postX-0.14, postX+0.14, eaveY-0.08, eaveY+0.04, -0.06, 0.06)

	// Wooden shingled A-frame gable roof (ridge running along X).
	roofSpanZ := wellR * 1.38
	roofSpanX := postX + 0.34
	// Triangular gable end panels at -X and +X.
	for _, sx := range []float64{-1, 1} {
		gx := sx * (postX + 0.04)
		pL := [3]float64{gx, eaveY, -roofSpanZ * 0.88}
		pR := [3]float64{gx, eaveY, roofSpanZ * 0.88}
		pT := [3]float64{gx, ridgeY - 0.06, 0}
		fb.weatheredTimber.AddBeam(pL, pT, [3]float64{1, 0, 0}, 0.09, 0.08)
		fb.weatheredTimber.AddBeam(pR, pT, [3]float64{1, 0, 0}, 0.09, 0.08)
		fb.weatheredTimber.AddBeam(pL, pR, [3]float64{1, 0, 0}, 0.09, 0.08)
	}
	// Two pitched shingled roof planes (front +Z and back -Z).
	slopeLen := math.Hypot(roofSpanZ, ridgeY-eaveY)
	for _, sz := range []float64{-1, 1} {
		pBot := [3]float64{0, eaveY - 0.06, sz * roofSpanZ}
		pTop := [3]float64{0, ridgeY, 0}
		fb.roofShingle.AddBeam(pBot, pTop, [3]float64{1, 0, 0}, 0.10, roofSpanX*2.0)
		// Subtle shingle courses along the roof slope.
		courses := 3
		for ci := 1; ci <= courses; ci++ {
			t := float64(ci) / float64(courses+1)
			cy := (eaveY-0.06)*(1-t) + ridgeY*t + 0.04
			cz := sz * roofSpanZ * (1 - t)
			fb.roofShingle.AddBox(-roofSpanX, roofSpanX, cy-0.025, cy+0.025, cz-0.04, cz+0.04)
		}
		_ = slopeLen
	}
	// Timber ridge cap beam.
	fb.weatheredTimber.AddBox(-roofSpanX-0.04, roofSpanX+0.04, ridgeY-0.02, ridgeY+0.09, -0.07, 0.07)

	// Rope windlass drum spanning between the posts + iron hand crank.
	windlassY := wallH + (eaveY-wallH)*0.56
	fb.weatheredTimber.AddFrustum(
		[3]float64{-postX, windlassY, 0},
		[3]float64{postX, windlassY, 0},
		0.075, 0.075, 10,
	)
	// Coiled rope wraps around windlass center.
	fb.goldenStraw.AddFrustum(
		[3]float64{-0.22, windlassY, 0},
		[3]float64{0.22, windlassY, 0},
		0.105, 0.105, 10,
	)
	// Iron axle & S-shaped hand crank on +X post.
	crankX := postX + 0.18
	fb.wroughtIron.AddStrut([3]float64{postX, windlassY, 0}, [3]float64{crankX, windlassY, 0}, 0.022, 6)
	fb.wroughtIron.AddStrut([3]float64{crankX, windlassY, 0}, [3]float64{crankX, windlassY - 0.20, 0.10}, 0.020, 6)
	fb.weatheredTimber.AddStrut([3]float64{crankX, windlassY - 0.20, 0.10}, [3]float64{crankX + 0.16, windlassY - 0.20, 0.10}, 0.024, 6)

	// Vertical rope and suspended oak stave bucket.
	bktTopY := wallH + 0.18 + rng.RangeF(-0.04, 0.06)
	bktH := 0.28
	bktBotY := bktTopY - bktH
	fb.goldenStraw.AddStrut([3]float64{0, windlassY, 0.08}, [3]float64{0, bktTopY + 0.14, 0}, 0.016, 6)
	fb.weatheredTimber.AddCylinderY(0, 0, bktBotY, bktTopY, 0.11, 0.145, 12)
	fb.wroughtIron.AddCylinderY(0, 0, bktBotY+0.04, bktBotY+0.07, 0.120, 0.124, 12)
	fb.wroughtIron.AddCylinderY(0, 0, bktTopY-0.06, bktTopY-0.03, 0.142, 0.146, 12)
	// Arched iron bucket bail handle.
	fb.wroughtIron.AddStrut([3]float64{-0.14, bktTopY - 0.02, 0}, [3]float64{0, bktTopY + 0.14, 0}, 0.012, 6)
	fb.wroughtIron.AddStrut([3]float64{0.14, bktTopY - 0.02, 0}, [3]float64{0, bktTopY + 0.14, 0}, 0.012, 6)
}

// ============================================================================
// Preset 4: scarecrow (crossed wooden post, straw-stuffed tunic, floppy hat, straw tufts)
// ============================================================================

func farmBuildScarecrow(fb *farmBuilders, w, d, h float64, rng *farmRNG) {
	// Grounded earthen mound anchoring the vertical wooden post.
	fb.tilledSoil.AddCylinderY(0, 0, 0, 0.14, 0.34, 0.18, 10)

	// Vertical spine post & horizontal cross-arm timber.
	shoulderY := h * 0.67
	headCY := h * 0.80
	armHalf := min(w*0.48, 0.88)
	fb.weatheredTimber.AddCylinderY(0, 0, 0.04, headCY, 0.052, 0.042, 8)
	fb.weatheredTimber.AddFrustum(
		[3]float64{-armHalf, shoulderY - 0.03, 0},
		[3]float64{armHalf, shoulderY + 0.03, 0},
		0.038, 0.036, 8,
	)

	// Straw-stuffed tattered tunic torso.
	torsoBot := h * 0.34
	torsoTop := shoulderY + 0.08
	fb.tunicCloth.AddTaperedBox(0, 0, torsoBot, torsoTop, 0.56, 0.34, 0.48, 0.28)
	// Draped tunic sleeves along the cross-arm.
	fb.tunicCloth.AddFrustum(
		[3]float64{-0.22, shoulderY, 0},
		[3]float64{-armHalf * 0.78, shoulderY - 0.02, 0},
		0.13, 0.095, 8,
	)
	fb.tunicCloth.AddFrustum(
		[3]float64{0.22, shoulderY, 0},
		[3]float64{armHalf * 0.78, shoulderY + 0.02, 0},
		0.13, 0.095, 8,
	)
	// Rope belt cinched at the waist.
	waistY := torsoBot + (torsoTop-torsoBot)*0.34
	fb.goldenStraw.AddCylinderY(0, 0, waistY-0.03, waistY+0.03, 0.27, 0.27, 10)

	// Golden straw tufts bursting from sleeves, hem, and collar.
	for _, side := range []float64{-1, 1} {
		cx := side * armHalf * 0.80
		cy := shoulderY + side*0.02
		for i := range 6 {
			a := 2.0 * math.Pi * float64(i) / 6.0
			p0 := [3]float64{cx, cy, 0}
			p1 := [3]float64{cx + side*rng.RangeF(0.16, 0.26), cy + math.Sin(a)*0.11 - 0.05, math.Cos(a) * 0.10}
			fb.goldenStraw.AddFrustum(p0, p1, 0.026, 0.008, 5)
		}
	}
	for i := range 10 {
		a := 2.0 * math.Pi * float64(i) / 10.0
		p0 := [3]float64{math.Cos(a) * 0.22, torsoBot + 0.02, math.Sin(a) * 0.14}
		p1 := [3]float64{math.Cos(a) * 0.30, torsoBot - rng.RangeF(0.14, 0.24), math.Sin(a) * 0.20}
		fb.goldenStraw.AddFrustum(p0, p1, 0.024, 0.008, 5)
	}
	// Straw collar ruff.
	fb.goldenStraw.AddCylinderY(0, 0, torsoTop-0.02, torsoTop+0.07, 0.20, 0.16, 10)

	// Burlap/canvas stuffed head with iron button eyes.
	headR := min(h*0.095, 0.21)
	fb.sailCanvas.AddEllipsoid(0, headCY, 0, headR, headR*1.08, headR*0.95, 8, 10)
	fb.wroughtIron.AddEllipsoid(-headR*0.34, headCY+headR*0.14, headR*0.88, 0.028, 0.028, 0.020, 5, 6)
	fb.wroughtIron.AddEllipsoid(headR*0.34, headCY+headR*0.14, headR*0.88, 0.028, 0.028, 0.020, 5, 6)

	// Floppy wide-brimmed pointed hat perched at a slight jaunty tilt.
	hatY := headCY + headR*0.72
	brimR := headR * 2.15
	fb.tunicCloth.AddCylinderY(0, 0, hatY-0.02, hatY+0.035, brimR, brimR*0.92, 12)
	// Hat band in golden straw.
	fb.goldenStraw.AddCylinderY(0, 0, hatY+0.035, hatY+0.085, headR*1.04, headR*0.98, 10)
	// Pointed crown leaning slightly.
	fb.tunicCloth.AddFrustum(
		[3]float64{0, hatY + 0.07, 0},
		[3]float64{0.08, min(h, hatY+headR*2.2), -0.05},
		headR*0.98, 0.03, 10,
	)
	_ = d
}

// ============================================================================
// Preset 5: haystack (conical thatched haystack + stacked hay bales + pitchfork)
// ============================================================================

func farmBuildHaystack(fb *farmBuilders, w, d, h float64, rng *farmRNG) {
	// Conical/cylindrical thatched haystack mound on -X side.
	stackR := min(w*0.32, d*0.42)
	stackCX := -w * 0.16
	stackCZ := -d * 0.06
	skirtH := h * 0.42
	coneTop := h * 0.92

	// Flared lower straw base, rounded shoulder, and conical thatched peak.
	fb.goldenStraw.AddCylinderY(stackCX, stackCZ, 0, skirtH, stackR*0.94, stackR*1.05, 14)
	fb.goldenStraw.AddCylinderY(stackCX, stackCZ, skirtH, skirtH+(coneTop-skirtH)*0.45, stackR*1.05, stackR*0.66, 14)
	fb.goldenStraw.AddCylinderY(stackCX, stackCZ, skirtH+(coneTop-skirtH)*0.45, coneTop, stackR*0.66, 0.08, 14)
	// Wooden center finial pole poking out the apex.
	fb.weatheredTimber.AddCylinderY(stackCX, stackCZ, coneTop-0.18, h, 0.055, 0.035, 8)
	// Scattered straw ring at the base.
	fb.goldenStraw.AddCylinderY(stackCX, stackCZ, 0, 0.07, stackR*1.16, stackR*1.04, 14)

	// Stacked rectangular golden hay bales on +X side resting on timber skids.
	baleL := min(w*0.32, 0.96)
	baleW := min(d*0.24, 0.56)
	baleH := min(h*0.19, 0.44)
	baleCX := w * 0.28
	baleCZ := d * 0.12

	// Ground timber pallet skids.
	fb.weatheredTimber.AddBox(baleCX-baleL*0.52, baleCX+baleL*0.52, 0, 0.06, baleCZ-baleW*0.75, baleCZ-baleW*0.60)
	fb.weatheredTimber.AddBox(baleCX-baleL*0.52, baleCX+baleL*0.52, 0, 0.06, baleCZ+baleW*0.60, baleCZ+baleW*0.75)

	// Bottom tier: 2 bales side by side.
	farmAddHayBale(fb, baleCX, 0.06, baleCZ-baleW*0.54, baleL, baleW, baleH, rng.RangeF(-0.06, 0.06))
	farmAddHayBale(fb, baleCX+0.03, 0.06, baleCZ+baleW*0.54, baleL, baleW, baleH, rng.RangeF(-0.06, 0.06))
	// Upper tier: 1 bale stacked crosswise.
	farmAddHayBale(fb, baleCX-0.02, 0.06+baleH, baleCZ, baleL*0.96, baleW, baleH, rng.RangeF(-0.14, 0.14))

	// Wooden pitchfork leaning diagonally against the haystack.
	pfBase := [3]float64{stackCX + stackR*0.68, 0.02, stackCZ + stackR*0.95}
	pfTip := [3]float64{stackCX + stackR*0.22, min(h*0.78, 1.75), stackCZ + stackR*0.38}
	farmAddPitchfork(fb, pfBase, pfTip)
}

// ============================================================================
// Preset 6: farm-cart (heavy two-wheeled wooden hay wain with slatted rails & load)
// ============================================================================

func farmBuildFarmCart(fb *farmBuilders, w, d, h float64, crop string, rng *farmRNG) {
	wheelR := min(h*0.44, 0.62)
	tireW := 0.09
	bedW := max(0.85, w-tireW*2.6-0.18)
	bedLen := d * 0.62
	bedZ0 := -d * 0.46
	bedZ1 := bedZ0 + bedLen
	bedY := wheelR * 1.06
	railH := min(h-bedY, 0.64)
	if railH < 0.34 {
		railH = 0.34
	}
	axleZ := bedZ0 + bedLen*0.46

	// Two spoked iron-rimmed wooden wheels resting flush on Y=0.
	wheelX := bedW*0.5 + tireW*0.85
	farmAddSpokedWheel(fb, -wheelX, wheelR, axleZ, wheelR, tireW, 8)
	farmAddSpokedWheel(fb, wheelX, wheelR, axleZ, wheelR, tireW, 8)

	// Heavy timber axle beam & undercarriage frame.
	fb.weatheredTimber.AddBox(-wheelX-0.08, wheelX+0.08, wheelR-0.07, wheelR+0.07, axleZ-0.07, axleZ+0.07)
	fb.weatheredTimber.AddBox(-bedW*0.42, -bedW*0.34, wheelR+0.05, bedY, bedZ0+0.12, bedZ1)
	fb.weatheredTimber.AddBox(bedW*0.34, bedW*0.42, wheelR+0.05, bedY, bedZ0+0.12, bedZ1)

	// Plank flatbed floor deck.
	planks := 6
	pW := bedW / float64(planks)
	for i := range planks {
		x0 := -bedW*0.5 + float64(i)*pW + 0.008
		x1 := -bedW*0.5 + float64(i+1)*pW - 0.008
		fb.weatheredTimber.AddBox(x0, x1, bedY, bedY+0.06, bedZ0, bedZ1)
	}

	// Slatted side rails (left & right), front headboard, and rear tailgate.
	bedTop := bedY + 0.06
	stakeCount := 4
	for _, side := range []float64{-1, 1} {
		sx := side * (bedW * 0.48)
		for si := range stakeCount {
			sz := bedZ0 + 0.10 + (bedLen-0.20)*float64(si)/float64(stakeCount-1)
			fb.weatheredTimber.AddBeam(
				[3]float64{sx, bedTop, sz},
				[3]float64{sx + side*0.10, bedTop + railH, sz},
				[3]float64{0, 0, 1}, 0.055, 0.055,
			)
		}
		for _, frac := range []float64{0.28, 0.62, 0.94} {
			ry := bedTop + railH*frac
			rx := sx + side*0.10*frac
			fb.weatheredTimber.AddBox(rx-0.025, rx+0.025, ry-0.04, ry+0.04, bedZ0, bedZ1)
		}
	}
	// Front headboard & rear tailgate slats.
	for _, endZ := range []float64{bedZ0 + 0.03, bedZ1 - 0.03} {
		for _, frac := range []float64{0.26, 0.60, 0.92} {
			ry := bedTop + railH*frac
			fb.weatheredTimber.AddBox(-bedW*0.48, bedW*0.48, ry-0.04, ry+0.04, endZ-0.025, endZ+0.025)
		}
	}
	// Wrought-iron corner brackets.
	for _, sx := range []float64{-bedW * 0.5, bedW * 0.5} {
		for _, sz := range []float64{bedZ0, bedZ1} {
			fb.wroughtIron.AddBox(sx-0.04, sx+0.04, bedY, bedTop+0.12, sz-0.04, sz+0.04)
		}
	}

	// Forward pulling shafts extending toward +Z + resting prop leg touching Y=0.
	shaftEndZ := d * 0.50
	for _, side := range []float64{-1, 1} {
		sx := side * (bedW * 0.34)
		fb.weatheredTimber.AddBeam(
			[3]float64{sx, bedY - 0.02, bedZ1 - 0.10},
			[3]float64{sx * 0.88, bedY - 0.08, shaftEndZ},
			[3]float64{0, 1, 0}, 0.065, 0.075,
		)
	}
	// Front whiffletree crossbar and ground kickstand prop so cart rests level on Y=0.
	fb.weatheredTimber.AddBox(-bedW*0.34, bedW*0.34, bedY-0.09, bedY-0.02, bedZ1+0.18, bedZ1+0.25)
	fb.weatheredTimber.AddCylinderY(0, bedZ1+0.21, 0, bedY-0.04, 0.038, 0.034, 6)

	// Cargo load inside the cart bed based on -crop.
	midZ := 0.5 * (bedZ0 + bedZ1)
	switch crop {
	case FarmCropPumpkin:
		// Straw bedding + pile of ribbed orange pumpkins.
		fb.goldenStraw.AddBox(-bedW*0.44, bedW*0.44, bedTop, bedTop+0.16, bedZ0+0.08, bedZ1-0.08)
		pCoords := [][3]float64{
			{-bedW * 0.22, midZ - bedLen*0.24, 0.21},
			{bedW * 0.20, midZ - bedLen*0.20, 0.23},
			{0.0, midZ + 0.02, 0.24},
			{-bedW * 0.22, midZ + bedLen*0.24, 0.19},
			{bedW * 0.22, midZ + bedLen*0.22, 0.20},
		}
		for _, pc := range pCoords {
			farmAddPumpkin(fb, pc[0], bedTop+0.15, pc[1], pc[2], rng.RangeF(0, 2*math.Pi))
		}
		farmAddPumpkin(fb, 0.02, bedTop+0.42, midZ-0.06, 0.19, rng.RangeF(0, 2*math.Pi))
	case FarmCropCabbage:
		// Straw liner + rows of leafy cabbages.
		fb.goldenStraw.AddBox(-bedW*0.44, bedW*0.44, bedTop, bedTop+0.12, bedZ0+0.08, bedZ1-0.08)
		for row := range 3 {
			rz := bedZ0 + 0.28 + (bedLen-0.56)*float64(row)/2.0
			for col := range 3 {
				rx := -bedW*0.28 + bedW*0.28*float64(col)
				farmAddCabbage(fb, rx, bedTop+0.11, rz, 0.16, rng.RangeF(0, 2*math.Pi))
			}
		}
	default:
		// Golden hay mound & stacked bales.
		fb.goldenStraw.AddTaperedBox(0, midZ, bedTop, bedTop+railH*0.85, bedW*0.92, bedLen*0.90, bedW*0.72, bedLen*0.76)
		farmAddHayBale(fb, 0, bedTop+railH*0.82, midZ-0.18, bedW*0.66, bedLen*0.36, 0.30, rng.RangeF(-0.08, 0.08))
		farmAddHayBale(fb, 0.04, bedTop+railH*0.82, midZ+0.26, bedW*0.60, bedLen*0.34, 0.28, rng.RangeF(-0.08, 0.08))
	}
}

// ============================================================================
// Preset 7: crop-plot (raised furrowed soil garden bed with wooden rail border & crops)
// ============================================================================

func farmBuildCropPlot(fb *farmBuilders, w, d, h float64, crop string, rng *farmRNG) {
	hw, hd := w*0.5, d*0.5
	bedH := min(h*0.24, 0.24)
	postH := min(h*0.62, 0.65)

	// Wooden timber raised-bed border frame resting on Y=0.
	railT := 0.09
	fb.weatheredTimber.AddBox(-hw, hw, 0, bedH, -hd, -hd+railT)
	fb.weatheredTimber.AddBox(-hw, hw, 0, bedH, hd-railT, hd)
	fb.weatheredTimber.AddBox(-hw, -hw+railT, 0, bedH, -hd+railT, hd-railT)
	fb.weatheredTimber.AddBox(hw-railT, hw, 0, bedH, -hd+railT, hd-railT)

	// Corner wooden posts and low side rail along back edge.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (hw - 0.06)
			pz := sz * (hd - 0.06)
			fb.weatheredTimber.AddBox(px-0.055, px+0.055, 0, postH, pz-0.055, pz+0.055)
		}
	}
	fb.weatheredTimber.AddBox(-hw+0.04, hw-0.04, postH*0.74, postH*0.86, -hd+0.03, -hd+0.09)

	// Dark tilled soil bed fill.
	soilTop := bedH * 0.82
	fb.tilledSoil.AddBox(-hw+railT, hw-railT, 0, soilTop, -hd+railT, hd-railT)

	// Parallel raised soil furrows running along X.
	furrows := max(3, int(math.Round(d/0.55)))
	innerW := w - railT*2 - 0.12
	innerD := d - railT*2 - 0.16
	rowStep := innerD / float64(furrows)
	ridgeH := 0.11
	cropBaseY := soilTop + ridgeH

	for ri := range furrows {
		rz := -innerD*0.5 + rowStep*(float64(ri)+0.5)
		fb.tilledSoil.AddTaperedBox(0, rz, soilTop, cropBaseY, innerW, rowStep*0.76, innerW-0.08, rowStep*0.42)

		switch crop {
		case FarmCropPumpkin:
			cols := max(2, int(math.Round(innerW/0.78)))
			for ci := range cols {
				rx := -innerW*0.42 + (innerW*0.84)*float64(ci)/float64(max(1, cols-1)) + rng.RangeF(-0.06, 0.06)
				pr := rng.RangeF(0.16, 0.22)
				farmAddPumpkin(fb, rx, cropBaseY-0.02, rz+rng.RangeF(-0.04, 0.04), pr, rng.RangeF(0, 2*math.Pi))
				// Broad pumpkin vine leaves beside each fruit.
				fb.cropFoliage.AddEllipsoid(rx+0.18, cropBaseY+0.04, rz+0.12, 0.14, 0.04, 0.12, 4, 6)
				fb.cropFoliage.AddEllipsoid(rx-0.16, cropBaseY+0.04, rz-0.10, 0.13, 0.04, 0.11, 4, 6)
			}
		case FarmCropCabbage:
			cols := max(3, int(math.Round(innerW/0.52)))
			for ci := range cols {
				rx := -innerW*0.44 + (innerW*0.88)*float64(ci)/float64(max(1, cols-1))
				cr := rng.RangeF(0.14, 0.18)
				farmAddCabbage(fb, rx, cropBaseY-0.02, rz+rng.RangeF(-0.03, 0.03), cr, rng.RangeF(0, 2*math.Pi))
			}
		default: // wheat
			stalkH := max(0.45, h-cropBaseY)
			cols := max(4, int(math.Round(innerW/0.36)))
			for ci := range cols {
				rx := -innerW*0.46 + (innerW*0.92)*float64(ci)/float64(max(1, cols-1)) + rng.RangeF(-0.04, 0.04)
				farmAddWheatClump(fb, rx, cropBaseY-0.02, rz+rng.RangeF(-0.04, 0.04), stalkH, rng)
			}
		}
	}
}

// ============================================================================
// Preset 8: farmstead (complete miniature countryside farm diorama)
// ============================================================================

func farmBuildFarmstead(fb *farmBuilders, w, d, h float64, crop string, rng *farmRNG) {
	hw, hd := w*0.5, d*0.5
	groundH := 0.16

	// Grounded countryside yard slab: meadow grass rim + tilled dirt farmyard center.
	fb.cropFoliage.AddBox(-hw, hw, 0, groundH, -hd, hd)
	fb.tilledSoil.AddBox(-hw*0.86, hw*0.86, groundH*0.5, groundH+0.03, -hd*0.84, hd*0.84)
	yardY := groundH + 0.03

	// Helper to build a sub-preset and merge translated into fb.
	placeSub := func(ox, oy, oz float64, build func(sub *farmBuilders)) {
		var sub farmBuilders
		build(&sub)
		merge := func(dst, src *farmMeshBuilder) {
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
		merge(&fb.barnWood, &sub.barnWood)
		merge(&fb.barnTrim, &sub.barnTrim)
		merge(&fb.weatheredTimber, &sub.weatheredTimber)
		merge(&fb.roofShingle, &sub.roofShingle)
		merge(&fb.cobblestone, &sub.cobblestone)
		merge(&fb.goldenStraw, &sub.goldenStraw)
		merge(&fb.tilledSoil, &sub.tilledSoil)
		merge(&fb.cropFoliage, &sub.cropFoliage)
		merge(&fb.pumpkinOrange, &sub.pumpkinOrange)
		merge(&fb.wroughtIron, &sub.wroughtIron)
		merge(&fb.sailCanvas, &sub.sailCanvas)
		merge(&fb.tunicCloth, &sub.tunicCloth)
	}

	// 1. Classic gambrel-roof barn anchored in the back-left quadrant.
	barnW := min(4.8, w*0.38)
	barnD := min(5.4, d*0.50)
	barnH := min(5.2, h-yardY)
	placeSub(-hw*0.42, yardY, -hd*0.34, func(sub *farmBuilders) {
		farmBuildBarn(sub, barnW, barnD, barnH, rng)
	})

	// 2. Circular stone village well in the central-right courtyard.
	placeSub(hw*0.16, yardY, -hd*0.18, func(sub *farmBuilders) {
		farmBuildWell(sub, 1.65, 1.65, 2.45, rng)
	})

	// 3. Haystack with leaning pitchfork beside the barn.
	placeSub(hw*0.54, yardY, -hd*0.46, func(sub *farmBuilders) {
		farmBuildHaystack(sub, 2.45, 2.15, 2.05, rng)
	})

	// 4. Two-wheeled farm cart parked in the front-left yard.
	placeSub(-hw*0.44, yardY, hd*0.38, func(sub *farmBuilders) {
		farmBuildFarmCart(sub, 1.75, 2.8, 1.35, crop, rng)
	})

	// 5. Raised furrowed crop plot in the front-right garden area.
	placeSub(hw*0.38, yardY, hd*0.38, func(sub *farmBuilders) {
		farmBuildCropPlot(sub, min(3.2, w*0.28), min(2.3, d*0.24), 1.0, crop, rng)
	})

	// 6. Scarecrow standing guard beside the crop plot.
	placeSub(hw*0.02, yardY, hd*0.46, func(sub *farmBuilders) {
		farmBuildScarecrow(sub, 1.45, 0.75, 2.05, rng)
	})

	// 7. Perimeter wooden split-rail fence framing back, left, and right edges with front entry opening.
	fenceH := 0.92
	fx := hw - 0.35
	fz := hd - 0.35
	// Back fence segments.
	backSegs := 5
	for i := range backSegs {
		x0 := -fx + (2.0*fx)*float64(i)/float64(backSegs)
		x1 := -fx + (2.0*fx)*float64(i+1)/float64(backSegs)
		farmAddSplitRailFenceSegment(fb, [3]float64{x0, groundH, -fz}, [3]float64{x1, groundH, -fz}, fenceH)
	}
	// Left & right side fence segments.
	sideSegs := 4
	for i := range sideSegs {
		z0 := -fz + (2.0*fz)*float64(i)/float64(sideSegs)
		z1 := -fz + (2.0*fz)*float64(i+1)/float64(sideSegs)
		farmAddSplitRailFenceSegment(fb, [3]float64{-fx, groundH, z0}, [3]float64{-fx, groundH, z1}, fenceH)
		farmAddSplitRailFenceSegment(fb, [3]float64{fx, groundH, z0}, [3]float64{fx, groundH, z1}, fenceH)
	}
	// Front fence wings leaving an open central gate.
	farmAddSplitRailFenceSegment(fb, [3]float64{-fx, groundH, fz}, [3]float64{-fx * 0.34, groundH, fz}, fenceH)
	farmAddSplitRailFenceSegment(fb, [3]float64{fx * 0.34, groundH, fz}, [3]float64{fx, groundH, fz}, fenceH)
}
