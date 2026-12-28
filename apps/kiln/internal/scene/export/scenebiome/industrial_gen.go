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

// Supported procedural industrial asset presets for BuildIndustrial.
const (
	IndustrialTypeScaffolding  = "scaffolding"
	IndustrialTypeStorageTank  = "storage-tank"
	IndustrialTypeGenerator    = "generator"
	IndustrialTypeConveyor     = "conveyor"
	IndustrialTypePipeRack     = "pipe-rack"
	IndustrialTypeSilo         = "silo"
	IndustrialTypePalletStack  = "pallet-stack"
	IndustrialTypeControlPanel = "control-panel"
)

// Default parameters for procedural industrial asset generation.
const (
	DefaultIndustrialType      = IndustrialTypeScaffolding
	DefaultIndustrialTiers     = 2
	MinIndustrialTiers         = 1
	MaxIndustrialTiers         = 8
	DefaultIndustrialWeathered = 0.35
	DefaultIndustrialSeed      = int64(1)
)

// IndustrialTypes returns all 8 supported industrial preset names in canonical order.
func IndustrialTypes() []string {
	return []string{
		IndustrialTypeScaffolding,
		IndustrialTypeStorageTank,
		IndustrialTypeGenerator,
		IndustrialTypeConveyor,
		IndustrialTypePipeRack,
		IndustrialTypeSilo,
		IndustrialTypePalletStack,
		IndustrialTypeControlPanel,
	}
}

// IndustrialSpec configures procedural industrial factory, refinery, scaffolding, pipeline,
// and machinery prop generation. All assets are ground-aligned with their bottom resting on Y = 0.
type IndustrialSpec struct {
	Type      string   `json:"type"`
	Width     float64  `json:"width,omitempty"`
	Depth     float64  `json:"depth,omitempty"`
	Height    float64  `json:"height,omitempty"`
	Tiers     int      `json:"tiers,omitempty"`
	Weathered *float64 `json:"weathered,omitempty"`
	Seed      int64    `json:"seed,omitempty"`
}

// IndustrialStats summarizes a generated procedural industrial asset.
type IndustrialStats struct {
	Type        string         `json:"type"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Tiers       int            `json:"tiers"`
	Weathered   float64        `json:"weathered"`
	Seed        int64          `json:"seed"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasTangents bool           `json:"hasTangents"`
}

type indMatDef struct {
	Color     math3d.Vec4 `json:"-" yaml:"-" xml:"-"`
	Roughness float32     `json:"-" yaml:"-" xml:"-"`
	Metallic  float32     `json:"-" yaml:"-" xml:"-"`
	Emissive  math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
}

type indPalette struct {
	paintedSteel    indMatDef
	galvanizedMetal indMatDef
	rustedIron      indMatDef
	hazardYellow    indMatDef
	hazardBlack     indMatDef
	timberPlanks    indMatDef
	darkRubber      indMatDef
	pipeRed         indMatDef
	pipeBlue        indMatDef
	pipeGreen       indMatDef
	gaugeGlass      indMatDef
	indicatorRed    indMatDef
	indicatorAmber  indMatDef
	indicatorGreen  indMatDef
}

type indResolvedSpec struct {
	assetType string
	width     float64
	depth     float64
	height    float64
	tiers     int
	weathered float64
	seed      int64
	palette   indPalette
}

// indDefaultDims returns sensible metric (width, depth, height) defaults for a preset and tier count.
func indDefaultDims(assetType string, tiers int) (w, d, h float64) {
	switch assetType {
	case IndustrialTypeScaffolding:
		return 3.0, 1.6, 2.2 * float64(tiers)
	case IndustrialTypeStorageTank:
		return 2.8, 2.8, 4.6
	case IndustrialTypeGenerator:
		return 2.6, 1.3, 1.7
	case IndustrialTypeConveyor:
		return 4.2, 1.1, 1.2
	case IndustrialTypePipeRack:
		return 4.8, 1.8, 1.9 + 1.15*float64(tiers)
	case IndustrialTypeSilo:
		return 2.6, 2.6, 6.2
	case IndustrialTypePalletStack:
		return 1.3, 1.1, 0.85 * float64(tiers)
	case IndustrialTypeControlPanel:
		return 1.6, 0.85, 1.75
	default:
		return 2.0, 2.0, 2.0
	}
}

func indLerpF32(a, b, t float32) float32 {
	return a + (b-a)*t
}

func indBlendColor(base, rust math3d.Vec4, t float32) math3d.Vec4 {
	return math3d.Vec4{
		X: indLerpF32(base.X, rust.X, t),
		Y: indLerpF32(base.Y, rust.Y, t),
		Z: indLerpF32(base.Z, rust.Z, t),
		W: base.W,
	}
}

func indHexColor(hex string) math3d.Vec4 {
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
		// Convert sRGB byte to linear approximation.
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

func indHexEmissive(hex string, strength float32) math3d.Vec3 {
	c := indHexColor(hex)
	return math3d.Vec3{X: c.X * strength, Y: c.Y * strength, Z: c.Z * strength}
}

func indWeatherMat(base indMatDef, grime math3d.Vec4, w float64, colorWeight, roughBoost, metalDrop float32) indMatDef {
	wf := float32(w)
	r := base.Roughness + roughBoost*wf
	if r > 0.98 {
		r = 0.98
	}
	m := base.Metallic - metalDrop*wf
	if m < 0 {
		m = 0
	}
	return indMatDef{
		Color:     indBlendColor(base.Color, grime, colorWeight*wf),
		Roughness: r,
		Metallic:  m,
		Emissive:  base.Emissive,
	}
}

func indResolvePalette(weathered float64) indPalette {
	rustTone := indHexColor("#6b3822")
	grimeTone := indHexColor("#3a352e")
	dustTone := indHexColor("#5e5344")

	return indPalette{
		paintedSteel: indWeatherMat(
			indMatDef{Color: indHexColor("#445a6c"), Roughness: 0.44, Metallic: 0.52},
			rustTone, weathered, 0.34, 0.32, 0.22,
		),
		galvanizedMetal: indWeatherMat(
			indMatDef{Color: indHexColor("#8e989f"), Roughness: 0.34, Metallic: 0.88},
			grimeTone, weathered, 0.28, 0.34, 0.24,
		),
		rustedIron: indWeatherMat(
			indMatDef{Color: indHexColor("#6d4532"), Roughness: 0.72, Metallic: 0.45},
			rustTone, weathered, 0.45, 0.22, 0.20,
		),
		hazardYellow: indWeatherMat(
			indMatDef{Color: indHexColor("#e2a818"), Roughness: 0.42, Metallic: 0.14},
			grimeTone, weathered, 0.30, 0.34, 0.06,
		),
		hazardBlack: indWeatherMat(
			indMatDef{Color: indHexColor("#22262a"), Roughness: 0.50, Metallic: 0.22},
			dustTone, weathered, 0.22, 0.28, 0.08,
		),
		timberPlanks: indWeatherMat(
			indMatDef{Color: indHexColor("#96714a"), Roughness: 0.76, Metallic: 0.0},
			grimeTone, weathered, 0.38, 0.18, 0.0,
		),
		darkRubber: indWeatherMat(
			indMatDef{Color: indHexColor("#1d1f22"), Roughness: 0.78, Metallic: 0.04},
			dustTone, weathered, 0.20, 0.16, 0.02,
		),
		pipeRed: indWeatherMat(
			indMatDef{Color: indHexColor("#b83028"), Roughness: 0.40, Metallic: 0.26},
			rustTone, weathered, 0.30, 0.30, 0.10,
		),
		pipeBlue: indWeatherMat(
			indMatDef{Color: indHexColor("#2a6298"), Roughness: 0.40, Metallic: 0.26},
			grimeTone, weathered, 0.28, 0.30, 0.10,
		),
		pipeGreen: indWeatherMat(
			indMatDef{Color: indHexColor("#2e7a4c"), Roughness: 0.42, Metallic: 0.24},
			grimeTone, weathered, 0.28, 0.30, 0.10,
		),
		gaugeGlass: indMatDef{
			Color:     indHexColor("#48c6d8"),
			Roughness: 0.16,
			Metallic:  0.08,
			Emissive:  indHexEmissive("#38b8d0", 1.4),
		},
		indicatorRed: indMatDef{
			Color:     indHexColor("#e83028"),
			Roughness: 0.18,
			Metallic:  0.05,
			Emissive:  indHexEmissive("#ff2820", 2.2),
		},
		indicatorAmber: indMatDef{
			Color:     indHexColor("#f0a418"),
			Roughness: 0.18,
			Metallic:  0.05,
			Emissive:  indHexEmissive("#ffaa18", 2.0),
		},
		indicatorGreen: indMatDef{
			Color:     indHexColor("#28d858"),
			Roughness: 0.18,
			Metallic:  0.05,
			Emissive:  indHexEmissive("#24e860", 2.0),
		},
	}
}

func indResolveSpec(spec IndustrialSpec) (indResolvedSpec, error) {
	assetType := strings.ToLower(strings.TrimSpace(spec.Type))
	if assetType == "" {
		assetType = DefaultIndustrialType
	}
	validType := false
	for _, t := range IndustrialTypes() {
		if assetType == t {
			validType = true
			break
		}
	}
	if !validType {
		return indResolvedSpec{}, fmt.Errorf("scene: unsupported industrial type %q (want one of: %s)", spec.Type, strings.Join(IndustrialTypes(), ", "))
	}

	tiers := spec.Tiers
	if tiers == 0 {
		tiers = DefaultIndustrialTiers
	}
	if tiers < MinIndustrialTiers || tiers > MaxIndustrialTiers {
		return indResolvedSpec{}, fmt.Errorf("scene: industrial tiers must be between %d and %d, got %d", MinIndustrialTiers, MaxIndustrialTiers, tiers)
	}

	weathered := DefaultIndustrialWeathered
	if spec.Weathered != nil {
		weathered = *spec.Weathered
	}
	if math.IsNaN(weathered) || math.IsInf(weathered, 0) || weathered < 0 || weathered > 1 {
		return indResolvedSpec{}, fmt.Errorf("scene: industrial weathered must be in [0, 1], got %v", weathered)
	}

	defW, defD, defH := indDefaultDims(assetType, tiers)
	w := spec.Width
	if w == 0 {
		w = defW
	} else if !indIsPositiveFinite(w) {
		return indResolvedSpec{}, fmt.Errorf("scene: industrial width must be positive, got %v", spec.Width)
	}
	d := spec.Depth
	if d == 0 {
		d = defD
	} else if !indIsPositiveFinite(d) {
		return indResolvedSpec{}, fmt.Errorf("scene: industrial depth must be positive, got %v", spec.Depth)
	}
	h := spec.Height
	if h == 0 {
		h = defH
	} else if !indIsPositiveFinite(h) {
		return indResolvedSpec{}, fmt.Errorf("scene: industrial height must be positive, got %v", spec.Height)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultIndustrialSeed
	}

	return indResolvedSpec{
		assetType: assetType,
		width:     w,
		depth:     d,
		height:    h,
		tiers:     tiers,
		weathered: weathered,
		seed:      seed,
		palette:   indResolvePalette(weathered),
	}, nil
}

func indIsPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// indRNG is a deterministic xorshift64* PRNG for industrial prop variation.
type indRNG struct {
	state uint64
}

func newIndRNG(seed int64) *indRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &indRNG{state: s}
}

func (r *indRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *indRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *indRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

func (r *indRNG) IntN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// indMeshBuilder accumulates indexed triangle geometry with clean world-scale UVs and unit normals.
type indMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func indNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func indCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func indSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func indAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func indScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func indTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *indMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *indMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := indNormalize3(n)
	i0 := b.AddVertex(p0, nn, indTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, indTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, indTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *indMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := indNormalize3(n)
	i0 := b.AddVertex(p0, nn, indTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, indTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, indTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, indTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

// addBox emits an axis-aligned closed box [x0,x1] x [y0,y1] x [z0,z1].
func (b *indMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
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
func (b *indMeshBuilder) AddRotatedBoxY(cx, cz, sx, sz, y0, y1, yawRad float64) {
	if sx <= 1e-7 || sz <= 1e-7 || y1 <= y0+1e-7 {
		return
	}
	hx, hz := sx*0.5, sz*0.5
	c, s := math.Cos(yawRad), math.Sin(yawRad)
	xf := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			cx + lx*c + lz*s,
			ly,
			cz - lx*s + lz*c,
		}
	}
	nxf := func(nx, ny, nz float64) [3]float64 {
		return [3]float64{nx*c + nz*s, ny, -nx*s + nz*c}
	}
	// +Y
	b.AddQuad(xf(-hx, y1, hz), xf(hx, y1, hz), xf(hx, y1, -hz), xf(-hx, y1, -hz), [3]float64{0, 1, 0})
	// -Y
	b.AddQuad(xf(-hx, y0, -hz), xf(hx, y0, -hz), xf(hx, y0, hz), xf(-hx, y0, hz), [3]float64{0, -1, 0})
	// +Z
	b.AddQuad(xf(-hx, y0, hz), xf(hx, y0, hz), xf(hx, y1, hz), xf(-hx, y1, hz), nxf(0, 0, 1))
	// -Z
	b.AddQuad(xf(hx, y0, -hz), xf(-hx, y0, -hz), xf(-hx, y1, -hz), xf(hx, y1, -hz), nxf(0, 0, -1))
	// +X
	b.AddQuad(xf(hx, y0, hz), xf(hx, y0, -hz), xf(hx, y1, -hz), xf(hx, y1, hz), nxf(1, 0, 0))
	// -X
	b.AddQuad(xf(-hx, y0, -hz), xf(-hx, y0, hz), xf(-hx, y1, hz), xf(-hx, y1, -hz), nxf(-1, 0, 0))
}

// addSlantedBoxX emits a box spanning [x0, x1] whose bottom rests at yBot and tilts around X by tiltRad.
func (b *indMeshBuilder) addSlantedBoxX(x0, x1, cz, yBot, height, depth, tiltRad float64) {
	if x1 <= x0+1e-7 || height <= 1e-7 || depth <= 1e-7 {
		return
	}
	hd := depth * 0.5
	c, s := math.Cos(tiltRad), math.Sin(tiltRad)
	xf := func(x, ly, lz float64) [3]float64 {
		return [3]float64{
			x,
			yBot + ly*c - lz*s,
			cz + ly*s + lz*c,
		}
	}
	nxf := func(nx, ny, nz float64) [3]float64 {
		return [3]float64{nx, ny*c - nz*s, ny*s + nz*c}
	}
	b.AddQuad(xf(x0, height, hd), xf(x1, height, hd), xf(x1, height, -hd), xf(x0, height, -hd), nxf(0, 1, 0))
	b.AddQuad(xf(x0, 0, -hd), xf(x1, 0, -hd), xf(x1, 0, hd), xf(x0, 0, hd), nxf(0, -1, 0))
	b.AddQuad(xf(x0, 0, hd), xf(x1, 0, hd), xf(x1, height, hd), xf(x0, height, hd), nxf(0, 0, 1))
	b.AddQuad(xf(x1, 0, -hd), xf(x0, 0, -hd), xf(x0, height, -hd), xf(x1, height, -hd), nxf(0, 0, -1))
	b.AddQuad(xf(x1, 0, hd), xf(x1, 0, -hd), xf(x1, height, -hd), xf(x1, height, hd), [3]float64{1, 0, 0})
	b.AddQuad(xf(x0, 0, -hd), xf(x0, 0, hd), xf(x0, height, hd), xf(x0, height, -hd), [3]float64{-1, 0, 0})
}

// addCylinderY emits a closed vertical cylinder or frustum along Y from y0 (rBot) to y1 (rTop).
func (b *indMeshBuilder) AddCylinderY(cx, cz, y0, y1, rBot, rTop float64, segs int) {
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

// addDome emits an ellipsoidal dome cap rising from yBase to yBase+height with base radius r.
func (b *indMeshBuilder) AddDome(cx, cz, yBase, r, height float64, segs, rings int) {
	if r <= 1e-7 || height <= 1e-7 || segs < 3 || rings < 2 {
		return
	}
	for ri := range rings {
		t0 := float64(ri) / float64(rings) * (math.Pi * 0.5)
		t1 := float64(ri+1) / float64(rings) * (math.Pi * 0.5)
		r0, y0 := r*math.Cos(t0), yBase+height*math.Sin(t0)
		r1, y1 := r*math.Cos(t1), yBase+height*math.Sin(t1)
		if ri == rings-1 {
			r1 = 0
		}
		b.AddCylinderY(cx, cz, y0, y1, r0, r1, segs)
	}
}

// addStrut emits a closed cylindrical tube/pipe/strut between arbitrary 3D points p0 and p1.
func (b *indMeshBuilder) AddStrut(p0, p1 [3]float64, r float64, segs int) {
	if r <= 1e-7 || segs < 3 {
		return
	}
	axis := indSub3(p1, p0)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length <= 1e-7 {
		return
	}
	dir := indScale3(axis, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := indNormalize3(indCross3(up, dir))
	v := indNormalize3(indCross3(dir, u))

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		off0 := indAdd3(indScale3(u, r*math.Cos(a0)), indScale3(v, r*math.Sin(a0)))
		off1 := indAdd3(indScale3(u, r*math.Cos(a1)), indScale3(v, r*math.Sin(a1)))
		nSide := indNormalize3(indAdd3(indScale3(u, math.Cos(am)), indScale3(v, math.Sin(am))))

		q0 := indAdd3(p0, off0)
		q1 := indAdd3(p0, off1)
		q2 := indAdd3(p1, off1)
		q3 := indAdd3(p1, off0)
		b.AddQuad(q0, q1, q2, q3, nSide)

		b.AddTri(p0, q1, q0, indScale3(dir, -1))
		b.AddTri(p1, q3, q2, dir)
	}
}

// addTorus emits a closed torus ring centered at center, lying in the plane perpendicular to axis,
// with major radius majorR and tube radius minorR. Used for valve handwheels and cage hoops.
func (b *indMeshBuilder) AddTorus(center, axis [3]float64, majorR, minorR float64, majSegs, minSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 || majSegs < 6 || minSegs < 4 {
		return
	}
	dir := indNormalize3(axis)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u := indNormalize3(indCross3(ref, dir))
	v := indNormalize3(indCross3(dir, u))

	ringPt := func(i, j int) ([3]float64, [3]float64) {
		theta := 2.0 * math.Pi * float64(i) / float64(majSegs)
		phi := 2.0 * math.Pi * float64(j) / float64(minSegs)
		radDir := indAdd3(indScale3(u, math.Cos(theta)), indScale3(v, math.Sin(theta)))
		ringCenter := indAdd3(center, indScale3(radDir, majorR))
		n := indAdd3(indScale3(radDir, math.Cos(phi)), indScale3(dir, math.Sin(phi)))
		p := indAdd3(ringCenter, indScale3(n, minorR))
		return p, n
	}

	for i := range majSegs {
		for j := range minSegs {
			p00, n00 := ringPt(i, j)
			p10, n10 := ringPt(i+1, j)
			p11, n11 := ringPt(i+1, j+1)
			p01, n01 := ringPt(i, j+1)
			nm := indNormalize3([3]float64{
				n00[0] + n10[0] + n11[0] + n01[0],
				n00[1] + n10[1] + n11[1] + n01[1],
				n00[2] + n10[2] + n11[2] + n01[2],
			})
			b.AddQuad(p00, p10, p11, p01, nm)
		}
	}
}

// addPipeElbow emits a smooth 90-degree bent pipe elbow centered at bendCenter,
// sweeping from startDir to endDir with bend radius bendR and pipe radius pipeR.
func (b *indMeshBuilder) addPipeElbow(bendCenter, startDir, endDir [3]float64, bendR, pipeR float64, arcSegs, tubeSegs int) {
	if bendR <= 1e-6 || pipeR <= 1e-6 || arcSegs < 2 || tubeSegs < 4 {
		return
	}
	u := indNormalize3(startDir)
	v := indNormalize3(endDir)
	for i := range arcSegs {
		a0 := (math.Pi * 0.5) * float64(i) / float64(arcSegs)
		a1 := (math.Pi * 0.5) * float64(i+1) / float64(arcSegs)
		p0 := indAdd3(bendCenter, indAdd3(indScale3(u, bendR*math.Cos(a0)), indScale3(v, bendR*math.Sin(a0))))
		p1 := indAdd3(bendCenter, indAdd3(indScale3(u, bendR*math.Cos(a1)), indScale3(v, bendR*math.Sin(a1))))
		b.AddStrut(p0, p1, pipeR, tubeSegs)
	}
}

type indBuilders struct {
	paintedSteel    indMeshBuilder
	galvanizedMetal indMeshBuilder
	rustedIron      indMeshBuilder
	hazardYellow    indMeshBuilder
	hazardBlack     indMeshBuilder
	timberPlanks    indMeshBuilder
	darkRubber      indMeshBuilder
	pipeRed         indMeshBuilder
	pipeBlue        indMeshBuilder
	pipeGreen       indMeshBuilder
	gaugeGlass      indMeshBuilder
	indicatorRed    indMeshBuilder
	indicatorAmber  indMeshBuilder
	indicatorGreen  indMeshBuilder
}

// BuildIndustrial generates a deterministic, ground-aligned (Y=0) procedural industrial
// factory, refinery, scaffolding, pipeline, or machinery prop with distinct PBR materials,
// clean UVs, unit normals, and glTF tangents.
func BuildIndustrial(spec IndustrialSpec) (*sceneclothedit1.Scene, IndustrialStats, error) {
	norm, err := indResolveSpec(spec)
	if err != nil {
		return nil, IndustrialStats{}, err
	}

	rng := newIndRNG(norm.seed)
	var ib indBuilders

	switch norm.assetType {
	case IndustrialTypeScaffolding:
		indBuildScaffolding(&ib, norm.width, norm.depth, norm.height, norm.tiers, rng)
	case IndustrialTypeStorageTank:
		indBuildStorageTank(&ib, norm.width, norm.depth, norm.height, rng)
	case IndustrialTypeGenerator:
		indBuildGenerator(&ib, norm.width, norm.depth, norm.height, rng)
	case IndustrialTypeConveyor:
		indBuildConveyor(&ib, norm.width, norm.depth, norm.height, rng)
	case IndustrialTypePipeRack:
		indBuildPipeRack(&ib, norm.width, norm.depth, norm.height, norm.tiers, rng)
	case IndustrialTypeSilo:
		indBuildSilo(&ib, norm.width, norm.depth, norm.height, rng)
	case IndustrialTypePalletStack:
		indBuildPalletStack(&ib, norm.width, norm.depth, norm.height, norm.tiers, rng)
	case IndustrialTypeControlPanel:
		indBuildControlPanel(&ib, norm.width, norm.depth, norm.height, rng)
	}

	type slotSpec struct {
		name    string
		builder *indMeshBuilder
		mat     indMatDef
	}
	pal := norm.palette
	slots := []slotSpec{
		{name: "painted_steel", builder: &ib.paintedSteel, mat: pal.paintedSteel},
		{name: "galvanized_metal", builder: &ib.galvanizedMetal, mat: pal.galvanizedMetal},
		{name: "rusted_iron", builder: &ib.rustedIron, mat: pal.rustedIron},
		{name: "hazard_yellow", builder: &ib.hazardYellow, mat: pal.hazardYellow},
		{name: "hazard_black", builder: &ib.hazardBlack, mat: pal.hazardBlack},
		{name: "timber_planks", builder: &ib.timberPlanks, mat: pal.timberPlanks},
		{name: "dark_rubber", builder: &ib.darkRubber, mat: pal.darkRubber},
		{name: "pipe_red", builder: &ib.pipeRed, mat: pal.pipeRed},
		{name: "pipe_blue", builder: &ib.pipeBlue, mat: pal.pipeBlue},
		{name: "pipe_green", builder: &ib.pipeGreen, mat: pal.pipeGreen},
		{name: "gauge_glass", builder: &ib.gaugeGlass, mat: pal.gaugeGlass},
		{name: "indicator_red", builder: &ib.indicatorRed, mat: pal.indicatorRed},
		{name: "indicator_amber", builder: &ib.indicatorAmber, mat: pal.indicatorAmber},
		{name: "indicator_green", builder: &ib.indicatorGreen, mat: pal.indicatorGreen},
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
			return nil, IndustrialStats{}, fmt.Errorf("scene: industrial %s %s tangents: %w", norm.assetType, sl.name, err)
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
		return nil, IndustrialStats{}, fmt.Errorf("scene: industrial %q produced no geometry", norm.assetType)
	}

	nodeName := "industrial_" + strings.ReplaceAll(norm.assetType, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, IndustrialStats{}, err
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
	stats := IndustrialStats{
		Type:        norm.assetType,
		Width:       bounds.Max[0] - bounds.Min[0],
		Depth:       bounds.Max[2] - bounds.Min[2],
		Height:      bounds.Max[1] - bounds.Min[1],
		Tiers:       norm.tiers,
		Weathered:   norm.weathered,
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasTangents: hasTangents,
	}
	return sc, stats, nil
}

// BuildIndustrialSceneDoc constructs and validates a companion NSGo Game v4 .scene.yaml
// showcasing the generated industrial asset with industrial three-point lighting and 3/4 framing.
func BuildIndustrialSceneDoc(stats IndustrialStats, modelPath string) (*sceneformat.SceneDoc, []byte, error) {
	if strings.TrimSpace(modelPath) == "" {
		return nil, nil, fmt.Errorf("scene: industrial scene model path cannot be empty")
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

	// Primary 3/4 industrial hero camera.
	camDist := radius * 2.75
	camX := cx + camDist*0.68
	camY := cy + radius*0.62
	camZ := cz + camDist*0.74
	camPitch, camYaw := LookAtEuler(camX, camY, camZ, cx, cy, cz)

	// Secondary elevated overview camera.
	ovX := cx - camDist*0.72
	ovY := cy + radius*1.35
	ovZ := cz - camDist*0.68
	ovPitch, ovYaw := LookAtEuler(ovX, ovY, ovZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(math.Max(200, camDist*15))

	// Industrial lighting: warm high-bay sodium key, cool steel fill, crisp rim.
	keyInt := float32(2.8)
	fillInt := float32(1.1)
	rimInt := float32(1.4)
	ambInt := float32(0.35)
	iblInt := float32(0.65)
	expVal := float32(1.0)

	keyPos := [3]float64{cx + radius*3.2, cy + radius*4.2, cz + radius*2.4}
	keyPitch, keyYaw := LookAtEuler(keyPos[0], keyPos[1], keyPos[2], cx, cy, cz)

	fillPos := [3]float64{cx - radius*3.5, cy + radius*2.0, cz + radius*2.8}
	fillPitch, fillYaw := LookAtEuler(fillPos[0], fillPos[1], fillPos[2], cx, cy, cz)

	rimPos := [3]float64{cx - radius*1.8, cy + radius*3.4, cz - radius*3.6}
	rimPitch, rimYaw := LookAtEuler(rimPos[0], rimPos[1], rimPos[2], cx, cy, cz)

	assetID := "industrial_" + strings.ReplaceAll(stats.Type, "-", "_")
	title := "Industrial " + strings.ToUpper(stats.Type[:1]) + stats.Type[1:] + " Showcase"

	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    title,
		Environment: &sceneformat.EnvironmentDoc{
			Sky: &sceneformat.SkyDoc{
				Kind:    sceneformat.SkyGradient,
				Zenith:  "#232b36",
				Horizon: "#5e6873",
				Ground:  "#2b2824",
			},
			AmbientColor:     "#8a98a8",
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
						Name: "Hero Camera",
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
						Name: "Overview Camera",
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
						ID:   "key_light",
						Name: "High-Bay Key Light",
						X:    RoundF32Signed(keyPos[0]),
						Y:    RoundF32Signed(keyPos[1]),
						PosZ: RoundF32Signed(keyPos[2]),
						RotX: RoundF32Signed(keyPitch),
						RotY: RoundF32Signed(keyYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     "#ffe2b8",
							Intensity: &keyInt,
							Shadows:   true,
							Shadow: sceneformat.ShadowSettings{
								MaxDistance: float32(math.Ceil(radius * 12)),
								Softness:    1.5,
							},
						},
					},
					{
						ID:   "fill_light",
						Name: "Steel Yard Fill",
						X:    RoundF32Signed(fillPos[0]),
						Y:    RoundF32Signed(fillPos[1]),
						PosZ: RoundF32Signed(fillPos[2]),
						RotX: RoundF32Signed(fillPitch),
						RotY: RoundF32Signed(fillYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     "#9bb8d8",
							Intensity: &fillInt,
						},
					},
					{
						ID:   "rim_light",
						Name: "Rim Light",
						X:    RoundF32Signed(rimPos[0]),
						Y:    RoundF32Signed(rimPos[1]),
						PosZ: RoundF32Signed(rimPos[2]),
						RotX: RoundF32Signed(rimPitch),
						RotY: RoundF32Signed(rimYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     "#ffd2a0",
							Intensity: &rimInt,
						},
					},
					{
						ID:     assetID,
						Name:   title,
						Groups: []string{"industrial", stats.Type},
						Model:  modelPath,
					},
				},
			},
		},
	}

	if err := sceneformat.Validate(doc); err != nil {
		return nil, nil, fmt.Errorf("scene: validate industrial scene: %w", err)
	}
	encoded, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, nil, fmt.Errorf("scene: encode industrial scene: %w", err)
	}
	return doc, encoded, nil
}

// indBuildScaffolding builds a multi-tier tubular steel scaffolding tower with base plates,
// vertical standards, ledgers, diagonal cross-braces, plank decks, toe-boards, guardrails,
// and an access ladder.
func indBuildScaffolding(ib *indBuilders, w, d, h float64, tiers int, rng *indRNG) {
	hw, hd := w*0.5, d*0.5
	tubeR := 0.026
	braceR := 0.018
	plateH := 0.025
	guardH := 1.0
	deckTopMax := h - guardH
	if deckTopMax < 0.6 {
		deckTopMax = h * 0.78
		guardH = h - deckTopMax
	}
	tierH := deckTopMax / float64(tiers)

	// Subdivide into multiple bays along X for wider towers.
	bays := max(1, int(math.Round(w/2.6)))
	xs := make([]float64, bays+1)
	for i := 0; i <= bays; i++ {
		xs[i] = -hw + w*float64(i)/float64(bays)
	}
	zs := []float64{-hd, hd}

	// Vertical tubular standards + steel base jack plates resting on Y=0.
	for _, x := range xs {
		for _, z := range zs {
			ib.rustedIron.AddBox(x-0.08, x+0.08, 0, plateH, z-0.08, z+0.08)
			ib.galvanizedMetal.AddCylinderY(x, z, plateH, h, tubeR, tubeR, 10)
			// Coupler sleeves at each tier height.
			for t := 1; t <= tiers; t++ {
				ty := float64(t) * tierH
				ib.rustedIron.AddCylinderY(x, z, ty-0.05, ty+0.05, tubeR*1.45, tubeR*1.45, 8)
			}
		}
	}

	// Ledgers, transoms, diagonal cross-braces, and timber plank decks per tier.
	for t := 1; t <= tiers; t++ {
		yBot := float64(t-1)*tierH + plateH
		yTop := float64(t) * tierH
		if t > 1 {
			yBot = float64(t-1) * tierH
		}

		// Longitudinal ledgers along X (front and back).
		for _, z := range zs {
			ib.galvanizedMetal.AddStrut([3]float64{-hw, yTop, z}, [3]float64{hw, yTop, z}, tubeR*0.92, 8)
		}
		// Transverse transoms along Z at each standard bay.
		for _, x := range xs {
			ib.galvanizedMetal.AddStrut([3]float64{x, yTop, -hd}, [3]float64{x, yTop, hd}, tubeR*0.92, 8)
		}

		// X cross-braces on front and back bays.
		for bi := range bays {
			x0, x1 := xs[bi], xs[bi+1]
			for _, z := range zs {
				zOff := z
				if z > 0 {
					zOff += tubeR * 1.1
				} else {
					zOff -= tubeR * 1.1
				}
				ib.paintedSteel.AddStrut([3]float64{x0, yBot + 0.08, zOff}, [3]float64{x1, yTop - 0.06, zOff}, braceR, 6)
				ib.paintedSteel.AddStrut([3]float64{x1, yBot + 0.08, zOff}, [3]float64{x0, yTop - 0.06, zOff}, braceR, 6)
			}
		}

		// Side end-frame diagonal brace on left and right ends.
		ib.paintedSteel.AddStrut([3]float64{-hw, yBot + 0.08, -hd}, [3]float64{-hw, yTop - 0.06, hd}, braceR, 6)
		ib.paintedSteel.AddStrut([3]float64{hw, yBot + 0.08, hd}, [3]float64{hw, yTop - 0.06, -hd}, braceR, 6)

		// Wooden plank deck resting on transoms.
		plankCount := max(3, int(math.Round((d-0.14)/0.26)))
		usableD := d - 0.14
		plankW := usableD/float64(plankCount) - 0.025
		plankT := 0.045
		for pi := range plankCount {
			pz0 := -usableD*0.5 + float64(pi)*(usableD/float64(plankCount)) + 0.012
			pz1 := pz0 + plankW
			jitter := rng.RangeF(-0.004, 0.004)
			ib.timberPlanks.AddBox(-hw+0.03, hw-0.03, yTop+tubeR, yTop+tubeR+plankT+jitter, pz0, pz1)
		}

		// Hazard-yellow toe-boards around deck perimeter.
		toeH := 0.14
		toeY0 := yTop + tubeR + plankT
		ib.hazardYellow.AddBox(-hw+0.02, hw-0.02, toeY0, toeY0+toeH, -hd-0.015, -hd+0.015)
		ib.hazardYellow.AddBox(-hw+0.02, hw-0.02, toeY0, toeY0+toeH, hd-0.015, hd+0.015)
		ib.hazardYellow.AddBox(-hw-0.015, -hw+0.015, toeY0, toeY0+toeH, -hd+0.02, hd-0.02)
		ib.hazardYellow.AddBox(hw-0.015, hw+0.015, toeY0, toeY0+toeH, -hd+0.02, hd-0.02)

		// Mid-tier safety rail along back (-Z) and top-tier full 4-sided guardrails.
		if t == tiers {
			for _, frac := range []float64{0.52, 0.96} {
				ry := yTop + guardH*frac
				ib.hazardYellow.AddStrut([3]float64{-hw, ry, -hd}, [3]float64{hw, ry, -hd}, tubeR*0.85, 8)
				ib.hazardYellow.AddStrut([3]float64{-hw, ry, hd}, [3]float64{hw, ry, hd}, tubeR*0.85, 8)
				ib.hazardYellow.AddStrut([3]float64{-hw, ry, -hd}, [3]float64{-hw, ry, hd}, tubeR*0.85, 8)
				ib.hazardYellow.AddStrut([3]float64{hw, ry, -hd}, [3]float64{hw, ry, hd}, tubeR*0.85, 8)
			}
		} else {
			ry := yTop + tierH*0.48
			ib.hazardYellow.AddStrut([3]float64{-hw, ry, -hd}, [3]float64{hw, ry, -hd}, tubeR*0.8, 8)
		}
	}

	// External vertical access ladder on +X end face.
	ladX := hw + 0.12
	ladHalfW := min(0.22, hd*0.45)
	ladTop := deckTopMax + guardH*0.85
	ib.galvanizedMetal.AddCylinderY(ladX, -ladHalfW, 0, ladTop, 0.020, 0.020, 8)
	ib.galvanizedMetal.AddCylinderY(ladX, ladHalfW, 0, ladTop, 0.020, 0.020, 8)
	// Ladder standoff brackets to tower.
	for y := 0.8; y < ladTop; y += 1.4 {
		ib.rustedIron.AddStrut([3]float64{hw, y, -ladHalfW}, [3]float64{ladX, y, -ladHalfW}, 0.014, 6)
		ib.rustedIron.AddStrut([3]float64{hw, y, ladHalfW}, [3]float64{ladX, y, ladHalfW}, 0.014, 6)
	}
	// Rungs every 0.30m.
	for ry := 0.28; ry < ladTop-0.12; ry += 0.30 {
		ib.hazardYellow.AddStrut([3]float64{ladX, ry, -ladHalfW}, [3]float64{ladX, ry, ladHalfW}, 0.013, 6)
	}
}

// indBuildStorageTank builds a vertical cylindrical industrial storage tank / pressure vessel
// with domed roof, bolted ring flanges, braced support legs, external caged ladder, and top valve manifold.
func indBuildStorageTank(ib *indBuilders, w, d, h float64, rng *indRNG) {
	tankR := min(w, d) * 0.44
	legH := h * 0.22
	domeH := h * 0.14
	bodyBot := legH
	bodyTop := h - domeH - 0.32
	if bodyTop <= bodyBot+0.5 {
		bodyTop = bodyBot + 0.5
	}

	// 4 or 6 structural support legs with footpads resting on Y=0 and perimeter brace ring.
	legCount := 4
	if tankR > 1.3 {
		legCount = 6
	}
	legRingR := tankR * 0.86
	legR := max(0.055, tankR*0.055)
	legPts := make([][2]float64, legCount)
	for i := range legCount {
		ang := 2.0*math.Pi*float64(i)/float64(legCount) + math.Pi*0.25
		lx, lz := legRingR*math.Cos(ang), legRingR*math.Sin(ang)
		legPts[i] = [2]float64{lx, lz}
		ib.rustedIron.AddBox(lx-legR*1.9, lx+legR*1.9, 0, 0.045, lz-legR*1.9, lz+legR*1.9)
		ib.paintedSteel.AddCylinderY(lx, lz, 0.045, bodyBot+0.25, legR, legR, 10)
	}
	// Horizontal and diagonal braces between legs.
	braceY := legH * 0.48
	for i := range legCount {
		p0 := legPts[i]
		p1 := legPts[(i+1)%legCount]
		ib.galvanizedMetal.AddStrut([3]float64{p0[0], braceY, p0[1]}, [3]float64{p1[0], braceY, p1[1]}, legR*0.42, 6)
		ib.rustedIron.AddStrut([3]float64{p0[0], 0.08, p0[1]}, [3]float64{p1[0], bodyBot - 0.04, p1[1]}, legR*0.32, 6)
	}

	// Main cylindrical pressure vessel shell + dished bottom skirt.
	ib.paintedSteel.AddCylinderY(0, 0, bodyBot, bodyTop, tankR, tankR, 24)
	ib.rustedIron.AddCylinderY(0, 0, bodyBot-0.14, bodyBot, tankR*0.82, tankR, 20)

	// Bolted ring flanges at bottom, mid, and top seam.
	flangeYs := []float64{bodyBot + 0.04, 0.5 * (bodyBot + bodyTop), bodyTop - 0.04}
	boltCount := 12
	for _, fy := range flangeYs {
		ib.galvanizedMetal.AddCylinderY(0, 0, fy-0.045, fy+0.045, tankR+0.075, tankR+0.075, 24)
		for bi := range boltCount {
			ba := 2.0 * math.Pi * float64(bi) / float64(boltCount)
			bx, bz := (tankR+0.045)*math.Cos(ba), (tankR+0.045)*math.Sin(ba)
			ib.rustedIron.AddCylinderY(bx, bz, fy-0.065, fy+0.065, 0.018, 0.018, 6)
		}
	}

	// Domed roof cap.
	ib.paintedSteel.AddDome(0, 0, bodyTop, tankR, domeH, 24, 6)

	// Top circular safety handrail around roof perimeter.
	railY := bodyTop + domeH*0.55
	railR := tankR * 0.88
	ib.hazardYellow.AddTorus([3]float64{0, railY + 0.35, 0}, [3]float64{0, 1, 0}, railR, 0.020, 24, 6)
	for i := range 8 {
		ang := 2.0 * math.Pi * float64(i) / 8.0
		px, pz := railR*math.Cos(ang), railR*math.Sin(ang)
		ib.hazardYellow.AddCylinderY(px, pz, bodyTop+domeH*0.25, railY+0.35, 0.018, 0.018, 6)
	}

	// Top valve manifold and pressure relief assembly.
	topY := bodyTop + domeH
	ib.galvanizedMetal.AddCylinderY(0, 0, topY-0.05, topY+0.26, tankR*0.18, tankR*0.18, 12)
	ib.rustedIron.AddCylinderY(0, 0, topY+0.24, topY+0.29, tankR*0.23, tankR*0.23, 12)
	// Outlet manifold pipe + valve wheel.
	pipeY := topY + 0.16
	ib.pipeRed.AddStrut([3]float64{0, pipeY, 0}, [3]float64{-tankR * 0.55, pipeY, 0}, 0.055, 10)
	ib.galvanizedMetal.AddCylinderY(-tankR*0.32, 0, pipeY+0.04, pipeY+0.20, 0.022, 0.022, 8)
	ib.hazardYellow.AddTorus([3]float64{-tankR * 0.32, pipeY + 0.21, 0}, [3]float64{0, 1, 0}, 0.11, 0.016, 12, 6)

	// Lower side drain pipe with flange and valve on -X side.
	drainY := bodyBot + 0.32
	ib.pipeBlue.AddStrut([3]float64{-tankR * 0.95, drainY, 0}, [3]float64{-tankR - 0.38, drainY, 0}, 0.06, 10)
	ib.galvanizedMetal.AddStrut([3]float64{-tankR - 0.36, drainY, 0}, [3]float64{-tankR - 0.41, drainY, 0}, 0.10, 10)
	ib.hazardYellow.AddTorus([3]float64{-tankR - 0.22, drainY + 0.16, 0}, [3]float64{0, 1, 0}, 0.09, 0.014, 10, 6)

	// External vertical caged ladder on +X side.
	ladX := tankR + 0.16
	ladHalfW := 0.20
	ladTop := bodyTop + domeH*0.55 + 0.35
	ib.galvanizedMetal.AddCylinderY(ladX, -ladHalfW, 0, ladTop, 0.018, 0.018, 8)
	ib.galvanizedMetal.AddCylinderY(ladX, ladHalfW, 0, ladTop, 0.018, 0.018, 8)
	for ry := 0.30; ry < ladTop-0.15; ry += 0.30 {
		ib.hazardYellow.AddStrut([3]float64{ladX, ry, -ladHalfW}, [3]float64{ladX, ry, ladHalfW}, 0.012, 6)
	}
	// Safety cage hoops above 1.8m.
	cageR := 0.32
	cageCX := ladX + cageR*0.65
	for cy := max(1.6, bodyBot+0.6); cy < ladTop-0.1; cy += 0.72 {
		ib.galvanizedMetal.AddTorus([3]float64{cageCX, cy, 0}, [3]float64{0, 1, 0}, cageR, 0.013, 14, 6)
	}
	// Vertical cage straps.
	for _, ang := range []float64{-0.7, 0, 0.7} {
		sx := cageCX + cageR*math.Cos(ang)
		sz := cageR * math.Sin(ang)
		ib.galvanizedMetal.AddCylinderY(sx, sz, max(1.6, bodyBot+0.6), ladTop-0.1, 0.011, 0.011, 6)
	}
	// Subtle seeded hazard stripe band around lower tank.
	bandY := bodyBot + (bodyTop-bodyBot)*rng.RangeF(0.22, 0.30)
	ib.hazardYellow.AddCylinderY(0, 0, bandY, bandY+0.12, tankR+0.008, tankR+0.008, 24)
}

// indBuildGenerator builds a heavy diesel/turbine power generator unit on a steel skid frame
// with engine housing, radiator grille, exhaust muffler stack, control box, and side vents.
func indBuildGenerator(ib *indBuilders, w, d, h float64, rng *indRNG) {
	hw, hd := w*0.5, d*0.5
	padH := 0.04
	skidH := 0.16
	bodyY0 := padH + skidH
	bodyY1 := h * 0.76
	if bodyY1 <= bodyY0+0.4 {
		bodyY1 = bodyY0 + 0.4
	}

	// Anti-vibration rubber feet resting on Y=0.
	for _, sx := range []float64{-hw + 0.16, 0, hw - 0.16} {
		for _, sz := range []float64{-hd + 0.10, hd - 0.10} {
			ib.darkRubber.AddBox(sx-0.10, sx+0.10, 0, padH, sz-0.08, sz+0.08)
		}
	}

	// Heavy welded steel skid frame rails & crossmembers.
	railW := 0.10
	ib.hazardBlack.AddBox(-hw, hw, padH, bodyY0, -hd, -hd+railW)
	ib.hazardBlack.AddBox(-hw, hw, padH, bodyY0, hd-railW, hd)
	for _, cx := range []float64{-hw + 0.06, -hw * 0.35, hw * 0.35, hw - 0.06} {
		ib.rustedIron.AddBox(cx-0.06, cx+0.06, padH+0.02, bodyY0, -hd+railW, hd-railW)
	}
	// Hazard yellow bumper strips on skid ends.
	ib.hazardYellow.AddBox(-hw-0.02, -hw, padH+0.02, bodyY0-0.02, -hd, hd)
	ib.hazardYellow.AddBox(hw, hw+0.02, padH+0.02, bodyY0-0.02, -hd, hd)

	// Main generator engine block & acoustic canopy housing.
	bodyW := w * 0.92
	bodyD := d * 0.88
	bhw, bhd := bodyW*0.5, bodyD*0.5
	ib.paintedSteel.AddBox(-bhw, bhw, bodyY0, bodyY1, -bhd, bhd)
	// Slightly stepped roof cap.
	roofY1 := bodyY1 + 0.08
	ib.paintedSteel.AddBox(-bhw+0.05, bhw-0.05, bodyY1, roofY1, -bhd+0.05, bhd-0.05)

	// Corner lifting lugs on top of canopy.
	for _, lx := range []float64{-bhw + 0.18, bhw - 0.18} {
		for _, lz := range []float64{-bhd + 0.14, bhd - 0.14} {
			ib.hazardYellow.AddBox(lx-0.04, lx+0.04, roofY1, roofY1+0.09, lz-0.02, lz+0.02)
		}
	}

	// Front (+X) radiator grille housing & horizontal louver slats.
	grilleY0 := bodyY0 + (bodyY1-bodyY0)*0.16
	grilleY1 := bodyY1 - (bodyY1-bodyY0)*0.14
	grilleZ := bhd * 0.74
	ib.hazardBlack.AddBox(bhw, bhw+0.05, grilleY0, grilleY1, -grilleZ, grilleZ)
	slatCount := 8
	for si := range slatCount {
		sy := grilleY0 + (grilleY1-grilleY0)*float64(si+1)/float64(slatCount+1)
		ib.galvanizedMetal.AddBox(bhw+0.04, bhw+0.068, sy-0.014, sy+0.014, -grilleZ+0.04, grilleZ-0.04)
	}

	// Side ventilation louvers & service access doors on both -Z and +Z faces.
	ventCount := 3
	for vi := range ventCount {
		vx0 := -bhw*0.72 + float64(vi)*(bodyW*0.25)
		vx1 := vx0 + bodyW*0.18
		vy0 := bodyY0 + (bodyY1-bodyY0)*0.22
		vy1 := bodyY1 - (bodyY1-bodyY0)*0.18
		for _, side := range []float64{-1, 1} {
			zOuter := side * bhd
			zIn := side * (bhd + 0.025)
			zMin, zMax := min(zOuter, zIn), max(zOuter, zIn)
			ib.hazardBlack.AddBox(vx0, vx1, vy0, vy1, zMin, zMax)
			for li := range 5 {
				ly := vy0 + (vy1-vy0)*float64(li+1)/6.0
				ib.galvanizedMetal.AddBox(vx0+0.02, vx1-0.02, ly-0.01, ly+0.01, zMin-0.006, zMax+0.006)
			}
		}
	}

	// Exhaust muffler cylinder & vertical rain-cap stack on top.
	mufY := roofY1 + 0.14
	mufR := min(0.14, d*0.11)
	mufX0 := -bhw * 0.52
	mufX1 := bhw * 0.24
	ib.rustedIron.AddStrut([3]float64{mufX0, mufY, 0}, [3]float64{mufX1, mufY, 0}, mufR, 14)
	// Mounting brackets for muffler.
	ib.galvanizedMetal.AddBox(mufX0+0.12, mufX0+0.18, roofY1, mufY, -0.05, 0.05)
	ib.galvanizedMetal.AddBox(mufX1-0.18, mufX1-0.12, roofY1, mufY, -0.05, 0.05)
	// Vertical exhaust stack rising to total height h.
	stackX := mufX0 + 0.16 + rng.RangeF(-0.04, 0.04)
	stackTop := max(h, mufY+0.35)
	ib.rustedIron.AddCylinderY(stackX, 0, mufY, stackTop-0.04, mufR*0.42, mufR*0.42, 12)
	ib.galvanizedMetal.AddCylinderY(stackX, 0, stackTop-0.04, stackTop, mufR*0.58, mufR*0.48, 12)

	// Rear (-X) electrical control box with display screen and E-stop button.
	cbW := 0.16
	cbD := bhd * 1.15
	cbY0 := bodyY0 + (bodyY1-bodyY0)*0.24
	cbY1 := bodyY1 - (bodyY1-bodyY0)*0.12
	ib.hazardYellow.AddBox(-bhw-cbW, -bhw, cbY0, cbY1, -cbD*0.5, cbD*0.5)
	ib.hazardBlack.AddBox(-bhw-cbW-0.02, -bhw-cbW, cbY0+0.06, cbY1-0.06, -cbD*0.38, cbD*0.38)
	ib.gaugeGlass.AddBox(-bhw-cbW-0.03, -bhw-cbW-0.015, cbY0+(cbY1-cbY0)*0.48, cbY1-0.10, -cbD*0.26, cbD*0.26)
	ib.pipeRed.AddStrut([3]float64{-bhw - cbW - 0.02, cbY0 + 0.14, cbD * 0.18}, [3]float64{-bhw - cbW - 0.065, cbY0 + 0.14, cbD * 0.18}, 0.032, 10)
	ib.indicatorGreen.AddStrut([3]float64{-bhw - cbW - 0.02, cbY0 + 0.14, -cbD * 0.18}, [3]float64{-bhw - cbW - 0.045, cbY0 + 0.14, -cbD * 0.18}, 0.018, 8)
}

// indBuildConveyor builds an elevated industrial belt conveyor section with side truss rails,
// support legs, drive/idler roller drums, dark rubber belt surface, and side guard rails.
func indBuildConveyor(ib *indBuilders, w, d, h float64, rng *indRNG) {
	hw, hd := w*0.5, d*0.5
	drumR := min(0.14, h*0.14)
	beltYTop := h - 0.16
	if beltYTop < drumR*2+0.25 {
		beltYTop = h * 0.84
	}
	beltYCenter := beltYTop - drumR
	beltHalfZ := hd * 0.78

	// Support leg frames along X resting on Y=0.
	legPairs := max(2, int(math.Round(w/1.9))+1)
	legR := 0.032
	for i := range legPairs {
		t := float64(i) / float64(legPairs-1)
		lx := -hw*0.84 + (w*0.84)*t
		for _, side := range []float64{-1, 1} {
			lz := side * (hd * 0.88)
			ib.rustedIron.AddBox(lx-0.075, lx+0.075, 0, 0.03, lz-0.075, lz+0.075)
			ib.paintedSteel.AddBox(lx-legR, lx+legR, 0.03, beltYCenter-drumR*0.4, lz-legR, lz+legR)
		}
		// Horizontal leg cross-bar.
		ib.paintedSteel.AddBox(lx-0.025, lx+0.025, beltYCenter*0.38, beltYCenter*0.38+0.05, -hd*0.88, hd*0.88)
	}
	// Longitudinal diagonal brace between end leg pairs.
	if legPairs >= 2 {
		x0 := -hw * 0.84
		x1 := -hw*0.84 + (w*0.84)/float64(legPairs-1)
		ib.galvanizedMetal.AddStrut([3]float64{x0, 0.15, -hd * 0.88}, [3]float64{x1, beltYCenter - drumR, -hd * 0.88}, 0.018, 6)
		ib.galvanizedMetal.AddStrut([3]float64{x0, 0.15, hd * 0.88}, [3]float64{x1, beltYCenter - drumR, hd * 0.88}, 0.018, 6)
	}

	// Side truss rails along both -Z and +Z sides.
	railBot := beltYCenter - drumR*1.15
	railTop := beltYTop - 0.01
	trussBays := max(4, int(math.Round(w/0.55)))
	for _, side := range []float64{-1, 1} {
		rz := side * (hd * 0.88)
		ib.paintedSteel.AddBox(-hw+drumR*0.6, hw-drumR*0.6, railBot, railBot+0.05, rz-0.03, rz+0.03)
		ib.paintedSteel.AddBox(-hw+drumR*0.6, hw-drumR*0.6, railTop-0.05, railTop, rz-0.03, rz+0.03)
		for bi := range trussBays {
			bx0 := -hw + drumR*0.6 + (w-drumR*1.2)*float64(bi)/float64(trussBays)
			bx1 := -hw + drumR*0.6 + (w-drumR*1.2)*float64(bi+1)/float64(trussBays)
			if bi%2 == 0 {
				ib.paintedSteel.AddStrut([3]float64{bx0, railBot + 0.025, rz}, [3]float64{bx1, railTop - 0.025, rz}, 0.016, 6)
			} else {
				ib.paintedSteel.AddStrut([3]float64{bx0, railTop - 0.025, rz}, [3]float64{bx1, railBot + 0.025, rz}, 0.016, 6)
			}
		}
	}

	// End drive and idler roller drums + intermediate support rollers.
	for _, ex := range []float64{-hw + drumR, hw - drumR} {
		ib.galvanizedMetal.AddStrut([3]float64{ex, beltYCenter, -beltHalfZ - 0.04}, [3]float64{ex, beltYCenter, beltHalfZ + 0.04}, drumR*0.92, 16)
		ib.rustedIron.AddStrut([3]float64{ex, beltYCenter, -hd * 0.94}, [3]float64{ex, beltYCenter, hd * 0.94}, drumR*0.32, 10)
	}
	rollerCount := max(3, int(math.Round(w/0.65)))
	for ri := 1; ri < rollerCount; ri++ {
		rx := -hw + drumR + (w-2*drumR)*float64(ri)/float64(rollerCount)
		ib.galvanizedMetal.AddStrut([3]float64{rx, beltYCenter - drumR*0.55, -beltHalfZ}, [3]float64{rx, beltYCenter - drumR*0.55, beltHalfZ}, drumR*0.36, 10)
	}

	// Dark rubber conveyor belt (top run, bottom return run, end wraps, and grip cleats).
	beltT := 0.026
	ib.darkRubber.AddBox(-hw+drumR, hw-drumR, beltYTop-beltT, beltYTop, -beltHalfZ, beltHalfZ)
	ib.darkRubber.AddBox(-hw+drumR, hw-drumR, beltYCenter-drumR, beltYCenter-drumR+beltT, -beltHalfZ, beltHalfZ)
	ib.darkRubber.AddStrut([3]float64{-hw + drumR, beltYCenter, -beltHalfZ}, [3]float64{-hw + drumR, beltYCenter, beltHalfZ}, drumR, 14)
	ib.darkRubber.AddStrut([3]float64{hw - drumR, beltYCenter, -beltHalfZ}, [3]float64{hw - drumR, beltYCenter, beltHalfZ}, drumR, 14)

	cleatCount := max(5, int(math.Round(w/0.38)))
	cleatOffset := rng.RangeF(0.0, 0.15)
	for ci := range cleatCount {
		cx := -hw + drumR + 0.12 + cleatOffset + (w-2*drumR-0.28)*float64(ci)/float64(cleatCount)
		if cx > hw-drumR-0.08 {
			continue
		}
		ib.hazardBlack.AddBox(cx-0.015, cx+0.015, beltYTop, beltYTop+0.014, -beltHalfZ+0.03, beltHalfZ-0.03)
	}

	// Side safety guard rails in hazard yellow.
	guardTop := h
	for _, side := range []float64{-1, 1} {
		gz := side * (beltHalfZ + 0.055)
		ib.hazardYellow.AddBox(-hw+drumR*0.5, hw-drumR*0.5, beltYTop+0.02, guardTop, gz-0.018, gz+0.018)
	}

	// Side-mounted electric drive motor + gearbox on +X / +Z corner.
	motorX := hw - drumR - 0.18
	ib.hazardYellow.AddStrut([3]float64{motorX - 0.16, beltYCenter - 0.04, hd * 0.92}, [3]float64{motorX + 0.16, beltYCenter - 0.04, hd * 0.92}, 0.11, 12)
	ib.hazardBlack.AddBox(motorX-0.09, motorX+0.09, beltYCenter-0.14, beltYCenter+0.08, hd*0.82, hd*0.98)
}

// indBuildPipeRack builds a modular steel H-frame pipe rack carrying multi-diameter
// color-coded industrial pipes with bolted flanges, 90-degree elbows, and valve handwheels.
func indBuildPipeRack(ib *indBuilders, w, d, h float64, tiers int, rng *indRNG) {
	hw, hd := w*0.5, d*0.5
	bents := max(2, int(math.Round(w/2.2))+1)
	colW := 0.11
	beamH := 0.11

	// Steel H-frame bents along X resting on Y=0.
	bentXs := make([]float64, bents)
	for i := range bents {
		bx := -hw*0.84 + (w*0.84)*float64(i)/float64(bents-1)
		bentXs[i] = bx
		for _, side := range []float64{-1, 1} {
			bz := side * (hd - colW*0.6)
			ib.rustedIron.AddBox(bx-colW*1.1, bx+colW*1.1, 0, 0.04, bz-colW*1.1, bz+colW*1.1)
			ib.paintedSteel.AddBox(bx-colW*0.5, bx+colW*0.5, 0.04, h, bz-colW*0.5, bz+colW*0.5)
		}
		// Tier cross-beams.
		for t := range tiers {
			by := h - 0.22 - float64(t)*(h*0.44/float64(max(1, tiers)))
			if tiers == 1 {
				by = h - 0.24
			}
			ib.paintedSteel.AddBox(bx-colW*0.45, bx+colW*0.45, by-beamH, by, -hd+colW*0.1, hd-colW*0.1)
		}
	}

	// Longitudinal tie-beams & diagonal sway braces between bents.
	for i := 0; i < bents-1; i++ {
		x0, x1 := bentXs[i], bentXs[i+1]
		for _, side := range []float64{-1, 1} {
			bz := side * (hd - colW*0.6)
			ib.galvanizedMetal.AddBox(x0, x1, h-0.14, h-0.06, bz-0.035, bz+0.035)
			if i == 0 {
				ib.rustedIron.AddStrut([3]float64{x0, 0.12, bz}, [3]float64{x1, h - 0.18, bz}, 0.022, 6)
			}
		}
	}

	// Multi-diameter color-coded industrial pipes on each tier.
	pipeBuilders := []*indMeshBuilder{&ib.pipeRed, &ib.pipeBlue, &ib.pipeGreen, &ib.galvanizedMetal}
	for t := range tiers {
		by := h - 0.22 - float64(t)*(h*0.44/float64(max(1, tiers)))
		if tiers == 1 {
			by = h - 0.24
		}
		pipeCount := max(2, min(4, int(math.Round(d/0.42))))
		usableZ := d - colW*2.6
		for pi := range pipeCount {
			frac := 0.5
			if pipeCount > 1 {
				frac = float64(pi) / float64(pipeCount-1)
			}
			pz := -usableZ*0.5 + usableZ*frac
			pr := 0.062 + 0.018*float64((pi+t)%3)
			py := by + pr + 0.01
			pb := pipeBuilders[(pi+t+rng.IntN(2))%len(pipeBuilders)]

			// Main straight pipe run.
			xStart := -hw
			xEnd := hw
			if pi == 0 && t == 0 {
				// Leave room for 90-degree vertical drop elbow on +X end.
				xEnd = hw - 0.28
			}
			pb.AddStrut([3]float64{xStart, py, pz}, [3]float64{xEnd, py, pz}, pr, 12)

			// Pipe flanges at regular intervals.
			for fi := range 3 {
				fx := -hw*0.6 + float64(fi)*(w*0.6)
				ib.galvanizedMetal.AddStrut([3]float64{fx - 0.025, py, pz}, [3]float64{fx + 0.025, py, pz}, pr*1.48, 12)
			}

			// Valve body & handwheel on selected pipes.
			if (pi+t)%2 == 0 {
				vx := -hw*0.18 + float64(pi)*0.22
				ib.rustedIron.AddCylinderY(vx, pz, py+pr*0.5, py+pr+0.14, pr*0.32, pr*0.32, 8)
				ib.hazardYellow.AddTorus([3]float64{vx, py + pr + 0.15, pz}, [3]float64{0, 1, 0}, pr*1.55, 0.016, 12, 6)
			}

			// 90-degree elbow and vertical drop pipe on the first pipe of top tier.
			if pi == 0 && t == 0 {
				bendR := 0.22
				bendCenter := [3]float64{xEnd, py - bendR, pz}
				pb.addPipeElbow(bendCenter, [3]float64{0, 1, 0}, [3]float64{1, 0, 0}, bendR, pr, 6, 10)
				dropX := xEnd + bendR
				pb.AddCylinderY(dropX, pz, 0.04, py-bendR, pr, pr, 12)
				ib.rustedIron.AddCylinderY(dropX, pz, 0, 0.05, pr*1.55, pr*1.55, 12)
			}
		}
	}
}

// indBuildSilo builds a tall grain/industrial hopper silo with structural steel legs,
// conical bottom hopper, ribbed cylindrical body, conical cap, and side chute.
func indBuildSilo(ib *indBuilders, w, d, h float64, rng *indRNG) {
	siloR := min(w, d) * 0.44
	hopperBot := h * 0.14
	hopperTop := h * 0.34
	capBot := h * 0.80
	capTop := h - 0.22
	if capBot <= hopperTop+0.6 {
		capBot = hopperTop + 0.6
		capTop = h - 0.16
	}

	// 4 or 6 structural steel support legs from Y=0 up to hopperTop ring beam.
	legCount := 4
	if siloR > 1.25 {
		legCount = 6
	}
	legR := max(0.055, siloR*0.052)
	legRingR := siloR * 0.94
	legPts := make([][2]float64, legCount)
	for i := range legCount {
		ang := 2.0*math.Pi*float64(i)/float64(legCount) + math.Pi*0.25
		lx, lz := legRingR*math.Cos(ang), legRingR*math.Sin(ang)
		legPts[i] = [2]float64{lx, lz}
		ib.rustedIron.AddBox(lx-legR*1.9, lx+legR*1.9, 0, 0.05, lz-legR*1.9, lz+legR*1.9)
		ib.paintedSteel.AddCylinderY(lx, lz, 0.05, hopperTop+0.15, legR, legR, 10)
	}
	// Structural ring beam & cross-braces between legs.
	ib.paintedSteel.AddCylinderY(0, 0, hopperTop-0.12, hopperTop+0.08, siloR+0.06, siloR+0.06, 24)
	for i := range legCount {
		p0 := legPts[i]
		p1 := legPts[(i+1)%legCount]
		ib.rustedIron.AddStrut([3]float64{p0[0], 0.12, p0[1]}, [3]float64{p1[0], hopperTop - 0.12, p1[1]}, legR*0.35, 6)
		ib.rustedIron.AddStrut([3]float64{p1[0], 0.12, p1[1]}, [3]float64{p0[0], hopperTop - 0.12, p0[1]}, legR*0.35, 6)
	}

	// Conical bottom hopper + discharge slide gate.
	gateR := siloR * 0.22
	ib.galvanizedMetal.AddCylinderY(0, 0, hopperBot, hopperTop, gateR, siloR, 24)
	ib.hazardBlack.AddBox(-gateR*1.3, gateR*1.3, hopperBot-0.12, hopperBot+0.02, -gateR*1.3, gateR*1.3)

	// Tall ribbed cylindrical silo body.
	ib.galvanizedMetal.AddCylinderY(0, 0, hopperTop, capBot, siloR, siloR, 24)
	ribCount := max(4, int(math.Round((capBot-hopperTop)/0.52)))
	for ri := 1; ri < ribCount; ri++ {
		ry := hopperTop + (capBot-hopperTop)*float64(ri)/float64(ribCount)
		ib.paintedSteel.AddCylinderY(0, 0, ry-0.028, ry+0.028, siloR+0.042, siloR+0.042, 24)
	}

	// Conical cap roof + top vent cupola + safety rail ring.
	ib.galvanizedMetal.AddCylinderY(0, 0, capBot, capTop, siloR+0.05, siloR*0.18, 24)
	ib.rustedIron.AddCylinderY(0, 0, capTop, h, siloR*0.18, siloR*0.24, 14)
	ib.hazardYellow.AddTorus([3]float64{0, capBot + 0.18, 0}, [3]float64{0, 1, 0}, siloR*0.92, 0.018, 24, 6)

	// Angled side discharge/fill chute on -X side.
	chuteYTop := capBot - (capBot-hopperTop)*rng.RangeF(0.08, 0.16)
	ib.pipeBlue.AddStrut([3]float64{-siloR * 0.85, chuteYTop, 0}, [3]float64{-siloR - 0.42, hopperTop + 0.35, 0}, 0.085, 10)
	ib.galvanizedMetal.AddCylinderY(-siloR-0.42, 0, 0.04, hopperTop+0.38, 0.085, 0.085, 10)
	ib.rustedIron.AddCylinderY(-siloR-0.42, 0, 0, 0.05, 0.13, 0.13, 10)

	// Side access ladder on +X side.
	ladX := siloR + 0.14
	ladHalfW := 0.18
	ib.galvanizedMetal.AddCylinderY(ladX, -ladHalfW, 0, capBot+0.3, 0.016, 0.016, 8)
	ib.galvanizedMetal.AddCylinderY(ladX, ladHalfW, 0, capBot+0.3, 0.016, 0.016, 8)
	for ry := 0.30; ry < capBot+0.2; ry += 0.30 {
		ib.hazardYellow.AddStrut([3]float64{ladX, ry, -ladHalfW}, [3]float64{ladX, ry, ladHalfW}, 0.011, 6)
	}
}

// indBuildPalletStack builds an industrial shipping pallet stack with slatted wooden pallets
// and strapped cargo crates and/or ribbed steel drums stacked across tiers.
func indBuildPalletStack(ib *indBuilders, w, d, h float64, tiers int, rng *indRNG) {
	tierH := h / float64(tiers)
	palletH := min(0.15, tierH*0.24)
	cargoH := tierH - palletH

	addPallet := func(y0, pw, pd, yaw float64) {
		boardT := palletH * 0.24
		stringerH := palletH - 2*boardT
		// Bottom 3 boards.
		for _, fz := range []float64{-0.42, 0, 0.42} {
			cx := -fz * pd * math.Sin(yaw)
			cz := fz * pd * math.Cos(yaw)
			ib.timberPlanks.AddRotatedBoxY(cx, cz, pw, pd*0.14, y0, y0+boardT, yaw)
		}
		// 3 stringer runners along X.
		for _, fz := range []float64{-0.42, 0, 0.42} {
			cx := -fz * pd * math.Sin(yaw)
			cz := fz * pd * math.Cos(yaw)
			ib.timberPlanks.AddRotatedBoxY(cx, cz, pw*0.96, pd*0.10, y0+boardT, y0+boardT+stringerH, yaw)
		}
		// Top 6 slatted deck boards.
		slats := 6
		for si := range slats {
			fz := -0.44 + 0.88*float64(si)/float64(slats-1)
			cx := -fz * pd * math.Sin(yaw)
			cz := fz * pd * math.Cos(yaw)
			ib.timberPlanks.AddRotatedBoxY(cx, cz, pw, pd*0.125, y0+boardT+stringerH, y0+palletH, yaw)
		}
	}

	drumMats := []*indMeshBuilder{&ib.pipeBlue, &ib.pipeRed, &ib.hazardYellow, &ib.rustedIron}

	for t := range tiers {
		yBase := float64(t) * tierH
		yaw := 0.0
		if t > 0 {
			yaw = rng.RangeF(-0.07, 0.07)
		}
		pw := w * (1.0 - 0.02*float64(t))
		pd := d * (1.0 - 0.02*float64(t))
		addPallet(yBase, pw, pd, yaw)

		cargoY0 := yBase + palletH
		cargoY1 := yBase + tierH
		if cargoH <= 0.12 {
			continue
		}

		// Alternate between strapped cargo crates and ribbed 55-gallon steel drums.
		useDrums := (t == tiers-1 && (t+rng.IntN(2))%2 == 1) || (tiers == 1 && rng.IntN(2) == 1)
		if useDrums {
			drumR := min(pw*0.21, pd*0.38)
			offsets := [][2]float64{{-pw * 0.24, -pd * 0.16}, {pw * 0.24, -pd * 0.16}, {0, pd * 0.22}}
			for di, off := range offsets {
				dx := off[0] + rng.RangeF(-0.02, 0.02)
				dz := off[1] + rng.RangeF(-0.02, 0.02)
				dm := drumMats[(di+t)%len(drumMats)]
				dm.AddCylinderY(dx, dz, cargoY0, cargoY1, drumR, drumR, 16)
				// Rolling hoops on drum.
				for _, frac := range []float64{0.32, 0.68} {
					ry := cargoY0 + cargoH*frac
					ib.galvanizedMetal.AddCylinderY(dx, dz, ry-0.015, ry+0.015, drumR+0.012, drumR+0.012, 16)
				}
				// Top bung cap.
				ib.hazardBlack.AddCylinderY(dx+drumR*0.45, dz, cargoY1, cargoY1+0.02, drumR*0.14, drumR*0.14, 8)
			}
		} else {
			cw := pw * 0.88
			cd := pd * 0.86
			// Wooden cargo crate body.
			ib.timberPlanks.AddRotatedBoxY(0, 0, cw, cd, cargoY0, cargoY1, yaw)
			// Corner reinforcement battens & top/bottom frame bands.
			ib.rustedIron.AddRotatedBoxY(0, 0, cw+0.02, cd+0.02, cargoY0, cargoY0+0.05, yaw)
			ib.rustedIron.AddRotatedBoxY(0, 0, cw+0.02, cd+0.02, cargoY1-0.05, cargoY1, yaw)
			// Black tension strapping bands around crate.
			for _, sx := range []float64{-cw * 0.28, cw * 0.28} {
				cx := sx * math.Cos(yaw)
				cz := -sx * math.Sin(yaw)
				ib.hazardBlack.AddRotatedBoxY(cx, cz, 0.032, cd+0.028, cargoY0, cargoY1+0.008, yaw)
			}
			// Stenciled hazard yellow shipping tag plate on front (+Z).
			ib.hazardYellow.AddRotatedBoxY(0, cd*0.5+0.008, cw*0.28, 0.014, cargoY0+cargoH*0.52, cargoY0+cargoH*0.76, yaw)
		}
	}
}

// indBuildControlPanel builds an industrial factory control console / electrical switchgear
// cabinet with angled display/button desk, status gauges, indicator lights, conduit pipes,
// and a mushroom-head emergency stop button.
func indBuildControlPanel(ib *indBuilders, w, d, h float64, rng *indRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := 0.11
	deskY := h * 0.56
	hoodY := h * 0.90

	// Recessed dark steel kick-plinth resting on Y=0.
	ib.hazardBlack.AddBox(-hw+0.04, hw-0.04, 0, plinthH, -hd+0.04, hd-0.04)

	// Lower switchgear cabinet body.
	cabZFront := hd * 0.68
	ib.paintedSteel.AddBox(-hw, hw, plinthH, deskY, -hd, cabZFront)

	// Dual lower service doors with recessed seams, handles, and louver vents.
	doorGap := 0.02
	doorY0 := plinthH + 0.06
	doorY1 := deskY - 0.06
	for _, side := range []float64{-1, 1} {
		x0 := side * doorGap
		x1 := side * (hw - 0.05)
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		ib.paintedSteel.AddBox(x0, x1, doorY0, doorY1, cabZFront, cabZFront+0.022)
		// Door handle.
		hx := side * 0.08
		ib.galvanizedMetal.AddBox(hx-0.015, hx+0.015, doorY0+(doorY1-doorY0)*0.55, doorY0+(doorY1-doorY0)*0.72, cabZFront+0.022, cabZFront+0.055)
		// Lower cooling vent louvers.
		for li := range 4 {
			ly := doorY0 + 0.08 + float64(li)*0.045
			ib.hazardBlack.AddBox(x0+0.08, x1-0.08, ly, ly+0.018, cabZFront+0.020, cabZFront+0.032)
		}
	}

	// Angled operator control desk jutting forward (+Z).
	deskDepth := d * 0.52
	deskZCenter := cabZFront + deskDepth*0.18
	ib.paintedSteel.addSlantedBoxX(-hw, hw, deskZCenter, deskY-0.08, 0.14, deskDepth, 0.26)
	ib.hazardBlack.addSlantedBoxX(-hw+0.05, hw-0.05, deskZCenter+0.02, deskY+0.02, 0.04, deskDepth*0.82, 0.26)

	// Tactile pushbuttons & selector switches across the desk.
	btnCount := max(4, int(math.Round(w/0.24)))
	for bi := range btnCount {
		bx := -hw*0.72 + (w*0.56)*float64(bi)/float64(max(1, btnCount-1))
		by := deskY + 0.05
		bz := deskZCenter + 0.06
		switch bi % 3 {
		case 0:
			ib.indicatorGreen.AddCylinderY(bx, bz, by, by+0.035, 0.022, 0.022, 10)
		case 1:
			ib.indicatorAmber.AddCylinderY(bx, bz, by, by+0.035, 0.022, 0.022, 10)
		default:
			ib.hazardBlack.AddCylinderY(bx, bz, by, by+0.042, 0.024, 0.018, 10)
		}
	}

	// Prominent mushroom-head Emergency Stop button on right side of desk.
	estopX := hw - 0.20
	estopY := deskY + 0.045
	estopZ := deskZCenter + 0.08
	ib.hazardYellow.AddBox(estopX-0.075, estopX+0.075, estopY-0.01, estopY+0.03, estopZ-0.075, estopZ+0.075)
	ib.galvanizedMetal.AddCylinderY(estopX, estopZ, estopY+0.03, estopY+0.06, 0.016, 0.016, 8)
	ib.pipeRed.AddCylinderY(estopX, estopZ, estopY+0.055, estopY+0.095, 0.044, 0.048, 14)

	// Upper instrument hood housing.
	ib.paintedSteel.AddBox(-hw, hw, deskY, hoodY, -hd, cabZFront-0.08)
	ib.hazardBlack.AddBox(-hw+0.05, hw-0.05, deskY+0.06, hoodY-0.05, cabZFront-0.08, cabZFront-0.05)

	// Glowing SCADA/telemetry display screen on left side of upper panel.
	scrX0 := -hw + 0.12
	scrX1 := -0.06
	scrY0 := deskY + (hoodY-deskY)*0.22
	scrY1 := hoodY - (hoodY-deskY)*0.16
	ib.gaugeGlass.AddBox(scrX0, scrX1, scrY0, scrY1, cabZFront-0.055, cabZFront-0.035)

	// Circular analog status gauges on right side of upper panel.
	gaugeCount := 3
	for gi := range gaugeCount {
		gx := 0.12 + float64(gi)*((hw-0.24)/float64(gaugeCount))
		gy := deskY + (hoodY-deskY)*0.62
		gz := cabZFront - 0.05
		ib.galvanizedMetal.AddStrut([3]float64{gx, gy, gz}, [3]float64{gx, gy, gz + 0.032}, 0.072, 14)
		ib.gaugeGlass.AddStrut([3]float64{gx, gy, gz + 0.025}, [3]float64{gx, gy, gz + 0.038}, 0.056, 14)
		// Status indicator LED below each gauge.
		ledY := deskY + (hoodY-deskY)*0.28
		switch (gi + rng.IntN(2)) % 3 {
		case 0:
			ib.indicatorGreen.AddStrut([3]float64{gx, ledY, gz}, [3]float64{gx, ledY, gz + 0.028}, 0.020, 10)
		case 1:
			ib.indicatorAmber.AddStrut([3]float64{gx, ledY, gz}, [3]float64{gx, ledY, gz + 0.028}, 0.020, 10)
		default:
			ib.indicatorRed.AddStrut([3]float64{gx, ledY, gz}, [3]float64{gx, ledY, gz + 0.028}, 0.020, 10)
		}
	}

	// Top electrical conduit pipes & junction boxes rising to total height h.
	conduitCount := 3
	for ci := range conduitCount {
		cx := -hw*0.58 + (w*0.58)*float64(ci)/float64(conduitCount-1)
		cz := -hd * 0.35
		ib.rustedIron.AddCylinderY(cx, cz, hoodY, hoodY+0.045, 0.042, 0.042, 10)
		ib.galvanizedMetal.AddCylinderY(cx, cz, hoodY+0.045, h, 0.024, 0.024, 10)
	}
	// Top warning beacon light on +X corner.
	ib.hazardBlack.AddCylinderY(hw-0.14, -hd*0.25, hoodY, hoodY+0.05, 0.048, 0.048, 12)
	ib.indicatorAmber.AddCylinderY(hw-0.14, -hd*0.25, hoodY+0.05, min(h, hoodY+0.16), 0.040, 0.036, 12)
}
