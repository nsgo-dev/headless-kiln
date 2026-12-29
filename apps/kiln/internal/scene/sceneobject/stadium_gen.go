package sceneobject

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

// Supported procedural sports stadium, field & arena prop preset types for BuildStadium.
const (
	StadiumTypeSoccerGoal      = "soccer-goal"
	StadiumTypeBasketballHoop  = "basketball-hoop"
	StadiumTypeBleachers       = "bleachers"
	StadiumTypeScoreboard      = "scoreboard"
	StadiumTypeFloodlightTower = "floodlight-tower"
	StadiumTypeDugout          = "dugout"
	StadiumTypeTrophyPodium    = "trophy-podium"
	StadiumTypeMiniStadium     = "mini-stadium"
)

// Supported stadium color & lighting palettes for BuildStadium.
const (
	StadiumPaletteClassic      = "classic"
	StadiumPaletteChampionship = "championship"
	StadiumPaletteNightNeon    = "night-neon"
	StadiumPaletteRetro        = "retro"
)

// Defaults and bounds for procedural sports stadium asset generation.
const (
	DefaultStadiumType    = StadiumTypeSoccerGoal
	DefaultStadiumPalette = StadiumPaletteClassic
	DefaultStadiumTiers   = 5
	MinStadiumTiers       = 2
	MaxStadiumTiers       = 12
	DefaultStadiumSeed    = int64(1)
)

// StadiumTypes returns all 8 supported sports stadium & pitch prop presets in canonical order.
func StadiumTypes() []string {
	return []string{
		StadiumTypeSoccerGoal,
		StadiumTypeBasketballHoop,
		StadiumTypeBleachers,
		StadiumTypeScoreboard,
		StadiumTypeFloodlightTower,
		StadiumTypeDugout,
		StadiumTypeTrophyPodium,
		StadiumTypeMiniStadium,
	}
}

// StadiumPalettes returns all 4 supported stadium palettes in canonical order.
func StadiumPalettes() []string {
	return []string{
		StadiumPaletteClassic,
		StadiumPaletteChampionship,
		StadiumPaletteNightNeon,
		StadiumPaletteRetro,
	}
}

// StadiumSpec configures procedural sports stadium, goalpost, bleacher, scoreboard,
// and pitch prop generation. Generated assets rest flush on y = 0 with deterministic
// geometry, clean UVs, outward unit normals, tangents, and distinct PBR materials.
type StadiumSpec struct {
	Type          string  `json:"type,omitempty"`
	Palette       string  `json:"palette,omitempty"`
	Tiers         int     `json:"tiers,omitempty"`
	TiersExplicit bool    `json:"-"`
	Width         float64 `json:"width,omitempty"`
	Depth         float64 `json:"depth,omitempty"`
	Height        float64 `json:"height,omitempty"`
	Seed          int64   `json:"seed,omitempty"`
}

// StadiumStats summarizes a generated procedural sports stadium asset.
type StadiumStats struct {
	Type        string         `json:"type"`
	Palette     string         `json:"palette"`
	Tiers       int            `json:"tiers"`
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

type stadDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func stadDefaultDims(preset string) (stadDefaults, bool) {
	switch preset {
	case StadiumTypeSoccerGoal:
		return stadDefaults{Width: 7.32, Depth: 2.40, Height: 2.44}, true
	case StadiumTypeBasketballHoop:
		return stadDefaults{Width: 1.83, Depth: 2.30, Height: 3.95}, true
	case StadiumTypeBleachers:
		return stadDefaults{Width: 10.0, Depth: 6.40, Height: 5.20}, true
	case StadiumTypeScoreboard:
		return stadDefaults{Width: 8.80, Depth: 1.80, Height: 9.20}, true
	case StadiumTypeFloodlightTower:
		return stadDefaults{Width: 2.40, Depth: 2.40, Height: 15.5}, true
	case StadiumTypeDugout:
		return stadDefaults{Width: 5.60, Depth: 2.20, Height: 2.35}, true
	case StadiumTypeTrophyPodium:
		return stadDefaults{Width: 3.60, Depth: 1.60, Height: 2.20}, true
	case StadiumTypeMiniStadium:
		return stadDefaults{Width: 22.0, Depth: 15.0, Height: 8.50}, true
	default:
		return stadDefaults{}, false
	}
}

type stadPaletteSpec struct {
	seatPriRGB    [3]float32
	seatSecRGB    [3]float32
	turfDarkRGB   [3]float32
	turfLightRGB  [3]float32
	ledRGB        [3]float32
	floodRGB      [3]float32
	emissiveScale float32
	skyZenith     string
	skyHorizon    string
	skyGround     string
	fogColor      string
	keyHex        string
	floodHex      string
	ambientHex    string
	keyIntensity  float32
	floodInt      float32
	ambientInt    float32
	iblInt        float32
}

func stadResolvePalette(name string) (string, stadPaletteSpec, error) {
	p := strings.ToLower(strings.TrimSpace(name))
	if p == "" {
		p = DefaultStadiumPalette
	}
	switch p {
	case StadiumPaletteClassic:
		return p, stadPaletteSpec{
			seatPriRGB:    [3]float32{0.12, 0.34, 0.74},
			seatSecRGB:    [3]float32{0.84, 0.18, 0.16},
			turfDarkRGB:   [3]float32{0.13, 0.42, 0.16},
			turfLightRGB:  [3]float32{0.21, 0.55, 0.22},
			ledRGB:        [3]float32{1.00, 0.74, 0.18},
			floodRGB:      [3]float32{1.00, 0.98, 0.92},
			emissiveScale: 1.45,
			skyZenith:     "#3474cc",
			skyHorizon:    "#b8daf5",
			skyGround:     "#2b3f28",
			fogColor:      "#c6dff0",
			keyHex:        "#fff4dc",
			floodHex:      "#e8f3ff",
			ambientHex:    "#9bb8d6",
			keyIntensity:  2.40,
			floodInt:      1.50,
			ambientInt:    0.55,
			iblInt:        0.65,
		}, nil
	case StadiumPaletteChampionship:
		return p, stadPaletteSpec{
			seatPriRGB:    [3]float32{0.08, 0.17, 0.38},
			seatSecRGB:    [3]float32{0.92, 0.72, 0.16},
			turfDarkRGB:   [3]float32{0.10, 0.38, 0.15},
			turfLightRGB:  [3]float32{0.18, 0.51, 0.21},
			ledRGB:        [3]float32{0.34, 0.88, 1.00},
			floodRGB:      [3]float32{0.94, 0.97, 1.00},
			emissiveScale: 1.85,
			skyZenith:     "#1c2f5c",
			skyHorizon:    "#d99662",
			skyGround:     "#1b281c",
			fogColor:      "#4d5975",
			keyHex:        "#ffd7a6",
			floodHex:      "#dceeff",
			ambientHex:    "#6e82ab",
			keyIntensity:  2.10,
			floodInt:      2.20,
			ambientInt:    0.42,
			iblInt:        0.55,
		}, nil
	case StadiumPaletteNightNeon:
		return p, stadPaletteSpec{
			seatPriRGB:    [3]float32{0.15, 0.12, 0.42},
			seatSecRGB:    [3]float32{0.06, 0.86, 0.96},
			turfDarkRGB:   [3]float32{0.08, 0.34, 0.18},
			turfLightRGB:  [3]float32{0.15, 0.46, 0.24},
			ledRGB:        [3]float32{1.00, 0.22, 0.74},
			floodRGB:      [3]float32{0.88, 0.96, 1.00},
			emissiveScale: 2.65,
			skyZenith:     "#070d1f",
			skyHorizon:    "#182a4f",
			skyGround:     "#0a1310",
			fogColor:      "#121e38",
			keyHex:        "#c9e4ff",
			floodHex:      "#7ce7ff",
			ambientHex:    "#394d78",
			keyIntensity:  1.45,
			floodInt:      2.80,
			ambientInt:    0.30,
			iblInt:        0.42,
		}, nil
	case StadiumPaletteRetro:
		return p, stadPaletteSpec{
			seatPriRGB:    [3]float32{0.14, 0.39, 0.27},
			seatSecRGB:    [3]float32{0.90, 0.46, 0.16},
			turfDarkRGB:   [3]float32{0.18, 0.40, 0.16},
			turfLightRGB:  [3]float32{0.27, 0.51, 0.22},
			ledRGB:        [3]float32{1.00, 0.62, 0.22},
			floodRGB:      [3]float32{1.00, 0.90, 0.72},
			emissiveScale: 1.25,
			skyZenith:     "#4d7ca6",
			skyHorizon:    "#e3cca8",
			skyGround:     "#343d26",
			fogColor:      "#d6c4a9",
			keyHex:        "#ffe8bf",
			floodHex:      "#fff0d4",
			ambientHex:    "#b5a68f",
			keyIntensity:  2.25,
			floodInt:      1.35,
			ambientInt:    0.50,
			iblInt:        0.60,
		}, nil
	default:
		return "", stadPaletteSpec{}, fmt.Errorf("scene: unsupported stadium palette %q (want one of: %s)", name, strings.Join(StadiumPalettes(), ", "))
	}
}

type stadResolvedSpec struct {
	preset  string
	palette string
	pal     stadPaletteSpec
	tiers   int
	width   float64
	depth   float64
	height  float64
	defDims stadDefaults
	seed    int64
}

func stadIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func stadResolveSpec(spec StadiumSpec) (stadResolvedSpec, error) {
	preset := strings.ToLower(strings.TrimSpace(spec.Type))
	if preset == "" {
		preset = DefaultStadiumType
	}
	defs, ok := stadDefaultDims(preset)
	if !ok {
		return stadResolvedSpec{}, fmt.Errorf("scene: unsupported stadium type %q (want one of: %s)", spec.Type, strings.Join(StadiumTypes(), ", "))
	}

	palName, pal, err := stadResolvePalette(spec.Palette)
	if err != nil {
		return stadResolvedSpec{}, err
	}

	tiers := spec.Tiers
	if !spec.TiersExplicit && tiers == 0 {
		tiers = DefaultStadiumTiers
	}
	if tiers < MinStadiumTiers || tiers > MaxStadiumTiers {
		return stadResolvedSpec{}, fmt.Errorf("scene: stadium tiers must be in [%d, %d], got %d", MinStadiumTiers, MaxStadiumTiers, spec.Tiers)
	}

	w := spec.Width
	if w == 0 {
		w = defs.Width
	} else if !stadIsPosFinite(w) {
		return stadResolvedSpec{}, fmt.Errorf("scene: stadium width must be positive, got %v", spec.Width)
	}

	d := spec.Depth
	if d == 0 {
		d = defs.Depth
	} else if !stadIsPosFinite(d) {
		return stadResolvedSpec{}, fmt.Errorf("scene: stadium depth must be positive, got %v", spec.Depth)
	}

	h := spec.Height
	if h == 0 {
		h = defs.Height
	} else if !stadIsPosFinite(h) {
		return stadResolvedSpec{}, fmt.Errorf("scene: stadium height must be positive, got %v", spec.Height)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultStadiumSeed
	}

	return stadResolvedSpec{
		preset:  preset,
		palette: palName,
		pal:     pal,
		tiers:   tiers,
		width:   w,
		depth:   d,
		height:  h,
		defDims: defs,
		seed:    seed,
	}, nil
}

// stadRNG is a deterministic xorshift64* PRNG for sports stadium asset generation.
type stadRNG struct {
	state uint64
}

func stadNewRNG(seed int64) *stadRNG {
	s := uint64(seed) ^ 0x5354414449554d31
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &stadRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *stadRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *stadRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *stadRNG) Signed(amp float64) float64 {
	return (r.Unit()*2.0 - 1.0) * amp
}

func (r *stadRNG) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// stadMeshBuilder accumulates positions, normals, UVs, and triangle indices for one PBR material slot.
type stadMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type stadBuilderSet struct {
	turfDark   stadMeshBuilder
	turfLight  stadMeshBuilder
	chalk      stadMeshBuilder
	paintSteel stadMeshBuilder
	galvTruss  stadMeshBuilder
	concrete   stadMeshBuilder
	seatPri    stadMeshBuilder
	seatSec    stadMeshBuilder
	glass      stadMeshBuilder
	ledBoard   stadMeshBuilder
	floodLight stadMeshBuilder
	netMesh    stadMeshBuilder
	gold       stadMeshBuilder
	silver     stadMeshBuilder
	bronze     stadMeshBuilder
	darkRubber stadMeshBuilder
}

func (bs *stadBuilderSet) AllBuilders() []*stadMeshBuilder {
	return []*stadMeshBuilder{
		&bs.turfDark, &bs.turfLight, &bs.chalk, &bs.paintSteel,
		&bs.galvTruss, &bs.concrete, &bs.seatPri, &bs.seatSec,
		&bs.glass, &bs.ledBoard, &bs.floodLight, &bs.netMesh,
		&bs.gold, &bs.silver, &bs.bronze, &bs.darkRubber,
	}
}

func stadVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func stadVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func stadVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func stadVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func stadVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func stadVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func stadVecNorm(a [3]float64) [3]float64 {
	l := stadVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func stadToVec3(a [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
}

func stadClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func stadRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func stadOrthoBasis(axis [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(stadVecDot(axis, up)) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := stadVecNorm(stadVecCross(up, axis))
	v := stadVecNorm(stadVecCross(axis, u))
	return u, v
}

func (b *stadMeshBuilder) AddQuad(a, bPt, c, d [3]float64, uvScale float64) {
	e1 := stadVecSub(bPt, a)
	e2 := stadVecSub(d, a)
	n := stadVecNorm(stadVecCross(e1, e2))
	uLen := stadVecLen(e1) * uvScale
	vLen := stadVecLen(e2) * uvScale
	if uLen < 1e-4 {
		uLen = 1
	}
	if vLen < 1e-4 {
		vLen = 1
	}
	base := uint32(len(b.Pos))
	nv := stadToVec3(n)
	b.Pos = append(b.Pos, stadToVec3(a), stadToVec3(bPt), stadToVec3(c), stadToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uLen), Y: 0},
		math3d.Vec2{X: float32(uLen), Y: float32(vLen)},
		math3d.Vec2{X: 0, Y: float32(vLen)},
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *stadMeshBuilder) AddTri(a, bPt, c [3]float64, uvScale float64) {
	e1 := stadVecSub(bPt, a)
	e2 := stadVecSub(c, a)
	n := stadVecNorm(stadVecCross(e1, e2))
	uLen := stadVecLen(e1) * uvScale
	vLen := stadVecLen(e2) * uvScale
	if uLen < 1e-4 {
		uLen = 1
	}
	if vLen < 1e-4 {
		vLen = 1
	}
	base := uint32(len(b.Pos))
	nv := stadToVec3(n)
	b.Pos = append(b.Pos, stadToVec3(a), stadToVec3(bPt), stadToVec3(c))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uLen), Y: 0},
		math3d.Vec2{X: float32(uLen * 0.5), Y: float32(vLen)},
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *stadMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *stadMeshBuilder) AddOrientedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	if sx < 1e-5 || sy < 1e-5 || sz < 1e-5 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(lx, ly, lz float64) [3]float64 {
		return stadVecAdd(center, stadRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *stadMeshBuilder) AddCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int) {
	if segs < 5 {
		segs = 5
	}
	diff := stadVecSub(p1, p0)
	length := stadVecLen(diff)
	if length < 1e-5 || (r0 < 1e-5 && r1 < 1e-5) {
		return
	}
	axis := stadVecScale(diff, 1.0/length)
	u, v := stadOrthoBasis(axis)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := range segs {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dir := stadVecAdd(stadVecScale(u, ca), stadVecScale(v, sa))
		ring0[i] = stadVecAdd(p0, stadVecScale(dir, r0))
		ring1[i] = stadVecAdd(p1, stadVecScale(dir, r1))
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

func (b *stadMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, segs, rings int) {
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

func (b *stadMeshBuilder) AddTubePath(pts [][3]float64, radius float64, segs int) {
	if len(pts) < 2 || radius < 1e-5 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		b.AddCylinderBetween(pts[i], pts[i+1], radius, radius, segs)
	}
}

func (b *stadMeshBuilder) addRingHorizontal(center [3]float64, majorR, tubeR float64, majorSegs, tubeSegs int) {
	if majorSegs < 8 {
		majorSegs = 8
	}
	pts := make([][3]float64, majorSegs+1)
	for i := range majorSegs + 1 {
		ang := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		pts[i] = [3]float64{
			center[0] + majorR*math.Cos(ang),
			center[1],
			center[2] + majorR*math.Sin(ang),
		}
	}
	b.AddTubePath(pts, tubeR, tubeSegs)
}

func (b *stadMeshBuilder) AddLathe(center [3]float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 6 {
		return
	}
	rings := make([][][3]float64, len(profile))
	for k, pr := range profile {
		r, y := pr[0], pr[1]
		ring := make([][3]float64, segs)
		for s := range segs {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			ring[s] = [3]float64{
				center[0] + r*math.Cos(ang),
				center[1] + y,
				center[2] + r*math.Sin(ang),
			}
		}
		rings[k] = ring
	}
	for k := 0; k < len(profile)-1; k++ {
		r0, r1 := profile[k][0], profile[k+1][0]
		if r0 < 1e-5 && r1 < 1e-5 {
			continue
		}
		for s := range segs {
			s2 := (s + 1) % segs
			p00 := rings[k][s]
			p10 := rings[k][s2]
			p11 := rings[k+1][s2]
			p01 := rings[k+1][s]
			if r0 < 1e-5 {
				b.AddTri(p00, p11, p01, 1.0)
			} else if r1 < 1e-5 {
				b.AddTri(p00, p10, p01, 1.0)
			} else {
				b.AddQuad(p00, p10, p11, p01, 1.0)
			}
		}
	}
}

func (b *stadMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	if len(b.Pos) == 0 {
		return
	}
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		p := b.Pos[i]
		b.Pos[i] = math3d.Vec3{
			X: float32(float64(p.X) * sx),
			Y: float32(float64(p.Y)*sy + dy),
			Z: float32(float64(p.Z) * sz),
		}
		n := b.Nrm[i]
		nn := stadVecNorm([3]float64{
			float64(n.X) * invX,
			float64(n.Y) * invY,
			float64(n.Z) * invZ,
		})
		b.Nrm[i] = stadToVec3(nn)
	}
}

func (b *stadMeshBuilder) InternalAppendFrom(src *stadMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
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
		pr := stadVecAdd(offset, stadRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := stadVecNorm(stadRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, stadToVec3(pr))
		b.Nrm = append(b.Nrm, stadToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func stadAppendSet(dst, src *stadBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func stadSetBoundsY(bs *stadBuilderSet) (float64, float64) {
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

// BuildStadium generates a deterministic procedural sports stadium, field, or arena
// prop/diorama aligned flush to y = 0 with clean UVs, outward unit normals,
// tangents, and distinct PBR materials.
func BuildStadium(spec StadiumSpec) (*sceneclothedit1.Scene, StadiumStats, error) {
	norm, err := stadResolveSpec(spec)
	if err != nil {
		return nil, StadiumStats{}, err
	}

	rng := stadNewRNG(norm.seed)
	var bs stadBuilderSet

	switch norm.preset {
	case StadiumTypeSoccerGoal:
		stadBuildSoccerGoal(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, true, rng)
	case StadiumTypeBasketballHoop:
		stadBuildBasketballHoop(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case StadiumTypeBleachers:
		stadBuildBleachers(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.tiers, true, rng)
	case StadiumTypeScoreboard:
		stadBuildScoreboard(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case StadiumTypeFloodlightTower:
		stadBuildFloodlightTower(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case StadiumTypeDugout:
		stadBuildDugout(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case StadiumTypeTrophyPodium:
		stadBuildTrophyPodium(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case StadiumTypeMiniStadium:
		stadBuildMiniStadium(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.tiers, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := stadSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}

	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.pal
	em := pal.emissiveScale

	type stadSlot struct {
		name      string
		builder   *stadMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []stadSlot{
		{
			name:      "turf_grass",
			builder:   &bs.turfDark,
			color:     math3d.Vec4{X: pal.turfDarkRGB[0], Y: pal.turfDarkRGB[1], Z: pal.turfDarkRGB[2], W: 1.0},
			roughness: 0.86,
			metallic:  0.00,
		},
		{
			name:      "turf_light",
			builder:   &bs.turfLight,
			color:     math3d.Vec4{X: pal.turfLightRGB[0], Y: pal.turfLightRGB[1], Z: pal.turfLightRGB[2], W: 1.0},
			roughness: 0.84,
			metallic:  0.00,
		},
		{
			name:      "chalk_white",
			builder:   &bs.chalk,
			color:     math3d.Vec4{X: 0.96, Y: 0.97, Z: 0.95, W: 1.0},
			roughness: 0.90,
			metallic:  0.00,
		},
		{
			name:      "painted_steel",
			builder:   &bs.paintSteel,
			color:     math3d.Vec4{X: 0.93, Y: 0.94, Z: 0.96, W: 1.0},
			roughness: 0.28,
			metallic:  0.35,
		},
		{
			name:      "galvanized_truss",
			builder:   &bs.galvTruss,
			color:     math3d.Vec4{X: 0.64, Y: 0.67, Z: 0.70, W: 1.0},
			roughness: 0.38,
			metallic:  0.86,
		},
		{
			name:      "stadium_concrete",
			builder:   &bs.concrete,
			color:     math3d.Vec4{X: 0.62, Y: 0.61, Z: 0.59, W: 1.0},
			roughness: 0.88,
			metallic:  0.02,
		},
		{
			name:      "seat_primary",
			builder:   &bs.seatPri,
			color:     math3d.Vec4{X: pal.seatPriRGB[0], Y: pal.seatPriRGB[1], Z: pal.seatPriRGB[2], W: 1.0},
			roughness: 0.34,
			metallic:  0.06,
		},
		{
			name:      "seat_secondary",
			builder:   &bs.seatSec,
			color:     math3d.Vec4{X: pal.seatSecRGB[0], Y: pal.seatSecRGB[1], Z: pal.seatSecRGB[2], W: 1.0},
			roughness: 0.32,
			metallic:  0.08,
		},
		{
			name:      "clear_glass",
			builder:   &bs.glass,
			color:     math3d.Vec4{X: 0.80, Y: 0.91, Z: 0.97, W: 0.32},
			roughness: 0.06,
			metallic:  0.05,
		},
		{
			name:      "led_scoreboard",
			builder:   &bs.ledBoard,
			color:     math3d.Vec4{X: pal.ledRGB[0], Y: pal.ledRGB[1], Z: pal.ledRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: pal.ledRGB[0] * em,
				Y: pal.ledRGB[1] * em,
				Z: pal.ledRGB[2] * em,
			},
		},
		{
			name:      "floodlight_emitter",
			builder:   &bs.floodLight,
			color:     math3d.Vec4{X: pal.floodRGB[0], Y: pal.floodRGB[1], Z: pal.floodRGB[2], W: 1.0},
			roughness: 0.08,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.floodRGB[0] * em * 1.35,
				Y: pal.floodRGB[1] * em * 1.35,
				Z: pal.floodRGB[2] * em * 1.35,
			},
		},
		{
			name:      "net_mesh",
			builder:   &bs.netMesh,
			color:     math3d.Vec4{X: 0.94, Y: 0.95, Z: 0.96, W: 1.0},
			roughness: 0.72,
			metallic:  0.00,
		},
		{
			name:      "gold_trophy",
			builder:   &bs.gold,
			color:     math3d.Vec4{X: 0.96, Y: 0.78, Z: 0.24, W: 1.0},
			roughness: 0.16,
			metallic:  0.96,
		},
		{
			name:      "silver_accent",
			builder:   &bs.silver,
			color:     math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.90, W: 1.0},
			roughness: 0.20,
			metallic:  0.94,
		},
		{
			name:      "bronze_accent",
			builder:   &bs.bronze,
			color:     math3d.Vec4{X: 0.76, Y: 0.48, Z: 0.24, W: 1.0},
			roughness: 0.26,
			metallic:  0.90,
		},
		{
			name:      "dark_housing",
			builder:   &bs.darkRubber,
			color:     math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.14, W: 1.0},
			roughness: 0.56,
			metallic:  0.16,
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
			return nil, StadiumStats{}, fmt.Errorf("scene: stadium %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, StadiumStats{}, fmt.Errorf("scene: stadium %q produced no geometry", norm.preset)
	}

	nodeName := "stadium_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, StadiumStats{}, err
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

	stats := StadiumStats{
		Type:        norm.preset,
		Palette:     norm.palette,
		Tiers:       norm.tiers,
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
// 1. soccer-goal: regulation white steel goal frame, angled back stanchions,
//    ground frame, gridded mesh net panels, and optional turf apron.
// -----------------------------------------------------------------------------

func stadBuildSoccerGoal(bs *stadBuilderSet, w, d, h float64, withApron bool, rng *stadRNG) {
	hw := w * 0.5
	postR := 0.06
	topBackZ := -d * 0.38
	botBackZ := -d
	frontZ := 0.0
	baseY := 0.0

	if withApron {
		baseY = 0.04
		// Striped turf apron under the goal with crisp chalk goal line.
		apronW := w + 1.4
		apronD := d + 1.4
		stripes := 4
		stripeW := apronW / float64(stripes)
		for i := range stripes {
			x0 := -apronW*0.5 + float64(i)*stripeW
			x1 := x0 + stripeW
			if i%2 == 0 {
				bs.turfDark.AddBox(x0, 0, -d-0.55, x1, baseY, 0.85)
			} else {
				bs.turfLight.AddBox(x0, 0, -d-0.55, x1, baseY, 0.85)
			}
		}
		// Chalk white goal line.
		bs.chalk.AddBox(-apronW*0.5+0.04, baseY, frontZ-0.06, apronW*0.5-0.04, baseY+0.008, frontZ+0.06)
		// Net anchor ground sleeves.
		bs.darkRubber.AddBox(-hw-0.12, baseY, frontZ-0.12, -hw+0.12, baseY+0.03, frontZ+0.12)
		bs.darkRubber.AddBox(hw-0.12, baseY, frontZ-0.12, hw+0.12, baseY+0.03, frontZ+0.12)
		_ = apronD
	}

	topY := baseY + h

	// Front goalposts and top crossbar (painted white steel).
	bs.paintSteel.AddCylinderBetween([3]float64{-hw, baseY, frontZ}, [3]float64{-hw, topY, frontZ}, postR, postR, 12)
	bs.paintSteel.AddCylinderBetween([3]float64{hw, baseY, frontZ}, [3]float64{hw, topY, frontZ}, postR, postR, 12)
	bs.paintSteel.AddCylinderBetween([3]float64{-hw - postR*0.6, topY, frontZ}, [3]float64{hw + postR*0.6, topY, frontZ}, postR, postR, 12)
	bs.paintSteel.AddSphere([3]float64{-hw, topY, frontZ}, postR*1.05, postR*1.05, postR*1.05, 8, 6)
	bs.paintSteel.AddSphere([3]float64{hw, topY, frontZ}, postR*1.05, postR*1.05, postR*1.05, 8, 6)

	// Angled back stanchions and rear ground frame (galvanized steel).
	stR := 0.034
	for _, side := range []float64{-1, 1} {
		sx := side * hw
		// Upper horizontal depth bar.
		bs.galvTruss.AddCylinderBetween([3]float64{sx, topY, frontZ}, [3]float64{sx, topY, topBackZ}, stR, stR, 8)
		// Angled rear stanchion down to ground frame.
		bs.galvTruss.AddCylinderBetween([3]float64{sx, topY, topBackZ}, [3]float64{sx, baseY + stR, botBackZ}, stR, stR, 8)
		// Diagonal mid-brace.
		bs.galvTruss.AddCylinderBetween([3]float64{sx, baseY + h*0.42, frontZ}, [3]float64{sx, baseY + h*0.52, (topBackZ + botBackZ) * 0.5}, stR*0.75, stR*0.75, 6)
		// Side ground rail.
		bs.galvTruss.AddCylinderBetween([3]float64{sx, baseY + stR, frontZ}, [3]float64{sx, baseY + stR, botBackZ}, stR, stR, 8)
	}
	// Rear bottom ground bar and upper rear net support bar.
	bs.galvTruss.AddCylinderBetween([3]float64{-hw, baseY + stR, botBackZ}, [3]float64{hw, baseY + stR, botBackZ}, stR, stR, 8)
	bs.galvTruss.AddCylinderBetween([3]float64{-hw, topY, topBackZ}, [3]float64{hw, topY, topBackZ}, stR*0.85, stR*0.85, 8)

	// Gridded braided net panels (back, top, left, right) with subtle seed-driven sag.
	cordR := 0.008
	sagAmp := 0.04 + rng.Unit()*0.04
	cols := 14
	rows := 7
	depthRows := 4

	// Top net panel.
	for i := 0; i <= cols; i++ {
		t := float64(i) / float64(cols)
		x := -hw + t*w
		sag := math.Sin(t*math.Pi) * sagAmp * 0.65
		p0 := [3]float64{x, topY, frontZ}
		pMid := [3]float64{x, topY - sag, (frontZ + topBackZ) * 0.5}
		p1 := [3]float64{x, topY, topBackZ}
		bs.netMesh.AddTubePath([][3]float64{p0, pMid, p1}, cordR, 5)
	}
	for j := 1; j < depthRows; j++ {
		v := float64(j) / float64(depthRows)
		z := frontZ + v*(topBackZ-frontZ)
		bs.netMesh.AddCylinderBetween([3]float64{-hw, topY - sagAmp*0.35*math.Sin(v*math.Pi), z}, [3]float64{hw, topY - sagAmp*0.35*math.Sin(v*math.Pi), z}, cordR, cordR, 5)
	}

	// Sloped back net panel.
	for i := 0; i <= cols; i++ {
		t := float64(i) / float64(cols)
		x := -hw + t*w
		bow := math.Sin(t*math.Pi) * sagAmp
		p0 := [3]float64{x, topY, topBackZ}
		pMid := [3]float64{x, baseY + h*0.5, (topBackZ+botBackZ)*0.5 - bow}
		p1 := [3]float64{x, baseY + stR, botBackZ}
		bs.netMesh.AddTubePath([][3]float64{p0, pMid, p1}, cordR, 5)
	}
	for r := 1; r < rows; r++ {
		u := float64(r) / float64(rows)
		y := baseY + stR + u*(topY-(baseY+stR))
		z := botBackZ + u*(topBackZ-botBackZ) - math.Sin(u*math.Pi)*sagAmp*0.5
		bs.netMesh.AddCylinderBetween([3]float64{-hw, y, z}, [3]float64{hw, y, z}, cordR, cordR, 5)
	}

	// Left and right triangular/trapezoidal side net panels.
	for _, side := range []float64{-1, 1} {
		sx := side * hw
		for r := 1; r < rows; r++ {
			u := float64(r) / float64(rows)
			y := baseY + stR + u*(topY-(baseY+stR))
			zBack := botBackZ + u*(topBackZ-botBackZ)
			bs.netMesh.AddCylinderBetween([3]float64{sx, y, frontZ}, [3]float64{sx, y, zBack}, cordR, cordR, 5)
		}
		for j := 1; j <= depthRows; j++ {
			v := float64(j) / float64(depthRows+1)
			zBot := frontZ + v*(botBackZ-frontZ)
			zTop := frontZ + v*(topBackZ-frontZ)
			bs.netMesh.AddCylinderBetween([3]float64{sx, baseY + stR, zBot}, [3]float64{sx, topY, zTop}, cordR, cordR, 5)
		}
	}
}

// -----------------------------------------------------------------------------
// 2. basketball-hoop: heavy padded stanchion post, cantilevered arm, clear glass
//    backboard with painted target box, orange steel rim, and white net cone.
// -----------------------------------------------------------------------------

func stadBuildBasketballHoop(bs *stadBuilderSet, w, d, h float64, rng *stadRNG) {
	// Weighted concrete & rubber base positioned at the rear (-Z).
	baseZ := -d * 0.42
	baseW := w * 0.56
	baseD := d * 0.52
	baseH := 0.42

	bs.concrete.AddBox(-baseW*0.5, 0, baseZ-baseD*0.5, baseW*0.5, baseH*0.35, baseZ+baseD*0.5)
	bs.darkRubber.AddBox(-baseW*0.46, baseH*0.35, baseZ-baseD*0.46, baseW*0.46, baseH, baseZ+baseD*0.46)
	// Front impact pad on the base in team primary color.
	bs.seatPri.AddBox(-baseW*0.48, baseH*0.18, baseZ+baseD*0.42, baseW*0.48, baseH+0.12, baseZ+baseD*0.56)

	// Heavy angled stanchion post with protective foam wrap.
	postBot := [3]float64{0, baseH, baseZ + 0.08}
	postTop := [3]float64{0, h * 0.78, baseZ + d*0.30}
	bs.galvTruss.AddCylinderBetween(postBot, postTop, 0.11, 0.10, 8)
	// Protective team-colored stanchion pad sleeve.
	padTop := [3]float64{0, h * 0.56, baseZ + d*0.21}
	bs.seatPri.AddCylinderBetween([3]float64{0, baseH + 0.02, baseZ + 0.09}, padTop, 0.155, 0.150, 8)
	// Secondary accent stripe band on stanchion pad.
	midPad0 := [3]float64{0, h * 0.34, baseZ + d*0.15}
	midPad1 := [3]float64{0, h * 0.41, baseZ + d*0.17}
	bs.seatSec.AddCylinderBetween(midPad0, midPad1, 0.162, 0.160, 8)

	// Cantilevered upper arm + diagonal support brace.
	boardZ := d * 0.32
	boardBotY := h - 1.07
	boardTopY := h
	boardMidY := 0.5 * (boardBotY + boardTopY)

	bs.paintSteel.AddCylinderBetween(postTop, [3]float64{0, boardMidY, boardZ - 0.10}, 0.085, 0.075, 8)
	bs.galvTruss.AddCylinderBetween([3]float64{0, h * 0.62, baseZ + d*0.23}, [3]float64{0, boardBotY + 0.18, boardZ - 0.10}, 0.045, 0.045, 8)

	// Rear H-bracket behind backboard.
	hbW := w * 0.34
	bs.galvTruss.AddBox(-hbW, boardMidY-0.06, boardZ-0.14, hbW, boardMidY+0.06, boardZ-0.05)
	bs.galvTruss.AddBox(-hbW, boardBotY+0.12, boardZ-0.12, -hbW+0.08, boardTopY-0.12, boardZ-0.04)
	bs.galvTruss.AddBox(hbW-0.08, boardBotY+0.12, boardZ-0.12, hbW, boardTopY-0.12, boardZ-0.04)

	// Clear glass/acrylic backboard pane.
	hw := w * 0.5
	frameT := 0.045
	bs.glass.AddBox(-hw+frameT, boardBotY+frameT, boardZ-0.022, hw-frameT, boardTopY-frameT, boardZ+0.022)

	// Painted steel perimeter frame around the backboard.
	bs.paintSteel.AddBox(-hw, boardTopY-frameT, boardZ-0.032, hw, boardTopY, boardZ+0.032)
	bs.paintSteel.AddBox(-hw, boardBotY, boardZ-0.032, hw, boardBotY+frameT, boardZ+0.032)
	bs.paintSteel.AddBox(-hw, boardBotY, boardZ-0.032, -hw+frameT, boardTopY, boardZ+0.032)
	bs.paintSteel.AddBox(hw-frameT, boardBotY, boardZ-0.032, hw, boardTopY, boardZ+0.032)

	// Bottom safety padding along lower edge of backboard.
	bs.seatPri.AddBox(-hw-0.015, boardBotY-0.045, boardZ-0.048, hw+0.015, boardBotY+0.04, boardZ+0.048)

	// Crisp chalk-white painted shooter's target square on backboard front.
	sqW := 0.59 * 0.5
	sqBot := boardBotY + 0.16
	sqTop := sqBot + 0.45
	lineW := 0.035
	zMark := boardZ + 0.025
	bs.chalk.AddBox(-sqW, sqBot, zMark, sqW, sqBot+lineW, zMark+0.008)
	bs.chalk.AddBox(-sqW, sqTop-lineW, zMark, sqW, sqTop, zMark+0.008)
	bs.chalk.AddBox(-sqW, sqBot, zMark, -sqW+lineW, sqTop, zMark+0.008)
	bs.chalk.AddBox(sqW-lineW, sqBot, zMark, sqW, sqTop, zMark+0.008)

	// Breakaway steel rim (orange-red team accent) + mounting bracket.
	rimY := boardBotY + 0.17
	rimR := 0.23
	rimZ := boardZ + 0.15 + rimR
	bs.seatSec.AddBox(-0.08, rimY-0.08, boardZ+0.02, 0.08, rimY+0.02, boardZ+0.16)
	bs.seatSec.addRingHorizontal([3]float64{0, rimY, rimZ}, rimR, 0.016, 18, 6)

	// Tapered white nylon net cone hanging from the rim with diamond crisscross cords.
	netH := 0.44 + rng.Signed(0.02)
	loops := 12
	botR := rimR * 0.56
	midR := rimR * 0.72
	for i := range loops {
		a0 := 2.0 * math.Pi * float64(i) / float64(loops)
		aNext := 2.0 * math.Pi * float64(i+1) / float64(loops)
		aMidL := a0 + math.Pi/float64(loops)
		aMidR := a0 - math.Pi/float64(loops)

		pTop := [3]float64{rimR * math.Cos(a0), rimY - 0.015, rimZ + rimR*math.Sin(a0)}
		pMid1 := [3]float64{midR * math.Cos(aMidL), rimY - netH*0.52, rimZ + midR*math.Sin(aMidL)}
		pMid2 := [3]float64{midR * math.Cos(aMidR), rimY - netH*0.52, rimZ + midR*math.Sin(aMidR)}
		pBot := [3]float64{botR * math.Cos(a0), rimY - netH, rimZ + botR*math.Sin(a0)}
		pBotNext := [3]float64{botR * math.Cos(aNext), rimY - netH, rimZ + botR*math.Sin(aNext)}

		bs.netMesh.AddCylinderBetween(pTop, pMid1, 0.006, 0.006, 5)
		bs.netMesh.AddCylinderBetween(pTop, pMid2, 0.006, 0.006, 5)
		bs.netMesh.AddCylinderBetween(pMid1, pBot, 0.006, 0.006, 5)
		bs.netMesh.AddCylinderBetween(pMid1, pBotNext, 0.006, 0.006, 5)
	}
}

// -----------------------------------------------------------------------------
// 3. bleachers: tiered grandstand seating with concrete/steel risers, guardrails,
//    colored seat rows, aisle stairs, and cantilevered canopy roof.
// -----------------------------------------------------------------------------

func stadBuildBleachers(bs *stadBuilderSet, w, d, h float64, tiers int, withCanopy bool, rng *stadRNG) {
	if tiers < MinStadiumTiers {
		tiers = MinStadiumTiers
	}
	hw := w * 0.5
	hd := d * 0.5

	// Reserve upper height for canopy if present.
	standH := h * 0.62
	if !withCanopy {
		standH = h
	}
	baseDeckY := 0.36
	stepH := (standH - baseDeckY) / float64(tiers)
	stepD := d / float64(tiers)

	// Concrete foundation footings and front concourse lip.
	bs.concrete.AddBox(-hw, 0, -hd, hw, 0.14, hd)

	// Galvanized steel understructure columns and diagonal X-bracing.
	cols := max(3, int(math.Round(w/2.8))+1)
	for ic := range cols {
		cx := -hw + 0.25 + float64(ic)*(w-0.5)/float64(cols-1)
		// Rear tall column, mid column, front short column.
		bs.galvTruss.AddBox(cx-0.08, 0.14, -hd+0.12, cx+0.08, standH, -hd+0.28)
		bs.galvTruss.AddBox(cx-0.07, 0.14, 0-0.07, cx+0.07, baseDeckY+stepH*float64(tiers)*0.5, 0+0.07)
		bs.galvTruss.AddBox(cx-0.06, 0.14, hd-0.24, cx+0.06, baseDeckY, hd-0.12)
		// Sloped stringer beam under the risers.
		bs.galvTruss.AddCylinderBetween([3]float64{cx, baseDeckY, hd - 0.16}, [3]float64{cx, standH - 0.08, -hd + 0.20}, 0.065, 0.065, 6)
		// Cross-bracing between adjacent rear columns.
		if ic < cols-1 {
			nx := -hw + 0.25 + float64(ic+1)*(w-0.5)/float64(cols-1)
			bs.galvTruss.AddCylinderBetween([3]float64{cx, 0.20, -hd + 0.20}, [3]float64{nx, standH - 0.15, -hd + 0.20}, 0.032, 0.032, 6)
			bs.galvTruss.AddCylinderBetween([3]float64{nx, 0.20, -hd + 0.20}, [3]float64{cx, standH - 0.15, -hd + 0.20}, 0.032, 0.032, 6)
		}
	}

	// Central aisle width.
	aisleW := min(1.35, w*0.16)
	halfAisle := aisleW * 0.5
	seatPitch := 0.56
	accentRow := rng.Intn(tiers)

	// Stepped concrete/steel risers + individual stadium seats + aisle steps.
	for r := range tiers {
		// Row 0 is front (+Z), row tiers-1 is back (-Z).
		zFront := hd - float64(r)*stepD
		zBack := zFront - stepD
		yTop := baseDeckY + float64(r+1)*stepH
		yBot := max(0.14, yTop-stepH-0.14)

		// Concrete riser tread & vertical face.
		bs.concrete.AddBox(-hw, yBot, zBack, hw, yTop, zFront)
		// Crisp chalk safety step nosing in the center aisle.
		bs.chalk.AddBox(-halfAisle+0.04, yTop, zFront-0.08, halfAisle-0.04, yTop+0.014, zFront)
		// Intermediate half-step in the aisle for ergonomics.
		bs.concrete.AddBox(-halfAisle, yBot, zFront-stepD*0.52, halfAisle, yTop-stepH*0.48, zFront)

		// Stadium seats on both left and right wings of the aisle.
		useSecRow := (r == accentRow) || (tiers >= 6 && r == tiers-1)
		for _, wing := range [][2]float64{{-hw + 0.30, -halfAisle - 0.18}, {halfAisle + 0.18, hw - 0.30}} {
			span := wing[1] - wing[0]
			nSeats := max(1, int(math.Floor(span/seatPitch)))
			actualPitch := span / float64(nSeats)
			for s := range nSeats {
				sx := wing[0] + (float64(s)+0.5)*actualPitch
				seatW := actualPitch * 0.80
				seatZ := zBack + stepD*0.48
				// Seat pedestal bracket.
				bs.galvTruss.AddBox(sx-0.04, yTop, seatZ-0.04, sx+0.04, yTop+0.26, seatZ+0.04)

				target := &bs.seatPri
				if useSecRow || (s+r)%7 == 0 && rng.Unit() < 0.25 {
					target = &bs.seatSec
				}
				// Seat pan and contoured backrest.
				target.AddBox(sx-seatW*0.5, yTop+0.26, seatZ-0.16, sx+seatW*0.5, yTop+0.33, seatZ+0.20)
				target.AddOrientedBox([3]float64{sx, yTop + 0.54, seatZ - 0.17}, seatW, 0.42, 0.065, -0.14, 0, 0)
			}
		}
	}

	// Perimeter safety guardrails (left, right, rear top, and center aisle handrail).
	railH := 0.92
	// Rear top guardrail.
	bs.galvTruss.AddCylinderBetween([3]float64{-hw, standH + railH, -hd + 0.08}, [3]float64{hw, standH + railH, -hd + 0.08}, 0.028, 0.028, 6)
	bs.galvTruss.AddCylinderBetween([3]float64{-hw, standH + railH*0.5, -hd + 0.08}, [3]float64{hw, standH + railH*0.5, -hd + 0.08}, 0.020, 0.020, 6)
	for ic := range cols {
		cx := -hw + 0.25 + float64(ic)*(w-0.5)/float64(cols-1)
		bs.galvTruss.AddCylinderBetween([3]float64{cx, standH, -hd + 0.08}, [3]float64{cx, standH + railH, -hd + 0.08}, 0.024, 0.024, 6)
	}
	// Side sloped guardrails + center aisle handrail.
	for _, rx := range []float64{-hw + 0.06, hw - 0.06, 0.0} {
		rTop := railH
		if rx == 0.0 {
			rTop = 0.82
		}
		bs.galvTruss.AddCylinderBetween([3]float64{rx, baseDeckY + stepH + rTop, hd - 0.10}, [3]float64{rx, standH + rTop, -hd + 0.10}, 0.026, 0.026, 6)
		for k := range 4 {
			t := float64(k) / 3.0
			z := (hd - 0.10) + t*((-hd+0.10)-(hd-0.10))
			y := (baseDeckY + stepH) + t*(standH-(baseDeckY+stepH))
			bs.galvTruss.AddCylinderBetween([3]float64{rx, y, z}, [3]float64{rx, y + rTop, z}, 0.022, 0.022, 6)
		}
	}

	// Cantilevered stadium canopy roof.
	if withCanopy {
		roofBackY := h - 0.35
		roofFrontY := h
		for ic := range cols {
			cx := -hw + 0.25 + float64(ic)*(w-0.5)/float64(cols-1)
			// Vertical rear canopy support mast.
			bs.paintSteel.AddBox(cx-0.10, standH, -hd+0.08, cx+0.10, roofBackY, -hd+0.28)
			// Cantilevered roof truss arm projecting forward over the seats.
			bs.paintSteel.AddCylinderBetween([3]float64{cx, roofBackY - 0.08, -hd + 0.16}, [3]float64{cx, roofFrontY - 0.06, hd * 0.72}, 0.08, 0.055, 8)
			bs.galvTruss.AddCylinderBetween([3]float64{cx, roofBackY - 0.82, -hd + 0.22}, [3]float64{cx, (roofBackY+roofFrontY)*0.5 - 0.08, 0.0}, 0.042, 0.042, 6)
		}
		// Main pitched roof deck + fascia trim + translucent front skylight strip.
		deckD := d * 0.84
		deckCenterZ := -hd + deckD*0.5 + 0.05
		deckTilt := math.Atan2(roofFrontY-roofBackY, deckD)
		bs.paintSteel.AddOrientedBox([3]float64{0, (roofBackY + roofFrontY) * 0.5, deckCenterZ}, w+0.24, 0.10, deckD*0.72, -deckTilt, 0, 0)
		// Translucent front canopy extension.
		bs.glass.AddOrientedBox([3]float64{0, roofFrontY - 0.08, hd*0.56 - 0.20}, w+0.18, 0.05, deckD*0.26, -deckTilt, 0, 0)
		// Team-colored front fascia banner beam + under-canopy linear LED light strip.
		bs.seatPri.AddBox(-hw-0.12, roofFrontY-0.28, hd*0.70, hw+0.12, roofFrontY+0.04, hd*0.76)
		bs.floodLight.AddBox(-hw+0.40, roofFrontY-0.24, hd*0.52, hw-0.40, roofFrontY-0.18, hd*0.60)
	}
}

// -----------------------------------------------------------------------------
// 4. scoreboard: towering twin-pylon illuminated stadium jumbotron / LED
//    scoreboard with glowing score display panels, team header bars, and truss.
// -----------------------------------------------------------------------------

func stadBuildScoreboard(bs *stadBuilderSet, w, d, h float64, rng *stadRNG) {
	hw := w * 0.5
	pylonX := hw * 0.64
	pylonW := 0.52
	boardBotY := h * 0.42
	boardTopY := h * 0.92

	// Concrete foundation plinths under twin pylons.
	for _, side := range []float64{-1, 1} {
		px := side * pylonX
		bs.concrete.AddBox(px-0.65, 0, -0.75, px+0.65, 0.45, 0.75)
		// Four-corner lattice pylon legs.
		legOff := pylonW * 0.5
		for _, lx := range []float64{-legOff, legOff} {
			for _, lz := range []float64{-legOff, legOff} {
				bs.galvTruss.AddCylinderBetween([3]float64{px + lx, 0.45, lz}, [3]float64{px + lx, boardBotY + 0.35, lz}, 0.055, 0.050, 6)
			}
		}
		// Horizontal & diagonal truss bracing up each pylon.
		bays := 5
		bayH := (boardBotY - 0.45) / float64(bays)
		for b := range bays {
			y0 := 0.45 + float64(b)*bayH
			y1 := y0 + bayH
			bs.galvTruss.AddCylinderBetween([3]float64{px - legOff, y1, legOff}, [3]float64{px + legOff, y1, legOff}, 0.032, 0.032, 6)
			bs.galvTruss.AddCylinderBetween([3]float64{px - legOff, y1, -legOff}, [3]float64{px + legOff, y1, -legOff}, 0.032, 0.032, 6)
			bs.galvTruss.AddCylinderBetween([3]float64{px - legOff, y0, legOff}, [3]float64{px + legOff, y1, legOff}, 0.026, 0.026, 6)
			bs.galvTruss.AddCylinderBetween([3]float64{px + legOff, y0, -legOff}, [3]float64{px - legOff, y1, -legOff}, 0.026, 0.026, 6)
			bs.galvTruss.AddCylinderBetween([3]float64{px + legOff, y0, -legOff}, [3]float64{px + legOff, y1, legOff}, 0.026, 0.026, 6)
			bs.galvTruss.AddCylinderBetween([3]float64{px - legOff, y0, legOff}, [3]float64{px - legOff, y1, -legOff}, 0.026, 0.026, 6)
		}
	}

	// Cross-truss tie beam connecting the two pylons below the jumbotron.
	tieY := boardBotY * 0.62
	bs.galvTruss.AddBox(-pylonX, tieY-0.12, -0.18, pylonX, tieY+0.12, 0.18)
	bs.galvTruss.AddCylinderBetween([3]float64{-pylonX, tieY, 0}, [3]float64{0, boardBotY, 0}, 0.045, 0.045, 6)
	bs.galvTruss.AddCylinderBetween([3]float64{pylonX, tieY, 0}, [3]float64{0, boardBotY, 0}, 0.045, 0.045, 6)

	// Main jumbotron dark housing cabinet.
	cabD := min(d*0.72, 1.15)
	bs.darkRubber.AddBox(-hw, boardBotY, -cabD*0.5, hw, boardTopY, cabD*0.5)
	// Outer painted steel bezel frame & side team accent wings.
	frameT := 0.22
	bs.paintSteel.AddBox(-hw-0.10, boardTopY-frameT, -cabD*0.54, hw+0.10, boardTopY+0.08, cabD*0.56)
	bs.paintSteel.AddBox(-hw-0.10, boardBotY-0.08, -cabD*0.54, hw+0.10, boardBotY+frameT, cabD*0.56)
	bs.seatPri.AddBox(-hw-0.36, boardBotY+0.20, -cabD*0.36, -hw, boardTopY-0.20, cabD*0.42)
	bs.seatSec.AddBox(hw, boardBotY+0.20, -cabD*0.36, hw+0.36, boardTopY-0.20, cabD*0.42)

	// Top team header crown bar.
	bs.seatPri.AddBox(-hw*0.78, boardTopY+0.08, -cabD*0.32, hw*0.78, h, cabD*0.48)
	bs.ledBoard.AddBox(-hw*0.64, boardTopY+0.22, cabD*0.48, hw*0.64, h-0.14, cabD*0.54)

	// Glowing main LED display face (split into home score, center video/clock, away score).
	zFace := cabD * 0.50
	boardH := boardTopY - boardBotY
	// Center jumbotron video LED screen.
	bs.ledBoard.AddBox(-hw*0.36, boardBotY+boardH*0.24, zFace, hw*0.36, boardTopY-boardH*0.14, zFace+0.05)

	// Left (HOME) and Right (GUEST) glowing score digit bays.
	for idx, side := range []float64{-1, 1} {
		cx := side * hw * 0.66
		// Team header strip above score digits.
		if idx == 0 {
			bs.seatPri.AddBox(cx-hw*0.22, boardTopY-boardH*0.24, zFace, cx+hw*0.22, boardTopY-boardH*0.10, zFace+0.07)
		} else {
			bs.seatSec.AddBox(cx-hw*0.22, boardTopY-boardH*0.24, zFace, cx+hw*0.22, boardTopY-boardH*0.10, zFace+0.07)
		}
		// 7-segment style glowing score bars (seed-varied active segments).
		segMask := 3 + rng.Intn(5)
		bs.floodLight.AddBox(cx-hw*0.18, boardBotY+boardH*0.32, zFace+0.01, cx+hw*0.18, boardBotY+boardH*0.40, zFace+0.07)
		bs.floodLight.AddBox(cx-hw*0.18, boardBotY+boardH*0.56, zFace+0.01, cx+hw*0.18, boardBotY+boardH*0.64, zFace+0.07)
		bs.floodLight.AddBox(cx+hw*0.10, boardBotY+boardH*0.32, zFace+0.01, cx+hw*0.18, boardBotY+boardH*0.64, zFace+0.07)
		if segMask%2 == 0 {
			bs.floodLight.AddBox(cx-hw*0.18, boardBotY+boardH*0.32, zFace+0.01, cx-hw*0.10, boardBotY+boardH*0.64, zFace+0.07)
		}
		bs.ledBoard.AddBox(cx-hw*0.16, boardBotY+boardH*0.45, zFace+0.01, cx+hw*0.16, boardBotY+boardH*0.51, zFace+0.06)
	}

	// Lower glowing ticker/clock ribbon.
	bs.floodLight.AddBox(-hw*0.86, boardBotY+0.26, zFace, hw*0.86, boardBotY+boardH*0.16, zFace+0.055)

	// Rear maintenance catwalk platform & railing behind jumbotron.
	bs.galvTruss.AddBox(-hw*0.88, boardBotY+0.15, -cabD*0.5-0.55, hw*0.88, boardBotY+0.24, -cabD*0.5)
	bs.galvTruss.AddCylinderBetween([3]float64{-hw * 0.88, boardBotY + 1.05, -cabD*0.5 - 0.52}, [3]float64{hw * 0.88, boardBotY + 1.05, -cabD*0.5 - 0.52}, 0.025, 0.025, 6)
}

// -----------------------------------------------------------------------------
// 5. floodlight-tower: tall steel lattice stadium floodlight mast with angled
//    bank of glowing high-intensity LED/halogen lamp pods and transformer box.
// -----------------------------------------------------------------------------

func stadBuildFloodlightTower(bs *stadBuilderSet, w, d, h float64, rng *stadRNG) {
	baseHalf := min(w, d) * 0.36
	topHalf := baseHalf * 0.32
	mastTopY := h * 0.82

	// Concrete foundation plinth.
	bs.concrete.AddBox(-baseHalf*1.28, 0, -baseHalf*1.28, baseHalf*1.28, 0.55, baseHalf*1.28)

	// Base electrical transformer cabinet + conduit pipe.
	bs.darkRubber.AddBox(baseHalf*0.45, 0.55, -0.45, baseHalf*1.22, 1.75, 0.45)
	bs.seatSec.AddBox(baseHalf*1.20, 1.38, -0.24, baseHalf*1.25, 1.56, 0.24)
	bs.galvTruss.AddCylinderBetween([3]float64{baseHalf * 0.82, 1.75, 0}, [3]float64{baseHalf * 0.52, 2.50, 0}, 0.04, 0.04, 6)

	// Tapered 4-leg steel lattice mast with X-bracing bays.
	bays := 9
	bayH := (mastTopY - 0.55) / float64(bays)
	lerpHalf := func(t float64) float64 {
		return baseHalf + t*(topHalf-baseHalf)
	}

	corners := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	for _, c := range corners {
		p0 := [3]float64{c[0] * baseHalf, 0.55, c[1] * baseHalf}
		p1 := [3]float64{c[0] * topHalf, mastTopY, c[1] * topHalf}
		bs.galvTruss.AddCylinderBetween(p0, p1, 0.068, 0.046, 6)
	}

	for b := range bays {
		t0 := float64(b) / float64(bays)
		t1 := float64(b+1) / float64(bays)
		y0 := 0.55 + t0*(mastTopY-0.55)
		y1 := 0.55 + t1*(mastTopY-0.55)
		h0 := lerpHalf(t0)
		h1 := lerpHalf(t1)
		for f := range 4 {
			c0 := corners[f]
			c1 := corners[(f+1)%4]
			a0 := [3]float64{c0[0] * h0, y0, c0[1] * h0}
			b0 := [3]float64{c1[0] * h0, y0, c1[1] * h0}
			a1 := [3]float64{c0[0] * h1, y1, c0[1] * h1}
			b1 := [3]float64{c1[0] * h1, y1, c1[1] * h1}
			bs.galvTruss.AddCylinderBetween(a1, b1, 0.030, 0.030, 5)
			bs.galvTruss.AddCylinderBetween(a0, b1, 0.024, 0.024, 5)
			bs.galvTruss.AddCylinderBetween(b0, a1, 0.024, 0.024, 5)
		}
	}
	_ = bayH

	// Maintenance ladder climbing the rear face (-Z).
	ladX := 0.22
	bs.galvTruss.AddCylinderBetween([3]float64{-ladX, 0.55, -baseHalf - 0.14}, [3]float64{-ladX, mastTopY, -topHalf - 0.14}, 0.022, 0.022, 5)
	bs.galvTruss.AddCylinderBetween([3]float64{ladX, 0.55, -baseHalf - 0.14}, [3]float64{ladX, mastTopY, -topHalf - 0.14}, 0.022, 0.022, 5)
	rungs := 16
	for r := 1; r < rungs; r++ {
		t := float64(r) / float64(rungs)
		ry := 0.55 + t*(mastTopY-0.55)
		rz := -lerpHalf(t) - 0.14
		bs.galvTruss.AddCylinderBetween([3]float64{-ladX, ry, rz}, [3]float64{ladX, ry, rz}, 0.014, 0.014, 5)
	}

	// Top service platform with perimeter handrail.
	platHalf := topHalf * 1.95
	bs.galvTruss.AddBox(-platHalf, mastTopY-0.08, -platHalf, platHalf, mastTopY+0.06, platHalf)
	for f := range 4 {
		c0 := corners[f]
		c1 := corners[(f+1)%4]
		p0 := [3]float64{c0[0] * platHalf, mastTopY + 0.85, c0[1] * platHalf}
		p1 := [3]float64{c1[0] * platHalf, mastTopY + 0.85, c1[1] * platHalf}
		bs.galvTruss.AddCylinderBetween(p0, p1, 0.024, 0.024, 5)
		bs.galvTruss.AddCylinderBetween([3]float64{c0[0] * platHalf, mastTopY + 0.06, c0[1] * platHalf}, p0, 0.024, 0.024, 5)
	}

	// Angled floodlight headframe tilted downward toward +Z.
	headW := max(w*1.35, 3.0)
	headH := h - mastTopY
	headCenter := [3]float64{0, mastTopY + headH*0.52, 0.25}
	tiltX := 0.28 + rng.Signed(0.03) // angled down toward the field

	bs.paintSteel.AddOrientedBox(headCenter, headW, headH*0.92, 0.16, tiltX, 0, 0)
	bs.seatPri.AddOrientedBox(stadVecAdd(headCenter, stadRotEuler([3]float64{0, headH * 0.48, 0.06}, tiltX, 0, 0)), headW+0.12, 0.14, 0.22, tiltX, 0, 0)

	// 4x3 bank of individual glowing high-intensity LED/halogen lamp pods.
	lampCols, lampRows := 4, 3
	podW := (headW - 0.45) / float64(lampCols)
	podH := (headH*0.84 - 0.30) / float64(lampRows)
	for r := range lampRows {
		for c := range lampCols {
			lx := -headW*0.5 + 0.225 + (float64(c)+0.5)*podW
			ly := -headH*0.42 + 0.15 + (float64(r)+0.5)*podH
			// Dark reflector housing pod.
			pHousing := stadVecAdd(headCenter, stadRotEuler([3]float64{lx, ly, 0.16}, tiltX, 0, 0))
			bs.darkRubber.AddOrientedBox(pHousing, podW*0.82, podH*0.76, 0.24, tiltX, 0, 0)
			// Glowing emitter lens face.
			pLens := stadVecAdd(headCenter, stadRotEuler([3]float64{lx, ly, 0.28}, tiltX, 0, 0))
			bs.floodLight.AddOrientedBox(pLens, podW*0.70, podH*0.62, 0.05, tiltX, 0, 0)
		}
	}
}

// -----------------------------------------------------------------------------
// 6. dugout: covered team bench shelter with curved translucent roof canopy,
//    steel frame, bench seating, and water cooler props.
// -----------------------------------------------------------------------------

func stadBuildDugout(bs *stadBuilderSet, w, d, h float64, rng *stadRNG) {
	hw := w * 0.5
	hd := d * 0.5
	slabH := 0.10

	// Concrete dugout slab + narrow front turf strip.
	bs.concrete.AddBox(-hw, 0, -hd, hw, slabH, hd*0.82)
	bs.turfDark.AddBox(-hw, 0, hd*0.82, hw, slabH*0.85, hd)

	// Curved structural steel rib frames along the dugout width.
	ribs := 5
	arcSegs := 8
	roofZ0 := -hd + 0.12
	roofZ1 := hd * 0.76
	wallTopY := h * 0.62

	ribPts := func(rx float64) [][3]float64 {
		pts := make([][3]float64, 0, arcSegs+2)
		pts = append(pts, [3]float64{rx, slabH, roofZ0})
		for k := range arcSegs + 1 {
			t := float64(k) / float64(arcSegs)
			ang := math.Pi * 0.5 * t
			z := roofZ0 + (roofZ1-roofZ0)*(1.0-math.Cos(ang))
			y := wallTopY + (h-wallTopY)*math.Sin(ang)
			pts = append(pts, [3]float64{rx, y, z})
		}
		return pts
	}

	for i := range ribs {
		rx := -hw + 0.12 + float64(i)*(w-0.24)/float64(ribs-1)
		pts := ribPts(rx)
		bs.paintSteel.AddTubePath(pts, 0.036, 8)
		// Rear base anchor plate.
		bs.galvTruss.AddBox(rx-0.08, slabH, roofZ0-0.08, rx+0.08, slabH+0.05, roofZ0+0.08)
	}

	// Longitudinal purlins connecting all ribs.
	sample0 := ribPts(-hw + 0.12)
	sample1 := ribPts(hw - 0.12)
	for k := 1; k < len(sample0); k++ {
		bs.galvTruss.AddCylinderBetween(sample0[k], sample1[k], 0.024, 0.024, 6)
	}
	// Curved translucent polycarbonate roof: a sheet from the top of the rear wall over the ribs, with its edges.
	const roofT = 0.025
	outer := func(pts [][3]float64, k int) [3]float64 {
		along := stadVecSub(pts[min(k+1, len(pts)-1)], pts[max(k-1, 1)])
		return stadVecAdd(pts[k], stadVecScale(stadVecNorm([3]float64{0, along[2], -along[1]}), roofT))
	}
	last := len(sample0) - 1
	for k := 1; k < last; k++ {
		a, bPt, c, dPt := sample0[k], sample1[k], sample1[k+1], sample0[k+1]
		aOut, bOut, cOut, dOut := outer(sample0, k), outer(sample1, k), outer(sample1, k+1), outer(sample0, k+1)
		bs.glass.AddQuad(a, bPt, c, dPt, 1.0)
		bs.glass.AddQuad(dOut, cOut, bOut, aOut, 1.0)
		bs.glass.AddQuad(a, dPt, dOut, aOut, 1.0)
		bs.glass.AddQuad(c, bPt, bOut, cOut, 1.0)
	}
	bs.glass.AddQuad(sample1[1], sample0[1], outer(sample0, 1), outer(sample1, 1), 1.0)
	bs.glass.AddQuad(sample0[last], sample1[last], outer(sample1, last), outer(sample0, last), 1.0)

	// Lower team-colored kickboards along rear and side walls.
	kickH := slabH + 0.72
	bs.seatPri.AddBox(-hw+0.12, slabH, roofZ0-0.03, hw-0.12, kickH, roofZ0+0.03)
	bs.seatSec.AddBox(-hw+0.12, kickH-0.12, roofZ0+0.03, hw-0.12, kickH, roofZ0+0.06)
	// Side translucent windscreen panels.
	for _, side := range []float64{-1, 1} {
		sx := side * (hw - 0.12)
		bs.seatPri.AddBox(sx-0.03, slabH, roofZ0, sx+0.03, kickH, hd*0.58)
		bs.glass.AddBox(sx-0.02, kickH, roofZ0+0.04, sx+0.02, wallTopY+0.25, hd*0.52)
	}

	// Player team bench (occupies left 74% of dugout width, leaving room for cooler prop).
	benchX0 := -hw + 0.34
	benchX1 := hw - 1.18
	benchZ := -hd*0.26 + 0.08
	seatY := slabH + 0.46
	for _, bx := range []float64{benchX0 + 0.25, (benchX0 + benchX1) * 0.5, benchX1 - 0.25} {
		bs.galvTruss.AddBox(bx-0.04, slabH, benchZ-0.20, bx+0.04, seatY, benchZ-0.12)
		bs.galvTruss.AddBox(bx-0.04, slabH, benchZ+0.14, bx+0.04, seatY, benchZ+0.22)
		bs.galvTruss.AddBox(bx-0.035, seatY, benchZ-0.22, bx+0.035, seatY+0.44, benchZ-0.16)
	}
	// Seat slats & backrest slats.
	bs.seatPri.AddBox(benchX0, seatY, benchZ-0.22, benchX1, seatY+0.065, benchZ+0.24)
	bs.seatPri.AddBox(benchX0, seatY+0.20, benchZ-0.24, benchX1, seatY+0.46, benchZ-0.17)
	bs.seatSec.AddBox(benchX0+0.08, seatY+0.36, benchZ-0.17, benchX1-0.08, seatY+0.44, benchZ-0.14)

	// Insulated team water cooler jug on equipment stand (right end of dugout).
	coolX := hw - 0.62 + rng.Signed(0.06)
	coolZ := -hd * 0.12
	standH := slabH + 0.44
	bs.galvTruss.AddBox(coolX-0.28, slabH, coolZ-0.28, coolX+0.28, standH, coolZ+0.28)
	bs.seatSec.AddCylinderBetween([3]float64{coolX, standH, coolZ}, [3]float64{coolX, standH + 0.54, coolZ}, 0.21, 0.22, 14)
	bs.paintSteel.AddCylinderBetween([3]float64{coolX, standH + 0.54, coolZ}, [3]float64{coolX, standH + 0.61, coolZ}, 0.23, 0.21, 14)
	bs.darkRubber.AddCylinderBetween([3]float64{coolX, standH + 0.10, coolZ + 0.18}, [3]float64{coolX, standH + 0.10, coolZ + 0.28}, 0.025, 0.020, 6)
	// Paper cup stack next to cooler.
	bs.chalk.AddCylinderBetween([3]float64{coolX + 0.24, standH, coolZ + 0.16}, [3]float64{coolX + 0.24, standH + 0.18, coolZ + 0.16}, 0.04, 0.048, 8)
	// Practice soccer ball resting on slab.
	ballX := benchX0 + 0.35 + rng.Signed(0.12)
	bs.chalk.AddSphere([3]float64{ballX, slabH + 0.12, hd * 0.52}, 0.12, 0.12, 0.12, 10, 6)
}

// -----------------------------------------------------------------------------
// 7. trophy-podium: tiered 1st/2nd/3rd championship winners podium with colored
//    front placards, gold/silver/bronze accents, and central championship cup.
// -----------------------------------------------------------------------------

func stadBuildTrophyPodium(bs *stadBuilderSet, w, d, h float64, rng *stadRNG) {
	hw := w * 0.5
	hd := d * 0.5
	carpetH := 0.08

	// Ceremonial base carpet platform.
	bs.concrete.AddBox(-hw*1.08, 0, -hd*1.12, hw*1.08, carpetH*0.5, hd*1.12)
	bs.seatPri.AddBox(-hw*1.02, carpetH*0.5, -hd*1.04, hw*1.02, carpetH, hd*1.04)

	colW := w / 3.0
	h1 := h * 0.46 // 1st place center
	h2 := h * 0.33 // 2nd place left
	h3 := h * 0.23 // 3rd place right

	type podiumTier struct {
		x0, x1 float64
		topY   float64
		metal  *stadMeshBuilder
		rank   int
	}
	tiers := []podiumTier{
		{x0: -colW * 0.5, x1: colW * 0.5, topY: carpetH + h1, metal: &bs.gold, rank: 1},
		{x0: -colW * 1.5, x1: -colW * 0.5, topY: carpetH + h2, metal: &bs.silver, rank: 2},
		{x0: colW * 0.5, x1: colW * 1.5, topY: carpetH + h3, metal: &bs.bronze, rank: 3},
	}

	for _, pt := range tiers {
		// Main white painted podium block.
		bs.paintSteel.AddBox(pt.x0+0.02, carpetH, -hd*0.78, pt.x1-0.02, pt.topY-0.06, hd*0.78)
		// Metallic top cap lip (gold / silver / bronze).
		pt.metal.AddBox(pt.x0, pt.topY-0.06, -hd*0.82, pt.x1, pt.topY, hd*0.82)
		// Colored front placard panel.
		cx := 0.5 * (pt.x0 + pt.x1)
		placW := colW * 0.72
		placBot := carpetH + 0.10
		placTop := pt.topY - 0.14
		if pt.rank == 1 {
			bs.seatSec.AddBox(cx-placW*0.5, placBot, hd*0.78, cx+placW*0.5, placTop, hd*0.83)
		} else {
			bs.seatPri.AddBox(cx-placW*0.5, placBot, hd*0.78, cx+placW*0.5, placTop, hd*0.83)
		}
		// Metallic rank bars ("I", "II", "III") on the front placard.
		barH := (placTop - placBot) * 0.56
		barY0 := 0.5*(placBot+placTop) - barH*0.5
		barY1 := barY0 + barH
		barGap := 0.12
		startX := cx - float64(pt.rank-1)*barGap*0.5
		for k := range pt.rank {
			bx := startX + float64(k)*barGap
			pt.metal.AddBox(bx-0.032, barY0, hd*0.83, bx+0.032, barY1, hd*0.87)
		}
	}

	// Central Championship Cup Trophy atop the 1st-place block.
	cupBaseY := carpetH + h1
	cupH := h - cupBaseY
	// Dark stepped trophy plinth + gold engraved nameplate.
	plinthH := cupH * 0.22
	bs.darkRubber.AddBox(-0.24, cupBaseY, -0.24, 0.24, cupBaseY+plinthH*0.65, 0.24)
	bs.darkRubber.AddBox(-0.19, cupBaseY+plinthH*0.65, -0.19, 0.19, cupBaseY+plinthH, 0.19)
	bs.gold.AddBox(-0.13, cupBaseY+plinthH*0.20, 0.235, 0.13, cupBaseY+plinthH*0.52, 0.255)

	// Turned gold chalice profile (base collar, fluted stem, wide cup bowl, flared lip).
	bodyY := cupBaseY + plinthH
	bodyH := cupH - plinthH
	profile := [][2]float64{
		{0.00, 0.00},
		{0.16, 0.00},
		{0.15, bodyH * 0.08},
		{0.07, bodyH * 0.18},
		{0.055, bodyH * 0.34},
		{0.095, bodyH * 0.42},
		{0.19, bodyH * 0.56},
		{0.27, bodyH * 0.78},
		{0.31 + rng.Signed(0.015), bodyH * 0.94},
		{0.28, bodyH * 1.00},
		{0.23, bodyH * 0.95},
		{0.12, bodyH * 0.65},
		{0.00, bodyH * 0.60},
	}
	bs.gold.AddLathe([3]float64{0, bodyY, 0}, profile, 20)

	// Twin curved S-handles on the championship cup.
	for _, side := range []float64{-1, 1} {
		hPts := [][3]float64{
			{side * 0.27, bodyY + bodyH*0.88, 0},
			{side * 0.40, bodyY + bodyH*0.84, 0},
			{side * 0.42, bodyY + bodyH*0.66, 0},
			{side * 0.32, bodyY + bodyH*0.50, 0},
			{side * 0.17, bodyY + bodyH*0.48, 0},
		}
		bs.gold.AddTubePath(hPts, 0.024, 8)
	}

	// Two flanking ceremonial uplight bollards.
	for _, side := range []float64{-1, 1} {
		bx := side * (hw * 0.96)
		bs.darkRubber.AddCylinderBetween([3]float64{bx, carpetH, hd * 0.86}, [3]float64{bx, carpetH + 0.16, hd * 0.86}, 0.11, 0.09, 10)
		bs.floodLight.AddCylinderBetween([3]float64{bx, carpetH + 0.16, hd * 0.86}, [3]float64{bx, carpetH + 0.20, hd * 0.86}, 0.08, 0.08, 10)
	}
}

// -----------------------------------------------------------------------------
// 8. mini-stadium: complete miniature sports pitch diorama combining striped
//    green turf field with white boundary lines, twin goals, bleachers,
//    scoreboard, dugouts, and 4 corner floodlight towers.
// -----------------------------------------------------------------------------

func stadBuildMiniStadium(bs *stadBuilderSet, w, d, h float64, tiers int, rng *stadRNG) {
	hw := w * 0.5
	hd := d * 0.5
	plinthH := 0.26

	// Concrete stadium base plinth.
	bs.concrete.AddBox(-hw, 0, -hd, hw, plinthH, hd)

	// Striped green turf field centered in the front-center of the stadium.
	fieldW := w * 0.70
	fieldD := d * 0.58
	fieldCZ := d * 0.10
	fieldHW := fieldW * 0.5
	fieldHD := fieldD * 0.5

	stripes := 10
	stripeW := fieldW / float64(stripes)
	turfTop := plinthH + 0.04
	for i := range stripes {
		x0 := -fieldHW + float64(i)*stripeW
		x1 := x0 + stripeW
		if i%2 == 0 {
			bs.turfDark.AddBox(x0, plinthH, fieldCZ-fieldHD, x1, turfTop, fieldCZ+fieldHD)
		} else {
			bs.turfLight.AddBox(x0, plinthH, fieldCZ-fieldHD, x1, turfTop, fieldCZ+fieldHD)
		}
	}

	// Crisp chalk-white pitch markings.
	lw := 0.10
	ly0 := turfTop
	ly1 := turfTop + 0.015
	// Outer touchlines & goal lines.
	bs.chalk.AddBox(-fieldHW+0.30, ly0, fieldCZ-fieldHD+0.30, fieldHW-0.30, ly1, fieldCZ-fieldHD+0.30+lw)
	bs.chalk.AddBox(-fieldHW+0.30, ly0, fieldCZ+fieldHD-0.30-lw, fieldHW-0.30, ly1, fieldCZ+fieldHD-0.30)
	bs.chalk.AddBox(-fieldHW+0.30, ly0, fieldCZ-fieldHD+0.30, -fieldHW+0.30+lw, ly1, fieldCZ+fieldHD-0.30)
	bs.chalk.AddBox(fieldHW-0.30-lw, ly0, fieldCZ-fieldHD+0.30, fieldHW-0.30, ly1, fieldCZ+fieldHD-0.30)
	// Halfway line.
	bs.chalk.AddBox(-lw*0.5, ly0, fieldCZ-fieldHD+0.30, lw*0.5, ly1, fieldCZ+fieldHD-0.30)
	// Center circle & center spot.
	circleR := fieldD * 0.18
	circleSegs := 24
	for i := range circleSegs {
		a0 := 2.0 * math.Pi * float64(i) / float64(circleSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(circleSegs)
		p0 := [3]float64{circleR * math.Cos(a0), ly1, fieldCZ + circleR*math.Sin(a0)}
		p1 := [3]float64{circleR * math.Cos(a1), ly1, fieldCZ + circleR*math.Sin(a1)}
		bs.chalk.AddCylinderBetween(p0, p1, lw*0.45, lw*0.45, 5)
	}
	bs.chalk.AddCylinderBetween([3]float64{0, ly0, fieldCZ}, [3]float64{0, ly1 + 0.006, fieldCZ}, 0.18, 0.18, 10)

	// Penalty boxes on both ends (±X).
	penW := fieldW * 0.14
	penHD := fieldD * 0.28
	for _, side := range []float64{-1, 1} {
		gx := side * (fieldHW - 0.30)
		inX := gx - side*penW
		x0, x1 := min(gx, inX), max(gx, inX)
		bs.chalk.AddBox(x0, ly0, fieldCZ-penHD, x1, ly1, fieldCZ-penHD+lw)
		bs.chalk.AddBox(x0, ly0, fieldCZ+penHD-lw, x1, ly1, fieldCZ+penHD)
		bs.chalk.AddBox(inX-lw*0.5, ly0, fieldCZ-penHD, inX+lw*0.5, ly1, fieldCZ+penHD)
	}

	// 1. Twin soccer goals facing inward at ±X goal lines.
	var goalL, goalR stadBuilderSet
	stadBuildSoccerGoal(&goalL, 7.32, 2.40, 2.44, false, rng)
	stadBuildSoccerGoal(&goalR, 7.32, 2.40, 2.44, false, rng)
	goalScale := 0.42
	stadAppendSet(bs, &goalL, [3]float64{-fieldHW + 0.36, turfTop, fieldCZ}, 0, math.Pi*0.5, 0, goalScale)
	stadAppendSet(bs, &goalR, [3]float64{fieldHW - 0.36, turfTop, fieldCZ}, 0, -math.Pi*0.5, 0, goalScale)

	// 2. Main grandstand bleachers along the rear sideline (-Z).
	var stand stadBuilderSet
	stadBuildBleachers(&stand, 10.0, 5.4, 4.6, tiers, true, rng)
	stadAppendSet(bs, &stand, [3]float64{-1.4, plinthH, -hd + 2.35}, 0, 0, 0, 0.85)

	// 3. Illuminated scoreboard standing on the back-right flank.
	var sb stadBuilderSet
	stadBuildScoreboard(&sb, 8.8, 1.8, 9.2, rng)
	stadAppendSet(bs, &sb, [3]float64{hw - 3.6, plinthH, -hd + 2.10}, 0, -0.32, 0, 0.62)

	// 4. Twin player dugouts along the front touchline (+Z).
	var dugL, dugR stadBuilderSet
	stadBuildDugout(&dugL, 5.6, 2.2, 2.35, rng)
	stadBuildDugout(&dugR, 5.6, 2.2, 2.35, rng)
	stadAppendSet(bs, &dugL, [3]float64{-3.6, plinthH, hd - 1.15}, 0, math.Pi, 0, 0.56)
	stadAppendSet(bs, &dugR, [3]float64{3.6, plinthH, hd - 1.15}, 0, math.Pi, 0, 0.56)

	// 5. Four corner floodlight towers aimed inward toward the center of the pitch.
	towerScale := (h / 15.5) * 0.96
	towerCoords := [][3]float64{
		{-hw + 1.15, -hd + 1.15, math.Atan2(hw-1.15, hd-1.15+fieldCZ)},
		{hw - 1.15, -hd + 1.15, math.Atan2(-(hw - 1.15), hd-1.15+fieldCZ)},
		{-hw + 1.15, hd - 1.15, math.Atan2(hw-1.15, -(hd - 1.15 - fieldCZ))},
		{hw - 1.15, hd - 1.15, math.Atan2(-(hw - 1.15), -(hd - 1.15 - fieldCZ))},
	}
	for _, tc := range towerCoords {
		var tw stadBuilderSet
		stadBuildFloodlightTower(&tw, 2.4, 2.4, 15.5, rng)
		stadAppendSet(bs, &tw, [3]float64{tc[0], plinthH, tc[1]}, 0, tc[2], 0, towerScale)
	}
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with stadium floodlight lighting
// -----------------------------------------------------------------------------

// BuildStadiumSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// sports stadium GLB asset under bright stadium floodlight/daylight lighting
// with hero camera framing.
func BuildStadiumSceneDoc(glbRelPath string, stats StadiumStats) *sceneformat.SceneDoc {
	cx := 0.5 * (stats.Bounds.Min[0] + stats.Bounds.Max[0])
	cy := 0.5 * (stats.Bounds.Min[1] + stats.Bounds.Max[1])
	cz := 0.5 * (stats.Bounds.Min[2] + stats.Bounds.Max[2])

	spanX := max(0.8, stats.Bounds.Max[0]-stats.Bounds.Min[0])
	spanY := max(0.8, stats.Bounds.Max[1]-stats.Bounds.Min[1])
	spanZ := max(0.8, stats.Bounds.Max[2]-stats.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(3.5, radius*2.55)

	az := 0.52 // ~30 deg hero angle
	el := 0.30 // ~17 deg elevation
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.2, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := stadLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := stadResolvePalette(stats.Palette)
	if err != nil {
		_, pal, _ = stadResolvePalette(DefaultStadiumPalette)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(150.0, dist*12.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	floodInt := pal.floodInt
	expVal := float32(1.05)
	fogDensity := float32(0.004)
	fogMaxOp := float32(0.45)

	modelID := "stadium_" + strings.ReplaceAll(stats.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    stadRoundF32(camX),
			Y:    stadRoundF32(camY),
			PosZ: stadRoundF32(camZ),
			RotX: stadRoundF32(camPitch),
			RotY: stadRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "stadium_sun_key",
			Name: "Stadium Key Light",
			X:    stadRoundF32(cx - dist*0.65),
			Y:    stadRoundF32(cy + dist*1.30),
			PosZ: stadRoundF32(cz + dist*0.65),
			RotX: -0.78,
			RotY: -0.58,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "stadium_flood_left",
			Name: "Stadium Floodlight Left",
			X:    stadRoundF32(cx - spanX*0.75),
			Y:    stadRoundF32(max(4.0, spanY*1.45)),
			PosZ: stadRoundF32(cz + spanZ*0.75),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.floodHex,
				Intensity: &floodInt,
				Range:     stadRoundF32(max(18.0, radius*4.5)),
			},
		},
		{
			ID:   "stadium_flood_right",
			Name: "Stadium Floodlight Right",
			X:    stadRoundF32(cx + spanX*0.75),
			Y:    stadRoundF32(max(4.0, spanY*1.45)),
			PosZ: stadRoundF32(cz - spanZ*0.65),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.floodHex,
				Intensity: &floodInt,
				Range:     stadRoundF32(max(18.0, radius*4.5)),
			},
		},
		{
			ID:    modelID,
			Name:  "Stadium " + stats.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Sports Stadium - " + stats.Type,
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
				Density:       fogDensity,
				MaxOpacity:    &fogMaxOp,
				HeightEnabled: true,
				HeightBase:    0,
				HeightFalloff: 0.12,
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

// BuildStadiumSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated sports stadium asset.
func BuildStadiumSceneYAML(glbRelPath string, stats StadiumStats) ([]byte, error) {
	doc := BuildStadiumSceneDoc(glbRelPath, stats)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate stadium scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode stadium scene: %w", err)
	}
	return raw, nil
}

func stadLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(stadClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func stadRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
