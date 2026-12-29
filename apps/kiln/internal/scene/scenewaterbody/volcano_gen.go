package scenewaterbody

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural volcanic, lava, and basalt biome prop presets for BuildVolcano.
const (
	VolcanoTypeBasaltColumns  = "basalt-columns"
	VolcanoTypeLavaPool       = "lava-pool"
	VolcanoTypeObsidianSpire  = "obsidian-spire"
	VolcanoTypeMagmaFissure   = "magma-fissure"
	VolcanoTypeCalderaVent    = "caldera-vent"
	VolcanoTypeLavaBridge     = "lava-bridge"
	VolcanoTypeVolcanoDiorama = "volcano-diorama"
)

// Supported volcanic emissive and rock color palettes for BuildVolcano.
const (
	VolcanoPaletteMagma    = "magma"
	VolcanoPaletteSulfur   = "sulfur"
	VolcanoPaletteBlueFire = "blue-fire"
	VolcanoPaletteAsh      = "ash"
)

// Default parameters for procedural volcanic biome prop generation.
const (
	DefaultVolcanoType    = VolcanoTypeBasaltColumns
	DefaultVolcanoPalette = VolcanoPaletteMagma
	DefaultVolcanoGlow    = 2.0
	DefaultVolcanoSeed    = int64(1)
)

// VolcanoTypes returns all 7 supported volcanic biome prop presets in canonical order.
func VolcanoTypes() []string {
	return []string{
		VolcanoTypeBasaltColumns,
		VolcanoTypeLavaPool,
		VolcanoTypeObsidianSpire,
		VolcanoTypeMagmaFissure,
		VolcanoTypeCalderaVent,
		VolcanoTypeLavaBridge,
		VolcanoTypeVolcanoDiorama,
	}
}

// VolcanoPalettes returns all 4 supported volcanic palettes in canonical order.
func VolcanoPalettes() []string {
	return []string{
		VolcanoPaletteMagma,
		VolcanoPaletteSulfur,
		VolcanoPaletteBlueFire,
		VolcanoPaletteAsh,
	}
}

// DefaultVolcanoDimensions returns the default (width, depth, height) in metres for volcanoType.
func DefaultVolcanoDimensions(volcanoType string) (width, depth, height float64) {
	switch strings.ToLower(strings.TrimSpace(volcanoType)) {
	case VolcanoTypeLavaPool:
		return 5.0, 5.0, 1.4
	case VolcanoTypeObsidianSpire:
		return 2.4, 2.4, 3.8
	case VolcanoTypeMagmaFissure:
		return 5.2, 4.2, 1.2
	case VolcanoTypeCalderaVent:
		return 3.4, 3.4, 2.6
	case VolcanoTypeLavaBridge:
		return 6.4, 3.2, 3.0
	case VolcanoTypeVolcanoDiorama:
		return 8.0, 8.0, 4.2
	default: // basalt-columns
		return 3.6, 3.6, 2.8
	}
}

// VolcanoSpec configures procedural volcanic, lava, and basalt biome prop generation.
// All assets are ground-aligned with their bottom resting flush on Y = 0 and front facing +Z.
type VolcanoSpec struct {
	Type    string   `json:"type,omitempty"`
	Palette string   `json:"palette,omitempty"`
	Glow    *float64 `json:"glow,omitempty"`
	Width   float64  `json:"width,omitempty"`
	Depth   float64  `json:"depth,omitempty"`
	Height  float64  `json:"height,omitempty"`
	Seed    int64    `json:"seed,omitempty"`
}

// VolcanoStats summarizes a generated procedural volcanic biome prop asset.
type VolcanoStats struct {
	Type        string         `json:"type"`
	Palette     string         `json:"palette"`
	Glow        float64        `json:"glow"`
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

type volcPaletteTheme struct {
	basaltHex        string
	obsidianHex      string
	magmaHex         string
	magmaEmissiveHex string
	crustHex         string
	crustEmissiveHex string
	sulfurHex        string
	lightHex         string
	glowMult         float64
}

type volcMatDef struct {
	Color     math3d.Vec4 `json:"-" yaml:"-" xml:"-"`
	Roughness float32     `json:"-" yaml:"-" xml:"-"`
	Metallic  float32     `json:"-" yaml:"-" xml:"-"`
	Emissive  math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
}

type volcResolvedSpec struct {
	volcanoType string
	palette     string
	theme       volcPaletteTheme
	glow        float64
	width       float64
	depth       float64
	height      float64
	overrideW   bool
	overrideD   bool
	overrideH   bool
	seed        int64
}

func volcPaletteForTheme(name string) (volcPaletteTheme, bool) {
	switch name {
	case VolcanoPaletteMagma:
		return volcPaletteTheme{
			basaltHex:        "#262328",
			obsidianHex:      "#121118",
			magmaHex:         "#ff4d12",
			magmaEmissiveHex: "#ff5a14",
			crustHex:         "#302624",
			crustEmissiveHex: "#c8320a",
			sulfurHex:        "#7d6e4e",
			lightHex:         "#ff6420",
			glowMult:         1.0,
		}, true
	case VolcanoPaletteSulfur:
		return volcPaletteTheme{
			basaltHex:        "#2b2c24",
			obsidianHex:      "#141612",
			magmaHex:         "#d6e824",
			magmaEmissiveHex: "#e2f52a",
			crustHex:         "#383a26",
			crustEmissiveHex: "#9eb818",
			sulfurHex:        "#b8a638",
			lightHex:         "#d8f030",
			glowMult:         1.0,
		}, true
	case VolcanoPaletteBlueFire:
		return volcPaletteTheme{
			basaltHex:        "#1e232e",
			obsidianHex:      "#0d1018",
			magmaHex:         "#28a4ff",
			magmaEmissiveHex: "#3cc4ff",
			crustHex:         "#232c3d",
			crustEmissiveHex: "#1870d8",
			sulfurHex:        "#5a6c82",
			lightHex:         "#40b8ff",
			glowMult:         1.05,
		}, true
	case VolcanoPaletteAsh:
		return volcPaletteTheme{
			basaltHex:        "#363438",
			obsidianHex:      "#1c1b20",
			magmaHex:         "#b83a1e",
			magmaEmissiveHex: "#c43e1c",
			crustHex:         "#423c3c",
			crustEmissiveHex: "#6e2414",
			sulfurHex:        "#827e7a",
			lightHex:         "#d05228",
			glowMult:         0.55,
		}, true
	default:
		return volcPaletteTheme{}, false
	}
}

func volcResolveSpec(spec VolcanoSpec) (volcResolvedSpec, error) {
	vt := strings.ToLower(strings.TrimSpace(spec.Type))
	if vt == "" {
		vt = DefaultVolcanoType
	}
	validType := false
	for _, t := range VolcanoTypes() {
		if vt == t {
			validType = true
			break
		}
	}
	if !validType {
		return volcResolvedSpec{}, fmt.Errorf("scene: unknown volcano type %q (supported: %s)", spec.Type, strings.Join(VolcanoTypes(), ", "))
	}

	pal := strings.ToLower(strings.TrimSpace(spec.Palette))
	if pal == "" {
		pal = DefaultVolcanoPalette
	}
	theme, ok := volcPaletteForTheme(pal)
	if !ok {
		return volcResolvedSpec{}, fmt.Errorf("scene: unknown volcano palette %q (supported: %s)", spec.Palette, strings.Join(VolcanoPalettes(), ", "))
	}

	glow := DefaultVolcanoGlow
	if spec.Glow != nil {
		glow = *spec.Glow
	}
	if math.IsNaN(glow) || math.IsInf(glow, 0) || glow < 0 || glow > 4 {
		return volcResolvedSpec{}, fmt.Errorf("scene: volcano glow must be between 0 and 4, got %v", glow)
	}

	defW, defD, defH := DefaultVolcanoDimensions(vt)
	w, d, h := defW, defD, defH
	overrideW, overrideD, overrideH := false, false, false

	if spec.Width != 0 {
		if !sceneprop.IsPositiveFinite(spec.Width) {
			return volcResolvedSpec{}, fmt.Errorf("scene: volcano width must be positive, got %v", spec.Width)
		}
		w = spec.Width
		overrideW = true
	}
	if spec.Depth != 0 {
		if !sceneprop.IsPositiveFinite(spec.Depth) {
			return volcResolvedSpec{}, fmt.Errorf("scene: volcano depth must be positive, got %v", spec.Depth)
		}
		d = spec.Depth
		overrideD = true
	}
	if spec.Height != 0 {
		if !sceneprop.IsPositiveFinite(spec.Height) {
			return volcResolvedSpec{}, fmt.Errorf("scene: volcano height must be positive, got %v", spec.Height)
		}
		h = spec.Height
		overrideH = true
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultVolcanoSeed
	}

	return volcResolvedSpec{
		volcanoType: vt,
		palette:     pal,
		theme:       theme,
		glow:        glow,
		width:       w,
		depth:       d,
		height:      h,
		overrideW:   overrideW,
		overrideD:   overrideD,
		overrideH:   overrideH,
		seed:        seed,
	}, nil
}

// volcRNG is a deterministic xorshift64* PRNG for volcanic prop generation.
type volcRNG struct {
	state uint64
}

func volcNewRNG(seed int64) *volcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &volcRNG{state: s}
}

func (r *volcRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *volcRNG) Float64() float64 {
	return float64(r.NextU64()>>11) / (1 << 53)
}

func (r *volcRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Float64()*(hi-lo)
}

func volcHexColor(hex string) math3d.Vec4 {
	return sceneobject.FurnColor(hex)
}

func volcEmissive(hex string, scale float64) math3d.Vec3 {
	if scale <= 0 {
		return math3d.Vec3{}
	}
	return sceneobject.FurnEmissive(hex, float32(scale))
}

func volcNorm(v [3]float64) ([3]float64, float64) {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= 1e-12 {
		return [3]float64{0, 1, 0}, 0
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}, l
}

func volcCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func volcSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func volcAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func volcScale(v [3]float64, s float64) [3]float64 {
	return [3]float64{v[0] * s, v[1] * s, v[2] * s}
}

func volcBasis(dir [3]float64) (u, v [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u, _ = volcNorm(volcCross(ref, dir))
	v, _ = volcNorm(volcCross(dir, u))
	return u, v
}

// volcHash2D returns a deterministic pseudo-random value in [-1, 1] for 2D coordinates.
func volcHash2D(x, z float64, seed int64) float64 {
	s := math.Sin(x*12.9898+z*78.233+float64(seed)*37.719) * 43758.5453
	f := s - math.Floor(s)
	return f*2.0 - 1.0
}

// volcNoise2D returns smooth 2D value noise in [-1, 1].
func volcNoise2D(x, z float64, seed int64) float64 {
	ix := math.Floor(x)
	iz := math.Floor(z)
	fx := x - ix
	fz := z - iz
	ux := fx * fx * (3.0 - 2.0*fx)
	uz := fz * fz * (3.0 - 2.0*fz)

	n00 := volcHash2D(ix, iz, seed)
	n10 := volcHash2D(ix+1, iz, seed)
	n01 := volcHash2D(ix, iz+1, seed)
	n11 := volcHash2D(ix+1, iz+1, seed)

	nx0 := n00 + (n10-n00)*ux
	nx1 := n01 + (n11-n01)*ux
	return nx0 + (nx1-nx0)*uz
}

// volcFBM2D returns 3-octave fractal noise in roughly [-1, 1].
func volcFBM2D(x, z float64, seed int64) float64 {
	v := 0.55 * volcNoise2D(x, z, seed)
	v += 0.30 * volcNoise2D(x*2.07+5.3, z*2.07-3.1, seed+17)
	v += 0.15 * volcNoise2D(x*4.13-2.7, z*4.13+8.9, seed+31)
	return v
}

// volcMesh accumulates procedural triangle geometry for one material slot.
type volcMesh struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func (m *volcMesh) AddTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	e1 := volcSub(p1, p0)
	e2 := volcSub(p2, p0)
	n, l := volcNorm(volcCross(e1, e2))
	if l <= 1e-12 {
		return
	}
	base := uint32(len(m.Pos))
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	m.Pos = append(m.Pos,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
	)
	m.Nrm = append(m.Nrm, nv, nv, nv)
	m.Uv = append(m.Uv,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
	)
	m.Idx = append(m.Idx, base, base+1, base+2)
}

func (m *volcMesh) AddQuad(p0, p1, p2, p3 [3]float64, u0, v0, u1, v1 float64) {
	m.AddTri(p0, p1, p2, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1})
	m.AddTri(p0, p2, p3, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
}

// addPrism adds a vertical polygonal frustum/prism with flat outward normals.
func (m *volcMesh) AddPrism(cx, cz, y0, y1, rBot, rTop float64, sides int, rot float64, capBot, capTop bool) {
	if sides < 3 || y1 <= y0 {
		return
	}
	bot := make([][3]float64, sides)
	top := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		ang := rot + float64(i)/float64(sides)*2*math.Pi
		c, s := math.Cos(ang), math.Sin(ang)
		bot[i] = [3]float64{cx + c*rBot, y0, cz + s*rBot}
		top[i] = [3]float64{cx + c*rTop, y1, cz + s*rTop}
	}
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		// Outward winding around +Y: (bot[j], bot[i], top[i], top[j]).
		m.AddQuad(bot[j], bot[i], top[i], top[j], u0, 0, u1, 1)
	}
	if capTop && rTop > 1e-6 {
		center := [3]float64{cx, y1, cz}
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			a0 := rot + float64(i)/float64(sides)*2*math.Pi
			a1 := rot + float64(j)/float64(sides)*2*math.Pi
			m.AddTri(center, top[j], top[i],
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
			)
		}
	}
	if capBot && rBot > 1e-6 {
		center := [3]float64{cx, y0, cz}
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			a0 := rot + float64(i)/float64(sides)*2*math.Pi
			a1 := rot + float64(j)/float64(sides)*2*math.Pi
			m.AddTri(center, bot[i], bot[j],
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
			)
		}
	}
}

// addHexColumn builds a volcanic basalt hexagonal column with a beveled and optionally tilted fractured crown.
func (m *volcMesh) addHexColumn(cx, cz, y0, y1, radius, tiltX, tiltZ, bevelFrac float64, rot float64) {
	h := y1 - y0
	if h <= 1e-4 || radius <= 1e-4 {
		return
	}
	const sides = 6
	bevelH := min(h*0.14, radius*bevelFrac)
	yShoulder := y1 - bevelH
	rCrown := radius * 0.86

	bot := make([][3]float64, sides)
	shld := make([][3]float64, sides)
	top := make([][3]float64, sides)

	for i := 0; i < sides; i++ {
		ang := rot + float64(i)/float64(sides)*2*math.Pi
		c, s := math.Cos(ang), math.Sin(ang)
		bx, bz := c*radius, s*radius
		tx, tz := c*rCrown, s*rCrown
		slopeOffset := bx*tiltX + bz*tiltZ
		topSlopeOffset := tx*tiltX + tz*tiltZ
		bot[i] = [3]float64{cx + bx, y0, cz + bz}
		shld[i] = [3]float64{cx + bx, max(y0+0.02, yShoulder+slopeOffset*0.85), cz + bz}
		top[i] = [3]float64{cx + tx, max(y0+0.03, y1+topSlopeOffset), cz + tz}
	}

	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		m.AddQuad(bot[j], bot[i], shld[i], shld[j], u0, 0, u1, 0.85)
		m.AddQuad(shld[j], shld[i], top[i], top[j], u0, 0.85, u1, 1.0)
	}

	// Top cleaved cap (slightly concave/dish or flat center).
	centerTop := [3]float64{cx, y1, cz}
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		a0 := rot + float64(i)/float64(sides)*2*math.Pi
		a1 := rot + float64(j)/float64(sides)*2*math.Pi
		m.AddTri(centerTop, top[j], top[i],
			[2]float64{0.5, 0.5},
			[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
			[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
		)
	}
	// Bottom cap.
	centerBot := [3]float64{cx, y0, cz}
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		a0 := rot + float64(i)/float64(sides)*2*math.Pi
		a1 := rot + float64(j)/float64(sides)*2*math.Pi
		m.AddTri(centerBot, bot[i], bot[j],
			[2]float64{0.5, 0.5},
			[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
			[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
		)
	}
}

// addBeam adds a tapered polygonal beam/vein connecting p0 to p1.
func (m *volcMesh) AddBeam(p0, p1 [3]float64, r0, r1 float64, sides int) {
	dir, length := volcNorm(volcSub(p1, p0))
	if length <= 1e-6 || sides < 3 {
		return
	}
	u, v := volcBasis(dir)
	ring0 := make([][3]float64, sides)
	ring1 := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) / float64(sides) * 2 * math.Pi
		c, s := math.Cos(ang), math.Sin(ang)
		off0 := volcAdd(volcScale(u, c*r0), volcScale(v, s*r0))
		off1 := volcAdd(volcScale(u, c*r1), volcScale(v, s*r1))
		ring0[i] = volcAdd(p0, off0)
		ring1[i] = volcAdd(p1, off1)
	}
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		m.AddQuad(ring0[j], ring0[i], ring1[i], ring1[j], u0, 0, u1, 1)
	}
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		m.AddTri(p1, ring1[j], ring1[i], [2]float64{0.5, 0.5}, [2]float64{1, 0.5}, [2]float64{0.5, 1})
		m.AddTri(p0, ring0[i], ring0[j], [2]float64{0.5, 0.5}, [2]float64{0.5, 1}, [2]float64{1, 0.5})
	}
}

// addJaggedSpire builds a razor-sharp faceted obsidian volcanic glass spire along dir.
func (m *volcMesh) addJaggedSpire(origin, dir [3]float64, length, rBase, rMid float64, sides int, rot float64, rng *volcRNG) {
	d, l := volcNorm(dir)
	if l <= 1e-6 || length <= 1e-4 || sides < 3 {
		return
	}
	u, v := volcBasis(d)
	r0 := make([][3]float64, sides)
	r1 := make([][3]float64, sides)
	r2 := make([][3]float64, sides)

	t1 := 0.36
	t2 := 0.72
	twist1 := rng.RangeF(-0.14, 0.14)
	twist2 := twist1 + rng.RangeF(-0.12, 0.12)

	for i := 0; i < sides; i++ {
		ang := rot + float64(i)/float64(sides)*2*math.Pi
		// Alternate sharp knife ridges with narrower flanks.
		ridgeScale := 1.0
		if i%2 == 0 {
			ridgeScale = 1.18 + rng.RangeF(-0.08, 0.10)
		} else {
			ridgeScale = 0.78 + rng.RangeF(-0.08, 0.08)
		}
		rad0 := rBase * ridgeScale
		rad1 := rMid * ridgeScale
		rad2 := rMid * 0.42 * ridgeScale

		c0, s0 := math.Cos(ang), math.Sin(ang)
		c1, s1 := math.Cos(ang+twist1), math.Sin(ang+twist1)
		c2, s2 := math.Cos(ang+twist2), math.Sin(ang+twist2)

		pBase := origin
		pMid := volcAdd(origin, volcScale(d, length*t1))
		pUp := volcAdd(origin, volcScale(d, length*t2))

		r0[i] = volcAdd(pBase, volcAdd(volcScale(u, c0*rad0), volcScale(v, s0*rad0)))
		r1[i] = volcAdd(pMid, volcAdd(volcScale(u, c1*rad1), volcScale(v, s1*rad1)))
		r2[i] = volcAdd(pUp, volcAdd(volcScale(u, c2*rad2), volcScale(v, s2*rad2)))
	}
	apex := volcAdd(origin, volcScale(d, length))

	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		m.AddQuad(r0[j], r0[i], r1[i], r1[j], u0, 0, u1, 0.36)
		m.AddQuad(r1[j], r1[i], r2[i], r2[j], u0, 0.36, u1, 0.72)
		m.AddTri(r2[j], r2[i], apex, [2]float64{u0, 0.72}, [2]float64{u1, 0.72}, [2]float64{0.5 * (u0 + u1), 1.0})
		m.AddTri(origin, r0[i], r0[j], [2]float64{0.5, 0.5}, [2]float64{u0, 0}, [2]float64{u1, 0})
	}
}

// addRockChunk builds a faceted angular volcanic boulder centered at center.
func (m *volcMesh) AddRockChunk(center [3]float64, rx, ry, rz float64, rings, segs int, jagged float64, rng *volcRNG) {
	if rings < 2 || segs < 4 {
		return
	}
	grid := make([][][3]float64, rings+1)
	for ir := 0; ir <= rings; ir++ {
		v := float64(ir) / float64(rings)
		phi := (v - 0.5) * math.Pi
		cosP := math.Cos(phi)
		sinP := math.Sin(phi)
		grid[ir] = make([][3]float64, segs)
		for is := 0; is < segs; is++ {
			theta := float64(is) / float64(segs) * 2 * math.Pi
			nx := cosP * math.Cos(theta)
			ny := sinP
			nz := cosP * math.Sin(theta)
			disp := 1.0
			if ir > 0 && ir < rings {
				disp = 1.0 + rng.RangeF(-jagged, jagged)
			} else {
				disp = 0.85 + rng.RangeF(-jagged*0.3, jagged*0.3)
			}
			// Flatten underside slightly so boulders sit naturally.
			yScale := ry
			if ny < 0 {
				yScale *= 0.65
			}
			grid[ir][is] = [3]float64{
				center[0] + nx*rx*disp,
				center[1] + ny*yScale*disp,
				center[2] + nz*rz*disp,
			}
		}
	}
	// Make poles single shared positions.
	botPole := [3]float64{center[0], center[1] - ry*0.60, center[2]}
	topPole := [3]float64{center[0], center[1] + ry*0.92, center[2]}
	for is := 0; is < segs; is++ {
		js := (is + 1) % segs
		u0 := float64(is) / float64(segs)
		u1 := float64(is+1) / float64(segs)
		// Bottom fan.
		m.AddTri(botPole, grid[1][is], grid[1][js], [2]float64{0.5, 0}, [2]float64{u0, 0.2}, [2]float64{u1, 0.2})
		// Middle bands.
		for ir := 1; ir < rings-1; ir++ {
			v0 := float64(ir) / float64(rings)
			v1 := float64(ir+1) / float64(rings)
			m.AddQuad(grid[ir][js], grid[ir][is], grid[ir+1][is], grid[ir+1][js], u0, v0, u1, v1)
		}
		// Top fan.
		m.AddTri(grid[rings-1][js], grid[rings-1][is], topPole, [2]float64{u0, 0.8}, [2]float64{u1, 0.8}, [2]float64{0.5, 1.0})
	}
}

// addLavaDisk adds a flat-faceted rippled molten lava disk with a solid underside.
func (m *volcMesh) addLavaDisk(cx, cz, y, radius float64, rings, segs int, rippleAmp float64, seed int64) {
	if rings < 1 || segs < 6 || radius <= 1e-4 {
		return
	}
	pts := make([][][3]float64, rings+1)
	pts[0] = [][3]float64{{cx, y + rippleAmp*volcNoise2D(cx*1.7, cz*1.7, seed), cz}}
	for ir := 1; ir <= rings; ir++ {
		frac := float64(ir) / float64(rings)
		r := radius * frac
		pts[ir] = make([][3]float64, segs)
		for is := 0; is < segs; is++ {
			ang := float64(is) / float64(segs) * 2 * math.Pi
			px := cx + math.Cos(ang)*r
			pz := cz + math.Sin(ang)*r
			n := volcNoise2D(px*1.9, pz*1.9, seed)
			edgeFade := 1.0 - 0.5*frac
			pts[ir][is] = [3]float64{px, y + rippleAmp*n*edgeFade, pz}
		}
	}
	// Inner fan (+Y normal).
	for is := 0; is < segs; is++ {
		js := (is + 1) % segs
		a0 := float64(is) / float64(segs) * 2 * math.Pi
		a1 := float64(js) / float64(segs) * 2 * math.Pi
		m.AddTri(pts[0][0], pts[1][js], pts[1][is],
			[2]float64{0.5, 0.5},
			[2]float64{0.5 + 0.25*math.Cos(a1), 0.5 + 0.25*math.Sin(a1)},
			[2]float64{0.5 + 0.25*math.Cos(a0), 0.5 + 0.25*math.Sin(a0)},
		)
	}
	// Concentric rings (+Y normal).
	for ir := 1; ir < rings; ir++ {
		f0 := 0.5 * float64(ir) / float64(rings)
		f1 := 0.5 * float64(ir+1) / float64(rings)
		for is := 0; is < segs; is++ {
			js := (is + 1) % segs
			a0 := float64(is) / float64(segs) * 2 * math.Pi
			a1 := float64(js) / float64(segs) * 2 * math.Pi
			m.AddTri(pts[ir][is], pts[ir][js], pts[ir+1][js],
				[2]float64{0.5 + f0*math.Cos(a0), 0.5 + f0*math.Sin(a0)},
				[2]float64{0.5 + f0*math.Cos(a1), 0.5 + f0*math.Sin(a1)},
				[2]float64{0.5 + f1*math.Cos(a1), 0.5 + f1*math.Sin(a1)},
			)
			m.AddTri(pts[ir][is], pts[ir+1][js], pts[ir+1][is],
				[2]float64{0.5 + f0*math.Cos(a0), 0.5 + f0*math.Sin(a0)},
				[2]float64{0.5 + f1*math.Cos(a1), 0.5 + f1*math.Sin(a1)},
				[2]float64{0.5 + f1*math.Cos(a0), 0.5 + f1*math.Sin(a0)},
			)
		}
	}
}

// addHeightSlab adds a closed displaced rectangular slab with top surface, bottom plane at yBot, and 4 side skirts.
func (m *volcMesh) addHeightSlab(nx, nz int, x0, x1, z0, z1, yBot float64, yTopFn func(x, z float64) float64) {
	if nx < 1 || nz < 1 {
		return
	}
	top := make([][][3]float64, nz+1)
	bot := make([][][3]float64, nz+1)
	for iz := 0; iz <= nz; iz++ {
		tz := float64(iz) / float64(nz)
		z := z0 + (z1-z0)*tz
		top[iz] = make([][3]float64, nx+1)
		bot[iz] = make([][3]float64, nx+1)
		for ix := 0; ix <= nx; ix++ {
			tx := float64(ix) / float64(nx)
			x := x0 + (x1-x0)*tx
			yt := max(yBot+0.02, yTopFn(x, z))
			top[iz][ix] = [3]float64{x, yt, z}
			bot[iz][ix] = [3]float64{x, yBot, z}
		}
	}
	// Top & bottom surfaces.
	for iz := 0; iz < nz; iz++ {
		v0 := float64(iz) / float64(nz)
		v1 := float64(iz+1) / float64(nz)
		for ix := 0; ix < nx; ix++ {
			u0 := float64(ix) / float64(nx)
			u1 := float64(ix+1) / float64(nx)
			// +Y normal: (0,0) -> (0,1) -> (1,1) -> (1,0)
			m.AddQuad(top[iz][ix], top[iz+1][ix], top[iz+1][ix+1], top[iz][ix+1], u0, v0, u1, v1)
			// -Y normal:
			m.AddQuad(bot[iz][ix], bot[iz][ix+1], bot[iz+1][ix+1], bot[iz+1][ix], u0, v0, u1, v1)
		}
	}
	// Front (z = z1, +Z normal) and back (z = z0, -Z normal) skirts.
	for ix := 0; ix < nx; ix++ {
		u0 := float64(ix) / float64(nx)
		u1 := float64(ix+1) / float64(nx)
		m.AddQuad(bot[nz][ix], bot[nz][ix+1], top[nz][ix+1], top[nz][ix], u0, 0, u1, 1)
		m.AddQuad(bot[0][ix+1], bot[0][ix], top[0][ix], top[0][ix+1], u0, 0, u1, 1)
	}
	// Right (x = x1, +X normal) and left (x = x0, -X normal) skirts.
	for iz := 0; iz < nz; iz++ {
		v0 := float64(iz) / float64(nz)
		v1 := float64(iz+1) / float64(nz)
		m.AddQuad(bot[iz+1][nx], bot[iz][nx], top[iz][nx], top[iz+1][nx], v0, 0, v1, 1)
		m.AddQuad(bot[iz][0], bot[iz+1][0], top[iz+1][0], top[iz][0], v0, 0, v1, 1)
	}
}

// addVolcanoRing adds a closed volumetric annular crater/rim ring with outer slope, rugged crest, inner throat, and base.
func (m *volcMesh) addVolcanoRing(cx, cz, yBase, yInnerFloor, rOuterBot, rOuterTop, rInnerTop, rInnerBot, rimH float64, segs int, jagged float64, seed int64) {
	if segs < 6 {
		return
	}
	ob := make([][3]float64, segs)
	ot := make([][3]float64, segs)
	it := make([][3]float64, segs)
	ib := make([][3]float64, segs)

	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2 * math.Pi
		c, s := math.Cos(ang), math.Sin(ang)
		nRad := 1.0 + jagged*0.35*volcNoise2D(c*2.4, s*2.4, seed)
		nH := 1.0 + jagged*0.42*volcNoise2D(c*3.1+4.2, s*3.1-2.1, seed+13)
		hVal := max(yBase+0.12, yBase+rimH*nH)
		ob[i] = [3]float64{cx + c*rOuterBot*nRad, yBase, cz + s*rOuterBot*nRad}
		ot[i] = [3]float64{cx + c*rOuterTop*nRad, hVal, cz + s*rOuterTop*nRad}
		it[i] = [3]float64{cx + c*rInnerTop*nRad, hVal * 0.96, cz + s*rInnerTop*nRad}
		ib[i] = [3]float64{cx + c*rInnerBot*nRad, yInnerFloor, cz + s*rInnerBot*nRad}
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		// Outer slope (outward normal).
		m.AddQuad(ob[j], ob[i], ot[i], ot[j], u0, 0, u1, 0.5)
		// Rim crest (+Y normal).
		m.AddQuad(ot[j], ot[i], it[i], it[j], u0, 0.5, u1, 0.7)
		// Inner throat wall (inward toward center).
		m.AddQuad(it[j], it[i], ib[i], ib[j], u0, 0.7, u1, 1.0)
		// Bottom base ring (-Y normal).
		m.AddQuad(ib[j], ib[i], ob[i], ob[j], u0, 0, u1, 0.25)
	}
}

type volcBuilders struct {
	basalt   volcMesh
	obsidian volcMesh
	magma    volcMesh
	crust    volcMesh
	sulfur   volcMesh
}

func (vb *volcBuilders) AllMeshes() []*volcMesh {
	return []*volcMesh{&vb.basalt, &vb.obsidian, &vb.magma, &vb.crust, &vb.sulfur}
}

// BuildVolcano generates a procedural volcanic, lava, or basalt biome prop as a ground-aligned Scene.
func BuildVolcano(spec VolcanoSpec) (*sceneclothedit1.Scene, VolcanoStats, error) {
	norm, err := volcResolveSpec(spec)
	if err != nil {
		return nil, VolcanoStats{}, err
	}

	rng := volcNewRNG(norm.seed)
	var vb volcBuilders

	switch norm.volcanoType {
	case VolcanoTypeBasaltColumns:
		volcBuildBasaltColumns(&vb, norm.width, norm.depth, norm.height, norm.seed, rng)
	case VolcanoTypeLavaPool:
		volcBuildLavaPool(&vb, norm.width, norm.depth, norm.height, norm.seed, rng)
	case VolcanoTypeObsidianSpire:
		volcBuildObsidianSpire(&vb, norm.width, norm.depth, norm.height, norm.seed, rng)
	case VolcanoTypeMagmaFissure:
		volcBuildMagmaFissure(&vb, norm.width, norm.depth, norm.height, norm.seed, rng)
	case VolcanoTypeCalderaVent:
		volcBuildCalderaVent(&vb, norm.width, norm.depth, norm.height, norm.seed, rng)
	case VolcanoTypeLavaBridge:
		volcBuildLavaBridge(&vb, norm.width, norm.depth, norm.height, norm.seed, rng)
	case VolcanoTypeVolcanoDiorama:
		volcBuildVolcanoDiorama(&vb, norm.width, norm.depth, norm.height, norm.seed, rng)
	}

	// Ground-align lowest vertex to Y = 0 and apply any explicit dimension overrides.
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	for _, vm := range vb.AllMeshes() {
		for _, p := range vm.Pos {
			minX = min(minX, float64(p.X))
			minY = min(minY, float64(p.Y))
			minZ = min(minZ, float64(p.Z))
			maxX = max(maxX, float64(p.X))
			maxY = max(maxY, float64(p.Y))
			maxZ = max(maxZ, float64(p.Z))
		}
	}
	if !math.IsInf(minY, 1) && !math.IsInf(maxY, -1) {
		rawW := maxX - minX
		rawH := maxY - minY
		rawD := maxZ - minZ
		cx := 0.5 * (minX + maxX)
		cz := 0.5 * (minZ + maxZ)

		sx, sy, sz := 1.0, 1.0, 1.0
		if norm.overrideW && rawW > 1e-6 {
			sx = norm.width / rawW
		}
		if norm.overrideH && rawH > 1e-6 {
			sy = norm.height / rawH
		}
		if norm.overrideD && rawD > 1e-6 {
			sz = norm.depth / rawD
		}
		nonUniform := math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6

		for _, vm := range vb.AllMeshes() {
			for i := range vm.Pos {
				vm.Pos[i].X = float32((float64(vm.Pos[i].X) - cx) * sx)
				vm.Pos[i].Y = float32((float64(vm.Pos[i].Y) - minY) * sy)
				vm.Pos[i].Z = float32((float64(vm.Pos[i].Z) - cz) * sz)
				if nonUniform {
					nx := float64(vm.Nrm[i].X) / sx
					ny := float64(vm.Nrm[i].Y) / sy
					nz := float64(vm.Nrm[i].Z) / sz
					nn, _ := volcNorm([3]float64{nx, ny, nz})
					vm.Nrm[i] = math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])}
				}
			}
		}
	}

	t := norm.theme
	effGlow := norm.glow * t.glowMult

	type volcSlot struct {
		name string
		mesh *volcMesh
		mat  volcMatDef
	}
	slots := []volcSlot{
		{
			name: "basalt_rock",
			mesh: &vb.basalt,
			mat: volcMatDef{
				Color:     volcHexColor(t.basaltHex),
				Roughness: 0.88,
				Metallic:  0.04,
			},
		},
		{
			name: "obsidian_glass",
			mesh: &vb.obsidian,
			mat: volcMatDef{
				Color:     volcHexColor(t.obsidianHex),
				Roughness: 0.12,
				Metallic:  0.15,
			},
		},
		{
			name: "molten_magma",
			mesh: &vb.magma,
			mat: volcMatDef{
				Color:     volcHexColor(t.magmaHex),
				Roughness: 0.24,
				Metallic:  0.02,
				Emissive:  volcEmissive(t.magmaEmissiveHex, effGlow*1.65),
			},
		},
		{
			name: "lava_crust",
			mesh: &vb.crust,
			mat: volcMatDef{
				Color:     volcHexColor(t.crustHex),
				Roughness: 0.78,
				Metallic:  0.05,
				Emissive:  volcEmissive(t.crustEmissiveHex, effGlow*0.28),
			},
		},
		{
			name: "sulfur_ash",
			mesh: &vb.sulfur,
			mat: volcMatDef{
				Color:     volcHexColor(t.sulfurHex),
				Roughness: 0.92,
				Metallic:  0.02,
			},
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
		bounds      = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.mesh.Pos) == 0 || len(sl.mesh.Idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.mesh.Pos,
			Normals:   sl.mesh.Nrm,
			UVs:       sl.mesh.Uv,
			Indices:   authorwinding.FaceOutward(sl.mesh.Pos, sl.mesh.Nrm, sl.mesh.Idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, VolcanoStats{}, fmt.Errorf("scene: volcano %s %s tangents: %w", norm.volcanoType, sl.name, err)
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
		return nil, VolcanoStats{}, fmt.Errorf("scene: volcano %q (%s) produced no geometry", norm.volcanoType, norm.palette)
	}

	nodeName := "volcano_" + norm.volcanoType + "_" + norm.palette
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, VolcanoStats{}, err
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
	stats := VolcanoStats{
		Type:        norm.volcanoType,
		Palette:     norm.palette,
		Glow:        norm.glow,
		Width:       bounds.Max[0] - bounds.Min[0],
		Depth:       bounds.Max[2] - bounds.Min[2],
		Height:      bounds.Max[1] - bounds.Min[1],
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}
	return sc, stats, nil
}

// ---------------------------------------------------------------------------
// Preset 1: basalt-columns — Giant's Causeway staggered hex basalt columns + magma cracks
// ---------------------------------------------------------------------------

func volcBuildBasaltColumns(vb *volcBuilders, w, d, h float64, seed int64, rng *volcRNG) {
	rx := w * 0.48
	rz := d * 0.48
	colR := min(w, d) * 0.115
	dx := colR * 1.82
	dz := colR * 1.58

	// Glowing magma base bed visible in the cracks between hexagonal columns.
	vb.magma.AddPrism(0, 0, 0, h*0.055, min(rx, rz)*0.86, min(rx, rz)*0.82, 8, math.Pi/8, true, true)
	vb.crust.AddPrism(0, 0, 0, h*0.032, min(rx, rz)*0.96, min(rx, rz)*0.90, 8, math.Pi/8, true, true)

	// Staggered hexagonal lattice of basalt columns.
	for row := -3; row <= 3; row++ {
		for col := -3; col <= 3; col++ {
			ox := float64(col)*dx + float64(row%2)*dx*0.5
			oz := float64(row) * dz
			normDist := math.Sqrt((ox*ox)/(rx*rx) + (oz*oz)/(rz*rz))
			if normDist > 0.94 {
				continue
			}
			// Falloff from center/back-center toward front/edges with stepped variation.
			peakShift := math.Sqrt(math.Pow((ox+rx*0.12)/rx, 2) + math.Pow((oz+rz*0.15)/rz, 2))
			baseFrac := max(0.14, 1.0-peakShift*0.78)
			colH := h * baseFrac * rng.RangeF(0.76, 1.08)
			colH = min(colH, h)

			rLocal := colR * rng.RangeF(0.90, 1.04)
			tiltX := rng.RangeF(-0.14, 0.14)
			tiltZ := rng.RangeF(-0.14, 0.14)

			target := &vb.basalt
			if normDist > 0.72 && rng.Float64() < 0.30 {
				target = &vb.crust
			} else if normDist < 0.42 && rng.Float64() < 0.22 {
				target = &vb.obsidian
			}
			target.addHexColumn(ox, oz, 0, colH, rLocal, tiltX, tiltZ, 0.28, math.Pi/6)

			// Thin glowing magma collar seam around lower bases of inner columns.
			if normDist < 0.65 && rng.Float64() < 0.45 {
				ang := rng.RangeF(0, 2*math.Pi)
				p0 := [3]float64{ox + math.Cos(ang)*rLocal*0.85, h * 0.04, oz + math.Sin(ang)*rLocal*0.85}
				p1 := [3]float64{ox + math.Cos(ang+0.9)*rLocal*1.05, h * 0.09, oz + math.Sin(ang+0.9)*rLocal*1.05}
				vb.magma.AddBeam(p0, p1, colR*0.12, colR*0.07, 4)
			}
		}
	}

	// Scattered sulfur/ash scree chunks around the perimeter of the column cluster.
	for i := 0; i < 8; i++ {
		ang := float64(i)/8.0*2*math.Pi + rng.RangeF(-0.2, 0.2)
		dist := rng.RangeF(0.78, 0.96)
		px := math.Cos(ang) * rx * dist
		pz := math.Sin(ang) * rz * dist
		sr := colR * rng.RangeF(0.38, 0.68)
		vb.sulfur.AddRockChunk([3]float64{px, sr * 0.45, pz}, sr*1.1, sr*0.65, sr*0.95, 3, 6, 0.24, rng)
	}
}

// ---------------------------------------------------------------------------
// Preset 2: lava-pool — jagged dark crater rim + glowing lava lake + crust islands
// ---------------------------------------------------------------------------

func volcBuildLavaPool(vb *volcBuilders, w, d, h float64, seed int64, rng *volcRNG) {
	outerR := min(w, d) * 0.48
	innerR := outerR * 0.62
	lavaY := h * 0.34

	// Main jagged basalt crater rim enclosing the pool.
	vb.basalt.addVolcanoRing(0, 0, 0, lavaY*0.45, outerR, outerR*0.80, innerR, innerR*0.92, h*0.88, 22, 0.42, seed)

	// Glowing molten lava lake filling the basin.
	vb.magma.addLavaDisk(0, 0, lavaY, innerR*1.02, 4, 22, h*0.035, seed+7)

	// Floating cooled lava crust islands on the molten surface.
	islandCount := 5
	for i := 0; i < islandCount; i++ {
		ang := float64(i)/float64(islandCount)*2*math.Pi + rng.RangeF(-0.35, 0.35)
		dist := innerR * rng.RangeF(0.18, 0.64)
		ix := math.Cos(ang) * dist
		iz := math.Sin(ang) * dist
		ir := innerR * rng.RangeF(0.14, 0.24)
		ih := h * rng.RangeF(0.08, 0.16)
		vb.crust.AddPrism(ix, iz, lavaY-h*0.05, lavaY+ih, ir, ir*0.82, 6+i%3, rng.RangeF(0, math.Pi), true, true)
	}

	// Jagged obsidian rock teeth jutting along the crater rim.
	for i := 0; i < 9; i++ {
		ang := float64(i)/9.0*2*math.Pi + rng.RangeF(-0.18, 0.18)
		rPos := outerR * rng.RangeF(0.70, 0.86)
		ox := math.Cos(ang) * rPos
		oz := math.Sin(ang) * rPos
		dir := [3]float64{math.Cos(ang) * 0.22, 0.96, math.Sin(ang) * 0.22}
		vb.obsidian.addJaggedSpire(
			[3]float64{ox, h * 0.36, oz},
			dir,
			h*rng.RangeF(0.38, 0.68),
			outerR*0.075, outerR*0.048,
			5, rng.RangeF(0, math.Pi), rng,
		)
	}

	// Crusted sulfur/ash deposits along the outer slope and inner rim lip.
	for i := 0; i < 10; i++ {
		ang := float64(i)/10.0*2*math.Pi + rng.RangeF(-0.15, 0.15)
		rPos := outerR * rng.RangeF(0.84, 0.98)
		sr := outerR * rng.RangeF(0.07, 0.12)
		vb.sulfur.AddRockChunk([3]float64{math.Cos(ang) * rPos, sr * 0.55, math.Sin(ang) * rPos}, sr*1.2, sr*0.7, sr, 3, 6, 0.26, rng)
	}
}

// ---------------------------------------------------------------------------
// Preset 3: obsidian-spire — razor-sharp faceted black glass spires + ember veins
// ---------------------------------------------------------------------------

func volcBuildObsidianSpire(vb *volcBuilders, w, d, h float64, seed int64, rng *volcRNG) {
	baseR := min(w, d) * 0.46

	// Fractured dark basalt & lava-crust rock plinth with glowing magma heart beneath.
	vb.basalt.AddPrism(0, 0, 0, h*0.12, baseR, baseR*0.78, 8, math.Pi/8, true, true)
	vb.crust.AddPrism(0, 0, h*0.04, h*0.16, baseR*0.82, baseR*0.64, 7, 0.2, true, true)
	vb.magma.addLavaDisk(0, 0, h*0.165, baseR*0.58, 3, 14, h*0.015, seed+19)

	// Central towering razor-sharp obsidian spire.
	vb.obsidian.addJaggedSpire(
		[3]float64{0, h * 0.08, 0},
		[3]float64{rng.RangeF(-0.05, 0.05), 1.0, rng.RangeF(-0.05, 0.05)},
		h*0.92, baseR*0.36, baseR*0.24, 6, rng.RangeF(0, math.Pi), rng,
	)

	// Flanking secondary obsidian spires bursting outward.
	spireCount := 7
	for i := 0; i < spireCount; i++ {
		ang := float64(i)/float64(spireCount)*2*math.Pi + rng.RangeF(-0.20, 0.20)
		dist := baseR * rng.RangeF(0.24, 0.56)
		lean := rng.RangeF(0.22, 0.48)
		origin := [3]float64{math.Cos(ang) * dist, h * 0.06, math.Sin(ang) * dist}
		dir := [3]float64{math.Cos(ang) * lean, 1.0, math.Sin(ang) * lean}
		sLen := h * rng.RangeF(0.36, 0.68)
		rB := baseR * rng.RangeF(0.14, 0.22)
		vb.obsidian.addJaggedSpire(origin, dir, sLen, rB, rB*0.65, 5+i%2, rng.RangeF(0, math.Pi), rng)

		// Glowing ember fracture veins climbing the lower third of each spire.
		p0 := [3]float64{math.Cos(ang) * dist * 0.72, h * 0.14, math.Sin(ang) * dist * 0.72}
		p1 := [3]float64{math.Cos(ang) * (dist + lean*sLen*0.32), h*0.14 + sLen*0.34, math.Sin(ang) * (dist + lean*sLen*0.32)}
		vb.magma.AddBeam(p0, p1, baseR*0.036, baseR*0.016, 4)
	}

	// Central ember fracture veins snaking up the main spire.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + 0.35
		p0 := [3]float64{math.Cos(ang) * baseR * 0.34, h * 0.12, math.Sin(ang) * baseR * 0.34}
		pMid := [3]float64{math.Cos(ang+0.22) * baseR * 0.26, h * 0.34, math.Sin(ang+0.22) * baseR * 0.26}
		pTop := [3]float64{math.Cos(ang+0.10) * baseR * 0.16, h * 0.54, math.Sin(ang+0.10) * baseR * 0.16}
		vb.magma.AddBeam(p0, pMid, baseR*0.038, baseR*0.026, 4)
		vb.magma.AddBeam(pMid, pTop, baseR*0.026, baseR*0.012, 4)
	}

	// Ash-dusted basalt boulders bracing the plinth.
	for i := 0; i < 6; i++ {
		ang := float64(i)/6.0*2*math.Pi + rng.RangeF(-0.2, 0.2)
		sr := baseR * rng.RangeF(0.16, 0.26)
		vb.sulfur.AddRockChunk([3]float64{math.Cos(ang) * baseR * 0.78, sr * 0.50, math.Sin(ang) * baseR * 0.78}, sr*1.15, sr*0.7, sr*0.95, 3, 6, 0.25, rng)
	}
}

// ---------------------------------------------------------------------------
// Preset 4: magma-fissure — split volcanic ground slab + recessed glowing lava rift
// ---------------------------------------------------------------------------

func volcBuildMagmaFissure(vb *volcBuilders, w, d, h float64, seed int64, rng *volcRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	riftCenter := func(z float64) float64 {
		return w * 0.11 * math.Sin(z*math.Pi/halfD+float64(seed%7)*0.4)
	}
	riftHalfWidth := func(z float64) float64 {
		t := 0.5 + 0.5*math.Cos(z*2.1/halfD)
		return w * (0.10 + 0.06*t)
	}

	// Recessed glowing molten magma floor spanning the base of the trench.
	vb.magma.addHeightSlab(10, 14, -halfW*0.48, halfW*0.48, -halfD*0.96, halfD*0.96, 0, func(x, z float64) float64 {
		return h*0.24 + h*0.03*volcNoise2D(x*1.8, z*1.8, seed+3)
	})

	// Left split dark volcanic ground slab with raised scorched ridge along the rift lip.
	vb.basalt.addHeightSlab(10, 14, -halfW, -w*0.06, -halfD, halfD, 0, func(x, z float64) float64 {
		rc := riftCenter(z)
		rw := riftHalfWidth(z)
		edgeX := rc - rw
		distFromLip := max(0, edgeX-x)
		if x > edgeX {
			return h * 0.12
		}
		ridge := math.Exp(-distFromLip*distFromLip/(w*w*0.045)) * h * 0.34
		n := volcFBM2D(x*1.1, z*1.1, seed+11) * h * 0.14
		return max(h*0.32, h*0.54+ridge+n)
	})

	// Right split dark volcanic ground slab with raised scorched ridge along the rift lip.
	vb.basalt.addHeightSlab(10, 14, w*0.06, halfW, -halfD, halfD, 0, func(x, z float64) float64 {
		rc := riftCenter(z)
		rw := riftHalfWidth(z)
		edgeX := rc + rw
		distFromLip := max(0, x-edgeX)
		if x < edgeX {
			return h * 0.12
		}
		ridge := math.Exp(-distFromLip*distFromLip/(w*w*0.045)) * h * 0.34
		n := volcFBM2D(x*1.1+3.7, z*1.1-2.1, seed+23) * h * 0.14
		return max(h*0.32, h*0.54+ridge+n)
	})

	// Scorched lava-crust slabs & broken bridge chunks perched along the rift walls.
	for i := 0; i < 8; i++ {
		tz := -0.82 + float64(i)/7.0*1.64
		z := tz * halfD
		rc := riftCenter(z)
		rw := riftHalfWidth(z)
		side := 1.0
		if i%2 == 0 {
			side = -1.0
		}
		px := rc + side*(rw*rng.RangeF(0.72, 1.15))
		sr := w * rng.RangeF(0.055, 0.095)
		vb.crust.AddRockChunk([3]float64{px, h * 0.56, z}, sr*1.2, h*0.18, sr*1.1, 3, 6, 0.28, rng)
	}

	// Jagged obsidian shards and sulfur-crusted vent stones flanking the scorched ridges.
	for i := 0; i < 6; i++ {
		tz := -0.75 + float64(i)/5.0*1.50
		z := tz * halfD
		rc := riftCenter(z)
		rw := riftHalfWidth(z)
		side := 1.0
		if i%2 == 1 {
			side = -1.0
		}
		ox := rc + side*(rw+w*rng.RangeF(0.08, 0.22))
		vb.obsidian.addJaggedSpire(
			[3]float64{ox, h * 0.48, z},
			[3]float64{side * 0.25, 0.95, rng.RangeF(-0.15, 0.15)},
			h*rng.RangeF(0.32, 0.52),
			w*0.045, w*0.028, 5, rng.RangeF(0, math.Pi), rng,
		)
		sx := rc - side*(rw+w*rng.RangeF(0.12, 0.26))
		sr := w * rng.RangeF(0.05, 0.08)
		vb.sulfur.AddRockChunk([3]float64{sx, h * 0.58, z}, sr, h*0.16, sr, 3, 6, 0.25, rng)
	}
}

// ---------------------------------------------------------------------------
// Preset 5: caldera-vent — smoking volcanic fumarole / miniature magma vent cone
// ---------------------------------------------------------------------------

func volcBuildCalderaVent(vb *volcBuilders, w, d, h float64, seed int64, rng *volcRNG) {
	baseR := min(w, d) * 0.48
	topR := baseR * 0.38
	throatR := topR * 0.66

	// Main conical basalt vent body with recessed hollow throat.
	vb.basalt.addVolcanoRing(0, 0, 0, h*0.42, baseR, topR, throatR, throatR*0.72, h*0.92, 20, 0.32, seed)

	// Glowing molten magma plug inside the recessed vent throat.
	vb.magma.addLavaDisk(0, 0, h*0.64, throatR*0.95, 3, 16, h*0.045, seed+5)

	// Crusted sulfur & ash collar rim crowning the fumarole mouth.
	vb.sulfur.addVolcanoRing(0, 0, h*0.78, h*0.74, topR*1.06, topR*0.94, throatR*0.96, throatR*0.86, h*0.18, 18, 0.38, seed+29)

	// Cooled lava flow tongues & glowing magma fissure veins running down the cone flanks.
	for i := 0; i < 6; i++ {
		ang := float64(i)/6.0*2*math.Pi + rng.RangeF(-0.18, 0.18)
		c, s := math.Cos(ang), math.Sin(ang)
		pTop := [3]float64{c * topR * 0.92, h * 0.86, s * topR * 0.92}
		pMid := [3]float64{c * (topR + baseR) * 0.48, h * 0.44, s * (topR + baseR) * 0.48}
		pBot := [3]float64{c * baseR * 0.94, h * 0.06, s * baseR * 0.94}
		if i%2 == 0 {
			// Glowing magma overflow rivulet.
			vb.magma.AddBeam(pTop, pMid, baseR*0.048, baseR*0.056, 5)
			vb.magma.AddBeam(pMid, pBot, baseR*0.056, baseR*0.072, 5)
		} else {
			// Solidified lava crust buttress ridge.
			vb.crust.AddBeam(pTop, pMid, baseR*0.085, baseR*0.11, 5)
			vb.crust.AddBeam(pMid, pBot, baseR*0.11, baseR*0.14, 5)
		}
	}

	// Small obsidian jagged teeth around the outer base & mid-slope.
	for i := 0; i < 6; i++ {
		ang := float64(i)/6.0*2*math.Pi + 0.25 + rng.RangeF(-0.15, 0.15)
		rPos := baseR * rng.RangeF(0.72, 0.92)
		vb.obsidian.addJaggedSpire(
			[3]float64{math.Cos(ang) * rPos, h * 0.05, math.Sin(ang) * rPos},
			[3]float64{math.Cos(ang) * 0.25, 0.96, math.Sin(ang) * 0.25},
			h*rng.RangeF(0.22, 0.38),
			baseR*0.075, baseR*0.048, 5, rng.RangeF(0, math.Pi), rng,
		)
	}
}

// ---------------------------------------------------------------------------
// Preset 6: lava-bridge — natural jagged basalt arch over a glowing magma channel
// ---------------------------------------------------------------------------

func volcBuildLavaBridge(vb *volcBuilders, w, d, h float64, seed int64, rng *volcRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	channelHalfW := w * 0.24

	// Glowing molten magma river channel running along Z beneath the arch.
	vb.magma.addHeightSlab(8, 12, -channelHalfW*1.15, channelHalfW*1.15, -halfD, halfD, 0, func(x, z float64) float64 {
		return h*0.11 + h*0.025*volcNoise2D(x*1.6, z*1.6, seed+7)
	})

	// Floating cooled crust slabs drifting in the magma river.
	for i := 0; i < 4; i++ {
		tz := -0.72 + float64(i)/3.0*1.44
		cx := rng.RangeF(-channelHalfW*0.55, channelHalfW*0.55)
		sr := channelHalfW * rng.RangeF(0.18, 0.30)
		vb.crust.AddPrism(cx, tz*halfD, h*0.08, h*0.16, sr, sr*0.84, 6, rng.RangeF(0, math.Pi), true, true)
	}

	// Left and right basalt riverbank abutments.
	vb.basalt.addHeightSlab(5, 8, -halfW, -channelHalfW*0.92, -halfD, halfD, 0, func(x, z float64) float64 {
		return h*0.42 + h*0.10*volcFBM2D(x*1.2, z*1.2, seed+11)
	})
	vb.basalt.addHeightSlab(5, 8, channelHalfW*0.92, halfW, -halfD, halfD, 0, func(x, z float64) float64 {
		return h*0.42 + h*0.10*volcFBM2D(x*1.2+4.1, z*1.2-1.9, seed+19)
	})

	// Natural jagged basalt arch spanning across X over the magma channel.
	segs := 14
	archSpan := halfW * 0.86
	archCrownY := h * 0.88
	archBaseY := h * 0.36
	archHalfZ := halfD * 0.52

	// Build segmented craggy arch ribs (watertight hexahedral/prismatic voussoir blocks).
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		x0 := -archSpan + 2*archSpan*t0
		x1 := -archSpan + 2*archSpan*t1
		arc0 := math.Sin(t0 * math.Pi)
		arc1 := math.Sin(t1 * math.Pi)

		yTop0 := archBaseY + (archCrownY-archBaseY)*math.Pow(arc0, 0.72) + h*0.03*volcNoise2D(x0*1.5, 0.3, seed)
		yTop1 := archBaseY + (archCrownY-archBaseY)*math.Pow(arc1, 0.72) + h*0.03*volcNoise2D(x1*1.5, 0.3, seed)
		thick0 := h * (0.28 - 0.11*arc0)
		thick1 := h * (0.28 - 0.11*arc1)
		yBot0 := max(h*0.18, yTop0-thick0)
		yBot1 := max(h*0.18, yTop1-thick1)

		z0 := archHalfZ * (1.12 - 0.24*arc0)
		z1 := archHalfZ * (1.12 - 0.24*arc1)

		// 8 corners of this arch segment.
		p000 := [3]float64{x0, yBot0, -z0}
		p001 := [3]float64{x0, yBot0, z0}
		p010 := [3]float64{x0, yTop0, -z0 * 0.88}
		p011 := [3]float64{x0, yTop0, z0 * 0.88}

		p100 := [3]float64{x1, yBot1, -z1}
		p101 := [3]float64{x1, yBot1, z1}
		p110 := [3]float64{x1, yTop1, -z1 * 0.88}
		p111 := [3]float64{x1, yTop1, z1 * 0.88}

		// Top deck (+Y).
		vb.basalt.AddQuad(p010, p011, p111, p110, t0, 0, t1, 1)
		// Underside (-Y).
		vb.basalt.AddQuad(p000, p100, p101, p001, t0, 0, t1, 1)
		// Front face (+Z).
		vb.basalt.AddQuad(p001, p101, p111, p011, t0, 0, t1, 1)
		// Back face (-Z).
		vb.basalt.AddQuad(p100, p000, p010, p110, t0, 0, t1, 1)
		if i == 0 {
			vb.basalt.AddQuad(p000, p001, p011, p010, 0, 0, 1, 1)
		}
		if i == segs-1 {
			vb.basalt.AddQuad(p101, p100, p110, p111, 0, 0, 1, 1)
		}

		// Hanging volcanic stalactite teeth underneath the central arch span.
		if i >= 3 && i <= segs-4 && i%2 == 0 {
			xm := 0.5 * (x0 + x1)
			ym := 0.5 * (yBot0 + yBot1)
			zm := rng.RangeF(-z0*0.55, z0*0.55)
			vb.crust.addJaggedSpire([3]float64{xm, ym + h*0.03, zm}, [3]float64{0, -1, 0}, h*rng.RangeF(0.12, 0.22), w*0.032, w*0.018, 5, rng.RangeF(0, math.Pi), rng)
		}
	}

	// Obsidian spines flanking the bridge shoulders and sulfur deposits at the abutment bases.
	for _, side := range []float64{-1, 1} {
		for _, zSign := range []float64{-1, 1} {
			vb.obsidian.addJaggedSpire(
				[3]float64{side * halfW * 0.68, h * 0.44, zSign * halfD * 0.62},
				[3]float64{side * 0.18, 0.96, zSign * 0.22},
				h*rng.RangeF(0.34, 0.52),
				w*0.048, w*0.030, 5, rng.RangeF(0, math.Pi), rng,
			)
			sr := w * 0.065
			vb.sulfur.AddRockChunk([3]float64{side * channelHalfW * 1.18, h * 0.28, zSign * halfD * 0.55}, sr, h*0.14, sr, 3, 6, 0.25, rng)
		}
	}
}

// ---------------------------------------------------------------------------
// Preset 7: volcano-diorama — complete miniature volcanic boss-zone diorama
// ---------------------------------------------------------------------------

func volcBuildVolcanoDiorama(vb *volcBuilders, w, d, h float64, seed int64, rng *volcRNG) {
	baseR := min(w, d) * 0.48
	lavaY := h * 0.14

	// Thick octagonal charred basalt terrain plinth resting on y = 0.
	vb.basalt.AddPrism(0, 0, 0, h*0.12, baseR, baseR*0.95, 8, math.Pi/8, true, true)

	// Central glowing magma lake and fissure basin.
	vb.magma.addLavaDisk(0, 0, lavaY, baseR*0.78, 4, 20, h*0.022, seed+3)

	// Sculpted dark basalt crater rim arcs framing the diorama perimeter.
	vb.basalt.addVolcanoRing(0, 0, h*0.08, lavaY*0.6, baseR*0.96, baseR*0.86, baseR*0.74, baseR*0.70, h*0.24, 24, 0.45, seed+7)

	// Rear-left caldera vent cone with glowing throat and sulfur collar.
	ventX, ventZ := -baseR*0.36, -baseR*0.32
	ventR := baseR * 0.34
	ventH := h * 0.86
	vb.basalt.addVolcanoRing(ventX, ventZ, h*0.10, h*0.42, ventR, ventR*0.38, ventR*0.25, ventR*0.18, ventH*0.88, 16, 0.30, seed+13)
	vb.magma.addLavaDisk(ventX, ventZ, h*0.62, ventR*0.24, 2, 12, h*0.025, seed+17)
	vb.sulfur.addVolcanoRing(ventX, ventZ, h*0.74, h*0.70, ventR*0.41, ventR*0.35, ventR*0.26, ventR*0.22, h*0.14, 14, 0.35, seed+23)
	// Lava overflow stream descending from the vent into the central magma lake.
	vb.magma.AddBeam(
		[3]float64{ventX + ventR*0.24, h * 0.72, ventZ + ventR*0.24},
		[3]float64{ventX + ventR*0.78, lavaY + h*0.02, ventZ + ventR*0.78},
		ventR*0.08, ventR*0.14, 5,
	)

	// Right-side Giant's Causeway basalt column cluster stepping out of the lava.
	colR := baseR * 0.085
	colOffsets := [][3]float64{
		{baseR * 0.44, baseR * -0.10, h * 0.62},
		{baseR * 0.56, baseR * 0.04, h * 0.48},
		{baseR * 0.34, baseR * 0.06, h * 0.38},
		{baseR * 0.48, baseR * 0.20, h * 0.34},
		{baseR * 0.60, baseR * -0.18, h * 0.54},
		{baseR * 0.32, baseR * -0.24, h * 0.44},
		{baseR * 0.22, baseR * -0.08, h * 0.26},
	}
	for _, c := range colOffsets {
		vb.basalt.addHexColumn(c[0], c[1], h*0.08, c[2]*rng.RangeF(0.90, 1.08), colR*rng.RangeF(0.92, 1.08), rng.RangeF(-0.1, 0.1), rng.RangeF(-0.1, 0.1), 0.25, math.Pi/6)
	}

	// Front-left razor-sharp obsidian spire cluster with glowing ember veins.
	spX, spZ := -baseR*0.38, baseR*0.32
	vb.obsidian.addJaggedSpire([3]float64{spX, h * 0.10, spZ}, [3]float64{0.08, 1.0, -0.06}, h*0.64, baseR*0.12, baseR*0.08, 6, 0.2, rng)
	vb.obsidian.addJaggedSpire([3]float64{spX - baseR*0.12, h * 0.10, spZ - baseR*0.06}, [3]float64{-0.24, 0.96, -0.14}, h*0.44, baseR*0.08, baseR*0.05, 5, 0.8, rng)
	vb.obsidian.addJaggedSpire([3]float64{spX + baseR*0.10, h * 0.10, spZ + baseR*0.10}, [3]float64{0.26, 0.94, 0.18}, h*0.38, baseR*0.075, baseR*0.048, 5, 1.4, rng)
	vb.magma.AddBeam([3]float64{spX + baseR*0.06, lavaY, spZ - baseR*0.04}, [3]float64{spX + baseR*0.04, h * 0.36, spZ - baseR*0.02}, baseR*0.022, baseR*0.010, 4)

	// Floating cooled lava-crust islands and stepping stones across the central lava lake.
	for i := 0; i < 5; i++ {
		ang := float64(i)/5.0*2*math.Pi + 0.45
		dist := baseR * rng.RangeF(0.10, 0.34)
		ir := baseR * rng.RangeF(0.08, 0.13)
		vb.crust.AddPrism(math.Cos(ang)*dist, math.Sin(ang)*dist, lavaY-h*0.03, lavaY+h*rng.RangeF(0.05, 0.09), ir, ir*0.84, 6, rng.RangeF(0, math.Pi), true, true)
	}

	// Small natural rock arch bridging the front-right lava channel.
	archStart := [3]float64{baseR * 0.04, h * 0.16, baseR * 0.42}
	archMid := [3]float64{baseR * 0.22, h * 0.34, baseR * 0.32}
	archEnd := [3]float64{baseR * 0.40, h * 0.20, baseR * 0.20}
	vb.crust.AddBeam(archStart, archMid, baseR*0.065, baseR*0.052, 6)
	vb.crust.AddBeam(archMid, archEnd, baseR*0.052, baseR*0.065, 6)

	// Scattered sulfur/ash deposits around the rim.
	for i := 0; i < 6; i++ {
		ang := float64(i)/6.0*2*math.Pi + rng.RangeF(-0.2, 0.2)
		sr := baseR * rng.RangeF(0.06, 0.09)
		vb.sulfur.AddRockChunk([3]float64{math.Cos(ang) * baseR * 0.80, h * 0.24, math.Sin(ang) * baseR * 0.80}, sr*1.1, sr*0.65, sr, 3, 6, 0.25, rng)
	}
}

// BuildVolcanoSceneYAML constructs and validates a ready-to-render NSGo Game version-4
// SceneDoc referencing glbRef, framed with dramatic volcanic glow lighting and hero framing.
func BuildVolcanoSceneYAML(glbRef string, stats VolcanoStats) ([]byte, error) {
	theme, ok := volcPaletteForTheme(stats.Palette)
	if !ok {
		theme, _ = volcPaletteForTheme(DefaultVolcanoPalette)
	}

	w := stats.Bounds.Max[0] - stats.Bounds.Min[0]
	d := stats.Bounds.Max[2] - stats.Bounds.Min[2]
	h := stats.Bounds.Max[1] - stats.Bounds.Min[1]
	cx := 0.5 * (stats.Bounds.Min[0] + stats.Bounds.Max[0])
	cy := max(0.35, stats.Bounds.Min[1]+h*0.44)
	cz := 0.5 * (stats.Bounds.Min[2] + stats.Bounds.Max[2])
	radius := max(1.2, 0.5*math.Sqrt(w*w+d*d+h*h))

	// Dramatic 3/4 volcanic hero camera.
	camX := cx + radius*1.45
	camY := max(1.0, cy+radius*0.68)
	camZ := cz + radius*1.85
	pitch, yaw := scenebiome.LookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(42)
	near := float32(0.05)
	far := float32(math.Max(140, radius*28))

	// Primary molten underglow point light matched to palette and scaled by glow.
	ptIntensity := float32(math.Max(0.4, stats.Glow*theme.glowMult*2.2))
	ptRange := float32(math.Max(5.0, radius*6.5))

	title := "Volcano " + stats.Type
	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    title,
		Layers: []sceneformat.LayerDoc{
			{
				Name: "main",
				Objects: []sceneformat.ObjectDoc{
					{
						ID:   "volcano_cam",
						Name: "Volcano Hero Camera",
						X:    scenebiome.RoundF32Signed(camX),
						Y:    scenebiome.RoundF32Signed(camY),
						PosZ: scenebiome.RoundF32Signed(camZ),
						RotX: scenebiome.RoundF32Signed(pitch),
						RotY: scenebiome.RoundF32Signed(yaw),
						Camera: &sceneformat.Camera3DDoc{
							FOV:     &fov,
							Near:    &near,
							Far:     &far,
							Current: true,
						},
					},
					{
						ID:   "volcano_magma_light",
						Name: "Volcanic Magma Glow Light",
						X:    scenebiome.RoundF32Signed(cx + radius*0.18),
						Y:    scenebiome.RoundF32Signed(max(0.4, cy+h*0.22)),
						PosZ: scenebiome.RoundF32Signed(cz + radius*0.45),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightPoint,
							Color:     theme.lightHex,
							Intensity: &ptIntensity,
							Range:     ptRange,
						},
					},
					{
						ID:     "volcano_asset",
						Name:   title,
						Groups: []string{"volcano", stats.Type, stats.Palette},
						Model:  glbRef,
					},
				},
			},
		},
	}

	if _, err := scenelighting.ApplyMood(doc, "dungeon", scenelighting.MoodOptions{Intensity: 0.92, Fog: 0.35}); err != nil {
		return nil, fmt.Errorf("scene: apply volcano mood: %w", err)
	}
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate volcano scene: %w", err)
	}
	encoded, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode volcano scene: %w", err)
	}
	return encoded, nil
}
