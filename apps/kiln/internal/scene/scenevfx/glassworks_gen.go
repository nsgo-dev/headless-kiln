package scenevfx

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural artisan glassblowing and stained-glass workshop prop presets for BuildGlassworks.
const (
	GlassworksTypeGloryFurnace      = "glory-furnace"
	GlassworksTypeMarverTable       = "marver-table"
	GlassworksTypeGafferBench       = "gaffer-bench"
	GlassworksTypeAnnealingKiln     = "annealing-kiln"
	GlassworksTypeBlowpipeRack      = "blowpipe-rack"
	GlassworksTypeStainedGlassFrame = "stained-glass-frame"
	GlassworksTypeVasePedestal      = "vase-pedestal"
	GlassworksTypeGlassworksStudio  = "glassworks-studio"
)

// Supported material and lighting styles for BuildGlassworks.
const (
	GlassworksStyleMuranoAmber    = "murano-amber"
	GlassworksStyleBohemianCobalt = "bohemian-cobalt"
	GlassworksStyleVenetianBrick  = "venetian-brick"
	GlassworksStyleModernHotshop  = "modern-hotshop"
)

// Defaults for procedural glassworks prop generation.
const (
	DefaultGlassworksType  = GlassworksTypeGloryFurnace
	DefaultGlassworksStyle = GlassworksStyleMuranoAmber
	DefaultGlassworksSeed  = int64(1)
)

// GlassworksTypes returns all 8 supported glassworks prop presets in canonical order.
func GlassworksTypes() []string {
	return []string{
		GlassworksTypeGloryFurnace,
		GlassworksTypeMarverTable,
		GlassworksTypeGafferBench,
		GlassworksTypeAnnealingKiln,
		GlassworksTypeBlowpipeRack,
		GlassworksTypeStainedGlassFrame,
		GlassworksTypeVasePedestal,
		GlassworksTypeGlassworksStudio,
	}
}

// GlassworksStyles returns all 4 supported glassworks styles in canonical order.
func GlassworksStyles() []string {
	return []string{
		GlassworksStyleMuranoAmber,
		GlassworksStyleBohemianCobalt,
		GlassworksStyleVenetianBrick,
		GlassworksStyleModernHotshop,
	}
}

// GlassworksOptions configures procedural artisan glassblowing and stained-glass
// workshop prop generation. Generated assets rest flush on y = 0 with deterministic
// geometry, clean UVs, outward unit normals, tangents, and multi-material PBR slots.
type GlassworksOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// GlassworksReport summarizes a generated procedural glassworks prop asset.
type GlassworksReport struct {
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
}

type glswDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func glswDefaultDims(preset string) (glswDefaults, bool) {
	switch preset {
	case GlassworksTypeGloryFurnace:
		return glswDefaults{Width: 1.56, Depth: 1.38, Height: 1.88}, true
	case GlassworksTypeMarverTable:
		return glswDefaults{Width: 1.26, Depth: 0.72, Height: 0.88}, true
	case GlassworksTypeGafferBench:
		return glswDefaults{Width: 1.44, Depth: 0.94, Height: 1.04}, true
	case GlassworksTypeAnnealingKiln:
		return glswDefaults{Width: 1.18, Depth: 0.96, Height: 1.62}, true
	case GlassworksTypeBlowpipeRack:
		return glswDefaults{Width: 1.12, Depth: 0.56, Height: 1.56}, true
	case GlassworksTypeStainedGlassFrame:
		return glswDefaults{Width: 1.24, Depth: 0.50, Height: 1.98}, true
	case GlassworksTypeVasePedestal:
		return glswDefaults{Width: 0.76, Depth: 0.76, Height: 1.52}, true
	case GlassworksTypeGlassworksStudio:
		return glswDefaults{Width: 6.80, Depth: 5.60, Height: 3.18}, true
	default:
		return glswDefaults{}, false
	}
}

type glswStyleSpec struct {
	brickRGB      [3]float32
	brickRgh      float32
	ironRGB       [3]float32
	ironRgh       float32
	steelRGB      [3]float32
	steelRgh      float32
	oakRGB        [3]float32
	oakRgh        float32
	brassRGB      [3]float32
	brassRgh      float32
	moltenRGB     [3]float32
	moltenGain    float32
	cobaltRGB     [3]float32
	amberRGB      [3]float32
	emeraldRGB    [3]float32
	rubyRGB       [3]float32
	floorRGB      [3]float32
	floorRgh      float32
	skyZenith     string
	skyHorizon    string
	skyGround     string
	fogColor      string
	keyHex        string
	fillHex       string
	ambientHex    string
	keyIntensity  float32
	fillIntensity float32
	ambientInt    float32
	iblInt        float32
	fogDensity    float32
}

func glswResolveStyle(name string) (string, glswStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultGlassworksStyle
	}
	switch s {
	case GlassworksStyleMuranoAmber:
		return s, glswStyleSpec{
			brickRGB:      [3]float32{0.62, 0.34, 0.22},
			brickRgh:      0.86,
			ironRGB:       [3]float32{0.14, 0.14, 0.16},
			ironRgh:       0.42,
			steelRGB:      [3]float32{0.82, 0.85, 0.88},
			steelRgh:      0.13,
			oakRGB:        [3]float32{0.46, 0.29, 0.16},
			oakRgh:        0.60,
			brassRGB:      [3]float32{0.84, 0.66, 0.28},
			brassRgh:      0.24,
			moltenRGB:     [3]float32{1.00, 0.54, 0.12},
			moltenGain:    6.4,
			cobaltRGB:     [3]float32{0.10, 0.28, 0.84},
			amberRGB:      [3]float32{0.94, 0.58, 0.10},
			emeraldRGB:    [3]float32{0.10, 0.64, 0.36},
			rubyRGB:       [3]float32{0.82, 0.12, 0.18},
			floorRGB:      [3]float32{0.34, 0.30, 0.27},
			floorRgh:      0.78,
			skyZenith:     "#241914",
			skyHorizon:    "#7a4c2e",
			skyGround:     "#1a1411",
			fogColor:      "#4d3324",
			keyHex:        "#ffd49b",
			fillHex:       "#ff9848",
			ambientHex:    "#584032",
			keyIntensity:  2.35,
			fillIntensity: 1.15,
			ambientInt:    0.42,
			iblInt:        0.56,
			fogDensity:    0.0020,
		}, nil
	case GlassworksStyleBohemianCobalt:
		return s, glswStyleSpec{
			brickRGB:      [3]float32{0.48, 0.28, 0.25},
			brickRgh:      0.88,
			ironRGB:       [3]float32{0.12, 0.13, 0.17},
			ironRgh:       0.38,
			steelRGB:      [3]float32{0.84, 0.88, 0.92},
			steelRgh:      0.11,
			oakRGB:        [3]float32{0.28, 0.18, 0.11},
			oakRgh:        0.56,
			brassRGB:      [3]float32{0.80, 0.68, 0.38},
			brassRgh:      0.22,
			moltenRGB:     [3]float32{1.00, 0.64, 0.22},
			moltenGain:    6.0,
			cobaltRGB:     [3]float32{0.08, 0.22, 0.92},
			amberRGB:      [3]float32{0.90, 0.62, 0.18},
			emeraldRGB:    [3]float32{0.08, 0.56, 0.44},
			rubyRGB:       [3]float32{0.72, 0.10, 0.26},
			floorRGB:      [3]float32{0.26, 0.28, 0.32},
			floorRgh:      0.74,
			skyZenith:     "#141b2c",
			skyHorizon:    "#4a5a78",
			skyGround:     "#12151e",
			fogColor:      "#2e394e",
			keyHex:        "#e4ecff",
			fillHex:       "#ff9e52",
			ambientHex:    "#3d4a64",
			keyIntensity:  2.40,
			fillIntensity: 1.05,
			ambientInt:    0.44,
			iblInt:        0.60,
			fogDensity:    0.0018,
		}, nil
	case GlassworksStyleVenetianBrick:
		return s, glswStyleSpec{
			brickRGB:      [3]float32{0.70, 0.30, 0.18},
			brickRgh:      0.90,
			ironRGB:       [3]float32{0.17, 0.15, 0.14},
			ironRgh:       0.48,
			steelRGB:      [3]float32{0.76, 0.78, 0.80},
			steelRgh:      0.16,
			oakRGB:        [3]float32{0.34, 0.20, 0.11},
			oakRgh:        0.64,
			brassRGB:      [3]float32{0.78, 0.56, 0.24},
			brassRgh:      0.28,
			moltenRGB:     [3]float32{1.00, 0.42, 0.08},
			moltenGain:    6.8,
			cobaltRGB:     [3]float32{0.12, 0.36, 0.74},
			amberRGB:      [3]float32{0.92, 0.50, 0.10},
			emeraldRGB:    [3]float32{0.12, 0.58, 0.38},
			rubyRGB:       [3]float32{0.86, 0.10, 0.14},
			floorRGB:      [3]float32{0.40, 0.31, 0.26},
			floorRgh:      0.82,
			skyZenith:     "#281410",
			skyHorizon:    "#8a4224",
			skyGround:     "#1c110d",
			fogColor:      "#582d1c",
			keyHex:        "#ffc88c",
			fillHex:       "#ff7a30",
			ambientHex:    "#603a2a",
			keyIntensity:  2.25,
			fillIntensity: 1.25,
			ambientInt:    0.40,
			iblInt:        0.52,
			fogDensity:    0.0023,
		}, nil
	case GlassworksStyleModernHotshop:
		return s, glswStyleSpec{
			brickRGB:      [3]float32{0.76, 0.72, 0.64},
			brickRgh:      0.82,
			ironRGB:       [3]float32{0.18, 0.20, 0.22},
			ironRgh:       0.34,
			steelRGB:      [3]float32{0.88, 0.91, 0.94},
			steelRgh:      0.10,
			oakRGB:        [3]float32{0.64, 0.52, 0.36},
			oakRgh:        0.52,
			brassRGB:      [3]float32{0.88, 0.74, 0.42},
			brassRgh:      0.20,
			moltenRGB:     [3]float32{1.00, 0.76, 0.34},
			moltenGain:    6.2,
			cobaltRGB:     [3]float32{0.08, 0.48, 0.88},
			amberRGB:      [3]float32{0.96, 0.68, 0.14},
			emeraldRGB:    [3]float32{0.08, 0.74, 0.48},
			rubyRGB:       [3]float32{0.88, 0.16, 0.28},
			floorRGB:      [3]float32{0.32, 0.34, 0.36},
			floorRgh:      0.66,
			skyZenith:     "#1e252e",
			skyHorizon:    "#7c8a98",
			skyGround:     "#1c2024",
			fogColor:      "#525e6a",
			keyHex:        "#f4f7fc",
			fillHex:       "#ffb468",
			ambientHex:    "#545e6a",
			keyIntensity:  2.55,
			fillIntensity: 1.00,
			ambientInt:    0.48,
			iblInt:        0.64,
			fogDensity:    0.0014,
		}, nil
	default:
		return "", glswStyleSpec{}, fmt.Errorf("scene: unsupported glassworks style %q (want one of: %s)", name, strings.Join(GlassworksStyles(), ", "))
	}
}

type glswResolvedOpts struct {
	preset  string
	style   string
	palette glswStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims glswDefaults
	seed    int64
}

func glswIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func glswResolveOptions(opts GlassworksOptions) (glswResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultGlassworksType
	}
	defs, ok := glswDefaultDims(preset)
	if !ok {
		return glswResolvedOpts{}, fmt.Errorf("scene: unsupported glassworks type %q (want one of: %s)", opts.Type, strings.Join(GlassworksTypes(), ", "))
	}

	styleName, pal, err := glswResolveStyle(opts.Style)
	if err != nil {
		return glswResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !glswIsPosFinite(w) {
		return glswResolvedOpts{}, fmt.Errorf("scene: glassworks width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !glswIsPosFinite(d) {
		return glswResolvedOpts{}, fmt.Errorf("scene: glassworks depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !glswIsPosFinite(h) {
		return glswResolvedOpts{}, fmt.Errorf("scene: glassworks height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultGlassworksSeed
	}

	return glswResolvedOpts{
		preset:  preset,
		style:   styleName,
		palette: pal,
		width:   w,
		depth:   d,
		height:  h,
		defDims: defs,
		seed:    seed,
	}, nil
}

// glswRNG is a deterministic xorshift64* PRNG for glassworks prop generation.
type glswRNG struct {
	state uint64
}

func glswNewRNG(seed int64) *glswRNG {
	s := uint64(seed) ^ 0x474c53574f524b53
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &glswRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *glswRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *glswRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *glswRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// glswMeshBuilder accumulates geometry for one PBR material slot.
type glswMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type glswBuilderSet struct {
	brick   glswMeshBuilder
	iron    glswMeshBuilder
	steel   glswMeshBuilder
	oak     glswMeshBuilder
	brass   glswMeshBuilder
	molten  glswMeshBuilder
	cobalt  glswMeshBuilder
	amber   glswMeshBuilder
	emerald glswMeshBuilder
	ruby    glswMeshBuilder
	floor   glswMeshBuilder
}

func (bs *glswBuilderSet) AllBuilders() []*glswMeshBuilder {
	return []*glswMeshBuilder{
		&bs.brick,
		&bs.iron,
		&bs.steel,
		&bs.oak,
		&bs.brass,
		&bs.molten,
		&bs.cobalt,
		&bs.amber,
		&bs.emerald,
		&bs.ruby,
		&bs.floor,
	}
}

func (bs *glswBuilderSet) glassByIndex(i int) *glswMeshBuilder {
	switch ((i % 4) + 4) % 4 {
	case 0:
		return &bs.cobalt
	case 1:
		return &bs.amber
	case 2:
		return &bs.emerald
	default:
		return &bs.ruby
	}
}

func glswClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func glswVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func glswVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func glswVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func glswVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func glswVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func glswVecNorm(a [3]float64) [3]float64 {
	l := glswVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func glswToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func glswRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func glswPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *glswMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := glswVecSub(c, a)
	ac := glswVecSub(d, a)
	cr := glswVecCross(ab, ac)
	if glswVecLen(cr) < 1e-12 {
		return
	}
	n := glswVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := glswToVec3(n)
	b.Pos = append(b.Pos, glswToVec3(a), glswToVec3(c), glswToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv, glswPlanarUV(a, n, uvScale), glswPlanarUV(c, n, uvScale), glswPlanarUV(d, n, uvScale))
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *glswMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := glswVecSub(c, a)
	ad := glswVecSub(e, a)
	cr := glswVecCross(ab, ad)
	if glswVecLen(cr) < 1e-12 {
		b.AddTri(a, c, d, uvScale)
		b.AddTri(a, d, e, uvScale)
		return
	}
	n := glswVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := glswToVec3(n)
	b.Pos = append(b.Pos, glswToVec3(a), glswToVec3(c), glswToVec3(d), glswToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		glswPlanarUV(a, n, uvScale),
		glswPlanarUV(c, n, uvScale),
		glswPlanarUV(d, n, uvScale),
		glswPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *glswMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-6 || y1-y0 < 1e-6 || z1-z0 < 1e-6 {
		return
	}
	p000 := [3]float64{x0, y0, z0}
	p100 := [3]float64{x1, y0, z0}
	p110 := [3]float64{x1, y1, z0}
	p010 := [3]float64{x0, y1, z0}
	p001 := [3]float64{x0, y0, z1}
	p101 := [3]float64{x1, y0, z1}
	p111 := [3]float64{x1, y1, z1}
	p011 := [3]float64{x0, y1, z1}

	b.AddQuad(p001, p101, p111, p011, 1.0) // +Z
	b.AddQuad(p100, p000, p010, p110, 1.0) // -Z
	b.AddQuad(p101, p100, p110, p111, 1.0) // +X
	b.AddQuad(p000, p001, p011, p010, 1.0) // -X
	b.AddQuad(p011, p111, p110, p010, 1.0) // +Y
	b.AddQuad(p000, p100, p101, p001, 1.0) // -Y
}

func (b *glswMeshBuilder) AddOrientedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	xform := func(x, y, z float64) [3]float64 {
		return glswVecAdd(center, glswRotEuler([3]float64{x, y, z}, rx, ry, rz))
	}
	p000 := xform(-hx, -hy, -hz)
	p100 := xform(hx, -hy, -hz)
	p110 := xform(hx, hy, -hz)
	p010 := xform(-hx, hy, -hz)
	p001 := xform(-hx, -hy, hz)
	p101 := xform(hx, -hy, hz)
	p111 := xform(hx, hy, hz)
	p011 := xform(-hx, hy, hz)

	b.AddQuad(p001, p101, p111, p011, 1.0)
	b.AddQuad(p100, p000, p010, p110, 1.0)
	b.AddQuad(p101, p100, p110, p111, 1.0)
	b.AddQuad(p000, p001, p011, p010, 1.0)
	b.AddQuad(p011, p111, p110, p010, 1.0)
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

func (b *glswMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if segs < 3 || height < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	y1 := y0 + height
	dr := rBot - rTop
	slopeLen := math.Sqrt(height*height + dr*dr)
	ny := dr / slopeLen
	nr := height / slopeLen

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}

		n0 := glswVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := glswVecNorm([3]float64{c1 * nr, ny, s1 * nr})

		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, glswToVec3(p00), glswToVec3(p01), glswToVec3(p11), glswToVec3(p10))
			b.Nrm = append(b.Nrm, glswToVec3(n0), glswToVec3(n0), glswToVec3(n1), glswToVec3(n1))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: 0},
				math3d.Vec2{X: u0, Y: float32(height)},
				math3d.Vec2{X: u1, Y: float32(height)},
				math3d.Vec2{X: u1, Y: 0},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		} else if rBot > 1e-6 {
			b.AddTri(p00, [3]float64{cx, y1, cz}, p10, 1.0)
		} else if rTop > 1e-6 {
			b.AddTri([3]float64{cx, y0, cz}, p01, p11, 1.0)
		}

		if capTop && rTop > 1e-6 {
			b.AddTri([3]float64{cx, y1, cz}, p11, p01, 1.0)
		}
		if capBot && rBot > 1e-6 {
			b.AddTri([3]float64{cx, y0, cz}, p00, p10, 1.0)
		}
	}
}

func (b *glswMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	axis := glswVecSub(c, a)
	length := glswVecLen(axis)
	if segs < 3 || length < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	dir := glswVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := glswVecNorm(glswVecCross(ref, dir))
	vAxis := glswVecNorm(glswVecCross(dir, uAxis))

	dr := rBot - rTop
	slopeLen := math.Sqrt(length*length + dr*dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	pt := func(origin [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return glswVecAdd(origin, glswVecAdd(glswVecScale(uAxis, r*ca), glswVecScale(vAxis, r*sa)))
	}
	nrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := glswVecAdd(glswVecScale(uAxis, ca), glswVecScale(vAxis, sa))
		return glswVecNorm(glswVecAdd(glswVecScale(rad, nRadial), glswVecScale(dir, nAxial)))
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)

		p00 := pt(a, rBot, a0)
		p10 := pt(a, rBot, a1)
		p11 := pt(c, rTop, a1)
		p01 := pt(c, rTop, a0)

		n0 := nrm(a0)
		n1 := nrm(a1)
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, glswToVec3(p00), glswToVec3(p10), glswToVec3(p11), glswToVec3(p01))
			b.Nrm = append(b.Nrm, glswToVec3(n0), glswToVec3(n1), glswToVec3(n1), glswToVec3(n0))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: 0},
				math3d.Vec2{X: u1, Y: 0},
				math3d.Vec2{X: u1, Y: float32(length)},
				math3d.Vec2{X: u0, Y: float32(length)},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		} else if rBot > 1e-6 {
			b.AddTri(p00, p10, c, 1.0)
		} else if rTop > 1e-6 {
			b.AddTri(a, p11, p01, 1.0)
		}

		if capTop && rTop > 1e-6 {
			b.AddTri(c, p01, p11, 1.0)
		}
		if capBot && rBot > 1e-6 {
			b.AddTri(a, p10, p00, 1.0)
		}
	}
}

func (b *glswMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
	if stacks < 3 || slices < 4 {
		return
	}
	pt := func(phi, theta float64) [3]float64 {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		return [3]float64{
			center[0] + rx*sp*ct,
			center[1] + ry*cp,
			center[2] + rz*sp*st,
		}
	}
	nrm := func(phi, theta float64) [3]float64 {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		return glswVecNorm([3]float64{
			(sp * ct) / max(1e-6, rx),
			cp / max(1e-6, ry),
			(sp * st) / max(1e-6, rz),
		})
	}
	for i := range stacks {
		phi0 := math.Pi * float64(i) / float64(stacks)
		phi1 := math.Pi * float64(i+1) / float64(stacks)
		v0 := float32(float64(i) / float64(stacks))
		v1 := float32(float64(i+1) / float64(stacks))
		for j := range slices {
			th0 := 2.0 * math.Pi * float64(j) / float64(slices)
			th1 := 2.0 * math.Pi * float64(j+1) / float64(slices)
			u0 := float32(float64(j) / float64(slices))
			u1 := float32(float64(j+1) / float64(slices))

			p00 := pt(phi0, th0)
			p01 := pt(phi0, th1)
			p10 := pt(phi1, th0)
			p11 := pt(phi1, th1)

			if i == 0 {
				b.AddTri(p00, p11, p10, 1.0)
			} else if i == stacks-1 {
				b.AddTri(p00, p01, p10, 1.0)
			} else {
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos, glswToVec3(p00), glswToVec3(p01), glswToVec3(p11), glswToVec3(p10))
				b.Nrm = append(b.Nrm,
					glswToVec3(nrm(phi0, th0)),
					glswToVec3(nrm(phi0, th1)),
					glswToVec3(nrm(phi1, th1)),
					glswToVec3(nrm(phi1, th0)),
				)
				b.Uv = append(b.Uv,
					math3d.Vec2{X: u0, Y: v0},
					math3d.Vec2{X: u1, Y: v0},
					math3d.Vec2{X: u1, Y: v1},
					math3d.Vec2{X: u0, Y: v1},
				)
				b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
			}
		}
	}
}

func (b *glswMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := glswVecAdd(center, glswRotEuler(lp, rx, ry, rz))
		n := glswVecNorm(glswRotEuler(ln, rx, ry, rz))
		return p, n
	}
	for i := range majorSegs {
		u0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		u1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		tu0 := float32(float64(i) / float64(majorSegs))
		tu1 := float32(float64(i+1) / float64(majorSegs))
		for j := range minorSegs {
			v0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			v1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			tv0 := float32(float64(j) / float64(minorSegs))
			tv1 := float32(float64(j+1) / float64(minorSegs))

			p00, n00 := ptAndNrm(u0, v0)
			p10, n10 := ptAndNrm(u1, v0)
			p11, n11 := ptAndNrm(u1, v1)
			p01, n01 := ptAndNrm(u0, v1)

			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, glswToVec3(p00), glswToVec3(p01), glswToVec3(p11), glswToVec3(p10))
			b.Nrm = append(b.Nrm, glswToVec3(n00), glswToVec3(n01), glswToVec3(n11), glswToVec3(n10))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: tu0, Y: tv0},
				math3d.Vec2{X: tu0, Y: tv1},
				math3d.Vec2{X: tu1, Y: tv1},
				math3d.Vec2{X: tu1, Y: tv0},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		}
	}
}

// addLathe revolves a bottom-to-top profile of {radius, yOffset} pairs around the vertical axis at (cx, yBase, cz).
func (b *glswMeshBuilder) AddLathe(cx, yBase, cz float64, profile [][2]float64, segs int, capBot, capTop bool) {
	if segs < 6 || len(profile) < 2 {
		return
	}
	totalH := max(1e-6, profile[len(profile)-1][1]-profile[0][1])
	for k := 0; k < len(profile)-1; k++ {
		r0, y0 := profile[k][0], yBase+profile[k][1]
		r1, y1 := profile[k+1][0], yBase+profile[k+1][1]
		dy := y1 - y0
		dr := r0 - r1
		slopeLen := math.Hypot(dy, dr)
		if slopeLen < 1e-6 || (r0 < 1e-6 && r1 < 1e-6) {
			continue
		}
		nr := dy / slopeLen
		ny := dr / slopeLen
		v0 := float32((profile[k][1] - profile[0][1]) / totalH)
		v1 := float32((profile[k+1][1] - profile[0][1]) / totalH)

		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p00 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
			p10 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
			p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
			p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}

			n0 := glswVecNorm([3]float64{c0 * nr, ny, s0 * nr})
			n1 := glswVecNorm([3]float64{c1 * nr, ny, s1 * nr})
			u0 := float32(float64(i) / float64(segs))
			u1 := float32(float64(i+1) / float64(segs))

			if r0 > 1e-6 && r1 > 1e-6 {
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos, glswToVec3(p00), glswToVec3(p01), glswToVec3(p11), glswToVec3(p10))
				b.Nrm = append(b.Nrm, glswToVec3(n0), glswToVec3(n0), glswToVec3(n1), glswToVec3(n1))
				b.Uv = append(b.Uv,
					math3d.Vec2{X: u0, Y: v0},
					math3d.Vec2{X: u0, Y: v1},
					math3d.Vec2{X: u1, Y: v1},
					math3d.Vec2{X: u1, Y: v0},
				)
				b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
			} else if r0 > 1e-6 {
				b.AddTri(p00, [3]float64{cx, y1, cz}, p10, 1.0)
			} else if r1 > 1e-6 {
				b.AddTri([3]float64{cx, y0, cz}, p01, p11, 1.0)
			}
		}
	}
	if capBot && profile[0][0] > 1e-6 {
		r := profile[0][0]
		y := yBase + profile[0][1]
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + r*math.Cos(a0), y, cz + r*math.Sin(a0)}
			p1 := [3]float64{cx + r*math.Cos(a1), y, cz + r*math.Sin(a1)}
			b.AddTri([3]float64{cx, y, cz}, p0, p1, 1.0)
		}
	}
	if capTop && profile[len(profile)-1][0] > 1e-6 {
		r := profile[len(profile)-1][0]
		y := yBase + profile[len(profile)-1][1]
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + r*math.Cos(a0), y, cz + r*math.Sin(a0)}
			p1 := [3]float64{cx + r*math.Cos(a1), y, cz + r*math.Sin(a1)}
			b.AddTri([3]float64{cx, y, cz}, p1, p0, 1.0)
		}
	}
}

func (b *glswMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
	}
	if sx != 1 || sy != 1 || sz != 1 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for i := range b.Nrm {
			n := glswVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = glswToVec3(n)
		}
	}
}

func (b *glswMeshBuilder) InternalAppendFrom(src *glswMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	base := uint32(len(b.Pos))
	for i := range src.Pos {
		p := [3]float64{
			float64(src.Pos[i].X) * scale,
			float64(src.Pos[i].Y) * scale,
			float64(src.Pos[i].Z) * scale,
		}
		pr := glswVecAdd(offset, glswRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := glswVecNorm(glswRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, glswToVec3(pr))
		b.Nrm = append(b.Nrm, glswToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func glswAppendSet(dst, src *glswBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func glswSetBoundsY(bs *glswBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range bs.AllBuilders() {
		for _, p := range b.Pos {
			y := float64(p.Y)
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	return minY, maxY
}

// BuildGlassworks generates a deterministic procedural artisan glassblowing or
// stained-glass workshop prop asset aligned flush to y = 0 with clean UVs,
// outward unit normals, tangents, and multi-material PBR slots.
func BuildGlassworks(opts GlassworksOptions) (*scenemodel.Built, GlassworksReport, error) {
	norm, err := glswResolveOptions(opts)
	if err != nil {
		return nil, GlassworksReport{}, err
	}

	rng := glswNewRNG(norm.seed)
	var bs glswBuilderSet

	switch norm.preset {
	case GlassworksTypeGloryFurnace:
		glswBuildGloryFurnace(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case GlassworksTypeMarverTable:
		glswBuildMarverTable(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case GlassworksTypeGafferBench:
		glswBuildGafferBench(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case GlassworksTypeAnnealingKiln:
		glswBuildAnnealingKiln(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case GlassworksTypeBlowpipeRack:
		glswBuildBlowpipeRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case GlassworksTypeStainedGlassFrame:
		glswBuildStainedGlassFrame(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case GlassworksTypeVasePedestal:
		glswBuildVasePedestal(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case GlassworksTypeGlassworksStudio:
		glswBuildGlassworksStudio(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := glswSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type glswSlot struct {
		name         string
		builder      *glswMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []glswSlot{
		{
			name:      "refractory_brick",
			builder:   &bs.brick,
			color:     math3d.Vec4{X: pal.brickRGB[0], Y: pal.brickRGB[1], Z: pal.brickRGB[2], W: 1.0},
			roughness: pal.brickRgh,
			metallic:  0.02,
		},
		{
			name:      "wrought_iron",
			builder:   &bs.iron,
			color:     math3d.Vec4{X: pal.ironRGB[0], Y: pal.ironRGB[1], Z: pal.ironRGB[2], W: 1.0},
			roughness: pal.ironRgh,
			metallic:  0.88,
		},
		{
			name:      "polished_steel",
			builder:   &bs.steel,
			color:     math3d.Vec4{X: pal.steelRGB[0], Y: pal.steelRGB[1], Z: pal.steelRGB[2], W: 1.0},
			roughness: pal.steelRgh,
			metallic:  0.96,
		},
		{
			name:      "seasoned_oak",
			builder:   &bs.oak,
			color:     math3d.Vec4{X: pal.oakRGB[0], Y: pal.oakRGB[1], Z: pal.oakRGB[2], W: 1.0},
			roughness: pal.oakRgh,
			metallic:  0.02,
		},
		{
			name:      "aged_brass",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: pal.brassRgh,
			metallic:  0.92,
		},
		{
			name:      "molten_glow",
			builder:   &bs.molten,
			color:     math3d.Vec4{X: pal.moltenRGB[0], Y: pal.moltenRGB[1], Z: pal.moltenRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.moltenRGB[0] * pal.moltenGain,
				Y: pal.moltenRGB[1] * pal.moltenGain,
				Z: pal.moltenRGB[2] * pal.moltenGain,
			},
		},
		{
			name:         "cobalt_glass",
			builder:      &bs.cobalt,
			color:        math3d.Vec4{X: pal.cobaltRGB[0], Y: pal.cobaltRGB[1], Z: pal.cobaltRGB[2], W: 0.42},
			roughness:    0.05,
			metallic:     0.04,
			transmission: 0.78,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:         "amber_glass",
			builder:      &bs.amber,
			color:        math3d.Vec4{X: pal.amberRGB[0], Y: pal.amberRGB[1], Z: pal.amberRGB[2], W: 0.42},
			roughness:    0.05,
			metallic:     0.04,
			transmission: 0.78,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:         "emerald_glass",
			builder:      &bs.emerald,
			color:        math3d.Vec4{X: pal.emeraldRGB[0], Y: pal.emeraldRGB[1], Z: pal.emeraldRGB[2], W: 0.42},
			roughness:    0.05,
			metallic:     0.04,
			transmission: 0.78,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:         "ruby_glass",
			builder:      &bs.ruby,
			color:        math3d.Vec4{X: pal.rubyRGB[0], Y: pal.rubyRGB[1], Z: pal.rubyRGB[2], W: 0.42},
			roughness:    0.05,
			metallic:     0.04,
			transmission: 0.78,
			ior:          1.52,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "workshop_floor",
			builder:   &bs.floor,
			color:     math3d.Vec4{X: pal.floorRGB[0], Y: pal.floorRGB[1], Z: pal.floorRGB[2], W: 1.0},
			roughness: pal.floorRgh,
			metallic:  0.04,
		},
	}

	var (
		parts       []scenemodel.Part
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
			return nil, GlassworksReport{}, fmt.Errorf("scene: glassworks %s %s tangents: %w", norm.preset, sl.name, err)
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
			BaseColor:    sl.color,
			Roughness:    sl.roughness,
			Metallic:     sl.metallic,
			Emissive:     sl.emissive,
			Transmission: sl.transmission,
			IOR:          sl.ior,
			AlphaMode:    sl.alphaMode,
			DoubleSided:  sl.doubleSided,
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
		return nil, GlassworksReport{}, fmt.Errorf("scene: glassworks %q produced no geometry", norm.preset)
	}

	nodeName := "glassworks_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, GlassworksReport{}, err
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

	report := GlassworksReport{
		Type:        norm.preset,
		Style:       norm.style,
		Width:       norm.width,
		Depth:       norm.depth,
		Height:      norm.height,
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}

	return built, report, nil
}

// -----------------------------------------------------------------------------
// Shared glassworks sub-assembly helpers
// -----------------------------------------------------------------------------

// glswAddBlowpipe adds a steel glassblowing pipe from tip to mouthpiece, optionally with a glowing molten gather or cooled glass moil.
func glswAddBlowpipe(bs *glswBuilderSet, tip, mouth [3]float64, withMolten bool, moilGlass *glswMeshBuilder) {
	axis := glswVecSub(mouth, tip)
	length := glswVecLen(axis)
	if length < 0.2 {
		return
	}
	dir := glswVecScale(axis, 1.0/length)
	// Main polished steel blowpipe shaft.
	bs.steel.AddCylinderBetween(tip, mouth, 0.011, 0.009, 10, true, true)
	// Brass mouthpiece & flared collar at the top end.
	mouthStart := glswVecSub(mouth, glswVecScale(dir, 0.06))
	bs.brass.AddCylinderBetween(mouthStart, mouth, 0.012, 0.014, 10, true, true)
	// Seasoned oak or heat-wrap grip sleeve along the upper-middle third.
	gripA := glswVecAdd(tip, glswVecScale(dir, length*0.62))
	gripB := glswVecAdd(tip, glswVecScale(dir, length*0.78))
	bs.oak.AddCylinderBetween(gripA, gripB, 0.015, 0.015, 10, true, true)
	// Darkened wrought-iron head near the hot tip.
	headEnd := glswVecAdd(tip, glswVecScale(dir, 0.14))
	bs.iron.AddCylinderBetween(tip, headEnd, 0.014, 0.012, 10, true, true)

	if withMolten {
		gatherPos := glswVecSub(tip, glswVecScale(dir, 0.04))
		bs.molten.AddSphere(gatherPos, 0.056, 0.048, 0.056, 8, 12)
	} else if moilGlass != nil {
		moilPos := glswVecSub(tip, glswVecScale(dir, 0.025))
		moilGlass.AddSphere(moilPos, 0.036, 0.032, 0.036, 7, 10)
	}
}

// glswAddBlownVase adds a smooth lathed blown-glass amphora or teardrop vase at (cx, yBase, cz).
func glswAddBlownVase(glass *glswMeshBuilder, brass *glswMeshBuilder, cx, yBase, cz, radius, height float64, variant int) {
	var profile [][2]float64
	switch variant % 3 {
	case 0: // Classic Murano teardrop amphora with flared lip
		profile = [][2]float64{
			{radius * 0.52, 0.00},
			{radius * 0.60, height * 0.06},
			{radius * 0.44, height * 0.12},
			{radius * 0.88, height * 0.34},
			{radius * 1.00, height * 0.52},
			{radius * 0.78, height * 0.70},
			{radius * 0.36, height * 0.84},
			{radius * 0.40, height * 0.94},
			{radius * 0.54, height * 1.00},
		}
	case 1: // Bulbous Venetian decanter with narrow neck & collared rim
		profile = [][2]float64{
			{radius * 0.58, 0.00},
			{radius * 0.96, height * 0.22},
			{radius * 1.00, height * 0.42},
			{radius * 0.82, height * 0.58},
			{radius * 0.32, height * 0.72},
			{radius * 0.28, height * 0.90},
			{radius * 0.42, height * 0.96},
			{radius * 0.38, height * 1.00},
		}
	default: // Flared organic studio glass bowl
		profile = [][2]float64{
			{radius * 0.46, 0.00},
			{radius * 0.54, height * 0.12},
			{radius * 0.86, height * 0.44},
			{radius * 1.00, height * 0.78},
			{radius * 0.94, height * 1.00},
		}
	}
	glass.AddLathe(cx, yBase, cz, profile, 18, true, false)
	if brass != nil && variant%3 == 0 {
		// Delicate brass collar ring around the amphora neck.
		brass.AddTorus([3]float64{cx, yBase + height*0.84, cz}, radius*0.38, 0.006, 16, 6, 0, 0, 0)
	}
}

// glswAddGlassJacks adds a pair of traditional spring-steel glassblowing jacks resting flat on a surface.
func glswAddGlassJacks(bs *glswBuilderSet, origin [3]float64, yaw float64) {
	pt := func(x, y, z float64) [3]float64 {
		return glswVecAdd(origin, glswRotEuler([3]float64{x, y, z}, 0, yaw, 0))
	}
	// U-spring bow at back.
	bs.iron.AddCylinderBetween(pt(-0.025, 0.012, -0.15), pt(0.025, 0.012, -0.15), 0.007, 0.007, 6, true, true)
	// Twin steel spring handles transitioning to tapered shaping blades.
	bs.steel.AddCylinderBetween(pt(-0.025, 0.012, -0.15), pt(-0.042, 0.012, 0.02), 0.006, 0.006, 6, true, true)
	bs.steel.AddCylinderBetween(pt(0.025, 0.012, -0.15), pt(0.042, 0.012, 0.02), 0.006, 0.006, 6, true, true)
	bs.steel.AddCylinderBetween(pt(-0.042, 0.012, 0.02), pt(-0.020, 0.012, 0.17), 0.007, 0.004, 6, true, true)
	bs.steel.AddCylinderBetween(pt(0.042, 0.012, 0.02), pt(0.020, 0.012, 0.17), 0.007, 0.004, 6, true, true)
	// Brass grip wraps.
	bs.brass.AddCylinderBetween(pt(-0.032, 0.012, -0.09), pt(-0.038, 0.012, -0.02), 0.008, 0.008, 6, true, true)
	bs.brass.AddCylinderBetween(pt(0.032, 0.012, -0.09), pt(0.038, 0.012, -0.02), 0.008, 0.008, 6, true, true)
}

// -----------------------------------------------------------------------------
// Preset 1: glory-furnace (Barrel-vaulted firebrick reheating glory-hole furnace)
// -----------------------------------------------------------------------------

func glswBuildGloryFurnace(bs *glswBuilderSet, w, d, h float64, rng *glswRNG) {
	halfW := w * 0.5
	halfD := d * 0.5

	// 1. Heavy stone hearth plinth & welded wrought-iron frame legs.
	plinthH := 0.12
	bs.floor.AddBox(-halfW*0.92, 0, -halfD*0.86, halfW*0.92, plinthH, halfD*0.72)

	legH := 0.66
	legTopY := plinthH + legH
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * (halfW * 0.64)
			lz := sz*(halfD*0.52) - 0.08
			bs.iron.AddBox(lx-0.045, plinthH, lz-0.045, lx+0.045, legTopY, lz+0.045)
			bs.iron.AddBox(lx-0.075, plinthH, lz-0.075, lx+0.075, plinthH+0.03, lz+0.075)
		}
	}
	// Cross-bracing steel rails & lower steel drip pan.
	bs.iron.AddBox(-halfW*0.64, plinthH+0.22, -halfD*0.52-0.08, halfW*0.64, plinthH+0.27, -halfD*0.52-0.02)
	bs.iron.AddBox(-halfW*0.64, plinthH+0.22, halfD*0.44-0.06, halfW*0.64, plinthH+0.27, halfD*0.44)
	bs.iron.AddBox(-halfW*0.66, legTopY-0.06, -halfD*0.58-0.08, halfW*0.66, legTopY, halfD*0.48)

	// 2. Horizontal barrel-vaulted refractory firebrick drum & wrought-iron banding straps.
	drumCenterY := legTopY + 0.44
	drumR := 0.46
	drumZ0 := -halfD*0.62 - 0.04
	drumZ1 := halfD*0.36 - 0.04
	bs.brick.AddCylinderBetween(
		[3]float64{0, drumCenterY, drumZ0},
		[3]float64{0, drumCenterY, drumZ1},
		drumR, drumR, 20, true, true,
	)
	// Masonry saddle cradle supporting the cylindrical drum.
	bs.brick.AddBox(-drumR*0.96, legTopY, drumZ0+0.04, drumR*0.96, drumCenterY, drumZ1-0.04)

	// Four riveted wrought-iron structural banding rings around the furnace drum.
	for i := range 4 {
		t := 0.10 + float64(i)*0.26
		bz := drumZ0 + (drumZ1-drumZ0)*t
		bs.iron.AddTorus([3]float64{0, drumCenterY, bz}, drumR+0.012, 0.020, 22, 8, math.Pi*0.5, 0, 0)
	}
	// Heavy iron tie-rods along the upper flanks.
	for _, sx := range []float64{-1, 1} {
		bs.iron.AddCylinderBetween(
			[3]float64{sx * (drumR + 0.03), drumCenterY + 0.16, drumZ0 - 0.04},
			[3]float64{sx * (drumR + 0.03), drumCenterY + 0.16, drumZ1 + 0.04},
			0.014, 0.014, 8, true, true,
		)
	}

	// 3. Front circular glory-hole mouth with incandescent orange-white chamber core & hinged doors.
	mouthR := 0.24
	mouthZ := drumZ1
	// Refractory collar ring around mouth.
	bs.brick.AddTorus([3]float64{0, drumCenterY, mouthZ + 0.02}, mouthR+0.055, 0.055, 18, 8, math.Pi*0.5, 0, 0)
	bs.iron.AddTorus([3]float64{0, drumCenterY, mouthZ + 0.03}, mouthR+0.105, 0.018, 18, 6, math.Pi*0.5, 0, 0)
	// Glowing incandescent molten interior disc & deep inner chamber radiance.
	bs.molten.AddCylinderBetween(
		[3]float64{0, drumCenterY, mouthZ - 0.14},
		[3]float64{0, drumCenterY, mouthZ + 0.025},
		mouthR*0.94, mouthR*0.88, 16, true, true,
	)
	// Split semi-circular insulated refractory glory-hole doors hinged slightly open.
	doorOpen := rng.RangeF(0.45, 0.72)
	for _, sx := range []float64{-1, 1} {
		hingeX := sx * (mouthR + 0.14)
		bs.iron.AddCylinder(hingeX, drumCenterY-0.28, mouthZ+0.05, 0.016, 0.016, 0.56, 8, true, true)
		ang := sx * doorOpen
		doorCenter := [3]float64{
			hingeX - sx*0.14*math.Cos(doorOpen),
			drumCenterY,
			mouthZ + 0.08 + 0.14*math.Sin(doorOpen),
		}
		bs.iron.AddOrientedBox(doorCenter, 0.26, 0.44, 0.055, 0, ang, 0)
		bs.brick.AddOrientedBox(
			[3]float64{doorCenter[0], doorCenter[1], doorCenter[2] - 0.018},
			0.22, 0.38, 0.035, 0, ang, 0,
		)
		// Brass pull handle on each door.
		bs.brass.AddOrientedBox(
			[3]float64{doorCenter[0] + sx*0.03, doorCenter[1], doorCenter[2] + 0.04},
			0.022, 0.14, 0.022, 0, ang, 0,
		)
	}

	// 4. Front freestanding steel yoke stand supporting a live blowpipe with glowing molten gather.
	yokeZ := halfD * 0.78
	yokeH := drumCenterY - 0.04
	bs.iron.AddBox(-0.18, 0, yokeZ-0.12, 0.18, 0.035, yokeZ+0.12)
	bs.iron.AddCylinder(0, 0.035, yokeZ, 0.028, 0.024, yokeH-0.12, 10, true, true)
	// Y-shaped yoke roller cradle at top of stand.
	bs.steel.AddCylinderBetween([3]float64{0, yokeH - 0.09, yokeZ}, [3]float64{-0.11, yokeH + 0.03, yokeZ}, 0.014, 0.012, 8, true, true)
	bs.steel.AddCylinderBetween([3]float64{0, yokeH - 0.09, yokeZ}, [3]float64{0.11, yokeH + 0.03, yokeZ}, 0.014, 0.012, 8, true, true)
	bs.steel.AddCylinderBetween([3]float64{-0.08, yokeH - 0.02, yokeZ}, [3]float64{0.08, yokeH - 0.02, yokeZ}, 0.016, 0.016, 10, true, true)

	// Resting blowpipe extending from the furnace mouth across the yoke with a glowing gather.
	glswAddBlowpipe(
		bs,
		[3]float64{0.02, drumCenterY - 0.01, mouthZ + 0.08},
		[3]float64{0.16, drumCenterY - 0.02, yokeZ + 0.36},
		true,
		nil,
	)

	// 5. Overhead steel exhaust flue hood, tapered chimney stack, gas burner manifold & brass pyrometer gauge.
	hoodY0 := drumCenterY + drumR - 0.02
	hoodY1 := hoodY0 + 0.24
	bs.iron.AddCylinder(0, hoodY0, 0.5*(drumZ0+drumZ1), 0.30, 0.14, hoodY1-hoodY0, 14, true, true)
	bs.iron.AddCylinder(0, hoodY1, 0.5*(drumZ0+drumZ1), 0.14, 0.13, max(0.22, h-hoodY1), 14, true, true)
	// Damper lever on the chimney stack.
	bs.brass.AddCylinderBetween(
		[3]float64{0.13, hoodY1 + 0.12, 0.5 * (drumZ0 + drumZ1)},
		[3]float64{0.28, hoodY1 + 0.16, 0.5 * (drumZ0 + drumZ1)},
		0.010, 0.008, 6, true, true,
	)
	bs.brass.AddSphere([3]float64{0.28, hoodY1 + 0.16, 0.5 * (drumZ0 + drumZ1)}, 0.022, 0.022, 0.022, 6, 8)

	// Side gas burner intake pipe & brass pressure dial gauge on the +X flank.
	pipeX := drumR + 0.14
	bs.iron.AddCylinder(pipeX, plinthH, -0.06, 0.032, 0.032, drumCenterY-plinthH+0.04, 10, true, true)
	bs.iron.AddCylinderBetween([3]float64{drumR - 0.02, drumCenterY, -0.06}, [3]float64{pipeX, drumCenterY, -0.06}, 0.034, 0.034, 10, true, true)
	bs.brass.AddCylinder(pipeX+0.03, drumCenterY-0.06, 0.06, 0.048, 0.048, 0.028, 12, true, true)
	bs.brass.AddTorus([3]float64{pipeX, plinthH + 0.42, 0.02}, 0.055, 0.010, 12, 6, math.Pi*0.5, 0, 0)
}

// -----------------------------------------------------------------------------
// Preset 2: marver-table (Polished steel marver slab bench with shaping tools)
// -----------------------------------------------------------------------------

func glswBuildMarverTable(bs *glswBuilderSet, w, d, h float64, rng *glswRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	slabT := 0.042
	slabY0 := h - slabT

	// 1. Mirror-polished heavy machined steel marver slab with chamfered under-lip & corner bolts.
	bs.steel.AddBox(-halfW, slabY0, -halfD, halfW, h, halfD)
	bs.iron.AddBox(-halfW+0.02, slabY0-0.038, -halfD+0.02, halfW-0.02, slabY0, halfD-0.02)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.brass.AddCylinder(sx*(halfW-0.045), h-0.002, sz*(halfD-0.045), 0.011, 0.011, 0.008, 8, true, true)
		}
	}

	// 2. Welded wrought-iron angle-iron frame, four stout legs, footplates & cross-stretchers.
	legInX := halfW - 0.08
	legInZ := halfD - 0.08
	shelfY := 0.24
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * legInX
			lz := sz * legInZ
			bs.iron.AddBox(lx-0.028, 0.022, lz-0.028, lx+0.028, slabY0-0.03, lz+0.028)
			bs.iron.AddBox(lx-0.046, 0, lz-0.046, lx+0.046, 0.022, lz+0.046)
		}
	}
	// Perimeter stretchers at lower shelf height.
	bs.iron.AddBox(-legInX, shelfY-0.03, -legInZ, legInX, shelfY, -legInZ+0.03)
	bs.iron.AddBox(-legInX, shelfY-0.03, legInZ-0.03, legInX, shelfY, legInZ)
	bs.iron.AddBox(-legInX, shelfY-0.03, -legInZ, -legInX+0.03, shelfY, legInZ)
	bs.iron.AddBox(legInX-0.03, shelfY-0.03, -legInZ, legInX, shelfY, legInZ)

	// 3. Seasoned oak lower plank shelf holding shaping blocks, frit jars & soaking water tub.
	bs.oak.AddBox(-legInX+0.02, shelfY, -legInZ+0.02, legInX-0.02, shelfY+0.034, legInZ-0.02)
	shelfTop := shelfY + 0.034

	// Pair of hollowed cherry/oak shaping blocks on the left of the lower shelf.
	for i := range 2 {
		bx := -halfW*0.52 + float64(i)*0.22
		bs.oak.AddCylinder(bx, shelfTop, -0.06, 0.075, 0.070, 0.085, 12, true, true)
		bs.oak.AddCylinderBetween(
			[3]float64{bx, shelfTop + 0.045, 0.01},
			[3]float64{bx, shelfTop + 0.045, 0.16},
			0.016, 0.014, 8, true, true,
		)
	}

	// Three colored glass frit jars (cobalt, amber, emerald) lined along the right side of the shelf.
	for i := range 3 {
		jx := 0.12 + float64(i)*0.15
		jz := -0.10 + rng.RangeF(-0.02, 0.02)
		jarGlass := bs.glassByIndex(i)
		jarGlass.AddCylinder(jx, shelfTop, jz, 0.048, 0.048, 0.14, 12, true, true)
		bs.brass.AddCylinder(jx, shelfTop+0.14, jz, 0.044, 0.044, 0.024, 12, true, true)
	}

	// Water quench bucket on the front-right of the shelf.
	bs.iron.AddCylinder(0.32, shelfTop, 0.12, 0.095, 0.115, 0.19, 14, true, false)
	bs.iron.AddLathe(0.32, shelfTop, 0.12, [][2]float64{{0.115, 0.19}, {0.109, 0.19}, {0.0895, 0.006}, {0, 0.006}}, 14, false, false)
	bs.cobalt.AddCylinder(0.32, shelfTop+0.14, 0.12, 0.105, 0.105, 0.015, 14, true, true)

	// 4. Side-mounted tool rack bar on the +X edge & tabletop shaping tools.
	bs.iron.AddCylinderBetween(
		[3]float64{halfW + 0.035, slabY0 - 0.08, -halfD * 0.72},
		[3]float64{halfW + 0.035, slabY0 - 0.08, halfD * 0.72},
		0.010, 0.010, 8, true, true,
	)
	for _, hz := range []float64{-halfD * 0.68, halfD * 0.68} {
		bs.iron.AddCylinderBetween(
			[3]float64{halfW - 0.02, slabY0 - 0.08, hz},
			[3]float64{halfW + 0.035, slabY0 - 0.08, hz},
			0.010, 0.010, 6, true, true,
		)
	}
	// Hanging graphite marvering paddle on the side rail.
	bs.iron.AddOrientedBox([3]float64{halfW + 0.048, slabY0 - 0.24, -0.06}, 0.016, 0.22, 0.12, 0, 0, 0)
	bs.oak.AddCylinder(halfW+0.048, slabY0-0.13, -0.06, 0.014, 0.012, 0.12, 8, true, true)

	// Glassblowing jacks and a cooling ruby/amber glass paperweight resting on the polished steel slab.
	glswAddGlassJacks(bs, [3]float64{-0.26, h, 0.04}, 0.32+rng.RangeF(-0.08, 0.08))
	bs.amber.AddSphere([3]float64{0.28, h + 0.046, -0.08}, 0.056, 0.046, 0.056, 8, 12)
	bs.ruby.AddSphere([3]float64{0.16, h + 0.034, 0.12}, 0.038, 0.034, 0.038, 7, 10)
}

// -----------------------------------------------------------------------------
// Preset 3: gaffer-bench (Glassblower's seated bench with long oak pipe arms)
// -----------------------------------------------------------------------------

func glswBuildGafferBench(bs *glswBuilderSet, w, d, h float64, rng *glswRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	seatY := 0.48
	armY := 0.72

	// 1. Welded wrought-iron bench frame & four splayed legs with footpads.
	seatLeft := -halfW * 0.68
	seatRight := halfW * 0.22
	backZ := -halfD * 0.58
	frontZ := halfD * 0.52

	legPts := [][2]float64{
		{seatLeft + 0.06, backZ + 0.06},
		{seatRight - 0.06, backZ + 0.06},
		{seatLeft + 0.06, frontZ - 0.06},
		{seatRight - 0.06, frontZ - 0.06},
	}
	for _, lp := range legPts {
		bs.iron.AddBox(lp[0]-0.026, 0.02, lp[1]-0.026, lp[0]+0.026, armY, lp[1]+0.026)
		bs.iron.AddBox(lp[0]-0.044, 0, lp[1]-0.044, lp[0]+0.044, 0.02, lp[1]+0.044)
	}
	// Front extended support legs under the long pipe-rolling arms.
	armTipX := halfW * 0.96
	for _, az := range []float64{backZ + 0.06, frontZ - 0.06} {
		bs.iron.AddBox(armTipX-0.12, 0.02, az-0.024, armTipX-0.07, armY, az+0.024)
		bs.iron.AddBox(armTipX-0.14, 0, az-0.04, armTipX-0.05, 0.02, az+0.04)
		// Horizontal side rails connecting rear frame to arm support legs.
		bs.iron.AddBox(seatLeft+0.06, 0.20, az-0.018, armTipX-0.08, 0.235, az+0.018)
		bs.iron.AddBox(seatLeft+0.06, seatY-0.04, az-0.02, armTipX-0.08, seatY, az+0.02)
	}
	// Cross-stretchers in Z.
	bs.iron.AddBox(seatLeft+0.06, 0.20, backZ+0.06, seatLeft+0.10, 0.235, frontZ-0.06)
	bs.iron.AddBox(seatRight-0.10, 0.20, backZ+0.06, seatRight-0.06, 0.235, frontZ-0.06)
	bs.iron.AddBox(armTipX-0.11, 0.20, backZ+0.06, armTipX-0.08, 0.235, frontZ-0.06)

	// 2. Seasoned oak plank seat & angled ergonomic backrest.
	for i := range 3 {
		pz0 := backZ + 0.04 + float64(i)*((frontZ-backZ-0.08)/3.0)
		pz1 := pz0 + ((frontZ - backZ - 0.08) / 3.0) - 0.012
		bs.oak.AddBox(seatLeft, seatY, pz0, seatRight, seatY+0.042, pz1)
	}
	// Backrest iron uprights & curved/slatted oak backrest boards.
	for _, bz := range []float64{backZ + 0.14, frontZ - 0.14} {
		bs.iron.AddCylinderBetween(
			[3]float64{seatLeft + 0.05, seatY + 0.02, bz},
			[3]float64{seatLeft - 0.08, h - 0.04, bz},
			0.020, 0.018, 8, true, true,
		)
	}
	bs.oak.AddOrientedBox([3]float64{seatLeft - 0.03, seatY + 0.34, 0}, 0.038, 0.28, (frontZ-backZ)*0.84, 0, 0, 0.22)

	// 3. Long parallel seasoned oak gaffer arms with polished steel blowpipe wear-strips.
	for _, az := range []float64{backZ + 0.06, frontZ - 0.06} {
		bs.oak.AddBox(seatLeft, armY, az-0.055, armTipX, armY+0.055, az+0.055)
		// Polished steel angle strip along the top edge where the hot blowpipe rolls.
		bs.steel.AddBox(seatLeft+0.12, armY+0.055, az-0.028, armTipX-0.02, armY+0.068, az+0.028)
		// Brass end-cap plate.
		bs.brass.AddBox(armTipX, armY+0.005, az-0.050, armTipX+0.012, armY+0.052, az+0.050)
	}

	// 4. Side tool tray cantilevered off the +Z arm holding jacks, optic mold & quench cup.
	trayX0 := 0.02
	trayX1 := halfW * 0.72
	trayZ0 := frontZ + 0.02
	trayZ1 := halfD * 0.98
	bs.oak.AddBox(trayX0, armY-0.02, trayZ0, trayX1, armY+0.015, trayZ1)
	bs.oak.AddBox(trayX0, armY+0.015, trayZ1-0.02, trayX1, armY+0.075, trayZ1)
	bs.oak.AddBox(trayX0, armY+0.015, trayZ0, trayX0+0.02, armY+0.075, trayZ1)
	bs.oak.AddBox(trayX1-0.02, armY+0.015, trayZ0, trayX1, armY+0.075, trayZ1)

	glswAddGlassJacks(bs, [3]float64{0.24, armY + 0.015, 0.5 * (trayZ0 + trayZ1)}, math.Pi*0.5+rng.RangeF(-0.08, 0.08))
	// Brass optic dip mold & small water cup in the tool tray.
	bs.brass.AddCylinder(0.42, armY+0.015, 0.5*(trayZ0+trayZ1), 0.044, 0.052, 0.095, 10, true, true)

	// 5. Active blowpipe resting across the two oak arms with a freshly shaped cobalt-tinted vessel.
	pipeX := 0.36 + rng.RangeF(-0.04, 0.04)
	glswAddBlowpipe(
		bs,
		[3]float64{pipeX, armY + 0.082, backZ - 0.14},
		[3]float64{pipeX, armY + 0.082, frontZ + 0.24},
		false,
		&bs.cobalt,
	)

	// Under-seat punty rod storage shelf.
	bs.oak.AddBox(seatLeft+0.08, 0.235, backZ+0.10, seatRight-0.08, 0.265, frontZ-0.10)
}

// -----------------------------------------------------------------------------
// Preset 4: annealing-kiln (Insulated glass annealing lehr with glowing shelves)
// -----------------------------------------------------------------------------

func glswBuildAnnealingKiln(bs *glswBuilderSet, w, d, h float64, rng *glswRNG) {
	halfW := w * 0.5
	halfD := d * 0.5

	// 1. Welded wrought-iron base stand with 4 legs & lower storage shelf.
	standH := 0.56
	legInX := halfW * 0.84
	legInZ := halfD * 0.80
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * legInX
			lz := sz * legInZ
			bs.iron.AddBox(lx-0.032, 0.02, lz-0.032, lx+0.032, standH, lz+0.032)
			bs.iron.AddBox(lx-0.050, 0, lz-0.050, lx+0.050, 0.02, lz+0.050)
		}
	}
	bs.iron.AddBox(-legInX, 0.18, -legInZ, legInX, 0.215, legInZ)
	bs.iron.AddBox(-halfW*0.92, standH-0.04, -halfD*0.86, halfW*0.92, standH, halfD*0.86)

	// 2. Insulated steel-clad refractory kiln body with corner angle irons.
	bodyTopY := h - 0.18
	wallT := 0.10
	bx0, bx1 := -halfW*0.88, halfW*0.88
	bz0, bz1 := -halfD*0.82, halfD*0.78

	// Back, left, right, top & bottom kiln walls forming a deep open front chamber.
	bs.iron.AddBox(bx0, standH, bz0, bx1, bodyTopY, bz0+wallT)   // back outer shell
	bs.iron.AddBox(bx0, standH, bz0, bx0+wallT, bodyTopY, bz1)   // left wall
	bs.iron.AddBox(bx1-wallT, standH, bz0, bx1, bodyTopY, bz1)   // right wall
	bs.iron.AddBox(bx0, bodyTopY-wallT, bz0, bx1, bodyTopY, bz1) // top roof
	bs.iron.AddBox(bx0, standH, bz0, bx1, standH+wallT, bz1)     // floor hearth
	bs.brick.AddBox(bx0+wallT, standH+wallT, bz0+wallT, bx1-wallT, bodyTopY-wallT, bz0+wallT+0.04)

	// Inner refractory brick lining & glowing annealing heater coils along the back & sides.
	inX0, inX1 := bx0+wallT+0.01, bx1-wallT-0.01
	inY0, inY1 := standH+wallT+0.01, bodyTopY-wallT-0.01
	inZ0, inZ1 := bz0+wallT+0.04, bz1-0.04
	bs.brick.AddBox(inX0, inY0, inZ0, inX0+0.03, inY1, inZ1)
	bs.brick.AddBox(inX1-0.03, inY0, inZ0, inX1, inY1, inZ1)
	for i := range 3 {
		cy := inY0 + 0.14 + float64(i)*((inY1-inY0-0.28)/2.0)
		bs.molten.AddCylinderBetween([3]float64{inX0 + 0.04, cy, inZ0 + 0.02}, [3]float64{inX1 - 0.04, cy, inZ0 + 0.02}, 0.012, 0.012, 8, true, true)
	}

	// Two refractory kiln shelves holding freshly blown glass vessels cooling inside.
	shelf1Y := inY0 + 0.04
	shelf2Y := inY0 + (inY1-inY0)*0.50
	bs.floor.AddBox(inX0+0.05, shelf1Y, inZ0+0.05, inX1-0.05, shelf1Y+0.026, inZ1-0.02)
	bs.floor.AddBox(inX0+0.05, shelf2Y, inZ0+0.05, inX1-0.05, shelf2Y+0.026, inZ1-0.02)
	// Kiln posts supporting upper shelf.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (inX1 - 0.12)
			pz := 0.5*(inZ0+inZ1) + sz*0.18
			bs.brick.AddBox(px-0.022, shelf1Y+0.026, pz-0.022, px+0.022, shelf2Y, pz+0.022)
		}
	}
	// Cooling blown vessels inside the annealing chamber.
	glswAddBlownVase(&bs.cobalt, nil, -0.18, shelf1Y+0.026, 0.02, 0.075, 0.24, 0)
	glswAddBlownVase(&bs.amber, nil, 0.04, shelf1Y+0.026, -0.02, 0.082, 0.21, 1)
	glswAddBlownVase(&bs.emerald, nil, 0.22, shelf1Y+0.026, 0.04, 0.072, 0.16, 2)
	glswAddBlownVase(&bs.ruby, nil, -0.10, shelf2Y+0.026, 0.00, 0.078, 0.23, 0)
	glswAddBlownVase(&bs.cobalt, nil, 0.16, shelf2Y+0.026, 0.02, 0.070, 0.19, 1)

	// 3. Heavy counterweighted vertical-lift guillotine kiln door raised partway so interior is visible.
	doorH := (inY1 - inY0) * 0.42
	doorY0 := inY1 - doorH + 0.08
	bs.iron.AddBox(bx0+0.04, doorY0, bz1, bx1-0.04, doorY0+doorH, bz1+0.065)
	bs.brick.AddBox(bx0+0.08, doorY0+0.03, bz1-0.015, bx1-0.08, doorY0+doorH-0.03, bz1+0.01)
	// Brass peephole collar & long horizontal steel lift handle.
	bs.brass.AddTorus([3]float64{0, doorY0 + doorH*0.5, bz1 + 0.068}, 0.048, 0.010, 14, 6, math.Pi*0.5, 0, 0)
	bs.molten.AddCylinderBetween([3]float64{0, doorY0 + doorH*0.5, bz1 + 0.055}, [3]float64{0, doorY0 + doorH*0.5, bz1 + 0.072}, 0.036, 0.036, 10, true, true)
	bs.steel.AddCylinderBetween([3]float64{-0.24, doorY0 + 0.06, bz1 + 0.11}, [3]float64{0.24, doorY0 + 0.06, bz1 + 0.11}, 0.012, 0.012, 8, true, true)
	for _, sx := range []float64{-0.22, 0.22} {
		bs.iron.AddCylinderBetween([3]float64{sx, doorY0 + 0.06, bz1 + 0.065}, [3]float64{sx, doorY0 + 0.06, bz1 + 0.11}, 0.010, 0.010, 6, true, true)
	}

	// 4. Top exhaust vent stack & side pyrometer controller box with glowing status indicator.
	bs.iron.AddCylinder(0, bodyTopY, -0.06, 0.085, 0.075, h-bodyTopY, 12, true, true)
	bs.iron.AddCylinder(0, h-0.025, -0.06, 0.12, 0.09, 0.025, 12, true, true)

	ctrlX0 := bx1
	ctrlX1 := min(halfW, bx1+0.13)
	ctrlY0 := standH + 0.22
	ctrlY1 := standH + 0.64
	bs.iron.AddBox(ctrlX0, ctrlY0, -0.14, ctrlX1, ctrlY1, 0.22)
	// Brass temperature dial & glowing orange digital readout strip.
	bs.brass.AddCylinderBetween([3]float64{ctrlX0 + 0.02, ctrlY1 - 0.12, 0.22}, [3]float64{ctrlX0 + 0.02, ctrlY1 - 0.12, 0.245}, 0.044, 0.044, 12, true, true)
	bs.molten.AddBox(ctrlX0+0.02, ctrlY0+0.12, 0.22, ctrlX1-0.02, ctrlY0+0.18, 0.235)
	_ = rng.Unit()
}

// -----------------------------------------------------------------------------
// Preset 5: blowpipe-rack (Upright wrought-iron & oak pipe stand with cullet bin)
// -----------------------------------------------------------------------------

func glswBuildBlowpipeRack(bs *glswBuilderSet, w, d, h float64, rng *glswRNG) {
	halfW := w * 0.5
	halfD := d * 0.5

	// 1. Seasoned oak base tray with steel-shod splayed A-frame iron uprights.
	baseH := 0.09
	rackX0 := -halfW * 0.94
	rackX1 := halfW * 0.44
	bs.oak.AddBox(rackX0, 0.02, -halfD*0.84, rackX1, baseH, halfD*0.84)
	bs.iron.AddBox(rackX0-0.02, 0, -halfD*0.88, rackX1+0.02, 0.02, halfD*0.88)

	// Dual A-frame iron side trusses.
	topBarY := h * 0.72
	midBarY := h * 0.36
	for _, ux := range []float64{rackX0 + 0.04, rackX1 - 0.04} {
		bs.iron.AddCylinderBetween([3]float64{ux, baseH, -halfD * 0.68}, [3]float64{ux, topBarY, -0.06}, 0.018, 0.016, 8, true, true)
		bs.iron.AddCylinderBetween([3]float64{ux, baseH, halfD * 0.68}, [3]float64{ux, topBarY, 0.06}, 0.018, 0.016, 8, true, true)
		bs.iron.AddBox(ux-0.022, topBarY-0.02, -0.09, ux+0.022, topBarY+0.04, 0.09)
		bs.brass.AddSphere([3]float64{ux, topBarY + 0.06, 0}, 0.026, 0.026, 0.026, 6, 8)
	}
	// Slotted oak divider crossbars at mid and upper levels.
	bs.oak.AddBox(rackX0+0.03, midBarY-0.025, -0.14, rackX1-0.03, midBarY+0.025, 0.14)
	bs.oak.AddBox(rackX0+0.03, topBarY-0.025, -0.08, rackX1-0.03, topBarY+0.025, 0.08)

	// 2. Seven upright blowpipes & punty rods with brass mouthpieces & colored/molten gathers.
	pipeCount := 7
	span := (rackX1 - rackX0) - 0.20
	for i := range pipeCount {
		t := float64(i) / float64(pipeCount-1)
		px := rackX0 + 0.10 + t*span
		leanZ := 0.14 + rng.RangeF(-0.03, 0.03)
		topY := h - 0.04 - rng.RangeF(0.0, 0.12)
		tip := [3]float64{px, baseH + 0.02, leanZ}
		mouth := [3]float64{px, topY, -leanZ * 0.45}

		var moil *glswMeshBuilder
		withMolten := false
		switch i {
		case 1:
			withMolten = true
		case 3:
			moil = &bs.cobalt
		case 5:
			moil = &bs.amber
		case 6:
			moil = &bs.ruby
		}
		glswAddBlowpipe(bs, tip, mouth, withMolten, moil)
	}

	// 3. Adjacent riveted iron cullet crock overflowing with translucent colored glass shards.
	crockX := halfW * 0.72
	crockR := min(0.18, halfW*0.26)
	crockH := 0.42
	bs.iron.AddCylinder(crockX, 0, 0, crockR*0.92, crockR, crockH, 14, true, false)
	bs.iron.AddLathe(crockX, 0, 0, [][2]float64{{crockR, crockH}, {crockR - 0.008, crockH}, {crockR*0.92 - 0.008, 0.01}, {0, 0.01}}, 14, false, false)
	bs.brass.AddTorus([3]float64{crockX, crockH * 0.82, 0}, crockR+0.004, 0.008, 14, 6, 0, 0, 0)
	bs.brass.AddTorus([3]float64{crockX, crockH * 0.24, 0}, crockR*0.95, 0.008, 14, 6, 0, 0, 0)
	// Assorted colored cullet chunks heaped inside the crock.
	for i := range 10 {
		ang := float64(i) * 0.68
		rad := crockR * rng.RangeF(0.15, 0.62)
		cx := crockX + math.Cos(ang)*rad
		cz := math.Sin(ang) * rad
		cy := crockH - 0.02 + rng.RangeF(0.0, 0.06)
		g := bs.glassByIndex(i)
		g.AddOrientedBox([3]float64{cx, cy, cz}, 0.065, 0.048, 0.058, rng.RangeF(-0.6, 0.6), ang, rng.RangeF(-0.5, 0.5))
	}
}

// -----------------------------------------------------------------------------
// Preset 6: stained-glass-frame (Leaded stained-glass studio showcase easel)
// -----------------------------------------------------------------------------

func glswBuildStainedGlassFrame(bs *glswBuilderSet, w, d, h float64, rng *glswRNG) {
	halfW := w * 0.5
	halfD := d * 0.5

	// 1. Heavy mortise-and-tenon oak trestle feet, cross-stretcher & wrought-iron corner brackets.
	footH := 0.10
	postX := halfW * 0.86
	for _, sx := range []float64{-1, 1} {
		px := sx * postX
		bs.oak.AddBox(px-0.055, 0, -halfD, px+0.055, footH, halfD)
		// Splayed knee braces.
		bs.oak.AddCylinderBetween([3]float64{px, footH, -halfD * 0.82}, [3]float64{px, 0.42, -0.04}, 0.032, 0.028, 8, true, true)
		bs.oak.AddCylinderBetween([3]float64{px, footH, halfD * 0.82}, [3]float64{px, 0.42, 0.04}, 0.032, 0.028, 8, true, true)
		// Vertical oak frame posts.
		bs.oak.AddBox(px-0.048, footH, -0.055, px+0.048, h-0.14, 0.055)
		// Wrought-iron corner straps.
		bs.iron.AddBox(px-0.056, footH, -0.062, px+0.056, footH+0.08, 0.062)
		bs.iron.AddBox(px-0.056, h-0.22, -0.062, px+0.056, h-0.14, 0.062)
	}
	// Lower trestle cross-rail & upper oak cornice rail.
	panelY0 := 0.34
	panelY1 := h - 0.16
	bs.oak.AddBox(-postX-0.05, 0.16, -0.035, postX+0.05, 0.24, 0.035)
	bs.oak.AddBox(-postX-0.05, panelY0-0.07, -0.055, postX+0.05, panelY0, 0.055)
	bs.oak.AddBox(-postX-0.08, panelY1, -0.070, postX+0.08, h-0.06, 0.070)

	// 2. Geometric stained-glass window panel with blackened lead came mullions & central rose medallion.
	inX0 := -postX + 0.05
	inX1 := postX - 0.05
	inW := inX1 - inX0
	inH := panelY1 - panelY0
	midY := 0.5 * (panelY0 + panelY1)
	cols := 4
	rows := 5
	cellW := inW / float64(cols)
	cellH := inH / float64(rows)
	paneT := 0.012
	cameT := 0.018

	// Outer lead came border & grid mullions.
	for c := 0; c <= cols; c++ {
		x := inX0 + float64(c)*cellW
		bs.iron.AddBox(x-cameT*0.5, panelY0, -cameT*0.6, x+cameT*0.5, panelY1, cameT*0.6)
	}
	for r := 0; r <= rows; r++ {
		y := panelY0 + float64(r)*cellH
		bs.iron.AddBox(inX0, y-cameT*0.5, -cameT*0.6, inX1, y+cameT*0.5, cameT*0.6)
	}
	// Colored translucent glass panes in a symmetrical cathedral quilt pattern.
	colorSeed := int(rng.NextU64() % 4)
	for c := range cols {
		for r := range rows {
			x0 := inX0 + float64(c)*cellW + cameT*0.5
			x1 := inX0 + float64(c+1)*cellW - cameT*0.5
			y0 := panelY0 + float64(r)*cellH + cameT*0.5
			y1 := panelY0 + float64(r+1)*cellH - cameT*0.5

			// Mirror color index across the vertical centerline for classic symmetry.
			symC := c
			if symC >= cols/2 {
				symC = cols - 1 - symC
			}
			g := bs.glassByIndex(symC + r + colorSeed)
			g.AddBox(x0, y0, -paneT*0.5, x1, y1, paneT*0.5)
		}
	}

	// Central circular leaded rosette medallion spanning the heart of the panel.
	roseR := min(inW, inH) * 0.30
	bs.iron.AddTorus([3]float64{0, midY, 0}, roseR, 0.015, 22, 6, math.Pi*0.5, 0, 0)
	bs.brass.AddTorus([3]float64{0, midY, 0}, roseR*0.52, 0.011, 18, 6, math.Pi*0.5, 0, 0)
	for i := range 8 {
		ang := float64(i) * math.Pi * 0.25
		p1 := [3]float64{math.Cos(ang) * roseR, midY + math.Sin(ang)*roseR, 0}
		bs.iron.AddCylinderBetween([3]float64{0, midY, 0}, p1, 0.008, 0.008, 6, true, true)
	}
	// Luminous amber-gold center jewel cabochon in the rosette.
	bs.amber.AddSphere([3]float64{0, midY, 0}, roseR*0.24, roseR*0.24, 0.022, 8, 12)

	// 3. Top brass gallery light arm & warm showcase lamp casting glow across the stained glass.
	lampY := h - 0.06
	for _, lx := range []float64{-0.26, 0.26} {
		bs.brass.AddCylinderBetween([3]float64{lx, lampY, 0.05}, [3]float64{lx, lampY + 0.05, 0.24}, 0.010, 0.010, 6, true, true)
	}
	bs.brass.AddCylinderBetween([3]float64{-0.30, lampY + 0.05, 0.24}, [3]float64{0.30, lampY + 0.05, 0.24}, 0.026, 0.026, 12, true, true)
	bs.molten.AddCylinderBetween([3]float64{-0.24, lampY + 0.035, 0.235}, [3]float64{0.24, lampY + 0.035, 0.235}, 0.012, 0.012, 8, true, true)
}

// -----------------------------------------------------------------------------
// Preset 7: vase-pedestal (Gallery blown-glass display plinth with hero vessels)
// -----------------------------------------------------------------------------

func glswBuildVasePedestal(bs *glswBuilderSet, w, d, h float64, rng *glswRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	plinthH := h * 0.62

	// 1. Stepped seasoned oak & wrought-iron gallery pedestal column with brass trim moldings.
	bs.iron.AddBox(-halfW*0.92, 0, -halfD*0.92, halfW*0.92, 0.05, halfD*0.92)
	bs.oak.AddBox(-halfW*0.82, 0.05, -halfD*0.82, halfW*0.82, 0.14, halfD*0.82)
	bs.oak.AddBox(-halfW*0.64, 0.14, -halfD*0.64, halfW*0.64, plinthH-0.08, halfD*0.64)
	// Corner wrought-iron vertical trim strips on the column.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.iron.AddBox(sx*halfW*0.64-0.018, 0.14, sz*halfD*0.64-0.018, sx*halfW*0.64+0.018, plinthH-0.08, sz*halfD*0.64+0.018)
		}
	}
	// Brass capital collar & slate display deck.
	bs.brass.AddBox(-halfW*0.76, plinthH-0.08, -halfD*0.76, halfW*0.76, plinthH-0.04, halfD*0.76)
	bs.floor.AddBox(-halfW*0.86, plinthH-0.04, -halfD*0.86, halfW*0.86, plinthH, halfD*0.86)

	// 2. Hero trio of hand-blown Murano/Venetian glass vessels on the display deck.
	colorStart := int(rng.NextU64() % 4)
	// Tall central blown amphora vase with brass neck ring.
	glswAddBlownVase(bs.glassByIndex(colorStart), &bs.brass, 0, plinthH, -0.02, 0.125, h*0.30, 0)
	// Flanking bulbous decanter on left.
	glswAddBlownVase(bs.glassByIndex(colorStart+1), nil, -halfW*0.44, plinthH, 0.10, 0.082, h*0.20, 1)
	// Flanking flared studio glass bowl on right.
	glswAddBlownVase(bs.glassByIndex(colorStart+2), nil, halfW*0.42, plinthH, 0.12, 0.092, h*0.13, 2)

	// 3. Arched brass gallery lamp canopy illuminating the blown glass vessels from above.
	archTopY := h - 0.04
	bs.brass.AddCylinderBetween([3]float64{0, plinthH, -halfD * 0.72}, [3]float64{0, archTopY - 0.06, -halfD * 0.72}, 0.012, 0.010, 8, true, true)
	bs.brass.AddCylinderBetween([3]float64{0, archTopY - 0.06, -halfD * 0.72}, [3]float64{0, archTopY, 0}, 0.010, 0.010, 8, true, true)
	bs.brass.AddCylinder(0, archTopY-0.045, 0, 0.056, 0.024, 0.045, 12, true, true)
	bs.molten.AddSphere([3]float64{0, archTopY - 0.048, 0}, 0.026, 0.020, 0.026, 7, 10)
}

// -----------------------------------------------------------------------------
// Preset 8: glassworks-studio (Assembled hotshop & gallery diorama combining all props)
// -----------------------------------------------------------------------------

func glswBuildGlassworksStudio(bs *glswBuilderSet, w, d, h float64, rng *glswRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	floorH := 0.12

	// 1. Dark slate workshop floor plinth with raised firebrick hearth apron under the furnace zone.
	bs.floor.AddBox(-halfW, 0, -halfD, halfW, floorH, halfD)
	bs.brick.AddBox(-halfW+0.20, floorH, -halfD+0.20, 0.45, floorH+0.025, -0.35)

	// 2. Back refractory brick workshop wall with iron pilasters, overhead exhaust duct & stained-glass transom.
	wallT := 0.22
	wallZ := -halfD + wallT
	bs.brick.AddBox(-halfW, floorH, -halfD, halfW, h-0.16, wallZ)
	// Iron crown beam & vertical I-beam pilasters along the back wall.
	bs.iron.AddBox(-halfW, h-0.16, -halfD, halfW, h, wallZ+0.08)
	for _, px := range []float64{-halfW + 0.14, -1.10, 1.10, halfW - 0.14} {
		bs.iron.AddBox(px-0.08, floorH, wallZ-0.02, px+0.08, h-0.16, wallZ+0.10)
	}
	// Left return brick wall with wall-mounted oak display shelf holding finished glass vessels.
	leftWallX := -halfW + wallT
	bs.brick.AddBox(-halfW, floorH, -halfD, leftWallX, h-0.16, halfD-0.30)
	bs.iron.AddBox(-halfW, h-0.16, -halfD, leftWallX+0.08, h, halfD-0.28)
	shelfY := floorH + 1.56
	bs.oak.AddBox(leftWallX, shelfY, -0.50, leftWallX+0.30, shelfY+0.04, 1.65)
	for i := range 5 {
		vz := -0.25 + float64(i)*0.40
		glswAddBlownVase(bs.glassByIndex(i), nil, leftWallX+0.16, shelfY+0.04, vz, 0.072, 0.24, i)
	}

	// Overhead steel exhaust header duct running along the back ceiling above the furnace & kiln.
	bs.iron.AddCylinderBetween(
		[3]float64{-halfW + 0.40, h - 0.34, wallZ + 0.64},
		[3]float64{halfW - 0.40, h - 0.34, wallZ + 0.64},
		0.15, 0.15, 14, true, true,
	)

	// 3. Glory-hole reheating furnace positioned on the back-left firebrick hearth.
	var furnace glswBuilderSet
	glswBuildGloryFurnace(&furnace, 1.56, 1.38, 1.88, rng)
	glswAppendSet(bs, &furnace, [3]float64{-1.65, floorH + 0.025, wallZ + 0.96}, 0, 0.12, 0, 1.0)

	// 4. Annealing kiln standing along the back-right wall next to the furnace.
	var kiln glswBuilderSet
	glswBuildAnnealingKiln(&kiln, 1.18, 0.96, 1.62, rng)
	glswAppendSet(bs, &kiln, [3]float64{0.62, floorH, wallZ + 0.72}, 0, -0.06, 0, 1.0)

	// 5. Marver table positioned beside the glory furnace for shaping gathers.
	var marver glswBuilderSet
	glswBuildMarverTable(&marver, 1.26, 0.72, 0.88, rng)
	glswAppendSet(bs, &marver, [3]float64{-0.28, floorH, 0.12}, 0, -0.18, 0, 1.0)

	// 6. Gaffer bench placed on the hotshop floor facing the marver & furnace.
	var bench glswBuilderSet
	glswBuildGafferBench(&bench, 1.44, 0.94, 1.04, rng)
	glswAppendSet(bs, &bench, [3]float64{-1.42, floorH, 1.38}, 0, -0.78, 0, 1.0)

	// 7. Upright blowpipe rack & cullet crock along the left masonry wall.
	var rack glswBuilderSet
	glswBuildBlowpipeRack(&rack, 1.12, 0.56, 1.56, rng)
	glswAppendSet(bs, &rack, [3]float64{leftWallX + 0.42, floorH, 0.55}, 0, math.Pi*0.5, 0, 1.0)

	// 8. Illuminated stained-glass display easel in the right gallery corner.
	var frame glswBuilderSet
	glswBuildStainedGlassFrame(&frame, 1.24, 0.50, 1.98, rng)
	glswAppendSet(bs, &frame, [3]float64{2.25, floorH, -0.45}, 0, -0.46, 0, 1.0)

	// 9. Gallery blown-glass vase pedestal showcasing finished studio work at front-right.
	var pedestal glswBuilderSet
	glswBuildVasePedestal(&pedestal, 0.76, 0.76, 1.52, rng)
	glswAppendSet(bs, &pedestal, [3]float64{2.05, floorH, 1.28}, 0, -0.35, 0, 1.0)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with warm hotshop lighting
// -----------------------------------------------------------------------------

// BuildGlassworksSceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated glassworks prop GLB asset under style-matched hotshop lighting.
func BuildGlassworksSceneDoc(glbRelPath string, report GlassworksReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.8, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.8, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.8, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(1.8, radius*2.45)

	az := 0.54
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.85, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := glswLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := glswResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = glswResolveStyle(DefaultGlassworksStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(180.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.06)
	fogMaxOp := float32(0.32)

	modelID := "glassworks_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    glswRoundF32(camX),
			Y:    glswRoundF32(camY),
			PosZ: glswRoundF32(camZ),
			RotX: glswRoundF32(camPitch),
			RotY: glswRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "hotshop_key_light",
			Name: "Hotshop Key Light",
			X:    glswRoundF32(cx - dist*0.58),
			Y:    glswRoundF32(cy + dist*1.05),
			PosZ: glswRoundF32(cz + dist*0.64),
			RotX: -0.60,
			RotY: -0.58,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "furnace_glow_light",
			Name: "Furnace Glow Light",
			X:    glswRoundF32(cx + spanX*0.70),
			Y:    glswRoundF32(max(1.5, spanY*0.78)),
			PosZ: glswRoundF32(cz + spanZ*0.56),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     glswRoundF32(max(12.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Glassworks " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Glassworks - " + report.Type,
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
				Color:         pal.fogColor,
				Density:       pal.fogDensity,
				MaxOpacity:    &fogMaxOp,
				HeightEnabled: true,
				HeightBase:    0,
				HeightFalloff: 0.16,
				HeightDensity: pal.fogDensity,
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

// BuildGlassworksSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated glassworks prop asset.
func BuildGlassworksSceneYAML(glbRelPath string, report GlassworksReport) ([]byte, error) {
	doc := BuildGlassworksSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate glassworks scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode glassworks scene: %w", err)
	}
	return raw, nil
}

func glswLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(glswClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func glswRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
