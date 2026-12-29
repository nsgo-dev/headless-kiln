package scenetemple

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural fantasy library, observatory, and study prop presets for BuildLibrary.
const (
	LibraryTypeGrandBookcase    = "grand-bookcase"
	LibraryTypeOrrery           = "orrery"
	LibraryTypeTelescope        = "telescope"
	LibraryTypeScholarDesk      = "scholar-desk"
	LibraryTypeLectern          = "lectern"
	LibraryTypeGlobeStand       = "globe-stand"
	LibraryTypeScrollRack       = "scroll-rack"
	LibraryTypeObservatoryStudy = "observatory-study"
)

// Supported visual styles for procedural fantasy library and observatory assets.
const (
	LibraryStyleMahogany   = "mahogany"
	LibraryStyleArcane     = "arcane"
	LibraryStyleRoyalIvory = "royal-ivory"
	LibraryStyleGothic     = "gothic"
)

// Defaults for procedural fantasy library and observatory generation.
const (
	DefaultLibraryType  = LibraryTypeGrandBookcase
	DefaultLibraryStyle = LibraryStyleMahogany
	DefaultLibrarySeed  = int64(1)
)

// LibraryTypes returns all 8 supported library and observatory presets in canonical order.
func LibraryTypes() []string {
	return []string{
		LibraryTypeGrandBookcase,
		LibraryTypeOrrery,
		LibraryTypeTelescope,
		LibraryTypeScholarDesk,
		LibraryTypeLectern,
		LibraryTypeGlobeStand,
		LibraryTypeScrollRack,
		LibraryTypeObservatoryStudy,
	}
}

// LibraryStyles returns all 4 supported library styles in canonical order.
func LibraryStyles() []string {
	return []string{
		LibraryStyleMahogany,
		LibraryStyleArcane,
		LibraryStyleRoyalIvory,
		LibraryStyleGothic,
	}
}

// LibrarySpec configures procedural fantasy library, observatory, orrery, and study
// prop generation. Generated assets rest flush on y = 0 with deterministic geometry,
// UVs, outward unit normals, tangents, and distinct PBR materials.
type LibrarySpec struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// LibraryStats summarizes a generated procedural fantasy library or observatory asset.
type LibraryStats struct {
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
	HasEmissive bool           `json:"hasEmissive"`
}

type libDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func libDefaultDims(preset string) (libDefaults, bool) {
	switch preset {
	case LibraryTypeGrandBookcase:
		return libDefaults{Width: 3.20, Depth: 0.72, Height: 3.80}, true
	case LibraryTypeOrrery:
		return libDefaults{Width: 1.65, Depth: 1.65, Height: 2.05}, true
	case LibraryTypeTelescope:
		return libDefaults{Width: 1.35, Depth: 2.15, Height: 2.10}, true
	case LibraryTypeScholarDesk:
		return libDefaults{Width: 1.95, Depth: 1.05, Height: 1.25}, true
	case LibraryTypeLectern:
		return libDefaults{Width: 0.92, Depth: 0.72, Height: 1.42}, true
	case LibraryTypeGlobeStand:
		return libDefaults{Width: 0.96, Depth: 0.96, Height: 1.38}, true
	case LibraryTypeScrollRack:
		return libDefaults{Width: 1.50, Depth: 0.52, Height: 1.95}, true
	case LibraryTypeObservatoryStudy:
		return libDefaults{Width: 7.40, Depth: 6.40, Height: 4.10}, true
	default:
		return libDefaults{}, false
	}
}

type libStylePalette struct {
	hardwood       math3d.Vec4
	darkWood       math3d.Vec4
	brass          math3d.Vec4
	marble         math3d.Vec4
	crimsonLeather math3d.Vec4
	emeraldLeather math3d.Vec4
	navyLeather    math3d.Vec4
	parchment      math3d.Vec4
	opticalGlass   math3d.Vec4
	sunBase        math3d.Vec4
	sunEmit        math3d.Vec3
	arcaneBase     math3d.Vec4
	arcaneEmit     math3d.Vec3
	planetPaint    math3d.Vec4
	skyZenith      string
	skyHorizon     string
	skyGround      string
	ambientHex     string
	fogHex         string
	keyHex         string
	rimHex         string
	pointHex       string
	ambInt         float32
	iblInt         float32
	keyInt         float32
	rimInt         float32
	pointInt       float32
	fogDensity     float32
	exposure       float32
}

func libResolveStyle(style string) (string, libStylePalette, error) {
	s := strings.ToLower(strings.TrimSpace(style))
	if s == "" {
		s = DefaultLibraryStyle
	}
	switch s {
	case LibraryStyleMahogany:
		return s, libStylePalette{
			hardwood:       math3d.Vec4{X: 0.28, Y: 0.11, Z: 0.07, W: 1.0},
			darkWood:       math3d.Vec4{X: 0.15, Y: 0.06, Z: 0.04, W: 1.0},
			brass:          math3d.Vec4{X: 0.82, Y: 0.63, Z: 0.24, W: 1.0},
			marble:         math3d.Vec4{X: 0.86, Y: 0.83, Z: 0.77, W: 1.0},
			crimsonLeather: math3d.Vec4{X: 0.48, Y: 0.09, Z: 0.09, W: 1.0},
			emeraldLeather: math3d.Vec4{X: 0.09, Y: 0.30, Z: 0.18, W: 1.0},
			navyLeather:    math3d.Vec4{X: 0.10, Y: 0.17, Z: 0.34, W: 1.0},
			parchment:      math3d.Vec4{X: 0.88, Y: 0.80, Z: 0.64, W: 1.0},
			opticalGlass:   math3d.Vec4{X: 0.56, Y: 0.78, Z: 0.86, W: 1.0},
			sunBase:        math3d.Vec4{X: 1.00, Y: 0.86, Z: 0.48, W: 1.0},
			sunEmit:        math3d.Vec3{X: 3.10, Y: 2.15, Z: 0.65},
			arcaneBase:     math3d.Vec4{X: 0.98, Y: 0.84, Z: 0.52, W: 1.0},
			arcaneEmit:     math3d.Vec3{X: 2.20, Y: 1.45, Z: 0.48},
			planetPaint:    math3d.Vec4{X: 0.72, Y: 0.44, Z: 0.26, W: 1.0},
			skyZenith:      "#121626",
			skyHorizon:     "#2b211a",
			skyGround:      "#15100d",
			ambientHex:     "#705844",
			fogHex:         "#221a15",
			keyHex:         "#ffd699",
			rimHex:         "#8ea8d8",
			pointHex:       "#ffae4c",
			ambInt:         0.34,
			iblInt:         0.38,
			keyInt:         1.95,
			rimInt:         0.62,
			pointInt:       2.85,
			fogDensity:     0.015,
			exposure:       1.05,
		}, nil
	case LibraryStyleArcane:
		return s, libStylePalette{
			hardwood:       math3d.Vec4{X: 0.19, Y: 0.14, Z: 0.24, W: 1.0},
			darkWood:       math3d.Vec4{X: 0.10, Y: 0.08, Z: 0.15, W: 1.0},
			brass:          math3d.Vec4{X: 0.90, Y: 0.74, Z: 0.34, W: 1.0},
			marble:         math3d.Vec4{X: 0.30, Y: 0.32, Z: 0.42, W: 1.0},
			crimsonLeather: math3d.Vec4{X: 0.54, Y: 0.12, Z: 0.32, W: 1.0},
			emeraldLeather: math3d.Vec4{X: 0.08, Y: 0.38, Z: 0.34, W: 1.0},
			navyLeather:    math3d.Vec4{X: 0.14, Y: 0.20, Z: 0.48, W: 1.0},
			parchment:      math3d.Vec4{X: 0.84, Y: 0.82, Z: 0.76, W: 1.0},
			opticalGlass:   math3d.Vec4{X: 0.44, Y: 0.84, Z: 0.96, W: 1.0},
			sunBase:        math3d.Vec4{X: 1.00, Y: 0.90, Z: 0.56, W: 1.0},
			sunEmit:        math3d.Vec3{X: 3.40, Y: 2.45, Z: 0.82},
			arcaneBase:     math3d.Vec4{X: 0.52, Y: 0.86, Z: 1.00, W: 1.0},
			arcaneEmit:     math3d.Vec3{X: 0.85, Y: 2.35, Z: 3.45},
			planetPaint:    math3d.Vec4{X: 0.44, Y: 0.52, Z: 0.86, W: 1.0},
			skyZenith:      "#080a1c",
			skyHorizon:     "#1b1636",
			skyGround:      "#0d0b1a",
			ambientHex:     "#4f5b8c",
			fogHex:         "#17142e",
			keyHex:         "#b8d6ff",
			rimHex:         "#9d76ff",
			pointHex:       "#5ce0ff",
			ambInt:         0.32,
			iblInt:         0.36,
			keyInt:         1.75,
			rimInt:         0.85,
			pointInt:       3.20,
			fogDensity:     0.018,
			exposure:       1.08,
		}, nil
	case LibraryStyleRoyalIvory:
		return s, libStylePalette{
			hardwood:       math3d.Vec4{X: 0.78, Y: 0.72, Z: 0.62, W: 1.0},
			darkWood:       math3d.Vec4{X: 0.52, Y: 0.44, Z: 0.34, W: 1.0},
			brass:          math3d.Vec4{X: 0.92, Y: 0.78, Z: 0.42, W: 1.0},
			marble:         math3d.Vec4{X: 0.95, Y: 0.93, Z: 0.89, W: 1.0},
			crimsonLeather: math3d.Vec4{X: 0.64, Y: 0.14, Z: 0.18, W: 1.0},
			emeraldLeather: math3d.Vec4{X: 0.14, Y: 0.42, Z: 0.32, W: 1.0},
			navyLeather:    math3d.Vec4{X: 0.16, Y: 0.28, Z: 0.54, W: 1.0},
			parchment:      math3d.Vec4{X: 0.95, Y: 0.90, Z: 0.78, W: 1.0},
			opticalGlass:   math3d.Vec4{X: 0.72, Y: 0.88, Z: 0.94, W: 1.0},
			sunBase:        math3d.Vec4{X: 1.00, Y: 0.92, Z: 0.64, W: 1.0},
			sunEmit:        math3d.Vec3{X: 2.80, Y: 2.15, Z: 0.90},
			arcaneBase:     math3d.Vec4{X: 0.92, Y: 0.96, Z: 0.72, W: 1.0},
			arcaneEmit:     math3d.Vec3{X: 1.95, Y: 1.85, Z: 0.95},
			planetPaint:    math3d.Vec4{X: 0.34, Y: 0.58, Z: 0.74, W: 1.0},
			skyZenith:      "#354a6b",
			skyHorizon:     "#d8ccb8",
			skyGround:      "#7d7366",
			ambientHex:     "#d8d0c4",
			fogHex:         "#d2c8ba",
			keyHex:         "#fff2dc",
			rimHex:         "#c6daf5",
			pointHex:       "#ffd58a",
			ambInt:         0.48,
			iblInt:         0.52,
			keyInt:         2.20,
			rimInt:         0.68,
			pointInt:       1.85,
			fogDensity:     0.010,
			exposure:       1.02,
		}, nil
	case LibraryStyleGothic:
		return s, libStylePalette{
			hardwood:       math3d.Vec4{X: 0.12, Y: 0.10, Z: 0.11, W: 1.0},
			darkWood:       math3d.Vec4{X: 0.07, Y: 0.06, Z: 0.07, W: 1.0},
			brass:          math3d.Vec4{X: 0.66, Y: 0.64, Z: 0.58, W: 1.0},
			marble:         math3d.Vec4{X: 0.22, Y: 0.23, Z: 0.26, W: 1.0},
			crimsonLeather: math3d.Vec4{X: 0.38, Y: 0.06, Z: 0.08, W: 1.0},
			emeraldLeather: math3d.Vec4{X: 0.07, Y: 0.22, Z: 0.14, W: 1.0},
			navyLeather:    math3d.Vec4{X: 0.08, Y: 0.11, Z: 0.22, W: 1.0},
			parchment:      math3d.Vec4{X: 0.76, Y: 0.69, Z: 0.56, W: 1.0},
			opticalGlass:   math3d.Vec4{X: 0.42, Y: 0.58, Z: 0.62, W: 1.0},
			sunBase:        math3d.Vec4{X: 1.00, Y: 0.72, Z: 0.38, W: 1.0},
			sunEmit:        math3d.Vec3{X: 3.15, Y: 1.55, Z: 0.42},
			arcaneBase:     math3d.Vec4{X: 0.46, Y: 0.96, Z: 0.62, W: 1.0},
			arcaneEmit:     math3d.Vec3{X: 0.55, Y: 2.65, Z: 1.15},
			planetPaint:    math3d.Vec4{X: 0.54, Y: 0.30, Z: 0.28, W: 1.0},
			skyZenith:      "#06070d",
			skyHorizon:     "#181a24",
			skyGround:      "#0a0a0f",
			ambientHex:     "#3c4252",
			fogHex:         "#12141c",
			keyHex:         "#c4cfe0",
			rimHex:         "#6c86a8",
			pointHex:       "#ff9242",
			ambInt:         0.26,
			iblInt:         0.28,
			keyInt:         1.45,
			rimInt:         0.64,
			pointInt:       3.25,
			fogDensity:     0.020,
			exposure:       1.08,
		}, nil
	default:
		return "", libStylePalette{}, fmt.Errorf("scene: unsupported library style %q (want one of: %s)", style, strings.Join(LibraryStyles(), ", "))
	}
}

type libResolvedSpec struct {
	preset  string
	style   string
	palette libStylePalette
	width   float64
	depth   float64
	height  float64
	defDims libDefaults
	seed    int64
}

func libResolveSpec(spec LibrarySpec) (libResolvedSpec, error) {
	preset := strings.ToLower(strings.TrimSpace(spec.Type))
	if preset == "" {
		preset = DefaultLibraryType
	}
	defs, ok := libDefaultDims(preset)
	if !ok {
		return libResolvedSpec{}, fmt.Errorf("scene: unsupported library type %q (want one of: %s)", spec.Type, strings.Join(LibraryTypes(), ", "))
	}

	style, pal, err := libResolveStyle(spec.Style)
	if err != nil {
		return libResolvedSpec{}, err
	}

	w := spec.Width
	if w == 0 {
		w = defs.Width
	}
	if !libIsPosFinite(w) {
		return libResolvedSpec{}, fmt.Errorf("scene: library width must be positive, got %v", spec.Width)
	}
	d := spec.Depth
	if d == 0 {
		d = defs.Depth
	}
	if !libIsPosFinite(d) {
		return libResolvedSpec{}, fmt.Errorf("scene: library depth must be positive, got %v", spec.Depth)
	}
	h := spec.Height
	if h == 0 {
		h = defs.Height
	}
	if !libIsPosFinite(h) {
		return libResolvedSpec{}, fmt.Errorf("scene: library height must be positive, got %v", spec.Height)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultLibrarySeed
	}

	return libResolvedSpec{
		preset:  preset,
		style:   style,
		palette: pal,
		width:   w,
		depth:   d,
		height:  h,
		defDims: defs,
		seed:    seed,
	}, nil
}

func libIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// libRNG is a deterministic xorshift64* PRNG for library asset generation.
type libRNG struct {
	state uint64
}

func libNewRNG(seed int64) *libRNG {
	s := uint64(seed) ^ 0x4c49425241525931
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &libRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *libRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *libRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *libRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

func (r *libRNG) IntN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// libMeshBuilder accumulates geometry for one PBR material slot.
type libMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type libBuilderSet struct {
	hardwood       libMeshBuilder
	darkWood       libMeshBuilder
	brass          libMeshBuilder
	marble         libMeshBuilder
	crimsonLeather libMeshBuilder
	emeraldLeather libMeshBuilder
	navyLeather    libMeshBuilder
	parchment      libMeshBuilder
	opticalGlass   libMeshBuilder
	sunGlow        libMeshBuilder
	arcaneGlow     libMeshBuilder
	planetPaint    libMeshBuilder
}

func libAllBuilders(bs *libBuilderSet) []*libMeshBuilder {
	return []*libMeshBuilder{
		&bs.hardwood,
		&bs.darkWood,
		&bs.brass,
		&bs.marble,
		&bs.crimsonLeather,
		&bs.emeraldLeather,
		&bs.navyLeather,
		&bs.parchment,
		&bs.opticalGlass,
		&bs.sunGlow,
		&bs.arcaneGlow,
		&bs.planetPaint,
	}
}

func libVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func libVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func libVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func libVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func libVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func libVecNorm(a [3]float64) [3]float64 {
	l := libVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func libRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func libClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func libToVec3(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func libPerpBasis(dir [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := libVecNorm(libVecCross(up, dir))
	v := libVecNorm(libVecCross(dir, u))
	return u, v
}

func (b *libMeshBuilder) AddTri(a, c, d [3]float64, uvA, uvC, uvD [2]float64) {
	cr := libVecCross(libVecSub(c, a), libVecSub(d, a))
	if libVecLen(cr) < 1e-12 {
		return
	}
	nv := libToVec3(libVecNorm(cr))
	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos, libToVec3(a), libToVec3(c), libToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: float32(uvA[0]), Y: float32(uvA[1])},
		math3d.Vec2{X: float32(uvC[0]), Y: float32(uvC[1])},
		math3d.Vec2{X: float32(uvD[0]), Y: float32(uvD[1])},
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *libMeshBuilder) AddQuad(a, c, d, e [3]float64, uScale, vScale float64) {
	uvA := [2]float64{0, 0}
	uvC := [2]float64{uScale, 0}
	uvD := [2]float64{uScale, vScale}
	uvE := [2]float64{0, vScale}
	b.AddTri(a, c, d, uvA, uvC, uvD)
	b.AddTri(a, d, e, uvA, uvD, uvE)
}

func (b *libMeshBuilder) AddBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	corners := [8][3]float64{
		{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {-hx, hy, -hz},
		{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz},
	}
	for i := range corners {
		corners[i] = libVecAdd(libRotEuler(corners[i], rx, ry, rz), center)
	}
	b.AddQuad(corners[4], corners[5], corners[6], corners[7], size[0], size[1])
	b.AddQuad(corners[1], corners[0], corners[3], corners[2], size[0], size[1])
	b.AddQuad(corners[5], corners[1], corners[2], corners[6], size[2], size[1])
	b.AddQuad(corners[0], corners[4], corners[7], corners[3], size[2], size[1])
	b.AddQuad(corners[7], corners[6], corners[2], corners[3], size[0], size[2])
	b.AddQuad(corners[0], corners[1], corners[5], corners[4], size[0], size[2])
}

func (b *libMeshBuilder) AddCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := libVecSub(p1, p0)
	length := libVecLen(axis)
	if length < 1e-6 {
		return
	}
	dir := libVecScale(axis, 1.0/length)
	u, v := libPerpBasis(dir)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := libVecAdd(libVecScale(u, ca), libVecScale(v, sa))
		ring0[i] = libVecAdd(p0, libVecScale(radial, r0))
		ring1[i] = libVecAdd(p1, libVecScale(radial, r1))
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		b.AddTri(ring0[i], ring0[j], ring1[j], [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length})
		b.AddTri(ring0[i], ring1[j], ring1[i], [2]float64{u0, 0}, [2]float64{u1, length}, [2]float64{u0, length})
	}
	if cap0 && r0 > 1e-6 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.AddTri(p0, ring0[j], ring0[i], [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		}
	}
	if cap1 && r1 > 1e-6 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.AddTri(p1, ring1[i], ring1[j], [2]float64{0.5, 0.5}, [2]float64{0, 1}, [2]float64{1, 1})
		}
	}
}

func (b *libMeshBuilder) AddPrismRing(cx, cz, y0, y1, r0, r1 float64, sides int, rotY float64, cap0, cap1 bool) {
	if sides < 3 {
		sides = 3
	}
	ring0 := make([][3]float64, sides)
	ring1 := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		ang := rotY + 2.0*math.Pi*float64(i)/float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ring0[i] = [3]float64{cx + r0*ca, y0, cz + r0*sa}
		ring1[i] = [3]float64{cx + r1*ca, y1, cz + r1*sa}
	}
	h := math.Abs(y1 - y0)
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		b.AddQuad(ring0[i], ring1[i], ring1[j], ring0[j], 1.0/float64(sides), h)
	}
	if cap0 && r0 > 1e-6 {
		center0 := [3]float64{cx, y0, cz}
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			b.AddTri(center0, ring0[i], ring0[j], [2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
		}
	}
	if cap1 && r1 > 1e-6 {
		center1 := [3]float64{cx, y1, cz}
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			b.AddTri(center1, ring1[j], ring1[i], [2]float64{0.5, 0.5}, [2]float64{1, 1}, [2]float64{0, 1})
		}
	}
}

func (b *libMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, latSegs, lonSegs int) {
	if latSegs < 4 {
		latSegs = 4
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	grid := make([][][3]float64, latSegs+1)
	for lat := 0; lat <= latSegs; lat++ {
		phi := math.Pi * float64(lat) / float64(latSegs)
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[lat] = make([][3]float64, lonSegs)
		for lon := 0; lon < lonSegs; lon++ {
			theta := 2.0 * math.Pi * float64(lon) / float64(lonSegs)
			st, ct := math.Sin(theta), math.Cos(theta)
			grid[lat][lon] = [3]float64{
				center[0] + rx*sp*ct,
				center[1] + ry*cp,
				center[2] + rz*sp*st,
			}
		}
	}
	for lat := 0; lat < latSegs; lat++ {
		v0 := float64(lat) / float64(latSegs)
		v1 := float64(lat+1) / float64(latSegs)
		for lon := 0; lon < lonSegs; lon++ {
			nlon := (lon + 1) % lonSegs
			u0 := float64(lon) / float64(lonSegs)
			u1 := float64(lon+1) / float64(lonSegs)
			a := grid[lat][lon]
			c := grid[lat+1][lon]
			d := grid[lat+1][nlon]
			e := grid[lat][nlon]
			if lat > 0 {
				b.AddTri(a, e, d, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1})
			}
			if lat < latSegs-1 {
				b.AddTri(a, d, c, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
}

func (b *libMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majSegs, minSegs int, rx, ry, rz float64) {
	if majSegs < 8 {
		majSegs = 8
	}
	if minSegs < 4 {
		minSegs = 4
	}
	grid := make([][][3]float64, majSegs)
	for i := 0; i < majSegs; i++ {
		u := 2.0 * math.Pi * float64(i) / float64(majSegs)
		cu, su := math.Cos(u), math.Sin(u)
		grid[i] = make([][3]float64, minSegs)
		for j := 0; j < minSegs; j++ {
			v := 2.0 * math.Pi * float64(j) / float64(minSegs)
			cv, sv := math.Cos(v), math.Sin(v)
			rr := majorR + minorR*cv
			local := [3]float64{rr * cu, minorR * sv, rr * su}
			grid[i][j] = libVecAdd(libRotEuler(local, rx, ry, rz), center)
		}
	}
	for i := 0; i < majSegs; i++ {
		ni := (i + 1) % majSegs
		u0 := float64(i) / float64(majSegs)
		u1 := float64(i+1) / float64(majSegs)
		for j := 0; j < minSegs; j++ {
			nj := (j + 1) % minSegs
			v0 := float64(j) / float64(minSegs)
			v1 := float64(j+1) / float64(minSegs)
			a := grid[i][j]
			c := grid[i][nj]
			d := grid[ni][nj]
			e := grid[ni][j]
			b.AddTri(a, c, d, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1})
			b.AddTri(a, d, e, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}
}

func (b *libMeshBuilder) AddFlatRing(center [3]float64, innerR, outerR, thickness float64, segs int, rx, ry, rz float64) {
	if segs < 8 {
		segs = 8
	}
	ht := thickness * 0.5
	inBot := make([][3]float64, segs)
	inTop := make([][3]float64, segs)
	outBot := make([][3]float64, segs)
	outTop := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		inBot[i] = libVecAdd(libRotEuler([3]float64{innerR * ca, -ht, innerR * sa}, rx, ry, rz), center)
		inTop[i] = libVecAdd(libRotEuler([3]float64{innerR * ca, ht, innerR * sa}, rx, ry, rz), center)
		outBot[i] = libVecAdd(libRotEuler([3]float64{outerR * ca, -ht, outerR * sa}, rx, ry, rz), center)
		outTop[i] = libVecAdd(libRotEuler([3]float64{outerR * ca, ht, outerR * sa}, rx, ry, rz), center)
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		// Outer rim
		b.AddQuad(outBot[i], outTop[i], outTop[j], outBot[j], 1.0/float64(segs), thickness)
		// Inner rim
		b.AddQuad(inBot[j], inTop[j], inTop[i], inBot[i], 1.0/float64(segs), thickness)
		// Top face (+Y)
		b.AddQuad(inTop[i], inTop[j], outTop[j], outTop[i], 1.0/float64(segs), outerR-innerR)
		// Bottom face (-Y)
		b.AddQuad(outBot[i], outBot[j], inBot[j], inBot[i], 1.0/float64(segs), outerR-innerR)
	}
}

func (b *libMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)

		nx := float64(b.Nrm[i].X) * invX
		ny := float64(b.Nrm[i].Y) * invY
		nz := float64(b.Nrm[i].Z) * invZ
		nl := math.Sqrt(nx*nx + ny*ny + nz*nz)
		if nl > 1e-9 {
			b.Nrm[i] = math3d.Vec3{X: float32(nx / nl), Y: float32(ny / nl), Z: float32(nz / nl)}
		}
	}
}

func libSetBoundsY(bs *libBuilderSet) (float64, float64) {
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, b := range libAllBuilders(bs) {
		for _, p := range b.Pos {
			py := float64(p.Y)
			if py < minY {
				minY = py
			}
			if py > maxY {
				maxY = py
			}
		}
	}
	return minY, maxY
}

func libAppendBuilder(dst, src *libMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.Pos) == 0 {
		return
	}
	base := uint32(len(dst.Pos))
	for i := range src.Pos {
		p := [3]float64{
			float64(src.Pos[i].X) * scale,
			float64(src.Pos[i].Y) * scale,
			float64(src.Pos[i].Z) * scale,
		}
		p = libVecAdd(libRotEuler(p, rx, ry, rz), offset)
		n := [3]float64{float64(src.Nrm[i].X), float64(src.Nrm[i].Y), float64(src.Nrm[i].Z)}
		n = libVecNorm(libRotEuler(n, rx, ry, rz))
		dst.Pos = append(dst.Pos, libToVec3(p))
		dst.Nrm = append(dst.Nrm, libToVec3(n))
		dst.Uv = append(dst.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		dst.Idx = append(dst.Idx, base+idx)
	}
}

func libAppendSet(dst, src *libBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := libAllBuilders(dst)
	srcAll := libAllBuilders(src)
	for i := range dstAll {
		libAppendBuilder(dstAll[i], srcAll[i], offset, rx, ry, rz, scale)
	}
}

func libBookLeather(bs *libBuilderSet, pick int) *libMeshBuilder {
	switch pick % 3 {
	case 0:
		return &bs.crimsonLeather
	case 1:
		return &bs.emeraldLeather
	default:
		return &bs.navyLeather
	}
}

// libAddBook adds a single leather-bound book with parchment page edges and brass spine bands.
func libAddBook(bs *libBuilderSet, center [3]float64, thick, height, depth float64, rx, ry, rz float64, colorIdx int) {
	cover := libBookLeather(bs, colorIdx)
	cover.AddBox(center, [3]float64{thick, height, depth}, rx, ry, rz)
	// Slightly recessed parchment page block peeking from top/back/front edge
	pageOff := libRotEuler([3]float64{0, 0, -depth * 0.04}, rx, ry, rz)
	bs.parchment.AddBox(libVecAdd(center, pageOff), [3]float64{thick * 0.72, height * 0.94, depth * 0.96}, rx, ry, rz)
	// Two gilded brass spine bands on the +Z spine face
	for _, by := range []float64{-height * 0.26, height * 0.26} {
		bandOff := libRotEuler([3]float64{0, by, depth*0.5 + 0.002}, rx, ry, rz)
		bs.brass.AddBox(libVecAdd(center, bandOff), [3]float64{thick * 0.96, 0.014, 0.006}, rx, ry, rz)
	}
}

// libAddScroll adds a rolled parchment scroll with a crimson wax seal/ribbon band.
func libAddScroll(bs *libBuilderSet, p0, p1 [3]float64, radius float64) {
	bs.parchment.AddCylinderBetween(p0, p1, radius, radius, 10, true, true)
	mid := libVecScale(libVecAdd(p0, p1), 0.5)
	dir := libVecNorm(libVecSub(p1, p0))
	bandHalf := libVecScale(dir, 0.016)
	bs.crimsonLeather.AddCylinderBetween(libVecSub(mid, bandHalf), libVecAdd(mid, bandHalf), radius*1.12, radius*1.12, 10, true, true)
	// Tiny brass scroll end-knobs
	knob := libVecScale(dir, 0.012)
	bs.brass.AddCylinderBetween(libVecSub(p0, knob), p0, radius*0.42, radius*0.42, 8, true, false)
	bs.brass.AddCylinderBetween(p1, libVecAdd(p1, knob), radius*0.42, radius*0.42, 8, false, true)
}

// libAddPhial adds a glowing crystal phial with brass cap resting at baseCenter.
func libAddPhial(bs *libBuilderSet, baseCenter [3]float64, radius, height float64) {
	y0 := baseCenter[1]
	cx, cz := baseCenter[0], baseCenter[2]
	bodyH := height * 0.68
	neckH := height * 0.20
	// Inner glowing arcane elixir
	bs.arcaneGlow.AddPrismRing(cx, cz, y0+0.01, y0+bodyH*0.82, radius*0.72, radius*0.66, 8, 0, true, true)
	// Outer glass phial
	bs.opticalGlass.AddPrismRing(cx, cz, y0, y0+bodyH, radius, radius*0.86, 10, 0, true, true)
	bs.opticalGlass.AddPrismRing(cx, cz, y0+bodyH, y0+bodyH+neckH, radius*0.50, radius*0.44, 10, 0, false, true)
	// Brass stopper & collar
	bs.brass.AddPrismRing(cx, cz, y0+bodyH+neckH*0.65, y0+height, radius*0.56, radius*0.46, 10, 0, true, true)
}

// Preset 1: grand-bookcase
func libBuildGrandBookcase(bs *libBuilderSet, w, d, h float64, rng *libRNG) {
	plinthH := 0.22
	corniceH := 0.28
	bodyH := h - plinthH - corniceH
	backThick := 0.05
	sideThick := 0.09
	divThick := 0.07
	shelfThick := 0.045

	// 1. Molded plinth base
	bs.darkWood.AddBox([3]float64{0, plinthH * 0.45, 0.02}, [3]float64{w + 0.08, plinthH * 0.90, d + 0.06}, 0, 0, 0)
	bs.hardwood.AddBox([3]float64{0, plinthH - 0.02, 0.01}, [3]float64{w + 0.04, 0.05, d + 0.03}, 0, 0, 0)

	// 2. Back wall & outer side gables
	bs.darkWood.AddBox([3]float64{0, plinthH + bodyH*0.5, -d*0.5 + backThick*0.5}, [3]float64{w - 0.04, bodyH, backThick}, 0, 0, 0)
	for _, sx := range []float64{-1, 1} {
		px := sx * (w*0.5 - sideThick*0.5)
		bs.hardwood.AddBox([3]float64{px, plinthH + bodyH*0.5, 0}, [3]float64{sideThick, bodyH, d}, 0, 0, 0)
		// Decorative fluted front pilaster & brass capital
		bs.darkWood.AddBox([3]float64{px, plinthH + bodyH*0.5, d*0.5 + 0.015}, [3]float64{sideThick * 0.85, bodyH - 0.08, 0.035}, 0, 0, 0)
		bs.brass.AddBox([3]float64{px, plinthH + bodyH - 0.06, d*0.5 + 0.025}, [3]float64{sideThick * 1.15, 0.06, 0.05}, 0, 0, 0)
	}

	// 3. Three vertical bays with internal dividers and arched transoms
	bays := 3
	innerW := w - 2*sideThick
	bayW := (innerW - float64(bays-1)*divThick) / float64(bays)
	for i := 1; i < bays; i++ {
		dx := -innerW*0.5 + float64(i)*bayW + (float64(i)-0.5)*divThick
		bs.hardwood.AddBox([3]float64{dx, plinthH + bodyH*0.5, 0}, [3]float64{divThick, bodyH, d - 0.03}, 0, 0, 0)
		bs.brass.AddBox([3]float64{dx, plinthH + bodyH - 0.06, d*0.5 + 0.01}, [3]float64{divThick * 1.2, 0.055, 0.04}, 0, 0, 0)
	}

	// Arched top transoms for each bay
	archTopY := plinthH + bodyH - 0.04
	archRadius := bayW * 0.44
	archCenterY := archTopY - archRadius*0.72
	for b := 0; b < bays; b++ {
		bayCX := -innerW*0.5 + (float64(b)+0.5)*bayW + float64(b)*divThick
		archSegs := 8
		for s := 0; s < archSegs; s++ {
			a0 := math.Pi * float64(s) / float64(archSegs)
			a1 := math.Pi * float64(s+1) / float64(archSegs)
			p0 := [3]float64{bayCX + archRadius*math.Cos(a0), archCenterY + archRadius*0.62*math.Sin(a0), d*0.5 - 0.02}
			p1 := [3]float64{bayCX + archRadius*math.Cos(a1), archCenterY + archRadius*0.62*math.Sin(a1), d*0.5 - 0.02}
			bs.hardwood.AddCylinderBetween(p0, p1, 0.034, 0.034, 8, true, true)
		}
		// Brass keystone at arch apex
		bs.brass.AddBox([3]float64{bayCX, archCenterY + archRadius*0.62 + 0.02, d*0.5 - 0.01}, [3]float64{0.07, 0.10, 0.05}, 0, 0, 0)
	}

	// 4. Shelves & packed leather-bound volumes
	shelves := 5
	shelfSpan := bodyH - 0.36
	shelfStep := shelfSpan / float64(shelves)
	for b := 0; b < bays; b++ {
		bayCX := -innerW*0.5 + (float64(b)+0.5)*bayW + float64(b)*divThick
		bayLeft := bayCX - bayW*0.5 + 0.025
		bayRight := bayCX + bayW*0.5 - 0.025
		for sh := 0; sh < shelves; sh++ {
			sy := plinthH + float64(sh)*shelfStep
			if sh > 0 {
				bs.hardwood.AddBox([3]float64{bayCX, sy, 0.01}, [3]float64{bayW, shelfThick, d - backThick - 0.04}, 0, 0, 0)
			}
			bookBaseY := sy + shelfThick*0.5
			if sh == 0 {
				bookBaseY = plinthH
			}
			maxBookH := shelfStep - shelfThick - 0.06
			curX := bayLeft
			for curX < bayRight-0.06 {
				// Occasional horizontal stack or glowing phial gap
				roll := rng.Unit()
				if roll < 0.09 && bayRight-curX > 0.24 {
					// Horizontal stacked volumes
					stackW := rng.RangeF(0.16, 0.22)
					stackD := rng.RangeF(0.24, 0.30)
					curY := bookBaseY
					for k := 0; k < 3; k++ {
						bt := rng.RangeF(0.036, 0.048)
						libAddBook(bs, [3]float64{curX + stackW*0.5, curY + bt*0.5, 0.04}, bt, stackW, stackD, 0, rng.RangeF(-0.08, 0.08), math.Pi*0.5, rng.IntN(3))
						curY += bt
					}
					if rng.Unit() < 0.45 {
						libAddPhial(bs, [3]float64{curX + stackW*0.5, curY, 0.08}, 0.028, 0.11)
					}
					curX += stackW + 0.03
					continue
				}
				if roll < 0.14 && bayRight-curX > 0.12 {
					curX += rng.RangeF(0.05, 0.09)
					continue
				}
				thick := rng.RangeF(0.032, 0.062)
				if curX+thick > bayRight {
					break
				}
				bh := rng.RangeF(maxBookH*0.64, maxBookH*0.95)
				bd := rng.RangeF(d*0.44, d*0.62)
				tiltZ := 0.0
				if rng.Unit() < 0.10 && curX+thick+0.04 < bayRight {
					tiltZ = rng.RangeF(-0.14, 0.14)
				}
				bz := d*0.5 - bd*0.5 - rng.RangeF(0.04, 0.10)
				libAddBook(bs, [3]float64{curX + thick*0.5, bookBaseY + bh*0.5, bz}, thick, bh, bd, 0, 0, tiltZ, rng.IntN(3))
				curX += thick + 0.005
			}
		}
	}

	// 5. Stepped crown cornice & brass finials
	corniceBaseY := plinthH + bodyH
	bs.hardwood.AddBox([3]float64{0, corniceBaseY + corniceH*0.25, 0.04}, [3]float64{w + 0.14, corniceH * 0.45, d + 0.12}, 0, 0, 0)
	bs.darkWood.AddBox([3]float64{0, corniceBaseY + corniceH*0.68, 0.07}, [3]float64{w + 0.24, corniceH * 0.44, d + 0.18}, 0, 0, 0)
	bs.brass.AddBox([3]float64{0, corniceBaseY + corniceH*0.46, d*0.5 + 0.09}, [3]float64{w + 0.16, 0.026, 0.03}, 0, 0, 0)
	for _, sx := range []float64{-1, 1} {
		fx := sx * (w*0.5 + 0.04)
		fz := d*0.5 + 0.06
		bs.brass.AddPrismRing(fx, fz, corniceBaseY+corniceH*0.90, corniceBaseY+corniceH+0.11, 0.042, 0.016, 10, 0, true, true)
		bs.brass.AddSphere([3]float64{fx, corniceBaseY + corniceH + 0.13, fz}, 0.036, 0.036, 0.036, 8, 12)
	}

	// 6. Rolling brass library ladder on upper rail
	railY := corniceBaseY - 0.14
	railZ := d*0.5 + 0.12
	bs.brass.AddCylinderBetween([3]float64{-w*0.5 - 0.06, railY, railZ}, [3]float64{w*0.5 + 0.06, railY, railZ}, 0.018, 0.018, 10, true, true)
	for _, bx := range []float64{-w * 0.44, -w * 0.15, w * 0.15, w * 0.44} {
		bs.brass.AddCylinderBetween([3]float64{bx, railY, d * 0.5}, [3]float64{bx, railY, railZ}, 0.012, 0.012, 8, true, true)
	}

	ladderX := rng.RangeF(-w*0.24, w*0.24)
	ladderW := 0.44
	ladderFootZ := d*0.5 + 0.68
	for _, side := range []float64{-1, 1} {
		sx := ladderX + side*ladderW*0.5
		bot := [3]float64{sx, 0.04, ladderFootZ}
		top := [3]float64{sx, railY + 0.02, railZ}
		bs.darkWood.AddCylinderBetween(bot, top, 0.022, 0.020, 8, true, true)
		// Top brass hook collar
		bs.brass.AddTorus([3]float64{sx, railY, railZ}, 0.034, 0.010, 12, 6, 0, math.Pi*0.5, 0)
		// Bottom brass caster wheel resting on y = 0
		bs.brass.AddCylinderBetween([3]float64{sx - 0.016, 0.035, ladderFootZ}, [3]float64{sx + 0.016, 0.035, ladderFootZ}, 0.035, 0.035, 10, true, true)
	}
	rungs := 10
	for r := 1; r <= rungs; r++ {
		t := float64(r) / float64(rungs+1)
		ry := 0.04 + t*(railY-0.08)
		rz := ladderFootZ + t*(railZ-ladderFootZ)
		bs.hardwood.AddBox([3]float64{ladderX, ry, rz}, [3]float64{ladderW - 0.02, 0.022, 0.055}, 0, 0, 0)
	}
}

// Preset 2: orrery
func libBuildOrrery(bs *libBuilderSet, w, d, h float64, rng *libRNG) {
	baseR := min(w, d) * 0.28
	plinthH := h * 0.12
	colH := h * 0.36
	gearY := plinthH + colH

	// 1. Stepped octagonal marble plinth & fluted pedestal
	bs.marble.AddPrismRing(0, 0, 0, plinthH*0.55, baseR*1.12, baseR*1.04, 8, math.Pi/8, true, true)
	bs.marble.AddPrismRing(0, 0, plinthH*0.55, plinthH, baseR*0.92, baseR*0.80, 8, math.Pi/8, true, true)
	bs.brass.AddPrismRing(0, 0, plinthH, plinthH+0.045, baseR*0.76, baseR*0.70, 16, 0, true, true)

	// Fluted marble column with brass ribs
	colR := baseR * 0.44
	bs.marble.AddPrismRing(0, 0, plinthH+0.045, gearY-0.08, colR*1.04, colR*0.92, 16, 0, true, true)
	flutes := 8
	for f := 0; f < flutes; f++ {
		ang := 2.0 * math.Pi * float64(f) / float64(flutes)
		fx, fz := colR*0.98*math.Cos(ang), colR*0.98*math.Sin(ang)
		bs.brass.AddCylinderBetween([3]float64{fx, plinthH + 0.06, fz}, [3]float64{fx, gearY - 0.10, fz}, 0.012, 0.011, 6, true, true)
	}
	// Capital collar
	bs.hardwood.AddPrismRing(0, 0, gearY-0.08, gearY, colR*1.05, colR*1.38, 16, 0, true, true)

	// 2. Clockwork brass gear drum & engraved ecliptic table
	drumH := 0.14
	drumR := baseR * 0.72
	bs.brass.AddPrismRing(0, 0, gearY, gearY+drumH, drumR, drumR, 24, 0, true, true)
	bs.darkWood.AddPrismRing(0, 0, gearY+drumH, gearY+drumH+0.025, drumR*0.90, drumR*0.90, 24, 0, true, true)
	// Visible brass cogwheel teeth around gear housing
	teeth := 18
	for t := 0; t < teeth; t++ {
		ang := 2.0 * math.Pi * float64(t) / float64(teeth)
		tx := (drumR + 0.022) * math.Cos(ang)
		tz := (drumR + 0.022) * math.Sin(ang)
		bs.brass.AddBox([3]float64{tx, gearY + drumH*0.5, tz}, [3]float64{0.045, 0.05, 0.026}, 0, -ang, 0)
	}

	// 3. Central glowing golden sun orb & armillary sphere rings
	centerY := gearY + drumH + h*0.26
	maxOrbitR := min(w, d) * 0.44
	sunR := maxOrbitR * 0.17
	// Vertical brass spindle from gear box to sun
	bs.brass.AddCylinderBetween([3]float64{0, gearY + drumH, 0}, [3]float64{0, centerY - sunR*0.8, 0}, 0.026, 0.018, 12, true, true)
	bs.sunGlow.AddSphere([3]float64{0, centerY, 0}, sunR, sunR, sunR, 12, 18)
	// Decorative brass equatorial crown ring around sun
	bs.brass.AddTorus([3]float64{0, centerY, 0}, sunR*1.32, 0.011, 20, 8, 0.25, 0, 0.18)

	// Concentric brass armillary rings
	bs.brass.AddFlatRing([3]float64{0, centerY, 0}, maxOrbitR*0.92, maxOrbitR, 0.022, 32, 0, 0, 0)
	bs.brass.AddTorus([3]float64{0, centerY, 0}, maxOrbitR*0.96, 0.016, 32, 8, math.Pi*0.5, 0.28, 0)
	bs.brass.AddTorus([3]float64{0, centerY, 0}, maxOrbitR*0.86, 0.014, 28, 8, 0.41, -0.35, 0.16)
	bs.brass.AddTorus([3]float64{0, centerY, 0}, maxOrbitR*0.72, 0.012, 24, 8, -0.52, 0.62, 0.22)
	// Four curved meridian support struts from drum to outer ecliptic ring
	for s := 0; s < 4; s++ {
		ang := math.Pi*0.25 + float64(s)*math.Pi*0.5
		p0 := [3]float64{drumR * 0.85 * math.Cos(ang), gearY + drumH, drumR * 0.85 * math.Sin(ang)}
		p1 := [3]float64{maxOrbitR * 0.96 * math.Cos(ang), centerY, maxOrbitR * 0.96 * math.Sin(ang)}
		bs.brass.AddCylinderBetween(p0, p1, 0.014, 0.012, 8, true, true)
	}
	// Top finial spike on meridian arch
	bs.brass.AddPrismRing(0, 0, centerY+maxOrbitR*0.96, centerY+maxOrbitR*0.96+0.13, 0.028, 0.005, 8, 0, true, true)

	// 4. Orbiting painted planets on stepped brass arms
	type planetDef struct {
		orbitFrac float64
		radius    float64
		armYOff   float64
		matPick   int
		ringed    bool
	}
	planets := []planetDef{
		{orbitFrac: 0.34, radius: 0.036, armYOff: -0.10, matPick: 0, ringed: false},
		{orbitFrac: 0.49, radius: 0.052, armYOff: -0.06, matPick: 1, ringed: false},
		{orbitFrac: 0.64, radius: 0.048, armYOff: -0.02, matPick: 2, ringed: false},
		{orbitFrac: 0.78, radius: 0.072, armYOff: 0.03, matPick: 3, ringed: true},
		{orbitFrac: 0.89, radius: 0.044, armYOff: 0.07, matPick: 4, ringed: false},
	}
	basePhase := rng.RangeF(0, 2*math.Pi)
	for i, pl := range planets {
		ang := basePhase + float64(i)*1.38 + rng.RangeF(-0.18, 0.18)
		r := maxOrbitR * pl.orbitFrac
		armY := gearY + drumH + 0.05 + float64(i)*0.034
		stemTopY := centerY + pl.armYOff
		px, pz := r*math.Cos(ang), r*math.Sin(ang)
		// Horizontal brass arm from central spindle + vertical stem to planet
		bs.brass.AddCylinderBetween([3]float64{0, armY, 0}, [3]float64{px, armY, pz}, 0.010, 0.009, 8, true, true)
		bs.brass.AddCylinderBetween([3]float64{px, armY, pz}, [3]float64{px, stemTopY - pl.radius*0.8, pz}, 0.008, 0.007, 8, true, true)

		var pBuilder *libMeshBuilder
		switch pl.matPick {
		case 0:
			pBuilder = &bs.marble
		case 1:
			pBuilder = &bs.navyLeather
		case 2:
			pBuilder = &bs.crimsonLeather
		case 3:
			pBuilder = &bs.planetPaint
		default:
			pBuilder = &bs.emeraldLeather
		}
		pBuilder.AddSphere([3]float64{px, stemTopY, pz}, pl.radius, pl.radius, pl.radius, 10, 14)
		if pl.ringed {
			bs.parchment.AddFlatRing([3]float64{px, stemTopY, pz}, pl.radius*1.32, pl.radius*1.92, 0.008, 20, 0.34, ang, 0.14)
		}
		// Tiny moon on the third planet
		if i == 2 {
			mx := px + pl.radius*1.85*math.Cos(ang+1.2)
			mz := pz + pl.radius*1.85*math.Sin(ang+1.2)
			bs.brass.AddCylinderBetween([3]float64{px, stemTopY, pz}, [3]float64{mx, stemTopY + 0.02, mz}, 0.004, 0.004, 6, true, true)
			bs.marble.AddSphere([3]float64{mx, stemTopY + 0.02, mz}, 0.018, 0.018, 0.018, 6, 10)
		}
	}
}

// Preset 3: telescope
func libBuildTelescope(bs *libBuilderSet, w, d, h float64, rng *libRNG) {
	mountY := h * 0.62
	footR := min(w, d) * 0.44
	hubR := 0.095

	// 1. Splayed 3-leg mahogany tripod with brass ferrules and spreader tray
	for i := 0; i < 3; i++ {
		ang := math.Pi*0.16 + float64(i)*2.0*math.Pi/3.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		topPt := [3]float64{hubR * 0.85 * ca, mountY - 0.06, hubR * 0.85 * sa}
		footPt := [3]float64{footR * ca, 0.08, footR * sa}
		tipPt := [3]float64{footR * 1.02 * ca, 0.0, footR * 1.02 * sa}
		// Twin parallel hardwood leg rails
		perp := [3]float64{-sa * 0.024, 0, ca * 0.024}
		bs.hardwood.AddCylinderBetween(libVecAdd(topPt, perp), libVecAdd(footPt, libVecScale(perp, 0.5)), 0.022, 0.018, 8, true, true)
		bs.hardwood.AddCylinderBetween(libVecSub(topPt, perp), libVecSub(footPt, libVecScale(perp, 0.5)), 0.022, 0.018, 8, true, true)
		// Brass foot ferrule resting on y = 0
		bs.brass.AddCylinderBetween(footPt, tipPt, 0.026, 0.014, 10, true, true)
		// Spreader bar to central tray
		midPt := [3]float64{footR * 0.52 * ca, mountY * 0.46, footR * 0.52 * sa}
		bs.brass.AddCylinderBetween([3]float64{0, mountY * 0.46, 0}, midPt, 0.012, 0.012, 8, true, true)
	}
	// Triangular/hexagonal dark wood eyepiece tray
	bs.darkWood.AddPrismRing(0, 0, mountY*0.46-0.018, mountY*0.46+0.018, footR*0.30, footR*0.30, 6, 0, true, true)

	// 2. Geared equatorial tripod head & counterweight
	bs.brass.AddPrismRing(0, 0, mountY-0.10, mountY+0.06, hubR*1.15, hubR*0.95, 16, 0, true, true)
	// Vertical yoke arms holding pivot axle
	for _, sx := range []float64{-0.085, 0.085} {
		bs.brass.AddBox([3]float64{sx, mountY + 0.14, 0}, [3]float64{0.032, 0.22, 0.075}, 0, 0, 0)
	}
	pivotY := mountY + 0.22
	bs.brass.AddCylinderBetween([3]float64{-0.13, pivotY, 0}, [3]float64{0.13, pivotY, 0}, 0.026, 0.026, 12, true, true)
	// Fine-adjustment brass handwheel & setting circle
	bs.brass.AddTorus([3]float64{0.14, pivotY, 0}, 0.065, 0.010, 16, 6, 0, math.Pi*0.5, 0)
	// Counterweight rod & heavy brass cylinder extending downward-rear
	cwEnd := [3]float64{-0.18, pivotY - 0.34, -0.14}
	bs.brass.AddCylinderBetween([3]float64{0, pivotY, 0}, cwEnd, 0.014, 0.014, 8, true, true)
	cwMid := [3]float64{-0.14, pivotY - 0.26, -0.11}
	bs.brass.AddCylinderBetween(cwMid, cwEnd, 0.068, 0.068, 14, true, true)

	// 3. Refracting brass & mahogany optical tube tilted upward
	elev := rng.RangeF(0.42, 0.56)
	dir := [3]float64{0, math.Sin(elev), math.Cos(elev)}
	up := [3]float64{0, math.Cos(elev), -math.Sin(elev)}
	tubeCenter := [3]float64{0, pivotY + 0.08, 0}
	tubeLen := d * 0.92
	rearPt := libVecSub(tubeCenter, libVecScale(dir, tubeLen*0.42))
	frontPt := libVecAdd(tubeCenter, libVecScale(dir, tubeLen*0.58))

	// Main mahogany-sleeved optical barrel + brass collars
	barrelStart := libVecAdd(rearPt, libVecScale(dir, tubeLen*0.18))
	barrelEnd := libVecSub(frontPt, libVecScale(dir, tubeLen*0.14))
	bs.hardwood.AddCylinderBetween(barrelStart, barrelEnd, 0.072, 0.105, 18, true, true)
	// Brass dew shield at objective end
	from := len(bs.brass.Idx)
	bs.brass.AddCylinderBetween(barrelEnd, frontPt, 0.110, 0.116, 18, true, false)
	authorwinding.Thicken(&bs.brass.Pos, &bs.brass.Nrm, &bs.brass.Uv, &bs.brass.Idx, from, 0.008)
	// Recessed tinted optical glass objective lens
	lensBack := libVecSub(frontPt, libVecScale(dir, 0.07))
	lensFront := libVecSub(frontPt, libVecScale(dir, 0.045))
	bs.opticalGlass.AddCylinderBetween(lensBack, lensFront, 0.104, 0.104, 18, true, true)
	// Stepped brass focuser & eyepiece at rear
	focusMid := libVecAdd(rearPt, libVecScale(dir, tubeLen*0.09))
	bs.brass.AddCylinderBetween(focusMid, barrelStart, 0.056, 0.074, 16, true, true)
	bs.brass.AddCylinderBetween(rearPt, focusMid, 0.032, 0.040, 14, true, true)
	bs.opticalGlass.AddCylinderBetween(libVecSub(rearPt, libVecScale(dir, 0.008)), rearPt, 0.026, 0.026, 12, true, true)
	// Brass reinforcement bands along barrel
	for _, frac := range []float64{0.24, 0.45, 0.66, 0.84} {
		bp0 := libVecAdd(rearPt, libVecScale(dir, tubeLen*frac))
		bp1 := libVecAdd(rearPt, libVecScale(dir, tubeLen*(frac+0.025)))
		r := 0.072 + (0.105-0.072)*((frac-0.18)/0.68)
		bs.brass.AddCylinderBetween(bp0, bp1, r+0.008, r+0.008, 18, true, true)
	}

	// 4. Parallel miniature brass finder scope on dual bracket rings
	finderOff := libVecScale(up, 0.155)
	fStart := libVecAdd(libVecAdd(rearPt, libVecScale(dir, tubeLen*0.20)), finderOff)
	fEnd := libVecAdd(libVecAdd(rearPt, libVecScale(dir, tubeLen*0.58)), finderOff)
	bs.brass.AddCylinderBetween(fStart, fEnd, 0.022, 0.028, 12, true, true)
	bs.opticalGlass.AddCylinderBetween(libVecSub(fEnd, libVecScale(dir, 0.01)), fEnd, 0.024, 0.024, 12, true, true)
	for _, frac := range []float64{0.28, 0.50} {
		baseP := libVecAdd(rearPt, libVecScale(dir, tubeLen*frac))
		bs.brass.AddCylinderBetween(libVecAdd(baseP, libVecScale(up, 0.075)), libVecAdd(baseP, finderOff), 0.010, 0.010, 8, true, true)
	}
}

// Preset 4: scholar-desk
func libBuildScholarDesk(bs *libBuilderSet, w, d, h float64, rng *libRNG) {
	deskH := h * 0.64
	topThick := 0.065
	legH := deskH - topThick

	// 1. Carved hardwood writing desk with side drawer pedestals & turned legs
	bs.hardwood.AddBox([3]float64{0, deskH - topThick*0.5, 0}, [3]float64{w, topThick, d}, 0, 0, 0)
	bs.darkWood.AddBox([3]float64{0, deskH - topThick - 0.02, 0}, [3]float64{w - 0.06, 0.04, d - 0.06}, 0, 0, 0)
	// Inset emerald leather writing blotter
	bs.emeraldLeather.AddBox([3]float64{0, deskH + 0.004, 0.03}, [3]float64{w * 0.56, 0.008, d * 0.68}, 0, 0, 0)
	bs.brass.AddBox([3]float64{0, deskH + 0.003, 0.03}, [3]float64{w*0.56 + 0.02, 0.006, d*0.68 + 0.02}, 0, 0, 0)

	// Side drawer pedestals
	pedW := w * 0.24
	pedH := legH * 0.72
	pedY := legH - pedH*0.5
	for _, sx := range []float64{-1, 1} {
		px := sx * (w*0.5 - pedW*0.5 - 0.06)
		bs.hardwood.AddBox([3]float64{px, pedY, -0.02}, [3]float64{pedW, pedH, d - 0.14}, 0, 0, 0)
		// 3 drawer fronts with brass ring pulls
		for dr := 0; dr < 3; dr++ {
			dy := pedY - pedH*0.32 + float64(dr)*pedH*0.32
			bs.darkWood.AddBox([3]float64{px, dy, d*0.5 - 0.08}, [3]float64{pedW - 0.05, pedH*0.26 - 0.01, 0.022}, 0, 0, 0)
			bs.brass.AddTorus([3]float64{px, dy, d*0.5 - 0.058}, 0.022, 0.005, 12, 6, math.Pi*0.5, 0, 0)
		}
	}
	// Four turned hardwood legs with brass sabots resting on y = 0
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * (w*0.5 - 0.09)
			lz := sz * (d*0.5 - 0.09)
			bs.brass.AddPrismRing(lx, lz, 0, 0.08, 0.024, 0.032, 10, 0, true, true)
			bs.hardwood.AddPrismRing(lx, lz, 0.08, legH, 0.032, 0.044, 10, 0, true, true)
		}
	}

	// 2. Open spellbook/tome near center-left
	bookX, bookZ := -w*0.08, 0.06
	bs.crimsonLeather.AddBox([3]float64{bookX - 0.11, deskH + 0.022, bookZ}, [3]float64{0.22, 0.014, 0.28}, 0, 0.08, 0.12)
	bs.crimsonLeather.AddBox([3]float64{bookX + 0.11, deskH + 0.022, bookZ}, [3]float64{0.22, 0.014, 0.28}, 0, 0.08, -0.12)
	bs.parchment.AddBox([3]float64{bookX - 0.10, deskH + 0.038, bookZ}, [3]float64{0.19, 0.022, 0.25}, 0, 0.08, 0.12)
	bs.parchment.AddBox([3]float64{bookX + 0.10, deskH + 0.038, bookZ}, [3]float64{0.19, 0.022, 0.25}, 0, 0.08, -0.12)
	bs.arcaneGlow.AddBox([3]float64{bookX + 0.10, deskH + 0.052, bookZ}, [3]float64{0.11, 0.005, 0.15}, 0, 0.08, -0.12)

	// 3. Stacked leather tomes on left side
	stackX, stackZ := -w*0.36, -d*0.18
	curY := deskH
	for i := 0; i < 3; i++ {
		bt := 0.044 - float64(i)*0.004
		bw := 0.22 - float64(i)*0.018
		bd := 0.30 - float64(i)*0.020
		libAddBook(bs, [3]float64{stackX, curY + bt*0.5, stackZ}, bt, bw, bd, 0, rng.RangeF(-0.22, 0.22), math.Pi*0.5, i+1)
		curY += bt
	}

	// 4. Rolled parchment scrolls on right front
	libAddScroll(bs, [3]float64{w * 0.24, deskH + 0.026, d * 0.16}, [3]float64{w * 0.42, deskH + 0.026, d * 0.24}, 0.024)
	libAddScroll(bs, [3]float64{w * 0.26, deskH + 0.026, d * 0.04}, [3]float64{w * 0.43, deskH + 0.026, d * 0.11}, 0.022)
	libAddScroll(bs, [3]float64{w * 0.27, deskH + 0.062, d * 0.10}, [3]float64{w * 0.41, deskH + 0.062, d * 0.17}, 0.022)

	// 5. Inkwell & feather quill
	inkX, inkZ := w*0.16, -d*0.02
	bs.opticalGlass.AddPrismRing(inkX, inkZ, deskH, deskH+0.055, 0.032, 0.026, 8, 0, true, true)
	bs.brass.AddPrismRing(inkX, inkZ, deskH+0.055, deskH+0.072, 0.020, 0.018, 8, 0, true, true)
	// Curved quill shaft + parchment feather vane
	qBase := [3]float64{inkX, deskH + 0.06, inkZ}
	qMid := [3]float64{inkX + 0.05, deskH + 0.18, inkZ - 0.03}
	qTip := [3]float64{inkX + 0.11, deskH + 0.29, inkZ - 0.06}
	bs.brass.AddCylinderBetween(qBase, qMid, 0.005, 0.004, 6, true, true)
	bs.parchment.AddBox(libVecScale(libVecAdd(qMid, qTip), 0.5), [3]float64{0.036, 0.14, 0.008}, 0.22, -0.35, -0.45)

	// 6. Miniature brass astrolabe on rear-left
	astX, astZ := -w*0.14, -d*0.28
	bs.brass.AddPrismRing(astX, astZ, deskH, deskH+0.025, 0.075, 0.055, 14, 0, true, true)
	bs.brass.AddCylinderBetween([3]float64{astX, deskH + 0.025, astZ}, [3]float64{astX, deskH + 0.14, astZ}, 0.012, 0.010, 8, true, true)
	bs.brass.AddTorus([3]float64{astX, deskH + 0.24, astZ}, 0.105, 0.009, 20, 6, math.Pi*0.5, 0.35, 0)
	bs.brass.AddTorus([3]float64{astX, deskH + 0.24, astZ}, 0.082, 0.007, 18, 6, 0.45, -0.40, 0.25)

	// 7. Glowing brass desk candelabra / lamp on rear-right
	lampX, lampZ := w*0.34, -d*0.24
	lampTopY := deskH + (h-deskH)*0.74
	bs.brass.AddPrismRing(lampX, lampZ, deskH, deskH+0.035, 0.095, 0.068, 14, 0, true, true)
	bs.brass.AddCylinderBetween([3]float64{lampX, deskH + 0.035, lampZ}, [3]float64{lampX, lampTopY, lampZ}, 0.018, 0.013, 10, true, true)
	// Central candle + two arched branches
	for _, bOff := range [][2]float64{{0, 0.04}, {-0.095, 0.0}, {0.095, 0.0}} {
		cx := lampX + bOff[0]
		cy := lampTopY + bOff[1]
		if bOff[0] != 0 {
			bs.brass.AddCylinderBetween([3]float64{lampX, lampTopY - 0.06, lampZ}, [3]float64{cx, cy, lampZ}, 0.008, 0.008, 8, true, true)
		}
		bs.brass.AddPrismRing(cx, lampZ, cy, cy+0.016, 0.028, 0.034, 10, 0, true, true)
		bs.parchment.AddPrismRing(cx, lampZ, cy+0.016, cy+0.095, 0.015, 0.014, 10, 0, true, true)
		bs.sunGlow.AddSphere([3]float64{cx, cy + 0.122, lampZ}, 0.016, 0.030, 0.016, 8, 10)
	}
}

// Preset 5: lectern
func libBuildLectern(bs *libBuilderSet, w, d, h float64, rng *libRNG) {
	baseR := min(w, d) * 0.42
	plinthH := h * 0.11
	colTopY := h * 0.72

	// 1. Stepped octagonal marble & hardwood plinth with 4 scrolled brass feet
	bs.marble.AddPrismRing(0, 0, 0.03, plinthH*0.65, baseR, baseR*0.92, 8, math.Pi/8, true, true)
	bs.hardwood.AddPrismRing(0, 0, plinthH*0.65, plinthH, baseR*0.82, baseR*0.66, 8, math.Pi/8, true, true)
	for i := 0; i < 4; i++ {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		fx, fz := baseR*0.92*math.Cos(ang), baseR*0.92*math.Sin(ang)
		bs.brass.AddSphere([3]float64{fx, 0.035, fz}, 0.045, 0.035, 0.045, 8, 10)
	}

	// 2. Fluted hardwood pedestal column with brass collars
	bs.hardwood.AddPrismRing(0, 0, plinthH, colTopY, baseR*0.36, baseR*0.28, 12, 0, true, true)
	for _, ry := range []float64{plinthH + 0.04, plinthH + (colTopY-plinthH)*0.52, colTopY - 0.04} {
		bs.brass.AddTorus([3]float64{0, ry, 0}, baseR*0.36, 0.018, 18, 8, 0, 0, 0)
	}
	// Carved capital brackets supporting the desk slope
	bs.darkWood.AddPrismRing(0, 0, colTopY, colTopY+0.08, baseR*0.32, baseR*0.62, 8, math.Pi/8, true, true)

	// 3. Sloped wooden & brass reading podium
	slope := 0.36
	deskCenter := [3]float64{0, colTopY + 0.14, 0.02}
	deskW := w * 0.94
	deskD := d * 0.86
	bs.hardwood.AddBox(deskCenter, [3]float64{deskW, 0.048, deskD}, slope, 0, 0)
	// Brass border frame & bottom book-ledge lip
	lipOff := libRotEuler([3]float64{0, 0.042, deskD*0.5 - 0.02}, slope, 0, 0)
	bs.brass.AddBox(libVecAdd(deskCenter, lipOff), [3]float64{deskW + 0.02, 0.048, 0.036}, slope, 0, 0)
	for _, sx := range []float64{-1, 1} {
		railOff := libRotEuler([3]float64{sx * (deskW*0.5 - 0.015), 0.034, 0}, slope, 0, 0)
		bs.brass.AddBox(libVecAdd(deskCenter, railOff), [3]float64{0.022, 0.024, deskD}, slope, 0, 0)
	}

	// 4. Oversized open illuminated grimoire with glowing arcane pages
	grimW := deskW * 0.42
	grimD := deskD * 0.78
	for _, side := range []float64{-1, 1} {
		sTilt := -side * 0.10
		coverOff := libRotEuler([3]float64{side * (grimW*0.5 + 0.01), 0.042, 0}, slope, 0, 0)
		bs.crimsonLeather.AddBox(libVecAdd(deskCenter, coverOff), [3]float64{grimW, 0.020, grimD}, slope, 0, sTilt)
		// Brass corner clasps
		claspOff := libRotEuler([3]float64{side * (grimW - 0.015), 0.052, grimD*0.5 - 0.025}, slope, 0, 0)
		bs.brass.AddBox(libVecAdd(deskCenter, claspOff), [3]float64{0.045, 0.024, 0.045}, slope, 0, sTilt)
		// Parchment page stack
		pageOff := libRotEuler([3]float64{side * (grimW * 0.46), 0.068, 0}, slope, 0, 0)
		bs.parchment.AddBox(libVecAdd(deskCenter, pageOff), [3]float64{grimW * 0.88, 0.038, grimD * 0.90}, slope, 0, sTilt)
		// Illuminated glowing arcane sigil panels on the open pages
		glowOff := libRotEuler([3]float64{side * (grimW * 0.46), 0.090, 0}, slope, 0, 0)
		bs.arcaneGlow.AddBox(libVecAdd(deskCenter, glowOff), [3]float64{grimW * 0.56, 0.008, grimD * 0.58}, slope, 0, sTilt)
	}
	// Spine crease brass clasp
	spineOff := libRotEuler([3]float64{0, 0.042, 0}, slope, 0, 0)
	bs.brass.AddCylinderBetween(
		libVecAdd(deskCenter, libRotEuler([3]float64{0, 0.042, -grimD * 0.5}, slope, 0, 0)),
		libVecAdd(deskCenter, libRotEuler([3]float64{0, 0.042, grimD * 0.5}, slope, 0, 0)),
		0.022, 0.022, 10, true, true,
	)
	_ = spineOff

	// Floating arcane sigil ring hovering subtly above the illuminated grimoire
	haloCenter := libVecAdd(deskCenter, [3]float64{0, 0.24, -0.02})
	bs.arcaneGlow.AddTorus(haloCenter, 0.12, 0.009, 20, 6, slope*0.5, rng.RangeF(0, math.Pi), 0)
}

// Preset 6: globe-stand
func libBuildGlobeStand(bs *libBuilderSet, w, d, h float64, rng *libRNG) {
	standR := min(w, d) * 0.44
	horizonY := h * 0.62
	globeR := standR * 0.72

	// 1. Turned 4-legged hardwood stand with brass feet & lower compass stretcher
	for i := 0; i < 4; i++ {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		footPt := [3]float64{standR * 0.88 * ca, 0.05, standR * 0.88 * sa}
		kneePt := [3]float64{standR * 0.96 * ca, horizonY * 0.55, standR * 0.96 * sa}
		topPt := [3]float64{standR * 0.92 * ca, horizonY, standR * 0.92 * sa}
		bs.brass.AddPrismRing(footPt[0], footPt[2], 0, 0.055, 0.022, 0.028, 8, 0, true, true)
		bs.hardwood.AddCylinderBetween(footPt, kneePt, 0.026, 0.032, 10, true, true)
		bs.hardwood.AddCylinderBetween(kneePt, topPt, 0.032, 0.028, 10, true, true)
		// Cross-stretcher to central compass hub
		bs.darkWood.AddCylinderBetween([3]float64{0, horizonY * 0.28, 0}, [3]float64{standR * 0.88 * ca, horizonY * 0.28, standR * 0.88 * sa}, 0.018, 0.018, 8, true, true)
	}
	// Central compass rose hub & bottom meridian cradle column
	bs.hardwood.AddPrismRing(0, 0, horizonY*0.25, horizonY*0.31, standR*0.26, standR*0.26, 16, 0, true, true)
	bs.brass.AddPrismRing(0, 0, horizonY*0.31, horizonY*0.33, standR*0.18, standR*0.18, 16, 0, true, true)
	bs.brass.AddCylinderBetween([3]float64{0, horizonY * 0.33, 0}, [3]float64{0, horizonY - globeR - 0.05, 0}, 0.022, 0.018, 10, true, true)

	// 2. Equatorial horizon ring (hardwood + brass bevel)
	bs.hardwood.AddFlatRing([3]float64{0, horizonY, 0}, globeR+0.05, standR, 0.044, 32, 0, 0, 0)
	bs.brass.AddFlatRing([3]float64{0, horizonY + 0.024, 0}, globeR+0.055, standR-0.01, 0.008, 32, 0, 0, 0)

	// 3. Calibrated brass meridian ring cradling the tilted globe (23.5 deg)
	tilt := 23.5 * math.Pi / 180.0
	yaw := rng.RangeF(-0.35, 0.35)
	globeCenter := [3]float64{0, horizonY + 0.02, 0}
	bs.brass.AddTorus(globeCenter, globeR+0.038, 0.016, 32, 8, math.Pi*0.5, yaw, 0)

	// Polar axle & finials
	axisDir := libRotEuler([3]float64{0, 1, 0}, 0, yaw, tilt)
	northPole := libVecAdd(globeCenter, libVecScale(axisDir, globeR+0.06))
	southPole := libVecSub(globeCenter, libVecScale(axisDir, globeR+0.06))
	bs.brass.AddCylinderBetween(southPole, northPole, 0.012, 0.012, 10, true, true)
	bs.brass.AddSphere(northPole, 0.024, 0.024, 0.024, 8, 10)

	// 4. Antique celestial/terrestrial sphere globe with raised parchment landmass patches & brass equator
	bs.navyLeather.AddSphere(globeCenter, globeR, globeR, globeR, 16, 24)
	bs.brass.AddTorus(globeCenter, globeR*1.005, 0.007, 28, 6, 0, yaw, tilt)
	// Raised stylized parchment landmasses / celestial constellations
	patches := [][3]float64{
		{0.35, 0.45, 0.26},
		{-0.65, 0.25, 0.24},
		{1.65, -0.30, 0.22},
		{-2.10, 0.50, 0.25},
		{2.70, -0.15, 0.20},
		{-1.20, -0.55, 0.21},
	}
	for _, pt := range patches {
		lon, lat, pr := pt[0]+yaw, pt[1], globeR*pt[2]
		cl, sl := math.Cos(lat), math.Sin(lat)
		local := [3]float64{globeR * 0.96 * cl * math.Cos(lon), globeR * 0.96 * sl, globeR * 0.96 * cl * math.Sin(lon)}
		world := libVecAdd(globeCenter, libRotEuler(local, 0, yaw, tilt))
		bs.parchment.AddSphere(world, pr, pr*0.78, pr, 8, 10)
	}
}

// Preset 7: scroll-rack
func libBuildScrollRack(bs *libBuilderSet, w, d, h float64, rng *libRNG) {
	plinthH := 0.16
	corniceH := 0.14
	bodyH := h - plinthH - corniceH
	sideT := 0.065
	backT := 0.04
	divT := 0.026

	// 1. Molded plinth & cabinet carcase
	bs.darkWood.AddBox([3]float64{0, plinthH * 0.5, 0.015}, [3]float64{w + 0.06, plinthH, d + 0.04}, 0, 0, 0)
	bs.darkWood.AddBox([3]float64{0, plinthH + bodyH*0.5, -d*0.5 + backT*0.5}, [3]float64{w - 0.02, bodyH, backT}, 0, 0, 0)
	for _, sx := range []float64{-1, 1} {
		bs.hardwood.AddBox([3]float64{sx * (w*0.5 - sideT*0.5), plinthH + bodyH*0.5, 0}, [3]float64{sideT, bodyH, d}, 0, 0, 0)
		// Brass corner brackets
		for _, by := range []float64{plinthH + 0.06, plinthH + bodyH - 0.06} {
			bs.brass.AddBox([3]float64{sx * (w*0.5 - 0.01), by, d*0.5 + 0.008}, [3]float64{0.075, 0.055, 0.020}, 0, 0, 0)
		}
	}
	// Crown cornice
	bs.hardwood.AddBox([3]float64{0, plinthH + bodyH + corniceH*0.35, 0.02}, [3]float64{w + 0.10, corniceH * 0.55, d + 0.08}, 0, 0, 0)
	bs.darkWood.AddBox([3]float64{0, plinthH + bodyH + corniceH*0.78, 0.04}, [3]float64{w + 0.16, corniceH * 0.44, d + 0.12}, 0, 0, 0)

	// 2. 4x4 compartmentalized cubby grid
	cols, rows := 4, 4
	innerW := w - 2*sideT
	cellW := innerW / float64(cols)
	cellH := bodyH / float64(rows)
	for c := 1; c < cols; c++ {
		cx := -innerW*0.5 + float64(c)*cellW
		bs.darkWood.AddBox([3]float64{cx, plinthH + bodyH*0.5, 0.01}, [3]float64{divT, bodyH, d - backT - 0.02}, 0, 0, 0)
	}
	for r := 0; r <= rows; r++ {
		ry := plinthH + float64(r)*cellH
		bs.hardwood.AddBox([3]float64{0, ry, 0.01}, [3]float64{innerW, divT, d - backT - 0.02}, 0, 0, 0)
	}

	// 3. Populate cubbies with wax-sealed rolled scrolls & glowing crystal phials
	for r := 0; r < rows; r++ {
		cellBottom := plinthH + float64(r)*cellH + divT*0.5
		for c := 0; c < cols; c++ {
			cellCX := -innerW*0.5 + (float64(c)+0.5)*cellW
			mode := (r*cols + c + rng.IntN(3)) % 3
			switch mode {
			case 0, 1:
				// Pyramid stack of rolled parchment scrolls protruding slightly forward
				rad := min(cellW, cellH) * 0.115
				scrollLen := d * 0.88
				zBack := -d*0.5 + backT + 0.03
				for rowIdx, count := range []int{3, 2} {
					sy := cellBottom + rad + float64(rowIdx)*rad*1.78
					for k := 0; k < count; k++ {
						sx := cellCX + (float64(k)-float64(count-1)*0.5)*rad*2.15
						protrude := rng.RangeF(0.02, 0.09)
						p0 := [3]float64{sx, sy, zBack}
						p1 := [3]float64{sx + rng.RangeF(-0.015, 0.015), sy, zBack + scrollLen + protrude}
						libAddScroll(bs, p0, p1, rad)
					}
				}
			default:
				// Pair of glowing crystal phials + a slim reference notebook
				phialR := min(cellW, cellH) * 0.12
				phialH := cellH * 0.56
				libAddPhial(bs, [3]float64{cellCX - cellW*0.20, cellBottom, 0.05}, phialR, phialH)
				libAddPhial(bs, [3]float64{cellCX + cellW*0.06, cellBottom, -0.02}, phialR*0.86, phialH*0.85)
				libAddBook(bs, [3]float64{cellCX + cellW*0.30, cellBottom + cellH*0.36, 0.02}, 0.042, cellH*0.72, d*0.60, 0, 0, 0.06, r+c)
			}
		}
	}
}

// Preset 8: observatory-study
func libBuildObservatoryStudy(bs *libBuilderSet, w, d, h float64, rng *libRNG) {
	floorH := 0.14
	wallT := 0.18
	wallH := h - floorH

	// 1. Patterned parquet floor platform with marble border & central inlaid medallion
	bs.marble.AddBox([3]float64{0, floorH * 0.5, 0}, [3]float64{w, floorH, d}, 0, 0, 0)
	tilesX, tilesZ := 6, 5
	tileW := (w - 0.44) / float64(tilesX)
	tileD := (d - 0.44) / float64(tilesZ)
	for ix := 0; ix < tilesX; ix++ {
		for iz := 0; iz < tilesZ; iz++ {
			tx := -(w-0.44)*0.5 + (float64(ix)+0.5)*tileW
			tz := -(d-0.44)*0.5 + (float64(iz)+0.5)*tileD
			if (ix+iz)%2 == 0 {
				bs.hardwood.AddBox([3]float64{tx, floorH + 0.008, tz}, [3]float64{tileW - 0.012, 0.016, tileD - 0.012}, 0, 0, 0)
			} else {
				bs.darkWood.AddBox([3]float64{tx, floorH + 0.008, tz}, [3]float64{tileW - 0.012, 0.016, tileD - 0.012}, 0, 0, 0)
			}
		}
	}
	// Central marble & brass celestial compass medallion under the orrery
	floorTop := floorH + 0.016
	bs.marble.AddPrismRing(0, 0.10, floorTop, floorTop+0.014, 1.38, 1.36, 24, 0, true, true)
	bs.brass.AddFlatRing([3]float64{0, floorTop + 0.016, 0.10}, 1.24, 1.34, 0.008, 24, 0, 0, 0)

	// 2. Corner wainscoted back (-Z) & left (-X) observatory walls with arched starlit window
	backZ := -d*0.5 + wallT*0.5
	leftX := -w*0.5 + wallT*0.5
	bs.darkWood.AddBox([3]float64{0, floorH + wallH*0.5, backZ}, [3]float64{w, wallH, wallT}, 0, 0, 0)
	bs.darkWood.AddBox([3]float64{leftX, floorH + wallH*0.5, 0}, [3]float64{wallT, wallH, d}, 0, 0, 0)
	// Crown frieze along top of walls
	bs.hardwood.AddBox([3]float64{0, floorH + wallH - 0.09, backZ + 0.05}, [3]float64{w, 0.18, wallT + 0.10}, 0, 0, 0)
	bs.hardwood.AddBox([3]float64{leftX + 0.05, floorH + wallH - 0.09, 0}, [3]float64{wallT + 0.10, 0.18, d}, 0, 0, 0)

	// Arched lancet observatory window on the left wall
	winZ := 0.25
	winY := floorTop + wallH*0.52
	bs.opticalGlass.AddBox([3]float64{leftX + wallT*0.52, winY, winZ}, [3]float64{0.025, wallH * 0.56, 1.48}, 0, 0, 0)
	bs.brass.AddBox([3]float64{leftX + wallT*0.55, winY, winZ}, [3]float64{0.032, wallH * 0.56, 0.045}, 0, 0, 0)
	bs.brass.AddBox([3]float64{leftX + wallT*0.55, winY + 0.22, winZ}, [3]float64{0.032, 0.045, 1.48}, 0, 0, 0)
	bs.brass.AddBox([3]float64{leftX + wallT*0.55, winY - 0.32, winZ}, [3]float64{0.032, 0.045, 1.48}, 0, 0, 0)

	// 3. Two grand bookcases flanking the back wall
	var bcLeft, bcRight libBuilderSet
	libBuildGrandBookcase(&bcLeft, 2.85, 0.68, wallH-0.24, libNewRNG(int64(rng.state^101)))
	libBuildGrandBookcase(&bcRight, 2.85, 0.68, wallH-0.24, libNewRNG(int64(rng.state^202)))
	libAppendSet(bs, &bcLeft, [3]float64{-1.62, floorTop, backZ + 0.44}, 0, 0, 0, 1.0)
	libAppendSet(bs, &bcRight, [3]float64{1.62, floorTop, backZ + 0.44}, 0, 0, 0, 1.0)

	// 4. Central hero brass orrery on the inlaid marble medallion
	var orrerySet libBuilderSet
	libBuildOrrery(&orrerySet, 1.60, 1.60, 2.00, libNewRNG(int64(rng.state^303)))
	libAppendSet(bs, &orrerySet, [3]float64{0.0, floorTop + 0.014, 0.10}, 0, 0.22, 0, 1.0)

	// 5. Refracting observatory telescope on the front-right angled toward the window
	var scopeSet libBuilderSet
	libBuildTelescope(&scopeSet, 1.25, 1.95, 1.98, libNewRNG(int64(rng.state^404)))
	libAppendSet(bs, &scopeSet, [3]float64{2.10, floorTop, 1.25}, 0, -1.85, 0, 0.96)

	// 6. Carved scholar desk on the front-left angled inward
	var deskSet libBuilderSet
	libBuildScholarDesk(&deskSet, 1.80, 0.98, 1.22, libNewRNG(int64(rng.state^505)))
	libAppendSet(bs, &deskSet, [3]float64{-1.95, floorTop, 1.45}, 0, 0.48, 0, 0.96)

	// 7. Illuminated grimoire lectern near the right bookcase
	var lecternSet libBuilderSet
	libBuildLectern(&lecternSet, 0.88, 0.68, 1.38, libNewRNG(int64(rng.state^606)))
	libAppendSet(bs, &lecternSet, [3]float64{2.35, floorTop, -1.15}, 0, -0.58, 0, 0.98)

	// 8. Antique globe stand tucked beside the left window
	var globeSet libBuilderSet
	libBuildGlobeStand(&globeSet, 0.88, 0.88, 1.30, libNewRNG(int64(rng.state^707)))
	libAppendSet(bs, &globeSet, [3]float64{-2.60, floorTop, -0.55}, 0, 0.42, 0, 0.95)
}

// BuildLibrary generates a deterministic procedural fantasy library, observatory,
// orrery, or study prop aligned flush to y = 0 with clean UVs, outward unit normals,
// tangents, and distinct PBR materials.
func BuildLibrary(spec LibrarySpec) (*sceneclothedit1.Scene, LibraryStats, error) {
	norm, err := libResolveSpec(spec)
	if err != nil {
		return nil, LibraryStats{}, err
	}

	rng := libNewRNG(norm.seed)
	var bs libBuilderSet

	switch norm.preset {
	case LibraryTypeGrandBookcase:
		libBuildGrandBookcase(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case LibraryTypeOrrery:
		libBuildOrrery(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case LibraryTypeTelescope:
		libBuildTelescope(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case LibraryTypeScholarDesk:
		libBuildScholarDesk(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case LibraryTypeLectern:
		libBuildLectern(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case LibraryTypeGlobeStand:
		libBuildGlobeStand(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case LibraryTypeScrollRack:
		libBuildScrollRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case LibraryTypeObservatoryStudy:
		libBuildObservatoryStudy(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := libSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range libAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type libSlot struct {
		name      string
		builder   *libMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []libSlot{
		{
			name:      "polished_hardwood",
			builder:   &bs.hardwood,
			color:     pal.hardwood,
			roughness: 0.38,
			metallic:  0.04,
		},
		{
			name:      "dark_parquet_wood",
			builder:   &bs.darkWood,
			color:     pal.darkWood,
			roughness: 0.46,
			metallic:  0.03,
		},
		{
			name:      "antique_brass",
			builder:   &bs.brass,
			color:     pal.brass,
			roughness: 0.24,
			metallic:  0.90,
		},
		{
			name:      "marble_plinth",
			builder:   &bs.marble,
			color:     pal.marble,
			roughness: 0.22,
			metallic:  0.02,
		},
		{
			name:      "crimson_leather",
			builder:   &bs.crimsonLeather,
			color:     pal.crimsonLeather,
			roughness: 0.56,
			metallic:  0.02,
		},
		{
			name:      "emerald_leather",
			builder:   &bs.emeraldLeather,
			color:     pal.emeraldLeather,
			roughness: 0.58,
			metallic:  0.02,
		},
		{
			name:      "navy_leather",
			builder:   &bs.navyLeather,
			color:     pal.navyLeather,
			roughness: 0.55,
			metallic:  0.02,
		},
		{
			name:      "aged_parchment",
			builder:   &bs.parchment,
			color:     pal.parchment,
			roughness: 0.78,
			metallic:  0.0,
		},
		{
			name:      "optical_glass",
			builder:   &bs.opticalGlass,
			color:     pal.opticalGlass,
			roughness: 0.08,
			metallic:  0.12,
		},
		{
			name:      "golden_sun_glow",
			builder:   &bs.sunGlow,
			color:     pal.sunBase,
			roughness: 0.20,
			metallic:  0.0,
			emissive:  pal.sunEmit,
		},
		{
			name:      "arcane_rune_glow",
			builder:   &bs.arcaneGlow,
			color:     pal.arcaneBase,
			roughness: 0.24,
			metallic:  0.0,
			emissive:  pal.arcaneEmit,
		},
		{
			name:      "celestial_enamel",
			builder:   &bs.planetPaint,
			color:     pal.planetPaint,
			roughness: 0.34,
			metallic:  0.10,
		},
	}

	var (
		parts       []scenemodel.Part
		matNames    = make(map[uint32]string)
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasUVs      = true
		hasTangents = true
		hasEmissive = false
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
			return nil, LibraryStats{}, fmt.Errorf("scene: library %s %s tangents: %w", norm.preset, sl.name, err)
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
		if sl.emissive.X > 0 || sl.emissive.Y > 0 || sl.emissive.Z > 0 {
			hasEmissive = true
		}

		mat := scenemodel.Material{
			Name:      sl.name,
			BaseColor: sl.color,
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
			Emissive:  sl.emissive,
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
		return nil, LibraryStats{}, fmt.Errorf("scene: library %q produced no geometry", norm.preset)
	}

	nodeName := "library_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, LibraryStats{}, err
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

	sc := &sceneclothedit1.Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}
	stats := LibraryStats{
		Type:        norm.preset,
		Style:       norm.style,
		Width:       scenescatter.Round6(bounds.Max[0] - bounds.Min[0]),
		Depth:       scenescatter.Round6(bounds.Max[2] - bounds.Min[2]),
		Height:      scenescatter.Round6(bounds.Max[1] - bounds.Min[1]),
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
		HasEmissive: hasEmissive,
	}
	return sc, stats, nil
}

// BuildLibrarySceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated fantasy
// library or observatory GLB asset under warm candlelit/starlit study lighting with hero framing.
func BuildLibrarySceneDoc(glbRelPath string, stats LibraryStats) *sceneformat.SceneDoc {
	_, pal, err := libResolveStyle(stats.Style)
	if err != nil {
		_, pal, _ = libResolveStyle(DefaultLibraryStyle)
	}

	cx := 0.5 * (stats.Bounds.Min[0] + stats.Bounds.Max[0])
	cy := 0.5 * (stats.Bounds.Min[1] + stats.Bounds.Max[1])
	cz := 0.5 * (stats.Bounds.Min[2] + stats.Bounds.Max[2])

	spanX := max(0.5, stats.Bounds.Max[0]-stats.Bounds.Min[0])
	spanY := max(0.5, stats.Bounds.Max[1]-stats.Bounds.Min[1])
	spanZ := max(0.5, stats.Bounds.Max[2]-stats.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.65)

	az := 0.42
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.65, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := libLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(120.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.78)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "library_" + strings.ReplaceAll(stats.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    libRoundF32(camX),
			Y:    libRoundF32(camY),
			PosZ: libRoundF32(camZ),
			RotX: libRoundF32(camPitch),
			RotY: libRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "study_key",
			Name: "Observatory Key Light",
			X:    libRoundF32(cx - dist*0.65),
			Y:    libRoundF32(cy + dist*1.05),
			PosZ: libRoundF32(cz + dist*0.65),
			RotX: -0.70,
			RotY: -0.58,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "starlight_rim",
			Name: "Starlight Window Rim",
			X:    libRoundF32(cx + dist*0.80),
			Y:    libRoundF32(cy + dist*0.55),
			PosZ: libRoundF32(cz - dist*0.80),
			RotX: -0.34,
			RotY: 2.38,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "candle_glow",
			Name: "Candlelit Study Accent",
			X:    libRoundF32(cx + spanX*0.22),
			Y:    libRoundF32(max(0.85, spanY*0.48)),
			PosZ: libRoundF32(cz + spanZ*0.32),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     libRoundF32(max(5.5, radius*3.2)),
			},
		},
		{
			ID:    modelID,
			Name:  "Library " + stats.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Fantasy Library & Observatory - " + stats.Type,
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
				Color:         pal.fogHex,
				Density:       fogDensity,
				MaxOpacity:    &fogMaxOp,
				HeightEnabled: true,
				HeightBase:    0,
				HeightFalloff: 0.24,
				HeightDensity: fogDensity,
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

// BuildLibrarySceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated fantasy library or observatory asset.
func BuildLibrarySceneYAML(glbRelPath string, stats LibraryStats) ([]byte, error) {
	doc := BuildLibrarySceneDoc(glbRelPath, stats)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate library scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode library scene: %w", err)
	}
	return raw, nil
}

func libLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(libClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func libRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
