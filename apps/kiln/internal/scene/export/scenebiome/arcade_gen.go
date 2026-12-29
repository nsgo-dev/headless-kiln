package scenebiome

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

// Supported procedural retro arcade & diner interior preset types for BuildArcade.
const (
	ArcadeTypeCabinet        = "arcade-cabinet"
	ArcadeTypePinballTable   = "pinball-table"
	ArcadeTypeJukebox        = "jukebox"
	ArcadeTypeClawMachine    = "claw-machine"
	ArcadeTypeVendingMachine = "vending-machine"
	ArcadeTypeDinerBooth     = "diner-booth"
	ArcadeTypeCRTStack       = "crt-stack"
	ArcadeTypeArcadeRoom     = "arcade-room"
)

// Supported retro arcade color themes for BuildArcade.
const (
	ArcadeThemeSynthwave   = "synthwave"
	ArcadeThemeClassic80s  = "classic-80s"
	ArcadeThemePastelDiner = "pastel-diner"
	ArcadeThemeCyberGold   = "cyber-gold"
)

// Defaults for procedural retro arcade & diner asset generation.
const (
	DefaultArcadeType  = ArcadeTypeCabinet
	DefaultArcadeTheme = ArcadeThemeSynthwave
	DefaultArcadeGlow  = 1.6
	DefaultArcadeSeed  = int64(1)
)

// ArcadeTypes returns all 8 supported retro arcade & diner presets in canonical order.
func ArcadeTypes() []string {
	return []string{
		ArcadeTypeCabinet,
		ArcadeTypePinballTable,
		ArcadeTypeJukebox,
		ArcadeTypeClawMachine,
		ArcadeTypeVendingMachine,
		ArcadeTypeDinerBooth,
		ArcadeTypeCRTStack,
		ArcadeTypeArcadeRoom,
	}
}

// ArcadeThemes returns all 4 supported retro arcade color themes in canonical order.
func ArcadeThemes() []string {
	return []string{
		ArcadeThemeSynthwave,
		ArcadeThemeClassic80s,
		ArcadeThemePastelDiner,
		ArcadeThemeCyberGold,
	}
}

// ArcadeSpec configures procedural retro arcade & diner interior prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, UVs,
// outward unit normals, tangents, and distinct PBR materials.
type ArcadeSpec struct {
	Type         string  `json:"type,omitempty"`
	Theme        string  `json:"theme,omitempty"`
	Glow         float64 `json:"glow,omitempty"`
	GlowExplicit bool    `json:"-"`
	Width        float64 `json:"width,omitempty"`
	Depth        float64 `json:"depth,omitempty"`
	Height       float64 `json:"height,omitempty"`
	Seed         int64   `json:"seed,omitempty"`
}

// ArcadeStats summarizes a generated procedural retro arcade asset.
type ArcadeStats struct {
	Type        string         `json:"type"`
	Theme       string         `json:"theme"`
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

type arcadDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func arcadDefaultDims(preset string) (arcadDefaults, bool) {
	switch preset {
	case ArcadeTypeCabinet:
		return arcadDefaults{Width: 0.76, Depth: 0.84, Height: 1.82}, true
	case ArcadeTypePinballTable:
		return arcadDefaults{Width: 0.78, Depth: 1.48, Height: 1.86}, true
	case ArcadeTypeJukebox:
		return arcadDefaults{Width: 0.92, Depth: 0.72, Height: 1.62}, true
	case ArcadeTypeClawMachine:
		return arcadDefaults{Width: 0.96, Depth: 0.92, Height: 2.02}, true
	case ArcadeTypeVendingMachine:
		return arcadDefaults{Width: 1.04, Depth: 0.84, Height: 1.92}, true
	case ArcadeTypeDinerBooth:
		return arcadDefaults{Width: 1.80, Depth: 1.68, Height: 1.32}, true
	case ArcadeTypeCRTStack:
		return arcadDefaults{Width: 2.20, Depth: 0.92, Height: 1.98}, true
	case ArcadeTypeArcadeRoom:
		return arcadDefaults{Width: 5.40, Depth: 4.80, Height: 2.85}, true
	default:
		return arcadDefaults{}, false
	}
}

type arcadPalette struct {
	cabinetRGB   [3]float32
	vinylRGB     [3]float32
	neonPriRGB   [3]float32
	neonSecRGB   [3]float32
	screenRGB    [3]float32
	marqueeRGB   [3]float32
	primaryHex   string
	secondaryHex string
	skyZenith    string
	skyHorizon   string
	fogColor     string
}

func arcadResolveTheme(theme string) (string, arcadPalette, error) {
	t := strings.ToLower(strings.TrimSpace(theme))
	if t == "" {
		t = DefaultArcadeTheme
	}
	switch t {
	case ArcadeThemeSynthwave:
		return t, arcadPalette{
			cabinetRGB:   [3]float32{0.16, 0.10, 0.28},
			vinylRGB:     [3]float32{0.58, 0.14, 0.42},
			neonPriRGB:   [3]float32{1.00, 0.14, 0.76},
			neonSecRGB:   [3]float32{0.06, 0.92, 1.00},
			screenRGB:    [3]float32{0.18, 0.82, 1.00},
			marqueeRGB:   [3]float32{1.00, 0.34, 0.68},
			primaryHex:   "#ff24c2",
			secondaryHex: "#10ebff",
			skyZenith:    "#070414",
			skyHorizon:   "#1b0e36",
			fogColor:     "#120b24",
		}, nil
	case ArcadeThemeClassic80s:
		return t, arcadPalette{
			cabinetRGB:   [3]float32{0.10, 0.24, 0.56},
			vinylRGB:     [3]float32{0.76, 0.14, 0.16},
			neonPriRGB:   [3]float32{1.00, 0.20, 0.16},
			neonSecRGB:   [3]float32{1.00, 0.82, 0.10},
			screenRGB:    [3]float32{0.22, 0.96, 0.52},
			marqueeRGB:   [3]float32{1.00, 0.66, 0.12},
			primaryHex:   "#ff3329",
			secondaryHex: "#ffd11a",
			skyZenith:    "#050916",
			skyHorizon:   "#161c33",
			fogColor:     "#0e1222",
		}, nil
	case ArcadeThemePastelDiner:
		return t, arcadPalette{
			cabinetRGB:   [3]float32{0.28, 0.72, 0.68},
			vinylRGB:     [3]float32{0.92, 0.42, 0.48},
			neonPriRGB:   [3]float32{1.00, 0.44, 0.62},
			neonSecRGB:   [3]float32{0.34, 0.96, 0.84},
			screenRGB:    [3]float32{0.46, 0.94, 0.96},
			marqueeRGB:   [3]float32{1.00, 0.76, 0.52},
			primaryHex:   "#ff709e",
			secondaryHex: "#57f5d6",
			skyZenith:    "#0c1120",
			skyHorizon:   "#242038",
			fogColor:     "#18172b",
		}, nil
	case ArcadeThemeCyberGold:
		return t, arcadPalette{
			cabinetRGB:   [3]float32{0.14, 0.13, 0.16},
			vinylRGB:     [3]float32{0.46, 0.12, 0.18},
			neonPriRGB:   [3]float32{1.00, 0.74, 0.14},
			neonSecRGB:   [3]float32{0.64, 0.28, 1.00},
			screenRGB:    [3]float32{1.00, 0.80, 0.30},
			marqueeRGB:   [3]float32{1.00, 0.60, 0.10},
			primaryHex:   "#ffbd24",
			secondaryHex: "#a347ff",
			skyZenith:    "#09070e",
			skyHorizon:   "#21192b",
			fogColor:     "#15101d",
		}, nil
	default:
		return "", arcadPalette{}, fmt.Errorf("scene: unsupported arcade theme %q (want one of: %s)", theme, strings.Join(ArcadeThemes(), ", "))
	}
}

type arcadResolvedSpec struct {
	preset  string
	theme   string
	palette arcadPalette
	glow    float64
	width   float64
	depth   float64
	height  float64
	defDims arcadDefaults
	seed    int64
}

func arcadIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func arcadResolveSpec(spec ArcadeSpec) (arcadResolvedSpec, error) {
	preset := strings.ToLower(strings.TrimSpace(spec.Type))
	if preset == "" {
		preset = DefaultArcadeType
	}
	defs, ok := arcadDefaultDims(preset)
	if !ok {
		return arcadResolvedSpec{}, fmt.Errorf("scene: unsupported arcade type %q (want one of: %s)", spec.Type, strings.Join(ArcadeTypes(), ", "))
	}

	theme, palette, err := arcadResolveTheme(spec.Theme)
	if err != nil {
		return arcadResolvedSpec{}, err
	}

	glow := spec.Glow
	if !spec.GlowExplicit && glow == 0 {
		glow = DefaultArcadeGlow
	}
	if math.IsNaN(glow) || math.IsInf(glow, 0) || glow < 0 || glow > 3 {
		return arcadResolvedSpec{}, fmt.Errorf("scene: arcade glow must be in [0, 3], got %v", spec.Glow)
	}

	w := spec.Width
	if w == 0 {
		w = defs.Width
	} else if !arcadIsPosFinite(w) {
		return arcadResolvedSpec{}, fmt.Errorf("scene: arcade width must be positive, got %v", spec.Width)
	}

	d := spec.Depth
	if d == 0 {
		d = defs.Depth
	} else if !arcadIsPosFinite(d) {
		return arcadResolvedSpec{}, fmt.Errorf("scene: arcade depth must be positive, got %v", spec.Depth)
	}

	h := spec.Height
	if h == 0 {
		h = defs.Height
	} else if !arcadIsPosFinite(h) {
		return arcadResolvedSpec{}, fmt.Errorf("scene: arcade height must be positive, got %v", spec.Height)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultArcadeSeed
	}

	return arcadResolvedSpec{
		preset:  preset,
		theme:   theme,
		palette: palette,
		glow:    glow,
		width:   w,
		depth:   d,
		height:  h,
		defDims: defs,
		seed:    seed,
	}, nil
}

// arcadRNG is a deterministic xorshift64* PRNG for retro arcade asset generation.
type arcadRNG struct {
	state uint64
}

func arcadNewRNG(seed int64) *arcadRNG {
	s := uint64(seed) ^ 0x4152434144453830
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &arcadRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *arcadRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *arcadRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *arcadRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

func (r *arcadRNG) Signed(amp float64) float64 {
	return (r.Unit()*2.0 - 1.0) * amp
}

func (r *arcadRNG) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// arcadMeshBuilder accumulates positions, normals, UVs, and triangle indices for one PBR material slot.
type arcadMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type arcadBuilderSet struct {
	cabinet arcadMeshBuilder
	bezel   arcadMeshBuilder
	chrome  arcadMeshBuilder
	glass   arcadMeshBuilder
	screen  arcadMeshBuilder
	marquee arcadMeshBuilder
	neonPri arcadMeshBuilder
	neonSec arcadMeshBuilder
	vinyl   arcadMeshBuilder
}

func arcadVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func arcadVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func arcadVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func arcadVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func arcadVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func arcadVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func arcadVecNorm(a [3]float64) [3]float64 {
	l := arcadVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func arcadToVec3(a [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
}

func arcadClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func arcadRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func arcadOrthoBasis(axis [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(arcadVecDot(axis, up)) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := arcadVecNorm(arcadVecCross(up, axis))
	v := arcadVecNorm(arcadVecCross(axis, u))
	return u, v
}

func (b *arcadMeshBuilder) AddQuad(a, bPt, c, d [3]float64, uvScale float64) {
	e1 := arcadVecSub(bPt, a)
	e2 := arcadVecSub(d, a)
	n := arcadVecNorm(arcadVecCross(e1, e2))
	uLen := arcadVecLen(e1) * uvScale
	vLen := arcadVecLen(e2) * uvScale
	if uLen < 1e-4 {
		uLen = 1
	}
	if vLen < 1e-4 {
		vLen = 1
	}

	base := uint32(len(b.Pos))
	nv := arcadToVec3(n)
	b.Pos = append(b.Pos, arcadToVec3(a), arcadToVec3(bPt), arcadToVec3(c), arcadToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uLen), Y: 0},
		math3d.Vec2{X: float32(uLen), Y: float32(vLen)},
		math3d.Vec2{X: 0, Y: float32(vLen)},
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *arcadMeshBuilder) AddTri(a, bPt, c [3]float64, uvScale float64) {
	e1 := arcadVecSub(bPt, a)
	e2 := arcadVecSub(c, a)
	n := arcadVecNorm(arcadVecCross(e1, e2))
	uLen := arcadVecLen(e1) * uvScale
	vLen := arcadVecLen(e2) * uvScale
	if uLen < 1e-4 {
		uLen = 1
	}
	if vLen < 1e-4 {
		vLen = 1
	}
	base := uint32(len(b.Pos))
	nv := arcadToVec3(n)
	b.Pos = append(b.Pos, arcadToVec3(a), arcadToVec3(bPt), arcadToVec3(c))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uLen), Y: 0},
		math3d.Vec2{X: float32(uLen * 0.5), Y: float32(vLen)},
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *arcadMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-5 || y1-y0 < 1e-5 || z1-z0 < 1e-5 {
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

	b.AddQuad(p001, p101, p111, p011, 1.0)
	b.AddQuad(p100, p000, p010, p110, 1.0)
	b.AddQuad(p101, p100, p110, p111, 1.0)
	b.AddQuad(p000, p001, p011, p010, 1.0)
	b.AddQuad(p011, p111, p110, p010, 1.0)
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

func (b *arcadMeshBuilder) AddOrientedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	if sx < 1e-5 || sy < 1e-5 || sz < 1e-5 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(lx, ly, lz float64) [3]float64 {
		return arcadVecAdd(center, arcadRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
	}
	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	b.AddQuad(p001, p101, p111, p011, 1.0)
	b.AddQuad(p100, p000, p010, p110, 1.0)
	b.AddQuad(p101, p100, p110, p111, 1.0)
	b.AddQuad(p000, p001, p011, p010, 1.0)
	b.AddQuad(p011, p111, p110, p010, 1.0)
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

func (b *arcadMeshBuilder) AddCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int) {
	if segs < 5 {
		segs = 5
	}
	diff := arcadVecSub(p1, p0)
	length := arcadVecLen(diff)
	if length < 1e-5 || (r0 < 1e-5 && r1 < 1e-5) {
		return
	}
	axis := arcadVecScale(diff, 1.0/length)
	u, v := arcadOrthoBasis(axis)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := range segs {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := arcadVecAdd(arcadVecScale(u, ca), arcadVecScale(v, sa))
		ring0[i] = arcadVecAdd(p0, arcadVecScale(dir, r0))
		ring1[i] = arcadVecAdd(p1, arcadVecScale(dir, r1))
	}

	for i := range segs {
		j := (i + 1) % segs
		b.AddQuad(ring0[i], ring0[j], ring1[j], ring1[i], 1.0)
	}
	if r0 > 1e-5 {
		for i := 1; i < segs-1; i++ {
			b.AddTri(ring0[0], ring0[i+1], ring0[i], 1.0)
		}
	}
	if r1 > 1e-5 {
		for i := 1; i < segs-1; i++ {
			b.AddTri(ring1[0], ring1[i], ring1[i+1], 1.0)
		}
	}
}

func (b *arcadMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 4 {
		rings = 4
	}
	grid := make([][][3]float64, rings+1)
	for r := range rings + 1 {
		phi := math.Pi * float64(r) / float64(rings)
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([][3]float64, segs)
		for s := range segs {
			theta := 2.0 * math.Pi * float64(s) / float64(segs)
			row[s] = [3]float64{
				center[0] + rx*sp*math.Cos(theta),
				center[1] + ry*cp,
				center[2] + rz*sp*math.Sin(theta),
			}
		}
		grid[r] = row
	}
	for r := range rings {
		for s := range segs {
			s2 := (s + 1) % segs
			p00 := grid[r][s]
			p10 := grid[r][s2]
			p11 := grid[r+1][s2]
			p01 := grid[r+1][s]
			if r == 0 {
				b.AddTri(p00, p11, p01, 1.0)
			} else if r == rings-1 {
				b.AddTri(p00, p10, p01, 1.0)
			} else {
				b.AddQuad(p00, p10, p11, p01, 1.0)
			}
		}
	}
}

// addArchSolid extrudes a semi-circular arch along Z from z0 to z1 with center (cx, cy).
func (b *arcadMeshBuilder) addArchSolid(cx, cy, z0, z1, rx, ry float64, segs int) {
	if segs < 8 || z1 <= z0 || rx < 1e-5 || ry < 1e-5 {
		return
	}
	front := make([][3]float64, segs+1)
	back := make([][3]float64, segs+1)
	for i := range segs + 1 {
		ang := math.Pi * float64(i) / float64(segs)
		x := cx + rx*math.Cos(ang)
		y := cy + ry*math.Sin(ang)
		front[i] = [3]float64{x, y, z1}
		back[i] = [3]float64{x, y, z0}
	}
	cFront := [3]float64{cx, cy, z1}
	cBack := [3]float64{cx, cy, z0}
	for i := range segs {
		// Outer rim
		b.AddQuad(front[i], back[i], back[i+1], front[i+1], 1.0)
		// Front face (+Z)
		b.AddTri(cFront, front[i], front[i+1], 1.0)
		// Back face (-Z)
		b.AddTri(cBack, back[i+1], back[i], 1.0)
	}
	// Flat bottom cap (-Y), in two halves that share the corners of the front and back fans.
	b.AddQuad(back[segs], cBack, cFront, front[segs], 1.0)
	b.AddQuad(cBack, back[0], front[0], cFront, 1.0)
}

// addTubePath sweeps a segmented cylinder tube along a polyline of 3D points.
func (b *arcadMeshBuilder) AddTubePath(pts [][3]float64, radius float64, segs int) {
	if len(pts) < 2 || radius < 1e-5 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		b.AddCylinderBetween(pts[i], pts[i+1], radius, radius, segs)
	}
}

func (b *arcadMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		b.Pos[i] = math3d.Vec3{
			X: float32(float64(b.Pos[i].X) * sx),
			Y: float32(float64(b.Pos[i].Y)*sy + dy),
			Z: float32(float64(b.Pos[i].Z) * sz),
		}
		n := arcadVecNorm([3]float64{
			float64(b.Nrm[i].X) * invX,
			float64(b.Nrm[i].Y) * invY,
			float64(b.Nrm[i].Z) * invZ,
		})
		b.Nrm[i] = arcadToVec3(n)
	}
}

func (b *arcadMeshBuilder) InternalAppendFrom(src *arcadMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.Pos) == 0 {
		return
	}
	base := uint32(len(b.Pos))
	for i := range src.Pos {
		p := [3]float64{float64(src.Pos[i].X) * scale, float64(src.Pos[i].Y) * scale, float64(src.Pos[i].Z) * scale}
		p = arcadVecAdd(arcadRotEuler(p, rx, ry, rz), offset)
		b.Pos = append(b.Pos, arcadToVec3(p))

		n := [3]float64{float64(src.Nrm[i].X), float64(src.Nrm[i].Y), float64(src.Nrm[i].Z)}
		n = arcadVecNorm(arcadRotEuler(n, rx, ry, rz))
		b.Nrm = append(b.Nrm, arcadToVec3(n))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func arcadAppendSet(dst, src *arcadBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dst.cabinet.InternalAppendFrom(&src.cabinet, offset, rx, ry, rz, scale)
	dst.bezel.InternalAppendFrom(&src.bezel, offset, rx, ry, rz, scale)
	dst.chrome.InternalAppendFrom(&src.chrome, offset, rx, ry, rz, scale)
	dst.glass.InternalAppendFrom(&src.glass, offset, rx, ry, rz, scale)
	dst.screen.InternalAppendFrom(&src.screen, offset, rx, ry, rz, scale)
	dst.marquee.InternalAppendFrom(&src.marquee, offset, rx, ry, rz, scale)
	dst.neonPri.InternalAppendFrom(&src.neonPri, offset, rx, ry, rz, scale)
	dst.neonSec.InternalAppendFrom(&src.neonSec, offset, rx, ry, rz, scale)
	dst.vinyl.InternalAppendFrom(&src.vinyl, offset, rx, ry, rz, scale)
}

func arcadSetBoundsY(bs *arcadBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range []*arcadMeshBuilder{
		&bs.cabinet, &bs.bezel, &bs.chrome, &bs.glass, &bs.screen,
		&bs.marquee, &bs.neonPri, &bs.neonSec, &bs.vinyl,
	} {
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

// BuildArcade generates a deterministic procedural retro arcade or diner interior
// prop/diorama aligned flush to y = 0 with clean UVs, outward unit normals,
// tangents, and distinct PBR materials.
func BuildArcade(spec ArcadeSpec) (*sceneclothedit1.Scene, ArcadeStats, error) {
	norm, err := arcadResolveSpec(spec)
	if err != nil {
		return nil, ArcadeStats{}, err
	}

	rng := arcadNewRNG(norm.seed)
	var bs arcadBuilderSet

	switch norm.preset {
	case ArcadeTypeCabinet:
		arcadBuildCabinet(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ArcadeTypePinballTable:
		arcadBuildPinballTable(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ArcadeTypeJukebox:
		arcadBuildJukebox(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ArcadeTypeClawMachine:
		arcadBuildClawMachine(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ArcadeTypeVendingMachine:
		arcadBuildVendingMachine(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ArcadeTypeDinerBooth:
		arcadBuildDinerBooth(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ArcadeTypeCRTStack:
		arcadBuildCRTStack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ArcadeTypeArcadeRoom:
		arcadBuildArcadeRoom(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := arcadSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}

	builders := []*arcadMeshBuilder{
		&bs.cabinet, &bs.bezel, &bs.chrome, &bs.glass, &bs.screen,
		&bs.marquee, &bs.neonPri, &bs.neonSec, &bs.vinyl,
	}
	for _, b := range builders {
		b.ScaleShift(sx, sy, sz, dy)
	}

	g := float32(norm.glow)
	pal := norm.palette

	type arcadSlot struct {
		name      string
		builder   *arcadMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []arcadSlot{
		{
			name:      "cabinet_laminate",
			builder:   &bs.cabinet,
			color:     math3d.Vec4{X: pal.cabinetRGB[0], Y: pal.cabinetRGB[1], Z: pal.cabinetRGB[2], W: 1.0},
			roughness: 0.24,
			metallic:  0.12,
		},
		{
			name:      "dark_bezel",
			builder:   &bs.bezel,
			color:     math3d.Vec4{X: 0.08, Y: 0.08, Z: 0.11, W: 1.0},
			roughness: 0.46,
			metallic:  0.08,
		},
		{
			name:      "polished_chrome",
			builder:   &bs.chrome,
			color:     math3d.Vec4{X: 0.86, Y: 0.88, Z: 0.92, W: 1.0},
			roughness: 0.14,
			metallic:  0.96,
		},
		{
			name:      "clear_glass",
			builder:   &bs.glass,
			color:     math3d.Vec4{X: 0.78, Y: 0.90, Z: 0.96, W: 0.28},
			roughness: 0.06,
			metallic:  0.05,
		},
		{
			name:      "crt_screen",
			builder:   &bs.screen,
			color:     math3d.Vec4{X: pal.screenRGB[0], Y: pal.screenRGB[1], Z: pal.screenRGB[2], W: 1.0},
			roughness: 0.10,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.screenRGB[0] * g * 0.85,
				Y: pal.screenRGB[1] * g * 0.85,
				Z: pal.screenRGB[2] * g * 0.85,
			},
		},
		{
			name:      "backlit_marquee",
			builder:   &bs.marquee,
			color:     math3d.Vec4{X: pal.marqueeRGB[0], Y: pal.marqueeRGB[1], Z: pal.marqueeRGB[2], W: 1.0},
			roughness: 0.16,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.marqueeRGB[0] * g * 0.95,
				Y: pal.marqueeRGB[1] * g * 0.95,
				Z: pal.marqueeRGB[2] * g * 0.95,
			},
		},
		{
			name:      "neon_primary",
			builder:   &bs.neonPri,
			color:     math3d.Vec4{X: pal.neonPriRGB[0], Y: pal.neonPriRGB[1], Z: pal.neonPriRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.neonPriRGB[0] * g,
				Y: pal.neonPriRGB[1] * g,
				Z: pal.neonPriRGB[2] * g,
			},
		},
		{
			name:      "neon_secondary",
			builder:   &bs.neonSec,
			color:     math3d.Vec4{X: pal.neonSecRGB[0], Y: pal.neonSecRGB[1], Z: pal.neonSecRGB[2], W: 1.0},
			roughness: 0.12,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.neonSecRGB[0] * g,
				Y: pal.neonSecRGB[1] * g,
				Z: pal.neonSecRGB[2] * g,
			},
		},
		{
			name:      "vinyl_cushion",
			builder:   &bs.vinyl,
			color:     math3d.Vec4{X: pal.vinylRGB[0], Y: pal.vinylRGB[1], Z: pal.vinylRGB[2], W: 1.0},
			roughness: 0.36,
			metallic:  0.04,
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
			return nil, ArcadeStats{}, fmt.Errorf("scene: arcade %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, ArcadeStats{}, fmt.Errorf("scene: arcade %q produced no geometry", norm.preset)
	}

	nodeName := "arcade_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, ArcadeStats{}, err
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

	stats := ArcadeStats{
		Type:        norm.preset,
		Theme:       norm.theme,
		Glow:        scenescatter.Round6(norm.glow),
		Width:       scenescatter.Round6(norm.width),
		Depth:       scenescatter.Round6(norm.depth),
		Height:      scenescatter.Round6(norm.height),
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

// -----------------------------------------------------------------------------
// 1. arcade-cabinet: upright 80s stand-up arcade machine with angled CRT,
//    backlit marquee, slanted control deck (twin joysticks + buttons),
//    coin return door, and side art panels.
// -----------------------------------------------------------------------------

func arcadBuildCabinet(bs *arcadBuilderSet, w, d, h float64, rng *arcadRNG) {
	hw := w * 0.5
	hd := d * 0.5
	wallT := 0.042

	// Lower cabinet base & recessed kickplate.
	baseH := h * 0.48
	bs.bezel.AddBox(-hw+0.02, 0, -hd+0.02, hw-0.02, 0.07, hd-0.05)
	bs.cabinet.AddBox(-hw, 0.07, -hd, hw, baseH, hd-0.06)

	// Full-height side walls & T-molding trim along front edges.
	bs.cabinet.AddBox(-hw, 0.07, -hd, -hw+wallT, h, hd*0.32)
	bs.cabinet.AddBox(hw-wallT, 0.07, -hd, hw, h, hd*0.32)
	// Rear panel and top roof deck.
	bs.cabinet.AddBox(-hw+wallT, 0.07, -hd, hw-wallT, h, -hd+0.05)
	bs.cabinet.AddBox(-hw, h-0.05, -hd, hw, h, hd*0.62)

	// Side art accent stripes (raised laminate + neon trim).
	for _, side := range []float64{-1, 1} {
		sx := side * (hw + 0.006)
		bs.vinyl.AddBox(sx-0.005, h*0.18, -hd*0.72, sx+0.005, h*0.62, hd*0.18)
		bs.neonPri.AddBox(sx-0.006, h*0.64, -hd*0.68, sx+0.006, h*0.68, hd*0.24)
		bs.neonSec.AddBox(sx-0.006, h*0.70, -hd*0.60, sx+0.006, h*0.73, hd*0.20)
	}

	// Coin return door on front lower panel.
	doorW := w * 0.44
	doorZ := hd - 0.055
	bs.bezel.AddBox(-doorW*0.5, h*0.14, doorZ, doorW*0.5, h*0.40, doorZ+0.028)
	bs.chrome.AddBox(-doorW*0.46, h*0.15, doorZ+0.026, doorW*0.46, h*0.39, doorZ+0.032)
	// Twin illuminated coin-reject slots.
	for _, cx := range []float64{-doorW * 0.20, doorW * 0.20} {
		bs.neonPri.AddBox(cx-0.032, h*0.29, doorZ+0.030, cx+0.032, h*0.34, doorZ+0.044)
		bs.bezel.AddBox(cx-0.036, h*0.18, doorZ+0.030, cx+0.036, h*0.24, doorZ+0.042)
	}

	// Slanted control deck protruding forward.
	deckY := baseH + 0.03
	deckZ := hd * 0.44
	bs.bezel.AddOrientedBox([3]float64{0, deckY, deckZ}, w-wallT*1.6, 0.08, d*0.42, 0.16, 0, 0)
	bs.chrome.AddBox(-hw+wallT, deckY-0.05, hd*0.82, hw-wallT, deckY-0.01, hd*0.86)

	// Twin joysticks (ball-top chrome shafts) and 6-button arcade clusters.
	stickSpread := w * 0.22
	for pIdx, px := range []float64{-stickSpread, stickSpread} {
		sx := px - 0.05 + rng.Signed(0.006)
		sz := deckZ + 0.03
		bs.bezel.AddCylinderBetween([3]float64{sx, deckY + 0.02, sz}, [3]float64{sx, deckY + 0.04, sz}, 0.036, 0.032, 10)
		bs.chrome.AddCylinderBetween([3]float64{sx, deckY + 0.04, sz}, [3]float64{sx, deckY + 0.11, sz}, 0.009, 0.009, 8)
		if pIdx == 0 {
			bs.neonPri.AddSphere([3]float64{sx, deckY + 0.125, sz}, 0.024, 0.024, 0.024, 10, 8)
		} else {
			bs.neonSec.AddSphere([3]float64{sx, deckY + 0.125, sz}, 0.024, 0.024, 0.024, 10, 8)
		}

		// 2x3 arcade pushbuttons beside each joystick.
		for row := range 2 {
			for col := range 3 {
				bx := px + 0.03 + float64(col)*0.042
				bz := deckZ + 0.01 + float64(row)*0.046
				by := deckY + 0.045 - float64(row)*0.007
				target := &bs.neonSec
				if (row+col+pIdx+rng.Intn(2))%2 == 0 {
					target = &bs.neonPri
				}
				bs.bezel.AddCylinderBetween([3]float64{bx, by - 0.01, bz}, [3]float64{bx, by + 0.008, bz}, 0.017, 0.017, 8)
				target.AddCylinderBetween([3]float64{bx, by + 0.008, bz}, [3]float64{bx, by + 0.020, bz}, 0.013, 0.012, 8)
			}
		}
	}

	// Angled CRT monitor bezel, glowing screen, and protective glass pane.
	crtY := h * 0.67
	crtZ := hd * 0.04
	crtTilt := -0.34
	bs.bezel.AddOrientedBox([3]float64{0, crtY, crtZ - 0.03}, w-wallT*2.1, h*0.32, 0.08, crtTilt, 0, 0)
	bs.screen.AddOrientedBox([3]float64{0, crtY, crtZ + 0.015}, w*0.74, h*0.24, 0.022, crtTilt, 0, 0)
	bs.glass.AddOrientedBox([3]float64{0, crtY, crtZ + 0.042}, w*0.80, h*0.27, 0.010, crtTilt, 0, 0)

	// Speaker grille strip below marquee.
	bs.bezel.AddBox(-hw+wallT, h*0.83, hd*0.10, hw-wallT, h*0.87, hd*0.36)
	for i := range 6 {
		gx := (-0.34 + float64(i)*0.136) * w
		bs.chrome.AddBox(gx-0.018, h*0.84, hd*0.355, gx+0.018, h*0.86, hd*0.368)
	}

	// Overhanging backlit marquee header box.
	marqY0 := h * 0.87
	marqY1 := h * 0.98
	bs.cabinet.AddBox(-hw, marqY0, hd*0.18, hw, marqY1, hd*0.60)
	bs.marquee.AddOrientedBox([3]float64{0, 0.5 * (marqY0 + marqY1), hd * 0.61}, w-wallT*1.8, (marqY1-marqY0)*0.82, 0.026, 0.12, 0, 0)
	bs.chrome.AddBox(-hw+0.01, marqY0-0.01, hd*0.58, hw-0.01, marqY0+0.01, hd*0.63)
	bs.chrome.AddBox(-hw+0.01, marqY1-0.01, hd*0.58, hw-0.01, marqY1+0.01, hd*0.63)
}

// -----------------------------------------------------------------------------
// 2. pinball-table: slanted glass-topped pinball machine on 4 chrome legs
//    with tall illuminated backglass scoreboard, flippers, glowing bumpers,
//    and side plunger rod.
// -----------------------------------------------------------------------------

func arcadBuildPinballTable(bs *arcadBuilderSet, w, d, h float64, rng *arcadRNG) {
	hw := w * 0.5
	hd := d * 0.5
	legH := h * 0.44
	bodyH := h * 0.16

	// 4 tapered chrome legs with rubber leveling feet.
	legX := hw - 0.055
	legZFront := hd - 0.08
	legZBack := -hd + 0.12
	for _, lx := range []float64{-legX, legX} {
		for _, lz := range []float64{legZFront, legZBack} {
			topY := legH
			if lz < 0 {
				topY += 0.05 // rear tilt elevation
			}
			bs.bezel.AddCylinderBetween([3]float64{lx, 0, lz}, [3]float64{lx, 0.035, lz}, 0.034, 0.028, 8)
			bs.chrome.AddCylinderBetween([3]float64{lx, 0.035, lz}, [3]float64{lx, topY, lz}, 0.024, 0.032, 8)
		}
	}

	// Slanted pinball cabinet body & chrome lockdown bar.
	bodyTilt := 0.065
	bodyCenterY := legH + bodyH*0.5 + 0.02
	bs.cabinet.AddOrientedBox([3]float64{0, bodyCenterY, 0.03}, w, bodyH, d*0.92, bodyTilt, 0, 0)
	// Side chrome rails & front lockdown bar.
	for _, sx := range []float64{-hw + 0.018, hw - 0.018} {
		bs.chrome.AddOrientedBox([3]float64{sx, bodyCenterY + bodyH*0.50, 0.03}, 0.038, 0.028, d*0.93, bodyTilt, 0, 0)
	}
	bs.chrome.AddBox(-hw-0.005, legH+bodyH-0.04, hd-0.06, hw+0.005, legH+bodyH+0.02, hd+0.02)

	// Recessed dark playfield bed.
	pfY := bodyCenterY + bodyH*0.30
	bs.bezel.AddOrientedBox([3]float64{0, pfY, 0.02}, w*0.86, 0.03, d*0.84, bodyTilt, 0, 0)

	// Glowing pop bumpers arranged in classic triangle cluster + seed jitter.
	bumperCoords := [][2]float64{
		{-w * 0.16, -d * 0.14},
		{w * 0.16, -d * 0.16},
		{0.0, -d * 0.02},
		{-w * 0.22, d * 0.08},
		{w * 0.20, d * 0.06},
	}
	for i, bc := range bumperCoords {
		bx := bc[0] + rng.Signed(0.02)
		bz := bc[1] + rng.Signed(0.02)
		by := pfY + 0.02 - bz*math.Sin(bodyTilt)
		bs.chrome.AddCylinderBetween([3]float64{bx, by, bz}, [3]float64{bx, by + 0.045, bz}, 0.042, 0.036, 10)
		if i%2 == 0 {
			bs.neonPri.AddCylinderBetween([3]float64{bx, by + 0.045, bz}, [3]float64{bx, by + 0.072, bz}, 0.052, 0.046, 10)
		} else {
			bs.neonSec.AddCylinderBetween([3]float64{bx, by + 0.045, bz}, [3]float64{bx, by + 0.072, bz}, 0.052, 0.046, 10)
		}
	}

	// Illuminated lane guide rails and central target ramp.
	for _, rx := range []float64{-w * 0.34, w * 0.34} {
		bs.neonSec.AddOrientedBox([3]float64{rx, pfY + 0.045, -d * 0.04}, 0.018, 0.024, d*0.58, bodyTilt, 0, 0)
	}
	bs.chrome.AddOrientedBox([3]float64{0, pfY + 0.055, -d * 0.26}, w*0.24, 0.014, d*0.20, bodyTilt-0.12, 0, 0)

	// Twin angled flippers near front drain.
	flipZ := hd * 0.56
	flipY := pfY + 0.032 - flipZ*math.Sin(bodyTilt)
	bs.neonPri.AddOrientedBox([3]float64{-w * 0.14, flipY, flipZ}, 0.15, 0.026, 0.036, bodyTilt, -0.42, 0)
	bs.neonPri.AddOrientedBox([3]float64{w * 0.14, flipY, flipZ}, 0.15, 0.026, 0.036, bodyTilt, 0.42, 0)

	// Side spring-loaded plunger rod on front-right face.
	plungeX := hw * 0.72
	plungeY := legH + bodyH*0.42
	bs.chrome.AddCylinderBetween([3]float64{plungeX, plungeY, hd - 0.04}, [3]float64{plungeX, plungeY, hd + 0.11}, 0.012, 0.012, 8)
	bs.vinyl.AddSphere([3]float64{plungeX, plungeY, hd + 0.125}, 0.026, 0.026, 0.026, 10, 8)
	// Side flipper buttons.
	for _, sx := range []float64{-hw - 0.012, hw + 0.012} {
		bs.neonPri.AddCylinderBetween([3]float64{sx - 0.01, plungeY + 0.04, hd * 0.62}, [3]float64{sx + 0.01, plungeY + 0.04, hd * 0.62}, 0.022, 0.022, 8)
	}

	// Protective clear glass cover over the playfield.
	bs.glass.AddOrientedBox([3]float64{0, bodyCenterY + bodyH*0.51, 0.03}, w*0.92, 0.012, d*0.88, bodyTilt, 0, 0)

	// Tall upright backbox with illuminated backglass scoreboard & dot-matrix display.
	bbY0 := legH + bodyH + 0.04
	bbZ0 := -hd
	bbZ1 := -hd + 0.28
	bs.cabinet.AddBox(-hw*1.04, bbY0, bbZ0, hw*1.04, h, bbZ1)
	bs.chrome.AddBox(-hw*1.05, bbY0, bbZ1-0.02, hw*1.05, bbY0+0.025, bbZ1+0.01)
	bs.chrome.AddBox(-hw*1.05, h-0.025, bbZ1-0.02, hw*1.05, h, bbZ1+0.01)
	// Glowing backglass art panel.
	bs.marquee.AddBox(-hw*0.92, bbY0+0.16, bbZ1-0.005, hw*0.92, h-0.06, bbZ1+0.018)
	// Lower dot-matrix score strip + twin speaker grilles.
	bs.bezel.AddBox(-hw*0.96, bbY0+0.025, bbZ1-0.005, hw*0.96, bbY0+0.15, bbZ1+0.020)
	bs.screen.AddBox(-hw*0.44, bbY0+0.045, bbZ1+0.018, hw*0.44, bbY0+0.13, bbZ1+0.028)
	for _, sx := range []float64{-hw * 0.72, hw * 0.72} {
		bs.chrome.AddCylinderBetween([3]float64{sx, bbY0 + 0.085, bbZ1 + 0.018}, [3]float64{sx, bbY0 + 0.085, bbZ1 + 0.028}, 0.055, 0.055, 10)
	}
}

// -----------------------------------------------------------------------------
// 3. jukebox: classic arched Wurlitzer-style chrome & glowing neon-tube jukebox
//    with curved top arch, speaker grille, illuminated song-selector rack,
//    and glowing rainbow side tubes.
// -----------------------------------------------------------------------------

func arcadBuildJukebox(bs *arcadBuilderSet, w, d, h float64, rng *arcadRNG) {
	hw := w * 0.5
	hd := d * 0.5
	archBaseY := h - hw
	if archBaseY < h*0.58 {
		archBaseY = h * 0.58
	}
	archRY := h - archBaseY

	// Stepped base plinth with chrome kick trim.
	bs.bezel.AddBox(-hw*1.02, 0, -hd*1.02, hw*1.02, 0.08, hd*1.02)
	bs.chrome.AddBox(-hw*1.04, 0.07, -hd*1.04, hw*1.04, 0.11, hd*1.04)

	// Main wooden/laminate rectangular body + curved top arch.
	bs.cabinet.AddBox(-hw, 0.11, -hd, hw, archBaseY, hd*0.86)
	bs.cabinet.addArchSolid(0, archBaseY, -hd, hd*0.86, hw, archRY, 16)

	// Outer twin glowing neon arch tubes wrapping the entire front silhouette.
	tubeSegs := 18
	priPts := make([][3]float64, 0, tubeSegs+3)
	secPts := make([][3]float64, 0, tubeSegs+3)
	priPts = append(priPts, [3]float64{hw * 0.96, 0.14, hd * 0.90})
	secPts = append(secPts, [3]float64{hw * 0.85, 0.18, hd * 0.91})
	for i := range tubeSegs + 1 {
		ang := math.Pi * float64(i) / float64(tubeSegs)
		priPts = append(priPts, [3]float64{hw * 0.96 * math.Cos(ang), archBaseY + archRY*0.96*math.Sin(ang), hd * 0.90})
		secPts = append(secPts, [3]float64{hw * 0.85 * math.Cos(ang), archBaseY + archRY*0.85*math.Sin(ang), hd * 0.91})
	}
	priPts = append(priPts, [3]float64{-hw * 0.96, 0.14, hd * 0.90})
	secPts = append(secPts, [3]float64{-hw * 0.85, 0.18, hd * 0.91})
	bs.neonPri.AddTubePath(priPts, 0.026, 8)
	bs.neonSec.AddTubePath(secPts, 0.022, 8)

	// Chrome pilaster strips framing the side tubes.
	for _, sx := range []float64{-hw * 0.76, hw * 0.76} {
		bs.chrome.AddBox(sx-0.022, 0.12, hd*0.84, sx+0.022, archBaseY+0.04, hd*0.96)
		// Decorative chrome horizontal ribs along pilasters.
		for r := range 5 {
			ry := 0.22 + float64(r)*(archBaseY-0.30)/4.0
			bs.chrome.AddBox(sx-0.048, ry-0.012, hd*0.86, sx+0.048, ry+0.012, hd*0.98)
		}
	}

	// Lower speaker grille bay with chrome vertical louvres & backlit fabric.
	spkY0 := 0.16
	spkY1 := h * 0.48
	bs.vinyl.AddBox(-hw*0.68, spkY0, hd*0.82, hw*0.68, spkY1, hd*0.88)
	bs.chrome.AddBox(-hw*0.70, spkY0-0.02, hd*0.86, hw*0.70, spkY0+0.015, hd*0.94)
	bs.chrome.AddBox(-hw*0.70, spkY1-0.015, hd*0.86, hw*0.70, spkY1+0.02, hd*0.94)
	bars := 7 + rng.Intn(3)
	for i := range bars {
		t := float64(i)/float64(bars-1)*2.0 - 1.0
		bx := t * hw * 0.60
		bs.chrome.AddCylinderBetween([3]float64{bx, spkY0, hd * 0.91}, [3]float64{bx, spkY1, hd * 0.91}, 0.012, 0.012, 6)
	}
	// Center chrome emblem crest on speaker grille.
	bs.chrome.AddSphere([3]float64{0, 0.5 * (spkY0 + spkY1), hd * 0.92}, 0.07, 0.11, 0.03, 10, 8)
	bs.neonPri.AddSphere([3]float64{0, 0.5 * (spkY0 + spkY1), hd * 0.94}, 0.035, 0.055, 0.02, 8, 6)

	// Mid-section illuminated song-selector rack & push-button bank.
	selY0 := h * 0.52
	selY1 := archBaseY + 0.04
	bs.bezel.AddBox(-hw*0.68, selY0, hd*0.82, hw*0.68, selY1, hd*0.90)
	bs.marquee.AddBox(-hw*0.60, selY0+0.08, hd*0.89, hw*0.60, selY1-0.04, hd*0.92)
	// Row of chrome selector buttons below the title strips.
	for i := range 8 {
		bx := (-0.52 + float64(i)*0.148) * hw
		bs.chrome.AddBox(bx-0.016, selY0+0.02, hd*0.90, bx+0.016, selY0+0.055, hd*0.945)
	}

	// Curved upper vinyl-record turntable viewing window under clear glass.
	bs.bezel.addArchSolid(0, archBaseY+0.03, hd*0.76, hd*0.87, hw*0.68, archRY*0.68, 14)
	bs.screen.addArchSolid(0, archBaseY+0.05, hd*0.85, hd*0.89, hw*0.58, archRY*0.56, 14)
	// Spinning vinyl record silhouette inside window.
	bs.bezel.AddCylinderBetween([3]float64{0, archBaseY + archRY*0.26, hd * 0.88}, [3]float64{0, archBaseY + archRY*0.26, hd * 0.905}, hw*0.26, hw*0.26, 14)
	bs.neonSec.AddCylinderBetween([3]float64{0, archBaseY + archRY*0.26, hd * 0.905}, [3]float64{0, archBaseY + archRY*0.26, hd * 0.915}, hw*0.09, hw*0.09, 10)
	bs.glass.addArchSolid(0, archBaseY+0.03, hd*0.91, hd*0.93, hw*0.66, archRY*0.66, 14)
}

// -----------------------------------------------------------------------------
// 4. claw-machine: tall glass-walled arcade prize crane cabinet with chrome
//    frame, overhead gantry rail + suspended 3-prong mechanical claw,
//    joystick console, prize chute, and plush/prize cube pile inside.
// -----------------------------------------------------------------------------

func arcadBuildClawMachine(bs *arcadBuilderSet, w, d, h float64, rng *arcadRNG) {
	hw := w * 0.5
	hd := d * 0.5
	baseH := h * 0.40
	topY0 := h * 0.88

	// Lower cabinet base with illuminated front trim.
	bs.bezel.AddBox(-hw+0.02, 0, -hd+0.02, hw-0.02, 0.05, hd-0.02)
	bs.cabinet.AddBox(-hw, 0.05, -hd, hw, baseH, hd)
	bs.neonPri.AddBox(-hw+0.04, 0.08, hd-0.005, hw-0.04, 0.12, hd+0.015)

	// Recessed prize chute door on lower-left front.
	bs.bezel.AddBox(-hw*0.82, 0.16, hd-0.02, -hw*0.14, baseH-0.14, hd+0.025)
	bs.chrome.AddBox(-hw*0.84, 0.14, hd, -hw*0.12, 0.17, hd+0.032)
	bs.chrome.AddBox(-hw*0.84, baseH-0.15, hd, -hw*0.12, baseH-0.12, hd+0.032)

	// Front joystick control ledge & coin slot on lower-right.
	ledgeY := baseH - 0.04
	bs.bezel.AddBox(-hw*0.04, ledgeY-0.05, hd, hw*0.84, ledgeY+0.04, hd+0.14)
	bs.chrome.AddBox(-hw*0.05, ledgeY+0.03, hd+0.12, hw*0.85, ledgeY+0.05, hd+0.15)
	// Crane joystick + drop button.
	jx := hw * 0.24
	bs.chrome.AddCylinderBetween([3]float64{jx, ledgeY + 0.04, hd + 0.07}, [3]float64{jx, ledgeY + 0.12, hd + 0.07}, 0.009, 0.009, 8)
	bs.neonPri.AddSphere([3]float64{jx, ledgeY + 0.135, hd + 0.07}, 0.024, 0.024, 0.024, 10, 8)
	bs.neonSec.AddCylinderBetween([3]float64{hw * 0.58, ledgeY + 0.04, hd + 0.07}, [3]float64{hw * 0.58, ledgeY + 0.068, hd + 0.07}, 0.026, 0.024, 10)

	// 4 vertical chrome corner posts + neon edge strips framing the glass vitrine.
	postR := 0.028
	for _, px := range []float64{-hw + postR, hw - postR} {
		for _, pz := range []float64{-hd + postR, hd - postR} {
			bs.chrome.AddBox(px-postR, baseH, pz-postR, px+postR, topY0, pz+postR)
		}
	}
	for _, px := range []float64{-hw + 0.01, hw - 0.01} {
		bs.neonSec.AddCylinderBetween([3]float64{px, baseH + 0.04, hd + 0.005}, [3]float64{px, topY0 - 0.04, hd + 0.005}, 0.012, 0.012, 6)
	}

	// Clear glass enclosure walls (front, left, right) & mirror/laminate back panel.
	bs.cabinet.AddBox(-hw+0.04, baseH, -hd, hw-0.04, topY0, -hd+0.04)
	bs.glass.AddBox(-hw+0.05, baseH+0.02, hd-0.015, hw-0.05, topY0-0.02, hd-0.003)
	bs.glass.AddBox(-hw+0.003, baseH+0.02, -hd+0.05, -hw+0.015, topY0-0.02, hd-0.05)
	bs.glass.AddBox(hw-0.015, baseH+0.02, -hd+0.05, hw-0.003, topY0-0.02, hd-0.05)

	// Internal prize drop chute divider wall.
	bs.glass.AddBox(-hw*0.12, baseH, -hd*0.10, -hw*0.10, baseH+0.28, hd-0.06)
	bs.glass.AddBox(-hw+0.05, baseH, -hd*0.10, -hw*0.10, baseH+0.28, -hd*0.08)

	// Overhead crane gantry rails & trolley + suspended 3-prong mechanical claw.
	gantryY := topY0 - 0.07
	clawX := rng.RangeF(-hw*0.25, hw*0.35)
	clawZ := rng.RangeF(-hd*0.25, hd*0.22)
	for _, gz := range []float64{-hd * 0.72, hd * 0.72} {
		bs.chrome.AddCylinderBetween([3]float64{-hw + 0.05, gantryY, gz}, [3]float64{hw - 0.05, gantryY, gz}, 0.014, 0.014, 6)
	}
	bs.chrome.AddCylinderBetween([3]float64{clawX, gantryY - 0.02, -hd * 0.74}, [3]float64{clawX, gantryY - 0.02, hd * 0.74}, 0.015, 0.015, 6)
	bs.bezel.AddBox(clawX-0.065, gantryY-0.07, clawZ-0.065, clawX+0.065, gantryY+0.02, clawZ+0.065)

	// Drop cable & 3-prong claw assembly.
	clawY := gantryY - rng.RangeF(0.28, 0.44)
	bs.chrome.AddCylinderBetween([3]float64{clawX, gantryY - 0.07, clawZ}, [3]float64{clawX, clawY + 0.06, clawZ}, 0.006, 0.006, 6)
	bs.chrome.AddCylinderBetween([3]float64{clawX, clawY + 0.06, clawZ}, [3]float64{clawX, clawY, clawZ}, 0.032, 0.026, 8)
	for p := range 3 {
		ang := 2.0 * math.Pi * float64(p) / 3.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{clawX + ca*0.024, clawY, clawZ + sa*0.024}
		p1 := [3]float64{clawX + ca*0.095, clawY - 0.075, clawZ + sa*0.095}
		p2 := [3]float64{clawX + ca*0.048, clawY - 0.165, clawZ + sa*0.048}
		bs.chrome.AddCylinderBetween(p0, p1, 0.009, 0.008, 6)
		bs.chrome.AddCylinderBetween(p1, p2, 0.008, 0.006, 6)
	}

	// Pile of plush/prize cubes & spheres resting on the playfield deck.
	prizeCount := 14
	for i := range prizeCount {
		px := rng.RangeF(-hw*0.62, hw*0.68)
		pz := rng.RangeF(-hd*0.64, hd*0.62)
		// Keep out of the front-left prize chute hole.
		if px < -hw*0.14 && pz > -hd*0.06 {
			px += hw * 0.72
		}
		layer := float64(i/7) * 0.12
		sz := rng.RangeF(0.11, 0.16)
		py := baseH + sz*0.5 + layer
		switch i % 3 {
		case 0:
			bs.vinyl.AddOrientedBox([3]float64{px, py, pz}, sz, sz, sz, rng.Signed(0.25), rng.RangeF(0, math.Pi), rng.Signed(0.25))
		case 1:
			bs.neonPri.AddSphere([3]float64{px, py, pz}, sz*0.52, sz*0.58, sz*0.52, 8, 6)
		default:
			bs.neonSec.AddOrientedBox([3]float64{px, py, pz}, sz*1.05, sz*0.85, sz*0.95, rng.Signed(0.2), rng.RangeF(0, math.Pi), rng.Signed(0.2))
		}
	}

	// Illuminated header crown marquee box.
	bs.cabinet.AddBox(-hw-0.01, topY0, -hd-0.01, hw+0.01, h, hd+0.01)
	bs.marquee.AddBox(-hw*0.88, topY0+0.03, hd+0.005, hw*0.88, h-0.03, hd+0.026)
	bs.chrome.AddBox(-hw-0.015, topY0-0.01, -hd-0.015, hw+0.015, topY0+0.018, hd+0.028)
}

// -----------------------------------------------------------------------------
// 5. vending-machine: retro illuminated soda/snack vending machine with
//    glowing front display panel, selection buttons, coin slot, and
//    recessed dispense bin.
// -----------------------------------------------------------------------------

func arcadBuildVendingMachine(bs *arcadBuilderSet, w, d, h float64, rng *arcadRNG) {
	hw := w * 0.5
	hd := d * 0.5

	// Heavy steel feet & main insulated cabinet shell.
	for _, fx := range []float64{-hw + 0.08, hw - 0.08} {
		for _, fz := range []float64{-hd + 0.08, hd - 0.08} {
			bs.bezel.AddCylinderBetween([3]float64{fx, 0, fz}, [3]float64{fx, 0.05, fz}, 0.04, 0.04, 8)
		}
	}
	bs.cabinet.AddBox(-hw, 0.05, -hd, hw, h, hd*0.88)
	// Chrome bezel surround around the entire front door.
	bs.chrome.AddBox(-hw-0.01, 0.06, hd*0.86, hw+0.01, h+0.005, hd*0.92)
	bs.bezel.AddBox(-hw+0.02, 0.08, hd*0.90, hw-0.02, h-0.02, hd*0.94)

	// Left-side large backlit soda brand graphic / snack display window.
	dispX0 := -hw * 0.86
	dispX1 := hw * 0.36
	dispY0 := h * 0.28
	dispY1 := h * 0.90
	bs.marquee.AddBox(dispX0, dispY0, hd*0.93, dispX1, dispY1, hd*0.955)
	// Glowing shelves / beverage rows behind clear glass.
	rows := 4
	for r := range rows {
		ry := dispY0 + 0.08 + float64(r)*(dispY1-dispY0-0.14)/float64(rows)
		bs.chrome.AddBox(dispX0+0.02, ry-0.012, hd*0.95, dispX1-0.02, ry+0.006, hd*0.975)
		for c := range 4 {
			cx := dispX0 + 0.08 + float64(c)*(dispX1-dispX0-0.16)/3.0 + rng.Signed(0.008)
			canTarget := &bs.neonSec
			if (r+c)%2 == 0 {
				canTarget = &bs.neonPri
			}
			canTarget.AddCylinderBetween([3]float64{cx, ry + 0.006, hd * 0.962}, [3]float64{cx, ry + 0.115, hd * 0.962}, 0.032, 0.032, 8)
		}
	}
	bs.glass.AddBox(dispX0-0.01, dispY0-0.01, hd*0.985, dispX1+0.01, dispY1+0.01, hd*1.00)

	// Right-side selection button stack, digital price readout & coin mechanism.
	colX := hw * 0.64
	bs.screen.AddBox(colX-0.085, h*0.76, hd*0.935, colX+0.085, h*0.84, hd*0.96)
	for i := range 6 {
		by := h*0.42 + float64(i)*0.052
		bs.chrome.AddBox(colX-0.09, by-0.016, hd*0.935, colX+0.09, by+0.016, hd*0.96)
		if i%2 == 0 {
			bs.neonPri.AddBox(colX-0.065, by-0.010, hd*0.958, colX+0.065, by+0.010, hd*0.975)
		} else {
			bs.neonSec.AddBox(colX-0.065, by-0.010, hd*0.958, colX+0.065, by+0.010, hd*0.975)
		}
	}
	// Coin slot & return lever.
	bs.chrome.AddBox(colX-0.06, h*0.26, hd*0.94, colX+0.06, h*0.36, hd*0.97)
	bs.neonPri.AddBox(colX-0.025, h*0.31, hd*0.968, colX+0.025, h*0.34, hd*0.982)

	// Recessed lower dispense bin with chrome push-flap.
	bs.bezel.AddBox(-hw*0.80, h*0.08, hd*0.88, hw*0.38, h*0.23, hd*0.96)
	bs.chrome.AddOrientedBox([3]float64{-hw * 0.21, h * 0.16, hd * 0.96}, w*0.54, h*0.10, 0.018, 0.18, 0, 0)
	bs.neonSec.AddBox(-hw*0.86, h*0.93, hd*0.94, hw*0.86, h*0.96, hd*0.97)
}

// -----------------------------------------------------------------------------
// 6. diner-booth: 50s/80s retro diner booth with twin ribbed vinyl seats,
//    chrome-trimmed Formica tabletop, tabletop napkin dispenser, and
//    glowing neon wall sconce.
// -----------------------------------------------------------------------------

func arcadBuildDinerBooth(bs *arcadBuilderSet, w, d, h float64, rng *arcadRNG) {
	hw := w * 0.5
	hd := d * 0.5

	// Rear diner wainscoting wall panel behind the booth.
	wallZ := -hd
	bs.cabinet.AddBox(-hw, 0, wallZ, hw, h, wallZ+0.08)
	bs.chrome.AddBox(-hw, h*0.68, wallZ+0.075, hw, h*0.72, wallZ+0.10)

	// Glowing neon wall sconce mounted centered on the rear wall.
	sconceY := h * 0.84
	bs.chrome.AddBox(-w*0.26, sconceY-0.08, wallZ+0.08, w*0.26, sconceY+0.08, wallZ+0.12)
	bs.neonPri.AddCylinderBetween([3]float64{-w * 0.22, sconceY + 0.03, wallZ + 0.14}, [3]float64{w * 0.22, sconceY + 0.03, wallZ + 0.14}, 0.018, 0.018, 8)
	bs.neonSec.AddCylinderBetween([3]float64{-w * 0.18, sconceY - 0.03, wallZ + 0.14}, [3]float64{w * 0.18, sconceY - 0.03, wallZ + 0.14}, 0.016, 0.016, 8)

	// Twin facing ribbed vinyl booth benches (left and right).
	benchW := w * 0.30
	seatH := 0.45
	backH := h * 0.74
	for _, side := range []float64{-1, 1} {
		bx0 := side * (hw - benchW)
		bx1 := side * hw
		if bx0 > bx1 {
			bx0, bx1 = bx1, bx0
		}
		// Recessed dark kick base.
		bs.bezel.AddBox(bx0+0.03, 0, wallZ+0.10, bx1-0.03, 0.14, hd*0.88)
		// Bench wooden/laminate shell.
		bs.cabinet.AddBox(bx0, 0.14, wallZ+0.08, bx1, seatH-0.06, hd*0.92)
		// Seat cushion.
		bs.vinyl.AddBox(bx0, seatH-0.06, wallZ+0.09, bx1, seatH+0.04, hd*0.92)

		// Tall ribbed vinyl backrest on the outer side of each bench.
		var backX0, backX1 float64
		if side < 0 {
			backX0 = -hw
			backX1 = -hw + 0.14
		} else {
			backX0 = hw - 0.14
			backX1 = hw
		}
		bs.cabinet.AddBox(backX0, seatH, wallZ+0.08, backX1, backH, hd*0.92)
		// Vertical ribbed cushion channels.
		ribs := 5
		ribSpan := (hd*0.90 - (wallZ + 0.10)) / float64(ribs)
		for r := range ribs {
			rz0 := wallZ + 0.11 + float64(r)*ribSpan
			rz1 := rz0 + ribSpan - 0.025
			innerX := backX1
			if side > 0 {
				innerX = backX0
			}
			bs.vinyl.AddBox(innerX-side*0.01, seatH+0.04, rz0, innerX-side*0.07, backH-0.03, rz1)
		}
		// Chrome top crest rail on each bench.
		bs.chrome.AddBox(backX0-0.005, backH-0.01, wallZ+0.08, backX1+0.005, backH+0.025, hd*0.93)
	}

	// Central pedestal Formica diner table with ribbed chrome edge banding.
	tableW := w * 0.42
	tableH := 0.76
	tableZ0 := wallZ + 0.16
	tableZ1 := hd * 0.88
	tableCZ := 0.5 * (tableZ0 + tableZ1)
	// Chrome base flange & central column.
	bs.chrome.AddBox(-0.22, 0, tableCZ-0.22, 0.22, 0.035, tableCZ+0.22)
	bs.chrome.AddCylinderBetween([3]float64{0, 0.035, tableCZ}, [3]float64{0, tableH - 0.04, tableCZ}, 0.048, 0.044, 12)
	// Formica tabletop + thick chrome perimeter band.
	bs.marquee.AddBox(-tableW*0.5, tableH-0.04, tableZ0, tableW*0.5, tableH, tableZ1)
	bs.chrome.AddBox(-tableW*0.5-0.012, tableH-0.044, tableZ0-0.012, tableW*0.5+0.012, tableH+0.004, tableZ0+0.012)
	bs.chrome.AddBox(-tableW*0.5-0.012, tableH-0.044, tableZ1-0.012, tableW*0.5+0.012, tableH+0.004, tableZ1+0.012)
	bs.chrome.AddBox(-tableW*0.5-0.012, tableH-0.044, tableZ0, -tableW*0.5+0.012, tableH+0.004, tableZ1)
	bs.chrome.AddBox(tableW*0.5-0.012, tableH-0.044, tableZ0, tableW*0.5+0.012, tableH+0.004, tableZ1)

	// Tabletop chrome napkin dispenser & twin condiment shakers.
	napZ := tableZ0 + 0.16 + rng.Signed(0.02)
	bs.chrome.AddBox(-0.055, tableH, napZ-0.04, 0.055, tableH+0.135, napZ+0.04)
	bs.glass.AddCylinderBetween([3]float64{-0.11, tableH, napZ + 0.08}, [3]float64{-0.11, tableH + 0.08, napZ + 0.08}, 0.024, 0.020, 8)
	bs.chrome.AddCylinderBetween([3]float64{-0.11, tableH + 0.08, napZ + 0.08}, [3]float64{-0.11, tableH + 0.10, napZ + 0.08}, 0.021, 0.018, 8)
	bs.vinyl.AddCylinderBetween([3]float64{0.11, tableH, napZ + 0.09}, [3]float64{0.11, tableH + 0.14, napZ + 0.09}, 0.026, 0.016, 8)
}

// -----------------------------------------------------------------------------
// 7. crt-stack: stacked retro broadcast CRT monitor wall / synthwave terminal
//    bank with glowing scanline screens, ventilation louvers, and cable coils.
// -----------------------------------------------------------------------------

func arcadBuildCRTStack(bs *arcadBuilderSet, w, d, h float64, rng *arcadRNG) {
	hw := w * 0.5
	hd := d * 0.5

	// Heavy steel equipment rack plinth.
	plinthH := 0.20
	bs.bezel.AddBox(-hw, 0, -hd*0.86, hw, plinthH, hd*0.86)
	bs.chrome.AddBox(-hw-0.01, plinthH-0.02, -hd*0.88, hw+0.01, plinthH+0.01, hd*0.88)

	// Helper to build one chunky broadcast CRT monitor box.
	addCRT := func(cx, cy, cz, mw, mh, md, yaw float64, screenMat *arcadMeshBuilder) {
		// Main casing + tapered rear tube housing.
		bs.bezel.AddOrientedBox([3]float64{cx, cy, cz}, mw, mh, md*0.72, 0, yaw, 0)
		bs.cabinet.AddOrientedBox([3]float64{cx, cy, cz - md*0.42}, mw*0.74, mh*0.74, md*0.36, 0, yaw, 0)
		// Glowing slightly-convex CRT screen face & clear glass cover.
		screenMat.AddOrientedBox([3]float64{cx, cy + mh*0.04, cz + md*0.365}, mw*0.78, mh*0.66, 0.022, 0, yaw, 0)
		bs.glass.AddOrientedBox([3]float64{cx, cy + mh*0.04, cz + md*0.382}, mw*0.82, mh*0.70, 0.008, 0, yaw, 0)
		// Lower control dial strip + power LED.
		bs.chrome.AddOrientedBox([3]float64{cx, cy - mh*0.36, cz + md*0.365}, mw*0.82, mh*0.08, 0.016, 0, yaw, 0)
		bs.neonPri.AddOrientedBox([3]float64{cx + mw*0.32, cy - mh*0.36, cz + md*0.378}, 0.024, 0.020, 0.012, 0, yaw, 0)
		// Side ventilation louvers.
		for v := range 4 {
			vy := cy - mh*0.22 + float64(v)*(mh*0.14)
			bs.chrome.AddOrientedBox([3]float64{cx - mw*0.505, vy, cz - md*0.05}, 0.012, 0.014, md*0.44, 0, yaw, 0)
			bs.chrome.AddOrientedBox([3]float64{cx + mw*0.505, vy, cz - md*0.05}, 0.012, 0.014, md*0.44, 0, yaw, 0)
		}
	}

	// Row 1 (bottom): 3 large broadcast monitors.
	r1H := (h - plinthH) * 0.36
	r1Y := plinthH + r1H*0.5
	for i := range 3 {
		mx := (-0.34 + float64(i)*0.34) * w
		mw := w * 0.31
		yaw := rng.Signed(0.08)
		mat := &bs.screen
		if i == 1 {
			mat = &bs.marquee
		}
		addCRT(mx, r1Y, rng.Signed(0.04), mw, r1H*0.94, d*0.78, yaw, mat)
	}

	// Row 2 (middle): 4 medium studio CRTs.
	r2H := (h - plinthH) * 0.34
	r2Y := plinthH + r1H + r2H*0.5
	for i := range 4 {
		mx := (-0.36 + float64(i)*0.24) * w
		mw := w * 0.225
		yaw := rng.Signed(0.10)
		mat := &bs.screen
		if (i+rng.Intn(2))%2 == 0 {
			mat = &bs.neonSec
		}
		addCRT(mx, r2Y, rng.Signed(0.05), mw, r2H*0.92, d*0.70, yaw, mat)
	}

	// Row 3 (top): 2 angled hero monitors + neon status bar.
	r3H := (h - plinthH) * 0.30
	r3Y := plinthH + r1H + r2H + r3H*0.5
	addCRT(-w*0.20, r3Y, 0.02, w*0.32, r3H*0.92, d*0.64, 0.08+rng.Signed(0.05), &bs.neonPri)
	addCRT(w*0.20, r3Y, 0.02, w*0.32, r3H*0.92, d*0.64, -0.08+rng.Signed(0.05), &bs.screen)

	// Tangled coaxial cable coils draping along the rear and sides.
	for c := range 4 {
		cx := (-0.36 + float64(c)*0.24) * w
		pts := make([][3]float64, 9)
		for k := range pts {
			t := float64(k) / 8.0
			pts[k] = [3]float64{
				cx + math.Sin(t*math.Pi*2.0+float64(c))*0.14,
				plinthH + 0.05 + (1.0-t)*(h-plinthH-0.18),
				-hd*0.76 - math.Sin(t*math.Pi)*0.14,
			}
		}
		if c%2 == 0 {
			bs.bezel.AddTubePath(pts, 0.018, 6)
		} else {
			bs.neonSec.AddTubePath(pts, 0.014, 6)
		}
	}
}

// -----------------------------------------------------------------------------
// 8. arcade-room: complete miniature 80s arcade diorama combining checkered
//    floor, twin arcade cabinets, pinball table, claw machine, jukebox, and
//    glowing neon wall strips.
// -----------------------------------------------------------------------------

func arcadBuildArcadeRoom(bs *arcadBuilderSet, w, d, h float64, rng *arcadRNG) {
	hw := w * 0.5
	hd := d * 0.5
	floorH := 0.12

	// Checkered retro arcade floor base + raised alternating tiles.
	bs.bezel.AddBox(-hw, 0, -hd, hw, floorH, hd)
	tilesX, tilesZ := 6, 6
	tileW := w / float64(tilesX)
	tileD := d / float64(tilesZ)
	for ix := range tilesX {
		for iz := range tilesZ {
			if (ix+iz)%2 != 0 {
				continue
			}
			tx0 := -hw + float64(ix)*tileW + 0.01
			tz0 := -hd + float64(iz)*tileD + 0.01
			bs.vinyl.AddBox(tx0, floorH, tz0, tx0+tileW-0.02, floorH+0.014, tz0+tileD-0.02)
		}
	}

	// L-shaped rear & left interior diorama walls with neon light strips.
	wallT := 0.14
	bs.cabinet.AddBox(-hw, floorH, -hd, hw, h, -hd+wallT)
	bs.cabinet.AddBox(-hw, floorH, -hd, -hw+wallT, h, hd)
	// Horizontal neon tube strips running along both walls.
	for _, ny := range []float64{h * 0.78, h * 0.88} {
		target := &bs.neonPri
		if ny > h*0.82 {
			target = &bs.neonSec
		}
		target.AddCylinderBetween([3]float64{-hw + wallT + 0.03, ny, -hd + wallT + 0.04}, [3]float64{hw - 0.12, ny, -hd + wallT + 0.04}, 0.024, 0.024, 8)
		target.AddCylinderBetween([3]float64{-hw + wallT + 0.04, ny, -hd + wallT + 0.03}, [3]float64{-hw + wallT + 0.04, ny, hd - 0.12}, 0.024, 0.024, 8)
	}
	// Backlit "ARCADE" sign plaque on upper rear wall.
	bs.bezel.AddBox(-0.95, h*0.64, -hd+wallT, 0.95, h*0.92, -hd+wallT+0.06)
	bs.marquee.AddBox(-0.86, h*0.68, -hd+wallT+0.055, 0.86, h*0.88, -hd+wallT+0.085)

	// 1. Twin upright arcade cabinets along the rear wall.
	var cab1, cab2 arcadBuilderSet
	arcadBuildCabinet(&cab1, 0.76, 0.84, 1.82, rng)
	arcadBuildCabinet(&cab2, 0.76, 0.84, 1.82, rng)
	arcadAppendSet(bs, &cab1, [3]float64{-hw * 0.44, floorH + 0.014, -hd + 0.62}, 0, rng.Signed(0.04), 0, 1.0)
	arcadAppendSet(bs, &cab2, [3]float64{-hw * 0.12, floorH + 0.014, -hd + 0.62}, 0, rng.Signed(0.04), 0, 1.0)

	// 2. Claw machine on the right rear corner.
	var claw arcadBuilderSet
	arcadBuildClawMachine(&claw, 0.96, 0.92, 2.02, rng)
	arcadAppendSet(bs, &claw, [3]float64{hw * 0.56, floorH + 0.014, -hd + 0.68}, 0, -0.14+rng.Signed(0.04), 0, 1.0)

	// 3. Arched Wurlitzer jukebox tucked against the left wall.
	var juke arcadBuilderSet
	arcadBuildJukebox(&juke, 0.92, 0.72, 1.62, rng)
	arcadAppendSet(bs, &juke, [3]float64{-hw + 0.56, floorH + 0.014, hd * 0.24}, 0, math.Pi*0.5+rng.Signed(0.04), 0, 1.0)

	// 4. Slanted pinball table angled in the front-right floor area.
	var pinball arcadBuilderSet
	arcadBuildPinballTable(&pinball, 0.78, 1.48, 1.86, rng)
	arcadAppendSet(bs, &pinball, [3]float64{hw * 0.36, floorH + 0.014, hd * 0.32}, 0, -0.32+rng.Signed(0.05), 0, 1.0)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with moody neon arcade lighting
// -----------------------------------------------------------------------------

// BuildArcadeSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// retro arcade GLB asset under moody neon arcade lighting with hero framing.
func BuildArcadeSceneDoc(glbRelPath string, stats ArcadeStats) *sceneformat.SceneDoc {
	cx := 0.5 * (stats.Bounds.Min[0] + stats.Bounds.Max[0])
	cy := 0.5 * (stats.Bounds.Min[1] + stats.Bounds.Max[1])
	cz := 0.5 * (stats.Bounds.Min[2] + stats.Bounds.Max[2])

	spanX := max(0.5, stats.Bounds.Max[0]-stats.Bounds.Min[0])
	spanY := max(0.5, stats.Bounds.Max[1]-stats.Bounds.Min[1])
	spanZ := max(0.5, stats.Bounds.Max[2]-stats.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.70)

	az := 0.42 // ~24 deg front-right hero angle
	el := 0.22 // ~13 deg elevation
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.65, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := arcadLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := arcadResolveTheme(stats.Theme)
	if err != nil {
		_, pal, _ = arcadResolveTheme(DefaultArcadeTheme)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(100.0, dist*12.0))

	ambInt := float32(0.20)
	iblInt := float32(0.36)
	expVal := float32(1.10)
	fogDensity := float32(0.018)
	fogMaxOp := float32(0.78)

	keyInt := float32(1.15)
	priInt := float32(max(1.2, 2.0*stats.Glow))
	secInt := float32(max(1.0, 1.7*stats.Glow))

	modelID := "arcade_" + strings.ReplaceAll(stats.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    arcadRoundF32(camX),
			Y:    arcadRoundF32(camY),
			PosZ: arcadRoundF32(camZ),
			RotX: arcadRoundF32(camPitch),
			RotY: arcadRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "arcade_ceiling_key",
			Name: "Arcade Overhead Key",
			X:    arcadRoundF32(cx - dist*0.55),
			Y:    arcadRoundF32(cy + dist*1.25),
			PosZ: arcadRoundF32(cz + dist*0.55),
			RotX: -0.82,
			RotY: -0.54,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     "#7a88d8",
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "neon_primary_light",
			Name: "Primary Neon Tube",
			X:    arcadRoundF32(cx - spanX*0.60),
			Y:    arcadRoundF32(max(1.2, spanY*0.72)),
			PosZ: arcadRoundF32(cz + spanZ*0.70),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.primaryHex,
				Intensity: &priInt,
				Range:     arcadRoundF32(max(6.5, radius*3.5)),
			},
		},
		{
			ID:   "neon_secondary_light",
			Name: "Secondary Neon Rim",
			X:    arcadRoundF32(cx + spanX*0.62),
			Y:    arcadRoundF32(max(1.1, spanY*0.55)),
			PosZ: arcadRoundF32(cz - spanZ*0.48),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.secondaryHex,
				Intensity: &secInt,
				Range:     arcadRoundF32(max(6.5, radius*3.5)),
			},
		},
		{
			ID:    modelID,
			Name:  "Arcade " + stats.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Retro Arcade - " + stats.Type,
		Environment: &sceneformat.EnvironmentDoc{
			Sky: &sceneformat.SkyDoc{
				Kind:    "gradient",
				Zenith:  pal.skyZenith,
				Horizon: pal.skyHorizon,
				Ground:  "#06050c",
			},
			AmbientColor:     "#2b2448",
			AmbientIntensity: &ambInt,
			IBLIntensity:     &iblInt,
			Fog: &sceneformat.FogDoc{
				Mode:          sceneformat.FogExp2,
				Color:         pal.fogColor,
				Density:       fogDensity,
				MaxOpacity:    &fogMaxOp,
				HeightEnabled: true,
				HeightBase:    0,
				HeightFalloff: 0.25,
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

// BuildArcadeSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated retro arcade asset.
func BuildArcadeSceneYAML(glbRelPath string, stats ArcadeStats) ([]byte, error) {
	doc := BuildArcadeSceneDoc(glbRelPath, stats)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate arcade scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode arcade scene: %w", err)
	}
	return raw, nil
}

func arcadLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(arcadClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func arcadRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
