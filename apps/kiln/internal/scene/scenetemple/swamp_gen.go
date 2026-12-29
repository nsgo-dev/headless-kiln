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

// Supported procedural bayou and swamp preset types for BuildSwamp.
const (
	SwampTypeCypressTree  = "cypress-tree"
	SwampTypeStiltShack   = "stilt-shack"
	SwampTypeBoardwalk    = "boardwalk"
	SwampTypeGlowMushroom = "glow-mushroom"
	SwampTypeMossyLog     = "mossy-log"
	SwampTypeSwampSkiff   = "swamp-skiff"
	SwampTypeBogRuin      = "bog-ruin"
	SwampTypeBayouDiorama = "bayou-diorama"
)

// Supported atmosphere moods for procedural bayou and swamp assets.
const (
	SwampMoodMurky  = "murky"
	SwampMoodBiolum = "biolum"
	SwampMoodMisty  = "misty"
	SwampMoodToxic  = "toxic"
)

// Defaults for procedural bayou and swamp generation.
const (
	DefaultSwampType = SwampTypeCypressTree
	DefaultSwampMood = SwampMoodMurky
	DefaultSwampMoss = 0.7
	DefaultSwampSeed = int64(1)
)

// SwampTypes returns all 8 supported bayou and swamp presets in canonical order.
func SwampTypes() []string {
	return []string{
		SwampTypeCypressTree,
		SwampTypeStiltShack,
		SwampTypeBoardwalk,
		SwampTypeGlowMushroom,
		SwampTypeMossyLog,
		SwampTypeSwampSkiff,
		SwampTypeBogRuin,
		SwampTypeBayouDiorama,
	}
}

// SwampMoods returns all 4 supported atmosphere moods in canonical order.
func SwampMoods() []string {
	return []string{
		SwampMoodMurky,
		SwampMoodBiolum,
		SwampMoodMisty,
		SwampMoodToxic,
	}
}

// SwampSpec configures procedural bayou, cypress tree, stilt shack, and bog prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, UVs, unit normals,
// tangents, and distinct PBR materials.
type SwampSpec struct {
	Type         string  `json:"type,omitempty"`
	Mood         string  `json:"mood,omitempty"`
	Moss         float64 `json:"moss,omitempty"`
	MossExplicit bool    `json:"-"`
	Width        float64 `json:"width,omitempty"`
	Depth        float64 `json:"depth,omitempty"`
	Height       float64 `json:"height,omitempty"`
	Seed         int64   `json:"seed,omitempty"`
}

// SwampStats summarizes a generated procedural bayou or swamp asset.
type SwampStats struct {
	Type        string         `json:"type"`
	Mood        string         `json:"mood"`
	Moss        float64        `json:"moss"`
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

type swpDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func swpDefaultDims(preset string) (swpDefaults, bool) {
	switch preset {
	case SwampTypeCypressTree:
		return swpDefaults{Width: 4.60, Depth: 4.60, Height: 7.20}, true
	case SwampTypeStiltShack:
		return swpDefaults{Width: 5.00, Depth: 5.60, Height: 5.20}, true
	case SwampTypeBoardwalk:
		return swpDefaults{Width: 2.40, Depth: 5.20, Height: 1.80}, true
	case SwampTypeGlowMushroom:
		return swpDefaults{Width: 2.20, Depth: 2.20, Height: 2.40}, true
	case SwampTypeMossyLog:
		return swpDefaults{Width: 4.40, Depth: 2.00, Height: 1.60}, true
	case SwampTypeSwampSkiff:
		return swpDefaults{Width: 1.80, Depth: 4.40, Height: 1.35}, true
	case SwampTypeBogRuin:
		return swpDefaults{Width: 3.60, Depth: 3.00, Height: 4.20}, true
	case SwampTypeBayouDiorama:
		return swpDefaults{Width: 10.00, Depth: 10.00, Height: 7.20}, true
	default:
		return swpDefaults{}, false
	}
}

type swpMoodPalette struct {
	wetTimber   math3d.Vec4
	cypressBark math3d.Vec4
	hangingMoss math3d.Vec4
	bogWater    math3d.Vec4
	waterRough  float32
	biolumBase  math3d.Vec4
	biolumEmit  math3d.Vec3
	mossyStone  math3d.Vec4
	lanternBase math3d.Vec4
	lanternEmit math3d.Vec3
	bogMud      math3d.Vec4
	rustedMetal math3d.Vec4
	skyZenith   string
	skyHorizon  string
	skyGround   string
	ambientHex  string
	fogHex      string
	keyHex      string
	rimHex      string
	pointHex    string
	fogDensity  float64
}

func swpResolveMood(mood string) (string, swpMoodPalette, error) {
	m := strings.ToLower(strings.TrimSpace(mood))
	if m == "" {
		m = DefaultSwampMood
	}
	switch m {
	case SwampMoodMurky:
		return m, swpMoodPalette{
			wetTimber:   math3d.Vec4{X: 0.28, Y: 0.22, Z: 0.16, W: 1.0},
			cypressBark: math3d.Vec4{X: 0.33, Y: 0.29, Z: 0.25, W: 1.0},
			hangingMoss: math3d.Vec4{X: 0.27, Y: 0.36, Z: 0.21, W: 1.0},
			bogWater:    math3d.Vec4{X: 0.10, Y: 0.16, Z: 0.11, W: 0.92},
			waterRough:  0.14,
			biolumBase:  math3d.Vec4{X: 0.25, Y: 0.85, Z: 0.72, W: 1.0},
			biolumEmit:  math3d.Vec3{X: 0.55, Y: 2.20, Z: 1.85},
			mossyStone:  math3d.Vec4{X: 0.33, Y: 0.37, Z: 0.31, W: 1.0},
			lanternBase: math3d.Vec4{X: 1.00, Y: 0.78, Z: 0.34, W: 1.0},
			lanternEmit: math3d.Vec3{X: 3.40, Y: 2.10, Z: 0.65},
			bogMud:      math3d.Vec4{X: 0.17, Y: 0.14, Z: 0.10, W: 1.0},
			rustedMetal: math3d.Vec4{X: 0.24, Y: 0.20, Z: 0.17, W: 1.0},
			skyZenith:   "#101a16",
			skyHorizon:  "#28382c",
			skyGround:   "#121811",
			ambientHex:  "#485c48",
			fogHex:      "#29382b",
			keyHex:      "#c8d6a8",
			rimHex:      "#4c6e58",
			pointHex:    "#ffaa44",
			fogDensity:  0.036,
		}, nil
	case SwampMoodBiolum:
		return m, swpMoodPalette{
			wetTimber:   math3d.Vec4{X: 0.20, Y: 0.21, Z: 0.27, W: 1.0},
			cypressBark: math3d.Vec4{X: 0.23, Y: 0.22, Z: 0.28, W: 1.0},
			hangingMoss: math3d.Vec4{X: 0.16, Y: 0.37, Z: 0.35, W: 1.0},
			bogWater:    math3d.Vec4{X: 0.07, Y: 0.14, Z: 0.21, W: 0.90},
			waterRough:  0.10,
			biolumBase:  math3d.Vec4{X: 0.22, Y: 0.92, Z: 1.00, W: 1.0},
			biolumEmit:  math3d.Vec3{X: 0.40, Y: 3.60, Z: 4.20},
			mossyStone:  math3d.Vec4{X: 0.27, Y: 0.33, Z: 0.39, W: 1.0},
			lanternBase: math3d.Vec4{X: 0.68, Y: 0.95, Z: 0.92, W: 1.0},
			lanternEmit: math3d.Vec3{X: 1.60, Y: 3.10, Z: 2.90},
			bogMud:      math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.17, W: 1.0},
			rustedMetal: math3d.Vec4{X: 0.20, Y: 0.22, Z: 0.28, W: 1.0},
			skyZenith:   "#070e1c",
			skyHorizon:  "#142c3c",
			skyGround:   "#081018",
			ambientHex:  "#2f5c6e",
			fogHex:      "#152c3b",
			keyHex:      "#8ec8ff",
			rimHex:      "#2cd8c8",
			pointHex:    "#38f2ff",
			fogDensity:  0.032,
		}, nil
	case SwampMoodMisty:
		return m, swpMoodPalette{
			wetTimber:   math3d.Vec4{X: 0.42, Y: 0.38, Z: 0.33, W: 1.0},
			cypressBark: math3d.Vec4{X: 0.44, Y: 0.43, Z: 0.40, W: 1.0},
			hangingMoss: math3d.Vec4{X: 0.42, Y: 0.50, Z: 0.41, W: 1.0},
			bogWater:    math3d.Vec4{X: 0.20, Y: 0.27, Z: 0.26, W: 0.90},
			waterRough:  0.18,
			biolumBase:  math3d.Vec4{X: 0.62, Y: 0.92, Z: 0.78, W: 1.0},
			biolumEmit:  math3d.Vec3{X: 1.20, Y: 2.30, Z: 1.85},
			mossyStone:  math3d.Vec4{X: 0.47, Y: 0.50, Z: 0.46, W: 1.0},
			lanternBase: math3d.Vec4{X: 1.00, Y: 0.84, Z: 0.52, W: 1.0},
			lanternEmit: math3d.Vec3{X: 2.90, Y: 2.15, Z: 1.05},
			bogMud:      math3d.Vec4{X: 0.27, Y: 0.25, Z: 0.22, W: 1.0},
			rustedMetal: math3d.Vec4{X: 0.31, Y: 0.33, Z: 0.33, W: 1.0},
			skyZenith:   "#38484c",
			skyHorizon:  "#728684",
			skyGround:   "#2f3a37",
			ambientHex:  "#7c908c",
			fogHex:      "#768a87",
			keyHex:      "#dce8e4",
			rimHex:      "#8aa6a0",
			pointHex:    "#ffca78",
			fogDensity:  0.048,
		}, nil
	case SwampMoodToxic:
		return m, swpMoodPalette{
			wetTimber:   math3d.Vec4{X: 0.21, Y: 0.19, Z: 0.14, W: 1.0},
			cypressBark: math3d.Vec4{X: 0.23, Y: 0.22, Z: 0.16, W: 1.0},
			hangingMoss: math3d.Vec4{X: 0.41, Y: 0.50, Z: 0.15, W: 1.0},
			bogWater:    math3d.Vec4{X: 0.15, Y: 0.25, Z: 0.07, W: 0.94},
			waterRough:  0.12,
			biolumBase:  math3d.Vec4{X: 0.65, Y: 1.00, Z: 0.22, W: 1.0},
			biolumEmit:  math3d.Vec3{X: 2.10, Y: 4.10, Z: 0.45},
			mossyStone:  math3d.Vec4{X: 0.31, Y: 0.34, Z: 0.22, W: 1.0},
			lanternBase: math3d.Vec4{X: 0.80, Y: 0.98, Z: 0.30, W: 1.0},
			lanternEmit: math3d.Vec3{X: 2.30, Y: 3.30, Z: 0.55},
			bogMud:      math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.09, W: 1.0},
			rustedMetal: math3d.Vec4{X: 0.23, Y: 0.28, Z: 0.21, W: 1.0},
			skyZenith:   "#0e1608",
			skyHorizon:  "#2b3d16",
			skyGround:   "#11180a",
			ambientHex:  "#58742a",
			fogHex:      "#304418",
			keyHex:      "#c2df72",
			rimHex:      "#78b832",
			pointHex:    "#9dff2b",
			fogDensity:  0.042,
		}, nil
	default:
		return "", swpMoodPalette{}, fmt.Errorf("scene: unsupported swamp mood %q (want one of: %s)", mood, strings.Join(SwampMoods(), ", "))
	}
}

type swpResolvedSpec struct {
	preset  string
	mood    string
	palette swpMoodPalette
	moss    float64
	width   float64
	depth   float64
	height  float64
	defDims swpDefaults
	seed    int64
}

func swpResolveSpec(spec SwampSpec) (swpResolvedSpec, error) {
	preset := strings.ToLower(strings.TrimSpace(spec.Type))
	if preset == "" {
		preset = DefaultSwampType
	}
	defs, ok := swpDefaultDims(preset)
	if !ok {
		return swpResolvedSpec{}, fmt.Errorf("scene: unsupported swamp type %q (want one of: %s)", spec.Type, strings.Join(SwampTypes(), ", "))
	}

	mood, pal, err := swpResolveMood(spec.Mood)
	if err != nil {
		return swpResolvedSpec{}, err
	}

	moss := spec.Moss
	if !spec.MossExplicit && moss == 0 {
		moss = DefaultSwampMoss
	}
	if math.IsNaN(moss) || math.IsInf(moss, 0) || moss < 0 || moss > 1 {
		return swpResolvedSpec{}, fmt.Errorf("scene: swamp moss must be in [0, 1], got %v", spec.Moss)
	}

	w := spec.Width
	if w == 0 {
		w = defs.Width
	}
	if !swpIsPosFinite(w) {
		return swpResolvedSpec{}, fmt.Errorf("scene: swamp width must be positive, got %v", spec.Width)
	}
	d := spec.Depth
	if d == 0 {
		d = defs.Depth
	}
	if !swpIsPosFinite(d) {
		return swpResolvedSpec{}, fmt.Errorf("scene: swamp depth must be positive, got %v", spec.Depth)
	}
	h := spec.Height
	if h == 0 {
		h = defs.Height
	}
	if !swpIsPosFinite(h) {
		return swpResolvedSpec{}, fmt.Errorf("scene: swamp height must be positive, got %v", spec.Height)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultSwampSeed
	}

	return swpResolvedSpec{
		preset:  preset,
		mood:    mood,
		palette: pal,
		moss:    moss,
		width:   w,
		depth:   d,
		height:  h,
		defDims: defs,
		seed:    seed,
	}, nil
}

func swpIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// swpRNG is a deterministic xorshift64* PRNG for swamp generation.
type swpRNG struct {
	state uint64
}

func swpNewRNG(seed int64) *swpRNG {
	s := uint64(seed) ^ 0x5357414d50424159
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &swpRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *swpRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *swpRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *swpRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

func (r *swpRNG) Signed(amp float64) float64 {
	return (r.Unit()*2.0 - 1.0) * amp
}

// swpMeshBuilder accumulates geometry for a single PBR material slot.
type swpMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type swpBuilderSet struct {
	timber  swpMeshBuilder
	bark    swpMeshBuilder
	moss    swpMeshBuilder
	water   swpMeshBuilder
	biolum  swpMeshBuilder
	stone   swpMeshBuilder
	lantern swpMeshBuilder
	mud     swpMeshBuilder
	metal   swpMeshBuilder
}

func swpVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func swpVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func swpVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func swpVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func swpVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func swpVecNorm(a [3]float64) [3]float64 {
	l := swpVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func swpRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func swpClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func swpLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func swpToVec3(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func swpPerpBasis(dir [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := swpVecNorm(swpVecCross(up, dir))
	v := swpVecNorm(swpVecCross(dir, u))
	return u, v
}

func (b *swpMeshBuilder) AddTri(a, c, d [3]float64, uvA, uvC, uvD [2]float64) {
	cr := swpVecCross(swpVecSub(c, a), swpVecSub(d, a))
	if swpVecLen(cr) < 1e-12 {
		return
	}
	nv := swpToVec3(swpVecNorm(cr))
	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos, swpToVec3(a), swpToVec3(c), swpToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: float32(uvA[0]), Y: float32(uvA[1])},
		math3d.Vec2{X: float32(uvC[0]), Y: float32(uvC[1])},
		math3d.Vec2{X: float32(uvD[0]), Y: float32(uvD[1])},
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *swpMeshBuilder) AddQuad(a, c, d, e [3]float64, uScale, vScale float64) {
	uvA := [2]float64{0, 0}
	uvC := [2]float64{uScale, 0}
	uvD := [2]float64{uScale, vScale}
	uvE := [2]float64{0, vScale}
	b.AddTri(a, c, d, uvA, uvC, uvD)
	b.AddTri(a, d, e, uvA, uvD, uvE)
}

func (b *swpMeshBuilder) AddBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	corners := [8][3]float64{
		{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {-hx, hy, -hz},
		{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz},
	}
	for i := range corners {
		corners[i] = swpVecAdd(swpRotEuler(corners[i], rx, ry, rz), center)
	}
	// Front (+Z), Back (-Z), Right (+X), Left (-X), Top (+Y), Bottom (-Y)
	b.AddQuad(corners[4], corners[5], corners[6], corners[7], size[0], size[1])
	b.AddQuad(corners[1], corners[0], corners[3], corners[2], size[0], size[1])
	b.AddQuad(corners[5], corners[1], corners[2], corners[6], size[2], size[1])
	b.AddQuad(corners[0], corners[4], corners[7], corners[3], size[2], size[1])
	b.AddQuad(corners[7], corners[6], corners[2], corners[3], size[0], size[2])
	b.AddQuad(corners[0], corners[1], corners[5], corners[4], size[0], size[2])
}

func (b *swpMeshBuilder) AddCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := swpVecSub(p1, p0)
	length := swpVecLen(axis)
	if length < 1e-6 {
		return
	}
	dir := swpVecScale(axis, 1.0/length)
	u, v := swpPerpBasis(dir)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := swpVecAdd(swpVecScale(u, ca), swpVecScale(v, sa))
		ring0[i] = swpVecAdd(p0, swpVecScale(radial, r0))
		ring1[i] = swpVecAdd(p1, swpVecScale(radial, r1))
	}

	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		b.AddTri(ring0[i], ring0[ni], ring1[ni], [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length})
		b.AddTri(ring0[i], ring1[ni], ring1[i], [2]float64{u0, 0}, [2]float64{u1, length}, [2]float64{u0, length})
	}
	if cap0 && r0 > 1e-6 {
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(ni) / float64(segs)
			b.AddTri(p0, ring0[ni], ring0[i],
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
			)
		}
	}
	if cap1 && r1 > 1e-6 {
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(ni) / float64(segs)
			b.AddTri(p1, ring1[i], ring1[ni],
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
			)
		}
	}
}

// swpTubeRings returns the ring of segs points around each point of a tube and the length of the tube up to there.
func swpTubeRings(pts [][3]float64, radii []float64, segs int) ([][][3]float64, []float64) {
	rings := make([][][3]float64, len(pts))
	vCoords := make([]float64, len(pts))
	accLen := 0.0

	var prevU, prevV [3]float64
	for k := range pts {
		if k > 0 {
			accLen += swpVecLen(swpVecSub(pts[k], pts[k-1]))
		}
		vCoords[k] = accLen
		var tan [3]float64
		switch {
		case k == 0:
			tan = swpVecNorm(swpVecSub(pts[1], pts[0]))
		case k == len(pts)-1:
			tan = swpVecNorm(swpVecSub(pts[k], pts[k-1]))
		default:
			tan = swpVecNorm(swpVecSub(pts[k+1], pts[k-1]))
		}
		var u, v [3]float64
		if k == 0 {
			u, v = swpPerpBasis(tan)
		} else {
			// Parallel-transport frame to avoid twist kinks
			proj := prevU[0]*tan[0] + prevU[1]*tan[1] + prevU[2]*tan[2]
			u = swpVecSub(prevU, swpVecScale(tan, proj))
			if swpVecLen(u) < 1e-6 {
				u, v = swpPerpBasis(tan)
			} else {
				u = swpVecNorm(u)
				v = swpVecNorm(swpVecCross(tan, u))
			}
		}
		prevU, prevV = u, v
		_ = prevV

		ring := make([][3]float64, segs)
		r := radii[k]
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			radial := swpVecAdd(swpVecScale(u, math.Cos(ang)), swpVecScale(v, math.Sin(ang)))
			ring[i] = swpVecAdd(pts[k], swpVecScale(radial, r))
		}
		rings[k] = ring
	}
	return rings, vCoords
}

func (b *swpMeshBuilder) AddTube(pts [][3]float64, radii []float64, segs int, capStart, capEnd bool) {
	if len(pts) < 2 || len(pts) != len(radii) {
		return
	}
	if segs < 3 {
		segs = 3
	}
	rings, vCoords := swpTubeRings(pts, radii, segs)

	for k := 0; k < len(pts)-1; k++ {
		r0, r1 := rings[k], rings[k+1]
		v0, v1 := vCoords[k], vCoords[k+1]
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			b.AddTri(r0[i], r0[ni], r1[ni], [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1})
			b.AddTri(r0[i], r1[ni], r1[i], [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
		}
	}
	if capStart && radii[0] > 1e-6 {
		p0 := pts[0]
		r0 := rings[0]
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			b.AddTri(p0, r0[ni], r0[i], [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		}
	}
	if capEnd && radii[len(radii)-1] > 1e-6 {
		p1 := pts[len(pts)-1]
		r1 := rings[len(rings)-1]
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			b.AddTri(p1, r1[i], r1[ni], [2]float64{0.5, 0.5}, [2]float64{0, 1}, [2]float64{1, 1})
		}
	}
}

// addLathe revolves a 2D (radius, y) profile around the local Y axis, rotated by (rx, ry, rz) and translated to center.
func (b *swpMeshBuilder) AddLathe(center [3]float64, profile [][2]float64, segs int, rx, ry, rz float64) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := make([][][3]float64, len(profile))
	for k, pr := range profile {
		ring := make([][3]float64, segs)
		rad, y := pr[0], pr[1]
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			local := [3]float64{rad * math.Cos(ang), y, rad * math.Sin(ang)}
			ring[i] = swpVecAdd(swpRotEuler(local, rx, ry, rz), center)
		}
		rings[k] = ring
	}
	for k := 0; k < len(profile)-1; k++ {
		v0 := float64(k) / float64(len(profile)-1)
		v1 := float64(k+1) / float64(len(profile)-1)
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			p00, p10 := rings[k][i], rings[k][ni]
			p01, p11 := rings[k+1][i], rings[k+1][ni]
			// Outward winding when profile goes bottom-to-top (increasing Y)
			b.AddTri(p00, p01, p11, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1})
			b.AddTri(p00, p11, p10, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}
}

func (b *swpMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, segs, rings int) {
	if segs < 4 {
		segs = 4
	}
	if rings < 3 {
		rings = 3
	}
	prof := make([][2]float64, rings+1)
	for k := 0; k <= rings; k++ {
		phi := -math.Pi*0.5 + math.Pi*float64(k)/float64(rings)
		r := math.Cos(phi)
		if r < 1e-4 {
			r = 0
		}
		prof[k] = [2]float64{r, math.Sin(phi)}
	}
	// Build unit sphere then scale anisotropically
	ringPts := make([][][3]float64, len(prof))
	for k, pr := range prof {
		ring := make([][3]float64, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ring[i] = [3]float64{
				center[0] + pr[0]*rx*math.Cos(ang),
				center[1] + pr[1]*ry,
				center[2] + pr[0]*rz*math.Sin(ang),
			}
		}
		ringPts[k] = ring
	}
	for k := 0; k < len(prof)-1; k++ {
		v0 := float64(k) / float64(len(prof)-1)
		v1 := float64(k+1) / float64(len(prof)-1)
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			b.AddTri(ringPts[k][i], ringPts[k+1][i], ringPts[k+1][ni], [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1})
			b.AddTri(ringPts[k][i], ringPts[k+1][ni], ringPts[k][ni], [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}
}

func (b *swpMeshBuilder) addMossCurtain(top [3]float64, width, dropLen, yaw float64, rng *swpRNG) {
	if dropLen < 0.08 || width < 0.04 {
		return
	}
	steps := 4
	halfW := width * 0.5
	dirX := math.Cos(yaw)
	dirZ := math.Sin(yaw)
	perpX := -dirZ
	perpZ := dirX

	rows := make([][2][3]float64, steps+1)
	for s := 0; s <= steps; s++ {
		t := float64(s) / float64(steps)
		wAt := halfW * (1.0 - 0.72*t)
		sway := math.Sin(t*math.Pi*1.4+rng.Unit()*2.0) * 0.06 * dropLen
		y := top[1] - t*dropLen
		cx := top[0] + perpX*sway
		cz := top[2] + perpZ*sway
		rows[s][0] = [3]float64{cx - dirX*wAt, y, cz - dirZ*wAt}
		rows[s][1] = [3]float64{cx + dirX*wAt, y, cz + dirZ*wAt}
	}
	for s := 0; s < steps; s++ {
		a, c := rows[s][0], rows[s][1]
		d, e := rows[s+1][1], rows[s+1][0]
		// Double-sided thin hanging moss strip
		b.AddQuad(a, c, d, e, width, dropLen/float64(steps))
		b.AddQuad(c, a, e, d, width, dropLen/float64(steps))
	}
}

func (b *swpMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX := 1.0 / sx
	invY := 1.0 / sy
	invZ := 1.0 / sz
	for i := range b.Pos {
		b.Pos[i] = math3d.Vec3{
			X: float32(float64(b.Pos[i].X) * sx),
			Y: float32(float64(b.Pos[i].Y)*sy + dy),
			Z: float32(float64(b.Pos[i].Z) * sz),
		}
		n := swpVecNorm([3]float64{
			float64(b.Nrm[i].X) * invX,
			float64(b.Nrm[i].Y) * invY,
			float64(b.Nrm[i].Z) * invZ,
		})
		b.Nrm[i] = swpToVec3(n)
	}
}

func (b *swpMeshBuilder) InternalAppendFrom(src *swpMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	base := uint32(len(b.Pos))
	for i := range src.Pos {
		p := [3]float64{float64(src.Pos[i].X) * scale, float64(src.Pos[i].Y) * scale, float64(src.Pos[i].Z) * scale}
		p = swpVecAdd(swpRotEuler(p, rx, ry, rz), offset)
		b.Pos = append(b.Pos, swpToVec3(p))

		n := [3]float64{float64(src.Nrm[i].X), float64(src.Nrm[i].Y), float64(src.Nrm[i].Z)}
		n = swpVecNorm(swpRotEuler(n, rx, ry, rz))
		b.Nrm = append(b.Nrm, swpToVec3(n))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, id := range src.Idx {
		b.Idx = append(b.Idx, base+id)
	}
}

func swpAppendSet(dst, src *swpBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dst.timber.InternalAppendFrom(&src.timber, offset, rx, ry, rz, scale)
	dst.bark.InternalAppendFrom(&src.bark, offset, rx, ry, rz, scale)
	dst.moss.InternalAppendFrom(&src.moss, offset, rx, ry, rz, scale)
	dst.water.InternalAppendFrom(&src.water, offset, rx, ry, rz, scale)
	dst.biolum.InternalAppendFrom(&src.biolum, offset, rx, ry, rz, scale)
	dst.stone.InternalAppendFrom(&src.stone, offset, rx, ry, rz, scale)
	dst.lantern.InternalAppendFrom(&src.lantern, offset, rx, ry, rz, scale)
	dst.mud.InternalAppendFrom(&src.mud, offset, rx, ry, rz, scale)
	dst.metal.InternalAppendFrom(&src.metal, offset, rx, ry, rz, scale)
}

func swpAllBuilders(bs *swpBuilderSet) []*swpMeshBuilder {
	return []*swpMeshBuilder{
		&bs.timber, &bs.bark, &bs.moss, &bs.water,
		&bs.biolum, &bs.stone, &bs.lantern, &bs.mud, &bs.metal,
	}
}

func swpSetBoundsY(bs *swpBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range swpAllBuilders(bs) {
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

// swpAddLantern adds a hanging bayou iron lantern with an emissive glowing core.
func swpAddLantern(bs *swpBuilderSet, hangPos [3]float64, scale float64) {
	topY := hangPos[1]
	// Hanging chain/hook
	bs.metal.AddCylinderBetween(
		[3]float64{hangPos[0], topY, hangPos[2]},
		[3]float64{hangPos[0], topY - 0.14*scale, hangPos[2]},
		0.016*scale, 0.016*scale, 6, true, true,
	)
	capTop := topY - 0.14*scale
	capBot := capTop - 0.10*scale
	bs.metal.AddCylinderBetween(
		[3]float64{hangPos[0], capBot, hangPos[2]},
		[3]float64{hangPos[0], capTop, hangPos[2]},
		0.15*scale, 0.04*scale, 8, true, true,
	)
	glassBot := capBot - 0.24*scale
	// Glowing lantern core
	bs.lantern.AddCylinderBetween(
		[3]float64{hangPos[0], glassBot, hangPos[2]},
		[3]float64{hangPos[0], capBot, hangPos[2]},
		0.10*scale, 0.11*scale, 8, true, true,
	)
	// Corner cage struts
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		dx := math.Cos(ang) * 0.125 * scale
		dz := math.Sin(ang) * 0.125 * scale
		bs.metal.AddCylinderBetween(
			[3]float64{hangPos[0] + dx, glassBot, hangPos[2] + dz},
			[3]float64{hangPos[0] + dx, capBot, hangPos[2] + dz},
			0.012*scale, 0.012*scale, 5, true, true,
		)
	}
	// Base saucer
	bs.metal.AddCylinderBetween(
		[3]float64{hangPos[0], glassBot - 0.06*scale, hangPos[2]},
		[3]float64{hangPos[0], glassBot, hangPos[2]},
		0.09*scale, 0.14*scale, 8, true, true,
	)
}

// swpAddReedCluster adds cattail marsh reeds with dark seed heads.
func swpAddReedCluster(bs *swpBuilderSet, base [3]float64, count int, maxH float64, rng *swpRNG) {
	for i := 0; i < count; i++ {
		ang := rng.RangeF(0, 2*math.Pi)
		rad := rng.RangeF(0.03, 0.28)
		sx := base[0] + math.Cos(ang)*rad
		sz := base[2] + math.Sin(ang)*rad
		h := maxH * rng.RangeF(0.65, 1.05)
		leanX := rng.Signed(0.16 * h)
		leanZ := rng.Signed(0.16 * h)
		p0 := [3]float64{sx, base[1], sz}
		p1 := [3]float64{sx + leanX*0.45, base[1] + h*0.55, sz + leanZ*0.45}
		p2 := [3]float64{sx + leanX, base[1] + h, sz + leanZ}
		bs.moss.AddTube([][3]float64{p0, p1, p2}, []float64{0.018, 0.013, 0.006}, 5, false, true)
		// Cattail head on roughly half of the stalks
		if i%2 == 0 {
			headStart := swpVecAdd(p1, swpVecScale(swpVecSub(p2, p1), 0.42))
			headEnd := swpVecAdd(p1, swpVecScale(swpVecSub(p2, p1), 0.78))
			bs.bark.AddCylinderBetween(headStart, headEnd, 0.028, 0.026, 6, true, true)
		}
	}
}

// swpAddShelfFungus adds a layered glowing bracket mushroom sticking out from a surface.
func swpAddShelfFungus(bs *swpBuilderSet, pos [3]float64, radius, yaw float64) {
	// Upper shelf cap
	bs.bark.AddBox(
		[3]float64{pos[0] + math.Cos(yaw)*radius*0.45, pos[1] + radius*0.14, pos[2] + math.Sin(yaw)*radius*0.45},
		[3]float64{radius * 1.15, radius * 0.16, radius * 0.95},
		0.08, -yaw, 0,
	)
	// Glowing underside gills
	bs.biolum.AddBox(
		[3]float64{pos[0] + math.Cos(yaw)*radius*0.42, pos[1] + radius*0.03, pos[2] + math.Sin(yaw)*radius*0.42},
		[3]float64{radius * 1.00, radius * 0.10, radius * 0.82},
		0.08, -yaw, 0,
	)
}

// --- Preset 1: cypress-tree ---

func swpBuildCypressTree(bs *swpBuilderSet, w, d, h, moss float64, rng *swpRNG) {
	// Damp mire base mound
	baseRad := min(w, d) * 0.34
	bs.mud.AddLathe([3]float64{0, 0, 0}, [][2]float64{
		{baseRad, 0.0},
		{baseRad * 0.92, 0.10},
		{baseRad * 0.62, 0.24},
		{0.0, 0.30},
	}, 12, 0, 0, 0)

	// Flared buttress trunk using curved tube
	trunkPts := [][3]float64{
		{0, 0.02, 0},
		{rng.Signed(0.08), h * 0.14, rng.Signed(0.08)},
		{rng.Signed(0.14), h * 0.34, rng.Signed(0.14)},
		{rng.Signed(0.18), h * 0.56, rng.Signed(0.16)},
		{rng.Signed(0.12), h * 0.78, rng.Signed(0.12)},
		{rng.Signed(0.10), h * 0.92, rng.Signed(0.10)},
	}
	trunkRadii := []float64{
		baseRad * 0.44,
		baseRad * 0.30,
		baseRad * 0.21,
		baseRad * 0.17,
		baseRad * 0.12,
		baseRad * 0.05,
	}
	bs.bark.AddTube(trunkPts, trunkRadii, 10, true, true)

	// Flared buttress roots radiating from lower trunk into mud
	buttressCount := 7
	for i := 0; i < buttressCount; i++ {
		ang := 2.0*math.Pi*float64(i)/float64(buttressCount) + rng.Signed(0.22)
		reach := baseRad * rng.RangeF(0.68, 0.98)
		attachY := h * rng.RangeF(0.16, 0.24)
		p0 := [3]float64{math.Cos(ang) * baseRad * 0.18, attachY, math.Sin(ang) * baseRad * 0.18}
		p1 := [3]float64{math.Cos(ang) * reach * 0.58, attachY * 0.38, math.Sin(ang) * reach * 0.58}
		p2 := [3]float64{math.Cos(ang) * reach, 0.02, math.Sin(ang) * reach}
		bs.bark.AddTube([][3]float64{p0, p1, p2}, []float64{0.18, 0.16, 0.09}, 7, true, true)
	}

	// Protruding bald-cypress root knees around the base
	kneeCount := 8
	for i := 0; i < kneeCount; i++ {
		ang := 2.0*math.Pi*float64(i)/float64(kneeCount) + rng.RangeF(0.1, 0.5)
		dist := baseRad * rng.RangeF(0.62, 1.08)
		kx := math.Cos(ang) * dist
		kz := math.Sin(ang) * dist
		kh := rng.RangeF(0.28, 0.62)
		kr := rng.RangeF(0.06, 0.11)
		bs.bark.AddLathe([3]float64{kx, 0.0, kz}, [][2]float64{
			{kr * 1.15, 0.0},
			{kr * 0.95, kh * 0.45},
			{kr * 0.55, kh * 0.85},
			{0.0, kh},
		}, 7, rng.Signed(0.14), 0, rng.Signed(0.14))
	}

	// Wide gnarled branches and canopy foliage + drooping Spanish moss curtains
	branchCount := 6
	for i := 0; i < branchCount; i++ {
		ang := 2.0*math.Pi*float64(i)/float64(branchCount) + rng.Signed(0.28)
		frac := 0.52 + 0.34*float64(i)/float64(branchCount-1)
		bY := h * frac
		bLen := min(w, d) * rng.RangeF(0.32, 0.48) * (1.15 - 0.35*(frac-0.5))
		dx, dz := math.Cos(ang), math.Sin(ang)

		p0 := [3]float64{dx * 0.12, bY, dz * 0.12}
		p1 := [3]float64{dx * bLen * 0.52, bY + rng.RangeF(0.12, 0.38), dz * bLen * 0.52}
		p2 := [3]float64{dx * bLen, bY + rng.RangeF(0.05, 0.32), dz * bLen}
		bs.bark.AddTube([][3]float64{p0, p1, p2}, []float64{0.13, 0.08, 0.035}, 7, true, true)

		// Canopy crown pad on branch tip
		bs.moss.AddSphere([3]float64{p2[0], p2[1] + 0.18, p2[2]}, 0.72, 0.32, 0.68, 8, 5)
		bs.moss.AddSphere([3]float64{p1[0], p1[1] + 0.22, p1[2]}, 0.58, 0.28, 0.54, 8, 5)

		// Drooping moss curtains along branch scaled by moss density
		curtains := int(math.Round(1.0 + moss*5.0))
		if moss <= 0.01 {
			curtains = 0
		}
		for c := 0; c < curtains; c++ {
			t := rng.RangeF(0.35, 0.98)
			anchor := swpVecAdd(p0, swpVecScale(swpVecSub(p2, p0), t))
			anchor[1] -= 0.04
			drop := rng.RangeF(0.65, 1.85) * (0.45 + 0.75*moss)
			bs.moss.addMossCurtain(anchor, rng.RangeF(0.18, 0.36), drop, ang+rng.Signed(0.8), rng)
		}
	}

	// Crown apex foliage
	apex := trunkPts[len(trunkPts)-1]
	bs.moss.AddSphere([3]float64{apex[0], apex[1] + 0.24, apex[2]}, 0.95, 0.42, 0.90, 9, 5)

	// Small glowing shelf fungi on lower trunk
	if moss >= 0.2 {
		for i := 0; i < 3; i++ {
			ang := rng.RangeF(0, 2*math.Pi)
			fy := rng.RangeF(0.55, 1.45)
			swpAddShelfFungus(bs, [3]float64{math.Cos(ang) * baseRad * 0.24, fy, math.Sin(ang) * baseRad * 0.24}, rng.RangeF(0.12, 0.20), ang)
		}
	}
}

// --- Preset 2: stilt-shack ---

func swpBuildStiltShack(bs *swpBuilderSet, w, d, h, moss float64, rng *swpRNG) {
	// Shallow murky water base and mud edges
	bs.water.AddBox([3]float64{0, 0.04, 0}, [3]float64{w, 0.08, d}, 0, 0, 0)
	bs.mud.AddBox([3]float64{-w * 0.42, 0.07, -d * 0.38}, [3]float64{w * 0.22, 0.14, d * 0.24}, 0, 0.2, 0)
	bs.mud.AddBox([3]float64{w * 0.40, 0.06, d * 0.36}, [3]float64{w * 0.24, 0.12, d * 0.22}, 0, -0.3, 0)

	deckY := h * 0.27
	deckW := w * 0.80
	deckD := d * 0.84
	cabinW := deckW * 0.82
	cabinD := deckD * 0.56
	cabinZ := -deckD*0.5 + cabinD*0.5 + 0.18
	wallH := h * 0.44
	ridgeH := h * 0.25

	// Timber pilings supporting deck
	colsX := []float64{-deckW * 0.44, 0, deckW * 0.44}
	rowsZ := []float64{-deckD * 0.44, -deckD * 0.06, deckD * 0.38}
	for _, px := range colsX {
		for _, pz := range rowsZ {
			leanX := rng.Signed(0.05)
			leanZ := rng.Signed(0.05)
			bs.timber.AddCylinderBetween(
				[3]float64{px, 0.0, pz},
				[3]float64{px + leanX, deckY + 0.02, pz + leanZ},
				0.12, 0.10, 7, true, true,
			)
		}
	}
	// Cross-bracing under deck
	bs.timber.AddCylinderBetween([3]float64{-deckW * 0.44, 0.28, deckD * 0.38}, [3]float64{0, deckY - 0.10, deckD * 0.38}, 0.05, 0.05, 6, true, true)
	bs.timber.AddCylinderBetween([3]float64{deckW * 0.44, 0.28, deckD * 0.38}, [3]float64{0, deckY - 0.10, deckD * 0.38}, 0.05, 0.05, 6, true, true)
	bs.timber.AddCylinderBetween([3]float64{-deckW * 0.44, 0.28, -deckD * 0.44}, [3]float64{-deckW * 0.44, deckY - 0.10, -deckD * 0.06}, 0.05, 0.05, 6, true, true)
	bs.timber.AddCylinderBetween([3]float64{deckW * 0.44, 0.28, -deckD * 0.44}, [3]float64{deckW * 0.44, deckY - 0.10, -deckD * 0.06}, 0.05, 0.05, 6, true, true)

	// Deck stringers
	for _, px := range colsX {
		bs.timber.AddBox([3]float64{px, deckY - 0.06, 0}, [3]float64{0.14, 0.14, deckD}, 0, 0, 0)
	}
	// Crooked weathered deck planks
	plankCount := 16
	plankStep := deckD / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		pz := -deckD*0.5 + (float64(i)+0.5)*plankStep
		bs.timber.AddBox(
			[3]float64{rng.Signed(0.05), deckY + 0.03 + rng.Signed(0.012), pz},
			[3]float64{deckW + rng.Signed(0.08), 0.06, plankStep * 0.86},
			rng.Signed(0.015), rng.Signed(0.02), rng.Signed(0.015),
		)
	}

	// Cabin timber walls (4 walls around cabin interior)
	wallT := 0.14
	wallMidY := deckY + 0.06 + wallH*0.5
	// Back wall
	bs.timber.AddBox([3]float64{0, wallMidY, cabinZ - cabinD*0.5 + wallT*0.5}, [3]float64{cabinW, wallH, wallT}, 0, 0, 0)
	// Left & right walls
	bs.timber.AddBox([3]float64{-cabinW*0.5 + wallT*0.5, wallMidY, cabinZ}, [3]float64{wallT, wallH, cabinD}, 0, 0, 0)
	bs.timber.AddBox([3]float64{cabinW*0.5 - wallT*0.5, wallMidY, cabinZ}, [3]float64{wallT, wallH, cabinD}, 0, 0, 0)
	// Front wall with doorway frame
	doorW := 0.92
	doorH := wallH * 0.78
	sideW := (cabinW - doorW) * 0.5
	frontZ := cabinZ + cabinD*0.5 - wallT*0.5
	bs.timber.AddBox([3]float64{-cabinW*0.5 + sideW*0.5, wallMidY, frontZ}, [3]float64{sideW, wallH, wallT}, 0, 0, 0)
	bs.timber.AddBox([3]float64{cabinW*0.5 - sideW*0.5, wallMidY, frontZ}, [3]float64{sideW, wallH, wallT}, 0, 0, 0)
	lintelH := wallH - doorH
	bs.timber.AddBox([3]float64{0, deckY + 0.06 + doorH + lintelH*0.5, frontZ}, [3]float64{doorW, lintelH, wallT}, 0, 0, 0)
	// Recessed dark plank door slightly ajar
	bs.bark.AddBox([3]float64{-0.08, deckY + 0.06 + doorH*0.5, frontZ - 0.06}, [3]float64{doorW * 0.90, doorH * 0.96, 0.07}, 0, 0.14, 0)

	// Glowing cabin window on right wall
	winY := deckY + 0.06 + wallH*0.55
	bs.lantern.AddBox([3]float64{cabinW*0.5 + 0.01, winY, cabinZ + 0.10}, [3]float64{0.04, 0.62, 0.62}, 0, 0, 0)
	bs.timber.AddBox([3]float64{cabinW*0.5 + 0.03, winY, cabinZ + 0.10}, [3]float64{0.05, 0.05, 0.68}, 0, 0, 0)
	bs.timber.AddBox([3]float64{cabinW*0.5 + 0.03, winY, cabinZ + 0.10}, [3]float64{0.05, 0.68, 0.05}, 0, 0, 0)

	// Pitched corrugated metal / shingled roof extending over porch
	eaveY := deckY + 0.06 + wallH
	roofD := deckD * 0.94
	roofZ := cabinZ + (deckD-cabinD)*0.16
	halfSpan := cabinW*0.5 + 0.45
	slopeLen := math.Sqrt(halfSpan*halfSpan + ridgeH*ridgeH)
	slopeAng := math.Atan2(ridgeH, halfSpan)
	// Left and right roof slopes
	bs.metal.AddBox(
		[3]float64{-halfSpan * 0.5, eaveY + ridgeH*0.5, roofZ},
		[3]float64{slopeLen, 0.09, roofD},
		0, 0, slopeAng,
	)
	bs.metal.AddBox(
		[3]float64{halfSpan * 0.5, eaveY + ridgeH*0.5, roofZ},
		[3]float64{slopeLen, 0.09, roofD},
		0, 0, -slopeAng,
	)
	// Roof ridge beam & gable fill triangles
	bs.timber.AddBox([3]float64{0, eaveY + ridgeH + 0.03, roofZ}, [3]float64{0.18, 0.14, roofD + 0.10}, 0, 0, 0)
	bs.timber.AddBox([3]float64{0, eaveY + ridgeH*0.36, frontZ}, [3]float64{cabinW * 0.72, ridgeH * 0.72, wallT * 0.9}, 0, 0, 0)
	bs.timber.AddBox([3]float64{0, eaveY + ridgeH*0.36, cabinZ - cabinD*0.5 + wallT*0.5}, [3]float64{cabinW * 0.72, ridgeH * 0.72, wallT * 0.9}, 0, 0, 0)

	// Crooked stovepipe chimney
	bs.metal.AddCylinderBetween(
		[3]float64{-cabinW * 0.28, eaveY + ridgeH*0.45, cabinZ - cabinD*0.20},
		[3]float64{-cabinW*0.32 + 0.06, eaveY + ridgeH + 0.72, cabinZ - cabinD*0.20},
		0.11, 0.10, 8, true, true,
	)

	// Front porch posts & crooked railings
	porchZ := deckD * 0.40
	for _, side := range []float64{-1, 1} {
		px := side * (deckW * 0.42)
		bs.timber.AddCylinderBetween(
			[3]float64{px, deckY + 0.06, porchZ},
			[3]float64{px + rng.Signed(0.04), eaveY, porchZ + rng.Signed(0.04)},
			0.075, 0.070, 7, true, true,
		)
	}
	// Porch side rails
	for _, side := range []float64{-1, 1} {
		px := side * (deckW * 0.42)
		bs.timber.AddBox([3]float64{px, deckY + 0.82, (frontZ + porchZ) * 0.5}, [3]float64{0.07, 0.07, porchZ - frontZ}, 0, 0, 0)
		bs.timber.AddBox([3]float64{px, deckY + 0.46, (frontZ + porchZ) * 0.5}, [3]float64{0.06, 0.06, porchZ - frontZ}, 0, 0, 0)
	}

	// Hanging glowing porch lantern
	lanternX := deckW * 0.34
	lanternZ := porchZ + 0.14
	bs.metal.AddCylinderBetween(
		[3]float64{deckW * 0.42, eaveY - 0.16, porchZ},
		[3]float64{lanternX, eaveY - 0.12, lanternZ},
		0.02, 0.018, 6, true, true,
	)
	swpAddLantern(bs, [3]float64{lanternX, eaveY - 0.12, lanternZ}, 1.05)

	// Rope ladder hanging down from front porch edge
	ladX := -deckW * 0.18
	ladZ := deckD*0.5 + 0.04
	ladW := 0.48
	for _, side := range []float64{-0.5, 0.5} {
		bs.bark.AddCylinderBetween(
			[3]float64{ladX + side*ladW, deckY + 0.06, ladZ},
			[3]float64{ladX + side*ladW, 0.10, ladZ + 0.14},
			0.020, 0.018, 6, true, true,
		)
	}
	rungCount := 5
	for r := 0; r < rungCount; r++ {
		t := float64(r+1) / float64(rungCount+1)
		ry := swpLerp(deckY+0.04, 0.14, t)
		rz := swpLerp(ladZ, ladZ+0.14, t)
		bs.timber.AddCylinderBetween(
			[3]float64{ladX - ladW*0.52, ry, rz},
			[3]float64{ladX + ladW*0.52, ry, rz},
			0.026, 0.026, 6, true, true,
		)
	}

	// Moss draping on eaves and reeds around pilings scaled by moss
	if moss > 0.01 {
		drapeCount := int(math.Round(3.0 + moss*9.0))
		for i := 0; i < drapeCount; i++ {
			side := -1.0
			if i%2 == 1 {
				side = 1.0
			}
			mz := roofZ + rng.Signed(roofD*0.44)
			mx := side * (halfSpan - 0.06)
			bs.moss.addMossCurtain([3]float64{mx, eaveY + 0.04, mz}, rng.RangeF(0.22, 0.42), rng.RangeF(0.45, 1.15)*(0.4+0.7*moss), math.Pi*0.5, rng)
		}
		swpAddReedCluster(bs, [3]float64{-w * 0.40, 0.06, -d * 0.34}, int(math.Round(3+moss*5)), 1.05, rng)
		swpAddReedCluster(bs, [3]float64{w * 0.38, 0.06, d * 0.34}, int(math.Round(3+moss*5)), 0.95, rng)
	}
}

// --- Preset 3: boardwalk ---

func swpBuildBoardwalk(bs *swpBuilderSet, w, d, h, moss float64, rng *swpRNG) {
	// Shallow mire water strip and mud banks
	bs.water.AddBox([3]float64{0, 0.03, 0}, [3]float64{w, 0.06, d}, 0, 0, 0)
	bs.mud.AddBox([3]float64{-w * 0.44, 0.05, 0}, [3]float64{w * 0.16, 0.10, d * 0.94}, 0, 0, 0)
	bs.mud.AddBox([3]float64{w * 0.44, 0.05, 0}, [3]float64{w * 0.16, 0.10, d * 0.94}, 0, 0, 0)

	deckW := w * 0.72
	deckY := h * 0.36
	postTopY := h * 0.94
	postRows := 4

	// Timber posts & rope-post railings
	leftPostTops := make([][3]float64, postRows)
	rightPostTops := make([][3]float64, postRows)
	for i := 0; i < postRows; i++ {
		t := float64(i) / float64(postRows-1)
		pz := swpLerp(-d*0.44, d*0.44, t)
		for sIdx, side := range []float64{-1, 1} {
			px := side * (deckW*0.5 + 0.06)
			top := [3]float64{px + rng.Signed(0.05), postTopY + rng.Signed(0.06), pz + rng.Signed(0.04)}
			bs.timber.AddCylinderBetween([3]float64{px, 0.0, pz}, top, 0.095, 0.080, 7, true, true)
			if sIdx == 0 {
				leftPostTops[i] = [3]float64{top[0], top[1] - 0.14, top[2]}
			} else {
				rightPostTops[i] = [3]float64{top[0], top[1] - 0.14, top[2]}
			}
		}
		// Transverse support bearer beam
		bs.timber.AddBox([3]float64{0, deckY - 0.08, pz}, [3]float64{deckW + 0.18, 0.11, 0.11}, 0, 0, 0)
	}

	// Longitudinal stringers
	for _, sx := range []float64{-deckW * 0.34, deckW * 0.34} {
		bs.timber.AddBox([3]float64{sx, deckY - 0.03, 0}, [3]float64{0.10, 0.10, d * 0.94}, 0, 0, 0)
	}

	// Uneven weathered deck planks
	plankCount := 18
	step := (d * 0.94) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		pz := -d*0.47 + (float64(i)+0.5)*step
		bs.timber.AddBox(
			[3]float64{rng.Signed(0.045), deckY + 0.04 + rng.Signed(0.015), pz},
			[3]float64{deckW + rng.Signed(0.10), 0.055, step * 0.82},
			rng.Signed(0.02), rng.Signed(0.025), rng.Signed(0.02),
		)
	}

	// Sagging rope railings between posts
	for _, tops := range [][][3]float64{leftPostTops, rightPostTops} {
		for i := 0; i < len(tops)-1; i++ {
			a, c := tops[i], tops[i+1]
			mid := [3]float64{(a[0] + c[0]) * 0.5, (a[1]+c[1])*0.5 - 0.16, (a[2] + c[2]) * 0.5}
			q1 := [3]float64{swpLerp(a[0], c[0], 0.25), swpLerp(a[1], c[1], 0.25) - 0.11, swpLerp(a[2], c[2], 0.25)}
			q3 := [3]float64{swpLerp(a[0], c[0], 0.75), swpLerp(a[1], c[1], 0.75) - 0.11, swpLerp(a[2], c[2], 0.75)}
			bs.bark.AddTube([][3]float64{a, q1, mid, q3, c}, []float64{0.026, 0.024, 0.024, 0.024, 0.026}, 6, true, true)
		}
	}

	// Small glowing lantern hung on front-right post
	frontPost := rightPostTops[len(rightPostTops)-1]
	bs.metal.AddCylinderBetween(
		[3]float64{frontPost[0], frontPost[1] + 0.10, frontPost[2]},
		[3]float64{frontPost[0] - 0.24, frontPost[1] + 0.10, frontPost[2]},
		0.018, 0.016, 6, true, true,
	)
	swpAddLantern(bs, [3]float64{frontPost[0] - 0.24, frontPost[1] + 0.10, frontPost[2]}, 0.78)

	// Moss patches & cattail reeds scaled by moss
	if moss > 0.01 {
		tufts := int(math.Round(3.0 + moss*8.0))
		for i := 0; i < tufts; i++ {
			side := -1.0
			if i%2 == 1 {
				side = 1.0
			}
			mz := rng.RangeF(-d*0.42, d*0.42)
			bs.moss.addMossCurtain([3]float64{side * deckW * 0.48, deckY + 0.04, mz}, rng.RangeF(0.16, 0.30), rng.RangeF(0.24, 0.52)*(0.4+0.7*moss), math.Pi*0.5, rng)
		}
		swpAddReedCluster(bs, [3]float64{-w * 0.42, 0.05, -d * 0.20}, int(math.Round(2+moss*5)), 0.95, rng)
		swpAddReedCluster(bs, [3]float64{w * 0.42, 0.05, d * 0.18}, int(math.Round(2+moss*5)), 0.92, rng)
	}
}

// --- Preset 4: glow-mushroom ---

func swpBuildGlowMushroom(bs *swpBuilderSet, w, d, h, moss float64, rng *swpRNG) {
	baseRad := min(w, d) * 0.44
	// Damp mossy bog mound base
	bs.mud.AddLathe([3]float64{0, 0, 0}, [][2]float64{
		{baseRad, 0.0},
		{baseRad * 0.94, 0.14},
		{baseRad * 0.72, 0.28},
		{0.0, 0.34},
	}, 12, 0, 0, 0)

	// Mossy cap layer over the mound
	if moss > 0.01 {
		bs.moss.AddLathe([3]float64{0, 0.04, 0}, [][2]float64{
			{baseRad * (0.78 + 0.18*moss), 0.08},
			{baseRad * (0.68 + 0.15*moss), 0.22},
			{0.0, 0.33},
		}, 10, 0, 0, 0)
	}

	type mushSpec struct {
		ox, oz float64
		height float64
		capRad float64
		leanX  float64
		leanZ  float64
	}
	cluster := []mushSpec{
		{0.02, -0.04, h * 0.88, baseRad * 0.56, 0.08, 0.06},
		{-baseRad * 0.38, baseRad * 0.22, h * 0.62, baseRad * 0.40, -0.22, 0.16},
		{baseRad * 0.36, baseRad * 0.18, h * 0.54, baseRad * 0.35, 0.20, 0.12},
		{-baseRad * 0.22, -baseRad * 0.36, h * 0.48, baseRad * 0.31, -0.14, -0.22},
		{baseRad * 0.28, -baseRad * 0.30, h * 0.36, baseRad * 0.25, 0.18, -0.16},
		{0.0, baseRad * 0.42, h * 0.30, baseRad * 0.21, 0.04, 0.24},
	}

	for _, ms := range cluster {
		p0 := [3]float64{ms.ox, 0.18, ms.oz}
		p1 := [3]float64{ms.ox + ms.leanX*0.35, 0.18 + ms.height*0.42, ms.oz + ms.leanZ*0.35}
		p2 := [3]float64{ms.ox + ms.leanX*0.85, 0.18 + ms.height*0.82, ms.oz + ms.leanZ*0.85}
		stemR := ms.capRad * 0.22
		bs.timber.AddTube([][3]float64{p0, p1, p2}, []float64{stemR * 1.35, stemR * 0.85, stemR * 0.72}, 8, true, true)

		// Mushroom cap dome (bark/stone outer cap + glowing gill underside)
		capCenter := p2
		capH := ms.capRad * 0.68
		tiltX := ms.leanZ * 0.45
		tiltZ := -ms.leanX * 0.45
		bs.bark.AddLathe(capCenter, [][2]float64{
			{ms.capRad, 0.0},
			{ms.capRad * 0.94, capH * 0.28},
			{ms.capRad * 0.68, capH * 0.68},
			{ms.capRad * 0.30, capH * 0.92},
			{0.0, capH},
		}, 12, tiltX, 0, tiltZ)

		// Bioluminescent gill underside cone
		bs.biolum.AddLathe(capCenter, [][2]float64{
			{stemR * 0.70, -0.05},
			{ms.capRad * 0.92, -0.01},
			{ms.capRad * 0.98, 0.02},
		}, 12, tiltX, 0, tiltZ)

		// Bioluminescent spots dotted across cap top
		spotCount := 6
		for s := 0; s < spotCount; s++ {
			ang := 2.0*math.Pi*float64(s)/float64(spotCount) + rng.RangeF(0, 0.4)
			ringR := ms.capRad * rng.RangeF(0.32, 0.72)
			localY := capH * (1.0 - (ringR/ms.capRad)*(ringR/ms.capRad)) * 0.92
			localP := [3]float64{math.Cos(ang) * ringR, localY, math.Sin(ang) * ringR}
			worldP := swpVecAdd(swpRotEuler(localP, tiltX, 0, tiltZ), capCenter)
			sr := ms.capRad * rng.RangeF(0.08, 0.13)
			bs.biolum.AddSphere(worldP, sr, sr*0.6, sr, 6, 4)
		}
	}

	// Extra shelf fungi and moss tufts around base
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + 0.35
		swpAddShelfFungus(bs, [3]float64{math.Cos(ang) * baseRad * 0.55, 0.22 + rng.RangeF(0, 0.10), math.Sin(ang) * baseRad * 0.55}, 0.16, ang)
	}
	if moss > 0.01 {
		tufts := int(math.Round(3.0 + moss*7.0))
		for i := 0; i < tufts; i++ {
			ang := rng.RangeF(0, 2*math.Pi)
			rad := baseRad * rng.RangeF(0.45, 0.88)
			bs.moss.AddSphere([3]float64{math.Cos(ang) * rad, 0.24, math.Sin(ang) * rad}, 0.16, 0.10, 0.16, 6, 4)
		}
	}
}

// --- Preset 5: mossy-log ---

func swpBuildMossyLog(bs *swpBuilderSet, w, d, h, moss float64, rng *swpRNG) {
	// Shallow mire puddle and mud bank
	bs.water.AddBox([3]float64{0, 0.03, 0}, [3]float64{w * 0.96, 0.06, d * 0.94}, 0, 0, 0)
	bs.mud.AddBox([3]float64{0, 0.06, 0}, [3]float64{w * 0.82, 0.12, d * 0.52}, 0, 0.08, 0)

	// Fallen hollow deadwood log along X axis
	logLen := w * 0.84
	logR := min(d*0.24, h*0.30)
	logPts := [][3]float64{
		{-logLen * 0.5, logR * 0.72, 0.04},
		{-logLen * 0.18, logR * 0.82, -0.05},
		{logLen * 0.18, logR * 0.76, 0.06},
		{logLen * 0.5, logR * 0.64, -0.02},
	}
	logRadii := []float64{logR * 1.08, logR * 0.96, logR * 0.88, logR * 0.78}
	const logSegs = 12
	// Outer hollow log shell
	bs.bark.AddTube(logPts, logRadii, logSegs, false, false)
	// Inner dark hollow liner
	innerRadii := []float64{logR * 0.76, logR * 0.66, logR * 0.60, logR * 0.52}
	bs.mud.AddTube(logPts, innerRadii, logSegs, true, true)
	// Broken ends of the shell, between bark and hollow
	outerRings, _ := swpTubeRings(logPts, logRadii, logSegs)
	innerRings, _ := swpTubeRings(logPts, innerRadii, logSegs)
	last := len(logPts) - 1
	for i := range logSegs {
		ni := (i + 1) % logSegs
		o0, i0 := outerRings[0], innerRings[0]
		o1, i1 := outerRings[last], innerRings[last]
		bs.bark.AddQuad(i0[i], i0[ni], o0[ni], o0[i], logRadii[0]*2*math.Pi/logSegs, logRadii[0]-innerRadii[0])
		bs.bark.AddQuad(o1[i], o1[ni], i1[ni], i1[i], logRadii[last]*2*math.Pi/logSegs, logRadii[last]-innerRadii[last])
	}

	// Protruding dead gnarled branches
	for i := 0; i < 4; i++ {
		t := 0.18 + 0.22*float64(i)
		bx := swpLerp(-logLen*0.42, logLen*0.40, t)
		side := 1.0
		if i%2 == 1 {
			side = -1.0
		}
		p0 := [3]float64{bx, logR * 1.15, side * logR * 0.45}
		p1 := [3]float64{bx + rng.Signed(0.28), logR*1.15 + h*0.28, side * (logR + 0.24)}
		p2 := [3]float64{bx + rng.Signed(0.42), logR*1.15 + h*0.48, side * (logR + 0.46)}
		bs.bark.AddTube([][3]float64{p0, p1, p2}, []float64{0.075, 0.048, 0.020}, 6, true, true)
	}

	// Shelf mushrooms along log flank
	for i := 0; i < 6; i++ {
		fx := swpLerp(-logLen*0.36, logLen*0.36, float64(i)/5.0)
		side := 1.0
		if i%2 == 0 {
			side = -1.0
		}
		yaw := math.Pi * 0.5 * side
		swpAddShelfFungus(bs, [3]float64{fx, logR * (0.85 + rng.RangeF(-0.1, 0.2)), side * logR * 0.78}, rng.RangeF(0.14, 0.22), yaw)
	}

	// Moss blanket and drooping strips over the log scaled by moss
	if moss > 0.01 {
		capCount := int(math.Round(3.0 + moss*7.0))
		for i := 0; i < capCount; i++ {
			mx := swpLerp(-logLen*0.42, logLen*0.42, float64(i)/float64(max(1, capCount-1)))
			bs.moss.AddSphere([3]float64{mx, logR * 1.52, rng.Signed(0.10)}, 0.34, 0.14, logR*0.65, 7, 4)
			bs.moss.addMossCurtain([3]float64{mx, logR * 1.32, logR * 0.75}, rng.RangeF(0.18, 0.32), rng.RangeF(0.25, 0.55)*(0.4+0.7*moss), 0, rng)
		}
	}

	// Cattail reeds sprouting around the mire edges
	reedCount := int(math.Round(4.0 + moss*8.0))
	swpAddReedCluster(bs, [3]float64{-logLen * 0.38, 0.05, d * 0.32}, reedCount/2+2, h*0.86, rng)
	swpAddReedCluster(bs, [3]float64{logLen * 0.34, 0.05, -d * 0.30}, reedCount/2+2, h*0.82, rng)
}

// --- Preset 6: swamp-skiff ---

func swpBuildSwampSkiff(bs *swpBuilderSet, w, d, h, moss float64, rng *swpRNG) {
	// Flat-bottomed weathered wooden bayou punt / pirogue
	hullL := d * 0.94
	hullW := w * 0.86
	hullH := h * 0.36
	halfL := hullL * 0.5
	halfW := hullW * 0.5

	// Flat bottom plank deck
	bs.timber.AddBox([3]float64{0, 0.04, 0}, [3]float64{hullW * 0.72, 0.08, hullL * 0.68}, 0, 0, 0)
	// Tapered bow & stern flat extensions
	bs.timber.AddBox([3]float64{0, 0.09, halfL * 0.72}, [3]float64{hullW * 0.44, 0.07, hullL * 0.24}, -0.22, 0, 0)
	bs.timber.AddBox([3]float64{0, 0.09, -halfL * 0.72}, [3]float64{hullW * 0.48, 0.07, hullL * 0.24}, 0.20, 0, 0)

	// Flared side gunwales (left and right)
	for _, side := range []float64{-1, 1} {
		// Midship side wall
		bs.timber.AddBox([3]float64{side * halfW * 0.86, hullH * 0.52, 0}, [3]float64{0.07, hullH, hullL * 0.64}, 0, 0, -side*0.20)
		// Bow converging plank
		bs.timber.AddBox([3]float64{side * halfW * 0.52, hullH * 0.60, halfL * 0.74}, [3]float64{0.07, hullH * 0.92, hullL * 0.32}, 0, -side*0.42, -side*0.18)
		// Stern converging plank
		bs.timber.AddBox([3]float64{side * halfW * 0.54, hullH * 0.58, -halfL * 0.74}, [3]float64{0.07, hullH * 0.92, hullL * 0.32}, 0, side*0.40, -side*0.18)
		// Top gunwale rail strip
		bs.bark.AddBox([3]float64{side * halfW * 0.92, hullH * 1.00, 0}, [3]float64{0.09, 0.06, hullL * 0.66}, 0, 0, 0)
	}
	// Bow & stern transom boards
	bs.timber.AddBox([3]float64{0, hullH * 0.62, halfL * 0.96}, [3]float64{hullW * 0.24, hullH * 0.82, 0.08}, -0.26, 0, 0)
	bs.timber.AddBox([3]float64{0, hullH * 0.58, -halfL * 0.96}, [3]float64{hullW * 0.32, hullH * 0.82, 0.08}, 0.24, 0, 0)

	// 3 bench thwarts
	for _, tz := range []float64{-hullL * 0.26, 0.0, hullL * 0.26} {
		bs.timber.AddBox([3]float64{0, hullH * 0.72, tz}, [3]float64{hullW * 0.82, 0.055, 0.28}, 0, 0, 0)
	}

	// Long wooden punting pole resting diagonally across the thwarts
	bs.bark.AddCylinderBetween(
		[3]float64{-halfW * 0.42, hullH * 0.82, -halfL * 0.82},
		[3]float64{halfW * 0.38, hullH * 0.94, halfL * 0.86},
		0.028, 0.024, 7, true, true,
	)

	// Bow iron lantern post + hanging glowing lantern
	postBase := [3]float64{0, hullH * 0.75, halfL * 0.88}
	postTop := [3]float64{0, h * 0.96, halfL * 0.94}
	hookEnd := [3]float64{0, h * 0.94, halfL * 1.06}
	bs.metal.AddCylinderBetween(postBase, postTop, 0.024, 0.020, 6, true, true)
	bs.metal.AddCylinderBetween(postTop, hookEnd, 0.018, 0.016, 6, true, true)
	swpAddLantern(bs, hookEnd, 0.85)

	// Coiled fishing net & float bobbers near the stern
	netCenter := [3]float64{-halfW * 0.16, 0.20, -halfL * 0.52}
	bs.moss.AddSphere(netCenter, 0.32, 0.14, 0.36, 8, 5)
	for i := 0; i < 4; i++ {
		ang := float64(i)*1.5 + 0.3
		bs.metal.AddSphere(
			[3]float64{netCenter[0] + math.Cos(ang)*0.22, netCenter[1] + 0.10, netCenter[2] + math.Sin(ang)*0.24},
			0.045, 0.045, 0.045, 6, 4,
		)
	}

	// Waterline moss grime along hull seams scaled by moss
	if moss > 0.01 {
		patches := int(math.Round(2.0 + moss*6.0))
		for i := 0; i < patches; i++ {
			side := -1.0
			if i%2 == 1 {
				side = 1.0
			}
			mz := rng.RangeF(-hullL*0.38, hullL*0.38)
			bs.moss.AddSphere([3]float64{side * halfW * 0.84, 0.12, mz}, 0.08, 0.06, 0.22, 6, 4)
		}
	}
}

// --- Preset 7: bog-ruin ---

func swpBuildBogRuin(bs *swpBuilderSet, w, d, h, moss float64, rng *swpRNG) {
	// Dark mire water & mud base
	bs.water.AddBox([3]float64{0, 0.03, 0}, [3]float64{w, 0.06, d}, 0, 0, 0)
	bs.mud.AddLathe([3]float64{0, 0.02, 0}, [][2]float64{
		{min(w, d) * 0.44, 0.0},
		{min(w, d) * 0.38, 0.14},
		{0.0, 0.22},
	}, 10, 0, 0, 0)

	// Leaning ruined stone archway
	leanZ := 0.14 // ~8 deg dramatic swamp sink tilt
	pillarSpan := w * 0.56
	leftH := h * 0.78
	rightH := h * 0.56

	// Left tall pillar + plinth + capital
	lx := -pillarSpan * 0.5
	bs.stone.AddBox([3]float64{lx, 0.22, 0}, [3]float64{0.82, 0.44, 0.82}, 0, 0.05, leanZ)
	bs.stone.AddBox([3]float64{lx - 0.14, leftH * 0.52, 0}, [3]float64{0.58, leftH * 0.84, 0.58}, 0, 0.05, leanZ)
	bs.stone.AddBox([3]float64{lx - 0.28, leftH * 0.94, 0}, [3]float64{0.76, 0.26, 0.76}, 0, 0.05, leanZ)

	// Right broken shorter pillar
	rx := pillarSpan * 0.5
	bs.stone.AddBox([3]float64{rx, 0.20, 0.08}, [3]float64{0.80, 0.40, 0.80}, 0, -0.08, -leanZ*0.6)
	bs.stone.AddBox([3]float64{rx + 0.08, rightH * 0.50, 0.08}, [3]float64{0.56, rightH * 0.82, 0.56}, 0, -0.08, -leanZ*0.6)

	// Tilted broken stone lintel bridging from tall pillar toward right pillar
	lintelY := leftH * 0.98
	bs.stone.AddBox([3]float64{-0.22, lintelY, 0.02}, [3]float64{pillarSpan * 0.92, 0.42, 0.68}, 0, 0.04, -0.18)
	// Fallen capstone rubble resting in the mire
	bs.stone.AddBox([3]float64{rx + 0.36, 0.24, 0.54}, [3]float64{0.74, 0.36, 0.58}, 0.24, 0.42, -0.32)

	// Ancient swamp totem stele standing behind/beside the arch
	totemX := 0.24
	totemZ := -d * 0.24
	totemH := h * 0.68
	bs.stone.AddBox([3]float64{totemX, totemH * 0.50, totemZ}, [3]float64{0.56, totemH, 0.38}, -0.08, 0.15, -0.10)
	// Carved totem crown
	bs.stone.AddBox([3]float64{totemX + 0.10, totemH * 0.96, totemZ - 0.08}, [3]float64{0.72, 0.24, 0.44}, -0.08, 0.15, -0.10)

	// Glowing rune moss inlays on pillars and totem
	for k := 0; k < 4; k++ {
		ry := 0.72 + float64(k)*0.52
		bs.biolum.AddBox([3]float64{lx - 0.08 - float64(k)*0.05, ry, 0.31}, [3]float64{0.24, 0.07, 0.04}, 0, 0.05, leanZ)
	}
	for k := 0; k < 3; k++ {
		ry := 0.65 + float64(k)*0.56
		bs.biolum.AddBox([3]float64{totemX + float64(k)*0.03, ry, totemZ + 0.20}, [3]float64{0.26, 0.08, 0.04}, -0.08, 0.15, -0.10)
	}

	// Hanging moss curtains draping from the lintel and reeds around base scaled by moss
	if moss > 0.01 {
		drapes := int(math.Round(3.0 + moss*8.0))
		for i := 0; i < drapes; i++ {
			t := float64(i) / float64(max(1, drapes-1))
			mx := swpLerp(lx-0.4, rx-0.1, t)
			my := lintelY - 0.10 - t*0.32
			bs.moss.addMossCurtain([3]float64{mx, my, 0.26}, rng.RangeF(0.20, 0.36), rng.RangeF(0.55, 1.45)*(0.45+0.65*moss), 0, rng)
		}
		swpAddReedCluster(bs, [3]float64{-w * 0.36, 0.05, d * 0.28}, int(math.Round(3+moss*5)), 1.05, rng)
		swpAddReedCluster(bs, [3]float64{w * 0.34, 0.05, -d * 0.26}, int(math.Round(3+moss*5)), 0.95, rng)
	}
}

// --- Preset 8: bayou-diorama ---

func swpBuildBayouDiorama(bs *swpBuilderSet, w, d, h, moss float64, rng *swpRNG) {
	// Wide murky mire water plane + surrounding mud banks
	bs.water.AddBox([3]float64{0, 0.04, 0}, [3]float64{w, 0.08, d}, 0, 0, 0)
	bs.mud.AddLathe([3]float64{-w * 0.26, 0.02, -d * 0.22}, [][2]float64{
		{w * 0.28, 0.0},
		{w * 0.22, 0.16},
		{0.0, 0.22},
	}, 10, 0, 0, 0)
	bs.mud.AddLathe([3]float64{w * 0.30, 0.02, -d * 0.26}, [][2]float64{
		{w * 0.24, 0.0},
		{w * 0.18, 0.16},
		{0.0, 0.22},
	}, 10, 0, 0, 0)
	bs.mud.AddLathe([3]float64{0.2, 0.02, d * 0.34}, [][2]float64{
		{w * 0.22, 0.0},
		{w * 0.16, 0.14},
		{0.0, 0.18},
	}, 10, 0, 0, 0)

	// Stilt shack on back-left
	var shackSet swpBuilderSet
	swpBuildStiltShack(&shackSet, 4.2, 4.6, h*0.66, moss, swpNewRNG(int64(rng.state^101)))
	swpAppendSet(bs, &shackSet, [3]float64{-w * 0.18, 0.0, -d * 0.14}, 0, 0.26, 0, 0.85)

	// Two bald cypress trees framing the diorama
	var tree1, tree2 swpBuilderSet
	swpBuildCypressTree(&tree1, 4.0, 4.0, h*0.95, moss, swpNewRNG(int64(rng.state^202)))
	swpAppendSet(bs, &tree1, [3]float64{w * 0.28, 0.02, -d * 0.24}, 0, 0.4, 0, 0.92)

	swpBuildCypressTree(&tree2, 3.6, 3.6, h*0.78, moss, swpNewRNG(int64(rng.state^303)))
	swpAppendSet(bs, &tree2, [3]float64{-w * 0.34, 0.02, d * 0.18}, 0, -1.1, 0, 0.80)

	// Boardwalk causeway leading from front toward shack
	var bwSet swpBuilderSet
	swpBuildBoardwalk(&bwSet, 1.9, 4.2, 1.5, moss, swpNewRNG(int64(rng.state^404)))
	swpAppendSet(bs, &bwSet, [3]float64{0.25, 0.0, d * 0.22}, 0, -0.18, 0, 0.85)

	// Glowing mushroom clusters near cypress roots
	var mushSet swpBuilderSet
	swpBuildGlowMushroom(&mushSet, 1.8, 1.8, 1.9, moss, swpNewRNG(int64(rng.state^505)))
	swpAppendSet(bs, &mushSet, [3]float64{w * 0.24, 0.02, d * 0.08}, 0, 0.7, 0, 0.75)

	// Swamp skiff moored beside the boardwalk
	var skiffSet swpBuilderSet
	swpBuildSwampSkiff(&skiffSet, 1.6, 3.6, 1.2, moss, swpNewRNG(int64(rng.state^606)))
	swpAppendSet(bs, &skiffSet, [3]float64{w * 0.26, 0.05, d * 0.28}, 0, -0.62, 0, 0.78)
}

// BuildSwamp generates a deterministic procedural bayou or swamp prop/diorama
// aligned flush to y = 0 with clean UVs, outward unit normals, tangents, and PBR materials.
func BuildSwamp(spec SwampSpec) (*sceneclothedit1.Scene, SwampStats, error) {
	norm, err := swpResolveSpec(spec)
	if err != nil {
		return nil, SwampStats{}, err
	}

	rng := swpNewRNG(norm.seed)
	var bs swpBuilderSet

	switch norm.preset {
	case SwampTypeCypressTree:
		swpBuildCypressTree(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.moss, rng)
	case SwampTypeStiltShack:
		swpBuildStiltShack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.moss, rng)
	case SwampTypeBoardwalk:
		swpBuildBoardwalk(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.moss, rng)
	case SwampTypeGlowMushroom:
		swpBuildGlowMushroom(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.moss, rng)
	case SwampTypeMossyLog:
		swpBuildMossyLog(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.moss, rng)
	case SwampTypeSwampSkiff:
		swpBuildSwampSkiff(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.moss, rng)
	case SwampTypeBogRuin:
		swpBuildBogRuin(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.moss, rng)
	case SwampTypeBayouDiorama:
		swpBuildBayouDiorama(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, norm.moss, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := swpSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range swpAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type swpSlot struct {
		name      string
		builder   *swpMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
		alphaMode render3d.AlphaMode
	}

	slots := []swpSlot{
		{
			name:      "wet_timber",
			builder:   &bs.timber,
			color:     pal.wetTimber,
			roughness: 0.72,
			metallic:  0.02,
		},
		{
			name:      "cypress_bark",
			builder:   &bs.bark,
			color:     pal.cypressBark,
			roughness: 0.90,
			metallic:  0.0,
		},
		{
			name:      "hanging_moss",
			builder:   &bs.moss,
			color:     pal.hangingMoss,
			roughness: 0.92,
			metallic:  0.0,
		},
		{
			name:      "bog_water",
			builder:   &bs.water,
			color:     pal.bogWater,
			roughness: pal.waterRough,
			metallic:  0.08,
			alphaMode: render3d.AlphaBlend,
		},
		{
			name:      "biolum_glow",
			builder:   &bs.biolum,
			color:     pal.biolumBase,
			roughness: 0.22,
			metallic:  0.0,
			emissive:  pal.biolumEmit,
		},
		{
			name:      "mossy_stone",
			builder:   &bs.stone,
			color:     pal.mossyStone,
			roughness: 0.86,
			metallic:  0.02,
		},
		{
			name:      "lantern_glow",
			builder:   &bs.lantern,
			color:     pal.lanternBase,
			roughness: 0.15,
			metallic:  0.02,
			emissive:  pal.lanternEmit,
		},
		{
			name:      "bog_mud",
			builder:   &bs.mud,
			color:     pal.bogMud,
			roughness: 0.84,
			metallic:  0.0,
		},
		{
			name:      "rusted_metal",
			builder:   &bs.metal,
			color:     pal.rustedMetal,
			roughness: 0.56,
			metallic:  0.76,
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
			return nil, SwampStats{}, fmt.Errorf("scene: swamp %s %s tangents: %w", norm.preset, sl.name, err)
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
			AlphaMode: sl.alphaMode,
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
		return nil, SwampStats{}, fmt.Errorf("scene: swamp %q produced no geometry", norm.preset)
	}

	nodeName := "swamp_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, SwampStats{}, err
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
	stats := SwampStats{
		Type:        norm.preset,
		Mood:        norm.mood,
		Moss:        scenescatter.Round6(norm.moss),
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

// BuildSwampSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated bayou/swamp
// GLB asset under foggy atmospheric lighting with automatic hero camera framing.
func BuildSwampSceneDoc(glbRelPath string, stats SwampStats) *sceneformat.SceneDoc {
	_, pal, err := swpResolveMood(stats.Mood)
	if err != nil {
		_, pal, _ = swpResolveMood(DefaultSwampMood)
	}

	cx := 0.5 * (stats.Bounds.Min[0] + stats.Bounds.Max[0])
	cy := 0.5 * (stats.Bounds.Min[1] + stats.Bounds.Max[1])
	cz := 0.5 * (stats.Bounds.Min[2] + stats.Bounds.Max[2])

	spanX := max(0.5, stats.Bounds.Max[0]-stats.Bounds.Min[0])
	spanY := max(0.5, stats.Bounds.Max[1]-stats.Bounds.Min[1])
	spanZ := max(0.5, stats.Bounds.Max[2]-stats.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.6, radius*2.75)

	az := 0.48
	el := 0.26
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.7, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := swpLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(120.0, dist*12.0))

	ambInt := float32(0.32)
	iblInt := float32(0.38)
	expVal := float32(1.06)
	fogDensity := float32(scenescatter.Round6(pal.fogDensity + 0.012*stats.Moss))
	fogMaxOp := float32(0.90)

	keyInt := float32(1.75)
	rimInt := float32(0.55)
	pointInt := float32(2.6)

	modelID := "swamp_" + strings.ReplaceAll(stats.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    swpRoundF32(camX),
			Y:    swpRoundF32(camY),
			PosZ: swpRoundF32(camZ),
			RotX: swpRoundF32(camPitch),
			RotY: swpRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "bayou_key",
			Name: "Bayou Canopy Key",
			X:    swpRoundF32(cx - dist*0.75),
			Y:    swpRoundF32(cy + dist*1.15),
			PosZ: swpRoundF32(cz + dist*0.55),
			RotX: -0.74,
			RotY: -0.66,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "mire_rim",
			Name: "Swamp Mist Rim",
			X:    swpRoundF32(cx + dist*0.85),
			Y:    swpRoundF32(cy + dist*0.52),
			PosZ: swpRoundF32(cz - dist*0.85),
			RotX: -0.34,
			RotY: 2.38,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "bog_glow",
			Name: "Bog Glow Accent",
			X:    swpRoundF32(cx + spanX*0.28),
			Y:    swpRoundF32(max(1.0, spanY*0.45)),
			PosZ: swpRoundF32(cz + spanZ*0.36),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     swpRoundF32(max(6.0, radius*3.2)),
			},
		},
		{
			ID:    modelID,
			Name:  "Swamp " + stats.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Bayou Swamp - " + stats.Type,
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
				HeightFalloff: 0.28,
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

// BuildSwampSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated bayou/swamp asset.
func BuildSwampSceneYAML(glbRelPath string, stats SwampStats) ([]byte, error) {
	doc := BuildSwampSceneDoc(glbRelPath, stats)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate swamp scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode swamp scene: %w", err)
	}
	return raw, nil
}

func swpLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(swpClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func swpRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
